package clipose

import (
	"flag"
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var MeshuvcheckCommand = &cliassemble2.Command{
	Name:    "meshuvcheck",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Validate GLB UV maps for out-of-bounds islands, mirrored faces, degenerate faces, overlaps, coverage, and texel density",
	Define:  muvcDefine,
}

type MuvcResult struct {
	clicore.JSONResult
	authorglb.MeshUVCheckReport
}

func muvcDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		uvChannel      int
		texSize        int
		checkOverlaps  bool
		requireUnitBox bool
		noOverlaps     bool
		noFlipped      bool
		noDegenerate   bool
		minCoverage    float64
		lightmapRes    int
		minGutterPx    int
		minChartPx     int
		texelSnap      bool
		asJSON         bool
	)

	fs.IntVar(&uvChannel, "channel", 0, "UV channel `index` to inspect: 0 (TEXCOORD_0) or 1 (TEXCOORD_1 lightmap)")
	fs.IntVar(&texSize, "tex-size", 1024, "reference square texture resolution in `pixels` (>= 16) for texel density")
	fs.BoolVar(&checkOverlaps, "check-overlaps", true, "detect strictly interior-overlapping UV triangle pairs")
	fs.BoolVar(&requireUnitBox, "require-unit-box", false, "fail if UVs are missing or any UV falls outside [0,1]x[0,1]")
	fs.BoolVar(&noOverlaps, "no-overlaps", false, "fail if any overlapping UV triangle pairs are detected")
	fs.BoolVar(&noFlipped, "no-flipped", false, "fail if any UV triangles are mirrored on the surface, where text in a texture would read backwards")
	fs.BoolVar(&noDegenerate, "no-degenerate", false, "fail if any UV triangles have near-zero area")
	fs.Float64Var(&minCoverage, "min-coverage", 0, "fail if UV coverage ratio is below this `fraction` in [0, 1] (0 disables)")
	fs.IntVar(&lightmapRes, "lightmap-res", 0, "measure each mesh's UVs as a lightmap of `N` texels per side (8-4096): gutters, overlaps, small charts, charts outside [0,1] and the smallest resolution that keeps -min-gutter-px; -channel defaults to 1 (0 disables)")
	fs.IntVar(&minGutterPx, "min-gutter-px", authorcore.DefaultLightmapMinGutterPx, "with -lightmap-res, fail if fewer than `texels` that no chart samples bilinearly separate two charts")
	fs.IntVar(&minChartPx, "min-chart-px", authorcore.DefaultLightmapMinChartPx, "with -lightmap-res, fail if a chart's bounding box is narrower than `texels`")
	fs.BoolVar(&texelSnap, "require-texel-snap", false, "with -lightmap-res, fail if a chart's bounds are off Unreal Engine's lightmap texel grid (spacing 1/(N-2), one padding texel per side)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshuvcheck takes one input GLB file, got %d arguments", len(args))
		}
		if uvChannel != 0 && uvChannel != 1 {
			return clicore.Usagef("-channel must be 0 or 1, got %d", uvChannel)
		}
		if texSize < 16 {
			return clicore.Usagef("-tex-size must be >= 16, got %d", texSize)
		}
		if lightmapRes != 0 && (lightmapRes < 8 || lightmapRes > authorcore.MaxLightmapCheckResolution) {
			return clicore.Usagef("-lightmap-res must be between 8 and %d, got %d", authorcore.MaxLightmapCheckResolution, lightmapRes)
		}
		if minGutterPx < 0 || minChartPx < 0 {
			return clicore.Usagef("-min-gutter-px and -min-chart-px must be >= 0, got %d and %d", minGutterPx, minChartPx)
		}
		if lightmapRes == 0 && (clicore.FlagSet(fs, "min-gutter-px") || clicore.FlagSet(fs, "min-chart-px") || texelSnap) {
			return clicore.Usagef("-min-gutter-px, -min-chart-px and -require-texel-snap need -lightmap-res")
		}
		if lightmapRes > 0 && !clicore.FlagSet(fs, "channel") {
			uvChannel = 1
		}
		if math.IsNaN(minCoverage) || math.IsInf(minCoverage, 0) || minCoverage < 0 || minCoverage > 1 {
			return clicore.Usagef("-min-coverage must be finite and in [0, 1], got %v", minCoverage)
		}

		opts := authorglb.DefaultMeshUVCheckOptions()
		opts.UVChannel = uvChannel
		opts.TextureSize = texSize
		opts.CheckOverlaps = checkOverlaps
		opts.RequireUnitBox = requireUnitBox
		opts.NoOverlaps = noOverlaps
		opts.NoFlipped = noFlipped
		opts.NoDegenerate = noDegenerate
		opts.MinCoverage = minCoverage
		opts.LightmapRes = lightmapRes
		opts.MinGutterPx = minGutterPx
		opts.MinChartPx = minChartPx
		opts.RequireTexelSnap = texelSnap

		rep, err := authorglb.CheckMeshUVGLB(args[0], opts)
		if err != nil {
			return err
		}

		doc := MuvcResult{
			JSONResult:        clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshuvcheck"},
			MeshUVCheckReport: rep,
		}
		if !rep.Pass {
			doc.Error = "UV check failed: " + strings.Join(rep.Violations, "; ")
		}

		if !asJSON {
			muvcPrintReport(a, rep)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func muvcPrintReport(a *cliassemble2.App, rep authorglb.MeshUVCheckReport) {
	status := "PASS"
	if !rep.Pass {
		status = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "meshuvcheck: %s — %s (uv%d, %d verts, %d tris, hasUVs=%t)\n",
		status, rep.Input, rep.UVChannel, rep.Vertices, rep.Triangles, rep.HasUVs)

	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "  UV bounds:\tmin=[%.4g %.4g]\tmax=[%.4g %.4g]\toutOfUnitBox=%d\n",
		rep.UVMin[0], rep.UVMin[1], rep.UVMax[0], rep.UVMax[1], rep.OutOfUnitBoxVerts)
	fmt.Fprintf(tw, "  Quality:\tflipped=%d\tdegenerate=%d\toverlaps=%d\n",
		rep.FlippedTriangles, rep.DegenerateUVTris, rep.OverlappingPairs)
	fmt.Fprintf(tw, "  Coverage:\ttotalUVArea=%.4f\tcoverage=%.4f\n",
		rep.TotalUVArea, rep.Coverage)
	fmt.Fprintf(tw, "  Texel density (%dpx):\tmin=%.2f\tmax=%.2f\tavg=%.2f\tratio=%.3f\n",
		rep.TextureSize, rep.TexelDensityMin, rep.TexelDensityMax, rep.TexelDensityAvg, rep.TexelDensityRatio)
	if rep.LightmapRes > 0 {
		fmt.Fprintf(tw, "  Lightmap (%dpx, min gutter %dpx):\n", rep.LightmapRes, rep.MinGutterPx)
		for _, m := range rep.Lightmap {
			if !m.HasUVs {
				fmt.Fprintf(tw, "    %s:\tno uv%d\n", m.Mesh, rep.UVChannel)
				continue
			}
			gutter := "-"
			if m.WorstGutterPx != nil {
				gutter = fmt.Sprintf("%dpx", *m.WorstGutterPx)
			}
			minRes := "none"
			if m.MinResolution > 0 {
				minRes = fmt.Sprintf("%dpx", m.MinResolution)
			}
			fmt.Fprintf(tw, "    %s:\tcharts=%d\tworstGutter=%s\toverlaps=%d\tsmall=%d\toutside=%d\tunsnapped=%d\tminRes=%s\n",
				m.Mesh, m.Charts, gutter, m.OverlappingChartPairs, m.SmallCharts, m.ChartsOutsideUnitBox, m.UnsnappedCharts, minRes)
		}
	}
	_ = tw.Flush()

	if len(rep.Violations) > 0 {
		fmt.Fprintln(a.Stdout, "  Violations:")
		for _, v := range rep.Violations {
			fmt.Fprintf(a.Stdout, "    - %s\n", v)
		}
	}
}
