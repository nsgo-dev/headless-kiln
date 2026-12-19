package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func correctiveRun(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"corrective"}, args...), nil, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// writeCorrectiveTubeGLB writes an open tube along +Y skinned to j0 and j1 (y=1) blending over y in [0.5, 1.5], with a clip "twist" turning j1 180 degrees about Y over one second; skinned false drops the skin.
func writeCorrectiveTubeGLB(t *testing.T, path string, skinned bool) {
	t.Helper()
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode("tube")
	j0 := scene3d.NewNode("j0")
	j1 := scene3d.NewNode("j1")
	j1.SetPosition(math3d.Vec3{Y: 1})
	for _, c := range [][2]*scene3d.Node{{root, meshNode}, {root, j0}, {j0, j1}} {
		if err := c[0].AddChild(c[1]); err != nil {
			t.Fatal(err)
		}
	}
	const rings, segs = 12, 12
	var mesh render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for r := 0; r <= rings; r++ {
		y := 2 * float64(r) / rings
		w := min(max(y-0.5, 0), 1)
		for s := 0; s <= segs; s++ {
			a := 2 * math.Pi * float64(s) / segs
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(0.5 * math.Cos(a)), Y: float32(y), Z: float32(0.5 * math.Sin(a))})
			mesh.Normals = append(mesh.Normals, math3d.Vec3{X: float32(math.Cos(a)), Z: float32(math.Sin(a))})
			mesh.UVs = append(mesh.UVs, math3d.Vec2{X: float32(s) / segs, Y: float32(r) / rings})
			ps.Joints = append(ps.Joints, [4]uint16{0, 1})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: float32(1 - w), Y: float32(w)})
		}
	}
	row := uint32(segs + 1)
	for r := range uint32(rings) {
		for s := range uint32(segs) {
			a, b := r*row+s, r*row+s+1
			mesh.Indices = append(mesh.Indices, a, a+row, b, b, a+row, b+row)
		}
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Translate(math3d.Vec3{Y: -1})}}
	d := &scenemodel.Drawable{Node: meshNode, Object: "tube", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1}}}
	built := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"tube": meshNode},
		Drawables: []*scenemodel.Drawable{d}, Meshes: 1, Materials: 1,
	}
	if skinned {
		d.Skin, d.Parts[0].Skin = skin, ps
		built.Skins = []*scenemodel.Skin{skin}
	}
	turn := func(deg float64) math3d.Quat {
		return math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(deg*math.Pi/180))
	}
	anims := []scenemodel.GLBAnimation{{
		Name:     "twist",
		Times:    []float32{0, 0.5, 1},
		Channels: []scenemodel.GLBChannel{{Node: j1, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{turn(0), turn(90), turn(180)}}},
	}}
	data, err := sceneexportglb.EncodeGLBFull(built, anims)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func correctivePositions(t *testing.T, path string) (*scenemodel.Drawable, []math3d.Vec3) {
	t.Helper()
	sc, _, err := loadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 {
		t.Fatalf("load %s: %v", path, err)
	}
	d := sc.Built.Drawables[0]
	w := d.Node.WorldMatrix()
	var out []math3d.Vec3
	for _, p := range d.Parts[0].Mesh.Positions {
		out = append(out, w.TransformPoint(p))
	}
	return d, out
}

func TestCorrectiveCLIStaticPose(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tube.glb")
	writeCorrectiveTubeGLB(t, in, true)
	_, inPos := correctivePositions(t, in)

	rest := filepath.Join(dir, "rest.glb")
	if code, out, errOut := correctiveRun(t, in, "-clip", "twist", "-time", "0", "-o", rest); code != ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	d, restPos := correctivePositions(t, rest)
	if d.Skin != nil || len(restPos) != len(inPos) {
		t.Fatalf("static output keeps its skin or changes its vertex count")
	}
	for v := range inPos {
		if dd := restPos[v].Sub(inPos[v]).Len(); dd > 1e-6 {
			t.Fatalf("rest pose moved vertex %d by %g", v, dd)
		}
	}

	// A pose moving the whole rig rigidly moves the corrected mesh rigidly.
	rot := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1, Y: 2, Z: 0.5}.Norm(), 1.1)
	poseFile := filepath.Join(dir, "rigid.pose.yaml")
	poseYAML := fmt.Sprintf("version: 1\nbones:\n  j0:\n    translation: [0.3, -0.2, 0.7]\n    quaternion: [%v, %v, %v, %v]\n", rot.X, rot.Y, rot.Z, rot.W)
	if err := os.WriteFile(poseFile, []byte(poseYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	rigidOut := filepath.Join(dir, "rigid.glb")
	if code, out, errOut := correctiveRun(t, in, "-pose", poseFile, "-iterations", "10", "-o", rigidOut); code != ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	_, rigidPos := correctivePositions(t, rigidOut)
	for v := range inPos {
		want := rot.RotateVec3(inPos[v]).Add(math3d.Vec3{X: 0.3, Y: -0.2, Z: 0.7})
		if dd := rigidPos[v].Sub(want).Len(); dd > 1e-5 {
			t.Fatalf("rigid pose: vertex %d is %g from the rigid transform", v, dd)
		}
	}

	posed := [2]string{filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")}
	for _, o := range posed {
		code, out, errOut := correctiveRun(t, in, "-clip", "twist", "-frame", "30", "-fps", "30", "-iterations", "20", "-smooth", "length-weight", "-o", o, "-json")
		if code != ExitOK {
			t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
		}
		var doc correctiveResult
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("json: %v\n%s", err, out)
		}
		if !doc.OK || doc.Clip != "twist" || doc.Time != 1 || doc.Frames != 1 || doc.MaxCorrection <= 0.05 || doc.Smooth != sceneclothproxy.CorrectiveSmoothLengthWeight {
			t.Fatalf("unexpected report: %+v", doc)
		}
	}
	a, _ := os.ReadFile(posed[0])
	b, _ := os.ReadFile(posed[1])
	if !bytes.Equal(a, b) {
		t.Fatal("two runs wrote different bytes")
	}
}

func TestCorrectiveCLIClipBake(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tube.glb")
	writeCorrectiveTubeGLB(t, in, true)
	out := filepath.Join(dir, "baked.glb")
	code, stdout, errOut := correctiveRun(t, in, "-all", "-fps", "4", "-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, stdout)
	}
	var doc correctiveResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	// At the 180 degree frame the ring weighted half and half to both joints has a singular skinning matrix, so no morph under the skin can move it.
	t.Logf("unrepresentable %d, max residual %g", doc.Unrepresentable, doc.MaxResidual)
	if doc.Clip != "twist" || doc.Frames != 5 || doc.Targets != 5 || doc.Unrepresentable == 0 || doc.Unrepresentable > 13 || doc.MaxResidual <= 0 {
		t.Fatalf("unexpected report: %+v", doc)
	}

	sc, _, err := loadMeshInput(out)
	if err != nil {
		t.Fatal(err)
	}
	d := sc.Built.Drawables[0]
	names := d.MorphTargetNames()
	if d.Skin == nil || len(names) != 5 || names[0] != "corrective.twist.0" || names[4] != "corrective.twist.4" {
		t.Fatalf("skin %v, targets %v", d.Skin != nil, names)
	}
	// The last frame's target re-creates the corrected static pose on top of the skin.
	static := filepath.Join(dir, "static.glb")
	if code, o, e := correctiveRun(t, in, "-clip", "twist", "-time", "1", "-o", static); code != ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, e, o)
	}
	_, want := correctivePositions(t, static)
	if _, err := scenecore5.PoseGLTFClip(sc.Built, "twist", 1); err != nil {
		t.Fatal(err)
	}
	if err := d.SetMorphWeights([]float32{0, 0, 0, 0, 1}); err != nil {
		t.Fatal(err)
	}
	posed, world := d.PosedMesh(0)
	for v, p := range posed.Positions {
		if math.Abs(float64(want[v].Y)-1) < 1e-3 {
			continue
		}
		if dd := world.TransformPoint(p).Sub(want[v]).Len(); dd > 1e-4 {
			t.Fatalf("baked frame vertex %d is %g from the static pose", v, dd)
		}
	}
}

func TestCorrectiveCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tube.glb")
	writeCorrectiveTubeGLB(t, in, true)
	rigid := filepath.Join(dir, "rigid.glb")
	writeCorrectiveTubeGLB(t, rigid, false)
	o := filepath.Join(dir, "o.glb")

	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{rigid, "-o", o, "-json"}, ExitFailed, "no skinned"},
		{[]string{in, "-clip", "nope", "-o", o, "-json"}, ExitFailed, "nope"},
		{[]string{in, "-iterations", "-1", "-o", o}, ExitUsage, "iterations"},
		{[]string{in, "-iterations", "201", "-o", o}, ExitUsage, "iterations"},
		{[]string{in, "-factor", "2", "-o", o}, ExitUsage, "factor"},
		{[]string{in, "-time", "1", "-frame", "3", "-o", o}, ExitUsage, "exclusive"},
		{[]string{in, "-smooth", "cotan", "-o", o}, ExitUsage, "smooth"},
		{[]string{in, "-vgroup", "bone:j1", "-o", o}, ExitUsage, "vertex group"},
		{[]string{in, "-all", "-time", "1", "-o", o}, ExitUsage, "-all"},
		{[]string{in, "-time", "5", "-o", o, "-json"}, ExitFailed, "outside"},
		{[]string{in, "-vgroup", "joint:nope", "-o", o, "-json"}, ExitFailed, "nope"},
		{[]string{filepath.Join(dir, "x.obj")}, ExitUsage, ".glb"},
	} {
		code, stdout, stderr := correctiveRun(t, tc.args...)
		if code != tc.code || !strings.Contains(stdout+stderr, tc.want) {
			t.Errorf("%v: exit=%d stdout=%s stderr=%s, want exit %d mentioning %q", tc.args, code, stdout, stderr, tc.code, tc.want)
		}
	}
}
