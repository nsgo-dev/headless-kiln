package texpl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexplasterCommand = &clikit.Command{
	Name:    "texplaster",
	Summary: "Synthesize seamless tileable procedural Venetian stucco, rough adobe plaster, painted drywall, and peeling antique wallpaper PBR/height textures",
	Define:  tplsDefine,
}

type tplsResult struct {
	clikit.Result
	mediatexsandstone.TexPlasterReport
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

	fs.IntVar(&width, "width", mediatexsandstone.DefaultTexPlasterWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexsandstone.MinTexPlasterDim, mediatexsandstone.MaxTexPlasterDim))
	fs.IntVar(&height, "height", mediatexsandstone.DefaultTexPlasterHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexsandstone.MinTexPlasterDim, mediatexsandstone.MaxTexPlasterDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexsandstone.MinTexPlasterDim, mediatexsandstone.MaxTexPlasterDim)
	fs.StringVar(&modeStr, "mode", string(mediatexsandstone.DefaultTexPlasterMode), "plaster synthesis `mode` ("+strings.Join(mediatexsandstone.ListTexPlasterModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(mediatexsandstone.DefaultTexPlasterPreset), "architectural plaster palette `preset` ("+strings.Join(mediatexsandstone.ListTexPlasterPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexsandstone.DefaultTexPlasterScale, fmt.Sprintf("base integer periodic `frequency` for seamless tiling (%d..%d)", mediatexsandstone.MinTexPlasterScale, mediatexsandstone.MaxTexPlasterScale))
	fs.Float64Var(&roughness, "roughness", mediatexsandstone.DefaultTexPlasterRoughness, fmt.Sprintf("surface troweling and grit bump `amplitude` (%g..%g)", mediatexsandstone.MinTexPlasterRoughness, mediatexsandstone.MaxTexPlasterRoughness))
	fs.Float64Var(&damage, "damage", mediatexsandstone.DefaultTexPlasterDamage, fmt.Sprintf("hairline cracks, water-stain mottling, and peeling `intensity` (%g..%g)", mediatexsandstone.MinTexPlasterDamage, mediatexsandstone.MaxTexPlasterDamage))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map (trowel ridges bright, pits/cracks/peeled-undercoat dark)")
	fs.Int64Var(&seed, "seed", mediatexsandstone.DefaultTexPlasterSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output plaster texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex plaster takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex plaster requires -o <output.png>")
		}

		mode, err := mediatexsandstone.ParseTexPlasterMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexsandstone.ParseTexPlasterPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tplsCheckIntRange("width", width, mediatexsandstone.MinTexPlasterDim, mediatexsandstone.MaxTexPlasterDim); err != nil {
			return err
		}
		if err := tplsCheckIntRange("height", height, mediatexsandstone.MinTexPlasterDim, mediatexsandstone.MaxTexPlasterDim); err != nil {
			return err
		}
		if err := tplsCheckIntRange("scale", scale, mediatexsandstone.MinTexPlasterScale, mediatexsandstone.MaxTexPlasterScale); err != nil {
			return err
		}
		if err := tplsCheckFloatRange("roughness", roughness, mediatexsandstone.MinTexPlasterRoughness, mediatexsandstone.MaxTexPlasterRoughness); err != nil {
			return err
		}
		if err := tplsCheckFloatRange("damage", damage, mediatexsandstone.MinTexPlasterDamage, mediatexsandstone.MaxTexPlasterDamage); err != nil {
			return err
		}

		opts := mediatexsandstone.TexPlasterOptions{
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

		report, err := mediatexsandstone.GenerateTexPlasterFile(out, opts)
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
