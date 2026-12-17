package scene

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TestUnpackGLBLODs puts MSFT_lod alternates, and the face decals WriteGLBMSFTLOD moved under the body's levels, back beside their finest node under names NSGo Game does not pair, and RepackGLBLODs writes the same chains again.
func TestUnpackGLBLODs(t *testing.T) {
	src := toonTestGLB(t, `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0,1,2,3,4,5]}],"nodes":[
		{"name":"body","mesh":0},
		{"name":"FaceDecals","mesh":0},
		{"name":"body_LOD1","mesh":0},
		{"name":"body_LOD2","mesh":0},
		{"name":"FaceDecals_LOD1","mesh":0},
		{"name":"FaceDecals_LOD2","mesh":0}],
		"meshes":[{"primitives":[{"attributes":{}}]}]}`)
	cov := []float32{0.25, 0.1, 0}
	msft, want, err := WriteGLBMSFTLOD(src, []string{"body", "FaceDecals"}, 3, cov)
	if err != nil {
		t.Fatal(err)
	}
	unpacked, chains, err := UnpackGLBLODs(msft)
	if err != nil {
		t.Fatal(err)
	}
	if !chains.MSFT || chains.Levels != 3 || !slices.Equal(chains.Coverage, cov) || !slices.Equal(chains.Bases, []string{"body", "FaceDecals"}) {
		t.Fatalf("chains %+v", chains)
	}
	doc := glbJSON(t, unpacked)
	var scenes []struct {
		Nodes []int `json:"nodes"`
	}
	var nodes []struct {
		Name       string          `json:"name"`
		Children   []int           `json:"children"`
		Extensions json.RawMessage `json:"extensions"`
	}
	if err := json.Unmarshal(doc["scenes"], &scenes); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		t.Fatal(err)
	}
	var roots []string
	for _, i := range scenes[0].Nodes {
		roots = append(roots, nodes[i].Name)
		if len(nodes[i].Children) > 0 || nodes[i].Extensions != nil {
			t.Errorf("node %s keeps children %v, extensions %s", nodes[i].Name, nodes[i].Children, nodes[i].Extensions)
		}
	}
	slices.Sort(roots)
	if !slices.Equal(roots, []string{"FaceDecals", "FaceDecals_LOD1" + lodLevelMark, "FaceDecals_LOD2" + lodLevelMark, "body", "body_LOD1" + lodLevelMark, "body_LOD2" + lodLevelMark}) {
		t.Errorf("scene roots %v, want every level beside its finest one", roots)
	}
	for _, name := range roots {
		if !chains.Member(name) {
			t.Errorf("%s is not a member of the chains", name)
		}
	}
	if chains.Member("lamp") {
		t.Error("lamp is a member of the chains")
	}
	repacked, got, err := RepackGLBLODs(unpacked, chains)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(repacked), lodLevelMark) {
		t.Error("repacked file keeps the level mark")
	}
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("repacked chains %s, want %s", gotJSON, wantJSON)
	}

	// A file without chains comes back as it was.
	if out, c, err := UnpackGLBLODs(src[:0:0]); err == nil || out != nil || len(c.Bases) != 0 {
		t.Errorf("empty input: %v, %+v, %v", out, c, err)
	}
	plain := toonTestGLB(t, `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"name":"rock","mesh":0}],"meshes":[{"primitives":[{"attributes":{}}]}]}`)
	if out, c, err := UnpackGLBLODs(plain); err != nil || string(out) != string(plain) || len(c.Bases) != 0 {
		t.Errorf("no chains: changed %v, chains %+v, %v", string(out) != string(plain), c, err)
	}
}

// TestPackLODDrawables folds the level drawables UnpackGLBLODs lays out back into Part.LODs of their finest drawable, removing the level nodes and objects, and drops the levels of a chain whose parts do not pair with its finest drawable's.
func TestPackLODDrawables(t *testing.T) {
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{}}
	add := func(name string, mat uint32, cols int) *scenemodel.Drawable {
		n := scene3d.NewNode(name)
		if err := root.AddChild(n); err != nil {
			t.Fatal(err)
		}
		d := &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{Mesh: gridMesh(cols, 1, 1, 1), MeshID: uint32(len(b.Drawables) + 1), MaterialID: mat}}}
		b.Drawables = append(b.Drawables, d)
		b.Objects[name] = n
		return d
	}
	board := add("Board", 1, 4)
	add("Board_LOD1"+lodLevelMark, 1, 1)
	trim := add("Trim", 2, 2)
	add("Trim_LOD1"+lodLevelMark, 3, 1)

	dropped := PackLODDrawables(b)
	if !slices.Equal(dropped, []string{"Trim"}) {
		t.Errorf("dropped %v, want [Trim]", dropped)
	}
	if len(b.Drawables) != 2 || b.Drawables[0] != board || b.Drawables[1] != trim || len(root.Children()) != 2 || len(b.Objects) != 2 {
		t.Fatalf("%d drawables, %d nodes, objects %v; want Board and Trim alone", len(b.Drawables), len(root.Children()), b.Objects)
	}
	p := board.Parts[0]
	if len(p.LODs) != 2 || p.LODs[0].MeshID != p.MeshID || p.LODs[1].Triangles != 2 || p.LODs[0].Triangles != 8 {
		t.Fatalf("Board levels %+v, want its own mesh then the 2-triangle level", p.LODs)
	}
	if len(trim.Parts[0].LODs) != 0 {
		t.Error("Trim kept levels whose material differs")
	}
	if c := UnpackPartLODs(b); !slices.Equal(c.Bases, []string{"Board"}) || c.Levels != 2 {
		t.Errorf("UnpackPartLODs after packing: %+v, want Board with 2 levels", c)
	}
}
