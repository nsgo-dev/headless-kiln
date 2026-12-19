package scenefbx

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// FBXSmoothing selects the smoothing EncodeFBX writes beside the split normals, which Unreal warns about when it is missing. Both modes derive hard edges from the normals: an edge is hard where the polygons on either side of it disagree on the normal at one of its ends, or where more than two polygons share it, comparing vertices by position so that the copies a mesh splits for normals, UVs or materials meet.
type FBXSmoothing string

const (
	// FBXSmoothingFace, the default, writes one smoothing group bitmask per polygon: polygons joined by smooth edges share a group, and groups that meet at a hard edge share no bit.
	FBXSmoothingFace FBXSmoothing = "face"
	// FBXSmoothingEdge writes an Edges array and a smooth (1) or hard (0) flag per edge, as Blender's "Smoothing: Edge" does. FBX edges join control points, which are not welded, so an importer that groups polygons over them sees no smooth edge across a split.
	FBXSmoothingEdge FBXSmoothing = "edge"
	// FBXSmoothingOff writes no smoothing.
	FBXSmoothingOff FBXSmoothing = "off"
)

// ParseFBXSmoothing parses face, edge or off.
func ParseFBXSmoothing(s string) (FBXSmoothing, error) {
	switch m := FBXSmoothing(s); m {
	case FBXSmoothingFace, FBXSmoothingEdge, FBXSmoothingOff:
		return m, nil
	}
	return "", fmt.Errorf("FBX smoothing must be face, edge or off, got %q", s)
}

// fbxSmoothNormalCos is the cosine above which two normals at one position count as the same: about a quarter of a degree, so float rounding in welded normals does not read as a crease.
const fbxSmoothNormalCos = 1 - 1e-5

// fbxTopology is the polygons of an FBX geometry over control points welded by position: each polygon vertex's next corner and polygon, and the welded edges with whether each is hard.
type fbxTopology struct {
	pvi   []int32
	next  []int
	poly  []int
	polys int
	// edges lists each welded edge's polygon sides, and pvEdge the welded edge each polygon vertex starts, -1 for an edge whose ends weld into one point, which joins nothing.
	edges  []fbxWeldedEdge
	pvEdge []int
}

type fbxWeldedEdge struct {
	// polys lists the polygon on each side, and lo and hi the polygon vertices at its lower and higher welded end on that side.
	polys, lo, hi []int
	hard          bool
}

func FbxControlPoint(v int32) int32 {
	if v < 0 {
		return -v - 1
	}
	return v
}

// newFBXTopology welds the control points at pos and marks the hard edges of the polygons pvi lists from normals, the normal of each polygon vertex.
func NewFBXTopology(pos []math3d.Vec3, pvi []int32, normals []math3d.Vec3) *fbxTopology {
	weld := fbxWeld(pos)
	t := &fbxTopology{pvi: pvi, next: make([]int, len(pvi)), poly: make([]int, len(pvi)), pvEdge: make([]int, len(pvi))}
	for start, i := 0, 0; i < len(pvi); i++ {
		t.poly[i] = t.polys
		t.next[i] = i + 1
		if pvi[i] < 0 {
			t.next[i] = start
			start = i + 1
			t.polys++
		}
	}
	index := map[[2]int32]int{}
	for i := range pvi {
		j := t.next[i]
		a, b := weld[FbxControlPoint(pvi[i])], weld[FbxControlPoint(pvi[j])]
		if a == b {
			t.pvEdge[i] = -1
			continue
		}
		lo, hi := i, j
		if a > b {
			a, b, lo, hi = b, a, j, i
		}
		k, ok := index[[2]int32{a, b}]
		if !ok {
			k = len(t.edges)
			index[[2]int32{a, b}] = k
			t.edges = append(t.edges, fbxWeldedEdge{})
		}
		e := &t.edges[k]
		e.polys, e.lo, e.hi = append(e.polys, t.poly[i]), append(e.lo, lo), append(e.hi, hi)
		t.pvEdge[i] = k
	}
	same := func(i, j int) bool {
		a, b := normals[i], normals[j]
		la, lb := a.Len(), b.Len()
		if la == 0 || lb == 0 {
			return la == lb
		}
		return float64(a.Dot(b)) >= fbxSmoothNormalCos*float64(la)*float64(lb)
	}
	for k := range t.edges {
		e := &t.edges[k]
		switch len(e.polys) {
		case 1:
		case 2:
			e.hard = !same(e.lo[0], e.lo[1]) || !same(e.hi[0], e.hi[1])
		default:
			e.hard = true
		}
	}
	return t
}

// fbxWeld numbers the points of pos so that points within a millionth of the mesh's extent (at least a micrometre in metres) of an earlier one take its number, as importers weld a split mesh back together; a point closer than that to several takes the lowest number.
func fbxWeld(pos []math3d.Vec3) []int32 {
	extent := 0.0
	for _, p := range pos {
		for _, c := range [3]float32{p.X, p.Y, p.Z} {
			if a := math.Abs(float64(c)); a <= math.MaxFloat64 {
				extent = max(extent, a)
			}
		}
	}
	eps := 1e-6 * max(1, extent)
	type cell [3]int64
	cellOf := func(p math3d.Vec3) cell {
		return cell{int64(math.Floor(float64(p.X) / eps)), int64(math.Floor(float64(p.Y) / eps)), int64(math.Floor(float64(p.Z) / eps))}
	}
	// grid holds the representative points of each cell, numbered by their first point.
	type rep struct {
		p  math3d.Vec3
		id int32
	}
	grid := map[cell][]rep{}
	weld := make([]int32, len(pos))
	var next int32
	for i, p := range pos {
		c := cellOf(p)
		id := int32(-1)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, r := range grid[cell{c[0] + dx, c[1] + dy, c[2] + dz}] {
						d := r.p.Sub(p)
						if math.Abs(float64(d.X)) <= eps && math.Abs(float64(d.Y)) <= eps && math.Abs(float64(d.Z)) <= eps && (id < 0 || r.id < id) {
							id = r.id
						}
					}
				}
			}
		}
		if id < 0 {
			id = next
			next++
			grid[c] = append(grid[c], rep{p, id})
		}
		weld[i] = id
	}
	return weld
}

// groups returns the smoothing group of each polygon, numbered in polygon order, and how many there are: polygons joined through smooth edges share one.
func (t *fbxTopology) Groups() ([]int, int) {
	parent := make([]int, t.polys)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for _, e := range t.edges {
		if len(e.polys) == 2 && !e.hard {
			if a, b := find(e.polys[0]), find(e.polys[1]); a != b {
				parent[max(a, b)] = min(a, b)
			}
		}
	}
	group := make([]int, t.polys)
	number := map[int]int{}
	for p := range t.polys {
		r := find(p)
		g, ok := number[r]
		if !ok {
			g = len(number)
			number[r] = g
		}
		group[p] = g
	}
	return group, len(number)
}

// faceSmoothing returns the smoothing group bitmask of each polygon. Groups that meet at a hard edge must share no bit, so they are coloured greedily in group order with the lowest of the 32 bits no earlier neighbour holds.
func (t *fbxTopology) FaceSmoothing() []int32 {
	group, n := t.Groups()
	neighbours := make([]map[int]bool, n)
	for _, e := range t.edges {
		for _, p := range e.polys {
			for _, q := range e.polys {
				if gp, gq := group[p], group[q]; gp != gq {
					if neighbours[gp] == nil {
						neighbours[gp] = map[int]bool{}
					}
					neighbours[gp][gq] = true
				}
			}
		}
	}
	bit := make([]int, n)
	for g := range n {
		var used uint32
		for o := range neighbours[g] {
			if o < g {
				used |= 1 << bit[o]
			}
		}
		bit[g] = g % 32
		for b := range 32 {
			if used&(1<<b) == 0 {
				bit[g] = b
				break
			}
		}
	}
	out := make([]int32, t.polys)
	for p, g := range group {
		out[p] = int32(uint32(1) << bit[g])
	}
	return out
}

// edgeSmoothing returns FBX's Edges, one per control point pair in order of first use, named by the polygon vertex that starts it, and each one's smoothing: 1 smooth, 0 hard.
func (t *fbxTopology) EdgeSmoothing() (edges, smooth []int32) {
	seen := map[[2]int32]bool{}
	for i, v := range t.pvi {
		a, b := FbxControlPoint(v), FbxControlPoint(t.pvi[t.next[i]])
		if a > b {
			a, b = b, a
		}
		if seen[[2]int32{a, b}] {
			continue
		}
		seen[[2]int32{a, b}] = true
		edges = append(edges, int32(i))
		s := int32(1)
		if k := t.pvEdge[i]; k >= 0 && t.edges[k].hard {
			s = 0
		}
		smooth = append(smooth, s)
	}
	return edges, smooth
}
