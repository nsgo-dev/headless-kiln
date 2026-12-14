package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texmipCommand = &command{
	name:    "texmip",
	summary: "Generate mipmap chains and preview strips with sRGB-linear filtering, normal renormalization, and alpha-cutout preservation",
	define:  tmipDefine,
}

type tmipResult struct {
	result
	media.TexMipReport
}

func tmipDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := media.DefaultTexMipOptions()
	var (
		inPath      string
		outDir      string
		filter      string
		srgb        bool
		normalMap   bool
		alphaCutout float64
		wrap        bool
		minSize     int
		maxLevels   int
		prefix      string
		stripPath   string
		asJSON      bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for generated mipmap PNG levels (required)")
	fs.StringVar(&filter, "filter", defaults.Filter, "downsampling `filter`: box, bilinear, or lanczos")
	fs.BoolVar(&srgb, "srgb", defaults.SRGB, "convert RGB from sRGB to linear light before downsampling and back to sRGB (ignored with -normal-map)")
	fs.BoolVar(&normalMap, "normal-map", defaults.NormalMap, "treat input as tangent-space normal map and renormalize each mip pixel to unit length")
	fs.Float64Var(&alphaCutout, "alpha-cutout", defaults.AlphaCutout, "preserve alpha-test coverage fraction at this `threshold` in [0, 1] (0 disables)")
	fs.BoolVar(&wrap, "wrap", defaults.Wrap, "wrap coordinates toroidally at texture borders for tileable textures")
	fs.IntVar(&minSize, "min-size", defaults.MinSize, "stop once both width and height are <= `pixels` (>= 1)")
	fs.IntVar(&maxLevels, "max-levels", defaults.MaxLevels, "maximum number of mip `levels` to generate (0 = full chain)")
	fs.StringVar(&prefix, "prefix", defaults.Prefix, "filename `prefix` for output levels (<prefix>0.png, <prefix>1.png, ...)")
	fs.StringVar(&stripPath, "strip", "", "optional output PNG `file` packing all mip levels side-by-side horizontally")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texmip takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texmip requires -in <image>")
		}
		if strings.TrimSpace(outDir) == "" {
			return usagef("texmip requires -out-dir <dir>")
		}

		cleanFilter := strings.ToLower(strings.TrimSpace(filter))
		switch cleanFilter {
		case "box", "bilinear", "lanczos":
		default:
			return usagef("-filter must be box, bilinear, or lanczos, got %q", filter)
		}
		if math.IsNaN(alphaCutout) || math.IsInf(alphaCutout, 0) || alphaCutout < 0 || alphaCutout > 1 {
			return usagef("-alpha-cutout must be between 0 and 1, got %v", alphaCutout)
		}
		if minSize < 1 {
			return usagef("-min-size must be >= 1, got %d", minSize)
		}
		if maxLevels < 0 {
			return usagef("-max-levels must be >= 0, got %d", maxLevels)
		}
		if prefix == "" || strings.ContainsAny(prefix, `/\`) {
			return usagef("-prefix must be a non-empty filename prefix without path separators, got %q", prefix)
		}

		opts := media.TexMipOptions{
			Filter:      cleanFilter,
			SRGB:        srgb,
			NormalMap:   normalMap,
			AlphaCutout: alphaCutout,
			Wrap:        wrap,
			MinSize:     minSize,
			MaxLevels:   maxLevels,
			Prefix:      prefix,
			StripPath:   stripPath,
		}
		report, err := media.TexMipFile(inPath, outDir, opts)
		if err != nil {
			return err
		}

		doc := tmipResult{
			result: result{
				Version:     jsonVersion,
				Command:     "texmip",
				Diagnostics: []diag.Diagnostic{},
			},
			TexMipReport: report,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			extra := ""
			if report.Strip != "" {
				extra = ", strip=" + report.Strip
			}
			fmt.Fprintf(w, "generated %d mip levels from %dx%d (filter=%s, srgb=%t, normalMap=%t) -> %s%s\n",
				report.LevelCount, report.SrcWidth, report.SrcHeight, report.Filter, report.SRGB, report.NormalMap, report.OutDir, extra)
		})
	}
}
