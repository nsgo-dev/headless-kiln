package texl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexleatherCommand = &clikit.Command{
	Name:    "texleather",
	Summary: "Synthesize seamless procedural pebbled full-grain leather, crocodile hide, stitched saddle leather and suede, or five PBR maps of stitched leather panels: saddle seams, pebbled jacket and distressed flight jacket; kiln gen tex suede has nap and scuff controls",
	Define:  tltrDefine,
	Out:     clikit.OutByStyle,
}

type tltrResult struct {
	clikit.Result
	mediatexmagic.TexLeatherReport
}

// tltrVariants are the generators merged into gen tex leather.
var tltrVariants = []clikit.Variant{tlthsVariant}

func tltrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		scale     int
		wear      float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediatexmagic.DefaultTexLeatherWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexmagic.MinTexLeatherDim, mediatexmagic.MaxTexLeatherDim))
	fs.IntVar(&height, "height", mediatexmagic.DefaultTexLeatherHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexmagic.MinTexLeatherDim, mediatexmagic.MaxTexLeatherDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexmagic.MinTexLeatherDim, mediatexmagic.MaxTexLeatherDim)
	fs.StringVar(&modeStr, "style", string(mediatexmagic.DefaultTexLeatherMode), "leather surface `style` ("+strings.Join(mediatexmagic.ListTexLeatherModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexmagic.DefaultTexLeatherPreset), "color palette `finish` ("+strings.Join(mediatexmagic.ListTexLeatherPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexmagic.DefaultTexLeatherScale, fmt.Sprintf("periodic cell or panel repeat `scale` across the tile (%d..%d)", mediatexmagic.MinTexLeatherScale, mediatexmagic.MaxTexLeatherScale))
	fs.Float64Var(&wear, "wear", mediatexmagic.DefaultTexLeatherWear, fmt.Sprintf("distress creases, scuff lightening, and patina `wear` (%g..%g)", mediatexmagic.MinTexLeatherWear, mediatexmagic.MaxTexLeatherWear))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of color albedo")
	fs.Int64Var(&seed, "seed", mediatexmagic.DefaultTexLeatherSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output leather texture PNG `file`; with a style other than "+strings.Join(mediatexmagic.ListTexLeatherModes(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tltrVariants...)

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
			return clikit.Usagef("gen tex leather takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex leather requires -o <output.png>")
		}

		mode, err := mediatexmagic.ParseTexLeatherMode(modeStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexmagic.ListTexLeatherModes(), tltrVariants...), ", "), modeStr)
		}
		preset, err := mediatexmagic.ParseTexLeatherPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tltrCheckIntRange("width", width, mediatexmagic.MinTexLeatherDim, mediatexmagic.MaxTexLeatherDim); err != nil {
			return err
		}
		if err := tltrCheckIntRange("height", height, mediatexmagic.MinTexLeatherDim, mediatexmagic.MaxTexLeatherDim); err != nil {
			return err
		}
		if err := tltrCheckIntRange("scale", scale, mediatexmagic.MinTexLeatherScale, mediatexmagic.MaxTexLeatherScale); err != nil {
			return err
		}
		if err := tltrCheckFloatRange("wear", wear, mediatexmagic.MinTexLeatherWear, mediatexmagic.MaxTexLeatherWear); err != nil {
			return err
		}

		opts := mediatexmagic.TexLeatherOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Scale:     scale,
			Wear:      wear,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := mediatexmagic.GenerateTexLeatherFile(out, opts)
		if err != nil {
			return err
		}

		doc := tltrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texleather"},
			TexLeatherReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, heightmap=%t, luma=%.3f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tltrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tltrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
