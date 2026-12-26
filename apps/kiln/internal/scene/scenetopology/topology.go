package scenetopology

import (
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// TopologyInfo holds watertightness, manifoldness and geometric printability metrics for one object's visible world-space mesh.
type TopologyInfo struct {
	Triangles        int `json:"triangles"`
	UniqueVertices   int `json:"uniqueVertices"`
	Edges            int `json:"edges"`
	BoundaryEdges    int `json:"boundaryEdges"`
	NonManifoldEdges int `json:"nonManifoldEdges"`
	// InconsistentEdges counts the edges two triangles run along in the same direction, so their faces turn opposite ways, and DuplicateTriangles the triangles whose three vertices an earlier triangle has too.
	InconsistentEdges  int     `json:"inconsistentEdges,omitempty"`
	DuplicateTriangles int     `json:"duplicateTriangles,omitempty"`
	SurfaceArea        float64 `json:"surfaceArea"`
	Volume             float64 `json:"volume"`
	Watertight         bool    `json:"watertight"`
	InvertedWinding    bool    `json:"invertedWinding"`
	// Shells is the number of connected pieces of the mesh, over vertices welded by position, and ShellList those pieces sorted by triangle count, largest first (ties in the order of their first vertex), so a watertight mesh of several shells shows which piece is the body and which the stray fragments.
	Shells    int             `json:"shells"`
	ShellList []TopologyShell `json:"shellList,omitempty"`
	// GameTopology holds quad-pairing, pole, sliver and GPU post-transform vertex cache (ACMR) health metrics.
	GameTopology *scenecore2.GameTopologyInfo `json:"gameTopology,omitempty"`
}

// TopologyShell is one connected piece of an object's mesh: its triangles, world bounds and the mean of its welded vertices.
type TopologyShell struct {
	Triangles int            `json:"triangles"`
	Bounds    scenecore4.Box `json:"bounds"`
	Centroid  scenecore2.Vec `json:"centroid"`
}

// sig6Topo rounds an area or volume to 6 significant digits, so a millimetre part's square and cubic metres keep their precision.
func Sig6Topo(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	if r == 0 {
		return 0
	}
	return r
}

// weldShell is one connected piece of a welded mesh: its triangle count, lowest vertex index, vertex count, bounds and the sum of its vertices.
type weldShell struct {
	Tris, minV, verts int        `json:"-" yaml:"-" xml:"-"`
	Lo, Hi, sum       [3]float64 `json:"-" yaml:"-" xml:"-"`
}

// centroid is the mean of the shell's vertices.
func (s *weldShell) Centroid() [3]float64 {
	n := float64(max(s.verts, 1))
	return [3]float64{s.sum[0] / n, s.sum[1] / n, s.sum[2] / n}
}

// size is the longest side of the shell's bounds.
func (s *weldShell) InternalSize() float64 {
	return math.Max(s.Hi[0]-s.Lo[0], math.Max(s.Hi[1]-s.Lo[1], s.Hi[2]-s.Lo[2]))
}

func (s *weldShell) Info() TopologyShell {
	c := s.Centroid()
	r := func(v [3]float64) scenecore2.Vec {
		return scenecore2.Vec{scenecore3.Round4Topo(v[0]), scenecore3.Round4Topo(v[1]), scenecore3.Round4Topo(v[2])}
	}
	return TopologyShell{Triangles: s.Tris, Bounds: scenecore4.Box{Min: r(s.Lo), Max: r(s.Hi)}, Centroid: r(c)}
}

// weldShells splits the triangles tris over the welded vertices pos into connected shells with a union-find, sorted by triangle count descending and then by lowest vertex index, so the order is the same on every run; shellOf gives each triangle's index into that order. A vertex no triangle uses belongs to no shell.
func WeldShells(pos [][3]float64, tris [][3]int32) (shells []weldShell, shellOf []int) {
	parent := make([]int32, len(pos))
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(v int32) int32 {
		for parent[v] != v {
			parent[v] = parent[parent[v]]
			v = parent[v]
		}
		return v
	}
	union := func(a, b int32) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		// The lower index becomes the root, so a root is its shell's lowest vertex.
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}
	for _, t := range tris {
		union(t[0], t[1])
		union(t[1], t[2])
	}
	byRoot := map[int32]int{}
	shellOf = make([]int, len(tris))
	for ti, t := range tris {
		r := find(t[0])
		k, ok := byRoot[r]
		if !ok {
			k = len(shells)
			byRoot[r] = k
			shells = append(shells, weldShell{minV: int(r), Lo: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, Hi: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}})
		}
		shells[k].Tris++
		shellOf[ti] = k
	}
	for v := range pos {
		k, ok := byRoot[find(int32(v))]
		if !ok {
			continue
		}
		s := &shells[k]
		s.verts++
		for c := range 3 {
			s.Lo[c] = math.Min(s.Lo[c], pos[v][c])
			s.Hi[c] = math.Max(s.Hi[c], pos[v][c])
			s.sum[c] += pos[v][c]
		}
	}
	order := make([]int, len(shells))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if shells[a].Tris != shells[b].Tris {
			return shells[b].Tris - shells[a].Tris
		}
		return shells[a].minV - shells[b].minV
	})
	rank := make([]int, len(shells))
	sorted := make([]weldShell, len(shells))
	for r, k := range order {
		rank[k] = r
		sorted[r] = shells[k]
	}
	for ti := range shellOf {
		shellOf[ti] = rank[shellOf[ti]]
	}
	return sorted, shellOf
}
