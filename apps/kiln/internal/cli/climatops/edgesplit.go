package climatops

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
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

var EdgesplitCommand = &cliassemble2.Command{
	Name:    "edgesplit",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Split sharp edges exceeding a dihedral angle threshold, marked sharp or (optionally) on UV seams into per-smoothing-group normals and glTF tangents",
	Define:  defineEdgeSplit,
}

type EdgesplitResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorcore.EdgeSplitReport
}

func defineEdgeSplit(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out            string
		angleDeg       float64
		splitUVSeams   bool
		reweld         bool
		recalcTangents bool
		weight         string
		weldUVSeams    bool
		asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-edgesplit.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.Float64Var(&angleDeg, "angle", authorcore.DefaultEdgeSplitAngleDeg, "dihedral crease angle threshold in `degrees` (0-180); edges sharper than this are split")
	fs.BoolVar(&splitUVSeams, "split-uv-seams", false, "also split edges where UV coordinates are discontinuous across adjacent triangles")
	fs.BoolVar(&reweld, "reweld", true, "group spatially coincident vertices before classifying edges so already-split meshes can re-smooth below -angle")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents after splitting and smooth-group normal calculation")
	fs.StringVar(&weight, "weight", authorcore.EdgeSplitWeightAreaAngle, "how faces weight each smooth group's normal: `area-angle`, area or uniform")
	fs.BoolVar(&weldUVSeams, "weld-uv-seams", false, "let a smooth group share one vertex across a UV seam, keeping the first corner's UVs (not with -split-uv-seams)")
	edgeMarks := climesh.DefineEdgeMarks(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("edgesplit takes one model or scene file, got %d arguments", len(args))
		}
		if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) || angleDeg < 0 || angleDeg > 180 {
			return clicore.Usagef("-angle must be in [0, 180], got %v", angleDeg)
		}
		switch weight {
		case authorcore.EdgeSplitWeightAreaAngle, authorcore.EdgeSplitWeightArea, authorcore.EdgeSplitWeightUniform:
		default:
			return clicore.Usagef("-weight must be area-angle, area or uniform, got %q", weight)
		}
		if weldUVSeams && splitUVSeams {
			return clicore.Usagef("-weld-uv-seams cannot be combined with -split-uv-seams")
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-edgesplit.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := EdgesplitResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "edgesplit"},
			Input:      inPath,
			Format:     format,
		}

		marks, hasMarks, err := climesh.LoadEdgeMarks(*edgeMarks, inPath)
		if err != nil {
			return err
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, outMarks, err := authorcore.EdgeSplitBuiltMarks(sc.Built, authorcore.EdgeSplitOptions{
			AngleDeg:          angleDeg,
			AngleSet:          true,
			SplitUVSeams:      splitUVSeams,
			Reweld:            reweld,
			ReweldSet:         true,
			RecalcTangents:    recalcTangents,
			RecalcTangentsSet: true,
			Weight:            weight,
			WeldUVSeams:       weldUVSeams,
			Marks:             marks,
		})
		if err != nil {
			return err
		}
		doc.EdgeSplitReport = rep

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
		if hasMarks {
			p, err := climesh.WriteEdgeMarks(out, outMarks)
			if err != nil {
				return err
			}
			doc.Sidecars = append(doc.Sidecars, p)
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (angle=%.1fdeg verts=%d->%d sharp=%d smooth=%d boundary=%d tris=%d, %d bytes)\n",
				out, rep.AngleDeg, rep.VerticesBefore, rep.VerticesAfter, rep.SharpEdges, rep.SmoothEdges, rep.BoundaryEdges, rep.Triangles, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
