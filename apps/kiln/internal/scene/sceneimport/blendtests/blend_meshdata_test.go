package blendtests

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendAnimatedMeshDataBase converts meshdata_b52.blend (generator testdata/gen/make_meshdata_fixtures.py, Blender 5.2, saved at frame 7): a cube whose shape key value is keyed, the same under a Triangulate modifier, and a cube whose mesh action keys a vertex's height. Each mesh node draws, with its morph weights applied, the cube Blender evaluates at the frame the scene is posed at, within 1e-4: frame 0, as Blender's glTF exporter draws it (the generator checks its export against the same positions), or the saved frame under -pose current, rather than the values the file saves. At frame 0 the keyed cube's weight is the key's value there, as Blender writes it.
func TestConvertBlendAnimatedMeshDataBase(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "meshdata_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dir + "meshdata_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Frames  map[string]map[string][][]float32
		Weights map[string][]float32
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ pose, frame string }{{"", "0"}, {sceneimport.PoseCurrent, "7"}} {
		glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{Pose: tc.pose})
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range rep.Dropped {
			t.Errorf("pose %q: reported %s %s: %s", tc.pose, d.Kind, d.Target, d.Detail)
		}
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"Keyed", "KeyedMod", "CoKeyed"} {
			// Blender's positions are Z up, glTF's Y up.
			var got []math3d.Vec3
			for _, p := range morphedPositions(doc, name) {
				got = append(got, math3d.Vec3{X: p.X, Y: -p.Z, Z: p.Y})
			}
			if len(got) == 0 {
				t.Fatalf("pose %q: no mesh node %s", tc.pose, name)
			}
			if name == "Keyed" && tc.frame == "0" {
				ws, wws := nodeWeights(doc, name), want.Weights[name]
				if len(ws) != len(wws) || len(ws) == 0 || math.Abs(float64(ws[0]-wws[0])) > 1e-4 {
					t.Errorf("%s: weights %v, Blender's %v", name, ws, wws)
				}
			}
			wps := want.Frames[tc.frame][name]
			near := func(p math3d.Vec3, q []float32) bool {
				return max(math.Abs(float64(p.X-q[0])), math.Abs(float64(p.Y-q[1])), math.Abs(float64(p.Z-q[2]))) <= 1e-4
			}
			for _, p := range got {
				if !slices.ContainsFunc(wps, func(q []float32) bool { return near(p, q) }) {
					t.Errorf("%s at frame %s: vertex %v is none of Blender's %v", name, tc.frame, p, wps)
					break
				}
			}
			for _, q := range wps {
				if !slices.ContainsFunc(got, func(p math3d.Vec3) bool { return near(p, q) }) {
					t.Errorf("%s at frame %s: Blender's vertex %v is not drawn", name, tc.frame, q)
					break
				}
			}
		}
	}
}

// nodeWeights returns the morph weights of the mesh node named name, the node's or else its mesh's.
func nodeWeights(doc *gltf.Document, name string) []float32 {
	for _, n := range doc.Nodes {
		if n.Name == name && n.Mesh >= 0 {
			if len(n.Weights) > 0 {
				return n.Weights
			}
			return doc.Meshes[n.Mesh].Weights
		}
	}
	return nil
}
