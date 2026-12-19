package authormeshobservatory

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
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

func mmasBuildMultiMatTestGLB(t *testing.T) []byte {
	t.Helper()
	triA := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices: []uint32{0, 1, 2},
	}
	triB := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 2, Y: 0, Z: 0},
			{X: 3, Y: 0, Z: 0},
			{X: 2, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices: []uint32{0, 1, 2},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("hero")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hero": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "hero",
				Parts: []scenemodel.Part{
					{
						Mesh:       triA,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:        "Armor_Steel",
							BaseColor:   math3d.Vec4{X: 0.2, Y: 0.3, Z: 0.4, W: 1},
							Metallic:    0.8,
							Roughness:   0.3,
							DoubleSided: false,
						},
					},
					{
						Mesh:       triB,
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:        "Cape_Cloth",
							BaseColor:   math3d.Vec4{X: 0.7, Y: 0.1, Z: 0.1, W: 1},
							Metallic:    0.0,
							Roughness:   0.9,
							DoubleSided: true,
						},
					},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	return glb
}

func mmasBuildMaterialLessGLB(t *testing.T) []byte {
	t.Helper()
	// Build a minimal valid GLB with one triangle and zero materials.
	var bin bytes.Buffer
	pos := [][3]float32{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}
	for _, p := range pos {
		for _, v := range p {
			_ = binary.Write(&bin, binary.LittleEndian, v)
		}
	}
	idx := []uint16{0, 1, 2}
	for _, i := range idx {
		_ = binary.Write(&bin, binary.LittleEndian, i)
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	binBytes := bin.Bytes()

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"mesh": 0, "name": "bare_mesh"},
		},
		"meshes": []map[string]any{
			{
				"name": "bare_mesh",
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": 0},
						"indices":    1,
					},
				},
			},
		},
		"buffers": []map[string]any{
			{"byteLength": len(binBytes)},
		},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": 0, "byteLength": 36, "target": 34962},
			{"buffer": 0, "byteOffset": 36, "byteLength": 6, "target": 34963},
		},
		"accessors": []map[string]any{
			{
				"bufferView":    0,
				"componentType": 5126,
				"count":         3,
				"type":          "VEC3",
				"min":           []float32{0, 0, 0},
				"max":           []float32{1, 1, 0},
			},
			{
				"bufferView":    1,
				"componentType": 5123,
				"count":         3,
				"type":          "SCALAR",
			},
		},
	}
	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	c := &mmasGLBContainer{
		extraChunks: []mmasChunk{{ChunkType: mmasChunkBIN, Data: binBytes}},
	}
	if err := json.Unmarshal(jsonBytes, &c.doc); err != nil {
		t.Fatalf("unmarshal doc: %v", err)
	}
	out, err := mmasPackGLB(c)
	if err != nil {
		t.Fatalf("pack glb: %v", err)
	}
	return out
}

func TestMeshMatAssignAllProperties(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hero.glb")
	outPath := filepath.Join(dir, "hero-gold.glb")
	if err := os.WriteFile(inPath, mmasBuildMultiMatTestGLB(t), 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := MeshMatAssignOptions{
		Color:               "#ff8000cc",
		Metallic:            0.95,
		SetMetallic:         true,
		Roughness:           0.2,
		SetRoughness:        true,
		Emissive:            "#00ff80",
		EmissiveStrength:    2.5,
		SetEmissiveStrength: true,
		AlphaMode:           "mask",
		AlphaCutoff:         0.35,
		SetAlphaCutoff:      true,
		DoubleSided:         true,
		SetDoubleSided:      true,
	}

	rep, err := AssignMeshMatGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("AssignMeshMatGLB: %v", err)
	}
	if rep.MaterialsTotal != 2 || rep.MaterialsModified != 2 || rep.MaterialsCreated != 0 {
		t.Fatalf("unexpected report counts: %+v", rep)
	}
	if !slices.Equal(rep.ModifiedNames, []string{"Armor_Steel", "Cape_Cloth"}) {
		t.Fatalf("unexpected ModifiedNames: %v", rep.ModifiedNames)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("parse output glb: %v", err)
	}
	if len(doc.Materials) != 2 {
		t.Fatalf("expected 2 materials, got %d", len(doc.Materials))
	}

	wantR := float32(mmasSRGBToLinear(1.0))
	wantG := float32(mmasSRGBToLinear(float64(0x80) / 255.0))
	wantB := float32(0)
	wantA := float32(float64(0xcc) / 255.0)

	for i, m := range doc.Materials {
		if math.Abs(float64(m.BaseColorFactor.X-wantR)) > 1e-4 ||
			math.Abs(float64(m.BaseColorFactor.Y-wantG)) > 1e-4 ||
			math.Abs(float64(m.BaseColorFactor.Z-wantB)) > 1e-4 ||
			math.Abs(float64(m.BaseColorFactor.W-wantA)) > 1e-4 {
			t.Fatalf("mat[%d] unexpected BaseColorFactor: %+v", i, m.BaseColorFactor)
		}
		if math.Abs(float64(m.MetallicFactor-0.95)) > 1e-5 {
			t.Fatalf("mat[%d] metallic=%v, want 0.95", i, m.MetallicFactor)
		}
		if math.Abs(float64(m.RoughnessFactor-0.2)) > 1e-5 {
			t.Fatalf("mat[%d] roughness=%v, want 0.2", i, m.RoughnessFactor)
		}
		if m.AlphaMode != gltf.AlphaMask {
			t.Fatalf("mat[%d] alphaMode=%v, want MASK", i, m.AlphaMode)
		}
		if math.Abs(float64(m.AlphaCutoff-0.35)) > 1e-5 {
			t.Fatalf("mat[%d] alphaCutoff=%v, want 0.35", i, m.AlphaCutoff)
		}
		if !m.DoubleSided {
			t.Fatalf("mat[%d] expected DoubleSided=true", i)
		}
		str, err := m.EmissiveStrength()
		if err != nil {
			t.Fatalf("mat[%d] EmissiveStrength: %v", i, err)
		}
		if math.Abs(float64(str-2.5)) > 1e-4 {
			t.Fatalf("mat[%d] emissiveStrength=%v, want 2.5", i, str)
		}
		gotEmG := float64(m.EmissiveFactor.Y * str)
		if math.Abs(gotEmG-2.5) > 1e-3 {
			t.Fatalf("mat[%d] effective emissive G=%v, want 2.5", i, gotEmG)
		}
	}
}

func TestMeshMatAssignMatchLeavesOtherMaterialsUntouched(t *testing.T) {
	inBytes := mmasBuildMultiMatTestGLB(t)
	outBytes, rep, err := AssignMeshMatBytes(inBytes, MeshMatAssignOptions{
		Match:          "armor",
		Rename:         "Armor_Gold",
		Color:          "#ffd700",
		Alpha:          0.75,
		SetAlpha:       true,
		AlphaMode:      "blend",
		DoubleSided:    true,
		SetDoubleSided: true,
	})
	if err != nil {
		t.Fatalf("AssignMeshMatBytes: %v", err)
	}
	if rep.MaterialsTotal != 2 || rep.MaterialsModified != 1 || rep.MaterialsCreated != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if !slices.Equal(rep.ModifiedNames, []string{"Armor_Gold"}) {
		t.Fatalf("unexpected ModifiedNames: %v", rep.ModifiedNames)
	}

	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("parse output glb: %v", err)
	}
	if len(doc.Materials) != 2 {
		t.Fatalf("expected 2 materials, got %d", len(doc.Materials))
	}

	armor := doc.Materials[0]
	if armor.Name != "Armor_Gold" {
		t.Fatalf("armor name=%q, want Armor_Gold", armor.Name)
	}
	if math.Abs(float64(armor.BaseColorFactor.W-0.75)) > 1e-5 {
		t.Fatalf("armor alpha=%v, want 0.75", armor.BaseColorFactor.W)
	}
	if armor.AlphaMode != gltf.AlphaBlend || !armor.DoubleSided {
		t.Fatalf("armor alphaMode=%v doubleSided=%v", armor.AlphaMode, armor.DoubleSided)
	}
	// Unspecified metallic/roughness on matched material must remain untouched!
	if math.Abs(float64(armor.MetallicFactor-0.8)) > 1e-4 || math.Abs(float64(armor.RoughnessFactor-0.3)) > 1e-4 {
		t.Fatalf("armor metallic/roughness unexpectedly changed: %v / %v", armor.MetallicFactor, armor.RoughnessFactor)
	}

	// Non-matching material must be completely untouched.
	cape := doc.Materials[1]
	if cape.Name != "Cape_Cloth" {
		t.Fatalf("cape name=%q, want Cape_Cloth", cape.Name)
	}
	if math.Abs(float64(cape.BaseColorFactor.X-0.7)) > 1e-4 ||
		math.Abs(float64(cape.BaseColorFactor.Y-0.1)) > 1e-4 ||
		math.Abs(float64(cape.BaseColorFactor.Z-0.1)) > 1e-4 ||
		math.Abs(float64(cape.BaseColorFactor.W-1.0)) > 1e-4 {
		t.Fatalf("cape BaseColorFactor changed: %+v", cape.BaseColorFactor)
	}
	if math.Abs(float64(cape.RoughnessFactor-0.9)) > 1e-4 || !cape.DoubleSided {
		t.Fatalf("cape properties changed: roughness=%v doubleSided=%v", cape.RoughnessFactor, cape.DoubleSided)
	}
}

func TestMeshMatAssignMaterialLessGLBCreatesAndBinds(t *testing.T) {
	bareGLB := mmasBuildMaterialLessGLB(t)
	// Verify input truly has zero materials.
	inDoc, err := gltf.Load(bareGLB, nil)
	if err != nil {
		t.Fatalf("parse bare glb: %v", err)
	}
	if len(inDoc.Materials) != 0 {
		t.Fatalf("expected 0 input materials, got %d", len(inDoc.Materials))
	}

	outBytes, rep, err := AssignMeshMatBytes(bareGLB, MeshMatAssignOptions{
		Rename:       "Team_Red",
		Color:        "#e02020",
		Roughness:    0.45,
		SetRoughness: true,
	})
	if err != nil {
		t.Fatalf("AssignMeshMatBytes on bare glb: %v", err)
	}
	if rep.MaterialsTotal != 1 || rep.MaterialsModified != 1 || rep.MaterialsCreated != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if !slices.Equal(rep.ModifiedNames, []string{"Team_Red"}) {
		t.Fatalf("unexpected ModifiedNames: %v", rep.ModifiedNames)
	}

	outDoc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("parse output glb: %v", err)
	}
	if len(outDoc.Materials) != 1 {
		t.Fatalf("expected 1 material, got %d", len(outDoc.Materials))
	}
	if outDoc.Materials[0].Name != "Team_Red" {
		t.Fatalf("created material name=%q, want Team_Red", outDoc.Materials[0].Name)
	}
	if math.Abs(float64(outDoc.Materials[0].RoughnessFactor-0.45)) > 1e-5 {
		t.Fatalf("created material roughness=%v, want 0.45", outDoc.Materials[0].RoughnessFactor)
	}
	if len(outDoc.Meshes) != 1 || len(outDoc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected meshes/primitives count")
	}
	if outDoc.Meshes[0].Primitives[0].Material != 0 {
		t.Fatalf("expected primitive material bound to index 0, got %d", outDoc.Meshes[0].Primitives[0].Material)
	}

	// Default name when Rename is omitted should be "material".
	outDefault, repDefault, err := AssignMeshMatBytes(bareGLB, MeshMatAssignOptions{
		Color: "#ffffff",
	})
	if err != nil {
		t.Fatalf("AssignMeshMatBytes default name: %v", err)
	}
	if repDefault.MaterialsCreated != 1 || !slices.Equal(repDefault.ModifiedNames, []string{"material"}) {
		t.Fatalf("unexpected default name report: %+v", repDefault)
	}
	docDefault, err := gltf.Load(outDefault, nil)
	if err != nil {
		t.Fatalf("parse default output: %v", err)
	}
	if docDefault.Materials[0].Name != "material" {
		t.Fatalf("default created name=%q, want material", docDefault.Materials[0].Name)
	}
}

func TestMeshMatAssignDeterminismAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")
	if err := os.WriteFile(inPath, mmasBuildMultiMatTestGLB(t), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	opts := MeshMatAssignOptions{
		Color:            "#336699",
		Metallic:         0.25,
		SetMetallic:      true,
		Roughness:        0.65,
		SetRoughness:     true,
		Emissive:         "#112233",
		EmissiveStrength: 0.5,
		DoubleSided:      false,
		SetDoubleSided:   true,
	}
	if _, err := AssignMeshMatGLB(inPath, out1, opts); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if _, err := AssignMeshMatGLB(inPath, out2, opts); err != nil {
		t.Fatalf("run 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("AssignMeshMatGLB output is not deterministic")
	}

	// Verify round-trip through scene.LoadModelFS.
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "out1.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("LoadModelFS round-trip failed: %v (ds=%+v)", err, ds)
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 {
		t.Fatalf("LoadModelFS returned empty built scene")
	}
}

func TestMeshMatAssignInvalidOptions(t *testing.T) {
	inBytes := mmasBuildMultiMatTestGLB(t)

	cases := []struct {
		name string
		opts MeshMatAssignOptions
	}{
		{
			name: "no overrides",
			opts: MeshMatAssignOptions{},
		},
		{
			name: "bad hex color short",
			opts: MeshMatAssignOptions{Color: "#12345"},
		},
		{
			name: "bad hex color chars",
			opts: MeshMatAssignOptions{Color: "#zzzzzz"},
		},
		{
			name: "bad emissive hex 8 chars",
			opts: MeshMatAssignOptions{Emissive: "#11223344"},
		},
		{
			name: "metallic negative",
			opts: MeshMatAssignOptions{Metallic: -0.1, SetMetallic: true},
		},
		{
			name: "metallic > 1",
			opts: MeshMatAssignOptions{Metallic: 1.5, SetMetallic: true},
		},
		{
			name: "roughness NaN",
			opts: MeshMatAssignOptions{Roughness: math.NaN(), SetRoughness: true},
		},
		{
			name: "alpha > 1",
			opts: MeshMatAssignOptions{Alpha: 1.1, SetAlpha: true},
		},
		{
			name: "alpha-cutoff < 0",
			opts: MeshMatAssignOptions{AlphaCutoff: -0.2, SetAlphaCutoff: true},
		},
		{
			name: "negative emissive strength",
			opts: MeshMatAssignOptions{Emissive: "#ff0000", EmissiveStrength: -1, SetEmissiveStrength: true},
		},
		{
			name: "invalid alpha mode",
			opts: MeshMatAssignOptions{AlphaMode: "translucent"},
		},
		{
			name: "non-matching filter",
			opts: MeshMatAssignOptions{Match: "nonexistent", Color: "#ffffff"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := AssignMeshMatBytes(inBytes, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
