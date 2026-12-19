package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexworleyCommand = &clikit.Command{
	Name:    "texworley",
	Summary: "Synthesize seamless tileable Worley and Voronoi cellular noise textures (F1, F2, F2-F1, distance-to-edge, smooth-F1, cell-color)",
	Define:  twrlDefine,
}

type twrlResult struct {
	clikit.Result
	mediatrimsheet.TexWorleyReport
}

func twrlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatrimsheet.DefaultTexWorleyOptions()
	var (
		outPath    string
		width      int
		height     int
		mode       string
		metric     string
		cells      int
		jitter     float64
		octaves    int
		smoothness float64
		invert     bool
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "out", "", "output cellular noise texture PNG `file` (required)")
	fs.IntVar(&width, "width", defaults.Width, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatrimsheet.TexWorleyMinDim, mediatrimsheet.TexWorleyMaxDim))
	fs.IntVar(&height, "height", defaults.Height, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatrimsheet.TexWorleyMinDim, mediatrimsheet.TexWorleyMaxDim))
	fs.StringVar(&mode, "mode", defaults.Mode, "cellular synthesis `mode` (f1, f2, f2-f1, edge, smooth-f1, or cell-color)")
	fs.StringVar(&metric, "metric", defaults.Metric, "distance `metric` (euclidean, manhattan, or chebyshev)")
	fs.IntVar(&cells, "cells", defaults.Cells, fmt.Sprintf("periodic toroidal cell grid `count` (%d..%d)", mediatrimsheet.TexWorleyMinCells, mediatrimsheet.TexWorleyMaxCells))
	fs.Float64Var(&jitter, "jitter", defaults.Jitter, "feature point randomness `jitter` inside each cell (0..1)")
	fs.IntVar(&octaves, "octaves", defaults.Octaves, fmt.Sprintf("FBM `octaves` for scalar modes (%d..%d)", mediatrimsheet.TexWorleyMinOctaves, mediatrimsheet.TexWorleyMaxOctaves))
	fs.Float64Var(&smoothness, "smoothness", defaults.Smoothness, "smooth-minimum `smoothness` for smooth-f1 mode (0..1)")
	fs.BoolVar(&invert, "invert", defaults.Invert, "invert output values")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texworley takes flags only, got %d positional arguments", len(args))
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texworley needs -out <output.png>")
		}
		if err := twrlCheckIntRange("width", width, mediatrimsheet.TexWorleyMinDim, mediatrimsheet.TexWorleyMaxDim); err != nil {
			return err
		}
		if err := twrlCheckIntRange("height", height, mediatrimsheet.TexWorleyMinDim, mediatrimsheet.TexWorleyMaxDim); err != nil {
			return err
		}
		if err := twrlCheckIntRange("cells", cells, mediatrimsheet.TexWorleyMinCells, mediatrimsheet.TexWorleyMaxCells); err != nil {
			return err
		}
		if err := twrlCheckIntRange("octaves", octaves, mediatrimsheet.TexWorleyMinOctaves, mediatrimsheet.TexWorleyMaxOctaves); err != nil {
			return err
		}
		if err := twrlCheckFloatRange("jitter", jitter, 0.0, 1.0); err != nil {
			return err
		}
		if err := twrlCheckFloatRange("smoothness", smoothness, 0.0, 1.0); err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(mode)) {
		case mediatrimsheet.TexWorleyModeF1, mediatrimsheet.TexWorleyModeF2, mediatrimsheet.TexWorleyModeF2F1, mediatrimsheet.TexWorleyModeEdge, mediatrimsheet.TexWorleyModeSmoothF1, mediatrimsheet.TexWorleyModeCellColor:
		default:
			return clikit.Usagef("-mode must be f1, f2, f2-f1, edge, smooth-f1, or cell-color, got %q", mode)
		}
		switch strings.ToLower(strings.TrimSpace(metric)) {
		case mediatrimsheet.TexWorleyMetricEuclidean, mediatrimsheet.TexWorleyMetricManhattan, mediatrimsheet.TexWorleyMetricChebyshev:
		default:
			return clikit.Usagef("-metric must be euclidean, manhattan, or chebyshev, got %q", metric)
		}

		opts := mediatrimsheet.TexWorleyOptions{
			Width:      width,
			Height:     height,
			Mode:       mode,
			Metric:     metric,
			Cells:      cells,
			Jitter:     jitter,
			Octaves:    octaves,
			Smoothness: smoothness,
			Invert:     invert,
			Seed:       seed,
		}

		report, err := mediatrimsheet.TexWorleyFile(outPath, opts)
		if err != nil {
			return err
		}

		doc := twrlResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texworley"},
			TexWorleyReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, metric=%s, cells=%d, octaves=%d, jitter=%.2f, seed=%d, luma=[%.3f..%.3f], mean=%.3f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Metric,
				report.Cells, report.Octaves, report.Jitter, report.Seed,
				report.MinLuma, report.MaxLuma, report.MeanLuma, report.SeamError)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twrlCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twrlCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
