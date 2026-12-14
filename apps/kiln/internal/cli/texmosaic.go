package cli

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texmosaicCommand = &command{
	name:    "texmosaic",
	args:    "<input.png>",
	summary: "Stylize a texture into stained-glass, Voronoi crystal, hexagonal honeycomb, triangular, or diamond mosaic cells",
	define:  tmscDefine,
}

type tmscResult struct {
	result
	media.TexMosaicReport
}

func tmscDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		shape       string
		cellSize    float64
		jitter      float64
		border      float64
		borderColor string
		bevel       float64
		sample      string
		wrap        bool
		mix         float64
		seed        int64
		out         string
		asJSON      bool
	)
	fs.StringVar(&shape, "shape", media.TexMosaicShapeVoronoi, "mosaic cell `shape`: voronoi, hex, triangle, or diamond")
	fs.Float64Var(&cellSize, "cell-size", 16.0, "mosaic cell pitch in `pixels` (3..256)")
	fs.Float64Var(&jitter, "jitter", 0.75, "Voronoi cell seed `jitter` (0..1; 0 is a square grid, 1 is full organic Voronoi)")
	fs.Float64Var(&border, "border", 1.5, "stained-glass leading / grout `width` in pixels (0..16; 0 disables borders)")
	fs.StringVar(&borderColor, "border-color", "#141418", "leading / grout `#RRGGBB` hex color")
	fs.Float64Var(&bevel, "bevel", 0.2, "directional glass-facet shading `strength` across each cell (0..1)")
	fs.StringVar(&sample, "sample", media.TexMosaicSampleAverage, "cell color sampling `mode`: average or center")
	fs.BoolVar(&wrap, "wrap", false, "wrap cells periodically across image edges for seamless tileable textures")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` between original image and mosaic output (0..1)")
	fs.Int64Var(&seed, "seed", 1, "deterministic RNG `seed` for Voronoi jitter")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texmosaic takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texmosaic needs -o for the output file")
		}

		shapeNorm := strings.ToLower(strings.TrimSpace(shape))
		switch shapeNorm {
		case media.TexMosaicShapeVoronoi, media.TexMosaicShapeHex, media.TexMosaicShapeTriangle, media.TexMosaicShapeDiamond:
		default:
			return usagef("-shape must be voronoi, hex, triangle, or diamond, got %q", shape)
		}

		if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize < 3.0 || cellSize > 256.0 {
			return usagef("-cell-size must be between 3 and 256, got %v", cellSize)
		}
		if math.IsNaN(jitter) || math.IsInf(jitter, 0) || jitter < 0.0 || jitter > 1.0 {
			return usagef("-jitter must be between 0 and 1, got %v", jitter)
		}
		if math.IsNaN(border) || math.IsInf(border, 0) || border < 0.0 || border > 16.0 {
			return usagef("-border must be between 0 and 16, got %v", border)
		}
		if !tmscValidHexColor(borderColor) {
			return usagef("-border-color must be a #RRGGBB hex color, got %q", borderColor)
		}
		if math.IsNaN(bevel) || math.IsInf(bevel, 0) || bevel < 0.0 || bevel > 1.0 {
			return usagef("-bevel must be between 0 and 1, got %v", bevel)
		}

		sampleNorm := strings.ToLower(strings.TrimSpace(sample))
		switch sampleNorm {
		case media.TexMosaicSampleAverage, media.TexMosaicSampleCenter:
		default:
			return usagef("-sample must be average or center, got %q", sample)
		}

		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0.0 || mix > 1.0 {
			return usagef("-mix must be between 0 and 1, got %v", mix)
		}

		opts := media.DefaultTexMosaicOptions()
		opts.Shape = shapeNorm
		opts.CellSize = cellSize
		opts.Jitter = jitter
		opts.BorderWidth = border
		opts.BorderColor = strings.TrimSpace(borderColor)
		opts.Bevel = bevel
		opts.SampleMode = sampleNorm
		opts.Wrap = wrap
		opts.Mix = mix
		opts.Seed = seed

		report, err := media.ApplyTexMosaicFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tmscResult{
			result:          result{Version: jsonVersion, Command: "texmosaic"},
			TexMosaicReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, shape=%s, cellSize=%.2f, cells=%d, border=%.4f)\n",
				report.Output, report.Width, report.Height, report.Shape,
				report.CellSize, report.CellCount, report.BorderPixelFraction)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tmscValidHexColor(spec string) bool {
	hexStr := strings.TrimPrefix(strings.TrimSpace(spec), "#")
	if len(hexStr) != 6 {
		return false
	}
	_, err := strconv.ParseUint(hexStr, 16, 32)
	return err == nil
}
