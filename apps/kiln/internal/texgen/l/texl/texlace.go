package texl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexlaceCommand = &clikit.Command{
	Name:    "texlace",
	Summary: "Synthesize seamless procedural Chantilly floral, Gothic spiderweb, crochet doily, gold filigree, and sheer curtain lace PBR textures",
	Define:  tlceDefine,
}

type tlceResult struct {
	clikit.Result
	mediatexmagic.TexLaceReport
}

func tlceDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width           int
		height          int
		presetStr       string
		modeStr         string
		scale           float64
		threadThickness float64
		motifDensity    float64
		netDensity      float64
		wear            float64
		seed            int64
		out             string
		outNormal       string
		outRoughness    string
		outHeight       string
		outAO           string
		asJSON          bool
	)

	fs.IntVar(&width, "width", mediatexmagic.DefaultTexLaceWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexmagic.MinTexLaceDim, mediatexmagic.MaxTexLaceDim))
	fs.IntVar(&height, "height", mediatexmagic.DefaultTexLaceHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexmagic.MinTexLaceDim, mediatexmagic.MaxTexLaceDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexmagic.MinTexLaceDim, mediatexmagic.MaxTexLaceDim)
	fs.StringVar(&presetStr, "preset", string(mediatexmagic.DefaultTexLacePreset), "lace fabric `preset` ("+strings.Join(mediatexmagic.ListTexLacePresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexmagic.DefaultTexLaceMode), "primary output PBR channel `mode` ("+strings.Join(mediatexmagic.ListTexLaceModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexmagic.DefaultTexLaceScale, fmt.Sprintf("pattern repeat `scale` (%g..%g)", mediatexmagic.MinTexLaceScale, mediatexmagic.MaxTexLaceScale))
	fs.Float64Var(&threadThickness, "thread-thickness", mediatexmagic.DefaultTexLaceThreadThickness, fmt.Sprintf("thread and cordonnet `thickness` (%g..%g)", mediatexmagic.MinTexLaceThreadThickness, mediatexmagic.MaxTexLaceThreadThickness))
	fs.Float64Var(&motifDensity, "motif-density", mediatexmagic.DefaultTexLaceMotifDensity, fmt.Sprintf("embroidered medallion and scroll `density` (%g..%g)", mediatexmagic.MinTexLaceMotifDensity, mediatexmagic.MaxTexLaceMotifDensity))
	fs.Float64Var(&netDensity, "net-density", mediatexmagic.DefaultTexLaceNetDensity, fmt.Sprintf("backing tulle and lattice net `density` (%g..%g)", mediatexmagic.MinTexLaceNetDensity, mediatexmagic.MaxTexLaceNetDensity))
	fs.Float64Var(&wear, "wear", mediatexmagic.DefaultTexLaceWear, fmt.Sprintf("fraying, aging, and patina `wear` (%g..%g)", mediatexmagic.MinTexLaceWear, mediatexmagic.MaxTexLaceWear))
	fs.Int64Var(&seed, "seed", mediatexmagic.DefaultTexLaceSeed, "deterministic integer `seed` for thread tension and wear variation")
	fs.StringVar(&out, "o", "", "output lace PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex lace takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex lace requires -o <output.png>")
		}

		preset, err := mediatexmagic.ParseTexLacePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := mediatexmagic.ParseTexLaceMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tlceCheckIntRange("width", width, mediatexmagic.MinTexLaceDim, mediatexmagic.MaxTexLaceDim); err != nil {
			return err
		}
		if err := tlceCheckIntRange("height", height, mediatexmagic.MinTexLaceDim, mediatexmagic.MaxTexLaceDim); err != nil {
			return err
		}
		if err := tlceCheckFloatRange("scale", scale, mediatexmagic.MinTexLaceScale, mediatexmagic.MaxTexLaceScale); err != nil {
			return err
		}
		if err := tlceCheckFloatRange("thread-thickness", threadThickness, mediatexmagic.MinTexLaceThreadThickness, mediatexmagic.MaxTexLaceThreadThickness); err != nil {
			return err
		}
		if err := tlceCheckFloatRange("motif-density", motifDensity, mediatexmagic.MinTexLaceMotifDensity, mediatexmagic.MaxTexLaceMotifDensity); err != nil {
			return err
		}
		if err := tlceCheckFloatRange("net-density", netDensity, mediatexmagic.MinTexLaceNetDensity, mediatexmagic.MaxTexLaceNetDensity); err != nil {
			return err
		}
		if err := tlceCheckFloatRange("wear", wear, mediatexmagic.MinTexLaceWear, mediatexmagic.MaxTexLaceWear); err != nil {
			return err
		}

		opts := mediatexmagic.TexLaceOptions{
			Width:           width,
			Height:          height,
			Preset:          preset,
			Mode:            mode,
			Scale:           scale,
			ThreadThickness: threadThickness,
			MotifDensity:    motifDensity,
			NetDensity:      netDensity,
			Wear:            wear,
			Seed:            seed,
			OutNormal:       outNormal,
			OutRoughness:    outRoughness,
			OutHeight:       outHeight,
			OutAO:           outAO,
		}

		report, err := mediatexmagic.GenerateTexLaceFile(out, opts)
		if err != nil {
			return err
		}

		doc := tlceResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texlace"},
			TexLaceReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, coverage=%.4f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.ThreadCoverage, report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlceCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tlceCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
