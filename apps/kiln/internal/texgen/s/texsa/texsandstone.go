package texsa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexsandstoneCommand = &clikit.Command{
	Name:    "texsandstone",
	Summary: "Synthesize procedural seamless stratified desert sandstone, red canyon cliff, Egyptian masonry, badlands and columnar cliff, or five PBR maps of Sahara ashlar masonry, rose-red Petra temple stone and adobe mudbrick",
	Define:  tsndsDefine,
	Out:     clikit.OutByStyle,
}

type tsndsResult struct {
	clikit.Result
	mediatexsandstone.TexSandstoneReport
}

// tsndsVariants are the generators merged into gen tex sandstone.
var tsndsVariants = []clikit.Variant{tsndwVariant}

func tsndsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		styleStr     string
		modeStr      string
		strata       int
		erosion      float64
		color1       string
		color2       string
		seed         int64
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexsandstone.DefaultTexSandstoneWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexsandstone.MinTexSandstoneDim, mediatexsandstone.MaxTexSandstoneDim))
	fs.IntVar(&height, "height", mediatexsandstone.DefaultTexSandstoneHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexsandstone.MinTexSandstoneDim, mediatexsandstone.MaxTexSandstoneDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexsandstone.MinTexSandstoneDim, mediatexsandstone.MaxTexSandstoneDim)
	fs.StringVar(&styleStr, "style", string(mediatexsandstone.DefaultTexSandstoneStyle), "sandstone geological `style` ("+strings.Join(mediatexsandstone.ListTexSandstoneStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexsandstone.DefaultTexSandstoneMode), "primary output PBR channel `mode` ("+strings.Join(mediatexsandstone.ListTexSandstoneModes(), ", ")+")")
	fs.IntVar(&strata, "strata", mediatexsandstone.DefaultTexSandstoneStrata, fmt.Sprintf("horizontal sedimentary layer frequency `count` (%d..%d)", mediatexsandstone.MinTexSandstoneStrata, mediatexsandstone.MaxTexSandstoneStrata))
	fs.Float64Var(&erosion, "erosion", mediatexsandstone.DefaultTexSandstoneErosion, fmt.Sprintf("wind-warp and vertical fracture `intensity` (%g..%g)", mediatexsandstone.MinTexSandstoneErosion, mediatexsandstone.MaxTexSandstoneErosion))
	fs.StringVar(&color1, "color1", mediatexsandstone.DefaultTexSandstoneColor1, "primary hex RGB mineral `color` (e.g. #c86d3b)")
	fs.StringVar(&color2, "color2", mediatexsandstone.DefaultTexSandstoneColor2, "secondary hex RGB mineral `color` (e.g. #e2b07a)")
	fs.Int64Var(&seed, "seed", mediatexsandstone.DefaultTexSandstoneSeed, "deterministic integer `seed` for geological strata and crack variation")
	fs.StringVar(&out, "o", "", "output sandstone PNG `file`; with a style other than "+strings.Join(mediatexsandstone.ListTexSandstoneStyles(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion hard-strata vs crevice mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tsndsVariants...)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := clikit.CheckTextureOut(out, false); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex sandstone takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex sandstone requires -o <output.png>")
		}

		style, err := mediatexsandstone.ParseTexSandstoneStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexsandstone.ListTexSandstoneStyles(), tsndsVariants...), ", "), styleStr)
		}
		mode, err := mediatexsandstone.ParseTexSandstoneMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tsndsCheckIntRange("width", width, mediatexsandstone.MinTexSandstoneDim, mediatexsandstone.MaxTexSandstoneDim); err != nil {
			return err
		}
		if err := tsndsCheckIntRange("height", height, mediatexsandstone.MinTexSandstoneDim, mediatexsandstone.MaxTexSandstoneDim); err != nil {
			return err
		}
		if err := tsndsCheckIntRange("strata", strata, mediatexsandstone.MinTexSandstoneStrata, mediatexsandstone.MaxTexSandstoneStrata); err != nil {
			return err
		}
		if err := tsndsCheckFloatRange("erosion", erosion, mediatexsandstone.MinTexSandstoneErosion, mediatexsandstone.MaxTexSandstoneErosion); err != nil {
			return err
		}
		if strings.TrimSpace(color1) == "" {
			return clikit.Usagef("-color1 must be a hex RGB color like #c86d3b")
		}
		if strings.TrimSpace(color2) == "" {
			return clikit.Usagef("-color2 must be a hex RGB color like #e2b07a")
		}

		opts := mediatexsandstone.TexSandstoneOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Strata:       strata,
			Erosion:      erosion,
			Color1:       color1,
			Color2:       color2,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := mediatexsandstone.GenerateTexSandstoneFile(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "invalid color1") {
				return clikit.Usagef("-color1: %v", err)
			}
			if strings.Contains(err.Error(), "invalid color2") {
				return clikit.Usagef("-color2: %v", err)
			}
			return err
		}

		doc := tsndsResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texsandstone"},
			TexSandstoneReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, strata=%d, erosion=%.2f, rock=%.4f, height=%.4f, rough=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Strata, report.Erosion, report.RockFraction, report.MeanHeight, report.MeanRoughness)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsndsCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsndsCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
