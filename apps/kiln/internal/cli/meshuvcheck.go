package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshuvcheckCommand = &command{
	name:    "meshuvcheck",
	args:    "<input.glb>",
	summary: "Validate GLB UV maps for out-of-bounds islands, flipped winding, degenerate faces, overlaps, coverage, and texel density",
	define:  muvcDefine,
}

type muvcResult struct {
	result
	author.MeshUVCheckReport
}

func muvcDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		uvChannel      int
		texSize        int
		checkOverlaps  bool
		requireUnitBox bool
		noOverlaps     bool
		noFlipped      bool
		noDegenerate   bool
		minCoverage    float64
		asJSON         bool
	)

	fs.IntVar(&uvChannel, "uv-channel", 0, "UV channel `index` to inspect: 0 (TEXCOORD_0) or 1 (TEXCOORD_1 lightmap)")
	fs.IntVar(&texSize, "tex-size", 1024, "reference square texture resolution in `pixels` (>= 16) for texel density")
	fs.BoolVar(&checkOverlaps, "check-overlaps", true, "detect strictly interior-overlapping UV triangle pairs")
	fs.BoolVar(&requireUnitBox, "require-unit-box", false, "fail if UVs are missing or any UV falls outside [0,1]x[0,1]")
	fs.BoolVar(&noOverlaps, "no-overlaps", false, "fail if any overlapping UV triangle pairs are detected")
	fs.BoolVar(&noFlipped, "no-flipped", false, "fail if any UV triangles have negative signed area")
	fs.BoolVar(&noDegenerate, "no-degenerate", false, "fail if any UV triangles have near-zero area")
	fs.Float64Var(&minCoverage, "min-coverage", 0, "fail if UV coverage ratio is below this `fraction` in [0, 1] (0 disables)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshuvcheck takes one input GLB file, got %d arguments", len(args))
		}
		if uvChannel != 0 && uvChannel != 1 {
			return usagef("-uv-channel must be 0 or 1, got %d", uvChannel)
		}
		if texSize < 16 {
			return usagef("-tex-size must be >= 16, got %d", texSize)
		}
		if math.IsNaN(minCoverage) || math.IsInf(minCoverage, 0) || minCoverage < 0 || minCoverage > 1 {
			return usagef("-min-coverage must be finite and in [0, 1], got %v", minCoverage)
		}

		opts := author.DefaultMeshUVCheckOptions()
		opts.UVChannel = uvChannel
		opts.TextureSize = texSize
		opts.CheckOverlaps = checkOverlaps
		opts.RequireUnitBox = requireUnitBox
		opts.NoOverlaps = noOverlaps
		opts.NoFlipped = noFlipped
		opts.NoDegenerate = noDegenerate
		opts.MinCoverage = minCoverage

		rep, err := author.CheckMeshUVGLB(args[0], opts)
		if err != nil {
			return err
		}

		doc := muvcResult{
			result:            result{Version: jsonVersion, Command: "meshuvcheck"},
			MeshUVCheckReport: rep,
		}
		if !rep.Pass {
			doc.Error = "UV check failed: " + strings.Join(rep.Violations, "; ")
		}

		if !asJSON {
			muvcPrintReport(a, rep)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func muvcPrintReport(a *app, rep author.MeshUVCheckReport) {
	status := "PASS"
	if !rep.Pass {
		status = "FAIL"
	}
	fmt.Fprintf(a.stdout, "meshuvcheck: %s — %s (uv%d, %d verts, %d tris, hasUVs=%t)\n",
		status, rep.Input, rep.UVChannel, rep.Vertices, rep.Triangles, rep.HasUVs)

	tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "  UV bounds:\tmin=[%.4g %.4g]\tmax=[%.4g %.4g]\toutOfUnitBox=%d\n",
		rep.UVMin[0], rep.UVMin[1], rep.UVMax[0], rep.UVMax[1], rep.OutOfUnitBoxVerts)
	fmt.Fprintf(tw, "  Quality:\tflipped=%d\tdegenerate=%d\toverlaps=%d\n",
		rep.FlippedTriangles, rep.DegenerateUVTris, rep.OverlappingPairs)
	fmt.Fprintf(tw, "  Coverage:\ttotalUVArea=%.4f\tcoverage=%.4f\n",
		rep.TotalUVArea, rep.Coverage)
	fmt.Fprintf(tw, "  Texel density (%dpx):\tmin=%.2f\tmax=%.2f\tavg=%.2f\tratio=%.3f\n",
		rep.TextureSize, rep.TexelDensityMin, rep.TexelDensityMax, rep.TexelDensityAvg, rep.TexelDensityRatio)
	_ = tw.Flush()

	if len(rep.Violations) > 0 {
		fmt.Fprintln(a.stdout, "  Violations:")
		for _, v := range rep.Violations {
			fmt.Fprintf(a.stdout, "    - %s\n", v)
		}
	}
}
