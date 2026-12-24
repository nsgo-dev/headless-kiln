package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexfeltCommand = &clikit.Command{
	Name:    "texfelt",
	Summary: "Synthesize seamless procedural billiard baize, architectural acoustic wool, nomadic yurt wool, craft needle-felt, and vintage fur-felt PBR textures",
	Define:  tfltDefine,
}

type tfltResult struct {
	clikit.Result
	mediatexfoam.TexFeltReport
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

	fs.IntVar(&width, "width", mediatexfoam.DefaultTexFeltWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexfoam.MinTexFeltDim, mediatexfoam.MaxTexFeltDim))
	fs.IntVar(&height, "height", mediatexfoam.DefaultTexFeltHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexfoam.MinTexFeltDim, mediatexfoam.MaxTexFeltDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexfoam.MinTexFeltDim, mediatexfoam.MaxTexFeltDim)
	fs.StringVar(&presetStr, "preset", string(mediatexfoam.DefaultTexFeltPreset), "felt material `preset` ("+strings.Join(mediatexfoam.ListTexFeltPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexfoam.DefaultTexFeltMode), "primary output PBR channel `mode` ("+strings.Join(mediatexfoam.ListTexFeltModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexfoam.DefaultTexFeltScale, fmt.Sprintf("fiber and mottling tiling `scale` (%g..%g)", mediatexfoam.MinTexFeltScale, mediatexfoam.MaxTexFeltScale))
	fs.Float64Var(&fiberDensity, "fiber-density", mediatexfoam.DefaultTexFeltFiberDensity, fmt.Sprintf("entangled wool fiber `density` (%g..%g)", mediatexfoam.MinTexFeltFiberDensity, mediatexfoam.MaxTexFeltFiberDensity))
	fs.Float64Var(&fuzz, "fuzz", mediatexfoam.DefaultTexFeltFuzz, fmt.Sprintf("surface micro-nap and velvety `fuzz` (%g..%g)", mediatexfoam.MinTexFeltFuzz, mediatexfoam.MaxTexFeltFuzz))
	fs.Float64Var(&pilling, "pilling", mediatexfoam.DefaultTexFeltPilling, fmt.Sprintf("raised wool nub and fiber clump `pilling` (%g..%g)", mediatexfoam.MinTexFeltPilling, mediatexfoam.MaxTexFeltPilling))
	fs.Float64Var(&wear, "wear", mediatexfoam.DefaultTexFeltWear, fmt.Sprintf("chalk, ball-track, brushed sheen, or mottling `wear` (%g..%g)", mediatexfoam.MinTexFeltWear, mediatexfoam.MaxTexFeltWear))
	fs.Int64Var(&seed, "seed", mediatexfoam.DefaultTexFeltSeed, "deterministic integer `seed` for fiber layout and wear variation")
	fs.StringVar(&out, "o", "", "output felt PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion seamless tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion seamless grayscale roughness PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale height/displacement PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion seamless grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex felt takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex felt requires -o <output.png>")
		}

		preset, err := mediatexfoam.ParseTexFeltPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := mediatexfoam.ParseTexFeltMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tfltCheckIntRange("width", width, mediatexfoam.MinTexFeltDim, mediatexfoam.MaxTexFeltDim); err != nil {
			return err
		}
		if err := tfltCheckIntRange("height", height, mediatexfoam.MinTexFeltDim, mediatexfoam.MaxTexFeltDim); err != nil {
			return err
		}
		if err := tfltCheckFloatRange("scale", scale, mediatexfoam.MinTexFeltScale, mediatexfoam.MaxTexFeltScale); err != nil {
			return err
		}
		if err := tfltCheckFloatRange("fiber-density", fiberDensity, mediatexfoam.MinTexFeltFiberDensity, mediatexfoam.MaxTexFeltFiberDensity); err != nil {
			return err
		}
		if err := tfltCheckFloatRange("fuzz", fuzz, mediatexfoam.MinTexFeltFuzz, mediatexfoam.MaxTexFeltFuzz); err != nil {
			return err
		}
		if err := tfltCheckFloatRange("pilling", pilling, mediatexfoam.MinTexFeltPilling, mediatexfoam.MaxTexFeltPilling); err != nil {
			return err
		}
		if err := tfltCheckFloatRange("wear", wear, mediatexfoam.MinTexFeltWear, mediatexfoam.MaxTexFeltWear); err != nil {
			return err
		}

		opts := mediatexfoam.TexFeltOptions{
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

		report, err := mediatexfoam.GenerateTexFeltFile(out, opts)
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
