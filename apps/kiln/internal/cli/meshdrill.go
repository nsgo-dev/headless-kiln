package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshdrillCommand = &command{
	name:    "meshdrill",
	summary: "Generate procedural tunnel-boring machine, mole drill tank, pillar drill press, handheld power drill, and steampunk boring auger GLBs (tbm, mole, press, handheld, steampunk)",
	define:  mdrlDefine,
}

type mdrlResult struct {
	result
	author.MeshDrillReport
}

func mdrlDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshDrillOptions()
	var (
		outPath     string
		preset      string
		radius      float64
		length      float64
		height      float64
		flutes      int
		bitTwist    float64
		segments    int
		seed        int64
		paintColor  string
		steelColor  string
		brassColor  string
		rubberColor string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "drill `preset`: tbm, mole, press, handheld, or steampunk")
	fs.Float64Var(&radius, "radius", defaults.Radius, "base `radius` in meters (0 selects preset default)")
	fs.Float64Var(&length, "length", defaults.Length, "overall `length` in meters (0 selects preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall `height` in meters (0 selects preset default)")
	fs.IntVar(&flutes, "flutes", defaults.Flutes, "helical flute or cutter spoke `count` (2..12)")
	fs.Float64Var(&bitTwist, "bit-twist", defaults.BitTwist, "helical twist `turns` along the drill bit or auger (0.5..8.0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial mesh `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for hardware orientation variation")
	fs.StringVar(&paintColor, "paint-color", defaults.PaintColor, "painted body/housing `color` in #RRGGBB hex (empty selects preset default)")
	fs.StringVar(&steelColor, "steel-color", defaults.SteelColor, "hardened-steel drill bit and cutter `color` in #RRGGBB hex")
	fs.StringVar(&brassColor, "brass-color", defaults.BrassColor, "brass/copper fittings and gauge `color` in #RRGGBB hex")
	fs.StringVar(&rubberColor, "rubber-color", defaults.RubberColor, "matte rubber grip and track `color` in #RRGGBB hex")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive work light or furnace `color` in #RRGGBB hex (empty selects preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshdrill takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshdrill needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "tbm", "mole", "press", "handheld", "steampunk":
		default:
			return usagef("-preset must be tbm, mole, press, handheld, or steampunk, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return usagef("-radius must be finite and >= 0, got %v", radius)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return usagef("-height must be finite and >= 0, got %v", height)
		}
		if flutes < 2 || flutes > 12 {
			return usagef("-flutes must be in [2, 12], got %d", flutes)
		}
		if math.IsNaN(bitTwist) || math.IsInf(bitTwist, 0) || bitTwist < 0.5 || bitTwist > 8.0 {
			return usagef("-bit-twist must be in [0.5, 8.0], got %v", bitTwist)
		}
		if segments < 8 || segments > 64 {
			return usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := author.MeshDrillOptions{
			Preset:      preset,
			Radius:      radius,
			Length:      length,
			Height:      height,
			Flutes:      flutes,
			BitTwist:    bitTwist,
			Segments:    segments,
			Seed:        seed,
			PaintColor:  paintColor,
			SteelColor:  steelColor,
			BrassColor:  brassColor,
			RubberColor: rubberColor,
			LightColor:  lightColor,
		}

		rep, err := author.WriteMeshDrillGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdrlResult{
			result:          result{Version: jsonVersion, Command: "meshdrill"},
			MeshDrillReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, radius=%.3f, length=%.3f, height=%.3f, flutes=%d, twist=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.Length, rep.Height, rep.Flutes, rep.BitTwist, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
