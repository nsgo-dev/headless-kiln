package blendgen

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Wireframe modifier flags.
const (
	wireInvert   = 1
	wireReplace  = 2
	wireBoundary = 4
	wireEven     = 8
	wireRelative = 16
	wireCrease   = 32
)

// Wireframe is Blender's Wireframe modifier: every face becomes a frame along its edges. Each vertex of a face splits into two along its normal, the thickness apart and shifted by the offset (from -1, all below, to 1, all above), and each corner of each face gets a vertex inset from its two edges by half the thickness (along the corner's bisector, or at that distance from both edges with Even Thickness), shifted by the offset along the face's normal. Each edge of each face then has two quads, from its corners' inset vertices to the split vertices below and above. With Boundary, edges of a single face also get a vertex outset from each of their vertices and two quads closing the frame there.
//
// The thickness scales by each vertex's weight in the vertex group (from the factor up to 1) and, with Relative, by the mean length of its edges. Each frame face takes its face's flat shading, UVs at the corners they come from and material slot, moved up by the material offset within the object's slots; Crease Edges creases the edges from each inset or outset vertex to the split ones. Without Replace Original the original mesh comes first and the frame after it; vertices on no face are left out of the frame.
func Wireframe(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	thick, offset, groupFactor := v.Float("offset"), v.Float("offset_fac"), v.Float("offset_fac_vg")
	matOffset := int32(v.Int("mat_ofs"))
	n := len(m.Positions)
	pos := make([]vec3, n)
	for i, p := range m.Positions {
		pos[i] = f64(p)
	}

	// Each vertex's thickness.
	thickness := make([]float64, n)
	weights := groupWeights(o, m, v.String("defgrp_name"), flag&wireInvert != 0)
	var edgeSum []float64
	var edgeCount []int
	if flag&wireRelative != 0 {
		edgeSum, edgeCount = make([]float64, n), make([]int, n)
		for _, e := range meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges) {
			l := len3(sub3(pos[e[0]], pos[e[1]]))
			for _, i := range e {
				edgeSum[i] += l
				edgeCount[i]++
			}
		}
	}
	for i := range thickness {
		thickness[i] = thick
		if weights != nil {
			thickness[i] *= groupFactor + (1-groupFactor)*weights[i]
		}
		if edgeCount != nil && edgeCount[i] > 0 {
			thickness[i] *= edgeSum[i] / float64(edgeCount[i])
		}
	}

	// Edges of a single face.
	faceCount := map[[2]int32]int{}
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			faceCount[blend.EdgeKey(m.CornerVerts[c], m.CornerVerts[a+(c-a+1)%(b-a)])]++
		}
	}

	// The outward directions of each vertex's edges of a single face, square to the edge in its face's plane.
	outward := map[int32][]vec3{}
	if flag&wireBoundary != 0 {
		for f := range m.Faces() {
			a, b := m.Face(f)
			corners := m.CornerVerts[a:b]
			nf := faceNormal(m.Positions, corners)
			for i, c := range corners {
				next := corners[(i+1)%len(corners)]
				if faceCount[blend.EdgeKey(c, next)] == 1 {
					o := norm3(cross3(sub3(pos[next], pos[c]), nf))
					outward[c] = append(outward[c], o)
					outward[next] = append(outward[next], o)
				}
			}
		}
	}

	d := blend.Derived{}
	addVert := func(src int32, p vec3) int32 {
		d.Verts = append(d.Verts, src)
		d.Positions = append(d.Positions, f32(p))
		return int32(len(d.Verts) - 1)
	}
	replace := flag&wireReplace != 0
	if !replace {
		for i, p := range pos {
			addVert(int32(i), p)
		}
	}
	normals := m.VertexNormals()
	used := make([]bool, n)
	for _, c := range m.CornerVerts {
		used[c] = true
	}
	below, above := make([]int32, n), make([]int32, n)
	for i := range n {
		if !used[i] {
			continue
		}
		nv, h := f64(normals[i]), thickness[i]/2
		below[i] = addVert(int32(i), add3(pos[i], scale3(nv, h*(offset-1))))
		above[i] = addVert(int32(i), add3(pos[i], scale3(nv, h*(offset+1))))
	}

	type quad struct {
		v, src [4]int32
		face   int32
		crease [4]bool // crease[i] creases the edge from corner i to the next
	}
	var quads []quad
	outset := make([]int32, n)
	for i := range outset {
		outset[i] = -1
	}
	for f := range m.Faces() {
		a, b := m.Face(f)
		k := b - a
		corners := m.CornerVerts[a:b]
		nf := faceNormal(m.Positions, corners)
		inset := make([]int32, k)
		for i := range k {
			c := corners[i]
			prev, next := corners[(i+k-1)%k], corners[(i+1)%k]
			toNext, toPrev := norm3(sub3(pos[next], pos[c])), norm3(sub3(pos[prev], pos[c]))
			in := norm3(add3(toNext, toPrev))
			if left := cross3(nf, toNext); in == (vec3{}) {
				in = norm3(left)
			} else if dot3(in, left) < 0 {
				in = scale3(in, -1)
			}
			dist := thickness[c] / 2
			if flag&wireEven != 0 {
				if s := len3(sub3(toNext, toPrev)) / 2; s > 1e-6 {
					dist /= s
				}
			}
			inset[i] = addVert(c, add3(add3(pos[c], scale3(in, dist)), scale3(f64(normals[c]), offset*thickness[c]/2)))
			if flag&wireBoundary != 0 && faceCount[blend.EdgeKey(c, next)] == 1 {
				for _, u := range [2]int32{c, next} {
					if outset[u] < 0 {
						outset[u] = addVert(u, wireOutset(pos[u], f64(normals[u]), outward[u], thickness[u], offset, flag&wireEven != 0))
					}
				}
			}
		}
		for i := range k {
			j := (i + 1) % k
			ci, cj := corners[i], corners[j]
			si, sj := int32(a+i), int32(a+j)
			quads = append(quads,
				quad{v: [4]int32{inset[i], inset[j], below[cj], below[ci]}, src: [4]int32{si, sj, sj, si}, face: int32(f), crease: [4]bool{false, true, false, true}},
				quad{v: [4]int32{inset[j], inset[i], above[ci], above[cj]}, src: [4]int32{sj, si, si, sj}, face: int32(f), crease: [4]bool{false, true, false, true}})
			if flag&wireBoundary != 0 && faceCount[blend.EdgeKey(ci, cj)] == 1 {
				quads = append(quads,
					quad{v: [4]int32{outset[cj], outset[ci], below[ci], below[cj]}, src: [4]int32{sj, si, si, sj}, face: int32(f), crease: [4]bool{false, true, false, true}},
					quad{v: [4]int32{outset[ci], outset[cj], above[cj], above[ci]}, src: [4]int32{si, sj, sj, si}, face: int32(f), crease: [4]bool{false, true, false, true}})
			}
		}
	}

	// Faces: the originals first when kept, then the frame's.
	d.FaceOffsets = []int32{0}
	if !replace {
		for f := range m.Faces() {
			a, b := m.Face(f)
			for c := a; c < b; c++ {
				d.CornerVerts = append(d.CornerVerts, m.CornerVerts[c])
				d.CornerSource = append(d.CornerSource, int32(c))
			}
			d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
			d.FaceSource = append(d.FaceSource, int32(f))
		}
	}
	frameStart := len(d.FaceSource)
	for _, q := range quads {
		d.CornerVerts = append(d.CornerVerts, q.v[:]...)
		d.CornerSource = append(d.CornerSource, q.src[:]...)
		d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
		d.FaceSource = append(d.FaceSource, q.face)
	}

	// Edges: the originals when kept, then the frame faces' in the order they first use them.
	d.Edges = [][2]int32{}
	var creased []bool
	seen := map[[2]int32]bool{}
	if !replace && m.Edges != nil {
		for e, ev := range m.Edges {
			d.Edges = append(d.Edges, ev)
			d.EdgeSource = append(d.EdgeSource, int32(e))
			creased = append(creased, false)
			seen[blend.EdgeKey(ev[0], ev[1])] = true
		}
	}
	addEdges := func(vs []int32, crease func(i int) bool) {
		for i := range vs {
			e := [2]int32{vs[(i+len(vs)-1)%len(vs)], vs[i]}
			if k := blend.EdgeKey(e[0], e[1]); !seen[k] {
				seen[k] = true
				d.Edges = append(d.Edges, e)
				d.EdgeSource = append(d.EdgeSource, -1)
				creased = append(creased, crease(i))
			}
		}
	}
	if !replace && m.Edges == nil {
		for f := range m.Faces() {
			a, b := m.Face(f)
			addEdges(m.CornerVerts[a:b], func(int) bool { return false })
		}
	}
	for _, q := range quads {
		// The edge into corner i runs from corner i-1.
		addEdges(q.v[:], func(i int) bool { return q.crease[(i+3)%4] })
	}

	out := m.Derive(d)
	if matOffset != 0 {
		top := max(int32(len(o.Materials))-1, 0)
		if out.MaterialIndex == nil {
			out.MaterialIndex = make([]int32, len(d.FaceSource))
		}
		for f := frameStart; f < len(d.FaceSource); f++ {
			out.MaterialIndex[f] = min(max(out.MaterialIndex[f]+matOffset, 0), top)
		}
	}
	if flag&wireCrease != 0 {
		if out.EdgeCrease == nil {
			out.EdgeCrease = make([]float32, len(d.Edges))
		}
		w := float32(min(max(v.Float("crease_weight"), 0), 1))
		for e, c := range creased {
			if c {
				out.EdgeCrease[e] = w
			}
		}
	}
	return out, nil
}

// wireOutset is where the Wireframe modifier's Boundary puts the vertex outside one at p with normal nv: half its thickness out from its edges of a single face, whose outward directions outs are, along their bisector (or at that distance from both with Even Thickness), shifted by the offset along its normal.
func wireOutset(p, nv vec3, outs []vec3, thick, offset float64, even bool) vec3 {
	var dir vec3
	for _, o := range outs {
		dir = add3(dir, o)
	}
	dir = norm3(dir)
	dist := thick / 2
	if even && len(outs) >= 2 {
		if c := dot3(dir, outs[0]); c > 1e-6 {
			dist /= c
		}
	}
	return add3(add3(p, scale3(dir, dist)), scale3(nv, offset*thick/2))
}
