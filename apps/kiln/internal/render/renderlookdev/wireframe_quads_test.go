package renderlookdev

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestWireframeQuadsHidesInteriorDiagonal(t *testing.T) {
	// Front-facing unit square centered at origin, composed of 2 triangles sharing diagonal (-1,-1)-(1,1).
	quadMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: 0},
			{X: 1, Y: -1, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: -1, Y: 1, Z: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	node := scene3d.NewNode("quad")
	built := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "quad",
				Node:   node,
				Parts:  []scenemodel.Part{{Mesh: quadMesh}},
			},
		},
	}
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 0, Y: 0, Z: 4}, float32(math.Pi/4), 1, 0.1, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3Up())

	wireCol := color.RGBA{R: 0, G: 255, B: 0, A: 255}
	imgTri := image.NewRGBA(image.Rect(0, 0, 64, 64))
	imgQuad := image.NewRGBA(image.Rect(0, 0, 64, 64))

	DrawWireframe(imgTri, built, cam, WireframeOptions{Color: wireCol, Quads: false})
	DrawWireframe(imgQuad, built, cam, WireframeOptions{Color: wireCol, Quads: true})

	countCol := func(im *image.RGBA, x0, y0, x1, y1 int) int {
		n := 0
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				if im.RGBAAt(x, y) == wireCol {
					n++
				}
			}
		}
		return n
	}

	// Center region (26..38, 26..38) crosses the diagonal (-1,-1)-(1,1) but stays well inside the outer border.
	triCenter := countCol(imgTri, 26, 26, 38, 38)
	quadCenter := countCol(imgQuad, 26, 26, 38, 38)
	if triCenter < 8 {
		t.Fatalf("triangle wireframe center pixels = %d, want >= 8 (diagonal should be drawn)", triCenter)
	}
	if quadCenter != 0 {
		t.Errorf("quad wireframe center pixels = %d, want 0 (interior diagonal should be hidden)", quadCenter)
	}

	// Outer border edges must still be drawn in quad mode.
	quadTotal := countCol(imgQuad, 0, 0, 63, 63)
	triTotal := countCol(imgTri, 0, 0, 63, 63)
	if quadTotal < 60 {
		t.Errorf("quad wireframe total pixels = %d, want >= 60 (outer quad edges must remain visible)", quadTotal)
	}
	if quadTotal >= triTotal {
		t.Errorf("quad wireframe total pixels (%d) should be strictly less than triangle wireframe (%d)", quadTotal, triTotal)
	}

	// Verify determinism for both modes.
	imgTri2 := image.NewRGBA(image.Rect(0, 0, 64, 64))
	imgQuad2 := image.NewRGBA(image.Rect(0, 0, 64, 64))
	DrawWireframe(imgTri2, built, cam, WireframeOptions{Color: wireCol, Quads: false})
	DrawWireframe(imgQuad2, built, cam, WireframeOptions{Color: wireCol, Quads: true})
	if !bytes.Equal(imgTri.Pix, imgTri2.Pix) {
		t.Errorf("triangle wireframe is not deterministic")
	}
	if !bytes.Equal(imgQuad.Pix, imgQuad2.Pix) {
		t.Errorf("quad wireframe is not deterministic")
	}
}
