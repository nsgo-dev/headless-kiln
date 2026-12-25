package blend

// Corner normals as Blender shades a mesh. This file was written from the Blender manual (Modeling > Meshes > Structure > Normals, Smooth Shading, Auto Smooth and Custom Split Normals) and from Blender's observed behaviour through its Python API, without reference to Blender's source code.
//
// A mesh with no flat face, no sharp edge and no custom normals shades every corner with its vertex's normal: its faces' normals weighted by the angle each makes at the vertex, whatever the topology around it. Otherwise a corner of a flat face takes the face's normal. The corners of smooth faces around a vertex are grouped into fans: two corners at a vertex share a fan when their faces meet at an edge of that vertex that does not split shading. Each fan takes the average of its faces' normals weighted by the angle each face makes at the vertex. An edge splits shading when it is on the boundary, is used by more than two faces, is used twice in the same direction (the faces disagree about which way they face), borders a flat face, is marked sharp, or, under the auto smooth of Blender before 4.1, has faces further apart than the auto smooth angle. Before 4.1 a mesh without auto smooth ignores sharp edges and custom normals and shades every smooth corner with its vertex's normal.
//
// A custom normal is stored per corner as two 16-bit numbers relative to its fan, which Blender's Python API lets one observe by setting normals and reading the custom_normal attribute back. The fan's own normal is the pole; the first fan edge (the one leaving the fan's first corner, which for an open fan is its boundary edge on that side) is the zero of the azimuth, measured counterclockwise about the pole. The first number scales the polar angle: from 0 to 1 it runs from the pole to the mean angle between the pole and the fan's edges, and from -1 back towards 0 it runs on from that angle towards a full turn. The second scales the azimuth: from 0 to 1 it runs counterclockwise over the fan's span (a full turn for a closed fan), and from 0 to -1 clockwise over what the span leaves of a full turn. A fan has one custom normal: where its corners store different pairs, as after an edit joined fans that had their own, Blender shades them all with the mean of the pairs.

import (
	"math"
	"slices"
)

func sub3(a, b [3]float64) [3]float64           { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func add3(a, b [3]float64) [3]float64           { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func scale3(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }
func dot3(a, b [3]float64) float64              { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// norm3 normalises a, returning zero for a vector too short to have a direction in single precision, so a degenerate face or edge weighs nothing.
func norm3(a [3]float64) [3]float64 {
	d := dot3(a, a)
	if d <= 1e-35 {
		return [3]float64{}
	}
	return scale3(a, 1/math.Sqrt(d))
}

// angle3 is the angle between unit vectors a and b.
func angle3(a, b [3]float64) float64 {
	return math.Acos(max(-1, min(1, dot3(a, b))))
}

func (m *Mesh) pos(v int32) [3]float64 {
	p := m.Positions[v]
	return [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
}

// faceNormal is face f's unit normal by Newell's method, which is the plain cross product for a triangle and stays stable for a quad or an n-gon that is not quite flat. A face with no area faces +Z, as Blender's polygon normals show.
func (m *Mesh) faceNormal(f int) [3]float64 {
	a, b := m.Face(f)
	var n [3]float64
	for c := a; c < b; c++ {
		d := c + 1
		if d == b {
			d = a
		}
		p, q := m.pos(m.CornerVerts[c]), m.pos(m.CornerVerts[d])
		n[0] += (p[1] - q[1]) * (p[2] + q[2])
		n[1] += (p[2] - q[2]) * (p[0] + q[0])
		n[2] += (p[0] - q[0]) * (p[1] + q[1])
	}
	if n = norm3(n); n == ([3]float64{}) {
		return [3]float64{0, 0, 1}
	}
	return n
}

// Shading normals are computed in single precision the way Blender 5.2's are, as its Python API shows them bit for bit: a face's normal by Newell's method, summed from the edge that closes the face and scaled by the reciprocal of its length; a corner's weight the arccosine of the dot product of its two edges, each divided by its length; a vertex or fan the weighted sum of its faces' normals in face order, divided by its length. The welded vertices of an export round normals to four decimals, so a normal one rounding step away from Blender's splits or joins vertices Blender does not. Every product is converted to float32 so that Go does not fuse it into a multiply-add, which would round differently on arm64.

type vec3f = [3]float32

func sub32(a, b vec3f) vec3f { return vec3f{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func dot32(a, b vec3f) float32 {
	return float32(a[0]*b[0]) + float32(a[1]*b[1]) + float32(a[2]*b[2])
}

func len32(a vec3f) float32 { return float32(math.Sqrt(float64(dot32(a, a)))) }

// unit32 divides a by its length, returning zero for a vector too short to have a direction.
func unit32(a vec3f) vec3f {
	if dot32(a, a) <= 1e-35 {
		return vec3f{}
	}
	l := len32(a)
	return vec3f{a[0] / l, a[1] / l, a[2] / l}
}

func (m *Mesh) pos32(v int32) vec3f { return m.Positions[v] }

// shadingFaceNormal is face f's normal as Blender shades with it, +Z for a face with no area.
func (m *Mesh) shadingFaceNormal(f int) vec3f {
	a, b := m.Face(f)
	var n vec3f
	for c := a; c < b; c++ {
		d := c - 1
		if c == a {
			d = b - 1
		}
		p, q := m.pos32(m.CornerVerts[d]), m.pos32(m.CornerVerts[c])
		n[0] += float32((p[1] - q[1]) * (p[2] + q[2]))
		n[1] += float32((p[2] - q[2]) * (p[0] + q[0]))
		n[2] += float32((p[0] - q[0]) * (p[1] + q[1]))
	}
	if dot32(n, n) <= 1e-35 {
		return vec3f{0, 0, 1}
	}
	inv := 1 / len32(n)
	return vec3f{float32(n[0] * inv), float32(n[1] * inv), float32(n[2] * inv)}
}

func (m *Mesh) shadingFaceNormals() []vec3f {
	out := make([]vec3f, m.Faces())
	for f := range out {
		out[f] = m.shadingFaceNormal(f)
	}
	return out
}

// shadingWeight is the weight face c's corner gives its face's normal: the angle between its edges, a right angle where either edge has no length.
func (m *Mesh) shadingWeight(t *corners, c int32) float32 {
	p := m.pos32(m.CornerVerts[c])
	a := unit32(sub32(m.pos32(m.CornerVerts[t.prev[c]]), p))
	b := unit32(sub32(m.pos32(m.CornerVerts[t.next[c]]), p))
	return fastAcos(dot32(a, b))
}

// fastAcos is OpenImageIO's fast_acos (BSD-3-Clause, Copyright Contributors to the OpenImageIO project, src/include/OpenImageIO/fmath.h), within 4.6e-5 of the arccosine, which is the weight Blender's normals show, to the last bit, rather than the exact angle.
func fastAcos(x float32) float32 {
	a := float32(math.Abs(float64(x)))
	m := float32(1)
	if a < 1 {
		// Flushes values too small to matter, as the original does.
		m = 1 - (1 - a)
	}
	p := float32(m * -0.02164095)
	p = float32(m * (0.077980478 + p))
	p = float32(m * (-0.213300989 + p))
	b := float32(float32(math.Sqrt(float64(1-m))) * (1.5707963267 + p))
	if x < 0 {
		return float32(math.Pi) - b
	}
	return b
}

// addWeighted adds n weighted by w to s.
func addWeighted(s *vec3f, n vec3f, w float32) {
	s[0] += float32(n[0] * w)
	s[1] += float32(n[1] * w)
	s[2] += float32(n[2] * w)
}

func f64of32(a vec3f) [3]float64 { return [3]float64{float64(a[0]), float64(a[1]), float64(a[2])} }

// FaceNormals returns every face's unit normal.
func (m *Mesh) FaceNormals() [][3]float32 {
	fn := m.faceNormals()
	out := make([][3]float32, len(fn))
	for i, n := range fn {
		out[i] = [3]float32{float32(n[0]), float32(n[1]), float32(n[2])}
	}
	return out
}

// faceNormals returns every face's unit normal.
func (m *Mesh) faceNormals() [][3]float64 {
	out := make([][3]float64, m.Faces())
	for f := range out {
		out[f] = m.faceNormal(f)
	}
	return out
}

// corners is the mesh's corner topology: each corner's face and its neighbours in the face, and the corners that walk each edge, keyed by the edge's vertices lowest first.
type corners struct {
	face       []int32
	prev, next []int32
	// edges maps an edge to the corners that leave along it, each a corner c whose face goes from c's vertex to next[c]'s.
	edges map[[2]int32][]int32
}

func edgeKey(a, b int32) [2]int32 {
	if a > b {
		a, b = b, a
	}
	return [2]int32{a, b}
}

func (m *Mesh) corners() *corners {
	n := len(m.CornerVerts)
	t := &corners{face: make([]int32, n), prev: make([]int32, n), next: make([]int32, n), edges: make(map[[2]int32][]int32, n)}
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			t.face[c] = int32(f)
			t.next[c], t.prev[c] = int32(c+1), int32(c-1)
			if c+1 == b {
				t.next[c] = int32(a)
			}
			if c == a {
				t.prev[c] = int32(b - 1)
			}
		}
	}
	for c := range n {
		k := edgeKey(m.CornerVerts[c], m.CornerVerts[t.next[c]])
		t.edges[k] = append(t.edges[k], int32(c))
	}
	return t
}

// cornerAngle is the angle face c's corner makes between its two edges, a right angle where either edge has no length, as Blender weighs such a corner of a face with no area.
func (m *Mesh) cornerAngle(t *corners, c int32) float64 {
	p := m.pos(m.CornerVerts[c])
	a := norm3(sub3(m.pos(m.CornerVerts[t.prev[c]]), p))
	b := norm3(sub3(m.pos(m.CornerVerts[t.next[c]]), p))
	return angle3(a, b)
}

// VertexNormals returns each vertex's normal as Blender computes it: its faces' normals weighted by the angle each makes at it, whatever their shading.
func (m *Mesh) VertexNormals() [][3]float32 {
	vn := m.vertexNormals()
	out := make([][3]float32, len(vn))
	for i, n := range vn {
		out[i] = [3]float32{float32(n[0]), float32(n[1]), float32(n[2])}
	}
	return out
}

// vertexNormals returns each vertex's normal: its faces' normals weighted by the angle each makes at it, whatever their shading.
func (m *Mesh) vertexNormals() [][3]float64 {
	t := m.corners()
	fn := m.faceNormals()
	sum := make([][3]float64, len(m.Positions))
	for c, v := range m.CornerVerts {
		sum[v] = add3(sum[v], scale3(fn[t.face[c]], m.cornerAngle(t, int32(c))))
	}
	for v := range sum {
		sum[v] = norm3(sum[v])
		if sum[v] == ([3]float64{}) {
			// A loose vertex points along its position, as Blender's do.
			sum[v] = norm3(m.pos(int32(v)))
		}
	}
	return sum
}

// shadingVertexNormals is vertexNormals in single precision as Blender shades with it, which the vertices it welds depend on; the modifiers keep vertexNormals.
func (m *Mesh) shadingVertexNormals() [][3]float64 {
	t := m.corners()
	fn := m.shadingFaceNormals()
	sum := make([]vec3f, len(m.Positions))
	for c, v := range m.CornerVerts {
		addWeighted(&sum[v], fn[t.face[c]], m.shadingWeight(t, int32(c)))
	}
	out := make([][3]float64, len(sum))
	for v, s := range sum {
		out[v] = f64of32(unit32(s))
	}
	return out
}

// fans groups the corners of a mesh into the fans shading treats as one surface.
type fans struct {
	t *corners
	// fn is each face's shading normal.
	fn []vec3f
	// root is each corner's fan, the union-find parent chain ending at the fan's representative.
	root []int32
	// joins says whether shading continues across each edge.
	joins map[[2]int32]bool
	flat  []bool
}

func (fs *fans) find(c int32) int32 {
	for fs.root[c] != c {
		fs.root[c] = fs.root[fs.root[c]]
		c = fs.root[c]
	}
	return c
}

// newFans splits the corners into fans: sharp says whether sharp edges and flat faces split them, and autoSmooth, when positive, is the angle (radians) between faces past which an edge splits them.
func (m *Mesh) newFans(sharp bool, autoSmooth float64) *fans {
	t := m.corners()
	fs := &fans{t: t, fn: m.shadingFaceNormals(), root: make([]int32, len(m.CornerVerts)), joins: make(map[[2]int32]bool, len(t.edges)), flat: make([]bool, m.Faces())}
	for c := range fs.root {
		fs.root[c] = int32(c)
	}
	if m.SharpFaces != nil {
		copy(fs.flat, m.SharpFaces)
	}
	marked := map[[2]int32]bool{}
	if sharp && m.SharpEdges != nil {
		for e, s := range m.SharpEdges {
			if s && e < len(m.Edges) {
				marked[edgeKey(m.Edges[e][0], m.Edges[e][1])] = true
			}
		}
	}
	for k, uses := range t.edges {
		if len(uses) != 2 {
			continue
		}
		c1, c2 := uses[0], uses[1]
		f1, f2 := t.face[c1], t.face[c2]
		// The two faces must walk the edge in opposite directions.
		if m.CornerVerts[c1] != m.CornerVerts[t.next[c2]] {
			continue
		}
		if sharp && (marked[k] || fs.flat[f1] || fs.flat[f2]) {
			continue
		}
		if autoSmooth > 0 && angle3(f64of32(fs.fn[f1]), f64of32(fs.fn[f2])) > autoSmooth {
			continue
		}
		fs.joins[k] = true
		fs.union(c1, t.next[c2])
		fs.union(t.next[c1], c2)
	}
	return fs
}

func (fs *fans) union(a, b int32) {
	ra, rb := fs.find(a), fs.find(b)
	if ra != rb {
		fs.root[max(ra, rb)] = min(ra, rb)
	}
}

// CornerNormals returns the normal Blender shades each corner with, for a mesh written by the given Blender version: by the mesh's faces, flat faces and sharp edges, the auto smooth of meshes from before 4.1 and the custom normals.
func (m *Mesh) CornerNormals(version int) [][3]float32 {
	out := make([][3]float32, len(m.CornerVerts))
	if m.Faces() == 0 {
		return out
	}
	modern := version >= 401
	if len(m.CustomNormals) == len(m.CornerVerts) && (modern || m.AutoSmooth) {
		for c, n := range m.CustomNormals {
			u := norm3([3]float64{float64(n[0]), float64(n[1]), float64(n[2])})
			out[c] = [3]float32{float32(u[0]), float32(u[1]), float32(u[2])}
		}
		return out
	}
	var normals [][3]float64
	if (!modern && !m.AutoSmooth) || (modern && !m.splitsShading()) {
		normals = m.vertexShading()
	} else {
		angle := 0.0
		if !modern {
			angle = m.AutoSmoothAngle
			// An angle of 180 degrees or more splits nothing by angle.
			if angle >= math.Pi {
				angle = 0
			}
		}
		normals = m.fanNormals(m.newFans(true, angle))
	}
	for c, n := range normals {
		out[c] = [3]float32{float32(n[0]), float32(n[1]), float32(n[2])}
	}
	return out
}

// splitsShading reports whether anything in the mesh splits its shading: a flat face, a sharp edge or custom normals stored in fan space.
// SplitsShading reports whether anything splits the mesh's shading at its corners: a flat face, a sharp edge or custom normals, so Blender gives its corners normals of their own rather than its vertices'.
func (m *Mesh) SplitsShading() bool { return m.splitsShading() }

func (m *Mesh) splitsShading() bool {
	return slices.Contains(m.SharpFaces, true) || slices.Contains(m.SharpEdges, true) || len(m.CustomNormalData) == len(m.CornerVerts)
}

// vertexShading shades a flat face's corners with the face's normal and every other corner with its vertex's, as Blender does for a mesh from before 4.1 without auto smooth and for a later mesh with nothing that splits its shading.
func (m *Mesh) vertexShading() [][3]float64 {
	vn := m.shadingVertexNormals()
	out := make([][3]float64, len(m.CornerVerts))
	for f := range m.Faces() {
		a, b := m.Face(f)
		flat := m.SharpFaces != nil && m.SharpFaces[f]
		var n [3]float64
		if flat {
			n = f64of32(m.shadingFaceNormal(f))
		}
		for c := a; c < b; c++ {
			if flat {
				out[c] = n
			} else {
				out[c] = vn[m.CornerVerts[c]]
			}
		}
	}
	return out
}

// fanNormals shades each corner with its fan's normal, or its face's for a flat face, then applies the custom normals stored in fan space, a flat face's included.
func (m *Mesh) fanNormals(fs *fans) [][3]float64 {
	t := fs.t
	sum := make([]vec3f, len(m.CornerVerts))
	for c := range m.CornerVerts {
		addWeighted(&sum[fs.find(int32(c))], fs.fn[t.face[c]], m.shadingWeight(t, int32(c)))
	}
	out := make([][3]float64, len(m.CornerVerts))
	for c := range m.CornerVerts {
		f := t.face[c]
		n := unit32(sum[fs.find(int32(c))])
		if fs.flat[f] || n == (vec3f{}) {
			n = fs.fn[f]
		}
		out[c] = f64of32(n)
	}
	if len(m.CustomNormalData) == len(m.CornerVerts) {
		m.decodeCustomNormals(fs, out)
	}
	return out
}

// decodeCustomNormals replaces each corner's normal by the custom normal stored for it relative to its fan, a flat face's corner being a fan of its own, as Blender 5.2 shades one: all of a fan's corners with the normal of the mean of their pairs, zero pairs included and each component truncated toward zero.
func (m *Mesh) decodeCustomNormals(fs *fans, normals [][3]float64) {
	done := make([]bool, len(m.CornerVerts))
	for c := range m.CornerVerts {
		if done[c] {
			continue
		}
		fan, closed := m.fanOrder(fs, int32(c))
		var sum [2]int
		for _, d := range fan {
			done[d] = true
			sum[0] += int(m.CustomNormalData[d][0])
			sum[1] += int(m.CustomNormalData[d][1])
		}
		n := m.fanSpace(fs, fan, closed, normals[fan[0]]).decode([2]int16{int16(sum[0] / len(fan)), int16(sum[1] / len(fan))})
		for _, d := range fan {
			normals[d] = n
		}
	}
}

// fanOrder returns the corners of c's fan in the order they turn about the vertex, and whether the fan closes on itself: from the corner whose outgoing edge bounds the fan for an open fan, else from the fan's lowest corner, each next corner across the previous one's incoming edge.
func (m *Mesh) fanOrder(fs *fans, c int32) ([]int32, bool) {
	t := fs.t
	// across returns the corner of the same vertex on the other side of corner d's incoming edge, -1 where shading does not continue.
	across := func(d int32) int32 {
		p := t.prev[d]
		k := edgeKey(m.CornerVerts[p], m.CornerVerts[d])
		if !fs.joins[k] {
			return -1
		}
		for _, e := range t.edges[k] {
			if e != p {
				return e
			}
		}
		return -1
	}
	// back returns the corner whose incoming edge is corner d's outgoing edge, -1 where shading does not continue.
	back := func(d int32) int32 {
		k := edgeKey(m.CornerVerts[d], m.CornerVerts[t.next[d]])
		if !fs.joins[k] {
			return -1
		}
		for _, e := range t.edges[k] {
			if e != d {
				return t.next[e]
			}
		}
		return -1
	}
	// Walk back to the fan's start; a closed fan comes round again and starts at its lowest corner.
	start, lowest := c, c
	for {
		b := back(start)
		if b < 0 {
			break
		}
		if b == c {
			start = lowest
			break
		}
		start = b
		lowest = min(lowest, b)
	}
	fan := []int32{start}
	for d := across(start); d >= 0; d = across(d) {
		if d == start {
			return fan, true
		}
		fan = append(fan, d)
	}
	return fan, false
}

// fanSpace is the frame a fan's custom normals are stored in.
//
// Blender has no frame for a fan whose first edge, or an open fan's last edge, lies along the pole or against it (a cosine within 1e-4 of 1), nor for one whose face normals cancel out: it shades the first with zero normals and the second with normals shorter than a unit, whatever pair is stored. glTF requires unit normals, so kiln deliberately differs there: it decodes the pair in the frame the edges still give, about the first corner's face normal where the faces' cancel out.
type fanSpace struct {
	pole, x, y [3]float64
	// polar is the mean angle between the pole and the fan's edges; span the angle the fan turns through about the pole from its first edge to its last.
	polar, span float64
}

func (m *Mesh) fanSpace(fs *fans, fan []int32, closed bool, pole [3]float64) fanSpace {
	t := fs.t
	v := m.pos(m.CornerVerts[fan[0]])
	dir := func(c int32) [3]float64 { return norm3(sub3(m.pos(m.CornerVerts[c]), v)) }
	first := dir(t.next[fan[0]])
	edges := [][3]float64{first}
	for _, d := range fan {
		edges = append(edges, dir(t.prev[d]))
	}
	last := edges[len(edges)-1]
	// The last incoming edge is the first edge again in a closed fan and in an open one around a vertex where a single sharp edge ends. Such a fan turns a full turn and counts that edge once.
	full := closed || m.CornerVerts[t.next[fan[0]]] == m.CornerVerts[t.prev[fan[len(fan)-1]]]
	if full {
		edges = edges[:len(edges)-1]
	}
	sp := fanSpace{pole: pole, span: 2 * math.Pi}
	// Blender measures the polar angle and the span with the same arccosine as its corner weights (fastAcos), which the normals it decodes show.
	for _, e := range edges {
		sp.polar += fastAngle(pole, e)
	}
	sp.polar /= float64(len(edges))
	sp.x = norm3(sub3(first, scale3(pole, dot3(first, pole))))
	sp.y = cross3(pole, sp.x)
	if !full {
		// The span is the angle from the first edge to the last about the pole, a right angle when the last edge has no length and a full turn when the two edges all but align, however narrow the fan between them.
		l := norm3(sub3(last, scale3(pole, dot3(last, pole))))
		if dot32(vec3f32(sp.x), vec3f32(l)) < alignedCos {
			sp.span = fastAngle(sp.x, l)
			if dot3(l, sp.y) < 0 {
				sp.span = 2*math.Pi - sp.span
			}
		}
	}
	return sp
}

// fastAngle is the angle between unit vectors a and b by fastAcos, their dot product taken in single precision as Blender takes it, so that a normal on the pole stores as on it.
func fastAngle(a, b [3]float64) float64 {
	return float64(fastAcos(dot32(vec3f32(a), vec3f32(b))))
}

func vec3f32(a [3]float64) vec3f { return vec3f{float32(a[0]), float32(a[1]), float32(a[2])} }

// alignedCos is the cosine from which Blender takes two directions about the pole as one, about 0.81 degrees apart.
const alignedCos = 1 - 1e-4

// decode turns a stored pair into a normal. In a space whose first edge has no length, and so no azimuth, Blender's normal is the pole scaled by the cosine of the polar angle, shorter than a unit normal, which decode returns too.
func (sp fanSpace) decode(d [2]int16) [3]float64 {
	if d == [2]int16{} {
		return sp.pole
	}
	a, b := float64(d[0])/32767, float64(d[1])/32767
	theta := a * sp.polar
	if a < 0 {
		theta = 2*math.Pi + a*(2*math.Pi-sp.polar)
	}
	phi := b * sp.span
	if b < 0 {
		phi = b * (2*math.Pi - sp.span)
	}
	if sp.x == ([3]float64{}) {
		return scale3(sp.pole, math.Cos(theta))
	}
	side := add3(scale3(sp.x, math.Cos(phi)), scale3(sp.y, math.Sin(phi)))
	return norm3(add3(scale3(sp.pole, math.Cos(theta)), scale3(side, math.Sin(theta))))
}

// encode turns direction n into the pair stored for it, a 16-bit fraction of the fan's polar angle and of the turn about the pole, an azimuth within about 0.014 radians (a cosine within 1e-4) of the first edge's taken as on it and one just past the last edge's, by no more than rounding, on that. The polar angle is the arccosine of n's component along the pole, so a vector shorter than unit length, such as a mean of unit normals, stores further from the pole than its direction.
func (sp fanSpace) encode(n [3]float64) [2]int16 {
	quantize := func(x float64) int16 { return int16(math.Round(max(-1, min(1, x)) * 32767)) }
	// Blender measures both angles with fastAcos, as the pairs it stores show.
	theta := fastAngle(sp.pole, n)
	l := norm3(sub3(n, scale3(sp.pole, dot3(n, sp.pole))))
	phi := 0.0
	if c := dot3(l, sp.x); l != ([3]float64{}) && c < alignedCos {
		phi = float64(fastAcos(float32(c)))
		if dot3(l, sp.y) < 0 {
			phi = 2*math.Pi - phi
		}
	}
	// The span of an open fan is an arccosine, good only to about 3e-8 radians near a half turn, so an azimuth less than spanSlack past it is on the last edge, as Blender stores a normal along the last edge of a fan whose two sides are opposite. Without it, the sign of a rounding error decides between the two ends of the turn, and arm64's fused multiply-adds round it the other way from amd64.
	if phi > sp.span && phi-sp.span < spanSlack {
		phi = sp.span
	}
	a := theta / sp.polar
	if theta > sp.polar {
		a = (theta - 2*math.Pi) / (2*math.Pi - sp.polar)
	}
	b := phi / sp.span
	if phi > sp.span {
		b = (phi - 2*math.Pi) / (2*math.Pi - sp.span)
	}
	if quantize(a) == 0 {
		// A normal that rounds onto the pole has no azimuth.
		return [2]int16{}
	}
	return [2]int16{quantize(a), quantize(b)}
}

// spanSlack is how far, in radians, an azimuth may pass a fan's span and still be taken as on its last edge: well above the arccosine's rounding error and a hundredth of the 16-bit step of a half turn.
const spanSlack = 1e-6

// tangentSpaceCos is the cosine below which two custom normals of a fan are told apart, about 0.81 degrees.
const tangentSpaceCos = 1 - 1e-4

// TangentSpaceNormals stores normals, one per corner, as Blender 5.2's Set Mesh Normal node does in Tangent Space mode, observed through its Python API: it returns the pair each corner keeps in its fan's frame and the mesh's sharp edges with the edges it marks to split fans whose corners ask for different normals.
//
// A zero normal stands for the corner's own shading normal and every other one is normalised. Each fan of the mesh as it shades without custom normals is walked from its last corner back to its first (from the lowest corner for a closed fan, as fanOrder orders them), and a corner whose normal is not within tangentSpaceCos of the one that started its run starts a new run behind an edge marked sharp. When the last run's normal is not within it of the first's either, a closed fan is also split at the edge that closes it, and an open fan at the edge after the corner it started from. Each fan of the split mesh then stores the mean of its corners' normals.
func (m *Mesh) TangentSpaceNormals(normals [][3]float32) ([][2]int16, []bool) {
	plain := *m
	plain.CustomNormals, plain.CustomNormalData = nil, nil
	fs := plain.newFans(true, 0)
	shading := plain.fanNormals(fs)
	unit := make([][3]float64, len(m.CornerVerts))
	for c := range unit {
		unit[c] = norm3(f64(normals[c]))
		if unit[c] == ([3]float64{}) {
			unit[c] = shading[c]
		}
	}
	edgeIndex := make(map[[2]int32]int, len(m.Edges))
	for e, v := range m.Edges {
		edgeIndex[edgeKey(v[0], v[1])] = e
	}
	sharp := make([]bool, len(m.Edges))
	copy(sharp, m.SharpEdges)
	t := fs.t
	// split marks the edge between corner d of a fan and the corner after it, the edge d's incoming side lies on.
	split := func(d int32) {
		if e, ok := edgeIndex[edgeKey(m.CornerVerts[t.prev[d]], m.CornerVerts[d])]; ok {
			sharp[e] = true
		}
	}
	done := make([]bool, len(m.CornerVerts))
	for c := range m.CornerVerts {
		if done[c] {
			continue
		}
		fan, closed := plain.fanOrder(fs, int32(c))
		for _, d := range fan {
			done[d] = true
		}
		n := len(fan)
		first := unit[fan[n-1]]
		ref, runs := first, 1
		for i := n - 2; i >= 0; i-- {
			if dot3(ref, unit[fan[i]]) < tangentSpaceCos {
				split(fan[i])
				ref = unit[fan[i]]
				runs++
			}
		}
		if runs > 1 && dot3(ref, first) < tangentSpaceCos {
			if closed {
				split(fan[n-1])
			} else {
				split(fan[n-2])
			}
		}
	}
	plain.SharpEdges = sharp
	fs = plain.newFans(true, 0)
	shading = plain.fanNormals(fs)
	out := make([][2]int16, len(m.CornerVerts))
	clear(done)
	for c := range m.CornerVerts {
		if done[c] {
			continue
		}
		fan, closed := plain.fanOrder(fs, int32(c))
		var mean [3]float64
		for _, d := range fan {
			done[d] = true
			mean = add3(mean, unit[d])
		}
		mean = scale3(mean, 1/float64(len(fan)))
		sp := plain.fanSpace(fs, fan, closed, shading[fan[0]])
		code := sp.encode(mean)
		for _, d := range fan {
			out[d] = code
		}
	}
	return out, sharp
}

// FanAverage returns the per-corner normals n averaged over each fan of corners that shades as one surface (split by sharp edges and flat faces), as Blender keeps custom normals: one per fan.
func (m *Mesh) FanAverage(n [][3]float32) [][3]float32 {
	fs := m.newFans(true, 0)
	sum := make([][3]float64, len(m.CornerVerts))
	for c := range m.CornerVerts {
		r := fs.find(int32(c))
		sum[r] = add3(sum[r], [3]float64{float64(n[c][0]), float64(n[c][1]), float64(n[c][2])})
	}
	out := make([][3]float32, len(m.CornerVerts))
	for c := range out {
		u := norm3(sum[fs.find(int32(c))])
		out[c] = [3]float32{float32(u[0]), float32(u[1]), float32(u[2])}
	}
	return out
}
