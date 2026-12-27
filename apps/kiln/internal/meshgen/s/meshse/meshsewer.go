package meshse

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsewerCommand = &clikit.Command{
	Name:    "meshsewer",
	Summary: "Generate procedural modular sewer tunnel and chamber GLBs (victorian, culvert, junction, industrial, catacomb)",
	Define:  mswrDefine,
}

type mswrResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshSewerReport
}

func mswrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshSewerOptions()
	var (
		outPath      string
		preset       string
		length       float64
		width        float64
		height       float64
		channelWidth float64
		waterLevel   float64
		grates       bool
		lamps        bool
		segments     int
		seed         int64
		wallColor    string
		walkwayColor string
		waterColor   string
		metalColor   string
		lightColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "sewer `style`: victorian, culvert, junction, industrial, or catacomb; kiln gen kit sewer makes separate corners, sluice gates, pipes, manhole shafts and a cistern, with an optional scene")
	fs.Float64Var(&length, "length", defaults.Length, "tunnel or chamber `length` along Z in meters (>= 1.5)")
	fs.Float64Var(&width, "width", defaults.Width, "interior `width` along X in meters (>= 1.8)")
	fs.Float64Var(&height, "height", defaults.Height, "interior crown `height` along Y in meters (>= 1.8)")
	fs.Float64Var(&channelWidth, "channel-width", defaults.ChannelWidth, "central drainage channel `width` in meters (>= 0, < 0.85*width)")
	fs.Float64Var(&waterLevel, "water-level", defaults.WaterLevel, "effluent water fill `ratio` in [0, 1] (0 omits water)")
	fs.BoolVar(&grates, "grates", defaults.Grates, "include barred iron grates, portcullis, and floor drainage grates")
	fs.BoolVar(&lamps, "lamps", defaults.Lamps, "include emissive cage lamps, fluorescent fixtures, or wall torches")
	fs.IntVar(&segments, "segments", defaults.Segments, "arch and pipe curve tessellation `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for masonry and prop variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "brick, concrete, or stone vault `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&walkwayColor, "walkway-color", defaults.WalkwayColor, "damp stone or grated walkway `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&waterColor, "water-color", defaults.WaterColor, "murky sewer water `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "rusted iron pipe, ladder, and grate `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive lamp or torch `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sewer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sewer needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "victorian", "culvert", "junction", "industrial", "catacomb":
		default:
			return clikit.Usagef("-style must be victorian, culvert, junction, industrial, or catacomb, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 1.5 {
			return clikit.Usagef("-length must be finite and >= 1.5, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 1.8 {
			return clikit.Usagef("-width must be finite and >= 1.8, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 1.8 {
			return clikit.Usagef("-height must be finite and >= 1.8, got %v", height)
		}
		if math.IsNaN(channelWidth) || math.IsInf(channelWidth, 0) || channelWidth < 0 || channelWidth >= width*0.85 {
			return clikit.Usagef("-channel-width must be finite, >= 0, and < 0.85*width (%.2f), got %v", width*0.85, channelWidth)
		}
		if math.IsNaN(waterLevel) || math.IsInf(waterLevel, 0) || waterLevel < 0 || waterLevel > 1 {
			return clikit.Usagef("-water-level must be finite and in [0, 1], got %v", waterLevel)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshshrinkwrap.MeshSewerOptions{
			Preset:       preset,
			Length:       length,
			Width:        width,
			Height:       height,
			ChannelWidth: channelWidth,
			WaterLevel:   waterLevel,
			Grates:       grates,
			Lamps:        lamps,
			Segments:     segments,
			Seed:         seed,
			WallColor:    wallColor,
			WalkwayColor: walkwayColor,
			WaterColor:   waterColor,
			MetalColor:   metalColor,
			LightColor:   lightColor,
		}

		rep, err := authormeshshrinkwrap.WriteMeshSewerGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mswrResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshsewer"},
			MeshSewerReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, water=%.2f, grates=%t, lamps=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.WaterLevel, rep.Grates, rep.Lamps, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
