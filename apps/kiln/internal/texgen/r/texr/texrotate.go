package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexrotateCommand = &clikit.Command{
	Name:    "texrotate",
	Summary: "Rotate a texture by an arbitrary angle with filtering, seamless wrap or expanded canvas, and normal vector rotation",
	Define:  trotDefine,
}

type trotResult struct {
	clikit.Result
	mediatexsandstone.TexRotateReport
}

func trotDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath    string
		outPath   string
		angle     float64
		filter    string
		border    string
		expand    bool
		pivotX    float64
		pivotY    float64
		normalMap bool
		directX   bool
		asJSON    bool
	)
	fs.StringVar(&inPath, "in", "", "input image `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.Float64Var(&angle, "angle", 0, "clockwise rotation `degrees`")
	fs.StringVar(&filter, "filter", mediatexsandstone.TexRotateFilterBilinear, "resampling `filter` (nearest, bilinear or bicubic)")
	fs.StringVar(&border, "border", mediatexsandstone.TexRotateBorderTransparent, "out-of-bounds `border` mode (transparent, clamp or wrap)")
	fs.BoolVar(&expand, "expand", false, "expand output canvas to the rotated bounding box")
	fs.Float64Var(&pivotX, "pivot-x", 0.5, "normalized horizontal rotation `pivot` in [0..1]")
	fs.Float64Var(&pivotY, "pivot-y", 0.5, "normalized vertical rotation `pivot` in [0..1]")
	fs.BoolVar(&normalMap, "normal-map", false, "rotate tangent-space normal XY vectors and renormalize")
	fs.BoolVar(&directX, "directx", false, "use DirectX (+Y down) green channel convention with -normal-map")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texrotate takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texrotate needs -in for the input file")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texrotate needs -out for the output file")
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		normFilter, err := mediatexsandstone.ParseTexRotateFilter(filter)
		if err != nil {
			return clikit.Usagef("-filter must be nearest, bilinear, or bicubic, got %q", filter)
		}
		normBorder, err := mediatexsandstone.ParseTexRotateBorder(border)
		if err != nil {
			return clikit.Usagef("-border must be transparent, clamp, or wrap, got %q", border)
		}
		if math.IsNaN(pivotX) || math.IsInf(pivotX, 0) || pivotX < 0 || pivotX > 1 {
			return clikit.Usagef("-pivot-x must be in [0, 1], got %v", pivotX)
		}
		if math.IsNaN(pivotY) || math.IsInf(pivotY, 0) || pivotY < 0 || pivotY > 1 {
			return clikit.Usagef("-pivot-y must be in [0, 1], got %v", pivotY)
		}

		opts := mediatexsandstone.DefaultTexRotateOptions()
		opts.Angle = angle
		opts.Filter = normFilter
		opts.Border = normBorder
		opts.Expand = expand
		opts.PivotX = pivotX
		opts.PivotY = pivotY
		opts.NormalMap = normalMap
		opts.DirectX = directX

		report, err := mediatexsandstone.TexRotateFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := trotResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texrotate"},
			TexRotateReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, angle=%.2fdeg, filter=%s, border=%s, expand=%t, normalMap=%t)\n",
				report.Output, report.SrcWidth, report.SrcHeight, report.OutWidth, report.OutHeight,
				report.Angle, report.Filter, report.Border, report.Expand, report.NormalMap)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
