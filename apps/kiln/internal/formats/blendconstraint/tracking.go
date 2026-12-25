package blendconstraint

import (
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Motion tracking flags: a tracking constraint's, a tracking object's, a track's and a marker's.
const (
	trackActiveClip  = 1
	follow3D         = 2
	followUndistort  = 4
	trackingCamera   = 1
	trackHasBundle   = 2
	markerDisabled   = 1
	frameFit         = 1
	frameCrop        = 2
	reconstructedSet = 1
)

// movieClip is what the tracking constraints read of a movie clip: the scene frame its first frame plays at, its frames' size in pixels and its tracking objects by name.
type movieClip struct {
	start         float64
	width, height float64
	distorted     bool
	objects       map[string]*trackingObject
	camera        *trackingObject
}

// trackingObject is a clip's camera or one of its tracked objects: its solved motion, one matrix per clip frame solved, the scale that sizes an object's motion, and its tracks by name.
type trackingObject struct {
	scale  float64
	solved []solvedFrame
	tracks map[string]*track
}

type solvedFrame struct {
	frame float64
	mat   blend.Mat4
}

// track is a track's markers, in frame order, and its solved 3D position when it has one.
type track struct {
	markers   []marker
	bundle    vec3
	hasBundle bool
}

type marker struct {
	frame float64
	pos   [2]float64
}

// clipOf reads the movie clip a tracking constraint follows: its own, or the scene's active clip when it asks for that; nil for none.
func (s *Stacks) clipOf(c *Constraint) *movieClip {
	v := c.Data.Get("clip")
	if c.Data.Int("flag")&trackActiveClip != 0 {
		v = s.sc.Value.Get("clip")
	}
	if !v.Valid() {
		return nil
	}
	if mc, ok := s.clips[v.Block()]; ok {
		return mc
	}
	mc := &movieClip{start: float64(v.Int("start_frame")), objects: map[string]*trackingObject{}}
	size := v.Floats("lastsize")
	tr := v.Sub("tracking")
	cam := tr.Sub("camera")
	if len(size) == 2 {
		mc.width, mc.height = size[0]*v.Float("aspx"), size[1]*v.Float("aspy")
		if pa := cam.Float("pixel_aspect"); pa > 0 {
			mc.width *= pa
		}
	}
	for _, k := range []string{"k1", "k2", "k3", "division_k1", "division_k2", "nuke_k1", "nuke_k2", "nuke_p1", "nuke_p2", "brown_k1", "brown_k2", "brown_k3", "brown_k4", "brown_p1", "brown_p2"} {
		if cam.Float(k) != 0 {
			mc.distorted = true
		}
	}
	for _, ov := range tr.List("objects") {
		to := &trackingObject{scale: ov.Float("scale"), tracks: map[string]*track{}}
		if rec := ov.Sub("reconstruction"); rec.Int("flag")&reconstructedSet != 0 {
			for _, cv := range rec.Elems("cameras") {
				f := cv.Floats("mat")
				if len(f) != 16 {
					continue
				}
				to.solved = append(to.solved, solvedFrame{frame: float64(cv.Int("framenr")), mat: blend.Mat4(f)})
			}
			sort.Slice(to.solved, func(i, j int) bool { return to.solved[i].frame < to.solved[j].frame })
		}
		for _, tv := range ov.List("tracks") {
			t := &track{hasBundle: tv.Int("flag")&trackHasBundle != 0}
			if b := tv.Floats("bundle_pos"); len(b) == 3 {
				t.bundle = vec3{b[0], b[1], b[2]}
			}
			for _, mv := range tv.Elems("markers") {
				if mv.Int("flag")&markerDisabled != 0 {
					continue
				}
				p := mv.Floats("pos")
				if len(p) == 2 {
					t.markers = append(t.markers, marker{frame: float64(mv.Int("framenr")), pos: [2]float64{p[0], p[1]}})
				}
			}
			sort.Slice(t.markers, func(i, j int) bool { return t.markers[i].frame < t.markers[j].frame })
			to.tracks[tv.String("name")] = t
		}
		if ov.Int("flag")&trackingCamera != 0 {
			to.scale = 1
			mc.camera = to
		}
		mc.objects[ov.String("name")] = to
	}
	s.clips[v.Block()] = mc
	return mc
}

// object is the tracking object a constraint names, the camera for none.
func (mc *movieClip) object(name string) *trackingObject {
	if name == "" {
		return mc.camera
	}
	return mc.objects[name]
}

// clipFrame is the clip's frame at the scene's frame f.
func (mc *movieClip) clipFrame(f float64) float64 { return f - mc.start + 1 }

// solvedAt is the object's solved matrix at clip frame f: between two solved frames their blend, before the first the blend of the first two carried on, and the last's after the last. It is false when nothing is solved.
func (to *trackingObject) solvedAt(f float64) (blend.Mat4, bool) {
	if to == nil || len(to.solved) == 0 {
		return blend.Mat4{}, false
	}
	n := len(to.solved)
	var m blend.Mat4
	switch i := sort.Search(n, func(i int) bool { return to.solved[i].frame >= f }); {
	case i == n:
		m = to.solved[n-1].mat
	case to.solved[i].frame == f || n == 1:
		m = to.solved[i].mat
	case i == 0:
		// Before the first solved frame the motion carries on from the first two.
		a, b := to.solved[0], to.solved[1]
		m = blendMat(a.mat, b.mat, (f-a.frame)/(b.frame-a.frame))
	default:
		a, b := to.solved[i-1], to.solved[i]
		m = interpolate(a.mat, b.mat, (f-a.frame)/(b.frame-a.frame))
	}
	return m, true
}

// scaled is m after the tracked object's scale, which sizes its solved motion as the camera sees it.
func (to *trackingObject) scaled(m blend.Mat4) blend.Mat4 {
	if to.scale == 0 {
		return m
	}
	return blend.Mat4{0: to.scale, 5: to.scale, 10: to.scale, 15: 1}.Mul(m)
}

// at is the track's marker position at clip frame f, linear between markers and the nearest marker's outside them.
func (t *track) at(f float64) ([2]float64, bool) {
	n := len(t.markers)
	if n == 0 {
		return [2]float64{}, false
	}
	i := sort.Search(n, func(i int) bool { return t.markers[i].frame >= f })
	switch {
	case i == n:
		return t.markers[n-1].pos, true
	case t.markers[i].frame == f || i == 0:
		return t.markers[i].pos, true
	}
	a, b := t.markers[i-1], t.markers[i]
	k := (f - a.frame) / (b.frame - a.frame)
	return [2]float64{a.pos[0] + (b.pos[0]-a.pos[0])*k, a.pos[1] + (b.pos[1]-a.pos[1])*k}, true
}

// trackCamera is the camera object a tracking constraint looks through: its own, else the scene's.
func (x *solveCtx) trackCamera() *blend.Object {
	if cam := x.sv.s.object(x.c.Data.Deref("camera")); cam != nil {
		return cam
	}
	return x.sv.s.sc.Camera
}

// cameraSolver is the Camera Solver constraint: the owner moves with the clip camera's solved motion, its matrix times the solved camera's at the frame.
func cameraSolver(x *solveCtx) (blend.Mat4, bool) {
	mc := x.sv.s.clipOf(x.c)
	if mc == nil {
		return x.own, false
	}
	m, ok := mc.camera.solvedAt(mc.clipFrame(x.sv.frame))
	if !ok {
		return x.own, false
	}
	return x.own.Mul(m), true
}

// objectSolver is the Object Solver constraint: the owner moves with a tracked object's solved motion as the camera object sees it, the camera's world matrix times the object's scale, the inverse of its solved matrix, the constraint's inverse matrix and the owner's own.
func objectSolver(x *solveCtx) (blend.Mat4, bool) {
	mc := x.sv.s.clipOf(x.c)
	cam := x.trackCamera()
	if mc == nil || cam == nil {
		return x.own, false
	}
	to := mc.objects[x.c.Data.String("object")]
	if to == nil || to == mc.camera {
		return x.own, false
	}
	m, ok := to.solvedAt(mc.clipFrame(x.sv.frame))
	if !ok {
		return x.own, false
	}
	inv := blend.Mat4(x.c.Data.Floats("invmat"))
	return x.sv.world(cam).Mul(to.scaled(invert(m))).Mul(inv).Mul(x.own), true
}

// followTrack is the Follow Track constraint. The owner takes the camera object's orientation after its own, its matrix times the camera's, and for a tracked object's track in 3D also the object's scale and the inverse of its solved matrix at the frame. With 3D Position it goes to the track's solved point placed by that matrix; otherwise it goes where the camera sees the track's marker, at its own distance along the camera's view or where that line of sight meets the depth object's mesh. The marker's frame maps onto the camera's by the frame method: stretched over it, fitted inside it or cropped to fill it.
func followTrack(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	mc := x.sv.s.clipOf(x.c)
	cam := x.trackCamera()
	if mc == nil || cam == nil {
		return x.own, false
	}
	to := mc.object(d.String("object"))
	if to == nil {
		return x.own, false
	}
	t := to.tracks[d.String("track")]
	if t == nil {
		return x.own, false
	}
	cw := x.sv.world(cam)
	f := mc.clipFrame(x.sv.frame)
	m := x.own.Mul(cw)
	if d.Int("flag")&follow3D != 0 {
		if !t.hasBundle {
			return x.own, false
		}
		b := t.bundle
		if to != mc.camera {
			om, ok := to.solvedAt(f)
			if !ok {
				return x.own, false
			}
			m = m.Mul(to.scaled(invert(om)))
		}
		setTranslation(&m, transformPoint(m, b))
		return m, true
	}
	pos, ok := t.at(f)
	if !ok || cam.Camera == nil {
		return x.own, false
	}
	u, v := x.sv.s.viewPoint(cam.Camera, mc, pos, int(d.Int("frame_method")))
	// The owner's depth is its distance along the camera's view, which the scaled camera matrix then places it at.
	depth := transformPoint(invert(fromMat3(normalized3(cw), translation(cw))), translation(x.world))[2]
	var p vec3
	if cam.Camera.Ortho {
		p = vec3{u, v, depth}
	} else {
		p = vec3{-u * depth, -v * depth, depth}
	}
	p = transformPoint(cw, p)
	if dob := x.sv.s.object(d.Deref("depth_ob")); dob != nil && dob.Mesh != nil && len(dob.Mesh.Positions) > 0 {
		origin, dir := translation(cw), p.sub(translation(cw))
		if cam.Camera.Ortho {
			origin = transformPoint(cw, vec3{u, v, 0})
			dir = transformDir(cw, vec3{0, 0, -1})
		}
		dw := x.sv.world(dob)
		dwi := invert(dw)
		pts := make([]vec3, len(dob.Mesh.Positions))
		for i, q := range dob.Mesh.Positions {
			pts[i] = vec3{float64(q[0]), float64(q[1]), float64(q[2])}
		}
		if hit, _, _, ok := raycast(dob.Mesh, pts, transformPoint(dwi, origin), transformDir(dwi, dir).normalized()); ok {
			p = transformPoint(dw, hit)
		}
	}
	setTranslation(&m, p)
	return m, true
}

// viewPoint is where a marker at pos, from 0 to 1 across the clip's frame, lies in the camera's view at depth 1 (in the view plane for an orthographic camera): the render's frame across the camera's sensor width, the clip's frame mapped onto it by the frame method, then shifted by the camera's shift.
func (s *Stacks) viewPoint(cam *blend.Camera, mc *movieClip, pos [2]float64, method int) (float64, float64) {
	half := cam.SensorX / (2 * cam.Lens)
	if cam.Ortho {
		half = cam.OrthoScale / 2
	}
	w, h := s.sc.Width, s.sc.Height
	fx, fy := half, half*h/w
	if h > w {
		fx, fy = half*w/h, half
	}
	sx, sy := fx, fy
	if mc.width > 0 && mc.height > 0 {
		ca := mc.width / mc.height
		wide := ca >= fx/fy
		switch {
		case method == frameFit && wide, method == frameCrop && !wide:
			sx, sy = fx, fx/ca
		case method == frameFit, method == frameCrop:
			sx, sy = fy*ca, fy
		}
	}
	return (pos[0]-0.5)*2*sx + cam.ShiftX*2*fx, (pos[1]-0.5)*2*sy + cam.ShiftY*2*fy
}

// trackingWarnings reports a tracking constraint that has nothing to follow, and a Follow Track that reads undistorted positions of a clip whose lens distorts, which kiln reads as they are.
func (s *Stacks) trackingWarnings(owner string, c *Constraint) {
	warn := func(detail string) { s.warn(owner, "the "+c.Kind+" constraint \""+c.Name+"\" "+detail) }
	mc := s.clipOf(c)
	if mc == nil {
		warn("has no movie clip, so it leaves its owner as it is")
		return
	}
	d := c.Data
	switch c.Kind {
	case "camera_solver":
		if mc.camera == nil || len(mc.camera.solved) == 0 {
			warn("reads a clip whose camera is not solved, so it leaves its owner as it is")
		}
	case "object_solver":
		if to := mc.objects[d.String("object")]; to == nil || to == mc.camera || len(to.solved) == 0 {
			warn("names no solved tracking object, so it leaves its owner as it is")
		}
	case "follow_track":
		if to := mc.object(d.String("object")); to == nil || to.tracks[d.String("track")] == nil {
			warn("names no track of the clip, so it leaves its owner as it is")
		} else if d.Int("flag")&followUndistort != 0 && mc.distorted {
			warn("reads the track undistorted, which kiln does not do: it reads the marker as tracked")
		}
	}
}
