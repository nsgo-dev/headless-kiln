package cadcompile

import (
	"math"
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

// TestDeformGroup holds that a group leans, turns and narrows as one thing, its foot where it was: each of its parts by itself would leave the roof straight on a bent wall.
func TestDeformGroup(t *testing.T) {
	compile := func(op string) *CompiledAssembly {
		t.Helper()
		doc, ds := cadcore.Parse("house.cad.yaml", []byte(`version: 1
parts:
  - name: house
    ops: [`+op+`]
    parts:
      - {name: wall, primitive: box, size: [2, 2, 2], pos: [0, 1, 0]}
      - {name: roof, primitive: box, size: [2.4, 0.4, 2.4], pos: [0, 2.2, 0]}
`))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		asm, ds := Compile(doc)
		if len(ds) > 0 || asm == nil || len(asm.Parts) != 2 {
			t.Fatal(ds)
		}
		for _, p := range asm.Parts {
			if rep := p.Mesh.CheckTopology(); !rep.Watertight || rep.Volume <= 0 {
				t.Errorf("%s: %s is not closed: %+v", op, p.Name, rep)
			}
		}
		return asm
	}
	for _, c := range []struct {
		op string
		// dx is how far the roof's middle is moved along X, and narrow its width to the 2.4 it had.
		dx, narrow float64
	}{
		{"{op: bend, axis: y, dir: x, angleDeg: 20}", 0.38, 1},
		{"{op: shear, axis: y, dir: x, amount: 0.24}", 0.53, 1},
		{"{op: taper, axis: y, factor: 0.5}", 0, 0.54},
	} {
		asm := compile(c.op)
		wall, roof := asm.Parts[0].Mesh.Bounds(), asm.Parts[1].Mesh.Bounds()
		if math.Abs(wall.Min.Y) > 0.05 {
			t.Errorf("%s: the foot is at %.3f, want it kept on the ground", c.op, wall.Min.Y)
		}
		if dx := math.Abs(roof.Min.X+roof.Max.X) / 2; math.Abs(dx-c.dx) > 0.08 {
			t.Errorf("%s: the roof moved by %.3f, want about %.2f", c.op, dx, c.dx)
		}
		if w := (roof.Max.Z - roof.Min.Z) / 2.4; math.Abs(w-c.narrow) > 0.06 {
			t.Errorf("%s: the roof is %.2f as wide as before, want %.2f", c.op, w, c.narrow)
		}
	}
	asm := compile("{op: twist, axis: y, angleDeg: 45}")
	if foot := footWidth(asm.Parts[0].Mesh); math.Abs(foot-2) > 0.02 {
		t.Errorf("the foot of a twisted group is %.3f wide, want the 2 it had", foot)
	}
}

// footWidth is how wide along X the lowest vertices of m are.
func footWidth(m *cadcore.PolyMesh) float64 {
	low, lo, hi := m.Bounds().Min.Y, math.Inf(1), math.Inf(-1)
	for _, v := range m.Verts {
		if v.Y < low+1e-6 {
			lo, hi = min(lo, v.X), max(hi, v.X)
		}
	}
	return hi - lo
}
