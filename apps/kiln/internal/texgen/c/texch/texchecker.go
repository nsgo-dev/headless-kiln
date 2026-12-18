package texch

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexcheckerCommand = &clikit.Command{
	Name:    "texchecker",
	Summary: "Generate 2D-seamless procedural checkerboard, diamond-tile, octagonal floor, and nested UV-test textures modeled after Blender's Checker Texture node",
	Define:  tchkDefine,
}

type tchkResult struct {
	clikit.Result
	media.TexCheckerReport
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

	fs.StringVar(&styleStr, "style", string(media.DefaultTexCheckerStyle), "checker pattern `style` ("+strings.Join(media.ListTexCheckerStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexCheckerMode), "output `mode` ("+strings.Join(media.ListTexCheckerModes(), ", ")+")")
	fs.IntVar(&size, "size", media.DefaultTexCheckerSize, fmt.Sprintf("square texture `pixels` (%d..%d) when -width or -height is unset", media.MinTexCheckerDim, media.MaxTexCheckerDim))
	fs.IntVar(&width, "width", 0, fmt.Sprintf("output texture `width` in pixels (%d..%d; defaults to -size)", media.MinTexCheckerDim, media.MaxTexCheckerDim))
	fs.IntVar(&height, "height", 0, fmt.Sprintf("output texture `height` in pixels (%d..%d; defaults to -size)", media.MinTexCheckerDim, media.MaxTexCheckerDim))
	fs.IntVar(&scale, "scale", 0, fmt.Sprintf("even checker `cells` for both -cols and -rows (%d..%d; overridden by -cols/-rows)", media.MinTexCheckerCells, media.MaxTexCheckerCells))
	fs.IntVar(&cols, "cols", media.DefaultTexCheckerCols, fmt.Sprintf("even checker `columns` across X (%d..%d)", media.MinTexCheckerCells, media.MaxTexCheckerCells))
	fs.IntVar(&rows, "rows", media.DefaultTexCheckerRows, fmt.Sprintf("even checker `rows` across Y (%d..%d)", media.MinTexCheckerCells, media.MaxTexCheckerCells))
	fs.StringVar(&color1, "color-1", media.DefaultTexCheckerColor1, "primary tile `#RRGGBB` hex color")
	fs.StringVar(&color2, "color-2", media.DefaultTexCheckerColor2, "secondary tile `#RRGGBB` hex color")
	fs.StringVar(&groutColor, "grout-color", media.DefaultTexCheckerGroutColor, "recessed grout seam `#RRGGBB` hex color")
	fs.Float64Var(&grout, "grout", media.DefaultTexCheckerGrout, fmt.Sprintf("recessed tile grout seam `width` relative to cell (%g..%g)", media.MinTexCheckerGrout, media.MaxTexCheckerGrout))
	fs.Float64Var(&softness, "softness", media.DefaultTexCheckerSoftness, fmt.Sprintf("anti-aliased edge smoothing `falloff` (%g..%g)", media.MinTexCheckerSoftness, media.MaxTexCheckerSoftness))
	fs.Float64Var(&wear, "wear", media.DefaultTexCheckerWear, fmt.Sprintf("seeded periodic tile tint and grain `amount` (%g..%g)", media.MinTexCheckerWear, media.MaxTexCheckerWear))
	fs.Int64Var(&seed, "seed", media.DefaultTexCheckerSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output checker texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texchecker takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texchecker requires -o <output.png>")
		}
		style, err := media.ParseTexCheckerStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := media.ParseTexCheckerMode(modeStr)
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

		if err := tchkCheckIntRange("size", size, media.MinTexCheckerDim, media.MaxTexCheckerDim); err != nil {
			return err
		}
		w := size
		if widthSet {
			if err := tchkCheckIntRange("width", width, media.MinTexCheckerDim, media.MaxTexCheckerDim); err != nil {
				return err
			}
			w = width
		}
		h := size
		if heightSet {
			if err := tchkCheckIntRange("height", height, media.MinTexCheckerDim, media.MaxTexCheckerDim); err != nil {
				return err
			}
			h = height
		}

		finalCols := cols
		finalRows := rows
		if scaleSet {
			if err := tchkCheckEvenRange("scale", scale, media.MinTexCheckerCells, media.MaxTexCheckerCells); err != nil {
				return err
			}
			if !colsSet {
				finalCols = scale
			}
			if !rowsSet {
				finalRows = scale
			}
		}
		if err := tchkCheckEvenRange("cols", finalCols, media.MinTexCheckerCells, media.MaxTexCheckerCells); err != nil {
			return err
		}
		if err := tchkCheckEvenRange("rows", finalRows, media.MinTexCheckerCells, media.MaxTexCheckerCells); err != nil {
			return err
		}
		if err := tchkCheckFloatRange("grout", grout, media.MinTexCheckerGrout, media.MaxTexCheckerGrout); err != nil {
			return err
		}
		if err := tchkCheckFloatRange("softness", softness, media.MinTexCheckerSoftness, media.MaxTexCheckerSoftness); err != nil {
			return err
		}
		if err := tchkCheckFloatRange("wear", wear, media.MinTexCheckerWear, media.MaxTexCheckerWear); err != nil {
			return err
		}

		opts := media.TexCheckerOptions{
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

		report, err := media.GenerateTexCheckerFile(out, opts)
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
