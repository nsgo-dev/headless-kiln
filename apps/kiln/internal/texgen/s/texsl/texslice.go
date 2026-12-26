package texsl

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexsliceCommand = &clikit.Command{
	Name:    "texslice",
	Summary: "Slice a sprite sheet or flipbook grid into numbered PNG frames",
	Define:  tslcDefine,
}

type tslcResult struct {
	clikit.Result
	mediatexspecaa.TexSliceReport
}

func tslcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexspecaa.DefaultTexSliceOptions()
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
			return clikit.Usagef("texslice takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texslice requires -in <sprite-sheet.png>")
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("texslice requires -out-dir <directory>")
		}
		if cols < 1 {
			return clikit.Usagef("-cols must be >= 1, got %d", cols)
		}
		if rows < 1 {
			return clikit.Usagef("-rows must be >= 1, got %d", rows)
		}
		if margin < 0 {
			return clikit.Usagef("-margin must be >= 0, got %d", margin)
		}
		if spacing < 0 {
			return clikit.Usagef("-spacing must be >= 0, got %d", spacing)
		}
		if maxFrames < 0 {
			return clikit.Usagef("-max-frames must be >= 0, got %d", maxFrames)
		}
		normOrder, err := mediatexspecaa.ParseTexSliceOrder(order)
		if err != nil {
			return clikit.Usagef("-order must be row-major or col-major, got %q", order)
		}
		if strings.ContainsAny(prefix, `/\`) {
			return clikit.Usagef("-prefix must not contain path separators, got %q", prefix)
		}

		opts := mediatexspecaa.TexSliceOptions{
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

		report, err := mediatexspecaa.TexSliceFile(inPath, outDir, opts)
		if err != nil {
			return err
		}

		doc := tslcResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texslice"},
			TexSliceReport: report,
		}
		if !asJSON {
			leftover := ""
			if report.LeftoverWidth > 0 || report.LeftoverHeight > 0 {
				leftover = fmt.Sprintf(", uneven grid leaves %d px right and %d px below", report.LeftoverWidth, report.LeftoverHeight)
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d grid, cell %dx%d, written=%d, skipped=%d, order=%s%s)\n",
				report.OutDir, report.SrcWidth, report.SrcHeight,
				report.Cols, report.Rows, report.CellWidth, report.CellHeight,
				report.WrittenFrames, report.SkippedEmpty, report.Order, leftover)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
