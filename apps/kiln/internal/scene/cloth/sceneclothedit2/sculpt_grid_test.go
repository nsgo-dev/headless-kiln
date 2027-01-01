package sceneclothedit2

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptThinDiagnostics checks that every primitive thinner than two voxels is reported on its line with the resolution that samples it, and that at that resolution it is no longer reported.
func TestSculptThinDiagnostics(t *testing.T) {
	src := []byte(`version: 1
resolution: 48
primitives:
  - shape: ellipsoid
    pos: [0, 0.15, 0]
    radii: [0.1, 0.12, 0.11]
  - shape: sphere
    pos: [0.04, 0.2, 0.105]
    radius: 0.002
`)
	doc, ds := sceneparams.ParseSculpt("head.sculpt.yaml", src)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := SculptThinDiagnostics("head.sculpt.yaml", src, f)
	if len(got) != 1 {
		t.Fatalf("got %d diagnostics, want one for the eye: %+v", len(got), got)
	}
	d := got[0]
	if d.Code != diag.CodeSculptThinFeature || d.Severity != diag.Warning || d.Field != "primitives[1]" || d.Line != 7 {
		t.Fatalf("diagnostic = %+v, want a sculpt-thin-feature warning on primitives[1] at line 7", d)
	}
	var res int
	i := strings.Index(d.Fix, "set resolution to ")
	if i < 0 {
		t.Fatalf("fix %q names no resolution", d.Fix)
	}
	if _, err := fmt.Sscanf(d.Fix[i+len("set resolution to "):], "%d", &res); err != nil {
		t.Fatalf("fix %q: %v", d.Fix, err)
	}
	f2, err := CompileSculpt(doc, res)
	if err != nil {
		t.Fatal(err)
	}
	if again := SculptThinDiagnostics("head.sculpt.yaml", src, f2); len(again) != 0 {
		t.Errorf("at the resolution %d the fix names, still %+v", res, again)
	}
	f3, err := CompileSculpt(doc, res-1)
	if err != nil {
		t.Fatal(err)
	}
	if below := SculptThinDiagnostics("head.sculpt.yaml", src, f3); len(below) != 1 {
		t.Errorf("at resolution %d, one below the fix, got %d diagnostics, want 1", res-1, len(below))
	}

	// A primitive too thin even at the finest resolution names the thickness it needs instead.
	doc.Primitives[1].Radius = 0.0001
	f4, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ds := SculptThinDiagnostics("head.sculpt.yaml", src, f4); len(ds) != 1 || !strings.Contains(ds[0].Fix, "even resolution 1024") {
		t.Errorf("diagnostics = %+v, want one whose fix names the thickness resolution 1024 needs", ds)
	}
}

// TestSculptResolutionAndTrianglesChecked checks that a resolution outside SculptMinResolution..SculptMaxResolution and a negative triangles are errors naming their key.
func TestSculptResolutionAndTrianglesChecked(t *testing.T) {
	for _, c := range []struct {
		doc   scenesculpt.SculptDoc
		field string
	}{
		{scenesculpt.SculptDoc{Version: 1, Resolution: scenesculpt.SculptMaxResolution + 1}, "resolution"},
		{scenesculpt.SculptDoc{Version: 1, Resolution: scenesculpt.SculptMinResolution - 1}, "resolution"},
		{scenesculpt.SculptDoc{Version: 1, Triangles: -1}, "triangles"},
	} {
		c.doc.Primitives = []scenesculpt.SculptPrimitive{{Shape: "sphere", Radius: 0.1}}
		_, err := CompileSculpt(&c.doc, 0)
		fe, ok := err.(*scenesculpt.SculptFieldError)
		if !ok || fe.Field != c.field {
			t.Errorf("%+v: error %v, want one on %s", c.doc, err, c.field)
		}
	}
	doc := scenesculpt.SculptDoc{Version: 1, Resolution: scenesculpt.SculptMaxResolution, Primitives: []scenesculpt.SculptPrimitive{{Shape: "sphere", Radius: 0.1}}}
	if _, err := CompileSculpt(&doc, 0); err != nil {
		t.Errorf("resolution %d: %v", scenesculpt.SculptMaxResolution, err)
	}
}

// TestSculptPrimThickness checks the width every shape is measured by, and that a horn tapering to a point from a well-sampled base is not reported thin while a capsule thin at both ends still is.
func TestSculptPrimThickness(t *testing.T) {
	doc := scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 64, Primitives: []scenesculpt.SculptPrimitive{
		{Shape: "sphere", Radius: 0.3},
		{Shape: "capsule", A: [3]float64{0, 0.25, 0}, B: [3]float64{0, 0.6, 0}, Radius: 0.08, RadiusB: 0.001},
		{Shape: "capsule", A: [3]float64{0.2, 0, 0}, B: [3]float64{0.4, 0, 0}, Radius: 0.001, RadiusB: 0.002},
		{Shape: "box", Pos: [3]float64{0, -0.3, 0}, Size: [3]float64{0.3, 0.04, 0.2}, Round: 0.005},
		{Shape: "torus", Pos: [3]float64{0, 0, 0.3}, Radius: 0.1, TubeRadius: 0.004},
		{Shape: "ellipsoid", Pos: [3]float64{0, 0, -0.3}, Radii: [3]float64{0.1, 0.03, 0.05}},
	}}
	f, err := CompileSculpt(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{0.6, 0.16, 0.004, 0.05, 0.008, 0.06} {
		if got := scenesculpt.PrimThickness(&f.Prims[i]); math.Abs(got-want) > 1e-12 {
			t.Errorf("primitives[%d] (%s) is %v thick, want %v", i, f.Prims[i].Shape, got, want)
		}
	}
	var thin []string
	for _, d := range SculptThinDiagnostics("horn.sculpt.yaml", nil, f) {
		thin = append(thin, d.Field)
	}
	if want := []string{"primitives[2]", "primitives[4]"}; !reflect.DeepEqual(thin, want) {
		t.Errorf("thin primitives %v, want %v (voxel %v)", thin, want, f.InternalVoxel)
	}
}

// TestCoarsenKeepsThinParts halves the grid of thick surfaces, stops where a thin part has coarseThinVoxels voxels across, leaves a surface alone that is too thin for its own grid, and changes nothing but the grids.
func TestCoarsenKeepsThinParts(t *testing.T) {
	doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte(`version: 1
resolution: 128
mirror: x
groups:
  - {name: ball, surface: separate, resolution: 100}
  - {name: wand, surface: separate, resolution: 120}
  - {name: hair, surface: separate, resolution: 110}
  - {name: bead, surface: separate, resolution: 40}
primitives:
  - {shape: sphere, radius: 0.5}
  - {shape: sphere, radius: 0.2, pos: [1, 0, 0], group: ball}
  - {shape: sphere, radius: 0.2, pos: [2, 0, 0], group: wand}
  - {shape: capsule, radius: 0.011, a: [2, 0.1, 0], b: [2, 0.4, 0], group: wand}
  - {shape: sphere, radius: 0.2, pos: [3, 0, 0], group: hair}
  - {shape: capsule, radius: 0.001, a: [3, 0.1, 0], b: [3, 0.4, 0], group: hair}
  - {shape: sphere, radius: 0.05, pos: [4, 0, 0], group: bead}
`))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	full, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.Coarsen()
	if f.Res != 64 || f.InternalVoxel < 1.8*full.InternalVoxel || f.Half*2 != f.Nx {
		t.Errorf("the main solid samples %d voxels of %g m, want 64 of about twice %g m, even across the mirror", f.Res, f.InternalVoxel, full.InternalVoxel)
	}
	for k, want := range []int{50, 0, 110, 40} {
		sf, was := f.Shells[k].Field, full.Shells[k].Field
		if want == 0 {
			if across := 0.022 / sf.InternalVoxel; sf.Res <= 60 || sf.Res >= 120 || across < coarseThinVoxels || across > 1.1*coarseThinVoxels {
				t.Errorf("the wand has %.2f voxels across at resolution %d, want just %d below its 120", across, sf.Res, coarseThinVoxels)
			}
			continue
		}
		if sf.Res != want || (sf.InternalVoxel == was.InternalVoxel) != (want == was.Res) {
			t.Errorf("shell %d has resolution %d and voxels of %g m, want %d, from %d and %g m", k, sf.Res, sf.InternalVoxel, want, was.Res, was.InternalVoxel)
		}
	}
	for _, p := range [][3]float64{{0.1, 0.5, 0.2}, {1.1, 0.2, 0}, {2, 0.3, 0.01}} {
		if a, b := f.SDF(p[0], p[1], p[2]), full.SDF(p[0], p[1], p[2]); a != b {
			t.Errorf("the field at %v is %g, want %g", p, a, b)
		}
	}
}
