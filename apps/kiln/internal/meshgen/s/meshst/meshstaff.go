package meshst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshstaffCommand = &clikit.Command{
	Name:    "meshstaff",
	Summary: "Generate a procedural RPG caster staff or scepter GLB with grip-centered origin and emissive crystal focus",
	Define:  mstfDefine,
}

type mstfResult struct {
	clikit.Result
	authormeshtelevision.MeshStaffReport
}

func mstfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshStaffOptions()
	var (
		outPath    string
		style      string
		length     float64
		glow       bool
		shaftColor string
		metalColor string
		gemColor   string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "staff archetype: arcane, druid, cleric, crescent, or scepter")
	fs.Float64Var(&length, "length", defaults.Length, "total staff length in `metres` (0 uses style default: 1.75m, or 0.65m for scepter)")
	fs.BoolVar(&glow, "glow", defaults.Glow, "illuminate the crystal/orb focus material with emissive output")
	fs.StringVar(&shaftColor, "shaft-color", "", "optional sRGB `#RRGGBB` override for the shaft material")
	fs.StringVar(&metalColor, "metal-color", "", "optional sRGB `#RRGGBB` override for metallic hardware and prongs")
	fs.StringVar(&gemColor, "gem-color", "", "optional sRGB `#RRGGBB` override for the crystal/orb focus")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for organic gnarl and crystal facet variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh staff takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh staff needs -o <output.glb>")
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}

		opts := authormeshtelevision.MeshStaffOptions{
			Style:      authormeshtelevision.MeshStaffStyle(strings.TrimSpace(style)),
			Length:     length,
			Glow:       glow,
			ShaftColor: strings.TrimSpace(shaftColor),
			MetalColor: strings.TrimSpace(metalColor),
			GemColor:   strings.TrimSpace(gemColor),
			Seed:       seed,
		}

		rep, err := authormeshtelevision.WriteMeshStaffGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstfResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshstaff"},
			MeshStaffReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, len=%.3gm, glow=%v, %d meshes, %d verts, %d tris, y=[%.3g..%.3g])\n",
				rep.Output, rep.Style, rep.Length, rep.Glow,
				rep.Meshes, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
