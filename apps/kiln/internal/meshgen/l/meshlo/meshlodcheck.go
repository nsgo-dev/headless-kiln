package meshlo

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshlodcheckCommand = &clikit.Command{
	Name:    "meshlodcheck",
	Args:    "<lod0.glb|.gltf|.obj|.stl> <lod1> [lod2 ...]",
	Summary: "Validate a multi-LOD GLB chain for monotonic triangle reduction, bounding-box drift, material parity, and surface-to-surface geometric deviation",
	Define:  mlckDefine,
}

type mlckResult struct {
	clikit.Result
	authormeshdecimate.MeshLODCheckReport
}

func mlckDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdecimate.DefaultMeshLODCheckOptions()
	var (
		requireMonotonic     bool
		maxErrorPct          float64
		maxBoundsDrift       float64
		requireSameMaterials bool
		samples              int
		look                 bool
		asJSON               bool
	)

	fs.BoolVar(&requireMonotonic, "require-monotonic", defaults.RequireMonotonic, "fail if any LOD has >= triangles than the previous LOD")
	fs.Float64Var(&maxErrorPct, "max-error-pct", defaults.MaxErrorPct, "fail if any LOD's max symmetric surface error exceeds this `percent` of LOD0 bbox diagonal (0 disables)")
	fs.Float64Var(&maxBoundsDrift, "max-bounds-drift", defaults.MaxBoundsDrift, "fail if any LOD's normalized AABB corner drift exceeds this `ratio` (0 disables)")
	fs.BoolVar(&requireSameMaterials, "require-same-materials", defaults.RequireSameMaterials, "fail if any LOD's material count differs from LOD0")
	fs.IntVar(&samples, "samples", defaults.Samples, "deterministic surface sample `count` per LOD (16-8192)")
	fs.BoolVar(&look, "look", defaults.Look, "compare every LOD's picture with LOD0's from ten sides, and fail one with small parts gone, folded faces, spikes, holes, or an outline or shading too far off for its triangle count")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 2 {
			return clikit.Usagef("meshlodcheck requires at least 2 LOD GLB files, got %d", len(args))
		}
		if samples < 16 || samples > 8192 {
			return clikit.Usagef("-samples must be between 16 and 8192, got %d", samples)
		}
		if math.IsNaN(maxErrorPct) || math.IsInf(maxErrorPct, 0) || maxErrorPct < 0 {
			return clikit.Usagef("-max-error-pct must be finite and >= 0, got %v", maxErrorPct)
		}
		if math.IsNaN(maxBoundsDrift) || math.IsInf(maxBoundsDrift, 0) || maxBoundsDrift < 0 {
			return clikit.Usagef("-max-bounds-drift must be finite and >= 0, got %v", maxBoundsDrift)
		}

		opts := authormeshdecimate.MeshLODCheckOptions{
			RequireMonotonic:     requireMonotonic,
			MaxErrorPct:          maxErrorPct,
			MaxBoundsDrift:       maxBoundsDrift,
			RequireSameMaterials: requireSameMaterials,
			Samples:              samples,
			Look:                 look,
		}

		rep, err := authormeshdecimate.CheckMeshLODs(args, opts)
		if err != nil {
			return err
		}

		doc := mlckResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshlodcheck"},
			MeshLODCheckReport: rep,
		}
		if !rep.Pass {
			doc.Error = "meshlodcheck failed: " + strings.Join(rep.Violations, "; ")
		}

		if !asJSON {
			mlckPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlckPrintReport(a *clikit.IO, rep authormeshdecimate.MeshLODCheckReport) {
	status := "PASS"
	if !rep.Pass {
		status = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "meshlodcheck: %s — %d levels (LOD0 diag=%.4g)\n",
		status, rep.LevelCount, rep.LOD0Diagonal)

	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  LEVEL\tTRIS\tRATIO\tSTEP_RED\tVERTS\tMATS\tBYTES\tDRIFT\tMAX_ERR\tRMS_ERR\tLOST\tFOLDED\tSPIKES\tHOLES\tOUTLINE\tSHADING\tPATH")
	for _, lv := range rep.Levels {
		look := "-\t-\t-\t-\t-\t-"
		if l := lv.Look; l != nil {
			look = fmt.Sprintf("%d\t%d\t%d\t%.2f%%\t%.1f%%\t%.1f%%", l.LostParts, l.FoldedFaces, l.Spikes, l.HolePct, l.OutlinePct, l.ShadingPct)
		}
		fmt.Fprintf(tw, "  LOD%d\t%d\t%.3f\t%+.1f%%\t%d\t%d\t%d\t%.4f\t%.3f%%\t%.3f%%\t%s\t%s\n",
			lv.Level, lv.Triangles, lv.TriangleRatio, lv.StepReductionPct,
			lv.Vertices, lv.Materials, lv.FileBytes,
			lv.BoundsDrift, lv.MaxErrorPct, lv.RMSErrorPct, look, lv.Path)
	}
	_ = tw.Flush()

	if len(rep.Violations) > 0 {
		fmt.Fprintln(a.Stdout, "  Violations:")
		for _, v := range rep.Violations {
			fmt.Fprintf(a.Stdout, "    - %s\n", v)
		}
	}
}
