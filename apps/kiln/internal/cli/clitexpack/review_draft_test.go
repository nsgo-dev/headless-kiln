package clitexpack

import (
	"image"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestBlurredCloseUps measures the texels of a close-up on a square metre that a whole map of draftMaps texels covers.
func TestBlurredCloseUps(t *testing.T) {
	part := scenemodel.Part{Mesh: render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("square"), Parts: []scenemodel.Part{part}}}}
	// 270 pixels over 0.05 m are 5.3 times the 1024 texels of a metre, and over 1.4 m fewer than them.
	near, far := []review.Spot{{At: math3d.Vec3{X: 0.9, Y: 0.1}, Radius: 0.025}}, []review.Spot{{At: math3d.Vec3{X: 0.5, Y: 0.5}, Radius: 0.7}}
	set := func(side int) {
		b.Drawables[0].Parts[0].Material.BaseColorTexture = &scenemodel.Texture{Image: image.NewRGBA(image.Rect(0, 0, side, side))}
	}
	if blurred(b, near, 270) {
		t.Error("a model without maps is blurred")
	}
	set(draftMaps)
	if !blurred(b, near, 270) {
		t.Error("a close-up of 5 pixels a texel is not blurred")
	}
	if blurred(b, far, 270) {
		t.Error("a view of 0.2 pixels a texel is blurred")
	}
	if set(2 * draftMaps); blurred(b, near, 270) {
		t.Error("larger maps are replaced by themselves")
	}
}
