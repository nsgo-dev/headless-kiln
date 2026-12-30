package sceneclothedit2

import (
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// perspectiveSilhouette is silhouette through a perspective camera, whose rays start at its position and fan out through the pixel centres (PixelRay); depth is the distance along each unit ray. It searches as the orthographic silhouette does, but a block of rays over depths [t0, t1] lies within θ t1 + (t1 - t0)/2 of its middle ray's middle point, θ the largest chord between the middle ray's direction and a corner ray's, so that is the ball the field is bounded over, and a block is split across its pixels while θ t1 is at least its depth span.
func (f *SculptField) perspectiveSilhouette(cam *scene3d.Camera, w, h int, lip float64, lo, hi [3]float64, view image.Rectangle, mask []bool, depth []float64) {
	tile := scenesculpt.SilhouetteTile
	tx, ty := (w+tile-1)/tile, (h+tile-1)/tile
	o := scenecore3.V64(cam.Pos)
	step := f.InternalVoxel / 2
	ray := func(x, y float64) [3]float64 {
		_, d := scenecore5.PixelRay(cam, w, h, x, y)
		return d
	}
	// spread is the largest chord between the direction through the centre of [x0, x1) x [y0, y1) and those through its corner pixels' centres.
	spread := func(mid [3]float64, x0, y0, x1, y1 int) float64 {
		th := 0.0
		for _, c := range [4][2]int{{x0, y0}, {x1 - 1, y0}, {x0, y1 - 1}, {x1 - 1, y1 - 1}} {
			d := scenecore3.Vec3Sub(ray(float64(c[0])+0.5, float64(c[1])+0.5), mid)
			th = max(th, math.Sqrt(scenecore3.Vec3Dot(d, d)))
		}
		return th
	}
	scenesculpt.Parallel(tx*ty, func(t int) {
		x0, y0 := (t%tx)*tile, (t/tx)*tile
		x1, y1 := min(x0+tile, view.Max.X), min(y0+tile, view.Max.Y)
		x0, y0 = max(x0, view.Min.X), max(y0, view.Min.Y)
		enter, leave := math.Inf(1), math.Inf(-1)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if a, b, ok := scenesculpt.RayBox(o, ray(float64(x)+0.5, float64(y)+0.5), lo, hi); ok {
					enter, leave = min(enter, a), max(leave, b)
				}
			}
		}
		enter = max(enter, 0)
		if enter > leave {
			return
		}
		var keeps []*scenesculpt.SculptKeep
		var visit func(level, x0, y0, x1, y1 int, t0, t1 float64)
		visit = func(level, x0, y0, x1, y1 int, t0, t1 float64) {
			open := false
			for y := y0; y < y1 && !open; y++ {
				for x := x0; x < x1 && !open; x++ {
					open = !mask[y*w+x]
				}
			}
			if !open {
				return
			}
			mid := ray(float64(x0+x1)/2, float64(y0+y1)/2)
			fan := spread(mid, x0, y0, x1, y1) * t1
			r := fan + (t1-t0)/2
			r += scenesculpt.SculptMargin(r)
			c := scenecore3.Vec3Add(o, scenecore3.Vec3Scale(mid, (t0+t1)/2))
			if level == len(keeps) {
				keeps = append(keeps, &scenesculpt.SculptKeep{})
			}
			keep := keeps[level]
			var bound float64
			if level == 0 {
				keep.Reset()
				bound, _ = f.Bound(c[0], c[1], c[2], r, keep)
			} else {
				bound, _ = f.boundIn(keeps[level-1], c[0], c[1], c[2], r, keep)
			}
			if bound > 0 {
				return
			}
			single := x1-x0 == 1 && y1-y0 == 1
			if single && t1-t0 <= step {
				i := y0*w + x0
				if d, ok := f.rayLeaf(keep, o, mid, t0, t1, step, lip); ok {
					mask[i] = true
					depth[i] = d
				}
				return
			}
			if !single && fan >= t1-t0 {
				xm, ym := (x0+x1+1)/2, (y0+y1+1)/2
				if x1-x0 == 1 {
					xm = x1
				}
				if y1-y0 == 1 {
					ym = y1
				}
				visit(level+1, x0, y0, xm, ym, t0, t1)
				if xm < x1 {
					visit(level+1, xm, y0, x1, ym, t0, t1)
				}
				if ym < y1 {
					visit(level+1, x0, ym, xm, y1, t0, t1)
					if xm < x1 {
						visit(level+1, xm, ym, x1, y1, t0, t1)
					}
				}
				return
			}
			tm := (t0 + t1) / 2
			visit(level+1, x0, y0, x1, y1, t0, tm)
			visit(level+1, x0, y0, x1, y1, tm, t1)
		}
		mid := ray(float64(x0+x1)/2, float64(y0+y1)/2)
		slab := max(16*step, 2*spread(mid, x0, y0, x1, y1)*leave)
		for t0 := enter; t0 < leave; t0 += slab {
			visit(0, x0, y0, x1, y1, t0, min(t0+slab, leave))
		}
	})
}
