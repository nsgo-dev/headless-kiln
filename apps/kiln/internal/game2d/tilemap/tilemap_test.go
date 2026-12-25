package tilemap

import (
	"bytes"
	"encoding/xml"
	"flag"
	"fmt"
	"image"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scene2d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

var update = flag.Bool("update", false, "rewrite the goldens in testdata")

// fullTileset is a tileset drawing every neighbourhood of layout l once, in kiln tileset's sheet order, as 16-pixel tiles four to a row.
func fullTileset(l tileset.Layout) *Tileset {
	tiles := tileset.Tiles(l)
	ts := &Tileset{Layout: l, Shape: Square, Name: "ground", TileWidth: 16, TileHeight: 16, FloorHeight: 16, Columns: 4, TileCount: len(tiles), Image: "sheet.png"}
	ts.ImageWidth, ts.ImageHeight = 64, 16*((len(tiles)+3)/4)
	for _, t := range tiles {
		ts.Masks = append(ts.Masks, t.Mask)
	}
	return ts
}

// gridPlan is a plan read from rows of '.' (open) and '#' (solid).
func gridPlan(t *testing.T, rows ...string) *Plan {
	t.Helper()
	p, err := PlanFromRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func build(t *testing.T, ts *Tileset, p *Plan, o Options) *Map {
	t.Helper()
	if o.Layers == nil {
		o.Layers = []string{Ground}
	}
	m, err := Build(ts, p, o)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestBlobEveryNeighbourhood sets the eight neighbours of a floor cell every one of 256 ways and checks the tile it gets against the blob rule worked out here: a side is matched when that neighbour is floor, a corner only when it and both sides beside it are. The 256 ways fall into the 47 classes of the blob set.
func TestBlobEveryNeighbourhood(t *testing.T) {
	ts := fullTileset(tileset.Blob)
	// Clockwise from north, as the mask bits run.
	at := [8][2]int{{1, 0}, {2, 0}, {2, 1}, {2, 2}, {1, 2}, {0, 2}, {0, 1}, {0, 0}}
	classes := map[int]bool{}
	for n := range 256 {
		open := make([]bool, 9)
		open[4] = true
		for k, c := range at {
			open[c[1]*3+c[0]] = n&(1<<k) != 0
		}
		m := build(t, ts, &Plan{Width: 3, Height: 3, Open: open}, Options{})
		c := m.Layers[0].Cells[4]
		if c.Empty() {
			t.Fatalf("neighbours %08b: the floor cell got no tile", n)
		}
		want := 0
		for k := 0; k < 8; k += 2 {
			if n&(1<<k) != 0 {
				want |= 1 << k
			}
			// The corner after side k sits between sides k and k+2.
			if n&(1<<k) != 0 && n&(1<<((k+2)%8)) != 0 && n&(1<<(k+1)) != 0 {
				want |= 1 << (k + 1)
			}
		}
		if got := ts.Masks[c.Tile]; got != want {
			t.Errorf("neighbours %08b: tile %d is drawn for mask %08b, want %08b", n, c.Tile, got, want)
		}
		classes[want] = true
	}
	if len(classes) != 47 {
		t.Errorf("%d neighbourhood classes, want 47", len(classes))
	}
}

// TestBlobNamedNeighbourhoods spells out a few tiles by hand: a lone cell, the middle of a room, its north wall and its north-east corner, a corridor running east and a T-junction.
func TestBlobNamedNeighbourhoods(t *testing.T) {
	ts := fullTileset(tileset.Blob)
	for _, tc := range []struct {
		name string
		rows []string
		want int
	}{
		{"lone", []string{"###", "#.#", "###"}, 0},
		{"room middle", []string{"...", "...", "..."}, 255},
		{"north wall", []string{"###", "...", "..."}, tileset.BitE | tileset.BitSE | tileset.BitS | tileset.BitSW | tileset.BitW},
		{"north-east corner", []string{"###", "..#", "..#"}, tileset.BitS | tileset.BitSW | tileset.BitW},
		{"corridor east-west", []string{"###", "...", "###"}, tileset.BitE | tileset.BitW},
		{"T-junction without corners", []string{"#.#", "...", "###"}, tileset.BitN | tileset.BitE | tileset.BitW},
		{"diagonal alone", []string{"##.", "#.#", "###"}, 0},
	} {
		m := build(t, ts, gridPlan(t, tc.rows...), Options{})
		if got := ts.Masks[m.Layers[0].Cells[4].Tile]; got != tc.want {
			t.Errorf("%s: mask %08b, want %08b", tc.name, got, tc.want)
		}
	}
}

// TestWangCorner sets the four plan cells around one tile every one of 16 ways: the tile matches the terrain at its corners, and with none it stays empty.
func TestWangCorner(t *testing.T) {
	ts := fullTileset(tileset.WangCorner)
	// Corner bits NE, SE, SW, NW sit on plan cells (1,0), (1,1), (0,1), (0,0).
	at := [4][2]int{{1, 0}, {1, 1}, {0, 1}, {0, 0}}
	for n := range 16 {
		open := make([]bool, 4)
		for k, c := range at {
			open[c[1]*2+c[0]] = n&(1<<k) != 0
		}
		m := build(t, ts, &Plan{Width: 2, Height: 2, Open: open}, Options{})
		if m.Width != 1 || m.Height != 1 {
			t.Fatalf("a 2x2 corner plan makes a %dx%d map, want 1x1", m.Width, m.Height)
		}
		c := m.Layers[0].Cells[0]
		if n == 0 {
			if !c.Empty() {
				t.Errorf("no corner in the terrain: tile %d, want none", c.Tile)
			}
			continue
		}
		if c.Empty() || ts.Masks[c.Tile] != n {
			t.Errorf("corners %04b: tile %+v, want the tile drawn for %04b", n, c, n)
		}
		// Each quarter of the tile collides where its corner is outside the terrain.
		for k, q := range at {
			if got := m.Solid[q[1]*2+q[0]]; got == (n&(1<<k) != 0) {
				t.Errorf("corners %04b: quarter %d solid = %v", n, k, got)
			}
		}
	}
}

// TestWangEdge checks that an edge tile matches only its four sides: a plus sign's middle joins all four, its arms one each, and the diagonal cells between them change nothing. Past the map's edge the terrain carries on, so the arms of a plus touching the edge run off it.
func TestWangEdge(t *testing.T) {
	ts := fullTileset(tileset.WangEdge)
	m := build(t, ts, gridPlan(t, "#####", "##.##", "#...#", "##.##", "#####"), Options{})
	want := map[int]int{
		7: tileset.BitS, 11: tileset.BitE, 12: tileset.BitN | tileset.BitE | tileset.BitS | tileset.BitW, 13: tileset.BitW, 17: tileset.BitN,
	}
	edge := build(t, ts, gridPlan(t, "#.#", "...", "#.#"), Options{})
	if got := ts.Masks[edge.Layers[0].Cells[1].Tile]; got != tileset.BitN|tileset.BitS {
		t.Errorf("the arm at the top edge fits %08b, want north and south", got)
	}
	for i, c := range m.Layers[0].Cells {
		w, ok := want[i]
		if !ok {
			if !c.Empty() {
				t.Errorf("cell %d is solid but got tile %d", i, c.Tile)
			}
			continue
		}
		if c.Empty() || ts.Masks[c.Tile] != w {
			t.Errorf("cell %d: tile %+v, want the tile drawn for %08b", i, c, w)
		}
	}
}

// TestFlipFillsMissingTiles gives a blob tileset only one tile per neighbourhood up to turning and flipping: without -flip some cells fit nothing, with it every cell gets a tile whose flipped drawing fits its neighbourhood exactly.
func TestFlipFillsMissingTiles(t *testing.T) {
	full := fullTileset(tileset.Blob)
	ts := *full
	ts.Masks = slices.Clone(full.Masks)
	kept := map[int]bool{}
	for i, mask := range ts.Masks {
		dup := false
		for _, f := range flips[1:] {
			if kept[TransformMask(Square, tileset.Blob, mask, f)] {
				dup = true
			}
		}
		if dup {
			ts.Masks[i] = -1
			continue
		}
		kept[mask] = true
	}
	if len(kept) >= 47 || len(kept) < 10 {
		t.Fatalf("kept %d of 47 tiles", len(kept))
	}
	rng := rand.New(rand.NewPCG(3, 4))
	p := &Plan{Width: 24, Height: 16, Open: make([]bool, 24*16)}
	for i := range p.Open {
		p.Open[i] = rng.IntN(3) > 0
	}
	if m := build(t, &ts, p, Options{}); m.Unmatched[Ground] == 0 {
		t.Fatal("without flips every cell fit a tile; the test map is too plain")
	}
	m := build(t, &ts, p, Options{Flip: true})
	if m.Unmatched[Ground] != 0 {
		t.Fatalf("%d cells fit no tile with flips", m.Unmatched[Ground])
	}
	exact := build(t, full, p, Options{})
	flipped := 0
	for i, c := range m.Layers[0].Cells {
		want := exact.Layers[0].Cells[i]
		if c.Empty() != want.Empty() {
			t.Fatalf("cell %d: empty %v, want %v", i, c.Empty(), want.Empty())
		}
		if c.Empty() {
			continue
		}
		if got := TransformMask(Square, tileset.Blob, ts.Masks[c.Tile], c); got != full.Masks[want.Tile] {
			t.Errorf("cell %d: tile %+v fits %08b, want %08b", i, c, got, full.Masks[want.Tile])
		}
		if c.FlipH || c.FlipV || c.FlipD {
			flipped++
		}
	}
	if flipped == 0 {
		t.Error("no cell was flipped")
	}
}

// TestTransformMask turns and mirrors single neighbours: a quarter turn clockwise (diagonal then horizontal flip, as Tiled and Godot compose them) takes north to east, and a horizontal flip swaps east and west and the corners beside them.
func TestTransformMask(t *testing.T) {
	cw := Cell{FlipD: true, FlipH: true}
	for _, tc := range []struct {
		l          tileset.Layout
		mask, want int
		c          Cell
	}{
		{tileset.Blob, tileset.BitN, tileset.BitE, cw},
		{tileset.Blob, tileset.BitE | tileset.BitSE | tileset.BitS, tileset.BitS | tileset.BitSW | tileset.BitW, cw},
		{tileset.Blob, tileset.BitE | tileset.BitNE, tileset.BitW | tileset.BitNW, Cell{FlipH: true}},
		{tileset.Blob, tileset.BitN, tileset.BitS, Cell{FlipV: true}},
		{tileset.Blob, tileset.BitN, tileset.BitW, Cell{FlipD: true}},
		{tileset.WangCorner, 1, 2, cw},
		{tileset.WangCorner, 1 | 2, 8 | 4, Cell{FlipH: true}},
	} {
		if got := TransformMask(Square, tc.l, tc.mask, tc.c); got != tc.want {
			t.Errorf("%s %08b under %+v = %08b, want %08b", tc.l, tc.mask, tc.c, got, tc.want)
		}
	}
}

// variantTileset is a blob tileset drawing each neighbourhood twice, so every cell picks between two tiles.
func variantTileset() *Tileset {
	ts := fullTileset(tileset.Blob)
	ts.Masks = append(ts.Masks, ts.Masks...)
	ts.TileCount = len(ts.Masks)
	ts.ImageHeight = 16 * ((ts.TileCount + 3) / 4)
	return ts
}

// TestDeterministicPerSeed builds every plan twice with one seed and once with another: the same seed gives the same plan and tiles, another seed other ones.
func TestDeterministicPerSeed(t *testing.T) {
	ts := variantTileset()
	plans := map[string]func(seed int64) (*Plan, error){
		"bsp":  func(seed int64) (*Plan, error) { return DungeonPlan(40, 28, 6, seed) },
		"cave": func(seed int64) (*Plan, error) { return CavePlan(40, 28, scenevertex.CaveStyleCavern, seed) },
	}
	for name, gen := range plans {
		var maps []*Map
		for _, seed := range []int64{7, 7, 8} {
			p, err := gen(seed)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			open := 0
			for _, o := range p.Open {
				if o {
					open++
				}
			}
			if open < len(p.Open)/10 {
				t.Fatalf("%s seed %d: only %d of %d cells open", name, seed, open, len(p.Open))
			}
			maps = append(maps, build(t, ts, p, Options{Seed: seed, Layers: []string{Ground, Walls}}))
		}
		if !mapsEqual(maps[0], maps[1]) {
			t.Errorf("%s: seed 7 built two different maps", name)
		}
		if mapsEqual(maps[0], maps[2]) {
			t.Errorf("%s: seeds 7 and 8 built the same map", name)
		}
	}
	// The tile choice alone follows the seed too.
	p, err := ASCIIPlan("#####\n#...#\n#...#\n#####")
	if err != nil {
		t.Fatal(err)
	}
	a, b := build(t, ts, p, Options{Seed: 1}), build(t, ts, p, Options{Seed: 2})
	if mapsEqual(a, b) {
		t.Error("seeds 1 and 2 picked the same variants")
	}
	for i, c := range a.Layers[0].Cells {
		if !c.Empty() && ts.Masks[c.Tile] != ts.Masks[b.Layers[0].Cells[i].Tile] {
			t.Errorf("cell %d: the seeds picked tiles for different neighbourhoods", i)
		}
	}
}

func mapsEqual(a, b *Map) bool {
	if a.Width != b.Width || a.Height != b.Height || !slices.Equal(a.Solid, b.Solid) || len(a.Layers) != len(b.Layers) {
		return false
	}
	for i := range a.Layers {
		if !slices.Equal(a.Layers[i].Cells, b.Layers[i].Cells) {
			return false
		}
	}
	return true
}

// TestCollisionCoversSolidExactly merges random grids and a dungeon: every solid cell lies in exactly one rectangle and no open cell in any.
func TestCollisionCoversSolidExactly(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	check := func(name string, cells []bool, w, h int) {
		rects := MergeRects(cells, w, h)
		cover := make([]int, len(cells))
		for _, r := range rects {
			if r.W < 1 || r.H < 1 || r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
				t.Fatalf("%s: rectangle %+v outside the %dx%d grid", name, r, w, h)
			}
			for y := r.Y; y < r.Y+r.H; y++ {
				for x := r.X; x < r.X+r.W; x++ {
					cover[y*w+x]++
				}
			}
		}
		for i, c := range cells {
			want := 0
			if c {
				want = 1
			}
			if cover[i] != want {
				t.Fatalf("%s: cell %d,%d (solid %v) is covered %d times", name, i%w, i/w, c, cover[i])
			}
		}
	}
	for n := range 50 {
		w, h := 1+rng.IntN(20), 1+rng.IntN(20)
		cells := make([]bool, w*h)
		density := rng.Float64()
		for i := range cells {
			cells[i] = rng.Float64() < density
		}
		check(fmt.Sprintf("random %d", n), cells, w, h)
	}
	p, err := DungeonPlan(48, 32, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	m := build(t, fullTileset(tileset.Blob), p, Options{})
	check("dungeon", m.Solid, m.SolidWidth, m.SolidHeight)
	solid := 0
	for _, s := range m.Solid {
		if s {
			solid++
		}
	}
	if len(m.Collision) >= solid/4 {
		t.Errorf("%d rectangles for %d solid cells: walls should merge", len(m.Collision), solid)
	}
	mc := build(t, fullTileset(tileset.WangCorner), p, Options{})
	check("dungeon corners", mc.Solid, mc.SolidWidth, mc.SolidHeight)
}

// asciiMap is a small room with a corridor, a door, a chest and the player's start.
const asciiMap = `
#########
#.......#
#..C....#
#.......D...
#...@...#..#
#########..#
        ####`

// tmxDoc is what TestTMXRoundTrip reads back with encoding/xml.
type tmxDoc struct {
	Orientation string `xml:"orientation,attr"`
	Width       int    `xml:"width,attr"`
	Height      int    `xml:"height,attr"`
	TileWidth   int    `xml:"tilewidth,attr"`
	Tileset     struct {
		FirstGID int    `xml:"firstgid,attr"`
		Source   string `xml:"source,attr"`
		Image    struct {
			Source string `xml:"source,attr"`
		} `xml:"image"`
	} `xml:"tileset"`
	Layers []struct {
		Name   string `xml:"name,attr"`
		Width  int    `xml:"width,attr"`
		Height int    `xml:"height,attr"`
		Data   struct {
			Encoding string `xml:"encoding,attr"`
			Text     string `xml:",chardata"`
		} `xml:"data"`
	} `xml:"layer"`
	Groups []struct {
		Name    string `xml:"name,attr"`
		Objects []struct {
			Type   string    `xml:"type,attr"`
			X      float64   `xml:"x,attr"`
			Y      float64   `xml:"y,attr"`
			Width  float64   `xml:"width,attr"`
			Height float64   `xml:"height,attr"`
			Point  *struct{} `xml:"point"`
		} `xml:"object"`
	} `xml:"objectgroup"`
}

// TestTMXRoundTrip writes a flipped, two-layer map as a Tiled map and reads it back with encoding/xml and NSGo Game's Tiled loader: the size, every GID with its flip bits, the collision rectangles and the markers come back.
func TestTMXRoundTrip(t *testing.T) {
	ts := fullTileset(tileset.Blob)
	p, err := ASCIIPlan(asciiMap)
	if err != nil {
		t.Fatal(err)
	}
	m := build(t, ts, p, Options{Layers: []string{Ground, Walls, Decor}, Flip: true, Seed: 3})
	data, err := m.TMX("", "sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	var doc tmxDoc
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if doc.Orientation != "orthogonal" || doc.Width != 12 || doc.Height != 7 || doc.TileWidth != 16 || doc.Tileset.FirstGID != 1 || doc.Tileset.Image.Source != "sheet.png" || len(doc.Layers) != 2 {
		t.Fatalf("map header: %+v", doc)
	}
	flipped := 0
	for li, l := range doc.Layers {
		if l.Name != m.Layers[li].Name || l.Width != 12 || l.Height != 7 || l.Data.Encoding != "csv" {
			t.Fatalf("layer %d: %+v", li, l)
		}
		fields := strings.Split(strings.ReplaceAll(strings.TrimSpace(l.Data.Text), "\n", ""), ",")
		if len(fields) != 12*7 {
			t.Fatalf("layer %s has %d cells, want %d", l.Name, len(fields), 12*7)
		}
		for i, f := range fields {
			gid, err := strconv.ParseUint(f, 10, 32)
			if err != nil {
				t.Fatal(err)
			}
			c := m.Layers[li].Cells[i]
			if uint32(gid) != c.GID() {
				t.Fatalf("layer %s cell %d: GID %d, want %d", l.Name, i, gid, c.GID())
			}
			if c.Empty() {
				continue
			}
			g := uint32(gid)
			if int(g&^(TiledFlipH|TiledFlipV|TiledFlipD))-1 != c.Tile || (g&TiledFlipH != 0) != c.FlipH || (g&TiledFlipV != 0) != c.FlipV || (g&TiledFlipD != 0) != c.FlipD {
				t.Fatalf("layer %s cell %d: GID %#x does not hold %+v", l.Name, i, g, c)
			}
			if c.FlipH || c.FlipV || c.FlipD {
				flipped++
			}
		}
	}
	if flipped == 0 {
		t.Error("no GID carries a flip bit")
	}
	if len(doc.Groups) != 2 || doc.Groups[0].Name != "collision" || len(doc.Groups[0].Objects) != len(m.Collision) || doc.Groups[1].Name != Decor {
		t.Fatalf("object groups: %+v", doc.Groups)
	}
	kinds := []string{}
	for _, o := range doc.Groups[1].Objects {
		if o.Point == nil {
			t.Errorf("marker %s is not a point", o.Type)
		}
		kinds = append(kinds, o.Type)
	}
	if want := []string{"chest", "door", "player"}; !slices.Equal(kinds, want) {
		t.Errorf("markers %v, want %v", kinds, want)
	}
	if o := doc.Groups[1].Objects[1]; o.X != 8.5*16 || o.Y != 3.5*16 {
		t.Errorf("the door marker is at %v,%v, want the middle of cell 8,3", o.X, o.Y)
	}

	gm, err := gametilemap.LoadTiled(data, gametilemap.TilesetLoader{})
	if err != nil {
		t.Fatalf("NSGo Game cannot load the map: %v", err)
	}
	if gm.Width != 12 || gm.Height != 7 {
		t.Fatalf("NSGo Game reads a %dx%d map", gm.Width, gm.Height)
	}
	for _, l := range m.Layers {
		gl := gm.Layer(l.Name)
		if gl == nil {
			t.Fatalf("NSGo Game finds no layer %s", l.Name)
		}
		for i, c := range l.Cells {
			if gl.Data[i] != c.GID() {
				t.Fatalf("NSGo Game reads layer %s cell %d as %#x, want %#x", l.Name, i, gl.Data[i], c.GID())
			}
		}
	}

	// A map naming an external tileset leaves the sheet to it.
	data, err = m.TMX("tiles/ground.tsx", "")
	if err != nil {
		t.Fatal(err)
	}
	doc = tmxDoc{}
	if err := xml.Unmarshal(data, &doc); err != nil || doc.Tileset.Source != "tiles/ground.tsx" || doc.Tileset.Image.Source != "" {
		t.Fatalf("external tileset: %v %+v", err, doc.Tileset)
	}
}

// TestLoadTilesetTSX reads back the Tiled tileset kiln tileset writes for every layout: each tile's wangid gives back the mask it was drawn for.
func TestLoadTilesetTSX(t *testing.T) {
	dir := t.TempDir()
	for _, l := range tileset.Layouts {
		tiles := tileset.Tiles(l)
		sh := tileset.Sheet{Layout: l, TileWidth: 16, TileHeight: 16, Columns: 4, Tiles: tiles, Image: "sheet.png", ImageWidth: 64, ImageHeight: 16 * ((len(tiles) + 3) / 4), Terrain: "grass"}
		data, err := sh.Tiled()
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, string(l)+".tsx")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		ts, err := LoadTileset(path)
		if err != nil {
			t.Fatal(err)
		}
		if !ts.TSX || ts.Layout != l || ts.TileCount != len(tiles) || ts.Name != "grass" || ts.Image != filepath.Join(dir, "sheet.png") {
			t.Fatalf("%s: %+v", l, ts)
		}
		for i, tile := range tiles {
			if ts.Masks[i] != tile.Mask {
				t.Errorf("%s tile %d: mask %08b, want %08b", l, i, ts.Masks[i], tile.Mask)
			}
		}
	}
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to write it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s differs from the golden:\n%s", name, got)
	}
}

// TestGodotGolden holds the Godot scene of a small flipped map with walls, navigation and markers to a golden, and decodes its first tile layer's tile_map_data back to the cells.
func TestGodotGolden(t *testing.T) {
	ts := fullTileset(tileset.Blob)
	p := gridPlan(t, "#####", "#..##", "#...#", "##..#", "#####")
	p.Markers = []PlanMarker{{Kind: "player", X: 1, Y: 1}}
	m := build(t, ts, p, Options{Layers: []string{Ground, Walls, Decor}, Flip: true, Seed: 2})
	out := m.Godot("Level", "../tiles/ground.tres", true)
	golden(t, "level.tscn", out)

	data := m.GodotTileData(m.Layers[0])
	if len(data) < 2 || data[0] != 0 || data[1] != 0 || (len(data)-2)%12 != 0 {
		t.Fatalf("tile_map_data of %d bytes", len(data))
	}
	u16 := func(b []byte) int { return int(b[0]) | int(b[1])<<8 }
	n := 0
	for i := 2; i < len(data); i += 12 {
		x, y, src, col, row, alt := u16(data[i:]), u16(data[i+2:]), u16(data[i+4:]), u16(data[i+6:]), u16(data[i+8:]), u16(data[i+10:])
		c := m.Layers[0].Cells[y*m.Width+x]
		if src != 0 || col != c.Tile%4 || row != c.Tile/4 || (alt&(1<<12) != 0) != c.FlipH || (alt&(1<<13) != 0) != c.FlipV || (alt&(1<<14) != 0) != c.FlipD || alt&^(7<<12) != 0 {
			t.Errorf("cell %d,%d encodes source %d atlas %d,%d alternative %#x, want %+v", x, y, src, col, row, alt, c)
		}
		n++
	}
	if want := 7; n != want {
		t.Errorf("%d cells encoded, want the %d floor cells", n, want)
	}
}

// TestNSGoSceneLoads writes a map as an NSGo Game scene with its YAML tileset and sheet and loads it through kiln's 2D loader, which builds it with NSGo Game's sceneformat.Build: the grid's cells, flips included, the colliders and the markers come through.
func TestNSGoSceneLoads(t *testing.T) {
	dir := t.TempDir()
	ts := fullTileset(tileset.Blob)
	sheet := image.NewNRGBA(image.Rect(0, 0, ts.ImageWidth, ts.ImageHeight))
	for i := range sheet.Pix {
		sheet.Pix[i] = 0xff
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sheet.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := ASCIIPlan(asciiMap)
	if err != nil {
		t.Fatal(err)
	}
	m := build(t, ts, p, Options{Layers: []string{Ground, Walls, Decor}, Flip: true, Seed: 4})
	tsData, err := m.NSGoTileset("sheet.png", sheet, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "level.tileset.yaml"), tsData, 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := m.NSGo("level", "level.tileset.yaml", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "level.scene.yaml")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := scene2d.Load2D(path)
	if err != nil {
		t.Fatalf("%v\n%v\n%s", err, ds, data)
	}
	if s.Built2D == nil {
		t.Fatalf("not loaded as a 2D scene: %v", ds)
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
	for _, l := range m.Layers {
		gl := gm.Layer(l.Name)
		if gl == nil {
			t.Fatalf("no tile layer %s", l.Name)
		}
		for i, c := range l.Cells {
			if gl.Data[i] != c.GID() {
				t.Fatalf("layer %s cell %d is %#x, want %#x", l.Name, i, gl.Data[i], c.GID())
			}
		}
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Layers) != 3 || len(doc.Layers[1].Objects) != len(m.Collision) || len(doc.Layers[2].Objects) != 3 {
		t.Fatalf("layers: %d, colliders %d of %d", len(doc.Layers), len(doc.Layers[1].Objects), len(m.Collision))
	}
}
