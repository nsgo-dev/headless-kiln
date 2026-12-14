package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texcurvesCommand = &command{
	name:    "texcurves",
	args:    "<input.png>",
	summary: "Apply RGB tone curves and split-channel color grading to a texture",
	define:  tcrvCurvesDefine,
}

type tcrvCurvesResult struct {
	result
	media.TexCurvesReport
}

func tcrvCurvesDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		preset string
		points string
		red    string
		green  string
		blue   string
		mix    float64
		out    string
		asJSON bool
	)
	fs.StringVar(&preset, "preset", "", "tone-curve `preset`: custom, s-curve, filmic, faded-film, cross-process, noir, or solarize (default s-curve, or custom when points are given)")
	fs.StringVar(&points, "points", "", "master RGB curve control `points` as \"x0:y0,x1:y1,...\" with strictly increasing x in [0,1] and y in [0,1]")
	fs.StringVar(&red, "r", "", "red channel control `points` as \"x0:y0,x1:y1,...\" applied on top of the master curve")
	fs.StringVar(&green, "g", "", "green channel control `points` as \"x0:y0,x1:y1,...\" applied on top of the master curve")
	fs.StringVar(&blue, "b", "", "blue channel control `points` as \"x0:y0,x1:y1,...\" applied on top of the master curve")
	fs.Float64Var(&mix, "mix", 1.0, "blend `factor` with the original image (0..1)")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texcurves takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texcurves needs -o for the output file")
		}
		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0.0 || mix > 1.0 {
			return usagef("-mix must be between 0 and 1, got %v", mix)
		}

		opts := media.TexCurvesOptions{
			Preset:      strings.TrimSpace(preset),
			Points:      strings.TrimSpace(points),
			RedPoints:   strings.TrimSpace(red),
			GreenPoints: strings.TrimSpace(green),
			BluePoints:  strings.TrimSpace(blue),
			Mix:         mix,
			MixSet:      true,
		}
		if err := media.ValidateTexCurvesOptions(opts); err != nil {
			return usagef("%v", err)
		}

		report, err := media.ApplyTexCurvesFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tcrvCurvesResult{
			result:          result{Version: jsonVersion, Command: "texcurves"},
			TexCurvesReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, preset=%s, points=%d, luma=%.4f->%.4f, contrast=%.4f->%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.MasterPoints,
				report.MeanLumaBefore, report.MeanLumaAfter, report.ContrastBefore, report.ContrastAfter)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
