package gnscene

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// spaceRelative is Bone Info's Relative transform space, which brings the pose and rest pose into the evaluated object's space.
const spaceRelative = 1

// stateKey caches the scene's animated values at a frame for an evaluation.
type stateKey struct{ frame float64 }

// boneInfo gives a bone's pose: its armature-space pose matrix, each bone's rest transform relative to its parent's moved by its parent's pose and then by its own location, rotation and scale (which a connected bone takes without its location), at the scene's frame with the actions and drivers that move them; its rest transform and length; those channels' matrix; and its local pose, the pose from its rest with its parent's pose taken out, which without constraints is that matrix in the Original space. Relative brings the pose and rest pose from the armature's space into the evaluated object's. A bone the armature does not have gives identities and zero.
func boneInfo(x *gn.Exec) error {
	o, err := object(x, "Armature")
	if err != nil {
		return err
	}
	name, err := x.Single("Bone Name", gn.TString)
	if err != nil {
		return err
	}
	var bone *blend.Bone
	if o != nil && o.Armature != nil {
		for _, b := range o.Armature.Bones {
			if b.Name == name.Str(0) {
				bone = b
			}
		}
	}
	if bone == nil {
		for _, s := range x.Node.Outputs {
			x.Set(s.Identifier, gn.ZeroValue(s.Type))
		}
		return nil
	}
	for _, pc := range o.Value.Get("pose").List("chanbase") {
		if len(pc.List("constraints")) > 0 {
			return fmt.Errorf("the armature %s has bone constraints, which kiln does not apply in geometry nodes", o.Name)
		}
	}
	channels := o.Pose
	if o.Anim != nil && x.Env.Scene != nil {
		frame := x.Env.Frame
		st := x.Env.Cached(stateKey{frame}, func() any { return x.Env.Scene.Evaluate(frame) }).(*blend.State)
		if os := st.Objects[o]; os != nil {
			channels = os.Pose
		}
	}
	basis := func(b *blend.Bone) blend.Mat4 {
		t, ok := channels[b.Name]
		if !ok {
			return blend.Identity()
		}
		if b.Connected {
			t.Loc, t.DLoc = [3]float64{}, [3]float64{}
		}
		return t.Matrix()
	}
	var pose func(b *blend.Bone) blend.Mat4
	pose = func(b *blend.Bone) blend.Mat4 {
		if b.Parent == nil {
			return b.Rest.Mul(basis(b))
		}
		inv, _ := b.Parent.Rest.Inverse()
		return pose(b.Parent).Mul(inv.Mul(b.Rest)).Mul(basis(b))
	}
	channel := blend.Identity()
	if t, ok := channels[bone.Name]; ok {
		channel = t.Matrix()
	}
	p, rest := pose(bone), bone.Rest
	if x.Prop("custom1") == spaceRelative {
		into := o.World
		if self := x.Env.Object; self != nil {
			if inv, ok := self.World.Inverse(); ok {
				into = inv.Mul(o.World)
			}
		}
		p, rest = into.Mul(p), into.Mul(rest)
	}
	// The local pose is the pose from the rest, its parent's pose taken out in the armature's space; in the Relative space this mixes spaces, as Blender's does.
	local := p
	if bone.Parent != nil {
		inv, _ := pose(bone.Parent).Inverse()
		local = bone.Parent.Rest.Mul(inv).Mul(p)
	}
	if inv, ok := rest.Inverse(); ok {
		local = inv.Mul(local)
	}
	single(x, "Pose", gn.MatValue(toMat(p)))
	single(x, "Local Pose", gn.MatValue(toMat(local)))
	single(x, "Transform Pose", gn.MatValue(toMat(channel)))
	single(x, "Rest Pose", gn.MatValue(toMat(rest)))
	single(x, "Rest Length", gn.FloatValue(float32(bone.Length)))
	single(x, "Exists", gn.BoolValue(true))
	return nil
}
