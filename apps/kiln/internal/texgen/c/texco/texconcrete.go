package texco

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexconcreteCommand = &clikit.Command{
	Name:    "texconcrete",
	Summary: "Synthesize seamless procedural brutalist formwork concrete, cracked asphalt, sidewalk slabs, and exposed aggregate PBR textures",
	Define:  tcncDefine,
}

type tcncResult struct {
	clikit.Result
	media.TexConcreteReport
}

func tcncDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		cracks    float64
		grime     float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexConcreteWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexConcreteDim, media.MaxTexConcreteDim))
	fs.IntVar(&height, "height", media.DefaultTexConcreteHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexConcreteDim, media.MaxTexConcreteDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexConcreteMode), "concrete surface `mode` ("+strings.Join(media.ListTexConcreteModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexConcretePreset), "material color `preset` ("+strings.Join(media.ListTexConcretePresets(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexConcreteScale, fmt.Sprintf("periodic panel/cell `frequency` (%d..%d)", media.MinTexConcreteScale, media.MaxTexConcreteScale))
	fs.Float64Var(&cracks, "cracks", media.DefaultTexConcreteCracks, fmt.Sprintf("surface hairline crack and spalling `intensity` (%g..%g)", media.MinTexConcreteCracks, media.MaxTexConcreteCracks))
	fs.Float64Var(&grime, "grime", media.DefaultTexConcreteGrime, fmt.Sprintf("water-stain, efflorescence, and surface mottling `dirt` (%g..%g)", media.MinTexConcreteGrime, media.MaxTexConcreteGrime))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map with dark pores, tie-rod holes, joints, and cracks")
	fs.Int64Var(&seed, "seed", media.DefaultTexConcreteSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output concrete texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texconcrete takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texconcrete requires -o <output.png>")
		}

		mode, err := media.ParseTexConcreteMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexConcretePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tcncCheckIntRange("width", width, media.MinTexConcreteDim, media.MaxTexConcreteDim); err != nil {
			return err
		}
		if err := tcncCheckIntRange("height", height, media.MinTexConcreteDim, media.MaxTexConcreteDim); err != nil {
			return err
		}
		if err := tcncCheckIntRange("scale", scale, media.MinTexConcreteScale, media.MaxTexConcreteScale); err != nil {
			return err
		}
		if err := tcncCheckFloatRange("cracks", cracks, media.MinTexConcreteCracks, media.MaxTexConcreteCracks); err != nil {
			return err
		}
		if err := tcncCheckFloatRange("grime", grime, media.MinTexConcreteGrime, media.MaxTexConcreteGrime); err != nil {
			return err
		}

		opts := media.TexConcreteOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Scale:     scale,
			Cracks:    cracks,
			CracksSet: true,
			Grime:     grime,
			GrimeSet:  true,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexConcreteFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcncResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texconcrete"},
			TexConcreteReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset,
				report.Scale, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcncCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcncCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
