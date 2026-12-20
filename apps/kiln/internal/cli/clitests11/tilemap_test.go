package clitests11

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind/navbake"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scene2d"
)

// TestTilemapFromTileset renders the slab kit's blob tileset with its Godot and Tiled files, then paints a dungeon with it through the metadata and through the .tsx: the Tiled map embeds the sheet or names the .tsx, the Godot scene paints with the .tres, and the NSGo Game scene loads with its tilemap.
func TestTilemapFromTileset(t *testing.T) {
	dir := t.TempDir()
	kit := filepath.Join(dir, "kit")
	if err := os.Mkdir(kit, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTilesetKit(t, kit)
	sheet := filepath.Join(dir, "tiles", "ground.png")
	meta := filepath.Join(dir, "tiles", "ground.json")
	tres := filepath.Join(dir, "tiles", "ground.tres")
	tsx := filepath.Join(dir, "tiles", "ground.tsx")
	if code, stdout, stderr := clitest1.RunCapture(t, "tileset", "-size", "16x16", "-ss", "1", "-godot", tres, "-tiled", tsx, "-o", sheet, kit); code != clicore.ExitOK {
		t.Fatalf("tileset failed (%d): %s\n%s", code, stderr, stdout)
	}

	tmx := filepath.Join(dir, "maps", "level.tmx")
	tscn := filepath.Join(dir, "godot", "level.tscn")
	sceneOut := filepath.Join(dir, "level.scene.yaml")
	code, stdout, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-size", "24x16", "-seed", "3", "-layers", "ground,walls,decor", "-tmx", tmx, "-godot", tscn, "-nav", "-o", sceneOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("tilemap failed (%d): %s\n%s", code, stderr, stdout)
	}
	var doc cliassemble3.TilemapResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if !doc.OK || doc.Layout != "blob" || doc.Width != 24 || doc.Height != 16 || len(doc.Layers) != 2 || doc.Collision == 0 || doc.Markers == 0 || doc.OpenCells+doc.SolidCells != 24*16 {
		t.Fatalf("unexpected report: %s", stdout)
	}
	for _, l := range doc.Layers {
		if l.Tiles == 0 || l.Unmatched != 0 {
			t.Errorf("layer %+v", l)
		}
	}
	if doc.Layers[0].Tiles+doc.Layers[1].Tiles != 24*16 {
		t.Errorf("ground and walls hold %d tiles, want every cell once", doc.Layers[0].Tiles+doc.Layers[1].Tiles)
	}

	data, err := os.ReadFile(tmx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `<image source="../tiles/ground.png" width="128" height="96">`) {
		t.Errorf("the Tiled map does not embed the sheet:\n%.600s", data)
	}
	data, err = os.ReadFile(tscn)
	if err != nil {
		t.Fatal(err)
	}
	gs := string(data)
	if !strings.Contains(gs, `[ext_resource type="TileSet" path="../tiles/ground.tres" id="1_tileset"]`) || strings.Count(gs, `type="TileMapLayer"`) != 2 || !strings.Contains(gs, `type="NavigationRegion2D"`) {
		t.Errorf("unexpected Godot scene:\n%.800s", gs)
	}
	ys, err := os.ReadFile(filepath.Join(dir, "level.tileset.yaml"))
	if err != nil || !strings.Contains(string(ys), "image: tiles/ground.png") {
		t.Fatalf("scene tileset: %v\n%s", err, ys)
	}
	s, ds, err := scene2d.Load2D(sceneOut)
	if err != nil || s.Built2D == nil {
		t.Fatalf("the scene does not load: %v %v", err, ds)
	}
	found := false
	for _, l := range s.Built2D.Layers {
		found = found || l.Map != nil
	}
	if !found {
		t.Error("the scene built no tilemap")
	}
	// kiln render draws the grid's tiles from the sheet; a scene that drew nothing would fail with empty-render.
	if code, stdout, stderr := clitest1.RunCapture(t, "render", sceneOut, "-size", "192x128", "-o", filepath.Join(dir, "level.png")); code != clicore.ExitOK {
		t.Errorf("render failed (%d): %s\n%s", code, stderr, stdout)
	}

	// -navmesh bakes the ASCII map's open cells into a navmesh NSGo Game parses, with the door tagged, the walled-off pocket reported and a preview drawn.
	asciiMap := filepath.Join(dir, "rooms.txt")
	if err := os.WriteFile(asciiMap, []byte("############\n#@...#.....#\n#....D.....#\n#....#.....#\n############\n#..#########\n#..#########\n############\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	navOut, navPNG := filepath.Join(dir, "nav", "rooms.navmesh.yaml"), filepath.Join(dir, "nav", "rooms.png")
	code, stdout, stderr = clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-map", asciiMap, "-navmesh", navOut, "-nav-radius", "4", "-navmesh-preview", navPNG, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("tilemap -navmesh failed (%d): %s\n%s", code, stderr, stdout)
	}
	var nd cliassemble3.TilemapResult
	if err := json.Unmarshal([]byte(stdout), &nd); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if nd.Navmesh == nil || nd.Navmesh.File != navOut || nd.Navmesh.Radius != 4 || nd.Navmesh.Doors == 0 || nd.Navmesh.Islands != 2 || nd.Navmesh.Preview != navPNG || nd.Scene != "" {
		t.Fatalf("unexpected navmesh report: %s", stdout)
	}
	if len(nd.Diagnostics) != 1 || nd.Diagnostics[0].Code != diag.CodeNavmeshIslands {
		t.Errorf("diagnostics %+v, want navmesh-islands for the pocket", nd.Diagnostics)
	}
	data, err = os.ReadFile(navOut)
	if err != nil {
		t.Fatal(err)
	}
	mesh, err := navbake.Parse(data)
	if err != nil {
		t.Fatalf("navbake.Parse: %v\n%s", err, data)
	}
	if _, ok := mesh.NavMesh().FindPath(core.Point{X: 24, Y: 24}, core.Point{X: 152, Y: 40}); !ok {
		t.Error("no path through the door of the written navmesh")
	}
	if _, err := os.Stat(navPNG); err != nil {
		t.Error(err)
	}

	// Through the .tsx, the map names the tileset instead of embedding it.
	code, stdout, stderr = clitest1.RunCapture(t, "tilemap", "-tileset", tsx, "-gen", "cave", "-size", "30x20", "-tmx", tmx, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("tilemap from .tsx failed (%d): %s\n%s", code, stderr, stdout)
	}
	data, err = os.ReadFile(tmx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `<tileset firstgid="1" source="../tiles/ground.tsx">`) {
		t.Errorf("the Tiled map does not name the .tsx:\n%.400s", data)
	}

	// Named .tmj, the map is Tiled JSON naming the same .tsx.
	tmj := filepath.Join(dir, "maps", "level.tmj")
	if code, stdout, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", tsx, "-gen", "cave", "-size", "30x20", "-tmx", tmj, "-json"); code != clicore.ExitOK {
		t.Fatalf("tilemap -tmx .tmj failed (%d): %s\n%s", code, stderr, stdout)
	}
	data, err = os.ReadFile(tmj)
	if err != nil {
		t.Fatal(err)
	}
	var jm struct {
		Type     string `json:"type"`
		Tilesets []struct {
			FirstGID int    `json:"firstgid"`
			Source   string `json:"source"`
		} `json:"tilesets"`
	}
	if err := json.Unmarshal(data, &jm); err != nil || jm.Type != "map" || len(jm.Tilesets) != 1 || jm.Tilesets[0].Source != "../tiles/ground.tsx" {
		t.Errorf("the Tiled JSON map does not name the .tsx: %v\n%.400s", err, data)
	}
}

// TestTilemapChunks paints a dungeon 16-tile chunks do not divide as a chunked NSGo Game scene and a chunked Tiled map: NSGo Game's ChunkStream streams the chunk files back to the tiles of the same map's unchunked scene cell for cell, the scene keeps the collision and decor layers whole, NSGo Game's LoadTiledWorld loads the .world's maps, a second run writes the same bytes and removes a stale chunk file, and a plan whose open cells reach only some chunks reports the others as tilemap-chunk-empty.
func TestTilemapChunks(t *testing.T) {
	const size = 16
	dir := t.TempDir()
	kit := filepath.Join(dir, "kit")
	if err := os.Mkdir(kit, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTilesetKit(t, kit)
	meta := filepath.Join(dir, "tiles", "ground.json")
	if code, stdout, stderr := clitest1.RunCapture(t, "tileset", "-size", "16x16", "-ss", "1", "-o", filepath.Join(dir, "tiles", "ground.png"), kit); code != clicore.ExitOK {
		t.Fatalf("tileset failed (%d): %s\n%s", code, stderr, stdout)
	}
	flags := []string{"tilemap", "-tileset", meta, "-size", "40x24", "-seed", "3", "-layers", "ground,walls,decor", "-flip", "-json"}
	whole := filepath.Join(dir, "whole.scene.yaml")
	if code, stdout, stderr := clitest1.RunCapture(t, append(flags, "-o", whole)...); code != clicore.ExitOK {
		t.Fatalf("tilemap failed (%d): %s\n%s", code, stderr, stdout)
	}
	sceneOut, tmx := filepath.Join(dir, "level.scene.yaml"), filepath.Join(dir, "maps", "level.tmx")
	chunked := append(flags, "-chunks", "16", "-o", sceneOut, "-tmx", tmx)
	code, stdout, stderr := clitest1.RunCapture(t, chunked...)
	if code != clicore.ExitOK {
		t.Fatalf("tilemap -chunks failed (%d): %s\n%s", code, stderr, stdout)
	}
	var doc cliassemble3.TilemapResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	chunkDir, world := filepath.Join(dir, "level.chunks"), filepath.Join(dir, "maps", "level.world")
	c := doc.Chunks
	if !doc.OK || c == nil || c.Size != size || c.Columns != 3 || c.Rows != 2 || c.Dir != chunkDir || c.Files == 0 || c.World != world || c.Maps != 7 || len(c.Empty) != 0 || doc.TMX != "" || len(doc.Diagnostics) != 0 {
		t.Fatalf("unexpected report: %s", stdout)
	}

	ws, ds, err := scene2d.Load2D(whole)
	if err != nil {
		t.Fatalf("the whole scene does not load: %v %v", err, ds)
	}
	var ref *gametilemap.Tilemap
	for _, l := range ws.Built2D.Layers {
		if l.Map != nil {
			ref = l.Map
		}
	}
	if ref == nil {
		t.Fatal("the whole scene built no tilemap")
	}
	cs, ds, err := scene2d.Load2D(sceneOut)
	if err != nil {
		t.Fatalf("the chunked scene does not load: %v %v", err, ds)
	}
	for _, l := range cs.Built2D.Layers {
		if l.Map != nil {
			t.Fatal("the chunked scene still holds the tile grid")
		}
	}
	sd, err := os.ReadFile(sceneOut)
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := sceneformat.Parse(sd)
	if err != nil {
		t.Fatal(err)
	}
	if len(sdoc.Layers) != 2 || sdoc.Layers[0].Name != "collision" || len(sdoc.Layers[0].Objects) != doc.Collision || len(sdoc.Layers[1].Objects) != doc.Markers {
		t.Fatalf("the chunked scene's layers: %+v", sdoc.Layers)
	}

	gm := gametilemap.NewInfinite(16, 16)
	for _, l := range ref.Layers {
		gm.Layers = append(gm.Layers, gametilemap.NewChunkedTileLayer(l.Name, size))
	}
	for i, l := range gm.Layers {
		s := gametilemap.NewChunkStream(gametilemap.ChunkStreamConfig{
			Map: gm, LayerIndex: i, LoadRadius: 3,
			Store:   gametilemap.NewDirChunkStore(filepath.Join(chunkDir, l.Name), gametilemap.ChunkFormatYAML),
			OnError: func(coord gametilemap.ChunkCoord, err error) { t.Errorf("layer %s chunk %v: %v", l.Name, coord, err) },
		})
		s.Update(core.Point{X: 8, Y: 8})
	}
	for i, l := range ref.Layers {
		for y := range ref.Height {
			for x := range ref.Width {
				if got, want := gm.TileAt(i, x, y), ref.TileAt(i, x, y); got != want {
					t.Fatalf("layer %s cell %d,%d streams as %#x, the whole scene has %#x", l.Name, x, y, got, want)
				}
			}
		}
	}

	wd, err := os.ReadFile(world)
	if err != nil {
		t.Fatal(err)
	}
	lw, err := gametilemap.LoadTiledWorld(wd, gametilemap.TiledWorldLoader{LoadMap: func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(filepath.Dir(world), filepath.FromSlash(name)))
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(lw.Levels) != c.Maps {
		t.Fatalf("the world holds %d levels, want %d", len(lw.Levels), c.Maps)
	}
	for _, lv := range lw.Levels[1:] {
		m, err := lv.Load()
		if err != nil {
			t.Fatalf("%s: %v", lv.FileName, err)
		}
		x0, y0 := int(m.Origin.X)/16, int(m.Origin.Y)/16
		for i := range ref.Layers {
			for y := range m.Height {
				for x := range m.Width {
					if got, want := m.TileAt(i, x, y), ref.TileAt(i, x0+x, y0+y); got != want {
						t.Fatalf("%s cell %d,%d is %#x, the whole scene has %#x", lv.FileName, x, y, got, want)
					}
				}
			}
		}
	}

	// A second run writes the same bytes and removes the chunk file an earlier run left.
	snapshot := func() map[string]string {
		files := map[string]string{}
		for _, root := range []string{chunkDir, filepath.Join(dir, "maps")} {
			if err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				data, err := os.ReadFile(p)
				files[p] = string(data)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
		return files
	}
	first := snapshot()
	stale := filepath.Join(chunkDir, "ground", "chunk_9_9.yaml")
	if err := os.WriteFile(stale, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, chunked...); code != clicore.ExitOK {
		t.Fatalf("second run failed (%d): %s\n%s", code, stderr, stdout)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the stale chunk file is still there: %v", err)
	}
	if second := snapshot(); !maps.Equal(first, second) {
		t.Error("a second run wrote other files or bytes")
	}

	// Open cells in the first 8 columns of a 20-column map leave chunk columns 1 and 2 without a ground tile.
	asciiMap := filepath.Join(dir, "west.txt")
	if err := os.WriteFile(asciiMap, []byte("####################\n#@.....#############\n#......#############\n####################\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-map", asciiMap, "-layers", "ground", "-chunks", "8", "-o", filepath.Join(dir, "west.scene.yaml"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("tilemap -chunks 8 failed (%d): %s\n%s", code, stderr, stdout)
	}
	doc = cliassemble3.TilemapResult{}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if c := doc.Chunks; c == nil || c.Files != 1 || !slices.Equal(c.Empty, [][2]int{{1, 0}, {2, 0}}) || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeTilemapChunkEmpty || doc.Diagnostics[0].Severity != diag.Info {
		t.Fatalf("unexpected report: %s", stdout)
	}
}

// TestTilemapLDtk paints a dungeon as an LDtk project and as a TMX: the project names the sheet by path from itself, writes the same bytes on a second run, and NSGo Game's LDtk loader reads it to the tiles, solid cells and markers its Tiled loader reads from the TMX.
func TestTilemapLDtk(t *testing.T) {
	dir := t.TempDir()
	kit := filepath.Join(dir, "kit")
	if err := os.Mkdir(kit, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTilesetKit(t, kit)
	meta := filepath.Join(dir, "tiles", "ground.json")
	if code, stdout, stderr := clitest1.RunCapture(t, "tileset", "-size", "16x16", "-ss", "1", "-o", filepath.Join(dir, "tiles", "ground.png"), kit); code != clicore.ExitOK {
		t.Fatalf("tileset failed (%d): %s\n%s", code, stderr, stdout)
	}
	ldtk := filepath.Join(dir, "maps", "level.ldtk")
	tmx := filepath.Join(dir, "maps", "level.tmx")
	args := []string{"tilemap", "-tileset", meta, "-size", "24x16", "-seed", "3", "-layers", "ground,walls,decor", "-ldtk", ldtk, "-tmx", tmx, "-json"}
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("tilemap failed (%d): %s\n%s", code, stderr, stdout)
	}
	var doc cliassemble3.TilemapResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if !doc.OK || doc.LDtk != ldtk || doc.TMX != tmx || doc.Scene != "" {
		t.Fatalf("unexpected report: %s", stdout)
	}
	data, err := os.ReadFile(ldtk)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"relPath": "../tiles/ground.png"`) || !strings.Contains(string(data), `"jsonVersion": "1.5.3"`) {
		t.Errorf("unexpected LDtk project:\n%.600s", data)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
		t.Fatalf("second run failed (%d): %s\n%s", code, stderr, stdout)
	}
	again, err := os.ReadFile(ldtk)
	if err != nil || string(again) != string(data) {
		t.Fatalf("a second run wrote different bytes: %v", err)
	}

	gl, err := gametilemap.LoadLDtk(data, "", nil)
	if err != nil {
		t.Fatalf("NSGo Game cannot load the project: %v", err)
	}
	x, err := os.ReadFile(tmx)
	if err != nil {
		t.Fatal(err)
	}
	gx, err := gametilemap.LoadTiled(x, gametilemap.TilesetLoader{})
	if err != nil {
		t.Fatalf("NSGo Game cannot load the TMX: %v", err)
	}
	if gl.Width != 24 || gl.Height != 16 || gl.Tilesets[0].Image.URI != "../tiles/ground.png" {
		t.Fatalf("NSGo Game reads a %dx%d level of %+v", gl.Width, gl.Height, gl.Tilesets[0])
	}
	for _, name := range []string{"ground", "walls"} {
		ll, lx := gl.Layer(name), gx.Layer(name)
		if ll == nil || lx == nil || !slices.Equal(ll.Data, lx.Data) {
			t.Fatalf("NSGo Game reads layer %s differently from the project and the TMX", name)
		}
	}
	solid := 0
	for y := range 16 {
		for x := range 24 {
			if gl.FlagsAt(x, y)&gametilemap.TileSolid != 0 {
				solid++
			}
		}
	}
	if solid != doc.SolidCells {
		t.Errorf("the project makes %d cells solid, want %d", solid, doc.SolidCells)
	}
	markers := 0
	for _, l := range gl.Objects {
		if l.Name == "decor" {
			markers = len(l.Objects)
		}
	}
	if markers != doc.Markers {
		t.Errorf("the project holds %d markers, want %d", markers, doc.Markers)
	}
}

// TestTilemapIsometric renders the slab kit as iso tiles and lays a wave function collapse plan out on a staggered map with occluders: every ground cell has a tile, the Tiled map is staggered, the Godot scene paints with a TileSet of its own laid out as Tiled lays the map out with an occluder per walls tile, NSGo Game renders the Tiled map, and an NSGo Game scene, whose inline grid is orthogonal, is refused.
func TestTilemapIsometric(t *testing.T) {
	dir := t.TempDir()
	kit := filepath.Join(dir, "kit")
	if err := os.Mkdir(kit, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTilesetKit(t, kit)
	meta := filepath.Join(dir, "tiles", "iso.json")
	if code, stdout, stderr := clitest1.RunCapture(t, "tileset", "-view", "iso", "-size", "32x32", "-ss", "1", "-o", filepath.Join(dir, "tiles", "iso.png"), kit); code != clicore.ExitOK {
		t.Fatalf("tileset failed (%d): %s\n%s", code, stderr, stdout)
	}
	tmx := filepath.Join(dir, "maps", "iso.tmx")
	tscn := filepath.Join(dir, "godot", "iso.tscn")
	code, stdout, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-orientation", "staggered", "-gen", "wfc", "-size", "12x20", "-seed", "2", "-layers", "ground,walls", "-occluders", "-tmx", tmx, "-godot", tscn, "-nav", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("tilemap failed (%d): %s\n%s", code, stderr, stdout)
	}
	var doc cliassemble3.TilemapResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if !doc.OK || doc.Orientation != "staggered" || doc.StaggerAxis != "y" || doc.StaggerIndex != "odd" || doc.Gen != "wfc" || doc.Width != 12 || doc.Height != 20 || doc.TileHeight != 32 || doc.Occluders == 0 || doc.Layers[0].Tiles == 0 || doc.Layers[0].Unmatched != 0 {
		t.Fatalf("unexpected report: %s", stdout)
	}
	tres := filepath.Join(dir, "godot", "iso.tres")
	if doc.GodotTileset != tres {
		t.Errorf("the Godot TileSet is %q, want %q", doc.GodotTileset, tres)
	}
	data, err := os.ReadFile(tres)
	if err != nil {
		t.Fatal(err)
	}
	ts := string(data)
	for _, want := range []string{`path="../tiles/iso.png"`, "tile_shape = 1\n", "tile_size = Vector2i(32, 16)\n", "/texture_origin = Vector2i(0, 8)\n", `type="OccluderPolygon2D"`, "occlusion_layer_0/light_mask = 1\n"} {
		if !strings.Contains(ts, want) {
			t.Errorf("the TileSet lacks %q:\n%.800s", want, ts)
		}
	}
	if strings.Contains(ts, "tile_layout") {
		t.Errorf("a staggered map shifting odd rows takes Godot's default layout:\n%.800s", ts)
	}
	data, err = os.ReadFile(tscn)
	if err != nil {
		t.Fatal(err)
	}
	if gs := string(data); !strings.Contains(gs, `[ext_resource type="TileSet" path="iso.tres" id="1_tileset"]`) || !strings.Contains(gs, `type="CollisionPolygon2D"`) || !strings.Contains(gs, "occlusion_enabled = false") {
		t.Errorf("unexpected Godot scene:\n%.800s", gs)
	}
	data, err = os.ReadFile(tmx)
	if err != nil {
		t.Fatal(err)
	}
	if m := string(data); !strings.Contains(m, `orientation="staggered"`) || !strings.Contains(m, `staggeraxis="y" staggerindex="odd"`) || !strings.Contains(m, `<objectgroup id="4" name="occluders">`) {
		t.Errorf("unexpected Tiled map:\n%.600s", m)
	}

	// NSGo Game draws the Tiled map through a scene's tilemap source.
	scene := filepath.Join(dir, "iso.scene.yaml")
	if err := os.WriteFile(scene, []byte("version: 3\nname: iso\nvirtualWidth: 400\nvirtualHeight: 176\nlayers:\n  - name: map\n    space: world\n    tilemap:\n      source: maps/iso.tmx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "render", scene, "-size", "400x176", "-o", filepath.Join(dir, "iso.png")); code != clicore.ExitOK {
		t.Errorf("render failed (%d): %s\n%s", code, stderr, stdout)
	}

	// The same map as Tiled JSON embeds the sheet, and a scene's tilemap source draws it too.
	tmj := filepath.Join(dir, "maps", "iso.tmj")
	if code, stdout, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-orientation", "staggered", "-gen", "wfc", "-size", "12x20", "-seed", "2", "-layers", "ground,walls", "-occluders", "-tmx", tmj, "-json"); code != clicore.ExitOK {
		t.Fatalf("tilemap -tmx .tmj failed (%d): %s\n%s", code, stderr, stdout)
	}
	data, err = os.ReadFile(tmj)
	if err != nil {
		t.Fatal(err)
	}
	if m := string(data); !strings.Contains(m, `"orientation": "staggered"`) || !strings.Contains(m, `"staggeraxis": "y"`) || !strings.Contains(m, `"image": "../tiles/iso.png"`) || !strings.Contains(m, `"name": "occluders"`) {
		t.Errorf("unexpected Tiled JSON map:\n%.600s", m)
	}
	if err := os.WriteFile(scene, []byte("version: 3\nname: iso\nvirtualWidth: 400\nvirtualHeight: 176\nlayers:\n  - name: map\n    space: world\n    tilemap:\n      source: maps/iso.tmj\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "render", scene, "-size", "400x176", "-o", filepath.Join(dir, "iso-tmj.png")); code != clicore.ExitOK {
		t.Errorf("render of the .tmj failed (%d): %s\n%s", code, stderr, stdout)
	}

	if code, _, _ := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-o", filepath.Join(dir, "iso.scene.yaml")); code != clicore.ExitUsage {
		t.Errorf("an isometric NSGo Game scene: exit %d, want %d", code, clicore.ExitUsage)
	}
	if code, _, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-ldtk", filepath.Join(dir, "iso.ldtk")); code != clicore.ExitUsage || !strings.Contains(stderr, "square grids only") {
		t.Errorf("an isometric LDtk project: exit %d, want %d: %s", code, clicore.ExitUsage, stderr)
	}
	if code, _, _ := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-orientation", "hexagonal", "-tmx", tmx); code == clicore.ExitOK {
		t.Error("iso tiles laid out on a hexagonal map")
	}
}

// TestTilemapUsage rejects contradictory flags before reading anything.
func TestTilemapUsage(t *testing.T) {
	for _, args := range [][]string{
		{"tilemap"},
		{"tilemap", "-tileset", "x.json", "-gen", "maze"},
		{"tilemap", "-tileset", "x.json", "-orientation", "hex"},
		{"tilemap", "-tileset", "x.json", "-stagger-index", "odd-rows"},
		{"tilemap", "-tileset", "x.json", "-occluders", "-tmx", "m.tmx"},
		{"tilemap", "-tileset", "x.json", "-occluders", "-layers", "ground,walls"},
		{"tilemap", "-tileset", "x.json", "-gen", "ascii"},
		{"tilemap", "-tileset", "x.json", "-map", "m.txt", "-size", "10x10"},
		{"tilemap", "-tileset", "x.json", "-layers", "ground,props"},
		{"tilemap", "-tileset", "x.json", "-nav"},
		{"tilemap", "-tileset", "x.json", "-o", "map.yaml"},
		{"tilemap", "-tileset", "x.json", "-ldtk", "map.json"},
		{"tilemap", "-tileset", "x.json", "-ldtk", "map.ldtk", "-flip"},
		{"tilemap", "-tileset", "x.json", "-nav-radius", "4"},
		{"tilemap", "-tileset", "x.json", "-navmesh-preview", "nav.png"},
		{"tilemap", "-tileset", "x.json", "-navmesh", "nav.json"},
		{"tilemap", "-tileset", "x.json", "-navmesh", "nav.yaml", "-nav-radius", "-1"},
		{"tilemap", "-tileset", "x.json", "-chunks", "12"},
		{"tilemap", "-tileset", "x.json", "-chunks", "512"},
		{"tilemap", "-tileset", "x.json", "-chunks", "16", "-layers", "decor"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
