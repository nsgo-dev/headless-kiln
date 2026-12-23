package blendgen

import (
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Solidify modifier settings, as saving a file from Blender with each option set shows them (SolidifyModifierData.flag and mode).
const (
	solidRim        = 1
	solidEven       = 2
	solidNormalCalc = 4
	solidInvertVG   = 8
	solidFlip       = 32
	solidRimOnly    = 64
	solidAngleClamp = 128

	solidSimple = 0
)

// Solidify is Blender's Solidify modifier; in its Simple mode every vertex is split in two along its normal, the thickness apart, the original surface moved by (offset+1)/2 of the thickness and the shell, the copy of every vertex wound the other way round, by (offset-1)/2 (the two swapped with Flip Normals or a negative thickness), and with Fill Rim each edge of a single face gets a quad closing the gap. The normal is the vertex's own, its faces' normals weighted by their angles at it, or with High Quality Normals its edges' normals (the mean of their faces', a boundary edge its face's) weighted by the angle between their faces, a boundary edge by a right angle. Even Thickness lengthens the offset by the mean of 1/cos of the angles between the normal and its faces', each weighted by pi less the face's angle at it, and leaves a vertex on no face where it is.
//
// The thickness scales by each vertex's weight in the vertex group (from the factor up to 1), and Clamp keeps it under the length of the vertex's shortest edge over the clamp. Only Rim keeps the original faces and the rim, copying only the vertices on edges of a single face. The shell's faces take their faces' material slots moved up by the material offset and the rim's by the rim's, within the object's slots; the crease offsets add to the creases of the original surface's and the shell's boundary edges and give the rim's edges theirs; the shell and rim vertex groups get weight 1 on the shell's vertices and on the rim's. Angle Clamp multiplies each vertex's clamp by angleClampFactors. These rules were measured on the meshes Blender 5.2 evaluates; the Complex mode is solidifyComplex's.
func Solidify(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	switch v.Int("mode") {
	case solidSimple:
	case solidComplex:
		return solidifyComplex(o, m, md)
	default:
		return nil, errors.New("its mode is not known")
	}
	flag := v.Int("flag")
	thick, offset := v.Float("offset"), v.Float("offset_fac")
	n := len(m.Positions)
	pos := make([]vec3, n)
	for i, p := range m.Positions {
		pos[i] = f64(p)
	}
	edges := meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges)
	fn := make([]vec3, m.Faces())
	for f := range fn {
		a, b := m.Face(f)
		fn[f] = faceNormal(m.Positions, m.CornerVerts[a:b])
	}

	// The faces of each edge, and for an edge of a single face the corner it starts from in that face's winding.
	edgeIndex := make(map[[2]int32]int, len(edges))
	for e, ev := range edges {
		edgeIndex[blend.EdgeKey(ev[0], ev[1])] = e
	}
	edgeFaces := make([][]int32, len(edges))
	edgeCorner := make([]int32, len(edges))
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			e, ok := edgeIndex[blend.EdgeKey(m.CornerVerts[c], m.CornerVerts[a+(c-a+1)%(b-a)])]
			if !ok {
				continue
			}
			edgeFaces[e] = append(edgeFaces[e], int32(f))
			edgeCorner[e] = int32(c)
		}
	}
	boundary := make([]bool, n)
	for e, fs := range edgeFaces {
		if len(fs) == 1 {
			boundary[edges[e][0]], boundary[edges[e][1]] = true, true
		}
	}

	// Each vertex's normal.
	normals := make([]vec3, n)
	for i, nv := range m.VertexNormals() {
		normals[i] = f64(nv)
	}
	if flag&solidNormalCalc != 0 {
		sum := make([]vec3, n)
		for e, fs := range edgeFaces {
			var w float64
			var en vec3
			switch len(fs) {
			case 1:
				w, en = math.Pi/2, fn[fs[0]]
			case 2:
				w, en = math.Acos(min(max(dot3(fn[fs[0]], fn[fs[1]]), -1), 1)), norm3(add3(fn[fs[0]], fn[fs[1]]))
			default:
				continue
			}
			for _, i := range edges[e] {
				sum[i] = add3(sum[i], scale3(en, w))
			}
		}
		for i, s := range sum {
			if len3(s) > 1e-12 {
				normals[i] = norm3(s)
			}
		}
	}

	// Each vertex's thickness: clamped, scaled by its weight and lengthened for Even Thickness.
	var factors []float64
	if flag&solidAngleClamp != 0 {
		factors = angleClampFactors(m, pos, edges, edgeFaces, fn)
	}
	thickness := solidThickness(o, m, v, flag, thick, pos, edges, factors)
	if flag&solidEven != 0 {
		num, den := make([]float64, n), make([]float64, n)
		for f := range m.Faces() {
			a, b := m.Face(f)
			k := b - a
			for c := a; c < b; c++ {
				i := m.CornerVerts[c]
				prev, next := m.CornerVerts[a+(c-a+k-1)%k], m.CornerVerts[a+(c-a+1)%k]
				angle := math.Acos(min(max(dot3(norm3(sub3(pos[prev], pos[i])), norm3(sub3(pos[next], pos[i]))), -1), 1))
				if cos := dot3(normals[i], fn[f]); cos > 1e-9 {
					w := math.Pi - angle
					num[i] += w / cos
					den[i] += w
				}
			}
		}
		for i := range thickness {
			if den[i] > 0 {
				thickness[i] *= num[i] / den[i]
			} else {
				// A vertex on no face does not move.
				thickness[i] = 0
			}
		}
	}

	// Where the original surface and the shell go along the normal, as fractions of the thickness.
	origAt, shellAt := (offset+1)/2, (offset-1)/2
	if (flag&solidFlip != 0) != (thick < 0) {
		origAt, shellAt = shellAt, origAt
	}
	rim := flag&solidRim != 0
	rimOnly := rim && flag&solidRimOnly != 0

	d := blend.Derived{}
	for i, p := range pos {
		d.Verts = append(d.Verts, int32(i))
		d.Positions = append(d.Positions, f32(add3(p, scale3(normals[i], thickness[i]*origAt))))
	}
	shell := make([]int32, n)
	for i, p := range pos {
		shell[i] = -1
		if rimOnly && !boundary[i] {
			continue
		}
		shell[i] = int32(len(d.Verts))
		d.Verts = append(d.Verts, int32(i))
		d.Positions = append(d.Positions, f32(add3(p, scale3(normals[i], thickness[i]*shellAt))))
	}

	// Faces: the originals, the shell's wound the other way round from the same first corner, then the rim's in the order of their edges.
	d.FaceOffsets = []int32{0}
	addFace := func(face int32, verts, src []int32) {
		d.CornerVerts = append(d.CornerVerts, verts...)
		d.CornerSource = append(d.CornerSource, src...)
		d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
		d.FaceSource = append(d.FaceSource, face)
	}
	for f := range m.Faces() {
		a, b := m.Face(f)
		src := make([]int32, 0, b-a)
		for c := a; c < b; c++ {
			src = append(src, int32(c))
		}
		addFace(int32(f), m.CornerVerts[a:b], src)
	}
	shellStart := len(d.FaceSource)
	if !rimOnly {
		for f := range m.Faces() {
			a, b := m.Face(f)
			k := b - a
			verts, src := make([]int32, k), make([]int32, k)
			for j := range k {
				c := a + (k-j)%k
				verts[j], src[j] = shell[m.CornerVerts[c]], int32(c)
			}
			addFace(int32(f), verts, src)
		}
	}
	rimStart := len(d.FaceSource)
	if rim {
		for e, fs := range edgeFaces {
			if len(fs) != 1 {
				continue
			}
			f := fs[0]
			a, b := m.Face(int(f))
			ca := edgeCorner[e]
			cb := int32(a) + (ca-int32(a)+1)%int32(b-a)
			va, vb := m.CornerVerts[ca], m.CornerVerts[cb]
			addFace(f, []int32{vb, va, shell[va], shell[vb]}, []int32{cb, ca, ca, cb})
		}
	}

	// Edges: the originals, the shell's (with Only Rim those of a single face only), then the rim's from each vertex on an edge of a single face to its copy.
	var outer, inner, rimEdges []int
	for e, ev := range edges {
		d.Edges = append(d.Edges, ev)
		d.EdgeSource = append(d.EdgeSource, int32(e))
		if len(edgeFaces[e]) == 1 {
			outer = append(outer, e)
		}
	}
	for e, ev := range edges {
		if rimOnly && len(edgeFaces[e]) != 1 {
			continue
		}
		if len(edgeFaces[e]) == 1 {
			inner = append(inner, len(d.Edges))
		}
		d.Edges = append(d.Edges, [2]int32{shell[ev[0]], shell[ev[1]]})
		d.EdgeSource = append(d.EdgeSource, int32(e))
	}
	if rim {
		for i := range n {
			if boundary[i] {
				rimEdges = append(rimEdges, len(d.Edges))
				d.Edges = append(d.Edges, [2]int32{int32(i), shell[i]})
				d.EdgeSource = append(d.EdgeSource, -1)
			}
		}
	}

	out := m.Derive(d)
	if len(o.Materials) > 0 {
		top := int32(len(o.Materials)) - 1
		shift := func(from, to int, by int32) {
			if by == 0 {
				return
			}
			if out.MaterialIndex == nil {
				out.MaterialIndex = make([]int32, len(d.FaceSource))
			}
			for f := from; f < to; f++ {
				out.MaterialIndex[f] = min(max(out.MaterialIndex[f]+by, 0), top)
			}
		}
		shift(shellStart, rimStart, int32(v.Int("mat_ofs")))
		shift(rimStart, len(d.FaceSource), int32(v.Int("mat_ofs_rim")))
	}
	if cOuter, cInner, cRim := v.Float("crease_outer"), v.Float("crease_inner"), v.Float("crease_rim"); cOuter != 0 || cInner != 0 || cRim != 0 {
		if out.EdgeCrease == nil {
			out.EdgeCrease = make([]float32, len(d.Edges))
		}
		raise := func(es []int, by float64) {
			for _, e := range es {
				out.EdgeCrease[e] = float32(min(max(float64(out.EdgeCrease[e])+by, 0), 1))
			}
		}
		raise(outer, cOuter)
		raise(inner, cInner)
		raise(rimEdges, cRim)
	}
	markGroup(o, m, out, len(d.Verts), v.String("shell_defgrp_name"), func(yield func(int32) bool) {
		for _, s := range shell {
			if s >= 0 && !yield(s) {
				return
			}
		}
	})
	markGroup(o, m, out, len(d.Verts), v.String("rim_defgrp_name"), func(yield func(int32) bool) {
		if !rim {
			return
		}
		for i := range n {
			if boundary[i] && (!yield(int32(i)) || !yield(shell[i])) {
				return
			}
		}
	})
	return out, nil
}

// solidThickness is each vertex's thickness: under Clamp no more than its shortest edge's length times its factor (1 when factors is nil) over the clamp, then scaled by its weight in the vertex group, from the factor up to 1.
func solidThickness(o *blend.Object, m *blend.Mesh, v blend.Value, flag int64, thick float64, pos []vec3, edges [][2]int32, factors []float64) []float64 {
	n := len(pos)
	thickness := make([]float64, n)
	for i := range thickness {
		thickness[i] = thick
	}
	if clamp := v.Float("offset_clamp"); clamp > 0 {
		shortest := make([]float64, n)
		for i := range shortest {
			shortest[i] = math.Inf(1)
		}
		for _, e := range edges {
			l := len3(sub3(pos[e[0]], pos[e[1]]))
			for _, i := range e {
				shortest[i] = min(shortest[i], l)
			}
		}
		for i, l := range shortest {
			lim := l / clamp
			if factors != nil {
				lim *= factors[i]
			}
			if math.Abs(thickness[i]) > lim {
				thickness[i] = math.Copysign(lim, thickness[i])
			}
		}
	}
	if weights := groupWeights(o, m, v.String("defgrp_name"), flag&solidInvertVG != 0); weights != nil {
		fac := v.Float("offset_fac_vg")
		for i := range thickness {
			thickness[i] *= fac + (1-fac)*weights[i]
		}
	}
	return thickness
}

// angleClampFactors are the factors Angle Clamp gives each vertex's clamp: the largest, over its edges between two faces, of 1/cos of half the angle between the faces' normals, at least sqrt(2), and unbounded, leaving the vertex unclamped, when one of those edges is concave, its faces' normals turning against the direction its first face runs it.
func angleClampFactors(m *blend.Mesh, pos []vec3, edges [][2]int32, edgeFaces [][]int32, fn []vec3) []float64 {
	out := make([]float64, len(pos))
	for i := range out {
		out[i] = math.Sqrt2
	}
	for e, fs := range edgeFaces {
		if len(fs) != 2 {
			continue
		}
		a, b := edges[e][0], edges[e][1]
		dir := sub3(pos[b], pos[a])
		if !runsForward(m, int(fs[0]), a, b) {
			dir = scale3(dir, -1)
		}
		n1, n2 := fn[fs[0]], fn[fs[1]]
		f := math.Inf(1)
		if dot3(cross3(n1, n2), dir) > 0 {
			f = 1 / math.Cos(angleBetween(n1, n2)/2)
		}
		for _, i := range edges[e] {
			out[i] = max(out[i], f)
		}
	}
	return out
}

// runsForward reports whether face f has the corner on a followed by the corner on b.
func runsForward(m *blend.Mesh, f int, a, b int32) bool {
	s, t := m.Face(f)
	k := t - s
	for c := s; c < t; c++ {
		if m.CornerVerts[c] == a && m.CornerVerts[s+(c-s+1)%k] == b {
			return true
		}
	}
	return false
}

// markGroup gives the vertices verts weight 1 in o's vertex group name on the derived mesh out of n vertices, when the name names one.
func markGroup(o *blend.Object, m *blend.Mesh, out *blend.Mesh, n int, name string, verts func(yield func(int32) bool)) {
	groups := o.VertexGroups
	if len(m.VertexGroups) > 0 {
		groups = m.VertexGroups
	}
	g := slices.Index(groups, name)
	if name == "" || g < 0 {
		return
	}
	if out.Weights == nil {
		out.Weights = make([][]blend.Weight, n)
	}
	for i := range verts {
		ws := out.Weights[i]
		if k := slices.IndexFunc(ws, func(w blend.Weight) bool { return w.Group == g }); k >= 0 {
			ws[k].Weight = 1
		} else {
			out.Weights[i] = append(ws, blend.Weight{Group: g, Weight: 1})
		}
	}
}
