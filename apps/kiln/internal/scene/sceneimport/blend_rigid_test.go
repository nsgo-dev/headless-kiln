package sceneimport

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// rigidWant reads the world matrix Blender gave each body of testdata/rigid_b52.blend at each frame, by frame and object.
func rigidWant(t *testing.T) map[string]map[string]polymesh.Mat4 {
	t.Helper()
	js, err := os.ReadFile(simFixtures + "/rigid_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows map[string]map[string][16]float64
	if err := json.Unmarshal(js, &rows); err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]polymesh.Mat4{}
	for f, obs := range rows {
		want[f] = map[string]polymesh.Mat4{}
		for o, r := range obs {
			var m polymesh.Mat4
			for i := range 16 {
				m[4*(i%4)+i/4] = r[i]
			}
			want[f][o] = m
		}
	}
	return want
}

func nearMat(t *testing.T, what string, got, want polymesh.Mat4) {
	t.Helper()
	for i := range 16 {
		if math.Abs(got[i]-want[i]) > 1e-4 {
			t.Fatalf("%s: %v, Blender %v", what, got, want)
		}
	}
}

// TestBlendRigidBaked places the bodies of a baked rigid body pile where Blender shows them at the file's frame, 12, and keys them at every cached frame of the simulation clip, which plays with the timeline; the scene gives them no physics.
func TestBlendRigidBaked(t *testing.T) {
	want := rigidWant(t)
	data, err := os.ReadFile(simFixtures + "/rigid_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(simFixtures), ".", BlendOptions{Pose: PoseCurrent, FileName: "rigid_b52.blend"})
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]*ixNode{}
	for o, n := range bi.nodes {
		nodes[o.Name] = n
	}
	for name, m := range want["12"] {
		nearMat(t, name+" at frame 12", nodes[name].m, m)
	}
	if !slices.ContainsFunc(rep.ActiveClips, func(a ActiveClip) bool { return a.Name == simClipName }) {
		t.Fatalf("active clips %+v", rep.ActiveClips)
	}
	i := slices.IndexFunc(bi.ix.clips, func(c ixClip) bool { return c.name == simClipName })
	c := bi.ix.clips[i]
	if len(c.times) != 16 || len(c.channels) != 4 {
		t.Fatalf("clip times %v, %d channels", c.times, len(c.channels))
	}
	// The clip keys frames 1 to 16, one a key.
	for _, ch := range c.channels {
		for _, f := range []int{1, 5, 12, 16} {
			nearMat(t, fmt.Sprintf("%s keyed at frame %d", ch.node.name, f), ch.matrices[f-1], want[strconv.Itoa(f)][ch.node.name])
		}
	}
	if !slices.ContainsFunc(rep.Stage.Dropped, func(d Drop) bool { return d.Kind == "rigid_body" && strings.Contains(d.Detail, "baked") }) || rep.Stage.Split() {
		t.Fatalf("stage %+v", rep.Stage.Dropped)
	}
}

// TestBlendRigidBlowUp converts a file whose baked cache, held in the file, holds its bodies as not a number from frame 88, where Bullet's solver failed: the simulation clip keys the bodies where Blender shows them up to frame 87 and holds that pose from there, and the blow-up is reported.
func TestBlendRigidBlowUp(t *testing.T) {
	data, err := os.ReadFile(simFixtures + "/blowup_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(simFixtures + "/blowup_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var fix struct {
		Frames map[string]map[string][16]float64
	}
	if err := json.Unmarshal(js, &fix); err != nil {
		t.Fatal(err)
	}
	opts := BlendOptions{Pose: PoseCurrent, FileName: "blowup_b52.blend"}
	if _, _, err := ConvertBlend(data, os.DirFS(simFixtures), ".", opts); err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(simFixtures), ".", opts)
	if err != nil {
		t.Fatal(err)
	}
	c := bi.ix.clips[slices.IndexFunc(bi.ix.clips, func(c ixClip) bool { return c.name == simClipName })]
	if len(c.times) != 100 || len(c.channels) != 2 {
		t.Fatalf("clip times %d, %d channels", len(c.times), len(c.channels))
	}
	for _, ch := range c.channels {
		at := func(f int) polymesh.Mat4 {
			var m polymesh.Mat4
			for i, v := range fix.Frames[strconv.Itoa(f)][ch.node.name] {
				m[4*(i%4)+i/4] = v
			}
			return m
		}
		for _, f := range []int{1, 5, 12, 40, 87} {
			nearMat(t, fmt.Sprintf("%s keyed at frame %d", ch.node.name, f), ch.matrices[f-1], at(f))
		}
		for _, f := range []int{88, 100} {
			nearMat(t, fmt.Sprintf("%s keyed at frame %d", ch.node.name, f), ch.matrices[f-1], at(87))
		}
		if !slices.ContainsFunc(rep.Dropped, func(d Drop) bool {
			return d.Kind == "rigid_body" && d.Target == ch.node.name && strings.Contains(d.Detail, "not a number from frame 88")
		}) {
			t.Errorf("no blow-up report for %s in %+v", ch.node.name, rep.Dropped)
		}
	}
	// A body turned by its cached rotation and scaled as its object is keeps its transform whole.
	if i := slices.IndexFunc(rep.Dropped, func(d Drop) bool { return d.Kind == "shear" }); i >= 0 {
		t.Errorf("reported %+v", rep.Dropped[i])
	}
}

// TestBlendRigidStage opens the bodies and constraints of an unbaked rigid body world in NSGo Game: every body at the model's roots, each shape and constraint kind mapped, with what they approximate reported.
func TestBlendRigidStage(t *testing.T) {
	data, err := os.ReadFile(simFixtures + "/joints_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := ConvertBlend(data, os.DirFS(simFixtures), ".", BlendOptions{FileName: "joints_b52.blend"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.glb"), glb, 0o644); err != nil {
		t.Fatal(err)
	}
	if !rep.Stage.Split() {
		t.Fatal("the rigid bodies do not split the model")
	}
	objs := rep.Stage.ModelObjects("m.glb", 1, [3]float64{}, map[string]bool{})
	raw, err := sceneformat.Encode(&sceneformat.SceneDoc{Version: 4, Name: "joints", Physics3D: rep.Stage.Physics3D(1), Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objs}}})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
	if err != nil {
		t.Fatal(err)
	}
	ph, err := scenemodel.BuildPhysics(built, nil, nil)
	if err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	kinds := map[string]string{}
	for id, b := range ph.Bodies {
		kinds[id] = map[bool]string{true: "kinematic", false: map[bool]string{true: "static", false: "dynamic"}[b.Static]}[b.Kinematic]
	}
	wantBodies := []string{"Ground", "Box", "Sphere", "Capsule", "Cylinder", "Cone", "ConvexHull", "Mesh", "Compound", "Pusher"}
	for _, id := range wantBodies {
		if _, ok := kinds[id]; !ok {
			t.Errorf("no body %s in %v", id, kinds)
		}
	}
	// The passive ground is static, and the Mesh body's mesh shape a static triangle mesh.
	if len(ph.Bodies) != len(wantBodies) || kinds["Ground"] != "static" {
		t.Errorf("bodies %v, triangle meshes %v", kinds, ph.TriMeshes)
	}
	if kinds["Pusher"] != "kinematic" || kinds["Cone"] != "dynamic" {
		t.Errorf("kinds %v", kinds)
	}
	if b := ph.Bodies["Cone"]; math.Abs(float64(b.Mass)-5) > 1e-4 {
		t.Errorf("cone mass %v", b.Mass)
	}
	// The dynamic Mesh body collides as its triangles, as Bullet's mesh shape does.
	if b := ph.Bodies["Mesh"]; kinds["Mesh"] != "dynamic" || b.Shape.Kind != physics3d.ShapeTriMesh {
		t.Errorf("Mesh body %s with shape kind %v, want a dynamic triangle mesh", kinds["Mesh"], b.Shape.Kind)
	}
	// The scene falls with the rigid body world's gravity, in the GLB's frame, and at half a metre a Blender unit with half of it.
	_, _, _, bi, err := readBlend(data, os.DirFS(simFixtures), ".", BlendOptions{FileName: "joints_b52.blend"})
	if err != nil {
		t.Fatal(err)
	}
	bg := bi.rigid.Gravity
	want := [3]float64{bg[0], bg[2], -bg[1]}
	g := ph.World.Gravity
	if math.Abs(float64(g.X)-want[0])+math.Abs(float64(g.Y)-want[1])+math.Abs(float64(g.Z)-want[2]) > 1e-4 || want == [3]float64{} {
		t.Errorf("world gravity %v, Blender's %v in the GLB's frame", g, want)
	}
	if h := *rep.Stage.Physics3D(0.5).Gravity; math.Abs(float64(h[1])-want[1]/2) > 1e-4 {
		t.Errorf("gravity at half scale %v, want %v", h, want[1]/2)
	}
	joints := map[string]string{}
	for id, j := range ph.Joints {
		joints[id] = strings.TrimPrefix(fmt.Sprintf("%T", j), "*physics3d.")
	}
	wantJoints := map[string]string{"JointFixed": "FixedJoint", "JointPoint": "BallJoint", "JointHinge": "HingeJoint", "JointSlider": "SliderJoint", "JointPiston": "SixDOFJoint", "JointGeneric": "SixDOFJoint", "JointGenericSpring": "SixDOFJoint", "JointMotor": "SixDOFJoint"}
	for id, kind := range wantJoints {
		if joints[id] != kind {
			t.Errorf("joint %s is %q, want %s", id, joints[id], kind)
		}
	}
	if len(joints) != len(wantJoints) {
		t.Errorf("joints %v", joints)
	}
	for _, want := range []string{"collision margin", "collision collections", "mesh is flat", "breaks on an impulse", "springs pull", "motor's most impulse", "Bullet"} {
		if !slices.ContainsFunc(rep.Stage.Dropped, func(d Drop) bool { return strings.Contains(d.Detail, want) }) {
			t.Errorf("no report of %q in %+v", want, rep.Stage.Dropped)
		}
	}
}
