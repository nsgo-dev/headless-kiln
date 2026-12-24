package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexwarningCommand = &clikit.Command{
	Name:    "texwarning",
	Summary: "Synthesize seamless procedural industrial hazard stripes, chevrons, caution borders, radiation decals, and sci-fi airlock PBR maps",
	Define:  twrnDefine,
}

type twrnResult struct {
	clikit.Result
	mediatexwear.TexWarningReport
}

func twrnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outRoughness string
		outMetallic  string
		outMask      string
		width        int
		height       int
		styleStr     string
		modeStr      string
		stripes      int
		wear         float64
		color1       string
		color2       string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary hazard warning PNG `file` (required)")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional extra grayscale metallic mask PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale stripe pattern mask PNG `file`")
	fs.IntVar(&width, "width", mediatexwear.DefaultTexWarningWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexwear.MinTexWarningDim, mediatexwear.MaxTexWarningDim))
	fs.IntVar(&height, "height", mediatexwear.DefaultTexWarningHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexwear.MinTexWarningDim, mediatexwear.MaxTexWarningDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexwear.MinTexWarningDim, mediatexwear.MaxTexWarningDim)
	fs.StringVar(&styleStr, "style", string(mediatexwear.DefaultTexWarningStyle), "hazard layout `style` ("+strings.Join(mediatexwear.ListTexWarningStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexwear.DefaultTexWarningMode), "primary output `mode` ("+strings.Join(mediatexwear.ListTexWarningModes(), ", ")+")")
	fs.IntVar(&stripes, "stripes", mediatexwear.DefaultTexWarningStripes, fmt.Sprintf("stripe repeat `count` per tile (%d..%d)", mediatexwear.MinTexWarningStripes, mediatexwear.MaxTexWarningStripes))
	fs.Float64Var(&wear, "wear", mediatexwear.DefaultTexWarningWear, fmt.Sprintf("chipped paint and scuffing `intensity` (%g..%g)", mediatexwear.MinTexWarningWear, mediatexwear.MaxTexWarningWear))
	fs.StringVar(&color1, "color1", mediatexwear.DefaultTexWarningColor1, "primary safety hazard `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", mediatexwear.DefaultTexWarningColor2, "secondary contrast `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediatexwear.DefaultTexWarningSeed, "deterministic integer `seed` for paint chipping and scuff variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex warning takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex warning requires -o <output.png>")
		}

		style, err := mediatexwear.ParseTexWarningStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := mediatexwear.ParseTexWarningMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := twrnCheckIntRange("width", width, mediatexwear.MinTexWarningDim, mediatexwear.MaxTexWarningDim); err != nil {
			return err
		}
		if err := twrnCheckIntRange("height", height, mediatexwear.MinTexWarningDim, mediatexwear.MaxTexWarningDim); err != nil {
			return err
		}
		if err := twrnCheckIntRange("stripes", stripes, mediatexwear.MinTexWarningStripes, mediatexwear.MaxTexWarningStripes); err != nil {
			return err
		}
		if err := twrnCheckFloatRange("wear", wear, mediatexwear.MinTexWarningWear, mediatexwear.MaxTexWarningWear); err != nil {
			return err
		}

		opts := mediatexwear.TexWarningOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Stripes:      stripes,
			Wear:         wear,
			Color1:       color1,
			Color2:       color2,
			Seed:         seed,
			OutRoughness: outRoughness,
			OutMetallic:  outMetallic,
			OutMask:      outMask,
		}

		report, err := mediatexwear.GenerateTexWarningFile(out, opts)
		if err != nil {
			return err
		}

		doc := twrnResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texwarning"},
			TexWarningReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, stripes=%d, wear=%.2f, mask=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Stripes, report.Wear, report.MaskCoverage, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twrnCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twrnCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
