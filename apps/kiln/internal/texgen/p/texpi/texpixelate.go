package texpi

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexpixelateCommand = &clikit.Command{
	Name:    "texpixelate",
	Args:    "<input.png>",
	Summary: "Pixelate or downscale a texture into crisp pixel art with optional binary alpha, silhouette outline, and pixel grid",
	Define:  clikit.OneInput(tpxlDefine),
}

type tpxlResult struct {
	clikit.Result
	mediatexpixelscale.TexPixelateReport
}

func tpxlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		block          int
		mode           string
		downscale      bool
		alphaThreshold int
		outline        bool
		outlineColor   string
		gridAlpha      float64
		out            string
		asJSON         bool
	)
	fs.IntVar(&block, "block", 8, "pixel block `size` in source pixels (1..256)")
	fs.StringVar(&mode, "mode", mediatexpixelscale.TexPixelateModeAverage, "block sampling `mode`: average, center, or dominant")
	fs.BoolVar(&downscale, "downscale", false, "output low-resolution pixel grid (ceil(W/block) x ceil(H/block)) instead of upscaled source size")
	fs.IntVar(&alphaThreshold, "alpha-threshold", 128, "binary alpha `threshold` (0 preserves continuous alpha; 1..255 snaps alpha to 0/255)")
	fs.BoolVar(&outline, "outline", false, "draw a 1-block silhouette outline around opaque sprite blocks")
	fs.StringVar(&outlineColor, "outline-color", "#141013", "silhouette outline `#RRGGBB` hex color when -outline is set")
	fs.Float64Var(&gridAlpha, "grid-alpha", 0.0, "pixel-grid separator line `opacity` between blocks when -downscale is false (0..1)")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texpixelate takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texpixelate needs -o for the output file")
		}
		if block < 1 || block > 256 {
			return clikit.Usagef("-block must be between 1 and 256, got %d", block)
		}

		modeNorm := strings.ToLower(strings.TrimSpace(mode))
		switch modeNorm {
		case mediatexpixelscale.TexPixelateModeAverage, mediatexpixelscale.TexPixelateModeCenter, mediatexpixelscale.TexPixelateModeDominant:
		default:
			return clikit.Usagef("-mode must be average, center, or dominant, got %q", mode)
		}

		if alphaThreshold < 0 || alphaThreshold > 255 {
			return clikit.Usagef("-alpha-threshold must be between 0 and 255, got %d", alphaThreshold)
		}
		if !tpxlValidHexColor(outlineColor) {
			return clikit.Usagef("-outline-color must be a #RRGGBB hex color, got %q", outlineColor)
		}
		if math.IsNaN(gridAlpha) || math.IsInf(gridAlpha, 0) || gridAlpha < 0.0 || gridAlpha > 1.0 {
			return clikit.Usagef("-grid-alpha must be between 0 and 1, got %v", gridAlpha)
		}

		opts := mediatexpixelscale.DefaultTexPixelateOptions()
		opts.BlockSize = block
		opts.Mode = modeNorm
		opts.Downscale = downscale
		opts.AlphaThreshold = alphaThreshold
		opts.Outline = outline
		opts.OutlineColor = strings.TrimSpace(outlineColor)
		opts.GridAlpha = gridAlpha

		report, err := mediatexpixelscale.ApplyTexPixelateFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tpxlResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texpixelate"},
			TexPixelateReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, block=%d, grid=%dx%d, mode=%s, outlineBlocks=%d)\n",
				report.Output, report.SrcWidth, report.SrcHeight, report.OutWidth, report.OutHeight,
				report.BlockSize, report.GridCols, report.GridRows, report.Mode, report.OutlineBlocks)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tpxlValidHexColor(spec string) bool {
	hexStr := strings.TrimPrefix(strings.TrimSpace(spec), "#")
	if len(hexStr) != 6 {
		return false
	}
	_, err := strconv.ParseUint(hexStr, 16, 32)
	return err == nil
}
