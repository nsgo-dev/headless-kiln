package sceneclothedit2

import (
	"context"
	"math"
	"math/bits"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenewall"
)

// primDistanceInterval bounds primDistance(i) over the ball of radius r about (x, y, z): the primitive joined with its reflection by a hard union. For a tube it also appends to segs, when not nil, the sub-segments that can be nearest in the ball or its reflection.
func (f *SculptField) primDistanceInterval(i int, x, y, z, r float64, segs *[]int32) (lo, hi float64) {
	cp := &f.Prims[i]
	mx, my, mz := x, y, z
	switch cp.MirrorAxis {
	case "x":
		mx = -x
	case "y":
		my = -y
	case "z":
		mz = -z
	}
	if cp.Tube != nil {
		cs := [2][3]float64{{x, y, z}, {mx, my, mz}}
		centres := cs[:1]
		if cp.MirrorAxis != "" {
			centres = cs[:2]
		}
		lo, hi = cp.Tube.Bound(centres, r, segs)
		a := f.detailReach(cp, x, y, z, mx, my, mz, r)
		return lo - a - scenesculpt.SculptMargin(lo), hi + a + scenesculpt.SculptMargin(hi)
	}
	lo, hi = scenesculpt.PrimInterval(cp, x, y, z, r)
	if cp.MirrorAxis != "" {
		mlo, mhi := scenesculpt.PrimInterval(cp, mx, my, mz, r)
		lo, hi = min(lo, mlo), min(hi, mhi)
	}
	// Detail moves the surface by at most its reach, a hard bound, so the widened interval still holds the displaced distance.
	a := f.detailReach(cp, x, y, z, mx, my, mz, r)
	return lo - a, hi + a
}

// Nearer leaves in keep, which Bound gave for the ball of radius r about (x, y, z), only the sub-segments a closer look at each (CompiledTube.Nearer) still finds may be the nearest in the ball. The field is the same there, and a region many points are read in is read faster.
func (f *SculptField) Nearer(x, y, z, r float64, keep *scenesculpt.SculptKeep) {
	if f.deform != nil {
		var ok bool
		if x, y, z, r, ok = f.deform.InvBound(x, y, z, r); !ok {
			return
		}
	}
	r += f.facingReach(-1)
	segs := keep.Segs[:0]
	for n, i := range keep.Prims {
		cp := &f.Prims[i]
		found := keep.TubeSegs(n)
		if len(found) > 0 {
			c, cr, ok := [3]float64{x, y, z}, r, true
			if cp.Group >= 0 {
				if gdef := f.Groups[cp.Group].Deform; gdef != nil {
					c[0], c[1], c[2], cr, ok = gdef.InvBound(x, y, z, r)
					cr += f.facingReach(int(cp.Group))
				}
			}
			if ok {
				cs := [2][3]float64{c, c}
				centres := cs[:1]
				if cp.MirrorAxis != "" {
					ax := scenesculpt.AxisIdx(cp.MirrorAxis)
					cs[1][ax] = -cs[1][ax]
					centres = cs[:2]
				}
				found, _, _ = cp.Tube.Nearer(centres, cr, found, &keep.Los)
			}
		}
		// A range only ever moves towards the front, over sub-segments already read.
		start := int32(len(segs))
		segs = append(segs, found...)
		keep.Span[n] = [2]int32{start, int32(len(segs))}
	}
	keep.Segs = segs
}

// tubeDrops reports whether tube primitive i, a union, loses by at least band to hi everywhere in the ball of radius r about (x, y, z), judged from the sphere holding the whole tube. Its lower bound never exceeds the one primDistanceInterval gives, so when it drops the tube, foldInterval would have dropped it too, and the fold comes out exactly the same without bounding the tube's chunks and sub-segments.
func (f *SculptField) tubeDrops(i int, x, y, z, r, hi, band float64) bool {
	cp := &f.Prims[i]
	if cp.Tube == nil || cp.Op != "union" {
		return false
	}
	cs := [2][3]float64{{x, y, z}, {x, y, z}}
	centres := cs[:1]
	if ax := scenesculpt.AxisIdx(cp.MirrorAxis); cp.MirrorAxis != "" {
		cs[1][ax] = -cs[1][ax]
		centres = cs[:2]
	}
	lo := cp.Tube.Lower(centres, r)
	lo -= f.detailReach(cp, x, y, z, cs[1][0], cs[1][1], cs[1][2], r) + scenesculpt.SculptMargin(lo)
	return lo >= hi+band+scenesculpt.SculptMargin(hi)
}

// bound bounds the field over the ball of radius r about (x, y, z) and appends to keep, in file order, the primitives that can change it there. smin and smax never decrease when either operand grows, so folding the primitives' intervals through them bounds the field. A union whose distance is at least k above the solid's everywhere in the ball leaves the smooth minimum exactly equal to the solid (its blend term is exactly 0), and likewise a subtract or intersect that cannot reach the smooth maximum, so dropping them gives the same float64 value as the whole fold at every point of the ball.
//
// A kept tube also keeps only its sub-segments that can be nearest in the ball (primDistanceInterval), which gives it exactly its whole distance there.
func (f *SculptField) Bound(x, y, z, r float64, keep *scenesculpt.SculptKeep) (lo, hi float64) {

	return f.boundBands(x, y, z, r, keep, keepBands{})
}

// colorBound is bound keeping, besides the primitives that can change the field in the ball, every painting primitive whose operand comes within its colour band of the solid's there, so blendOf's colour weights over the kept primitives equal Blend's exactly at every point of the ball: a dropped primitive's operand loses by at least the wider of its k and its colorBlend, so its blend term and its share of the colour are both exactly 0.
func (f *SculptField) ColorBound(x, y, z, r float64, keep *scenesculpt.SculptKeep) (lo, hi float64) {
	return f.boundBands(x, y, z, r, keep, keepBands{color: true, paints: true})
}

// ColorBoundIn is ColorBound for blendOf's colour weights with a minK of minK.
func (f *SculptField) ColorBoundIn(x, y, z, r, minK float64, keep *scenesculpt.SculptKeep) (lo, hi float64) {
	return f.boundBands(x, y, z, r, keep, keepBands{color: true, paints: true, wide: minK})
}

// keepBands is what boundBands keeps besides the primitives that can change the field: with color those within their colour band of it, with paints the paint primitives that colour or weigh the surface there, and with wide over 0 every operand and paint within that many metres.
type keepBands struct {
	color, paints bool
	wide          float64
}

// drop is how far an operand blended over k, and over the colour band cb when painted, must lose for dropping it to change nothing keepBands keeps.
func (b keepBands) drop(k, cb float64, painted bool) float64 {
	return max(scenesculpt.DropBand(k, cb, b.color && painted), scenesculpt.SminTerm(b.wide))
}

// boundBands is bound, widening the band a primitive must lose by to be dropped to what bands asks for.
//
// A blend group is one operand of the sculpt's fold: its members' intervals fold into the group's interval, each member dropped only when it cannot change the group's field in the ball, and the whole group is dropped, with every member it kept, only when the group's field cannot change the sculpt's there.
func (f *SculptField) boundBands(x, y, z, r float64, keep *scenesculpt.SculptKeep, bands keepBands) (lo, hi float64) {
	list := &keep.Segs
	if keep.Whole {
		list = nil
	}
	keep.Ball = [4]float64{x, y, z, r}
	ox, oy, oz, or := x, y, z, r
	if f.deform != nil {
		qx, qy, qz, qr, ok := f.deform.InvBound(x, y, z, r)
		if !ok {
			for _, idx := range f.order {
				keep.Prims = append(keep.Prims, idx)
				keep.Span = append(keep.Span, [2]int32{0, 0})
			}
			return -1e9, 1e9
		}
		x, y, z, r = qx, qy, qz, qr
	}
	r += f.facingReach(-1)
	// The fold starts from the same far-away solid sdfOf starts from, which the first operand replaces exactly when it is not the first primitive, as in a separate shell's field or a main solid whose first primitives make shells.
	lo, hi = 1e9, 1e9
	// clo and chi bound the field of the group a blend shell is cut to.
	clo, chi := 1e9, 1e9
	var wall scenewall.Span
	for n := 0; n < len(f.order); {
		i := int(f.order[n])
		cp := &f.Prims[i]
		if cp.Op == "paint" {
			n++
			// A paint never changes the field, so bound drops it; colorBound keeps it wherever its operand comes within half its colour band of 0, the only places its share of the colour is not exactly 0 (paintShare).
			if !bands.paints {
				continue
			}
			start := int32(len(keep.Segs))
			plo, _ := f.primDistanceInterval(i, x, y, z, r, list)
			if h := scenesculpt.SminTerm(max(cp.Cb, bands.wide)) / 2; plo > h+scenesculpt.SculptMargin(h) {
				keep.Segs = keep.Segs[:start]
				continue
			}
			keep.Prims = append(keep.Prims, int32(i))
			keep.Span = append(keep.Span, [2]int32{start, int32(len(keep.Segs))})
			continue
		}
		if cp.Group < 0 {
			n++
			lo, hi = wall.Next(f.wallPrim(i), lo, hi)
			if i != 0 && f.tubeDrops(i, x, y, z, r, hi, bands.drop(cp.K, max(cp.Cb, f.holdPrim(i)), cp.Paints)) {
				continue
			}
			start := int32(len(keep.Segs))
			plo, phi := f.primDistanceInterval(i, x, y, z, r, list)
			if i == 0 {
				lo, hi = plo, phi
				keep.Prims = append(keep.Prims, 0)
				keep.Span = append(keep.Span, [2]int32{start, int32(len(keep.Segs))})
				continue
			}
			var drop bool
			if drop, lo, hi = scenesculpt.FoldInterval(lo, hi, plo, phi, cp.Op, cp.K, bands.drop(cp.K, max(cp.Cb, f.holdPrim(i)), cp.Paints)); !wall.Joins(lo, plo, phi, cp.Op) && drop {
				keep.Segs = keep.Segs[:start]
				continue
			}
			keep.Prims = append(keep.Prims, int32(i))
			keep.Span = append(keep.Span, [2]int32{start, int32(len(keep.Segs))})
			continue
		}
		g := &f.Groups[cp.Group]
		n += len(g.Members)
		prims, segs := len(keep.Prims), len(keep.Segs)
		gx, gy, gz, gr := x, y, z, r
		groupOK := true
		if g.Deform != nil {
			gx, gy, gz, gr, groupOK = g.Deform.InvBound(x, y, z, r)
			gr += f.facingReach(int(cp.Group))
		}
		var glo, ghi float64
		var gwall scenewall.Span
		if !groupOK {
			for _, m := range g.Members {
				keep.Prims = append(keep.Prims, m)
				keep.Span = append(keep.Span, [2]int32{0, 0})
			}
			glo, ghi = -1e9, 1e9
		} else {
			for mi, m := range g.Members {
				mcp := &f.Prims[m]
				if mi != 0 {
					glo, ghi = gwall.Next(f.wallPrim(int(m)), glo, ghi)
				}
				if mi != 0 && f.tubeDrops(int(m), gx, gy, gz, gr, ghi, bands.drop(mcp.K, max(mcp.Cb, f.holdPrim(int(m))), mcp.Paints || mcp.Op == "union")) {
					continue
				}
				start := int32(len(keep.Segs))
				plo, phi := f.primDistanceInterval(int(m), gx, gy, gz, gr, list)
				if mi == 0 {
					glo, ghi = plo, phi
				} else {
					var drop bool
					if drop, glo, ghi = scenesculpt.FoldInterval(glo, ghi, plo, phi, mcp.Op, mcp.K, bands.drop(mcp.K, max(mcp.Cb, f.holdPrim(int(m))), mcp.Paints || mcp.Op == "union")); !gwall.Joins(glo, plo, phi, mcp.Op) && drop {
						keep.Segs = keep.Segs[:start]
						continue
					}
				}
				keep.Prims = append(keep.Prims, m)
				keep.Span = append(keep.Span, [2]int32{start, int32(len(keep.Segs))})
			}
			glo, ghi = gwall.Next(scenewall.Run{}, glo, ghi)
			if a := f.groupDetailReach(g, gx, gy, gz, gr); a > 0 {
				glo, ghi = glo-a, ghi+a
			}
			if g.Deform != nil {
				glo *= g.Deform.Scale
				ghi *= g.Deform.Scale
			}
		}
		clip := int(cp.Group) == f.Clip-1
		if clip {
			clo, chi = glo, ghi
		}
		if g.Members[0] == 0 {
			lo, hi = glo, ghi
			continue
		}
		lo, hi = wall.Next(f.wallGroup(int(cp.Group)), lo, hi)
		var drop bool
		// A blend shell keeps its own group wherever the group cannot change the fold, since the cut still reads its field.
		if drop, lo, hi = scenesculpt.FoldInterval(lo, hi, glo, ghi, g.Op, g.K, bands.drop(g.K, max(g.Cb, f.holdGroup(int(f.Prims[g.Members[0]].Group))), g.Paints)); !wall.Joins(lo, glo, ghi, g.Op) && drop && !clip {
			keep.Prims, keep.Span, keep.Segs = keep.Prims[:prims], keep.Span[:prims], keep.Segs[:segs]
		}
	}
	lo, hi = wall.Next(scenewall.Run{}, lo, hi)
	if a := f.docDetailReach(x, y, z, r); a > 0 {
		lo, hi = lo-a, hi+a
	}
	if f.deform != nil {
		lo *= f.deform.Scale
		hi *= f.deform.Scale
		clo *= f.deform.Scale
		chi *= f.deform.Scale
	}
	if f.Clip == 0 {
		return lo, hi
	}
	bd := f.clipBox(ox, oy, oz)
	return f.clipTo(lo, clo, bd-or), f.clipTo(hi, chi, bd+or)
}

// sdfOf is SDF folding only the primitives keep lists, and of each tube only the sub-segments it lists, which bound returns for a region; inside that region it equals SDF exactly. A nil keep folds every primitive.
func (f *SculptField) SdfOf(keep *scenesculpt.SculptKeep, x, y, z float64) float64 {
	ox, oy, oz := x, y, z
	if f.deform != nil {
		x, y, z = f.deform.Inv(x, y, z)
	}
	d, gd := 1e9, 0.0
	// cd is the field of the group a blend shell is cut to (clipTo); every keep the bounds give keeps that group.
	cd := 1e9
	// wall and gwall are the cuts whose walls are held, in the sculpt's fold and in the group's.
	var wall, gwall scenewall.Cuts
	n := f.foldLen(keep)
	for kn := range n {
		i, segs := f.foldItem(keep, kn)
		cp := &f.Prims[i]
		if cp.Op == "paint" {
			// A paint primitive colours the surface and never moves it.
			continue
		}
		px, py, pz := x, y, z
		if cp.Group >= 0 {
			if gdef := f.Groups[cp.Group].Deform; gdef != nil {
				px, py, pz = gdef.Inv(x, y, z)
			}
		}
		// Most primitives lose to the solid so far by more than their detail can make up, and the detail's noise costs far more than the shape.
		lose := math.Inf(1)
		if f.HoldsWalls() {
			if cp.Group < 0 {
				d = nextCut(&wall, f.wallPrim(i), kn, d)
			} else if int32(i) == f.Groups[cp.Group].Members[0] {
				gwall.ID = 0
			} else {
				gd = nextCut(&gwall, f.wallPrim(i), kn, gd)
			}
		}
		if cp.Group < 0 && i > 0 && wall.ID == 0 {
			lose = losesAbove(d, cp.Op, cp.K)
		} else if cp.Group >= 0 && int32(i) != f.Groups[cp.Group].Members[0] && gwall.ID == 0 {
			lose = losesAbove(gd, cp.Op, cp.K)
		}
		dp, _ := f.primDistanceSegs(i, segs, lose, px, py, pz, false)
		if cp.Group >= 0 {
			g := &f.Groups[cp.Group]
			if int32(i) == g.Members[0] {
				gd = dp
			} else {
				gd = scenesculpt.SculptCombine(gd, dp, cp.Op, f.joinK(cp, gd, px, py, pz))
				if gwall.ID != 0 {
					f.joinCut(keep, &gwall, kn, kn+1, true, dp, cp.Op, [3]float64{px, py, pz})
				}
			}
			if !f.groupEnds(keep, kn) {
				continue
			}
			if f.HoldsWalls() {
				gd = nextCut(&gwall, scenewall.Run{}, 0, gd)
				if g.Members[0] != 0 {
					d = nextCut(&wall, f.wallGroup(int(cp.Group)), f.groupStarts(keep, kn), d)
				}
			}
			if wall.ID != 0 || g.Members[0] == 0 || g.Deform != nil || int(cp.Group) == f.Clip-1 || !f.detailLoses(g.Detail, gd, losesAbove(d, g.Op, g.K)) {
				gd = f.groupDetail(g, gd, px, py, pz)
			}
			if g.Deform != nil {
				gd *= g.Deform.Scale
			}
			if int(cp.Group) == f.Clip-1 {
				cd = gd
			}
			if g.Members[0] == 0 {
				d = gd
			} else {
				d = scenesculpt.SculptCombine(d, gd, g.Op, g.K)
				if wall.ID != 0 {
					f.joinCut(keep, &wall, f.groupStarts(keep, kn), kn+1, false, gd, g.Op, [3]float64{x, y, z})
				}
			}
			continue
		}
		if i == 0 {
			d = dp
			continue
		}
		d = scenesculpt.SculptCombine(d, dp, cp.Op, f.joinK(cp, d, x, y, z))
		if wall.ID != 0 {
			f.joinCut(keep, &wall, kn, kn+1, false, dp, cp.Op, [3]float64{x, y, z})
		}
	}
	d = nextCut(&wall, scenewall.Run{}, 0, d)
	d = f.docDetail(d, x, y, z)
	if f.deform != nil {
		d *= f.deform.Scale
		cd *= f.deform.Scale
	}
	if f.Clip == 0 {
		return d
	}
	return f.clipTo(d, cd, f.clipBox(ox, oy, oz))
}

// clipTo is the field d of a blend shell cut, by a hard intersection, to where the field gd of its group is within the group's k and inside its grid by the box distance bd (clipBox). Where gd reaches k the fused fold's fillet with the main solid has ended, so the cut meets the main solid's surface tangentially and is hidden inside it everywhere else; the box keeps the shell closed where a distance estimate, such as a thin ellipsoid's, stays within k further out than the grid reaches, which happens only inside the main solid or under the fillet's last fraction of k. Any other field is d itself.
func (f *SculptField) clipTo(d, gd, bd float64) float64 {
	if f.Clip == 0 {
		return d
	}
	g := &f.Groups[f.Clip-1]
	if g.Hand != nil {
		// A hand lies bare on its arm, where a rim that only touches it would show as a broken line: its last third dips under the arm's surface.
		if t := min(3*gd/g.K-2, 1); t > 0 {
			d += float64(handDip*g.K) * float64(t*t)
		}
	}
	return math.Max(d, math.Max(gd-g.K, bd))
}

// handDip is how deep the rim of a hand's fillet lies inside the arm, as a fraction of the fillet.
const handDip = .05

// clipBox is the box distance from (x, y, z) to the grid shrunk by 1.5 voxels: negative inside, and at least 1.5 voxels on every corner of the grid's faces, so no surface of a blend shell reaches them. A reflected shell's box is the grid's on the grid's side of the mirror plane and its mirror image on the other. It changes by at most 1 per metre.
func (f *SculptField) clipBox(x, y, z float64) float64 {
	p := [3]float64{x, y, z}
	n := [3]int{f.Nx, f.Ny, f.Nz}
	m := 1.5 * f.InternalVoxel
	if c := f.clipAx - 1; c >= 0 && (p[c] < 0) != (f.MinB[c] < 0) {
		p[c] = -p[c]
	}
	d := math.Inf(-1)
	for c := range 3 {
		d = max(d, f.GridCoord(c, 0)+m-p[c], p[c]-f.GridCoord(c, n[c])+m)
	}
	return d
}

// sculptGrid holds the corner samples of the bricks Polygonize needs, a page of 8x8x8 corners per brick, and the bricks whose cells it extracts. A brick's page holds the corners at its own lower indices, so a cell at a brick's upper faces reads corners from the pages of the bricks above it.
type SculptGrid struct {
	f          *SculptField
	nx, ny, nz int
	// pbx, pby, pbz count the bricks along each axis that hold corners (corner indices 0..n), cbx, cby, cbz the ones that hold cells (0..n-1).
	pbx, pby, pbz int
	cbx, cby, cbz int
	// page is each brick's page number, -1 when none of its corners are sampled. vals holds each page's corner values, keeps the primitives its brick's bound keeps, and level how much of it is sampled: pageFaces for the corners on its three lower faces, which are all the cells of the bricks below it read, or pageFull.
	Page  []int32 `json:"-" yaml:"-" xml:"-"`
	vals  []*[scenesculpt.SculptBrickCells]float64
	keeps []*scenesculpt.SculptKeep
	Level []uint8 `json:"-" yaml:"-" xml:"-"`
	// slot is each cell brick's number among the active bricks, the ones whose bound does not exclude the surface, or -1; actives lists them in the order they became active. live marks, in a bitset per row of bricks along x, the active bricks with corners of both signs, the only ones with cells that change sign.
	Slot    []int32 `json:"-" yaml:"-" xml:"-"`
	Actives []int32
	live    []uint64
	words   int
}

func (g *SculptGrid) Brick(bx, by, bz int) int { return (bz*g.pby+by)*g.pbx + bx }

// brickCentre is the sculpt-space centre of brick (bx, by, bz) and the radius of the ball its interval bound covers.
func (g *SculptGrid) brickCentre(bx, by, bz int) (x, y, z, r float64) {
	c := func(axis, b int) float64 {
		i := float64(b*scenesculpt.SculptBrick) + scenesculpt.SculptBrick/2
		if axis == g.f.MirAx {
			return (i - float64(g.f.Half)) * g.f.InternalVoxel
		}
		return g.f.MinB[axis] + i*g.f.InternalVoxel
	}
	return c(0, bx), c(1, by), c(2, bz), (scenesculpt.SculptBrickReach*math.Sqrt(3) + 0.01) * g.f.InternalVoxel
}

// at is the sample at corner (x, y, z), which must be sampled.
func (g *SculptGrid) At(x, y, z int) *float64 {
	p := g.Page[g.Brick(x>>scenesculpt.SculptBrickShift, y>>scenesculpt.SculptBrickShift, z>>scenesculpt.SculptBrickShift)]
	return &g.vals[p][((z&scenesculpt.SculptBrickMask)*scenesculpt.SculptBrick+(y&scenesculpt.SculptBrickMask))*scenesculpt.SculptBrick+(x&scenesculpt.SculptBrickMask)]
}

// cellSlot is the active slot of the brick holding cell (x, y, z) and the cell's index within it.
func (g *SculptGrid) cellSlot(x, y, z int) (int32, int) {
	b := g.Brick(x>>scenesculpt.SculptBrickShift, y>>scenesculpt.SculptBrickShift, z>>scenesculpt.SculptBrickShift)
	return g.Slot[b], ((z&scenesculpt.SculptBrickMask)*scenesculpt.SculptBrick+(y&scenesculpt.SculptBrickMask))*scenesculpt.SculptBrick + (x & scenesculpt.SculptBrickMask)
}

func NewSculptGridCtx(ctx context.Context, f *SculptField) (*SculptGrid, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g := &SculptGrid{f: f, nx: f.Nx, ny: f.Ny, nz: f.Nz}
	g.pbx, g.pby, g.pbz = f.Nx>>scenesculpt.SculptBrickShift+1, f.Ny>>scenesculpt.SculptBrickShift+1, f.Nz>>scenesculpt.SculptBrickShift+1
	g.cbx, g.cby, g.cbz = (f.Nx+scenesculpt.SculptBrickMask)>>scenesculpt.SculptBrickShift, (f.Ny+scenesculpt.SculptBrickMask)>>scenesculpt.SculptBrickShift, (f.Nz+scenesculpt.SculptBrickMask)>>scenesculpt.SculptBrickShift
	nb := g.pbx * g.pby * g.pbz
	g.Page = make([]int32, nb)
	g.Slot = make([]int32, nb)
	for i := range g.Page {
		g.Page[i], g.Slot[i] = -1, -1
	}
	g.words = (g.cbx + 63) / 64
	g.live = make([]uint64, g.cby*g.cbz*g.words)

	// A cell brick is active when its bound does not exclude 0: every cell with corners of both signs lies in one.
	crosses := make([]bool, g.cbx*g.cby*g.cbz)
	if err := scenesculpt.ParallelCtx(ctx, g.cbz, func(bz int) {
		var keep scenesculpt.SculptKeep
		for by := range g.cby {
			if ctx.Err() != nil {
				return
			}
			for bx := range g.cbx {
				x, y, z, r := g.brickCentre(bx, by, bz)
				keep.Reset()
				lo, hi := f.Bound(x, y, z, r, &keep)
				crosses[(bz*g.cby+by)*g.cbx+bx] = lo <= scenesculpt.SculptMargin(lo) && hi >= -scenesculpt.SculptMargin(hi)
			}
		}
	}); err != nil {
		return nil, err
	}
	var reqs []scenesculpt.PageRequest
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
	mixed := make([]bool, len(g.Actives))
	if err := scenesculpt.ParallelCtx(ctx, len(g.Actives), func(s int) {
		b := int(g.Actives[s])
		x0, y0, z0 := b%g.pbx*scenesculpt.SculptBrick, b/g.pbx%g.pby*scenesculpt.SculptBrick, b/(g.pbx*g.pby)*scenesculpt.SculptBrick
		neg, pos := false, false
		for z := z0; z <= min(z0+scenesculpt.SculptBrick, g.nz); z++ {
			for y := y0; y <= min(y0+scenesculpt.SculptBrick, g.ny); y++ {
				for x := x0; x <= min(x0+scenesculpt.SculptBrick, g.nx); x++ {
					if *g.At(x, y, z) < 0 {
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
	for s, b := range g.Actives {
		if mixed[s] {
			g.setLive(int(b))
		}
	}
	return g, nil
}

// isLive reports whether cell brick b is live.
func (g *SculptGrid) IsLive(b int) bool {
	bx, by, bz := b%g.pbx, b/g.pbx%g.pby, b/(g.pbx*g.pby)
	return g.live[(bz*g.cby+by)*g.words+bx/64]&(1<<(bx%64)) != 0
}

// setLive marks cell brick b live.
func (g *SculptGrid) setLive(b int) {
	bx, by, bz := b%g.pbx, b/g.pbx%g.pby, b/(g.pbx*g.pby)
	g.live[(bz*g.cby+by)*g.words+bx/64] |= 1 << (bx % 64)
}

// markActive makes cell brick (bx, by, bz) active and requests the corners its cells read that are not sampled yet: its own page whole, and the lower faces of the pages above it.
func (g *SculptGrid) markActive(bx, by, bz int, reqs *[]scenesculpt.PageRequest) {
	b := g.Brick(bx, by, bz)
	if g.Slot[b] >= 0 {
		return
	}
	g.Slot[b] = int32(len(g.Actives))
	g.Actives = append(g.Actives, int32(b))
	for dz := range 2 {
		for dy := range 2 {
			for dx := range 2 {
				// The last brick along an axis may hold its cells' upper corners itself, with no page above it.
				if bx+dx >= g.pbx || by+dy >= g.pby || bz+dz >= g.pbz {
					continue
				}
				pb := g.Brick(bx+dx, by+dy, bz+dz)
				want := uint8(scenesculpt.PageFaces)
				if dx == 0 && dy == 0 && dz == 0 {
					want = scenesculpt.PageFull
				}
				p := g.Page[pb]
				if p < 0 {
					p = int32(len(g.vals))
					g.Page[pb] = p
					g.vals = append(g.vals, new([scenesculpt.SculptBrickCells]float64))
					g.keeps = append(g.keeps, nil)
					g.Level = append(g.Level, 0)
				}
				if g.Level[p] < want {
					*reqs = append(*reqs, scenesculpt.PageRequest{Brick: pb, From: g.Level[p], To: want})
					g.Level[p] = want
				}
			}
		}
	}
}

// samplePages evaluates the requested corners, each page with the primitives its brick's bound keeps.
func (g *SculptGrid) samplePages(reqs []scenesculpt.PageRequest) {
	_ = g.samplePagesCtx(context.Background(), reqs)
}

func (g *SculptGrid) samplePagesCtx(ctx context.Context, reqs []scenesculpt.PageRequest) error {
	// A page first asked for its faces and then raised to full in one batch is sampled once, by one worker.
	seen := make(map[int]int, len(reqs))
	uniq := reqs[:0:0]
	for _, r := range reqs {
		if i, ok := seen[r.Brick]; ok {
			uniq[i].From, uniq[i].To = min(uniq[i].From, r.From), max(uniq[i].To, r.To)
			continue
		}
		seen[r.Brick] = len(uniq)
		uniq = append(uniq, r)
	}
	// keepOf is the keep of request n's page, computed when first needed; each request's page is its own.
	keepOf := func(n int) *scenesculpt.SculptKeep {
		b := uniq[n].Brick
		p := g.Page[b]
		if g.keeps[p] == nil {
			x, y, z, r := g.brickCentre(b%g.pbx, (b/g.pbx)%g.pby, b/(g.pbx*g.pby))
			keep := &scenesculpt.SculptKeep{}
			g.f.Bound(x, y, z, r, keep)
			g.keeps[p] = keep
		}
		return g.keeps[p]
	}
	if g.f.sampler != nil {
		cpu, err := g.samplePagesGPU(ctx, uniq, keepOf)
		if err != nil {
			return err
		}
		uniq = cpu
	}
	return scenesculpt.ParallelCtx(ctx, len(uniq), func(n int) {
		b, from, to := uniq[n].Brick, uniq[n].From, uniq[n].To
		bx, by, bz := b%g.pbx, (b/g.pbx)%g.pby, b/(g.pbx*g.pby)
		p := g.Page[b]
		keep := keepOf(n)
		vals := g.vals[p]
		for lz := range min(scenesculpt.SculptBrick, g.nz+1-bz*scenesculpt.SculptBrick) {
			if ctx.Err() != nil {
				return
			}
			wz := g.f.GridCoord(2, bz*scenesculpt.SculptBrick+lz)
			for ly := range min(scenesculpt.SculptBrick, g.ny+1-by*scenesculpt.SculptBrick) {
				wy := g.f.GridCoord(1, by*scenesculpt.SculptBrick+ly)
				for lx := range min(scenesculpt.SculptBrick, g.nx+1-bx*scenesculpt.SculptBrick) {
					onFace := lx == 0 || ly == 0 || lz == 0
					if (to == scenesculpt.PageFaces && !onFace) || (from == scenesculpt.PageFaces && onFace) {
						continue
					}
					vals[(lz*scenesculpt.SculptBrick+ly)*scenesculpt.SculptBrick+lx] = g.f.SdfOf(keep, g.f.GridCoord(0, bx*scenesculpt.SculptBrick+lx), wy, wz)
				}
			}
		}
	})
}

// activateAround makes active and live the bricks of the up to eight cells around corner (x, y, z), whose sign a checkerboard fix just changed, sampling the corners they need.
func (g *SculptGrid) activateAround(x, y, z int) {
	var reqs []scenesculpt.PageRequest
	for cz := z - 1; cz <= z; cz++ {
		for cy := y - 1; cy <= y; cy++ {
			for cx := x - 1; cx <= x; cx++ {
				if cx >= 0 && cy >= 0 && cz >= 0 && cx < g.nx && cy < g.ny && cz < g.nz {
					g.markActive(cx>>scenesculpt.SculptBrickShift, cy>>scenesculpt.SculptBrickShift, cz>>scenesculpt.SculptBrickShift, &reqs)
				}
			}
		}
	}
	g.samplePages(reqs)
	for cz := z - 1; cz <= z; cz++ {
		for cy := y - 1; cy <= y; cy++ {
			for cx := x - 1; cx <= x; cx++ {
				if cx >= 0 && cy >= 0 && cz >= 0 && cx < g.nx && cy < g.ny && cz < g.nz {
					g.setLive(g.Brick(cx>>scenesculpt.SculptBrickShift, cy>>scenesculpt.SculptBrickShift, cz>>scenesculpt.SculptBrickShift))
				}
			}
		}
	}
}

// eachLiveCell calls fn for every cell of the live bricks in row (y, z), in increasing x, reading the row's bitset afresh after each brick so a brick fn makes live further along the row is visited too.
func (g *SculptGrid) eachLiveCell(y, z int, fn func(x int)) {
	row := ((z>>scenesculpt.SculptBrickShift)*g.cby + (y >> scenesculpt.SculptBrickShift)) * g.words
	for bx := g.nextLive(row, 0); bx >= 0; bx = g.nextLive(row, bx+1) {
		for x := bx * scenesculpt.SculptBrick; x < min(bx*scenesculpt.SculptBrick+scenesculpt.SculptBrick, g.nx); x++ {
			fn(x)
		}
	}
}

// nextLive is the first live brick at or after bx in the row whose bitset starts at word row, or -1.
func (g *SculptGrid) nextLive(row, bx int) int {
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
func (g *SculptGrid) SampledTriangles() int {
	n, _ := g.sampledTrianglesCtx(context.Background())
	return n
}

func (g *SculptGrid) sampledTrianglesCtx(ctx context.Context) (int, error) {
	counts := make([]int, len(g.Actives))
	if err := scenesculpt.ParallelCtx(ctx, len(g.Actives), func(s int) {
		b := int(g.Actives[s])
		if !g.IsLive(b) {
			return
		}
		x0, y0, z0 := b%g.pbx*scenesculpt.SculptBrick, b/g.pbx%g.pby*scenesculpt.SculptBrick, b/(g.pbx*g.pby)*scenesculpt.SculptBrick
		n := 0
		for z := z0; z < min(z0+scenesculpt.SculptBrick, g.nz); z++ {
			for y := y0; y < min(y0+scenesculpt.SculptBrick, g.ny); y++ {
				for x := x0; x < min(x0+scenesculpt.SculptBrick, g.nx); x++ {
					neg := *g.At(x, y, z) < 0
					for _, v := range [3]float64{*g.At(x+1, y, z), *g.At(x, y+1, z), *g.At(x, y, z+1)} {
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
func (f *SculptField) boundIn(parent *scenesculpt.SculptKeep, x, y, z, r float64, keep *scenesculpt.SculptKeep) (lo, hi float64) {
	keep.Reset()
	keep.Ball = [4]float64{x, y, z, r}
	ox, oy, oz, or := x, y, z, r
	if f.deform != nil {
		qx, qy, qz, qr, ok := f.deform.InvBound(x, y, z, r)
		if !ok {
			for kn := range len(parent.Prims) {
				start := int32(len(keep.Segs))
				if segs := parent.TubeSegs(kn); len(segs) > 0 {
					keep.Segs = append(keep.Segs, segs...)
				}
				keep.Prims = append(keep.Prims, parent.Prims[kn])
				keep.Span = append(keep.Span, [2]int32{start, int32(len(keep.Segs))})
			}
			return -1e9, 1e9
		}
		x, y, z, r = qx, qy, qz, qr
	}
	r += f.facingReach(-1)
	lo, hi = 1e9, 1e9
	clo, chi := 1e9, 1e9
	var wall scenewall.Span
	n := len(parent.Prims)
	for kn := 0; kn < n; {
		i := int(parent.Prims[kn])
		cp := &f.Prims[i]
		if cp.Group < 0 {
			start := int32(len(keep.Segs))
			plo, phi := f.primIntervalIn(i, parent.TubeSegs(kn), x, y, z, r, &keep.Segs, &keep.Los)
			kn++
			lo, hi = wall.Next(f.wallPrim(i), lo, hi)
			if i == 0 {
				lo, hi = plo, phi
				keep.Prims = append(keep.Prims, 0)
				keep.Span = append(keep.Span, [2]int32{start, int32(len(keep.Segs))})
				continue
			}
			var drop bool
			if drop, lo, hi = scenesculpt.FoldInterval(lo, hi, plo, phi, cp.Op, cp.K, scenesculpt.SminTerm(cp.K)); !wall.Joins(lo, plo, phi, cp.Op) && drop {
				keep.Segs = keep.Segs[:start]
				continue
			}
			keep.Prims = append(keep.Prims, int32(i))
			keep.Span = append(keep.Span, [2]int32{start, int32(len(keep.Segs))})
			continue
		}
		g := &f.Groups[cp.Group]
		prims, segs := len(keep.Prims), len(keep.Segs)
		gx, gy, gz, gr := x, y, z, r
		groupOK := true
		if g.Deform != nil {
			gx, gy, gz, gr, groupOK = g.Deform.InvBound(x, y, z, r)
			gr += f.facingReach(int(cp.Group))
		}
		var glo, ghi float64
		var gwall scenewall.Span
		if !groupOK {
			for kn < n && f.Prims[parent.Prims[kn]].Group == cp.Group {
				start := int32(len(keep.Segs))
				if ts := parent.TubeSegs(kn); len(ts) > 0 {
					keep.Segs = append(keep.Segs, ts...)
				}
				keep.Prims = append(keep.Prims, parent.Prims[kn])
				keep.Span = append(keep.Span, [2]int32{start, int32(len(keep.Segs))})
				kn++
			}
			glo, ghi = -1e9, 1e9
		} else {
			// The group's kept members follow one another in parent, its first member always among them.
			for first := true; kn < n && f.Prims[parent.Prims[kn]].Group == cp.Group; first = false {
				m := parent.Prims[kn]
				mcp := &f.Prims[m]
				start := int32(len(keep.Segs))
				plo, phi := f.primIntervalIn(int(m), parent.TubeSegs(kn), gx, gy, gz, gr, &keep.Segs, &keep.Los)
				kn++
				if first {
					glo, ghi = plo, phi
				} else {
					glo, ghi = gwall.Next(f.wallPrim(int(m)), glo, ghi)
					var drop bool
					if drop, glo, ghi = scenesculpt.FoldInterval(glo, ghi, plo, phi, mcp.Op, mcp.K, scenesculpt.SminTerm(mcp.K)); !gwall.Joins(glo, plo, phi, mcp.Op) && drop {
						keep.Segs = keep.Segs[:start]
						continue
					}
				}
				keep.Prims = append(keep.Prims, m)
				keep.Span = append(keep.Span, [2]int32{start, int32(len(keep.Segs))})
			}
			glo, ghi = gwall.Next(scenewall.Run{}, glo, ghi)
			if a := f.groupDetailReach(g, gx, gy, gz, gr); a > 0 {
				glo, ghi = glo-a, ghi+a
			}
			if g.Deform != nil {
				glo *= g.Deform.Scale
				ghi *= g.Deform.Scale
			}
		}
		clip := int(cp.Group) == f.Clip-1
		if clip {
			clo, chi = glo, ghi
		}
		if g.Members[0] == 0 {
			lo, hi = glo, ghi
			continue
		}
		lo, hi = wall.Next(f.wallGroup(int(cp.Group)), lo, hi)
		var drop bool
		if drop, lo, hi = scenesculpt.FoldInterval(lo, hi, glo, ghi, g.Op, g.K, scenesculpt.SminTerm(g.K)); !wall.Joins(lo, glo, ghi, g.Op) && drop && !clip {
			keep.Prims, keep.Span, keep.Segs = keep.Prims[:prims], keep.Span[:prims], keep.Segs[:segs]
		}
	}
	lo, hi = wall.Next(scenewall.Run{}, lo, hi)
	if a := f.docDetailReach(x, y, z, r); a > 0 {
		lo, hi = lo-a, hi+a
	}
	if f.deform != nil {
		lo *= f.deform.Scale
		hi *= f.deform.Scale
		clo *= f.deform.Scale
		chi *= f.deform.Scale
	}
	if f.Clip == 0 {
		return lo, hi
	}
	bd := f.clipBox(ox, oy, oz)
	return f.clipTo(lo, clo, bd-or), f.clipTo(hi, chi, bd+or)
}

// primIntervalIn is primDistanceInterval over the ball of radius r about (x, y, z), a tube's taken over only the sub-segments within lists, of which it appends to segs those that can be the nearest in the ball; los is scratch space for their lower bounds. Every other shape ignores within.
func (f *SculptField) primIntervalIn(i int, within []int32, x, y, z, r float64, segs *[]int32, los *[]float64) (lo, hi float64) {
	cp := &f.Prims[i]
	if cp.Tube == nil {
		return f.primDistanceInterval(i, x, y, z, r, nil)
	}
	cs := [2][3]float64{{x, y, z}, {x, y, z}}
	centres := cs[:1]
	if cp.MirrorAxis != "" {
		ax := scenesculpt.AxisIdx(cp.MirrorAxis)
		cs[1][ax] = -cs[1][ax]
		centres = cs[:2]
	}
	lo, hi = math.Inf(1), math.Inf(1)
	*los = (*los)[:0]
	for _, j := range within {
		jlo, jhi := cp.Tube.SegInterval(j, centres, r)
		lo, hi = min(lo, jlo), min(hi, jhi)
		*los = append(*los, jlo)
	}
	for k, j := range within {
		if jlo := (*los)[k]; jlo-scenesculpt.SculptMargin(jlo) <= hi+scenesculpt.SculptMargin(hi) {
			*segs = append(*segs, j)
		}
	}
	a := f.detailReach(cp, x, y, z, cs[1][0], cs[1][1], cs[1][2], r)
	return lo - a - scenesculpt.SculptMargin(lo), hi + a + scenesculpt.SculptMargin(hi)
}
