package texh

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexhalftoneCommand = &clikit.Command{
	Name:    "texhalftone",
	Args:    "<input.png>",
	Summary: "Apply stylized comic or manga halftone dot, line-screen, diamond, or CMYK rosette screening to a texture",
	Define:  clikit.OneInput(thlfDefine),
}

type thlfResult struct {
	clikit.Result
	mediatexheight2normal.TexHalftoneReport
}

func thlfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mode     string
		shape    string
		cellSize float64
		angle    float64
		contrast float64
		softness float64
		mix      float64
		ink      string
		paper    string
		invert   bool
		out      string
		asJSON   bool
	)
	fs.StringVar(&mode, "mode", mediatexheight2normal.TexHalftoneModeMono, "halftone screening `mode`: mono, cmyk, or color")
	fs.StringVar(&shape, "shape", mediatexheight2normal.TexHalftoneShapeCircle, "halftone dot `shape`: circle, diamond, line, or square")
	fs.Float64Var(&cellSize, "cell-size", 8.0, "halftone screen cell `pitch` in pixels (2..128)")
	fs.Float64Var(&angle, "angle", 45.0, "base screen rotation `angle` in degrees")
	fs.Float64Var(&contrast, "contrast", 1.0, "tonal `contrast` curve applied before dot sizing (0.1..4.0)")
	fs.Float64Var(&softness, "softness", 0.15, "anti-alias edge `softness` of halftone dots (0..1)")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` with the original image (0..1)")
	fs.StringVar(&ink, "ink", "#111111", "foreground ink `#RRGGBB` hex color in mono mode")
	fs.StringVar(&paper, "paper", "#F6F2E8", "background paper `#RRGGBB` hex color in mono mode")
	fs.BoolVar(&invert, "invert", false, "invert luminance (light dots on dark ink)")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texhalftone takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texhalftone needs -o for the output file")
		}

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case mediatexheight2normal.TexHalftoneModeMono, mediatexheight2normal.TexHalftoneModeCMYK, mediatexheight2normal.TexHalftoneModeColor:
		default:
			return clikit.Usagef("-mode must be mono, cmyk, or color, got %q", mode)
		}

		shapeNorm := strings.ToLower(strings.TrimSpace(shape))
		switch shapeNorm {
		case mediatexheight2normal.TexHalftoneShapeCircle, mediatexheight2normal.TexHalftoneShapeDiamond, mediatexheight2normal.TexHalftoneShapeLine, mediatexheight2normal.TexHalftoneShapeSquare:
		default:
			return clikit.Usagef("-shape must be circle, diamond, line, or square, got %q", shape)
		}

		if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize < 2.0 || cellSize > 128.0 {
			return clikit.Usagef("-cell-size must be between 2 and 128, got %v", cellSize)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < 0.1 || contrast > 4.0 {
			return clikit.Usagef("-contrast must be between 0.1 and 4.0, got %v", contrast)
		}
		if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < 0.0 || softness > 1.0 {
			return clikit.Usagef("-softness must be between 0 and 1, got %v", softness)
		}
		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0.0 || mix > 1.0 {
			return clikit.Usagef("-mix must be between 0 and 1, got %v", mix)
		}
		if !thlfValidHexColor(ink) {
			return clikit.Usagef("-ink must be a #RRGGBB hex color, got %q", ink)
		}
		if !thlfValidHexColor(paper) {
			return clikit.Usagef("-paper must be a #RRGGBB hex color, got %q", paper)
		}

		opts := mediatexheight2normal.DefaultTexHalftoneOptions()
		opts.Mode = modeNorm
		opts.Shape = shapeNorm
		opts.CellSize = cellSize
		opts.Angle = angle
		opts.Contrast = contrast
		opts.Softness = softness
		opts.Mix = mix
		opts.InkColor = strings.TrimSpace(ink)
		opts.PaperColor = strings.TrimSpace(paper)
		opts.Invert = invert

		report, err := mediatexheight2normal.ApplyTexHalftoneFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := thlfResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texhalftone"},
			TexHalftoneReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, shape=%s, cellSize=%.2f, angle=%.1f, meanInkCoverage=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Shape,
				report.CellSize, report.Angle, report.MeanInkCoverage)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func thlfValidHexColor(spec string) bool {
	hexStr := strings.TrimPrefix(strings.TrimSpace(spec), "#")
	if len(hexStr) != 6 {
		return false
	}
	_, err := strconv.ParseUint(hexStr, 16, 32)
	return err == nil
}
