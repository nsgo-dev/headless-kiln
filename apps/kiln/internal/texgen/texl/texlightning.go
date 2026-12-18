package texl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexlightningCommand = &clikit.Command{
	Name:    "texlightning",
	Summary: "Synthesize procedural lightning bolt, forked electric arc, Tesla orb, and storm web VFX sprites",
	Define:  tltnDefine,
}

type tltnResult struct {
	clikit.Result
	media.TexLightningReport
}

func tltnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		modeStr    string
		bolts      int
		branches   int
		jaggedness float64
		thickness  float64
		glow       float64
		color      string
		alpha      bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", media.DefaultTexLightningWidth, fmt.Sprintf("output sprite `width` in pixels (%d..%d)", media.MinTexLightningDim, media.MaxTexLightningDim))
	fs.IntVar(&height, "height", media.DefaultTexLightningHeight, fmt.Sprintf("output sprite `height` in pixels (%d..%d)", media.MinTexLightningDim, media.MaxTexLightningDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexLightningMode), "lightning VFX `mode` ("+strings.Join(media.ListTexLightningModes(), ", ")+")")
	fs.IntVar(&bolts, "bolts", media.DefaultTexLightningBolts, fmt.Sprintf("number of main discharge `bolts` (%d..%d)", media.MinTexLightningBolts, media.MaxTexLightningBolts))
	fs.IntVar(&branches, "branches", media.DefaultTexLightningBranches, fmt.Sprintf("number of forked secondary `branches` (%d..%d)", media.MinTexLightningBranches, media.MaxTexLightningBranches))
	fs.Float64Var(&jaggedness, "jaggedness", media.DefaultTexLightningJaggedness, fmt.Sprintf("midpoint-displacement zigzag `amplitude` (%g..%g)", media.MinTexLightningJaggedness, media.MaxTexLightningJaggedness))
	fs.Float64Var(&thickness, "thickness", media.DefaultTexLightningThickness, fmt.Sprintf("core white filament `width` in pixels (%g..%g)", media.MinTexLightningThickness, media.MaxTexLightningThickness))
	fs.Float64Var(&glow, "glow", media.DefaultTexLightningGlow, fmt.Sprintf("exponential outer corona glow `radius` in pixels (%g..%g)", media.MinTexLightningGlow, media.MaxTexLightningGlow))
	fs.StringVar(&color, "color", media.DefaultTexLightningColor, "corona glow `#RRGGBB` hex color")
	fs.BoolVar(&alpha, "alpha", media.DefaultTexLightningAlpha, "write intensity to alpha channel (false outputs additive RGB on opaque black)")
	fs.Int64Var(&seed, "seed", media.DefaultTexLightningSeed, "deterministic RNG `seed` for arc displacement")
	fs.StringVar(&out, "o", "", "output lightning VFX sprite PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texlightning takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texlightning requires -o <output.png>")
		}

		mode, err := media.ParseTexLightningMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tltnCheckIntRange("width", width, media.MinTexLightningDim, media.MaxTexLightningDim); err != nil {
			return err
		}
		if err := tltnCheckIntRange("height", height, media.MinTexLightningDim, media.MaxTexLightningDim); err != nil {
			return err
		}
		if err := tltnCheckIntRange("bolts", bolts, media.MinTexLightningBolts, media.MaxTexLightningBolts); err != nil {
			return err
		}
		if err := tltnCheckIntRange("branches", branches, media.MinTexLightningBranches, media.MaxTexLightningBranches); err != nil {
			return err
		}
		if err := tltnCheckFloatRange("jaggedness", jaggedness, media.MinTexLightningJaggedness, media.MaxTexLightningJaggedness); err != nil {
			return err
		}
		if err := tltnCheckFloatRange("thickness", thickness, media.MinTexLightningThickness, media.MaxTexLightningThickness); err != nil {
			return err
		}
		if err := tltnCheckFloatRange("glow", glow, media.MinTexLightningGlow, media.MaxTexLightningGlow); err != nil {
			return err
		}

		opts := media.TexLightningOptions{
			Width:      width,
			Height:     height,
			Mode:       mode,
			Bolts:      bolts,
			Branches:   branches,
			Jaggedness: jaggedness,
			Thickness:  thickness,
			Glow:       glow,
			Color:      color,
			Alpha:      alpha,
			Seed:       seed,
		}

		report, err := media.GenerateTexLightningFile(out, opts)
		if err != nil {
			return err
		}

		doc := tltnResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texlightning"},
			TexLightningReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, bolts=%d, segments=%d, alpha=%t, mean=%.4f, peak=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Bolts,
				report.SegmentsDrawn, report.Alpha, report.MeanIntensity, report.PeakIntensity)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tltnCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tltnCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
