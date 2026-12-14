package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texrustCommand = &command{
	name:    "texrust",
	summary: "Synthesize seamless tileable procedural iron rust, peeling industrial paint, copper verdigris patina, and rain-streak corrosion PBR textures",
	define:  trstDefine,
}

type trstResult struct {
	result
	media.TexRustReport
}

func trstDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		coverage  float64
		scale     int
		drips     float64
		baseColor string
		rustColor string
		maskOnly  bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexRustWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexRustDim, media.MaxTexRustDim))
	fs.IntVar(&height, "height", media.DefaultTexRustHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexRustDim, media.MaxTexRustDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexRustMode), "corrosion synthesis `mode` ("+strings.Join(media.ListTexRustModes(), ", ")+")")
	fs.Float64Var(&coverage, "coverage", media.DefaultTexRustCoverage, fmt.Sprintf("rust or corrosion `coverage` fraction (%g..%g)", media.MinTexRustCoverage, media.MaxTexRustCoverage))
	fs.IntVar(&scale, "scale", media.DefaultTexRustScale, fmt.Sprintf("base integer periodic `frequency` for seamless tiling (%d..%d)", media.MinTexRustScale, media.MaxTexRustScale))
	fs.Float64Var(&drips, "drips", media.DefaultTexRustDrips, fmt.Sprintf("vertical downward streak bleeding `intensity` (%g..%g)", media.MinTexRustDrips, media.MaxTexRustDrips))
	fs.StringVar(&baseColor, "base", "", "base metal or paint `#RRGGBB` hex color override (defaults to mode palette)")
	fs.StringVar(&rustColor, "rust", "", "primary oxide or patina `#RRGGBB` hex color override (defaults to mode palette)")
	fs.BoolVar(&maskOnly, "mask", false, "output grayscale corrosion/roughness mask (0=clean metal/paint, 255=heavy corrosion)")
	fs.Int64Var(&seed, "seed", media.DefaultTexRustSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output rust texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texrust takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texrust requires -o <output.png>")
		}

		mode, err := media.ParseTexRustMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if err := trstCheckIntRange("width", width, media.MinTexRustDim, media.MaxTexRustDim); err != nil {
			return err
		}
		if err := trstCheckIntRange("height", height, media.MinTexRustDim, media.MaxTexRustDim); err != nil {
			return err
		}
		if err := trstCheckFloatRange("coverage", coverage, media.MinTexRustCoverage, media.MaxTexRustCoverage); err != nil {
			return err
		}
		if err := trstCheckIntRange("scale", scale, media.MinTexRustScale, media.MaxTexRustScale); err != nil {
			return err
		}
		if err := trstCheckFloatRange("drips", drips, media.MinTexRustDrips, media.MaxTexRustDrips); err != nil {
			return err
		}

		opts := media.TexRustOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Coverage:  coverage,
			Scale:     scale,
			Drips:     drips,
			DripsSet:  true,
			BaseColor: baseColor,
			RustColor: rustColor,
			MaskOnly:  maskOnly,
			Seed:      seed,
		}

		report, err := media.GenerateTexRustFile(out, opts)
		if err != nil {
			return err
		}

		doc := trstResult{
			result:        result{Version: jsonVersion, Command: "texrust"},
			TexRustReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, mode=%s, coverage=%.2f, actualRust=%.4f, mask=%t, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Coverage,
				report.ActualRustFraction, report.MaskOnly, report.SeamlessEdgeDiff)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func trstCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func trstCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
