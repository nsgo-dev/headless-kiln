package texv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexvoronoiCommand = &clikit.Command{
	Name:    "texvoronoi",
	Summary: "Generate 2D-seamless procedural Voronoi and cellular textures modeled after Blender's Voronoi Texture node",
	Define:  tvorDefine,
}

type tvorResult struct {
	clikit.Result
	mediatexwear.TexVoronoiReport
}

func tvorDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		featureStr string
		metricStr  string
		exponent   float64
		size       int
		width      int
		height     int
		scale      int
		randomness float64
		smoothness float64
		seed       int64
		invert     bool
		octaves    int
		normalize  bool
		colorA     string
		colorB     string
		out        string
		asJSON     bool
	)

	fs.StringVar(&featureStr, "feature", string(mediatexwear.DefaultTexVoronoiFeature), "Voronoi `feature` ("+strings.Join(mediatexwear.ListTexVoronoiFeatures(), ", ")+")")
	fs.StringVar(&metricStr, "metric", string(mediatexwear.DefaultTexVoronoiMetric), "distance `metric` ("+strings.Join(mediatexwear.ListTexVoronoiMetrics(), ", ")+")")
	fs.Float64Var(&exponent, "exponent", mediatexwear.DefaultTexVoronoiExponent, fmt.Sprintf("Minkowski distance `exponent` (%g..%g)", mediatexwear.MinTexVoronoiExponent, mediatexwear.MaxTexVoronoiExponent))
	fs.IntVar(&size, "size", mediatexwear.DefaultTexVoronoiSize, fmt.Sprintf("square texture `pixels` (%d..%d) when -width or -height is unset", mediatexwear.MinTexVoronoiDim, mediatexwear.MaxTexVoronoiDim))
	fs.IntVar(&width, "width", 0, fmt.Sprintf("output texture `width` in pixels (%d..%d; defaults to -size)", mediatexwear.MinTexVoronoiDim, mediatexwear.MaxTexVoronoiDim))
	fs.IntVar(&height, "height", 0, fmt.Sprintf("output texture `height` in pixels (%d..%d; defaults to -size)", mediatexwear.MinTexVoronoiDim, mediatexwear.MaxTexVoronoiDim))
	fs.IntVar(&scale, "scale", mediatexwear.DefaultTexVoronoiScale, fmt.Sprintf("integer periodic cell grid `frequency` (%d..%d)", mediatexwear.MinTexVoronoiScale, mediatexwear.MaxTexVoronoiScale))
	fs.Float64Var(&randomness, "randomness", mediatexwear.DefaultTexVoronoiRandomness, fmt.Sprintf("cell point jitter `amount` (%g..%g)", mediatexwear.MinTexVoronoiRandomness, mediatexwear.MaxTexVoronoiRandomness))
	fs.Float64Var(&smoothness, "smoothness", mediatexwear.DefaultTexVoronoiSmoothness, fmt.Sprintf("polynomial smoothing `radius` for smooth-f1 (%g..%g)", mediatexwear.MinTexVoronoiSmoothness, mediatexwear.MaxTexVoronoiSmoothness))
	fs.Int64Var(&seed, "seed", mediatexwear.DefaultTexVoronoiSeed, "deterministic integer `seed`")
	fs.BoolVar(&invert, "invert", false, "invert output values (1 - v)")
	fs.IntVar(&octaves, "octaves", mediatexwear.DefaultTexVoronoiOctaves, fmt.Sprintf("fBm `octaves` (%d..%d) for scalar features: each adds the feature at twice the cell frequency and half the weight", mediatexwear.MinTexVoronoiOctaves, mediatexwear.MaxTexVoronoiOctaves))
	fs.BoolVar(&normalize, "normalize", false, "stretch a scalar feature's values to the full range before -invert and the -color-a to -color-b tint")
	fs.StringVar(&colorA, "color-a", mediatexwear.DefaultTexVoronoiColorA, "low-value `#RRGGBB` hex tint for grayscale modes")
	fs.StringVar(&colorB, "color-b", mediatexwear.DefaultTexVoronoiColorB, "high-value `#RRGGBB` hex tint for grayscale modes")
	fs.StringVar(&out, "o", "", "output Voronoi PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex voronoi takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex voronoi requires -o <output.png>")
		}
		feature, err := mediatexwear.ParseTexVoronoiFeature(featureStr)
		if err != nil {
			return clikit.Usagef("-feature: %v", err)
		}
		metric, err := mediatexwear.ParseTexVoronoiMetric(metricStr)
		if err != nil {
			return clikit.Usagef("-metric: %v", err)
		}

		widthSet, heightSet := false, false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "height":
				heightSet = true
			}
		})
		if err := tvorCheckIntRange("size", size, mediatexwear.MinTexVoronoiDim, mediatexwear.MaxTexVoronoiDim); err != nil {
			return err
		}
		w := size
		if widthSet {
			if err := tvorCheckIntRange("width", width, mediatexwear.MinTexVoronoiDim, mediatexwear.MaxTexVoronoiDim); err != nil {
				return err
			}
			w = width
		}
		h := size
		if heightSet {
			if err := tvorCheckIntRange("height", height, mediatexwear.MinTexVoronoiDim, mediatexwear.MaxTexVoronoiDim); err != nil {
				return err
			}
			h = height
		}
		if err := tvorCheckIntRange("scale", scale, mediatexwear.MinTexVoronoiScale, mediatexwear.MaxTexVoronoiScale); err != nil {
			return err
		}
		if err := tvorCheckIntRange("octaves", octaves, mediatexwear.MinTexVoronoiOctaves, mediatexwear.MaxTexVoronoiOctaves); err != nil {
			return err
		}
		if err := tvorCheckFloatRange("randomness", randomness, mediatexwear.MinTexVoronoiRandomness, mediatexwear.MaxTexVoronoiRandomness); err != nil {
			return err
		}
		if err := tvorCheckFloatRange("smoothness", smoothness, mediatexwear.MinTexVoronoiSmoothness, mediatexwear.MaxTexVoronoiSmoothness); err != nil {
			return err
		}
		if err := tvorCheckFloatRange("exponent", exponent, mediatexwear.MinTexVoronoiExponent, mediatexwear.MaxTexVoronoiExponent); err != nil {
			return err
		}

		opts := mediatexwear.TexVoronoiOptions{
			Feature:    feature,
			Metric:     metric,
			Width:      w,
			Height:     h,
			Scale:      scale,
			Randomness: randomness,
			Smoothness: smoothness,
			Exponent:   exponent,
			Seed:       seed,
			Invert:     invert,
			Octaves:    octaves,
			Normalize:  normalize,
			ColorA:     colorA,
			ColorB:     colorB,
		}

		report, err := mediatexwear.GenerateTexVoronoiFile(out, opts)
		if err != nil {
			return err
		}

		doc := tvorResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texvoronoi"},
			TexVoronoiReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, feature=%s, metric=%s, scale=%d, seam=%.4f/%.4f)\n",
				report.Output, report.Width, report.Height, report.Feature, report.Metric, report.Scale,
				report.HorizSeamMAE, report.VertSeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tvorCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tvorCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
