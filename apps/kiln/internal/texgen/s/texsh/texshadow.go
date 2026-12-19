package texsh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexshadowCommand = &clikit.Command{
	Name:    "texshadow",
	Summary: "Generate drop shadows, outer glows and sticker outlines behind transparent 2D sprites and UI icons",
	Define:  tshdDefine,
}

type tshdResult struct {
	clikit.Result
	mediatexspecaa.TexShadowReport
}

func tshdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexspecaa.DefaultTexShadowOptions()
	var (
		inPath     string
		outPath    string
		offsetX    int
		offsetY    int
		blur       float64
		spread     int
		colorHex   string
		opacity    float64
		expand     bool
		shadowOnly bool
		asJSON     bool
	)

	fs.StringVar(&inPath, "in", "", "input transparent PNG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output PNG `file` (required)")
	fs.IntVar(&offsetX, "offset-x", defaults.OffsetX, "shadow horizontal displacement in `pixels` (0 for centered outer glow)")
	fs.IntVar(&offsetY, "offset-y", defaults.OffsetY, "shadow vertical displacement in `pixels` (0 for centered outer glow)")
	fs.Float64Var(&blur, "blur", defaults.Blur, "separable Gaussian blur sigma in `pixels` (>= 0)")
	fs.IntVar(&spread, "spread", defaults.Spread, "circular alpha dilation radius in `pixels` applied before blurring (>= 0)")
	fs.StringVar(&colorHex, "color", defaults.Color, "shadow or glow RGB hex `color` (#RRGGBB)")
	fs.Float64Var(&opacity, "opacity", defaults.Opacity, "shadow opacity multiplier in `[0..1]`")
	fs.BoolVar(&expand, "expand", defaults.Expand, "expand output canvas automatically so shadows are never clipped")
	fs.BoolVar(&shadowOnly, "shadow-only", defaults.ShadowOnly, "output only the shadow layer without compositing the sprite on top")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texshadow takes flags only, got %d positional arguments", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texshadow needs -in <input.png>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texshadow needs -out <output.png>")
		}
		if math.IsNaN(blur) || math.IsInf(blur, 0) || blur < 0 {
			return clikit.Usagef("-blur must be >= 0, got %v", blur)
		}
		if spread < 0 {
			return clikit.Usagef("-spread must be >= 0, got %d", spread)
		}
		if math.IsNaN(opacity) || math.IsInf(opacity, 0) || opacity < 0 || opacity > 1 {
			return clikit.Usagef("-opacity must be between 0 and 1, got %v", opacity)
		}
		trimmedColor := strings.TrimSpace(colorHex)
		if trimmedColor != "" && !tshdIsHexRGB(trimmedColor) {
			return clikit.Usagef("-color must be #RRGGBB, got %q", colorHex)
		}

		opts := mediatexspecaa.TexShadowOptions{
			OffsetX:    offsetX,
			OffsetY:    offsetY,
			Blur:       blur,
			Spread:     spread,
			Color:      trimmedColor,
			Opacity:    opacity,
			Expand:     expand,
			ShadowOnly: shadowOnly,
		}

		report, err := mediatexspecaa.TexShadowFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tshdResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texshadow"},
			TexShadowReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d->%dx%d, offset=%d,%d, blur=%.2f, spread=%d, color=%s, opacity=%.2f, shadowPixels=%d)\n",
				report.Output, report.SrcWidth, report.SrcHeight, report.OutWidth, report.OutHeight,
				report.OffsetX, report.OffsetY, report.Blur, report.Spread, report.Color, report.Opacity, report.ShadowPixels)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tshdIsHexRGB(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}
