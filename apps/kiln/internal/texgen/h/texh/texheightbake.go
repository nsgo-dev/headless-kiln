package texh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexheightbakeCommand = &clikit.Command{
	Name:    "texheightbake",
	Args:    "<heightmap-image>",
	Summary: "Bake tangent-space normal, horizon AO and curvature maps from a heightmap image",
	Note:    "It writes the three maps in one run; for one of them with more control use kiln texheight2normal, texao or texcurvature.",
	Define:  clikit.OneInput(thbkDefine),
}

type thbkResult struct {
	clikit.Result
	mediatexpack.HeightBakeReport
}

func thbkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir            string
		strength          float64
		directX           bool
		tile              bool
		aoRadius          int
		aoStrength        float64
		curvatureStrength float64
		asJSON            bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for normal.png, ao.png, curvature.png and heightbake.json (required)")
	fs.Float64Var(&strength, "strength", 4.0, "normal gradient `multiplier` (0.1..32)")
	fs.BoolVar(&directX, "directx", false, "invert green channel for DirectX -Y normal convention")
	fs.BoolVar(&tile, "wrap", true, "wrap coordinates toroidally so seamless heightmaps stay tileable across borders")
	fs.IntVar(&aoRadius, "ao-radius", 8, "horizon ray-march radius in `pixels` for ambient occlusion (1..32)")
	fs.Float64Var(&aoStrength, "ao-strength", 1.5, "ambient occlusion `intensity` (0..4)")
	fs.Float64Var(&curvatureStrength, "curvature-strength", 4.0, "discrete Laplacian curvature `multiplier` (0.1..16)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texheightbake takes one heightmap image, got %d arguments", len(args))
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("texheightbake needs -out-dir <directory>")
		}
		if err := thbkCheckFlagRange("strength", strength, 0.1, 32.0); err != nil {
			return err
		}
		if aoRadius < 1 || aoRadius > 32 {
			return clikit.Usagef("-ao-radius must be between 1 and 32, got %d", aoRadius)
		}
		if err := thbkCheckFlagRange("ao-strength", aoStrength, 0.0, 4.0); err != nil {
			return err
		}
		if err := thbkCheckFlagRange("curvature-strength", curvatureStrength, 0.1, 16.0); err != nil {
			return err
		}

		opts := mediatexpack.DefaultHeightBakeOptions()
		opts.Strength = strength
		opts.DirectX = directX
		opts.Tile = tile
		opts.AORadius = aoRadius
		opts.AOStrength = aoStrength
		opts.CurvatureStrength = curvatureStrength

		report, err := mediatexpack.BakeHeightMapsFile(args[0], outDir, opts)
		if err != nil {
			return err
		}

		doc := thbkResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texheightbake"},
			HeightBakeReport: report,
		}
		if !asJSON {
			conv := "opengl"
			if report.DirectX {
				conv = "directx"
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %s, strength=%.2f, tile=%t, meanAO=%.3f, meanCurv=%.3f)\n",
				report.OutDir, report.Width, report.Height, conv, report.Strength, report.Tile,
				report.MeanAO, report.MeanCurvature)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func thbkCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
