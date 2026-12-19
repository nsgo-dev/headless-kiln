package texf

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexflipCommand = &clikit.Command{
	Name:    "texflip",
	Summary: "Flip, transpose, or rotate textures by 90-degree increments with tangent-space normal map vector correction",
	Define:  tflpDefine,
}

type tflpResult struct {
	clikit.Result
	mediatexfoam.TexFlipReport
}

func tflpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexfoam.DefaultTexFlipOptions()
	var (
		inPath      string
		outPath     string
		horizontal  bool
		vertical    bool
		rotate      int
		transpose   bool
		normalMap   bool
		directX     bool
		swapNormalY bool
		asJSON      bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output PNG `file` (required)")
	fs.BoolVar(&horizontal, "horizontal", defaults.Horizontal, "mirror horizontally (left-right)")
	fs.BoolVar(&vertical, "vertical", defaults.Vertical, "mirror vertically (top-bottom)")
	fs.IntVar(&rotate, "rotate", defaults.Rotate, "clockwise rotation `degrees` (0, 90, 180 or 270; negative multiples of 90 accepted)")
	fs.BoolVar(&transpose, "transpose", defaults.Transpose, "swap X and Y axes (WxH -> HxW)")
	fs.BoolVar(&normalMap, "normal-map", defaults.NormalMap, "transform tangent-space normal (nx, ny) vectors consistently with the spatial operation")
	fs.BoolVar(&directX, "directx", defaults.DirectX, "interpret normal map green channel using DirectX (-Y) convention instead of OpenGL (+Y)")
	fs.BoolVar(&swapNormalY, "swap-normal-y", defaults.SwapNormalY, "invert green channel (G = 255 - G) to convert OpenGL <-> DirectX normal maps")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texflip takes no positional arguments, got %d", len(args))
		}
		inPath = strings.TrimSpace(inPath)
		if inPath == "" {
			return clikit.Usagef("texflip needs -in <input-image>")
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("texflip needs -out <output.png>")
		}
		if rotate%90 != 0 {
			return clikit.Usagef("-rotate must be a multiple of 90 degrees (0, 90, 180 or 270), got %d", rotate)
		}

		opts := mediatexfoam.TexFlipOptions{
			Horizontal:  horizontal,
			Vertical:    vertical,
			Rotate:      rotate,
			Transpose:   transpose,
			NormalMap:   normalMap,
			DirectX:     directX,
			SwapNormalY: swapNormalY,
		}

		report, err := mediatexfoam.TexFlipFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tflpResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texflip"},
			TexFlipReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, rotate=%d, horizontal=%t, vertical=%t, transpose=%t, normalMap=%t, directx=%t, swapNormalY=%t)\n",
				report.Output, report.SrcWidth, report.SrcHeight, report.OutWidth, report.OutHeight,
				report.Rotate, report.Horizontal, report.Vertical, report.Transpose,
				report.NormalMap, report.DirectX, report.SwapNormalY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
