package world

import (
	"bytes"
	"image"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/rooms"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo-game/pkg/worldmap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tilemap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

func opts(seed uint64) Options {
	return Options{Seed: seed, Rooms: 10, Keys: 3, Loops: 2, Attempts: DefaultAttempts, CellW: 12, CellH: 8, TileSize: 16}
}

func generate(t *testing.T, o Options) (*World, *Solution) {
	t.Helper()
	w, sol, ds, err := Generate(o)
	if err != nil {
		t.Fatal(err)
	}
	if diag.HasErrors(ds) || w == nil || sol == nil {
		t.Fatalf("seed %d: %v", o.Seed, ds)
	}
	return w, sol
}

// blobTileset is a tileset drawing every blob neighbourhood once as 16-pixel tiles, eight to a row.
func blobTileset() *tilemap.Tileset {
	tiles := tileset.Tiles(tileset.Blob)
	ts := &tilemap.Tileset{Layout: tileset.Blob, Shape: tilemap.Square, Name: "ground", TileWidth: 16, TileHeight: 16, FloorHeight: 16, Columns: 8, TileCount: len(tiles), Image: "sheet.png"}
	ts.ImageWidth, ts.ImageHeight = 128, 16*((len(tiles)+7)/8)
	for _, tl := range tiles {
		ts.Masks = append(ts.Masks, tl.Mask)
	}
	return ts
}

// TestSolvesEverySeed generates worlds from many seeds and requires the solver to walk each from the start through every room, picking the keys up in lock order, with the rooms apart, every door on a wall its rooms share and every key in a zone before its lock.
func TestSolvesEverySeed(t *testing.T) {
	for seed := uint64(1); seed <= 40; seed++ {
		o := opts(seed)
		o.Rooms = 8 + int(seed%9)
		o.Keys = int(seed % 5)
		w, sol := generate(t, o)
		if sol.Reached != len(w.Rooms) || !slices.Equal(sol.Order, DefaultItems[:o.Keys]) {
			t.Fatalf("seed %d: reached %d of %d rooms, keys %v", seed, sol.Reached, len(w.Rooms), sol.Order)
		}
		if len(w.Rooms) > o.Rooms+o.Keys || len(w.Keys) != o.Keys {
			t.Fatalf("seed %d: %d rooms for %d asked, %d keys", seed, len(w.Rooms), o.Rooms, len(w.Keys))
		}
		for i, a := range w.Rooms {
			if a.W < 1 || a.H < 1 || a.W > 2 || a.H > 2 {
				t.Fatalf("seed %d: room %s is %dx%d cells", seed, a.ID, a.W, a.H)
			}
			for _, b := range w.Rooms[i+1:] {
				if (rect{a.X, a.Y, a.W, a.H}).overlaps(rect{b.X, b.Y, b.W, b.H}) {
					t.Fatalf("seed %d: rooms %s and %s overlap", seed, a.ID, b.ID)
				}
			}
		}
		for _, d := range w.Doors {
			a, b := w.Rooms[d.A], w.Rooms[d.B]
			if _, _, _, ok := touching(rect{a.X, a.Y, a.W, a.H}, rect{b.X, b.Y, b.W, b.H}); !ok {
				t.Fatalf("seed %d: door between %s and %s, which do not touch", seed, a.ID, b.ID)
			}
		}
		for _, k := range w.Keys {
			d := w.Doors[k.Door]
			if d.Lock != k.Item || w.Rooms[k.Room].Zone >= w.Rooms[d.Other(k.Approach)].Zone {
				t.Fatalf("seed %d: key %s in zone %d opens a door into zone %d", seed, k.Item, w.Rooms[k.Room].Zone, w.Rooms[d.Other(k.Approach)].Zone)
			}
		}
	}
}

// handWorld is three rooms of one 8x6 cell in a row, open inside a wall, joined by doors: room0's to room1 locked by red, with the red key in room2, behind its own lock.
func handWorld() *World {
	w := &World{CellW: 8, CellH: 6, TileSize: 16, Start: 0, Goal: 2, StartAt: [2]int{3, 3}, GoalAt: [2]int{3, 3}, CriticalPath: []int{0, 1, 2}}
	for i := range 3 {
		p := &tilemap.Plan{Width: 8, Height: 6, Open: make([]bool, 48)}
		for y := 1; y < 5; y++ {
			for x := 1; x < 7; x++ {
				p.Open[y*8+x] = true
			}
		}
		w.Rooms = append(w.Rooms, Room{ID: []string{"room0", "room1", "room2"}[i], X: i, W: 1, H: 1, Plan: p})
	}
	w.Doors = []Door{{A: 0, B: 1, Vertical: true, X: 8, Y: 1, Span: DoorSpan, Lock: "red"}, {A: 1, B: 2, Vertical: true, X: 16, Y: 1, Span: DoorSpan}}
	for di := range w.Doors {
		for _, r := range []int{w.Doors[di].A, w.Doors[di].B} {
			for _, c := range w.DoorCells(di, r) {
				w.Rooms[r].Plan.Open[c[1]*8+c[0]] = true
			}
		}
	}
	w.Keys = []Key{{Item: "red", Room: 2, X: 4, Y: 2, Door: 0, Approach: 0}}
	return w
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code+" "+d.Object)
	}
	return out
}

// TestSolverCatchesSoftlock hands the solver worlds that cannot be finished: a key behind its own lock, a door walled up on one side and a room cut in two, and requires a located error for each.
func TestSolverCatchesSoftlock(t *testing.T) {
	w := handWorld()
	sol, ds := Solve(w)
	want := []string{"world-key-unreachable room2", "world-room-unreachable room1", "world-room-unreachable room2"}
	if got := codes(ds); !slices.Equal(got, want) || sol.Reached != 1 || len(sol.Order) != 0 {
		t.Fatalf("got %v, reached %d, order %v; want %v", got, sol.Reached, sol.Order, want)
	}
	for _, d := range ds {
		if d.Severity != diag.Error || d.Field == "" || d.Message == "" || d.Fix == "" {
			t.Fatalf("diagnostic not located: %+v", d)
		}
	}
	if ds[0].Message != "the red key in room room2 is only reachable through its own lock" {
		t.Fatalf("key message: %q", ds[0].Message)
	}

	// With the key in room0 the world solves.
	w.Keys[0].Room, w.Keys[0].X = 0, 2
	if sol, ds := Solve(w); len(ds) != 0 || sol.Reached != 3 || !slices.Equal(sol.Order, []string{"red"}) {
		t.Fatalf("solvable world: %v, %+v", ds, sol)
	}

	// Walling up room2's side of the second door blocks it.
	for _, c := range w.DoorCells(1, 2) {
		w.Rooms[2].Plan.Open[c[1]*8+c[0]] = false
	}
	if _, ds := Solve(w); !slices.Equal(codes(ds), []string{"world-door-blocked room1", "world-room-unreachable room2"}) {
		t.Fatalf("walled-up door: %v", codes(ds))
	}

	// A wall across room1 cuts its two doors apart.
	w = handWorld()
	w.Keys[0].Room, w.Keys[0].X = 0, 2
	for y := range 6 {
		w.Rooms[1].Plan.Open[y*8+4] = false
	}
	if _, ds := Solve(w); !slices.Equal(codes(ds), []string{"world-door-blocked room1", "world-room-unreachable room2"}) {
		t.Fatalf("split room: %v", codes(ds))
	}
}

// TestDoorsLineUp checks that a door's opening is open on the same world rows or columns in both rooms' plans and in the solid cells of both rooms' tile maps, side by side across the wall.
func TestDoorsLineUp(t *testing.T) {
	w, _ := generate(t, opts(7))
	maps, err := w.TileMaps(blobTileset())
	if err != nil {
		t.Fatal(err)
	}
	for di, d := range w.Doors {
		ax, ay, _, _ := w.RoomTiles(d.A)
		bx, by, _, _ := w.RoomTiles(d.B)
		ca, cb := w.DoorCells(di, d.A), w.DoorCells(di, d.B)
		for k := range ca {
			wa := [2]int{ax + ca[k][0], ay + ca[k][1]}
			wb := [2]int{bx + cb[k][0], by + cb[k][1]}
			step := [2]int{0, 1}
			if d.Vertical {
				step = [2]int{1, 0}
			}
			if wb[0]-wa[0] != step[0] || wb[1]-wa[1] != step[1] {
				t.Fatalf("door %d tile %d: %v in %s and %v in %s are not side by side", di, k, wa, w.Rooms[d.A].ID, wb, w.Rooms[d.B].ID)
			}
			for _, side := range []struct {
				room int
				c    [2]int
			}{{d.A, ca[k]}, {d.B, cb[k]}} {
				m := maps[side.room]
				if !w.Rooms[side.room].Plan.Open[side.c[1]*m.Width+side.c[0]] || m.Solid[side.c[1]*m.SolidWidth+side.c[0]] {
					t.Fatalf("door %d tile %d is shut in %s at %v", di, k, w.Rooms[side.room].ID, side.c)
				}
			}
		}
	}
	// Away from doors a room's rim is wall.
	for ri, r := range w.Rooms {
		p := r.Plan
		var doorTiles [][2]int
		for di, d := range w.Doors {
			if d.A == ri || d.B == ri {
				doorTiles = append(doorTiles, w.DoorCells(di, ri)...)
			}
		}
		for y := range p.Height {
			for x := range p.Width {
				rim := x == 0 || y == 0 || x == p.Width-1 || y == p.Height-1
				if rim && p.Open[y*p.Width+x] != slices.Contains(doorTiles, [2]int{x, y}) {
					t.Fatalf("room %s rim tile %d,%d open=%v", r.ID, x, y, p.Open[y*p.Width+x])
				}
			}
		}
	}
}

// TestOutputsParse writes the room map, the minimap, the Tiled world with its maps and the LDtk project, and reads each back with NSGo Game: the same rooms at the same rectangles, the doors as links, and the markers.
func TestOutputsParse(t *testing.T) {
	w, _ := generate(t, opts(3))
	data, err := rooms.Encode(w.RoomsMap())
	if err != nil {
		t.Fatal(err)
	}
	rm, err := rooms.Parse(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if len(rm.Rooms) != len(w.Rooms) || rm.Transition.Kind != rooms.KindSlide {
		t.Fatalf("room map: %+v", rm)
	}
	// Rooms that touch share an edge but no point.
	for ri := range w.Rooms {
		r := rm.Room(w.Rooms[ri].ID)
		x, y, wd, ht := w.px(ri)
		if r == nil || r.X != x || r.Y != y || r.Width != wd || r.Height != ht {
			t.Fatalf("room %s: %+v", w.Rooms[ri].ID, r)
		}
	}

	wd, err := worldmap.Encode(w.WorldMap())
	if err != nil {
		t.Fatal(err)
	}
	doc, err := worldmap.Parse(wd)
	if err != nil {
		t.Fatalf("%v\n%s", err, wd)
	}
	links := 0
	for _, r := range doc.Rooms {
		links += len(r.Links)
	}
	if links != len(w.Doors) || len(doc.Markers) != 2+2*len(w.Keys) {
		t.Fatalf("worldmap: %d links for %d doors, %d markers", links, len(w.Doors), len(doc.Markers))
	}

	maps, err := w.TileMaps(blobTileset())
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	var names []string
	for ri, m := range maps {
		b, err := m.TMJ("", "../sheet.png")
		if err != nil {
			t.Fatal(err)
		}
		name := "rooms/" + w.Rooms[ri].ID + ".tmj"
		files[name] = b
		names = append(names, name)
		tm, err := gametilemap.LoadTiled(b, gametilemap.TilesetLoader{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if tm.Width != m.Width || tm.Height != m.Height {
			t.Fatalf("%s: %dx%d", name, tm.Width, tm.Height)
		}
	}
	tw, err := w.TiledWorld(names)
	if err != nil {
		t.Fatal(err)
	}
	pw, err := gametilemap.ParseTiledWorld(tw)
	if err != nil {
		t.Fatalf("%v\n%s", err, tw)
	}
	for ri, pm := range pw.Maps {
		x, y, wdt, ht := w.px(ri)
		if pm.FileName != names[ri] || pm.X != int(x) || pm.Y != int(y) || pm.Width != int(wdt) || pm.Height != int(ht) {
			t.Fatalf("Tiled world map %d: %+v", ri, pm)
		}
	}
	lw, err := gametilemap.LoadTiledWorld(tw, gametilemap.TiledWorldLoader{LoadMap: func(name string) ([]byte, error) { return files[name], nil }})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := lw.LoadAll()
	if err != nil || len(loaded) != len(w.Rooms) {
		t.Fatalf("loaded %d of %d levels: %v", len(loaded), len(w.Rooms), err)
	}

	ld, err := w.LDtk(maps, "sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	lr, err := rooms.FromLDtk(ld, "")
	if err != nil {
		t.Fatal(err)
	}
	for ri, r := range lr {
		x, y, wdt, ht := w.px(ri)
		if r.ID != w.Rooms[ri].ID || r.X != x || r.Y != y || r.Width != wdt || r.Height != ht {
			t.Fatalf("LDtk level %d: %+v", ri, r)
		}
	}
	// A lone unnamed level is what kiln tilemap -ldtk writes.
	one, err := maps[0].LDtk("sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	if lr, err := rooms.FromLDtk(one, ""); err != nil || len(lr) != 1 || lr[0].ID != "Level_0" {
		t.Fatalf("one level: %v %+v", err, lr)
	}
}

// TestDeterministic generates a world twice from one seed and requires the same files and overview, and a different world from another seed.
func TestDeterministic(t *testing.T) {
	ts := blobTileset()
	render := func(seed uint64) ([]byte, []byte, []byte, *image.RGBA) {
		w, _ := generate(t, opts(seed))
		r, err := rooms.Encode(w.RoomsMap())
		if err != nil {
			t.Fatal(err)
		}
		m, err := worldmap.Encode(w.WorldMap())
		if err != nil {
			t.Fatal(err)
		}
		maps, err := w.TileMaps(ts)
		if err != nil {
			t.Fatal(err)
		}
		l, err := w.LDtk(maps, "sheet.png")
		if err != nil {
			t.Fatal(err)
		}
		img, err := w.Preview(2, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r, m, l, img
	}
	r1, m1, l1, i1 := render(11)
	r2, m2, l2, i2 := render(11)
	if !bytes.Equal(r1, r2) || !bytes.Equal(m1, m2) || !bytes.Equal(l1, l2) || !bytes.Equal(i1.Pix, i2.Pix) {
		t.Fatal("the same seed made different worlds")
	}
	r3, _, _, _ := render(12)
	if bytes.Equal(r1, r3) {
		t.Fatal("seeds 11 and 12 made the same world")
	}
}

func TestOptionsValidate(t *testing.T) {
	for _, o := range []Options{
		{Rooms: 1, Attempts: 1, CellW: 20, CellH: 12, TileSize: 16},
		{Rooms: 12, Keys: 11, Attempts: 1, CellW: 20, CellH: 12, TileSize: 16},
		{Rooms: 12, Keys: 2, Items: []string{"a"}, Attempts: 1, CellW: 20, CellH: 12, TileSize: 16},
		{Rooms: 12, Keys: 2, Items: []string{"a", "a"}, Attempts: 1, CellW: 20, CellH: 12, TileSize: 16},
		{Rooms: 12, Loops: 9, Attempts: 1, CellW: 20, CellH: 12, TileSize: 16},
		{Rooms: 12, Attempts: 0, CellW: 20, CellH: 12, TileSize: 16},
		{Rooms: 12, Attempts: 1, CellW: 4, CellH: 12, TileSize: 16},
	} {
		if o.Validate() == nil {
			t.Errorf("%+v validated", o)
		}
	}
}

// TestPreviewGolden holds the overview of a small world, one pixel per tile, to a golden of its top-left 64x36 pixels.
func TestPreviewGolden(t *testing.T) {
	w, _ := generate(t, Options{Seed: 2, Rooms: 4, Keys: 1, Attempts: DefaultAttempts, CellW: 8, CellH: 6, TileSize: 16})
	img, err := w.Preview(1, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	crop := img.SubImage(image.Rect(0, 0, min(64, img.Rect.Dx()), min(36, img.Rect.Dy())))
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "world.png"), crop, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}
