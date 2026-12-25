package sceneface

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestBlankDrawable reports a drawable without area at rest as blank unless a morph target it keeps can open it.
func TestBlankDrawable(t *testing.T) {
	flat := render3d.Mesh{Positions: []math3d.Vec3{{X: 0}, {X: 1}, {X: 1}}, Indices: []uint32{0, 1, 2}}
	solid := render3d.Mesh{Positions: []math3d.Vec3{{X: 0}, {X: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2}}
	build := func(name string, m render3d.Mesh, shapes ...string) *scenemodel.Drawable {
		d := &scenemodel.Drawable{Node: scene3d.NewNode(name), Parts: []scenemodel.Part{{Mesh: m}}}
		for _, s := range shapes {
			if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: s, Positions: []math3d.Vec3{{}, {}, {Y: 1}}}}); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	for _, c := range []struct {
		d                    *scenemodel.Drawable
		blank, withoutShapes bool
	}{
		{build("decals", flat), true, true},
		{build("body", solid), false, false},
		{build("lids", flat, "happy"), false, true},
		// Face decals keep every shape, so a shape can still open their level; a blink elsewhere goes with the rest.
		{build("eyes", flat, "blink"), false, true},
		{build("FaceDecals2", flat, "happy"), false, false},
	} {
		if tris, verts, blank := BlankDrawable(c.d, false); blank != c.blank || blank && (tris != 1 || verts != 3) {
			t.Errorf("%s: blank %v with %d triangles, %d vertices, want %v", c.d.Node.Name, blank, tris, verts, c.blank)
		}
		if _, _, blank := BlankDrawable(c.d, true); blank != c.withoutShapes {
			t.Errorf("%s without its shapes: blank %v, want %v", c.d.Node.Name, blank, c.withoutShapes)
		}
	}
}

// TestKeepLODShapes keeps the shapes of the finest levels and, on every level, of face decals.
func TestKeepLODShapes(t *testing.T) {
	if KeepLODShapes(0) != nil {
		t.Error("a keep of 0 limits the shapes")
	}
	keep := KeepLODShapes(2)
	for name, want := range map[string][]bool{"body": {true, true, false}, "brows_LOD0": {true, true, false}, "FaceDecals": {true, true, true}, "FaceDecals_LOD0": {true, true, true}} {
		d := &scenemodel.Drawable{Node: scene3d.NewNode(name)}
		for n, w := range want {
			if got := keep(d, n); got != w {
				t.Errorf("%s keeps its shapes at level %d: %v, want %v", name, n, got, w)
			}
		}
	}
}
