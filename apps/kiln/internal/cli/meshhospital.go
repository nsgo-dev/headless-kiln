package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshhospitalCommand = &command{
	name:    "meshhospital",
	summary: "Generate procedural hospital and medical facility civic building GLBs (modern, historic, field, asylum, scifi)",
	define:  mhspDefine,
}

type mhspResult struct {
	result
	author.MeshHospitalReport
}

func mhspDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshHospitalOptions()
	var (
		outPath    string
		preset     string
		width      float64
		depth      float64
		height     float64
		stories    int
		helipad    bool
		canopy     bool
		segments   int
		seed       int64
		wallColor  string
		glassColor string
		crossColor string
		roofColor  string
		lightColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "hospital `preset`: modern, historic, field, asylum, or scifi")
	fs.Float64Var(&width, "width", defaults.Width, "building `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "building `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "main building `height` in meters (> 0)")
	fs.IntVar(&stories, "stories", defaults.Stories, "number of building `stories` (1..12)")
	fs.BoolVar(&helipad, "helipad", defaults.Helipad, "include rooftop helipad or med-drone landing pad")
	fs.BoolVar(&canopy, "canopy", defaults.Canopy, "include ER ambulance canopy, entrance portico, or triage awning")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and curve `segments` (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for roof and facade variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "wall facade `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "window and atrium glass `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&crossColor, "cross-color", defaults.CrossColor, "medical cross emblem `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof, trim, and HVAC steel `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive canopy light and beacon `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshhospital takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshhospital needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "modern", "historic", "field", "asylum", "scifi":
		default:
			return usagef("-preset must be modern, historic, field, asylum, or scifi, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if stories < 1 || stories > 12 {
			return usagef("-stories must be in [1, 12], got %d", stories)
		}
		if segments < 8 || segments > 48 {
			return usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := author.MeshHospitalOptions{
			Preset:     preset,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Stories:    stories,
			Helipad:    helipad,
			Canopy:     canopy,
			Segments:   segments,
			Seed:       seed,
			WallColor:  wallColor,
			GlassColor: glassColor,
			CrossColor: crossColor,
			RoofColor:  roofColor,
			LightColor: lightColor,
		}

		rep, err := author.WriteMeshHospitalGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhspResult{
			result:             result{Version: jsonVersion, Command: "meshhospital"},
			MeshHospitalReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, size=%.1fx%.1fx%.1f, stories=%d, helipad=%t, canopy=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Stories, rep.Helipad, rep.Canopy, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
