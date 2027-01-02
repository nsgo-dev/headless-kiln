package scenelay

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadhand"
)

// Folds lays cloth in folds: Count side by side round the body, or across a panel, each standing Depth out to both sides, 0 for what suits the cloth. They fall another way for every Seed and Name.
type Folds struct {
	Count int
	Depth float64
	Seed  int64
	Name  string
}

// Cloth is what a garment is made of: how thick it is, 0 for what suits the body, the radius of the bead along its edges, how it is folded and hemmed, nil for not at all, and the belt that gathers the folds, nil for none.
type Cloth struct {
	Thickness, Roll float64
	Folds           *Folds
	Hem             *Hem
	Belt            *Belt
}

// Belt is a level band worn over a garment: the height of its middle and half its width.
type Belt struct{ At, Half float64 }

// suit gives the folds the count and the depth that suit the body, when they have none, and gathers them under the belt w.
func (p *plan) suit(o *Folds, w *Belt) error {
	if o == nil {
		return nil
	}
	c := *o
	if c.Count < 0 || c.Count > maxFolds || c.Count > 0 && c.Count < 4 {
		return &Error{Key: "folds", Index: -1, Msg: "a garment has from 4 to 96 folds round it", Fix: "write folds: true for as many as suit it"}
	}
	if !(c.Depth >= 0) || c.Depth > .5*p.half {
		return &Error{Key: "folds", Index: -1, Msg: "a fold stands out by up to a quarter of the body's width", Fix: "drop depth, or give metres, such as 0.01"}
	}
	if c.Count == 0 {
		c.Count = 18
	}
	if c.Depth == 0 {
		c.Depth = min(.3*2*math.Pi*p.half/float64(c.Count), .14*p.half)
	}
	p.pleats = &c
	p.held = .012 * p.tall
	if w != nil && !p.style.low && p.name != "cape" && w.At > p.hem && w.At < p.throat {
		p.waist, p.drawn = w.At, true
		p.held = max(p.held, w.Half)
	}
	return nil
}

// maxFolds is the most folds a garment has round it, and a panel across it.
const maxFolds = 96

// Round is how far the folds round an axis lift the cloth at the angle a about it and the part t of the way from where it is held to its free end, 0 to 1, of n round the whole turn. What they are called parts those of one piece of the cloth from another's.
func (o *Folds) Round(a, t float64, n int, piece string) float64 {
	u := a / (2 * math.Pi) * float64(n)
	v := cadhand.FoldAt(u, t, o.Name+piece, o.Seed)
	// The turn closes: over the last fold they go over into what lies before the first.
	if w := smooth(u - float64(n)/2 + 1); w > 0 {
		v += (cadhand.FoldAt(u-float64(n), t, o.Name+piece, o.Seed) - v) * w
	}
	return .5 + .5*v
}

// gathered is how far the folds lift the cloth over the trunk at q: down from the belt or the waistband that holds it and up over the belt, or, where nothing does, where it hangs up off the body, and from the armpits.
func (g *Garment) gathered(q Vec, up float64) float64 {
	p := &g.plan
	o := p.pleats
	r := sub(q, p.c)
	a := math.Atan2(r[0], r[2])
	lift := 0.0
	flat := .04 * p.tall
	switch {
	case p.style.low:
		if d := p.top - q[1]; d > 0 {
			lift = 2 * o.Depth * o.Round(a, .35+.65*d/(p.top-p.hem), o.Count, "") * smooth((d-.3*flat)/flat)
			if p.name == "trousers" {
				// The seat is smooth.
				lift *= .5 * smooth(1-d/(.4*p.tall))
			}
		}
	case p.drawn:
		if d := p.waist - q[1]; d > 0 {
			lift = 2 * o.Depth * o.Round(a, .35+.65*d/max(p.waist-p.hem, d), o.Count, "") * smooth((d-p.held)/flat)
		} else {
			// Over a belt the cloth blouses, more in some folds than in others, and lies smooth again on the chest.
			lift = 2.4 * o.Depth * max(o.Round(a, .6, o.Count, "/above")-.3, 0) * smooth((-d-p.held)/(2.5*flat)) * smooth(1+(d+p.held)/(.8*max(p.throat-p.waist, flat)))
		}
	default:
		if free := smooth((up - .04*p.half) / (.5 * p.half)); free > 0 {
			lift = 2 * o.Depth * o.Round(a, (p.throat-q[1])/max(p.throat-p.hem, flat), o.Count, "") * free
		}
	}
	return g.armpits(q, r, lift)
}

// bend is where a limb turns, how far along it that is, which way the inside of the bend looks and how sharp it is, in radians.
type bend struct {
	at    float64
	in    Vec
	sharp float64
}

// bendOf finds the sharpest turn of l between from and end along it. A straight one creases in its middle, on the side rest that the joint closes to.
func (l *Limb) bendOf(from, end float64, rest Vec) bend {
	total := end - from
	b := bend{at: from + .55*total, in: rest}
	if !(total > 0) {
		return b
	}
	arm := .18 * total
	for k := range 41 {
		s := from + (.25+.5*float64(k)/40)*total
		at, _ := l.place(s)
		before, _ := l.place(s - arm)
		after, _ := l.place(s + arm)
		u, v := unit(sub(at, before)), unit(sub(after, at))
		if turn := math.Acos(min(max(dot(u, v), -1), 1)); turn > max(b.sharp+1e-3, .15) {
			b = bend{at: s, in: unit(sub(v, u)), sharp: turn}
		}
	}
	return b
}

// place is the point s along the limb's centre line, and the way that runs there.
func (l *Limb) place(s float64) (at, dir Vec) {
	walked := 0.0
	for k := 1; k < len(l.Line); k++ {
		ab := sub(l.Line[k], l.Line[k-1])
		n := norm(ab)
		if n < 1e-9 {
			continue
		}
		dir = mul(ab, 1/n)
		if walked+n >= s || k == len(l.Line)-1 {
			return add(l.Line[k-1], mul(dir, s-walked)), dir
		}
		walked += n
	}
	return l.Line[len(l.Line)-1], dir
}

// sleeve is how far the folds lift the cloth round a limb at q: gathered into the cuff at end along it, when tight says so, and creased across the inside of its bend.
func (g *Garment) sleeve(q Vec, l *Limb, b bend, end float64, tight bool) float64 {
	o := g.plan.pleats
	s, _, r := l.along(q)
	at, dir := l.place(s)
	v := sub(q, at)
	v = sub(v, mul(dir, dot(v, dir)))
	if norm(v) < 1e-9 {
		return 0
	}
	v = unit(v)
	side := Vec{0, 0, 1}
	if math.Abs(dir[2]) > .9 {
		side = Vec{0, 1, 0}
	}
	e := unit(cross(dir, side))
	a := math.Atan2(dot(v, e), dot(v, cross(dir, e)))
	lift := 0.0
	if tight {
		if d := end - s; d > 0 {
			n := max(int(math.Round(.45*float64(o.Count))), 6)
			lift = 2 * min(o.Depth, .22*r) * o.Round(a, .45, n, "/cuff") * smooth((d-.2*r)/(.6*r)) * smooth(1-d/(2.8*r))
		}
	}
	// The creases fan out from the inside of the bend.
	x := (s - b.at) / r
	inner := dot(v, b.in)
	if w := smooth(1.2-math.Abs(x)/1.7) * smooth(.35+.7*inner); w > 0 {
		u := x/(.6+.3*(1-inner)) + .2*math.Sin(2*a+1.3*float64(o.Seed+1))
		k := math.Round(u)
		c := .5 + .5*math.Cos(2*math.Pi*u)
		lift += .34 * r * min(.25+1.2*b.sharp, 1) * (.35 + .65*hash(int(k)+40, int(o.Seed)+3)) * w * c * c
	}
	return lift
}

// pleatDepth is how far folds stand out to each side, 0 without any.
func (p *plan) pleatDepth() float64 {
	if p.pleats == nil {
		return 0
	}
	return p.pleats.Depth
}

// pleated is how far the folds lift the cloth at a node: lift is how far it hangs up off the body there, on how much of it is the sleeve of the arm arm, both nil without sleeves.
func (g *Garment) pleated(f *Figure, lift, on []float32, arm []int8) func(i int, q Vec) float64 {
	p := &g.plan
	bends := make([]bend, len(f.Arms))
	if on != nil {
		for k := range f.Arms {
			bends[k] = f.Arms[k].bendOf(p.cuffs[k].from, p.cuffs[k].end, Vec{0, 0, 1})
		}
	}
	knees := make([]bend, len(f.Legs))
	for k := range f.Legs {
		knees[k] = f.Legs[k].bendOf(0, f.Legs[k].length(), Vec{0, 0, -1})
	}
	return func(i int, q Vec) float64 {
		w := 0.0
		if on != nil {
			w = float64(on[i])
		}
		out := 0.0
		if w < 1 {
			out = (1 - w) * g.gathered(q, float64(lift[i]))
		}
		if w > 0 {
			k := arm[i]
			out += w * g.sleeve(q, &f.Arms[k], bends[k], p.cuffs[k].end, p.widen < .1)
		}
		if p.name == "trousers" {
			near, best := math.Inf(1), -1
			for k := range f.Legs {
				if _, d, r := f.Legs[k].along(q); d-r < near {
					near, best = d-r, k
				}
			}
			if below := smooth((f.Lo[1] - q[1]) / (.1 * p.tall)); best >= 0 && below > 0 {
				out += below * g.sleeve(q, &f.Legs[best], knees[best], 0, false)
			}
		}
		return out
	}
}
