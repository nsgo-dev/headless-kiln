package sceneimport

import (
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestConvertBlendInstancingMatchesBlenderGLTF converts the instancing fixture and compares it with Blender's glTF export of the same file: every mesh node's triangles, world bounds and vertices, the copies an object instances on its vertices or faces among them, and which node each mesh node hangs from, the copies from the object that instances them and the objects parented to vertices or to a bone from their parent.
func TestConvertBlendInstancingMatchesBlenderGLTF(t *testing.T) {
	glb, rep := convertFixture(t, "inst/inst_b52")
	if len(rep.Dropped) != 0 {
		t.Errorf("dropped %+v", rep.Dropped)
	}
	gotDoc, got := loadGLBParts(t, glb)
	wantData, err := os.ReadFile(blendTestdata + "inst/inst_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	wantDoc, want := loadGLBParts(t, wantData)
	compareGLBParts(t, got, want)
	// parents names the node each node of a name hangs from, sorted.
	parents := func(nodes []gltf.Node) map[string][]string {
		out := map[string][]string{}
		for _, n := range nodes {
			p := ""
			if n.Parent >= 0 {
				p = nodes[n.Parent].Name
			}
			out[n.Name] = append(out[n.Name], p)
		}
		for _, ps := range out {
			slices.Sort(ps)
		}
		return out
	}
	gotParents, wantParents := parents(gotDoc.Nodes), parents(wantDoc.Nodes)
	for name := range want {
		if !slices.Equal(gotParents[name], wantParents[name]) {
			t.Errorf("%s hangs from %v, want %v", name, gotParents[name], wantParents[name])
		}
	}
}
