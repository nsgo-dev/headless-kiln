package meshha

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshhangarCommand = &clikit.Command{
	Name:    "meshhangar",
	Summary: "Generate procedural aircraft hangar, military bunker shelter, commercial jet bay, starship dock, and vintage airfield hangar GLBs",
	Define:  mhngDefine,
}

type mhngResult struct {
	clikit.Result
	authormeshhydrant.MeshHangarReport
}

func mhngDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshHangarOptions()
	var (
		outPath    string
		preset     string
		length     float64
		width      float64
		height     float64
		doorOpen   float64
		ribs       int
		segments   int
		seed       int64
		shellColor string
		doorColor  string
		floorColor string
		trimColor  string
		lightColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "hangar `preset`: arched, military, commercial, starship, or vintage")
	fs.Float64Var(&length, "length", defaults.Length, "hangar bay `length` along Z in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "hangar span `width` along X in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "hangar ridge `height` along Y in meters (> 0)")
	fs.Float64Var(&doorOpen, "door-open", defaults.DoorOpen, "hangar door opening `fraction` in [0, 1]")
	fs.IntVar(&ribs, "ribs", defaults.Ribs, "number of structural arch or truss `ribs` (3..16)")
	fs.IntVar(&segments, "segments", defaults.Segments, "arch curve tessellation `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.StringVar(&shellColor, "shell-color", defaults.ShellColor, "hangar shell `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&doorColor, "door-color", defaults.DoorColor, "hangar door `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&floorColor, "floor-color", defaults.FloorColor, "tarmac or landing deck `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "structural rib, guide line, and trim `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive apron light and window `color` in #RRGGBB hex (default depends on preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hangar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hangar needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "arched", "military", "commercial", "starship", "vintage":
		default:
			return clikit.Usagef("-preset must be arched, military, commercial, starship, or vintage, got %q", preset)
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
		if math.IsNaN(doorOpen) || math.IsInf(doorOpen, 0) || doorOpen < 0 || doorOpen > 1 {
			return clikit.Usagef("-door-open must be finite and in [0, 1], got %v", doorOpen)
		}
		if ribs < 3 || ribs > 16 {
			return clikit.Usagef("-ribs must be in [3, 16], got %d", ribs)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshhydrant.MeshHangarOptions{
			Preset:     preset,
			Length:     length,
			Width:      width,
			Height:     height,
			DoorOpen:   doorOpen,
			Ribs:       ribs,
			Segments:   segments,
			Seed:       seed,
			ShellColor: shellColor,
			DoorColor:  doorColor,
			FloorColor: floorColor,
			TrimColor:  trimColor,
			LightColor: lightColor,
		}

		rep, err := authormeshhydrant.WriteMeshHangarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhngResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshhangar"},
			MeshHangarReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.1fx%.1fx%.1f, door=%.2f, ribs=%d, segs=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Height, rep.Length, rep.DoorOpen, rep.Ribs, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
