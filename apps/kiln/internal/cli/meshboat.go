package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshboatCommand = &command{
	name:    "meshboat",
	summary: "Generate a procedural wooden rowboat, canoe, Viking longboat, survival raft, or fishing skiff GLB",
	define:  mbatDefine,
}

type mbatResult struct {
	result
	author.MeshBoatReport
}

func mbatDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshBoatOptions()
	var (
		outPath   string
		style     string
		length    float64
		beam      float64
		oars      bool
		sail      bool
		hullColor string
		trimColor string
		sailColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "watercraft style: rowboat, canoe, longboat, raft, or skiff")
	fs.Float64Var(&length, "length", defaults.Length, "overall boat length along Z in `metres` (> 0)")
	fs.Float64Var(&beam, "beam", defaults.Beam, "maximum hull width along X in `metres` (> 0)")
	fs.BoolVar(&oars, "oars", defaults.Oars, "add a pair of resting wooden oars or paddles")
	fs.BoolVar(&sail, "sail", defaults.Sail, "add mast, yardarm, and curved double-sided billowing sail (defaults true for longboat)")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "sRGB `#RRGGBB` hull timber colour")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "sRGB `#RRGGBB` gunwale, rib, and trim colour")
	fs.StringVar(&sailColor, "sail-color", defaults.SailColor, "sRGB `#RRGGBB` sail cloth and rope lashing colour")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for organic plank and log variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshboat needs -o <output.glb>")
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(beam) || math.IsInf(beam, 0) || beam <= 0 {
			return usagef("-beam must be finite and > 0, got %v", beam)
		}

		sailExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "sail" {
				sailExplicit = true
			}
		})
		normStyle := strings.ToLower(strings.TrimSpace(style))
		if normStyle == "" {
			normStyle = defaults.Style
		}
		resolvedSail := sail
		if !sailExplicit && normStyle == "longboat" {
			resolvedSail = true
		}

		opts := author.MeshBoatOptions{
			Style:     normStyle,
			Length:    length,
			Beam:      beam,
			Oars:      oars,
			Sail:      resolvedSail,
			HullColor: hullColor,
			TrimColor: trimColor,
			SailColor: sailColor,
			Seed:      seed,
		}

		rep, err := author.WriteMeshBoatGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbatResult{
			result:         result{Version: jsonVersion, Command: "meshboat"},
			MeshBoatReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s %.4gx%.4gm, oars=%t, sail=%t, %d verts, %d tris, mats=%s, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Length, rep.Beam, rep.Oars, rep.Sail,
				rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","), rep.MinY, rep.MaxY)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
