package texo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexoutlineCommand = &clikit.Command{
	Name:    "texoutline",
	Args:    "<input-image>",
	Summary: "Add solid antialiased outline, radial outer glow and blurred drop shadow to transparent sprites or icons",
	Define:  toutDefine,
}

type toutResult struct {
	clikit.Result
	mediatexpixelscale.TexOutlineReport
}

func toutDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		alphaCutoff   int
		outlineWidth  float64
		outlineColor  string
		glowRadius    float64
		glowColor     string
		glowIntensity float64
		shadowDX      int
		shadowDY      int
		shadowBlur    float64
		shadowColor   string
		shadowOpacity float64
		expand        bool
		out           string
		asJSON        bool
	)
	fs.IntVar(&alphaCutoff, "alpha-threshold", 128, "minimum alpha `value` (0..255) treated as foreground")
	fs.Float64Var(&outlineWidth, "outline-width", 2.0, "solid outline width in `pixels` (0..64)")
	fs.StringVar(&outlineColor, "outline-color", "#000000", "outline hex `color` (#RRGGBB or #RRGGBBAA)")
	fs.Float64Var(&glowRadius, "glow-radius", 0.0, "outer radial glow radius in `pixels` (0..64)")
	fs.StringVar(&glowColor, "glow-color", "#ffdd44", "outer glow hex `color` (#RRGGBB or #RRGGBBAA)")
	fs.Float64Var(&glowIntensity, "glow-intensity", 0.8, "outer glow `intensity` multiplier (0..2)")
	fs.IntVar(&shadowDX, "shadow-dx", 0, "drop shadow horizontal offset in `pixels`")
	fs.IntVar(&shadowDY, "shadow-dy", 0, "drop shadow vertical offset in `pixels`")
	fs.Float64Var(&shadowBlur, "shadow-blur", 0.0, "drop shadow Gaussian blur radius in `pixels` (0..32)")
	fs.StringVar(&shadowColor, "shadow-color", "#000000", "drop shadow hex `color` (#RRGGBB or #RRGGBBAA)")
	fs.Float64Var(&shadowOpacity, "shadow-opacity", 0.5, "drop shadow `opacity` (0..1)")
	fs.BoolVar(&expand, "expand", false, "auto-pad the canvas so outline, glow and shadow never clip")
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texoutline takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texoutline needs -o <output-image>")
		}
		if alphaCutoff < 0 || alphaCutoff > 255 {
			return clikit.Usagef("-alpha-threshold must be between 0 and 255, got %d", alphaCutoff)
		}
		if err := toutCheckFlagRange("outline-width", outlineWidth, 0.0, 64.0); err != nil {
			return err
		}
		if _, err := mediatexpixelscale.ParseTexOutlineColor(outlineColor); err != nil {
			return clikit.Usagef("-outline-color: %v", err)
		}
		if err := toutCheckFlagRange("glow-radius", glowRadius, 0.0, 64.0); err != nil {
			return err
		}
		if _, err := mediatexpixelscale.ParseTexOutlineColor(glowColor); err != nil {
			return clikit.Usagef("-glow-color: %v", err)
		}
		if err := toutCheckFlagRange("glow-intensity", glowIntensity, 0.0, 2.0); err != nil {
			return err
		}
		if err := toutCheckFlagRange("shadow-blur", shadowBlur, 0.0, 32.0); err != nil {
			return err
		}
		if _, err := mediatexpixelscale.ParseTexOutlineColor(shadowColor); err != nil {
			return clikit.Usagef("-shadow-color: %v", err)
		}
		if err := toutCheckFlagRange("shadow-opacity", shadowOpacity, 0.0, 1.0); err != nil {
			return err
		}

		opts := mediatexpixelscale.DefaultTexOutlineOptions()
		opts.AlphaCutoff = uint8(alphaCutoff)
		opts.OutlineWidth = outlineWidth
		opts.OutlineColor = outlineColor
		opts.GlowRadius = glowRadius
		opts.GlowColor = glowColor
		opts.GlowIntensity = glowIntensity
		opts.ShadowDX = shadowDX
		opts.ShadowDY = shadowDY
		opts.ShadowBlur = shadowBlur
		opts.ShadowColor = shadowColor
		opts.ShadowOpacity = shadowOpacity
		opts.Expand = expand

		report, err := mediatexpixelscale.ApplyTextureOutlineFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := toutResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texoutline"},
			TexOutlineReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, outline=%.2f, glow=%.2f, shadow=%t, +%d px)\n",
				report.Output, report.WidthBefore, report.HeightBefore, report.WidthAfter, report.HeightAfter,
				report.OutlineWidth, report.GlowRadius, report.HasShadow, report.PixelsAdded)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func toutCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
