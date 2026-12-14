package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texmossCommand = &command{
	name:    "texmoss",
	summary: "Synthesize seamless procedural forest cushion moss, lichen crust, clover turf, swamp peat, and ruin stone moss PBR maps",
	define:  tmssDefine,
}

type tmssResult struct {
	result
	media.TexMossReport
}

func tmssDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		width        int
		height       int
		styleStr     string
		modeStr      string
		scale        float64
		coverage     float64
		mossColor1   string
		mossColor2   string
		baseColor    string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary moss texture PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale moss-coverage splatmask PNG `file`")
	fs.IntVar(&width, "width", media.DefaultTexMossWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexMossDim, media.MaxTexMossDim))
	fs.IntVar(&height, "height", media.DefaultTexMossHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexMossDim, media.MaxTexMossDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexMossStyle), "moss surface `style` ("+strings.Join(media.ListTexMossStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexMossMode), "primary output `mode` ("+strings.Join(media.ListTexMossModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", media.DefaultTexMossScale, fmt.Sprintf("noise and colony spatial `frequency` (%g..%g)", media.MinTexMossScale, media.MaxTexMossScale))
	fs.Float64Var(&coverage, "coverage", media.DefaultTexMossCoverage, fmt.Sprintf("moss growth `density` over substrate (%g..%g)", media.MinTexMossCoverage, media.MaxTexMossCoverage))
	fs.StringVar(&mossColor1, "moss-color1", media.DefaultTexMossColor1, "primary sunlit moss `#RRGGBB` hex color")
	fs.StringVar(&mossColor2, "moss-color2", media.DefaultTexMossColor2, "secondary shaded moss `#RRGGBB` hex color")
	fs.StringVar(&baseColor, "base-color", media.DefaultTexMossBaseColor, "underlying soil or stone `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexMossSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texmoss takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texmoss requires -o <output.png>")
		}

		style, err := media.ParseTexMossStyle(styleStr)
		if err != nil {
			return usagef("-style: %v", err)
		}
		mode, err := media.ParseTexMossMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if err := tmssCheckIntRange("width", width, media.MinTexMossDim, media.MaxTexMossDim); err != nil {
			return err
		}
		if err := tmssCheckIntRange("height", height, media.MinTexMossDim, media.MaxTexMossDim); err != nil {
			return err
		}
		if err := tmssCheckFloatRange("scale", scale, media.MinTexMossScale, media.MaxTexMossScale); err != nil {
			return err
		}
		if err := tmssCheckFloatRange("coverage", coverage, media.MinTexMossCoverage, media.MaxTexMossCoverage); err != nil {
			return err
		}

		opts := media.TexMossOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Scale:        scale,
			Coverage:     coverage,
			CoverageSet:  true,
			MossColor1:   mossColor1,
			MossColor2:   mossColor2,
			BaseColor:    baseColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := media.GenerateTexMossFile(out, opts)
		if err != nil {
			return err
		}

		doc := tmssResult{
			result:        result{Version: jsonVersion, Command: "texmoss"},
			TexMossReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, style=%s, mode=%s, scale=%g, coverage=%.2f, moss=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Scale, report.Coverage, report.MossFraction, report.MeanLuminance)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tmssCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmssCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
