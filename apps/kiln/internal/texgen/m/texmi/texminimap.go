package texmi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexminimapCommand = &clikit.Command{
	Name:    "texminimap",
	Summary: "Render a top-down 2D game minimap and topographic contour map from a grayscale heightmap",
	Define:  tmmpDefine,
}

type tmmpResult struct {
	clikit.Result
	mediatexnormal2height.TexMinimapReport
}

func tmmpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexnormal2height.DefaultTexMinimapOptions()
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
			return clikit.Usagef("texminimap takes flags only, got %d positional arguments", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texminimap needs -in for the input heightmap file")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texminimap needs -out for the output minimap file")
		}
		normStyle := strings.ToLower(strings.TrimSpace(style))
		switch normStyle {
		case "topo", "parchment", "tactical", "satellite":
		default:
			return clikit.Usagef("-style must be topo, parchment, tactical or satellite, got %q", style)
		}
		if math.IsNaN(waterLevel) || math.IsInf(waterLevel, 0) || waterLevel < 0 || waterLevel > 1 {
			return clikit.Usagef("-water-level must be in [0, 1], got %v", waterLevel)
		}
		if contours < 0 || contours > 64 {
			return clikit.Usagef("-contours must be in [0, 64], got %d", contours)
		}
		if math.IsNaN(hillshade) || math.IsInf(hillshade, 0) || hillshade < 0 || hillshade > 1 {
			return clikit.Usagef("-hillshade must be in [0, 1], got %v", hillshade)
		}
		if math.IsNaN(heightScale) || math.IsInf(heightScale, 0) || heightScale <= 0 {
			return clikit.Usagef("-height-scale must be > 0, got %v", heightScale)
		}
		if math.IsNaN(sunAzimuth) || math.IsInf(sunAzimuth, 0) {
			return clikit.Usagef("-sun-azimuth must be finite, got %v", sunAzimuth)
		}
		if gridLines < 0 || gridLines > 32 {
			return clikit.Usagef("-grid must be in [0, 32], got %d", gridLines)
		}

		opts := mediatexnormal2height.DefaultTexMinimapOptions()
		opts.Style = normStyle
		opts.WaterLevel = waterLevel
		opts.Contours = contours
		opts.Hillshade = hillshade
		opts.HeightScale = heightScale
		opts.SunAzimuth = sunAzimuth
		opts.GridLines = gridLines

		report, err := mediatexnormal2height.TexMinimapFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tmmpResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texminimap"},
			TexMinimapReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, water=%.2f, contours=%d, land=%.2f, ocean=%.2f, luma=%.3f)\n",
				report.Output, report.Width, report.Height, report.Style, report.WaterLevel, report.Contours,
				report.LandFraction, report.WaterFraction, report.MeanLuma)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
