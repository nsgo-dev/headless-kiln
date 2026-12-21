package authorbuild

import (
	"context"
	"testing"
)

// TestCADProceduralTextureMaps verifies that a *.cad.yaml material declaring a procedural PBR texture produces BaseColor, Normal, and packed ORM maps and valid glTF tangent frames after UV unwrapping.
func TestCADProceduralTextureMaps(t *testing.T) {
	src := `version: 1
name: desk_sample
materials:
  oak:
    color: '#be885c'
    roughness: 0.48
    metallic: 0
    texture:
      preset: wood
      size: 64
      scale: 2
      seed: 3
  brass:
    color: '#dfb46f'
    roughness: 0.25
    metallic: 0.9
    texture: brushed-metal
parts:
  - name: top
    primitive: box
    size: [1.2, 0.04, 0.7]
    material: oak
  - name: trim
    primitive: box
    size: [1.2, 0.02, 0.02]
    move: [0, 0.03, 0.34]
    material: brass
`
	env := &SourceEnv{Ctx: context.Background()}
	sc, _, ds, err := CompileCADWithEnv(env, "desk_sample.cad.yaml", []byte(src), nil, "", "", nil)
	if err != nil {
		t.Fatalf("CompileCADWithEnv error: %v", err)
	}
	if len(ds) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", ds)
	}
	if err := UnwrapCAD(sc); err != nil {
		t.Fatalf("UnwrapCAD error: %v", err)
	}
	if len(sc.Built.Drawables) != 2 {
		t.Fatalf("drawables = %d, want 2", len(sc.Built.Drawables))
	}
	for _, d := range sc.Built.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Material
			if m.BaseColorTexture == nil || m.BaseColorTexture.Image == nil {
				t.Errorf("%s: missing BaseColorTexture", d.Object)
			}
			if m.NormalTexture == nil || m.NormalTexture.Image == nil {
				t.Errorf("%s: missing NormalTexture", d.Object)
			}
			if m.MetallicRoughnessTexture == nil || m.MetallicRoughnessTexture.Image == nil {
				t.Errorf("%s: missing MetallicRoughnessTexture", d.Object)
			}
			if m.OcclusionTexture == nil || m.OcclusionTexture.Image == nil {
				t.Errorf("%s: missing OcclusionTexture", d.Object)
			}
			if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				t.Errorf("%s: UVs = %d, Positions = %d", d.Object, len(p.Mesh.UVs), len(p.Mesh.Positions))
			}
			if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
				t.Errorf("%s: Tangents = %d, Positions = %d", d.Object, len(p.Mesh.Tangents), len(p.Mesh.Positions))
			}
		}
	}
}
