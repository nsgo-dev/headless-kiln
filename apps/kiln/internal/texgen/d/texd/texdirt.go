package texd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexdirtCommand = &clikit.Command{
	Name:    "texdirt",
	Summary: "Synthesize seamless procedural bare earth: forest loam, cracked clay, plowed farmland, dusty trail and red clay as one PNG and optional companion maps, or arid steppe, packed hiking trail, desert hardpan, red laterite, terracotta earth and eroded canyon clay as five PBR maps",
	Define:  tdrtDefine,
	Out:     clikit.OutByStyle,
}

// tdrtVariants are the bare-earth generators merged into gen tex dirt.
var tdrtVariants = []clikit.Variant{tdryeVariant, trdclVariant}

type tdrtResult struct {
	clikit.Result
	mediatexfoam.TexDirtReport
}

func tdrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		width        int
		height       int
		styleStr     string
		modeStr      string
		scale        float64
		pebbles      float64
		wet          float64
		color1       string
		color2       string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary dirt PNG `file`; with -style "+strings.Join(clikit.VariantValues(nil, tdrtVariants...), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale clod/plate/pebble mask PNG `file`")
	fs.IntVar(&width, "width", mediatexfoam.DefaultTexDirtWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexfoam.MinTexDirtDim, mediatexfoam.MaxTexDirtDim))
	fs.IntVar(&height, "height", mediatexfoam.DefaultTexDirtHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexfoam.MinTexDirtDim, mediatexfoam.MaxTexDirtDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexfoam.MinTexDirtDim, mediatexfoam.MaxTexDirtDim)
	fs.StringVar(&styleStr, "style", string(mediatexfoam.DefaultTexDirtStyle), "dirt terrain `style` ("+strings.Join(mediatexfoam.ListTexDirtStyles(), ", ")+"; kiln gen tex crackedmud has more dried mud)")
	fs.StringVar(&modeStr, "mode", string(mediatexfoam.DefaultTexDirtMode), "primary output `mode` ("+strings.Join(mediatexfoam.ListTexDirtModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexfoam.DefaultTexDirtScale, fmt.Sprintf("primary soil, crack, or furrow `frequency` (%g..%g)", mediatexfoam.MinTexDirtScale, mediatexfoam.MaxTexDirtScale))
	fs.Float64Var(&pebbles, "pebbles", mediatexfoam.DefaultTexDirtPebbles, fmt.Sprintf("embedded small pebble `density` (%g..%g)", mediatexfoam.MinTexDirtPebbles, mediatexfoam.MaxTexDirtPebbles))
	fs.Float64Var(&wet, "wet", mediatexfoam.DefaultTexDirtWet, fmt.Sprintf("soil moisture and mud `wetness` (%g..%g)", mediatexfoam.MinTexDirtWet, mediatexfoam.MaxTexDirtWet))
	fs.StringVar(&color1, "color1", mediatexfoam.DefaultTexDirtColor1, "primary topsoil `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", mediatexfoam.DefaultTexDirtColor2, "secondary dark soil or crevice `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediatexfoam.DefaultTexDirtSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tdrtVariants...)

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
			return clikit.Usagef("gen tex dirt takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex dirt requires -o <output.png>")
		}

		style, err := mediatexfoam.ParseTexDirtStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexfoam.ListTexDirtStyles(), tdrtVariants...), ", "), styleStr)
		}
		mode, err := mediatexfoam.ParseTexDirtMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tdrtCheckIntRange("width", width, mediatexfoam.MinTexDirtDim, mediatexfoam.MaxTexDirtDim); err != nil {
			return err
		}
		if err := tdrtCheckIntRange("height", height, mediatexfoam.MinTexDirtDim, mediatexfoam.MaxTexDirtDim); err != nil {
			return err
		}
		if err := tdrtCheckFloatRange("scale", scale, mediatexfoam.MinTexDirtScale, mediatexfoam.MaxTexDirtScale); err != nil {
			return err
		}
		if err := tdrtCheckFloatRange("pebbles", pebbles, mediatexfoam.MinTexDirtPebbles, mediatexfoam.MaxTexDirtPebbles); err != nil {
			return err
		}
		if err := tdrtCheckFloatRange("wet", wet, mediatexfoam.MinTexDirtWet, mediatexfoam.MaxTexDirtWet); err != nil {
			return err
		}

		opts := mediatexfoam.TexDirtOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Scale:        scale,
			Pebbles:      pebbles,
			Wet:          wet,
			Color1:       color1,
			Color2:       color2,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := mediatexfoam.GenerateTexDirtFile(out, opts)
		if err != nil {
			return err
		}

		doc := tdrtResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texdirt"},
			TexDirtReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, scale=%g, wet=%.2f, rough=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Scale, report.Wet, report.MeanRoughness, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tdrtCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tdrtCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
