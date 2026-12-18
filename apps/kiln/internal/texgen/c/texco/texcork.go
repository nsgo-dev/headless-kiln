package texco

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexcorkCommand = &clikit.Command{
	Name:    "texcork",
	Summary: "Synthesize seamless procedural pressed corkboard, natural wine-stopper cork, smoked acoustic cork, raw cork-oak bark, and hexagonal cork tile PBR textures",
	Define:  tcrkDefine,
}

type tcrkResult struct {
	clikit.Result
	media.TexCorkReport
}

func tcrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width          int
		height         int
		presetStr      string
		modeStr        string
		scale          float64
		grainSize      float64
		poreDepth      float64
		colorVariation float64
		wear           float64
		seed           int64
		out            string
		outNormal      string
		outRoughness   string
		outHeight      string
		outAO          string
		asJSON         bool
	)

	fs.IntVar(&width, "width", media.DefaultTexCorkWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexCorkDim, media.MaxTexCorkDim))
	fs.IntVar(&height, "height", media.DefaultTexCorkHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexCorkDim, media.MaxTexCorkDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexCorkPreset), "cork material `preset` ("+strings.Join(media.ListTexCorkPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexCorkMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexCorkModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", media.DefaultTexCorkScale, fmt.Sprintf("pattern tiling frequency `scale` (%g..%g)", media.MinTexCorkScale, media.MaxTexCorkScale))
	fs.Float64Var(&grainSize, "grain-size", media.DefaultTexCorkGrainSize, fmt.Sprintf("cork granule or bark plate `size` multiplier (%g..%g)", media.MinTexCorkGrainSize, media.MaxTexCorkGrainSize))
	fs.Float64Var(&poreDepth, "pore-depth", media.DefaultTexCorkPoreDepth, fmt.Sprintf("lenticel pore, binder crevice, and fissure `depth` (%g..%g)", media.MinTexCorkPoreDepth, media.MaxTexCorkPoreDepth))
	fs.Float64Var(&colorVariation, "color-variation", media.DefaultTexCorkColorVariation, fmt.Sprintf("per-granule and per-tile tonal `variation` (%g..%g)", media.MinTexCorkColorVariation, media.MaxTexCorkColorVariation))
	fs.Float64Var(&wear, "wear", media.DefaultTexCorkWear, fmt.Sprintf("pin-hole, scuff, lichen, and chamfer `wear` (%g..%g)", media.MinTexCorkWear, media.MaxTexCorkWear))
	fs.Int64Var(&seed, "seed", media.DefaultTexCorkSeed, "deterministic integer `seed` for cork granule and pore layout")
	fs.StringVar(&out, "o", "", "output cork texture PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcork takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcork requires -o <output.png>")
		}

		preset, err := media.ParseTexCorkPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexCorkMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcrkCheckIntRange("width", width, media.MinTexCorkDim, media.MaxTexCorkDim); err != nil {
			return err
		}
		if err := tcrkCheckIntRange("height", height, media.MinTexCorkDim, media.MaxTexCorkDim); err != nil {
			return err
		}
		if err := tcrkCheckFloatRange("scale", scale, media.MinTexCorkScale, media.MaxTexCorkScale); err != nil {
			return err
		}
		if err := tcrkCheckFloatRange("grain-size", grainSize, media.MinTexCorkGrainSize, media.MaxTexCorkGrainSize); err != nil {
			return err
		}
		if err := tcrkCheckFloatRange("pore-depth", poreDepth, media.MinTexCorkPoreDepth, media.MaxTexCorkPoreDepth); err != nil {
			return err
		}
		if err := tcrkCheckFloatRange("color-variation", colorVariation, media.MinTexCorkColorVariation, media.MaxTexCorkColorVariation); err != nil {
			return err
		}
		if err := tcrkCheckFloatRange("wear", wear, media.MinTexCorkWear, media.MaxTexCorkWear); err != nil {
			return err
		}

		opts := media.TexCorkOptions{
			Width:          width,
			Height:         height,
			Preset:         preset,
			Mode:           mode,
			Scale:          scale,
			GrainSize:      grainSize,
			PoreDepth:      poreDepth,
			ColorVariation: colorVariation,
			Wear:           wear,
			Seed:           seed,
			OutNormal:      outNormal,
			OutRoughness:   outRoughness,
			OutHeight:      outHeight,
			OutAO:          outAO,
		}

		report, err := media.GenerateCorkFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcrkResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texcork"},
			TexCorkReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, grain=%.2f, pores=%.4f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.GrainSize, report.PoreFraction, report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
