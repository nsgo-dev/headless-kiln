package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgrimeCommand = &clikit.Command{
	Name:    "texgrime",
	Summary: "Synthesize procedural dirt, vertical drip streaks, ground splash, splatter, and soot grime masks or composite them onto an albedo texture",
	Define:  tgrmDefine,
}

type tgrmResult struct {
	clikit.Result
	mediatexheight2normal.TexGrimeReport
}

func tgrmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexheight2normal.DefaultTexGrimeOptions()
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
	fs.StringVar(&outPath, "o", "", "output grime mask or composited PNG `file` (required)")
	fs.IntVar(&width, "width", defaults.Width, "output mask `width` in pixels when -in is not given (1..4096)")
	fs.IntVar(&height, "height", defaults.Height, "output mask `height` in pixels when -in is not given (1..4096)")
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, 1, 4096)
	fs.StringVar(&style, "style", defaults.Style, "grime weathering `style` (streaks, ground, splatter or soot); kiln texweather adds rust, moss, dust or scratches to a texture")
	fs.Float64Var(&amount, "amount", defaults.Amount, "grime coverage and intensity `amount` (0..1)")
	fs.Float64Var(&scale, "scale", defaults.Scale, "procedural pattern frequency `scale` (>0)")
	fs.Float64Var(&streakLength, "streak-length", defaults.StreakLength, "vertical drip elongation `factor` for streaks style (0..1)")
	fs.StringVar(&colorHex, "color", defaults.Color, "grime tint `#RRGGBB` hex color when compositing onto -in")
	fs.BoolVar(&maskOnly, "mask-only", defaults.MaskOnly, "output grayscale grime mask even when -in is provided")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic noise `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex grime takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("gen tex grime requires -o <output.png>")
		}
		normStyle := strings.ToLower(strings.TrimSpace(style))
		switch normStyle {
		case "streaks", "ground", "splatter", "soot":
		default:
			return clikit.Usagef("-style must be streaks, ground, splatter or soot, got %q", style)
		}
		if strings.TrimSpace(inPath) == "" {
			if width < 1 || width > 4096 {
				return clikit.Usagef("-width must be between 1 and 4096, got %d", width)
			}
			if height < 1 || height > 4096 {
				return clikit.Usagef("-height must be between 1 and 4096, got %d", height)
			}
		}
		if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0.0 || amount > 1.0 {
			return clikit.Usagef("-amount must be between 0 and 1, got %v", amount)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0.0 {
			return clikit.Usagef("-scale must be greater than 0, got %v", scale)
		}
		if math.IsNaN(streakLength) || math.IsInf(streakLength, 0) || streakLength < 0.0 || streakLength > 1.0 {
			return clikit.Usagef("-streak-length must be between 0 and 1, got %v", streakLength)
		}
		trimmedColor := strings.TrimSpace(colorHex)
		if !tgrmValidHexColor(trimmedColor) {
			return clikit.Usagef("-color must be a #RRGGBB hex color, got %q", colorHex)
		}

		opts := mediatexheight2normal.TexGrimeOptions{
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

		report, err := mediatexheight2normal.TexGrimeFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tgrmResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texgrime"},
			TexGrimeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, amount=%.2f, seed=%d, composited=%t, grime=%.4f, mean=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Amount,
				report.Seed, report.Composited, report.GrimeFraction, report.MeanMask)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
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
