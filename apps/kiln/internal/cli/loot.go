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

// lootCommand generates procedural RPG dungeon interactive loot props and clutter
// (treasure chests, mimic chests, alchemy tables, bookshelves, weapon racks, braziers, iron cages, and treasure vaults).
var lootCommand = &command{
	name:    "loot",
	summary: "Generate procedural RPG dungeon interactive loot props and clutter (chests, mimics, alchemy tables, bookshelves, weapon racks, braziers, cages, and treasure vaults)",
	define:  defineLoot,
}

type lootResult struct {
	result
	Type        string     `json:"type"`
	State       string     `json:"state"`
	Tier        string     `json:"tier"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Seed        int64      `json:"seed"`
	Output      string     `json:"output"`
	File        string     `json:"file"`
	SceneFile   string     `json:"sceneFile,omitempty"`
	Bytes       int        `json:"bytes"`
	Meshes      int        `json:"meshes"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Bounds      *scene.Box `json:"bounds"`
	HasTangents bool       `json:"hasTangents"`
}

func defineLoot(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		state     string
		tier      string
		width     float64
		depth     float64
		height    float64
		scenePath string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scene.DefaultLootType,
		fmt.Sprintf("dungeon loot `preset`: %s", strings.Join(scene.LootTypes(), ", ")))
	fs.StringVar(&state, "state", scene.DefaultLootState,
		fmt.Sprintf("interactive prop `state`: %s", strings.Join(scene.LootStates(), ", ")))
	fs.StringVar(&tier, "tier", scene.DefaultLootTier,
		fmt.Sprintf("rarity `tier` controlling metal trim and arcane glow: %s", strings.Join(scene.LootTiers(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&scenePath, "scene", "", "optional companion `.scene.yaml` path with moody torchlit dungeon framing")
	fs.Int64Var(&seed, "seed", scene.DefaultLootSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("loot takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("loot needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if set["width"] && width <= 0 {
			return usagef("-width must be positive, got %v", width)
		}
		if set["depth"] && depth <= 0 {
			return usagef("-depth must be positive, got %v", depth)
		}
		if set["height"] && height <= 0 {
			return usagef("-height must be positive, got %v", height)
		}

		spec := scene.LootSpec{
			Type:   assetType,
			State:  state,
			Tier:   tier,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		builtScene, stats, err := scene.BuildLoot(spec)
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

		sceneOut := strings.TrimSpace(scenePath)
		if sceneOut != "" {
			relModel, relErr := filepath.Rel(filepath.Dir(sceneOut), out)
			if relErr != nil || relModel == "" {
				relModel = filepath.Base(out)
			}
			relModel = filepath.ToSlash(relModel)
			_, sceneYAML, err := scene.BuildLootSceneDoc(stats, relModel)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			if err := media.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		bounds := stats.Bounds
		doc := lootResult{
			result: result{
				Version:     jsonVersion,
				Command:     "loot",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			State:       stats.State,
			Tier:        stats.Tier,
			Width:       stats.Width,
			Depth:       stats.Depth,
			Height:      stats.Height,
			Seed:        stats.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasTangents: stats.HasTangents,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			if sceneOut != "" {
				fmt.Fprintf(w, "generated loot %s (%s, %s, seed=%d, %d tris, materials: %s) -> %s (%d bytes) + %s\n",
					stats.Type, stats.State, stats.Tier, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes), sceneOut)
				return
			}
			fmt.Fprintf(w, "generated loot %s (%s, %s, seed=%d, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Type, stats.State, stats.Tier, stats.Seed, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
