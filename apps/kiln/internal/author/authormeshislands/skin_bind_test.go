package authormeshislands

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// appendSubdividedTube appends an open or capped subdivided cylinder/prism between
// two endpoints along axis Y (or X/Z) into pos/idx slices.
func appendSubdividedBox(pos *[]math3d.Vec3, idx *[]uint32, minX, maxX, minY, maxY, minZ, maxZ float32, segX, segY, segZ int) {
	// Build a subdivided surface grid of a box (6 faces, coincident edges weld cleanly).
	addFace := func(uSteps, vSteps int, pt func(u, v float32) math3d.Vec3, flip bool) {
		base := uint32(len(*pos))
		for iv := 0; iv <= vSteps; iv++ {
			v := float32(iv) / float32(vSteps)
			for iu := 0; iu <= uSteps; iu++ {
				u := float32(iu) / float32(uSteps)
				*pos = append(*pos, pt(u, v))
			}
		}
		stride := uint32(uSteps + 1)
		for iv := 0; iv < vSteps; iv++ {
			for iu := 0; iu < uSteps; iu++ {
				a := base + uint32(iv)*stride + uint32(iu)
				b := a + 1
				c := a + stride
				d := c + 1
				if flip {
					*idx = append(*idx, a, c, b, b, c, d)
				} else {
					*idx = append(*idx, a, b, c, b, d, c)
				}
			}
		}
	}
	lerp := func(a, b, t float32) float32 { return a + (b-a)*t }
	// +Z and -Z
	addFace(segX, segY, func(u, v float32) math3d.Vec3 {
		return math3d.Vec3{X: lerp(minX, maxX, u), Y: lerp(minY, maxY, v), Z: maxZ}
	}, false)
	addFace(segX, segY, func(u, v float32) math3d.Vec3 {
		return math3d.Vec3{X: lerp(minX, maxX, u), Y: lerp(minY, maxY, v), Z: minZ}
	}, true)
	// +X and -X
	addFace(segZ, segY, func(u, v float32) math3d.Vec3 {
		return math3d.Vec3{X: maxX, Y: lerp(minY, maxY, v), Z: lerp(maxZ, minZ, u)}
	}, false)
	addFace(segZ, segY, func(u, v float32) math3d.Vec3 {
		return math3d.Vec3{X: minX, Y: lerp(minY, maxY, v), Z: lerp(minZ, maxZ, u)}
	}, false)
	// +Y and -Y
	addFace(segX, segZ, func(u, v float32) math3d.Vec3 {
		return math3d.Vec3{X: lerp(minX, maxX, u), Y: maxY, Z: lerp(maxZ, minZ, v)}
	}, false)
	addFace(segX, segZ, func(u, v float32) math3d.Vec3 {
		return math3d.Vec3{X: lerp(minX, maxX, u), Y: minY, Z: lerp(minZ, maxZ, v)}
	}, false)
}

// makeProceduralHumanoidBuilt creates an unskinned procedural T-pose humanoid
// standing from y=0 to y=1.8 with two separate legs (narrow 4cm gap between thighs/calves).
func makeProceduralHumanoidBuilt() *scenemodel.Built {
	var pos []math3d.Vec3
	var idx []uint32

	// Torso (y: 0.90..1.48, x: -0.18..0.18, z: -0.10..0.10)
	appendSubdividedBox(&pos, &idx, -0.18, 0.18, 0.90, 1.48, -0.10, 0.10, 4, 8, 2)
	// Neck + Head (y: 1.48..1.80)
	appendSubdividedBox(&pos, &idx, -0.09, 0.09, 1.48, 1.80, -0.09, 0.09, 3, 5, 3)
	// Left Arm (+X: 0.18..0.82, y: 1.34..1.46)
	appendSubdividedBox(&pos, &idx, 0.18, 0.82, 1.34, 1.46, -0.06, 0.06, 8, 2, 2)
	// Right Arm (-X: -0.82..-0.18, y: 1.34..1.46)
	appendSubdividedBox(&pos, &idx, -0.82, -0.18, 1.34, 1.46, -0.06, 0.06, 8, 2, 2)
	// Left Leg (+X: 0.02..0.18, y: 0.00..0.90) — narrow 4cm air gap to right leg!
	appendSubdividedBox(&pos, &idx, 0.02, 0.18, 0.00, 0.90, -0.08, 0.08, 2, 12, 2)
	// Right Leg (-X: -0.18..-0.02, y: 0.00..0.90)
	appendSubdividedBox(&pos, &idx, -0.18, -0.02, 0.00, 0.90, -0.08, 0.08, 2, 12, 2)

	return wrapMeshInBuilt("Humanoid", pos, idx)
}

func makeSubdividedCylinderBuilt(axis string, length, radius float32, rings, sides int) *scenemodel.Built {
	var pos []math3d.Vec3
	var idx []uint32
	for r := 0; r <= rings; r++ {
		t := float32(r) / float32(rings) * length
		for s := 0; s < sides; s++ {
			ang := 2 * math.Pi * float64(s) / float64(sides)
			ca, sa := float32(math.Cos(ang))*radius, float32(math.Sin(ang))*radius
			var p math3d.Vec3
			switch axis {
			case "x":
				p = math3d.Vec3{X: t, Y: ca, Z: sa}
			case "z":
				p = math3d.Vec3{X: ca, Y: sa, Z: t}
			default:
				p = math3d.Vec3{X: ca, Y: t, Z: sa}
			}
			pos = append(pos, p)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < sides; s++ {
			sNext := (s + 1) % sides
			a := uint32(r*sides + s)
			b := uint32(r*sides + sNext)
			c := uint32((r+1)*sides + s)
			d := uint32((r+1)*sides + sNext)
			idx = append(idx, a, b, c, b, d, c)
		}
	}
	return wrapMeshInBuilt("Cylinder", pos, idx)
}

func wrapMeshInBuilt(name string, pos []math3d.Vec3, idx []uint32) *scenemodel.Built {
	normals := make([]math3d.Vec3, len(pos))
	for i := range normals {
		normals[i] = math3d.Vec3{Y: 1}
	}
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(name)
	_ = root.AddChild(meshNode)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: pos,
					Normals:   normals,
					Indices:   idx,
				},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "mat", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.6},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func assertValidSkinWeights(t *testing.T, b *scenemodel.Built, rep SkinBindReport, maxAllowed int) {
	t.Helper()
	if rep.ZeroWeightVertices != 0 {
		t.Fatalf("ZeroWeightVertices = %d, want 0", rep.ZeroWeightVertices)
	}
	if rep.MaxInfluences < 1 || rep.MaxInfluences > maxAllowed {
		t.Fatalf("MaxInfluences = %d, want in [1, %d]", rep.MaxInfluences, maxAllowed)
	}
	if rep.WeightNormMaxError > 1e-5 {
		t.Fatalf("WeightNormMaxError = %g, want <= 1e-5", rep.WeightNormMaxError)
	}
	if len(b.Skins) != 1 {
		t.Fatalf("len(b.Skins) = %d, want 1", len(b.Skins))
	}
	sk := b.Skins[0]
	if len(sk.Joints) != rep.BoneCount || len(sk.InverseBind) != rep.BoneCount {
		t.Fatalf("skin joints=%d ibms=%d, want %d", len(sk.Joints), len(sk.InverseBind), rep.BoneCount)
	}
	// Verify every IBM is the exact inverse of its joint's rest world matrix.
	ident := math3d.Mat4Identity()
	for i, j := range sk.Joints {
		prod := j.WorldMatrix().Mul(sk.InverseBind[i])
		for k := range 16 {
			if diff := math.Abs(float64(prod[k] - ident[k])); diff > 1e-4 {
				t.Fatalf("joint %d (%s) WorldMatrix * IBM != Identity at [%d]: diff=%g", i, j.Name, k, diff)
			}
		}
	}
	// Verify every vertex has valid joint indices, <= maxAllowed non-zero weights, and sum == 1.0.
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			ps := d.Parts[pi].Skin
			if ps == nil {
				t.Fatalf("part %d has nil PartSkin", pi)
			}
			for v := range d.Parts[pi].Mesh.Positions {
				j4 := ps.Joints[v]
				w4 := ps.Weights[v]
				ws := [4]float32{w4.X, w4.Y, w4.Z, w4.W}
				sum := 0.0
				nonZero := 0
				for k := range 4 {
					if ws[k] < 0 {
						t.Fatalf("vertex %d slot %d negative weight %g", v, k, ws[k])
					}
					if ws[k] > 0 {
						nonZero++
						if int(j4[k]) >= rep.BoneCount {
							t.Fatalf("vertex %d slot %d joint %d >= boneCount %d", v, k, j4[k], rep.BoneCount)
						}
					}
					sum += float64(ws[k])
				}
				if nonZero < 1 || nonZero > maxAllowed {
					t.Fatalf("vertex %d nonZero influences = %d, want in [1, %d]", v, nonZero, maxAllowed)
				}
				if math.Abs(sum-1.0) > 1e-5 {
					t.Fatalf("vertex %d weight sum = %g, want 1.0", v, sum)
				}
			}
		}
	}
}

func TestBindSkinHumanoidAutoFit(t *testing.T) {
	b := makeProceduralHumanoidBuilt()
	rep, err := BindSkin(b, SkinBindOptions{
		Skeleton: SkinBindSkeletonHumanoid,
		Method:   SkinBindMethodHeat,
	})
	if err != nil {
		t.Fatalf("BindSkin humanoid: %v", err)
	}
	if rep.Skeleton != SkinBindSkeletonHumanoid || rep.Method != SkinBindMethodHeat {
		t.Fatalf("unexpected skeleton/method: %+v", rep)
	}
	if rep.BoneCount != 19 {
		t.Fatalf("BoneCount = %d, want 19", rep.BoneCount)
	}
	for i, want := range SkinBindHumanoidBones {
		if rep.Bones[i].Name != want {
			t.Fatalf("bone[%d].Name = %q, want %q", i, rep.Bones[i].Name, want)
		}
	}
	assertValidSkinWeights(t, b, rep, 4)

	// Verify anatomical correspondence: top-of-head vertex should be dominated by Head (index 4),
	// left-hand tip by LeftHand (index 8), right-hand tip by RightHand (index 12).
	p := &b.Drawables[0].Parts[0]
	var headTopV, leftHandV, rightHandV int
	maxY, maxX, minX := float32(-1e9), float32(-1e9), float32(1e9)
	for v, pt := range p.Mesh.Positions {
		if pt.Y > maxY {
			maxY, headTopV = pt.Y, v
		}
		if pt.X > maxX {
			maxX, leftHandV = pt.X, v
		}
		if pt.X < minX {
			minX, rightHandV = pt.X, v
		}
	}
	if got := p.Skin.Joints[headTopV][0]; got != 4 {
		t.Fatalf("head top dominant joint = %d (%s), want 4 (Head)", got, rep.Bones[got].Name)
	}
	if got := p.Skin.Joints[leftHandV][0]; got != 8 {
		t.Fatalf("left hand dominant joint = %d (%s), want 8 (LeftHand)", got, rep.Bones[got].Name)
	}
	if got := p.Skin.Joints[rightHandV][0]; got != 12 {
		t.Fatalf("right hand dominant joint = %d (%s), want 12 (RightHand)", got, rep.Bones[got].Name)
	}
}

func TestBindSkinHeatTopologicalSeparation(t *testing.T) {
	// Heat diffusion along mesh topology must prevent left-leg vertices from picking up
	// right-leg bone weights across the 4cm air gap, unlike pure Euclidean distance.
	heatBuilt := makeProceduralHumanoidBuilt()
	heatRep, err := BindSkin(heatBuilt, SkinBindOptions{
		Skeleton:    SkinBindSkeletonHumanoid,
		Method:      SkinBindMethodHeat,
		SmoothIters: 6,
	})
	if err != nil {
		t.Fatalf("BindSkin heat: %v", err)
	}
	assertValidSkinWeights(t, heatBuilt, heatRep, 4)

	distBuilt := makeProceduralHumanoidBuilt()
	distRep, err := BindSkin(distBuilt, SkinBindOptions{
		Skeleton: SkinBindSkeletonHumanoid,
		Method:   SkinBindMethodDistance,
		Falloff:  2.5,
	})
	if err != nil {
		t.Fatalf("BindSkin distance: %v", err)
	}
	assertValidSkinWeights(t, distBuilt, distRep, 4)

	isRightLegBone := func(j uint16) bool { return j == 16 || j == 17 || j == 18 }
	isLeftLegBone := func(j uint16) bool { return j == 13 || j == 14 || j == 15 }

	heatCrossLegWeight := 0.0
	distCrossLegWeight := 0.0

	hp := &heatBuilt.Drawables[0].Parts[0]
	dp := &distBuilt.Drawables[0].Parts[0]
	for v, pt := range hp.Mesh.Positions {
		// Check lower-leg vertices well below the pelvis (y in [0.05, 0.55]).
		if pt.Y < 0.05 || pt.Y > 0.55 {
			continue
		}
		if pt.X > 0.01 {
			// Left leg vertex: check for right-leg bone bleeding.
			wsH := [4]float32{hp.Skin.Weights[v].X, hp.Skin.Weights[v].Y, hp.Skin.Weights[v].Z, hp.Skin.Weights[v].W}
			wsD := [4]float32{dp.Skin.Weights[v].X, dp.Skin.Weights[v].Y, dp.Skin.Weights[v].Z, dp.Skin.Weights[v].W}
			for k := range 4 {
				if wsH[k] > 0 && isRightLegBone(hp.Skin.Joints[v][k]) {
					heatCrossLegWeight += float64(wsH[k])
				}
				if wsD[k] > 0 && isRightLegBone(dp.Skin.Joints[v][k]) {
					distCrossLegWeight += float64(wsD[k])
				}
			}
		} else if pt.X < -0.01 {
			// Right leg vertex: check for left-leg bone bleeding.
			wsH := [4]float32{hp.Skin.Weights[v].X, hp.Skin.Weights[v].Y, hp.Skin.Weights[v].Z, hp.Skin.Weights[v].W}
			wsD := [4]float32{dp.Skin.Weights[v].X, dp.Skin.Weights[v].Y, dp.Skin.Weights[v].Z, dp.Skin.Weights[v].W}
			for k := range 4 {
				if wsH[k] > 0 && isLeftLegBone(hp.Skin.Joints[v][k]) {
					heatCrossLegWeight += float64(wsH[k])
				}
				if wsD[k] > 0 && isLeftLegBone(dp.Skin.Joints[v][k]) {
					distCrossLegWeight += float64(wsD[k])
				}
			}
		}
	}

	if heatCrossLegWeight != 0 {
		t.Fatalf("heat diffusion bled cross-leg weights across air gap: total=%g, want 0", heatCrossLegWeight)
	}
	if distCrossLegWeight <= 0 {
		t.Fatalf("expected distance method to exhibit some cross-leg Euclidean bleed for comparison, got %g", distCrossLegWeight)
	}
}

func TestBindSkinSpineCylinder(t *testing.T) {
	b := makeSubdividedCylinderBuilt("y", 2.0, 0.15, 20, 12)
	rep, err := BindSkin(b, SkinBindOptions{
		Skeleton:    SkinBindSkeletonSpine,
		Bones:       5,
		Method:      SkinBindMethodHeat,
		SmoothIters: 6,
	})
	if err != nil {
		t.Fatalf("BindSkin spine: %v", err)
	}
	if rep.Skeleton != SkinBindSkeletonSpine || rep.BoneCount != 5 {
		t.Fatalf("got skeleton=%s bones=%d, want spine/5", rep.Skeleton, rep.BoneCount)
	}
	assertValidSkinWeights(t, b, rep, 4)

	// Verify sequential parent chain Bone_0 -> Bone_1 -> ... -> Bone_4 along +Y.
	for i, bn := range rep.Bones {
		if i == 0 && bn.Parent != "" {
			t.Fatalf("Bone_0 parent = %q, want empty", bn.Parent)
		}
		if i > 0 && bn.Parent != rep.Bones[i-1].Name {
			t.Fatalf("bone %d parent = %q, want %q", i, bn.Parent, rep.Bones[i-1].Name)
		}
		if bn.Tail[1] <= bn.Head[1] {
			t.Fatalf("bone %d did not advance along +Y: head=%v tail=%v", i, bn.Head, bn.Tail)
		}
	}
	// Smooth heat diffusion should produce > 1 average influences along the subdivided cylinder.
	if rep.AvgInfluences <= 1.05 {
		t.Fatalf("expected smooth blending along spine (AvgInfluences > 1.05), got %g", rep.AvgInfluences)
	}
}

func TestBindSkinRigTransfer(t *testing.T) {
	rigSrc := makeSubdividedCylinderBuilt("y", 2.0, 0.15, 16, 10)
	srcRep, err := BindSkin(rigSrc, SkinBindOptions{
		Skeleton: SkinBindSkeletonSpine,
		Bones:    4,
	})
	if err != nil {
		t.Fatalf("BindSkin rigSrc: %v", err)
	}

	target := makeSubdividedCylinderBuilt("y", 2.0, 0.22, 12, 8)
	rep, err := BindSkin(target, SkinBindOptions{
		RigSource: rigSrc,
		Method:    SkinBindMethodHeat,
	})
	if err != nil {
		t.Fatalf("BindSkin from RigSource: %v", err)
	}
	if rep.Skeleton != SkinBindSkeletonRig || rep.BoneCount != srcRep.BoneCount {
		t.Fatalf("got skeleton=%s bones=%d, want rig/%d", rep.Skeleton, rep.BoneCount, srcRep.BoneCount)
	}
	for i := range srcRep.Bones {
		if rep.Bones[i].Name != srcRep.Bones[i].Name || rep.Bones[i].Parent != srcRep.Bones[i].Parent {
			t.Fatalf("bone %d mismatch: got (%q, parent=%q), want (%q, parent=%q)",
				i, rep.Bones[i].Name, rep.Bones[i].Parent, srcRep.Bones[i].Name, srcRep.Bones[i].Parent)
		}
	}
	assertValidSkinWeights(t, target, rep, 4)
}

func TestBindSkinMaxInfluencesAndDeterminism(t *testing.T) {
	b1 := makeProceduralHumanoidBuilt()
	r1, err := BindSkin(b1, SkinBindOptions{
		Skeleton:      SkinBindSkeletonHumanoid,
		Method:        SkinBindMethodHeat,
		MaxInfluences: 2,
	})
	if err != nil {
		t.Fatalf("BindSkin run 1: %v", err)
	}
	assertValidSkinWeights(t, b1, r1, 2)

	b2 := makeProceduralHumanoidBuilt()
	r2, err := BindSkin(b2, SkinBindOptions{
		Skeleton:      SkinBindSkeletonHumanoid,
		Method:        SkinBindMethodHeat,
		MaxInfluences: 2,
	})
	if err != nil {
		t.Fatalf("BindSkin run 2: %v", err)
	}

	glb1, err := sceneexportglb.EncodeGLBFull(b1, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull 1: %v", err)
	}
	glb2, err := sceneexportglb.EncodeGLBFull(b2, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
	if r1.AvgInfluences != r2.AvgInfluences || r1.WeightNormMaxError != r2.WeightNormMaxError {
		t.Fatalf("reports differ between runs: %+v vs %+v", r1, r2)
	}

	// Verify valid skinned GLB round-trip via gltf.Load.
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 19 {
		t.Fatalf("round-trip skins=%d joints=%d, want 1/19", len(doc.Skins), len(doc.Skins[0].Joints))
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("round-trip GLB has no mesh primitives")
	}
	prim := doc.Meshes[0].Primitives[0]
	if _, ok := prim.Attributes["JOINTS_0"]; !ok {
		t.Fatalf("round-trip primitive missing JOINTS_0 attribute")
	}
	if _, ok := prim.Attributes["WEIGHTS_0"]; !ok {
		t.Fatalf("round-trip primitive missing WEIGHTS_0 attribute")
	}
}
