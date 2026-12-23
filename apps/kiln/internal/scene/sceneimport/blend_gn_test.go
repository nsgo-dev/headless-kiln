package sceneimport

import (
	"slices"
	"testing"
)

// TestConvertBlendGeometryNodesMaterials converts blendgeo's selection fixture, whose Geometry Nodes modifiers set and replace the meshes' materials, and checks each mesh draws with the materials the modifier leaves it, as Blender 5.2 evaluates them: an empty slot draws with kiln's default material, and an index past the slots with the last.
func TestConvertBlendGeometryNodesMaterials(t *testing.T) {
	glb, _ := convertFixture(t, "../../blendgeo/testdata/sel_b52")
	_, parts := loadGLBParts(t, glb)
	for node, want := range map[string][]string{
		"SetMaterial":      {"A", "B", "C", "default"},
		"SetMaterialEmpty": {"A"},
		"SetMaterialAll":   {"B"},
		"ReplaceMaterial":  {"B", "C"},
		"DeleteFace":       {"A", "B"},
	} {
		var got []string
		for _, p := range parts[node] {
			got = append(got, p.material)
		}
		slices.Sort(got)
		if got = slices.Compact(got); !slices.Equal(got, want) {
			t.Errorf("%s draws with materials %q, want %q", node, got, want)
		}
	}
}
