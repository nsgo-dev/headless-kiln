package texca

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexcarpetCommand = &clikit.Command{
	Name:    "texcarpet",
	Summary: "Synthesize seamless procedural hotel corridor carpet, Persian rug, tatami mat, plush shag and ceremonial runner, or five PBR maps of a Persian medallion carpet, tribal kilim rug and royal hall runner",
	Define:  tcrpCarpetDefine,
	Out:     clikit.OutByStyle,
}

type tcrpCarpetResult struct {
	clikit.Result
	mediaexr.TexCarpetReport
}

// tcrpCarpetVariants are the generators merged into gen tex carpet.
var tcrpCarpetVariants = []clikit.Variant{tcrppVariant}

func tcrpCarpetDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		scale      int
		pile       float64
		wear       float64
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", mediaexr.DefaultTexCarpetWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexCarpetDim, mediaexr.MaxTexCarpetDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexCarpetHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexCarpetDim, mediaexr.MaxTexCarpetDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexCarpetDim, mediaexr.MaxTexCarpetDim)
	fs.StringVar(&patternStr, "pattern", string(mediaexr.DefaultTexCarpetPattern), "carpet or mat `pattern` ("+strings.Join(mediaexr.ListTexCarpetPatterns(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediaexr.DefaultTexCarpetPreset), "color palette `finish` ("+strings.Join(mediaexr.ListTexCarpetPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediaexr.DefaultTexCarpetScale, fmt.Sprintf("integer motif repeat `count` across the tile (%d..%d)", mediaexr.MinTexCarpetScale, mediaexr.MaxTexCarpetScale))
	fs.Float64Var(&pile, "pile", mediaexr.DefaultTexCarpetPile, fmt.Sprintf("tufted yarn and pile micro-texture `amplitude` (%g..%g)", mediaexr.MinTexCarpetPile, mediaexr.MaxTexCarpetPile))
	fs.Float64Var(&wear, "wear", mediaexr.DefaultTexCarpetWear, fmt.Sprintf("traffic-path fading and pile compression `wear` (%g..%g)", mediaexr.MinTexCarpetWear, mediaexr.MaxTexCarpetWear))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale pile/weave heightmap instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCarpetSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output carpet texture PNG `file`; with a pattern other than "+strings.Join(mediaexr.ListTexCarpetPatterns(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "pattern", tcrpCarpetVariants...)
	fs.Lookup("pattern").Usage += "; kiln gen tex tatami is the full version of tatami"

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
			return clikit.Usagef("gen tex carpet takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex carpet requires -o <output.png>")
		}

		pattern, err := mediaexr.ParseTexCarpetPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern must be one of %s, got %q", strings.Join(clikit.VariantValues(mediaexr.ListTexCarpetPatterns(), tcrpCarpetVariants...), ", "), patternStr)
		}
		preset, err := mediaexr.ParseTexCarpetPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tcrpCarpetCheckIntRange("width", width, mediaexr.MinTexCarpetDim, mediaexr.MaxTexCarpetDim); err != nil {
			return err
		}
		if err := tcrpCarpetCheckIntRange("height", height, mediaexr.MinTexCarpetDim, mediaexr.MaxTexCarpetDim); err != nil {
			return err
		}
		if err := tcrpCarpetCheckIntRange("scale", scale, mediaexr.MinTexCarpetScale, mediaexr.MaxTexCarpetScale); err != nil {
			return err
		}
		if err := tcrpCarpetCheckFloatRange("pile", pile, mediaexr.MinTexCarpetPile, mediaexr.MaxTexCarpetPile); err != nil {
			return err
		}
		if err := tcrpCarpetCheckFloatRange("wear", wear, mediaexr.MinTexCarpetWear, mediaexr.MaxTexCarpetWear); err != nil {
			return err
		}

		opts := mediaexr.TexCarpetOptions{
			Width:     width,
			Height:    height,
			Pattern:   pattern,
			Preset:    preset,
			Scale:     scale,
			Pile:      pile,
			Wear:      wear,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := mediaexr.GenerateTexCarpetFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcrpCarpetResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texcarpet"},
			TexCarpetReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, scale=%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrpCarpetCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrpCarpetCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
