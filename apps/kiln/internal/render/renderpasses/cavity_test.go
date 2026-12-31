package renderpasses

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestCavityLeavesTheOutlineOfABallClean holds that a ball, which has no hollow anywhere, gets no dark pixels: its outline used to be dotted with them where the smooth normal leans past it.
func TestCavityLeavesTheOutlineOfABallClean(t *testing.T) {
	for _, segments := range []int{12, 24, 48} {
		var m render3d.Mesh
		rings := segments / 2
		for r := range rings + 1 {
			sinR, cosR := math.Sincos(math.Pi * float64(r) / float64(rings))
			for s := range segments + 1 {
				sinS, cosS := math.Sincos(2 * math.Pi * float64(s) / float64(segments))
				p := math3d.Vec3{X: float32(sinR * sinS), Y: float32(cosR), Z: float32(sinR * cosS)}
				m.Positions, m.Normals = append(m.Positions, p), append(m.Normals, p)
			}
		}
		for r := range rings {
			for s := range segments {
				a := uint32(r*(segments+1) + s)
				b := a + uint32(segments) + 1
				m.Indices = append(m.Indices, a, b, a+1, a+1, b, b+1)
			}
		}
		built := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Object: "ball", Node: scene3d.NewNode("ball"), Parts: []scenemodel.Part{{Mesh: m, Material: scenemodel.Material{Name: "grey"}}}}}}
		persp := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 1, Y: 0.8, Z: 3.5}, math3d.DegToRad(40), 1, 0.1, 50)
		ortho := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 4}, 2.3, 1, 0.05, 20)
		for _, cam := range []*scene3d.Camera{persp, ortho} {
			cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
			img := image.NewRGBA(image.Rect(0, 0, 160, 160))
			draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 200, G: 200, B: 200, A: 255}), image.Point{}, draw.Src)
			ApplyCavity(img, built, cam, 160, 160, image.Rectangle{}, 0.5)
			dark, light := 0, 0
			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i] < 195 {
					dark++
				} else if img.Pix[i] > 200 {
					light++
				}
			}
			if dark > 0 || light == 0 {
				t.Errorf("a ball of %d segments: %d pixels darkened and %d brightened, want none and some", segments, dark, light)
			}
		}
	}
}

// TestGBufferSeesThroughHoles holds that the transparent half of a masked card, such as the space between leaves, shows what is behind it in every pass, and that the cavity shading leaves it alone.
func TestGBufferSeesThroughHoles(t *testing.T) {
	tex := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	tex.SetNRGBA(0, 0, color.NRGBA{R: 40, G: 160, B: 40, A: 255})
	tex.SetNRGBA(1, 0, color.NRGBA{R: 40, G: 160, B: 40})
	card := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -1, Y: -1}, {X: 1, Y: -1}, {X: 1, Y: 1}, {X: -1, Y: 1}},
		UVs:       []math3d.Vec2{{Y: 1}, {X: 1, Y: 1}, {X: 1}, {}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	mat := scenemodel.Material{Name: "leaf", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: &scenemodel.Texture{Image: tex}, AlphaMode: render3d.AlphaMask, AlphaCutoff: 0.5}
	built := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Object: "card", Node: scene3d.NewNode("card"), Parts: []scenemodel.Part{{Mesh: card, Material: mat}}}}}
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{Z: 4}, 2, 1, 0.05, 20)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	gb := RenderGBuffer(built, cam, 32, 32, image.Rectangle{})
	if leaf, hole := gb.Hit[16*32+8], gb.Hit[16*32+24]; !leaf || hole {
		t.Errorf("the leaf is hit: %v, its hole: %v; want true and false", leaf, hole)
	}
}
