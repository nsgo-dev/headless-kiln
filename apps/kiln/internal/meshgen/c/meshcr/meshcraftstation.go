package meshcr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// mfrgDefaultStyle is the craftstation default; the library's own default, grindstone, stays reachable as -style grindstone, while kiln gen mesh grindstone builds full sharpening wheels.
const mfrgDefaultStyle = "quench"

var MeshcraftstationCommand = &clikit.Command{
	Name:    "meshcraftstation",
	Summary: "Generate procedural RPG blacksmith crafting station GLBs (quench, grindstone, weaponrack, tanning, alchemy)",
	Define:  mfrgDefine,
}

type mfrgResult struct {
	clikit.Result
	authormeshglobe.MeshForgeReport
}

func mfrgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshForgeOptions()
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
	fs.StringVar(&style, "style", mfrgDefaultStyle, "station `style`: quench, grindstone, weaponrack, tanning, or alchemy (kiln gen mesh grindstone builds full sharpening wheels); kiln gen mesh alchemystand is the full version of alchemy")
	fs.Float64Var(&scale, "scale", defaults.Scale, "overall size `scale` multiplier (0.5..2.0)")
	fs.BoolVar(&stocked, "stocked", defaults.Stocked, "populate station with props (blades, glowing flasks, resting tongs/ingots, tools)")
	fs.StringVar(&woodColor, "wood-color", "", "timber base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&metalColor, "metal-color", "", "forged hardware base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", "", "style accent `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle geometry and placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh craftstation takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh craftstation needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "grindstone", "quench", "weaponrack", "tanning", "alchemy":
		default:
			return clikit.Usagef("-style must be grindstone, quench, weaponrack, tanning, or alchemy, got %q", style)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < 0.5 || scale > 2.0 {
			return clikit.Usagef("-scale must be finite and in [0.5, 2.0], got %v", scale)
		}

		opts := authormeshglobe.MeshForgeOptions{
			Style:       style,
			Scale:       scale,
			Stocked:     stocked,
			WoodColor:   woodColor,
			MetalColor:  metalColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := authormeshglobe.WriteMeshForgeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrgResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshcraftstation"},
			MeshForgeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, scale=%.2f, stocked=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Scale, rep.Stocked, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
