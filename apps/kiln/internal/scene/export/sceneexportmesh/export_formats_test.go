package sceneexportmesh

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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
	data, _, _, err := EncodeOBJ(b, sceneexportsolid.SolidOptions{})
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
