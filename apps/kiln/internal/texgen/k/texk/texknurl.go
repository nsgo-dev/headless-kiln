package texk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexknurlCommand = &clikit.Command{
	Name:    "texknurl",
	Summary: "Synthesize seamless procedural diamond knurling, carbon-fiber weave, stippling, speaker grille and rubber tread, or five PBR maps of machined metal grip knurling, diamond, straight or annular",
	Define:  tknrDefine,
	Out:     clikit.OutByStyle,
}

type tknrResult struct {
	clikit.Result
	mediatexmagic.TexKnurlReport
}

// tknrVariants are the generators merged into gen tex knurl.
var tknrVariants = []clikit.Variant{tknrlVariant}

func tknrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		scale      int
		depth      float64
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", mediatexmagic.DefaultTexKnurlWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexmagic.MinTexKnurlDim, mediatexmagic.MaxTexKnurlDim))
	fs.IntVar(&height, "height", mediatexmagic.DefaultTexKnurlHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexmagic.MinTexKnurlDim, mediatexmagic.MaxTexKnurlDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexmagic.MinTexKnurlDim, mediatexmagic.MaxTexKnurlDim)
	fs.StringVar(&patternStr, "pattern", string(mediatexmagic.DefaultTexKnurlPattern), "knurl/grip surface `pattern` ("+strings.Join(mediatexmagic.ListTexKnurlPatterns(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexmagic.DefaultTexKnurlPreset), "material color `finish` ("+strings.Join(mediatexmagic.ListTexKnurlPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexmagic.DefaultTexKnurlScale, fmt.Sprintf("integer tile repeat `count` across the texture (%d..%d)", mediatexmagic.MinTexKnurlScale, mediatexmagic.MaxTexKnurlScale))
	fs.Float64Var(&depth, "depth", mediatexmagic.DefaultTexKnurlDepth, fmt.Sprintf("relief `depth` and cavity shadow contrast (%g..%g)", mediatexmagic.MinTexKnurlDepth, mediatexmagic.MaxTexKnurlDepth))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediatexmagic.DefaultTexKnurlSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output knurl texture PNG `file`; with a pattern other than "+strings.Join(mediatexmagic.ListTexKnurlPatterns(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "pattern", tknrVariants...)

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
			return clikit.Usagef("gen tex knurl takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex knurl requires -o <output.png>")
		}

		pattern, err := mediatexmagic.ParseTexKnurlPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexmagic.ListTexKnurlPatterns(), tknrVariants...), ", "), patternStr)
		}
		preset, err := mediatexmagic.ParseTexKnurlPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tknrCheckIntRange("width", width, mediatexmagic.MinTexKnurlDim, mediatexmagic.MaxTexKnurlDim); err != nil {
			return err
		}
		if err := tknrCheckIntRange("height", height, mediatexmagic.MinTexKnurlDim, mediatexmagic.MaxTexKnurlDim); err != nil {
			return err
		}
		if err := tknrCheckIntRange("scale", scale, mediatexmagic.MinTexKnurlScale, mediatexmagic.MaxTexKnurlScale); err != nil {
			return err
		}
		if err := tknrCheckFloatRange("depth", depth, mediatexmagic.MinTexKnurlDepth, mediatexmagic.MaxTexKnurlDepth); err != nil {
			return err
		}

		opts := mediatexmagic.TexKnurlOptions{
			Width:     width,
			Height:    height,
			Pattern:   pattern,
			Preset:    preset,
			Scale:     scale,
			Depth:     depth,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := mediatexmagic.GenerateTexKnurlFile(out, opts)
		if err != nil {
			return err
		}

		doc := tknrResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texknurl"},
			TexKnurlReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, scale=%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tknrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tknrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
