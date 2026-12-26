package cmda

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
)

// arenaCommand generates a procedural boss-fight or symmetric PvP combat arena GLB
// with socket empty nodes (spawns, boss, pickups) and optional ready-to-render .scene.yaml.
var ArenaCommand = &clikit.Command{
	Name:    "arena",
	Summary: "Generate a procedural boss-fight or symmetric PvP combat arena (.glb + gameplay sockets + optional .scene.yaml)",
	Define:  defineArena,
}

type arenaResult struct {
	clikit.Result
	Type           string                      `json:"type"`
	Radius         float64                     `json:"radius"`
	Cover          float64                     `json:"cover"`
	Seed           int64                       `json:"seed"`
	PlayableRadius float64                     `json:"playableRadius"`
	File           string                      `json:"file"`
	SceneFile      string                      `json:"sceneFile,omitempty"`
	Bytes          int                         `json:"bytes"`
	Meshes         int                         `json:"meshes"`
	Nodes          int                         `json:"nodes"`
	Materials      []string                    `json:"materials"`
	Spawns         []scenebiome.ArenaSpawn     `json:"spawns"`
	BossPosition   [3]float64                  `json:"bossPosition"`
	PickupPads     []scenebiome.ArenaPickupPad `json:"pickupPads"`
	CoverPositions []scenebiome.ArenaCover     `json:"coverPositions"`
	Sockets        []scenebiome.ArenaSocket    `json:"sockets"`
	Vertices       int                         `json:"vertices"`
	Triangles      int                         `json:"triangles"`
	Bounds         *scenecore4.Box             `json:"bounds"`
	HasUVs         bool                        `json:"hasUVs"`
	HasTangents    bool                        `json:"hasTangents"`
}

func defineArena(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		arenaType string
		radius    float64
		cover     float64
		spawns    int
		sceneOut  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&arenaType, "type", scenebiome.DefaultArenaType,
		fmt.Sprintf("arena `layout`: %s; kiln gen mesh arena makes empty stands around a floor, with their seating tiers, gates and colors to set", strings.Join(scenebiome.ArenaTypes(), ", ")))
	fs.Float64Var(&radius, "radius", scenebiome.DefaultArenaRadius,
		fmt.Sprintf("arena playable radius in `metres` (%.0f-%.0f)", scenebiome.MinArenaRadius, scenebiome.MaxArenaRadius))
	fs.Float64Var(&cover, "cover", scenebiome.DefaultArenaCover, "tactical cover density `0..1`")
	fs.IntVar(&spawns, "spawns", scenebiome.DefaultArenaSpawns,
		fmt.Sprintf("symmetric spawn point count `N` (%d-%d)", scenebiome.MinArenaSpawns, scenebiome.MaxArenaSpawns))
	fs.StringVar(&sceneOut, "scene", "", "optional ready-to-render `.scene.yaml` file with mood lighting and overview camera")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultArenaSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("arena takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("arena needs -o <arena.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		coverVal := cover
		spec := scenebiome.ArenaSpec{
			Type:   arenaType,
			Radius: radius,
			Cover:  &coverVal,
			Spawns: spawns,
			Seed:   seed,
		}
		builtScene, stats, err := scenebiome.BuildArena(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		glbBytes, report, err := scenebiome.ExportArenaGLB(builtScene, stats)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		if sceneOut != "" {
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			relGLB, err := filepath.Rel(filepath.Dir(sceneOut), out)
			if err != nil {
				relGLB = out
			}
			sceneBytes, err := scenebiome.BuildArenaSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := arenaResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "arena",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:           stats.Type,
			Radius:         stats.Radius,
			Cover:          stats.Cover,
			Seed:           stats.Seed,
			PlayableRadius: stats.PlayableRadius,
			File:           out,
			SceneFile:      sceneOut,
			Bytes:          len(glbBytes),
			Meshes:         report.Meshes,
			Nodes:          report.Nodes,
			Materials:      stats.Materials,
			Spawns:         stats.Spawns,
			BossPosition:   stats.BossPosition,
			PickupPads:     stats.PickupPads,
			CoverPositions: stats.CoverPositions,
			Sockets:        stats.Sockets,
			Vertices:       stats.Vertices,
			Triangles:      stats.Triangles,
			Bounds:         &bounds,
			HasUVs:         stats.HasUVs,
			HasTangents:    stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s arena (r=%.1fm, %d spawns, %d pickups, %d cover, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Radius, len(stats.Spawns), len(stats.PickupPads), len(stats.CoverPositions), stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
