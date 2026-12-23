package meshda

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshdamCommand = &clikit.Command{
	Name:    "meshdam",
	Summary: "Generate procedural hydroelectric arch, gravity spillway, stone weir, timber crib, and sci-fi hydro-barrier dam GLBs",
	Define:  mdamDefine,
}

type mdamResult struct {
	clikit.Result
	authormeshdam.MeshDamReport
}

func mdamDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshDamOptions()
	var (
		outPath       string
		preset        string
		width         float64
		height        float64
		thickness     float64
		curvature     float64
		spillways     int
		waterLevel    float64
		segments      int
		seed          int64
		concreteColor string
		steelColor    string
		waterColor    string
		foamColor     string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "dam `preset`: arch, gravity, weir, timber, or scifi")
	fs.Float64Var(&width, "width", defaults.Width, "dam span `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "dam wall `height` in meters (> 0)")
	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "dam crest/wall `thickness` in meters (> 0)")
	fs.Float64Var(&curvature, "curvature", defaults.Curvature, "horizontal arch bow `ratio` (0..1)")
	fs.IntVar(&spillways, "spillways", defaults.Spillways, "number of spillway chutes or sluice `bays` (1..12)")
	fs.Float64Var(&waterLevel, "water-level", defaults.WaterLevel, "normalized reservoir `level` relative to dam height (0.10..0.98)")
	fs.IntVar(&segments, "segments", defaults.Segments, "span/curve tessellation `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.StringVar(&concreteColor, "concrete-color", defaults.ConcreteColor, "dam wall concrete/stone/timber `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&steelColor, "steel-color", defaults.SteelColor, "sluice gate, railing, and hardware `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&waterColor, "water-color", defaults.WaterColor, "reservoir and spillway water `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&foamColor, "foam-color", defaults.FoamColor, "aerated foam or sci-fi emissive accent `color` in #RRGGBB hex (default depends on preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dam takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dam needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "arch", "gravity", "weir", "timber", "scifi":
		default:
			return clikit.Usagef("-preset must be arch, gravity, weir, timber, or scifi, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clikit.Usagef("-thickness must be finite and > 0, got %v", thickness)
		}
		if math.IsNaN(curvature) || math.IsInf(curvature, 0) || curvature < 0 || curvature > 1 {
			return clikit.Usagef("-curvature must be in [0, 1], got %v", curvature)
		}
		if spillways < 1 || spillways > 12 {
			return clikit.Usagef("-spillways must be in [1, 12], got %d", spillways)
		}
		if math.IsNaN(waterLevel) || math.IsInf(waterLevel, 0) || waterLevel < 0.10 || waterLevel > 0.98 {
			return clikit.Usagef("-water-level must be in [0.10, 0.98], got %v", waterLevel)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshdam.MeshDamOptions{
			Preset:        preset,
			Width:         width,
			Height:        height,
			Thickness:     thickness,
			Curvature:     curvature,
			Spillways:     spillways,
			WaterLevel:    waterLevel,
			Segments:      segments,
			Seed:          seed,
			ConcreteColor: concreteColor,
			SteelColor:    steelColor,
			WaterColor:    waterColor,
			FoamColor:     foamColor,
		}

		rep, err := authormeshdam.WriteDamGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdamResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshdam"},
			MeshDamReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.1fx%.1fx%.1fm, spillways=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Height, rep.Thickness, rep.Spillways,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
