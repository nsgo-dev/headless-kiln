package texbo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexboneCommand = &clikit.Command{
	Name:    "texbone",
	Summary: "Synthesize seamless procedural weathered bone, polished ivory, porous marrow, mineralized fossil, and catacomb ossuary PBR textures",
	Define:  tbonDefine,
}

type tbonResult struct {
	clikit.Result
	mediaexr.TexBoneReport
}

func tbonDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		presetStr    string
		modeStr      string
		scale        float64
		crackDensity float64
		porosity     float64
		aging        float64
		gloss        float64
		seed         int64
		out          string
		outNormal    string
		outRoughness string
		outHeight    string
		outAO        string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediaexr.DefaultTexBoneWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexBoneDim, mediaexr.MaxTexBoneDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexBoneHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexBoneDim, mediaexr.MaxTexBoneDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexBoneDim, mediaexr.MaxTexBoneDim)
	fs.StringVar(&presetStr, "preset", string(mediaexr.DefaultTexBonePreset), "bone material `preset` ("+strings.Join(mediaexr.ListTexBonePresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexBoneMode), "primary output PBR channel `mode` ("+strings.Join(mediaexr.ListTexBoneModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediaexr.DefaultTexBoneScale, fmt.Sprintf("feature tiling `scale` multiplier (%g..%g)", mediaexr.MinTexBoneScale, mediaexr.MaxTexBoneScale))
	fs.Float64Var(&crackDensity, "crack-density", mediaexr.DefaultTexBoneCrackDensity, fmt.Sprintf("desiccation crack or mineral vein `density` (%g..%g)", mediaexr.MinTexBoneCrackDensity, mediaexr.MaxTexBoneCrackDensity))
	fs.Float64Var(&porosity, "porosity", mediaexr.DefaultTexBonePorosity, fmt.Sprintf("cortical pitting and trabecular pore `level` (%g..%g)", mediaexr.MinTexBonePorosity, mediaexr.MaxTexBonePorosity))
	fs.Float64Var(&aging, "aging", mediaexr.DefaultTexBoneAging, fmt.Sprintf("weathering patina and crevice stain `level` (%g..%g)", mediaexr.MinTexBoneAging, mediaexr.MaxTexBoneAging))
	fs.Float64Var(&gloss, "gloss", mediaexr.DefaultTexBoneGloss, fmt.Sprintf("surface polish and sheen `level` (%g..%g)", mediaexr.MinTexBoneGloss, mediaexr.MaxTexBoneGloss))
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexBoneSeed, "deterministic integer `seed` for bone grain, cracks, and layout")
	fs.StringVar(&out, "o", "", "output bone PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion seamless tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion seamless grayscale roughness PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion seamless grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex bone takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex bone requires -o <output.png>")
		}

		preset, err := mediaexr.ParseTexBonePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := mediaexr.ParseTexBoneMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tbonCheckIntRange("width", width, mediaexr.MinTexBoneDim, mediaexr.MaxTexBoneDim); err != nil {
			return err
		}
		if err := tbonCheckIntRange("height", height, mediaexr.MinTexBoneDim, mediaexr.MaxTexBoneDim); err != nil {
			return err
		}
		if err := tbonCheckFloatRange("scale", scale, mediaexr.MinTexBoneScale, mediaexr.MaxTexBoneScale); err != nil {
			return err
		}
		if err := tbonCheckFloatRange("crack-density", crackDensity, mediaexr.MinTexBoneCrackDensity, mediaexr.MaxTexBoneCrackDensity); err != nil {
			return err
		}
		if err := tbonCheckFloatRange("porosity", porosity, mediaexr.MinTexBonePorosity, mediaexr.MaxTexBonePorosity); err != nil {
			return err
		}
		if err := tbonCheckFloatRange("aging", aging, mediaexr.MinTexBoneAging, mediaexr.MaxTexBoneAging); err != nil {
			return err
		}
		if err := tbonCheckFloatRange("gloss", gloss, mediaexr.MinTexBoneGloss, mediaexr.MaxTexBoneGloss); err != nil {
			return err
		}

		opts := mediaexr.TexBoneOptions{
			Width:        width,
			Height:       height,
			Preset:       preset,
			Mode:         mode,
			Scale:        scale,
			CrackDensity: crackDensity,
			Porosity:     porosity,
			Aging:        aging,
			Gloss:        gloss,
			Seed:         seed,
			OutNormal:    outNormal,
			OutRoughness: outRoughness,
			OutHeight:    outHeight,
			OutAO:        outAO,
		}

		report, err := mediaexr.GenerateBoneFile(out, opts)
		if err != nil {
			return err
		}

		doc := tbonResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texbone"},
			TexBoneReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbonCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbonCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
