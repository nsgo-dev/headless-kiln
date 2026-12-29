package cmdc

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// campCommand generates ground-aligned procedural RPG & survival campsite, outpost, and field props.
var CampCommand = &clikit.Command{
	Name:    "camp",
	Summary: "Generate procedural RPG & survival campsite, outpost, and field props across medieval, frontier, military, and nomad styles, with a fire's socket_flame as an empty node",
	Define:  defineCamp,
}

type campResult struct {
	clikit.Result
	Piece       string                   `json:"piece"`
	Style       string                   `json:"style"`
	Scale       float64                  `json:"scale"`
	Lit         bool                     `json:"lit"`
	Seed        int64                    `json:"seed"`
	File        string                   `json:"file"`
	Bytes       int                      `json:"bytes"`
	Meshes      int                      `json:"meshes"`
	Materials   []string                 `json:"materials"`
	Sockets     []sceneobject.CampSocket `json:"sockets,omitempty"`
	Vertices    int                      `json:"vertices"`
	Triangles   int                      `json:"triangles"`
	Bounds      *scenecore4.Box          `json:"bounds"`
	HasTangents bool                     `json:"hasTangents"`
}

func defineCamp(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		piece  string
		style  string
		scale  float64
		lit    bool
		seed   int64
		out    string
		asJSON bool
	)
	fs.StringVar(&piece, "piece", sceneobject.DefaultCampPiece, "campsite `piece`: tent, campfire, cooking-pot, bedroll, woodpile, watchtower, barricade, well, or campsite")
	fs.StringVar(&style, "style", sceneobject.DefaultCampStyle, "visual `style`: medieval, frontier, military, or nomad")
	fs.Float64Var(&scale, "scale", sceneobject.DefaultCampScale, "uniform scale `factor` applied to the campsite prop")
	fs.BoolVar(&lit, "lit", sceneobject.DefaultCampLit, "enable glowing emissive campfire and ember beds")
	fs.Int64Var(&seed, "seed", sceneobject.DefaultCampSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("camp takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("camp needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		litVal := lit
		spec := sceneobject.CampSpec{
			Piece: piece,
			Style: style,
			Scale: scale,
			Lit:   &litVal,
			Seed:  seed,
		}
		builtScene, stats, err := sceneobject.BuildCamp(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		specs := make([]authormeshislands.SocketSpec, 0, len(stats.Sockets))
		for _, s := range stats.Sockets {
			specs = append(specs, facingSocket(s.Name, s.Position, [3]float64{0, 0, 1}))
		}
		if glbBytes, _, err = authorcrowd.UpsertSockets(glbBytes, specs); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		bounds := stats.Bounds
		doc := campResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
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
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated camp %s (%s, scale %.2f, lit %t, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Piece, stats.Style, stats.Scale, stats.Lit, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
