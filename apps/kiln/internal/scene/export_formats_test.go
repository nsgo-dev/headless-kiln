package scene

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
)

// TestEncodeOBJFlipsV checks that EncodeOBJ writes V bottom-up, as OBJ readers (Blender, and NSGo Game's importer, which flips it back) expect, while kiln meshes hold glTF's top-down V.
func TestEncodeOBJFlipsV(t *testing.T) {
	layer := scene3d.NewNode("main")
	n := scene3d.NewNode("tri")
	_ = layer.AddChild(n)
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{X: 0.1, Y: 0.2}, {X: 0.9, Y: 0.25}, {X: 0.1, Y: 0.75}},
		Indices:   []uint32{0, 1, 2},
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"tri": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "tri", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}}}},
	}
	data, _, _, err := EncodeOBJ(b, SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var vts []string
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.HasPrefix(line, "vt ") {
			vts = append(vts, line)
		}
	}
	want := []string{"vt 0.1 0.8", "vt 0.9 0.75", "vt 0.1 0.25"}
	if strings.Join(vts, "|") != strings.Join(want, "|") {
		t.Fatalf("vt lines = %q, want %q", vts, want)
	}
}

// TestEncode3MFLeavesOutTinyObjects checks that an object with fewer than four triangles, which 3MF cannot hold, is reported and left out rather than failing the package.
func TestEncode3MFLeavesOutTinyObjects(t *testing.T) {
	b := solidBuilt(t, solidPart{name: "box", mesh: mustMesh(cadcore.Box(0.02, 0.01, 0.03)), color: math3d.Vec4{X: 1, W: 1}})
	n := scene3d.NewNode("card")
	_ = b.Layers["main"].AddChild(n)
	b.Objects["card"] = n
	quad := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Z: 1}, {Z: 1}}, Indices: []uint32{0, 1, 2, 0, 2, 3}}
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: "card", Parts: []scenemodel.Part{{Mesh: quad, MeshID: 9, MaterialID: 9, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}}})
	data, tris, issues, err := Encode3MF(b, SolidOptions{})
	if err != nil {
		t.Fatalf("Encode3MF: %v", err)
	}
	if tris != 12 {
		t.Errorf("triangles = %d, want the box's 12", tris)
	}
	var card *SolidIssue
	for i := range issues {
		if issues[i].Object == "card" {
			card = &issues[i]
		}
	}
	if card == nil || !card.Omitted || !strings.Contains(card.String(), "left out of the 3MF") {
		t.Fatalf("card issue = %+v, want it reported as left out", card)
	}
	if len(data) == 0 {
		t.Fatal("no 3MF bytes")
	}
}
