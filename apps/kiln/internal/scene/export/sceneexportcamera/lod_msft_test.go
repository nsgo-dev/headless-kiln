package sceneexportcamera

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// TestWriteGLBMSFTLOD turns _LOD<n> sibling nodes into MSFT_lod alternates: the coarser nodes leave the scene and their parent, the finest lists them with a threshold per level and keeps its other extras, a node repeating another's name under another parent pairs with its own siblings, and a node missing a level gets an empty one that ends it.
func TestWriteGLBMSFTLOD(t *testing.T) {
	in := toonTestGLB(t, `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0,1,5,6,7,8]}],"nodes":[
		{"name":"hull-convcolonly","mesh":0},
		{"name":"rig","children":[2,3,4]},
		{"name":"body","mesh":0,"extras":{"note":"keep"}},
		{"name":"body_LOD2","mesh":0},
		{"name":"body_LOD1","mesh":0},
		{"name":"decals","mesh":0},
		{"name":"decals_LOD2","mesh":0},
		{"name":"lamp_LOD1","mesh":0},
		{"name":"other","children":[9,10]},
		{"name":"body","mesh":0},
		{"name":"body_LOD1","mesh":0}],
		"meshes":[{"primitives":[{"attributes":{}}]}]}`)
	out, rep, err := sceneface.WriteGLBMSFTLOD(in, []string{"body", "decals", "body"}, 3, []float32{0.25, 0.1, 0})
	if err != nil {
		t.Fatal(err)
	}
	doc := glbJSON(t, out)
	var scenes []struct {
		Nodes []int `json:"nodes"`
	}
	var nodes []struct {
		Name       string `json:"name"`
		Mesh       *int   `json:"mesh"`
		Children   []int  `json:"children"`
		Extensions struct {
			LOD *struct {
				IDs []int `json:"ids"`
			} `json:"MSFT_lod"`
		} `json:"extensions"`
		Extras map[string]json.RawMessage `json:"extras"`
	}
	if err := json.Unmarshal(doc["scenes"], &scenes); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		t.Fatal(err)
	}
	// lamp_LOD1 names no chain kiln wrote, so it stays where it was.
	if !slices.Equal(scenes[0].Nodes, []int{0, 1, 5, 7, 8}) {
		t.Errorf("scene nodes %v, want the coarser levels gone", scenes[0].Nodes)
	}
	if !slices.Equal(nodes[1].Children, []int{2}) || !slices.Equal(nodes[8].Children, []int{9}) {
		t.Errorf("parents keep children %v and %v, want the finest levels only", nodes[1].Children, nodes[8].Children)
	}
	lod := func(i int, wantIDs []int, wantCov string) {
		t.Helper()
		n := nodes[i]
		if n.Extensions.LOD == nil || !slices.Equal(n.Extensions.LOD.IDs, wantIDs) || string(n.Extras["MSFT_screencoverage"]) != wantCov {
			t.Errorf("node %d %s: MSFT_lod %+v, extras %s; want ids %v, coverage %s", i, n.Name, n.Extensions.LOD, n.Extras, wantIDs, wantCov)
		}
	}
	lod(2, []int{4, 3}, "[0.25,0.1,0]")
	if string(nodes[2].Extras["note"]) != `"keep"` {
		t.Errorf("body extras %s lost the note", nodes[2].Extras)
	}
	if len(nodes) != 13 || nodes[11].Name != "decals_LOD1" || nodes[11].Mesh != nil || nodes[12].Name != "body_LOD2" || nodes[12].Mesh != nil {
		t.Fatalf("want empty decals_LOD1 and body_LOD2 nodes appended, nodes %+v", nodes)
	}
	lod(5, []int{11}, "[0.25,0]")
	lod(9, []int{10, 12}, "[0.25,0.1,0]")
	var used []string
	if err := json.Unmarshal(doc["extensionsUsed"], &used); err != nil || !slices.Contains(used, "MSFT_lod") {
		t.Errorf("extensionsUsed %v (%v)", used, err)
	}
	if len(rep.Chains) != 3 || !slices.Equal(rep.Chains[0].Levels, []string{"body_LOD1", "body_LOD2"}) || rep.Chains[1].Node != "decals" || rep.Chains[1].Dropped != 1 || rep.Chains[2].Dropped != 2 {
		t.Errorf("chains %+v", rep.Chains)
	}
}

// TestWriteGLBMSFTLODFaceDecals makes the face decals beside the first drawable node children of its levels, level by level, with no MSFT_lod of their own, so they switch with the body; decals beside a body level that moves its children keep a chain of their own.
func TestWriteGLBMSFTLODFaceDecals(t *testing.T) {
	type node struct {
		Name       string `json:"name"`
		Children   []int  `json:"children"`
		Extensions struct {
			LOD *struct {
				IDs []int `json:"ids"`
			} `json:"MSFT_lod"`
		} `json:"extensions"`
	}
	write := func(js string) ([]int, []node, scenelod.GLBLODReport) {
		t.Helper()
		out, rep, err := sceneface.WriteGLBMSFTLOD(toonTestGLB(t, js), []string{"body", "FaceDecals"}, 3, []float32{0.25, 0.1, 0})
		if err != nil {
			t.Fatal(err)
		}
		doc := glbJSON(t, out)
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
		return scenes[0].Nodes, nodes, rep
	}
	const glb = `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0,1,2,3,4,5]}],"nodes":[
		{"name":"body","mesh":0%s},
		{"name":"FaceDecals","mesh":0,"translation":[0,0.01,0]},
		{"name":"body_LOD1","mesh":0%s},
		{"name":"body_LOD2","mesh":0%s},
		{"name":"FaceDecals_LOD1","mesh":0,"translation":[0,0.01,0]},
		{"name":"FaceDecals_LOD2","mesh":0,"translation":[0,0.01,0]}],
		"meshes":[{"primitives":[{"attributes":{}}]}]}`
	plain := fmt.Sprintf(glb, `,"scale":[1,1,1]`, "", "")
	roots, nodes, rep := write(plain)
	if !slices.Equal(roots, []int{0}) {
		t.Errorf("scene nodes %v, want the body alone", roots)
	}
	if !slices.Equal(nodes[0].Children, []int{1}) || !slices.Equal(nodes[2].Children, []int{4}) || !slices.Equal(nodes[3].Children, []int{5}) {
		t.Errorf("children %v, %v, %v; want each level of the decals under the same level of the body", nodes[0].Children, nodes[2].Children, nodes[3].Children)
	}
	if nodes[0].Extensions.LOD == nil || !slices.Equal(nodes[0].Extensions.LOD.IDs, []int{2, 3}) || nodes[1].Extensions.LOD != nil {
		t.Errorf("body MSFT_lod %+v, decals %+v; want the body's chain alone", nodes[0].Extensions.LOD, nodes[1].Extensions.LOD)
	}
	if len(rep.Chains) != 2 || rep.Chains[0].Node != "body" || rep.Chains[1].Under != "body" || !slices.Equal(rep.Chains[1].Levels, []string{"FaceDecals_LOD1", "FaceDecals_LOD2"}) {
		t.Errorf("chains %+v", rep.Chains)
	}
	// A body level that moves its children would move the decals.
	_, nodes, rep = write(fmt.Sprintf(glb, "", `,"translation":[1,0,0]`, ""))
	if len(rep.Chains) != 2 || rep.Chains[1].Under != "" || nodes[1].Extensions.LOD == nil || len(nodes[0].Children) != 0 {
		t.Errorf("under a moved level: chains %+v, decals MSFT_lod %+v, body children %v; want a chain of the decals' own", rep.Chains, nodes[1].Extensions.LOD, nodes[0].Children)
	}
}
