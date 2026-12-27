package meshbo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbowlingCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbowling",
	Summary: "Generate procedural bowling alley lane, pinset, ball rack, and skittles GLBs (lane, cosmic, pinset, ballrack, skittles, and retro, cosmic and vintage alleys with a pinsetter housing)",
	Define:  mbwlDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"retro", "retro"}, {"cosmic-alley", "cosmic"}, {"vintage", "vintage"}},
	Command: mbwlnCommand,
})

type mbwlResult struct {
	clikit.Result
	authormeshcatapult.MeshBowlingReport
}

func mbwlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshBowlingOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		pins        int
		balls       int
		gutters     bool
		segments    int
		seed        int64
		woodColor   string
		gutterColor string
		pinColor    string
		stripeColor string
		ballColor   string
		neonColor   string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "bowling `style`: lane, cosmic, pinset, ballrack, or skittles; kiln gen kit bowling makes the props of a bowling alley")
	fs.Float64Var(&length, "length", defaults.Length, "lane or prop `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "lane or prop `width` in meters (> 0)")
	fs.IntVar(&pins, "pins", defaults.Pins, "number of bowling `pins` in the rack (0..10)")
	fs.IntVar(&balls, "balls", defaults.Balls, "number of bowling `balls` (0..12)")
	fs.BoolVar(&gutters, "gutters", defaults.Gutters, "include recessed side gutters and outer capping rails")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe and sphere `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for pin, ball, and palette variation")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "maple or oak wood deck `color` in #RRGGBB hex")
	fs.StringVar(&gutterColor, "gutter-color", defaults.GutterColor, "gutter, pinsetter hood, and hardware `color` in #RRGGBB hex")
	fs.StringVar(&pinColor, "pin-color", defaults.PinColor, "bowling pin body `color` in #RRGGBB hex")
	fs.StringVar(&stripeColor, "stripe-color", defaults.StripeColor, "pin neck stripe, arrow inlay, and vinyl trim `color` in #RRGGBB hex")
	fs.StringVar(&ballColor, "ball-color", defaults.BallColor, "primary bowling ball `color` in #RRGGBB hex")
	fs.StringVar(&neonColor, "neon-color", defaults.NeonColor, "emissive scoreboard and cosmic neon `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bowling takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bowling needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "lane", "cosmic", "pinset", "ballrack", "skittles":
		default:
			return clikit.Usagef("-style must be lane, cosmic, pinset, ballrack, or skittles, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if pins < 0 || pins > 10 {
			return clikit.Usagef("-pins must be in [0, 10], got %d", pins)
		}
		if balls < 0 || balls > 12 {
			return clikit.Usagef("-balls must be in [0, 12], got %d", balls)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshcatapult.MeshBowlingOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Pins:        pins,
			Balls:       balls,
			Gutters:     gutters,
			Segments:    segments,
			Seed:        seed,
			WoodColor:   woodColor,
			GutterColor: gutterColor,
			PinColor:    pinColor,
			StripeColor: stripeColor,
			BallColor:   ballColor,
			NeonColor:   neonColor,
		}

		rep, err := authormeshcatapult.WriteMeshBowlingGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbwlResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshbowling"},
			MeshBowlingReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, pins=%d, balls=%d, gutters=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Pins, rep.Balls, rep.Gutters, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
