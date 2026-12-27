package texpe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexpebbleCommand = &clikit.Command{
	Name:    "texpebble",
	Summary: "Synthesize seamless procedural river pebbles, zen garden stones, mosaic courtyard paving, beach shingle, and wet stream cobbles PBR textures; kiln gen tex gravel makes angular crushed stone",
	Define:  tpblDefine,
}

type tpblResult struct {
	clikit.Result
	mediatexpixelscale.TexPebbleReport
}

func tpblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out            string
		outAlbedo      string
		outNormal      string
		outRoughness   string
		outHeight      string
		outAO          string
		width          int
		height         int
		presetStr      string
		modeStr        string
		scale          float64
		density        float64
		roundness      float64
		wetness        float64
		colorVariation float64
		groutDepth     float64
		seed           int64
		asJSON         bool
	)

	fs.StringVar(&out, "o", "", "output primary pebble texture PNG `file` (required)")
	fs.StringVar(&outAlbedo, "out-albedo", "", "optional companion albedo PNG `file`")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.IntVar(&width, "width", mediatexpixelscale.DefaultTexPebbleWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexpixelscale.MinTexPebbleDim, mediatexpixelscale.MaxTexPebbleDim))
	fs.IntVar(&height, "height", mediatexpixelscale.DefaultTexPebbleHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexpixelscale.MinTexPebbleDim, mediatexpixelscale.MaxTexPebbleDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexpixelscale.MinTexPebbleDim, mediatexpixelscale.MaxTexPebbleDim)
	fs.StringVar(&presetStr, "style", string(mediatexpixelscale.DefaultTexPebblePreset), "pebble surface `style` ("+strings.Join(mediatexpixelscale.ListTexPebblePresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexpixelscale.DefaultTexPebbleMode), "primary output PBR channel `mode` ("+strings.Join(mediatexpixelscale.ListTexPebbleModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexpixelscale.DefaultTexPebbleScale, fmt.Sprintf("tiling `scale` multiplier (%g..%g)", mediatexpixelscale.MinTexPebbleScale, mediatexpixelscale.MaxTexPebbleScale))
	fs.Float64Var(&density, "density", mediatexpixelscale.DefaultTexPebbleDensity, fmt.Sprintf("pebble packing `density` (%g..%g)", mediatexpixelscale.MinTexPebbleDensity, mediatexpixelscale.MaxTexPebbleDensity))
	fs.Float64Var(&roundness, "roundness", mediatexpixelscale.DefaultTexPebbleRoundness, fmt.Sprintf("pebble silhouette and crown `roundness` (%g..%g)", mediatexpixelscale.MinTexPebbleRoundness, mediatexpixelscale.MaxTexPebbleRoundness))
	fs.Float64Var(&wetness, "wetness", mediatexpixelscale.DefaultTexPebbleWetness, fmt.Sprintf("surface `wetness` and specular sheen (%g..%g; uses style default when omitted)", mediatexpixelscale.MinTexPebbleWetness, mediatexpixelscale.MaxTexPebbleWetness))
	fs.Float64Var(&colorVariation, "color-variation", mediatexpixelscale.DefaultTexPebbleColorVariation, fmt.Sprintf("per-pebble color and mineral `variation` (%g..%g)", mediatexpixelscale.MinTexPebbleColorVariation, mediatexpixelscale.MaxTexPebbleColorVariation))
	fs.Float64Var(&groutDepth, "grout-depth", mediatexpixelscale.DefaultTexPebbleGroutDepth, fmt.Sprintf("recessed sand/mortar bed `depth` (%g..%g)", mediatexpixelscale.MinTexPebbleGroutDepth, mediatexpixelscale.MaxTexPebbleGroutDepth))
	fs.Int64Var(&seed, "seed", mediatexpixelscale.DefaultTexPebbleSeed, "deterministic integer `seed` for pebble placement and mineral variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex pebble takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex pebble requires -o <output.png>")
		}

		preset, err := mediatexpixelscale.ParseTexPebblePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := mediatexpixelscale.ParseTexPebbleMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tpblCheckIntRange("width", width, mediatexpixelscale.MinTexPebbleDim, mediatexpixelscale.MaxTexPebbleDim); err != nil {
			return err
		}
		if err := tpblCheckIntRange("height", height, mediatexpixelscale.MinTexPebbleDim, mediatexpixelscale.MaxTexPebbleDim); err != nil {
			return err
		}
		if err := tpblCheckFloatRange("scale", scale, mediatexpixelscale.MinTexPebbleScale, mediatexpixelscale.MaxTexPebbleScale); err != nil {
			return err
		}
		if err := tpblCheckFloatRange("density", density, mediatexpixelscale.MinTexPebbleDensity, mediatexpixelscale.MaxTexPebbleDensity); err != nil {
			return err
		}
		if err := tpblCheckFloatRange("roundness", roundness, mediatexpixelscale.MinTexPebbleRoundness, mediatexpixelscale.MaxTexPebbleRoundness); err != nil {
			return err
		}
		if err := tpblCheckFloatRange("wetness", wetness, mediatexpixelscale.MinTexPebbleWetness, mediatexpixelscale.MaxTexPebbleWetness); err != nil {
			return err
		}
		if err := tpblCheckFloatRange("color-variation", colorVariation, mediatexpixelscale.MinTexPebbleColorVariation, mediatexpixelscale.MaxTexPebbleColorVariation); err != nil {
			return err
		}
		if err := tpblCheckFloatRange("grout-depth", groutDepth, mediatexpixelscale.MinTexPebbleGroutDepth, mediatexpixelscale.MaxTexPebbleGroutDepth); err != nil {
			return err
		}

		wetnessExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wetness" {
				wetnessExplicit = true
			}
		})

		opts := mediatexpixelscale.TexPebbleOptions{
			Width:             width,
			Height:            height,
			Preset:            preset,
			Mode:              mode,
			Scale:             scale,
			Density:           density,
			Roundness:         roundness,
			RoundnessSet:      true,
			Wetness:           wetness,
			WetnessSet:        wetnessExplicit,
			ColorVariation:    colorVariation,
			ColorVariationSet: true,
			GroutDepth:        groutDepth,
			GroutDepthSet:     true,
			Seed:              seed,
		}
		if !wetnessExplicit {
			opts.Wetness = 0
		}

		outputs := mediatexpixelscale.TexPebbleOutputs{
			Primary:   strings.TrimSpace(out),
			Albedo:    strings.TrimSpace(outAlbedo),
			Normal:    strings.TrimSpace(outNormal),
			Roughness: strings.TrimSpace(outRoughness),
			Height:    strings.TrimSpace(outHeight),
			AO:        strings.TrimSpace(outAO),
		}

		report, err := mediatexpixelscale.GenerateTexPebbleFiles(outputs, opts)
		if err != nil {
			return err
		}

		doc := tpblResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texpebble"},
			TexPebbleReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, density=%.2f, roundness=%.2f, wetness=%.2f, seed=%d, coverage=%.3f, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.Density, report.Roundness, report.Wetness, report.Seed,
				report.PebbleCoverage, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tpblCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tpblCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
