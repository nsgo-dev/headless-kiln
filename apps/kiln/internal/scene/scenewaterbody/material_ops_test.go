package scenewaterbody

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func testTriMesh(dx, dy, dz float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: dx, Y: dy, Z: dz},
			{X: dx + 1, Y: dy, Z: dz},
			{X: dx, Y: dy + 1, Z: dz},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2},
	}
}

func makeMatOpsTestBuilt() *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)

	n1 := scene3d.NewNode("Body")
	_ = layer.AddChild(n1)
	n2 := scene3d.NewNode("Armor_Left")
	n2.SetPosition(math3d.Vec3{X: 2, Y: 0, Z: 0})
	_ = layer.AddChild(n2)
	n3 := scene3d.NewNode("Armor_Right")
	n3.SetPosition(math3d.Vec3{X: -2, Y: 0, Z: 0})
	_ = layer.AddChild(n3)

	matMetalA := scenemodel.Material{
		Name:      "Steel_A",
		BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
		Roughness: 0.35,
		Metallic:  0.9,
	}
	matMetalB := scenemodel.Material{
		Name:      "Steel_B",
		BaseColor: math3d.Vec4{X: 0.502, Y: 0.5, Z: 0.498, W: 1},
		Roughness: 0.355,
		Metallic:  0.9,
	}
	matCloth := scenemodel.Material{
		Name:        "Cloth",
		BaseColor:   math3d.Vec4{X: 0.1, Y: 0.2, Z: 0.8, W: 1},
		Roughness:   0.85,
		Metallic:    0.0,
		DoubleSided: true,
		Emissive:    math3d.Vec3{X: 2.0, Y: 1.0, Z: 0.0},
		AlphaMode:   render3d.AlphaMask,
		AlphaCutoff: 0.5,
	}

	d1 := &scenemodel.Drawable{
		Node:   n1,
		Object: "Body",
		Parts: []scenemodel.Part{
			{Mesh: testTriMesh(0, 0, 0), MeshID: 1, Material: matCloth, MaterialID: 1},
		},
	}
	d2 := &scenemodel.Drawable{
		Node:   n2,
		Object: "Armor_Left",
		Parts: []scenemodel.Part{
			{Mesh: testTriMesh(0, 0, 0), MeshID: 2, Material: matMetalA, MaterialID: 2},
		},
	}
	d3 := &scenemodel.Drawable{
		Node:   n3,
		Object: "Armor_Right",
		Parts: []scenemodel.Part{
			{Mesh: testTriMesh(0, 0, 0), MeshID: 3, Material: matMetalB, MaterialID: 3},
		},
	}

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d1, d2, d3},
		Meshes:    3,
		Materials: 3,
	}
	b.Layers = map[string]*scene3d.Node{"main": layer}
	b.Objects = map[string]*scene3d.Node{"Body": n1, "Armor_Left": n2, "Armor_Right": n3}
	return b
}

func TestMaterialOpsListAndAudit(t *testing.T) {
	b := makeMatOpsTestBuilt()
	// Attach a mock glTF model with an extra unused material slot.
	b.Models = map[string]*scenemodel.Model{
		"hero": {
			Doc: &gltf.Document{
				Materials: []gltf.Material{
					{Name: "Unused_Slot", BaseColorFactor: math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}, RoughnessFactor: 0.5},
				},
			},
		},
	}

	rep := scenelod.ListMaterials(b)
	if rep.ActiveCount != 3 {
		t.Fatalf("ActiveCount = %d, want 3", rep.ActiveCount)
	}
	if rep.UnusedCount != 1 {
		t.Fatalf("UnusedCount = %d, want 1", rep.UnusedCount)
	}
	if rep.MaterialCount != 4 {
		t.Fatalf("MaterialCount = %d, want 4", rep.MaterialCount)
	}
	if rep.DuplicateCount != 1 {
		t.Fatalf("DuplicateCount = %d, want 1", rep.DuplicateCount)
	}
	if rep.DrawCalls != 3 || rep.Triangles != 3 {
		t.Fatalf("DrawCalls=%d Triangles=%d, want 3, 3", rep.DrawCalls, rep.Triangles)
	}

	// Verify Cloth slot details.
	cloth := rep.Slots[0]
	if cloth.Name != "Cloth" || cloth.AlphaMode != "mask" || !cloth.DoubleSided || cloth.EmissiveIntensity != 2.0 {
		t.Errorf("unexpected Cloth slot: %+v", cloth)
	}
	// Verify Unused slot details.
	unused := rep.Slots[3]
	if !unused.Unused || unused.Name != "Unused_Slot" || unused.Parts != 0 {
		t.Errorf("unexpected Unused slot: %+v", unused)
	}

	joinedWarnings := strings.Join(rep.Warnings, "\n")
	if !strings.Contains(joinedWarnings, "unused material slot") {
		t.Errorf("expected unused warning, got: %v", rep.Warnings)
	}
	if !strings.Contains(joinedWarnings, "duplicate materials") {
		t.Errorf("expected duplicate warning, got: %v", rep.Warnings)
	}
}

func TestMaterialOpsMergeAndJoinParts(t *testing.T) {
	b := makeMatOpsTestBuilt()
	rep, err := scenelod.MergeMaterials(b, scenelod.MaterialMergeOptions{
		Tolerance: 0.01,
		JoinParts: true,
	})
	if err != nil {
		t.Fatalf("MergeMaterials: %v", err)
	}
	if rep.MaterialsBefore != 3 || rep.MaterialsAfter != 2 {
		t.Fatalf("Materials before=%d after=%d, want 3 -> 2", rep.MaterialsBefore, rep.MaterialsAfter)
	}
	if rep.DrawCallsBefore != 3 || rep.DrawCallsAfter != 2 {
		t.Fatalf("DrawCalls before=%d after=%d, want 3 -> 2", rep.DrawCallsBefore, rep.DrawCallsAfter)
	}
	if len(rep.MergedGroups) != 1 || rep.MergedGroups[0].Kept != "Steel_A" {
		t.Fatalf("MergedGroups = %+v, want Steel_A absorbing Steel_B", rep.MergedGroups)
	}

	// Verify the merged Armor_Left drawable now has 2 triangles (6 vertices) and preserves world X positions.
	var steelPart *scenemodel.Part
	var steelNode *scene3d.Node
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			if d.Parts[pi].Material.Name == "Steel_A" {
				steelPart = &d.Parts[pi]
				steelNode = d.Node
			}
		}
	}
	if steelPart == nil {
		t.Fatalf("Steel_A part not found after merge")
	}
	if len(steelPart.Mesh.Indices) != 6 {
		t.Fatalf("merged indices = %d, want 6", len(steelPart.Mesh.Indices))
	}
	// Vertex 3 came from Armor_Right at X=-2, transformed into Armor_Left (X=+2) local space -> X=-4.
	wm := steelNode.WorldMatrix()
	pWorld := wm.TransformPoint(steelPart.Mesh.Positions[3])
	if math.Abs(float64(pWorld.X)-(-2.0)) > 1e-4 {
		t.Errorf("transformed vertex world X = %v, want -2", pWorld.X)
	}

	// Verify GLB round-trip exports exactly 2 materials.
	glbBytes, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	gdoc, err := gltf.LoadFS(fstest.MapFS{"merged.glb": {Data: glbBytes}}, "merged.glb")
	if err != nil {
		t.Fatalf("gltf.LoadFS: %v", err)
	}
	if len(gdoc.Materials) != 2 {
		t.Fatalf("exported glTF materials = %d, want 2", len(gdoc.Materials))
	}
}

func TestMaterialOpsMergeExactToleranceZero(t *testing.T) {
	b := makeMatOpsTestBuilt()
	rep, err := scenelod.MergeMaterials(b, scenelod.MaterialMergeOptions{
		Tolerance: 0,
		JoinParts: false,
	})
	if err != nil {
		t.Fatalf("MergeMaterials: %v", err)
	}
	// Steel_A and Steel_B differ by 0.005 roughness, so tolerance 0 must keep all 3.
	if rep.MaterialsAfter != 3 {
		t.Fatalf("MaterialsAfter = %d, want 3 with tol=0", rep.MaterialsAfter)
	}
}

func TestMaterialOpsEditAndRoundTrip(t *testing.T) {
	b := makeMatOpsTestBuilt()

	tmp := t.TempDir()
	texPath := filepath.Join(tmp, "albedo.png")
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.Set(x, y, color.NRGBA{R: 180, G: 90, B: 45, A: 255})
		}
	}
	f, err := os.Create(texPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	tex, err := scenelod.LoadTextureFile(texPath)
	if err != nil {
		t.Fatalf("LoadTextureFile: %v", err)
	}

	rVal := 0.2
	mVal := 0.75
	emInt := 3.0
	ds := true
	am := render3d.AlphaBlend
	alpha := 0.5
	col := [3]float64{1, 0, 0}
	em := [3]float64{0, 1, 0}

	rep, err := scenelod.EditMaterials(b, scenelod.MaterialEditOptions{
		Match:             "Steel_*",
		BaseColor:         &col,
		BaseAlpha:         &alpha,
		Roughness:         &rVal,
		Metallic:          &mVal,
		Emissive:          &em,
		EmissiveIntensity: &emInt,
		DoubleSided:       &ds,
		AlphaMode:         &am,
		Rename:            "PaintedSteel",
		BaseColorTex:      tex,
	})
	if err != nil {
		t.Fatalf("EditMaterials: %v", err)
	}
	if len(rep.MatchedSlots) != 2 || rep.ModifiedParts != 2 {
		t.Fatalf("EditMaterials report = %+v, want 2 matched slots and 2 modified parts", rep)
	}

	// Verify GLB export reflects edits.
	glbBytes, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	gdoc, err := gltf.LoadFS(fstest.MapFS{"edited.glb": {Data: glbBytes}}, "edited.glb")
	if err != nil {
		t.Fatalf("gltf.LoadFS: %v", err)
	}
	foundEdited := false
	for _, gm := range gdoc.Materials {
		if strings.HasPrefix(gm.Name, "PaintedSteel") {
			foundEdited = true
			if math.Abs(float64(gm.RoughnessFactor)-0.2) > 1e-4 {
				t.Errorf("RoughnessFactor = %v, want 0.2", gm.RoughnessFactor)
			}
			if math.Abs(float64(gm.MetallicFactor)-0.75) > 1e-4 {
				t.Errorf("MetallicFactor = %v, want 0.75", gm.MetallicFactor)
			}
			if !gm.DoubleSided || gm.AlphaMode != gltf.AlphaBlend {
				t.Errorf("DoubleSided=%v AlphaMode=%v, want true/blend", gm.DoubleSided, gm.AlphaMode)
			}
			if gm.BaseColorTexture == nil {
				t.Errorf("expected BaseColorTexture to be embedded")
			}
		}
	}
	if !foundEdited {
		t.Fatalf("PaintedSteel material not found in exported GLB")
	}
}

func TestMaterialOpsAssignSlotAndFile(t *testing.T) {
	// 1. Assign existing slot name.
	b := makeMatOpsTestBuilt()
	rep, err := scenelod.AssignMaterial(b, scenelod.MaterialAssignOptions{
		PartPattern: "Armor_*",
		SlotName:    "Cloth",
	})
	if err != nil {
		t.Fatalf("AssignMaterial slot: %v", err)
	}
	if rep.AssignedMaterial != "Cloth" || rep.ModifiedParts != 2 {
		t.Fatalf("AssignMaterial report = %+v, want Cloth on 2 parts", rep)
	}
	if b.Materials != 1 {
		t.Fatalf("b.Materials = %d, want 1", b.Materials)
	}

	// 2. Assign external *.material.yaml file.
	tmp := t.TempDir()
	matPath := filepath.Join(tmp, "gold.material.yaml")
	yamlBody := `version: 1
type: material
baseColor: "#ffd700"
metallic: 1.0
roughness: 0.25
`
	if err := os.WriteFile(matPath, []byte(yamlBody), 0644); err != nil {
		t.Fatal(err)
	}
	mat, stem, ds, err := LoadMaterialFile(matPath)
	if err != nil {
		t.Fatalf("LoadMaterialFile: %v (ds=%v)", err, ds)
	}
	rep2, err := scenelod.AssignMaterial(b, scenelod.MaterialAssignOptions{
		PartPattern:  "Body",
		Material:     &mat,
		MaterialName: stem,
	})
	if err != nil {
		t.Fatalf("AssignMaterial file: %v", err)
	}
	if rep2.AssignedMaterial != "gold" || rep2.ModifiedParts != 1 {
		t.Fatalf("AssignMaterial file report = %+v, want gold on 1 part", rep2)
	}
	if b.Drawables[0].Parts[0].Material.Metallic != 1.0 || b.Drawables[0].Parts[0].Material.Roughness != 0.25 {
		t.Errorf("Body material = %+v, want metallic=1 roughness=0.25", b.Drawables[0].Parts[0].Material)
	}
}
