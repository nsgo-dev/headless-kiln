package texpa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexpaisleyCommand = &clikit.Command{
	Name:    "texpaisley",
	Summary: "Synthesize seamless procedural Kashmiri silk, bandana cotton, Victorian brocade, bohemian indigo linen, and 1970s velvet paisley PBR maps",
	Define:  tpsyDefine,
}

type tpsyResult struct {
	clikit.Result
	mediatexpixelscale.TexPaisleyReport
}

func tpsyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width          int
		height         int
		presetStr      string
		modeStr        string
		scale          float64
		motifDensity   float64
		weaveDepth     float64
		metallicAccent float64
		wear           float64
		seed           int64
		out            string
		outNormal      string
		outRoughness   string
		outHeight      string
		outAO          string
		asJSON         bool
	)

	fs.IntVar(&width, "width", mediatexpixelscale.DefaultTexPaisleyWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexpixelscale.MinTexPaisleyDim, mediatexpixelscale.MaxTexPaisleyDim))
	fs.IntVar(&height, "height", mediatexpixelscale.DefaultTexPaisleyHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexpixelscale.MinTexPaisleyDim, mediatexpixelscale.MaxTexPaisleyDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexpixelscale.MinTexPaisleyDim, mediatexpixelscale.MaxTexPaisleyDim)
	fs.StringVar(&presetStr, "preset", string(mediatexpixelscale.DefaultTexPaisleyPreset), "paisley textile `preset` ("+strings.Join(mediatexpixelscale.ListTexPaisleyPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexpixelscale.DefaultTexPaisleyMode), "primary output PBR channel `mode` ("+strings.Join(mediatexpixelscale.ListTexPaisleyModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexpixelscale.DefaultTexPaisleyScale, fmt.Sprintf("pattern tiling `scale` multiplier (%g..%g)", mediatexpixelscale.MinTexPaisleyScale, mediatexpixelscale.MaxTexPaisleyScale))
	fs.Float64Var(&motifDensity, "motif-density", mediatexpixelscale.DefaultTexPaisleyMotifDensity, fmt.Sprintf("paisley boteh and floral filler `density` (%g..%g)", mediatexpixelscale.MinTexPaisleyMotifDensity, mediatexpixelscale.MaxTexPaisleyMotifDensity))
	fs.Float64Var(&weaveDepth, "weave-depth", mediatexpixelscale.DefaultTexPaisleyWeaveDepth, fmt.Sprintf("textile weave and nap relief `depth` (%g..%g)", mediatexpixelscale.MinTexPaisleyWeaveDepth, mediatexpixelscale.MaxTexPaisleyWeaveDepth))
	fs.Float64Var(&metallicAccent, "metallic-accent", mediatexpixelscale.DefaultTexPaisleyMetallicAccent, fmt.Sprintf("metallic gold thread sheen `intensity` (%g..%g)", mediatexpixelscale.MinTexPaisleyMetallicAccent, mediatexpixelscale.MaxTexPaisleyMetallicAccent))
	fs.Float64Var(&wear, "wear", mediatexpixelscale.DefaultTexPaisleyWear, fmt.Sprintf("fabric fading and fiber wear `intensity` (%g..%g)", mediatexpixelscale.MinTexPaisleyWear, mediatexpixelscale.MaxTexPaisleyWear))
	fs.Int64Var(&seed, "seed", mediatexpixelscale.DefaultTexPaisleySeed, "deterministic integer `seed` for paisley motif placement and variation")
	fs.StringVar(&out, "o", "", "output primary paisley PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex paisley takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex paisley requires -o <output.png>")
		}

		preset, err := mediatexpixelscale.ParseTexPaisleyPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := mediatexpixelscale.ParseTexPaisleyMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tpsyCheckIntRange("width", width, mediatexpixelscale.MinTexPaisleyDim, mediatexpixelscale.MaxTexPaisleyDim); err != nil {
			return err
		}
		if err := tpsyCheckIntRange("height", height, mediatexpixelscale.MinTexPaisleyDim, mediatexpixelscale.MaxTexPaisleyDim); err != nil {
			return err
		}
		if err := tpsyCheckFloatRange("scale", scale, mediatexpixelscale.MinTexPaisleyScale, mediatexpixelscale.MaxTexPaisleyScale); err != nil {
			return err
		}
		if err := tpsyCheckFloatRange("motif-density", motifDensity, mediatexpixelscale.MinTexPaisleyMotifDensity, mediatexpixelscale.MaxTexPaisleyMotifDensity); err != nil {
			return err
		}
		if err := tpsyCheckFloatRange("weave-depth", weaveDepth, mediatexpixelscale.MinTexPaisleyWeaveDepth, mediatexpixelscale.MaxTexPaisleyWeaveDepth); err != nil {
			return err
		}
		if err := tpsyCheckFloatRange("metallic-accent", metallicAccent, mediatexpixelscale.MinTexPaisleyMetallicAccent, mediatexpixelscale.MaxTexPaisleyMetallicAccent); err != nil {
			return err
		}
		if err := tpsyCheckFloatRange("wear", wear, mediatexpixelscale.MinTexPaisleyWear, mediatexpixelscale.MaxTexPaisleyWear); err != nil {
			return err
		}

		opts := mediatexpixelscale.TexPaisleyOptions{
			Width:          width,
			Height:         height,
			Preset:         preset,
			Mode:           mode,
			Scale:          scale,
			MotifDensity:   motifDensity,
			WeaveDepth:     weaveDepth,
			MetallicAccent: metallicAccent,
			Wear:           wear,
			Seed:           seed,
			OutNormal:      outNormal,
			OutRoughness:   outRoughness,
			OutHeight:      outHeight,
			OutAO:          outAO,
		}

		report, err := mediatexpixelscale.GenerateTexPaisleyFile(out, opts)
		if err != nil {
			return err
		}

		doc := tpsyResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texpaisley"},
			TexPaisleyReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, motif=%.4f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.MotifCoverage, report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tpsyCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tpsyCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
