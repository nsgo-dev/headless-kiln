package sceneprojectbake

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestAttachLODLevels gives a scene's drawables coarser levels as Part.LODs and checks the material, morph targets, MeshIDs and joints each level draws with, the levels it leaves out or a drawable cannot have, and that detaching puts the scene back.
func TestAttachLODLevels(t *testing.T) {
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{}}
	lift := func(m render3d.Mesh, dz float32) []scenemodel.MorphTarget {
		return []scenemodel.MorphTarget{{Name: "lift", Positions: slices.Repeat([]math3d.Vec3{{Z: dz}}, len(m.Positions))}}
	}
	add := func(name string) *scenemodel.Drawable {
		n := scene3d.NewNode(name)
		if err := root.AddChild(n); err != nil {
			t.Fatal(err)
		}
		d := &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{Mesh: gridMesh(8, 1, 1, 1), MeshID: uint32(len(b.Drawables) + 1), MaterialID: 1, Material: scenemodel.Material{Name: "Wood"}}}}
		b.Drawables = append(b.Drawables, d)
		return d
	}
	board, lids, twin := add("Board"), add("Lids"), add("Twin")
	add("Twin")
	for _, d := range []*scenemodel.Drawable{board, lids} {
		if err := d.SetMorphTargets(0, lift(d.Parts[0].Mesh, 1)); err != nil {
			t.Fatal(err)
		}
	}
	joints := []*scene3d.Node{scene3d.NewNode("hip"), scene3d.NewNode("arm"), scene3d.NewNode("hand")}
	weigh := func(m render3d.Mesh, j uint16) *scenemodel.PartSkin {
		return &scenemodel.PartSkin{Joints: slices.Repeat([][4]uint16{{j}}, len(m.Positions)), Weights: slices.Repeat([]math3d.Vec4{{X: 1}}, len(m.Positions))}
	}
	board.Skin = &scenemodel.Skin{Name: "rig", Joints: joints}
	board.Parts[0].Skin = weigh(board.Parts[0].Mesh, 2)
	own := []scenemodel.PartLOD{{Mesh: board.Parts[0].Mesh}, {Mesh: gridMesh(4, 1, 1, 1)}}
	board.Parts[0].LODs = own

	level := func(d *scenemodel.Drawable, m render3d.Mesh, dz float32) []scenemodel.Part {
		c := *d
		c.Parts = slices.Clone(d.Parts)
		c.Parts[0].Mesh, c.Parts[0].MeshID, c.Parts[0].LODs = m, 1, nil
		c.Parts[0].Skin = nil
		if err := c.SetMorphTargets(0, lift(m, dz)); err != nil {
			t.Fatal(err)
		}
		return c.Parts
	}
	flat := gridMesh(1, 1, 1, 1)
	for i := range flat.Positions {
		flat.Positions[i] = math3d.Vec3{}
	}
	near, far := level(board, gridMesh(3, 1, 1, 1), 2), level(board, gridMesh(2, 1, 1, 1), 3)
	near[0].Skin, far[0].Skin = weigh(near[0].Mesh, 2), weigh(far[0].Mesh, 1)
	near[0].MeshID, far[0].MeshID = 40, 41
	far[0].MaterialID, far[0].Material = 7, scenemodel.Material{}
	levels := []scenelod.LODParts{{board: near, lids: level(lids, flat, 1), twin: twin.Parts}, {board: far, lids: level(lids, flat, 1), twin: twin.Parts}}
	skins := []map[*scenemodel.Drawable]*scenemodel.Skin{nil, {board: {Name: "rig_LOD2", Joints: []*scene3d.Node{joints[0], joints[2]}}}}
	att, detach, err := scenelod.AttachLODLevels(b, levels, scenelod.LODAttachOptions{
		Skins:      skins,
		KeepShapes: func(d *scenemodel.Drawable, n int) bool { return n < 2 },
		DropBlank:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(att.Nodes, []string{"Board", "Lids"}) || len(att.Skipped) != 2 || !slices.Equal(att.Replaced, []string{"Board"}) {
		t.Errorf("attached %+v, want Board and Lids, the Twins skipped and Board's own level replaced", att)
	}
	lods := board.Parts[0].LODs
	if len(lods) != 3 || lods[1].Triangles != 6 || lods[2].Triangles != 4 {
		t.Fatalf("Board has levels %+v, want 3", lods)
	}
	if lods[1].Material != nil || lods[2].Material == nil || lods[2].MaterialID != 7 || lods[2].Material.Name != "material_7" {
		t.Errorf("levels draw %v and %v, want the part's material, then their own under its export name", lods[1].Material, lods[2].Material)
	}
	if ids := []uint32{lods[1].MeshID, lods[2].MeshID}; ids[0] <= 4 || ids[1] <= 4 || ids[0] == ids[1] {
		t.Errorf("levels have MeshIDs %v, want new ones", ids)
	}
	if len(lods[1].SkinJoints) != 0 || !slices.Equal(lods[2].SkinJoints, []int{0, 2}) || lods[2].Skin.Joints[0][0] != 2 {
		t.Errorf("level 2 lists joints %v and is weighted to joint %d, want [0 2] and 2", lods[2].SkinJoints, lods[2].Skin.Joints[0][0])
	}
	if near, far := board.LODMorphTargets(0, 1), board.LODMorphTargets(0, 2); len(near) != 1 || near[0].Positions[0].Z != 2 || len(far) != 0 {
		t.Errorf("levels have targets %+v and %+v, want lift by 2 and none", near, far)
	}
	if l := lids.Parts[0].LODs; len(l) != 3 || len(l[1].Mesh.Positions) == 0 || len(l[2].Mesh.Positions) != 0 {
		t.Errorf("Lids levels %+v, want the one its targets open and the blank one hidden", l)
	}
	if c := scenelod.PartLODChains(b); !slices.Equal(c.Bases, []string{"Board", "Lids"}) || c.Levels != 3 {
		t.Errorf("chains %+v, want Board and Lids with 3 levels", c)
	}
	detach()
	if got := board.Parts[0].LODs; len(got) != 2 || &got[0] != &own[0] || lids.Parts[0].LODs != nil {
		t.Errorf("detached levels %+v, want the scene's own", got)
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

// levelParts sums up each drawable in b as its node name and the material and triangle count of each part.
func levelParts(b *scenemodel.Built) []string {
	var out []string
	for _, d := range b.Drawables {
		s := d.Node.Name
		for _, p := range d.Parts {
			s += fmt.Sprintf(" %d:%d", p.MaterialID, len(p.Mesh.Indices)/3)
		}
		out = append(out, s)
	}
	return out
}

// TestUnpackPartLODsSplit unpacks a chain whose coarser levels draw more and fewer parts than its finest drawable, and checks each level's parts, materials and mesh name.
func TestUnpackPartLODsSplit(t *testing.T) {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("Board")
	if err := root.AddChild(n); err != nil {
		t.Fatal(err)
	}
	mats := []*scenemodel.Material{nil, {Name: "Wood"}, {Name: "Trim"}}
	mesh := func(cols int) render3d.Mesh { return gridMesh(cols, 1, 1, 1) }
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{"Board": n}, Drawables: []*scenemodel.Drawable{{Node: n, Object: "Board", MeshName: "Plank", Parts: []scenemodel.Part{
		{Mesh: mesh(8), MeshID: 1, MaterialID: 1, Material: *mats[1], LODs: []scenemodel.PartLOD{
			{Mesh: mesh(8), MeshID: 1},
			{Mesh: mesh(4), MeshID: 3, MaterialID: 2, Material: mats[2], Extra: []scenemodel.PartLOD{{Mesh: mesh(2), MeshID: 5, MaterialID: 1, Material: mats[1]}}},
			{Mesh: mesh(1), MeshID: 6, MaterialID: 2, Material: mats[2]},
		}},
		{Mesh: mesh(7), MeshID: 2, MaterialID: 2, Material: *mats[2], LODs: []scenemodel.PartLOD{
			{Mesh: mesh(7), MeshID: 2},
			{Mesh: mesh(3), MeshID: 4, MaterialID: 1, Material: mats[1]},
			{},
		}},
	}}}}
	if c := scenelod.UnpackPartLODs(b); c.Levels != 3 || !slices.Equal(c.Bases, []string{"Board"}) {
		t.Errorf("UnpackPartLODs: %+v, want Board with 3 levels", c)
	}
	mark := scenelod.LodLevelMark
	if got, want := levelParts(b), []string{"Board 1:16 2:14", "Board_LOD1" + mark + " 2:8 1:6 1:4", "Board_LOD2" + mark + " 2:2"}; !slices.Equal(got, want) {
		t.Errorf("unpacked %q, want %q", got, want)
	}
	for k, name := range []string{"Plank", "Plank_LOD1", "Plank_LOD2"} {
		if k < len(b.Drawables) && b.Drawables[k].MeshName != name {
			t.Errorf("level %d draws mesh %q, want %q", k, b.Drawables[k].MeshName, name)
		}
	}
}

// TestUnpackPartLODsNarrowsSkins checks that a level limited to some of its drawable's joints (PartLOD.SkinJoints) unpacks with a skin of those joints alone.
func TestUnpackPartLODsNarrowsSkins(t *testing.T) {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("Body")
	if err := root.AddChild(n); err != nil {
		t.Fatal(err)
	}
	joints := []*scene3d.Node{scene3d.NewNode("hip"), scene3d.NewNode("finger"), scene3d.NewNode("arm")}
	weigh := func(m render3d.Mesh, j uint16) *scenemodel.PartSkin {
		return &scenemodel.PartSkin{Joints: slices.Repeat([][4]uint16{{j}}, len(m.Positions)), Weights: slices.Repeat([]math3d.Vec4{{X: 1}}, len(m.Positions))}
	}
	fine, coarse := gridMesh(4, 1, 1, 1), gridMesh(1, 1, 1, 1)
	skin := &scenemodel.Skin{Name: "rig", Joints: joints}
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{"Body": n}, Drawables: []*scenemodel.Drawable{{Node: n, Object: "Body", Skin: skin, Parts: []scenemodel.Part{{Mesh: fine, MeshID: 1, Skin: weigh(fine, 1), LODs: []scenemodel.PartLOD{
		{Mesh: fine, MeshID: 1, Skin: weigh(fine, 1)},
		{Mesh: coarse, MeshID: 2, Skin: weigh(coarse, 2), SkinJoints: []int{0, 2}},
	}}}}}}
	if c := scenelod.UnpackPartLODs(b); c.Levels != 2 || len(b.Drawables) != 2 {
		t.Fatalf("UnpackPartLODs: %+v with %d drawables, want Body with 2 levels", c, len(b.Drawables))
	}
	lv := b.Drawables[1]
	if b.Drawables[0].Skin != skin || !slices.Equal(lv.Skin.Joints, []*scene3d.Node{joints[0], joints[2]}) || lv.Skin.Name != "rig_LOD1" {
		t.Errorf("the level is skinned to %d joints as %q, want hip and arm as rig_LOD1", len(lv.Skin.Joints), lv.Skin.Name)
	}
	if js := lv.Parts[0].Skin.Joints[0]; js[0] != 1 {
		t.Errorf("the level is weighted to joint %d of its skin, want 1", js[0])
	}
}

// TestUnpackPartLODsKeepsExtraMorphs checks that a part a level draws beyond its drawable's own keeps its morph targets in the level's drawable.
func TestUnpackPartLODsKeepsExtraMorphs(t *testing.T) {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("Board")
	if err := root.AddChild(n); err != nil {
		t.Fatal(err)
	}
	fine, coarse, extra := gridMesh(4, 1, 1, 1), gridMesh(2, 1, 1, 1), gridMesh(1, 1, 1, 1)
	lift := func(m render3d.Mesh, dz float32) []scenemodel.MorphTarget {
		return []scenemodel.MorphTarget{{Name: "lift", Positions: slices.Repeat([]math3d.Vec3{{Z: dz}}, len(m.Positions))}}
	}
	// chain returns a drawable whose level 1 is lv, with morph targets of its own.
	chain := func(lv scenemodel.PartLOD, dz float32) *scenemodel.Drawable {
		d := &scenemodel.Drawable{Node: n, Object: "Board", Parts: []scenemodel.Part{{Mesh: fine, MeshID: 1, MaterialID: 1, LODs: []scenemodel.PartLOD{{Mesh: fine, MeshID: 1}, lv}}}}
		if err := d.SetMorphTargets(0, lift(fine, 1)); err != nil {
			t.Fatal(err)
		}
		if err := d.SetLODMorphTargets(0, 1, lift(lv.Mesh, dz)); err != nil {
			t.Fatal(err)
		}
		return d
	}
	mat := scenemodel.Material{Name: "Wood"}
	d := chain(scenemodel.PartLOD{Mesh: coarse, MeshID: 2}, 2)
	d.Parts[0].LODs[1].Extra = []scenemodel.PartLOD{chain(scenemodel.PartLOD{Mesh: extra, MeshID: 3, Material: &mat, MaterialID: 1}, 3).Parts[0].LODs[1]}
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{"Board": n}, Drawables: []*scenemodel.Drawable{d}}
	if c := scenelod.UnpackPartLODs(b); c.Levels != 2 || len(b.Drawables) != 2 || len(b.Drawables[1].Parts) != 2 {
		t.Fatalf("UnpackPartLODs: %+v giving %q, want a level of 2 parts", c, levelParts(b))
	}
	for pi, m := range []render3d.Mesh{coarse, extra} {
		targets := b.Drawables[1].MorphTargets(pi)
		if len(targets) != 1 || len(targets[0].Positions) != len(m.Positions) || targets[0].Positions[0].Z != float32(pi+2) {
			t.Errorf("part %d morph targets %+v, want its own lift by %d", pi, targets, pi+2)
		}
	}
}
