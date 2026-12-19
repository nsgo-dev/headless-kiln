package sceneface

import (
	"maps"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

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
