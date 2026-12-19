package sceneprojectbake

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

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
	add("Board_LOD1"+scenelod.LodLevelMark, 1, 1)
	trim := add("Trim", 2, 2)
	add("Trim_LOD1"+scenelod.LodLevelMark, 3, 1)

	dropped := scenelod.PackLODDrawables(b)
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
	if c := scenelod.UnpackPartLODs(b); !slices.Equal(c.Bases, []string{"Board"}) || c.Levels != 2 {
		t.Errorf("UnpackPartLODs after packing: %+v, want Board with 2 levels", c)
	}
}
