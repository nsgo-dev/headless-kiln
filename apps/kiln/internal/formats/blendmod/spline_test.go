package blendmod

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestSplineModifiersMatchBlender runs the modifiers of every curve and surface object of the spline fixture (testdata/gen/make_splinemod_fixtures.py) as the importer does, those Blender runs on the control points through blend.Object.SplineModifiers and the rest on the mesh tessellated from them, and compares each vertex with where Blender 5.2 puts it, within 1e-4 of the mesh's bounding-box diagonal. CastOffSpline, whose Cast is not set to Apply on Spline and comes before no hook, moves the mesh, as SmoothBeforeHook does, whose hook after a Smooth modifier moves the mesh vertex of its index.
func TestSplineModifiersMatchBlender(t *testing.T) {
	const dir = "../blend/testdata/deform/"
	data, err := os.ReadFile(dir + "splinemod_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dir + "splinemod_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden deformGolden
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		want, ok := golden.Deformed[o.Name]
		if !ok {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			run := func(o *blend.Object, m *blend.Mesh, md blend.Modifier) *blend.Mesh {
				f := Modifiers[md.Kind]
				if f == nil {
					f = blend.Modifiers[md.Kind]
				}
				if f == nil {
					t.Fatalf("the %s modifier is not evaluated", md.Kind)
				}
				out, err := f(o, m, md)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			m, rest, err := o.SplineModifiers(run)
			if err != nil {
				t.Fatal(err)
			}
			if onMesh := o.Name == "CastOffSpline" || o.Name == "SmoothBeforeHook"; onMesh != (len(rest) == len(o.Modifiers)) {
				t.Fatalf("%d of %d modifiers left for the mesh", len(rest), len(o.Modifiers))
			}
			if o.Name == "HookAfterArray" && (len(rest) != 2 || rest[0].Kind != "array" || rest[1].Kind != "cast") {
				t.Fatalf("%d modifiers left for the mesh, want the array and the cast after it", len(rest))
			}
			for _, md := range rest {
				m = run(o, m, md)
			}
			checkPositions(t, o.Name, m.Positions, want)
		})
	}
	if seen != len(golden.Deformed) {
		t.Errorf("the fixture has %d of its golden's %d objects", seen, len(golden.Deformed))
	}
}

// TestCurveDeformsItself checks that a mesh along a curve that follows a second curve, which follows the first in turn, is reported rather than evaluated without end.
func TestCurveDeformsItself(t *testing.T) {
	data, err := os.ReadFile("../blend/testdata/deform/splinemod_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*blend.Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	first, second, mesh := byName["CurveOnSpline"], byName["SplinePath"], byName["SplineTarget"]
	along := first.Modifiers[0]
	md := along
	md.Objects = map[string]*blend.Object{"object": first}
	if _, err := CurveDeform(mesh, mesh.Mesh, md); err != nil {
		t.Fatalf("before the curves follow each other: %v", err)
	}
	second.Modifiers = []blend.Modifier{md}
	if _, err := CurveDeform(mesh, mesh.Mesh, md); err == nil || !strings.Contains(err.Error(), "it reads SplinePath, which CurveOnSpline deforms in turn") {
		t.Errorf("curves that follow each other: %v", err)
	}
}
