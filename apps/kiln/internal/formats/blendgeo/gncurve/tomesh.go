package gncurve

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// curveToMesh sweeps each profile curve along each curve, scaled by Scale, a field on the curve's points. Without a profile, or with a Profile Curve input that holds no curves, each curve becomes a wire through its evaluated points, closed for a cyclic curve.
//
// It does so in the Curve input and in every geometry its instances place, as Blender 5.2 does: a geometry with curves has its mesh replaced by the swept one, one without keeps its mesh, and each keeps only its mesh and instances, losing its point cloud, volume and Grease Pencil.
//
// Each pair of a curve and a profile, curves first, gives a ring of the profile's evaluated points at each of the curve's evaluated points, placed along the curve's normal, the tangent crossed with the normal, and the tangent; then the edges along the curve for each profile point, the edges around each ring, and a quad for each pair of segments. With Fill Caps, a closed profile on an open curve also closes the first ring, wound backwards, and the last; the caps are sharp faces and their edges sharp, and Fill Caps on gives the mesh those attributes even where it caps nothing. The curve's point attributes are interpolated to the rings' vertices and its curve attributes given to them, then the profile's, which do not replace the curve's.
func curveToMesh(x *gn.Exec) error {
	g, err := x.Geometry("Curve")
	if err != nil {
		return err
	}
	var profile *gn.Curves
	if x.Linked("Profile Curve") {
		pg, err := x.Geometry("Profile Curve")
		if err != nil {
			return err
		}
		if pg.Curves != nil && pg.Curves.Size(gn.Curve) > 0 {
			profile = pg.Curves
		}
	}
	scale, err := x.Field("Scale", gn.TFloat)
	if err != nil {
		return err
	}
	caps, err := x.Single("Fill Caps", gn.TBool)
	if err != nil {
		return err
	}
	out, err := gn.ModifyAll(g, func(g *gn.Geometry) (*gn.Geometry, error) {
		o := g.Copy()
		o.Points, o.Curves, o.Volume, o.GreasePencil = nil, nil, nil, nil
		if g.Curves != nil && g.Curves.Size(gn.Curve) > 0 {
			s, err := gn.NewContext(g.Curves, gn.Point).EvalFull(scale)
			if err != nil {
				return nil, err
			}
			if o.Mesh, err = sweep(g.Curves, profile, s, caps.B[0]); err != nil {
				return nil, err
			}
		}
		return o, nil
	})
	if err != nil {
		return err
	}
	x.Set("Mesh", gn.GeometryValue(out))
	return nil
}

// sweptCurve is a curves component evaluated for sweeping: its evaluated points with their frames and the evaluated values of its attributes.
type sweptCurve struct {
	c        *gn.Curves
	v        *view
	e        *evaluated
	pos      []v3
	tan, nrm []v3
}

func newSwept(c *gn.Curves, frames bool) *sweptCurve {
	m := newMeasure(c)
	s := &sweptCurve{c: c, v: m.v, e: m.e, pos: m.e.pos}
	if frames {
		s.tan, s.nrm = m.evalTangents(), m.evalNormals()
	}
	return s
}

func (s *sweptCurve) run(k int) (lo, n int, cyclic bool) {
	lo, hi := int(s.e.offsets[k]), int(s.e.offsets[k+1])
	return lo, hi - lo, s.v.isCyclic(k)
}

// segments returns the segments of a run of n points: each point to the next, and the last back to the first when the run is cyclic and has more than two points.
func segments(n int, cyclic bool) [][2]int {
	var out [][2]int
	for i := 0; i+1 < n; i++ {
		out = append(out, [2]int{i, i + 1})
	}
	if cyclic && n > 2 {
		out = append(out, [2]int{n - 1, 0})
	}
	return out
}

// values returns the curves' attributes that are not built in at their evaluated points: point attributes interpolated, curve attributes given to their curve's points.
func (s *sweptCurve) values() []*gn.Attribute {
	var out []*gn.Attribute
	for _, a := range s.c.List {
		if _, builtin := gn.Builtin(s.c, a.Name); builtin {
			continue
		}
		switch a.Domain {
		case gn.Point:
			out = append(out, &gn.Attribute{Name: a.Name, Domain: gn.Point, DataType: a.DataType, Data: s.e.interpolate(a.Data, s.c.Size(gn.Point))})
		case gn.Curve:
			data := gn.NewArray(a.Data.Type, len(s.pos))
			full := a.Data.Expand(s.v.curves())
			for k := range s.v.curves() {
				for i := s.e.offsets[k]; i < s.e.offsets[k+1]; i++ {
					data.Copy(int(i), full, k)
				}
			}
			out = append(out, &gn.Attribute{Name: a.Name, Domain: gn.Point, DataType: a.DataType, Data: data})
		}
	}
	return out
}

// sweep returns the mesh of profile swept along curves c, scaled by scale on c's points; a nil profile is a single point at the origin.
func sweep(c, profile *gn.Curves, scale *gn.Array, caps bool) (*gn.Mesh, error) {
	main := newSwept(c, profile != nil)
	scales := main.e.interpolate(scale, c.Size(gn.Point))
	var prof *sweptCurve
	profCurves := 1
	if profile != nil {
		prof = newSwept(profile, false)
		profCurves = prof.v.curves()
		if err := blend.CheckSize("points", len(main.pos), len(prof.pos)); err != nil {
			return nil, err
		}
	}
	m := &gn.Mesh{Edges: [][2]int32{}, FaceOffsets: []int32{0}}
	if len(c.Materials) > 0 {
		m.Src = &blend.Mesh{Materials: c.Materials}
	}
	var pos []v3
	var mainSrc, profSrc []int
	var sharpFace []bool
	var sharpEdge []bool
	for a := range main.v.curves() {
		mlo, mn, mcyc := main.run(a)
		for b := range profCurves {
			plo, pn, pcyc := 0, 1, false
			if prof != nil {
				plo, pn, pcyc = prof.run(b)
			}
			base := int32(len(pos))
			vert := func(i, j int) int32 { return base + int32(i*pn+j) }
			for i := range mn {
				mi := mlo + i
				p := main.pos[mi]
				for j := range pn {
					if prof == nil {
						pos = append(pos, p)
						profSrc = append(profSrc, -1)
					} else {
						q := prof.pos[plo+j].scale(float64(scales.Float(mi)))
						t, n := main.tan[mi], main.nrm[mi]
						pos = append(pos, p.add(n.scale(q[0])).add(t.cross(n).scale(q[1])).add(t.scale(q[2])))
						profSrc = append(profSrc, plo+j)
					}
					mainSrc = append(mainSrc, mi)
				}
			}
			msegs, psegs := segments(mn, mcyc), segments(pn, pcyc)
			for j := range pn {
				for _, s := range msegs {
					m.Edges = append(m.Edges, [2]int32{vert(s[0], j), vert(s[1], j)})
					sharpEdge = append(sharpEdge, false)
				}
			}
			capped := caps && prof != nil && pcyc && !mcyc && pn > 2 && mn > 0
			for i := range mn {
				for _, s := range psegs {
					m.Edges = append(m.Edges, [2]int32{vert(i, s[0]), vert(i, s[1])})
					sharpEdge = append(sharpEdge, capped && (i == 0 || i == mn-1))
				}
			}
			face := func(vs ...int32) {
				m.CornerVerts = append(m.CornerVerts, vs...)
				m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
			}
			for _, s := range msegs {
				for _, t := range psegs {
					face(vert(s[0], t[0]), vert(s[0], t[1]), vert(s[1], t[1]), vert(s[1], t[0]))
					sharpFace = append(sharpFace, false)
				}
			}
			if capped {
				start, end := make([]int32, pn), make([]int32, pn)
				for j := range pn {
					start[j], end[j] = vert(0, pn-1-j), vert(mn-1, j)
				}
				face(start...)
				face(end...)
				sharpFace = append(sharpFace, true, true)
			}
		}
	}
	m.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: vecs(pos)})
	if err := m.EnsureCornerEdges(); err != nil {
		m.CornerEdges = nil
	}
	if caps && profile != nil {
		m.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: bools(sharpFace)})
		m.Set(&gn.Attribute{Name: "sharp_edge", Domain: gn.Edge, DataType: gn.DBool, Data: bools(sharpEdge)})
	}
	gather := func(attrs []*gn.Attribute, src []int) {
		for _, a := range attrs {
			if m.Attrs().Get(a.Name) != nil {
				continue
			}
			data := gn.NewArray(a.Data.Type, len(src))
			for i, j := range src {
				data.Copy(i, a.Data, j)
			}
			m.Set(&gn.Attribute{Name: a.Name, Domain: gn.Point, DataType: a.DataType, Data: data})
		}
	}
	gather(main.values(), mainSrc)
	if prof != nil {
		gather(prof.values(), profSrc)
	}
	return m, nil
}

func bools(b []bool) *gn.Array {
	out := gn.NewArray(gn.TBool, len(b))
	copy(out.B, b)
	return out
}
