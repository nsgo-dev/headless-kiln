package authorbuild

import (
	"context"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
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

// TestCADBakeAOWithProceduralTexture verifies authorbuild.BakeCADAO composites geometric crevice AO
// into both procedural ORM textures and untextured CAD materials.
func TestCADBakeAOWithProceduralTexture(t *testing.T) {
	src := `version: 1
name: alcove_sample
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
  steel:
    color: '#9aa0a6'
    roughness: 0.35
    metallic: 1
parts:
  - name: cabinet
    primitive: box
    size: [1.0, 1.0, 0.8]
    material: oak
    ops:
      - op: subtract
        part:
          primitive: box
          size: [0.6, 0.6, 0.5]
          move: [0, 0, 0.25]
  - name: shelf
    primitive: box
    size: [0.55, 0.05, 0.4]
    move: [0, 0, 0.15]
    material: steel
`
	env := &SourceEnv{Ctx: context.Background()}
	sc, _, ds, err := CompileCADWithEnv(env, "alcove_sample.cad.yaml", []byte(src), nil, "", "", nil)
	if err != nil {
		t.Fatalf("CompileCADWithEnv error: %v", err)
	}
	if len(ds) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", ds)
	}
	if err := UnwrapCAD(sc); err != nil {
		t.Fatalf("UnwrapCAD error: %v", err)
	}
	res, err := BakeCADAO(context.Background(), sc, sceneproject.CADBakeAOOptions{Size: 64, Samples: 16, Distance: 0.4})
	if err != nil {
		t.Fatalf("BakeCADAO error: %v", err)
	}
	if res.Parts != 2 || res.MinAO >= 0.6 {
		t.Fatalf("expected crevice AO across 2 parts with minAO < 0.6, got %+v", res)
	}
	cabMat := sc.Built.Drawables[0].Parts[0].Material
	if cabMat.BaseColorTexture == nil || cabMat.NormalTexture == nil || cabMat.MetallicRoughnessTexture == nil || cabMat.OcclusionTexture != cabMat.MetallicRoughnessTexture {
		t.Fatalf("cabinet lost procedural PBR/ORM texture binding after BakeCADAO")
	}
	shelfMat := sc.Built.Drawables[1].Parts[0].Material
	if shelfMat.OcclusionTexture == nil || shelfMat.MetallicRoughnessTexture != nil {
		t.Fatalf("untextured shelf should have OcclusionTexture without MetallicRoughnessTexture")
	}
	if shelfMat.Roughness != 0.35 || shelfMat.Metallic != 1 {
		t.Fatalf("untextured shelf scalar factors changed: rough=%v metal=%v", shelfMat.Roughness, shelfMat.Metallic)
	}
}
