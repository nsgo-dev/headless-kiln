package scenesculpt

import (
	"context"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

// The sampling grid is split into bricks of 8x8x8 cells. Polygonize bounds the field over each brick by interval arithmetic and samples only the bricks the surface can cross, so its time and memory follow the surface's area rather than the box's volume, and it evaluates each brick with only the primitives that can change the field there.
const (
	SculptBrickShift = 3
	SculptBrick      = 1 << SculptBrickShift
	SculptBrickMask  = SculptBrick - 1
	SculptBrickCells = SculptBrick * SculptBrick * SculptBrick
)

// sculptBrickReach is how far, in voxels along each axis from a brick's centre, a brick's interval bound holds: its 8 cells on either side of the centre (4 voxels) plus the half voxel the gradient and Newton samples of a cell may reach outside it.
const SculptBrickReach = 4.5

// sculptMargin is the slack every interval decision keeps, far above the rounding of the float64 evaluation, so a primitive is dropped from a brick or a brick is skipped only when that cannot change any value Polygonize computes.
func SculptMargin(v float64) float64 { return 1e-7 * (1 + math.Abs(v)) }

// lipschitz is how fast the primitive's distance can change per metre, so its distance over a ball of radius r about c lies within evalPrim(c) ± lipschitz*r. The sphere, box and torus distances are exact (1); a tapered capsule's radius changes along the segment, adding |r2-r1|/|b-a|, which capsuleInterval caps. An ellipsoid is bounded separately by ellipsoidInterval.
func (p *CompiledPrim) lipschitz() float64 {
	if p.Shape != "capsule" {
		return 1
	}
	var b2 float64
	for c := range 3 {
		b2 += Sq(p.B[c] - p.A[c])
	}
	if b2 <= 1e-12 {
		return 1
	}
	return 1 + math.Abs(p.R2-p.R1)/math.Sqrt(b2)
}

// primInterval bounds evalPrim(p) over the ball of radius r about (x, y, z).
func PrimInterval(p *CompiledPrim, x, y, z, r float64) (lo, hi float64) {
	switch p.Shape {
	case "ellipsoid":
		lo, hi = ellipsoidInterval(p, x, y, z, r)
	case "capsule":
		lo, hi = capsuleInterval(p, x, y, z, r)
	case "tube":
		// The margin is added once below.
		lo, hi = p.Tube.Bound([][3]float64{{x, y, z}}, r, nil)
	case "panel":
		lo, hi = p.panelInterval(x, y, z, r)
	case "band", "beard", "layer", "eye", "garment", "wing", "fan", "plume", "plumage", "crystals":
		lo, hi = p.Lay.Interval([3]float64{x, y, z}, r)
	default:
		d := 0.0
		if p.Lobes != nil {
			d = evalPlain(p, x, y, z)
		} else {
			d = EvalPrim(p, x, y, z)
		}
		lo, hi = d-r, d+r
	}
	if p.Lobes != nil {
		lo, hi = p.lobedInterval(lo, hi, x, y, z, r)
	}
	return lo - SculptMargin(lo), hi + SculptMargin(hi)
}

// capsuleInterval bounds a capsule's distance over the ball of radius r about (x, y, z) by the tighter of two bounds. Its Lipschitz bound grows without limit as a tapered capsule gets short compared with its taper, so it also uses the one that does not depend on the slope: the distance is the distance to the segment, which changes by at most 1 per metre, less a radius between the smaller and the larger end radius.
func capsuleInterval(p *CompiledPrim, x, y, z, r float64) (lo, hi float64) {
	d := EvalPrim(p, x, y, z)
	l := p.lipschitz()
	lo, hi = d-l*r, d+l*r
	seg := capsuleSegmentDistance(p, x, y, z)
	rmin, rmax := min(p.R1, p.R2), max(p.R1, p.R2)
	return max(lo, max(0, seg-r)-rmax), min(hi, seg+r-rmin)
}

// capsuleSegmentDistance is the distance from (x, y, z) to the capsule's segment, computed as evalPrim computes it before subtracting the radius.
func capsuleSegmentDistance(p *CompiledPrim, x, y, z float64) float64 {
	pax, pay, paz := x-p.A[0], y-p.A[1], z-p.A[2]
	bax, bay, baz := p.B[0]-p.A[0], p.B[1]-p.A[1], p.B[2]-p.A[2]
	b2 := bax*bax + bay*bay + baz*baz
	h := 0.0
	if b2 > 1e-12 {
		h = ClampF64((pax*bax+pay*bay+paz*baz)/b2, 0, 1)
	}
	dx, dy, dz := pax-bax*h, pay-bay*h, paz-baz*h
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// ellipsoidInterval bounds the ellipsoid's distance estimate k0(k0-1)/k1 over the ball of radius r about (x, y, z). It is (k0-1)*g with g = k0/k1, which always lies between the smallest and largest radius; k0 = |p/radii| changes by at most 1/rmin per metre and k1 = |p/radii²| by at most 1/rmin², so bounding k0 and g bounds the estimate without assuming it is a true distance.
func ellipsoidInterval(p *CompiledPrim, x, y, z, r float64) (lo, hi float64) {
	px, py, pz := p.Local(x, y, z)
	rx, ry, rz := p.Radii[0], p.Radii[1], p.Radii[2]
	rmin, rmax := min(rx, min(ry, rz)), max(rx, max(ry, rz))
	k0 := math.Sqrt(Sq(px/rx) + Sq(py/ry) + Sq(pz/rz))
	k1 := math.Sqrt(Sq(px/(rx*rx)) + Sq(py/(ry*ry)) + Sq(pz/(rz*rz)))
	k0lo, k0hi := max(0, k0-r/rmin), k0+r/rmin
	k1lo, k1hi := max(0, k1-r/(rmin*rmin)), k1+r/(rmin*rmin)
	g1, g2 := rmin, rmax
	if k0lo > 1e-6 && k1lo > 0 {
		g1, g2 = max(g1, k0lo/k1hi), min(g2, k0hi/k1lo)
	}
	a1, a2 := k0lo-1, k0hi-1
	lo, hi = a1*g1, a2*g2
	if a1 < 0 {
		lo = a1 * g2
	}
	if a2 < 0 {
		hi = a2 * g1
	}
	if k0lo <= 1e-6 {
		// evalPrim returns -rmin at the centre itself, where the estimate is undefined.
		lo, hi = min(lo, -rmin), max(hi, -rmin)
	}
	return lo, hi
}

// sculptKeep is what a region's bound keeps: the primitives that can change the field there, in file order, and for each kept tube the sub-segments that can be its nearest there, so a long tube costs a few sub-segments per sample rather than all of them.
type SculptKeep struct {
	Prims []int32 `json:"-" yaml:"-" xml:"-"`
	// segs holds the kept tubes' sub-segments one after another, and span[k] is prims[k]'s range in it, empty for every other shape.
	Segs []int32 `json:"-" yaml:"-" xml:"-"`
	Span [][2]int32
	// Ball is the centre and the radius of the region the keep holds for.
	Ball [4]float64 `json:"-" yaml:"-" xml:"-"`
	// los is boundIn's scratch space for a tube's sub-segment lower bounds, kept with the list so it is allocated once.
	Los []float64 `json:"-" yaml:"-" xml:"-"`
	// Whole has Bound keep the tubes without a list of their sub-segments, so that a sample searches all of them by their chunks, which is faster where few samples share the keep of a finely divided tube.
	Whole bool `json:"-" yaml:"-" xml:"-"`
}

// reset empties k for reuse.
func (k *SculptKeep) Reset() {
	k.Prims, k.Segs, k.Span, k.Whole = k.Prims[:0], k.Segs[:0], k.Span[:0], false
}

// keepRooms are the lists that KeepOf finds in before it copies what is left.
var keepRooms = sync.Pool{New: func() any { return &SculptKeep{} }}

// KeepOf is what find leaves in an empty keep, in lists no longer than that: find appends every candidate before it drops most of them.
func KeepOf(find func(*SculptKeep)) SculptKeep {
	found := keepRooms.Get().(*SculptKeep)
	defer keepRooms.Put(found)
	found.Reset()
	find(found)
	np := len(found.Prims)
	ints := make([]int32, np+len(found.Segs))
	copy(ints, found.Prims)
	copy(ints[np:], found.Segs)
	return SculptKeep{Prims: ints[:np:np], Segs: ints[np:], Span: slices.Clone(found.Span), Ball: found.Ball}
}

// tubeSegs is the kept sub-segments of the k-th kept primitive, nil when it is not a tube.
func (k *SculptKeep) TubeSegs(n int) []int32 {
	sp := k.Span[n]
	if sp[0] == sp[1] {
		return nil
	}
	return k.Segs[sp[0]:sp[1]]
}

// sminTerm is the blend radius smin and smax apply: a k of at most 1e-6 is a hard minimum.
func SminTerm(k float64) float64 {
	if k <= 1e-6 {
		return 0
	}
	return k
}

// dropBand is how far an operand blended over k, and over the colour band cb when painted, must lose for dropping it to leave both the field and the colour weights exactly as they are.
func DropBand(k, cb float64, painted bool) float64 {
	band := SminTerm(k)
	if painted {
		band = max(band, SminTerm(cb))
	}
	return band
}

// foldInterval folds the operand interval [plo, phi] into the solid's [lo, hi] by op over k, or reports drop when the operand loses by at least band everywhere, which leaves the smooth minimum or maximum exactly equal to the solid (its blend term is exactly 0).
func FoldInterval(lo, hi, plo, phi float64, op string, k, band float64) (drop bool, _, _ float64) {
	switch op {
	case "subtract":
		// smax(d, -dp) is d wherever -dp <= d - k.
		if -plo <= lo-band-SculptMargin(lo) {
			return true, lo, hi
		}
		return false, Smax(lo, -phi, k), Smax(hi, -plo, k)
	case "intersect":
		if phi <= lo-band-SculptMargin(lo) {
			return true, lo, hi
		}
		return false, Smax(lo, plo, k), Smax(hi, phi, k)
	}
	if plo >= hi+band+SculptMargin(hi) {
		return true, lo, hi
	}
	return false, Smin(lo, plo, k), Smin(hi, phi, k)
}

const (
	PageFaces = 1
	PageFull  = 2
)

// pageRequest asks samplePages to sample the page of brick from level from (0 when nothing of it is sampled yet) to level to.
type PageRequest struct {
	Brick    int   `json:"-" yaml:"-" xml:"-"`
	From, To uint8 `json:"-" yaml:"-" xml:"-"`
}

// parallel runs fn(i) for every i in [0, n) on every core. Each call must write only its own outputs, so the result does not depend on the scheduling.
func Parallel(n int, fn func(i int)) {
	_ = ParallelCtx(context.Background(), n, fn)
}

// parallelCtx runs fn(i) for every i in [0, n) on every core, stopping before claiming new items when ctx is cancelled and waiting for active workers to finish so no goroutines linger.
func ParallelCtx(ctx context.Context, n int, fn func(i int)) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	workers := min(runtime.GOMAXPROCS(0), n)
	if workers <= 1 {
		for i := range n {
			if err := ctx.Err(); err != nil {
				return err
			}
			fn(i)
		}
		return ctx.Err()
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				if ctx.Err() != nil {
					return
				}
				i := int(next.Add(1) - 1)
				if i >= n {
					return
				}
				fn(i)
			}
		})
	}
	wg.Wait()
	return ctx.Err()
}

// parallelChunks runs fn over [0, n) in chunks of 1024 on every core, so fn can set up scratch buffers once per chunk; like parallel, each call must write only its own outputs.
func ParallelChunks(n int, fn func(lo, hi int)) {
	_ = ParallelChunksCtx(context.Background(), n, fn)
}

// parallelChunksCtx is parallelChunks that stops claiming new chunks when ctx is cancelled.
func ParallelChunksCtx(ctx context.Context, n int, fn func(lo, hi int)) error {
	const chunk = 1024
	return ParallelCtx(ctx, (n+chunk-1)/chunk, func(c int) { fn(c*chunk, min(c*chunk+chunk, n)) })
}
