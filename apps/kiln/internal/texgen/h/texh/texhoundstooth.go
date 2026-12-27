package texh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexhoundstoothCommand = &clikit.Command{
	Name:    "texhoundstooth",
	Summary: "Synthesize seamless procedural houndstooth cloth: classic check, detective tweed, puppytooth suiting, Prince of Wales glen check and upholstery as one PNG and optional companion maps, or fine wool suiting as five PBR maps",
	Define:  thndDefine,
	Out:     clikit.OutByStyle,
}

type thndResult struct {
	clikit.Result
	mediatexmagic.TexHoundstoothReport
}

func thndDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.IntVar(&width, "width", mediatexmagic.DefaultTexHoundstoothWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexmagic.MinTexHoundstoothDim, mediatexmagic.MaxTexHoundstoothDim))
	fs.IntVar(&height, "height", mediatexmagic.DefaultTexHoundstoothHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexmagic.MinTexHoundstoothDim, mediatexmagic.MaxTexHoundstoothDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexmagic.MinTexHoundstoothDim, mediatexmagic.MaxTexHoundstoothDim)
	fs.StringVar(&presetStr, "style", string(mediatexmagic.DefaultTexHoundstoothPreset), "houndstooth fabric `style` ("+strings.Join(mediatexmagic.ListTexHoundstoothPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexmagic.DefaultTexHoundstoothMode), "primary output PBR channel `mode` ("+strings.Join(mediatexmagic.ListTexHoundstoothModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexmagic.DefaultTexHoundstoothScale, fmt.Sprintf("houndstooth motif repeat `scale` per tile (%d..%d)", mediatexmagic.MinTexHoundstoothScale, mediatexmagic.MaxTexHoundstoothScale))
	fs.IntVar(&threadCount, "thread-count", mediatexmagic.DefaultTexHoundstoothThreadCount, fmt.Sprintf("warp/weft yarns per motif `count` (%d..%d)", mediatexmagic.MinTexHoundstoothThreadCount, mediatexmagic.MaxTexHoundstoothThreadCount))
	fs.Float64Var(&weaveDepth, "weave-depth", mediatexmagic.DefaultTexHoundstoothWeaveDepth, fmt.Sprintf("yarn twill relief and crevice `depth` (%g..%g)", mediatexmagic.MinTexHoundstoothWeaveDepth, mediatexmagic.MaxTexHoundstoothWeaveDepth))
	fs.Float64Var(&fuzz, "fuzz", mediatexmagic.DefaultTexHoundstoothFuzz, fmt.Sprintf("wool micro-fiber nap and slub `fuzz` (%g..%g)", mediatexmagic.MinTexHoundstoothFuzz, mediatexmagic.MaxTexHoundstoothFuzz))
	fs.Float64Var(&wear, "wear", mediatexmagic.DefaultTexHoundstoothWear, fmt.Sprintf("fabric pilling and dye fading `wear` (%g..%g)", mediatexmagic.MinTexHoundstoothWear, mediatexmagic.MaxTexHoundstoothWear))
	fs.Int64Var(&seed, "seed", mediatexmagic.DefaultTexHoundstoothSeed, "deterministic integer `seed` for yarn slubs, fiber fuzz, and wear")
	fs.StringVar(&out, "o", "", "output houndstooth PNG `file`; with -style "+strings.Join(clikit.VariantValues(nil, ttwdwHoundstooth), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", ttwdwHoundstooth)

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
			return clikit.Usagef("gen tex houndstooth takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex houndstooth requires -o <output.png>")
		}

		preset, err := mediatexmagic.ParseTexHoundstoothPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexmagic.ListTexHoundstoothPresets(), ttwdwHoundstooth), ", "), presetStr)
		}
		mode, err := mediatexmagic.ParseTexHoundstoothMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := thndCheckIntRange("width", width, mediatexmagic.MinTexHoundstoothDim, mediatexmagic.MaxTexHoundstoothDim); err != nil {
			return err
		}
		if err := thndCheckIntRange("height", height, mediatexmagic.MinTexHoundstoothDim, mediatexmagic.MaxTexHoundstoothDim); err != nil {
			return err
		}
		if err := thndCheckIntRange("scale", scale, mediatexmagic.MinTexHoundstoothScale, mediatexmagic.MaxTexHoundstoothScale); err != nil {
			return err
		}
		if err := thndCheckIntRange("thread-count", threadCount, mediatexmagic.MinTexHoundstoothThreadCount, mediatexmagic.MaxTexHoundstoothThreadCount); err != nil {
			return err
		}
		if err := thndCheckFloatRange("weave-depth", weaveDepth, mediatexmagic.MinTexHoundstoothWeaveDepth, mediatexmagic.MaxTexHoundstoothWeaveDepth); err != nil {
			return err
		}
		if err := thndCheckFloatRange("fuzz", fuzz, mediatexmagic.MinTexHoundstoothFuzz, mediatexmagic.MaxTexHoundstoothFuzz); err != nil {
			return err
		}
		if err := thndCheckFloatRange("wear", wear, mediatexmagic.MinTexHoundstoothWear, mediatexmagic.MaxTexHoundstoothWear); err != nil {
			return err
		}

		opts := mediatexmagic.TexHoundstoothOptions{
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

		report, err := mediatexmagic.GenerateTexHoundstoothFile(out, opts)
		if err != nil {
			return err
		}

		doc := thndResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "texhoundstooth"},
			TexHoundstoothReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%d, threads=%d, depth=%.2f, fuzz=%.2f, wear=%.2f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.ThreadCount, report.WeaveDepth, report.Fuzz, report.Wear,
				report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func thndCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func thndCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
