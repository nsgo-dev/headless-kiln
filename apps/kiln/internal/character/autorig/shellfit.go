package autorig

import (
	"math"
	"slices"
	"strings"
)

const (
	// shortShaft is how far a boot must rise over the foot, in widths of its shaft, for it to bend at the ankle: a shorter one is all foot, and would crumple there.
	shortShaft = 1.2
	// moveLeast is how far, as a share of the height, what the solids show of a joint must lie from where the fit put it to move it.
	moveLeast = 0.012
	// handMost is the most a hand measures from corner to corner of its box, as a share of the height: a thick glove with its cuff and thumb gets near it, an arm in one solid with its hand goes past.
	handMost = 0.36
	// sleeveMost is the most of a glove that is mostly forearm to the fit that may lie in the sleeve for where the two meet to be the wrist.
	sleeveMost = 0.3
)

// match finds which solid holds which bone.
func (d *dressed) match(bones []Bone) {
	d.jointed = matchPieces(d.pieceMesh, bones)
	d.bone = map[string]int{}
	for b, bn := range bones {
		d.bone[bn.Name] = b
	}
	d.legRound = make([]bool, len(d.pieces))
	for i := range d.pieces {
		// The body findBody found has nothing between its shins, though its boots may touch.
		d.legRound[i] = i != d.body && d.roundBothLegs(i)
	}
	// What has sleeves over the arms bends with them and is no mere cover of the body.
	for i := range d.pieces {
		if i != d.body && d.share[i][d.bone["LeftUpperArm"]] >= ownShare && d.share[i][d.bone["RightUpperArm"]] >= ownShare {
			d.whole = false
		}
	}
	d.own = make([]int, len(bones))
	for b := range bones {
		d.own[b] = d.ownerOf(b)
	}
	d.pairOwners()
}

// pairOwners gives the bones of the right side the mirror images of the left's owners, or the other way round where those hold more: a hair's breadth in a wrist's place must not make one hand's bone the hand's and the other the cuff's.
func (d *dressed) pairOwners() {
	for b, bn := range d.bones {
		rest, ok := strings.CutPrefix(bn.Name, "Left")
		if !ok {
			continue
		}
		m, ok := d.bone["Right"+rest]
		if !ok {
			continue
		}
		o, q := d.own[b], d.own[m]
		if o < 0 || q < 0 || d.twin[o] == q || d.twin[o] < 0 || d.twin[q] < 0 {
			continue
		}
		if d.share[o][b]+d.share[d.twin[o]][m] >= d.share[q][m]+d.share[d.twin[q]][b] {
			d.own[m] = d.twin[o]
		} else {
			d.own[b] = d.twin[q]
		}
	}
}

// worn reports a piece its name says is worn on, carried by or stuck to another.
func (d *dressed) worn(i int) bool {
	switch d.kind[i] {
	case partBelt, partPack, partBand, partPlate, partHeld, partCape:
		return true
	case partHead:
		return d.cover[i]
	}
	return false
}

// ownerOf is the solid that bone b runs through: the one holding the most of it, and of two that hold about as much, as a sleeve and the arm in it, the slimmer; the whole body before all that is worn on it; not one that goes round both legs for a leg's bone, nor something worn while anything else holds the bone. -1 for none.
func (d *dressed) ownerOf(b int) int {
	name := d.bones[b].Name
	if d.whole && d.share[d.body][b] >= ownShare {
		return d.body
	}
	if name == "Head" && d.head >= 0 && d.share[d.head][b] >= ownShare {
		return d.head
	}
	leg := name == "LeftUpperLeg" || name == "LeftLowerLeg" || name == "RightUpperLeg" || name == "RightLowerLeg"
	best := -1
	better := func(i, than int) bool {
		if wi, wt := d.worn(i), d.worn(than); wi != wt {
			return wt
		}
		if s, t := d.share[i][b], d.share[than][b]; math.Abs(s-t) > 0.15 {
			return s > t
		}
		return d.across(i) < d.across(than)
	}
	for i := range d.pieces {
		if d.share[i][b] < ownShare || leg && d.legRound[i] {
			continue
		}
		if best < 0 || better(i, best) {
			best = i
		}
	}
	return best
}

func (d *dressed) across(i int) float64 {
	return length(sub(d.pieces[i].Max, d.pieces[i].Min))
}

// roundBothLegs reports whether piece i, where it ends below the hips, goes round the two legs together, as a skirt, a robe or a short tunic's hem does: the place between the legs there lies in the piece or has the piece all round it.
func (d *dressed) roundBothLegs(i int) bool {
	p := &d.pieces[i]
	l, r := d.bones[d.bone["LeftUpperLeg"]], d.bones[d.bone["RightUpperLeg"]]
	hip, foot := (l.Head[1]+r.Head[1])/2, d.bones[d.bone["LeftFoot"]].Head[1]
	if p.Min[1] > hip || p.Max[1] < hip {
		return false
	}
	y := p.Min[1] + 0.15*(hip-p.Min[1])
	if y < foot {
		return false
	}
	at := lerp(l.Head, r.Head, 0.5)
	knee := lerp(l.Tail, r.Tail, 0.5)
	if y < hip && hip > knee[1] {
		at = lerp(at, knee, math.Min((hip-y)/(hip-knee[1]), 1))
	}
	at[1] = y
	if d.surf.inside(i, at) {
		return true
	}
	round := 0
	const rays = 12
	for k := range rays {
		s, c := math.Sincos(2 * math.Pi * (float64(k) + 0.37) / rays)
		if !math.IsInf(d.hits(p, at, [3]float64{s, 0, c}), 1) {
			round++
		}
	}
	return round >= rays-2
}

// refine moves the joints the solids show better than the cross-sections do: the wrist to where the hand meets the sleeve, the ankle into the boot, the hip to the top of a trouser leg and the neck to where the head sits on the body. Landmarks in over stay. It returns those it moved.
func (d *dressed) refine(lm map[string]Landmark, over map[string][3]float64) map[string][3]float64 {
	moved := map[string][3]float64{}
	set := func(name string, p [3]float64) {
		if _, ok := over[name]; !ok {
			lm[name] = Landmark{Name: name, Pos: p, Source: Detected}
			moved[name] = p
		}
	}
	for s := range 2 {
		d.refineArm(s, lm, set)
		d.refineLeg(s, lm, set)
	}
	d.refineTrunk(lm, set)
	return moved
}

// sided is the piece of kind k, or the owner of bone, on side s, nearest to at; -1 for none. It holds none of the bones not names.
func (d *dressed) sided(k partKind, s int, bone string, at [3]float64, not ...string) int {
	fits := func(i int) bool {
		p := &d.pieces[i]
		if sign(s)*((p.Min[0]+p.Max[0])/2-d.mid) <= 0.01*d.height || p.Min[0] < d.mid-0.02*d.height && p.Max[0] > d.mid+0.02*d.height {
			return false
		}
		if thigh := d.bones[d.bone[sidePrefix(s)+"UpperLeg"]]; k == partLegs && p.Max[1]-p.Min[1] < 0.4*length(sub(thigh.Tail, thigh.Head)) {
			// A buckle or a rivet in a group named for its leg is no leg.
			return false
		}
		return !slices.ContainsFunc(not, func(n string) bool { return d.share[i][d.bone[n]] >= 0.8 })
	}
	best, bd := -1, 0.25*d.height
	for i := range d.pieces {
		if d.kind[i] != k || !fits(i) {
			continue
		}
		if e := length(sub(d.pieces[i].Center, at)); e < bd {
			best, bd = i, e
		}
	}
	if best < 0 {
		if o := d.own[d.bone[bone]]; o >= 0 && (d.kind[o] == partUnknown || d.kind[o] == k) && fits(o) {
			best = o
		}
	}
	return best
}

func sidePrefix(s int) string { return [2]string{"Left", "Right"}[s] }

func (d *dressed) refineArm(s int, lm map[string]Landmark, set func(string, [3]float64)) {
	side, suffix := sidePrefix(s), sideName(s)
	about, end := lerp(lm["wrist"+suffix].Pos, lm["handTip"+suffix].Pos, 0.5), lm["handTip"+suffix].Pos
	hand := d.sided(partHand, s, side+"Hand", about, side+"LowerArm", side+"UpperArm")
	long := hand < 0
	if long {
		// A glove as long as the forearm is mostly forearm to a fit that puts the wrist too far out in it, and ends the arm all the same.
		if i := d.sided(partHand, s, side+"Hand", about, side+"UpperArm"); i >= 0 && d.kind[i] == partHand {
			if d.surf.touches(end, 0.02*d.height, i) || d.surf.inside(i, end) {
				hand = i
			}
		}
	}
	if hand < 0 || d.across(hand) > handMost*d.height {
		return
	}
	// The arm is what the hand sits on, of what goes up to the shoulder.
	arm := -1
	var meet [3]float64
	most := 0.0
	for i := range d.pieces {
		if i == hand || d.worn(i) || d.kind[i] == partSkirt || d.pieces[i].Max[1] < d.pieces[hand].Max[1] || d.twin[i] == hand {
			continue
		}
		if at, n := d.meeting(hand, i); n > most {
			arm, meet, most = i, at, n
		}
	}
	if arm < 0 || long && most > sleeveMost {
		// What goes that far up a sleeve is the forearm too, and the fit's wrist is the better one.
		return
	}
	if length(sub(meet, lm["wrist"+suffix].Pos)) > moveLeast*d.height || lm["wrist"+suffix].Source == Estimated {
		set("wrist"+suffix, meet)
	}
	// The tip is what of the hand lies farthest from the wrist.
	tip, far := meet, 0.0
	for _, w := range d.pieces[hand].verts {
		if e := length(sub(d.pos[w], meet)); e > far {
			tip, far = d.pos[w], e
		}
	}
	elbow := lm["elbow"+suffix]
	if e, fore := sub(d.pieces[hand].Center, meet), sub(meet, elbow.Pos); length(e) < 0.15*d.across(hand) && length(fore) > 1e-6 {
		// The sleeve ends in the middle of the hand, which starts a little before that.
		fore = scale(fore, 1/length(fore))
		set("wrist"+suffix, sub(meet, scale(fore, 0.25*d.across(hand))))
		tip = add(meet, scale(fore, far))
	} else if length(e) > 1e-6 {
		tip = add(meet, scale(d.reach(hand, meet, e, fore), far))
	}
	set("handTip"+suffix, tip)
	d.bendArm(s, arm, elbow.Source != Detected, lm, set)
}

// bendArm puts the elbow about half way down the arm, solid i, where it lies nearer one end than an elbow does or, loose, the arm goes a long way round by it.
func (d *dressed) bendArm(s, i int, loose bool, lm map[string]Landmark, set func(string, [3]float64)) {
	suffix := sideName(s)
	shoulder, elbow, wrist := lm["shoulder"+suffix].Pos, lm["elbow"+suffix], lm["wrist"+suffix].Pos
	up, down := length(sub(elbow.Pos, shoulder)), length(sub(wrist, elbow.Pos))
	if share := up / math.Max(up+down, 1e-9); elbow.Source == Estimated || share < 0.4 || share > 0.62 || up+down > 1.15*length(sub(wrist, shoulder)) && loose {
		at := lerp(shoulder, wrist, 0.52)
		if c, ok := d.slice(i, at, sub(wrist, shoulder), 0.07*d.height, 0.02*d.height); ok {
			at = c
		}
		set("elbow"+suffix, at)
	}
}

// raiseShoulder puts the shoulder of an arm that hangs from a barrel of a trunk up where the arm goes into it. The cross-sections show the arm apart only below the armpit, far down on a stout figure, and a shoulder there, under the chest, turns half the chest with the arm.
func (d *dressed) raiseShoulder(s int, lm map[string]Landmark, set func(string, [3]float64)) {
	side, suffix := sidePrefix(s), sideName(s)
	i := d.own[d.bone[side+"UpperArm"]]
	shoulder, elbow := lm["shoulder"+suffix].Pos, lm["elbow"+suffix].Pos
	top := (lm["chest"].Pos[1] + lm["neck"].Pos[1]) / 2
	if i < 0 || shoulder[1] > top-moveLeast*d.height {
		return
	}
	axis := sub(shoulder, lm["wrist"+suffix].Pos)
	l := length(axis)
	if l == 0 || axis[1] < 0.35*l {
		// An arm held out shows how high its shoulder is.
		return
	}
	// deep is how far inside the solid a place lies.
	deep := func(at [3]float64) float64 {
		if !d.surf.inside(i, at) {
			return 0
		}
		f, ok := d.surf.nearest(at, 0.2*d.height, func(q int) bool { return q == i })
		if !ok {
			return 0
		}
		return f.dist
	}
	thick := deep(lerp(shoulder, elbow, 0.5))
	if thick == 0 {
		return
	}
	// The trunk bulges out over the arm's end, so go up more steeply than the arm does.
	dir := add(scale(axis, 1/l), [3]float64{0, 1, 0})
	dir = scale(dir, 1/length(dir))
	at, step := shoulder, 0.005*d.height
	for at[1] < top && (at[0]-d.mid)*sign(s) > 0.4*(shoulder[0]-d.mid)*sign(s) {
		next := add(at, scale(dir, step))
		if deep(next) < 0.9*thick {
			break
		}
		at = next
	}
	if at[1] < shoulder[1]+moveLeast*d.height {
		return
	}
	set("shoulder"+suffix, at)
	d.bendArm(s, i, false, lm, set)
}

// meeting is the middle of where pieces a and b lie in each other, or where they come closest when they come within a hundredth of the height, and how much of a that is.
func (d *dressed) meeting(a, b int) ([3]float64, float64) {
	p, q := &d.pieces[a], &d.pieces[b]
	tol := 0.01 * d.height
	for x := range 3 {
		if p.Min[x] > q.Max[x]+tol || q.Min[x] > p.Max[x]+tol {
			return [3]float64{}, 0
		}
	}
	var sum [2][3]float64
	var n [2]int
	tried := 0
	for k, pair := range [2][2]int{{a, b}, {b, a}} {
		from, in := &d.pieces[pair[0]], &d.pieces[pair[1]]
		// Of the arm only what lies by the hand matters.
		for _, w := range from.verts {
			v := d.pos[w]
			near := true
			for x := range 3 {
				near = near && v[x] >= in.Min[x]-tol && v[x] <= in.Max[x]+tol
			}
			if k == 0 {
				tried++
			}
			if near && d.surf.inside(pair[1], v) {
				sum[k] = add(sum[k], v)
				n[k]++
			}
		}
	}
	if n[0]+n[1] > 0 {
		var at [3]float64
		c := 0.0
		for k := range 2 {
			if n[k] > 0 {
				at = add(at, scale(sum[k], 1/float64(n[k])))
				c++
			}
		}
		return scale(at, 1/c), math.Max(float64(n[0]), 1) / float64(tried)
	}
	best, at := tol, [3]float64{}
	for _, w := range p.verts {
		for _, u := range q.verts {
			if e := length(sub(d.pos[w], d.pos[u])); e < best {
				best, at = e, lerp(d.pos[w], d.pos[u], 0.5)
			}
		}
	}
	if best < tol {
		return at, 1e-6
	}
	return at, 0
}

// slice is the middle of piece i's surface where the plane through at across dir cuts it, of what lies within reach of at and half thick of the plane.
func (d *dressed) slice(i int, at, dir [3]float64, reach, thick float64) ([3]float64, bool) {
	l := length(dir)
	if l == 0 {
		return at, false
	}
	dir = scale(dir, 1/l)
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	n := 0
	for _, w := range d.pieces[i].verts {
		q := sub(d.pos[w], at)
		if math.Abs(dot(q, dir)) > thick/2 || length(q) > reach {
			continue
		}
		n++
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], d.pos[w][a]), math.Max(hi[a], d.pos[w][a])
		}
	}
	if n < 6 {
		return at, false
	}
	mid := lerp(lo, hi, 0.5)
	return sub(mid, scale(dir, dot(sub(mid, at), dir))), true
}

// level is the box of what of piece p lies between the heights y0 and y1, in x and z.
func (d *dressed) level(p *Piece, y0, y1 float64) (lo, hi [3]float64, ok bool) {
	lo, hi = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	// Cut the triangles, not the vertices: a decimated shaft has none between its ends.
	take := func(p [3]float64) {
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
		}
		ok = true
	}
	for _, t := range p.tris {
		for e := range 3 {
			a, b := d.pos[t[e]], d.pos[t[(e+1)%3]]
			if a[1] >= y0 && a[1] <= y1 {
				take(a)
			}
			for _, y := range [2]float64{y0, y1} {
				if (a[1] < y) != (b[1] < y) {
					take(lerp(a, b, (y-a[1])/(b[1]-a[1])))
				}
			}
		}
	}
	return lo, hi, ok
}

// boot measures a shoe or boot: how wide its shaft is and the height at which the foot stops reaching out in front of it.
func (d *dressed) boot(p *Piece) (width, instep float64) {
	h := p.Max[1] - p.Min[1]
	lo, hi, ok := d.level(p, p.Max[1]-0.3*h, p.Max[1]-0.12*h)
	if !ok {
		return 0, p.Max[1]
	}
	width = math.Max(math.Min(hi[0]-lo[0], hi[2]-lo[2]), 1e-9)
	deep := math.Max(hi[2]-lo[2], width)
	instep = p.Min[1]
	// The foot also reaches well towards the toe, which a cuff round a leg in one solid with its boot does not.
	front := hi[2] + 0.3*(p.Max[2]-hi[2])
	const steps = 20
	for k := range steps {
		y := p.Max[1] - h*(float64(k)+0.5)/steps
		if a, b, ok := d.level(p, y-h/steps/2, y+h/steps/2); ok && b[2]-a[2] > 1.35*deep && b[2] > front {
			instep = y
			break
		}
	}
	return width, instep
}

func (d *dressed) refineLeg(s int, lm map[string]Landmark, set func(string, [3]float64)) {
	side, suffix := sidePrefix(s), sideName(s)
	floor := math.Inf(1)
	for i := range d.pieces {
		floor = math.Min(floor, d.pieces[i].Min[1])
	}
	moved := false
	shoe, fused := d.sided(partFoot, s, side+"Foot", lm["ankle"+suffix].Pos, side+"UpperLeg"), false
	if shoe < 0 {
		// A boot with the short leg in it, one solid up to under the hem, shows its instep all the same.
		if i := d.sided(partFoot, s, side+"Foot", lm["ankle"+suffix].Pos); i >= 0 && d.shoe(i).Max[1]-d.shoe(i).Min[1] < 0.35*d.height {
			if _, instep := d.boot(d.shoe(i)); instep > d.shoe(i).Min[1] {
				shoe, fused = i, true
			}
		}
	}
	if shoe >= 0 && d.shoe(shoe).Min[1] < floor+0.05*d.height {
		p := d.shoe(shoe)
		width, instep := d.boot(p)
		y := lm["ankle"+suffix].Pos[1]
		if fused {
			// Its knee is near the top of the shaft, so the ankle sits low in the foot and the shaft between them stays whole.
			y = math.Max(math.Min(y, instep), p.Min[1]+0.5*(instep-p.Min[1]))
		} else if p.Max[1]-instep < shortShaft*width {
			y = math.Max(p.Max[1]-0.3*width, math.Min(instep, p.Max[1]-0.1*width))
		} else if y < p.Min[1]+0.5*(instep-p.Min[1]) || y > instep+0.6*width {
			y = instep + 0.15*width
		}
		at := [3]float64{p.Center[0], y, p.Center[2]}
		if lo, hi, ok := d.level(p, y-0.1*width, math.Min(y+0.2*width, p.Max[1])); ok {
			at[0], at[2] = (lo[0]+hi[0])/2, (lo[2]+hi[2])/2
			if y < instep+0.1*width {
				// Over the shaft, not over the middle of the foot in front of it.
				if a, b, ok := d.level(p, p.Max[1]-0.3*(p.Max[1]-p.Min[1]), p.Max[1]); ok {
					at[0], at[2] = (a[0]+b[0])/2, (a[2]+b[2])/2
				}
			}
		}
		if length(sub(at, lm["ankle"+suffix].Pos)) > moveLeast*d.height || lm["ankle"+suffix].Source == Estimated {
			set("ankle"+suffix, at)
			moved = true
		}
		var toe [3]float64
		n := 0
		for _, w := range p.verts {
			if q := d.pos[w]; q[2] > p.Max[2]-0.03*(p.Max[2]-p.Min[2]) {
				toe = add(toe, q)
				n++
			}
		}
		if toe = scale(toe, 1/math.Max(float64(n), 1)); n > 0 && (lm["toe"+suffix].Source == Estimated || length(sub(toe, lm["toe"+suffix].Pos)) > 0.03*d.height) {
			set("toe"+suffix, toe)
		}
	}
	if leg := d.sided(partLegs, s, side+"UpperLeg", lm["hip"+suffix].Pos, side+"Foot"); leg >= 0 {
		p := &d.pieces[leg]
		tall := p.Max[1] - p.Min[1]
		if lo, hi, ok := d.level(p, p.Max[1]-0.5*tall, p.Max[1]-0.3*tall); ok && p.Max[1] > lm["hip"+suffix].Pos[1]-0.08*d.height && p.Max[1] > lm["knee"+suffix].Pos[1] {
			r := math.Max(hi[0]-lo[0], hi[2]-lo[2]) / 2
			at := [3]float64{(lo[0] + hi[0]) / 2, p.Max[1] - math.Min(r, 0.5*tall), (lo[2] + hi[2]) / 2}
			if math.Abs(at[1]-lm["hip"+suffix].Pos[1]) > 2*moveLeast*d.height || math.Abs(at[0]-lm["hip"+suffix].Pos[0]) > moveLeast*d.height {
				set("hip"+suffix, at)
				moved = true
			}
		}
	}
	if moved {
		hip, ankle := lm["hip"+suffix].Pos, lm["ankle"+suffix].Pos
		knee := lerp(ankle, hip, 0.5)
		// A little ahead of the line from hip to ankle, so the leg knows which way to bend.
		knee[2] += 0.01 * d.height
		set("knee"+suffix, knee)
	}
}

// topOf is how high piece i reaches about the middle, near z.
func (d *dressed) topOf(i int, z float64) float64 {
	top := math.Inf(-1)
	for _, w := range d.pieces[i].verts {
		if v := d.pos[w]; math.Abs(v[0]-d.mid) < 0.05*d.height && math.Abs(v[2]-z) < 0.1*d.height {
			top = math.Max(top, v[1])
		}
	}
	return top
}

// headOn is the solid that is the head on body: of those about the middle that rise over it, the one that fills the most of the lower part of the way from there to the top of the figure, which a cap or a hat only fills above and a beard only below; -1 for none.
func (d *dressed) headOn(body int) int {
	hb := d.bones[d.bone["Head"]]
	if body < 0 {
		return -1
	}
	from := d.topOf(body, hb.Head[2])
	if from > (hb.Head[1]+hb.Tail[1])/2 && !math.IsInf(from, 0) && d.share[body][d.bone["Head"]] >= ownShare {
		// The body holds most of the head; what rises over it is hair.
		return body
	}
	if to := hb.Tail[1]; math.IsInf(from, 0) || from > to-0.05*d.height {
		// The body goes on into the head.
		if d.share[body][d.bone["Head"]] >= ownShare {
			return body
		}
		if o := d.own[d.bone["Head"]]; o >= 0 && !d.worn(o) {
			return o
		}
		return -1
	}
	best, most := -1, 0.0
	for i := range d.pieces {
		p := &d.pieces[i]
		if i == body || d.worn(i) || d.twin[i] >= 0 && d.twin[i] != i || p.Max[1] < from+0.05*d.height || p.Min[0] > d.mid || p.Max[0] < d.mid {
			continue
		}
		const steps = 12
		in := 0
		for k := range steps {
			q := [3]float64{d.mid, from + 0.6*(hb.Tail[1]-from)*(float64(k)+0.5)/steps, p.Center[2]}
			if d.surf.inside(i, q) {
				in++
			}
		}
		// Of a head and the helmet round it, the head.
		if x := float64(in) - 0.5*d.across(i)/d.height; in > 1 && (best < 0 || x > most) {
			best, most = i, x
		}
	}
	return best
}

func (d *dressed) refineTrunk(lm map[string]Landmark, set func(string, [3]float64)) {
	h := d.height
	head := d.helm
	for i := range d.pieces {
		if d.helm < 0 && d.kind[i] == partHead && !d.cover[i] && d.named(i, "head", "face", "skull") && (head < 0 || d.across(i) > d.across(head)) {
			head = i
		}
	}
	body := d.own[d.bone["Chest"]]
	if body < 0 {
		body = d.own[d.bone["Spine"]]
	}
	if head < 0 {
		head = d.headOn(body)
	}
	d.head = head
	at := func(y float64) [3]float64 {
		// The trunk's middle there, kept to the figure's.
		p := lm["chest"].Pos
		if y > p[1] {
			p = lerp(p, lm["neck"].Pos, math.Min((y-p[1])/math.Max(lm["neck"].Pos[1]-p[1], 1e-9), 1))
		}
		p[1] = y
		return p
	}
	if head >= 0 && body >= 0 && head != body && d.share[head][d.bone["Chest"]] < 0.3 {
		p := &d.pieces[head]
		top := d.topOf(body, p.Center[2])
		tall := p.Max[1] - p.Min[1]
		joint := lm["head"].Pos
		if !math.IsInf(top, 0) && top > p.Min[1]-0.05*h && (joint[1] < math.Min(top, p.Min[1])-moveLeast*h || joint[1] > p.Min[1]+0.45*tall) {
			y := math.Min(math.Max(top, p.Min[1]), p.Min[1]+0.3*tall)
			neck := at(y - 0.03*h)
			set("neck", neck)
			nh := [3]float64{d.mid, y + 0.005*h, (neck[2] + p.Center[2]) / 2}
			set("head", nh)
		}
		if t := lm["headTop"].Pos; t[1] > p.Max[1]+0.03*h || t[1] < p.Max[1]-0.03*h {
			set("headTop", [3]float64{d.mid, p.Max[1], p.Center[2]})
		}
	}
	// The spine stands on the hips and ends at the neck.
	hip := (lm["hip.L"].Pos[1] + lm["hip.R"].Pos[1]) / 2
	neck := lm["neck"].Pos[1]
	crotch := hip - 0.045*h
	if c := lm["crotch"].Pos[1]; math.Abs(c-crotch) < 2*moveLeast*h {
		crotch = c
	}
	if span := (neck - crotch) / 0.9; span > 0.1*h {
		was := lm["chest"].Pos
		for _, j := range []struct {
			name  string
			share float64
		}{{"hips", 0.22}, {"spine", 0.42}, {"chest", 0.68}} {
			if y := crotch + j.share*span; math.Abs(y-lm[j.name].Pos[1]) > moveLeast*h {
				p := lm[j.name].Pos
				if j.name == "hips" {
					p[0], p[2] = d.mid, (lm["hip.L"].Pos[2]+lm["hip.R"].Pos[2])/2+0.3*(was[2]-(lm["hip.L"].Pos[2]+lm["hip.R"].Pos[2])/2)
				}
				p[1] = y
				set(j.name, p)
			}
		}
		if math.Abs(crotch-lm["crotch"].Pos[1]) > moveLeast*h {
			set("crotch", [3]float64{d.mid, crotch, lm["hips"].Pos[2]})
		}
	}
	for s := range 2 {
		d.raiseShoulder(s, lm, set)
		suffix := sideName(s)
		sh := lm["shoulder"+suffix].Pos
		c := lerp([3]float64{d.mid, sh[1], sh[2]}, sh, 0.2)
		if length(sub(c, lm["clavicle"+suffix].Pos)) > 2*moveLeast*h {
			set("clavicle"+suffix, c)
		}
	}
}
