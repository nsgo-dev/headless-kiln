package authorbuild

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func buildTestMatSwapGLB(t *testing.T) []byte {
	t.Helper()

	makeTri := func(z float32) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: -0.5, Y: 0, Z: z},
				{X: 0.5, Y: 0, Z: z},
				{X: 0, Y: 1, Z: z},
			},
			Normals: []math3d.Vec3{
				{Z: 1},
				{Z: 1},
				{Z: 1},
			},
			UVs: []math3d.Vec2{
				{X: 0, Y: 0},
				{X: 1, Y: 0},
				{X: 0.5, Y: 1},
			},
			Indices: []uint32{0, 1, 2},
		}
	}

	n0 := scene3d.NewNode("a_handle")
	n1 := scene3d.NewNode("b_blade")
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"a_handle": n0, "b_blade": n1}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "a_handle",
				Node:   n0,
				Parts: []scenemodel.Part{
					{
						Mesh:       makeTri(0),
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:      "wood",
							BaseColor: math3d.Vec4{X: 0.4, Y: 0.2, Z: 0.1, W: 1},
							Metallic:  0.0,
							Roughness: 0.75,
							IOR:       1.5,
							AlphaMode: render3d.AlphaOpaque,
						},
					},
				},
			},
			{
				Object: "b_blade",
				Node:   n1,
				Parts: []scenemodel.Part{
					{
						Mesh:       makeTri(0.25),
						MeshID:     2,
						MaterialID: 2,
						Material: scenemodel.Material{
							Name:      "iron",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.65, W: 1},
							Metallic:  0.5,
							Roughness: 0.4,
							IOR:       1.5,
							AlphaMode: render3d.AlphaOpaque,
						},
					},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB fixture: %v", err)
	}
	return glbBytes
}

func injectBaseColorTexture(t *testing.T, glbBytes []byte) []byte {
	t.Helper()
	c, err := mswapUnpackGLB(glbBytes)
	if err != nil {
		t.Fatalf("unpack: %v", err)
	}
	mats, err := mswapParseMaterials(c.doc)
	if err != nil {
		t.Fatalf("parse materials: %v", err)
	}
	for i := range mats {
		pbr := mswapReadPBR(mats[i])
		pbr["baseColorTexture"] = json.RawMessage(`{"index":0}`)
		rawPBR, _ := json.Marshal(pbr)
		mats[i]["pbrMetallicRoughness"] = rawPBR
	}
	rawMats, _ := json.Marshal(mats)
	c.doc["materials"] = rawMats
	out, err := mswapPackGLB(c)
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	return out
}

func TestMatSwapList(t *testing.T) {
	glb := buildTestMatSwapGLB(t)
	rep, err := ListGLBMaterials(glb)
	if err != nil {
		t.Fatalf("ListGLBMaterials: %v", err)
	}
	if rep.MaterialsTotal != 2 {
		t.Fatalf("MaterialsTotal = %d, want 2", rep.MaterialsTotal)
	}
	if rep.MaterialsModified != 0 {
		t.Fatalf("MaterialsModified = %d, want 0", rep.MaterialsModified)
	}
	if len(rep.Slots) != 2 {
		t.Fatalf("len(Slots) = %d, want 2", len(rep.Slots))
	}
	if rep.Slots[0].Name != "wood" || rep.Slots[1].Name != "iron" {
		t.Fatalf("slot names = [%q, %q], want [wood, iron]", rep.Slots[0].Name, rep.Slots[1].Name)
	}
	if math.Abs(rep.Slots[0].Before.Roughness-0.75) > 1e-3 {
		t.Errorf("wood roughness = %v, want 0.75", rep.Slots[0].Before.Roughness)
	}
	if math.Abs(rep.Slots[1].Before.Metallic-0.5) > 1e-3 {
		t.Errorf("iron metallic = %v, want 0.5", rep.Slots[1].Before.Metallic)
	}
	if rep.Slots[0].Before.AlphaMode != "OPAQUE" {
		t.Errorf("wood alphaMode = %q, want OPAQUE", rep.Slots[0].Before.AlphaMode)
	}
}

func TestMatSwapSlotSelectionAndIsolation(t *testing.T) {
	glb := buildTestMatSwapGLB(t)

	// Target only "iron" by name: "wood" must remain completely untouched.
	out, rep, err := SwapGLBMaterials(glb, MatSwapOptions{
		Slot:        "iron",
		Color:       "#ff0000",
		Metallic:    0.9,
		HasMetallic: true,
	})
	if err != nil {
		t.Fatalf("SwapGLBMaterials: %v", err)
	}
	if rep.MaterialsTotal != 2 || rep.MaterialsModified != 1 {
		t.Fatalf("counts = %d/%d, want 1/2", rep.MaterialsModified, rep.MaterialsTotal)
	}
	if rep.Slots[0].Modified {
		t.Errorf("wood should not be modified")
	}
	if !rep.Slots[1].Modified {
		t.Errorf("iron should be modified")
	}
	if rep.Slots[1].After.BaseColorHex != "#ff0000" {
		t.Errorf("iron baseColorHex = %q, want #ff0000", rep.Slots[1].After.BaseColorHex)
	}
	if math.Abs(rep.Slots[1].After.Metallic-0.9) > 1e-5 {
		t.Errorf("iron metallic = %v, want 0.9", rep.Slots[1].After.Metallic)
	}
	// Verify wood before == after.
	if !reflect.DeepEqual(rep.Slots[0].Before, *rep.Slots[0].After) {
		t.Errorf("wood changed: before=%+v after=%+v", rep.Slots[0].Before, *rep.Slots[0].After)
	}

	// Round-trip through gltf.Load and verify geometry + materials.
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Materials) != 2 || len(doc.Meshes) != 2 {
		t.Fatalf("loaded meshes=%d materials=%d, want 2, 2", len(doc.Meshes), len(doc.Materials))
	}
	if math.Abs(float64(doc.Materials[1].MetallicFactor)-0.9) > 1e-4 {
		t.Errorf("loaded iron metallic = %v, want 0.9", doc.Materials[1].MetallicFactor)
	}

	// Select slot 0 by index.
	_, repIdx, err := SwapGLBMaterials(glb, MatSwapOptions{
		Slot:         "0",
		Roughness:    0.2,
		HasRoughness: true,
	})
	if err != nil {
		t.Fatalf("SwapGLBMaterials index 0: %v", err)
	}
	if repIdx.MaterialsModified != 1 || !repIdx.Slots[0].Modified || repIdx.Slots[1].Modified {
		t.Fatalf("index 0 modified flags = [%v, %v], want [true, false]", repIdx.Slots[0].Modified, repIdx.Slots[1].Modified)
	}

	// Select all via "*".
	_, repAll, err := SwapGLBMaterials(glb, MatSwapOptions{
		Slot:         "*",
		Roughness:    0.3,
		HasRoughness: true,
	})
	if err != nil {
		t.Fatalf("SwapGLBMaterials *: %v", err)
	}
	if repAll.MaterialsModified != 2 {
		t.Fatalf("wildcard modified = %d, want 2", repAll.MaterialsModified)
	}

	// Select multiple indices "0,1".
	_, repMulti, err := SwapGLBMaterials(glb, MatSwapOptions{
		Slot:           "0,1",
		DoubleSided:    true,
		HasDoubleSided: true,
	})
	if err != nil {
		t.Fatalf("SwapGLBMaterials 0,1: %v", err)
	}
	if repMulti.MaterialsModified != 2 || !repMulti.Slots[0].After.DoubleSided || !repMulti.Slots[1].After.DoubleSided {
		t.Fatalf("0,1 did not set doubleSided on both slots")
	}
}

func TestMatSwapAllPresets(t *testing.T) {
	glb := buildTestMatSwapGLB(t)

	for _, name := range MatSwapPresetNames() {
		t.Run(name, func(t *testing.T) {
			in := glb
			if name == string(MatSwapPresetClay) {
				in = injectBaseColorTexture(t, glb)
			}
			out, rep, err := SwapGLBMaterials(in, MatSwapOptions{
				Slot:   "*",
				Preset: MatSwapPreset(name),
			})
			if err != nil {
				t.Fatalf("preset %s failed: %v", name, err)
			}
			if rep.MaterialsModified != 2 {
				t.Fatalf("preset %s modified %d, want 2", name, rep.MaterialsModified)
			}
			if name != string(MatSwapPresetClay) {
				if _, err := gltf.Load(out, nil); err != nil {
					t.Fatalf("preset %s gltf.Load round-trip: %v", name, err)
				}
			}

			s0 := rep.Slots[0].After
			switch MatSwapPreset(name) {
			case MatSwapPresetGold:
				if s0.BaseColorHex != "#d9a441" || math.Abs(s0.Metallic-0.95) > 1e-4 || math.Abs(s0.Roughness-0.22) > 1e-4 {
					t.Errorf("gold state = %+v", s0)
				}
			case MatSwapPresetChrome:
				if s0.BaseColorHex != "#e6e8eb" || math.Abs(s0.Metallic-1.0) > 1e-4 || math.Abs(s0.Roughness-0.08) > 1e-4 {
					t.Errorf("chrome state = %+v", s0)
				}
			case MatSwapPresetObsidian:
				if s0.BaseColorHex != "#141418" || math.Abs(s0.Metallic-0.2) > 1e-4 || math.Abs(s0.Roughness-0.15) > 1e-4 || s0.EmissiveHex == "#000000" {
					t.Errorf("obsidian state = %+v", s0)
				}
			case MatSwapPresetHologram:
				if s0.AlphaMode != "BLEND" || !s0.DoubleSided || math.Abs(s0.Alpha-0.45) > 1e-4 || s0.EmissiveHex != "#00e5ff" {
					t.Errorf("hologram state = %+v", s0)
				}
			case MatSwapPresetClay:
				if s0.BaseColorHex != "#c8bfb4" || math.Abs(s0.Metallic) > 1e-4 || math.Abs(s0.Roughness-0.85) > 1e-4 || s0.HasBaseColorTex {
					t.Errorf("clay state = %+v", s0)
				}
			case MatSwapPresetDamaged:
				// wood starts at roughness 0.75 -> +0.3 clamped to 0.95; iron starts at 0.4 -> 0.7
				if math.Abs(s0.Roughness-0.95) > 1e-4 || math.Abs(rep.Slots[1].After.Roughness-0.7) > 1e-4 {
					t.Errorf("damaged roughness = [%v, %v], want [0.95, 0.7]", s0.Roughness, rep.Slots[1].After.Roughness)
				}
			case MatSwapPresetFrozen:
				if math.Abs(s0.Roughness-0.18) > 1e-4 || s0.EmissiveHex == "#000000" {
					t.Errorf("frozen state = %+v", s0)
				}
			case MatSwapPresetMolten:
				if s0.BaseColorHex != "#221815" || s0.EmissiveHex != "#ff4500" || math.Abs(s0.EmissiveStrength-2.0) > 1e-4 {
					t.Errorf("molten state = %+v", s0)
				}
			}
		})
	}
}

func TestMatSwapPresetExplicitOverride(t *testing.T) {
	glb := buildTestMatSwapGLB(t)
	_, rep, err := SwapGLBMaterials(glb, MatSwapOptions{
		Slot:         "iron",
		Preset:       MatSwapPresetGold,
		Roughness:    0.55,
		HasRoughness: true,
	})
	if err != nil {
		t.Fatalf("SwapGLBMaterials: %v", err)
	}
	iron := rep.Slots[1].After
	if iron.BaseColorHex != "#d9a441" || math.Abs(iron.Metallic-0.95) > 1e-4 {
		t.Errorf("gold preset fields lost: %+v", iron)
	}
	if math.Abs(iron.Roughness-0.55) > 1e-4 {
		t.Errorf("explicit roughness override failed: got %v, want 0.55", iron.Roughness)
	}
}

func TestMatSwapTintNonDestructive(t *testing.T) {
	glb := buildTestMatSwapGLB(t)
	// Tint with pure red #ff0000: green and blue channels become 0, red channel is preserved.
	out, rep, err := SwapGLBMaterials(glb, MatSwapOptions{
		Slot: "*",
		Tint: "#ff0000",
	})
	if err != nil {
		t.Fatalf("SwapGLBMaterials tint: %v", err)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	// wood had linear baseColor (0.4, 0.2, 0.1); multiplying by (1, 0, 0) yields (0.4, 0, 0).
	bc0 := doc.Materials[0].BaseColorFactor
	if math.Abs(float64(bc0.X)-0.4) > 1e-3 || bc0.Y > 1e-4 || bc0.Z > 1e-4 {
		t.Errorf("tinted wood baseColor = %v, want ~{0.4 0 0 1}", bc0)
	}
	// iron had linear baseColor (0.6, 0.6, 0.65); multiplying by (1, 0, 0) yields (0.6, 0, 0).
	bc1 := doc.Materials[1].BaseColorFactor
	if math.Abs(float64(bc1.X)-0.6) > 1e-3 || bc1.Y > 1e-4 || bc1.Z > 1e-4 {
		t.Errorf("tinted iron baseColor = %v, want ~{0.6 0 0 1}", bc1)
	}
	// Different original intensities remain distinct after tinting.
	if rep.Slots[0].After.BaseColorHex == rep.Slots[1].After.BaseColorHex {
		t.Errorf("tint collapsed distinct slots to identical hex %q", rep.Slots[0].After.BaseColorHex)
	}
}

func TestMatSwapDeterminism(t *testing.T) {
	glb := buildTestMatSwapGLB(t)
	opts := MatSwapOptions{
		Slot:                "*",
		Preset:              MatSwapPresetMolten,
		Alpha:               0.9,
		HasAlpha:            true,
		EmissiveStrength:    2.5,
		HasEmissiveStrength: true,
	}
	out1, _, err := SwapGLBMaterials(glb, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, _, err := SwapGLBMaterials(glb, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatalf("SwapGLBMaterials output is not byte-deterministic")
	}
}

// mswapBuildMaterialLessGLB builds a one-triangle GLB without materials.
func mswapBuildMaterialLessGLB(t *testing.T) []byte {
	t.Helper()
	var bin bytes.Buffer
	for _, p := range [][3]float32{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}} {
		for _, v := range p {
			_ = binary.Write(&bin, binary.LittleEndian, v)
		}
	}
	for _, i := range []uint16{0, 1, 2} {
		_ = binary.Write(&bin, binary.LittleEndian, i)
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	doc := map[string]any{
		"asset":   map[string]any{"version": "2.0"},
		"scene":   0,
		"scenes":  []map[string]any{{"nodes": []int{0}}},
		"nodes":   []map[string]any{{"mesh": 0, "name": "bare_mesh"}},
		"meshes":  []map[string]any{{"name": "bare_mesh", "primitives": []map[string]any{{"attributes": map[string]int{"POSITION": 0}, "indices": 1}}}},
		"buffers": []map[string]any{{"byteLength": bin.Len()}},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": 0, "byteLength": 36, "target": 34962},
			{"buffer": 0, "byteOffset": 36, "byteLength": 6, "target": 34963},
		},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{1, 1, 0}},
			{"bufferView": 1, "componentType": 5123, "count": 3, "type": "SCALAR"},
		},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	c := &mswapGLBContainer{extraChunks: []mswapChunk{{ChunkType: mswapChunkBIN, Data: bin.Bytes()}}}
	if err := json.Unmarshal(raw, &c.doc); err != nil {
		t.Fatal(err)
	}
	out, err := mswapPackGLB(c)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestMatSwapEnsureMaterialCreatesAndBinds gives a material-less GLB a material that the overrides then change, as the former kiln meshmatassign did.
func TestMatSwapEnsureMaterialCreatesAndBinds(t *testing.T) {
	bare := mswapBuildMaterialLessGLB(t)
	withMat, created, err := EnsureGLBMaterial(bare, "Team_Red")
	if err != nil || !created {
		t.Fatalf("EnsureGLBMaterial: created=%v err=%v", created, err)
	}
	out, rep, err := SwapGLBMaterials(withMat, MatSwapOptions{Slot: "Team_Red", Color: "#e02020", Roughness: 0.45, HasRoughness: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.MaterialsTotal != 1 || rep.MaterialsModified != 1 {
		t.Fatalf("report = %+v, want the one created material modified", rep)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Materials) != 1 || doc.Materials[0].Name != "Team_Red" || math.Abs(float64(doc.Materials[0].RoughnessFactor)-0.45) > 1e-5 {
		t.Fatalf("materials = %+v, want one Team_Red at roughness 0.45", doc.Materials)
	}
	if doc.Meshes[0].Primitives[0].Material != 0 {
		t.Fatalf("primitive material = %d, want the created material", doc.Meshes[0].Primitives[0].Material)
	}

	// A GLB with materials comes back unchanged, and the default name is "material".
	glb := buildTestMatSwapGLB(t)
	if same, created, err := EnsureGLBMaterial(glb, ""); err != nil || created || !bytes.Equal(same, glb) {
		t.Fatalf("EnsureGLBMaterial on a GLB with materials: created=%v err=%v", created, err)
	}
	named, _, err := EnsureGLBMaterial(bare, "")
	if err != nil {
		t.Fatal(err)
	}
	if listed, err := ListGLBMaterials(named); err != nil || listed.Slots[0].Name != DefaultCreatedMaterialName {
		t.Fatalf("default created material = %+v, err %v", listed.Slots, err)
	}
}

// TestMatSwapRenameAlphaCutoffAndRGBAColor covers the overrides that came from the former kiln meshmatassign.
func TestMatSwapRenameAlphaCutoffAndRGBAColor(t *testing.T) {
	out, rep, err := SwapGLBMaterials(buildTestMatSwapGLB(t), MatSwapOptions{
		Slot:           "iron",
		Rename:         "steel",
		Color:          "#ffffff80",
		AlphaMode:      "MASK",
		AlphaCutoff:    0.3,
		HasAlphaCutoff: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.MaterialsModified != 1 {
		t.Fatalf("MaterialsModified = %d, want 1", rep.MaterialsModified)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	wood, steel := doc.Materials[0], doc.Materials[1]
	if wood.Name != "wood" || steel.Name != "steel" {
		t.Fatalf("names = %q, %q, want wood and steel", wood.Name, steel.Name)
	}
	if math.Abs(float64(steel.AlphaCutoff)-0.3) > 1e-6 || math.Abs(float64(steel.BaseColorFactor.W)-128.0/255) > 1e-5 {
		t.Fatalf("steel alphaCutoff = %v, alpha = %v, want 0.3 and 128/255", steel.AlphaCutoff, steel.BaseColorFactor.W)
	}

	// -alpha wins over the alpha of a #RRGGBBAA colour.
	out, _, err = SwapGLBMaterials(buildTestMatSwapGLB(t), MatSwapOptions{Color: "#ffffff80", Alpha: 1, HasAlpha: true})
	if err != nil {
		t.Fatal(err)
	}
	if doc, err = gltf.Load(out, nil); err != nil {
		t.Fatal(err)
	}
	if doc.Materials[0].BaseColorFactor.W != 1 {
		t.Fatalf("alpha = %v, want -alpha's 1", doc.Materials[0].BaseColorFactor.W)
	}

	if _, _, err := SwapGLBMaterials(buildTestMatSwapGLB(t), MatSwapOptions{AlphaCutoff: 2, HasAlphaCutoff: true}); err == nil {
		t.Fatal("expected an error for alpha-cutoff 2")
	}
}
