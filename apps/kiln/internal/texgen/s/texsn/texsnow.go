package texsn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexsnowCommand = &clikit.Command{
	Name:    "texsnow",
	Summary: "Synthesize seamless tileable procedural fresh powder snow, wind-swept alpine drifts, packed trail footprints and road slush, or five PBR maps of tire tracks, groomed corduroy, a boot-trampled trail, wind-sculpted snowdrifts, sun crust and trodden slush",
	Define:  tsnwDefine,
	Out:     clikit.OutByStyle,
}

type tsnwResult struct {
	clikit.Result
	mediatexspecaa.TexSnowReport
}

// tsnwVariants are the generators merged into gen tex snow.
var tsnwVariants = []clikit.Variant{tsntkVariant, tsndfVariant}

func tsnwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		sparkle   float64
		depth     float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediatexspecaa.DefaultTexSnowWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexspecaa.MinTexSnowDim, mediatexspecaa.MaxTexSnowDim))
	fs.IntVar(&height, "height", mediatexspecaa.DefaultTexSnowHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexspecaa.MinTexSnowDim, mediatexspecaa.MaxTexSnowDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexspecaa.MinTexSnowDim, mediatexspecaa.MaxTexSnowDim)
	fs.StringVar(&modeStr, "mode", string(mediatexspecaa.DefaultTexSnowMode), "snow surface synthesis `mode` ("+strings.Join(mediatexspecaa.ListTexSnowModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexspecaa.DefaultTexSnowPreset), "snow lighting and color `finish` ("+strings.Join(mediatexspecaa.ListTexSnowPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexspecaa.DefaultTexSnowScale, fmt.Sprintf("integer periodic drift `frequency` for seamless tiling (%d..%d)", mediatexspecaa.MinTexSnowScale, mediatexspecaa.MaxTexSnowScale))
	fs.Float64Var(&sparkle, "sparkle", mediatexspecaa.DefaultTexSnowSparkle, fmt.Sprintf("crystalline ice-glint sparkle `density` (%g..%g)", mediatexspecaa.MinTexSnowSparkle, mediatexspecaa.MaxTexSnowSparkle))
	fs.Float64Var(&depth, "depth", mediatexspecaa.DefaultTexSnowDepth, fmt.Sprintf("shadow and height relief `contrast` (%g..%g)", mediatexspecaa.MinTexSnowDepth, mediatexspecaa.MaxTexSnowDepth))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (drift crests bright, shadow troughs and footprints dark)")
	fs.Int64Var(&seed, "seed", mediatexspecaa.DefaultTexSnowSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output snow texture PNG `file`; with a mode other than "+strings.Join(mediatexspecaa.ListTexSnowModes(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "mode", tsnwVariants...)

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
			return clikit.Usagef("gen tex snow takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex snow requires -o <output.png>")
		}

		mode, err := mediatexspecaa.ParseTexSnowMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexspecaa.ListTexSnowModes(), tsnwVariants...), ", "), modeStr)
		}
		preset, err := mediatexspecaa.ParseTexSnowPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tsnwCheckIntRange("width", width, mediatexspecaa.MinTexSnowDim, mediatexspecaa.MaxTexSnowDim); err != nil {
			return err
		}
		if err := tsnwCheckIntRange("height", height, mediatexspecaa.MinTexSnowDim, mediatexspecaa.MaxTexSnowDim); err != nil {
			return err
		}
		if err := tsnwCheckIntRange("scale", scale, mediatexspecaa.MinTexSnowScale, mediatexspecaa.MaxTexSnowScale); err != nil {
			return err
		}
		if err := tsnwCheckFloatRange("sparkle", sparkle, mediatexspecaa.MinTexSnowSparkle, mediatexspecaa.MaxTexSnowSparkle); err != nil {
			return err
		}
		if err := tsnwCheckFloatRange("depth", depth, mediatexspecaa.MinTexSnowDepth, mediatexspecaa.MaxTexSnowDepth); err != nil {
			return err
		}

		opts := mediatexspecaa.TexSnowOptions{
			Width:      width,
			Height:     height,
			Mode:       mode,
			Preset:     preset,
			Scale:      scale,
			Sparkle:    sparkle,
			SparkleSet: true,
			Depth:      depth,
			HeightMap:  heightMap,
			Seed:       seed,
		}

		report, err := mediatexspecaa.GenerateTexSnowFile(out, opts)
		if err != nil {
			return err
		}

		doc := tsnwResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texsnow"},
			TexSnowReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, sparkles=%d, heightmap=%t, meanLum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.SparklePixels, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsnwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsnwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
