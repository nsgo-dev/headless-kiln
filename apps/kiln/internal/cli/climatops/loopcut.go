package climatops

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var LoopcutCommand = &cliassemble2.Command{
	Name:    "loopcut",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Insert evenly spaced edge loops across a quad edge ring picked by a point or a plane (Blender Loop Cut and Slide)",
	Define:  defineLoopCut,
}

type LoopcutResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormorph.LoopCutReport
}

func defineLoopCut(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		nearStr    string
		axis       string
		at         float64
		cuts       int
		slide      float64
		smoothness float64
		offset     float64
		sharpAngle float64
		seams      bool
		asJSON     bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-loopcut.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&nearStr, "near", "", "cut the ring of the quad edge closest to this world `x,y,z` point")
	fs.StringVar(&axis, "axis", "", "cut every ring with an edge crossing the plane `axis` = -at: x, y or z")
	fs.Float64Var(&at, "at", 0, "world `coordinate` of the -axis plane")
	fs.IntVar(&cuts, "cuts", authormorph.DefaultLoopCutCuts, fmt.Sprintf("evenly spaced loops to insert per ring (1-%d)", authormorph.MaxLoopCutCuts))
	fs.Float64Var(&slide, "slide", 0, "slide the loops along the ring edges in `[-1, 1]`; positive moves toward +axis with -axis, or toward the larger end of the picked edge's dominant axis with -near")
	fs.Float64Var(&smoothness, "smoothness", 0, "bend new vertices off the straight edges along the surface curvature by this `factor` (0 keeps them on the edges)")
	fs.Float64Var(&offset, "offset-sharp", 0, "instead of picking a ring, insert holding loops this `distance` in world units from every sharp quad edge, on both sides, so subdiv keeps the edges crisp (Blender Offset Edge Loops)")
	fs.Float64Var(&sharpAngle, "sharp-angle", authormorph.DefaultLoopCutSharpAngleDeg, "with -offset-sharp, dihedral angle in `degrees` (above 0, up to 180) past which an edge is sharp")
	fs.BoolVar(&seams, "seams", false, "with -offset-sharp, also hold UV seams, open boundaries and the edges where two materials meet")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("loopcut takes one model or scene file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		atSet := set["at"]
		opts := authormorph.LoopCutOptions{Cuts: cuts, Slide: slide, Smoothness: smoothness}
		switch {
		case set["offset-sharp"]:
			for _, name := range []string{"near", "axis", "at", "cuts", "slide"} {
				if set[name] {
					return clicore.Usagef("-%s does not apply to -offset-sharp, which picks the rings itself", name)
				}
			}
			if math.IsNaN(offset) || math.IsInf(offset, 0) || offset <= 0 {
				return clicore.Usagef("-offset-sharp must be a positive distance, got %v", offset)
			}
			if math.IsNaN(sharpAngle) || sharpAngle <= 0 || sharpAngle > 180 {
				return clicore.Usagef("-sharp-angle must be in (0, 180], got %v", sharpAngle)
			}
			opts.Offset, opts.SharpAngleDeg, opts.Seams = offset, sharpAngle, seams
		case set["sharp-angle"] || set["seams"]:
			return clicore.Usagef("-sharp-angle and -seams need -offset-sharp")
		case nearStr != "" && axis != "":
			return clicore.Usagef("-near and -axis are exclusive; pick the ring one way")
		case nearStr != "":
			if atSet {
				return clicore.Usagef("-at needs -axis")
			}
			p, err := clispatial.ParseVec3CSV(nearStr)
			if err != nil {
				return clicore.Usagef("-near: %v", err)
			}
			opts.Near, opts.NearSet = p, true
		case axis != "":
			if axis != "x" && axis != "y" && axis != "z" {
				return clicore.Usagef("-axis must be x, y or z, got %q", axis)
			}
			if math.IsNaN(at) || math.IsInf(at, 0) {
				return clicore.Usagef("-at must be finite, got %v", at)
			}
			opts.Axis, opts.At = axis, at
		default:
			return clicore.Usagef("loopcut needs -near x,y,z or -axis x|y|z -at value to pick the edge ring, or -offset-sharp distance")
		}
		if cuts < 1 || cuts > authormorph.MaxLoopCutCuts {
			return clicore.Usagef("-cuts must be in [1, %d], got %d", authormorph.MaxLoopCutCuts, cuts)
		}
		if math.IsNaN(slide) || slide < -1 || slide > 1 {
			return clicore.Usagef("-slide must be in [-1, 1], got %v", slide)
		}
		if math.IsNaN(smoothness) || math.IsInf(smoothness, 0) {
			return clicore.Usagef("-smoothness must be finite, got %v", smoothness)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-loopcut.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := LoopcutResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "loopcut"},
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

		rep, err := authormorph.LoopCutBuilt(sc.Built, opts)
		if err != nil {
			return err
		}
		doc.LoopCutReport = rep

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
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
			fmt.Fprintf(a.Stdout,
				"%s (rings %d (%d closed), edges cut %d, verts %d->%d, tris %d->%d, %d bytes)\n",
				out, rep.Rings, rep.ClosedRings, rep.EdgesCut,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
