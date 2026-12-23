package clitests10

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// faceRigPoses are the four poses of writeFaceRig's clip "face": the marker at each key time and the joint rotations (Euler XYZ degrees) it holds there.
var faceRigPoses = []struct {
	marker string
	time   float32
	rot    map[string][3]float32
}{
	{"jaw_open", 1, map[string][3]float32{"Jaw": {20, 0, 0}}},
	{"mouthSmile_L", 2, map[string][3]float32{"LipL": {0, 0, 15}}},
	{"mouthSmile_R", 3, map[string][3]float32{"LipR": {0, 0, -15}}},
	{"pucker", 4, map[string][3]float32{"LipL": {0, 10, 0}, "LipR": {0, -10, 0}}},
}

func faceRigQuat(deg [3]float32) math3d.Quat {
	const r = math.Pi / 180
	return math3d.QuatFromEulerXYZ(deg[0]*r, deg[1]*r, deg[2]*r)
}

// writeFaceRig writes a head on a body: Spine and Head carry the body, and three face joints under Head, Jaw, LipL and LipR, carry the mouth. Vertex 7 sits on LipR's pivot, so no pose moves it although only LipR holds it. Clip "face" holds a pose at each marker of faceRigPoses; clip "frames", without markers, rests at 0 and opens the jaw at 1.
func writeFaceRig(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	spine := scene3d.NewNode("Spine")
	head := scene3d.NewNode("Head")
	head.SetPosition(math3d.Vec3{Y: 1})
	jaw := scene3d.NewNode("Jaw")
	jaw.SetPosition(math3d.Vec3{Z: 0.05})
	lipL := scene3d.NewNode("LipL")
	lipL.SetPosition(math3d.Vec3{X: 0.03, Y: -0.02, Z: 0.08})
	lipR := scene3d.NewNode("LipR")
	lipR.SetPosition(math3d.Vec3{X: -0.03, Y: -0.02, Z: 0.08})
	_ = root.AddChild(spine)
	_ = spine.AddChild(head)
	_ = head.AddChild(jaw)
	_ = head.AddChild(lipL)
	_ = head.AddChild(lipR)
	meshNode := scene3d.NewNode("face")
	_ = root.AddChild(meshNode)
	joints := []*scene3d.Node{spine, head, jaw, lipL, lipR}
	var ibm []math3d.Mat4
	for _, j := range joints {
		inv, _ := j.WorldMatrix().Inverse()
		ibm = append(ibm, inv)
	}
	skin := &scenemodel.Skin{Joints: joints, InverseBind: ibm}
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{Y: 0.5}, {Y: 0.95}, {Y: 1.15, Z: 0.08}, {Y: 0.95, Z: 0.1},
			{X: 0.02, Y: 0.97, Z: 0.09}, {X: 0.04, Y: 0.98, Z: 0.1}, {X: -0.04, Y: 0.98, Z: 0.1}, {X: -0.03, Y: 0.98, Z: 0.08},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Y: -1}, {Z: 1}, {X: 1}, {X: -1}, {Z: 1}},
		Indices: []uint32{0, 1, 2, 3, 4, 5, 5, 6, 7, 2, 3, 6},
	}
	d := &scenemodel.Drawable{Node: meshNode, Object: "face", Skin: skin, Parts: []scenemodel.Part{{
		Mesh: m, MeshID: 1, MaterialID: 1,
		Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		Skin: &scenemodel.PartSkin{
			Joints:  [][4]uint16{{0}, {0, 1}, {1}, {2}, {1, 2}, {3}, {4}, {4}},
			Weights: []math3d.Vec4{{X: 1}, {X: 0.5, Y: 0.5}, {X: 1}, {X: 1}, {X: 0.5, Y: 0.5}, {X: 1}, {X: 1}, {X: 1}},
		},
	}}}
	b := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"face": meshNode},
		Drawables: []*scenemodel.Drawable{d}, Meshes: 1, Materials: 1,
	}
	face := scenemodel.GLBAnimation{Name: "face", Times: []float32{0, 1, 2, 3, 4}}
	for _, j := range []*scene3d.Node{jaw, lipL, lipR} {
		ch := scenemodel.GLBChannel{Node: j, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity()}}
		for _, p := range faceRigPoses {
			q := math3d.QuatIdentity()
			if deg, ok := p.rot[j.Name]; ok {
				q = faceRigQuat(deg)
			}
			ch.Rotations = append(ch.Rotations, q)
		}
		face.Channels = append(face.Channels, ch)
	}
	for _, p := range faceRigPoses {
		face.Events = append(face.Events, anim3d.ClipEvent{Time: p.time, Name: p.marker})
	}
	frames := scenemodel.GLBAnimation{Name: "frames", Times: []float32{0, 1}, Channels: []scenemodel.GLBChannel{
		{Node: jaw, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity(), faceRigQuat([3]float32{20, 0, 0})}},
	}}
	data, _, err := sceneexportglb.ExportGLB(b, []scenemodel.GLBAnimation{face, frames})
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestShapeFromPosesMatchesSingleBakes(t *testing.T) {
	dir := t.TempDir()
	rig := filepath.Join(dir, "face.glb")
	writeFaceRig(t, rig)
	mapFile := filepath.Join(dir, "map.yaml")
	clitest2.WriteFile(t, mapFile, "mouthPucker: pucker\n")

	out := filepath.Join(dir, "out.glb")
	res := clitest4.RunShape(t, "from-poses", "-poses", "face", "-map", mapFile, "-o", out, rig)
	fp := res.FromPoses
	wantNames := []string{"jawOpen", "mouthPucker", "mouthSmileLeft", "mouthSmileRight"}
	var names, poses []string
	for _, s := range fp.Shapes {
		names, poses = append(names, s.Name), append(poses, s.Pose)
	}
	if !slices.Equal(names, wantNames) || !slices.Equal(poses, []string{"jaw_open", "pucker", "mouthSmile_L", "mouthSmile_R"}) {
		t.Fatalf("shapes %v from poses %v", names, poses)
	}
	if got := clitest3.SdefLoadParts(t, out)[0].MorphTargetNames(); !slices.Equal(got, wantNames) {
		t.Fatalf("morph targets %v, want %v in set order", got, wantNames)
	}
	if len(fp.Missing) != 48 || slices.ContainsFunc(fp.Missing, func(m string) bool { return slices.Contains(wantNames, m) }) || len(fp.Unused) != 0 {
		t.Fatalf("missing %v unused %v", fp.Missing, fp.Unused)
	}
	if !slices.ContainsFunc(res.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeShapeSetMissing && d.Severity == diag.Warning }) {
		t.Fatalf("diagnostics %+v, want a shape-set-missing warning", res.Diagnostics)
	}

	// Each target is exactly what shape from-pose bakes for that moment of the clip.
	batch := clitest3.SdefLoadParts(t, out)[0]
	for _, p := range faceRigPoses {
		single := filepath.Join(dir, p.marker+".glb")
		clitest4.RunShape(t, "from-pose", "-clip", "face", "-time", strconv.FormatFloat(float64(p.time), 'g', -1, 32), "-name", "x", "-o", single, rig)
		want := clitest3.MorphByName(t, clitest3.SdefLoadParts(t, single)[0], "x")
		name := wantNames[slices.Index(poses, p.marker)]
		got := clitest3.MorphByName(t, batch, name)
		if !slices.Equal(got.Positions, want.Positions) || !slices.Equal(got.Normals, want.Normals) {
			t.Fatalf("%s differs from shape from-pose at %g s:\n%v\n%v", name, p.time, got.Positions, want.Positions)
		}
	}

	// Without the map, pucker names no member and mouthPucker is missing.
	res = clitest4.RunShape(t, "from-poses", "-poses", "face", "-o", filepath.Join(dir, "nomap.glb"), rig)
	if !slices.Equal(res.FromPoses.Unused, []string{"pucker"}) || !slices.Contains(res.FromPoses.Missing, "mouthPucker") || len(res.FromPoses.Shapes) != 3 {
		t.Fatalf("without -map: %+v", res.FromPoses)
	}

	// -strict fails on the missing members and writes nothing.
	strictOut := filepath.Join(dir, "strict.glb")
	code, stdout, _ := clitest1.RunCapture(t, "shape", "from-poses", "-poses", "face", "-map", mapFile, "-strict", "-o", strictOut, rig, "-json")
	if code != clicore.ExitFailed || !strings.Contains(stdout, "shape-set-missing") {
		t.Fatalf("-strict exit %d, stdout %s", code, stdout)
	}
	if _, err := os.Stat(strictOut); err == nil {
		t.Fatal("-strict wrote the output")
	}

	// The same poses as a pose library give the same shapes.
	lib := filepath.Join(dir, "poses")
	if err := os.Mkdir(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range faceRigPoses {
		pa := &scenelod.PoseAsset{Bones: map[string]scenelod.BonePose{}}
		for bone, deg := range p.rot {
			q := faceRigQuat(deg)
			pa.Bones[bone] = scenelod.BonePose{Quaternion: &[4]float64{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}}
		}
		data, err := scenelod.MarshalPoseYAML(pa)
		if err != nil {
			t.Fatal(err)
		}
		clitest2.WriteFile(t, filepath.Join(lib, p.marker+sceneface.PoseFileSuffix), string(data))
	}
	libOut := filepath.Join(dir, "lib.glb")
	clitest4.RunShape(t, "from-poses", "-poses", lib, "-map", mapFile, "-o", libOut, rig)
	fromLib := clitest3.SdefLoadParts(t, libOut)[0]
	for _, name := range wantNames {
		a, b := clitest3.MorphByName(t, batch, name), clitest3.MorphByName(t, fromLib, name)
		for i := range a.Positions {
			if e := clitest3.SdefDist(a.Positions[i], b.Positions[i]); e > 1e-6 {
				t.Fatalf("%s vertex %d: pose library and clip differ by %v", name, i, e)
			}
		}
	}

	// A clip without markers names the set's members by its key times; its rest key moves nothing.
	res = clitest4.RunShape(t, "from-poses", "-poses", "frames", "-set", "visemes", "-o", filepath.Join(dir, "frames.glb"), rig)
	if f := res.FromPoses; len(f.Shapes) != 1 || f.Shapes[0].Name != "viseme_PP" || !slices.Equal(f.Still, []string{"viseme_sil"}) {
		t.Fatalf("frames: %+v", f)
	}
}

func TestShapeFromPosesDropBones(t *testing.T) {
	dir := t.TempDir()
	rig := filepath.Join(dir, "face.glb")
	writeFaceRig(t, rig)
	mapFile := filepath.Join(dir, "map.yaml")
	clitest2.WriteFile(t, mapFile, "pucker: mouthPucker\n")

	out := filepath.Join(dir, "out.glb")
	res := clitest4.RunShape(t, "from-poses", "-poses", "face", "-map", mapFile, "-drop-bones", "-o", out, rig)
	if fp := res.FromPoses; !slices.Equal(fp.DroppedJoints, []string{"Jaw", "LipL"}) || !slices.Equal(fp.KeptJoints, []string{"LipR"}) {
		t.Fatalf("dropped %v kept %v; LipR holds vertex 7, which no pose moves", fp.DroppedJoints, fp.KeptJoints)
	}

	before, after := clitest3.SdefLoadParts(t, rig)[0], clitest3.SdefLoadParts(t, out)[0]
	var jointNames []string
	for _, j := range after.Skin.Joints {
		jointNames = append(jointNames, j.Name)
	}
	if !slices.Equal(jointNames, []string{"Spine", "Head", "LipR"}) {
		t.Fatalf("skin joints %v", jointNames)
	}
	// influences returns vertex v's joint names and weights, in slot order.
	influences := func(d *scenemodel.Drawable, v int) (names []string, ws []float32) {
		ps := d.Parts[0].Skin
		for k, w := range [4]float32{ps.Weights[v].X, ps.Weights[v].Y, ps.Weights[v].Z, ps.Weights[v].W} {
			if w > 0 {
				names, ws = append(names, d.Skin.Joints[ps.Joints[v][k]].Name), append(ws, w)
			}
		}
		return names, ws
	}
	for v := range 8 {
		bn, bw := influences(before, v)
		an, aw := influences(after, v)
		switch v {
		case 3, 4:
			if !slices.Equal(an, []string{"Head"}) || !slices.Equal(aw, []float32{1}) {
				t.Fatalf("vertex %d folded to %v %v, want Head 1", v, an, aw)
			}
		case 5:
			if !slices.Equal(an, []string{"Head"}) {
				t.Fatalf("vertex 5 folded to %v, want Head", an)
			}
		default:
			if !slices.Equal(an, bn) || !slices.Equal(aw, bw) {
				t.Fatalf("vertex %d skinning changed from %v %v to %v %v", v, bn, bw, an, aw)
			}
		}
	}

	// The rest pose is unchanged, and each shape alone reproduces its pose.
	restBefore, restAfter := clitest3.SkinnedWorld(t, rig, "", 0, nil), clitest3.SkinnedWorld(t, out, "", 0, nil)
	for i := range restBefore {
		if e := clitest3.SdefDist(restBefore[i], restAfter[i]); e > 1e-6 {
			t.Fatalf("rest vertex %d moved by %v", i, e)
		}
	}
	want := clitest3.SkinnedWorld(t, rig, "face", 1, nil)
	got := clitest3.SkinnedWorld(t, out, "", 0, map[string]float32{"jawOpen": 1})
	for i := range want {
		if e := clitest3.SdefDist(got[i], want[i]); e > 1e-5 {
			t.Fatalf("jawOpen vertex %d is %v, posed %v", i, got[i], want[i])
		}
	}

	out2 := filepath.Join(dir, "out2.glb")
	clitest4.RunShape(t, "from-poses", "-poses", "face", "-map", mapFile, "-drop-bones", "-o", out2, rig)
	b1, _ := os.ReadFile(out)
	b2, _ := os.ReadFile(out2)
	if !bytes.Equal(b1, b2) {
		t.Fatal("from-poses -drop-bones is not deterministic")
	}
}

func TestShapeFromPosesUsageErrors(t *testing.T) {
	dir := t.TempDir()
	rig := filepath.Join(dir, "face.glb")
	writeFaceRig(t, rig)
	out := filepath.Join(dir, "out.glb")
	badMap := filepath.Join(dir, "bad.yaml")
	clitest2.WriteFile(t, badMap, "foo: bar\n")
	dupMap := filepath.Join(dir, "dup.yaml")
	clitest2.WriteFile(t, dupMap, "jawOpen: a\njaw_open: b\n")
	cases := [][]string{
		{"shape", "from-poses", "-o", out, rig},
		{"shape", "from-poses", "-poses", "face", "-set", "fingers", "-o", out, rig},
		{"shape", "from-poses", "-poses", "wave", "-o", out, rig},
		{"shape", "from-poses", "-poses", "face@blink", "-o", out, rig},
		{"shape", "from-poses", "-poses", "face", "-map", badMap, "-o", out, rig},
		{"shape", "from-poses", "-poses", "face", "-map", dupMap, "-o", out, rig},
		{"shape", "from-poses", "-poses", "face", "-clip", "face", "-o", out, rig},
		{"shape", "from-poses", "-poses", dir, "-o", out, rig}, // no pose files
	}
	for _, args := range cases {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %s: exit %d, want usage; stderr %s", strings.Join(args, " "), code, stderr)
		}
	}
}
