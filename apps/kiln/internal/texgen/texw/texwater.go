package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexwaterCommand = &clikit.Command{
	Name:    "texwater",
	Summary: "Synthesize seamless tileable water surface textures, wave heightmaps, and tangent-space normal maps",
	Define:  twtrDefine,
}

type twtrResult struct {
	clikit.Result
	media.TexWaterReport
}

func twtrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		scale        int
		phase        float64
		choppiness   float64
		foam         float64
		normalMap    bool
		heightMap    bool
		deepColor    string
		shallowColor string
		seed         int64
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexWaterWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexWaterDim, media.MaxTexWaterDim))
	fs.IntVar(&height, "height", media.DefaultTexWaterHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexWaterDim, media.MaxTexWaterDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexWaterMode), "water surface synthesis `mode` ("+strings.Join(media.ListTexWaterModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexWaterScale, fmt.Sprintf("periodic integer wave `frequency` for seamless tiling (%d..%d)", media.MinTexWaterScale, media.MaxTexWaterScale))
	fs.Float64Var(&phase, "phase", media.DefaultTexWaterPhase, "periodic animation `phase` in [0, 1) where 0 and 1 match identically")
	fs.Float64Var(&choppiness, "choppiness", media.DefaultTexWaterChoppiness, fmt.Sprintf("wave crest steepness and ridge `sharpness` (%g..%g)", media.MinTexWaterChoppiness, media.MaxTexWaterChoppiness))
	fs.Float64Var(&foam, "foam", media.DefaultTexWaterFoam, fmt.Sprintf("whitecap and stylized foam `coverage` (%g..%g)", media.MinTexWaterFoam, media.MaxTexWaterFoam))
	fs.BoolVar(&normalMap, "normal-map", false, "output tangent-space RGB normal map derived from the periodic wave heightfield")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale wave heightfield instead of shaded albedo")
	fs.StringVar(&deepColor, "deep-color", "", "optional deep water `#RRGGBB` hex override")
	fs.StringVar(&shallowColor, "shallow-color", "", "optional shallow water `#RRGGBB` hex override")
	fs.Int64Var(&seed, "seed", media.DefaultTexWaterSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output water texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texwater takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texwater requires -o <output.png>")
		}
		if normalMap && heightMap {
			return clikit.Usagef("texwater cannot use -normal-map and -heightmap together")
		}

		mode, err := media.ParseTexWaterMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := twtrCheckIntRange("width", width, media.MinTexWaterDim, media.MaxTexWaterDim); err != nil {
			return err
		}
		if err := twtrCheckIntRange("height", height, media.MinTexWaterDim, media.MaxTexWaterDim); err != nil {
			return err
		}
		if err := twtrCheckIntRange("scale", scale, media.MinTexWaterScale, media.MaxTexWaterScale); err != nil {
			return err
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}
		if err := twtrCheckFloatRange("choppiness", choppiness, media.MinTexWaterChoppiness, media.MaxTexWaterChoppiness); err != nil {
			return err
		}
		if err := twtrCheckFloatRange("foam", foam, media.MinTexWaterFoam, media.MaxTexWaterFoam); err != nil {
			return err
		}

		opts := media.TexWaterOptions{
			Width:         width,
			Height:        height,
			Mode:          mode,
			Scale:         scale,
			Phase:         phase,
			Choppiness:    choppiness,
			ChoppinessSet: true,
			Foam:          foam,
			FoamSet:       true,
			NormalMap:     normalMap,
			HeightMap:     heightMap,
			DeepColor:     deepColor,
			ShallowColor:  shallowColor,
			Seed:          seed,
		}

		report, err := media.GenerateTexWaterFile(out, opts)
		if err != nil {
			return err
		}

		doc := twtrResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texwater"},
			TexWaterReport: report,
		}
		if !asJSON {
			kind := "albedo"
			if report.NormalMap {
				kind = "normal-map"
			} else if report.HeightMap {
				kind = "heightmap"
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, kind=%s, scale=%d, phase=%.3f, foam=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, kind, report.Scale, report.Phase,
				report.FoamFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twtrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twtrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
