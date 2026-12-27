package texba

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexbambooCommand = &clikit.Command{
	Name:    "texbamboo",
	Summary: "Synthesize seamless procedural bamboo stalks, woven basketry, tropical green, smoked slats and Japanese fence, or five PBR maps of a woven split-bamboo mat, charred bamboo and lashed reed fencing; kiln gen tex bamboofloor makes flooring",
	Define:  tbmbDefine,
	Out:     clikit.OutByStyle,
}

type tbmbResult struct {
	clikit.Result
	mediaexr.TexBambooReport
}

// tbmbVariants are the generators merged into gen tex bamboo.
var tbmbVariants = []clikit.Variant{tbmbmVariant}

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

	fs.StringVar(&out, "o", "", "output primary bamboo texture PNG `file`; with a style other than "+strings.Join(mediaexr.ListTexBambooPresets(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.IntVar(&width, "width", mediaexr.DefaultTexBambooWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexBambooDim, mediaexr.MaxTexBambooDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexBambooHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexBambooDim, mediaexr.MaxTexBambooDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexBambooDim, mediaexr.MaxTexBambooDim)
	fs.StringVar(&presetStr, "style", string(mediaexr.DefaultTexBambooPreset), "bamboo surface `style` ("+strings.Join(mediaexr.ListTexBambooPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexBambooMode), "primary output channel `mode` ("+strings.Join(mediaexr.ListTexBambooModes(), ", ")+")")
	fs.IntVar(&poles, "poles", mediaexr.DefaultTexBambooPoles, fmt.Sprintf("vertical bamboo poles or weave repeats across X (%d..%d)", mediaexr.MinTexBambooPoles, mediaexr.MaxTexBambooPoles))
	fs.Float64Var(&nodeFreq, "node-freq", mediaexr.DefaultTexBambooNodeFreq, fmt.Sprintf("horizontal bamboo node ring `frequency` per tile (%g..%g)", mediaexr.MinTexBambooNodeFreq, mediaexr.MaxTexBambooNodeFreq))
	fs.Float64Var(&fiberStrength, "fiber-strength", mediaexr.DefaultTexBambooFiberStrength, fmt.Sprintf("longitudinal vascular fiber grain `intensity` (%g..%g)", mediaexr.MinTexBambooFiberStrength, mediaexr.MaxTexBambooFiberStrength))
	fs.Float64Var(&weathering, "weathering", mediaexr.DefaultTexBambooWeathering, fmt.Sprintf("age mottling, sun-bleach, and patina `intensity` (%g..%g)", mediaexr.MinTexBambooWeathering, mediaexr.MaxTexBambooWeathering))
	fs.Float64Var(&gloss, "gloss", mediaexr.DefaultTexBambooGloss, fmt.Sprintf("natural waxy silica sheen `factor` (%g..%g)", mediaexr.MinTexBambooGloss, mediaexr.MaxTexBambooGloss))
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexBambooSeed, "deterministic integer `seed` for pole variation and fiber detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tbmbVariants...)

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
			return clikit.Usagef("gen tex bamboo takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex bamboo requires -o <output.png>")
		}

		preset, err := mediaexr.ParseTexBambooPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediaexr.ListTexBambooPresets(), tbmbVariants...), ", "), presetStr)
		}
		mode, err := mediaexr.ParseTexBambooMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tbmbCheckIntRange("width", width, mediaexr.MinTexBambooDim, mediaexr.MaxTexBambooDim); err != nil {
			return err
		}
		if err := tbmbCheckIntRange("height", height, mediaexr.MinTexBambooDim, mediaexr.MaxTexBambooDim); err != nil {
			return err
		}
		if err := tbmbCheckIntRange("poles", poles, mediaexr.MinTexBambooPoles, mediaexr.MaxTexBambooPoles); err != nil {
			return err
		}
		if err := tbmbCheckFloatRange("node-freq", nodeFreq, mediaexr.MinTexBambooNodeFreq, mediaexr.MaxTexBambooNodeFreq); err != nil {
			return err
		}
		if err := tbmbCheckFloatRange("fiber-strength", fiberStrength, mediaexr.MinTexBambooFiberStrength, mediaexr.MaxTexBambooFiberStrength); err != nil {
			return err
		}
		if err := tbmbCheckFloatRange("weathering", weathering, mediaexr.MinTexBambooWeathering, mediaexr.MaxTexBambooWeathering); err != nil {
			return err
		}
		if err := tbmbCheckFloatRange("gloss", gloss, mediaexr.MinTexBambooGloss, mediaexr.MaxTexBambooGloss); err != nil {
			return err
		}

		opts := mediaexr.TexBambooOptions{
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

		outputs := mediaexr.TexBambooOutputs{
			Primary:   out,
			Normal:    outNormal,
			Roughness: outRoughness,
			Height:    outHeight,
			AO:        outAO,
		}

		report, err := mediaexr.GenerateTexBambooFiles(outputs, opts)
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
