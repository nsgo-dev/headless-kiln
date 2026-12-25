// Package blendconstraint evaluates the object and bone constraints of a .blend scene, as Blender evaluates them after the scene's animation and drivers. It was written from the Blender manual and Python API and from what Blender 5.2 gives through bpy (testdata/gen/make_fixtures.py records it), without reference to Blender's source code; the DNA fields each constraint keeps were found by setting each property through the Python API and reading the saved file.
package blendconstraint

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Kinds of constraint by bConstraint.type, named as Blender's Python API names them, lower case.
var kinds = map[int64]string{
	1: "child_of", 2: "track_to", 3: "ik", 4: "follow_path", 5: "limit_rotation", 6: "limit_location", 7: "limit_scale", 8: "copy_rotation", 9: "copy_location", 10: "copy_scale",
	12: "action", 13: "locked_track", 14: "limit_distance", 15: "stretch_to", 16: "floor", 18: "clamp_to", 19: "transform", 20: "shrinkwrap", 21: "damped_track", 22: "spline_ik",
	23: "copy_transforms", 24: "maintain_volume", 25: "pivot", 26: "follow_track", 27: "camera_solver", 28: "object_solver", 29: "transform_cache", 30: "armature", 31: "geometry_attribute",
}

// Spaces a constraint reads its owner and targets in, by bConstraint.ownspace and tarspace.
const (
	spaceWorld       = 0
	spaceLocal       = 1
	spacePose        = 2
	spaceLocalParent = 3
	spaceCustom      = 5
	spaceOwnerOrient = 6
)

// bConstraint.flag bits.
const (
	flagDisabled = 512
	flagBBone    = 1024
)

// Constraint is one constraint of an object's or a pose bone's stack.
type Constraint struct {
	Name string
	// Kind is the constraint's type, such as copy_location.
	Kind string
	// Off is set for a muted or disabled constraint, which Blender skips.
	Off       bool
	Influence float64
	// OwnSpace and TarSpace are the spaces the owner and targets are read in; Custom is the object, and CustomBone the bone of it, a custom space is relative to.
	OwnSpace, TarSpace int
	Custom             *blend.Object
	CustomBone         string
	// HeadTail places a bone target's point from its head (0) to its tail (1).
	HeadTail float64
	Targets  []Target
	// Data views the type's own struct, such as bLocateLikeConstraint.
	Data blend.Value
	// Value views the bConstraint.
	Value blend.Value
	// Path is the constraint's animation path, such as constraints["Name"] or pose.bones["Bone"].constraints["Name"].
	Path string
}

// Target is an object a constraint reads, or a bone of it, with its weight for an armature constraint.
type Target struct {
	Object *blend.Object
	Bone   string
	Weight float64
}

// Stacks holds every constraint stack of a scene: each object's and each pose bone's of each armature object.
type Stacks struct {
	Objects map[*blend.Object][]*Constraint
	Bones   map[*blend.Object]map[string][]*Constraint
	// Warnings names the constraints kiln does not evaluate, which leave their owner as it is, and those it approximates.
	Warnings []blend.Warning
	sc       *blend.Scene
	byBlock  map[*blend.Block]*blend.Object
	paths    map[*blend.Object]*curvePath
	// caches holds the transform each Transform Cache constraint streams, nil for one without a cache file.
	caches map[*Constraint]*xformCache
	// clips holds the movie clips the tracking constraints read, by block.
	clips map[*blend.Block]*movieClip
	// ikBones holds each armature object's pose bones' IK settings by bone name, and itasc the armature objects posed by the iTaSC solver.
	ikBones map[*blend.Object]map[string]ikBone
	itasc   map[*blend.Object]bool
	// pathed holds the objects a curve parent moves along its path (pathParented), each with the path's transform FollowPaths joined to its parent inverse, the identity until then.
	pathed map[*blend.Object]blend.Mat4
}

// Read reads the constraint stacks of the scene's objects and pose bones.
func Read(sc *blend.Scene) *Stacks {
	s := &Stacks{Objects: map[*blend.Object][]*Constraint{}, Bones: map[*blend.Object]map[string][]*Constraint{}, sc: sc, byBlock: map[*blend.Block]*blend.Object{}, paths: map[*blend.Object]*curvePath{}, caches: map[*Constraint]*xformCache{}, clips: map[*blend.Block]*movieClip{}, ikBones: map[*blend.Object]map[string]ikBone{}, itasc: map[*blend.Object]bool{}, pathed: map[*blend.Object]blend.Mat4{}}
	for _, o := range sc.Objects {
		if b := o.Value.Block(); b != nil {
			s.byBlock[b] = o
		}
		if pathParented(o) {
			s.pathed[o] = blend.Identity()
			s.pathOf(o.Parent)
		}
		if pose := o.Value.Get("pose"); o.Armature != nil && pose.Valid() {
			s.itasc[o] = pose.Int("iksolver") == ikSolverITaSC
			s.ikBones[o] = map[string]ikBone{}
			for _, pc := range pose.List("chanbase") {
				s.ikBones[o][pc.String("name")] = readIKBone(pc)
			}
		}
	}
	for _, o := range sc.Objects {
		if cs := s.stack(o, "", o.Value.List("constraints")); len(cs) > 0 {
			s.Objects[o] = cs
		}
		pose := o.Value.Get("pose")
		if o.Armature == nil || !pose.Valid() {
			continue
		}
		for _, pc := range pose.List("chanbase") {
			name := pc.String("name")
			if cs := s.stack(o, name, pc.List("constraints")); len(cs) > 0 {
				if s.Bones[o] == nil {
					s.Bones[o] = map[string][]*Constraint{}
				}
				s.Bones[o][name] = cs
			}
		}
	}
	s.ikShareWarnings()
	return s
}

// Any reports whether the scene has a constraint kiln evaluates.
func (s *Stacks) Any() bool { return len(s.Objects) > 0 || len(s.Bones) > 0 || len(s.pathed) > 0 }

// PathParented reports whether a curve parent with Path Animation on moves object o along its path, which Solve and FollowPaths place it by.
func (s *Stacks) PathParented(o *blend.Object) bool {
	_, ok := s.pathed[o]
	return ok
}

func (s *Stacks) object(b *blend.Block) *blend.Object {
	if b == nil {
		return nil
	}
	return s.byBlock[b]
}

func (s *Stacks) stack(o *blend.Object, bone string, list []blend.Value) []*Constraint {
	var out []*Constraint
	owner := o.Name
	if bone != "" {
		owner += ":" + bone
	}
	for _, v := range list {
		c := &Constraint{Name: v.String("name"), Kind: kinds[v.Int("type")], Influence: v.Float("enforce"), OwnSpace: int(v.Int("ownspace")), TarSpace: int(v.Int("tarspace")), HeadTail: v.Float("headtail"), Value: v, Data: v.Get("data")}
		c.Off = v.Int("flag")&flagDisabled != 0
		c.Path = fmt.Sprintf("constraints[%s]", quotePath(c.Name))
		if bone != "" {
			c.Path = fmt.Sprintf("pose.bones[%s].%s", quotePath(bone), c.Path)
		}
		c.Custom, c.CustomBone = s.object(v.Deref("space_object")), v.String("space_subtarget")
		if c.Kind == "" {
			s.warn(owner, fmt.Sprintf("the constraint %q of type %d is not one kiln knows", c.Name, v.Int("type")))
			continue
		}
		d := c.Data
		if setting, n := badAxis(c); setting != "" && !c.Off {
			s.warn(owner, fmt.Sprintf("the %s constraint %q has the %s %d, which Blender does not have, so it leaves its owner as it is", c.Kind, c.Name, setting, n))
			c.Off = true
		}
		switch c.Kind {
		case "armature":
			for _, t := range d.List("targets") {
				c.Targets = append(c.Targets, Target{Object: s.object(t.Deref("tar")), Bone: t.String("subtarget"), Weight: t.Float("weight")})
			}
		case "shrinkwrap", "geometry_attribute":
			c.Targets = []Target{{Object: s.object(d.Deref("target")), Weight: 1}}
		default:
			if d.Has("tar") {
				t := Target{Object: s.object(d.Deref("tar")), Weight: 1}
				if d.Has("subtarget") {
					t.Bone = d.String("subtarget")
				}
				c.Targets = []Target{t}
			}
		}
		if c.Kind == "armature" && !c.Off {
			flag := d.Int("flag")
			if flag&armaturePreserveVolume != 0 {
				for _, t := range c.Targets {
					if t.Object != nil && scaled(t.Object) {
						s.warn(owner, fmt.Sprintf("the armature constraint %q preserves volume under the scaled armature object %s, which is approximated", c.Name, t.Object.Name))
						break
					}
				}
			}
		}
		if v.Int("flag")&flagBBone != 0 && !c.Off {
			s.warn(owner, fmt.Sprintf("the %s constraint %q follows a B-Bone's curve, which kiln takes as the straight bone", c.Kind, c.Name))
		}
		if c.Kind == "shrinkwrap" && !c.Off {
			switch {
			case d.Int("shrinkType") == shrinkProject && d.Int("shrinkMode") == wrapAbove:
				s.warn(owner, fmt.Sprintf("the shrinkwrap constraint %q projects above the surface, which is approximated", c.Name))
			case d.Int("shrinkType") == shrinkSurface && d.Int("shrinkMode") != wrapOnSurface && d.Int("shrinkMode") != wrapAbove && smoothMesh(c.Targets[0].Object):
				s.warn(owner, fmt.Sprintf("the shrinkwrap constraint %q keeps its distance along the smooth normals of %s, which is approximated", c.Name, c.Targets[0].Object.Name))
			}
		}
		if (c.Kind == "shrinkwrap" || c.Kind == "geometry_attribute") && !c.Off && c.Targets[0].Object != nil && len(c.Targets[0].Object.Modifiers) > 0 {
			s.warn(owner, fmt.Sprintf("the %s constraint %q reads %s's mesh before its modifiers", c.Kind, c.Name, c.Targets[0].Object.Name))
		}
		if sameAxes(c) && !c.Off {
			s.warn(owner, fmt.Sprintf("the %s constraint %q has the same axis for its direction and up, which Blender holds invalid, so it leaves its owner as it is", c.Kind, c.Name))
		}
		if c.followsPath() && !c.Off {
			// Reading the path reports what kiln leaves out of it.
			s.pathOf(c.Targets[0].Object)
		}
		if c.Kind == "spline_ik" && !c.Off {
			s.splineWarnings(o, bone, owner, c)
		}
		if c.Kind == "transform_cache" && !c.Off {
			xc, err := s.readCache(c)
			if err != nil {
				s.warn(owner, fmt.Sprintf("the transform_cache constraint %q leaves its owner as it is: %v", c.Name, err))
			}
			s.caches[c] = xc
		}
		if (c.Kind == "follow_track" || c.Kind == "camera_solver" || c.Kind == "object_solver") && !c.Off {
			s.trackingWarnings(owner, c)
		}
		if c.Kind == "ik" && !c.Off {
			s.ikWarnings(o, bone, owner, c)
		}
		if !evaluated[c.Kind] && !c.Off {
			s.warn(owner, fmt.Sprintf("the %s constraint %q is not evaluated, so it leaves its owner as it is", c.Kind, c.Name))
		}
		out = append(out, c)
	}
	return out
}

// badAxis returns the axis setting of constraint c that names no axis, by its name in Blender, and its value, or "" when all do.
func badAxis(c *Constraint) (setting string, n int64) {
	d := c.Data
	switch c.Kind {
	case "maintain_volume":
		if n = d.Int("flag"); n < 0 || n > 2 {
			return "free axis", n
		}
	case "track_to":
		if n = d.Int("reserved2"); n < 0 || n > 2 {
			return "up axis", n
		}
	case "follow_path":
		if n = d.Int("trackflag"); n < 0 || n > 5 {
			return "forward axis", n
		}
		if n = d.Int("upflag"); n < 0 || n > 2 {
			return "up axis", n
		}
	}
	return "", 0
}

// smoothMesh reports whether o is a mesh with a face shaded smooth.
func smoothMesh(o *blend.Object) bool {
	if o == nil || o.Mesh == nil {
		return false
	}
	for f := 0; f+1 < len(o.Mesh.FaceOffsets); f++ {
		if smooth(o.Mesh, f) {
			return true
		}
	}
	return false
}

// scaled reports whether o's world matrix scales.
func scaled(o *blend.Object) bool {
	l := axisLengths(o.World)
	return math.Abs(l[0]-1) > 1e-6 || math.Abs(l[1]-1) > 1e-6 || math.Abs(l[2]-1) > 1e-6
}

// quotePath quotes a name the way Blender writes it in an animation path.
func quotePath(name string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`
}

func (s *Stacks) warn(target, detail string) {
	s.Warnings = append(s.Warnings, blend.Warning{Kind: "constraint", Target: target, Detail: detail})
}
