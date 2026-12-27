package texh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexhexgridCommand = &clikit.Command{
	Name:    "texhexgrid",
	Summary: "Synthesize seamless tileable hexagonal energy-shield, beveled armor, honeycomb, heightmap, and grid-mask textures; kiln gen tex honeycomb makes honeycomb cores and hex mesh",
	Define:  thxgDefine,
}

type thxgResult struct {
	clikit.Result
	mediatexmagic.TexHexGridReport
}

func thxgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		width     int
		height    int
		styleStr  string
		cols      int
		rows      int
		lineWidth float64
		bevel     float64
		variation float64
		lineColor string
		cellColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&out, "o", "", "output hex-grid texture PNG `file` (required)")
	fs.IntVar(&width, "width", mediatexmagic.DefaultTexHexGridWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexmagic.MinTexHexGridDim, mediatexmagic.MaxTexHexGridDim))
	fs.IntVar(&height, "height", mediatexmagic.DefaultTexHexGridHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexmagic.MinTexHexGridDim, mediatexmagic.MaxTexHexGridDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexmagic.MinTexHexGridDim, mediatexmagic.MaxTexHexGridDim)
	fs.StringVar(&styleStr, "style", mediatexmagic.DefaultTexHexGridStyle, "hex-grid visual `style` ("+strings.Join(mediatexmagic.ListTexHexGridStyles(), ", ")+"); kiln gen tex hologram -style shield makes a see-through shield")
	fs.IntVar(&cols, "cols", mediatexmagic.DefaultTexHexGridCols, fmt.Sprintf("horizontal hex `columns` (%d..%d; odd values round up to even for seamless tiling)", mediatexmagic.MinTexHexGridCols, mediatexmagic.MaxTexHexGridCols))
	fs.IntVar(&rows, "rows", mediatexmagic.DefaultTexHexGridRows, fmt.Sprintf("vertical hex `rows` (%d..%d)", mediatexmagic.MinTexHexGridRows, mediatexmagic.MaxTexHexGridRows))
	fs.Float64Var(&lineWidth, "line-width", mediatexmagic.DefaultTexHexGridLineWidth, "normalized hex groove or border `width` in (0, 0.5)")
	fs.Float64Var(&bevel, "bevel", mediatexmagic.DefaultTexHexGridBevel, "edge bevel or glow falloff `width` in [0, 0.5]")
	fs.Float64Var(&variation, "variation", mediatexmagic.DefaultTexHexGridVariation, "per-cell deterministic brightness and color `variation` in [0, 1]")
	fs.StringVar(&lineColor, "line-color", "", "optional `#RRGGBB` hex border or groove color override")
	fs.StringVar(&cellColor, "cell-color", "", "optional `#RRGGBB` hex cell interior color override")
	fs.Int64Var(&seed, "seed", mediatexmagic.DefaultTexHexGridSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex hexgrid takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex hexgrid requires -o <output.png>")
		}
		if width < mediatexmagic.MinTexHexGridDim || width > mediatexmagic.MaxTexHexGridDim {
			return clikit.Usagef("-width must be between %d and %d, got %d", mediatexmagic.MinTexHexGridDim, mediatexmagic.MaxTexHexGridDim, width)
		}
		if height < mediatexmagic.MinTexHexGridDim || height > mediatexmagic.MaxTexHexGridDim {
			return clikit.Usagef("-height must be between %d and %d, got %d", mediatexmagic.MinTexHexGridDim, mediatexmagic.MaxTexHexGridDim, height)
		}
		style, err := mediatexmagic.ParseTexHexGridStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if cols < mediatexmagic.MinTexHexGridCols || cols > mediatexmagic.MaxTexHexGridCols {
			return clikit.Usagef("-cols must be between %d and %d, got %d", mediatexmagic.MinTexHexGridCols, mediatexmagic.MaxTexHexGridCols, cols)
		}
		if rows < mediatexmagic.MinTexHexGridRows || rows > mediatexmagic.MaxTexHexGridRows {
			return clikit.Usagef("-rows must be between %d and %d, got %d", mediatexmagic.MinTexHexGridRows, mediatexmagic.MaxTexHexGridRows, rows)
		}
		if math.IsNaN(lineWidth) || math.IsInf(lineWidth, 0) || lineWidth <= 0 || lineWidth >= 0.5 {
			return clikit.Usagef("-line-width must be in (0, 0.5), got %v", lineWidth)
		}
		if math.IsNaN(bevel) || math.IsInf(bevel, 0) || bevel < 0 || bevel > 0.5 {
			return clikit.Usagef("-bevel must be in [0, 0.5], got %v", bevel)
		}
		if math.IsNaN(variation) || math.IsInf(variation, 0) || variation < 0 || variation > 1 {
			return clikit.Usagef("-variation must be in [0, 1], got %v", variation)
		}

		opts := mediatexmagic.TexHexGridOptions{
			Width:     width,
			Height:    height,
			Style:     style,
			Cols:      cols,
			Rows:      rows,
			LineWidth: lineWidth,
			Bevel:     bevel,
			Variation: variation,
			LineColor: strings.TrimSpace(lineColor),
			CellColor: strings.TrimSpace(cellColor),
			Seed:      seed,
		}

		report, err := mediatexmagic.TexHexGridFile(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "line-color:") || strings.Contains(err.Error(), "cell-color:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := thxgResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texhexgrid"},
			TexHexGridReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, cols=%d, rows=%d, seed=%d, meanLuma=%.4f, seamError=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style,
				report.Cols, report.Rows, report.Seed,
				report.MeanLuma, report.SeamError)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
