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

// TestConvertBlendZeroScaleAxes converts the zeroscale fixture (testdata/gen/make_zeroscale_fixtures.py), whose objects and bone are scaled to nothing on one or two axes, and holds kiln's GLB to Blender: each node's scale, 0 on those axes, to Blender's glTF export, each object's world matrix to where Blender's viewport places it (zeroscale_b52.json) and each joint's to the export, and each channel's scale at every frame and rotation at every frame whose scale keeps all three axes. Where an axis has no scale, Blender's exporter writes the quaternion of the matrix with that column left at zero, which is not the rotation the object turns by, so the rotations are compared only where the scale keeps all three axes; it writes an object flattened along one axis with such a rotation too, which does not rebuild the object's matrix, hence the viewport's matrices.
func TestConvertBlendZeroScaleAxes(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/zeroscale_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(blendTestdata + "deform/zeroscale_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(blendTestdata + "deform/zeroscale_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var viewport map[string]math3d.Mat4
	if err := json.Unmarshal(raw, &viewport); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		if d.Kind == "transform" {
			t.Errorf("kiln reports %s: %s", d.Target, d.Detail)
		}
	}
	got, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := gltf.Load(ref, nil)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]int{}
	for i, n := range got.Nodes {
		byName[n.Name] = i
	}
	for _, w := range want.Nodes {
		i, ok := byName[w.Name]
		if !ok {
			t.Errorf("%s: kiln writes no node", w.Name)
			continue
		}
		g := got.Nodes[i]
		if d := vecDiff(g.Scale, w.Scale); d > 1e-4 {
			t.Errorf("%s: scale %v, Blender %v", w.Name, g.Scale, w.Scale)
		}
		world, ok := viewport[w.Name]
		if !ok {
			world = w.WorldMatrix
		}
		for k := range 16 {
			if math.Abs(float64(g.WorldMatrix[k]-world[k])) > 1e-4 {
				t.Errorf("%s: world matrix %v, Blender %v", w.Name, g.WorldMatrix, world)
				break
			}
		}
	}
	type key struct {
		node string
		path gltf.TargetPath
	}
	index := func(doc *gltf.Document) map[key]*gltf.AnimationChannel {
		out := map[key]*gltf.AnimationChannel{}
		for ai := range doc.Animations {
			for ci := range doc.Animations[ai].Channels {
				c := &doc.Animations[ai].Channels[ci]
				if c.TargetNode >= 0 {
					out[key{doc.Nodes[c.TargetNode].Name, c.Path}] = c
				}
			}
		}
		return out
	}
	gc, wc := index(got), index(want)
	for _, node := range []string{"Squash", "Pinch"} {
		ws, gs := wc[key{node, gltf.PathScale}], gc[key{node, gltf.PathScale}]
		if ws == nil || gs == nil {
			t.Errorf("%s: scale channel kiln %v, Blender %v", node, gs != nil, ws != nil)
			continue
		}
		wr, gr := wc[key{node, gltf.PathRotation}], gc[key{node, gltf.PathRotation}]
		for f := 1.0; f <= 9; f++ {
			at := float32(f / 24)
			s := ws.Sample(at).Scale
			if d := vecDiff(gs.Sample(at).Scale, s); d > 1e-4 {
				t.Errorf("%s frame %g: scale %v, Blender %v", node, f, gs.Sample(at).Scale, s)
			}
			if wr == nil || s.X < 1e-6 || s.Y < 1e-6 || s.Z < 1e-6 {
				continue
			}
			// Without a rotation channel kiln's node keeps its own rotation.
			rot := got.Nodes[byName[node]].Rotation
			if gr != nil {
				rot = gr.Sample(at).Rotation
			}
			if d := 1 - math.Abs(float64(rot.Dot(wr.Sample(at).Rotation))); d > 1e-4 {
				t.Errorf("%s frame %g: rotation %v, Blender %v", node, f, rot, wr.Sample(at).Rotation)
			}
		}
	}
}
