package blend

// Triangulation as Blender draws faces and as its Triangulate modifier cuts them. This file was written from the Blender manual (Modeling > Modifiers > Generate > Triangulate) and from the triangles Blender's Python API reports (Mesh.loop_triangles and the meshes the modifier evaluates for the fixtures), without reference to Blender's source code.

import (
	"fmt"
	"math"
	"slices"
)

// Triangles returns the triangles Blender draws face f with, as corner indices into the mesh's corners: a triangle as it is; a quad split on its 0-2 diagonal unless the quad folds at corner 1 or 3, where that diagonal leaves it, when it is split on 1-3; a larger face by ear clipping in the face's plane (EarClip).
func (m *Mesh) Triangles(f int) [][3]int32 {
	a, b := m.Face(f)
	n := b - a
	switch {
	case n < 3:
		return nil
	case n == 3:
		return [][3]int32{{int32(a), int32(a + 1), int32(a + 2)}}
	case n == 4:
		c := [4]int32{int32(a), int32(a + 1), int32(a + 2), int32(a + 3)}
		if m.quadFolds(f) {
			return [][3]int32{{c[0], c[1], c[3]}, {c[1], c[2], c[3]}}
		}
		return [][3]int32{{c[0], c[1], c[2]}, {c[0], c[2], c[3]}}
	}
	pts := make([][3]float64, 0, n)
	for c := a; c < b; c++ {
		pts = append(pts, m.pos(m.CornerVerts[c]))
	}
	var out [][3]int32
	for _, t := range EarClip(planar(pts, m.faceNormal(f))) {
		out = append(out, [3]int32{int32(a + t[0]), int32(a + t[1]), int32(a + t[2])})
	}
	return out
}

// EarClip triangulates a simple polygon, counterclockwise, by cutting off ears: going round from the first corner, a corner whose triangle with its neighbours turns left and holds no other corner is cut off, and the search goes on from the corner after the next one, so that ears are taken alternately round the polygon rather than fanning from one corner. Each time the search had to pass over corners that were not ears before finding one, other than for the first ear, it turns round and goes on the other way from the corner before the previous one. This gives Blender's triangles for every convex polygon tried and for about nine in ten strongly concave ones; the rest are cut on other diagonals. When no corner is an ear, as for a degenerate polygon, the current one is cut off anyway. Each ear is listed from the corner before it, and the last triangle from its lowest corner, as Blender lists them.
func EarClip(q [][2]float64) [][3]int {
	n := len(q)
	next, prev := make([]int, n), make([]int, n)
	for i := range n {
		next[i], prev[i] = (i+1)%n, (i+n-1)%n
	}
	inside := func(p, a, b, c [2]float64) bool {
		return cross2(a, b, p) >= 0 && cross2(b, c, p) >= 0 && cross2(c, a, p) >= 0
	}
	ear := func(i int) bool {
		a, b, c := q[prev[i]], q[i], q[next[i]]
		if cross2(a, b, c) <= 0 {
			return false
		}
		for j := next[next[i]]; j != prev[i]; j = next[j] {
			if q[j] != a && q[j] != b && q[j] != c && inside(q[j], a, b, c) {
				return false
			}
		}
		return true
	}
	out := make([][3]int, 0, n-2)
	cur, tried, back := 0, 0, false
	for left := n; left > 3; {
		if tried < left && !ear(cur) {
			if back {
				cur = prev[cur]
			} else {
				cur = next[cur]
			}
			tried++
			continue
		}
		p, x := prev[cur], next[cur]
		out = append(out, [3]int{p, cur, x})
		next[p], prev[x] = x, p
		if tried > 0 && left < n {
			back = !back
		}
		left--
		if back {
			cur = prev[p]
		} else {
			cur = next[x]
		}
		tried = 0
	}
	// Blender lists the last triangle from its lowest corner, which hair particles on the face depend on.
	last := [3]int{prev[cur], cur, next[cur]}
	for last[0] > last[1] || last[0] > last[2] {
		last = [3]int{last[1], last[2], last[0]}
	}
	return append(out, last)
}

// quadFolds reports whether quad f's 0-2 diagonal leaves it: the triangles 0-1-2 and 0-2-3 face opposite ways about the quad's normal.
func (m *Mesh) quadFolds(f int) bool {
	a, _ := m.Face(f)
	p := [4][3]float64{}
	for k := range 4 {
		p[k] = m.pos(m.CornerVerts[a+k])
	}
	n := m.faceNormal(f)
	t1 := dot3(cross3(sub3(p[1], p[0]), sub3(p[2], p[0])), n)
	t2 := dot3(cross3(sub3(p[2], p[0]), sub3(p[3], p[0])), n)
	return t1 < 0 || t2 < 0
}

// The Triangulate modifier's stored settings.
const (
	triQuadBeauty    = 0
	triQuadFixed     = 1
	triQuadAlternate = 2
	triQuadShortest  = 3
	triQuadLongest   = 4
	triNgonBeauty    = 0
	triNgonClip      = 1
	triKeepNormals   = 2
)

// triangulateModifier cuts every face with at least the minimum vertex count (4 and up) into triangles, each keeping its face's material, shading and corner data. A quad is cut on one diagonal by the quad method: Fixed on 0-2, Fixed Alternate on 1-3, Shortest and Longest Diagonal on the shorter or longer one, and Beauty on the one whose triangles' smallest angle, measured in the quad's plane, is the larger, leaving out a diagonal whose triangles face more than a right angle apart (and cutting on 0-2 when both do). A larger face is cut by ear clipping in its plane; the Beauty n-gon method then flips each inner diagonal whose flip makes the smallest angle of its two triangles larger. Custom normals are kept per corner when Keep Normals is set and are otherwise an error, as their fans change.
func triangulateModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	quad, ngon, minVerts := v.Int("quad_method"), v.Int("ngon_method"), max(4, int(v.Int("min_vertices")))
	if quad < triQuadBeauty || quad > triQuadLongest {
		return nil, fmt.Errorf("quad method %d is not evaluated", quad)
	}
	if ngon != triNgonBeauty && ngon != triNgonClip {
		return nil, fmt.Errorf("n-gon method %d is not evaluated", ngon)
	}
	var normals [][3]float32
	if m.hasCustomNormals() {
		if v.Int("flag")&triKeepNormals == 0 {
			return nil, errCustomNormals
		}
		normals = m.CornerNormals(m.version)
	}
	out, src := m.cutFaces(func(f int) [][3]int32 {
		a, b := m.Face(f)
		switch n := b - a; {
		case n < minVerts || n == 3:
			return nil
		case n == 4:
			return m.quadSplit(f, quad)
		default:
			ts := m.Triangles(f)
			if ngon == triNgonBeauty {
				ts = m.beautify(f, ts)
			}
			return ts
		}
	})
	if normals != nil {
		out.CustomNormals = make([][3]float32, len(out.CornerVerts))
		for c, s := range src {
			out.CustomNormals[c] = normals[s]
		}
	}
	return out, nil
}

// quadSplit cuts quad f by the quad method.
func (m *Mesh) quadSplit(f int, method int64) [][3]int32 {
	a, _ := m.Face(f)
	c := [4]int32{int32(a), int32(a + 1), int32(a + 2), int32(a + 3)}
	p := [4][3]float64{}
	for k := range 4 {
		p[k] = m.pos(m.CornerVerts[a+k])
	}
	d02, d13 := len3(sub3(p[2], p[0])), len3(sub3(p[3], p[1]))
	alt := false
	switch method {
	case triQuadAlternate:
		alt = true
	case triQuadShortest:
		alt = d13 < d02
	case triQuadLongest:
		alt = d13 > d02
	case triQuadBeauty:
		// A diagonal whose two triangles face more than a right angle apart folds the quad over; when both do, the quad is cut on 0-2.
		folds := func(i, j, k, l int) bool {
			return dot3(cross3(sub3(p[j], p[i]), sub3(p[k], p[i])), cross3(sub3(p[k], p[i]), sub3(p[l], p[i]))) < 0
		}
		f02, f13 := folds(0, 1, 2, 3), folds(1, 2, 3, 0)
		switch {
		case f02 != f13:
			alt = f02
		case !f02:
			q := planar(p[:], m.faceNormal(f))
			alt = math.Min(minAngle2(q[1], q[2], q[3]), minAngle2(q[1], q[3], q[0])) > math.Min(minAngle2(q[0], q[1], q[2]), minAngle2(q[0], q[2], q[3]))
		}
	}
	// Listed as Blender cuts them, so that cutFaces puts the second at the quad's place: on 1-3 from corner 1, on 0-2 from corner 0.
	if alt {
		return [][3]int32{{c[1], c[2], c[3]}, {c[1], c[3], c[0]}}
	}
	return [][3]int32{{c[0], c[1], c[2]}, {c[0], c[2], c[3]}}
}

// beautify flips the inner diagonals of face f's triangles while a flip makes the smaller of the two triangles' smallest angles larger, the flip that gains most first. A flip of the diagonal u-w, which the earlier triangle (u, w, x) runs from u and the later one (w, u, y) back, makes the earlier (w, x, y) and puts (x, u, y) after it in place of the later, as Blender lists them after a single flip; after several, Blender's order of the triangles differs for about half the n-gons tried, its triangles the same.
func (m *Mesh) beautify(f int, ts [][3]int32) [][3]int32 {
	a, b := m.Face(f)
	pts := make([][3]float64, 0, b-a)
	for c := a; c < b; c++ {
		pts = append(pts, m.pos(m.CornerVerts[c]))
	}
	q := planar(pts, m.faceNormal(f))
	at := func(c int32) [2]float64 { return q[int(c)-a] }
	quality := func(t [3]int32) float64 { return minAngle2(at(t[0]), at(t[1]), at(t[2])) }
	for range len(ts) * len(ts) {
		best, bi, bj := 1e-12, -1, -1
		var bu, bw, bx, by int32
		for i := range ts {
			for j := i + 1; j < len(ts); j++ {
				// Find the edge triangle i shares with j, walked u->w in i and w->u in j.
				for k := range 3 {
					u, w := ts[i][k], ts[i][(k+1)%3]
					x := ts[i][(k+2)%3]
					for l := range 3 {
						if ts[j][l] != w || ts[j][(l+1)%3] != u {
							continue
						}
						y := ts[j][(l+2)%3]
						n1, n2 := [3]int32{x, u, y}, [3]int32{y, w, x}
						if cross2(at(n1[0]), at(n1[1]), at(n1[2])) <= 0 || cross2(at(n2[0]), at(n2[1]), at(n2[2])) <= 0 {
							continue
						}
						if gain := math.Min(quality(n1), quality(n2)) - math.Min(quality(ts[i]), quality(ts[j])); gain > best {
							best, bi, bj, bu, bw, bx, by = gain, i, j, u, w, x, y
						}
					}
				}
			}
		}
		if bi < 0 {
			break
		}
		ts[bi] = [3]int32{bw, bx, by}
		ts = slices.Insert(slices.Delete(ts, bj, bj+1), bi+1, [3]int32{bx, bu, by})
	}
	return ts
}

// planar lays points in the plane normal to n, counterclockwise about it.
func planar(ps [][3]float64, n [3]float64) [][2]float64 {
	t := [3]float64{1, 0, 0}
	if math.Abs(n[0]) > 0.9 {
		t = [3]float64{0, 1, 0}
	}
	u := norm3(cross3(n, t))
	w := cross3(n, u)
	out := make([][2]float64, len(ps))
	for i, p := range ps {
		out[i] = [2]float64{dot3(p, u), dot3(p, w)}
	}
	return out
}

func cross2(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

// minAngle2 is the smallest angle of triangle abc.
func minAngle2(a, b, c [2]float64) float64 {
	ang := func(p, q, r [2]float64) float64 {
		u, w := [2]float64{q[0] - p[0], q[1] - p[1]}, [2]float64{r[0] - p[0], r[1] - p[1]}
		lu, lw := math.Hypot(u[0], u[1]), math.Hypot(w[0], w[1])
		if lu == 0 || lw == 0 {
			return 0
		}
		return math.Acos(max(-1, min(1, (u[0]*w[0]+u[1]*w[1])/(lu*lw))))
	}
	return min(ang(a, b, c), ang(b, c, a), ang(c, a, b))
}

func len3(a [3]float64) float64 { return math.Sqrt(dot3(a, a)) }

// cutFaces returns m with each face cut into the triangles cut returns for it, as corners of the face, or left whole when it returns none, and the corner each of its corners copies. As Blender's Triangulate modifier orders them, each cut face's last triangle takes its place and its others follow all the faces, face by face. A triangle takes its face's material, shading and corners' data; the edges are the mesh's own, sharpness kept, then each new diagonal once, face by face, from each triangle (a, b, c) in its face's order as c-a, a-b and b-c. Custom normals are dropped, as their fans change.
func (m *Mesh) cutFaces(cut func(f int) [][3]int32) (*Mesh, []int32) {
	out := *m
	out.FaceOffsets = []int32{0}
	out.CornerVerts = nil
	out.SharpFaces, out.MaterialIndex, out.faceStrength = nil, nil, nil
	var src []int32
	var faceSrc []int
	cuts := make([][][3]int32, m.Faces())
	addTri := func(t [3]int32, f int) {
		src = append(src, t[0], t[1], t[2])
		out.FaceOffsets = append(out.FaceOffsets, int32(len(src)))
		faceSrc = append(faceSrc, f)
	}
	for f := range m.Faces() {
		ts := cut(f)
		cuts[f] = ts
		if ts == nil {
			a, b := m.Face(f)
			for c := a; c < b; c++ {
				src = append(src, int32(c))
			}
			out.FaceOffsets = append(out.FaceOffsets, int32(len(src)))
			faceSrc = append(faceSrc, f)
			continue
		}
		addTri(ts[len(ts)-1], f)
	}
	for f, ts := range cuts {
		for _, t := range ts[:max(len(ts)-1, 0)] {
			addTri(t, f)
		}
	}
	out.CornerVerts = make([]int32, len(src))
	for c, s := range src {
		out.CornerVerts[c] = m.CornerVerts[s]
	}
	if m.SharpFaces != nil {
		out.SharpFaces = make([]bool, len(faceSrc))
		for i, f := range faceSrc {
			out.SharpFaces[i] = m.SharpFaces[f]
		}
	}
	if m.MaterialIndex != nil {
		out.MaterialIndex = make([]int32, len(faceSrc))
		for i, f := range faceSrc {
			out.MaterialIndex[i] = m.MaterialIndex[f]
		}
	}
	if m.faceStrength != nil {
		out.faceStrength = make([]int32, len(faceSrc))
		for i, f := range faceSrc {
			out.faceStrength[i] = m.faceStrength[f]
		}
	}
	out.UVs = make([]UVMap, len(m.UVs))
	for i, uv := range m.UVs {
		out.UVs[i] = UVMap{Name: uv.Name, Data: make([][2]float32, len(src))}
		for c, s := range src {
			out.UVs[i].Data[c] = uv.Data[s]
		}
	}
	out.Colors = make([]ColorAttribute, len(m.Colors))
	for i, col := range m.Colors {
		out.Colors[i] = col
		if col.Corner {
			out.Colors[i].Data = make([][4]float32, len(src))
			for c, s := range src {
				out.Colors[i].Data[c] = col.Data[s]
			}
		}
	}
	out.CustomNormals, out.CustomNormalData = nil, nil
	if m.Edges != nil {
		out.Edges = append([][2]int32(nil), m.Edges...)
		if m.SharpEdges != nil {
			out.SharpEdges = append([]bool(nil), m.SharpEdges...)
		}
		have := make(map[[2]int32]bool, len(m.Edges))
		for _, e := range m.Edges {
			have[edgeKey(e[0], e[1])] = true
		}
		for _, ts := range cuts {
			for _, t := range ts {
				for _, e := range [3][2]int32{{t[2], t[0]}, {t[0], t[1]}, {t[1], t[2]}} {
					a, b := m.CornerVerts[e[0]], m.CornerVerts[e[1]]
					if k := edgeKey(a, b); !have[k] {
						have[k] = true
						out.Edges = append(out.Edges, [2]int32{a, b})
						if out.SharpEdges != nil {
							out.SharpEdges = append(out.SharpEdges, false)
						}
					}
				}
			}
		}
		// The new diagonals carry no crease, bevel weight, seam or edge attribute.
		edges := make([]int32, len(out.Edges))
		for e := range edges {
			edges[e] = int32(e)
			if e >= len(m.Edges) {
				edges[e] = -1
			}
		}
		out.EdgeCrease, out.EdgeBevelWeight, out.Seams = pick(m.EdgeCrease, edges), pick(m.EdgeBevelWeight, edges), pick(m.Seams, edges)
		out.Attributes = pickAttributes(out.Attributes, "edge", edges)
	}
	faces := make([]int32, len(faceSrc))
	for i, f := range faceSrc {
		faces[i] = int32(f)
	}
	out.Attributes = pickAttributes(pickAttributes(out.Attributes, "face", faces), "corner", src)
	return &out, src
}

// pick returns the elements of s at src, the zero value where src holds -1; nil for a nil s.
func pick[T any](s []T, src []int32) []T {
	if s == nil {
		return nil
	}
	out := make([]T, len(src))
	for i, j := range src {
		if j >= 0 {
			out[i] = s[j]
		}
	}
	return out
}

// pickAttributes returns attrs with the elements of those on domain dom taken at src, zeros where src holds -1, and the others as they are.
func pickAttributes(attrs []Attribute, dom string, src []int32) []Attribute {
	if attrs == nil {
		return nil
	}
	out := make([]Attribute, len(attrs))
	for i, a := range attrs {
		out[i] = a
		if a.Domain != dom || a.Values == nil {
			continue
		}
		k := a.Components
		out[i].Values = make([]float32, len(src)*k)
		for e, j := range src {
			if j >= 0 {
				copy(out[i].Values[e*k:(e+1)*k], a.Values[int(j)*k:(int(j)+1)*k])
			}
		}
	}
	return out
}
