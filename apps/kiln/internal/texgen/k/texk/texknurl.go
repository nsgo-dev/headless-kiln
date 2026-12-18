package texk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexknurlCommand = &clikit.Command{
	Name:    "texknurl",
	Summary: "Synthesize seamless procedural diamond knurling, carbon-fiber weave, stippling, speaker grille, and rubber tread PBR textures",
	Define:  tknrDefine,
}

type tknrResult struct {
	clikit.Result
	media.TexKnurlReport
}

func tknrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		scale      int
		depth      float64
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", media.DefaultTexKnurlWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexKnurlDim, media.MaxTexKnurlDim))
	fs.IntVar(&height, "height", media.DefaultTexKnurlHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexKnurlDim, media.MaxTexKnurlDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexKnurlPattern), "knurl/grip surface `pattern` ("+strings.Join(media.ListTexKnurlPatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexKnurlPreset), "material color `preset` ("+strings.Join(media.ListTexKnurlPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexKnurlScale, fmt.Sprintf("integer tile repeat `count` across the texture (%d..%d)", media.MinTexKnurlScale, media.MaxTexKnurlScale))
	fs.Float64Var(&depth, "depth", media.DefaultTexKnurlDepth, fmt.Sprintf("relief `depth` and cavity shadow contrast (%g..%g)", media.MinTexKnurlDepth, media.MaxTexKnurlDepth))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexKnurlSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output knurl texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texknurl takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texknurl requires -o <output.png>")
		}

		pattern, err := media.ParseTexKnurlPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := media.ParseTexKnurlPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tknrCheckIntRange("width", width, media.MinTexKnurlDim, media.MaxTexKnurlDim); err != nil {
			return err
		}
		if err := tknrCheckIntRange("height", height, media.MinTexKnurlDim, media.MaxTexKnurlDim); err != nil {
			return err
		}
		if err := tknrCheckIntRange("scale", scale, media.MinTexKnurlScale, media.MaxTexKnurlScale); err != nil {
			return err
		}
		if err := tknrCheckFloatRange("depth", depth, media.MinTexKnurlDepth, media.MaxTexKnurlDepth); err != nil {
			return err
		}

		opts := media.TexKnurlOptions{
			Width:     width,
			Height:    height,
			Pattern:   pattern,
			Preset:    preset,
			Scale:     scale,
			Depth:     depth,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexKnurlFile(out, opts)
		if err != nil {
			return err
		}

		doc := tknrResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texknurl"},
			TexKnurlReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, scale=%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tknrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tknrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
