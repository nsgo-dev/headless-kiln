package meshy

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshyachtCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshyacht",
	Summary: "Generate procedural superyacht, sport cruiser, sailing sloop, classic mahogany runabout, catamaran, helipad superyacht, express cruiser, and explorer yacht GLBs",
	Define:  mychDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"helipad-superyacht", "superyacht"}, {"express", "express"}, {"explorer", "explorer"}},
	Command: mychbCommand,
})

type mychResult struct {
	clikit.Result
	authornormal.MeshYachtReport
}

func mychDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authornormal.DefaultMeshYachtOptions()
	var (
		outPath     string
		preset      string
		length      float64
		beam        float64
		height      float64
		decks       int
		mastHeight  float64
		sails       bool
		segments    int
		seed        int64
		hullColor   string
		deckColor   string
		glassColor  string
		trimColor   string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "yacht `style`: superyacht, sport, sailing, runabout, or catamaran; kiln gen mesh sailboat is the full version of sailing and kiln gen mesh catamaran of catamaran; kiln gen mesh speedboat makes a runabout with its number of engines to set, a racer and a patrol boat")
	fs.Float64Var(&length, "length", 0, "overall yacht `length` in meters (0 uses style default)")
	fs.Float64Var(&beam, "beam", 0, "hull `beam` width in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "hull and cabin `height` in meters (0 uses style default)")
	fs.IntVar(&decks, "decks", 0, "number of superstructure `decks` (1..5; 0 uses style default)")
	fs.Float64Var(&mastHeight, "mast-height", 0, "mast or radar tower `height` in meters (0 uses style default)")
	fs.BoolVar(&sails, "sails", false, "include billowing mainsail and jib sails (defaults true for sailing and catamaran)")
	fs.IntVar(&segments, "segments", defaults.Segments, "hull and curve `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.StringVar(&hullColor, "hull-color", "", "sculpted hull `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&deckColor, "deck-color", "", "teak or mahogany deck `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glassColor, "glass-color", "", "cabin window and windscreen `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", "", "chrome railing, mast, and hardware `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", "", "underwater light, pool, and accent `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh yacht takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh yacht needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "superyacht", "sport", "sailing", "runabout", "catamaran":
		default:
			return clikit.Usagef("-style must be superyacht, sport, sailing, runabout, or catamaran, got %q", preset)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["length"] && (math.IsNaN(length) || math.IsInf(length, 0) || length <= 0) {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if visited["beam"] && (math.IsNaN(beam) || math.IsInf(beam, 0) || beam <= 0) {
			return clikit.Usagef("-beam must be finite and > 0, got %v", beam)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if visited["decks"] && (decks < 1 || decks > 5) {
			return clikit.Usagef("-decks must be in [1, 5], got %d", decks)
		}
		if visited["mast-height"] && (math.IsNaN(mastHeight) || math.IsInf(mastHeight, 0) || mastHeight < 0) {
			return clikit.Usagef("-mast-height must be finite and >= 0, got %v", mastHeight)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authornormal.MeshYachtOptions{
			Preset:      preset,
			Length:      length,
			Beam:        beam,
			Height:      height,
			Decks:       decks,
			MastHeight:  mastHeight,
			Segments:    segments,
			Seed:        seed,
			HullColor:   hullColor,
			DeckColor:   deckColor,
			GlassColor:  glassColor,
			TrimColor:   trimColor,
			AccentColor: accentColor,
		}
		if visited["sails"] {
			v := sails
			opts.Sails = &v
		}

		rep, err := authornormal.WriteMeshYachtGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mychResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshyacht"},
			MeshYachtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, beam=%.2f, decks=%d, sails=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Beam, rep.Decks, rep.Sails, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
