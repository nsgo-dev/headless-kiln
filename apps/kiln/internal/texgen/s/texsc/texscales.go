package texsc

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var TexscalesCommand = &clikit.Command{
	Name:    "texscales",
	Summary: "Synthesize seamless procedural dragon/fish scales, roof shingles, and scale-mail armor PBR textures",
	Define:  tsclDefine,
}

type tsclResult struct {
	clikit.Result
	mediasprite.TexScalesReport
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

	fs.IntVar(&width, "width", mediasprite.DefaultTexScalesWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediasprite.MinTexScalesDim, mediasprite.MaxTexScalesDim))
	fs.IntVar(&height, "height", mediasprite.DefaultTexScalesHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediasprite.MinTexScalesDim, mediasprite.MaxTexScalesDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediasprite.MinTexScalesDim, mediasprite.MaxTexScalesDim)
	fs.StringVar(&patternStr, "pattern", string(mediasprite.DefaultTexScalesPattern), "overlapping scale `pattern` ("+strings.Join(mediasprite.ListTexScalesPatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(mediasprite.DefaultTexScalesPreset), "material color `preset` ("+strings.Join(mediasprite.ListTexScalesPresets(), ", ")+")")
	fs.IntVar(&cols, "cols", mediasprite.DefaultTexScalesCols, fmt.Sprintf("scale `columns` across X (%d..%d)", mediasprite.MinTexScalesCols, mediasprite.MaxTexScalesCols))
	fs.IntVar(&rows, "rows", mediasprite.DefaultTexScalesRows, fmt.Sprintf("scale `rows` across Y (%d..%d)", mediasprite.MinTexScalesRows, mediasprite.MaxTexScalesRows))
	fs.Float64Var(&variation, "variation", mediasprite.DefaultTexScalesVariation, fmt.Sprintf("per-scale color and value `jitter` (%g..%g)", mediasprite.MinTexScalesVariation, mediasprite.MaxTexScalesVariation))
	fs.StringVar(&colorA, "color1", "", "override scale center/highlight `#RRGGBB` color")
	fs.StringVar(&colorB, "color2", "", "override scale edge/shadow `#RRGGBB` color")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediasprite.DefaultTexScalesSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output scale texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex scales takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex scales requires -o <output.png>")
		}

		pattern, err := mediasprite.ParseTexScalesPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := mediasprite.ParseTexScalesPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tsclCheckIntRange("width", width, mediasprite.MinTexScalesDim, mediasprite.MaxTexScalesDim); err != nil {
			return err
		}
		if err := tsclCheckIntRange("height", height, mediasprite.MinTexScalesDim, mediasprite.MaxTexScalesDim); err != nil {
			return err
		}
		if err := tsclCheckIntRange("cols", cols, mediasprite.MinTexScalesCols, mediasprite.MaxTexScalesCols); err != nil {
			return err
		}
		if err := tsclCheckIntRange("rows", rows, mediasprite.MinTexScalesRows, mediasprite.MaxTexScalesRows); err != nil {
			return err
		}
		if err := tsclCheckFloatRange("variation", variation, mediasprite.MinTexScalesVariation, mediasprite.MaxTexScalesVariation); err != nil {
			return err
		}

		opts := mediasprite.TexScalesOptions{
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

		report, err := mediasprite.GenerateTexScalesFile(out, opts)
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
