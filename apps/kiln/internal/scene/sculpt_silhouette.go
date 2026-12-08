package scene

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
)

// Silhouette bounds the field over tiles of silhouetteTile pixels a side, each cut into depth slabs, and splits a block the surface can cross across its pixels or its depth, whichever is the larger, down to stretches of a single ray at most half a voxel long, which it samples.
const silhouetteTile = 8

// Bounds is the box the field is sampled in, which holds the whole surface with a margin of a few voxels.
func (f *SculptField) Bounds() math3d.AABB {
	var lo, hi [3]float64
	for c, n := range [3]int{f.nx, f.ny, f.nz} {
		lo[c], hi[c] = f.gridCoord(c, 0), f.gridCoord(c, n)
	}
	return math3d.AABB{
		Min: math3d.Vec3{X: float32(lo[0]), Y: float32(lo[1]), Z: float32(lo[2])},
		Max: math3d.Vec3{X: float32(hi[0]), Y: float32(hi[1]), Z: float32(hi[2])},
	}
}

// Silhouette is the field's exact silhouette in a w x h view of the orthographic camera cam: for every pixel, whether the ray through its centre (OrthoPixelRay) meets the surface, and the distance along the ray from its origin to the first point where the field is not positive, NaN on a miss. It reads the field itself rather than a polygonized mesh, so it is the surface before smoothing, which can differ from an exported mesh by up to about one voxel.
//
// The view is split into 8x8-pixel tiles and each tile's rays into depth slabs. The field's interval bound over a ball holding a block of rays and depths skips the blocks the surface cannot cross; the others are split, across their pixels while those are wider than the block is deep and otherwise in depth, front half first, until each is one ray over at most half a voxel, whose far end is sampled with only the primitives the bound kept, and the first sign change is bisected. Every ray is therefore sampled at least every half voxel wherever the surface can be, as Polygonize samples it, and a ray crossing the surface over less than that can be missed. Tiles run in parallel and write only their own pixels, so the result does not depend on scheduling.
func (f *SculptField) Silhouette(cam *scene3d.Camera, w, h int) (mask []bool, depth []float64) {
	mask = make([]bool, w*h)
	depth = make([]float64, w*h)
	for i := range depth {
		depth[i] = math.NaN()
	}
	if w <= 0 || h <= 0 || cam == nil {
		return mask, depth
	}
	tx, ty := (w+silhouetteTile-1)/silhouetteTile, (h+silhouetteTile-1)/silhouetteTile
	box := f.Bounds()
	lo, hi := v64(box.Min), v64(box.Max)
	ph := float64(cam.Projection.OrthoHeight) / float64(h)
	pw := float64(cam.Projection.OrthoHeight) * float64(cam.Projection.Aspect) / float64(w)
	step := f.voxel / 2
	parallel(tx*ty, func(t int) {
		x0, y0 := (t%tx)*silhouetteTile, (t/tx)*silhouetteTile
		x1, y1 := min(x0+silhouetteTile, w), min(y0+silhouetteTile, h)
		// The tile's rays are parallel: enter and leave are the range of ray depths inside the sampled box over all of them.
		enter, leave := math.Inf(1), math.Inf(-1)
		var dir [3]float64
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				o, d := OrthoPixelRay(cam, w, h, float64(x)+0.5, float64(y)+0.5)
				dir = d
				if a, b, ok := rayBox(o, d, lo, hi); ok {
					enter, leave = min(enter, a), max(leave, b)
				}
			}
		}
		if enter > leave {
			return
		}
		// keeps[l] is what the bound of the block at recursion level l kept, from which its sub-blocks bound only what it kept (boundIn); level 0 bounds the whole field.
		var keeps []*sculptKeep
		// visit bounds the field over the ball holding the rays through the pixel centres of [x0, x1) x [y0, y1) over depths [t0, t1]. Where the surface can cross it, it splits the block across its pixels while their centres spread wider than the block is deep, and otherwise in depth, front half first, so each ray meets its depths in order; one ray over at most half a voxel is sampled at its far end, the near end being known outside already.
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
			spanW, spanH := float64(x1-x0-1)*pw, float64(y1-y0-1)*ph
			r := math.Sqrt(spanW*spanW+spanH*spanH+(t1-t0)*(t1-t0)) / 2
			r += sculptMargin(r)
			mid, _ := OrthoPixelRay(cam, w, h, float64(x0+x1)/2, float64(y0+y1)/2)
			c := vec3Add(mid, vec3Scale(dir, (t0+t1)/2))
			if level == len(keeps) {
				keeps = append(keeps, &sculptKeep{})
			}
			keep := keeps[level]
			var lo float64
			if level == 0 {
				keep.reset()
				lo, _ = f.bound(c[0], c[1], c[2], r, keep)
			} else {
				lo, _ = f.boundIn(keeps[level-1], c[0], c[1], c[2], r, keep)
			}
			if lo > 0 {
				return
			}
			single := x1-x0 == 1 && y1-y0 == 1
			if single && t1-t0 <= step {
				i := y0*w + x0
				if f.rayField(keep, mid, dir, t1) <= 0 {
					mask[i] = true
					depth[i] = f.bisectSurface(keep, mid, dir, t0, t1)
				}
				return
			}
			if !single && math.Max(spanW, spanH) >= t1-t0 {
				// Split across the pixels, in raster order: the quadrants are disjoint rays, so each still meets its depths in order.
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
		slab := max(16*step, 2*math.Hypot(float64(x1-x0)*pw/2, float64(y1-y0)*ph/2))
		for t0 := enter; t0 < leave; t0 += slab {
			visit(0, x0, y0, x1, y1, t0, min(t0+slab, leave))
		}
	})
	return mask, depth
}

// rayField is the field, folding only the primitives keep lists, at depth t along the ray from o in direction dir.
func (f *SculptField) rayField(keep *sculptKeep, o, dir [3]float64, t float64) float64 {
	return f.sdfOf(keep, o[0]+dir[0]*t, o[1]+dir[1]*t, o[2]+dir[2]*t)
}

// bisectSurface narrows depths [a, b] of the ray, the field positive at a and not at b, to the first depth where the field is not positive, to within a millionth of the interval's length, and returns its end inside the surface.
func (f *SculptField) bisectSurface(keep *sculptKeep, o, dir [3]float64, a, b float64) float64 {
	tol := (b - a) * 1e-6
	for b-a > tol {
		m := (a + b) / 2
		if f.rayField(keep, o, dir, m) <= 0 {
			b = m
		} else {
			a = m
		}
	}
	return b
}

// rayBox clips the ray o + t*d to the box [lo, hi] and returns its depth range there.
func rayBox(o, d, lo, hi [3]float64) (enter, leave float64, ok bool) {
	enter, leave = math.Inf(-1), math.Inf(1)
	for c := range 3 {
		if math.Abs(d[c]) < 1e-12 {
			if o[c] < lo[c] || o[c] > hi[c] {
				return 0, 0, false
			}
			continue
		}
		a, b := (lo[c]-o[c])/d[c], (hi[c]-o[c])/d[c]
		if a > b {
			a, b = b, a
		}
		enter, leave = max(enter, a), min(leave, b)
	}
	return enter, leave, enter <= leave
}
