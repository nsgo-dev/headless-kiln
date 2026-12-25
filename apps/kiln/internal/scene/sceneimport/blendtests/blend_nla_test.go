package blendtests

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendNLABlendMatchesBlender converts the NLA blending fixture (testdata/gen/make_nlablend_fixtures.py) in its saved pose, where strips and active actions blend at partial influence in every blend mode, blend in and out, and animate their influence and time, and compares every object's and bone's world matrix and the shape keys' weights with Blender's on that frame, with nothing reported.
func TestConvertBlendNLABlendMatchesBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/nlablend_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		// Clips have no channel for a custom property.
		if d.Kind != "animation" || !strings.Contains(d.Detail, `animates ["p"][0]`) {
			t.Errorf("dropped %+v", d)
		}
	}
	raw, err := os.ReadFile(blendTestdata + "deform/nlablend_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Frame  float64
		World  map[string][16]float64
		Bones  map[string][16]float64
		Frames map[string]map[string]struct{ Keys map[string]float64 }
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	doc, _ := loadGLBParts(t, glb)
	// Blender's matrices, rows first and Z up, as glTF's: columns first and Y up. A joint keeps its bone's own axes, so only its world turns.
	gltfWorld := func(m [16]float64, joint bool) math3d.Mat4 {
		c := [3][3]float64{{1, 0, 0}, {0, 0, 1}, {0, -1, 0}}
		at := func(r, k int) float64 { return m[r*4+k] }
		var out math3d.Mat4
		for r := range 4 {
			for k := range 4 {
				v := 0.0
				switch {
				case r < 3 && k < 3:
					for i := range 3 {
						for j := range 3 {
							if joint {
								v += c[r][i] * at(i, j) * b2f(j == k)
							} else {
								v += c[r][i] * at(i, j) * c[k][j]
							}
						}
					}
				case r < 3:
					for i := range 3 {
						v += c[r][i] * at(i, 3)
					}
				case k == 3:
					v = 1
				}
				out[k*4+r] = float32(v)
			}
		}
		return out
	}
	for name, m := range golden.World {
		if name == "Keys" {
			continue
		}
		n := findGLTFNode(doc, name)
		if n == nil {
			t.Errorf("node %s missing", name)
			continue
		}
		if want := gltfWorld(m, false); !n.WorldMatrix.ApproxEqual(want, 1e-4) {
			t.Errorf("%s: world\n%v\nwant\n%v", name, n.WorldMatrix, want)
		}
	}
	for name, m := range golden.Bones {
		n := findGLTFNode(doc, name)
		if n == nil {
			t.Errorf("joint %s missing", name)
			continue
		}
		if want := gltfWorld(m, true); !n.WorldMatrix.ApproxEqual(want, 1e-4) {
			t.Errorf("bone %s: world\n%v\nwant\n%v", name, n.WorldMatrix, want)
		}
	}
	keys := golden.Frames["9"]["Keys"].Keys
	n := findGLTFNode(doc, "Keys")
	if n == nil {
		t.Fatal("node Keys missing")
	}
	weights := n.Weights
	if len(weights) == 0 && n.Mesh >= 0 {
		weights = doc.Meshes[n.Mesh].Weights
	}
	for i, k := range []string{"K1", "K2"} {
		if i >= len(weights) || !nearf(weights[i], float32(keys[k]), 1e-5) {
			t.Errorf("weights %v, want K1 %g and K2 %g", weights, keys["K1"], keys["K2"])
			break
		}
	}
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// TestConvertBlendMutedCurvesMatchBlender converts the muted curve fixture (testdata/gen/make_muted_fixtures.py) and holds its clips to Blender's glTF export (matchBlenderChannels), where a muted curve leaves its object's saved value, or its bone's rest, but still keys its channel and counts in the clip's length; then it converts the fixture of muted strip curves, strips, drivers and an Action constraint in its saved pose and compares where each object lies with Blender's evaluation.
func TestConvertBlendMutedCurvesMatchBlender(t *testing.T) {
	matchBlenderChannels(t, "deform/actions/muted_b52", 14)
	data, err := os.ReadFile(blendTestdata + "deform/actions/mutedeval_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(blendTestdata + "deform/actions/mutedeval_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]map[string]struct{ World [16]float32 }
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := loadGLBParts(t, glb)
	for name, w := range golden["1"] {
		n := findGLTFNode(doc, name)
		if n == nil {
			t.Errorf("no node %s", name)
			continue
		}
		want := math3d.Vec3{X: w.World[12], Y: w.World[14], Z: -w.World[13]}
		if got := n.WorldMatrix.TransformPoint(math3d.Vec3{}); vecDiff(got, want) > 1e-5 {
			t.Errorf("%s at %v, Blender %v", name, got, want)
		}
	}
}
