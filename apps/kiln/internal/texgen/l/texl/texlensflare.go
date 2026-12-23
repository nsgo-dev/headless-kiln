package texl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexlensflareCommand = &clikit.Command{
	Name:    "texlensflare",
	Summary: "Synthesize procedural optical lens-flare, sun starburst, anamorphic streak, bokeh, sparkle, and halo VFX sprites",
	Define:  tlflDefine,
}

type tlflResult struct {
	clikit.Result
	mediatexmagic.TexLensFlareReport
}

func tlflDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out         string
		size        int
		presetStr   string
		colorHex    string
		rays        int
		blades      int
		intensity   float64
		chromatic   float64
		transparent bool
		asJSON      bool
	)

	fs.StringVar(&out, "o", "", "output lens-flare PNG `file` (required)")
	fs.IntVar(&size, "size", mediatexmagic.DefaultTexLensFlareSize, fmt.Sprintf("square texture `size` in pixels (%d..%d)", mediatexmagic.MinTexLensFlareSize, mediatexmagic.MaxTexLensFlareSize))
	fs.StringVar(&presetStr, "preset", mediatexmagic.DefaultTexLensFlarePreset, "optical flare `preset` ("+strings.Join(mediatexmagic.ListTexLensFlarePresets(), ", ")+")")
	fs.StringVar(&colorHex, "color", "", "optional `#RRGGBB` primary tint override")
	fs.IntVar(&rays, "rays", mediatexmagic.DefaultTexLensFlareRays, fmt.Sprintf("diffraction starburst `count` for sun and sparkle (%d..%d)", mediatexmagic.MinTexLensFlareRays, mediatexmagic.MaxTexLensFlareRays))
	fs.IntVar(&blades, "blades", mediatexmagic.DefaultTexLensFlareBlades, fmt.Sprintf("aperture polygon `sides` for bokeh (%d..%d)", mediatexmagic.MinTexLensFlareBlades, mediatexmagic.MaxTexLensFlareBlades))
	fs.Float64Var(&intensity, "intensity", mediatexmagic.DefaultTexLensFlareIntensity, "optical brightness `multiplier` (> 0)")
	fs.Float64Var(&chromatic, "chromatic", mediatexmagic.DefaultTexLensFlareChromatic, fmt.Sprintf("rainbow dispersion `strength` on halos and rings (%g..%g)", mediatexmagic.MinTexLensFlareChromatic, mediatexmagic.MaxTexLensFlareChromatic))
	fs.BoolVar(&transparent, "transparent", false, "encode flare intensity into alpha for standard alpha-blended quads instead of additive RGB on black")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex lensflare takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex lensflare requires -o <output.png>")
		}
		if size < mediatexmagic.MinTexLensFlareSize || size > mediatexmagic.MaxTexLensFlareSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", mediatexmagic.MinTexLensFlareSize, mediatexmagic.MaxTexLensFlareSize, size)
		}
		preset, err := mediatexmagic.ParseTexLensFlarePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if rays < mediatexmagic.MinTexLensFlareRays || rays > mediatexmagic.MaxTexLensFlareRays {
			return clikit.Usagef("-rays must be between %d and %d, got %d", mediatexmagic.MinTexLensFlareRays, mediatexmagic.MaxTexLensFlareRays, rays)
		}
		if blades < mediatexmagic.MinTexLensFlareBlades || blades > mediatexmagic.MaxTexLensFlareBlades {
			return clikit.Usagef("-blades must be between %d and %d, got %d", mediatexmagic.MinTexLensFlareBlades, mediatexmagic.MaxTexLensFlareBlades, blades)
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity <= 0 {
			return clikit.Usagef("-intensity must be finite and > 0, got %v", intensity)
		}
		if math.IsNaN(chromatic) || math.IsInf(chromatic, 0) || chromatic < mediatexmagic.MinTexLensFlareChromatic || chromatic > mediatexmagic.MaxTexLensFlareChromatic {
			return clikit.Usagef("-chromatic must be between %g and %g, got %v", mediatexmagic.MinTexLensFlareChromatic, mediatexmagic.MaxTexLensFlareChromatic, chromatic)
		}
		if err := tlflCheckHex("color", colorHex); err != nil {
			return err
		}

		opts := mediatexmagic.TexLensFlareOptions{
			Size:          size,
			Preset:        preset,
			Color:         strings.TrimSpace(colorHex),
			Rays:          rays,
			Blades:        blades,
			Intensity:     intensity,
			Chromatic:     chromatic,
			TransparentBg: transparent,
		}

		report, err := mediatexmagic.TexLensFlareFile(out, opts)
		if err != nil {
			return err
		}

		doc := tlflResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texlensflare"},
			TexLensFlareReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, rays=%d, blades=%d, intensity=%.2f, transparent=%t, peakLuma=%.4f, meanLuma=%.4f)\n",
				report.Output, report.Size, report.Size, report.Preset,
				report.Rays, report.Blades, report.Intensity, report.TransparentBg,
				report.PeakLuma, report.MeanLuma)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlflCheckHex(name, raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return clikit.Usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	for i := 0; i < 6; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return clikit.Usagef("-%s must be #RRGGBB, got %q", name, raw)
		}
	}
	return nil
}
