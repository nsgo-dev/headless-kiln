package scene

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TestWriteGLBMSFTLOD turns _LOD<n> sibling nodes into MSFT_lod alternates: the coarser nodes leave the scene and their parent, the finest lists them with a threshold per level and keeps its other extras, a node repeating another's name under another parent pairs with its own siblings, a node missing a level gets an empty one that ends it, and NSGo Game's first drawable node is reported, skipping a collision-only one.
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
	out, rep, err := WriteGLBMSFTLOD(in, []string{"body", "decals", "body"}, 3, []float32{0.25, 0.1, 0})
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
	if c := rep.FirstChain(); c == nil || c != &rep.Chains[0] {
		t.Errorf("first chain %+v, want the rig's body", c)
	}
}

// TestDropBlankLODSiblings removes a coarser level that draws nothing, keeps one that draws and one whose morph targets can open it, and leaves the finest levels alone.
func TestDropBlankLODSiblings(t *testing.T) {
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{}}
	flat := render3d.Mesh{Positions: []math3d.Vec3{{X: 0}, {X: 1}, {X: 1}}, Indices: []uint32{0, 1, 2}}
	solid := render3d.Mesh{Positions: []math3d.Vec3{{X: 0}, {X: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2}}
	add := func(name string, m render3d.Mesh) *scenemodel.Drawable {
		n := scene3d.NewNode(name)
		if err := root.AddChild(n); err != nil {
			t.Fatal(err)
		}
		b.Objects[name] = n
		d := &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{Mesh: m}}}
		b.Drawables = append(b.Drawables, d)
		return d
	}
	add("decals", flat)
	add("decals_LOD1", flat)
	add("body_LOD1", solid)
	shaped := add("lids_LOD1", flat)
	if err := shaped.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "blink", Positions: []math3d.Vec3{{}, {}, {Y: 1}}}}); err != nil {
		t.Fatal(err)
	}
	if tris, verts, blank := BlankDrawable(shaped, true); !blank || tris != 1 || verts != 3 {
		t.Errorf("lids without their shapes: blank %v, %d triangles, %d vertices", blank, tris, verts)
	}
	dropped := DropBlankLODSiblings(b, 1)
	if !slices.Equal(dropped, []string{"decals_LOD1"}) {
		t.Fatalf("dropped %+v, want decals_LOD1 alone", dropped)
	}
	var left []string
	for _, d := range b.Drawables {
		left = append(left, d.Node.Name)
	}
	if !slices.Equal(left, []string{"decals", "body_LOD1", "lids_LOD1"}) {
		t.Errorf("drawables %v", left)
	}
	if _, ok := b.Objects["decals_LOD1"]; ok {
		t.Error("the dropped level keeps its object")
	}
	if len(root.Children()) != 3 {
		t.Errorf("root has %d children, want the dropped node removed", len(root.Children()))
	}
}

// TestImageName strips the "image <n> (...)" wrappers each NSGo Game load adds, keeping what kiln appended between loads.
func TestImageName(t *testing.T) {
	for in, want := range map[string]string{
		"image 0 (image 0 (image 0 (image 0 (tide-healer-mesh_baseColor) (toon))))": "tide-healer-mesh_baseColor (toon)",
		"image 1 (image 1 (image 2 (texture_pbr_metallic-texture_pbr_roughness)))":  "texture_pbr_metallic-texture_pbr_roughness",
		"image 3 (FaceDecals_baseColor)":                                            "FaceDecals_baseColor",
		"image 3":                                                                   "",
		"image 2 (image 2)":                                                         "",
		"hair (image 4 (x))":                                                        "hair (x)",
		"my image 4 (raw)":                                                          "my image 4 (raw)",
		"albedo":                                                                    "albedo",
		"image 1 (a (b) c)":                                                         "a (b) c",
		"image 7 (unbalanced":                                                       "image 7 (unbalanced",
	} {
		if got := imageName(in); got != want {
			t.Errorf("imageName(%q) = %q, want %q", in, got, want)
		}
	}
}
