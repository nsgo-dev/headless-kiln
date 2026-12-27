package text

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexthatchCommand = &clikit.Command{
	Name:    "texthatch",
	Summary: "Synthesize seamless procedural straw, palm, mossy reed, Japanese kayabuki, and woven grass thatch PBR textures; kiln gen tex roof makes other roof coverings",
	Define:  tthcDefine,
}

type tthcResult struct {
	clikit.Result
	mediatexthatch.TexThatchReport
}

func tthcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
		tiers        int
		stalkDensity float64
		weathering   float64
		mossAmount   float64
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary thatch texture PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.IntVar(&width, "width", mediatexthatch.DefaultTexThatchWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexthatch.MinTexThatchDim, mediatexthatch.MaxTexThatchDim))
	fs.IntVar(&height, "height", mediatexthatch.DefaultTexThatchHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexthatch.MinTexThatchDim, mediatexthatch.MaxTexThatchDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexthatch.MinTexThatchDim, mediatexthatch.MaxTexThatchDim)
	fs.StringVar(&presetStr, "style", string(mediatexthatch.DefaultTexThatchPreset), "thatch material `style` ("+strings.Join(mediatexthatch.ListTexThatchPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexthatch.DefaultTexThatchMode), "primary output PBR channel `mode` ("+strings.Join(mediatexthatch.ListTexThatchModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexthatch.DefaultTexThatchScale, fmt.Sprintf("tiling pattern `scale` multiplier (%g..%g)", mediatexthatch.MinTexThatchScale, mediatexthatch.MaxTexThatchScale))
	fs.IntVar(&tiers, "tiers", mediatexthatch.DefaultTexThatchTiers, fmt.Sprintf("horizontal bundle courses or twine `tiers` across Y (%d..%d)", mediatexthatch.MinTexThatchTiers, mediatexthatch.MaxTexThatchTiers))
	fs.Float64Var(&stalkDensity, "stalk-density", mediatexthatch.DefaultTexThatchStalkDensity, fmt.Sprintf("stalk, reed, or leaflet packing `density` (%g..%g)", mediatexthatch.MinTexThatchStalkDensity, mediatexthatch.MaxTexThatchStalkDensity))
	fs.Float64Var(&weathering, "weathering", mediatexthatch.DefaultTexThatchWeathering, fmt.Sprintf("sun-bleaching and age `weathering` factor (%g..%g)", mediatexthatch.MinTexThatchWeathering, mediatexthatch.MaxTexThatchWeathering))
	fs.Float64Var(&mossAmount, "moss-amount", mediatexthatch.DefaultTexThatchMossAmount, fmt.Sprintf("damp moss growth `amount` along seams (%g..%g)", mediatexthatch.MinTexThatchMossAmount, mediatexthatch.MaxTexThatchMossAmount))
	fs.Int64Var(&seed, "seed", mediatexthatch.DefaultTexThatchSeed, "deterministic integer `seed` for stalk variation and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex thatch takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex thatch requires -o <output.png>")
		}

		preset, err := mediatexthatch.ParseTexThatchPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := mediatexthatch.ParseTexThatchMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tthcCheckIntRange("width", width, mediatexthatch.MinTexThatchDim, mediatexthatch.MaxTexThatchDim); err != nil {
			return err
		}
		if err := tthcCheckIntRange("height", height, mediatexthatch.MinTexThatchDim, mediatexthatch.MaxTexThatchDim); err != nil {
			return err
		}
		if err := tthcCheckFloatRange("scale", scale, mediatexthatch.MinTexThatchScale, mediatexthatch.MaxTexThatchScale); err != nil {
			return err
		}
		if err := tthcCheckIntRange("tiers", tiers, mediatexthatch.MinTexThatchTiers, mediatexthatch.MaxTexThatchTiers); err != nil {
			return err
		}
		if err := tthcCheckFloatRange("stalk-density", stalkDensity, mediatexthatch.MinTexThatchStalkDensity, mediatexthatch.MaxTexThatchStalkDensity); err != nil {
			return err
		}
		if err := tthcCheckFloatRange("weathering", weathering, mediatexthatch.MinTexThatchWeathering, mediatexthatch.MaxTexThatchWeathering); err != nil {
			return err
		}
		if err := tthcCheckFloatRange("moss-amount", mossAmount, mediatexthatch.MinTexThatchMossAmount, mediatexthatch.MaxTexThatchMossAmount); err != nil {
			return err
		}

		opts := mediatexthatch.TexThatchOptions{
			Width:         width,
			Height:        height,
			Preset:        preset,
			Mode:          mode,
			Scale:         scale,
			Tiers:         tiers,
			StalkDensity:  stalkDensity,
			Weathering:    weathering,
			WeatheringSet: true,
			MossAmount:    mossAmount,
			MossAmountSet: true,
			Seed:          seed,
		}

		outputs := mediatexthatch.TexThatchOutputs{
			Primary:   out,
			Normal:    outNormal,
			Roughness: outRoughness,
			Height:    outHeight,
			AO:        outAO,
		}

		report, err := mediatexthatch.GenerateTexThatchFiles(outputs, opts)
		if err != nil {
			return err
		}

		doc := tthcResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texthatch"},
			TexThatchReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, tiers=%d, scale=%.2f, density=%.2f, weathering=%.2f, moss=%.2f, seed=%d, luma=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Tiers, report.Scale, report.StalkDensity, report.Weathering, report.MossAmount,
				report.Seed, report.MeanLuminance, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tthcCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tthcCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
