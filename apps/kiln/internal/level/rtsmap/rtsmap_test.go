package rtsmap

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/fog"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind"
	"github.com/nsgo-dev/nsgo-game/pkg/rts"
	"github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"
)

// box returns the 12 outward-wound triangles of an axis-aligned box.
func box(lo, hi [3]float64) [][3][3]float64 {
	p := func(i int) [3]float64 {
		v := lo
		if i&1 != 0 {
			v[0] = hi[0]
		}
		if i&2 != 0 {
			v[1] = hi[1]
		}
		if i&4 != 0 {
			v[2] = hi[2]
		}
		return v
	}
	quads := [][4]int{{0, 4, 6, 2}, {1, 3, 7, 5}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 2, 3, 1}, {4, 5, 7, 6}}
	var out [][3][3]float64
	for _, q := range quads {
		out = append(out, [3][3]float64{p(q[0]), p(q[1]), p(q[2])}, [3][3]float64{p(q[0]), p(q[2]), p(q[3])})
	}
	return out
}

// quad returns two triangles a, b, c, d.
func quad(a, b, c, d [3]float64) [][3][3]float64 {
	return [][3][3]float64{{a, b, c}, {a, c, d}}
}

// heightfield returns an upward-facing grid surface of h over [0, w] x [0, depth] with vertices every step.
func heightfield(w, depth, step float64, h func(x float64) float64) [][3][3]float64 {
	var out [][3][3]float64
	for x := 0.0; x < w-1e-9; x += step {
		for z := 0.0; z < depth-1e-9; z += step {
			a := [3]float64{x, h(x), z}
			b := [3]float64{x, h(x), z + step}
			c := [3]float64{x + step, h(x + step), z + step}
			d := [3]float64{x + step, h(x + step), z}
			out = append(out, quad(a, b, c, d)...)
		}
	}
	return out
}

// propsLevel is a 20 x 12 floor with a crate, a wall, a canopy, a zero-thickness fence and two markers.
func propsLevel() Input {
	return Input{
		Meshes: []Mesh{
			{Object: "floor", Tris: box([3]float64{0, -1, 0}, [3]float64{20, 0, 12})},
			{Object: "crate", Tris: box([3]float64{2, 0, 2}, [3]float64{4, 1, 4})},
			{Object: "wall", Tris: box([3]float64{6, 0, 0}, [3]float64{7, 3, 6})},
			{Object: "canopy", Tris: box([3]float64{10, 3, 2}, [3]float64{12, 4, 4})},
			{Object: "fence", Tris: quad([3]float64{14.5, 0, 2}, [3]float64{14.5, 3, 2}, [3]float64{14.5, 3, 5}, [3]float64{14.5, 0, 5})},
		},
		Markers: []Marker{
			{Name: "gold_mine", Kind: KindResource, Pos: [3]float64{8.2, 0, 9.9}},
			{Name: "start_1", Kind: KindStart, Pos: [3]float64{1.5, 0, 10.5}},
			{Name: "start_2", Kind: KindStart, Pos: [3]float64{18.9, 0, 1.1}},
		},
	}
}

func build(t *testing.T, in Input, o Options) *Map {
	t.Helper()
	m, err := Build(in, o)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func inRect(c, r, c0, r0, c1, r1 int) bool { return c >= c0 && c < c1 && r >= r0 && r < r1 }

func TestObstaclesBlockTheirCells(t *testing.T) {
	m := build(t, propsLevel(), DefaultOptions())
	if m.Cols != 20 || m.Rows != 12 || m.OriginX != 0 || m.OriginZ != 0 {
		t.Fatalf("grid %dx%d at (%v, %v), want 20x12 at (0, 0)", m.Cols, m.Rows, m.OriginX, m.OriginZ)
	}
	for r := range m.Rows {
		for c := range m.Cols {
			cell := m.At(c, r)
			crate := inRect(c, r, 2, 2, 4, 4)
			wall := inRect(c, r, 6, 0, 7, 6)
			fence := c == 14 && r >= 2 && r < 5
			blocked := crate || wall || fence
			if cell.Obstacle != blocked || cell.Walkable == blocked {
				t.Errorf("cell (%d,%d): obstacle %v walkable %v, want obstacle %v", c, r, cell.Obstacle, cell.Walkable, blocked)
			}
			if cell.Cliff || cell.Level != 0 || !cell.Ground {
				t.Errorf("cell (%d,%d): cliff %v level %d ground %v on a flat floor", c, r, cell.Cliff, cell.Level, cell.Ground)
			}
			if cell.Buildable != !blocked {
				t.Errorf("cell (%d,%d): buildable %v, want %v", c, r, cell.Buildable, !blocked)
			}
		}
	}
}

func TestVisionBlockersAreTallGeometry(t *testing.T) {
	m := build(t, propsLevel(), DefaultOptions())
	for r := range m.Rows {
		for c := range m.Cols {
			tall := inRect(c, r, 6, 0, 7, 6) || (c == 14 && r >= 2 && r < 5)
			if got := m.At(c, r).VisionBlocker; got != tall {
				t.Errorf("cell (%d,%d): vision blocker %v, want %v", c, r, got, tall)
			}
		}
	}
	// The 1 m crate blocks vision once the blocker height is under it, and the canopy over open ground never does.
	o := DefaultOptions()
	o.BlockerHeight = 0.8
	m = build(t, propsLevel(), o)
	if !m.At(2, 2).VisionBlocker || m.At(10, 2).VisionBlocker {
		t.Errorf("with -blocker-height 0.8: crate %v canopy %v, want true false", m.At(2, 2).VisionBlocker, m.At(10, 2).VisionBlocker)
	}
}

func TestMarkersLandInTheirCells(t *testing.T) {
	m := build(t, propsLevel(), DefaultOptions())
	want := []Placed{
		{Marker: Marker{Name: "start_1", Kind: KindStart}, Col: 1, Row: 10},
		{Marker: Marker{Name: "start_2", Kind: KindStart}, Col: 18, Row: 1},
		{Marker: Marker{Name: "gold_mine", Kind: KindResource}, Col: 8, Row: 9},
	}
	if len(m.Markers) != len(want) {
		t.Fatalf("markers %+v, want %+v", m.Markers, want)
	}
	for i, w := range want {
		g := m.Markers[i]
		if g.Name != w.Name || g.Kind != w.Kind || g.Col != w.Col || g.Row != w.Row {
			t.Errorf("marker %d = %s %s (%d,%d), want %s %s (%d,%d)", i, g.Kind, g.Name, g.Col, g.Row, w.Kind, w.Name, w.Col, w.Row)
		}
	}
}

func TestSlopesAndCliffs(t *testing.T) {
	tan := func(deg float64) float64 { return math.Tan(deg * math.Pi / 180) }
	top := tan(20) * 2
	h := func(x float64) float64 {
		switch {
		case x <= 4:
			return 0
		case x <= 6:
			return (x - 4) * tan(20)
		case x <= 8:
			return top
		case x <= 9:
			return top + (x-8)*tan(60)
		}
		return top + tan(60)
	}
	m := build(t, Input{Meshes: []Mesh{{Object: "terrain", Tris: heightfield(12, 4, 0.5, h)}}}, DefaultOptions())
	for r := range m.Rows {
		for _, c := range []int{0, 1, 2, 3} {
			if cell := m.At(c, r); !cell.Buildable || cell.Level != 0 {
				t.Errorf("flat cell (%d,%d): buildable %v level %d, want buildable on level 0", c, r, cell.Buildable, cell.Level)
			}
		}
		for _, c := range []int{4, 5} {
			if cell := m.At(c, r); !cell.Walkable || cell.Buildable || math.Abs(cell.Slope-20) > 0.5 {
				t.Errorf("20 degree cell (%d,%d): walkable %v buildable %v slope %.2f, want walkable, unbuildable, 20", c, r, cell.Walkable, cell.Buildable, cell.Slope)
			}
		}
		if cell := m.At(8, r); !cell.Cliff || cell.Walkable || cell.Buildable {
			t.Errorf("60 degree cell (8,%d): cliff %v walkable %v buildable %v, want a cliff", r, cell.Cliff, cell.Walkable, cell.Buildable)
		}
		for _, c := range []int{10, 11} {
			if cell := m.At(c, r); !cell.Buildable || cell.Level != 1 {
				t.Errorf("plateau cell (%d,%d): buildable %v level %d, want buildable on level 1", c, r, cell.Buildable, cell.Level)
			}
		}
	}
}

// plateauLevel is a floor and a 2.5 m plateau box on it, with a crate on the plateau.
func plateauLevel(terrain bool) Input {
	return Input{Meshes: []Mesh{
		{Object: "ground", Terrain: terrain, Tris: box([3]float64{0, -1, 0}, [3]float64{10, 0, 4})},
		{Object: "plateau", Terrain: terrain, Tris: box([3]float64{5, 0, 0}, [3]float64{10, 2.5, 4})},
		{Object: "crate", Tris: box([3]float64{7, 2.5, 1}, [3]float64{8, 3.5, 2})},
	}}
}

func TestTerrainMakesPlateausCliffLevels(t *testing.T) {
	m := build(t, plateauLevel(true), DefaultOptions())
	for r := range m.Rows {
		for c := range m.Cols {
			cell := m.At(c, r)
			wantLevel := 0
			if c >= 5 {
				wantLevel = 1
			}
			crate := c == 7 && r == 1
			wantWalk := c != 5 && !crate
			if cell.Level != wantLevel || cell.Walkable != wantWalk || cell.Cliff != (c == 5) || cell.Obstacle != crate {
				t.Errorf("cell (%d,%d): level %d walkable %v cliff %v obstacle %v, want level %d walkable %v cliff %v obstacle %v", c, r, cell.Level, cell.Walkable, cell.Cliff, cell.Obstacle, wantLevel, wantWalk, c == 5, crate)
			}
		}
	}
	// Without terrain, the plateau is a block standing on the floor.
	m = build(t, plateauLevel(false), DefaultOptions())
	for r := range m.Rows {
		for c := range m.Cols {
			if cell := m.At(c, r); cell.Obstacle != (c >= 5) || cell.Level != 0 {
				t.Errorf("no terrain: cell (%d,%d): obstacle %v level %d, want obstacle %v level 0", c, r, cell.Obstacle, cell.Level, c >= 5)
			}
		}
	}
}

func TestNavMeshLimitsWalkableCells(t *testing.T) {
	in := propsLevel()
	in.NavTris = quad([3]float64{0, 0, 0}, [3]float64{0, 0, 12}, [3]float64{5, 0, 12}, [3]float64{5, 0, 0})
	m := build(t, in, DefaultOptions())
	for r := range m.Rows {
		for c := range m.Cols {
			cell := m.At(c, r)
			if cell.OffNav != (c >= 5) {
				t.Errorf("cell (%d,%d): off nav %v, want %v", c, r, cell.OffNav, c >= 5)
			}
			if c >= 5 && (cell.Walkable || cell.Buildable) {
				t.Errorf("cell (%d,%d) off the navmesh is walkable", c, r)
			}
		}
	}
	if !m.At(0, 0).Walkable || m.At(2, 2).Walkable {
		t.Error("the navmesh changed cells on it")
	}
}

func TestFilesRoundTrip(t *testing.T) {
	in := propsLevel()
	in.Meshes = append(in.Meshes, Mesh{Object: "hill", Tris: box([3]float64{16, 0, 7}, [3]float64{20, 2.5, 12})})
	m := build(t, in, DefaultOptions())
	files, err := Encode(m, "props", true)
	if err != nil {
		t.Fatal(err)
	}
	tm, err := Load(files.Tiled)
	if err != nil {
		t.Fatal(err)
	}
	again, err := tilemap.EncodeTiled(tm)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, files.Tiled) {
		t.Fatal("the map does not encode back to the same bytes after loading")
	}
	if tm.Width != m.Cols || tm.Height != m.Rows || float64(tm.Origin.X) != m.OriginX || float64(tm.Origin.Y) != m.OriginZ {
		t.Fatalf("loaded map %dx%d at %v", tm.Width, tm.Height, tm.Origin)
	}
	levels := -1
	for i, l := range tm.Layers {
		if l.Name == LevelsLayer {
			levels = i
		}
	}
	for r := range m.Rows {
		for c := range m.Cols {
			cell := m.At(c, r)
			if got := tm.FlagsAt(c, r); got != cell.Flags() {
				t.Errorf("cell (%d,%d): flags %b, want %b", c, r, got, cell.Flags())
			}
			ts, local := tm.TilesetForGID(tm.TileAt(levels, c, r))
			lvl, ok := 0, false
			if ts != nil {
				lvl, ok = ts.TileProperties[local].Int("level")
			}
			if ok != cell.Ground || lvl != cell.Level {
				t.Errorf("cell (%d,%d): level %d (%v), want %d", c, r, lvl, ok, cell.Level)
			}
		}
	}
	if len(tm.Objects) != 1 || len(tm.Objects[0].Objects) != len(m.Markers) {
		t.Fatalf("marker objects %+v", tm.Objects)
	}
	for i, o := range tm.Objects[0].Objects {
		p := m.Markers[i]
		col, _ := o.Properties.Int("col")
		row, _ := o.Properties.Int("row")
		if o.Name != p.Name || o.Type != p.Kind || o.Shape != tilemap.ObjectPoint || col != p.Col || row != p.Row {
			t.Errorf("marker object %d = %+v, want %+v", i, o, p)
		}
		world := core.Point{X: tm.Origin.X + core.Points(o.X), Y: tm.Origin.Y + core.Points(o.Y)}
		if c, r := tm.WorldToTile(world); c != p.Col || r != p.Row {
			t.Errorf("marker %s at tile (%d,%d), want (%d,%d)", p.Name, c, r, p.Col, p.Row)
		}
	}

	// The rts.Map holds every cell's flags and level and the markers, and its fog is the fog file.
	rm := parseRTS(t, files.Map)
	if rm.Name != "props" || rm.Width != m.Cols || rm.Height != m.Rows || rm.CellSize != float32(m.Cell) || rm.Origin != (math2d.Vec2{X: float32(m.OriginX), Y: float32(m.OriginZ)}) {
		t.Fatalf("rts map %q %dx%d of %v at %v", rm.Name, rm.Width, rm.Height, rm.CellSize, rm.Origin)
	}
	for r := range m.Rows {
		for c := range m.Cols {
			cell := m.At(c, r)
			if rm.Walkable(c, r) != cell.Walkable || rm.Buildable(c, r) != cell.Buildable || rm.BlocksVision(c, r) != cell.VisionBlocker || rm.IsCliff(c, r) != cell.Cliff || rm.CliffLevel(c, r) != cell.Level {
				t.Errorf("rts cell (%d,%d) flags %v level %d, want %+v", c, r, rm.Flags(c, r), rm.CliffLevel(c, r), *cell)
			}
		}
	}
	if len(rm.StartLocations) != 2 || len(rm.Resources) != 1 {
		t.Fatalf("starts %+v resources %+v", rm.StartLocations, rm.Resources)
	}
	for _, p := range m.Markers {
		var at math2d.Vec2
		switch p.Kind {
		case KindStart:
			s, ok := rm.StartLocation(p.Name)
			if !ok {
				t.Fatalf("no start location %s", p.Name)
			}
			at = s.Pos()
		case KindResource:
			s, ok := rm.Resource(p.Name)
			if !ok || s.Kind != ResourceKind {
				t.Fatalf("resource site %s = %+v", p.Name, s)
			}
			at = s.Pos()
		}
		if cell, ok := rm.CellAt(at); !ok || cell != (pathfind.Cell{Col: p.Col, Row: p.Row}) || math.Abs(float64(at.X)-p.Pos[0]) > 1e-5 || math.Abs(float64(at.Y)-p.Pos[2]) > 1e-5 {
			t.Errorf("%s at %v in cell %v, want %v in (%d,%d)", p.Name, at, cell, p.Pos, p.Col, p.Row)
		}
	}

	var f fog.Fog
	if err := json.Unmarshal(files.Fog, &f); err != nil {
		t.Fatal(err)
	}
	fogAgain, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(append(fogAgain, '\n'), files.Fog) {
		t.Fatal("the fog does not encode back to the same bytes after loading")
	}
	fromMap, err := json.Marshal(rm.Fog())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fromMap, fogAgain) {
		t.Fatal("the fog of the loaded rts map differs from the fog file")
	}
	for r := range m.Rows {
		for c := range m.Cols {
			if f.Opaque(c, r) != m.At(c, r).VisionBlocker {
				t.Errorf("fog cell (%d,%d): opaque %v, want %v", c, r, f.Opaque(c, r), m.At(c, r).VisionBlocker)
			}
		}
	}
}

// parseRTS reads an rts.Map document as a game does with rts.ParseMap and checks that it encodes back to the same bytes.
func parseRTS(t *testing.T, data []byte) *rts.Map {
	t.Helper()
	rm, err := rts.ParseMap(data)
	if err != nil {
		t.Fatalf("rts.ParseMap: %v\n%s", err, data)
	}
	again, err := rm.Encode()
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("the rts map does not encode back to the same bytes after loading (%v)", err)
	}
	return rm
}

func TestGridDrivesRTSFlowFields(t *testing.T) {
	files, err := Encode(build(t, propsLevel(), DefaultOptions()), "props", false)
	if err != nil {
		t.Fatal(err)
	}
	if files.Tiled != nil {
		t.Error("a Tiled map without asking for one")
	}
	rm := parseRTS(t, files.Map)
	ff := rts.NewFlowField(rm.Origin, rm.CellSize)
	if !ff.Build(rm.Grid(), pathfind.Cell{Col: 1, Row: 10}) {
		t.Fatal("no flow field to start_1")
	}
	if ff.Reachable(6, 3) || ff.Reachable(2, 2) {
		t.Error("the flow field enters the wall or the crate")
	}
	if !ff.Reachable(18, 1) || !ff.Reachable(10, 2) {
		t.Error("start_2 or the open ground under the canopy cannot reach start_1")
	}
}

// TestRampsJoinPlateaus checks that two plateaus joined by a slope give an rts.Map whose Grid finds a path up the slope, and none up the cliff beside it.
func TestRampsJoinPlateaus(t *testing.T) {
	// Low ground at x < 10 and a 4 m plateau at x > 20, 10 m deep; a 22 degree slope joins them at z < 4, and at z >= 4 the plateau ends in a sheer cliff at x = 20 over low ground running up to it. The drop from the slope's side to the low ground at z = 4 makes cliffs of row 3, so the slope is walkable on rows 0 to 2.
	slope := func(x float64) float64 { return min(max((x-10)*0.4, 0), 4) }
	cliff := func(x float64) float64 {
		if x > 20 {
			return 4
		}
		return 0
	}
	in := Input{Meshes: []Mesh{
		{Object: "slope", Terrain: true, Tris: heightfield(30, 4, 0.5, slope)},
		{Object: "cliff", Terrain: true, Tris: shift(heightfield(30, 6, 0.5, cliff), 4)},
	}}
	m := build(t, in, DefaultOptions())
	if m.Cols != 30 || m.Rows != 10 || m.MaxLevel() != 2 {
		t.Fatalf("grid %dx%d with %d levels", m.Cols, m.Rows, m.MaxLevel()+1)
	}
	files, err := Encode(m, "ramps", false)
	if err != nil {
		t.Fatal(err)
	}
	if files.Transitions.Ramps == 0 || files.Transitions.Steep != 0 {
		t.Errorf("transitions %+v, want ramps on the slope and no steep steps", files.Transitions)
	}
	rm := parseRTS(t, files.Map)
	for r := range 3 {
		for c := 10; c < 20; c++ {
			if !rm.Walkable(c, r) {
				t.Errorf("slope cell (%d,%d) is not walkable", c, r)
			}
		}
	}
	astar := pathfind.NewAStar()
	low, high := pathfind.Cell{Col: 2, Row: 8}, pathfind.Cell{Col: 27, Row: 8}
	path, _, ok := astar.Find(rm.Grid(), low, high)
	if !ok {
		t.Fatal("no path from the low ground up the slope to the plateau")
	}
	upSlope := false
	for _, c := range path {
		upSlope = upSlope || (c.Row < 4 && c.Col >= 10 && c.Col < 20)
	}
	if !upSlope {
		t.Errorf("path %v does not climb the slope", path)
	}
	for i := 1; i < len(path); i++ {
		if !rm.CanStep(path[i-1].Col, path[i-1].Row, path[i].Col, path[i].Row) {
			t.Errorf("path steps from %v to %v, which rts.Map forbids", path[i-1], path[i])
		}
	}
	// Without the slope, the cliff alone keeps the low ground from the plateau.
	in.Meshes = []Mesh{{Object: "cliff", Terrain: true, Tris: heightfield(30, 10, 0.5, cliff)}}
	files, err = Encode(build(t, in, DefaultOptions()), "cliff", false)
	if err != nil {
		t.Fatal(err)
	}
	rm = parseRTS(t, files.Map)
	if _, _, ok := astar.Find(rm.Grid(), low, high); ok {
		t.Error("a path climbs the cliff")
	}
}

// shift moves tris dz along +Z.
func shift(tris [][3][3]float64, dz float64) [][3][3]float64 {
	out := make([][3][3]float64, len(tris))
	for i, t := range tris {
		for k := range 3 {
			out[i][k] = [3]float64{t[k][0], t[k][1], t[k][2] + dz}
		}
	}
	return out
}

func TestDeterministic(t *testing.T) {
	a, err := Encode(build(t, propsLevel(), DefaultOptions()), "props", true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Encode(build(t, propsLevel(), DefaultOptions()), "props", true)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Map, b.Map) || !bytes.Equal(a.Fog, b.Fog) || !bytes.Equal(a.Tiled, b.Tiled) {
		t.Fatal("two runs encode differently")
	}
	ma, mb := Minimap(build(t, propsLevel(), DefaultOptions()), 4), Minimap(build(t, propsLevel(), DefaultOptions()), 4)
	if !bytes.Equal(ma.Pix, mb.Pix) || ma.Bounds().Dx() != 80 || ma.Bounds().Dy() != 48 {
		t.Fatalf("minimap %v differs between runs or is not 4 px a cell", ma.Bounds())
	}
}

func TestOptionsValidate(t *testing.T) {
	bad := []func(*Options){
		func(o *Options) { o.Cell = 0 },
		func(o *Options) { o.Samples = 0 },
		func(o *Options) { o.Samples = MaxSamples + 1 },
		func(o *Options) { o.WalkSlope = 90 },
		func(o *Options) { o.BuildSlope = 50 },
		func(o *Options) { o.Step = -1 },
		func(o *Options) { o.ObstacleHeight = 0 },
		func(o *Options) { o.AgentHeight = 0.1 },
		func(o *Options) { o.BlockerHeight = math.NaN() },
		func(o *Options) { o.LevelHeight = 0 },
	}
	for i, f := range bad {
		o := DefaultOptions()
		f(&o)
		if o.Validate() == nil {
			t.Errorf("case %d: %+v validates", i, o)
		}
	}
	if err := DefaultOptions().Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(Input{}, DefaultOptions()); err == nil {
		t.Error("an empty level builds")
	}
	o := DefaultOptions()
	o.Cell = 0.001
	if _, err := Build(propsLevel(), o); err == nil {
		t.Error("a grid over MaxCells builds")
	}
}

// TestNonFiniteMarkerFails checks that a marker at NaN or ±Inf fails the build rather than turning the grid bounds into NaN and panicking.
func TestNonFiniteMarkerFails(t *testing.T) {
	for _, pos := range [][3]float64{{math.NaN(), 0, 1}, {1, 0, math.Inf(1)}, {math.Inf(-1), 0, 1}} {
		in := propsLevel()
		in.Markers = append(in.Markers, Marker{Name: "start_bad", Kind: KindStart, Pos: pos})
		if _, err := Build(in, DefaultOptions()); err == nil || !strings.Contains(err.Error(), "start_bad has a non-finite position") {
			t.Errorf("marker at %v: error %v", pos, err)
		}
	}
}

// TestFencesOnGridLinesBlock checks that a single-quad fence lying exactly on a cell boundary, as one snapped to whole units is, blocks the cell behind its face, whichever way it faces, so neither the pathing grid nor the fog leaks through it.
func TestFencesOnGridLinesBlock(t *testing.T) {
	cases := []struct {
		name  string
		fence [][3][3]float64
		// blocked reports the cells the fence blocks.
		blocked func(c, r int) bool
		// from and to are on opposite sides of the fence.
		from, to pathfind.Cell
	}{
		{"x facing +x", quad([3]float64{5, 0, 0}, [3]float64{5, 3, 0}, [3]float64{5, 3, 6}, [3]float64{5, 0, 6}), func(c, r int) bool { return c == 4 }, pathfind.Cell{Col: 0, Row: 0}, pathfind.Cell{Col: 9, Row: 0}},
		{"x facing -x", quad([3]float64{5, 0, 0}, [3]float64{5, 0, 6}, [3]float64{5, 3, 6}, [3]float64{5, 3, 0}), func(c, r int) bool { return c == 5 }, pathfind.Cell{Col: 0, Row: 0}, pathfind.Cell{Col: 9, Row: 0}},
		{"z facing +z", quad([3]float64{0, 0, 3}, [3]float64{10, 0, 3}, [3]float64{10, 3, 3}, [3]float64{0, 3, 3}), func(c, r int) bool { return r == 2 }, pathfind.Cell{Col: 0, Row: 0}, pathfind.Cell{Col: 0, Row: 5}},
		{"z facing -z", quad([3]float64{0, 0, 3}, [3]float64{0, 3, 3}, [3]float64{10, 3, 3}, [3]float64{10, 0, 3}), func(c, r int) bool { return r == 3 }, pathfind.Cell{Col: 0, Row: 0}, pathfind.Cell{Col: 0, Row: 5}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := Input{Meshes: []Mesh{
				{Object: "floor", Tris: box([3]float64{0, -1, 0}, [3]float64{10, 0, 6})},
				{Object: "fence", Tris: tc.fence},
			}}
			m := build(t, in, DefaultOptions())
			for r := range m.Rows {
				for c := range m.Cols {
					cell := m.At(c, r)
					want := tc.blocked(c, r)
					if cell.Obstacle != want || cell.VisionBlocker != want || cell.Walkable == want {
						t.Errorf("cell (%d,%d): obstacle %v vision blocker %v walkable %v, want blocked %v", c, r, cell.Obstacle, cell.VisionBlocker, cell.Walkable, want)
					}
				}
			}
			files, err := Encode(m, "fence", false)
			if err != nil {
				t.Fatal(err)
			}
			rm := parseRTS(t, files.Map)
			ff := rts.NewFlowField(rm.Origin, rm.CellSize)
			if !ff.Build(rm.Grid(), tc.from) {
				t.Fatal("no flow field")
			}
			if ff.Reachable(tc.to.Col, tc.to.Row) {
				t.Errorf("the flow field crosses the fence from %v to %v", tc.from, tc.to)
			}
		})
	}
	// A box whose side lies on a grid line blocks only its own cells, not the cell its side faces.
	m := build(t, Input{Meshes: []Mesh{
		{Object: "floor", Tris: box([3]float64{0, -1, 0}, [3]float64{10, 0, 6})},
		{Object: "crate", Tris: box([3]float64{2, 0, 2}, [3]float64{4, 3, 4})},
	}}, DefaultOptions())
	for r := range m.Rows {
		for c := range m.Cols {
			if want := inRect(c, r, 2, 2, 4, 4); m.At(c, r).Obstacle != want {
				t.Errorf("crate: cell (%d,%d) obstacle %v, want %v", c, r, m.At(c, r).Obstacle, want)
			}
		}
	}
}

func TestBuildBoundsItsSize(t *testing.T) {
	// A cell tiny enough to overflow an int on conversion must fail on every architecture rather than wrap to a 1x1 grid.
	o := DefaultOptions()
	o.Cell = 1e-300
	if _, err := Build(propsLevel(), o); err == nil {
		t.Error("a 1e-300 cell builds")
	}
	// Rays: a grid under MaxCells still fails when its samples exceed MaxRays.
	o = DefaultOptions()
	o.Cell = 0.02
	o.Samples = MaxSamples
	if _, err := Build(propsLevel(), o); err == nil {
		t.Errorf("%d cells of %d rays build", 1000*600, MaxSamples*MaxSamples)
	}
	// Levels: a level height far under the terrain's relief gives more cliff levels than MaxLevel.
	o = DefaultOptions()
	o.LevelHeight = 1e-9
	if _, err := Build(plateauLevel(true), o); err == nil {
		t.Error("a map over MaxLevel cliff levels builds")
	}
	// The 2.5 m plateau is level 127 at 2.5/127 m a level, the highest an rts.Map holds, and 128 a step lower.
	o.LevelHeight = 2.5 / 127
	if m, err := Build(plateauLevel(true), o); err != nil || m.MaxLevel() != 127 {
		t.Errorf("127 levels: %v", err)
	} else if _, err := Encode(m, "tall", false); err != nil {
		t.Errorf("127 levels encode: %v", err)
	}
	o.LevelHeight = 2.5 / 128.5
	if _, err := Build(plateauLevel(true), o); err == nil || !strings.Contains(err.Error(), "raise -level-height") {
		t.Errorf("128 levels: error %v", err)
	}
	// Minimap: the pixels a cell shrink to keep the image within MaxMinimapPixels.
	m := &Map{Cols: 1024, Rows: 1024, Cell: 1, Cells: make([]Cell, 1024*1024)}
	if img := Minimap(m, 64); img.Bounds().Dx()*img.Bounds().Dy() > MaxMinimapPixels {
		t.Errorf("minimap %v is over %d pixels", img.Bounds(), MaxMinimapPixels)
	}
}
