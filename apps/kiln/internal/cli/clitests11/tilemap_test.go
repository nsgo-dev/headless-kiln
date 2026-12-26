package clitests11

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind/navbake"
	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo-game/pkg/tilemap/tileshape"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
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

	// With -events the scene's chest, stairs and door are map events, and the map's chest and stairs need -chest-item and -stairs-to.
	rooms := filepath.Join(dir, "rooms.txt")
	if err := os.WriteFile(rooms, []byte("#########\n#@..D..C#\n#...#.S.#\n#########\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	evScene := filepath.Join(dir, "events.scene.yaml")
	for _, args := range [][]string{
		{"-events", "-stairs-to", "down.scene.yaml"},
		{"-events", "-chest-item", "potion"},
	} {
		if code, stdout, stderr := clitest1.RunCapture(t, append([]string{"tilemap", "-tileset", meta, "-map", rooms, "-o", evScene}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d: %s\n%s", args, code, clicore.ExitUsage, stderr, stdout)
		}
	}
	code, stdout, stderr = clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-map", rooms, "-o", evScene, "-events", "-chest-item", "potion", "-stairs-to", "down.scene.yaml@1,2", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("tilemap -events failed (%d): %s\n%s", code, stderr, stdout)
	}
	doc = cliassemble3.TilemapResult{}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || doc.MapEvents != 3 {
		t.Fatalf("%v: want 3 map events\n%s", err, stdout)
	}
	evs, ds, err := scene2d.Load2D(evScene)
	if err != nil || evs.Built2D == nil {
		t.Fatalf("%v\n%v", err, ds)
	}
	for _, id := range []string{"chest-0", "stairs-0", "door-0"} {
		if st, ok := evs.Built2D.MapEventState(id); !ok || st.ActivePage != 0 {
			t.Errorf("%s: map event %+v, %v", id, st, ok)
		}
	}
}

// TestTilemapChunks paints a dungeon 16-tile chunks do not divide as a chunked NSGo Game scene and a chunked Tiled map: the scene's grid names the chunk files, so NSGo Game builds it streaming every tile layer, NSGo Game's ChunkStream streams the chunk files back to the tiles of the same map's unchunked scene cell for cell, the scene keeps the collision and decor layers whole, NSGo Game's LoadTiledWorld loads the .world's maps, a second run writes the same bytes and removes a stale chunk file, and a plan whose open cells reach only some chunks reports the others as tilemap-chunk-empty.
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
	if l := cs.Built2D.Layers[0]; l.Map == nil || len(l.ChunkStreams) != len(ref.Layers) || l.Map.Width != 0 {
		t.Fatalf("the chunked scene's map layer does not stream its %d tile layers: %+v", len(ref.Layers), l)
	}
	sd, err := os.ReadFile(sceneOut)
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := sceneformat.Parse(sd)
	if err != nil {
		t.Fatal(err)
	}
	if len(sdoc.Layers) != 3 || sdoc.Layers[0].Name != "map" || sdoc.Layers[1].Name != "collision" || len(sdoc.Layers[1].Objects) != doc.Collision || len(sdoc.Layers[2].Objects) != doc.Markers {
		t.Fatalf("the chunked scene's layers: %+v", sdoc.Layers)
	}
	if c := sdoc.Layers[0].Tilemap.Chunks; c == nil || c.Dir != "level.chunks" || c.Size != size {
		t.Fatalf("the chunked scene's grid names chunks %+v", c)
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

	// With -ldtk-rules the tile layers are auto-layers of the collision grid, and NSGo Game draws their baked tiles as the TMX's.
	rules := filepath.Join(dir, "maps", "rules.ldtk")
	if code, stdout, stderr := clitest1.RunCapture(t, append(args, "-ldtk", rules, "-ldtk-rules")...); code != clicore.ExitOK {
		t.Fatalf("tilemap -ldtk-rules failed (%d): %s\n%s", code, stderr, stdout)
	}
	data, err = os.ReadFile(rules)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), `"__type": "AutoLayer"`) != 4 || !strings.Contains(string(data), `"autoSourceLayerDefUid"`) || !strings.Contains(string(data), `"outOfBoundsValue": 1`) {
		t.Errorf("unexpected LDtk project:\n%.600s", data)
	}
	if gl, err = gametilemap.LoadLDtk(data, "", nil); err != nil {
		t.Fatalf("NSGo Game cannot load the project with rules: %v", err)
	}
	for _, name := range []string{"ground", "walls"} {
		ll, lx := gl.Layer(name), gx.Layer(name)
		if ll == nil || !slices.Equal(ll.Data, lx.Data) {
			t.Fatalf("NSGo Game reads layer %s differently from the project with rules and the TMX", name)
		}
	}
}

// TestTilemapIsometric renders the slab kit as iso tiles and lays a wave function collapse plan out on a staggered map with occluders: every ground cell has a tile, the Tiled map is staggered, the Godot scene paints with a TileSet of its own laid out as Tiled lays the map out with an occluder per walls tile, NSGo Game renders the Tiled map, and NSGo Game builds the map's own scene as a staggered grid streaming its chunks, while a Tiled world of chunks is refused.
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

	// An NSGo Game scene's inline grid takes the map's orientation, so it loads without the Tiled map, also streaming its chunks; a Tiled world of chunks stays orthogonal.
	isoScene := filepath.Join(dir, "iso.scene.yaml")
	if code, stdout, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-orientation", "staggered", "-gen", "wfc", "-size", "12x20", "-seed", "2", "-layers", "ground,walls", "-chunks", "8", "-o", isoScene, "-json"); code != clicore.ExitOK {
		t.Fatalf("tilemap -o of a staggered map failed (%d): %s\n%s", code, stderr, stdout)
	}
	if s, ds, err := scene2d.Load2D(isoScene); err != nil || s.Built2D == nil || s.Built2D.Layers[0].Map == nil || s.Built2D.Layers[0].Map.Orientation != gametilemap.OrientationStaggered || len(s.Built2D.Layers[0].ChunkStreams) != 2 {
		t.Errorf("the staggered scene does not load as a streamed staggered grid: %v %v", err, ds)
	}
	if code, _, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-chunks", "8", "-tmx", tmx); code != clicore.ExitUsage || !strings.Contains(stderr, "orthogonal map only") {
		t.Errorf("a Tiled world of an isometric map: exit %d, want %d: %s", code, clicore.ExitUsage, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-ldtk", filepath.Join(dir, "iso.ldtk")); code != clicore.ExitUsage || !strings.Contains(stderr, "square grids only") {
		t.Errorf("an isometric LDtk project: exit %d, want %d: %s", code, clicore.ExitUsage, stderr)
	}
	if code, _, _ := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-orientation", "hexagonal", "-tmx", tmx); code == clicore.ExitOK {
		t.Error("iso tiles laid out on a hexagonal map")
	}
	if code, _, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-rules", filepath.Join(dir, "iso.rules.yaml"), "-tmx", tmx); code != clicore.ExitUsage || !strings.Contains(stderr, "left and right or up and down") {
		t.Errorf("-rules on an isometric map: exit %d, want %d: %s", code, clicore.ExitUsage, stderr)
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
		{"tilemap", "-tileset", "x.json", "-ldtk-rules"},
		{"tilemap", "-tileset", "x.json", "-nav-radius", "4"},
		{"tilemap", "-tileset", "x.json", "-navmesh-preview", "nav.png"},
		{"tilemap", "-tileset", "x.json", "-navmesh", "nav.json"},
		{"tilemap", "-tileset", "x.json", "-navmesh", "nav.yaml", "-nav-radius", "-1"},
		{"tilemap", "-tileset", "x.json", "-chunks", "12"},
		{"tilemap", "-tileset", "x.json", "-chunks", "512"},
		{"tilemap", "-tileset", "x.json", "-chunks", "16", "-layers", "decor"},
		{"tilemap", "-tileset", "x.json", "-one-way", "-tmx", "m.tmx"},
		{"tilemap", "-tileset", "x.json", "-rules", "rules.json"},
		{"tilemap", "-tileset", "x.json", "-chest-item", "potion"},
		{"tilemap", "-tileset", "x.json", "-events", "-layers", "ground"},
		{"tilemap", "-tileset", "x.json", "-events", "-tmx", "m.tmx"},
		{"tilemap", "-tileset", "x.json", "-events", "-stairs-to", "down.scene.yaml@1"},
		{"tilemap", "-tileset", "x.json", "-events", "-stairs-to", "@-1,2"},
		{"tileset", "-one-way", "kit"},
		{"tileset", "-one-way", "-layout", "wang-corner", "-tiled", "t.tsx", "kit"},
		{"tileset", "-nsgo", "t.yaml", "kit"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

// ledgeMap is a side-view room of kiln gen kit dungeon's characters with floating ledges one tile thick and a light.
const ledgeMap = `##############
#............#
#..L.........#
#.....###....#
#............#
#..###....##.#
#............#
#.@..........#
##############
`

// TestTilesetNSGoPhysics renders the slab kit's blob tileset with -nsgo, -tiled and -one-way and paints a side-view room with it: the YAML tileset and the .tsx carry the traced shapes, the scene's occluder2d casts the walls' shapes and its light marker lights them, and NSGo Game's tileshape builds the walls' outline from the collision layer. With KILN_TILESET_NSGO_PREVIEW set to a directory it draws the room before (the box colliders of whole solid cells) and after (the outline and one-way tops tileshape derives from the tileset) there.
func TestTilesetNSGoPhysics(t *testing.T) {
	dir := t.TempDir()
	kit := filepath.Join(dir, "kit")
	if err := os.Mkdir(kit, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTilesetKit(t, kit)
	sheet := filepath.Join(dir, "tiles", "ground.png")
	tsx := filepath.Join(dir, "tiles", "ground.tsx")
	own := filepath.Join(dir, "tiles", "ground.tileset.yaml")
	if code, stdout, stderr := clitest1.RunCapture(t, "tileset", "-size", "16x16", "-ss", "1", "-tiled", tsx, "-nsgo", own, "-one-way", "-o", sheet, kit); code != clicore.ExitOK {
		t.Fatalf("tileset failed (%d): %s\n%s", code, stderr, stdout)
	}
	data, err := os.ReadFile(own)
	if err != nil {
		t.Fatal(err)
	}
	tsDoc, err := gametilemap.ParseTileset(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	ledges := 0
	for _, td := range tsDoc.Tiles {
		if td.Physics[tileset.NSGoPhysicsLayer].OneWay {
			ledges++
		}
	}
	if tsDoc.Image != "ground.png" || len(tsDoc.Tiles) != 47 || len(tsDoc.Terrains) != 1 || len(tsDoc.NavigationLayers) != 1 || ledges != 4 {
		t.Fatalf("tileset: image %q, %d tiles, terrains %+v, %d ledges", tsDoc.Image, len(tsDoc.Tiles), tsDoc.Terrains, ledges)
	}
	if raw, err := os.ReadFile(tsx); err != nil || strings.Count(string(raw), "<objectgroup") != 47 || strings.Count(string(raw), `name="oneWay"`) != 4 {
		t.Fatalf("the .tsx lacks collision objects: %v", err)
	}

	mapFile := filepath.Join(dir, "room.txt")
	if err := os.WriteFile(mapFile, []byte(ledgeMap), 0o644); err != nil {
		t.Fatal(err)
	}
	sceneOut := filepath.Join(dir, "room.scene.yaml")
	if code, stdout, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", filepath.Join(dir, "tiles", "ground.json"), "-map", mapFile, "-layers", "ground,walls,decor", "-one-way", "-o", sceneOut); code != clicore.ExitOK {
		t.Fatalf("tilemap failed (%d): %s\n%s", code, stderr, stdout)
	}
	s, ds, err := scene2d.Load2D(sceneOut)
	if err != nil || s.Built2D == nil {
		t.Fatalf("%v\n%v", err, ds)
	}
	var gm *gametilemap.Tilemap
	for _, l := range s.Built2D.Layers {
		if l.Map != nil {
			gm = l.Map
		}
	}
	if gm == nil {
		t.Fatal("the scene built no tilemap")
	}
	ls, err := sceneformat.BuildLights2D(s.Built2D)
	if err != nil {
		t.Fatal(err)
	}
	if ls == nil || len(ls.Lights) != 1 || len(ls.Occluders) == 0 {
		t.Fatalf("lights2d: %+v", ls)
	}
	v := tileshape.New(gm, tileshape.Options{LayerNames: []string{"walls"}, PhysicsLayer: tileset.NSGoPhysicsLayer})
	outline := v.Outline()
	// A one-way ledge's tops are slopes but never part of the solid outline.
	walls := slices.IndexFunc(gm.Layers, func(l gametilemap.TileLayer) bool { return l.Name == "walls" })
	var tops [][2]core.Point
	for _, sl := range v.Slopes() {
		gid := gm.TileAt(walls, int(sl.A.X+sl.B.X)/32, int(sl.A.Y)/16)
		if tp, ok := gm.TilePhysics(gid, tileset.NSGoPhysicsLayer); ok && tp.OneWay && sl.A.Y == sl.B.Y {
			tops = append(tops, [2]core.Point{sl.A, sl.B})
		}
	}
	if len(outline) == 0 || len(tops) == 0 {
		t.Fatalf("tileshape: %d outline segments, %d one-way tops", len(outline), len(tops))
	}

	out := os.Getenv("KILN_TILESET_NSGO_PREVIEW")
	if out == "" {
		return
	}
	tiles := decodeTilesetSheet(t, sheet)
	const scale = 4
	room := image.NewNRGBA(image.Rect(0, 0, gm.Width*16*scale, gm.Height*16*scale))
	draw.Draw(room, room.Bounds(), &image.Uniform{color.NRGBA{24, 26, 34, 255}}, image.Point{}, draw.Src)
	for li := range gm.Layers {
		for row := range gm.Height {
			for col := range gm.Width {
				gid := gm.TileAt(li, col, row) & gametilemap.TileIDMask
				if gid == 0 {
					continue
				}
				id := int(gid - 1)
				sx, sy := id%8*16, id/8*16
				for y := range 16 * scale {
					for x := range 16 * scale {
						c := tiles.NRGBAAt(sx+x/scale, sy+y/scale)
						if li == walls {
							// The walls layer paints the same terrain; stone-tint it apart from the floor.
							c.R, c.G, c.B = uint8(float64(c.G)*0.75), uint8(float64(c.G)*0.62), uint8(float64(c.G)*0.5)
						}
						if c.A > 0 {
							room.SetNRGBA(col*16*scale+x, row*16*scale+y, c)
						}
					}
				}
			}
		}
	}
	before := image.NewNRGBA(room.Bounds())
	copy(before.Pix, room.Pix)
	raw, err := os.ReadFile(sceneOut)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	blue := color.NRGBA{80, 160, 255, 255}
	for _, l := range doc.Layers {
		if l.Name != "collision" {
			continue
		}
		for _, o := range l.Objects {
			c := o.Components[sceneformat.Collider2DComponentName].(map[string]any)
			w, h := previewNum(c["width"]), previewNum(c["height"])
			x0, y0, x1, y1 := float64(o.X)-w/2, float64(o.Y)-h/2, float64(o.X)+w/2, float64(o.Y)+h/2
			for _, e := range [][4]float64{{x0, y0, x1, y0}, {x1, y0, x1, y1}, {x1, y1, x0, y1}, {x0, y1, x0, y0}} {
				previewLine(before, e[0]*scale, e[1]*scale, e[2]*scale, e[3]*scale, blue)
			}
		}
	}
	after := room
	for _, sg := range outline {
		previewLine(after, float64(sg.A.X)*scale, float64(sg.A.Y)*scale, float64(sg.B.X)*scale, float64(sg.B.Y)*scale, color.NRGBA{255, 70, 70, 255})
	}
	for _, sl := range tops {
		for d := 1.0; d <= 7; d += 2 {
			previewLine(after, float64(sl[0].X)*scale, float64(sl[0].Y)*scale-d, float64(sl[1].X)*scale, float64(sl[1].Y)*scale-d, color.NRGBA{255, 220, 60, 255})
		}
	}
	for _, l := range ls.Lights {
		for k := range 64 {
			a := float64(k) * 2 * math.Pi / 64
			previewLine(after, float64(l.X)*scale, float64(l.Y)*scale, (float64(l.X)+5*math.Cos(a))*scale, (float64(l.Y)+5*math.Sin(a))*scale, color.NRGBA{255, 200, 120, 255})
		}
	}
	for name, img := range map[string]*image.NRGBA{"before.png": before, "after.png": after} {
		f, err := os.Create(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

// previewNum reads a number a scene's component map holds.
func previewNum(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return 0
}

// previewLine draws a two-pixel line from (x0, y0) to (x1, y1) on img.
func previewLine(img *image.NRGBA, x0, y0, x1, y1 float64, c color.NRGBA) {
	n := int(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))) + 1
	for i := 0; i <= n; i++ {
		f := float64(i) / float64(n)
		x, y := int(x0+(x1-x0)*f), int(y0+(y1-y0)*f)
		for _, d := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
			if image.Pt(x+d[0], y+d[1]).In(img.Rect) {
				img.SetNRGBA(x+d[0], y+d[1], c)
			}
		}
	}
}

// TestTilemapNSGoRules renders the slab kit's blob tileset and writes its adjacency with -rules beside a wfc and a bsp map: the rule set NSGo Game parses is the same for both plans, every tile of each map's ground layer is one of its tiles and every pair of neighbouring tiles one of its pairs, and a ground layer NSGo Game's WFC lays out from it with a fixed seed, put in place of Kiln's in the -o scene, renders with the tileset. With KILN_TILEMAP_RULES_PREVIEW set to a directory it writes that render there as nsgo-wfc.png.
func TestTilemapNSGoRules(t *testing.T) {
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
	const w, h = 24, 16
	var first []byte
	var nr *procgen.Rules
	for _, gen := range []string{"wfc", "bsp"} {
		rules := filepath.Join(dir, "rules", gen+".rules.yaml")
		sceneOut := filepath.Join(dir, gen+".scene.yaml")
		code, stdout, stderr := clitest1.RunCapture(t, "tilemap", "-tileset", meta, "-gen", gen, "-size", fmt.Sprintf("%dx%d", w, h), "-seed", "3", "-layers", "ground", "-rules", rules, "-o", sceneOut, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("%s: tilemap failed (%d): %s\n%s", gen, code, stderr, stdout)
		}
		var doc cliassemble3.TilemapResult
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("%v\n%s", err, stdout)
		}
		data, err := os.ReadFile(rules)
		if err != nil {
			t.Fatal(err)
		}
		if nr, err = procgen.ParseRules(data); err != nil {
			t.Fatal(err)
		}
		if doc.NSGoRules == nil || doc.NSGoRules.File != rules || doc.NSGoRules.Tiles != len(nr.Tiles) || doc.NSGoRules.Neighbors != len(nr.Neighbors) || doc.Scene != sceneOut {
			t.Fatalf("%s: unexpected report: %s", gen, stdout)
		}
		if first == nil {
			first = data
		} else if !bytes.Equal(first, data) {
			t.Fatalf("the %s plan wrote other rules than the wfc plan", gen)
		}
		pairs := map[procgen.Neighbor]bool{}
		for _, n := range nr.Neighbors {
			pairs[n] = true
		}
		rows := groundRows(t, sceneOut)
		for y, row := range rows {
			for x, c := range row {
				if nr.Index(c) < 0 {
					t.Fatalf("%s: ground cell %d,%d holds %q, no tile of the rules", gen, x, y, c)
				}
				if x+1 < len(row) && !pairs[procgen.Neighbor{Left: c, Right: row[x+1]}] {
					t.Fatalf("%s: %s left of %s at %d,%d is no pair of the rules", gen, c, row[x+1], x, y)
				}
				if y+1 < len(rows) && !pairs[procgen.Neighbor{Up: c, Down: rows[y+1][x]}] {
					t.Fatalf("%s: %s above %s at %d,%d is no pair of the rules", gen, c, rows[y+1][x], x, y)
				}
			}
		}
	}

	// A game lays a new ground layer out with NSGo Game's WFC and draws it with the -o scene's tileset.
	g, err := procgen.WFC(random.New(5), procgen.WFCConfig{Width: w, Height: h, Rules: nr})
	if err != nil {
		t.Fatal(err)
	}
	sceneOut := filepath.Join(dir, "wfc.scene.yaml")
	data, err := os.ReadFile(sceneOut)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	ground := 0
	for li := range doc.Layers {
		tm := doc.Layers[li].Tilemap
		if tm == nil {
			continue
		}
		for ti := range tm.TileLayers {
			for y := range h {
				cells := make([]string, w)
				for x := range w {
					cells[x] = nr.Tiles[g.At(x, y)].Name
					if cells[x] != "." {
						ground++
					}
				}
				tm.TileLayers[ti].Rows[y] = strings.Join(cells, " ")
			}
		}
	}
	if ground == 0 {
		t.Fatalf("NSGo Game's WFC laid out no ground:\n%s", g)
	}
	if data, err = sceneformat.Encode(doc); err != nil {
		t.Fatal(err)
	}
	generated := filepath.Join(dir, "generated.scene.yaml")
	if err := os.WriteFile(generated, data, 0o644); err != nil {
		t.Fatal(err)
	}
	pngOut := filepath.Join(dir, "nsgo-wfc.png")
	if code, stdout, stderr := clitest1.RunCapture(t, "render", generated, "-size", fmt.Sprintf("%dx%d", w*16, h*16), "-o", pngOut); code != clicore.ExitOK {
		t.Fatalf("render failed (%d): %s\n%s", code, stderr, stdout)
	}
	if out := os.Getenv("KILN_TILEMAP_RULES_PREVIEW"); out != "" {
		img, err := os.ReadFile(pngOut)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "nsgo-wfc.png"), img, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// groundRows are the cells of the ground tile layer of the scene at path, row by row.
func groundRows(t *testing.T, path string) [][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range doc.Layers {
		if l.Tilemap == nil {
			continue
		}
		for _, tl := range l.Tilemap.TileLayers {
			if tl.Name == "ground" {
				var rows [][]string
				for _, r := range tl.Rows {
					rows = append(rows, strings.Fields(r))
				}
				return rows
			}
		}
	}
	t.Fatalf("%s has no ground tile layer", path)
	return nil
}
