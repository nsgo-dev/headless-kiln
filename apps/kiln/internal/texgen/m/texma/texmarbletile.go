package texma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexmarbletileCommand = &clikit.Command{
	Name:    "texmarbletile",
	Summary: "Synthesize seamless procedural palace marble tile, checkerboard ballroom, octagon-dot, hex mosaic, and veined travertine PBR textures",
	Define:  tmbtDefine,
}

type tmbtResult struct {
	clikit.Result
	media.TexMarbleTileReport
}

func tmbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		width        int
		height       int
		patternStr   string
		modeStr      string
		cols         int
		rows         int
		grout        float64
		veins        float64
		color1       string
		color2       string
		veinColor    string
		groutColor   string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary marble tile texture PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion tile-vs-grout mask PNG `file`")
	fs.IntVar(&width, "width", media.DefaultTexMarbleTileWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexMarbleTileDim, media.MaxTexMarbleTileDim))
	fs.IntVar(&height, "height", media.DefaultTexMarbleTileHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexMarbleTileDim, media.MaxTexMarbleTileDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexMarbleTilePattern), "tile layout `pattern` ("+strings.Join(media.ListTexMarbleTilePatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexMarbleTileMode), "primary output channel `mode` ("+strings.Join(media.ListTexMarbleTileModes(), ", ")+")")
	fs.IntVar(&cols, "cols", media.DefaultTexMarbleTileCols, fmt.Sprintf("tile `columns` across X (%d..%d)", media.MinTexMarbleTileGrid, media.MaxTexMarbleTileGrid))
	fs.IntVar(&rows, "rows", media.DefaultTexMarbleTileRows, fmt.Sprintf("tile `rows` across Y (%d..%d)", media.MinTexMarbleTileGrid, media.MaxTexMarbleTileGrid))
	fs.Float64Var(&grout, "grout", media.DefaultTexMarbleTileGrout, fmt.Sprintf("grout seam width `fraction` (%g..%g)", media.MinTexMarbleTileGrout, media.MaxTexMarbleTileGrout))
	fs.Float64Var(&veins, "veins", media.DefaultTexMarbleTileVeins, fmt.Sprintf("marble veining `intensity` (%g..%g; 0 disables veins)", media.MinTexMarbleTileVeins, media.MaxTexMarbleTileVeins))
	fs.StringVar(&color1, "color1", media.DefaultTexMarbleTileColor1, "primary marble slab `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", media.DefaultTexMarbleTileColor2, "secondary/alternating marble slab `#RRGGBB` hex color")
	fs.StringVar(&veinColor, "vein-color", media.DefaultTexMarbleTileVeinColor, "mineral vein `#RRGGBB` hex color")
	fs.StringVar(&groutColor, "grout-color", media.DefaultTexMarbleTileGroutColor, "grout seam `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexMarbleTileSeed, "deterministic integer `seed` for per-tile vein rotation and tonal variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texmarbletile takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texmarbletile requires -o <output.png>")
		}

		pattern, err := media.ParseTexMarbleTilePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := media.ParseTexMarbleTileMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tmbtCheckIntRange("width", width, media.MinTexMarbleTileDim, media.MaxTexMarbleTileDim); err != nil {
			return err
		}
		if err := tmbtCheckIntRange("height", height, media.MinTexMarbleTileDim, media.MaxTexMarbleTileDim); err != nil {
			return err
		}
		if err := tmbtCheckIntRange("cols", cols, media.MinTexMarbleTileGrid, media.MaxTexMarbleTileGrid); err != nil {
			return err
		}
		if err := tmbtCheckIntRange("rows", rows, media.MinTexMarbleTileGrid, media.MaxTexMarbleTileGrid); err != nil {
			return err
		}
		if err := tmbtCheckFloatRange("grout", grout, media.MinTexMarbleTileGrout, media.MaxTexMarbleTileGrout); err != nil {
			return err
		}
		if err := tmbtCheckFloatRange("veins", veins, media.MinTexMarbleTileVeins, media.MaxTexMarbleTileVeins); err != nil {
			return err
		}

		opts := media.TexMarbleTileOptions{
			Width:      width,
			Height:     height,
			Pattern:    pattern,
			Mode:       mode,
			Cols:       cols,
			Rows:       rows,
			Grout:      grout,
			Veins:      veins,
			VeinsSet:   true,
			Color1:     color1,
			Color2:     color2,
			VeinColor:  veinColor,
			GroutColor: groutColor,
			Seed:       seed,
		}

		outputs := media.TexMarbleTileOutputs{
			Primary:   out,
			Height:    outHeight,
			Roughness: outRoughness,
			Mask:      outMask,
		}

		report, err := media.GenerateTexMarbleTileFiles(outputs, opts)
		if err != nil {
			return err
		}

		doc := tmbtResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "texmarbletile"},
			TexMarbleTileReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, mode=%s, grid=%dx%d, grout=%.3f, veins=%.2f, seed=%d, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Mode,
				report.Cols, report.Rows, report.Grout, report.Veins, report.Seed,
				report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmbtCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmbtCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
