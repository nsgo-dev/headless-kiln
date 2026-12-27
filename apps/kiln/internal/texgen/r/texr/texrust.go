package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexrustCommand = &clikit.Command{
	Name:    "texrust",
	Summary: "Synthesize one seamless tileable colour texture of iron rust, peeling industrial paint, copper verdigris patina or rain-streak corrosion, or its corrosion mask with -mask; kiln gen tex copper makes more copper and bronze",
	Define:  trstDefine,
}

type trstResult struct {
	clikit.Result
	mediatexsandstone.TexRustReport
}

func trstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.IntVar(&width, "width", mediatexsandstone.DefaultTexRustWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexsandstone.MinTexRustDim, mediatexsandstone.MaxTexRustDim))
	fs.IntVar(&height, "height", mediatexsandstone.DefaultTexRustHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexsandstone.MinTexRustDim, mediatexsandstone.MaxTexRustDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexsandstone.MinTexRustDim, mediatexsandstone.MaxTexRustDim)
	fs.StringVar(&modeStr, "mode", string(mediatexsandstone.DefaultTexRustMode), "corrosion synthesis `mode` ("+strings.Join(mediatexsandstone.ListTexRustModes(), ", ")+")")
	fs.Float64Var(&coverage, "coverage", mediatexsandstone.DefaultTexRustCoverage, fmt.Sprintf("rust or corrosion `coverage` fraction (%g..%g)", mediatexsandstone.MinTexRustCoverage, mediatexsandstone.MaxTexRustCoverage))
	fs.IntVar(&scale, "scale", mediatexsandstone.DefaultTexRustScale, fmt.Sprintf("base integer periodic `frequency` for seamless tiling (%d..%d)", mediatexsandstone.MinTexRustScale, mediatexsandstone.MaxTexRustScale))
	fs.Float64Var(&drips, "drips", mediatexsandstone.DefaultTexRustDrips, fmt.Sprintf("vertical downward streak bleeding `intensity` (%g..%g)", mediatexsandstone.MinTexRustDrips, mediatexsandstone.MaxTexRustDrips))
	fs.StringVar(&baseColor, "base", "", "base metal or paint `#RRGGBB` hex color override (defaults to mode palette)")
	fs.StringVar(&rustColor, "rust", "", "primary oxide or patina `#RRGGBB` hex color override (defaults to mode palette)")
	fs.BoolVar(&maskOnly, "mask", false, "output grayscale corrosion/roughness mask (0=clean metal/paint, 255=heavy corrosion)")
	fs.Int64Var(&seed, "seed", mediatexsandstone.DefaultTexRustSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output rust texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex rust takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex rust requires -o <output.png>")
		}

		mode, err := mediatexsandstone.ParseTexRustMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := trstCheckIntRange("width", width, mediatexsandstone.MinTexRustDim, mediatexsandstone.MaxTexRustDim); err != nil {
			return err
		}
		if err := trstCheckIntRange("height", height, mediatexsandstone.MinTexRustDim, mediatexsandstone.MaxTexRustDim); err != nil {
			return err
		}
		if err := trstCheckFloatRange("coverage", coverage, mediatexsandstone.MinTexRustCoverage, mediatexsandstone.MaxTexRustCoverage); err != nil {
			return err
		}
		if err := trstCheckIntRange("scale", scale, mediatexsandstone.MinTexRustScale, mediatexsandstone.MaxTexRustScale); err != nil {
			return err
		}
		if err := trstCheckFloatRange("drips", drips, mediatexsandstone.MinTexRustDrips, mediatexsandstone.MaxTexRustDrips); err != nil {
			return err
		}

		opts := mediatexsandstone.TexRustOptions{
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

		report, err := mediatexsandstone.GenerateTexRustFile(out, opts)
		if err != nil {
			return err
		}

		doc := trstResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texrust"},
			TexRustReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, coverage=%.2f, actualRust=%.4f, mask=%t, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Coverage,
				report.ActualRustFraction, report.MaskOnly, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trstCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func trstCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
