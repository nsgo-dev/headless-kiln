package sceneclothedit2

import (
	"context"
	"math"
	"slices"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PaintCoverage counts, for every paint primitive, the vertices of positions (in the mesh's space, which inv maps back to sculpt space) where its own share, PaintShare over its colorBlend, is above 0. It skips the paints that reach nowhere near a brick of vertices, and of a tube the sub-segments that cannot be nearest there, which leaves the counts what evaluating every paint at every vertex gives.
func (f *SculptField) PaintCoverage(ctx context.Context, positions []math3d.Vec3, inv math3d.Mat4) ([]scenesculpt.SculptPaintUse, error) {
	var paints []int
	for i := range f.Prims {
		if f.Prims[i].Op == "paint" {
			paints = append(paints, i)
		}
	}
	if len(paints) == 0 {
		return nil, nil
	}
	side := scenesculpt.SculptBrick * f.InternalVoxel
	pts := make([][3]float64, len(positions))
	keys := make([][3]int64, len(positions))
	if err := scenesculpt.ParallelChunksCtx(ctx, len(positions), func(lo, hi int) {
		for vi := lo; vi < hi; vi++ {
			q := inv.TransformPoint(positions[vi])
			x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
			if f.deform != nil {
				x, y, z = f.deform.Inv(x, y, z)
			}
			pts[vi] = [3]float64{x, y, z}
			for a, v := range pts[vi] {
				keys[vi][a] = int64(math.Floor(v / side))
			}
		}
	}); err != nil {
		return nil, err
	}
	bricks := make(map[[3]int64][]int32)
	var order [][3]int64
	for vi, k := range keys {
		if _, ok := bricks[k]; !ok {
			order = append(order, k)
		}
		bricks[k] = append(bricks[k], int32(vi))
	}
	counts := make([]atomic.Int64, len(paints))
	if err := scenesculpt.ParallelCtx(ctx, len(order), func(bi int) {
		k := order[bi]
		var segs []int32
		for pi, i := range paints {
			cp := &f.Prims[i]
			segs = segs[:0]
			// The ball about the brick's centre that holds all of it: half its diagonal, and a little for rounding.
			lo, _ := f.primDistanceInterval(i, (float64(k[0])+0.5)*side, (float64(k[1])+0.5)*side, (float64(k[2])+0.5)*side, 0.87*side, &segs)
			if h := scenesculpt.SminTerm(cp.Cb) / 2; lo > h+scenesculpt.SculptMargin(h) {
				continue
			}
			of := segs
			if len(of) == 0 {
				of = nil
			}
			n := 0
			for _, vi := range bricks[k] {
				q := pts[vi]
				if scenesculpt.PaintShare(f.PrimDistanceOf(i, of, q[0], q[1], q[2]), cp.Cb) > 0 {
					n++
				}
			}
			counts[pi].Add(int64(n))
		}
	}); err != nil {
		return nil, err
	}
	out := make([]scenesculpt.SculptPaintUse, len(paints))
	for pi, i := range paints {
		lay := f.lays[i]
		out[pi] = scenesculpt.SculptPaintUse{Primitive: f.Srcs[i], Field: f.Label(f.Paths[i]), Vertices: int(counts[pi].Load()), Moved: lay.moved, Tag: f.Tag(f.Paths[i])}
		if lay.line && !f.Prims[i].Kept {
			out[pi].Painted, out[pi].Broken, out[pi].Reach = lay.painted, lay.gap, lay.reach
		}
	}
	if err := scenesculpt.ParallelCtx(ctx, len(paints), func(pi int) {
		if pu := &out[pi]; pu.Vertices > 0 {
			pu.OnSurface = true
		} else if pu.OnSurface = f.paintTouches(paints[pi]); !pu.OnSurface {
			pu.Away = f.paintAway(paints[pi])
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// hasPaint reports whether any primitive is a paint (op: paint).
func (f *SculptField) HasPaint() bool {
	for i := range f.Prims {
		if f.Prims[i].Op == "paint" {
			return true
		}
	}
	return false
}

// usedMaterials returns the indices of the materials painting primitives use, in material list order.
func (f *SculptField) UsedMaterials() []int {
	seen := make([]bool, len(f.Materials))
	for i := range f.Prims {
		if f.Prims[i].Paints {
			seen[f.Prims[i].Mat] = true
		}
	}
	var used []int
	for m, ok := range seen {
		if ok {
			used = append(used, m)
		}
	}
	return used
}

// uniformColor returns the colour every painting primitive shares, or false when they differ.
func (f *SculptField) UniformColor() (math3d.Vec4, bool) {
	var c math3d.Vec4
	first := true
	for i := range f.Prims {
		if !f.Prims[i].Paints {
			continue
		}
		if t := f.Prims[i].Tube; (t != nil && t.Colors != nil) || f.Prims[i].Trim != nil || f.Prims[i].Tint != nil || f.Prims[i].OwnMesh() {
			return math3d.Vec4{}, false
		}
		if first {
			c, first = f.Prims[i].Color, false
			continue
		}
		if f.Prims[i].Color != c {
			return math3d.Vec4{}, false
		}
	}
	return c, true
}

// BaseMaterial is the material the sculpt's single extracted part starts with: the first material its primitives use, with their shared colour as the base colour, or white when the colours differ and PaintSculpt will add vertex colours for glTF to multiply it by.
func (f *SculptField) BaseMaterial() scenemodel.Material {
	mat := f.Materials[f.UsedMaterials()[0]].Mat
	if c, ok := f.UniformColor(); ok {
		mat.BaseColor = scenesculpt.WithAlpha(c, mat.BaseColor)
	} else {
		mat.BaseColor = scenesculpt.WithAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, mat.BaseColor)
	}
	return mat
}

// paintLay is how layPaints laid one paint onto the surface: the farthest it moved any part of it, and for a line, Line, the share of its length that colours a surface, whether it breaks between two places that do, and how far off it looked for one.
type paintLay struct {
	moved, painted, reach float64
	line, gap             bool
}

// paintTarget is one surface a paint can be laid on, the main solid or a separate shell, folded from the primitives that matter near the paint. fine is the same surface with its detail, nil without any.
type paintTarget struct {
	f    *SculptField
	keep scenesculpt.SculptKeep
	fine *paintTarget
}

func (t *paintTarget) sdf(p [3]float64) float64 { return t.f.SdfOf(&t.keep, p[0], p[1], p[2]) }

func (t *paintTarget) grad(p [3]float64) [3]float64 {
	var g [3]float64
	for c := range 3 {
		a, b := p, p
		a[c] += scenesculpt.SnapGradH
		b[c] -= scenesculpt.SnapGradH
		g[c] = (t.sdf(a) - t.sdf(b)) / (2 * scenesculpt.SnapGradH)
	}
	return g
}

// foot is the closest point of the surface to p by Newton steps, false when none lies within reach.
func (t *paintTarget) foot(p [3]float64, reach float64) ([3]float64, bool) {
	q := p
	tol := 1e-3 * reach
	for range 24 {
		d := t.sdf(q)
		if math.Abs(d) <= tol {
			return q, scenesculpt.Dist3(p, q) <= reach
		}
		g := t.grad(q)
		gg := scenecore3.Dot3(g, g)
		if gg < 1e-6 {
			return p, false
		}
		step := d / gg
		if l := math.Abs(d) / math.Sqrt(gg); l > 4*math.Abs(d) {
			step *= 4 * math.Abs(d) / l
		}
		if q = scenecore3.Sub3(q, scenesculpt.Scale3(g, step)); scenesculpt.Dist3(p, q) > 2*reach {
			return p, false
		}
	}
	return p, false
}

// fills reports whether the cross-section of a line that runs along dir reaches the solid on two opposite sides of the station st, which stands in the open between them.
func (t *paintTarget) fills(st *scenesculpt.TubeStation, dir [3]float64) bool {
	for _, half := range [2][3]float64{scenesculpt.Scale3(st.Side, st.R+st.W), scenesculpt.Scale3(scenesculpt.Unit3(scenecore3.Cross3(st.Side, dir)), st.R)} {
		if t.sdf(scenecore3.Vec3Add(st.Pos, half)) < 0 && t.sdf(scenecore3.Sub3(st.Pos, half)) < 0 {
			return true
		}
	}
	return false
}

// lobed reports whether a body near the paint has lobes, so that sdf runs short of the true distance.
func (t *paintTarget) lobed() bool {
	return slices.ContainsFunc(t.keep.Prims, func(i int32) bool { return t.f.Prims[i].Panels() != nil })
}

// between reports whether the solid lies between a and b, two places outside it.
func (t *paintTarget) between(a, b [3]float64) bool {
	const steps = 16
	step := scenesculpt.Scale3(scenecore3.Sub3(b, a), 1./steps)
	for range steps - 1 {
		if a = scenecore3.Vec3Add(a, step); t.sdf(a) <= 0 {
			return true
		}
	}
	return false
}

// paintSurfaces are the fields of the surfaces the paint i can colour, as its shape is written, before the document's deform: the main solid, and every separate shell whose first member stands before the paint, since a later one paints over it.
func (f *SculptField) paintSurfaces(i int) []*SculptField {
	flat := func(sf *SculptField) *SculptField {
		c := *sf
		c.deform, c.noDetail, c.sampler = nil, true, nil
		return &c
	}
	var out []*SculptField
	if !f.NoMain {
		out = append(out, flat(f))
	}
	for k := range f.Shells {
		sh := &f.Shells[k]
		first := f.Groups[sh.Group].Members[0]
		if sh.Member >= 0 {
			first = sh.Member
		}
		if int(first) < i {
			out = append(out, flat(sh.Field))
		}
	}
	return out
}

// paintTargets are the surfaces among fields that come within the ball of radius r about c, with their detail too when rough.
func paintTargets(fields []*SculptField, rough bool, c [3]float64, r float64) []*paintTarget {
	var out []*paintTarget
	for _, sf := range fields {
		t := &paintTarget{f: sf}
		if lo, hi := sf.Bound(c[0], c[1], c[2], r, &t.keep); lo <= 0 && hi >= 0 {
			if rough {
				d := *sf
				d.noDetail = false
				t.fine = &paintTarget{f: &d}
				d.Bound(c[0], c[1], c[2], r, &t.fine.keep)
			}
			out = append(out, t)
		}
	}
	return out
}

// paintBrush is the half-width, as a share of the sculpt's longest side, above which a painted line is a brush that colours what it holds, placed with care, rather than a stroke drawn on the surface.
const paintBrush = 0.025

// paintReach is how far from a surface a paint size wide is still laid on it: eight times its half-width, but at least 2% of the sculpt's longest side and at most 10%, since a face curves back by a centimetre or two from the middle of the mouth to its corners.
func (f *SculptField) paintReach(size float64) float64 {
	return max(0.02*f.span, min(8*size, 0.1*f.span))
}

// paintDepth is paintReach for a place inside the solid: five times the half-width, at least 2% of the sculpt's longest side and at most 5%. Deeper a line was led inside on purpose, as a seam that ends behind a belt is.
func (f *SculptField) paintDepth(size float64) float64 {
	return max(0.02*f.span, min(5*size, 0.05*f.span))
}

// paintThrough is the share of its length a painted line must go inwards to be one that runs through the surface rather than along it.
const paintThrough = 0.7

// layPaints lays every paint but those with `snap: false` on the surface: a line (a tube or capsule) follows it where it was written a little in front of it or behind it, and any other shape that touches no surface moves to the nearest one. Its place in space is what an author has to guess, and a mouth a few millimetres off its lips would break or vanish.
func (f *SculptField) layPaints(ctx context.Context) error {
	var paints []int
	for i := range f.Prims {
		if f.Prims[i].Op == "paint" {
			paints = append(paints, i)
		}
	}
	if len(paints) == 0 {
		return nil
	}
	rough := false
	f.eachDetail(func(c *scenesculpt.CompiledDetail) {
		for l := range c.Layers {
			rough = rough || !c.Layers[l].Normal
		}
	})
	lays := make([]paintLay, len(paints))
	placed := make([]scenesculpt.CompiledPrim, len(paints))
	var surfaces []*SculptField
	shells := -1
	fields := make([][]*SculptField, len(paints))
	for k, i := range paints {
		// Paints written one after another see the same shells.
		n := 0
		for _, sh := range f.Shells {
			if sh.Member >= 0 && int(sh.Member) < i || sh.Member < 0 && int(f.Groups[sh.Group].Members[0]) < i {
				n++
			}
		}
		if n != shells {
			surfaces, shells = f.paintSurfaces(i), n
		}
		fields[k] = surfaces
	}
	if err := scenesculpt.ParallelCtx(ctx, len(paints), func(k int) {
		cp := f.Prims[paints[k]]
		if cp.Shape == "tube" || cp.Shape == "capsule" {
			lays[k] = f.layLine(paints[k], &cp, fields[k], rough)
		} else {
			lays[k] = f.layShape(paints[k], &cp, fields[k])
		}
		placed[k] = cp
	}); err != nil {
		return err
	}
	f.lays = make(map[int]paintLay, len(paints))
	for k, i := range paints {
		f.lays[i], f.Prims[i] = lays[k], placed[k]
	}
	return nil
}

// openAhead is how free the space in front of the point p of a surface is, going along dir: 1 in open air, 0 or less where one of the targets stands within reach. At paintHidden and below nobody sees the point.
func openAhead(targets []*paintTarget, p, dir [3]float64, reach float64) float64 {
	o := 1.0
	for _, h := range [3]float64{reach / 4, reach / 2, reach} {
		at := scenecore3.Vec3Add(p, scenesculpt.Scale3(dir, h))
		for _, t := range targets {
			o = min(o, t.sdf(at)/h)
		}
	}
	return o
}

const paintHidden = 0.4

// openSide is the point q of the surface t, or when q lies on the hidden side of a thin wall, as the lining of a jacket over a body does, the point of the outer side behind it, and whether it is that one. A line written a little too deep is nearer the lining, which nobody sees.
func openSide(t *paintTarget, targets []*paintTarget, q [3]float64, reach float64) ([3]float64, bool) {
	n := scenesculpt.Unit3(t.grad(q))
	front := openAhead(targets, q, n, reach)
	if front > paintHidden {
		return q, false
	}
	p := q
	for gone := reach / 32; gone < reach; {
		p = scenecore3.Sub3(q, scenesculpt.Scale3(n, gone))
		d := t.sdf(p)
		if d >= 0 {
			back, ok := t.foot(p, reach)
			if !ok || openAhead(targets, back, scenesculpt.Unit3(t.grad(back)), reach) < front+0.4 {
				return q, false
			}
			return back, true
		}
		gone += max(-d, reach/64)
	}
	return q, false
}

// layLine lays the tube or capsule cp on the surface its length lies nearest, unless it is Kept, and reports how much of it colours one.
//
// A line whose cross-section already holds the surface within half its reach stays there; any other place moves towards the closest point of the surface until it does, so the stroke keeps its width and no kink shows where the two meet. A line that holds a whole limb inside, as a paint that rings a tail does, or that is wider than paintBrush of the sculpt, as one that colours a belly is, is a brush rather than a stroke, and is left as it is written when it colours anything. So is one that runs through the surface, as the rim of an eye drawn from the middle of its ball out through the lids does: laid on the surface, the part inside would come out beside it.
func (f *SculptField) layLine(i int, cp *scenesculpt.CompiledPrim, fields []*SculptField, rough bool) paintLay {
	tube := cp.Tube
	if tube == nil {
		if scenesculpt.Dist3(cp.A, cp.B) < 1e-6 {
			return f.layShape(i, cp, fields)
		}
		tube = scenesculpt.CapsuleTube(cp)
	}
	if tube.Gather != nil {
		return paintLay{}
	}
	size := tube.Rmax
	sts := tube.Stations(max(size/2, tube.Length()/256))
	lo, hi := sts[0].Pos, sts[0].Pos
	for k := range sts {
		size = max(size, sts[k].R+sts[k].W)
		for c := range 3 {
			lo[c], hi[c] = min(lo[c], sts[k].Pos[c]), max(hi[c], sts[k].Pos[c])
		}
	}
	reach, depth := f.paintReach(size), f.paintDepth(size)
	lay := paintLay{line: true, reach: reach}
	centre := scenesculpt.Scale3(scenecore3.Vec3Add(lo, hi), 0.5)
	targets := paintTargets(fields, rough, centre, scenesculpt.Dist3(lo, hi)/2+size+2*reach)
	if len(targets) == 0 {
		return lay
	}
	// The whole line goes on one surface, the one its length lies nearest, so a brow does not hop onto a lock of hair where the two are close.
	best, bestCost := targets[0], math.Inf(1)
	if len(targets) > 1 {
		every := max(len(sts)/24, 1)
		for _, t := range targets {
			cost := 0.0
			for k := 0; k < len(sts); k += every {
				cost += min(math.Abs(t.sdf(sts[k].Pos)), reach)
			}
			if cost < bestCost {
				best, bestCost = t, cost
			}
		}
	}
	// painted is whether a station colours a surface where it is, and other whether that is another one than best that is in the open there, which it then stays on.
	painted, other := make([]bool, len(sts)), make([]bool, len(sts))
	moved := make([][3]float64, len(sts))
	// filled counts the stations that stand in a gap and reach both its walls.
	reached, brush, filled := 0, 0, 0
	deepest, highest := math.Inf(1), math.Inf(-1)
	for k := range sts {
		st := &sts[k]
		moved[k] = st.Pos
		d := best.sdf(st.Pos)
		deepest, highest = min(deepest, d), max(highest, d)
		if d > reach || d < -depth {
			if d < 0 {
				lay.reach = depth
			}
			continue
		}
		n := scenesculpt.Unit3(best.grad(st.Pos))
		ext := st.Reach(n)
		if math.Abs(d) < ext {
			painted[k] = true
			reached++
			if d > 0 && best.fills(st, scenecore3.Sub3(sts[min(k+1, len(sts)-1)].Pos, sts[max(k-1, 0)].Pos)) {
				filled++
			}
			// The far end of the cross-section, away from open air: beyond the solid when the line holds all of it.
			far := scenecore3.Sub3(st.Pos, scenesculpt.Scale3(n, ext))
			if best.sdf(far) > 0 {
				if d <= 0 || !best.lobed() || best.between(st.Pos, far) {
					brush++
					continue
				}
				// The distance to a body with lobes runs short, so the line stops in front of it.
				painted[k] = false
				reached--
			}
		}
		q, ok := best.foot(st.Pos, reach)
		hidden := false
		if ok {
			q, hidden = openSide(best, targets, q, reach)
		}
		if !ok || math.Abs(d) <= ext/2 && !hidden {
			continue
		}
		off := scenecore3.Sub3(st.Pos, q)
		if l := scenesculpt.Norm3(off); l > ext/2 {
			moved[k] = scenecore3.Vec3Add(q, scenesculpt.Scale3(off, ext/2/l))
		}
		if best.fine != nil {
			// The detail lifts or sinks the surface where the base one is crossed.
			if d := best.fine.sdf(moved[k]); math.Abs(d) > ext/2 {
				moved[k] = scenecore3.Sub3(moved[k], scenesculpt.Scale3(scenesculpt.Unit3(best.grad(moved[k])), d))
			}
		}
	}
	for k := range sts {
		for _, t := range targets {
			if painted[k] || t == best {
				continue
			}
			if d := t.sdf(sts[k].Pos); math.Abs(d) < sts[k].Reach(scenesculpt.Unit3(t.grad(sts[k].Pos))) {
				// Paint on a body under a jacket does not show, and leaves the line to the jacket.
				if q, ok := t.foot(sts[k].Pos, reach); ok && openAhead(targets, q, scenesculpt.Unit3(t.grad(q)), reach) <= paintHidden {
					continue
				}
				painted[k], other[k] = true, true
			}
		}
	}
	// A line that fills most of a gap, as the rim of an eye does the opening it lies in, colours the walls all round it, and laid on one of them it would leave the others.
	if size > paintBrush*f.span || filled*2 > reached || reached > 0 && deepest < 0 && highest > 0 && highest-deepest > paintThrough*tube.Length() {
		brush = reached
	}
	if stroke := reached == 0 || brush*4 <= reached; stroke && !cp.Kept {
		for k := range sts {
			if l := scenesculpt.Dist3(moved[k], sts[k].Pos); l > 0 && !other[k] {
				lay.moved = max(lay.moved, l)
				sts[k].Pos, painted[k] = moved[k], true
			}
		}
		if lay.moved > 0 {
			cp.Shape, cp.Tube = "tube", tube.Through(sts)
		}
	} else if !stroke {
		lay.line = false
	}
	length, on := 0.0, 0.0
	runs := 0
	for k := 1; k < len(sts); k++ {
		l := scenesculpt.Dist3(sts[k-1].Pos, sts[k].Pos)
		length += l
		if painted[k-1] && painted[k] {
			on += l
		}
		if painted[k] && !painted[k-1] {
			runs++
		}
	}
	if painted[0] {
		runs++
		if tube.Closed && painted[len(sts)-1] && runs > 1 {
			runs--
		}
	}
	if length > 0 {
		lay.painted = on / length
	}
	lay.gap = runs > 1
	return lay
}

// layShape moves the middle of cp, the paint i, onto the nearest surface when it touches none, unless it is Kept.
func (f *SculptField) layShape(i int, cp *scenesculpt.CompiledPrim, fields []*SculptField) paintLay {
	if cp.Kept {
		return paintLay{}
	}
	var size, rad float64
	mid := cp.Pos
	switch cp.Shape {
	case "sphere":
		size, rad = cp.R1, cp.R1
	case "ellipsoid":
		size, rad = midOf(cp.Radii), max(cp.Radii[0], cp.Radii[1], cp.Radii[2])
	case "box":
		size, rad = midOf(cp.HalfSize)+cp.Round, scenesculpt.Norm3(cp.HalfSize)+cp.Round
	case "capsule":
		mid, size, rad = cp.A, max(cp.R1, cp.R2), max(cp.R1, cp.R2)
	default:
		return paintLay{}
	}
	reach := rad + f.paintReach(size)
	var foot [3]float64
	near := math.Inf(1)
	touch := false
	for _, t := range paintTargets(fields, false, mid, 2*reach) {
		d := math.Abs(t.sdf(mid))
		if d > reach {
			continue
		}
		touch = touch || d <= rad+cp.Cb/2
		if q, ok := t.foot(mid, reach); ok {
			if scenesculpt.EvalPrim(cp, q[0], q[1], q[2]) < cp.Cb/2 {
				return paintLay{}
			}
			if l := scenesculpt.Dist3(mid, q); l < near {
				foot, near = q, l
			}
		}
	}
	if math.IsInf(near, 1) || touch && f.paintTouches(i) {
		return paintLay{}
	}
	// A flat disc stood in front of the surface, as a pupil is, would sink into the slope it lands on at one side: it is as thick as it is high, so all of its outline shows.
	thicken := func(v *[3]float64) {
		m := midOf(*v)
		for c := range v {
			v[c] = max(v[c], m)
		}
	}
	thicken(&cp.Radii)
	thicken(&cp.HalfSize)
	by := scenecore3.Sub3(foot, mid)
	cp.Pos, cp.A, cp.B = scenecore3.Vec3Add(cp.Pos, by), scenecore3.Vec3Add(cp.A, by), scenecore3.Vec3Add(cp.B, by)
	return paintLay{moved: near}
}

// midOf is the middle one of three sizes.
func midOf(v [3]float64) float64 {
	return v[0] + v[1] + v[2] - min(v[0], v[1], v[2]) - max(v[0], v[1], v[2])
}

// paintWidth is how wide the paint cp is across the surface, or the finest part of an eye.
func paintWidth(cp *scenesculpt.CompiledPrim) float64 {
	switch cp.Shape {
	case "ellipsoid":
		return 2 * midOf(cp.Radii)
	case "box":
		return 2 * (midOf(cp.HalfSize) + cp.Round)
	case "eye":
		return cp.Lay.(*scenelay.Eye).Detail()
	case "wing", "fan", "plume", "plumage", "crystals":
		return cp.Lay.(*sceneplume.Plumage).Detail()
	}
	return scenesculpt.PrimThickness(cp)
}

// coatShare is how much surface the upper sides of feathers cover, next to all the rest, from which on they are the surface and no finer part of it.
const coatShare = 0.3

// AtlasGap is how many empty texels the maps keep between two charts, 0 for the usual number. Each side of a feather or a scale is a chart of its own, a few texels wide, so between thousands of them the usual gaps would take most of the texture; the colour of a neighbour, which the smaller maps of a distant view mix in, is near enough theirs.
func (f *SculptField) AtlasGap() int {
	for i := range f.Prims {
		if f.vanesOf(i) != nil {
			return 2
		}
	}
	return 0
}

// PaintedTriangles marks the triangles of m, whose vertices inv maps back to sculpt space, that a paint narrower than width may colour any of. Feathers that are most of the surface are not marked, for then there is nothing to take texels from but the eyes and markings.
func (f *SculptField) PaintedTriangles(m *render3d.Mesh, inv math3d.Mat4, width float64) []bool {
	var paints []int
	for i := range f.Prims {
		if f.Prims[i].Op == "paint" && paintWidth(&f.Prims[i]) < width {
			paints = append(paints, i)
		}
	}
	out := make([]bool, len(m.Indices)/3)
	// tops are whether a place is on the outer face of an eye, or the upper side of a feather, that has such a drawing; the eyes come first.
	var tops, coat []func([3]float64) bool
	for k := range f.Shells {
		if l := f.Lens(int32(k + 1)); l != nil && l.Eye.Detail() < width {
			tops = append(tops, l.OnTop)
		}
		if v := f.Vanes(int32(k + 1)); v != nil && v.Detail() < width {
			coat = append(coat, func(p [3]float64) bool { return v.OnTop(v.Written(p)) })
		}
	}
	eyes, feathers, rest := len(tops), make([]bool, len(out)), 0.0
	tops = append(tops, coat...)
	covered := 0.0
	for t := range out {
		if len(tops) == 0 {
			break
		}
		var p [3][3]float64
		for k := range p {
			p[k] = scenecore3.V64(inv.TransformPoint(m.Positions[m.Indices[3*t+k]]))
		}
		on := slices.IndexFunc(tops, func(top func([3]float64) bool) bool { return top(p[0]) && top(p[1]) && top(p[2]) })
		out[t], feathers[t] = on >= 0, on >= eyes
		if area := scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(p[1], p[0]), scenecore3.Sub3(p[2], p[0]))); feathers[t] {
			covered += area
		} else {
			rest += area
		}
	}
	if covered > coatShare*rest {
		for t, on := range feathers {
			out[t] = out[t] && !on
		}
	}
	if len(paints) == 0 {
		return out
	}
	scenesculpt.ParallelChunks(len(out), func(lo, hi int) {
		for t := lo; t < hi; t++ {
			var p [3][3]float64
			for k := range 3 {
				p[k] = scenecore3.V64(inv.TransformPoint(m.Positions[m.Indices[3*t+k]]))
				if f.deform != nil {
					p[k][0], p[k][1], p[k][2] = f.deform.Inv(p[k][0], p[k][1], p[k][2])
				}
			}
			c := scenesculpt.Scale3(scenecore3.Vec3Add(p[0], scenecore3.Vec3Add(p[1], p[2])), 1.0/3)
			r := max(scenesculpt.Dist3(c, p[0]), scenesculpt.Dist3(c, p[1]), scenesculpt.Dist3(c, p[2]))
			for _, i := range paints {
				if d, _ := f.primDistanceInterval(i, c[0], c[1], c[2], r, nil); d < f.Prims[i].Cb/2 {
					out[t] = true
					break
				}
			}
		}
	})
	return out
}

// PaintWidth is the width of the sculpt's narrowest paint, across the surface, or 0 without one that shows: what colours have to be sampled finely enough for.
func (f *SculptField) PaintWidth() float64 {
	if !f.ColorsVary() {
		return 0
	}
	width := math.Inf(1)
	for i := range f.Prims {
		if f.Prims[i].Op == "paint" || f.Prims[i].OwnMesh() {
			width = min(width, paintWidth(&f.Prims[i]))
		}
	}
	if math.IsInf(width, 1) {
		return 0
	}
	return width
}

// paintAway is how far the middle of the paint i lies from the nearest surface, below 0 inside the solid.
func (f *SculptField) paintAway(i int) float64 {
	lo, hi := scenesculpt.PrimBounds(&f.Prims[i])
	mid := scenesculpt.Scale3(scenecore3.Vec3Add(lo, hi), 0.5)
	if t := f.Prims[i].Tube; t != nil {
		sts := t.Stations(t.Length() / 2)
		mid = sts[len(sts)/2].Pos
	}
	away := math.Inf(1)
	for _, sf := range f.paintSurfaces(i) {
		if d := sf.SdfOf(nil, mid[0], mid[1], mid[2]); math.Abs(d) < math.Abs(away) {
			away = d
		}
	}
	return away
}

// paintTouches reports whether the paint i colours any of the surface, though none of the mesh's vertices may lie where it does. It halves the box about the paint for as long as both the surface and the paint can pass through a part of it.
func (f *SculptField) paintTouches(i int) bool {
	cp := &f.Prims[i]
	h := cp.Cb / 2
	lo, hi := scenesculpt.PrimBounds(cp)
	half := 0.0
	var mid [3]float64
	for c := range 3 {
		mid[c] = (lo[c] + hi[c]) / 2
		half = max(half, (hi[c]-lo[c])/2+h)
	}
	fields := []*SculptField{}
	if !f.NoMain {
		fields = append(fields, f)
	}
	for k := range f.Shells {
		fields = append(fields, f.Shells[k].Field)
	}
	// The field changes by at most 1 per metre, and by little over 2 with detail.
	steep := 1.01
	f.eachDetail(func(*scenesculpt.CompiledDetail) { steep = 2.5 })
	flat := make([]*SculptField, len(fields))
	for k, sf := range fields {
		c := *sf
		c.deform, c.sampler = nil, nil
		flat[k] = &c
	}
	left := 20000
	var visit func(t *paintTarget, c [3]float64, half float64) bool
	visit = func(t *paintTarget, c [3]float64, half float64) bool {
		if left--; left < 0 {
			return false
		}
		r := half * math.Sqrt(3)
		if math.Abs(t.sdf(c)) > r*steep {
			return false
		}
		if plo, _ := f.primDistanceInterval(i, c[0], c[1], c[2], r, nil); plo > h {
			return false
		}
		if q, ok := t.foot(c, 2*r); ok && scenesculpt.PaintShare(f.PrimDistanceOf(i, nil, q[0], q[1], q[2]), cp.Cb) > 0 {
			return true
		}
		if half < 1e-4*f.span {
			return false
		}
		for o := range 8 {
			s := c
			for a := range 3 {
				if o>>a&1 == 0 {
					s[a] -= half / 2
				} else {
					s[a] += half / 2
				}
			}
			if visit(t, s, half/2) {
				return true
			}
		}
		return false
	}
	for _, t := range paintTargets(flat, false, mid, half*math.Sqrt(3)) {
		if visit(t, mid, half) {
			return true
		}
	}
	return false
}
