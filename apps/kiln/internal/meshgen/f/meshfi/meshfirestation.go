package meshfi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshfirestationCommand = &clikit.Command{
	Name:    "meshfirestation",
	Summary: "Generate procedural urban brick, modern municipal, rural volunteer, airport ARFF, and Victorian fire station GLBs",
	Define:  mfstDefine,
}

type mfstResult struct {
	clikit.Result
	authormeshfiretruck.MeshFirestationReport
}

func mfstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshFirestationOptions()
	var (
		outPath     string
		preset      string
		width       float64
		depth       float64
		height      float64
		bays        int
		towerHeight float64
		doorOpen    float64
		segments    int
		seed        int64
		wallColor   string
		doorColor   string
		trimColor   string
		roofColor   string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "fire station `preset`: brick, modern, rural, airport, or victorian")
	fs.Float64Var(&width, "width", defaults.Width, "overall building `width` in meters (> 0; uses preset default when unset)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall building `depth` in meters (> 0; uses preset default when unset)")
	fs.Float64Var(&height, "height", defaults.Height, "main building body `height` in meters (> 0; uses preset default when unset)")
	fs.IntVar(&bays, "bays", defaults.Bays, "number of apparatus `bays` (1..6; uses preset default when unset)")
	fs.Float64Var(&towerHeight, "tower-height", defaults.TowerHeight, "hose/training/watch tower or siren pole `height` in meters (>= 0; uses preset default when unset)")
	fs.Float64Var(&doorOpen, "door-open", defaults.DoorOpen, "apparatus bay door open `fraction` (0..1)")
	fs.IntVar(&segments, "segments", defaults.Segments, "curve and radial detail `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for architectural detail variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "exterior wall material `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&doorColor, "door-color", defaults.DoorColor, "apparatus bay door and accent `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "stone, terracotta, or steel trim `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof and apron `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive bay beacon and light `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh firestation takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh firestation needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "brick", "modern", "rural", "airport", "victorian":
		default:
			return clikit.Usagef("-preset must be brick, modern, rural, airport, or victorian, got %q", preset)
		}

		var widthSet, depthSet, heightSet, baysSet, towerSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			case "bays":
				baysSet = true
			case "tower-height":
				towerSet = true
			}
		})

		defW, defD, defH, defBays, defTH := authormeshfiretruck.MeshFirestationPresetDefaults(preset)
		if !widthSet {
			width = defW
		}
		if !depthSet {
			depth = defD
		}
		if !heightSet {
			height = defH
		}
		if !baysSet {
			bays = defBays
		}
		if !towerSet {
			towerHeight = defTH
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
		if bays < 1 || bays > 6 {
			return clikit.Usagef("-bays must be in [1, 6], got %d", bays)
		}
		if math.IsNaN(towerHeight) || math.IsInf(towerHeight, 0) || towerHeight < 0 {
			return clikit.Usagef("-tower-height must be finite and >= 0, got %v", towerHeight)
		}
		if math.IsNaN(doorOpen) || math.IsInf(doorOpen, 0) || doorOpen < 0 || doorOpen > 1 {
			return clikit.Usagef("-door-open must be finite and in [0, 1], got %v", doorOpen)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshfiretruck.MeshFirestationOptions{
			Preset:      preset,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Bays:        bays,
			TowerHeight: towerHeight,
			DoorOpen:    doorOpen,
			Segments:    segments,
			Seed:        seed,
			WallColor:   wallColor,
			DoorColor:   doorColor,
			TrimColor:   trimColor,
			RoofColor:   roofColor,
			LightColor:  lightColor,
		}

		rep, err := authormeshfiretruck.WriteMeshFirestationGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfstResult{
			Result:                clikit.Result{Version: clikit.JSONVersion, Command: "meshfirestation"},
			MeshFirestationReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2fm, depth=%.2fm, height=%.2fm, bays=%d, tower=%.2fm, doorOpen=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Bays, rep.TowerHeight, rep.DoorOpen, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
