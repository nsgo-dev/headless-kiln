package raised_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/raised"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/vcams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// grid returns the cells of a level of n by n columns, whose height and surface at gives.
func grid(n int, at func(i, j int) (y float64, surface int)) []raised.Cell {
	var cells []raised.Cell
	for i := range n {
		for j := range n {
			y, s := at(i, j)
			cells = append(cells, raised.Cell{I: i, J: j, Y: y, Surface: s})
		}
	}
	return cells
}

func TestUnder(t *testing.T) {
	// block is a level at height 0 but for a square of it from lo to hi, surface 1, at height y.
	block := func(lo, hi int, y float64) func(i, j int) (float64, int) {
		return func(i, j int) (float64, int) {
			if i >= lo && i < hi && j >= lo && j < hi {
				return y, 1
			}
			return 0, 0
		}
	}
	table, box := block(4, 10, 1), block(6, 8, 2)
	for name, c := range map[string]struct {
		at   func(i, j int) (float64, int)
		want []int // how much floor each surface stands above
	}{
		"a room cut into a solid block":    {block(5, 13, -3), []int{64, 0}},
		"a table on the floor":             {block(5, 9, 1), []int{0, 384}},
		"a pit in the floor":               {block(5, 8, -2), []int{0, 0}},
		"a room between low solid walls":   {block(4, 16, -1.5), []int{144, 0}},
		"a wide shallow pool in the floor": {block(3, 13, -1.2), []int{0, 0}},
		"a kerb lower than a step":         {block(5, 9, 0.2), []int{0, 0}},
		"a box on a table": {func(i, j int) (float64, int) {
			if y, s := box(i, j); s == 1 {
				return y, 2
			}
			return table(i, j)
		}, []int{0, 364, 364}},
	} {
		got := raised.FromCells(grid(20, c.at), len(c.want), 0.5, func(int, int) bool { return false }).Under()
		for id, want := range c.want {
			if got[id] != want {
				t.Errorf("%s: surface %d stands above %d cells of floor, want %d", name, id, got[id], want)
			}
		}
	}
}

// TestUnderIgnoresTheInsideOfSolids runs a level's floor on through the solid platform that stands on it, as generated levels do: the floor the platform's top is part of, by a ramp, is not raised over the floor inside the platform.
func TestUnderIgnoresTheInsideOfSolids(t *testing.T) {
	cells := grid(20, func(i, j int) (float64, int) {
		if i < 6 && j < 6 {
			return 3, 0
		}
		return 0, 0
	})
	for i := range 6 {
		for j := range 6 {
			cells = append(cells, raised.Cell{I: i, J: j, Surface: 1})
		}
	}
	// The platform's cornice covers its edge, where the inside goes on without the top above it.
	for j := range 6 {
		cells = append(cells, raised.Cell{I: 6, J: j, Surface: 1})
		cells = slices.DeleteFunc(cells, func(c raised.Cell) bool { return c.I == 6 && c.J == j && c.Surface == 0 })
	}
	if got := raised.FromCells(cells, 2, 0.5, func(int, int) bool { return false }).Under(); got[0] != 0 || got[1] != 0 {
		t.Errorf("the surfaces stand above %v cells of floor, want none", got)
	}
}

// TestArenaFloorIsAroundItsPools holds patrol and vcams to the ground of arenas: the courtyard's runs on inside its walls and its solid corner balconies, and the lava pit's lies around pools that are together larger than it.
func TestArenaFloorIsAroundItsPools(t *testing.T) {
	cover := 0.8
	for _, c := range []struct {
		arena            string
		waypoints, cells int // at least this many in the middle, at ground level
	}{{"courtyard", 50, 2500}, {"lava-pit", 20, 800}} {
		sc, _, err := scenebiome.BuildArena(scenebiome.ArenaSpec{Type: c.arena, Radius: 22, Cover: &cover, Seed: 3})
		if err != nil {
			t.Fatal(err)
		}
		ground := func(x, y, z float64) bool { return math.Abs(x) < 15 && math.Abs(z) < 15 && math.Abs(y) < 0.5 }
		tact, err := scenelighting.AnalyzeTacticalAI(sc, scenelighting.DefaultTacticalAIOptions())
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, w := range tact.Waypoints {
			if ground(w.Position[0], w.Position[1], w.Position[2]) {
				n++
			}
		}
		if n < c.waypoints {
			t.Errorf("%s: %d of %d waypoints are on the ground, want %d", c.arena, n, len(tact.Waypoints), c.waypoints)
		}
		nm, err := sceneobject.BuildNavMesh(sc, scenescatter.DefaultNavMeshOptions())
		if err != nil {
			t.Fatal(err)
		}
		floor, err := vcams.FloorFromNavMesh(nm, vcams.DefaultSample)
		if err != nil {
			t.Fatal(err)
		}
		n = 0
		for _, cell := range floor.Cells {
			if ground(cell.Rect.Min[0], cell.Y, cell.Rect.Min[1]) {
				n++
			}
		}
		if n < c.cells {
			t.Errorf("%s: %d of the cameras' %d floor cells are on the ground, want %d", c.arena, n, len(floor.Cells), c.cells)
		}
	}
}

// TestDungeonFloorIsItsRooms holds the tools that walk a level to the rooms of a dungeon without a roof, whose walls are one solid block with a top larger than all rooms together: nobody patrols or watches from it, and no camera covers it, though the walls be lower than an agent. Lower still, the doors do not let one through, and rooms nobody can walk between are no different from pools.
func TestDungeonFloorIsItsRooms(t *testing.T) {
	for _, height := range []float64{3, 1.75} {
		t.Run(fmt.Sprintf("walls %g m high", height), func(t *testing.T) { dungeonFloorIsItsRooms(t, height) })
	}
}

func dungeonFloorIsItsRooms(t *testing.T, height float64) {
	sc, _, err := scenespline.BuildDungeon(scenespline.DungeonSpec{Rooms: 4, Width: 16, Depth: 16, Seed: 5, Height: height})
	if err != nil {
		t.Fatal(err)
	}
	tact, err := scenelighting.AnalyzeTacticalAI(sc, scenelighting.DefaultTacticalAIOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(tact.Waypoints) == 0 || len(tact.PatrolRoutes) == 0 || len(tact.CoverPoints) == 0 {
		t.Fatalf("the rooms have %d waypoints, %d patrol routes and %d cover points", len(tact.Waypoints), len(tact.PatrolRoutes), len(tact.CoverPoints))
	}
	// The dungeon's stairs rise to three fifths of its walls.
	top := 0.7 * height
	onWalls := func(p [3]float64) bool { return p[1] > top }
	for _, w := range tact.Waypoints {
		if onWalls(w.Position) {
			t.Fatalf("waypoint %d is on top of the walls: %v", w.ID, w.Position)
		}
	}
	for _, v := range tact.VantagePoints {
		if onWalls(v.Position) {
			t.Fatalf("vantage point %d is on top of the walls: %v", v.ID, v.Position)
		}
	}
	for _, c := range tact.ChokePoints {
		if onWalls(c.Position) {
			t.Fatalf("choke point %d is on top of the walls: %v", c.ID, c.Position)
		}
	}

	nm, err := sceneobject.BuildNavMesh(sc, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatal(err)
	}
	floor, err := vcams.FloorFromNavMesh(nm, vcams.DefaultSample)
	if err != nil {
		t.Fatal(err)
	}
	if floor.Bounds3DY[1] > top || math.IsInf(floor.Bounds3DY[0], 0) {
		t.Errorf("the cameras' floor reaches from %v to %v m, up the walls", floor.Bounds3DY[0], floor.Bounds3DY[1])
	}
	seen := map[int]bool{}
	for _, c := range floor.Cells {
		seen[c.Region] = true
	}
	if len(seen) != floor.Regions {
		t.Errorf("the floor counts %d regions and has cells of %d", floor.Regions, len(seen))
	}
}

// TestUnderOverLiquids holds the wall around a lava pit, which rises 6 m out of the lava, to be no floor beside the island in it, but keeps an island that is low in the liquid, or the larger of two, whatever its height.
func TestUnderOverLiquids(t *testing.T) {
	for name, c := range map[string]struct {
		rim, island float64 // heights
		wide        int     // the rim's width in cells
		want        bool    // whether the rim is raised
	}{"wall": {4.8, 0, 3, true}, "beach": {0.3, 0, 3, false}, "cliff around a smaller island": {4.8, 0, 12, false}} {
		size := 30 + 2*c.wide
		in := func(i, m int) bool { return i >= m && i < size-m }
		var cells []raised.Cell
		for i := range size {
			for j := range size {
				switch {
				case !in(i, c.wide) || !in(j, c.wide):
					cells = append(cells, raised.Cell{I: i, J: j, Y: c.rim, Surface: 1})
				case in(i, c.wide+5) && in(j, c.wide+5):
					cells = append(cells, raised.Cell{I: i, J: j, Y: c.island})
				}
			}
		}
		if name == "wall" {
			// An island larger than the rim.
			for k := range 200 {
				cells = append(cells, raised.Cell{I: 1000 + k%10, J: k / 10, Y: c.island})
			}
		}
		s := raised.FromCells(cells, 2, 0.5, func(int, int) bool { return false })
		if got := s.Under(); got[0] != 0 || got[1] != 0 {
			t.Errorf("%s: raised over %v cells with nothing known of the liquid", name, got)
		}
		s.AddShores(cells, func(i, j int) (float64, bool) { return -1.2, in(i, 0) && in(j, 0) })
		if got := s.Under(); got[0] != 0 || (got[1] > 0) != c.want {
			t.Errorf("%s: raised over %v cells, want the rim raised = %v", name, got, c.want)
		}
	}
}
