package texf

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexflipbookCommand = &clikit.Command{
	Name:    "texflipbook",
	Summary: "Synthesize procedural VFX particle flipbook sprite sheets with clean cell-border falloff and grid metadata",
	Define:  tfbkDefine,
}

type tfbkResult struct {
	clikit.Result
	mediatexfoam.TexFlipbookReport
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

	fs.StringVar(&outPath, "o", "", "output flipbook PNG sprite-sheet `file` (required)")
	fs.StringVar(&effect, "effect", mediatexfoam.DefaultTexFlipbookEffect, "VFX particle `preset` (explosion, smoke, spark, shockwave, portal or flame)")
	fs.IntVar(&cols, "cols", mediatexfoam.DefaultTexFlipbookCols, fmt.Sprintf("flipbook grid `columns` (%d..%d)", mediatexfoam.MinTexFlipbookGrid, mediatexfoam.MaxTexFlipbookGrid))
	fs.IntVar(&rows, "rows", mediatexfoam.DefaultTexFlipbookRows, fmt.Sprintf("flipbook grid `rows` (%d..%d)", mediatexfoam.MinTexFlipbookGrid, mediatexfoam.MaxTexFlipbookGrid))
	fs.IntVar(&cellSize, "cell-size", mediatexfoam.DefaultTexFlipbookCellSize, fmt.Sprintf("per-frame square `pixels` (%d..%d)", mediatexfoam.MinTexFlipbookCellSize, mediatexfoam.MaxTexFlipbookCellSize))
	fs.StringVar(&colorHex, "color", "", "optional `#RRGGBB` primary tint override")
	fs.Int64Var(&seed, "seed", mediatexfoam.DefaultTexFlipbookSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex flipbook takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("gen tex flipbook requires -o for the output file")
		}

		effNorm := strings.ToLower(strings.TrimSpace(effect))
		switch effNorm {
		case mediatexfoam.TexFlipbookEffectExplosion,
			mediatexfoam.TexFlipbookEffectSmoke,
			mediatexfoam.TexFlipbookEffectSpark,
			mediatexfoam.TexFlipbookEffectShockwave,
			mediatexfoam.TexFlipbookEffectPortal,
			mediatexfoam.TexFlipbookEffectFlame:
		default:
			return clikit.Usagef("-effect must be explosion, smoke, spark, shockwave, portal or flame, got %q", effect)
		}
		if cols < mediatexfoam.MinTexFlipbookGrid || cols > mediatexfoam.MaxTexFlipbookGrid {
			return clikit.Usagef("-cols must be between %d and %d, got %d", mediatexfoam.MinTexFlipbookGrid, mediatexfoam.MaxTexFlipbookGrid, cols)
		}
		if rows < mediatexfoam.MinTexFlipbookGrid || rows > mediatexfoam.MaxTexFlipbookGrid {
			return clikit.Usagef("-rows must be between %d and %d, got %d", mediatexfoam.MinTexFlipbookGrid, mediatexfoam.MaxTexFlipbookGrid, rows)
		}
		if cellSize < mediatexfoam.MinTexFlipbookCellSize || cellSize > mediatexfoam.MaxTexFlipbookCellSize {
			return clikit.Usagef("-cell-size must be between %d and %d, got %d", mediatexfoam.MinTexFlipbookCellSize, mediatexfoam.MaxTexFlipbookCellSize, cellSize)
		}

		opts := mediatexfoam.TexFlipbookOptions{
			Effect:   effNorm,
			Cols:     cols,
			Rows:     rows,
			CellSize: cellSize,
			Color:    colorHex,
			Seed:     seed,
		}

		report, err := mediatexfoam.TexFlipbookFile(outPath, opts)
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
