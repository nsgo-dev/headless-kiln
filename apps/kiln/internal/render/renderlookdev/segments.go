package renderlookdev

import (
	"image"
	"image/color"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Segment is a world-space line drawn over a render: in Color where nothing that b draws hides it, and in Hidden where something does.
type Segment struct {
	A, B          math3d.Vec3
	Color, Hidden color.RGBA
}

// DrawSegments draws segs onto dst (*image.RGBA or *image.RGBA64) through cam, testing depth against the drawables of b: hidden parts first, so the visible ones stay on top.
func DrawSegments(dst image.Image, b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, segs []Segment) {
	if dst == nil || b == nil || cam == nil || len(segs) == 0 {
		return
	}
	imB := dst.Bounds()
	w, h := imB.Dx(), imB.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	if fullW <= 0 || fullH <= 0 {
		fullW, fullH = w, h
	}
	zbuf := buildSceneDepthBuffer(b, cam, fullW, fullH, region, w, h)
	vp := cam.ViewProj()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)
	project := func(s Segment) (math3d.Vec3, math3d.Vec3, bool) {
		ca := vp.MulVec4(s.A.Vec4(1))
		cb := vp.MulVec4(s.B.Vec4(1))
		const nearEps = float32(1e-4)
		if ca.W <= nearEps && cb.W <= nearEps {
			return math3d.Vec3{}, math3d.Vec3{}, false
		}
		if ca.W < nearEps {
			t := (nearEps - ca.W) / (cb.W - ca.W)
			ca = math3d.Vec4{X: ca.X + (cb.X-ca.X)*t, Y: ca.Y + (cb.Y-ca.Y)*t, Z: ca.Z + (cb.Z-ca.Z)*t, W: nearEps}
		} else if cb.W < nearEps {
			t := (nearEps - cb.W) / (ca.W - cb.W)
			cb = math3d.Vec4{X: cb.X + (ca.X-cb.X)*t, Y: cb.Y + (ca.Y-cb.Y)*t, Z: cb.Z + (ca.Z-cb.Z)*t, W: nearEps}
		}
		sa := math3d.Vec3{X: (ca.X/ca.W+1)*0.5*fw - offX, Y: (1-ca.Y/ca.W)*0.5*fh - offY, Z: ca.Z / ca.W}
		sb := math3d.Vec3{X: (cb.X/cb.W+1)*0.5*fw - offX, Y: (1-cb.Y/cb.W)*0.5*fh - offY, Z: cb.Z / cb.W}
		return sa, sb, true
	}
	for _, s := range segs {
		if a, e, ok := project(s); ok {
			drawDepthEdge(dst, zbuf, w, h, a, e, s.Hidden, false)
		}
	}
	for _, s := range segs {
		if a, e, ok := project(s); ok {
			drawDepthEdge(dst, zbuf, w, h, a, e, s.Color, true)
		}
	}
}
