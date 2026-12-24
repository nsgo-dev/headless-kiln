package texsa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var TexsatinCommand = &clikit.Command{
	Name:    "texsatin",
	Summary: "Synthesize seamless procedural bridal champagne silk satin, draped crimson gown satin, kimono brocade, shot-silk taffeta, and quilted satin PBR textures",
	Define:  tsatDefine,
}

type tsatResult struct {
	clikit.Result
	mediasprite.TexSatinReport
}

func tsatDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width         int
		height        int
		presetStr     string
		modeStr       string
		scale         float64
		threadDensity int
		sheen         float64
		foldDepth     float64
		quiltSize     int
		seed          int64
		out           string
		outNormal     string
		outRoughness  string
		outHeight     string
		outAO         string
		asJSON        bool
	)

	fs.IntVar(&width, "width", mediasprite.DefaultTexSatinWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediasprite.MinTexSatinDim, mediasprite.MaxTexSatinDim))
	fs.IntVar(&height, "height", mediasprite.DefaultTexSatinHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediasprite.MinTexSatinDim, mediasprite.MaxTexSatinDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediasprite.MinTexSatinDim, mediasprite.MaxTexSatinDim)
	fs.StringVar(&presetStr, "preset", string(mediasprite.DefaultTexSatinPreset), "silk satin material `preset` ("+strings.Join(mediasprite.ListTexSatinPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediasprite.DefaultTexSatinMode), "primary output PBR channel `mode` ("+strings.Join(mediasprite.ListTexSatinModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediasprite.DefaultTexSatinScale, fmt.Sprintf("drape and motif tiling `scale` multiplier (%g..%g)", mediasprite.MinTexSatinScale, mediasprite.MaxTexSatinScale))
	fs.IntVar(&threadDensity, "thread-density", mediasprite.DefaultTexSatinThreadDensity, fmt.Sprintf("satin warp/weft thread `density` per tile (%d..%d)", mediasprite.MinTexSatinThreadDensity, mediasprite.MaxTexSatinThreadDensity))
	fs.Float64Var(&sheen, "sheen", mediasprite.DefaultTexSatinSheen, fmt.Sprintf("directional silk luster and specular `sheen` (%g..%g)", mediasprite.MinTexSatinSheen, mediasprite.MaxTexSatinSheen))
	fs.Float64Var(&foldDepth, "fold-depth", mediasprite.DefaultTexSatinFoldDepth, fmt.Sprintf("drape fold and pillow puff `depth` (%g..%g)", mediasprite.MinTexSatinFoldDepth, mediasprite.MaxTexSatinFoldDepth))
	fs.IntVar(&quiltSize, "quilt-size", mediasprite.DefaultTexSatinQuiltSize, fmt.Sprintf("diamond quilt or kimono motif cell `count` per tile (%d..%d)", mediasprite.MinTexSatinQuiltSize, mediasprite.MaxTexSatinQuiltSize))
	fs.Int64Var(&seed, "seed", mediasprite.DefaultTexSatinSeed, "deterministic integer `seed` for drape and weave variation")
	fs.StringVar(&out, "o", "", "output primary satin PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale displacement/height map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex satin takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex satin requires -o <output.png>")
		}

		preset, err := mediasprite.ParseTexSatinPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := mediasprite.ParseTexSatinMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tsatCheckIntRange("width", width, mediasprite.MinTexSatinDim, mediasprite.MaxTexSatinDim); err != nil {
			return err
		}
		if err := tsatCheckIntRange("height", height, mediasprite.MinTexSatinDim, mediasprite.MaxTexSatinDim); err != nil {
			return err
		}
		if err := tsatCheckFloatRange("scale", scale, mediasprite.MinTexSatinScale, mediasprite.MaxTexSatinScale); err != nil {
			return err
		}
		if err := tsatCheckIntRange("thread-density", threadDensity, mediasprite.MinTexSatinThreadDensity, mediasprite.MaxTexSatinThreadDensity); err != nil {
			return err
		}
		if err := tsatCheckFloatRange("sheen", sheen, mediasprite.MinTexSatinSheen, mediasprite.MaxTexSatinSheen); err != nil {
			return err
		}
		if err := tsatCheckFloatRange("fold-depth", foldDepth, mediasprite.MinTexSatinFoldDepth, mediasprite.MaxTexSatinFoldDepth); err != nil {
			return err
		}
		if err := tsatCheckIntRange("quilt-size", quiltSize, mediasprite.MinTexSatinQuiltSize, mediasprite.MaxTexSatinQuiltSize); err != nil {
			return err
		}

		opts := mediasprite.TexSatinOptions{
			Width:         width,
			Height:        height,
			Preset:        preset,
			Mode:          mode,
			Scale:         scale,
			ThreadDensity: threadDensity,
			Sheen:         sheen,
			FoldDepth:     foldDepth,
			QuiltSize:     quiltSize,
			Seed:          seed,
			OutNormal:     outNormal,
			OutRoughness:  outRoughness,
			OutHeight:     outHeight,
			OutAO:         outAO,
		}

		report, err := mediasprite.GenerateSatinFile(out, opts)
		if err != nil {
			return err
		}

		doc := tsatResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texsatin"},
			TexSatinReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, mode=%s, scale=%.2f, sheen=%.2f, fold=%.2f, rough=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.Mode,
				report.Scale, report.Sheen, report.FoldDepth, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsatCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsatCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
