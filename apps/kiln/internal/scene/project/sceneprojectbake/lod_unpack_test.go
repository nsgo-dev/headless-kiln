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
	place := scene3d.NewNode("Board_LOD1")
	if err := root.AddChild(place); err != nil {
		t.Fatal(err)
	}
	board.LODNodes = []scenemodel.LODNode{{}, {Node: place, MeshName: "Old"}}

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
	if board.LODNodes != nil || place.Parent() != nil {
		t.Errorf("Board's new levels have what the replaced ones had of their own, %+v", board.LODNodes)
	}
	anims := []scenemodel.GLBAnimation{{Name: "nod", Channels: []scenemodel.GLBChannel{{Node: place, Path: scenemodel.GLBPathWeights}, {Node: board.Node, Path: scenemodel.GLBPathWeights}}}}
	if kept := att.KeptAnimations(anims); len(kept) != 1 || len(kept[0].Channels) != 1 || kept[0].Channels[0].Node != board.Node || len(anims[0].Channels) != 2 {
		t.Errorf("kept %+v of %+v, want the clip on Board alone", kept, anims)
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
	if ln := board.LODNodes; len(ln) != 2 || ln[1].MeshName != "Old" || place.Parent() != root {
		t.Errorf("detached level nodes %+v, want the scene's own", ln)
	}
}

// TestTakeLODLevelsKeepsLevelMaterialAndMorphs checks that a level TakeLODLevels takes out draws with the level's own material and morph targets and the drawable's weights, not its finest part's.
func TestTakeLODLevelsKeepsLevelMaterialAndMorphs(t *testing.T) {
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
	ratios := scenelod.LODRatios(b.Drawables[0])
	chain := takeChain(t, b, 2)
	lv := chain[1]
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
	if err := scenelod.PutLODLevels(b, chain, ratios); err != nil {
		t.Fatal(err)
	}
	lods := d.Parts[0].LODs
	if len(lods) != 2 || lods[1].Material == nil || lods[1].MaterialID != 2 || lods[1].Material.Name != "Card" || lods[1].Triangles != 2 {
		t.Fatalf("put back %+v, want the level with its Card", lods)
	}
	if targets := d.LODMorphTargets(0, 1); len(targets) != 1 || targets[0].Positions[0].Z != 2 {
		t.Errorf("put back morph targets %+v, want the level's own lift", targets)
	}
}

// takeChain takes the levels of b's one chain, which must have levels of them, out of Part.LODs.
func takeChain(t *testing.T, b *scenemodel.Built, levels int) []*scenemodel.Drawable {
	t.Helper()
	d := b.Drawables[0]
	chains := scenelod.TakeLODLevels(b)
	if len(chains) != 1 || len(chains[0]) != levels || chains[0][0] != d || d.Parts[0].LODs != nil || len(b.Drawables) != 1 {
		t.Fatalf("TakeLODLevels: %d chains, want one of %d levels, its drawable without them", len(chains), levels)
	}
	return chains[0]
}

// levelParts sums up each drawable of chain as its node name and the material and triangle count of each part.
func levelParts(chain []*scenemodel.Drawable) []string {
	var out []string
	for _, d := range chain {
		s := d.Node.Name
		for _, p := range d.Parts {
			s += fmt.Sprintf(" %d:%d", p.MaterialID, len(p.Mesh.Indices)/3)
		}
		out = append(out, s)
	}
	return out
}

// TestTakeLODLevelsSplit takes out a chain whose coarser levels draw more and fewer parts than its finest drawable, and checks each level's parts, materials and mesh name.
func TestTakeLODLevelsSplit(t *testing.T) {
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
	d := b.Drawables[0]
	before := partLevels(d)
	ratios := scenelod.LODRatios(b.Drawables[0])
	chain := takeChain(t, b, 3)
	if got, want := levelParts(chain), []string{"Board 1:16 2:14", "Board_LOD1 2:8 1:6 1:4", "Board_LOD2 2:2"}; !slices.Equal(got, want) {
		t.Errorf("took out %q, want %q", got, want)
	}
	if err := scenelod.PutLODLevels(b, chain, ratios); err != nil {
		t.Fatal(err)
	}
	if got := partLevels(d); !slices.Equal(got, before) {
		t.Errorf("put back %q, want %q", got, before)
	}
}

// partLevels sums up the levels of each part of d as the material and triangle count each draws with, - where it draws nothing, and those of the extra parts of the level.
func partLevels(d *scenemodel.Drawable) []string {
	var out []string
	for pi := range d.Parts {
		p := &d.Parts[pi]
		s := fmt.Sprint(pi)
		for k, lv := range p.LODs {
			if len(lv.Mesh.Positions) == 0 {
				s += " -"
				continue
			}
			_, id := p.LODMaterial(k)
			s += fmt.Sprintf(" %d:%d", id, len(lv.Mesh.Indices)/3)
			for _, x := range lv.Extra {
				s += fmt.Sprintf("+%d:%d", x.MaterialID, len(x.Mesh.Indices)/3)
			}
		}
		out = append(out, s)
	}
	return out
}

// TestTakeLODLevelsNarrowsSkins checks that a level limited to some of its drawable's joints (PartLOD.SkinJoints) comes out with a skin of those joints alone, and a rigid one without a skin.
func TestTakeLODLevelsNarrowsSkins(t *testing.T) {
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("Body")
	if err := root.AddChild(n); err != nil {
		t.Fatal(err)
	}
	joints := []*scene3d.Node{scene3d.NewNode("hip"), scene3d.NewNode("finger"), scene3d.NewNode("arm")}
	weigh := func(m render3d.Mesh, j uint16) *scenemodel.PartSkin {
		return &scenemodel.PartSkin{Joints: slices.Repeat([][4]uint16{{j}}, len(m.Positions)), Weights: slices.Repeat([]math3d.Vec4{{X: 1}}, len(m.Positions))}
	}
	fine, coarse, card := gridMesh(4, 1, 1, 1), gridMesh(1, 1, 1, 1), gridMesh(1, 1, 1, 1)
	skin := &scenemodel.Skin{Name: "rig", Joints: joints}
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{"Body": n}, Drawables: []*scenemodel.Drawable{{Node: n, Object: "Body", Skin: skin, Parts: []scenemodel.Part{{Mesh: fine, MeshID: 1, Skin: weigh(fine, 1), LODs: []scenemodel.PartLOD{
		{Mesh: fine, MeshID: 1, Skin: weigh(fine, 1)},
		{Mesh: coarse, MeshID: 2, Skin: weigh(coarse, 2), SkinJoints: []int{0, 2}},
		{Mesh: card, MeshID: 3},
	}}}}}}
	ratios := scenelod.LODRatios(b.Drawables[0])
	chain := takeChain(t, b, 3)
	lv := chain[1]
	if b.Drawables[0].Skin != skin || !slices.Equal(lv.Skin.Joints, []*scene3d.Node{joints[0], joints[2]}) || lv.Skin.Name != "rig_LOD1" {
		t.Errorf("the level is skinned to %d joints as %q, want hip and arm as rig_LOD1", len(lv.Skin.Joints), lv.Skin.Name)
	}
	if js := lv.Parts[0].Skin.Joints[0]; js[0] != 1 {
		t.Errorf("the level is weighted to joint %d of its skin, want 1", js[0])
	}
	if far := chain[2]; far.Skin != nil || far.Parts[0].Skin != nil {
		t.Errorf("the rigid level has skin %v", far.Skin)
	}
	if err := scenelod.PutLODLevels(b, chain, ratios); err != nil {
		t.Fatal(err)
	}
	if l := b.Drawables[0].Parts[0].LODs[1]; !slices.Equal(l.SkinJoints, []int{0, 2}) || l.Skin.Joints[0][0] != 2 {
		t.Errorf("put back joints %v weighted to joint %d, want [0 2] and 2", l.SkinJoints, l.Skin.Joints[0][0])
	}
	if l := b.Drawables[0].Parts[0].LODs[2]; l.Skin != nil || len(l.SkinJoints) != 0 || len(l.Mesh.Positions) != len(card.Positions) {
		t.Errorf("put back rigid level %+v, want its card without influences", l)
	}
}

// TestTakeLODLevelsKeepsExtraMorphs checks that a part a level draws beyond its drawable's own keeps its morph targets in the level's drawable.
func TestTakeLODLevelsKeepsExtraMorphs(t *testing.T) {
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
	taken := takeChain(t, b, 2)
	if len(taken[1].Parts) != 2 {
		t.Fatalf("took out %q, want a level of 2 parts", levelParts(taken))
	}
	for pi, m := range []render3d.Mesh{coarse, extra} {
		targets := taken[1].MorphTargets(pi)
		if len(targets) != 1 || len(targets[0].Positions) != len(m.Positions) || targets[0].Positions[0].Z != float32(pi+2) {
			t.Errorf("part %d morph targets %+v, want its own lift by %d", pi, targets, pi+2)
		}
	}
	// Taken out again, the extra part still has them.
	if err := scenelod.PutLODLevels(b, taken, nil); err != nil {
		t.Fatal(err)
	}
	if again := takeChain(t, b, 2)[1]; len(again.Parts) != 2 || len(again.MorphTargets(1)) != 1 || again.MorphTargets(1)[0].Positions[0].Z != 3 {
		t.Errorf("put back and took out %q, want the extra part with its lift by 3", levelParts([]*scenemodel.Drawable{again}))
	}
}

// TestTakeLODLevelsKeepsOwn checks that what a level has of its own survives a round trip through TakeLODLevels and PutLODLevels: the node it stands at, its material variants, the weights it is posed with, its thresholds and what LODNodes says of it.
func TestTakeLODLevelsKeepsOwn(t *testing.T) {
	root := scene3d.NewNode("root")
	n, own := scene3d.NewNode("Board"), scene3d.NewNode("Board_LOD1")
	own.SetPosition(math3d.Vec3{X: 3})
	for _, c := range []*scene3d.Node{n, own} {
		if err := root.AddChild(c); err != nil {
			t.Fatal(err)
		}
	}
	red := scenemodel.Material{Name: "Red"}
	fine, coarse, card := gridMesh(4, 1, 1, 1), gridMesh(2, 1, 1, 1), gridMesh(1, 1, 1, 1)
	shared := []scenemodel.PartVariant{{Variant: 0, Material: red, MaterialID: 3}}
	mine := []scenemodel.PartVariant{{Variant: 1, Material: red, MaterialID: 3}}
	d := &scenemodel.Drawable{Node: n, Object: "Board", Parts: []scenemodel.Part{{Mesh: fine, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "Wood"}, Variants: shared, LODs: []scenemodel.PartLOD{
		{Mesh: fine, MeshID: 1, MinScreenRatio: 0.5},
		{Mesh: coarse, MeshID: 2, MinScreenRatio: 0.2, Variants: mine},
		{Mesh: card, MeshID: 3, Variants: []scenemodel.PartVariant{}},
	}}}}
	d.LODNodes = []scenemodel.LODNode{{}, {Node: own, Extras: []byte(`{"tag":1}`), MeshName: "Cube.003"}, {}}
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{"Board": n}, Drawables: []*scenemodel.Drawable{d}}
	for k, m := range []render3d.Mesh{fine, coarse, card} {
		targets := []scenemodel.MorphTarget{{Name: "lift", Positions: slices.Repeat([]math3d.Vec3{{Z: 1}}, len(m.Positions))}}
		var err error
		if k == 0 {
			err = d.SetMorphTargets(0, targets)
		} else {
			err = d.SetLODMorphTargets(0, k, targets)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := d.SetMorphWeights([]float32{0.25}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetLODMorphWeights(1, []float32{0.75}); err != nil {
		t.Fatal(err)
	}
	ratios := scenelod.LODRatios(d)
	if !slices.Equal(ratios, []float32{0.5, 0.2, 0}) {
		t.Fatalf("ratios %v, want those of the levels", ratios)
	}
	chain := takeChain(t, b, 3)
	if chain[1].Node != own || chain[2].Node == own || chain[2].Node == n {
		t.Errorf("levels stand at %q and %q, want the one with a node of its own there", chain[1].Node.Name, chain[2].Node.Name)
	}
	if w := chain[1].MorphWeights(); !slices.Equal(w, []float32{0.75}) {
		t.Errorf("level 1 is posed with %v, want its own [0.75]", w)
	}
	if v := chain[1].Parts[0].Variants; len(v) != 1 || v[0].Variant != 1 || len(chain[2].Parts[0].Variants) != 0 {
		t.Errorf("levels have variants %+v and %+v, want variant 1 and none", v, chain[2].Parts[0].Variants)
	}
	if err := scenelod.PutLODLevels(b, chain, ratios); err != nil {
		t.Fatal(err)
	}
	lods := d.Parts[0].LODs
	if got := scenelod.LODRatios(d); !slices.Equal(got, ratios) {
		t.Errorf("put back ratios %v, want %v", got, ratios)
	}
	if len(lods) != 3 || len(lods[1].Variants) != 1 || lods[1].Variants[0].Variant != 1 || lods[2].Variants == nil || len(lods[2].Variants) != 0 {
		t.Fatalf("put back %+v, want level 1 with its variant and level 2 without any", lods)
	}
	if ln := d.LODNodes; len(ln) != 3 || ln[1].Node != own || string(ln[1].Extras) != `{"tag":1}` || ln[1].MeshName != "Cube.003" {
		t.Errorf("put back nodes %+v, want level 1's own", ln)
	}
	if w := d.LODMorphWeights(1); !slices.Equal(w, []float32{0.75}) {
		t.Errorf("put back weights %v, want level 1's own [0.75]", w)
	}
	if w := d.MorphWeights(); !slices.Equal(w, []float32{0.25}) {
		t.Errorf("finest weights %v, want [0.25] kept", w)
	}
}
