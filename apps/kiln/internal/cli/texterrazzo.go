package cli

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texterrazzoCommand = &command{
	name:    "texterrazzo",
	summary: "Synthesize seamless procedural Venetian, modern, dark, pastel, and brass-inlay terrazzo PBR textures",
	define:  ttrzDefine,
}

type ttrzResult struct {
	result
	media.TexTerrazzoReport
}

func ttrzDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		styleStr     string
		modeStr      string
		density      float64
		chipScale    float64
		grid         int
		baseColor    string
		seed         int64
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexTerrazzoWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexTerrazzoDim, media.MaxTexTerrazzoDim))
	fs.IntVar(&height, "height", media.DefaultTexTerrazzoHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexTerrazzoDim, media.MaxTexTerrazzoDim))
	fs.StringVar(&styleStr, "style", string(media.DefaultTexTerrazzoStyle), "terrazzo `style` ("+strings.Join(media.ListTexTerrazzoStyles(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexTerrazzoMode), "primary output `mode` ("+strings.Join(media.ListTexTerrazzoModes(), ", ")+")")
	fs.Float64Var(&density, "density", media.DefaultTexTerrazzoDensity, fmt.Sprintf("stone chip scatter `density` multiplier (%g..%g)", media.MinTexTerrazzoDensity, media.MaxTexTerrazzoDensity))
	fs.Float64Var(&chipScale, "chip-scale", media.DefaultTexTerrazzoChipScale, fmt.Sprintf("stone chip size `scale` multiplier (%g..%g)", media.MinTexTerrazzoChipScale, media.MaxTexTerrazzoChipScale))
	fs.IntVar(&grid, "grid", media.DefaultTexTerrazzoGrid, fmt.Sprintf("brass divider strip panel `count` per tile axis for brass style (%d..%d)", media.MinTexTerrazzoGrid, media.MaxTexTerrazzoGrid))
	fs.StringVar(&baseColor, "base-color", "", "optional `#RRGGBB` hex override for cement binder color")
	fs.Int64Var(&seed, "seed", media.DefaultTexTerrazzoSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output texture PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion chip-vs-binder mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("texterrazzo takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texterrazzo requires -o <output.png>")
		}

		style, err := media.ParseTexTerrazzoStyle(styleStr)
		if err != nil {
			return usagef("-style: %v", err)
		}
		mode, err := media.ParseTexTerrazzoMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if err := ttrzCheckIntRange("width", width, media.MinTexTerrazzoDim, media.MaxTexTerrazzoDim); err != nil {
			return err
		}
		if err := ttrzCheckIntRange("height", height, media.MinTexTerrazzoDim, media.MaxTexTerrazzoDim); err != nil {
			return err
		}
		if err := ttrzCheckFloatRange("density", density, media.MinTexTerrazzoDensity, media.MaxTexTerrazzoDensity); err != nil {
			return err
		}
		if err := ttrzCheckFloatRange("chip-scale", chipScale, media.MinTexTerrazzoChipScale, media.MaxTexTerrazzoChipScale); err != nil {
			return err
		}
		if err := ttrzCheckIntRange("grid", grid, media.MinTexTerrazzoGrid, media.MaxTexTerrazzoGrid); err != nil {
			return err
		}
		if strings.TrimSpace(baseColor) != "" {
			if err := ttrzCheckHexColor("base-color", baseColor); err != nil {
				return err
			}
		}

		opts := media.TexTerrazzoOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Density:      density,
			ChipScale:    chipScale,
			Grid:         grid,
			BaseColor:    baseColor,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := media.GenerateTexTerrazzoFile(out, opts)
		if err != nil {
			return err
		}

		doc := ttrzResult{
			result:            result{Version: jsonVersion, Command: "texterrazzo"},
			TexTerrazzoReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, style=%s, mode=%s, chips=%d, coverage=%.3f, seam=%.4f/%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.ChipCount, report.ChipFraction, report.HorizSeamMAE, report.VertSeamMAE)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func ttrzCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ttrzCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func ttrzCheckHexColor(name, s string) error {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return usagef("-%s: invalid hex color %q (want #RRGGBB)", name, s)
	}
	if _, err := strconv.ParseUint(raw, 16, 32); err != nil {
		return usagef("-%s: invalid hex color %q (want #RRGGBB)", name, s)
	}
	return nil
}
