package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshbazaarCommand = &command{
	name:    "meshbazaar",
	summary: "Generate procedural bazaar and market-street GLB environment kits (souk, medieval, nightmarket, moroccan, cyberpunk)",
	define:  mbzrDefine,
}

type mbzrResult struct {
	result
	author.MeshBazaarReport
}

func mbzrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshBazaarOptions()
	var (
		outPath      string
		preset       string
		length       float64
		width        float64
		height       float64
		stalls       int
		lanterns     bool
		awnings      bool
		segments     int
		seed         int64
		wallColor    string
		awningAColor string
		awningBColor string
		woodColor    string
		lightColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "bazaar `preset`: souk, medieval, nightmarket, moroccan, or cyberpunk")
	fs.Float64Var(&length, "length", defaults.Length, "bazaar street `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall bazaar `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall arcade/canopy `height` in meters (> 0)")
	fs.IntVar(&stalls, "stalls", defaults.Stalls, "number of merchant stall `bays` per side (1..12)")
	fs.BoolVar(&lanterns, "lanterns", defaults.Lanterns, "include emissive hanging lanterns or neon signboards")
	fs.BoolVar(&awnings, "awnings", defaults.Awnings, "include overhead draped canopies, pitched awnings, or rain canopies")
	fs.IntVar(&segments, "segments", defaults.Segments, "arch, curve, and cylindrical `segments` (6..32)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for stall prop and canopy variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "wall/paving base `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&awningAColor, "awning-a-color", defaults.AwningAColor, "primary awning/canopy `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&awningBColor, "awning-b-color", defaults.AwningBColor, "secondary awning/accent `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "timber/crate base `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive lantern/neon glow `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshbazaar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshbazaar needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "souk", "medieval", "nightmarket", "moroccan", "cyberpunk":
		default:
			return usagef("-preset must be souk, medieval, nightmarket, moroccan, or cyberpunk, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if stalls < 1 || stalls > 12 {
			return usagef("-stalls must be in [1, 12], got %d", stalls)
		}
		if segments < 6 || segments > 32 {
			return usagef("-segments must be in [6, 32], got %d", segments)
		}

		opts := author.MeshBazaarOptions{
			Preset:       preset,
			Length:       length,
			Width:        width,
			Height:       height,
			Stalls:       stalls,
			Lanterns:     lanterns,
			Awnings:      awnings,
			Segments:     segments,
			Seed:         seed,
			WallColor:    wallColor,
			AwningAColor: awningAColor,
			AwningBColor: awningBColor,
			WoodColor:    woodColor,
			LightColor:   lightColor,
		}

		rep, err := author.WriteMeshBazaarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbzrResult{
			result:           result{Version: jsonVersion, Command: "meshbazaar"},
			MeshBazaarReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, stalls=%d, lanterns=%t, awnings=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Stalls, rep.Lanterns, rep.Awnings, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
