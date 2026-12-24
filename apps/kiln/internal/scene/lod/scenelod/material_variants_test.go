package scenelod

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestMergeMaterialsKeepsVariantMappings checks that parts sharing a material are joined only when they switch to the same materials under every KHR_materials_variants variant, and that a variant material merged into an equal one follows it.
func TestMergeMaterialsKeepsVariantMappings(t *testing.T) {
	quad := func(x float32) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{{X: x}, {X: x, Z: 1}, {X: x + 1}, {X: x + 1, Z: 1}},
			Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
			Indices:   []uint32{0, 1, 2, 2, 1, 3},
		}
	}
	base := scenemodel.Material{Name: "Armor", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.5}
	red := scenemodel.Material{Name: "Armor_red", BaseColor: math3d.Vec4{X: 0.9, Y: 0.1, Z: 0.1, W: 1}, Roughness: 0.5}
	redCopy := red
	redCopy.Name = "Armor_red.001"
	blue := scenemodel.Material{Name: "Armor_blue", BaseColor: math3d.Vec4{X: 0.1, Y: 0.1, Z: 0.9, W: 1}, Roughness: 0.5}
	part := func(x float32, v scenemodel.PartVariant) scenemodel.Part {
		return scenemodel.Part{Mesh: quad(x), Material: base, MaterialID: 0, Variants: []scenemodel.PartVariant{v}}
	}
	// redCopy, the same material as red under another ID, merges into red, after which the first two parts switch alike.
	n := scene3d.NewNode("mesh")
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: n, Object: "mesh", Parts: []scenemodel.Part{
		part(0, scenemodel.PartVariant{Variant: 0, Material: red, MaterialID: 1}),
		part(2, scenemodel.PartVariant{Variant: 0, Material: redCopy, MaterialID: 3}),
		part(4, scenemodel.PartVariant{Variant: 0, Material: blue, MaterialID: 2}),
		{Mesh: quad(6), Material: red, MaterialID: 1},
		{Mesh: quad(8), Material: redCopy, MaterialID: 3},
	}}}}
	if _, err := MergeMaterials(b, MaterialMergeOptions{JoinParts: true}); err != nil {
		t.Fatal(err)
	}
	parts := b.Drawables[0].Parts
	if len(parts) != 3 {
		t.Fatalf("%d parts, want 3: the base parts that switch to red, the one that switches to blue, and the red parts", len(parts))
	}
	for i, want := range []struct {
		quads   int
		variant uint32
	}{{2, 1}, {1, 2}, {2, 0}} {
		p := parts[i]
		if got := len(p.Mesh.Indices) / 6; got != want.quads {
			t.Errorf("part %d has %d quads, want %d", i, got, want.quads)
		}
		if want.variant == 0 {
			if len(p.Variants) != 0 {
				t.Errorf("part %d variants = %+v, want none", i, p.Variants)
			}
			continue
		}
		if len(p.Variants) != 1 || p.Variants[0].MaterialID != want.variant {
			t.Errorf("part %d variants = %+v, want material %d", i, p.Variants, want.variant)
		}
	}
}
