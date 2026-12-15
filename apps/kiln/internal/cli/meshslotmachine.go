package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshslotmachineCommand = &command{
	name:    "meshslotmachine",
	summary: "Generate procedural casino slot machine and pachinko arcade GLBs (vegas, modern, antique, pachinko, cyberpunk)",
	define:  msltDefine,
}

type msltResult struct {
	result
	author.MeshSlotmachineReport
}

func msltDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshSlotmachineOptions()
	var (
		outPath      string
		preset       string
		width        float64
		depth        float64
		height       float64
		reels        int
		leverAngle   float64
		stool        bool
		segments     int
		seed         int64
		cabinetColor string
		chromeColor  string
		reelColor    string
		neonAColor   string
		neonBColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "slot machine `preset`: vegas, modern, antique, pachinko, or cyberpunk")
	fs.Float64Var(&width, "width", defaults.Width, "cabinet `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "cabinet `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall `height` in meters (> 0)")
	fs.IntVar(&reels, "reels", defaults.Reels, "number of spinning symbol `reels` (1..5)")
	fs.Float64Var(&leverAngle, "lever-angle", defaults.LeverAngle, "side pull-lever or launch knob `angle` in degrees (-15..75)")
	fs.BoolVar(&stool, "stool", defaults.Stool, "include a padded swivel casino stool in front of the cabinet")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for curved parts (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for reel phase and detail variation")
	fs.StringVar(&cabinetColor, "cabinet-color", defaults.CabinetColor, "cabinet body `color` in #RRGGBB hex (default per preset)")
	fs.StringVar(&chromeColor, "chrome-color", defaults.ChromeColor, "chrome, brass, or metal trim `color` in #RRGGBB hex (default per preset)")
	fs.StringVar(&reelColor, "reel-color", defaults.ReelColor, "reel drum or playfield `color` in #RRGGBB hex (default per preset)")
	fs.StringVar(&neonAColor, "neon-a", defaults.NeonAColor, "primary emissive marquee/trim `color` in #RRGGBB hex (default per preset)")
	fs.StringVar(&neonBColor, "neon-b", defaults.NeonBColor, "secondary emissive button/accent `color` in #RRGGBB hex (default per preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshslotmachine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshslotmachine needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "vegas", "modern", "antique", "pachinko", "cyberpunk":
		default:
			return usagef("-preset must be vegas, modern, antique, pachinko, or cyberpunk, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if reels < 1 || reels > 5 {
			return usagef("-reels must be in [1, 5], got %d", reels)
		}
		if math.IsNaN(leverAngle) || math.IsInf(leverAngle, 0) || leverAngle < -15 || leverAngle > 75 {
			return usagef("-lever-angle must be in [-15, 75], got %v", leverAngle)
		}
		if segments < 8 || segments > 64 {
			return usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := author.MeshSlotmachineOptions{
			Preset:       preset,
			Width:        width,
			Depth:        depth,
			Height:       height,
			Reels:        reels,
			LeverAngle:   leverAngle,
			Stool:        stool,
			Segments:     segments,
			Seed:         seed,
			CabinetColor: cabinetColor,
			ChromeColor:  chromeColor,
			ReelColor:    reelColor,
			NeonAColor:   neonAColor,
			NeonBColor:   neonBColor,
		}

		rep, err := author.WriteMeshSlotmachineGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msltResult{
			result:                result{Version: jsonVersion, Command: "meshslotmachine"},
			MeshSlotmachineReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, reels=%d, stool=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Reels, rep.Stool, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
