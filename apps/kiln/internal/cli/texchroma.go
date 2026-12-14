package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texchromaCommand = &command{
	name:    "texchroma",
	args:    "<input-image>",
	summary: "Remove a chroma-key or solid-color backdrop from a sprite or texture with edge feathering and despill",
	define:  tchrDefine,
}

type tchrResult struct {
	result
	media.TexChromaReport
}

func tchrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		key       string
		space     string
		tolerance float64
		softness  float64
		despill   float64
		erode     int
		invert    bool
		out       string
		asJSON    bool
	)
	fs.StringVar(&key, "key", media.TexChromaKeyAuto, "backdrop key `color`: auto (4-corner median), green, blue, magenta, black, white, or #RRGGBB")
	fs.StringVar(&space, "space", media.TexChromaSpaceYCbCr, "color distance `space`: ycbcr (chroma-weighted for shaded screens) or rgb (Euclidean for flat backdrops)")
	fs.Float64Var(&tolerance, "tolerance", 0.15, "key distance `threshold` in [0..1] below which pixels become fully transparent")
	fs.Float64Var(&softness, "softness", 0.10, "smoothstep feather `width` in [0..1] above -tolerance for semi-transparent edges")
	fs.Float64Var(&despill, "despill", 0.75, "edge spill decontamination `strength` in [0..1] to suppress key-color fringe")
	fs.IntVar(&erode, "erode", 0, "alpha matte erosion `radius` in pixels (0..4) to trim stubborn backdrop halos")
	fs.BoolVar(&invert, "invert", false, "keep only the keyed backdrop region as a mask")
	fs.StringVar(&out, "o", "", "output transparent RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texchroma takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texchroma needs -o for the output file")
		}
		if _, err := media.ParseTexChromaKey(key); err != nil {
			return usagef("-key must be auto, green, blue, magenta, black, white, or #RRGGBB, got %q", key)
		}
		sp := strings.ToLower(strings.TrimSpace(space))
		switch sp {
		case media.TexChromaSpaceYCbCr, media.TexChromaSpaceRGB:
		default:
			return usagef("-space must be %q or %q, got %q", media.TexChromaSpaceYCbCr, media.TexChromaSpaceRGB, space)
		}
		if err := tchrCheckFlagRange("tolerance", tolerance, 0.0, 1.0); err != nil {
			return err
		}
		if err := tchrCheckFlagRange("softness", softness, 0.0, 1.0); err != nil {
			return err
		}
		if err := tchrCheckFlagRange("despill", despill, 0.0, 1.0); err != nil {
			return err
		}
		if erode < 0 || erode > 4 {
			return usagef("-erode must be between 0 and 4, got %d", erode)
		}

		opts := media.DefaultTexChromaOptions()
		opts.Key = key
		opts.Space = sp
		opts.Tolerance = tolerance
		opts.Softness = softness
		opts.Despill = despill
		opts.Erode = erode
		opts.Invert = invert

		report, err := media.KeyTexChromaFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tchrResult{
			result:          result{Version: jsonVersion, Command: "texchroma"},
			TexChromaReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, key=%s, space=%s, tolerance=%.2f, softness=%.2f, despill=%.2f, erode=%d, invert=%t, transparent=%.3f, opaque=%.3f, semi=%.3f)\n",
				report.Output, report.Width, report.Height, report.Key, report.Space,
				report.Tolerance, report.Softness, report.Despill, report.Erode, report.Invert,
				report.TransparentFraction, report.OpaqueFraction, report.SemiFraction)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tchrCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
