package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexwaternormalCommand = &clikit.Command{
	Name:    "texwaternormal",
	Summary: "Synthesize seamless, loop-animatable Gerstner-wave and capillary ripple tangent-space water normal maps",
	Define:  twnmDefine,
}

type twnmResult struct {
	clikit.Result
	mediatexwear.TexWaterNormalReport
}

func twnmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexwear.DefaultTexWaterNormalOptions()
	var (
		outPath   string
		size      int
		preset    string
		waves     int
		strength  float64
		windAngle float64
		phase     float64
		flipY     bool
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output tangent-space water normal map PNG or JPEG `file` (required)")
	fs.IntVar(&size, "size", defaults.Size, "square output texture `size` in pixels (32..2048)")
	fs.StringVar(&preset, "preset", defaults.Preset, "water surface `preset` (ocean, pond, rain, river)")
	fs.IntVar(&waves, "waves", defaults.Waves, "number of harmonic wave components or rain `drops` (2..48)")
	fs.Float64Var(&strength, "strength", defaults.Strength, "normal slope `intensity` (> 0)")
	fs.Float64Var(&windAngle, "wind-angle", defaults.WindAngle, "dominant wave travel `angle` in degrees")
	fs.Float64Var(&phase, "phase", defaults.Phase, "looping animation `phase` in [0, 1) where 0 and 1 match identically")
	fs.BoolVar(&flipY, "flip-y", defaults.FlipY, "negate green Y channel for DirectX -Y normal convention")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex waternormal takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("gen tex waternormal requires -o <water_normal.png>")
		}
		if size < 32 || size > 2048 {
			return clikit.Usagef("-size must be between 32 and 2048, got %d", size)
		}
		p := strings.ToLower(strings.TrimSpace(preset))
		switch p {
		case "ocean", "pond", "rain", "river":
		default:
			return clikit.Usagef("-preset must be ocean, pond, rain, or river, got %q", preset)
		}
		if waves < 2 || waves > 48 {
			return clikit.Usagef("-waves must be between 2 and 48, got %d", waves)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return clikit.Usagef("-strength must be finite and > 0, got %v", strength)
		}
		if math.IsNaN(windAngle) || math.IsInf(windAngle, 0) {
			return clikit.Usagef("-wind-angle must be finite, got %v", windAngle)
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}

		opts := mediatexwear.TexWaterNormalOptions{
			Size:      size,
			Preset:    p,
			Waves:     waves,
			Strength:  strength,
			WindAngle: windAngle,
			Phase:     phase,
			FlipY:     flipY,
			Seed:      seed,
		}

		report, err := mediatexwear.TexWaterNormalFile(outPath, opts)
		if err != nil {
			return err
		}

		doc := twnmResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "texwaternormal"},
			TexWaterNormalReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, waves=%d, strength=%.2f, phase=%.3f, flipY=%t, avgZ=%.3f, maxSlope=%.3f, seamErr=%.4f)\n",
				report.Output, report.Size, report.Size, report.Preset, report.Waves,
				report.Strength, report.Phase, report.FlipY,
				report.AvgZ, report.MaxSlope, report.SeamError)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
