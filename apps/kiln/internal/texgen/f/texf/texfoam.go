package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexfoamCommand = &clikit.Command{
	Name:    "texfoam",
	Summary: "Synthesize seamless procedural acoustic wedge foam, ocean seafoam, styrofoam beads, open-cell sponge, and tactical EVA foam PBR textures",
	Define:  tfomDefine,
}

type tfomResult struct {
	clikit.Result
	mediatexfoam.TexFoamReport
}

func tfomDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		presetStr    string
		modeStr      string
		scale        float64
		cellDensity  float64
		ridgeCount   int
		poreDepth    float64
		wear         float64
		seed         int64
		out          string
		outNormal    string
		outRoughness string
		outHeight    string
		outAO        string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexfoam.DefaultTexFoamWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexfoam.MinTexFoamDim, mediatexfoam.MaxTexFoamDim))
	fs.IntVar(&height, "height", mediatexfoam.DefaultTexFoamHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexfoam.MinTexFoamDim, mediatexfoam.MaxTexFoamDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexfoam.MinTexFoamDim, mediatexfoam.MaxTexFoamDim)
	fs.StringVar(&presetStr, "style", string(mediatexfoam.DefaultTexFoamPreset), "foam material `style` ("+strings.Join(mediatexfoam.ListTexFoamPresets(), ", ")+"); kiln gen tex acoustic is the full version of acoustic")
	fs.StringVar(&modeStr, "mode", string(mediatexfoam.DefaultTexFoamMode), "primary output PBR channel `mode` ("+strings.Join(mediatexfoam.ListTexFoamModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexfoam.DefaultTexFoamScale, fmt.Sprintf("pattern tiling `scale` multiplier (%g..%g)", mediatexfoam.MinTexFoamScale, mediatexfoam.MaxTexFoamScale))
	fs.Float64Var(&cellDensity, "cell-density", mediatexfoam.DefaultTexFoamCellDensity, fmt.Sprintf("bubble, bead, or pore `density` multiplier (%g..%g)", mediatexfoam.MinTexFoamCellDensity, mediatexfoam.MaxTexFoamCellDensity))
	fs.IntVar(&ridgeCount, "ridge-count", mediatexfoam.DefaultTexFoamRidgeCount, fmt.Sprintf("acoustic wedge or EVA diamond tread `count` (%d..%d)", mediatexfoam.MinTexFoamRidgeCount, mediatexfoam.MaxTexFoamRidgeCount))
	fs.Float64Var(&poreDepth, "pore-depth", mediatexfoam.DefaultTexFoamPoreDepth, fmt.Sprintf("pore, seam, or tread relief `depth` (%g..%g)", mediatexfoam.MinTexFoamPoreDepth, mediatexfoam.MaxTexFoamPoreDepth))
	fs.Float64Var(&wear, "wear", mediatexfoam.DefaultTexFoamWear, fmt.Sprintf("surface scuffing, compression, and aging `wear` (%g..%g)", mediatexfoam.MinTexFoamWear, mediatexfoam.MaxTexFoamWear))
	fs.Int64Var(&seed, "seed", mediatexfoam.DefaultTexFoamSeed, "deterministic integer `seed` for cellular and noise variation")
	fs.StringVar(&out, "o", "", "primary output foam PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion seamless tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion seamless grayscale roughness PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion seamless grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex foam takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex foam requires -o <output.png>")
		}

		preset, err := mediatexfoam.ParseTexFoamPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := mediatexfoam.ParseTexFoamMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tfomCheckIntRange("width", width, mediatexfoam.MinTexFoamDim, mediatexfoam.MaxTexFoamDim); err != nil {
			return err
		}
		if err := tfomCheckIntRange("height", height, mediatexfoam.MinTexFoamDim, mediatexfoam.MaxTexFoamDim); err != nil {
			return err
		}
		if err := tfomCheckFloatRange("scale", scale, mediatexfoam.MinTexFoamScale, mediatexfoam.MaxTexFoamScale); err != nil {
			return err
		}
		if err := tfomCheckFloatRange("cell-density", cellDensity, mediatexfoam.MinTexFoamCellDensity, mediatexfoam.MaxTexFoamCellDensity); err != nil {
			return err
		}
		if err := tfomCheckIntRange("ridge-count", ridgeCount, mediatexfoam.MinTexFoamRidgeCount, mediatexfoam.MaxTexFoamRidgeCount); err != nil {
			return err
		}
		if err := tfomCheckFloatRange("pore-depth", poreDepth, mediatexfoam.MinTexFoamPoreDepth, mediatexfoam.MaxTexFoamPoreDepth); err != nil {
			return err
		}
		if err := tfomCheckFloatRange("wear", wear, mediatexfoam.MinTexFoamWear, mediatexfoam.MaxTexFoamWear); err != nil {
			return err
		}

		opts := mediatexfoam.TexFoamOptions{
			Width:        width,
			Height:       height,
			Preset:       preset,
			Mode:         mode,
			Scale:        scale,
			CellDensity:  cellDensity,
			RidgeCount:   ridgeCount,
			PoreDepth:    poreDepth,
			Wear:         wear,
			Seed:         seed,
			OutNormal:    outNormal,
			OutRoughness: outRoughness,
			OutHeight:    outHeight,
			OutAO:        outAO,
		}

		report, err := mediatexfoam.GenerateTexFoamFile(out, opts)
		if err != nil {
			return err
		}

		doc := tfomResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texfoam"},
			TexFoamReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, cells=%.2f, ridges=%d, depth=%.2f, wear=%.2f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.CellDensity, report.RidgeCount, report.PoreDepth, report.Wear,
				report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tfomCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tfomCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
