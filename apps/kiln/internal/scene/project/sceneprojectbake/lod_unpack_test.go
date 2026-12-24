package sceneprojectbake

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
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

// TestUnpackPartLODsKeepsLevelMaterialAndMorphs checks that a level UnpackPartLODs lays out draws with the level's own material and morph targets and the drawable's weights, not its finest part's.
func TestUnpackPartLODsKeepsLevelMaterialAndMorphs(t *testing.T) {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("Board")
	if err := root.AddChild(n); err != nil {
		t.Fatal(err)
	}
	fine, coarse := gridMesh(4, 1, 1, 1), gridMesh(1, 1, 1, 1)
	card := scenemodel.Material{Name: "Card"}
	d := &scenemodel.Drawable{Node: n, Object: "Board", Parts: []scenemodel.Part{{Mesh: fine, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "Wood"}, LODs: []scenemodel.PartLOD{{Mesh: fine, MeshID: 1}, {Mesh: coarse, MeshID: 2, Material: &card, MaterialID: 2}}}}}
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{"Board": n}, Drawables: []*scenemodel.Drawable{d}}
	lift := func(count int, dz float32) []scenemodel.MorphTarget {
		return []scenemodel.MorphTarget{{Name: "lift", Positions: slices.Repeat([]math3d.Vec3{{Z: dz}}, count)}}
	}
	if err := d.SetMorphTargets(0, lift(len(fine.Positions), 1)); err != nil {
		t.Fatal(err)
	}
	if err := d.SetLODMorphTargets(0, 1, lift(len(coarse.Positions), 2)); err != nil {
		t.Fatal(err)
	}
	if err := d.SetMorphWeights([]float32{0.5}); err != nil {
		t.Fatal(err)
	}
	if c := scenelod.UnpackPartLODs(b); c.Levels != 2 || len(b.Drawables) != 2 {
		t.Fatalf("UnpackPartLODs: %+v with %d drawables, want Board with 2 levels", c, len(b.Drawables))
	}
	lv := b.Drawables[1]
	if p := lv.Parts[0]; p.MaterialID != 2 || p.Material.Name != "Card" {
		t.Errorf("level draws material %d %q, want the level's Card", p.MaterialID, p.Material.Name)
	}
	targets := lv.MorphTargets(0)
	if len(targets) != 1 || targets[0].Name != "lift" || len(targets[0].Positions) != len(coarse.Positions) || targets[0].Positions[0].Z != 2 {
		t.Fatalf("level morph targets %+v, want the level's own lift", targets)
	}
	if w := lv.MorphWeights(); !slices.Equal(w, []float32{0.5}) {
		t.Errorf("level weights %v, want the drawable's [0.5]", w)
	}
	if w := d.MorphWeights(); !slices.Equal(w, []float32{0.5}) {
		t.Errorf("finest weights %v, want [0.5] kept", w)
	}
}
