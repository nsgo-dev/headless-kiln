package animconstraints

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// boneDoc builds a skeleton-only document from add calls; rot turns a joint's rest orientation about X by deg degrees.
type boneDoc struct{ doc *gltf.Document }

func (b *boneDoc) Add(name string, parent int, x, y, z, deg float32) int {
	d := b.doc
	d.Nodes = append(d.Nodes, gltf.Node{Name: name, Parent: parent, Translation: math3d.Vec3{X: x, Y: y, Z: z}, Rotation: math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, deg*math.Pi/180), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Mesh: -1, Skin: -1, Camera: -1, Light: -1})
	i := len(d.Nodes) - 1
	if parent >= 0 {
		d.Nodes[parent].Children = append(d.Nodes[parent].Children, i)
	}
	return i
}

// dogRig is a small quadruped facing +Z: a spine, four three-bone legs and a straight three-bone tail with an end joint, and a clip that walks it forward while turning its spine, legs and tail.
func dogRig(t *testing.T) *gltf.Document {
	t.Helper()
	b := &boneDoc{doc: &gltf.Document{}}
	pelvis := b.Add("pelvis", -1, 0, 0.6, 0, 0)
	s1 := b.Add("spine1", pelvis, 0, 0, 0.2, 0)
	s2 := b.Add("spine2", s1, 0, 0.02, 0.2, 0)
	neck := b.Add("neck", s2, 0, 0.1, 0.15, 0)
	b.Add("head", neck, 0, 0.1, 0.1, 0)
	legs := map[string]int{}
	for _, side := range []struct {
		n string
		x float32
	}{{"l", 1}, {"r", -1}} {
		for _, end := range []struct {
			n      string
			parent int
		}{{"f", s2}, {"h", pelvis}} {
			up := b.Add(end.n+side.n+"_upper", end.parent, 0.1*side.x, -0.05, 0, 0)
			low := b.Add(end.n+side.n+"_lower", up, 0, -0.25, 0.03, 0)
			b.Add(end.n+side.n+"_paw", low, 0, -0.25, -0.03, 0)
			legs[end.n+side.n] = up
		}
	}
	t1 := b.Add("tail1", pelvis, 0, 0.05, -0.1, 0)
	t2 := b.Add("tail2", t1, 0, 0, -0.15, 0)
	t3 := b.Add("tail3", t2, 0, 0, -0.15, 0)
	b.Add("tail_end", t3, 0, 0, -0.15, 0)
	rot := func(node int, axis math3d.Vec3, degs ...float32) gltf.AnimationChannel {
		ch := gltf.AnimationChannel{TargetNode: node, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Stride: 4}
		rest := b.doc.Nodes[node].Rotation
		for i, d := range degs {
			q := math3d.QuatFromAxisAngle(axis, d*math.Pi/180).Mul(rest)
			ch.Times = append(ch.Times, float32(i)*0.5)
			ch.Values = append(ch.Values, q.X, q.Y, q.Z, q.W)
		}
		return ch
	}
	x, y, z := math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}
	b.doc.Animations = []gltf.Animation{{Name: "trot", Channels: []gltf.AnimationChannel{
		{TargetNode: pelvis, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Stride: 3, Times: []float32{0, 0.5, 1}, Values: []float32{0, 0.6, 0, 0.02, 0.64, 0.3, 0, 0.6, 0.6}},
		rot(pelvis, y, 0, 15, -10),
		rot(s1, z, 0, 8, -6),
		rot(s2, x, 0, -12, 10),
		rot(neck, x, 0, 20, -15),
		rot(legs["fl"], x, 30, -25, 30),
		rot(legs["fl"]+1, x, -10, -40, -10),
		rot(legs["hr"], x, -20, 35, -20),
		rot(legs["hr"]+1, z, 5, 30, 5),
		rot(t1, y, 0, 25, -25),
		rot(t2, x, 0, 30, 10),
		rot(t3, y, 0, -20, 35),
	}}}
	if err := b.doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return b.doc
}

// wolfRig is a larger quadruped with renamed bones, legs whose rest joints are turned and bent the other way, a curled five-bone tail and unmapped ears and dewclaws.
func wolfRig(t *testing.T) *gltf.Document {
	t.Helper()
	b := &boneDoc{doc: &gltf.Document{}}
	hips := b.Add("Hips", -1, 0, 0.9, 0, 10)
	sp := b.Add("SpineLow", hips, 0, 0.03, 0.35, -10)
	ch := b.Add("SpineHigh", sp, 0, 0.05, 0.3, 0)
	neck := b.Add("Neck", ch, 0, 0.18, 0.2, -30)
	head := b.Add("Head", neck, 0, 0.12, 0.1, 0)
	b.Add("EarL", head, 0.05, 0.1, 0, 0)
	for _, side := range []struct {
		n string
		x float32
	}{{"L", 1}, {"R", -1}} {
		for _, end := range []struct {
			n      string
			parent int
		}{{"Front", ch}, {"Hind", hips}} {
			up := b.Add(end.n+"Thigh"+side.n, end.parent, 0.14*side.x, -0.08, 0, 25)
			low := b.Add(end.n+"Shin"+side.n, up, 0, -0.35, -0.06, -40)
			b.Add(end.n+"Dewclaw"+side.n, low, 0.01*side.x, -0.1, 0.02, 0)
			b.Add(end.n+"Foot"+side.n, low, 0, -0.38, 0.05, 15)
		}
	}
	// The tail curls up over its first four joints and runs straight through its tip.
	tail := b.Add("T1", hips, 0, 0.07, -0.15, -15)
	for i, n := range []string{"T2", "T3", "T4", "T5"} {
		deg := float32(-12)
		if i == 3 {
			deg = 0
		}
		tail = b.Add(n, tail, 0, 0, -0.12, deg)
	}
	b.Add("T5_end", tail, 0, 0, -0.12, 0)
	if err := b.doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return b.doc
}

const dogToWolf = "pelvis=Hips,spine1=SpineLow,spine2=SpineHigh,neck=Neck,head=Head," +
	"fl_upper=FrontThighL,fl_lower=FrontShinL,fl_paw=FrontFootL,fr_upper=FrontThighR,fr_lower=FrontShinR,fr_paw=FrontFootR," +
	"hl_upper=HindThighL,hl_lower=HindShinL,hl_paw=HindFootL,hr_upper=HindThighR,hr_lower=HindShinR,hr_paw=HindFootR," +
	"tail1..tail3=T1..T5"

// retargetPoses retargets the dog's trot onto the wolf through m and returns, per written key, both rigs' model-space joints.
func retargetPoses(t *testing.T, m animcore.RetargetBoneMap, noScale bool) (src, dst *gltf.Document, rep animcore.RetargetReport, srcG, dstG [][]math3d.Transform, an []float32) {
	t.Helper()
	return retargetPosesWith(t, animcore.RetargetOptions{FPS: 10, BoneMap: &m, NoRootScale: noScale})
}

// retargetPosesWith is retargetPoses through the retarget options o.
func retargetPosesWith(t *testing.T, o animcore.RetargetOptions) (src, dst *gltf.Document, rep animcore.RetargetReport, srcG, dstG [][]math3d.Transform, an []float32) {
	t.Helper()
	src, dst = dogRig(t), wolfRig(t)
	anims, rep, err := animbvh.Retarget(src, dst, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(anims) != 1 {
		t.Fatalf("got %d clips", len(anims))
	}
	sr, err := anim3d.NewRigAllSkins(src)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := anim3d.NewRigAllSkins(dst)
	if err != nil {
		t.Fatal(err)
	}
	srp, trp := animclipedit.NewRigPose(sr), animclipedit.NewRigPose(tr)
	frames, err := animbvh.ClipFrames(trp, anims[0])
	if err != nil {
		t.Fatal(err)
	}
	player, err := anim3d.NewPlayer(src)
	if err != nil {
		t.Fatal(err)
	}
	player.SetLoop(false)
	if err := player.Play(0); err != nil {
		t.Fatal(err)
	}
	for k, tm := range anims[0].Times {
		player.Seek(time.Duration(math.Round(float64(tm) * float64(time.Second))))
		local := make([]math3d.Transform, sr.JointCount())
		for i := range local {
			local[i] = player.LocalTransform(i)
		}
		srcG = append(srcG, srp.Globals(local))
		dstG = append(dstG, trp.Globals(frames[k]))
	}
	return src, dst, rep, srcG, dstG, anims[0].Times
}

func nodeIndex(t *testing.T, doc *gltf.Document, name string) int {
	t.Helper()
	for i, n := range doc.Nodes {
		if n.Name == name {
			return i
		}
	}
	t.Fatalf("no node %q", name)
	return -1
}

func dirOf(g []math3d.Transform, from, to int) math3d.Vec3 { return g[to].Pos.Sub(g[from].Pos).Norm() }

// TestRetargetBoneMapQuadruped retargets a quadruped onto a differently proportioned one with renamed bones and other rest poses: every mapped bone points where its source bone points in model space.
func TestRetargetBoneMapQuadruped(t *testing.T) {
	m, err := animcore.ParseRetargetBoneMap(dogToWolf)
	if err != nil {
		t.Fatal(err)
	}
	src, dst, rep, srcG, dstG, _ := retargetPoses(t, m, false)
	if len(rep.Bones) != 17 || len(rep.Chains) != 1 || len(rep.Chains[0].Target) != 5 || len(rep.Dropped) != 0 {
		t.Fatalf("report: %+v", rep)
	}
	for _, pair := range [][4]string{
		{"spine1", "spine2", "SpineLow", "SpineHigh"},
		{"spine2", "neck", "SpineHigh", "Neck"},
		{"neck", "head", "Neck", "Head"},
		{"fl_upper", "fl_lower", "FrontThighL", "FrontShinL"},
		{"fl_lower", "fl_paw", "FrontShinL", "FrontFootL"},
		{"hr_upper", "hr_lower", "HindThighR", "HindShinR"},
		{"hr_lower", "hr_paw", "HindShinR", "HindFootR"},
		{"hl_upper", "hl_lower", "HindThighL", "HindShinL"},
	} {
		sa, sc := nodeIndex(t, src, pair[0]), nodeIndex(t, src, pair[1])
		da, dc := nodeIndex(t, dst, pair[2]), nodeIndex(t, dst, pair[3])
		for k := range srcG {
			if d := dirOf(srcG[k], sa, sc).Dot(dirOf(dstG[k], da, dc)); d < 1-1e-4 {
				t.Fatalf("key %d: %s points %v, %s points %v", k, pair[2], dirOf(dstG[k], da, dc), pair[0], dirOf(srcG[k], sa, sc))
			}
		}
	}
	// The root has no rest correction, so it turns by the source root's model-space turn.
	sp, dp := nodeIndex(t, src, "pelvis"), nodeIndex(t, dst, "Hips")
	for k := range srcG {
		ds := srcG[k][sp].Rot.Mul(srcG[0][sp].Rot.Inverse())
		dd := dstG[k][dp].Rot.Mul(dstG[0][dp].Rot.Inverse())
		if math.Abs(float64(ds.Dot(dd))) < 1-1e-4 {
			t.Fatalf("key %d: hips turn %v, pelvis %v", k, dd, ds)
		}
	}
}

// TestRetargetQuadrupedProfileMaps retargets the dog onto the wolf through NSGo Game quadruped bone maps, as -from-map and -map take them: every mapped bone and the tail's tip point where the source's do.
func TestRetargetQuadrupedProfileMaps(t *testing.T) {
	quad := func(bones map[string]string, tail ...string) *anim3d.BoneMap {
		return &anim3d.BoneMap{Type: "boneMap", Version: 1, Profile: anim3d.ProfileQuadruped, Bones: bones, Chains: map[string][]string{"Tail": tail}}
	}
	dog := quad(map[string]string{"Hips": "pelvis", "Spine": "spine1", "Chest": "spine2", "Neck": "neck", "Head": "head",
		"FrontLeftUpperLeg": "fl_upper", "FrontLeftLowerLeg": "fl_lower", "FrontLeftFoot": "fl_paw", "FrontRightUpperLeg": "fr_upper", "FrontRightLowerLeg": "fr_lower", "FrontRightFoot": "fr_paw",
		"HindLeftUpperLeg": "hl_upper", "HindLeftLowerLeg": "hl_lower", "HindLeftFoot": "hl_paw", "HindRightUpperLeg": "hr_upper", "HindRightLowerLeg": "hr_lower", "HindRightFoot": "hr_paw"}, "tail1", "tail2", "tail3")
	wolf := quad(map[string]string{"Hips": "Hips", "Spine": "SpineLow", "Chest": "SpineHigh", "Neck": "Neck", "Head": "Head",
		"FrontLeftUpperLeg": "FrontThighL", "FrontLeftLowerLeg": "FrontShinL", "FrontLeftFoot": "FrontFootL", "FrontRightUpperLeg": "FrontThighR", "FrontRightLowerLeg": "FrontShinR", "FrontRightFoot": "FrontFootR",
		"HindLeftUpperLeg": "HindThighL", "HindLeftLowerLeg": "HindShinL", "HindLeftFoot": "HindFootL", "HindRightUpperLeg": "HindThighR", "HindRightLowerLeg": "HindShinR", "HindRightFoot": "HindFootR"}, "T1", "T2", "T3", "T4", "T5")
	src, dst, rep, srcG, dstG, _ := retargetPosesWith(t, animcore.RetargetOptions{FPS: 10, SourceMap: dog, TargetMap: wolf})
	if len(rep.Bones) != 17 || len(rep.Chains) != 1 || len(rep.Chains[0].Target) != 5 || len(rep.Dropped) != 0 {
		t.Fatalf("report: %+v", rep)
	}
	for _, pair := range [][4]string{
		{"spine1", "spine2", "SpineLow", "SpineHigh"},
		{"fl_upper", "fl_lower", "FrontThighL", "FrontShinL"},
		{"hr_lower", "hr_paw", "HindShinR", "HindFootR"},
		{"tail3", "tail_end", "T5", "T5_end"},
	} {
		sa, sc := nodeIndex(t, src, pair[0]), nodeIndex(t, src, pair[1])
		da, dc := nodeIndex(t, dst, pair[2]), nodeIndex(t, dst, pair[3])
		for k := range srcG {
			if d := dirOf(srcG[k], sa, sc).Dot(dirOf(dstG[k], da, dc)); d < 1-1e-4 {
				t.Fatalf("key %d: %s points %v, %s points %v", k, pair[2], dirOf(dstG[k], da, dc), pair[0], dirOf(srcG[k], sa, sc))
			}
		}
	}

	// A target map of another profile is refused.
	human := &anim3d.BoneMap{Type: "boneMap", Version: 1, Profile: anim3d.ProfileHumanoid, Bones: map[string]string{"Hips": "Hips"}}
	if _, _, err := animbvh.Retarget(dogRig(t), wolfRig(t), animcore.RetargetOptions{FPS: 10, SourceMap: dog, TargetMap: human}); err == nil || !strings.Contains(err.Error(), "one profile") {
		t.Fatalf("a humanoid target map under a quadruped source map: %v", err)
	}
}

// TestRetargetBoneMapChain spreads a three-bone tail over a five-bone one: the tip points where the source tip points.
func TestRetargetBoneMapChain(t *testing.T) {
	m, err := animcore.ParseRetargetBoneMap(dogToWolf)
	if err != nil {
		t.Fatal(err)
	}
	src, dst, _, srcG, dstG, _ := retargetPoses(t, m, false)
	st, se := nodeIndex(t, src, "tail3"), nodeIndex(t, src, "tail_end")
	dt, de := nodeIndex(t, dst, "T5"), nodeIndex(t, dst, "T5_end")
	turned := false
	for k := range srcG {
		s, d := dirOf(srcG[k], st, se), dirOf(dstG[k], dt, de)
		if s.Dot(d) < 1-1e-4 {
			t.Fatalf("key %d: tail tip points %v, source tip %v", k, d, s)
		}
		turned = turned || s.Dot(dirOf(srcG[0], st, se)) < 0.95
	}
	if !turned {
		t.Fatal("the source tail never swings, so the test checks nothing")
	}
}

// TestRetargetBoneMapRestAndRoot checks unmapped target bones get no channel, the root travels by the rest-height ratio or, with NoRootScale, as far as the source's, and the result is deterministic.
func TestRetargetBoneMapRestAndRoot(t *testing.T) {
	m, err := animcore.ParseRetargetBoneMap(dogToWolf)
	if err != nil {
		t.Fatal(err)
	}
	src, dst := dogRig(t), wolfRig(t)
	a, rep, err := animbvh.Retarget(src, dst, animcore.RetargetOptions{FPS: 10, BoneMap: &m})
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := animbvh.Retarget(dogRig(t), wolfRig(t), animcore.RetargetOptions{FPS: 10, BoneMap: &m})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two runs differ")
	}
	for _, ch := range a[0].Channels {
		name := dst.Nodes[ch.Node].Name
		if strings.Contains(name, "Ear") || strings.Contains(name, "Dewclaw") || name == "T5_end" {
			t.Errorf("unmapped bone %s has a %s channel", name, ch.Path)
		}
		if ch.Path == "translation" && name != "Hips" {
			t.Errorf("%s travels", name)
		}
	}
	if math.Abs(rep.HipScale-1.5) > 1e-4 {
		t.Fatalf("hip scale %g, want 1.5", rep.HipScale)
	}
	sp, dp := nodeIndex(t, src, "pelvis"), nodeIndex(t, dst, "Hips")
	for _, tc := range []struct {
		noScale bool
		scale   float32
	}{{false, 1.5}, {true, 1}} {
		_, _, rep, srcG, dstG, _ := retargetPoses(t, m, tc.noScale)
		if math.Abs(rep.HipScale-float64(tc.scale)) > 1e-4 {
			t.Fatalf("noScale %v: hip scale %g", tc.noScale, rep.HipScale)
		}
		for k := range srcG {
			want := dstG[0][dp].Pos.Add(srcG[k][sp].Pos.Sub(srcG[0][sp].Pos).Scale(tc.scale))
			if got := dstG[k][dp].Pos; got.Sub(want).Len() > 1e-4 {
				t.Fatalf("noScale %v key %d: hips at %v, want %v", tc.noScale, k, got, want)
			}
		}
	}
}

func TestRetargetBoneMapParse(t *testing.T) {
	inline, err := animcore.ParseRetargetBoneMap(" pelvis = Hips , tail1..tail3=T1..T5,")
	if err != nil {
		t.Fatal(err)
	}
	want := animcore.RetargetBoneMap{Bones: map[string]string{"pelvis": "Hips"}, Chains: []animcore.RetargetChainPair{{Source: [2]string{"tail1", "tail3"}, Target: [2]string{"T1", "T5"}}}}
	if !reflect.DeepEqual(inline, want) {
		t.Fatalf("inline: %+v", inline)
	}
	for _, data := range []string{
		"pelvis: Hips\ntail1..tail3: T1..T5\n",
		`{"sourceConvention": "mixamo", "boneMap": {"pelvis": "Hips", "tail1..tail3": "T1..T5"}, "matchedCount": 2}`,
	} {
		got, err := animcore.DecodeRetargetBoneMap([]byte(data))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %+v %v", data, got, err)
		}
	}
	for _, spec := range []string{"pelvis", "tail1..tail3=T1", "a=b,a=c", "=Hips", ","} {
		if _, err := animcore.ParseRetargetBoneMap(spec); err == nil {
			t.Errorf("%q parsed", spec)
		}
	}
	src, dst := dogRig(t), wolfRig(t)
	for spec, msg := range map[string]string{
		"pelvis=Nope":                   `target model has no bone "Nope"`,
		"nope=Hips":                     `source model has no bone "nope"`,
		"pelvis=Hips,neck=Hips":         `target bone "Hips" is driven by both`,
		"tail3..tail1=T1..T5":           "source model has no chain",
		"pelvis=T2,tail1..tail3=T1..T5": `target bone "T2" is driven by both`,
	} {
		m, err := animcore.ParseRetargetBoneMap(spec)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := animbvh.Retarget(src, dst, animcore.RetargetOptions{FPS: 10, BoneMap: &m}); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: %v, want %q", spec, err, msg)
		}
	}
	// A tail alone carries no root motion.
	m, _ := animcore.ParseRetargetBoneMap("tail1..tail3=T1..T5")
	anims, rep, err := animbvh.Retarget(src, dst, animcore.RetargetOptions{FPS: 10, BoneMap: &m})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Dropped) == 0 || len(anims[0].Channels) != 5 {
		t.Fatalf("tail only: %d channels, dropped %v", len(anims[0].Channels), rep.Dropped)
	}
}
