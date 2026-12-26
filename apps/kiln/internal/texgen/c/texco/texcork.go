package texco

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var TexcorkCommand = &clikit.Command{
	Name:    "texcork",
	Summary: "Synthesize seamless procedural pressed corkboard, natural wine-stopper cork, smoked acoustic cork, raw cork-oak bark, and hexagonal cork tile PBR textures",
	Define:  tcrkDefine,
	Out:     clikit.OutByStyle,
}

type tcrkResult struct {
	clikit.Result
	mediatexdelight.TexCorkReport
}

func tcrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width          int
		height         int
		presetStr      string
		modeStr        string
		scale          float64
		grainSize      float64
		poreDepth      float64
		colorVariation float64
		wear           float64
		seed           int64
		out            string
		outNormal      string
		outRoughness   string
		outHeight      string
		outAO          string
		repeat         int
		tint           string
		asJSON         bool
	)

	fs.IntVar(&width, "width", mediatexdelight.DefaultTexCorkWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexdelight.MinTexCorkDim, mediatexdelight.MaxTexCorkDim))
	fs.IntVar(&height, "height", mediatexdelight.DefaultTexCorkHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexdelight.MinTexCorkDim, mediatexdelight.MaxTexCorkDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexdelight.MinTexCorkDim, mediatexdelight.MaxTexCorkDim)
	fs.StringVar(&presetStr, "style", string(mediatexdelight.DefaultTexCorkPreset), "cork material `style` ("+strings.Join(mediatexdelight.ListTexCorkPresets(), ", ")+"), or one that writes five maps beside -o: bulletin (pinned bulletin corkboard), floor-tiles (cork flooring tiles) or bark (raw cork bark)")
	fs.StringVar(&modeStr, "mode", string(mediatexdelight.DefaultTexCorkMode), "primary output PBR channel `mode` ("+strings.Join(mediatexdelight.ListTexCorkModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexdelight.DefaultTexCorkScale, fmt.Sprintf("pattern tiling frequency `scale` (%g..%g)", mediatexdelight.MinTexCorkScale, mediatexdelight.MaxTexCorkScale))
	fs.Float64Var(&grainSize, "grain-size", mediatexdelight.DefaultTexCorkGrainSize, fmt.Sprintf("cork granule or bark plate `size` multiplier (%g..%g)", mediatexdelight.MinTexCorkGrainSize, mediatexdelight.MaxTexCorkGrainSize))
	fs.Float64Var(&poreDepth, "pore-depth", mediatexdelight.DefaultTexCorkPoreDepth, fmt.Sprintf("lenticel pore, binder crevice, and fissure `depth` (%g..%g)", mediatexdelight.MinTexCorkPoreDepth, mediatexdelight.MaxTexCorkPoreDepth))
	fs.Float64Var(&colorVariation, "color-variation", mediatexdelight.DefaultTexCorkColorVariation, fmt.Sprintf("per-granule and per-tile tonal `variation` (%g..%g)", mediatexdelight.MinTexCorkColorVariation, mediatexdelight.MaxTexCorkColorVariation))
	fs.Float64Var(&wear, "wear", mediatexdelight.DefaultTexCorkWear, fmt.Sprintf("pin-hole, scuff, lichen, and chamfer `wear` (%g..%g; %g by default with bulletin, floor-tiles and bark)", mediatexdelight.MinTexCorkWear, mediatexdelight.MaxTexCorkWear, tcrkbDefaultWear))
	fs.Int64Var(&seed, "seed", mediatexdelight.DefaultTexCorkSeed, fmt.Sprintf("deterministic integer `seed` for cork granule and pore layout (%d by default with bulletin, floor-tiles and bark)", tcrkbDefaultSeed))
	fs.IntVar(&repeat, "repeat", tcrkbDefaultRepeat, fmt.Sprintf("with bulletin, floor-tiles and bark, tile or granule pattern `repeats` per tile (%d..%d)", tcrkbMinRepeat, tcrkbMaxRepeat))
	fs.StringVar(&tint, "tint", "natural", "with bulletin, floor-tiles and bark, cork color `tint` ("+strings.Join(tcrkbTints, ", ")+")")
	fs.StringVar(&out, "o", "", "output cork texture PNG `file`; with bulletin, floor-tiles and bark, "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex cork takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex cork requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := clikit.CheckTextureOut(out, tcrkBoardPresets[strings.ToLower(strings.TrimSpace(presetStr))] != ""); err != nil {
			return err
		}
		if key := strings.ToLower(strings.TrimSpace(presetStr)); tcrkBoardPresets[key] != "" {
			for _, name := range tcrkOwnOnly {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -style %s", name, key)
				}
			}
			size := &clikit.Size{W: tcrkbDefaultSize, H: tcrkbDefaultSize}
			if set["size"] {
				size.W, size.H = width, height
			}
			return tcrkbRun(a, set, strings.TrimSpace(out), key, size, repeat, tint, wear, seed, asJSON)
		}
		for _, name := range []string{"repeat", "tint"} {
			if set[name] {
				return clikit.Usagef("-%s applies to -style %s only", name, strings.Join(tcrkBoardNames, ", "))
			}
		}

		preset, err := mediatexdelight.ParseTexCorkPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style: %v, or %s", err, strings.Join(tcrkBoardNames, ", "))
		}
		mode, err := mediatexdelight.ParseTexCorkMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcrkCheckIntRange("width", width, mediatexdelight.MinTexCorkDim, mediatexdelight.MaxTexCorkDim); err != nil {
			return err
		}
		if err := tcrkCheckIntRange("height", height, mediatexdelight.MinTexCorkDim, mediatexdelight.MaxTexCorkDim); err != nil {
			return err
		}
		if err := tcrkCheckFloatRange("scale", scale, mediatexdelight.MinTexCorkScale, mediatexdelight.MaxTexCorkScale); err != nil {
			return err
		}
		if err := tcrkCheckFloatRange("grain-size", grainSize, mediatexdelight.MinTexCorkGrainSize, mediatexdelight.MaxTexCorkGrainSize); err != nil {
			return err
		}
		if err := tcrkCheckFloatRange("pore-depth", poreDepth, mediatexdelight.MinTexCorkPoreDepth, mediatexdelight.MaxTexCorkPoreDepth); err != nil {
			return err
		}
		if err := tcrkCheckFloatRange("color-variation", colorVariation, mediatexdelight.MinTexCorkColorVariation, mediatexdelight.MaxTexCorkColorVariation); err != nil {
			return err
		}
		if err := tcrkCheckFloatRange("wear", wear, mediatexdelight.MinTexCorkWear, mediatexdelight.MaxTexCorkWear); err != nil {
			return err
		}

		opts := mediatexdelight.TexCorkOptions{
			Width:          width,
			Height:         height,
			Preset:         preset,
			Mode:           mode,
			Scale:          scale,
			GrainSize:      grainSize,
			PoreDepth:      poreDepth,
			ColorVariation: colorVariation,
			Wear:           wear,
			Seed:           seed,
			OutNormal:      outNormal,
			OutRoughness:   outRoughness,
			OutHeight:      outHeight,
			OutAO:          outAO,
		}

		report, err := mediatexdelight.GenerateCorkFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcrkResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texcork"},
			TexCorkReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, grain=%.2f, pores=%.4f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.GrainSize, report.PoreFraction, report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
