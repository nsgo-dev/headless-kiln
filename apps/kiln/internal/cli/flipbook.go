package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediatrimsheet"
)

// flipbookCommand synthesizes procedural animated game VFX flipbook sprite sheets and optional companion normal maps.
var flipbookCommand = &command{
	name:    "flipbook",
	summary: "Generate procedural animated game VFX flipbook sprite sheets and companion normal maps",
	define:  defineFlipbook,
}

type flipbookResult struct {
	result
	Effect       string `json:"effect"`
	Cols         int    `json:"cols"`
	Rows         int    `json:"rows"`
	Frames       int    `json:"frames"`
	CellSize     int    `json:"cellSize"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	FPS          int    `json:"fps"`
	Loop         bool   `json:"loop"`
	Output       string `json:"output"`
	NormalOutput string `json:"normalOutput,omitempty"`
}

func defineFlipbook(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		effect         string
		out            string
		normalOut      string
		normalStrength float64
		gridStr        string
		cellSize       int
		fps            int
		seed           int64
		colorHex       string
		loop           bool
		asJSON         bool
	)

	fs.StringVar(&effect, "effect", string(mediatrimsheet.DefaultFlipbookEffect),
		fmt.Sprintf("procedural VFX `effect`: %s", strings.Join(mediatrimsheet.FlipbookEffects(), ", ")))
	fs.StringVar(&out, "o", "", "output RGBA sprite sheet `.png` file (required)")
	fs.StringVar(&normalOut, "normal-out", "", "optional output companion tangent-space normal-map flipbook `.png`")
	fs.Float64Var(&normalStrength, "normal-strength", mediatrimsheet.DefaultFlipbookNormalStrength, "tangent slope `multiplier` for -normal-out (> 0)")
	fs.StringVar(&gridStr, "grid", fmt.Sprintf("%dx%d", mediatrimsheet.DefaultFlipbookCols, mediatrimsheet.DefaultFlipbookRows), "flipbook frame grid `CxR` (e.g. 4x4, 8x4)")
	fs.IntVar(&cellSize, "cell-size", mediatrimsheet.DefaultFlipbookCellSize, fmt.Sprintf("square cell resolution in `pixels` (%d-%d)", mediatrimsheet.MinFlipbookCellSize, mediatrimsheet.MaxFlipbookCellSize))
	fs.IntVar(&fps, "fps", mediatrimsheet.DefaultFlipbookFPS, "playback frame rate `N` recorded in metadata (1-240)")
	fs.Int64Var(&seed, "seed", 0, "deterministic integer `seed` for procedural turbulence and particles")
	fs.StringVar(&colorHex, "color", "", "optional sRGB hex tint `#rrggbb` or `#rgb` (defaults to effect palette, e.g. #ff6622 for fire)")
	fs.BoolVar(&loop, "loop", false, "seamlessly loop animation across frames (defaults to true for fire/smoke/ripple/magic-ring/caustics, false for explosion/sparks)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("flipbook takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("flipbook needs -o <flipbook.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return usagef("-o must end in .png, got %q", out)
		}
		if normalOut != "" && !strings.EqualFold(filepath.Ext(normalOut), ".png") {
			return usagef("-normal-out must end in .png, got %q", normalOut)
		}
		if fps < 1 || fps > 240 {
			return usagef("-fps must be between 1 and 240, got %d", fps)
		}
		if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength <= 0 {
			return usagef("-normal-strength must be > 0, got %v", normalStrength)
		}

		cols, rows, err := mediatrimsheet.ParseFlipbookGrid(gridStr)
		if err != nil {
			return usagef("-grid: %v", err)
		}

		loopSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "loop" {
				loopSet = true
			}
		})

		eff := mediatrimsheet.FlipbookEffect(strings.ToLower(strings.TrimSpace(effect)))
		effectiveLoop := loop
		if !loopSet {
			effectiveLoop = mediatrimsheet.DefaultFlipbookLoop(eff)
		}

		res, err := mediatrimsheet.RenderFlipbook(mediatrimsheet.FlipbookOptions{
			Effect:         eff,
			Cols:           cols,
			Rows:           rows,
			CellSize:       cellSize,
			Seed:           seed,
			Color:          colorHex,
			Loop:           effectiveLoop,
			NormalMap:      normalOut != "",
			NormalStrength: normalStrength,
		})
		if err != nil {
			return usagef("%v", err)
		}

		if err := writePNGFile(out, res.Color); err != nil {
			return err
		}
		if normalOut != "" && res.Normal != nil {
			if err := writePNGFile(normalOut, res.Normal); err != nil {
				return err
			}
		}

		doc := flipbookResult{
			result: result{
				Version:     jsonVersion,
				Command:     "flipbook",
				Diagnostics: []diag.Diagnostic{},
			},
			Effect:       string(res.Effect),
			Cols:         res.Cols,
			Rows:         res.Rows,
			Frames:       res.Frames,
			CellSize:     res.CellSize,
			Width:        res.Width,
			Height:       res.Height,
			FPS:          fps,
			Loop:         res.Loop,
			Output:       out,
			NormalOutput: normalOut,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			if normalOut != "" {
				fmt.Fprintf(w, "generated %s flipbook %dx%d (%d frames, %dx%d px, %d fps, loop=%t) -> %s (normal: %s)\n",
					res.Effect, res.Cols, res.Rows, res.Frames, res.Width, res.Height, fps, res.Loop, out, normalOut)
				return
			}
			fmt.Fprintf(w, "generated %s flipbook %dx%d (%d frames, %dx%d px, %d fps, loop=%t) -> %s\n",
				res.Effect, res.Cols, res.Rows, res.Frames, res.Width, res.Height, fps, res.Loop, out)
		})
	}
}
