package sceneproject

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestProjectFaceSkinFlips keeps the atlas's colours on a triangle the face texture turns from skin to hair, and on none the two agree on.
func TestProjectFaceSkinFlips(t *testing.T) {
	fill := func(left, right color.NRGBA) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for y := range 16 {
			for x := range 16 {
				c := left
				if x >= 8 {
					c = right
				}
				img.SetNRGBA(x, y, c)
			}
		}
		return img
	}
	skin, hair := color.NRGBA{240, 200, 180, 255}, color.NRGBA{170, 210, 225, 255}
	// The face texture paints the right half as hair, where the atlas has skin; both have skin on the left.
	face, atlas := fill(skin, hair), fill(skin, skin)
	uvs := []math3d.Vec2{{X: 0.05, Y: 0.1}, {X: 0.4, Y: 0.1}, {X: 0.05, Y: 0.9}, {X: 0.6, Y: 0.1}, {X: 0.95, Y: 0.1}, {X: 0.95, Y: 0.9}}
	mesh := []render3d.Mesh{{Indices: []uint32{0, 1, 2, 3, 4, 5}, UVs: uvs}}
	tris := []scenesculpt.AtlasTri{{Mesh: 0, Tri: 0, Idx: [3]int{0, 1, 2}}, {Mesh: 0, Tri: 1, Idx: [3]int{3, 4, 5}}}
	keep := projectFaceSkinFlips(face, atlas, mesh, [][]math3d.Vec2{uvs}, tris)
	if len(keep) != 2 || keep[0] || !keep[1] {
		t.Fatalf("kept %v, want only the triangle painted as hair over the atlas's skin", keep)
	}
	if keep := projectFaceSkinFlips(atlas, atlas, mesh, [][]math3d.Vec2{uvs}, tris); keep != nil {
		t.Fatalf("kept %v where the textures agree", keep)
	}
}
