package texsu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexsuedeCommand = &clikit.Command{
	Name:    "texsuede",
	Summary: "Synthesize seamless procedural brushed buckskin suede, nubuck leather, charcoal Alcantara microsuede, saddle-stitched suede panels, and distressed tactical suede PBR textures; kiln gen tex leather makes smooth and grained leather",
	Define:  tsudDefine,
}

type tsudResult struct {
	clikit.Result
	mediatexthatch.TexSuedeReport
}

func tsudDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		presetStr    string
		modeStr      string
		scale        float64
		napStrength  float64
		grainScale   float64
		scuffAmount  float64
		stitching    float64
		seed         int64
		out          string
		outNormal    string
		outRoughness string
		outHeight    string
		outAO        string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexthatch.DefaultTexSuedeWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexthatch.MinTexSuedeDim, mediatexthatch.MaxTexSuedeDim))
	fs.IntVar(&height, "height", mediatexthatch.DefaultTexSuedeHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexthatch.MinTexSuedeDim, mediatexthatch.MaxTexSuedeDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexthatch.MinTexSuedeDim, mediatexthatch.MaxTexSuedeDim)
	fs.StringVar(&presetStr, "style", string(mediatexthatch.DefaultTexSuedePreset), "suede material `style` ("+strings.Join(mediatexthatch.ListTexSuedePresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexthatch.DefaultTexSuedeMode), "primary output PBR channel `mode` ("+strings.Join(mediatexthatch.ListTexSuedeModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexthatch.DefaultTexSuedeScale, fmt.Sprintf("directional nap cloud and panel repeat `scale` (%g..%g)", mediatexthatch.MinTexSuedeScale, mediatexthatch.MaxTexSuedeScale))
	fs.Float64Var(&napStrength, "nap-strength", mediatexthatch.DefaultTexSuedeNapStrength, fmt.Sprintf("brushed directional nap cloud `strength` (%g..%g)", mediatexthatch.MinTexSuedeNapStrength, mediatexthatch.MaxTexSuedeNapStrength))
	fs.Float64Var(&grainScale, "grain-scale", mediatexthatch.DefaultTexSuedeGrainScale, fmt.Sprintf("micro-fiber suede grain frequency `scale` (%g..%g)", mediatexthatch.MinTexSuedeGrainScale, mediatexthatch.MaxTexSuedeGrainScale))
	fs.Float64Var(&scuffAmount, "scuff-amount", mediatexthatch.DefaultTexSuedeScuffAmount, fmt.Sprintf("scuff streak and burnished wear `amount` (%g..%g)", mediatexthatch.MinTexSuedeScuffAmount, mediatexthatch.MaxTexSuedeScuffAmount))
	fs.Float64Var(&stitching, "stitching", mediatexthatch.DefaultTexSuedeStitching, fmt.Sprintf("recessed seam and saddle-stitching `intensity` (%g..%g)", mediatexthatch.MinTexSuedeStitching, mediatexthatch.MaxTexSuedeStitching))
	fs.Int64Var(&seed, "seed", mediatexthatch.DefaultTexSuedeSeed, "deterministic integer `seed` for nap, scuff, and panel variation")
	fs.StringVar(&out, "o", "", "primary output suede PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion seamless tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex suede takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex suede requires -o <output.png>")
		}

		preset, err := mediatexthatch.ParseTexSuedePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := mediatexthatch.ParseTexSuedeMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tsudCheckIntRange("width", width, mediatexthatch.MinTexSuedeDim, mediatexthatch.MaxTexSuedeDim); err != nil {
			return err
		}
		if err := tsudCheckIntRange("height", height, mediatexthatch.MinTexSuedeDim, mediatexthatch.MaxTexSuedeDim); err != nil {
			return err
		}
		if err := tsudCheckFloatRange("scale", scale, mediatexthatch.MinTexSuedeScale, mediatexthatch.MaxTexSuedeScale); err != nil {
			return err
		}
		if err := tsudCheckFloatRange("nap-strength", napStrength, mediatexthatch.MinTexSuedeNapStrength, mediatexthatch.MaxTexSuedeNapStrength); err != nil {
			return err
		}
		if err := tsudCheckFloatRange("grain-scale", grainScale, mediatexthatch.MinTexSuedeGrainScale, mediatexthatch.MaxTexSuedeGrainScale); err != nil {
			return err
		}
		if err := tsudCheckFloatRange("scuff-amount", scuffAmount, mediatexthatch.MinTexSuedeScuffAmount, mediatexthatch.MaxTexSuedeScuffAmount); err != nil {
			return err
		}
		if err := tsudCheckFloatRange("stitching", stitching, mediatexthatch.MinTexSuedeStitching, mediatexthatch.MaxTexSuedeStitching); err != nil {
			return err
		}

		opts := mediatexthatch.TexSuedeOptions{
			Width:        width,
			Height:       height,
			Preset:       preset,
			Mode:         mode,
			Scale:        scale,
			NapStrength:  napStrength,
			GrainScale:   grainScale,
			ScuffAmount:  scuffAmount,
			Stitching:    stitching,
			Seed:         seed,
			OutNormal:    outNormal,
			OutRoughness: outRoughness,
			OutHeight:    outHeight,
			OutAO:        outAO,
		}

		report, err := mediatexthatch.GenerateSuedeFiles(out, opts)
		if err != nil {
			return err
		}

		doc := tsudResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texsuede"},
			TexSuedeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, nap=%.2f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.NapStrength, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsudCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsudCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
