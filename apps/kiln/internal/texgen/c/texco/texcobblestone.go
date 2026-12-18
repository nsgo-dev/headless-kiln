package texco

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexcobblestoneCommand = &clikit.Command{
	Name:    "texcobblestone",
	Summary: "Synthesize seamless procedural cobblestone, flagstone, fan-paver, ashlar, and riverstone PBR street textures",
	Define:  tcblsDefine,
}

type tcblsResult struct {
	clikit.Result
	media.TexCobblestoneReport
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
	)

	fs.IntVar(&width, "width", media.DefaultTexCobblestoneWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexCobblestoneDim, media.MaxTexCobblestoneDim))
	fs.IntVar(&height, "height", media.DefaultTexCobblestoneHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexCobblestoneDim, media.MaxTexCobblestoneDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexCobblestonePattern), "paving `pattern` ("+strings.Join(media.ListTexCobblestonePatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexCobblestoneMode), "primary output `mode` ("+strings.Join(media.ListTexCobblestoneModes(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexCobblestoneScale, fmt.Sprintf("tile cell grid `count` for seamless tiling (%d..%d)", media.MinTexCobblestoneScale, media.MaxTexCobblestoneScale))
	fs.Float64Var(&jitter, "jitter", media.DefaultTexCobblestoneJitter, fmt.Sprintf("Voronoi and stone irregularity `amount` (%g..%g)", media.MinTexCobblestoneJitter, media.MaxTexCobblestoneJitter))
	fs.Float64Var(&gap, "gap", media.DefaultTexCobblestoneGap, fmt.Sprintf("mortar joint `width` (%g..%g)", media.MinTexCobblestoneGap, media.MaxTexCobblestoneGap))
	fs.Float64Var(&roundness, "roundness", media.DefaultTexCobblestoneRoundness, fmt.Sprintf("stone crown dome and bevel `rounding` (%g..%g)", media.MinTexCobblestoneRoundness, media.MaxTexCobblestoneRoundness))
	fs.Float64Var(&moss, "moss", media.DefaultTexCobblestoneMoss, fmt.Sprintf("green `moss` growth inside mortar crevices (%g..%g)", media.MinTexCobblestoneMoss, media.MaxTexCobblestoneMoss))
	fs.StringVar(&color1, "color1", media.DefaultTexCobblestoneColor1, "primary stone `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", media.DefaultTexCobblestoneColor2, "secondary stone `#RRGGBB` hex color")
	fs.StringVar(&mortarColor, "mortar-color", media.DefaultTexCobblestoneMortarColor, "recessed mortar `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexCobblestoneSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output texture PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion stone-vs-joint mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texcobblestone takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texcobblestone requires -o <output.png>")
		}

		pattern, err := media.ParseTexCobblestonePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := media.ParseTexCobblestoneMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tcblsCheckIntRange("width", width, media.MinTexCobblestoneDim, media.MaxTexCobblestoneDim); err != nil {
			return err
		}
		if err := tcblsCheckIntRange("height", height, media.MinTexCobblestoneDim, media.MaxTexCobblestoneDim); err != nil {
			return err
		}
		if err := tcblsCheckIntRange("scale", scale, media.MinTexCobblestoneScale, media.MaxTexCobblestoneScale); err != nil {
			return err
		}
		if err := tcblsCheckFloatRange("jitter", jitter, media.MinTexCobblestoneJitter, media.MaxTexCobblestoneJitter); err != nil {
			return err
		}
		if err := tcblsCheckFloatRange("gap", gap, media.MinTexCobblestoneGap, media.MaxTexCobblestoneGap); err != nil {
			return err
		}
		if err := tcblsCheckFloatRange("roundness", roundness, media.MinTexCobblestoneRoundness, media.MaxTexCobblestoneRoundness); err != nil {
			return err
		}
		if err := tcblsCheckFloatRange("moss", moss, media.MinTexCobblestoneMoss, media.MaxTexCobblestoneMoss); err != nil {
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

		opts := media.TexCobblestoneOptions{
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

		report, err := media.GenerateTexCobblestoneFile(out, opts)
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
