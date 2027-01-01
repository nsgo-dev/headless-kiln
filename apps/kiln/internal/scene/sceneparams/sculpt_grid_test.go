package sceneparams

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculptgrid"
)

// randomSculptDoc is a random sculpt for the grid tests: every shape and op, tapered capsules, flat ellipsoids, rotations, per-primitive k and a mirror, at resolution res.
func randomSculptDoc(rng *rand.Rand, res int) scenesculpt.SculptDoc {
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	v3 := func() [3]float64 { return [3]float64{u(-1, 1), u(-1, 1), u(-1, 1)} }
	shapes := []string{"sphere", "ellipsoid", "capsule", "box", "torus", "tube"}
	ops := []string{"union", "union", "subtract", "intersect"}
	doc := scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: res, Smoothness: []float64{0, 0.01, 0.05, 0.2}[rng.IntN(4)]}
	if rng.Float64() < 0.4 {
		doc.Mirror = []string{"x", "y", "z"}[rng.IntN(3)]
	}
	for i := range 2 + rng.IntN(10) {
		p := scenesculpt.SculptPrimitive{Shape: shapes[rng.IntN(len(shapes))], Op: "union"}
		if i > 0 {
			p.Op = ops[rng.IntN(len(ops))]
		}
		switch p.Shape {
		case "sphere":
			p.Pos, p.Radius = v3(), u(0.005, 0.6)
		case "ellipsoid":
			p.Pos, p.Radii = v3(), [3]float64{u(0.005, 0.6), u(0.005, 0.6), u(0.005, 0.6)}
		case "capsule":
			p.A, p.B, p.Radius, p.RadiusB = v3(), v3(), u(0.005, 0.3), u(0, 0.3)
		case "box":
			p.Pos, p.Size, p.Round = v3(), [3]float64{u(0.02, 1), u(0.02, 1), u(0.02, 1)}, u(0, 0.1)
		case "torus":
			p.Pos, p.Radius, p.TubeRadius = v3(), u(0.1, 0.6), u(0.005, 0.2)
		case "tube":
			p = randomTube(rng, p)
		}
		if rng.Float64() < 0.5 {
			p.Rot = [3]float64{u(-math.Pi, math.Pi), u(-math.Pi, math.Pi), u(-math.Pi, math.Pi)}
		}
		if rng.Float64() < 0.3 {
			k := u(0, 0.2)
			p.K = &k
		}
		doc.Primitives = append(doc.Primitives, p)
	}
	return doc
}

// randomTube gives p a random tube: open or closed, round or flat, twisted or not, with 2 to 8 points (3 or more when closed), an open one sometimes tapering to radius 0 at its end, and sometimes an up.
func randomTube(rng *rand.Rand, p scenesculpt.SculptPrimitive) scenesculpt.SculptPrimitive {
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	p.Closed = rng.IntN(4) == 0
	n := 2 + rng.IntN(7)
	if p.Closed {
		n = max(n, 3)
	}
	flat := rng.IntN(2) == 0
	c := [3]float64{u(-0.6, 0.6), u(-0.6, 0.6), u(-0.6, 0.6)}
	// An open tube walks from c in a direction that wanders up to about a radian per point, as a limb or a tail does, rather than folding back on itself, which would only multiply its sub-segments.
	dir := scenesculpt.Unit3([3]float64{u(-1, 1), u(-1, 1), u(-1, 1)})
	pos := c
	for j := range n {
		if j > 0 {
			dir = scenesculpt.Unit3([3]float64{dir[0] + u(-0.6, 0.6), dir[1] + u(-0.6, 0.6), dir[2] + u(-0.6, 0.6)})
			pos = [3]float64{pos[0] + 0.25*dir[0], pos[1] + 0.25*dir[1], pos[2] + 0.25*dir[2]}
		}
		pt := scenesculpt.SculptTubePoint{Pos: pos, Radius: u(0.005, 0.15)}
		if p.Closed {
			// Round a loop so its points do not fold back on each other.
			a := 2 * math.Pi * float64(j) / float64(n)
			pt.Pos = [3]float64{c[0] + 0.4*math.Cos(a), c[1] + u(-0.1, 0.1), c[2] + 0.4*math.Sin(a)}
		}
		if !p.Closed && j == n-1 && rng.IntN(3) == 0 {
			pt.Radius = 0
		}
		if flat {
			pt.Width = u(0, 0.15)
		}
		if rng.IntN(2) == 0 {
			pt.Twist = u(-1, 1)
		}
		p.Points = append(p.Points, pt)
	}
	if rng.IntN(3) == 0 {
		up := [3]float64{u(-1, 1), u(-1, 1), u(-1, 1)}
		p.Up = &up
	}
	return p
}

// nearer is keep as SculptField.Nearer leaves it, in lists of its own.
func nearer(f *sceneclothedit2.SculptField, c [3]float64, r float64, keep *scenesculpt.SculptKeep) *scenesculpt.SculptKeep {
	near := &scenesculpt.SculptKeep{Prims: keep.Prims, Segs: slices.Clone(keep.Segs), Span: slices.Clone(keep.Span)}
	f.Nearer(c[0], c[1], c[2], r, near)
	return near
}

// TestSculptBoundHolds checks the interval bounds the sparse grid relies on: at random points of random balls, every primitive's distance lies within primInterval, the field lies within bound, and folding only the primitives bound keeps gives exactly the float64 SDF gives, so a brick sampled with its kept primitives matches the whole field bit for bit.
func TestSculptBoundHolds(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 5))
	pruned, prunedSegs, nearSegs := 0, 0, 0
	for n := range 200 {
		doc := randomSculptDoc(rng, 48)
		f, err := sceneclothedit2.CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		for range 20 {
			c := [3]float64{rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5}
			r := []float64{0.002, 0.02, 0.1, 0.5}[rng.IntN(4)]
			keep := &scenesculpt.SculptKeep{}
			lo, hi := f.Bound(c[0], c[1], c[2], r, keep)
			near := nearer(f, c, r, keep)
			nearSegs += len(keep.Segs) - len(near.Segs)
			pruned += len(f.Prims) - len(keep.Prims)
			for k, i := range keep.Prims {
				if cp := &f.Prims[i]; cp.Tube != nil {
					if segs := keep.TubeSegs(k); len(segs) == 0 {
						t.Fatalf("sculpt %d: kept tube %d keeps no sub-segment", n, i)
					} else {
						prunedSegs += len(cp.Tube.Segs) - len(segs)
					}
				}
			}
			for range 30 {
				// A random point in the ball, some on its sphere.
				var d [3]float64
				for {
					d = [3]float64{rng.Float64()*2 - 1, rng.Float64()*2 - 1, rng.Float64()*2 - 1}
					if l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2]); l <= 1 && l > 1e-9 {
						if rng.IntN(4) == 0 {
							d = [3]float64{d[0] / l, d[1] / l, d[2] / l}
						}
						break
					}
				}
				x, y, z := c[0]+d[0]*r, c[1]+d[1]*r, c[2]+d[2]*r
				for i := range f.Prims {
					plo, phi := scenesculpt.PrimInterval(&f.Prims[i], c[0], c[1], c[2], r)
					if v := scenesculpt.EvalPrim(&f.Prims[i], x, y, z); v < plo || v > phi {
						t.Fatalf("sculpt %d primitive %d (%s): distance %v outside its bound [%v, %v] in the ball of radius %v about %v", n, i, f.Prims[i].Shape, v, plo, phi, r, c)
					}
				}
				whole := f.SDF(x, y, z)
				if whole < lo || whole > hi {
					t.Fatalf("sculpt %d: field %v outside its bound [%v, %v]", n, whole, lo, hi)
				}
				if got := f.SdfOf(keep, x, y, z); got != whole {
					t.Fatalf("sculpt %d: the %d kept of %d primitives give %v, the whole fold %v", n, len(keep.Prims), len(f.Prims), got, whole)
				}
				if got := f.SdfOf(near, x, y, z); got != whole {
					t.Fatalf("sculpt %d: the sub-segments a closer look keeps give %v, the whole fold %v", n, got, whole)
				}
			}
		}
	}
	if pruned == 0 || prunedSegs == 0 || nearSegs == 0 {
		t.Errorf("balls dropped %d primitives and %d tube sub-segments, so the pruning was not exercised", pruned, prunedSegs)
	}
}

// TestSculptGridCoversEverySignChange samples random sculpts on the whole grid and checks the sparse grid against it: every corner it sampled holds the whole grid's value, and every cell whose corners have both signs lies in a live brick, so extraction sees every cell the whole grid would.
func TestSculptGridCoversEverySignChange(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 2))
	mixedCells := 0
	for n := range 40 {
		doc := randomSculptDoc(rng, []int{24, 48, 80}[rng.IntN(3)])
		f, err := sceneclothedit2.CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		g := scenesculptgrid.NewSculptGrid(f)
		sx, sy := f.Nx+1, f.Ny+1
		dense := make([]float64, sx*sy*(f.Nz+1))
		for z := range f.Nz + 1 {
			for y := range sy {
				for x := range sx {
					dense[(z*sy+y)*sx+x] = f.SDF(f.GridCoord(0, x), f.GridCoord(1, y), f.GridCoord(2, z))
				}
			}
		}
		sampled := func(x, y, z int) bool {
			p := g.Page[g.Brick(x>>scenesculpt.SculptBrickShift, y>>scenesculpt.SculptBrickShift, z>>scenesculpt.SculptBrickShift)]
			if p < 0 {
				return false
			}
			onFace := x&scenesculpt.SculptBrickMask == 0 || y&scenesculpt.SculptBrickMask == 0 || z&scenesculpt.SculptBrickMask == 0
			return g.Level[p] == scenesculpt.PageFull || onFace
		}
		for z := range f.Nz + 1 {
			for y := range sy {
				for x := range sx {
					if sampled(x, y, z) && *g.At(x, y, z) != dense[(z*sy+y)*sx+x] {
						t.Fatalf("sculpt %d: corner (%d, %d, %d) sampled %v, the whole grid %v", n, x, y, z, *g.At(x, y, z), dense[(z*sy+y)*sx+x])
					}
				}
			}
		}
		for z := range f.Nz {
			for y := range f.Ny {
				for x := range f.Nx {
					neg, pos := false, false
					for c := range 8 {
						dx, dy, dz := c&1, (c>>1)&1, (c>>2)&1
						if dense[((z+dz)*sy+y+dy)*sx+x+dx] < 0 {
							neg = true
						} else {
							pos = true
						}
					}
					if !neg || !pos {
						continue
					}
					mixedCells++
					b := g.Brick(x>>scenesculpt.SculptBrickShift, y>>scenesculpt.SculptBrickShift, z>>scenesculpt.SculptBrickShift)
					if g.Slot[b] < 0 || !g.IsLive(b) {
						t.Fatalf("sculpt %d: cell (%d, %d, %d) changes sign but its brick is not live", n, x, y, z)
					}
					for c := range 8 {
						if cx, cy, cz := x+c&1, y+(c>>1)&1, z+(c>>2)&1; !sampled(cx, cy, cz) {
							t.Fatalf("sculpt %d: cell (%d, %d, %d) changes sign but its corner (%d, %d, %d) is not sampled", n, x, y, z, cx, cy, cz)
						}
					}
				}
			}
		}
	}
	if mixedCells == 0 {
		t.Fatal("no random sculpt had a surface")
	}
}
