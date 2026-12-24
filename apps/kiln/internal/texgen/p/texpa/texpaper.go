package texpa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexpaperCommand = &clikit.Command{
	Name:    "texpaper",
	Summary: "Synthesize seamless tileable procedural aged parchment, corrugated cardboard, crumpled paper, Japanese washi, and vintage ledger PBR/height textures",
	Define:  tpprDefine,
}

type tpprResult struct {
	clikit.Result
	mediatexpixelscale.TexPaperReport
}

func tpprDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		aging     float64
		fibers    float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediatexpixelscale.DefaultTexPaperWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexpixelscale.MinTexPaperDim, mediatexpixelscale.MaxTexPaperDim))
	fs.IntVar(&height, "height", mediatexpixelscale.DefaultTexPaperHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexpixelscale.MinTexPaperDim, mediatexpixelscale.MaxTexPaperDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexpixelscale.MinTexPaperDim, mediatexpixelscale.MaxTexPaperDim)
	fs.StringVar(&modeStr, "mode", string(mediatexpixelscale.DefaultTexPaperMode), "paper synthesis `mode` ("+strings.Join(mediatexpixelscale.ListTexPaperModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(mediatexpixelscale.DefaultTexPaperPreset), "paper color `preset` ("+strings.Join(mediatexpixelscale.ListTexPaperPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexpixelscale.DefaultTexPaperScale, fmt.Sprintf("integer periodic crease, flute, or fiber `frequency` for seamless tiling (%d..%d)", mediatexpixelscale.MinTexPaperScale, mediatexpixelscale.MaxTexPaperScale))
	fs.Float64Var(&aging, "aging", mediatexpixelscale.DefaultTexPaperAging, fmt.Sprintf("foxing spots, stain blotches, and yellowing wear `intensity` (%g..%g)", mediatexpixelscale.MinTexPaperAging, mediatexpixelscale.MaxTexPaperAging))
	fs.Float64Var(&fibers, "fibers", mediatexpixelscale.DefaultTexPaperFibers, fmt.Sprintf("visible paper fiber strand `density` (%g..%g)", mediatexpixelscale.MinTexPaperFibers, mediatexpixelscale.MaxTexPaperFibers))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (creases, flutes, and fibers crisp and measurable)")
	fs.Int64Var(&seed, "seed", mediatexpixelscale.DefaultTexPaperSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output paper texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex paper takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex paper requires -o <output.png>")
		}

		mode, err := mediatexpixelscale.ParseTexPaperMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexpixelscale.ParseTexPaperPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tpprCheckIntRange("width", width, mediatexpixelscale.MinTexPaperDim, mediatexpixelscale.MaxTexPaperDim); err != nil {
			return err
		}
		if err := tpprCheckIntRange("height", height, mediatexpixelscale.MinTexPaperDim, mediatexpixelscale.MaxTexPaperDim); err != nil {
			return err
		}
		if err := tpprCheckIntRange("scale", scale, mediatexpixelscale.MinTexPaperScale, mediatexpixelscale.MaxTexPaperScale); err != nil {
			return err
		}
		if err := tpprCheckFloatRange("aging", aging, mediatexpixelscale.MinTexPaperAging, mediatexpixelscale.MaxTexPaperAging); err != nil {
			return err
		}
		if err := tpprCheckFloatRange("fibers", fibers, mediatexpixelscale.MinTexPaperFibers, mediatexpixelscale.MaxTexPaperFibers); err != nil {
			return err
		}

		opts := mediatexpixelscale.TexPaperOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Scale:     scale,
			Aging:     aging,
			AgingSet:  true,
			Fibers:    fibers,
			FibersSet: true,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := mediatexpixelscale.GenerateTexPaperFile(out, opts)
		if err != nil {
			return err
		}

		doc := tpprResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texpaper"},
			TexPaperReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%t, lum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset,
				report.Scale, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tpprCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tpprCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
