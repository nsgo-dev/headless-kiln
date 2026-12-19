package texse

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexseamlessCommand = &clikit.Command{
	Name:    "texseamless",
	Summary: "Convert a texture into a seamlessly tileable game texture using half-offset cross-blend, mirror symmetry, or border feathering",
	Define:  tsmlsDefine,
}

type tsmlsResult struct {
	clikit.Result
	mediatexspecaa.TexSeamlessReport
}

func tsmlsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath     string
		outPath    string
		mode       string
		feather    float64
		sharpness  float64
		highPass   float64
		doubleSize bool
		asJSON     bool
	)
	fs.StringVar(&inPath, "in", "", "input image `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&mode, "mode", "blend", "tiling synthesis `mode`: blend (half-offset cosine cross-blend), mirror (2x2 mirror fold), or edge (border feather)")
	fs.Float64Var(&feather, "feather", 0.25, "blend or border feather width as a `fraction` of texture size in (0, 0.5]")
	fs.Float64Var(&sharpness, "sharpness", 1.0, "mask transition curve `sharpness` (> 0)")
	fs.Float64Var(&highPass, "high-pass", 0.0, "low-frequency lighting equalization (>= 0; 0 disables, 0..1 sets blend strength with auto radius, >1 sets blur radius in pixels)")
	fs.BoolVar(&doubleSize, "double-size", false, "output a 2W x 2H 4-quadrant mirror tile when -mode mirror is selected")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texseamless takes flags only, got unexpected positional argument %q", args[0])
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texseamless needs -in for the input image")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texseamless needs -out for the output file")
		}

		normMode := strings.ToLower(strings.TrimSpace(mode))
		switch normMode {
		case "blend", "mirror", "edge":
		default:
			return clikit.Usagef("-mode must be blend, mirror or edge, got %q", mode)
		}
		if math.IsNaN(feather) || math.IsInf(feather, 0) || feather <= 0 || feather > 0.5 {
			return clikit.Usagef("-feather must be in (0, 0.5], got %v", feather)
		}
		if math.IsNaN(sharpness) || math.IsInf(sharpness, 0) || sharpness <= 0 {
			return clikit.Usagef("-sharpness must be greater than 0, got %v", sharpness)
		}
		if math.IsNaN(highPass) || math.IsInf(highPass, 0) || highPass < 0 {
			return clikit.Usagef("-high-pass must be >= 0, got %v", highPass)
		}

		opts := mediatexspecaa.TexSeamlessOptions{
			Mode:       normMode,
			Feather:    feather,
			Sharpness:  sharpness,
			HighPass:   highPass,
			DoubleSize: doubleSize,
		}
		report, err := mediatexspecaa.TexSeamlessFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tsmlsResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texseamless"},
			TexSeamlessReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, feather=%.3f, sharpness=%.2f, highPass=%.2f, seamError=%.6f->%.6f)\n",
				report.Output, report.Width, report.Height, report.Mode,
				report.Feather, report.Sharpness, report.HighPass,
				report.SeamErrorBefore, report.SeamErrorAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
