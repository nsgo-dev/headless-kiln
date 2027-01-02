package sceneclothedit2

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenewall"
)

// prepareDraft coarsens each surface of f (main solid and separate shells) for
// draft extraction and thickens sub-voxel additive primitives on coarsened
// surfaces so thin parts stay solid and connected.
func (f *SculptField) prepareDraft(docMirror string, mainMinB, mainMaxB [3]float64, mainMaxK float64) {
	f.Draft = true
	f.Sharp = nil

	// Track each surface's original authored voxel before coarsening so we only
	// thicken primitives whose surface actually became coarser than authored.
	mainFullVoxel := f.InternalVoxel
	if !f.NoMain {
		draftRes := f.pickDraftRes(func(i int32) bool {
			return f.primShell == nil || f.primShell[i] == 0
		})
		if draftRes < f.Res {
			// Reserve one draft voxel of extra inflation so thickening up to
			// sculptDraftMinRadiusVoxels*voxel never approaches the grid border.
			_, estVoxel := scenesculpt.SculptPadVoxel(f.span, f.inflation, draftRes)
			f.Res = draftRes
			f.setGrid(scenesculpt.SizeSculptGrid(mainMinB, mainMaxB, math.Max(mainMaxK, estVoxel), draftRes, f.MirAx))
		}
	}

	shellFullVoxels := make([]float64, len(f.Shells))
	for k := range f.Shells {
		sh := &f.Shells[k]
		sf := sh.Field
		sf.Draft = true
		sf.Sharp = nil
		shellFullVoxels[k] = sf.InternalVoxel

		tag := int32(k + 1)
		in := func(i int32) bool {
			return f.primShell != nil && f.primShell[i] == tag || slices.Contains(sh.members, i)
		}
		draftRes := sf.pickDraftRes(in)
		if draftRes >= sf.Res {
			continue
		}
		_, estVoxel := scenesculpt.SculptPadVoxel(sf.span, sf.inflation, draftRes)
		maxK := 0.0
		for i := range f.Prims {
			if in(int32(i)) {
				maxK = math.Max(maxK, f.Prims[i].K)
			}
		}
		padK := math.Max(maxK, estVoxel)
		sf.Res = draftRes
		if sh.Mirror >= 0 {
			lo, hi := scenesculpt.ShellBounds(f.Prims, f.Groups, f.Detail, in, false)
			d := scenesculpt.SizeSculptGrid(lo, hi, padK, draftRes, -1)
			top := d.MinB[sh.Mirror] + float64([3]int{d.Nx, d.Ny, d.Nz}[sh.Mirror])*d.Voxel
			if d.MinB[sh.Mirror] > 0 || top < 0 {
				sf.setGrid(d)
				continue
			}
			// Wider draft padding crossed the mirror plane; sample both sides symmetrically.
			lo, hi = scenesculpt.ShellBounds(f.Prims, f.Groups, f.Detail, in, true)
			sf.MirAx = sh.Mirror
			sh.Mirror, sf.clipAx = -1, 0
			sf.setGrid(scenesculpt.SizeSculptGrid(lo, hi, padK, draftRes, sf.MirAx))
			continue
		}
		lo, hi := scenesculpt.ShellBounds(f.Prims, f.Groups, f.Detail, in, sf.MirAx >= 0)
		sf.setGrid(scenesculpt.SizeSculptGrid(lo, hi, padK, draftRes, sf.MirAx))
	}

	// Lift additive primitives thinner than sculptDraftMinRadiusVoxels*voxel on
	// every coarsened surface.
	for i := range f.Prims {
		cp := &f.Prims[i]
		if cp.Op != "union" {
			continue
		}
		if cp.Group >= 0 && f.Groups[cp.Group].Op != "union" {
			continue
		}
		sf := f
		fullVoxel := mainFullVoxel
		if f.primShell != nil && f.primShell[i] > 0 {
			si := f.primShell[i] - 1
			sf = f.Shells[si].Field
			fullVoxel = shellFullVoxels[si]
		}
		if sf.InternalVoxel <= fullVoxel {
			continue
		}
		minR := scenesculpt.SculptDraftMinRadiusVoxels * sf.InternalVoxel
		scenesculpt.ThickenDraftPrim(cp, minR)
	}
	for i := range f.Prims {
		if in := f.Prims[i].Inlay(); in != nil {
			// An ornament lies on its wearer as the draft thickened it.
			f.Prims[i].Lay = in.On(f.Prims)
		}
	}

	// Share the thickened primitive slice with every shell (already aliased, keep
	// shell pointers consistent with any field copies).
	for k := range f.Shells {
		f.Shells[k].Field.Prims = f.Prims
	}
}

// pickDraftRes chooses a draft resolution for sf from the thinnest non-paint
// primitive include accepts, targeting sculptDraftTargetVoxels across it and
// clamping to [min(sf.res, minRes), min(sf.res, sculptDraftMaxRes)]. Surfaces
// with subtract or intersect cuts also keep at least half their authored
// resolution (up to sculptDraftMaxRes) because cuts can carve thin walls out of
// thick additive primitives.
func (sf *SculptField) pickDraftRes(include func(int32) bool) int {
	hi := min(sf.Res, scenesculpt.SculptDraftMaxRes)
	hasCut := false
	minThick := math.Inf(1)
	for i := range sf.Prims {
		if !include(int32(i)) {
			continue
		}
		cp := &sf.Prims[i]
		if cp.Op == "paint" {
			continue
		}
		if cp.Op != "union" || (cp.Group >= 0 && sf.Groups[cp.Group].Op != "union") {
			hasCut = true
		}
		if t := scenesculpt.PrimThickness(cp); t > 0 && t < minThick {
			minThick = t
		}
	}
	minRes := scenesculpt.SculptDraftMinRes
	if hasCut {
		minRes = max(minRes, sf.Res/2)
	}
	lo := min(sf.Res, minRes)
	if lo >= hi {
		return hi
	}
	if math.IsInf(minThick, 1) {
		return lo
	}
	wantVoxel := minThick / scenesculpt.SculptDraftTargetVoxels
	for res := lo; res < hi; res++ {
		if _, v := scenesculpt.SculptPadVoxel(sf.span, sf.inflation, res); v <= wantVoxel {
			return res
		}
	}
	return hi
}

// coarseMinRes is the resolution Coarsen leaves every surface that has it: below it a grid costs next to nothing.
const coarseMinRes = 48

// coarseThinVoxels is how many voxels across Coarsen leaves the thinnest part of a surface: the SculptThinVoxels that keep a part in one piece give a thin blade a stepped edge.
const coarseThinVoxels = 3

// Coarsen halves the grid of the main solid and of every shell, for a build that is only looked at. A surface with a part that the halved grid would sample with fewer than coarseThinVoxels voxels across gets the resolution which that part needs, and its own where that is not enough either. The field itself, and so what a bake reads of it, stays as it is. Call it before the surfaces are extracted.
func (f *SculptField) Coarsen() {
	if !f.NoMain {
		if res := f.coarseRes(func(i int32) bool { return f.primShell == nil || f.primShell[i] == 0 }); res < f.Res {
			f.Res = res
			f.setGrid(scenesculpt.SizeSculptGrid(f.solid.lo, f.solid.hi, f.solid.k, res, f.MirAx))
		}
	}
	for k := range f.Shells {
		sh := &f.Shells[k]
		if res := sh.Field.coarseRes(func(i int32) bool { return slices.Contains(sh.members, i) }); res < sh.Field.Res {
			sh.Field.Res = res
			f.sizeShell(sh, f.mirrorAxis(sh.members))
		}
	}
}

// coarseRes is the resolution Coarsen gives the surface sf, made of the primitives in accepts.
func (sf *SculptField) coarseRes(in func(int32) bool) int {
	half := max(sf.Res/2, min(coarseMinRes, sf.Res))
	thin := math.Inf(1)
	for i := range sf.Prims {
		if sf.Prims[i].Op != "paint" && in(int32(i)) {
			thin = math.Min(thin, scenesculpt.PrimThickness(&sf.Prims[i]))
		}
	}
	for res := half; res < sf.Res; res++ {
		if _, voxel := scenesculpt.SculptPadVoxel(sf.span, sf.inflation, res); coarseThinVoxels*voxel <= thin {
			return res
		}
	}
	return sf.Res
}

// A wall between a solid and its cut that is thinner than thinWallVoxels voxels is held wallVoxels thick: a slab of two voxels is whole on any grid, but its round rim needs half a voxel more. wallResolution is how many voxels a surface is sampled finer for its walls at most, as long as that is no more than twice its resolution.
const (
	thinWallVoxels = scenesculpt.SculptThinVoxels
	wallVoxels     = 2.5
	wallResolution = 256
)

// rimLip is how far behind the middle of a held rim, in thicknesses of the wall, the colour of the cut starts in a map.
const rimLip = .5

// wallTold is the share of thinWallVoxels from which a wall counts as the one that was asked for.
const wallTold = .9

// heldStep is how far a held wall moves the field, in voxels, where it is the surface.
const heldStep = .02

// wallPoints is how many points a cut's wall is measured from, and wallShare the part of a cut's surface in the solid that lies on a wall when the wall is more than the knife edge of a slanted rim.
const (
	wallPoints = 2048
	wallShare  = .1
)

// wallReach is the most voxels across a wall is measured: a draft's or a quick look's voxels are at most a few times as wide.
const wallReach = 16

// cutWall is what a cut leaves of the solid: edge is the thinnest its wall gets anywhere, less what the blend of the cut takes off it, and wall how thick it is where it is a wall rather than a knife edge, both +Inf where there is none. bite is what the blend takes off a wall: one no thicker is not there. prim is the cut, or the first member of the group that cuts. slot is set for a cut narrower than thinWallVoxels voxels, such as a nostril, which the grid may miss: walls held round it would be lumps with no hollow in them, so it has none.
type cutWall struct {
	edge, wall, bite float64
	prim             int32
	slot             bool
}

// holdPrim is how thick the wall at cut i is held, in the space the cut is evaluated in, or 0 for a primitive whose walls the grid keeps whole by itself.
func (f *SculptField) holdPrim(i int) float64 {
	if f.edges == nil || !(f.edges[i] < thinWallVoxels*f.InternalVoxel) {
		return 0
	}
	return wallVoxels * f.InternalVoxel / f.warpScale(int(f.Prims[i].Group))
}

// holdGroup is holdPrim for the group gi as one cut.
func (f *SculptField) holdGroup(gi int) float64 {
	if f.groupEdges == nil || !(f.groupEdges[gi] < thinWallVoxels*f.InternalVoxel) {
		return 0
	}
	return wallVoxels * f.InternalVoxel / f.warpScale(-1)
}

// HoldsWalls reports whether the field holds a wall thicker than its file makes it.
func (f *SculptField) HoldsWalls() bool { return f.held }

// thinWall reports whether the grid is too coarse for a wall that a cut leaves.
func (f *SculptField) thinWall() bool {
	thin := math.Inf(1)
	for _, e := range f.edges {
		thin = min(thin, e)
	}
	for _, e := range f.groupEdges {
		thin = min(thin, e)
	}
	return thin < thinWallVoxels*f.InternalVoxel
}

// holdsAt reports whether a wall that is held thicker than it is gives the sculpt its surface at p.
func (f *SculptField) holdsAt(p [3]float64) bool {
	if !f.HoldsWalls() {
		return false
	}
	bare := *f
	bare.edges, bare.groupEdges, bare.held = nil, nil, false
	return math.Abs(bare.SDF(p[0], p[1], p[2])-f.SDF(p[0], p[1], p[2])) > heldStep*f.InternalVoxel
}

// warpScale is what the deforms of group gi, -1 for none, and of the sculpt scale a distance inside them by.
func (f *SculptField) warpScale(gi int) float64 {
	s := 1.0
	if f.deform != nil {
		s = f.deform.Scale
	}
	if gi >= 0 && f.Groups[gi].Deform != nil {
		s *= f.Groups[gi].Deform.Scale
	}
	return s
}

// wallPrim is the run of cuts that primitive i belongs to when a wall it leaves is held, and the zero Run otherwise.
func (f *SculptField) wallPrim(i int) scenewall.Run {
	if f.edges == nil || f.runs[i] == 0 {
		return scenewall.Run{}
	}
	thick := f.holdPrim(i)
	if thick == 0 {
		return scenewall.Run{}
	}
	return scenewall.Run{ID: f.runs[i], Thick: thick, K: 2 * f.cutK}
}

// wallGroup is wallPrim for the group gi as one cut.
func (f *SculptField) wallGroup(gi int) scenewall.Run {
	if f.edges == nil || f.groupRuns[gi] == 0 {
		return scenewall.Run{}
	}
	thick := f.holdGroup(gi)
	if thick == 0 {
		return scenewall.Run{}
	}
	return scenewall.Run{ID: f.groupRuns[gi], Thick: thick, K: 2 * f.cutK}
}

// nextCut moves on from the run of cuts cuts, if the next operand of the fold, which is of the run next, is not one more of it: it returns the solid d with the walls of the run held, and starts next at the item from.
func nextCut(cuts *scenewall.Cuts, next scenewall.Run, from int, d float64) float64 {
	if cuts.ID == next.ID {
		return d
	}
	if cuts.ID != 0 {
		d = cuts.Hold(d)
	}
	cuts.Start(next, from, d)
	return d
}

// joinCut adds the cut that is the items [from, to) of the fold, whose operand is dp at p, to the run of cuts, with the sheet of its wall. p is in the space the cut is evaluated in: the group's own when member is set.
func (f *SculptField) joinCut(keep *scenesculpt.SculptKeep, cuts *scenewall.Cuts, from, to int, member bool, dp float64, op string, p [3]float64) {
	c, sheet, share := scenewall.Cut(dp, op), math.Inf(1), 0.0
	if !f.isSlot(keep, from, member) && scenewall.Reaches(cuts.A, c, cuts.K, cuts.Thick) {
		i, _ := f.foldItem(keep, from)
		k := f.Prims[i].K
		if gi := f.Prims[i].Group; gi >= 0 && !member {
			k = f.Groups[gi].K
		}
		sheet, share = scenewall.Sheet(cuts.A, c, k, cuts.Thick, f.facing(keep, cuts.From, from, to, member, p, facingStep*cuts.Thick))
	}
	cuts.Join(c, sheet, share)
}

// isSlot reports whether the cut at item from of the fold is too narrow for the grid itself (cutWall).
func (f *SculptField) isSlot(keep *scenesculpt.SculptKeep, from int, member bool) bool {
	i, _ := f.foldItem(keep, from)
	if gi := f.Prims[i].Group; gi >= 0 && !member {
		return f.groupSlots[gi]
	}
	return f.slots[i]
}

// facingStep is how far from a point, in thicknesses of the held wall, facing reads the two sides.
const facingStep = .125

// facingReach is how far outside a ball the field of its points is read, in the space of group gi, -1 for the sculpt's own: where walls are held, facing reads both sides around them.
func (f *SculptField) facingReach(gi int) float64 {
	if !f.held {
		return 0
	}
	return math.Sqrt(3) * facingStep * wallVoxels * f.InternalVoxel / f.warpScale(gi)
}

// facing is the cosine of the angle between the directions in which the solid before the item start of the fold and the cut of it that is the items [from, to) grow at p, from samples h away.
func (f *SculptField) facing(keep *scenesculpt.SculptKeep, start, from, to int, member bool, p [3]float64, h float64) float64 {
	var a, c [3]float64
	for _, e := range [4][3]float64{{1, -1, -1}, {-1, -1, 1}, {-1, 1, -1}, {1, 1, 1}} {
		q := [3]float64{p[0] + h*e[0], p[1] + h*e[1], p[2] + h*e[2]}
		av, cv := f.beforeCut(keep, start, member, q), f.cutField(keep, from, to, member, q)
		for x := range 3 {
			a[x] += av * e[x]
			c[x] += cv * e[x]
		}
	}
	l := math.Sqrt((a[0]*a[0] + a[1]*a[1] + a[2]*a[2]) * (c[0]*c[0] + c[1]*c[1] + c[2]*c[2]))
	if l == 0 {
		return 0
	}
	return (a[0]*c[0] + a[1]*c[1] + a[2]*c[2]) / l
}

// beforeCut is the solid at p that the cut starting at item from of the fold cuts: its group's for a member, else the sculpt's. It leaves surface detail and held walls out.
func (f *SculptField) beforeCut(keep *scenesculpt.SculptKeep, from int, member bool, p [3]float64) float64 {
	if member {
		return f.membersField(keep, f.groupStarts(keep, from), from, p)
	}
	d := 1e9
	for n := 0; n < from; {
		i, _ := f.foldItem(keep, n)
		cp := &f.Prims[i]
		if cp.Op == "paint" {
			n++
			continue
		}
		if cp.Group < 0 {
			if dp := f.shapeField(keep, n, p); i == 0 {
				d = dp
			} else {
				d = scenesculpt.SculptCombine(d, dp, cp.Op, cp.K)
			}
			n++
			continue
		}
		end := n + 1
		for end < from && !f.groupEnds(keep, end-1) {
			end++
		}
		g := &f.Groups[cp.Group]
		if gd := f.groupField(keep, n, end, p); g.Members[0] == 0 {
			d = gd
		} else {
			d = scenesculpt.SculptCombine(d, gd, g.Op, g.K)
		}
		n = end
	}
	return d
}

// cutField is the cut that is the items [from, to) of the fold, as scenewall.Cut has it, at p.
func (f *SculptField) cutField(keep *scenesculpt.SculptKeep, from, to int, member bool, p [3]float64) float64 {
	i, _ := f.foldItem(keep, from)
	cp := &f.Prims[i]
	if member || cp.Group < 0 {
		return scenewall.Cut(f.shapeField(keep, from, p), cp.Op)
	}
	return scenewall.Cut(f.groupField(keep, from, to, p), f.Groups[cp.Group].Op)
}

// groupField is the field at p of the group whose kept members are the items [from, to) of the fold.
func (f *SculptField) groupField(keep *scenesculpt.SculptKeep, from, to int, p [3]float64) float64 {
	i, _ := f.foldItem(keep, from)
	g := &f.Groups[f.Prims[i].Group]
	if g.Deform == nil {
		return f.membersField(keep, from, to, p)
	}
	p[0], p[1], p[2] = g.Deform.Inv(p[0], p[1], p[2])
	return f.membersField(keep, from, to, p) * g.Deform.Scale
}

// membersField folds the members of one group that are the items [from, to) of the fold, at p in the group's own space.
func (f *SculptField) membersField(keep *scenesculpt.SculptKeep, from, to int, p [3]float64) float64 {
	d := 1e9
	for n := from; n < to; n++ {
		i, _ := f.foldItem(keep, n)
		if dp := f.shapeField(keep, n, p); n == from {
			d = dp
		} else {
			d = scenesculpt.SculptCombine(d, dp, f.Prims[i].Op, f.Prims[i].K)
		}
	}
	return d
}

// shapeField is the distance at p of the primitive that is item n of the fold, joined with its reflection, without its surface detail.
func (f *SculptField) shapeField(keep *scenesculpt.SculptKeep, n int, p [3]float64) float64 {
	i, segs := f.foldItem(keep, n)
	cp := &f.Prims[i]
	d := scenesculpt.EvalPrimSegs(cp, segs, math.Inf(1), p[0], p[1], p[2])
	if cp.MirrorAxis != "" {
		p[scenesculpt.AxisIdx(cp.MirrorAxis)] *= -1
		d = math.Min(d, scenesculpt.EvalPrimSegs(cp, segs, math.Inf(1), p[0], p[1], p[2]))
	}
	return d
}

// groupStarts is the first item the fold visits of the group that item n belongs to.
func (f *SculptField) groupStarts(keep *scenesculpt.SculptKeep, n int) int {
	for n > 0 && !f.groupEnds(keep, n-1) {
		n--
	}
	return n
}

// ontoCut moves p onto the surface of the cut that is the items [from, to) of the fold, reading it h away from its steps, and reports whether it got there.
func (f *SculptField) ontoCut(keep *scenesculpt.SculptKeep, from, to int, member bool, p [3]float64, h float64) ([3]float64, bool) {
	for range 6 {
		d := f.cutField(keep, from, to, member, p)
		if math.Abs(d) < h/4 {
			return p, true
		}
		var g [3]float64
		for _, e := range [4][3]float64{{1, -1, -1}, {-1, -1, 1}, {-1, 1, -1}, {1, 1, 1}} {
			v := f.cutField(keep, from, to, member, [3]float64{p[0] + h*e[0], p[1] + h*e[1], p[2] + h*e[2]})
			for c := range 3 {
				g[c] += v * e[c] / (4 * h)
			}
		}
		gg := g[0]*g[0] + g[1]*g[1] + g[2]*g[2]
		if gg < .01 {
			return p, false
		}
		for c := range 3 {
			p[c] -= g[c] * d / gg
		}
	}
	return p, false
}

// holdWalls measures the walls the cuts leave on every surface and samples a surface with walls thinner than thinWallVoxels finer, up to wallResolution. What the grid still cannot keep the field holds wallVoxels thick from then on, whatever its voxel becomes, and a wall that is a wall and not just the edge of a slanted rim is told of with a note.
func (f *SculptField) holdWalls(ctx context.Context) error {
	size := func(k, res int) {
		if k < 0 {
			f.Res = res
			f.setGrid(scenesculpt.SizeSculptGrid(f.solid.lo, f.solid.hi, f.solid.k, res, f.MirAx))
			return
		}
		f.Shells[k].Field.Res = res
		f.sizeShell(&f.Shells[k], f.mirrorAxis(f.Shells[k].members))
	}
	told := map[int32]bool{}
	for k := -1; k < len(f.Shells); k++ {
		sf := f
		if k >= 0 {
			sf = f.Shells[k].Field
		} else if f.NoMain {
			continue
		}
		walls, err := sf.measureWalls(ctx)
		if err != nil {
			return err
		}
		thin := math.Inf(1)
		for _, w := range walls {
			if w.wall > w.bite {
				thin = math.Min(thin, w.wall)
			}
		}
		if limit := min(2*sf.Res, wallResolution); !f.Draft && thin < thinWallVoxels*sf.InternalVoxel && limit > sf.Res {
			if res := sf.ResolutionFor(thin / wallVoxels); res > 0 {
				limit = min(limit, res)
			}
			size(k, limit)
		}
		if f.Draft {
			continue
		}
		for _, w := range walls {
			voxel := sf.InternalVoxel
			if w.wall >= wallTold*thinWallVoxels*voxel || told[w.prim] {
				continue
			}
			told[w.prim] = true
			if w.wall <= w.bite {
				f.notes = append(f.notes, scenesculpt.SculptNote{Src: f.Srcs[w.prim], Code: diag.CodeSculptThinFeature, Field: f.Paths[w.prim], Key: "wall",
					Why: fmt.Sprintf("it leaves a wall %.3g m thick, and its blend k of %.3g m takes that away, so there is a gap", w.wall, 2*w.bite),
					Fix: fmt.Sprintf("set its k to %.3g or less, or leave a thicker wall", w.wall)})
				continue
			}
			_, setRes := f.GridOf(int(w.prim))
			fix := fmt.Sprintf("make the wall at least %.3g m thick", thinWallVoxels*voxel)
			if res := sf.ResolutionFor(w.wall / thinWallVoxels); res > 0 {
				fix += fmt.Sprintf(", or set %s to %d", setRes, res)
			}
			f.notes = append(f.notes, scenesculpt.SculptNote{Src: f.Srcs[w.prim], Code: diag.CodeSculptThinFeature, Field: f.Paths[w.prim], Key: "wall",
				Why: fmt.Sprintf("the wall it leaves is %.3g m thick, less than two voxels of %.3g m at resolution %d, so it came out %.3g m thick", w.wall, voxel, sf.Res, wallVoxels*voxel),
				Fix: fix})
		}
	}
	return nil
}

// measureWalls finds the wall of every cut in the field's fold and keeps how thin each gets for holdPrim and holdGroup.
func (sf *SculptField) measureWalls(ctx context.Context) ([]cutWall, error) {
	type cut struct {
		start, from, to int
		member          bool
		run             int32
	}
	var cuts []cut
	runs := int32(0)
	// main and group are the runs of cuts going on in the sculpt's fold and in the group's, by their first item, -1 for none.
	main, group := -1, -1
	add := func(start *int, from, to int, member bool, k float64) {
		if *start < 0 {
			*start = from
			runs++
		}
		// The runs of a group lie within its items, so a run of the sculpt may go on after them under its first number.
		id := runs
		for _, c := range cuts {
			if c.start == *start && c.member == member {
				id = c.run
			}
		}
		cuts = append(cuts, cut{*start, from, to, member, id})
		sf.cutK = math.Max(sf.cutK, k)
	}
	for n := 0; n < len(sf.order); n++ {
		cp := &sf.Prims[sf.order[n]]
		isCut := cp.Op == "subtract" || cp.Op == "intersect"
		switch {
		case cp.Op == "paint":
		case cp.Group < 0:
			if isCut && sf.order[n] != 0 {
				add(&main, n, n+1, false, cp.K)
			} else {
				main = -1
			}
		case sf.order[n] == sf.Groups[cp.Group].Members[0]:
			group = -1
			if g := &sf.Groups[cp.Group]; g.Op != "union" && g.Members[0] != 0 {
				add(&main, n, n+len(g.Members), false, g.K)
			} else {
				main = -1
			}
		case isCut:
			add(&group, n, n+1, true, cp.K)
		default:
			group = -1
		}
	}
	if len(cuts) == 0 {
		return nil, nil
	}
	walls := make([]cutWall, len(cuts))
	if err := scenesculpt.ParallelCtx(ctx, len(cuts), func(j int) {
		walls[j] = sf.measureWall(cuts[j].start, cuts[j].from, cuts[j].to, cuts[j].member)
	}); err != nil {
		return nil, err
	}
	thin := make([]float64, runs+1)
	for i := range thin {
		thin[i] = math.Inf(1)
	}
	for j, w := range walls {
		thin[cuts[j].run] = math.Min(thin[cuts[j].run], w.edge)
	}
	if math.IsInf(slices.Min(thin), 1) {
		return walls, nil
	}
	sf.edges, sf.groupEdges = slices.Repeat([]float64{math.Inf(1)}, len(sf.Prims)), slices.Repeat([]float64{math.Inf(1)}, len(sf.Groups))
	sf.runs, sf.groupRuns = make([]int32, len(sf.Prims)), make([]int32, len(sf.Groups))
	sf.slots, sf.groupSlots = make([]bool, len(sf.Prims)), make([]bool, len(sf.Groups))
	for j, w := range walls {
		// The cuts of one run are held together.
		c := &cuts[j]
		if gi := sf.Prims[w.prim].Group; gi >= 0 && !c.member {
			sf.groupEdges[gi], sf.groupRuns[gi], sf.groupSlots[gi] = thin[c.run], c.run, w.slot
		} else {
			sf.edges[w.prim], sf.runs[w.prim], sf.slots[w.prim] = thin[c.run], c.run, w.slot
		}
	}
	sf.held = sf.thinWall()
	return walls, nil
}

// measureWall measures the wall that the cut that is the items [from, to) of the fold, in a run of cuts starting at start, leaves of the solid before the run: from points spread over the cut's box and moved onto its surface, those in the solid whose face lies against the solid's own.
func (sf *SculptField) measureWall(start, from, to int, member bool) cutWall {
	prim := sf.order[from]
	out := cutWall{edge: math.Inf(1), wall: math.Inf(1), prim: prim}
	gi := int(sf.Prims[prim].Group)
	g := (*scenesculpt.CompiledGroup)(nil)
	if gi >= 0 {
		g = &sf.Groups[gi]
	}
	k := sf.Prims[prim].K
	if !member && g != nil {
		k = g.K
	}
	lo, hi := scenesculpt.PrimBounds(&sf.Prims[prim])
	for _, m := range sf.order[from+1 : to] {
		mlo, mhi := scenesculpt.PrimBounds(&sf.Prims[m])
		for c := range 3 {
			lo[c], hi[c] = math.Min(lo[c], mlo[c]), math.Max(hi[c], mhi[c])
		}
	}
	// A warped group is measured as it lies in its own space.
	warped := member && g.Deform != nil
	if !member && g != nil && g.Deform != nil {
		lo, hi = g.Deform.Bounds(lo, hi)
	}
	scale := sf.warpScale(-1)
	if warped {
		scale = sf.warpScale(gi)
	}
	width := 0.0
	for n := from; n < to; n++ {
		if cp := &sf.Prims[sf.order[n]]; n == from || cp.Op == "union" {
			width = max(width, scenesculpt.PrimThickness(cp)*scale)
		}
	}
	if width < thinWallVoxels*sf.InternalVoxel {
		out.slot = true
		return out
	}
	out.bite = k / 2 * scale
	h := sf.InternalVoxel / 4 / scale
	var keep *scenesculpt.SculptKeep
	if sf.deform == nil && !warped {
		glo, ghi := sf.gridBox()
		r := 0.0
		var mid [3]float64
		for c := range 3 {
			lo[c], hi[c] = math.Max(lo[c], glo[c]), math.Min(hi[c], ghi[c])
			if lo[c] >= hi[c] {
				return out
			}
			mid[c] = (lo[c] + hi[c]) / 2
			r += (hi[c] - lo[c]) * (hi[c] - lo[c]) / 4
		}
		// Only what can change the solid where the cut is takes part, and a cut that cannot leaves no wall.
		keep = &scenesculpt.SculptKeep{}
		sf.Bound(mid[0], mid[1], mid[2], math.Sqrt(r)+4*h, keep)
		at := slices.Index(keep.Prims, prim)
		if at < 0 {
			return out
		}
		start = slices.IndexFunc(keep.Prims, func(i int32) bool { return slices.Contains(sf.order[start:from+1], i) })
		from, to = at, at+1
		for !member && g != nil && to < len(keep.Prims) && sf.Prims[keep.Prims[to]].Group == int32(gi) {
			to++
		}
	}
	seen := 0
	var walls []float64
	for n := range wallPoints {
		// The additive recurrence of the plastic number covers the box evenly without a random source.
		var p [3]float64
		for c, a := range [3]float64{.8191725133961645, .6710436067037893, .5497004779019703} {
			u := .5 + a*float64(n+1)
			p[c] = lo[c] + (hi[c]-lo[c])*(u-math.Floor(u))
		}
		p, ok := sf.ontoCut(keep, from, to, member, p, h)
		if !ok {
			continue
		}
		a := sf.beforeCut(keep, start, member, p)
		if a >= 0 {
			continue
		}
		if keep != nil {
			// What later primitives fill or cut away again is no wall.
			if d := sf.SdfOf(keep, p[0], p[1], p[2]); d < -4*h || d > k+4*h {
				continue
			}
		}
		seen++
		t := -a * scale
		if t > wallReach*sf.InternalVoxel {
			continue
		}
		facing := sf.facing(keep, start, from, to, member, p, facingStep*wallVoxels*sf.InternalVoxel/scale)
		if facing > -.5 {
			continue
		}
		out.edge = math.Min(out.edge, t-out.bite)
		if facing < -.9 {
			walls = append(walls, t)
		}
	}
	if at := int(wallShare * float64(seen)); len(walls) > at {
		slices.Sort(walls)
		out.wall = walls[at]
	}
	return out
}
