package sceneimport

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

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

// TestConvertBlendHairParticles converts the hair particle fixture of package blendhair: each edited hair system becomes a node below its emitter drawing one LINES primitive through Blender's hair paths, in the emitter's space, while the systems kiln does not grow as Blender does are reported, and the Particle System modifier leaves the emitter's mesh as it is.
func TestConvertBlendHairParticles(t *testing.T) {
	data, err := os.ReadFile("../../formats/blendhair/testdata/hair_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../formats/blendhair/testdata/hair_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var paths map[string][][]float64
	if err := json.Unmarshal(raw, &paths); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := ConvertBlend(data, fstest.MapFS{}, ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Groom's 60 hairs and Fuzz's 30 on the scalp, and the 12 parent hairs each of Kids and Dyn.
	if rep.Curves != 114 {
		t.Errorf("report counts %d curves, want 114", rep.Curves)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Each system's hairs, the points each hair is drawn through and the node it hangs from.
	want := map[string][3]any{"Scalp.Groom": {60, 9, "Scalp"}, "Scalp.Fuzz": {30, 5, "Scalp"}, "Kids.Kids": {12, 5, "Kids"}, "Dyn.Dyn": {12, 5, "Dyn"}}
	for i, n := range doc.Nodes {
		w, ok := want[n.Name]
		if !ok {
			continue
		}
		delete(want, n.Name)
		hairs, per := w[0].(int), w[1].(int)
		if n.Mesh < 0 || len(doc.Meshes[n.Mesh].Primitives) != 1 {
			t.Errorf("%s: no single primitive", n.Name)
			continue
		}
		p := doc.Meshes[n.Mesh].Primitives[0]
		if p.Mode != gltf.ModeLines || len(p.Positions) != hairs*per || len(p.Indices) != 2*hairs*(per-1) {
			t.Errorf("%s: mode %d, %d points and %d indices, want lines, %d and %d", n.Name, p.Mode, len(p.Positions), len(p.Indices), hairs*per, 2*hairs*(per-1))
		}
		if parent := slices.IndexFunc(doc.Nodes, func(m gltf.Node) bool { return slices.Contains(m.Children, i) }); parent < 0 || doc.Nodes[parent].Name != w[2] {
			t.Errorf("%s does not hang from %s", n.Name, w[2])
		}
		if n.Name == "Scalp.Groom" {
			// glTF's frame turns Blender's (x, y, z) to (x, z, -y).
			for k, q := range p.Positions {
				b := paths["Groom"][k/per][k%per*3:]
				if math.Abs(float64(q.X)-b[0]) > 1e-4 || math.Abs(float64(q.Y)-b[2]) > 1e-4 || math.Abs(float64(q.Z)+b[1]) > 1e-4 {
					t.Errorf("Groom point %d at %v, want Blender's %v", k, q, b[:3])
					break
				}
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("no lines for %v", want)
	}
	for _, d := range []struct{ kind, target, detail string }{
		{"particles", "Scalp", `the emitter particle system "Sparks" is left out`},
		{"particles", "Scalp", `the hair particle system "Wild" is left out: it was never edited in Particle Edit mode`},
		{"material", "Scalp", `the material of hair particle system "Groom" is left out of its glTF lines`},
		{"particles", "Kids", "grows child hairs"},
		{"simulation", "Dyn", "are not simulated"},
		{"particles", "Tufts", "renders its hairs as objects or a collection"},
		{"particles", "Bent", "modifiers before it change the mesh"},
	} {
		if !slices.ContainsFunc(rep.Dropped, func(x Drop) bool {
			return x.Kind == d.kind && x.Target == d.target && strings.Contains(x.Detail, d.detail)
		}) {
			t.Errorf("report does not drop %s %s: %+v", d.kind, d.target, rep.Dropped)
		}
	}
	for _, x := range rep.Dropped {
		if strings.Contains(x.Detail, "particlesystem modifier") {
			t.Errorf("the Particle System modifier is reported: %+v", x)
		}
	}
}
