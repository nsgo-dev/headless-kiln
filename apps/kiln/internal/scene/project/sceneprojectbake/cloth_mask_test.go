package sceneprojectbake

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// clothStrip is a grid of quads in the z=0 plane, columns x0, x0+0.25, ... and rows y = 0, 0.25, 0.5.
func clothStrip(x0 float32, cols int) render3d.Mesh {
	var m render3d.Mesh
	for c := range cols {
		for r := range 3 {
			m.Positions = append(m.Positions, math3d.Vec3{X: x0 + 0.25*float32(c), Y: 0.25 * float32(r)})
		}
	}
	for c := range cols - 1 {
		for r := range 2 {
			a := uint32(c*3 + r)
			m.Indices = append(m.Indices, a, a+3, a+1, a+1, a+3, a+4)
		}
	}
	return m
}

// TestClothMaskBodyPinsAndWelds pins a strip where it passes through a body box, and checks that the copy of a column split between two parts gets one value, that the vertices inside the body have no backstop, and that the far end reaches the cap.
func TestClothMaskBodyPinsAndWelds(t *testing.T) {
	garment := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{
		Object: "strip", Node: scene3d.NewNode("strip"),
		Parts: []scenemodel.Part{{Mesh: clothStrip(0, 3)}, {Mesh: clothStrip(0.5, 3)}},
	}}}
	body := builtOf(testBox([3]float32{-0.2, -1, -1}, [3]float32{0.3, 1, 1}, [2]float32{}, 0.1))
	cm, err := sceneclothproxy.ComputeClothMask(garment, body, sceneclothproxy.ClothMaskSpec{MaxDist: 0.2, PinBelow: 0.01, BackstopOffset: 0.01})
	if err != nil {
		t.Fatal(err)
	}
	if len(cm.Parts) != 2 || cm.Vertices != 18 {
		t.Fatalf("parts %d vertices %d, want 2 and 18", len(cm.Parts), cm.Vertices)
	}
	a, b := cm.Parts[0], cm.Parts[1]
	if cm.Inside != 6 || cm.Pinned != 6 {
		t.Errorf("inside %d pinned %d, want the 6 vertices of the two columns in the body", cm.Inside, cm.Pinned)
	}
	for v := range 6 {
		if a.MaxDist[v] != 0 || a.Backstop[v] != 0 {
			t.Errorf("vertex %d in the body: MaxDistance %v backstop %v, want 0 and 0", v, a.MaxDist[v], a.Backstop[v])
		}
	}
	for r := range 3 {
		if x, y := a.MaxDist[6+r], b.MaxDist[r]; x != y || x <= 0 {
			t.Errorf("row %d of the shared column: %v and %v, want one positive value", r, x, y)
		}
		if x, y := a.Backstop[6+r], b.Backstop[r]; x != y || math.Abs(float64(x)-0.19) > 1e-6 {
			t.Errorf("row %d of the shared column backstop: %v and %v, want 0.5 - 0.3 - 0.01", r, x, y)
		}
		if v := b.MaxDist[6+r]; math.Abs(float64(v)-0.2) > 1e-6 {
			t.Errorf("far end row %d: MaxDistance %v, want the 0.2 cap", r, v)
		}
	}
	if _, err := sceneclothproxy.ComputeClothMask(garment, nil, sceneclothproxy.ClothMaskSpec{MaxDist: 0.2}); err == nil {
		t.Error("a garment with nothing pinning it must fail")
	}
	if _, err := sceneclothproxy.ComputeClothMask(garment, body, sceneclothproxy.ClothMaskSpec{MaxDist: 0.2, Falloff: scenevertex.VWeightSharp}); err == nil {
		t.Error("falloff sharp must be refused")
	}
}
