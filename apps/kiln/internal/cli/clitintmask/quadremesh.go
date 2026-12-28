package clitintmask

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var QuadremeshCommand = &cliassemble2.Command{
	Name:    "quadremesh",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Retopologize a mesh into quad-dominant faces along a smooth cross field (Blender QuadriFlow remesh)",
	Define:  defineQuadRemesh,
}

type QuadremeshResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshchair.QuadRemeshReport
}

func defineQuadRemesh(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := authormeshchair.DefaultQuadRemeshOptions()
	var (
		out    string
		asJSON bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-quadremesh.obj); .obj writes quad faces, other formats keep each quad's two triangles next to each other")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.IntVar(&opts.Faces, "faces", opts.Faces, fmt.Sprintf("target `count` of output faces over all parts (%d-%d)", authormeshchair.MinQuadRemeshFaces, authormeshchair.MaxQuadRemeshFaces))
	fs.Float64Var(&opts.EdgeLength, "edge-length", 0, "target quad edge `length` in world units, instead of -faces")
	fs.BoolVar(&opts.PreserveSharp, "preserve-sharp", false, "align the quads to sharp edges and keep vertices on them")
	fs.Float64Var(&opts.SharpAngleDeg, "sharp-angle", opts.SharpAngleDeg, "dihedral angle in `degrees` (0-180, exclusive) above which an edge is sharp")
	fs.BoolVar(&opts.PreserveBoundary, "preserve-boundary", opts.PreserveBoundary, "align the quads to open boundaries and keep vertices on them")
	fs.IntVar(&opts.Smooth, "smooth", opts.Smooth, fmt.Sprintf("relaxation `passes` after extraction, each reprojected onto the input (0-%d)", authormeshchair.MaxQuadRemeshSmooth))
	fs.Int64Var(&opts.Seed, "seed", 0, "random `seed` of the initial fields; the same seed gives the same mesh")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("quadremesh takes one model or scene file, got %d arguments", len(args))
		}
		facesSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "faces" {
				facesSet = true
			}
		})
		if math.IsNaN(opts.EdgeLength) || math.IsInf(opts.EdgeLength, 0) || opts.EdgeLength < 0 {
			return clicore.Usagef("-edge-length must be a positive finite length, got %v", opts.EdgeLength)
		}
		if opts.EdgeLength > 0 && facesSet {
			return clicore.Usagef("-faces and -edge-length are exclusive; set the density one way")
		}
		if opts.EdgeLength == 0 && (opts.Faces < authormeshchair.MinQuadRemeshFaces || opts.Faces > authormeshchair.MaxQuadRemeshFaces) {
			return clicore.Usagef("-faces must be in [%d, %d], got %d", authormeshchair.MinQuadRemeshFaces, authormeshchair.MaxQuadRemeshFaces, opts.Faces)
		}
		if math.IsNaN(opts.SharpAngleDeg) || opts.SharpAngleDeg <= 0 || opts.SharpAngleDeg >= 180 {
			return clicore.Usagef("-sharp-angle must be in (0, 180), got %v", opts.SharpAngleDeg)
		}
		if opts.Smooth < 0 || opts.Smooth > authormeshchair.MaxQuadRemeshSmooth {
			return clicore.Usagef("-smooth must be in [0, %d], got %d", authormeshchair.MaxQuadRemeshSmooth, opts.Smooth)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-quadremesh.obj")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := QuadremeshResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "quadremesh"},
			Input:      inPath,
			Format:     format,
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, layout, err := authormeshchair.QuadRemeshBuilt(sc.Built, opts)
		if err != nil {
			return err
		}
		doc.QuadRemeshReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem, Quads: layout})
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
			var val []string
			keys := make([]int, 0, len(rep.Valence))
			for k := range rep.Valence {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				val = append(val, fmt.Sprintf("%d:%d", k, rep.Valence[k]))
			}
			fmt.Fprintf(a.Stdout, "%s (faces %d: quads %d + tris %d, %.1f%% quads, verts %d, valence %s, max distance %.4g, %d bytes)\n",
				out, rep.Faces, rep.Quads, rep.Triangles, 100*rep.QuadRatio, rep.Vertices, strings.Join(val, " "), rep.MaxDistance, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
