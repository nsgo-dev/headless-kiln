package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshcampfireCommand = &command{
	name:    "meshcampfire",
	summary: "Generate procedural survival/RPG campfire, cookfire, brazier, bonfire, or stone firepit GLB props",
	define:  mcmpDefine,
}

type mcmpResult struct {
	result
	author.MeshCampfireReport
}

func mcmpDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshCampfireOptions()
	var (
		outPath    string
		style      string
		radius     float64
		stones     int
		logs       int
		lit        bool
		stoneColor string
		woodColor  string
		emberColor string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "campfire `style`: campfire, cookfire, brazier, bonfire, or firepit")
	fs.Float64Var(&radius, "radius", defaults.Radius, "outer stone ring or fire bowl `radius` in metres ([0.15, 5.0])")
	fs.IntVar(&stones, "stones", defaults.Stones, "number of perimeter `stones` for stone-ring and ashlar styles (3..64)")
	fs.IntVar(&logs, "logs", defaults.Logs, "number of stacked firewood `logs` (0..32)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "emit glowing emissive coals and ember core (false for extinguished charcoal)")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "stone material sRGB `#RRGGBB` color")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "wood material sRGB `#RRGGBB` color")
	fs.StringVar(&emberColor, "ember-color", defaults.EmberColor, "glowing ember sRGB `#RRGGBB` color")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for organic stone and log placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("meshcampfire takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshcampfire needs -o <output.glb>")
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < author.MinMeshCampfireRadius || radius > author.MaxMeshCampfireRadius {
			return usagef("-radius must be finite and in [%g, %g], got %v", author.MinMeshCampfireRadius, author.MaxMeshCampfireRadius, radius)
		}
		if stones < author.MinMeshCampfireStones || stones > author.MaxMeshCampfireStones {
			return usagef("-stones must be in [%d, %d], got %d", author.MinMeshCampfireStones, author.MaxMeshCampfireStones, stones)
		}
		if logs < author.MinMeshCampfireLogs || logs > author.MaxMeshCampfireLogs {
			return usagef("-logs must be in [%d, %d], got %d", author.MinMeshCampfireLogs, author.MaxMeshCampfireLogs, logs)
		}

		opts := author.MeshCampfireOptions{
			Style:      style,
			Radius:     radius,
			Stones:     stones,
			Logs:       logs,
			Lit:        lit,
			StoneColor: stoneColor,
			WoodColor:  woodColor,
			EmberColor: emberColor,
			Seed:       seed,
		}

		rep, err := author.BuildMeshCampfireGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcmpResult{
			result:             result{Version: jsonVersion, Command: "meshcampfire"},
			MeshCampfireReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, radius=%.3gm, stones=%d, logs=%d, lit=%v, %d verts, %d tris, mats=%s)\n",
				rep.Output, rep.Style, rep.Radius, rep.Stones, rep.Logs, rep.Lit,
				rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
