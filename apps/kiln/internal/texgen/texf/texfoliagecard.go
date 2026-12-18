package texf

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexfoliagecardCommand = &clikit.Command{
	Name:    "texfoliagecard",
	Summary: "Synthesize procedural game foliage cards (branch, fern, grass, pine, vine) with albedo, alpha dilation, mask, normal, and translucency maps",
	Define:  tfgcDefine,
}

type tfgcResult struct {
	clikit.Result
	media.TexFoliageCardReport
}

func tfgcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width           int
		height          int
		kindStr         string
		modeStr         string
		density         float64
		dilate          int
		color1          string
		color2          string
		stemColor       string
		seed            int64
		out             string
		outMask         string
		outNormal       string
		outTranslucency string
		asJSON          bool
	)

	fs.IntVar(&width, "width", media.DefaultTexFoliageCardWidth, fmt.Sprintf("output foliage card `width` in pixels (%d..%d)", media.MinTexFoliageCardDim, media.MaxTexFoliageCardDim))
	fs.IntVar(&height, "height", media.DefaultTexFoliageCardHeight, fmt.Sprintf("output foliage card `height` in pixels (%d..%d)", media.MinTexFoliageCardDim, media.MaxTexFoliageCardDim))
	fs.StringVar(&kindStr, "kind", string(media.DefaultTexFoliageCardKind), "foliage card `kind` ("+strings.Join(media.ListTexFoliageCardKinds(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexFoliageCardMode), "primary output channel `mode` ("+strings.Join(media.ListTexFoliageCardModes(), ", ")+")")
	fs.Float64Var(&density, "density", media.DefaultTexFoliageCardDensity, fmt.Sprintf("leaf/blade count `density` multiplier (%g..%g)", media.MinTexFoliageCardDensity, media.MaxTexFoliageCardDensity))
	fs.IntVar(&dilate, "dilate", media.DefaultTexFoliageCardDilate, fmt.Sprintf("RGB edge dilation `pixels` into transparent areas for mipmap fringe prevention (%d..%d)", media.MinTexFoliageCardDilate, media.MaxTexFoliageCardDilate))
	fs.StringVar(&color1, "color1", media.DefaultTexFoliageCardColor1, "base leaf hex RGB `color` (e.g. #2d5a27)")
	fs.StringVar(&color2, "color2", media.DefaultTexFoliageCardColor2, "tip leaf hex RGB `color` (e.g. #72a83c)")
	fs.StringVar(&stemColor, "stem-color", media.DefaultTexFoliageCardStemColor, "woody stem hex RGB `color` (e.g. #5a4228)")
	fs.Int64Var(&seed, "seed", media.DefaultTexFoliageCardSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "primary output foliage card PNG `file` (required)")
	fs.StringVar(&outMask, "out-mask", "", "optional companion opacity mask PNG `file`")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outTranslucency, "out-translucency", "", "optional companion translucency mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texfoliagecard takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texfoliagecard requires -o <output.png>")
		}

		if err := tfgcCheckIntRange("width", width, media.MinTexFoliageCardDim, media.MaxTexFoliageCardDim); err != nil {
			return err
		}
		if err := tfgcCheckIntRange("height", height, media.MinTexFoliageCardDim, media.MaxTexFoliageCardDim); err != nil {
			return err
		}
		kind, err := media.ParseTexFoliageCardKind(kindStr)
		if err != nil {
			return clikit.Usagef("-kind: %v", err)
		}
		mode, err := media.ParseTexFoliageCardMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tfgcCheckFloatRange("density", density, media.MinTexFoliageCardDensity, media.MaxTexFoliageCardDensity); err != nil {
			return err
		}
		if err := tfgcCheckIntRange("dilate", dilate, media.MinTexFoliageCardDilate, media.MaxTexFoliageCardDilate); err != nil {
			return err
		}

		opts := media.TexFoliageCardOptions{
			Width:           width,
			Height:          height,
			Kind:            kind,
			Mode:            mode,
			Density:         density,
			Dilate:          dilate,
			Color1:          color1,
			Color2:          color2,
			StemColor:       stemColor,
			Seed:            seed,
			OutMask:         outMask,
			OutNormal:       outNormal,
			OutTranslucency: outTranslucency,
		}

		report, err := media.GenerateTexFoliageCardFile(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "invalid hex color") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := tfgcResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "texfoliagecard"},
			TexFoliageCardReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, kind=%s, mode=%s, elements=%d, coverage=%.4f, dilate=%d)\n",
				report.Output, report.Width, report.Height, report.Kind, report.Mode,
				report.ElementsDrawn, report.AlphaCoverage, report.Dilate)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tfgcCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be in [%d..%d], got %d", name, lo, hi, v)
	}
	return nil
}

func tfgcCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be in [%g..%g], got %g", name, lo, hi, v)
	}
	return nil
}
