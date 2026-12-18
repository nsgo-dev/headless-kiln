package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexglassCommand = &clikit.Command{
	Name:    "texglass",
	Summary: "Synthesize seamless tileable raindrop-streaked window glass, frosted privacy glass, fluted reeded glass, and shattered tempered glass PBR/normal/height textures",
	Define:  tglsDefine,
}

type tglsResult struct {
	clikit.Result
	media.TexGlassReport
}

func tglsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		scale     int
		density   float64
		phase     float64
		tint      string
		normalMap bool
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexGlassWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexGlassDim, media.MaxTexGlassDim))
	fs.IntVar(&height, "height", media.DefaultTexGlassHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexGlassDim, media.MaxTexGlassDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexGlassMode), "glass synthesis `mode` ("+strings.Join(media.ListTexGlassModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexGlassScale, fmt.Sprintf("integer periodic droplet, flute, or cell `frequency` (%d..%d)", media.MinTexGlassScale, media.MaxTexGlassScale))
	fs.Float64Var(&density, "density", media.DefaultTexGlassDensity, fmt.Sprintf("droplet, frost, or crack `density` (%g..%g)", media.MinTexGlassDensity, media.MaxTexGlassDensity))
	fs.Float64Var(&phase, "phase", media.DefaultTexGlassPhase, "periodic downward rain-scroll `phase` in [0, 1) where 0 and 1 match identically")
	fs.StringVar(&tint, "tint", media.DefaultTexGlassTint, "glass `#RRGGBB` hex tint color")
	fs.BoolVar(&normalMap, "normal-map", false, "output tangent-space RGB refraction normal map instead of tinted glass albedo")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/roughness map instead of tinted glass albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexGlassSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output glass texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texglass takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texglass requires -o <output.png>")
		}
		if normalMap && heightMap {
			return clikit.Usagef("texglass cannot combine -normal-map and -heightmap")
		}

		mode, err := media.ParseTexGlassMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tglsCheckIntRange("width", width, media.MinTexGlassDim, media.MaxTexGlassDim); err != nil {
			return err
		}
		if err := tglsCheckIntRange("height", height, media.MinTexGlassDim, media.MaxTexGlassDim); err != nil {
			return err
		}
		if err := tglsCheckIntRange("scale", scale, media.MinTexGlassScale, media.MaxTexGlassScale); err != nil {
			return err
		}
		if err := tglsCheckFloatRange("density", density, media.MinTexGlassDensity, media.MaxTexGlassDensity); err != nil {
			return err
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}

		opts := media.TexGlassOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Scale:     scale,
			Density:   density,
			Phase:     phase,
			Tint:      tint,
			NormalMap: normalMap,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexGlassFile(out, opts)
		if err != nil {
			return err
		}

		doc := tglsResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texglass"},
			TexGlassReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, scale=%d, phase=%.3f, normalMap=%t, heightmap=%t, meanLum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Scale,
				report.Phase, report.NormalMap, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tglsCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tglsCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
