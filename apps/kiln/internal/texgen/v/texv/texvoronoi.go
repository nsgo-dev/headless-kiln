package texv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexvoronoiCommand = &clikit.Command{
	Name:    "texvoronoi",
	Summary: "Generate 2D-seamless procedural Voronoi and cellular textures modeled after Blender's Voronoi Texture node",
	Define:  tvorDefine,
}

type tvorResult struct {
	clikit.Result
	media.TexVoronoiReport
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
		colorA     string
		colorB     string
		out        string
		asJSON     bool
	)

	fs.StringVar(&featureStr, "feature", string(media.DefaultTexVoronoiFeature), "Voronoi `feature` ("+strings.Join(media.ListTexVoronoiFeatures(), ", ")+")")
	fs.StringVar(&metricStr, "metric", string(media.DefaultTexVoronoiMetric), "distance `metric` ("+strings.Join(media.ListTexVoronoiMetrics(), ", ")+")")
	fs.Float64Var(&exponent, "exponent", media.DefaultTexVoronoiExponent, fmt.Sprintf("Minkowski distance `exponent` (%g..%g)", media.MinTexVoronoiExponent, media.MaxTexVoronoiExponent))
	fs.IntVar(&size, "size", media.DefaultTexVoronoiSize, fmt.Sprintf("square texture `pixels` (%d..%d) when -width or -height is unset", media.MinTexVoronoiDim, media.MaxTexVoronoiDim))
	fs.IntVar(&width, "width", 0, fmt.Sprintf("output texture `width` in pixels (%d..%d; defaults to -size)", media.MinTexVoronoiDim, media.MaxTexVoronoiDim))
	fs.IntVar(&height, "height", 0, fmt.Sprintf("output texture `height` in pixels (%d..%d; defaults to -size)", media.MinTexVoronoiDim, media.MaxTexVoronoiDim))
	fs.IntVar(&scale, "scale", media.DefaultTexVoronoiScale, fmt.Sprintf("integer periodic cell grid `frequency` (%d..%d)", media.MinTexVoronoiScale, media.MaxTexVoronoiScale))
	fs.Float64Var(&randomness, "randomness", media.DefaultTexVoronoiRandomness, fmt.Sprintf("cell point jitter `amount` (%g..%g)", media.MinTexVoronoiRandomness, media.MaxTexVoronoiRandomness))
	fs.Float64Var(&smoothness, "smoothness", media.DefaultTexVoronoiSmoothness, fmt.Sprintf("polynomial smoothing `radius` for smooth-f1 (%g..%g)", media.MinTexVoronoiSmoothness, media.MaxTexVoronoiSmoothness))
	fs.Int64Var(&seed, "seed", media.DefaultTexVoronoiSeed, "deterministic integer `seed`")
	fs.BoolVar(&invert, "invert", false, "invert output values (1 - v)")
	fs.StringVar(&colorA, "color-a", media.DefaultTexVoronoiColorA, "low-value `#RRGGBB` hex tint for grayscale modes")
	fs.StringVar(&colorB, "color-b", media.DefaultTexVoronoiColorB, "high-value `#RRGGBB` hex tint for grayscale modes")
	fs.StringVar(&out, "o", "", "output Voronoi PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texvoronoi takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texvoronoi requires -o <output.png>")
		}
		feature, err := media.ParseTexVoronoiFeature(featureStr)
		if err != nil {
			return clikit.Usagef("-feature: %v", err)
		}
		metric, err := media.ParseTexVoronoiMetric(metricStr)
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
		if err := tvorCheckIntRange("size", size, media.MinTexVoronoiDim, media.MaxTexVoronoiDim); err != nil {
			return err
		}
		w := size
		if widthSet {
			if err := tvorCheckIntRange("width", width, media.MinTexVoronoiDim, media.MaxTexVoronoiDim); err != nil {
				return err
			}
			w = width
		}
		h := size
		if heightSet {
			if err := tvorCheckIntRange("height", height, media.MinTexVoronoiDim, media.MaxTexVoronoiDim); err != nil {
				return err
			}
			h = height
		}
		if err := tvorCheckIntRange("scale", scale, media.MinTexVoronoiScale, media.MaxTexVoronoiScale); err != nil {
			return err
		}
		if err := tvorCheckFloatRange("randomness", randomness, media.MinTexVoronoiRandomness, media.MaxTexVoronoiRandomness); err != nil {
			return err
		}
		if err := tvorCheckFloatRange("smoothness", smoothness, media.MinTexVoronoiSmoothness, media.MaxTexVoronoiSmoothness); err != nil {
			return err
		}
		if err := tvorCheckFloatRange("exponent", exponent, media.MinTexVoronoiExponent, media.MaxTexVoronoiExponent); err != nil {
			return err
		}

		opts := media.TexVoronoiOptions{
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
			ColorA:     colorA,
			ColorB:     colorB,
		}

		report, err := media.GenerateTexVoronoiFile(out, opts)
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
