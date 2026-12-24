package mesho

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshorganCommand = &clikit.Command{
	Name:    "meshorgan",
	Summary: "Generate procedural pipe and console organ GLBs (cathedral, hammond, baroque, haunted, theater, gothic-revival, gilded-baroque, manor, grand-cathedral, gothic, calliope)",
	Define:  morgDefine,
}

type morgResult struct {
	clikit.Result
	authormeshpotion.MeshOrganReport
}

func morgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshOrganOptions()
	var (
		outPath   string
		preset    string
		width     float64
		depth     float64
		height    float64
		pipeCount int
		manuals   int
		bench     bool
		segments  int
		seed      int64
		woodColor string
		pipeColor string
		goldColor string
		keyColor  string
		glowColor string
		lit       bool
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "organ `preset`: cathedral, hammond, baroque, haunted, or theater; gothic-revival, gilded-baroque or manor for the Gothic-Revival cathedral, gilded Baroque and haunted-manor parlor pipe organs, which take -lit and default to their own size, -pipe-count and -manuals; or grand-cathedral, gothic or calliope for the grand cathedral, haunted Gothic mansion and steam-calliope organs, which take -lit and -bench and default to their own size")
	fs.Float64Var(&width, "width", defaults.Width, "overall organ `width` in meters (0 = preset default; 0.5..30 with -preset gothic-revival, gilded-baroque or manor, 0 or 1.5..12 with grand-cathedral, gothic or calliope)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall organ `depth` in meters (0 = preset default; 0.5..30 with -preset gothic-revival, gilded-baroque or manor, 0 or 0.8..6 with grand-cathedral, gothic or calliope)")
	fs.Float64Var(&height, "height", defaults.Height, "overall organ `height` in meters (0 = preset default; 0.5..30 with -preset gothic-revival, gilded-baroque or manor, 0 or 2.2..14 with grand-cathedral, gothic or calliope)")
	fs.IntVar(&pipeCount, "pipe-count", defaults.PipeCount, "number of facade organ `pipes` or drawbars (0 = preset default, or 5..96; 9..81 with -preset gothic-revival, gilded-baroque or manor)")
	fs.IntVar(&manuals, "manuals", defaults.Manuals, "number of keyboard `manuals` (0 = preset default, or 1..5; 1..4 with -preset gothic-revival, gilded-baroque or manor)")
	fs.BoolVar(&bench, "bench", defaults.Bench, "include a matching grounded organ bench in front of the console")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for cylindrical pipes, turned legs, and finials (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for drawstop, drawbar, and candle variation")
	fs.StringVar(&woodColor, "wood-color", "", "optional organ case wood `color` override in #RRGGBB hex")
	fs.StringVar(&pipeColor, "pipe-color", "", "optional organ pipe/metal `color` override in #RRGGBB hex")
	fs.StringVar(&goldColor, "gold-color", "", "optional gilded trim/hardware `color` override in #RRGGBB hex")
	fs.StringVar(&keyColor, "key-color", "", "optional ivory key/candle `color` override in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", "", "optional emissive lamp/candle/tab `color` override in #RRGGBB hex")
	fs.BoolVar(&lit, "lit", true, "with -preset gothic-revival, gilded-baroque, manor, grand-cathedral, gothic or calliope, enable glowing music-desk lamps, candelabra and sconces, or steam-gauge lights")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh organ takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh organ needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mporgPresets[preset]; ok {
			return mporgRun(a, set, mporgArgs{preset: preset, width: width, depth: depth, height: height, pipes: pipeCount, manuals: manuals, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		if _, ok := morgpPresets[preset]; ok {
			return morgpRun(a, set, morgpArgs{preset: preset, width: width, depth: depth, height: height, bench: bench, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		switch preset {
		case "cathedral", "hammond", "baroque", "haunted", "theater":
		default:
			return clikit.Usagef("-preset must be cathedral, hammond, baroque, haunted, theater, gothic-revival, gilded-baroque, manor, grand-cathedral, gothic, or calliope, got %q", preset)
		}
		if set["lit"] {
			return clikit.Usagef("-lit does not apply to -preset %s", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be 0 or finite > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be 0 or finite > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be 0 or finite > 0, got %v", height)
		}
		if pipeCount != 0 && (pipeCount < 5 || pipeCount > 96) {
			return clikit.Usagef("-pipe-count must be 0 or in [5, 96], got %d", pipeCount)
		}
		if manuals != 0 && (manuals < 1 || manuals > 5) {
			return clikit.Usagef("-manuals must be 0 or in [1, 5], got %d", manuals)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshpotion.MeshOrganOptions{
			Preset:    preset,
			Width:     width,
			Depth:     depth,
			Height:    height,
			PipeCount: pipeCount,
			Manuals:   manuals,
			Bench:     bench,
			Segments:  segments,
			Seed:      seed,
			WoodColor: woodColor,
			PipeColor: pipeColor,
			GoldColor: goldColor,
			KeyColor:  keyColor,
			GlowColor: glowColor,
		}

		rep, err := authormeshpotion.WriteMeshOrganGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := morgResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshorgan"},
			MeshOrganReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2fm, pipes=%d, manuals=%d, bench=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.PipeCount, rep.Manuals, rep.Bench,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
