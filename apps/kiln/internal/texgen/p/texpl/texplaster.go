package texpl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexplasterCommand = &clikit.Command{
	Name:    "texplaster",
	Summary: "Synthesize seamless tileable procedural Venetian stucco, rough adobe plaster, painted drywall, and peeling antique wallpaper PBR/height textures",
	Define:  tplsDefine,
}

type tplsResult struct {
	clikit.Result
	media.TexPlasterReport
}

func tplsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		roughness float64
		damage    float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexPlasterWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexPlasterDim, media.MaxTexPlasterDim))
	fs.IntVar(&height, "height", media.DefaultTexPlasterHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexPlasterDim, media.MaxTexPlasterDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexPlasterMode), "plaster synthesis `mode` ("+strings.Join(media.ListTexPlasterModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexPlasterPreset), "architectural plaster palette `preset` ("+strings.Join(media.ListTexPlasterPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexPlasterScale, fmt.Sprintf("base integer periodic `frequency` for seamless tiling (%d..%d)", media.MinTexPlasterScale, media.MaxTexPlasterScale))
	fs.Float64Var(&roughness, "roughness", media.DefaultTexPlasterRoughness, fmt.Sprintf("surface troweling and grit bump `amplitude` (%g..%g)", media.MinTexPlasterRoughness, media.MaxTexPlasterRoughness))
	fs.Float64Var(&damage, "damage", media.DefaultTexPlasterDamage, fmt.Sprintf("hairline cracks, water-stain mottling, and peeling `intensity` (%g..%g)", media.MinTexPlasterDamage, media.MaxTexPlasterDamage))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (trowel ridges bright, pits/cracks/peeled-undercoat dark)")
	fs.Int64Var(&seed, "seed", media.DefaultTexPlasterSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output plaster texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texplaster takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texplaster requires -o <output.png>")
		}

		mode, err := media.ParseTexPlasterMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexPlasterPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tplsCheckIntRange("width", width, media.MinTexPlasterDim, media.MaxTexPlasterDim); err != nil {
			return err
		}
		if err := tplsCheckIntRange("height", height, media.MinTexPlasterDim, media.MaxTexPlasterDim); err != nil {
			return err
		}
		if err := tplsCheckIntRange("scale", scale, media.MinTexPlasterScale, media.MaxTexPlasterScale); err != nil {
			return err
		}
		if err := tplsCheckFloatRange("roughness", roughness, media.MinTexPlasterRoughness, media.MaxTexPlasterRoughness); err != nil {
			return err
		}
		if err := tplsCheckFloatRange("damage", damage, media.MinTexPlasterDamage, media.MaxTexPlasterDamage); err != nil {
			return err
		}

		opts := media.TexPlasterOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Preset:       preset,
			Scale:        scale,
			Roughness:    roughness,
			RoughnessSet: true,
			Damage:       damage,
			DamageSet:    true,
			HeightMap:    heightMap,
			Seed:         seed,
		}

		report, err := media.GenerateTexPlasterFile(out, opts)
		if err != nil {
			return err
		}

		doc := tplsResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texplaster"},
			TexPlasterReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%t, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset,
				report.Scale, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tplsCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tplsCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
