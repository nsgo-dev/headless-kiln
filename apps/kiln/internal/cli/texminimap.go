package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texminimapCommand = &command{
	name:    "texminimap",
	summary: "Render a top-down 2D game minimap and topographic contour map from a grayscale heightmap",
	define:  tmmpDefine,
}

type tmmpResult struct {
	result
	media.TexMinimapReport
}

func tmmpDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := media.DefaultTexMinimapOptions()
	var (
		inPath      string
		outPath     string
		style       string
		waterLevel  float64
		contours    int
		hillshade   float64
		heightScale float64
		sunAzimuth  float64
		gridLines   int
		asJSON      bool
	)
	fs.StringVar(&inPath, "in", "", "input grayscale heightmap PNG/JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit opaque RGBA PNG minimap `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "cartography `style` (topo, parchment, tactical or satellite)")
	fs.Float64Var(&waterLevel, "water-level", defaults.WaterLevel, "sea-level elevation `threshold` in `[0..1]`")
	fs.IntVar(&contours, "contours", defaults.Contours, "number of topographic contour `bands` in `[0..64]` (`0` disables)")
	fs.Float64Var(&hillshade, "hillshade", defaults.Hillshade, "directional sun relief shading `strength` in `[0..1]`")
	fs.Float64Var(&heightScale, "height-scale", defaults.HeightScale, "relief gradient height `scale` (> 0)")
	fs.Float64Var(&sunAzimuth, "sun-azimuth", defaults.SunAzimuth, "sun light `azimuth` in degrees (`315` = NW)")
	fs.IntVar(&gridLines, "grid", defaults.GridLines, "tactical map grid `divisions` in `[0..32]` (`0` disables)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texminimap takes flags only, got %d positional arguments", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return usagef("texminimap needs -in for the input heightmap file")
		}
		if strings.TrimSpace(outPath) == "" {
			return usagef("texminimap needs -out for the output minimap file")
		}
		normStyle := strings.ToLower(strings.TrimSpace(style))
		switch normStyle {
		case "topo", "parchment", "tactical", "satellite":
		default:
			return usagef("-style must be topo, parchment, tactical or satellite, got %q", style)
		}
		if math.IsNaN(waterLevel) || math.IsInf(waterLevel, 0) || waterLevel < 0 || waterLevel > 1 {
			return usagef("-water-level must be in [0, 1], got %v", waterLevel)
		}
		if contours < 0 || contours > 64 {
			return usagef("-contours must be in [0, 64], got %d", contours)
		}
		if math.IsNaN(hillshade) || math.IsInf(hillshade, 0) || hillshade < 0 || hillshade > 1 {
			return usagef("-hillshade must be in [0, 1], got %v", hillshade)
		}
		if math.IsNaN(heightScale) || math.IsInf(heightScale, 0) || heightScale <= 0 {
			return usagef("-height-scale must be > 0, got %v", heightScale)
		}
		if math.IsNaN(sunAzimuth) || math.IsInf(sunAzimuth, 0) {
			return usagef("-sun-azimuth must be finite, got %v", sunAzimuth)
		}
		if gridLines < 0 || gridLines > 32 {
			return usagef("-grid must be in [0, 32], got %d", gridLines)
		}

		opts := media.DefaultTexMinimapOptions()
		opts.Style = normStyle
		opts.WaterLevel = waterLevel
		opts.Contours = contours
		opts.Hillshade = hillshade
		opts.HeightScale = heightScale
		opts.SunAzimuth = sunAzimuth
		opts.GridLines = gridLines

		report, err := media.TexMinimapFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tmmpResult{
			result:           result{Version: jsonVersion, Command: "texminimap"},
			TexMinimapReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, style=%s, water=%.2f, contours=%d, land=%.2f, ocean=%.2f, luma=%.3f)\n",
				report.Output, report.Width, report.Height, report.Style, report.WaterLevel, report.Contours,
				report.LandFraction, report.WaterFraction, report.MeanLuma)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
