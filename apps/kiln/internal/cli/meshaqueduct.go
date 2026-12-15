package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshaqueductCommand = &command{
	name:    "meshaqueduct",
	summary: "Generate procedural Roman stone, ruined, timber flume, industrial steel, and arcane mana aqueduct GLBs",
	define:  maqdDefine,
}

type maqdResult struct {
	result
	author.MeshAqueductReport
}

func maqdDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshAqueductOptions()
	var (
		outPath    string
		preset     string
		bays       int
		tiers      int
		baySpan    float64
		height     float64
		width      float64
		waterLevel float64
		damage     float64
		segments   int
		seed       int64
		stoneColor string
		trimColor  string
		waterColor string
		mossColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "aqueduct `preset`: roman, ruined, flume, industrial, or arcane")
	fs.IntVar(&bays, "bays", defaults.Bays, "number of arch or trestle `bays` (1..16)")
	fs.IntVar(&tiers, "tiers", defaults.Tiers, "number of arcade or bracing `tiers` (1..3)")
	fs.Float64Var(&baySpan, "bay-span", defaults.BaySpan, "center-to-center bay `span` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall aqueduct `height` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "aqueduct deck `width` in meters (> 0)")
	fs.Float64Var(&waterLevel, "water-level", defaults.WaterLevel, "channel water or mana fill `fraction` (0..1; 0 for dry)")
	fs.Float64Var(&damage, "damage", defaults.Damage, "weathering and collapse `intensity` (0..1)")
	fs.IntVar(&segments, "segments", defaults.Segments, "arch and pipe curve `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for rubble, moss, and wave variation")
	fs.StringVar(&stoneColor, "stone-color", "", "main masonry, timber, or steel `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&trimColor, "trim-color", "", "voussoir, cornice, catwalk, or bronze trim `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&waterColor, "water-color", "", "flowing water or mana stream `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&mossColor, "moss-color", "", "moss, rubble, concrete, or crystal accent `color` in #RRGGBB hex (defaults to preset palette)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshaqueduct takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshaqueduct needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "roman", "ruined", "flume", "industrial", "arcane":
		default:
			return usagef("-preset must be roman, ruined, flume, industrial, or arcane, got %q", preset)
		}

		if bays < 1 || bays > 16 {
			return usagef("-bays must be in [1, 16], got %d", bays)
		}
		if tiers < 1 || tiers > 3 {
			return usagef("-tiers must be in [1, 3], got %d", tiers)
		}
		if math.IsNaN(baySpan) || math.IsInf(baySpan, 0) || baySpan <= 0 {
			return usagef("-bay-span must be finite and > 0, got %v", baySpan)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(waterLevel) || math.IsInf(waterLevel, 0) || waterLevel < 0 || waterLevel > 1 {
			return usagef("-water-level must be in [0, 1], got %v", waterLevel)
		}
		if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < 0 || damage > 1 {
			return usagef("-damage must be in [0, 1], got %v", damage)
		}
		if segments < 6 || segments > 48 {
			return usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := author.MeshAqueductOptions{
			Preset:     preset,
			Bays:       bays,
			Tiers:      tiers,
			BaySpan:    baySpan,
			Height:     height,
			Width:      width,
			WaterLevel: waterLevel,
			Damage:     damage,
			Segments:   segments,
			Seed:       seed,
			StoneColor: stoneColor,
			TrimColor:  trimColor,
			WaterColor: waterColor,
			MossColor:  mossColor,
		}

		rep, err := author.WriteMeshAqueductGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := maqdResult{
			result:             result{Version: jsonVersion, Command: "meshaqueduct"},
			MeshAqueductReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, bays=%d, tiers=%d, height=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Bays, rep.Tiers, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
