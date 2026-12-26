package meshro

import (
	"cmp"
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// MeshrockTypes are the types of kiln gen mesh rock that MeshrockCommand builds. The first three are the engine's boulder, cliff and crystal, whose names the types of cmdr.RockCommand have.
var MeshrockTypes = []string{"smooth-boulder", "layered-cliff", "crystal-cluster", "stalagmite", "lowpoly"}

// mrckStyles are the engine's names of the types that have another.
var mrckStyles = map[string]string{"smooth-boulder": "boulder", "layered-cliff": "cliff", "crystal-cluster": "crystal"}

// MeshrockCommand is the builder of MeshrockTypes: plain rocks sized by a radius, with an optional moss tint.
var MeshrockCommand = &clikit.Command{
	Name:    "meshrock",
	Summary: "Generate smooth boulders, layered cliffs, crystal clusters, stalagmites and low-poly rocks",
	Define:  mrckDefine,
}

type mrckResult struct {
	clikit.Result
	Type string `json:"type"`
	File string `json:"file"`
	authormeshrocket.MeshRockReport
}

func mrckDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshRockOptions()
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
	fs.StringVar(&style, "type", MeshrockTypes[0], "rock `type`: "+strings.Join(MeshrockTypes, ", "))
	fs.Float64Var(&radius, "radius", defaults.Radius, "base scale `radius` in meters (> 0)")
	fs.Float64Var(&scaleY, "scale-y", defaults.ScaleY, "vertical aspect `ratio` (> 0)")
	fs.IntVar(&detail, "subdiv", defaults.Detail, "icosphere subdivision `level` (1..5)")
	fs.Float64Var(&roughness, "roughness-geo", defaults.Roughness, "surface displacement and angularity `strength` (0..1)")
	fs.BoolVar(&flatShade, "flat", defaults.FlatShade, "use flat per-triangle normals (defaults to true for lowpoly and crystal-cluster)")
	fs.Float64Var(&moss, "moss", defaults.Moss, "upward-facing moss `strength` baked into COLOR_0 (0..1)")
	fs.StringVar(&color, "base-color", defaults.Color, "base rock `color` in #RRGGBB hex")
	fs.StringVar(&mossColor, "moss-color", defaults.MossColor, "moss tint `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh rock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh rock needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !slices.Contains(MeshrockTypes, style) {
			return clikit.Usagef("-type must be one of %s, got %q", strings.Join(MeshrockTypes, ", "), style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(scaleY) || math.IsInf(scaleY, 0) || scaleY <= 0 {
			return clikit.Usagef("-scale-y must be finite and > 0, got %v", scaleY)
		}
		if detail < 1 || detail > 5 {
			return clikit.Usagef("-subdiv must be in [1, 5], got %d", detail)
		}
		if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
			return clikit.Usagef("-roughness-geo must be in [0, 1], got %v", roughness)
		}
		if math.IsNaN(moss) || math.IsInf(moss, 0) || moss < 0 || moss > 1 {
			return clikit.Usagef("-moss must be in [0, 1], got %v", moss)
		}

		flatSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "flat" {
				flatSet = true
			}
		})

		opts := authormeshrocket.MeshRockOptions{
			Style:        cmp.Or(mrckStyles[style], style),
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

		rep, err := authormeshrocket.WriteMeshRockGLB(outPath, opts)
		if err != nil {
			return err
		}

		rep.Style = style
		doc := mrckResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshrock"},
			Type:           style,
			File:           rep.Output,
			MeshRockReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (type=%s, radius=%g, detail=%d, flat=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Radius, rep.Detail, rep.FlatShade, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
