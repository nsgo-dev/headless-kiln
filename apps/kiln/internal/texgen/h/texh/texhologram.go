package texh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexhologramCommand = &clikit.Command{
	Name:    "texhologram",
	Summary: "Synthesize procedural sci-fi hologram scanline, hex energy shield, HUD radar, matrix data-stream, and wiregrid textures",
	Define:  thlgDefine,
}

type thlgResult struct {
	clikit.Result
	mediatexmagic.TexHologramReport
}

func thlgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width       int
		height      int
		styleStr    string
		modeStr     string
		density     float64
		glitch      float64
		phase       float64
		colorHex    string
		accentHex   string
		seed        int64
		out         string
		outEmissive string
		outAlpha    string
		asJSON      bool
	)

	fs.IntVar(&width, "width", mediatexmagic.DefaultTexHologramWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexmagic.MinTexHologramDim, mediatexmagic.MaxTexHologramDim))
	fs.IntVar(&height, "height", mediatexmagic.DefaultTexHologramHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexmagic.MinTexHologramDim, mediatexmagic.MaxTexHologramDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexmagic.MinTexHologramDim, mediatexmagic.MaxTexHologramDim)
	fs.StringVar(&styleStr, "style", string(mediatexmagic.DefaultTexHologramStyle), "hologram `style` ("+strings.Join(mediatexmagic.ListTexHologramStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexmagic.DefaultTexHologramMode), "primary output `mode` ("+strings.Join(mediatexmagic.ListTexHologramModes(), ", ")+")")
	fs.Float64Var(&density, "density", mediatexmagic.DefaultTexHologramDensity, fmt.Sprintf("line, cell, or column `density` multiplier (%g..%g)", mediatexmagic.MinTexHologramDensity, mediatexmagic.MaxTexHologramDensity))
	fs.Float64Var(&glitch, "glitch", mediatexmagic.DefaultTexHologramGlitch, fmt.Sprintf("horizontal scanline tear and chromatic aberration `intensity` (%g..%g)", mediatexmagic.MinTexHologramGlitch, mediatexmagic.MaxTexHologramGlitch))
	fs.Float64Var(&phase, "phase", mediatexmagic.DefaultTexHologramPhase, fmt.Sprintf("animation scroll and pulse `phase` (%g..%g)", mediatexmagic.MinTexHologramPhase, mediatexmagic.MaxTexHologramPhase))
	fs.StringVar(&colorHex, "color", mediatexmagic.DefaultTexHologramColor, "primary hologram `#RRGGBB` hex RGB color")
	fs.StringVar(&accentHex, "accent-color", mediatexmagic.DefaultTexHologramAccentColor, "secondary highlight and glitch `#RRGGBB` hex RGB color")
	fs.Int64Var(&seed, "seed", mediatexmagic.DefaultTexHologramSeed, "deterministic integer `seed` for glitch bands, glyphs, and impact ripples")
	fs.StringVar(&out, "o", "", "primary output hologram texture PNG `file` (required)")
	fs.StringVar(&outEmissive, "out-emissive", "", "optional auxiliary opaque bloom-ready emissive PNG `file`")
	fs.StringVar(&outAlpha, "out-alpha", "", "optional auxiliary grayscale opacity/energy mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex hologram takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex hologram requires -o <output.png>")
		}

		style, err := mediatexmagic.ParseTexHologramStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := mediatexmagic.ParseTexHologramMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := thlgCheckIntRange("width", width, mediatexmagic.MinTexHologramDim, mediatexmagic.MaxTexHologramDim); err != nil {
			return err
		}
		if err := thlgCheckIntRange("height", height, mediatexmagic.MinTexHologramDim, mediatexmagic.MaxTexHologramDim); err != nil {
			return err
		}
		if err := thlgCheckFloatRange("density", density, mediatexmagic.MinTexHologramDensity, mediatexmagic.MaxTexHologramDensity); err != nil {
			return err
		}
		if err := thlgCheckFloatRange("glitch", glitch, mediatexmagic.MinTexHologramGlitch, mediatexmagic.MaxTexHologramGlitch); err != nil {
			return err
		}
		if err := thlgCheckFloatRange("phase", phase, mediatexmagic.MinTexHologramPhase, mediatexmagic.MaxTexHologramPhase); err != nil {
			return err
		}

		opts := mediatexmagic.TexHologramOptions{
			Width:       width,
			Height:      height,
			Style:       style,
			Mode:        mode,
			Density:     density,
			Glitch:      glitch,
			Phase:       phase,
			Color:       colorHex,
			AccentColor: accentHex,
			Seed:        seed,
		}
		paths := mediatexmagic.TexHologramOutputPaths{
			Primary:  out,
			Emissive: outEmissive,
			Alpha:    outAlpha,
		}

		report, err := mediatexmagic.GenerateTexHologramFiles(paths, opts)
		if err != nil {
			return err
		}

		doc := thlgResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texhologram"},
			TexHologramReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, phase=%.2f, coverage=%.3f, luma=%.4f, contrast=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Phase, report.Coverage, report.MeanLuminance, report.ContrastStdDev)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func thlgCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func thlgCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
