package scene

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
)

// Silhouette bounds the field over tiles of silhouetteTile pixels a side and splits the ones the surface can cross until a block is at most silhouetteLeaf pixels a side and silhouetteLeafSteps half voxels deep, which it samples.
const (
	silhouetteTile      = 8
	silhouetteLeaf      = 4
	silhouetteLeafSteps = 16
)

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
// The view is split into 8x8-pixel tiles and each tile's rays into depth slabs; the field's interval bound over a ball holding a slab skips the slabs the surface cannot cross, and inside the others each ray is sampled every half voxel with only the primitives the bound kept, then the first sign change is bisected. A ray crossing the surface over less than half a voxel can be missed, as Polygonize misses it. Tiles run in parallel and write only their own pixels, so the result does not depend on scheduling.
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
		var keep sculptKeep
		// visit bounds the field over the ball holding the pixel centres of [x0, x1) x [y0, y1) over depths [t0, t1]; where the surface can cross it, it splits the block into its quadrants and the depth range into halves, front half first so each pixel meets its depths in order, until a block of at most silhouetteLeaf pixels a side and silhouetteLeafSteps half voxels of depth remains, whose pixels are sampled every half voxel.
		var visit func(x0, y0, x1, y1 int, t0, t1 float64)
		visit = func(x0, y0, x1, y1 int, t0, t1 float64) {
			open := false
			for y := y0; y < y1 && !open; y++ {
				for x := x0; x < x1 && !open; x++ {
					open = !mask[y*w+x]
				}
			}
			if !open {
				return
			}
			halfW, halfH := (float64(x1-x0)/2)*pw, (float64(y1-y0)/2)*ph
			r := math.Sqrt(halfW*halfW + halfH*halfH + (t1-t0)*(t1-t0)/4)
			r += sculptMargin(r)
			mid, _ := OrthoPixelRay(cam, w, h, float64(x0+x1)/2, float64(y0+y1)/2)
			c := vec3Add(mid, vec3Scale(dir, (t0+t1)/2))
			keep.reset()
			if lo, _ := f.bound(c[0], c[1], c[2], r, &keep); lo > 0 {
				return
			}
			if x1-x0 > silhouetteLeaf || y1-y0 > silhouetteLeaf || t1-t0 > silhouetteLeafSteps*step {
				xm, ym := (x0+x1+1)/2, (y0+y1+1)/2
				halves, tm := 1, t1
				if t1-t0 > silhouetteLeafSteps*step {
					halves, tm = 2, (t0+t1)/2
				}
				for hv := range halves {
					a, b := t0, tm
					if hv == 1 {
						a, b = tm, t1
					}
					visit(x0, y0, xm, ym, a, b)
					if xm < x1 {
						visit(xm, y0, x1, ym, a, b)
					}
					if ym < y1 {
						visit(x0, ym, xm, y1, a, b)
						if xm < x1 {
							visit(xm, ym, x1, y1, a, b)
						}
					}
				}
				return
			}
			n := max(1, int(math.Ceil((t1-t0)/step)))
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					if mask[y*w+x] {
						continue
					}
					o, _ := OrthoPixelRay(cam, w, h, float64(x)+0.5, float64(y)+0.5)
					ft, found := t0, f.rayField(&keep, o, dir, t0) <= 0
					for s, prevT := 1, t0; s <= n && !found; s++ {
						ct := t0 + (t1-t0)*float64(s)/float64(n)
						if f.rayField(&keep, o, dir, ct) <= 0 {
							ft, found = f.bisectSurface(&keep, o, dir, prevT, ct), true
						}
						prevT = ct
					}
					if found {
						mask[y*w+x] = true
						depth[y*w+x] = ft
					}
				}
			}
		}
		slab := max(16*step, 2*math.Hypot(float64(x1-x0)*pw/2, float64(y1-y0)*ph/2))
		for t0 := enter; t0 < leave; t0 += slab {
			visit(x0, y0, x1, y1, t0, min(t0+slab, leave))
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
