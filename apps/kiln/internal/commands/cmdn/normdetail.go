package cmdn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var NormdetailCommand = &clikit.Command{
	Name:    "normdetail",
	Args:    "<base.png> <detail.png>",
	Summary: "Tile and blend a tangent-space micro-detail normal map onto a base normal map",
	Define:  nrmdDefine,
}

type nrmdResult struct {
	clikit.Result
	mediatexpack.NormDetailReport
}

func nrmdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out           string
		modeStr       string
		strength      float64
		scale         float64
		scaleX        float64
		scaleY        float64
		offsetX       float64
		offsetY       float64
		maskPath      string
		directXBase   bool
		directXDetail bool
		directXOut    bool
		asJSON        bool
	)
	fs.StringVar(&out, "o", "", "output combined tangent-space normal map PNG `file` (required)")
	fs.StringVar(&modeStr, "mode", string(mediatexpack.NormDetailRNM), "normal blend `mode` (rnm, whiteout, udn or linear)")
	fs.Float64Var(&strength, "strength", 1.0, "detail normal perturbation `strength` (>= 0)")
	fs.Float64Var(&scale, "scale", 4.0, "uniform detail UV tiling `scale` (> 0)")
	fs.Float64Var(&scaleX, "scale-x", 0, "horizontal detail UV tiling `scale` (> 0; defaults to -scale)")
	fs.Float64Var(&scaleY, "scale-y", 0, "vertical detail UV tiling `scale` (> 0; defaults to -scale)")
	fs.Float64Var(&offsetX, "offset-x", 0, "horizontal detail UV `offset`")
	fs.Float64Var(&offsetY, "offset-y", 0, "vertical detail UV `offset`")
	fs.StringVar(&maskPath, "mask", "", "optional grayscale mask image `file` modulating detail strength")
	fs.BoolVar(&directXBase, "directx-base", false, "flip base normal green channel for DirectX (-Y)")
	fs.BoolVar(&directXDetail, "directx-detail", false, "flip detail normal green channel for DirectX (-Y)")
	fs.BoolVar(&directXOut, "directx-out", false, "flip output normal green channel for DirectX (-Y)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clikit.Usagef("normdetail takes two input images (<base.png> <detail.png>), got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("normdetail needs -o <output.png>")
		}
		mode, err := mediatexpack.ParseNormDetailBlendMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 {
			return clikit.Usagef("-strength must be >= 0, got %v", strength)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be > 0, got %v", scale)
		}

		var scaleXSet, scaleYSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "scale-x":
				scaleXSet = true
			case "scale-y":
				scaleYSet = true
			}
		})
		if scaleXSet {
			if math.IsNaN(scaleX) || math.IsInf(scaleX, 0) || scaleX <= 0 {
				return clikit.Usagef("-scale-x must be > 0, got %v", scaleX)
			}
		} else {
			scaleX = scale
		}
		if scaleYSet {
			if math.IsNaN(scaleY) || math.IsInf(scaleY, 0) || scaleY <= 0 {
				return clikit.Usagef("-scale-y must be > 0, got %v", scaleY)
			}
		} else {
			scaleY = scale
		}
		if math.IsNaN(offsetX) || math.IsInf(offsetX, 0) {
			return clikit.Usagef("-offset-x must be finite, got %v", offsetX)
		}
		if math.IsNaN(offsetY) || math.IsInf(offsetY, 0) {
			return clikit.Usagef("-offset-y must be finite, got %v", offsetY)
		}

		opts := mediatexpack.DefaultNormDetailOptions()
		opts.Mode = mode
		opts.Strength = strength
		opts.StrengthSet = true
		opts.ScaleX = scaleX
		opts.ScaleY = scaleY
		opts.OffsetX = offsetX
		opts.OffsetY = offsetY
		opts.MaskPath = strings.TrimSpace(maskPath)
		opts.DirectXBase = directXBase
		opts.DirectXDetail = directXDetail
		opts.DirectXOut = directXOut

		report, err := mediatexpack.CombineDetailNormalFile(args[0], args[1], out, opts)
		if err != nil {
			return err
		}

		doc := nrmdResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "normdetail"},
			NormDetailReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, strength=%.2f, scale=%.2fx%.2f, meanDev=%.3fdeg)\n",
				report.Output, report.BaseWidth, report.BaseHeight, report.Mode,
				report.Strength, report.ScaleX, report.ScaleY, report.MeanAngularDeviationDeg)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
