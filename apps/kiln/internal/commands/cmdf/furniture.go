package cmdf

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// furnitureCommand generates ground-aligned procedural game interior furniture pieces.
var FurnitureCommand = &clikit.Command{
	Name:    "furniture",
	Summary: "Generate procedural game interior furniture pieces across medieval, modern, scifi, and tavern styles",
	Define:  defineFurniture,
}

type furnitureResult struct {
	clikit.Result
	Piece       string          `json:"piece"`
	Style       string          `json:"style"`
	Scale       float64         `json:"scale"`
	Seed        int64           `json:"seed"`
	File        string          `json:"file"`
	Bytes       int             `json:"bytes"`
	Meshes      int             `json:"meshes"`
	Materials   []string        `json:"materials"`
	Vertices    int             `json:"vertices"`
	Triangles   int             `json:"triangles"`
	Bounds      *scenecore4.Box `json:"bounds"`
	HasTangents bool            `json:"hasTangents"`
}

func defineFurniture(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		piece  string
		style  string
		scale  float64
		seed   int64
		out    string
		asJSON bool
	)
	fs.StringVar(&piece, "piece", sceneobject.DefaultFurniturePiece, "furniture `piece`: table, chair, bed, bookshelf, desk, cabinet, couch, lamp, or rug; pieces of one -style match, and kiln gen mesh table, chair, bed, bookshelf, desk, cabinet and sofa are the full version of each but lamp and rug")
	fs.StringVar(&style, "style", sceneobject.DefaultFurnitureStyle, "visual `style`: medieval, modern, scifi, or tavern")
	fs.Float64Var(&scale, "scale", sceneobject.DefaultFurnitureScale, "uniform scale `factor` applied to the furniture piece")
	fs.Int64Var(&seed, "seed", sceneobject.DefaultFurnitureSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("furniture takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("furniture needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := sceneobject.FurnitureSpec{
			Piece: piece,
			Style: style,
			Scale: scale,
			Seed:  seed,
		}
		builtScene, stats, err := sceneobject.BuildFurniture(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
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
		doc := furnitureResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "furniture",
				Diagnostics: []diag.Diagnostic{},
			},
			Piece:       stats.Piece,
			Style:       stats.Style,
			Scale:       stats.Scale,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated furniture %s (%s, scale %.2f, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Piece, stats.Style, stats.Scale, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
