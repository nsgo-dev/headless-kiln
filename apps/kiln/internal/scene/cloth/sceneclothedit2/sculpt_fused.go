package sceneclothedit2

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// How a cover takes the parts blended into the body it lies on.
const (
	// swellBlend is the least of its height over the body that a part blends over when it is a swell of the body.
	swellBlend = .5
	// swellFlat is the cosine between a part's surface and the body's under it below which the part is steep there, and swellSteep the most of it that may be.
	swellFlat, swellSteep = .3, .12
	// swellRays is how many points of a part's surface are looked at.
	swellRays = 320
	// seatRise is how far up a blend's fillet a cover climbs, as a fraction of its k: about to the middle of the bend.
	seatRise = .35
	// coverLost is the share of a cover's plates inside other parts from which on it is worth saying, and coverSunk the share buried by parts that came after it.
	coverLost, coverSunk = .4, .1
)

// coverFuse is how a cover takes the surface that the parts of its body's solid make together. plans are those of the sculpt this one is a shape of, nil for none. over lists, for each body, the primitives of the swells it runs on over; lost counts the plates left out inside each other primitive.
type coverFuse struct {
	plans []scenesculpt.CoverPlan
	over  [][]int32
	lost  map[int32]int
}

// mainSteps are the parts the main solid folds, without paints and the plates of covers, and the place of the one that is group g, or a primitive of members when g is negative.
func mainSteps(f *SculptField, members []int32, g int32) (steps []coverTerm, body int) {
	body = -1
	done := map[int32]bool{}
	for i := range f.Prims {
		cp := &f.Prims[i]
		if cp.Op == "paint" || cp.Plate || cp.Group >= 0 && (done[cp.Group] || f.Groups[cp.Group].Separate) {
			continue
		}
		if cp.Group < 0 {
			if g < 0 && slices.Contains(members, int32(i)) {
				body = len(steps)
			}
			steps = append(steps, coverTerm{[]int32{int32(i)}, cp.Op, cp.K})
			continue
		}
		done[cp.Group] = true
		if cp.Group == g {
			body = len(steps)
		}
		o := &f.Groups[cp.Group]
		steps = append(steps, coverTerm{solidMembers(f, cp.Group), o.Op, o.K})
	}
	return steps, body
}

// solidMembers are the primitives of group g that shape it: no paints, and no plates of covers.
func solidMembers(f *SculptField, g int32) []int32 {
	return slices.DeleteFunc(slices.Clone(f.Groups[g].Members), func(m int32) bool { return f.Prims[m].Plate || f.Prims[m].Op == "paint" })
}

// coverSteps are the parts of the surface that body belongs to, primitives of group g (-1 for none) or all of it when whole is set, the place of the body among them, and how many of them, from the first on, are its equals: the members of its group when it is one of them. It gives none for a body that is a surface of its own.
func coverSteps(f *SculptField, members []int32, g int32, whole bool) (steps []coverTerm, body, equals int) {
	if g < 0 {
		steps, body = mainSteps(f, members, g)
		return steps, body, len(steps)
	}
	o := &f.Groups[g]
	if whole {
		if o.Separate {
			return nil, -1, 0
		}
		steps, body = mainSteps(f, members, g)
		return steps, body, len(steps)
	}
	if o.Op != "union" {
		return nil, -1, 0
	}
	for _, m := range solidMembers(f, g) {
		if slices.Contains(members, m) {
			body = len(steps)
		}
		steps = append(steps, coverTerm{[]int32{m}, f.Prims[m].Op, f.Prims[m].K})
	}
	equals = len(steps)
	if o.Separate {
		return steps, body, equals
	}
	rest, at := mainSteps(f, nil, g)
	for n, s := range rest {
		switch {
		case n == at || n < at && s.op != "union":
			continue
		case n < at:
			// What came before the group blends with it over the group's k.
			s.k = o.K
		}
		steps = append(steps, s)
	}
	return steps, body, equals
}

// fuse lets body n of a cover, the solid s of members, lie on the surface its parts make together: it runs on over the swells of the body, lies on the fillets of the other parts and stops where those leave it. others are the sculpt's solids, one for each primitive, and solids the cover's bodies.
func (cf *coverFuse) fuse(n int, b *scenesculpt.CoverBody, s *coverSolid, members []int32, g int32, whole bool, solids, others []*coverSolid) {
	f := s.f
	steps, body, equals := coverSteps(f, members, g, whole)
	blends := func(k int) float64 {
		if k < body {
			return steps[body].k
		}
		return steps[k].k
	}
	part := func(k int) *coverSolid {
		o := &coverSolid{f: f, terms: []coverTerm{{members: steps[k].members}}}
		o.bound()
		return o
	}
	var given []int32
	if n < len(cf.plans) {
		given = cf.plans[n].Over
	}
	over := []int32{}
	swell := make([]bool, len(steps))
	for k := range steps {
		st := &steps[k]
		if k == body || k >= equals || st.op != "union" || blends(k) <= 0 || slices.ContainsFunc(solids, func(o *coverSolid) bool { return slices.Contains(o.terms[0].members, st.members[0]) }) {
			continue
		}
		if cf.plans != nil {
			swell[k] = slices.Contains(given, st.members[0])
		} else {
			swell[k] = s.swells(part(k), blends(k))
		}
		if swell[k] {
			over = append(over, st.members...)
		}
	}
	cf.over = append(cf.over, over)
	cuts := func(op string) bool { return op == "subtract" || op == "intersect" }
	// join folds the body, its swells and the other parts that keep says, with the cuts after the first of them.
	join := func(keep func(k int) bool) []coverTerm {
		var out []coverTerm
		for k, st := range steps {
			if k == body || swell[k] || st.op == "union" && keep(k) || cuts(st.op) && len(out) > 0 {
				out = append(out, st)
			}
		}
		return out
	}
	if len(over) > 0 {
		s.terms = join(func(int) bool { return false })
		s.bound()
		b.Lo, b.Hi = s.lo, s.hi
		s.divide(boxSpan(s.lo, s.hi) / 48)
	}
	var near []*coverSolid
	var bend []float64
	all := &coverSolid{f: f}
	all.terms = join(func(k int) bool {
		kb := blends(k)
		o := part(k)
		for c := range 3 {
			if kb <= 0 || o.lo[c]-kb > s.hi[c] || s.lo[c] > o.hi[c]+kb {
				return false
			}
		}
		near, bend = append(near, o), append(bend, kb)
		return true
	})
	if len(near) > 0 {
		tol := 1e-4 * boxSpan(s.lo, s.hi)
		all.divide(boxSpan(s.lo, s.hi) / 48)
		b.Seat = func(p [3]float64) [3]float64 {
			v := all.dist(p)
			if v > -tol {
				return p
			}
			top := 0.0
			for k, o := range near {
				if seatRise*bend[k] > top && o.dist(p) < bend[k] {
					top = seatRise * bend[k]
				}
			}
			if top == 0 {
				return p
			}
			out := s.normal(p, tol)
			up := 0.0
			for range 64 {
				up = math.Min(up+math.Max(-v, .02*top), top)
				if v = all.dist(scenecore1.Add3(p, scenesculpt.Scale3(out, up))); up >= top || v > -tol {
					break
				}
			}
			return scenecore1.Add3(p, scenesculpt.Scale3(out, up))
		}
		b.Over = all.dist
	}
	b.Blocked = func(p [3]float64) bool {
		for k, o := range solids {
			if k != n && o.contains(p) {
				return true
			}
		}
		for _, o := range others {
			if m := o.terms[0].members[0]; !slices.Contains(over, m) && o.contains(p) {
				if cf.lost == nil {
					cf.lost = map[int32]int{}
				}
				cf.lost[m]++
				return true
			}
		}
		return false
	}
}

// boxSpan is the length of the diagonal of the box from lo to hi.
func boxSpan(lo, hi [3]float64) float64 { return scenesculpt.Dist3(lo, hi) }

// normal is the way out of the solid at p, read over the step h.
func (c *coverSolid) normal(p [3]float64, h float64) [3]float64 {
	var g [3]float64
	for k := range 3 {
		q, r := p, p
		q[k] += h
		r[k] -= h
		g[k] = c.dist(q) - c.dist(r)
	}
	return scenesculpt.Unit3(g)
}

// swells reports whether o, which blends into the body c over k, is a swell of it rather than a limb on it: it looks like the body, its blend is at least half as deep as it stands out, and next to none of it is steep. The feathers of a bird run on over its shoulder and leave its legs free.
func (c *coverSolid) swells(o *coverSolid, k float64) bool {
	if c.half {
		ax := pairAxis(c.f.Prims, c.terms[0].members)
		if pairAxis(c.f.Prims, o.terms[0].members) != ax || (c.lo[ax]+c.hi[ax])*(o.lo[ax]+o.hi[ax]) <= 0 {
			return false
		}
	}
	own := &c.f.Prims[c.terms[0].members[0]]
	span := boxSpan(c.lo, c.hi)
	out, steep := 0, 0
	for _, m := range o.terms[0].members {
		cp := &c.f.Prims[m]
		if cp.Op != "union" {
			continue
		}
		if cp.Mat != own.Mat || cp.Color != own.Color || (cp.Tint == nil) != (own.Tint == nil) {
			// It is meant to be seen.
			return false
		}
		lo, hi := scenesculpt.PrimBounds(cp)
		mid, reach := scenesculpt.Scale3(scenecore1.Add3(lo, hi), .5), boxSpan(lo, hi)
		one := &coverSolid{f: c.f, terms: []coverTerm{{members: []int32{m}}}, half: true}
		for n := range swellRays {
			// Points of a spiral, evenly spread over the sphere.
			y := 1 - (2*float64(n)+1)/swellRays
			sin, cos := math.Sincos(float64(n) * math.Pi * (3 - math.Sqrt(5)))
			r := math.Sqrt(1 - y*y)
			d := [3]float64{r * cos, y, r * sin}
			p, ok := scenesculpt.CoverTrace(one.dist, scenecore1.Add3(mid, scenesculpt.Scale3(d, reach)), scenesculpt.Scale3(d, -1), reach)
			if !ok {
				continue
			}
			h := c.dist(p)
			if h <= 0 {
				continue
			}
			if h*swellBlend > k {
				return false
			}
			out++
			if scenecore3.Dot3(one.normal(p, 1e-4*reach), c.normal(p, 1e-4*span)) < swellFlat {
				steep++
			}
		}
	}
	return out > 0 && float64(steep) <= swellSteep*float64(out)
}

// laidCover is a cover whose plates stand in the sculpt: src is its primitive, on the name of its body and solid the separate group the body is part of, -1 for the main solid.
type laidCover struct {
	src   int
	on    string
	solid int32
	fuse  *coverFuse
	plans []scenesculpt.CoverPlan
}

// laid is the cover of primitive src, whose plates stand on the primitives on, or on group g when that is not negative, as plans say; each plan is given the swells its body took in.
func (cf *coverFuse) laid(src int, name string, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, on []int32, g int32, plans []scenesculpt.CoverPlan) laidCover {
	for k := range plans {
		plans[k].Over = cf.over[k]
	}
	if g >= 0 {
		on = groups[g].Members
	}
	return laidCover{src: src, on: strings.TrimSpace(name), solid: surfaceOf(prims, groups, on[0]), fuse: cf, plans: plans}
}

// surfaceOf is the separate group primitive m is part of, -1 for the main solid.
func surfaceOf(prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, m int32) int32 {
	if g := prims[m].Group; g >= 0 && groups[g].Separate {
		return g
	}
	return -1
}

// coverNotes says where the plates of covers were lost: left out inside the parts their body stands among, which may be meant, or buried by parts that came after them, which is not. srcs gives the authored index of each primitive and names the names of those.
func coverNotes(covers []laidCover, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, srcs []int, names []string) []scenesculpt.SculptNote {
	f := &SculptField{Prims: prims, Groups: groups, noDetail: true}
	var notes []scenesculpt.SculptNote
	for _, c := range covers {
		note := func(why, fix string) {
			key := loaderr.Path("primitives", c.src)
			notes = append(notes, scenesculpt.SculptNote{Src: c.src, Code: diag.CodeSculptCoverHidden, Field: key + ".cover.on", Key: key, Why: why, Fix: fix})
		}
		laid, gone := 0, 0
		for k := range c.plans {
			laid += len(c.plans[k].Keep)
		}
		for _, n := range c.fuse.lost {
			gone += n
		}
		if float64(gone) >= coverLost*float64(laid) {
			note(fmt.Sprintf("%d of the cover's %d pieces would lie inside %s, so they were left out", gone, laid, hiders(c.fuse.lost, srcs, names)),
				fmt.Sprintf("leave it where those parts should stay bare; to cover them too, put them in one group with %s and name the group", c.on))
		}
		last, shown := -1, 0
		for i := range prims {
			if prims[i].Plate && srcs[i] == c.src {
				last, shown = i, shown+1
			}
		}
		var after []*coverSolid
		for i := last + 1; i < len(prims); i++ {
			if cp := &prims[i]; cp.Op == "union" && !cp.Plate && surfaceOf(prims, groups, int32(i)) == c.solid && (cp.Group < 0 || groups[cp.Group].Op == "union") {
				after = append(after, coverSolidOf(f, []int32{int32(i)}, cp.Group, false))
			}
		}
		if len(after) == 0 {
			continue
		}
		buried, by := 0, map[int32]int{}
		for i := range prims[:last+1] {
			cp := &prims[i]
			if !cp.Plate || srcs[i] != c.src {
				continue
			}
			p := scenesculpt.PlateFace(cp)
			if k := slices.IndexFunc(after, func(o *coverSolid) bool { return o.contains(p) }); k >= 0 {
				buried++
				by[after[k].terms[0].members[0]]++
			}
		}
		if buried > 0 && float64(buried) >= coverSunk*float64(shown) {
			note(fmt.Sprintf("%d of the cover's %d pieces are buried in %s, written after it", buried, shown, hiders(by, srcs, names)),
				"move the cover below those parts in the file, so that it lies on the body they make together")
		}
	}
	return notes
}

// hiders names the parts of count, by primitive, the one that hides the most first, at most three of them.
func hiders(count map[int32]int, srcs []int, names []string) string {
	sum := map[string]int{}
	var order []string
	for _, m := range slices.Sorted(maps.Keys(count)) {
		name := names[srcs[m]]
		if name == "" {
			name = loaderr.Path("primitives", srcs[m])
		}
		if sum[name] == 0 {
			order = append(order, name)
		}
		sum[name] += count[m]
	}
	slices.SortStableFunc(order, func(a, b string) int { return sum[b] - sum[a] })
	n := len(order)
	switch {
	case n > 3:
		return fmt.Sprintf("%s and %d more", strings.Join(order[:3], ", "), n-3)
	case n > 1:
		return strings.Join(order[:n-1], ", ") + " and " + order[n-1]
	}
	return strings.Join(order, "")
}

// The grid of a cover's plate that is a shell of its own.
const (
	// pieceMinRes and pieceMaxRes are the least resolution it is sampled at, which draws its outline round, and the most.
	pieceMinRes, pieceMaxRes = 48, 160
	// pieceVoxels is how many voxels it has across its thickness and across the finest relief of its surface: with fewer its two sides run into each other where it is bent.
	pieceVoxels = 2.5
)

// pieceRes is the resolution that cp is sampled at as a shell of its own: what a cover's plate needs across its thickness, and res, its group's, for anything else. That is written for the group's largest members: at it hundreds of plates a few centimetres long would take more triangles than all of the sculpt has, or the plates would be too coarse to close. A draft's res is never passed.
func pieceRes(cp *scenesculpt.CompiledPrim, res int, draft bool) int {
	if !cp.Plate {
		return res
	}
	fine := scenesculpt.PrimThickness(cp)
	if d := cp.Detail; d != nil {
		for i := range d.Layers {
			if l := &d.Layers[i]; !l.Normal {
				fine = min(fine, l.Finest())
			}
		}
	}
	lo, hi := scenesculpt.PrimBounds(cp)
	long := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	need := pieceMinRes
	for ; need < pieceMaxRes; need++ {
		if _, voxel := scenesculpt.SculptPadVoxel(long, cp.K, need); voxel*pieceVoxels <= fine {
			break
		}
	}
	if draft {
		need = min(need, res)
	}
	return need
}

// groundSolid is what a layer lies on and a planted repeat stands on: the surfaces name lists, or the main solid for none, each whole, as its parts make it together. skip tells the primitives that are no part of it.
type groundSolid struct {
	surfaces []*coverSolid
	lo, hi   [3]float64
	// k is how far two surfaces melt together in it, so that a layer over both runs across the gap between them.
	k float64
	// under are the primitives it is made of.
	under []int32
}

// groundOf resolves the comma-separated names of parts and groups at field for a what in primitive src.
func groundOf(doc *scenesculpt.SculptDoc, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, src int, srcs []int, groupByName map[string]int, names, what, field string, skip func(m int32) bool) (*groundSolid, error) {
	f := &SculptField{Prims: prims[:len(prims):len(prims)], Groups: slices.Clone(groups), noDetail: true}
	var tags []int32
	// plates are those of the covers of the main solid that are named; those of a separate group are part of its ground.
	var plates []int32
	if strings.TrimSpace(names) == "" {
		tags = []int32{-1}
	} else {
		for name := range strings.SplitSeq(names, ",") {
			on, g, err := scenesculpt.BodyTarget(doc, field, name, what, src, srcs, groupByName)
			if err != nil {
				return nil, err
			}
			tag := int32(g)
			if g < 0 {
				if tag = surfaceOf(prims, groups, on[0]); tag < 0 {
					plates = append(plates, slices.DeleteFunc(slices.Clone(on), func(m int32) bool { return !prims[m].Plate })...)
				}
			} else if !groups[g].Separate {
				tag = -1
			}
			if !slices.Contains(tags, tag) {
				tags = append(tags, tag)
			}
		}
	}
	out := &groundSolid{lo: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, hi: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	for _, tag := range tags {
		var steps []coverTerm
		if tag < 0 {
			steps, _ = mainSteps(f, nil, -1)
		} else {
			for _, m := range groups[tag].Members {
				if prims[m].Op != "paint" {
					steps = append(steps, coverTerm{[]int32{m}, prims[m].Op, prims[m].K})
				}
			}
		}
		if tag < 0 {
			for _, m := range plates {
				steps = append(steps, coverTerm{[]int32{m}, prims[m].Op, prims[m].K})
			}
		}
		for k := range steps {
			if skip != nil {
				steps[k].members = slices.DeleteFunc(slices.Clone(steps[k].members), skip)
			}
		}
		steps = slices.DeleteFunc(steps, func(s coverTerm) bool { return len(s.members) == 0 })
		// What only cuts has nothing to cut before the first solid.
		for len(steps) > 0 && steps[0].op != "union" {
			steps = steps[1:]
		}
		if len(steps) == 0 {
			if tag < 0 {
				return nil, scenesculpt.SculptFieldErrFix(field, "write the "+what+" after the part it lies on, and name that part", "nothing of the main solid is built before this %s", what)
			}
			return nil, scenesculpt.SculptFieldErrFix(field, "move the "+what+" after the group's members", "group %q has no members before this %s", groups[tag].Name, what)
		}
		s := &coverSolid{f: f, terms: steps}
		s.bound()
		s.divide(boxSpan(s.lo, s.hi) / 96)
		for k := range 3 {
			out.lo[k], out.hi[k] = min(out.lo[k], s.lo[k]), max(out.hi[k], s.hi[k])
		}
		for _, m := range s.solids() {
			if prims[m].Op == "union" {
				out.under = append(out.under, m)
			}
		}
		out.surfaces = append(out.surfaces, s)
	}
	return out, nil
}

func (g *groundSolid) dist(p [3]float64) float64 {
	d := g.surfaces[0].dist(p)
	for _, s := range g.surfaces[1:] {
		d = scenesculpt.SculptCombine(d, s.dist(p), "union", g.k)
	}
	return d
}

// over is the same ground read from prims.
func (g *groundSolid) over(prims []scenesculpt.CompiledPrim) *groundSolid {
	out := *g
	out.surfaces = make([]*coverSolid, len(g.surfaces))
	for k, s := range g.surfaces {
		c, f := *s, *s.f
		f.Prims, c.f = prims, &f
		c.divide(boxSpan(s.lo, s.hi) / 96)
		out.surfaces[k] = &c
	}
	return &out
}

// How a planted copy finds its ground.
const (
	// plantSteps is how many steps the line through its place is looked at in.
	plantSteps = 512
	// plantSide is how many times farther up or down than the nearest ground the ground over or under it may be and still be meant.
	plantSide = 2.5
	// plantUp is the least the ground over or under it faces up, and the most the nearest may face down while there is any over or under it.
	plantUp = .2
)

// plant is the point of the ground a copy placed at p stands on: the one right over or under it, or the nearest where that is much nearer, as on a steep side.
func (g *groundSolid) plant(p [3]float64) ([3]float64, bool) {
	span := boxSpan(g.lo, g.hi)
	height := func(y float64) float64 { return g.dist([3]float64{p[0], y, p[2]}) }
	lo, hi := g.lo[1]-1e-3*span, g.hi[1]+1e-3*span
	found, best := false, [3]float64{}
	// From the top down, a surface that faces up is where the distance turns negative.
	a, da := hi, height(hi)
	for n := 1; n <= plantSteps; n++ {
		b := hi + (lo-hi)*float64(n)/plantSteps
		db := height(b)
		if da > 0 && db <= 0 {
			out, in := a, b
			for range 40 {
				if mid := (out + in) / 2; height(mid) > 0 {
					out = mid
				} else {
					in = mid
				}
			}
			if !found || math.Abs(in-p[1]) < math.Abs(best[1]-p[1]) {
				q := [3]float64{p[0], in, p[2]}
				if g.normal(q, 1e-5*span)[1] > plantUp {
					found, best = true, q
				}
			}
		}
		a, da = b, db
	}
	q := p
	for range 64 {
		d := g.dist(q)
		if math.Abs(d) < 1e-7*span {
			break
		}
		n, steep := g.slope(q, 1e-5*span)
		if n == [3]float64{} {
			n = [3]float64{0, 1, 0}
		}
		// Where a layer dives under at its edge, its distance changes by more than the way gone.
		q = scenecore1.Add3(q, scenesculpt.Scale3(n, -d/max(steep, 1)))
	}
	near := math.Abs(g.dist(q)) < 1e-3*span
	if found && (!near || g.normal(q, 1e-5*span)[1] < -plantUp || math.Abs(best[1]-p[1]) <= plantSide*scenesculpt.Dist3(p, q)+1e-3*span) {
		return best, true
	}
	return q, near
}

// A copy whose ground tips by more than plantLevel radians leans out of it by the rest, up to plantLean, as what grows on a bank does, so that its foot goes into the ground rather than down along it.
const plantLevel, plantLean = .72, .9

// lean is the turn of a copy that stands on the ground at q, and false where that is level enough to stand upright.
func (g *groundSolid) lean(q [3]float64) ([3][3]float64, bool) {
	// The step is a wide one, so that the slope counts and not the tuft or the dent a copy stands on.
	n := g.normal(q, .015*boxSpan(g.lo, g.hi))
	tip, side := math.Acos(max(-1, min(n[1], 1))), math.Hypot(n[0], n[2])
	if tip <= plantLevel || n[1] < -.5 || side < 1e-9 {
		return [3][3]float64{}, false
	}
	sin, cos := math.Sincos(min(tip-plantLevel, plantLean))
	return scenesculpt.TurnOnto([3]float64{0, 1, 0}, [3]float64{sin * n[0] / side, cos, sin * n[2] / side}), true
}

// normal is the way out of the ground at p, read over the step h.
func (g *groundSolid) normal(p [3]float64, h float64) [3]float64 {
	n, _ := g.slope(p, h)
	return n
}

// slope is the normal at p and how fast the distance grows that way.
func (g *groundSolid) slope(p [3]float64, h float64) ([3]float64, float64) {
	var n [3]float64
	for k := range 3 {
		q, r := p, p
		q[k] += h
		r[k] -= h
		n[k] = g.dist(q) - g.dist(r)
	}
	return scenesculpt.Unit3(n), scenesculpt.Norm3(n) / (2 * h)
}

// planter stands the copies of repeats with an on on their ground. Every primitive with the same on finds the same ground, without any of those that stand on something, so the parts of a flower written with the same places stay together.
type planter struct {
	grounds map[string]*groundSolid
	planted map[int]bool
}

// stand moves the copy e of primitive e.Src onto the ground its repeat names.
func (pl *planter) stand(doc *scenesculpt.SculptDoc, e *scenesculpt.ExpandedPrim, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, srcs []int, groupByName map[string]int) error {
	field := loaderr.Path("primitives", e.Src, "repeat", "on")
	if pl.grounds == nil {
		pl.grounds, pl.planted = map[string]*groundSolid{}, map[int]bool{}
		for i := range doc.Primitives {
			if r := doc.Primitives[i].Repeat; r != nil && strings.TrimSpace(r.On) != "" {
				pl.planted[i] = true
			}
		}
	}
	g := pl.grounds[e.On]
	if g == nil {
		var err error
		if g, err = groundOf(doc, prims, groups, e.Src, srcs, groupByName, e.On, "repeat", field, func(m int32) bool { return pl.planted[srcs[m]] }); err != nil {
			return err
		}
		pl.grounds[e.On] = g
	}
	at := e.Xf.Point([3]float64{})
	q, ok := g.plant(at)
	if !ok {
		return scenesculpt.SculptFieldErrFix(field, "give the copy a place nearer to it", "copy %d finds no surface of %s near %s", e.J, e.On, scenesculpt.FmtVec3(at))
	}
	turn, leans := g.lean(q)
	if !leans {
		e.Xf = e.Xf.Stood(q, nil)
	} else {
		e.Xf = e.Xf.Stood(q, &turn)
	}
	return nil
}

// layCoat lays the layer p over the ground its on names, the main solid by default.
func layCoat(cp *scenesculpt.CompiledPrim, doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive, xf *scenesculpt.RepeatXform, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, srcs []int, src int, groupByName map[string]int, field func(parts ...any) string, op string) error {
	if op != "union" {
		return scenesculpt.SculptFieldErrFix(field("op"), "drop op, or paint with an ellipsoid of the same pos and radii to only colour the body", "a layer lies over a body, so it is not a %s", op)
	}
	for _, k := range []struct {
		key string
		set bool
	}{
		{"snap", p.Snap != nil}, {"radius", p.Radius != 0}, {"size", p.Size != [3]float64{}}, {"a", p.A != [3]float64{}}, {"b", p.B != [3]float64{}}, {"tubeRadius", p.TubeRadius != 0}, {"roll", p.Roll != 0}, {"trim", p.Trim != nil}, {"ornament", p.Ornament != nil}, {"lobes", p.Lobes != nil},
	} {
		if k.set {
			return scenesculpt.SculptFieldErrFix(field(k.key), "drop "+k.key+": its body, pos, radii, rot, thickness and ragged give a layer its shape", "a layer takes no %s", k.key)
		}
	}
	if err := scenesculpt.CheckFinite(field("thickness"), p.Thickness); err != nil {
		return err
	}
	ragged := 1.0
	if p.Ragged != nil {
		if err := scenesculpt.CheckFinite(field("ragged"), *p.Ragged); err != nil {
			return err
		}
		ragged = *p.Ragged
	}
	g, err := groundOf(doc, prims, groups, src, srcs, groupByName, p.On, "layer", field("on"), nil)
	if err != nil {
		return err
	}
	pos, rot, scale := p.Pos, scenesculpt.SculptRotation(p.Rot), 1.0
	if xf != nil {
		pos, scale = xf.Point(pos), xf.InternalLength(1)
		if xf.Geom && xf.Rotated {
			rot = scenesculpt.MulMat3(xf.R, rot)
		}
	}
	g.k = 2 * p.Thickness * scale
	lay, err := scenelay.NewCoat(g.dist, g.lo, g.hi, pos, rot, scenesculpt.Scale3(p.Radii, scale), p.Thickness*scale, ragged, uint64(doc.Seed)*64+uint64(src))
	if err != nil {
		if le, ok := errors.AsType[*scenelay.Error](err); ok {
			return scenesculpt.SculptFieldErrFix(field(le.Key), le.Fix, "%s", le.Msg)
		}
		return err
	}
	cp.Pos, cp.Rotated, cp.Rot, cp.Lay = pos, true, rot, lay
	lo, hi := lay.Bounds()
	for _, m := range g.under {
		a, b := scenesculpt.PrimBounds(&prims[m])
		near := true
		for k := range 3 {
			if prims[m].MirrorAxis != "" && scenesculpt.AxisIdx(prims[m].MirrorAxis) == k {
				a[k], b[k] = min(a[k], -b[k]), max(b[k], -a[k])
			}
			near = near && a[k] <= hi[k] && b[k] >= lo[k]
		}
		if near {
			cp.Under = append(cp.Under, m)
		}
	}
	cp.Relay = func(prims []scenesculpt.CompiledPrim) scenelay.Layer { return lay.Over(g.over(prims).dist) }
	return nil
}

// coatFringe is the paint that draws the fringe of the layer cp on what it lies on, or nil without one. It is in no group, as a paint outside the groups colours the separate ones too.
func coatFringe(cp *scenesculpt.CompiledPrim) *scenesculpt.CompiledPrim {
	coat, ok := cp.Lay.(*scenelay.Coat)
	if !ok || coat.Fringe() == nil {
		return nil
	}
	fringe := coat.Fringe()
	paint := *cp
	paint.Op, paint.Group, paint.Lay, paint.Cb, paint.K = "paint", -1, fringe, fringe.Soft(), 0
	paint.Paints, paint.Kept, paint.Weighs, paint.Bone, paint.MirrorBone = true, true, false, -1, -1
	paint.OwnCB, paint.Detail, paint.Pairs = false, nil, nil
	relay := cp.Relay
	paint.Relay = func(prims []scenesculpt.CompiledPrim) scenelay.Layer {
		return relay(prims).(*scenelay.Coat).Fringe()
	}
	return &paint
}

// A small upright part that stands on something.
const (
	// stemLong is the most of the model's diagonal it is long, and stemThin how many times longer than its radius it is at least.
	stemLong, stemThin = .2, 3
	// stemUpright is the least its top is over its foot, of its length.
	stemUpright = .6
	// stemTouch is how many of its radii from its axis another part still touches it, and stemRest how many that part may be from the point as far past its foot, which it is under a foot that rests on it and not beside one that hangs along a steep side.
	stemTouch, stemRest = 1.15, .35
)

// stem is the lower and the upper end of cp with their radii, or ok false for what is no upright capsule or tube.
func stem(cp *scenesculpt.CompiledPrim) (foot, top [3]float64, rf, rt float64, ok bool) {
	switch {
	case cp.Op != "union" || cp.Plate || cp.Ride != nil:
		return foot, top, 0, 0, false
	case cp.Shape == "capsule":
		foot, top, rf, rt = cp.A, cp.B, cp.R1, cp.R2
	case cp.Tube != nil && !cp.Tube.Closed && len(cp.Tube.Segs) > 0:
		a, b := &cp.Tube.Segs[0], &cp.Tube.Segs[len(cp.Tube.Segs)-1]
		foot, top, rf, rt = a.A, b.B, a.Ra+a.Wa, b.Rb+b.Wb
	default:
		return foot, top, 0, 0, false
	}
	if foot[1] > top[1] {
		foot, top, rf, rt = top, foot, rt, rf
	}
	long := scenesculpt.Dist3(foot, top)
	return foot, top, rf, rt, long >= stemThin*max(rf, rt) && top[1]-foot[1] >= stemUpright*long
}

// footNotes names the small upright parts, such as the stems of flowers, whose foot hangs in the air: it touches nothing, and nothing holds their upper half, as it does a pendant's, or what they carry.
func footNotes(doc *scenesculpt.SculptDoc, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, srcs []int, paths, names []string) []scenesculpt.SculptNote {
	f := &SculptField{Prims: prims, Groups: groups, noDetail: true}
	type box struct{ lo, hi [3]float64 }
	boxes := make([]box, len(prims))
	all := box{[3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	solid := func(i int) bool {
		return prims[i].Op == "union" && (prims[i].Group < 0 || groups[prims[i].Group].Op == "union")
	}
	for i := range prims {
		if !solid(i) {
			continue
		}
		b := &boxes[i]
		b.lo, b.hi = scenesculpt.PrimBounds(&prims[i])
		if prims[i].MirrorAxis != "" {
			ax := scenesculpt.AxisIdx(prims[i].MirrorAxis)
			b.lo[ax], b.hi[ax] = min(b.lo[ax], -b.hi[ax]), max(b.hi[ax], -b.lo[ax])
		}
		for k := range 3 {
			all.lo[k], all.hi[k] = min(all.lo[k], b.lo[k]), max(all.hi[k], b.hi[k])
		}
	}
	span := boxSpan(all.lo, all.hi)
	// touching lists the primitives within r of p that keep allows.
	touching := func(p [3]float64, r float64, keep func(i int) bool) (out []int) {
		for i := range prims {
			if !solid(i) || !keep(i) {
				continue
			}
			b := &boxes[i]
			if p[0] < b.lo[0]-r || p[0] > b.hi[0]+r || p[1] < b.lo[1]-r || p[1] > b.hi[1]+r || p[2] < b.lo[2]-r || p[2] > b.hi[2]+r {
				continue
			}
			if f.PrimDistanceOf(i, nil, p[0], p[1], p[2]) <= r {
				out = append(out, i)
			}
		}
		return out
	}
	type found struct {
		copies []int
		total  int
		first  int
	}
	hang := map[int]*found{}
	var order []int
	for i := range prims {
		cp, src := &prims[i], srcs[i]
		p := &doc.Primitives[src]
		if !solid(i) || surfaceOf(prims, groups, int32(i)) < 0 || p.Cover != nil || p.Strands != nil || p.Locks != nil || p.Ribs != nil || len(doc.Groups[cp.Group].Deform) > 0 {
			continue
		}
		foot, top, rf, rt, ok := stem(cp)
		if !ok || scenesculpt.Dist3(foot, top) > stemLong*span {
			continue
		}
		h := hang[src]
		if h == nil {
			h = &found{first: i}
			hang[src], order = h, append(order, src)
		}
		h.total++
		down := scenesculpt.Scale3(scenesculpt.Unit3([3]float64{foot[0] - top[0], foot[1] - top[1], foot[2] - top[2]}), stemTouch*rf)
		if foot[1]-rf <= all.lo[1]+.01*span || len(touching(scenecore1.Add3(foot, down), stemRest*rf, func(k int) bool { return k != i })) > 0 {
			continue
		}
		// What it carries touches its top and is of its group; anything else there holds it.
		carried, held := map[int]bool{i: true}, false
		for n := range 4 {
			t := .5 + .5*float64(n)/3
			at := scenecore1.Add3(foot, scenesculpt.Scale3([3]float64{top[0] - foot[0], top[1] - foot[1], top[2] - foot[2]}, t))
			for _, k := range touching(at, stemTouch*(rf+(rt-rf)*t), func(k int) bool { return !carried[k] }) {
				held = held || prims[k].Group != cp.Group
				carried[k] = true
			}
		}
		for k := range carried {
			if held || k == i {
				continue
			}
			b := &boxes[k]
			mid := scenesculpt.Scale3(scenecore1.Add3(b.lo, b.hi), .5)
			held = held || len(touching(mid, max(b.hi[0]-b.lo[0], b.hi[2]-b.lo[2])/2, func(m int) bool { return !carried[m] && prims[m].Group != cp.Group })) > 0
		}
		if r := p.Repeat; held || len(carried) == 1 && (r == nil || r.At == nil && r.Along == nil) {
			continue
		}
		h.copies = append(h.copies, i)
	}
	var notes []scenesculpt.SculptNote
	for _, src := range order {
		h := hang[src]
		if len(h.copies) == 0 {
			continue
		}
		// The nearest part says what it was meant to stand on.
		near, gap := -1, math.Inf(1)
		var rf float64
		for _, c := range h.copies {
			foot, _, r, _, _ := stem(&prims[c])
			for i := range prims {
				if solid(i) && prims[i].Group != prims[h.first].Group {
					if d := f.PrimDistanceOf(i, nil, foot[0], foot[1], foot[2]) - r; d < gap {
						near, gap, rf = i, d, r
					}
				}
			}
		}
		key := loaderr.Path("primitives", src)
		what := "its foot hangs in the air"
		if r := doc.Primitives[src].Repeat; r != nil {
			var list []string
			for _, i := range h.copies {
				list = append(list, paths[i][strings.LastIndexByte(paths[i], '#')+1:])
			}
			if len(list) > 6 {
				list = append(list[:6], "...")
			}
			which := "copies"
			if len(list) == 1 {
				which = "copy"
			}
			what = fmt.Sprintf("the foot of %d of its %d copies hangs in the air, %s %s", len(h.copies), h.total, which, strings.Join(list, ", "))
		}
		fix := "move it until its lower end is inside the part it stands on"
		if near >= 0 {
			name := names[srcs[near]]
			if g := prims[near].Group; g >= 0 {
				name = groups[g].Name
			}
			if name != "" {
				if gap > .1*rf {
					what += fmt.Sprintf(", %.2g m from %s", gap, name)
				} else {
					what += ", beside " + name
				}
				switch r := doc.Primitives[src].Repeat; {
				case r != nil && strings.TrimSpace(r.On) != "":
					fix = "start it a little below y 0, which is where its ground is"
				case r != nil && (r.At != nil || r.Along != nil):
					fix = fmt.Sprintf("add on: %s to its repeat and to those of the parts that go with it, which stands every copy on that, and start the part a little below y 0", name)
				}
			}
		}
		notes = append(notes, scenesculpt.SculptNote{Src: src, Code: diag.CodeSculptFootFloats, Field: key, Key: key, Why: what, Fix: fix})
	}
	return notes
}
