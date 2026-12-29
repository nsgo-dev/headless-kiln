package spritesheet

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/motionvec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// motionStep is the frame of c whose pose frame n moves to: the next one, the first after the last of a looping clip, or the clip's end after the last frame of one that plays once. When a clip that plays once ends before the frame after n, backward is set and it is the frame before n, whose motion into n stands in for n's.
func motionStep(c *animimport.Clip, loop bool, n int) (to int, backward bool) {
	switch {
	case n < c.Frames:
		return n + 1, false
	case loop:
		return 1, false
	case n <= scenecore2.FramesWithin(c.Length().Seconds(), float64(c.FPS)):
		return n + 1, false
	case n > 1:
		return n - 1, true
	}
	return n, false
}

// motionCell is the motion, in pixels of a w x h cell, of the surface cam sees at each pixel of built's current pose to where snap holds it, rasterised with the depth test the colour pass draws with. Pixels the beauty cell leaves transparent, or that show no surface, do not move; a covered pixel the rasteriser misses, on an anti-aliased edge, takes the motion of a neighbour that it hits, as the normal map does.
func motionCell(built *scenemodel.Built, cam *scene3d.Camera, snap *renderpasses.VelocitySnapshot, beauty *image.RGBA, w, h int, transparent bool) *motionvec.Field {
	f := motionvec.NewField(w, h)
	gb := renderpasses.RenderGBufferWithVelocity(built, cam, w, h, image.Rectangle{}, snap)
	if !gb.HasNextPos {
		return f
	}
	vp := cam.ViewProj()
	for y := range h {
		for x := range w {
			if transparent && (beauty == nil || beauty.Pix[beauty.PixOffset(x, y)+3] == 0) {
				continue
			}
			i := y*w + x
			hi, hit := i, gb.Hit[i]
			if !hit {
				hi, hit = nearestGBufferHit(gb, x, y)
			}
			if !hit {
				continue
			}
			x0, y0, ok0 := projectVP(vp, gb.Pos[hi], w, h)
			x1, y1, ok1 := projectVP(snap.ViewProj, gb.NextPos[hi], w, h)
			if !ok0 || !ok1 {
				continue
			}
			du, dv := x1-x0, y1-y0
			if snap.Backward {
				du, dv = -du, -dv
			}
			f.U[i], f.V[i] = float32(du), float32(dv)
		}
	}
	return f
}

// projectVP is the pixel of a w x h cell, from its top left, that the view-projection vp draws world point p at.
func projectVP(vp math3d.Mat4, p math3d.Vec3, w, h int) (float64, float64, bool) {
	cp := vp.MulVec4(p.Vec4(1))
	if math.Abs(float64(cp.W)) < 1e-6 {
		return 0, 0, false
	}
	return (float64(cp.X/cp.W) + 1) * 0.5 * float64(w), (1 - float64(cp.Y/cp.W)) * 0.5 * float64(h), true
}

// motionCells are the rendered cells' motion, kept until every cell is in so the encoding's range can hold them all.
type motionCells struct {
	cells []placedField
	most  float64
}

type placedField struct {
	x, y int
	f    *motionvec.Field
}

func (m *motionCells) put(x, y int, f *motionvec.Field) {
	m.cells = append(m.cells, placedField{x, y, f})
	m.most = max(m.most, f.MaxOffset())
}

// draw encodes every cell with range rng onto an r-sized grid that is still everywhere else.
func (m *motionCells) draw(r image.Rectangle, rng float64) *image.RGBA {
	img := motionvec.Still(r)
	for _, c := range m.cells {
		c.f.Draw(img, c.x, c.y, rng)
	}
	return img
}
