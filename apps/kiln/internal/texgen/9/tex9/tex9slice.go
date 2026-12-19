package tex9

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var Tex9sliceCommand = &clikit.Command{
	Name:    "tex9slice",
	Summary: "Resize a 9-slice UI panel or button texture while keeping corners pixel-crisp and stretching or tiling edges and center",
	Define:  t9slDefine,
}

type t9slResult struct {
	clikit.Result
	mediatexpack.Tex9SliceReport
}

func t9slDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath      string
		outPath     string
		width       int
		height      int
		border      int
		left        int
		right       int
		top         int
		bottom      int
		fillModeStr string
		filterStr   string
		cornerScale int
		asJSON      bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.IntVar(&width, "width", 0, "target output panel `width` in pixels (>0, required)")
	fs.IntVar(&height, "height", 0, "target output panel `height` in pixels (>0, required)")
	fs.IntVar(&border, "border", 0, "uniform border inset in `pixels` applied to any unspecified -left/-right/-top/-bottom")
	fs.IntVar(&left, "left", 0, "left slice inset in `pixels` (>=0)")
	fs.IntVar(&right, "right", 0, "right slice inset in `pixels` (>=0)")
	fs.IntVar(&top, "top", 0, "top slice inset in `pixels` (>=0)")
	fs.IntVar(&bottom, "bottom", 0, "bottom slice inset in `pixels` (>=0)")
	fs.StringVar(&fillModeStr, "fill-mode", mediatexpack.Tex9SliceFillStretch, "edge and center fill `mode`: stretch or tile")
	fs.StringVar(&filterStr, "filter", mediatexpack.Tex9SliceFilterBilinear, "stretch resampling `filter`: bilinear or nearest")
	fs.IntVar(&cornerScale, "corner-scale", 1, "integer pixel-art magnification `factor` for corners and border thickness (1-8)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("tex9slice takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("tex9slice requires -in <input-image>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("tex9slice requires -out <output.png>")
		}
		if width <= 0 {
			return clikit.Usagef("-width must be > 0, got %d", width)
		}
		if height <= 0 {
			return clikit.Usagef("-height must be > 0, got %d", height)
		}
		if border < 0 {
			return clikit.Usagef("-border must be >= 0, got %d", border)
		}
		if left < 0 || right < 0 || top < 0 || bottom < 0 {
			return clikit.Usagef("-left, -right, -top, and -bottom must be >= 0")
		}
		fillMode, err := mediatexpack.ParseTex9SliceFillMode(fillModeStr)
		if err != nil {
			return clikit.Usagef("-fill-mode: %v", err)
		}
		filter, err := mediatexpack.ParseTex9SliceFilter(filterStr)
		if err != nil {
			return clikit.Usagef("-filter: %v", err)
		}
		if cornerScale < 1 || cornerScale > 8 {
			return clikit.Usagef("-corner-scale must be between 1 and 8, got %d", cornerScale)
		}

		leftSet, rightSet, topSet, bottomSet := false, false, false, false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "left":
				leftSet = true
			case "right":
				rightSet = true
			case "top":
				topSet = true
			case "bottom":
				bottomSet = true
			}
		})

		opts := mediatexpack.DefaultTex9SliceOptions()
		opts.Width = width
		opts.Height = height
		opts.Border = border
		opts.Left = left
		opts.LeftSet = leftSet
		opts.Right = right
		opts.RightSet = rightSet
		opts.Top = top
		opts.TopSet = topSet
		opts.Bottom = bottom
		opts.BottomSet = bottomSet
		opts.FillMode = fillMode
		opts.Filter = filter
		opts.CornerScale = cornerScale
		opts.CornerScaleSet = true

		report, err := mediatexpack.Tex9SliceFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := t9slResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "tex9slice"},
			Tex9SliceReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, border=%d/%d/%d/%d, fill=%s, filter=%s, cornerScale=%d)\n",
				report.Output, report.SrcWidth, report.SrcHeight, report.OutWidth, report.OutHeight,
				report.Left, report.Right, report.Top, report.Bottom,
				report.FillMode, report.Filter, report.CornerScale)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
