package meshal

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// meshaltarCommand generates procedural RPG temple altars, enchanting pedestals,
// gothic shrines, runic slabs, and wayside offering tables.
var MeshaltarCommand = &clikit.Command{
	Name:    "meshaltar",
	Summary: "Generate procedural RPG temple altars, enchanting pedestals, gothic shrines, runic slabs, standing-stone, cathedral and obsidian altars, and rune altars",
	Define:  maltDefine,
}

type maltResult struct {
	clikit.Result
	Style       authorcore.MeshAltarStyle `json:"style"`
	Width       float64                   `json:"width"`
	Depth       float64                   `json:"depth"`
	Height      float64                   `json:"height"`
	Steps       bool                      `json:"steps"`
	Candles     bool                      `json:"candles"`
	Glow        bool                      `json:"glow"`
	StoneColor  string                    `json:"stoneColor"`
	ClothColor  string                    `json:"clothColor"`
	AccentColor string                    `json:"accentColor"`
	Seed        int64                     `json:"seed"`
	File        string                    `json:"file"`
	Bytes       int                       `json:"bytes"`
	Meshes      int                       `json:"meshes"`
	Materials   []string                  `json:"materials"`
	Vertices    int                       `json:"vertices"`
	Triangles   int                       `json:"triangles"`
	Bounds      scenecore4.Box            `json:"bounds"`
	HasUVs      bool                      `json:"hasUVs"`
	HasTangents bool                      `json:"hasTangents"`
	HasEmissive bool                      `json:"hasEmissive"`
}

func maltDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		style       string
		width       float64
		depth       float64
		height      float64
		steps       bool
		candles     bool
		glow        bool
		stoneColor  string
		clothColor  string
		accentColor string
		seed        int64
		out         string
		asJSON      bool
		pillars     int
		glowAmount  float64
	)

	fs.StringVar(&style, "style", string(authorcore.DefaultMeshAltarStyle),
		fmt.Sprintf("altar preset `style`: %s, one of %s, the druid standing-stone, gothic marble cathedral and obsidian ritual altars, or one of %s, the arcane enchanting, druidic standing-stone table and obsidian shrine rune altars with pillars", strings.Join(authorcore.MeshAltarStyleNames(), ", "), strings.Join(maltsStyleNames, ", "), strings.Join(mrnaStyleNames, ", ")))
	fs.Float64Var(&width, "width", authorcore.DefaultMeshAltarWidth, "overall altar width in `metres` (the style default when unset with "+strings.Join(maltsStyleNames, ", ")+", "+strings.Join(mrnaStyleNames, ", ")+")")
	fs.Float64Var(&depth, "depth", authorcore.DefaultMeshAltarDepth, "overall altar depth in `metres` (the style default when unset with "+strings.Join(maltsStyleNames, ", ")+", "+strings.Join(mrnaStyleNames, ", ")+")")
	fs.Float64Var(&height, "height", authorcore.DefaultMeshAltarHeight, "overall altar height in `metres` (the style default when unset with "+strings.Join(maltsStyleNames, ", ")+", "+strings.Join(mrnaStyleNames, ", ")+")")
	fs.BoolVar(&steps, "steps", true, "add a stepped stone dais base underneath the altar")
	fs.BoolVar(&candles, "candles", true, "add wax pillar candles with flame tips at the altar corners")
	fs.BoolVar(&glow, "lit", true, "enable emissive glow on runes, flames and arcane focus")
	fs.StringVar(&stoneColor, "stone-color", authorcore.DefaultMeshAltarStoneColor, "primary carved stone hex `color` (#RRGGBB)")
	fs.StringVar(&clothColor, "cloth-color", authorcore.DefaultMeshAltarClothColor, "altar cloth or offering wood hex `color` (#RRGGBB)")
	fs.StringVar(&accentColor, "accent-color", authorcore.DefaultMeshAltarAccentColor, "trim metal and emissive glow hex `color` (#RRGGBB)")
	fs.Int64Var(&seed, "seed", authorcore.DefaultMeshAltarSeed, "deterministic RNG `seed` for stone and candle variation")
	fs.IntVar(&pillars, "pillars", 0, "number of surrounding pillars, monoliths or braziers with "+strings.Join(mrnaStyleNames, ", ")+" (2..8; 0 uses style default)")
	fs.Float64Var(&glowAmount, "glow-intensity", mrnaDefaultGlow, "emissive rune and crystal `intensity` multiplier with -lit and "+strings.Join(mrnaStyleNames, ", ")+" (>= 0)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh altar takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("gen mesh altar needs -o <out.glb>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if _, ok := maltsStyleValues[styleNorm]; ok {
			return maltsRun(a, set, maltsArgs{style: styleNorm, width: width, depth: depth, height: height, lit: glow, seed: seed, out: strings.TrimSpace(out), asJSON: asJSON})
		}
		if _, ok := mrnaStyleValues[styleNorm]; ok {
			return mrnaRun(a, set, mrnaArgs{style: styleNorm, width: width, depth: depth, height: height, pillars: pillars, lit: glow, glow: glowAmount, seed: seed, out: strings.TrimSpace(out), asJSON: asJSON})
		}
		for _, name := range []string{"pillars", "glow-intensity"} {
			if set[name] {
				return clikit.Usagef("-%s applies only to -style %s", name, strings.Join(mrnaStyleNames, ", "))
			}
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if width <= 0 {
			return clikit.Usagef("-width must be positive, got %v", width)
		}
		if depth <= 0 {
			return clikit.Usagef("-depth must be positive, got %v", depth)
		}
		if height <= 0 {
			return clikit.Usagef("-height must be positive, got %v", height)
		}

		opts := authorcore.MeshAltarOptions{
			Style:       authorcore.MeshAltarStyle(style),
			Width:       width,
			Depth:       depth,
			Height:      height,
			Steps:       &steps,
			Candles:     &candles,
			Glow:        &glow,
			StoneColor:  stoneColor,
			ClothColor:  clothColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		report, nBytes, err := authorcore.WriteMeshAltarGLB(out, opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		doc := maltResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "meshaltar",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:       report.Style,
			Width:       report.Width,
			Depth:       report.Depth,
			Height:      report.Height,
			Steps:       report.Steps,
			Candles:     report.Candles,
			Glow:        report.Glow,
			StoneColor:  report.StoneColor,
			ClothColor:  report.ClothColor,
			AccentColor: report.AccentColor,
			Seed:        report.Seed,
			File:        out,
			Bytes:       nBytes,
			Meshes:      report.Meshes,
			Materials:   report.Materials,
			Vertices:    report.Vertices,
			Triangles:   report.Triangles,
			Bounds:      report.Bounds,
			HasUVs:      report.HasUVs,
			HasTangents: report.HasTangents,
			HasEmissive: report.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s altar (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Style, report.Width, report.Depth, report.Height, report.Seed, report.Vertices, report.Triangles, out, nBytes)
		})
	}
}
