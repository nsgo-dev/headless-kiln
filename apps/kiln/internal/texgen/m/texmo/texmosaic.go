package texmo

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmosaicCommand = &clikit.Command{
	Name:    "texmosaic",
	Args:    "<input.png>",
	Summary: "Stylize a texture into stained-glass, Voronoi crystal, hexagonal honeycomb, triangular, or diamond mosaic cells",
	Define:  clikit.OneInput(tmscDefine),
}

type tmscResult struct {
	clikit.Result
	mediatexnormal2height.TexMosaicReport
}

func tmscDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&shape, "shape", mediatexnormal2height.TexMosaicShapeVoronoi, "mosaic cell `shape`: voronoi, hex, triangle, or diamond")
	fs.Float64Var(&cellSize, "cell-size", 16.0, "mosaic cell pitch in `pixels` (3..256)")
	fs.Float64Var(&jitter, "jitter", 0.75, "Voronoi cell seed `jitter` (0..1; 0 is a square grid, 1 is full organic Voronoi)")
	fs.Float64Var(&border, "border", 1.5, "stained-glass leading / grout `width` in pixels (0..16; 0 disables borders)")
	fs.StringVar(&borderColor, "border-color", "#141418", "leading / grout `#RRGGBB` hex color")
	fs.Float64Var(&bevel, "bevel", 0.2, "directional glass-facet shading `strength` across each cell (0..1)")
	fs.StringVar(&sample, "sample", mediatexnormal2height.TexMosaicSampleAverage, "cell color sampling `mode`: average or center")
	fs.BoolVar(&wrap, "wrap", false, "wrap cells periodically across image edges for seamless tileable textures")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` between original image and mosaic output (0..1)")
	fs.Int64Var(&seed, "seed", 1, "deterministic RNG `seed` for Voronoi jitter")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texmosaic takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texmosaic needs -o for the output file")
		}

		shapeNorm := strings.ToLower(strings.TrimSpace(shape))
		switch shapeNorm {
		case mediatexnormal2height.TexMosaicShapeVoronoi, mediatexnormal2height.TexMosaicShapeHex, mediatexnormal2height.TexMosaicShapeTriangle, mediatexnormal2height.TexMosaicShapeDiamond:
		default:
			return clikit.Usagef("-shape must be voronoi, hex, triangle, or diamond, got %q", shape)
		}

		if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize < 3.0 || cellSize > 256.0 {
			return clikit.Usagef("-cell-size must be between 3 and 256, got %v", cellSize)
		}
		if math.IsNaN(jitter) || math.IsInf(jitter, 0) || jitter < 0.0 || jitter > 1.0 {
			return clikit.Usagef("-jitter must be between 0 and 1, got %v", jitter)
		}
		if math.IsNaN(border) || math.IsInf(border, 0) || border < 0.0 || border > 16.0 {
			return clikit.Usagef("-border must be between 0 and 16, got %v", border)
		}
		if !tmscValidHexColor(borderColor) {
			return clikit.Usagef("-border-color must be a #RRGGBB hex color, got %q", borderColor)
		}
		if math.IsNaN(bevel) || math.IsInf(bevel, 0) || bevel < 0.0 || bevel > 1.0 {
			return clikit.Usagef("-bevel must be between 0 and 1, got %v", bevel)
		}

		sampleNorm := strings.ToLower(strings.TrimSpace(sample))
		switch sampleNorm {
		case mediatexnormal2height.TexMosaicSampleAverage, mediatexnormal2height.TexMosaicSampleCenter:
		default:
			return clikit.Usagef("-sample must be average or center, got %q", sample)
		}

		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0.0 || mix > 1.0 {
			return clikit.Usagef("-mix must be between 0 and 1, got %v", mix)
		}

		opts := mediatexnormal2height.DefaultTexMosaicOptions()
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

		report, err := mediatexnormal2height.ApplyTexMosaicFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tmscResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texmosaic"},
			TexMosaicReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, shape=%s, cellSize=%.2f, cells=%d, border=%.4f)\n",
				report.Output, report.Width, report.Height, report.Shape,
				report.CellSize, report.CellCount, report.BorderPixelFraction)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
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
