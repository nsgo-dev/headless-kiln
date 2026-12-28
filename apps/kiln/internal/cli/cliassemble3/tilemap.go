package cliassemble3

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/navmesh2d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tilemap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/wfc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// TilemapCommand paints a 2D tile map from a dungeon or cave plan with a tileset kiln tileset rendered.
var TilemapCommand = &cliassemble2.Command{
	Name:    "tilemap",
	Summary: "Lay out a 2D tile map (BSP dungeon, cave, ASCII map or wave function collapse) with a kiln tileset's blob or Wang autotile rules on an orthogonal, isometric, staggered or hexagonal grid, with collision shapes and light occluders, as a Tiled map, an LDtk project, a Godot 4 scene and an NSGo Game scene, with an NSGo Game navmesh shrunk by an agent radius",
	Define:  defineTilemap,
}

// maxTilemapEdge bounds a map's side in tiles.
const maxTilemapEdge = 1024

type tilemapLayerDoc struct {
	Name  string `json:"name"`
	Tiles int    `json:"tiles"`
	// Unmatched counts the cells no tile of the tileset fits, left empty.
	Unmatched int `json:"unmatched"`
}

type TilemapResult struct {
	clicore.JSONResult
	Tileset string `json:"tileset"`
	Layout  string `json:"layout"`
	Gen     string `json:"gen"`
	// Orientation, StaggerAxis and StaggerIndex are the map's grid in Tiled's terms; the stagger is set on staggered and hexagonal maps only.
	Orientation  string            `json:"orientation"`
	StaggerAxis  string            `json:"staggerAxis,omitempty"`
	StaggerIndex string            `json:"staggerIndex,omitempty"`
	Seed         int64             `json:"seed"`
	Width        int               `json:"width"`
	Height       int               `json:"height"`
	TileWidth    int               `json:"tileWidth"`
	TileHeight   int               `json:"tileHeight"`
	Layers       []tilemapLayerDoc `json:"layers"`
	// OpenCells and SolidCells count the plan's cells.
	OpenCells  int `json:"openCells"`
	SolidCells int `json:"solidCells"`
	Collision  int `json:"collisionRects"`
	// Occluders counts the walls tiles given a light occluder.
	Occluders int    `json:"occluders,omitempty"`
	Markers   int    `json:"markers"`
	MapEvents int    `json:"mapEvents,omitempty"`
	TMX       string `json:"tmx,omitempty"`
	LDtk      string `json:"ldtk,omitempty"`
	Godot     string `json:"godot,omitempty"`
	// GodotTileset is the TileSet kiln tilemap wrote for the Godot scene, when kiln tileset's would not do.
	GodotTileset string `json:"godotTileset,omitempty"`
	Scene        string `json:"scene,omitempty"`
	// SceneTileset is the NSGo Game YAML tileset the scene's grid places.
	SceneTileset string             `json:"sceneTileset,omitempty"`
	Navmesh      *navmesh2d.Report  `json:"navmesh,omitempty"`
	Chunks       *tilemapChunksDoc  `json:"chunks,omitempty"`
	NSGoRules    *wfc.NSGoRulesFile `json:"nsgoRules,omitempty"`
}

// tilemapChunksDoc reports -chunks: Columns by Rows chunks of Size tiles cover the map, Dir holds the scene's chunk stores, one directory of Files chunk_<x>_<y>.yaml files in all per tile layer, World is the Tiled .world placing Maps maps, the objects map included, and Empty lists the chunks without a tile, left out of both.
type tilemapChunksDoc struct {
	Size    int      `json:"size"`
	Columns int      `json:"columns"`
	Rows    int      `json:"rows"`
	Dir     string   `json:"dir,omitempty"`
	Files   int      `json:"files,omitempty"`
	World   string   `json:"world,omitempty"`
	Maps    int      `json:"maps,omitempty"`
	Empty   [][2]int `json:"empty"`
}

func defineTilemap(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		tilesetPath, gen, mapPath, layersStr, caveStyle string
		orientation, staggerAxis, staggerIndex          string
		tmxOut, ldtkOut, godotOut, godotTileset, out    string
		navmeshOut, navmeshPreview, rulesOut            string
		chestItem, stairsTo                             string
		navRadius                                       float64
		mapSize                                         = clicore.Size{W: 48, H: 32}
		seed                                            int64
		rooms, chunks                                   int
		flip, nav, occluders, oneWay, events, asJSON    bool
		ldtkRules                                       bool
	)
	fs.StringVar(&tilesetPath, "tileset", "", "the tileset `file`: the .json kiln tileset writes beside its sheet (top-down or -view iso), a Tiled .tsx with a wangset (kiln tileset -tiled), or .json metadata of layout hex whose tiles' masks name the sides, clockwise from north-east (\"hex\": \"pointy\") or north (\"flat\"), that border the terrain")
	fs.StringVar(&gen, "gen", "", "terrain `plan`: bsp (rooms and corridors, as kiln gen kit dungeon), cave (kiln gen mesh cave cut at walking height), ascii (-map) or wfc (wave function collapse over the neighbourhoods the tileset draws, so every ground cell has a tile; up to 65536 cells); default bsp, or ascii with -map")
	fs.StringVar(&orientation, "orientation", "", "map `grid`: orthogonal (square tiles), isometric or staggered (iso tiles) or hexagonal (hex tiles), in Tiled's terms; default the one the tileset's tiles fit, isometric for iso tiles. A staggered or hexagonal map's plan cell is the map cell of the same column and row")
	fs.StringVar(&staggerAxis, "stagger-axis", "", "`axis` a staggered or hexagonal map shifts: y shifts every other row sideways, x every other column down (default y, or the axis the hexagons need: y for pointy tops, x for flat)")
	fs.StringVar(&staggerIndex, "stagger-index", tilemap.Odd, "which rows or columns a staggered or hexagonal map shifts: `odd` or even")
	fs.StringVar(&mapPath, "map", "", "ASCII map `file` in kiln gen kit dungeon's characters for -gen ascii: # wall, . floor, space void, and D door, P pillar (solid), S stairs, C chest, L light and @ player, which also mark the decor layer")
	fs.Var(&mapSize, "size", fmt.Sprintf("map `N|WxH` in tiles, up to %d a side (bsp up to 128, less one for wang-corner tilesets); -gen ascii takes the map's size", maxTilemapEdge))
	fs.Int64Var(&seed, "seed", 1, "random `seed` for the plan and for picking among tiles that fit a cell equally well")
	fs.IntVar(&rooms, "rooms", scenespline.DefaultDungeonRooms, "`N` rooms of a bsp plan, 1-64")
	fs.StringVar(&caveStyle, "style", scenevertex.DefaultCaveStyle, "cave `style` of a cave plan: "+strings.Join(scenevertex.CaveStyles(), ", "))
	fs.StringVar(&layersStr, "layers", "ground,decor", "comma-separated `layers`: ground (tiles on the open cells), walls (tiles on the solid cells) and decor (the plan's markers)")
	fs.BoolVar(&flip, "flip", false, "also place every tile flipped and turned wherever that fits, for variety or to fill in a tileset that draws only some neighbourhoods; lit tiles then show their light from other sides, and iso and hex tiles only mirror left to right")
	fs.StringVar(&tmxOut, "tmx", "", "write a Tiled map `file` of the map's orientation with tile layers and collision, occluder and decor object groups, as XML (.tmx) or, named .tmj or .json, Tiled's JSON map format; it names a .tsx tileset, else embeds the sheet. A scene's tilemap.source reads .tmx and .tmj")
	fs.StringVar(&ldtkOut, "ldtk", "", "write an LDtk project `file` (.ldtk) of one level: a Tiles layer per tile layer, a collision IntGrid layer marking the solid cells (on half tiles for a wang-corner tileset) in place of the collision shapes, and a decor Entities layer of the markers, naming the sheet by path from the project; orthogonal maps of square tiles without -flip only, since LDtk has no other grids and does not turn tiles, and without occluders, since it has no polygons")
	fs.BoolVar(&ldtkRules, "ldtk-rules", false, "write -ldtk's tile layers as LDtk auto-layers of the collision IntGrid layer, each with a rule group of one rule per neighbourhood the tileset draws, so painting walls on the IntGrid in LDtk retiles the map, and with the tiles the rules place baked in, so LDtk shows the map at once and NSGo Game, which reads only baked tiles, draws it; open cells are the IntGrid's empty ones, and a cell past the level's edge counts as the terrain beside it, as kiln tilemap tiles the edge; blob and wang-edge tilesets only, since a wang-corner tileset's terrain is at its tiles' corners")
	fs.StringVar(&godotOut, "godot", "", "write a Godot 4.3+ scene `file` (.tscn) of TileMapLayer nodes, a StaticBody2D of collision shapes and Marker2D decor")
	fs.StringVar(&godotTileset, "godot-tileset", "", "the Godot TileSet `file` (.tres) kiln tileset -godot wrote for the sheet (default: the tileset file with .tres, when it exists); a map that is not orthogonal, or has -occluders, instead gets a TileSet of its own grid written beside the scene, with the scene's name and .tres")
	fs.BoolVar(&nav, "nav", false, "add a NavigationRegion2D over the open cells to the Godot scene")
	fs.BoolVar(&occluders, "occluders", false, "give every walls tile a light occluder, the outline of its opaque pixels as kiln spritephysics traces it: an OccluderPolygon2D on the Godot TileSet's occlusion layer (the ground layer casting none) and an \"occluders\" object group of polygons in the Tiled map; needs the walls layer")
	fs.StringVar(&navmeshOut, "navmesh", "", "bake a 2D navigation mesh of the open cells into an NSGo Game navmesh `file` (.yaml, as navbake.Parse reads), as Godot's NavigationPolygon bake does: shrunk by -nav-radius and cut into convex polygons, the door markers' cells tagged with area door and flags walk and door; on every grid")
	fs.Float64Var(&navRadius, "nav-radius", 0, fmt.Sprintf("agent radius in `pixels` (0-%d) -navmesh keeps paths from the walls and the map's edge", navmesh2d.MaxRadius))
	fs.StringVar(&navmeshPreview, "navmesh-preview", "", "write a PNG `file` of the map's cells with the -navmesh polygons and the longest path from the player start (or the first polygon) drawn over them")
	fs.IntVar(&chunks, "chunks", 0, fmt.Sprintf("split a map into chunks of `N` tiles a side, a power of two from %d to %d, for NSGo Game's tilemap chunk streaming, as Tiled's infinite maps and .world files and LDtk's multi-level worlds split a large map: the scene's (-o) grid streams its tiles from <scene>.chunks/<layer>/chunk_<x>_<y>.yaml, one folder of NSGo Game's chunk YAML per tile layer, as the scene loads and unloads them around its view, and keeps its collision and decor layers whole, and the Tiled map (-tmx) of an orthogonal map becomes a .world of the same name placing <map>.chunks/<map>_<x>_<y> per chunk and <map>_objects with the object groups whole; the last chunks of a map they do not divide overhang it with empty cells (the scene's) or are cut at its edge (Tiled's), and chunks without a tile are left out, since the stream loads a missing chunk empty; the LDtk project, Godot scene and navmesh stay whole", gametilemap.MinChunkSize, gametilemap.MaxChunkSize))
	fs.StringVar(&out, "o", "", "write an NSGo Game scene `file` (.scene.yaml), its grid in the map's orientation (a version 4 scene for an isometric, staggered or hexagonal map), and its version 2 YAML tileset beside it (.tileset.yaml): the tileset carries each tile's collision polygons traced from the sheet's alpha on physics layer collision, a terrain NSGo Game places as kiln does (with ApplyAutotile for a blob or wang-edge tileset, and with ApplyTerrainCorners for a wang-corner one, whose terrain lies on its tiles' corners), every island of a square tile as navigation polygons on layer walk, and the surface custom data; the scene adds an occluder2d of shape tilemap casting the walls layer's shapes on physics layer collision and a light2d per light marker; default out/tilemap.scene.yaml when no other output is named")
	fs.BoolVar(&oneWay, "one-way", false, "make the -o tileset's ledge tiles, one tile thick with the terrain on neither their north nor south side, one-way platforms for a side-view game; blob and wang-edge tilesets")
	fs.StringVar(&rulesOut, "rules", "", "write the adjacency -gen wfc lays out by as an NSGo Game WFC rule set `file` (.yaml, as procgen.ParseRules reads), so a game lays out new ground layers of the tileset with procgen.WFC, each cell of its grid one cell of the layer: a tile per tile that fits a neighbourhood (flipped and turned ones too with -flip), named as the -o scene's tile layer rows place it (local ID and flips h, v, d), and . for an empty cell, every other tile walkable, tiles of one neighbourhood sharing its weight; with any -gen, orthogonal maps only, since NSGo Game's rules pair cells left and right or up and down, and without -gen wfc's solid border, which procgen.WFC does not pin")
	fs.BoolVar(&events, "events", false, "make the -o scene's chests, stairs and doors NSGo Game map events (map_event components) in place of plain decor points: a chest an action page giving -chest-item and setting its self switch opened, then an action page once it is on; stairs a touch page transferring the player to -stairs-to; a door a touch page setting its self switch open, then a touch page once it is on; needs the decor layer")
	fs.StringVar(&chestItem, "chest-item", "", "the item `id` a chest's -events map event gives once; required when the map has a chest")
	fs.StringVar(&stairsTo, "stairs-to", "", "where the stairs' -events map event transfers the player, `scene[@x,y]`: a scene path, optionally with the tile cell (column and row from the top left) the player lands on, or @x,y alone for a cell on the same map; required when the map has stairs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("tilemap takes no arguments, got %d", len(args))
		}
		if tilesetPath == "" {
			return clicore.Usagef("-tileset is required")
		}
		sizeSet := false
		fs.Visit(func(f *flag.Flag) { sizeSet = sizeSet || f.Name == "size" })
		if gen == "" {
			gen = "bsp"
			if mapPath != "" {
				gen = "ascii"
			}
		}
		if !slices.Contains(tilemap.Generators, gen) {
			return clicore.Usagef("-gen must be bsp, cave, ascii or wfc, got %q", gen)
		}
		if (gen == "ascii") != (mapPath != "") {
			return clicore.Usagef("-map goes with -gen ascii, and -gen ascii needs -map")
		}
		if gen == "ascii" && sizeSet {
			return clicore.Usagef("-gen ascii takes the map's size; leave out -size")
		}
		if mapSize.W > maxTilemapEdge || mapSize.H > maxTilemapEdge {
			return clicore.Usagef("-size must be at most %dx%d tiles, got %dx%d", maxTilemapEdge, maxTilemapEdge, mapSize.W, mapSize.H)
		}
		if err := clikit.CheckValue("style", cmp.Or(caveStyle, scenevertex.DefaultCaveStyle), scenevertex.CaveStyles()...); err != nil {
			return err
		}
		layers := strings.Split(layersStr, ",")
		for i := range layers {
			layers[i] = strings.TrimSpace(layers[i])
			if !slices.Contains(tilemap.LayerNames, layers[i]) {
				return clicore.Usagef("-layers: unknown layer %q (want ground, walls or decor)", layers[i])
			}
		}
		if nav && godotOut == "" {
			return clicore.Usagef("-nav adds to the Godot scene; name it with -godot")
		}
		if occluders && !slices.Contains(layers, tilemap.Walls) {
			return clicore.Usagef("-occluders block light at the walls tiles; add walls to -layers")
		}
		if occluders && tmxOut == "" && godotOut == "" {
			return clicore.Usagef("-occluders go into the Tiled map or the Godot TileSet (LDtk has no polygons); name -tmx or -godot")
		}
		if ldtkOut != "" && !strings.HasSuffix(strings.ToLower(ldtkOut), ".ldtk") {
			return clicore.Usagef("-ldtk %q must end with .ldtk", ldtkOut)
		}
		if ldtkRules && ldtkOut == "" {
			return clicore.Usagef("-ldtk-rules writes the LDtk project's rules; name it with -ldtk")
		}
		if ldtkOut != "" && flip {
			return clicore.Usagef("-ldtk: LDtk flips tiles only horizontally and vertically, and -flip also turns square tiles across their diagonal; leave out -flip")
		}
		if orientation != "" && !slices.Contains(tilemap.Orientations, tilemap.Orientation(orientation)) {
			return clicore.Usagef("-orientation must be orthogonal, isometric, staggered or hexagonal, got %q", orientation)
		}
		if staggerAxis != "" && staggerAxis != tilemap.AxisX && staggerAxis != tilemap.AxisY {
			return clicore.Usagef("-stagger-axis must be x or y, got %q", staggerAxis)
		}
		if staggerIndex != tilemap.Odd && staggerIndex != tilemap.Even {
			return clicore.Usagef("-stagger-index must be odd or even, got %q", staggerIndex)
		}
		if navmeshOut != "" && !strings.HasSuffix(strings.ToLower(navmeshOut), ".yaml") {
			return clicore.Usagef("-navmesh %q must end with .yaml", navmeshOut)
		}
		navSet := false
		fs.Visit(func(f *flag.Flag) { navSet = navSet || f.Name == "nav-radius" })
		if navmeshOut == "" && (navSet || navmeshPreview != "") {
			return clicore.Usagef("-nav-radius and -navmesh-preview go with -navmesh")
		}
		if !(navRadius >= 0) || navRadius > navmesh2d.MaxRadius {
			return clicore.Usagef("-nav-radius must be from 0 to %d pixels, got %v", navmesh2d.MaxRadius, navRadius)
		}
		if rulesOut != "" && !strings.HasSuffix(strings.ToLower(rulesOut), ".yaml") {
			return clicore.Usagef("-rules %q must end with .yaml", rulesOut)
		}
		if oneWay && out == "" {
			return clicore.Usagef("-one-way marks ledges in the NSGo Game tileset; name the scene with -o")
		}
		if out != "" && !strings.HasSuffix(strings.ToLower(out), ".scene.yaml") {
			return clicore.Usagef("-o %q must end with .scene.yaml", out)
		}
		if !events && (chestItem != "" || stairsTo != "") {
			return clicore.Usagef("-chest-item and -stairs-to fill in the map events of -events")
		}
		var ev *tilemap.Events
		if events {
			if !slices.Contains(layers, tilemap.Decor) {
				return clicore.Usagef("-events makes the decor layer's chests, stairs and doors map events; add decor to -layers")
			}
			if out == "" && (tmxOut != "" || ldtkOut != "" || godotOut != "" || navmeshOut != "" || rulesOut != "") {
				return clicore.Usagef("-events writes map events into the NSGo Game scene; name it with -o")
			}
			ev = &tilemap.Events{ChestItem: strings.TrimSpace(chestItem)}
			if stairsTo != "" {
				var err error
				if ev.StairsScene, ev.StairsAt, err = parseStairsTo(stairsTo); err != nil {
					return err
				}
			}
		}
		chunkSet := false
		fs.Visit(func(f *flag.Flag) { chunkSet = chunkSet || f.Name == "chunks" })
		if chunkSet && !gametilemap.ValidChunkSize(chunks) {
			return clicore.Usagef("-chunks must be a power of two from %d to %d tiles, as NSGo Game's chunks are, got %d", gametilemap.MinChunkSize, gametilemap.MaxChunkSize, chunks)
		}
		if chunkSet && !slices.Contains(layers, tilemap.Ground) && !slices.Contains(layers, tilemap.Walls) {
			return clicore.Usagef("-chunks splits the tile layers; add ground or walls to -layers")
		}

		doc := TilemapResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "tilemap", Diagnostics: []diag.Diagnostic{}},
			Tileset:    tilesetPath, Gen: gen, Seed: seed, Layers: []tilemapLayerDoc{},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		ts, err := tilemap.LoadTileset(tilesetPath)
		if err != nil {
			return fail(err)
		}
		grid := tilemap.DefaultGrid(ts.Shape)
		if orientation != "" {
			grid.Orientation = tilemap.Orientation(orientation)
		}
		if grid.Staggers() {
			if grid.StaggerAxis == "" {
				grid.StaggerAxis = tilemap.AxisY
			}
			if staggerAxis != "" {
				grid.StaggerAxis = staggerAxis
			}
			grid.StaggerIndex = staggerIndex
		} else {
			grid.StaggerAxis, grid.StaggerIndex = "", ""
		}
		if err := grid.Check(ts); err != nil {
			return fail(err)
		}
		doc.Orientation, doc.StaggerAxis, doc.StaggerIndex = string(grid.Orientation), grid.StaggerAxis, grid.StaggerIndex
		ortho := grid.Orientation == tilemap.Orthogonal
		if ldtkOut != "" && !ortho {
			return clicore.Usagef("-ldtk writes an LDtk project, whose levels lie on square grids only; write the %s map with -tmx", grid.Orientation)
		}
		if rulesOut != "" && !ortho {
			// NSGo Game's WFC rules pair cells left and right or up and down only (pkg/procgen/rules.go:35 in NSGo Game v0.7.0).
			return clicore.Usagef("-rules writes NSGo Game's WFC rules, which pair cells left and right or up and down only; a %s map's cells have other neighbours, so write an orthogonal one", grid.Orientation)
		}
		if tmxOut == "" && ldtkOut == "" && godotOut == "" && out == "" && navmeshOut == "" && rulesOut == "" {
			out = filepath.Join("out", "tilemap.scene.yaml")
		}
		if chunkSet && !ortho && tmxOut != "" {
			return clicore.Usagef("-chunks splits the Tiled map (-tmx) of an orthogonal map only: a Tiled world places its maps as rectangles, which a %s map's chunks are not; leave out -tmx to stream the NSGo Game scene's chunks", grid.Orientation)
		}
		if events && out == "" {
			return clicore.Usagef("-events writes map events into the NSGo Game scene; name it with -o")
		}
		if chunkSet && out == "" && tmxOut == "" {
			return clicore.Usagef("-chunks splits the NSGo Game scene (-o) and the Tiled map (-tmx); name one of them")
		}
		ownTileset := godotOut != "" && (!ortho || occluders)
		if ownTileset && godotTileset != "" {
			return clicore.Usagef("a %s map%s gets a TileSet of its own grid beside the Godot scene; leave out -godot-tileset", grid.Orientation, map[bool]string{true: " with -occluders", false: ""}[occluders])
		}
		if oneWay && ts.Layout != tileset.Blob && ts.Layout != tileset.WangEdge {
			return clicore.Usagef("-one-way finds ledges by their sides, which a %s tileset does not match; use a blob or wang-edge tileset", ts.Layout)
		}
		doc.Layout, doc.TileWidth, doc.TileHeight = string(ts.Layout), ts.TileWidth, ts.TileHeight
		if godotOut != "" && !ownTileset && godotTileset == "" {
			cand := strings.TrimSuffix(tilesetPath, filepath.Ext(tilesetPath)) + ".tres"
			if _, err := os.Stat(cand); err != nil {
				return clicore.Usagef("-godot paints with the TileSet kiln tileset -godot wrote; name it with -godot-tileset (no %s)", cand)
			}
			godotTileset = cand
		}

		// A wang-corner tile sits between four plan cells.
		pw, ph := mapSize.W, mapSize.H
		if ts.Layout == tileset.WangCorner {
			pw, ph = pw+1, ph+1
		}
		var plan *tilemap.Plan
		switch gen {
		case "bsp":
			plan, err = tilemap.DungeonPlan(pw, ph, rooms, seed)
		case "cave":
			plan, err = tilemap.CavePlan(pw, ph, caveStyle, seed)
		case "ascii":
			var text []byte
			if text, err = os.ReadFile(mapPath); err == nil {
				plan, err = tilemap.ASCIIPlan(string(text))
			}
		case "wfc":
			plan, err = tilemap.WFCPlan(ts, grid, pw, ph, seed, flip)
		}
		if err != nil {
			return fail(err)
		}
		m, err := tilemap.Build(ts, plan, tilemap.Options{Layers: layers, Seed: seed, Flip: flip, Grid: grid})
		if err != nil {
			return fail(err)
		}
		if ev != nil {
			if mk, ok := ev.Missing(m.Markers); ok && mk.Kind == tilemap.ChestMarker {
				return clicore.Usagef("-events: the map has a chest at cell %d,%d; name the item it gives with -chest-item", mk.Cell[0], mk.Cell[1])
			} else if ok {
				return clicore.Usagef("-events: the map has stairs at cell %d,%d; name where they lead with -stairs-to scene[@x,y]", mk.Cell[0], mk.Cell[1])
			}
			for _, mk := range m.Markers {
				if _, has, _ := ev.Pages(mk.Kind); has {
					doc.MapEvents++
				}
			}
		}
		if occluders {
			img, err := readTilesetSheet(ts.Image)
			if err != nil {
				return fail(err)
			}
			if err := m.TraceOccluders(img); err != nil {
				return fail(err)
			}
			doc.Occluders = len(m.Occluders)
		}
		doc.Width, doc.Height, doc.Collision, doc.Markers = m.Width, m.Height, len(m.Collision), len(m.Markers)
		for _, o := range plan.Open {
			if o {
				doc.OpenCells++
			}
		}
		doc.SolidCells = len(plan.Open) - doc.OpenCells
		for _, l := range m.Layers {
			ld := tilemapLayerDoc{Name: l.Name, Unmatched: m.Unmatched[l.Name]}
			for _, c := range l.Cells {
				if !c.Empty() {
					ld.Tiles++
				}
			}
			doc.Layers = append(doc.Layers, ld)
		}

		if tmxOut != "" {
			var tsRef, imgRef string
			if ts.TSX {
				tsRef, err = clibakemaps.TilesetImageRef(tmxOut, ts.Path)
			} else {
				imgRef, err = clibakemaps.TilesetImageRef(tmxOut, ts.Image)
			}
			if err != nil {
				return err
			}
			if chunkSet {
				if err := writeTiledChunks(m, tmxOut, chunks, ts, &doc); err != nil {
					return fail(err)
				}
			} else {
				write := m.TMX
				if ext := strings.ToLower(filepath.Ext(tmxOut)); ext == ".tmj" || ext == ".json" {
					write = m.TMJ
				}
				data, err := write(tsRef, imgRef)
				if err != nil {
					return fail(err)
				}
				if err := clibakemaps.WriteTilesetFile(tmxOut, data); err != nil {
					return err
				}
				doc.TMX = tmxOut
			}
		}
		if ldtkOut != "" {
			imgRef, err := clibakemaps.TilesetImageRef(ldtkOut, ts.Image)
			if err != nil {
				return err
			}
			write := m.LDtk
			if ldtkRules {
				write = m.LDtkAutoRules
			}
			data, err := write(imgRef)
			if err != nil {
				return fail(err)
			}
			if err := clibakemaps.WriteTilesetFile(ldtkOut, data); err != nil {
				return err
			}
			doc.LDtk = ldtkOut
		}
		if godotOut != "" {
			if ownTileset {
				godotTileset = strings.TrimSuffix(godotOut, filepath.Ext(godotOut)) + ".tres"
				img, err := clibakemaps.TilesetImageRef(godotTileset, ts.Image)
				if err != nil {
					return err
				}
				if err := clibakemaps.WriteTilesetFile(godotTileset, m.GodotTileSet(img)); err != nil {
					return err
				}
				doc.GodotTileset = godotTileset
			}
			ref, err := clibakemaps.TilesetImageRef(godotOut, godotTileset)
			if err != nil {
				return err
			}
			name := strings.TrimSuffix(filepath.Base(godotOut), filepath.Ext(godotOut))
			if err := clibakemaps.WriteTilesetFile(godotOut, m.Godot(godotNodeName(name), ref, nav)); err != nil {
				return err
			}
			doc.Godot = godotOut
		}
		if out != "" {
			tsOut := strings.TrimSuffix(out, out[len(out)-len(".scene.yaml"):]) + ".tileset.yaml"
			root := tilemapProjectRoot(filepath.Dir(out))
			tsFile, err := projectPath(root, tsOut)
			if err != nil {
				return fail(err)
			}
			img, err := projectPath(root, ts.Image)
			if err != nil {
				return fail(fmt.Errorf("the tileset's sheet: %w", err))
			}
			sheet, err := readTilesetSheet(ts.Image)
			if err != nil {
				return fail(err)
			}
			tsData, err := m.NSGoTileset(img, sheet, oneWay)
			if err != nil {
				return fail(err)
			}
			chunkDir := strings.TrimSuffix(out, out[len(out)-len(".scene.yaml"):]) + ".chunks"
			var streamed *sceneformat.TilemapChunksDoc
			if chunkSet {
				dir, err := projectPath(root, chunkDir)
				if err != nil {
					return fail(err)
				}
				streamed = &sceneformat.TilemapChunksDoc{Dir: dir, Size: chunks}
			}
			data, err := m.NSGo(clicore.SceneBase(out), tsFile, streamed, ev)
			if err != nil {
				return fail(err)
			}
			if err := clibakemaps.WriteTilesetFile(tsOut, tsData); err != nil {
				return err
			}
			if err := clibakemaps.WriteTilesetFile(out, data); err != nil {
				return err
			}
			doc.Scene, doc.SceneTileset = out, tsOut
			if chunkSet {
				if err := writeStreamChunks(m, chunkDir, chunks, &doc); err != nil {
					return fail(err)
				}
			}
		}
		if c := doc.Chunks; c != nil && len(c.Empty) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, chunkEmptyDiagnostic(c.Empty))
		}
		if rulesOut != "" {
			nr, err := ts.NSGoRules(grid, flip)
			if err != nil {
				return fail(err)
			}
			data, err := procgen.EncodeRules(nr)
			if err != nil {
				return fail(err)
			}
			if err := clibakemaps.WriteTilesetFile(rulesOut, data); err != nil {
				return err
			}
			doc.NSGoRules = &wfc.NSGoRulesFile{File: rulesOut, Tiles: len(nr.Tiles), Neighbors: len(nr.Neighbors)}
		}
		if navmeshOut != "" {
			if err := writeTilemapNavmesh(m, navmeshOut, navmeshPreview, navRadius, &doc); err != nil {
				return fail(err)
			}
		}
		if !asJSON {
			for _, l := range doc.Layers {
				if l.Unmatched > 0 {
					fmt.Fprintf(a.Stderr, "kiln tilemap: %d %s cell(s) fit no tile of %s and stay empty; -flip may fill them\n", l.Unmatched, l.Name, tilesetPath)
				}
			}
			fmt.Fprintf(a.Stdout, "%dx%d %s tiles (%s plan, seed %d), %d collision shape(s)\n", m.Width, m.Height, grid.Orientation, gen, seed, len(m.Collision))
			for _, p := range []string{doc.TMX, doc.LDtk, doc.Godot, doc.GodotTileset, doc.Scene, doc.SceneTileset} {
				if p != "" {
					fmt.Fprintln(a.Stdout, p)
				}
			}
			if c := doc.Chunks; c != nil {
				fmt.Fprintf(a.Stdout, "%dx%d chunks of %d tiles, %d without a tile left out\n", c.Columns, c.Rows, c.Size, len(c.Empty))
				for _, p := range []string{c.Dir, c.World} {
					if p != "" {
						fmt.Fprintln(a.Stdout, p)
					}
				}
			}
			if r := doc.NSGoRules; r != nil {
				fmt.Fprintf(a.Stdout, "%s: NSGo Game WFC rules of %d tiles and %d neighbour pairs\n", r.File, r.Tiles, r.Neighbors)
			}
			if n := doc.Navmesh; n != nil {
				fmt.Fprintf(a.Stdout, "%s (%d polygons, %d doors, %d island(s), radius %g)\n", n.File, n.Polygons, n.Doors, n.Islands, n.Radius)
				if n.Preview != "" {
					fmt.Fprintln(a.Stdout, n.Preview)
				}
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// chunksDoc is doc's -chunks report for chunks of size tiles, made on first use.
func chunksDoc(m *tilemap.Map, size int, doc *TilemapResult) *tilemapChunksDoc {
	if doc.Chunks == nil {
		cols, rows := m.ChunkGrid(size)
		doc.Chunks = &tilemapChunksDoc{Size: size, Columns: cols, Rows: rows, Empty: [][2]int{}}
	}
	return doc.Chunks
}

// streamChunkFile matches the names NSGo Game's DirChunkStore gives YAML chunk files.
var streamChunkFile = regexp.MustCompile(`^chunk_-?[0-9]+_-?[0-9]+\.yaml$`)

// writeStreamChunks writes m's tile layers as chunks of size tiles into dir, one NSGo Game DirChunkStore per layer, and removes the chunk files an earlier run left there that this one did not write, which the stream would otherwise load in place of empty chunks.
func writeStreamChunks(m *tilemap.Map, dir string, size int, doc *TilemapResult) error {
	chunks, empty, err := m.StreamChunks(size)
	if err != nil {
		return err
	}
	written := map[string]bool{}
	for _, c := range chunks {
		store := gametilemap.NewDirChunkStore(filepath.Join(dir, c.Layer), gametilemap.ChunkFormatYAML)
		coord := gametilemap.ChunkCoord{X: c.X, Y: c.Y}
		if err := store.SaveChunk(coord, c.YAML); err != nil {
			return err
		}
		written[store.Path(coord)] = true
	}
	for _, l := range m.Layers {
		ents, err := os.ReadDir(filepath.Join(dir, l.Name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, e := range ents {
			p := filepath.Join(dir, l.Name, e.Name())
			if streamChunkFile.MatchString(e.Name()) && !written[p] {
				if err := os.Remove(p); err != nil {
					return err
				}
			}
		}
	}
	c := chunksDoc(m, size, doc)
	c.Dir, c.Files, c.Empty = dir, len(chunks), empty
	return nil
}

// writeTiledChunks writes m as a Tiled world of chunks of size tiles: tmxOut's name with .world, placing the chunk maps and the objects map in the directory of its name with .chunks, in tmxOut's format.
func writeTiledChunks(m *tilemap.Map, tmxOut string, size int, ts *tilemap.Tileset, doc *TilemapResult) error {
	ext := filepath.Ext(tmxOut)
	base := strings.TrimSuffix(filepath.Base(tmxOut), ext)
	world := strings.TrimSuffix(tmxOut, ext) + ".world"
	dir := base + ".chunks"
	// The chunk maps name the tileset or its sheet from their own directory.
	inDir := filepath.Join(filepath.Dir(tmxOut), dir, base+ext)
	var tsRef, imgRef string
	var err error
	if ts.TSX {
		tsRef, err = clibakemaps.TilesetImageRef(inDir, ts.Path)
	} else {
		imgRef, err = clibakemaps.TilesetImageRef(inDir, ts.Image)
	}
	if err != nil {
		return err
	}
	files, data, empty, err := m.TiledChunks(size, dir, base, strings.ToLower(ext), tsRef, imgRef)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := clibakemaps.WriteTilesetFile(filepath.Join(filepath.Dir(world), filepath.FromSlash(f.Name)), f.Data); err != nil {
			return err
		}
	}
	if err := clibakemaps.WriteTilesetFile(world, data); err != nil {
		return err
	}
	c := chunksDoc(m, size, doc)
	c.World, c.Maps, c.Empty = world, len(files), empty
	return nil
}

// chunkEmptyDiagnostic reports the chunks -chunks left out for holding no tile, naming the first eight.
func chunkEmptyDiagnostic(empty [][2]int) diag.Diagnostic {
	at := ""
	for i, c := range empty {
		if i == 8 {
			at += fmt.Sprintf(" and %d more", len(empty)-8)
			break
		}
		at += fmt.Sprintf(" (%d, %d)", c[0], c[1])
	}
	return diag.Diagnostic{
		Severity: diag.Info, Code: diag.CodeTilemapChunkEmpty, Stage: diag.StageExport,
		Message: fmt.Sprintf("%d chunk(s) hold no tile on any layer and were not written, since NSGo Game's chunk stream loads a chunk its store does not hold as an empty one, and the Tiled world leaves them out: at%s", len(empty), at),
		Fix:     "nothing to fix when the area is meant to be empty, which a game streams as empty chunks; a plan that reaches it, or larger chunks, fills them",
	}
}

// navOpen and navSolid colour the open and solid cells of a -navmesh-preview.
var (
	navOpen  = color.NRGBA{232, 226, 210, 255}
	navSolid = color.NRGBA{70, 72, 82, 255}
)

// writeTilemapNavmesh bakes m's navigation mesh for an agent of radius pixels, writes it to file and, when preview is set, its picture, and reports both and the mesh's diagnostics in doc.
func writeTilemapNavmesh(m *tilemap.Map, file, preview string, radius float64, doc *TilemapResult) error {
	r, err := navmesh2d.Bake(m.NavSource(), radius)
	if err != nil {
		return err
	}
	if err := clibakemaps.WriteTilesetFile(file, r.YAML); err != nil {
		return err
	}
	doc.Navmesh = r.Report(file)
	doc.Diagnostics = append(doc.Diagnostics, navmesh2d.Diagnostics(r, "-nav-radius")...)
	if preview == "" {
		return nil
	}
	var shapes []navmesh2d.Shape
	for y := range m.SolidHeight {
		for x := range m.SolidWidth {
			c := navOpen
			if m.Solid[y*m.SolidWidth+x] {
				c = navSolid
			}
			shapes = append(shapes, navmesh2d.Shape{Points: m.CellPolygon(x, y), Fill: c})
		}
	}
	var path []core.Point
	if len(r.Islands) > 0 {
		start := navmesh2d.Centroid(r.Nav, r.Islands[0][0])
		for _, mk := range m.Markers {
			if mk.Kind == "player" {
				start = core.Point{X: core.Points(mk.X), Y: core.Points(mk.Y)}
				break
			}
		}
		path, _ = navmesh2d.LongestPath(r.Nav, start)
	}
	if err := os.MkdirAll(filepath.Dir(preview), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WritePNG(preview, navmesh2d.Preview(m.NavBounds(), shapes, r.Nav, path)); err != nil {
		return err
	}
	doc.Navmesh.Preview = preview
	return nil
}

// readTilesetSheet decodes the tileset's sheet, whose pixels the occluders are traced from.
func readTilesetSheet(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("the tileset's sheet: %w", err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("the tileset's sheet %s: %w", path, err)
	}
	return img, nil
}

// godotNodeName is name with the characters Godot does not allow in node names replaced by '_'.
func godotNodeName(name string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(".:@/\"%", r) {
			return '_'
		}
		return r
	}, name)
}

// tilemapProjectRoot is the NSGo Game project a scene in dir belongs to: the nearest directory at or above dir holding game.yaml, else dir itself.
func tilemapProjectRoot(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	for d := abs; ; {
		if _, err := os.Stat(filepath.Join(d, project.FileName)); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return abs
		}
		d = parent
	}
}

// projectPath is file's slash-separated path from the project root, as an NSGo Game scene names files; a file outside the project has none.
func projectPath(root, file string) (string, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New(abs + " lies outside the scene's project " + root + ", and NSGo Game reads a scene's files by path from its project root; write the scene in or above the sheet's directory")
	}
	return filepath.ToSlash(rel), nil
}

// parseStairsTo reads -stairs-to scene[@x,y]: a scene path, a tile cell on it, or @x,y alone for a cell on the same map.
func parseStairsTo(s string) (string, *[2]int, error) {
	scene, cell, hasCell := strings.Cut(s, "@")
	scene = strings.TrimSpace(scene)
	if !hasCell {
		if scene == "" {
			return "", nil, clicore.Usagef("-stairs-to: want scene[@x,y], got an empty scene")
		}
		return scene, nil, nil
	}
	xs, ys, ok := strings.Cut(cell, ",")
	x, errX := strconv.Atoi(strings.TrimSpace(xs))
	y, errY := strconv.Atoi(strings.TrimSpace(ys))
	if !ok || errX != nil || errY != nil || x < 0 || y < 0 {
		return "", nil, clicore.Usagef("-stairs-to %q: want scene[@x,y], a tile cell of two whole numbers from 0", s)
	}
	return scene, &[2]int{x, y}, nil
}
