package texst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexstuccoCommand = &clikit.Command{
	Name:    "texstucco",
	Summary: "Synthesize seamless procedural Mediterranean lime plaster, Tuscan terracotta stucco, desert adobe clay, weathered render, and Venetian marmorino PBR textures; kiln gen tex plaster makes cracked and broken wall plaster",
	Define:  tstcDefine,
	Out:     clikit.OutByStyle,
}

type tstcResult struct {
	clikit.Result
	mediatexthatch.TexStuccoReport
}

func tstcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outNormal    string
		outRoughness string
		outHeight    string
		outAO        string
		width        int
		height       int
		presetStr    string
		modeStr      string
		scale        float64
		trowel       float64
		grit         float64
		cracks       float64
		weathering   float64
		seed         int64
		repeat       int
		tint         string
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary stucco texture PNG `file`; with lime-stucco, sunbaked-adobe and peeling, "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.IntVar(&width, "width", mediatexthatch.DefaultTexStuccoWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexthatch.MinTexStuccoDim, mediatexthatch.MaxTexStuccoDim))
	fs.IntVar(&height, "height", mediatexthatch.DefaultTexStuccoHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexthatch.MinTexStuccoDim, mediatexthatch.MaxTexStuccoDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexthatch.MinTexStuccoDim, mediatexthatch.MaxTexStuccoDim)
	fs.StringVar(&presetStr, "style", string(mediatexthatch.DefaultTexStuccoPreset), "stucco material `style` ("+strings.Join(mediatexthatch.ListTexStuccoPresets(), ", ")+"), or one that writes five maps: lime-stucco (troweled Mediterranean lime stucco), sunbaked-adobe (sun-baked adobe plaster) or peeling (peeling painted colonial wall)")
	fs.StringVar(&modeStr, "mode", string(mediatexthatch.DefaultTexStuccoMode), "primary output channel `mode` ("+strings.Join(mediatexthatch.ListTexStuccoModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexthatch.DefaultTexStuccoScale, fmt.Sprintf("spatial pattern repeat `scale` (%g..%g)", mediatexthatch.MinTexStuccoScale, mediatexthatch.MaxTexStuccoScale))
	fs.Float64Var(&trowel, "trowel", mediatexthatch.DefaultTexStuccoTrowelStrength, fmt.Sprintf("hand-trowel sweep relief `strength` (%g..%g)", mediatexthatch.MinTexStuccoTrowelStrength, mediatexthatch.MaxTexStuccoTrowelStrength))
	fs.Float64Var(&grit, "grit", mediatexthatch.DefaultTexStuccoGrit, fmt.Sprintf("fine mineral sand `grit` intensity (%g..%g)", mediatexthatch.MinTexStuccoGrit, mediatexthatch.MaxTexStuccoGrit))
	fs.Float64Var(&cracks, "cracks", mediatexthatch.DefaultTexStuccoCrackDensity, fmt.Sprintf("hairline and shrinkage `crack` density (%g..%g)", mediatexthatch.MinTexStuccoCrackDensity, mediatexthatch.MaxTexStuccoCrackDensity))
	fs.Float64Var(&weathering, "weathering", mediatexthatch.DefaultTexStuccoWeathering, fmt.Sprintf("patina, staining, and flaking `weathering` intensity (%g..%g; %g by default with lime-stucco, sunbaked-adobe and peeling)", mediatexthatch.MinTexStuccoWeathering, mediatexthatch.MaxTexStuccoWeathering, tstcwDefaultWear))
	fs.Int64Var(&seed, "seed", mediatexthatch.DefaultTexStuccoSeed, fmt.Sprintf("deterministic integer `seed` (%d by default with lime-stucco, sunbaked-adobe and peeling)", tstcwDefaultSeed))
	fs.IntVar(&repeat, "repeat", tstcwDefaultRepeat, fmt.Sprintf("with lime-stucco, sunbaked-adobe and peeling, macro plaster pattern `repeat` count per tile (%d..%d)", tstcwMinRepeat, tstcwMaxRepeat))
	fs.StringVar(&tint, "tint", "", "with lime-stucco, sunbaked-adobe and peeling, optional base plaster tint `#RRGGBB` hex color override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex stucco takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex stucco requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := clikit.CheckTextureOut(out, tstcWallPresets[strings.ToLower(strings.TrimSpace(presetStr))] != ""); err != nil {
			return err
		}
		if key := strings.ToLower(strings.TrimSpace(presetStr)); tstcWallPresets[key] != "" {
			for _, name := range tstcOwnOnly {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -style %s", name, key)
				}
			}
			size := &clikit.Size{W: tstcwDefaultSize, H: tstcwDefaultSize}
			if set["size"] {
				size.W, size.H = width, height
			}
			return tstcwRun(a, set, strings.TrimSpace(out), key, size, repeat, tint, weathering, seed, asJSON)
		}
		for _, name := range []string{"repeat", "tint"} {
			if set[name] {
				return clikit.Usagef("-%s applies to -style %s only", name, strings.Join(tstcWallNames, ", "))
			}
		}

		preset, err := mediatexthatch.ParseTexStuccoPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style: %v, or %s", err, strings.Join(tstcWallNames, ", "))
		}
		mode, err := mediatexthatch.ParseTexStuccoMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tstcCheckIntRange("width", width, mediatexthatch.MinTexStuccoDim, mediatexthatch.MaxTexStuccoDim); err != nil {
			return err
		}
		if err := tstcCheckIntRange("height", height, mediatexthatch.MinTexStuccoDim, mediatexthatch.MaxTexStuccoDim); err != nil {
			return err
		}
		if err := tstcCheckFloatRange("scale", scale, mediatexthatch.MinTexStuccoScale, mediatexthatch.MaxTexStuccoScale); err != nil {
			return err
		}
		if err := tstcCheckFloatRange("trowel", trowel, mediatexthatch.MinTexStuccoTrowelStrength, mediatexthatch.MaxTexStuccoTrowelStrength); err != nil {
			return err
		}
		if err := tstcCheckFloatRange("grit", grit, mediatexthatch.MinTexStuccoGrit, mediatexthatch.MaxTexStuccoGrit); err != nil {
			return err
		}
		if err := tstcCheckFloatRange("cracks", cracks, mediatexthatch.MinTexStuccoCrackDensity, mediatexthatch.MaxTexStuccoCrackDensity); err != nil {
			return err
		}
		if err := tstcCheckFloatRange("weathering", weathering, mediatexthatch.MinTexStuccoWeathering, mediatexthatch.MaxTexStuccoWeathering); err != nil {
			return err
		}

		opts := mediatexthatch.TexStuccoOptions{
			Width:             width,
			Height:            height,
			Preset:            preset,
			Mode:              mode,
			Scale:             scale,
			TrowelStrength:    trowel,
			TrowelStrengthSet: true,
			Grit:              grit,
			GritSet:           true,
			CrackDensity:      cracks,
			CrackDensitySet:   true,
			Weathering:        weathering,
			WeatheringSet:     true,
			Seed:              seed,
		}

		outputs := mediatexthatch.TexStuccoOutputs{
			Primary:   out,
			Normal:    outNormal,
			Roughness: outRoughness,
			Height:    outHeight,
			AO:        outAO,
		}

		report, err := mediatexthatch.GenerateTexStuccoFiles(outputs, opts)
		if err != nil {
			return err
		}

		doc := tstcResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texstucco"},
			TexStuccoReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%g, trowel=%.2f, grit=%.2f, cracks=%.2f, weathering=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.TrowelStrength, report.Grit, report.CrackDensity,
				report.Weathering, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tstcCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tstcCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
