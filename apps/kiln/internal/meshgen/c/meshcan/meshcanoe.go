package meshcan

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcanoeCommand = &clikit.Command{
	Name:    "meshcanoe",
	Summary: "Generate procedural multi-material canoe GLBs (birchbark, cedar, outrigger, dugout, aluminum, and wilderness birchbark, cedar and aluminum) with paddles",
	Define:  mcnoDefine,
}

type mcnoResult struct {
	clikit.Result
	authormeshcatapult.MeshCanoeReport
}

func mcnoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCanoeOptions()
	var (
		outPath      string
		preset       string
		length       float64
		beam         float64
		depth        float64
		rocker       float64
		seats        int
		paddles      int
		sail         bool
		segments     int
		seed         int64
		hullColor    string
		gunwaleColor string
		ribColor     string
		seatColor    string
		paddleColor  string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "canoe `preset`: birchbark, cedar, outrigger, dugout, aluminum, or the wilderness canoes "+strings.Join(mcncrPresetNames, ", "))
	fs.Float64Var(&length, "length", defaults.Length, "overall hull `length` in meters (> 0; 2.4..8, default 4.8, with a wilderness preset)")
	fs.Float64Var(&beam, "beam", defaults.Beam, "maximum hull `beam` (width) in meters (> 0; 0.55..1.8, default 0.9, with a wilderness preset)")
	fs.Float64Var(&depth, "hull-depth", defaults.Depth, "amidships hull `depth` in meters (> 0; 0.3..1.4, default 0.58, with a wilderness preset)")
	fs.Float64Var(&rocker, "rocker", defaults.Rocker, "bow and stern keel `rocker` lift in meters (>= 0)")
	fs.IntVar(&seats, "seats", defaults.Seats, "number of bench `seats` (0..4)")
	fs.IntVar(&paddles, "paddles", defaults.Paddles, "number of resting wooden `paddles` (0..4; 0 or 2, default 2, with a wilderness preset)")
	fs.BoolVar(&sail, "sail", defaults.Sail, "include Polynesian crab-claw sail on outrigger preset")
	fs.IntVar(&segments, "segments", defaults.Segments, "longitudinal hull `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for organic variation")
	fs.StringVar(&hullColor, "hull-color", "", "optional hull sRGB `#RRGGBB` color override")
	fs.StringVar(&gunwaleColor, "gunwale-color", "", "optional gunwale and thwart sRGB `#RRGGBB` color override")
	fs.StringVar(&ribColor, "rib-color", "", "optional interior rib sRGB `#RRGGBB` color override")
	fs.StringVar(&seatColor, "seat-color", "", "optional seat and sail sRGB `#RRGGBB` color override")
	fs.StringVar(&paddleColor, "paddle-color", "", "optional paddle and lashing sRGB `#RRGGBB` color override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh canoe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh canoe needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if _, ok := mcncrPresets[preset]; ok {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return mcncrRun(a, set, mcncrArgs{preset: preset, beam: beam, length: length, depth: depth, paddles: paddles, seed: seed, out: outPath, asJSON: asJSON})
		}
		switch preset {
		case "birchbark", "cedar", "outrigger", "dugout", "aluminum":
		default:
			return clikit.Usagef("-preset must be birchbark, cedar, outrigger, dugout, aluminum, or %s, got %q", strings.Join(mcncrPresetNames, ", "), preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(beam) || math.IsInf(beam, 0) || beam <= 0 {
			return clikit.Usagef("-beam must be finite and > 0, got %v", beam)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-hull-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(rocker) || math.IsInf(rocker, 0) || rocker < 0 {
			return clikit.Usagef("-rocker must be finite and >= 0, got %v", rocker)
		}
		if seats < 0 || seats > 4 {
			return clikit.Usagef("-seats must be in [0, 4], got %d", seats)
		}
		if paddles < 0 || paddles > 4 {
			return clikit.Usagef("-paddles must be in [0, 4], got %d", paddles)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshcatapult.MeshCanoeOptions{
			Preset:       preset,
			Length:       length,
			Beam:         beam,
			Depth:        depth,
			Rocker:       rocker,
			Seats:        seats,
			Paddles:      paddles,
			Sail:         sail,
			Segments:     segments,
			Seed:         seed,
			HullColor:    hullColor,
			GunwaleColor: gunwaleColor,
			RibColor:     ribColor,
			SeatColor:    seatColor,
			PaddleColor:  paddleColor,
		}

		rep, err := authormeshcatapult.WriteMeshCanoeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnoResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshcanoe"},
			MeshCanoeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, beam=%.2f, depth=%.2f, seats=%d, paddles=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Beam, rep.Depth, rep.Seats, rep.Paddles, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
