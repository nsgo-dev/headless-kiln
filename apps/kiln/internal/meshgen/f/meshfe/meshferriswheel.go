package meshfe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshferriswheelCommand = &clikit.Command{
	Name:    "meshferriswheel",
	Summary: "Generate procedural carnival, observation, vintage Victorian, abandoned Pripyat, and cyberpunk neon Ferris wheel GLBs",
	Define:  mfrwDefine,
}

type mfrwResult struct {
	clikit.Result
	authormeshfiretruck.MeshFerrisWheelReport
}

func mfrwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshFerrisWheelOptions()
	var (
		outPath      string
		preset       string
		radius       float64
		hubHeight    float64
		gondolas     int
		wheelAngle   float64
		spokes       int
		segments     int
		seed         int64
		frameColor   string
		rimColor     string
		gondolaColor string
		lightColor   string
		deckColor    string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "Ferris wheel `preset`: carnival, observation, vintage, abandoned, or cyberpunk")
	fs.Float64Var(&radius, "radius", 0, "outer wheel `radius` in meters (0 uses preset default; otherwise 3.0..80.0)")
	fs.Float64Var(&hubHeight, "hub-height", 0, "wheel hub axle `height` above ground in meters (0 uses preset default; otherwise >= radius+1.5 and <= 100.0)")
	fs.IntVar(&gondolas, "gondolas", 0, "number of passenger `gondolas` or capsules (0 uses preset default; otherwise 4..48)")
	fs.Float64Var(&wheelAngle, "wheel-angle", 0, "initial wheel rotation `angle` in degrees (gondolas stay gravity-aligned)")
	fs.IntVar(&spokes, "spokes", 0, "number of radial `spokes` per wheel face (0 uses preset default; otherwise 4..48)")
	fs.IntVar(&segments, "segments", defaults.Segments, "tubular and curved radial `segments` (8..32)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for weathering and variation")
	fs.StringVar(&frameColor, "frame-color", "", "support A-frame or pylon `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&rimColor, "rim-color", "", "wheel rim and spoke `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&gondolaColor, "gondola-color", "", "primary gondola or capsule `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", "", "marquee bulb, starburst, or neon LED `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&deckColor, "deck-color", "", "boarding deck, stairs, and foundation `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ferriswheel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ferriswheel needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "carnival", "observation", "vintage", "abandoned", "cyberpunk":
		default:
			return clikit.Usagef("-preset must be carnival, observation, vintage, abandoned, or cyberpunk, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || (radius != 0 && (radius < 3.0 || radius > 80.0)) {
			return clikit.Usagef("-radius must be 0 or in [3.0, 80.0], got %v", radius)
		}
		if math.IsNaN(hubHeight) || math.IsInf(hubHeight, 0) || (hubHeight != 0 && (hubHeight < 4.5 || hubHeight > 100.0)) {
			return clikit.Usagef("-hub-height must be 0 or in [4.5, 100.0], got %v", hubHeight)
		}
		if gondolas != 0 && (gondolas < 4 || gondolas > 48) {
			return clikit.Usagef("-gondolas must be 0 or in [4, 48], got %d", gondolas)
		}
		if math.IsNaN(wheelAngle) || math.IsInf(wheelAngle, 0) {
			return clikit.Usagef("-wheel-angle must be finite, got %v", wheelAngle)
		}
		if spokes != 0 && (spokes < 4 || spokes > 48) {
			return clikit.Usagef("-spokes must be 0 or in [4, 48], got %d", spokes)
		}
		if segments < 8 || segments > 32 {
			return clikit.Usagef("-segments must be in [8, 32], got %d", segments)
		}

		opts := authormeshfiretruck.MeshFerrisWheelOptions{
			Preset:       preset,
			Radius:       radius,
			HubHeight:    hubHeight,
			Gondolas:     gondolas,
			WheelAngle:   wheelAngle,
			Spokes:       spokes,
			Segments:     segments,
			Seed:         seed,
			FrameColor:   frameColor,
			RimColor:     rimColor,
			GondolaColor: gondolaColor,
			LightColor:   lightColor,
			DeckColor:    deckColor,
		}

		rep, err := authormeshfiretruck.WriteMeshFerrisWheelGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrwResult{
			Result:                clikit.Result{Version: clikit.JSONVersion, Command: "meshferriswheel"},
			MeshFerrisWheelReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.1f, hubHeight=%.1f, gondolas=%d, spokes=%d, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.HubHeight, rep.Gondolas, rep.Spokes, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
