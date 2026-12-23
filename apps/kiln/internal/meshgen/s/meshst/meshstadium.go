package meshst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshstadiumCommand = &clikit.Command{
	Name:    "meshstadium",
	Summary: "Generate procedural sports stadium and arena landmark GLBs (football, baseball, athletics, dome, scifi)",
	Define:  mstdDefine,
}

type mstdResult struct {
	clikit.Result
	authormeshtelevision.MeshStadiumReport
}

func mstdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshStadiumOptions()
	var (
		outPath       string
		preset        string
		length        float64
		width         float64
		height        float64
		tiers         int
		lightTowers   int
		roofCover     float64
		segments      int
		seed          int64
		concreteColor string
		seatColor     string
		turfColor     string
		roofColor     string
		lightColor    string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "stadium `preset`: football, baseball, athletics, dome, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "overall stadium `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall stadium `width` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall architectural `height` in meters (> 0)")
	fs.IntVar(&tiers, "tiers", defaults.Tiers, "grandstand seating `tiers` (1..4)")
	fs.IntVar(&lightTowers, "light-towers", defaults.LightTowers, "floodlight tower / pylon `count` (0..8)")
	fs.Float64Var(&roofCover, "roof-cover", defaults.RoofCover, "roof canopy coverage `fraction` (0..1)")
	fs.IntVar(&segments, "segments", defaults.Segments, "circumferential tessellation `segments` (16..96)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for structural detail variation")
	fs.StringVar(&concreteColor, "concrete-color", defaults.ConcreteColor, "concrete and steel structure `color` in #RRGGBB hex")
	fs.StringVar(&seatColor, "seat-color", defaults.SeatColor, "tiered grandstand seating `color` in #RRGGBB hex")
	fs.StringVar(&turfColor, "turf-color", defaults.TurfColor, "pitch and field turf `color` in #RRGGBB hex")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof canopy and dome shell `color` in #RRGGBB hex")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive floodlight, scoreboard, and neon `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh stadium takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh stadium needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "football", "baseball", "athletics", "dome", "scifi":
		default:
			return clikit.Usagef("-preset must be football, baseball, athletics, dome, or scifi, got %q", preset)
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
		if tiers < 1 || tiers > 4 {
			return clikit.Usagef("-tiers must be in [1, 4], got %d", tiers)
		}
		if lightTowers < 0 || lightTowers > 8 {
			return clikit.Usagef("-light-towers must be in [0, 8], got %d", lightTowers)
		}
		if math.IsNaN(roofCover) || math.IsInf(roofCover, 0) || roofCover < 0 || roofCover > 1 {
			return clikit.Usagef("-roof-cover must be in [0, 1], got %v", roofCover)
		}
		if segments < 16 || segments > 96 {
			return clikit.Usagef("-segments must be in [16, 96], got %d", segments)
		}

		opts := authormeshtelevision.MeshStadiumOptions{
			Preset:        preset,
			Length:        length,
			Width:         width,
			Height:        height,
			Tiers:         tiers,
			LightTowers:   lightTowers,
			RoofCover:     roofCover,
			Segments:      segments,
			Seed:          seed,
			ConcreteColor: concreteColor,
			SeatColor:     seatColor,
			TurfColor:     turfColor,
			RoofColor:     roofColor,
			LightColor:    lightColor,
		}

		rep, err := authormeshtelevision.WriteMeshStadiumGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstdResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshstadium"},
			MeshStadiumReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.1fx%.1fx%.1f, tiers=%d, lightTowers=%d, roofCover=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Tiers, rep.LightTowers, rep.RoofCover, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
