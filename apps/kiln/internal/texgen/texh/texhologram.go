package texh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexhologramCommand = &clikit.Command{
	Name:    "texhologram",
	Summary: "Synthesize procedural sci-fi hologram scanline, hex energy shield, HUD radar, matrix data-stream, and wiregrid textures",
	Define:  thlgDefine,
}

type thlgResult struct {
	clikit.Result
	media.TexHologramReport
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

	fs.IntVar(&width, "width", media.DefaultTexHologramWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexHologramDim, media.MaxTexHologramDim))
	fs.IntVar(&height, "height", media.DefaultTexHologramHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexHologramDim, media.MaxTexHologramDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexHologramStyle), "hologram `style` ("+strings.Join(media.ListTexHologramStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexHologramMode), "primary output `mode` ("+strings.Join(media.ListTexHologramModes(), ", ")+")")
	fs.Float64Var(&density, "density", media.DefaultTexHologramDensity, fmt.Sprintf("line, cell, or column `density` multiplier (%g..%g)", media.MinTexHologramDensity, media.MaxTexHologramDensity))
	fs.Float64Var(&glitch, "glitch", media.DefaultTexHologramGlitch, fmt.Sprintf("horizontal scanline tear and chromatic aberration `intensity` (%g..%g)", media.MinTexHologramGlitch, media.MaxTexHologramGlitch))
	fs.Float64Var(&phase, "phase", media.DefaultTexHologramPhase, fmt.Sprintf("animation scroll and pulse `phase` (%g..%g)", media.MinTexHologramPhase, media.MaxTexHologramPhase))
	fs.StringVar(&colorHex, "color", media.DefaultTexHologramColor, "primary hologram `#RRGGBB` hex RGB `color`")
	fs.StringVar(&accentHex, "accent-color", media.DefaultTexHologramAccentColor, "secondary highlight and glitch `#RRGGBB` hex RGB `color`")
	fs.Int64Var(&seed, "seed", media.DefaultTexHologramSeed, "deterministic integer `seed` for glitch bands, glyphs, and impact ripples")
	fs.StringVar(&out, "o", "", "primary output hologram texture PNG `file` (required)")
	fs.StringVar(&outEmissive, "out-emissive", "", "optional auxiliary opaque bloom-ready emissive PNG `file`")
	fs.StringVar(&outAlpha, "out-alpha", "", "optional auxiliary grayscale opacity/energy mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texhologram takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texhologram requires -o <output.png>")
		}

		style, err := media.ParseTexHologramStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := media.ParseTexHologramMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := thlgCheckIntRange("width", width, media.MinTexHologramDim, media.MaxTexHologramDim); err != nil {
			return err
		}
		if err := thlgCheckIntRange("height", height, media.MinTexHologramDim, media.MaxTexHologramDim); err != nil {
			return err
		}
		if err := thlgCheckFloatRange("density", density, media.MinTexHologramDensity, media.MaxTexHologramDensity); err != nil {
			return err
		}
		if err := thlgCheckFloatRange("glitch", glitch, media.MinTexHologramGlitch, media.MaxTexHologramGlitch); err != nil {
			return err
		}
		if err := thlgCheckFloatRange("phase", phase, media.MinTexHologramPhase, media.MaxTexHologramPhase); err != nil {
			return err
		}

		opts := media.TexHologramOptions{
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
		paths := media.TexHologramOutputPaths{
			Primary:  out,
			Emissive: outEmissive,
			Alpha:    outAlpha,
		}

		report, err := media.GenerateTexHologramFiles(paths, opts)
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
