package texsc

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexscalesCommand = &clikit.Command{
	Name:    "texscales",
	Summary: "Synthesize seamless procedural dragon/fish scales, roof shingles, and scale-mail armor PBR textures",
	Define:  tsclDefine,
}

type tsclResult struct {
	clikit.Result
	media.TexScalesReport
}

func tsclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		cols       int
		rows       int
		variation  float64
		colorA     string
		colorB     string
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", media.DefaultTexScalesWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexScalesDim, media.MaxTexScalesDim))
	fs.IntVar(&height, "height", media.DefaultTexScalesHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexScalesDim, media.MaxTexScalesDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexScalesPattern), "overlapping scale `pattern` ("+strings.Join(media.ListTexScalesPatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexScalesPreset), "material color `preset` ("+strings.Join(media.ListTexScalesPresets(), ", ")+")")
	fs.IntVar(&cols, "cols", media.DefaultTexScalesCols, fmt.Sprintf("scale `columns` across X (%d..%d)", media.MinTexScalesCols, media.MaxTexScalesCols))
	fs.IntVar(&rows, "rows", media.DefaultTexScalesRows, fmt.Sprintf("scale `rows` across Y (%d..%d)", media.MinTexScalesRows, media.MaxTexScalesRows))
	fs.Float64Var(&variation, "variation", media.DefaultTexScalesVariation, fmt.Sprintf("per-scale color and value `jitter` (%g..%g)", media.MinTexScalesVariation, media.MaxTexScalesVariation))
	fs.StringVar(&colorA, "color-a", "", "override scale center/highlight `#RRGGBB` color")
	fs.StringVar(&colorB, "color-b", "", "override scale edge/shadow `#RRGGBB` color")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexScalesSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output scale texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texscales takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texscales requires -o <output.png>")
		}

		pattern, err := media.ParseTexScalesPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := media.ParseTexScalesPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tsclCheckIntRange("width", width, media.MinTexScalesDim, media.MaxTexScalesDim); err != nil {
			return err
		}
		if err := tsclCheckIntRange("height", height, media.MinTexScalesDim, media.MaxTexScalesDim); err != nil {
			return err
		}
		if err := tsclCheckIntRange("cols", cols, media.MinTexScalesCols, media.MaxTexScalesCols); err != nil {
			return err
		}
		if err := tsclCheckIntRange("rows", rows, media.MinTexScalesRows, media.MaxTexScalesRows); err != nil {
			return err
		}
		if err := tsclCheckFloatRange("variation", variation, media.MinTexScalesVariation, media.MaxTexScalesVariation); err != nil {
			return err
		}

		opts := media.TexScalesOptions{
			Width:     width,
			Height:    height,
			Pattern:   pattern,
			Preset:    preset,
			Cols:      cols,
			Rows:      rows,
			Variation: variation,
			ColorA:    colorA,
			ColorB:    colorB,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexScalesFile(out, opts)
		if err != nil {
			return err
		}

		doc := tsclResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texscales"},
			TexScalesReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, grid=%dx%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset,
				report.Cols, report.Rows, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsclCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsclCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
