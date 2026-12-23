package blendgen

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Bevel modifier settings, as the .blend file stores them in BevelModifierData.
const (
	bevelLimitAngle    = 8
	bevelLimitWeight   = 16
	bevelNoClamp       = 8192
	bevelHardenNormals = -32768
	bevelAffectEdges   = 1

	bevelOffset = 0
	bevelWidth  = 1
	bevelDepth  = 2
)

// Bevel is Blender's Bevel modifier on edges, with the Offset, Width or Depth width type and the Superellipse profile, choosing the edges by angle, by bevel weight (each as wide as its weight times the width) or all of them, as BevelMesh bevels them. Other settings are errors naming them.
func Bevel(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	out, err := bevelModifier(m, md)
	if err != nil {
		return nil, err
	}
	return out.Mesh, nil
}

// bevelModifier is Bevel, with the kinds of the faces it makes.
func bevelModifier(m *blend.Mesh, md blend.Modifier) (*Bevelled, error) {
	v := md.Value
	switch {
	case v.Int("affect_type") != bevelAffectEdges:
		return nil, errors.New("bevel: affecting vertices is not evaluated")
	case v.Int("val_flags") != bevelOffset && v.Int("val_flags") != bevelWidth && v.Int("val_flags") != bevelDepth:
		return nil, errors.New("bevel: the Percent and Absolute width types are not evaluated")
	case v.Int("profile_type") != 0:
		return nil, errors.New("bevel: the custom profile is not evaluated")
	case int16(v.Int("flags"))&bevelHardenNormals != 0:
		return nil, errors.New("bevel: Harden Normals is not evaluated")
	case v.Int("edge_flags") != 0:
		return nil, errors.New("bevel: marking seams or sharp edges is not evaluated")
	case v.Int("face_str_mode") != 0:
		return nil, errors.New("bevel: face strength is not evaluated")
	case v.Int("miter_inner") != 0 || v.Int("miter_outer") != 0:
		return nil, errors.New("bevel: miters other than Sharp are not evaluated")
	case v.Int("vmesh_method") != 0:
		return nil, errors.New("bevel: the Cutoff vertex mesh is not evaluated")
	}
	opts := BevelOptions{Width: v.Float("value"), Segments: int(v.Int("res")), Shape: v.Float("profile"), Clamp: v.Int("flags")&bevelNoClamp == 0, Material: int32(v.Int("mat"))}
	edges := meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges)
	opts.Edges = make([][2]int32, 0, len(edges))
	switch lim := v.Int("lim_flags"); lim {
	case 0:
		opts.Edges = edges
	case bevelLimitAngle:
		angle := v.Float("bevel_angle")
		fn := faceNormals(m)
		faces := edgeFaceList(m)
		for _, e := range edges {
			if fs := faces[edgeKey(e[0], e[1])]; len(fs) == 2 && math.Acos(max(-1, min(1, dot3(fn[fs[0]], fn[fs[1]])))) > angle {
				opts.Edges = append(opts.Edges, e)
			}
		}
	case bevelLimitWeight:
		for i, e := range m.Edges {
			if i < len(m.EdgeBevelWeight) && m.EdgeBevelWeight[i] > 0 {
				opts.Edges = append(opts.Edges, e)
				opts.Widths = append(opts.Widths, float64(m.EdgeBevelWeight[i]))
			}
		}
	default:
		return nil, fmt.Errorf("bevel: the limit method %d is not evaluated", lim)
	}
	if t := v.Int("val_flags"); t != bevelOffset {
		// Width is the distance between the bevel's two sides and Depth its distance from the edge, each turned into the offset in the faces by the angle between them.
		fn := faceNormals(m)
		faces := edgeFaceList(m)
		if opts.Widths == nil {
			opts.Widths = make([]float64, len(opts.Edges))
			for i := range opts.Widths {
				opts.Widths[i] = 1
			}
		}
		for i, e := range opts.Edges {
			fs := faces[edgeKey(e[0], e[1])]
			if len(fs) != 2 {
				continue
			}
			half := math.Acos(max(-1, min(1, dot3(fn[fs[0]], fn[fs[1]])))) / 2
			if t == bevelWidth {
				opts.Widths[i] /= 2 * math.Cos(half)
			} else {
				opts.Widths[i] /= math.Sin(half)
			}
		}
	}
	return BevelMesh(m, opts)
}

// BevelOptions configures BevelMesh.
type BevelOptions struct {
	// Width is how far the new edges lie from each bevelled edge, in each of its faces; Widths, when set, scales it per edge of Edges.
	Width  float64
	Widths []float64
	// Sides, when set, gives each edge of Edges its own widths in place of Width: at its start in its left face, at its start in its right face, at its end in its left face and at its end in its right face, its left face the one that runs along it from its start to its end.
	Sides [][4]float64
	// Edges are the edges to bevel, each from its start vertex to its end.
	Edges [][2]int32
	// Segments is the number of faces across each bevel, and Shape the superellipse profile's shape, 0.5 a quarter circle, 0.25 a straight chamfer and 1 a square corner.
	Segments int
	Shape    float64
	// Clamp is Blender's Clamp Overlap: every width is narrowed by the one factor that keeps the new vertices of each edge's two ends from passing each other along it.
	Clamp bool
	// Material is the slot of the new faces, -1 to take the slot of the face each comes from.
	Material int32
}

// Kinds of the faces BevelMesh makes.
const (
	BevelOriginal = iota
	BevelEdgeFace
	BevelVertexFace
)

// Bevelled is the mesh BevelMesh makes.
type Bevelled struct {
	Mesh *blend.Mesh
	// Faces is each face's kind.
	Faces []int
	// Outer marks each edge of Mesh along a side of an edge's bevel, and Mid each edge along the middle of a bevel's profile, for an odd number of segments the one nearer the edge's right face, and in a corner patch each from its centre to the middle of a profile, as Blender's Mesh Bevel node marks them.
	Outer, Mid []bool
}

// BevelMesh bevels edges of m as Blender 5.2's Bevel does with the Superellipse profile, written from the manual and Blender's observed output: each face along a bevelled edge gives up a strip as wide as the width, a run of Segments faces across a superellipse profile joins the two faces, and where three bevelled edges meet a corner patch closes the gap. It also returns each face's kind, an original face, a face of an edge's bevel or of a vertex's corner patch, and the edges along the sides and the middle of each bevel.
//
// A vertex at an end of a bevelled edge must join three faces, or more if each meets it by a bevelled edge; where only some of its edges are bevelled, the new vertices slide along the others, and two faces must slide a vertex to the same place. A corner patch is made for one or two segments, the second on a corner whose profiles share their centre, such as a box's. The profile's points divide the superellipse into chords of equal length, as Blender's do. The new vertices and faces follow the kept ones, in kiln's own order. Each face takes the flat shading and material slot of the face it comes from: a strip's faces the face along the edge each lies nearer, the middle one of an odd number the edge's right face, a two-segment patch's quads the face of their corner and a one-segment patch one of its vertex's faces, not always Blender's; the other attributes, UV maps among them, are left out.
func BevelMesh(m *blend.Mesh, opts BevelOptions) (*Bevelled, error) {
	if opts.Segments < 1 {
		return nil, fmt.Errorf("bevel: %d segments", opts.Segments)
	}
	if opts.Shape <= 0 || opts.Shape > 1 {
		return nil, fmt.Errorf("bevel: profile shape %v is outside (0, 1]", opts.Shape)
	}
	b := newBeveller(m, opts)
	if err := b.run(); err != nil {
		return nil, err
	}
	if f := b.clampFactor(); opts.Clamp && f < 1 {
		opts.Width *= f
		opts.Sides = slices.Clone(opts.Sides)
		for i := range opts.Sides {
			for k := range opts.Sides[i] {
				opts.Sides[i][k] *= f
			}
		}
		b = newBeveller(m, opts)
		if err := b.run(); err != nil {
			return nil, err
		}
	}
	out := &Bevelled{Mesh: b.out, Faces: b.kinds, Outer: make([]bool, len(b.out.Edges)), Mid: make([]bool, len(b.out.Edges))}
	for i, e := range b.out.Edges {
		k := edgeKey(e[0], e[1])
		out.Outer[i], out.Mid[i] = b.outer[k], b.mid[k]
	}
	return out, nil
}

// bevelEdge is a bevelled edge's start vertex and its widths, as BevelOptions.Sides orders them.
type bevelEdge struct {
	start int32
	w     [4]float64
}

type beveller struct {
	m     *blend.Mesh
	opts  BevelOptions
	pos   []vec3
	face  []int32
	next  []int32
	prev  []int32
	width map[[2]int32]bevelEdge
	// corners holds each edge's corners, each whose face runs along the edge from that corner.
	corners map[[2]int32][]int32
	out     *blend.Mesh
	kinds   []int
	// newPos holds the positions of the vertices the bevel adds, after the kept ones.
	newPos []vec3
	keep   []int32
	// at is the vertex each corner at a bevelled vertex becomes, slide the vertex a bevelled vertex slides to along each edge, by the vertex and the edge's other end, and profiles the points of each profile between two vertices, from the lower.
	at       map[int32]int32
	slide    map[[2]int32]int32
	profiles map[[2]int32][]int32
	// meet says which new vertices lie where two offsets meet inside a face, rather than on an edge.
	meet   map[int32]bool
	source []int32
	// outer and mid are the edges Bevelled marks, by their two vertices.
	outer, mid map[[2]int32]bool
	// reach is how far along each edge, from the first vertex to the second, the new vertices made at the first reach.
	reach map[[2]int32]float64
}

// reached records that a new vertex made at v reaches d along its edge to vertex to.
func (b *beveller) reached(v, to int32, d float64) {
	k := [2]int32{v, to}
	b.reach[k] = max(b.reach[k], d)
}

// clampFactor is the largest factor, at most 1, by which the widths may be scaled so that along no edge do the new vertices of its two ends reach past each other, each measured along the edge.
func (b *beveller) clampFactor() float64 {
	for k, id := range b.slide {
		b.reached(k[0], k[1], len3(sub3(b.position(id), b.pos[k[0]])))
	}
	f := 1.0
	for k, d := range b.reach {
		sum := d + b.reach[[2]int32{k[1], k[0]}]
		if l := len3(sub3(b.pos[k[1]], b.pos[k[0]])); sum > l {
			f = min(f, l/sum)
		}
	}
	return f
}

func newBeveller(m *blend.Mesh, opts BevelOptions) *beveller {
	b := &beveller{m: m, opts: opts, width: map[[2]int32]bevelEdge{}, outer: map[[2]int32]bool{}, mid: map[[2]int32]bool{}, reach: map[[2]int32]float64{}, corners: map[[2]int32][]int32{}, at: map[int32]int32{}, slide: map[[2]int32]int32{}, profiles: map[[2]int32][]int32{}, meet: map[int32]bool{}}
	for _, p := range m.Positions {
		b.pos = append(b.pos, f64(p))
	}
	n := len(m.CornerVerts)
	b.face, b.next, b.prev = make([]int32, n), make([]int32, n), make([]int32, n)
	for f := range m.Faces() {
		lo, hi := m.Face(f)
		for c := lo; c < hi; c++ {
			b.face[c] = int32(f)
			b.next[c], b.prev[c] = int32(c+1), int32(c-1)
			if c+1 == hi {
				b.next[c] = int32(lo)
			}
			if c == lo {
				b.prev[c] = int32(hi - 1)
			}
		}
	}
	for c := range n {
		k := edgeKey(m.CornerVerts[c], m.CornerVerts[b.next[c]])
		b.corners[k] = append(b.corners[k], int32(c))
	}
	for i, e := range opts.Edges {
		w := opts.Width
		if opts.Widths != nil {
			w *= opts.Widths[i]
		}
		be := bevelEdge{start: e[0], w: [4]float64{w, w, w, w}}
		if opts.Sides != nil {
			be.w = opts.Sides[i]
		}
		b.width[edgeKey(e[0], e[1])] = be
	}
	return b
}

func (b *beveller) vert(c int32) int32 { return b.m.CornerVerts[c] }

// offset returns the width of the bevelled edge face corner c runs along, in that face at its end v, and whether the edge is bevelled.
func (b *beveller) offset(c, v int32) (float64, bool) {
	e, ok := b.width[edgeKey(b.vert(c), b.vert(b.next[c]))]
	if !ok {
		return 0, false
	}
	i := 0
	if b.vert(c) != e.start {
		i = 1
	}
	if v != e.start {
		i += 2
	}
	return e.w[i], true
}

// add appends a new vertex at p made from vertex src.
func (b *beveller) add(p vec3, src int32) int32 {
	b.newPos = append(b.newPos, p)
	b.source = append(b.source, src)
	return int32(len(b.keep) + len(b.newPos) - 1)
}

func (b *beveller) position(i int32) vec3 {
	if int(i) < len(b.keep) {
		return b.pos[b.keep[i]]
	}
	return b.newPos[int(i)-len(b.keep)]
}

func (b *beveller) run() error {
	m := b.m
	for k, e := range b.width {
		cs := b.corners[k]
		if len(cs) != 2 || b.vert(cs[0]) != b.vert(b.next[cs[1]]) {
			return fmt.Errorf("bevel: edge %v is not between two faces that agree on their direction", k)
		}
		switch {
		case max(e.w[0], e.w[1], e.w[2], e.w[3]) <= 0:
			delete(b.width, k)
		case min(e.w[0], e.w[1], e.w[2], e.w[3]) <= 0:
			return fmt.Errorf("bevel: edge %v has a width of no more than zero on one side but not all, which is not evaluated", k)
		}
	}
	touched := make([]bool, len(m.Positions))
	for k := range b.width {
		touched[k[0]], touched[k[1]] = true, true
	}
	index := make([]int32, len(m.Positions))
	for v := range m.Positions {
		index[v] = -1
		if !touched[v] {
			index[v] = int32(len(b.keep))
			b.keep = append(b.keep, int32(v))
		}
	}
	vcorners := make([][]int32, len(m.Positions))
	for c, v := range m.CornerVerts {
		if touched[v] {
			vcorners[v] = append(vcorners[v], int32(c))
		}
	}
	// Each corner at a bevelled vertex becomes the point where the offsets of its bevelled edges meet, or slides along its edge that is not bevelled.
	for v, cs := range vcorners {
		if len(cs) == 0 {
			continue
		}
		if len(cs) != 3 {
			for _, c := range cs {
				if _, in := b.offset(b.prev[c], int32(v)); !in {
					if _, out := b.offset(c, int32(v)); !out {
						return fmt.Errorf("bevel: vertex %d, at an end of a bevelled edge, joins %d faces, one of them by two edges that are not bevelled", v, len(cs))
					}
				}
			}
		}
		for _, c := range cs {
			if err := b.cornerPoint(int32(v), c); err != nil {
				return err
			}
		}
	}
	// Faces: the original ones, their corners at bevelled vertices replaced, then each edge's strip, then each corner patch.
	out := &blend.Mesh{Name: m.Name, Materials: m.Materials}
	var srcFace []int32
	emit := func(vs []int32, src int32, kind int) {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		out.CornerVerts = append(out.CornerVerts, vs...)
		srcFace = append(srcFace, src)
		b.kinds = append(b.kinds, kind)
	}
	for f := range m.Faces() {
		lo, hi := m.Face(f)
		var vs []int32
		for c := lo; c < hi; c++ {
			v := m.CornerVerts[c]
			switch {
			case !touched[v]:
				vs = append(vs, index[v])
			case b.hasAt(int32(c)):
				vs = append(vs, b.at[int32(c)])
			default:
				// A face that meets the vertex by two edges that are not bevelled takes the profile between their slides.
				p, n := m.CornerVerts[b.prev[c]], m.CornerVerts[b.next[c]]
				prof, err := b.profile(b.slide[[2]int32{v, p}], b.slide[[2]int32{v, n}], v, b.pos[v])
				if err != nil {
					return err
				}
				vs = append(vs, prof...)
			}
		}
		emit(vs, int32(f), BevelOriginal)
	}
	keys := make([][2]int32, 0, len(b.width))
	for k := range b.width {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y [2]int32) int { return cmpKey(x, y) })
	for _, k := range keys {
		cs := b.corners[k]
		c1, c2 := cs[0], cs[1]
		u, v := b.vert(c1), b.vert(b.next[c1])
		pu, err := b.edgeEnd(u, k, b.at[c1], b.at[b.next[c2]])
		if err != nil {
			return err
		}
		pv, err := b.edgeEnd(v, k, b.at[b.next[c1]], b.at[c2])
		if err != nil {
			return err
		}
		n := b.opts.Segments
		// Each face of the strip takes the attributes of the face it lies nearer, the middle one of an odd number the right face's.
		left, right := b.face[c1], b.face[c2]
		fromLeft := u == b.width[k].start
		if !fromLeft {
			left, right = right, left
		}
		for i := range n {
			j := i
			if !fromLeft {
				j = n - 1 - i
			}
			src := right
			if 2*j+1 < n {
				src = left
			}
			emit([]int32{pv[i], pu[i], pu[i+1], pv[i+1]}, src, BevelEdgeFace)
		}
		b.outer[edgeKey(pu[0], pv[0])], b.outer[edgeKey(pu[n], pv[n])] = true, true
		if n > 1 {
			// The profiles run from the edge's first face, and the middle of an odd one is the point nearer the right face.
			mid := (n + 1) / 2
			if u != b.width[k].start {
				mid = n - mid
			}
			b.mid[edgeKey(pu[mid], pv[mid])] = true
		}
	}
	for v, cs := range vcorners {
		if len(cs) == 0 {
			continue
		}
		if err := b.patch(int32(v), cs, emit); err != nil {
			return err
		}
	}
	out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	for _, v := range b.keep {
		out.Positions = append(out.Positions, m.Positions[v])
	}
	for _, p := range b.newPos {
		out.Positions = append(out.Positions, f32(p))
	}
	out.Edges = meshEdges(out.CornerVerts, out.FaceOffsets, nil)
	if m.SharpFaces != nil {
		out.SharpFaces = make([]bool, len(srcFace))
		for i, f := range srcFace {
			out.SharpFaces[i] = m.SharpFaces[f]
		}
	}
	if m.MaterialIndex != nil || b.opts.Material >= 0 {
		out.MaterialIndex = make([]int32, len(srcFace))
		for i, f := range srcFace {
			if b.kinds[i] != BevelOriginal && b.opts.Material >= 0 {
				out.MaterialIndex[i] = b.opts.Material
			} else if m.MaterialIndex != nil {
				out.MaterialIndex[i] = m.MaterialIndex[f]
			}
		}
	}
	b.out = out
	return nil
}

func cmpKey(x, y [2]int32) int {
	if x[0] != y[0] {
		return int(x[0] - y[0])
	}
	return int(x[1] - y[1])
}

func (b *beveller) hasAt(c int32) bool { _, ok := b.at[c]; return ok }

// cornerPoint makes the vertex corner c at bevelled vertex v becomes, when one of the corner's edges is bevelled, and the vertex v slides to along the corner's edge that is not.
func (b *beveller) cornerPoint(v, c int32) error {
	p, n := b.vert(b.prev[c]), b.vert(b.next[c])
	wi, bi := b.offset(b.prev[c], v)
	wo, bo := b.offset(c, v)
	if !bi && !bo {
		return nil
	}
	o := b.pos[v]
	a, d := sub3(b.pos[p], o), sub3(b.pos[n], o)
	la, ld := len3(a), len3(d)
	a, d = scale3(a, 1/la), scale3(d, 1/ld)
	sin := len3(cross3(a, d))
	if sin < 1e-9 {
		return fmt.Errorf("bevel: the edges at vertex %d run in line", v)
	}
	switch {
	case bi && bo:
		s, t := wo/sin, wi/sin
		off := add3(scale3(a, s), scale3(d, t))
		b.reached(v, p, dot3(off, a))
		b.reached(v, n, dot3(off, d))
		id := b.add(add3(o, off), v)
		b.meet[id] = true
		b.at[c] = id
	case bi:
		id, err := b.slideTo(v, n, scale3(d, wi/sin))
		if err != nil {
			return err
		}
		b.at[c] = id
	default:
		id, err := b.slideTo(v, p, scale3(a, wo/sin))
		if err != nil {
			return err
		}
		b.at[c] = id
	}
	return nil
}

// slideTo returns the vertex v slides to by offset along its edge to vertex to, made once for both faces that slide along it.
//
// Where the two faces would slide it by different widths, Blender moves the offsets along the bevelled edges by a rule not reproduced here, which is an error.
func (b *beveller) slideTo(v, to int32, offset vec3) (int32, error) {
	p := add3(b.pos[v], offset)
	k := [2]int32{v, to}
	if id, ok := b.slide[k]; ok {
		if len3(sub3(b.position(id), p)) > 1e-6*(1+len3(p)) {
			return 0, fmt.Errorf("bevel: vertex %d joins bevelled edges whose widths slide it to different places along one edge, which is not evaluated", v)
		}
		return id, nil
	}
	id := b.add(p, v)
	b.slide[k] = id
	return id, nil
}

// edgeEnd returns the profile across bevelled edge k at its end v, from the vertex in the edge's first face to the one in its second.
func (b *beveller) edgeEnd(v int32, k [2]int32, from, to int32) ([]int32, error) {
	mid := b.pos[v]
	if b.meet[from] && b.meet[to] {
		// Between two points where offsets meet, the profile's corner lies on the edge, level with them.
		o := b.pos[k[0]]
		d := norm3(sub3(b.pos[k[1]], o))
		mid = add3(o, scale3(d, dot3(sub3(b.position(from), o), d)))
	}
	return b.profile(from, to, v, mid)
}

// profile returns the vertices of the superellipse profile from vertex x to vertex y whose corner is mid, x and y included, made once for each pair.
func (b *beveller) profile(x, y, src int32, mid vec3) ([]int32, error) {
	n := b.opts.Segments
	key, flip := [2]int32{x, y}, false
	if x > y {
		key, flip = [2]int32{y, x}, true
	}
	ids, ok := b.profiles[key]
	if !ok {
		A, B := b.position(key[0]), b.position(key[1])
		C := sub3(add3(A, B), mid)
		ids = []int32{key[0]}
		for _, q := range superellipse(n, b.opts.Shape)[1:n] {
			ids = append(ids, b.add(add3(C, add3(scale3(sub3(B, C), q[0]), scale3(sub3(A, C), q[1]))), src))
		}
		ids = append(ids, key[1])
		b.profiles[key] = ids
	}
	if flip {
		ids = slices.Clone(ids)
		slices.Reverse(ids)
	}
	return ids, nil
}

// patch closes the corner of vertex v, whose corners are cs, where three bevelled edges meet.
func (b *beveller) patch(v int32, cs []int32, emit func([]int32, int32, int)) error {
	for _, c := range cs {
		if !b.meet[b.at[c]] {
			return nil
		}
	}
	// Walk the corners about the vertex: the next corner is across this one's incoming edge.
	order := []int32{cs[0]}
	for len(order) < len(cs) {
		c := order[len(order)-1]
		p := b.vert(b.prev[c])
		var nxt int32 = -1
		for _, d := range cs {
			if b.vert(b.next[d]) == p {
				nxt = d
			}
		}
		if nxt < 0 || slices.Contains(order, nxt) {
			return fmt.Errorf("bevel: the faces about vertex %d do not close around it", v)
		}
		order = append(order, nxt)
	}
	var ring []int32
	var ends [][]int32
	for i, c := range order {
		d := order[(i+1)%len(order)]
		e := edgeKey(v, b.vert(b.prev[c]))
		prof, err := b.edgeEnd(v, e, b.at[c], b.at[d])
		if err != nil {
			return err
		}
		ends = append(ends, prof)
		ring = append(ring, prof[:len(prof)-1]...)
	}
	src := b.face[order[0]]
	switch b.opts.Segments {
	case 1:
		emit(b.outward(cs, ring), src, BevelVertexFace)
	case 2:
		// A corner whose profiles share their centre, such as a box's, is a patch of a sphere about it.
		var centre vec3
		for i, prof := range ends {
			c := sub3(add3(b.position(prof[0]), b.position(prof[2])), b.profileMid(v, order, i))
			if i > 0 && len3(sub3(c, centre)) > 1e-6 {
				return errors.New("bevel: a corner of two segments whose profiles do not share their centre is not evaluated")
			}
			centre = c
		}
		// Its middle is where the superellipsoid through the corner's offset points meets the diagonal between them: the sum of their offsets from the centre scaled by the number of them to the power -1/r, r the profile's exponent.
		var sum vec3
		for _, c := range order {
			sum = add3(sum, sub3(b.position(b.at[c]), centre))
		}
		k := 1.0
		if r := superExponent(b.opts.Shape); !math.IsInf(r, 1) {
			k = math.Pow(float64(len(order)), -1/r)
		}
		x := b.add(add3(centre, scale3(sum, k)), v)
		ring = b.outward(cs, ring)
		for i, id := range ring {
			if b.meet[id] {
				// Each quad takes the attributes of the face its offset point lies in.
				for _, c := range cs {
					if b.at[c] == id {
						src = b.face[c]
					}
				}
				emit([]int32{ring[(i+len(ring)-1)%len(ring)], id, ring[(i+1)%len(ring)], x}, src, BevelVertexFace)
			} else {
				b.mid[edgeKey(id, x)] = true
			}
		}
	default:
		return fmt.Errorf("bevel: a corner patch of %d segments is not evaluated", b.opts.Segments)
	}
	return nil
}

// profileMid is the corner of the i-th profile about vertex v, as edgeEnd places it.
func (b *beveller) profileMid(v int32, order []int32, i int) vec3 {
	c := order[i]
	k := edgeKey(v, b.vert(b.prev[c]))
	o := b.pos[k[0]]
	dir := norm3(sub3(b.pos[k[1]], o))
	return add3(o, scale3(dir, dot3(sub3(b.position(b.at[c]), o), dir)))
}

// outward returns ring wound the way the faces about the vertex of corners cs face.
func (b *beveller) outward(cs []int32, ring []int32) []int32 {
	var n, vn vec3
	for i := range ring {
		n = add3(n, cross3(b.position(ring[i]), b.position(ring[(i+1)%len(ring)])))
	}
	fn := faceNormals(b.m)
	for _, c := range cs {
		vn = add3(vn, fn[b.face[c]])
	}
	if dot3(n, vn) < 0 {
		ring = slices.Clone(ring)
		slices.Reverse(ring)
	}
	return ring
}

// superExponent is the exponent r of the superellipse |x|^r + |y|^r = 1 of profile shape s, whose middle is (sqrt(s), sqrt(s)): 2 for 0.5, 1 for 0.25 and infinite for 1.
func superExponent(s float64) float64 {
	if s >= 1 {
		return math.Inf(1)
	}
	return math.Log(0.25) / math.Log(s)
}

// superellipse returns the n+1 points of Blender's profile of shape s, from (0, 1) to (1, 0) on the quarter of |x|^r + |y|^r = 1 where 0.5 is a circle, 0.25 a straight line and 1 the square corner (1, 1), spaced along it by equal chords, as Blender's are.
func superellipse(n int, s float64) [][2]float64 {
	r := superExponent(s)
	// at is the curve's point at angle phi from the x axis.
	at := func(phi float64) [2]float64 {
		c, sn := math.Cos(phi), math.Sin(phi)
		rho := 1 / max(c, sn)
		if !math.IsInf(r, 1) {
			rho = math.Pow(math.Pow(c, r)+math.Pow(sn, r), -1/r)
		}
		return [2]float64{rho * c, rho * sn}
	}
	dist := func(p, q [2]float64) float64 { return math.Hypot(p[0]-q[0], p[1]-q[1]) }
	// walk steps from (0, 1) by chords of length c, returning the points and how far the last falls short of (1, 0).
	walk := func(c float64) ([][2]float64, float64) {
		pts := [][2]float64{{0, 1}}
		phi := math.Pi / 2
		for range n - 1 {
			p := pts[len(pts)-1]
			lo, hi := 0.0, phi
			if dist(p, at(0)) <= c {
				return pts, -1
			}
			for range 100 {
				mid := (lo + hi) / 2
				if dist(p, at(mid)) > c {
					lo = mid
				} else {
					hi = mid
				}
			}
			phi = (lo + hi) / 2
			pts = append(pts, at(phi))
		}
		return pts, dist(pts[len(pts)-1], [2]float64{1, 0}) - c
	}
	lo, hi := 0.0, math.Sqrt2
	for range 100 {
		c := (lo + hi) / 2
		if _, short := walk(c); short > 0 {
			lo = c
		} else {
			hi = c
		}
	}
	pts, _ := walk((lo + hi) / 2)
	pts = append(pts, [2]float64{1, 0})
	pts[0] = [2]float64{0, 1}
	return pts
}

// faceNormals returns each face's unit normal by Newell's method.
func faceNormals(m *blend.Mesh) []vec3 {
	out := make([]vec3, m.Faces())
	for f := range out {
		lo, hi := m.Face(f)
		var n vec3
		for c := lo; c < hi; c++ {
			d := c + 1
			if d == hi {
				d = lo
			}
			n = add3(n, cross3(f64(m.Positions[m.CornerVerts[c]]), f64(m.Positions[m.CornerVerts[d]])))
		}
		out[f] = norm3(n)
	}
	return out
}

// edgeFaceList returns the faces along each edge, by its two vertices.
func edgeFaceList(m *blend.Mesh) map[[2]int32][]int {
	out := map[[2]int32][]int{}
	for f := range m.Faces() {
		lo, hi := m.Face(f)
		for c := lo; c < hi; c++ {
			d := c + 1
			if d == hi {
				d = lo
			}
			k := edgeKey(m.CornerVerts[c], m.CornerVerts[d])
			out[k] = append(out[k], f)
		}
	}
	return out
}

func edgeKey(a, b int32) [2]int32 { return blend.EdgeKey(a, b) }
