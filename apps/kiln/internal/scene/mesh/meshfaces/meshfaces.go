// Package meshfaces reads and writes the polygons a render3d.Mesh keeps in its Faces: the quads and n-gons its consecutive triangles were split from. A mesh without Faces has a face per triangle.
package meshfaces

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Faces are the polygons of a triangle list.
type Faces struct {
	mesh *render3d.Mesh
	// First holds the first triangle of each face and, last, the number of triangles.
	First []int32
	// Of holds the face of each triangle.
	Of []int32
	// Polygons counts the faces of more than three corners.
	Polygons int
}

// Read returns the faces of m. Triangles that Faces calls one polygon but that do not share edges into a single outline of that many corners, or have a texture or colour seam between them, as after an edit that changed the triangles without it, are faces of their own, so what Read returns can always be drawn as it says.
func Read(m *render3d.Mesh) *Faces {
	n := Triangles(m)
	f := &Faces{mesh: m, First: make([]int32, 0, n+1), Of: make([]int32, n)}
	valid := m.FacesValid()
	var buf []uint32
	next := 0
	for i := 0; next < n; i++ {
		tris := 1
		if valid {
			tris = int(m.Faces[i]) - 2
			if tris > 1 {
				if buf = f.outline(buf[:0], next, next+tris); buf == nil {
					for t := range tris {
						f.add(next+t, 1)
					}
					next += tris
					continue
				}
				f.Polygons++
			}
		}
		f.add(next, tris)
		next += tris
	}
	f.First = append(f.First, int32(n))
	return f
}

func (f *Faces) add(first, tris int) {
	for t := range tris {
		f.Of[first+t] = int32(len(f.First))
	}
	f.First = append(f.First, int32(first))
}

// Triangles returns the number of triangles of m.
func Triangles(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

// Len returns the number of faces.
func (f *Faces) Len() int { return len(f.First) - 1 }

// Tris returns the first triangle of face i and the one after its last.
func (f *Faces) Tris(i int) (from, to int) { return int(f.First[i]), int(f.First[i+1]) }

// Triangle returns the vertices of triangle t.
func (f *Faces) Triangle(t int) [3]uint32 {
	return [3]uint32{f.vertex(3 * t), f.vertex(3*t + 1), f.vertex(3*t + 2)}
}

// Corners appends the vertices around face i to dst, in the winding of its triangles and from the first corner of the first of them. Where the triangles of a polygon have vertices of their own at one corner, as flat shading makes them, it takes the one of the triangle whose outline edge starts there.
func (f *Faces) Corners(dst []uint32, i int) []uint32 {
	from, to := f.Tris(i)
	return f.outline(dst, from, to)
}

// Counts returns the corner count of every face, as render3d.Mesh.Faces holds them, or nil when all are triangles.
func (f *Faces) Counts() []uint32 {
	if f.Polygons == 0 {
		return nil
	}
	out := make([]uint32, f.Len())
	for i := range out {
		out[i] = uint32(f.First[i+1]-f.First[i]) + 2
	}
	return out
}

func (f *Faces) vertex(corner int) uint32 {
	if len(f.mesh.Indices) > 0 {
		return f.mesh.Indices[corner]
	}
	return uint32(corner)
}

// outline appends the outline of triangles from to to-1 to dst, or returns nil when they do not make one polygon with two corners more than they are triangles.
func (f *Faces) outline(dst []uint32, from, to int) []uint32 {
	at := len(dst)
	if to-from == 1 {
		return append(dst, f.vertex(3*from), f.vertex(3*from+1), f.vertex(3*from+2))
	}
	if out := f.walk(dst, from, to, false); out != nil {
		return out
	}
	return f.walk(dst[:at], from, to, true)
}

// walk is outline with corners told apart by their vertex, or by their position.
func (f *Faces) walk(dst []uint32, from, to int, byPosition bool) []uint32 {
	n := to - from + 2
	key := func(corner int) [3]uint32 {
		v := f.vertex(corner)
		if !byPosition {
			return [3]uint32{v}
		}
		if int(v) >= len(f.mesh.Positions) {
			return [3]uint32{v, math.MaxUint32, math.MaxUint32}
		}
		return PosKey(f.mesh.Positions[v])
	}
	// ids number the distinct corners. Polygons are small, so a scan beats a map until they are not.
	ids := make([]int32, 3*(to-from))
	keys := make([][3]uint32, 0, n)
	verts := make([]uint32, 0, n)
	var index map[[3]uint32]int32
	if n > 32 {
		index = make(map[[3]uint32]int32, n)
	}
	for c := range ids {
		k := key(3*from + c)
		id := int32(-1)
		if index != nil {
			if v, ok := index[k]; ok {
				id = v
			}
		} else {
			for i, have := range keys {
				if have == k {
					id = int32(i)
					break
				}
			}
		}
		if id < 0 {
			if len(keys) == n {
				return nil
			}
			id = int32(len(keys))
			keys, verts = append(keys, k), append(verts, f.vertex(3*from+c))
			if index != nil {
				index[k] = id
			}
		}
		if v := f.vertex(3*from + c); v != verts[id] && !f.sameLook(v, verts[id]) {
			return nil
		}
		ids[c] = id
	}
	if len(keys) != n {
		return nil
	}
	// Every edge inside the polygon is walked once each way. What is left must leave each corner exactly once.
	inner := make(map[[2]int32]bool, len(ids))
	for c, a := range ids {
		b := ids[c/3*3+(c+1)%3]
		if inner[[2]int32{a, b}] || a == b {
			return nil
		}
		inner[[2]int32{a, b}] = true
	}
	next := make([]int32, n)
	for i := range next {
		next[i] = -1
	}
	for c, a := range ids {
		b := ids[c/3*3+(c+1)%3]
		if inner[[2]int32{b, a}] {
			continue
		}
		if next[a] >= 0 {
			return nil
		}
		next[a] = int32(c)
	}
	// Starting at the first corner of the first triangle, where readers start splitting a polygon, gives a file the same triangles each time it is written and read.
	for i, a := 0, int32(0); i < n; i++ {
		c := next[a]
		if c < 0 || (i > 0 && a == 0) {
			return nil
		}
		dst = append(dst, f.vertex(3*from+int(c)))
		a = ids[c/3*3+(c+1)%3]
		if i == n-1 && a != 0 {
			return nil
		}
	}
	return dst
}

// sameLook reports whether two vertices at one place have the same texture coordinates and colour. A corner of a polygon has one of each, so a seam between two triangles is a border between faces.
func (f *Faces) sameLook(a, b uint32) bool {
	m := f.mesh
	for _, uvs := range [2][]math3d.Vec2{m.UVs, m.UV2s} {
		if len(uvs) == len(m.Positions) && uvs[a].Sub(uvs[b]).LenSq() > 1e-10 {
			return false
		}
	}
	return (len(m.Colors) != len(m.Positions) || m.Colors[a] == m.Colors[b]) && (len(m.LinearColors) != len(m.Positions) || m.LinearColors[a] == m.LinearColors[b])
}

// PosKey tells positions apart by their exact value, taking minus zero as zero.
func PosKey(p math3d.Vec3) [3]uint32 {
	k := [3]uint32{math.Float32bits(p.X), math.Float32bits(p.Y), math.Float32bits(p.Z)}
	for i := range k {
		if k[i] == 1<<31 {
			k[i] = 0
		}
	}
	return k
}

// Builder makes the triangle list of a mesh from faces.
type Builder struct {
	Indices []uint32
	counts  []uint32
	polygon bool
}

// Tri adds a triangle.
func (b *Builder) Tri(i, j, k uint32) {
	b.Indices = append(b.Indices, i, j, k)
	b.counts = append(b.counts, 3)
}

// Quad adds a quad split from its first corner to its third.
func (b *Builder) Quad(i, j, k, l uint32) {
	b.Keep(i, j, k, i, k, l)
}

// Keep adds one face from the triangles it is already split into.
func (b *Builder) Keep(tris ...uint32) {
	b.Indices = append(b.Indices, tris...)
	b.counts = append(b.counts, uint32(len(tris)/3+2))
	b.polygon = b.polygon || len(tris) > 3
}

// Face adds the polygon with these corners, split so that a concave one fills only its outline. A quad is split along the diagonal that leaves no flat or folded triangle, the one from its first corner where both do. at gives the position of a vertex.
func (b *Builder) Face(corners []uint32, at func(v uint32) [3]float64) {
	if len(corners) < 3 {
		return
	}
	b.counts = append(b.counts, uint32(len(corners)))
	b.polygon = b.polygon || len(corners) > 3
	b.Indices = AppendTriangles(b.Indices, corners, at)
}

// AppendTriangles appends the triangles Builder.Face splits a polygon into.
func AppendTriangles(dst, corners []uint32, at func(v uint32) [3]float64) []uint32 {
	if len(corners) == 3 {
		return append(dst, corners...)
	}
	pts := make([][3]float64, len(corners))
	for i, v := range corners {
		pts[i] = at(v)
	}
	for _, t := range Split(pts) {
		dst = append(dst, corners[t[0]], corners[t[1]], corners[t[2]])
	}
	return dst
}

// Split returns the triangles of the polygon with corners at pts. It keeps a fan from the first corner, which is what the common file formats and FB_ngon_encoding readers split a convex polygon into, as long as no triangle of it is flat or turned over, and clips ears otherwise.
func Split(pts [][3]float64) [][3]int {
	n := len(pts)
	nrm := Newell(pts)
	size := math.Sqrt(dot(nrm, nrm))
	fan := true
	for k := 1; k+1 < n && fan; k++ {
		// A triangle under a millionth of the polygon's area is flat.
		fan = dot(cross(sub(pts[k], pts[0]), sub(pts[k+1], pts[0])), nrm) > 1e-6*size*size
	}
	if fan {
		out := make([][3]int, 0, n-2)
		for k := 1; k+1 < n; k++ {
			out = append(out, [3]int{0, k, k + 1})
		}
		return out
	}
	if n == 4 {
		a := dot(cross(sub(pts[2], pts[1]), sub(pts[3], pts[1])), nrm)
		b := dot(cross(sub(pts[3], pts[1]), sub(pts[0], pts[1])), nrm)
		if a > 0 && b > 0 {
			return [][3]int{{1, 2, 3}, {1, 3, 0}}
		}
		return [][3]int{{0, 1, 2}, {0, 2, 3}}
	}
	return polymesh.Triangulate(pts)
}

// Newell returns the normal of the polygon at pts, as long as twice its area.
func Newell(pts [][3]float64) (n [3]float64) {
	for i, a := range pts {
		b := pts[(i+1)%len(pts)]
		n[0] += (a[1] - b[1]) * (a[2] + b[2])
		n[1] += (a[2] - b[2]) * (a[0] + b[0])
		n[2] += (a[0] - b[0]) * (a[1] + b[1])
	}
	return n
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// Counts returns the faces added so far, as render3d.Mesh.Faces holds them, or nil when all are triangles.
func (b *Builder) Counts() []uint32 {
	if !b.polygon {
		return nil
	}
	return b.counts
}

// KeptIf returns Counts when the mesh the faces were made from kept polygons, before. Edits add quads to a mesh of triangles too, but naming those alone would say that every other pair of triangles in it is no quad, which the edits that look for quads go by.
func (b *Builder) KeptIf(before []uint32) []uint32 {
	if len(before) == 0 {
		return nil
	}
	return b.Counts()
}

// Into makes the faces the triangles of m.
func (b *Builder) Into(m *render3d.Mesh) { m.Indices, m.Faces = b.Indices, b.Counts() }

// Positions returns the position lookup Builder.Face takes for the vertices of pos.
func Positions(pos []math3d.Vec3) func(v uint32) [3]float64 {
	return func(v uint32) [3]float64 {
		p := pos[v]
		return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
}

// Each calls fn with the corners of every face of m in order, leaving out those that name a vertex past the mesh. fn may change corners but not keep it.
func Each(m *render3d.Mesh, fn func(corners []uint32)) {
	n := uint32(len(m.Positions))
	var buf []uint32
	call := func(c []uint32) {
		for _, v := range c {
			if v >= n {
				return
			}
		}
		fn(c)
	}
	if !m.FacesValid() {
		f := Faces{mesh: m}
		for t := range Triangles(m) {
			buf = append(buf[:0], f.vertex(3*t), f.vertex(3*t+1), f.vertex(3*t+2))
			call(buf)
		}
		return
	}
	f := Read(m)
	for i := range f.Len() {
		buf = f.Corners(buf[:0], i)
		call(buf)
	}
}

// List returns the corners of every face of m, leaving out those that name a vertex past the mesh.
func List(m *render3d.Mesh) [][]uint32 {
	out := make([][]uint32, 0, Triangles(m))
	Each(m, func(corners []uint32) { out = append(out, slices.Clone(corners)) })
	return out
}

// Pick returns the faces of the triangles picked, by their place in a list of tris triangles with these corner counts. The triangles of one face picked one after the other stay one: a quad with a corner welded away becomes a triangle and a pentagon a quad, and Read tells apart what is no outline any more.
func Pick(counts []uint32, tris int, picked []int) []uint32 {
	out := PickAll(counts, tris, picked)
	for _, n := range out {
		if n > 3 {
			return out
		}
	}
	return nil
}

// PickAll is Pick for faces to add to others: it lists them also when all are triangles.
func PickAll(counts []uint32, tris int, picked []int) []uint32 {
	of := Of(counts, tris)
	if of == nil {
		return nil
	}
	out := make([]uint32, 0, len(picked))
	for i, t := range picked {
		if i > 0 && of[t] == of[picked[i-1]] {
			out[len(out)-1]++
			continue
		}
		out = append(out, 3)
	}
	return out
}

// Of returns the face of each triangle of a list of tris triangles with these corner counts, or nil when the counts are none or do not add up.
func Of(counts []uint32, tris int) []int32 {
	if !covers(counts, tris) {
		return nil
	}
	of := make([]int32, 0, tris)
	for f, n := range counts {
		for range n - 2 {
			of = append(of, int32(f))
		}
	}
	return of
}

// Append returns the faces of two triangle lists one after the other, of have and more triangles with the corner counts dst and add. A list without counts is triangles, and so is the result when neither has any.
func Append(dst []uint32, have int, add []uint32, more int) []uint32 {
	if len(dst) == 0 && len(add) == 0 {
		return nil
	}
	if len(dst) == 0 {
		dst = slices.Repeat([]uint32{3}, have)
	}
	if len(add) == 0 {
		add = slices.Repeat([]uint32{3}, more)
	}
	return append(slices.Clip(dst), add...)
}

// Repeat returns the faces of a triangle list with these corner counts written n times over.
func Repeat(counts []uint32, n int) []uint32 {
	if len(counts) == 0 {
		return nil
	}
	return slices.Repeat(counts, n)
}

// Extend returns the faces of a list of tris triangles with these corner counts after faces of the corner counts more were added to it. A list without polygons stays one: naming the added quads would say that every triangle there was is a face by choice, which the edits that merge flat triangles go by.
func Extend(counts []uint32, tris int, more ...uint32) []uint32 {
	if !covers(counts, tris) {
		return nil
	}
	return append(slices.Clone(counts), more...)
}

func covers(counts []uint32, tris int) bool {
	left := tris
	for _, n := range counts {
		if n < 3 || int(n)-2 > left {
			return false
		}
		left -= int(n) - 2
	}
	return left == 0 && len(counts) > 0
}

// Inside returns, per triangle of m, which of its edges lie inside a polygon rather than on its outline: bit k for the edge from corner k to the next.
func Inside(m *render3d.Mesh) []uint8 {
	f := Read(m)
	out := make([]uint8, len(f.Of))
	at := map[[2][3]uint32]int{}
	for i := range f.Len() {
		from, to := f.Tris(i)
		if to-from < 2 {
			continue
		}
		clear(at)
		for c := 3 * from; c < 3*to; c++ {
			a, b := f.vertex(c), f.vertex(c-c%3+(c+1)%3)
			if int(a) >= len(m.Positions) || int(b) >= len(m.Positions) {
				continue
			}
			pa, pb := PosKey(m.Positions[a]), PosKey(m.Positions[b])
			if o, ok := at[[2][3]uint32{pb, pa}]; ok {
				out[c/3] |= 1 << (c % 3)
				out[o/3] |= 1 << (o % 3)
			}
			at[[2][3]uint32{pa, pb}] = c
		}
	}
	return out
}
