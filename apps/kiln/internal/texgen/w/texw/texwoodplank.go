package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexwoodplankCommand = &clikit.Command{
	Name:    "texwoodplank",
	Summary: "Synthesize seamless procedural wood plank, floorboard, decking, parquet, chevron, and shipdeck PBR maps",
	Define:  twdpDefine,
}

type twdpResult struct {
	clikit.Result
	mediatrimsheet.TexWoodPlankReport
}

func twdpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		width        int
		height       int
		patternStr   string
		modeStr      string
		rows         int
		cols         int
		gap          float64
		bevel        float64
		grain        float64
		knots        float64
		nails        bool
		color1       string
		color2       string
		gapColor     string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary wood plank PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale plank-vs-seam mask PNG `file`")
	fs.IntVar(&width, "width", mediatrimsheet.DefaultTexWoodPlankWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatrimsheet.MinTexWoodPlankDim, mediatrimsheet.MaxTexWoodPlankDim))
	fs.IntVar(&height, "height", mediatrimsheet.DefaultTexWoodPlankHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatrimsheet.MinTexWoodPlankDim, mediatrimsheet.MaxTexWoodPlankDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatrimsheet.MinTexWoodPlankDim, mediatrimsheet.MaxTexWoodPlankDim)
	fs.StringVar(&patternStr, "pattern", string(mediatrimsheet.DefaultTexWoodPlankPattern), "plank layout `pattern` ("+strings.Join(mediatrimsheet.ListTexWoodPlankPatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatrimsheet.DefaultTexWoodPlankMode), "primary output `mode` ("+strings.Join(mediatrimsheet.ListTexWoodPlankModes(), ", ")+")")
	fs.IntVar(&rows, "rows", mediatrimsheet.DefaultTexWoodPlankRows, fmt.Sprintf("plank `rows` across Y (%d..%d)", mediatrimsheet.MinTexWoodPlankRows, mediatrimsheet.MaxTexWoodPlankRows))
	fs.IntVar(&cols, "cols", mediatrimsheet.DefaultTexWoodPlankCols, fmt.Sprintf("plank `columns` across X (%d..%d)", mediatrimsheet.MinTexWoodPlankCols, mediatrimsheet.MaxTexWoodPlankCols))
	fs.Float64Var(&gap, "gap", mediatrimsheet.DefaultTexWoodPlankGap, fmt.Sprintf("plank seam `width` (%g..%g)", mediatrimsheet.MinTexWoodPlankGap, mediatrimsheet.MaxTexWoodPlankGap))
	fs.Float64Var(&bevel, "bevel", mediatrimsheet.DefaultTexWoodPlankBevel, fmt.Sprintf("plank edge `bevel` width (%g..%g)", mediatrimsheet.MinTexWoodPlankBevel, mediatrimsheet.MaxTexWoodPlankBevel))
	fs.Float64Var(&grain, "grain", mediatrimsheet.DefaultTexWoodPlankGrain, fmt.Sprintf("wood ring and fiber `contrast` (%g..%g)", mediatrimsheet.MinTexWoodPlankGrain, mediatrimsheet.MaxTexWoodPlankGrain))
	fs.Float64Var(&knots, "knots", mediatrimsheet.DefaultTexWoodPlankKnots, fmt.Sprintf("wood knot density and `intensity` (%g..%g)", mediatrimsheet.MinTexWoodPlankKnots, mediatrimsheet.MaxTexWoodPlankKnots))
	fs.BoolVar(&nails, "nails", false, "add recessed nail-head or wood-plug dots near plank ends")
	fs.StringVar(&color1, "color1", mediatrimsheet.DefaultTexWoodPlankColor1, "primary earlywood `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", mediatrimsheet.DefaultTexWoodPlankColor2, "secondary latewood `#RRGGBB` hex color")
	fs.StringVar(&gapColor, "gap-color", mediatrimsheet.DefaultTexWoodPlankGapColor, "plank seam or caulk `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultTexWoodPlankSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex woodplank takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex woodplank requires -o <output.png>")
		}

		pattern, err := mediatrimsheet.ParseTexWoodPlankPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := mediatrimsheet.ParseTexWoodPlankMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := twdpCheckIntRange("width", width, mediatrimsheet.MinTexWoodPlankDim, mediatrimsheet.MaxTexWoodPlankDim); err != nil {
			return err
		}
		if err := twdpCheckIntRange("height", height, mediatrimsheet.MinTexWoodPlankDim, mediatrimsheet.MaxTexWoodPlankDim); err != nil {
			return err
		}
		if err := twdpCheckIntRange("rows", rows, mediatrimsheet.MinTexWoodPlankRows, mediatrimsheet.MaxTexWoodPlankRows); err != nil {
			return err
		}
		if err := twdpCheckIntRange("cols", cols, mediatrimsheet.MinTexWoodPlankCols, mediatrimsheet.MaxTexWoodPlankCols); err != nil {
			return err
		}
		if err := twdpCheckFloatRange("gap", gap, mediatrimsheet.MinTexWoodPlankGap, mediatrimsheet.MaxTexWoodPlankGap); err != nil {
			return err
		}
		if err := twdpCheckFloatRange("bevel", bevel, mediatrimsheet.MinTexWoodPlankBevel, mediatrimsheet.MaxTexWoodPlankBevel); err != nil {
			return err
		}
		if err := twdpCheckFloatRange("grain", grain, mediatrimsheet.MinTexWoodPlankGrain, mediatrimsheet.MaxTexWoodPlankGrain); err != nil {
			return err
		}
		if err := twdpCheckFloatRange("knots", knots, mediatrimsheet.MinTexWoodPlankKnots, mediatrimsheet.MaxTexWoodPlankKnots); err != nil {
			return err
		}

		opts := mediatrimsheet.TexWoodPlankOptions{
			Width:        width,
			Height:       height,
			Pattern:      pattern,
			Mode:         mode,
			Rows:         rows,
			Cols:         cols,
			Gap:          gap,
			Bevel:        bevel,
			Grain:        grain,
			Knots:        knots,
			Nails:        nails,
			Color1:       color1,
			Color2:       color2,
			GapColor:     gapColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := mediatrimsheet.GenerateTexWoodPlankFile(out, opts)
		if err != nil {
			return err
		}

		doc := twdpResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texwoodplank"},
			TexWoodPlankReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, mode=%s, grid=%dx%d, seam=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Mode,
				report.Rows, report.Cols, report.SeamFraction, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twdpCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twdpCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
