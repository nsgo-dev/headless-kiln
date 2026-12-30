// Package subdiv subdivides a polygon mesh with Catmull-Clark subdivision as OpenSubdiv does, with the semi-sharp creases, boundary and face-varying interpolation options and limit surface of its Catmull-Clark scheme, and lays the result out in the order Blender's Subdivision Surface modifier gives its vertices, edges and faces; Grids gives the limit surface's tangents in the corner grids Blender's Multiresolution modifier keeps its displacement in.
//
// The refinement rules follow OpenSubdiv's source, which LICENSE credits; the order was derived from the meshes Blender evaluates. The limit surface is exact at every vertex when the subdivision levels are at most the isolation level OpenSubdiv's patches are built at; deeper levels take the exact limit surface between those vertices where OpenSubdiv evaluates approximating Gregory patches around irregular vertices.
package subdiv

import (
	"errors"
	"math"
	"slices"
)

// Infinite is the sharpness of an infinitely sharp edge or vertex, OpenSubdiv's SHARPNESS_INFINITE; any sharpness at or above it never decays.
const Infinite = 10.0

// Mesh is the mesh to subdivide.
type Mesh struct {
	NumVerts int
	// FaceOffsets holds the first corner of each face and, last, the corner count; CornerVerts is each corner's vertex.
	FaceOffsets, CornerVerts []int32
	// Edges are the mesh's edges, in the order the subdivided edges follow, loose ones among them; any edge of a face they lack is added after them.
	Edges [][2]int32
	// EdgeSharpness and VertexSharpness, when set, hold each edge's and vertex's sharpness; edges on a boundary, and loose ones, are infinitely sharp regardless.
	EdgeSharpness, VertexSharpness []float64
}

// Options are the subdivision settings.
type Options struct {
	// Levels is how many times to subdivide.
	Levels int
	// Limit places the vertices on the limit surface, which OpenSubdiv builds its patches for at the isolation level Quality.
	Limit   bool
	Quality int
	// Bilinear subdivides without smoothing, faces into quads at their centroids and edges at their midpoints.
	Bilinear bool
	// SharpCorners makes a boundary vertex with a single face an infinitely sharp corner (OpenSubdiv's VTX_BOUNDARY_EDGE_AND_CORNER) rather than a smooth one.
	SharpCorners bool
	// PinBoundaries keeps the vertices of boundary and non-manifold edges where they are.
	PinBoundaries bool
}

// Sharpness is the sharpness of an edge or vertex of crease c from 0 to 1 as Blender gives it to OpenSubdiv: 10c², infinite at full crease.
func Sharpness(c float64) float64 {
	return Infinite * c * c
}

// FVarMode is how face-varying data, such as UV maps, is interpolated, by OpenSubdiv's names for its face-varying linear interpolation options.
type FVarMode int

const (
	// FVarSmooth smooths everywhere, boundaries included (FVAR_LINEAR_NONE).
	FVarSmooth FVarMode = iota
	// FVarCorners keeps the corners of face-varying regions sharp (FVAR_LINEAR_CORNERS_ONLY).
	FVarCorners
	// FVarCornersJunctions also keeps the junctions of three or more regions sharp (FVAR_LINEAR_CORNERS_PLUS1).
	FVarCornersJunctions
	// FVarCornersJunctionsConcave also keeps the concave corners of regions sharp (FVAR_LINEAR_CORNERS_PLUS2).
	FVarCornersJunctionsConcave
	// FVarBoundaries interpolates the boundaries of regions linearly and smooths inside them (FVAR_LINEAR_BOUNDARIES).
	FVarBoundaries
	// FVarLinear interpolates linearly everywhere (FVAR_LINEAR_ALL).
	FVarLinear
)

// Surface is a subdivided mesh: its topology, in Blender's order, and the means to carry data onto it.
type Surface struct {
	NumVerts int
	// Edges are the subdivided edges and EdgeSource the mesh edge each lies along, -1 for one inside a face.
	Edges      [][2]int32
	EdgeSource []int32
	// FaceOffsets and CornerVerts are the subdivided faces, all quads, and FaceSource the mesh face each lies in.
	FaceOffsets, CornerVerts []int32
	FaceSource               []int32

	opts   Options
	levels []*level
	// vertOut is the subdivided vertex each vertex of the last level is, -1 for one between them; cornerOut is the face and corner of the last level each subdivided corner is.
	vertOut   []int32
	cornerOut [][2]int32
	// sharpSteps is how many levels the isolation level lies below the last one refined, which the corners OpenSubdiv keeps are refined further by.
	sharpSteps int
	// gridVert is the subdivided vertex at point x, y of corner k's grid of base face f (see GridPoint).
	gridVert func(f int, k, x, y int32) int32
}

// Subdivide subdivides m.
func Subdivide(m Mesh, o Options) (*Surface, error) {
	if o.Levels < 1 || o.Levels > 10 {
		return nil, errors.New("subdivision levels must be from 1 to 10")
	}
	base, err := baseLevel(m, o)
	if err != nil {
		return nil, err
	}
	s := &Surface{opts: o, levels: []*level{base}}
	depth := o.Levels
	if o.Limit && !o.Bilinear && o.Quality > o.Levels {
		// Below the deepest finite sharpness OpenSubdiv's patch corners are exact limit points, which do not move with more refinement, but for the sharp corners, which refining the crease rule moves.
		deepest := 0.0
		for _, x := range [][]float64{base.es, base.vs} {
			for _, sh := range x {
				if sh < Infinite {
					deepest = math.Max(deepest, sh)
				}
			}
		}
		depth = max(o.Levels, min(o.Quality, int(math.Ceil(deepest))))
		s.sharpSteps = o.Quality - depth
	}
	for len(s.levels) <= depth {
		s.levels = append(s.levels, s.levels[len(s.levels)-1].child())
	}
	s.layout(base, depth)
	return s, nil
}

// baseLevel builds the mesh's level 0, adding the face edges m.Edges lacks and sharpening boundaries.
func baseLevel(m Mesh, o Options) (*level, error) {
	l := &level{nv: m.NumVerts, fo: m.FaceOffsets, fv: m.CornerVerts}
	if len(l.fo) == 0 {
		l.fo = []int32{0}
	}
	index := newEdgeTable(max(len(m.Edges), len(m.CornerVerts)/2))
	for _, e := range m.Edges {
		if e[0] < 0 || e[1] < 0 || int(e[0]) >= m.NumVerts || int(e[1]) >= m.NumVerts {
			return nil, errors.New("an edge names a vertex the mesh lacks")
		}
		index.add(e[0], e[1], int32(len(l.ev)))
		l.ev = append(l.ev, e)
	}
	l.fe = make([]int32, len(l.fv))
	for f := range l.numFaces() {
		first, n := l.fo[f], l.fo[f+1]-l.fo[f]
		if n < 3 {
			return nil, errors.New("a face has fewer than three corners")
		}
		for k := range n {
			a, b := l.fv[first+k], l.fv[first+(k+1)%n]
			if a < 0 || b < 0 || int(a) >= m.NumVerts || int(b) >= m.NumVerts {
				return nil, errors.New("a face names a vertex the mesh lacks")
			}
			e, ok := index.add(a, b, int32(len(l.ev)))
			if !ok {
				l.ev = append(l.ev, [2]int32{a, b})
			}
			l.fe[first+k] = e
		}
	}
	l.adjacency()
	l.es = make([]float64, len(l.ev))
	for e := range l.ev {
		if e < len(m.EdgeSharpness) {
			l.es[e] = m.EdgeSharpness[e]
		}
		if !o.Bilinear && len(l.edgeFaces(e)) != 2 {
			l.es[e] = Infinite
		}
	}
	l.vs = make([]float64, l.nv)
	copy(l.vs, m.VertexSharpness)
	for v := range l.nv {
		if o.SharpCorners && len(l.vertFaces(v)) == 1 && len(l.vertEdges(v)) == 2 {
			l.vs[v] = Infinite
		}
	}
	if o.PinBoundaries {
		for e, p := range l.ev {
			if len(l.edgeFaces(e)) != 2 {
				l.vs[p[0]], l.vs[p[1]] = Infinite, Infinite
			}
		}
	}
	l.edgeBase = make([]int32, len(l.ev))
	l.edgeK = make([][2]int32, len(l.ev))
	for e := range l.ev {
		l.edgeBase[e], l.edgeK[e] = int32(e), [2]int32{0, 1}
	}
	return l, nil
}

// Positions subdivides per-vertex positions, smoothing them by the subdivision rules (or bilinearly), onto the limit surface when asked.
func (s *Surface) Positions(p [][3]float64) [][3]float64 {
	in := make([]float64, 3*len(p))
	for i, x := range p {
		copy(in[3*i:], x[:])
	}
	out := s.refine(s.levels, in, 3, !s.opts.Bilinear, s.opts.Limit && !s.opts.Bilinear, Ptex{})
	res := make([][3]float64, s.NumVerts)
	for i := range res {
		copy(res[i][:], out[3*i:])
	}
	return res
}

// Varying subdivides per-vertex data of dim components bilinearly, as Blender carries vertex groups, colours and other point attributes.
func (s *Surface) Varying(in []float64, dim int) []float64 {
	return s.refine(s.levels, in, dim, false, false, Ptex{})
}

// Ptex holds what Blender does to the values at the first level's corners of the quads it splits a face of other than four corners into, which it stores in the attribute's own type, such as an integer, before the levels below interpolate them: Edge is applied to each edge point of an edge with faces around it none of which is a quad, and Face to the face point of each face that is not a quad. Either may be nil.
type Ptex struct {
	Edge, Face func([]float64)
}

// VaryingPtex is Varying applying ptex.
func (s *Surface) VaryingPtex(in []float64, dim int, ptex Ptex) []float64 {
	return s.refine(s.levels, in, dim, false, false, ptex)
}

// refine carries per-vertex data down levels and returns it at the subdivided vertices, applying ptex to the first level.
func (s *Surface) refine(levels []*level, data []float64, dim int, smoothRules, limit bool, ptex Ptex) []float64 {
	for i, l := range levels[:len(levels)-1] {
		if smoothRules {
			data = l.vertex(levels[i+1], data, dim)
		} else {
			data = l.varying(levels[i+1], data, dim)
		}
		if i == 0 {
			l.ptexCorners(data, dim, ptex)
		}
	}
	last := levels[len(levels)-1]
	if smoothRules {
		data = s.limit(last, data, dim, limit)
	}
	out := make([]float64, s.NumVerts*dim)
	for v, o := range s.vertOut {
		if o >= 0 {
			copy(out[int(o)*dim:int(o+1)*dim], data[v*dim:(v+1)*dim])
		}
	}
	return out
}

// FaceVarying subdivides per-corner data of dim components, such as a UV map, by mode: corners of a vertex holding equal values form one region (data of two components is taken for a UV map, whose faces wound one way round in it and those wound the other never share a region, as Blender has them), the edges between different values are its boundaries, and each region subdivides as a mesh of its own, onto the limit surface when the surface is. It returns the data at each subdivided corner.
func (s *Surface) FaceVarying(in []float64, dim int, mode FVarMode) []float64 {
	return s.faceVarying(in, dim, mode, Ptex{})
}

// faceVarying is FaceVarying applying ptex to the first level.
func (s *Surface) faceVarying(in []float64, dim int, mode FVarMode, ptex Ptex) []float64 {
	levels, data := s.fvarLevels(in, dim, mode)
	smoothRules := mode != FVarLinear && !s.opts.Bilinear
	for i, l := range levels[:len(levels)-1] {
		if smoothRules {
			data = l.vertex(levels[i+1], data, dim)
		} else {
			data = l.varying(levels[i+1], data, dim)
		}
		if i == 0 {
			l.ptexCorners(data, dim, ptex)
		}
	}
	last := levels[len(levels)-1]
	if smoothRules && s.opts.Limit {
		data = s.limit(last, data, dim, true)
	}
	out := make([]float64, len(s.cornerOut)*dim)
	for c, fc := range s.cornerOut {
		v := last.fv[last.fo[fc[0]]+fc[1]]
		copy(out[c*dim:(c+1)*dim], data[int(v)*dim:int(v+1)*dim])
	}
	return out
}

// Corner subdivides per-corner data of dim components bilinearly within each face, as Blender carries colours and other corner attributes.
func (s *Surface) Corner(in []float64, dim int) []float64 {
	return s.FaceVarying(in, dim, FVarLinear)
}

// CornerPtex is Corner applying ptex.
func (s *Surface) CornerPtex(in []float64, dim int, ptex Ptex) []float64 {
	return s.faceVarying(in, dim, FVarLinear, ptex)
}

// ptexCorners applies ptex to the values, in data on l's child, of the edge points and face points it names.
func (l *level) ptexCorners(data []float64, dim int, ptex Ptex) {
	at := func(f func([]float64), v int) {
		if f != nil {
			f(data[v*dim : (v+1)*dim])
		}
	}
	ne := len(l.ev)
	for e := range ne {
		if fs := l.edgeFaces(e); len(fs) > 0 && !slices.ContainsFunc(fs, func(f int32) bool { return l.fo[f+1]-l.fo[f] == 4 }) {
			at(ptex.Edge, l.nv+e)
		}
	}
	for f := range l.numFaces() {
		if l.fo[f+1]-l.fo[f] != 4 {
			at(ptex.Face, l.nv+ne+f)
		}
	}
}

// limit moves data on the last level l to the limit surface (only the vertices without faces when facesToo is false), refining the sharp corners OpenSubdiv keeps down to the isolation level.
func (s *Surface) limit(l *level, data []float64, dim int, facesToo bool) []float64 {
	out := l.limit(data, dim, facesToo)
	if facesToo && s.sharpSteps > 0 {
		corners := l.sharpCorners()
		creaseCorners(data, dim, corners, s.sharpSteps)
		for _, c := range corners {
			copy(out[int(c[0])*dim:int(c[0]+1)*dim], data[int(c[0])*dim:int(c[0]+1)*dim])
		}
	}
	return out
}

// Spread carries per-vertex flags of dim components (0 or 1) onto the subdivided vertices as Blender carries vertex group membership: a vertex keeps its own, an edge point takes those of its edge's ends and of the vertices of the faces around it, and a face point those of its face's vertices.
func (s *Surface) Spread(in []float64, dim int) []float64 {
	data := in
	for i, l := range s.levels[:len(s.levels)-1] {
		data = l.spread(s.levels[i+1], data, dim)
	}
	out := make([]float64, s.NumVerts*dim)
	for v, o := range s.vertOut {
		if o >= 0 {
			copy(out[int(o)*dim:int(o+1)*dim], data[v*dim:(v+1)*dim])
		}
	}
	return out
}
