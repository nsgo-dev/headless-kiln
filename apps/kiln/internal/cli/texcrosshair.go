package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texcrosshairCommand = &command{
	name:    "texcrosshair",
	summary: "Generate anti-aliased SDF FPS/TPS HUD crosshair and tactical reticle PNGs",
	define:  tcrhDefine,
}

type tcrhResult struct {
	result
	media.TexCrosshairReport
}

func tcrhDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := media.DefaultTexCrosshairOptions()
	var (
		outPath      string
		size         int
		styleStr     string
		colorStr     string
		outlineColor string
		thickness    float64
		outline      float64
		gap          float64
		length       float64
		centerDot    bool
		asJSON       bool
	)

	fs.StringVar(&outPath, "out", "", "output transparent RGBA PNG `file` (required)")
	fs.IntVar(&size, "size", defaults.Size, "output square `size` in pixels (16..1024)")
	fs.StringVar(&styleStr, "style", defaults.Style, "reticle `style` ("+strings.Join(media.ListTexCrosshairStyles(), ", ")+")")
	fs.StringVar(&colorStr, "color", defaults.Color, "reticle fill hex `color` (#RRGGBB)")
	fs.StringVar(&outlineColor, "outline-color", defaults.OutlineColor, "contrast outline hex `color` (#RRGGBB)")
	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "bar or stroke `thickness` in pixels (> 0)")
	fs.Float64Var(&outline, "outline", defaults.Outline, "contrast outline `width` in pixels (>= 0; 0 disables outline)")
	fs.Float64Var(&gap, "gap", defaults.Gap, "center `gap` radius in pixels (>= 0)")
	fs.Float64Var(&length, "length", defaults.Length, "bar `length` or ring radius in pixels (> 0)")
	fs.BoolVar(&centerDot, "center-dot", defaults.CenterDot, "include center aiming dot")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texcrosshair takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texcrosshair requires -out <output.png>")
		}
		if size < 16 || size > 1024 {
			return usagef("-size must be in [16, 1024], got %d", size)
		}
		style, err := media.ParseTexCrosshairStyle(styleStr)
		if err != nil {
			return usagef("-style: %s", strings.TrimPrefix(err.Error(), "media: "))
		}
		if err := tcrhCheckHex("color", colorStr); err != nil {
			return err
		}
		if err := tcrhCheckHex("outline-color", outlineColor); err != nil {
			return err
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return usagef("-thickness must be > 0, got %v", thickness)
		}
		if math.IsNaN(outline) || math.IsInf(outline, 0) || outline < 0 {
			return usagef("-outline must be >= 0, got %v", outline)
		}
		if math.IsNaN(gap) || math.IsInf(gap, 0) || gap < 0 {
			return usagef("-gap must be >= 0, got %v", gap)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return usagef("-length must be > 0, got %v", length)
		}

		opts := media.TexCrosshairOptions{
			Size:         size,
			Style:        style,
			Color:        colorStr,
			OutlineColor: outlineColor,
			Thickness:    thickness,
			Outline:      outline,
			Gap:          gap,
			Length:       length,
			CenterDot:    centerDot,
		}

		report, err := media.TexCrosshairFile(outPath, opts)
		if err != nil {
			return err
		}

		doc := tcrhResult{
			result:             result{Version: jsonVersion, Command: "texcrosshair"},
			TexCrosshairReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s %dx%d, color=%s, thickness=%.2f, outline=%.2f, gap=%.2f, length=%.2f, dot=%t, opaque=%d)\n",
				report.Output, report.Style, report.Size, report.Size, report.Color,
				report.Thickness, report.Outline, report.Gap, report.Length, report.CenterDot, report.OpaquePixels)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tcrhCheckHex(name, s string) error {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 3 && len(raw) != 6 {
		return usagef("-%s must be a hex color (#RRGGBB), got %q", name, s)
	}
	for i := range len(raw) {
		c := raw[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return usagef("-%s must be a hex color (#RRGGBB), got %q", name, s)
		}
	}
	return nil
}
