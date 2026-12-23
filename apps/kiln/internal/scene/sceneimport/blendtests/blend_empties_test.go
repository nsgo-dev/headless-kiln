package blendtests

import (
	"math"
	"os"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendEmptiesMatchBlender converts the empties fixture (testdata/gen/make_empties_fixtures.py) and holds every node Blender's glTF exporter writes for it, the empties, the speaker and the bone-parented socket among them, to kiln's: the same name, parent and world transform, and the empty Animated's channels, only the paths its curves key, at every frame.
func TestConvertBlendEmptiesMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "inst/empties_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(blendTestdata + "inst/empties_b52.glb")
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
	if len(want.Nodes) != 13 {
		t.Fatalf("Blender writes %d nodes, want 13", len(want.Nodes))
	}
	parentName := func(doc *gltf.Document, i int) string {
		if p := doc.Nodes[i].Parent; p >= 0 {
			return doc.Nodes[p].Name
		}
		return ""
	}
	byName := map[string][]int{}
	for i, n := range got.Nodes {
		byName[n.Name] = append(byName[n.Name], i)
	}
	for i, w := range want.Nodes {
		is := byName[w.Name]
		if len(is) != 1 {
			t.Errorf("%s: kiln writes %d nodes of the name, Blender 1", w.Name, len(is))
			continue
		}
		g := got.Nodes[is[0]]
		if gp, wp := parentName(got, is[0]), parentName(want, i); gp != wp {
			t.Errorf("%s: parent %q, Blender %q", w.Name, gp, wp)
		}
		for k := range 16 {
			if d := math.Abs(float64(g.WorldMatrix[k] - w.WorldMatrix[k])); d > 1e-4 {
				t.Errorf("%s: world matrix %v, Blender %v", w.Name, g.WorldMatrix, w.WorldMatrix)
				break
			}
		}
	}
	channels := func(doc *gltf.Document) map[gltf.TargetPath]*gltf.AnimationChannel {
		out := map[gltf.TargetPath]*gltf.AnimationChannel{}
		for ai := range doc.Animations {
			for ci := range doc.Animations[ai].Channels {
				c := &doc.Animations[ai].Channels[ci]
				if c.TargetNode >= 0 && doc.Nodes[c.TargetNode].Name == "Animated" {
					out[c.Path] = c
				}
			}
		}
		return out
	}
	gc, wc := channels(got), channels(want)
	if len(wc) != 2 {
		t.Fatalf("Blender animates %d paths of Animated, want 2", len(wc))
	}
	for p := range gc {
		if wc[p] == nil {
			t.Errorf("Animated %s: kiln writes a channel Blender leaves out", p)
		}
	}
	for p, w := range wc {
		g := gc[p]
		if g == nil {
			t.Errorf("Animated %s: kiln writes no channel", p)
			continue
		}
		for f := 1.0; f <= 5; f += 0.5 {
			at := float32(f / 24)
			gs, ws := g.Sample(at), w.Sample(at)
			d := vecDiff(gs.Translation, ws.Translation)
			if p == gltf.PathRotation {
				d = 1 - math.Abs(float64(gs.Rotation.Dot(ws.Rotation)))
			}
			if d > 1e-4 {
				t.Errorf("Animated %s at frame %g differs from Blender's by %g", p, f, d)
			}
		}
	}
}
