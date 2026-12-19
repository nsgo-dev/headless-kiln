package cadcompile

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

func TestDeformYAMLCompile(t *testing.T) {
	src := `version: 1
materials:
  steel: {color: '#8899aa', metallic: 0.8, roughness: 0.3}
parts:
  - name: bent_pillar
    primitive: box
    size: [0.3, 2.0, 0.3]
    ops:
      - {op: taper, axis: y, factor: 0.7}
      - {op: twist, axis: y, angleDeg: 90, segments: 12}
      - {op: bend, axis: y, dir: x, angleDeg: 45, segments: 12}
  - name: sheared_fin
    primitive: box
    size: [0.2, 1.0, 0.4]
    move: [2, 0, 0]
    ops:
      - {op: shear, axis: y, dir: z, amount: 0.4}
  - name: lantern_cage
    primitive: box
    size: [0.8, 1.0, 0.8]
    move: [-2, 0, 0]
    ops:
      - {op: wireframe, thickness: 0.08, segments: 8, material: steel}
`
	doc, ds := cadcore.Parse("deform.cad.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatalf("Parse failed: %v", ds)
	}
	asm, ds := Compile(doc)
	if len(ds) > 0 || asm == nil {
		t.Fatalf("Compile failed: %v", ds)
	}
	if len(asm.Parts) != 3 {
		t.Fatalf("expected 3 compiled parts, got %d", len(asm.Parts))
	}
	for _, p := range asm.Parts {
		rep := p.Mesh.CheckTopology()
		if !rep.Watertight || rep.Volume <= 0 {
			t.Errorf("part %q not watertight/positive: %+v", p.Name, rep)
		}
	}
}
