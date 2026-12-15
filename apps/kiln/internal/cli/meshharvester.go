package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshharvesterCommand = &command{
	name:    "meshharvester",
	summary: "Generate procedural grain combine, corn-head, forestry, desert spice crawler, and sci-fi planetary harvester GLBs",
	define:  mhrvDefine,
}

type mhrvResult struct {
	result
	author.MeshHarvesterReport
}

func mhrvDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshHarvesterOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		headerWidth float64
		augerAngle  float64
		reelAngle   float64
		segments    int
		seed        int64
		paintColor  string
		headerColor string
		steelColor  string
		tireColor   string
		glassColor  string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "harvester `preset`: combine, corn, forestry, spice, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle body `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "chassis body `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall vehicle `height` in meters (> 0)")
	fs.Float64Var(&headerWidth, "header-width", defaults.HeaderWidth, "front header, intake scoop, or boom span `width` in meters (> 0)")
	fs.Float64Var(&augerAngle, "auger-angle", defaults.AugerAngle, "unloading auger or crane boom swing `angle` in degrees")
	fs.Float64Var(&reelAngle, "reel-angle", defaults.ReelAngle, "pickup reel or intake drum rotation `angle` in degrees")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial mesh `segments` for wheels, drums, and pipes (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for mechanical detail variation")
	fs.StringVar(&paintColor, "paint-color", defaults.PaintColor, "primary painted body and hopper `color` in #RRGGBB hex")
	fs.StringVar(&headerColor, "header-color", defaults.HeaderColor, "header, reel, and accent trim `color` in #RRGGBB hex")
	fs.StringVar(&steelColor, "steel-color", defaults.SteelColor, "cutter bar, auger chute, and hydraulic steel `color` in #RRGGBB hex")
	fs.StringVar(&tireColor, "tire-color", defaults.TireColor, "lugged rubber tire and crawler track `color` in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted operator cab glass `color` in #RRGGBB hex")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive work floodlight and amber beacon `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshharvester takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshharvester needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "combine", "corn", "forestry", "spice", "scifi":
		default:
			return usagef("-preset must be combine, corn, forestry, spice, or scifi, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(headerWidth) || math.IsInf(headerWidth, 0) || headerWidth <= 0 {
			return usagef("-header-width must be finite and > 0, got %v", headerWidth)
		}
		if math.IsNaN(augerAngle) || math.IsInf(augerAngle, 0) {
			return usagef("-auger-angle must be finite, got %v", augerAngle)
		}
		if math.IsNaN(reelAngle) || math.IsInf(reelAngle, 0) {
			return usagef("-reel-angle must be finite, got %v", reelAngle)
		}
		if segments < 8 || segments > 64 {
			return usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := author.MeshHarvesterOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			HeaderWidth: headerWidth,
			AugerAngle:  augerAngle,
			ReelAngle:   reelAngle,
			Segments:    segments,
			Seed:        seed,
			PaintColor:  paintColor,
			HeaderColor: headerColor,
			SteelColor:  steelColor,
			TireColor:   tireColor,
			GlassColor:  glassColor,
			LightColor:  lightColor,
		}

		rep, err := author.WriteMeshHarvesterGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhrvResult{
			result:              result{Version: jsonVersion, Command: "meshharvester"},
			MeshHarvesterReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, header=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.HeaderWidth, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
