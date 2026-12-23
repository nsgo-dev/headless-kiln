package texcr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexcropCommand = &clikit.Command{
	Name:    "texcrop",
	Args:    "<input-image>",
	Summary: "Auto-trim sprite margins, crop an explicit sub-rectangle, and pad to square or power-of-two canvases",
	Define:  tcrpDefine,
}

type tcrpResult struct {
	clikit.Result
	mediatexpack.TexCropReport
}

func tcrpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		auto      bool
		trimBy    string
		threshold float64
		x         int
		y         int
		width     int
		height    int
		pad       int
		pot       bool
		square    bool
		align     string
		bg        string
		out       string
		asJSON    bool
	)
	fs.BoolVar(&auto, "auto", true, "auto-trim empty margins (default true unless an explicit -x/-y/-width/-height crop rectangle is given)")
	fs.StringVar(&trimBy, "trim-by", mediatexpack.TexCropTrimByAlpha, "auto-trim `mode`: alpha (alpha > threshold) or corner (RGB distance from top-left pixel > threshold)")
	fs.Float64Var(&threshold, "threshold", 0.01, "auto-trim `cutoff` in [0..1]")
	fs.IntVar(&x, "x", 0, "explicit crop origin X in `pixels` (>=0)")
	fs.IntVar(&y, "y", 0, "explicit crop origin Y in `pixels` (>=0)")
	fs.IntVar(&width, "width", 0, "explicit crop width in `pixels` (>0; disables -auto)")
	fs.IntVar(&height, "height", 0, "explicit crop height in `pixels` (>0; disables -auto)")
	fs.IntVar(&pad, "pad", 0, "safety margin `pixels` added on each side of the cropped sprite (>=0)")
	fs.BoolVar(&pot, "pow2", false, "pad the output canvas to the next power-of-two dimensions")
	fs.BoolVar(&square, "square", false, "pad the output canvas into a square (max(w, h) x max(w, h))")
	fs.StringVar(&align, "align", mediatexpack.TexCropAlignCenter, "sprite `alignment` inside padded canvas: center, top-left, or bottom-center")
	fs.StringVar(&bg, "bg", "transparent", "padded margin fill `color`: transparent, #RRGGBB, or #RRGGBBAA")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texcrop takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcrop needs -o for the output file")
		}

		var autoSet, thresholdSet, hasRect bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "auto":
				autoSet = true
			case "threshold":
				thresholdSet = true
			case "x", "y", "width", "height":
				hasRect = true
			}
		})

		if hasRect {
			if autoSet && auto {
				return clikit.Usagef("-auto=true cannot be combined with explicit crop rectangle (-x/-y/-width/-height)")
			}
			if x < 0 || y < 0 {
				return clikit.Usagef("-x and -y must be >= 0, got (%d, %d)", x, y)
			}
			if width <= 0 || height <= 0 {
				return clikit.Usagef("explicit crop requires -width > 0 and -height > 0, got %dx%d", width, height)
			}
		}

		normTrimBy, err := mediatexpack.ParseTexCropTrimBy(trimBy)
		if err != nil {
			return clikit.Usagef("-trim-by must be alpha or corner, got %q", trimBy)
		}
		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1.0 {
			return clikit.Usagef("-threshold must be in [0, 1], got %v", threshold)
		}
		if pad < 0 {
			return clikit.Usagef("-pad must be >= 0, got %d", pad)
		}
		normAlign, err := mediatexpack.ParseTexCropAlign(align)
		if err != nil {
			return clikit.Usagef("-align must be center, top-left, or bottom-center, got %q", align)
		}
		if _, _, err := mediatexpack.ParseTexCropBG(bg); err != nil {
			return clikit.Usagef("-bg must be transparent, #RRGGBB, or #RRGGBBAA, got %q", bg)
		}

		opts := mediatexpack.DefaultTexCropOptions()
		opts.HasRect = hasRect
		if hasRect {
			opts.Auto = false
			opts.AutoSet = true
			opts.X = x
			opts.Y = y
			opts.Width = width
			opts.Height = height
		} else {
			opts.Auto = auto
			opts.AutoSet = autoSet
		}
		opts.TrimBy = normTrimBy
		opts.Threshold = threshold
		opts.ThresholdSet = thresholdSet
		opts.Pad = pad
		opts.POT = pot
		opts.Square = square
		opts.Align = normAlign
		opts.BG = bg

		report, err := mediatexpack.CropTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tcrpResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texcrop"},
			TexCropReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> crop %d,%d %dx%d -> out %dx%d, pad=%d, pot=%t, square=%t, align=%s)\n",
				report.Output, report.InputWidth, report.InputHeight,
				report.CropX, report.CropY, report.CropWidth, report.CropHeight,
				report.OutputWidth, report.OutputHeight,
				report.Pad, report.POT, report.Square, report.Align)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
