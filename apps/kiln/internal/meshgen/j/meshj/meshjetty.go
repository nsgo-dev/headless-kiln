package meshj

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshjettyCommand = &clikit.Command{
	Name:    "meshjetty",
	Summary: "Generate procedural coastal jetty and breakwater GLBs (breakwater, marsh, tetrapod, tropical, pontoon)",
	Define:  mjtyDefine,
}

type mjtyResult struct {
	clikit.Result
	authormeshlightmap.MeshJettyReport
}

func mjtyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshJettyOptions()
	var (
		outPath       string
		preset        string
		length        float64
		width         float64
		height        float64
		armorCount    int
		lanterns      int
		segments      int
		seed          int64
		stoneColor    string
		woodColor     string
		concreteColor string
		metalColor    string
		lightColor    string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "jetty `style`: breakwater, marsh, tetrapod, tropical, or pontoon; kiln gen mesh pier makes piers, docks and quays; kiln gen mesh seawall makes walls along the shore")
	fs.Float64Var(&length, "length", defaults.Length, "overall jetty `length` in meters (4..120)")
	fs.Float64Var(&width, "width", defaults.Width, "walkway deck `width` in meters (1..24)")
	fs.Float64Var(&height, "height", defaults.Height, "deck `height` above waterline/seabed in meters (0.5..12)")
	fs.IntVar(&armorCount, "armor-count", defaults.ArmorCount, "number of armor boulders, tetrapods, bents, or flotation drums (0..200)")
	fs.IntVar(&lanterns, "lanterns", defaults.Lanterns, "number of beacon, lantern, or power-pedestal light fixtures (0..40)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for pilings, boulders, tetrapods, and drums (6..32)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for rock, plank, and layout variation")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "granite riprap boulder and footing `color` in #RRGGBB hex")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "weathered timber, teak, and thatch `color` in #RRGGBB hex")
	fs.StringVar(&concreteColor, "concrete-color", defaults.ConcreteColor, "concrete mole, promenade, and tetrapod `color` in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "rusted iron and steel hardware `color` in #RRGGBB hex")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive beacon and resort lantern `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh jetty takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh jetty needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "breakwater", "marsh", "tetrapod", "tropical", "pontoon":
		default:
			return clikit.Usagef("-style must be breakwater, marsh, tetrapod, tropical, or pontoon, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 4.0 || length > 120.0 {
			return clikit.Usagef("-length must be in [4, 120], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 1.0 || width > 24.0 {
			return clikit.Usagef("-width must be in [1, 24], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.5 || height > 12.0 {
			return clikit.Usagef("-height must be in [0.5, 12], got %v", height)
		}
		if armorCount < 0 || armorCount > 200 {
			return clikit.Usagef("-armor-count must be in [0, 200], got %d", armorCount)
		}
		if lanterns < 0 || lanterns > 40 {
			return clikit.Usagef("-lanterns must be in [0, 40], got %d", lanterns)
		}
		if segments < 6 || segments > 32 {
			return clikit.Usagef("-segments must be in [6, 32], got %d", segments)
		}

		opts := authormeshlightmap.MeshJettyOptions{
			Preset:        preset,
			Length:        length,
			Width:         width,
			Height:        height,
			ArmorCount:    armorCount,
			Lanterns:      lanterns,
			Segments:      segments,
			Seed:          seed,
			StoneColor:    stoneColor,
			WoodColor:     woodColor,
			ConcreteColor: concreteColor,
			MetalColor:    metalColor,
			LightColor:    lightColor,
		}

		rep, err := authormeshlightmap.WriteMeshJettyGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mjtyResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshjetty"},
			MeshJettyReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, armor=%d, lanterns=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.ArmorCount, rep.Lanterns, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
