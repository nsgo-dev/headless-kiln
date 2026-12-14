package scene

import (
	"context"
	"math"
	"math/bits"
	"runtime"
	"sync"
	"sync/atomic"
)

// The sampling grid is split into bricks of 8x8x8 cells. Polygonize bounds the field over each brick by interval arithmetic and samples only the bricks the surface can cross, so its time and memory follow the surface's area rather than the box's volume, and it evaluates each brick with only the primitives that can change the field there.
const (
	sculptBrickShift = 3
	sculptBrick      = 1 << sculptBrickShift
	sculptBrickMask  = sculptBrick - 1
	sculptBrickCells = sculptBrick * sculptBrick * sculptBrick
)

// sculptBrickReach is how far, in voxels along each axis from a brick's centre, a brick's interval bound holds: its 8 cells on either side of the centre (4 voxels) plus the half voxel the gradient and Newton samples of a cell may reach outside it.
const sculptBrickReach = 4.5

// sculptMargin is the slack every interval decision keeps, far above the rounding of the float64 evaluation, so a primitive is dropped from a brick or a brick is skipped only when that cannot change any value Polygonize computes.
func sculptMargin(v float64) float64 { return 1e-7 * (1 + math.Abs(v)) }

// lipschitz is how fast the primitive's distance can change per metre, so its distance over a ball of radius r about c lies within evalPrim(c) ± lipschitz*r. The sphere, box and torus distances are exact (1); a tapered capsule's radius changes along the segment, adding |r2-r1|/|b-a|, which capsuleInterval caps. An ellipsoid is bounded separately by ellipsoidInterval.
func (p *compiledPrim) lipschitz() float64 {
	if p.shape != "capsule" {
		return 1
	}
	var b2 float64
	for c := range 3 {
		b2 += sq(p.b[c] - p.a[c])
	}
	if b2 <= 1e-12 {
		return 1
	}
	return 1 + math.Abs(p.r2-p.r1)/math.Sqrt(b2)
}

// primInterval bounds evalPrim(p) over the ball of radius r about (x, y, z).
func primInterval(p *compiledPrim, x, y, z, r float64) (lo, hi float64) {
	switch p.shape {
	case "ellipsoid":
		lo, hi = ellipsoidInterval(p, x, y, z, r)
	case "capsule":
		lo, hi = capsuleInterval(p, x, y, z, r)
	case "tube":
		// The margin is added once below.
		lo, hi = p.tube.bound([][3]float64{{x, y, z}}, r, nil)
	case "panel":
		lo, hi = p.panelInterval(x, y, z, r)
	default:
		d := evalPrim(p, x, y, z)
		lo, hi = d-r, d+r
	}
	return lo - sculptMargin(lo), hi + sculptMargin(hi)
}

// capsuleInterval bounds a capsule's distance over the ball of radius r about (x, y, z) by the tighter of two bounds. Its Lipschitz bound grows without limit as a tapered capsule gets short compared with its taper, so it also uses the one that does not depend on the slope: the distance is the distance to the segment, which changes by at most 1 per metre, less a radius between the smaller and the larger end radius.
func capsuleInterval(p *compiledPrim, x, y, z, r float64) (lo, hi float64) {
	d := evalPrim(p, x, y, z)
	l := p.lipschitz()
	lo, hi = d-l*r, d+l*r
	seg := capsuleSegmentDistance(p, x, y, z)
	rmin, rmax := min(p.r1, p.r2), max(p.r1, p.r2)
	return max(lo, max(0, seg-r)-rmax), min(hi, seg+r-rmin)
}

// capsuleSegmentDistance is the distance from (x, y, z) to the capsule's segment, computed as evalPrim computes it before subtracting the radius.
func capsuleSegmentDistance(p *compiledPrim, x, y, z float64) float64 {
	pax, pay, paz := x-p.a[0], y-p.a[1], z-p.a[2]
	bax, bay, baz := p.b[0]-p.a[0], p.b[1]-p.a[1], p.b[2]-p.a[2]
	b2 := bax*bax + bay*bay + baz*baz
	h := 0.0
	if b2 > 1e-12 {
		h = clampF64((pax*bax+pay*bay+paz*baz)/b2, 0, 1)
	}
	dx, dy, dz := pax-bax*h, pay-bay*h, paz-baz*h
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// ellipsoidInterval bounds the ellipsoid's distance estimate k0(k0-1)/k1 over the ball of radius r about (x, y, z). It is (k0-1)*g with g = k0/k1, which always lies between the smallest and largest radius; k0 = |p/radii| changes by at most 1/rmin per metre and k1 = |p/radii²| by at most 1/rmin², so bounding k0 and g bounds the estimate without assuming it is a true distance.
func ellipsoidInterval(p *compiledPrim, x, y, z, r float64) (lo, hi float64) {
	px, py, pz := p.local(x, y, z)
	rx, ry, rz := p.radii[0], p.radii[1], p.radii[2]
	rmin, rmax := min(rx, min(ry, rz)), max(rx, max(ry, rz))
	k0 := math.Sqrt(sq(px/rx) + sq(py/ry) + sq(pz/rz))
	k1 := math.Sqrt(sq(px/(rx*rx)) + sq(py/(ry*ry)) + sq(pz/(rz*rz)))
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

// primDistanceInterval bounds primDistance(i) over the ball of radius r about (x, y, z): the primitive joined with its reflection by a hard union. For a tube it also appends to segs, when not nil, the sub-segments that can be nearest in the ball or its reflection.
func (f *SculptField) primDistanceInterval(i int, x, y, z, r float64, segs *[]int32) (lo, hi float64) {
	cp := &f.prims[i]
	mx, my, mz := x, y, z
	switch cp.mirrorAxis {
	case "x":
		mx = -x
	case "y":
		my = -y
	case "z":
		mz = -z
	}
	if cp.tube != nil {
		cs := [2][3]float64{{x, y, z}, {mx, my, mz}}
		centres := cs[:1]
		if cp.mirrorAxis != "" {
			centres = cs[:2]
		}
		lo, hi = cp.tube.bound(centres, r, segs)
		a := f.detailReach(cp, x, y, z, mx, my, mz, r)
		return lo - a - sculptMargin(lo), hi + a + sculptMargin(hi)
	}
	lo, hi = primInterval(cp, x, y, z, r)
	if cp.mirrorAxis != "" {
		mlo, mhi := primInterval(cp, mx, my, mz, r)
		lo, hi = min(lo, mlo), min(hi, mhi)
	}
	// Detail moves the surface by at most its reach, a hard bound, so the widened interval still holds the displaced distance.
	a := f.detailReach(cp, x, y, z, mx, my, mz, r)
	return lo - a, hi + a
}

// tubeDrops reports whether tube primitive i, a union, loses by at least band to hi everywhere in the ball of radius r about (x, y, z), judged from the sphere holding the whole tube. Its lower bound never exceeds the one primDistanceInterval gives, so when it drops the tube, foldInterval would have dropped it too, and the fold comes out exactly the same without bounding the tube's chunks and sub-segments.
func (f *SculptField) tubeDrops(i int, x, y, z, r, hi, band float64) bool {
	cp := &f.prims[i]
	if cp.tube == nil || cp.op != "union" {
		return false
	}
	cs := [2][3]float64{{x, y, z}, {x, y, z}}
	centres := cs[:1]
	if ax := axisIdx(cp.mirrorAxis); cp.mirrorAxis != "" {
		cs[1][ax] = -cs[1][ax]
		centres = cs[:2]
	}
	lo := cp.tube.lower(centres, r)
	lo -= f.detailReach(cp, x, y, z, cs[1][0], cs[1][1], cs[1][2], r) + sculptMargin(lo)
	return lo >= hi+band+sculptMargin(hi)
}

// sculptKeep is what a region's bound keeps: the primitives that can change the field there, in file order, and for each kept tube the sub-segments that can be its nearest there, so a long tube costs a few sub-segments per sample rather than all of them.
type sculptKeep struct {
	prims []int32
	// segs holds the kept tubes' sub-segments one after another, and span[k] is prims[k]'s range in it, empty for every other shape.
	segs []int32
	span [][2]int32
	// los is boundIn's scratch space for a tube's sub-segment lower bounds, kept with the list so it is allocated once.
	los []float64
}

// reset empties k for reuse.
func (k *sculptKeep) reset() {
	k.prims, k.segs, k.span = k.prims[:0], k.segs[:0], k.span[:0]
}

// tubeSegs is the kept sub-segments of the k-th kept primitive, nil when it is not a tube.
func (k *sculptKeep) tubeSegs(n int) []int32 {
	sp := k.span[n]
	if sp[0] == sp[1] {
		return nil
	}
	return k.segs[sp[0]:sp[1]]
}

// sminTerm is the blend radius smin and smax apply: a k of at most 1e-6 is a hard minimum.
func sminTerm(k float64) float64 {
	if k <= 1e-6 {
		return 0
	}
	return k
}

// bound bounds the field over the ball of radius r about (x, y, z) and appends to keep, in file order, the primitives that can change it there. smin and smax never decrease when either operand grows, so folding the primitives' intervals through them bounds the field. A union whose distance is at least k above the solid's everywhere in the ball leaves the smooth minimum exactly equal to the solid (its blend term is exactly 0), and likewise a subtract or intersect that cannot reach the smooth maximum, so dropping them gives the same float64 value as the whole fold at every point of the ball.
//
// A kept tube also keeps only its sub-segments that can be nearest in the ball (primDistanceInterval), which gives it exactly its whole distance there.
func (f *SculptField) bound(x, y, z, r float64, keep *sculptKeep) (lo, hi float64) {

	return f.boundBands(x, y, z, r, keep, false)
}

// colorBound is bound keeping, besides the primitives that can change the field in the ball, every painting primitive whose operand comes within its colour band of the solid's there, so blendOf's colour weights over the kept primitives equal Blend's exactly at every point of the ball: a dropped primitive's operand loses by at least the wider of its k and its colorBlend, so its blend term and its share of the colour are both exactly 0.
func (f *SculptField) colorBound(x, y, z, r float64, keep *sculptKeep) (lo, hi float64) {
	return f.boundBands(x, y, z, r, keep, true)
}

// boundBands is bound, widening the band a painting primitive must lose by to be dropped to its colorBlend when color is set.
//
// A blend group is one operand of the sculpt's fold: its members' intervals fold into the group's interval, each member dropped only when it cannot change the group's field in the ball, and the whole group is dropped, with every member it kept, only when the group's field cannot change the sculpt's there.
func (f *SculptField) boundBands(x, y, z, r float64, keep *sculptKeep, color bool) (lo, hi float64) {
	ox, oy, oz, or := x, y, z, r
	if f.deform != nil {
		qx, qy, qz, qr, ok := f.deform.invBound(x, y, z, r)
		if !ok {
			for _, idx := range f.order {
				keep.prims = append(keep.prims, idx)
				keep.span = append(keep.span, [2]int32{0, 0})
			}
			return -1e9, 1e9
		}
		x, y, z, r = qx, qy, qz, qr
	}
	// The fold starts from the same far-away solid sdfOf starts from, which the first operand replaces exactly when it is not the first primitive, as in a separate shell's field or a main solid whose first primitives make shells.
	lo, hi = 1e9, 1e9
	// clo and chi bound the field of the group a blend shell is cut to.
	clo, chi := 1e9, 1e9
	for n := 0; n < len(f.order); {
		i := int(f.order[n])
		cp := &f.prims[i]
		if cp.op == "paint" {
			n++
			// A paint never changes the field, so bound drops it; colorBound keeps it wherever its operand comes within half its colour band of 0, the only places its share of the colour is not exactly 0 (paintShare).
			if !color {
				continue
			}
			start := int32(len(keep.segs))
			plo, _ := f.primDistanceInterval(i, x, y, z, r, &keep.segs)
			if h := sminTerm(cp.cb) / 2; plo > h+sculptMargin(h) {
				keep.segs = keep.segs[:start]
				continue
			}
			keep.prims = append(keep.prims, int32(i))
			keep.span = append(keep.span, [2]int32{start, int32(len(keep.segs))})
			continue
		}
		if cp.group < 0 {
			n++
			if i != 0 && f.tubeDrops(i, x, y, z, r, hi, dropBand(cp.k, cp.cb, color && cp.paints)) {
				continue
			}
			start := int32(len(keep.segs))
			plo, phi := f.primDistanceInterval(i, x, y, z, r, &keep.segs)
			if i == 0 {
				lo, hi = plo, phi
				keep.prims = append(keep.prims, 0)
				keep.span = append(keep.span, [2]int32{start, int32(len(keep.segs))})
				continue
			}
			var drop bool
			if drop, lo, hi = foldInterval(lo, hi, plo, phi, cp.op, cp.k, dropBand(cp.k, cp.cb, color && cp.paints)); drop {
				keep.segs = keep.segs[:start]
				continue
			}
			keep.prims = append(keep.prims, int32(i))
			keep.span = append(keep.span, [2]int32{start, int32(len(keep.segs))})
			continue
		}
		g := &f.groups[cp.group]
		n += len(g.members)
		prims, segs := len(keep.prims), len(keep.segs)
		gx, gy, gz, gr := x, y, z, r
		groupOK := true
		if g.deform != nil {
			gx, gy, gz, gr, groupOK = g.deform.invBound(x, y, z, r)
		}
		var glo, ghi float64
		if !groupOK {
			for _, m := range g.members {
				keep.prims = append(keep.prims, m)
				keep.span = append(keep.span, [2]int32{0, 0})
			}
			glo, ghi = -1e9, 1e9
		} else {
			for mi, m := range g.members {
				mcp := &f.prims[m]
				if mi != 0 && f.tubeDrops(int(m), gx, gy, gz, gr, ghi, dropBand(mcp.k, mcp.cb, color && (mcp.paints || mcp.op == "union"))) {
					continue
				}
				start := int32(len(keep.segs))
				plo, phi := f.primDistanceInterval(int(m), gx, gy, gz, gr, &keep.segs)
				if mi == 0 {
					glo, ghi = plo, phi
				} else {
					var drop bool
					if drop, glo, ghi = foldInterval(glo, ghi, plo, phi, mcp.op, mcp.k, dropBand(mcp.k, mcp.cb, color && (mcp.paints || mcp.op == "union"))); drop {
						keep.segs = keep.segs[:start]
						continue
					}
				}
				keep.prims = append(keep.prims, m)
				keep.span = append(keep.span, [2]int32{start, int32(len(keep.segs))})
			}
			if a := f.groupDetailReach(g, gx, gy, gz, gr); a > 0 {
				glo, ghi = glo-a, ghi+a
			}
			if g.deform != nil {
				glo *= g.deform.scale
				ghi *= g.deform.scale
			}
		}
		clip := int(cp.group) == f.clip-1
		if clip {
			clo, chi = glo, ghi
		}
		if g.members[0] == 0 {
			lo, hi = glo, ghi
			continue
		}
		var drop bool
		// A blend shell keeps its own group wherever the group cannot change the fold, since the cut still reads its field.
		if drop, lo, hi = foldInterval(lo, hi, glo, ghi, g.op, g.k, dropBand(g.k, g.cb, color && g.paints)); drop && !clip {
			keep.prims, keep.span, keep.segs = keep.prims[:prims], keep.span[:prims], keep.segs[:segs]
		}
	}
	if a := f.docDetailReach(x, y, z, r); a > 0 {
		lo, hi = lo-a, hi+a
	}
	if f.deform != nil {
		lo *= f.deform.scale
		hi *= f.deform.scale
		clo *= f.deform.scale
		chi *= f.deform.scale
	}
	if f.clip == 0 {
		return lo, hi
	}
	bd := f.clipBox(ox, oy, oz)
	return f.clipTo(lo, clo, bd-or), f.clipTo(hi, chi, bd+or)
}

// dropBand is how far an operand blended over k, and over the colour band cb when painted, must lose for dropping it to leave both the field and the colour weights exactly as they are.
func dropBand(k, cb float64, painted bool) float64 {
	band := sminTerm(k)
	if painted {
		band = max(band, sminTerm(cb))
	}
	return band
}

// foldInterval folds the operand interval [plo, phi] into the solid's [lo, hi] by op over k, or reports drop when the operand loses by at least band everywhere, which leaves the smooth minimum or maximum exactly equal to the solid (its blend term is exactly 0).
func foldInterval(lo, hi, plo, phi float64, op string, k, band float64) (drop bool, _, _ float64) {
	switch op {
	case "subtract":
		// smax(d, -dp) is d wherever -dp <= d - k.
		if -plo <= lo-band-sculptMargin(lo) {
			return true, lo, hi
		}
		return false, smax(lo, -phi, k), smax(hi, -plo, k)
	case "intersect":
		if phi <= lo-band-sculptMargin(lo) {
			return true, lo, hi
		}
		return false, smax(lo, plo, k), smax(hi, phi, k)
	}
	if plo >= hi+band+sculptMargin(hi) {
		return true, lo, hi
	}
	return false, smin(lo, plo, k), smin(hi, phi, k)
}

// sdfOf is SDF folding only the primitives keep lists, and of each tube only the sub-segments it lists, which bound returns for a region; inside that region it equals SDF exactly. A nil keep folds every primitive.
func (f *SculptField) sdfOf(keep *sculptKeep, x, y, z float64) float64 {
	ox, oy, oz := x, y, z
	if f.deform != nil {
		x, y, z = f.deform.inv(x, y, z)
	}
	d, gd := 1e9, 0.0
	// cd is the field of the group a blend shell is cut to (clipTo); every keep the bounds give keeps that group.
	cd := 1e9
	n := f.foldLen(keep)
	for kn := range n {
		i, segs := f.foldItem(keep, kn)
		cp := &f.prims[i]
		if cp.op == "paint" {
			// A paint primitive colours the surface and never moves it.
			continue
		}
		px, py, pz := x, y, z
		if cp.group >= 0 {
			if gdef := f.groups[cp.group].deform; gdef != nil {
				px, py, pz = gdef.inv(x, y, z)
			}
		}
		dp := f.primDistanceOf(i, segs, px, py, pz)
		if cp.group >= 0 {
			g := &f.groups[cp.group]
			if int32(i) == g.members[0] {
				gd = dp
			} else {
				gd = sculptCombine(gd, dp, cp.op, f.joinK(cp, gd, px, py, pz))
			}
			if !f.groupEnds(keep, kn) {
				continue
			}
			gd = f.groupDetail(g, gd, px, py, pz)
			if g.deform != nil {
				gd *= g.deform.scale
			}
			if int(cp.group) == f.clip-1 {
				cd = gd
			}
			if g.members[0] == 0 {
				d = gd
			} else {
				d = sculptCombine(d, gd, g.op, g.k)
			}
			continue
		}
		if i == 0 {
			d = dp
			continue
		}
		d = sculptCombine(d, dp, cp.op, f.joinK(cp, d, x, y, z))
	}
	d = f.docDetail(d, x, y, z)
	if f.deform != nil {
		d *= f.deform.scale
		cd *= f.deform.scale
	}
	if f.clip == 0 {
		return d
	}
	return f.clipTo(d, cd, f.clipBox(ox, oy, oz))
}

// clipTo is the field d of a blend shell cut, by a hard intersection, to where the field gd of its group is within the group's k and inside its grid by the box distance bd (clipBox). Where gd reaches k the fused fold's fillet with the main solid has ended, so the cut meets the main solid's surface tangentially and is hidden inside it everywhere else; the box keeps the shell closed where a distance estimate, such as a thin ellipsoid's, stays within k further out than the grid reaches, which happens only inside the main solid or under the fillet's last fraction of k. Any other field is d itself.
func (f *SculptField) clipTo(d, gd, bd float64) float64 {
	if f.clip == 0 {
		return d
	}
	return math.Max(d, math.Max(gd-f.groups[f.clip-1].k, bd))
}

// clipBox is the box distance from (x, y, z) to the grid shrunk by 1.5 voxels: negative inside, and at least 1.5 voxels on every corner of the grid's faces, so no surface of a blend shell reaches them. It changes by at most 1 per metre.
func (f *SculptField) clipBox(x, y, z float64) float64 {
	p := [3]float64{x, y, z}
	n := [3]int{f.nx, f.ny, f.nz}
	m := 1.5 * f.voxel
	d := math.Inf(-1)
	for c := range 3 {
		d = max(d, f.gridCoord(c, 0)+m-p[c], p[c]-f.gridCoord(c, n[c])+m)
	}
	return d
}

// sculptGrid holds the corner samples of the bricks Polygonize needs, a page of 8x8x8 corners per brick, and the bricks whose cells it extracts. A brick's page holds the corners at its own lower indices, so a cell at a brick's upper faces reads corners from the pages of the bricks above it.
type sculptGrid struct {
	f          *SculptField
	nx, ny, nz int
	// pbx, pby, pbz count the bricks along each axis that hold corners (corner indices 0..n), cbx, cby, cbz the ones that hold cells (0..n-1).
	pbx, pby, pbz int
	cbx, cby, cbz int
	// page is each brick's page number, -1 when none of its corners are sampled. vals holds each page's corner values, keeps the primitives its brick's bound keeps, and level how much of it is sampled: pageFaces for the corners on its three lower faces, which are all the cells of the bricks below it read, or pageFull.
	page  []int32
	vals  []*[sculptBrickCells]float64
	keeps []*sculptKeep
	level []uint8
	// slot is each cell brick's number among the active bricks, the ones whose bound does not exclude the surface, or -1; actives lists them in the order they became active. live marks, in a bitset per row of bricks along x, the active bricks with corners of both signs, the only ones with cells that change sign.
	slot    []int32
	actives []int32
	live    []uint64
	words   int
}

const (
	pageFaces = 1
	pageFull  = 2
)

// pageRequest asks samplePages to sample the page of brick from level from (0 when nothing of it is sampled yet) to level to.
type pageRequest struct {
	brick    int
	from, to uint8
}

func (g *sculptGrid) brick(bx, by, bz int) int { return (bz*g.pby+by)*g.pbx + bx }

// brickCentre is the sculpt-space centre of brick (bx, by, bz) and the radius of the ball its interval bound covers.
func (g *sculptGrid) brickCentre(bx, by, bz int) (x, y, z, r float64) {
	c := func(axis, b int) float64 {
		i := float64(b*sculptBrick) + sculptBrick/2
		if axis == g.f.mirAx {
			return (i - float64(g.f.half)) * g.f.voxel
		}
		return g.f.minB[axis] + i*g.f.voxel
	}
	return c(0, bx), c(1, by), c(2, bz), (sculptBrickReach*math.Sqrt(3) + 0.01) * g.f.voxel
}

// at is the sample at corner (x, y, z), which must be sampled.
func (g *sculptGrid) at(x, y, z int) *float64 {
	p := g.page[g.brick(x>>sculptBrickShift, y>>sculptBrickShift, z>>sculptBrickShift)]
	return &g.vals[p][((z&sculptBrickMask)*sculptBrick+(y&sculptBrickMask))*sculptBrick+(x&sculptBrickMask)]
}

// cellSlot is the active slot of the brick holding cell (x, y, z) and the cell's index within it.
func (g *sculptGrid) cellSlot(x, y, z int) (int32, int) {
	b := g.brick(x>>sculptBrickShift, y>>sculptBrickShift, z>>sculptBrickShift)
	return g.slot[b], ((z&sculptBrickMask)*sculptBrick+(y&sculptBrickMask))*sculptBrick + (x & sculptBrickMask)
}

// parallel runs fn(i) for every i in [0, n) on every core. Each call must write only its own outputs, so the result does not depend on the scheduling.
func parallel(n int, fn func(i int)) {
	_ = parallelCtx(context.Background(), n, fn)
}

// parallelCtx runs fn(i) for every i in [0, n) on every core, stopping before claiming new items when ctx is cancelled and waiting for active workers to finish so no goroutines linger.
func parallelCtx(ctx context.Context, n int, fn func(i int)) error {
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
func parallelChunks(n int, fn func(lo, hi int)) {
	_ = parallelChunksCtx(context.Background(), n, fn)
}

// parallelChunksCtx is parallelChunks that stops claiming new chunks when ctx is cancelled.
func parallelChunksCtx(ctx context.Context, n int, fn func(lo, hi int)) error {
	const chunk = 1024
	return parallelCtx(ctx, (n+chunk-1)/chunk, func(c int) { fn(c*chunk, min(c*chunk+chunk, n)) })
}

// newSculptGrid bounds the field over every cell brick, samples the pages of the bricks the surface can cross, and marks the ones it does cross live.
func newSculptGrid(f *SculptField) *sculptGrid {
	g, _ := newSculptGridCtx(context.Background(), f)
	return g
}

func newSculptGridCtx(ctx context.Context, f *SculptField) (*sculptGrid, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g := &sculptGrid{f: f, nx: f.nx, ny: f.ny, nz: f.nz}
	g.pbx, g.pby, g.pbz = f.nx>>sculptBrickShift+1, f.ny>>sculptBrickShift+1, f.nz>>sculptBrickShift+1
	g.cbx, g.cby, g.cbz = (f.nx+sculptBrickMask)>>sculptBrickShift, (f.ny+sculptBrickMask)>>sculptBrickShift, (f.nz+sculptBrickMask)>>sculptBrickShift
	nb := g.pbx * g.pby * g.pbz
	g.page = make([]int32, nb)
	g.slot = make([]int32, nb)
	for i := range g.page {
		g.page[i], g.slot[i] = -1, -1
	}
	g.words = (g.cbx + 63) / 64
	g.live = make([]uint64, g.cby*g.cbz*g.words)

	// A cell brick is active when its bound does not exclude 0: every cell with corners of both signs lies in one.
	crosses := make([]bool, g.cbx*g.cby*g.cbz)
	if err := parallelCtx(ctx, g.cbz, func(bz int) {
		var keep sculptKeep
		for by := range g.cby {
			if ctx.Err() != nil {
				return
			}
			for bx := range g.cbx {
				x, y, z, r := g.brickCentre(bx, by, bz)
				keep.reset()
				lo, hi := f.bound(x, y, z, r, &keep)
				crosses[(bz*g.cby+by)*g.cbx+bx] = lo <= sculptMargin(lo) && hi >= -sculptMargin(hi)
			}
		}
	}); err != nil {
		return nil, err
	}
	var reqs []pageRequest
	for bz := range g.cbz {
		for by := range g.cby {
			for bx := range g.cbx {
				if crosses[(bz*g.cby+by)*g.cbx+bx] {
					g.markActive(bx, by, bz, &reqs)
				}
			}
		}
	}
	if err := g.samplePagesCtx(ctx, reqs); err != nil {
		return nil, err
	}

	// An active brick whose corners all have one sign has no cell, face or edge that changes sign, so the sweeps skip it.
	mixed := make([]bool, len(g.actives))
	if err := parallelCtx(ctx, len(g.actives), func(s int) {
		b := int(g.actives[s])
		x0, y0, z0 := b%g.pbx*sculptBrick, b/g.pbx%g.pby*sculptBrick, b/(g.pbx*g.pby)*sculptBrick
		neg, pos := false, false
		for z := z0; z <= min(z0+sculptBrick, g.nz); z++ {
			for y := y0; y <= min(y0+sculptBrick, g.ny); y++ {
				for x := x0; x <= min(x0+sculptBrick, g.nx); x++ {
					if *g.at(x, y, z) < 0 {
						neg = true
					} else {
						pos = true
					}
				}
			}
		}
		mixed[s] = neg && pos
	}); err != nil {
		return nil, err
	}
	for s, b := range g.actives {
		if mixed[s] {
			g.setLive(int(b))
		}
	}
	return g, nil
}

// isLive reports whether cell brick b is live.
func (g *sculptGrid) isLive(b int) bool {
	bx, by, bz := b%g.pbx, b/g.pbx%g.pby, b/(g.pbx*g.pby)
	return g.live[(bz*g.cby+by)*g.words+bx/64]&(1<<(bx%64)) != 0
}

// setLive marks cell brick b live.
func (g *sculptGrid) setLive(b int) {
	bx, by, bz := b%g.pbx, b/g.pbx%g.pby, b/(g.pbx*g.pby)
	g.live[(bz*g.cby+by)*g.words+bx/64] |= 1 << (bx % 64)
}

// markActive makes cell brick (bx, by, bz) active and requests the corners its cells read that are not sampled yet: its own page whole, and the lower faces of the pages above it.
func (g *sculptGrid) markActive(bx, by, bz int, reqs *[]pageRequest) {
	b := g.brick(bx, by, bz)
	if g.slot[b] >= 0 {
		return
	}
	g.slot[b] = int32(len(g.actives))
	g.actives = append(g.actives, int32(b))
	for dz := range 2 {
		for dy := range 2 {
			for dx := range 2 {
				// The last brick along an axis may hold its cells' upper corners itself, with no page above it.
				if bx+dx >= g.pbx || by+dy >= g.pby || bz+dz >= g.pbz {
					continue
				}
				pb := g.brick(bx+dx, by+dy, bz+dz)
				want := uint8(pageFaces)
				if dx == 0 && dy == 0 && dz == 0 {
					want = pageFull
				}
				p := g.page[pb]
				if p < 0 {
					p = int32(len(g.vals))
					g.page[pb] = p
					g.vals = append(g.vals, new([sculptBrickCells]float64))
					g.keeps = append(g.keeps, nil)
					g.level = append(g.level, 0)
				}
				if g.level[p] < want {
					*reqs = append(*reqs, pageRequest{brick: pb, from: g.level[p], to: want})
					g.level[p] = want
				}
			}
		}
	}
}

// samplePages evaluates the requested corners, each page with the primitives its brick's bound keeps.
func (g *sculptGrid) samplePages(reqs []pageRequest) {
	_ = g.samplePagesCtx(context.Background(), reqs)
}

func (g *sculptGrid) samplePagesCtx(ctx context.Context, reqs []pageRequest) error {
	// A page first asked for its faces and then raised to full in one batch is sampled once, by one worker.
	seen := make(map[int]int, len(reqs))
	uniq := reqs[:0:0]
	for _, r := range reqs {
		if i, ok := seen[r.brick]; ok {
			uniq[i].from, uniq[i].to = min(uniq[i].from, r.from), max(uniq[i].to, r.to)
			continue
		}
		seen[r.brick] = len(uniq)
		uniq = append(uniq, r)
	}
	return parallelCtx(ctx, len(uniq), func(n int) {
		b, from, to := uniq[n].brick, uniq[n].from, uniq[n].to
		bx, by, bz := b%g.pbx, (b/g.pbx)%g.pby, b/(g.pbx*g.pby)
		p := g.page[b]
		keep := g.keeps[p]
		if keep == nil {
			x, y, z, r := g.brickCentre(bx, by, bz)
			keep = &sculptKeep{}
			g.f.bound(x, y, z, r, keep)
			g.keeps[p] = keep
		}
		vals := g.vals[p]
		for lz := range min(sculptBrick, g.nz+1-bz*sculptBrick) {
			if ctx.Err() != nil {
				return
			}
			wz := g.f.gridCoord(2, bz*sculptBrick+lz)
			for ly := range min(sculptBrick, g.ny+1-by*sculptBrick) {
				wy := g.f.gridCoord(1, by*sculptBrick+ly)
				for lx := range min(sculptBrick, g.nx+1-bx*sculptBrick) {
					onFace := lx == 0 || ly == 0 || lz == 0
					if (to == pageFaces && !onFace) || (from == pageFaces && onFace) {
						continue
					}
					vals[(lz*sculptBrick+ly)*sculptBrick+lx] = g.f.sdfOf(keep, g.f.gridCoord(0, bx*sculptBrick+lx), wy, wz)
				}
			}
		}
	})
}

// activateAround makes active and live the bricks of the up to eight cells around corner (x, y, z), whose sign a checkerboard fix just changed, sampling the corners they need.
func (g *sculptGrid) activateAround(x, y, z int) {
	var reqs []pageRequest
	for cz := z - 1; cz <= z; cz++ {
		for cy := y - 1; cy <= y; cy++ {
			for cx := x - 1; cx <= x; cx++ {
				if cx >= 0 && cy >= 0 && cz >= 0 && cx < g.nx && cy < g.ny && cz < g.nz {
					g.markActive(cx>>sculptBrickShift, cy>>sculptBrickShift, cz>>sculptBrickShift, &reqs)
				}
			}
		}
	}
	g.samplePages(reqs)
	for cz := z - 1; cz <= z; cz++ {
		for cy := y - 1; cy <= y; cy++ {
			for cx := x - 1; cx <= x; cx++ {
				if cx >= 0 && cy >= 0 && cz >= 0 && cx < g.nx && cy < g.ny && cz < g.nz {
					g.setLive(g.brick(cx>>sculptBrickShift, cy>>sculptBrickShift, cz>>sculptBrickShift))
				}
			}
		}
	}
}

// eachLiveCell calls fn for every cell of the live bricks in row (y, z), in increasing x, reading the row's bitset afresh after each brick so a brick fn makes live further along the row is visited too.
func (g *sculptGrid) eachLiveCell(y, z int, fn func(x int)) {
	row := ((z>>sculptBrickShift)*g.cby + (y >> sculptBrickShift)) * g.words
	for bx := g.nextLive(row, 0); bx >= 0; bx = g.nextLive(row, bx+1) {
		for x := bx * sculptBrick; x < min(bx*sculptBrick+sculptBrick, g.nx); x++ {
			fn(x)
		}
	}
}

// nextLive is the first live brick at or after bx in the row whose bitset starts at word row, or -1.
func (g *sculptGrid) nextLive(row, bx int) int {
	for w := bx / 64; w < g.words; w++ {
		bitsLeft := g.live[row+w]
		if w == bx/64 {
			bitsLeft &^= 1<<(bx%64) - 1
		}
		if bitsLeft != 0 {
			return w*64 + bits.TrailingZeros64(bitsLeft)
		}
	}
	return -1
}

// sampledTriangles estimates the triangles Polygonize extracts from the grid: two per sign-changing edge of the live bricks' cells, as the checkerboard fixes still to come change only a few corners.
func (g *sculptGrid) sampledTriangles() int {
	n, _ := g.sampledTrianglesCtx(context.Background())
	return n
}

func (g *sculptGrid) sampledTrianglesCtx(ctx context.Context) (int, error) {
	counts := make([]int, len(g.actives))
	if err := parallelCtx(ctx, len(g.actives), func(s int) {
		b := int(g.actives[s])
		if !g.isLive(b) {
			return
		}
		x0, y0, z0 := b%g.pbx*sculptBrick, b/g.pbx%g.pby*sculptBrick, b/(g.pbx*g.pby)*sculptBrick
		n := 0
		for z := z0; z < min(z0+sculptBrick, g.nz); z++ {
			for y := y0; y < min(y0+sculptBrick, g.ny); y++ {
				for x := x0; x < min(x0+sculptBrick, g.nx); x++ {
					neg := *g.at(x, y, z) < 0
					for _, v := range [3]float64{*g.at(x+1, y, z), *g.at(x, y+1, z), *g.at(x, y, z+1)} {
						if (v < 0) != neg {
							n++
						}
					}
				}
			}
		}
		counts[s] = n
	}); err != nil {
		return 0, err
	}
	total := 0
	for _, n := range counts {
		total += n
	}
	return 2 * total, nil
}

// boundIn is bound over the ball of radius r about (x, y, z), folding only what parent keeps: the primitives of parent, and of each kept tube only its kept sub-segments. parent must be what bound or boundIn kept for a region holding every point the caller samples with keep; there the field parent folds equals the sculpt's, so the bound and keep this returns are exact for those points, as bound's are for its whole ball, while costing only the primitives and sub-segments parent kept. Paint primitives are never kept.
func (f *SculptField) boundIn(parent *sculptKeep, x, y, z, r float64, keep *sculptKeep) (lo, hi float64) {
	keep.reset()
	ox, oy, oz, or := x, y, z, r
	if f.deform != nil {
		qx, qy, qz, qr, ok := f.deform.invBound(x, y, z, r)
		if !ok {
			for kn := range len(parent.prims) {
				start := int32(len(keep.segs))
				if segs := parent.tubeSegs(kn); len(segs) > 0 {
					keep.segs = append(keep.segs, segs...)
				}
				keep.prims = append(keep.prims, parent.prims[kn])
				keep.span = append(keep.span, [2]int32{start, int32(len(keep.segs))})
			}
			return -1e9, 1e9
		}
		x, y, z, r = qx, qy, qz, qr
	}
	lo, hi = 1e9, 1e9
	clo, chi := 1e9, 1e9
	n := len(parent.prims)
	for kn := 0; kn < n; {
		i := int(parent.prims[kn])
		cp := &f.prims[i]
		if cp.group < 0 {
			start := int32(len(keep.segs))
			plo, phi := f.primIntervalIn(i, parent.tubeSegs(kn), x, y, z, r, &keep.segs, &keep.los)
			kn++
			if i == 0 {
				lo, hi = plo, phi
				keep.prims = append(keep.prims, 0)
				keep.span = append(keep.span, [2]int32{start, int32(len(keep.segs))})
				continue
			}
			var drop bool
			if drop, lo, hi = foldInterval(lo, hi, plo, phi, cp.op, cp.k, sminTerm(cp.k)); drop {
				keep.segs = keep.segs[:start]
				continue
			}
			keep.prims = append(keep.prims, int32(i))
			keep.span = append(keep.span, [2]int32{start, int32(len(keep.segs))})
			continue
		}
		g := &f.groups[cp.group]
		prims, segs := len(keep.prims), len(keep.segs)
		gx, gy, gz, gr := x, y, z, r
		groupOK := true
		if g.deform != nil {
			gx, gy, gz, gr, groupOK = g.deform.invBound(x, y, z, r)
		}
		var glo, ghi float64
		if !groupOK {
			for kn < n && f.prims[parent.prims[kn]].group == cp.group {
				start := int32(len(keep.segs))
				if ts := parent.tubeSegs(kn); len(ts) > 0 {
					keep.segs = append(keep.segs, ts...)
				}
				keep.prims = append(keep.prims, parent.prims[kn])
				keep.span = append(keep.span, [2]int32{start, int32(len(keep.segs))})
				kn++
			}
			glo, ghi = -1e9, 1e9
		} else {
			// The group's kept members follow one another in parent, its first member always among them.
			for first := true; kn < n && f.prims[parent.prims[kn]].group == cp.group; first = false {
				m := parent.prims[kn]
				mcp := &f.prims[m]
				start := int32(len(keep.segs))
				plo, phi := f.primIntervalIn(int(m), parent.tubeSegs(kn), gx, gy, gz, gr, &keep.segs, &keep.los)
				kn++
				if first {
					glo, ghi = plo, phi
				} else {
					var drop bool
					if drop, glo, ghi = foldInterval(glo, ghi, plo, phi, mcp.op, mcp.k, sminTerm(mcp.k)); drop {
						keep.segs = keep.segs[:start]
						continue
					}
				}
				keep.prims = append(keep.prims, m)
				keep.span = append(keep.span, [2]int32{start, int32(len(keep.segs))})
			}
			if a := f.groupDetailReach(g, gx, gy, gz, gr); a > 0 {
				glo, ghi = glo-a, ghi+a
			}
			if g.deform != nil {
				glo *= g.deform.scale
				ghi *= g.deform.scale
			}
		}
		clip := int(cp.group) == f.clip-1
		if clip {
			clo, chi = glo, ghi
		}
		if g.members[0] == 0 {
			lo, hi = glo, ghi
			continue
		}
		var drop bool
		if drop, lo, hi = foldInterval(lo, hi, glo, ghi, g.op, g.k, sminTerm(g.k)); drop && !clip {
			keep.prims, keep.span, keep.segs = keep.prims[:prims], keep.span[:prims], keep.segs[:segs]
		}
	}
	if a := f.docDetailReach(x, y, z, r); a > 0 {
		lo, hi = lo-a, hi+a
	}
	if f.deform != nil {
		lo *= f.deform.scale
		hi *= f.deform.scale
		clo *= f.deform.scale
		chi *= f.deform.scale
	}
	if f.clip == 0 {
		return lo, hi
	}
	bd := f.clipBox(ox, oy, oz)
	return f.clipTo(lo, clo, bd-or), f.clipTo(hi, chi, bd+or)
}

// primIntervalIn is primDistanceInterval over the ball of radius r about (x, y, z), a tube's taken over only the sub-segments within lists, of which it appends to segs those that can be the nearest in the ball; los is scratch space for their lower bounds. Every other shape ignores within.
func (f *SculptField) primIntervalIn(i int, within []int32, x, y, z, r float64, segs *[]int32, los *[]float64) (lo, hi float64) {
	cp := &f.prims[i]
	if cp.tube == nil {
		return f.primDistanceInterval(i, x, y, z, r, nil)
	}
	cs := [2][3]float64{{x, y, z}, {x, y, z}}
	centres := cs[:1]
	if cp.mirrorAxis != "" {
		ax := axisIdx(cp.mirrorAxis)
		cs[1][ax] = -cs[1][ax]
		centres = cs[:2]
	}
	lo, hi = math.Inf(1), math.Inf(1)
	*los = (*los)[:0]
	for _, j := range within {
		jlo, jhi := cp.tube.segInterval(j, centres, r)
		lo, hi = min(lo, jlo), min(hi, jhi)
		*los = append(*los, jlo)
	}
	for k, j := range within {
		if jlo := (*los)[k]; jlo-sculptMargin(jlo) <= hi+sculptMargin(hi) {
			*segs = append(*segs, j)
		}
	}
	a := f.detailReach(cp, x, y, z, cs[1][0], cs[1][1], cs[1][2], r)
	return lo - a - sculptMargin(lo), hi + a + sculptMargin(hi)
}
