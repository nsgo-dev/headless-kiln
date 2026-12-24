package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexwoodCommand = &clikit.Command{
	Name:    "texwood",
	Summary: "Synthesize seamless procedural wood grain, floorboards, herringbone parquet, and end-grain PBR textures",
	Define:  twodDefine,
}

type twodResult struct {
	clikit.Result
	mediatrimsheet.TexWoodReport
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

	fs.IntVar(&width, "width", mediatrimsheet.DefaultTexWoodWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatrimsheet.MinTexWoodDim, mediatrimsheet.MaxTexWoodDim))
	fs.IntVar(&height, "height", mediatrimsheet.DefaultTexWoodHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatrimsheet.MinTexWoodDim, mediatrimsheet.MaxTexWoodDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatrimsheet.MinTexWoodDim, mediatrimsheet.MaxTexWoodDim)
	fs.StringVar(&patternStr, "pattern", string(mediatrimsheet.DefaultTexWoodPattern), "wood layout `pattern` ("+strings.Join(mediatrimsheet.ListTexWoodPatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(mediatrimsheet.DefaultTexWoodPreset), "wood species color `preset` ("+strings.Join(mediatrimsheet.ListTexWoodPresets(), ", ")+")")
	fs.IntVar(&planksX, "planks-x", mediatrimsheet.DefaultTexWoodPlanksX, fmt.Sprintf("plank `columns` across X for planks and herringbone (%d..%d)", mediatrimsheet.MinTexWoodPlanksX, mediatrimsheet.MaxTexWoodPlanksX))
	fs.IntVar(&planksY, "planks-y", mediatrimsheet.DefaultTexWoodPlanksY, fmt.Sprintf("plank `rows` across Y (%d..%d)", mediatrimsheet.MinTexWoodPlanksY, mediatrimsheet.MaxTexWoodPlanksY))
	fs.Float64Var(&ringScale, "rings", mediatrimsheet.DefaultTexWoodRingScale, fmt.Sprintf("annual wood ring `density` (%g..%g)", mediatrimsheet.MinTexWoodRingScale, mediatrimsheet.MaxTexWoodRingScale))
	fs.Float64Var(&distortion, "distortion", mediatrimsheet.DefaultTexWoodDistortion, fmt.Sprintf("fBm turbulence grain `distortion` (%g..%g)", mediatrimsheet.MinTexWoodDistortion, mediatrimsheet.MaxTexWoodDistortion))
	fs.Float64Var(&seamWidth, "seam", mediatrimsheet.DefaultTexWoodSeamWidth, fmt.Sprintf("plank bevel seam gap `fraction` (%g..%g)", mediatrimsheet.MinTexWoodSeamWidth, mediatrimsheet.MaxTexWoodSeamWidth))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultTexWoodSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output wood texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex wood takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex wood requires -o <output.png>")
		}

		pattern, err := mediatrimsheet.ParseTexWoodPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := mediatrimsheet.ParseTexWoodPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := twodCheckIntRange("width", width, mediatrimsheet.MinTexWoodDim, mediatrimsheet.MaxTexWoodDim); err != nil {
			return err
		}
		if err := twodCheckIntRange("height", height, mediatrimsheet.MinTexWoodDim, mediatrimsheet.MaxTexWoodDim); err != nil {
			return err
		}
		if err := twodCheckIntRange("planks-x", planksX, mediatrimsheet.MinTexWoodPlanksX, mediatrimsheet.MaxTexWoodPlanksX); err != nil {
			return err
		}
		if err := twodCheckIntRange("planks-y", planksY, mediatrimsheet.MinTexWoodPlanksY, mediatrimsheet.MaxTexWoodPlanksY); err != nil {
			return err
		}
		if err := twodCheckFloatRange("rings", ringScale, mediatrimsheet.MinTexWoodRingScale, mediatrimsheet.MaxTexWoodRingScale); err != nil {
			return err
		}
		if err := twodCheckFloatRange("distortion", distortion, mediatrimsheet.MinTexWoodDistortion, mediatrimsheet.MaxTexWoodDistortion); err != nil {
			return err
		}
		if err := twodCheckFloatRange("seam", seamWidth, mediatrimsheet.MinTexWoodSeamWidth, mediatrimsheet.MaxTexWoodSeamWidth); err != nil {
			return err
		}

		opts := mediatrimsheet.TexWoodOptions{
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

		report, err := mediatrimsheet.GenerateTexWoodFile(out, opts)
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
