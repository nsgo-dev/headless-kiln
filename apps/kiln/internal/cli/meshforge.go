package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshforgeCommand = &command{
	name:    "meshforge",
	summary: "Generate procedural RPG blacksmith crafting station GLBs (grindstone, quench, weaponrack, tanning, alchemy)",
	define:  mfrgDefine,
}

type mfrgResult struct {
	result
	author.MeshForgeReport
}

func mfrgDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshForgeOptions()
	var (
		outPath     string
		style       string
		scale       float64
		stocked     bool
		woodColor   string
		metalColor  string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "station `style`: grindstone, quench, weaponrack, tanning, or alchemy")
	fs.Float64Var(&scale, "scale", defaults.Scale, "overall size `scale` multiplier (0.5..2.0)")
	fs.BoolVar(&stocked, "stocked", defaults.Stocked, "populate station with props (blades, glowing flasks, resting tongs/ingots, tools)")
	fs.StringVar(&woodColor, "wood-color", "", "timber base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&metalColor, "metal-color", "", "forged hardware base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", "", "style accent `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle geometry and placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshforge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshforge needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "grindstone", "quench", "weaponrack", "tanning", "alchemy":
		default:
			return usagef("-style must be grindstone, quench, weaponrack, tanning, or alchemy, got %q", style)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < 0.5 || scale > 2.0 {
			return usagef("-scale must be finite and in [0.5, 2.0], got %v", scale)
		}

		opts := author.MeshForgeOptions{
			Style:       style,
			Scale:       scale,
			Stocked:     stocked,
			WoodColor:   woodColor,
			MetalColor:  metalColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := author.WriteMeshForgeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrgResult{
			result:          result{Version: jsonVersion, Command: "meshforge"},
			MeshForgeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, scale=%.2f, stocked=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Scale, rep.Stocked, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
