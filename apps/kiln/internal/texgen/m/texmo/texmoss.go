package texmo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmossCommand = &clikit.Command{
	Name:    "texmoss",
	Summary: "Synthesize seamless procedural forest cushion moss, lichen crust, clover turf, swamp peat, and ruin stone moss PBR maps",
	Define:  tmssDefine,
}

type tmssResult struct {
	clikit.Result
	mediatexnormal2height.TexMossReport
}

func tmssDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.IntVar(&width, "width", mediatexnormal2height.DefaultTexMossWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexnormal2height.MinTexMossDim, mediatexnormal2height.MaxTexMossDim))
	fs.IntVar(&height, "height", mediatexnormal2height.DefaultTexMossHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexnormal2height.MinTexMossDim, mediatexnormal2height.MaxTexMossDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexnormal2height.MinTexMossDim, mediatexnormal2height.MaxTexMossDim)
	fs.StringVar(&styleStr, "style", string(mediatexnormal2height.DefaultTexMossStyle), "moss surface `style` ("+strings.Join(mediatexnormal2height.ListTexMossStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexnormal2height.DefaultTexMossMode), "primary output `mode` ("+strings.Join(mediatexnormal2height.ListTexMossModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexnormal2height.DefaultTexMossScale, fmt.Sprintf("noise and colony spatial `frequency` (%g..%g)", mediatexnormal2height.MinTexMossScale, mediatexnormal2height.MaxTexMossScale))
	fs.Float64Var(&coverage, "coverage", mediatexnormal2height.DefaultTexMossCoverage, fmt.Sprintf("moss growth `density` over substrate (%g..%g)", mediatexnormal2height.MinTexMossCoverage, mediatexnormal2height.MaxTexMossCoverage))
	fs.StringVar(&mossColor1, "moss-color1", mediatexnormal2height.DefaultTexMossColor1, "primary sunlit moss `#RRGGBB` hex color")
	fs.StringVar(&mossColor2, "moss-color2", mediatexnormal2height.DefaultTexMossColor2, "secondary shaded moss `#RRGGBB` hex color")
	fs.StringVar(&baseColor, "base-color", mediatexnormal2height.DefaultTexMossBaseColor, "underlying soil or stone `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediatexnormal2height.DefaultTexMossSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex moss takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex moss requires -o <output.png>")
		}

		style, err := mediatexnormal2height.ParseTexMossStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := mediatexnormal2height.ParseTexMossMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tmssCheckIntRange("width", width, mediatexnormal2height.MinTexMossDim, mediatexnormal2height.MaxTexMossDim); err != nil {
			return err
		}
		if err := tmssCheckIntRange("height", height, mediatexnormal2height.MinTexMossDim, mediatexnormal2height.MaxTexMossDim); err != nil {
			return err
		}
		if err := tmssCheckFloatRange("scale", scale, mediatexnormal2height.MinTexMossScale, mediatexnormal2height.MaxTexMossScale); err != nil {
			return err
		}
		if err := tmssCheckFloatRange("coverage", coverage, mediatexnormal2height.MinTexMossCoverage, mediatexnormal2height.MaxTexMossCoverage); err != nil {
			return err
		}

		opts := mediatexnormal2height.TexMossOptions{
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

		report, err := mediatexnormal2height.GenerateTexMossFile(out, opts)
		if err != nil {
			return err
		}

		doc := tmssResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texmoss"},
			TexMossReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, scale=%g, coverage=%.2f, moss=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Scale, report.Coverage, report.MossFraction, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmssCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmssCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
