package sceneclothproxy

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	csTestRadius = 0.5
	csTestLength = 2.0
	csTestRings  = 20
	csTestSegs   = 16
)

// csTestCylinder builds an open cylinder along +Y skinned to j0 (origin) and its child j1 (y=1), with a duplicated UV seam column and weights blending from j0 to j1 over y in [0.5, 1.5].
func csTestCylinder(t *testing.T) *scenemodel.Built {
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
	var mesh render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for r := 0; r <= csTestRings; r++ {
		y := csTestLength * float64(r) / csTestRings
		w := min(max(y-0.5, 0), 1)
		for s := 0; s <= csTestSegs; s++ {
			a := 2 * math.Pi * float64(s) / csTestSegs
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: float32(csTestRadius * math.Cos(a)), Y: float32(y), Z: float32(csTestRadius * math.Sin(a))})
			mesh.Normals = append(mesh.Normals, math3d.Vec3{X: float32(math.Cos(a)), Z: float32(math.Sin(a))})
			mesh.UVs = append(mesh.UVs, math3d.Vec2{X: float32(s) / csTestSegs, Y: float32(r) / csTestRings})
			ps.Joints = append(ps.Joints, [4]uint16{0, 1})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: float32(1 - w), Y: float32(w)})
		}
	}
	row := uint32(csTestSegs + 1)
	for r := range uint32(csTestRings) {
		for s := range uint32(csTestSegs) {
			a, b := r*row+s, r*row+s+1
			c, d := a+row, b+row
			mesh.Indices = append(mesh.Indices, a, c, b, b, c, d)
		}
	}
	skin := &scenemodel.Skin{
		Name:        "rig",
		Joints:      []*scene3d.Node{j0, j1},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Translate(math3d.Vec3{Y: -1})},
	}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tube": meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node: meshNode, Object: "tube", Skin: skin,
			Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1, Skin: ps}},
		}},
		Skins: []*scenemodel.Skin{skin}, Meshes: 1, Materials: 1,
	}
}

func csTestOpts() CorrectiveSmoothOptions {
	o := DefaultCorrectiveSmoothOptions()
	o.Iterations = 20
	return o
}

func quatArr(axis math3d.Vec3, deg float64) *[4]float64 {
	q := math3d.QuatFromAxisAngle(axis, float32(deg*math.Pi/180))
	return &[4]float64{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}
}

// csMidRadius returns the mean distance from the Y axis of the vertices within 0.15 of y=1, relative to the rest radius.
func csMidRadius(pos []math3d.Vec3) float64 {
	var sum float64
	n := 0
	for _, p := range pos {
		if math.Abs(float64(p.Y)-1) < 0.15 {
			sum += math.Hypot(float64(p.X), float64(p.Z))
			n++
		}
	}
	return sum / float64(n) / csTestRadius
}

func TestCorrectiveSmoothRestPoseIsIdentity(t *testing.T) {
	for _, rest := range []CorrectiveRest{CorrectiveRestOriginal, CorrectiveRestBind} {
		for _, typ := range []CorrectiveSmoothType{CorrectiveSmoothSimple, CorrectiveSmoothLengthWeight} {
			b := csTestCylinder(t)
			in := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
			opts := csTestOpts()
			opts.Rest, opts.Smooth = rest, typ
			rep, err := CorrectiveSmoothPose(b, CorrectivePose{}, opts)
			if err != nil {
				t.Fatal(err)
			}
			p := b.Drawables[0].Parts[0]
			if p.Skin != nil || b.Drawables[0].Skin != nil {
				t.Fatalf("static output keeps its skin")
			}
			for v, q := range p.Mesh.Positions {
				if d := q.Sub(in[v]).Len(); d > 1e-6 {
					t.Fatalf("%s/%s: vertex %d moved %g at rest", rest, typ, v, d)
				}
			}
			if rep.WeldedVertices != (csTestRings+1)*csTestSegs || rep.BoundaryVertices != 2*csTestSegs {
				t.Fatalf("weld: %+v", rep)
			}
		}
	}
}

func TestCorrectiveSmoothRigidTransformIsExact(t *testing.T) {
	pose := &scenelod.PoseAsset{Bones: map[string]scenelod.BonePose{
		"j0": {Translation: &[3]float64{0.3, -0.2, 0.7}, Quaternion: quatArr(math3d.Vec3{X: 1, Y: 2, Z: 0.5}.Norm(), 63)},
	}}
	for _, typ := range []CorrectiveSmoothType{CorrectiveSmoothSimple, CorrectiveSmoothLengthWeight} {
		b := csTestCylinder(t)
		in := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
		j0 := b.Drawables[0].Skin.Joints[0]
		restoreNodes := scenecore5.SnapshotNodeLocals(b)
		j0.SetLocal(scenelod.ResolveBonePose(j0.Local, pose.Bones["j0"]))
		rigid := j0.WorldMatrix()
		restoreNodes()

		opts := csTestOpts()
		opts.Smooth = typ
		if _, err := CorrectiveSmoothPose(b, CorrectivePose{Pose: pose}, opts); err != nil {
			t.Fatal(err)
		}
		for v, q := range b.Drawables[0].Parts[0].Mesh.Positions {
			if d := q.Sub(rigid.TransformPoint(in[v])).Len(); d > 1e-5 {
				t.Fatalf("%s: vertex %d is %g from the rigid transform", typ, v, d)
			}
		}
	}
}

func TestCorrectiveSmoothTwistKeepsVolume(t *testing.T) {
	pose := &scenelod.PoseAsset{Bones: map[string]scenelod.BonePose{"j1": {Quaternion: quatArr(math3d.Vec3{Y: 1}, 180)}}}

	lbs := csTestCylinder(t)
	if err := applyPoseAsset(lbs, pose); err != nil {
		t.Fatal(err)
	}
	posed, _ := lbs.Drawables[0].PosedMesh(0)
	lbsRatio := csMidRadius(posed.Positions)

	b := csTestCylinder(t)
	rep, err := CorrectiveSmoothPose(b, CorrectivePose{Pose: pose}, csTestOpts())
	if err != nil {
		t.Fatal(err)
	}
	ratio := csMidRadius(b.Drawables[0].Parts[0].Mesh.Positions)
	t.Logf("mid radius ratio: lbs %.3f corrective %.3f (max correction %.3f)", lbsRatio, ratio, rep.MaxCorrection)
	if math.Abs(1-ratio) > 0.5*math.Abs(1-lbsRatio) {
		t.Fatalf("corrective smooth keeps mid radius %.3f, LBS %.3f: want at least half the collapse removed", ratio, lbsRatio)
	}
	for _, n := range b.Drawables[0].Parts[0].Mesh.Normals {
		if l := n.Len(); math.Abs(float64(l)-1) > 1e-4 {
			t.Fatalf("normal length %g", l)
		}
	}
}

func TestCorrectiveSmoothDeterministicAndVGroup(t *testing.T) {
	pose := &scenelod.PoseAsset{Bones: map[string]scenelod.BonePose{"j1": {Quaternion: quatArr(math3d.Vec3{X: 1}, 70)}}}
	run := func(opts CorrectiveSmoothOptions) []math3d.Vec3 {
		b := csTestCylinder(t)
		if _, err := CorrectiveSmoothPose(b, CorrectivePose{Pose: pose}, opts); err != nil {
			t.Fatal(err)
		}
		return b.Drawables[0].Parts[0].Mesh.Positions
	}
	a, c := run(csTestOpts()), run(csTestOpts())
	for v := range a {
		if a[v] != c[v] {
			t.Fatalf("vertex %d differs between runs", v)
		}
	}

	// Vertices outside the vertex group stay exactly where linear blend skinning puts them.
	lbs := csTestCylinder(t)
	_ = applyPoseAsset(lbs, pose)
	posed, _ := lbs.Drawables[0].PosedMesh(0)
	for _, invert := range []bool{false, true} {
		opts := csTestOpts()
		opts.VGroup = "joint:j1"
		opts.InvertVGroup = invert
		limited := run(opts)
		moved := 0
		for v, q := range limited {
			rest := lbs.Drawables[0].Parts[0].Mesh.Positions[v].Y
			outside := rest < 0.45
			if invert {
				outside = rest > 1.55
			}
			d := q.Sub(posed.Positions[v]).Len()
			if outside && d > 1e-6 {
				t.Fatalf("invert=%v: vertex %d outside the group moved %g", invert, v, d)
			}
			if d > 1e-4 {
				moved++
			}
		}
		if moved == 0 {
			t.Fatalf("invert=%v: the vertex group corrected nothing", invert)
		}
	}

	opts := csTestOpts()
	opts.VGroup = "joint:nope"
	if _, err := CorrectiveSmoothPose(csTestCylinder(t), CorrectivePose{Pose: pose}, opts); err == nil {
		t.Fatal("unknown vertex group joint accepted")
	}
}

func TestCorrectiveSmoothRejectsRigidModels(t *testing.T) {
	b := csTestCylinder(t)
	b.Drawables[0].Parts[0].Skin = nil
	if _, err := CorrectiveSmoothPose(b, CorrectivePose{}, csTestOpts()); err == nil {
		t.Fatal("rigid model accepted")
	}
}

func TestCorrectiveTimesMergesKeysAndGrid(t *testing.T) {
	got := correctiveTimes([]float32{0, 0.25, 1}, 1, 2)
	want := []float32{0, 0.25, 0.5, 1}
	if len(got) != len(want) {
		t.Fatalf("times %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("times %v, want %v", got, want)
		}
	}
}
