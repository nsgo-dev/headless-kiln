package meshsc

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshscatterCommand = &clikit.Command{
	Name:    "meshscatter",
	Summary: "Scatter instanced prop GLBs across a surface mesh with Poisson-disk spacing and slope/elevation filters",
	Define:  msctDefine,
}

type msctResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshScatterReport
}

func msctDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshScatterOptions()
	var (
		surfacePath    string
		propPath       string
		outPath        string
		count          int
		seed           int64
		minDist        float64
		maxSlope       float64
		minY           float64
		maxY           float64
		alignNormal    float64
		randomYaw      bool
		scaleMin       float64
		scaleMax       float64
		sink           float64
		includeSurface bool
		asJSON         bool
	)

	fs.StringVar(&surfacePath, "surface", "", "surface terrain or mesh GLB `file` to scatter onto (required)")
	fs.StringVar(&propPath, "prop", "", "prop GLB `file` to instance across the surface (required)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.IntVar(&count, "count", defaults.Count, "target number of prop `instances` (>= 1)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.Float64Var(&minDist, "min-dist", defaults.MinDistance, "Poisson-disk minimum Euclidean spacing in `metres` (>= 0)")
	fs.Float64Var(&maxSlope, "max-slope", defaults.MaxSlope, "maximum surface slope angle from +Y in `degrees` ([0, 180])")
	fs.Float64Var(&minY, "min-y", 0, "optional minimum world-Y elevation in `metres`")
	fs.Float64Var(&maxY, "max-y", 0, "optional maximum world-Y elevation in `metres`")
	fs.Float64Var(&alignNormal, "align-normal", defaults.AlignNormal, "blend prop +Y from world +Y (0) to surface normal (1) in `[0, 1]`")
	fs.BoolVar(&randomYaw, "random-yaw", defaults.RandomYaw, "apply random [0, 360) degree rotation around local up axis")
	fs.Float64Var(&scaleMin, "scale-min", defaults.ScaleMin, "minimum uniform random scale `factor` (> 0)")
	fs.Float64Var(&scaleMax, "scale-max", defaults.ScaleMax, "maximum uniform random scale `factor` (>= scale-min)")
	fs.Float64Var(&sink, "sink", defaults.Sink, "offset along surface normal in `metres` (negative sinks prop into surface)")
	fs.BoolVar(&includeSurface, "include-surface", defaults.IncludeSurface, "include the original surface mesh alongside scattered props")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("meshscatter takes no positional arguments (use -surface, -prop, -o), got %d", len(args))
		}
		surfacePath = strings.TrimSpace(surfacePath)
		if surfacePath == "" {
			return clikit.Usagef("meshscatter needs -surface <surface.glb>")
		}
		propPath = strings.TrimSpace(propPath)
		if propPath == "" {
			return clikit.Usagef("meshscatter needs -prop <prop.glb>")
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshscatter needs -o <output.glb>")
		}

		var hasMinY, hasMaxY bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "min-y":
				hasMinY = true
			case "max-y":
				hasMaxY = true
			}
		})

		if count < 1 {
			return clikit.Usagef("-count must be >= 1, got %d", count)
		}
		if math.IsNaN(minDist) || math.IsInf(minDist, 0) || minDist < 0 {
			return clikit.Usagef("-min-dist must be finite and >= 0, got %v", minDist)
		}
		if math.IsNaN(maxSlope) || math.IsInf(maxSlope, 0) || maxSlope < 0 || maxSlope > 180 {
			return clikit.Usagef("-max-slope must be finite and in [0, 180], got %v", maxSlope)
		}
		if hasMinY && (math.IsNaN(minY) || math.IsInf(minY, 0)) {
			return clikit.Usagef("-min-y must be finite, got %v", minY)
		}
		if hasMaxY && (math.IsNaN(maxY) || math.IsInf(maxY, 0)) {
			return clikit.Usagef("-max-y must be finite, got %v", maxY)
		}
		if hasMinY && hasMaxY && minY > maxY {
			return clikit.Usagef("-min-y (%v) must be <= -max-y (%v)", minY, maxY)
		}
		if math.IsNaN(alignNormal) || math.IsInf(alignNormal, 0) || alignNormal < 0 || alignNormal > 1 {
			return clikit.Usagef("-align-normal must be finite and in [0, 1], got %v", alignNormal)
		}
		if math.IsNaN(scaleMin) || math.IsInf(scaleMin, 0) || scaleMin <= 0 {
			return clikit.Usagef("-scale-min must be finite and > 0, got %v", scaleMin)
		}
		if math.IsNaN(scaleMax) || math.IsInf(scaleMax, 0) || scaleMax < scaleMin {
			return clikit.Usagef("-scale-max (%v) must be finite and >= -scale-min (%v)", scaleMax, scaleMin)
		}
		if math.IsNaN(sink) || math.IsInf(sink, 0) {
			return clikit.Usagef("-sink must be finite, got %v", sink)
		}

		opts := authormeshshrinkwrap.MeshScatterOptions{
			Count:          count,
			Seed:           seed,
			MinDistance:    minDist,
			MaxSlope:       maxSlope,
			MinY:           minY,
			HasMinY:        hasMinY,
			MaxY:           maxY,
			HasMaxY:        hasMaxY,
			AlignNormal:    alignNormal,
			RandomYaw:      randomYaw,
			ScaleMin:       scaleMin,
			ScaleMax:       scaleMax,
			Sink:           sink,
			IncludeSurface: includeSurface,
		}

		rep, err := authormeshshrinkwrap.ScatterMeshGLB(surfacePath, propPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := msctResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshscatter"},
			MeshScatterReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d/%d placed, %d output tris, rejected: slope=%d height=%d dist=%d, seed=%d)\n",
				rep.Output, rep.PlacedCount, rep.RequestedCount, rep.TotalOutputTriangles,
				rep.RejectedSlope, rep.RejectedHeight, rep.RejectedDistance, rep.Seed)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
