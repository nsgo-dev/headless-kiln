package autorig

import (
	"math"
	"slices"
)

// The shares of an arm's length from the shoulder to the finger tips at which its elbow and wrist lie, and of a leg's from the hip to the ankle at which its knee does, and how far from there a joint between two pieces may lie and still be taken for it.
const (
	elbowShare = 0.44
	wristShare = 0.80
	kneeShare  = 0.50
	jointSlack = 0.17
)

// floatReach is how far apart, as a share of the height, the parts of a figure whose limbs float free of each other may lie.
const floatReach = 0.015

// pieceLandmarks places a humanoid's landmarks from its separate pieces alone: the pieces on each side that hang together and touch the middle ones make an arm and a leg, whose joints are the balls, or where there are none the places two pieces meet, nearest to where a body has them. It fits figures the solid's cross-sections cannot, such as blocks whose arms lie flat against the body, or limbs of thin rods. It gives nothing for a figure whose two sides are not alike, such as one holding a sword, that is not cut at its shoulders and hips, or that stands on treads.
func pieceLandmarks(pm *pieceMesh, m Mesh, res int) map[string][3]float64 {
	if n := len(pm.pieces); n < 6 || n > 4096 {
		return nil
	}
	for _, reach := range []float64{contactReach, floatReach} {
		if at := landmarksWithin(pm, m, res, reach); at != nil {
			return at
		}
	}
	return nil
}

// landmarksWithin is pieceLandmarks taking pieces within reach, a share of the height, of each other for neighbours.
func landmarksWithin(pm *pieceMesh, m Mesh, res int, reach float64) map[string][3]float64 {
	lo, hi := bounds(m)
	h := hi[1] - lo[1]
	if !(h > 0) {
		return nil
	}
	j := &jointed{pieceMesh: pm, height: h, reach: reach * h}
	// The middle is where the pieces that lie on both sides of it balance.
	var x0 float64
	middle := func(p *Piece) bool {
		return p.Min[0] < x0-0.01*h && p.Max[0] > x0+0.01*h && math.Abs((p.Min[0]+p.Max[0])/2-x0) < 0.05*h
	}
	// An arm held out to one side moves the middle of the bounds off the body, whose largest piece still shows it.
	large, bulk := 0, -1.0
	for i := range pm.pieces {
		d := sub(pm.pieces[i].Max, pm.pieces[i].Min)
		if v := d[0] * d[1] * d[2]; v > bulk {
			large, bulk = i, v
		}
	}
	at, wide := math.NaN(), 0.0
	for _, x := range []float64{(lo[0] + hi[0]) / 2, (pm.pieces[large].Min[0] + pm.pieces[large].Max[0]) / 2} {
		x0 = x
		var n float64
		for range 2 {
			var sum float64
			n = 0
			for i := range pm.pieces {
				if p := &pm.pieces[i]; middle(p) {
					w := p.Max[0] - p.Min[0]
					sum, n = sum+w*(p.Min[0]+p.Max[0])/2, n+w
				}
			}
			if n == 0 {
				break
			}
			x0 = sum / n
		}
		if n > wide*1.0001 {
			at, wide = x0, n
		}
	}
	if x0 = at; wide == 0 {
		return nil
	}
	for i := range pm.pieces {
		// A body in one piece, whose straps and boots would pass for limbs.
		if p := &pm.pieces[i]; middle(p) && p.Max[1]-p.Min[1] > 0.7*h {
			return nil
		}
	}
	u := newUnionFind(len(pm.pieces))
	mid := make([]bool, len(pm.pieces))
	for i := range pm.pieces {
		mid[i] = middle(&pm.pieces[i])
	}
	side := func(i int) int {
		if pm.pieces[i].Center[0] > x0 {
			return 0
		}
		return 1
	}
	// hangs marks the pieces that touch a middle one.
	hangs := make([]bool, len(pm.pieces))
	type pair struct{ a, b int }
	var held []pair
	for a := range pm.pieces {
		for b := a + 1; b < len(pm.pieces); b++ {
			switch {
			case mid[a] && mid[b] || !mid[a] && !mid[b] && side(a) != side(b) || j.touch(&pm.pieces[a], &pm.pieces[b], reach*h) == 0:
			case mid[a]:
				hangs[b] = true
			case mid[b]:
				hangs[a] = true
			default:
				held = append(held, pair{a, b})
				u.join(int32(a), int32(b))
			}
		}
	}
	type part struct {
		pieces []int
		lo, hi [3]float64
	}
	size := func(p *part) float64 { return length(sub(p.hi, p.lo)) }
	gather := func() [2][]*part {
		var parts [2][]*part
		byRoot := map[int32]*part{}
		for i := range pm.pieces {
			if mid[i] {
				continue
			}
			r := u.find(int32(i))
			pt := byRoot[r]
			p := &pm.pieces[i]
			if pt == nil {
				pt = &part{lo: p.Min, hi: p.Max}
				byRoot[r] = pt
				parts[side(i)] = append(parts[side(i)], pt)
			}
			pt.pieces = append(pt.pieces, i)
			for a := range 3 {
				pt.lo[a], pt.hi[a] = math.Min(pt.lo[a], p.Min[a]), math.Max(pt.hi[a], p.Max[a])
			}
		}
		return parts
	}
	parts := gather()
	limbs := func(ps []*part) int {
		n := 0
		for _, p := range ps {
			if size(p) >= 0.2*h {
				n++
			}
		}
		return n
	}
	if limbs(parts[0]) < 2 || limbs(parts[1]) < 2 {
		// An arm of blocks touches the leg under it at a corner: what hangs from the body side by side is not one limb.
		u = newUnionFind(len(pm.pieces))
		for _, p := range held {
			if !hangs[p.a] || !hangs[p.b] {
				u.join(int32(p.a), int32(p.b))
			}
		}
		parts = gather()
	}
	var arms, legs [2]*part
	for s := range 2 {
		slices.SortStableFunc(parts[s], func(a, b *part) int {
			switch d := size(b) - size(a); {
			case d > 0:
				return 1
			case d < 0:
				return -1
			}
			return 0
		})
		if len(parts[s]) < 2 {
			return nil
		}
		arms[s], legs[s] = parts[s][0], parts[s][1]
		if arms[s].lo[1] < legs[s].lo[1] {
			arms[s], legs[s] = legs[s], arms[s]
		}
		if size(arms[s]) < 0.2*h || size(legs[s]) < 0.2*h || legs[s].lo[1] > lo[1]+0.05*h || arms[s].hi[1] < legs[s].hi[1] || arms[s].lo[1] < lo[1]+0.1*h {
			return nil
		}
	}
	alike := func(a, b *part) bool {
		return math.Abs(size(a)-size(b)) < 0.25*math.Max(size(a), size(b))
	}
	if !alike(arms[0], arms[1]) || !alike(legs[0], legs[1]) {
		return nil
	}

	bound := func(p *part) {
		p.lo, p.hi = pm.pieces[p.pieces[0]].Min, pm.pieces[p.pieces[0]].Max
		for _, i := range p.pieces {
			for a := range 3 {
				p.lo[a], p.hi[a] = math.Min(p.lo[a], pm.pieces[i].Min[a]), math.Max(p.hi[a], pm.pieces[i].Max[a])
			}
		}
	}
	for s := range 2 {
		arm, leg := arms[s], legs[s]
		// A hip's ball belongs to the leg under it, not to a hand that rests on it.
		for i := range pm.pieces {
			p := &pm.pieces[i]
			if !p.Ball || !hangs[i] || mid[i] || side(i) != s || slices.Contains(leg.pieces, i) {
				continue
			}
			top := j.topOf(leg.pieces, leg.hi[1]-0.06*h)
			if math.Hypot(p.Center[0]-top[0], p.Center[2]-top[2]) > p.Radius || p.Center[1] < leg.hi[1]-p.Radius || p.Center[1] > leg.hi[1]+2*p.Radius {
				continue
			}
			if k := slices.Index(arm.pieces, i); k >= 0 && len(arm.pieces) > 1 {
				arm.pieces = slices.Delete(arm.pieces, k, k+1)
				bound(arm)
			}
			leg.pieces = append(leg.pieces, i)
			slices.Sort(leg.pieces)
			bound(leg)
		}
	}

	lm := map[string][3]float64{}
	armTop := math.Max(arms[0].hi[1], arms[1].hi[1])
	for s := range 2 {
		sfx := sideName(s)
		// The arm's medial path runs between the two ends of it farthest apart, the shoulder the one nearer the neck.
		path, depth := j.limbPath(arms[s].pieces, max(h/float64(res), reach*h), [3]float64{x0, armTop, (arms[s].lo[2] + arms[s].hi[2]) / 2})
		if path == nil {
			return nil
		}
		// The shoulder lies as deep in the arm as the arm is thick there.
		r := slices.Max(depth[:max(1, len(depth)/4)])
		path, total := trimPath(path, r)
		joints := j.jointsAlong(arms[s].pieces, path, total)
		shoulder := path[0]
		if c, ok := nearestJoint(joints, 0, 0.12); ok {
			shoulder = c
		}
		elbow, ok := nearestJoint(joints, elbowShare, jointSlack)
		if !ok {
			elbow = alongPath(path, elbowShare*total)
		}
		wrist, ok := nearestJoint(joints, wristShare, 0.13)
		if !ok {
			wrist = alongPath(path, wristShare*total)
		}
		lm["shoulder"+sfx], lm["elbow"+sfx], lm["wrist"+sfx], lm["handTip"+sfx] = shoulder, elbow, wrist, path[len(path)-1]

		leg := legs[s]
		top := j.topOf(leg.pieces, leg.hi[1]-0.06*h)
		var foot [3]float64
		var nf float64
		toe, heel := math.Inf(-1), math.Inf(1)
		for _, i := range leg.pieces {
			for _, w := range pm.pieces[i].verts {
				q := pm.pos[w]
				if q[1] < leg.lo[1]+0.07*h {
					foot, nf = add(foot, q), nf+1
					toe, heel = math.Max(toe, q[2]), math.Min(heel, q[2])
				}
			}
		}
		if nf == 0 {
			return nil
		}
		foot = scale(foot, 1/nf)
		// A strut on a tread or a skid is no leg: what it stands on is longer than the whole of it is tall and, unlike a big shoe, reaches back about as far as forward.
		if toe-heel > leg.hi[1]-leg.lo[1] && top[2]-heel > (toe-top[2])/2 {
			return nil
		}
		ankle := [3]float64{foot[0], leg.lo[1] + 0.055*h, top[2]}
		// The ankle stands over the shin, not the middle of the foot.
		var shin [3]float64
		ns := 0.0
		for _, i := range leg.pieces {
			for _, t := range pm.pieces[i].tris {
				c := scale(add(add(pm.pos[t[0]], pm.pos[t[1]]), pm.pos[t[2]]), 1.0/3)
				if y := c[1] - leg.lo[1]; y > 0.07*h && y < 0.2*h {
					a := length(cross(sub(pm.pos[t[1]], pm.pos[t[0]]), sub(pm.pos[t[2]], pm.pos[t[0]])))
					shin, ns = add(shin, scale(c, a)), ns+a
				}
			}
		}
		if ns > 0 {
			ankle[0], ankle[2] = shin[0]/ns, shin[2]/ns
		}
		hip := [3]float64{top[0], leg.hi[1] - math.Min(0.03*h, 0.1*(leg.hi[1]-leg.lo[1])), top[2]}
		path, total = j.legPath(leg.pieces, max(h/float64(res), reach*h), hip, ankle)
		joints = j.jointsAlong(leg.pieces, path, total)
		if c, ok := nearestJoint(joints, 0, 0.1); ok {
			hip = c
		}
		if c, ok := nearestJoint(joints, 1, 0.1); ok {
			ankle = c
		}
		knee, ok := nearestJoint(joints, kneeShare, jointSlack)
		if !ok {
			knee = alongPath(path, kneeShare*total)
		}
		toeAt := [3]float64{foot[0], leg.lo[1] + 0.02*h, toe}
		if toe < ankle[2]+0.03*h {
			toeAt[2] = ankle[2] + 0.06*h
		}
		lm["hip"+sfx], lm["knee"+sfx], lm["ankle"+sfx], lm["toe"+sfx] = hip, knee, ankle, toeAt
	}
	return j.trunkLandmarks(lm, mid, x0, lo, hi, armTop)
}

// trunkLandmarks adds the spine's landmarks to lm, which has the limbs', from the pieces that lie across the middle: the chest is the largest of them that holds the middle between the shoulders, or else that they lie level with, which a cape or a pack may be too, the head the largest above it.
func (j *jointed) trunkLandmarks(lm map[string][3]float64, mid []bool, x0 float64, lo, hi [3]float64, armTop float64) map[string][3]float64 {
	h := j.height
	sy := (lm["shoulder.L"][1] + lm["shoulder.R"][1]) / 2
	hy := (lm["hip.L"][1] + lm["hip.R"][1]) / 2
	area := func(p *Piece) float64 {
		d := sub(p.Max, p.Min)
		return d[0]*d[1] + d[1]*d[2] + d[2]*d[0]
	}
	between := func(p *Piece) bool {
		for k := range 6 {
			if j.inside(p, [3]float64{x0, sy - 0.02*h*float64(k), (lm["shoulder.L"][2] + lm["shoulder.R"][2]) / 2}) {
				return true
			}
		}
		return false
	}
	chest, head, within := -1, -1, false
	for i := range j.pieces {
		p := &j.pieces[i]
		if !mid[i] || p.Min[1] >= sy || p.Max[1] <= sy-0.1*h {
			continue
		}
		if in := between(p); chest < 0 || in && !within || in == within && area(p) > area(&j.pieces[chest]) {
			chest, within = i, in
		}
	}
	if chest < 0 || sy < hy+0.1*h {
		return nil
	}
	c := &j.pieces[chest]
	for i := range j.pieces {
		p := &j.pieces[i]
		if i != chest && mid[i] && p.Center[1] > math.Min(c.Max[1], sy) && (head < 0 || area(p) > area(&j.pieces[head])) {
			head = i
		}
	}
	neck := math.Min(c.Max[1], sy+0.1*h)
	neck = math.Max(neck, sy-0.02*h)
	headY, top := neck+0.05*h, hi[1]
	z := func(i int) float64 { return (j.pieces[i].Min[2] + j.pieces[i].Max[2]) / 2 }
	headZ := z(chest)
	if head >= 0 {
		p := &j.pieces[head]
		// The largest piece above the shoulders may be a hat: the head is the one under it that is nearly as wide.
		for i := range j.pieces {
			q := &j.pieces[i]
			if mid[i] && i != chest && i != head && q.Center[1] > math.Min(c.Max[1], sy) && q.Center[1] < p.Center[1] && q.Max[0]-q.Min[0] > 0.7*(p.Max[0]-p.Min[0]) && q.Max[1]-q.Min[1] > 0.5*(p.Max[1]-p.Min[1]) {
				p, head = q, i
			}
		}
		headY, headZ = p.Min[1]+0.1*(p.Max[1]-p.Min[1]), z(head)
	}
	if headY < neck+0.02*h {
		neck = headY - 0.03*h
	}
	if top < headY+0.05*h {
		return nil
	}
	at := func(y, z float64) [3]float64 { return [3]float64{x0, y, z} }
	pz := (lm["hip.L"][2] + lm["hip.R"][2]) / 2
	hips := hy + 0.12*(neck-hy)
	for name, t := range map[string]float64{"spine": 0.3, "chest": 0.62} {
		lm[name] = at(hips+t*(neck-hips), pz+t*(z(chest)-pz))
	}
	if low := c.Min[1]; low > hips+0.02*h && low < sy-0.05*h {
		// A chest apart from the pelvis is one block: the waist bends below it, not inside.
		lm["spine"] = at(math.Max(hips+0.015*h, hips+0.5*(low-hips)), pz)
		lm["chest"] = at(low+0.05*(c.Max[1]-low), z(chest))
	}
	lm["hips"], lm["neck"], lm["head"], lm["headTop"] = at(hips, pz), at(neck, z(chest)), at(headY, headZ), at(top, headZ)
	lm["crotch"] = at(hy-0.03*h, pz)
	for s := range 2 {
		sh := lm["shoulder"+sideName(s)]
		lm["clavicle"+sideName(s)] = [3]float64{x0 + 0.2*(sh[0]-x0), sh[1], sh[2]}
		lm["armpit"+sideName(s)] = [3]float64{x0 + 0.75*(sh[0]-x0), sh[1] - 0.06*h, sh[2]}
	}
	return lm
}

// topOf is the mean of the pieces' vertices above y.
func (j *jointed) topOf(pieces []int, y float64) [3]float64 {
	var sum [3]float64
	n := 0.0
	for _, i := range pieces {
		for _, w := range j.pieces[i].verts {
			if q := j.pos[w]; q[1] >= y {
				sum, n = add(sum, q), n+1
			}
		}
	}
	return scale(sum, 1/math.Max(n, 1))
}

// legPath is the way down the middle of a leg's pieces from its hip to its ankle, which bends with the knee, and its length; the straight line between the two where the pieces show none.
func (j *jointed) legPath(pieces []int, h float64, hip, ankle [3]float64) ([][3]float64, float64) {
	straight := length(sub(ankle, hip))
	path := [][3]float64{hip}
	middle, _ := j.limbPath(pieces, h, hip)
	for _, p := range middle {
		// The ends of the leg's middle curve toward the corners of what they end in.
		if length(sub(p, hip)) > 0.2*straight && length(sub(p, ankle)) > 0.2*straight && p[1] < hip[1] && p[1] > ankle[1] {
			path = append(path, p)
		}
	}
	path = append(path, ankle)
	total := 0.0
	for i := 1; i < len(path); i++ {
		total += length(sub(path[i], path[i-1]))
	}
	if total > 1.6*straight {
		return [][3]float64{hip, ankle}, straight
	}
	return path, total
}

// limbPath voxelises the pieces, joined where they stand a little apart, in voxels of size h, and returns the medial path between their two ends farthest apart, from the one nearer to from, with its depth in metres along it.
func (j *jointed) limbPath(pieces []int, h float64, from [3]float64) ([][3]float64, []float64) {
	var m Mesh
	at := map[int32]int32{}
	for _, i := range pieces {
		for _, t := range j.pieces[i].tris {
			var tri [3]int32
			for e, w := range t {
				id, ok := at[w]
				if !ok {
					id = int32(len(m.Positions))
					at[w] = id
					m.Positions = append(m.Positions, j.pos[w])
				}
				tri[e] = id
			}
			m.Triangles = append(m.Triangles, tri)
		}
	}
	lo, hi := bounds(m)
	ext := sub(hi, lo)
	g, _ := newGridAlong(m, max(24, int(math.Round(max(ext[0], ext[1], ext[2])/h))), true)
	body := largest(g, g.solid)
	f := &fitter{g: g, res: 80, body: body, dt: g.distanceTransform(body)}
	start := -1
	for v, on := range body {
		if on {
			start = v
			break
		}
	}
	if start < 0 {
		return nil, nil
	}
	farthest := func(from int) int {
		d := g.geodesic(body, []seed{{from, 0}}, nil, nil)
		best, bd := from, 0.0
		for v, x := range d {
			if !math.IsInf(x, 1) && x > bd {
				best, bd = v, x
			}
		}
		return best
	}
	a := farthest(start)
	b := farthest(a)
	if length(sub(g.center(b), from)) < length(sub(g.center(a), from)) {
		a, b = b, a
	}
	path, depth := f.medialPathIn(body, a, b, func(d float64) float64 { return 1 / (d * d) })
	if len(path) < 4 {
		return nil, nil
	}
	// The far end of a block is a corner: the limb ends at the middle of its end instead.
	r := slices.Max(depth[len(depth)*3/4:]) * g.h
	var sum [3]float64
	near := g.geodesicWithin(body, b, 2*r)
	for _, v := range near {
		sum = add(sum, g.center(v))
	}
	end := scale(sum, 1/float64(len(near)))
	cut := len(path) - 1
	for cut > len(path)/2 && length(sub(path[cut], path[len(path)-1])) < 2*r {
		cut--
	}
	dir := sub(end, path[cut])
	if l := length(dir); l > 0 {
		end = add(end, scale(dir, 0.8*r/l))
	}
	path, depth = append(path[:cut+1:cut+1], end), append(depth[:cut+1:cut+1], 0)
	for i := range depth {
		depth[i] *= g.h
	}
	return path, depth
}

// trimPath drops the first l metres of path and returns the rest with its length.
func trimPath(path [][3]float64, l float64) ([][3]float64, float64) {
	total := 0.0
	for i := 1; i < len(path); i++ {
		total += length(sub(path[i], path[i-1]))
	}
	l = math.Min(l, total/4)
	start := alongPath(path, l)
	run := 0.0
	for i := 1; i < len(path); i++ {
		run += length(sub(path[i], path[i-1]))
		if run > l {
			return append([][3]float64{start}, path[i:]...), total - l
		}
	}
	return path, total
}

// alongPath is the point l metres along path.
func alongPath(path [][3]float64, l float64) [3]float64 {
	for i := 1; i < len(path); i++ {
		d := length(sub(path[i], path[i-1]))
		if d >= l && d > 0 {
			return lerp(path[i-1], path[i], l/d)
		}
		l -= d
	}
	return path[len(path)-1]
}

// limbJoint is a place a limb may bend at: a share of the way along it, and whether a ball marks it.
type limbJoint struct {
	at   float64
	pos  [3]float64
	ball bool
}

// jointsAlong finds where the pieces of a limb whose medial path is path, total metres long, may bend: at its balls, and where two of its larger pieces meet.
func (j *jointed) jointsAlong(pieces []int, path [][3]float64, total float64) []limbJoint {
	place := func(p [3]float64) (float64, float64) {
		best, bd, run := 0.0, math.Inf(1), 0.0
		for i := 1; i < len(path); i++ {
			l := length(sub(path[i], path[i-1]))
			q := nearestOnSegment(p, path[i-1], path[i])
			if d := length(sub(p, q)); d < bd {
				bd, best = d, run+length(sub(q, path[i-1]))
			}
			run += l
		}
		return best / total, bd
	}
	var out []limbJoint
	var long []int
	for _, i := range pieces {
		p := &j.pieces[i]
		if p.Ball {
			if at, d := place(p.Center); d < p.Radius {
				out = append(out, limbJoint{at, p.Center, true})
			}
		} else if length(sub(p.Max, p.Min)) > 0.12*total {
			long = append(long, i)
		}
	}
	for x, a := range long {
		for _, b := range long[x+1:] {
			p, q := &j.pieces[a], &j.pieces[b]
			pa, _ := place(p.Center)
			qa, _ := place(q.Center)
			if math.Abs(pa-qa) < 0.12 {
				// Two pieces side by side, as the rods of a forearm, make no joint.
				continue
			}
			if c, ok := j.meet(p, q); ok {
				at, _ := place(c)
				out = append(out, limbJoint{at, alongPath(path, at*total), false})
			}
		}
	}
	return out
}

// meet is the middle of where two pieces come within reach of each other.
func (j *jointed) meet(p, q *Piece) ([3]float64, bool) {
	tol := j.reach
	var sum [3]float64
	n := 0.0
	for range 2 {
		for _, w := range p.verts {
			if v := j.pos[w]; j.onSurface(q, v, tol) || j.inside(q, v) {
				sum, n = add(sum, v), n+1
			}
		}
		p, q = q, p
	}
	if n == 0 {
		return sum, false
	}
	return scale(sum, 1/n), true
}

// nearestJoint is the joint nearest the share at of the limb, at most slack off; a ball counts for more than a place two pieces meet.
func nearestJoint(joints []limbJoint, at, slack float64) ([3]float64, bool) {
	for _, ball := range []bool{true, false} {
		best, bd := -1, slack
		for i, k := range joints {
			if d := math.Abs(k.at - at); k.ball == ball && d <= bd {
				best, bd = i, d
			}
		}
		if best >= 0 {
			return joints[best].pos, true
		}
	}
	return [3]float64{}, false
}
