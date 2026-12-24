package texsc

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var TexscratchesCommand = &clikit.Command{
	Name:    "texscratches",
	Summary: "Synthesize seamless tileable procedural micro-scratches, weapon gouges, brushed wear, and spiderweb impact crack PBR masks",
	Define:  tscrDefine,
}

type tscrResult struct {
	clikit.Result
	mediasprite.TexScratchesReport
}

func tscrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		count     int
		minLen    float64
		maxLen    float64
		lineWidth float64
		curvature float64
		angle     float64
		spread    float64
		invert    bool
		alphaMask bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediasprite.DefaultTexScratchesWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediasprite.MinTexScratchesDim, mediasprite.MaxTexScratchesDim))
	fs.IntVar(&height, "height", mediasprite.DefaultTexScratchesHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediasprite.MinTexScratchesDim, mediasprite.MaxTexScratchesDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediasprite.MinTexScratchesDim, mediasprite.MaxTexScratchesDim)
	fs.StringVar(&modeStr, "mode", string(mediasprite.DefaultTexScratchesMode), "scratch synthesis `mode` ("+strings.Join(mediasprite.ListTexScratchesModes(), ", ")+")")
	fs.IntVar(&count, "count", mediasprite.DefaultTexScratchesCount, fmt.Sprintf("number of scratches or crack branches `N` (%d..%d)", mediasprite.MinTexScratchesCount, mediasprite.MaxTexScratchesCount))
	fs.Float64Var(&minLen, "min-len", mediasprite.DefaultTexScratchesMinLength, "minimum stroke `length` as fraction of image diagonal (0..1]")
	fs.Float64Var(&maxLen, "max-len", mediasprite.DefaultTexScratchesMaxLength, "maximum stroke `length` as fraction of image diagonal (0..1]")
	fs.Float64Var(&lineWidth, "line-width", mediasprite.DefaultTexScratchesLineWidth, fmt.Sprintf("peak scratch stroke `width` in pixels (%g..%g)", mediasprite.MinTexScratchesLineWidth, mediasprite.MaxTexScratchesLineWidth))
	fs.Float64Var(&curvature, "curvature", mediasprite.DefaultTexScratchesCurvature, fmt.Sprintf("quadratic Bezier arc `bend` (%g..%g)", mediasprite.MinTexScratchesCurvature, mediasprite.MaxTexScratchesCurvature))
	fs.Float64Var(&angle, "angle", mediasprite.DefaultTexScratchesAngle, "preferred orientation in `degrees` (used in directional mode)")
	fs.Float64Var(&spread, "spread", mediasprite.DefaultTexScratchesSpread, fmt.Sprintf("angular `spread` in degrees for directional mode (%g..%g)", mediasprite.MinTexScratchesSpread, mediasprite.MaxTexScratchesSpread))
	fs.BoolVar(&invert, "invert", false, "output dark scratches on white background instead of bright scratches on black")
	fs.BoolVar(&alphaMask, "alpha-mask", false, "output transparent-background PNG where scratch intensity drives alpha")
	fs.Int64Var(&seed, "seed", mediasprite.DefaultTexScratchesSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output scratches texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex scratches takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex scratches requires -o <output.png>")
		}

		mode, err := mediasprite.ParseTexScratchesMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tscrCheckIntRange("width", width, mediasprite.MinTexScratchesDim, mediasprite.MaxTexScratchesDim); err != nil {
			return err
		}
		if err := tscrCheckIntRange("height", height, mediasprite.MinTexScratchesDim, mediasprite.MaxTexScratchesDim); err != nil {
			return err
		}
		if err := tscrCheckIntRange("count", count, mediasprite.MinTexScratchesCount, mediasprite.MaxTexScratchesCount); err != nil {
			return err
		}
		if math.IsNaN(minLen) || math.IsInf(minLen, 0) || minLen <= 0 || minLen > mediasprite.MaxTexScratchesLength {
			return clikit.Usagef("-min-len must be in (0, %g], got %v", mediasprite.MaxTexScratchesLength, minLen)
		}
		if math.IsNaN(maxLen) || math.IsInf(maxLen, 0) || maxLen <= 0 || maxLen > mediasprite.MaxTexScratchesLength {
			return clikit.Usagef("-max-len must be in (0, %g], got %v", mediasprite.MaxTexScratchesLength, maxLen)
		}
		if minLen > maxLen {
			return clikit.Usagef("-min-len (%v) must be <= -max-len (%v)", minLen, maxLen)
		}
		if err := tscrCheckFloatRange("line-width", lineWidth, mediasprite.MinTexScratchesLineWidth, mediasprite.MaxTexScratchesLineWidth); err != nil {
			return err
		}
		if err := tscrCheckFloatRange("curvature", curvature, mediasprite.MinTexScratchesCurvature, mediasprite.MaxTexScratchesCurvature); err != nil {
			return err
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if err := tscrCheckFloatRange("spread", spread, mediasprite.MinTexScratchesSpread, mediasprite.MaxTexScratchesSpread); err != nil {
			return err
		}

		opts := mediasprite.TexScratchesOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Count:        count,
			MinLength:    minLen,
			MaxLength:    maxLen,
			LineWidth:    lineWidth,
			Curvature:    curvature,
			CurvatureSet: true,
			Angle:        angle,
			Spread:       spread,
			SpreadSet:    true,
			Invert:       invert,
			AlphaMask:    alphaMask,
			Seed:         seed,
		}

		report, err := mediasprite.GenerateTexScratchesFile(out, opts)
		if err != nil {
			return err
		}

		doc := tscrResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texscratches"},
			TexScratchesReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, count=%d, coverage=%.4f, mean=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Count,
				report.CoverageFraction, report.MeanIntensity, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tscrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tscrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
