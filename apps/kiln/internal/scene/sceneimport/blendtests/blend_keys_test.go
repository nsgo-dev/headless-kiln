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

// TestConvertBlendShapeKeysMatchBlender converts the shape key fixture (testdata/gen/make_keys_fixtures.py) in its saved pose: keys masked by vertex groups, a key relative to another, and keys keyed or driven past their slider ranges. It morphs each mesh by its node's weights, as a glTF viewer would, and compares every vertex with where Blender 5.2 puts it in the world, within 1e-4 of the mesh's bounding-box diagonal.
func TestConvertBlendShapeKeysMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/keys_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		// A clip leaves driven values out; the posed frame keeps them.
		if d.Kind != "animation" || d.Target != "KeyDriven" {
			t.Errorf("dropped %+v", d)
		}
	}
	raw, err := os.ReadFile(blendTestdata + "deform/keys_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		World map[string][][3]float64 `json:"world"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, ps := range golden.World {
		var want []math3d.Vec3
		for _, p := range ps {
			// Blender's Z up is glTF's Y up.
			want = append(want, math3d.Vec3{X: float32(p[0]), Y: float32(p[2]), Z: float32(-p[1])})
		}
		got := morphedPositions(doc, name)
		if len(got) == 0 {
			t.Errorf("%s: no mesh", name)
			continue
		}
		lo, hi := want[0], want[0]
		for _, p := range want {
			lo, hi = lo.Min(p), hi.Max(p)
		}
		tol := 1e-4 * float64(hi.Sub(lo).Len())
		worst := 0.0
		for _, ps := range [2][2][]math3d.Vec3{{got, want}, {want, got}} {
			for _, p := range ps[0] {
				best := math.Inf(1)
				for _, q := range ps[1] {
					best = min(best, float64(p.Sub(q).Len()))
				}
				worst = max(worst, best)
			}
		}
		if worst > tol {
			t.Errorf("%s: a vertex is %g from Blender's, more than %g", name, worst, tol)
		}
	}
}

// morphedPositions returns the world positions of the vertices of the mesh node named name, each moved by the morph targets at the node's weights (or the mesh's).
func morphedPositions(doc *gltf.Document, name string) []math3d.Vec3 {
	var out []math3d.Vec3
	for _, n := range doc.Nodes {
		if n.Mesh < 0 || n.Name != name {
			continue
		}
		weights := n.Weights
		if len(weights) == 0 {
			weights = doc.Meshes[n.Mesh].Weights
		}
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for i, pos := range p.Positions {
				for k, tg := range p.Targets {
					if k < len(weights) && i < len(tg.Positions) {
						pos = pos.Add(tg.Positions[i].Scale(weights[k]))
					}
				}
				out = append(out, n.WorldMatrix.TransformPoint(pos))
			}
		}
	}
	return out
}
