package texsk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexskinCommand = &clikit.Command{
	Name:    "texskin",
	Summary: "Synthesize one seamless tileable colour texture of character skin pores, reptilian hide, undead decay or alien chitin, or its height map with -heightmap",
	Define:  tsknDefine,
}

type tsknResult struct {
	clikit.Result
	mediatexspecaa.TexSkinReport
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

	fs.IntVar(&width, "width", mediatexspecaa.DefaultTexSkinWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexspecaa.MinTexSkinDim, mediatexspecaa.MaxTexSkinDim))
	fs.IntVar(&height, "height", mediatexspecaa.DefaultTexSkinHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexspecaa.MinTexSkinDim, mediatexspecaa.MaxTexSkinDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexspecaa.MinTexSkinDim, mediatexspecaa.MaxTexSkinDim)
	fs.StringVar(&modeStr, "mode", string(mediatexspecaa.DefaultTexSkinMode), "skin surface `mode` ("+strings.Join(mediatexspecaa.ListTexSkinModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexspecaa.DefaultTexSkinPreset), "color palette `finish` ("+strings.Join(mediatexspecaa.ListTexSkinPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexspecaa.DefaultTexSkinScale, fmt.Sprintf("periodic pore or scale repeat `scale` across the tile (%d..%d)", mediatexspecaa.MinTexSkinScale, mediatexspecaa.MaxTexSkinScale))
	fs.Float64Var(&blemishes, "blemishes", mediatexspecaa.DefaultTexSkinBlemishes, fmt.Sprintf("freckles, mottling, and vein/scar pigmentation `blemishes` (%g..%g)", mediatexspecaa.MinTexSkinBlemishes, mediatexspecaa.MaxTexSkinBlemishes))
	fs.Float64Var(&depth, "depth", mediatexspecaa.DefaultTexSkinDepth, fmt.Sprintf("pore and crease bump relief `depth` (%g..%g)", mediatexspecaa.MinTexSkinDepth, mediatexspecaa.MaxTexSkinDepth))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale micro-pore/bump heightmap instead of color albedo")
	fs.Int64Var(&seed, "seed", mediatexspecaa.DefaultTexSkinSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output skin texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex skin takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex skin requires -o <output.png>")
		}

		mode, err := mediatexspecaa.ParseTexSkinMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexspecaa.ParseTexSkinPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tsknCheckIntRange("width", width, mediatexspecaa.MinTexSkinDim, mediatexspecaa.MaxTexSkinDim); err != nil {
			return err
		}
		if err := tsknCheckIntRange("height", height, mediatexspecaa.MinTexSkinDim, mediatexspecaa.MaxTexSkinDim); err != nil {
			return err
		}
		if err := tsknCheckIntRange("scale", scale, mediatexspecaa.MinTexSkinScale, mediatexspecaa.MaxTexSkinScale); err != nil {
			return err
		}
		if err := tsknCheckFloatRange("blemishes", blemishes, mediatexspecaa.MinTexSkinBlemishes, mediatexspecaa.MaxTexSkinBlemishes); err != nil {
			return err
		}
		if err := tsknCheckFloatRange("depth", depth, mediatexspecaa.MinTexSkinDepth, mediatexspecaa.MaxTexSkinDepth); err != nil {
			return err
		}

		opts := mediatexspecaa.TexSkinOptions{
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

		report, err := mediatexspecaa.GenerateTexSkinFile(out, opts)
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
