package sceneexportcamera

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// TestUnpackLODDecals puts the face decals WriteGLBMSFTLOD moved under the body's levels back beside the body, each level a sibling NSGo Game pairs, and leaves the body's MSFT_lod alternates and other children of them alone.
func TestUnpackLODDecals(t *testing.T) {
	src := toonTestGLB(t, `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0,1,2,3,4,5]}],"nodes":[
		{"name":"body","mesh":0},
		{"name":"FaceDecals","mesh":0},
		{"name":"body_LOD1","mesh":0,"children":[6]},
		{"name":"body_LOD2","mesh":0},
		{"name":"FaceDecals_LOD1","mesh":0},
		{"name":"FaceDecals_LOD2","mesh":0},
		{"name":"hat","mesh":0}],
		"meshes":[{"primitives":[{"attributes":{}}]}]}`)
	msft, _, err := sceneface.WriteGLBMSFTLOD(src, []string{"body", "FaceDecals"}, 3, []float32{0.25, 0.1, 0})
	if err != nil {
		t.Fatal(err)
	}
	type node struct {
		Name       string          `json:"name"`
		Children   []int           `json:"children"`
		Extensions json.RawMessage `json:"extensions"`
	}
	// tree lists the scene's roots and, for each node with children, the node and its children, by name.
	tree := func(glb []byte) (roots, families []string) {
		doc := glbJSON(t, glb)
		var scenes []struct {
			Nodes []int `json:"nodes"`
		}
		var nodes []node
		if err := json.Unmarshal(doc["scenes"], &scenes); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
			t.Fatal(err)
		}
		for _, i := range scenes[0].Nodes {
			roots = append(roots, nodes[i].Name)
		}
		for _, n := range nodes {
			for _, c := range n.Children {
				families = append(families, n.Name+"/"+nodes[c].Name)
			}
			if (n.Extensions != nil) != (n.Name == "body") {
				t.Errorf("node %s has extensions %s, want the body's MSFT_lod alone", n.Name, n.Extensions)
			}
		}
		slices.Sort(roots)
		slices.Sort(families)
		return roots, families
	}
	if roots, families := tree(msft); !slices.Equal(roots, []string{"body"}) || !slices.Equal(families, []string{"body/FaceDecals", "body_LOD1/FaceDecals_LOD1", "body_LOD1/hat", "body_LOD2/FaceDecals_LOD2"}) {
		t.Fatalf("alternates %v below %v, want the decals under the body's levels", families, roots)
	}
	apart, err := scenelod.UnpackLODDecals(msft)
	if err != nil {
		t.Fatal(err)
	}
	if roots, families := tree(apart); !slices.Equal(roots, []string{"FaceDecals", "FaceDecals_LOD1", "FaceDecals_LOD2", "body"}) || !slices.Equal(families, []string{"body_LOD1/hat"}) {
		t.Errorf("roots %v and children %v, want the decals' levels beside the body and the hat where it was", roots, families)
	}
	js, err := json.Marshal(glbJSON(t, msft))
	if err != nil {
		t.Fatal(err)
	}
	moved := strings.Replace(string(js), `"name":"body_LOD1"`, `"name":"body_LOD1","translation":[1,0,0]`, 1)
	if moved == string(js) {
		t.Fatalf("no body_LOD1 in %s", js)
	}
	if out, err := scenelod.UnpackLODDecals(toonTestGLB(t, moved)); err != nil {
		t.Error(err)
	} else if _, families := tree(out); !slices.Contains(families, "body_LOD1/FaceDecals_LOD1") {
		t.Errorf("children %v, want the decals to stay below a level with a transform", families)
	}
	if out, err := scenelod.UnpackLODDecals(src); err != nil || string(out) != string(src) {
		t.Errorf("a file without alternates: changed %v, %v", string(out) != string(src), err)
	}
	if out, err := scenelod.UnpackLODDecals(nil); err == nil || out != nil {
		t.Errorf("empty input: %v, %v, want an error", out, err)
	}
}
