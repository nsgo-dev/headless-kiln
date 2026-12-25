package blendconstraint

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Pose is the scene at one frame with its constraints applied: each object's world matrix and each armature's pose matrices (Blender's pose_mat: the bone in the armature object's space), by bone name.
type Pose struct {
	World map[*blend.Object]blend.Mat4
	Bones map[*blend.Object]map[string]blend.Mat4
}

// ref is a constraint's owner or target: an object, or a bone of an armature object.
type ref struct {
	o *blend.Object
	b *blend.Bone
}

type solver struct {
	s      *Stacks
	st     *blend.State
	frame  float64
	pose   *Pose
	busy   map[*blend.Object]bool
	bbusy  map[ref]bool
	frames map[*blend.Object]bool
	// paths holds the paths of the curve objects whose modifiers move their control points, which can differ from one state to the next; Stacks.paths holds the others'.
	paths map[*blend.Object]*curvePath
}

func newSolver(s *Stacks, st *blend.State) *solver {
	return &solver{s: s, st: st, frame: st.Frame, pose: &Pose{World: map[*blend.Object]blend.Mat4{}, Bones: map[*blend.Object]map[string]blend.Mat4{}}, busy: map[*blend.Object]bool{}, bbusy: map[ref]bool{}, frames: map[*blend.Object]bool{}, paths: map[*blend.Object]*curvePath{}}
}

// Solve evaluates the scene at the state st, its animation and drivers already set: every object's world matrix through its parents, and every pose bone's matrix through its parent bones, each with its constraints applied in stack order where Blender applies them, after its parent's and its targets'.
func (s *Stacks) Solve(st *blend.State) *Pose {
	sv := newSolver(s, st)
	for _, o := range s.sc.Objects {
		sv.world(o)
		if o.Armature != nil {
			// A second pass poses the bones an IK chain moved after they were posed.
			for range 2 {
				for _, b := range o.Armature.Bones {
					sv.bone(o, b)
				}
			}
		}
	}
	return sv.pose
}

func (sv *solver) state(o *blend.Object) *blend.ObjectState { return sv.st.Objects[o] }

// world is o's world matrix with its constraints and its parents'.
func (sv *solver) world(o *blend.Object) blend.Mat4 {
	if m, ok := sv.pose.World[o]; ok {
		return m
	}
	w := sv.unconstrained(o)
	if sv.busy[o] {
		// A cycle of dependencies: read o as it is before its own constraints.
		return w
	}
	sv.busy[o] = true
	w = sv.apply(ref{o: o}, sv.s.Objects[o], w)
	delete(sv.busy, o)
	sv.pose.World[o] = w
	return w
}

// unconstrained is o's world matrix through its parents' final matrices, before its own constraints.
func (sv *solver) unconstrained(o *blend.Object) blend.Mat4 {
	os := sv.state(o)
	m := o.Transform.Matrix()
	if os != nil {
		m = os.Transform.Matrix()
	}
	if o.Parent == nil {
		return m
	}
	m = o.ParentInverse.Mul(m)
	if joined, ok := sv.s.pathed[o]; ok {
		// The path's transform at this state replaces the one FollowPaths joined to the parent inverse.
		if pm, ok := sv.parentPath(o); ok {
			if inv, ok := joined.Inverse(); ok {
				m = pm.Mul(inv).Mul(m)
			}
		}
	}
	pw := sv.world(o.Parent)
	if o.ParentBone != "" && o.Parent.Armature != nil {
		if b := boneNamed(o.Parent, o.ParentBone); b != nil && !b.Relative {
			bm := sv.bone(o.Parent, b)
			// An object parented to a bone hangs from its tail.
			setTranslation(&bm, transformPoint(bm, vec3{0, b.Length, 0}))
			pw = pw.Mul(bm)
		}
	}
	return pw.Mul(m)
}

func boneNamed(o *blend.Object, name string) *blend.Bone {
	if o == nil || o.Armature == nil {
		return nil
	}
	for _, b := range o.Armature.Bones {
		if b.Name == name {
			return b
		}
	}
	return nil
}

// restLocal is b's rest matrix relative to its parent's rest.
func restLocal(b *blend.Bone) blend.Mat4 {
	if b.Parent == nil {
		return b.Rest
	}
	return invert(b.Parent.Rest).Mul(b.Rest)
}

// bone is b's pose matrix in armature object o's space with its constraints and its parents'.
func (sv *solver) bone(o *blend.Object, b *blend.Bone) blend.Mat4 {
	poses := sv.pose.Bones[o]
	if poses == nil {
		poses = map[string]blend.Mat4{}
		sv.pose.Bones[o] = poses
	}
	if m, ok := poses[b.Name]; ok {
		return m
	}
	// An armature in Rest Position poses no bone, its constraints included.
	if os := sv.state(o); os != nil && os.RestPosition {
		poses[b.Name] = b.Rest
		return b.Rest
	}
	r := ref{o: o, b: b}
	m := sv.boneUnconstrained(o, b)
	if sv.bbusy[r] {
		return m
	}
	sv.bbusy[r] = true
	if cs := sv.s.Bones[o][b.Name]; len(cs) > 0 {
		aw := sv.world(o)
		w := sv.apply(r, cs, aw.Mul(m))
		m = invert(aw).Mul(w)
		if b.Connected && b.Parent != nil {
			// The head stays on the parent's tail, wherever the parent is now, an IK chain having turned it.
			setTranslation(&m, translation(sv.bone(o, b.Parent).Mul(restLocal(b))))
		}
	}
	delete(sv.bbusy, r)
	poses[b.Name] = m
	return m
}

// setBone sets b's pose matrix to m, as an IK chain turns it, and forgets the pose of every bone below it but those being posed, so they are posed again from it.
func (sv *solver) setBone(o *blend.Object, b *blend.Bone, m blend.Mat4) {
	poses := sv.pose.Bones[o]
	poses[b.Name] = m
	for _, c := range o.Armature.Bones {
		if sv.bbusy[ref{o: o, b: c}] {
			continue
		}
		for p := c.Parent; p != nil; p = p.Parent {
			if p == b {
				delete(poses, c.Name)
				break
			}
		}
	}
}

// boneUnconstrained is b's pose matrix through its parent's final one, before its own constraints: its pose transform under the parent's pose as b inherits it.
func (sv *solver) boneUnconstrained(o *blend.Object, b *blend.Bone) blend.Mat4 {
	return b.PoseMatrix(sv.parentPose(o, b), sv.basis(o, b))
}

// parentPose is the final pose matrix of b's parent, the identity for a root bone.
func (sv *solver) parentPose(o *blend.Object, b *blend.Bone) blend.Mat4 {
	if b.Parent == nil {
		return identity()
	}
	return sv.bone(o, b.Parent)
}

// basis is b's pose transform at the state.
func (sv *solver) basis(o *blend.Object, b *blend.Bone) blend.Mat4 {
	if os := sv.state(o); os != nil {
		if t, ok := os.Pose[b.Name]; ok {
			return t.Matrix()
		}
	}
	if t, ok := o.Pose[b.Name]; ok {
		return t.Matrix()
	}
	return identity()
}

// refWorld is r's world matrix: the object's, or the bone's posed in the armature, its location moved toward the tail by headTail of the bone's length.
func (sv *solver) refWorld(r ref, headTail float64) blend.Mat4 {
	w := sv.world(r.o)
	if r.b == nil {
		return w
	}
	m := w.Mul(sv.bone(r.o, r.b))
	if headTail != 0 {
		setTranslation(&m, transformPoint(m, vec3{0, r.b.Length * headTail, 0}))
	}
	return m
}

// spaceMat is the matrix of space for r, which a world matrix W reads as spaceMat⁻¹·W in; custom is the constraint's custom space.
func (sv *solver) spaceMat(r ref, space int, c *Constraint) blend.Mat4 {
	switch space {
	case spaceCustom:
		if c.Custom == nil {
			return identity()
		}
		return sv.refWorld(ref{o: c.Custom, b: boneNamed(c.Custom, c.CustomBone)}, 0)
	case spaceWorld:
		return identity()
	}
	if r.b == nil {
		if space != spaceLocal {
			return identity()
		}
		if r.o.Parent == nil {
			// Without a parent, Local Space takes the object's own rotation out of its world matrix, leaving its location turned into its own axes, as Blender 5.2 reads it.
			return fromMat3(normalized3(sv.world(r.o)), vec3{})
		}
		// Local Space is the object's own transform, without its parent and parent inverse.
		return sv.unconstrained(r.o).Mul(invert(sv.unconstrainedLocal(r.o)))
	}
	aw := sv.world(r.o)
	switch space {
	case spacePose:
		return aw
	case spaceLocalParent:
		return aw.Mul(r.b.Rest)
	case spaceLocal, spaceOwnerOrient:
		m := r.b.Rest
		if r.b.Parent != nil {
			m = sv.bone(r.o, r.b.Parent).Mul(restLocal(r.b))
		}
		return aw.Mul(m)
	}
	return identity()
}

// inheritLocal reports whether r is a bone read in its Local Space that does not inherit its parent's rotation and scale fully or reads its location in its parent's axes, so that no one matrix turns its pose matrices into its pose transforms; toSpace and fromSpace then pose it as its bone does (blend.Bone.PoseMatrix), under its parent's final pose matrix, which inheritLocal returns.
func (sv *solver) inheritLocal(r ref, space int) (blend.Mat4, bool) {
	if r.b == nil || space != spaceLocal || (r.b.InheritsFully() && !r.b.NoLocalLocation) {
		return blend.Mat4{}, false
	}
	parent := sv.parentPose(r.o, r.b)
	_, ok := r.b.BasisMatrix(parent, identity())
	return parent, ok
}

// toSpace reads r's world matrix w in space, as spaceMat⁻¹·w.
func (sv *solver) toSpace(r ref, space int, c *Constraint, w blend.Mat4) blend.Mat4 {
	if parent, ok := sv.inheritLocal(r, space); ok {
		m, _ := r.b.BasisMatrix(parent, invert(sv.world(r.o)).Mul(w))
		return m
	}
	return invert(sv.spaceMat(r, space, c)).Mul(w)
}

// fromSpace is the world matrix of r that space reads as m, the inverse of toSpace.
func (sv *solver) fromSpace(r ref, space int, c *Constraint, m blend.Mat4) blend.Mat4 {
	if parent, ok := sv.inheritLocal(r, space); ok {
		return sv.world(r.o).Mul(r.b.PoseMatrix(parent, m))
	}
	return sv.spaceMat(r, space, c).Mul(m)
}

// unconstrainedLocal is o's own transform matrix at the state.
func (sv *solver) unconstrainedLocal(o *blend.Object) blend.Mat4 {
	if os := sv.state(o); os != nil {
		return os.Transform.Matrix()
	}
	return o.Transform.Matrix()
}

// targetMat is target t of c read in c's target space, and its world matrix.
func (sv *solver) targetMat(c *Constraint, t Target, owner ref) (blend.Mat4, blend.Mat4, bool) {
	if t.Object == nil {
		return identity(), identity(), false
	}
	r := ref{o: t.Object}
	if t.Bone != "" {
		if r.b = boneNamed(t.Object, t.Bone); r.b == nil {
			return identity(), identity(), false
		}
	}
	w := sv.refWorld(r, c.HeadTail)
	if c.TarSpace == spaceOwnerOrient && r.b != nil && owner.b != nil {
		// The target's local transform turned into the owner's rest orientation.
		local := invert(sv.spaceMat(r, spaceLocal, c)).Mul(w)
		tr := to3(r.b.Rest)
		or := to3(owner.b.Rest)
		rel := fromMat3(or.transpose().mul(tr), vec3{})
		return rel.Mul(local).Mul(invert(rel)), w, true
	}
	return sv.toSpace(r, c.TarSpace, c, w), w, true
}

// apply applies the stack cs to owner r's world matrix w.
func (sv *solver) apply(r ref, cs []*Constraint, w blend.Mat4) blend.Mat4 {
	for _, c := range cs {
		fn := solvers[c.Kind]
		inf := sv.influence(r, c)
		if c.Off || fn == nil || inf <= 0 {
			continue
		}
		x := &solveCtx{sv: sv, c: c, owner: r, inf: inf}
		ok := true
		for _, t := range c.Targets {
			m, tw, valid := sv.targetMat(c, t, r)
			if !valid && !optionalTarget[c.Kind] {
				ok = false
				break
			}
			x.tars = append(x.tars, m)
			x.tarWorld = append(x.tarWorld, tw)
			x.valid = append(x.valid, valid)
		}
		if !ok || (needsTarget[c.Kind] && len(x.tars) == 0) {
			continue
		}
		x.own = sv.toSpace(r, c.OwnSpace, c, w)
		x.world = w
		out, changed := fn(x)
		if !changed {
			continue
		}
		if ownInfluence[c.Kind] {
			w = sv.fromSpace(r, c.OwnSpace, c, out)
		} else {
			w = interpolate(w, sv.fromSpace(r, c.OwnSpace, c, out), inf)
		}
	}
	return w
}

// ownInfluence names the constraints that apply their influence themselves: IK moves its target toward the chain's end by it.
var ownInfluence = map[string]bool{"ik": true}

// influence is c's influence at the frame.
func (sv *solver) influence(r ref, c *Constraint) float64 {
	if os := sv.state(r.o); os != nil {
		if v, ok := os.Influence[c.Path]; ok {
			return min(max(v, 0), 1)
		}
	}
	return c.Influence
}

// solveCtx is what one constraint's solver reads: the owner's matrix in the owner space, its world matrix, and each target's matrix in the target space.
type solveCtx struct {
	sv    *solver
	c     *Constraint
	owner ref
	own   blend.Mat4
	world blend.Mat4
	tars  []blend.Mat4
	valid []bool
	// tarWorld is each target's world matrix.
	tarWorld []blend.Mat4
	// inf is the constraint's influence at the frame.
	inf float64
}

// needsTarget names the constraints that do nothing without a target; optionalTarget those that run with a missing one.
var needsTarget = map[string]bool{
	"copy_location": true, "copy_rotation": true, "copy_scale": true, "copy_transforms": true, "limit_distance": true, "track_to": true, "damped_track": true, "locked_track": true, "stretch_to": true, "ik": true, "geometry_attribute": true, "shrinkwrap": true,
	"child_of": true, "floor": true, "transform": true, "armature": true, "follow_path": true, "clamp_to": true, "spline_ik": true,
}

var optionalTarget = map[string]bool{"pivot": true, "action": true}

// toOwn reads world matrix w in the owner space, as x.own reads the owner's.
func (x *solveCtx) toOwn(w blend.Mat4) blend.Mat4 {
	return x.sv.toSpace(x.owner, x.c.OwnSpace, x.c, w)
}
