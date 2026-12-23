package sceneimport

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"os"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestConvertBlendCurvesObjects converts the Curves fixture of package blendhair: each Curves object becomes one LINES primitive through the points Blender evaluates its curves to, joined as Blender joins them, with the radius and the other attributes as underscore attributes and the first colour attribute as COLOR_0, while Bézier and NURBS curves, modifiers and materials are reported.
func TestConvertBlendCurvesObjects(t *testing.T) {
	data, err := os.ReadFile("../../formats/blendhair/testdata/curves_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := ConvertBlend(data, fstest.MapFS{}, ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Curves != 10 || rep.Triangles != 0 {
		t.Errorf("report counts %d curves and %d triangles, want 10 and 0", rep.Curves, rep.Triangles)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The evaluated points and the lines joining them, as curves_b52.json records them.
	want := map[string][2]int{"Hair": {75, 71}, "Poly": {7, 6}, "Mixed": {37, 36}, "Bare": {25, 24}, "Modified": {13, 12}}
	for _, n := range doc.Nodes {
		w, ok := want[n.Name]
		if !ok {
			continue
		}
		delete(want, n.Name)
		if n.Mesh < 0 || len(doc.Meshes[n.Mesh].Primitives) != 1 {
			t.Errorf("%s: no single primitive", n.Name)
			continue
		}
		p := doc.Meshes[n.Mesh].Primitives[0]
		if p.Mode != gltf.ModeLines || len(p.Positions) != w[0] || len(p.Indices) != 2*w[1] {
			t.Errorf("%s: mode %d, %d points and %d indices, want lines, %d and %d", n.Name, p.Mode, len(p.Positions), len(p.Indices), w[0], 2*w[1])
		}
		if _, ok := p.Custom["_RADIUS"]; !ok {
			t.Errorf("%s has no _RADIUS: %v", n.Name, slices.Sorted(maps.Keys(p.Custom)))
		}
		if n.Name == "Hair" {
			if got := slices.Sorted(maps.Keys(p.Custom)); !slices.Equal(got, []string{"_B", "_COL", "_ID", "_K", "_RADIUS", "_TINT", "_UV", "_W"}) || len(p.Colors0) != w[0] {
				t.Errorf("Hair: custom attributes %v and %d colours", got, len(p.Colors0))
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("no lines for %v", want)
	}
	for _, d := range []struct{ kind, target, detail string }{
		{"curves", "Mixed", "1 Bézier and 1 NURBS curves are left out"},
		{"modifier", "Modified", "is not evaluated on curves"},
		{"material", "Hair", "the curves' material is left out of their glTF lines"},
	} {
		if !slices.ContainsFunc(rep.Dropped, func(x Drop) bool {
			return x.Kind == d.kind && x.Target == d.target && strings.Contains(x.Detail, d.detail)
		}) {
			t.Errorf("report does not drop %s %s: %+v", d.kind, d.target, rep.Dropped)
		}
	}
}
