package meshcam

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcampfireCommand = &clikit.Command{
	Name:    "meshcampfire",
	Summary: "Generate procedural survival/RPG campfire, cookfire, brazier, bonfire, or stone firepit GLB props",
	Define:  mcmpDefine,
}

type mcmpResult struct {
	clikit.Result
	authormeshcatapult.MeshCampfireReport
}

func mcmpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCampfireOptions()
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
	fs.StringVar(&style, "style", defaults.Style, "campfire `style`: campfire, cookfire, brazier, bonfire, or firepit; kiln gen mesh brazier and kiln gen mesh bonfire are the full versions of brazier and bonfire; kiln gen mesh firepit is the full version of firepit")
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
			return clikit.Usagef("gen mesh campfire takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh campfire needs -o <output.glb>")
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < authormeshcatapult.MinMeshCampfireRadius || radius > authormeshcatapult.MaxMeshCampfireRadius {
			return clikit.Usagef("-radius must be finite and in [%g, %g], got %v", authormeshcatapult.MinMeshCampfireRadius, authormeshcatapult.MaxMeshCampfireRadius, radius)
		}
		if stones < authormeshcatapult.MinMeshCampfireStones || stones > authormeshcatapult.MaxMeshCampfireStones {
			return clikit.Usagef("-stones must be in [%d, %d], got %d", authormeshcatapult.MinMeshCampfireStones, authormeshcatapult.MaxMeshCampfireStones, stones)
		}
		if logs < authormeshcatapult.MinMeshCampfireLogs || logs > authormeshcatapult.MaxMeshCampfireLogs {
			return clikit.Usagef("-logs must be in [%d, %d], got %d", authormeshcatapult.MinMeshCampfireLogs, authormeshcatapult.MaxMeshCampfireLogs, logs)
		}

		opts := authormeshcatapult.MeshCampfireOptions{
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

		rep, err := authormeshcatapult.BuildMeshCampfireGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcmpResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshcampfire"},
			MeshCampfireReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, radius=%.3gm, stones=%d, logs=%d, lit=%v, %d verts, %d tris, mats=%s)\n",
				rep.Output, rep.Style, rep.Radius, rep.Stones, rep.Logs, rep.Lit,
				rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
