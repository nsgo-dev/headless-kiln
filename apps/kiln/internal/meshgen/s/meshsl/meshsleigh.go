package meshsl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsleighCommand = &clikit.Command{
	Name:    "meshsleigh",
	Summary: "Generate procedural winter sleigh GLBs (holiday, troika, dogsled, bobsled, icequeen)",
	Define:  mslgDefine,
}

type mslgResult struct {
	clikit.Result
	authormeshsplit.MeshSleighReport
}

func mslgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSleighOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		runnerCurl  float64
		cargo       bool
		lanterns    bool
		segments    int
		seed        int64
		bodyColor   string
		trimColor   string
		runnerColor string
		seatColor   string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "sleigh `preset`: holiday, troika, dogsled, bobsled, or icequeen")
	fs.Float64Var(&length, "length", defaults.Length, "overall sleigh `length` in meters (0 uses preset default, otherwise 1.2..6.0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall sleigh `width` in meters (0 uses preset default, otherwise 0.5..2.6)")
	fs.Float64Var(&height, "height", defaults.Height, "overall sleigh `height` in meters (0 uses preset default, otherwise 0.45..2.4)")
	fs.Float64Var(&runnerCurl, "runner-curl", defaults.RunnerCurl, "front runner upturn and scroll `curl` factor (0.0..1.5)")
	fs.BoolVar(&cargo, "cargo", defaults.Cargo, "include rear cargo bay items (gift sack & boxes, trunk, supply bag, gear, or crystal chest)")
	fs.BoolVar(&lanterns, "lanterns", defaults.Lanterns, "include twin carriage lanterns, trail lamps, marker lights, or frost lanterns")
	fs.IntVar(&segments, "segments", defaults.Segments, "curve and radial tessellation `segments` (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle variation")
	fs.StringVar(&bodyColor, "body-color", "", "body lacquer/wood/fiberglass/crystal `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", "", "gold/brass/lashing/silver trim `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&runnerColor, "runner-color", "", "runner blade and stanchion `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&seatColor, "seat-color", "", "velvet/fur/canvas/foam seat `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", "", "lantern glow and rune emissive `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sleigh takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sleigh needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case authormeshsplit.MeshSleighPresetHoliday,
			authormeshsplit.MeshSleighPresetTroika,
			authormeshsplit.MeshSleighPresetDogsled,
			authormeshsplit.MeshSleighPresetBobsled,
			authormeshsplit.MeshSleighPresetIceQueen:
		default:
			return clikit.Usagef("-preset must be holiday, troika, dogsled, bobsled, or icequeen, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 1.2 || length > 6.0)) {
			return clikit.Usagef("-length must be 0 or finite in [1.2, 6.0], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 0.5 || width > 2.6)) {
			return clikit.Usagef("-width must be 0 or finite in [0.5, 2.6], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 0.45 || height > 2.4)) {
			return clikit.Usagef("-height must be 0 or finite in [0.45, 2.4], got %v", height)
		}
		if math.IsNaN(runnerCurl) || math.IsInf(runnerCurl, 0) || runnerCurl < 0.0 || runnerCurl > 1.5 {
			return clikit.Usagef("-runner-curl must be finite in [0.0, 1.5], got %v", runnerCurl)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshsplit.MeshSleighOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			RunnerCurl:  runnerCurl,
			Cargo:       cargo,
			Lanterns:    lanterns,
			Segments:    segments,
			Seed:        seed,
			BodyColor:   bodyColor,
			TrimColor:   trimColor,
			RunnerColor: runnerColor,
			SeatColor:   seatColor,
			LightColor:  lightColor,
		}

		rep, err := authormeshsplit.WriteMeshSleighGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mslgResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshsleigh"},
			MeshSleighReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, cargo=%t, lanterns=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Cargo, rep.Lanterns, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
