package blendtests

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendMorphNormalsMatchBlender converts the morph normal fixture (testdata/gen/make_morphnormal_fixtures.py), a sheet with smooth, sharp, flat and custom-normal regions and shape keys plain, masked and relative to another key, and holds its vertices, split as Blender's glTF exporter splits them, and each morph target's NORMAL deltas to Blender's export within 1e-3.
func TestConvertBlendMorphNormalsMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/morphnormal_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(blendTestdata + "deform/morphnormal_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := gltf.Load(ref, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Meshes) != 1 || len(want.Meshes) != 1 || len(got.Meshes[0].Primitives) != 1 || len(want.Meshes[0].Primitives) != 1 {
		t.Fatalf("want one mesh of one primitive in both, kiln %d meshes, Blender %d", len(got.Meshes), len(want.Meshes))
	}
	if g, w := got.Meshes[0].TargetNames(), want.Meshes[0].TargetNames(); len(g) != 4 || len(g) != len(w) {
		t.Fatalf("targets %q, Blender %q", g, w)
	}
	g, w := &got.Meshes[0].Primitives[0], &want.Meshes[0].Primitives[0]
	if len(g.Positions) != len(w.Positions) {
		t.Fatalf("%d vertices, Blender %d", len(g.Positions), len(w.Positions))
	}
	near := func(a, b math3d.Vec3, tol float64) bool { return morphDiff(a, b) <= tol }
	names := want.Meshes[0].TargetNames()
	for ti := range w.Targets {
		if len(g.Targets[ti].Normals) != len(g.Positions) {
			t.Fatalf("%s: kiln writes %d NORMAL deltas for %d vertices", names[ti], len(g.Targets[ti].Normals), len(g.Positions))
		}
	}
	// Blender splits a vertex whose corners share a normal but not a key's normal, so each of its vertices is matched by every target's NORMAL delta too.
	for wi := range w.Positions {
		best, worst, which := -1, math.Inf(1), 0
		for gi := range g.Positions {
			if !near(g.Positions[gi], w.Positions[wi], 1e-5) || !near(g.Normals[gi], w.Normals[wi], 1e-3) || (w.TexCoords0 != nil && g.TexCoords0[gi] != w.TexCoords0[wi]) {
				continue
			}
			d, k := 0.0, 0
			for ti := range w.Targets {
				if e := morphDiff(g.Targets[ti].Normals[gi], w.Targets[ti].Normals[wi]); e > d {
					d, k = e, ti
				}
			}
			if d < worst {
				best, worst, which = gi, d, k
			}
		}
		switch {
		case best < 0:
			t.Errorf("Blender's vertex %d (%v, normal %v) has no kiln vertex", wi, w.Positions[wi], w.Normals[wi])
		case worst > 1e-3:
			t.Errorf("vertex %d (%v, normal %v): %s NORMAL delta %v, Blender %v (%.2g off)", wi, w.Positions[wi], w.Normals[wi], names[which], g.Targets[which].Normals[best], w.Targets[which].Normals[wi], worst)
		}
	}
}

// TestConvertBlendShapeKeysFollowViewport holds the morph targets kiln makes from the morph normal fixture's shape keys to how far each key moves each vertex in Blender's viewport with only that key at 1 (morphnormal_b52.json, from testdata/gen/make_morphnormal_fixtures.py). That is where kiln departs from Blender's glTF exporter on purpose: the exporter writes a key's offset from the basis and leaves its vertex group out, so Masked, which a vertex group scales, and OnBump, which is relative to Bump, play in an exported glTF as they never do in Blender, while kiln plays them as the artist sees them. The test also checks that the fixture's export still shows that difference, so it keeps testing it.
func TestConvertBlendShapeKeysFollowViewport(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/morphnormal_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(blendTestdata + "deform/morphnormal_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(blendTestdata + "deform/morphnormal_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var viewport struct {
		Rest [][3]float64            `json:"rest"`
		Keys map[string][][3]float64 `json:"keys"`
	}
	if err := json.Unmarshal(raw, &viewport); err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Blender's Z up is glTF's Y up.
	gl := func(v [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(v[0]), Y: float32(v[2]), Z: float32(-v[1])}
	}
	// worst is the largest difference between a mesh's morph targets and the viewport's offsets, per key, matching each vertex to the rest position it lies at.
	worst := func(glb []byte) map[string]float64 {
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
			t.Fatalf("want one mesh of one primitive, got %d meshes", len(doc.Meshes))
		}
		names, p := doc.Meshes[0].TargetNames(), &doc.Meshes[0].Primitives[0]
		if len(names) != len(viewport.Keys) || len(p.Targets) != len(names) {
			t.Fatalf("targets %q, want the viewport's %d keys", names, len(viewport.Keys))
		}
		out := map[string]float64{}
		for i, pos := range p.Positions {
			r := -1
			for k, rest := range viewport.Rest {
				if morphDiff(pos, gl(rest)) <= 1e-5 {
					r = k
					break
				}
			}
			if r < 0 {
				t.Fatalf("vertex %d at %v lies at no rest position", i, pos)
			}
			for ti, name := range names {
				moved, ok := viewport.Keys[name]
				if !ok {
					t.Fatalf("target %q is no key of the viewport's", name)
				}
				out[name] = max(out[name], morphDiff(p.Targets[ti].Positions[i], gl(moved[r])))
			}
		}
		return out
	}
	for name, d := range worst(glb) {
		if d > 1e-5 {
			t.Errorf("%s: kiln's POSITION deltas are %.2g from Blender's viewport", name, d)
		}
	}
	exported := worst(ref)
	for _, name := range []string{"Masked", "OnBump"} {
		if exported[name] < 0.1 {
			t.Errorf("%s: Blender's export is within %.2g of its viewport, so the fixture no longer shows where kiln departs from it", name, exported[name])
		}
	}
}

func morphDiff(a, b math3d.Vec3) float64 {
	return max(math.Abs(float64(a.X-b.X)), math.Abs(float64(a.Y-b.Y)), math.Abs(float64(a.Z-b.Z)))
}
