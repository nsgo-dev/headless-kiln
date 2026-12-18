package text

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TextartanCommand = &clikit.Command{
	Name:    "textartan",
	Summary: "Synthesize seamless procedural Scottish Highland wool tartan, buffalo-check flannel, Black Watch clan plaid, estate tweed, and picnic gingham PBR textures",
	Define:  ttrtDefine,
}

type ttrtResult struct {
	clikit.Result
	media.TexTartanReport
}

func ttrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		presetStr    string
		modeStr      string
		scale        int
		threadCount  int
		weaveDepth   float64
		fuzz         float64
		wear         float64
		seed         int64
		out          string
		outNormal    string
		outRoughness string
		outHeight    string
		outAO        string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexTartanWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexTartanDim, media.MaxTexTartanDim))
	fs.IntVar(&height, "height", media.DefaultTexTartanHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexTartanDim, media.MaxTexTartanDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexTartanPreset), "tartan plaid `preset` ("+strings.Join(media.ListTexTartanPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexTartanMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexTartanModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexTartanScale, fmt.Sprintf("full sett repeat `count` across the tile (%d..%d)", media.MinTexTartanScale, media.MaxTexTartanScale))
	fs.IntVar(&threadCount, "thread-count", media.DefaultTexTartanThreadCount, fmt.Sprintf("warp and weft threads per sett `repeat` (%d..%d)", media.MinTexTartanThreadCount, media.MaxTexTartanThreadCount))
	fs.Float64Var(&weaveDepth, "weave-depth", media.DefaultTexTartanWeaveDepth, fmt.Sprintf("twill or plain-weave micro-relief `depth` (%g..%g)", media.MinTexTartanWeaveDepth, media.MaxTexTartanWeaveDepth))
	fs.Float64Var(&fuzz, "fuzz", media.DefaultTexTartanFuzz, fmt.Sprintf("brushed wool nap and fiber fuzz `intensity` (%g..%g)", media.MinTexTartanFuzz, media.MaxTexTartanFuzz))
	fs.Float64Var(&wear, "wear", media.DefaultTexTartanWear, fmt.Sprintf("surface abrasion and dye fade `amount` (%g..%g)", media.MinTexTartanWear, media.MaxTexTartanWear))
	fs.Int64Var(&seed, "seed", media.DefaultTexTartanSeed, "deterministic integer `seed` for yarn slub, nap, and wear variation")
	fs.StringVar(&out, "o", "", "primary output tartan PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion seamless tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion seamless grayscale roughness PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion seamless grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("textartan takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("textartan requires -o <output.png>")
		}

		preset, err := media.ParseTexTartanPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexTartanMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := ttrtCheckIntRange("width", width, media.MinTexTartanDim, media.MaxTexTartanDim); err != nil {
			return err
		}
		if err := ttrtCheckIntRange("height", height, media.MinTexTartanDim, media.MaxTexTartanDim); err != nil {
			return err
		}
		if err := ttrtCheckIntRange("scale", scale, media.MinTexTartanScale, media.MaxTexTartanScale); err != nil {
			return err
		}
		if err := ttrtCheckIntRange("thread-count", threadCount, media.MinTexTartanThreadCount, media.MaxTexTartanThreadCount); err != nil {
			return err
		}
		if err := ttrtCheckFloatRange("weave-depth", weaveDepth, media.MinTexTartanWeaveDepth, media.MaxTexTartanWeaveDepth); err != nil {
			return err
		}
		if err := ttrtCheckFloatRange("fuzz", fuzz, media.MinTexTartanFuzz, media.MaxTexTartanFuzz); err != nil {
			return err
		}
		if err := ttrtCheckFloatRange("wear", wear, media.MinTexTartanWear, media.MaxTexTartanWear); err != nil {
			return err
		}

		opts := media.TexTartanOptions{
			Width:        width,
			Height:       height,
			Preset:       preset,
			Mode:         mode,
			Scale:        scale,
			ThreadCount:  threadCount,
			WeaveDepth:   weaveDepth,
			Fuzz:         fuzz,
			Wear:         wear,
			Seed:         seed,
			OutNormal:    outNormal,
			OutRoughness: outRoughness,
			OutHeight:    outHeight,
			OutAO:        outAO,
		}

		report, err := media.GenerateTexTartanFile(out, opts)
		if err != nil {
			return err
		}

		doc := ttrtResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "textartan"},
			TexTartanReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%d, threads=%d, depth=%.2f, fuzz=%.2f, wear=%.2f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.ThreadCount, report.WeaveDepth, report.Fuzz, report.Wear,
				report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ttrtCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ttrtCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
