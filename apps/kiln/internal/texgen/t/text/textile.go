package text

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TextileCommand = &clikit.Command{
	Name:    "textile",
	Summary: "Synthesize seamless procedural architectural ceramic subway, square, hex, checkerboard, and Moroccan zellige tile PBR textures",
	Define:  ttilDefine,
}

type ttilResult struct {
	clikit.Result
	mediatexwear.TexTileReport
}

func ttilDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		cols       int
		rows       int
		grout      float64
		bevel      float64
		variation  float64
		tileColor  string
		groutColor string
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", mediatexwear.DefaultTexTileWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexwear.MinTexTileDim, mediatexwear.MaxTexTileDim))
	fs.IntVar(&height, "height", mediatexwear.DefaultTexTileHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexwear.MinTexTileDim, mediatexwear.MaxTexTileDim))
	fs.StringVar(&patternStr, "pattern", string(mediatexwear.DefaultTexTilePattern), "tile layout `pattern` ("+strings.Join(mediatexwear.ListTexTilePatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(mediatexwear.DefaultTexTilePreset), "ceramic tile color `preset` ("+strings.Join(mediatexwear.ListTexTilePresets(), ", ")+")")
	fs.IntVar(&cols, "cols", mediatexwear.DefaultTexTileCols, fmt.Sprintf("tile `columns` across X (%d..%d)", mediatexwear.MinTexTileGrid, mediatexwear.MaxTexTileGrid))
	fs.IntVar(&rows, "rows", mediatexwear.DefaultTexTileRows, fmt.Sprintf("tile `rows` across Y (%d..%d)", mediatexwear.MinTexTileGrid, mediatexwear.MaxTexTileGrid))
	fs.Float64Var(&grout, "grout", mediatexwear.DefaultTexTileGrout, fmt.Sprintf("grout line width `fraction` (%g..%g)", mediatexwear.MinTexTileGrout, mediatexwear.MaxTexTileGrout))
	fs.Float64Var(&bevel, "bevel", mediatexwear.DefaultTexTileBevel, fmt.Sprintf("beveled tile edge profile `width` (%g..%g)", mediatexwear.MinTexTileBevel, mediatexwear.MaxTexTileBevel))
	fs.Float64Var(&variation, "variation", mediatexwear.DefaultTexTileVariation, fmt.Sprintf("per-tile glaze shade jitter and surface micro-glaze `amount` (%g..%g)", mediatexwear.MinTexTileVariation, mediatexwear.MaxTexTileVariation))
	fs.StringVar(&tileColor, "tile-color", "", "optional primary tile `#RRGGBB` hex color override")
	fs.StringVar(&groutColor, "grout-color", "", "optional grout `#RRGGBB` hex color override")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediatexwear.DefaultTexTileSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output ceramic tile texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex tile takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex tile requires -o <output.png>")
		}

		pattern, err := mediatexwear.ParseTexTilePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := mediatexwear.ParseTexTilePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := ttilCheckIntRange("width", width, mediatexwear.MinTexTileDim, mediatexwear.MaxTexTileDim); err != nil {
			return err
		}
		if err := ttilCheckIntRange("height", height, mediatexwear.MinTexTileDim, mediatexwear.MaxTexTileDim); err != nil {
			return err
		}
		if err := ttilCheckIntRange("cols", cols, mediatexwear.MinTexTileGrid, mediatexwear.MaxTexTileGrid); err != nil {
			return err
		}
		if err := ttilCheckIntRange("rows", rows, mediatexwear.MinTexTileGrid, mediatexwear.MaxTexTileGrid); err != nil {
			return err
		}
		if err := ttilCheckFloatRange("grout", grout, mediatexwear.MinTexTileGrout, mediatexwear.MaxTexTileGrout); err != nil {
			return err
		}
		if err := ttilCheckFloatRange("bevel", bevel, mediatexwear.MinTexTileBevel, mediatexwear.MaxTexTileBevel); err != nil {
			return err
		}
		if err := ttilCheckFloatRange("variation", variation, mediatexwear.MinTexTileVariation, mediatexwear.MaxTexTileVariation); err != nil {
			return err
		}

		opts := mediatexwear.TexTileOptions{
			Width:      width,
			Height:     height,
			Pattern:    pattern,
			Preset:     preset,
			Cols:       cols,
			Rows:       rows,
			Grout:      grout,
			Bevel:      bevel,
			Variation:  variation,
			TileColor:  tileColor,
			GroutColor: groutColor,
			HeightMap:  heightMap,
			Seed:       seed,
		}

		report, err := mediatexwear.GenerateTexTileFile(out, opts)
		if err != nil {
			return err
		}

		doc := ttilResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "textile"},
			TexTileReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, grid=%dx%d, grout=%.4f, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset,
				report.Cols, report.Rows, report.GroutFraction, report.HeightMap,
				report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ttilCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ttilCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
