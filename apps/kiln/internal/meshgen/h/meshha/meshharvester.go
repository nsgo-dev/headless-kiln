package meshha

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshharvesterCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshharvester",
	Summary: "Generate procedural grain combine, corn-head, forestry, desert spice crawler, sci-fi planetary, and wheeled or tracked combine harvester GLBs",
	Define:  mhrvDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"grain", "grain"}, {"corn-head", "corn"}, {"tracked", "tracked"}},
	Command: mcmbnCommand,
})

type mhrvResult struct {
	clikit.Result
	authormeshhydrant.MeshHarvesterReport
}

func mhrvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshHarvesterOptions()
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
	fs.StringVar(&preset, "style", defaults.Preset, "harvester `style`: combine, corn, forestry, spice, or scifi")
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
			return clikit.Usagef("gen mesh harvester takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh harvester needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "combine", "corn", "forestry", "spice", "scifi":
		default:
			return clikit.Usagef("-style must be combine, corn, forestry, spice, or scifi, got %q", preset)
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
		if math.IsNaN(headerWidth) || math.IsInf(headerWidth, 0) || headerWidth <= 0 {
			return clikit.Usagef("-header-width must be finite and > 0, got %v", headerWidth)
		}
		if math.IsNaN(augerAngle) || math.IsInf(augerAngle, 0) {
			return clikit.Usagef("-auger-angle must be finite, got %v", augerAngle)
		}
		if math.IsNaN(reelAngle) || math.IsInf(reelAngle, 0) {
			return clikit.Usagef("-reel-angle must be finite, got %v", reelAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshhydrant.MeshHarvesterOptions{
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

		rep, err := authormeshhydrant.WriteMeshHarvesterGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhrvResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshharvester"},
			MeshHarvesterReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, header=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.HeaderWidth, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
