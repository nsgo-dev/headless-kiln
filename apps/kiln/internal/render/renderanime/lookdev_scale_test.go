package renderanime

import (
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestMatcapDrawsMillimetreTriangles renders a sphere 2 mm across whose triangles span about 1e-4 m, framed to fill the view: the clay MatCap must draw it as it does a sphere 2 m across.
func TestMatcapDrawsMillimetreTriangles(t *testing.T) {
	covered := func(radius float32) int {
		b := makeBuiltSceneFromMesh(makeTestSphereMesh(64, 32, radius), scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		cam := scene3d.NewPerspectiveCamera(math3d.Vec3{Z: 3.5 * radius}, 40*math.Pi/180, 1, 0.1*radius, 20*radius)
		cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
		img, empty := renderlookdev.RenderMatcap(b, cam, 64, 64, image.Rectangle{}, renderlookdev.MatcapClay)
		if empty {
			return 0
		}
		bg := rendercore.Rgba8(rendercore.ClearColor)
		n := 0
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != bg.R || img.Pix[i+1] != bg.G || img.Pix[i+2] != bg.B {
				n++
			}
		}
		return n
	}
	big, small := covered(1), covered(0.001)
	if big == 0 || small != big {
		t.Fatalf("sphere covers %d pixels at 1 m radius and %d at 1 mm; want the same, non-zero", big, small)
	}
}
