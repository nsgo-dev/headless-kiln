package scene

import (
	"fmt"
	"math"
	"slices"
	"strings"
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

// MeshEdgeCurvePaths selects edges of every visible object in s and chains them into paths, the Convert Mesh to Curve step before sweeping.
func MeshEdgeCurvePaths(s *Scene, opts MeshCurveOptions) (MeshCurveReport, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Edges))
	if mode == "" {
		mode = MeshCurveEdgesBoundary
	}
	if mode != MeshCurveEdgesBoundary && mode != MeshCurveEdgesSharp {
		return MeshCurveReport{}, fmt.Errorf("scene: unsupported mesh curve edges %q (want boundary or sharp)", opts.Edges)
	}
	angle := opts.SharpAngleDeg
	if math.IsNaN(angle) || angle < 0 || angle > 180 {
		return MeshCurveReport{}, fmt.Errorf("scene: sharp angle must be in [0, 180], got %v", angle)
	}
	rep := MeshCurveReport{Edges: mode, Paths: []MeshCurvePath{}}
	for _, wm := range WorldMeshes(s) {
		edges := selectMeshCurveEdges(wm, mode, angle)
		rep.Selected += len(edges)
		chains, junctions := chainMeshEdges(len(wm.Verts), edges)
		rep.Junctions += junctions
		for _, c := range chains {
			p := MeshCurvePath{Object: wm.Object, Closed: c.closed, Vertices: len(c.verts)}
			for _, v := range c.verts {
				p.Points = append(p.Points, wm.Verts[v])
			}
			for i := 1; i < len(p.Points); i++ {
				p.ArcLength += cVecDist(p.Points[i-1], p.Points[i])
			}
			if p.Closed {
				p.ArcLength += cVecDist(p.Points[len(p.Points)-1], p.Points[0])
				rep.Closed++
			} else {
				rep.Open++
			}
			p.ArcLength = round6(p.ArcLength)
			rep.Paths = append(rep.Paths, p)
		}
	}
	return rep, nil
}

// selectMeshCurveEdges returns the selected undirected edges of wm, each as (low, high) vertex indices, sorted.
func selectMeshCurveEdges(wm WorldMesh, mode string, sharpDeg float64) [][2]int32 {
	faces := make(map[[2]int32][]int, len(wm.Tris)*3/2)
	for ti, t := range wm.Tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if a > b {
				a, b = b, a
			}
			faces[[2]int32{a, b}] = append(faces[[2]int32{a, b}], ti)
		}
	}
	cosLimit := math.Cos(sharpDeg * math.Pi / 180)
	var out [][2]int32
	for e, fs := range faces {
		switch {
		case len(fs) == 1:
			out = append(out, e)
		case mode == MeshCurveEdgesSharp && len(fs) > 2:
			out = append(out, e)
		case mode == MeshCurveEdgesSharp && len(fs) == 2:
			n0, ok0 := meshCurveFaceNormal(wm, fs[0])
			n1, ok1 := meshCurveFaceNormal(wm, fs[1])
			// A small epsilon keeps an exact right angle selected at -from-mesh-angle 90.
			if ok0 && ok1 && cVecDot(n0, n1) <= cosLimit+1e-9 {
				out = append(out, e)
			}
		}
	}
	slices.SortFunc(out, func(a, b [2]int32) int {
		if a[0] != b[0] {
			return int(a[0] - b[0])
		}
		return int(a[1] - b[1])
	})
	return out
}

func meshCurveFaceNormal(wm WorldMesh, ti int) ([3]float64, bool) {
	t := wm.Tris[ti]
	a, b, c := wm.Verts[t[0]], wm.Verts[t[1]], wm.Verts[t[2]]
	u := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	v := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	n := [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
	l := math.Sqrt(cVecDot(n, n))
	if l < 1e-12 {
		return n, false
	}
	return [3]float64{n[0] / l, n[1] / l, n[2] / l}, true
}

type meshEdgeChain struct {
	verts  []int32
	closed bool
}

// chainMeshEdges walks sorted edges into chains: every vertex whose selected-edge degree is not two ends the chains through it, and the cycles left over close on their lowest vertex, heading to its lower neighbour. It also returns the number of junctions, vertices of degree three or more.
func chainMeshEdges(nVerts int, edges [][2]int32) ([]meshEdgeChain, int) {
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
		c := meshEdgeChain{verts: []int32{start}}
		cur, l := start, first
		for {
			used[l.edge] = true
			cur = l.to
			if cur == start {
				c.closed = true
				return c
			}
			c.verts = append(c.verts, cur)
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

// BuildCurvesFromMeshPaths sweeps spec along every path into one scene, one object per path named <spec.Name>_path<N>, with V running along each path's own arc length. The spec's points and closed flag come from each path.
func BuildCurvesFromMeshPaths(spec CurveMeshSpec, paths []MeshCurvePath) (*Scene, CurveMeshStats, error) {
	if len(paths) == 0 {
		return nil, CurveMeshStats{}, fmt.Errorf("scene: no mesh edges to convert into curves")
	}
	if spec.Name == "" {
		spec.Name = "curve"
	}
	var out *Scene
	var total CurveMeshStats
	for i, p := range MeshCurvePathSpecs(spec, paths) {
		sc, st, err := BuildCurveMesh(p)
		if err != nil {
			return nil, CurveMeshStats{}, fmt.Errorf("scene: mesh curve path %d: %w", i, err)
		}
		total.ControlPoints += st.ControlPoints
		total.SamplePoints += st.SamplePoints
		total.ArcLength += st.ArcLength
		total.Vertices += st.Vertices
		total.Triangles += st.Triangles
		total.Caps = total.Caps || st.Caps
		if i == 0 {
			out = sc
			total.Spline, total.Profile = st.Spline, st.Profile
			total.Closed, total.HasTangents, total.HasVertexColors = st.Closed, st.HasTangents, st.HasVertexColors
			continue
		}
		total.Closed = total.Closed && st.Closed
		total.HasTangents = total.HasTangents && st.HasTangents
		d := sc.Built.Drawables[0]
		if err := out.Built.Layers["main"].AddChild(d.Node); err != nil {
			return nil, CurveMeshStats{}, err
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = uint32(len(out.Built.Drawables) + 1)
		}
		out.Built.Drawables = append(out.Built.Drawables, d)
		out.Built.Objects[d.Object] = d.Node
		out.Built.Meshes = len(out.Built.Drawables)
	}
	total.ArcLength = round6(total.ArcLength)
	out.Path = spec.Name + ".curve.glb"
	out.MaterialNames = map[uint32]string{1: spec.Name + "_mat"}
	return out, total, nil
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
			s.Points[j] = CurveControlPoint{Pos: [3]float64{round6(pt[0]), round6(pt[1]), round6(pt[2])}}
		}
		out[i] = s
	}
	return out
}
