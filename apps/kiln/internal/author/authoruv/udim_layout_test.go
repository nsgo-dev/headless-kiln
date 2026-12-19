package authoruv

import (
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeMultiMaterialUDIMTestBuilt() *scenemodel.Built {
	makeQuadPart := func(matName string, matID uint32, size float32, zOff float32) scenemodel.Part {
		m := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: zOff},
				{X: size, Y: 0, Z: zOff},
				{X: size, Y: size, Z: zOff},
				{X: 0, Y: size, Z: zOff},
			},
			Normals: []math3d.Vec3{
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
			},
			UVs: []math3d.Vec2{
				{X: 0.0, Y: 0.0},
				{X: 1.0, Y: 0.0},
				{X: 1.0, Y: 1.0},
				{X: 0.0, Y: 1.0},
			},
			Indices: []uint32{0, 1, 2, 0, 2, 3},
		}
		return scenemodel.Part{
			Mesh:       m,
			MeshID:     matID,
			Material:   scenemodel.Material{Name: matName},
			MaterialID: matID,
		}
	}

	node := scene3d.NewNode("hero")
	return &scenemodel.Built{
		Objects: map[string]*scene3d.Node{"hero": node},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "hero",
				Node:   node,
				Parts: []scenemodel.Part{
					makeQuadPart("head", 0, 2.0, 0.0),
					makeQuadPart("body", 1, 1.0, 1.0),
				},
			},
		},
	}
}

func TestUDIMTileNumbering(t *testing.T) {
	id, err := UDIMTileID(0, 0)
	if err != nil || id != 1001 {
		t.Fatalf("UDIMTileID(0,0) = (%d, %v), want (1001, nil)", id, err)
	}
	id, err = UDIMTileID(9, 0)
	if err != nil || id != 1010 {
		t.Fatalf("UDIMTileID(9,0) = (%d, %v), want (1010, nil)", id, err)
	}
	id, err = UDIMTileID(0, 1)
	if err != nil || id != 1011 {
		t.Fatalf("UDIMTileID(0,1) = (%d, %v), want (1011, nil)", id, err)
	}
	if _, err := UDIMTileID(10, 0); err == nil {
		t.Fatal("expected error for tileU=10")
	}
	if _, err := UDIMTileID(0, -1); err == nil {
		t.Fatal("expected error for tileV=-1")
	}

	if got := UDIMTileForIndex(0); got != 1001 {
		t.Fatalf("UDIMTileForIndex(0) = %d, want 1001", got)
	}
	if got := UDIMTileForIndex(10); got != 1011 {
		t.Fatalf("UDIMTileForIndex(10) = %d, want 1011", got)
	}

	u, v, ok := UDIMTileCoords(1023)
	if !ok || u != 2 || v != 2 {
		t.Fatalf("UDIMTileCoords(1023) = (%d,%d,%v), want (2,2,true)", u, v, ok)
	}
	if _, _, ok := UDIMTileCoords(1000); ok {
		t.Fatal("expected UDIMTileCoords(1000) to be invalid")
	}
}

func TestPackBuiltUDIMByMaterialZeroCrossings(t *testing.T) {
	b := makeMultiMaterialUDIMTestBuilt()
	rep, err := PackBuiltUDIMLayout(b, UDIMPackOptions{
		SplitBy:  UDIMSplitMaterial,
		MaxTiles: 4,
		Margin:   0.01,
	})
	if err != nil {
		t.Fatalf("PackBuiltUDIMLayout: %v", err)
	}
	if !reflect.DeepEqual(rep.TileIDs, []int{1001, 1002}) {
		t.Fatalf("TileIDs = %v, want [1001 1002]", rep.TileIDs)
	}
	if rep.TotalIslands != 2 || rep.TotalTriangles != 4 {
		t.Fatalf("unexpected totals: %+v", rep)
	}

	// Verify part 0 ("head") UVs are strictly inside tile 1001 with margin.
	for i, uv := range b.Drawables[0].Parts[0].Mesh.UVs {
		if uv.X < 0.0099 || uv.X > 0.9901 || uv.Y < 0.0099 || uv.Y > 0.9901 {
			t.Errorf("head uv[%d] = (%v, %v) outside [0.01, 0.99]^2", i, uv.X, uv.Y)
		}
	}
	// Verify part 1 ("body") UVs are strictly inside tile 1002 with margin.
	for i, uv := range b.Drawables[0].Parts[1].Mesh.UVs {
		if uv.X < 1.0099 || uv.X > 1.9901 || uv.Y < 0.0099 || uv.Y > 0.9901 {
			t.Errorf("body uv[%d] = (%v, %v) outside [1.01, 1.99]x[0.01, 0.99]", i, uv.X, uv.Y)
		}
	}

	audit, err := AuditBuiltUDIM(b)
	if err != nil {
		t.Fatalf("AuditBuiltUDIM: %v", err)
	}
	if !audit.Passed || audit.CrossingTriangles != 0 || audit.OutOfRangeTriangles != 0 {
		t.Fatalf("expected clean UDIM audit, got %+v", audit)
	}
	if !reflect.DeepEqual(audit.TileIDs, []int{1001, 1002}) {
		t.Fatalf("audit TileIDs = %v, want [1001 1002]", audit.TileIDs)
	}
}

func TestPackBuiltUDIMEqualizeTD(t *testing.T) {
	b := makeMultiMaterialUDIMTestBuilt() // head=2m, body=1m
	rep, err := PackBuiltUDIMLayout(b, UDIMPackOptions{
		SplitBy:    UDIMSplitMaterial,
		MaxTiles:   4,
		Margin:     0.01,
		EqualizeTD: true,
	})
	if err != nil {
		t.Fatalf("PackBuiltUDIMLayout(equalize-td): %v", err)
	}
	if len(rep.Tiles) != 2 {
		t.Fatalf("got %d tiles, want 2", len(rep.Tiles))
	}
	if math.Abs(rep.Tiles[0].TexelDensity-rep.Tiles[1].TexelDensity) > 1e-3 {
		t.Fatalf("expected equalized texel density across tiles, got %.4f vs %.4f",
			rep.Tiles[0].TexelDensity, rep.Tiles[1].TexelDensity)
	}
	if math.Abs(rep.MinTexelDensity-rep.MaxTexelDensity) > 1e-3 {
		t.Fatalf("min/max TD mismatch: %.4f vs %.4f", rep.MinTexelDensity, rep.MaxTexelDensity)
	}
}

func TestPackBuiltUDIMByIslandBalanced(t *testing.T) {
	b := makeTestBuiltQuads("islands", [][4][2]float32{
		{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
	}, []float32{2.0, 2.0, 1.0, 1.0})

	rep, err := PackBuiltUDIMLayout(b, UDIMPackOptions{
		SplitBy:  UDIMSplitIsland,
		MaxTiles: 2,
		Margin:   0.01,
	})
	if err != nil {
		t.Fatalf("PackBuiltUDIMLayout(island): %v", err)
	}
	if !reflect.DeepEqual(rep.TileIDs, []int{1001, 1002}) {
		t.Fatalf("TileIDs = %v, want [1001 1002]", rep.TileIDs)
	}
	if rep.Tiles[0].Islands != 2 || rep.Tiles[1].Islands != 2 {
		t.Fatalf("expected 2 balanced islands per tile, got %+v", rep.Tiles)
	}
	audit, err := AuditBuiltUDIM(b)
	if err != nil {
		t.Fatalf("AuditBuiltUDIM: %v", err)
	}
	if !audit.Passed || audit.CrossingTriangles != 0 {
		t.Fatalf("expected clean audit after island pack, got %+v", audit)
	}
}

func TestAuditBuiltUDIMCrossingFailure(t *testing.T) {
	// Triangle spanning u = 0.8 .. 1.2 crosses the u = 1.0 integer UDIM boundary.
	node := scene3d.NewNode("seam_bug")
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0.5, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.8, Y: 0.2},
			{X: 1.2, Y: 0.2},
			{X: 1.0, Y: 0.8},
		},
		Indices: []uint32{0, 1, 2},
	}
	b := &scenemodel.Built{
		Objects: map[string]*scene3d.Node{"seam_bug": node},
		Drawables: []*scenemodel.Drawable{
			{Object: "seam_bug", Node: node, Parts: []scenemodel.Part{{Mesh: mesh}}},
		},
	}

	audit, err := AuditBuiltUDIM(b)
	if err != nil {
		t.Fatalf("AuditBuiltUDIM: %v", err)
	}
	if audit.Passed {
		t.Fatalf("expected audit to fail on boundary-crossing triangle, got %+v", audit)
	}
	if audit.CrossingTriangles != 1 {
		t.Fatalf("CrossingTriangles = %d, want 1", audit.CrossingTriangles)
	}
	if len(audit.Crossings) != 1 || audit.Crossings[0].TileFrom != 1001 || audit.Crossings[0].TileTo != 1002 {
		t.Fatalf("unexpected crossing detail: %+v", audit.Crossings)
	}

	// Exact [0,1]^2 unit quad should NOT be flagged as crossing.
	unitQuad := makeTestBuiltQuads("unit", [][4][2]float32{
		{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
	}, nil)
	unitAudit, err := AuditBuiltUDIM(unitQuad)
	if err != nil {
		t.Fatalf("AuditBuiltUDIM(unit): %v", err)
	}
	if !unitAudit.Passed || unitAudit.CrossingTriangles != 0 {
		t.Fatalf("exact [0,1]^2 quad should pass audit, got %+v", unitAudit)
	}
}

func TestSplitBuiltUDIMMeshesAndCollapseTile(t *testing.T) {
	b := makeMultiMaterialUDIMTestBuilt()
	if _, err := PackBuiltUDIMLayout(b, UDIMPackOptions{
		SplitBy:  UDIMSplitMaterial,
		MaxTiles: 4,
		Margin:   0.01,
	}); err != nil {
		t.Fatalf("PackBuiltUDIMLayout: %v", err)
	}

	// Test SplitBuiltUDIMMeshes: every tile becomes its own mesh/material normalized to [0,1]^2.
	splitBuilt, splitRep, err := SplitBuiltUDIMMeshes(b)
	if err != nil {
		t.Fatalf("SplitBuiltUDIMMeshes: %v", err)
	}
	if !reflect.DeepEqual(splitRep.TileIDs, []int{1001, 1002}) {
		t.Fatalf("split TileIDs = %v, want [1001 1002]", splitRep.TileIDs)
	}
	if len(splitBuilt.Drawables) != 2 || splitBuilt.Materials != 2 {
		t.Fatalf("expected 2 drawables & 2 materials, got drawables=%d materials=%d", len(splitBuilt.Drawables), splitBuilt.Materials)
	}
	for di, d := range splitBuilt.Drawables {
		for pi, p := range d.Parts {
			for vi, uv := range p.Mesh.UVs {
				if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
					t.Errorf("split drawable %d part %d uv[%d] = (%v,%v) not normalized to [0,1]^2", di, pi, vi, uv.X, uv.Y)
				}
			}
		}
	}
	splitAudit, err := AuditBuiltUDIM(splitBuilt)
	if err != nil {
		t.Fatalf("AuditBuiltUDIM(split): %v", err)
	}
	if !splitAudit.Passed || !reflect.DeepEqual(splitAudit.TileIDs, []int{1001}) {
		t.Fatalf("expected split meshes to audit cleanly in tile 1001, got %+v", splitAudit)
	}

	// Test CollapseBuiltUDIMTile for tile 1002.
	collapsed, colRep, err := CollapseBuiltUDIMTile(b, 1002)
	if err != nil {
		t.Fatalf("CollapseBuiltUDIMTile(1002): %v", err)
	}
	if colRep.Tile != 1002 || colRep.Triangles != 2 || colRep.DroppedTriangles != 2 {
		t.Fatalf("unexpected collapse report: %+v", colRep)
	}
	colAudit, err := AuditBuiltUDIM(collapsed)
	if err != nil {
		t.Fatalf("AuditBuiltUDIM(collapsed): %v", err)
	}
	if !colAudit.Passed || !reflect.DeepEqual(colAudit.TileIDs, []int{1001}) || colAudit.TotalTriangles != 2 {
		t.Fatalf("expected collapsed tile 1002 to normalize into 1001 with 2 tris, got %+v", colAudit)
	}

	// Collapsing an unoccupied tile returns an error.
	if _, _, err := CollapseBuiltUDIMTile(b, 1003); err == nil {
		t.Fatal("expected error collapsing empty UDIM tile 1003")
	}
}

func TestPackBuiltUDIMDeterminism(t *testing.T) {
	b1 := makeMultiMaterialUDIMTestBuilt()
	b2 := makeMultiMaterialUDIMTestBuilt()

	opts := UDIMPackOptions{
		SplitBy:    UDIMSplitMaterial,
		MaxTiles:   4,
		Margin:     0.015,
		EqualizeTD: true,
	}
	r1, err := PackBuiltUDIMLayout(b1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	r2, err := PackBuiltUDIMLayout(b2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !reflect.DeepEqual(r1, r2) {
		t.Fatalf("reports differ:\nrun1=%+v\nrun2=%+v", r1, r2)
	}
	for pi := range b1.Drawables[0].Parts {
		u1 := b1.Drawables[0].Parts[pi].Mesh.UVs
		u2 := b2.Drawables[0].Parts[pi].Mesh.UVs
		if !reflect.DeepEqual(u1, u2) {
			t.Fatalf("part %d UVs not deterministic:\n%v\n%v", pi, u1, u2)
		}
	}
}
