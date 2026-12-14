package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texuvgridCommand = &command{
	name:    "texuvgrid",
	summary: "Generate color-coded, monochrome, or texel-density UV calibration grid textures",
	define:  tuvgDefine,
}

type tuvgResult struct {
	result
	media.TexUVGridReport
}

func tuvgDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		size     int
		tiles    int
		subDiv   int
		styleStr string
		labels   bool
		circles  bool
		arrows   bool
		asJSON   bool
	)

	fs.StringVar(&out, "out", "", "output UV calibration grid PNG `file` (required)")
	fs.IntVar(&size, "size", media.DefaultTexUVGridSize, fmt.Sprintf("square texture `size` in pixels (%d..%d)", media.MinTexUVGridSize, media.MaxTexUVGridSize))
	fs.IntVar(&tiles, "tiles", media.DefaultTexUVGridTiles, fmt.Sprintf("major grid `divisions` per axis (%d..%d; e.g. 8 gives A1..H8)", media.MinTexUVGridTiles, media.MaxTexUVGridTiles))
	fs.IntVar(&subDiv, "subdiv", media.DefaultTexUVGridSubDiv, fmt.Sprintf("sub-checker `divisions` per major tile (%d..%d)", media.MinTexUVGridSubDiv, media.MaxTexUVGridSubDiv))
	fs.StringVar(&styleStr, "style", media.DefaultTexUVGridStyle, "grid visual `style` ("+strings.Join(media.ListTexUVGridStyles(), ", ")+")")
	fs.BoolVar(&labels, "labels", true, "draw 5x7 bitmap coordinate labels (A1..H8) in each tile")
	fs.BoolVar(&circles, "circles", true, "draw anti-aliased stretch-detection circles inside each tile")
	fs.BoolVar(&arrows, "arrows", true, "draw upward +V orientation chevrons inside each tile")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texuvgrid takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texuvgrid requires -out <output.png>")
		}
		if size < media.MinTexUVGridSize || size > media.MaxTexUVGridSize {
			return usagef("-size must be between %d and %d, got %d", media.MinTexUVGridSize, media.MaxTexUVGridSize, size)
		}
		if tiles < media.MinTexUVGridTiles || tiles > media.MaxTexUVGridTiles {
			return usagef("-tiles must be between %d and %d, got %d", media.MinTexUVGridTiles, media.MaxTexUVGridTiles, tiles)
		}
		if subDiv < media.MinTexUVGridSubDiv || subDiv > media.MaxTexUVGridSubDiv {
			return usagef("-subdiv must be between %d and %d, got %d", media.MinTexUVGridSubDiv, media.MaxTexUVGridSubDiv, subDiv)
		}
		style, err := media.ParseTexUVGridStyle(styleStr)
		if err != nil {
			return usagef("-style: %v", err)
		}

		opts := media.TexUVGridOptions{
			Size:    size,
			Tiles:   tiles,
			SubDiv:  subDiv,
			Style:   style,
			Labels:  labels,
			Circles: circles,
			Arrows:  arrows,
		}

		report, err := media.TexUVGridFile(out, opts)
		if err != nil {
			return err
		}

		doc := tuvgResult{
			result:          result{Version: jsonVersion, Command: "texuvgrid"},
			TexUVGridReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, style=%s, tiles=%dx%d, subdiv=%d, tilePx=%.1f, colors=%d)\n",
				report.Output, report.Size, report.Size, report.Style,
				report.Tiles, report.Tiles, report.SubDiv, report.TilePixels, report.UniqueColors)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
