package texma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexmarbleCommand = &clikit.Command{
	Name:    "texmarble",
	Summary: "Synthesize seamless procedural marble, granite, travertine, and terrazzo architectural stone textures",
	Define:  tmrbDefine,
}

type tmrbResult struct {
	clikit.Result
	media.TexMarbleReport
}

func tmrbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		scale      float64
		turbulence float64
		sharpness  float64
		baseColor  string
		veinColor  string
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", media.DefaultTexMarbleWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexMarbleDim, media.MaxTexMarbleDim))
	fs.IntVar(&height, "height", media.DefaultTexMarbleHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexMarbleDim, media.MaxTexMarbleDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexMarblePattern), "stone `pattern` ("+strings.Join(media.ListTexMarblePatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexMarblePreset), "stone color `preset` ("+strings.Join(media.ListTexMarblePresets(), ", ")+")")
	fs.Float64Var(&scale, "scale", media.DefaultTexMarbleScale, fmt.Sprintf("periodic feature `frequency` (%g..%g; rounded to integer period for seamless tiling)", media.MinTexMarbleScale, media.MaxTexMarbleScale))
	fs.Float64Var(&turbulence, "turbulence", media.DefaultTexMarbleTurbulence, fmt.Sprintf("domain-warp distortion `intensity` (%g..%g)", media.MinTexMarbleTurbulence, media.MaxTexMarbleTurbulence))
	fs.Float64Var(&sharpness, "sharpness", media.DefaultTexMarbleVeinSharpness, fmt.Sprintf("vein and pore contrast `exponent` (%g..%g)", media.MinTexMarbleVeinSharpness, media.MaxTexMarbleVeinSharpness))
	fs.StringVar(&baseColor, "base", "", "optional base stone `#RRGGBB` hex color override")
	fs.StringVar(&veinColor, "vein", "", "optional vein or aggregate `#RRGGBB` hex color override")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/roughness map with recessed veins and pores")
	fs.Int64Var(&seed, "seed", media.DefaultTexMarbleSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output stone texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texmarble takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texmarble requires -o <output.png>")
		}

		pattern, err := media.ParseTexMarblePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := media.ParseTexMarblePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tmrbCheckIntRange("width", width, media.MinTexMarbleDim, media.MaxTexMarbleDim); err != nil {
			return err
		}
		if err := tmrbCheckIntRange("height", height, media.MinTexMarbleDim, media.MaxTexMarbleDim); err != nil {
			return err
		}
		if err := tmrbCheckFloatRange("scale", scale, media.MinTexMarbleScale, media.MaxTexMarbleScale); err != nil {
			return err
		}
		if err := tmrbCheckFloatRange("turbulence", turbulence, media.MinTexMarbleTurbulence, media.MaxTexMarbleTurbulence); err != nil {
			return err
		}
		if err := tmrbCheckFloatRange("sharpness", sharpness, media.MinTexMarbleVeinSharpness, media.MaxTexMarbleVeinSharpness); err != nil {
			return err
		}

		opts := media.TexMarbleOptions{
			Width:         width,
			Height:        height,
			Pattern:       pattern,
			Preset:        preset,
			Scale:         scale,
			Turbulence:    turbulence,
			TurbulenceSet: true,
			VeinSharpness: sharpness,
			BaseColor:     baseColor,
			VeinColor:     veinColor,
			HeightMap:     heightMap,
			Seed:          seed,
		}

		report, err := media.GenerateTexMarbleFile(out, opts)
		if err != nil {
			return err
		}

		doc := tmrbResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texmarble"},
			TexMarbleReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, heightmap=%v, luma=%.4f, contrast=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.HeightMap, report.MeanLuminance, report.ContrastStdDev)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmrbCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmrbCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
