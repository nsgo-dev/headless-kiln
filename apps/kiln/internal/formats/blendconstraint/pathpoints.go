package blendconstraint

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendmod"
)

// evalPoints runs modifier md on the control points m of the curve object on, with the objects it reads where they stand, at scene at's frame.
func evalPoints(on *blend.Object, m *blend.Mesh, md blend.Modifier, at *blend.Scene) (*blend.Mesh, error) {
	f := blendmod.Modifiers[md.Kind]
	if md.Kind == "armature" {
		f = blendmod.ArmaturePoints
	}
	if f == nil {
		return nil, fmt.Errorf("the %s modifier is not evaluated", md.Kind)
	}
	md.Scene = at
	return f(on, m, md)
}

// pointReads calls visit with every object the modifiers mods read, a lattice's own modifiers' included, and the bones of it they read, in the order of the modifiers and of their fields' names: where objects depend on each other, what the solver makes of them depends on which it solves first.
func pointReads(mods []blend.Modifier, visit func(o *blend.Object, bones []string)) {
	seen := map[*blend.Object]bool{}
	var walk func(mods []blend.Modifier)
	walk = func(mods []blend.Modifier) {
		for _, md := range mods {
			if !md.Viewport {
				continue
			}
			for _, field := range slices.Sorted(maps.Keys(md.Objects)) {
				o := md.Objects[field]
				if o == nil {
					continue
				}
				var bones []string
				switch {
				case o.Armature == nil:
				case md.Kind == "armature":
					for _, b := range o.Armature.Bones {
						if b.Deform {
							bones = append(bones, b.Name)
						}
					}
				case md.Kind == "hook":
					bones = []string{md.Value.String("subtarget")}
				case md.Kind == "warp" && field == "object_from":
					bones = []string{md.Value.String("bone_from")}
				case md.Kind == "warp" && field == "object_to":
					bones = []string{md.Value.String("bone_to")}
				}
				visit(o, bones)
				if o.Type == "lattice" && !seen[o] {
					seen[o] = true
					walk(o.Modifiers)
				}
			}
		}
	}
	walk(mods)
}

// placePoints puts curve object o and the objects and bones its modifiers mods read where the solver has them, for the modifiers to read, and returns what puts them back.
func (sv *solver) placePoints(o *blend.Object, mods []blend.Modifier) func() {
	type place struct {
		world blend.Mat4
		bones map[string]blend.Mat4
	}
	places := map[*blend.Object]*place{}
	visit := func(o *blend.Object, bones []string) {
		p := places[o]
		if p == nil {
			p = &place{world: sv.world(o)}
			places[o] = p
		}
		for _, name := range bones {
			if b := boneNamed(o, name); b != nil {
				if p.bones == nil {
					p.bones = map[string]blend.Mat4{}
				}
				p.bones[name] = sv.bone(o, b)
			}
		}
	}
	visit(o, nil)
	pointReads(mods, visit)
	// Solving places other curves' modifiers' objects in the same way, so everything is solved before anything is placed.
	saved := map[*blend.Object]place{}
	for o, p := range places {
		saved[o] = place{world: o.World, bones: o.PoseMats}
		o.World = p.world
		if p.bones != nil {
			o.PoseMats = p.bones
		}
	}
	return func() {
		for o, p := range saved {
			o.World, o.PoseMats = p.world, p.bones
		}
	}
}

// followsPath reports whether c places its owner on the path of its target curve.
func (c *Constraint) followsPath() bool {
	return (c.Kind == "follow_path" || c.Kind == "clamp_to" || c.Kind == "spline_ik") && len(c.Targets) > 0
}

// PathReads returns the objects, and the bones of them, that the modifiers moving curve object o's control points read, which change its path as they move; none for an object of another type.
func (s *Stacks) PathReads(o *blend.Object) []Target {
	if o == nil || o.Type != "curve" {
		return nil
	}
	var out []Target
	points, _ := o.PointModifiers()
	pointReads(points, func(c *blend.Object, bones []string) {
		if len(bones) == 0 {
			bones = []string{""}
		}
		for _, b := range bones {
			out = append(out, Target{Object: c, Bone: b, Weight: 1})
		}
	})
	return out
}

// PathWaves reports whether c places its owner on a path that changes with the frame by itself, a Wave modifier moving the curve's control points.
func (s *Stacks) PathWaves(c *Constraint) bool {
	if !c.followsPath() || c.Targets[0].Object == nil || c.Targets[0].Object.Type != "curve" {
		return false
	}
	points, _ := c.Targets[0].Object.PointModifiers()
	return slices.ContainsFunc(points, func(md blend.Modifier) bool { return md.Kind == "wave" })
}

// pointWarnings reports the modifiers that move curve object o's control points in Blender and that kiln leaves out of its path, or evaluates without everything they read.
func (s *Stacks) pointWarnings(o *blend.Object) {
	if o.Type != "curve" {
		return
	}
	points, _ := o.PointModifiers()
	if len(points) == 0 {
		return
	}
	warn := func(md blend.Modifier, detail string) {
		s.warn(o.Name, fmt.Sprintf("the %s modifier %q %s", md.Kind, md.Name, detail))
	}
	o.DeformedCurve(func(on *blend.Object, m *blend.Mesh, md blend.Modifier) *blend.Mesh {
		out, err := evalPoints(on, m, md, s.sc)
		if err != nil {
			warn(md, fmt.Sprintf("is left out of the path that constraints and children follow: %v", err))
			return m
		}
		return out
	})
	animated := map[string]bool{}
	note := func(cs []*blend.FCurve) {
		for _, c := range cs {
			for _, md := range points {
				if strings.HasPrefix(c.Path, "modifiers["+quotePath(md.Name)+"]") {
					animated[md.Name] = true
				}
			}
		}
	}
	for _, st := range o.Anim.Actions() {
		if slot := st.Action.SlotFor(st.SlotHandle, "OB"); slot != nil {
			note(slot.Curves)
		}
	}
	if o.Anim != nil {
		note(o.Anim.Drivers)
	}
	for _, md := range points {
		if animated[md.Name] {
			warn(md, "has animated or driven settings, which keep their saved values in the path that constraints and children follow")
		}
		for _, field := range []string{"object", "target", "auxTarget"} {
			t := md.Objects[field]
			if t == nil {
				continue
			}
			switch md.Kind {
			case "shrinkwrap", "meshdeform", "curve":
				if slices.ContainsFunc(t.Modifiers, func(m blend.Modifier) bool { return m.Viewport }) {
					warn(md, fmt.Sprintf("reads %s before its modifiers in the path that constraints and children follow", t.Name))
				}
			case "armature":
				if t.Armature != nil && slices.ContainsFunc(t.Armature.Bones, func(b *blend.Bone) bool { return b.Deform && b.BBone.Segments > 1 }) {
					warn(md, fmt.Sprintf("takes the B-Bones of %s as straight in the path that constraints and children follow", t.Name))
				}
			}
		}
	}
}
