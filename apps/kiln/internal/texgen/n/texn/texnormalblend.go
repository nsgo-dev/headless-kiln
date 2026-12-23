package texn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexnormalblendCommand = &clikit.Command{
	Name:    "texnormalblend",
	Args:    "<base.png> <detail.png>",
	Summary: "Blend base and detail tangent-space normal maps (RNM, Whiteout, UDN, Linear)",
	Define:  tnblDefine,
}

type tnblResult struct {
	clikit.Result
	mediatexpixelscale.TexNormalBlendReport
}

func tnblDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		method         string
		baseStrength   float64
		detailStrength float64
		detailTile     float64
		flipBaseY      bool
		flipDetailY    bool
		flipOutY       bool
		maskPath       string
		out            string
		asJSON         bool
	)
	fs.StringVar(&method, "method", mediatexpixelscale.TexNormalBlendMethodRNM, "blend `method` (rnm, whiteout, udn or linear)")
	fs.Float64Var(&baseStrength, "base-strength", 1.0, "base normal XY slope `strength` (0..4)")
	fs.Float64Var(&detailStrength, "detail-strength", 1.0, "detail normal XY slope `strength` (0..4)")
	fs.Float64Var(&detailTile, "detail-tile", 1.0, "detail UV `tiling` factor (>0)")
	fs.BoolVar(&flipBaseY, "base-directx", false, "read the base normal map as DirectX (-Y, green down) instead of OpenGL (+Y)")
	fs.BoolVar(&flipDetailY, "detail-directx", false, "read the detail normal map as DirectX (-Y, green down) instead of OpenGL (+Y)")
	fs.BoolVar(&flipOutY, "directx", false, "write the output normal map as DirectX (-Y, green down) instead of OpenGL (+Y)")
	fs.StringVar(&maskPath, "mask", "", "optional grayscale mask PNG `file` (0=base only, 1=full detail)")
	fs.StringVar(&out, "o", "", "output normal map PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clikit.Usagef("texnormalblend takes two input normal maps (<base.png> <detail.png>), got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texnormalblend needs -o <output.png>")
		}
		m, err := mediatexpixelscale.ParseTexNormalBlendMethod(method)
		if err != nil {
			return clikit.Usagef("-method: %v", err)
		}
		if err := tnblCheckFlagRange("base-strength", baseStrength, 0.0, 4.0); err != nil {
			return err
		}
		if err := tnblCheckFlagRange("detail-strength", detailStrength, 0.0, 4.0); err != nil {
			return err
		}
		if math.IsNaN(detailTile) || math.IsInf(detailTile, 0) || detailTile <= 0 {
			return clikit.Usagef("-detail-tile must be > 0, got %v", detailTile)
		}

		opts := mediatexpixelscale.DefaultTexNormalBlendOptions()
		opts.Method = m
		opts.BaseStrength = baseStrength
		opts.DetailStrength = detailStrength
		opts.DetailTile = detailTile
		opts.FlipBaseY = flipBaseY
		opts.FlipDetailY = flipDetailY
		opts.FlipOutY = flipOutY
		opts.MaskPath = strings.TrimSpace(maskPath)

		report, err := mediatexpixelscale.BlendTexNormalsFile(args[0], args[1], out, opts)
		if err != nil {
			return err
		}

		doc := tnblResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "texnormalblend"},
			TexNormalBlendReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, method=%s, base=%.2f, detail=%.2f, tile=%.2f, meanZ=%.4f, meanTilt=%.2fdeg)\n",
				report.Output, report.Width, report.Height, report.Method,
				report.BaseStrength, report.DetailStrength, report.DetailTile,
				report.MeanZ, report.MeanTiltDeg)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tnblCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
