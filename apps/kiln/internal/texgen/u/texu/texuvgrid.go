package texu

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexuvgridCommand = &clikit.Command{
	Name:    "texuvgrid",
	Summary: "Generate UV calibration grids: color-coded, monochrome or texel-density tiles, Blender's color and UV test grids, a radial grid or a UV gradient",
	Define:  tuvgDefine,
}

type tuvgResult struct {
	clikit.Result
	mediatexwear.TexUVGridReport
}

func tuvgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		tiles    int
		subDiv   int
		styleStr string
		labels   bool
		circles  bool
		arrows   bool
		asJSON   bool
	)

	fs.StringVar(&out, "o", "", "output UV calibration grid PNG `file` (required)")
	size := clikit.SquareSizeVar(fs, mediatexwear.DefaultTexUVGridSize, mediatexwear.MinTexUVGridSize, mediatexwear.MaxTexUVGridSize)
	fs.IntVar(&tiles, "tiles", mediatexwear.DefaultTexUVGridTiles, fmt.Sprintf("major grid `divisions` per axis (%d..%d, or up to %d for color-grid, uv-grid, radial and gradient; e.g. 8 gives A1..H8)", mediatexwear.MinTexUVGridTiles, mediatexwear.MaxTexUVGridTiles, mediacore.MaxUVCheckerTiles))
	fs.IntVar(&subDiv, "subdiv", mediatexwear.DefaultTexUVGridSubDiv, fmt.Sprintf("sub-checker `divisions` per major tile (%d..%d)", mediatexwear.MinTexUVGridSubDiv, mediatexwear.MaxTexUVGridSubDiv))
	fs.StringVar(&styleStr, "style", mediatexwear.DefaultTexUVGridStyle, "grid visual `style` ("+strings.Join(mediatexwear.ListTexUVGridStyles(), ", ")+"); color-grid and uv-grid are Blender's test grids, and gradient is U in red and V in green")
	fs.BoolVar(&labels, "labels", true, "draw 5x7 bitmap coordinate labels (A1..H8) in each tile (not radial or gradient)")
	fs.BoolVar(&circles, "circles", true, "draw anti-aliased stretch-detection circles inside each tile (color, mono and texel)")
	fs.BoolVar(&arrows, "arrows", true, "draw upward +V orientation chevrons inside each tile (color, mono and texel)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex uvgrid takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex uvgrid requires -o <output.png>")
		}
		if err := size.Check(); err != nil {
			return err
		}
		if subDiv < mediatexwear.MinTexUVGridSubDiv || subDiv > mediatexwear.MaxTexUVGridSubDiv {
			return clikit.Usagef("-subdiv must be between %d and %d, got %d", mediatexwear.MinTexUVGridSubDiv, mediatexwear.MaxTexUVGridSubDiv, subDiv)
		}
		style, err := mediatexwear.ParseTexUVGridStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if most := mediatexwear.MaxTexUVGridStyleTiles(style); tiles < mediatexwear.MinTexUVGridTiles || tiles > most {
			return clikit.Usagef("-tiles must be between %d and %d for -style %s, got %d", mediatexwear.MinTexUVGridTiles, most, style, tiles)
		}
		if mediatexwear.TexUVGridIsChecker(style) {
			var err error
			fs.Visit(func(f *flag.Flag) {
				if (f.Name == "circles" || f.Name == "arrows") && f.Value.String() == "true" {
					err = clikit.Usagef("-%s applies to -style color, mono and texel, not %s", f.Name, style)
				}
			})
			if err != nil {
				return err
			}
		}

		opts := mediatexwear.TexUVGridOptions{
			Size:    size.W,
			Tiles:   tiles,
			SubDiv:  subDiv,
			Style:   style,
			Labels:  labels,
			Circles: circles,
			Arrows:  arrows,
		}

		report, err := mediatexwear.TexUVGridFile(out, opts)
		if err != nil {
			return err
		}

		doc := tuvgResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texuvgrid"},
			TexUVGridReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, tiles=%dx%d, subdiv=%d, tilePx=%.1f, colors=%d)\n",
				report.Output, report.Size, report.Size, report.Style,
				report.Tiles, report.Tiles, report.SubDiv, report.TilePixels, report.UniqueColors)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
