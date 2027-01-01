package cadcore

import (
	"cmp"
	"fmt"
	"math"
	"slices"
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

// sliceMeshAlongAxis triangulates m and splits all triangles by segments-1 evenly spaced planes
// perpendicular to ax so non-linear deformations (bend, twist) curve smoothly while staying watertight.
func sliceMeshAlongAxis(m *PolyMesh, ax int, segments int, frame *BBox) *PolyMesh {
	tri := NewPolyMesh()
	tri.Verts = slices.Clone(m.Verts)
	for k, w := range m.SharpEdges {
		tri.SharpEdges[k] = w
	}
	for _, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			fi := tri.AddFace(t[:], f.Tag, f.Smooth)
			tri.Faces[fi].Material = f.Material
		}
	}
	if segments <= 1 {
		return tri
	}
	own := tri.Bounds()
	b := frameOr(frame, own)
	lo, hi := b.Min.Axis(ax), b.Max.Axis(ax)
	span := hi - lo
	if span < 1e-12 {
		return tri
	}
	eps := 1e-9 * span

	cur := tri
	for s := 1; s < segments; s++ {
		plane := lo + span*float64(s)/float64(segments)
		if frame != nil && (plane <= own.Min.Axis(ax) || plane >= own.Max.Axis(ax)) {
			continue
		}
		next := NewPolyMesh()
		next.Verts = slices.Clone(cur.Verts)
		edgeSplit := make(map[EdgeKey]int)
		splitEdge := func(a, b int) int {
			ek := MakeEdgeKey(a, b)
			if idx, ok := edgeSplit[ek]; ok {
				return idx
			}
			pa, pb := cur.Verts[a], cur.Verts[b]
			va, vb := pa.Axis(ax), pb.Axis(ax)
			t := (plane - va) / (vb - va)
			p := pa.Lerp(pb, t)
			p.SetAxis(ax, plane)
			idx := next.AddVert(p)
			edgeSplit[ek] = idx
			if w := cur.EdgeCrease(a, b); w > 0 {
				next.SetEdgeSharp(a, idx, w)
				next.SetEdgeSharp(idx, b, w)
			}
			return idx
		}
		for k, w := range cur.SharpEdges {
			next.SharpEdges[k] = w
		}

		addTri := func(v0, v1, v2 int, f Face) {
			fi := next.AddFace([]int{v0, v1, v2}, f.Tag, f.Smooth)
			next.Faces[fi].Material = f.Material
		}

		for _, f := range cur.Faces {
			if len(f.Verts) != 3 {
				fi := next.AddFace(f.Verts, f.Tag, f.Smooth)
				next.Faces[fi].Material = f.Material
				continue
			}
			vs := [3]int{f.Verts[0], f.Verts[1], f.Verts[2]}
			var side [3]int
			neg, pos := 0, 0
			for i := range 3 {
				d := cur.Verts[vs[i]].Axis(ax) - plane
				if d < -eps {
					side[i] = -1
					neg++
				} else if d > eps {
					side[i] = 1
					pos++
				}
			}
			if neg == 0 || pos == 0 {
				addTri(vs[0], vs[1], vs[2], f)
				continue
			}
			if neg == 1 && pos == 1 {
				// One vertex is on the plane; rotate indices so vs[0] is on the plane.
				rot := 0
				for i := range 3 {
					if side[i] == 0 {
						rot = i
						break
					}
				}
				a, b, c := vs[rot], vs[(rot+1)%3], vs[(rot+2)%3]
				mid := splitEdge(b, c)
				addTri(a, b, mid, f)
				addTri(a, mid, c, f)
				continue
			}
			// One vertex is alone on one side (neg==1, pos==2 or neg==2, pos==1).
			soloSide := 1
			if neg == 1 {
				soloSide = -1
			}
			rot := 0
			for i := range 3 {
				if side[i] == soloSide {
					rot = i
					break
				}
			}
			a, b, c := vs[rot], vs[(rot+1)%3], vs[(rot+2)%3]
			mab := splitEdge(a, b)
			mac := splitEdge(a, c)
			addTri(a, mab, mac, f)
			addTri(mab, b, c, f)
			addTri(mab, c, mac, f)
		}
		// Remove superseded sharp edges that were split.
		for ek := range edgeSplit {
			delete(next.SharpEdges, ek)
		}
		cur = next
	}
	return cur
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

	out := sliceMeshAlongAxis(m, ax, segs, opts.Frame)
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

	out := sliceMeshAlongAxis(m, ax, segs, opts.Frame)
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
