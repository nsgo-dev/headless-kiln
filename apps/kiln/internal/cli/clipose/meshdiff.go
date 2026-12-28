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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MeshdiffCommand = &cliassemble2.Command{
	Name:    "meshdiff",
	Args:    "<ref" + clicore.ModelArgExts + "|scene.yaml> <cand>",
	Summary: "Compare two 3D meshes geometrically (symmetric Hausdorff distance, RMS surface error, normal deviation, bounding-box drift and optional error heatmap GLB)",
	Define:  defineMeshDiff,
}

type MeshdiffResult struct {
	clicore.JSONResult
	Ref          string `json:"ref"`
	Cand         string `json:"cand"`
	HeatmapFile  string `json:"heatmapFile,omitempty"`
	HeatmapBytes int    `json:"heatmapBytes,omitempty"`
	authormeshchair.MeshDiffReport
}

func defineMeshDiff(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		samples    int
		maxError   float64
		normalized bool
		heatmapOut string
		asJSON     bool
	)
	fs.IntVar(&samples, "samples", authormeshchair.DefaultMeshDiffSamples, fmt.Sprintf("area-weighted surface samples `N` per direction (%d-%d)", authormeshchair.MinMeshDiffSamples, authormeshchair.MaxMeshDiffSamples))
	fs.Float64Var(&maxError, "max-error", 0, "optional Hausdorff error `threshold` (world metres, or fraction of reference diagonal with -normalized); exits 1 when exceeded")
	fs.BoolVar(&normalized, "normalized", false, "interpret -max-error as a fraction of the reference bounding-box diagonal instead of world metres")
	fs.StringVar(&heatmapOut, "heatmap", "", "optional output `.glb` baking per-vertex distance error onto <cand.glb> as COLOR_0 (blue to red)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clicore.Usagef("meshdiff takes two mesh files <ref.glb> <cand.glb>, got %d arguments", len(args))
		}
		if samples < authormeshchair.MinMeshDiffSamples || samples > authormeshchair.MaxMeshDiffSamples {
			return clicore.Usagef("-samples must be between %d and %d, got %d", authormeshchair.MinMeshDiffSamples, authormeshchair.MaxMeshDiffSamples, samples)
		}
		if math.IsNaN(maxError) || math.IsInf(maxError, 0) || maxError < 0 {
			return clicore.Usagef("-max-error must be >= 0, got %v", maxError)
		}
		if heatmapOut != "" && !strings.EqualFold(filepath.Ext(heatmapOut), ".glb") {
			return clicore.Usagef("-heatmap %q must end with .glb", heatmapOut)
		}

		refPath, candPath := args[0], args[1]
		doc := MeshdiffResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshdiff"},
			Ref:        refPath,
			Cand:       candPath,
		}

		refScene, refDiags, err := climesh.LoadMeshInput(refPath)
		if err != nil && refScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, refDiags...)
		if diag.HasErrors(refDiags) || refScene == nil || refScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		candScene, candDiags, err := climesh.LoadMeshInput(candPath)
		if err != nil && candScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, candDiags...)
		if diag.HasErrors(candDiags) || candScene == nil || candScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := authormeshchair.CompareMeshes(refScene.Built, candScene.Built, authormeshchair.MeshDiffOptions{
			Samples:             samples,
			MaxError:            maxError,
			NormalizedThreshold: normalized,
			BakeHeatmap:         heatmapOut != "",
		})
		if err != nil {
			return err
		}
		doc.MeshDiffReport = rep

		if heatmapOut != "" {
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(candScene.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err := sceneexportglb.ExportGLB(candScene.Built, modelAnims)
			if err != nil {
				return fmt.Errorf("export heatmap: %w", err)
			}
			if err := os.MkdirAll(filepath.Dir(heatmapOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(heatmapOut, outBytes); err != nil {
				return err
			}
			doc.HeatmapFile = heatmapOut
			doc.HeatmapBytes = len(outBytes)
		}

		if maxError > 0 && !rep.Passed {
			if normalized {
				doc.Error = fmt.Sprintf("normalized Hausdorff error %.6f (%.3f%%) exceeds -max-error %.6f", rep.HausdorffNormalized, rep.HausdorffNormalizedPct, maxError)
			} else {
				doc.Error = fmt.Sprintf("Hausdorff error %.6f m (%.3f%% of diag) exceeds -max-error %.6f m", rep.HausdorffMax, rep.HausdorffNormalizedPct, maxError)
			}
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "hausdorff: %.6f m (%.3f%% of diag), rms: %.6f m, mean: %.6f m, p95: %.6f m, p99: %.6f m\n",
				rep.HausdorffMax, rep.HausdorffNormalizedPct, rep.RMSError, rep.MeanError, rep.P95Error, rep.P99Error)
			fmt.Fprintf(a.Stdout, "normals: mean %.3f deg, p95 %.3f deg, max %.3f deg\n",
				rep.MeanNormalDeg, rep.P95NormalDeg, rep.MaxNormalDeg)
			fmt.Fprintf(a.Stdout, "topology: tris %d -> %d (%+d, %.2fx), verts %d -> %d (%+d), area %+.2f%%, diag drift %.6f m (%.2f%%)\n",
				rep.RefTriangles, rep.CandTriangles, rep.TriangleDelta, rep.TriangleRatio,
				rep.RefVertices, rep.CandVertices, rep.VertexDelta,
				rep.SurfaceAreaDeltaPct, rep.BoundsDiagonalDrift, rep.BoundsDiagonalDriftPct)
			if doc.HeatmapFile != "" {
				fmt.Fprintf(a.Stdout, "heatmap: %s (%d bytes, scale %.6f m)\n", doc.HeatmapFile, doc.HeatmapBytes, rep.HeatmapScale)
			}
		}

		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
