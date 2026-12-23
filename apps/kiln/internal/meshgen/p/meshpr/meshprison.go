package meshpr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshprisonCommand = &clikit.Command{
	Name:    "meshprison",
	Summary: "Generate procedural prison compound, cellblock, Alcatraz, sheriff jail, and sci-fi detention GLBs",
	Define:  mprsDefine,
}

type mprsResult struct {
	clikit.Result
	authormeshrocket.MeshPrisonReport
}

func mprsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshPrisonOptions()
	var (
		outPath       string
		preset        string
		length        float64
		width         float64
		height        float64
		cells         int
		tiers         int
		towers        int
		segments      int
		seed          int64
		concreteColor string
		steelColor    string
		wireColor     string
		glassColor    string
		lightColor    string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "prison `preset`: compound, cellblock, alcatraz, sheriff, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "overall compound or building `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall compound or building `width` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall structure `height` along Y in meters (> 0)")
	fs.IntVar(&cells, "cells", defaults.Cells, "number of prison `cells` per row or bay (1..24)")
	fs.IntVar(&tiers, "tiers", defaults.Tiers, "number of stacked cellblock `tiers` (1..4)")
	fs.IntVar(&towers, "towers", defaults.Towers, "number of guard watchtowers or security `towers` (0..8)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for cylindrical and curved elements (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle architectural variation")
	fs.StringVar(&concreteColor, "concrete-color", defaults.ConcreteColor, "concrete, stone, or timber wall `color` in #RRGGBB hex")
	fs.StringVar(&steelColor, "steel-color", defaults.SteelColor, "forged steel bars, catwalk, and gate `color` in #RRGGBB hex")
	fs.StringVar(&wireColor, "wire-color", defaults.WireColor, "razor-wire, trim, and hardware `color` in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "watchtower and booth glazing `color` in #RRGGBB hex")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive searchlight, lamp, or laser-grid `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh prison takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh prison needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "compound", "cellblock", "alcatraz", "sheriff", "scifi":
		default:
			return clikit.Usagef("-preset must be compound, cellblock, alcatraz, sheriff, or scifi, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if cells < 1 || cells > 24 {
			return clikit.Usagef("-cells must be in [1, 24], got %d", cells)
		}
		if tiers < 1 || tiers > 4 {
			return clikit.Usagef("-tiers must be in [1, 4], got %d", tiers)
		}
		if towers < 0 || towers > 8 {
			return clikit.Usagef("-towers must be in [0, 8], got %d", towers)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshrocket.MeshPrisonOptions{
			Preset:        preset,
			Length:        length,
			Width:         width,
			Height:        height,
			Cells:         cells,
			Tiers:         tiers,
			Towers:        towers,
			Segments:      segments,
			Seed:          seed,
			ConcreteColor: concreteColor,
			SteelColor:    steelColor,
			WireColor:     wireColor,
			GlassColor:    glassColor,
			LightColor:    lightColor,
		}

		rep, err := authormeshrocket.WriteMeshPrisonGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprsResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshprison"},
			MeshPrisonReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, cells=%d, tiers=%d, towers=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Cells, rep.Tiers, rep.Towers, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
