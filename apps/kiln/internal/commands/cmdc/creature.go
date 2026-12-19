package cmdc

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// creatureCommand generates procedural stylized game monsters and creatures.
var CreatureCommand = &clikit.Command{
	Name:    "creature",
	Summary: "Generate procedural stylized game monsters and creature base meshes",
	Define:  defineCreature,
}

type creatureResult struct {
	clikit.Result
	Type        string                     `json:"type"`
	Palette     string                     `json:"palette"`
	Scale       float64                    `json:"scale"`
	Spikiness   float64                    `json:"spikiness"`
	Seed        int64                      `json:"seed"`
	File        string                     `json:"file"`
	Bytes       int                        `json:"bytes"`
	Meshes      int                        `json:"meshes"`
	Materials   []string                   `json:"materials"`
	Vertices    int                        `json:"vertices"`
	Triangles   int                        `json:"triangles"`
	Bounds      *scenecore4.Box            `json:"bounds"`
	HasTangents bool                       `json:"hasTangents"`
	Hitboxes    []sceneprop.CreatureHitbox `json:"hitboxes"`
	Sockets     []sceneprop.CreatureSocket `json:"sockets"`
}

func defineCreature(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		creatureType string
		palette      string
		scale        float64
		spikiness    float64
		seed         int64
		out          string
		asJSON       bool
	)
	fs.StringVar(&creatureType, "type", sceneprop.DefaultCreatureType, "creature `archetype`: quadruped, spider, slime, golem, wyvern, mimic, skeleton-minion, or floating-eye")
	fs.StringVar(&palette, "palette", sceneprop.DefaultCreaturePalette, "elemental color `palette`: forest, fire, ice, shadow, poison, arcane, or bone")
	fs.Float64Var(&scale, "scale", sceneprop.DefaultCreatureScale, "uniform scale `factor` applied to the creature")
	fs.Float64Var(&spikiness, "spikiness", sceneprop.DefaultCreatureSpikiness, "spikiness `level` in [0, 1] controlling horns, dorsal spikes, and armored plates")
	fs.Int64Var(&seed, "seed", sceneprop.DefaultCreatureSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("creature takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("creature needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		spec := sceneprop.CreatureSpec{
			Type:      creatureType,
			Palette:   palette,
			Scale:     scale,
			Spikiness: spikiness,
			Seed:      seed,
		}
		builtScene, stats, err := sceneprop.BuildCreature(spec)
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
		doc := creatureResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "creature",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Palette:     stats.Palette,
			Scale:       stats.Scale,
			Spikiness:   stats.Spikiness,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasTangents: stats.HasTangents,
			Hitboxes:    stats.Hitboxes,
			Sockets:     stats.Sockets,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated creature %s (%s, scale %.2f, spikiness %.2f, seed %d, %d tris, materials: %s, %d hitboxes, %d sockets) -> %s (%d bytes)\n",
				stats.Type, stats.Palette, stats.Scale, stats.Spikiness, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), len(stats.Hitboxes), len(stats.Sockets), out, len(glbBytes))
		})
	}
}
