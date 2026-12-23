package meshsp

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshspaceportCommand = &clikit.Command{
	Name:    "meshspaceport",
	Summary: "Generate procedural sci-fi spaceport landmark GLBs (terminal, frontier, military, orbital, lunar)",
	Define:  msptDefine,
}

type msptResult struct {
	clikit.Result
	authormeshsplit.MeshSpaceportReport
}

func msptDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSpaceportOptions()
	var (
		outPath       string
		preset        string
		radius        float64
		padHeight     float64
		towerHeight   float64
		blastShields  bool
		beacons       bool
		segments      int
		seed          int64
		concreteColor string
		hullColor     string
		trimColor     string
		glowColor     string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "spaceport `preset`: terminal, frontier, military, orbital, or lunar")
	fs.Float64Var(&radius, "radius", defaults.Radius, "landing pad or docking bay `radius` in meters (> 0)")
	fs.Float64Var(&padHeight, "pad-height", defaults.PadHeight, "landing pad elevation `height` in meters (> 0)")
	fs.Float64Var(&towerHeight, "tower-height", defaults.TowerHeight, "control spire, gantry, or comms tower `height` in meters (> 0)")
	fs.BoolVar(&blastShields, "blast-shields", defaults.BlastShields, "include blast deflectors, pit baffles, trenches, bumper shields, or regolith berms")
	fs.BoolVar(&beacons, "beacons", defaults.Beacons, "include emissive approach chevrons, floodlights, holo guide rings, and warning beacons")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for cylindrical and dome geometry (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for prop and hardware variation")
	fs.StringVar(&concreteColor, "concrete-color", defaults.ConcreteColor, "landing pad concrete/regolith `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "terminal/hull plating `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "blast deflector and steel truss `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive beacon and approach light `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh spaceport takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh spaceport needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "terminal", "frontier", "military", "orbital", "lunar":
		default:
			return clikit.Usagef("-preset must be terminal, frontier, military, orbital, or lunar, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(padHeight) || math.IsInf(padHeight, 0) || padHeight <= 0 {
			return clikit.Usagef("-pad-height must be finite and > 0, got %v", padHeight)
		}
		if math.IsNaN(towerHeight) || math.IsInf(towerHeight, 0) || towerHeight <= 0 {
			return clikit.Usagef("-tower-height must be finite and > 0, got %v", towerHeight)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshsplit.MeshSpaceportOptions{
			Preset:        preset,
			Radius:        radius,
			PadHeight:     padHeight,
			TowerHeight:   towerHeight,
			BlastShields:  blastShields,
			Beacons:       beacons,
			Segments:      segments,
			Seed:          seed,
			ConcreteColor: concreteColor,
			HullColor:     hullColor,
			TrimColor:     trimColor,
			GlowColor:     glowColor,
		}

		rep, err := authormeshsplit.WriteMeshSpaceportGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msptResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshspaceport"},
			MeshSpaceportReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, padHeight=%.2f, towerHeight=%.2f, blastShields=%t, beacons=%t, segments=%d, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.PadHeight, rep.TowerHeight, rep.BlastShields, rep.Beacons, rep.Segments, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
