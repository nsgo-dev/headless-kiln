package texsa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexsatinCommand = &clikit.Command{
	Name:    "texsatin",
	Summary: "Synthesize seamless procedural bridal champagne silk satin, draped crimson gown satin, kimono brocade, shot-silk taffeta, and quilted satin PBR textures",
	Define:  tsatDefine,
}

type tsatResult struct {
	clikit.Result
	media.TexSatinReport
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

	fs.IntVar(&width, "width", media.DefaultTexSatinWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexSatinDim, media.MaxTexSatinDim))
	fs.IntVar(&height, "height", media.DefaultTexSatinHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexSatinDim, media.MaxTexSatinDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexSatinPreset), "silk satin material `preset` ("+strings.Join(media.ListTexSatinPresets(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexSatinMode), "primary output PBR channel `mode` ("+strings.Join(media.ListTexSatinModes(), ", ")+")")
	fs.Float64Var(&scale, "scale", media.DefaultTexSatinScale, fmt.Sprintf("drape and motif tiling `scale` multiplier (%g..%g)", media.MinTexSatinScale, media.MaxTexSatinScale))
	fs.IntVar(&threadDensity, "thread-density", media.DefaultTexSatinThreadDensity, fmt.Sprintf("satin warp/weft thread `density` per tile (%d..%d)", media.MinTexSatinThreadDensity, media.MaxTexSatinThreadDensity))
	fs.Float64Var(&sheen, "sheen", media.DefaultTexSatinSheen, fmt.Sprintf("directional silk luster and specular `sheen` (%g..%g)", media.MinTexSatinSheen, media.MaxTexSatinSheen))
	fs.Float64Var(&foldDepth, "fold-depth", media.DefaultTexSatinFoldDepth, fmt.Sprintf("drape fold and pillow puff `depth` (%g..%g)", media.MinTexSatinFoldDepth, media.MaxTexSatinFoldDepth))
	fs.IntVar(&quiltSize, "quilt-size", media.DefaultTexSatinQuiltSize, fmt.Sprintf("diamond quilt or kimono motif cell `count` per tile (%d..%d)", media.MinTexSatinQuiltSize, media.MaxTexSatinQuiltSize))
	fs.Int64Var(&seed, "seed", media.DefaultTexSatinSeed, "deterministic integer `seed` for drape and weave variation")
	fs.StringVar(&out, "o", "", "output primary satin PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale displacement/height map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texsatin takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texsatin requires -o <output.png>")
		}

		preset, err := media.ParseTexSatinPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		mode, err := media.ParseTexSatinMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tsatCheckIntRange("width", width, media.MinTexSatinDim, media.MaxTexSatinDim); err != nil {
			return err
		}
		if err := tsatCheckIntRange("height", height, media.MinTexSatinDim, media.MaxTexSatinDim); err != nil {
			return err
		}
		if err := tsatCheckFloatRange("scale", scale, media.MinTexSatinScale, media.MaxTexSatinScale); err != nil {
			return err
		}
		if err := tsatCheckIntRange("thread-density", threadDensity, media.MinTexSatinThreadDensity, media.MaxTexSatinThreadDensity); err != nil {
			return err
		}
		if err := tsatCheckFloatRange("sheen", sheen, media.MinTexSatinSheen, media.MaxTexSatinSheen); err != nil {
			return err
		}
		if err := tsatCheckFloatRange("fold-depth", foldDepth, media.MinTexSatinFoldDepth, media.MaxTexSatinFoldDepth); err != nil {
			return err
		}
		if err := tsatCheckIntRange("quilt-size", quiltSize, media.MinTexSatinQuiltSize, media.MaxTexSatinQuiltSize); err != nil {
			return err
		}

		opts := media.TexSatinOptions{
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

		report, err := media.GenerateSatinFile(out, opts)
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
