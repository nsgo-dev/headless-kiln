package meshu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshufoCommand = &clikit.Command{
	Name:    "meshufo",
	Summary: "Generate procedural flying saucer, alien scout craft, tripod walker, abduction disk, and mothership GLBs (saucer, scout, abductor, tripod, mothership)",
	Define:  mufoDefine,
}

type mufoResult struct {
	clikit.Result
	authormeshuvcopy.MeshUFOReport
}

func mufoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshUFOOptions()
	var (
		outPath     string
		preset      string
		radius      float64
		height      float64
		domeRadius  float64
		lightsCount int
		beamHeight  float64
		legCount    int
		segments    int
		seed        int64
		hullColor   string
		domeColor   string
		glowColor   string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "UFO `preset`: saucer, scout, abductor, tripod, or mothership")
	fs.Float64Var(&radius, "radius", defaults.Radius, "outer hull `radius` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall craft body `height` in meters (> 0)")
	fs.Float64Var(&domeRadius, "dome-radius", defaults.DomeRadius, "upper cupola dome `radius` in meters (> 0)")
	fs.IntVar(&lightsCount, "lights-count", defaults.LightsCount, "number of rim viewport `lights` (0..64)")
	fs.Float64Var(&beamHeight, "beam-height", defaults.BeamHeight, "abduction tractor-beam cone `height` in meters (>= 0)")
	fs.IntVar(&legCount, "leg-count", defaults.LegCount, "number of landing pods, tripod legs, or hangar bays `count` (2..8)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle structural variation")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "brushed metallic alien alloy hull `color` in #RRGGBB hex")
	fs.StringVar(&domeColor, "dome-color", defaults.DomeColor, "glossy tinted cupola dome `color` in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive rim lights, visor, tractor beam, and reactor `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "dark mechanical trim, vents, and strut `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ufo takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ufo needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "saucer", "scout", "abductor", "tripod", "mothership":
		default:
			return clikit.Usagef("-preset must be saucer, scout, abductor, tripod, or mothership, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(domeRadius) || math.IsInf(domeRadius, 0) || domeRadius <= 0 {
			return clikit.Usagef("-dome-radius must be finite and > 0, got %v", domeRadius)
		}
		if lightsCount < 0 || lightsCount > 64 {
			return clikit.Usagef("-lights-count must be in [0, 64], got %d", lightsCount)
		}
		if math.IsNaN(beamHeight) || math.IsInf(beamHeight, 0) || beamHeight < 0 {
			return clikit.Usagef("-beam-height must be finite and >= 0, got %v", beamHeight)
		}
		if legCount < 2 || legCount > 8 {
			return clikit.Usagef("-leg-count must be in [2, 8], got %d", legCount)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshuvcopy.MeshUFOOptions{
			Preset:      preset,
			Radius:      radius,
			Height:      height,
			DomeRadius:  domeRadius,
			LightsCount: lightsCount,
			BeamHeight:  beamHeight,
			LegCount:    legCount,
			Segments:    segments,
			Seed:        seed,
			HullColor:   hullColor,
			DomeColor:   domeColor,
			GlowColor:   glowColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshuvcopy.WriteMeshUFOGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mufoResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshufo"},
			MeshUFOReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, height=%.2f, lights=%d, legs=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.Height, rep.LightsCount, rep.LegCount, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
