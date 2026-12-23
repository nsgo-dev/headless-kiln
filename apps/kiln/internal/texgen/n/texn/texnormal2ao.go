package texn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var Texnormal2aoCommand = &clikit.Command{
	Name:    "texnormal2ao",
	Summary: "Bake multi-directional horizon ambient occlusion maps directly from tangent-space normal maps",
	Define:  tn2aoDefine,
}

type tn2aoResult struct {
	clikit.Result
	mediatexnormal2height.TexNormal2AOReport
}

func tn2aoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexnormal2height.DefaultTexNormal2AOOptions()
	var (
		inPath     string
		outPath    string
		radius     int
		directions int
		strength   float64
		power      float64
		bias       float64
		flipY      bool
		wrap       bool
		asJSON     bool
	)
	fs.StringVar(&inPath, "in", "", "input tangent-space normal map `file` (required)")
	fs.StringVar(&outPath, "o", "", "output opaque grayscale RGBA PNG or JPEG `file` (required)")
	fs.IntVar(&radius, "radius", defaults.Radius, "horizon ray-march `radius` in pixels (1..64)")
	fs.IntVar(&directions, "directions", defaults.Directions, "number of evenly spaced 2D ray `directions` (4..64)")
	fs.Float64Var(&strength, "strength", defaults.Strength, "ambient occlusion `strength` multiplier (>0)")
	fs.Float64Var(&power, "power", defaults.Power, "ambient occlusion contrast gamma `exponent` (>0)")
	fs.Float64Var(&bias, "bias", defaults.Bias, "minimum horizon elevation `bias` to ignore flat-surface noise (0..0.5)")
	fs.BoolVar(&flipY, "directx", defaults.FlipY, "read the input as a DirectX (-Y, green down) normal map instead of an OpenGL (+Y) one")
	fs.BoolVar(&wrap, "wrap", defaults.Wrap, "wrap border sampling toroidally for seamless tiling")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texnormal2ao takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texnormal2ao needs -in for the input normal map")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texnormal2ao needs -o for the output file")
		}
		if radius < 1 || radius > 64 {
			return clikit.Usagef("-radius must be between 1 and 64, got %d", radius)
		}
		if directions < 4 || directions > 64 {
			return clikit.Usagef("-directions must be between 4 and 64, got %d", directions)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return clikit.Usagef("-strength must be greater than 0, got %v", strength)
		}
		if math.IsNaN(power) || math.IsInf(power, 0) || power <= 0 {
			return clikit.Usagef("-power must be greater than 0, got %v", power)
		}
		if math.IsNaN(bias) || math.IsInf(bias, 0) || bias < 0 || bias > 0.5 {
			return clikit.Usagef("-bias must be between 0 and 0.5, got %v", bias)
		}

		opts := mediatexnormal2height.DefaultTexNormal2AOOptions()
		opts.Radius = radius
		opts.Directions = directions
		opts.Strength = strength
		opts.Power = power
		opts.Bias = bias
		opts.FlipY = flipY
		opts.Wrap = wrap

		report, err := mediatexnormal2height.TexNormal2AOFile(strings.TrimSpace(inPath), strings.TrimSpace(outPath), opts)
		if err != nil {
			return err
		}

		doc := tn2aoResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texnormal2ao"},
			TexNormal2AOReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, radius=%d, dirs=%d, strength=%.2f, power=%.2f, flipY=%t, wrap=%t, minAO=%.3f, meanAO=%.3f, maxAO=%.3f)\n",
				report.Output, report.Width, report.Height, report.Radius, report.Directions,
				report.Strength, report.Power, report.FlipY, report.Wrap,
				report.MinAO, report.MeanAO, report.MaxAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
