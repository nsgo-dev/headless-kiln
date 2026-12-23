package meshdu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshdungeonCommand = &clikit.Command{
	Name:    "meshdungeon",
	Summary: "Generate procedural modular RPG dungeon room and corridor GLBs (corridor, hall, prison, flooded, obsidian)",
	Define:  mdngDefine,
}

type mdngResult struct {
	clikit.Result
	authormeshfiretruck.MeshDungeonReport
}

func mdngDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshDungeonOptions()
	var (
		outPath    string
		preset     string
		length     float64
		width      float64
		height     float64
		bays       int
		torches    bool
		pillars    bool
		segments   int
		seed       int64
		stoneColor string
		floorColor string
		ironColor  string
		glowColor  string
		waterColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "dungeon `preset`: corridor, hall, prison, flooded, or obsidian")
	fs.Float64Var(&length, "length", defaults.Length, "room or corridor `length` along Z in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "room or corridor `width` along X in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "vaulted ceiling apex `height` in meters (> 0)")
	fs.IntVar(&bays, "bays", defaults.Bays, "architectural structural `bays` along length (1..12)")
	fs.BoolVar(&torches, "torches", defaults.Torches, "add wall-mounted iron torch sconces or hanging braziers")
	fs.BoolVar(&pillars, "pillars", defaults.Pillars, "add structural pilasters, stone pillars, or basalt columns")
	fs.IntVar(&segments, "segments", defaults.Segments, "arch and radial curve `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for stone and prop variation")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "dungeon stone block and arch `color` in #RRGGBB hex")
	fs.StringVar(&floorColor, "floor-color", defaults.FloorColor, "flagstone or basalt floor `color` in #RRGGBB hex")
	fs.StringVar(&ironColor, "iron-color", defaults.IronColor, "forged iron bars, sconces, and hardware `color` in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive torch flame and lava channel `color` in #RRGGBB hex")
	fs.StringVar(&waterColor, "water-color", defaults.WaterColor, "glossy murky water basin `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dungeon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dungeon needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "corridor", "hall", "prison", "flooded", "obsidian":
		default:
			return clikit.Usagef("-preset must be corridor, hall, prison, flooded, or obsidian, got %q", preset)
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
		if bays < 1 || bays > 12 {
			return clikit.Usagef("-bays must be in [1, 12], got %d", bays)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshfiretruck.MeshDungeonOptions{
			Preset:     preset,
			Length:     length,
			Width:      width,
			Height:     height,
			Bays:       bays,
			Torches:    torches,
			Pillars:    pillars,
			Segments:   segments,
			Seed:       seed,
			StoneColor: stoneColor,
			FloorColor: floorColor,
			IronColor:  ironColor,
			GlowColor:  glowColor,
			WaterColor: waterColor,
		}

		rep, err := authormeshfiretruck.WriteMeshDungeonGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdngResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshdungeon"},
			MeshDungeonReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, bays=%d, torches=%t, pillars=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Height, rep.Length, rep.Bays, rep.Torches, rep.Pillars, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
