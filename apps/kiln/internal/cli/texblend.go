package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediasprite"
	"image"
	"math"
	"strings"
)

var texblendCommand = &command{
	name:    "texblend",
	args:    "<base.png> <layer.png>",
	summary: "Composite two textures with Blender Mix modes or Reoriented Normal Mapping (RNM)",
	define:  defineTexBlend,
}

type texblendResult struct {
	result
	mediasprite.TexBlendReport
}

func defineTexBlend(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr   string
		factor    float64
		maskPath  string
		tileLayer float64
		directX   bool
		out       string
		asJSON    bool
	)

	fs.StringVar(&modeStr, "mode", string(mediasprite.TexBlendMix), "blend `mode`: mix, multiply, screen, overlay, soft-light, add, subtract, darken, lighten or normal-rnm")
	fs.Float64Var(&factor, "factor", 1.0, "global blend `strength` in [0, 1]")
	fs.StringVar(&maskPath, "mask", "", "optional grayscale PNG `mask` modulating per-pixel blend factor")
	fs.Float64Var(&tileLayer, "tile-layer", 1.0, "repeat tiling `factor` for the layer texture (> 0)")
	fs.BoolVar(&directX, "directx", false, "treat normal maps as DirectX (-Y-up) in normal-rnm mode")
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return usagef("texblend takes two input images (<base.png> <layer.png>), got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texblend needs -o <output.png>")
		}
		mode, err := mediasprite.ParseTexBlendMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0 || factor > 1 {
			return usagef("-factor must be between 0 and 1, got %v", factor)
		}
		if math.IsNaN(tileLayer) || math.IsInf(tileLayer, 0) || tileLayer <= 0 {
			return usagef("-tile-layer must be > 0, got %v", tileLayer)
		}

		baseImg, err := decodeTextureImage(args[0])
		if err != nil {
			return err
		}
		layerImg, err := decodeTextureImage(args[1])
		if err != nil {
			return err
		}

		var maskImg image.Image
		if strings.TrimSpace(maskPath) != "" {
			maskImg, err = decodeTextureImage(maskPath)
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
		if err := writePNGFile(out, blended); err != nil {
			return err
		}
		rep.Output = out

		doc := texblendResult{
			result:         result{Version: jsonVersion, Command: "texblend"},
			TexBlendReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, factor=%.2f, tile=%.2f)\n",
				out, rep.Width, rep.Height, rep.Mode, rep.Factor, rep.TileLayer)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
