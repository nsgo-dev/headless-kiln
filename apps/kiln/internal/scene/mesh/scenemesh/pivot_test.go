package scenemesh

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makePivotBoxMesh returns a closed outward-facing 24-vertex box spanning [lo, hi] with per-face normals.
func makePivotBoxMesh(lo, hi math3d.Vec3) render3d.Mesh {
	x0, y0, z0 := lo.X, lo.Y, lo.Z
	x1, y1, z1 := hi.X, hi.Y, hi.Z
	pos := []math3d.Vec3{
		// +X
		{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1},
		// -X
		{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0},
		// +Y
		{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0},
		// -Y
		{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1},
		// +Z
		{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
		// -Z
		{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0},
	}
	nrm := []math3d.Vec3{
		{X: 1}, {X: 1}, {X: 1}, {X: 1},
		{X: -1}, {X: -1}, {X: -1}, {X: -1},
		{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		{Y: -1}, {Y: -1}, {Y: -1}, {Y: -1},
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1},
	}
	var idx []uint32
	for f := range 6 {
		base := uint32(f * 4)
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		Indices:   idx,
	}
}

func makePivotScene(name string, parts []render3d.Mesh, xform math3d.Transform) *scenemodel.Built {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	n.SetLocal(xform)
	_ = root.AddChild(n)
	scParts := make([]scenemodel.Part, len(parts))
	for i, m := range parts {
		scParts[i] = scenemodel.Part{
			Mesh:       m,
			MeshID:     uint32(i + 1),
			Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			MaterialID: 1,
		}
	}
	d := &scenemodel.Drawable{
		Node:   n,
		Object: name,
		Parts:  scParts,
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(scParts),
		Materials: 1,
	}
}

func approxEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestPivotOriginModes(t *testing.T) {
	lo := math3d.Vec3{X: 2, Y: 1, Z: -1}
	hi := math3d.Vec3{X: 4, Y: 3, Z: 5}

	tests := []struct {
		name      string
		origin    scenescatter.PivotOrigin
		cursor    math3d.Vec3
		wantMin   scenecore2.Vec
		wantMax   scenecore2.Vec
		wantShift scenecore2.Vec
	}{
		{
			name:      "bottom-center",
			origin:    scenescatter.PivotOriginBottomCenter,
			wantMin:   scenecore2.Vec{-1, 0, -3},
			wantMax:   scenecore2.Vec{1, 2, 3},
			wantShift: scenecore2.Vec{-3, -1, -2},
		},
		{
			name:      "bounds-center",
			origin:    scenescatter.PivotOriginBoundsCenter,
			wantMin:   scenecore2.Vec{-1, -1, -3},
			wantMax:   scenecore2.Vec{1, 1, 3},
			wantShift: scenecore2.Vec{-3, -2, -2},
		},
		{
			name:      "top-center",
			origin:    scenescatter.PivotOriginTopCenter,
			wantMin:   scenecore2.Vec{-1, -2, -3},
			wantMax:   scenecore2.Vec{1, 0, 3},
			wantShift: scenecore2.Vec{-3, -3, -2},
		},
		{
			name:      "cursor",
			origin:    scenescatter.PivotOriginCursor,
			cursor:    math3d.Vec3{X: 2, Y: 1, Z: -1},
			wantMin:   scenecore2.Vec{0, 0, 0},
			wantMax:   scenecore2.Vec{2, 2, 6},
			wantShift: scenecore2.Vec{-2, -1, 1},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := makePivotScene("box", []render3d.Mesh{makePivotBoxMesh(lo, hi)}, math3d.TransformIdentity())
			rep, err := ApplyPivot(b, scenescatter.PivotOptions{Origin: tc.origin, Cursor: tc.cursor})
			if err != nil {
				t.Fatalf("ApplyPivot: %v", err)
			}
			if rep.OldBounds == nil || rep.NewBounds == nil {
				t.Fatalf("expected old/new bounds in report: %+v", rep)
			}
			if !rep.TransformsBaked {
				t.Fatalf("expected TransformsBaked=true")
			}
			for i := range 3 {
				if !approxEqual(rep.PivotShift[i], tc.wantShift[i], 1e-4) {
					t.Errorf("shift[%d] = %v, want %v", i, rep.PivotShift[i], tc.wantShift[i])
				}
				if !approxEqual(rep.NewBounds.Min[i], tc.wantMin[i], 1e-4) {
					t.Errorf("newBounds.Min[%d] = %v, want %v", i, rep.NewBounds.Min[i], tc.wantMin[i])
				}
				if !approxEqual(rep.NewBounds.Max[i], tc.wantMax[i], 1e-4) {
					t.Errorf("newBounds.Max[%d] = %v, want %v", i, rep.NewBounds.Max[i], tc.wantMax[i])
				}
			}
		})
	}
}

func TestPivotOriginMassCenter(t *testing.T) {
	// Asymmetric closed solid: big cube [0,2]^3 (vol 8, center (1,1,1)) + small cube [2,3]x[0,1]x[0,1] (vol 1, center (2.5,0.5,0.5)).
	// Exact volume-weighted center of mass: ((8*1 + 1*2.5)/9, (8*1 + 1*0.5)/9, (8*1 + 1*0.5)/9) = (10.5/9, 8.5/9, 8.5/9).
	big := makePivotBoxMesh(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 2, Y: 2, Z: 2})
	small := makePivotBoxMesh(math3d.Vec3{X: 2, Y: 0, Z: 0}, math3d.Vec3{X: 3, Y: 1, Z: 1})
	b := makePivotScene("lshape", []render3d.Mesh{big, small}, math3d.TransformIdentity())

	rep, err := ApplyPivot(b, scenescatter.PivotOptions{Origin: scenescatter.PivotOriginMassCenter})
	if err != nil {
		t.Fatalf("ApplyPivot(mass-center): %v", err)
	}
	wantX := -10.5 / 9.0
	wantY := -8.5 / 9.0
	wantZ := -8.5 / 9.0
	if !approxEqual(rep.PivotShift[0], wantX, 1e-3) ||
		!approxEqual(rep.PivotShift[1], wantY, 1e-3) ||
		!approxEqual(rep.PivotShift[2], wantZ, 1e-3) {
		t.Fatalf("mass-center shift = %v, want [%0.4f, %0.4f, %0.4f]", rep.PivotShift, wantX, wantY, wantZ)
	}

	// Open planar quad (zero volume) falls back to area-weighted centroid.
	quad := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 2, Y: 4, Z: 0},
			{X: 4, Y: 4, Z: 0},
			{X: 4, Y: 6, Z: 0},
			{X: 2, Y: 6, Z: 0},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	bq := makePivotScene("quad", []render3d.Mesh{quad}, math3d.TransformIdentity())
	qrep, err := ApplyPivot(bq, scenescatter.PivotOptions{Origin: scenescatter.PivotOriginMassCenter})
	if err != nil {
		t.Fatalf("ApplyPivot(open quad mass-center): %v", err)
	}
	if !approxEqual(qrep.PivotShift[0], -3, 1e-4) || !approxEqual(qrep.PivotShift[1], -5, 1e-4) || !approxEqual(qrep.PivotShift[2], 0, 1e-4) {
		t.Fatalf("open quad mass-center shift = %v, want [-3, -5, 0]", qrep.PivotShift)
	}
}

func TestPivotApplyTransformsNegativeNonUniformScale(t *testing.T) {
	boxMesh := makePivotBoxMesh(math3d.Vec3{X: -1, Y: -1, Z: -1}, math3d.Vec3{X: 1, Y: 1, Z: 1})
	xform := math3d.Transform{
		Pos:   math3d.Vec3{X: 3, Y: 2, Z: -1},
		Rot:   math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(math.Pi/2)),
		Scale: math3d.Vec3{X: -2, Y: 0.5, Z: 1},
	}
	b := makePivotScene("scaled", []render3d.Mesh{boxMesh}, xform)
	oldBounds, ok := RestWorldBounds(b)
	if !ok {
		t.Fatal("missing initial bounds")
	}

	rep, err := ApplyPivot(b, scenescatter.PivotOptions{ApplyTransforms: true})
	if err != nil {
		t.Fatalf("ApplyPivot(-apply-transforms): %v", err)
	}
	if !rep.TransformsBaked {
		t.Fatal("expected TransformsBaked=true")
	}
	if rep.FlippedParts != 1 {
		t.Fatalf("FlippedParts = %d, want 1", rep.FlippedParts)
	}

	// Node transform must be reset to identity.
	node := b.Drawables[0].Node
	if node.WorldMatrix() != math3d.Mat4Identity() {
		t.Fatalf("expected identity world matrix after apply-transforms, got %v", node.WorldMatrix())
	}

	// World bounds must be preserved verbatim.
	newBounds, ok := RestWorldBounds(b)
	if !ok {
		t.Fatal("missing new bounds")
	}
	if newBounds.Min.Sub(oldBounds.Min).Len() > 1e-4 || newBounds.Max.Sub(oldBounds.Max).Len() > 1e-4 {
		t.Fatalf("bounds changed after apply-transforms: old=%v new=%v", oldBounds, newBounds)
	}

	// Verify winding and inverse-transpose normals agree and point outward from box center.
	m := b.Drawables[0].Parts[0].Mesh
	center := newBounds.Center()
	for ti := 0; ti+2 < len(m.Indices); ti += 3 {
		i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		fn := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
		triCenter := p0.Add(p1).Add(p2).Scale(1.0 / 3.0)
		outward := triCenter.Sub(center)
		if fn.Dot(outward) <= 0 {
			t.Fatalf("triangle %d has inward winding after negative-scale bake: fn=%v outward=%v", ti/3, fn, outward)
		}
		for _, vi := range []uint32{i0, i1, i2} {
			if m.Normals[vi].Dot(fn) < 0.999 {
				t.Fatalf("vertex %d normal %v disagrees with face normal %v", vi, m.Normals[vi], fn)
			}
		}
	}
}

func TestPivotSkinnedAndMorphTargets(t *testing.T) {
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode("char")
	joint0 := scene3d.NewNode("hips")
	joint0.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 1, Y: 2, Z: 3}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	joint1 := scene3d.NewNode("chest")
	joint1.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 0, Y: 1, Z: 0}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	_ = root.AddChild(meshNode)
	_ = root.AddChild(joint0)
	_ = joint0.AddChild(joint1)

	boxMesh := makePivotBoxMesh(math3d.Vec3{X: 0.5, Y: 2, Z: 2.5}, math3d.Vec3{X: 1.5, Y: 4, Z: 3.5})
	n := len(boxMesh.Positions)
	joints := make([][4]uint16, n)
	weights := make([]math3d.Vec4, n)
	for i := range n {
		if boxMesh.Positions[i].Y > 3 {
			joints[i] = [4]uint16{1, 0, 0, 0}
			weights[i] = math3d.Vec4{X: 1}
		} else {
			joints[i] = [4]uint16{0, 0, 0, 0}
			weights[i] = math3d.Vec4{X: 1}
		}
	}
	inv0, _ := joint0.WorldMatrix().Inverse()
	inv1, _ := joint1.WorldMatrix().Inverse()
	sk := &scenemodel.Skin{
		Name:        "rig",
		Joints:      []*scene3d.Node{joint0, joint1},
		InverseBind: []math3d.Mat4{inv0, inv1},
	}
	d := &scenemodel.Drawable{
		Node:   meshNode,
		Object: "char",
		Skin:   sk,
		Parts: []scenemodel.Part{{
			Mesh:       boxMesh,
			MeshID:     1,
			Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			MaterialID: 1,
			Skin:       &scenemodel.PartSkin{Joints: joints, Weights: weights},
		}},
	}
	// Attach a morph target shifting every vertex by (+0.1, +0.2, 0).
	deltas := make([]math3d.Vec3, n)
	for i := range deltas {
		deltas[i] = math3d.Vec3{X: 0.1, Y: 0.2, Z: 0}
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "puff", Positions: deltas}}); err != nil {
		t.Fatalf("SetMorphTargets: %v", err)
	}
	if err := d.SetMorphWeights([]float32{0.5}); err != nil {
		t.Fatalf("SetMorphWeights: %v", err)
	}

	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"char": meshNode},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{sk},
		Meshes:    1,
		Materials: 1,
	}

	rep, err := ApplyPivot(b, scenescatter.PivotOptions{Origin: scenescatter.PivotOriginBottomCenter})
	if err != nil {
		t.Fatalf("ApplyPivot(skinned): %v", err)
	}
	// Shift should be (-1, -2, -3).
	if !approxEqual(rep.PivotShift[0], -1, 1e-4) || !approxEqual(rep.PivotShift[1], -2, 1e-4) || !approxEqual(rep.PivotShift[2], -3, 1e-4) {
		t.Fatalf("skinned shift = %v, want [-1, -2, -3]", rep.PivotShift)
	}
	// Joint 0 world position should move from (1,2,3) to (0,0,0), and joint 1 to (0,1,0).
	j0Pos := joint0.WorldMatrix().TransformPoint(math3d.Vec3{})
	j1Pos := joint1.WorldMatrix().TransformPoint(math3d.Vec3{})
	if j0Pos.Len() > 1e-4 {
		t.Fatalf("joint0 world pos = %v, want (0,0,0)", j0Pos)
	}
	if j1Pos.Sub(math3d.Vec3{Y: 1}).Len() > 1e-4 {
		t.Fatalf("joint1 world pos = %v, want (0,1,0)", j1Pos)
	}
	// Rest skinning matrices J_j * IBM_j must still be identity.
	jm := scenecore2.SkinRestJointMatrices(sk)
	for j, m := range jm {
		p := m.TransformPoint(math3d.Vec3{X: 1, Y: 2, Z: 3})
		if p.Sub(math3d.Vec3{X: 1, Y: 2, Z: 3}).Len() > 1e-4 {
			t.Fatalf("joint %d rest matrix is not identity: mapped (1,2,3) to %v", j, p)
		}
	}
	// Morph targets must be preserved with identical deltas.
	targets := d.MorphTargets(0)
	if len(targets) != 1 || len(targets[0].Positions) != n {
		t.Fatalf("morph targets lost: %+v", targets)
	}
	if targets[0].Positions[0].Sub(math3d.Vec3{X: 0.1, Y: 0.2, Z: 0}).Len() > 1e-4 {
		t.Fatalf("morph delta changed: got %v", targets[0].Positions[0])
	}
}

func TestPivotSnapGridAndDeterminism(t *testing.T) {
	makeInput := func() *scenemodel.Built {
		m := makePivotBoxMesh(math3d.Vec3{X: 0.13, Y: 0.04, Z: -0.37}, math3d.Vec3{X: 1.12, Y: 2.03, Z: 0.62})
		xform := math3d.Transform{
			Pos:   math3d.Vec3{X: 1.0, Y: 0.5, Z: 0.0},
			Rot:   math3d.QuatIdentity(),
			Scale: math3d.Vec3{X: 1, Y: 1, Z: 1},
		}
		return makePivotScene("wall", []render3d.Mesh{m}, xform)
	}

	b1 := makeInput()
	b2 := makeInput()
	opts := scenescatter.PivotOptions{
		Origin:          scenescatter.PivotOriginBottomCenter,
		ApplyTransforms: true,
		SnapGrid:        0.25,
	}
	rep1, err := ApplyPivot(b1, opts)
	if err != nil {
		t.Fatalf("ApplyPivot run 1: %v", err)
	}
	rep2, err := ApplyPivot(b2, opts)
	if err != nil {
		t.Fatalf("ApplyPivot run 2: %v", err)
	}

	if rep1.SnappedVertices == 0 || rep1.MaxSnapDelta <= 0 {
		t.Fatalf("expected snapped vertices > 0 and maxSnapDelta > 0, got %+v", rep1)
	}
	if rep1.SnapGrid != 0.25 {
		t.Fatalf("SnapGrid = %v, want 0.25", rep1.SnapGrid)
	}

	m1 := b1.Drawables[0].Parts[0].Mesh
	m2 := b2.Drawables[0].Parts[0].Mesh
	for i, p := range m1.Positions {
		for _, c := range []float32{p.X, p.Y, p.Z} {
			rem := math.Abs(float64(c)/0.25 - math.Round(float64(c)/0.25))
			if rem > 1e-5 {
				t.Fatalf("vertex %d coord %v not snapped to 0.25 grid", i, c)
			}
		}
		if p != m2.Positions[i] || m1.Normals[i] != m2.Normals[i] {
			t.Fatalf("non-deterministic output at vertex %d", i)
		}
		if math.Abs(float64(m1.Normals[i].Len())-1.0) > 1e-4 {
			t.Fatalf("vertex %d normal not unit length: %v", i, m1.Normals[i])
		}
	}
	if rep1 != rep2 {
		if rep1.PivotShift != rep2.PivotShift || rep1.SnappedVertices != rep2.SnappedVertices || rep1.MaxSnapDelta != rep2.MaxSnapDelta {
			t.Fatalf("reports differ between runs: %+v vs %+v", rep1, rep2)
		}
	}
}
