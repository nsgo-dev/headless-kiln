package texsk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexskinCommand = &clikit.Command{
	Name:    "texskin",
	Summary: "Synthesize seamless procedural character skin pores, reptilian hide, undead decay, and alien chitin PBR textures",
	Define:  tsknDefine,
}

type tsknResult struct {
	clikit.Result
	media.TexSkinReport
}

func tsknDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		blemishes float64
		depth     float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexSkinWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexSkinDim, media.MaxTexSkinDim))
	fs.IntVar(&height, "height", media.DefaultTexSkinHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexSkinDim, media.MaxTexSkinDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexSkinMode), "skin surface `mode` ("+strings.Join(media.ListTexSkinModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexSkinPreset), "color palette `preset` ("+strings.Join(media.ListTexSkinPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexSkinScale, fmt.Sprintf("periodic pore or scale repeat `scale` across the tile (%d..%d)", media.MinTexSkinScale, media.MaxTexSkinScale))
	fs.Float64Var(&blemishes, "blemishes", media.DefaultTexSkinBlemishes, fmt.Sprintf("freckles, mottling, and vein/scar pigmentation `blemishes` (%g..%g)", media.MinTexSkinBlemishes, media.MaxTexSkinBlemishes))
	fs.Float64Var(&depth, "depth", media.DefaultTexSkinDepth, fmt.Sprintf("pore and crease bump relief `depth` (%g..%g)", media.MinTexSkinDepth, media.MaxTexSkinDepth))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale micro-pore/bump heightmap instead of color albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexSkinSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output skin texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texskin takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texskin requires -o <output.png>")
		}

		mode, err := media.ParseTexSkinMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexSkinPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tsknCheckIntRange("width", width, media.MinTexSkinDim, media.MaxTexSkinDim); err != nil {
			return err
		}
		if err := tsknCheckIntRange("height", height, media.MinTexSkinDim, media.MaxTexSkinDim); err != nil {
			return err
		}
		if err := tsknCheckIntRange("scale", scale, media.MinTexSkinScale, media.MaxTexSkinScale); err != nil {
			return err
		}
		if err := tsknCheckFloatRange("blemishes", blemishes, media.MinTexSkinBlemishes, media.MaxTexSkinBlemishes); err != nil {
			return err
		}
		if err := tsknCheckFloatRange("depth", depth, media.MinTexSkinDepth, media.MaxTexSkinDepth); err != nil {
			return err
		}

		opts := media.TexSkinOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Scale:     scale,
			Blemishes: blemishes,
			Depth:     depth,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexSkinFile(out, opts)
		if err != nil {
			return err
		}

		doc := tsknResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texskin"},
			TexSkinReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%t, luma=%.3f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsknCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsknCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
