package sceneboids

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// densityPlaneScene is a 10x10 floor quad in one rigid part with per-vertex colours and UVs, u = (x+5)/10.
func densityPlaneScene(colors []math3d.Vec4) *sceneclothedit1.Scene {
	sc := makeUnitBoxScene("floor", math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	p := &sc.Built.Drawables[0].Parts[0]
	p.Mesh.Positions = []math3d.Vec3{{X: -5, Z: -5}, {X: -5, Z: 5}, {X: 5, Z: 5}, {X: 5, Z: -5}}
	p.Mesh.UVs = []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}}
	p.Mesh.Indices = []uint32{0, 1, 2, 0, 2, 3}
	p.VertexColors = colors
	return sc
}

func TestScatterPointsFromSceneColorAndTextureDensity(t *testing.T) {
	// Red is 0 at x = -5 and 1 at x = 5; green stays 0 everywhere.
	sc := densityPlaneScene([]math3d.Vec4{{W: 1}, {W: 1}, {X: 1, W: 1}, {X: 1, W: 1}})
	pts, _, err := sceneclothedit3.ScatterPointsFromScene(sc, scenescatter.ScatterOptions{Count: 60, Seed: 2, DensityAttr: &scenescatter.ScatterDensityAttr{Kind: scenescatter.ScatterDensityColor, Channel: 0, Threshold: 0.5}})
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 60 {
		t.Fatalf("placed %d of 60", len(pts))
	}
	for _, p := range pts {
		if p.Pos[0] < -1e-6 {
			t.Fatalf("point at %v is below the red threshold", p.Pos)
		}
	}
	green, _, err := sceneclothedit3.ScatterPointsFromScene(sc, scenescatter.ScatterOptions{Count: 10, DensityAttr: &scenescatter.ScatterDensityAttr{Kind: scenescatter.ScatterDensityColor, Channel: 1}})
	if err != nil || len(green) != 0 {
		t.Fatalf("all-zero green channel placed %d (err %v)", len(green), err)
	}

	// A 16x1 mask, black on the left half and white on the right: away from the wrapped edge texel, the black half gets nothing.
	img := image.NewGray(image.Rect(0, 0, 16, 1))
	for x := 8; x < 16; x++ {
		img.SetGray(x, 0, color.Gray{Y: 255})
	}
	tex, _, err := sceneclothedit3.ScatterPointsFromScene(sc, scenescatter.ScatterOptions{Count: 80, Seed: 4, DensityAttr: &scenescatter.ScatterDensityAttr{Kind: scenescatter.ScatterDensityTexture, Texture: img}})
	if err != nil {
		t.Fatal(err)
	}
	if len(tex) != 80 {
		t.Fatalf("texture density placed %d of 80", len(tex))
	}
	for _, p := range tex {
		if u := (p.Pos[0] + 5) / 10; u > 1.0/32 && u < 15.0/32 {
			t.Fatalf("point at u=%v landed on black texels", u)
		}
	}

	if _, _, err := sceneclothedit3.ScatterPointsFromScene(densityPlaneScene(nil), scenescatter.ScatterOptions{Count: 5, DensityAttr: &scenescatter.ScatterDensityAttr{Kind: scenescatter.ScatterDensityColor}}); err == nil {
		t.Fatal("a surface without COLOR_0 must be an error")
	}
}
