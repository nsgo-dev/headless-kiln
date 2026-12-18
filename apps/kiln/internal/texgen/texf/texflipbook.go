package texf

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexflipbookCommand = &clikit.Command{
	Name:    "texflipbook",
	Summary: "Synthesize procedural VFX particle flipbook sprite sheets with clean cell-border falloff and grid metadata",
	Define:  tfbkDefine,
}

type tfbkResult struct {
	clikit.Result
	media.TexFlipbookReport
}

func tfbkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		effect   string
		cols     int
		rows     int
		cellSize int
		colorHex string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "out", "", "output flipbook PNG sprite-sheet `file` (required)")
	fs.StringVar(&effect, "effect", media.DefaultTexFlipbookEffect, "VFX particle `preset` (explosion, smoke, spark, shockwave, portal or flame)")
	fs.IntVar(&cols, "cols", media.DefaultTexFlipbookCols, fmt.Sprintf("flipbook grid `columns` (%d..%d)", media.MinTexFlipbookGrid, media.MaxTexFlipbookGrid))
	fs.IntVar(&rows, "rows", media.DefaultTexFlipbookRows, fmt.Sprintf("flipbook grid `rows` (%d..%d)", media.MinTexFlipbookGrid, media.MaxTexFlipbookGrid))
	fs.IntVar(&cellSize, "cell-size", media.DefaultTexFlipbookCellSize, fmt.Sprintf("per-frame square `pixels` (%d..%d)", media.MinTexFlipbookCellSize, media.MaxTexFlipbookCellSize))
	fs.StringVar(&colorHex, "color", "", "optional `#RRGGBB` primary tint override")
	fs.Int64Var(&seed, "seed", media.DefaultTexFlipbookSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texflipbook takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texflipbook requires -out for the output file")
		}

		effNorm := strings.ToLower(strings.TrimSpace(effect))
		switch effNorm {
		case media.TexFlipbookEffectExplosion,
			media.TexFlipbookEffectSmoke,
			media.TexFlipbookEffectSpark,
			media.TexFlipbookEffectShockwave,
			media.TexFlipbookEffectPortal,
			media.TexFlipbookEffectFlame:
		default:
			return clikit.Usagef("-effect must be explosion, smoke, spark, shockwave, portal or flame, got %q", effect)
		}
		if cols < media.MinTexFlipbookGrid || cols > media.MaxTexFlipbookGrid {
			return clikit.Usagef("-cols must be between %d and %d, got %d", media.MinTexFlipbookGrid, media.MaxTexFlipbookGrid, cols)
		}
		if rows < media.MinTexFlipbookGrid || rows > media.MaxTexFlipbookGrid {
			return clikit.Usagef("-rows must be between %d and %d, got %d", media.MinTexFlipbookGrid, media.MaxTexFlipbookGrid, rows)
		}
		if cellSize < media.MinTexFlipbookCellSize || cellSize > media.MaxTexFlipbookCellSize {
			return clikit.Usagef("-cell-size must be between %d and %d, got %d", media.MinTexFlipbookCellSize, media.MaxTexFlipbookCellSize, cellSize)
		}

		opts := media.TexFlipbookOptions{
			Effect:   effNorm,
			Cols:     cols,
			Rows:     rows,
			CellSize: cellSize,
			Color:    colorHex,
			Seed:     seed,
		}

		report, err := media.TexFlipbookFile(outPath, opts)
		if err != nil {
			return err
		}

		doc := tfbkResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texflipbook"},
			TexFlipbookReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, effect=%s, grid=%dx%d, frames=%d, cell=%d, looping=%t, nonEmpty=%d)\n",
				report.Output, report.Width, report.Height, report.Effect,
				report.Cols, report.Rows, report.FrameCount, report.CellSize,
				report.Looping, report.NonEmptyFrames)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
