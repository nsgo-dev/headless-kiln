package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexroofingCommand = &clikit.Command{
	Name:    "texroofing",
	Summary: "Synthesize seamless procedural terracotta, slate, scallop, wood shake, and thatch roofing PBR texture sets",
	Define:  trfgDefine,
}

type trfgResult struct {
	clikit.Result
	media.TexRoofingReport
}

func trfgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		styleStr     string
		modeStr      string
		rows         int
		cols         int
		moss         float64
		wear         float64
		color1       string
		color2       string
		mossColor    string
		seed         int64
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexRoofingWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexRoofingDim, media.MaxTexRoofingDim))
	fs.IntVar(&height, "height", media.DefaultTexRoofingHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexRoofingDim, media.MaxTexRoofingDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexRoofingStyle), "roofing tile `style` ("+strings.Join(media.ListTexRoofingStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexRoofingMode), "primary output `mode` ("+strings.Join(media.ListTexRoofingModes(), ", ")+")")
	fs.IntVar(&rows, "rows", media.DefaultTexRoofingRows, fmt.Sprintf("tile or shingle `rows` across Y (%d..%d)", media.MinTexRoofingRows, media.MaxTexRoofingRows))
	fs.IntVar(&cols, "cols", media.DefaultTexRoofingCols, fmt.Sprintf("tile or shingle `columns` across X (%d..%d)", media.MinTexRoofingCols, media.MaxTexRoofingCols))
	fs.Float64Var(&moss, "moss", media.DefaultTexRoofingMoss, fmt.Sprintf("moss and lichen overlap weathering `amount` (%g..%g)", media.MinTexRoofingMoss, media.MaxTexRoofingMoss))
	fs.Float64Var(&wear, "wear", media.DefaultTexRoofingWear, fmt.Sprintf("surface chipping and weathering `variation` (%g..%g)", media.MinTexRoofingWear, media.MaxTexRoofingWear))
	fs.StringVar(&color1, "color1", "", "primary tile `#RRGGBB` hex color (defaults to style palette)")
	fs.StringVar(&color2, "color2", "", "secondary tile `#RRGGBB` hex color (defaults to style palette)")
	fs.StringVar(&mossColor, "moss-color", media.DefaultTexRoofingMossColor, "moss and lichen `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexRoofingSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output primary roofing texture PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional tile-vs-seam mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texroofing takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texroofing requires -o <output.png>")
		}

		style, err := media.ParseTexRoofingStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := media.ParseTexRoofingMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := trfgCheckIntRange("width", width, media.MinTexRoofingDim, media.MaxTexRoofingDim); err != nil {
			return err
		}
		if err := trfgCheckIntRange("height", height, media.MinTexRoofingDim, media.MaxTexRoofingDim); err != nil {
			return err
		}
		if err := trfgCheckIntRange("rows", rows, media.MinTexRoofingRows, media.MaxTexRoofingRows); err != nil {
			return err
		}
		if err := trfgCheckIntRange("cols", cols, media.MinTexRoofingCols, media.MaxTexRoofingCols); err != nil {
			return err
		}
		if err := trfgCheckFloatRange("moss", moss, media.MinTexRoofingMoss, media.MaxTexRoofingMoss); err != nil {
			return err
		}
		if err := trfgCheckFloatRange("wear", wear, media.MinTexRoofingWear, media.MaxTexRoofingWear); err != nil {
			return err
		}

		opts := media.TexRoofingOptions{
			Width:     width,
			Height:    height,
			Style:     style,
			Mode:      mode,
			Rows:      rows,
			Cols:      cols,
			Moss:      moss,
			Wear:      wear,
			Color1:    color1,
			Color2:    color2,
			MossColor: mossColor,
			Seed:      seed,
		}
		outputs := media.TexRoofingOutputs{
			Primary:   out,
			Height:    outHeight,
			Roughness: outRoughness,
			Mask:      outMask,
		}

		report, err := media.GenerateTexRoofingFiles(outputs, opts)
		if err != nil {
			if strings.Contains(err.Error(), "invalid hex color") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := trfgResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texroofing"},
			TexRoofingReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, grid=%dx%d, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Cols, report.Rows, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trfgCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func trfgCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
