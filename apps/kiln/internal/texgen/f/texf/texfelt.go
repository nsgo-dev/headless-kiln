package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexfeltCommand = &clikit.Command{
	Name:    "texfelt",
	Summary: "Synthesize seamless procedural billiard baize, architectural acoustic wool, nomadic yurt wool, craft needle-felt, and vintage fur-felt PBR textures",
	Define:  tfltDefine,
}

type tfltResult struct {
	clikit.Result
	media.TexFeltReport
}

func tfltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		presetStr    string
		modeStr      string
		scale        float64
		fiberDensity float64
		fuzz         float64
		pilling      float64
		wear         float64
		seed         int64
		out          string
		outNormal    string
		outRoughness string
		outHeight    string
		outAO        string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexFeltWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexFeltDim, media.MaxTexFeltDim))
	fs.IntVar(&height, "height", media.DefaultTexFeltHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexFeltDim, media.MaxTexFeltDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexFeltPreset), "felt material `preset` ("+strings.Join(media.ListTexFeltPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexFeltMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexFeltModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", media.DefaultTexFeltScale, fmt.Sprintf("fiber and mottling tiling `scale` (%g..%g)", media.MinTexFeltScale, media.MaxTexFeltScale))
	fs.Float64Var(&fiberDensity, "fiber-density", media.DefaultTexFeltFiberDensity, fmt.Sprintf("entangled wool fiber `density` (%g..%g)", media.MinTexFeltFiberDensity, media.MaxTexFeltFiberDensity))
	fs.Float64Var(&fuzz, "fuzz", media.DefaultTexFeltFuzz, fmt.Sprintf("surface micro-nap and velvety `fuzz` (%g..%g)", media.MinTexFeltFuzz, media.MaxTexFeltFuzz))
	fs.Float64Var(&pilling, "pilling", media.DefaultTexFeltPilling, fmt.Sprintf("raised wool nub and fiber clump `pilling` (%g..%g)", media.MinTexFeltPilling, media.MaxTexFeltPilling))
	fs.Float64Var(&wear, "wear", media.DefaultTexFeltWear, fmt.Sprintf("chalk, ball-track, brushed sheen, or mottling `wear` (%g..%g)", media.MinTexFeltWear, media.MaxTexFeltWear))
	fs.Int64Var(&seed, "seed", media.DefaultTexFeltSeed, "deterministic integer `seed` for fiber layout and wear variation")
	fs.StringVar(&out, "o", "", "output felt PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion seamless tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion seamless grayscale roughness PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale height/displacement PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion seamless grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texfelt takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texfelt requires -o <output.png>")
		}

		preset, err := media.ParseTexFeltPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexFeltMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tfltCheckIntRange("width", width, media.MinTexFeltDim, media.MaxTexFeltDim); err != nil {
			return err
		}
		if err := tfltCheckIntRange("height", height, media.MinTexFeltDim, media.MaxTexFeltDim); err != nil {
			return err
		}
		if err := tfltCheckFloatRange("scale", scale, media.MinTexFeltScale, media.MaxTexFeltScale); err != nil {
			return err
		}
		if err := tfltCheckFloatRange("fiber-density", fiberDensity, media.MinTexFeltFiberDensity, media.MaxTexFeltFiberDensity); err != nil {
			return err
		}
		if err := tfltCheckFloatRange("fuzz", fuzz, media.MinTexFeltFuzz, media.MaxTexFeltFuzz); err != nil {
			return err
		}
		if err := tfltCheckFloatRange("pilling", pilling, media.MinTexFeltPilling, media.MaxTexFeltPilling); err != nil {
			return err
		}
		if err := tfltCheckFloatRange("wear", wear, media.MinTexFeltWear, media.MaxTexFeltWear); err != nil {
			return err
		}

		opts := media.TexFeltOptions{
			Width:        width,
			Height:       height,
			Preset:       preset,
			Mode:         mode,
			Scale:        scale,
			FiberDensity: fiberDensity,
			Fuzz:         fuzz,
			Pilling:      pilling,
			Wear:         wear,
			Seed:         seed,
			OutNormal:    outNormal,
			OutRoughness: outRoughness,
			OutHeight:    outHeight,
			OutAO:        outAO,
		}

		report, err := media.GenerateTexFeltFile(out, opts)
		if err != nil {
			return err
		}

		doc := tfltResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texfelt"},
			TexFeltReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, density=%.2f, fuzz=%.2f, pilling=%.2f, wear=%.2f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.FiberDensity, report.Fuzz, report.Pilling, report.Wear,
				report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tfltCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tfltCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
