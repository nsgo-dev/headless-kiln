package animconstraints

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// vrmRig returns a document holding a full VRM humanoid skeleton, fingers, eyes and jaw included, standing on Y = 0 and facing +Z with its arms hanging, and a face node whose mesh has a blink and one other morph target.
func vrmRig(t *testing.T) *gltf.Document {
	t.Helper()
	doc := &gltf.Document{}
	add := func(name string, parent int, x, y, z float32) int {
		doc.Nodes = append(doc.Nodes, gltf.Node{Name: name, Parent: parent, Translation: math3d.Vec3{X: x, Y: y, Z: z}, Rotation: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Mesh: -1, Skin: -1, Camera: -1, Light: -1})
		i := len(doc.Nodes) - 1
		if parent >= 0 {
			doc.Nodes[parent].Children = append(doc.Nodes[parent].Children, i)
		}
		return i
	}
	hips := add("Hips", -1, 0, 0.9, 0)
	spine := add("Spine", hips, 0, 0.1, 0)
	chest := add("Chest", spine, 0, 0.1, 0)
	upper := add("UpperChest", chest, 0, 0.1, 0)
	neck := add("Neck", upper, 0, 0.12, 0)
	head := add("Head", neck, 0, 0.08, 0)
	add("Jaw", head, 0, -0.03, 0.05)
	add("LeftEye", head, 0.03, 0.05, 0.07)
	add("RightEye", head, -0.03, 0.05, 0.07)
	for _, sd := range []struct {
		name string
		x    float32
	}{{"Left", 1}, {"Right", -1}} {
		s := sd.x
		sh := add(sd.name+"Shoulder", upper, 0.05*s, 0.08, 0)
		ua := add(sd.name+"UpperArm", sh, 0.1*s, 0, 0)
		la := add(sd.name+"LowerArm", ua, 0.05*s, -0.25, 0)
		hand := add(sd.name+"Hand", la, 0.02*s, -0.22, 0)
		// The palm faces the body, the thumb forward and on the palm's side.
		for _, f := range []struct {
			name string
			z    float32
		}{{"Index", 0.02}, {"Middle", 0}, {"Ring", -0.015}, {"Little", -0.03}} {
			p := add(sd.name+f.name+"Proximal", hand, 0, -0.08, f.z)
			m := add(sd.name+f.name+"Intermediate", p, 0, -0.03, 0)
			add(sd.name+f.name+"Distal", m, 0, -0.025, 0)
		}
		mc := add(sd.name+"ThumbMetacarpal", hand, -0.015*s, -0.02, 0.02)
		pr := add(sd.name+"ThumbProximal", mc, -0.01*s, -0.03, 0.01)
		add(sd.name+"ThumbDistal", pr, -0.005*s, -0.02, 0.005)
		ul := add(sd.name+"UpperLeg", hips, 0.08*s, -0.05, 0)
		ll := add(sd.name+"LowerLeg", ul, 0, -0.42, 0)
		foot := add(sd.name+"Foot", ll, 0, -0.38, 0)
		add(sd.name+"Toes", foot, 0, -0.04, 0.1)
	}
	face := add("Face", head, 0, 0, 0)
	doc.Nodes[face].Mesh = 0
	doc.Meshes = []gltf.Mesh{{Name: "Face", Primitives: []gltf.Primitive{{Targets: make([]gltf.MorphTarget, 2)}}, Extras: json.RawMessage(`{"targetNames":["aa","blink"]}`)}}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return doc
}

// gaitFrames generates kind on doc and returns the clip, the rig's pose helper and every key's local transforms.
func gaitFrames(t *testing.T, doc *gltf.Document, kind string) (scenecore4.GLBNodeAnimation, animcore.GaitReport, *animclipedit.RigPose, [][]math3d.Transform) {
	t.Helper()
	an, rep, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: kind, FPS: 30})
	if err != nil {
		t.Fatalf("%s: %v", kind, err)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	rp := animclipedit.NewRigPose(rig)
	frames, err := animbvh.ClipFrames(rp, an)
	if err != nil {
		t.Fatal(err)
	}
	return an, rep, rp, frames
}

func boneOf(t *testing.T, rp *animclipedit.RigPose, name string) int {
	t.Helper()
	j, ok := rp.Rig.BoneIndex(name)
	if !ok {
		t.Fatalf("no bone %s", name)
	}
	return j
}

// blinkKeys returns the blink weight of each key of an, from its weights channel on the face node.
func blinkKeys(t *testing.T, an scenecore4.GLBNodeAnimation) []float32 {
	t.Helper()
	for _, ch := range an.Channels {
		if ch.Path == "weights" {
			if len(ch.Values) != 2*len(an.Times) {
				t.Fatalf("weights channel has %d values for %d keys of 2 targets", len(ch.Values), len(an.Times))
			}
			var out []float32
			for k := range an.Times {
				if ch.Values[2*k] != 0 {
					t.Fatalf("key %d keys aa at %g, want only the blink", k, ch.Values[2*k])
				}
				out = append(out, ch.Values[2*k+1])
			}
			return out
		}
	}
	return nil
}

// TestGaitDetail generates every clip on a full VRM skeleton: the fingers curl toward the palm into a fist at an attack's strike and open away from it at a cast's release, the eyes, jaw and upper chest move, the face's blink shape is keyed alone and shuts the eyes in the hit, every one-shot ends where it started and idle_alt and idle end on their first key.
func TestGaitDetail(t *testing.T) {
	doc := vrmRig(t)
	// tipIn returns how far the right index fingertip sits toward the palm, in the hand's own frame, from where it is at rest.
	tipIn := func(rp *animclipedit.RigPose, f []math3d.Transform) float64 {
		g := rp.Globals(f)
		hand, tip := boneOf(t, rp, "RightHand"), boneOf(t, rp, "RightIndexDistal")
		local := g[hand].Inverse().TransformPoint(g[tip].Pos)
		rest := rp.RestG[hand].Inverse().TransformPoint(rp.RestG[tip].Pos)
		// The right palm faces +X at rest, toward the body.
		palm := rp.RestG[hand].Inverse().Rot.RotateVec3(math3d.Vec3{X: 1})
		return float64(local.Sub(rest).Dot(palm))
	}
	turned := func(rp *animclipedit.RigPose, frames [][]math3d.Transform, name string) bool {
		j := boneOf(t, rp, name)
		for _, f := range frames {
			if !f[j].Rot.ApproxEqual(rp.RestLocal[j].Rot, 1e-4) {
				return true
			}
		}
		return false
	}
	for _, kind := range []string{animcore.GaitIdle, animcore.GaitIdleAlt, animcore.GaitWalk, animcore.GaitRun, animcore.GaitJump, animcore.GaitAttack1, animcore.GaitAttack2, animcore.GaitHit, animcore.GaitCast} {
		an, rep, rp, frames := gaitFrames(t, doc, kind)
		for _, name := range []string{"LeftEye", "RightIndexProximal", "LeftMiddleIntermediate", "UpperChest"} {
			if kind != animcore.GaitWalk && kind != animcore.GaitRun && !turned(rp, frames, name) {
				t.Errorf("%s never turns %s", kind, name)
			}
		}
		if kind != animcore.GaitIdle && kind != animcore.GaitWalk && kind != animcore.GaitIdleAlt && !turned(rp, frames, "Jaw") {
			t.Errorf("%s never opens the jaw", kind)
		}
		last := len(frames) - 1
		if kind != animcore.GaitWalk && kind != animcore.GaitRun && kind != animcore.GaitJump {
			for j := range frames[0] {
				if !frames[last][j].Rot.ApproxEqual(frames[0][j].Rot, 1e-3) {
					t.Errorf("%s: %s ends at %v, want its first key %v", kind, rp.Rig.BoneName(j), frames[last][j].Rot, frames[0][j].Rot)
				}
			}
		}
		blink := blinkKeys(t, an)
		switch kind {
		case animcore.GaitAttack1:
			hit := int(math.Round(rep.Events[0].Time * 30))
			if in := tipIn(rp, frames[hit]); in < 0.01 {
				t.Errorf("attack1 hit: fingertip %.4g m toward the palm, want a fist", in)
			}
		case animcore.GaitCast:
			release := int(math.Round(rep.Events[0].Time*30)) + 2
			if in := tipIn(rp, frames[release]); in > -0.001 {
				t.Errorf("cast release: fingertip %.4g m toward the palm, want the hand open", in)
			}
		case animcore.GaitHit:
			shut := false
			for k, w := range blink {
				shut = shut || (w == 1 && an.Times[k] < 0.25)
			}
			if !shut || blink[len(blink)-1] != 0 {
				t.Errorf("hit blink %v, want the eyes shut at the blow and open at the end", blink)
			}
		case animcore.GaitIdle, animcore.GaitIdleAlt:
			if len(blink) == 0 || blink[0] != blink[len(blink)-1] {
				t.Errorf("%s blink %v, want blinks that loop", kind, blink)
			}
		}
	}
}

// TestIdleStandsTall stands the idle on nearly straight legs: the one that carries the weight within ten degrees of straight, the free one softer, and neither foot moving.
func TestIdleStandsTall(t *testing.T) {
	_, rep, rp, frames := gaitFrames(t, vrmRig(t), animcore.GaitIdle)
	bend := func(f int, side string) float64 {
		g := rp.Globals(frames[f])
		hip, knee, ankle := g[boneOf(t, rp, side+"UpperLeg")].Pos, g[boneOf(t, rp, side+"LowerLeg")].Pos, g[boneOf(t, rp, side+"Foot")].Pos
		return math.Acos(min(1, float64(knee.Sub(hip).Norm().Dot(ankle.Sub(knee).Norm())))) * 180 / math.Pi
	}
	for f := range frames {
		if l, r := bend(f, "Left"), bend(f, "Right"); min(l, r) > 12 || max(l, r) > 22 {
			t.Errorf("frame %d stands with its knees bent %.1f and %.1f degrees", f, l, r)
		}
	}
	// The weight starts on the left leg and is on the right one halfway.
	half := (len(frames) - 1) / 2
	if l, r := bend(0, "Left"), bend(0, "Right"); l > 10 || r < l+3 {
		t.Errorf("on the left leg the knees bend %.1f and %.1f degrees, want the left near straight and the right softer", l, r)
	}
	if l, r := bend(half, "Left"), bend(half, "Right"); r > 10 || l < r+3 {
		t.Errorf("on the right leg the knees bend %.1f and %.1f degrees, want the right near straight and the left softer", l, r)
	}
	if rep.PlantError > 1e-3 {
		t.Errorf("a foot moves %g m", rep.PlantError)
	}
}

// TestGuardMoves plays the guard as an armed idle: the weight shifts and the chest breathes far enough to see, over feet that stay where they stand.
func TestGuardMoves(t *testing.T) {
	_, rep, rp, frames := gaitFrames(t, vrmRig(t), animbvh.GaitGuard)
	travel := func(name string) float64 {
		lo, hi := math3d.Vec3{X: 9, Y: 9, Z: 9}, math3d.Vec3{X: -9, Y: -9, Z: -9}
		for _, local := range frames {
			p := rp.Globals(local)[boneOf(t, rp, name)].Pos
			lo = math3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
			hi = math3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
		}
		return float64(hi.Sub(lo).Len())
	}
	if hips, hand := travel("Hips"), travel("RightHand"); hips < 0.04 || hand < 0.05 {
		t.Errorf("the hips move %.3g m and the weapon's hand %.3g m, want a shift to see", hips, hand)
	}
	if rep.PlantError > 2e-3 || travel("LeftFoot") > 0.01 || travel("RightFoot") > 0.01 {
		t.Errorf("the feet move %.3g and %.3g m, want them planted", travel("LeftFoot"), travel("RightFoot"))
	}
}

func TestRetargetFaceBindings(t *testing.T) {
	src, dst := vrmRig(t), vrmRig(t)
	face := len(src.Nodes) - 1
	src.Nodes = append(src.Nodes, gltf.Node{Name: "Lashes", Mesh: 0})
	dst.Nodes[face].Weights = []float32{.3, .4}
	dst.Meshes[0].Extras = json.RawMessage(`{"targetNames":["blink","smile"]}`)
	clip := gltf.Animation{Channels: []gltf.AnimationChannel{
		{TargetNode: face, Path: gltf.PathWeights, Stride: 2, Times: []float32{0, 1}, Values: []float32{0, .2, 0, 1}, Interpolation: gltf.InterpolationStep},
		{TargetNode: face + 1, Path: gltf.PathWeights, Stride: 2, Times: []float32{0, 1}, Values: []float32{0, .5, 0, .8}, Interpolation: gltf.InterpolationLinear},
	}}
	out := scenecore4.GLBNodeAnimation{Times: []float32{0, .5, 1}}
	count, err := animcore.RetargetMorphs(&out, src, dst, &clip)
	if err != nil || count != 1 || len(out.Channels) != 1 {
		t.Fatalf("matching face: %v %+v", err, out)
	}
	values := out.Channels[0].Values
	for i, want := range []float32{.2, .4, .2, .4, 1, .4} {
		if values[i] != want {
			t.Fatalf("step or default mismatch: %v", values)
		}
	}
	dst.Nodes[face].Name = "Unknown"
	out.Channels = nil
	if n, err := animcore.RetargetMorphs(&out, src, dst, &clip); err != nil || n != 0 || len(out.Channels) != 0 {
		t.Fatalf("ambiguous target animated: %v %+v", err, out)
	}
	dst.Nodes[face].Name = "Face"
	dst.Meshes[0].Extras = json.RawMessage(`{"targetNames":["blink","blink"]}`)
	if n, err := animcore.RetargetMorphs(&out, src, dst, &clip); err != nil || n != 0 || len(out.Channels) != 0 {
		t.Fatalf("duplicate targets animated: %v %+v", err, out)
	}
}
