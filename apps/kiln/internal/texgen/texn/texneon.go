package texn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexneonCommand = &clikit.Command{
	Name:    "texneon",
	Summary: "Synthesize procedural cyberpunk neon tube signboard, synthwave sunset/grid, glowing arrow, equalizer bar, and emblem emissive textures",
	Define:  tnonDefine,
}

type tnonResult struct {
	clikit.Result
	media.TexNeonReport
}

func tnonDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width          int
		height         int
		modeStr        string
		paletteStr     string
		tubeWidth      float64
		glow           float64
		primaryColor   string
		secondaryColor string
		transparent    bool
		scanlines      float64
		seed           int64
		out            string
		asJSON         bool
	)

	fs.IntVar(&width, "width", media.DefaultTexNeonWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexNeonDim, media.MaxTexNeonDim))
	fs.IntVar(&height, "height", media.DefaultTexNeonHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexNeonDim, media.MaxTexNeonDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexNeonMode), "neon sign `mode` ("+strings.Join(media.ListTexNeonModes(), ", ")+")")
	fs.StringVar(&paletteStr, "palette", string(media.DefaultTexNeonPalette), "dual-color neon `palette` ("+strings.Join(media.ListTexNeonPalettes(), ", ")+")")
	fs.Float64Var(&tubeWidth, "tube-width", media.DefaultTexNeonTubeWidth, fmt.Sprintf("neon glass tube core width in `pixels` (%g..%g)", media.MinTexNeonTubeWidth, media.MaxTexNeonTubeWidth))
	fs.Float64Var(&glow, "glow", media.DefaultTexNeonGlow, fmt.Sprintf("outer neon bloom spread `radius` in pixels (%g..%g)", media.MinTexNeonGlow, media.MaxTexNeonGlow))
	fs.StringVar(&primaryColor, "primary", "", "optional primary neon `#RRGGBB` hex color override")
	fs.StringVar(&secondaryColor, "secondary", "", "optional secondary neon `#RRGGBB` hex color override")
	fs.BoolVar(&transparent, "transparent", false, "render on a transparent alpha background for overlay decals")
	fs.Float64Var(&scanlines, "scanlines", media.DefaultTexNeonScanlines, fmt.Sprintf("holographic scanline modulation `strength` (%g..%g)", media.MinTexNeonScanlines, media.MaxTexNeonScanlines))
	fs.Int64Var(&seed, "seed", media.DefaultTexNeonSeed, "deterministic integer `seed` for tube flicker and segment accents")
	fs.StringVar(&out, "o", "", "output neon texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texneon takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texneon requires -o <output.png>")
		}

		mode, err := media.ParseTexNeonMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		palette, err := media.ParseTexNeonPalette(paletteStr)
		if err != nil {
			return clikit.Usagef("-palette: %v", err)
		}
		if err := tnonCheckIntRange("width", width, media.MinTexNeonDim, media.MaxTexNeonDim); err != nil {
			return err
		}
		if err := tnonCheckIntRange("height", height, media.MinTexNeonDim, media.MaxTexNeonDim); err != nil {
			return err
		}
		if err := tnonCheckFloatRange("tube-width", tubeWidth, media.MinTexNeonTubeWidth, media.MaxTexNeonTubeWidth); err != nil {
			return err
		}
		if err := tnonCheckFloatRange("glow", glow, media.MinTexNeonGlow, media.MaxTexNeonGlow); err != nil {
			return err
		}
		if err := tnonCheckFloatRange("scanlines", scanlines, media.MinTexNeonScanlines, media.MaxTexNeonScanlines); err != nil {
			return err
		}

		opts := media.TexNeonOptions{
			Width:          width,
			Height:         height,
			Mode:           mode,
			Palette:        palette,
			TubeWidth:      tubeWidth,
			Glow:           glow,
			PrimaryColor:   primaryColor,
			SecondaryColor: secondaryColor,
			Transparent:    transparent,
			Scanlines:      scanlines,
			Seed:           seed,
		}

		report, err := media.GenerateTexNeonFile(out, opts)
		if err != nil {
			return err
		}

		doc := tnonResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texneon"},
			TexNeonReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, palette=%s, coverage=%.4f, meanLuma=%.4f, peakLuma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Palette,
				report.TubeCoverage, report.MeanLuminance, report.PeakLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tnonCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tnonCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
