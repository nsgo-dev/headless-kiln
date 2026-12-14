package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshrockCommand = &command{
	name:    "meshrock",
	summary: "Generate procedural boulders, cliff slabs, crystal clusters, stalagmites, and low-poly rock GLBs",
	define:  mrckDefine,
}

type mrckResult struct {
	result
	author.MeshRockReport
}

func mrckDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshRockOptions()
	var (
		outPath   string
		style     string
		radius    float64
		scaleY    float64
		detail    int
		roughness float64
		flatShade bool
		moss      float64
		color     string
		mossColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "rock `style`: boulder, cliff, crystal, stalagmite, or lowpoly")
	fs.Float64Var(&radius, "radius", defaults.Radius, "base scale `radius` in meters (> 0)")
	fs.Float64Var(&scaleY, "scale-y", defaults.ScaleY, "vertical aspect `ratio` (> 0)")
	fs.IntVar(&detail, "detail", defaults.Detail, "icosphere subdivision `level` (1..5)")
	fs.Float64Var(&roughness, "roughness", defaults.Roughness, "surface displacement and angularity `strength` (0..1)")
	fs.BoolVar(&flatShade, "flat", defaults.FlatShade, "use flat per-triangle normals (defaults to true for lowpoly and crystal)")
	fs.Float64Var(&moss, "moss", defaults.Moss, "upward-facing moss `strength` baked into COLOR_0 (0..1)")
	fs.StringVar(&color, "color", defaults.Color, "base rock `color` in #RRGGBB hex")
	fs.StringVar(&mossColor, "moss-color", defaults.MossColor, "moss tint `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshrock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshrock needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "boulder", "cliff", "crystal", "stalagmite", "lowpoly":
		default:
			return usagef("-style must be boulder, cliff, crystal, stalagmite, or lowpoly, got %q", style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(scaleY) || math.IsInf(scaleY, 0) || scaleY <= 0 {
			return usagef("-scale-y must be finite and > 0, got %v", scaleY)
		}
		if detail < 1 || detail > 5 {
			return usagef("-detail must be in [1, 5], got %d", detail)
		}
		if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
			return usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if math.IsNaN(moss) || math.IsInf(moss, 0) || moss < 0 || moss > 1 {
			return usagef("-moss must be in [0, 1], got %v", moss)
		}

		flatSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "flat" {
				flatSet = true
			}
		})

		opts := author.MeshRockOptions{
			Style:        style,
			Radius:       radius,
			ScaleY:       scaleY,
			Detail:       detail,
			Roughness:    roughness,
			FlatShade:    flatShade,
			FlatShadeSet: flatSet,
			Moss:         moss,
			Color:        color,
			MossColor:    mossColor,
			Count:        defaults.Count,
			Seed:         seed,
		}

		rep, err := author.WriteMeshRockGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrckResult{
			result:         result{Version: jsonVersion, Command: "meshrock"},
			MeshRockReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, radius=%g, detail=%d, flat=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Radius, rep.Detail, rep.FlatShade, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
