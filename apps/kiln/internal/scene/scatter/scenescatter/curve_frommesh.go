package scenescatter

import (
	"fmt"
	"slices"
)

// Mesh edge selections that ConvertMeshEdgesToCurves chains into curves.
const (
	MeshCurveEdgesBoundary = "boundary"
	MeshCurveEdgesSharp    = "sharp"
)

// DefaultMeshCurveSharpAngle is the dihedral angle, in degrees, at or above which -from-mesh-edges sharp keeps an edge, matching Blender's Select Sharp Edges default.
const DefaultMeshCurveSharpAngle = 30.0

// MeshCurveOptions picks which welded world-space mesh edges become curves.
type MeshCurveOptions struct {
	// Edges is boundary (edges of exactly one triangle, the open rims of a surface) or sharp (boundary and non-manifold edges plus edges whose faces meet at SharpAngleDeg or more).
	Edges         string
	SharpAngleDeg float64
}

// MeshCurvePath is one chain of connected mesh edges: open between endpoints or junctions of more than two selected edges, closed when it returns to where it started.
type MeshCurvePath struct {
	Object    string       `json:"object"`
	Points    [][3]float64 `json:"-"`
	Vertices  int          `json:"vertices"`
	Closed    bool         `json:"closed"`
	ArcLength float64      `json:"arcLength"`
}

// MeshCurveReport summarizes the edge chaining of ConvertMeshEdgesToCurves.
type MeshCurveReport struct {
	Edges     string          `json:"edges"`
	Selected  int             `json:"selectedEdges"`
	Junctions int             `json:"junctions"`
	Open      int             `json:"openPaths"`
	Closed    int             `json:"closedPaths"`
	Paths     []MeshCurvePath `json:"paths"`
}

type meshEdgeChain struct {
	Verts  []int32 `json:"-" yaml:"-" xml:"-"`
	Closed bool
}

// chainMeshEdges walks sorted edges into chains: every vertex whose selected-edge degree is not two ends the chains through it, and the cycles left over close on their lowest vertex, heading to its lower neighbour. It also returns the number of junctions, vertices of degree three or more.
func ChainMeshEdges(nVerts int, edges [][2]int32) ([]meshEdgeChain, int) {
	type link struct {
		to   int32
		edge int
	}
	adj := make([][]link, nVerts)
	for i, e := range edges {
		adj[e[0]] = append(adj[e[0]], link{e[1], i})
		adj[e[1]] = append(adj[e[1]], link{e[0], i})
	}
	for v := range adj {
		slices.SortFunc(adj[v], func(a, b link) int { return int(a.to - b.to) })
	}
	used := make([]bool, len(edges))
	walk := func(start int32, first link) meshEdgeChain {
		c := meshEdgeChain{Verts: []int32{start}}
		cur, l := start, first
		for {
			used[l.edge] = true
			cur = l.to
			if cur == start {
				c.Closed = true
				return c
			}
			c.Verts = append(c.Verts, cur)
			if len(adj[cur]) != 2 {
				return c
			}
			next := adj[cur][0]
			if used[next.edge] {
				next = adj[cur][1]
			}
			if used[next.edge] {
				return c
			}
			l = next
		}
	}
	var chains []meshEdgeChain
	junctions := 0
	for v := range adj {
		if len(adj[v]) >= 3 {
			junctions++
		}
		if len(adj[v]) == 0 || len(adj[v]) == 2 {
			continue
		}
		for _, l := range adj[v] {
			if !used[l.edge] {
				chains = append(chains, walk(int32(v), l))
			}
		}
	}
	for v := range adj {
		if len(adj[v]) == 2 && !used[adj[v][0].edge] {
			chains = append(chains, walk(int32(v), adj[v][0]))
		}
	}
	return chains, junctions
}

// MeshCurvePathSpecs returns spec once per path with that path's points and closure, the curve YAML documents kiln curve reads back.
func MeshCurvePathSpecs(spec CurveMeshSpec, paths []MeshCurvePath) []CurveMeshSpec {
	out := make([]CurveMeshSpec, len(paths))
	for i, p := range paths {
		s := spec
		s.Name = fmt.Sprintf("%s_path%d", spec.Name, i)
		s.Closed = p.Closed
		s.Points = make([]CurveControlPoint, len(p.Points))
		for j, pt := range p.Points {
			s.Points[j] = CurveControlPoint{Pos: [3]float64{Round6(pt[0]), Round6(pt[1]), Round6(pt[2])}}
		}
		out[i] = s
	}
	return out
}
