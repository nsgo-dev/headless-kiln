package texo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var Texoutline2dCommand = &clikit.Command{
	Name:    "texoutline2d",
	Summary: "Generate pixel-perfect (4-way/8-way), smooth Euclidean round, or inner-rim stroke outlines for transparent 2D sprites",
	Define:  to2dDefine,
}

type to2dResult struct {
	clikit.Result
	mediatexpixelscale.TexOutline2DReport
}

func to2dDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexpixelscale.DefaultTexOutline2DOptions()
	var (
		inPath         string
		outPath        string
		modeStr        string
		thickness      float64
		colorHex       string
		alphaThreshold int
		feather        float64
		expand         bool
		outlineOnly    bool
		asJSON         bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&modeStr, "mode", defaults.Mode, "outline `mode`: round (smooth Euclidean SDF), pixel4 (4-connected Manhattan), pixel8 (8-connected Chebyshev), or inner (interior rim)")
	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "outline stroke width in `pixels` (>0)")
	fs.StringVar(&colorHex, "color", defaults.Color, "outline stroke hex `color` (#RRGGBB or #RRGGBBAA)")
	fs.IntVar(&alphaThreshold, "alpha-threshold", defaults.AlphaThreshold, "alpha `cutoff` in [1..255] defining the sprite silhouette")
	fs.Float64Var(&feather, "feather", defaults.Feather, "anti-aliasing softness in `pixels` in [0..8] for round mode (0 is hard edge)")
	fs.BoolVar(&expand, "expand", defaults.Expand, "expand output canvas by ceil(thickness+feather) on all four sides to avoid clipping outer strokes")
	fs.BoolVar(&outlineOnly, "outline-only", defaults.OutlineOnly, "output only the stroke ring without the original sprite interior")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texoutline2d takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texoutline2d requires -in <input-image>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texoutline2d requires -out <output.png>")
		}
		mode, err := mediatexpixelscale.ParseTexOutline2DMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clikit.Usagef("-thickness must be > 0, got %v", thickness)
		}
		if _, _, err := mediatexpixelscale.ParseTexOutline2DColor(colorHex); err != nil {
			return clikit.Usagef("-color: %v", err)
		}
		if alphaThreshold < 1 || alphaThreshold > 255 {
			return clikit.Usagef("-alpha-threshold must be between 1 and 255, got %d", alphaThreshold)
		}
		if math.IsNaN(feather) || math.IsInf(feather, 0) || feather < 0 || feather > 8 {
			return clikit.Usagef("-feather must be between 0 and 8, got %v", feather)
		}

		opts := mediatexpixelscale.DefaultTexOutline2DOptions()
		opts.Mode = mode
		opts.Thickness = thickness
		opts.Color = colorHex
		opts.AlphaThreshold = alphaThreshold
		opts.Feather = feather
		opts.Expand = expand
		opts.OutlineOnly = outlineOnly

		report, err := mediatexpixelscale.TexOutline2DFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := to2dResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texoutline2d"},
			TexOutline2DReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, mode=%s, thickness=%g, color=%s, outlinePixels=%d)\n",
				report.Output, report.SrcWidth, report.SrcHeight, report.OutWidth, report.OutHeight,
				report.Mode, report.Thickness, report.Color, report.OutlinePixels)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
