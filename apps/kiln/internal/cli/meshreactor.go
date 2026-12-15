package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshreactorCommand = &command{
	name:    "meshreactor",
	summary: "Generate procedural sci-fi and arcane reactor core GLBs (tokamak, warp, fission, arcane, compact)",
	define:  mrctDefine,
}

type mrctResult struct {
	result
	author.MeshReactorReport
}

func mrctDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshReactorOptions()
	var (
		outPath     string
		preset      string
		radius      float64
		height      float64
		coilCount   int
		pipeCount   int
		rings       int
		segments    int
		seed        int64
		metalColor  string
		coreColor   string
		trimColor   string
		hazardColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "reactor `preset`: tokamak, warp, fission, arcane, or compact")
	fs.Float64Var(&radius, "radius", defaults.Radius, "base horizontal `radius` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall reactor `height` in meters (> 0)")
	fs.IntVar(&coilCount, "coils", defaults.CoilCount, "radial magnet coils, rods, claws, or radiator fins `count` (4..32)")
	fs.IntVar(&pipeCount, "pipes", defaults.PipeCount, "coolant manifold pipes, conduits, or siphons `count` (2..16)")
	fs.IntVar(&rings, "rings", defaults.Rings, "containment, energy, gimbal, or fuel-cell `rings` (2..16)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe and torus `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for structural variation")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "armored chassis `color` in #RRGGBB hex")
	fs.StringVar(&coreColor, "core-color", defaults.CoreColor, "emissive plasma, warp, or crystal core `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "copper/brass coils and coolant pipes `color` in #RRGGBB hex")
	fs.StringVar(&hazardColor, "hazard-color", defaults.HazardColor, "hazard collar and accent trim `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshreactor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshreactor needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "tokamak", "warp", "fission", "arcane", "compact":
		default:
			return usagef("-preset must be tokamak, warp, fission, arcane, or compact, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if coilCount < 4 || coilCount > 32 {
			return usagef("-coils must be in [4, 32], got %d", coilCount)
		}
		if pipeCount < 2 || pipeCount > 16 {
			return usagef("-pipes must be in [2, 16], got %d", pipeCount)
		}
		if rings < 2 || rings > 16 {
			return usagef("-rings must be in [2, 16], got %d", rings)
		}
		if segments < 8 || segments > 64 {
			return usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := author.MeshReactorOptions{
			Preset:      preset,
			Radius:      radius,
			Height:      height,
			CoilCount:   coilCount,
			PipeCount:   pipeCount,
			Rings:       rings,
			Segments:    segments,
			Seed:        seed,
			MetalColor:  metalColor,
			CoreColor:   coreColor,
			TrimColor:   trimColor,
			HazardColor: hazardColor,
		}

		rep, err := author.WriteMeshReactorGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrctResult{
			result:            result{Version: jsonVersion, Command: "meshreactor"},
			MeshReactorReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, radius=%.2f, height=%.2f, coils=%d, pipes=%d, rings=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.Height, rep.CoilCount, rep.PipeCount, rep.Rings, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
