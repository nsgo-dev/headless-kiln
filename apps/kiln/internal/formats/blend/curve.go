package blend

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
)

func init() {
	objectReaders["curve"] = func(r *reader, o *Object, data Value) { r.curveObject(o, data, false) }
	objectReaders["surface"] = func(r *reader, o *Object, data Value) { r.curveObject(o, data, true) }
}

// Curve flags (Curve.flag), Nurb flags (Nurb.flag, flagu, flagv) and the automatic, vector and aligned handle types (BezTriple.h1, h2).
const (
	cu3D       = 1 << 0
	cuFront    = 1 << 1
	cuBack     = 1 << 2
	cuFillCaps = 1 << 14
	nuSmooth   = 1 << 0
	nuCyclic   = 1 << 0
	nuEndpoint = 1 << 1
	nuBezier   = 1 << 2
	hdAuto     = 1
	hdVector   = 2
	hdAlign    = 3
)

// The CDT fill solver (Curve.fill_solver) and the Non-Zero fill rule (Curve.fill_rule).
const (
	fillCDT     = 1
	fillNonZero = 1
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
	o.Mesh = curveMesh(data, cm, r.dataMaterials(data))
	o.Materials = r.slots(o.Value, o.Mesh.Materials)
}

// curveMesh is the mesh blendcurve made of curve data, with the data's material slots mats.
func curveMesh(data Value, cm *blendcurve.Mesh, mats []*Material) *Mesh {
	m := &Mesh{Name: data.IDName(), Value: data, Positions: cm.Positions, Edges: cm.Edges, MaterialIndex: cm.MaterialIndex, Materials: mats}
	if cm.Faces() > 0 {
		m.FaceOffsets, m.CornerVerts, m.SharpFaces = cm.FaceOffsets, cm.CornerVerts, cm.SharpFaces
		m.UVs = []UVMap{{Name: "UVMap", Data: cm.UV}}
	}
	return m
}

// modifierOnSpline is the modifier mode bit of Apply on Spline (ModifierData.mode).
const modifierOnSpline = 64

// splineKinds are the deform modifiers Blender runs on a curve or surface object's control points where PointModifiers says, as observed by comparing its meshes with the setting on and off: Smooth, for one, moves the mesh whatever its setting.
var splineKinds = map[string]bool{"hook": true, "cast": true, "simpledeform": true, "wave": true, "warp": true, "lattice": true, "curve": true, "shrinkwrap": true, "meshdeform": true, "armature": true}

// PointModifiers splits a curve or surface object's modifiers into those Blender runs on its control points, before it tessellates them, and the rest, which run on the mesh, each in their order. Every hook on in the viewport moves the points, whatever comes before it but a Smooth modifier, after which nothing does: a hook there moves the mesh's vertices of its indices instead. The other deform modifiers (splineKinds) move the points when they are on in the viewport, come before the first modifier that makes geometry, such as Array, and come before a hook or one of them, itself included, that is set to Apply on Spline. An object of another type has none.
func (o *Object) PointModifiers() (points, rest []Modifier) {
	if o.Type != "curve" && o.Type != "surface" {
		return nil, o.Modifiers
	}
	// last is the last modifier that has those before it move the points; made the first that makes geometry.
	last, made := -1, len(o.Modifiers)
	for i, md := range o.Modifiers {
		if !md.Viewport || (md.Kind == "nodes" && md.Value.Ptr("node_group") == 0) {
			continue
		}
		if md.Kind == "smooth" {
			break
		}
		switch {
		case !splineKinds[md.Kind]:
			made = min(made, i)
		case md.Kind == "hook", md.OnSpline && made > i:
			last = i
		}
	}
	for i, md := range o.Modifiers {
		if i <= last && md.Viewport && splineKinds[md.Kind] && (i < made || md.Kind == "hook") {
			points = append(points, md)
		} else {
			rest = append(rest, md)
		}
	}
	return points, rest
}

// outlineFields are the fields of a curve or text data-block that name the curves its mesh is made with: its bevel object, its taper object and the curve a text follows.
var outlineFields = []string{"bevobj", "taperobj", "textoncurve"}

// readOutlines sets o.Outlines, for a curve or text object with data-block data.
func (r *reader) readOutlines(o *Object, data Value) {
	for _, field := range outlineFields {
		b := data.Deref(field)
		if b == nil || (field == "bevobj" && data.Int("bevel_mode") != bevelObject) {
			continue
		}
		if v := r.f.View(b); v.Int("type") != 2 || len(v.List("modifiers")) == 0 {
			continue
		}
		if o.Outlines == nil {
			o.Outlines = map[string]*Object{}
		}
		o.Outlines[field] = r.object(b)
		r.refs = append(r.refs, o.Outlines[field])
	}
}

// SplineModifiers runs the modifiers that Blender runs on control points rather than on a mesh (PointModifiers), those of a curve or surface object and those of the curves a curve or text object's mesh is made with (Outlines), and returns the mesh made from the moved points with the modifiers left to run on it, in their order. An object of another type, or one with no such modifier, returns its mesh and all its modifiers.
func (o *Object) SplineModifiers(eval PointEval) (*Mesh, []Modifier, error) {
	data := o.Value.Get("data")
	points, rest := o.PointModifiers()
	if o.Mesh == nil || !data.Valid() {
		return o.Mesh, o.Modifiers, nil
	}
	r, err := o.movedOutlines(eval)
	if err != nil {
		return nil, nil, err
	}
	if len(points) == 0 && r.moved == nil {
		return o.Mesh, o.Modifiers, nil
	}
	if o.Type == "text" {
		if o.text == nil {
			return o.Mesh, o.Modifiers, nil
		}
		// What the mesh leaves out was reported when the text was read.
		cm, _ := r.curve(o, data, o.laidOut(r)).Mesh()
		return curveMesh(data, cm, o.Mesh.Materials), rest, nil
	}
	splines, err := o.movedSplines(r, points, eval)
	if err != nil {
		return nil, nil, err
	}
	var cm *blendcurve.Mesh
	if o.Type == "surface" {
		cm = blendcurve.SurfaceMesh(splines)
	} else if cm, err = r.curve(o, data, splines).Mesh(); err != nil {
		return nil, nil, fmt.Errorf("the 2D fill of the moved curve could not be triangulated: %w", err)
	}
	return curveMesh(data, cm, o.Mesh.Materials), rest, nil
}

// movedOutlines returns a reader to make o's data again with, whose moved holds the splines of the curves the data is made with (Outlines) where eval moves them by their modifiers.
func (o *Object) movedOutlines(eval PointEval) (*reader, error) {
	r := &reader{f: o.Value.f, sc: &Scene{}, seen: map[string]bool{}}
	for _, field := range outlineFields {
		c := o.Outlines[field]
		if c == nil {
			continue
		}
		ps, _ := c.PointModifiers()
		if len(ps) == 0 {
			continue
		}
		splines, err := c.movedSplines(r, ps, eval)
		if err != nil {
			return nil, err
		}
		if r.moved == nil {
			r.moved = map[string][]blendcurve.Spline{}
		}
		r.moved[field] = splines
	}
	return r, nil
}

// laidOut lays text object o out again along the curve it follows where r has it moved.
func (o *Object) laidOut(r *reader) []blendcurve.Spline {
	t := *o.text
	if splines := r.moved["textoncurve"]; splines != nil {
		if paths := r.followPaths(o.Value.Get("data").Deref("textoncurve"), splines); len(paths) > 0 {
			t.Path = &paths[0]
		}
	}
	return t.Layout().Splines
}

// PointEval evaluates a modifier on a curve or surface object's control points: it is given a copy of the object whose mesh holds the points and no faces (a Bezier point as its left handle, itself and its right handle, in spline order, as a hook's indices count them), those points as the modifiers before it moved them and the modifier, and returns them moved.
type PointEval func(o *Object, m *Mesh, md Modifier) *Mesh

// movedSplines reads o's splines and runs the modifiers points on their control points through eval. The automatic and vector handles are placed again from the moved points.
func (o *Object) movedSplines(r *reader, points []Modifier, eval PointEval) ([]blendcurve.Spline, error) {
	data := o.Value.Get("data")
	splines := r.splines(data)
	if len(points) == 0 {
		return splines, nil
	}
	pts := &Mesh{Name: data.IDName(), Value: data}
	for _, s := range splines {
		for _, p := range s.Points {
			if s.Type == blendcurve.Bezier {
				pts.Positions = append(pts.Positions, vec32(p.Left), vec32(p.Pos), vec32(p.Right))
			} else {
				pts.Positions = append(pts.Positions, vec32(p.Pos))
			}
		}
	}
	on := *o
	on.Mesh = pts
	m := pts
	for _, md := range points {
		out := eval(&on, m, md)
		if len(out.Positions) != len(pts.Positions) {
			return nil, fmt.Errorf("the %s modifier %q changed the number of control points", md.Kind, md.Name)
		}
		m = out
	}
	k := 0
	for si := range splines {
		s := &splines[si]
		for pi := range s.Points {
			p := &s.Points[pi]
			if s.Type == blendcurve.Bezier {
				p.Left, p.Pos, p.Right = vec64(m.Positions[k]), vec64(m.Positions[k+1]), vec64(m.Positions[k+2])
				k += 3
			} else {
				p.Pos = vec64(m.Positions[k])
				k++
			}
		}
		s.Recalculate()
	}
	return splines, nil
}

func vec32(v blendcurve.Vec3) [3]float32 {
	return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
}
func vec64(v [3]float32) blendcurve.Vec3 {
	return blendcurve.Vec3{float64(v[0]), float64(v[1]), float64(v[2])}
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

// DeformedCurve is Curve with its control points where the object's modifiers move them before Blender tessellates the curve (PointModifiers), each run through eval, as what follows the curve in Blender follows it.
func (o *Object) DeformedCurve(eval PointEval) (*blendcurve.Curve, error) {
	data := o.Value.Get("data")
	if o.Type != "curve" || !data.Valid() {
		return nil, nil
	}
	points, _ := o.PointModifiers()
	r := &reader{f: o.Value.f, sc: &Scene{}, seen: map[string]bool{}}
	splines, err := o.movedSplines(r, points, eval)
	if err != nil {
		return nil, err
	}
	return r.curve(o, data, splines), nil
}

// splines reads a curve's splines: their control points, Bezier handles, NURBS orders, knot modes and weights, resolutions, smooth shading and material slots. Read as Blender renders it (Scene.Render), a curve's render resolution in U or V, unless 0, replaces every spline's own.
func (r *reader) splines(cu Value) []blendcurve.Spline {
	var out []blendcurve.Spline
	resU, resV := 0, 0
	if r.render() {
		resU, resV = int(cu.Int("resolu_ren")), int(cu.Int("resolv_ren"))
	}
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
		if resU > 0 {
			s.U.Resolution = resU
		}
		if resV > 0 {
			s.V.Resolution = resV
		}
		if s.Type == blendcurve.Bezier {
			for _, bz := range r.f.ElemsAs(nu.Deref("bezt"), "BezTriple") {
				v := bz.Floats("vec")
				if len(v) < 9 {
					continue
				}
				s.Points = append(s.Points, blendcurve.Point{
					Left: blendcurve.Vec3{v[0], v[1], v[2]}, Pos: blendcurve.Vec3{v[3], v[4], v[5]}, Right: blendcurve.Vec3{v[6], v[7], v[8]},
					LeftVector: bz.Int("h1") == hdVector, RightVector: bz.Int("h2") == hdVector,
					LeftAuto: bz.Int("h1") == hdAuto, RightAuto: bz.Int("h2") == hdAuto,
					LeftAligned: bz.Int("h1") == hdAlign, RightAligned: bz.Int("h2") == hdAlign,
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
	// A swept curve has no more than four times its bevel resolution and two points around it at each of its own.
	around := 1
	if cu.Float("ext2") != 0 && cu.Int("bevel_mode") != bevelObject {
		around = 4 * (max(int(cu.Int("bevresol")), 0) + 2)
	}
	total := 0
	for _, s := range out {
		n := len(s.Points) * max(s.U.Resolution, 1)
		if s.V.Points > 1 {
			n *= max(s.V.Resolution, 1)
		}
		total += min(n, math.MaxInt32)
	}
	if err := CheckGrown("points", total, around); err != nil {
		r.warn("curve", cu.IDName(), "the curve is left out: with its resolution and bevel resolution, %v", err)
		return nil
	}
	r.curveKeys(cu, out)
	return out
}

// Shape key element sizes in floats (KeyBlock.data): a Bezier point's left handle, position, right handle, tilt, radius and a pad, and a NURBS or poly point's position, tilt, radius and a pad.
const (
	keyBezierFloats = 12
	keyPointFloats  = 6
)

// curveKeys moves the points of splines, curve or surface cu's, as its shape keys move them, at their saved values, from its reference key rather than the curve's own points, as Blender evaluates them: relative keys each by its value, clamped to its slider range, times how far it is from the key it is relative to, unless muted; absolute keys by the weights its evaluation time gives them (Mesh.AbsoluteWeights). Each key moves the points' positions, handles, tilts and radii, and leaves NURBS weights alone. Animation and drivers of the keys are reported and left out, the keys keeping their saved values.
func (r *reader) curveKeys(cu Value, splines []blendcurve.Spline) {
	key := cu.Get("key")
	blocks := key.List("block")
	if len(blocks) == 0 {
		return
	}
	n := 0
	for _, s := range splines {
		if s.Type == blendcurve.Bezier {
			n += keyBezierFloats * len(s.Points)
		} else {
			n += keyPointFloats * len(s.Points)
		}
	}
	m := &Mesh{AbsoluteKeys: key.Int("type") == 0}
	ref := key.Deref("refkey")
	refIndex := 0
	var data [][]float32
	for i, kb := range blocks {
		if kb.Block() == ref {
			refIndex = i
		}
		fs := r.f.Float32s(kb.Deref("data"))
		if len(fs) < n {
			r.warn("shape_keys", cu.IDName(), "shape key %s holds %d of the curve's %d values and the shape keys are left out", kb.String("name"), len(fs), n)
			return
		}
		data = append(data, fs[:n])
		k := ShapeKey{Name: kb.String("name"), Value: float32(kb.Float("curval")), Relative: int(kb.Int("relative")), Mute: kb.Int("flag")&1 != 0, SliderMin: float32(kb.Float("slidermin")), SliderMax: float32(kb.Float("slidermax"))}
		if !kb.Has("slidermax") {
			k.SliderMin, k.SliderMax = 0, 1
		}
		// KeyBlock.pos holds the key's frame in hundreds of frames.
		k.Frame, k.Interp = float64(float32(kb.Float("pos"))*100), int(kb.Int("type"))
		m.ShapeKeys = append(m.ShapeKeys, k)
	}
	if refIndex != 0 {
		data[0], data[refIndex] = data[refIndex], data[0]
		m.ShapeKeys[0], m.ShapeKeys[refIndex] = m.ShapeKeys[refIndex], m.ShapeKeys[0]
		for i := range m.ShapeKeys {
			switch m.ShapeKeys[i].Relative {
			case 0:
				m.ShapeKeys[i].Relative = refIndex
			case refIndex:
				m.ShapeKeys[i].Relative = 0
			}
		}
	}
	if adt := key.Get("adt"); adt.Valid() && (adt.Deref("action") != nil || len(adt.List("nla_tracks")) > 0 || len(adt.List("drivers")) > 0) {
		r.warn("animation", cu.IDName(), "the curve's shape keys are animated or driven, which kiln does not import; they keep their saved values")
	}
	out := make([]float64, n)
	for i, x := range data[0] {
		out[i] = float64(x)
	}
	var absolute []float64
	if m.AbsoluteKeys {
		absolute = m.AbsoluteWeights(key.Float("ctime"))
	}
	for i, k := range m.ShapeKeys[1:] {
		rel, w := data[0], float64(k.Value)
		switch {
		case m.AbsoluteKeys:
			w = 0
			if i < len(absolute) {
				w = absolute[i]
			}
		case k.Mute:
			continue
		default:
			w = max(float64(k.SliderMin), min(float64(k.SliderMax), w))
			if k.Relative >= 0 && k.Relative < len(data) {
				rel = data[k.Relative]
			}
		}
		if w == 0 {
			continue
		}
		for j, x := range data[i+1] {
			out[j] += w * float64(x-rel[j])
		}
	}
	at := 0
	vec := func(o int) blendcurve.Vec3 { return blendcurve.Vec3{out[o], out[o+1], out[o+2]} }
	for si := range splines {
		s := &splines[si]
		for pi := range s.Points {
			p := &s.Points[pi]
			if s.Type == blendcurve.Bezier {
				p.Left, p.Pos, p.Right, p.Tilt, p.Radius = vec(at), vec(at+3), vec(at+6), out[at+9], out[at+10]
				at += keyBezierFloats
				continue
			}
			p.Pos, p.Tilt, p.Radius = vec(at), out[at+3], out[at+4]
			at += keyPointFloats
		}
		splines[si].Recalculate()
	}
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
		CDT:             cu.Int("fill_solver") == fillCDT,
		NonZero:         cu.Int("fill_rule") == fillNonZero,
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
			c.Profile = r.bevelProfile(r.f.View(b), r.moved["bevobj"])
		}
	case bevelProfile:
		c.CustomProfile = customProfile(cu.Get("bevel_profile"), c.BevelResolution+1)
	}
	if b := cu.Deref("taperobj"); b != nil {
		if paths := r.outlines(r.f.View(b), r.moved["taperobj"]); len(paths) > 0 {
			c.Taper = paths[0].pts
		}
	}
	return c
}

type outline struct {
	pts    []blendcurve.Vec3
	closed bool
}

// outlines returns the evaluated outlines of a curve object, as the curve it is the bevel or taper object of reads them, from its splines moved by its modifiers, or its saved ones when moved is nil; nil if it is not a curve.
func (r *reader) outlines(ob Value, moved []blendcurve.Spline) []outline {
	if ob.Int("type") != 2 {
		return nil
	}
	cu := ob.Get("data")
	if !cu.Valid() {
		return nil
	}
	if moved == nil {
		moved = r.splines(cu)
	}
	var out []outline
	for _, s := range moved {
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

// Custom bevel profile flags (CurveProfile.flag) and the vector handle type (CurveProfilePoint.h1, h2).
const (
	profileSampleStraight = 1 << 2
	profileSampleEven     = 1 << 3
	handleVector          = 2
)

// customProfile samples a custom bevel profile (CurveProfile) for a bevel of segments a quarter, from its control points and the handles Blender stores with them; nil if it has none.
func customProfile(prof Value, segments int) [][2]float64 {
	if !prof.Valid() {
		return nil
	}
	path := prof.Elems("path")
	path = path[:min(len(path), max(0, int(prof.Int("path_len"))))]
	pts := make([]blendcurve.ProfilePoint, 0, len(path))
	for _, p := range path {
		h1, h2 := p.Floats("h1_loc"), p.Floats("h2_loc")
		if len(h1) < 2 || len(h2) < 2 {
			return nil
		}
		pts = append(pts, blendcurve.ProfilePoint{
			Pos:         [2]float64{p.Float("x"), p.Float("y")},
			Left:        [2]float64{h1[0], h1[1]},
			Right:       [2]float64{h2[0], h2[1]},
			LeftVector:  p.Int("h1") == handleVector,
			RightVector: p.Int("h2") == handleVector,
		})
	}
	flag := prof.Int("flag")
	return blendcurve.SampleProfile(pts, segments, flag&profileSampleStraight != 0, flag&profileSampleEven != 0)
}

// bevelProfile reads a bevel object's outlines (outlines), scaled by its scale: its -X out from the curve and its Y up.
func (r *reader) bevelProfile(ob Value, moved []blendcurve.Spline) []blendcurve.Outline {
	size := ob.Floats("scale", "size")
	sx, sy := 1.0, 1.0
	if len(size) >= 2 {
		sx, sy = size[0], size[1]
	}
	var out []blendcurve.Outline
	for _, o := range r.outlines(ob, moved) {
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
	return upTo(mats, int(data.Int("totcol")))
}
