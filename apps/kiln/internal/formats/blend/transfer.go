package blend

// The Data Transfer modifier. This file was written from the Blender manual (Modeling > Modifiers > Edit > Data Transfer) and from the weights, edges, faces and corners Blender's Python API reports for meshes evaluated with each setting, fitted numerically, without reference to Blender's source code.

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// The Data Transfer modifier's stored settings.
const (
	transferObjectSpace = 1
	transferMaxDistance = 2
	transferInvertGroup = 4
	transferVerts       = 1 << 28
	transferEdges       = 1 << 29
	transferCorners     = 1 << 30
	transferFaces       = 1 << 31

	transferGroupWeights     = 1
	transferVertexColors     = 1<<16 | 1<<27
	transferVertexBevel      = 1 << 3
	transferSharpEdges       = 1 << 8
	transferSeams            = 1 << 9
	transferEdgeCreases      = 1 << 10
	transferEdgeBevelWeights = 1 << 11
	transferCustomNormals    = 1 << 17
	transferUV               = 1 << 24
	transferSmooth           = 1 << 25
	transferCornerColors     = 3 << 28

	transferTopology             = 0xF000000
	transferNearestVertex        = 0x1000110
	transferEdgeNearestVertex    = 0x1000120
	transferEdgeInterpolated     = 0x1000520
	transferFaceNearestVertex    = 0x1000180
	transferFaceInterpolated     = 0x1000580
	transferVertexProjected      = 0x1000680
	transferEdgeNearestVertices  = 0x2000110
	transferNearestEdge          = 0x2000120
	transferEdgeNearestFace      = 0x2000180
	transferCornerNormal         = 0x4000950
	transferCornerFaceNormal     = 0x4000990
	transferNearestFaceCorner    = 0x4000180
	transferCornerInterpolated   = 0x4000580
	transferCornerProjected      = 0x4000680
	transferNearestFace          = 0x8000180
	transferFaceBestNormal       = 0x8000880
	transferFaceProjected        = 0x8000680
	transferMixReplace           = 0
	transferMixAbove             = 1
	transferMixBelow             = 2
	transferMixMix               = 16
	transferMixAdd               = 17
	transferMixSub               = 18
	transferMixMul               = 19
	transferLayersAll            = -2
	transferLayersByName         = -2
	transferLayersByIndex        = -3
	transferLayerGroups          = 0
	transferLayerCornerColors    = 2
	transferLayerUV              = 3
	transferLayerVertexColors    = 4
	transferNormalMatchTolerance = 1e-6
	// transferCoincident is the weight a corner lying on a UV island gives it, so large that, summed in single precision as Blender's choices show, the other corners' weights no longer count.
	transferCoincident = 1e18
	anyIsland          = -1
)

// sample is a source element and its share of a value mapped from the source.
type sample struct {
	i int32
	w float64
}

// transferSource is the source mesh placed in the object's space, with what the mappings search it by.
type transferSource struct {
	m             *Mesh
	pos           [][3]float64
	tris          [][3]int32
	triFace       []int32
	edges         [][2]int32
	cornerNormals [][3]float64
	vertCorners   [][]int32
	cornerFace    []int32
	faceNormals   [][3]float64
	faceCentres   [][3]float64
	// The UV islands, once split: each face's island, and each island's triangles and vertices; allTris and allVerts list every triangle and vertex.
	faceIsland        []int32
	islandTris        [][]int32
	islandVerts       [][]int32
	allTris, allVerts []int32
}

func newTransferSource(sm *Mesh, xf Mat4) *transferSource {
	moved := *sm
	moved.Positions = make([][3]float32, len(sm.Positions))
	s := &transferSource{m: &moved, pos: make([][3]float64, len(sm.Positions))}
	for i := range sm.Positions {
		s.pos[i] = xf.Point(sm.pos(int32(i)))
		moved.Positions[i] = [3]float32{float32(s.pos[i][0]), float32(s.pos[i][1]), float32(s.pos[i][2])}
	}
	if moved.CustomNormals != nil {
		moved.CustomNormals = make([][3]float32, len(sm.CustomNormals))
		nm := normalMatrix(xf)
		for c, n := range sm.CustomNormals {
			x := norm3(nm.Vector([3]float64{float64(n[0]), float64(n[1]), float64(n[2])}))
			moved.CustomNormals[c] = [3]float32{float32(x[0]), float32(x[1]), float32(x[2])}
		}
	}
	for f := range moved.Faces() {
		for _, t := range moved.Triangles(f) {
			s.tris = append(s.tris, t)
			s.triFace = append(s.triFace, int32(f))
		}
	}
	s.edges = moved.Edges
	if s.edges == nil {
		for k := range moved.corners().edges {
			s.edges = append(s.edges, k)
		}
		slices.SortFunc(s.edges, func(a, b [2]int32) int {
			if a[0] != b[0] {
				return int(a[0] - b[0])
			}
			return int(a[1] - b[1])
		})
	}
	s.vertCorners = make([][]int32, len(sm.Positions))
	for c, v := range moved.CornerVerts {
		s.vertCorners[v] = append(s.vertCorners[v], int32(c))
	}
	s.cornerFace = make([]int32, len(moved.CornerVerts))
	for f := range moved.Faces() {
		a, b := moved.Face(f)
		for c := a; c < b; c++ {
			s.cornerFace[c] = int32(f)
		}
	}
	s.allTris = make([]int32, len(s.tris))
	for i := range s.allTris {
		s.allTris[i] = int32(i)
	}
	s.allVerts = make([]int32, len(s.pos))
	for i := range s.allVerts {
		s.allVerts[i] = int32(i)
	}
	return s
}

// splitIslands splits the source into the UV islands Blender maps corners within: the sets of faces joined across edges that are not seams, so a loose part is an island of its own, numbered in the order of their lowest face, and lists each island's triangles and vertices.
func (s *transferSource) splitIslands() {
	m := s.m
	seams := map[[2]int32]bool{}
	for e, ev := range m.Edges {
		if e < len(m.Seams) && m.Seams[e] {
			seams[edgeKey(ev[0], ev[1])] = true
		}
	}
	parent := make([]int32, m.Faces())
	for f := range parent {
		parent[f] = int32(f)
	}
	var root func(f int32) int32
	root = func(f int32) int32 {
		for parent[f] != f {
			parent[f] = parent[parent[f]]
			f = parent[f]
		}
		return f
	}
	for k, cs := range m.corners().edges {
		if seams[k] {
			continue
		}
		for _, c := range cs[1:] {
			a, b := root(s.cornerFace[cs[0]]), root(s.cornerFace[c])
			parent[max(a, b)] = min(a, b)
		}
	}
	s.faceIsland = make([]int32, len(parent))
	number := map[int32]int32{}
	for f := range parent {
		r := root(int32(f))
		i, ok := number[r]
		if !ok {
			i = int32(len(number))
			number[r] = i
		}
		s.faceIsland[f] = i
	}
	s.islandTris = make([][]int32, len(number))
	for i, f := range s.triFace {
		isl := s.faceIsland[f]
		s.islandTris[isl] = append(s.islandTris[isl], int32(i))
	}
	s.islandVerts = make([][]int32, len(number))
	for v, cs := range s.vertCorners {
		var seen []int32
		for _, c := range cs {
			if isl := s.faceIsland[s.cornerFace[c]]; !slices.Contains(seen, isl) {
				seen = append(seen, isl)
				s.islandVerts[isl] = append(s.islandVerts[isl], int32(v))
			}
		}
	}
}

// trisIn lists the source triangles in island isl, or every one for anyIsland.
func (s *transferSource) trisIn(isl int32) []int32 {
	if isl == anyIsland {
		return s.allTris
	}
	return s.islandTris[isl]
}

// vertsIn lists the source vertices of island isl's faces, or every vertex for anyIsland.
func (s *transferSource) vertsIn(isl int32) []int32 {
	if isl == anyIsland {
		return s.allVerts
	}
	return s.islandVerts[isl]
}

// inIsland reports whether source corner c's face lies in island isl.
func (s *transferSource) inIsland(c, isl int32) bool {
	return isl == anyIsland || s.faceIsland[s.cornerFace[c]] == isl
}

// normalMatrix is the inverse transpose of a transform's 3x3 part, which carries normals.
func normalMatrix(m Mat4) Mat4 {
	inv, ok := m.Inverse()
	if !ok {
		return m
	}
	var t Mat4
	for i := range 3 {
		for j := range 3 {
			t[j*4+i] = inv[i*4+j]
		}
	}
	t[15] = 1
	return t
}

// corner normals of the source, computed on first use.
func (s *transferSource) cornerNormal(c int32) [3]float64 {
	if s.cornerNormals == nil {
		ns := s.m.CornerNormals(s.m.version)
		s.cornerNormals = make([][3]float64, len(ns))
		for i, n := range ns {
			s.cornerNormals[i] = [3]float64{float64(n[0]), float64(n[1]), float64(n[2])}
		}
	}
	return s.cornerNormals[c]
}

// faceNormal is source face f's normal as the corner mapping by face normal compares it, the normals computed on first use.
func (s *transferSource) faceNormal(f int32) [3]float64 {
	if s.faceNormals == nil {
		s.faceNormals = matchingFaceNormals(s.m)
	}
	return s.faceNormals[f]
}

// faceCentre is source face f's centre, the centres computed on first use.
func (s *transferSource) faceCentre(f int32) [3]float64 {
	if s.faceCentres == nil {
		s.faceCentres = make([][3]float64, s.m.Faces())
		for i := range s.faceCentres {
			s.faceCentres[i] = faceCentre(s.m, i)
		}
	}
	return s.faceCentres[f]
}

// nearestVertex returns the source vertex of island isl nearest p and its distance.
func (s *transferSource) nearestVertex(p [3]float64, isl int32) (int32, float64) {
	best, at := math.Inf(1), int32(-1)
	for _, j := range s.vertsIn(isl) {
		if d := len3(sub3(p, s.pos[j])); d < best {
			best, at = d, j
		}
	}
	return at, best
}

// nearestEdge returns the source edge nearest p, how far along it from its first vertex the nearest point lies, and its distance.
func (s *transferSource) nearestEdge(p [3]float64) (int, float64, float64) {
	best, at, along := math.Inf(1), -1, 0.0
	for j, e := range s.edges {
		a, b := s.pos[e[0]], s.pos[e[1]]
		q := closestOnSegment(p, a, b)
		if d := len3(sub3(p, q)); d < best {
			best, at = d, j
			along = 0
			if l := len3(sub3(b, a)); l > 0 {
				along = len3(sub3(q, a)) / l
			}
		}
	}
	return at, along, best
}

// nearestFace returns the source face of island isl nearest p, the nearest point on it and its distance.
func (s *transferSource) nearestFace(p [3]float64, isl int32) (int32, [3]float64, float64) {
	best, at := math.Inf(1), int32(-1)
	var near [3]float64
	for _, i := range s.trisIn(isl) {
		t := s.tris[i]
		q := closestOnTriangle(p, s.pos[s.m.CornerVerts[t[0]]], s.pos[s.m.CornerVerts[t[1]]], s.pos[s.m.CornerVerts[t[2]]])
		if d := len3(sub3(p, q)); d < best {
			best, at, near = d, s.triFace[i], q
		}
	}
	return at, near, best
}

// rayFace returns the source face of island isl the line through p along dir meets nearest p, either way along it, the point it meets it at and how far that is from p; -1 when it meets none.
func (s *transferSource) rayFace(p, dir [3]float64, isl int32) (int32, [3]float64, float64) {
	best, at := math.Inf(1), int32(-1)
	var hit [3]float64
	for _, i := range s.trisIn(isl) {
		t := s.tris[i]
		a, b, c := s.pos[s.m.CornerVerts[t[0]]], s.pos[s.m.CornerVerts[t[1]]], s.pos[s.m.CornerVerts[t[2]]]
		e1, e2 := sub3(b, a), sub3(c, a)
		h := cross3(dir, e2)
		det := dot3(e1, h)
		if math.Abs(det) < 1e-12 {
			continue
		}
		sv := sub3(p, a)
		u := dot3(sv, h) / det
		q := cross3(sv, e1)
		v := dot3(dir, q) / det
		if u < 0 || v < 0 || u+v > 1 {
			continue
		}
		if d := math.Abs(dot3(e2, q) / det); d < best {
			best, at, hit = d, s.triFace[i], add3(p, scale3(dir, dot3(e2, q)/det))
		}
	}
	return at, hit, best
}

// faceWeights returns how a value at point q of source face f is made from the face's corners.
func (s *transferSource) faceWeights(f int32, q [3]float64) []sample {
	a, b := s.m.Face(int(f))
	ps := make([][3]float64, 0, b-a)
	for c := a; c < b; c++ {
		ps = append(ps, s.pos[s.m.CornerVerts[c]])
	}
	ws := meanValueWeights(ps, q)
	out := make([]sample, len(ws))
	for i, w := range ws {
		out[i] = sample{int32(a + i), w}
	}
	return out
}

// meanValueWeights returns the mean value coordinates of q in the polygon ps (Floater, Mean value coordinates, 2003): each corner weighted by the tangents of the half angles q makes with its edges over its distance from q, normalized; a q on a corner or an edge takes that corner or the edge's two ends.
func meanValueWeights(ps [][3]float64, q [3]float64) []float64 {
	n := len(ps)
	w := make([]float64, n)
	d := make([][3]float64, n)
	r := make([]float64, n)
	for i, p := range ps {
		d[i] = sub3(p, q)
		r[i] = len3(d[i])
		if r[i] < 1e-12 {
			w[i] = 1
			return w
		}
	}
	tan := make([]float64, n)
	for i := range n {
		j := (i + 1) % n
		ang := math.Atan2(len3(cross3(d[i], d[j])), dot3(d[i], d[j]))
		if math.Pi-ang < 1e-9 {
			w[i], w[j] = r[j]/(r[i]+r[j]), r[i]/(r[i]+r[j])
			return w
		}
		tan[i] = math.Tan(ang / 2)
	}
	var sum float64
	for i := range n {
		w[i] = (tan[(i+n-1)%n] + tan[i]) / r[i]
		sum += w[i]
	}
	for i := range w {
		w[i] /= sum
	}
	return w
}

// transferSettings is what the mappings need of the modifier.
type transferSettings struct {
	maxDistance float64
}

// within reports whether a match at distance d is close enough.
func (ts transferSettings) within(d float64) bool { return d <= ts.maxDistance }

// vertexSamples maps each of m's vertices to the source by the vertex mapping; a vertex left nil takes nothing.
func (s *transferSource) vertexSamples(m *Mesh, mode int64, ts transferSettings) ([][]sample, error) {
	out := make([][]sample, len(m.Positions))
	switch mode {
	case transferTopology:
		if len(s.pos) != len(m.Positions) {
			return nil, errors.New("topology mapping needs as many source vertices")
		}
		for i := range out {
			out[i] = []sample{{int32(i), 1}}
		}
		return out, nil
	case transferNearestVertex, transferEdgeNearestVertex, transferEdgeInterpolated, transferFaceNearestVertex, transferFaceInterpolated:
	case transferVertexProjected:
		normals := m.vertexNormals()
		for i := range out {
			if f, q, d := s.rayFace(m.pos(int32(i)), normals[i], anyIsland); f >= 0 && ts.within(d) {
				ws := s.faceWeights(f, q)
				for k := range ws {
					ws[k].i = s.m.CornerVerts[ws[k].i]
				}
				out[i] = ws
			}
		}
		return out, nil
	default:
		return nil, fmt.Errorf("vertex mapping %#x is not evaluated", mode)
	}
	for i := range out {
		p := m.pos(int32(i))
		switch mode {
		case transferNearestVertex:
			if j, d := s.nearestVertex(p, anyIsland); j >= 0 && ts.within(d) {
				out[i] = []sample{{j, 1}}
			}
		case transferEdgeNearestVertex, transferEdgeInterpolated:
			e, t, d := s.nearestEdge(p)
			if e < 0 || !ts.within(d) {
				continue
			}
			a, b := s.edges[e][0], s.edges[e][1]
			switch {
			case mode == transferEdgeInterpolated:
				out[i] = []sample{{a, 1 - t}, {b, t}}
			case len3(sub3(p, s.pos[a])) <= len3(sub3(p, s.pos[b])):
				out[i] = []sample{{a, 1}}
			default:
				out[i] = []sample{{b, 1}}
			}
		case transferFaceNearestVertex, transferFaceInterpolated:
			f, q, d := s.nearestFace(p, anyIsland)
			if f < 0 || !ts.within(d) {
				continue
			}
			ws := s.faceWeights(f, q)
			if mode == transferFaceInterpolated {
				for k := range ws {
					ws[k].i = s.m.CornerVerts[ws[k].i]
				}
				out[i] = ws
				continue
			}
			best := math.Inf(1)
			for _, w := range ws {
				v := s.m.CornerVerts[w.i]
				if dd := len3(sub3(p, s.pos[v])); dd < best {
					best, out[i] = dd, []sample{{v, 1}}
				}
			}
		}
	}
	return out, nil
}

// cornerSamples maps each of m's corners to source corners by the corner mapping. With islands, as Blender maps UV maps, each of m's faces takes all its corners from one UV island of the source: the island its corners weigh most, each corner weighing an island by the inverse of the distance to its match there (times one plus the normals' dot product for the mappings by normal), or transferCoincident when the match lies on it; a corner with no match near enough weighs nothing, and the first island wins a tie. That is what Blender's evaluated meshes show when a face straddles a seam or two loose parts: the face goes whole to one side, the switch falling exactly where these sums cross.
func (s *transferSource) cornerSamples(m *Mesh, mode int64, ts transferSettings, islands bool) ([][]sample, error) {
	out := make([][]sample, len(m.CornerVerts))
	switch mode {
	case transferTopology:
		if len(s.m.CornerVerts) != len(m.CornerVerts) {
			return nil, errors.New("topology mapping needs as many source corners")
		}
		for c := range out {
			out[c] = []sample{{int32(c), 1}}
		}
		return out, nil
	case transferCornerNormal, transferCornerFaceNormal, transferNearestFaceCorner, transferCornerInterpolated, transferCornerProjected:
	default:
		return nil, fmt.Errorf("corner mapping %#x is not evaluated", mode)
	}
	q := cornerQuery{m: m, mode: mode, ts: ts}
	switch mode {
	case transferCornerProjected:
		q.normals = m.CornerNormals(m.version)
	case transferCornerNormal, transferCornerFaceNormal:
		if mode == transferCornerNormal {
			q.normals = m.CornerNormals(m.version)
		} else {
			q.faceNormals = matchingFaceNormals(m)
		}
		q.centres = make([][3]float64, m.Faces())
		for f := range q.centres {
			q.centres[f] = faceCentre(m, f)
		}
	}
	if islands && s.faceIsland == nil {
		s.splitIslands()
	}
	choices := []int32{anyIsland}
	if islands && len(s.islandTris) > 1 {
		choices = make([]int32, len(s.islandTris))
		for i := range choices {
			choices[i] = int32(i)
		}
	}
	for f := range m.Faces() {
		a, b := m.Face(f)
		best, matches := make([][]sample, b-a), make([][]sample, b-a)
		var bestWeight float32
		bestIsland := int32(anyIsland)
		for k, isl := range choices {
			// Summed in single precision, as Blender's choices show when a corner lies on more than one island.
			var weight float32
			for c := a; c < b; c++ {
				var w float64
				matches[c-a], w = s.cornerMatch(q, f, c, isl)
				weight += float32(w)
			}
			if k == 0 || weight > bestWeight {
				best, matches = matches, best
				bestWeight, bestIsland = weight, isl
			}
		}
		if mode == transferCornerProjected {
			s.nearestForMisses(q, f, bestIsland, best)
		}
		copy(out[a:b], best)
	}
	return out, nil
}

// nearestForMisses gives the corners of face f whose rays meet nothing in island isl near enough the data interpolated across the island's nearest face, when it lies near enough, as long as another corner's ray meets one; a face none of whose rays meet keeps its own data. So Blender's evaluated meshes show it, the corners of a face reaching past the source's edge or Max Distance taking the nearest face's data.
func (s *transferSource) nearestForMisses(q cornerQuery, f int, isl int32, matches [][]sample) {
	if !slices.ContainsFunc(matches, func(ss []sample) bool { return ss != nil }) {
		return
	}
	a, _ := q.m.Face(f)
	for i, ss := range matches {
		if ss != nil {
			continue
		}
		if sf, at, d := s.nearestFace(q.m.pos(q.m.CornerVerts[a+i]), isl); sf >= 0 && q.ts.within(d) {
			matches[i] = s.faceWeights(sf, at)
		}
	}
}

// cornerQuery is what the corner mappings need of the object's mesh.
type cornerQuery struct {
	m           *Mesh
	mode        int64
	ts          transferSettings
	normals     [][3]float32
	faceNormals [][3]float64
	centres     [][3]float64
}

// matchingFaceNormals returns the normals the corner mapping by face normal compares, each face's normal or, on a mesh with custom normals, the mean of its corner normals, as Blender's evaluated meshes show for the object's mesh and the source alike.
func matchingFaceNormals(m *Mesh) [][3]float64 {
	if !m.hasCustomNormals() {
		return m.faceNormals()
	}
	cn := m.CornerNormals(m.version)
	out := make([][3]float64, m.Faces())
	for f := range out {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			out[f] = add3(out[f], f64(cn[c]))
		}
		out[f] = norm3(out[f])
	}
	return out
}

// faceCentre is the mean of face f's corners, as Blender's polygon centres are.
func faceCentre(m *Mesh, f int) [3]float64 {
	a, b := m.Face(f)
	var sum [3]float64
	for c := a; c < b; c++ {
		sum = add3(sum, m.pos(m.CornerVerts[c]))
	}
	return scale3(sum, 1/float64(b-a))
}

// cornerMatch maps corner c of face f of the object's mesh into island isl of the source, or into the whole source for anyIsland, returning the samples, nil when there is no match near enough, and the weight the match gives the island:
//
//   - by nearest corner and best matching normal or face normal, the corner of the nearest vertex whose normal, or whose face's normal (matchingFaceNormals), lies closest to c's normal or to f's; among those whose dot product comes within transferNormalMatchTolerance of the best, the one whose face centre lies nearest f's centre, the first on a tie. Blender's evaluated meshes show the centres decide only where the normals are alike, as around a smooth vertex or on a flat mesh, and the dot products to that tolerance;
//   - by nearest corner of the nearest face, interpolated across it by mean value coordinates at the nearest point, or interpolated across the face a ray along c's normal meets, either way along it (nearestForMisses fills in the corners whose rays miss).
func (s *transferSource) cornerMatch(q cornerQuery, f, c int, isl int32) ([]sample, float64) {
	p := q.m.pos(q.m.CornerVerts[c])
	var out []sample
	d, factor := math.Inf(1), 1.0
	switch q.mode {
	case transferCornerNormal, transferCornerFaceNormal:
		var j int32
		if j, d = s.nearestVertex(p, isl); j < 0 {
			return nil, 0
		}
		match := func(sc int32) float64 {
			if q.mode == transferCornerNormal {
				return dot3(f64(q.normals[c]), s.cornerNormal(sc))
			}
			return dot3(q.faceNormals[f], s.faceNormal(s.cornerFace[sc]))
		}
		best, bestDist := math.Inf(-1), math.Inf(1)
		for _, sc := range s.vertCorners[j] {
			if s.inIsland(sc, isl) {
				best = max(best, match(sc))
			}
		}
		for _, sc := range s.vertCorners[j] {
			if !s.inIsland(sc, isl) || match(sc) < best-transferNormalMatchTolerance {
				continue
			}
			if dd := len3(sub3(q.centres[f], s.faceCentre(s.cornerFace[sc]))); dd < bestDist-transferNormalMatchTolerance {
				bestDist, out = dd, []sample{{sc, 1}}
			}
		}
		factor = 1 + best
	case transferNearestFaceCorner, transferCornerInterpolated:
		var sf int32
		var at [3]float64
		if sf, at, d = s.nearestFace(p, isl); sf < 0 {
			return nil, 0
		}
		out = s.faceWeights(sf, at)
		if q.mode == transferNearestFaceCorner {
			best := math.Inf(1)
			for _, w := range out {
				if dd := len3(sub3(p, s.pos[s.m.CornerVerts[w.i]])); dd < best {
					best, out = dd, []sample{{w.i, 1}}
				}
			}
		}
	case transferCornerProjected:
		var sf int32
		var at [3]float64
		if sf, at, d = s.rayFace(p, f64(q.normals[c]), isl); sf < 0 {
			return nil, 0
		}
		out = s.faceWeights(sf, at)
	}
	if out == nil || !q.ts.within(d) {
		return nil, 0
	}
	if d == 0 {
		return out, transferCoincident
	}
	return out, factor / d
}

// faceSamples maps each of m's faces to a source face by the face mapping.
func (s *transferSource) faceSamples(m *Mesh, mode int64, ts transferSettings) ([][]sample, error) {
	out := make([][]sample, m.Faces())
	switch mode {
	case transferTopology:
		if s.m.Faces() != m.Faces() {
			return nil, errors.New("topology mapping needs as many source faces")
		}
		for f := range out {
			out[f] = []sample{{int32(f), 1}}
		}
		return out, nil
	case transferNearestFace, transferFaceBestNormal:
	default:
		return nil, fmt.Errorf("face mapping %#x is not evaluated", mode)
	}
	normals := m.faceNormals()
	for f := range out {
		a, b := m.Face(f)
		var p [3]float64
		for c := a; c < b; c++ {
			p = add3(p, m.pos(m.CornerVerts[c]))
		}
		p = scale3(p, 1/float64(b-a))
		var j int32
		var d float64
		if mode == transferNearestFace {
			j, _, d = s.nearestFace(p, anyIsland)
		} else {
			j, _, d = s.rayFace(p, normals[f], anyIsland)
		}
		if j >= 0 && ts.within(d) {
			out[f] = []sample{{j, 1}}
		}
	}
	return out, nil
}

// edgeSamples maps each of m's edges to a source edge by the edge mapping.
func (s *transferSource) edgeSamples(m *Mesh, mode int64, ts transferSettings) ([][]sample, error) {
	out := make([][]sample, len(m.Edges))
	switch mode {
	case transferTopology:
		if len(s.m.Edges) != len(m.Edges) {
			return nil, errors.New("topology mapping needs as many source edges")
		}
		for e := range out {
			out[e] = []sample{{int32(e), 1}}
		}
	case transferNearestEdge:
		for e, ev := range m.Edges {
			mid := scale3(add3(m.pos(ev[0]), m.pos(ev[1])), 0.5)
			best, at := math.Inf(1), -1
			for j, se := range s.m.Edges {
				if d := len3(sub3(mid, closestOnSegment(mid, s.pos[se[0]], s.pos[se[1]]))); d < best {
					best, at = d, j
				}
			}
			if at >= 0 && ts.within(best) {
				out[e] = []sample{{int32(at), 1}}
			}
		}
	case transferEdgeNearestVertices:
		for e, ev := range m.Edges {
			a, da := s.nearestVertex(m.pos(ev[0]), anyIsland)
			b, db := s.nearestVertex(m.pos(ev[1]), anyIsland)
			if !ts.within(max(da, db)) {
				continue
			}
			p, q := m.pos(ev[0]), m.pos(ev[1])
			best := math.Inf(1)
			for j, se := range s.m.Edges {
				if se[0] != a && se[1] != a && se[0] != b && se[1] != b {
					continue
				}
				x, y := s.pos[se[0]], s.pos[se[1]]
				d := min(len3(sub3(p, x))+len3(sub3(q, y)), len3(sub3(p, y))+len3(sub3(q, x)))
				if d < best {
					best, out[e] = d, []sample{{int32(j), 1}}
				}
			}
		}
	case transferEdgeNearestFace:
		for e, ev := range m.Edges {
			mid := scale3(add3(m.pos(ev[0]), m.pos(ev[1])), 0.5)
			f, _, d := s.nearestFace(mid, anyIsland)
			if f < 0 || !ts.within(d) {
				continue
			}
			a, b := s.m.Face(int(f))
			best := math.Inf(1)
			for c := a; c < b; c++ {
				n := c + 1
				if n == b {
					n = a
				}
				k := edgeKey(s.m.CornerVerts[c], s.m.CornerVerts[n])
				j := slices.IndexFunc(s.m.Edges, func(se [2]int32) bool { return edgeKey(se[0], se[1]) == k })
				if dd := len3(sub3(mid, closestOnSegment(mid, s.pos[k[0]], s.pos[k[1]]))); j >= 0 && dd < best {
					best, out[e] = dd, []sample{{int32(j), 1}}
				}
			}
		}
	default:
		return nil, fmt.Errorf("edge mapping %#x is not evaluated", mode)
	}
	return out, nil
}

// layerPairs pairs source layers with the object's, by the modifier's layer selection for one kind of layer: every source layer, or the one at an index, into the layer of the same name, at the same index, or the one at an index. A source layer with no counterpart is skipped.
func layerPairs(v Value, kind int, src, dst []string) ([][2]int, error) {
	sel, to := transferLayersAll, transferLayersByName
	if s := v.Floats("layers_select_src"); kind < len(s) {
		sel = int(s[kind])
	}
	if d := v.Floats("layers_select_dst"); kind < len(d) {
		to = int(d[kind])
	}
	var from []int
	switch {
	case sel == transferLayersAll:
		for i := range src {
			from = append(from, i)
		}
	case sel >= 0:
		if sel < len(src) {
			from = []int{sel}
		}
	default:
		return nil, fmt.Errorf("source layer selection %d is not evaluated", sel)
	}
	var out [][2]int
	for _, i := range from {
		j := -1
		switch {
		case to == transferLayersByName:
			j = slices.Index(dst, src[i])
		case to == transferLayersByIndex:
			if i < len(dst) {
				j = i
			}
		case to >= 0:
			if to < len(dst) {
				j = to
			}
		default:
			return nil, fmt.Errorf("destination layer selection %d is not evaluated", to)
		}
		if j >= 0 {
			out = append(out, [2]int{i, j})
		}
	}
	return out, nil
}

// mixValue mixes a transferred value s into the object's d by the mix mode at factor f: replace, replace where d is at least or at most the threshold, mix towards the average, add, subtract or multiply. It reports false when the value is left as it is.
func mixValue(mode int64, d, s, f, threshold float64, in bool) (float64, bool) {
	switch mode {
	case transferMixReplace:
		return d + (s-d)*f, true
	case transferMixAbove:
		if !in || d < threshold {
			return d, false
		}
		return s, true
	case transferMixBelow:
		if d > threshold {
			return d, false
		}
		return s, true
	case transferMixMix:
		return d + ((d+s)/2-d)*f, true
	case transferMixAdd:
		return d + s*f, true
	case transferMixSub:
		return d - s*f, true
	case transferMixMul:
		return d + (d*s-d)*f, true
	}
	return d, false
}

// dataTransferModifier copies data from the source object's mesh, placed in the object's space unless Object Transform is off, element by element as the mapping pairs them:
//
//   - vertices: group weights, bevel weights and point colour attributes, by topology (vertex for vertex), from the nearest vertex, from the nearer end of the nearest edge or the nearest corner of the nearest face, interpolated along the nearest edge or across the nearest face (by mean value coordinates at the nearest point on it), or across the face hit by a ray along the vertex normal;
//   - edges: sharp edges (when the mesh has a sharp edge attribute), creases and bevel weights, by topology, from the edge nearest each edge's midpoint, from the edge with the nearest ends among those at the vertices nearest its ends, or from the nearest face's edge nearest its midpoint;
//   - corners: UV maps, corner colour attributes and custom normals, by topology, from the nearest vertex's corner with the closest normal or whose face has the closest face normal, from the nearest corner of the nearest face, or interpolated across the nearest face or the face hit by a ray along the corner normal (or the nearest face when that misses but another corner's ray of the face hits); UV maps, and corner colours mapped with them, taking each face from one UV island of the source, as cornerSamples describes;
//   - faces: flat shading, by topology, from the face nearest each face's centre, or from the face hit by a ray from the centre along its normal;
//   - seams, which Blender 5.2 leaves as they are, as nothing.
//
// Layers pair by the layer selections. With Max Distance on, an element whose match lies further away keeps its own data. Group weights mix into the object's by the mix mode and factor times the vertex group's weight; UV maps and vertex bevel weights blend towards the source by that (replace or mix); colours blend as transferColors describes; edge data and flat shading are replaced, and custom normals too, each smooth fan keeping the mean of alike normals and being split behind edges marked sharp where they differ. Every other data type, mapping, mix mode or option, such as ray radius or island precision, is an error.
func dataTransferModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	src := md.Objects["ob_source"]
	from, _ := md.ReadMesh(src)
	if from == nil || len(from.Positions) == 0 {
		return m, nil
	}
	flags, types := v.Int("flags"), v.Int("data_types")
	ts := transferSettings{maxDistance: math.Inf(1)}
	if flags&transferMaxDistance != 0 {
		ts.maxDistance = v.Float("map_max_distance")
	}
	if v.Float("map_ray_radius") != 0 || v.Float("islands_precision") != 0 {
		return nil, errors.New("ray radius and island precision are not evaluated")
	}
	xf := Identity()
	if flags&transferObjectSpace != 0 {
		inv, _ := o.World.Inverse()
		xf = inv.Mul(src.World)
	}
	s := newTransferSource(from, xf)
	sm := s.m
	mix, factor := v.Int("mix_mode"), v.Float("mix_factor")
	if mix != transferMixReplace && mix != transferMixAbove && mix != transferMixBelow && (mix < transferMixMix || mix > transferMixMul) {
		return nil, fmt.Errorf("mix mode %d is not evaluated", mix)
	}
	gw, _, hasGroup := groupMembers(o, m, v.String("defgrp_name"))
	groupFactor := func(i int) float64 {
		if !hasGroup {
			return 1
		}
		if flags&transferInvertGroup != 0 {
			return 1 - gw[i]
		}
		return gw[i]
	}
	vertexFactor := func(i int) float64 { return factor * groupFactor(i) }
	blends := types&(transferVertexBevel|transferUV) != 0 && flags&(transferVerts|transferCorners) != 0
	if blends && mix != transferMixReplace && mix != transferMixMix {
		return nil, fmt.Errorf("mix mode %d is not evaluated for UV maps and bevel weights", mix)
	}
	if colors := types&(transferVertexColors|transferCornerColors) != 0 && flags&(transferVerts|transferCorners) != 0; colors && mix != transferMixReplace && mix != transferMixMix && mix != transferMixAdd && mix != transferMixSub {
		return nil, fmt.Errorf("mix mode %d is not evaluated for colours", mix)
	}
	out := *m
	if flags&transferVerts != 0 && types&(transferGroupWeights|transferVertexColors|transferVertexBevel) != 0 {
		maps, err := s.vertexSamples(m, v.Int("vmap_mode"), ts)
		if err != nil {
			return nil, err
		}
		if types&transferGroupWeights != 0 {
			pairs, err := layerPairs(v, transferLayerGroups, groupNames(src, from), groupNames(o, m))
			if err != nil {
				return nil, err
			}
			t := m.weightTable()
			hidden := func(names []string, g int) bool { return strings.HasPrefix(names[g], SkinGroup) }
			for _, pr := range pairs {
				if hidden(groupNames(src, from), pr[0]) || hidden(groupNames(o, m), pr[1]) {
					continue
				}
				for i, ss := range maps {
					if ss == nil {
						continue
					}
					var val float64
					for _, x := range ss {
						if int(x.i) < len(sm.Weights) {
							for _, w := range sm.Weights[x.i] {
								if w.Group == pr[0] {
									val += x.w * float64(w.Weight)
								}
							}
						}
					}
					d, in := t.get(i, pr[1])
					if r, ok := mixValue(mix, d, val, vertexFactor(i), factor, in); ok {
						t.set(i, pr[1], r)
					}
				}
			}
			out.Weights = t
		}
		if types&transferVertexBevel != 0 {
			out.VertexBevelWeight = transferFloats(m.VertexBevelWeight, sm.VertexBevelWeight, maps, len(m.Positions), vertexFactor)
		}
		if types&transferVertexColors != 0 {
			if out.Colors, err = transferColors(v, transferLayerVertexColors, false, sm.Colors, out.Colors, maps, mix, factor, groupFactor); err != nil {
				return nil, err
			}
		}
	}
	// Blender 5.2 leaves seams as they are when asked to transfer them, so kiln does too.
	if edgeTypes := types & (transferSharpEdges | transferEdgeCreases | transferEdgeBevelWeights); flags&transferEdges != 0 && edgeTypes != 0 && m.Edges != nil {
		if mix != transferMixReplace {
			return nil, fmt.Errorf("mix mode %d is not evaluated for edge data", mix)
		}
		maps, err := s.edgeSamples(m, v.Int("emap_mode"), ts)
		if err != nil {
			return nil, err
		}
		if edgeTypes&transferSharpEdges != 0 && m.SharpEdges != nil {
			out.SharpEdges = transferBools(m.SharpEdges, sm.SharpEdges, maps, len(m.Edges))
		}
		// Edge values are replaced whatever the factor.
		full := func(int) float64 { return 1 }
		if edgeTypes&transferEdgeCreases != 0 {
			out.EdgeCrease = transferFloats(m.EdgeCrease, sm.EdgeCrease, maps, len(m.Edges), full)
		}
		if edgeTypes&transferEdgeBevelWeights != 0 {
			out.EdgeBevelWeight = transferFloats(m.EdgeBevelWeight, sm.EdgeBevelWeight, maps, len(m.Edges), full)
		}
	}

	if flags&transferFaces != 0 && types&transferSmooth != 0 {
		if mix != transferMixReplace || factor < 1 {
			return nil, errors.New("mixing face data is not evaluated")
		}
		maps, err := s.faceSamples(m, v.Int("pmap_mode"), ts)
		if err != nil {
			return nil, err
		}
		flat := make([]bool, m.Faces())
		if m.SharpFaces != nil {
			copy(flat, m.SharpFaces)
		}
		for f, ss := range maps {
			if ss != nil {
				flat[f] = sm.SharpFaces != nil && sm.SharpFaces[ss[0].i]
			}
		}
		out.SharpFaces = flat
	}
	if flags&transferCorners != 0 && types&(transferUV|transferCornerColors|transferCustomNormals) != 0 {
		// Blender keeps to the source's UV islands when it maps UV maps, and maps the other corner data with them, but not with custom normals.
		islands := types&transferUV != 0 && types&transferCustomNormals == 0
		maps, err := s.cornerSamples(m, v.Int("lmap_mode"), ts, islands)
		if err != nil {
			return nil, err
		}
		cornerFactor := func(c int) float64 { return vertexFactor(int(m.CornerVerts[c])) }
		if types&transferUV != 0 {
			var srcNames, dstNames []string
			for _, u := range sm.UVs {
				srcNames = append(srcNames, u.Name)
			}
			for _, u := range m.UVs {
				dstNames = append(dstNames, u.Name)
			}
			pairs, err := layerPairs(v, transferLayerUV, srcNames, dstNames)
			if err != nil {
				return nil, err
			}
			out.UVs = slices.Clone(m.UVs)
			for _, pr := range pairs {
				data := slices.Clone(m.UVs[pr[1]].Data)
				for c, ss := range maps {
					if ss == nil {
						continue
					}
					var u [2]float64
					for _, x := range ss {
						su := sm.UVs[pr[0]].Data[x.i]
						u[0] += x.w * float64(su[0])
						u[1] += x.w * float64(su[1])
					}
					for k := range 2 {
						d := float64(data[c][k])
						data[c][k] = float32(d + (u[k]-d)*cornerFactor(c))
					}
				}
				out.UVs[pr[1]] = UVMap{Name: m.UVs[pr[1]].Name, Data: data}
			}
		}
		if types&transferCornerColors != 0 {
			if out.Colors, err = transferColors(v, transferLayerCornerColors, true, sm.Colors, out.Colors, maps, mix, factor, func(c int) float64 { return groupFactor(int(m.CornerVerts[c])) }); err != nil {
				return nil, err
			}
		}
		if types&transferCustomNormals != 0 {
			if mix != transferMixReplace || factor < 1 {
				return nil, errors.New("mixing custom normals is not evaluated")
			}
			cur := m.CornerNormals(m.version)
			normals := make([][3]float32, len(cur))
			for c, ss := range maps {
				normals[c] = cur[c]
				if ss == nil {
					continue
				}
				var n [3]float64
				for _, x := range ss {
					n = add3(n, scale3(s.cornerNormal(x.i), x.w))
				}
				n = norm3(n)
				normals[c] = [3]float32{float32(n[0]), float32(n[1]), float32(n[2])}
			}
			// Blender stores the transferred normals one per fan as the Set Mesh Normal node does, as its evaluated meshes show: a smooth fan whose corners take alike normals keeps their mean, and one whose corners take differing normals is split behind edges it marks sharp.
			codes, sharp := out.TangentSpaceNormals(normals)
			out.SharpEdges, out.CustomNormals, out.CustomNormalData = sharp, nil, codes
			stored := out.fanNormals(out.newFans(true, 0))
			for c, n := range stored {
				normals[c] = [3]float32{float32(n[0]), float32(n[1]), float32(n[2])}
			}
			out.CustomNormals, out.CustomNormalData = normals, nil
		}
	}
	return &out, nil
}

// transferColors blends the source's colour attributes of one domain into the object's by the layer selection and the samples: by the factor towards the source's colour (replace), over it as a premultiplied colour (mix), or adding or subtracting its RGB times the object's alpha, a subtraction stopping at zero, scaled by the factor; a source alpha of zero leaves the colour for all but replace; then by the vertex group's weight from the object's colour towards that.
func transferColors(v Value, kind int, corner bool, src, dst []ColorAttribute, maps [][]sample, mix int64, factor float64, group func(int) float64) ([]ColorAttribute, error) {
	var srcIdx, dstIdx []int
	var srcNames, dstNames []string
	for i, c := range src {
		if c.Corner == corner {
			srcIdx, srcNames = append(srcIdx, i), append(srcNames, c.Name)
		}
	}
	for i, c := range dst {
		if c.Corner == corner {
			dstIdx, dstNames = append(dstIdx, i), append(dstNames, c.Name)
		}
	}
	pairs, err := layerPairs(v, kind, srcNames, dstNames)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(dst)
	for _, pr := range pairs {
		sc, dc := src[srcIdx[pr[0]]], dst[dstIdx[pr[1]]]
		data := slices.Clone(dc.Data)
		for i, ss := range maps {
			if ss == nil {
				continue
			}
			var s, d, r [4]float64
			for _, x := range ss {
				for k := range 4 {
					s[k] += x.w * float64(sc.Data[x.i][k])
				}
			}
			for k := range 4 {
				d[k] = float64(data[i][k])
			}
			switch mix {
			case transferMixReplace:
				for k := range 4 {
					r[k] = d[k] + (s[k]-d[k])*factor
				}
			case transferMixMix:
				r = d
				if s[3] != 0 {
					for k := range 4 {
						r[k] = s[k]*factor + d[k]*(1-s[3]*factor)
					}
				}
			case transferMixAdd, transferMixSub:
				sign := 1.0
				if mix == transferMixSub {
					sign = -1
				}
				r = d
				if s[3] != 0 {
					for k := range 3 {
						// A subtraction stops at zero before the factor scales it.
						full := d[k] + sign*s[k]*d[3]
						if mix == transferMixSub {
							full = max(full, 0)
						}
						r[k] = d[k] + (full-d[k])*factor
					}
				}
			}
			g := group(i)
			for k := range 4 {
				data[i][k] = float32(d[k] + (r[k]-d[k])*g)
			}
		}
		out[dstIdx[pr[1]]] = ColorAttribute{Name: dc.Name, Corner: corner, Data: data}
	}
	return out, nil
}

// transferBools copies the mapped source flags into the object's n elements; an unmapped element keeps its own.
func transferBools(dst, src []bool, maps [][]sample, n int) []bool {
	out := make([]bool, n)
	copy(out, dst)
	for i, ss := range maps {
		if ss != nil {
			out[i] = src != nil && src[ss[0].i]
		}
	}
	return out
}

// transferFloats blends the object's n values towards the mapped source values by the factor; an unmapped element keeps its own.
func transferFloats(dst, src []float32, maps [][]sample, n int, factor func(int) float64) []float32 {
	out := make([]float32, n)
	copy(out, dst)
	for i, ss := range maps {
		if ss == nil {
			continue
		}
		var val float64
		for _, x := range ss {
			if src != nil {
				val += x.w * float64(src[x.i])
			}
		}
		d := float64(out[i])
		out[i] = float32(d + (val-d)*factor(i))
	}
	return out
}
