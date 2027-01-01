// Package meshparts finds the parts of an object, one for each of its materials, that are pieces of one surface.
package meshparts

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// positionTolerance is how far apart two vertices may be and still stand at one position.
const positionTolerance = 1e-6

// PositionIDs numbers the positions of a mesh, giving the vertices within positionTolerance of each other the same number.
func PositionIDs(positions []math3d.Vec3) []uint32 {
	n := len(positions)
	ids := make([]uint32, n)
	tol := positionTolerance
	tolSq := tol * tol
	grid := make(map[[3]int64][]uint32, n)
	reps := make([]math3d.Vec3, 0, n)

	for i, p := range positions {
		c := [3]int64{
			int64(math.Floor(float64(p.X) / tol)),
			int64(math.Floor(float64(p.Y) / tol)),
			int64(math.Floor(float64(p.Z) / tol)),
		}
		best := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, pid := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if best >= 0 && int(pid) >= best {
							continue
						}
						if distSq(reps[pid], p) <= tolSq {
							best = int(pid)
						}
					}
				}
			}
		}
		if best >= 0 {
			ids[i] = uint32(best)
			continue
		}
		pid := uint32(len(reps))
		ids[i] = pid
		reps = append(reps, p)
		grid[c] = append(grid[c], pid)
	}
	return ids
}

func distSq(a, b math3d.Vec3) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	dz := float64(a.Z) - float64(b.Z)
	return dx*dx + dy*dy + dz*dz
}

// Groups splits the parts pis, whose meshes mesh gives, into those that make up one surface, each group and the groups themselves in the order of pis: two parts do when an open edge of one runs along an open edge of the other. Parts that only touch, such as a closed box standing on another, stay apart.
func Groups(pis []int, mesh func(pi int) *render3d.Mesh) [][]int {
	if len(pis) < 2 {
		if len(pis) == 0 {
			return nil
		}
		return [][]int{pis}
	}
	var positions []math3d.Vec3
	starts := make([]int, len(pis))
	for i, pi := range pis {
		starts[i] = len(positions)
		positions = append(positions, mesh(pi).Positions...)
	}
	posID := PositionIDs(positions)

	root := make([]int, len(pis))
	for i := range root {
		root[i] = i
	}
	find := func(i int) int {
		for root[i] != i {
			i = root[i]
		}
		return i
	}
	// side is an open edge of a part, up when the part's face runs it from the lower position.
	type side struct {
		part int
		up   bool
	}
	key := func(a, b uint32) [2]uint32 { return [2]uint32{min(a, b), max(a, b)} }
	open := make(map[[2]uint32][]side)
	for i, pi := range pis {
		m := mesh(pi)
		ids := posID[starts[i] : starts[i]+len(m.Positions)]
		uses := make(map[[2]uint32]int, len(m.Indices)/2)
		each := func(f func(a, b uint32)) { eachEdge(m, ids, f) }
		each(func(a, b uint32) { uses[key(a, b)]++ })
		each(func(a, b uint32) {
			k := key(a, b)
			if uses[k] != 1 {
				return
			}
			for _, s := range open[k] {
				if s.up != (a < b) {
					// The lower index leads, so a group is known by its first part.
					x, y := find(s.part), find(i)
					root[max(x, y)] = min(x, y)
				}
			}
			open[k] = append(open[k], side{part: i, up: a < b})
		})
	}

	at := make(map[int]int, len(pis))
	var groups [][]int
	for i, pi := range pis {
		r := find(i)
		g, ok := at[r]
		if !ok {
			g = len(groups)
			at[r] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], pi)
	}
	return groups
}

// eachEdge calls f with the two positions, numbered by ids, of every edge of every triangle of m, in the triangle's order. Without indices every three vertices are a triangle.
func eachEdge(m *render3d.Mesh, ids []uint32, f func(a, b uint32)) {
	n, vert := len(m.Positions), func(c int) uint32 { return uint32(c) }
	if len(m.Indices) >= 3 {
		n, vert = len(m.Indices), func(c int) uint32 { return m.Indices[c] }
	}
	for c := 0; c+2 < n; c += 3 {
		t := [3]uint32{vert(c), vert(c + 1), vert(c + 2)}
		if int(max(t[0], t[1], t[2])) >= len(ids) {
			continue
		}
		for k := range 3 {
			if a, b := ids[t[k]], ids[t[(k+1)%3]]; a != b {
				f(a, b)
			}
		}
	}
}
