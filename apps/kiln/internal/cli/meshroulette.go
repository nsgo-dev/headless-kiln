package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshrouletteCommand = &command{
	name:    "meshroulette",
	summary: "Generate procedural casino roulette table and spinning wheel GLBs (casino, wheel, saloon, modern, scifi)",
	define:  mrltDefine,
}

type mrltResult struct {
	result
	author.MeshRouletteReport
}

func mrltDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshRouletteOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		wheelRadius float64
		pockets     int
		spinAngle   float64
		chips       int
		segments    int
		seed        int64
		woodColor   string
		feltColor   string
		brassColor  string
		redColor    string
		blackColor  string
		greenColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "roulette `preset`: casino, wheel, saloon, modern, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "overall table `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall table `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall table or wheel `height` in meters (> 0)")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "roulette wheel bowl outer `radius` in meters (> 0)")
	fs.IntVar(&pockets, "pockets", defaults.Pockets, "number of wheel `pockets` (12..48; 37 European, 38 American)")
	fs.Float64Var(&spinAngle, "spin-angle", defaults.SpinAngle, "wheel rotor spin `angle` in degrees")
	fs.IntVar(&chips, "chips", defaults.Chips, "number of casino chip `stacks` on the betting layout (0..48)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for chip stacks and ball placement")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "table wood, lacquer, or alloy `color` in #RRGGBB hex")
	fs.StringVar(&feltColor, "felt-color", defaults.FeltColor, "betting baize felt `color` in #RRGGBB hex")
	fs.StringVar(&brassColor, "brass-color", defaults.BrassColor, "turret, frets, and hardware `color` in #RRGGBB hex")
	fs.StringVar(&redColor, "red-color", defaults.RedColor, "red wheel pocket and chip `color` in #RRGGBB hex")
	fs.StringVar(&blackColor, "black-color", defaults.BlackColor, "black wheel pocket and bumper rail `color` in #RRGGBB hex")
	fs.StringVar(&greenColor, "green-color", defaults.GreenColor, "zero pocket and green chip `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshroulette takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshroulette needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "casino", "wheel", "saloon", "modern", "scifi":
		default:
			return usagef("-preset must be casino, wheel, saloon, modern, or scifi, got %q", preset)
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
		if math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || wheelRadius <= 0 {
			return usagef("-wheel-radius must be finite and > 0, got %v", wheelRadius)
		}
		if pockets < 12 || pockets > 48 {
			return usagef("-pockets must be in [12, 48], got %d", pockets)
		}
		if math.IsNaN(spinAngle) || math.IsInf(spinAngle, 0) {
			return usagef("-spin-angle must be finite, got %v", spinAngle)
		}
		if chips < 0 || chips > 48 {
			return usagef("-chips must be in [0, 48], got %d", chips)
		}
		if segments < 8 || segments > 64 {
			return usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := author.MeshRouletteOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			WheelRadius: wheelRadius,
			Pockets:     pockets,
			SpinAngle:   spinAngle,
			Chips:       chips,
			Segments:    segments,
			Seed:        seed,
			WoodColor:   woodColor,
			FeltColor:   feltColor,
			BrassColor:  brassColor,
			RedColor:    redColor,
			BlackColor:  blackColor,
			GreenColor:  greenColor,
		}

		rep, err := author.WriteMeshRouletteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrltResult{
			result:             result{Version: jsonVersion, Command: "meshroulette"},
			MeshRouletteReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, pockets=%d, chips=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Pockets, rep.Chips, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
