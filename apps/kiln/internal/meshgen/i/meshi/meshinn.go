package meshi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshinnCommand = &clikit.Command{
	Name:    "meshinn",
	Summary: "Generate procedural roadside inn, ryokan, chalet, caravanserai, and retro motel GLBs",
	Define:  minnDefine,
}

type minnResult struct {
	clikit.Result
	authormeshlightmap.MeshInnReport
}

func minnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshInnOptions()
	var (
		outPath    string
		preset     string
		length     float64
		width      float64
		height     float64
		stories    int
		rooms      int
		chimney    bool
		sign       bool
		segments   int
		seed       int64
		wallColor  string
		woodColor  string
		roofColor  string
		glassColor string
		glowColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "inn `preset`: coaching, ryokan, chalet, caravanserai, or motel")
	fs.Float64Var(&length, "length", defaults.Length, "overall building footprint `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall building footprint `width` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall building `height` along Y in meters (> 0)")
	fs.IntVar(&stories, "stories", defaults.Stories, "number of `stories` (1..4)")
	fs.IntVar(&rooms, "rooms", defaults.Rooms, "guest `rooms` / window bays per main facade (2..8)")
	fs.BoolVar(&chimney, "chimney", defaults.Chimney, "include masonry chimney, bath vent, windcatcher, or rooftop HVAC stack")
	fs.BoolVar(&sign, "sign", defaults.Sign, "include hanging inn lantern sign, paper lanterns, portal braziers, or neon motel pylon")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for arches, columns, and lanterns (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for lit room patterns and subtle variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "wall masonry/plaster/stucco `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "timber/balcony/trim `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof tile/slate/shingle `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "window glazing `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive window/lantern/neon `color` in #RRGGBB hex (defaults to preset palette)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh inn takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh inn needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "coaching", "ryokan", "chalet", "caravanserai", "motel":
		default:
			return clikit.Usagef("-preset must be coaching, ryokan, chalet, caravanserai, or motel, got %q", preset)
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
		if stories < 1 || stories > 4 {
			return clikit.Usagef("-stories must be in [1, 4], got %d", stories)
		}
		if rooms < 2 || rooms > 8 {
			return clikit.Usagef("-rooms must be in [2, 8], got %d", rooms)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshlightmap.MeshInnOptions{
			Preset:     preset,
			Length:     length,
			Width:      width,
			Height:     height,
			Stories:    stories,
			Rooms:      rooms,
			Chimney:    chimney,
			Sign:       sign,
			Segments:   segments,
			Seed:       seed,
			WallColor:  wallColor,
			WoodColor:  woodColor,
			RoofColor:  roofColor,
			GlassColor: glassColor,
			GlowColor:  glowColor,
		}

		rep, err := authormeshlightmap.WriteMeshInnGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := minnResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshinn"},
			MeshInnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, stories=%d, rooms=%d, chimney=%t, sign=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Stories, rep.Rooms, rep.Chimney, rep.Sign, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
