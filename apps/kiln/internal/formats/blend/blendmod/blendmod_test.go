package blendmod

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestDeformMatchesBlender runs every object's modifiers of the deform fixture and compares each vertex with where Blender 5.2 moves it, within 1e-4 of the mesh's bounding-box diagonal; the objects with settings kiln reports must fail with an error naming them.
func TestDeformMatchesBlender(t *testing.T) {
	sc, golden := loadFixture(t)
	want := golden.Deformed
	if len(want) == 0 {
		t.Fatal("deform_b52 has no deformed meshes in golden.json")
	}
	reported := map[string]string{
		"Wavy":       "wave",
		"WarpVolume": "preserving volume",
	}
	seen := 0
	for _, o := range sc.Objects {
		if o.Mesh == nil {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluate(o)
			if msg, ok := reported[o.Name]; ok {
				if err == nil || !strings.Contains(err.Error(), msg) {
					t.Fatalf("got error %v, want one naming %q", err, msg)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkPositions(t, o.Name, m.Positions, want[o.Name])
		})
	}
	if seen != len(want) {
		t.Errorf("the fixture has %d mesh objects, golden.json %d", seen, len(want))
	}
}

// TestDeformShapeKeys checks that shape keys move with the mesh: each key of a keyed object, deformed, sits where Blender moves the mesh with that key at full value.
func TestDeformShapeKeys(t *testing.T) {
	sc, golden := loadFixture(t)
	want := golden.Keyed
	if len(want) == 0 {
		t.Fatal("deform_b52 has no keyed meshes in golden.json")
	}
	byName := map[string]*blend.Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	for name, w := range want {
		obName, keyName, _ := strings.Cut(name, "/")
		o := byName[obName]
		if o == nil || o.Mesh == nil {
			t.Fatalf("%s: no mesh object", name)
		}
		m, err := evaluate(o)
		if err != nil {
			t.Fatal(err)
		}
		k := slices.IndexFunc(m.ShapeKeys, func(k blend.ShapeKey) bool { return k.Name == keyName })
		if k < 0 {
			t.Fatalf("%s: no shape key", name)
		}
		checkPositions(t, name, m.ShapeKeys[k].Positions, w)
	}
}

// deformGolden is what testdata/gen/make_fixtures.py records for the deform fixture: where Blender moves each vertex of each mesh object, in the object's space and vertex order, and of each shape-keyed one with a key at full value, by object/key.
type deformGolden struct {
	Deformed map[string][][3]float64 `json:"deformed"`
	Keyed    map[string][][3]float64 `json:"keyed"`
}

func loadFixture(t *testing.T) (*blend.Scene, deformGolden) {
	t.Helper()
	data, err := os.ReadFile("../testdata/deform_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]deformGolden
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	return sc, golden["deform_b52"]
}

// checkPositions fails unless every position is within 1e-4 of want's bounding-box diagonal of the vertex Blender moves it to.
func checkPositions(t *testing.T, name string, got [][3]float32, want [][3]float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %d vertices, want %d", name, len(got), len(want))
	}
	tol := 1e-4 * diagonal(want)
	worst, at := 0.0, 0
	for v, p := range got {
		for k := range 3 {
			if d := math.Abs(float64(p[k]) - want[v][k]); d > worst {
				worst, at = d, v
			}
		}
	}
	if worst > tol {
		t.Errorf("%s: vertex %d is %g from where Blender moves it (%v, want %v), more than %g", name, at, worst, got[at], want[at], tol)
	}
}

// evaluate runs o's modifiers on its mesh in stack order, as the importer does.
func evaluate(o *blend.Object) (*blend.Mesh, error) {
	m := o.Mesh
	for _, md := range o.Modifiers {
		f := Modifiers[md.Kind]
		if f == nil {
			f = blend.Modifiers[md.Kind]
		}
		if f == nil {
			return nil, &unevaluated{md.Kind}
		}
		var err error
		if m, err = f(o, m, md); err != nil {
			return nil, err
		}
	}
	return m, nil
}

type unevaluated struct{ kind string }

func (e *unevaluated) Error() string { return "the " + e.kind + " modifier is not evaluated" }

func diagonal(ps [][3]float64) float64 {
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range ps {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	return math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
}
