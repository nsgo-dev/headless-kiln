package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexwearCommand = &clikit.Command{
	Name:    "texwear",
	Summary: "Synthesize procedural or curvature-driven PBR edge-wear, paint-chipping, scuff, and scratch masks",
	Define:  twrDefine,
}

type twrResult struct {
	clikit.Result
	mediatexwear.TexWearReport
}

func twrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexwear.DefaultTexWearOptions()
	var (
		inPath    string
		outPath   string
		width     int
		height    int
		style     string
		amount    float64
		contrast  float64
		scale     float64
		scratches float64
		invert    bool
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&inPath, "in", "", "optional input curvature, AO, or height mask `file`")
	fs.StringVar(&outPath, "o", "", "output grayscale wear mask PNG `file` (required)")
	fs.IntVar(&width, "width", defaults.Width, "output `width` in pixels when -in is omitted")
	fs.IntVar(&height, "height", defaults.Height, "output `height` in pixels when -in is omitted")
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, 1, 0)
	fs.StringVar(&style, "style", defaults.Style, "wear `style` (chips, scuffs, scratches, or rust-edge)")
	fs.Float64Var(&amount, "amount", defaults.Amount, "overall wear coverage `amount` (0..1)")
	fs.Float64Var(&contrast, "contrast", defaults.Contrast, "edge sharpness `contrast` (0=soft, 1=razor-sharp chips)")
	fs.Float64Var(&scale, "scale", defaults.Scale, "grunge and chip feature frequency `scale` (>0)")
	fs.Float64Var(&scratches, "scratches", defaults.ScratchAmount, "additive micro-scratch overlay weight (0..1)")
	fs.BoolVar(&invert, "invert", defaults.Invert, "invert the output wear mask")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic noise `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex wear takes flags only, got %d positional arguments", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("gen tex wear needs -o <output.png>")
		}
		if strings.TrimSpace(inPath) == "" {
			if width <= 0 {
				return clikit.Usagef("-width must be > 0, got %d", width)
			}
			if height <= 0 {
				return clikit.Usagef("-height must be > 0, got %d", height)
			}
		}
		if err := twrCheckRange("amount", amount, 0.0, 1.0); err != nil {
			return err
		}
		if err := twrCheckRange("contrast", contrast, 0.0, 1.0); err != nil {
			return err
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be > 0, got %v", scale)
		}
		if err := twrCheckRange("scratches", scratches, 0.0, 1.0); err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(style)) {
		case mediatexwear.TexWearStyleChips, mediatexwear.TexWearStyleScuffs, mediatexwear.TexWearStyleScratches, mediatexwear.TexWearStyleRustEdge:
		default:
			return clikit.Usagef("-style must be chips, scuffs, scratches, or rust-edge, got %q", style)
		}

		opts := mediatexwear.TexWearOptions{
			Width:         width,
			Height:        height,
			Style:         style,
			Amount:        amount,
			Contrast:      contrast,
			Scale:         scale,
			ScratchAmount: scratches,
			Invert:        invert,
			Seed:          seed,
		}

		report, err := mediatexwear.TexWearFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := twrResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texwear"},
			TexWearReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, amount=%.2f, contrast=%.2f, seed=%d, mask=%t, worn=%.3f, mean=%.3f)\n",
				report.Output, report.Width, report.Height, report.Style,
				report.Amount, report.Contrast, report.Seed,
				report.UsedInputMask, report.WornFraction, report.MeanValue)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twrCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
