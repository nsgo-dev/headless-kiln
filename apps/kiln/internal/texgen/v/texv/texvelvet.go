package texv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexvelvetCommand = &clikit.Command{
	Name:    "texvelvet",
	Summary: "Synthesize seamless procedural crushed velvet, tufted Victorian upholstery, embossed Baroque damask, corduroy velveteen, and theater-curtain drape PBR textures",
	Define:  tvlvDefine,
}

type tvlvResult struct {
	clikit.Result
	media.TexVelvetReport
}

func tvlvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		presetStr    string
		modeStr      string
		scale        float64
		pileStrength float64
		sheen        float64
		crushAmount  float64
		tuftCount    int
		seed         int64
		out          string
		outNormal    string
		outRoughness string
		outHeight    string
		outAO        string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexVelvetWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexVelvetDim, media.MaxTexVelvetDim))
	fs.IntVar(&height, "height", media.DefaultTexVelvetHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexVelvetDim, media.MaxTexVelvetDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexVelvetPreset), "velvet fabric `preset` ("+strings.Join(media.ListTexVelvetPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexVelvetMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexVelvetModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", media.DefaultTexVelvetScale, fmt.Sprintf("pattern tiling `scale` multiplier (%g..%g)", media.MinTexVelvetScale, media.MaxTexVelvetScale))
	fs.Float64Var(&pileStrength, "pile-strength", media.DefaultTexVelvetPileStrength, fmt.Sprintf("velvet pile depth and micro-fuzz `strength` (%g..%g)", media.MinTexVelvetPileStrength, media.MaxTexVelvetPileStrength))
	fs.Float64Var(&sheen, "sheen", media.DefaultTexVelvetSheen, fmt.Sprintf("grazing anisotropic velvet `sheen` intensity (%g..%g)", media.MinTexVelvetSheen, media.MaxTexVelvetSheen))
	fs.Float64Var(&crushAmount, "crush-amount", media.DefaultTexVelvetCrushAmount, fmt.Sprintf("swirling crushed nap patch `amount` (%g..%g)", media.MinTexVelvetCrushAmount, media.MaxTexVelvetCrushAmount))
	fs.IntVar(&tuftCount, "tuft-count", media.DefaultTexVelvetTuftCount, fmt.Sprintf("diamond tuft button grid repeat `count` (%d..%d)", media.MinTexVelvetTuftCount, media.MaxTexVelvetTuftCount))
	fs.Int64Var(&seed, "seed", media.DefaultTexVelvetSeed, "deterministic integer `seed` for nap and fiber variation")
	fs.StringVar(&out, "o", "", "output primary velvet PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texvelvet takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texvelvet requires -o <output.png>")
		}

		preset, err := media.ParseTexVelvetPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexVelvetMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tvlvCheckIntRange("width", width, media.MinTexVelvetDim, media.MaxTexVelvetDim); err != nil {
			return err
		}
		if err := tvlvCheckIntRange("height", height, media.MinTexVelvetDim, media.MaxTexVelvetDim); err != nil {
			return err
		}
		if err := tvlvCheckFloatRange("scale", scale, media.MinTexVelvetScale, media.MaxTexVelvetScale); err != nil {
			return err
		}
		if err := tvlvCheckFloatRange("pile-strength", pileStrength, media.MinTexVelvetPileStrength, media.MaxTexVelvetPileStrength); err != nil {
			return err
		}
		if err := tvlvCheckFloatRange("sheen", sheen, media.MinTexVelvetSheen, media.MaxTexVelvetSheen); err != nil {
			return err
		}
		if err := tvlvCheckFloatRange("crush-amount", crushAmount, media.MinTexVelvetCrushAmount, media.MaxTexVelvetCrushAmount); err != nil {
			return err
		}
		if err := tvlvCheckIntRange("tuft-count", tuftCount, media.MinTexVelvetTuftCount, media.MaxTexVelvetTuftCount); err != nil {
			return err
		}

		opts := media.TexVelvetOptions{
			Width:        width,
			Height:       height,
			Preset:       preset,
			Mode:         mode,
			Scale:        scale,
			PileStrength: pileStrength,
			Sheen:        sheen,
			CrushAmount:  crushAmount,
			TuftCount:    tuftCount,
			Seed:         seed,
			OutNormal:    outNormal,
			OutRoughness: outRoughness,
			OutHeight:    outHeight,
			OutAO:        outAO,
		}

		report, err := media.GenerateVelvetFile(out, opts)
		if err != nil {
			return err
		}

		doc := tvlvResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texvelvet"},
			TexVelvetReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, pile=%.2f, sheen=%.2f, crush=%.2f, tufts=%d, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.PileStrength, report.Sheen, report.CrushAmount, report.TuftCount,
				report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tvlvCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tvlvCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
