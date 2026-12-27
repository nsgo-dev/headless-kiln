package meshar

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MesharenaCommand = &clikit.Command{
	Name:    "mesharena",
	Summary: "Generate a procedural multi-material combat arena GLB (colosseum, bossring, tournament, pit, scifi)",
	Define:  marnDefine,
}

type marnResult struct {
	clikit.Result
	authorcrowd.MeshArenaReport
}

func marnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshArenaOptions()
	var (
		outPath     string
		style       string
		radius      float64
		tiers       int
		gates       int
		glow        bool
		floorColor  string
		wallColor   string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "arena `style`: colosseum, bossring, tournament, pit, or scifi; kiln gen kit arena makes arenas ready to play in, with spawn sockets, cover and an optional lit scene; kiln gen mesh colosseum is the full version of colosseum")
	fs.Float64Var(&radius, "radius", defaults.Radius, "inner combat floor radius in `metres` (> 0)")
	fs.IntVar(&tiers, "tiers", defaults.Tiers, "number of stepped spectator seating rows (2..10)")
	fs.IntVar(&gates, "gates", defaults.Gates, "number of arena entry archways around the perimeter (1..4)")
	fs.BoolVar(&glow, "lit", false, "enable emissive glow on neon rings and floodlights (defaults to true for scifi)")
	fs.StringVar(&floorColor, "floor-color", "", "optional combat floor sRGB `#RRGGBB` colour override")
	fs.StringVar(&wallColor, "wall-color", "", "optional bleachers/wall sRGB `#RRGGBB` colour override")
	fs.StringVar(&accentColor, "accent-color", "", "optional trim/canopy/grate/glow sRGB `#RRGGBB` colour override")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for bossring pillar breakage")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh arena takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh arena needs -o <output.glb>")
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if tiers < 2 || tiers > 10 {
			return clikit.Usagef("-tiers must be in [2, 10], got %d", tiers)
		}
		if gates < 1 || gates > 4 {
			return clikit.Usagef("-gates must be in [1, 4], got %d", gates)
		}

		var glowPtr *bool
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "lit" {
				v := glow
				glowPtr = &v
			}
		})

		opts := authorcrowd.MeshArenaOptions{
			Style:       authorcrowd.MeshArenaStyle(strings.TrimSpace(style)),
			Radius:      radius,
			Tiers:       tiers,
			Gates:       gates,
			Glow:        glowPtr,
			FloorColor:  floorColor,
			WallColor:   wallColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := authorcrowd.WriteMeshArenaGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := marnResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "mesharena"},
			MeshArenaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s arena, r=%.4gm, %d tiers, %d gates, glow=%t, %d mats, %d verts, %d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Radius, rep.Tiers, rep.Gates, rep.Glow,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
