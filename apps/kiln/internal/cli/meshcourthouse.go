package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshcourthouseCommand = &command{
	name:    "meshcourthouse",
	summary: "Generate procedural civic courthouse and courtroom diorama GLBs (classical, colonial, artdeco, victorian, courtroom)",
	define:  mchseDefine,
}

type mchseResult struct {
	result
	author.MeshCourthouseReport
}

func mchseDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshCourthouseOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		towerHeight float64
		columns     int
		steps       int
		segments    int
		seed        int64
		stoneColor  string
		roofColor   string
		trimColor   string
		clockColor  string
		glassColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "courthouse `preset`: classical, colonial, artdeco, victorian, or courtroom")
	fs.Float64Var(&length, "length", defaults.Length, "footprint `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "footprint `width` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "main building wall `height` in meters (> 0)")
	fs.Float64Var(&towerHeight, "tower-height", defaults.TowerHeight, "clock tower or belfry `height` above roof in meters (>= 0)")
	fs.IntVar(&columns, "columns", defaults.Columns, "portico `columns` or facade bays count (2..12)")
	fs.IntVar(&steps, "steps", defaults.Steps, "grand entrance staircase `steps` (1..16)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for columns, domes, arches, and turrets (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for clock hands and detail variation")
	fs.StringVar(&stoneColor, "stone-color", "", "primary stone, brick, or mahogany `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&roofColor, "roof-color", "", "copper dome, slate roof, or floor/ceiling `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", "", "quoins, columns, cornice, or wood trim `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&clockColor, "clock-color", "", "gilded clock face, bronze door, or brass railing `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", "", "tinted arched window or interior lamp `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshcourthouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshcourthouse needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "classical", "colonial", "artdeco", "victorian", "courtroom":
		default:
			return usagef("-preset must be classical, colonial, artdeco, victorian, or courtroom, got %q", preset)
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
		if math.IsNaN(towerHeight) || math.IsInf(towerHeight, 0) || towerHeight < 0 {
			return usagef("-tower-height must be finite and >= 0, got %v", towerHeight)
		}
		if columns < 2 || columns > 12 {
			return usagef("-columns must be in [2, 12], got %d", columns)
		}
		if steps < 1 || steps > 16 {
			return usagef("-steps must be in [1, 16], got %d", steps)
		}
		if segments < 8 || segments > 48 {
			return usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := author.MeshCourthouseOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			TowerHeight: towerHeight,
			Columns:     columns,
			Steps:       steps,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			RoofColor:   roofColor,
			TrimColor:   trimColor,
			ClockColor:  clockColor,
			GlassColor:  glassColor,
		}

		rep, err := author.WriteCourthouseGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchseResult{
			result:               result{Version: jsonVersion, Command: "meshcourthouse"},
			MeshCourthouseReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, size=%.1fx%.1fx%.1fm, tower=%.1fm, cols=%d, steps=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.TowerHeight, rep.Columns, rep.Steps,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
