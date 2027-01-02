package cadcore

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

// BendOptions configures bending a PolyMesh along Axis toward perpendicular Dir by Angle radians.
type BendOptions struct {
	Axis     string  // "x", "y" (default), or "z"
	Dir      string  // perpendicular bend direction (default: "x" for y/z, "y" for x)
	Angle    float64 // total bend angle in radians
	Segments int     // slices along Axis for smooth bending (default 16 when <= 0)
	Frame    *BBox   // the box of the whole that m is one part of and that bends as one; nil bends m by itself
}

// TwistOptions configures twisting a PolyMesh around Axis by Angle radians from min to max bound.
type TwistOptions struct {
	Axis     string  // "x", "y" (default), or "z"
	Angle    float64 // total twist angle in radians
	Segments int     // slices along Axis for smooth twisting (default 16 when <= 0)
	Frame    *BBox   // as in BendOptions
}

// TaperOptions configures linearly tapering the cross-section perpendicular to Axis.
type TaperOptions struct {
	Axis   string  // "x", "y" (default), or "z"
	Factor float64 // cross-section scale at max bound (> 0; 0.5 narrows to 50%, 1.5 flares to 150%)
	Frame  *BBox   // as in BendOptions
}

// ShearOptions configures shearing coordinates along Dir proportional to position along Axis.
type ShearOptions struct {
	Axis   string  // "x", "y" (default), or "z"
	Dir    string  // perpendicular displacement axis (default: "x" for y/z, "y" for x)
	Amount float64 // shear slope (delta_dir / delta_axis)
	Frame  *BBox   // as in BendOptions
}

// WireframeOptions configures converting edges of a PolyMesh into watertight solid struts.
type WireframeOptions struct {
	Thickness float64      // strut diameter (radius = Thickness / 2, > 0)
	Edges     EdgeSelector // optional edge selector (all edges when HasEdges is false)
	HasEdges  bool
	Segments  int    // cross-section sides per strut (default 8, octagonal)
	Material  string // optional material for the resulting struts
}

func parseDeformAxis(axis string, def int) (int, error) {
	switch strings.ToLower(strings.TrimSpace(axis)) {
	case "":
		return def, nil
	case "x":
		return 0, nil
	case "y":
		return 1, nil
	case "z":
		return 2, nil
	default:
		return 0, fmt.Errorf("invalid axis %q; expected x, y or z", axis)
	}
}

func defaultPerpAxis(ax int) int {
	if ax == 0 {
		return 1
	}
	return 0
}

// perpAxes returns the two axes (u, v) such that (e_u, e_v, e_ax) is right-handed.
func perpAxes(ax int) (int, int) {
	switch ax {
	case 0:
		return 1, 2
	case 1:
		return 2, 0
	default:
		return 0, 1
	}
}

// SliceAlong cuts m by segments-1 evenly spaced planes across axis ax, as a bend does.
func SliceAlong(m *PolyMesh, ax, segments int) *PolyMesh {
	return sliceMeshAlongAxis(m, ax, segments, nil, false)
}

// sliceMeshAlongAxis cuts every face of m by segments-1 evenly spaced planes perpendicular to ax and triangulates the strips, so non-linear deformations (bend, twist) curve smoothly while staying watertight. Each edge is cut once for both its faces, and a face gets one strip a slab, whose cuts run straight across it: a plane perpendicular to ax stays flat under both deformations, so points inside a face add nothing to a bend. A twist turns a strip into a saddle, and one diagonal would sink or raise all of a wide face alike, so twist marks the strips of a flat face as Twisted and gives every cut longer than a slab is high a point in its middle, from which the strip is split alike to both sides.
func sliceMeshAlongAxis(m *PolyMesh, ax int, segments int, frame *BBox, twist bool) *PolyMesh {
	own := m.Bounds()
	b := frameOr(frame, own)
	lo := b.Min.Axis(ax)
	span := b.Max.Axis(ax) - lo
	eps := 1e-9 * span
	var planes []float64
	if span >= 1e-12 {
		for s := 1; s < segments; s++ {
			if plane := lo + span*float64(s)/float64(segments); plane > own.Min.Axis(ax) && plane < own.Max.Axis(ax) {
				planes = append(planes, plane)
			}
		}
	}

	out := NewPolyMesh()
	out.Verts = slices.Clone(m.Verts)
	at := func(v int) float64 { return out.Verts[v].Axis(ax) }
	// between returns the range of planes a stretch of the axis crosses, leaving out those within eps of its ends.
	between := func(from, to float64) (int, int) {
		first := sort.Search(len(planes), func(i int) bool { return planes[i] > from+eps })
		last := sort.Search(len(planes), func(i int) bool { return planes[i] >= to-eps })
		return first, max(first, last)
	}
	cuts := make(map[EdgeKey][]int)
	// cut returns the points the planes put on an edge, from its lower end up.
	cut := func(v0, v1 int) []int {
		if at(v0) > at(v1) {
			v0, v1 = v1, v0
		}
		first, last := between(at(v0), at(v1))
		if first == last {
			return nil
		}
		k := MakeEdgeKey(v0, v1)
		if pts, ok := cuts[k]; ok {
			return pts
		}
		p0, p1 := out.Verts[v0], out.Verts[v1]
		pts := make([]int, 0, last-first)
		for _, plane := range planes[first:last] {
			p := p0.Lerp(p1, (plane-p0.Axis(ax))/(p1.Axis(ax)-p0.Axis(ax)))
			p.SetAxis(ax, plane)
			pts = append(pts, out.AddVert(p))
		}
		cuts[k] = pts
		return pts
	}
	addPiece := func(vs []int, f Face) {
		for _, t := range out.TriangulateFace(vs) {
			fi := out.AddFace(t[:], f.Tag, f.Smooth)
			out.Faces[fi].Material, out.Faces[fi].Twisted = f.Material, f.Twisted
		}
	}

	slab := span / float64(max(segments, 1))
	// middle adds the point halfway along a strip's side on a plane, or returns -1 when that side is no longer than a slab is high.
	middle := func(vs []int, plane float64) int {
		a, b := -1, -1
		for _, v := range vs {
			if math.Abs(at(v)-plane) <= eps {
				a, b = b, v
			}
		}
		if a < 0 || out.Verts[a].Sub(out.Verts[b]).Len() <= slab {
			return -1
		}
		p := out.Verts[a].Lerp(out.Verts[b], 0.5)
		p.SetAxis(ax, plane)
		return out.AddVert(p)
	}
	// addSplit fans a strip out from the middle of its lower side, or of its upper one when only that has a middle.
	addSplit := func(vs []int, below, above int, from, to float64, f Face) {
		var fan []int
		for i, v := range vs {
			fan = append(fan, v)
			w := vs[(i+1)%len(vs)]
			for _, side := range []struct {
				mid   int
				plane float64
			}{{below, from}, {above, to}} {
				if side.mid >= 0 && math.Abs(at(v)-side.plane) <= eps && math.Abs(at(w)-side.plane) <= eps {
					fan = append(fan, side.mid)
				}
			}
		}
		hub := below
		if hub < 0 {
			hub = above
		}
		i := slices.Index(fan, hub)
		fan = append(slices.Clone(fan[i:]), fan[:i]...)
		for j := 1; j+1 < len(fan); j++ {
			fi := out.AddFace([]int{fan[0], fan[j], fan[j+1]}, f.Tag, f.Smooth)
			out.Faces[fi].Material, out.Faces[fi].Twisted = f.Material, f.Twisted
		}
	}

	var ring, strip []int
	slice := func(vs []int, f Face) {
		bottom, top := at(vs[0]), at(vs[0])
		for _, v := range vs[1:] {
			bottom, top = min(bottom, at(v)), max(top, at(v))
		}
		first, last := between(bottom, top)
		if first == last {
			addPiece(vs, f)
			return
		}
		f.Twisted = f.Twisted || twist && !f.Smooth
		ring = ring[:0]
		for i, v := range vs {
			w := vs[(i+1)%len(vs)]
			ring = append(ring, v)
			pts := cut(v, w)
			if at(v) <= at(w) {
				ring = append(ring, pts...)
			} else {
				for _, p := range slices.Backward(pts) {
					ring = append(ring, p)
				}
			}
		}
		below := -1
		for s := first; s <= last; s++ {
			from, to := bottom, top
			if s > first {
				from = planes[s-1]
			}
			if s < last {
				to = planes[s]
			}
			strip = strip[:0]
			for _, v := range ring {
				if y := at(v); y >= from-eps && y <= to+eps {
					strip = append(strip, v)
				}
			}
			// Start at the strip's lower left, so neighbouring strips are split along the same diagonal.
			start := 0
			for i, v := range strip {
				if prev := strip[(i+len(strip)-1)%len(strip)]; at(v) <= from+eps && at(prev) > from+eps {
					start = i
				}
			}
			piece := append(slices.Clone(strip[start:]), strip[:start]...)
			above := -1
			if twist && s < last {
				above = middle(piece, to)
			}
			if below < 0 && above < 0 {
				addPiece(piece, f)
			} else {
				addSplit(piece, below, above, from, to, f)
			}
			below = above
		}
	}
	for _, f := range m.Faces {
		if m.flatConvexQuad(f.Verts) {
			slice(f.Verts, f)
			continue
		}
		for _, t := range m.TriangulateFace(f.Verts) {
			slice(t[:], f)
		}
	}

	for k, w := range m.SharpEdges {
		pts, ok := cuts[k]
		if !ok {
			out.SharpEdges[k] = w
			continue
		}
		prev, end := k.A, k.B
		if at(prev) > at(end) {
			prev, end = end, prev
		}
		for _, p := range pts {
			out.SetEdgeSharp(prev, p, w)
			prev = p
		}
		out.SetEdgeSharp(prev, end, w)
	}
	return out
}

// flatConvexQuad reports whether vs is a flat, convex four-sided face.
func (m *PolyMesh) flatConvexQuad(vs []int) bool {
	if len(vs) != 4 {
		return false
	}
	n := m.FaceNormalArea(vs)
	size := n.Len()
	if size == 0 {
		return false
	}
	n = n.Scale(1 / size)
	for i := range vs {
		p, q, r := m.Verts[vs[i]], m.Verts[vs[(i+1)%4]], m.Verts[vs[(i+2)%4]]
		if q.Sub(p).Cross(r.Sub(q)).Dot(n) <= 1e-9*size || math.Abs(q.Sub(p).Dot(n)) > 1e-9*math.Sqrt(size) {
			return false
		}
	}
	return true
}

// Bend bends m along opts.Axis toward opts.Dir by opts.Angle radians.
func Bend(m *PolyMesh, opts BendOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("bend: empty mesh")
	}
	if math.IsNaN(opts.Angle) || math.IsInf(opts.Angle, 0) {
		return nil, fmt.Errorf("bend: angle must be finite, got %v", opts.Angle)
	}
	ax, err := parseDeformAxis(opts.Axis, 1)
	if err != nil {
		return nil, fmt.Errorf("bend: %w", err)
	}
	dirAx, err := parseDeformAxis(opts.Dir, defaultPerpAxis(ax))
	if err != nil {
		return nil, fmt.Errorf("bend: dir: %w", err)
	}
	if dirAx == ax {
		return nil, fmt.Errorf("bend: dir must differ from axis")
	}
	if math.Abs(opts.Angle) < 1e-9 {
		return m.Clone(), nil
	}
	segs := opts.Segments
	if segs <= 0 {
		segs = 16
	}
	if segs > 256 {
		return nil, fmt.Errorf("bend: segments must be at most 256, got %d", segs)
	}

	out := sliceMeshAlongAxis(m, ax, segs, opts.Frame, false)
	b := frameOr(opts.Frame, out.Bounds())
	lo, hi := b.Min.Axis(ax), b.Max.Axis(ax)
	span := hi - lo
	if span < 1e-12 {
		return out, nil
	}
	mid := frameFixed(opts.Frame, lo, hi)
	cDir := (b.Min.Axis(dirAx) + b.Max.Axis(dirAx)) * 0.5
	R := span / opts.Angle

	for vi := range out.Verts {
		p := out.Verts[vi]
		a := p.Axis(ax) - mid
		d := p.Axis(dirAx) - cDir
		if 1.0-d/R <= 1e-6 {
			reach := max(b.Max.Axis(dirAx)-cDir, cDir-b.Min.Axis(dirAx))
			return nil, fmt.Errorf("bend: %.4g deg over a length of %.3g folds the inner side, which lies %.3g from the middle; at most %.3g deg fit", math.Abs(opts.Angle)*180/math.Pi, span, reach, math.Floor(0.95*span/reach*180/math.Pi))
		}
		phi := a / R
		r := R - d
		p.SetAxis(ax, mid+r*math.Sin(phi))
		p.SetAxis(dirAx, cDir+R-r*math.Cos(phi))
		out.Verts[vi] = p
	}
	for fi := range out.Faces {
		out.Faces[fi].Surface = nil
	}
	if rep := out.CheckTopology(); !rep.Watertight || rep.Volume <= 0 {
		return nil, fmt.Errorf("bend: produced invalid geometry (watertight=%v, volume=%g)", rep.Watertight, rep.Volume)
	}
	return out, nil
}

// Twist twists m smoothly around opts.Axis by opts.Angle radians from min to max bound.
func Twist(m *PolyMesh, opts TwistOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("twist: empty mesh")
	}
	if math.IsNaN(opts.Angle) || math.IsInf(opts.Angle, 0) {
		return nil, fmt.Errorf("twist: angle must be finite, got %v", opts.Angle)
	}
	ax, err := parseDeformAxis(opts.Axis, 1)
	if err != nil {
		return nil, fmt.Errorf("twist: %w", err)
	}
	if math.Abs(opts.Angle) < 1e-9 {
		return m.Clone(), nil
	}
	segs := opts.Segments
	if segs <= 0 {
		segs = 16
	}
	if segs > 256 {
		return nil, fmt.Errorf("twist: segments must be at most 256, got %d", segs)
	}

	out := sliceMeshAlongAxis(m, ax, segs, opts.Frame, true)
	b := frameOr(opts.Frame, out.Bounds())
	lo, hi := b.Min.Axis(ax), b.Max.Axis(ax)
	span := hi - lo
	if span < 1e-12 {
		return out, nil
	}
	u, v := perpAxes(ax)
	cu := (b.Min.Axis(u) + b.Max.Axis(u)) * 0.5
	cv := (b.Min.Axis(v) + b.Max.Axis(v)) * 0.5

	turnFrom := 0.5
	if opts.Frame != nil {
		turnFrom = 0
	}
	for vi := range out.Verts {
		p := out.Verts[vi]
		t := (p.Axis(ax) - lo) / span
		phi := (t - turnFrom) * opts.Angle
		c, s := math.Cos(phi), math.Sin(phi)
		du, dv := p.Axis(u)-cu, p.Axis(v)-cv
		p.SetAxis(u, cu+du*c-dv*s)
		p.SetAxis(v, cv+du*s+dv*c)
		out.Verts[vi] = p
	}
	for fi := range out.Faces {
		out.Faces[fi].Surface = nil
	}
	if rep := out.CheckTopology(); !rep.Watertight || rep.Volume <= 0 {
		return nil, fmt.Errorf("twist: produced invalid geometry (watertight=%v, volume=%g)", rep.Watertight, rep.Volume)
	}
	return out, nil
}

// Taper linearly scales the cross-section perpendicular to opts.Axis from 1 at min bound to opts.Factor at max bound.
func Taper(m *PolyMesh, opts TaperOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("taper: empty mesh")
	}
	if math.IsNaN(opts.Factor) || math.IsInf(opts.Factor, 0) || opts.Factor <= 0 {
		return nil, fmt.Errorf("taper: factor must be finite and positive, got %v", opts.Factor)
	}
	ax, err := parseDeformAxis(opts.Axis, 1)
	if err != nil {
		return nil, fmt.Errorf("taper: %w", err)
	}
	if math.Abs(opts.Factor-1.0) < 1e-9 {
		return m.Clone(), nil
	}

	out := m.Clone()
	b := frameOr(opts.Frame, out.Bounds())
	lo, hi := b.Min.Axis(ax), b.Max.Axis(ax)
	span := hi - lo
	if span < 1e-12 {
		return out, nil
	}
	u, v := perpAxes(ax)
	cu := (b.Min.Axis(u) + b.Max.Axis(u)) * 0.5
	cv := (b.Min.Axis(v) + b.Max.Axis(v)) * 0.5

	for vi := range out.Verts {
		p := out.Verts[vi]
		t := (p.Axis(ax) - lo) / span
		s := 1.0 + (opts.Factor-1.0)*t
		p.SetAxis(u, cu+(p.Axis(u)-cu)*s)
		p.SetAxis(v, cv+(p.Axis(v)-cv)*s)
		out.Verts[vi] = p
	}
	for fi := range out.Faces {
		out.Faces[fi].Surface = nil
	}
	if rep := out.CheckTopology(); !rep.Watertight || rep.Volume <= 0 {
		return nil, fmt.Errorf("taper: produced invalid geometry (watertight=%v, volume=%g)", rep.Watertight, rep.Volume)
	}
	return out, nil
}

// Shear shears coordinates along opts.Dir proportional to position along opts.Axis.
func Shear(m *PolyMesh, opts ShearOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("shear: empty mesh")
	}
	if math.IsNaN(opts.Amount) || math.IsInf(opts.Amount, 0) {
		return nil, fmt.Errorf("shear: amount must be finite, got %v", opts.Amount)
	}
	ax, err := parseDeformAxis(opts.Axis, 1)
	if err != nil {
		return nil, fmt.Errorf("shear: %w", err)
	}
	dirAx, err := parseDeformAxis(opts.Dir, defaultPerpAxis(ax))
	if err != nil {
		return nil, fmt.Errorf("shear: dir: %w", err)
	}
	if dirAx == ax {
		return nil, fmt.Errorf("shear: dir must differ from axis")
	}
	if math.Abs(opts.Amount) < 1e-9 {
		return m.Clone(), nil
	}

	out := m.Clone()
	b := frameOr(opts.Frame, out.Bounds())
	mid := frameFixed(opts.Frame, b.Min.Axis(ax), b.Max.Axis(ax))
	for vi := range out.Verts {
		p := out.Verts[vi]
		p.SetAxis(dirAx, p.Axis(dirAx)+opts.Amount*(p.Axis(ax)-mid))
		out.Verts[vi] = p
	}
	for fi := range out.Faces {
		out.Faces[fi].Surface = nil
	}
	if rep := out.CheckTopology(); !rep.Watertight || rep.Volume <= 0 {
		return nil, fmt.Errorf("shear: produced invalid geometry (watertight=%v, volume=%g)", rep.Watertight, rep.Volume)
	}
	return out, nil
}

// Wireframe converts the edges of m into watertight solid cylindrical/octagonal struts of diameter opts.Thickness
// joined by spherical vertex hubs, unioned into a single clean manifold solid.
func Wireframe(m *PolyMesh, opts WireframeOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("wireframe: empty mesh")
	}
	if math.IsNaN(opts.Thickness) || math.IsInf(opts.Thickness, 0) || opts.Thickness <= 0 {
		return nil, fmt.Errorf("wireframe: thickness must be finite and positive, got %v", opts.Thickness)
	}
	segs := opts.Segments
	if segs <= 0 {
		segs = 8
	}
	if segs < 3 || segs > 64 {
		return nil, fmt.Errorf("wireframe: segments must be between 3 and 64, got %d", segs)
	}

	canon := m.weldedVerts()
	edgeSet := make(map[EdgeKey]bool)
	if opts.HasEdges {
		for _, ek := range m.SelectEdges(opts.Edges) {
			a, b := canon[ek.A], canon[ek.B]
			if a != b {
				edgeSet[MakeEdgeKey(a, b)] = true
			}
		}
	} else {
		for _, f := range m.Faces {
			nv := len(f.Verts)
			for i := range nv {
				a, b := canon[f.Verts[i]], canon[f.Verts[(i+1)%nv]]
				if a != b {
					edgeSet[MakeEdgeKey(a, b)] = true
				}
			}
		}
	}
	if len(edgeSet) == 0 {
		return nil, fmt.Errorf("wireframe: no edges selected")
	}

	edges := make([]EdgeKey, 0, len(edgeSet))
	usedVerts := make(map[int]bool)
	for ek := range edgeSet {
		if m.Verts[ek.A].Sub(m.Verts[ek.B]).Len() < 1e-9 {
			continue
		}
		edges = append(edges, ek)
		usedVerts[ek.A] = true
		usedVerts[ek.B] = true
	}
	if len(edges) == 0 {
		return nil, fmt.Errorf("wireframe: all selected edges are degenerate")
	}
	slices.SortFunc(edges, func(a, b EdgeKey) int {
		if c := cmp.Compare(a.A, b.A); c != 0 {
			return c
		}
		return cmp.Compare(a.B, b.B)
	})

	verts := make([]int, 0, len(usedVerts))
	for vi := range usedVerts {
		verts = append(verts, vi)
	}
	slices.Sort(verts)

	r := opts.Thickness * 0.5
	rings := max(4, segs/2)

	var solids []*PolyMesh
	// Slight radius bump on vertex hubs ensures strut side faces intersect hubs cleanly without coplanar grazing.
	hubR := r * 1.005
	for _, vi := range verts {
		hub, err := Sphere(hubR, segs, rings)
		if err != nil {
			return nil, fmt.Errorf("wireframe: hub: %w", err)
		}
		hub.Translate(m.Verts[vi])
		solids = append(solids, hub)
	}
	for _, ek := range edges {
		strut := buildStrut(m.Verts[ek.A], m.Verts[ek.B], r, segs)
		if strut != nil {
			solids = append(solids, strut)
		}
	}
	if len(solids) == 0 {
		return nil, fmt.Errorf("wireframe: produced no struts")
	}

	var out *PolyMesh
	if len(solids) == 1 {
		out = solids[0]
	} else {
		var err error
		out, err = BooleanBatch(solids[0], solids[1:], BoolUnion)
		if err != nil {
			return nil, fmt.Errorf("wireframe: boolean union failed: %w", err)
		}
	}

	mat := opts.Material
	if mat == "" {
		// Inherit common material from input mesh if present.
		for _, f := range m.Faces {
			if f.Material != "" {
				mat = f.Material
				break
			}
		}
	}
	if mat != "" {
		for fi := range out.Faces {
			out.Faces[fi].Material = mat
		}
	}
	if rep := out.CheckTopology(); !rep.Watertight || rep.Volume <= 0 {
		return nil, fmt.Errorf("wireframe: produced invalid geometry (watertight=%v, volume=%g)", rep.Watertight, rep.Volume)
	}
	return out, nil
}

// buildStrut constructs a closed watertight n-sided cylindrical strut of radius r from pA to pB.
func buildStrut(pA, pB Vec3, r float64, segs int) *PolyMesh {
	d := pB.Sub(pA)
	length := d.Len()
	if length < 1e-9 {
		return nil
	}
	axis := d.Scale(1.0 / length)
	// Pick a deterministic reference vector not parallel to axis.
	ref := Vec3{0, 1, 0}
	if math.Abs(axis.Dot(ref)) > 0.9 {
		ref = Vec3{1, 0, 0}
	}
	u := ref.Cross(axis).Norm()
	v := axis.Cross(u).Norm()

	mesh := NewPolyMesh()
	bot := make([]int, segs)
	top := make([]int, segs)
	for i := range segs {
		th := 2.0 * math.Pi * float64(i) / float64(segs)
		off := u.Scale(r * math.Cos(th)).Add(v.Scale(r * math.Sin(th)))
		bot[i] = mesh.AddVert(pA.Add(off))
		top[i] = mesh.AddVert(pB.Add(off))
	}
	// Side quads with outward CCW winding (looking from outside: bot[i] -> bot[ni] -> top[ni] -> top[i]
	// has normal (bot[ni]-bot[i]) x (top[i]-bot[i]) = (-sin, cos) x axis = +radial!).
	for i := range segs {
		ni := (i + 1) % segs
		mesh.AddFace([]int{bot[i], bot[ni], top[ni], top[i]}, "sides", true)
	}
	// Bottom cap (outward normal = -axis -> reverse ring order).
	botCap := make([]int, segs)
	for i := range segs {
		botCap[i] = bot[segs-1-i]
	}
	mesh.AddFace(botCap, "cap", false)
	// Top cap (outward normal = +axis -> forward ring order).
	mesh.AddFace(top, "cap", false)
	mesh.MarkSharpLoop(bot, 1.0)
	mesh.MarkSharpLoop(top, 1.0)
	return mesh
}

// A group is bent, twisted, tapered or sheared as one thing: each of its parts moves as the box around the whole does, and the low end of that box stays where it is, as the foot of a crooked house does. A part by itself is deformed about its own middle.

// frameOr is the box a deformation is measured in: that of the whole, or own without one.
func frameOr(frame *BBox, own BBox) BBox {
	if frame == nil {
		return own
	}
	return *frame
}

// frameFixed is the place along an axis from lo to hi that a deformation leaves where it is.
func frameFixed(frame *BBox, lo, hi float64) float64 {
	if frame == nil {
		return (lo + hi) * 0.5
	}
	return lo
}
