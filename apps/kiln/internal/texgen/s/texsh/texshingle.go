package texsh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexshingleCommand = &clikit.Command{
	Name:    "texshingle",
	Summary: "Synthesize seamless procedural cedar wood shake, asphalt, mossy cabin and diamond slate roof shingles, or five PBR maps of weathered split-cedar shakes, tapered red-cedar shingles and moss-crested scalloped wood shingles; kiln gen tex roof makes other roof coverings",
	Define:  tshgDefine,
	Out:     clikit.OutByStyle,
}

type tshgResult struct {
	clikit.Result
	mediatexspecaa.TexShingleReport
}

// tshgVariants are the generators merged into gen tex shingle.
var tshgVariants = []clikit.Variant{twdshVariant}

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

	fs.StringVar(&out, "o", "", "output primary shingle texture PNG `file`; with a style other than "+strings.Join(tshgPresets(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outAlbedo, "out-albedo", "", "optional companion albedo PNG `file`")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.IntVar(&width, "width", mediatexspecaa.DefaultTexShingleWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexspecaa.MinTexShingleDim, mediatexspecaa.MaxTexShingleDim))
	fs.IntVar(&height, "height", mediatexspecaa.DefaultTexShingleHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexspecaa.MinTexShingleDim, mediatexspecaa.MaxTexShingleDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexspecaa.MinTexShingleDim, mediatexspecaa.MaxTexShingleDim)
	fs.StringVar(&presetStr, "style", string(mediatexspecaa.DefaultTexShinglePreset), "shingle material and geometry `style` ("+strings.Join(tshgPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediatexspecaa.DefaultTexShingleMode), "primary output channel `mode` ("+strings.Join(mediatexspecaa.ListTexShingleModes(), ", ")+")")
	fs.IntVar(&rows, "rows", mediatexspecaa.DefaultTexShingleRows, fmt.Sprintf("shingle course `rows` across Y (%d..%d)", mediatexspecaa.MinTexShingleRows, mediatexspecaa.MaxTexShingleRows))
	fs.IntVar(&cols, "cols", mediatexspecaa.DefaultTexShingleCols, fmt.Sprintf("shingle `columns` across X (%d..%d)", mediatexspecaa.MinTexShingleCols, mediatexspecaa.MaxTexShingleCols))
	fs.Float64Var(&overlap, "overlap", mediatexspecaa.DefaultTexShingleOverlap, fmt.Sprintf("course overhang `overlap` fraction (%g..%g)", mediatexspecaa.MinTexShingleOverlap, mediatexspecaa.MaxTexShingleOverlap))
	fs.Float64Var(&grainStrength, "grain-strength", mediatexspecaa.DefaultTexShingleGrainStrength, fmt.Sprintf("wood grain, mineral grit, or slate cleavage `intensity` (%g..%g)", mediatexspecaa.MinTexShingleGrainStrength, mediatexspecaa.MaxTexShingleGrainStrength))
	fs.Float64Var(&weathering, "weathering", mediatexspecaa.DefaultTexShingleWeathering, fmt.Sprintf("surface aging, fading, and edge wear `amount` (%g..%g)", mediatexspecaa.MinTexShingleWeathering, mediatexspecaa.MaxTexShingleWeathering))
	fs.Float64Var(&mossAmount, "moss-amount", mediatexspecaa.DefaultTexShingleMossAmount, fmt.Sprintf("damp moss and lichen growth `amount` under overhangs (%g..%g)", mediatexspecaa.MinTexShingleMossAmount, mediatexspecaa.MaxTexShingleMossAmount))
	fs.Int64Var(&seed, "seed", mediatexspecaa.DefaultTexShingleSeed, "deterministic integer `seed` for shingle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tshgVariants...)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := clikit.CheckTextureOut(out, false); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex shingle takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex shingle requires -o <output.png>")
		}

		preset, err := mediatexspecaa.ParseTexShinglePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(tshgPresets(), tshgVariants...), ", "), presetStr)
		}
		if preset == mediatexspecaa.TexShinglePresetFishscale {
			return clikit.Usagef("-style fishscale moved to kiln gen tex roof -mode fishscale, where -mode is -channel, -weathering is -wear and -moss-amount is -moss")
		}
		mode, err := mediatexspecaa.ParseTexShingleMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tshgCheckIntRange("width", width, mediatexspecaa.MinTexShingleDim, mediatexspecaa.MaxTexShingleDim); err != nil {
			return err
		}
		if err := tshgCheckIntRange("height", height, mediatexspecaa.MinTexShingleDim, mediatexspecaa.MaxTexShingleDim); err != nil {
			return err
		}
		if err := tshgCheckIntRange("rows", rows, mediatexspecaa.MinTexShingleRows, mediatexspecaa.MaxTexShingleRows); err != nil {
			return err
		}
		if err := tshgCheckIntRange("cols", cols, mediatexspecaa.MinTexShingleCols, mediatexspecaa.MaxTexShingleCols); err != nil {
			return err
		}
		if err := tshgCheckFloatRange("overlap", overlap, mediatexspecaa.MinTexShingleOverlap, mediatexspecaa.MaxTexShingleOverlap); err != nil {
			return err
		}
		if err := tshgCheckFloatRange("grain-strength", grainStrength, mediatexspecaa.MinTexShingleGrainStrength, mediatexspecaa.MaxTexShingleGrainStrength); err != nil {
			return err
		}
		if err := tshgCheckFloatRange("weathering", weathering, mediatexspecaa.MinTexShingleWeathering, mediatexspecaa.MaxTexShingleWeathering); err != nil {
			return err
		}
		if err := tshgCheckFloatRange("moss-amount", mossAmount, mediatexspecaa.MinTexShingleMossAmount, mediatexspecaa.MaxTexShingleMossAmount); err != nil {
			return err
		}

		opts := mediatexspecaa.TexShingleOptions{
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
		outputs := mediatexspecaa.TexShingleOutputs{
			Primary:   out,
			Albedo:    outAlbedo,
			Normal:    outNormal,
			Roughness: outRoughness,
			Height:    outHeight,
			AO:        outAO,
		}

		report, err := mediatexspecaa.GenerateTexShingleFiles(outputs, opts)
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

// tshgPresets lists the -style values shingle still draws; fishscale moved to kiln gen tex roof -mode fishscale.
func tshgPresets() []string {
	var presets []string
	for _, p := range mediatexspecaa.ListTexShinglePresets() {
		if p != string(mediatexspecaa.TexShinglePresetFishscale) {
			presets = append(presets, p)
		}
	}
	return presets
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
