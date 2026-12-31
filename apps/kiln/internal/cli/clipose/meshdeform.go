package clipose

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MeshdeformCommand = &cliassemble2.Command{
	Name:    "meshdeform",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Deform a model with a closed low-poly cage bound by mean value coordinates (Blender Mesh Deform modifier)",
	Define:  defineMeshDeform,
}

type MeshdeformResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	Cage     string   `json:"cage"`
	Deformed string   `json:"deformed,omitempty"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshchair.MeshDeformReport
}

func defineMeshDeform(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchair.DefaultMeshDeformOptions()
	var (
		out      string
		cagePath string
		defPath  string
		animate  bool
		clip     string
		fps      int
		opts     = defaults
		asJSON   bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-meshdeform.glb); -bake-morphs writes .glb, .fbx, .dae, .usda, .usdc or .usdz")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&cagePath, "cage", "", "closed cage `file` (model or scene) at rest, the shape the target binds to (required)")
	fs.StringVar(&defPath, "deformed", "", "deformed cage `file`: the -cage mesh with its vertices moved, same parts, vertex counts and triangles")
	fs.BoolVar(&animate, "bake-morphs", false, "bake the -cage file's glTF clip into one morph target per frame and a weights clip, instead of -deformed")
	fs.StringVar(&clip, "clip", "", "cage clip `name` or 0-based index to bake with -bake-morphs (the only clip when omitted; required when the cage has several)")
	fs.IntVar(&fps, "fps", authormeshchair.MeshDeformDefaultFPS, "sample `rate` of the -bake-morphs bake in frames per second (1-240)")
	fs.StringVar(&opts.Bind, "bind", defaults.Bind, "binding `method`: mvc (mean value coordinates)")
	fs.Float64Var(&opts.Strength, "strength", defaults.Strength, "blend `factor` in [0, 1] between the input and the full deformation")
	fs.StringVar(&opts.VGroup, "vgroup", "", "limit the deformation by a per-vertex weight `channel`: joint:<name> (that joint's skin weights) or color:r|g|b|a (a COLOR_0 channel)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshdeform takes one model or scene file, got %d arguments", len(args))
		}
		cagePath, defPath = strings.TrimSpace(cagePath), strings.TrimSpace(defPath)
		if cagePath == "" {
			return clicore.Usagef("meshdeform needs -cage <cage file>")
		}
		if animate == (defPath != "") {
			return clicore.Usagef("meshdeform needs exactly one of -deformed <file> and -bake-morphs")
		}
		if !animate && (clip != "" || fps != authormeshchair.MeshDeformDefaultFPS) {
			return clicore.Usagef("-clip and -fps apply only with -bake-morphs")
		}
		if fps < 1 || fps > 240 {
			return clicore.Usagef("-fps must be in [1, 240], got %d", fps)
		}
		var err error
		if opts.Bind, err = authormeshchair.ParseMeshDeformBind(opts.Bind); err != nil {
			return clicore.Usagef("-bind: %v", err)
		}
		if math.IsNaN(opts.Strength) || opts.Strength < 0 || opts.Strength > 1 {
			return clicore.Usagef("-strength must be in [0, 1], got %v", opts.Strength)
		}
		if err := authormeshchair.ParseMeshDeformVGroup(opts.VGroup); err != nil {
			return clicore.Usagef("-vgroup: %v", err)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-meshdeform.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}
		if animate && !sceneexportmesh.FormatKeepsMorphs(format) {
			return clicore.Usagef("-bake-morphs bakes morph targets, which a .%s output does not keep; -o %q must end with .glb, .fbx, .dae, .usda, .usdc or .usdz", format, out)
		}

		doc := MeshdeformResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshdeform"},
			Input:      inPath,
			Cage:       cagePath,
			Deformed:   defPath,
			Format:     format,
		}
		load := func(path string) (*sceneclothedit1.Scene, bool, error) {
			sc, ds, err := climesh.LoadMeshInput(path)
			if err != nil && sc == nil {
				return nil, false, err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			return sc, !diag.HasErrors(ds) && sc != nil && sc.Built != nil, nil
		}
		cageSc, ok, err := load(cagePath)
		if err != nil || !ok {
			if err != nil {
				return clicore.Usagef("-cage: %v", err)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		var cage *authormeshchair.MeshDeformCage
		if animate {
			if cage, err = authormeshchair.NewMeshDeformCageClip(cageSc.Built, clip, fps); err != nil {
				return clicore.Usagef("%v", err)
			}
		} else {
			defSc, ok, err := load(defPath)
			if err != nil || !ok {
				if err != nil {
					return clicore.Usagef("-deformed: %v", err)
				}
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if cage, err = authormeshchair.NewMeshDeformCage(cageSc.Built, defSc.Built); err != nil {
				return clicore.Usagef("%v", err)
			}
		}

		sc, ok, err := load(inPath)
		if err != nil {
			return err
		}
		if !ok {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		rep, err := authormeshchair.MeshDeformBuilt(sc.Built, cage, opts)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		doc.MeshDeformReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			if outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims); err != nil {
				return err
			}
			if outBytes, err = authormeshchair.MeshDeformClipGLB(outBytes, cage); err != nil {
				return err
			}
		default:
			// The baked clip leads, so that a .usda, .usdc or .usdz, which writes one clip, writes it.
			var anims []scenemodel.GLBAnimation
			if bake, ok, err := authormeshchair.MeshDeformClip(sc.Built, cage); err != nil {
				return err
			} else if ok {
				anims = append(anims, bake)
				clips, _ := scenefbx.ModelClips(sc.Built, 30)
				for _, mc := range clips {
					anims = append(anims, mc.Animation)
				}
			}
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeClipMeshFile(sc.Built, anims, fps, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (cage %d verts/%d tris, %d/%d verts moved, %d outside, max %.4g m", out,
				rep.CageVertices, rep.CageTriangles, rep.VerticesMoved, rep.VerticesProcessed, rep.VerticesOutside, rep.MaxDisplacement)
			if rep.Animated {
				fmt.Fprintf(a.Stdout, ", clip %s %d frames", rep.Clip, rep.Frames)
			}
			fmt.Fprintf(a.Stdout, ", %d bytes)\n", doc.Bytes)
			for _, w := range rep.Warnings {
				fmt.Fprintf(a.Stderr, "warning: %s\n", w)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
