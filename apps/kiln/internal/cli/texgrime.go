package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texgrimeCommand = &command{
	name:    "texgrime",
	summary: "Synthesize procedural dirt, vertical drip streaks, ground splash, splatter, and soot grime masks or composite them onto an albedo texture",
	define:  tgrmDefine,
}

type tgrmResult struct {
	result
	media.TexGrimeReport
}

func tgrmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := media.DefaultTexGrimeOptions()
	var (
		inPath       string
		outPath      string
		width        int
		height       int
		style        string
		amount       float64
		scale        float64
		streakLength float64
		colorHex     string
		maskOnly     bool
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&inPath, "in", "", "optional base albedo PNG or JPEG `file` to composite grime onto")
	fs.StringVar(&outPath, "out", "", "output grime mask or composited PNG `file` (required)")
	fs.IntVar(&width, "width", defaults.Width, "output mask `width` in pixels when -in is not given (1..4096)")
	fs.IntVar(&height, "height", defaults.Height, "output mask `height` in pixels when -in is not given (1..4096)")
	fs.StringVar(&style, "style", defaults.Style, "grime weathering `style` (streaks, ground, splatter or soot)")
	fs.Float64Var(&amount, "amount", defaults.Amount, "grime coverage and intensity `amount` (0..1)")
	fs.Float64Var(&scale, "scale", defaults.Scale, "procedural pattern frequency `scale` (>0)")
	fs.Float64Var(&streakLength, "streak-length", defaults.StreakLength, "vertical drip elongation `factor` for streaks style (0..1)")
	fs.StringVar(&colorHex, "color", defaults.Color, "grime tint `#RRGGBB` hex color when compositing onto -in")
	fs.BoolVar(&maskOnly, "mask-only", defaults.MaskOnly, "output grayscale grime mask even when -in is provided")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic noise `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texgrime takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texgrime requires -out <output.png>")
		}
		normStyle := strings.ToLower(strings.TrimSpace(style))
		switch normStyle {
		case "streaks", "ground", "splatter", "soot":
		default:
			return usagef("-style must be streaks, ground, splatter or soot, got %q", style)
		}
		if strings.TrimSpace(inPath) == "" {
			if width < 1 || width > 4096 {
				return usagef("-width must be between 1 and 4096, got %d", width)
			}
			if height < 1 || height > 4096 {
				return usagef("-height must be between 1 and 4096, got %d", height)
			}
		}
		if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0.0 || amount > 1.0 {
			return usagef("-amount must be between 0 and 1, got %v", amount)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0.0 {
			return usagef("-scale must be greater than 0, got %v", scale)
		}
		if math.IsNaN(streakLength) || math.IsInf(streakLength, 0) || streakLength < 0.0 || streakLength > 1.0 {
			return usagef("-streak-length must be between 0 and 1, got %v", streakLength)
		}
		trimmedColor := strings.TrimSpace(colorHex)
		if !tgrmValidHexColor(trimmedColor) {
			return usagef("-color must be a #RRGGBB hex color, got %q", colorHex)
		}

		opts := media.TexGrimeOptions{
			Width:        width,
			Height:       height,
			Style:        normStyle,
			Amount:       amount,
			Scale:        scale,
			StreakLength: streakLength,
			Color:        trimmedColor,
			MaskOnly:     maskOnly,
			Seed:         seed,
		}

		report, err := media.TexGrimeFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tgrmResult{
			result:         result{Version: jsonVersion, Command: "texgrime"},
			TexGrimeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, style=%s, amount=%.2f, seed=%d, composited=%t, grime=%.4f, mean=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Amount,
				report.Seed, report.Composited, report.GrimeFraction, report.MeanMask)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tgrmValidHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
