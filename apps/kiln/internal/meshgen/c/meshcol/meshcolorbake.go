package meshcol

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcolorbakeCommand = &clikit.Command{
	Name:    "meshcolorbake",
	Args:    "<input.glb>",
	Summary: "Bake procedural AO, height, slope or curvature into GLB COLOR_0 vertex colors",
	Define:  mcbkDefine,
}

type mcbkResult struct {
	clikit.Result
	authormeshcolorbake.MeshColorBakeReport
}

func mcbkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcolorbake.DefaultMeshColorBakeOptions()
	var (
		mode     string
		samples  int
		radius   float64
		contrast float64
		colorA   string
		colorB   string
		invert   bool
		mix      float64
		outPath  string
		asJSON   bool
	)

	fs.StringVar(&mode, "mode", defaults.Mode, "bake `mode`: ao, height, slope, curvature or ao-height")
	fs.IntVar(&samples, "samples", defaults.Samples, "hemisphere ray `count` for ao and ao-height (8..128)")
	fs.Float64Var(&radius, "radius", defaults.Radius, "AO max ray `distance` in meters (0 = auto 0.5 * bbox diagonal)")
	fs.Float64Var(&contrast, "contrast", defaults.Contrast, "gamma `exponent` applied to baked scalar (0.1..8.0)")
	fs.StringVar(&colorA, "color-a", defaults.ColorA, "low/occluded/bottom `#RRGGBB` hex color")
	fs.StringVar(&colorB, "color-b", defaults.ColorB, "high/exposed/top `#RRGGBB` hex color")
	fs.BoolVar(&invert, "invert", defaults.Invert, "invert baked scalar (t -> 1 - t)")
	fs.Float64Var(&mix, "mix", defaults.Mix, "blend `factor` with existing COLOR_0 or white (0.0..1.0)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshcolorbake takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshcolorbake needs -o <output.glb>")
		}
		switch strings.ToLower(strings.TrimSpace(mode)) {
		case "ao", "height", "slope", "curvature", "ao-height":
		default:
			return clikit.Usagef("-mode must be ao, height, slope, curvature or ao-height, got %q", mode)
		}
		if samples < 8 || samples > 128 {
			return clikit.Usagef("-samples must be in [8, 128], got %d", samples)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clikit.Usagef("-radius must be finite and >= 0, got %v", radius)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < 0.1 || contrast > 8.0 {
			return clikit.Usagef("-contrast must be in [0.1, 8.0], got %v", contrast)
		}
		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
			return clikit.Usagef("-mix must be in [0.0, 1.0], got %v", mix)
		}

		opts := authormeshcolorbake.MeshColorBakeOptions{
			Mode:     mode,
			Samples:  samples,
			Radius:   radius,
			Contrast: contrast,
			ColorA:   colorA,
			ColorB:   colorB,
			Invert:   invert,
			Mix:      mix,
			MixSet:   true,
		}

		rep, err := authormeshcolorbake.ColorBakeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mcbkResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshcolorbake"},
			MeshColorBakeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (mode=%s, primitives=%d, vertices=%d, range=%.3f..%.3f, mean=%.3f)\n",
				rep.Output, rep.Mode, rep.PrimitivesProcessed, rep.VerticesBaked,
				rep.MinValue, rep.MaxValue, rep.MeanValue)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
