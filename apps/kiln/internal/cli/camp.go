package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// campCommand generates ground-aligned procedural RPG & survival campsite, outpost, and field props.
var campCommand = &command{
	name:    "camp",
	summary: "Generate procedural RPG & survival campsite, outpost, and field props across medieval, frontier, military, and nomad styles",
	define:  defineCamp,
}

type campResult struct {
	result
	Piece       string             `json:"piece"`
	Style       string             `json:"style"`
	Scale       float64            `json:"scale"`
	Lit         bool               `json:"lit"`
	Seed        int64              `json:"seed"`
	File        string             `json:"file"`
	Bytes       int                `json:"bytes"`
	Meshes      int                `json:"meshes"`
	Materials   []string           `json:"materials"`
	Sockets     []scene.CampSocket `json:"sockets,omitempty"`
	Vertices    int                `json:"vertices"`
	Triangles   int                `json:"triangles"`
	Bounds      *scene.Box         `json:"bounds"`
	HasTangents bool               `json:"hasTangents"`
}

func defineCamp(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		piece  string
		style  string
		scale  float64
		lit    bool
		seed   int64
		out    string
		asJSON bool
	)
	fs.StringVar(&piece, "piece", scene.DefaultCampPiece, "campsite `piece`: tent, campfire, cooking-pot, bedroll, woodpile, watchtower, barricade, well, or campsite")
	fs.StringVar(&style, "style", scene.DefaultCampStyle, "visual `style`: medieval, frontier, military, or nomad")
	fs.Float64Var(&scale, "scale", scene.DefaultCampScale, "uniform scale `factor` applied to the campsite prop")
	fs.BoolVar(&lit, "lit", scene.DefaultCampLit, "enable glowing emissive campfire and ember beds")
	fs.Int64Var(&seed, "seed", scene.DefaultCampSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("camp takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("camp needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		litVal := lit
		spec := scene.CampSpec{
			Piece: piece,
			Style: style,
			Scale: scale,
			Lit:   &litVal,
			Seed:  seed,
		}
		builtScene, stats, err := scene.BuildCamp(spec)
		if err != nil {
			return usagef("%v", err)
		}
		glbBytes, report, err := scene.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glbBytes); err != nil {
			return err
		}

		bounds := stats.Bounds
		doc := campResult{
			result: result{
				Version:     jsonVersion,
				Command:     "camp",
				Diagnostics: []diag.Diagnostic{},
			},
			Piece:       stats.Piece,
			Style:       stats.Style,
			Scale:       stats.Scale,
			Lit:         stats.Lit,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Sockets:     stats.Sockets,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasTangents: stats.HasTangents,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated camp %s (%s, scale %.2f, lit %t, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Piece, stats.Style, stats.Scale, stats.Lit, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
