package texcr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var TexcrosshairCommand = &clikit.Command{
	Name:    "texcrosshair",
	Summary: "Generate anti-aliased SDF FPS/TPS HUD crosshair and tactical reticle PNGs",
	Define:  tcrhDefine,
}

type tcrhResult struct {
	clikit.Result
	mediatexdelight.TexCrosshairReport
}

func tcrhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexdelight.DefaultTexCrosshairOptions()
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

	fs.StringVar(&outPath, "o", "", "output transparent RGBA PNG `file` (required)")
	fs.IntVar(&size, "size", defaults.Size, "output square `size` in pixels (16..1024)")
	fs.StringVar(&styleStr, "style", defaults.Style, "reticle `style` ("+strings.Join(mediatexdelight.ListTexCrosshairStyles(), ", ")+")")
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
			return clikit.Usagef("gen tex crosshair takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("gen tex crosshair requires -o <output.png>")
		}
		if size < 16 || size > 1024 {
			return clikit.Usagef("-size must be in [16, 1024], got %d", size)
		}
		style, err := mediatexdelight.ParseTexCrosshairStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %s", strings.TrimPrefix(err.Error(), "media: "))
		}
		if err := tcrhCheckHex("color", colorStr); err != nil {
			return err
		}
		if err := tcrhCheckHex("outline-color", outlineColor); err != nil {
			return err
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clikit.Usagef("-thickness must be > 0, got %v", thickness)
		}
		if math.IsNaN(outline) || math.IsInf(outline, 0) || outline < 0 {
			return clikit.Usagef("-outline must be >= 0, got %v", outline)
		}
		if math.IsNaN(gap) || math.IsInf(gap, 0) || gap < 0 {
			return clikit.Usagef("-gap must be >= 0, got %v", gap)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be > 0, got %v", length)
		}

		opts := mediatexdelight.TexCrosshairOptions{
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

		report, err := mediatexdelight.TexCrosshairFile(outPath, opts)
		if err != nil {
			return err
		}

		doc := tcrhResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texcrosshair"},
			TexCrosshairReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s %dx%d, color=%s, thickness=%.2f, outline=%.2f, gap=%.2f, length=%.2f, dot=%t, opaque=%d)\n",
				report.Output, report.Style, report.Size, report.Size, report.Color,
				report.Thickness, report.Outline, report.Gap, report.Length, report.CenterDot, report.OpaquePixels)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrhCheckHex(name, s string) error {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 3 && len(raw) != 6 {
		return clikit.Usagef("-%s must be a hex color (#RRGGBB), got %q", name, s)
	}
	for i := range len(raw) {
		c := raw[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return clikit.Usagef("-%s must be a hex color (#RRGGBB), got %q", name, s)
		}
	}
	return nil
}
