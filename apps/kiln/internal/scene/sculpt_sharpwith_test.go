package scene

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

// seamSculpt is a body with a smooth lump, and a box that joins the body over k but names it in sharpWith, so the box meets the body at a hard seam and the lump, written before the body, at a smooth one; %s holds the box's extra keys.
const seamSculpt = `version: 1
resolution: 56
smoothness: 0.04
primitives:
  - name: lump
    shape: sphere
    pos: [0.45, 0, 0]
    radius: 0.12
  - name: body
    shape: sphere
    pos: [0, 0, 0]
    radius: 0.3
  - shape: box
    pos: [0.3, 0.25, 0]
    size: [0.3, 0.2, 0.2]
%s`

// TestSculptSharpWithSeam checks that sharpWith joins a primitive with a hard seam to the primitives it names only: on the box's seam with the body the field is the hard union, so the seam's points are on the surface, while where the box meets the lump alone it keeps its k and swells the surface; that the mesher creases only the cells near both surfaces, fewer than sharp: true creases on the box's own edges too; and that the sparse extraction matches the dense sweep.
func TestSculptSharpWithSeam(t *testing.T) {
	seam := detailSculpt(t, fmt.Sprintf(seamSculpt, "    sharpWith: [body]\n"), 0)
	smooth := detailSculpt(t, fmt.Sprintf(seamSculpt, ""), 0)
	// A point where the box's bottom face (y = 0.15) meets the body's sphere, far from the lump.
	z := 0.05
	x := math.Sqrt(0.09 - 0.15*0.15 - z*z)
	if x < 0.15 || x > 0.45 {
		t.Fatalf("seam point x %v outside the box", x)
	}
	if d := seam.SDF(x, 0.15, z); math.Abs(d) > 1e-9 {
		t.Errorf("on the box's seam with the body the field is %v, want 0 for a hard union", d)
	}
	if d := smooth.SDF(x, 0.15, z); d > -1e-3 {
		t.Errorf("without sharpWith the smooth union there is %v, want swollen below 0", d)
	}
	// Where the box meets only the lump, both fields keep the box's k.
	px, py, pz := 0.45, 0.15, 0.0
	if a, b := seam.SDF(px, py, pz), smooth.SDF(px, py, pz); a != b {
		t.Errorf("at the box's join with the lump the field is %v with sharpWith and %v without, want the same smooth join", a, b)
	}
	_, _, ext, err := seam.PolygonizeStats()
	if err != nil {
		t.Fatal(err)
	}
	all := detailSculpt(t, fmt.Sprintf(seamSculpt, "    sharp: true\n    k: 0\n"), 0)
	_, _, extAll, err := all.PolygonizeStats()
	if err != nil {
		t.Fatal(err)
	}
	if ext.FeatureVertices == 0 || ext.FeatureVertices >= extAll.FeatureVertices {
		t.Errorf("sharpWith placed %d feature vertices and sharp with k 0 %d, want some on the seam and fewer than on every edge", ext.FeatureVertices, extAll.FeatureVertices)
	}
	got, gotBox, gotErr := seam.Polygonize()
	want, wantBox, _, wantErr := densePolygonize(seam)
	if gotErr != nil || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || !reflect.DeepEqual(got, want) || gotBox != wantBox {
		t.Fatalf("sparse extraction (%v, %d vertices) differs from the dense sweep (%v, %d vertices)", gotErr, len(got.Positions), wantErr, len(want.Positions))
	}
	// The shape weights follow the same seam: the box owns the surface right above it.
	w := make([]float64, seam.Primitives())
	seam.shapeBlend(x, 0.152, z, w)
	if w[2] != 1 {
		t.Errorf("just above the seam the box holds %v of the surface, want all of it across a hard seam", w[2])
	}
}

// TestSculptSharpWithGroupsAndRepeats checks seams inside a blend group and to every copy of a repeat, which also match the dense sweep.
func TestSculptSharpWithGroupsAndRepeats(t *testing.T) {
	f := detailSculpt(t, `version: 1
resolution: 48
smoothness: 0.05
mirror: x
groups:
  - name: g
primitives:
  - {name: base, shape: box, size: [0.6, 0.1, 0.4]}
  - name: studs
    shape: sphere
    pos: [0.2, 0.05, -0.1]
    radius: 0.05
    repeat: {count: 3, offset: [0, 0, 0.1]}
  - {shape: capsule, a: [0.05, 0.05, -0.2], b: [0.05, 0.05, 0.2], radius: 0.04, sharpWith: [base, studs]}
  - {name: arm, shape: capsule, a: [0, 0.3, 0], b: [0.3, 0.4, 0], radius: 0.05, group: g}
  - {shape: sphere, pos: [0.3, 0.4, 0], radius: 0.08, group: g, sharpWith: [arm]}
`, 0)
	if n := len(f.prims[4].pairs); n != 4 {
		t.Fatalf("the capsule pairs with %d primitives, want the base and the 3 copies of the studs", n)
	}
	got, gotBox, gotErr := f.Polygonize()
	want, wantBox, _, wantErr := densePolygonize(f)
	if gotErr != nil || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || !reflect.DeepEqual(got, want) || gotBox != wantBox {
		t.Fatalf("sparse extraction (%v, %d vertices) differs from the dense sweep (%v, %d vertices)", gotErr, len(got.Positions), wantErr, len(want.Positions))
	}
}

// TestSculptSharpWithErrors checks every refused sharpWith, on its entry's line.
func TestSculptSharpWithErrors(t *testing.T) {
	head := "version: 1\ngroups:\n  - name: g\nprimitives:\n  - {name: a, shape: sphere, radius: 0.3}\n  - {name: p, shape: sphere, op: paint, color: '#ff0000', radius: 0.1}\n  - {name: m, shape: sphere, radius: 0.1, group: g}\n"
	for _, c := range []struct {
		name, prim, field, msg string
	}{
		{"unknown", "  - {shape: box, size: [0.1, 0.1, 0.1], sharpWith: [nope]}", "primitives[3].sharpWith[0]", "no primitive is named"},
		{"itself", "  - {name: b, shape: box, size: [0.1, 0.1, 0.1], sharpWith: [b]}", "primitives[3].sharpWith[0]", "join itself"},
		{"later", "  - {name: b, shape: box, size: [0.1, 0.1, 0.1], sharpWith: [c]}\n  - {name: c, shape: sphere, radius: 0.1}", "primitives[3].sharpWith[0]", "written after"},
		{"paint", "  - {shape: box, size: [0.1, 0.1, 0.1], sharpWith: [p]}", "primitives[3].sharpWith[0]", "is a paint"},
		{"other group", "  - {shape: box, size: [0.1, 0.1, 0.1], sharpWith: [m]}", "primitives[3].sharpWith[0]", "another blend group"},
		{"on a paint", "  - {shape: box, op: paint, color: '#00ff00', size: [0.1, 0.1, 0.1], sharpWith: [a]}", "primitives[3].sharpWith", "no seam"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := []byte(head + c.prim + "\n")
			doc, ds := ParseSculpt("t.sculpt.yaml", data)
			if len(ds) > 0 {
				t.Fatalf("parse: %v", ds)
			}
			_, err := CompileSculpt(doc, 0)
			if err == nil {
				t.Fatal("compiled")
			}
			d := SculptDiagnostic("t.sculpt.yaml", data, err)
			if d.Field != c.field || !strings.Contains(d.Message, c.msg) || d.Line != 8 {
				t.Fatalf("got %s (field %q, line %d), want field %q on line 8 mentioning %q", d.Message, d.Field, d.Line, c.field, c.msg)
			}
		})
	}
}

// TestSculptSharpLensRim checks that sharp keeps a crease inside a single primitive where its own surface has one: the knife rim of a lens tube with edge 0, which a smooth extraction rounds.
func TestSculptSharpLensRim(t *testing.T) {
	body := "version: 1\nresolution: 64\nprimitives:\n  - shape: tube\n    from: [0, 0, 0]\n    to: [0.5, 0, 0]\n    radius: 0.03\n    width: 0.1\n    section: lens\n    edge: 0\n%s"
	_, _, sharp, err := detailSculpt(t, fmt.Sprintf(body, "    sharp: true\n"), 0).PolygonizeStats()
	if err != nil {
		t.Fatal(err)
	}
	_, _, plain, err := detailSculpt(t, fmt.Sprintf(body, ""), 0).PolygonizeStats()
	if err != nil {
		t.Fatal(err)
	}
	if sharp.FeatureVertices < 64 || plain.FeatureVertices != 0 {
		t.Fatalf("%d feature vertices with sharp and %d without, want the rims creased with sharp only", sharp.FeatureVertices, plain.FeatureVertices)
	}
}
