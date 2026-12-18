package texcl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexcloudsCommand = &clikit.Command{
	Name:    "texclouds",
	Summary: "Synthesize seamless tileable procedural clouds, sky-dome cirrus/cumulus, billowing smoke, and space nebula textures",
	Define:  tcldDefine,
}

type tcldResult struct {
	clikit.Result
	media.TexCloudsReport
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

	fs.IntVar(&width, "width", media.DefaultTexCloudsWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexCloudsDim, media.MaxTexCloudsDim))
	fs.IntVar(&height, "height", media.DefaultTexCloudsHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexCloudsDim, media.MaxTexCloudsDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexCloudsMode), "cloud synthesis `mode` ("+strings.Join(media.ListTexCloudsModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexCloudsScale, fmt.Sprintf("base periodic cell `frequency` for seamless tiling (%d..%d)", media.MinTexCloudsScale, media.MaxTexCloudsScale))
	fs.IntVar(&octaves, "octaves", media.DefaultTexCloudsOctaves, fmt.Sprintf("fBm detail `octaves` (%d..%d)", media.MinTexCloudsOctaves, media.MaxTexCloudsOctaves))
	fs.Float64Var(&coverage, "coverage", media.DefaultTexCloudsCoverage, fmt.Sprintf("cloud density `coverage` bias (%g..%g)", media.MinTexCloudsCoverage, media.MaxTexCloudsCoverage))
	fs.Float64Var(&softness, "softness", media.DefaultTexCloudsSoftness, fmt.Sprintf("cloud edge transition `softness` (%g..%g)", media.MinTexCloudsSoftness, media.MaxTexCloudsSoftness))
	fs.Float64Var(&warp, "warp", media.DefaultTexCloudsWarp, fmt.Sprintf("domain-warp turbulence `strength` (%g..%g)", media.MinTexCloudsWarp, media.MaxTexCloudsWarp))
	fs.StringVar(&skyColor, "sky", "", "background sky `#RRGGBB` hex color (defaults to mode palette)")
	fs.StringVar(&cloudColor, "cloud", "", "lit cloud/plasma `#RRGGBB` hex color (defaults to mode palette)")
	fs.StringVar(&shadowColor, "shadow", "", "cloud underside/secondary `#RRGGBB` hex color (defaults to mode palette)")
	fs.BoolVar(&alphaMask, "alpha-mask", false, "output transparent-background PNG where cloud density drives alpha")
	fs.Int64Var(&seed, "seed", media.DefaultTexCloudsSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output clouds texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texclouds takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texclouds requires -o <output.png>")
		}

		mode, err := media.ParseTexCloudsMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcldCheckIntRange("width", width, media.MinTexCloudsDim, media.MaxTexCloudsDim); err != nil {
			return err
		}
		if err := tcldCheckIntRange("height", height, media.MinTexCloudsDim, media.MaxTexCloudsDim); err != nil {
			return err
		}
		if err := tcldCheckIntRange("scale", scale, media.MinTexCloudsScale, media.MaxTexCloudsScale); err != nil {
			return err
		}
		if err := tcldCheckIntRange("octaves", octaves, media.MinTexCloudsOctaves, media.MaxTexCloudsOctaves); err != nil {
			return err
		}
		if err := tcldCheckFloatRange("coverage", coverage, media.MinTexCloudsCoverage, media.MaxTexCloudsCoverage); err != nil {
			return err
		}
		if err := tcldCheckFloatRange("softness", softness, media.MinTexCloudsSoftness, media.MaxTexCloudsSoftness); err != nil {
			return err
		}
		if err := tcldCheckFloatRange("warp", warp, media.MinTexCloudsWarp, media.MaxTexCloudsWarp); err != nil {
			return err
		}

		opts := media.TexCloudsOptions{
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

		report, err := media.GenerateTexCloudsFile(out, opts)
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
