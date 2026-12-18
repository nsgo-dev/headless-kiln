package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexgravelCommand = &clikit.Command{
	Name:    "texgravel",
	Summary: "Synthesize seamless procedural crushed gravel, river pebble, railway ballast, volcanic scree, and beach shingle PBR maps",
	Define:  tgrvDefine,
}

type tgrvResult struct {
	clikit.Result
	media.TexGravelReport
}

func tgrvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		width        int
		height       int
		styleStr     string
		modeStr      string
		scale        int
		wet          float64
		color1       string
		color2       string
		soilColor    string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary gravel PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale stone-vs-soil mask PNG `file`")
	fs.IntVar(&width, "width", media.DefaultTexGravelWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexGravelDim, media.MaxTexGravelDim))
	fs.IntVar(&height, "height", media.DefaultTexGravelHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexGravelDim, media.MaxTexGravelDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexGravelStyle), "gravel surface `style` ("+strings.Join(media.ListTexGravelStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexGravelMode), "primary output `mode` ("+strings.Join(media.ListTexGravelModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexGravelScale, fmt.Sprintf("primary stone grid `density` across tile (%d..%d)", media.MinTexGravelScale, media.MaxTexGravelScale))
	fs.Float64Var(&wet, "wet", media.DefaultTexGravelWet, fmt.Sprintf("surface `wetness` darkening albedo and lowering roughness (%g..%g)", media.MinTexGravelWet, media.MaxTexGravelWet))
	fs.StringVar(&color1, "color1", "", "primary stone `#RRGGBB` hex color (defaults to style palette)")
	fs.StringVar(&color2, "color2", "", "secondary stone `#RRGGBB` hex color (defaults to style palette)")
	fs.StringVar(&soilColor, "soil-color", "", "substrate soil or sand `#RRGGBB` hex color (defaults to style palette)")
	fs.Int64Var(&seed, "seed", media.DefaultTexGravelSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texgravel takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texgravel requires -o <output.png>")
		}

		style, err := media.ParseTexGravelStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := media.ParseTexGravelMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tgrvCheckIntRange("width", width, media.MinTexGravelDim, media.MaxTexGravelDim); err != nil {
			return err
		}
		if err := tgrvCheckIntRange("height", height, media.MinTexGravelDim, media.MaxTexGravelDim); err != nil {
			return err
		}
		if err := tgrvCheckIntRange("scale", scale, media.MinTexGravelScale, media.MaxTexGravelScale); err != nil {
			return err
		}
		if err := tgrvCheckFloatRange("wet", wet, media.MinTexGravelWet, media.MaxTexGravelWet); err != nil {
			return err
		}

		opts := media.TexGravelOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Scale:        scale,
			Wet:          wet,
			Color1:       color1,
			Color2:       color2,
			SoilColor:    soilColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := media.GenerateTexGravelFile(out, opts)
		if err != nil {
			return err
		}

		doc := tgrvResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texgravel"},
			TexGravelReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, scale=%d, wet=%.2f, stones=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Scale, report.Wet, report.StoneFraction, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgrvCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tgrvCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
