package texba

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexbarkCommand = &clikit.Command{
	Name:    "texbark",
	Summary: "Synthesize seamless procedural tree bark furrows, birch lenticels, pine plates and mossy trunks, or five PBR maps of ponderosa pine, giant redwood, mossy spruce, charred pine, paper, silver, mature and mossy birch and mossy oak bark",
	Define:  tbarkDefine,
	Out:     clikit.OutByStyle,
}

type tbarkResult struct {
	clikit.Result
	mediaexr.TexBarkReport
}

// tbarkVariants are the generators merged into gen tex bark.
var tbarkVariants = []clikit.Variant{tbrkpVariant, tpnbkVariant, tbrkbVariant, tbrchVariant, tmsbkVariant}

func tbarkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		speciesStr string
		scale      int
		depth      float64
		moss       float64
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", mediaexr.DefaultTexBarkWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexBarkDim, mediaexr.MaxTexBarkDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexBarkHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexBarkDim, mediaexr.MaxTexBarkDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexBarkDim, mediaexr.MaxTexBarkDim)
	fs.StringVar(&speciesStr, "species", string(mediaexr.DefaultTexBarkSpecies), "tree bark `species` ("+strings.Join(mediaexr.ListTexBarkSpecies(), ", ")+")")
	fs.IntVar(&scale, "scale", mediaexr.DefaultTexBarkScale, fmt.Sprintf("integer periodic base `frequency` for seamless tiling (%d..%d)", mediaexr.MinTexBarkScale, mediaexr.MaxTexBarkScale))
	fs.Float64Var(&depth, "depth", mediaexr.DefaultTexBarkDepth, fmt.Sprintf("furrow and fissure `depth` contrast (%g..%g)", mediaexr.MinTexBarkDepth, mediaexr.MaxTexBarkDepth))
	fs.Float64Var(&moss, "moss", mediaexr.DefaultTexBarkMoss, fmt.Sprintf("organic forest `moss` and lichen coverage in crevices (%g..%g)", mediaexr.MinTexBarkMoss, mediaexr.MaxTexBarkMoss))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexBarkSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output tree bark texture PNG `file`; with a species other than "+strings.Join(mediaexr.ListTexBarkSpecies(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "species", tbarkVariants...)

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
			return clikit.Usagef("gen tex bark takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex bark requires -o <output.png>")
		}

		species, err := mediaexr.ParseTexBarkSpecies(speciesStr)
		if err != nil {
			return clikit.Usagef("-species must be one of %s, got %q", strings.Join(clikit.VariantValues(mediaexr.ListTexBarkSpecies(), tbarkVariants...), ", "), speciesStr)
		}
		if err := tbarkCheckIntRange("width", width, mediaexr.MinTexBarkDim, mediaexr.MaxTexBarkDim); err != nil {
			return err
		}
		if err := tbarkCheckIntRange("height", height, mediaexr.MinTexBarkDim, mediaexr.MaxTexBarkDim); err != nil {
			return err
		}
		if err := tbarkCheckIntRange("scale", scale, mediaexr.MinTexBarkScale, mediaexr.MaxTexBarkScale); err != nil {
			return err
		}
		if err := tbarkCheckFloatRange("depth", depth, mediaexr.MinTexBarkDepth, mediaexr.MaxTexBarkDepth); err != nil {
			return err
		}
		if err := tbarkCheckFloatRange("moss", moss, mediaexr.MinTexBarkMoss, mediaexr.MaxTexBarkMoss); err != nil {
			return err
		}

		opts := mediaexr.TexBarkOptions{
			Width:     width,
			Height:    height,
			Species:   species,
			Scale:     scale,
			Depth:     depth,
			Moss:      moss,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := mediaexr.GenerateTexBarkFile(out, opts)
		if err != nil {
			return err
		}

		doc := tbarkResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texbark"},
			TexBarkReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, species=%s, scale=%d, moss=%.2f, heightmap=%v, luma=%.4f, edgeDiff=%.4f)\n",
				report.Output, report.Width, report.Height, report.Species, report.Scale,
				report.Moss, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbarkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbarkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
