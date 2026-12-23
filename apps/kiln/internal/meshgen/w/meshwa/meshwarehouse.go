package meshwa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshwarehouseCommand = &clikit.Command{
	Name:    "meshwarehouse",
	Summary: "Generate procedural industrial logistics, brick harbor, Quonset, sawtooth, and sci-fi cargo warehouse GLBs",
	Define:  mwrhDefine,
}

type mwrhResult struct {
	clikit.Result
	authormeshweld.MeshWarehouseReport
}

func mwrhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshWarehouseOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		dockBays    int
		roofPitch   float64
		doorOpen    float64
		segments    int
		seed        int64
		wallColor   string
		roofColor   string
		doorColor   string
		trimColor   string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "warehouse `preset`: logistics, brick, quonset, sawtooth, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "building `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "building `width` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "main wall `height` in meters (> 0)")
	fs.IntVar(&dockBays, "dock-bays", defaults.DockBays, "number of loading or freight `bays` (1..12)")
	fs.Float64Var(&roofPitch, "roof-pitch", defaults.RoofPitch, "roof pitch `angle` in degrees (5..60)")
	fs.Float64Var(&doorOpen, "door-open", defaults.DoorOpen, "bay door open `fraction` (0..1)")
	fs.IntVar(&segments, "segments", defaults.Segments, "curved and cylindrical `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for rooftop and hardware layout variation")
	fs.StringVar(&wallColor, "wall-color", "", "exterior wall `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&roofColor, "roof-color", "", "roof and rooftop unit `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&doorColor, "door-color", "", "bay door and shutter `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&trimColor, "trim-color", "", "dock, structural steel, and trim `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&accentColor, "accent-color", "", "bollard, skylight, and status light `color` in #RRGGBB hex (defaults to preset palette)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh warehouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh warehouse needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "logistics", "brick", "quonset", "sawtooth", "scifi":
		default:
			return clikit.Usagef("-preset must be logistics, brick, quonset, sawtooth, or scifi, got %q", preset)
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
		if dockBays < 1 || dockBays > 12 {
			return clikit.Usagef("-dock-bays must be in [1, 12], got %d", dockBays)
		}
		if math.IsNaN(roofPitch) || math.IsInf(roofPitch, 0) || roofPitch < 5 || roofPitch > 60 {
			return clikit.Usagef("-roof-pitch must be in [5, 60], got %v", roofPitch)
		}
		if math.IsNaN(doorOpen) || math.IsInf(doorOpen, 0) || doorOpen < 0 || doorOpen > 1 {
			return clikit.Usagef("-door-open must be in [0, 1], got %v", doorOpen)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshweld.MeshWarehouseOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			DockBays:    dockBays,
			RoofPitch:   roofPitch,
			DoorOpen:    doorOpen,
			Segments:    segments,
			Seed:        seed,
			WallColor:   wallColor,
			RoofColor:   roofColor,
			DoorColor:   doorColor,
			TrimColor:   trimColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshweld.WriteMeshWarehouseGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwrhResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshwarehouse"},
			MeshWarehouseReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.1fx%.1fx%.1f, bays=%d, doorOpen=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.DockBays, rep.DoorOpen, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
