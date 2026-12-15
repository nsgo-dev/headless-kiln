package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshpierCommand = &command{
	name:    "meshpier",
	summary: "Generate procedural waterfront pier, boardwalk, wharf, boathouse dock, and stone breakwater GLBs (fishing, boardwalk, wharf, boathouse, stone)",
	define:  mpirDefine,
}

type mpirResult struct {
	result
	author.MeshPierReport
}

func mpirDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshPierOptions()
	var (
		outPath      string
		preset       string
		length       float64
		width        float64
		deckHeight   float64
		pilingDepth  float64
		bays         int
		lanternCount int
		segments     int
		seed         int64
		woodColor    string
		pilingColor  string
		metalColor   string
		ropeColor    string
		lightColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "pier `preset`: fishing, boardwalk, wharf, boathouse, or stone")
	fs.Float64Var(&length, "length", defaults.Length, "overall pier `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "pier deck `width` in meters (> 0)")
	fs.Float64Var(&deckHeight, "deck-height", defaults.DeckHeight, "deck surface `height` above waterline Y=0 in meters (> 0)")
	fs.Float64Var(&pilingDepth, "piling-depth", defaults.PilingDepth, "piling or foundation `depth` below waterline Y=0 in meters (>= 0)")
	fs.IntVar(&bays, "bays", defaults.Bays, "number of structural piling/support `bays` (2..24)")
	fs.IntVar(&lanternCount, "lantern-count", defaults.LanternCount, "number of lanterns, streetlamps, or marker lamps (0..16)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for pilings, bollards, lamps, and beacons (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for plank, piling, and masonry variation")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "primary deck, timber, concrete, or stone `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&pilingColor, "piling-color", defaults.PilingColor, "wet lower pilings, braces, or base foundation `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "iron bollards, cleats, railings, and steel hardware `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&ropeColor, "rope-color", defaults.RopeColor, "mooring rope, trim, hazard striping, or roof accent `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive lantern, globe, or beacon `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshpier takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshpier needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "fishing", "boardwalk", "wharf", "boathouse", "stone":
		default:
			return usagef("-preset must be fishing, boardwalk, wharf, boathouse, or stone, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(deckHeight) || math.IsInf(deckHeight, 0) || deckHeight <= 0 {
			return usagef("-deck-height must be finite and > 0, got %v", deckHeight)
		}
		if math.IsNaN(pilingDepth) || math.IsInf(pilingDepth, 0) || pilingDepth < 0 {
			return usagef("-piling-depth must be finite and >= 0, got %v", pilingDepth)
		}
		if bays < 2 || bays > 24 {
			return usagef("-bays must be in [2, 24], got %d", bays)
		}
		if lanternCount < 0 || lanternCount > 16 {
			return usagef("-lantern-count must be in [0, 16], got %d", lanternCount)
		}
		if segments < 6 || segments > 48 {
			return usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := author.MeshPierOptions{
			Preset:       preset,
			Length:       length,
			Width:        width,
			DeckHeight:   deckHeight,
			PilingDepth:  pilingDepth,
			Bays:         bays,
			LanternCount: lanternCount,
			Segments:     segments,
			Seed:         seed,
			WoodColor:    woodColor,
			PilingColor:  pilingColor,
			MetalColor:   metalColor,
			RopeColor:    ropeColor,
			LightColor:   lightColor,
		}

		rep, err := author.WriteMeshPierGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpirResult{
			result:         result{Version: jsonVersion, Command: "meshpier"},
			MeshPierReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, length=%.2f, width=%.2f, bays=%d, lanterns=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Bays, rep.LanternCount, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
