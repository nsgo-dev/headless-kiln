package texn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexneonCommand = &clikit.Command{
	Name:    "texneon",
	Summary: "Synthesize procedural cyberpunk neon tube signboard, synthwave sunset/grid, glowing arrow, equalizer bar, and emblem emissive textures",
	Define:  tnonDefine,
}

type tnonResult struct {
	clikit.Result
	mediatexnormal2height.TexNeonReport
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

	fs.IntVar(&width, "width", mediatexnormal2height.DefaultTexNeonWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexnormal2height.MinTexNeonDim, mediatexnormal2height.MaxTexNeonDim))
	fs.IntVar(&height, "height", mediatexnormal2height.DefaultTexNeonHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexnormal2height.MinTexNeonDim, mediatexnormal2height.MaxTexNeonDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexnormal2height.MinTexNeonDim, mediatexnormal2height.MaxTexNeonDim)
	fs.StringVar(&modeStr, "mode", string(mediatexnormal2height.DefaultTexNeonMode), "neon sign `mode` ("+strings.Join(mediatexnormal2height.ListTexNeonModes(), ", ")+")")
	fs.StringVar(&paletteStr, "palette", string(mediatexnormal2height.DefaultTexNeonPalette), "dual-color neon `palette` ("+strings.Join(mediatexnormal2height.ListTexNeonPalettes(), ", ")+")")
	fs.Float64Var(&tubeWidth, "tube-width", mediatexnormal2height.DefaultTexNeonTubeWidth, fmt.Sprintf("neon glass tube core width in `pixels` (%g..%g)", mediatexnormal2height.MinTexNeonTubeWidth, mediatexnormal2height.MaxTexNeonTubeWidth))
	fs.Float64Var(&glow, "glow", mediatexnormal2height.DefaultTexNeonGlow, fmt.Sprintf("outer neon bloom spread `radius` in pixels (%g..%g)", mediatexnormal2height.MinTexNeonGlow, mediatexnormal2height.MaxTexNeonGlow))
	fs.StringVar(&primaryColor, "primary", "", "optional primary neon `#RRGGBB` hex color override")
	fs.StringVar(&secondaryColor, "secondary", "", "optional secondary neon `#RRGGBB` hex color override")
	fs.BoolVar(&transparent, "transparent", false, "render on a transparent alpha background for overlay decals")
	fs.Float64Var(&scanlines, "scanlines", mediatexnormal2height.DefaultTexNeonScanlines, fmt.Sprintf("holographic scanline modulation `strength` (%g..%g)", mediatexnormal2height.MinTexNeonScanlines, mediatexnormal2height.MaxTexNeonScanlines))
	fs.Int64Var(&seed, "seed", mediatexnormal2height.DefaultTexNeonSeed, "deterministic integer `seed` for tube flicker and segment accents")
	fs.StringVar(&out, "o", "", "output neon texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex neon takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex neon requires -o <output.png>")
		}

		mode, err := mediatexnormal2height.ParseTexNeonMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		palette, err := mediatexnormal2height.ParseTexNeonPalette(paletteStr)
		if err != nil {
			return clikit.Usagef("-palette: %v", err)
		}
		if err := tnonCheckIntRange("width", width, mediatexnormal2height.MinTexNeonDim, mediatexnormal2height.MaxTexNeonDim); err != nil {
			return err
		}
		if err := tnonCheckIntRange("height", height, mediatexnormal2height.MinTexNeonDim, mediatexnormal2height.MaxTexNeonDim); err != nil {
			return err
		}
		if err := tnonCheckFloatRange("tube-width", tubeWidth, mediatexnormal2height.MinTexNeonTubeWidth, mediatexnormal2height.MaxTexNeonTubeWidth); err != nil {
			return err
		}
		if err := tnonCheckFloatRange("glow", glow, mediatexnormal2height.MinTexNeonGlow, mediatexnormal2height.MaxTexNeonGlow); err != nil {
			return err
		}
		if err := tnonCheckFloatRange("scanlines", scanlines, mediatexnormal2height.MinTexNeonScanlines, mediatexnormal2height.MaxTexNeonScanlines); err != nil {
			return err
		}

		opts := mediatexnormal2height.TexNeonOptions{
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

		report, err := mediatexnormal2height.GenerateTexNeonFile(out, opts)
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
