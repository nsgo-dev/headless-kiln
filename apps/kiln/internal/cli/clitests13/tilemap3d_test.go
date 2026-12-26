package clitests13

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdt"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// tilemapFixture copies the tilemap3d package's test maps, mappings and tileset into a fresh directory and makes the kiln modular kit of 1 m cells their kit rules name, with kiln modular itself.
func tilemapFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join("..", "level", "tilemap3d", "testdata")
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "modular", "-grid", "1", "-wall-height", "1", "-out-dir", filepath.Join(dir, "kit")); code != clicore.ExitOK {
		t.Fatalf("modular: exit %d\n%s", code, stderr)
	}
	return dir
}

func runTilemap3d(t *testing.T, args ...string) cmdt.Tilemap3dResult {
	t.Helper()
	args = append([]string{"tilemap3d", "-json"}, args...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc cmdt.Tilemap3dResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("kiln %s: exit %d %+v\n%s", strings.Join(args, " "), code, doc.Result, stderr)
	}
	return doc
}

// TestTilemap3dEndToEnd builds the Tiled dungeon and the LDtk meadow through the command line: the reports count what the maps hold, every listed file is written, a second run writes the same bytes, and kiln render draws the dungeon from the level's own camera like the golden.
func TestTilemap3dEndToEnd(t *testing.T) {
	dir := tilemapFixture(t)
	scene := filepath.Join(dir, "dungeon.scene.yaml")
	doc := runTilemap3d(t, filepath.Join(dir, "dungeon.tmj"), "-o", scene)
	if doc.Format != "tiled" || doc.Width != 12 || doc.Height != 10 || doc.Tiles != 163 || doc.Mapped != 161 || doc.Blocks != 37 || doc.Ramps != 2 || doc.KitPieces != 5 {
		t.Errorf("dungeon report: %+v", doc.Report)
	}
	if len(doc.Unmapped) != 1 || doc.Unmapped[0].Tile == nil || *doc.Unmapped[0].Tile != 13 || doc.Unmapped[0].Count != 2 {
		t.Errorf("unmapped %+v, want tile 13 twice", doc.Unmapped)
	}
	if doc.Colliders.Mode != "boxes" || doc.Colliders.Boxes == 0 || doc.Nodes.Spawns != 1 || doc.Nodes.Triggers != 1 || doc.Nodes.Lights != 1 {
		t.Errorf("colliders %+v nodes %+v", doc.Colliders, doc.Nodes)
	}
	if doc.Scene != scene || len(doc.Files) == 0 || len(doc.Chunks) == 0 || doc.Triangles == 0 {
		t.Fatalf("outputs: scene %q, %d files, %d chunks, %d triangles", doc.Scene, len(doc.Files), len(doc.Chunks), doc.Triangles)
	}
	first := map[string][]byte{}
	for _, f := range append([]string{doc.Scene}, doc.Files...) {
		data, err := os.ReadFile(f)
		if err != nil || len(data) == 0 {
			t.Fatalf("output %s: %v", f, err)
		}
		first[filepath.Base(f)] = data
	}
	// kit pieces are named by path from the scene, so the second scene sits beside the first
	doc2 := runTilemap3d(t, filepath.Join(dir, "dungeon.tmj"), "-mapping", filepath.Join(dir, "dungeon.tilemap3d.yaml"), "-o", filepath.Join(dir, "again.scene.yaml"))
	if len(doc2.Files) != len(doc.Files) {
		t.Fatalf("a second run wrote %d files, the first %d", len(doc2.Files), len(doc.Files))
	}
	for _, f := range doc2.Files {
		if data, err := os.ReadFile(f); err != nil || !bytes.Equal(data, first[filepath.Base(f)]) {
			t.Errorf("a second run wrote different bytes for %s (%v)", filepath.Base(f), err)
		}
	}

	meadow := runTilemap3d(t, filepath.Join(dir, "meadow.ldtk"), "-o", filepath.Join(dir, "meadow.scene.yaml"))
	if meadow.Format != "ldtk" || meadow.Width != 10 || meadow.Height != 8 || meadow.KitPieces != 5 || meadow.AutotileMisses != 0 || meadow.Nodes.Spawns != 1 || meadow.Crosses == 0 {
		t.Errorf("meadow report: %+v", meadow.Report)
	}

	png := filepath.Join(dir, "dungeon.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", scene, "-camera", "camera", "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s", code, stderr)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "tilemap3d.png"), clitest2.DecodePNGFile(t, png), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestTilemap3dRejects checks that a map without its mapping file fails with an error that names the file.
func TestTilemap3dRejects(t *testing.T) {
	dir := tilemapFixture(t)
	code, _, stderr := clitest1.RunCapture(t, "tilemap3d", filepath.Join(dir, "dungeon.tmj"), "-mapping", filepath.Join(dir, "missing.tilemap3d.yaml"), "-o", filepath.Join(dir, "x.scene.yaml"))
	if code != clicore.ExitFailed || !strings.Contains(stderr, "missing.tilemap3d.yaml") {
		t.Errorf("exit %d, stderr %s", code, stderr)
	}
}

// TestTilemap3dGridMap builds the dungeon with its kit pieces as a grid map: the report names the grid map and mesh library it wrote and the box colliders the scene gives its five kit pieces, a second run writes the same bytes, and kiln render draws it from the level's own camera like the golden the object scene matches.
func TestTilemap3dGridMap(t *testing.T) {
	dir := tilemapFixture(t)
	scene := filepath.Join(dir, "dungeon.scene.yaml")
	doc := runTilemap3d(t, filepath.Join(dir, "dungeon.tmj"), "-format", "gridmap", "-o", scene)
	g := doc.GridMap
	if g == nil || g.GridMap != "dungeon_chunks/kit.gridmap.yaml" || g.MeshLibrary != "dungeon_chunks/kit.meshlib.glb" || g.Cells+g.Boxes == 0 || g.Colliders != "boxes" || g.Passable != nil || doc.KitPieces != 5 || doc.Colliders.Kits != 5 {
		t.Fatalf("report %+v", doc.Report)
	}
	first := map[string][]byte{}
	for _, f := range doc.Files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		first[f] = data
	}
	if first[filepath.Join(dir, filepath.FromSlash(g.GridMap))] == nil || first[filepath.Join(dir, filepath.FromSlash(g.MeshLibrary))] == nil {
		t.Fatalf("files %v", doc.Files)
	}
	again := runTilemap3d(t, filepath.Join(dir, "dungeon.tmj"), "-format", "gridmap", "-o", scene)
	for _, f := range again.Files {
		if data, _ := os.ReadFile(f); !bytes.Equal(data, first[f]) {
			t.Errorf("a second run wrote different bytes for %s", filepath.Base(f))
		}
	}
	png := filepath.Join(dir, "dungeon.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", scene, "-camera", "camera", "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s", code, stderr)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "tilemap3d.png"), clitest2.DecodePNGFile(t, png), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
	if code, _, stderr := clitest1.RunCapture(t, "tilemap3d", filepath.Join(dir, "dungeon.tmj"), "-format", "voxels", "-o", scene); code != clicore.ExitUsage {
		t.Errorf("-format voxels: exit %d\n%s", code, stderr)
	}
}
