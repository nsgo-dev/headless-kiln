package texst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexstuccoCommand = &clikit.Command{
	Name:    "texstucco",
	Summary: "Synthesize seamless procedural Mediterranean lime plaster, Tuscan terracotta stucco, desert adobe clay, weathered render, and Venetian marmorino PBR textures",
	Define:  tstcDefine,
}

type tstcResult struct {
	clikit.Result
	media.TexStuccoReport
}

func tstcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outNormal    string
		outRoughness string
		outHeight    string
		outAO        string
		width        int
		height       int
		presetStr    string
		modeStr      string
		scale        float64
		trowel       float64
		grit         float64
		cracks       float64
		weathering   float64
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary stucco texture PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.IntVar(&width, "width", media.DefaultTexStuccoWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexStuccoDim, media.MaxTexStuccoDim))
	fs.IntVar(&height, "height", media.DefaultTexStuccoHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexStuccoDim, media.MaxTexStuccoDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexStuccoPreset), "stucco material `preset` ("+strings.Join(media.ListTexStuccoPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexStuccoMode), "primary output channel `mode` ("+strings.Join(media.ListTexStuccoModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", media.DefaultTexStuccoScale, fmt.Sprintf("spatial pattern repeat `scale` (%g..%g)", media.MinTexStuccoScale, media.MaxTexStuccoScale))
	fs.Float64Var(&trowel, "trowel", media.DefaultTexStuccoTrowelStrength, fmt.Sprintf("hand-trowel sweep relief `strength` (%g..%g)", media.MinTexStuccoTrowelStrength, media.MaxTexStuccoTrowelStrength))
	fs.Float64Var(&grit, "grit", media.DefaultTexStuccoGrit, fmt.Sprintf("fine mineral sand `grit` intensity (%g..%g)", media.MinTexStuccoGrit, media.MaxTexStuccoGrit))
	fs.Float64Var(&cracks, "cracks", media.DefaultTexStuccoCrackDensity, fmt.Sprintf("hairline and shrinkage `crack` density (%g..%g)", media.MinTexStuccoCrackDensity, media.MaxTexStuccoCrackDensity))
	fs.Float64Var(&weathering, "weathering", media.DefaultTexStuccoWeathering, fmt.Sprintf("patina, staining, and flaking `weathering` intensity (%g..%g)", media.MinTexStuccoWeathering, media.MaxTexStuccoWeathering))
	fs.Int64Var(&seed, "seed", media.DefaultTexStuccoSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texstucco takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texstucco requires -o <output.png>")
		}

		preset, err := media.ParseTexStuccoPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexStuccoMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tstcCheckIntRange("width", width, media.MinTexStuccoDim, media.MaxTexStuccoDim); err != nil {
			return err
		}
		if err := tstcCheckIntRange("height", height, media.MinTexStuccoDim, media.MaxTexStuccoDim); err != nil {
			return err
		}
		if err := tstcCheckFloatRange("scale", scale, media.MinTexStuccoScale, media.MaxTexStuccoScale); err != nil {
			return err
		}
		if err := tstcCheckFloatRange("trowel", trowel, media.MinTexStuccoTrowelStrength, media.MaxTexStuccoTrowelStrength); err != nil {
			return err
		}
		if err := tstcCheckFloatRange("grit", grit, media.MinTexStuccoGrit, media.MaxTexStuccoGrit); err != nil {
			return err
		}
		if err := tstcCheckFloatRange("cracks", cracks, media.MinTexStuccoCrackDensity, media.MaxTexStuccoCrackDensity); err != nil {
			return err
		}
		if err := tstcCheckFloatRange("weathering", weathering, media.MinTexStuccoWeathering, media.MaxTexStuccoWeathering); err != nil {
			return err
		}

		opts := media.TexStuccoOptions{
			Width:             width,
			Height:            height,
			Preset:            preset,
			Mode:              mode,
			Scale:             scale,
			TrowelStrength:    trowel,
			TrowelStrengthSet: true,
			Grit:              grit,
			GritSet:           true,
			CrackDensity:      cracks,
			CrackDensitySet:   true,
			Weathering:        weathering,
			WeatheringSet:     true,
			Seed:              seed,
		}

		outputs := media.TexStuccoOutputs{
			Primary:   out,
			Normal:    outNormal,
			Roughness: outRoughness,
			Height:    outHeight,
			AO:        outAO,
		}

		report, err := media.GenerateTexStuccoFiles(outputs, opts)
		if err != nil {
			return err
		}

		doc := tstcResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texstucco"},
			TexStuccoReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%g, trowel=%.2f, grit=%.2f, cracks=%.2f, weathering=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.TrowelStrength, report.Grit, report.CrackDensity,
				report.Weathering, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tstcCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tstcCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
