package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexwarningCommand = &clikit.Command{
	Name:    "texwarning",
	Summary: "Synthesize seamless procedural industrial hazard stripes, chevrons, caution borders, radiation decals, and sci-fi airlock PBR maps",
	Define:  twrnDefine,
}

type twrnResult struct {
	clikit.Result
	media.TexWarningReport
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
	fs.IntVar(&width, "width", media.DefaultTexWarningWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexWarningDim, media.MaxTexWarningDim))
	fs.IntVar(&height, "height", media.DefaultTexWarningHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexWarningDim, media.MaxTexWarningDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexWarningStyle), "hazard layout `style` ("+strings.Join(media.ListTexWarningStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexWarningMode), "primary output `mode` ("+strings.Join(media.ListTexWarningModes(), ", ")+")")
	fs.IntVar(&stripes, "stripes", media.DefaultTexWarningStripes, fmt.Sprintf("stripe repeat `count` per tile (%d..%d)", media.MinTexWarningStripes, media.MaxTexWarningStripes))
	fs.Float64Var(&wear, "wear", media.DefaultTexWarningWear, fmt.Sprintf("chipped paint and scuffing `intensity` (%g..%g)", media.MinTexWarningWear, media.MaxTexWarningWear))
	fs.StringVar(&color1, "color1", media.DefaultTexWarningColor1, "primary safety hazard `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", media.DefaultTexWarningColor2, "secondary contrast `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexWarningSeed, "deterministic integer `seed` for paint chipping and scuff variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texwarning takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texwarning requires -o <output.png>")
		}

		style, err := media.ParseTexWarningStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := media.ParseTexWarningMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := twrnCheckIntRange("width", width, media.MinTexWarningDim, media.MaxTexWarningDim); err != nil {
			return err
		}
		if err := twrnCheckIntRange("height", height, media.MinTexWarningDim, media.MaxTexWarningDim); err != nil {
			return err
		}
		if err := twrnCheckIntRange("stripes", stripes, media.MinTexWarningStripes, media.MaxTexWarningStripes); err != nil {
			return err
		}
		if err := twrnCheckFloatRange("wear", wear, media.MinTexWarningWear, media.MaxTexWarningWear); err != nil {
			return err
		}

		opts := media.TexWarningOptions{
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

		report, err := media.GenerateTexWarningFile(out, opts)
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
