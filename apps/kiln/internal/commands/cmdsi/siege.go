package cmdsi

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// siegeCommand generates procedural medieval/fantasy siege engines and war machines
// (catapult, trebuchet, battering ram, siege tower, ballista, mantlet shield, cannon battery)
// as game-ready GLB assets with an optional companion .scene.yaml.
var SiegeCommand = &clikit.Command{
	Name:    "siege",
	Summary: "Generate procedural medieval/fantasy siege engines and war machines",
	Define:  defineSiege,
}

type siegeResult struct {
	clikit.Result
	Type        string          `json:"type"`
	State       string          `json:"state"`
	Scale       float64         `json:"scale"`
	Palette     string          `json:"palette"`
	Seed        int64           `json:"seed"`
	File        string          `json:"file"`
	SceneFile   string          `json:"sceneFile,omitempty"`
	Bytes       int             `json:"bytes"`
	Meshes      int             `json:"meshes"`
	Materials   []string        `json:"materials"`
	Vertices    int             `json:"vertices"`
	Triangles   int             `json:"triangles"`
	Bounds      *scenecore4.Box `json:"bounds"`
	HasUVs      bool            `json:"hasUVs"`
	HasTangents bool            `json:"hasTangents"`
}

func defineSiege(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		siegeType string
		state     string
		scale     float64
		palette   string
		sceneOut  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&siegeType, "type", scenebiome.DefaultSiegeType,
		fmt.Sprintf("siege engine `preset`: %s; kiln gen mesh catapult, trebuchet, batteringram, siegetower and ballista are the full version of each but mantlet-shield and cannon-battery, while the kit gives them all one palette and an armed, fired or resting state", strings.Join(scenebiome.SiegeTypes(), ", ")))
	fs.StringVar(&state, "state", scenebiome.DefaultSiegeState,
		fmt.Sprintf("mechanical combat `state`: %s", strings.Join(scenebiome.SiegeStates(), ", ")))
	fs.Float64Var(&scale, "scale", scenebiome.DefaultSiegeScale, "uniform scale `multiplier` (> 0)")
	fs.StringVar(&palette, "palette", scenebiome.DefaultSiegePalette,
		fmt.Sprintf("material `palette`: %s", strings.Join(scenebiome.SiegePalettes(), ", ")))
	fs.StringVar(&sceneOut, "scene", "", "optional ready-to-render `.scene.yaml` file with dramatic battlefield lighting")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultSiegeSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("siege takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("siege needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if scale <= 0 {
			return clikit.Usagef("-scale must be positive, got %v", scale)
		}

		spec := scenebiome.SiegeSpec{
			Type:    siegeType,
			State:   state,
			Scale:   scale,
			Palette: palette,
			Seed:    seed,
		}
		builtScene, stats, err := scenebiome.BuildSiege(spec)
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

		if sceneOut != "" {
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			relGLB, err := filepath.Rel(filepath.Dir(sceneOut), out)
			if err != nil {
				relGLB = out
			}
			sceneBytes, err := scenebiome.BuildSiegeSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := siegeResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "siege",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			State:       stats.State,
			Scale:       stats.Scale,
			Palette:     stats.Palette,
			Seed:        stats.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated siege %s [%s/%s] (scale %.2f, seed %d, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.State, stats.Palette, stats.Scale, stats.Seed, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
