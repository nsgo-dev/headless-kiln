package texsa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexsandstoneCommand = &clikit.Command{
	Name:    "texsandstone",
	Summary: "Synthesize procedural seamless stratified desert sandstone, red canyon cliff, Egyptian masonry, badlands, and columnar cliff PBR textures",
	Define:  tsndsDefine,
}

type tsndsResult struct {
	clikit.Result
	media.TexSandstoneReport
}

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

	fs.IntVar(&width, "width", media.DefaultTexSandstoneWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexSandstoneDim, media.MaxTexSandstoneDim))
	fs.IntVar(&height, "height", media.DefaultTexSandstoneHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexSandstoneDim, media.MaxTexSandstoneDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexSandstoneStyle), "sandstone geological `style` ("+strings.Join(media.ListTexSandstoneStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexSandstoneMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexSandstoneModes(), ", ")+")")
	fs.IntVar(&strata, "strata", media.DefaultTexSandstoneStrata, fmt.Sprintf("horizontal sedimentary layer frequency `count` (%d..%d)", media.MinTexSandstoneStrata, media.MaxTexSandstoneStrata))
	fs.Float64Var(&erosion, "erosion", media.DefaultTexSandstoneErosion, fmt.Sprintf("wind-warp and vertical fracture `intensity` (%g..%g)", media.MinTexSandstoneErosion, media.MaxTexSandstoneErosion))
	fs.StringVar(&color1, "color1", media.DefaultTexSandstoneColor1, "primary hex RGB mineral `color` (e.g. #c86d3b)")
	fs.StringVar(&color2, "color2", media.DefaultTexSandstoneColor2, "secondary hex RGB mineral `color` (e.g. #e2b07a)")
	fs.Int64Var(&seed, "seed", media.DefaultTexSandstoneSeed, "deterministic integer `seed` for geological strata and crack variation")
	fs.StringVar(&out, "o", "", "output sandstone PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion hard-strata vs crevice mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texsandstone takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texsandstone requires -o <output.png>")
		}

		style, err := media.ParseTexSandstoneStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := media.ParseTexSandstoneMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tsndsCheckIntRange("width", width, media.MinTexSandstoneDim, media.MaxTexSandstoneDim); err != nil {
			return err
		}
		if err := tsndsCheckIntRange("height", height, media.MinTexSandstoneDim, media.MaxTexSandstoneDim); err != nil {
			return err
		}
		if err := tsndsCheckIntRange("strata", strata, media.MinTexSandstoneStrata, media.MaxTexSandstoneStrata); err != nil {
			return err
		}
		if err := tsndsCheckFloatRange("erosion", erosion, media.MinTexSandstoneErosion, media.MaxTexSandstoneErosion); err != nil {
			return err
		}
		if strings.TrimSpace(color1) == "" {
			return clikit.Usagef("-color1 must be a hex RGB color like #c86d3b")
		}
		if strings.TrimSpace(color2) == "" {
			return clikit.Usagef("-color2 must be a hex RGB color like #e2b07a")
		}

		opts := media.TexSandstoneOptions{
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

		report, err := media.GenerateTexSandstoneFile(out, opts)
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
