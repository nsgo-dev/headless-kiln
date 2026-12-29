package climatops

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// dungeonCommand generates a procedural BSP or ASCII tilemap 3D game dungeon level.
var DungeonCommand = &cliassemble2.Command{
	Name:    "dungeon",
	Summary: "Generate a procedural BSP or ASCII tilemap-to-3D game dungeon level",
	Define:  defineDungeon,
}

type dungeonGridSize struct {
	W, D int
}

func (s *dungeonGridSize) String() string {
	return strconv.Itoa(s.W) + "x" + strconv.Itoa(s.D)
}

func (s *dungeonGridSize) Set(v string) error {
	ws, ds, ok := strings.Cut(strings.ToLower(strings.TrimSpace(v)), "x")
	if !ok {
		return fmt.Errorf("want WxD, such as 20x20")
	}
	w, errW := strconv.Atoi(ws)
	d, errD := strconv.Atoi(ds)
	if errW != nil || errD != nil {
		return fmt.Errorf("want WxD with whole numbers, such as 20x20")
	}
	if w < 1 || d < 1 || w > 128 || d > 128 {
		return fmt.Errorf("width and depth must be between 1 and 128")
	}
	s.W, s.D = w, d
	return nil
}

type DungeonResult struct {
	clicore.JSONResult
	File          string                     `json:"file"`
	SceneFile     string                     `json:"sceneFile,omitempty"`
	Bytes         int                        `json:"bytes"`
	Meshes        int                        `json:"meshes"`
	Source        string                     `json:"source"`
	Seed          int64                      `json:"seed,omitempty"`
	Cols          int                        `json:"cols"`
	Rows          int                        `json:"rows"`
	Grid          float64                    `json:"grid"`
	Height        float64                    `json:"height"`
	WallThickness float64                    `json:"wallThickness"`
	Ceiling       bool                       `json:"ceiling"`
	Rooms         []scenespline.DungeonRoom  `json:"rooms"`
	Doors         []scenespline.DungeonDoor  `json:"doors"`
	Spawns        []scenespline.DungeonSpawn `json:"spawns"`
	Lights        []scenespline.DungeonLight `json:"lights"`
	Materials     []string                   `json:"materials"`
	Vertices      int                        `json:"vertices"`
	Triangles     int                        `json:"triangles"`
	Bounds        scenecore4.Box             `json:"bounds"`
	HasTangents   bool                       `json:"hasTangents"`
	ASCII         string                     `json:"ascii"`
}

func defineDungeon(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		out           string
		mapFile       string
		rooms         int
		gridSize      = dungeonGridSize{W: scenespline.DefaultDungeonWidth, D: scenespline.DefaultDungeonDepth}
		grid          float64
		height        float64
		wallThickness float64
		seed          int64
		ceiling       bool
		sceneOut      string
		floorColor    string
		wallColor     string
		trimColor     string
		ceilingColor  string
		asJSON        bool
	)
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.StringVar(&mapFile, "map", "", "ASCII 2D tilemap `file` (# wall, . floor, D door, P pillar, S stairs, C chest, L light, @ player); omits procedural BSP generation")
	fs.IntVar(&rooms, "rooms", scenespline.DefaultDungeonRooms, "target room count `N` for procedural BSP generation (1-64)")
	fs.Var(&gridSize, "size", "procedural dungeon grid dimensions `WxD` in cells (9x9 to 128x128)")
	fs.Float64Var(&grid, "grid", scenespline.DefaultDungeonGrid, "grid cell size in `metres`")
	fs.Float64Var(&height, "height", scenespline.DefaultDungeonHeight, "wall height in `metres`")
	fs.Float64Var(&wallThickness, "wall-thickness", scenespline.DefaultDungeonWallThickness, "wall slab and doorway thickness in `metres`")
	fs.Int64Var(&seed, "seed", scenespline.DefaultDungeonSeed, "deterministic RNG `seed` for procedural generation")
	fs.BoolVar(&ceiling, "ceiling", false, "generate ceiling slabs over walkable cells")
	fs.StringVar(&sceneOut, "scene", "", "optional .scene.yaml `file` referencing the exported .glb with point lights at every L marker")
	fs.StringVar(&floorColor, "floor-color", scenespline.DefaultDungeonFloorColor, "floor material base sRGB `#rrggbb` color")
	fs.StringVar(&wallColor, "wall-color", scenespline.DefaultDungeonWallColor, "wall material base sRGB `#rrggbb` color")
	fs.StringVar(&trimColor, "trim-color", scenespline.DefaultDungeonTrimColor, "trim material base sRGB `#rrggbb` color")
	fs.StringVar(&ceilingColor, "ceiling-color", scenespline.DefaultDungeonCeilingColor, "ceiling material base sRGB `#rrggbb` color")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clicore.Usagef("dungeon takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clicore.Usagef("dungeon needs -o <dungeon.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		var mapText string
		if mapFile != "" {
			raw, err := os.ReadFile(mapFile)
			if err != nil {
				return fmt.Errorf("read -map %q: %w", mapFile, err)
			}
			mapText = string(raw)
		}

		spec := scenespline.DungeonSpec{
			MapText:       mapText,
			Rooms:         rooms,
			Width:         gridSize.W,
			Depth:         gridSize.D,
			Seed:          seed,
			Grid:          grid,
			Height:        height,
			WallThickness: wallThickness,
			Ceiling:       ceiling,
			FloorColor:    floorColor,
			WallColor:     wallColor,
			TrimColor:     trimColor,
			CeilingColor:  ceilingColor,
		}

		builtScene, meta, err := scenespline.BuildDungeon(spec)
		if err != nil {
			return clicore.Usagef("%v", err)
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
			relGLB, err := climesh.SceneRef(sceneOut, out)
			if err != nil {
				return err
			}
			yamlStr := scenespline.BuildDungeonSceneYAML(relGLB, meta)
			if err := mediaexr.WriteFile(sceneOut, []byte(yamlStr)); err != nil {
				return err
			}
		}

		doc := DungeonResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "dungeon",
				Diagnostics: []diag.Diagnostic{},
			},
			File:          out,
			SceneFile:     sceneOut,
			Bytes:         len(glbBytes),
			Meshes:        report.Meshes,
			Source:        meta.Source,
			Seed:          meta.Seed,
			Cols:          meta.Cols,
			Rows:          meta.Rows,
			Grid:          meta.Grid,
			Height:        meta.Height,
			WallThickness: meta.WallThickness,
			Ceiling:       meta.Ceiling,
			Rooms:         meta.Rooms,
			Doors:         meta.Doors,
			Spawns:        meta.Spawns,
			Lights:        meta.Lights,
			Materials:     meta.Materials,
			Vertices:      meta.Vertices,
			Triangles:     meta.Triangles,
			Bounds:        meta.Bounds,
			HasTangents:   meta.HasTangents,
			ASCII:         meta.ASCII,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s dungeon (%dx%d cells, %d rooms, %d doors, %d lights, %d tris) -> %s (%d bytes)%s\n",
				meta.Source, meta.Cols, meta.Rows, len(meta.Rooms), len(meta.Doors), len(meta.Lights), meta.Triangles, out, len(glbBytes), extra)
		})
	}
}
