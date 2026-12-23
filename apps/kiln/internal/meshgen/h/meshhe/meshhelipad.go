package meshhe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshhelipadCommand = &clikit.Command{
	Name:    "meshhelipad",
	Summary: "Generate procedural helipad and VTOL landing pad GLBs (rooftop, offshore, hospital, military, scifi)",
	Define:  mhlpDefine,
}

type mhlpResult struct {
	clikit.Result
	authormeshhydrant.MeshHelipadReport
}

func mhlpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshHelipadOptions()
	var (
		outPath      string
		preset       string
		radius       float64
		deckHeight   float64
		lightCount   int
		windsock     bool
		safetyNet    bool
		segments     int
		seed         int64
		deckColor    string
		markingColor string
		steelColor   string
		lightColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "helipad `preset`: rooftop, offshore, hospital, military, or scifi")
	fs.Float64Var(&radius, "radius", defaults.Radius, "landing pad outer `radius` in meters (> 0)")
	fs.Float64Var(&deckHeight, "deck-height", defaults.DeckHeight, "landing deck elevation `height` above ground in meters (> 0)")
	fs.IntVar(&lightCount, "light-count", defaults.LightCount, "perimeter beacon `count` (0..64)")
	fs.BoolVar(&windsock, "windsock", defaults.Windsock, "add windsock pole or atmospheric sensor mast")
	fs.BoolVar(&safetyNet, "safety-net", defaults.SafetyNet, "add perimeter safety net frame, railings, sandbag wall, or blast deflectors")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for circular curves and poles (6..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for wind direction and prop variation")
	fs.StringVar(&deckColor, "deck-color", defaults.DeckColor, "landing deck surface `color` in #RRGGBB hex")
	fs.StringVar(&markingColor, "marking-color", defaults.MarkingColor, "painted H-marking and aiming circle `color` in #RRGGBB hex")
	fs.StringVar(&steelColor, "steel-color", defaults.SteelColor, "structural steel truss and frame `color` in #RRGGBB hex")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive perimeter beacon and hologram `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh helipad takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh helipad needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "rooftop", "offshore", "hospital", "military", "scifi":
		default:
			return clikit.Usagef("-preset must be rooftop, offshore, hospital, military, or scifi, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(deckHeight) || math.IsInf(deckHeight, 0) || deckHeight <= 0 {
			return clikit.Usagef("-deck-height must be finite and > 0, got %v", deckHeight)
		}
		if lightCount < 0 || lightCount > 64 {
			return clikit.Usagef("-light-count must be in [0, 64], got %d", lightCount)
		}
		if segments < 6 || segments > 64 {
			return clikit.Usagef("-segments must be in [6, 64], got %d", segments)
		}

		opts := authormeshhydrant.MeshHelipadOptions{
			Preset:       preset,
			Radius:       radius,
			DeckHeight:   deckHeight,
			LightCount:   lightCount,
			Windsock:     windsock,
			SafetyNet:    safetyNet,
			Segments:     segments,
			Seed:         seed,
			DeckColor:    deckColor,
			MarkingColor: markingColor,
			SteelColor:   steelColor,
			LightColor:   lightColor,
		}

		rep, err := authormeshhydrant.WriteMeshHelipadGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhlpResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshhelipad"},
			MeshHelipadReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, deckHeight=%.2f, lights=%d, windsock=%t, safetyNet=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.DeckHeight, rep.LightCount, rep.Windsock, rep.SafetyNet, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
