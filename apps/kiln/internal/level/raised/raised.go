// Package raised finds the walkable surfaces of a level that cannot be walked up to: the tops of walls and furniture, and roofs. kiln minimap, patrol, spawns and vcams share it, so they agree on what a level's floor is.
package raised

import (
	"cmp"
	"math"
	"slices"
)

// floorShare is how large the floor below a surface must be, as a share of that surface, for the surface to count as raised over it. Below that the lower floor is a pit in a surface that is itself the floor.
const floorShare = 0.05

// edgeShare is how much of a surface's edge must fall straight to a lower floor, and not run into a slope too steep to walk, for the surface to count as raised. A landscape's steep slopes are here and there narrower than a grid cell, which must not drop the plateau above them.
const edgeShare = 0.05

// pitDepth, an agent's height in metres, and pitShare tell a pit in a floor from a room between low walls, which have the same shape: a floor less than pitShare as large as the surface around it and less than pitDepth below it is a pool, a canal or a trench in a surface that is itself the floor, however many of them there are. The four pools of an arena are each a third of its ground, and the rooms of a dungeon, which its doors join into one floor, half its solid walls or more.
const (
	pitDepth = 1.8
	pitShare = 0.4
)

// shoreShare is how much of a surface's edge must rise out of a liquid for the surface to count as standing in it, as the wall around a lava pit does with its inner edge.
const shoreShare = 1. / 3

// Surfaces are a level's walkable surfaces on a grid, by index: within one, neighbouring cells can be walked between.
type Surfaces struct {
	// Area is each surface's size in cells and Mean its mean height.
	Area []int
	Mean []float64
	// Drops[a][b] counts the cell edges along which surface a stands above surface b, less those along which b stands above a.
	Drops []map[int]int
	// Steep counts the cell edges along which a surface borders a slope too steep to walk.
	Steep []int
	// Covered counts the cells of a surface that lie below another surface; nil when no cell does.
	Covered []int
	// Shore counts the cell edges along which a surface borders a liquid and Above is how far it stands above the liquid there on average; nil in a level without liquids.
	Shore []int
	Above []float64
}

// Under returns, for each surface, the area of the floor it stands above when it cannot be walked up to, and 0 for a surface that is itself floor. A surface is raised when it stands above the floor beside it, directly, on another raised surface or behind a parapet: a wall top smaller than the surface, that rises less above it than it stands above the floor on the wall's other side, and goes most of the way around. Neither a pit in a surface, as recess has it, nor the inside of a solid is the floor below it. A surface that rises out of a liquid by more than an agent's height is raised over the largest floor at the liquid's level, unless that is the smaller of the two. Slopes too steep to walk separate surfaces without a drop between two neighbouring cells, so a plateau in a landscape, which has them nearly all around, stays floor.
func (s *Surfaces) Under() []int {
	order := make([]int, 0, len(s.Area))
	for id, n := range s.Area {
		if n > 0 {
			order = append(order, id)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(s.Mean[a], s.Mean[b]) })
	under := make([]int, len(s.Area))
	for _, a := range order {
		floor, through, edge := 0, 0, 0
		beyond, parapet := 0, 0
		for b, over := range s.Drops[a] {
			switch {
			case over > 0 && under[b] > 0:
				edge += over
				through = max(through, under[b])
			case over > 0 && !s.recess(b, a):
				edge += over
				floor += s.Area[b]
			case over < 0 && s.Area[b] < s.Area[a]:
				for c, n := range s.Drops[b] {
					if n > 0 && c != a && s.Mean[b]-s.Mean[a] < s.Mean[a]-s.Mean[c] {
						beyond = max(beyond, s.Area[c], under[c])
						parapet -= over
						over = 0
					}
				}
			}
		}
		if 2*parapet > edge+s.Steep[a] {
			// The parapet goes most of the way around, as it does on a roof.
			edge += parapet
			through = max(through, beyond)
		}
		floor = max(floor, through)
		if edge > 0 && float64(floor) >= floorShare*float64(s.Area[a]) && float64(edge) >= edgeShare*float64(edge+s.Steep[a]) {
			under[a] = floor
		} else {
			under[a] = s.ashore(a, edge+s.Steep[a], under)
		}
	}
	return under
}

// ashore returns the area of the largest floor at the level of the liquid surface a rises out of, or 0 when a is itself floor. rest is how much of a's edge does not border the liquid, and under what Under found of the surfaces lower than a.
func (s *Surfaces) ashore(a, rest int, under []int) int {
	if s.Shore == nil || s.Above[a] <= pitDepth || float64(s.Shore[a]) < shoreShare*float64(s.Shore[a]+rest) {
		return 0
	}
	floor := 0
	for b, n := range s.Area {
		if n >= s.Area[a] && under[b] == 0 && s.Shore[b] > 0 && s.Above[b] <= pitDepth && s.Mean[a]-s.Mean[b] > pitDepth {
			floor = max(floor, n)
		}
	}
	return floor
}

// recess reports whether surface b, which a stands above, is a recess of a rather than the floor a stands on: a pit, as pitDepth has it, or less than half as large and mostly below other surfaces, which is the inside of a solid the level's floor runs through, or a cellar.
func (s *Surfaces) recess(b, a int) bool {
	if float64(s.Area[b]) < pitShare*float64(s.Area[a]) && s.Mean[a]-s.Mean[b] < pitDepth {
		return true
	}
	return s.Covered != nil && 2*s.Covered[b] > s.Area[b] && 2*s.Area[b] < s.Area[a]
}

// Cell is a walkable cell of a level's grid: its column, its height and the surface it is part of.
type Cell struct {
	I, J    int
	Y       float64
	Surface int
}

// Step is the largest difference in height between two neighbouring cells of one surface: maxStep, or what a slope of maxSlopeDeg rises over a cell of size metres when that is more.
func Step(maxStep, maxSlopeDeg, size float64) float64 {
	return max(maxStep, size*math.Tan(maxSlopeDeg*math.Pi/180)*1.01)
}

// FromCells sorts out how the n surfaces that cells, which may lie above each other in a column, are part of stand beside each other. Two neighbouring cells stand one above the other when their heights differ by more than step, and steep reports whether a column without a walkable cell holds a slope too steep to walk.
func FromCells(cells []Cell, n int, step float64, steep func(i, j int) bool) *Surfaces {
	s := &Surfaces{Area: make([]int, n), Mean: make([]float64, n), Drops: make([]map[int]int, n), Steep: make([]int, n), Covered: make([]int, n)}
	columns := make(map[[2]int][]Cell, len(cells))
	for _, c := range cells {
		s.Area[c.Surface]++
		s.Mean[c.Surface] += c.Y
		columns[[2]int{c.I, c.J}] = append(columns[[2]int{c.I, c.J}], c)
	}
	for id, n := range s.Area {
		if n > 0 {
			s.Mean[id] /= float64(n)
		}
		s.Drops[id] = map[int]int{}
	}
	for _, c := range cells {
		if slices.ContainsFunc(columns[[2]int{c.I, c.J}], func(o Cell) bool { return o.Y > c.Y && o.Surface != c.Surface }) {
			s.Covered[c.Surface]++
		}
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			i, j := c.I+d[0], c.J+d[1]
			beside := columns[[2]int{i, j}]
			if len(beside) == 0 {
				if steep(i, j) {
					s.Steep[c.Surface]++
				}
				continue
			}
			below, same := -1, false
			for k, b := range beside {
				same = same || b.Surface == c.Surface
				if b.Y < c.Y-step && (below < 0 || b.Y > beside[below].Y) {
					below = k
				}
			}
			// A column where the surface goes on is not an edge of it, whatever lies below.
			if same || below < 0 {
				continue
			}
			s.Drops[c.Surface][beside[below].Surface]++
			s.Drops[beside[below].Surface][c.Surface]--
		}
	}
	return s
}

// AddShores counts the edges of cells beside a liquid, which level gives the height of in a column without a walkable cell.
func (s *Surfaces) AddShores(cells []Cell, level func(i, j int) (y float64, ok bool)) {
	s.Shore, s.Above = make([]int, len(s.Area)), make([]float64, len(s.Area))
	walkable := make(map[[2]int]bool, len(cells))
	for _, c := range cells {
		walkable[[2]int{c.I, c.J}] = true
	}
	for _, c := range cells {
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			i, j := c.I+d[0], c.J+d[1]
			if walkable[[2]int{i, j}] {
				continue
			}
			if y, ok := level(i, j); ok {
				s.Shore[c.Surface]++
				s.Above[c.Surface] += c.Y - y
			}
		}
	}
	for id, n := range s.Shore {
		if n > 0 {
			s.Above[id] /= float64(n)
		}
	}
}
