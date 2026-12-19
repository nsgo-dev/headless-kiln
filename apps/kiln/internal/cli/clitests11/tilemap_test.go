package clitests11

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scene2d"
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
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
