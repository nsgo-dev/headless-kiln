package texch

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexchevronCommand = &clikit.Command{
	Name:    "texchevron",
	Summary: "Synthesize seamless procedural chevron oak parquet, industrial safety barrier, veined marble tile, woven textile, and sci-fi armor PBR textures",
	Define:  tchvDefine,
}

type tchvResult struct {
	clikit.Result
	media.TexChevronReport
}

func tchvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		presetStr    string
		modeStr      string
		cols         int
		rows         int
		angle        float64
		bevelWidth   float64
		wear         float64
		seed         int64
		out          string
		outNormal    string
		outRoughness string
		outHeight    string
		outAO        string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexChevronWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexChevronDim, media.MaxTexChevronDim))
	fs.IntVar(&height, "height", media.DefaultTexChevronHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexChevronDim, media.MaxTexChevronDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexChevronPreset), "chevron material `preset` ("+strings.Join(media.ListTexChevronPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexChevronMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexChevronModes(), ", ")+")")
	fs.IntVar(&cols, "cols", media.DefaultTexChevronCols, fmt.Sprintf("number of chevron V-column pairs across U `count` (%d..%d)", media.MinTexChevronCols, media.MaxTexChevronCols))
	fs.IntVar(&rows, "rows", media.DefaultTexChevronRows, fmt.Sprintf("number of chevron strips along V `count` (%d..%d)", media.MinTexChevronRows, media.MaxTexChevronRows))
	fs.Float64Var(&angle, "angle", media.DefaultTexChevronAngle, fmt.Sprintf("chevron V-seam slant `degrees` (%g..%g)", media.MinTexChevronAngle, media.MaxTexChevronAngle))
	fs.Float64Var(&bevelWidth, "bevel-width", media.DefaultTexChevronBevelWidth, fmt.Sprintf("seam and chamfer bevel `width` fraction (%g..%g)", media.MinTexChevronBevelWidth, media.MaxTexChevronBevelWidth))
	fs.Float64Var(&wear, "wear", media.DefaultTexChevronWear, fmt.Sprintf("scuff, chipping, and aging wear `intensity` (%g..%g)", media.MinTexChevronWear, media.MaxTexChevronWear))
	fs.Int64Var(&seed, "seed", media.DefaultTexChevronSeed, "deterministic integer `seed` for grain, veining, and wear variation")
	fs.StringVar(&out, "o", "", "primary output chevron PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texchevron takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texchevron requires -o <output.png>")
		}

		preset, err := media.ParseTexChevronPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexChevronMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tchvCheckIntRange("width", width, media.MinTexChevronDim, media.MaxTexChevronDim); err != nil {
			return err
		}
		if err := tchvCheckIntRange("height", height, media.MinTexChevronDim, media.MaxTexChevronDim); err != nil {
			return err
		}
		if err := tchvCheckIntRange("cols", cols, media.MinTexChevronCols, media.MaxTexChevronCols); err != nil {
			return err
		}
		if err := tchvCheckIntRange("rows", rows, media.MinTexChevronRows, media.MaxTexChevronRows); err != nil {
			return err
		}
		if err := tchvCheckFloatRange("angle", angle, media.MinTexChevronAngle, media.MaxTexChevronAngle); err != nil {
			return err
		}
		if err := tchvCheckFloatRange("bevel-width", bevelWidth, media.MinTexChevronBevelWidth, media.MaxTexChevronBevelWidth); err != nil {
			return err
		}
		if err := tchvCheckFloatRange("wear", wear, media.MinTexChevronWear, media.MaxTexChevronWear); err != nil {
			return err
		}

		opts := media.TexChevronOptions{
			Width:        width,
			Height:       height,
			Preset:       preset,
			Mode:         mode,
			Cols:         cols,
			Rows:         rows,
			Angle:        angle,
			BevelWidth:   bevelWidth,
			Wear:         wear,
			Seed:         seed,
			OutNormal:    outNormal,
			OutRoughness: outRoughness,
			OutHeight:    outHeight,
			OutAO:        outAO,
		}

		report, err := media.GenerateTexChevronFile(out, opts)
		if err != nil {
			return err
		}

		doc := tchvResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texchevron"},
			TexChevronReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, cols=%d, rows=%d, angle=%.1f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Cols, report.Rows, report.Angle, report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tchvCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tchvCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
