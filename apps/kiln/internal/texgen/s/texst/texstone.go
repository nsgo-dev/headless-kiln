package texst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexstoneCommand = &clikit.Command{
	Name:    "texstone",
	Summary: "Synthesize seamless procedural cliff rock, sedimentary canyon wall, columnar basalt, and limestone cave PBR textures",
	Define:  tstnDefine,
}

type tstnResult struct {
	clikit.Result
	media.TexStoneReport
}

func tstnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		sharpness float64
		moss      float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexStoneWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexStoneDim, media.MaxTexStoneDim))
	fs.IntVar(&height, "height", media.DefaultTexStoneHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexStoneDim, media.MaxTexStoneDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexStoneMode), "geological rock `mode` ("+strings.Join(media.ListTexStoneModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexStonePreset), "natural stone color `preset` ("+strings.Join(media.ListTexStonePresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexStoneScale, fmt.Sprintf("integer periodic rock/stratum `frequency` (%d..%d)", media.MinTexStoneScale, media.MaxTexStoneScale))
	fs.Float64Var(&sharpness, "sharpness", media.DefaultTexStoneSharpness, fmt.Sprintf("rock facet and fracture ridge `sharpness` (%g..%g)", media.MinTexStoneSharpness, media.MaxTexStoneSharpness))
	fs.Float64Var(&moss, "moss", media.DefaultTexStoneMoss, fmt.Sprintf("upper-ledge moss and lichen `coverage` (%g..%g; mossy-cliff defaults to %g when unset)", media.MinTexStoneMoss, media.MaxTexStoneMoss, media.DefaultTexStoneMossyCliffMoss))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexStoneSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output stone texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texstone takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texstone requires -o <output.png>")
		}

		mode, err := media.ParseTexStoneMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexStonePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tstnCheckIntRange("width", width, media.MinTexStoneDim, media.MaxTexStoneDim); err != nil {
			return err
		}
		if err := tstnCheckIntRange("height", height, media.MinTexStoneDim, media.MaxTexStoneDim); err != nil {
			return err
		}
		if err := tstnCheckIntRange("scale", scale, media.MinTexStoneScale, media.MaxTexStoneScale); err != nil {
			return err
		}
		if err := tstnCheckFloatRange("sharpness", sharpness, media.MinTexStoneSharpness, media.MaxTexStoneSharpness); err != nil {
			return err
		}
		if err := tstnCheckFloatRange("moss", moss, media.MinTexStoneMoss, media.MaxTexStoneMoss); err != nil {
			return err
		}

		mossSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "moss" {
				mossSet = true
			}
		})

		opts := media.TexStoneOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Preset:       preset,
			Scale:        scale,
			Sharpness:    sharpness,
			SharpnessSet: true,
			Moss:         moss,
			MossSet:      mossSet,
			HeightMap:    heightMap,
			Seed:         seed,
		}

		report, err := media.GenerateTexStoneFile(out, opts)
		if err != nil {
			return err
		}

		doc := tstnResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texstone"},
			TexStoneReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tstnCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tstnCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
