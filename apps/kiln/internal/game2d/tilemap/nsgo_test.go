package tilemap

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/physics"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo-game/pkg/tilemap/tileshape"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scene2d"
)

// erodedSheet draws every tile of ts opaque but for a band of inset pixels along each side whose neighbour is not the terrain, as a kit's terrain stops short of its border, so the traced shapes differ from tile to tile; with inset 0 every tile is opaque.
func erodedSheet(ts *Tileset, inset int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, ts.ImageWidth, ts.ImageHeight))
	for id, mask := range ts.Masks {
		col, row := ts.Coords(id)
		for y := range ts.TileHeight {
			for x := range ts.TileWidth {
				out := (mask&tileset.BitN == 0 && y < inset) || (mask&tileset.BitS == 0 && y >= ts.TileHeight-inset) ||
					(mask&tileset.BitW == 0 && x < inset) || (mask&tileset.BitE == 0 && x >= ts.TileWidth-inset)
				if !out {
					o := img.PixOffset(col*ts.TileWidth+x, row*ts.TileHeight+y)
					copy(img.Pix[o:o+4], []byte{90, 150, 60, 255})
				}
			}
		}
	}
	return img
}

// nsgoGameMap parses the tileset m writes and places m's tile layers on an NSGo Game map of it.
func nsgoGameMap(t *testing.T, m *Map, sheet image.Image, oneWay bool) (*gametilemap.Tilemap, *gametilemap.TilesetDoc) {
	t.Helper()
	data, err := m.NSGoTileset("sheet.png", sheet, oneWay)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gametilemap.ParseTileset(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if doc.Version != gametilemap.TilesetCurrentVersion {
		t.Fatalf("version %d", doc.Version)
	}
	ts := m.Tileset
	gm := gametilemap.New(m.Width, m.Height, float32(ts.TileWidth), float32(ts.TileHeight))
	if _, err := gm.AddTilesetDoc(doc, 1, gametilemap.TilesetAssets{}); err != nil {
		t.Fatal(err)
	}
	for _, l := range m.Layers {
		cells := make([]uint32, len(l.Cells))
		for i, c := range l.Cells {
			cells[i] = c.GID()
		}
		gm.Layers = append(gm.Layers, gametilemap.NewTileLayer(l.Name, m.Width, m.Height, cells))
	}
	return gm, doc
}

// TestNSGoTilesetAutotile paints the terrain mask of each tile layer of a kiln map with one tile of the NSGo Game tileset's terrain, runs NSGo Game's ApplyAutotile over it and gets back every tile kiln's autotiler chose, for the blob and wang-edge sets. The ground runs to the map's edge on every side, so the edge cells check that the terrain's edge mode extend carries it past the edge as kiln does.
func TestNSGoTilesetAutotile(t *testing.T) {
	p := gridPlan(t,
		"..##########",
		"#....##...#.",
		"#.##.#..#...",
		"..#....###.#",
		"#...##.#....",
		"##.#...#.#.#",
		"#....#......",
		"##.####.####",
	)
	for _, l := range []tileset.Layout{tileset.Blob, tileset.WangEdge} {
		ts := fullTileset(l)
		m := build(t, ts, p, Options{Layers: []string{Ground, Walls}})
		gm, doc := nsgoGameMap(t, m, erodedSheet(ts, 3), false)
		if len(doc.Terrains) != 1 || doc.Terrains[0].Mode != tileset.NSGoMode(l) || doc.Terrains[0].Edge != tileset.NSGoEdge {
			t.Fatalf("%s: terrains %+v", l, doc.Terrains)
		}
		terrain := gm.Terrain("ground")
		if terrain == nil {
			t.Fatalf("%s: no terrain", l)
		}
		for li, layer := range m.Layers {
			painted := 0
			for i, c := range layer.Cells {
				if !c.Empty() {
					gm.Layers[li].Data[i] = terrain.Autotile.Default
					painted++
				}
			}
			if painted == 0 {
				t.Fatalf("%s %s: nothing painted", l, layer.Name)
			}
			if !gm.ApplyTerrain(li, "ground") {
				t.Fatal("ApplyTerrain found no terrain")
			}
			for i, c := range layer.Cells {
				if got := gm.Layers[li].Data[i]; got != c.GID() {
					t.Errorf("%s %s: cell (%d, %d) is %d, kiln chose %d", l, layer.Name, i%m.Width, i/m.Width, got, c.GID())
				}
			}
		}
		// A top-down map walks on every island of its tiles' shapes, made of the terrain the surface names, though it has a walls layer, since a game bakes the ground layer alone.
		nav := 0
		for _, td := range doc.Tiles {
			if _, ok := td.Navigation[tileset.NSGoNavigationLayer]; ok {
				nav++
			}
		}
		if nav != len(ts.Masks) {
			t.Errorf("%s: %d of %d tiles have a navigation polygon", l, nav, len(ts.Masks))
		}
		if v, ok := gm.TileDataString(terrain.Autotile.Default, tileset.NSGoSurfaceData); !ok || v != "ground" {
			t.Errorf("%s: surface = %v, %v", l, v, ok)
		}
	}
	// A wang-corner map keeps its terrain on the tiles' corners, which NSGo Game's corner mode derives from the cells around them, so its tileset carries none.
	m := build(t, fullTileset(tileset.WangCorner), p, Options{})
	if _, doc := nsgoGameMap(t, m, erodedSheet(m.Tileset, 0), false); len(doc.Terrains) != 0 || slices.ContainsFunc(doc.Tiles, func(td gametilemap.TileDoc) bool { return td.Terrain != "" }) {
		t.Errorf("wang-corner: terrains %+v", doc.Terrains)
	}
}

// TestNSGoTilesetPhysics drops a body onto the floor of a side-view map built from the tileset's collision layer with NSGo Game's tileshape, and jumps it from the floor at a ledge one tile thick: a one-way ledge lets it pass up and land on top, a solid one stops its head.
func TestNSGoTilesetPhysics(t *testing.T) {
	p := gridPlan(t,
		".......",
		".......",
		"..###..",
		".......",
		".......",
		"#######",
	)
	ts := fullTileset(tileset.Blob)
	sheet := erodedSheet(ts, 0)
	const dt = time.Second / 60
	run := func(oneWay bool, x, y, vy float32) *physics.CharacterBody {
		m := build(t, ts, p, Options{Layers: []string{Walls}})
		gm, _ := nsgoGameMap(t, m, sheet, oneWay)
		v := tileshape.New(gm, tileshape.Options{LayerNames: []string{Walls}, PhysicsLayer: tileset.NSGoPhysicsLayer})
		ch := physics.NewCharacterBody(physics.NewBoxBody(x, y, 10, 12))
		ch.Body.VY = vy
		for range 150 {
			ch.Body.VY += 600 * float32(dt.Seconds())
			ch.Move(v, v.Slopes(), nil, dt)
		}
		return ch
	}
	bottom := func(ch *physics.CharacterBody) float32 { b := ch.Body.Bounds(); return b.Y + b.H }
	if ch := run(true, 3, 0, 0); !ch.Grounded || bottom(ch) < 79.5 || bottom(ch) > 80.5 {
		t.Fatalf("dropped body: grounded %v, bottom %v, want on the floor at 80", ch.Grounded, bottom(ch))
	}
	if ch := run(true, 51, 68, -300); !ch.Grounded || bottom(ch) < 31.5 || bottom(ch) > 32.5 {
		t.Fatalf("jump through a one-way ledge: grounded %v, bottom %v, want on the ledge at 32", ch.Grounded, bottom(ch))
	}
	if ch := run(false, 51, 68, -300); !ch.Grounded || bottom(ch) < 79.5 {
		t.Fatalf("jump under a solid ledge: grounded %v, bottom %v, want back on the floor", ch.Grounded, bottom(ch))
	}
}

// TestNSGoSceneLights writes a map with walls and a light marker as an NSGo Game scene, validates its components with NSGo Game's own registry and builds its 2D lighting: the occluder2d of shape tilemap casts the walls tiles' shapes on the collision layer, which the tiles hold once, with no default shapes, and the light marker is a light2d.
func TestNSGoSceneLights(t *testing.T) {
	dir := t.TempDir()
	ts := fullTileset(tileset.Blob)
	sheet := erodedSheet(ts, 3)
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sheet.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := ASCIIPlan("#######\n#..L..#\n#.#...#\n#...@.#\n#######")
	if err != nil {
		t.Fatal(err)
	}
	m := build(t, ts, p, Options{Layers: []string{Ground, Walls, Decor}})
	tsData, err := m.NSGoTileset("sheet.png", sheet, false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := m.NSGo("level", "level.tileset.yaml", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"level.tileset.yaml": tsData, "level.scene.yaml": data} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	reg := sceneformat.NewComponentRegistry()
	if err := sceneformat.RegisterPhysicsComponents(reg); err != nil {
		t.Fatal(err)
	}
	if err := sceneformat.RegisterLights2DComponents(reg); err != nil {
		t.Fatal(err)
	}
	if err := sceneformat.ValidateComponents(doc, reg); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if len(doc.Layers[0].Objects) != 1 || doc.Layers[0].Objects[0].Components[sceneformat.Occluder2DComponentName] == nil {
		t.Fatalf("map layer objects: %+v", doc.Layers[0].Objects)
	}
	gm, _ := nsgoGameMap(t, m, sheet, false)
	s, ds, err := scene2d.Load2D(filepath.Join(dir, "level.scene.yaml"))
	if err != nil || s.Built2D == nil {
		t.Fatalf("%v\n%v", err, ds)
	}
	ls, err := sceneformat.BuildLights2D(s.Built2D)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(tileshape.New(gm, tileshape.Options{LayerNames: []string{Walls}}).Occluders()); n != 0 {
		t.Fatalf("the default collision layer casts %d occluders", n)
	}
	want := len(tileshape.New(gm, tileshape.Options{LayerNames: []string{Walls}, PhysicsLayer: tileset.NSGoPhysicsLayer}).Occluders())
	if ls == nil || len(ls.Lights) != 1 || want == 0 || len(ls.Occluders) != want {
		t.Fatalf("lights2d: %+v, want 1 light and %d occluders", ls, want)
	}
	if !slices.ContainsFunc(doc.Layers[2].Objects, func(o sceneformat.ObjectDoc) bool { return o.Components[sceneformat.Light2DComponentName] != nil }) {
		t.Fatal("no light2d in the decor layer")
	}
}
