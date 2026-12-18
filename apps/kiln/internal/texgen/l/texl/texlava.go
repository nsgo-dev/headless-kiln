package texl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexlavaCommand = &clikit.Command{
	Name:    "texlava",
	Summary: "Synthesize seamless tileable volcanic magma, cracked basalt crust, and emissive molten fissure textures",
	Define:  tlvaDefine,
}

type tlvaResult struct {
	clikit.Result
	media.TexLavaReport
}

func tlvaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		scale        int
		heat         float64
		warp         float64
		crust        float64
		emissiveOnly bool
		heightMap    bool
		seed         int64
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexLavaWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexLavaDim, media.MaxTexLavaDim))
	fs.IntVar(&height, "height", media.DefaultTexLavaHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexLavaDim, media.MaxTexLavaDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexLavaMode), "lava synthesis `mode` ("+strings.Join(media.ListTexLavaModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexLavaScale, fmt.Sprintf("integer periodic cell `frequency` for seamless tiling (%d..%d)", media.MinTexLavaScale, media.MaxTexLavaScale))
	fs.Float64Var(&heat, "heat", media.DefaultTexLavaHeat, fmt.Sprintf("molten glow fraction and blackbody temperature `intensity` (%g..%g)", media.MinTexLavaHeat, media.MaxTexLavaHeat))
	fs.Float64Var(&warp, "warp", media.DefaultTexLavaWarp, fmt.Sprintf("organic domain-warp `turbulence` distorting crust plates (%g..%g)", media.MinTexLavaWarp, media.MaxTexLavaWarp))
	fs.Float64Var(&crust, "crust", media.DefaultTexLavaCrustWidth, fmt.Sprintf("cooled dark basalt crust `thickness` (%g..%g)", media.MinTexLavaCrustWidth, media.MaxTexLavaCrustWidth))
	fs.BoolVar(&emissiveOnly, "emissive", false, "output pure emissive map (black cooled crust, vivid glowing magma veins)")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale heightmap (raised basalt plates, recessed molten fissures)")
	fs.Int64Var(&seed, "seed", media.DefaultTexLavaSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output lava texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texlava takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texlava requires -o <output.png>")
		}
		if emissiveOnly && heightMap {
			return clikit.Usagef("-emissive and -heightmap are mutually exclusive")
		}

		mode, err := media.ParseTexLavaMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tlvaCheckIntRange("width", width, media.MinTexLavaDim, media.MaxTexLavaDim); err != nil {
			return err
		}
		if err := tlvaCheckIntRange("height", height, media.MinTexLavaDim, media.MaxTexLavaDim); err != nil {
			return err
		}
		if err := tlvaCheckIntRange("scale", scale, media.MinTexLavaScale, media.MaxTexLavaScale); err != nil {
			return err
		}
		if err := tlvaCheckFloatRange("heat", heat, media.MinTexLavaHeat, media.MaxTexLavaHeat); err != nil {
			return err
		}
		if err := tlvaCheckFloatRange("warp", warp, media.MinTexLavaWarp, media.MaxTexLavaWarp); err != nil {
			return err
		}
		if err := tlvaCheckFloatRange("crust", crust, media.MinTexLavaCrustWidth, media.MaxTexLavaCrustWidth); err != nil {
			return err
		}

		opts := media.TexLavaOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Scale:        scale,
			Heat:         heat,
			Warp:         warp,
			WarpSet:      true,
			CrustWidth:   crust,
			EmissiveOnly: emissiveOnly,
			HeightMap:    heightMap,
			Seed:         seed,
		}

		report, err := media.GenerateTexLavaFile(out, opts)
		if err != nil {
			return err
		}

		doc := tlvaResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texlava"},
			TexLavaReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, scale=%d, heat=%.2f, molten=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Scale, report.Heat,
				report.MoltenFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlvaCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tlvaCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
