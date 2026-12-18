package texca

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexcarpetCommand = &clikit.Command{
	Name:    "texcarpet",
	Summary: "Synthesize seamless procedural hotel corridor carpet, Persian rug, tatami mat, plush shag, and ceremonial runner PBR textures",
	Define:  tcrpCarpetDefine,
}

type tcrpCarpetResult struct {
	clikit.Result
	media.TexCarpetReport
}

func tcrpCarpetDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		scale      int
		pile       float64
		wear       float64
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", media.DefaultTexCarpetWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexCarpetDim, media.MaxTexCarpetDim))
	fs.IntVar(&height, "height", media.DefaultTexCarpetHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexCarpetDim, media.MaxTexCarpetDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexCarpetPattern), "carpet or mat `pattern` ("+strings.Join(media.ListTexCarpetPatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexCarpetPreset), "color palette `preset` ("+strings.Join(media.ListTexCarpetPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexCarpetScale, fmt.Sprintf("integer motif repeat `count` across the tile (%d..%d)", media.MinTexCarpetScale, media.MaxTexCarpetScale))
	fs.Float64Var(&pile, "pile", media.DefaultTexCarpetPile, fmt.Sprintf("tufted yarn and pile micro-texture `amplitude` (%g..%g)", media.MinTexCarpetPile, media.MaxTexCarpetPile))
	fs.Float64Var(&wear, "wear", media.DefaultTexCarpetWear, fmt.Sprintf("traffic-path fading and pile compression `wear` (%g..%g)", media.MinTexCarpetWear, media.MaxTexCarpetWear))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale pile/weave heightmap instead of RGB albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexCarpetSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output carpet texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcarpet takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcarpet requires -o <output.png>")
		}

		pattern, err := media.ParseTexCarpetPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := media.ParseTexCarpetPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tcrpCarpetCheckIntRange("width", width, media.MinTexCarpetDim, media.MaxTexCarpetDim); err != nil {
			return err
		}
		if err := tcrpCarpetCheckIntRange("height", height, media.MinTexCarpetDim, media.MaxTexCarpetDim); err != nil {
			return err
		}
		if err := tcrpCarpetCheckIntRange("scale", scale, media.MinTexCarpetScale, media.MaxTexCarpetScale); err != nil {
			return err
		}
		if err := tcrpCarpetCheckFloatRange("pile", pile, media.MinTexCarpetPile, media.MaxTexCarpetPile); err != nil {
			return err
		}
		if err := tcrpCarpetCheckFloatRange("wear", wear, media.MinTexCarpetWear, media.MaxTexCarpetWear); err != nil {
			return err
		}

		opts := media.TexCarpetOptions{
			Width:     width,
			Height:    height,
			Pattern:   pattern,
			Preset:    preset,
			Scale:     scale,
			Pile:      pile,
			Wear:      wear,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexCarpetFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcrpCarpetResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texcarpet"},
			TexCarpetReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, scale=%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrpCarpetCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrpCarpetCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
