package texa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexaoCommand = &clikit.Command{
	Name:    "texao",
	Args:    "<heightmap-image>",
	Summary: "Bake a Horizon-Based Ambient Occlusion (HBAO) or inverted cavity map from a grayscale heightmap",
	Note:    "For normal, ambient-occlusion and curvature maps in one run use kiln texheightbake.",
	Define:  clikit.OneInput(txaoDefine),
}

type txaoResult struct {
	clikit.Result
	mediatexpack.TexAOReport
}

func txaoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		radius      int
		dirs        int
		heightScale float64
		strength    float64
		bias        float64
		gamma       float64
		tile        bool
		invert      bool
		out         string
		asJSON      bool
	)
	fs.IntVar(&radius, "radius", 12, "horizon ray-march `radius` in pixels (1..64)")
	fs.IntVar(&dirs, "dirs", 16, "number of equally-spaced 2D ray `directions` (4..32)")
	fs.Float64Var(&heightScale, "height-scale", 8.0, "vertical relief `scale` in pixels (>0)")
	fs.Float64Var(&strength, "strength", 1.0, "occlusion `strength` multiplier (>=0)")
	fs.Float64Var(&bias, "bias", 0.05, "minimum horizon elevation `threshold` to avoid self-shadowing (0..0.9)")
	fs.Float64Var(&gamma, "exponent", 1.0, "`exponent` of the output (>0; >1 darkens the occlusion)")
	fs.BoolVar(&tile, "wrap", true, "enable periodic toroidal wrapping for tileable game heightmaps")
	fs.BoolVar(&invert, "invert", false, "output inverted cavity mask where deep crevices are bright white")
	fs.StringVar(&out, "o", "", "output grayscale RGBA PNG or JPEG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texao takes one input heightmap image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texao needs -o for the output file")
		}
		if radius < 1 || radius > 64 {
			return clikit.Usagef("-radius must be between 1 and 64, got %d", radius)
		}
		if dirs < 4 || dirs > 32 {
			return clikit.Usagef("-dirs must be between 4 and 32, got %d", dirs)
		}
		if math.IsNaN(heightScale) || math.IsInf(heightScale, 0) || heightScale <= 0 {
			return clikit.Usagef("-height-scale must be greater than 0, got %v", heightScale)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 {
			return clikit.Usagef("-strength must be >= 0, got %v", strength)
		}
		if math.IsNaN(bias) || math.IsInf(bias, 0) || bias < 0 || bias > 0.9 {
			return clikit.Usagef("-bias must be between 0 and 0.9, got %v", bias)
		}
		if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma <= 0 {
			return clikit.Usagef("-exponent must be greater than 0, got %v", gamma)
		}

		opts := mediatexpack.DefaultTexAOOptions()
		opts.Radius = radius
		opts.Dirs = dirs
		opts.HeightScale = heightScale
		opts.Strength = strength
		opts.Bias = bias
		opts.Gamma = gamma
		opts.Tileable = tile
		opts.Invert = invert

		report, err := mediatexpack.BakeTexAOFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := txaoResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texao"},
			TexAOReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, dirs=%d, radius=%d, heightScale=%.2f, strength=%.2f, tile=%t, invert=%t, meanAO=%.3f, minAO=%.3f, maxAO=%.3f)\n",
				report.Output, report.Width, report.Height, report.Dirs, report.Radius,
				report.HeightScale, report.Strength, report.Tileable, report.Invert,
				report.MeanAO, report.MinAO, report.MaxAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
