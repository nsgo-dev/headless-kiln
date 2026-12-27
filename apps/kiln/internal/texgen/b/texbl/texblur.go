package texbl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexblurCommand = &clikit.Command{
	Name:    "texblur",
	Args:    "<input-image>",
	Summary: "Blur or sharpen textures and split coarse from fine detail: Gaussian, box, bilateral, directional, zoom or spin blurs, unsharp or Laplacian sharpening, and high-pass detail maps of colour or normal maps",
	Define:  clikit.OneInput(tblrDefine),
}

type tblrResult struct {
	clikit.Result
	mediatexpack.TexBlurReport
}

func tblrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr       string
		radius        float64
		sigmaColor    float64
		angle         float64
		amount        float64
		threshold     float64
		tile          bool
		preserveAlpha bool
		sigmaSpace    float64
		iterations    int
		samples       int
		strength      float64
		centerX       float64
		centerY       float64
		premultiply   bool
		lumaOnly      bool
		grayscale     bool
		out           string
		asJSON        bool
	)
	fs.StringVar(&modeStr, "mode", string(mediatexpack.TexBlurGaussian), "filter `mode`: gaussian, box, bilateral, directional, zoom (radial towards -center-x,-center-y) or spin (rotational around it) blur; unsharp sharpening, highpass (the 0.5-centred detail layer, for an overlay of fine grain), laplacian (3x3 8-neighbour sharpening) or normal (the detail layer of a tangent-space normal map, its fine bumps without the coarse ones)")
	fs.Float64Var(&radius, "radius", 2.0, "filter radius in `pixels` (0.5..64): the Gaussian sigma of gaussian, unsharp, highpass and normal, the half-width of box and directional, and the bilateral window (twice it without -sigma-space); unused by zoom, spin and laplacian")
	fs.Float64Var(&sigmaColor, "sigma-color", 0.15, "range sigma `value` for bilateral mode (0.01..1.0)")
	fs.Float64Var(&sigmaSpace, "sigma-space", 0, "spatial Gaussian sigma in `pixels` for bilateral mode (0.1..64), making -radius the window's half-width; 0 uses -radius as the sigma")
	fs.Float64Var(&angle, "angle", 0.0, "motion blur direction in `degrees` for directional mode, or the arc of spin mode (0 is 15 there)")
	fs.IntVar(&iterations, "iterations", 1, "`passes` of a blur mode (1..8)")
	fs.IntVar(&samples, "samples", 0, "bilinear `taps` of directional, zoom and spin modes (2..128); 0 takes one per pixel step for directional and 16 for zoom and spin")
	fs.Float64Var(&strength, "strength", 0.15, "zoom blur length as a `fraction` of the distance to the centre (0..1)")
	fs.Float64Var(&centerX, "center-x", 0.5, "normalized horizontal centre `x` of zoom and spin modes")
	fs.Float64Var(&centerY, "center-y", 0.5, "normalized vertical centre `y` of zoom and spin modes")
	fs.BoolVar(&premultiply, "premultiply", false, "filter a blur mode in premultiplied alpha, so transparent pixels do not bleed their colour into opaque ones; with -preserve-alpha=false the alpha is blurred too")
	fs.Float64Var(&amount, "amount", 1.0, "sharpening or detail `strength` for unsharp, highpass, laplacian and normal modes (0..100)")
	fs.Float64Var(&threshold, "threshold", 0.0, "minimum luma detail `threshold` for unsharp, highpass and laplacian modes (0..1)")
	fs.BoolVar(&lumaOnly, "luma-only", false, "sharpen luminance only, keeping each pixel's chroma, in unsharp, highpass and laplacian modes")
	fs.BoolVar(&grayscale, "grayscale", false, "write the result as its luminance, in every mode but normal")
	fs.BoolVar(&tile, "wrap", false, "wrap coordinates toroidally so seamless textures stay tileable across borders")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "keep the original alpha channel unmodified")
	fs.StringVar(&out, "o", "", "output PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texblur takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texblur needs -o <output-image>")
		}
		mode, err := mediatexpack.ParseTexBlurMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tblrCheckFlagRange("radius", radius, 0.5, 64.0); err != nil {
			return err
		}
		if err := tblrCheckFlagRange("sigma-color", sigmaColor, 0.01, 1.0); err != nil {
			return err
		}
		if err := tblrCheckFinite("angle", angle); err != nil {
			return err
		}
		if err := tblrCheckFlagRange("amount", amount, 0.0, mediatexpack.TexBlurMaxAmount); err != nil {
			return err
		}
		if err := tblrCheckFlagRange("threshold", threshold, 0.0, 1.0); err != nil {
			return err
		}

		opts := mediatexpack.DefaultTexBlurOptions()
		opts.Mode = mode
		opts.Radius = radius
		opts.SigmaColor = sigmaColor
		opts.AngleDeg = angle
		opts.Amount = amount
		opts.Threshold = threshold
		opts.Tile = tile
		opts.PreserveAlpha = preserveAlpha
		opts.SigmaSpace = sigmaSpace
		opts.Iterations = iterations
		opts.Samples = samples
		opts.Strength = strength
		opts.StrengthSet = true
		opts.CenterX, opts.CenterY, opts.CenterSet = centerX, centerY, true
		opts.Premultiply = premultiply
		opts.LumaOnly = lumaOnly
		opts.Grayscale = grayscale
		if iterations < 1 {
			return clikit.Usagef("-iterations must be between 1 and %d, got %d", mediatexpack.TexBlurMaxIterations, iterations)
		}
		if err := tblrCheckFlagRange("strength", strength, 0.0, 1.0); err != nil {
			return err
		}
		if err := tblrCheckFinite("center-x", centerX); err != nil {
			return err
		}
		if err := tblrCheckFinite("center-y", centerY); err != nil {
			return err
		}
		if err := mediatexpack.CheckTexBlurOptions(opts); err != nil {
			return clikit.Usagef("%v", err)
		}

		report, err := mediatexpack.BlurTextureFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tblrResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texblur"},
			TexBlurReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, radius=%.2f, tile=%t, luma %.3f->%.3f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Radius, report.Tile,
				report.MeanLumaBefore, report.MeanLumaAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tblrCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tblrCheckFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	return nil
}
