package tilemap

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// isoTileset is fullTileset drawn as iso tiles 32 wide and tall, their floor diamond 16 high along the bottom.
func isoTileset(l tileset.Layout) *Tileset {
	ts := fullTileset(l)
	ts.Shape, ts.TileWidth, ts.TileHeight, ts.FloorHeight = Iso, 32, 32, 16
	ts.ImageWidth, ts.ImageHeight = 4*32, 32*((ts.TileCount+3)/4)
	return ts
}

// hexTileset draws every one of a hexagon's 64 neighbourhoods once, 28 by 32 pixels (pointy) or 32 by 28 (flat), eight to a row.
func hexTileset(s Shape) *Tileset {
	ts := &Tileset{Layout: Hex, Shape: s, Name: "ground", TileWidth: 28, TileHeight: 32, Columns: 8, TileCount: 64, Image: "hex.png"}
	if s == HexFlat {
		ts.TileWidth, ts.TileHeight = 32, 28
	}
	ts.FloorHeight = ts.TileHeight
	ts.ImageWidth, ts.ImageHeight = 8*ts.TileWidth, 8*ts.TileHeight
	for mask := range 64 {
		ts.Masks = append(ts.Masks, mask)
	}
	return ts
}

// grids lists every grid layout with a tileset of the shape it takes.
func grids() []struct {
	g  Grid
	ts *Tileset
} {
	out := []struct {
		g  Grid
		ts *Tileset
	}{
		{Grid{Orientation: Orthogonal}, fullTileset(tileset.Blob)},
		{Grid{Orientation: Isometric}, isoTileset(tileset.Blob)},
	}
	for _, axis := range []string{AxisY, AxisX} {
		for _, index := range []string{Odd, Even} {
			out = append(out, struct {
				g  Grid
				ts *Tileset
			}{Grid{Staggered, axis, index}, isoTileset(tileset.Blob)})
			hex := HexPointy
			if axis == AxisX {
				hex = HexFlat
			}
			out = append(out, struct {
				g  Grid
				ts *Tileset
			}{Grid{Hexagonal, axis, index}, hexTileset(hex)})
		}
	}
	return out
}

func randomPlan(rng *rand.Rand, w, h int) *Plan {
	p := &Plan{Width: w, Height: h, Open: make([]bool, w*h)}
	for i := range p.Open {
		p.Open[i] = rng.IntN(3) > 0
	}
	return p
}

// gameMap loads the map's Tiled form with NSGo Game's tilemap loader.
func gameMap(t *testing.T, m *Map) *gametilemap.Tilemap {
	t.Helper()
	data, err := m.TMX("", "sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	gm, err := gametilemap.LoadTiled(data, gametilemap.TilesetLoader{})
	if err != nil {
		t.Fatalf("NSGo Game cannot load the map: %v\n%s", err, data)
	}
	return gm
}

// TestGridLattice converts every cell of every grid to its lattice point and back, and checks that a cell's lattice neighbours across its sides are the cells NSGo Game's Tiled loader places beside it: a diamond's four neighbours half a cell away diagonally, a hexagon's six the cell's width (pointy) or height (flat) apart and, on a hexagonal map, the ones NSGo Game's HexNeighbors lists.
func TestGridLattice(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for _, tc := range grids() {
		m := build(t, tc.ts, randomPlan(rng, 9, 8), Options{Grid: tc.g})
		gm := gameMap(t, m)
		w, h := m.cellSize()
		for y := range m.Height {
			for x := range m.Width {
				a, b := tc.g.Lattice(x, y)
				if cx, cy := tc.g.Cell(a, b); cx != x || cy != y {
					t.Fatalf("%+v: cell %d,%d -> lattice %d,%d -> cell %d,%d", tc.g, x, y, a, b, cx, cy)
				}
				c := m.Centre(x, y)
				if p := gm.TileToWorld(x, y); math.Abs(float64(p.X)-c[0]) > 1e-4 || math.Abs(float64(p.Y)-c[1]) > 1e-4 {
					t.Fatalf("%+v: cell %d,%d centred at %v, NSGo Game places it at %v", tc.g, x, y, c, p)
				}
				var got [][2]int
				for _, s := range latticeSteps(tc.ts.Shape) {
					nx, ny := tc.g.Cell(a+s[0], b+s[1])
					got = append(got, [2]int{nx, ny})
					n := m.Centre(nx, ny)
					dx, dy := math.Abs(n[0]-c[0]), math.Abs(n[1]-c[1])
					var ok bool
					switch {
					case tc.g.Orientation == Orthogonal:
						ok = dx+dy == w || dx+dy == h
					case tc.g.Orientation != Hexagonal:
						ok = dx == w/2 && dy == h/2
					case tc.g.StaggerAxis == AxisY:
						ok = dx == w && dy == 0 || dx == w/2 && dy == 0.75*h
					default:
						ok = dy == h && dx == 0 || dy == h/2 && dx == 0.75*w
					}
					if !ok {
						t.Fatalf("%+v: cell %d,%d's neighbour %d,%d lies %v,%v away", tc.g, x, y, nx, ny, n[0]-c[0], n[1]-c[1])
					}
				}
				if tc.g.Orientation == Hexagonal {
					want := gm.HexNeighbors(x, y)
					if !sameCells(got, want[:]) {
						t.Fatalf("%+v: cell %d,%d neighbours %v, NSGo Game's %v", tc.g, x, y, got, want)
					}
				}
			}
		}
	}
}

func sameCells(a, b [][2]int) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	cmp := func(p, q [2]int) int {
		if p[0] != q[0] {
			return p[0] - q[0]
		}
		return p[1] - q[1]
	}
	slices.SortFunc(a, cmp)
	slices.SortFunc(b, cmp)
	return slices.Equal(a, b)
}

// TestHexNeighbourRules paints random plans on hexagonal maps of both shapes and stagger indices: every floor cell's tile is drawn for exactly the sides whose neighbour, found by where Godot and Tiled place the cells, is floor, and with flips a tile mirrored left to right fits the mirrored neighbourhood.
func TestHexNeighbourRules(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	for _, tc := range grids() {
		if tc.g.Orientation != Hexagonal {
			continue
		}
		p := randomPlan(rng, 11, 9)
		for _, flip := range []bool{false, true} {
			ts := tc.ts
			if flip {
				// Keep one of each mirror pair, so the other comes only flipped.
				ts = hexTileset(tc.ts.Shape)
				for mask := range 64 {
					if mirror := TransformMask(ts.Shape, Hex, mask, Cell{FlipH: true}); mirror < mask {
						ts.Masks[mask] = -1
					}
				}
			}
			m := build(t, ts, p, Options{Grid: tc.g, Flip: flip, Seed: 9})
			if m.Unmatched[Ground] != 0 {
				t.Fatalf("%+v flip %v: %d cells unmatched", tc.g, flip, m.Unmatched[Ground])
			}
			w, h := m.cellSize()
			// Where each mask bit's neighbour lies from a cell's middle, clockwise from north-east or north.
			dirs := map[Shape][6][2]float64{
				HexPointy: {{w / 2, -0.75 * h}, {w, 0}, {w / 2, 0.75 * h}, {-w / 2, 0.75 * h}, {-w, 0}, {-w / 2, -0.75 * h}},
				HexFlat:   {{0, -h}, {0.75 * w, -h / 2}, {0.75 * w, h / 2}, {0, h}, {-0.75 * w, h / 2}, {-0.75 * w, -h / 2}},
			}[ts.Shape]
			flipped := 0
			for y := 1; y < m.Height-1; y++ {
				for x := 1; x < m.Width-1; x++ {
					c := m.Layers[0].Cells[y*m.Width+x]
					if c.Empty() != !p.Open[y*p.Width+x] {
						t.Fatalf("%+v: cell %d,%d open %v holds %+v", tc.g, x, y, p.Open[y*p.Width+x], c)
					}
					if c.Empty() {
						continue
					}
					if c.FlipH {
						flipped++
					}
					got := TransformMask(ts.Shape, Hex, ts.Masks[c.Tile], c)
					mid := m.Centre(x, y)
					want := 0
					for k, d := range dirs {
						for ny := y - 1; ny <= y+1; ny++ {
							for nx := x - 1; nx <= x+1; nx++ {
								n := m.Centre(nx, ny)
								if math.Abs(n[0]-mid[0]-d[0]) < 1e-9 && math.Abs(n[1]-mid[1]-d[1]) < 1e-9 && p.Open[ny*p.Width+nx] {
									want |= 1 << k
								}
							}
						}
					}
					if got != want {
						t.Fatalf("%+v flip %v: cell %d,%d shows sides %06b, its floor neighbours are %06b", tc.g, flip, x, y, got, want)
					}
				}
			}
			if flip && flipped == 0 {
				t.Errorf("%+v: no tile was mirrored", tc.g)
			}
		}
	}
}

// tmxDocFull is the part of a Tiled map the orientation tests read.
type tmxDocFull struct {
	Orientation  string `xml:"orientation,attr"`
	Width        int    `xml:"width,attr"`
	Height       int    `xml:"height,attr"`
	TileWidth    int    `xml:"tilewidth,attr"`
	TileHeight   int    `xml:"tileheight,attr"`
	HexSide      int    `xml:"hexsidelength,attr"`
	StaggerAxis  string `xml:"staggeraxis,attr"`
	StaggerIndex string `xml:"staggerindex,attr"`
	Tileset      struct {
		TileWidth  int `xml:"tilewidth,attr"`
		TileHeight int `xml:"tileheight,attr"`
		Grid       *struct {
			Orientation string `xml:"orientation,attr"`
			Height      int    `xml:"height,attr"`
		} `xml:"grid"`
	} `xml:"tileset"`
	Layers []struct {
		Name string `xml:"name,attr"`
		Data string `xml:"data"`
	} `xml:"layer"`
	Groups []struct {
		Name    string `xml:"name,attr"`
		Objects []struct {
			Type    string  `xml:"type,attr"`
			X       float64 `xml:"x,attr"`
			Y       float64 `xml:"y,attr"`
			Width   float64 `xml:"width,attr"`
			Height  float64 `xml:"height,attr"`
			Polygon *struct {
				Points string `xml:"points,attr"`
			} `xml:"polygon"`
		} `xml:"object"`
	} `xml:"objectgroup"`
}

// TestIsometricTMX writes a 4x4 isometric map: the map declares its orientation with the floor diamond's size and the tileset its isometric grid, each GID sits at its cell's column and row, the collision rectangles and markers are in Tiled's unprojected object space, and NSGo Game's Tiled loader reads it back as the same isometric grid.
func TestIsometricTMX(t *testing.T) {
	ts := isoTileset(tileset.Blob)
	p := gridPlan(t, "#..#", "....", "....", "##..")
	p.Markers = []PlanMarker{{Kind: "player", X: 2, Y: 1}}
	m := build(t, ts, p, Options{Layers: []string{Ground, Walls, Decor}, Seed: 1})
	data, err := m.TMX("", "sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	var doc tmxDocFull
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Orientation != "isometric" || doc.Width != 4 || doc.Height != 4 || doc.TileWidth != 32 || doc.TileHeight != 16 || doc.StaggerAxis != "" || doc.HexSide != 0 {
		t.Fatalf("map header: %+v", doc)
	}
	if doc.Tileset.TileWidth != 32 || doc.Tileset.TileHeight != 32 || doc.Tileset.Grid == nil || doc.Tileset.Grid.Orientation != "isometric" || doc.Tileset.Grid.Height != 16 {
		t.Fatalf("tileset: %+v", doc.Tileset)
	}
	for li, l := range doc.Layers {
		rows := strings.Split(strings.TrimSpace(l.Data), "\n")
		if len(rows) != 4 {
			t.Fatalf("layer %s has %d rows", l.Name, len(rows))
		}
		for y, row := range rows {
			for x, f := range strings.Split(strings.TrimSuffix(row, ","), ",") {
				gid, _ := strconv.ParseUint(f, 10, 32)
				if c := m.Layers[li].Cells[y*4+x]; uint32(gid) != c.GID() {
					t.Fatalf("layer %s cell %d,%d: GID %d, want %d", l.Name, x, y, gid, c.GID())
				}
			}
		}
	}
	// Tiled keeps an isometric map's objects in a space where every cell is 16 pixels square.
	col := doc.Groups[0]
	var cells int
	for _, o := range col.Objects {
		if o.Polygon != nil || math.Mod(o.X, 16) != 0 || math.Mod(o.Y, 16) != 0 || math.Mod(o.Width, 16) != 0 || math.Mod(o.Height, 16) != 0 {
			t.Fatalf("collision object %+v is not a rectangle of whole cells", o)
		}
		cells += int(o.Width/16) * int(o.Height/16)
	}
	if cells != 4 {
		t.Errorf("the collision rectangles cover %d cells, want the 4 walls", cells)
	}
	if mk := doc.Groups[1].Objects[0]; mk.X != 2.5*16 || mk.Y != 1.5*16 {
		t.Errorf("the marker is at %v,%v, want the middle of cell 2,1 in object space", mk.X, mk.Y)
	}

	gm, err := gametilemap.LoadTiled(data, gametilemap.TilesetLoader{})
	if err != nil {
		t.Fatal(err)
	}
	if gm.Orientation != gametilemap.OrientationIsometric || gm.TileWidth != 32 || gm.TileHeight != 16 || gm.Width != 4 {
		t.Fatalf("NSGo Game reads %v %vx%v", gm.Orientation, gm.TileWidth, gm.TileHeight)
	}
	for li, l := range m.Layers {
		gl := gm.Layer(l.Name)
		for i, c := range l.Cells {
			if gl.Data[i] != c.GID() {
				t.Fatalf("NSGo Game reads layer %d cell %d as %#x, want %#x", li, i, gl.Data[i], c.GID())
			}
		}
	}
	// NSGo Game puts the marker's object-space point on screen at the middle of its cell, as Tiled draws it.
	got := gm.ObjectLayer(Decor).Objects[0]
	tm := gm.TileToWorld(2, 1)
	ox, oy := float64(got.X)/16, float64(got.Y)/16
	sx, sy := (ox-oy)*16, (ox+oy)*8
	if math.Abs(sx-float64(tm.X)+16) > 1e-4 || math.Abs(sy-float64(tm.Y)) > 1e-4 {
		t.Errorf("the marker projects to %v,%v, its cell's middle is %v", sx, sy, tm)
	}
}

// TestStaggeredAndHexTMX writes staggered and hexagonal maps: each declares its stagger and, hexagonal, the side length that makes Godot's regular hexagons, its collision shapes are polygons covering exactly the solid cells' area, and NSGo Game reads the same grid back.
func TestStaggeredAndHexTMX(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	for _, tc := range grids() {
		if !tc.g.Staggers() {
			continue
		}
		p := randomPlan(rng, 7, 6)
		m := build(t, tc.ts, p, Options{Grid: tc.g, Layers: []string{Ground, Walls}})
		data, err := m.TMX("", "sheet.png")
		if err != nil {
			t.Fatal(err)
		}
		var doc tmxDocFull
		if err := xml.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Orientation != string(tc.g.Orientation) || doc.StaggerAxis != tc.g.StaggerAxis || doc.StaggerIndex != tc.g.StaggerIndex {
			t.Fatalf("%+v: header %+v", tc.g, doc)
		}
		wantSide := 0
		if tc.g.Orientation == Hexagonal {
			wantSide = 16
		}
		if doc.HexSide != wantSide {
			t.Errorf("%+v: hexsidelength %d, want %d", tc.g, doc.HexSide, wantSide)
		}
		w, h := m.cellSize()
		cellArea := w * h / 2
		if tc.g.Orientation == Hexagonal {
			cellArea = w * h * 0.75
		}
		solid := 0
		for _, s := range m.Solid {
			if s {
				solid++
			}
		}
		area := 0.0
		for _, o := range doc.Groups[0].Objects {
			if o.Polygon == nil {
				t.Fatalf("%+v: collision object %+v is no polygon", tc.g, o)
			}
			var pts [][2]float64
			for _, pt := range strings.Fields(o.Polygon.Points) {
				x, y, _ := strings.Cut(pt, ",")
				fx, _ := strconv.ParseFloat(x, 64)
				fy, _ := strconv.ParseFloat(y, 64)
				pts = append(pts, [2]float64{fx, fy})
			}
			a := polygonArea(pts)
			if a <= 0 {
				t.Fatalf("%+v: collision polygon %v does not run clockwise on screen", tc.g, pts)
			}
			area += a
		}
		if math.Abs(area-float64(solid)*cellArea) > 1e-6 {
			t.Errorf("%+v: collision polygons cover %v square pixels, the %d solid cells %v", tc.g, area, solid, float64(solid)*cellArea)
		}
		gm, err := gametilemap.LoadTiled(data, gametilemap.TilesetLoader{})
		if err != nil {
			t.Fatal(err)
		}
		axis := gametilemap.StaggerY
		if tc.g.StaggerAxis == AxisX {
			axis = gametilemap.StaggerX
		}
		if (gm.Orientation == gametilemap.OrientationHexagonal) != (tc.g.Orientation == Hexagonal) || gm.StaggerAxis != axis || (gm.StaggerIndex == gametilemap.StaggerEven) != (tc.g.StaggerIndex == Even) {
			t.Errorf("%+v: NSGo Game reads %v axis %v index %v", tc.g, gm.Orientation, gm.StaggerAxis, gm.StaggerIndex)
		}
	}
}

// wallSheet draws a sheet for ts in which tile i's opaque pixels fill a rectangle inset i%3+1 pixels from its cell's left edge and 2 from the others, a different shape per tile.
func wallSheet(ts *Tileset) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, ts.ImageWidth, ts.ImageHeight))
	for id := range ts.TileCount {
		col, row := ts.Coords(id)
		x0, y0 := col*ts.TileWidth, row*ts.TileHeight
		for y := y0 + 2; y < y0+ts.TileHeight-2; y++ {
			for x := x0 + id%3 + 1; x < x0+ts.TileWidth-2; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 180, B: 150, A: 255})
			}
		}
	}
	return img
}

var occluderRE = regexp.MustCompile(`\[sub_resource type="OccluderPolygon2D" id="OccluderPolygon2D_(\d+)"\]\npolygon = PackedVector2Array\(([^)]*)\)`)

// TestOccludersMatchCollision traces the walls tiles of square and iso maps: the Godot TileSet holds one OccluderPolygon2D per walls tile, each spritephysics' outline of the tile's pixels from its cell's middle, set on its atlas tile's occlusion layer, the ground layer of the scene casts none, and the Tiled map's occluders group places one polygon per walls cell that NSGo Game reads.
func TestOccludersMatchCollision(t *testing.T) {
	for _, tc := range []struct {
		g  Grid
		ts *Tileset
	}{
		{Grid{Orientation: Orthogonal}, fullTileset(tileset.Blob)},
		{Grid{Staggered, AxisY, Odd}, isoTileset(tileset.Blob)},
	} {
		p := gridPlan(t, "######", "#....#", "#.##.#", "#....#", "######")
		m := build(t, tc.ts, p, Options{Layers: []string{Ground, Walls}, Grid: tc.g, Flip: true, Seed: 5})
		img := wallSheet(tc.ts)
		if err := m.TraceOccluders(img); err != nil {
			t.Fatal(err)
		}
		var used []int
		for _, c := range m.Layers[1].Cells {
			if !c.Empty() && !slices.Contains(used, c.Tile) {
				used = append(used, c.Tile)
			}
		}
		if len(m.Occluders) != len(used) || len(used) == 0 {
			t.Fatalf("%+v: %d occluders for %d walls tiles", tc.g, len(m.Occluders), len(used))
		}
		tres := string(m.GodotTileSet("sheet.png"))
		found := occluderRE.FindAllStringSubmatch(tres, -1)
		if len(found) != len(used) {
			t.Fatalf("%+v: %d OccluderPolygon2D in the TileSet, want %d:\n%s", tc.g, len(found), len(used), tres)
		}
		pivot := spritephysics.Vec{float64(tc.ts.TileWidth) / 2, float64(tc.ts.TileHeight - tc.ts.FloorHeight/2)}
		for _, f := range found {
			id, _ := strconv.Atoi(f[1])
			col, row := tc.ts.Coords(id)
			sh, err := spritephysics.Trace(img, "sheet.png", []spritephysics.Frame{{Rect: image.Rect(col*tc.ts.TileWidth, row*tc.ts.TileHeight, (col+1)*tc.ts.TileWidth, (row+1)*tc.ts.TileHeight), SourceW: tc.ts.TileWidth, SourceH: tc.ts.TileHeight}}, spritephysics.DefaultOptions())
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			for _, v := range sh.Frames[0].Polygons[0].Outer {
				want = append(want, godotNum(v[0]-pivot[0]), godotNum(v[1]-pivot[1]))
			}
			if got := f[2]; got != strings.Join(want, ", ") {
				t.Errorf("%+v tile %d: occluder %s, spritephysics' outline %s", tc.g, id, got, strings.Join(want, ", "))
			}
			if key := fmt.Sprintf("%d:%d/0/occlusion_layer_0/polygon = SubResource(\"OccluderPolygon2D_%d\")", col, row, id); !strings.Contains(tres, key) {
				t.Errorf("%+v: the TileSet does not set %s", tc.g, key)
			}
		}
		if !strings.Contains(tres, "occlusion_layer_0/light_mask = 1") {
			t.Errorf("%+v: the TileSet declares no occlusion layer", tc.g)
		}
		scene := string(m.Godot("Level", "level.tres", false))
		if !strings.Contains(scene, "[node name=\"ground\" type=\"TileMapLayer\" parent=\".\"]\ntile_map_data") || strings.Count(scene, "occlusion_enabled = false") != 1 {
			t.Errorf("%+v: the ground layer should cast no shadows:\n%.600s", tc.g, scene)
		}

		gm := gameMap(t, m)
		ol := gm.ObjectLayer("occluders")
		walls := 0
		for _, c := range m.Layers[1].Cells {
			if !c.Empty() {
				walls++
			}
		}
		if ol == nil || len(ol.Objects) != walls {
			t.Fatalf("%+v: NSGo Game reads %v occluders, want %d", tc.g, ol, walls)
		}
		for _, o := range ol.Objects {
			if o.Type != "occluder" || len(o.Points) < 3 {
				t.Errorf("%+v: occluder object %+v", tc.g, o)
			}
		}
	}
}

// TestGodotGrids holds the Godot TileSet and scene of an isometric, a staggered and a hexagonal map to goldens: tile_shape, tile_layout and tile_offset_axis lay the cells out as Tiled does, the iso tiles lift their texture so the floor fills the cell, and the collision and navigation polygons follow the grid.
func TestGodotGrids(t *testing.T) {
	p := gridPlan(t, "####", "#..#", "#..#", "####")
	p.Markers = []PlanMarker{{Kind: "player", X: 1, Y: 1}}
	for name, tc := range map[string]struct {
		g  Grid
		ts *Tileset
	}{
		"iso":       {Grid{Orientation: Isometric}, isoTileset(tileset.WangEdge)},
		"staggered": {Grid{Staggered, AxisX, Even}, isoTileset(tileset.WangEdge)},
		"hex":       {Grid{Hexagonal, AxisY, Odd}, hexTileset(HexPointy)},
	} {
		m := build(t, tc.ts, p, Options{Layers: []string{Ground, Decor}, Grid: tc.g})
		var b bytes.Buffer
		b.Write(m.GodotTileSet("sheet.png"))
		b.WriteString("\n; ---- scene ----\n\n")
		b.Write(m.Godot("Level", "level.tres", true))
		golden(t, name+".godot", b.Bytes())
	}
}

// TestWFCPlan collapses plans for tilesets that draw only some neighbourhoods on every grid: every ground cell gets a tile, the solid border holds, the same seed gives the same plan and another seed another.
func TestWFCPlan(t *testing.T) {
	sparse := func(ts *Tileset, keep func(mask int) bool) *Tileset {
		ts.Masks = slices.Clone(ts.Masks)
		for i, m := range ts.Masks {
			if !keep(m) {
				ts.Masks[i] = -1
			}
		}
		return ts
	}
	cases := []struct {
		g    Grid
		ts   *Tileset
		flip bool
	}{
		// A blob set without its lone pillar and dead ends.
		{Grid{Orientation: Orthogonal}, sparse(fullTileset(tileset.Blob), func(m int) bool { return bits(m&0x55) >= 2 }), false},
		{Grid{Orientation: Orthogonal}, sparse(fullTileset(tileset.WangCorner), func(m int) bool { return m != 5 && m != 10 }), false},
		{Grid{Orientation: Isometric}, isoTileset(tileset.WangEdge), true},
		{Grid{Staggered, AxisY, Odd}, sparse(isoTileset(tileset.Blob), func(m int) bool { return bits(m&0x55) != 1 }), false},
		{Grid{Hexagonal, AxisX, Even}, sparse(hexTileset(HexFlat), func(m int) bool { return bits(m) >= 2 }), false},
	}
	for _, tc := range cases {
		w, h := 14, 12
		var plans []*Plan
		for _, seed := range []int64{3, 3, 4} {
			p, err := WFCPlan(tc.ts, tc.g, w, h, seed, tc.flip)
			if err != nil {
				t.Fatalf("%+v %s: %v", tc.g, tc.ts.Layout, err)
			}
			plans = append(plans, p)
		}
		if !slices.Equal(plans[0].Open, plans[1].Open) || slices.Equal(plans[0].Open, plans[2].Open) {
			t.Errorf("%+v %s: seeds 3, 3 and 4 do not give the same and then another plan", tc.g, tc.ts.Layout)
		}
		p := plans[0]
		open := 0
		for i, o := range p.Open {
			x, y := i%w, i/w
			if o {
				open++
				if tc.ts.Layout != tileset.WangCorner && (x == 0 || y == 0 || x == w-1 || y == h-1) {
					t.Fatalf("%+v: border cell %d,%d is open", tc.g, x, y)
				}
			}
		}
		if open < len(p.Open)/8 {
			t.Errorf("%+v %s: only %d of %d cells open", tc.g, tc.ts.Layout, open, len(p.Open))
		}
		m := build(t, tc.ts, p, Options{Grid: tc.g, Flip: tc.flip})
		if m.Unmatched[Ground] != 0 {
			t.Errorf("%+v %s: %d ground cells fit no tile", tc.g, tc.ts.Layout, m.Unmatched[Ground])
		}
	}
}

func bits(m int) int {
	n := 0
	for ; m != 0; m &= m - 1 {
		n++
	}
	return n
}
