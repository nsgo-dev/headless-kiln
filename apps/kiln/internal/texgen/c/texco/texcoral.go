package texco

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var TexcoralCommand = &clikit.Command{
	Name:    "texcoral",
	Summary: "Synthesize seamless procedural tropical brain-coral, honeycomb star-coral, bleached reef limestone, living reef crust, and bioluminescent deep-sea coral PBR textures",
	Define:  tcrlDefine,
}

type tcrlResult struct {
	clikit.Result
	mediatexdelight.TexCoralReport
}

func tcrlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width          int
		height         int
		presetStr      string
		modeStr        string
		scale          float64
		ridgeFreq      float64
		poreDepth      float64
		wetness        float64
		colorVariation float64
		seed           int64
		out            string
		outNormal      string
		outRoughness   string
		outHeight      string
		outAO          string
		asJSON         bool
	)

	fs.IntVar(&width, "width", mediatexdelight.DefaultTexCoralWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexdelight.MinTexCoralDim, mediatexdelight.MaxTexCoralDim))
	fs.IntVar(&height, "height", mediatexdelight.DefaultTexCoralHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexdelight.MinTexCoralDim, mediatexdelight.MaxTexCoralDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexdelight.MinTexCoralDim, mediatexdelight.MaxTexCoralDim)
	fs.StringVar(&presetStr, "preset", string(mediatexdelight.DefaultTexCoralPreset), "coral biological `preset` ("+strings.Join(mediatexdelight.ListTexCoralPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexdelight.DefaultTexCoralMode), "primary output PBR channel `mode` ("+strings.Join(mediatexdelight.ListTexCoralModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexdelight.DefaultTexCoralScale, fmt.Sprintf("overall seamless tiling `scale` (%g..%g)", mediatexdelight.MinTexCoralScale, mediatexdelight.MaxTexCoralScale))
	fs.Float64Var(&ridgeFreq, "ridge-freq", mediatexdelight.DefaultTexCoralRidgeFreq, fmt.Sprintf("labyrinth ridge and corallite `frequency` multiplier (%g..%g)", mediatexdelight.MinTexCoralRidgeFreq, mediatexdelight.MaxTexCoralRidgeFreq))
	fs.Float64Var(&poreDepth, "pore-depth", mediatexdelight.DefaultTexCoralPoreDepth, fmt.Sprintf("calcareous pore, septa, and valley recess `depth` (%g..%g)", mediatexdelight.MinTexCoralPoreDepth, mediatexdelight.MaxTexCoralPoreDepth))
	fs.Float64Var(&wetness, "wetness", mediatexdelight.DefaultTexCoralWetness, fmt.Sprintf("marine moisture sheen `wetness` lowering roughness (%g..%g)", mediatexdelight.MinTexCoralWetness, mediatexdelight.MaxTexCoralWetness))
	fs.Float64Var(&colorVariation, "color-variation", mediatexdelight.DefaultTexCoralColorVariation, fmt.Sprintf("colony pigment hue and patch `variation` (%g..%g)", mediatexdelight.MinTexCoralColorVariation, mediatexdelight.MaxTexCoralColorVariation))
	fs.Int64Var(&seed, "seed", mediatexdelight.DefaultTexCoralSeed, "deterministic integer `seed` for coral colony variation")
	fs.StringVar(&out, "o", "", "output coral PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex coral takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex coral requires -o <output.png>")
		}

		preset, err := mediatexdelight.ParseTexCoralPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := mediatexdelight.ParseTexCoralMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcrlCheckIntRange("width", width, mediatexdelight.MinTexCoralDim, mediatexdelight.MaxTexCoralDim); err != nil {
			return err
		}
		if err := tcrlCheckIntRange("height", height, mediatexdelight.MinTexCoralDim, mediatexdelight.MaxTexCoralDim); err != nil {
			return err
		}
		if err := tcrlCheckFloatRange("scale", scale, mediatexdelight.MinTexCoralScale, mediatexdelight.MaxTexCoralScale); err != nil {
			return err
		}
		if err := tcrlCheckFloatRange("ridge-freq", ridgeFreq, mediatexdelight.MinTexCoralRidgeFreq, mediatexdelight.MaxTexCoralRidgeFreq); err != nil {
			return err
		}
		if err := tcrlCheckFloatRange("pore-depth", poreDepth, mediatexdelight.MinTexCoralPoreDepth, mediatexdelight.MaxTexCoralPoreDepth); err != nil {
			return err
		}
		if err := tcrlCheckFloatRange("wetness", wetness, mediatexdelight.MinTexCoralWetness, mediatexdelight.MaxTexCoralWetness); err != nil {
			return err
		}
		if err := tcrlCheckFloatRange("color-variation", colorVariation, mediatexdelight.MinTexCoralColorVariation, mediatexdelight.MaxTexCoralColorVariation); err != nil {
			return err
		}

		opts := mediatexdelight.TexCoralOptions{
			Width:          width,
			Height:         height,
			Preset:         preset,
			Mode:           mode,
			Scale:          scale,
			RidgeFreq:      ridgeFreq,
			PoreDepth:      poreDepth,
			Wetness:        wetness,
			ColorVariation: colorVariation,
			Seed:           seed,
			OutNormal:      outNormal,
			OutRoughness:   outRoughness,
			OutHeight:      outHeight,
			OutAO:          outAO,
		}

		report, err := mediatexdelight.GenerateCoralFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcrlResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texcoral"},
			TexCoralReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, ridge=%.2f, pore=%.2f, wet=%.2f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.RidgeFreq, report.PoreDepth, report.Wetness,
				report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrlCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrlCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
