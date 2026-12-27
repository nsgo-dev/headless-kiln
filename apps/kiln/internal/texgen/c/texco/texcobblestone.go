package texco

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexcobblestoneCommand = &clikit.Command{
	Name:    "texcobblestone",
	Summary: "Synthesize seamless procedural stone paving: cobblestone, flagstone, fan pavers, ashlar, riverstone and street setts with gap, moss and colour controls as one PNG and optional companion maps, or a European street of fan-arch granite setts, medieval cobbles and wet, rainy, puddled or mossy paving as five PBR maps",
	Define:  tcblsDefine,
	Out:     clikit.OutByStyle,
}

// tcblsVariants are the street paving merged into gen tex cobblestone.
var tcblsVariants = []clikit.Variant{tcbstVariant, twcblVariant}

type tcblsResult struct {
	clikit.Result
	mediaexr.TexCobblestoneReport
}

func tcblsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		patternStr   string
		modeStr      string
		scale        int
		jitter       float64
		gap          float64
		roundness    float64
		moss         float64
		color1       string
		color2       string
		mortarColor  string
		seed         int64
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		asJSON       bool
		preset       string
		heightMap    bool
	)

	fs.IntVar(&width, "width", mediaexr.DefaultTexCobblestoneWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexCobblestoneDim, mediaexr.MaxTexCobblestoneDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexCobblestoneHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexCobblestoneDim, mediaexr.MaxTexCobblestoneDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexCobblestoneDim, mediaexr.MaxTexCobblestoneDim)
	fs.StringVar(&patternStr, "pattern", string(mediaexr.DefaultTexCobblestonePattern), "paving `pattern` ("+strings.Join(mediaexr.ListTexCobblestonePatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexCobblestoneMode), "primary output `mode` ("+strings.Join(mediaexr.ListTexCobblestoneModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediaexr.DefaultTexCobblestoneScale, fmt.Sprintf("tile cell grid `count` for seamless tiling (%d..%d)", mediaexr.MinTexCobblestoneScale, mediaexr.MaxTexCobblestoneScale))
	fs.Float64Var(&jitter, "jitter", mediaexr.DefaultTexCobblestoneJitter, fmt.Sprintf("Voronoi and stone irregularity `amount` (%g..%g)", mediaexr.MinTexCobblestoneJitter, mediaexr.MaxTexCobblestoneJitter))
	fs.Float64Var(&gap, "gap", mediaexr.DefaultTexCobblestoneGap, fmt.Sprintf("mortar joint `width` (%g..%g)", mediaexr.MinTexCobblestoneGap, mediaexr.MaxTexCobblestoneGap))
	fs.Float64Var(&roundness, "roundness", mediaexr.DefaultTexCobblestoneRoundness, fmt.Sprintf("stone crown dome and bevel `rounding` (%g..%g)", mediaexr.MinTexCobblestoneRoundness, mediaexr.MaxTexCobblestoneRoundness))
	fs.Float64Var(&moss, "moss", mediaexr.DefaultTexCobblestoneMoss, fmt.Sprintf("green `moss` growth inside mortar crevices (%g..%g)", mediaexr.MinTexCobblestoneMoss, mediaexr.MaxTexCobblestoneMoss))
	fs.StringVar(&color1, "color1", mediaexr.DefaultTexCobblestoneColor1, "primary stone `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", mediaexr.DefaultTexCobblestoneColor2, "secondary stone `#RRGGBB` hex color")
	fs.StringVar(&mortarColor, "mortar-color", mediaexr.DefaultTexCobblestoneMortarColor, "recessed mortar `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexCobblestoneSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output texture PNG `file`; with -style "+strings.Join(clikit.VariantValues(nil, tcblsVariants...), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion stone-vs-joint mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	tcblsDefinePreset(fs, &preset, &heightMap)
	runVariant := clikit.TakeVariants(a, fs, "style", tcblsVariants...)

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
			return clikit.Usagef("gen tex cobblestone takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex cobblestone requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["style"] {
			return tcblsRunPreset(a, set, tcblsPresetArgs{
				width: width, height: height, scale: scale, pattern: patternStr, preset: preset,
				gap: gap, moss: moss, heightMap: heightMap, seed: seed, out: out, asJSON: asJSON,
			})
		}
		for _, name := range tcblsPresetOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style only", name)
			}
		}

		pattern, err := mediaexr.ParseTexCobblestonePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := mediaexr.ParseTexCobblestoneMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcblsCheckIntRange("width", width, mediaexr.MinTexCobblestoneDim, mediaexr.MaxTexCobblestoneDim); err != nil {
			return err
		}
		if err := tcblsCheckIntRange("height", height, mediaexr.MinTexCobblestoneDim, mediaexr.MaxTexCobblestoneDim); err != nil {
			return err
		}
		if err := tcblsCheckIntRange("scale", scale, mediaexr.MinTexCobblestoneScale, mediaexr.MaxTexCobblestoneScale); err != nil {
			return err
		}
		if err := tcblsCheckFloatRange("jitter", jitter, mediaexr.MinTexCobblestoneJitter, mediaexr.MaxTexCobblestoneJitter); err != nil {
			return err
		}
		if err := tcblsCheckFloatRange("gap", gap, mediaexr.MinTexCobblestoneGap, mediaexr.MaxTexCobblestoneGap); err != nil {
			return err
		}
		if err := tcblsCheckFloatRange("roundness", roundness, mediaexr.MinTexCobblestoneRoundness, mediaexr.MaxTexCobblestoneRoundness); err != nil {
			return err
		}
		if err := tcblsCheckFloatRange("moss", moss, mediaexr.MinTexCobblestoneMoss, mediaexr.MaxTexCobblestoneMoss); err != nil {
			return err
		}
		if err := tcblsCheckHexColor("color1", color1); err != nil {
			return err
		}
		if err := tcblsCheckHexColor("color2", color2); err != nil {
			return err
		}
		if err := tcblsCheckHexColor("mortar-color", mortarColor); err != nil {
			return err
		}

		opts := mediaexr.TexCobblestoneOptions{
			Width:        width,
			Height:       height,
			Pattern:      pattern,
			Mode:         mode,
			Scale:        scale,
			Jitter:       jitter,
			Gap:          gap,
			Roundness:    roundness,
			Moss:         moss,
			Color1:       color1,
			Color2:       color2,
			MortarColor:  mortarColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := mediaexr.GenerateTexCobblestoneFile(out, opts)
		if err != nil {
			return err
		}

		doc := tcblsResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "texcobblestone"},
			TexCobblestoneReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, mode=%s, scale=%d, moss=%.2f, stone=%.3f, seam=%.4f/%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Mode,
				report.Scale, report.Moss, report.StoneFraction, report.HorizSeamMAE, report.VertSeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcblsCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcblsCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcblsCheckHexColor(name, s string) error {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return clikit.Usagef("-%s: invalid hex color %q (want #RRGGBB)", name, s)
	}
	if _, err := strconv.ParseUint(raw, 16, 32); err != nil {
		return clikit.Usagef("-%s: invalid hex color %q (want #RRGGBB)", name, s)
	}
	return nil
}
