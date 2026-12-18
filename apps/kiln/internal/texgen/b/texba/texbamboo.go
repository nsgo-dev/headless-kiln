package texba

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexbambooCommand = &clikit.Command{
	Name:    "texbamboo",
	Summary: "Synthesize seamless procedural bamboo stalk, woven basketry, tropical green, smoked slat, and Japanese fence PBR textures",
	Define:  tbmbDefine,
}

type tbmbResult struct {
	clikit.Result
	media.TexBambooReport
}

func tbmbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out           string
		outNormal     string
		outRoughness  string
		outHeight     string
		outAO         string
		width         int
		height        int
		presetStr     string
		modeStr       string
		poles         int
		nodeFreq      float64
		fiberStrength float64
		weathering    float64
		gloss         float64
		seed          int64
		asJSON        bool
	)

	fs.StringVar(&out, "o", "", "output primary bamboo texture PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.IntVar(&width, "width", media.DefaultTexBambooWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexBambooDim, media.MaxTexBambooDim))
	fs.IntVar(&height, "height", media.DefaultTexBambooHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexBambooDim, media.MaxTexBambooDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexBambooPreset), "bamboo surface `preset` ("+strings.Join(media.ListTexBambooPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexBambooMode), "primary output channel `mode` ("+strings.Join(media.ListTexBambooModes(), ", ")+")")
	fs.IntVar(&poles, "poles", media.DefaultTexBambooPoles, fmt.Sprintf("vertical bamboo poles or weave repeats across X (%d..%d)", media.MinTexBambooPoles, media.MaxTexBambooPoles))
	fs.Float64Var(&nodeFreq, "node-freq", media.DefaultTexBambooNodeFreq, fmt.Sprintf("horizontal bamboo node ring `frequency` per tile (%g..%g)", media.MinTexBambooNodeFreq, media.MaxTexBambooNodeFreq))
	fs.Float64Var(&fiberStrength, "fiber-strength", media.DefaultTexBambooFiberStrength, fmt.Sprintf("longitudinal vascular fiber grain `intensity` (%g..%g)", media.MinTexBambooFiberStrength, media.MaxTexBambooFiberStrength))
	fs.Float64Var(&weathering, "weathering", media.DefaultTexBambooWeathering, fmt.Sprintf("age mottling, sun-bleach, and patina `intensity` (%g..%g)", media.MinTexBambooWeathering, media.MaxTexBambooWeathering))
	fs.Float64Var(&gloss, "gloss", media.DefaultTexBambooGloss, fmt.Sprintf("natural waxy silica sheen `factor` (%g..%g)", media.MinTexBambooGloss, media.MaxTexBambooGloss))
	fs.Int64Var(&seed, "seed", media.DefaultTexBambooSeed, "deterministic integer `seed` for pole variation and fiber detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texbamboo takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texbamboo requires -o <output.png>")
		}

		preset, err := media.ParseTexBambooPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexBambooMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tbmbCheckIntRange("width", width, media.MinTexBambooDim, media.MaxTexBambooDim); err != nil {
			return err
		}
		if err := tbmbCheckIntRange("height", height, media.MinTexBambooDim, media.MaxTexBambooDim); err != nil {
			return err
		}
		if err := tbmbCheckIntRange("poles", poles, media.MinTexBambooPoles, media.MaxTexBambooPoles); err != nil {
			return err
		}
		if err := tbmbCheckFloatRange("node-freq", nodeFreq, media.MinTexBambooNodeFreq, media.MaxTexBambooNodeFreq); err != nil {
			return err
		}
		if err := tbmbCheckFloatRange("fiber-strength", fiberStrength, media.MinTexBambooFiberStrength, media.MaxTexBambooFiberStrength); err != nil {
			return err
		}
		if err := tbmbCheckFloatRange("weathering", weathering, media.MinTexBambooWeathering, media.MaxTexBambooWeathering); err != nil {
			return err
		}
		if err := tbmbCheckFloatRange("gloss", gloss, media.MinTexBambooGloss, media.MaxTexBambooGloss); err != nil {
			return err
		}

		opts := media.TexBambooOptions{
			Width:            width,
			Height:           height,
			Preset:           preset,
			Mode:             mode,
			Poles:            poles,
			NodeFreq:         nodeFreq,
			FiberStrength:    fiberStrength,
			FiberStrengthSet: true,
			Weathering:       weathering,
			WeatheringSet:    true,
			Gloss:            gloss,
			GlossSet:         true,
			Seed:             seed,
		}

		outputs := media.TexBambooOutputs{
			Primary:   out,
			Normal:    outNormal,
			Roughness: outRoughness,
			Height:    outHeight,
			AO:        outAO,
		}

		report, err := media.GenerateTexBambooFiles(outputs, opts)
		if err != nil {
			return err
		}

		doc := tbmbResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texbamboo"},
			TexBambooReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, poles=%d, nodeFreq=%.2f, fiber=%.2f, weather=%.2f, gloss=%.2f, seed=%d, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Poles, report.NodeFreq, report.FiberStrength, report.Weathering, report.Gloss,
				report.Seed, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbmbCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbmbCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
