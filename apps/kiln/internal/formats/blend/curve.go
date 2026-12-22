package blend

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendcurve"
)

func init() {
	objectReaders["curve"] = func(r *reader, o *Object, data Value) { r.curveObject(o, data, false) }
	objectReaders["surface"] = func(r *reader, o *Object, data Value) { r.curveObject(o, data, true) }
}

// Curve flags (Curve.flag), Nurb flags (Nurb.flag, flagu, flagv) and the vector handle type (BezTriple.h1, h2).
const (
	cu3D       = 1 << 0
	cuFront    = 1 << 1
	cuBack     = 1 << 2
	cuFillCaps = 1 << 14
	nuSmooth   = 1 << 0
	nuCyclic   = 1 << 0
	nuEndpoint = 1 << 1
	nuBezier   = 1 << 2
	hdVector   = 2
)

// Bevel modes (Curve.bevel_mode).
const (
	bevelRound   = 0
	bevelObject  = 1
	bevelProfile = 2
)

// curveObject sets o.Mesh to the mesh Blender evaluates for a curve or surface object, and its material slots.
func (r *reader) curveObject(o *Object, data Value, surface bool) {
	if !data.Valid() {
		return
	}
	defer r.within(data.Block())()
	splines := r.splines(data)
	r.checkKnots(o, data, splines)
	var cm *blendcurve.Mesh
	if surface {
		cm = blendcurve.SurfaceMesh(splines)
		for _, s := range splines {
			if s.V.Points < 2 {
				r.warn("curve", o.Name, "a NURBS curve on a surface object is left out%s", keepGLTF)
				break
			}
		}
	} else {
		c := r.curve(o, data, splines)
		var err error
		if cm, err = c.Mesh(); err != nil {
			r.warn("curve", o.Name, "the 2D fill could not be triangulated and is left out (%v)%s", err, keepGLTF)
		}
	}
	r.setCurveMesh(o, data, cm)
}

// setCurveMesh sets o.Mesh to the mesh blendcurve made of curve data and its material slots.
func (r *reader) setCurveMesh(o *Object, data Value, cm *blendcurve.Mesh) {
	m := &Mesh{Name: data.IDName(), Value: data, Positions: cm.Positions, Edges: cm.Edges, MaterialIndex: cm.MaterialIndex}
	if cm.Faces() > 0 {
		m.FaceOffsets, m.CornerVerts, m.SharpFaces = cm.FaceOffsets, cm.CornerVerts, cm.SharpFaces
		m.UVs = []UVMap{{Name: "UVMap", Data: cm.UV}}
	}
	m.Materials = r.dataMaterials(data)
	o.Mesh = m
	o.Materials = r.slots(o.Value, m.Materials)
}

// Curve returns a curve object's data as blendcurve evaluates it, its bevel and taper objects' outlines included, for what follows the curve (its Paths are Blender's curve path); nil for an object of another type.
func (o *Object) Curve() *blendcurve.Curve {
	data := o.Value.Get("data")
	if o.Type != "curve" || !data.Valid() {
		return nil
	}
	r := &reader{f: o.Value.f, sc: &Scene{}, seen: map[string]bool{}}
	return r.curve(o, data, r.splines(data))
}

// splines reads a curve's splines: their control points, Bezier handles, NURBS orders, knot modes and weights, resolutions, smooth shading and material slots.
func (r *reader) splines(cu Value) []blendcurve.Spline {
	var out []blendcurve.Spline
	for _, nu := range cu.List("nurb") {
		s := blendcurve.Spline{
			Type:         blendcurve.SplineType(nu.Int("type") & 7),
			Smooth:       nu.Int("flag")&nuSmooth != 0,
			Material:     int(nu.Int("mat_nr")),
			TiltInterp:   blendcurve.Interp(nu.Int("tilt_interp")),
			RadiusInterp: blendcurve.Interp(nu.Int("radius_interp")),
		}
		dir := func(pnts, res, order, flag string) blendcurve.Dir {
			fl := nu.Int(flag)
			return blendcurve.Dir{Points: int(nu.Int(pnts)), Resolution: int(nu.Int(res)), Order: int(nu.Int(order)), Cyclic: fl&nuCyclic != 0, Endpoint: fl&nuEndpoint != 0, BezierKnots: fl&nuBezier != 0}
		}
		s.U, s.V = dir("pntsu", "resolu", "orderu", "flagu"), dir("pntsv", "resolv", "orderv", "flagv")
		if s.Type == blendcurve.Bezier {
			for _, bz := range r.f.ElemsAs(nu.Deref("bezt"), "BezTriple") {
				v := bz.Floats("vec")
				if len(v) < 9 {
					continue
				}
				s.Points = append(s.Points, blendcurve.Point{
					Left: blendcurve.Vec3{v[0], v[1], v[2]}, Pos: blendcurve.Vec3{v[3], v[4], v[5]}, Right: blendcurve.Vec3{v[6], v[7], v[8]},
					LeftVector: bz.Int("h1") == hdVector, RightVector: bz.Int("h2") == hdVector,
					Tilt: bz.Float("tilt", "alfa"), Radius: bz.Float("radius"), Weight: 1,
				})
			}
		} else {
			for _, bp := range r.f.ElemsAs(nu.Deref("bp"), "BPoint") {
				v := bp.Floats("vec")
				if len(v) < 4 {
					continue
				}
				s.Points = append(s.Points, blendcurve.Point{Pos: blendcurve.Vec3{v[0], v[1], v[2]}, Weight: v[3], Tilt: bp.Float("tilt", "alfa"), Radius: bp.Float("radius")})
			}
		}
		s.U.Points = min(s.U.Points, len(s.Points))
		out = append(out, s)
	}
	return out
}

// checkKnots reports a NURBS spline whose saved knots are not the ones its knot mode makes, such as custom knots from a converted curve: blendcurve evaluates it with its knot mode's.
func (r *reader) checkKnots(o *Object, cu Value, splines []blendcurve.Spline) {
	for i, nu := range cu.List("nurb") {
		if i >= len(splines) || splines[i].Type != blendcurve.NURBS {
			continue
		}
		s := splines[i]
		dirs := []blendcurve.Dir{s.U}
		if s.V.Points > 1 {
			dirs = append(dirs, s.V)
		}
		for k, d := range dirs {
			kb := nu.Deref([]string{"knotsu", "knotsv"}[k])
			if kb == nil || d.Order < 2 || d.Points < d.Order {
				continue
			}
			saved, want := r.f.Float32s(kb), d.Knots()
			for j, w := range want {
				if j >= len(saved) || math.Abs(float64(saved[j])-w) > 1e-5 {
					r.warn("curve", o.Name, "spline %d has knots its knot mode does not make; it is evaluated with its knot mode's%s", i, keepGLTF)
					return
				}
			}
		}
	}
}

// curve reads a curve object's sweep settings, its bevel and taper objects' outlines included, and reports what blendcurve leaves out.
func (r *reader) curve(o *Object, cu Value, splines []blendcurve.Spline) *blendcurve.Curve {
	flag := cu.Int("flag")
	c := &blendcurve.Curve{
		Splines:         splines,
		ThreeD:          flag&cu3D != 0,
		Front:           flag&cuFront != 0,
		Back:            flag&cuBack != 0,
		FillCaps:        flag&cuFillCaps != 0,
		Extrude:         cu.Float("ext1"),
		Depth:           cu.Float("ext2"),
		BevelResolution: int(cu.Int("bevresol")),
		Offset:          cu.Float("width") - 1,
		Twist:           blendcurve.TwistMode(cu.Int("twist_mode")),
		TaperMode:       blendcurve.TaperMode(cu.Int("taper_radius_mode")),
	}
	if c.ThreeD && c.Twist == blendcurve.Tangent {
		r.warn("curve", o.Name, "the tangent twist mode is read as minimum twist")
		c.Twist = blendcurve.Minimum
	}
	if c.ThreeD && cu.Float("twist_smooth") != 0 {
		r.warn("curve", o.Name, "the twist smoothing is left out")
	}
	if f1, f2 := cu.Float("bevfac1"), cu.Float("bevfac2"); f1 != 0 || f2 != 1 {
		r.warn("curve", o.Name, "the bevel start and end factors are left out; the whole curve is swept")
	}
	switch cu.Int("bevel_mode") {
	case bevelObject:
		if b := cu.Deref("bevobj"); b != nil {
			c.Profile = r.bevelProfile(r.f.View(b))
		}
	case bevelProfile:
		if c.Depth > 0 {
			r.warn("curve", o.Name, "the custom bevel profile is read as a round bevel%s", keepGLTF)
		}
	}
	if b := cu.Deref("taperobj"); b != nil {
		if paths := r.outlines(r.f.View(b)); len(paths) > 0 {
			c.Taper = paths[0].pts
		}
	}
	return c
}

type outline struct {
	pts    []blendcurve.Vec3
	closed bool
}

// outlines returns the evaluated outlines of a curve object, as its bevel or taper object reads them; nil if it is not a curve.
func (r *reader) outlines(ob Value) []outline {
	if ob.Int("type") != 2 {
		return nil
	}
	cu := ob.Get("data")
	if !cu.Valid() {
		return nil
	}
	var out []outline
	for _, s := range r.splines(cu) {
		o := outline{closed: s.U.Cyclic}
		for _, pt := range s.Evaluate() {
			o.pts = append(o.pts, pt.Pos)
		}
		if len(o.pts) > 0 {
			out = append(out, o)
		}
	}
	return out
}

// bevelProfile reads a bevel object's outlines, scaled by its scale: its -X out from the curve and its Y up.
func (r *reader) bevelProfile(ob Value) []blendcurve.Outline {
	size := ob.Floats("scale", "size")
	sx, sy := 1.0, 1.0
	if len(size) >= 2 {
		sx, sy = size[0], size[1]
	}
	var out []blendcurve.Outline
	for _, o := range r.outlines(ob) {
		bo := blendcurve.Outline{Closed: o.closed}
		for _, p := range o.pts {
			bo.Points = append(bo.Points, [2]float64{-p[0] * sx, p[1] * sy})
		}
		out = append(out, bo)
	}
	return out
}

// dataMaterials are the material slots of curve, text or metaball data.
func (r *reader) dataMaterials(data Value) []*Material {
	var mats []*Material
	for _, p := range r.f.Pointers(data.Deref("mat")) {
		var mat *Material
		if b := r.f.ResolveID(p); b != nil {
			mat = r.material(r.f.View(b))
		}
		mats = append(mats, mat)
	}
	if n := int(data.Int("totcol")); len(mats) > n {
		mats = mats[:n]
	}
	return mats
}
