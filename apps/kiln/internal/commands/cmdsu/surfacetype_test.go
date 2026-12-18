package cmdsu

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// surfacetypeTestGLB writes a GLB with materials Metal_Rail, Wood_Crate and an unnamed one, and a collider node built from the crate.
func surfacetypeTestGLB(t *testing.T, dir string) string {
	t.Helper()
	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"materials": []any{
			map[string]any{"name": "Metal_Rail"},
			map[string]any{"name": "Wood_Crate", "pbrMetallicRoughness": map[string]any{"metallicFactor": 0}},
			map[string]any{"pbrMetallicRoughness": map[string]any{"metallicFactor": 0}},
		},
		"accessors": []any{map[string]any{"componentType": 5123, "count": 3, "type": "SCALAR"}},
		"meshes": []any{
			map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{}, "indices": 0, "material": 0}}},
			map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{}, "indices": 0, "material": 1}}},
			map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{}, "indices": 0, "material": 2}}},
		},
		"nodes": []any{
			map[string]any{"name": "Rail", "mesh": 0},
			map[string]any{"name": "Crate", "mesh": 1},
			map[string]any{"name": "Blob", "mesh": 2},
			map[string]any{"name": "Crate-convcolonly", "mesh": 1},
		},
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	var glb []byte
	glb = binary.LittleEndian.AppendUint32(glb, 0x46546C67)
	glb = binary.LittleEndian.AppendUint32(glb, 2)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(20+len(jb)))
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(jb)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x4E4F534A)
	glb = append(glb, jb...)
	p := filepath.Join(dir, "props.glb")
	if err := os.WriteFile(p, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSurfacetypeCLI(t *testing.T) {
	dir := t.TempDir()
	glb := surfacetypeTestGLB(t, dir)
	out := filepath.Join(dir, "out", "props.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"surfacetype", "-auto", "-map", "Wood_*=plastic", "-engine", "unity,godot", "-json", "-o", out, glb}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc surfacetypeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || len(doc.Materials) != 3 || doc.Materials[0].Surface != "metal" || doc.Materials[1].Surface != "plastic" || doc.Materials[2].Surface != "default" || len(doc.Warnings) != 1 {
		t.Fatalf("doc = %s", stdout.String())
	}
	if len(doc.Colliders) != 1 || doc.Colliders[0].Surface != "plastic" || doc.Colliders[0].Source != "Crate" {
		t.Fatalf("colliders = %+v", doc.Colliders)
	}
	for _, p := range []string{"unity/PhysicMaterials/PM_Plastic.physicMaterial", "unity/props_surfaces.json", "godot/physics/metal.tres", "godot/props_surfaces.json"} {
		if _, err := os.Stat(filepath.Join(dir, "out", p)); err != nil {
			t.Error(err)
		}
	}

	stdout.Reset()
	if code := Run([]string{"surfacetype", "-auto", "-engine", "unreal", "-out-dir", filepath.Join(dir, "engines"), "-o", out, glb}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("unreal exit %d, stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("warning: material 2 (unnamed)")) || !bytes.Contains(stdout.Bytes(), []byte("DefaultEngine.ini")) {
		t.Fatalf("text output:\n%s", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "engines", "unreal", "props_surfaces.py")); err != nil {
		t.Error(err)
	}
}

func TestSurfacetypeUsageErrors(t *testing.T) {
	dir := t.TempDir()
	glb := surfacetypeTestGLB(t, dir)
	out := filepath.Join(dir, "o.glb")
	types := filepath.Join(dir, "types.yaml")
	if err := os.WriteFile(types, []byte("metal: {restitution: 3}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"surfacetype", "-o", out, glb},
		{"surfacetype", "-auto", glb},
		{"surfacetype", "-auto", "-o", out},
		{"surfacetype", "-map", "Wood_*", "-o", out, glb},
		{"surfacetype", "-map", "Wood_*=lava", "-o", out, glb},
		{"surfacetype", "-auto", "-engine", "cryengine", "-o", out, glb},
		{"surfacetype", "-auto", "-scene", "x.scene.yaml", "-o", out, glb},
		{"surfacetype", "-auto", "-types", types, "-o", out, glb},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}
