package blendtests

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendAbsoluteKeysMatchBlender converts the absolute shape key fixture (testdata/gen/make_abskeys_fixtures.py) in its saved pose, one mesh's evaluation time keyed and one's driven, and compares every mesh, morphed by its node's weights, with where Blender 5.2 puts its vertices, within 1e-4 of its bounding box; and the clip of the mesh whose evaluation time is keyed, morphed by its weights at each frame, with Blender's mesh on that frame.
func TestConvertBlendAbsoluteKeysMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/abskeys_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		// A clip leaves driven values out; the posed frame keeps them.
		if d.Kind != "animation" || d.Target != "AbsDriven" {
			t.Errorf("dropped %+v", d)
		}
	}
	raw, err := os.ReadFile(blendTestdata + "deform/abskeys_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		World map[string][][3]float64
		Keyed map[string][][3]float64
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	compare := func(what string, got []math3d.Vec3, ps [][3]float64) {
		var want []math3d.Vec3
		for _, p := range ps {
			// Blender's Z up is glTF's Y up.
			want = append(want, math3d.Vec3{X: float32(p[0]), Y: float32(p[2]), Z: float32(-p[1])})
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
		if len(got) == 0 || worst > tol {
			t.Errorf("%s: a vertex is %g from Blender's, more than %g", what, worst, tol)
		}
	}
	for name, ps := range golden.World {
		compare(name, morphedPositions(doc, name), ps)
	}
	// The keyed mesh's clip: its weights at each frame, which it keys at f / 24 s.
	var node *gltf.Node
	for i := range doc.Nodes {
		if doc.Nodes[i].Name == "AbsKeyed" {
			node = &doc.Nodes[i]
		}
	}
	var ch *gltf.AnimationChannel
	for _, a := range doc.Animations {
		for i, c := range a.Channels {
			if c.Path == "weights" && node != nil && &doc.Nodes[c.TargetNode] == node {
				ch = &a.Channels[i]
			}
		}
	}
	if ch == nil {
		t.Fatal("no clip keys the weights of AbsKeyed")
	}
	for fs, ps := range golden.Keyed {
		f, _ := strconv.Atoi(fs)
		k := -1
		for i, tm := range ch.Times {
			if math.Abs(float64(tm)-float64(f)/24) < 1e-5 {
				k = i
			}
		}
		if k < 0 {
			t.Errorf("no key at frame %d", f)
			continue
		}
		saved := node.Weights
		node.Weights = ch.Values[k*ch.Stride : (k+1)*ch.Stride]
		compare("AbsKeyed at frame "+fs, morphedPositions(doc, "AbsKeyed"), ps)
		node.Weights = saved
	}
}
