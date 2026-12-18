package texce

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexceramicCommand = &clikit.Command{
	Name:    "texceramic",
	Summary: "Synthesize seamless procedural glazed ceramic tile PBR albedo, height, roughness, and mask textures",
	Define:  tcrmDefine,
}

type tcrmResult struct {
	clikit.Result
	media.TexCeramicReport
}

func tcrmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		styleStr     string
		modeStr      string
		rows         int
		cols         int
		grout        float64
		wear         float64
		color1       string
		color2       string
		groutColor   string
		seed         int64
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexCeramicWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexCeramicDim, media.MaxTexCeramicDim))
	fs.IntVar(&height, "height", media.DefaultTexCeramicHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexCeramicDim, media.MaxTexCeramicDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexCeramicStyle), "ceramic tile `style` ("+strings.Join(media.ListTexCeramicStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexCeramicMode), "primary PBR output `mode` ("+strings.Join(media.ListTexCeramicModes(), ", ")+")")
	fs.IntVar(&rows, "rows", media.DefaultTexCeramicRows, fmt.Sprintf("tile grid `rows` across Y (%d..%d)", media.MinTexCeramicRows, media.MaxTexCeramicRows))
	fs.IntVar(&cols, "cols", media.DefaultTexCeramicCols, fmt.Sprintf("tile grid `cols` across X (%d..%d)", media.MinTexCeramicCols, media.MaxTexCeramicCols))
	fs.Float64Var(&grout, "grout", media.DefaultTexCeramicGrout, fmt.Sprintf("grout seam `width` (%g..%g)", media.MinTexCeramicGrout, media.MaxTexCeramicGrout))
	fs.Float64Var(&wear, "wear", media.DefaultTexCeramicWear, fmt.Sprintf("grout grime and glaze crazing `wear` (%g..%g)", media.MinTexCeramicWear, media.MaxTexCeramicWear))
	fs.StringVar(&color1, "color1", media.DefaultTexCeramicColor1, "primary glazed ceramic `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", media.DefaultTexCeramicColor2, "secondary ceramic glaze or motif `#RRGGBB` hex color")
	fs.StringVar(&groutColor, "grout-color", media.DefaultTexCeramicGroutColor, "recessed grout `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexCeramicSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional companion heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion tile-vs-grout mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texceramic takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texceramic requires -o <output.png>")
		}

		style, err := media.ParseTexCeramicStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := media.ParseTexCeramicMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcrmCheckIntRange("width", width, media.MinTexCeramicDim, media.MaxTexCeramicDim); err != nil {
			return err
		}
		if err := tcrmCheckIntRange("height", height, media.MinTexCeramicDim, media.MaxTexCeramicDim); err != nil {
			return err
		}
		if err := tcrmCheckIntRange("rows", rows, media.MinTexCeramicRows, media.MaxTexCeramicRows); err != nil {
			return err
		}
		if err := tcrmCheckIntRange("cols", cols, media.MinTexCeramicCols, media.MaxTexCeramicCols); err != nil {
			return err
		}
		if err := tcrmCheckFloatRange("grout", grout, media.MinTexCeramicGrout, media.MaxTexCeramicGrout); err != nil {
			return err
		}
		if err := tcrmCheckFloatRange("wear", wear, media.MinTexCeramicWear, media.MaxTexCeramicWear); err != nil {
			return err
		}

		opts := media.TexCeramicOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Rows:         rows,
			Cols:         cols,
			Grout:        grout,
			Wear:         wear,
			Color1:       color1,
			Color2:       color2,
			GroutColor:   groutColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := media.GenerateTexCeramicFiles(out, opts)
		if err != nil {
			return err
		}

		doc := tcrmResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texceramic"},
			TexCeramicReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, rows=%d, cols=%d, grout=%.3f, luma=%.4f, seamMAE=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Rows, report.Cols, report.Grout, report.MeanLuma, report.SeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrmCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrmCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
