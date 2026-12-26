package cmdb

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// bushCommand generates procedural game shrubs, berry bushes, fern clusters, climbing ivy walls,
// ceiling-anchored hanging vines, and fluted desert cacti with outward canopy normals and, on request,
// COLOR_0 wind + core-AO vertex weights.
var BushCommand = &clikit.Command{
	Name:    "bush",
	Summary: "Generate procedural game shrubs, berry bushes, ferns, ivy walls, hanging vines or desert cacti",
	Define:  defineBush,
}

type bushResult struct {
	clikit.Result
	File          string         `json:"file"`
	Bytes         int            `json:"bytes"`
	Meshes        int            `json:"meshes"`
	Materials     []string       `json:"materials"`
	Type          string         `json:"type"`
	Season        string         `json:"season"`
	Seed          int64          `json:"seed"`
	Width         float64        `json:"width"`
	Height        float64        `json:"height"`
	Density       float64        `json:"density"`
	Stems         int            `json:"stems,omitempty"`
	LeafCards     int            `json:"leafCards,omitempty"`
	Berries       int            `json:"berries,omitempty"`
	Vertices      int            `json:"vertices"`
	Triangles     int            `json:"triangles"`
	Bounds        scenecore4.Box `json:"bounds"`
	HasTangents   bool           `json:"hasTangents"`
	HasWindColors bool           `json:"hasWindColors"`
}

func defineBush(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		kind       string
		width      float64
		height     float64
		density    float64
		season     string
		seed       int64
		windColors bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&kind, "type", scenespline.BushTypeShrub, "species `type`: shrub, berry-bush, fern-cluster, ivy-wall, hanging-vine or desert-cactus")
	fs.Float64Var(&width, "width", 0, "target spread width in `metres` (0 uses type default)")
	fs.Float64Var(&height, "height", 0, "target height or vine drop in `metres` (0 uses type default)")
	fs.Float64Var(&density, "density", scenespline.DefaultBushDensity, fmt.Sprintf("foliage and stem density `multiplier` (%.1f-%.1f)", scenespline.MinBushDensity, scenespline.MaxBushDensity))
	fs.StringVar(&season, "season", scenespline.BushSeasonSummer, "foliage palette `season`: spring, summer, autumn or winter")
	fs.Int64Var(&seed, "seed", scenespline.DefaultBushSeed, "deterministic RNG `seed`")
	fs.BoolVar(&windColors, "wind-colors", false, "write wind weights into COLOR_0 (R=sway, G=tip flutter, B=cluster phase, A=core occlusion), which viewers multiply into the base color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("bush takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("bush needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := scenespline.BushSpec{
			Type:       kind,
			Width:      width,
			Height:     height,
			Density:    density,
			Season:     season,
			Seed:       seed,
			WindColors: windColors,
		}
		builtScene, stats, err := scenespline.BuildBush(spec)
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

		doc := bushResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "bush",
				Diagnostics: []diag.Diagnostic{},
			},
			File:          out,
			Bytes:         len(glbBytes),
			Meshes:        report.Meshes,
			Materials:     stats.Materials,
			Type:          stats.Type,
			Season:        stats.Season,
			Seed:          stats.Seed,
			Width:         stats.Width,
			Height:        stats.Height,
			Density:       stats.Density,
			Stems:         stats.Stems,
			LeafCards:     stats.LeafCards,
			Berries:       stats.Berries,
			Vertices:      stats.Vertices,
			Triangles:     stats.Triangles,
			Bounds:        stats.Bounds,
			HasTangents:   stats.HasTangents,
			HasWindColors: stats.HasWindColors,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s (%s, seed %d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.Season, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
