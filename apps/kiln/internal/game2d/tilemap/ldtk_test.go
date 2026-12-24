package tilemap

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// ldtkCases are orthogonal maps of every square layout with all three layers, their tiles flipped horizontally and vertically as LDtk can flip them.
func ldtkCases(t *testing.T) map[string]*Map {
	t.Helper()
	p, err := ASCIIPlan(asciiMap)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*Map{}
	for _, l := range []tileset.Layout{tileset.Blob, tileset.WangEdge, tileset.WangCorner} {
		m := build(t, fullTileset(l), p, Options{Layers: []string{Ground, Walls, Decor}, Seed: 3})
		rng := rand.New(rand.NewPCG(5, 6))
		for _, tl := range m.Layers {
			for i := range tl.Cells {
				if !tl.Cells[i].Empty() {
					tl.Cells[i].FlipH, tl.Cells[i].FlipV = rng.IntN(2) == 0, rng.IntN(2) == 0
				}
			}
		}
		out[string(l)] = m
	}
	return out
}

// TestLDtkMatchesTMX writes every case as an LDtk project and as a TMX: NSGo Game's LDtk loader reads the project to the tiles, flips, tileset, solid cells and markers its Tiled loader reads from the TMX.
func TestLDtkMatchesTMX(t *testing.T) {
	for name, m := range ldtkCases(t) {
		data, err := m.LDtk("sheet.png")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		x, err := m.TMX("", "sheet.png")
		if err != nil {
			t.Fatal(err)
		}
		gx, err := gametilemap.LoadTiled(x, gametilemap.TilesetLoader{})
		if err != nil {
			t.Fatalf("%s: NSGo Game cannot load the TMX: %v", name, err)
		}
		gl, err := gametilemap.LoadLDtk(data, "", nil)
		if err != nil {
			t.Fatalf("%s: NSGo Game cannot load the LDtk project: %v\n%s", name, err, data)
		}
		if gl.TileWidth != gx.TileWidth || gl.TileHeight != gx.TileHeight {
			t.Fatalf("%s: NSGo Game reads %vx%v tiles from the project, %vx%v from the TMX", name, gl.TileWidth, gl.TileHeight, gx.TileWidth, gx.TileHeight)
		}
		flipped := 0
		for _, l := range m.Layers {
			ll, lx := gl.Layer(l.Name), gx.Layer(l.Name)
			if ll == nil || lx == nil {
				t.Fatalf("%s: NSGo Game finds no layer %s", name, l.Name)
			}
			if ll.Width != m.Width || ll.Height != m.Height || !slices.Equal(ll.Data, lx.Data) {
				t.Fatalf("%s: NSGo Game reads layer %s as %dx%d %v from the project and %v from the TMX", name, l.Name, ll.Width, ll.Height, ll.Data, lx.Data)
			}
			for _, g := range ll.Data {
				if g&(gametilemap.FlipHorizontal|gametilemap.FlipVertical) != 0 {
					flipped++
				}
			}
		}
		if flipped == 0 {
			t.Errorf("%s: no tile is flipped", name)
		}
		var names []string
		for _, l := range gl.Layers {
			names = append(names, l.Name)
		}
		if !slices.Equal(names, []string{Ground, Walls}) {
			t.Errorf("%s: NSGo Game draws the project's tile layers %v, want ground under walls", name, names)
		}
		if len(gl.Tilesets) != 1 || gl.Tilesets[0].FirstGID != 1 || gl.Tilesets[0].Image.URI != "sheet.png" || gl.Tilesets[0].Columns != gx.Tilesets[0].Columns {
			t.Errorf("%s: NSGo Game reads the project's tileset as %+v", name, gl.Tilesets[0])
		}

		dl, dx := objectLayer(gl, Decor), objectLayer(gx, Decor)
		if dl == nil || dx == nil || len(dl.Objects) != len(m.Markers) || len(dx.Objects) != len(m.Markers) {
			t.Fatalf("%s: decor layers %+v and %+v for %d markers", name, dl, dx, len(m.Markers))
		}
		for i, o := range dl.Objects {
			ox := dx.Objects[i]
			if o.Name != ox.Name || o.Type != ox.Type || o.X+o.PivotX*o.Width != ox.X || o.Y+o.PivotY*o.Height != ox.Y || o.Width != gl.TileWidth {
				t.Errorf("%s: marker %d is %s at %v,%v (pivot %v,%v of %vx%v) in the project, %s at %v,%v in the TMX", name, i, o.Name, o.X, o.Y, o.PivotX, o.PivotY, o.Width, o.Height, ox.Name, ox.X, ox.Y)
			}
		}

		var doc ldtkProject
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		if doc.JSONVersion != LDtkJSONVersion || len(doc.Levels) != 1 || len(doc.Defs.Tilesets) != 1 || doc.Defs.Tilesets[0].RelPath != "sheet.png" {
			t.Fatalf("%s: project %+v", name, doc)
		}
		col := doc.Levels[0].LayerInstances[len(doc.Levels[0].LayerInstances)-1]
		if col.Identifier != LDtkCollision || col.Type != "IntGrid" || col.CWid != m.SolidWidth || col.CHei != m.SolidHeight || float64(col.GridSize) != m.Unit*float64(m.Tileset.TileWidth) {
			t.Fatalf("%s: collision layer %s %s %dx%d of %d pixels", name, col.Identifier, col.Type, col.CWid, col.CHei, col.GridSize)
		}
		for i, s := range m.Solid {
			if (col.IntGridCSV[i] == ldtkWallValue) != s {
				t.Fatalf("%s: collision cell %d is %d, solid %v", name, i, col.IntGridCSV[i], s)
			}
		}
		solid := make([]bool, m.Width*m.Height)
		if m.Unit == 1 {
			// The TMX's collision rectangles cover exactly the cells the project's IntGrid makes solid.
			for _, o := range objectLayer(gx, "collision").Objects {
				for y := int(o.Y / gx.TileHeight); y < int((o.Y+o.Height)/gx.TileHeight); y++ {
					for x := int(o.X / gx.TileWidth); x < int((o.X+o.Width)/gx.TileWidth); x++ {
						solid[y*m.Width+x] = true
					}
				}
			}
		} else {
			// NSGo Game merges a finer IntGrid layer onto the map's cells, so each of a wang-corner map's half-tile collision cells, at the layer's pixel offset, makes solid every tile cell it overlaps.
			tw := m.Tileset.TileWidth
			for i, s := range m.Solid {
				if !s {
					continue
				}
				x0, y0 := i%m.SolidWidth*col.GridSize+col.PxTotalOffsetX, i/m.SolidWidth*col.GridSize+col.PxTotalOffsetY
				for y := max(0, y0/tw); y < min(m.Height, (y0+col.GridSize+tw-1)/tw); y++ {
					for x := max(0, x0/tw); x < min(m.Width, (x0+col.GridSize+tw-1)/tw); x++ {
						solid[y*m.Width+x] = true
					}
				}
			}
		}
		if gl.Width != m.Width || gl.Height != m.Height {
			t.Fatalf("%s: NSGo Game reads a %dx%d level", name, gl.Width, gl.Height)
		}
		for i, s := range solid {
			if got := gl.FlagsAt(i%m.Width, i/m.Width)&gametilemap.TileSolid != 0; got != s {
				t.Fatalf("%s: cell %d,%d is solid %v in the project, %v in the TMX", name, i%m.Width, i/m.Width, got, s)
			}
		}
	}
}

func objectLayer(m *gametilemap.Tilemap, name string) *gametilemap.ObjectLayer {
	for i := range m.Objects {
		if m.Objects[i].Name == name {
			return &m.Objects[i]
		}
	}
	return nil
}

// TestLDtkDeterministic writes the same map twice to the same bytes, every instance ID distinct and UUID-shaped.
func TestLDtkDeterministic(t *testing.T) {
	for name, m := range ldtkCases(t) {
		a, err := m.LDtk("tiles/sheet.png")
		if err != nil {
			t.Fatal(err)
		}
		b, err := m.LDtk("tiles/sheet.png")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("%s: two writes differ", name)
		}
		var doc ldtkProject
		if err := json.Unmarshal(a, &doc); err != nil {
			t.Fatal(err)
		}
		lvl := doc.Levels[0]
		iids := []string{doc.IID, doc.DummyWorldIID, lvl.IID}
		for _, l := range lvl.LayerInstances {
			iids = append(iids, l.IID)
			for _, e := range l.EntityInstances {
				iids = append(iids, e.IID)
			}
		}
		seen := map[string]bool{}
		for _, id := range iids {
			if len(id) != 36 || strings.Count(id, "-") != 4 || seen[id] {
				t.Fatalf("%s: instance ID %q is malformed or repeated", name, id)
			}
			seen[id] = true
		}
		uids := map[int]bool{lvl.UID: true}
		for _, u := range append(append([]int{doc.Defs.Tilesets[0].UID}, collectUIDs(doc.Defs.Layers, func(d ldtkLayerDef) int { return d.UID })...), collectUIDs(doc.Defs.Entities, func(d ldtkEntityDef) int { return d.UID })...) {
			if uids[u] || u >= doc.NextUID {
				t.Fatalf("%s: uid %d repeats or is not below nextUid %d", name, u, doc.NextUID)
			}
			uids[u] = true
		}
	}
}

func collectUIDs[T any](s []T, f func(T) int) []int {
	out := make([]int, len(s))
	for i, v := range s {
		out[i] = f(v)
	}
	return out
}

// TestLDtkRefuses checks what LDtk cannot hold: a grid that is not orthogonal, a tile turned across its diagonal, and tiles that are not square.
func TestLDtkRefuses(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, tc := range grids() {
		if tc.g.Orientation == Orthogonal {
			continue
		}
		m := build(t, tc.ts, randomPlan(rng, 5, 5), Options{Grid: tc.g})
		if _, err := m.LDtk("sheet.png"); err == nil || !strings.Contains(err.Error(), "square grids only") {
			t.Errorf("%s map: %v", tc.g.Orientation, err)
		}
	}
	p := gridPlan(t, "....", "....", "....")
	m := build(t, fullTileset(tileset.Blob), p, Options{})
	m.Layers[0].Cells[5].FlipD = true
	if _, err := m.LDtk("sheet.png"); err == nil || !strings.Contains(err.Error(), "cell 1,1") {
		t.Errorf("a turned tile: %v", err)
	}
	ts := fullTileset(tileset.Blob)
	ts.TileHeight, ts.FloorHeight = 24, 24
	m = build(t, ts, p, Options{})
	if _, err := m.LDtk("sheet.png"); err == nil || !strings.Contains(err.Error(), "square") {
		t.Errorf("16x24 tiles: %v", err)
	}
}
