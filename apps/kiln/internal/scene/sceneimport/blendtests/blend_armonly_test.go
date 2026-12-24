package blendtests

import (
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendArmatureOnlyMatchesBlender converts the fixture of armatures no mesh deforms (testdata/gen/make_armonly_fixtures.py), Rig with an action and Still without one, and holds them to Blender's glTF export of it, which writes each armature's bones as joints with a skin: the same skins by name, their joints in the same order under the same parents at the same rest transforms, the same inverse bind matrices, and the same clips, whose channels key the same paths and move the joints alike at every 1/60 s.
func TestConvertBlendArmatureOnlyMatchesBlender(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "armonly_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("reported %s %s: %s", d.Kind, d.Target, d.Detail)
	}
	wantData, err := os.ReadFile(dir + "armonly_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := loadGLBParts(t, glb)
	want, _ := loadGLBParts(t, wantData)
	if len(want.Skins) != 2 {
		t.Fatalf("Blender writes %d skins, want 2", len(want.Skins))
	}
	if len(got.Skins) != len(want.Skins) || len(got.Nodes) != len(want.Nodes) {
		t.Errorf("kiln writes %d skins and %d nodes, Blender %d and %d", len(got.Skins), len(got.Nodes), len(want.Skins), len(want.Nodes))
	}
	parentName := func(doc *gltf.Document, i int) string {
		if p := doc.Nodes[i].Parent; p >= 0 {
			return doc.Nodes[p].Name
		}
		return ""
	}
	for _, w := range want.Skins {
		i := slices.IndexFunc(got.Skins, func(s gltf.Skin) bool { return s.Name == w.Name })
		if i < 0 {
			t.Errorf("no skin %s", w.Name)
			continue
		}
		g := got.Skins[i]
		if len(g.Joints) != len(w.Joints) || len(g.InverseBindMatrices) != len(w.InverseBindMatrices) {
			t.Errorf("skin %s: %d joints and %d inverse bind matrices, Blender %d and %d", w.Name, len(g.Joints), len(g.InverseBindMatrices), len(w.Joints), len(w.InverseBindMatrices))
			continue
		}
		for k, wj := range w.Joints {
			gj := g.Joints[k]
			gn, wn := got.Nodes[gj], want.Nodes[wj]
			if gn.Name != wn.Name || parentName(got, gj) != parentName(want, wj) {
				t.Errorf("skin %s joint %d: %s under %q, Blender %s under %q", w.Name, k, gn.Name, parentName(got, gj), wn.Name, parentName(want, wj))
				continue
			}
			if !gn.LocalMatrix.ApproxEqual(wn.LocalMatrix, 1e-4) {
				t.Errorf("skin %s joint %s: rest local\n%v\nBlender\n%v", w.Name, wn.Name, gn.LocalMatrix, wn.LocalMatrix)
			}
			if !g.InverseBindMatrices[k].ApproxEqual(w.InverseBindMatrices[k], 1e-4) {
				t.Errorf("skin %s joint %s: inverse bind\n%v\nBlender\n%v", w.Name, wn.Name, g.InverseBindMatrices[k], w.InverseBindMatrices[k])
			}
		}
	}
	type key struct{ clip, node string }
	paths := func(doc *gltf.Document) map[key][]gltf.TargetPath {
		out := map[key][]gltf.TargetPath{}
		for _, a := range doc.Animations {
			for _, c := range a.Channels {
				k := key{a.Name, doc.Nodes[c.TargetNode].Name}
				out[k] = append(out[k], c.Path)
			}
		}
		for k := range out {
			slices.Sort(out[k])
		}
		return out
	}
	gp, wp := paths(got), paths(want)
	if len(wp) == 0 {
		t.Fatal("Blender writes no channels")
	}
	for k, w := range wp {
		if g := gp[k]; !slices.Equal(g, w) {
			t.Errorf("clip %s keys %s's %v, Blender %v", k.clip, k.node, g, w)
		}
	}
	compareGLBClips(t, glb, wantData)
}
