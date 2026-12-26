package texv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexvelvetCommand = &clikit.Command{
	Name:    "texvelvet",
	Summary: "Synthesize seamless procedural crushed velvet, tufted Victorian upholstery, embossed Baroque damask, corduroy velveteen, theater-curtain drape, royal crimson velvet, gold-on-burgundy damask brocade and crushed indigo velvet PBR textures",
	Define:  tvlvDefine,
	Out:     clikit.OutByStyle,
}

type tvlvResult struct {
	clikit.Result
	mediatexwear.TexVelvetReport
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

	fs.IntVar(&width, "width", mediatexwear.DefaultTexVelvetWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexwear.MinTexVelvetDim, mediatexwear.MaxTexVelvetDim))
	fs.IntVar(&height, "height", mediatexwear.DefaultTexVelvetHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexwear.MinTexVelvetDim, mediatexwear.MaxTexVelvetDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexwear.MinTexVelvetDim, mediatexwear.MaxTexVelvetDim)
	fs.StringVar(&presetStr, "style", string(mediatexwear.DefaultTexVelvetPreset), "velvet fabric `style` ("+strings.Join(mediatexwear.ListTexVelvetPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexwear.DefaultTexVelvetMode), "primary output PBR channel `mode` ("+strings.Join(mediatexwear.ListTexVelvetModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexwear.DefaultTexVelvetScale, fmt.Sprintf("pattern tiling `scale` multiplier (%g..%g)", mediatexwear.MinTexVelvetScale, mediatexwear.MaxTexVelvetScale))
	fs.Float64Var(&pileStrength, "pile-strength", mediatexwear.DefaultTexVelvetPileStrength, fmt.Sprintf("velvet pile depth and micro-fuzz `strength` (%g..%g)", mediatexwear.MinTexVelvetPileStrength, mediatexwear.MaxTexVelvetPileStrength))
	fs.Float64Var(&sheen, "sheen", mediatexwear.DefaultTexVelvetSheen, fmt.Sprintf("grazing anisotropic velvet `sheen` intensity (%g..%g)", mediatexwear.MinTexVelvetSheen, mediatexwear.MaxTexVelvetSheen))
	fs.Float64Var(&crushAmount, "crush-amount", mediatexwear.DefaultTexVelvetCrushAmount, fmt.Sprintf("swirling crushed nap patch `amount` (%g..%g)", mediatexwear.MinTexVelvetCrushAmount, mediatexwear.MaxTexVelvetCrushAmount))
	fs.IntVar(&tuftCount, "tuft-count", mediatexwear.DefaultTexVelvetTuftCount, fmt.Sprintf("diamond tuft button grid repeat `count` (%d..%d)", mediatexwear.MinTexVelvetTuftCount, mediatexwear.MaxTexVelvetTuftCount))
	fs.Int64Var(&seed, "seed", mediatexwear.DefaultTexVelvetSeed, "deterministic integer `seed` for nap and fiber variation")
	fs.StringVar(&out, "o", "", "output primary velvet PNG `file`; with "+strings.Join(tfbvlStyles, ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tfbvlVariant)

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
			return clikit.Usagef("gen tex velvet takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex velvet requires -o <output.png>")
		}

		preset, err := mediatexwear.ParseTexVelvetPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexwear.ListTexVelvetPresets(), tfbvlVariant), ", "), presetStr)
		}
		mode, err := mediatexwear.ParseTexVelvetMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tvlvCheckIntRange("width", width, mediatexwear.MinTexVelvetDim, mediatexwear.MaxTexVelvetDim); err != nil {
			return err
		}
		if err := tvlvCheckIntRange("height", height, mediatexwear.MinTexVelvetDim, mediatexwear.MaxTexVelvetDim); err != nil {
			return err
		}
		if err := tvlvCheckFloatRange("scale", scale, mediatexwear.MinTexVelvetScale, mediatexwear.MaxTexVelvetScale); err != nil {
			return err
		}
		if err := tvlvCheckFloatRange("pile-strength", pileStrength, mediatexwear.MinTexVelvetPileStrength, mediatexwear.MaxTexVelvetPileStrength); err != nil {
			return err
		}
		if err := tvlvCheckFloatRange("sheen", sheen, mediatexwear.MinTexVelvetSheen, mediatexwear.MaxTexVelvetSheen); err != nil {
			return err
		}
		if err := tvlvCheckFloatRange("crush-amount", crushAmount, mediatexwear.MinTexVelvetCrushAmount, mediatexwear.MaxTexVelvetCrushAmount); err != nil {
			return err
		}
		if err := tvlvCheckIntRange("tuft-count", tuftCount, mediatexwear.MinTexVelvetTuftCount, mediatexwear.MaxTexVelvetTuftCount); err != nil {
			return err
		}

		opts := mediatexwear.TexVelvetOptions{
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

		report, err := mediatexwear.GenerateVelvetFile(out, opts)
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
