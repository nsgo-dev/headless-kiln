package meshfa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshfactoryCommand = &clikit.Command{
	Name:    "meshfactory",
	Summary: "Generate procedural industrial factory landmark GLBs (brick, foundry, assembly, chemical, steampunk)",
	Define:  mfctDefine,
}

type mfctResult struct {
	clikit.Result
	authormeshfiretruck.MeshFactoryReport
}

func mfctDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshFactoryOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		stacks      int
		stackHeight float64
		bays        int
		segments    int
		seed        int64
		wallColor   string
		roofColor   string
		metalColor  string
		glassColor  string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "factory `preset`: brick, foundry, assembly, chemical, or steampunk")
	fs.Float64Var(&length, "length", defaults.Length, "main hall `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "main hall `width` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "main hall wall `height` in meters (> 0)")
	fs.IntVar(&stacks, "stacks", defaults.Stacks, "number of smokestacks, exhaust towers, or distillation columns (0..8)")
	fs.Float64Var(&stackHeight, "stack-height", defaults.StackHeight, "smokestack or column `height` in meters (> 0)")
	fs.IntVar(&bays, "bays", defaults.Bays, "structural facade/roof `bays` along the length (2..12)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for stacks, tanks, pipes, gears, and domes (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle structural variation")
	fs.StringVar(&wallColor, "wall-color", "", "optional main hall wall `color` override in #RRGGBB hex")
	fs.StringVar(&roofColor, "roof-color", "", "optional roof or dome `color` override in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", "", "optional steel, pipe, trim, or brass `color` override in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", "", "optional skylight and window glazing `color` override in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", "", "optional emissive furnace glow or beacon `color` override in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh factory takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh factory needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "brick", "foundry", "assembly", "chemical", "steampunk":
		default:
			return clikit.Usagef("-preset must be brick, foundry, assembly, chemical, or steampunk, got %q", preset)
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
		if stacks < 0 || stacks > 8 {
			return clikit.Usagef("-stacks must be in [0, 8], got %d", stacks)
		}
		if math.IsNaN(stackHeight) || math.IsInf(stackHeight, 0) || stackHeight <= 0 {
			return clikit.Usagef("-stack-height must be finite and > 0, got %v", stackHeight)
		}
		if bays < 2 || bays > 12 {
			return clikit.Usagef("-bays must be in [2, 12], got %d", bays)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshfiretruck.MeshFactoryOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			Stacks:      stacks,
			StackHeight: stackHeight,
			Bays:        bays,
			Segments:    segments,
			Seed:        seed,
			WallColor:   wallColor,
			RoofColor:   roofColor,
			MetalColor:  metalColor,
			GlassColor:  glassColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshfiretruck.WriteMeshFactoryGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfctResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshfactory"},
			MeshFactoryReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.1fx%.1fx%.1f, stacks=%d@%.1f, bays=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Stacks, rep.StackHeight,
				rep.Bays, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
