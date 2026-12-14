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

// mechCommand generates procedural articulated bipedal combat mechs and sci-fi walkers
// with a clean multi-node glTF joint hierarchy and optional hangar .scene.yaml.
var mechCommand = &command{
	name:    "mech",
	summary: "Generate procedural articulated combat mechs and sci-fi walkers (.glb + articulated joints + optional .scene.yaml)",
	define:  defineMech,
}

type mechResult struct {
	result
	Type        string               `json:"type"`
	Height      float64              `json:"height"`
	Palette     string               `json:"palette"`
	Weapons     string               `json:"weapons"`
	Seed        int64                `json:"seed"`
	File        string               `json:"file"`
	SceneFile   string               `json:"sceneFile,omitempty"`
	Bytes       int                  `json:"bytes"`
	NodeCount   int                  `json:"nodeCount"`
	Meshes      int                  `json:"meshes"`
	Nodes       []scene.MechNodeInfo `json:"nodes"`
	Vertices    int                  `json:"vertices"`
	Triangles   int                  `json:"triangles"`
	Materials   []string             `json:"materials"`
	Bounds      scene.Box            `json:"bounds"`
	HasUVs      bool                 `json:"hasUVs"`
	HasTangents bool                 `json:"hasTangents"`
}

func defineMech(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		mechType string
		height   float64
		palette  string
		weapons  string
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&mechType, "type", scene.DefaultMechType,
		"mech `class`: "+strings.Join(scene.MechTypes(), ", "))
	fs.Float64Var(&height, "height", 0,
		"optional overall height override in `metres` (0 uses class default)")
	fs.StringVar(&palette, "palette", scene.DefaultMechPalette,
		"armor/frame/visor `palette`: "+strings.Join(scene.MechPalettes(), ", "))
	fs.StringVar(&weapons, "weapons", scene.DefaultMechWeapons,
		"weapon `loadout`: "+strings.Join(scene.MechWeaponsList(), ", "))
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` file with dramatic hangar lighting and hero low-angle framing")
	fs.Int64Var(&seed, "seed", scene.DefaultMechSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("mech takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("mech needs -o <mech.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		spec := scene.MechSpec{
			Type:    mechType,
			Height:  height,
			Palette: palette,
			Weapons: weapons,
			Seed:    seed,
		}
		builtScene, stats, err := scene.BuildMech(spec)
		if err != nil {
			return usagef("%v", err)
		}

		glbBytes, report, err := scene.ExportMechGLB(builtScene, stats)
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
			sceneBytes, err := scene.BuildMechSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := media.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		doc := mechResult{
			result: result{
				Version:     jsonVersion,
				Command:     "mech",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Height:      stats.Height,
			Palette:     stats.Palette,
			Weapons:     stats.Weapons,
			Seed:        stats.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			NodeCount:   report.Nodes,
			Meshes:      report.Meshes,
			Nodes:       stats.Nodes,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Materials:   stats.Materials,
			Bounds:      stats.Bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s mech [%s/%s] (height %.2fm, %d nodes, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Palette, stats.Weapons, stats.Height, len(stats.Nodes), stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
