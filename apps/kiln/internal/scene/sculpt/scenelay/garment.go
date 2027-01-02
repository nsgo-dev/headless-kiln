package scenelay

import "math"

// Garment is clothing cut to a body: a sheet of even thickness that keeps its ease off the trunk and the limbs it covers, hangs where it is not held, and ends where the cut says: at the neck, the arms, the front and the hem.
//
// Every length of it is a field on a lattice about the body, sampled once: h is the height over the body the cloth follows, e how far in from the nearest edge a place lies, measured along the cloth, and fill how far the sheet reaches down into the body, which closes the gap a hem would show. lap is how far behind the edge of an overlapping front a place lies, over how far inside a turned collar or a pocket, and neck and rim the same two for a collar that stands.
type Garment struct {
	lattice
	h, e, fill, hem []float32
	lap, over       []float32
	neck, rim       []float32
	// strip is how far in from the nearest edge with a hem a place lies, nil without one (Strip).
	strip   []float32
	plan    plan
	roll    float64
	lo, hi  Vec
	bounds  *pyramid
	studs   []stud
	loops   []loop
	buckets map[[3]int32][]int32
	body    skin
	cuff    []Limb
}

// garmentNodes is the most nodes a garment's lattice takes.
const garmentNodes = 2_400_000

// NewGarment cuts the garment called name, changed by c, to the body f out of cloth.
func NewGarment(f *Figure, name string, c *CutSpec, cloth Cloth) (*Garment, error) {
	thickness, roll := cloth.Thickness, cloth.Roll
	p, err := measure(f, name, c, thickness)
	if err != nil {
		return nil, err
	}
	if cloth.Folds != nil {
		if c != nil && c.Folds != nil {
			return nil, &Error{Key: "folds", Index: -1, Msg: "cut.folds and folds both say how the cloth gathers", Fix: "drop cut.folds: folds lays them where a belt, a cuff or a bent arm holds the cloth"}
		}
		p.folds = 0
		if err := p.suit(cloth.Folds, cloth.Belt); err != nil {
			return nil, err
		}
	}
	if err := p.hemmed(cloth.Hem); err != nil {
		return nil, err
	}
	if !(roll >= 0) || roll > p.half/2 {
		return nil, &Error{Key: "roll", Index: -1, Msg: "a garment's roll is the radius of the bead along its edges", Fix: "drop roll, or give about two thirds of the thickness"}
	}
	g := &Garment{plan: *p, roll: roll}
	g.plan.buttonSize = p.buttonSize
	lo, hi := f.Lo, f.Hi
	// The thighs are part of what it is worn on when it comes down to them.
	legs := false
	for _, l := range f.Legs {
		legs = legs || l.Hi[1] > p.hem && p.name != "cape"
	}
	grow := func(l, h Vec) {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], l[k]), max(hi[k], h[k])
		}
	}
	if legs {
		for _, l := range f.Legs {
			grow(l.Lo, l.Hi)
		}
	}
	if p.sleeves > 0 {
		for _, a := range f.Arms {
			grow(a.Lo, a.Hi)
		}
	}
	out := p.ease + 3*p.thick + roll + p.buttonSize
	fall := max(f.Hi[1]-p.hem, 0)
	if p.flare > 0 {
		out += p.flare * fall
	}
	if p.sleeves > 0 {
		out += p.widen * .3 * p.half * 3
	}
	if p.style.collar == "stand" {
		out += p.collar
	}
	for k := range 3 {
		lo[k] -= out
		hi[k] += out
	}
	lo[1] = max(lo[1], p.hem-3*p.thick-.1*p.half)
	hi[1] = f.Hi[1] + 3*p.thick + p.ease + .1*p.half
	if p.style.collar == "stand" {
		hi[1] += p.collar
	}
	if p.style.low {
		hi[1] = min(hi[1], p.top+3*p.thick+.1*p.half)
	}
	if thickness == 0 && f.Resolution > 0 {
		long := 0.0
		for k := range 3 {
			long = max(long, hi[k]-lo[k])
		}
		g.plan.thick = max(p.thick, min(2.4*long/float64(f.Resolution), .12*p.half))
		p = &g.plan
	}
	if p.pleats != nil {
		out := 2 * p.pleats.Depth
		for k := range 3 {
			lo[k] -= out
			hi[k] += out
		}
	}
	cell := min((f.Hi[2]-f.Lo[2])/2, p.half) / 20
	g.lattice = newLattice(lo, hi, cell, garmentNodes)
	reach := p.ease + 2*p.thick + 4*g.cell
	g.drape(f, legs, reach)
	g.trimTo(f, legs)
	g.weigh()
	if g.lo[0] > g.hi[0] {
		return nil, &Error{Key: "style", Index: -1, Msg: "nothing of the garment is left between its edges", Fix: "drop the keys of cut one at a time to see which takes it away"}
	}
	g.button()
	g.sew()
	return g, nil
}

// drape finds the height the cloth follows: over the body, across its hollows, down from where nothing holds it, over the sleeves' arms, and out again in folds.
func (g *Garment) drape(f *Figure, legs bool, reach float64) {
	p := &g.plan
	trunk := skin{solid: f.Trunk, reach: reach}
	g.body = trunk
	// Cloth in folds and a body of many parts are measured the quick way. Every other garment keeps the heights it always had.
	quick := p.pleats != nil || f.Parts > manyParts
	over := func(s *skin, lo, hi Vec) func(i int, q Vec) float64 {
		if !quick {
			return func(_ int, q Vec) float64 { return s.height(q) }
		}
		h := g.lattice.heights(g.lattice.sound(s.solid, lo, hi), reach)
		return func(i int, _ Vec) float64 { return float64(h[i]) }
	}
	bare := g.lattice.fill(over(&trunk, f.Lo, f.Hi))
	body := bare
	if len(f.Worn) > 0 {
		body = g.lattice.fill(func(i int, q Vec) float64 {
			d := float64(bare[i])
			for _, w := range f.Worn {
				// Over the garment below, no further out along an arm than that is thick on the trunk.
				d = min(d, max(w.blanket(q), d-2.2*(w.plan.ease+w.plan.thick)))
			}
			return d
		})
	}
	if legs {
		under := body
		limbs := make([]func(int, Vec) float64, len(f.Legs))
		for k, l := range f.Legs {
			limbs[k] = over(&skin{solid: l.Solid, reach: reach}, l.Lo, l.Hi)
		}
		k := .12 * p.half
		leg := g.lattice.fill(func(i int, q Vec) float64 {
			d := float64(under[i]) + 2*k
			for j := range limbs {
				if boxDist(q, f.Legs[j].Lo, f.Legs[j].Hi) < d {
					d = min(d, limbs[j](i, q))
				}
			}
			return d
		})
		if p.name == "trousers" {
			// Each leg of them hangs by itself.
			g.hang(leg)
		}
		body = make([]float32, len(under))
		g.lattice.each(func(i, _, _, _ int) { body[i] = float32(smin(float64(under[i]), float64(leg[i]), k)) })
		g.body = skin{reach: reach, solid: func(q Vec) float64 {
			d := f.Trunk(q)
			for j := range f.Legs {
				d = min(d, f.Legs[j].Solid(q))
			}
			return d
		}}
	}
	// Cloth spans a hollow: where the mean of the heights about a place is below its own, the place is in one.
	mean := g.lattice.blur(body, 6)
	hung := make([]float32, len(body))
	g.lattice.each(func(i, x, y, z int) {
		hung[i] = min(body[i], mean[i])
		if p.style.low {
			// A waistband holds to the waist.
			hung[i] += (body[i] - hung[i]) * float32(smooth(1+(g.node(x, y, z)[1]-p.top)/(.08*p.tall)))
		}
	})
	if p.name != "trousers" {
		g.hang(hung)
	}
	lift := make([]float32, len(body))
	g.lattice.each(func(i, x, y, z int) {
		lift[i] = body[i] - hung[i]
		if p.name == "apron" {
			// Its ties and straps lie on the back. Only the sheet in front hangs.
			lift[i] *= float32(smooth(.5 + (g.node(x, y, z)[2]-p.c[2])/(.5*p.half)))
		}
	})
	lift = g.lattice.blur(lift, 3)
	// How much of the cloth at a node is a sleeve's, and which arm's.
	var on []float32
	var arm []int8
	h := make([]float32, len(body))
	g.lattice.each(func(i, _, _, _ int) { h[i] = body[i] - lift[i] })
	if p.sleeves > 0 {
		arms := make([]func(int, Vec) float64, len(f.Arms))
		for k, a := range f.Arms {
			arms[k] = over(&skin{solid: a.Solid, reach: reach}, a.Lo, a.Hi)
			g.cuff = append(g.cuff, f.Arms[k])
		}
		under := h
		h = make([]float32, len(under))
		on, arm = make([]float32, len(h)), make([]int8, len(h))
		g.lattice.each(func(i, x, y, z int) {
			q := g.node(x, y, z)
			d, up := float64(under[i]), float64(lift[i])
			for j := range arms {
				a := &f.Arms[j]
				c := p.cuffs[j]
				wide := p.widen * max(c.end-c.from, 0)
				if boxDist(q, a.Lo, a.Hi) > d+wide+.3*p.arms[j].r {
					continue
				}
				s, _, _ := a.along(q)
				more := p.widen * max(s-c.from-.25*(c.end-c.from), 0)
				v := arms[j](i, q) - more
				k := .5 * p.arms[j].r
				w := clamp01(.5 + .5*(d-v)/k)
				d = smin(d, v, k)
				up += (more - up) * w
				if w > float64(on[i]) {
					on[i], arm[i] = float32(w), int8(min(j, 127))
				}
			}
			h[i], lift[i] = float32(d), float32(up)
		})
	}
	if p.folds > 0 || p.pleats != nil {
		at := func(i int, q Vec) float64 { return g.gather(q, float64(lift[i])) }
		if p.pleats != nil {
			at = g.pleated(f, lift, on, arm)
		}
		folds := g.lattice.fill(func(i int, q Vec) float64 {
			if d := float64(h[i]); math.Abs(d-p.ease) > 6*g.cell+p.thick+2*p.pleatDepth() {
				return 0
			}
			return at(i, q)
		})
		folds = g.lattice.blur(folds, 1)
		g.lattice.each(func(i, _, _, _ int) {
			h[i] -= folds[i]
			lift[i] += folds[i]
		})
	}
	g.h = h
	// Close to the body the sheet reaches down into it. Once it hangs clear it is as thin as it is anywhere.
	g.fill = make([]float32, len(h))
	g.lattice.each(func(i, _, _, _ int) {
		up := float64(lift[i])
		deep := up + p.ease + p.thick
		g.fill[i] = float32(deep * (1 - smooth((up-1.2*p.thick)/(2*p.thick))))
	})
}

// hang lets the heights a fall down each column from what holds the cloth above, moving out by flare or, below 0, no faster in than that.
func (g *Garment) hang(a []float32) {
	g.lattice.each(func(_, x, y, z int) {
		if y != 0 {
			return
		}
		for y := g.n[1] - 2; y >= 0; y-- {
			i := g.at(x, y, z)
			if g.plan.style.low && g.node(x, y, z)[1] > g.plan.top-.02*g.plan.tall {
				// What hangs from the waist does not hang from the chest.
				continue
			}
			if over := float64(a[i+g.n[0]]) - g.fallAt(g.node(x, y, z))*g.cell; over < float64(a[i]) {
				a[i] = float32(over)
			}
		}
	})
}

// fallAt is how far out the cloth goes for each metre it falls at q.
func (g *Garment) fallAt(q Vec) float64 {
	p := &g.plan
	y := q[1]
	if p.name == "trousers" {
		// Nothing of them falls between the legs, where the thighs hold it together.
		return -3 + (p.flare+3)*smooth(math.Abs(q[0]-p.c[0])/(.4*p.half))
	}
	if p.drawn {
		// A belt pulls it in, and below it hangs anew.
		w := clamp01(1 - math.Abs(y-p.waist)/(.07*p.tall))
		if p.pleats != nil {
			// Gathered cloth hangs straight down to it and blouses over it in a round, and flares anew below.
			if over := y - p.waist - p.held; over > 0 {
				return min(p.flare, 0) - 1.1*smooth(1.2-over/(.2*p.tall))
			}
			return p.flare - (2.2+p.flare)*smooth((y-p.waist+p.held)/(.02*p.tall)+1)
		}
		return p.flare + (-4-p.flare)*w
	}
	return p.flare
}

// gather is how far folds lift the cloth at q, where it hangs up off the body: flutes down what hangs free, and creases that run out from the armpits and round the waist.
func (g *Garment) gather(q Vec, up float64) float64 {
	p := &g.plan
	s := p.half
	r := sub(q, p.c)
	a := math.Atan2(r[0], r[2])
	lift := 0.0
	// Flutes: about one for every .55 of the half breadth round the hem.
	if free := smooth((up - .04*s) / (.5 * s)); free > 0 {
		wide := s + .5*max(p.flare, 0)*max(p.throat-p.hem, 0)
		n := min(max(math.Round(2*math.Pi*wide/(.55*s)), 7), 24)
		// Uneven ones, whose lines lean a little this way and that as they fall.
		phase := 1.1*math.Sin(2*a+1) + .8*math.Sin(3*a+2.3) + .5*math.Sin(r[1]/(.9*s)+a)
		v := .5 + .5*math.Cos(n*a+phase)
		lift += .2 * s * free * v * v * (1 + .3*math.Sin(5*a+.7))
	}
	lift = g.armpits(q, r, lift)
	// Creases round the waist, broken up along it.
	w := 1 - math.Abs(r[1]+p.c[1]-p.waist)/(.16*p.tall)
	if w > 0 && !p.style.low {
		y := (r[1] + p.c[1] - p.waist) / (.16 * s)
		v := .5 + .5*math.Sin(2*math.Pi*y+2.6*math.Sin(3*a+.4)+1.7*math.Sin(5*a+1.9))
		lift += .045 * s * v * v * smooth(w) * smooth(.5+.9*math.Sin(4*a+2.6))
	}
	return p.folds * lift * 1.4
}

// armpits is lift with the creases that run out from each armpit over the chest and the back, r from the middle of the trunk.
func (g *Garment) armpits(q, r Vec, lift float64) float64 {
	p := &g.plan
	s := p.half
	wave := func(seed int, v float64) float64 {
		i := math.Floor(v)
		n := int(i)
		return hash(n, seed) + (hash(n+1, seed)-hash(n, seed))*smooth(v-i)
	}
	for _, h := range p.arms {
		o := add(h.at, Vec{0, -1.1 * h.r, 0})
		d := sub(q, o)
		l := norm(d)
		if l > 1.3*s || r[0]*(h.at[0]-p.c[0]) < 0 {
			continue
		}
		t := math.Atan2(d[1], math.Abs(d[0])+math.Abs(d[2])+1e-9)
		v := .5 + .5*math.Cos(11*t+5*wave(7, l/(.35*s)+9)+2*wave(11, r[2]/(.5*s)+30))
		lift += .05 * s * v * v * v * smooth(l/(.3*s)) * smooth(1.3-l/s)
	}
	return lift
}

// smin is the smaller of a and b, the hollow between them filled over k.
func smin(a, b, k float64) float64 { return -smax(-a, -b, k) }

// shell is the distance to a sheet whose face lies n below a place and whose edge e inside it, the rim between the two rounded by r.
func shell(n, e, r float64) float64 {
	a, b := n+r, r-e
	return min(max(a, b), 0) + math.Hypot(max(a, 0), max(b, 0)) - r
}

// sheets is the garment at a place whose fields these are; lap, over, neck and rim count only when the garment has them.
func (g *Garment) sheets(h, e, fill, lap, over, neck, rim float64) float64 {
	p := &g.plan
	t := p.thick
	out := p.ease + t
	in := p.ease - fill - h
	r := .7 * t
	d := shell(max(h-out, in), e, r)
	if g.roll > 0 {
		d = min(d, g.bead(h-out, e))
	}
	if g.lap != nil {
		up := out + g.lapUp(lap)
		d = min(d, shell(max(h-up, in), min(e, lap), r))
		if g.roll > 0 {
			d = min(d, g.bead(h-up, min(e, lap)))
		}
	}
	if g.over != nil {
		d = min(d, shell(max(h-out-.9*t, p.ease-h), over, .8*t))
	}
	if g.neck != nil {
		d = min(d, shell(math.Abs(neck-p.neckGap-t/2)-t/2, rim, .45*t))
		if g.roll > 0 {
			d = min(d, g.bead(math.Abs(neck-p.neckGap-t/2)-t/2, rim))
		}
	}
	return d
}

// lapUp is how far an overlapping front lies over the other one, lap behind its edge.
func (g *Garment) lapUp(lap float64) float64 {
	return .95 * g.plan.thick * (1 - smooth(lap/(.55*g.plan.half)))
}

// bead is the roll along an edge, n over the sheet's face and e inside the edge.
func (g *Garment) bead(n, e float64) float64 {
	return math.Hypot(n+.35*g.roll, e-.6*g.roll) - g.roll
}

// fields reads what sheets takes at pl.
func (g *Garment) fields(pl *place) (h, e, fill, lap, over, neck, rim float64) {
	h, e, fill = g.read(g.h, pl), g.read(g.e, pl), g.read(g.fill, pl)
	if g.lap != nil {
		lap = g.read(g.lap, pl)
	}
	if g.over != nil {
		over = g.read(g.over, pl)
	}
	if g.neck != nil {
		neck, rim = g.read(g.neck, pl), g.read(g.rim, pl)
	}
	return
}

func (g *Garment) Dist(p Vec) float64 { return g.Under(p, math.Inf(1)) }

func (g *Garment) Under(p Vec, lose float64) float64 {
	box := boxDist(p, g.lo, g.hi)
	if box > lose {
		return box
	}
	pl, ok := g.find(p)
	if !ok {
		return max(box, 0)
	}
	d := g.sheets(g.fields(&pl))
	if box > 0 {
		d = max(d, box)
	}
	return nearStud(g.studs, p, d)
}

// weigh bounds the garment over every cell and finds the box it fills.
func (g *Garment) weigh() {
	n := len(g.h)
	type bound struct{ lo, hi, steep []float32 }
	of := func(a []float32) bound {
		if a == nil {
			return bound{}
		}
		lo, hi, steep := g.spans(a)
		return bound{lo, hi, steep}
	}
	h, e, fill, lap, over, neck, rim := of(g.h), of(g.e), of(g.fill), of(g.lap), of(g.over), of(g.neck), of(g.rim)
	get := func(b bound, i int) (lo, hi, steep float64) {
		if b.lo == nil {
			return 0, 0, 0
		}
		return float64(b.lo[i]), float64(b.hi[i]), float64(b.steep[i])
	}
	lo, hi, steep := make([]float32, n), make([]float32, n), make([]float32, n)
	p := &g.plan
	t, out := p.thick, p.ease+p.thick
	lapSlope := .95 * t * 1.5 / (.55 * p.half)
	g.lattice.each(func(i, _, _, _ int) {
		h0, h1, hs := get(h, i)
		e0, e1, es := get(e, i)
		f0, f1, fs := get(fill, i)
		r := .7 * t
		least, most, slope := math.Inf(1), math.Inf(1), 0.0
		take := func(a, b, s float64) { least, most, slope = min(least, a), min(most, b), max(slope, s) }
		beads := func(n0, n1, e0, e1, s float64) {
			if g.roll <= 0 {
				return
			}
			x, y := span{n0 + .35*g.roll, n1 + .35*g.roll}.size(), span{e0 - .6*g.roll, e1 - .6*g.roll}.size()
			take(math.Hypot(x.lo, y.lo)-g.roll, math.Hypot(x.hi, y.hi)-g.roll, s)
		}
		in0, in1 := p.ease-f1-h1, p.ease-f0-h0
		take(shell(max(h0-out, in0), e1, r), shell(max(h1-out, in1), e0, r), math.Hypot(hs+fs, es))
		beads(h0-out, h1-out, e0, e1, math.Hypot(hs, es))
		if g.lap != nil {
			l0, l1, ls := get(lap, i)
			up0, up1 := out+g.lapUp(l1), out+g.lapUp(l0)
			s := math.Hypot(hs+max(fs, lapSlope*ls), max(es, ls))
			take(shell(max(h0-up1, in0), min(e1, l1), r), shell(max(h1-up0, in1), min(e0, l0), r), s)
			beads(h0-up1, h1-up0, min(e0, l0), min(e1, l1), s)
		}
		if g.over != nil {
			o0, o1, os := get(over, i)
			take(shell(max(h0-out-.9*t, p.ease-h1), o1, .8*t), shell(max(h1-out-.9*t, p.ease-h0), o0, .8*t), math.Hypot(hs, os))
		}
		if g.neck != nil {
			n0, n1, ns := get(neck, i)
			r0, r1, rs := get(rim, i)
			mid := p.neckGap + t/2
			a := span{n0 - mid, n1 - mid}.size()
			take(shell(a.lo-t/2, r1, .45*t), shell(a.hi-t/2, r0, .45*t), math.Hypot(ns, rs))
			beads(a.lo-t/2, a.hi-t/2, r0, r1, math.Hypot(ns, rs))
		}
		lo[i], hi[i], steep[i] = below32(least), above32(most), above32(slope)
	})
	g.bounds = newPyramid(g.n, lo, hi, steep)
	g.lo, g.hi = Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for z := 1; z < g.n[2]-2; z++ {
		for y := 1; y < g.n[1]-2; y++ {
			for x := 1; x < g.n[0]-2; x++ {
				// A cell whose middle is further off than its corners are from there holds nothing.
				if i := g.at(x, y, z); lo[i] >= 0 {
					continue
				}
				q := add(g.node(x, y, z), Vec{g.cell / 2, g.cell / 2, g.cell / 2})
				pl, _ := g.find(q)
				if i := g.at(x, y, z); g.sheets(g.fields(&pl)) > float64(steep[i])*g.cell*.8661 {
					continue
				}
				for k, v := range g.node(x, y, z) {
					g.lo[k], g.hi[k] = min(g.lo[k], v), max(g.hi[k], v+g.cell)
				}
			}
		}
	}
}

func below32(v float64) float32 {
	return math.Nextafter32(float32(v), float32(math.Inf(-1)))
}

func above32(v float64) float32 {
	return math.Nextafter32(float32(v), float32(math.Inf(1)))
}

func (g *Garment) Interval(p Vec, r float64) (lo, hi float64) {
	lo, hi = g.within(g.bounds, p, r, g.lo, g.hi, func(pl *place) float64 { return g.sheets(g.fields(pl)) })
	for k := range g.studs {
		s := g.studs[k].dist(p)
		lo, hi = min(lo, s-r), min(hi, s+r)
	}
	return lo, hi
}

// within bounds what at gives within r of p by its bounds over the cells, for a part in the box from from to to.
func (l *lattice) within(bounds *pyramid, p Vec, r float64, from, to Vec, at func(*place) float64) (lo, hi float64) {
	box := boxDist(p, from, to)
	var a, b [3]int
	outside, inside := false, true
	for k := range 3 {
		u, v := (p[k]-r-l.org[k])/l.cell, (p[k]+r-l.org[k])/l.cell
		if !(u >= 1) || v >= float64(l.n[k]-2) {
			outside = true
		}
		if v < 1 || u >= float64(l.n[k]-2) {
			inside = false
		}
		a[k] = min(max(int(math.Floor(min(max(u, 0), float64(l.n[k])))), 1), l.n[k]-3)
		b[k] = min(max(int(math.Floor(min(max(v, 0), float64(l.n[k])))), a[k]), l.n[k]-3)
	}
	lo, hi = math.Inf(1), math.Inf(-1)
	if inside {
		var steep float64
		lo, hi, steep = bounds.over(a, b)
		if pl, ok := l.find(p); ok {
			d := at(&pl)
			lo, hi = max(lo, d-steep*r), min(hi, d+steep*r)
		}
		hi = most(hi, p, from, to, r)
	}
	if outside {
		// Off the lattice the distance is that to its box.
		lo, hi = min(lo, 0), max(hi, box+r)
	}
	return least(lo, box, r), hi
}

func (g *Garment) Bounds() (lo, hi Vec) {
	lo, hi = g.lo, g.hi
	for k := range g.studs {
		l, h := g.studs[k].box()
		for c := range 3 {
			lo[c], hi[c] = min(lo[c], l[c]), max(hi[c], h[c])
		}
	}
	return lo, hi
}

func (g *Garment) Thickness() float64 { return g.plan.thick }

// Breadth is how wide the garment is, for the grain of its cloth.
func (g *Garment) Breadth() float64 { return 2 * g.plan.half }

func (g *Garment) Thickened(min float64) Layer {
	if g.plan.thick >= min {
		return g
	}
	c := *g
	c.plan.thick = min
	c.weigh()
	return &c
}

// Over is the garment itself: the lattice holds the body without its detail already.
func (g *Garment) Over(Solid) Layer { return g }

func (g *Garment) Ground(p Vec) Vec {
	s := &g.body
	best, near := s, math.Abs(s.solid(p))
	for k := range g.cuff {
		if d := math.Abs(g.cuff[k].Solid(p)); d < near {
			best, near = &skin{solid: g.cuff[k].Solid, reach: s.reach}, d
		}
	}
	q, _ := best.settle(p, math.Inf(1))
	return q
}

func (g *Garment) Fine(Vec, float64) Fine { return Fine{} }

// blanket is the solid another garment worn over this one sees: the cloth with its front and its neck closed.
func (g *Garment) blanket(p Vec) float64 {
	pl, ok := g.find(p)
	if !ok {
		return math.Inf(1)
	}
	return smax(g.read(g.h, &pl)-g.plan.ease-g.plan.thick, -g.read(g.hem, &pl), 3*g.plan.thick)
}
