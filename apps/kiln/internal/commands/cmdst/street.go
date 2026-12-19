package cmdst

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// streetCommand generates ground-aligned procedural urban street furniture and city props.
var StreetCommand = &clikit.Command{
	Name:    "street",
	Summary: "Generate procedural urban street furniture and city props across modern, vintage, cyberpunk, and industrial themes",
	Define:  defineStreet,
}

type streetResult struct {
	clikit.Result
	Piece       string          `json:"piece"`
	Theme       string          `json:"theme"`
	Lit         bool            `json:"lit"`
	Scale       float64         `json:"scale"`
	Seed        int64           `json:"seed"`
	File        string          `json:"file"`
	Bytes       int             `json:"bytes"`
	Meshes      int             `json:"meshes"`
	Materials   []string        `json:"materials"`
	Sockets     []string        `json:"sockets,omitempty"`
	Vertices    int             `json:"vertices"`
	Triangles   int             `json:"triangles"`
	Bounds      *scenecore4.Box `json:"bounds"`
	HasTangents bool            `json:"hasTangents"`
}

func defineStreet(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		piece  string
		theme  string
		lit    bool
		scale  float64
		seed   int64
		out    string
		asJSON bool
	)
	fs.StringVar(&piece, "piece", scenewaterbody.DefaultStreetPiece, "street `piece`: streetlight, traffic-light, fire-hydrant, bench, trash-bin, bus-stop, mailbox, bollard, vending-machine, or phone-booth")
	fs.StringVar(&theme, "theme", scenewaterbody.DefaultStreetTheme, "visual `theme`: modern, vintage, cyberpunk, or industrial")
	fs.BoolVar(&lit, "lit", scenewaterbody.DefaultStreetLit, "enable emissive lamps, screens, signals, and glowing collars")
	fs.Float64Var(&scale, "scale", scenewaterbody.DefaultStreetScale, "uniform scale `factor` applied to the street prop")
	fs.Int64Var(&seed, "seed", scenewaterbody.DefaultStreetSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("street takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("street needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := scenewaterbody.StreetSpec{
			Piece: piece,
			Theme: theme,
			Lit:   &lit,
			Scale: scale,
			Seed:  seed,
		}
		builtScene, stats, err := scenewaterbody.BuildStreet(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := scenewaterbody.ExportStreetGLB(builtScene, stats)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		bounds := stats.Bounds
		doc := streetResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "street",
				Diagnostics: []diag.Diagnostic{},
			},
			Piece:       stats.Piece,
			Theme:       stats.Theme,
			Lit:         stats.Lit,
			Scale:       stats.Scale,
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
			fmt.Fprintf(w, "generated street %s (%s, lit=%t, scale %.2f, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Piece, stats.Theme, stats.Lit, stats.Scale, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
