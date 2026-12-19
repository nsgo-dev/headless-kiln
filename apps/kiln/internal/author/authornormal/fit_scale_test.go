package authornormal

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// fscaMakeBoxBuilt creates a built scene with a box spanning [minX..maxX] x [minY..maxY] x [minZ..maxZ],
// complete with UVs, normals, vertex colors, and skinning data.
func fscaMakeBoxBuilt(minP, maxP [3]float32) *scenemodel.Built {
	x0, y0, z0 := minP[0], minP[1], minP[2]
	x1, y1, z1 := maxP[0], maxP[1], maxP[2]

	// 6 faces * 4 verts = 24 verts, 12 tris, with face normals.
	type face struct {
		p [4]math3d.Vec3
		n math3d.Vec3
	}
	faces := []face{
		// +Z
		{p: [4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}}, n: math3d.Vec3{Z: 1}},
		// -Z
		{p: [4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}}, n: math3d.Vec3{Z: -1}},
		// +X
		{p: [4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}}, n: math3d.Vec3{X: 1}},
		// -X
		{p: [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}}, n: math3d.Vec3{X: -1}},
		// +Y
		{p: [4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}}, n: math3d.Vec3{Y: 1}},
		// -Y
		{p: [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}}, n: math3d.Vec3{Y: -1}},
	}

	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var vcols []math3d.Vec4
	var joints [][4]uint16
	var weights []math3d.Vec4
	var indices []uint32

	for _, f := range faces {
		base := uint32(len(positions))
		positions = append(positions, f.p[0], f.p[1], f.p[2], f.p[3])
		normals = append(normals, f.n, f.n, f.n, f.n)
		uvs = append(uvs,
			math3d.Vec2{X: 0, Y: 0},
			math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 1, Y: 1},
			math3d.Vec2{X: 0, Y: 1},
		)
		for range 4 {
			vcols = append(vcols, math3d.Vec4{X: 0.25, Y: 0.5, Z: 0.75, W: 1})
			joints = append(joints, [4]uint16{0, 0, 0, 0})
			weights = append(weights, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0})
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	_ = root.AddChild(node)
	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	mat := scenemodel.Material{
		Metallic:  0.2,
		Roughness: 0.6,
	}

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				Mesh:         mesh,
				Material:     mat,
				VertexColors: vcols,
				Skin: &scenemodel.PartSkin{
					Joints:  joints,
					Weights: weights,
				},
				MeshID:     1,
				MaterialID: 1,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func fscaAssertClose(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func TestFitScaleHeightGroundCenterXZ(t *testing.T) {
	// Box spanning X:[10..14] (4), Y:[2..10] (8), Z:[-6..-4] (2).
	b := fscaMakeBoxBuilt([3]float32{10, 2, -6}, [3]float32{14, 10, -4})
	opts := DefaultFitScaleOptions()
	opts.Height = 2.0

	rep, err := FitScaleBuilt(b, opts)
	if err != nil {
		t.Fatalf("FitScaleBuilt: %v", err)
	}

	// Uniform scale = 2.0 / 8.0 = 0.25 -> X size=1.0, Y size=2.0, Z size=0.5.
	fscaAssertClose(t, "scaleX", rep.ScaleFactor[0], 0.25, 1e-5)
	fscaAssertClose(t, "scaleY", rep.ScaleFactor[1], 0.25, 1e-5)
	fscaAssertClose(t, "scaleZ", rep.ScaleFactor[2], 0.25, 1e-5)
	fscaAssertClose(t, "sizeX", rep.BoundsAfter.Size[0], 1.0, 1e-5)
	fscaAssertClose(t, "sizeY", rep.BoundsAfter.Size[1], 2.0, 1e-5)
	fscaAssertClose(t, "sizeZ", rep.BoundsAfter.Size[2], 0.5, 1e-5)

	// Grounded: minY == 0; centered XZ: centerX == 0, centerZ == 0.
	fscaAssertClose(t, "minY", rep.BoundsAfter.Min[1], 0.0, 1e-5)
	fscaAssertClose(t, "maxY", rep.BoundsAfter.Max[1], 2.0, 1e-5)
	fscaAssertClose(t, "centerX", 0.5*(rep.BoundsAfter.Min[0]+rep.BoundsAfter.Max[0]), 0.0, 1e-5)
	fscaAssertClose(t, "centerZ", 0.5*(rep.BoundsAfter.Min[2]+rep.BoundsAfter.Max[2]), 0.0, 1e-5)
	if rep.Vertices != 24 || rep.Triangles != 12 {
		t.Fatalf("unexpected geometry counts: verts=%d tris=%d", rep.Vertices, rep.Triangles)
	}
}

func TestFitScaleWidthAndDepth(t *testing.T) {
	bW := fscaMakeBoxBuilt([3]float32{0, 0, 0}, [3]float32{4, 2, 1})
	repW, err := FitScaleBuilt(bW, FitScaleOptions{Width: 2.0, Ground: true, CenterXZ: true})
	if err != nil {
		t.Fatalf("Width FitScaleBuilt: %v", err)
	}
	fscaAssertClose(t, "width sizeX", repW.BoundsAfter.Size[0], 2.0, 1e-5)
	fscaAssertClose(t, "width sizeY", repW.BoundsAfter.Size[1], 1.0, 1e-5)

	bD := fscaMakeBoxBuilt([3]float32{0, 0, 0}, [3]float32{4, 2, 1})
	repD, err := FitScaleBuilt(bD, FitScaleOptions{Depth: 3.0, Ground: true, CenterXZ: true})
	if err != nil {
		t.Fatalf("Depth FitScaleBuilt: %v", err)
	}
	fscaAssertClose(t, "depth sizeZ", repD.BoundsAfter.Size[2], 3.0, 1e-5)
	fscaAssertClose(t, "depth sizeX", repD.BoundsAfter.Size[0], 12.0, 1e-5)
}

func TestFitScaleFitMax(t *testing.T) {
	b := fscaMakeBoxBuilt([3]float32{-1, -2, -3}, [3]float32{3, 8, 1}) // size: 4 x 10 x 4
	opts := DefaultFitScaleOptions()
	opts.FitMax = 1.0

	rep, err := FitScaleBuilt(b, opts)
	if err != nil {
		t.Fatalf("FitScaleBuilt: %v", err)
	}
	fscaAssertClose(t, "scale", rep.ScaleFactor[0], 0.1, 1e-5)
	maxSpan := math.Max(rep.BoundsAfter.Size[0], math.Max(rep.BoundsAfter.Size[1], rep.BoundsAfter.Size[2]))
	fscaAssertClose(t, "maxSpan", maxSpan, 1.0, 1e-5)
	fscaAssertClose(t, "sizeX", rep.BoundsAfter.Size[0], 0.4, 1e-5)
	fscaAssertClose(t, "sizeY", rep.BoundsAfter.Size[1], 1.0, 1e-5)
	fscaAssertClose(t, "sizeZ", rep.BoundsAfter.Size[2], 0.4, 1e-5)
}

func TestFitScaleFitBoxUniformAndStretch(t *testing.T) {
	// Uniform fit inside 2 x 3 x 4 for a 4 x 3 x 2 box -> limiting ratio is X: 2/4 = 0.5.
	bU := fscaMakeBoxBuilt([3]float32{0, 0, 0}, [3]float32{4, 3, 2})
	repU, err := FitScaleBuilt(bU, FitScaleOptions{
		FitBox:   [3]float64{2, 3, 4},
		Ground:   true,
		CenterXZ: true,
	})
	if err != nil {
		t.Fatalf("uniform FitBox: %v", err)
	}
	fscaAssertClose(t, "uniform scale", repU.ScaleFactor[0], 0.5, 1e-5)
	fscaAssertClose(t, "uniform sizeX", repU.BoundsAfter.Size[0], 2.0, 1e-5)
	fscaAssertClose(t, "uniform sizeY", repU.BoundsAfter.Size[1], 1.5, 1e-5)
	fscaAssertClose(t, "uniform sizeZ", repU.BoundsAfter.Size[2], 1.0, 1e-5)

	// Non-uniform stretch to exact 2 x 3 x 4 with a tilted normal to verify inverse-transpose normalization.
	bS := fscaMakeBoxBuilt([3]float32{0, 0, 0}, [3]float32{1, 1, 1})
	tilted := math3d.Vec3{X: float32(1 / math.Sqrt2), Y: float32(1 / math.Sqrt2), Z: 0}
	bS.Drawables[0].Parts[0].Mesh.Normals[0] = tilted

	repS, err := FitScaleBuilt(bS, FitScaleOptions{
		FitBox:   [3]float64{2, 3, 4},
		Stretch:  true,
		Ground:   true,
		CenterXZ: true,
	})
	if err != nil {
		t.Fatalf("stretch FitBox: %v", err)
	}
	fscaAssertClose(t, "stretch scaleX", repS.ScaleFactor[0], 2.0, 1e-5)
	fscaAssertClose(t, "stretch scaleY", repS.ScaleFactor[1], 3.0, 1e-5)
	fscaAssertClose(t, "stretch scaleZ", repS.ScaleFactor[2], 4.0, 1e-5)
	fscaAssertClose(t, "stretch sizeX", repS.BoundsAfter.Size[0], 2.0, 1e-5)
	fscaAssertClose(t, "stretch sizeY", repS.BoundsAfter.Size[1], 3.0, 1e-5)
	fscaAssertClose(t, "stretch sizeZ", repS.BoundsAfter.Size[2], 4.0, 1e-5)

	// Inverse-transpose of diag(2, 3, 4) applied to (1, 1, 0)/sqrt(2) gives normalize(1/2, 1/3, 0) = (3/sqrt(13), 2/sqrt(13), 0).
	n0 := bS.Drawables[0].Parts[0].Mesh.Normals[0]
	wantNX := 3.0 / math.Sqrt(13.0)
	wantNY := 2.0 / math.Sqrt(13.0)
	fscaAssertClose(t, "stretch normal X", float64(n0.X), wantNX, 1e-5)
	fscaAssertClose(t, "stretch normal Y", float64(n0.Y), wantNY, 1e-5)
	fscaAssertClose(t, "stretch normal len", float64(n0.Len()), 1.0, 1e-5)
}

func TestFitScaleZUpToYUp(t *testing.T) {
	// Z-up tall box: X=1, Y=2 (depth), Z=5 (height).
	b := fscaMakeBoxBuilt([3]float32{0, 0, 0}, [3]float32{1, 2, 5})
	rep, err := FitScaleBuilt(b, FitScaleOptions{
		ZUpToYUp: true,
		Ground:   true,
		CenterXZ: true,
	})
	if err != nil {
		t.Fatalf("ZUpToYUp: %v", err)
	}
	// After -90° around X: (x, y, z) -> (x, z, -y), so sizes become X=1, Y=5, Z=2.
	fscaAssertClose(t, "sizeX", rep.BoundsAfter.Size[0], 1.0, 1e-5)
	fscaAssertClose(t, "sizeY", rep.BoundsAfter.Size[1], 5.0, 1e-5)
	fscaAssertClose(t, "sizeZ", rep.BoundsAfter.Size[2], 2.0, 1e-5)

	// Check every normal is unit length and +Z face normal became +Y.
	nrms := b.Drawables[0].Parts[0].Mesh.Normals
	fscaAssertClose(t, "first face normal Y", float64(nrms[0].Y), 1.0, 1e-5)
	for i, n := range nrms {
		fscaAssertClose(t, "unit normal", float64(n.Len()), 1.0, 1e-5)
		if math.IsNaN(float64(n.X)) || math.IsNaN(float64(n.Y)) || math.IsNaN(float64(n.Z)) {
			t.Fatalf("normal %d is NaN", i)
		}
	}
}

func TestFitScaleYaw90(t *testing.T) {
	// Box: X=4, Y=2, Z=1. After +90° yaw around Y: X=1, Y=2, Z=4.
	b := fscaMakeBoxBuilt([3]float32{0, 0, 0}, [3]float32{4, 2, 1})
	rep, err := FitScaleBuilt(b, FitScaleOptions{
		YawDeg:   90,
		Ground:   true,
		CenterXZ: true,
	})
	if err != nil {
		t.Fatalf("Yaw 90: %v", err)
	}
	fscaAssertClose(t, "sizeX", rep.BoundsAfter.Size[0], 1.0, 1e-5)
	fscaAssertClose(t, "sizeY", rep.BoundsAfter.Size[1], 2.0, 1e-5)
	fscaAssertClose(t, "sizeZ", rep.BoundsAfter.Size[2], 4.0, 1e-5)
	// First face had normal (0, 0, 1); rotated +90° around Y becomes (+1, 0, 0).
	n0 := b.Drawables[0].Parts[0].Mesh.Normals[0]
	fscaAssertClose(t, "rotated normal X", float64(n0.X), 1.0, 1e-5)
	fscaAssertClose(t, "rotated normal Z", float64(n0.Z), 0.0, 1e-5)
}

func TestFitScaleCenterY(t *testing.T) {
	b := fscaMakeBoxBuilt([3]float32{2, 10, 4}, [3]float32{4, 14, 6})
	rep, err := FitScaleBuilt(b, FitScaleOptions{
		Ground:   false,
		CenterXZ: true,
		CenterY:  true,
	})
	if err != nil {
		t.Fatalf("CenterY: %v", err)
	}
	fscaAssertClose(t, "minY", rep.BoundsAfter.Min[1], -2.0, 1e-5)
	fscaAssertClose(t, "maxY", rep.BoundsAfter.Max[1], 2.0, 1e-5)
	fscaAssertClose(t, "centerY", 0.5*(rep.BoundsAfter.Min[1]+rep.BoundsAfter.Max[1]), 0.0, 1e-5)
	fscaAssertClose(t, "centerX", 0.5*(rep.BoundsAfter.Min[0]+rep.BoundsAfter.Max[0]), 0.0, 1e-5)
	fscaAssertClose(t, "centerZ", 0.5*(rep.BoundsAfter.Min[2]+rep.BoundsAfter.Max[2]), 0.0, 1e-5)
}

func TestFitScalePreservesAttributesAndNodeBake(t *testing.T) {
	b := fscaMakeBoxBuilt([3]float32{0, 0, 0}, [3]float32{1, 2, 1})
	// Place a non-identity transform on the drawable's node.
	b.Drawables[0].Node.SetLocal(math3d.Transform{
		Pos:   math3d.Vec3{X: 5, Y: 10, Z: -3},
		Rot:   math3d.QuatIdentity(),
		Scale: math3d.Vec3{X: 2, Y: 2, Z: 2},
	})

	rep, err := FitScaleBuilt(b, FitScaleOptions{
		Height:   1.8,
		Ground:   true,
		CenterXZ: true,
	})
	if err != nil {
		t.Fatalf("FitScaleBuilt: %v", err)
	}
	fscaAssertClose(t, "boundsBefore sizeY", rep.BoundsBefore.Size[1], 4.0, 1e-5)
	fscaAssertClose(t, "boundsAfter sizeY", rep.BoundsAfter.Size[1], 1.8, 1e-5)
	fscaAssertClose(t, "minY", rep.BoundsAfter.Min[1], 0.0, 1e-5)
	if b.Drawables[0].Node.WorldMatrix() != math3d.Mat4Identity() {
		t.Fatalf("expected baked node transform to be reset to identity")
	}

	p := &b.Drawables[0].Parts[0]
	if len(p.Mesh.UVs) != 24 || len(p.VertexColors) != 24 {
		t.Fatalf("expected UVs and vertex colors preserved: uvs=%d vcols=%d", len(p.Mesh.UVs), len(p.VertexColors))
	}
	if p.Skin == nil || len(p.Skin.Joints) != 24 || len(p.Skin.Weights) != 24 {
		t.Fatalf("expected skinning preserved: %+v", p.Skin)
	}
	if p.Material.Metallic != 0.2 || p.Material.Roughness != 0.6 {
		t.Fatalf("expected material preserved: metallic=%v roughness=%v", p.Material.Metallic, p.Material.Roughness)
	}
}

func TestFitScaleGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	b := fscaMakeBoxBuilt([3]float32{3, 5, -2}, [3]float32{7, 13, 2})
	rawIn, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB input: %v", err)
	}
	if err := os.WriteFile(inPath, rawIn, 0o644); err != nil {
		t.Fatalf("write input GLB: %v", err)
	}

	opts := FitScaleOptions{
		Height:   1.8,
		YawDeg:   45,
		Ground:   true,
		CenterXZ: true,
	}
	rep1, err := FitScaleGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("FitScaleGLB #1: %v", err)
	}
	rep2, err := FitScaleGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("FitScaleGLB #2: %v", err)
	}

	if rep1.Input != inPath || rep1.Output != out1 {
		t.Fatalf("unexpected report paths: in=%q out=%q", rep1.Input, rep1.Output)
	}
	fscaAssertClose(t, "rep1 height", rep1.BoundsAfter.Size[1], 1.8, 1e-5)
	fscaAssertClose(t, "rep2 height", rep2.BoundsAfter.Size[1], 1.8, 1e-5)

	glb1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	glb2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("FitScaleGLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}

	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("expected at least one mesh after GLB round-trip")
	}
}

func TestFitScaleInvalidOptions(t *testing.T) {
	b := fscaMakeBoxBuilt([3]float32{0, 0, 0}, [3]float32{1, 1, 1})

	cases := []struct {
		name string
		opts FitScaleOptions
	}{
		{"multiple targets height+width", FitScaleOptions{Height: 2, Width: 2}},
		{"multiple targets fit+scale", FitScaleOptions{FitMax: 1, Scale: 2}},
		{"multiple targets fitbox+height", FitScaleOptions{FitBox: [3]float64{1, 2, 3}, Height: 2}},
		{"stretch without fitbox", FitScaleOptions{Stretch: true}},
		{"ground and center-y", FitScaleOptions{Ground: true, CenterY: true}},
		{"negative height", FitScaleOptions{Height: -1}},
		{"negative scale", FitScaleOptions{Scale: -2}},
		{"nan yaw", FitScaleOptions{YawDeg: math.NaN()}},
		{"partial zero fitbox", FitScaleOptions{FitBox: [3]float64{2, 0, 4}}},
		{"negative fitbox", FitScaleOptions{FitBox: [3]float64{2, -1, 4}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := FitScaleBuilt(b, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := FitScaleBuilt(nil, DefaultFitScaleOptions()); err == nil {
		t.Fatalf("expected error for nil built")
	}
	if _, err := FitScaleGLB("", "out.glb", DefaultFitScaleOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := FitScaleGLB("in.glb", "", DefaultFitScaleOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
