package blendgen

import (
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Solidify's Complex mode settings, as saving a file from Blender with each option set shows them (SolidifyModifierData.nonmanifold_offset_mode and nonmanifold_boundary_mode).
const (
	solidComplex = 1

	solidOffsetFixed       = 0
	solidOffsetEven        = 1
	solidOffsetConstraints = 2

	solidBoundaryNone = 0
)

// solidMergeAngle is the angle in degrees under which Complex mode's Constraints thickness treats the normals of two of a vertex's faces as one, measured on the meshes Blender 5.2 evaluates.
const solidMergeAngle = 11.4

// solidMinOffset is the least distance, in units of a vertex's direction, that its side on the surface moves when the offset would leave it there, measured on the meshes Blender 5.2 evaluates.
const solidMinOffset = 1e-5

// solidifyComplex is Blender's Solidify modifier in its Complex mode on a mesh whose every edge borders at most two faces, running it in opposite directions and whose every vertex has its faces in a single fan.
//
// Every vertex becomes two, one on each side of the surface, in vertex order, each pair in the order the vertex's first edge takes its sides; each edge becomes one edge on each side, in edge order, its sides ordered by the direction its last face runs it, the side against the faces' normals first when that face runs it from its first vertex to its second, followed with Fill Rim by an edge between the two copies of each vertex on an edge of a single face. Faces come as a rim for each edge of a single face, in edge order, then each face's copy on the normals' side, started from its last corner, and on the other side, wound the other way round from the same corner; Flip Normals or a negative thickness winds every face the other way round from its first corner.
//
// A vertex moves along its faces' mean normal (Fixed), along its normal lengthened by the mean of the cosines between it and its faces' normals, each weighted by the face's angle at the vertex (Even), or to the point the least-squares fit puts at the thickness from each face's plane, after merging, pair by pair, the closest of its faces' normals within solidMergeAngle of each other when it has more than two (Constraints). The side on the normals' side goes by (offset+1)/2 of the thickness, the other by (offset-1)/2, but never less than solidMinOffset away from the surface, and the thickness scales by vertex group and Clamp as in Simple mode. Loose vertices and edges are left out, and with Only Rim so are the vertices and edges inside the surface.
func solidifyComplex(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	if flag&solidAngleClamp != 0 && v.Float("offset_clamp") > 0 {
		return nil, errors.New("its Angle Clamp in Complex mode is not evaluated")
	}
	if v.Float("bevel_convex") != 0 {
		return nil, errors.New("its Complex mode's Convex bevel weight is not evaluated")
	}
	mode := v.Int("nonmanifold_offset_mode")
	if mode != solidOffsetFixed && mode != solidOffsetEven && mode != solidOffsetConstraints {
		return nil, errors.New("its Complex mode's thickness mode is not known")
	}
	thick, offset := v.Float("offset"), v.Float("offset_fac")
	n := len(m.Positions)
	pos := make([]vec3, n)
	for i, p := range m.Positions {
		pos[i] = f64(p)
	}
	edges := meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges)
	edgeIndex := make(map[[2]int32]int, len(edges))
	for e, ev := range edges {
		edgeIndex[blend.EdgeKey(ev[0], ev[1])] = e
	}
	if tol := v.Float("merge_tolerance"); tol > 0 {
		for _, ev := range edges {
			if len3(sub3(pos[ev[0]], pos[ev[1]])) <= tol {
				return nil, errors.New("its Complex mode would merge an edge shorter than the Merge Threshold, which is not evaluated")
			}
		}
	}

	// The faces of each edge in face order, whether each runs it from its first vertex to its second, and each face's corner at each of its vertices.
	type edgeFace struct {
		face    int32
		forward bool
	}
	edgeFaces := make([][]edgeFace, len(edges))
	fn := make([]vec3, m.Faces())
	vertFaces := make([][]int32, n)
	for f := range m.Faces() {
		a, b := m.Face(f)
		fn[f] = faceNormal(m.Positions, m.CornerVerts[a:b])
		for c := a; c < b; c++ {
			va, vb := m.CornerVerts[c], m.CornerVerts[a+(c-a+1)%(b-a)]
			e, ok := edgeIndex[blend.EdgeKey(va, vb)]
			if !ok {
				return nil, errors.New("its Complex mode on a face edge the mesh does not store is not evaluated")
			}
			edgeFaces[e] = append(edgeFaces[e], edgeFace{int32(f), va == edges[e][0]})
			vertFaces[va] = append(vertFaces[va], int32(f))
		}
	}
	boundary := make([]bool, n)
	hasBoundary := false
	vertEdges := make([][]int, n)
	for e, fs := range edgeFaces {
		switch {
		case len(fs) == 0:
			continue
		case len(fs) > 2:
			return nil, errors.New("its Complex mode on edges of more than two faces is not evaluated")
		case len(fs) == 2 && fs[0].forward == fs[1].forward:
			return nil, errors.New("its Complex mode on faces wound against their neighbours is not evaluated")
		case len(fs) == 1:
			boundary[edges[e][0]], boundary[edges[e][1]] = true, true
			hasBoundary = true
		}
		for _, i := range edges[e] {
			vertEdges[i] = append(vertEdges[i], e)
		}
	}
	if hasBoundary && v.Int("nonmanifold_boundary_mode") != solidBoundaryNone {
		return nil, errors.New("its Complex mode's Round and Flat boundary shapes are not evaluated")
	}
	if err := singleFans(n, faceLists(edgeFaces, func(f edgeFace) int32 { return f.face }), vertEdges); err != nil {
		return nil, err
	}

	// Each vertex's thickness and the direction its sides move in.
	thickness := solidThickness(o, m, v, flag, thick, pos, edges, nil)
	dirs := make([]vec3, n)
	var vnormals [][3]float32
	if mode == solidOffsetEven {
		vnormals = m.VertexNormals()
	}
	for i := range n {
		fs := vertFaces[i]
		if len(fs) == 0 {
			continue
		}
		switch mode {
		case solidOffsetFixed:
			var s vec3
			for _, f := range fs {
				s = add3(s, fn[f])
			}
			dirs[i] = scale3(s, 1/float64(len(fs)))
		case solidOffsetEven:
			nv := f64(vnormals[i])
			var num, den float64
			for _, f := range fs {
				w := cornerAngle(m, pos, int(f), int32(i))
				num += w * dot3(nv, fn[f])
				den += w
			}
			if num > 1e-12 {
				dirs[i] = scale3(nv, den/num)
			}
		case solidOffsetConstraints:
			ns := make([]vec3, len(fs))
			for k, f := range fs {
				ns[k] = fn[f]
			}
			dirs[i] = planeFit(ns)
		}
	}

	// The sides of an edge in the order its last face gives them: false is the side the normals point to, true the other.
	sides := func(e int) [2]bool {
		if edgeFaces[e][len(edgeFaces[e])-1].forward {
			return [2]bool{true, false}
		}
		return [2]bool{false, true}
	}
	// Loose vertices and edges are left out, and with Only Rim so are the vertices and edges not on a boundary.
	rim := flag&solidRim != 0
	rimOnly := rim && flag&solidRimOnly != 0
	keepEdge := func(e int) bool {
		return len(edgeFaces[e]) == 1 || len(edgeFaces[e]) == 2 && !rimOnly
	}
	origAt, shellAt := (offset+1)/2, (offset-1)/2
	d := blend.Derived{}
	copyOf := make([][2]int32, n)
	vertSides := make([][2]bool, n)
	for i, p := range pos {
		copyOf[i] = [2]int32{-1, -1}
		if len(vertFaces[i]) == 0 || rimOnly && !boundary[i] {
			continue
		}
		s := sides(slices.Min(vertEdges[i]))
		vertSides[i] = s
		for _, back := range s {
			at, away := origAt, 1.0
			if back {
				at, away = shellAt, -1
			}
			// A side that would stay on the surface moves solidMinOffset away from the other side.
			by := thickness[i] * at
			if t := thickness[i]; t != 0 && math.Abs(by) < solidMinOffset {
				by = math.Copysign(solidMinOffset, t) * away
			}
			copyOf[i][b2i(back)] = int32(len(d.Verts))
			d.Verts = append(d.Verts, int32(i))
			d.Positions = append(d.Positions, f32(add3(p, scale3(dirs[i], by))))
		}
	}
	for e, ev := range edges {
		if !keepEdge(e) {
			continue
		}
		for _, back := range sides(e) {
			d.Edges = append(d.Edges, [2]int32{copyOf[ev[0]][b2i(back)], copyOf[ev[1]][b2i(back)]})
			d.EdgeSource = append(d.EdgeSource, int32(e))
		}
	}
	if rim {
		for i := range n {
			if boundary[i] {
				s := vertSides[i]
				d.Edges = append(d.Edges, [2]int32{copyOf[i][b2i(s[0])], copyOf[i][b2i(s[1])]})
				d.EdgeSource = append(d.EdgeSource, -1)
			}
		}
	}

	// Faces, each corner taken from its face's corner at the same vertex.
	flipped := (flag&solidFlip != 0) != (thick < 0)
	const (
		catFront = iota
		catBack
		catRim
	)
	var cats []int
	d.FaceOffsets = []int32{0}
	addFace := func(face int32, verts, src []int32, cat int) {
		if flipped {
			slices.Reverse(verts[1:])
			slices.Reverse(src[1:])
		}
		d.CornerVerts = append(d.CornerVerts, verts...)
		d.CornerSource = append(d.CornerSource, src...)
		d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
		d.FaceSource = append(d.FaceSource, face)
		cats = append(cats, cat)
	}
	cornerAt := func(f int32, vert int32) int32 {
		a, b := m.Face(int(f))
		for c := a; c < b; c++ {
			if m.CornerVerts[c] == vert {
				return int32(c)
			}
		}
		return -1
	}
	if rim {
		for e, fs := range edgeFaces {
			if len(fs) != 1 {
				continue
			}
			a, b := edges[e][0], edges[e][1]
			s := sides(e)
			ca, cb := cornerAt(fs[0].face, a), cornerAt(fs[0].face, b)
			addFace(fs[0].face, []int32{copyOf[a][b2i(s[0])], copyOf[b][b2i(s[0])], copyOf[b][b2i(s[1])], copyOf[a][b2i(s[1])]}, []int32{ca, cb, cb, ca}, catRim)
		}
	}
	if !rimOnly {
		for f := range m.Faces() {
			a, b := m.Face(f)
			k := b - a
			front, back := make([]int32, k), make([]int32, k)
			frontSrc, backSrc := make([]int32, k), make([]int32, k)
			for j := range k {
				cf := a + (j+k-1)%k
				cb := a + (k-1-j+k)%k
				front[j], frontSrc[j] = copyOf[m.CornerVerts[cf]][0], int32(cf)
				back[j], backSrc[j] = copyOf[m.CornerVerts[cb]][1], int32(cb)
			}
			addFace(int32(f), front, frontSrc, catFront)
			addFace(int32(f), back, backSrc, catBack)
		}
	}

	out := m.Derive(d)
	// The material offset goes to the copies against the normals, or with flipped faces to those on their side.
	offsetCat := catBack
	if flipped {
		offsetCat = catFront
	}
	if len(o.Materials) > 0 {
		top := int32(len(o.Materials)) - 1
		for _, sh := range []struct {
			cat int
			by  int32
		}{{offsetCat, int32(v.Int("mat_ofs"))}, {catRim, int32(v.Int("mat_ofs_rim"))}} {
			if sh.by == 0 {
				continue
			}
			if out.MaterialIndex == nil {
				out.MaterialIndex = make([]int32, len(d.FaceSource))
			}
			for f, c := range cats {
				if c == sh.cat {
					out.MaterialIndex[f] = min(max(out.MaterialIndex[f]+sh.by, 0), top)
				}
			}
		}
	}
	// The shell group holds the same copies as the material offset.
	shellSide := b2i(!flipped)
	markGroup(o, m, out, len(d.Verts), v.String("shell_defgrp_name"), func(yield func(int32) bool) {
		for _, c := range copyOf {
			if c[shellSide] >= 0 && !yield(c[shellSide]) {
				return
			}
		}
	})
	markGroup(o, m, out, len(d.Verts), v.String("rim_defgrp_name"), func(yield func(int32) bool) {
		if !rim {
			return
		}
		for i, c := range copyOf {
			if boundary[i] && (!yield(c[0]) || !yield(c[1])) {
				return
			}
		}
	})
	return out, nil
}

// faceLists lists each edge's faces through face.
func faceLists[T any](edgeFaces [][]T, face func(T) int32) [][]int32 {
	out := make([][]int32, len(edgeFaces))
	for e, fs := range edgeFaces {
		for _, f := range fs {
			out[e] = append(out[e], face(f))
		}
	}
	return out
}

// singleFans reports an error when a vertex's faces fall into more than one fan joined across its edges, which Complex mode would split into more copies than this evaluates.
func singleFans(n int, edgeFaces [][]int32, vertEdges [][]int) error {
	for i := range n {
		var faces []int32
		for _, e := range vertEdges[i] {
			for _, f := range edgeFaces[e] {
				if !slices.Contains(faces, f) {
					faces = append(faces, f)
				}
			}
		}
		if len(faces) == 0 {
			continue
		}
		reached := []int32{faces[0]}
		for k := 0; k < len(reached); k++ {
			for _, e := range vertEdges[i] {
				fs := edgeFaces[e]
				if !slices.Contains(fs, reached[k]) {
					continue
				}
				for _, f := range fs {
					if !slices.Contains(reached, f) {
						reached = append(reached, f)
					}
				}
			}
		}
		if len(reached) != len(faces) {
			return errors.New("its Complex mode on a vertex shared by separate fans of faces is not evaluated")
		}
	}
	return nil
}

// cornerAngle is the angle of face f at its corner on vertex v.
func cornerAngle(m *blend.Mesh, pos []vec3, f int, v int32) float64 {
	a, b := m.Face(f)
	k := b - a
	for c := a; c < b; c++ {
		if m.CornerVerts[c] != v {
			continue
		}
		prev, next := m.CornerVerts[a+(c-a+k-1)%k], m.CornerVerts[a+(c-a+1)%k]
		return angleBetween(norm3(sub3(pos[prev], pos[v])), norm3(sub3(pos[next], pos[v])))
	}
	return 0
}

// planeFit is the point at distance 1 from the planes through the origin with the unit normals ns, by least squares, after merging the closest pair of normals within solidMergeAngle of each other into their normalized sum while more than one remains, when there are more than two. Two planes give the nearest point on their line, one its normal.
func planeFit(ns []vec3) vec3 {
	ns = slices.Clone(ns)
	if len(ns) > 2 {
		limit := math.Cos(solidMergeAngle * math.Pi / 180)
		for len(ns) > 1 {
			best, ba, bb := -2.0, 0, 0
			for a := range ns {
				for b := a + 1; b < len(ns); b++ {
					if c := dot3(ns[a], ns[b]); c > best {
						best, ba, bb = c, a, b
					}
				}
			}
			if best <= limit {
				break
			}
			merged := norm3(add3(ns[ba], ns[bb]))
			ns = append(slices.Delete(ns, bb, bb+1), merged)
			ns = slices.Delete(ns, ba, ba+1)
		}
	}
	switch len(ns) {
	case 1:
		return ns[0]
	case 2:
		c := dot3(ns[0], ns[1])
		if c < -1+1e-9 {
			return vec3{}
		}
		return scale3(add3(ns[0], ns[1]), 1/(1+c))
	}
	// The normal equations NᵀN x = Nᵀ1, solved by Cramer's rule, or for planes whose normals span only a plane, the nearest point on their least-squares line.
	var a [3][3]float64
	var r vec3
	for _, nv := range ns {
		for i := range 3 {
			r[i] += nv[i]
			for j := range 3 {
				a[i][j] += nv[i] * nv[j]
			}
		}
	}
	det := dot3(a[0], cross3(a[1], a[2]))
	if math.Abs(det) < 1e-12 {
		return scale3(norm3(r), len3(r)/float64(len(ns)))
	}
	col := func(c int, with vec3) float64 {
		m := a
		for i := range 3 {
			m[i][c] = with[i]
		}
		return dot3(m[0], cross3(m[1], m[2]))
	}
	return vec3{col(0, r) / det, col(1, r) / det, col(2, r) / det}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
