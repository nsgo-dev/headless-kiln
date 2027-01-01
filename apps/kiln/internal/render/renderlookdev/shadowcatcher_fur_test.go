package renderlookdev

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestShadowOfFur checks that a coat of shells shades as one closed surface: triangle by triangle its masks would let light through here and keep it there, which shows as dark strokes along the edges between.
func TestShadowOfFur(t *testing.T) {
	ball, err := scenemodel.PrimitiveMesh(sceneformat.MeshSphere)
	if err != nil {
		t.Fatal(err)
	}
	node := scene3d.NewNode("ball")
	d := &scenemodel.Drawable{Node: node, Object: "ball", Parts: []scenemodel.Part{{Mesh: ball, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "white", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}}}
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{"ball": node}, Drawables: []*scenemodel.Drawable{d}}
	bare := len(collectShadowCatcherTris(b))
	st, err := furcoat.Grow(b, d, func(int, int) furcoat.Cover { return furcoat.Cover{Share: 1} }, furcoat.Options{Length: 0.05})
	if err != nil {
		t.Fatal(err)
	}
	tris := collectShadowCatcherTris(b)
	if len(tris) != bare+st.SkinTriangles {
		t.Fatalf("%d triangles cast the shadow of a ball of %d under a coat of %d shells of %d, want one shell's", len(tris), bare, st.Shells, st.SkinTriangles)
	}
	for _, tri := range tris {
		if tri.pass != 0 {
			t.Fatalf("a triangle of the fur lets %.2f of the light through", tri.pass)
		}
	}
}
