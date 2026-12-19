package sceneexportglb

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeBoxMesh builds a hard-edged 24-vertex, 12-triangle unit box centered at offset with half-extents (hx, hy, hz).
// Each face has its own split vertices so island flood-fill must weld coincident positions across face seams.
func makeBoxMesh(cx, cy, cz, hx, hy, hz float32) render3d.Mesh {
	type face struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{v3(-hx, -hy, hz), v3(hx, -hy, hz), v3(hx, hy, hz), v3(-hx, hy, hz)}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{v3(hx, -hy, -hz), v3(-hx, -hy, -hz), v3(-hx, hy, -hz), v3(hx, hy, -hz)}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{v3(hx, -hy, hz), v3(hx, -hy, -hz), v3(hx, hy, -hz), v3(hx, hy, hz)}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{v3(-hx, -hy, -hz), v3(-hx, -hy, hz), v3(-hx, hy, hz), v3(-hx, hy, -hz)}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{v3(-hx, hy, hz), v3(hx, hy, hz), v3(hx, hy, -hz), v3(-hx, hy, -hz)}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{v3(-hx, -hy, -hz), v3(hx, -hy, -hz), v3(hx, -hy, hz), v3(-hx, -hy, hz)}},
	}
	var m render3d.Mesh
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i, v := range f.v {
			m.Positions = append(m.Positions, math3d.Vec3{X: v.X + cx, Y: v.Y + cy, Z: v.Z + cz})
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func appendMesh(a, b render3d.Mesh) render3d.Mesh {
	out := scenecore2.CloneMesh(a)
	base := uint32(len(out.Positions))
	out.Positions = append(out.Positions, b.Positions...)
	out.Normals = append(out.Normals, b.Normals...)
	out.UVs = append(out.UVs, b.UVs...)
	for _, ix := range b.Indices {
		out.Indices = append(out.Indices, base+ix)
	}
	return out
}

func makePartsTestBuilt() *scenemodel.Built {
	layer := scene3d.NewNode("main")

	nBody := scene3d.NewNode("Body")
	nBody.SetPosition(math3d.Vec3{X: 0, Y: 1, Z: 0})
	_ = layer.AddChild(nBody)

	nProps := scene3d.NewNode("Props")
	nProps.SetPosition(math3d.Vec3{X: 3, Y: 2, Z: 0})
	_ = layer.AddChild(nProps)

	nCape := scene3d.NewNode("Cape")
	_ = layer.AddChild(nCape)

	joint := scene3d.NewNode("Spine")
	_ = layer.AddChild(joint)

	matArmor := scenemodel.Material{
		Name:      "Armor",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.75, W: 1},
		Roughness: 0.35,
		Metallic:  0.9,
	}
	matCloth := scenemodel.Material{
		Name:      "Cloth",
		BaseColor: math3d.Vec4{X: 0.2, Y: 0.3, Z: 0.8, W: 1},
		Roughness: 0.85,
		Metallic:  0.0,
	}

	// Body: 1 island (hard-edged box)
	bodyMesh := makeBoxMesh(0, 0, 0, 0.5, 1.0, 0.5)
	// Props: 2 disconnected loose box islands in one mesh
	propsMesh := appendMesh(
		makeBoxMesh(-1, 0, 0, 0.25, 0.5, 0.25),
		makeBoxMesh(2, 1, 0, 0.5, 0.5, 0.5),
	)
	// Cape: skinned single triangle
	capeMesh := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: -1}, {X: 1, Y: 0, Z: -1}, {X: 0.5, Y: 1, Z: -1}},
		Normals:   []math3d.Vec3{{Z: -1}, {Z: -1}, {Z: -1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0.5, Y: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	skin := &scenemodel.Skin{
		Name:        "rig",
		Joints:      []*scene3d.Node{joint},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity()},
	}
	capePartSkin := &scenemodel.PartSkin{
		Joints:  [][4]uint16{{0}, {0}, {0}},
		Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}},
	}

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"Body": nBody, "Props": nProps, "Cape": nCape},
		Skins:   []*scenemodel.Skin{skin},
		Drawables: []*scenemodel.Drawable{
			{Node: nBody, Object: "Body", Parts: []scenemodel.Part{{Mesh: bodyMesh, MeshID: 1, Material: matArmor, MaterialID: 1}}},
			{Node: nProps, Object: "Props", Parts: []scenemodel.Part{{Mesh: propsMesh, MeshID: 2, Material: matArmor, MaterialID: 1}}},
			{Node: nCape, Object: "Cape", Skin: skin, Parts: []scenemodel.Part{{Mesh: capeMesh, MeshID: 3, Material: matCloth, MaterialID: 2, Skin: capePartSkin}}},
		},
		Meshes:    3,
		Materials: 2,
	}
}

func TestPartsList(t *testing.T) {
	b := makePartsTestBuilt()
	rep := scenescatter.ListParts(b)

	if rep.PartCount != 3 || rep.DrawableCount != 3 {
		t.Fatalf("counts = parts:%d drawables:%d, want 3, 3", rep.PartCount, rep.DrawableCount)
	}
	if rep.TotalIslands != 4 {
		t.Errorf("totalIslands = %d, want 4 (1 + 2 + 1)", rep.TotalIslands)
	}
	if rep.TotalTriangles != 12+24+1 {
		t.Errorf("totalTriangles = %d, want 37", rep.TotalTriangles)
	}
	if rep.Parts[0].Name != "Body" || rep.Parts[0].Material != "Armor" || rep.Parts[0].Islands != 1 || rep.Parts[0].Skinned {
		t.Errorf("part[0] = %+v", rep.Parts[0])
	}
	if rep.Parts[1].Name != "Props" || rep.Parts[1].Material != "Armor" || rep.Parts[1].Islands != 2 || rep.Parts[1].Skinned {
		t.Errorf("part[1] = %+v", rep.Parts[1])
	}
	if rep.Parts[2].Name != "Cape" || rep.Parts[2].Material != "Cloth" || rep.Parts[2].Islands != 1 || !rep.Parts[2].Skinned {
		t.Errorf("part[2] = %+v", rep.Parts[2])
	}
	if rep.WorldBounds == nil {
		t.Fatal("expected non-nil WorldBounds")
	}
}

func TestPartsSplitByPartAndMaterial(t *testing.T) {
	b := makePartsTestBuilt()

	pieces, rep, err := scenemesh.SplitParts(b, scenescatter.PartsSplitOptions{By: scenescatter.PartsSplitByPart, CenterPivot: scenescatter.PartsSplitPivotNone})
	if err != nil {
		t.Fatalf("SplitParts(part): %v", err)
	}
	if len(pieces) != 3 || rep.PieceCount != 3 {
		t.Fatalf("piece count = %d, want 3", len(pieces))
	}
	for _, p := range pieces {
		if _, err := EncodeGLBFull(p.Built, nil); err != nil {
			t.Errorf("EncodeGLBFull(%s): %v", p.Info.Name, err)
		}
	}

	matPieces, matRep, err := scenemesh.SplitParts(b, scenescatter.PartsSplitOptions{By: scenescatter.PartsSplitByMaterial, CenterPivot: scenescatter.PartsSplitPivotNone})
	if err != nil {
		t.Fatalf("SplitParts(material): %v", err)
	}
	if len(matPieces) != 2 || matRep.PieceCount != 2 {
		t.Fatalf("material piece count = %d, want 2", len(matPieces))
	}
	if matPieces[0].Info.Name != "Armor" || matPieces[0].Info.Triangles != 36 {
		t.Errorf("matPieces[0] = %+v, want Armor with 36 tris", matPieces[0].Info)
	}
	if matPieces[1].Info.Name != "Cloth" || matPieces[1].Info.Triangles != 1 || !matPieces[1].Info.Skinned {
		t.Errorf("matPieces[1] = %+v, want Cloth with 1 tri skinned", matPieces[1].Info)
	}
}

func TestPartsSplitByIslandAndPivot(t *testing.T) {
	b := makePartsTestBuilt()

	// Bottom-center pivot
	pieces, rep, err := scenemesh.SplitParts(b, scenescatter.PartsSplitOptions{By: scenescatter.PartsSplitByIsland, CenterPivot: scenescatter.PartsSplitPivotBottom})
	if err != nil {
		t.Fatalf("SplitParts(island, bottom): %v", err)
	}
	if len(pieces) != 4 || rep.PieceCount != 4 {
		t.Fatalf("island piece count = %d, want 4", len(pieces))
	}
	for _, p := range pieces {
		if p.Info.Bounds == nil {
			t.Fatalf("piece %s has nil bounds", p.Info.Name)
		}
		cx := 0.5 * (p.Info.Bounds.Min[0] + p.Info.Bounds.Max[0])
		cz := 0.5 * (p.Info.Bounds.Min[2] + p.Info.Bounds.Max[2])
		minY := p.Info.Bounds.Min[1]
		if math.Abs(cx) > 1e-4 || math.Abs(cz) > 1e-4 || math.Abs(minY) > 1e-4 {
			t.Errorf("piece %s bottom-pivot bounds = %+v (cx=%g minY=%g cz=%g)", p.Info.Name, p.Info.Bounds, cx, minY, cz)
		}
		if _, err := EncodeGLBFull(p.Built, nil); err != nil {
			t.Errorf("EncodeGLBFull(%s): %v", p.Info.Name, err)
		}
	}

	// Bounds-center pivot
	centerPieces, _, err := scenemesh.SplitParts(b, scenescatter.PartsSplitOptions{By: scenescatter.PartsSplitByIsland, CenterPivot: scenescatter.PartsSplitPivotCenter})
	if err != nil {
		t.Fatalf("SplitParts(island, center): %v", err)
	}
	for _, p := range centerPieces {
		cx := 0.5 * (p.Info.Bounds.Min[0] + p.Info.Bounds.Max[0])
		cy := 0.5 * (p.Info.Bounds.Min[1] + p.Info.Bounds.Max[1])
		cz := 0.5 * (p.Info.Bounds.Min[2] + p.Info.Bounds.Max[2])
		if math.Abs(cx) > 1e-4 || math.Abs(cy) > 1e-4 || math.Abs(cz) > 1e-4 {
			t.Errorf("piece %s center-pivot bounds = %+v (center=[%g,%g,%g])", p.Info.Name, p.Info.Bounds, cx, cy, cz)
		}
	}
}

func TestPartsMergeAndJoinSameMaterial(t *testing.T) {
	mkSingle := func(name string, x float32, mat scenemodel.Material) *scenemodel.Built {
		layer := scene3d.NewNode("main")
		n := scene3d.NewNode(name)
		n.SetPosition(math3d.Vec3{X: x, Y: 0, Z: 0})
		_ = layer.AddChild(n)
		return &scenemodel.Built{
			Layers:    map[string]*scene3d.Node{"main": layer},
			Objects:   map[string]*scene3d.Node{name: n},
			Drawables: []*scenemodel.Drawable{{Node: n, Object: name, Parts: []scenemodel.Part{{Mesh: makeBoxMesh(0, 0, 0, 0.5, 0.5, 0.5), MeshID: 1, Material: mat, MaterialID: 1}}}},
			Meshes:    1,
			Materials: 1,
		}
	}

	steel := scenemodel.Material{Name: "Steel", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}, Roughness: 0.3, Metallic: 0.9}
	gold := scenemodel.Material{Name: "Gold", BaseColor: math3d.Vec4{X: 0.9, Y: 0.7, Z: 0.2, W: 1}, Roughness: 0.25, Metallic: 1.0}

	inputs := []scenescatter.MergePartInput{
		{Name: "left", Built: mkSingle("Pillar", -2, steel)},
		{Name: "right", Built: mkSingle("Pillar", 2, steel)},
		{Name: "crown", Built: mkSingle("Crown", 0, gold)},
	}

	// Without join-same-material
	merged, rep, err := scenemesh.MergeParts(inputs, scenescatter.PartsMergeOptions{JoinSameMaterial: false})
	if err != nil {
		t.Fatalf("MergeParts(no-join): %v", err)
	}
	if rep.PartsBefore != 3 || rep.PartsAfter != 3 || rep.TotalTriangles != 36 {
		t.Errorf("no-join report = %+v", rep)
	}
	if _, err := EncodeGLBFull(merged, nil); err != nil {
		t.Fatalf("EncodeGLBFull(no-join): %v", err)
	}

	// With join-same-material
	joined, jrep, err := scenemesh.MergeParts(inputs, scenescatter.PartsMergeOptions{JoinSameMaterial: true})
	if err != nil {
		t.Fatalf("MergeParts(join): %v", err)
	}
	if jrep.PartsBefore != 3 || jrep.PartsAfter != 2 || jrep.MaterialsAfter != 2 || jrep.TotalTriangles != 36 {
		t.Errorf("join report = %+v, want parts 3->2, mats 2, tris 36", jrep)
	}
	if jrep.WorldBounds == nil || math.Abs(jrep.WorldBounds.Min[0]-(-2.5)) > 1e-4 || math.Abs(jrep.WorldBounds.Max[0]-2.5) > 1e-4 {
		t.Errorf("join world bounds = %+v, want X in [-2.5, 2.5]", jrep.WorldBounds)
	}
	if _, err := EncodeGLBFull(joined, nil); err != nil {
		t.Fatalf("EncodeGLBFull(join): %v", err)
	}
}

func TestPartsFilter(t *testing.T) {
	b := makePartsTestBuilt()

	kept, rep, err := scenemesh.FilterParts(b, scenescatter.PartsFilterOptions{Keep: []string{"Body", "Cape"}})
	if err != nil {
		t.Fatalf("FilterParts(keep): %v", err)
	}
	if rep.PartsBefore != 3 || rep.PartsAfter != 2 || len(rep.Dropped) != 1 || rep.Dropped[0] != "Props" {
		t.Errorf("keep report = %+v", rep)
	}
	if len(b.Drawables) != 3 {
		t.Errorf("source built scene was mutated: len(Drawables) = %d", len(b.Drawables))
	}
	if _, err := EncodeGLBFull(kept, nil); err != nil {
		t.Fatalf("EncodeGLBFull(kept): %v", err)
	}

	dropped, drep, err := scenemesh.FilterParts(b, scenescatter.PartsFilterOptions{Drop: []string{"Props", "Cape"}})
	if err != nil {
		t.Fatalf("FilterParts(drop): %v", err)
	}
	if drep.PartsAfter != 1 || drep.Kept[0] != "Body" {
		t.Errorf("drop report = %+v", drep)
	}
	if _, err := EncodeGLBFull(dropped, nil); err != nil {
		t.Fatalf("EncodeGLBFull(dropped): %v", err)
	}

	if _, _, err := scenemesh.FilterParts(b, scenescatter.PartsFilterOptions{Keep: []string{"NonExistent*"}}); err == nil {
		t.Errorf("expected error when filter removes all parts")
	}
}
