package texma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmarbletileCommand = &clikit.Command{
	Name:    "texmarbletile",
	Summary: "Synthesize seamless procedural palace marble tile, checkerboard ballroom, octagon-dot, hex mosaic, and veined travertine PBR textures; kiln gen tex marble makes marble slabs",
	Define:  tmbtDefine,
}

type tmbtResult struct {
	clikit.Result
	mediatexnormal2height.TexMarbleTileReport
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
	fs.IntVar(&width, "width", mediatexnormal2height.DefaultTexMarbleTileWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexnormal2height.MinTexMarbleTileDim, mediatexnormal2height.MaxTexMarbleTileDim))
	fs.IntVar(&height, "height", mediatexnormal2height.DefaultTexMarbleTileHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexnormal2height.MinTexMarbleTileDim, mediatexnormal2height.MaxTexMarbleTileDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexnormal2height.MinTexMarbleTileDim, mediatexnormal2height.MaxTexMarbleTileDim)
	fs.StringVar(&patternStr, "pattern", string(mediatexnormal2height.DefaultTexMarbleTilePattern), "tile layout `pattern` ("+strings.Join(mediatexnormal2height.ListTexMarbleTilePatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexnormal2height.DefaultTexMarbleTileMode), "primary output channel `mode` ("+strings.Join(mediatexnormal2height.ListTexMarbleTileModes(), ", ")+")")
	fs.IntVar(&cols, "cols", mediatexnormal2height.DefaultTexMarbleTileCols, fmt.Sprintf("tile `columns` across X (%d..%d)", mediatexnormal2height.MinTexMarbleTileGrid, mediatexnormal2height.MaxTexMarbleTileGrid))
	fs.IntVar(&rows, "rows", mediatexnormal2height.DefaultTexMarbleTileRows, fmt.Sprintf("tile `rows` across Y (%d..%d)", mediatexnormal2height.MinTexMarbleTileGrid, mediatexnormal2height.MaxTexMarbleTileGrid))
	fs.Float64Var(&grout, "grout", mediatexnormal2height.DefaultTexMarbleTileGrout, fmt.Sprintf("grout seam width `fraction` (%g..%g)", mediatexnormal2height.MinTexMarbleTileGrout, mediatexnormal2height.MaxTexMarbleTileGrout))
	fs.Float64Var(&veins, "veins", mediatexnormal2height.DefaultTexMarbleTileVeins, fmt.Sprintf("marble veining `intensity` (%g..%g; 0 disables veins)", mediatexnormal2height.MinTexMarbleTileVeins, mediatexnormal2height.MaxTexMarbleTileVeins))
	fs.StringVar(&color1, "color1", mediatexnormal2height.DefaultTexMarbleTileColor1, "primary marble slab `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", mediatexnormal2height.DefaultTexMarbleTileColor2, "secondary/alternating marble slab `#RRGGBB` hex color")
	fs.StringVar(&veinColor, "vein-color", mediatexnormal2height.DefaultTexMarbleTileVeinColor, "mineral vein `#RRGGBB` hex color")
	fs.StringVar(&groutColor, "grout-color", mediatexnormal2height.DefaultTexMarbleTileGroutColor, "grout seam `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediatexnormal2height.DefaultTexMarbleTileSeed, "deterministic integer `seed` for per-tile vein rotation and tonal variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex marbletile takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex marbletile requires -o <output.png>")
		}

		pattern, err := mediatexnormal2height.ParseTexMarbleTilePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := mediatexnormal2height.ParseTexMarbleTileMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tmbtCheckIntRange("width", width, mediatexnormal2height.MinTexMarbleTileDim, mediatexnormal2height.MaxTexMarbleTileDim); err != nil {
			return err
		}
		if err := tmbtCheckIntRange("height", height, mediatexnormal2height.MinTexMarbleTileDim, mediatexnormal2height.MaxTexMarbleTileDim); err != nil {
			return err
		}
		if err := tmbtCheckIntRange("cols", cols, mediatexnormal2height.MinTexMarbleTileGrid, mediatexnormal2height.MaxTexMarbleTileGrid); err != nil {
			return err
		}
		if err := tmbtCheckIntRange("rows", rows, mediatexnormal2height.MinTexMarbleTileGrid, mediatexnormal2height.MaxTexMarbleTileGrid); err != nil {
			return err
		}
		if err := tmbtCheckFloatRange("grout", grout, mediatexnormal2height.MinTexMarbleTileGrout, mediatexnormal2height.MaxTexMarbleTileGrout); err != nil {
			return err
		}
		if err := tmbtCheckFloatRange("veins", veins, mediatexnormal2height.MinTexMarbleTileVeins, mediatexnormal2height.MaxTexMarbleTileVeins); err != nil {
			return err
		}

		opts := mediatexnormal2height.TexMarbleTileOptions{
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

		outputs := mediatexnormal2height.TexMarbleTileOutputs{
			Primary:   out,
			Height:    outHeight,
			Roughness: outRoughness,
			Mask:      outMask,
		}

		report, err := mediatexnormal2height.GenerateTexMarbleTileFiles(outputs, opts)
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
