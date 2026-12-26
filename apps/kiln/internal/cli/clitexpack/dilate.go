package clitexpack

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var DilateCommand = &cliassemble2.Command{
	Name:    "dilate",
	Args:    "<input.png>",
	Summary: "Extend UV island colors into empty margins (Blender bake padding and alpha bleed)",
	Note:    "It takes straight alpha, the usual kind; for an image with premultiplied alpha, kiln texpremul -mode unpremultiply -bleed recovers its colors and bleeds them in one step.",
	Define:  clikit.OneInput(defineDilate),
}

type DilateResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file"`
	mediatexfoam.DilateReport
	Wrap bool `json:"wrap,omitempty"`
}

func defineDilate(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out            string
		modeStr        string
		methodStr      string
		margin         int
		alphaThreshold int
		bgStr          string
		bgTolerance    float64
		maskPath       string
		keepAlpha      bool
		wrap           bool
		asJSON         bool
	)

	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.IntVar(&margin, "margin", mediatexfoam.DefaultDilateMargin, "dilation margin in `pixels` (0 fills the entire image)")
	fs.StringVar(&modeStr, "mode", string(mediatexfoam.DilateModeAlpha), "foreground detection `mode`: alpha, color or mask")
	fs.StringVar(&methodStr, "method", string(mediatexfoam.DilateMethodDiffusion), "color propagation `method`: diffusion (8-neighbor weighted) or nearest (Jump Flooding Voronoi)")
	fs.IntVar(&alphaThreshold, "alpha-threshold", 1, "lowest alpha `1..255` a pixel needs to count as foreground in alpha mode")
	fs.StringVar(&bgStr, "bg-color", "#000000", "background gutter hex `color` (#RRGGBB) for color mode")
	fs.Float64Var(&bgTolerance, "bg-tolerance", mediatexfoam.DefaultDilateBGTolerance, "RGB distance `tolerance` from -bg-color for color mode")
	fs.StringVar(&maskPath, "mask", "", "foreground mask PNG `file` for mask mode (luminance > 0.5 is foreground)")
	fs.BoolVar(&keepAlpha, "keep-alpha", true, "preserve original background alpha on dilated pixels (defaults to true in alpha mode, false in color and mask modes)")
	fs.BoolVar(&wrap, "wrap", false, "wrap coordinates toroidally across texture edges for seamless tiling")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("dilate takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("dilate needs -o <out.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o %q must end in .png", out)
		}
		mode, err := mediatexfoam.ParseDilateMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		method, err := mediatexfoam.ParseDilateMethod(methodStr)
		if err != nil {
			return clicore.Usagef("-method: %v", err)
		}
		if margin < 0 {
			return clicore.Usagef("-margin must be >= 0, got %d", margin)
		}
		if alphaThreshold < 1 || alphaThreshold > 255 {
			return clicore.Usagef("-alpha-threshold must be between 1 and 255, got %d", alphaThreshold)
		}

		var keepAlphaSet, bgSet, bgToleranceSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "keep-alpha":
				keepAlphaSet = true
			case "bg-color":
				bgSet = true
			case "bg-tolerance":
				bgToleranceSet = true
			}
		})

		if bgToleranceSet && (math.IsNaN(bgTolerance) || math.IsInf(bgTolerance, 0) || bgTolerance < 0) {
			return clicore.Usagef("-bg-tolerance must be >= 0, got %v", bgTolerance)
		}

		var bgColor color.NRGBA
		if mode == mediatexfoam.DilateModeColor || bgSet {
			r, g, b, perr := mediatrimsheet.ParseHexColor(bgStr)
			if perr != nil {
				return clicore.Usagef("-bg-color: %v", perr)
			}
			bgColor = color.NRGBA{
				R: uint8(math.Round(r * 255)),
				G: uint8(math.Round(g * 255)),
				B: uint8(math.Round(b * 255)),
				A: 255,
			}
		}

		var maskImg image.Image
		if mode == mediatexfoam.DilateModeMask {
			if strings.TrimSpace(maskPath) == "" {
				return clicore.Usagef("-mode mask needs -mask <mask.png>")
			}
			maskImg, err = DecodeTextureImage(maskPath)
			if err != nil {
				return err
			}
		}

		img, err := DecodeTextureImage(args[0])
		if err != nil {
			return err
		}

		opts := mediatexfoam.DilateOptions{
			Mode:           mode,
			Method:         method,
			Margin:         margin,
			MarginSet:      true,
			AlphaThreshold: alphaThreshold,
			BGColor:        bgColor,
			BGTolerance:    bgTolerance,
			BGToleranceSet: bgToleranceSet,
			Mask:           maskImg,
			KeepAlpha:      keepAlpha,
			KeepAlphaSet:   keepAlphaSet,
			Wrap:           wrap,
		}

		resultImg, rep, err := mediatexfoam.DilateTexture(img, opts)
		if err != nil {
			return err
		}

		if err := climesh.WritePNGFile(out, resultImg); err != nil {
			return err
		}

		doc := DilateResult{
			JSONResult:   clicore.JSONResult{Version: clicore.JsonVersion, Command: "dilate"},
			Input:        args[0],
			File:         out,
			DilateReport: rep,
			Wrap:         wrap,
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %s/%s, filled %d px, remaining %d px, %d passes)\n",
				out, rep.Width, rep.Height, rep.Mode, rep.Method, rep.PixelsFilled, rep.PixelsRemainingEmpty, rep.PassesRun)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
