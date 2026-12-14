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

// siegeCommand generates procedural medieval/fantasy siege engines and war machines
// (catapult, trebuchet, battering ram, siege tower, ballista, mantlet shield, cannon battery)
// as game-ready GLB assets with an optional companion .scene.yaml.
var siegeCommand = &command{
	name:    "siege",
	summary: "Generate procedural medieval/fantasy siege engines and war machines",
	define:  defineSiege,
}

type siegeResult struct {
	result
	Type        string     `json:"type"`
	State       string     `json:"state"`
	Scale       float64    `json:"scale"`
	Palette     string     `json:"palette"`
	Seed        int64      `json:"seed"`
	File        string     `json:"file"`
	SceneFile   string     `json:"sceneFile,omitempty"`
	Bytes       int        `json:"bytes"`
	Meshes      int        `json:"meshes"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Bounds      *scene.Box `json:"bounds"`
	HasUVs      bool       `json:"hasUVs"`
	HasTangents bool       `json:"hasTangents"`
}

func defineSiege(a *app, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&siegeType, "type", scene.DefaultSiegeType,
		fmt.Sprintf("siege engine `preset`: %s", strings.Join(scene.SiegeTypes(), ", ")))
	fs.StringVar(&state, "state", scene.DefaultSiegeState,
		fmt.Sprintf("mechanical combat `state`: %s", strings.Join(scene.SiegeStates(), ", ")))
	fs.Float64Var(&scale, "scale", scene.DefaultSiegeScale, "uniform scale `multiplier` (> 0)")
	fs.StringVar(&palette, "palette", scene.DefaultSiegePalette,
		fmt.Sprintf("material `palette`: %s", strings.Join(scene.SiegePalettes(), ", ")))
	fs.StringVar(&sceneOut, "scene", "", "optional ready-to-render `.scene.yaml` file with dramatic battlefield lighting")
	fs.Int64Var(&seed, "seed", scene.DefaultSiegeSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("siege takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("siege needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}
		if scale <= 0 {
			return usagef("-scale must be positive, got %v", scale)
		}

		spec := scene.SiegeSpec{
			Type:    siegeType,
			State:   state,
			Scale:   scale,
			Palette: palette,
			Seed:    seed,
		}
		builtScene, stats, err := scene.BuildSiege(spec)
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

		if sceneOut != "" {
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			relGLB, err := filepath.Rel(filepath.Dir(sceneOut), out)
			if err != nil {
				relGLB = out
			}
			sceneBytes, err := scene.BuildSiegeSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := media.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := siegeResult{
			result: result{
				Version:     jsonVersion,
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
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated siege %s [%s/%s] (scale %.2f, seed %d, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.State, stats.Palette, stats.Scale, stats.Seed, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
