package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexwoodCommand = &clikit.Command{
	Name:    "texwood",
	Summary: "Synthesize seamless procedural wood grain, floorboards, herringbone parquet, and end-grain PBR textures",
	Define:  twodDefine,
}

type twodResult struct {
	clikit.Result
	media.TexWoodReport
}

func twodDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		planksX    int
		planksY    int
		ringScale  float64
		distortion float64
		seamWidth  float64
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", media.DefaultTexWoodWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexWoodDim, media.MaxTexWoodDim))
	fs.IntVar(&height, "height", media.DefaultTexWoodHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexWoodDim, media.MaxTexWoodDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexWoodPattern), "wood layout `pattern` ("+strings.Join(media.ListTexWoodPatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexWoodPreset), "wood species color `preset` ("+strings.Join(media.ListTexWoodPresets(), ", ")+")")
	fs.IntVar(&planksX, "planks-x", media.DefaultTexWoodPlanksX, fmt.Sprintf("plank `columns` across X for planks and herringbone (%d..%d)", media.MinTexWoodPlanksX, media.MaxTexWoodPlanksX))
	fs.IntVar(&planksY, "planks-y", media.DefaultTexWoodPlanksY, fmt.Sprintf("plank `rows` across Y (%d..%d)", media.MinTexWoodPlanksY, media.MaxTexWoodPlanksY))
	fs.Float64Var(&ringScale, "rings", media.DefaultTexWoodRingScale, fmt.Sprintf("annual wood ring `density` (%g..%g)", media.MinTexWoodRingScale, media.MaxTexWoodRingScale))
	fs.Float64Var(&distortion, "distortion", media.DefaultTexWoodDistortion, fmt.Sprintf("fBm turbulence grain `distortion` (%g..%g)", media.MinTexWoodDistortion, media.MaxTexWoodDistortion))
	fs.Float64Var(&seamWidth, "seam", media.DefaultTexWoodSeamWidth, fmt.Sprintf("plank bevel seam gap `fraction` (%g..%g)", media.MinTexWoodSeamWidth, media.MaxTexWoodSeamWidth))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexWoodSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output wood texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texwood takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texwood requires -o <output.png>")
		}

		pattern, err := media.ParseTexWoodPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := media.ParseTexWoodPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := twodCheckIntRange("width", width, media.MinTexWoodDim, media.MaxTexWoodDim); err != nil {
			return err
		}
		if err := twodCheckIntRange("height", height, media.MinTexWoodDim, media.MaxTexWoodDim); err != nil {
			return err
		}
		if err := twodCheckIntRange("planks-x", planksX, media.MinTexWoodPlanksX, media.MaxTexWoodPlanksX); err != nil {
			return err
		}
		if err := twodCheckIntRange("planks-y", planksY, media.MinTexWoodPlanksY, media.MaxTexWoodPlanksY); err != nil {
			return err
		}
		if err := twodCheckFloatRange("rings", ringScale, media.MinTexWoodRingScale, media.MaxTexWoodRingScale); err != nil {
			return err
		}
		if err := twodCheckFloatRange("distortion", distortion, media.MinTexWoodDistortion, media.MaxTexWoodDistortion); err != nil {
			return err
		}
		if err := twodCheckFloatRange("seam", seamWidth, media.MinTexWoodSeamWidth, media.MaxTexWoodSeamWidth); err != nil {
			return err
		}

		opts := media.TexWoodOptions{
			Width:      width,
			Height:     height,
			Pattern:    pattern,
			Preset:     preset,
			PlanksX:    planksX,
			PlanksY:    planksY,
			RingScale:  ringScale,
			Distortion: distortion,
			SeamWidth:  seamWidth,
			HeightMap:  heightMap,
			Seed:       seed,
		}

		report, err := media.GenerateTexWoodFile(out, opts)
		if err != nil {
			return err
		}

		doc := twodResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texwood"},
			TexWoodReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, heightmap=%v, luma=%.4f, contrast=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset,
				report.HeightMap, report.MeanLuminance, report.ContrastStdDev)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twodCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twodCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
