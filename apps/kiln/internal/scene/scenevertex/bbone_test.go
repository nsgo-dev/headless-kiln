package scenevertex

import (
	"bytes"
	"errors"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeBBoneChainGLB builds a straight chain Root(y=0) > Bone(y=1) > Child(y=2) > End(y=3) skinning a two-column strip, with a "bend" clip turning Child 60 degrees about Z over one second.
func makeBBoneChainGLB(t *testing.T) []byte {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("char")
	_ = layer.AddChild(root)
	var joints []*scene3d.Node
	parent := root
	for i, name := range []string{"Root", "Bone", "Child", "End"} {
		n := scene3d.NewNode(name)
		if i > 0 {
			n.SetPosition(math3d.Vec3{Y: 1})
		}
		_ = parent.AddChild(n)
		joints = append(joints, n)
		parent = n
	}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		inv, ok := j.WorldMatrix().Inverse()
		if !ok {
			t.Fatalf("joint %s matrix not invertible", j.Name)
		}
		ibms[i] = inv
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: joints, InverseBind: ibms}
	meshNode := scene3d.NewNode("body")
	_ = root.AddChild(meshNode)

	var (
		positions []math3d.Vec3
		normals   []math3d.Vec3
		sj        [][4]uint16
		sw        []math3d.Vec4
		indices   []uint32
	)
	const rows = 25
	for r := range rows {
		y := float32(r) * 3 / (rows - 1)
		var j [4]uint16
		var w math3d.Vec4
		switch {
		case r == 9: // y=1.125, four influences: the split adds a fifth
			j, w = [4]uint16{1, 0, 2, 3}, math3d.Vec4{X: 0.4, Y: 0.2, Z: 0.2, W: 0.2}
		case y < 1:
			j, w = [4]uint16{0}, math3d.Vec4{X: 1}
		case y < 2:
			j, w = [4]uint16{1, 0}, math3d.Vec4{X: 0.8, Y: 0.2}
		default:
			j, w = [4]uint16{2}, math3d.Vec4{X: 1}
		}
		for _, x := range []float32{-0.1, 0.1} {
			positions = append(positions, math3d.Vec3{X: x, Y: y})
			normals = append(normals, math3d.Vec3{Z: 1})
			sj = append(sj, j)
			sw = append(sw, w)
		}
		if r > 0 {
			a := uint32(2 * (r - 1))
			indices = append(indices, a, a+1, a+3, a, a+3, a+2)
		}
	}
	d := &scenemodel.Drawable{
		Object: "char",
		Node:   meshNode,
		Skin:   skin,
		Parts: []scenemodel.Part{{
			MeshID:     1,
			MaterialID: 1,
			Mesh:       render3d.Mesh{Positions: positions, Normals: normals, Indices: indices},
			Skin:       &scenemodel.PartSkin{Joints: sj, Weights: sw},
		}},
	}
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"char": root},
	}
	glb, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	q0, q1 := math3d.QuatIdentity(), scenelod.EulerXYZDegToQuat([3]float64{0, 0, 60})
	glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{
		Name:  "bend",
		Times: []float32{0, 1},
		Channels: []scenecore2.GLBNodeChannel{
			{Node: bboneNodeIndex(t, doc, "Child"), Path: "rotation", Values: []float32{q0.X, q0.Y, q0.Z, q0.W, q1.X, q1.Y, q1.Z, q1.W}},
		},
	}})
	if err != nil {
		t.Fatalf("AppendGLBAnimations: %v", err)
	}
	return glb
}

func bboneNodeIndex(t *testing.T, doc *gltf.Document, name string) int {
	t.Helper()
	for i, n := range doc.Nodes {
		if n.Name == name {
			return i
		}
	}
	t.Fatalf("node %q not found", name)
	return -1
}

// bboneSkinned loads glb, poses it at clip time t (no clip when t < 0) and returns its skinned vertex positions and world matrices.
func bboneSkinned(t *testing.T, glb []byte, clip string, at float32) ([]math3d.Vec3, *gltf.Document) {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if clip != "" {
		for i := range doc.Animations {
			if doc.Animations[i].Name == clip {
				doc.Animations[i].Apply(doc, at)
			}
		}
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	var out []math3d.Vec3
	sk := doc.Skins[0]
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			for v, pos := range p.Positions {
				var acc math3d.Vec3
				for s, w := range [4]float32{p.Weights0[v].X, p.Weights0[v].Y, p.Weights0[v].Z, p.Weights0[v].W} {
					if w == 0 {
						continue
					}
					j := p.Joints0[v][s]
					acc = acc.Add(doc.Nodes[sk.Joints[j]].WorldMatrix.Mul(sk.InverseBindMatrices[j]).TransformPoint(pos).Scale(w))
				}
				out = append(out, acc)
			}
		}
	}
	return out, doc
}

func TestSplitBBonesStraightRest(t *testing.T) {
	glb := makeBBoneChainGLB(t)
	opts := DefaultBBoneOptions()
	opts.Bones = []string{"Bone"}
	opts.EaseIn, opts.EaseOut = 0, 0
	out, rep, err := SplitBBones(glb, opts)
	if err != nil {
		t.Fatalf("SplitBBones: %v", err)
	}
	if len(rep.Bones) != 1 || len(rep.Bones[0].Joints) != 5 || rep.JointsAdded != 5 || rep.TotalBones != 9 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.Bones[0].Joints[0] != "Bone.bbone.00" || rep.Bones[0].Joints[4] != "Bone.bbone.04" || rep.Bones[0].Prev != "Root" || rep.Bones[0].Next != "Child" {
		t.Fatalf("unexpected bone report: %+v", rep.Bones[0])
	}
	if rep.VerticesReweighted != 16 || rep.VerticesCapped != 2 || rep.ClipsRetargeted != 1 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	verifySkinIBMsIdentity(t, out)

	before, _ := bboneSkinned(t, glb, "", 0)
	after, doc := bboneSkinned(t, out, "", 0)
	for i := range before {
		if d := after[i].Sub(before[i]).Len(); d > 1e-5 {
			t.Fatalf("vertex %d moved %g at rest: %v -> %v", i, d, before[i], after[i])
		}
	}
	for k := range 5 {
		w := doc.Nodes[bboneNodeIndex(t, doc, rep.Bones[0].Joints[k])].WorldMatrix
		head := w.TransformPoint(math3d.Vec3{})
		want := math3d.Vec3{Y: 1 + float32(k)/4}
		if head.Sub(want).Len() > 1e-5 {
			t.Errorf("segment %d head %v, want %v", k, head, want)
		}
		if !w.Mat3().ApproxEqual(math3d.Mat3Identity(), 1e-5) {
			t.Errorf("segment %d is not aligned with the straight bone: %v", k, w.Mat3())
		}
	}

	// Weights stay normalized with at most four influences, none left on the split bone.
	boneJoint := uint16(1)
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			for v, w := range p.Weights0 {
				ws := [4]float32{w.X, w.Y, w.Z, w.W}
				var sum float32
				for s := range 4 {
					sum += ws[s]
					if ws[s] > 0 && p.Joints0[v][s] == boneJoint {
						t.Fatalf("vertex %d keeps weight %g on the split bone", v, ws[s])
					}
				}
				if math.Abs(float64(sum)-1) > 1e-6 {
					t.Fatalf("vertex %d weights sum to %g", v, sum)
				}
			}
		}
	}
}

func TestSplitBBonesBentClipFollowsBezier(t *testing.T) {
	glb := makeBBoneChainGLB(t)
	opts := DefaultBBoneOptions()
	opts.Bones = []string{"B*e"}
	opts.FPS = 0
	out, rep, err := SplitBBones(glb, opts)
	if err != nil {
		t.Fatalf("SplitBBones: %v", err)
	}
	if rep.ClipsRetargeted != 1 || len(rep.Bones[0].Clips) != 1 || rep.Bones[0].Clips[0] != "bend" || rep.KeysWritten != 2*5*3 {
		t.Fatalf("unexpected clip report: %+v", rep)
	}

	// At rest the curve is straight, so the middle joint sits at the bone's middle.
	_, rest := bboneSkinned(t, out, "bend", 0)
	if p := rest.Nodes[bboneNodeIndex(t, rest, "Bone.bbone.02")].WorldMatrix.TransformPoint(math3d.Vec3{}); p.Sub(math3d.Vec3{Y: 1.5}).Len() > 1e-4 {
		t.Fatalf("rest middle joint at %v", p)
	}

	// With Child turned 60 degrees, the handles are +Y at the head and the child's direction at the tail, each L * f / 0.75 long, f being Blender's circle factor 2*(1-cos 30deg).
	f := 2 * (1 - math.Cos(math.Pi/6)) / 0.75
	h2 := [2]float64{-math.Sin(math.Pi / 3), math.Cos(math.Pi / 3)}
	ctl := [4][2]float64{{0, 0}, {0, f}, {-h2[0] * f, 1 - h2[1]*f}, {0, 1}}
	at := func(t float64) [2]float64 {
		u := 1 - t
		var p [2]float64
		for i := range 2 {
			p[i] = u*u*u*ctl[0][i] + 3*u*u*t*ctl[1][i] + 3*u*t*t*ctl[2][i] + t*t*t*ctl[3][i]
		}
		return p
	}
	const n = 20000
	lengths := make([]float64, n+1)
	prev := at(0)
	for i := 1; i <= n; i++ {
		p := at(float64(i) / n)
		lengths[i] = lengths[i-1] + math.Hypot(p[0]-prev[0], p[1]-prev[1])
		prev = p
	}
	var mid [2]float64
	for i := 1; i <= n; i++ {
		if lengths[i] >= lengths[n]/2 {
			mid = at(float64(i) / n)
			break
		}
	}
	posed, doc := bboneSkinned(t, out, "bend", 1)
	got := doc.Nodes[bboneNodeIndex(t, doc, "Bone.bbone.02")].WorldMatrix.TransformPoint(math3d.Vec3{})
	want := math3d.Vec3{X: float32(mid[0]), Y: float32(1 + mid[1])}
	if got.Sub(want).Len() > 1e-4 {
		t.Fatalf("middle joint at %v, want %v on the Bezier", got, want)
	}
	if tail := doc.Nodes[bboneNodeIndex(t, doc, "Bone.bbone.04")].WorldMatrix.TransformPoint(math3d.Vec3{}); tail.Sub(math3d.Vec3{Y: 2}).Len() > 1e-4 {
		t.Fatalf("tail joint at %v, want the bone's tail", tail)
	}
	// The strip now bends with the curve: a vertex in the bone's middle leaves the straight line.
	plain, _ := bboneSkinned(t, glb, "bend", 1)
	if moved := posed[2*12+1].Sub(plain[2*12+1]).Len(); moved < 1e-3 {
		t.Fatalf("middle vertex did not follow the bendy bone (moved %g)", moved)
	}
}

func TestSplitBBonesDeterministic(t *testing.T) {
	glb := makeBBoneChainGLB(t)
	opts := DefaultBBoneOptions()
	opts.Bones = []string{"Bone", "Child"}
	opts.Handle = BBoneHandleTangent
	opts.RollOut, opts.ScaleOut = 30, 1.5
	a, _, err := SplitBBones(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := SplitBBones(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("SplitBBones output differs between runs")
	}
}

func TestSplitBBonesInputErrors(t *testing.T) {
	glb := makeBBoneChainGLB(t)
	for _, mod := range []func(*BBoneOptions){
		func(o *BBoneOptions) { o.Bones = []string{"Nope"} },
		func(o *BBoneOptions) { o.Bones = []string{"["} },
		func(o *BBoneOptions) { o.Bones = nil },
		func(o *BBoneOptions) { o.Segments = 1 },
		func(o *BBoneOptions) { o.Handle = "free" },
		func(o *BBoneOptions) { o.ScaleIn = 0 },
	} {
		opts := DefaultBBoneOptions()
		opts.Bones = []string{"Bone"}
		mod(&opts)
		if _, _, err := SplitBBones(glb, opts); !errors.Is(err, ErrBBoneInput) {
			t.Errorf("options %+v: got %v, want ErrBBoneInput", opts, err)
		}
	}
	opts := DefaultBBoneOptions()
	opts.Bones = []string{"Bone"}
	out, _, err := SplitBBones(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := SplitBBones(out, opts); !errors.Is(err, ErrBBoneInput) {
		t.Errorf("splitting twice: got %v, want ErrBBoneInput", err)
	}
}
