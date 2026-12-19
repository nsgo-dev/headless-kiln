package sceneface

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeSymmetricTestScene builds a simple symmetric 4-vertex quad across X=0 (two triangles) with two morph targets.
func makeSymmetricTestScene(t *testing.T) *scenemodel.Built {
	t.Helper()
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("face")
	if err := root.AddChild(n); err != nil {
		t.Fatal(err)
	}
	// Symmetric vertices across X=0:
	// 0: (-0.5, 0, 0), 1: (0.5, 0, 0), 2: (-0.01, 1, 0), 3: (0.01, 1, 0)
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: 0},
			{X: 0.5, Y: 0, Z: 0},
			{X: -0.01, Y: 1, Z: 0},
			{X: 0.01, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		Indices: []uint32{0, 1, 2, 1, 3, 2},
	}
	d := &scenemodel.Drawable{
		Node:   n,
		Object: "face",
		Parts: []scenemodel.Part{{
			Mesh:       mesh,
			MeshID:     1,
			MaterialID: 1,
		}},
	}
	targets := []scenemodel.MorphTarget{
		{
			Name: "smile",
			Positions: []math3d.Vec3{
				{X: -0.1, Y: 0.2, Z: 0},
				{X: 0.1, Y: 0.2, Z: 0},
				{X: 0, Y: 0.05, Z: 0},
				{X: 0, Y: 0.05, Z: 0},
			},
			Normals: []math3d.Vec3{
				{X: -0.1, Y: 0, Z: 0},
				{X: 0.1, Y: 0, Z: 0},
				{},
				{},
			},
		},
		{
			Name: "browUp",
			Positions: []math3d.Vec3{
				{},
				{},
				{X: 0, Y: 0.3, Z: 0.05},
				{X: 0, Y: 0.3, Z: 0.05},
			},
		},
		{
			Name:      "tiny",
			Positions: []math3d.Vec3{{X: 1e-6}, {}, {}, {}},
		},
	}
	if err := d.SetMorphTargets(0, targets); err != nil {
		t.Fatal(err)
	}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
	}
}

func TestShapeList(t *testing.T) {
	b := makeSymmetricTestScene(t)
	list := ListMorphShapes(b)
	if len(list) != 3 {
		t.Fatalf("got %d shapes, want 3", len(list))
	}
	if list[0].Name != "smile" || list[0].Vertices != 4 || !list[0].HasNormals {
		t.Fatalf("unexpected smile info: %+v", list[0])
	}
	wantMax := scenescatter.Round6(math.Sqrt(0.1*0.1 + 0.2*0.2))
	if math.Abs(list[0].MaxDelta-wantMax) > 1e-5 {
		t.Fatalf("smile MaxDelta = %v, want %v", list[0].MaxDelta, wantMax)
	}
	if list[0].DeltaMin != [3]float64{-0.1, 0.05, 0} || list[0].DeltaMax != [3]float64{0.1, 0.2, 0} {
		t.Fatalf("smile delta bounds = [%v, %v]", list[0].DeltaMin, list[0].DeltaMax)
	}
	if list[1].Name != "browUp" || list[1].Vertices != 2 || list[1].HasNormals {
		t.Fatalf("unexpected browUp info: %+v", list[1])
	}
}

func TestShapeMixNewTargetAndBake(t *testing.T) {
	b := makeSymmetricTestScene(t)
	rep, err := MixMorphShapes(b, []ShapeWeight{
		{Name: "smile", Weight: 0.5},
		{Name: "browUp", Weight: 0.25},
	}, MixShapeOptions{Name: "happy"})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Name != "happy" || rep.Baked || rep.Vertices != 4 {
		t.Fatalf("unexpected mix report: %+v", rep)
	}
	d := b.Drawables[0]
	idx := d.MorphTargetIndex("happy")
	if idx < 0 {
		t.Fatalf("missing mixed target 'happy'")
	}
	ts := d.MorphTargets(0)
	// v2: 0.5*(0,0.05,0) + 0.25*(0,0.3,0.05) = (0, 0.1, 0.0125)
	got := ts[idx].Positions[2]
	if math.Abs(float64(got.Y)-0.1) > 1e-5 || math.Abs(float64(got.Z)-0.0125) > 1e-5 {
		t.Fatalf("happy v2 delta = %v, want (0, 0.1, 0.0125)", got)
	}

	// Now bake smile=1.0 into base mesh.
	origV1 := d.Parts[0].Mesh.Positions[1]
	bakeRep, err := MixMorphShapes(b, []ShapeWeight{{Name: "smile", Weight: 1}}, MixShapeOptions{Bake: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bakeRep.Baked || bakeRep.Vertices != 4 {
		t.Fatalf("unexpected bake report: %+v", bakeRep)
	}
	gotV1 := d.Parts[0].Mesh.Positions[1]
	wantV1 := origV1.Add(math3d.Vec3{X: 0.1, Y: 0.2, Z: 0})
	if gotV1.Sub(wantV1).Len() > 1e-5 {
		t.Fatalf("baked v1 = %v, want %v", gotV1, wantV1)
	}
	// Verify Drawable's PosedMesh reflects the baked base mesh (at zero weights).
	pm, _ := d.PosedMesh(0)
	if pm.Positions[1].Sub(wantV1).Len() > 1e-5 {
		t.Fatalf("PosedMesh v1 after bake = %v, want %v", pm.Positions[1], wantV1)
	}
}

func TestShapeSplitPartitionOfUnity(t *testing.T) {
	for _, mode := range []string{"cosine", "linear"} {
		t.Run(mode, func(t *testing.T) {
			b := makeSymmetricTestScene(t)
			rep, err := SplitMorphShape(b, "smile", SplitShapeOptions{Falloff: 0.02, Mode: mode})
			if err != nil {
				t.Fatal(err)
			}
			if rep.Left != "smile_L" || rep.Right != "smile_R" {
				t.Fatalf("unexpected split names: %+v", rep)
			}
			d := b.Drawables[0]
			ts := d.MorphTargets(0)
			orig := ts[d.MorphTargetIndex("smile")]
			left := ts[d.MorphTargetIndex("smile_L")]
			right := ts[d.MorphTargetIndex("smile_R")]

			// Far right vertex (x=-0.5) must be 100% R, 0% L.
			if left.Positions[0].Len() != 0 || right.Positions[0].Sub(orig.Positions[0]).Len() > 1e-6 {
				t.Fatalf("v0 split mismatch: L=%v R=%v", left.Positions[0], right.Positions[0])
			}
			// Far left vertex (x=+0.5) must be 100% L, 0% R.
			if right.Positions[1].Len() != 0 || left.Positions[1].Sub(orig.Positions[1]).Len() > 1e-6 {
				t.Fatalf("v1 split mismatch: L=%v R=%v", left.Positions[1], right.Positions[1])
			}
			// Partition of unity: L + R == orig for every vertex, including midline band (x=±0.01).
			for v := range orig.Positions {
				sum := left.Positions[v].Add(right.Positions[v])
				if sum.Sub(orig.Positions[v]).Len() > 1e-6 {
					t.Fatalf("v%d L+R = %v, want %v", v, sum, orig.Positions[v])
				}
			}
			// Midline vertices (x=±0.01 with falloff=0.02) must have partial weights in (0, 1).
			if left.Positions[2].Len() == 0 || right.Positions[2].Len() == 0 {
				t.Fatalf("v2 in falloff band should split between L and R: L=%v R=%v", left.Positions[2], right.Positions[2])
			}
		})
	}
}

func TestShapeMirror(t *testing.T) {
	b := makeSymmetricTestScene(t)
	// First split smile so smile_L only moves +X vertices.
	if _, err := SplitMorphShape(b, "smile", SplitShapeOptions{Falloff: 0}); err != nil {
		t.Fatal(err)
	}
	rep, err := MirrorMorphShape(b, "smile_L", "smile_R_mirrored")
	if err != nil {
		t.Fatal(err)
	}
	if rep.MaxMatchDist > 1e-5 {
		t.Fatalf("MaxMatchDist = %v, want ~0", rep.MaxMatchDist)
	}
	d := b.Drawables[0]
	ts := d.MorphTargets(0)
	mir := ts[d.MorphTargetIndex("smile_R_mirrored")]
	// v0 (-0.5, 0, 0) mirrors v1 (+0.5, 0, 0) whose delta is (+0.1, +0.2, 0) -> mirrored delta (-0.1, +0.2, 0).
	wantV0 := math3d.Vec3{X: -0.1, Y: 0.2, Z: 0}
	if mir.Positions[0].Sub(wantV0).Len() > 1e-5 {
		t.Fatalf("mirrored v0 = %v, want %v", mir.Positions[0], wantV0)
	}
	// v1 (+0.5, 0, 0) mirrors v0 which had 0 delta in smile_L -> 0.
	if mir.Positions[1].Len() > 1e-6 {
		t.Fatalf("mirrored v1 = %v, want 0", mir.Positions[1])
	}
	// Check normal delta X was negated on v0.
	if mir.Normals == nil || mir.Normals[0].X >= 0 {
		t.Fatalf("expected negative normal X delta on mirrored v0, got %v", mir.Normals)
	}
}

func TestShapePruneRenameNormalize(t *testing.T) {
	b := makeSymmetricTestScene(t)

	// Prune by threshold (drops "tiny" with delta 1e-6 <= 1e-5).
	prep, err := PruneMorphShapes(b, PruneShapeOptions{UseThreshold: true, Threshold: 1e-5})
	if err != nil {
		t.Fatal(err)
	}
	if len(prep.Removed) != 1 || prep.Removed[0] != "tiny" || prep.Kept != 2 {
		t.Fatalf("unexpected prune report: %+v", prep)
	}

	// Simultaneous swap rename: smile -> browUp, browUp -> smile.
	if _, err := RenameMorphShapes(b, []ShapeRename{
		{Old: "smile", New: "browUp"},
		{Old: "browUp", New: "smile"},
	}); err != nil {
		t.Fatal(err)
	}
	names := b.Drawables[0].MorphTargetNames()
	if len(names) != 2 || names[0] != "browUp" || names[1] != "smile" {
		t.Fatalf("after swap rename got %v, want [browUp smile]", names)
	}

	// Normalize: scale by 2 and clamp max-delta to 0.1.
	nrep, err := NormalizeMorphShapes(b, NormalizeShapeOptions{
		HasScale: true,
		Scale:    2.0,
		MaxDelta: 0.1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if nrep.Targets != 2 || nrep.MaxDelta > 0.1+1e-6 {
		t.Fatalf("unexpected normalize report: %+v", nrep)
	}
	for _, target := range b.Drawables[0].MorphTargets(0) {
		for v, dp := range target.Positions {
			if float64(dp.Len()) > 0.1+1e-5 {
				t.Fatalf("target %s v%d delta %v exceeds max-delta 0.1", target.Name, v, dp.Len())
			}
		}
	}

	// Prune remaining targets by name -> 0 targets cleanly.
	prep2, err := PruneMorphShapes(b, PruneShapeOptions{Drop: []string{"browUp", "smile"}})
	if err != nil {
		t.Fatal(err)
	}
	if prep2.Kept != 0 || len(b.Drawables[0].MorphTargetNames()) != 0 {
		t.Fatalf("expected 0 remaining targets, got rep=%+v names=%v", prep2, b.Drawables[0].MorphTargetNames())
	}
}

func TestShapeCorrectiveSkinnedLBSInversion(t *testing.T) {
	// Build a two-bone skinned arm: UpperArm at (0,0,0), Forearm at (0,1,0).
	root := scene3d.NewNode("root")
	upper := scene3d.NewNode("UpperArm")
	forearm := scene3d.NewNode("Forearm")
	forearm.SetPosition(math3d.Vec3{Y: 1})
	if err := root.AddChild(upper); err != nil {
		t.Fatal(err)
	}
	if err := upper.AddChild(forearm); err != nil {
		t.Fatal(err)
	}
	meshNode := scene3d.NewNode("arm")
	if err := root.AddChild(meshNode); err != nil {
		t.Fatal(err)
	}

	ibm0, _ := upper.WorldMatrix().Inverse()
	ibm1, _ := forearm.WorldMatrix().Inverse()
	skin := &scenemodel.Skin{
		Joints:      []*scene3d.Node{upper, forearm},
		InverseBind: []math3d.Mat4{ibm0, ibm1},
	}

	// 4 vertices around the elbow: blended 50/50 and 100% forearm.
	baseMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0.1, Y: 0.5, Z: 0},
			{X: 0.1, Y: 1.0, Z: 0.1},
			{X: -0.1, Y: 1.0, Z: -0.1},
			{X: 0.1, Y: 1.5, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: -1},
			{X: 1, Y: 0, Z: 0},
		},
		Indices: []uint32{0, 1, 2, 1, 3, 2},
	}
	partSkin := &scenemodel.PartSkin{
		Joints: [][4]uint16{
			{0, 1, 0, 0},
			{0, 1, 0, 0},
			{0, 1, 0, 0},
			{1, 0, 0, 0},
		},
		Weights: []math3d.Vec4{
			{X: 1, Y: 0, Z: 0, W: 0},
			{X: 0.5, Y: 0.5, Z: 0, W: 0},
			{X: 0.5, Y: 0.5, Z: 0, W: 0},
			{X: 1, Y: 0, Z: 0, W: 0},
		},
	}
	d := &scenemodel.Drawable{
		Node:   meshNode,
		Object: "arm",
		Skin:   skin,
		Parts: []scenemodel.Part{{
			Mesh:       baseMesh,
			MeshID:     1,
			MaterialID: 1,
			Skin:       partSkin,
		}},
	}
	rig := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
	}

	// Snapshot rest pose, then bend Forearm by 90 degrees around Z.
	restore := scenecore5.SnapshotNodeLocals(rig)
	if err := ApplyJointRotations(rig, []JointRotation{{Name: "Forearm", DegXYZ: [3]float64{0, 0, 90}}}); err != nil {
		t.Fatal(err)
	}

	// Build sculpted target mesh in posed world space: start from posed positions and bulge elbow vertices outward.
	posedMesh, posedMat := d.PosedMesh(0)
	sculptPos := make([]math3d.Vec3, len(posedMesh.Positions))
	sculptNrm := make([]math3d.Vec3, len(posedMesh.Normals))
	for v := range posedMesh.Positions {
		wp := posedMat.TransformPoint(posedMesh.Positions[v])
		if v == 1 || v == 2 {
			wp = wp.Add(math3d.Vec3{X: 0.05, Y: 0.08, Z: 0.03})
		}
		sculptPos[v] = wp
		sculptNrm[v] = posedMesh.Normals[v]
	}
	sculptRoot := scene3d.NewNode("sculptRoot")
	sculptNode := scene3d.NewNode("arm")
	_ = sculptRoot.AddChild(sculptNode)
	sculpt := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{
			Node:   sculptNode,
			Object: "arm",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: sculptPos,
					Normals:   sculptNrm,
					Indices:   baseMesh.Indices,
				},
				MeshID:     1,
				MaterialID: 1,
			}},
		}},
	}

	// Compute corrective morph target at the posed state.
	rep, err := AddCorrectiveShape(rig, sculpt, "elbow_bend_90")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Vertices != 2 || rep.MaxPosedDelta <= 0 || rep.MaxBindDelta <= 0 {
		t.Fatalf("unexpected corrective report: %+v", rep)
	}

	// Restore rest pose, then re-pose with corrective weight = 1.0 and verify exact reproduction!
	restore()
	if err := ApplyJointRotations(rig, []JointRotation{{Name: "Forearm", DegXYZ: [3]float64{0, 0, 90}}}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetMorphWeights([]float32{1}); err != nil {
		t.Fatal(err)
	}
	gotMesh, gotMat := d.PosedMesh(0)
	for v := range sculptPos {
		gotW := gotMat.TransformPoint(gotMesh.Positions[v])
		if diff := gotW.Sub(sculptPos[v]).Len(); diff > 1e-4 {
			t.Fatalf("v%d with corrective weight=1: got %v, want %v (err=%v)", v, gotW, sculptPos[v], diff)
		}
	}
}
