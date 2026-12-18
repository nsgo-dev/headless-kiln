package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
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
		ktx2Path    string
		roughNormal string
		channel     string
		smoothness  bool
		strength    float64
		asJSON      bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for generated mipmap PNG levels (required without -o)")
	fs.StringVar(&ktx2Path, "o", "", "output .ktx2 `file` holding the whole chain as Basis Universal UASTC, linear unless -srgb applies; needs the full chain (default -min-size and -max-levels)")
	fs.StringVar(&filter, "filter", defaults.Filter, "downsampling `filter`: box, bilinear, or lanczos")
	fs.BoolVar(&srgb, "srgb", defaults.SRGB, "convert RGB from sRGB to linear light before downsampling and back to sRGB (ignored with -normal-map)")
	fs.BoolVar(&normalMap, "normal-map", defaults.NormalMap, "treat input as tangent-space normal map and renormalize each mip pixel to unit length")
	fs.Float64Var(&alphaCutout, "alpha-cutout", defaults.AlphaCutout, "preserve alpha-test coverage fraction at this `threshold` in [0, 1] (0 disables)")
	fs.BoolVar(&wrap, "wrap", defaults.Wrap, "wrap coordinates toroidally at texture borders for tileable textures")
	fs.IntVar(&minSize, "min-size", defaults.MinSize, "stop once both width and height are <= `pixels` (>= 1)")
	fs.IntVar(&maxLevels, "max-levels", defaults.MaxLevels, "maximum number of mip `levels` to generate (0 = full chain)")
	fs.StringVar(&prefix, "prefix", defaults.Prefix, "filename `prefix` for output levels (<prefix>0.png, <prefix>1.png, ...)")
	fs.StringVar(&roughNormal, "roughness-from-normal", "", "tangent-space normal map `file` whose variance over each texel's footprint raises the roughness of every level after the first (Toksvig variance added to GGX alpha squared), so shiny normal-mapped surfaces stop shimmering at a distance; the input is filtered as linear data and its OpenGL or DirectX green convention gives the same result")
	fs.StringVar(&channel, "channel", "g", "`channel` holding roughness with -roughness-from-normal: r, g (glTF metallic-roughness and ORM), b or a")
	fs.BoolVar(&smoothness, "smoothness", false, "with -roughness-from-normal, the channel holds smoothness (1 - roughness), as Unity mask maps do")
	fs.Float64Var(&strength, "strength", 1, "with -roughness-from-normal, scale of the variance added to alpha squared (`k`, >= 0)")
	fs.StringVar(&stripPath, "strip", "", "optional output PNG `file` packing all mip levels side-by-side horizontally")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texmip takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texmip requires -in <image>")
		}
		if strings.TrimSpace(outDir) == "" && strings.TrimSpace(ktx2Path) == "" {
			return usagef("texmip requires -out-dir <dir> or -o <file.ktx2>")
		}
		if ktx2Path != "" && !strings.EqualFold(filepath.Ext(ktx2Path), ".ktx2") {
			return usagef("-o writes a .ktx2 mip chain, got %q; PNG levels go to -out-dir", ktx2Path)
		}
		ch := strings.Index("rgba", strings.ToLower(strings.TrimSpace(channel)))
		if len(strings.TrimSpace(channel)) != 1 || ch < 0 {
			return usagef("-channel must be r, g, b or a, got %q", channel)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 {
			return usagef("-strength must be a number >= 0, got %v", strength)
		}
		if roughNormal != "" && normalMap {
			return usagef("-roughness-from-normal takes the roughness map as -in, not a normal map")
		}
		if roughNormal != "" && ch == 3 && alphaCutout > 0 {
			return usagef("-alpha-cutout and -channel a both rewrite alpha")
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
			KTX2Path:    ktx2Path,

			RoughnessFromNormal: roughNormal,
			Roughness:           media.SpecularAAOptions{Channel: ch, Smoothness: smoothness, Strength: strength},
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
			dest, extra := report.OutDir, ""
			if report.Strip != "" {
				extra = ", strip=" + report.Strip
			}
			switch {
			case report.KTX2 != "" && dest == "":
				dest = report.KTX2
			case report.KTX2 != "":
				extra += ", ktx2=" + report.KTX2
			}
			fmt.Fprintf(w, "generated %d mip levels from %dx%d (filter=%s, srgb=%t, normalMap=%t) -> %s%s\n",
				report.LevelCount, report.SrcWidth, report.SrcHeight, report.Filter, report.SRGB, report.NormalMap, dest, extra)
			if report.RoughnessFromNormal != "" {
				fmt.Fprintf(w, "roughness (%s) raised from %s:", report.RoughnessChannel, report.RoughnessFromNormal)
				for _, l := range report.Levels[1:] {
					fmt.Fprintf(w, " L%d +%.3f", l.Level, l.RoughnessRaise)
				}
				fmt.Fprintln(w)
			}
		})
	}
}
