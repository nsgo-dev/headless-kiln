package texl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexlaceCommand = &clikit.Command{
	Name:    "texlace",
	Summary: "Synthesize seamless procedural Chantilly floral, Gothic spiderweb, crochet doily, gold filigree, and sheer curtain lace PBR textures",
	Define:  tlceDefine,
}

type tlceResult struct {
	clikit.Result
	media.TexLaceReport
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

	fs.IntVar(&width, "width", media.DefaultTexLaceWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexLaceDim, media.MaxTexLaceDim))
	fs.IntVar(&height, "height", media.DefaultTexLaceHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexLaceDim, media.MaxTexLaceDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexLacePreset), "lace fabric `preset` ("+strings.Join(media.ListTexLacePresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexLaceMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexLaceModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", media.DefaultTexLaceScale, fmt.Sprintf("pattern repeat `scale` (%g..%g)", media.MinTexLaceScale, media.MaxTexLaceScale))
	fs.Float64Var(&threadThickness, "thread-thickness", media.DefaultTexLaceThreadThickness, fmt.Sprintf("thread and cordonnet `thickness` (%g..%g)", media.MinTexLaceThreadThickness, media.MaxTexLaceThreadThickness))
	fs.Float64Var(&motifDensity, "motif-density", media.DefaultTexLaceMotifDensity, fmt.Sprintf("embroidered medallion and scroll `density` (%g..%g)", media.MinTexLaceMotifDensity, media.MaxTexLaceMotifDensity))
	fs.Float64Var(&netDensity, "net-density", media.DefaultTexLaceNetDensity, fmt.Sprintf("backing tulle and lattice net `density` (%g..%g)", media.MinTexLaceNetDensity, media.MaxTexLaceNetDensity))
	fs.Float64Var(&wear, "wear", media.DefaultTexLaceWear, fmt.Sprintf("fraying, aging, and patina `wear` (%g..%g)", media.MinTexLaceWear, media.MaxTexLaceWear))
	fs.Int64Var(&seed, "seed", media.DefaultTexLaceSeed, "deterministic integer `seed` for thread tension and wear variation")
	fs.StringVar(&out, "o", "", "output lace PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texlace takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texlace requires -o <output.png>")
		}

		preset, err := media.ParseTexLacePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexLaceMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tlceCheckIntRange("width", width, media.MinTexLaceDim, media.MaxTexLaceDim); err != nil {
			return err
		}
		if err := tlceCheckIntRange("height", height, media.MinTexLaceDim, media.MaxTexLaceDim); err != nil {
			return err
		}
		if err := tlceCheckFloatRange("scale", scale, media.MinTexLaceScale, media.MaxTexLaceScale); err != nil {
			return err
		}
		if err := tlceCheckFloatRange("thread-thickness", threadThickness, media.MinTexLaceThreadThickness, media.MaxTexLaceThreadThickness); err != nil {
			return err
		}
		if err := tlceCheckFloatRange("motif-density", motifDensity, media.MinTexLaceMotifDensity, media.MaxTexLaceMotifDensity); err != nil {
			return err
		}
		if err := tlceCheckFloatRange("net-density", netDensity, media.MinTexLaceNetDensity, media.MaxTexLaceNetDensity); err != nil {
			return err
		}
		if err := tlceCheckFloatRange("wear", wear, media.MinTexLaceWear, media.MaxTexLaceWear); err != nil {
			return err
		}

		opts := media.TexLaceOptions{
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

		report, err := media.GenerateTexLaceFile(out, opts)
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
