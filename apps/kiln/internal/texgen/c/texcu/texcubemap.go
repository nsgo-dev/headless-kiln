package texcu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var TexcubemapCommand = &clikit.Command{
	Name:    "texcubemap",
	Summary: "Convert between 2:1 equirectangular skyboxes and 6-face cubemaps (horizontal cross, vertical cross, strip, or face PNGs)",
	Define:  tcbmDefine,
}

type tcbmResult struct {
	clikit.Result
	mediatexdelight.TexCubemapReport
}

func tcbmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexdelight.DefaultTexCubemapOptions()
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
	fs.IntVar(&faceSize, "face-size", defaults.FaceSize, fmt.Sprintf("cubemap face `pixels` (0 = auto, or %d..%d)", mediatexdelight.MinTexCubemapFaceSize, mediatexdelight.MaxTexCubemapFaceSize))
	fs.StringVar(&filter, "filter", defaults.Filter, "resampling `filter`: nearest or bilinear")
	fs.Float64Var(&yaw, "yaw", defaults.RotateYaw, "horizontal skybox rotation in `degrees`")
	fs.StringVar(&prefix, "prefix", defaults.Prefix, "filename `prefix` for faces layout (<prefix>_px.png, ...)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcubemap takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texcubemap requires -in <image.png>")
		}
		normLayout, err := mediatexdelight.ParseTexCubemapLayout(layout)
		if err != nil {
			return clikit.Usagef("-layout: %v", err)
		}
		normFilter, err := mediatexdelight.ParseTexCubemapFilter(filter)
		if err != nil {
			return clikit.Usagef("-filter: %v", err)
		}
		if faceSize != 0 && (faceSize < mediatexdelight.MinTexCubemapFaceSize || faceSize > mediatexdelight.MaxTexCubemapFaceSize) {
			return clikit.Usagef("-face-size must be 0 or in %d..%d, got %d", mediatexdelight.MinTexCubemapFaceSize, mediatexdelight.MaxTexCubemapFaceSize, faceSize)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) {
			return clikit.Usagef("-yaw must be finite, got %v", yaw)
		}
		if strings.ContainsAny(prefix, `/\`) {
			return clikit.Usagef("-prefix must not contain path separators, got %q", prefix)
		}

		dst := outPath
		if normLayout == mediatexdelight.TexCubemapLayoutFaces {
			if strings.TrimSpace(outDir) == "" {
				return clikit.Usagef("texcubemap -layout faces requires -out-dir <directory>")
			}
			dst = outDir
		} else {
			if strings.TrimSpace(outPath) == "" {
				return clikit.Usagef("texcubemap -layout %s requires -out <output.png>", normLayout)
			}
		}

		opts := mediatexdelight.TexCubemapOptions{
			Layout:    normLayout,
			FaceSize:  faceSize,
			Filter:    normFilter,
			RotateYaw: yaw,
			Prefix:    prefix,
		}

		report, err := mediatexdelight.TexCubemapFile(inPath, dst, opts)
		if err != nil {
			return err
		}

		doc := tcbmResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcubemap"},
			TexCubemapReport: report,
		}
		if !asJSON {
			target := report.Output
			if report.Layout == mediatexdelight.TexCubemapLayoutFaces {
				target = report.OutDir
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, layout=%s, face=%d, filter=%s, yaw=%g)\n",
				target, report.SrcWidth, report.SrcHeight,
				report.OutWidth, report.OutHeight,
				report.Layout, report.FaceSize, report.Filter, report.Yaw)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
