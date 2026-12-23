package blendtests

import (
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

func morphDiff(a, b math3d.Vec3) float64 {
	return max(math.Abs(float64(a.X-b.X)), math.Abs(float64(a.Y-b.Y)), math.Abs(float64(a.Z-b.Z)))
}
