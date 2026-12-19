package animconstraints

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// liveLinkDoc is a head turned off the model axes at rest, a left eye under it and a face mesh with four morph targets, the last resting at 0.3.
func liveLinkDoc(t *testing.T) *gltf.Document {
	t.Helper()
	node := func(name string, pos math3d.Vec3, rot math3d.Quat, children ...int) gltf.Node {
		return gltf.Node{Name: name, Parent: -1, Translation: pos, Rotation: rot, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Mesh: -1, Skin: -1, Camera: -1, Light: -1, Children: children}
	}
	nodes := []gltf.Node{
		node("Hips", math3d.Vec3{Y: 1}, animcore.RotY(0.3), 1),
		node("Head", math3d.Vec3{Y: 0.6}, animcore.RotZ(0.7), 2, 3),
		node("LeftEye", math3d.Vec3{X: 0.03, Y: 0.05, Z: 0.08}, animcore.RotX(-0.4)),
		node("Face", math3d.Vec3{}, math3d.QuatIdentity()),
	}
	nodes[1].Parent, nodes[2].Parent, nodes[3].Parent = 0, 1, 1
	nodes[3].Mesh = 0
	names, err := json.Marshal(map[string]any{"targetNames": []string{"eyeBlinkLeft", "JawOpen", "Smile_L", "Other"}})
	if err != nil {
		t.Fatal(err)
	}
	return &gltf.Document{
		Nodes:  nodes,
		Meshes: []gltf.Mesh{{Name: "Face", Weights: []float32{0, 0, 0, 0.3}, Extras: names, Primitives: []gltf.Primitive{{Targets: make([]gltf.MorphTarget, 4)}}}},
		Skins:  []gltf.Skin{{Name: "Body", Joints: []int{0, 1, 2}, Skeleton: -1}},
	}
}

func liveLinkTake(t *testing.T) *animbvh.LiveLinkTake {
	t.Helper()
	data, err := os.ReadFile("testdata/face.livelink.csv")
	if err != nil {
		t.Fatal(err)
	}
	take, err := animbvh.ParseLiveLinkCSV(data, 60)
	if err != nil {
		t.Fatal(err)
	}
	return take
}

func TestParseLiveLinkCSV(t *testing.T) {
	take := liveLinkTake(t)
	if want := []float64{0, 0.1, 0.2, 0.3}; len(take.Times) != len(want) {
		t.Fatalf("times %v, want %v with the repeated row dropped", take.Times, want)
	} else {
		for i := range want {
			if math.Abs(take.Times[i]-want[i]) > 1e-9 {
				t.Fatalf("times %v, want %v", take.Times, want)
			}
		}
	}
	if want := []string{"EyeBlinkLeft", "JawOpen", "MouthSmileLeft", "TongueOut", "HeadYaw", "HeadPitch", "HeadRoll", "LeftEyeYaw", "LeftEyePitch", "RightEyeYaw"}; !slices.Equal(take.Columns, want) {
		t.Fatalf("columns %v", take.Columns)
	}
	if got := take.Values[0]; !slices.Equal(got, []float64{0, 1, 0, 0}) {
		t.Fatalf("EyeBlinkLeft %v keeps the first of the repeated rows", got)
	}
	for _, tc := range []struct {
		tc   string
		fps  float64
		want float64
	}{
		{"01:02:03:15.5", 30, 3723 + 15.5/30},
		{"00:00:01;29", 30, 1 + 29.0/30},
		{"00:00:00:59.999", 60, 59.999 / 60},
	} {
		got, err := animbvh.ParseTimecode(tc.tc, tc.fps)
		if err != nil || math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("%s at %v fps: %v %v, want %v", tc.tc, tc.fps, got, err, tc.want)
		}
	}
	for _, bad := range []string{"00:00:01", "00:61:00:00", "00:00:00:60", "00:00:00.5:00"} {
		if _, err := animbvh.ParseTimecode(bad, 60); err == nil {
			t.Fatalf("%s parsed", bad)
		}
	}
	for _, csv := range []string{
		"JawOpen\n0\n",
		"Timecode,JawOpen\n00:00:00:01,0\n00:00:00:00,1\n",
		"Timecode,JawOpen\n00:00:00:00,nan\n",
		"Timecode,BlendShapeCount\n00:00:00:00,52\n",
	} {
		if _, err := animbvh.ParseLiveLinkCSV([]byte(csv), 60); err == nil {
			t.Fatalf("%q parsed", csv)
		}
	}
	// Midnight wraps forward rather than running backwards.
	take, err := animbvh.ParseLiveLinkCSV([]byte("Timecode,JawOpen\n23:59:59:59,0\n00:00:00:00,1\n"), 60)
	if err != nil || math.Abs(take.Times[1]-1.0/60) > 1e-9 {
		t.Fatalf("midnight: %v %v", take, err)
	}
}

// liveLinkWeights returns the face node's weights channel as one series per target.
func liveLinkWeights(t *testing.T, an scenecore4.GLBNodeAnimation) [4][]float32 {
	t.Helper()
	ch, ok := findChannel(an, 3, "weights")
	if !ok || len(ch.Values) != 4*len(an.Times) {
		t.Fatalf("face weights channel missing or short: %+v", an.Channels)
	}
	var w [4][]float32
	for k := range an.Times {
		for i := range w {
			w[i] = append(w[i], ch.Values[4*k+i])
		}
	}
	return w
}

func nearKeys(a, b []float32, tol float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > tol {
			return false
		}
	}
	return true
}

func TestLiveLinkClipShapesAndResampling(t *testing.T) {
	doc, take := liveLinkDoc(t), liveLinkTake(t)
	o := animbvh.LiveLinkOptions{FPS: 20, ShapeMap: map[string]string{"MouthSmileLeft": "Smile_L"}}
	an, rep, err := animbvh.LiveLinkClip(doc, take, o)
	if err != nil {
		t.Fatal(err)
	}
	if want := []float32{0, 0.05, 0.1, 0.15, 0.2, 0.25, 0.3}; !nearKeys(an.Times, want, 1e-6) {
		t.Fatalf("times %v", an.Times)
	}
	if rep.Rows != 4 || rep.Keys != 7 || rep.Duration != 0.3 {
		t.Fatalf("report %+v", rep)
	}
	if want := map[string]string{"EyeBlinkLeft": "eyeBlinkLeft", "JawOpen": "JawOpen", "MouthSmileLeft": "Smile_L"}; !reflect.DeepEqual(rep.Shapes, want) {
		t.Fatalf("shapes %v", rep.Shapes)
	}
	if !slices.Equal(rep.Unmatched, []string{"TongueOut"}) {
		t.Fatalf("unmatched %v", rep.Unmatched)
	}
	if want := map[string]string{"Head": "Head", "LeftEye": "LeftEye"}; !reflect.DeepEqual(rep.Bones, want) || !slices.Equal(rep.MissingBones, []string{"RightEye"}) {
		t.Fatalf("bones %v, missing %v", rep.Bones, rep.MissingBones)
	}
	w := liveLinkWeights(t, an)
	for i, want := range [][]float32{
		{0, 0.5, 1, 0.5, 0, 0, 0},
		{0, 0.2, 0.4, 0.6, 0.8, 0.8, 0.8},
		{0.2, 0.2, 0.2, 0.4, 0.6, 0.6, 0.6},
		{0.3, 0.3, 0.3, 0.3, 0.3, 0.3, 0.3},
	} {
		if !nearKeys(w[i], want, 1e-6) {
			t.Fatalf("target %d: %v, want %v", i, w[i], want)
		}
	}

	// A mapped column matches its target exactly, so a name the mesh lacks is reported, not guessed.
	o.ShapeMap = map[string]string{"MouthSmileLeft": "smile_l", "JawOpen": "Smile_L"}
	_, rep, err = animbvh.LiveLinkClip(doc, take, o)
	if err != nil || !slices.Equal(rep.Unmatched, []string{"MouthSmileLeft", "TongueOut"}) || rep.Shapes["JawOpen"] != "Smile_L" {
		t.Fatalf("mapped: %v %+v", err, rep)
	}

	// -trim keeps 0.1 to 0.2 s of the take, from its own zero.
	an, rep, err = animbvh.LiveLinkClip(doc, take, animbvh.LiveLinkOptions{FPS: 20, Start: 0.1, End: 0.2})
	if err != nil || rep.Keys != 3 {
		t.Fatalf("trim: %v %+v", err, rep)
	}
	if w := liveLinkWeights(t, an); !nearKeys(w[0], []float32{1, 0.5, 0}, 1e-6) || !nearKeys(w[1], []float32{0.4, 0.6, 0.8}, 1e-6) {
		t.Fatalf("trim weights %v", w)
	}
	if _, _, err := animbvh.LiveLinkClip(doc, take, animbvh.LiveLinkOptions{FPS: 20, Start: 0.3}); err == nil {
		t.Fatal("empty range accepted")
	}
}

func TestLiveLinkClipSmoothing(t *testing.T) {
	doc, take := liveLinkDoc(t), liveLinkTake(t)
	an, rep, err := animbvh.LiveLinkClip(doc, take, animbvh.LiveLinkOptions{FPS: 20, Smooth: 1, SmoothWindow: 2})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Smooth != 1 || rep.SmoothWindow != 3 {
		t.Fatalf("smoothing reported %d x %d", rep.Smooth, rep.SmoothWindow)
	}
	blink := liveLinkWeights(t, an)[0]
	if blink[0] != 0 || blink[6] != 0 {
		t.Fatalf("smoothing moved the ends: %v", blink)
	}
	if !(blink[2] < 1 && blink[2] > 0.5 && blink[4] > 0) {
		t.Fatalf("blink peak not spread: %v", blink)
	}
}

// liveLinkTurn is the model-space rotation the clip adds to joint j at key k: its model-space rotation then, after its rest one's inverse.
func liveLinkTurn(t *testing.T, doc *gltf.Document, an scenecore4.GLBNodeAnimation, j, k int) math3d.Quat {
	t.Helper()
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	rp := animclipedit.NewRigPose(rig)
	ch, ok := findChannel(an, j, "rotation")
	if !ok {
		t.Fatalf("joint %d has no rotation channel", j)
	}
	local := make([]math3d.Transform, len(rp.RestLocal))
	copy(local, rp.RestLocal)
	if hc, ok := findChannel(an, 1, "rotation"); ok && j != 1 {
		local[1].Rot = animbvh.ReadQuat(hc.Values, k)
	}
	local[j].Rot = animbvh.ReadQuat(ch.Values, k)
	g := rp.Globals(local)
	return g[j].Rot.Mul(rp.RestG[j].Rot.Inverse()).Norm()
}

func TestLiveLinkClipHeadAndEyeAxes(t *testing.T) {
	doc, take := liveLinkDoc(t), liveLinkTake(t)
	an, _, err := animbvh.LiveLinkClip(doc, take, animbvh.LiveLinkOptions{FPS: 10})
	if err != nil {
		t.Fatal(err)
	}
	fwd, left := math3d.Vec3{Z: 1}, math3d.Vec3{X: 1}
	// Key 1 (0.1 s): yaw 0.2 turns the face toward the character's left (+X) about the up axis.
	if f := liveLinkTurn(t, doc, an, 1, 1).RotateVec3(fwd); math.Abs(float64(f.X)-math.Sin(0.2)) > 1e-5 || math.Abs(float64(f.Y)) > 1e-5 {
		t.Fatalf("yaw turned forward to %v", f)
	}
	// Key 2 (0.2 s): pitch 0.3 after yaw 0.2 looks down.
	if f := liveLinkTurn(t, doc, an, 1, 2).RotateVec3(fwd); math.Abs(float64(f.Y)+math.Sin(0.3)) > 1e-5 || f.X <= 0 {
		t.Fatalf("pitch turned forward to %v", f)
	}
	// Key 3 (0.3 s): roll 0.4 lifts the character's left side, tilting toward the right shoulder, about the forward axis.
	if l := liveLinkTurn(t, doc, an, 1, 3).RotateVec3(left); math.Abs(float64(l.Y)-math.Sin(0.4)) > 1e-5 || math.Abs(float64(l.Z)) > 1e-5 {
		t.Fatalf("roll turned left to %v", l)
	}
	// The eye turns within the head, in the head's turned frame: pitch 0.1 at 0.1 s, yaw 0.25 at 0.3 s.
	eye := func(k int) math3d.Quat {
		return liveLinkTurn(t, doc, an, 1, k).Inverse().Mul(liveLinkTurn(t, doc, an, 2, k))
	}
	if a := quatAngleDeg(eye(1), animcore.RotX(0.1)); a > 1e-3 {
		t.Fatalf("eye pitch off by %g deg", a)
	}
	if a := quatAngleDeg(eye(3), animcore.RotY(0.25)); a > 1e-3 {
		t.Fatalf("eye yaw off by %g deg", a)
	}
	// At rest the clip holds the rest pose.
	if a := quatAngleDeg(liveLinkTurn(t, doc, an, 1, 0), math3d.QuatIdentity()); a > 1e-3 {
		t.Fatalf("first key turned the head %g deg", a)
	}
}

func TestLiveLinkClipDeterministic(t *testing.T) {
	doc := liveLinkDoc(t)
	o := animbvh.LiveLinkOptions{FPS: 30, Smooth: 2, ShapeMap: map[string]string{"MouthSmileLeft": "Smile_L"}}
	a, ra, err := animbvh.LiveLinkClip(doc, liveLinkTake(t), o)
	if err != nil {
		t.Fatal(err)
	}
	b, rb, err := animbvh.LiveLinkClip(doc, liveLinkTake(t), o)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(ra, rb) {
		t.Fatal("two runs differ")
	}
	// Nothing to drive is an error rather than an empty clip.
	bare := &animbvh.LiveLinkTake{Times: []float64{0, 1}, Columns: []string{"TongueOut"}, Values: [][]float64{{0, 1}}}
	if _, _, err := animbvh.LiveLinkClip(doc, bare, o); err == nil {
		t.Fatal("a take matching nothing made a clip")
	}
}
