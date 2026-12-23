package blend

import (
	"encoding/json"
	"os"
	"testing"
)

// TestAbsoluteKeysRead reads the absolute shape key fixture (testdata/gen/make_abskeys_fixtures.py): the interpolations are numbered as Blender 5.2 numbers them, each mesh has its keys at frames 10 apart and its evaluation time, and nothing is reported.
func TestAbsoluteKeysRead(t *testing.T) {
	raw, err := os.ReadFile("testdata/deform/abskeys_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct{ Interpolation map[string]int }
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"KEY_LINEAR": keyLinear, "KEY_CARDINAL": keyCardinal, "KEY_BSPLINE": keyBSpline, "KEY_CATMULL_ROM": keyCatmullRom}
	for id, n := range g.Interpolation {
		if w, ok := want[id]; !ok || w != n {
			t.Errorf("%s is %d in Blender, %d here", id, n, w)
		}
	}
	data, err := os.ReadFile("testdata/deform/abskeys_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Warnings) > 0 {
		t.Errorf("reported %+v", sc.Warnings)
	}
	m := findObject(t, sc, "AbsMixed").Mesh
	if !m.AbsoluteKeys || m.EvalTime != 27.5 || len(m.ShapeKeys) != 5 {
		t.Fatalf("absolute %v at %g with %d keys, want absolute at 27.5 with 5", m.AbsoluteKeys, m.EvalTime, len(m.ShapeKeys))
	}
	for i, k := range m.ShapeKeys {
		if d := k.Frame - float64(10*i); d > 1e-5 || d < -1e-5 {
			t.Errorf("key %s at frame %g, want %d", k.Name, k.Frame, 10*i)
		}
	}
	if k := m.ShapeKeys[2]; k.Interp != keyBSpline {
		t.Errorf("key %s interpolates by %d, want B-spline", k.Name, k.Interp)
	}
}
