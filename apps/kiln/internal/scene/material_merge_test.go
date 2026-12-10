package scene

import (
	"encoding/binary"
	"encoding/json"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TestMergeSculptMaterials checks that parts whose materials a bake made identical merge into one part holding all their triangles, named after the object, and that a part whose material still differs stays apart under its own name.
func TestMergeSculptMaterials(t *testing.T) {
	sc, paint := paintSculpt(t, paintedSculpt(), 0)
	d := sc.Built.Drawables[0]
	if len(d.Parts) != 3 {
		t.Fatalf("painted parts = %d, want 3", len(d.Parts))
	}
	tris, verts := 0, 0
	for _, p := range d.Parts {
		tris += len(p.Mesh.Indices) / 3
		verts += len(p.Mesh.Positions)
	}
	// Bake-like: every part draws one atlas material, except the last, which keeps an emissive glow.
	atlas := d.Parts[0].Material
	atlas.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	glow := atlas
	glow.Emissive = math3d.Vec3{X: 1}
	d.Parts[0].Material, d.Parts[1].Material, d.Parts[2].Material = atlas, atlas, glow

	MergeSculptMaterials(sc, &paint)
	d = sc.Built.Drawables[0]
	if len(d.Parts) != 2 || sc.Built.Materials != 2 || sc.Built.Meshes != 2 {
		t.Fatalf("merged parts = %d (%d materials, %d meshes), want 2", len(d.Parts), sc.Built.Materials, sc.Built.Meshes)
	}
	gotTris, gotVerts := 0, 0
	for _, p := range d.Parts {
		gotTris += len(p.Mesh.Indices) / 3
		gotVerts += len(p.Mesh.Positions)
		if len(p.VertexColors) != len(p.Mesh.Positions) || len(p.Mesh.Normals) != len(p.Mesh.Positions) {
			t.Errorf("part has %d positions, %d normals, %d vertex colours", len(p.Mesh.Positions), len(p.Mesh.Normals), len(p.VertexColors))
		}
		for _, ix := range p.Mesh.Indices {
			if int(ix) >= len(p.Mesh.Positions) {
				t.Fatalf("index %d past %d vertices", ix, len(p.Mesh.Positions))
			}
		}
	}
	if gotTris != tris || gotVerts != verts {
		t.Errorf("merged triangles/vertices = %d/%d, want %d/%d", gotTris, gotVerts, tris, verts)
	}
	if !slices.Equal(paint.GLBMaterialNames, []string{"beetle_default", "beetle_skin"}) {
		t.Errorf("GLB material names = %v, want [beetle_default beetle_skin]", paint.GLBMaterialNames)
	}
	if sc.MaterialNames[d.Parts[0].MaterialID] != "beetle_default" || sc.MaterialNames[d.Parts[1].MaterialID] != "beetle_skin" {
		t.Errorf("material names = %v", sc.MaterialNames)
	}

	// Once every part draws the atlas, one part remains, named after the object.
	sc, paint = paintSculpt(t, paintedSculpt(), 0)
	for i := range sc.Built.Drawables[0].Parts {
		sc.Built.Drawables[0].Parts[i].Material = atlas
	}
	MergeSculptMaterials(sc, &paint)
	if n := len(sc.Built.Drawables[0].Parts); n != 1 || !slices.Equal(paint.GLBMaterialNames, []string{"beetle"}) {
		t.Errorf("fully merged: %d parts named %v, want 1 named [beetle]", n, paint.GLBMaterialNames)
	}
}

// TestNameGLBMaterials checks that the exporter's "material_<id>" names become the given names, a repeated name taking a ".001" suffix, and that a material without a given name keeps its own.
func TestNameGLBMaterials(t *testing.T) {
	tri := scenemodel.Part{}
	tri.Mesh.Positions = []math3d.Vec3{{}, {X: 1}, {Y: 1}}
	tri.Mesh.Indices = []uint32{0, 1, 2}
	sc := WrapSculptAsScene("kit", []scenemodel.Part{tri, tri, tri})
	for i := range sc.Built.Drawables[0].Parts {
		sc.Built.Drawables[0].Parts[i].Material.BaseColor = math3d.Vec4{X: float32(i) / 3, W: 1}
	}
	glb, err := EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	named, err := NameGLBMaterials(glb, map[uint32]string{1: "brass", 2: "brass"})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Materials []struct {
			Name string `json:"name"`
		} `json:"materials"`
	}
	jLen := binary.LittleEndian.Uint32(named[12:16])
	if err := json.Unmarshal(named[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range doc.Materials {
		names = append(names, m.Name)
	}
	if !slices.Equal(names, []string{"brass", "brass.001", "material_3"}) {
		t.Errorf("names = %v, want [brass brass.001 material_3]", names)
	}
	if int(binary.LittleEndian.Uint32(named[8:12])) != len(named) {
		t.Errorf("header length %d, file %d bytes", binary.LittleEndian.Uint32(named[8:12]), len(named))
	}
}
