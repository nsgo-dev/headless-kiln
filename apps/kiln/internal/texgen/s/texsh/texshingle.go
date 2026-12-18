package texsh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexshingleCommand = &clikit.Command{
	Name:    "texshingle",
	Summary: "Synthesize seamless procedural cedar wood shake, Victorian fish-scale, asphalt, mossy cabin, and diamond slate roof shingle PBR textures",
	Define:  tshgDefine,
}

type tshgResult struct {
	clikit.Result
	media.TexShingleReport
}

func tshgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out           string
		outAlbedo     string
		outNormal     string
		outRoughness  string
		outHeight     string
		outAO         string
		width         int
		height        int
		presetStr     string
		modeStr       string
		rows          int
		cols          int
		overlap       float64
		grainStrength float64
		weathering    float64
		mossAmount    float64
		seed          int64
		asJSON        bool
	)

	fs.StringVar(&out, "o", "", "output primary shingle texture PNG `file` (required)")
	fs.StringVar(&outAlbedo, "out-albedo", "", "optional companion albedo PNG `file`")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.IntVar(&width, "width", media.DefaultTexShingleWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexShingleDim, media.MaxTexShingleDim))
	fs.IntVar(&height, "height", media.DefaultTexShingleHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexShingleDim, media.MaxTexShingleDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexShinglePreset), "shingle material and geometry `preset` ("+strings.Join(media.ListTexShinglePresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexShingleMode), "primary output channel `mode` ("+strings.Join(media.ListTexShingleModes(), ", ")+")")
	fs.IntVar(&rows, "rows", media.DefaultTexShingleRows, fmt.Sprintf("shingle course `rows` across Y (%d..%d)", media.MinTexShingleRows, media.MaxTexShingleRows))
	fs.IntVar(&cols, "cols", media.DefaultTexShingleCols, fmt.Sprintf("shingle `columns` across X (%d..%d)", media.MinTexShingleCols, media.MaxTexShingleCols))
	fs.Float64Var(&overlap, "overlap", media.DefaultTexShingleOverlap, fmt.Sprintf("course overhang `overlap` fraction (%g..%g)", media.MinTexShingleOverlap, media.MaxTexShingleOverlap))
	fs.Float64Var(&grainStrength, "grain-strength", media.DefaultTexShingleGrainStrength, fmt.Sprintf("wood grain, mineral grit, or slate cleavage `intensity` (%g..%g)", media.MinTexShingleGrainStrength, media.MaxTexShingleGrainStrength))
	fs.Float64Var(&weathering, "weathering", media.DefaultTexShingleWeathering, fmt.Sprintf("surface aging, fading, and edge wear `amount` (%g..%g)", media.MinTexShingleWeathering, media.MaxTexShingleWeathering))
	fs.Float64Var(&mossAmount, "moss-amount", media.DefaultTexShingleMossAmount, fmt.Sprintf("damp moss and lichen growth `amount` under overhangs (%g..%g)", media.MinTexShingleMossAmount, media.MaxTexShingleMossAmount))
	fs.Int64Var(&seed, "seed", media.DefaultTexShingleSeed, "deterministic integer `seed` for shingle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texshingle takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texshingle requires -o <output.png>")
		}

		preset, err := media.ParseTexShinglePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexShingleMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tshgCheckIntRange("width", width, media.MinTexShingleDim, media.MaxTexShingleDim); err != nil {
			return err
		}
		if err := tshgCheckIntRange("height", height, media.MinTexShingleDim, media.MaxTexShingleDim); err != nil {
			return err
		}
		if err := tshgCheckIntRange("rows", rows, media.MinTexShingleRows, media.MaxTexShingleRows); err != nil {
			return err
		}
		if err := tshgCheckIntRange("cols", cols, media.MinTexShingleCols, media.MaxTexShingleCols); err != nil {
			return err
		}
		if err := tshgCheckFloatRange("overlap", overlap, media.MinTexShingleOverlap, media.MaxTexShingleOverlap); err != nil {
			return err
		}
		if err := tshgCheckFloatRange("grain-strength", grainStrength, media.MinTexShingleGrainStrength, media.MaxTexShingleGrainStrength); err != nil {
			return err
		}
		if err := tshgCheckFloatRange("weathering", weathering, media.MinTexShingleWeathering, media.MaxTexShingleWeathering); err != nil {
			return err
		}
		if err := tshgCheckFloatRange("moss-amount", mossAmount, media.MinTexShingleMossAmount, media.MaxTexShingleMossAmount); err != nil {
			return err
		}

		opts := media.TexShingleOptions{
			Width:            width,
			Height:           height,
			Preset:           preset,
			Mode:             mode,
			Rows:             rows,
			Cols:             cols,
			Overlap:          overlap,
			GrainStrength:    grainStrength,
			GrainStrengthSet: true,
			Weathering:       weathering,
			WeatheringSet:    true,
			MossAmount:       mossAmount,
			MossAmountSet:    true,
			Seed:             seed,
		}
		outputs := media.TexShingleOutputs{
			Primary:   out,
			Albedo:    outAlbedo,
			Normal:    outNormal,
			Roughness: outRoughness,
			Height:    outHeight,
			AO:        outAO,
		}

		report, err := media.GenerateTexShingleFiles(outputs, opts)
		if err != nil {
			return err
		}

		doc := tshgResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texshingle"},
			TexShingleReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, grid=%dx%d, overlap=%.2f, seed=%d, luma=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Cols, report.Rows, report.Overlap, report.Seed,
				report.MeanLuminance, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tshgCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tshgCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
