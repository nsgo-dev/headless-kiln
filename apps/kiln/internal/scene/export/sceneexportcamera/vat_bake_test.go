package sceneexportcamera

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeSkinnedVATTestScene builds a 2-joint skinned 6-vertex mesh (2 triangles) with an embedded
// glTF animation clip ("bend") that translates and rotates the tip joint over 1.0s.
func makeSkinnedVATTestScene(t *testing.T) (*scenemodel.Built, []math3d.Vec2) {
	t.Helper()

	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode("strip")
	j0 := scene3d.NewNode("root_joint")
	j1 := scene3d.NewNode("tip_joint")
	j1.SetPosition(math3d.Vec3{Y: 1})

	if err := root.AddChild(meshNode); err != nil {
		t.Fatalf("AddChild meshNode: %v", err)
	}
	if err := root.AddChild(j0); err != nil {
		t.Fatalf("AddChild j0: %v", err)
	}
	if err := j0.AddChild(j1); err != nil {
		t.Fatalf("AddChild j1: %v", err)
	}

	uv0 := []math3d.Vec2{
		{X: 0.1, Y: 0.2},
		{X: 0.9, Y: 0.2},
		{X: 0.1, Y: 0.8},
		{X: 0.9, Y: 0.8},
	}
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: 0},
			{X: 0.5, Y: 0, Z: 0},
			{X: -0.5, Y: 1, Z: 0},
			{X: 0.5, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs:     uv0,
		Indices: []uint32{0, 1, 2, 1, 3, 2},
	}

	ibm0 := math3d.Mat4Identity()
	ibm1 := math3d.Translate(math3d.Vec3{Y: -1})
	skin := &scenemodel.Skin{
		Name:        "strip_skin",
		Joints:      []*scene3d.Node{j0, j1},
		InverseBind: []math3d.Mat4{ibm0, ibm1},
	}
	partSkin := &scenemodel.PartSkin{
		Joints: [][4]uint16{
			{0, 0, 0, 0},
			{0, 0, 0, 0},
			{1, 0, 0, 0},
			{1, 0, 0, 0},
		},
		Weights: []math3d.Vec4{
			{X: 1},
			{X: 1},
			{X: 1},
			{X: 1},
		},
	}

	q0 := math3d.QuatIdentity()
	q1 := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, math.Pi/2)
	anim := gltf.Animation{
		Name:     "bend",
		Duration: 1.0,
		Channels: []gltf.AnimationChannel{
			{
				TargetNode:    2,
				Path:          gltf.PathTranslation,
				Interpolation: gltf.InterpolationLinear,
				Times:         []float32{0, 1},
				Values:        []float32{0, 1, 0, 0, 1.5, 0.5},
				Stride:        3,
			},
			{
				TargetNode:    2,
				Path:          gltf.PathRotation,
				Interpolation: gltf.InterpolationLinear,
				Times:         []float32{0, 1},
				Values:        []float32{q0.X, q0.Y, q0.Z, q0.W, q1.X, q1.Y, q1.Z, q1.W},
				Stride:        4,
			},
		},
	}

	doc := &gltf.Document{
		Nodes: []gltf.Node{
			{Name: "strip"},
			{Name: "root_joint"},
			{Name: "tip_joint"},
		},
		Animations: []gltf.Animation{anim},
	}
	model := &scenemodel.Model{
		Doc:   doc,
		Nodes: []*scene3d.Node{meshNode, j0, j1},
	}

	d := &scenemodel.Drawable{
		Node:   meshNode,
		Object: "strip",
		Skin:   skin,
		Parts: []scenemodel.Part{{
			Mesh:       mesh,
			MeshID:     1,
			MaterialID: 1,
			Skin:       partSkin,
		}},
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"strip": meshNode},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
		Models:    map[string]*scenemodel.Model{"strip": model},
		Meshes:    1,
		Materials: 1,
	}
	return built, uv0
}

// makeMorphVATTestScene builds a morph-target-animated triangle with an embedded glTF weights clip.
func makeMorphVATTestScene(t *testing.T) *scenemodel.Built {
	t.Helper()

	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode("morphtri")
	if err := root.AddChild(meshNode); err != nil {
		t.Fatalf("AddChild: %v", err)
	}

	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2},
	}

	d := &scenemodel.Drawable{
		Node:   meshNode,
		Object: "morphtri",
		Parts: []scenemodel.Part{{
			Mesh:       mesh,
			MeshID:     1,
			MaterialID: 1,
		}},
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{
		Name: "lift",
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 0},
			{X: 0, Y: 2, Z: 1},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 0},
		},
	}}); err != nil {
		t.Fatalf("SetMorphTargets: %v", err)
	}
	if err := d.SetMorphWeights([]float32{0}); err != nil {
		t.Fatalf("SetMorphWeights: %v", err)
	}

	anim := gltf.Animation{
		Name:     "stretch",
		Duration: 1.0,
		Channels: []gltf.AnimationChannel{{
			TargetNode:    0,
			Path:          gltf.PathWeights,
			Interpolation: gltf.InterpolationLinear,
			Times:         []float32{0, 1},
			Values:        []float32{0, 1},
			Stride:        1,
		}},
	}
	doc := &gltf.Document{
		Nodes:      []gltf.Node{{Name: "morphtri"}},
		Animations: []gltf.Animation{anim},
	}
	model := &scenemodel.Model{
		Doc:   doc,
		Nodes: []*scene3d.Node{meshNode},
	}

	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"morphtri": meshNode},
		Drawables: []*scenemodel.Drawable{d},
		Models:    map[string]*scenemodel.Model{"morphtri": model},
		Meshes:    1,
		Materials: 1,
	}
}

func decodeVATPixel16(img *image.NRGBA64, x, y int) [3]float64 {
	c := img.NRGBA64At(x, y)
	return [3]float64{
		float64(c.R) / 65535.0,
		float64(c.G) / 65535.0,
		float64(c.B) / 65535.0,
	}
}

func decodeVATPixel8(img *image.NRGBA, x, y int) [3]float64 {
	c := img.NRGBAAt(x, y)
	return [3]float64{
		float64(c.R) / 255.0,
		float64(c.G) / 255.0,
		float64(c.B) / 255.0,
	}
}

func TestVATBakeSkinnedAbsoluteAndStaticGLB(t *testing.T) {
	built, origUV0 := makeSkinnedVATTestScene(t)

	res, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{
		Clip:     "bend",
		Frames:   5,
		BitDepth: 16,
	})
	if err != nil {
		t.Fatalf("BakeVAT: %v", err)
	}

	m := res.Metadata
	if m.Clip != "bend" {
		t.Fatalf("clip = %q, want bend", m.Clip)
	}
	if m.VertexCount != 4 || m.FrameCount != 5 || m.TexWidth != 4 || m.TexHeight != 5 || m.RowsPerFrame != 1 {
		t.Fatalf("unexpected layout: %+v", m)
	}
	if m.DeltaMode {
		t.Fatalf("deltaMode = true, want false")
	}

	posImg, ok := res.PositionImage.(*image.NRGBA64)
	if !ok {
		t.Fatalf("PositionImage type = %T, want *image.NRGBA64", res.PositionImage)
	}
	normImg, ok := res.NormalImage.(*image.NRGBA64)
	if !ok {
		t.Fatalf("NormalImage type = %T, want *image.NRGBA64", res.NormalImage)
	}

	// Verify frame 4 (t=1.0): tip vertices (2, 3) moved to Y=1.5, Z=0.5.
	for _, vi := range []int{2, 3} {
		px := decodeVATPixel16(posImg, vi, 4)
		gotY := m.BoundsMin[1] + px[1]*(m.BoundsMax[1]-m.BoundsMin[1])
		gotZ := m.BoundsMin[2] + px[2]*(m.BoundsMax[2]-m.BoundsMin[2])
		if math.Abs(gotY-1.5) > 1e-3 || math.Abs(gotZ-0.5) > 1e-3 {
			t.Errorf("frame 4 vert %d decoded (Y=%v, Z=%v), want (1.5, 0.5)", vi, gotY, gotZ)
		}
		// Normal at tip rotated 90 deg around +X: (0,0,1) -> (0,-1,0).
		np := decodeVATPixel16(normImg, vi, 4)
		ny := np[1]*2.0 - 1.0
		if math.Abs(ny-(-1.0)) > 1e-3 {
			t.Errorf("frame 4 vert %d normal.Y = %v, want -1", vi, ny)
		}
	}

	// Verify base vertices (0, 1) stayed at Y=0, Z=0 with normal (0, 0, 1).
	for _, vi := range []int{0, 1} {
		px := decodeVATPixel16(posImg, vi, 4)
		gotY := m.BoundsMin[1] + px[1]*(m.BoundsMax[1]-m.BoundsMin[1])
		gotZ := m.BoundsMin[2] + px[2]*(m.BoundsMax[2]-m.BoundsMin[2])
		if math.Abs(gotY) > 1e-3 || math.Abs(gotZ) > 1e-3 {
			t.Errorf("frame 4 base vert %d decoded (Y=%v, Z=%v), want (0, 0)", vi, gotY, gotZ)
		}
		np := decodeVATPixel16(normImg, vi, 4)
		nz := np[2]*2.0 - 1.0
		if math.Abs(nz-1.0) > 1e-3 {
			t.Errorf("frame 4 base vert %d normal.Z = %v, want 1", vi, nz)
		}
	}

	// Verify static rest-pose GLB: no skins, no animations, UV0 intact, UV2 exact.
	doc, err := gltf.Load(res.StaticMeshGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load static mesh: %v", err)
	}
	if len(doc.Skins) != 0 {
		t.Errorf("static GLB skins = %d, want 0", len(doc.Skins))
	}
	if len(doc.Animations) != 0 {
		t.Errorf("static GLB animations = %d, want 0", len(doc.Animations))
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected static GLB meshes: %d", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != len(origUV0) {
		t.Fatalf("UV0 count = %d, want %d", len(prim.TexCoords0), len(origUV0))
	}
	for i, wantUV := range origUV0 {
		gotUV := prim.TexCoords0[i]
		if math.Abs(float64(gotUV.X-wantUV.X)) > 1e-6 || math.Abs(float64(gotUV.Y-wantUV.Y)) > 1e-6 {
			t.Errorf("UV0[%d] = %v, want %v", i, gotUV, wantUV)
		}
	}
	if len(prim.TexCoords1) != 4 {
		t.Fatalf("UV2 (TEXCOORD_1) count = %d, want 4", len(prim.TexCoords1))
	}
	for vi := range 4 {
		wantU := float32((float64(vi) + 0.5) / 4.0)
		wantV := float32(0.5 / 5.0)
		got := prim.TexCoords1[vi]
		if math.Abs(float64(got.X-wantU)) > 1e-6 || math.Abs(float64(got.Y-wantV)) > 1e-6 {
			t.Errorf("UV2[%d] = %v, want (%v, %v)", vi, got, wantU, wantV)
		}
	}

	// Verify source scene was restored to rest pose.
	tipPos := built.Models["strip"].Nodes[2].Local.Pos
	if math.Abs(float64(tipPos.Y-1.0)) > 1e-6 || math.Abs(float64(tipPos.Z)) > 1e-6 {
		t.Errorf("source scene tip joint not restored to rest pose: %v", tipPos)
	}
}

func TestVATBakeDeltaModeAnd8Bit(t *testing.T) {
	built, _ := makeSkinnedVATTestScene(t)

	res, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{
		Frames:   3,
		Delta:    true,
		BitDepth: 8,
	})
	if err != nil {
		t.Fatalf("BakeVAT delta: %v", err)
	}
	m := res.Metadata
	if !m.DeltaMode || m.BitDepth != 8 {
		t.Fatalf("unexpected metadata: %+v", m)
	}
	// Delta at frame 0 is (0,0,0), at frame 2 tip delta is (0, +0.5, +0.5).
	if math.Abs(m.BoundsMin[1]) > 1e-6 || math.Abs(m.BoundsMax[1]-0.5) > 1e-6 {
		t.Errorf("delta Y bounds = [%v, %v], want [0, 0.5]", m.BoundsMin[1], m.BoundsMax[1])
	}
	posImg, ok := res.PositionImage.(*image.NRGBA)
	if !ok {
		t.Fatalf("PositionImage type = %T, want *image.NRGBA", res.PositionImage)
	}
	// Frame 0 tip delta should decode to ~0.
	px0 := decodeVATPixel8(posImg, 2, 0)
	dy0 := m.BoundsMin[1] + px0[1]*(m.BoundsMax[1]-m.BoundsMin[1])
	if math.Abs(dy0) > 1e-2 {
		t.Errorf("frame 0 tip delta Y = %v, want 0", dy0)
	}
	// Frame 2 tip delta should decode to ~0.5.
	px2 := decodeVATPixel8(posImg, 2, 2)
	dy2 := m.BoundsMin[1] + px2[1]*(m.BoundsMax[1]-m.BoundsMin[1])
	if math.Abs(dy2-0.5) > 1e-2 {
		t.Errorf("frame 2 tip delta Y = %v, want 0.5", dy2)
	}
}

func TestVATBakeMorphTargets(t *testing.T) {
	built := makeMorphVATTestScene(t)

	res, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{
		Frames:   3,
		BitDepth: 16,
	})
	if err != nil {
		t.Fatalf("BakeVAT morph: %v", err)
	}
	m := res.Metadata
	if m.Clip != "stretch" {
		t.Fatalf("clip = %q, want stretch", m.Clip)
	}
	posImg := res.PositionImage.(*image.NRGBA64)
	// Vertex 2 at frame 1 (t=0.5) should have Y = 1 + 0.5*2 = 2.0, Z = 0.5.
	pxMid := decodeVATPixel16(posImg, 2, 1)
	midY := m.BoundsMin[1] + pxMid[1]*(m.BoundsMax[1]-m.BoundsMin[1])
	midZ := m.BoundsMin[2] + pxMid[2]*(m.BoundsMax[2]-m.BoundsMin[2])
	if math.Abs(midY-2.0) > 1e-3 || math.Abs(midZ-0.5) > 1e-3 {
		t.Errorf("mid-frame morph vert 2 = (Y=%v, Z=%v), want (2.0, 0.5)", midY, midZ)
	}
	// Vertex 2 at frame 2 (t=1.0) should have Y = 3.0, Z = 1.0.
	pxEnd := decodeVATPixel16(posImg, 2, 2)
	endY := m.BoundsMin[1] + pxEnd[1]*(m.BoundsMax[1]-m.BoundsMin[1])
	endZ := m.BoundsMin[2] + pxEnd[2]*(m.BoundsMax[2]-m.BoundsMin[2])
	if math.Abs(endY-3.0) > 1e-3 || math.Abs(endZ-1.0) > 1e-3 {
		t.Errorf("end-frame morph vert 2 = (Y=%v, Z=%v), want (3.0, 1.0)", endY, endZ)
	}
}

func TestVATBakeWideMeshWrappingAndDeterminism(t *testing.T) {
	built, _ := makeSkinnedVATTestScene(t)

	// 4 vertices with maxWidth=2 => rowsPerFrame=2, texWidth=2, texHeight=3*2=6.
	res1, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{
		Frames:   3,
		MaxWidth: 2,
		BitDepth: 16,
	})
	if err != nil {
		t.Fatalf("BakeVAT wrapped: %v", err)
	}
	m := res1.Metadata
	if m.TexWidth != 2 || m.RowsPerFrame != 2 || m.TexHeight != 6 {
		t.Fatalf("wrapped layout = %dx%d (rowsPerFrame=%d), want 2x6 (rowsPerFrame=2)", m.TexWidth, m.TexHeight, m.RowsPerFrame)
	}

	// Vertex 3 maps to col=1, rowOffset=1 => frame 2 pixel is (x=1, y=2*2+1=5).
	posImg := res1.PositionImage.(*image.NRGBA64)
	px := decodeVATPixel16(posImg, 1, 5)
	gotY := m.BoundsMin[1] + px[1]*(m.BoundsMax[1]-m.BoundsMin[1])
	if math.Abs(gotY-1.5) > 1e-3 {
		t.Errorf("wrapped vert 3 frame 2 Y = %v, want 1.5", gotY)
	}

	// Check UV2 in static GLB for wrapped coordinates.
	doc, err := gltf.Load(res1.StaticMeshGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	uv2 := doc.Meshes[0].Primitives[0].TexCoords1
	wantV3 := math3d.Vec2{X: float32(1.5 / 2.0), Y: float32(1.5 / 6.0)}
	if math.Abs(float64(uv2[3].X-wantV3.X)) > 1e-6 || math.Abs(float64(uv2[3].Y-wantV3.Y)) > 1e-6 {
		t.Errorf("wrapped UV2[3] = %v, want %v", uv2[3], wantV3)
	}

	// Determinism: second run must be byte-identical.
	res2, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{
		Frames:   3,
		MaxWidth: 2,
		BitDepth: 16,
	})
	if err != nil {
		t.Fatalf("BakeVAT second run: %v", err)
	}
	if !bytes.Equal(res1.StaticMeshGLB, res2.StaticMeshGLB) {
		t.Errorf("StaticMeshGLB is not deterministic across runs")
	}
	if !bytes.Equal(res1.PositionImage.(*image.NRGBA64).Pix, res2.PositionImage.(*image.NRGBA64).Pix) {
		t.Errorf("PositionImage is not deterministic across runs")
	}
}

func TestVATBakeErrors(t *testing.T) {
	if _, err := sceneclothproxy.BakeVAT(nil, sceneclothproxy.VATBakeOptions{}); err == nil {
		t.Errorf("expected error for nil scene")
	}
	built, _ := makeSkinnedVATTestScene(t)
	if _, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{Clip: "nonexistent"}); err == nil {
		t.Errorf("expected error for missing clip")
	}
	if _, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{BitDepth: 12}); err == nil {
		t.Errorf("expected error for invalid bit-depth")
	}
}
