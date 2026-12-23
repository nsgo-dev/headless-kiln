package meshsl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsledCommand = &clikit.Command{
	Name:    "meshsled",
	Summary: "Generate procedural winter snow sled GLBs (flyer, toboggan, skeleton, snowracer, pulk)",
	Define:  msledDefine,
}

type msledResult struct {
	clikit.Result
	authormeshsplit.MeshSledReport
}

func msledDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSledOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		slats       int
		curlRadius  float64
		cargo       bool
		segments    int
		seed        int64
		woodColor   string
		steelColor  string
		ropeColor   string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "sled `preset`: flyer, toboggan, skeleton, snowracer, or pulk")
	fs.Float64Var(&length, "length", defaults.Length, "overall sled `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall sled `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall sled `height` in meters (> 0)")
	fs.IntVar(&slats, "slats", defaults.Slats, "deck or planking `slats` count (3..12)")
	fs.Float64Var(&curlRadius, "curl-radius", defaults.CurlRadius, "front runner or nose curl `radius` in meters (> 0)")
	fs.BoolVar(&cargo, "cargo", defaults.Cargo, "include pull rope, cushion, saddle bumpers, brake, or strapped expedition cargo")
	fs.IntVar(&segments, "segments", defaults.Segments, "curve and tube subdivision `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle organic and cargo variation")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "varnished wood slats, deck, or hull `color` in #RRGGBB hex")
	fs.StringVar(&steelColor, "steel-color", defaults.SteelColor, "steel runners, frame, and hardware `color` in #RRGGBB hex")
	fs.StringVar(&ropeColor, "rope-color", defaults.RopeColor, "hemp pull rope, straps, and grip `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "painted knees, cushion, bumpers, or cargo `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sled takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sled needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "flyer", "toboggan", "skeleton", "snowracer", "pulk":
		default:
			return clikit.Usagef("-preset must be flyer, toboggan, skeleton, snowracer, or pulk, got %q", preset)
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
		if slats < 3 || slats > 12 {
			return clikit.Usagef("-slats must be in [3, 12], got %d", slats)
		}
		if math.IsNaN(curlRadius) || math.IsInf(curlRadius, 0) || curlRadius <= 0 {
			return clikit.Usagef("-curl-radius must be finite and > 0, got %v", curlRadius)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshsplit.MeshSledOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			Slats:       slats,
			CurlRadius:  curlRadius,
			Cargo:       cargo,
			Segments:    segments,
			Seed:        seed,
			WoodColor:   woodColor,
			SteelColor:  steelColor,
			RopeColor:   ropeColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshsplit.WriteMeshSledGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msledResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshsled"},
			MeshSledReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, slats=%d, cargo=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Slats, rep.Cargo, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
