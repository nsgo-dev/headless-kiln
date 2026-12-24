package texcl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexcloudsCommand = &clikit.Command{
	Name:    "texclouds",
	Summary: "Synthesize seamless tileable procedural clouds, sky-dome cirrus/cumulus, billowing smoke, and space nebula textures",
	Define:  tcldDefine,
}

type tcldResult struct {
	clikit.Result
	mediaexr.TexCloudsReport
}

func tcldDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width       int
		height      int
		modeStr     string
		scale       int
		octaves     int
		coverage    float64
		softness    float64
		warp        float64
		skyColor    string
		cloudColor  string
		shadowColor string
		alphaMask   bool
		seed        int64
		out         string
		asJSON      bool
	)

	fs.IntVar(&width, "width", mediaexr.DefaultTexCloudsWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexCloudsDim, mediaexr.MaxTexCloudsDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexCloudsHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexCloudsDim, mediaexr.MaxTexCloudsDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexCloudsDim, mediaexr.MaxTexCloudsDim)
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexCloudsMode), "cloud synthesis `mode` ("+strings.Join(mediaexr.ListTexCloudsModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediaexr.DefaultTexCloudsScale, fmt.Sprintf("base periodic cell `frequency` for seamless tiling (%d..%d)", mediaexr.MinTexCloudsScale, mediaexr.MaxTexCloudsScale))
	fs.IntVar(&octaves, "octaves", mediaexr.DefaultTexCloudsOctaves, fmt.Sprintf("fBm detail `octaves` (%d..%d)", mediaexr.MinTexCloudsOctaves, mediaexr.MaxTexCloudsOctaves))
	fs.Float64Var(&coverage, "coverage", mediaexr.DefaultTexCloudsCoverage, fmt.Sprintf("cloud density `coverage` bias (%g..%g)", mediaexr.MinTexCloudsCoverage, mediaexr.MaxTexCloudsCoverage))
	fs.Float64Var(&softness, "softness", mediaexr.DefaultTexCloudsSoftness, fmt.Sprintf("cloud edge transition `softness` (%g..%g)", mediaexr.MinTexCloudsSoftness, mediaexr.MaxTexCloudsSoftness))
	fs.Float64Var(&warp, "warp", mediaexr.DefaultTexCloudsWarp, fmt.Sprintf("domain-warp turbulence `strength` (%g..%g)", mediaexr.MinTexCloudsWarp, mediaexr.MaxTexCloudsWarp))
	fs.StringVar(&skyColor, "sky", "", "background sky `#RRGGBB` hex color (defaults to mode palette)")
	fs.StringVar(&cloudColor, "cloud", "", "lit cloud/plasma `#RRGGBB` hex color (defaults to mode palette)")
	fs.StringVar(&shadowColor, "shadow", "", "cloud underside/secondary `#RRGGBB` hex color (defaults to mode palette)")
	fs.BoolVar(&alphaMask, "alpha-mask", false, "output transparent-background PNG where cloud density drives alpha")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCloudsSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output clouds texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex clouds takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex clouds requires -o <output.png>")
		}

		mode, err := mediaexr.ParseTexCloudsMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcldCheckIntRange("width", width, mediaexr.MinTexCloudsDim, mediaexr.MaxTexCloudsDim); err != nil {
			return err
		}
		if err := tcldCheckIntRange("height", height, mediaexr.MinTexCloudsDim, mediaexr.MaxTexCloudsDim); err != nil {
			return err
		}
		if err := tcldCheckIntRange("scale", scale, mediaexr.MinTexCloudsScale, mediaexr.MaxTexCloudsScale); err != nil {
			return err
		}
		if err := tcldCheckIntRange("octaves", octaves, mediaexr.MinTexCloudsOctaves, mediaexr.MaxTexCloudsOctaves); err != nil {
			return err
		}
		if err := tcldCheckFloatRange("coverage", coverage, mediaexr.MinTexCloudsCoverage, mediaexr.MaxTexCloudsCoverage); err != nil {
			return err
		}
		if err := tcldCheckFloatRange("softness", softness, mediaexr.MinTexCloudsSoftness, mediaexr.MaxTexCloudsSoftness); err != nil {
			return err
		}
		if err := tcldCheckFloatRange("warp", warp, mediaexr.MinTexCloudsWarp, mediaexr.MaxTexCloudsWarp); err != nil {
			return err
		}

		opts := mediaexr.TexCloudsOptions{
			Width:       width,
			Height:      height,
			Mode:        mode,
			Scale:       scale,
			Octaves:     octaves,
			Coverage:    coverage,
			Softness:    softness,
			Warp:        warp,
			WarpSet:     true,
			SkyColor:    skyColor,
			CloudColor:  cloudColor,
			ShadowColor: shadowColor,
			AlphaMask:   alphaMask,
			Seed:        seed,
		}

		report, err := mediaexr.GenerateTexCloudsFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcldResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texclouds"},
			TexCloudsReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, scale=%d, octaves=%d, coverage=%.2f, alphaMask=%t, density=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Scale, report.Octaves,
				report.Coverage, report.AlphaMask, report.MeanDensity, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcldCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcldCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
