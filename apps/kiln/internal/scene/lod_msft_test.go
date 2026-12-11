package scene

import (
	"encoding/json"
	"fmt"
	"maps"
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
	if err := shaped.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "happy", Positions: []math3d.Vec3{{}, {}, {Y: 1}}}}); err != nil {
		t.Fatal(err)
	}
	if tris, verts, blank := BlankDrawable(shaped, true); !blank || tris != 1 || verts != 3 {
		t.Errorf("lids without their shapes: blank %v, %d triangles, %d vertices", blank, tris, verts)
	}
	// Face decals keep every shape, so a shape can still open their level; a blink elsewhere goes with the rest.
	blinking := &scenemodel.Drawable{Node: scene3d.NewNode("eyes_LOD1"), Parts: []scenemodel.Part{{Mesh: flat}}}
	if err := blinking.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "blink", Positions: []math3d.Vec3{{}, {}, {Y: 1}}}}); err != nil {
		t.Fatal(err)
	}
	if _, _, blank := BlankDrawable(blinking, true); !blank {
		t.Errorf("%s is not blank without its shapes", blinking.Node.Name)
	}
	decals := &scenemodel.Drawable{Node: scene3d.NewNode("FaceDecals2_LOD1"), Parts: []scenemodel.Part{{Mesh: flat}}}
	if err := decals.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "happy", Positions: []math3d.Vec3{{}, {}, {Y: 1}}}}); err != nil {
		t.Fatal(err)
	}
	if _, _, blank := BlankDrawable(decals, true); blank {
		t.Errorf("%s is blank without the shapes it keeps", decals.Node.Name)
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

// TestImageName takes off the one "image <n> (...)" wrapper an NSGo Game load adds, keeping a name the image really has, wrappers and all, and names kiln gave textures it made.
func TestImageName(t *testing.T) {
	for in, want := range map[string]string{
		"image 3 (FaceDecals_baseColor)":              "FaceDecals_baseColor",
		"image 0 (tide-healer-mesh_baseColor (toon))": "tide-healer-mesh_baseColor (toon)",
		"image 0 (image 1 (front))":                   "image 1 (front)",
		"image 3":                                     "",
		"image 2 (image 2)":                           "image 2",
		"hair (image 4 (x))":                          "hair (image 4 (x))",
		"my image 4 (raw)":                            "my image 4 (raw)",
		"albedo":                                      "albedo",
		"albedo (toon)":                               "albedo (toon)",
		"image 1 (a (b) c)":                           "a (b) c",
		"image 7 (unbalanced":                         "image 7 (unbalanced",
		"image x (y)":                                 "image x (y)",
	} {
		if got := imageName(in); got != want {
			t.Errorf("imageName(%q) = %q, want %q", in, got, want)
		}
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
	write := func(js string) ([]int, []node, GLBLODReport) {
		t.Helper()
		out, rep, err := WriteGLBMSFTLOD(toonTestGLB(t, js), []string{"body", "FaceDecals"}, 3, []float32{0.25, 0.1, 0})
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
	if len(rep.Chains) != 2 || rep.FirstChain() == nil || rep.FirstChain().Node != "body" || rep.Chains[1].Under != "body" || !slices.Equal(rep.Chains[1].Levels, []string{"FaceDecals_LOD1", "FaceDecals_LOD2"}) {
		t.Errorf("chains %+v", rep.Chains)
	}
	// A body level that moves its children would move the decals.
	_, nodes, rep = write(fmt.Sprintf(glb, "", `,"translation":[1,0,0]`, ""))
	if len(rep.Chains) != 2 || rep.Chains[1].Under != "" || nodes[1].Extensions.LOD == nil || len(nodes[0].Children) != 0 {
		t.Errorf("under a moved level: chains %+v, decals MSFT_lod %+v, body children %v; want a chain of the decals' own", rep.Chains, nodes[1].Extensions.LOD, nodes[0].Children)
	}
}

// TestDropLODMorphs takes every target off a coarser level of the body, its blinks and mouth shapes too, while face decals keep every shape and levels finer than keep are left alone.
func TestDropLODMorphs(t *testing.T) {
	tri := render3d.Mesh{Positions: []math3d.Vec3{{X: 0}, {X: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2}}
	moved := []math3d.Vec3{{}, {}, {Y: 1}}
	shaped := func(name string, parts int, shapes ...string) *scenemodel.Drawable {
		d := &scenemodel.Drawable{Node: scene3d.NewNode(name)}
		for range parts {
			d.Parts = append(d.Parts, scenemodel.Part{Mesh: tri})
		}
		for pi := range d.Parts {
			var ts []scenemodel.MorphTarget
			for _, s := range shapes {
				ts = append(ts, scenemodel.MorphTarget{Name: s, Positions: slices.Clone(moved)})
			}
			if err := d.SetMorphTargets(pi, ts); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	body := shaped("body_LOD1", 2, "blink", "happy", "viseme_aa")
	decals := shaped("FaceDecals_LOD1", 1, "happy")
	brows := shaped("brows_LOD1", 1, "browInnerUp")
	fine := shaped("brows_LOD0", 1, "browInnerUp")
	if err := DropLODMorphs([]*scenemodel.Drawable{body, decals, brows, fine}, 1); err != nil {
		t.Fatal(err)
	}
	moves := func(d *scenemodel.Drawable, pi int) map[string]bool {
		out := map[string]bool{}
		for _, mt := range d.MorphTargets(pi) {
			out[mt.Name] = slices.ContainsFunc(mt.Positions, func(p math3d.Vec3) bool { return p != (math3d.Vec3{}) })
		}
		return out
	}
	if len(body.MorphTargetNames()) != 0 {
		t.Errorf("body keeps %v", body.MorphTargetNames())
	}
	for pi := range body.Parts {
		if got := body.MorphTargets(pi); len(got) != 0 {
			t.Errorf("body part %d keeps %d targets", pi, len(got))
		}
	}
	if got := moves(decals, 0); !maps.Equal(got, map[string]bool{"happy": true}) {
		t.Errorf("decals targets %v", got)
	}
	if len(brows.MorphTargetNames()) != 0 {
		t.Errorf("brows keep %v", brows.MorphTargetNames())
	}
	if got := moves(fine, 0); !maps.Equal(got, map[string]bool{"browInnerUp": true}) {
		t.Errorf("the finest level's targets %v", got)
	}
}
