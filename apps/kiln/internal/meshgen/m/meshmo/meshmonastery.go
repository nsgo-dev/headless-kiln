package meshmo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshmonasteryCommand = &clikit.Command{
	Name:    "meshmonastery",
	Summary: "Generate procedural monastery landmark GLBs (abbey, tibetan, zen, meteora, ruined)",
	Define:  mmnsDefine,
}

type mmnsResult struct {
	clikit.Result
	authormeshobservatory.MeshMonasteryReport
}

func mmnsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshMonasteryOptions()
	var (
		outPath     string
		preset      string
		width       float64
		depth       float64
		wallHeight  float64
		towerHeight float64
		bays        int
		roofPitch   float64
		segments    int
		seed        int64
		wallColor   string
		roofColor   string
		trimColor   string
		woodColor   string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "monastery `preset`: abbey, tibetan, zen, meteora, or ruined")
	fs.Float64Var(&width, "width", defaults.Width, "compound footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "compound footprint `depth` in meters (> 0)")
	fs.Float64Var(&wallHeight, "wall-height", defaults.WallHeight, "main cloister or hall `height` in meters (> 0)")
	fs.Float64Var(&towerHeight, "tower-height", defaults.TowerHeight, "bell tower, sanctuary, or dome `height` in meters (> 0)")
	fs.IntVar(&bays, "bays", defaults.Bays, "architectural `bays` or arches per facade (2..10)")
	fs.Float64Var(&roofPitch, "roof-pitch", defaults.RoofPitch, "roof pitch `degrees` (10..60)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for columns, domes, lanterns, and crags (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for weathering and silhouette variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "primary masonry or whitewash wall `color` in #RRGGBB hex (default: preset palette)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof tile, slate, or gold `color` in #RRGGBB hex (default: preset palette)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "stone trim, cornice, or crag `color` in #RRGGBB hex (default: preset palette)")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "carved timber balcony, door, and column `color` in #RRGGBB hex (default: preset palette)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "courtyard, moss, bell, and finial accent `color` in #RRGGBB hex (default: preset palette)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh monastery takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh monastery needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "abbey", "tibetan", "zen", "meteora", "ruined":
		default:
			return clikit.Usagef("-preset must be abbey, tibetan, zen, meteora, or ruined, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(wallHeight) || math.IsInf(wallHeight, 0) || wallHeight <= 0 {
			return clikit.Usagef("-wall-height must be finite and > 0, got %v", wallHeight)
		}
		if math.IsNaN(towerHeight) || math.IsInf(towerHeight, 0) || towerHeight <= 0 {
			return clikit.Usagef("-tower-height must be finite and > 0, got %v", towerHeight)
		}
		if bays < 2 || bays > 10 {
			return clikit.Usagef("-bays must be in [2, 10], got %d", bays)
		}
		if math.IsNaN(roofPitch) || math.IsInf(roofPitch, 0) || roofPitch < 10 || roofPitch > 60 {
			return clikit.Usagef("-roof-pitch must be in [10, 60], got %v", roofPitch)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshobservatory.MeshMonasteryOptions{
			Preset:      preset,
			Width:       width,
			Depth:       depth,
			WallHeight:  wallHeight,
			TowerHeight: towerHeight,
			Bays:        bays,
			RoofPitch:   roofPitch,
			Segments:    segments,
			Seed:        seed,
			WallColor:   wallColor,
			RoofColor:   roofColor,
			TrimColor:   trimColor,
			WoodColor:   woodColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshobservatory.WriteMeshMonasteryGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmnsResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshmonastery"},
			MeshMonasteryReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2f, depth=%.2f, wallHeight=%.2f, towerHeight=%.2f, bays=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.WallHeight, rep.TowerHeight, rep.Bays, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
