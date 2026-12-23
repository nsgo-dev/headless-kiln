package meshcat

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcatwalkCommand = &clikit.Command{
	Name:    "meshcatwalk",
	Summary: "Generate procedural modular industrial and sci-fi catwalk GLBs (straight, junction, suspended, refinery, scifi)",
	Define:  mctwDefine,
}

type mctwResult struct {
	clikit.Result
	authormeshchest.MeshCatwalkReport
}

func mctwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchest.DefaultMeshCatwalkOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		deckHeight  float64
		railHeight  float64
		bays        int
		stairs      bool
		ladder      bool
		segments    int
		seed        int64
		steelColor  string
		grateColor  string
		railColor   string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "catwalk `preset`: straight, junction, suspended, refinery, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "catwalk span `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "walkway deck `width` in meters (> 0)")
	fs.Float64Var(&deckHeight, "deck-height", defaults.DeckHeight, "walkway deck `elevation` above ground in meters (> 0)")
	fs.Float64Var(&railHeight, "rail-height", defaults.RailHeight, "safety handrail `height` above deck in meters (> 0)")
	fs.IntVar(&bays, "bays", defaults.Bays, "number of structural span `bays` (1..16)")
	fs.BoolVar(&stairs, "stairs", defaults.Stairs, "add a descending steel access stair flight")
	fs.BoolVar(&ladder, "ladder", defaults.Ladder, "add a caged vertical steel access ladder")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial tube `segments` for handrails, rods, and beacons (6..32)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for hardware orientation variation")
	fs.StringVar(&steelColor, "steel-color", defaults.SteelColor, "structural steel I-beam and column `color` in #RRGGBB hex")
	fs.StringVar(&grateColor, "grate-color", defaults.GrateColor, "anti-slip grating deck `color` in #RRGGBB hex")
	fs.StringVar(&railColor, "rail-color", defaults.RailColor, "safety handrail, kickplate, and balustrade `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "emissive strip light and warning beacon `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh catwalk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh catwalk needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "straight", "junction", "suspended", "refinery", "scifi":
		default:
			return clikit.Usagef("-preset must be straight, junction, suspended, refinery, or scifi, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(deckHeight) || math.IsInf(deckHeight, 0) || deckHeight <= 0 {
			return clikit.Usagef("-deck-height must be finite and > 0, got %v", deckHeight)
		}
		if math.IsNaN(railHeight) || math.IsInf(railHeight, 0) || railHeight <= 0 {
			return clikit.Usagef("-rail-height must be finite and > 0, got %v", railHeight)
		}
		if bays < 1 || bays > 16 {
			return clikit.Usagef("-bays must be in [1, 16], got %d", bays)
		}
		if segments < 6 || segments > 32 {
			return clikit.Usagef("-segments must be in [6, 32], got %d", segments)
		}

		opts := authormeshchest.MeshCatwalkOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			DeckHeight:  deckHeight,
			RailHeight:  railHeight,
			Bays:        bays,
			Stairs:      stairs,
			Ladder:      ladder,
			Segments:    segments,
			Seed:        seed,
			SteelColor:  steelColor,
			GrateColor:  grateColor,
			RailColor:   railColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshchest.WriteMeshCatwalkGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mctwResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshcatwalk"},
			MeshCatwalkReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, deckHeight=%.2f, bays=%d, stairs=%t, ladder=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.DeckHeight, rep.Bays, rep.Stairs, rep.Ladder, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
