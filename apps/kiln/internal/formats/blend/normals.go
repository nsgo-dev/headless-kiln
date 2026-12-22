package blend

import "math"

// CornerNormals returns the normal of each corner as Blender shades the mesh, ported from Blender's normals_calc_corners (blenkernel/intern/mesh_normals.cc): around each vertex the corners form smooth fans, which sharp edges, flat faces, boundaries, edges of three or more faces and edges between oppositely wound faces break, and every corner of a fan takes the fan's normal, its faces' normals weighted by their corner angles (a lone corner takes its face's normal). For a mesh from before 4.1 with auto smooth, edges whose faces meet at more than its angle are sharp too; a mesh from before 4.1 without auto smooth shades every smooth corner by its vertex's normal and ignores sharp edges and custom normals, as that Blender did. Custom normals turn each fan's normal as Blender decodes them in the fan's space; free custom normals are returned as they are.
func (m *Mesh) CornerNormals(version int) [][3]float32 {
	if m.CustomNormals != nil {
		return m.CustomNormals
	}
	nc := len(m.CornerVerts)
	nf := m.Faces()
	pos := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		pos[i] = [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
	}
	faceN := make([][3]float64, nf)
	faceOf := make([]int32, nc)
	for f := range nf {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			faceOf[c] = int32(f)
		}
		faceN[f] = m.faceNormal(a, b)
	}
	sharpFace := func(f int32) bool { return m.SharpFaces != nil && m.SharpFaces[f] }
	out := make([][3]float32, nc)
	// set stores a corner's normal, normalised; a fan whose faces cancel out, which Blender leaves without a normal, takes the corner's face's.
	set := func(c int, n [3]float64) {
		if n = norm3(n); n == ([3]float64{}) {
			n = faceN[faceOf[c]]
		}
		out[c] = [3]float32{float32(n[0]), float32(n[1]), float32(n[2])}
	}
	prevC := func(c int) int {
		a, b := m.Face(int(faceOf[c]))
		return a + (c-a+b-a-1)%(b-a)
	}
	nextC := func(c int) int {
		a, b := m.Face(int(faceOf[c]))
		return a + (c-a+1)%(b-a)
	}
	if version < 401 && !m.AutoSmooth {
		vn := make([][3]float64, len(pos))
		for c, v := range m.CornerVerts {
			d0 := norm3(sub3(pos[m.CornerVerts[prevC(c)]], pos[v]))
			d1 := norm3(sub3(pos[m.CornerVerts[nextC(c)]], pos[v]))
			vn[v] = add3(vn[v], scale3(faceN[faceOf[c]], safeAcos(dot3(d0, d1))))
		}
		for c, v := range m.CornerVerts {
			if sharpFace(faceOf[c]) {
				set(c, faceN[faceOf[c]])
			} else {
				set(c, norm3(vn[v]))
			}
		}
		return out
	}
	sharpEdge := m.cornerEdgeSharpness(faceN, faceOf, nextC)
	// The faces around each vertex, in face order, as Blender's vertex to face map lists them.
	vertFaces := make([][]int32, len(pos))
	for f := range nf {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			v := m.CornerVerts[c]
			if l := vertFaces[v]; len(l) == 0 || l[len(l)-1] != int32(f) {
				vertFaces[v] = append(vertFaces[v], int32(f))
			}
		}
	}
	type cornerInfo struct {
		face, corner, prev, next int
		edgePrev, edgeNext       int
	}
	const (
		edgeUnset = iota
		edgeOne
		edgeTwo
		edgeSharp
	)
	type edgeInfo struct {
		state  int
		c1, c2 int
		toward bool
	}
	var (
		infos   []cornerInfo
		others  []int32
		edges   []edgeInfo
		dirs    [][3]float64
		visited []bool
		fan     []int
	)
	for v := range pos {
		faces := vertFaces[v]
		if len(faces) == 0 {
			continue
		}
		infos = infos[:0]
		for _, f := range faces {
			a, b := m.Face(int(f))
			c := a
			for c < b && m.CornerVerts[c] != int32(v) {
				c++
			}
			infos = append(infos, cornerInfo{face: int(f), corner: c, prev: prevC(c), next: nextC(c)})
		}
		others = others[:0]
		local := func(w int32) int {
			for i, o := range others {
				if o == w {
					return i
				}
			}
			others = append(others, w)
			return len(others) - 1
		}
		for i := range infos {
			infos[i].edgePrev = local(m.CornerVerts[infos[i].prev])
			infos[i].edgeNext = local(m.CornerVerts[infos[i].next])
		}
		edges = append(edges[:0], make([]edgeInfo, len(others))...)
		add := func(lc, edgeCorner int, toward bool, e *edgeInfo) {
			switch e.state {
			case edgeUnset:
				if sharpEdge[edgeCorner] {
					e.state = edgeSharp
					return
				}
				*e = edgeInfo{state: edgeOne, c1: lc, toward: toward}
			case edgeOne:
				if e.toward == toward {
					e.state = edgeSharp
					return
				}
				e.state, e.c2 = edgeTwo, lc
			default:
				e.state = edgeSharp
			}
		}
		for lc, in := range infos {
			if sharpFace(int32(in.face)) {
				edges[in.edgePrev].state = edgeSharp
				edges[in.edgeNext].state = edgeSharp
				continue
			}
			// The previous edge is the previous corner's, winding towards the vertex; the next edge is this corner's.
			add(lc, in.prev, true, &edges[in.edgePrev])
			add(lc, in.corner, false, &edges[in.edgeNext])
		}
		dirs = dirs[:0]
		for _, o := range others {
			dirs = append(dirs, norm3(sub3(pos[o], pos[v])))
		}
		visited = append(visited[:0], make([]bool, len(infos))...)
		count, start := 0, 0
		other := func(e edgeInfo, cur int) int {
			if cur == e.c1 {
				return e.c2
			}
			return e.c1
		}
		for {
			fan = append(fan[:0], start)
			cyclic := false
			cur, le := start, infos[start].edgeNext
			for edges[le].state == edgeTwo {
				cur = other(edges[le], cur)
				if cur == start {
					cyclic = true
					break
				}
				fan = append(fan, cur)
				le = infos[cur].edgeNext
			}
			for i, j := 0, len(fan)-1; i < j; i, j = i+1, j-1 {
				fan[i], fan[j] = fan[j], fan[i]
			}
			if cyclic {
				// Blender rotates a closed fan to start at its lowest corner.
				lo := 0
				for i := range fan {
					if infos[fan[i]].corner < infos[fan[lo]].corner {
						lo = i
					}
				}
				fan = append(fan[lo:], fan[:lo]...)
			} else {
				cur, le = start, infos[start].edgePrev
				for edges[le].state == edgeTwo {
					cur = other(edges[le], cur)
					fan = append(fan, cur)
					le = infos[cur].edgePrev
				}
			}
			var n [3]float64
			if len(fan) == 1 {
				n = faceN[infos[fan[0]].face]
			} else {
				for _, lc := range fan {
					in := infos[lc]
					n = add3(n, scale3(faceN[in.face], safeAcos(dot3(dirs[in.edgePrev], dirs[in.edgeNext]))))
				}
				n = norm3(n)
			}
			if m.CustomNormalData != nil {
				first, last := infos[fan[0]].edgeNext, infos[fan[len(fan)-1]].edgePrev
				var fanDirs [][3]float64
				if len(fan) > 1 {
					for _, lc := range fan {
						fanDirs = append(fanDirs, dirs[infos[lc].edgeNext])
					}
					if last != first {
						fanDirs = append(fanDirs, dirs[last])
					}
				}
				var sum [2]int
				for _, lc := range fan {
					d := m.CustomNormalData[infos[lc].corner]
					sum[0] += int(d[0])
					sum[1] += int(d[1])
				}
				n = fanSpace(n, dirs[first], dirs[last], fanDirs).decode([2]int16{int16(sum[0] / len(fan)), int16(sum[1] / len(fan))})
			}
			for _, lc := range fan {
				set(infos[lc].corner, n)
				visited[lc] = true
			}
			count += len(fan)
			for start < len(visited) && visited[start] {
				start++
			}
			if count >= len(infos) || start == len(visited) {
				break
			}
		}
	}
	return out
}

// cornerEdgeSharpness returns, for each corner, whether the edge from it to the next corner is sharp: marked sharp, or for a mesh with auto smooth from before 4.1, between two faces further apart than its angle.
func (m *Mesh) cornerEdgeSharpness(faceN [][3]float64, faceOf []int32, nextC func(int) int) []bool {
	out := make([]bool, len(m.CornerVerts))
	type key [2]int32
	if m.SharpEdges != nil {
		sharp := map[key]bool{}
		for i, e := range m.Edges {
			if i < len(m.SharpEdges) && m.SharpEdges[i] {
				sharp[key{min(e[0], e[1]), max(e[0], e[1])}] = true
			}
		}
		for c, v := range m.CornerVerts {
			w := m.CornerVerts[nextC(c)]
			out[c] = sharp[key{min(v, w), max(v, w)}]
		}
	}
	if m.AutoSmooth {
		cosLimit := math.Cos(m.AutoSmoothAngle)
		faces := map[key][]int32{}
		for c, v := range m.CornerVerts {
			w := m.CornerVerts[nextC(c)]
			k := key{min(v, w), max(v, w)}
			faces[k] = append(faces[k], faceOf[c])
		}
		for c, v := range m.CornerVerts {
			w := m.CornerVerts[nextC(c)]
			if fs := faces[key{min(v, w), max(v, w)}]; len(fs) == 2 && dot3(faceN[fs[0]], faceN[fs[1]]) < cosLimit {
				out[c] = true
			}
		}
	}
	return out
}

// faceNormal is Blender's face_normal_calc, in single precision as Blender computes it so that a nearly degenerate face is degenerate here too: a triangle's edge cross product, a quad's diagonal cross product or a larger face's Newell normal, and +Z for a degenerate face.
func (m *Mesh) faceNormal(a, b int) [3]float64 {
	p := func(i int) [3]float32 { return m.Positions[m.CornerVerts[a+i]] }
	// Each product is rounded to float32 before it is summed, so that Go does not fuse it into a multiply-add.
	cross := func(u, v [3]float32) [3]float32 {
		return [3]float32{
			float32(u[1]*v[2]) - float32(u[2]*v[1]),
			float32(u[2]*v[0]) - float32(u[0]*v[2]),
			float32(u[0]*v[1]) - float32(u[1]*v[0]),
		}
	}
	sub := func(u, v [3]float32) [3]float32 { return [3]float32{u[0] - v[0], u[1] - v[1], u[2] - v[2]} }
	var n [3]float32
	switch k := b - a; k {
	case 3:
		n = cross(sub(p(0), p(1)), sub(p(1), p(2)))
	case 4:
		n = cross(sub(p(0), p(2)), sub(p(1), p(3)))
	default:
		prev := p(k - 1)
		for i := range k {
			cur := p(i)
			n[0] += float32((prev[1] - cur[1]) * (prev[2] + cur[2]))
			n[1] += float32((prev[2] - cur[2]) * (prev[0] + cur[0]))
			n[2] += float32((prev[0] - cur[0]) * (prev[1] + cur[1]))
			prev = cur
		}
	}
	d := float32(n[0]*n[0]) + float32(n[1]*n[1]) + float32(n[2]*n[2])
	if d <= 1e-35 {
		return [3]float64{0, 0, 1}
	}
	l := float32(math.Sqrt(float64(d)))
	return [3]float64{float64(n[0] / l), float64(n[1] / l), float64(n[2] / l)}
}

// normalSpace is Blender's corner fan space (CornerNormalSpace): the fan's normal, a reference direction in its plane and the direction orthogonal to both, and the reference angles custom normal data is scaled by.
type normalSpace struct {
	lnor, ref, ortho [3]float64
	alpha, beta      float64
}

// trigoThreshold is Blender's LNOR_SPACE_TRIGO_THRESHOLD.
const trigoThreshold = 1 - 1e-4

// fanSpace is Blender's corner_fan_space_define.
func fanSpace(lnor, vecRef, vecOther [3]float64, edgeDirs [][3]float64) normalSpace {
	s := normalSpace{lnor: lnor}
	dtpRef, dtpOther := dot3(vecRef, lnor), dot3(vecOther, lnor)
	if math.Abs(dtpRef) >= trigoThreshold || math.Abs(dtpOther) >= trigoThreshold {
		return s
	}
	if len(edgeDirs) > 0 {
		var a float64
		for _, d := range edgeDirs {
			a += safeAcos(dot3(d, lnor))
		}
		s.alpha = a / float64(len(edgeDirs))
	} else {
		s.alpha = (safeAcos(dtpRef) + safeAcos(dtpOther)) / 2
	}
	s.ref = norm3(sub3(vecRef, scale3(lnor, dtpRef)))
	s.ortho = norm3(cross3(lnor, s.ref))
	other := norm3(sub3(vecOther, scale3(lnor, dtpOther)))
	s.beta = 2 * math.Pi
	if dtp := dot3(s.ref, other); dtp < trigoThreshold {
		s.beta = safeAcos(dtp)
		if dot3(s.ortho, other) < 0 {
			s.beta = 2*math.Pi - s.beta
		}
	}
	return s
}

// decode is Blender's corner_space_custom_data_to_normal: the custom normal data, scaled by the space's reference angles, turned from the fan's normal.
func (s normalSpace) decode(d [2]int16) [3]float64 {
	if d[0] == 0 || s.alpha == 0 || s.beta == 0 {
		return s.lnor
	}
	const pi2 = 2 * math.Pi
	af := float64(d[0]) / 32767
	alpha := s.alpha * af
	if af <= 0 {
		alpha = (pi2 - s.alpha) * af
	}
	n := scale3(s.lnor, math.Cos(alpha))
	bf := float64(d[1]) / 32767
	if bf == 0 {
		return add3(n, scale3(s.ref, math.Sin(alpha)))
	}
	beta := s.beta * bf
	if bf <= 0 {
		beta = (pi2 - s.beta) * bf
	}
	sa := math.Sin(alpha)
	n = add3(n, scale3(s.ref, sa*math.Cos(beta)))
	return add3(n, scale3(s.ortho, sa*math.Sin(beta)))
}

func safeAcos(x float64) float64 { return math.Acos(max(-1, min(1, x))) }

func sub3(a, b [3]float64) [3]float64           { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func add3(a, b [3]float64) [3]float64           { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func scale3(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }
func dot3(a, b [3]float64) float64              { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// norm3 normalises a, returning zero for a zero vector as Blender's normalize does, so a degenerate face or edge weighs nothing.
func norm3(a [3]float64) [3]float64 {
	// Blender's single-precision normalize gives zero below this squared length.
	d := dot3(a, a)
	if d <= 1e-35 {
		return [3]float64{}
	}
	return scale3(a, 1/math.Sqrt(d))
}
