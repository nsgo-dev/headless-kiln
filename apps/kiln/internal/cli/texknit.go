package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texknitCommand = &command{
	name:    "texknit",
	summary: "Synthesize seamless procedural wool sweater knit (stockinette, rib, cable, nordic) and wicker basketweave PBR textures",
	define:  tkntDefine,
}

type tkntResult struct {
	result
	media.TexKnitReport
}

func tkntDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		styleStr     string
		modeStr      string
		rows         int
		cols         int
		fuzz         float64
		color1       string
		color2       string
		seed         int64
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexKnitWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexKnitDim, media.MaxTexKnitDim))
	fs.IntVar(&height, "height", media.DefaultTexKnitHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexKnitDim, media.MaxTexKnitDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexKnitStyle), "knit or weave `style` ("+strings.Join(media.ListTexKnitStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexKnitMode), "primary output channel `mode` ("+strings.Join(media.ListTexKnitModes(), ", ")+")")
	fs.IntVar(&rows, "rows", media.DefaultTexKnitRows, fmt.Sprintf("vertical stitch repeat `rows` across the tile (%d..%d)", media.MinTexKnitGrid, media.MaxTexKnitGrid))
	fs.IntVar(&cols, "cols", media.DefaultTexKnitCols, fmt.Sprintf("horizontal stitch repeat `cols` across the tile (%d..%d)", media.MinTexKnitGrid, media.MaxTexKnitGrid))
	fs.Float64Var(&fuzz, "fuzz", media.DefaultTexKnitFuzz, fmt.Sprintf("yarn micro-fiber fuzz and ply twist `amount` (%g..%g)", media.MinTexKnitFuzz, media.MaxTexKnitFuzz))
	fs.StringVar(&color1, "color1", media.DefaultTexKnitColor1, "primary yarn or reed hex RGB `color` (e.g. #9e382e)")
	fs.StringVar(&color2, "color2", media.DefaultTexKnitColor2, "secondary/accent yarn or weft hex RGB `color` (e.g. #efe6d5)")
	fs.Int64Var(&seed, "seed", media.DefaultTexKnitSeed, "deterministic integer `seed` for yarn fuzz and dye variation")
	fs.StringVar(&out, "o", "", "primary output PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion yarn-loop-vs-gap mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texknit takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texknit requires -o <output.png>")
		}

		if err := tkntCheckIntRange("width", width, media.MinTexKnitDim, media.MaxTexKnitDim); err != nil {
			return err
		}
		if err := tkntCheckIntRange("height", height, media.MinTexKnitDim, media.MaxTexKnitDim); err != nil {
			return err
		}
		style, err := media.ParseTexKnitStyle(styleStr)
		if err != nil {
			return usagef("-style: %v", err)
		}
		mode, err := media.ParseTexKnitMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if err := tkntCheckIntRange("rows", rows, media.MinTexKnitGrid, media.MaxTexKnitGrid); err != nil {
			return err
		}
		if err := tkntCheckIntRange("cols", cols, media.MinTexKnitGrid, media.MaxTexKnitGrid); err != nil {
			return err
		}
		if err := tkntCheckFloatRange("fuzz", fuzz, media.MinTexKnitFuzz, media.MaxTexKnitFuzz); err != nil {
			return err
		}

		opts := media.TexKnitOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Rows:         rows,
			Cols:         cols,
			Fuzz:         fuzz,
			Color1:       color1,
			Color2:       color2,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := media.GenerateTexKnitFile(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "invalid hex color") {
				return usagef("%v", err)
			}
			return err
		}

		doc := tkntResult{
			result:        result{Version: jsonVersion, Command: "texknit"},
			TexKnitReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, style=%s, mode=%s, grid=%dx%d, fuzz=%.2f, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Cols, report.Rows, report.Fuzz, report.MeanLuminance, report.MeanRoughness, report.SeamlessEdgeDiff)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tkntCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tkntCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %g", name, lo, hi, v)
	}
	return nil
}
