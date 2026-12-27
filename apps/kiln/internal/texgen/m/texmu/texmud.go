package texmu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmudCommand = &clikit.Command{
	Name:    "texmud",
	Summary: "Synthesize seamless tileable wet swamp mud, tire-rut dirt road, forest humus soil and rain-puddled clay, or five PBR maps of muddy ground with wheel ruts, a boot-churned trench or a marsh",
	Define:  tmudDefine,
	Out:     clikit.OutByStyle,
}

type tmudResult struct {
	clikit.Result
	mediatexnormal2height.TexMudReport
}

// tmudVariants are the generators merged into gen tex mud.
var tmudVariants = []clikit.Variant{tmdgdVariant}

func tmudDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		presetStr    string
		scale        int
		wetness      float64
		pebbles      float64
		heightMap    bool
		roughnessMap bool
		seed         int64
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexnormal2height.DefaultTexMudWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexnormal2height.MinTexMudDim, mediatexnormal2height.MaxTexMudDim))
	fs.IntVar(&height, "height", mediatexnormal2height.DefaultTexMudHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexnormal2height.MinTexMudDim, mediatexnormal2height.MaxTexMudDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexnormal2height.MinTexMudDim, mediatexnormal2height.MaxTexMudDim)
	fs.StringVar(&modeStr, "mode", string(mediatexnormal2height.DefaultTexMudMode), "mud terrain synthesis `mode` ("+strings.Join(mediatexnormal2height.ListTexMudModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexnormal2height.DefaultTexMudPreset), "soil color `finish` ("+strings.Join(mediatexnormal2height.ListTexMudPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexnormal2height.DefaultTexMudScale, fmt.Sprintf("integer periodic lump or rut `frequency` for seamless tiling (%d..%d)", mediatexnormal2height.MinTexMudScale, mediatexnormal2height.MaxTexMudScale))
	fs.Float64Var(&wetness, "wetness", mediatexnormal2height.DefaultTexMudWetness, fmt.Sprintf("water puddle flood `level` (%g..%g)", mediatexnormal2height.MinTexMudWetness, mediatexnormal2height.MaxTexMudWetness))
	fs.Float64Var(&pebbles, "pebbles", mediatexnormal2height.DefaultTexMudPebbles, fmt.Sprintf("embedded stone and grit `density` (%g..%g)", mediatexnormal2height.MinTexMudPebbles, mediatexnormal2height.MaxTexMudPebbles))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (puddle basins flat-dark, mud ridges bright)")
	fs.BoolVar(&roughnessMap, "roughness-map", false, "output grayscale PBR roughness map (water puddles smooth/dark, dry soil rough/bright)")
	fs.Int64Var(&seed, "seed", mediatexnormal2height.DefaultTexMudSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output mud texture PNG `file`; with a mode other than "+strings.Join(mediatexnormal2height.ListTexMudModes(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "mode", tmudVariants...)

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
			return clikit.Usagef("gen tex mud takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex mud requires -o <output.png>")
		}
		if heightMap && roughnessMap {
			return clikit.Usagef("-heightmap and -roughness-map are mutually exclusive")
		}

		mode, err := mediatexnormal2height.ParseTexMudMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexnormal2height.ListTexMudModes(), tmudVariants...), ", "), modeStr)
		}
		preset, err := mediatexnormal2height.ParseTexMudPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tmudCheckIntRange("width", width, mediatexnormal2height.MinTexMudDim, mediatexnormal2height.MaxTexMudDim); err != nil {
			return err
		}
		if err := tmudCheckIntRange("height", height, mediatexnormal2height.MinTexMudDim, mediatexnormal2height.MaxTexMudDim); err != nil {
			return err
		}
		if err := tmudCheckIntRange("scale", scale, mediatexnormal2height.MinTexMudScale, mediatexnormal2height.MaxTexMudScale); err != nil {
			return err
		}
		if err := tmudCheckFloatRange("wetness", wetness, mediatexnormal2height.MinTexMudWetness, mediatexnormal2height.MaxTexMudWetness); err != nil {
			return err
		}
		if err := tmudCheckFloatRange("pebbles", pebbles, mediatexnormal2height.MinTexMudPebbles, mediatexnormal2height.MaxTexMudPebbles); err != nil {
			return err
		}

		opts := mediatexnormal2height.TexMudOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Preset:       preset,
			Scale:        scale,
			Wetness:      wetness,
			WetnessSet:   true,
			Pebbles:      pebbles,
			PebblesSet:   true,
			HeightMap:    heightMap,
			RoughnessMap: roughnessMap,
			Seed:         seed,
		}

		report, err := mediatexnormal2height.GenerateTexMudFile(out, opts)
		if err != nil {
			return err
		}

		doc := tmudResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texmud"},
			TexMudReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, puddle=%.4f, heightmap=%t, roughness=%t, lum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset,
				report.Scale, report.PuddleFraction, report.HeightMap, report.RoughnessMap,
				report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmudCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmudCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
