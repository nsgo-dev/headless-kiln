package blendgen

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Bevel modifier settings, as the .blend file stores them in BevelModifierData.
const (
	bevelLimitAngle    = 8
	bevelLimitWeight   = 16
	bevelLimitGroup    = 32
	bevelInvertGroup   = 4
	bevelNoClamp       = 8192
	bevelNoLoopSlide   = 16384
	bevelHardenNormals = -32768
	bevelAffectEdges   = 1
	bevelAffectVerts   = 0
	bevelMarkSeam      = 1
	bevelMarkSharp     = 2

	bevelOffset   = 0
	bevelWidth    = 1
	bevelDepth    = 2
	bevelPercent  = 3
	bevelAbsolute = 4

	bevelSuperellipse = 0
	bevelCustom       = 1
)

// Bevel is Blender's Bevel modifier on edges, with the Superellipse or Custom profile and any width type, choosing the edges by angle, by bevel weight (each as wide as its weight times the width), by vertex group (the edges whose two vertices weigh at least half) or all of them, with Mark Seam, Mark Sharp and Harden Normals and Sharp, Patch and Arc miters, or on vertices as bevelVertices describes, as BevelMesh bevels them. Other settings are errors naming them, as are the miters and custom profiles BevelMesh does not evaluate.
func Bevel(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	out, err := bevelModifier(o, m, md)
	if err != nil {
		return nil, err
	}
	if w := out.Warning(); w != "" && md.Differs != nil {
		md.Differs(w)
	}
	return out.Mesh, nil
}

// bevelModifier is Bevel, with the kinds of the faces it makes. It reads the modifier's miters and spread, and its custom profile from the CurveProfile its custom_profile points to (readCurveProfile).
func bevelModifier(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*Bevelled, error) {
	v := md.Value
	switch {
	case v.Int("affect_type") != bevelAffectEdges && v.Int("affect_type") != bevelAffectVerts:
		return nil, fmt.Errorf("bevel: the affect type %d is not evaluated", v.Int("affect_type"))
	case v.Int("val_flags") < bevelOffset || v.Int("val_flags") > bevelAbsolute:
		return nil, fmt.Errorf("bevel: the width type %d is not evaluated", v.Int("val_flags"))
	case v.Int("profile_type") != bevelSuperellipse && v.Int("profile_type") != bevelCustom:
		return nil, fmt.Errorf("bevel: the profile type %d is not evaluated", v.Int("profile_type"))
	case v.Int("edge_flags")&^(bevelMarkSeam|bevelMarkSharp) != 0:
		return nil, fmt.Errorf("bevel: the edge flags %d are not evaluated", v.Int("edge_flags"))
	case v.Int("face_str_mode") != 0:
		return nil, errors.New("bevel: face strength is not evaluated")
	case v.Int("miter_inner") != BevelMiterSharp && v.Int("miter_inner") != BevelMiterArc:
		return nil, fmt.Errorf("bevel: the inner miter %d is not evaluated", v.Int("miter_inner"))
	case v.Int("miter_outer") < BevelMiterSharp || v.Int("miter_outer") > BevelMiterArc:
		return nil, fmt.Errorf("bevel: the outer miter %d is not evaluated", v.Int("miter_outer"))
	case v.Int("vmesh_method") != 0:
		return nil, errors.New("bevel: the Cutoff vertex mesh is not evaluated")
	}
	opts := BevelOptions{Width: v.Float("value"), Segments: int(v.Int("res")), Shape: v.Float("profile"), Clamp: v.Int("flags")&bevelNoClamp == 0, NoLoopSlide: v.Int("flags")&bevelNoLoopSlide != 0, Material: int32(v.Int("mat")), MarkSeam: v.Int("edge_flags")&bevelMarkSeam != 0, MarkSharp: v.Int("edge_flags")&bevelMarkSharp != 0, HardenNormals: int16(v.Int("flags"))&bevelHardenNormals != 0, MiterInner: int(v.Int("miter_inner")), MiterOuter: int(v.Int("miter_outer")), Spread: v.Float("spread")}
	if v.Int("profile_type") == bevelCustom {
		cp, err := readCurveProfile(v.Get("custom_profile"))
		if err != nil {
			return nil, err
		}
		opts.Custom = cp
	}
	if v.Int("affect_type") == bevelAffectVerts {
		return bevelVertices(o, m, md, opts)
	}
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
	case bevelLimitGroup:
		// No group bevels every edge; with one, a vertex outside it weighs 0, or 1 inverted.
		ws := groupWeights(o, m, v.String("defgrp_name"), v.Int("flags")&bevelInvertGroup != 0)
		for _, e := range edges {
			if ws == nil || ws[e[0]] >= 0.5 && ws[e[1]] >= 0.5 {
				opts.Edges = append(opts.Edges, e)
			}
		}
	default:
		return nil, fmt.Errorf("bevel: the limit method %d is not evaluated", lim)
	}
	if t := v.Int("val_flags"); t == bevelPercent || t == bevelAbsolute {
		sides, err := alongSides(m, opts, t == bevelPercent)
		if err != nil {
			return nil, err
		}
		opts.Sides, opts.Widths = sides, nil
	} else if t != bevelOffset {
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

// alongSides returns the side widths of the Percent and Absolute width types, which measure each bevel's width along the face's other edge at each end of the edge (the width, times the edge's bevel weight when the weight limits the bevel, as a percentage of that edge's length or as a distance), so that a side runs at a different width at each end where the faces' corners differ. Where a side's two ends would differ and either end meets another bevelled edge, Blender moves the meeting points by a rule not reproduced here, which is an error.
func alongSides(m *blend.Mesh, opts BevelOptions, percent bool) ([][4]float64, error) {
	bevelled := make(map[[2]int32]bool, len(opts.Edges))
	for _, e := range opts.Edges {
		bevelled[edgeKey(e[0], e[1])] = true
	}
	// side returns the widths at a and b of the side of edge a-b in the face whose corner runs from a to b, before the face's corner pa at a and after its corner nb at b, and whether each end meets a bevelled edge.
	side := func(a, b, pa, nb int32, amount float64) (wa, wb float64, meets bool) {
		width := func(x, y, other int32) float64 {
			u := norm3(sub3(f64(m.Positions[y]), f64(m.Positions[x])))
			n := sub3(f64(m.Positions[other]), f64(m.Positions[x]))
			l := len3(n)
			along := amount
			if percent {
				along = amount / 100 * l
			}
			return along * len3(cross3(u, scale3(n, 1/l)))
		}
		return width(a, b, pa), width(b, a, nb), bevelled[edgeKey(a, pa)] || bevelled[edgeKey(b, nb)]
	}
	type run struct{ pa, nb int32 }
	runs := map[[2]int32]run{}
	for f := range m.Faces() {
		lo, hi := m.Face(f)
		n := hi - lo
		at := func(i int) int32 { return m.CornerVerts[lo+(i%n+n)%n] }
		for i := range n {
			runs[[2]int32{at(i), at(i + 1)}] = run{at(i - 1), at(i + 2)}
		}
	}
	out := make([][4]float64, len(opts.Edges))
	for i, e := range opts.Edges {
		amount := opts.Width
		if opts.Widths != nil {
			amount *= opts.Widths[i]
		}
		// The left face runs from the edge's start to its end and the right face back.
		for k, r := range [2][2]int32{{e[0], e[1]}, {e[1], e[0]}} {
			c, ok := runs[r]
			if !ok {
				continue
			}
			wa, wb, meets := side(r[0], r[1], c.pa, c.nb, amount)
			if meets && math.Abs(wa-wb) > 1e-6*(1+max(wa, wb)) {
				return nil, fmt.Errorf("bevel: the %s widths of edge %d-%d differ at its two ends where it meets another bevelled edge, which is not evaluated", map[bool]string{true: "Percent", false: "Absolute"}[percent], e[0], e[1])
			}
			// Sides holds the start in the left face, the start in the right, the end in the left and the end in the right.
			if k == 0 {
				out[i][0], out[i][2] = wa, wb
			} else {
				out[i][3], out[i][1] = wa, wb
			}
		}
	}
	return out, nil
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
	// NoLoopSlide turns off Blender's Loop Slide, which lets bevels of different widths meet on an edge between them (beveller.solveWidths).
	NoLoopSlide bool
	// Material is the slot of the new faces, -1 to take the slot of the face each comes from.
	Material int32
	// MarkSeam and MarkSharp carry seams and sharp marks across a corner patch: where two or more of its vertex's edges have the mark, the profiles of the others take it too.
	MarkSeam, MarkSharp bool
	// HardenNormals gives the mesh custom normals that keep the original faces shaded as they were, without the new faces, and shade the new faces smoothly into them: a corner of a bevel along a face takes that face's normal, a point inside a profile the mean of the normals of the two faces of the bevel either side of it, and the middle of a corner patch its faces' normals weighted by their angles there.
	HardenNormals bool
	// VertexSlides, when set, bevels vertices rather than Edges, as Blender's Bevel affecting vertices does: each key is a vertex to bevel and the other end of one of its edges, and its value how far along that edge from the vertex the vertex's new vertex lies. Each vertex's every edge needs one.
	VertexSlides map[[2]int32]float64
	// CopyPoints gives each new vertex the point attributes of the vertex it is made from, as the Mesh Bevel node does, rather than interpolating them as the modifier does.
	CopyPoints bool
	// MiterOuter and MiterInner are the miters of the outer and inner angles between bevelled edges, BevelMiterSharp, BevelMiterPatch (outer only) or BevelMiterArc, and Spread how far an inner Arc spreads its ends along the edges; bevel_miter.go describes them.
	MiterOuter, MiterInner int
	Spread                 float64
	// Custom, when set, is the profile in place of Shape's superellipse, as bevel_profile.go describes.
	Custom *CurveProfile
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
	// Differs names the values of the new elements that may differ from Blender's (beveller.differs).
	Differs []string
}

// BevelMesh bevels edges of m as Blender 5.2's Bevel does with the Superellipse profile, written from the manual and Blender's observed output: each face along a bevelled edge gives up a strip as wide as the width, a run of Segments faces across a superellipse profile joins the two faces, and where three or more bevelled edges meet a corner patch closes the gap. It also returns each face's kind, an original face, a face of an edge's bevel or of a vertex's corner patch, and the edges along the sides and the middle of each bevel.
//
// The vertices about each vertex of a bevelled edge lie where bevel_groups.go puts them, concave corners, faces split by edges that are not bevelled, the ends of bevels and the border of an open mesh included, bevels of different widths sliding along the edges between them. A corner patch of one segment is a face through its corners and one of more the sector grids bevel_vmesh.go builds: the box corner's patch mapped onto a corner of three edges of equal widths, and on other corners of up to eight edges the patch of Blender's fallback rule. The profile's points divide the superellipse into chords of equal length, as Blender's do, but where a profile ends on a patch it is the patch's boundary, which differs for a number of segments other than a power of two. The new vertices and faces follow the kept ones, in kiln's own order. Each face takes the face attributes, flat shading and material slot among them, of the face it comes from: a strip's faces the face along the edge each lies nearer, the middle one of an odd number the edge's right face, or over a UV seam the face the seams' order puts first, and the faces that close a vertex those bevel_close.go picks. The other attributes carry over as carry describes.
//
// These are errors: bevelled edges of different widths within 2 degrees of a line at a vertex; an edge that is not bevelled in line with one that is, between it and another; a point between two bevelled edges at the very edge of a face, which two faces may hold; faces that lie back to back about a vertex, the two sides of a sheet, with edges that are not bevelled between them; a bevel of two or more segments ending beside a face reflex at the vertex on an edge not square to it, or beside an edge within 2 degrees of running along it; and of the corner patches of two or more segments, one where the faces either side of a bevelled edge are folded back onto each other, one where a bevelled edge meets two in line in nearly the same plane, one of two edges so nearly in line that Blender may take them for one, and one of the square profile in an even number of segments, but at the corners that take the box corner's.
//
// MiterOuter, MiterInner and Spread replace the points where offsets meet at a vertex of two or more bevelled edges by chains of points (bevel_miter.go), closed in one segment by a face through their ring and in more by a patch of the corner kind, for a number of segments that is a power of two and a profile other than the square one; an outer Arc of two segments whose arms differ, an inner Arc on an edge that also slides at its other end, miters with Clamp Overlap narrowing the bevel, with Mark Seam, Mark Sharp or Harden Normals, among widths that slide a vertex to different places, or with the custom profile are errors. Custom replaces the superellipse by a CurveProfile sampled and oriented as Blender does (bevel_profile.go), along edges and chains of edges and at corners of three or more bevelled edges in one segment; its corner patches of more segments, a vertex bevel and Harden Normals with it are errors.
func BevelMesh(m *blend.Mesh, opts BevelOptions) (*Bevelled, error) {
	if opts.Segments < 1 {
		return nil, fmt.Errorf("bevel: %d segments", opts.Segments)
	}
	if opts.Shape <= 0 || opts.Shape > 1 {
		return nil, fmt.Errorf("bevel: profile shape %v is outside (0, 1]", opts.Shape)
	}
	if opts.Custom != nil && (opts.VertexSlides != nil || opts.HardenNormals) {
		return nil, errors.New("bevel: the custom profile on a vertex bevel or with Harden Normals is not evaluated")
	}
	b := newBeveller(m, opts)
	if err := b.checkSize(); err != nil {
		return nil, err
	}
	f := 1.0
	if opts.Clamp && opts.VertexSlides == nil {
		f = b.clampFactor()
	}
	if err := b.run(); err != nil {
		return nil, err
	}
	if opts.Clamp && opts.VertexSlides != nil {
		f = b.clampSlides()
	}
	if f < 1 {
		if len(b.mitres) > 0 {
			return nil, errors.New("bevel: Clamp Overlap narrowing a bevel with miters is not evaluated")
		}
		opts.Width *= f
		if opts.VertexSlides != nil {
			slides := make(map[[2]int32]float64, len(opts.VertexSlides))
			for k, d := range opts.VertexSlides {
				slides[k] = d * f
			}
			opts.VertexSlides = slides
		}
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
	if len(b.mitres) > 0 && (opts.MarkSeam || opts.MarkSharp || opts.HardenNormals) {
		return nil, errors.New("bevel: Mark Seam, Mark Sharp and Harden Normals with miters are not evaluated")
	}
	res := b.carry()
	if opts.MarkSeam {
		b.markPatches(res, true)
	}
	if opts.MarkSharp {
		b.markPatches(res, false)
	}
	if opts.HardenNormals {
		if err := b.hardenNormals(res); err != nil {
			return nil, err
		}
	}
	out := &Bevelled{Mesh: res, Differs: b.differs(), Faces: b.kinds, Outer: make([]bool, len(b.out.Edges)), Mid: make([]bool, len(b.out.Edges))}
	for i, e := range b.out.Edges {
		k := edgeKey(e[0], e[1])
		out.Outer[i], out.Mid[i] = b.outer[k], b.mid[k]
	}
	return out, nil
}

// bevelEdge is a bevelled edge's start vertex and its widths, as BevelOptions.Sides orders them, and the widths asked for, which solveWidths leaves.
type bevelEdge struct {
	start int32
	w     [4]float64
	asked [4]float64
}

type beveller struct {
	m *blend.Mesh
	// edges are m's edges, as Blender numbers them, and edgeIndex each one's index by its two vertices.
	edges     [][2]int32
	edgeIndex map[[2]int32]int32
	opts      BevelOptions
	pos       []vec3
	face      []int32
	next      []int32
	prev      []int32
	width     map[[2]int32]bevelEdge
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
	// srcFace is the face of m each face of out comes from, cornerFace the face of m whose corner values each corner of out takes and cornerAt the point of that face it takes them at, and edgeSource the edge of m each edge of out along an original face comes from, by its two vertices, -1 for none.
	srcFace    []int32
	cornerAt   []vec3
	cornerFace []int32
	edgeSource map[[2]int32]int32
	// profileEdges are the edges of out along a profile across an original face, each with the edge of m the face comes to the vertex by, -1 for none; stripEdge is the edge of m each face of out along a bevel comes from, -1 for the others; and vertFrom the face and point a new vertex takes its point values from where no original face uses it.
	profileEdges map[[2]int32]int32
	stripEdge    []int32
	vertFrom     map[int32]vertSource
	// about holds the vertices of bevelled edges, mids the corner of the profile across an edge at a vertex, by the vertex and the edge's other end, where it is not the vertex itself, and adjusted says solveWidths changed the widths.
	about    map[int32]*bevelVertex
	mids     map[[2]int32]vec3
	adjusted bool
	// uv holds the UV seams, once worked out, and unwelded the vertices whose new corners keep their own UVs.
	uv *uvSeams
	// tied says two faces of m have an equal claim to a new vertex's point values.
	tied     bool
	unwelded map[int32]bool
	// harden names, for each corner of out, the faces of out whose normals Harden Normals gives it: one face, the mean of two, -1 for the middle of a corner patch and -2 for a corner of an original face. stripFace is the first face of out along each bevelled edge, its segments following from the edge's first face, and patchEnds each patched vertex's profiles.
	harden    [][2]int32
	stripFace map[[2]int32]int32
	patchEnds map[int32][]patchEnd
	// ends holds the vertex at each bevel's end, by its profile's two ends, once for each bevel that ends on that profile.
	ends map[[2]int32][]int32
	// vmesh holds the corner patches buildPatches makes, by vertex, and stripMean the two faces of a bevel either side of each point inside its profiles.
	vmesh     map[int32]*vpatch
	stripMean map[int32][2]int32
	// mitres holds the vertices whose miters add points, chains the points each face corner at such a vertex becomes, in its face's winding order, and starts the end of each profile of the custom profile its first point lies at, by the profile's two ends.
	mitres map[int32]*mitreVertex
	chains map[int32][]int32
	starts map[[2]int32]int32
	// samples are the custom profile's points, once worked out, and fn the faces' normals.
	samples [][2]float64
	fn      []vec3
}

// clampSlides is the largest factor, at most 1, by which the widths of a vertex bevel may be scaled so that along no edge do the new vertices of its two ends pass each other.
func (b *beveller) clampSlides() float64 {
	f := 1.0
	for k, id := range b.slide {
		reach := func(k [2]int32, id int32) float64 { return len3(sub3(b.position(id), b.pos[k[0]])) }
		sum := reach(k, id)
		if other, ok := b.slide[[2]int32{k[1], k[0]}]; ok {
			sum += reach([2]int32{k[1], k[0]}, other)
		}
		if l := len3(sub3(b.pos[k[1]], b.pos[k[0]])); sum > l {
			f = min(f, l/sum)
		}
	}
	return f
}

// maxBevelSegments is the most segments kiln bevels with, five times as many as Blender's modifier takes; its Mesh Bevel node takes any number.
const maxBevelSegments = 5000

// checkSize returns an error when the bevel has more than maxBevelSegments segments or makes more faces than blend.MaxGrown: a strip along each bevelled edge and, where three or more meet, a patch of a sector grid per edge.
func (b *beveller) checkSize() error {
	n := b.opts.Segments
	if n > maxBevelSegments {
		return fmt.Errorf("bevel: it has %d segments, and kiln bevels with at most %d", n, maxBevelSegments)
	}
	meeting := map[int32]int{}
	for e := range b.width {
		meeting[e[0]]++
		meeting[e[1]]++
	}
	for e := range b.opts.VertexSlides {
		meeting[e[0]]++
	}
	faces := len(b.width) * n
	for _, k := range meeting {
		if k >= 3 {
			faces += k * (n/2 + 1) * (n/2 + 1)
		}
	}
	if err := blend.CheckGrown("faces", faces); err != nil {
		return fmt.Errorf("bevel: %d segments: %w", n, err)
	}
	return nil
}

// clampFactor is the largest factor, at most 1, by which the widths may be scaled so that in no face does a side of the bevel shrink to nothing: along an edge, bevelled or not, the lines the bevels of the face's edges before and after it leave (each edge's own width in the face at that end, 0 for one that is not bevelled) move towards each other, and the edge's own bevel moves along with its corners' angles.
func (b *beveller) clampFactor() float64 {
	f := 1.0
	width := func(c, v int32) float64 {
		w, _ := b.offset(c, v)
		return max(w, 0)
	}
	for c := range b.m.CornerVerts {
		c := int32(c)
		p, n := b.prev[c], b.next[c]
		v, u, x, y := b.vert(c), b.vert(n), b.vert(p), b.vert(b.next[n])
		sum := 0.0
		for _, end := range [2]struct{ at, to, other, beside int32 }{{v, u, x, p}, {u, v, y, n}} {
			d, e := b.unit(end.at, end.to), b.unit(end.at, end.other)
			if sin := len3(cross3(d, e)); sin > 1e-6 {
				sum += (width(end.beside, end.at) + width(c, end.at)*dot3(d, e)) / sin
			}
		}
		if l := len3(sub3(b.pos[u], b.pos[v])); sum > l {
			f = min(f, l/sum)
		}
	}
	return f
}

func newBeveller(m *blend.Mesh, opts BevelOptions) *beveller {
	b := &beveller{m: m, opts: opts, width: map[[2]int32]bevelEdge{}, outer: map[[2]int32]bool{}, mid: map[[2]int32]bool{}, about: map[int32]*bevelVertex{}, mids: map[[2]int32]vec3{}, unwelded: map[int32]bool{}, corners: map[[2]int32][]int32{}, at: map[int32]int32{}, chains: map[int32][]int32{}, slide: map[[2]int32]int32{}, profiles: map[[2]int32][]int32{}, meet: map[int32]bool{}, vertFrom: map[int32]vertSource{}}
	for _, p := range m.Positions {
		b.pos = append(b.pos, f64(p))
	}
	b.edges = meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges)
	b.edgeIndex = make(map[[2]int32]int32, len(b.edges))
	for i, e := range b.edges {
		b.edgeIndex[edgeKey(e[0], e[1])] = int32(i)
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
		if opts.VertexSlides != nil {
			break
		}
		w := opts.Width
		if opts.Widths != nil {
			w *= opts.Widths[i]
		}
		be := bevelEdge{start: e[0], w: [4]float64{w, w, w, w}}
		if opts.Sides != nil {
			be.w = opts.Sides[i]
		}
		be.asked = be.w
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
	return e.w[b.side(e, c, v)], true
}

// side is the index in e's widths of the one in the face corner c runs along e in, at e's end v.
func (b *beveller) side(e bevelEdge, c, v int32) int {
	i := 0
	if b.vert(c) != e.start {
		i = 1
	}
	if v != e.start {
		i += 2
	}
	return i
}

// setOffset changes the width offset returns to w.
func (b *beveller) setOffset(c, v int32, w float64) {
	k := edgeKey(b.vert(c), b.vert(b.next[c]))
	e := b.width[k]
	e.w[b.side(e, c, v)] = w
	b.width[k] = e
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
	for _, k := range sortedKeys(b.width) {
		e, cs := b.width[k], b.corners[k]
		if len(cs) != 2 {
			// An edge at the border of an open mesh, of no face or of more than two is not bevelled.
			delete(b.width, k)
			continue
		}
		if b.vert(cs[0]) != b.vert(b.next[cs[1]]) {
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
	for k := range b.opts.VertexSlides {
		touched[k[0]] = true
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
	// Each corner at a bevelled vertex becomes the point of its group of faces (bevel_groups.go).
	var bevelled []int32
	for v, cs := range vcorners {
		if len(cs) == 0 {
			continue
		}
		place := b.groupVertex
		if b.opts.VertexSlides != nil {
			place = b.vertexSlides
		} else {
			bevelled = append(bevelled, int32(v))
		}
		if err := place(int32(v), cs); err != nil {
			return err
		}
	}
	if err := b.solveWidths(bevelled); err != nil {
		return err
	}
	for _, v := range bevelled {
		if err := b.placeGroups(v); err != nil {
			return err
		}
	}
	if err := b.mitreAll(vcorners); err != nil {
		return err
	}
	if b.opts.Custom != nil {
		if err := b.orientProfiles(); err != nil {
			return err
		}
	}
	if err := b.buildPatches(vcorners); err != nil {
		return err
	}
	// Faces: the original ones, their corners at bevelled vertices replaced, then each edge's strip, then each corner patch.
	out := &blend.Mesh{Name: m.Name, Materials: m.Materials}
	b.srcFace, b.cornerAt, b.cornerFace, b.edgeSource, b.profileEdges, b.stripEdge = nil, nil, nil, map[[2]int32]int32{}, map[[2]int32]int32{}, nil
	b.harden, b.stripFace, b.patchEnds, b.ends, b.stripMean = nil, map[[2]int32]int32{}, map[int32][]patchEnd{}, map[[2]int32][]int32{}, map[int32][2]int32{}
	// stripEdge is the edge of m along whose bevel emit's faces lie, -1 for none.
	stripEdge := int32(-1)
	// emit adds a face of vertices vs made from face src, each corner taking the values of face from[i], or src when from is nil, at the point at[i], or at its own vertex when at is nil.
	emit := func(vs []int32, src int32, kind int, at []vec3, from []int32) {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		out.CornerVerts = append(out.CornerVerts, vs...)
		for i, id := range vs {
			p, f := b.position(id), src
			if at != nil {
				p = at[i]
			}
			if from != nil {
				f = from[i]
			}
			b.cornerAt, b.cornerFace = append(b.cornerAt, p), append(b.cornerFace, f)
			b.harden = append(b.harden, [2]int32{-2, -2})
		}
		b.srcFace = append(b.srcFace, src)
		b.stripEdge = append(b.stripEdge, stripEdge)
		b.kinds = append(b.kinds, kind)
	}
	for f := range m.Faces() {
		lo, hi := m.Face(f)
		var vs []int32
		// along holds, for each corner of the new face, the edge of m the edge from it to the next corner comes from, and inProfile, for an edge along a corner's profile, the edge of m the face comes to the corner by, and -2 for the others.
		var along, inProfile []int32
		for c := lo; c < hi; c++ {
			v := m.CornerVerts[c]
			n0 := len(vs)
			switch {
			case !touched[v]:
				vs = append(vs, index[v])
			case b.hasAt(int32(c)):
				vs = append(vs, b.chainOf(int32(c))...)
			default:
				// A face that meets the vertex by two edges that are not bevelled takes the profile between their slides.
				p, n := m.CornerVerts[b.prev[c]], m.CornerVerts[b.next[c]]
				prof, err := b.profile(b.slide[[2]int32{v, p}], b.slide[[2]int32{v, n}], v, b.pos[v])
				if err != nil {
					return err
				}
				vs = append(vs, prof...)
			}
			// The edges of a corner's profile, as Blender's do, come from the edge the face leaves the vertex by, as does the edge on to the next corner.
			e, ok := b.edgeIndex[edgeKey(v, m.CornerVerts[b.next[c]])]
			if !ok {
				e = -1
			}
			in, ok := b.edgeIndex[edgeKey(m.CornerVerts[b.prev[c]], v)]
			if !ok {
				in = -1
			}
			for i := range len(vs) - n0 {
				along = append(along, e)
				if n0+i+1 < len(vs) {
					inProfile = append(inProfile, in)
				} else {
					inProfile = append(inProfile, -2)
				}
			}
		}
		for i, e := range along {
			k := edgeKey(vs[i], vs[(i+1)%len(vs)])
			b.edgeSource[k] = e
			if inProfile[i] != -2 {
				b.profileEdges[k] = inProfile[i]
			}
		}
		emit(vs, int32(f), BevelOriginal, nil, nil)
	}
	keys := sortedKeys(b.width)
	inline := map[int32][]inlineEnd{}
	for _, k := range keys {
		cs := b.corners[k]
		c1, c2 := cs[0], cs[1]
		u, v := b.vert(c1), b.vert(b.next[c1])
		pu, err := b.edgeEnd(u, k, b.lastOf(c1), b.firstOf(b.next[c2]))
		if err != nil {
			return err
		}
		pv, err := b.edgeEnd(v, k, b.firstOf(b.next[c1]), b.lastOf(c2))
		if err != nil {
			return err
		}
		b.ends[edgeKey(pu[0], pu[len(pu)-1])] = append(b.ends[edgeKey(pu[0], pu[len(pu)-1])], u)
		b.ends[edgeKey(pv[0], pv[len(pv)-1])] = append(b.ends[edgeKey(pv[0], pv[len(pv)-1])], v)
		n := b.opts.Segments
		// Each face of the strip takes the attributes of the face it lies nearer, the middle one of an odd number the right face's.
		left, right := b.face[c1], b.face[c2]
		fromLeft := u == b.width[k].start
		if !fromLeft {
			left, right = right, left
		}
		// Each point of the profile takes its corner values from the face on its side of the profile's middle, at its own position, and a point at the middle from the face of the strip, at the nearest point of the edge. Where the bevel has an odd number of segments and the edge is a UV seam, the face in the middle takes all its values from the one of the two faces first in the seams' order, and the point the other side of the middle moves onto the edge.
		uv := b.uvSeams()
		overSeam, mid, moved := n%2 == 1 && uv.seam[k], right, -1
		if overSeam {
			mid, moved = b.face[c1], n/2+1
			if uv.before(b.face[c2], b.face[c1]) {
				mid, moved = b.face[c2], n/2
			}
		}
		at := func(id int32, i int, src int32) (vec3, int32) {
			p, f := b.position(id), right
			if fromLeft == (2*i < n) {
				f = left
			}
			if 2*i == n || i == moved {
				p = b.onEdge(p, k)
			}
			if 2*i == n || overSeam {
				f = src
			}
			return p, f
		}
		base := int32(len(b.kinds))
		b.stripFace[k] = base
		for i := 1; i < n; i++ {
			b.stripMean[pu[i]], b.stripMean[pv[i]] = [2]int32{base + int32(i) - 1, base + int32(i)}, [2]int32{base + int32(i) - 1, base + int32(i)}
		}
		// A corner on the profile's first or last point takes the normal of the face it lies in, and one inside it the mean of the faces either side.
		hardenAt := func(i int) [2]int32 {
			switch i {
			case 0:
				return [2]int32{b.face[c1], -1}
			case n:
				return [2]int32{b.face[c2], -1}
			}
			return [2]int32{base + int32(i) - 1, base + int32(i)}
		}
		for i := range n {
			j := i
			if !fromLeft {
				j = n - 1 - i
			}
			src := right
			switch {
			case 2*j+1 < n:
				src = left
			case 2*j+1 == n:
				src = mid
			}
			vs, is := []int32{pv[i], pu[i], pu[i+1], pv[i+1]}, []int{i, i, i + 1, i + 1}
			ps, fs := make([]vec3, 4), make([]int32, 4)
			for c := range vs {
				ps[c], fs[c] = at(vs[c], is[c], src)
			}
			stripEdge = b.edgeIndex[k]
			emit(vs, src, BevelEdgeFace, ps, fs)
			h := b.harden[len(b.harden)-4:]
			for c := range h {
				h[c] = hardenAt(is[c])
			}
		}
		stripEdge = -1
		for _, end := range [2]struct {
			v    int32
			prof []int32
		}{{u, pu}, {v, pv}} {
			// A profile that ends on the only two edges of its vertex that are not bevelled is shared with the bevel of an edge in line with this one.
			gs := b.about[end.v].groups
			if len(gs) == 2 && len(gs[0].faces) == 2 && len(gs[1].faces) == 2 && !b.meet[end.prof[0]] && !b.meet[end.prof[n]] {
				inline[end.v] = append(inline[end.v], inlineEnd{k, end.prof})
			}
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
	b.inlineEdges(inline)
	for v, cs := range vcorners {
		if len(cs) == 0 {
			continue
		}
		if b.opts.VertexSlides != nil {
			if err := b.vertexPatch(int32(v), cs, emit); err != nil {
				return err
			}
		} else if err := b.closeVertex(int32(v), b.about[int32(v)], emit); err != nil {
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
	b.out = out
	return nil
}

// inlineEnd is the profile of a bevelled edge at an end it shares with the bevel of an edge in line with it.
type inlineEnd struct {
	edge [2]int32
	prof []int32
}

// inlineEdges gives the edges of each profile two bevels in line share their sources: as Blender's evidently do, the edge that leaves the vertex from the face the bevelled edge of the higher index comes to it by, with a seam or sharp mark only where the other edge the profile ends on has one too.
func (b *beveller) inlineEdges(inline map[int32][]inlineEnd) {
	slideEdge := make(map[int32][2]int32, len(b.slide))
	for k, id := range b.slide {
		slideEdge[id] = edgeKey(k[0], k[1])
	}
	for v, ends := range inline {
		// A point that keeps to the offsets lies off the edge between its two faces, but ends the profile on it all the same.
		if bv := b.about[v]; bv != nil {
			for _, g := range bv.groups {
				if _, ok := slideEdge[g.id]; !ok && g.kind != groupEnd && len(g.faces) == 2 {
					slideEdge[g.id] = edgeKey(v, g.faces[0].out)
				}
			}
		}
		top := slices.MaxFunc(ends, func(x, y inlineEnd) int { return int(b.edgeIndex[x.edge] - b.edgeIndex[y.edge]) })
		for _, c := range b.corners[top.edge] {
			at := b.next[c]
			if b.vert(at) != v {
				continue
			}
			out := edgeKey(v, b.vert(b.next[at]))
			other, ok := slideEdge[top.prof[0]]
			if other == out {
				other, ok = slideEdge[top.prof[len(top.prof)-1]]
			}
			index := int32(-1)
			if ok {
				index = b.edgeIndex[other]
			}
			for i := range len(top.prof) - 1 {
				k := edgeKey(top.prof[i], top.prof[i+1])
				b.edgeSource[k], b.profileEdges[k] = b.edgeIndex[out], index
			}
		}
	}
}

// vertSource is the face of b.m and the point in it a new vertex takes its point values from.
type vertSource struct {
	face int32
	at   vec3
}

// firstFace is the face of the highest index along the edge of vertex v with the lowest index, which Blender evidently takes for a corner patch.
func (b *beveller) firstFace(v int32) int32 {
	var first [2]int32
	found := false
	for _, e := range b.edges {
		if e[0] == v || e[1] == v {
			first, found = edgeKey(e[0], e[1]), true
			break
		}
	}
	f := int32(-1)
	if found {
		for _, c := range b.corners[first] {
			f = max(f, b.face[c])
		}
	}
	return f
}

// onEdge is the point of edge k nearest p, one of its ends where p lies beyond it.
func (b *beveller) onEdge(p vec3, k [2]int32) vec3 {
	o := b.pos[k[0]]
	e := sub3(b.pos[k[1]], o)
	l := math.Sqrt(dot3(e, e))
	return add3(o, scale3(e, max(0, min(l, dot3(sub3(p, o), e)/l))/l))
}

// sortedKeys are m's keys in order, for a loop that may return an error or keep one of several values, which must not hang on the order a map is walked in.
func sortedKeys[V any](m map[[2]int32]V) [][2]int32 {
	return slices.SortedFunc(maps.Keys(m), cmpKey)
}

func cmpKey(x, y [2]int32) int {
	if x[0] != y[0] {
		return int(x[0] - y[0])
	}
	return int(x[1] - y[1])
}

// hasAt says whether face corner c has a point of its own, or a chain of them.
func (b *beveller) hasAt(c int32) bool {
	_, ok := b.at[c]
	return ok || b.chains[c] != nil
}

// slideTo returns the vertex a vertex bevel slides v to by offset along its edge to vertex to, made once for both faces that slide along it.
func (b *beveller) slideTo(v, to int32, offset vec3) (int32, error) {
	p := add3(b.pos[v], offset)
	k := [2]int32{v, to}
	if id, ok := b.slide[k]; ok {
		if len3(sub3(b.position(id), p)) > 1e-6*(1+len3(p)) {
			return 0, fmt.Errorf("bevel: vertex %d slides to different places along one edge", v)
		}
		return id, nil
	}
	id := b.add(p, v)
	b.slide[k] = id
	return id, nil
}

// edgeEnd returns the profile across bevelled edge k at its end v, from the vertex in the edge's first face to the one in its second. Its corner is the vertex, or where three or more bevelled edges meet the place placeGroups puts it.
func (b *beveller) edgeEnd(v int32, k [2]int32, from, to int32) ([]int32, error) {
	other := k[0]
	if other == v {
		other = k[1]
	}
	mid, ok := b.mids[[2]int32{v, other}]
	if !ok {
		mid = b.pos[v]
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
	if !ok && b.opts.Custom != nil && n > 1 {
		var err error
		if ids, err = b.customProfile(key, src, mid); err != nil {
			return nil, err
		}
		b.profiles[key], ok = ids, true
	}
	if !ok {
		A, B := b.position(key[0]), b.position(key[1])
		C := sub3(add3(A, B), mid)
		ids = []int32{key[0]}
		if flatProfile(A, B, mid) {
			for _, p := range evenRun(A, B, n)[1:n] {
				ids = append(ids, b.add(p, src))
			}
		} else {
			for _, q := range superellipse(n, b.opts.Shape)[1:n] {
				ids = append(ids, b.add(add3(C, add3(scale3(sub3(B, C), q[0]), scale3(sub3(A, C), q[1]))), src))
			}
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

// around returns the corners cs of vertex v in order about it, each across the incoming edge of the one before.
func (b *beveller) around(v int32, cs []int32) ([]int32, error) {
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
			return nil, fmt.Errorf("bevel: the faces about vertex %d do not close around it", v)
		}
		order = append(order, nxt)
	}
	return order, nil
}

// superExponent is the exponent r of the superellipse |x|^r + |y|^r = 1 of profile shape s, whose middle is (sqrt(s), sqrt(s)): 2 for 0.5, 1 for 0.25 and infinite for 1. Blender bevels with the square profile from shape 0.95 up, as its float holds the shape (0.9499 still curves, 0.95 puts a profile's middle on the square corner).
func superExponent(s float64) float64 {
	if float32(s) >= 0.95 {
		return math.Inf(1)
	}
	return math.Log(0.25) / math.Log(s)
}

// superellipse returns the n+1 points of Blender's profile of shape s, from (0, 1) to (1, 0) on the quarter of |x|^r + |y|^r = 1 where 0.5 is a circle, 0.25 a straight line and 1 the square corner (1, 1), spaced along it by equal chords, as Blender's are.
//
// Each point takes thousands of evaluations of the curve and every profile of a bevel is the same, so the last one worked out is kept; the caller must not change it.
func superellipse(n int, s float64) [][2]float64 {
	if e := lastEllipse.Load(); e != nil && e.n == n && e.s == s {
		return e.pts
	}
	e := &ellipse{n: n, s: s, pts: equalChords(n, s)}
	lastEllipse.Store(e)
	return e.pts
}

// ellipse is the profile superellipse returned for n and s.
type ellipse struct {
	n   int
	s   float64
	pts [][2]float64
}

var lastEllipse atomic.Pointer[ellipse]

// equalChords works out superellipse's points.
func equalChords(n int, s float64) [][2]float64 {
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
