package text

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexterrazzoCommand = &clikit.Command{
	Name:    "texterrazzo",
	Summary: "Synthesize seamless procedural Venetian, modern, dark, pastel, and brass-inlay terrazzo PBR textures",
	Define:  ttrzDefine,
	Out:     clikit.OutByStyle,
}

type ttrzResult struct {
	clikit.Result
	mediatexthatch.TexTerrazzoReport
}

func ttrzDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
		repeat       int
		wear         float64
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexthatch.DefaultTexTerrazzoWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexthatch.MinTexTerrazzoDim, mediatexthatch.MaxTexTerrazzoDim))
	fs.IntVar(&height, "height", mediatexthatch.DefaultTexTerrazzoHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexthatch.MinTexTerrazzoDim, mediatexthatch.MaxTexTerrazzoDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexthatch.MinTexTerrazzoDim, mediatexthatch.MaxTexTerrazzoDim)
	fs.StringVar(&styleStr, "style", string(mediatexthatch.DefaultTexTerrazzoStyle), "terrazzo `style` ("+strings.Join(mediatexthatch.ListTexTerrazzoStyles(), ", ")+"), or polished tiles in bays that write five square maps: venetian-tile (warm Venetian marble chips), modern-tile (sparse modern chips) or basalt (dark basalt with brass chips)")
	fs.StringVar(&modeStr, "mode", string(mediatexthatch.DefaultTexTerrazzoMode), "primary output `mode` ("+strings.Join(mediatexthatch.ListTexTerrazzoModes(), ", ")+")")
	fs.Float64Var(&density, "density", mediatexthatch.DefaultTexTerrazzoDensity, fmt.Sprintf("stone chip scatter `density` multiplier (%g..%g)", mediatexthatch.MinTexTerrazzoDensity, mediatexthatch.MaxTexTerrazzoDensity))
	fs.Float64Var(&chipScale, "chip-scale", mediatexthatch.DefaultTexTerrazzoChipScale, fmt.Sprintf("stone chip size `scale` multiplier (%g..%g)", mediatexthatch.MinTexTerrazzoChipScale, mediatexthatch.MaxTexTerrazzoChipScale))
	fs.IntVar(&grid, "grid", mediatexthatch.DefaultTexTerrazzoGrid, fmt.Sprintf("brass divider strip panel `count` per tile axis for brass style (%d..%d)", mediatexthatch.MinTexTerrazzoGrid, mediatexthatch.MaxTexTerrazzoGrid))
	fs.StringVar(&baseColor, "base-color", "", "optional `#RRGGBB` hex override for cement binder color")
	fs.Int64Var(&seed, "seed", mediatexthatch.DefaultTexTerrazzoSeed, "deterministic integer `seed`")
	fs.IntVar(&repeat, "repeat", ttrztDefaultRepeat, fmt.Sprintf("with venetian-tile, modern-tile and basalt, tile bay `repeat` count per axis (%d..%d)", ttrztMinRepeat, ttrztMaxRepeat))
	fs.Float64Var(&wear, "wear", ttrztDefaultWear, fmt.Sprintf("with venetian-tile, modern-tile and basalt, surface scuffing, micro-pitting, and matte `wear` intensity (%g..%g)", ttrztMinWear, ttrztMaxWear))
	fs.StringVar(&out, "o", "", "primary output texture PNG `file`; with venetian-tile, modern-tile and basalt, "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion chip-vs-binder mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex terrazzo takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex terrazzo requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := clikit.CheckTextureOut(out, ttrzTileStyles[strings.ToLower(strings.TrimSpace(styleStr))] != ""); err != nil {
			return err
		}
		if key := strings.ToLower(strings.TrimSpace(styleStr)); ttrzTileStyles[key] != "" {
			for _, name := range ttrzOwnOnly {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -style %s", name, key)
				}
			}
			size := ttrztDefaultSize
			if set["size"] {
				if width != height {
					return clikit.Usagef("-size takes one number, N, with -style %s, whose maps are square", key)
				}
				size = width
			}
			return ttrztRun(a, strings.TrimSpace(out), key, size, repeat, baseColor, wear, seed, asJSON)
		}
		for _, name := range []string{"repeat", "wear"} {
			if set[name] {
				return clikit.Usagef("-%s applies to -style %s only", name, strings.Join(ttrzTileNames, ", "))
			}
		}

		style, err := mediatexthatch.ParseTexTerrazzoStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v, or %s", err, strings.Join(ttrzTileNames, ", "))
		}
		mode, err := mediatexthatch.ParseTexTerrazzoMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := ttrzCheckIntRange("width", width, mediatexthatch.MinTexTerrazzoDim, mediatexthatch.MaxTexTerrazzoDim); err != nil {
			return err
		}
		if err := ttrzCheckIntRange("height", height, mediatexthatch.MinTexTerrazzoDim, mediatexthatch.MaxTexTerrazzoDim); err != nil {
			return err
		}
		if err := ttrzCheckFloatRange("density", density, mediatexthatch.MinTexTerrazzoDensity, mediatexthatch.MaxTexTerrazzoDensity); err != nil {
			return err
		}
		if err := ttrzCheckFloatRange("chip-scale", chipScale, mediatexthatch.MinTexTerrazzoChipScale, mediatexthatch.MaxTexTerrazzoChipScale); err != nil {
			return err
		}
		if err := ttrzCheckIntRange("grid", grid, mediatexthatch.MinTexTerrazzoGrid, mediatexthatch.MaxTexTerrazzoGrid); err != nil {
			return err
		}
		if strings.TrimSpace(baseColor) != "" {
			if err := ttrzCheckHexColor("base-color", baseColor); err != nil {
				return err
			}
		}

		opts := mediatexthatch.TexTerrazzoOptions{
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

		report, err := mediatexthatch.GenerateTexTerrazzoFile(out, opts)
		if err != nil {
			return err
		}

		doc := ttrzResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texterrazzo"},
			TexTerrazzoReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, chips=%d, coverage=%.3f, seam=%.4f/%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.ChipCount, report.ChipFraction, report.HorizSeamMAE, report.VertSeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ttrzCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ttrzCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func ttrzCheckHexColor(name, s string) error {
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
