package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texsliceCommand = &command{
	name:    "texslice",
	summary: "Slice a sprite sheet or flipbook grid into numbered PNG frames",
	define:  tslcDefine,
}

type tslcResult struct {
	result
	media.TexSliceReport
}

func tslcDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := media.DefaultTexSliceOptions()
	var (
		inPath    string
		outDir    string
		cols      int
		rows      int
		margin    int
		spacing   int
		skipEmpty bool
		trim      bool
		prefix    string
		order     string
		maxFrames int
		asJSON    bool
	)

	fs.StringVar(&inPath, "in", "", "input sprite sheet image `file` (required)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for numbered PNG frames (required)")
	fs.IntVar(&cols, "cols", defaults.Cols, "grid `columns` (>=1)")
	fs.IntVar(&rows, "rows", defaults.Rows, "grid `rows` (>=1)")
	fs.IntVar(&margin, "margin", defaults.Margin, "outer margin in `pixels` on all four sides (>=0)")
	fs.IntVar(&spacing, "spacing", defaults.Spacing, "gap in `pixels` between adjacent cells (>=0)")
	fs.BoolVar(&skipEmpty, "skip-empty", defaults.SkipEmpty, "skip frames where every pixel has alpha == 0")
	fs.BoolVar(&trim, "trim", defaults.Trim, "trim transparent border (alpha == 0) per frame")
	fs.StringVar(&prefix, "prefix", defaults.Prefix, "output filename `prefix` (<prefix>000.png, ...)")
	fs.StringVar(&order, "order", defaults.Order, "grid traversal `order`: row-major or col-major")
	fs.IntVar(&maxFrames, "max-frames", defaults.MaxFrames, "maximum `frames` to write (0 = all cols*rows cells)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texslice takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texslice requires -in <sprite-sheet.png>")
		}
		if strings.TrimSpace(outDir) == "" {
			return usagef("texslice requires -out-dir <directory>")
		}
		if cols < 1 {
			return usagef("-cols must be >= 1, got %d", cols)
		}
		if rows < 1 {
			return usagef("-rows must be >= 1, got %d", rows)
		}
		if margin < 0 {
			return usagef("-margin must be >= 0, got %d", margin)
		}
		if spacing < 0 {
			return usagef("-spacing must be >= 0, got %d", spacing)
		}
		if maxFrames < 0 {
			return usagef("-max-frames must be >= 0, got %d", maxFrames)
		}
		normOrder, err := media.ParseTexSliceOrder(order)
		if err != nil {
			return usagef("-order must be row-major or col-major, got %q", order)
		}
		if strings.ContainsAny(prefix, `/\`) {
			return usagef("-prefix must not contain path separators, got %q", prefix)
		}

		opts := media.TexSliceOptions{
			Cols:      cols,
			Rows:      rows,
			Margin:    margin,
			Spacing:   spacing,
			SkipEmpty: skipEmpty,
			Trim:      trim,
			Prefix:    prefix,
			Order:     normOrder,
			MaxFrames: maxFrames,
		}

		report, err := media.TexSliceFile(inPath, outDir, opts)
		if err != nil {
			return err
		}

		doc := tslcResult{
			result:         result{Version: jsonVersion, Command: "texslice"},
			TexSliceReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d -> %dx%d grid, cell %dx%d, written=%d, skipped=%d, order=%s)\n",
				report.OutDir, report.SrcWidth, report.SrcHeight,
				report.Cols, report.Rows, report.CellWidth, report.CellHeight,
				report.WrittenFrames, report.SkippedEmpty, report.Order)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
