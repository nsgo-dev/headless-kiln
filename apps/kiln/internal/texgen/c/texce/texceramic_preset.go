package texce

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

// tcrmPresetOnly are the flags that only the -preset generator reads.
var tcrmPresetOnly = []string{"pattern", "bevel", "variation", "heightmap"}

// tcrmPresetIgnored are the ceramic flags the -preset generator has no use for.
var tcrmPresetIgnored = []string{"style", "mode", "wear", "color2", "out-height", "out-roughness", "out-mask"}

// tcrmPresetFlags are the flags of the tile layout generator, the one kiln gen tex tile ran before it was merged into ceramic.
type tcrmPresetFlags struct {
	preset    string
	pattern   string
	bevel     float64
	variation float64
	heightMap bool
}

func (p *tcrmPresetFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&p.preset, "preset", "", "tile colour `preset` of the tile layout generator ("+strings.Join(mediatexwear.ListTexTilePresets(), ", ")+"); it takes -pattern and its own defaults for -rows, -cols and -grout, and -color1 and -grout-color override the preset's colours")
	fs.StringVar(&p.pattern, "pattern", string(mediatexwear.DefaultTexTilePattern), "with -preset, tile layout `pattern` ("+strings.Join(mediatexwear.ListTexTilePatterns(), ", ")+")")
	fs.Float64Var(&p.bevel, "bevel", mediatexwear.DefaultTexTileBevel, fmt.Sprintf("with -preset, beveled tile edge profile `width` (%g..%g)", mediatexwear.MinTexTileBevel, mediatexwear.MaxTexTileBevel))
	fs.Float64Var(&p.variation, "variation", mediatexwear.DefaultTexTileVariation, fmt.Sprintf("with -preset, per-tile glaze shade jitter and surface micro-glaze `amount` (%g..%g)", mediatexwear.MinTexTileVariation, mediatexwear.MaxTexTileVariation))
	fs.BoolVar(&p.heightMap, "heightmap", false, "with -preset, write a grayscale height map instead of the albedo")
}

// tcrmPresetArgs are the ceramic flags the -preset generator reads besides its own.
type tcrmPresetArgs struct {
	width, height, rows, cols int
	grout                     float64
	color1, groutColor        string
	seed                      int64
	out                       string
	asJSON                    bool
	p                         tcrmPresetFlags
}

type tcrmPresetResult struct {
	clikit.Result
	mediatexwear.TexTileReport
}

// tcrmRunPreset draws the tile layout generator with its own defaults for every flag left unset.
func tcrmRunPreset(a *clikit.IO, set map[string]bool, v tcrmPresetArgs) error {
	for _, name := range tcrmPresetIgnored {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -preset", name)
		}
	}
	pattern, err := mediatexwear.ParseTexTilePattern(v.p.pattern)
	if err != nil {
		return clikit.Usagef("-pattern: %v", err)
	}
	preset, err := mediatexwear.ParseTexTilePreset(v.p.preset)
	if err != nil {
		return clikit.Usagef("-preset: %v", err)
	}
	opts := mediatexwear.TexTileOptions{
		Width:     v.width,
		Height:    v.height,
		Pattern:   pattern,
		Preset:    preset,
		Cols:      mediatexwear.DefaultTexTileCols,
		Rows:      mediatexwear.DefaultTexTileRows,
		Grout:     mediatexwear.DefaultTexTileGrout,
		Bevel:     v.p.bevel,
		Variation: v.p.variation,
		HeightMap: v.p.heightMap,
		Seed:      v.seed,
	}
	if set["cols"] {
		opts.Cols = v.cols
	}
	if set["rows"] {
		opts.Rows = v.rows
	}
	if set["grout"] {
		opts.Grout = v.grout
	}
	if set["color1"] {
		opts.TileColor = v.color1
	}
	if set["grout-color"] {
		opts.GroutColor = v.groutColor
	}
	ints := []struct {
		name      string
		v, lo, hi int
	}{
		{"width", opts.Width, mediatexwear.MinTexTileDim, mediatexwear.MaxTexTileDim},
		{"height", opts.Height, mediatexwear.MinTexTileDim, mediatexwear.MaxTexTileDim},
		{"cols", opts.Cols, mediatexwear.MinTexTileGrid, mediatexwear.MaxTexTileGrid},
		{"rows", opts.Rows, mediatexwear.MinTexTileGrid, mediatexwear.MaxTexTileGrid},
	}
	for _, c := range ints {
		if err := tcrmCheckIntRange(c.name, c.v, c.lo, c.hi); err != nil {
			return err
		}
	}
	floats := []struct {
		name      string
		v, lo, hi float64
	}{
		{"grout", opts.Grout, mediatexwear.MinTexTileGrout, mediatexwear.MaxTexTileGrout},
		{"bevel", opts.Bevel, mediatexwear.MinTexTileBevel, mediatexwear.MaxTexTileBevel},
		{"variation", opts.Variation, mediatexwear.MinTexTileVariation, mediatexwear.MaxTexTileVariation},
	}
	for _, c := range floats {
		if err := tcrmCheckFloatRange(c.name, c.v, c.lo, c.hi); err != nil {
			return err
		}
	}

	report, err := mediatexwear.GenerateTexTileFile(v.out, opts)
	if err != nil {
		return err
	}
	doc := tcrmPresetResult{
		Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texceramic"},
		TexTileReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, grid=%dx%d, grout=%.4f, heightmap=%v, luma=%.4f, seam=%.4f)\n",
			report.Output, report.Width, report.Height, report.Pattern, report.Preset,
			report.Cols, report.Rows, report.GroutFraction, report.HeightMap,
			report.MeanLuminance, report.SeamlessEdgeDiff)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
