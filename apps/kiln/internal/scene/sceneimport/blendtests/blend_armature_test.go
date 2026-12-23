package blendtests

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendArmatureOptionsMatchBlender converts the second deform fixture in its saved pose and skins each mesh the armature modifier deforms by bone envelopes, by vertex groups and envelopes together, or not at all, as a glTF viewer would, comparing every vertex with where Blender 5.2 puts it in the world within 1e-4 of the mesh's bounding-box diagonal; Blender's exporter writes no envelope weights, so its GLB cannot stand in. The settings a glTF skin cannot hold must be reported.
func TestConvertBlendArmatureOptionsMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/deform2_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	reported := map[string]string{"ArmVolume": "preserves volume", "ArmMulti": "multi-modifier", "ArmLimited": "vertex group \"Root\""}
	for _, d := range rep.Dropped {
		if want, ok := reported[d.Target]; ok && d.Kind == "skin" && strings.Contains(d.Detail, want) {
			delete(reported, d.Target)
		}
	}
	for name, want := range reported {
		t.Errorf("%s: no skin report naming %q", name, want)
	}
	raw, err := os.ReadFile(blendTestdata + "deform/deform2_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Posed map[string][][3]float64 `json:"posed"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ArmEnvelope", "ArmMixed", "ArmNoDeform"} {
		var want []math3d.Vec3
		for _, p := range golden.Posed[name] {
			// Blender's Z up is glTF's Y up.
			want = append(want, math3d.Vec3{X: float32(p[0]), Y: float32(p[2]), Z: float32(-p[1])})
		}
		got := skinnedPositions(doc, name)
		if len(want) == 0 || len(got) == 0 {
			t.Errorf("%s: %d vertices, want %d", name, len(got), len(want))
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

// skinnedPositions returns the world positions of the vertices of the mesh nodes named name, or name_skin, each skinned by its joints as they are posed.
func skinnedPositions(doc *gltf.Document, name string) []math3d.Vec3 {
	var out []math3d.Vec3
	for _, n := range doc.Nodes {
		if n.Mesh < 0 || strings.TrimSuffix(n.Name, "_skin") != name {
			continue
		}
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for i, pos := range p.Positions {
				if n.Skin < 0 || p.Joints0 == nil {
					out = append(out, n.WorldMatrix.TransformPoint(pos))
					continue
				}
				sk := doc.Skins[n.Skin]
				var q math3d.Vec3
				w := [4]float32{p.Weights0[i].X, p.Weights0[i].Y, p.Weights0[i].Z, p.Weights0[i].W}
				for k := range 4 {
					if w[k] == 0 {
						continue
					}
					j := int(p.Joints0[i][k])
					q = q.Add(doc.Nodes[sk.Joints[j]].WorldMatrix.Mul(sk.InverseBindMatrices[j]).TransformPoint(pos).Scale(w[k]))
				}
				out = append(out, q)
			}
		}
	}
	return out
}
