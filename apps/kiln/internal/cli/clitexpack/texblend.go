package clitexpack

import (
	"flag"
	"fmt"
	"image"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var TexblendCommand = &cliassemble2.Command{
	Name:    "texblend",
	Args:    "<base.png> <layer.png>",
	Summary: "Composite two textures with Blender Mix modes or Reoriented Normal Mapping (RNM)",
	Define:  defineTexBlend,
}

type TexblendResult struct {
	clicore.JSONResult
	mediasprite.TexBlendReport
}

func defineTexBlend(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr   string
		factor    float64
		maskPath  string
		tileLayer float64
		directX   bool
		out       string
		asJSON    bool
	)

	fs.StringVar(&modeStr, "mode", string(mediasprite.TexBlendMix), "blend `mode`: mix, multiply, screen, overlay, soft-light, add, subtract, darken, lighten or normal-rnm (for strengths, offsets or mixed OpenGL and DirectX maps use kiln texnormalblend)")
	fs.Float64Var(&factor, "mix", 1.0, "global blend `strength` in [0, 1]")
	fs.StringVar(&maskPath, "mask", "", "optional grayscale PNG `mask` modulating per-pixel blend factor")
	fs.Float64Var(&tileLayer, "tile-layer", 1.0, "repeat tiling `factor` for the layer texture (> 0)")
	fs.BoolVar(&directX, "directx", false, "treat normal maps as DirectX (-Y-up) in normal-rnm mode")
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clicore.Usagef("texblend takes two input images (<base.png> <layer.png>), got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("texblend needs -o <output.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o %q must end in .png", out)
		}
		mode, err := mediasprite.ParseTexBlendMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0 || factor > 1 {
			return clicore.Usagef("-mix must be between 0 and 1, got %v", factor)
		}
		if math.IsNaN(tileLayer) || math.IsInf(tileLayer, 0) || tileLayer <= 0 {
			return clicore.Usagef("-tile-layer must be > 0, got %v", tileLayer)
		}

		baseImg, err := DecodeTextureImage(args[0])
		if err != nil {
			return err
		}
		layerImg, err := DecodeTextureImage(args[1])
		if err != nil {
			return err
		}

		var maskImg image.Image
		if strings.TrimSpace(maskPath) != "" {
			maskImg, err = DecodeTextureImage(maskPath)
			if err != nil {
				return err
			}
		}

		opts := mediasprite.TexBlendOptions{
			Mode:         mode,
			Factor:       factor,
			FactorSet:    true,
			TileLayer:    tileLayer,
			TileLayerSet: true,
			DirectX:      directX,
			Mask:         maskImg,
		}
		blended, rep, err := mediasprite.BlendTextures(baseImg, layerImg, opts)
		if err != nil {
			return err
		}
		if err := climesh.WritePNGFile(out, blended); err != nil {
			return err
		}
		rep.Output = out

		doc := TexblendResult{
			JSONResult:     clicore.JSONResult{Version: clicore.JsonVersion, Command: "texblend"},
			TexBlendReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, factor=%.2f, tile=%.2f)\n",
				out, rep.Width, rep.Height, rep.Mode, rep.Factor, rep.TileLayer)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
