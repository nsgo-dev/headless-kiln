package texsl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexslateCommand = &clikit.Command{
	Name:    "texslate",
	Summary: "Synthesize seamless procedural cleaved slate, hexagonal basalt, shale cliff, obsidian and slate tile, or five PBR maps of slate floors, ashlar, multicolor or honed, and of slate, red canyon and shale cliffs; kiln gen tex sandstone makes other canyon rock",
	Define:  tsltDefine,
	Out:     clikit.OutByStyle,
}

type tsltResult struct {
	clikit.Result
	mediatexspecaa.TexSlateReport
}

// tsltVariants are the generators merged into gen tex slate.
var tsltVariants = []clikit.Variant{tsltfVariant, tsltcVariant}

func tsltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		styleStr     string
		modeStr      string
		scale        int
		sharpness    float64
		color1       string
		color2       string
		seed         int64
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexspecaa.DefaultTexSlateWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexspecaa.MinTexSlateDim, mediatexspecaa.MaxTexSlateDim))
	fs.IntVar(&height, "height", mediatexspecaa.DefaultTexSlateHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexspecaa.MinTexSlateDim, mediatexspecaa.MaxTexSlateDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexspecaa.MinTexSlateDim, mediatexspecaa.MaxTexSlateDim)
	fs.StringVar(&styleStr, "style", string(mediatexspecaa.DefaultTexSlateStyle), "dark rock and slate `style` ("+strings.Join(mediatexspecaa.ListTexSlateStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexspecaa.DefaultTexSlateMode), "primary output `mode` ("+strings.Join(mediatexspecaa.ListTexSlateModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexspecaa.DefaultTexSlateScale, fmt.Sprintf("fracture or column spatial `frequency` (%d..%d)", mediatexspecaa.MinTexSlateScale, mediatexspecaa.MaxTexSlateScale))
	fs.Float64Var(&sharpness, "sharpness", mediatexspecaa.DefaultTexSlateSharpness, fmt.Sprintf("cleavage step and facet `sharpness` (%g..%g)", mediatexspecaa.MinTexSlateSharpness, mediatexspecaa.MaxTexSlateSharpness))
	fs.StringVar(&color1, "color1", "", "primary rock `#RRGGBB` hex color (defaults to style palette)")
	fs.StringVar(&color2, "color2", "", "secondary rock `#RRGGBB` hex color (defaults to style palette)")
	fs.Int64Var(&seed, "seed", mediatexspecaa.DefaultTexSlateSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output primary slate texture PNG `file`; with a style other than "+strings.Join(mediatexspecaa.ListTexSlateStyles(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional shelf-vs-crevice mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tsltVariants...)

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
			return clikit.Usagef("gen tex slate takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex slate requires -o <output.png>")
		}

		style, err := mediatexspecaa.ParseTexSlateStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexspecaa.ListTexSlateStyles(), tsltVariants...), ", "), styleStr)
		}
		mode, err := mediatexspecaa.ParseTexSlateMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tsltCheckIntRange("width", width, mediatexspecaa.MinTexSlateDim, mediatexspecaa.MaxTexSlateDim); err != nil {
			return err
		}
		if err := tsltCheckIntRange("height", height, mediatexspecaa.MinTexSlateDim, mediatexspecaa.MaxTexSlateDim); err != nil {
			return err
		}
		if err := tsltCheckIntRange("scale", scale, mediatexspecaa.MinTexSlateScale, mediatexspecaa.MaxTexSlateScale); err != nil {
			return err
		}
		if err := tsltCheckFloatRange("sharpness", sharpness, mediatexspecaa.MinTexSlateSharpness, mediatexspecaa.MaxTexSlateSharpness); err != nil {
			return err
		}

		opts := mediatexspecaa.TexSlateOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Scale:        scale,
			Sharpness:    sharpness,
			SharpnessSet: true,
			Color1:       color1,
			Color2:       color2,
			Seed:         seed,
		}
		outputs := mediatexspecaa.TexSlateOutputs{
			Primary:   out,
			Height:    outHeight,
			Roughness: outRoughness,
			Mask:      outMask,
		}

		report, err := mediatexspecaa.GenerateTexSlateFiles(outputs, opts)
		if err != nil {
			if strings.Contains(err.Error(), "invalid hex color") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := tsltResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texslate"},
			TexSlateReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, scale=%d, sharpness=%.2f, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Scale, report.Sharpness, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsltCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsltCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
