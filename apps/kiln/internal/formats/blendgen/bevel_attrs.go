package blendgen

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// carry returns b.out with m's attributes carried onto it as Blender 5.2's Bevel carries them, observed through its Python API.
//
// Each face takes the face attributes of the face it comes from. Each corner takes the corner values of the face of m beveller.cornerFace names, interpolated by mean value coordinates (Floater, "Mean value coordinates", 2003) at the point beveller.cornerAt holds, projected onto that face's plane: a corner of an original face at its own vertex, a strip's corner in the face on its side of the profile's middle at its own vertex, and at the middle in the strip's face at the nearest point of the edge, a one-segment patch's corners in the faces their points lie in, and a two-segment patch's corners in the patch quad's face, its profile middles on their edges and its middle on the edge the face comes to the vertex by. A UV map is then made whole again at each new vertex: its corners in one island of the map take their mean, as Blender's do.
//
// A new vertex takes its point values as its corner in the face Blender makes last of those that use it takes its corner values, whatever kind of face that is. With BevelOptions.CopyPoints each takes those of the vertex it is made from instead.
//
// Integers round, booleans are true where one with a positive weight is (it held at 174431 of 174448 points, the others hanging on weights of a millionth; mean value weights outside a face may be negative), byte colours mix in their sRGB bytes, and 8-bit and 2D integers, quaternions and matrices are copied from the vertex the new one is made from or the corner with the greatest weight. An edge along an original face takes the attributes of the edge of m it lies along, and a profile across a face those of the edge the face leaves the vertex by, with a seam or sharp mark only where the edge the face comes to the vertex by has one too, and a profile two bevels in line share as inlineEdges describes; the other new edges have none. Custom normals are left out.
func (b *beveller) carry() *blend.Mesh {
	m, out := b.m, b.out
	d := blend.Derived{Positions: out.Positions, Edges: out.Edges, FaceOffsets: out.FaceOffsets, FaceSource: b.srcFace, CornerVerts: out.CornerVerts}
	d.Verts = make([]int32, len(out.Positions))
	for i := range d.Verts {
		if i < len(b.keep) {
			d.Verts[i] = b.keep[i]
		} else {
			d.Verts[i] = b.source[i-len(b.keep)]
		}
	}
	d.EdgeSource = make([]int32, len(out.Edges))
	for i, e := range out.Edges {
		d.EdgeSource[i] = -1
		if src, ok := b.edgeSource[edgeKey(e[0], e[1])]; ok {
			d.EdgeSource[i] = src
		}
	}
	// The weights of each corner over the corners of its source face, at its point rounded to the precision Blender keeps positions in; a weight the rounding alone gives, to a corner off the edge a point lies on, is none.
	planes := map[int32][]vec3{}
	weigh := func(f int32, p vec3) []float64 {
		ring, ok := planes[f]
		if !ok {
			ring = b.faceRing(int(f))
			planes[f] = ring
		}
		at := onPlane(ring, f64(f32(p)))
		w := meanValueWeights(ring[1:], at)
		// In a face so thin or folded that a step of a millionth of its size changes the weights by more, Blender's single precision does too.
		if !b.rounded {
			step := scale3(sub3(ring[2], ring[1]), 1e-6)
			step = add3(step, cross3(ring[0], step))
			for i, x := range meanValueWeights(ring[1:], add3(at, step)) {
				b.rounded = b.rounded || math.Abs(x-w[i]) > 5e-5
			}
		}
		sum := 0.0
		for i := range w {
			if math.Abs(w[i]) >= 1e-6 {
				sum += w[i]
			}
		}
		for i := range w {
			if math.Abs(w[i]) < 1e-6 {
				w[i] = 0
			}
			w[i] /= sum
		}
		return w
	}
	weights := make([][]float64, len(out.CornerVerts))
	d.CornerSource = make([]int32, len(out.CornerVerts))
	for c, src := range b.cornerFace {
		lo, _ := m.Face(int(src))
		weights[c] = weigh(src, b.cornerAt[c])
		d.CornerSource[c] = int32(lo + argmax(weights[c]))
	}
	// Each new vertex takes its point values as its corner in the face Blender makes last of those that use it takes its corner values: the faces it closes a vertex with come first, by vertex and as emitCornerPatch adds them, then the bevels, by edge, and last the original faces, each at its first bevelled vertex, about which they start at firstFace and go on by the index of the edge each leaves it by. It held for each of 189,000 new vertices of 1974 bevels, and each face's place in that order can be read off the evaluated mesh.
	made := make([][2]int32, m.Faces())
	bevelled := make([]bool, len(m.Positions))
	for e := range b.width {
		bevelled[e[0]], bevelled[e[1]] = true, true
	}
	for e := range b.opts.VertexSlides {
		bevelled[e[0]] = true
	}
	firsts := map[int32]int32{}
	for f := range made {
		lo, hi := m.Face(f)
		first := int32(-1)
		for c := lo; c < hi; c++ {
			if v := m.CornerVerts[c]; bevelled[v] && (first < 0 || v < m.CornerVerts[first]) {
				first = int32(c)
			}
		}
		if first < 0 {
			continue
		}
		leaves := func(c int32) int32 { return b.edgeIndex[edgeKey(b.vert(c), b.vert(b.next[c]))] }
		v := b.vert(first)
		start, ok := firsts[v]
		if !ok {
			lo, hi := m.Face(int(b.firstFace(v)))
			start = leaves(int32(lo + slices.Index(m.CornerVerts[lo:hi], v)))
			firsts[v] = start
		}
		if made[f] = [2]int32{v, leaves(first)}; made[f][1] < start {
			made[f][1] += int32(len(b.edges))
		}
	}
	rank := func(c int32) [3]int32 {
		f := faceOf(out.FaceOffsets, c)
		switch b.kinds[f] {
		case BevelOriginal:
			k := made[b.srcFace[f]]
			return [3]int32{2, k[0], k[1]}
		case BevelEdgeFace:
			return [3]int32{1, b.stripEdge[f], int32(f)}
		}
		return [3]int32{0, int32(f)}
	}
	vertFace := make([]int32, len(out.Positions))
	vertWeights := make([][]float64, len(out.Positions))
	last := make([]int32, len(out.Positions))
	for i := range last {
		last[i] = -1
	}
	for c, v := range out.CornerVerts {
		if int(v) < len(b.keep) {
			continue
		}
		x := rank(int32(c))
		if k := last[v]; k >= 0 {
			if y := rank(k); slices.Compare(x[:], y[:]) < 0 {
				continue
			}
		}
		last[v] = int32(c)
	}
	for v, c := range last {
		if c >= 0 {
			vertFace[v], vertWeights[v] = b.cornerFace[c], weights[c]
		}
	}
	res := m.Derive(d)
	if b.opts.Material >= 0 {
		if res.MaterialIndex == nil {
			res.MaterialIndex = make([]int32, out.Faces())
		}
		for f, k := range b.kinds {
			if k != BevelOriginal {
				res.MaterialIndex[f] = b.opts.Material
			}
		}
	}
	// mixCorner and mixVert interpolate k values per element of the source mesh's corners or vertices, get returning one, into the values of a corner or vertex of the result.
	mixCorner := func(c int, k int, get func(src, i int) float64) []float64 {
		lo, _ := m.Face(int(b.cornerFace[c]))
		return mix(weights[c], k, func(i, j int) float64 { return get(lo+i, j) })
	}
	mixVert := func(v int, k int, get func(src, i int) float64) []float64 {
		lo, _ := m.Face(int(vertFace[v]))
		return mix(vertWeights[v], k, func(i, j int) float64 { return get(int(m.CornerVerts[lo+i]), j) })
	}
	newVerts := func(yield func(int) bool) {
		if b.opts.CopyPoints {
			return
		}
		for v := len(b.keep); v < len(out.Positions); v++ {
			if last[v] >= 0 && !yield(v) {
				return
			}
		}
	}
	uvs := map[string][][2]float32{}
	for i, uv := range m.UVs {
		dst := res.UVs[i].Data
		for c := range dst {
			x := mixCorner(c, 2, func(s, j int) float64 { return float64(uv.Data[s][j]) })
			dst[c] = [2]float32{float32(x[0]), float32(x[1])}
		}
		b.weldUVs(uv.Data, dst)
		uvs[uv.Name] = dst
	}
	byteColour := map[string]bool{}
	for _, a := range m.Attributes {
		if a.Type == "byte_color" {
			byteColour[a.Name] = true
		}
	}
	for i, col := range m.Colors {
		typ := "float_color"
		if byteColour[col.Name] {
			typ = "byte_color"
		}
		get := func(s, j int) float64 { return float64(col.Data[s][j]) }
		set := func(e int, x []float64) {
			x = finishValues(x, typ)
			res.Colors[i].Data[e] = [4]float32{float32(x[0]), float32(x[1]), float32(x[2]), float32(x[3])}
		}
		if col.Corner {
			for c := range res.Colors[i].Data {
				set(c, mixCorner(c, 4, srgbGet(get, typ)))
			}
			continue
		}
		for v := range newVerts {
			set(v, mixVert(v, 4, srgbGet(get, typ)))
		}
	}
	for _, vals := range [][2][]float32{{m.VertexCrease, res.VertexCrease}, {m.VertexBevelWeight, res.VertexBevelWeight}} {
		if vals[0] == nil {
			continue
		}
		for v := range newVerts {
			vals[1][v] = float32(mixVert(v, 1, func(s, _ int) float64 { return float64(vals[0][s]) })[0])
		}
	}
	if m.Weights != nil {
		for v := range newVerts {
			res.Weights[v] = b.mixWeights(vertFace[v], vertWeights[v])
		}
	}
	// A profile across an original face keeps the attributes of the edge the face leaves the vertex by, and its seam or sharp mark only where the edge the face comes by has it too.
	for e, k := range out.Edges {
		in, ok := b.profileEdges[edgeKey(k[0], k[1])]
		if !ok {
			continue
		}
		if res.Seams != nil {
			res.Seams[e] = res.Seams[e] && in >= 0 && m.Seams[in]
		}
		if res.SharpEdges != nil {
			res.SharpEdges[e] = res.SharpEdges[e] && in >= 0 && m.SharpEdges[in]
		}
		for i := range res.Attributes {
			if a := &res.Attributes[i]; a.Domain == "edge" && (a.Name == "sharp_edge" || a.Name == "uv_seam" || a.Name == ".uv_seam") && a.Values != nil {
				src := m.Attributes[slices.IndexFunc(m.Attributes, func(x blend.Attribute) bool { return x.Name == a.Name && x.Domain == "edge" })]
				if in < 0 || src.Values[in] == 0 {
					a.Values[e] = 0
				}
			}
		}
	}
	res.Attributes = slices.DeleteFunc(res.Attributes, func(a blend.Attribute) bool { return a.Name == "custom_normal" })
	for i := range res.Attributes {
		a := &res.Attributes[i]
		src := m.Attributes[slices.IndexFunc(m.Attributes, func(x blend.Attribute) bool { return x.Name == a.Name && x.Domain == a.Domain })]
		switch {
		case a.Domain == "corner" && a.Type == "float2" && uvs[a.Name] != nil:
			for c, uv := range uvs[a.Name] {
				a.Values[2*c], a.Values[2*c+1] = uv[0], uv[1]
			}
		case a.Values == nil || !interpolated(a.Type):
		case a.Domain == "corner":
			k := a.Components
			for c := range len(a.Values) / k {
				if a.Type == "bool" {
					lo, _ := m.Face(int(b.cornerFace[c]))
					a.Values[c] = b.anyTrue(weights[c], func(i int) bool { return src.Values[lo+i] != 0 })
					continue
				}
				copy32(a.Values[c*k:], finishValues(mixCorner(c, k, srgbGet(func(s, j int) float64 { return float64(src.Values[s*k+j]) }, a.Type)), a.Type))
			}
		case a.Domain == "point":
			k := a.Components
			for v := range newVerts {
				if a.Type == "bool" {
					lo, _ := m.Face(int(vertFace[v]))
					a.Values[v] = b.anyTrue(vertWeights[v], func(i int) bool { return src.Values[m.CornerVerts[lo+i]] != 0 })
					continue
				}
				copy32(a.Values[v*k:], finishValues(mixVert(v, k, srgbGet(func(s, j int) float64 { return float64(src.Values[s*k+j]) }, a.Type)), a.Type))
			}
		case a.Domain == "face" && a.Name == "material_index" && b.opts.Material >= 0:
			for f, k := range b.kinds {
				if k != BevelOriginal {
					a.Values[f] = float32(b.opts.Material)
				}
			}
		}
	}
	return res
}

// leastTrue is the weight up to which a true value does not make a boolean true: of the values that hung on weights of a few millionths Blender's agreed with the most at this bound.
const leastTrue = 1.5e-6

// anyTrue says, as 1 or 0, whether one of the values get returns with a weight of w above leastTrue is true, and marks the bevel's booleans as uncertain where that hangs on a weight of next to nothing, which Blender's rounding decides.
func (b *beveller) anyTrue(w []float64, get func(int) bool) float32 {
	most, near := 0.0, false
	for i, x := range w {
		if get(i) {
			most, near = max(most, x), near || math.Abs(x) < 1e-5
		}
	}
	b.rounded = b.rounded || near && most < 1e-5
	if most > leastTrue {
		return 1
	}
	return 0
}

// faceRing returns face f of b.m projected onto its plane, its unit normal first and then its corners' positions.
func (b *beveller) faceRing(f int) []vec3 {
	lo, hi := b.m.Face(f)
	var n, centre vec3
	for c := lo; c < hi; c++ {
		p, q := b.pos[b.m.CornerVerts[c]], b.pos[b.m.CornerVerts[b.next[c]]]
		n = add3(n, vec3{(p[1] - q[1]) * (p[2] + q[2]), (p[2] - q[2]) * (p[0] + q[0]), (p[0] - q[0]) * (p[1] + q[1])})
		centre = add3(centre, p)
	}
	n, centre = norm3(n), scale3(centre, 1/float64(hi-lo))
	ring := []vec3{n}
	for c := lo; c < hi; c++ {
		p := b.pos[b.m.CornerVerts[c]]
		ring = append(ring, sub3(p, scale3(n, dot3(sub3(p, centre), n))))
	}
	return ring
}

// onPlane is p projected onto the plane of ring, as faceRing returns it.
func onPlane(ring []vec3, p vec3) vec3 {
	n := ring[0]
	return sub3(p, scale3(n, dot3(sub3(p, ring[1]), n)))
}

// weldUVs makes the UV map uv carried onto b.out as dst whole again at each new vertex, as Blender does: its corners whose source faces hang together about the vertex it is made from, across edges the map does not break at, all take the mean of their values. At a vertex a fan of triangles closes (beveller.fans) only the first triangle's first corner and the point the fan runs to are made whole, the latter without the other triangles' corners, and every other corner keeps its own: it held at 214 of 216 vertices of four edges.
func (b *beveller) weldUVs(uv, dst [][2]float32) {
	// The corners of the mesh, each joined to the one beside it at its vertex across an edge the map does not break at.
	corners := newNumberSets(len(b.m.CornerVerts))
	for _, cs := range b.corners {
		if len(cs) == 2 && b.vert(cs[0]) != b.vert(cs[1]) && !b.breaks(uv, cs) {
			corners.join(cs[0], b.next[cs[1]])
			corners.join(b.next[cs[0]], cs[1])
		}
	}
	// first holds the first corner a face that closes a vertex has at each new vertex.
	first := map[int32]int{}
	closes := func(c int) bool { return b.kinds[faceOf(b.out.FaceOffsets, int32(c))] == BevelVertexFace }
	for c, v := range b.out.CornerVerts {
		if _, ok := first[v]; !ok && len(b.fans) > 0 && int(v) >= len(b.keep) && closes(c) {
			first[v] = c
		}
	}
	type key struct{ v, piece int32 }
	sums := map[key][3]float64{}
	each := func(do func(c int, k key)) {
		for c, v := range b.out.CornerVerts {
			if int(v) < len(b.keep) {
				continue
			}
			from := b.source[int(v)-len(b.keep)]
			if fan, ok := b.fans[from]; ok && v != fan.first && (v != fan.apex || c != first[v] && closes(c)) {
				continue
			}
			do(c, key{v, corners.find(b.cornerIn(from, b.cornerFace[c]))})
		}
	}
	each(func(c int, k key) {
		s := sums[k]
		sums[k] = [3]float64{s[0] + float64(dst[c][0]), s[1] + float64(dst[c][1]), s[2] + 1}
	})
	each(func(c int, k key) {
		s := sums[k]
		dst[c] = [2]float32{float32(s[0] / s[2]), float32(s[1] / s[2])}
	})
}

// mixWeights interpolates the vertex groups of the vertices of face f of b.m by weights w: a vertex belongs to each group one of them with weight does.
func (b *beveller) mixWeights(f int32, w []float64) []blend.Weight {
	lo, _ := b.m.Face(int(f))
	var out []blend.Weight
	sums := map[int]float64{}
	for i, wi := range w {
		if wi == 0 {
			continue
		}
		for _, g := range b.m.Weights[b.m.CornerVerts[lo+i]] {
			if _, ok := sums[g.Group]; !ok {
				out = append(out, blend.Weight{Group: g.Group})
			}
			sums[g.Group] += wi * float64(g.Weight)
		}
	}
	for i := range out {
		out[i].Weight = float32(sums[out[i].Group])
	}
	return out
}

// mix sums k values per source element, by get(element, value), weighted by w.
func mix(w []float64, k int, get func(i, j int) float64) []float64 {
	out := make([]float64, k)
	for i, wi := range w {
		if wi == 0 {
			continue
		}
		for j := range k {
			out[j] += wi * get(i, j)
		}
	}
	return out
}

// interpolated reports whether Bevel interpolates attributes of type typ rather than copying them.
func interpolated(typ string) bool {
	switch typ {
	case "float", "float2", "float3", "float_color", "byte_color", "int32", "bool":
		return true
	}
	return false
}

// srgbGet returns get with the colour channels of a byte colour read as their sRGB values, which Blender mixes.
func srgbGet(get func(s, j int) float64, typ string) func(s, j int) float64 {
	if typ != "byte_color" {
		return get
	}
	return func(s, j int) float64 {
		if j < 3 {
			return linearToSRGB(get(s, j))
		}
		return get(s, j)
	}
}

// finishValues turns interpolated values of type typ back into the type's: a byte colour rounded to its bytes and its channels made linear again, integers rounded and booleans true where any value with weight was.
func finishValues(x []float64, typ string) []float64 {
	for i := range x {
		switch typ {
		case "byte_color":
			x[i] = max(0, min(1, math.Round(x[i]*255)/255))
			if i%4 < 3 {
				x[i] = srgbToLinear(x[i])
			}
		case "int32":
			x[i] = math.Round(x[i])
		case "bool":
			x[i] = boolValue(x[i])
		}
	}
	return x
}

func copy32(dst []float32, x []float64) {
	for i, v := range x {
		dst[i] = float32(v)
	}
}

func argmax(w []float64) int {
	best := 0
	for i := range w {
		if w[i] > w[best] {
			best = i
		}
	}
	return best
}
