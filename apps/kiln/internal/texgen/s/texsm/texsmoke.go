package texsm

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexsmokeCommand = &clikit.Command{
	Name:    "texsmoke",
	Summary: "Synthesize volumetric smoke puff, exhaust plume, dust cloud, and explosion VFX sprites; for an animated sheet use kiln gen tex flipbook or kiln smokesim",
	Define:  tsmkDefine,
}

type tsmkResult struct {
	clikit.Result
	mediatexspecaa.TexSmokeReport
}

func tsmkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width       int
		height      int
		modeStr     string
		density     float64
		turbulence  float64
		softness    float64
		phase       float64
		lightColor  string
		shadowColor string
		seed        int64
		out         string
		asJSON      bool
	)

	fs.IntVar(&width, "width", mediatexspecaa.DefaultTexSmokeWidth, fmt.Sprintf("output sprite `width` in pixels (%d..%d)", mediatexspecaa.MinTexSmokeDim, mediatexspecaa.MaxTexSmokeDim))
	fs.IntVar(&height, "height", mediatexspecaa.DefaultTexSmokeHeight, fmt.Sprintf("output sprite `height` in pixels (%d..%d)", mediatexspecaa.MinTexSmokeDim, mediatexspecaa.MaxTexSmokeDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexspecaa.MinTexSmokeDim, mediatexspecaa.MaxTexSmokeDim)
	fs.StringVar(&modeStr, "mode", string(mediatexspecaa.DefaultTexSmokeMode), "volumetric smoke `mode` ("+strings.Join(mediatexspecaa.ListTexSmokeModes(), ", ")+")")
	fs.Float64Var(&density, "density", mediatexspecaa.DefaultTexSmokeDensity, fmt.Sprintf("peak smoke opacity `density` (%g..%g)", mediatexspecaa.MinTexSmokeDensity, mediatexspecaa.MaxTexSmokeDensity))
	fs.Float64Var(&turbulence, "turbulence", mediatexspecaa.DefaultTexSmokeTurbulence, fmt.Sprintf("curl/fBm billow `turbulence` distortion (%g..%g)", mediatexspecaa.MinTexSmokeTurbulence, mediatexspecaa.MaxTexSmokeTurbulence))
	fs.Float64Var(&softness, "softness", mediatexspecaa.DefaultTexSmokeSoftness, fmt.Sprintf("outer edge feather `softness` (%g..%g)", mediatexspecaa.MinTexSmokeSoftness, mediatexspecaa.MaxTexSmokeSoftness))
	fs.Float64Var(&phase, "phase", mediatexspecaa.DefaultTexSmokePhase, "periodic swirling turbulence `phase` in [0, 1) (0.0 and 1.0 match bit-for-bit)")
	fs.StringVar(&lightColor, "light", mediatexspecaa.DefaultTexSmokeLightColor, "lit highlight smoke tint `#RRGGBB` hex color")
	fs.StringVar(&shadowColor, "shadow", mediatexspecaa.DefaultTexSmokeShadowColor, "shadowed underside smoke tint `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediatexspecaa.DefaultTexSmokeSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output volumetric smoke sprite PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex smoke takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex smoke requires -o <output.png>")
		}

		mode, err := mediatexspecaa.ParseTexSmokeMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tsmkCheckIntRange("width", width, mediatexspecaa.MinTexSmokeDim, mediatexspecaa.MaxTexSmokeDim); err != nil {
			return err
		}
		if err := tsmkCheckIntRange("height", height, mediatexspecaa.MinTexSmokeDim, mediatexspecaa.MaxTexSmokeDim); err != nil {
			return err
		}
		if err := tsmkCheckFloatRange("density", density, mediatexspecaa.MinTexSmokeDensity, mediatexspecaa.MaxTexSmokeDensity); err != nil {
			return err
		}
		if err := tsmkCheckFloatRange("turbulence", turbulence, mediatexspecaa.MinTexSmokeTurbulence, mediatexspecaa.MaxTexSmokeTurbulence); err != nil {
			return err
		}
		if err := tsmkCheckFloatRange("softness", softness, mediatexspecaa.MinTexSmokeSoftness, mediatexspecaa.MaxTexSmokeSoftness); err != nil {
			return err
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}

		opts := mediatexspecaa.TexSmokeOptions{
			Width:       width,
			Height:      height,
			Mode:        mode,
			Density:     density,
			Turbulence:  turbulence,
			Softness:    softness,
			Phase:       phase,
			LightColor:  lightColor,
			ShadowColor: shadowColor,
			Seed:        seed,
		}

		report, err := mediatexspecaa.GenerateTexSmokeFile(out, opts)
		if err != nil {
			return err
		}

		doc := tsmkResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texsmoke"},
			TexSmokeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, density=%.2f, phase=%.3f, meanAlpha=%.4f, peakAlpha=%.4f, borderMaxAlpha=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Density, report.Phase,
				report.MeanAlpha, report.PeakAlpha, report.BorderMaxAlpha)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsmkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsmkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
