package texco

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexconcreteCommand = &clikit.Command{
	Name:    "texconcrete",
	Summary: "Synthesize seamless procedural brutalist formwork concrete, cracked asphalt, sidewalk slabs and exposed aggregate, or five PBR maps of aged formwork, spalled bunker, oil-stained warehouse, board-formed, snap-tie and ribbed concrete and of wet sidewalk, garage and rooftop; kiln gen tex asphalt makes road surfaces",
	Define:  tcncDefine,
	Out:     clikit.OutByStyle,
}

type tcncResult struct {
	clikit.Result
	mediaexr.TexConcreteReport
}

// tcncVariants are the generators merged into gen tex concrete.
var tcncVariants = []clikit.Variant{tagcnVariant, tcnfmVariant, twtcnVariant}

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

	fs.IntVar(&width, "width", mediaexr.DefaultTexConcreteWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexConcreteDim, mediaexr.MaxTexConcreteDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexConcreteHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexConcreteDim, mediaexr.MaxTexConcreteDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexConcreteDim, mediaexr.MaxTexConcreteDim)
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexConcreteMode), "concrete surface `mode` ("+strings.Join(mediaexr.ListTexConcreteModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediaexr.DefaultTexConcretePreset), "material color `finish` ("+strings.Join(mediaexr.ListTexConcretePresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediaexr.DefaultTexConcreteScale, fmt.Sprintf("periodic panel/cell `frequency` (%d..%d)", mediaexr.MinTexConcreteScale, mediaexr.MaxTexConcreteScale))
	fs.Float64Var(&cracks, "cracks", mediaexr.DefaultTexConcreteCracks, fmt.Sprintf("surface hairline crack and spalling `intensity` (%g..%g)", mediaexr.MinTexConcreteCracks, mediaexr.MaxTexConcreteCracks))
	fs.Float64Var(&grime, "grime", mediaexr.DefaultTexConcreteGrime, fmt.Sprintf("water-stain, efflorescence, and surface mottling `dirt` (%g..%g)", mediaexr.MinTexConcreteGrime, mediaexr.MaxTexConcreteGrime))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map with dark pores, tie-rod holes, joints, and cracks")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexConcreteSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output concrete texture PNG `file`; with a mode other than "+strings.Join(mediaexr.ListTexConcreteModes(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "mode", tcncVariants...)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := clikit.CheckTextureOut(out, false); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex concrete takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex concrete requires -o <output.png>")
		}

		mode, err := mediaexr.ParseTexConcreteMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode must be one of %s, got %q", strings.Join(clikit.VariantValues(mediaexr.ListTexConcreteModes(), tcncVariants...), ", "), modeStr)
		}
		preset, err := mediaexr.ParseTexConcretePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tcncCheckIntRange("width", width, mediaexr.MinTexConcreteDim, mediaexr.MaxTexConcreteDim); err != nil {
			return err
		}
		if err := tcncCheckIntRange("height", height, mediaexr.MinTexConcreteDim, mediaexr.MaxTexConcreteDim); err != nil {
			return err
		}
		if err := tcncCheckIntRange("scale", scale, mediaexr.MinTexConcreteScale, mediaexr.MaxTexConcreteScale); err != nil {
			return err
		}
		if err := tcncCheckFloatRange("cracks", cracks, mediaexr.MinTexConcreteCracks, mediaexr.MaxTexConcreteCracks); err != nil {
			return err
		}
		if err := tcncCheckFloatRange("grime", grime, mediaexr.MinTexConcreteGrime, mediaexr.MaxTexConcreteGrime); err != nil {
			return err
		}

		opts := mediaexr.TexConcreteOptions{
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

		report, err := mediaexr.GenerateTexConcreteFile(out, opts)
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
