package text

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/h/texh"
)

var TextartanCommand = &clikit.Command{
	Name:    "textartan",
	Summary: "Synthesize seamless procedural Scottish Highland wool tartan, buffalo-check flannel, Black Watch clan plaid, estate tweed and picnic gingham as one PNG and optional companion maps, or a heavy Highland wool plaid as five PBR maps",
	Define:  ttrtDefine,
	Out:     clikit.OutByStyle,
}

type ttrtResult struct {
	clikit.Result
	mediatexthatch.TexTartanReport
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

	fs.IntVar(&width, "width", mediatexthatch.DefaultTexTartanWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexthatch.MinTexTartanDim, mediatexthatch.MaxTexTartanDim))
	fs.IntVar(&height, "height", mediatexthatch.DefaultTexTartanHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexthatch.MinTexTartanDim, mediatexthatch.MaxTexTartanDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexthatch.MinTexTartanDim, mediatexthatch.MaxTexTartanDim)
	fs.StringVar(&presetStr, "style", string(mediatexthatch.DefaultTexTartanPreset), "tartan plaid `style` ("+strings.Join(mediatexthatch.ListTexTartanPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexthatch.DefaultTexTartanMode), "primary output PBR channel `mode` ("+strings.Join(mediatexthatch.ListTexTartanModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexthatch.DefaultTexTartanScale, fmt.Sprintf("full sett repeat `count` across the tile (%d..%d)", mediatexthatch.MinTexTartanScale, mediatexthatch.MaxTexTartanScale))
	fs.IntVar(&threadCount, "thread-count", mediatexthatch.DefaultTexTartanThreadCount, fmt.Sprintf("warp and weft threads per sett `repeat` (%d..%d)", mediatexthatch.MinTexTartanThreadCount, mediatexthatch.MaxTexTartanThreadCount))
	fs.Float64Var(&weaveDepth, "weave-depth", mediatexthatch.DefaultTexTartanWeaveDepth, fmt.Sprintf("twill or plain-weave micro-relief `depth` (%g..%g)", mediatexthatch.MinTexTartanWeaveDepth, mediatexthatch.MaxTexTartanWeaveDepth))
	fs.Float64Var(&fuzz, "fuzz", mediatexthatch.DefaultTexTartanFuzz, fmt.Sprintf("brushed wool nap and fiber fuzz `intensity` (%g..%g)", mediatexthatch.MinTexTartanFuzz, mediatexthatch.MaxTexTartanFuzz))
	fs.Float64Var(&wear, "wear", mediatexthatch.DefaultTexTartanWear, fmt.Sprintf("surface abrasion and dye fade `amount` (%g..%g)", mediatexthatch.MinTexTartanWear, mediatexthatch.MaxTexTartanWear))
	fs.Int64Var(&seed, "seed", mediatexthatch.DefaultTexTartanSeed, "deterministic integer `seed` for yarn slub, nap, and wear variation")
	fs.StringVar(&out, "o", "", "primary output tartan PNG `file`; with -style "+strings.Join(clikit.VariantValues(nil, texh.TweedTartan), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outNormal, "out-normal", "", "optional companion seamless tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion seamless grayscale roughness PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion seamless grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", texh.TweedTartan)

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
			return clikit.Usagef("gen tex tartan takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex tartan requires -o <output.png>")
		}

		preset, err := mediatexthatch.ParseTexTartanPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexthatch.ListTexTartanPresets(), texh.TweedTartan), ", "), presetStr)
		}
		mode, err := mediatexthatch.ParseTexTartanMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := ttrtCheckIntRange("width", width, mediatexthatch.MinTexTartanDim, mediatexthatch.MaxTexTartanDim); err != nil {
			return err
		}
		if err := ttrtCheckIntRange("height", height, mediatexthatch.MinTexTartanDim, mediatexthatch.MaxTexTartanDim); err != nil {
			return err
		}
		if err := ttrtCheckIntRange("scale", scale, mediatexthatch.MinTexTartanScale, mediatexthatch.MaxTexTartanScale); err != nil {
			return err
		}
		if err := ttrtCheckIntRange("thread-count", threadCount, mediatexthatch.MinTexTartanThreadCount, mediatexthatch.MaxTexTartanThreadCount); err != nil {
			return err
		}
		if err := ttrtCheckFloatRange("weave-depth", weaveDepth, mediatexthatch.MinTexTartanWeaveDepth, mediatexthatch.MaxTexTartanWeaveDepth); err != nil {
			return err
		}
		if err := ttrtCheckFloatRange("fuzz", fuzz, mediatexthatch.MinTexTartanFuzz, mediatexthatch.MaxTexTartanFuzz); err != nil {
			return err
		}
		if err := ttrtCheckFloatRange("wear", wear, mediatexthatch.MinTexTartanWear, mediatexthatch.MaxTexTartanWear); err != nil {
			return err
		}

		opts := mediatexthatch.TexTartanOptions{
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

		report, err := mediatexthatch.GenerateTexTartanFile(out, opts)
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
