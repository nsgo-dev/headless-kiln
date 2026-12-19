package clitexpack

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexfilterCommand = &cliassemble2.Command{
	Name:    "texfilter",
	Args:    "<input.png>",
	Summary: "Post-process and convert PBR texture maps (normal, curvature, AO, seamless, blur, sharpen, roughness, desaturate)",
	Define:  defineTexfilter,
}

type TexfilterResult struct {
	clicore.JSONResult
	Op         string   `json:"op"`
	Input      string   `json:"input"`
	File       string   `json:"file"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	Strength   *float64 `json:"strength,omitempty"`
	Radius     *float64 `json:"radius,omitempty"`
	Wrap       bool     `json:"wrap,omitempty"`
	DirectX    bool     `json:"directx,omitempty"`
	BlendWidth *float64 `json:"blendWidth,omitempty"`
	Amount     *float64 `json:"amount,omitempty"`
}

func defineTexfilter(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		opStr      string
		out        string
		strength   float64
		radius     float64
		wrap       bool
		directX    bool
		blendWidth float64
		amount     float64
		asJSON     bool
	)
	fs.StringVar(&opStr, "op", "", "filter `operation` (required): height-to-normal, normal-to-curvature, normal-invert-y, ao-from-height, seamless-blend, sharpen, blur, roughness-invert or desaturate")
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.Float64Var(&strength, "strength", 0, "effect `strength` (defaults: 2.0 for height-to-normal; 1.0 for normal-to-curvature, ao-from-height and sharpen)")
	fs.Float64Var(&radius, "radius", 0, "filter radius in `pixels` (defaults: 1.0 for normal-to-curvature and sharpen; 2.0 for blur; 8.0 for ao-from-height)")
	fs.BoolVar(&wrap, "wrap", false, "wrap texture coordinates periodically across borders for seamless tiling")
	fs.BoolVar(&directX, "directx", false, "use DirectX (-Y-up) normal map convention instead of OpenGL (+Y-up)")
	fs.Float64Var(&blendWidth, "blend-width", 0.2, "border cross-blend `fraction` for seamless-blend (0.05..0.45)")
	fs.Float64Var(&amount, "amount", 1.0, "desaturation `amount` for desaturate (0..1)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("texfilter takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(opStr) == "" {
			return clicore.Usagef("texfilter needs -op <operation>")
		}
		op, err := mediatexfoam.ParseTexFilterOp(opStr)
		if err != nil {
			return clicore.Usagef("-op: %v", err)
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("texfilter needs -o <out.png>")
		}

		var strengthSet, radiusSet, blendWidthSet, amountSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "strength":
				strengthSet = true
			case "radius":
				radiusSet = true
			case "blend-width":
				blendWidthSet = true
			case "amount":
				amountSet = true
			}
		})

		if strengthSet && (math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0) {
			return clicore.Usagef("-strength must be >= 0, got %v", strength)
		}
		if radiusSet && (math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0) {
			return clicore.Usagef("-radius must be >= 0, got %v", radius)
		}
		if blendWidthSet && (math.IsNaN(blendWidth) || math.IsInf(blendWidth, 0) || blendWidth < 0.05 || blendWidth > 0.45) {
			return clicore.Usagef("-blend-width must be between 0.05 and 0.45, got %v", blendWidth)
		}
		if amountSet && (math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 || amount > 1) {
			return clicore.Usagef("-amount must be between 0 and 1, got %v", amount)
		}

		img, err := DecodeTextureImage(args[0])
		if err != nil {
			return err
		}

		opts := mediatexfoam.TexFilterOptions{
			Op:            op,
			Strength:      strength,
			StrengthSet:   strengthSet,
			Radius:        radius,
			RadiusSet:     radiusSet,
			Wrap:          wrap,
			DirectX:       directX,
			BlendWidth:    blendWidth,
			BlendWidthSet: blendWidthSet,
			Amount:        amount,
			AmountSet:     amountSet,
		}
		resultImg, err := mediatexfoam.FilterTexture(img, opts)
		if err != nil {
			return err
		}

		if err := climesh.WritePNGFile(out, resultImg); err != nil {
			return err
		}

		doc := TexfilterResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texfilter"},
			Op:         string(op),
			Input:      args[0],
			File:       out,
			Width:      resultImg.Bounds().Dx(),
			Height:     resultImg.Bounds().Dy(),
			Wrap:       wrap,
			DirectX:    directX,
		}
		if strengthSet {
			v := strength
			doc.Strength = &v
		}
		if radiusSet {
			v := radius
			doc.Radius = &v
		}
		if blendWidthSet {
			v := blendWidth
			doc.BlendWidth = &v
		}
		if amountSet {
			v := amount
			doc.Amount = &v
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %s)\n", out, doc.Width, doc.Height, doc.Op)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
