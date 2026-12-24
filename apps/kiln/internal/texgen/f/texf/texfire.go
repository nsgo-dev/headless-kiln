package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexfireCommand = &clikit.Command{
	Name:    "texfire",
	Summary: "Synthesize procedural flame tongue, fireball, plasma thruster, and cel-shaded wisp VFX sprites",
	Define:  tfirDefine,
}

type tfirResult struct {
	clikit.Result
	mediatexfoam.TexFireReport
}

func tfirDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		modeStr    string
		paletteStr string
		intensity  float64
		turbulence float64
		phase      float64
		alpha      bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", mediatexfoam.DefaultTexFireWidth, fmt.Sprintf("output sprite `width` in pixels (%d..%d)", mediatexfoam.MinTexFireDim, mediatexfoam.MaxTexFireDim))
	fs.IntVar(&height, "height", mediatexfoam.DefaultTexFireHeight, fmt.Sprintf("output sprite `height` in pixels (%d..%d)", mediatexfoam.MinTexFireDim, mediatexfoam.MaxTexFireDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexfoam.MinTexFireDim, mediatexfoam.MaxTexFireDim)
	fs.StringVar(&modeStr, "style", string(mediatexfoam.DefaultTexFireMode), "fire VFX sprite `style` ("+strings.Join(mediatexfoam.ListTexFireModes(), ", ")+")")
	fs.StringVar(&paletteStr, "palette", string(mediatexfoam.DefaultTexFirePalette), "temperature color `palette` ("+strings.Join(mediatexfoam.ListTexFirePalettes(), ", ")+")")
	fs.Float64Var(&intensity, "intensity", mediatexfoam.DefaultTexFireIntensity, fmt.Sprintf("brightness and core temperature `multiplier` (%g..%g)", mediatexfoam.MinTexFireIntensity, mediatexfoam.MaxTexFireIntensity))
	fs.Float64Var(&turbulence, "turbulence", mediatexfoam.DefaultTexFireTurbulence, fmt.Sprintf("turbulent upward fBm curl `distortion` (%g..%g)", mediatexfoam.MinTexFireTurbulence, mediatexfoam.MaxTexFireTurbulence))
	fs.Float64Var(&phase, "phase", mediatexfoam.DefaultTexFirePhase, "periodic rising turbulence `phase` in [0, 1) for seamless looping flipbooks")
	fs.BoolVar(&alpha, "alpha", mediatexfoam.DefaultTexFireAlpha, "write density to alpha channel (false outputs additive RGB on opaque black)")
	fs.Int64Var(&seed, "seed", mediatexfoam.DefaultTexFireSeed, "deterministic RNG `seed` for turbulence synthesis")
	fs.StringVar(&out, "o", "", "output fire VFX sprite PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex fire takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex fire requires -o <output.png>")
		}

		mode, err := mediatexfoam.ParseTexFireMode(modeStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		palette, err := mediatexfoam.ParseTexFirePalette(paletteStr)
		if err != nil {
			return clikit.Usagef("-palette: %v", err)
		}
		if err := tfirCheckIntRange("width", width, mediatexfoam.MinTexFireDim, mediatexfoam.MaxTexFireDim); err != nil {
			return err
		}
		if err := tfirCheckIntRange("height", height, mediatexfoam.MinTexFireDim, mediatexfoam.MaxTexFireDim); err != nil {
			return err
		}
		if err := tfirCheckFloatRange("intensity", intensity, mediatexfoam.MinTexFireIntensity, mediatexfoam.MaxTexFireIntensity); err != nil {
			return err
		}
		if err := tfirCheckFloatRange("turbulence", turbulence, mediatexfoam.MinTexFireTurbulence, mediatexfoam.MaxTexFireTurbulence); err != nil {
			return err
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}

		opts := mediatexfoam.TexFireOptions{
			Width:      width,
			Height:     height,
			Mode:       mode,
			Palette:    palette,
			Intensity:  intensity,
			Turbulence: turbulence,
			Phase:      phase,
			Alpha:      alpha,
			Seed:       seed,
		}

		report, err := mediatexfoam.GenerateTexFireFile(out, opts)
		if err != nil {
			return err
		}

		doc := tfirResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texfire"},
			TexFireReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, palette=%s, phase=%.4f, alpha=%t, mean=%.4f, peak=%.4f, borderMaxAlpha=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Palette, report.Phase, report.Alpha,
				report.MeanIntensity, report.PeakIntensity, report.BorderMaxAlpha)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tfirCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tfirCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
