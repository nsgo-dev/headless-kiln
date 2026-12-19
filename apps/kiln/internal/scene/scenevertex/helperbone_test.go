package scenevertex

import (
	"bytes"
	"errors"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestAddHelperBonesRestUnchanged(t *testing.T) {
	glb := makeBBoneChainGLB(t)
	opts := DefaultHelperBoneOptions()
	opts.Bones = []string{"Child"}
	out, rep, err := AddHelperBones(glb, opts)
	if err != nil {
		t.Fatalf("AddHelperBones: %v", err)
	}
	if len(rep.Bones) != 1 || rep.JointsAdded != 1 || rep.TotalBones != 5 || rep.ClipsRetargeted != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	b := rep.Bones[0]
	if b.Bone != "Child" || b.Parent != "Bone" || b.Helper != "Child.helper" || b.Radius != 0.5 || len(b.Clips) != 1 || b.Clips[0] != "bend" {
		t.Fatalf("unexpected bone report: %+v", b)
	}
	// Rows within half a metre of the joint at y=2 give weight: y in (1.5, 2.5) holds rows 13..19 minus the one exactly 0.5 away.
	if b.Vertices == 0 || rep.VerticesReweighted != b.Vertices {
		t.Fatalf("unexpected vertex counts: %+v", rep)
	}
	verifySkinIBMsIdentity(t, out)

	before, _ := bboneSkinned(t, glb, "", 0)
	after, doc := bboneSkinned(t, out, "", 0)
	for i := range before {
		if d := after[i].Sub(before[i]).Len(); d > 1e-5 {
			t.Fatalf("vertex %d moved %g at rest", i, d)
		}
	}
	hw := doc.Nodes[bboneNodeIndex(t, doc, "Child.helper")].WorldMatrix
	cw := doc.Nodes[bboneNodeIndex(t, doc, "Child")].WorldMatrix
	for k := range hw {
		if math.Abs(float64(hw[k]-cw[k])) > 1e-6 {
			t.Fatalf("helper does not coincide with its bone at rest: %v vs %v", hw, cw)
		}
	}
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			for v, w := range p.Weights0 {
				if sum := w.X + w.Y + w.Z + w.W; math.Abs(float64(sum)-1) > 1e-6 {
					t.Fatalf("vertex %d weights sum to %g", v, sum)
				}
			}
		}
	}
}

func TestAddHelperBonesHalfRotationAndPush(t *testing.T) {
	glb := makeBBoneChainGLB(t)
	opts := DefaultHelperBoneOptions()
	opts.Bones = []string{"Child"}
	opts.Push = 0.1
	opts.FPS = 0
	out, rep, err := AddHelperBones(glb, opts)
	if err != nil {
		t.Fatalf("AddHelperBones: %v", err)
	}
	if rep.KeysWritten != 2*3 {
		t.Fatalf("keys written %d, want 6", rep.KeysWritten)
	}
	posed, doc := bboneSkinned(t, out, "bend", 1)
	plain, _ := bboneSkinned(t, glb, "bend", 1)
	// The vertex on the joint (row 16, y=2) follows the helper and leaves its plain skinned spot.
	if moved := posed[2*16+1].Sub(plain[2*16+1]).Len(); moved < 1e-3 {
		t.Fatalf("joint vertex did not follow the helper (moved %g)", moved)
	}
	hw := doc.Nodes[bboneNodeIndex(t, doc, "Child.helper")].WorldMatrix
	// Child turns 60 degrees about Z, so the helper turns 30.
	want := scenelod.EulerXYZDegToQuat([3]float64{0, 0, 30})
	if !hw.Mat3().ApproxEqual(want.ToMat3(), 1e-4) {
		t.Fatalf("helper rotation %v, want 30 degrees about Z", hw.Mat3())
	}
	// It moves 0.1 * 2 sin(30deg) / sqrt2 along rest dir minus bent dir, (sin60, 1-cos60, 0) normalized.
	s := 0.1 / math.Sqrt2
	wantP := math3d.Vec3{X: float32(s * math.Sin(math.Pi/3)), Y: float32(2 + s*(1-math.Cos(math.Pi/3)))}
	if p := hw.TransformPoint(math3d.Vec3{}); p.Sub(wantP).Len() > 1e-4 {
		t.Fatalf("helper head %v, want %v", p, wantP)
	}
	// At rest in the clip the helper is back on the joint.
	_, rest := bboneSkinned(t, out, "bend", 0)
	if p := rest.Nodes[bboneNodeIndex(t, rest, "Child.helper")].WorldMatrix.TransformPoint(math3d.Vec3{}); p.Sub(math3d.Vec3{Y: 2}).Len() > 1e-5 {
		t.Fatalf("helper head at clip start %v", p)
	}
}

func TestAddHelperBonesZeroWeightKeepsSkin(t *testing.T) {
	glb := makeBBoneChainGLB(t)
	opts := DefaultHelperBoneOptions()
	opts.Bones = []string{"Child"}
	opts.Weight = 0
	out, rep, err := AddHelperBones(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.VerticesReweighted != 0 || rep.JointsAdded != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	before, _ := bboneSkinned(t, glb, "bend", 1)
	after, _ := bboneSkinned(t, out, "bend", 1)
	for i := range before {
		if d := after[i].Sub(before[i]).Len(); d > 1e-5 {
			t.Fatalf("vertex %d moved %g without helper weight", i, d)
		}
	}
}

func TestAddHelperBonesDeterministic(t *testing.T) {
	glb := makeBBoneChainGLB(t)
	opts := DefaultHelperBoneOptions()
	opts.Bones = []string{"Bone", "Child"}
	opts.Push = 0.05
	a, _, err := AddHelperBones(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := AddHelperBones(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("AddHelperBones output differs between runs")
	}
}

func TestAddHelperBonesInputErrors(t *testing.T) {
	glb := makeBBoneChainGLB(t)
	for _, mod := range []func(*HelperBoneOptions){
		func(o *HelperBoneOptions) { o.Bones = []string{"Nope"} },
		func(o *HelperBoneOptions) { o.Bones = []string{"["} },
		func(o *HelperBoneOptions) { o.Bones = nil },
		func(o *HelperBoneOptions) { o.Bones = []string{"Root"} },
		func(o *HelperBoneOptions) { o.Ratio = 1.5 },
		func(o *HelperBoneOptions) { o.Weight = -0.1 },
		func(o *HelperBoneOptions) { o.Push = math.NaN() },
	} {
		opts := DefaultHelperBoneOptions()
		opts.Bones = []string{"Child"}
		mod(&opts)
		if _, _, err := AddHelperBones(glb, opts); !errors.Is(err, ErrHelperBoneInput) {
			t.Errorf("options %+v: got %v, want ErrHelperBoneInput", opts, err)
		}
	}
	opts := DefaultHelperBoneOptions()
	opts.Bones = []string{"Child"}
	out, _, err := AddHelperBones(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := AddHelperBones(out, opts); !errors.Is(err, ErrHelperBoneInput) {
		t.Errorf("adding twice: got %v, want ErrHelperBoneInput", err)
	}
}
