package texce

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexceramicCommand = &clikit.Command{
	Name:    "texceramic",
	Summary: "Synthesize seamless procedural glazed ceramic tile and subway, square, hex, checkerboard and Moroccan tile layouts from colour presets, or five PBR maps of crazed subway brick, swimming-pool mosaic and grimy clinical tile; kiln gen tex azulejo and ceramicmosaic have controls of their own",
	Define:  tcrmDefine,
	Out:     clikit.OutByStyle,
}

type tcrmResult struct {
	clikit.Result
	mediaexr.TexCeramicReport
}

// tcrmVariants are the generators merged into gen tex ceramic.
var tcrmVariants = []clikit.Variant{tcrmgxVariant}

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
		preset       tcrmPresetFlags
	)

	fs.IntVar(&width, "width", mediaexr.DefaultTexCeramicWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexCeramicDim, mediaexr.MaxTexCeramicDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexCeramicHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexCeramicDim, mediaexr.MaxTexCeramicDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexCeramicDim, mediaexr.MaxTexCeramicDim)
	fs.StringVar(&styleStr, "style", string(mediaexr.DefaultTexCeramicStyle), "ceramic tile `style` ("+strings.Join(mediaexr.ListTexCeramicStyles(), ", ")+"), or a tile colour style of the tile layout generator ("+strings.Join(mediatexwear.ListTexTilePresets(), ", ")+"), which takes -pattern and its own defaults for -rows, -cols and -grout, and whose colours -color1 and -grout-color override")
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexCeramicMode), "primary PBR output `mode` ("+strings.Join(mediaexr.ListTexCeramicModes(), ", ")+")")
	fs.IntVar(&rows, "rows", mediaexr.DefaultTexCeramicRows, fmt.Sprintf("tile grid `rows` across Y (%d..%d)", mediaexr.MinTexCeramicRows, mediaexr.MaxTexCeramicRows))
	fs.IntVar(&cols, "cols", mediaexr.DefaultTexCeramicCols, fmt.Sprintf("tile grid `cols` across X (%d..%d)", mediaexr.MinTexCeramicCols, mediaexr.MaxTexCeramicCols))
	fs.Float64Var(&grout, "grout", mediaexr.DefaultTexCeramicGrout, fmt.Sprintf("grout seam `width` (%g..%g)", mediaexr.MinTexCeramicGrout, mediaexr.MaxTexCeramicGrout))
	fs.Float64Var(&wear, "wear", mediaexr.DefaultTexCeramicWear, fmt.Sprintf("grout grime and glaze crazing `wear` (%g..%g)", mediaexr.MinTexCeramicWear, mediaexr.MaxTexCeramicWear))
	fs.StringVar(&color1, "color1", mediaexr.DefaultTexCeramicColor1, "primary glazed ceramic `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", mediaexr.DefaultTexCeramicColor2, "secondary ceramic glaze or motif `#RRGGBB` hex color")
	fs.StringVar(&groutColor, "grout-color", mediaexr.DefaultTexCeramicGroutColor, "recessed grout `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCeramicSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output PNG `file`; with "+strings.Join(tcrmgxStyles, ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional companion heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion tile-vs-grout mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	preset.define(fs)
	runVariant := clikit.TakeVariants(a, fs, "style", tcrmVariants...)
	fs.Lookup("style").Usage += "; kiln gen tex ceramicglaze makes raku and speckled stoneware, and kiln gen tex ceramicmosaic star-and-cross zellige and Roman mosaics"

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
			return clikit.Usagef("gen tex ceramic takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex ceramic requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, err := mediatexwear.ParseTexTilePreset(styleStr); err == nil {
			preset.preset = styleStr
			return tcrmRunPreset(a, set, tcrmPresetArgs{
				width: width, height: height, rows: rows, cols: cols, grout: grout,
				color1: color1, groutColor: groutColor, seed: seed, out: out, asJSON: asJSON, p: preset,
			})
		}
		for _, name := range tcrmPresetOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to the tile layout styles %s only", name, strings.Join(mediatexwear.ListTexTilePresets(), ", "))
			}
		}

		style, err := mediaexr.ParseTexCeramicStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(slices.Concat(mediaexr.ListTexCeramicStyles(), mediatexwear.ListTexTilePresets()), tcrmVariants...), ", "), styleStr)
		}
		mode, err := mediaexr.ParseTexCeramicMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcrmCheckIntRange("width", width, mediaexr.MinTexCeramicDim, mediaexr.MaxTexCeramicDim); err != nil {
			return err
		}
		if err := tcrmCheckIntRange("height", height, mediaexr.MinTexCeramicDim, mediaexr.MaxTexCeramicDim); err != nil {
			return err
		}
		if err := tcrmCheckIntRange("rows", rows, mediaexr.MinTexCeramicRows, mediaexr.MaxTexCeramicRows); err != nil {
			return err
		}
		if err := tcrmCheckIntRange("cols", cols, mediaexr.MinTexCeramicCols, mediaexr.MaxTexCeramicCols); err != nil {
			return err
		}
		if err := tcrmCheckFloatRange("grout", grout, mediaexr.MinTexCeramicGrout, mediaexr.MaxTexCeramicGrout); err != nil {
			return err
		}
		if err := tcrmCheckFloatRange("wear", wear, mediaexr.MinTexCeramicWear, mediaexr.MaxTexCeramicWear); err != nil {
			return err
		}

		opts := mediaexr.TexCeramicOptions{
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

		report, err := mediaexr.GenerateTexCeramicFiles(out, opts)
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
