package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshbenchCommand = &command{
	name:    "meshbench",
	summary: "Generate procedural park, tavern, stone, picnic, and modern bench GLBs",
	define:  mbncDefine,
}

type mbncResult struct {
	result
	author.MeshBenchReport
}

func mbncDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshBenchOptions()
	var (
		outPath    string
		style      string
		length     float64
		seatHeight float64
		backrest   bool
		armrests   bool
		slats      int
		woodColor  string
		frameColor string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "bench `style`: park, tavern, stone, picnic, or modern")
	fs.Float64Var(&length, "length", defaults.Length, "overall bench `length` in meters (0.6..6.0)")
	fs.Float64Var(&seatHeight, "seat-height", defaults.SeatHeight, "seat `height` in meters (0.25..0.85)")
	fs.BoolVar(&backrest, "backrest", true, "include backrest (defaults to true for park, false for other styles unless set)")
	fs.BoolVar(&armrests, "armrests", true, "include armrests or carved side volutes (defaults to true for park, false for other styles unless set)")
	fs.IntVar(&slats, "slats", defaults.Slats, "number of wooden `slats` on seat and backrest (1..12)")
	fs.StringVar(&woodColor, "wood-color", "", "seat/plank base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&frameColor, "frame-color", "", "frame/pedestal base `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for organic plank and stone variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshbench takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshbench needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "park", "tavern", "stone", "picnic", "modern":
		default:
			return usagef("-style must be park, tavern, stone, picnic, or modern, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0.6 || length > 6.0 {
			return usagef("-length must be in [0.6, 6.0], got %v", length)
		}
		if math.IsNaN(seatHeight) || math.IsInf(seatHeight, 0) || seatHeight < 0.25 || seatHeight > 0.85 {
			return usagef("-seat-height must be in [0.25, 0.85], got %v", seatHeight)
		}
		if slats < 1 || slats > 12 {
			return usagef("-slats must be in [1, 12], got %d", slats)
		}

		var backrestSet, armrestsSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "backrest":
				backrestSet = true
			case "armrests":
				armrestsSet = true
			}
		})

		opts := author.MeshBenchOptions{
			Style:      style,
			Length:     length,
			SeatHeight: seatHeight,
			Slats:      slats,
			WoodColor:  woodColor,
			FrameColor: frameColor,
			Seed:       seed,
		}
		if backrestSet {
			b := backrest
			opts.Backrest = &b
		}
		if armrestsSet {
			ar := armrests
			opts.Armrests = &ar
		}

		rep, err := author.WriteMeshBenchGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbncResult{
			result:          result{Version: jsonVersion, Command: "meshbench"},
			MeshBenchReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, length=%.2fm, seat=%.2fm, backrest=%t, armrests=%t, slats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.SeatHeight, rep.Backrest, rep.Armrests, rep.Slats, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
