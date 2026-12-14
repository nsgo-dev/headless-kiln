package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texcubemapCommand = &command{
	name:    "texcubemap",
	summary: "Convert between 2:1 equirectangular skyboxes and 6-face cubemaps (horizontal cross, vertical cross, strip, or face PNGs)",
	define:  tcbmDefine,
}

type tcbmResult struct {
	result
	media.TexCubemapReport
}

func tcbmDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := media.DefaultTexCubemapOptions()
	var (
		inPath   string
		outPath  string
		outDir   string
		layout   string
		faceSize int
		filter   string
		yaw      float64
		prefix   string
		asJSON   bool
	)

	fs.StringVar(&inPath, "in", "", "input equirectangular or cubemap image `file` (required)")
	fs.StringVar(&outPath, "out", "", "output PNG `file` (required for hcross, vcross, strip, equirect)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for 6 face PNGs (required for faces)")
	fs.StringVar(&layout, "layout", defaults.Layout, "output `layout`: hcross, vcross, strip, faces, or equirect")
	fs.IntVar(&faceSize, "face-size", defaults.FaceSize, fmt.Sprintf("cubemap face `pixels` (0 = auto, or %d..%d)", media.MinTexCubemapFaceSize, media.MaxTexCubemapFaceSize))
	fs.StringVar(&filter, "filter", defaults.Filter, "resampling `filter`: nearest or bilinear")
	fs.Float64Var(&yaw, "yaw", defaults.RotateYaw, "horizontal skybox rotation in `degrees`")
	fs.StringVar(&prefix, "prefix", defaults.Prefix, "filename `prefix` for faces layout (<prefix>_px.png, ...)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texcubemap takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texcubemap requires -in <image.png>")
		}
		normLayout, err := media.ParseTexCubemapLayout(layout)
		if err != nil {
			return usagef("-layout: %v", err)
		}
		normFilter, err := media.ParseTexCubemapFilter(filter)
		if err != nil {
			return usagef("-filter: %v", err)
		}
		if faceSize != 0 && (faceSize < media.MinTexCubemapFaceSize || faceSize > media.MaxTexCubemapFaceSize) {
			return usagef("-face-size must be 0 or in %d..%d, got %d", media.MinTexCubemapFaceSize, media.MaxTexCubemapFaceSize, faceSize)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) {
			return usagef("-yaw must be finite, got %v", yaw)
		}
		if strings.ContainsAny(prefix, `/\`) {
			return usagef("-prefix must not contain path separators, got %q", prefix)
		}

		dst := outPath
		if normLayout == media.TexCubemapLayoutFaces {
			if strings.TrimSpace(outDir) == "" {
				return usagef("texcubemap -layout faces requires -out-dir <directory>")
			}
			dst = outDir
		} else {
			if strings.TrimSpace(outPath) == "" {
				return usagef("texcubemap -layout %s requires -out <output.png>", normLayout)
			}
		}

		opts := media.TexCubemapOptions{
			Layout:    normLayout,
			FaceSize:  faceSize,
			Filter:    normFilter,
			RotateYaw: yaw,
			Prefix:    prefix,
		}

		report, err := media.TexCubemapFile(inPath, dst, opts)
		if err != nil {
			return err
		}

		doc := tcbmResult{
			result:           result{Version: jsonVersion, Command: "texcubemap"},
			TexCubemapReport: report,
		}
		if !asJSON {
			target := report.Output
			if report.Layout == media.TexCubemapLayoutFaces {
				target = report.OutDir
			}
			fmt.Fprintf(a.stdout, "%s (%dx%d -> %dx%d, layout=%s, face=%d, filter=%s, yaw=%g)\n",
				target, report.SrcWidth, report.SrcHeight,
				report.OutWidth, report.OutHeight,
				report.Layout, report.FaceSize, report.Filter, report.Yaw)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
