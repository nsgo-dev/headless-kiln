package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgravelCommand = &clikit.Command{
	Name:    "texgravel",
	Summary: "Synthesize seamless procedural crushed gravel, river pebble, railway ballast, volcanic scree, beach shingle, crushed-limestone driveway, pea-shingle path and rail ballast PBR maps; kiln gen tex pebble makes more rounded stones",
	Define:  tgrvDefine,
	Out:     clikit.OutByStyle,
}

type tgrvResult struct {
	clikit.Result
	mediatexheight2normal.TexGravelReport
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

	fs.StringVar(&out, "o", "", "output primary gravel PNG `file`; with "+strings.Join(tgrvrStyleNames, ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale stone-vs-soil mask PNG `file`")
	fs.IntVar(&width, "width", mediatexheight2normal.DefaultTexGravelWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexheight2normal.MinTexGravelDim, mediatexheight2normal.MaxTexGravelDim))
	fs.IntVar(&height, "height", mediatexheight2normal.DefaultTexGravelHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexheight2normal.MinTexGravelDim, mediatexheight2normal.MaxTexGravelDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexheight2normal.MinTexGravelDim, mediatexheight2normal.MaxTexGravelDim)
	fs.StringVar(&styleStr, "style", string(mediatexheight2normal.DefaultTexGravelStyle), "gravel surface `style` ("+strings.Join(mediatexheight2normal.ListTexGravelStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexheight2normal.DefaultTexGravelMode), "primary output `mode` ("+strings.Join(mediatexheight2normal.ListTexGravelModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexheight2normal.DefaultTexGravelScale, fmt.Sprintf("primary stone grid `density` across tile (%d..%d)", mediatexheight2normal.MinTexGravelScale, mediatexheight2normal.MaxTexGravelScale))
	fs.Float64Var(&wet, "wet", mediatexheight2normal.DefaultTexGravelWet, fmt.Sprintf("surface `wetness` darkening albedo and lowering roughness (%g..%g)", mediatexheight2normal.MinTexGravelWet, mediatexheight2normal.MaxTexGravelWet))
	fs.StringVar(&color1, "color1", "", "primary stone `#RRGGBB` hex color (defaults to style palette)")
	fs.StringVar(&color2, "color2", "", "secondary stone `#RRGGBB` hex color (defaults to style palette)")
	fs.StringVar(&soilColor, "soil-color", "", "substrate soil or sand `#RRGGBB` hex color (defaults to style palette)")
	fs.Int64Var(&seed, "seed", mediatexheight2normal.DefaultTexGravelSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tgrvrVariant)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := clikit.CheckTextureOut(out, false); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex gravel takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex gravel requires -o <output.png>")
		}

		style, err := mediatexheight2normal.ParseTexGravelStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexheight2normal.ListTexGravelStyles(), tgrvrVariant), ", "), styleStr)
		}
		mode, err := mediatexheight2normal.ParseTexGravelMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tgrvCheckIntRange("width", width, mediatexheight2normal.MinTexGravelDim, mediatexheight2normal.MaxTexGravelDim); err != nil {
			return err
		}
		if err := tgrvCheckIntRange("height", height, mediatexheight2normal.MinTexGravelDim, mediatexheight2normal.MaxTexGravelDim); err != nil {
			return err
		}
		if err := tgrvCheckIntRange("scale", scale, mediatexheight2normal.MinTexGravelScale, mediatexheight2normal.MaxTexGravelScale); err != nil {
			return err
		}
		if err := tgrvCheckFloatRange("wet", wet, mediatexheight2normal.MinTexGravelWet, mediatexheight2normal.MaxTexGravelWet); err != nil {
			return err
		}

		opts := mediatexheight2normal.TexGravelOptions{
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

		report, err := mediatexheight2normal.GenerateTexGravelFile(out, opts)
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
