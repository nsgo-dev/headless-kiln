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
	Summary: "Outline a transparent sprite or icon, smooth, pixel-perfect or as an inner rim, with an outer glow and a blurred drop shadow, or write the shadow alone",
	Note:    "For a drop shadow without an outline, give -outline-width 0 with the -shadow flags; for the shadow as a layer of its own, -shadow-only.",
	Define:  clikit.OneInput(toutDefine),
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
		mode          string
		feather       float64
		outlineOnly   bool
		glowRadius    float64
		glowColor     string
		glowIntensity float64
		shadowDX      int
		shadowDY      int
		shadowBlur    float64
		shadowColor   string
		shadowOpacity float64
		shadowSpread  int
		shadowOnly    bool
		expand        bool
		out           string
		asJSON        bool
	)
	fs.IntVar(&alphaCutoff, "alpha-threshold", 128, "minimum alpha `value` (0..255) treated as foreground")
	fs.Float64Var(&outlineWidth, "outline-width", 2.0, "outline width in `pixels` (0..512), rounded up to whole pixels in the pixel modes")
	fs.StringVar(&outlineColor, "outline-color", "#000000", "outline hex `color` (#RRGGBB or #RRGGBBAA)")
	fs.StringVar(&mode, "mode", mediatexpixelscale.TexOutlineRound, "outline `mode`: round is smooth, pixel4 and pixel8 are hard whole pixels for pixel art, without and with diagonal steps, and inner is a smooth rim inside the sprite")
	fs.Float64Var(&feather, "feather", 1, "how many `pixels` the edge of a round or inner outline fades over, centred on -outline-width (0..16, 0 is a hard edge)")
	fs.BoolVar(&outlineOnly, "outline-only", false, "write the outline without the sprite, such as for a separate layer; takes no glow or shadow")
	fs.Float64Var(&glowRadius, "glow-radius", 0.0, "outer radial glow radius in `pixels` (0..64)")
	fs.StringVar(&glowColor, "glow-color", "#ffdd44", "outer glow hex `color` (#RRGGBB or #RRGGBBAA)")
	fs.Float64Var(&glowIntensity, "glow-intensity", 0.8, "outer glow `intensity` multiplier (0..2)")
	fs.IntVar(&shadowDX, "shadow-dx", 0, "drop shadow horizontal offset in `pixels`")
	fs.IntVar(&shadowDY, "shadow-dy", 0, "drop shadow vertical offset in `pixels`")
	fs.Float64Var(&shadowBlur, "shadow-blur", 0.0, "drop shadow Gaussian blur radius in `pixels`, 2.5 times its standard deviation (0..256)")
	fs.StringVar(&shadowColor, "shadow-color", "#000000", "drop shadow hex `color` (#RRGGBB or #RRGGBBAA)")
	fs.Float64Var(&shadowOpacity, "shadow-opacity", 0.5, "drop shadow `opacity` (0..1)")
	fs.IntVar(&shadowSpread, "shadow-spread", 0, "grow the drop shadow by this many `pixels` before the blur (0..128)")
	fs.BoolVar(&shadowOnly, "shadow-only", false, "write the drop shadow without the sprite and its outline, such as for a separate layer; takes no glow")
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
		if err := toutCheckFlagRange("outline-width", outlineWidth, 0.0, 512.0); err != nil {
			return err
		}
		if _, err := mediatexpixelscale.ParseTexOutlineMode(mode); err != nil {
			return clikit.Usagef("-%v", err)
		}
		if err := toutCheckFlagRange("feather", feather, 0.0, 16.0); err != nil {
			return err
		}
		if shadowOnly {
			outlineSet := false
			fs.Visit(func(f *flag.Flag) { outlineSet = outlineSet || f.Name == "outline-width" && outlineWidth > 0 })
			if outlineSet || outlineOnly || glowRadius > 0 {
				return clikit.Usagef("-shadow-only draws the drop shadow alone: drop the outline and glow flags")
			}
		}
		if outlineOnly && (glowRadius > 0 || shadowDX != 0 || shadowDY != 0 || shadowBlur > 0 || shadowSpread > 0) {
			return clikit.Usagef("-outline-only draws the outline alone: drop the glow and shadow flags")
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
		if err := toutCheckFlagRange("shadow-blur", shadowBlur, 0.0, mediatexpixelscale.TexOutlineMaxShadowBlur); err != nil {
			return err
		}
		if err := toutCheckFlagRange("shadow-spread", float64(shadowSpread), 0, mediatexpixelscale.TexOutlineMaxShadowSpread); err != nil {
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
		opts.Mode = mode
		opts.Feather = feather
		opts.OutlineOnly = outlineOnly
		opts.GlowRadius = glowRadius
		opts.GlowColor = glowColor
		opts.GlowIntensity = glowIntensity
		opts.ShadowDX = shadowDX
		opts.ShadowDY = shadowDY
		opts.ShadowBlur = shadowBlur
		opts.ShadowColor = shadowColor
		opts.ShadowOpacity = shadowOpacity
		opts.ShadowSpread = shadowSpread
		opts.ShadowOnly = shadowOnly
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
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, mode=%s, outline=%.2f, glow=%.2f, shadow=%t, +%d px)\n",
				report.Output, report.WidthBefore, report.HeightBefore, report.WidthAfter, report.HeightAfter,
				report.Mode, report.OutlineWidth, report.GlowRadius, report.HasShadow, report.PixelsAdded)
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
