package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshwatertowerCommand = &command{
	name:    "meshwatertower",
	summary: "Generate procedural rooftop, municipal, brick, railway, and spheroid water tower GLBs",
	define:  mwtrDefine,
}

type mwtrResult struct {
	result
	author.MeshWatertowerReport
}

func mwtrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshWatertowerOptions()
	var (
		outPath     string
		preset      string
		tankRadius  float64
		tankHeight  float64
		towerHeight float64
		legs        int
		bands       int
		ladder      bool
		segments    int
		seed        int64
		tankColor   string
		steelColor  string
		roofColor   string
		pipeColor   string
		beaconColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset,
		fmt.Sprintf("water tower `preset`: %s", strings.Join(author.MeshWatertowerPresets(), ", ")))
	fs.Float64Var(&tankRadius, "tank-radius", 0, "tank `radius` in meters (0 uses preset default)")
	fs.Float64Var(&tankHeight, "tank-height", 0, "tank body `height` in meters (0 uses preset default)")
	fs.Float64Var(&towerHeight, "tower-height", 0, "support structure `height` under the tank in meters (0 uses preset default)")
	fs.IntVar(&legs, "legs", 0, "support `legs`, buttresses, or pedestal flutes (0 uses preset default, 3..16)")
	fs.IntVar(&bands, "bands", 0, "tension hoop, seam ring, or stringcourse `bands` (0 uses preset default, 0..24)")
	fs.BoolVar(&ladder, "ladder", defaults.Ladder, "include access ladder and safety cage/brackets")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle structural variation")
	fs.StringVar(&tankColor, "tank-color", "", "tank stave/steel/brick `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&steelColor, "steel-color", "", "support structure, trestle, shaft, or pedestal `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&roofColor, "roof-color", "", "conical roof, copper spire, or accent `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&pipeColor, "pipe-color", "", "riser pipe, hoops, catwalk, ladder, and spout `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&beaconColor, "beacon-color", "", "emissive aviation warning beacon or lantern `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshwatertower takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshwatertower needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "rooftop", "municipal", "brick", "railway", "spheroid":
		default:
			return usagef("-preset must be rooftop, municipal, brick, railway, or spheroid, got %q", preset)
		}

		if math.IsNaN(tankRadius) || math.IsInf(tankRadius, 0) || tankRadius < 0 {
			return usagef("-tank-radius must be finite and >= 0, got %v", tankRadius)
		}
		if math.IsNaN(tankHeight) || math.IsInf(tankHeight, 0) || tankHeight < 0 {
			return usagef("-tank-height must be finite and >= 0, got %v", tankHeight)
		}
		if math.IsNaN(towerHeight) || math.IsInf(towerHeight, 0) || towerHeight < 0 {
			return usagef("-tower-height must be finite and >= 0, got %v", towerHeight)
		}
		if legs != 0 && (legs < 3 || legs > 16) {
			return usagef("-legs must be 0 or in [3, 16], got %d", legs)
		}
		if bands < 0 || bands > 24 {
			return usagef("-bands must be in [0, 24], got %d", bands)
		}
		if segments < 8 || segments > 64 {
			return usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := author.MeshWatertowerOptions{
			Preset:      preset,
			TankRadius:  tankRadius,
			TankHeight:  tankHeight,
			TowerHeight: towerHeight,
			Legs:        legs,
			Bands:       bands,
			Ladder:      ladder,
			Segments:    segments,
			Seed:        seed,
			TankColor:   tankColor,
			SteelColor:  steelColor,
			RoofColor:   roofColor,
			PipeColor:   pipeColor,
			BeaconColor: beaconColor,
		}

		rep, err := author.WriteMeshWatertowerGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwtrResult{
			result:               result{Version: jsonVersion, Command: "meshwatertower"},
			MeshWatertowerReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, tank=%.2fx%.2fm, tower=%.2fm, legs=%d, bands=%d, ladder=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.TankRadius*2, rep.TankHeight, rep.TowerHeight, rep.Legs, rep.Bands, rep.Ladder, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
