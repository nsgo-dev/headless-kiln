package text

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexthatchCommand = &clikit.Command{
	Name:    "texthatch",
	Summary: "Synthesize seamless procedural straw, palm, mossy reed, Japanese kayabuki, and woven grass thatch PBR textures",
	Define:  tthcDefine,
}

type tthcResult struct {
	clikit.Result
	media.TexThatchReport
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
	fs.IntVar(&width, "width", media.DefaultTexThatchWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexThatchDim, media.MaxTexThatchDim))
	fs.IntVar(&height, "height", media.DefaultTexThatchHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexThatchDim, media.MaxTexThatchDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexThatchPreset), "thatch material `preset` ("+strings.Join(media.ListTexThatchPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexThatchMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexThatchModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", media.DefaultTexThatchScale, fmt.Sprintf("tiling pattern `scale` multiplier (%g..%g)", media.MinTexThatchScale, media.MaxTexThatchScale))
	fs.IntVar(&tiers, "tiers", media.DefaultTexThatchTiers, fmt.Sprintf("horizontal bundle courses or twine `tiers` across Y (%d..%d)", media.MinTexThatchTiers, media.MaxTexThatchTiers))
	fs.Float64Var(&stalkDensity, "stalk-density", media.DefaultTexThatchStalkDensity, fmt.Sprintf("stalk, reed, or leaflet packing `density` (%g..%g)", media.MinTexThatchStalkDensity, media.MaxTexThatchStalkDensity))
	fs.Float64Var(&weathering, "weathering", media.DefaultTexThatchWeathering, fmt.Sprintf("sun-bleaching and age `weathering` factor (%g..%g)", media.MinTexThatchWeathering, media.MaxTexThatchWeathering))
	fs.Float64Var(&mossAmount, "moss-amount", media.DefaultTexThatchMossAmount, fmt.Sprintf("damp moss growth `amount` along seams (%g..%g)", media.MinTexThatchMossAmount, media.MaxTexThatchMossAmount))
	fs.Int64Var(&seed, "seed", media.DefaultTexThatchSeed, "deterministic integer `seed` for stalk variation and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texthatch takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texthatch requires -o <output.png>")
		}

		preset, err := media.ParseTexThatchPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexThatchMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tthcCheckIntRange("width", width, media.MinTexThatchDim, media.MaxTexThatchDim); err != nil {
			return err
		}
		if err := tthcCheckIntRange("height", height, media.MinTexThatchDim, media.MaxTexThatchDim); err != nil {
			return err
		}
		if err := tthcCheckFloatRange("scale", scale, media.MinTexThatchScale, media.MaxTexThatchScale); err != nil {
			return err
		}
		if err := tthcCheckIntRange("tiers", tiers, media.MinTexThatchTiers, media.MaxTexThatchTiers); err != nil {
			return err
		}
		if err := tthcCheckFloatRange("stalk-density", stalkDensity, media.MinTexThatchStalkDensity, media.MaxTexThatchStalkDensity); err != nil {
			return err
		}
		if err := tthcCheckFloatRange("weathering", weathering, media.MinTexThatchWeathering, media.MaxTexThatchWeathering); err != nil {
			return err
		}
		if err := tthcCheckFloatRange("moss-amount", mossAmount, media.MinTexThatchMossAmount, media.MaxTexThatchMossAmount); err != nil {
			return err
		}

		opts := media.TexThatchOptions{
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

		outputs := media.TexThatchOutputs{
			Primary:   out,
			Normal:    outNormal,
			Roughness: outRoughness,
			Height:    outHeight,
			AO:        outAO,
		}

		report, err := media.GenerateTexThatchFiles(outputs, opts)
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
