package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var edgesplitCommand = &command{
	name:    "edgesplit",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Split sharp edges exceeding a dihedral angle threshold (and optional UV seams) into per-smoothing-group normals and glTF tangents",
	define:  defineEdgeSplit,
}

type edgesplitResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorcore.EdgeSplitReport
}

func defineEdgeSplit(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out            string
		angleDeg       float64
		splitUVSeams   bool
		reweld         bool
		recalcTangents bool
		asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-edgesplit.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.Float64Var(&angleDeg, "angle", authorcore.DefaultEdgeSplitAngleDeg, "dihedral crease angle threshold in `degrees` (0-180); edges sharper than this are split")
	fs.BoolVar(&splitUVSeams, "split-uv-seams", false, "also split edges where UV coordinates are discontinuous across adjacent triangles")
	fs.BoolVar(&reweld, "reweld", true, "group spatially coincident vertices before classifying edges so already-split meshes can re-smooth below -angle")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents after splitting and smooth-group normal calculation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("edgesplit takes one model or scene file, got %d arguments", len(args))
		}
		if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) || angleDeg < 0 || angleDeg > 180 {
			return usagef("-angle must be in [0, 180], got %v", angleDeg)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-edgesplit.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := edgesplitResult{
			result: result{Version: jsonVersion, Command: "edgesplit"},
			Input:  inPath,
			Format: format,
		}

		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := authorcore.EdgeSplitBuilt(sc.Built, authorcore.EdgeSplitOptions{
			AngleDeg:          angleDeg,
			AngleSet:          true,
			SplitUVSeams:      splitUVSeams,
			Reweld:            reweld,
			ReweldSet:         true,
			RecalcTangents:    recalcTangents,
			RecalcTangentsSet: true,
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
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.stdout,
				"%s (angle=%.1fdeg verts=%d->%d sharp=%d smooth=%d boundary=%d tris=%d, %d bytes)\n",
				out, rep.AngleDeg, rep.VerticesBefore, rep.VerticesAfter, rep.SharpEdges, rep.SmoothEdges, rep.BoundaryEdges, rep.Triangles, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
