package scenemask

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshtransfer"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeTestBuilt(name string, m render3d.Mesh, vc []math3d.Vec4) *scenemodel.Built {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:         m,
				MeshID:       1,
				MaterialID:   1,
				VertexColors: vc,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func makeUnitQuad(z float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: z},
			{X: 1, Y: -1, Z: z},
			{X: 1, Y: 1, Z: z},
			{X: -1, Y: 1, Z: z},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 1, Y: 1},
			{X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func TestTransferNormalsFromSource(t *testing.T) {
	// Source quad with smooth outward tilted normals.
	srcMesh := makeUnitQuad(0)
	srcMesh.Normals = []math3d.Vec3{
		math3d.Vec3{X: -1, Y: -1, Z: 1}.Norm(),
		math3d.Vec3{X: 1, Y: -1, Z: 1}.Norm(),
		math3d.Vec3{X: 1, Y: 1, Z: 1}.Norm(),
		math3d.Vec3{X: -1, Y: 1, Z: 1}.Norm(),
	}
	src := makeTestBuilt("proxy", srcMesh, nil)

	// Target quad slightly offset in Z with flat +Z normals and a center vertex.
	dstMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: 0.1},
			{X: 1, Y: -1, Z: 0.1},
			{X: 1, Y: 1, Z: 0.1},
			{X: -1, Y: 1, Z: 0.1},
			{X: 0, Y: 0, Z: 0.1},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 1, Y: 1},
			{X: 0, Y: 1},
			{X: 0.5, Y: 0.5},
		},
		Indices: []uint32{0, 1, 4, 1, 2, 4, 2, 3, 4, 3, 0, 4},
	}
	dst := makeTestBuilt("leaf", dstMesh, nil)

	rep, err := scenemeshtransfer.TransferAttributes(dst, src, scenemesh.TransferOptions{
		Attrs: []scenemesh.TransferAttr{scenemesh.TransferNormals},
		Mix:   1.0,
	})
	if err != nil {
		t.Fatalf("TransferAttributes: %v", err)
	}
	if rep.TotalVertices != 5 || rep.MatchedVertices != 5 || rep.UnmatchedVertices != 0 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if math.Abs(rep.MaxDistance-0.1) > 1e-4 {
		t.Fatalf("MaxDistance = %v, want ~0.1", rep.MaxDistance)
	}

	got := dst.Drawables[0].Parts[0].Mesh
	for i := range 4 {
		want := srcMesh.Normals[i]
		if got.Normals[i].Sub(want).Len() > 1e-4 {
			t.Errorf("corner %d normal = %v, want %v", i, got.Normals[i], want)
		}
	}
	// Center vertex should interpolate to +Z.
	if got.Normals[4].Sub(math3d.Vec3{Z: 1}).Len() > 1e-4 {
		t.Errorf("center normal = %v, want (0,0,1)", got.Normals[4])
	}
	// Tangents should be regenerated cleanly.
	if len(got.Tangents) != len(got.Positions) {
		t.Fatalf("tangents len = %d, want %d", len(got.Tangents), len(got.Positions))
	}
	for i, tg := range got.Tangents {
		if math.Abs(float64(tg.W)) != 1 {
			t.Errorf("tangent[%d].W = %v, want ±1", i, tg.W)
		}
	}
}

func TestTransferNormalsFromSphere(t *testing.T) {
	// Box corners centered at (0, 1, 0) with half-extents (1, 2, 1).
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: 0},
			{X: 1, Y: -1, Z: 0},
			{X: 0, Y: 3, Z: 0},
			{X: 0, Y: 1, Z: 1},
			{X: 0, Y: 1, Z: -1},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 3, 2, 1, 4, 2},
	}
	dst := makeTestBuilt("canopy", m, nil)

	rep, err := scenemeshtransfer.TransferAttributes(dst, nil, scenemesh.TransferOptions{
		Attrs:      []scenemesh.TransferAttr{scenemesh.TransferNormals},
		Mix:        1.0,
		FromSphere: true,
	})
	if err != nil {
		t.Fatalf("TransferAttributes(FromSphere): %v", err)
	}
	if rep.MatchedVertices != 5 || rep.UnmatchedVertices != 0 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	got := dst.Drawables[0].Parts[0].Mesh.Normals
	// Vertex 2 is at top pole (0, 3, 0) -> (0, 1, 0).
	if got[2].Sub(math3d.Vec3{Y: 1}).Len() > 1e-5 {
		t.Errorf("top pole normal = %v, want (0,1,0)", got[2])
	}
	// Vertex 3 is at +Z equator (0, 1, 1) -> (0, 0, 1).
	if got[3].Sub(math3d.Vec3{Z: 1}).Len() > 1e-5 {
		t.Errorf("+Z equator normal = %v, want (0,0,1)", got[3])
	}
	// Vertex 4 is at -Z equator (0, 1, -1) -> (0, 0, -1).
	if got[4].Sub(math3d.Vec3{Z: -1}).Len() > 1e-5 {
		t.Errorf("-Z equator normal = %v, want (0,0,-1)", got[4])
	}

	// Partial mix blends toward existing normal.
	dst2 := makeTestBuilt("canopy2", render3d.Mesh{
		Positions: []math3d.Vec3{{X: -1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2},
	}, nil)
	if _, err := scenemeshtransfer.TransferAttributes(dst2, nil, scenemesh.TransferOptions{
		Attrs:      []scenemesh.TransferAttr{scenemesh.TransferNormals},
		Mix:        0.5,
		FromSphere: true,
	}); err != nil {
		t.Fatalf("partial mix: %v", err)
	}
	// Vertex 2 is at top (0, 1, 0) relative to center (0, 0.5, 0) -> sphere normal (0,1,0), blended 50% with (0,0,1).
	wantHalf := math3d.Vec3{Y: 1, Z: 1}.Norm()
	if got2 := dst2.Drawables[0].Parts[0].Mesh.Normals[2]; got2.Sub(wantHalf).Len() > 1e-4 {
		t.Errorf("50%% blended normal = %v, want %v", got2, wantHalf)
	}
}

func TestTransferUVColorsAndMaxDist(t *testing.T) {
	srcMesh := makeUnitQuad(0)
	srcColors := []math3d.Vec4{
		{X: 1, Y: 0, Z: 0, W: 1},
		{X: 0, Y: 1, Z: 0, W: 1},
		{X: 0, Y: 0, Z: 1, W: 1},
		{X: 1, Y: 1, Z: 0, W: 1},
	}
	src := makeTestBuilt("src", srcMesh, srcColors)

	// Target has 2 close vertices (within 0.05) and 1 far vertex (at Z=2.0).
	dstMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0.02},
			{X: 1, Y: -1, Z: 0.02},
			{X: 0, Y: 0, Z: 2.0},
		},
		UVs: []math3d.Vec2{
			{X: 0.9, Y: 0.9},
			{X: 0.9, Y: 0.9},
			{X: 0.25, Y: 0.75},
		},
		Indices: []uint32{0, 1, 2},
	}
	dst := makeTestBuilt("dst", dstMesh, nil)

	rep, err := scenemeshtransfer.TransferAttributes(dst, src, scenemesh.TransferOptions{
		Attrs:   []scenemesh.TransferAttr{scenemesh.TransferUV, scenemesh.TransferColors},
		Mix:     1.0,
		MaxDist: 0.1,
	})
	if err != nil {
		t.Fatalf("TransferAttributes: %v", err)
	}
	if rep.TotalVertices != 3 || rep.MatchedVertices != 2 || rep.UnmatchedVertices != 1 {
		t.Fatalf("unexpected counts: %+v", rep)
	}

	part := dst.Drawables[0].Parts[0]
	// Vertex 0 is at (0,0) -> UV should be (0.5, 0.5).
	if math.Abs(float64(part.Mesh.UVs[0].X-0.5)) > 1e-4 || math.Abs(float64(part.Mesh.UVs[0].Y-0.5)) > 1e-4 {
		t.Errorf("v0 UV = %v, want (0.5, 0.5)", part.Mesh.UVs[0])
	}
	// Vertex 1 is at (1,-1) -> UV (1,0) and color (0,1,0,1).
	if math.Abs(float64(part.Mesh.UVs[1].X-1)) > 1e-4 || math.Abs(float64(part.Mesh.UVs[1].Y-0)) > 1e-4 {
		t.Errorf("v1 UV = %v, want (1, 0)", part.Mesh.UVs[1])
	}
	if part.VertexColors[1].Sub(math3d.Vec4{X: 0, Y: 1, Z: 0, W: 1}).Len() > 1e-4 {
		t.Errorf("v1 color = %v, want (0,1,0,1)", part.VertexColors[1])
	}
	// Vertex 2 exceeded MaxDist -> keeps its original UV (0.25, 0.75) and default white color.
	if part.Mesh.UVs[2] != (math3d.Vec2{X: 0.25, Y: 0.75}) {
		t.Errorf("unmatched v2 UV changed to %v", part.Mesh.UVs[2])
	}
	if part.VertexColors[2] != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
		t.Errorf("unmatched v2 color = %v, want white", part.VertexColors[2])
	}
}

func TestTransferValidation(t *testing.T) {
	if _, err := scenemesh.ParseTransferAttrs("normals,bogus"); err == nil {
		t.Error("expected error for unknown attribute")
	}
	attrs, err := scenemesh.ParseTransferAttrs("normals, uv, normals, colors")
	if err != nil || len(attrs) != 3 {
		t.Fatalf("ParseTransferAttrs = %v, %v", attrs, err)
	}

	q := makeTestBuilt("q", makeUnitQuad(0), nil)
	if _, err := scenemeshtransfer.TransferAttributes(q, nil, scenemesh.TransferOptions{Attrs: []scenemesh.TransferAttr{scenemesh.TransferUV}, Mix: 1, FromSphere: true}); err == nil {
		t.Error("expected error for FromSphere + UV")
	}
	if _, err := scenemeshtransfer.TransferAttributes(q, q, scenemesh.TransferOptions{Attrs: []scenemesh.TransferAttr{scenemesh.TransferColors}, Mix: 1}); err == nil {
		t.Error("expected error when source has no vertex colors")
	}
	if _, err := scenemeshtransfer.TransferAttributes(q, q, scenemesh.TransferOptions{Attrs: []scenemesh.TransferAttr{scenemesh.TransferNormals}, Mix: 1.5}); err == nil {
		t.Error("expected error for mix > 1")
	}
}
