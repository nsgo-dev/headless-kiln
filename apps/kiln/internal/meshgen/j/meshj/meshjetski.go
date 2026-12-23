package meshj

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshjetskiCommand = &clikit.Command{
	Name:    "meshjetski",
	Summary: "Generate procedural racing, standup, rescue, touring, hydrofoil, sport, coast-guard, and wave-runner personal watercraft GLBs",
	Define:  mjskDefine,
}

type mjskResult struct {
	clikit.Result
	authormeshlightmap.MeshJetskiReport
}

func mjskDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshJetskiOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		steerAngle  float64
		sponsons    bool
		segments    int
		seed        int64
		hullColor   string
		deckColor   string
		accentColor string
		seatColor   string
		trimColor   string
		asJSON      bool
		own         mjskxFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "watercraft `preset`: racing, standup, rescue, touring, hydrofoil, or one of "+strings.Join(mjskxPresetNames, ", ")+", the sport jet ski, the coast-guard rescue water-scooter and the touring wave runner")
	fs.Float64Var(&length, "length", defaults.Length, "overall hull `length` in meters (0 uses preset default)")
	fs.Float64Var(&width, "width", defaults.Width, "maximum beam `width` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall craft `height` in meters (0 uses preset default)")
	fs.Float64Var(&steerAngle, "steer-angle", defaults.SteerAngle, "handlebar and jet-nozzle steering `angle` in degrees (-40..40, or -25..25 with "+strings.Join(mjskxPresetNames, ", ")+", where it defaults to 0)")
	fs.BoolVar(&sponsons, "sponsons", defaults.Sponsons, "add contoured side hull stabilizer sponsons")
	fs.IntVar(&segments, "segments", defaults.Segments, "longitudinal hull and tube tessellation `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hull variation")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "lower hull fiberglass/carbon `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&deckColor, "deck-color", defaults.DeckColor, "upper deck and cowl `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "racing stripe and sponson accent `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&seatColor, "seat-color", defaults.SeatColor, "matte saddle seat and rubber footwell `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "metallic jet-nozzle, handlebar, and hardware `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	own.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh jetski takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh jetski needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mjskxPresets[preset]; ok {
			return mjskxRun(a, set, mjskxArgs{preset: preset, width: width, length: length, height: height, steer: steerAngle, seed: seed, out: outPath, asJSON: asJSON, own: own})
		}
		for _, name := range mjskxOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -preset %s only", name, strings.Join(mjskxPresetNames, ", "))
			}
		}
		switch preset {
		case "racing", "standup", "rescue", "touring", "hydrofoil":
		default:
			return clikit.Usagef("-preset must be racing, standup, rescue, touring, hydrofoil, or %s, got %q", strings.Join(mjskxPresetNames, ", "), preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(steerAngle) || math.IsInf(steerAngle, 0) || steerAngle < -40 || steerAngle > 40 {
			return clikit.Usagef("-steer-angle must be in [-40, 40], got %v", steerAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshlightmap.MeshJetskiOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			SteerAngle:  steerAngle,
			Sponsons:    sponsons,
			Segments:    segments,
			Seed:        seed,
			HullColor:   hullColor,
			DeckColor:   deckColor,
			AccentColor: accentColor,
			SeatColor:   seatColor,
			TrimColor:   trimColor,
		}

		rep, err := authormeshlightmap.WriteMeshJetskiGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mjskResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshjetski"},
			MeshJetskiReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, steer=%.1f, sponsons=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.SteerAngle, rep.Sponsons, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
