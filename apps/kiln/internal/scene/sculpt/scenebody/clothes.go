package scenebody

import (
	"math"
	"strings"
)

// arc is a run of angles round a limb or the trunk, in degrees from its front toward the outside.
type arc struct{ from, to float64 }

// crease lays a fold of cloth over the solid s: a low ridge from one angle to the other round the line at, which gives the middle of the section at each length, its ends sunk into the cloth. Each of its places is rise further along the line than the last.
func (b *body) crease(name string, s solid, at func(t float64) (p, front, side vec), over arc, size float64, far float64, bone string, single bool) {
	const count = 10
	nodes := make([]node, 0, count)
	for i := range count {
		t := float64(i) / (count - 1)
		a := (over.from + (over.to-over.from)*t) * math.Pi / 180
		middle, front, side := at(t)
		c, d := math.Cos(a), math.Sin(a)
		way := vec{c*front[0] + d*side[0], c*front[1] + d*side[1], c*front[2] + d*side[2]}
		p := s.out(middle, way, far)
		full := .32 + .68*math.Sin(math.Pi*t)
		r := size * full
		// Both ends sink into the cloth, so that the fold rises out of it slowly.
		in := r - (.0027*math.Sin(math.Pi*t)-.0008)*b.u
		nodes = append(nodes, node{p: vec{p[0] - in*way[0], p[1] - in*way[1], p[2] - in*way[2]}, r: r})
	}
	b.parts = append(b.parts, part{name: b.on.name + name + "Fold", nodes: nodes, k: 2 * size, group: b.on.group, material: b.on.material, bone: bone, single: single})
}

// cloth starts a garment.
func (b *body) cloth(name, material string, grow float64) {
	b.on = layer{name: b.name + "." + name + ".", group: b.name + "." + name, material: material, grow: grow}
}

// trousers lays the seat and the legs down to the height cuff, looser than the leg below the thigh, with the band at top.
func (b *body) trousers(material string, top, cuff float64) {
	u := b.u
	b.cloth("trousers", material, 0)
	nodes := b.seatEnd()
	for i := range nodes {
		nodes[i].r += .0022
	}
	for _, r := range b.stations()[1:] {
		if r[0] < top-.02*u {
			n := section3(b, r[0])
			n.r += .0022
			nodes = append(nodes, n)
		}
	}
	for _, y := range []float64{top - .012*u, top} {
		n := section3(b, y)
		n.r += .002
		nodes = append(nodes, n)
	}
	b.put("hips", part{nodes: nodes, up: &vec{0, 0, 1}, flat: true, single: true, k: .012}).follow(b.trunkAt)
	g := b.glute
	b.put("hipsBack", part{pos: vec{.86 * b.hip[0], b.hip[1] - .018*u, b.seat()}, radii: vec{g[0] + .003, g[1] + .003, g[2] + .003}, k: .03 * u, bone: hips})
	b.on.grow = .0022
	b.pelvis()
	b.on.grow = .003
	b.saddle()
	b.on.grow = 0
	hy, ky := b.hip[1], b.knee[1]
	rows := make([]row, 0, len(b.sides))
	for _, r := range b.sides {
		if r.p[1] > cuff+.02*u {
			rows = append(rows, r)
		}
	}
	rows = append(rows, sideAt(b.sides, cuff))
	leg := make([]node, len(rows))
	for i, r := range rows {
		y := -r.p[1]
		base := lerp(y, []float64{-hy, -ky, -b.ankle[1]}, []float64{0, b.leg[0], b.leg[1]})
		own := lerp(y, []float64{-hy, -ky - .10*u, -ky, -b.ankle[1]}, []float64{0, .5, .9, 1})
		side := max(r.side+.004, (r.side+.004)*(1-own)+.97*base*own)
		deep := max(r.deep+.004, (r.deep+.004)*(1-own)+1.03*base*own)
		p := r.p
		p[2] += .35 * own * (b.ankle[2] + .010 - p[2])
		leg[i] = node{p: p, r: min(side, deep), wide: max(deep-side, 0), s: p[1]}
	}
	b.put("leg", part{nodes: leg, up: &vec{1, 0, 0}, flat: true, k: .04 * u}).follow(b.legAt)
	b.put("waistCut", part{pos: vec{0, top + .15 - .002, 0}, radii: vec{.4, .15, .4}, box: true, cut: true, single: true, k: .003})

	s := solidOf(b.parts, b.on.group)
	round := func(y, slope float64) func(t float64) (p, front, side vec) {
		return func(t float64) (vec, vec, vec) {
			h := y + slope*u*(t-.5) + .006*u*math.Sin(3*t)
			return nodeAt(leg, h).p, vec{0, 0, 1}, vec{1, 0, 0}
		}
	}
	// A fold is on both legs, or on the left or the right one alone.
	const both, left, right = 0, 1, -1
	fold := func(name string, leg int, y, slope, from, to, size float64) {
		if y <= cuff+.012*u {
			return
		}
		b.crease(name, s, round(y, slope), arc{from, to}, size*u, .16*u, b.legAt.nearest(y), leg != both)
		if leg == right {
			f := &b.parts[len(b.parts)-1]
			for i := range f.nodes {
				f.nodes[i].p[0] *= -1
			}
			f.bone = strings.Replace(f.bone, "Left", "Right", 1)
		}
	}
	if cuff < ky-.03*u {
		fold("kneeA", both, ky+.030*u, .030, 118, 236, .0060)
		fold("kneeB", left, ky+.004*u, -.022, 112, 205, .0068)
		fold("kneeC", left, ky-.032*u, .026, 145, 240, .0060)
		fold("kneeD", right, ky-.010*u, .020, 130, 238, .0066)
		fold("kneeE", left, ky-.064*u, .030, 110, 210, .0055)
	}
	if cuff < b.ankle[1]+.08*u {
		fold("ankleA", left, cuff+.026*u, .018, -70, 60, .0066)
		fold("ankleB", right, cuff+.034*u, -.020, -40, 110, .0066)
		fold("ankleC", left, cuff+.058*u, -.020, 70, 190, .0058)
		fold("ankleD", right, cuff+.066*u, .016, 130, 250, .0058)
	}
}

func sideAt(rows []row, y float64) row {
	for i := 1; i < len(rows); i++ {
		if a, c := rows[i-1], rows[i]; y >= c.p[1] {
			t := min(max((y-a.p[1])/(c.p[1]-a.p[1]), 0), 1)
			return row{mix3(a.p, c.p, t), a.side + t*(c.side-a.side), a.deep + t*(c.deep-a.deep)}
		}
	}
	return rows[len(rows)-1]
}

// shirt lays the trunk and the sleeves, which end cuff along the arm, down to the hem, with a round neck.
func (b *body) shirt(material string, cuff float64) {
	u, by, ease, hem := b.u, b.shoulder[1], b.ease, b.hem
	b.cloth("shirt", material, 0)
	waist := b.waist()
	// It hangs clear of the waist and wider at the hem, which is turned up.
	at := func(y float64) node {
		w, d, z := b.trunkRow(y)
		t := (y - waist) / (.085 * u)
		more := ease + b.in*u*math.Exp(-t*t) + .002*u*min(max((waist-y)/(waist-hem), 0), 1)
		if y < hem+.016*u {
			more += .0020 * u
		}
		return section(y, w+more, d+more, z)
	}
	// It is cut square at the hem, so its end, which stands square to its leaning middle, goes lower.
	nodes := []node{at(hem - .035*u), at(hem), at(hem + .015*u), at(hem + .018*u)}
	for _, r := range b.stations() {
		if r[0] > hem+.03*u {
			nodes = append(nodes, at(r[0]))
		}
	}
	b.put("torso", part{nodes: nodes, up: &vec{0, 0, 1}, flat: true, single: true, k: .012}).follow(b.trunkAt)
	b.on.grow = ease + .009*u
	b.put("hipsBack", part{pos: vec{.86 * b.hip[0], b.hip[1] - .018*u, b.seat()}, radii: b.glute, k: .03 * u, bone: hips})
	var tops []node
	for _, n := range b.legLine {
		if n.s > b.hip[1]-.06*u {
			tops = append(tops, n)
		}
	}
	b.put("hips", part{nodes: tops, up: &vec{1, 0, 0}, k: .045 * u, bone: hips})
	b.on.grow = ease
	b.put("neckTrunk", part{nodes: []node{{p: vec{0, by - .02*u, -.042 * u}, r: 1.16 * b.neck[0]}, {p: vec{0, by + .060*u, -.041 * u}, r: b.neck[0]}}, single: true, k: .034 * u, bone: chest})
	b.on.grow = ease + .0015*u
	_, d, z := b.trunkRow(by + .012*u)
	b.put("collarTrunk", part{pos: vec{0, by - .004*u, d + z - .028*u}, radii: vec{.058 * u, .042 * u, .027 * u}, single: true, k: .05 * u, bone: chest})
	b.shoulders(false)
	b.muscles()
	if b.woman {
		_, d, z := b.trunkRow(by - .10*u)
		b.put("bustTrunk", part{pos: vec{0, by - .10*u, d + z - .024*u}, radii: vec{.044 * u, .046 * u, .024 * u}, single: true, k: .04 * u, bone: chest})
	}
	b.on.grow = 0
	turn := .013 * u
	wide := func(x float64) float64 {
		g := ease + .002 + .008*min(max(x/cuff, 0), 1)
		if cuff > b.upper {
			t := (x - b.upper) / .05
			g += .004 * u * math.Exp(-t*t)
		}
		if x > cuff-turn-1e-4 {
			g += .0024 * u
		}
		return g
	}
	var arm []node
	for _, n := range b.armLine {
		if n.s < cuff-.03*u {
			arm = append(arm, n)
		}
	}
	for _, x := range []float64{cuff - turn - .003*u, cuff - turn, cuff} {
		arm = append(arm, nodeAt(b.armLine, x))
	}
	for i := range arm {
		arm[i].r += wide(arm[i].s)
	}
	// It begins small, inside the shoulder.
	arm[0].r *= .5
	arm[1].r *= .82
	sleeve := b.placed(arm)
	trunk := solidOf(b.parts, b.on.group)
	b.put("sleeveArm", part{nodes: sleeve, up: b.outward(), flat: true, edge: .07, k: .026 * u}).follow(b.armAt)

	s := solidOf(b.parts, b.on.group)
	round := func(x, slope float64) func(t float64) (p, front, side vec) {
		return func(t float64) (vec, vec, vec) {
			return nodeAt(sleeve, x+slope*u*(t-.5)+.005*u*math.Sin(3*t)).p, vec{0, 0, 1}, *b.outward()
		}
	}
	if cuff > b.upper+.06*u {
		e := b.upper
		// The folds gather in the crook of the elbow and run out round it.
		b.crease("elbowA", s, round(e-.030*u, .044), arc{-95, 50}, .0068*u, .13*u, b.armAt.nearest(e-.030*u), false)
		b.crease("elbowB", s, round(e+.004*u, -.012), arc{-85, 30}, .0076*u, .13*u, b.armAt.nearest(e+.004*u), false)
		b.crease("elbowC", s, round(e+.036*u, -.046), arc{-90, 62}, .0066*u, .13*u, b.armAt.nearest(e+.036*u), false)
		b.crease("cuffA", s, round(cuff-.036*u, .022), arc{-30, 130}, .0062*u, .13*u, b.armAt.nearest(cuff-.036*u), false)
	}
	across := func(y0, y1 float64, side float64) func(t float64) (p, front, side vec) {
		return func(t float64) (vec, vec, vec) {
			_, _, z := b.trunkRow(y0 + (y1-y0)*t)
			return vec{0, y0 + (y1-y0)*t, z}, vec{0, 0, 1}, vec{side, 0, 0}
		}
	}
	// A stout trunk is narrowest high up, but its cloth gathers where a slim one's does.
	mid := min(waist, b.hip[1]+.47*(by-b.hip[1]))
	// Farther out than any part of the trunk but the arms.
	reach, _, _ := b.trunkRow(mid)
	far := max(.32*u, 1.25*reach)
	// The waist gathers otherwise on each side: where each fold starts and ends, its run round the trunk and its size.
	for i, q := range []struct{ side, from, to, a, b, size float64 }{
		{1, .060, .018, 62, 150, .0085}, {1, .012, -.022, 38, 128, .0100}, {1, -.060, -.036, 58, 112, .0075},
		{-1, .074, .040, 84, 160, .0075}, {-1, .026, .006, 48, 138, .0095}, {-1, -.030, -.060, 62, 142, .0085},
	} {
		name := "waist" + []string{"Left", "Right"}[i/3] + []string{"A", "B", "C"}[i%3]
		b.crease(name, trunk, across(mid+q.from*u, mid+q.to*u, q.side), arc{q.a, q.b}, q.size*u, far, spine, true)
	}
	// Across the small of the back, each from its own side past the middle.
	b.crease("backA", trunk, across(mid+.036*u, mid+.010*u, 1), arc{122, 190}, .0066*u, far, spine, true)
	b.crease("backB", trunk, across(mid-.012*u, mid+.006*u, -1), arc{126, 200}, .0070*u, far, spine, true)

	// The neck is cut by a round hole square to a plane that falls to the front, and edged.
	r := b.scoop[0] * u
	fall := (b.scoop[2] - b.scoop[1]) * u / (1.8 * r)
	ny, nz := 1/math.Hypot(1, fall), fall/math.Hypot(1, fall)
	heart := vec{0, by + (b.scoop[1]+b.scoop[2])/2*u, -.018 * u}
	up := func(t, back, side float64) vec {
		return vec{side, heart[1] + t*ny + back*nz, heart[2] + t*nz - back*ny}
	}
	var hole []node
	round0 := .2 * r
	for _, t := range []float64{round0, .08, .16, .24} {
		hole = append(hole, node{p: up(t, 0, 0), r: r * (1 + 4*(t-round0))})
	}
	b.put("neckHole", part{nodes: hole, flat: true, edge: .2, single: true, cut: true, k: .004})
	b.put("hemCut", part{pos: vec{0, hem - .15, 0}, radii: vec{.28, .15, .3}, box: true, single: true, cut: true, k: .003})
	// The cut's own outline from the corner of its floor inward; the edge lies where that meets the cloth.
	var path [][2]float64
	for i := range 7 {
		g := math.Pi / 2 * float64(i) / 6
		path = append(path, [2]float64{r - round0 + round0*math.Cos(g), round0 - round0*math.Sin(g)})
	}
	for d := .002; d < r-round0; d += .002 {
		path = append(path, [2]float64{r - round0 - d, 0})
	}
	const turns = 28
	edge := make([]node, 0, turns)
	for i := range turns {
		g := 2 * math.Pi * float64(i) / turns
		x := vec{}
		for j, q := range path {
			if x = up(q[1], -q[0]*math.Cos(g), q[0]*math.Sin(g)); s.at(x) < 0 {
				if j > 0 {
					q0 := path[j-1]
					x0 := up(q0[1], -q0[0]*math.Cos(g), q0[0]*math.Sin(g))
					d0, d1 := s.at(x0), s.at(x)
					x = mix3(x0, x, d0/max(d0-d1, 1e-9))
				}
				break
			}
		}
		// The cloth is thinnest at the nape.
		nape := math.Pow(max(-math.Cos(g), 0), 2)
		edge = append(edge, node{p: vec{x[0], x[1] - (.002+.003*nape)*u, x[2]}, r: (.0060 + .0010*nape) * u})
	}
	b.put("neckEdgeTrunk", part{nodes: edge, closed: true, single: true, k: .007, bone: chest})
}

// shoes lays a pair of low shoes: an upper with an opening the ankle stands in, laces, a sole and a heel.
func (b *body) shoes(material, sole string) {
	k, w := b.foot/.235, b.footWide
	an, r := b.ankle, b.shin[len(b.shin)-1][1]
	const toe = .14
	s, c := math.Sin(toe), math.Cos(toe)
	at := func(x, y, z float64) vec { return vec{an[0] + c*x + s*z, y, an[2] - s*x + c*z} }
	up, side := &vec{0, 1, 0}, &vec{c, 0, -s}
	b.cloth("shoes", sole, 0)
	// Along the foot: how far its outline is outward and inward.
	rows := [][3]float64{{-.056, .016, .018}, {-.050, .0265, .028}, {-.035, .0325, .034}, {-.010, .0340, .0335}, {.015, .0335, .033}, {.045, .0365, .036}, {.080, .0425, .0415}, {.110, .0455, .042}, {.138, .0420, .035}, {.160, .0330, .026}, {.1725, .0190, .014}}
	in := func(t float64) float64 { q := min(max(t/.12, 0), 1); return -.012 * q * q }
	const heel = .020
	floor := func(t float64) float64 {
		return lerp(t, []float64{-.06, .012, .050, .090, .14, .175}, []float64{heel + .004, heel + .002, .0125, .0060, .0062, .0100})
	}
	var line []node
	for _, q := range rows {
		line = append(line, node{p: at(((q[1]-q[2])/2*w+in(q[0]))*k, floor(q[0])*k, q[0]*k), r: .0052 * k, wide: max((q[1]+q[2])/2*w*k-.0017*k, .001)})
	}
	b.put("sole", part{nodes: line, up: up, bone: footBone})
	b.put("heel", part{nodes: []node{{p: at(0, 0, -.019*k), r: .0335 * k * w, wide: .004 * k}, {p: at(0, heel*k, -.019*k), r: .0345 * k * w, wide: .004 * k}}, up: side, flat: true, edge: .12, k: .002, bone: footBone})
	b.on.material = material
	var upper []node
	for _, q := range [][3]float64{{-.040, .034, .0300}, {-.020, .040, .0325}, {.010, .040, .0330}, {.045, .033, .0355}, {.080, .0235, .0405}, {.110, .0195, .0415}, {.138, .0170, .0365}, {.156, .0140, .0280}} {
		upper = append(upper, node{p: at(in(q[0])*k, (floor(q[0])+.003+.86*q[1])*k, q[0]*k), r: q[1] * k, wide: max(q[2]*w-q[1], 0) * k})
	}
	b.put("shoe", part{nodes: upper, up: up, k: .010, bone: footBone})
	top := .068 * k
	b.put("backShoe", part{nodes: []node{{p: at(0, .040*k, -.020*k), r: .0325 * k * math.Pow(w, .6), wide: .004 * k}, {p: at(0, top-.012*k, -.014*k), r: 1.20 * r, wide: .006 * k}}, up: side, k: .018, bone: footBone})
	b.put("topShoe", part{nodes: []node{{p: at(0, top-.018*k, .012*k), r: .027 * k * math.Pow(w, .7), wide: .004}, {p: at(0, .062*k, .045*k), r: .022 * k * math.Pow(w, .7), wide: .008 * k}, {p: at(0, .042*k, .085*k), r: .016 * k, wide: .018 * w * k}}, up: up, k: .018, bone: footBone})
	b.put("openingShoe", part{pos: at(0, top+.012*k, -.006*k), radii: vec{1.17 * r, .034 * k, 1.45 * r}, rot: vec{.16, toe, 0}, cut: true, k: .004})
	b.on.material = sole
	for i, q := range [][3]float64{{.034, .087, .017}, {.050, .0775, .019}, {.066, .068, .021}} {
		t, y, d := q[0]*k, q[1]*k, q[2]*k
		b.put([]string{"laceA", "laceB", "laceC"}[i], part{nodes: []node{{p: at(-d, y-.010*k, t), r: .0026 * k, wide: .0010 * k}, {p: at(0, y, t+.002*k), r: .0028 * k, wide: .0010 * k}, {p: at(d, y-.010*k, t), r: .0026 * k, wide: .0010 * k}}, up: up, k: .001, bone: footBone})
	}
}
