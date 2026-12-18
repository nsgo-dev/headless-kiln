package texpa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexpaperCommand = &clikit.Command{
	Name:    "texpaper",
	Summary: "Synthesize seamless tileable procedural aged parchment, corrugated cardboard, crumpled paper, Japanese washi, and vintage ledger PBR/height textures",
	Define:  tpprDefine,
}

type tpprResult struct {
	clikit.Result
	media.TexPaperReport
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

	fs.IntVar(&width, "width", media.DefaultTexPaperWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexPaperDim, media.MaxTexPaperDim))
	fs.IntVar(&height, "height", media.DefaultTexPaperHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexPaperDim, media.MaxTexPaperDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexPaperMode), "paper synthesis `mode` ("+strings.Join(media.ListTexPaperModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexPaperPreset), "paper color `preset` ("+strings.Join(media.ListTexPaperPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexPaperScale, fmt.Sprintf("integer periodic crease, flute, or fiber `frequency` for seamless tiling (%d..%d)", media.MinTexPaperScale, media.MaxTexPaperScale))
	fs.Float64Var(&aging, "aging", media.DefaultTexPaperAging, fmt.Sprintf("foxing spots, stain blotches, and yellowing wear `intensity` (%g..%g)", media.MinTexPaperAging, media.MaxTexPaperAging))
	fs.Float64Var(&fibers, "fibers", media.DefaultTexPaperFibers, fmt.Sprintf("visible paper fiber strand `density` (%g..%g)", media.MinTexPaperFibers, media.MaxTexPaperFibers))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (creases, flutes, and fibers crisp and measurable)")
	fs.Int64Var(&seed, "seed", media.DefaultTexPaperSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output paper texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texpaper takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texpaper requires -o <output.png>")
		}

		mode, err := media.ParseTexPaperMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexPaperPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tpprCheckIntRange("width", width, media.MinTexPaperDim, media.MaxTexPaperDim); err != nil {
			return err
		}
		if err := tpprCheckIntRange("height", height, media.MinTexPaperDim, media.MaxTexPaperDim); err != nil {
			return err
		}
		if err := tpprCheckIntRange("scale", scale, media.MinTexPaperScale, media.MaxTexPaperScale); err != nil {
			return err
		}
		if err := tpprCheckFloatRange("aging", aging, media.MinTexPaperAging, media.MaxTexPaperAging); err != nil {
			return err
		}
		if err := tpprCheckFloatRange("fibers", fibers, media.MinTexPaperFibers, media.MaxTexPaperFibers); err != nil {
			return err
		}

		opts := media.TexPaperOptions{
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

		report, err := media.GenerateTexPaperFile(out, opts)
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
