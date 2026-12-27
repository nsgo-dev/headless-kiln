package meshwa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshwagonCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshwagon",
	Summary: "Generate procedural Conestoga covered, merchant, Romani vardo, prisoner cage, and alchemist peddler wagon GLBs, and a western chuck wagon, a covered merchant cart and a caravan wagon",
	Define:  mwgnDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"chuck", "western"}, {"merchant-covered", "merchant"}, {"caravan", "caravan"}},
	Command: mcwgCommand,
})

type mwgnResult struct {
	clikit.Result
	authormeshbook.MeshWagonReport
}

func mwgnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshWagonOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		wheelRadius float64
		hoops       int
		spokes      int
		cargo       bool
		segments    int
		seed        int64
		woodColor   string
		canvasColor string
		ironColor   string
		accentColor string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "wagon `style`: covered, merchant, vardo, prisoner, or peddler; kiln gen mesh horsewagon makes hay wagons, buckboards and carriages")
	fs.Float64Var(&length, "length", defaults.Length, "wagon bed `length` in meters (0 uses style default, otherwise 1.5..8.0)")
	fs.Float64Var(&width, "width", defaults.Width, "wagon bed `width` in meters (0 uses style default, otherwise 0.8..3.5)")
	fs.Float64Var(&height, "height", defaults.Height, "overall wagon `height` in meters (0 uses style default, otherwise 1.0..4.5)")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "rear spoked wheel `radius` in meters (0 uses style default, otherwise 0.25..1.2)")
	fs.IntVar(&hoops, "hoops", defaults.Hoops, "canopy hoop, rib, or bay `count` (0 uses style default, otherwise 3..12)")
	fs.IntVar(&spokes, "spokes", defaults.Spokes, "spokes per `wheel` (0 uses style default, otherwise 6..20)")
	fs.BoolVar(&cargo, "cargo", defaults.Cargo, "include style cargo, lanterns, barrels, chains, and potion props")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial cylinder and arch `segments` (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle wheel and prop variation")
	fs.StringVar(&woodColor, "wood-color", "", "timber bed and wheel `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&canvasColor, "canvas-color", "", "canvas canopy, awning, or curtain `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&ironColor, "iron-color", "", "forged iron tire, bar, and hardware `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", "", "trim, crate, barrel, and panel accent `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&lightColor, "light-color", "", "emissive lantern, window, and potion `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh wagon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh wagon needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case authormeshbook.MeshWagonPresetCovered,
			authormeshbook.MeshWagonPresetMerchant,
			authormeshbook.MeshWagonPresetVardo,
			authormeshbook.MeshWagonPresetPrisoner,
			authormeshbook.MeshWagonPresetPeddler:
		default:
			return clikit.Usagef("-style must be covered, merchant, vardo, prisoner, or peddler, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 1.5 || length > 8.0)) {
			return clikit.Usagef("-length must be 0 or finite in [1.5, 8.0], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 0.8 || width > 3.5)) {
			return clikit.Usagef("-width must be 0 or finite in [0.8, 3.5], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 1.0 || height > 4.5)) {
			return clikit.Usagef("-height must be 0 or finite in [1.0, 4.5], got %v", height)
		}
		if math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || (wheelRadius != 0 && (wheelRadius < 0.25 || wheelRadius > 1.2)) {
			return clikit.Usagef("-wheel-radius must be 0 or finite in [0.25, 1.2], got %v", wheelRadius)
		}
		if hoops != 0 && (hoops < 3 || hoops > 12) {
			return clikit.Usagef("-hoops must be 0 or in [3, 12], got %d", hoops)
		}
		if spokes != 0 && (spokes < 6 || spokes > 20) {
			return clikit.Usagef("-spokes must be 0 or in [6, 20], got %d", spokes)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshbook.MeshWagonOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			WheelRadius: wheelRadius,
			Hoops:       hoops,
			Spokes:      spokes,
			Cargo:       cargo,
			Segments:    segments,
			Seed:        seed,
			WoodColor:   woodColor,
			CanvasColor: canvasColor,
			IronColor:   ironColor,
			AccentColor: accentColor,
			LightColor:  lightColor,
		}

		rep, err := authormeshbook.WriteMeshWagonGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwgnResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshwagon"},
			MeshWagonReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, wheel=%.2f, hoops=%d, spokes=%d, cargo=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.WheelRadius,
				rep.Hoops, rep.Spokes, rep.Cargo, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
