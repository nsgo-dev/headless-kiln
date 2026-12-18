package texi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexiceCommand = &clikit.Command{
	Name:    "texice",
	Summary: "Synthesize seamless tileable procedural glacial ice, window frost crystals, frozen lake cracks, and sastrugi snow crust PBR/height textures",
	Define:  ticeDefine,
}

type ticeResult struct {
	clikit.Result
	media.TexIceReport
}

func ticeDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		scale        int
		cracks       float64
		frost        float64
		depthColor   string
		surfaceColor string
		heightMap    bool
		seed         int64
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexIceWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexIceDim, media.MaxTexIceDim))
	fs.IntVar(&height, "height", media.DefaultTexIceHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexIceDim, media.MaxTexIceDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexIceMode), "ice synthesis `mode` ("+strings.Join(media.ListTexIceModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexIceScale, fmt.Sprintf("integer periodic cell `frequency` for seamless tiling (%d..%d)", media.MinTexIceScale, media.MaxTexIceScale))
	fs.Float64Var(&cracks, "cracks", media.DefaultTexIceCracks, fmt.Sprintf("fracture and fissure `density` (%g..%g)", media.MinTexIceCracks, media.MaxTexIceCracks))
	fs.Float64Var(&frost, "frost", media.DefaultTexIceFrost, fmt.Sprintf("surface frost and snow dusting `intensity` (%g..%g)", media.MinTexIceFrost, media.MaxTexIceFrost))
	fs.StringVar(&depthColor, "depth-color", "", "deep ice or water `#RRGGBB` hex color override (defaults to mode palette)")
	fs.StringVar(&surfaceColor, "surface-color", "", "bright frost or fracture `#RRGGBB` hex color override (defaults to mode palette)")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/roughness map instead of albedo RGB")
	fs.Int64Var(&seed, "seed", media.DefaultTexIceSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output ice texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texice takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texice requires -o <output.png>")
		}

		mode, err := media.ParseTexIceMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := ticeCheckIntRange("width", width, media.MinTexIceDim, media.MaxTexIceDim); err != nil {
			return err
		}
		if err := ticeCheckIntRange("height", height, media.MinTexIceDim, media.MaxTexIceDim); err != nil {
			return err
		}
		if err := ticeCheckIntRange("scale", scale, media.MinTexIceScale, media.MaxTexIceScale); err != nil {
			return err
		}
		if err := ticeCheckFloatRange("cracks", cracks, media.MinTexIceCracks, media.MaxTexIceCracks); err != nil {
			return err
		}
		if err := ticeCheckFloatRange("frost", frost, media.MinTexIceFrost, media.MaxTexIceFrost); err != nil {
			return err
		}

		opts := media.TexIceOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Scale:        scale,
			Cracks:       cracks,
			CracksSet:    true,
			Frost:        frost,
			FrostSet:     true,
			DepthColor:   depthColor,
			SurfaceColor: surfaceColor,
			HeightMap:    heightMap,
			Seed:         seed,
		}

		report, err := media.GenerateTexIceFile(out, opts)
		if err != nil {
			return err
		}

		doc := ticeResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texice"},
			TexIceReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, scale=%d, cracks=%.2f, frost=%.2f, heightmap=%t, meanLum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Scale,
				report.Cracks, report.Frost, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ticeCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ticeCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
