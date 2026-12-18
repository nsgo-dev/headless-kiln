package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexwoodplankCommand = &clikit.Command{
	Name:    "texwoodplank",
	Summary: "Synthesize seamless procedural wood plank, floorboard, decking, parquet, chevron, and shipdeck PBR maps",
	Define:  twdpDefine,
}

type twdpResult struct {
	clikit.Result
	media.TexWoodPlankReport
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
	fs.IntVar(&width, "width", media.DefaultTexWoodPlankWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexWoodPlankDim, media.MaxTexWoodPlankDim))
	fs.IntVar(&height, "height", media.DefaultTexWoodPlankHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexWoodPlankDim, media.MaxTexWoodPlankDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexWoodPlankPattern), "plank layout `pattern` ("+strings.Join(media.ListTexWoodPlankPatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexWoodPlankMode), "primary output `mode` ("+strings.Join(media.ListTexWoodPlankModes(), ", ")+")")
	fs.IntVar(&rows, "rows", media.DefaultTexWoodPlankRows, fmt.Sprintf("plank `rows` across Y (%d..%d)", media.MinTexWoodPlankRows, media.MaxTexWoodPlankRows))
	fs.IntVar(&cols, "cols", media.DefaultTexWoodPlankCols, fmt.Sprintf("plank `columns` across X (%d..%d)", media.MinTexWoodPlankCols, media.MaxTexWoodPlankCols))
	fs.Float64Var(&gap, "gap", media.DefaultTexWoodPlankGap, fmt.Sprintf("plank seam `width` (%g..%g)", media.MinTexWoodPlankGap, media.MaxTexWoodPlankGap))
	fs.Float64Var(&bevel, "bevel", media.DefaultTexWoodPlankBevel, fmt.Sprintf("plank edge `bevel` width (%g..%g)", media.MinTexWoodPlankBevel, media.MaxTexWoodPlankBevel))
	fs.Float64Var(&grain, "grain", media.DefaultTexWoodPlankGrain, fmt.Sprintf("wood ring and fiber `contrast` (%g..%g)", media.MinTexWoodPlankGrain, media.MaxTexWoodPlankGrain))
	fs.Float64Var(&knots, "knots", media.DefaultTexWoodPlankKnots, fmt.Sprintf("wood knot density and `intensity` (%g..%g)", media.MinTexWoodPlankKnots, media.MaxTexWoodPlankKnots))
	fs.BoolVar(&nails, "nails", false, "add recessed nail-head or wood-plug dots near plank ends")
	fs.StringVar(&color1, "color1", media.DefaultTexWoodPlankColor1, "primary earlywood `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", media.DefaultTexWoodPlankColor2, "secondary latewood `#RRGGBB` hex color")
	fs.StringVar(&gapColor, "gap-color", media.DefaultTexWoodPlankGapColor, "plank seam or caulk `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexWoodPlankSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texwoodplank takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texwoodplank requires -o <output.png>")
		}

		pattern, err := media.ParseTexWoodPlankPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := media.ParseTexWoodPlankMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := twdpCheckIntRange("width", width, media.MinTexWoodPlankDim, media.MaxTexWoodPlankDim); err != nil {
			return err
		}
		if err := twdpCheckIntRange("height", height, media.MinTexWoodPlankDim, media.MaxTexWoodPlankDim); err != nil {
			return err
		}
		if err := twdpCheckIntRange("rows", rows, media.MinTexWoodPlankRows, media.MaxTexWoodPlankRows); err != nil {
			return err
		}
		if err := twdpCheckIntRange("cols", cols, media.MinTexWoodPlankCols, media.MaxTexWoodPlankCols); err != nil {
			return err
		}
		if err := twdpCheckFloatRange("gap", gap, media.MinTexWoodPlankGap, media.MaxTexWoodPlankGap); err != nil {
			return err
		}
		if err := twdpCheckFloatRange("bevel", bevel, media.MinTexWoodPlankBevel, media.MaxTexWoodPlankBevel); err != nil {
			return err
		}
		if err := twdpCheckFloatRange("grain", grain, media.MinTexWoodPlankGrain, media.MaxTexWoodPlankGrain); err != nil {
			return err
		}
		if err := twdpCheckFloatRange("knots", knots, media.MinTexWoodPlankKnots, media.MaxTexWoodPlankKnots); err != nil {
			return err
		}

		opts := media.TexWoodPlankOptions{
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

		report, err := media.GenerateTexWoodPlankFile(out, opts)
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
