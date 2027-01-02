package scenebody

import "math"

// The bones of a body, which kiln rig and its clips call the same.
const (
	hips     = "Hips"
	spine    = "Spine"
	chest    = "Chest"
	neckBone = "Neck"
	headBone = "Head"
	shoulder = "LeftShoulder"
	upperArm = "LeftUpperArm"
	lowerArm = "LeftLowerArm"
	handBone = "LeftHand"
	upperLeg = "LeftUpperLeg"
	lowerLeg = "LeftLowerLeg"
	footBone = "LeftFoot"
	toes     = "LeftToes"
)

// A layer lays parts a little larger than the body, in a group and a material of their own: a garment. The bare skin is the layer of nothing.
type layer struct {
	name, group, material string
	grow                  float64
}

// A body is a figure being laid out: its parts so far, in the figure's own metres.
type body struct {
	*figure
	name string
	// u is the figure's size over that of a slim woman, for what the tables do not say.
	u     float64
	parts []part
	on    layer
	// limbs are the centre lines of the arm, along x of its own axes, and of the leg.
	armLine, legLine []node
	trunkAt, armAt   places
	legAt            places
	sides            []row
}

// A row is a limb's or the trunk's section: its middle and its half sizes to the side and to the front.
type row struct {
	p          vec
	side, deep float64
}

func (b *body) put(name string, p part) *part {
	p.name = b.on.name + name
	p.group, p.material = b.on.group, b.on.material
	if !p.cut {
		p.nodes = append([]node(nil), p.nodes...)
		for i := range p.nodes {
			p.nodes[i].r += b.on.grow
		}
		if len(p.nodes) == 0 && !p.box {
			for k := range 3 {
				p.radii[k] += b.on.grow
			}
		}
	}
	b.parts = append(b.parts, p)
	return &b.parts[len(b.parts)-1]
}

// trunkRow is half the trunk's breadth and depth at the height y, and how far to the front its middle is.
func (b *body) trunkRow(y float64) (wide, deep, z float64) {
	rows := b.trunk
	at := func(k int) float64 {
		if y <= rows[0][0] {
			return rows[0][k]
		}
		for i := 1; i < len(rows); i++ {
			if p, q := rows[i-1], rows[i]; y <= q[0] {
				return p[k] + (q[k]-p[k])*(y-p[0])/(q[0]-p[0])
			}
		}
		return rows[len(rows)-1][k]
	}
	front, back := at(2), at(3)
	return at(1), (front - back) / 2, (front + back) / 2
}

// section is the trunk at the height y as a node of a tube whose thin way is to the front.
func section(y, wide, deep, z float64) node {
	return node{p: vec{0, y, z}, r: min(wide, deep), wide: max(wide-deep, 0), s: y}
}

// inArm is the place x along the arm, y outward of it and z to its front.
func (b *body) inArm(x, y, z float64) vec {
	c, s := math.Cos(b.down), math.Sin(b.down)
	return vec{b.shoulder[0] + c*x + s*y, b.shoulder[1] - s*x + c*y, b.shoulder[2] + z}
}

// outward is the way out of the top of the arm.
func (b *body) outward() *vec { return &vec{math.Sin(b.down), math.Cos(b.down), 0} }

func (b *body) armTurn() vec { return vec{0, 0, -b.down} }

// measure works out the centre lines and where along them each bone takes over.
func (b *body) measure() {
	u, hy, by := b.u, b.hip[1], b.shoulder[1]
	spineY, chestY := hy+.24*(by-hy), hy+.56*(by-hy)
	b.trunkAt = places{{hy + .015*u, hips}, {(spineY+chestY)/2 + .01*u, spine}, {chestY + .09*u, chest}}
	elbow, wrist := b.upper, b.upper+b.fore
	b.armAt = places{{-.02, upperArm}, {elbow - .045*u, upperArm}, {elbow + .045*u, lowerArm}, {wrist - .025*u, lowerArm}, {wrist + .015*u, handBone}}
	ky, ay := b.knee[1], b.ankle[1]
	b.legAt = places{{hy + .02*u, hips}, {hy - .07*u, upperLeg}, {ky + .08*u, upperLeg}, {ky - .07*u, lowerLeg}, {ay + .01*u, lowerLeg}, {ay - .02*u, footBone}}

	// The arm, its elbow a little bent and its wrist flat under the back of the hand.
	put := func(x float64, r [5]float64, k float64) {
		wide, deep := k*(r[1]+r[2])/2, k*(r[3]+r[4])/2
		m, t := (wide+deep)/2, max(0, (x-b.upper-.5*b.fore)/(.5*b.fore))
		y, z := k*(r[1]-r[2])/2, k*(r[3]-r[4])/2+.004*math.Sin(math.Pi*min(max(x, 0)/wrist, 1))
		b.armLine = append(b.armLine, node{p: vec{x, y, z}, r: m * (1 - .17*t), wide: .36 * m * t, s: x})
	}
	put(-.1*b.upper, b.arm[0], .72)
	for _, r := range b.arm {
		put(r[0]*b.upper, r, 1)
	}
	for _, r := range b.forearm[1:] {
		put(b.upper+r[0]*b.fore, r, 1)
	}

	// The leg, bowed as the thigh and the calf are, its top inside the hip.
	line := func(a, e vec, rows [][5]float64, ahead float64) {
		for _, r := range rows {
			bow := math.Sin(math.Pi * r[0])
			p := mix3(a, e, r[0])
			b.sides = append(b.sides, row{vec{p[0] + (r[1]-r[2])/2 + .005*u*bow, p[1], p[2] + (r[3]-r[4])/2 + ahead*bow}, (r[1] + r[2]) / 2, (r[3] + r[4]) / 2})
		}
	}
	line(b.hip, b.knee, b.thigh, .006*u)
	top := b.sides[0]
	b.sides = append([]row{{vec{.93 * top.p[0], top.p[1] + .060*u, top.p[2]}, .84 * top.side, .88 * top.deep}}, b.sides...)
	line(b.knee, b.ankle, b.shin[1:], -.002)
	for _, r := range b.sides {
		b.legLine = append(b.legLine, node{p: r.p, r: min(r.side, r.deep), wide: max(r.deep-r.side, 0), s: r.p[1]})
	}
}

// on the line through nodes sorted by s, the node at s.
func nodeAt(line []node, s float64) node {
	sign := 1.0
	if line[len(line)-1].s < line[0].s {
		sign = -1
	}
	for i := 1; i < len(line); i++ {
		if a, b := line[i-1], line[i]; sign*(s-b.s) <= 0 {
			t := min(max((s-a.s)/(b.s-a.s), 0), 1)
			return node{p: mix3(a.p, b.p, t), r: a.r + t*(b.r-a.r), wide: a.wide + t*(b.wide-a.wide), s: s}
		}
	}
	return line[len(line)-1]
}

// between is the part of the line from s0 to s1, with a node at either end.
func between(line []node, s0, s1, gap float64) []node {
	out := []node{nodeAt(line, s0)}
	for _, n := range line {
		if (n.s-s0)*(s1-s0) > gap*math.Abs(s1-s0) && (s1-n.s)*(s1-s0) > gap*math.Abs(s1-s0) {
			out = append(out, n)
		}
	}
	return append(out, nodeAt(line, s1))
}

// torso lays the trunk from the height lo up, as a tube of elliptic sections.
func (b *body) torso(name string, lo float64) {
	nodes := []node{section3(b, lo)}
	if lo <= b.trunk[0][0] {
		nodes = b.seatEnd()
	}
	for _, r := range b.stations() {
		if r[0] > lo+.01 {
			nodes = append(nodes, section3(b, r[0]))
		}
	}
	b.put(name, part{nodes: nodes, up: &vec{0, 0, 1}, flat: true, single: true, k: .012}).follow(b.trunkAt)
}

func section3(b *body, y float64) node {
	w, d, z := b.trunkRow(y)
	return section(y, w, d, z)
}

// shoulders lays the slope from the neck to the shoulder, the collar bones, and the muscles of chest and back that hold the arm, which run into it before and behind the armpit.
func (b *body) shoulders(bare bool) {
	u, bx, by := b.u, b.shoulder[0], b.shoulder[1]
	// The slope ends level with the top of the arm.
	trap, d := .86*b.trap, b.delt
	level := by + .55*b.deltOut + .93*d[0] - .70*trap
	b.put("shoulderNeck", part{nodes: []node{{p: vec{.020 * u, by + .070*u, -.052 * u}, r: .84 * trap}, {p: vec{.90 * bx, level, -.030 * u}, r: .70 * trap}}, k: .060 * u, bone: chest})
	_, deep, z := b.trunkRow(by + .012*u)
	front := deep + z
	b.put("shoulderFront", part{nodes: []node{{p: vec{.046 * u, by + .004*u, front - .034*u}, r: .026 * u * trap / .03}, {p: vec{.80 * bx, by - .008*u, -.014 * u}, r: .022 * u * trap / .03}}, k: .050 * u, bone: chest})
	if bare {
		b.put("collarbone", part{nodes: []node{{p: vec{.019 * u, by + .017*u, front + .0015*u}, r: .0095 * u}, {p: vec{.45 * bx, by + .022*u, front/2 + .0165*u}, r: .0075 * u}, {p: vec{.88 * bx, by + .030*u, .002 * u}, r: .0075 * u}}, k: .010 * u, bone: chest})
		b.put("notch", part{pos: vec{0, by + .026*u, front + .008*u}, radii: vec{.012 * u, .014 * u, .012 * u}, single: true, cut: true, k: .024 * u})
	}
}

// muscles lays the chest and the back over the ribs, and the folds before and behind the armpit.
func (b *body) muscles() {
	u, bx, by := b.u, b.shoulder[0], b.shoulder[1]
	wide, deep, z := b.trunkRow(by - .085*u)
	// A broad back falls away further to the side than a narrow one.
	away := deep * (1 - math.Sqrt(max(1-.55*.55*bx*bx/wide/wide, 0)))
	b.put("chestBack", part{pos: vec{.55 * bx, by - .085*u, z - deep + .026*u + max(away-.021*u, 0) + min(max(.35*(deep-.095*u), 0), .018*u)}, radii: vec{.052 * u, .085 * u, .034 * u}, rot: vec{0, 0, .25}, k: .04 * u, bone: chest})
	b.put("chestSide", part{pos: vec{.50 * bx, by - .150*u, -.030 * u}, radii: vec{.046 * u, .12 * u, .052 * u}, k: .055 * u, bone: chest})
	if b.bust[0] > 0 {
		_, d, c := b.trunkRow(by - .09*u)
		b.put("bust", part{pos: vec{.415 * bx, by - .092*u, d + c - .024*u}, radii: b.bust, rot: vec{0, .28, 0}, k: .034, bone: chest})
	}
	if r := b.pec; r[0] > 0 {
		b.put("chestFront", part{pos: vec{.48 * bx, by - .082*u, deep + z - .98*r[2]}, radii: vec{1.05 * r[0], r[1], r[2]}, rot: vec{0, .28, -.30}, k: .045 * u, bone: chest})
	}
	// What lies on both sides runs together over the middle, without an edge.
	b.put("middleTrunk", part{pos: vec{0, by - .10*u, deep + z - .027*u}, radii: vec{.046 * u, .085 * u, .025 * u}, single: true, k: .065 * u, bone: chest})
	b.put("middleBackTrunk", part{pos: vec{0, by - .11*u, z - deep + .027*u}, radii: vec{.045 * u, .10 * u, .025 * u}, single: true, k: .05 * u, bone: chest})
	tk := .8 * b.trap / .03
	into := places{{.35, chest}, {.9, upperArm}}
	b.put("chestArm", part{nodes: []node{{p: vec{.60 * bx, by - .055*u, .030 * u}, r: .032 * u * tk}, {p: b.inArm(.070*u, 0, .012*u), r: .024 * u * math.Sqrt(tk), s: 1}}, k: .036 * u}).follow(into)
	b.put("chestBackArm", part{nodes: []node{{p: vec{.64 * bx, by - .090*u, -.058 * u}, r: .034 * u * tk}, {p: b.inArm(.075*u, 0, -.016*u), r: .024 * u * math.Sqrt(tk), s: 1}}, k: .036 * u}).follow(into)
	d := b.delt
	b.put("shoulderArm", part{pos: b.inArm(.046*u, .55*b.deltOut, 0), radii: vec{d[1], .93 * d[0], .97 * d[2]}, rot: b.armTurn(), k: .046 * u, bone: upperArm})
	b.put("shoulderTipArm", part{pos: b.inArm(.088*u, .6*b.deltOut, 0), radii: vec{.95 * d[1], .60 * d[0], .62 * d[2]}, rot: b.armTurn(), k: .032 * u, bone: upperArm})
}

// placed is the arm's line from x0 to x1 in sculpt space.
func (b *body) placed(line []node) []node {
	out := make([]node, len(line))
	for i, n := range line {
		n.p = b.inArm(n.p[0], n.p[1], n.p[2])
		out[i] = n
	}
	return out
}

// skin lays the body itself, or as much of it as what it wears leaves bare and a little more: the whole trunk or its top, the arm from sleeve on and the leg from cuff down.
func (b *body) skin(whole bool, sleeve, cuff float64) {
	u, by := b.u, b.shoulder[1]
	low := b.trunk[0][0]
	if !whole {
		low = by - .12*u
	}
	if !whole {
		// What the shirt covers stays clear of it.
		b.on.grow = -.003 * u
	}
	b.torso("torso", low)
	b.on.grow = 0
	neck, wide := b.neck[0], b.neck[1]
	base, top := vec{0, by + .030*u, -.040 * u}, b.headAt()
	b.put("neck", part{nodes: []node{
		{p: vec{0, by - .02*u, -.042 * u}, r: 1.16 * neck}, {p: base, r: 1.02 * neck, s: .2},
		{p: mix3(base, top, .5), r: .92 * neck, s: .6}, {p: vec{0, top[1] - .02*u, top[2]}, r: .92 * neck, wide: (wide - neck) / 2, s: 1},
	}, up: &vec{1, 0, 0}, single: true, k: .034 * u}).follow(places{{.15, chest}, {.55, neckBone}, {1, headBone}})
	if !whole {
		b.on.grow = -.002 * u
	}
	b.shoulders(true)
	b.on.grow = 0
	cord := math.Sqrt(neck / .0455)
	b.put("cordNeck", part{nodes: []node{{p: vec{.050 * u * cord, top[1] + .02*u, top[2] - .012*u}, r: .0090 * u, s: 1}, {p: vec{.012 * u, by + .022*u, .012 * u}, r: .0072 * u}}, k: .020 * u}).follow(places{{.1, chest}, {.5, neckBone}, {.9, headBone}})
	if whole {
		b.muscles()
		b.put("hipsBack", part{pos: vec{.86 * b.hip[0], b.hip[1] - .022*u, b.seat()}, radii: vec{b.glute[0], 1.10 * b.glute[1], b.glute[2]}, k: .050 * u, bone: hips})
		b.pelvis()
		b.saddle()
		// The furrow of the spine, which fades toward the seat and the neck. The cut reaches well out of the back, so that no sliver of it stays behind the cut.
		const reach = .04
		var back []node
		for i, in := range []float64{.028, .008, .0005, -.0015, .0015, .0075, .0125, .020, .040} {
			y := b.hip[1] + .08*u + (by-.10*u-b.hip[1])*float64(i)/8
			_, deep, z := b.trunkRow(y)
			back = append(back, node{p: vec{0, y, z - deep - (.0070+in+reach)*u}, r: .013 * u, wide: reach * u, s: y})
		}
		b.put("spine", part{nodes: back, up: &vec{1, 0, 0}, single: true, cut: true, k: .046 * u})
		b.belly()
	}
	arm := between(b.armLine, sleeve, b.armLine[len(b.armLine)-1].s, .01)
	k := .004
	if sleeve < 0 {
		arm, k = b.armLine, .026*u
	}
	b.put("arm", part{nodes: b.placed(arm), up: b.outward(), k: k}).follow(b.armAt)
	if sleeve < b.upper {
		r := b.arm[len(b.arm)-1][1]
		b.put("elbow", part{pos: b.inArm(b.upper, 0, -.66*r), radii: vec{.60 * r, .50 * r, .56 * r}, rot: b.armTurn(), k: .016 * u, bone: lowerArm})
	}
	leg := b.legLine
	if k = .045 * u; cuff < b.hip[1] {
		leg, k = between(b.legLine, cuff, b.legLine[len(b.legLine)-1].s, .01), .004
	}
	b.put("leg", part{nodes: leg, up: &vec{1, 0, 0}, k: k}).follow(b.legAt)
	if cuff > b.knee[1] {
		b.kneecap()
	}
	an, r := b.ankle, b.shin[len(b.shin)-1][1]
	for i, s := range [][3]float64{{1, -.002, -.004}, {-1, .010, .004}} {
		b.put([]string{"ankle", "ankleIn"}[i], part{pos: vec{an[0] + .92*s[0]*r, an[1] + s[1]*u, an[2] + s[2]}, radii: vec{.40 * r, .55 * r, .5 * r}, k: .012 * u, bone: footBone})
	}
	b.put("heel", part{nodes: []node{{p: vec{an[0], an[1] + .02*u, an[2]}, r: r}, {p: vec{an[0] - .002, an[1] - .03*u, an[2] - .008*u}, r: .98 * r}}, k: .02 * u, bone: footBone})
}

// kneecap lays the kneecap with a hollow on either side, the knob and the edge of the shin below it, and hollows the back of the knee.
func (b *body) kneecap() {
	u, kn, w := b.u, b.knee, b.thigh[len(b.thigh)-1][1]
	front := func(y float64) (x, z float64) {
		r := sideAt(b.sides, y)
		return r.p[0], r.p[2] + r.deep
	}
	at := func(out, y, ahead float64) vec {
		x, z := front(kn[1] + y*u)
		return vec{x + out*w, kn[1] + y*u, z + ahead*w}
	}
	b.put("knee", part{nodes: []node{{p: at(0, .085, -.50), r: .44 * w, wide: .14 * w, s: kn[1] + .085*u}, {p: at(0, .010, -.40), r: .46 * w, wide: .14 * w, s: kn[1] + .010*u}, {p: at(-.04, -.085, -.44), r: .36 * w, s: kn[1] - .085*u}}, up: &vec{0, 0, 1}, k: .030 * u}).follow(b.legAt)
	for i, side := range []float64{1, -1} {
		b.put([]string{"kneeDip", "kneeDipIn"}[i], part{pos: at(.68*side, .006, .02), radii: vec{.20 * w, .58 * w, .20 * w}, cut: true, k: .026 * u})
	}
	b.put("kneecap", part{pos: at(0, .012, -.17), radii: vec{.40 * w, .48 * w, .28 * w}, k: .013 * u, bone: lowerLeg})
	shin := b.knee[1] - b.ankle[1]
	edge := []node{{p: at(-.02, -.052, -.10), r: .20 * w}}
	for _, t := range []float64{.25, .42, .60, .78} {
		x, z := front(kn[1] - t*shin)
		edge = append(edge, node{p: vec{x - .10*w, kn[1] - t*shin, z - .095*w}, r: .13 * w})
	}
	b.put("shin", part{nodes: edge, k: .016 * u, bone: lowerLeg})
	b.put("kneeBack", part{pos: vec{kn[0], kn[1] + .01, kn[2] - 1.26*w}, radii: vec{.44 * w, 1.2 * w, .28 * w}, cut: true, k: .034 * u})
}

// barefoot lays a foot: heel, arch, ball and five toes.
func (b *body) barefoot() {
	k, w := b.foot/.235, b.footWide
	an, r := b.ankle, b.shin[len(b.shin)-1][1]
	const toe = .12
	s, c := math.Sin(toe), math.Cos(toe)
	at := func(x, y, z float64) vec {
		x, y, z = x*k*w, y*k, z*k
		return vec{an[0] + c*x + s*z, y, an[2] - s*x + c*z}
	}
	up := &vec{0, 1, 0}
	b.put("heelFoot", part{pos: at(0, .0285, -.024), radii: vec{.029 * k * w, .0285 * k, .034 * k}, rot: vec{0, toe, 0}, k: .016 * b.u, bone: footBone})
	b.put("foot", part{nodes: []node{
		{p: at(.002, .0270, -.012), r: .0262 * k, wide: .002 * k}, {p: at(.006, .0300, .030), r: .0235 * k, wide: .009 * k},
		{p: at(.002, .0240, .070), r: .0195 * k, wide: .019 * k}, {p: at(0, .0185, .104), r: .0170 * k, wide: .0275 * k * w}, {p: at(.002, .0150, .122), r: .0135 * k, wide: .027 * k * w},
	}, up: up, k: .016 * b.u, bone: footBone})
	b.put("instepFoot", part{nodes: []node{{p: vec{an[0], an[1] + .004*b.u, an[2] + .004*k}, r: .96 * r}, {p: at(-.004, .0520, .030), r: .0235 * k}, {p: at(-.008, .0340, .072), r: .0185 * k}, {p: at(-.012, .0220, .104), r: .0150 * k}}, k: .024 * b.u, bone: footBone})
	// Each toe from its root to its tip: outward, ahead, and how thick.
	for i, q := range [][5]float64{{-.0275, .118, -.0235, .1680, .0128}, {-.0070, .122, -.0060, .1665, .0094}, {.0080, .118, .0080, .1585, .0089}, {.0215, .112, .0205, .1480, .0084}, {.0335, .104, .0310, .1355, .0080}} {
		rise := .0045
		if i == 0 {
			rise = .0010
		}
		b.put("toe"+string(rune('A'+i)), part{nodes: []node{{p: at(q[0], q[4]+.003, q[1]), r: .96 * q[4] * k}, {p: at((q[0]+q[2])/2, q[4]+rise, (q[1]+q[3])/2), r: .94 * q[4] * k}, {p: at(q[2], q[4], q[3]), r: q[4] * k}}, k: .0030 * b.u, bone: toes})
	}
}

// belly marks the front of the trunk: the line from the breastbone down to the navel, and the navel.
func (b *body) belly() {
	u, by := b.u, b.shoulder[1]
	navel := b.hip[1] + .30*(by-b.hip[1])
	const reach = .03
	var line []node
	for i, in := range []float64{.018, .0110, .0090, .0085, .0105, .020} {
		y := navel + (by-.07*u-navel)*(1-float64(i)/5)
		_, deep, z := b.trunkRow(y)
		// Over the breastbone the chest stands before the trunk.
		ahead := .012 * u * min(max((y-by+.19*u)/(.07*u), 0), 1)
		line = append(line, node{p: vec{0, y, z + deep + ahead + (in+reach)*u}, r: .010 * u, wide: reach * u, s: y})
	}
	b.put("bellyLine", part{nodes: line, up: &vec{1, 0, 0}, single: true, cut: true, k: .030 * u})
	_, deep, z := b.trunkRow(navel)
	b.put("navel", part{pos: vec{0, navel, z + deep + .003*u}, radii: vec{.0065 * u, .0100 * u, .0120 * u}, single: true, cut: true, k: .012 * u})
}

// seatEnd is the lower end of the trunk's tube, which goes straight down into the pelvis: twice the same section, as a slope up to it would leave a corner all round.
func (b *body) seatEnd() []node {
	n := section3(b, b.trunk[0][0])
	up := n
	up.p[1] += .012 * b.u
	up.s = up.p[1]
	return []node{n, up}
}

// pelvis closes the trunk below its broadest place, where the tube ends flat and the two are one surface. It is hardly blended, since a blend of two surfaces that lie in each other stands out as a ledge.
func (b *body) pelvis() {
	y := b.trunk[0][0]
	wide, deep, z := b.trunkRow(y)
	b.put("pelvis", part{pos: vec{0, y, z}, radii: vec{wide, .85 * (y - b.crotch), deep}, single: true, k: .002 * b.u, bone: hips})
}

// saddle fills the crease between the thighs and goes with the hips: where the thighs themselves met, each would pull its own way at every step.
func (b *body) saddle() {
	u, r := b.u, .026*b.u
	_, _, z := b.trunkRow(b.trunk[0][0])
	top, end := b.hip[1]-.01*u, b.crotch+r
	// It reaches as far to the front as the thighs touch, or nearly do.
	t := sideAt(b.sides, lerp(.12, []float64{0, 1}, []float64{b.hip[1], b.knee[1]}))
	deep := t.deep * math.Sqrt(max(1-math.Pow(t.p[0]/(t.side+.034*u), 2), .1))
	var nodes []node
	for _, q := range [][2]float64{{0, 1}, {.6, .94}, {1, .80}} {
		nodes = append(nodes, node{p: vec{0, top + q[0]*(end-top), z}, r: r, wide: max(q[1]*deep-r, 0)})
	}
	b.put("crotch", part{nodes: nodes, up: &vec{1, 0, 0}, single: true, k: .024 * u, bone: hips})
}

// seat is how far back the middle of each buttock is.
func (b *body) seat() float64 {
	_, deep, z := b.trunkRow(b.hip[1])
	return z - deep + .051*b.u
}

// headAt is the middle of the head between the ears, at the height of the jaw's corners.
func (b *body) headAt() vec { return vec{0, b.chin + .30*b.head, -.036*b.u + .004} }

// wrist and fingertip are where the hand begins and ends.
func (b *body) wristAt() (wrist, tip vec) {
	return b.inArm(b.upper+b.fore, 0, 0), b.inArm(b.upper+b.fore+b.hand, 0, 0)
}
