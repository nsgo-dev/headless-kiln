package meshgy

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgymCommand = &clikit.Command{
	Name:    "meshgym",
	Summary: "Generate procedural gym and fitness equipment GLBs (powerrack, cable, dumbbells, calisthenics, cardio)",
	Define:  mgymDefine,
}

type mgymResult struct {
	clikit.Result
	authormeshhydrant.MeshGymReport
}

func mgymDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshGymOptions()
	var (
		outPath     string
		preset      string
		width       float64
		depth       float64
		height      float64
		plates      int
		bench       bool
		segments    int
		seed        int64
		frameColor  string
		chromeColor string
		rubberColor string
		padColor    string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "gym equipment `style`: powerrack, cable, dumbbells, calisthenics, or cardio; kiln gen mesh weightbench is the full version of powerrack, kiln gen mesh barbell of dumbbells and kiln gen mesh treadmill of cardio")
	fs.Float64Var(&width, "width", defaults.Width, "reference equipment `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "reference equipment `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "reference equipment `height` in meters (> 0)")
	fs.IntVar(&plates, "plates", defaults.Plates, "weight plate pairs, stack density, or dumbbell rack fill (0..8)")
	fs.BoolVar(&bench, "bench", defaults.Bench, "include adjustable leather-padded weight bench where applicable")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial subdivision `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle angle and hardware variation")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "powder-coated steel frame `color` in #RRGGBB hex")
	fs.StringVar(&chromeColor, "chrome-color", defaults.ChromeColor, "brushed/knurled chrome bar and handle `color` in #RRGGBB hex")
	fs.StringVar(&rubberColor, "rubber-color", defaults.RubberColor, "matte rubber plates, mat, and belt `color` in #RRGGBB hex")
	fs.StringVar(&padColor, "pad-color", defaults.PadColor, "stitched leather bench and saddle `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "accent trim, J-hooks, and LED console tint `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gym takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gym needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "powerrack", "cable", "dumbbells", "calisthenics", "cardio":
		default:
			return clikit.Usagef("-style must be powerrack, cable, dumbbells, calisthenics, or cardio, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if plates < 0 || plates > 8 {
			return clikit.Usagef("-plates must be in [0, 8], got %d", plates)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshhydrant.MeshGymOptions{
			Preset:      preset,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Plates:      plates,
			Bench:       bench,
			Segments:    segments,
			Seed:        seed,
			FrameColor:  frameColor,
			ChromeColor: chromeColor,
			RubberColor: rubberColor,
			PadColor:    padColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshhydrant.WriteMeshGymGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgymResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshgym"},
			MeshGymReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2f, depth=%.2f, height=%.2f, plates=%d, bench=%t, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Plates, rep.Bench, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
