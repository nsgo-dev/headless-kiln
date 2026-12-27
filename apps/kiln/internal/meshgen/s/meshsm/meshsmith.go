package meshsm

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsmithCommand = &clikit.Command{
	Name:    "meshsmith",
	Summary: "Generate procedural blacksmith smithy workshop GLBs (medieval, dwarven, japanese, frontier, arcane)",
	Define:  msmtDefine,
}

type msmtResult struct {
	clikit.Result
	authormeshsplit.MeshSmithReport
}

func msmtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSmithOptions()
	var (
		outPath       string
		preset        string
		length        float64
		width         float64
		height        float64
		roofPitch     float64
		chimneyHeight float64
		porch         bool
		segments      int
		seed          int64
		stoneColor    string
		woodColor     string
		roofColor     string
		ironColor     string
		glowColor     string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "smithy `style`: medieval, dwarven, japanese, frontier, or arcane; it makes the whole workshop building, and kiln gen mesh blacksmithforge makes the forge alone")
	fs.Float64Var(&length, "length", defaults.Length, "workshop `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "workshop `width` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "wall eave `height` in meters (> 0)")
	fs.Float64Var(&roofPitch, "roof-pitch", defaults.RoofPitch, "roof slope `angle` in degrees (5..65)")
	fs.Float64Var(&chimneyHeight, "chimney-height", defaults.ChimneyHeight, "forge chimney `height` in meters (> 0)")
	fs.BoolVar(&porch, "porch", defaults.Porch, "include front forging porch, veranda, or hitching yard")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for barrels, wheels, stumps, and rings (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for coals, crystals, and prop placement")
	fs.StringVar(&stoneColor, "stone-color", "", "stone, basalt, brick, or clay hearth `color` in #RRGGBB hex (style default if empty)")
	fs.StringVar(&woodColor, "wood-color", "", "timber framing, planks, and stump `color` in #RRGGBB hex (style default if empty)")
	fs.StringVar(&roofColor, "roof-color", "", "slate, shingle, or tile roof `color` in #RRGGBB hex (style default if empty)")
	fs.StringVar(&ironColor, "iron-color", "", "forged iron or bronze hardware `color` in #RRGGBB hex (style default if empty)")
	fs.StringVar(&glowColor, "glow-color", "", "emissive coals, magma, or arcane rune `color` in #RRGGBB hex (style default if empty)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh smith takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh smith needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "medieval", "dwarven", "japanese", "frontier", "arcane":
		default:
			return clikit.Usagef("-style must be medieval, dwarven, japanese, frontier, or arcane, got %q", preset)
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
		if math.IsNaN(roofPitch) || math.IsInf(roofPitch, 0) || roofPitch < 5 || roofPitch > 65 {
			return clikit.Usagef("-roof-pitch must be in [5, 65], got %v", roofPitch)
		}
		if math.IsNaN(chimneyHeight) || math.IsInf(chimneyHeight, 0) || chimneyHeight <= 0 {
			return clikit.Usagef("-chimney-height must be finite and > 0, got %v", chimneyHeight)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshsplit.MeshSmithOptions{
			Preset:        preset,
			Length:        length,
			Width:         width,
			Height:        height,
			RoofPitch:     roofPitch,
			ChimneyHeight: chimneyHeight,
			Porch:         porch,
			Segments:      segments,
			Seed:          seed,
			StoneColor:    stoneColor,
			WoodColor:     woodColor,
			RoofColor:     roofColor,
			IronColor:     ironColor,
			GlowColor:     glowColor,
		}

		rep, err := authormeshsplit.WriteMeshSmithGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msmtResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshsmith"},
			MeshSmithReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, porch=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Porch, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
