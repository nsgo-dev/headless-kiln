package texh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexhoundstoothCommand = &clikit.Command{
	Name:    "texhoundstooth",
	Summary: "Synthesize seamless procedural woven wool houndstooth, detective tweed, puppytooth suiting, Prince of Wales glen check, and upholstery PBR textures",
	Define:  thndDefine,
}

type thndResult struct {
	clikit.Result
	media.TexHoundstoothReport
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

	fs.IntVar(&width, "width", media.DefaultTexHoundstoothWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexHoundstoothDim, media.MaxTexHoundstoothDim))
	fs.IntVar(&height, "height", media.DefaultTexHoundstoothHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexHoundstoothDim, media.MaxTexHoundstoothDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexHoundstoothPreset), "houndstooth fabric `preset` ("+strings.Join(media.ListTexHoundstoothPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexHoundstoothMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexHoundstoothModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexHoundstoothScale, fmt.Sprintf("houndstooth motif repeat `scale` per tile (%d..%d)", media.MinTexHoundstoothScale, media.MaxTexHoundstoothScale))
	fs.IntVar(&threadCount, "thread-count", media.DefaultTexHoundstoothThreadCount, fmt.Sprintf("warp/weft yarns per motif `count` (%d..%d)", media.MinTexHoundstoothThreadCount, media.MaxTexHoundstoothThreadCount))
	fs.Float64Var(&weaveDepth, "weave-depth", media.DefaultTexHoundstoothWeaveDepth, fmt.Sprintf("yarn twill relief and crevice `depth` (%g..%g)", media.MinTexHoundstoothWeaveDepth, media.MaxTexHoundstoothWeaveDepth))
	fs.Float64Var(&fuzz, "fuzz", media.DefaultTexHoundstoothFuzz, fmt.Sprintf("wool micro-fiber nap and slub `fuzz` (%g..%g)", media.MinTexHoundstoothFuzz, media.MaxTexHoundstoothFuzz))
	fs.Float64Var(&wear, "wear", media.DefaultTexHoundstoothWear, fmt.Sprintf("fabric pilling and dye fading `wear` (%g..%g)", media.MinTexHoundstoothWear, media.MaxTexHoundstoothWear))
	fs.Int64Var(&seed, "seed", media.DefaultTexHoundstoothSeed, "deterministic integer `seed` for yarn slubs, fiber fuzz, and wear")
	fs.StringVar(&out, "o", "", "output houndstooth PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texhoundstooth takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texhoundstooth requires -o <output.png>")
		}

		preset, err := media.ParseTexHoundstoothPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexHoundstoothMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := thndCheckIntRange("width", width, media.MinTexHoundstoothDim, media.MaxTexHoundstoothDim); err != nil {
			return err
		}
		if err := thndCheckIntRange("height", height, media.MinTexHoundstoothDim, media.MaxTexHoundstoothDim); err != nil {
			return err
		}
		if err := thndCheckIntRange("scale", scale, media.MinTexHoundstoothScale, media.MaxTexHoundstoothScale); err != nil {
			return err
		}
		if err := thndCheckIntRange("thread-count", threadCount, media.MinTexHoundstoothThreadCount, media.MaxTexHoundstoothThreadCount); err != nil {
			return err
		}
		if err := thndCheckFloatRange("weave-depth", weaveDepth, media.MinTexHoundstoothWeaveDepth, media.MaxTexHoundstoothWeaveDepth); err != nil {
			return err
		}
		if err := thndCheckFloatRange("fuzz", fuzz, media.MinTexHoundstoothFuzz, media.MaxTexHoundstoothFuzz); err != nil {
			return err
		}
		if err := thndCheckFloatRange("wear", wear, media.MinTexHoundstoothWear, media.MaxTexHoundstoothWear); err != nil {
			return err
		}

		opts := media.TexHoundstoothOptions{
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

		report, err := media.GenerateTexHoundstoothFile(out, opts)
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
