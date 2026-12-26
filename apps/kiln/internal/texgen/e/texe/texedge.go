package texe

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexedgeCommand = &clikit.Command{
	Name:    "texedge",
	Args:    "<input.png>",
	Summary: "Extract edge-wear masks, ink contours, or stylized line-art overlays from a texture",
	Define:  clikit.OneInput(tedgDefine),
}

type tedgResult struct {
	clikit.Result
	mediatexfoam.TexEdgeReport
}

func tedgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		method     string
		style      string
		strength   float64
		threshold  float64
		sigma      float64
		colorEdges bool
		wrap       bool
		invert     bool
		mix        float64
		edgeColor  string
		bgColor    string
		out        string
		asJSON     bool
	)
	fs.StringVar(&method, "method", mediatexfoam.TexEdgeMethodSobel, "edge detection `method`: sobel, scharr, laplacian, or dog")
	fs.StringVar(&style, "style", mediatexfoam.TexEdgeStyleMask, "output `style`: mask, ink, overlay, or alpha")
	fs.Float64Var(&strength, "strength", 1.5, "edge gain `multiplier` (0.1..20.0)")
	fs.Float64Var(&threshold, "threshold", 0.0, "soft-threshold noise `floor` below which weak gradients are suppressed (0..1)")
	fs.Float64Var(&sigma, "sigma", 1.2, "base Gaussian `sigma` in pixels for dog mode (0.3..8.0)")
	fs.BoolVar(&colorEdges, "color-edges", true, "compute max gradient across R, G, B channels instead of luminance only")
	fs.BoolVar(&wrap, "wrap", false, "wrap border sampling seamlessly for tileable textures")
	fs.BoolVar(&invert, "invert", false, "invert extracted edge mask intensity")
	fs.Float64Var(&mix, "mix", 1.0, "edge overlay `opacity` in overlay style (0..1)")
	fs.StringVar(&edgeColor, "edge-color", "#111111", "edge line `#RRGGBB` hex color for ink, overlay, and alpha styles")
	fs.StringVar(&bgColor, "bg-color", "#FFFFFF", "background `#RRGGBB` hex color for ink style")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texedge takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texedge needs -o for the output file")
		}

		methodNorm := strings.ToLower(strings.TrimSpace(method))
		switch methodNorm {
		case mediatexfoam.TexEdgeMethodSobel, mediatexfoam.TexEdgeMethodScharr, mediatexfoam.TexEdgeMethodLaplacian, mediatexfoam.TexEdgeMethodDoG:
		default:
			return clikit.Usagef("-method must be sobel, scharr, laplacian, or dog, got %q", method)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case mediatexfoam.TexEdgeStyleMask, mediatexfoam.TexEdgeStyleInk, mediatexfoam.TexEdgeStyleOverlay, mediatexfoam.TexEdgeStyleAlpha:
		default:
			return clikit.Usagef("-style must be mask, ink, overlay, or alpha, got %q", style)
		}

		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0.1 || strength > 20.0 {
			return clikit.Usagef("-strength must be between 0.1 and 20.0, got %v", strength)
		}
		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0.0 || threshold > 1.0 {
			return clikit.Usagef("-threshold must be between 0 and 1, got %v", threshold)
		}
		if math.IsNaN(sigma) || math.IsInf(sigma, 0) || sigma < 0.3 || sigma > 8.0 {
			return clikit.Usagef("-sigma must be between 0.3 and 8.0, got %v", sigma)
		}
		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0.0 || mix > 1.0 {
			return clikit.Usagef("-mix must be between 0 and 1, got %v", mix)
		}
		if !tedgValidHexColor(edgeColor) {
			return clikit.Usagef("-edge-color must be a #RRGGBB hex color, got %q", edgeColor)
		}
		if !tedgValidHexColor(bgColor) {
			return clikit.Usagef("-bg-color must be a #RRGGBB hex color, got %q", bgColor)
		}

		opts := mediatexfoam.DefaultTexEdgeOptions()
		opts.Method = methodNorm
		opts.Style = styleNorm
		opts.Strength = strength
		opts.Threshold = threshold
		opts.Sigma = sigma
		opts.ColorEdges = colorEdges
		opts.Wrap = wrap
		opts.Invert = invert
		opts.Mix = mix
		opts.EdgeColor = strings.TrimSpace(edgeColor)
		opts.BgColor = strings.TrimSpace(bgColor)

		report, err := mediatexfoam.ApplyTexEdgeFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tedgResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texedge"},
			TexEdgeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, method=%s, style=%s, edgePixels=%.4f, mean=%.4f, peak=%.4f)\n",
				report.Output, report.Width, report.Height, report.Method, report.Style,
				report.EdgePixelFraction, report.MeanStrength, report.PeakStrength)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tedgValidHexColor(spec string) bool {
	hexStr := strings.TrimPrefix(strings.TrimSpace(spec), "#")
	if len(hexStr) != 6 {
		return false
	}
	_, err := strconv.ParseUint(hexStr, 16, 32)
	return err == nil
}
