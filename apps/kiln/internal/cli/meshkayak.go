package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshkayakCommand = &command{
	name:    "meshkayak",
	summary: "Generate procedural kayak and double-bladed paddle GLBs (touring, whitewater, tandem, inuit, fishing)",
	define:  mkykDefine,
}

type mkykResult struct {
	result
	author.MeshKayakReport
}

func mkykDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshKayakOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		depth       float64
		rocker      float64
		cockpits    int
		paddle      bool
		segments    int
		seed        int64
		hullColor   string
		deckColor   string
		trimColor   string
		seatColor   string
		paddleColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "kayak `preset`: touring, whitewater, tandem, inuit, or fishing")
	fs.Float64Var(&length, "length", defaults.Length, "overall hull `length` in meters in [1.5, 8.0] (0 uses preset default)")
	fs.Float64Var(&width, "width", defaults.Width, "hull beam `width` in meters in [0.40, 1.50] (0 uses preset default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "hull `depth` in meters in [0.18, 0.70] (0 uses preset default)")
	fs.Float64Var(&rocker, "rocker", defaults.Rocker, "bow and stern `rocker` upturn factor in [0.0, 0.50] (< 0 uses preset default)")
	fs.IntVar(&cockpits, "cockpits", defaults.Cockpits, "number of `cockpits` in [1, 2] (0 uses preset default)")
	fs.BoolVar(&paddle, "paddle", defaults.Paddle, "include resting double-bladed paddle on deck")
	fs.IntVar(&segments, "segments", defaults.Segments, "hull cross-section `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle rigging and paddle variation")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "lower hull `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&deckColor, "deck-color", defaults.DeckColor, "upper deck `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "coaming, hatches, rigging, and hardware `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&seatColor, "seat-color", defaults.SeatColor, "seat pan and backrest `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&paddleColor, "paddle-color", defaults.PaddleColor, "double-bladed paddle `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshkayak takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshkayak needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "touring", "whitewater", "tandem", "inuit", "fishing":
		default:
			return usagef("-preset must be touring, whitewater, tandem, inuit, or fishing, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 1.5 || length > 8.0)) {
			return usagef("-length must be 0 or in [1.5, 8.0], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 0.40 || width > 1.50)) {
			return usagef("-width must be 0 or in [0.40, 1.50], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < 0.18 || depth > 0.70)) {
			return usagef("-depth must be 0 or in [0.18, 0.70], got %v", depth)
		}
		if math.IsNaN(rocker) || math.IsInf(rocker, 0) || rocker > 0.50 {
			return usagef("-rocker must be < 0 (preset default) or in [0.0, 0.50], got %v", rocker)
		}
		if cockpits < 0 || cockpits > 2 {
			return usagef("-cockpits must be 0 (preset default), 1, or 2, got %d", cockpits)
		}
		if segments < 8 || segments > 64 {
			return usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := author.MeshKayakOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Depth:       depth,
			Rocker:      rocker,
			Cockpits:    cockpits,
			Paddle:      paddle,
			Segments:    segments,
			Seed:        seed,
			HullColor:   hullColor,
			DeckColor:   deckColor,
			TrimColor:   trimColor,
			SeatColor:   seatColor,
			PaddleColor: paddleColor,
		}

		rep, err := author.WriteMeshKayakGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mkykResult{
			result:          result{Version: jsonVersion, Command: "meshkayak"},
			MeshKayakReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, length=%.2f, width=%.2f, depth=%.2f, rocker=%.2f, cockpits=%d, paddle=%t, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Depth, rep.Rocker, rep.Cockpits, rep.Paddle, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
