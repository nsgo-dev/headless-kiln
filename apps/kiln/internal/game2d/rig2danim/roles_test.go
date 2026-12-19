package rig2danim

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
)

// chainBones builds bones from name, parent, head and tail, parents first.
func chainBones(t *testing.T, spec [][2]string, pts map[string][4]float64) []rig2d.Bone {
	t.Helper()
	idx := map[string]int{}
	var out []rig2d.Bone
	for _, s := range spec {
		p := pts[s[0]]
		b := rig2d.Bone{Name: s[0], ParentName: s[1], Head: rig2d.Vec{p[0], p[1]}, Tail: rig2d.Vec{p[2], p[3]}, Parent: -1}
		if s[1] != "" {
			pi, ok := idx[s[1]]
			if !ok {
				t.Fatalf("bone %s before its parent %s", s[0], s[1])
			}
			b.Parent = pi
		}
		idx[s[0]] = len(out)
		out = append(out, b)
	}
	return out
}

// humanoid lays a humanoid out under the given names: root, hips, spine, neck, head, then each side's upper arm, forearm, hand, thigh, shin and foot, then a tail.
func humanoid(t *testing.T, names []string) []rig2d.Bone {
	t.Helper()
	geo := [][4]float64{
		{32, 92, 32, 88}, {32, 52, 32, 44}, {32, 44, 32, 31}, {32, 31, 33, 25}, {33, 25, 34, 6},
		{34, 32, 36, 45}, {36, 45, 37, 57}, {37, 57, 38, 62}, {34, 53, 35, 71}, {35, 71, 34, 89}, {34, 89, 42, 90},
		{30, 32, 28, 45}, {28, 45, 29, 57}, {29, 57, 30, 62}, {30, 53, 29, 71}, {29, 71, 29, 89}, {29, 89, 36, 90},
		{30, 50, 18, 54},
	}
	parents := []int{-1, 0, 1, 2, 3, 2, 5, 6, 1, 8, 9, 2, 11, 12, 1, 14, 15, 1}
	var spec [][2]string
	pts := map[string][4]float64{}
	for i, n := range names {
		p := ""
		if parents[i] >= 0 {
			p = names[parents[i]]
		}
		spec = append(spec, [2]string{n, p})
		pts[n] = geo[i]
	}
	return chainBones(t, spec, pts)
}

var humanoidRoles = []string{"root", "hips", "spine", "neck", "head",
	"upper_arm_l", "lower_arm_l", "hand_l", "upper_leg_l", "lower_leg_l", "foot_l",
	"upper_arm_r", "lower_arm_r", "hand_r", "upper_leg_r", "lower_leg_r", "foot_r", "tail"}

// TestInferNames reads the roles of humanoids named as Spine's examples, DragonBones', Blender's, Unity's and Mixamo's name them.
func TestInferNames(t *testing.T) {
	for _, c := range []struct {
		scheme string
		names  []string
	}{
		{"spine", []string{"root", "hip", "torso", "neck", "head", "front-upper-arm", "front-bracer", "front-fist", "front-thigh", "front-shin", "front-foot", "rear-upper-arm", "rear-bracer", "rear-fist", "rear-thigh", "rear-shin", "rear-foot", "tail1"}},
		{"dragonbones", []string{"root", "pelvis", "chest", "neck", "head", "upperarmL", "forearmL", "handL", "thighL", "calfL", "footL", "upperarmR", "forearmR", "handR", "thighR", "calfR", "footR", "tail"}},
		{"dragonbones-limb-first", []string{"root", "pelvis", "body", "neck", "head", "armUpperL", "armLowerL", "handL", "legUpperL", "legLowerL", "footL", "armUpperR", "armLowerR", "handR", "legUpperR", "legLowerR", "footR", "tail_01"}},
		{"prefix", []string{"root", "hips", "spine", "neck", "head", "L_arm", "L_forearm", "L_hand", "L_thigh", "L_shin", "L_foot", "R_arm", "R_forearm", "R_hand", "R_thigh", "R_shin", "R_foot", "Tail"}},
		{"blender", []string{"root", "hips", "spine", "neck", "head", "arm.L", "forearm.L", "hand.L", "thigh.L", "shin.L", "foot.L", "arm.R", "forearm.R", "hand.R", "thigh.R", "shin.R", "foot.R", "tail.001"}},
		{"mixamo", []string{"Root", "Hips", "Spine", "Neck", "Head", "LeftArm", "LeftForeArm", "LeftHand", "LeftUpLeg", "LeftLeg", "LeftFoot", "RightArm", "RightForeArm", "RightHand", "RightUpLeg", "RightLeg", "RightFoot", "TailBase"}},
	} {
		r := Infer(humanoid(t, c.names), nil)
		for i, want := range humanoidRoles {
			if r.Of[i] != want {
				t.Errorf("%s: %s is %q, want %q", c.scheme, c.names[i], r.Of[i], want)
			}
		}
		if r.Hips != 1 || r.Head != 4 || !r.hasLegs || r.Legs[0] != (Limb{8, 9, 10}) || r.Arms[1] != (Limb{11, 12, 13}) || len(r.Chains) != 1 || r.Chains[0].Role != rig2d.RoleTail {
			t.Errorf("%s: roles %+v", c.scheme, r)
		}
	}
}

// TestInferShape finds the body and limbs of an unnamed skeleton, as kiln rig2d guesses one, from the hierarchy and setup pose, and continues a named chain into its unnamed bones.
func TestInferShape(t *testing.T) {
	names := []string{"bone0", "bone1", "bone2", "bone3", "bone4", "bone5", "bone6", "bone7", "bone8", "bone9", "bone10", "bone11", "bone12", "bone13", "bone14", "bone15", "bone16", "bone17"}
	bones := humanoid(t, names)[1:]
	for i := range bones {
		bones[i].Parent--
	}
	bones[0].Parent, bones[0].ParentName = -1, ""
	r := Infer(bones, nil)
	for i, want := range humanoidRoles[1:] {
		if r.Of[i] != want {
			t.Errorf("%s is %q, want %q", bones[i].Name, r.Of[i], want)
		}
	}

	hair := chainBones(t, [][2]string{{"hips", ""}, {"head", "hips"}, {"hair", "head"}, {"bone3", "hair"}, {"bone4", "bone3"}},
		map[string][4]float64{"hips": {0, 50, 0, 30}, "head": {0, 30, 0, 10}, "hair": {-4, 12, -8, 20}, "bone3": {-8, 20, -10, 28}, "bone4": {-10, 28, -11, 34}})
	r = Infer(hair, nil)
	if len(r.Chains) != 1 || r.Chains[0].Role != rig2d.RoleHair || len(r.Chains[0].Bones) != 3 {
		t.Fatalf("chains %+v, roles %q", r.Chains, r.Of)
	}
}

// TestInferOverride takes the skeleton file's roles over names, and none keeps a bone still.
func TestInferOverride(t *testing.T) {
	names := []string{"root", "hips", "spine", "neck", "head", "arm.L", "forearm.L", "hand.L", "thigh.L", "shin.L", "foot.L", "arm.R", "forearm.R", "hand.R", "thigh.R", "shin.R", "foot.R", "sword"}
	r := Infer(humanoid(t, names), map[string]string{"sword": rig2d.RoleNone, "hand.L": rig2d.RoleNone, "root": "hips", "hips": "spine"})
	if r.Of[17] != "" || r.Of[7] != "" || r.Arms[0].End != -1 || r.Hips != 0 || r.Spine[0] != 1 || r.Spine[1] != 2 {
		t.Fatalf("roles %q hips %d spine %v", r.Of, r.Hips, r.Spine)
	}
	if _, err := rig2d.ParseSkeleton([]byte("bones:\n  - {name: a, head: [0, 0], tail: [0, 9]}\nroles: {a: wing}\n")); err == nil {
		t.Fatal("unknown role accepted")
	}
	if _, err := rig2d.ParseSkeleton([]byte("bones:\n  - {name: a, head: [0, 0], tail: [0, 9]}\nroles: {b: hips}\n")); err == nil {
		t.Fatal("role of a missing bone accepted")
	}
}
