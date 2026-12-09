package scene

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
)

// SculptMaxFrames is the most local frames a sculpt declares.
const SculptMaxFrames = 256

// SculptFrame is one local frame of a SculptDoc: a coordinate system at Pos, turned by Rot (radians, Rz·Ry·Rx like a primitive's rot) and scaled uniformly by Scale (1 when nil), inside the frame Parent names (sculpt space when empty). Its world transform is parent·T(pos)·R(rot)·S(scale), and a primitive, group or bone bound to it is written in its coordinates.
//
// Instead of Rot, the frame's axes can be given: its +X along X, or towards the point LookAt (in the parent's coordinates), and its +Y towards Up made perpendicular to +X.
type SculptFrame struct {
	Name   string      `yaml:"name"`
	Parent string      `yaml:"parent"`
	Pos    [3]float64  `yaml:"pos"`
	Rot    [3]float64  `yaml:"rot"`
	X      *[3]float64 `yaml:"x"`
	Up     *[3]float64 `yaml:"up"`
	LookAt *[3]float64 `yaml:"lookAt"`
	Scale  *float64    `yaml:"scale"`
}

// SculptFramePose is one frame's entry in a pose: each key it sets replaces the frame's own value, and any of rot, x and lookAt replaces the frame's orientation.
type SculptFramePose struct {
	Pos    *[3]float64 `yaml:"pos"`
	Rot    *[3]float64 `yaml:"rot"`
	X      *[3]float64 `yaml:"x"`
	Up     *[3]float64 `yaml:"up"`
	LookAt *[3]float64 `yaml:"lookAt"`
}

// frameAxes is the rotation whose columns are a frame's axes: +X along x, or from pos towards lookAt, and +Y towards up (when nil, whichever of +Y, +Z and +X is least parallel to +X) made perpendicular to it. field names the keys' owner for errors.
func frameAxes(field func(string) string, pos [3]float64, x, up, lookAt *[3]float64) ([3][3]float64, error) {
	var r [3][3]float64
	for _, kv := range []struct {
		key string
		v   *[3]float64
	}{{"x", x}, {"up", up}, {"lookAt", lookAt}} {
		if kv.v == nil {
			continue
		}
		if err := checkFinite(field(kv.key), kv.v[:]...); err != nil {
			return r, err
		}
	}
	var ax [3]float64
	switch {
	case x != nil && lookAt != nil:
		return r, sculptFieldErrFix(field("lookAt"), "keep x or lookAt, not both", "x and lookAt both set the frame's +X")
	case x != nil:
		ax = *x
		if norm3(ax) < 1e-12 {
			return r, sculptFieldErr(field("x"), "must not be zero length")
		}
	default:
		ax = sub3(*lookAt, pos)
		if norm3(ax) < 1e-12 {
			return r, sculptFieldErrFix(field("lookAt"), "aim at a point away from the frame's pos", "is the frame's own pos, so it gives +X no direction")
		}
	}
	ax = unit3(ax)
	u := defaultTubeUp(ax)
	if up != nil {
		u = *up
		if norm3(u) < 1e-12 {
			return r, sculptFieldErr(field("up"), "must not be zero length")
		}
	}
	u = unit3(u)
	ay := sub3(u, scale3(ax, dot3(u, ax)))
	if norm3(ay) < 1e-6 {
		return r, sculptFieldErrFix(field("up"), fmt.Sprintf("give an up perpendicular to +X, such as %v", fmtVec3(unit3(cross3(cross3(ax, defaultTubeUp(ax)), ax)))), "is parallel to the frame's +X, so it cannot fix the frame's roll")
	}
	ay = unit3(ay)
	az := cross3(ax, ay)
	for row := range 3 {
		r[row] = [3]float64{ax[row], ay[row], az[row]}
	}
	return r, nil
}

// SculptFrameInfo reports one frame of a compiled sculpt: World is its world transform in sculpt space, pose applied, as a column-major 4x4 matrix.
type SculptFrameInfo struct {
	Name   string      `json:"name"`
	Parent string      `json:"parent,omitempty"`
	World  [16]float64 `json:"world"`
}

// sculptFrame is one compiled frame: parent indexes the frame list (-1 for none) and world is its world transform as a repeatXform about the origin, geom false when it is the identity.
type sculptFrame struct {
	name   string
	parent int
	world  repeatXform
}

// sculptFrames is a sculpt's compiled frames with a name-to-index map.
type sculptFrames struct {
	list   []sculptFrame
	byName map[string]int
}

// xform returns the world transform of the frame name binds at field, nil for no frame or an identity one, so a primitive in such a frame compiles exactly as one without.
func (fr *sculptFrames) xform(field, name string) (*repeatXform, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	i, ok := fr.byName[name]
	if !ok {
		return nil, sculptFieldErr(field, "unknown frame %q (declare it under frames)", name)
	}
	if !fr.list[i].world.geom {
		return nil, nil
	}
	w := fr.list[i].world
	return &w, nil
}

// compileSculptFrames validates doc.Frames and doc.Poses and compiles every frame's world transform with doc.Pose applied.
func compileSculptFrames(doc *SculptDoc) (*sculptFrames, error) {
	if len(doc.Frames) > SculptMaxFrames {
		return nil, sculptFieldErr("frames", "declares %d frames, more than the %d a sculpt may have", len(doc.Frames), SculptMaxFrames)
	}
	fr := &sculptFrames{list: make([]sculptFrame, 0, len(doc.Frames)), byName: make(map[string]int, len(doc.Frames))}
	declared := make(map[string]bool, len(doc.Frames))
	for _, f := range doc.Frames {
		declared[strings.TrimSpace(f.Name)] = true
	}
	// Every pose is checked, not only the one applied, so a mistake in any pose is found without asking for it. Map keys come in no order, so they are visited sorted.
	poseNames := make([]string, 0, len(doc.Poses))
	for name := range doc.Poses {
		poseNames = append(poseNames, name)
	}
	slices.Sort(poseNames)
	for _, pn := range poseNames {
		entries := doc.Poses[pn]
		frameNames := make([]string, 0, len(entries))
		for name := range entries {
			frameNames = append(frameNames, name)
		}
		slices.Sort(frameNames)
		for _, fn := range frameNames {
			if !declared[strings.TrimSpace(fn)] {
				return nil, sculptFieldErr(loaderr.Path("poses", pn, fn), "pose %q names unknown frame %q (declare it under frames)", pn, fn)
			}
			if err := checkFramePose(func(key string) string { return loaderr.Path("poses", pn, fn, key) }, entries[fn]); err != nil {
				return nil, err
			}
		}
	}
	var pose map[string]SculptFramePose
	if name := strings.TrimSpace(doc.Pose); name != "" {
		p, ok := doc.Poses[name]
		if !ok {
			if len(poseNames) == 0 {
				return nil, sculptFieldErr("", "unknown pose %q (the sculpt declares no poses)", name)
			}
			return nil, sculptFieldErrFix("poses", "pick one of the names under poses", "unknown pose %q (the sculpt's poses are %s)", name, strings.Join(poseNames, ", "))
		}
		pose = make(map[string]SculptFramePose, len(p))
		for fn, e := range p {
			pose[strings.TrimSpace(fn)] = e
		}
	}
	// A shape's frame changes apply over the pose, each orientation or position it sets replacing the pose's (sculpt_shape.go).
	for fn, e := range doc.shapeFrames {
		fn = strings.TrimSpace(fn)
		if pose == nil {
			pose = map[string]SculptFramePose{}
		}
		pose[fn] = overlayFramePose(pose[fn], e)
	}

	for i, f := range doc.Frames {
		field := func(key string) string { return loaderr.Path("frames", i, key) }
		name := strings.TrimSpace(f.Name)
		switch {
		case name == "":
			return nil, sculptFieldErr(loaderr.Path("frames", i), "every frame needs a name")
		case name == SculptDefaultMaterialName:
			return nil, sculptFieldErr(field("name"), "frame name %q is reserved; give the frame another name", name)
		}
		if _, dup := fr.byName[name]; dup {
			return nil, sculptFieldErr(field("name"), "frame %q is declared twice", name)
		}
		if err := checkFinite(field("pos"), f.Pos[:]...); err != nil {
			return nil, err
		}
		if err := checkFinite(field("rot"), f.Rot[:]...); err != nil {
			return nil, err
		}
		for _, kv := range []struct {
			key string
			set bool
		}{{"x", f.X != nil}, {"lookAt", f.LookAt != nil}} {
			if kv.set && f.Rot != [3]float64{} {
				return nil, sculptFieldErrFix(field(kv.key), "keep rot, or "+kv.key+" with up, not both", "rot and %s both set the frame's orientation", kv.key)
			}
		}
		if f.Up != nil && f.X == nil && f.LookAt == nil {
			return nil, sculptFieldErrFix(field("up"), "add x or lookAt, which up goes with, or drop up", "up fixes the roll of a frame given by x or lookAt, so it needs one of them")
		}
		pos, rot := f.Pos, f.Rot
		// axes holds the orientation given by x or lookAt, which a pose's rot replaces, as its x or lookAt replace a rot.
		x, up, lookAt := f.X, f.Up, f.LookAt
		axesField := field
		if e, ok := pose[name]; ok {
			if e.Pos != nil {
				pos = *e.Pos
			}
			if e.Rot != nil {
				rot, x, up, lookAt = *e.Rot, nil, nil, nil
			}
			if e.X != nil || e.LookAt != nil {
				rot, x, up, lookAt = [3]float64{}, e.X, e.Up, e.LookAt
				axesField = func(key string) string { return loaderr.Path("poses", strings.TrimSpace(doc.Pose), name, key) }
				if se, ok := doc.shapeFrames[name]; ok && (se.X != nil || se.LookAt != nil) {
					axesField = func(key string) string { return loaderr.Join(doc.shapePath, "frames", name, key) }
				}
			}
		}
		var axes *[3][3]float64
		if x != nil || lookAt != nil {
			r, err := frameAxes(axesField, pos, x, up, lookAt)
			if err != nil {
				return nil, err
			}
			axes = &r
		}
		s := 1.0
		if f.Scale != nil {
			if err := checkFinite(field("scale"), *f.Scale); err != nil {
				return nil, err
			}
			if *f.Scale <= 0 {
				return nil, sculptFieldErr(field("scale"), "must be positive, got %v", *f.Scale)
			}
			s = *f.Scale
		}
		local := repeatXform{geom: pos != [3]float64{} || rot != [3]float64{} || axes != nil || s != 1, s: s, off: pos}
		switch {
		case axes != nil:
			local.rotated, local.r = true, *axes
		case rot != [3]float64{}:
			local.rotated, local.r = true, sculptRotation(rot)
		}
		parent := -1
		if pn := strings.TrimSpace(f.Parent); pn != "" {
			pi, ok := fr.byName[pn]
			if !ok {
				return nil, sculptFieldErr(field("parent"), "parent %q is not a frame declared before %q (list parents before their children)", pn, name)
			}
			parent = pi
			local = *composeXform(&fr.list[pi].world, &local)
		}
		fr.byName[name] = len(fr.list)
		fr.list = append(fr.list, sculptFrame{name: name, parent: parent, world: local})
	}
	return fr, nil
}

// checkFramePose checks one frame's entry in a pose or shape, field naming its keys: every vector finite, and an orientation given once.
func checkFramePose(field func(string) string, e SculptFramePose) error {
	for _, kv := range []struct {
		key string
		v   *[3]float64
	}{{"pos", e.Pos}, {"rot", e.Rot}, {"x", e.X}, {"up", e.Up}, {"lookAt", e.LookAt}} {
		if kv.v == nil {
			continue
		}
		if err := checkFinite(field(kv.key), kv.v[:]...); err != nil {
			return err
		}
	}
	switch {
	case e.Rot != nil && (e.X != nil || e.LookAt != nil):
		return sculptFieldErrFix(field("rot"), "keep rot, or x or lookAt with up, not both", "rot and %s both set the frame's orientation", map[bool]string{true: "x", false: "lookAt"}[e.X != nil])
	case e.Up != nil && e.X == nil && e.LookAt == nil:
		return sculptFieldErrFix(field("up"), "add x or lookAt, which up goes with, or drop up", "up fixes the roll of a frame given by x or lookAt, so it needs one of them")
	}
	return nil
}

// overlayFramePose is the pose entry e applied over base: its pos replaces base's, and its orientation, a rot or an x or lookAt with up, replaces base's.
func overlayFramePose(base, e SculptFramePose) SculptFramePose {
	if e.Pos != nil {
		base.Pos = e.Pos
	}
	switch {
	case e.Rot != nil:
		base.Rot, base.X, base.Up, base.LookAt = e.Rot, nil, nil, nil
	case e.X != nil || e.LookAt != nil:
		base.Rot, base.X, base.Up, base.LookAt = nil, e.X, e.Up, e.LookAt
	}
	return base
}

// composeXform is the transform outer·inner, a point going through inner and then outer, with inner's colour fade; nil inner is the identity. When outer is the identity it returns inner itself, so a primitive in an identity frame keeps the authored geometry bit for bit.
func composeXform(outer, inner *repeatXform) *repeatXform {
	if outer == nil || !outer.geom {
		return inner
	}
	if inner == nil || !inner.geom {
		c := *outer
		if inner != nil {
			c.t, c.mix, c.fade = inner.t, inner.mix, inner.fade
		}
		return &c
	}
	c := *inner
	c.s = outer.s * inner.s
	switch {
	case outer.rotated && inner.rotated:
		c.r = mulMat3(outer.r, inner.r)
	case outer.rotated:
		c.rotated, c.r = true, outer.r
	}
	// c maps p to pivot + s·R·(p - pivot) + off, so off is where the inner pivot lands, less the pivot.
	c.off = sub3(outer.point(inner.point(inner.pivot)), inner.pivot)
	return &c
}

// Frames reports every frame in file order with its world transform, pose applied.
func (f *SculptField) Frames() []SculptFrameInfo {
	out := make([]SculptFrameInfo, len(f.frames))
	for i, fr := range f.frames {
		out[i].Name = fr.name
		if fr.parent >= 0 {
			out[i].Parent = f.frames[fr.parent].name
		}
		w := &fr.world
		r := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		if w.rotated {
			r = w.r
		}
		s := 1.0
		var t [3]float64
		if w.geom {
			s, t = w.s, w.point([3]float64{})
		}
		for c := range 3 {
			for row := range 3 {
				out[i].World[c*4+row] = s * r[row][c]
			}
			out[i].World[12+c] = t[c]
		}
		out[i].World[15] = 1
	}
	return out
}
