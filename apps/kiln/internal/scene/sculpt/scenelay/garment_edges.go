package scenelay

import "math"

// edge is one line the cloth is cut along: in says how far inside it a place lies, in any measure that is 0 on the line, and trim divides that by how fast it changes along the cloth, so that a hem is as wide on a round belly as on a flat chest.
type edge struct {
	in func(q Vec) float64
	// kind is which edge it is, for the corners it makes with the others.
	kind int
}

const (
	edgeHem = iota
	edgeTop
	edgeNeck
	edgeFront
	edgeSlit
	edgeArm
	edgeLap
	edgePocketX
	edgePocketY
	edgeStand
)

// clear is the depth of a place no edge is near.
const clear = 10

// corner is the smaller of a and b, the corner they make rounded by r.
func corner(a, b, r float64) float64 {
	if r <= 0 || a >= r || b >= r {
		return min(a, b)
	}
	return r - math.Hypot(r-a, r-b)
}

// front reports whether q lies on the side the body faces.
func (p *plan) front(q Vec) bool { return q[2] > p.c[2] }

// lean is how far the edge of a v goes out for each metre it rises.
func (p *plan) lean() float64 {
	if p.v >= p.throat-1e-9 {
		return 0
	}
	return max(p.lapel-p.open/2, .05*p.half) / max(p.sideAt-p.v, .05*p.tall)
}

// edges are the lines of the cut.
func (p *plan) edges(f *Figure) []edge {
	x := func(q Vec) float64 { return q[0] - p.c[0] }
	out := []edge{{kind: edgeHem, in: func(q Vec) float64 { return q[1] - p.hem }}}
	if p.style.low {
		out = append(out, edge{kind: edgeTop, in: func(q Vec) float64 { return p.top - q[1] }})
	} else if f.Head != nil {
		out = append(out, edge{kind: edgeNeck, in: func(q Vec) float64 { return f.Head(q) - p.neckGap }})
	} else {
		out = append(out, edge{kind: edgeNeck, in: func(q Vec) float64 { return p.throat - .03*p.tall - q[1] }})
	}
	lean := p.lean()
	hc, hs := 1/math.Hypot(1, lean), lean/math.Hypot(1, lean)
	switch {
	case p.name == "apron":
		out = append(out, edge{kind: edgeFront, in: p.apron})
	case p.name == "cape":
		out = append(out, edge{kind: edgeFront, in: p.cape})
	case p.style.front == "open":
		ease := .05 * p.tall
		out = append(out, edge{kind: edgeFront, in: func(q Vec) float64 {
			if !p.front(q) {
				return clear
			}
			v := q[1] - p.v
			wide := p.open / 2
			if lean > 0 {
				wide += lean * (v + math.Hypot(v, ease)) / 2
			}
			return math.Abs(x(q)) - wide
		}})
	case lean > 0:
		out = append(out, edge{kind: edgeFront, in: func(q Vec) float64 {
			if !p.front(q) {
				return clear
			}
			return float64(math.Abs(x(q))*hc) - float64((q[1]-p.v)*hs)
		}})
	}
	if p.slits > 0 {
		top := p.hem + p.slits
		out = append(out, edge{kind: edgeSlit, in: func(q Vec) float64 {
			if math.Abs(x(q)) < .4*p.half {
				return clear
			}
			z := math.Abs(q[2] - p.c[2])
			if q[1] >= top {
				return math.Hypot(z, q[1]-top)
			}
			return z - .2*(top-q[1])
		}})
	}
	if p.style.low || p.name == "cape" {
		return out
	}
	for k := range p.arms {
		a := p.arms[k]
		limb := &f.Arms[k]
		if p.sleeves > 0 {
			end := p.cuffs[k].end
			out = append(out, edge{kind: edgeArm, in: func(q Vec) float64 {
				s, d, r := limb.along(q)
				// A hand that rests on the belly leaves that alone.
				if d-r > f.Trunk(q)+.1*p.half {
					return clear
				}
				return end - s
			}})
			continue
		}
		// No further out than the arm is thick: the cloth goes on under an arm that reaches forward.
		from, to := sub(a.at, mul(a.dir, .2*a.r)), add(a.at, mul(a.dir, .6*a.r))
		gap := p.hole(&a)
		out = append(out, edge{kind: edgeArm, in: func(q Vec) float64 {
			ab := sub(to, from)
			return norm(sub(q, lerp(from, to, clamp01(dot(sub(q, from), ab)/dot(ab, ab))))) - gap
		}})
	}
	return out
}

// apron is the sheet over the front with its bib, the tie round the waist and the straps over the shoulders.
func (p *plan) apron(q Vec) float64 {
	x := math.Abs(q[0] - p.c[0])
	tie := .07 * p.half
	strap := min(tie-math.Abs(x-.52*p.half), q[1]-p.waist)
	out := max(tie-math.Abs(q[1]-p.waist), strap)
	if !p.front(q) {
		return max(out, -clear)
	}
	wide := p.half * (.62 + .5*smooth((p.waist-q[1])/(.12*p.tall)+.5))
	panel := min(wide-x, q[2]-p.c[2]-.12*p.half)
	// The bib ends under the throat, between the straps.
	return max(out, corner(panel, p.bib-q[1], .12*p.half))
}

// cape is the cloth behind the arms, which closes round the neck.
func (p *plan) cape(q Vec) float64 {
	back := p.c[2] - .1*p.half
	for _, a := range p.arms {
		back = min(back, a.at[2]-.5*a.r)
	}
	// From the throat down its edges run back over the shoulders.
	t := smooth((p.sideAt - q[1] + .03*p.tall) / (.25 * p.tall))
	at := p.c[2] + 1.1*p.half + (back-p.c[2]-1.1*p.half)*t
	return at - q[2]
}

// trimTo measures how far every place of the cloth lies inside the edges of the cut.
func (g *Garment) trimTo(f *Figure, _ bool) {
	p := &g.plan
	edges := p.edges(f)
	far := .8 * p.half
	g.e, g.hem = make([]float32, g.size()), make([]float32, g.size())
	if p.hemWide > 0 {
		g.strip = make([]float32, g.size())
	}
	st := p.style
	lean := p.lean()
	var lapEdge, pocketX, pocketY *edge
	switch st.front {
	case "buttoned":
		behind := .16 * p.half
		lapEdge = &edge{kind: edgeLap, in: func(q Vec) float64 {
			if !p.front(q) {
				return clear
			}
			return q[0] - p.c[0] + behind
		}}
	case "crossed":
		most := .74 * p.half
		lapEdge = &edge{kind: edgeLap, in: func(q Vec) float64 {
			if !p.front(q) {
				return clear
			}
			at := (q[1] - p.v) * lean * 1.15
			if q[1] > p.v {
				at = (q[1] - p.v) * lean
			}
			return q[0] - p.c[0] - smax(at, -most, .3*p.half)
		}}
	}
	if lapEdge != nil && !st.low {
		g.lap = make([]float32, g.size())
	}
	if st.pockets != "none" && p.name != "waistcoat" || st.pockets != "none" && p.name == "waistcoat" {
		k := p.pocket
		pocketX = &edge{kind: edgePocketX, in: func(q Vec) float64 {
			if !p.front(q) {
				return -clear
			}
			return k[2] - math.Abs(math.Abs(q[0]-p.c[0])-k[0])
		}}
		pocketY = &edge{kind: edgePocketY, in: func(q Vec) float64 { return k[3] - math.Abs(q[1]-k[1]) }}
	}
	turned := (st.collar == "shawl" || st.collar == "fold") && !st.low && f.Head != nil
	if pocketX != nil || turned {
		g.over = make([]float32, g.size())
	}
	stands := st.collar == "stand" && !st.low && f.Head != nil
	if stands {
		neck := skin{solid: f.Head, reach: p.neckGap + 2*p.thick + 4*g.cell}
		g.neck = g.lattice.fill(func(_ int, q Vec) float64 { return neck.height(q) })
		g.rim = make([]float32, g.size())
	}
	mid := p.ease + p.thick/2
	g.lattice.each(func(i, x, y, z int) {
		q := g.node(x, y, z)
		n := g.slope(g.h, x, y, z)
		steep := norm(n)
		n = unit(n)
		// Everything over a place of the cloth is cut where that place is.
		off := (float64(g.h[i]) - mid) / max(steep, .5)
		near := math.Abs(off) < 5*g.cell
		q = sub(q, mul(n, min(max(off, -5*g.cell), 5*g.cell)))
		u := unit(cross(n, Vec{0, 0, 1}))
		if math.Abs(n[2]) > .9 {
			u = unit(cross(n, Vec{0, 1, 0}))
		}
		v := cross(n, u)
		step := .7 * g.cell
		in := func(e *edge) float64 {
			at := e.in(q)
			if at >= clear || at <= -clear {
				return min(max(at, -far), far)
			}
			if near && math.Abs(at) < far {
				du := e.in(add(q, mul(u, step))) - e.in(sub(q, mul(u, step)))
				dv := e.in(add(q, mul(v, step))) - e.in(sub(q, mul(v, step)))
				if rate := math.Hypot(du, dv) / (2 * step); rate < 4 {
					at /= max(rate, .3)
				}
			}
			return min(max(at, -far), far)
		}
		hem, rest, front, neck, arm := far, far, far, far, far
		for k := range edges {
			d := in(&edges[k])
			switch edges[k].kind {
			case edgeHem:
				hem = d
			case edgeFront:
				front = d
			case edgeNeck:
				neck = d
			case edgeArm:
				arm = min(arm, d)
			default:
				rest = min(rest, d)
			}
		}
		small := .1 * p.half
		cut := corner(hem, front, p.corner)
		cut = corner(cut, rest, small)
		top := corner(neck, front, .5*small)
		if p.name == "apron" {
			// The tie and the straps run out past the bib.
			cut, top = corner(hem, front, .25*p.half), neck
		}
		e := min(cut, top, arm)
		g.e[i], g.hem[i] = float32(e), float32(hem)
		if g.strip != nil {
			// A collar covers the edge it is sewn to.
			s := min(corner(hem, rest, small), arm)
			if !turned {
				s = min(s, cut)
				if !stands {
					s = min(s, top)
				}
			}
			g.strip[i] = float32(s)
		}
		if g.lap != nil {
			g.lap[i] = float32(in(lapEdge))
		}
		if g.over != nil {
			o := -far
			if pocketX != nil {
				o = corner(in(pocketX), in(pocketY), .06*p.half)
			}
			if turned {
				o = max(o, g.turned(q, neck, front, min(neck, front), far))
			}
			g.over[i] = float32(min(o, e))
		}
		if stands {
			gap := .04 * p.half
			if st.front == "open" {
				gap = max(gap, p.open/2)
			}
			face := far
			if p.front(q) {
				face = math.Abs(g.node(x, y, z)[0]-p.c[0]) - gap
			}
			h := float64(g.h[i])
			g.rim[i] = float32(min(corner(p.collar+p.ease+p.thick-h, face, .45*p.collar), h-p.ease+p.thick))
		}
	})
}

// turned is how far q lies inside a collar that is turned down over the cloth, neck and front inside the edges it is turned along.
func (g *Garment) turned(q Vec, neck, front, edge, far float64) float64 {
	p := &g.plan
	wide := p.collar
	if !p.front(q) {
		return min(neck, wide-neck)
	}
	if p.lean() == 0 {
		// Two points that part under the throat.
		x := math.Abs(q[0] - p.c[0])
		down := max(p.throat-q[1], 0)
		return corner(min(neck, x-.05*p.half-.45*down), 1.15*wide-neck, .05*p.half)
	}
	rise := (q[1] - p.v) / (p.sideAt - p.v)
	if p.style.collar == "shawl" {
		return min(edge, 1.15*wide*smooth(rise/.5+.02)-edge)
	}
	wide *= 1.25 * smooth(rise/.4+.02)
	o := min(edge, wide-edge)
	// The notch between collar and lapel.
	notch := math.Abs(rise-.62)*(p.sideAt-p.v) - .3*(edge-.45*wide)
	return min(o, max(notch, .45*wide-edge))
}

// Bodice is the garment cut off at its armholes, for a belt at pos to go round, or nil when it has no sleeves or pos lies in one of them.
func (g *Garment) Bodice(pos Vec) *Garment {
	if len(g.cuff) == 0 {
		return nil
	}
	arm := func(k int, q Vec) float64 {
		a := &g.cuff[k]
		s, d, r := a.along(q)
		if s < g.plan.cuffs[k].from {
			return clear
		}
		return d - r - 2*(g.plan.ease+g.plan.thick)
	}
	for k := range g.cuff {
		if arm(k, pos) < 0 {
			return nil
		}
	}
	c := *g
	c.strip, c.studs = nil, nil
	c.e = g.lattice.fill(func(i int, q Vec) float64 {
		e := float64(g.e[i])
		for k := range g.cuff {
			e = min(e, arm(k, q))
		}
		return e
	})
	c.weigh()
	return &c
}
