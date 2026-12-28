package cmdd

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

// dockCommand generates procedural waterfront piers, wooden docks, lighthouses,
// articulated harbor cranes, buoys, and seawall bollard rows aligned to waterline Y = 0.
var DockCommand = &clikit.Command{
	Name:    "dock",
	Summary: "Generate procedural waterline-aligned piers, docks, lighthouses, harbor cranes, buoys and seawall bollards",
	Define:  defineDock,
}

type dockResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Theme       string         `json:"theme"`
	Length      float64        `json:"length"`
	Width       float64        `json:"width"`
	DeckHeight  float64        `json:"deckHeight"`
	WaterDepth  float64        `json:"waterDepth"`
	Scale       float64        `json:"scale"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Nodes       []string       `json:"nodes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

func defineDock(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		dockType   string
		theme      string
		length     float64
		width      float64
		deckHeight float64
		waterDepth float64
		scale      float64
		seed       int64
		out        string
		asJSON     bool
	)
	fs.StringVar(&dockType, "type", sceneobject.DefaultDockType, "waterfront asset `type`: "+strings.Join(sceneobject.DockTypes(), ", ")+"; kiln gen mesh lighthouse makes a standalone parametric lighthouse tower; kiln gen mesh pier makes one pier, dock or quay with its own controls; kiln gen kit marina makes a boathouse among fishing-harbor props and kiln gen kit boathouse a rowing club house")
	fs.StringVar(&theme, "theme", sceneobject.DefaultDockTheme, "material `theme`: "+strings.Join(sceneobject.DockThemes(), ", "))
	fs.Float64Var(&length, "length", sceneobject.DefaultDockLength, "structure length along Z (or tower/boom reference) in `metres`")
	fs.Float64Var(&width, "width", sceneobject.DefaultDockWidth, "structure width along X (or base diameter reference) in `metres`")
	fs.Float64Var(&deckHeight, "deck-height", sceneobject.DefaultDockDeckHeight, "deck elevation above waterline Y=0 in `metres`")
	fs.Float64Var(&waterDepth, "water-depth", sceneobject.DefaultDockWaterDepth, "piling/foundation submersion depth below waterline Y=0 in `metres`")
	fs.Float64Var(&scale, "scale", sceneobject.DefaultDockScale, "uniform scale `factor` applied to the generated asset")
	fs.Int64Var(&seed, "seed", sceneobject.DefaultDockSeed, "deterministic RNG `seed` for plank and prop variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("dock takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("dock needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := sceneobject.DockSpec{
			Type:       dockType,
			Theme:      theme,
			Length:     length,
			Width:      width,
			DeckHeight: deckHeight,
			WaterDepth: waterDepth,
			Scale:      scale,
			Seed:       seed,
		}
		builtScene, stats, err := sceneobject.BuildDock(spec)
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

		doc := dockResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "dock",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Theme:       stats.Theme,
			Length:      stats.Length,
			Width:       stats.Width,
			DeckHeight:  stats.DeckHeight,
			WaterDepth:  stats.WaterDepth,
			Scale:       stats.Scale,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Nodes:       stats.Nodes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      stats.Bounds,
			HasTangents: stats.HasTangents,
			HasEmissive: stats.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated dock %s [%s] (deck +%.2fm, depth -%.2fm, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Theme, stats.DeckHeight, stats.WaterDepth, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
