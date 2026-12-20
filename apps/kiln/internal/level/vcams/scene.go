package vcams

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/camera"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/core"
)

// Registry is a component registry with NSGo Game's physics and vcam components, the ones Apply writes.
func Registry() *sceneformat.ComponentRegistry {
	reg := sceneformat.NewComponentRegistry()
	if err := sceneformat.RegisterPhysicsComponents(reg); err != nil {
		panic(err)
	}
	if err := sceneformat.RegisterVCamComponents(reg); err != nil {
		panic(err)
	}
	return reg
}

func tagged(o *sceneformat.ObjectDoc) bool { return slices.Contains(o.Groups, Group) }

// Prune removes the objects an earlier Apply wrote, wherever they stand, and reports how many it removed.
func Prune(doc *sceneformat.SceneDoc) int {
	n := 0
	var prune func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc
	prune = func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc {
		out := objs[:0]
		for _, o := range objs {
			if tagged(&o) {
				n++
				continue
			}
			o.Children = prune(o.Children)
			out = append(out, o)
		}
		return out
	}
	for li := range doc.Layers {
		doc.Layers[li].Objects = prune(doc.Layers[li].Objects)
	}
	return n
}

// worldTransforms walks doc's world-space objects with each one's world transform in 3D.
func worldTransforms(doc *sceneformat.SceneDoc, fn func(o *sceneformat.ObjectDoc, world math3d.Transform)) {
	var walk func(objs []sceneformat.ObjectDoc, parent math3d.Transform)
	walk = func(objs []sceneformat.ObjectDoc, parent math3d.Transform) {
		for i := range objs {
			o := &objs[i]
			w := parent.Mul(sceneformat.ObjectLocalTransform3D(o))
			fn(o, w)
			walk(o.Children, w)
		}
	}
	for li := range doc.Layers {
		if doc.Layers[li].EffectiveSpace() == sceneformat.SpaceScreen {
			continue
		}
		walk(doc.Layers[li].Objects, math3d.TransformIdentity())
	}
}

// AreasFromScene are the zone objects of a 3D scene: objects in one of groups, each the box a unit cube becomes under its world transform (its scale is its size, as NSGo Game's vcam confiner reads a box object), taken as its bounds in X and Z and the heights it spans.
func AreasFromScene(doc *sceneformat.SceneDoc, groups []string) []Area {
	var out []Area
	worldTransforms(doc, func(o *sceneformat.ObjectDoc, w math3d.Transform) {
		if tagged(o) || !matchesAny(groups, o.Groups...) {
			return
		}
		lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for k := range 8 {
			c := math3d.Vec3{X: float32(k&1) - 0.5, Y: float32(k>>1&1) - 0.5, Z: float32(k>>2&1) - 0.5}
			p := w.TransformPoint(c)
			for a, v := range []float32{p.X, p.Y, p.Z} {
				lo[a], hi[a] = math.Min(lo[a], float64(v)), math.Max(hi[a], float64(v))
			}
		}
		y := [2]float64{round4(lo[1]), round4(hi[1])}
		out = append(out, Area{Name: o.ID, Object: o.ID, Rect: Rect{Min: [2]float64{round4(lo[0]), round4(lo[2])}, Max: [2]float64{round4(hi[0]), round4(hi[2])}}, Y: &y})
	})
	return out
}

// ExistingTriggers are the vcam_trigger volumes doc already has, with their effective priority (the trigger's priority, or its vcam's priority plus a non-zero boost), in document order: box, sphere, capsule and cylinder trigger3d shapes in a 3D scene, box and circle trigger2d shapes in a 2D one, with their objects' rotations left out. A trigger of another shape is skipped.
func ExistingTriggers(doc *sceneformat.SceneDoc, dim string) ([]Volume, error) {
	reg := Registry()
	base := map[string]int{}
	var err error
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			spec, ok, e := sceneformat.ExtractVCam(o)
			if e != nil {
				err = e
				return false
			}
			if ok {
				base[o.ID] = spec.Priority
			}
			return true
		})
	}
	if err != nil {
		return nil, err
	}
	var out []Volume
	add := func(o *sceneformat.ObjectDoc, box Box) {
		spec, ok, e := sceneformat.ExtractVCamTrigger(o)
		if e != nil {
			err = e
		}
		if !ok || e != nil || !spec.Enabled {
			return
		}
		p := spec.Priority
		if spec.Boost != 0 {
			p = base[spec.VCam] + spec.Boost
		}
		out = append(out, Volume{ID: o.ID, VCam: spec.VCam, Priority: p, Box: box})
	}
	resolve := func(o *sceneformat.ObjectDoc, comp string) map[string]any {
		raw, ok := o.Components[comp].(map[string]any)
		if !ok {
			return nil
		}
		m, e := reg.Resolve(comp, raw)
		if e != nil {
			err = fmt.Errorf("object %q: %s: %w", o.ID, comp, e)
			return nil
		}
		return m
	}
	f := func(m map[string]any, k string) float64 { v, _ := m[k].(float64); return v }
	if dim == Dim3D {
		worldTransforms(doc, func(o *sceneformat.ObjectDoc, w math3d.Transform) {
			if _, ok := o.Components[sceneformat.VCamTriggerComponentName]; !ok || err != nil {
				return
			}
			m := resolve(o, sceneformat.Trigger3DComponentName)
			if m == nil {
				return
			}
			var half [3]float64
			switch m["shape"] {
			case "box":
				half = [3]float64{f(m, "width") / 2, f(m, "height") / 2, f(m, "depth") / 2}
			case "sphere":
				r := f(m, "radius")
				half = [3]float64{r, r, r}
			case "capsule", "cylinder":
				r := f(m, "radius")
				half = [3]float64{r, math.Max(r, f(m, "height")/2), r}
			default:
				return
			}
			c := w.TransformPoint(math3d.Vec3{X: float32(f(m, "offsetX")), Y: float32(f(m, "offsetY")), Z: float32(f(m, "offsetZ"))})
			s := [3]float64{math.Abs(float64(w.Scale.X)), math.Abs(float64(w.Scale.Y)), math.Abs(float64(w.Scale.Z))}
			ctr := [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}
			// The box is in the level's plane order: X, height, Z.
			add(o, boxOf(ctr[0]-half[0]*s[0], ctr[1]-half[1]*s[1], ctr[2]-half[2]*s[2], ctr[0]+half[0]*s[0], ctr[1]+half[1]*s[1], ctr[2]+half[2]*s[2]))
		})
		return out, err
	}
	for li := range doc.Layers {
		if doc.Layers[li].EffectiveSpace() == sceneformat.SpaceScreen {
			continue
		}
		var walk func(objs []sceneformat.ObjectDoc, parent math2d.Affine)
		walk = func(objs []sceneformat.ObjectDoc, parent math2d.Affine) {
			for i := range objs {
				o := &objs[i]
				w := parent.Mul(o.LocalTransform())
				if _, ok := o.Components[sceneformat.VCamTriggerComponentName]; ok && err == nil {
					if m := resolve(o, sceneformat.Trigger2DComponentName); m != nil {
						var half [2]float64
						switch m["shape"] {
						case "box":
							half = [2]float64{f(m, "width") / 2, f(m, "height") / 2}
						case "circle":
							half = [2]float64{f(m, "radius"), f(m, "radius")}
						}
						if half != [2]float64{} {
							c := w.TransformPoint(math2d.Vec2{X: float32(f(m, "offsetX")), Y: float32(f(m, "offsetY"))})
							add(o, boxOf(float64(c.X)-half[0], float64(c.Y)-half[1], 0, float64(c.X)+half[0], float64(c.Y)+half[1], 0))
						}
					}
				}
				walk(o.Children, w)
			}
		}
		walk(doc.Layers[li].Objects, math2d.Identity())
	}
	return out, err
}

func f32(v float64) float32 { return float32(round4(v)) }

func f32p(v float64) *float32 { x := f32(v); return &x }

// objects are the objects Apply writes for res: per zone its vcam, its confiner and its trigger, all tagged Group.
func (r *Result) objects() []sceneformat.ObjectDoc {
	o := r.opt
	hidden := false
	var out []sceneformat.ObjectDoc
	for _, z := range r.Zones {
		cam := map[string]any{
			"version": sceneformat.VCamComponentVersion, "kind": z.Camera.Kind, "priority": 0, "target": o.Target,
			"damping": round4(o.Damping), "blendDuration": round4(o.Blend), "blendCurve": o.BlendCurve,
			"offsetX": round4(z.Camera.Offset[0]), "offsetY": round4(z.Camera.Offset[1]),
		}
		trig := map[string]any{"version": sceneformat.VCamComponentVersion, "vcam": z.VCam, "priority": z.Priority, "tag": o.Tag}
		var vc, conf, tr sceneformat.ObjectDoc
		cc, cs := z.Confiner.center(), z.Confiner.size()
		tc, ts := z.Trigger.center(), z.Trigger.size()
		if r.Dimension == Dim3D {
			cam["dimension"] = "3d"
			cam["offsetZ"] = round4(z.Camera.Offset[2])
			cam["fov"] = round4(z.Camera.FOV)
			cam["distance"] = z.Camera.Distance
			cam["minDistance"] = z.Camera.Distance
			cam["maxDistance"] = z.Camera.Distance
			cam["pitch"] = round4(z.Camera.Pitch)
			cam["yaw"] = round4(z.Camera.Yaw)
			cam["confiner"] = z.ConfinerID
			vc = sceneformat.ObjectDoc{ID: z.VCam, X: f32(cc[0]), Y: f32(cc[1]), PosZ: f32(cc[2])}
			// A box no thinner than a centimetre, so the confiner always has a volume NSGo Game reads from its scale.
			conf = sceneformat.ObjectDoc{ID: z.ConfinerID, X: f32(cc[0]), Y: f32(cc[1]), PosZ: f32(cc[2]),
				ScaleX: f32p(math.Max(cs[0], 0.01)), ScaleY: f32p(math.Max(cs[1], 0.01)), ScaleZ: f32p(math.Max(cs[2], 0.01))}
			tr = sceneformat.ObjectDoc{ID: z.TriggerID, X: f32(tc[0]), Y: f32(tc[1]), PosZ: f32(tc[2]), Components: map[string]any{
				sceneformat.Trigger3DComponentName: map[string]any{"version": sceneformat.PhysicsComponentVersion, "shape": "box", "width": round4(ts[0]), "height": round4(ts[1]), "depth": round4(ts[2])},
			}}
		} else {
			cam["dimension"] = "2d"
			cam["zoom"] = z.Camera.Zoom
			dz := round4(o.DeadZone)
			cam["deadZoneLeft"], cam["deadZoneRight"], cam["deadZoneTop"], cam["deadZoneBottom"] = dz, dz, dz, dz
			vc = sceneformat.ObjectDoc{ID: z.VCam, X: f32(cc[0]), Y: f32(cc[1])}
			// NSGo Game reads no 2D confiner from a vcam, so the box object is the zone's view bounds for ApplyBounds2D.
			conf = sceneformat.ObjectDoc{ID: z.ConfinerID, X: f32(cc[0]), Y: f32(cc[1]), ScaleX: f32p(math.Max(cs[0], 1)), ScaleY: f32p(math.Max(cs[1], 1))}
			tr = sceneformat.ObjectDoc{ID: z.TriggerID, X: f32(tc[0]), Y: f32(tc[1]), Components: map[string]any{
				sceneformat.Trigger2DComponentName: map[string]any{"version": sceneformat.PhysicsComponentVersion, "shape": "box", "width": round4(ts[0]), "height": round4(ts[1])},
			}}
		}
		vc.Groups, conf.Groups, tr.Groups = []string{Group}, []string{Group}, []string{Group}
		vc.Components = map[string]any{sceneformat.VCamComponentName: cam}
		conf.Visible = &hidden
		tr.Components[sceneformat.VCamTriggerComponentName] = trig
		out = append(out, vc, conf, tr)
	}
	return out
}

// Apply writes res's objects into the first world-space layer of doc, after Prune has removed an earlier run's. When no object is res's target, it adds an empty one in the tag's group, also tagged Group, on the first zone's floor, for the game to replace with its player; it reports whether it did.
func Apply(doc *sceneformat.SceneDoc, res *Result) (bool, error) {
	if doc == nil || res == nil {
		return false, errors.New("vcams: nil scene or result")
	}
	objs := res.objects()
	ids := map[string]bool{}
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			ids[o.ID] = true
			return true
		})
	}
	for _, o := range objs {
		if ids[o.ID] {
			return false, fmt.Errorf("vcams: the scene already has an object %q that is not tagged %s", o.ID, Group)
		}
	}
	placeholder := !ids[res.Target]
	if placeholder {
		z := res.Zones[0]
		p := z.Walk.center()
		if len(z.floorPoints) > 0 {
			q := z.floorPoints[nearest(z.floorPoints, p)]
			p = [2]float64{q[0], q[2]}
		}
		groups := []string{Group}
		if res.Tag != "" && res.Tag != res.Target {
			groups = append(groups, res.Tag)
		}
		t := sceneformat.ObjectDoc{ID: res.Target, Groups: groups, X: f32(p[0]), Y: f32(p[1])}
		if res.Dimension == Dim3D {
			t.Y, t.PosZ = f32(z.Floor[0]), f32(p[1])
		}
		objs = append([]sceneformat.ObjectDoc{t}, objs...)
	}
	for li := range doc.Layers {
		l := &doc.Layers[li]
		if l.EffectiveSpace() == sceneformat.SpaceScreen {
			continue
		}
		l.Objects = append(l.Objects, objs...)
		return placeholder, nil
	}
	return false, errors.New("vcams: the scene has no world-space layer")
}

// nearest is the index of the floor point nearest p in the plane.
func nearest(pts [][3]float64, p [2]float64) int {
	best, bd := 0, math.Inf(1)
	for i, q := range pts {
		if d := math.Hypot(q[0]-p[0], q[2]-p[1]); d < bd-1e-12 {
			best, bd = i, d
		}
	}
	return best
}

// NewScene3D is a 3D scene of the level model at model, a slash-separated path, for Apply to add to.
func NewScene3D(name, model string) *sceneformat.SceneDoc {
	return &sceneformat.SceneDoc{Version: 4, Name: name, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: "level", Model: model}}}}}
}

// NewScene2D is a 2D scene drawing the Tiled map or LDtk level at source, a slash-separated path, in a view w by h pixels whose camera never leaves bounds, for Apply to add to.
func NewScene2D(name, source, level string, w, h float64, bounds Rect) *sceneformat.SceneDoc {
	s := bounds.size()
	return &sceneformat.SceneDoc{Version: 4, Name: name, VirtualWidth: float32(w), VirtualHeight: float32(h),
		Camera: &sceneformat.CameraDoc{Bounds: &sceneformat.BoundsDoc{X: f32(bounds.Min[0]), Y: f32(bounds.Min[1]), Width: f32(s[0]), Height: f32(s[1])}},
		Layers: []sceneformat.LayerDoc{{Name: "world", Tilemap: &sceneformat.TilemapDoc{Source: source, Level: level}}}}
}

// ApplyBounds2D gives each 2D vcam of sys that Apply wrote its zone's view bounds, read from the zone's confiner box object in doc. NSGo Game v0.7.0 builds 2D vcams with the scene camera's bounds only and reads no confiner for them, so the walk check calls this after BuildVCamDirector, as a game has to do the same in its own code; it reports how many vcams it bounded. NSGo Game issue: https://github.com/nsgo-dev/nsgo-game/issues/4163
func ApplyBounds2D(sys *sceneformat.VCamSystem, doc *sceneformat.SceneDoc) int {
	if sys == nil || doc == nil {
		return 0
	}
	boxes := map[string]*core.Bounds{}
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if tagged(o) {
				w, h := float64(o.EffectiveScaleX()), float64(o.EffectiveScaleY())
				boxes[o.ID] = &core.Bounds{Origin: core.Point{X: core.Points(float64(o.X) - w/2), Y: core.Points(float64(o.Y) - h/2)}, Size: core.Size{Width: core.Points(w), Height: core.Points(h)}}
			}
			return true
		})
	}
	n := 0
	for id, vc := range sys.VCams {
		b := boxes[id+"_confiner"]
		if b == nil || vc.Dimension != camera.Dim2D {
			continue
		}
		vc.Bounds2D = b
		vc.Fixed2D.Bounds = b
		if vc.Rig2D != nil && vc.Rig2D.Camera != nil {
			vc.Rig2D.Camera.Bounds = b
		}
		n++
	}
	return n
}
