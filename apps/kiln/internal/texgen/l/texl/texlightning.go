package texl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexlightningCommand = &clikit.Command{
	Name:    "texlightning",
	Summary: "Synthesize procedural lightning bolt, forked electric arc, Tesla orb, and storm web VFX sprites",
	Define:  tltnDefine,
}

type tltnResult struct {
	clikit.Result
	mediatexmagic.TexLightningReport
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

	fs.IntVar(&width, "width", mediatexmagic.DefaultTexLightningWidth, fmt.Sprintf("output sprite `width` in pixels (%d..%d)", mediatexmagic.MinTexLightningDim, mediatexmagic.MaxTexLightningDim))
	fs.IntVar(&height, "height", mediatexmagic.DefaultTexLightningHeight, fmt.Sprintf("output sprite `height` in pixels (%d..%d)", mediatexmagic.MinTexLightningDim, mediatexmagic.MaxTexLightningDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexmagic.MinTexLightningDim, mediatexmagic.MaxTexLightningDim)
	fs.StringVar(&modeStr, "mode", string(mediatexmagic.DefaultTexLightningMode), "lightning VFX `mode` ("+strings.Join(mediatexmagic.ListTexLightningModes(), ", ")+")")
	fs.IntVar(&bolts, "bolts", mediatexmagic.DefaultTexLightningBolts, fmt.Sprintf("number of main discharge `bolts` (%d..%d)", mediatexmagic.MinTexLightningBolts, mediatexmagic.MaxTexLightningBolts))
	fs.IntVar(&branches, "branches", mediatexmagic.DefaultTexLightningBranches, fmt.Sprintf("number of forked secondary `branches` (%d..%d)", mediatexmagic.MinTexLightningBranches, mediatexmagic.MaxTexLightningBranches))
	fs.Float64Var(&jaggedness, "jaggedness", mediatexmagic.DefaultTexLightningJaggedness, fmt.Sprintf("midpoint-displacement zigzag `amplitude` (%g..%g)", mediatexmagic.MinTexLightningJaggedness, mediatexmagic.MaxTexLightningJaggedness))
	fs.Float64Var(&thickness, "thickness", mediatexmagic.DefaultTexLightningThickness, fmt.Sprintf("core white filament `width` in pixels (%g..%g)", mediatexmagic.MinTexLightningThickness, mediatexmagic.MaxTexLightningThickness))
	fs.Float64Var(&glow, "glow", mediatexmagic.DefaultTexLightningGlow, fmt.Sprintf("exponential outer corona glow `radius` in pixels (%g..%g)", mediatexmagic.MinTexLightningGlow, mediatexmagic.MaxTexLightningGlow))
	fs.StringVar(&color, "color", mediatexmagic.DefaultTexLightningColor, "corona glow `#RRGGBB` hex color")
	fs.BoolVar(&alpha, "alpha", mediatexmagic.DefaultTexLightningAlpha, "write intensity to alpha channel (false outputs additive RGB on opaque black)")
	fs.Int64Var(&seed, "seed", mediatexmagic.DefaultTexLightningSeed, "deterministic RNG `seed` for arc displacement")
	fs.StringVar(&out, "o", "", "output lightning VFX sprite PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex lightning takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex lightning requires -o <output.png>")
		}

		mode, err := mediatexmagic.ParseTexLightningMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tltnCheckIntRange("width", width, mediatexmagic.MinTexLightningDim, mediatexmagic.MaxTexLightningDim); err != nil {
			return err
		}
		if err := tltnCheckIntRange("height", height, mediatexmagic.MinTexLightningDim, mediatexmagic.MaxTexLightningDim); err != nil {
			return err
		}
		if err := tltnCheckIntRange("bolts", bolts, mediatexmagic.MinTexLightningBolts, mediatexmagic.MaxTexLightningBolts); err != nil {
			return err
		}
		if err := tltnCheckIntRange("branches", branches, mediatexmagic.MinTexLightningBranches, mediatexmagic.MaxTexLightningBranches); err != nil {
			return err
		}
		if err := tltnCheckFloatRange("jaggedness", jaggedness, mediatexmagic.MinTexLightningJaggedness, mediatexmagic.MaxTexLightningJaggedness); err != nil {
			return err
		}
		if err := tltnCheckFloatRange("thickness", thickness, mediatexmagic.MinTexLightningThickness, mediatexmagic.MaxTexLightningThickness); err != nil {
			return err
		}
		if err := tltnCheckFloatRange("glow", glow, mediatexmagic.MinTexLightningGlow, mediatexmagic.MaxTexLightningGlow); err != nil {
			return err
		}

		opts := mediatexmagic.TexLightningOptions{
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

		report, err := mediatexmagic.GenerateTexLightningFile(out, opts)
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
