package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexroughnessCommand = &clikit.Command{
	Name:    "texroughness",
	Args:    "<input-image>",
	Summary: "Synthesize a physically calibrated PBR roughness or gloss map from an albedo or heightmap texture",
	Define:  clikit.OneInput(trghDefine),
}

type trghResult struct {
	clikit.Result
	mediatexsandstone.TexRoughReport
}

func trghDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		minRough       float64
		maxRough       float64
		invertLuma     bool
		varianceWeight float64
		edgePolish     float64
		radius         int
		contrast       float64
		gamma          float64
		gloss          bool
		tile           bool
		preset         string
		out            string
		asJSON         bool
	)
	fs.StringVar(&preset, "preset", "", "material `preset` whose roughness range and variance weight replace the defaults of -min, -max and -variance-weight: "+strings.Join(mediatexsandstone.ListTexRoughPresets(), ", "))
	fs.Float64Var(&minRough, "min", 0.2, "minimum PBR roughness `value` (0..1)")
	fs.Float64Var(&maxRough, "max", 0.85, "maximum PBR roughness `value` (0..1)")
	fs.BoolVar(&invertLuma, "invert-luma", true, "invert Rec.709 luminance so darker crevices are rougher and brighter highlights are smoother")
	fs.Float64Var(&varianceWeight, "variance-weight", 0.35, "local micro-contrast variance `weight` (0..1)")
	fs.Float64Var(&edgePolish, "edge-polish", -0.15, "Sobel edge roughness `bias` (-1..1; negative polishes worn edges, positive roughens chipped edges)")
	fs.IntVar(&radius, "radius", 2, "local variance window `radius` in pixels (1..32)")
	fs.Float64Var(&contrast, "contrast", 1.0, "roughness signal `contrast` (>0)")
	fs.Float64Var(&gamma, "exponent", 1.0, "`exponent` of the roughness signal (>0; >1 lowers its middle)")
	fs.BoolVar(&gloss, "gloss", false, "output inverted glossiness (1 - roughness) for specular-gloss workflows")
	fs.BoolVar(&tile, "wrap", true, "enable seamless periodic wrapping for tileable game textures")
	fs.StringVar(&out, "o", "", "output 8-bit grayscale RGBA PNG or JPEG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texroughness takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texroughness needs -o for the output file")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if preset != "" {
			pMin, pMax, pVar, ok := mediatexsandstone.TexRoughPresetValues(preset)
			if !ok {
				return clikit.Usagef("-preset must be one of %s, got %q", strings.Join(mediatexsandstone.ListTexRoughPresets(), ", "), preset)
			}
			if !set["min"] {
				minRough = pMin
			}
			if !set["max"] {
				maxRough = pMax
			}
			if !set["variance-weight"] {
				varianceWeight = pVar
			}
		}
		if err := trghCheckFlagRange("min", minRough, 0.0, 1.0); err != nil {
			return err
		}
		if err := trghCheckFlagRange("max", maxRough, 0.0, 1.0); err != nil {
			return err
		}
		if minRough > maxRough {
			return clikit.Usagef("-min (%v) must be <= -max (%v)", minRough, maxRough)
		}
		if err := trghCheckFlagRange("variance-weight", varianceWeight, 0.0, 1.0); err != nil {
			return err
		}
		if err := trghCheckFlagRange("edge-polish", edgePolish, -1.0, 1.0); err != nil {
			return err
		}
		if radius < 1 || radius > 32 {
			return clikit.Usagef("-radius must be between 1 and 32, got %d", radius)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast <= 0.0 {
			return clikit.Usagef("-contrast must be greater than 0, got %v", contrast)
		}
		if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma <= 0.0 {
			return clikit.Usagef("-exponent must be greater than 0, got %v", gamma)
		}

		opts := mediatexsandstone.DefaultTexRoughOptions()
		opts.Min = minRough
		opts.Max = maxRough
		opts.InvertLuma = invertLuma
		opts.VarianceWeight = varianceWeight
		opts.EdgePolish = edgePolish
		opts.Radius = radius
		opts.Contrast = contrast
		opts.Gamma = gamma
		opts.Gloss = gloss
		opts.Tileable = tile
		opts.Preset = preset

		report, err := mediatexsandstone.SynthesizeTexRoughFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := trghResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texroughness"},
			TexRoughReport: report,
		}
		if !asJSON {
			kind := "roughness"
			if report.Gloss {
				kind = "gloss"
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %s=[%.3f..%.3f], mean=%.3f, range=[%.2f..%.2f], tile=%t)\n",
				report.Output, report.Width, report.Height, kind,
				report.MinValue, report.MaxValue, report.MeanValue,
				report.Min, report.Max, report.Tileable)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trghCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
