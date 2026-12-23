package blendtests

import (
	"math"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendSkinnedMeshesKeepTheirPlace converts the skinnest fixture (testdata/gen/make_skinnest_fixtures.py) and holds kiln's GLB to Blender's glTF export of it: every mesh node, the armature's node and each joint under the same name and parent, no "_skin" or "_transform" nodes, a skin exactly where Blender writes one (none for the mesh parented to a bone or to the armature's deform without an Armature modifier), and every mesh's vertices where Blender's are.
func TestConvertBlendSkinnedMeshesKeepTheirPlace(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/skinnest_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(blendTestdata + "deform/skinnest_b52.glb")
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
	parentName := func(doc *gltf.Document, i int) string {
		if p := doc.Nodes[i].Parent; p >= 0 {
			return doc.Nodes[p].Name
		}
		return ""
	}
	byName := map[string][]int{}
	for i, n := range got.Nodes {
		byName[n.Name] = append(byName[n.Name], i)
		if strings.HasSuffix(n.Name, "_skin") || strings.HasSuffix(n.Name, "_transform") {
			t.Errorf("kiln writes node %q", n.Name)
		}
	}
	held := map[int]bool{}
	for _, sk := range want.Skins {
		for _, j := range sk.Joints {
			held[j] = true
			if p := want.Nodes[j].Parent; p >= 0 {
				held[p] = true
			}
		}
	}
	meshes := 0
	for i, n := range want.Nodes {
		if n.Mesh < 0 && !held[i] {
			continue
		}
		if n.Mesh >= 0 {
			meshes++
		}
		is := byName[n.Name]
		if len(is) != 1 {
			t.Errorf("%s: kiln writes %d nodes of the name, Blender 1", n.Name, len(is))
			continue
		}
		if g, w := parentName(got, is[0]), parentName(want, i); g != w {
			t.Errorf("%s: parent %q, Blender %q", n.Name, g, w)
		}
		if n.Mesh < 0 {
			continue
		}
		if got.Nodes[is[0]].Mesh < 0 {
			t.Errorf("%s: kiln's node carries no mesh", n.Name)
			continue
		}
		if g, w := got.Nodes[is[0]].Skin >= 0, n.Skin >= 0; g != w {
			t.Errorf("%s: skinned %v, Blender %v", n.Name, g, w)
		}
		g, w := skinnedPositions(got, n.Name), skinnedPositions(want, n.Name)
		if len(g) == 0 || len(w) == 0 {
			t.Errorf("%s: %d vertices, Blender %d", n.Name, len(g), len(w))
			continue
		}
		worst := 0.0
		for _, p := range g {
			best := math.Inf(1)
			for _, q := range w {
				best = min(best, float64(p.Sub(q).Len()))
			}
			worst = max(worst, best)
		}
		if worst > 1e-4 {
			t.Errorf("%s: a vertex is %g from Blender's", n.Name, worst)
		}
	}
	if meshes != 7 {
		t.Fatalf("Blender writes %d mesh nodes, want 7", meshes)
	}
}
