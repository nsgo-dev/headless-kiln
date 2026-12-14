package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var textileCommand = &command{
	name:    "textile",
	summary: "Synthesize seamless procedural architectural ceramic subway, square, hex, checkerboard, and Moroccan zellige tile PBR textures",
	define:  ttilDefine,
}

type ttilResult struct {
	result
	media.TexTileReport
}

func ttilDefine(a *app, fs *flag.FlagSet) func(args []string) error {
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

	fs.IntVar(&width, "width", media.DefaultTexTileWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexTileDim, media.MaxTexTileDim))
	fs.IntVar(&height, "height", media.DefaultTexTileHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexTileDim, media.MaxTexTileDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexTilePattern), "tile layout `pattern` ("+strings.Join(media.ListTexTilePatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexTilePreset), "ceramic tile color `preset` ("+strings.Join(media.ListTexTilePresets(), ", ")+")")
	fs.IntVar(&cols, "cols", media.DefaultTexTileCols, fmt.Sprintf("tile `columns` across X (%d..%d)", media.MinTexTileGrid, media.MaxTexTileGrid))
	fs.IntVar(&rows, "rows", media.DefaultTexTileRows, fmt.Sprintf("tile `rows` across Y (%d..%d)", media.MinTexTileGrid, media.MaxTexTileGrid))
	fs.Float64Var(&grout, "grout", media.DefaultTexTileGrout, fmt.Sprintf("grout line width `fraction` (%g..%g)", media.MinTexTileGrout, media.MaxTexTileGrout))
	fs.Float64Var(&bevel, "bevel", media.DefaultTexTileBevel, fmt.Sprintf("beveled tile edge profile `width` (%g..%g)", media.MinTexTileBevel, media.MaxTexTileBevel))
	fs.Float64Var(&variation, "variation", media.DefaultTexTileVariation, fmt.Sprintf("per-tile glaze shade jitter and surface micro-glaze `amount` (%g..%g)", media.MinTexTileVariation, media.MaxTexTileVariation))
	fs.StringVar(&tileColor, "tile-color", "", "optional primary tile `#RRGGBB` hex color override")
	fs.StringVar(&groutColor, "grout-color", "", "optional grout `#RRGGBB` hex color override")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexTileSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output ceramic tile texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("textile takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("textile requires -o <output.png>")
		}

		pattern, err := media.ParseTexTilePattern(patternStr)
		if err != nil {
			return usagef("-pattern: %v", err)
		}
		preset, err := media.ParseTexTilePreset(presetStr)
		if err != nil {
			return usagef("-preset: %v", err)
		}
		if err := ttilCheckIntRange("width", width, media.MinTexTileDim, media.MaxTexTileDim); err != nil {
			return err
		}
		if err := ttilCheckIntRange("height", height, media.MinTexTileDim, media.MaxTexTileDim); err != nil {
			return err
		}
		if err := ttilCheckIntRange("cols", cols, media.MinTexTileGrid, media.MaxTexTileGrid); err != nil {
			return err
		}
		if err := ttilCheckIntRange("rows", rows, media.MinTexTileGrid, media.MaxTexTileGrid); err != nil {
			return err
		}
		if err := ttilCheckFloatRange("grout", grout, media.MinTexTileGrout, media.MaxTexTileGrout); err != nil {
			return err
		}
		if err := ttilCheckFloatRange("bevel", bevel, media.MinTexTileBevel, media.MaxTexTileBevel); err != nil {
			return err
		}
		if err := ttilCheckFloatRange("variation", variation, media.MinTexTileVariation, media.MaxTexTileVariation); err != nil {
			return err
		}

		opts := media.TexTileOptions{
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

		report, err := media.GenerateTexTileFile(out, opts)
		if err != nil {
			return err
		}

		doc := ttilResult{
			result:        result{Version: jsonVersion, Command: "textile"},
			TexTileReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, pattern=%s, preset=%s, grid=%dx%d, grout=%.4f, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset,
				report.Cols, report.Rows, report.GroutFraction, report.HeightMap,
				report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func ttilCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ttilCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
