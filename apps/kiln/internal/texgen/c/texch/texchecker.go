package texch

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexcheckerCommand = &clikit.Command{
	Name:    "texchecker",
	Summary: "Generate 2D-seamless procedural checkerboard, diamond-tile, octagonal floor, and nested UV-test textures modeled after Blender's Checker Texture node",
	Define:  tchkDefine,
}

type tchkResult struct {
	clikit.Result
	mediaexr.TexCheckerReport
}

func tchkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		styleStr   string
		modeStr    string
		size       int
		width      int
		height     int
		scale      int
		cols       int
		rows       int
		color1     string
		color2     string
		groutColor string
		grout      float64
		softness   float64
		wear       float64
		seed       int64
		out        string
		asJSON     bool
	)

	fs.StringVar(&styleStr, "style", string(mediaexr.DefaultTexCheckerStyle), "checker pattern `style` ("+strings.Join(mediaexr.ListTexCheckerStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexCheckerMode), "output `mode` ("+strings.Join(mediaexr.ListTexCheckerModes(), ", ")+")")
	fs.IntVar(&size, "size", mediaexr.DefaultTexCheckerSize, fmt.Sprintf("square texture `pixels` (%d..%d) when -width or -height is unset", mediaexr.MinTexCheckerDim, mediaexr.MaxTexCheckerDim))
	fs.IntVar(&width, "width", 0, fmt.Sprintf("output texture `width` in pixels (%d..%d; defaults to -size)", mediaexr.MinTexCheckerDim, mediaexr.MaxTexCheckerDim))
	fs.IntVar(&height, "height", 0, fmt.Sprintf("output texture `height` in pixels (%d..%d; defaults to -size)", mediaexr.MinTexCheckerDim, mediaexr.MaxTexCheckerDim))
	fs.IntVar(&scale, "scale", 0, fmt.Sprintf("even checker `cells` for both -cols and -rows (%d..%d; overridden by -cols/-rows)", mediaexr.MinTexCheckerCells, mediaexr.MaxTexCheckerCells))
	fs.IntVar(&cols, "cols", mediaexr.DefaultTexCheckerCols, fmt.Sprintf("even checker `columns` across X (%d..%d)", mediaexr.MinTexCheckerCells, mediaexr.MaxTexCheckerCells))
	fs.IntVar(&rows, "rows", mediaexr.DefaultTexCheckerRows, fmt.Sprintf("even checker `rows` across Y (%d..%d)", mediaexr.MinTexCheckerCells, mediaexr.MaxTexCheckerCells))
	fs.StringVar(&color1, "color-1", mediaexr.DefaultTexCheckerColor1, "primary tile `#RRGGBB` hex color")
	fs.StringVar(&color2, "color-2", mediaexr.DefaultTexCheckerColor2, "secondary tile `#RRGGBB` hex color")
	fs.StringVar(&groutColor, "grout-color", mediaexr.DefaultTexCheckerGroutColor, "recessed grout seam `#RRGGBB` hex color")
	fs.Float64Var(&grout, "grout", mediaexr.DefaultTexCheckerGrout, fmt.Sprintf("recessed tile grout seam `width` relative to cell (%g..%g)", mediaexr.MinTexCheckerGrout, mediaexr.MaxTexCheckerGrout))
	fs.Float64Var(&softness, "softness", mediaexr.DefaultTexCheckerSoftness, fmt.Sprintf("anti-aliased edge smoothing `falloff` (%g..%g)", mediaexr.MinTexCheckerSoftness, mediaexr.MaxTexCheckerSoftness))
	fs.Float64Var(&wear, "wear", mediaexr.DefaultTexCheckerWear, fmt.Sprintf("seeded periodic tile tint and grain `amount` (%g..%g)", mediaexr.MinTexCheckerWear, mediaexr.MaxTexCheckerWear))
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCheckerSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output checker texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex checker takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex checker requires -o <output.png>")
		}
		style, err := mediaexr.ParseTexCheckerStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := mediaexr.ParseTexCheckerMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}

		widthSet, heightSet := false, false
		scaleSet, colsSet, rowsSet := false, false, false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "height":
				heightSet = true
			case "scale":
				scaleSet = true
			case "cols":
				colsSet = true
			case "rows":
				rowsSet = true
			}
		})

		if err := tchkCheckIntRange("size", size, mediaexr.MinTexCheckerDim, mediaexr.MaxTexCheckerDim); err != nil {
			return err
		}
		w := size
		if widthSet {
			if err := tchkCheckIntRange("width", width, mediaexr.MinTexCheckerDim, mediaexr.MaxTexCheckerDim); err != nil {
				return err
			}
			w = width
		}
		h := size
		if heightSet {
			if err := tchkCheckIntRange("height", height, mediaexr.MinTexCheckerDim, mediaexr.MaxTexCheckerDim); err != nil {
				return err
			}
			h = height
		}

		finalCols := cols
		finalRows := rows
		if scaleSet {
			if err := tchkCheckEvenRange("scale", scale, mediaexr.MinTexCheckerCells, mediaexr.MaxTexCheckerCells); err != nil {
				return err
			}
			if !colsSet {
				finalCols = scale
			}
			if !rowsSet {
				finalRows = scale
			}
		}
		if err := tchkCheckEvenRange("cols", finalCols, mediaexr.MinTexCheckerCells, mediaexr.MaxTexCheckerCells); err != nil {
			return err
		}
		if err := tchkCheckEvenRange("rows", finalRows, mediaexr.MinTexCheckerCells, mediaexr.MaxTexCheckerCells); err != nil {
			return err
		}
		if err := tchkCheckFloatRange("grout", grout, mediaexr.MinTexCheckerGrout, mediaexr.MaxTexCheckerGrout); err != nil {
			return err
		}
		if err := tchkCheckFloatRange("softness", softness, mediaexr.MinTexCheckerSoftness, mediaexr.MaxTexCheckerSoftness); err != nil {
			return err
		}
		if err := tchkCheckFloatRange("wear", wear, mediaexr.MinTexCheckerWear, mediaexr.MaxTexCheckerWear); err != nil {
			return err
		}

		opts := mediaexr.TexCheckerOptions{
			Style:      style,
			Mode:       mode,
			Width:      w,
			Height:     h,
			Cols:       finalCols,
			Rows:       finalRows,
			Color1:     color1,
			Color2:     color2,
			GroutColor: groutColor,
			Grout:      grout,
			Softness:   softness,
			Wear:       wear,
			Seed:       seed,
		}

		report, err := mediaexr.GenerateTexCheckerFile(out, opts)
		if err != nil {
			return err
		}

		doc := tchkResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texchecker"},
			TexCheckerReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, grid=%dx%d, grout=%.3f, seam=%.4f/%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode, report.Cols, report.Rows,
				report.GroutFraction, report.HorizSeamMAE, report.VertSeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tchkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tchkCheckEvenRange(name string, v, lo, hi int) error {
	if v < lo || v > hi || v%2 != 0 {
		return clikit.Usagef("-%s must be an even integer between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tchkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
