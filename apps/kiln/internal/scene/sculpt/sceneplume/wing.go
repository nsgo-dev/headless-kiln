package sceneplume

import (
	"math"
)

// WingPlace is where a wing stands: its shoulder, its length from there to the tip of the longest primary when spread, which way out and to the rear are, up over a spread wing, and the body a folded one lies on, if any, with the normal of it there.
type WingPlace struct {
	Shoulder      Vec
	Length        float64
	Out, Rear, Up Vec
	Body          Solid
	// Back is the way a folded wing points, along the body, and Face the way its outer side looks.
	Back, Face Vec
	// Joints are the shoulder, elbow, wrist and tip of the hand of an arm that is given, nil for the one the fold asks for.
	Joints []Vec
}

// arm is the limb in the plane of the wing: shoulder, elbow, wrist and tip of the hand, and the share of its length at each.
type arm struct {
	at [4][2]float64
	v  [4]float64
}

type vec2 = [2]float64

func polar(angle, l float64) vec2 { return vec2{l * math.Cos(angle), l * math.Sin(angle)} }

func (m *arm) measure() {
	total := 0.0
	for k := 1; k < 4; k++ {
		total += math.Hypot(m.at[k][0]-m.at[k-1][0], m.at[k][1]-m.at[k-1][1])
		m.v[k] = total
	}
	for k := range m.v {
		m.v[k] /= total
	}
}

// bone is the point of the limb at v, and lead that of the wing's leading edge, which spans from the shoulder to the wrist and then follows the hand.
func (m *arm) bone(v float64) vec2 {
	v = clamp(v, 0, 1)
	for k := 1; k < 4; k++ {
		if v <= m.v[k] || k == 3 {
			t := (v - m.v[k-1]) / (m.v[k] - m.v[k-1])
			return vec2{lerp(m.at[k-1][0], m.at[k][0], t), lerp(m.at[k-1][1], m.at[k][1], t)}
		}
	}
	return m.at[3]
}

func (m *arm) lead(v float64) vec2 {
	if v >= m.v[2] {
		return m.bone(v)
	}
	t := v / m.v[2]
	return vec2{lerp(m.at[0][0], m.at[2][0], t), lerp(m.at[0][1], m.at[2][1], t)}
}

// flight is a flight feather in the plane of the wing: its root, its direction and how it lies against its neighbours.
type flight struct {
	feather
	root, dir, trail vec2
	bend             float64
	v                float64
	// roll is how much the leading side stands up at each quarter of the length, and off how deep the feather lies under the first.
	roll [5]float64
	off  float64
}

func (f *flight) mid(s float64) vec2 {
	l, b := s*f.length, f.bend*f.length*s*s
	return vec2{f.root[0] + l*f.dir[0] + b*f.trail[0], f.root[1] + l*f.dir[1] + b*f.trail[1]}
}

func (f *flight) rollAt(s float64) float64 {
	t := clamp(s, 0, 1) * 4
	k := min(int(t), 3)
	return lerp(f.roll[k], f.roll[k+1], t-float64(k))
}

// lie rolls each feather of a row, the innermost first, so that its leading edge clears the trailing one of the next further out by clear, and sinks the row outwards where they lie too close together for that.
func lie(row []*flight, clear float64) {
	for j, f := range row {
		for k := range f.roll {
			s := float64(k) / 4
			gap, n := 0.0, 0.0
			for _, o := range []int{j - 1, j + 1} {
				if o < 0 || o >= len(row) {
					continue
				}
				a, b := f.mid(s), row[o].mid(s*f.length/row[o].length)
				d := vec2{b[0] - a[0], b[1] - a[1]}
				gap += math.Abs(d[0]*f.dir[1] - d[1]*f.dir[0])
				n++
			}
			f.roll[k] = min(clear/max(gap/max(n, 1), 1e-6), .42)
			if n == 0 {
				f.roll[k] = 0
			}
		}
	}
	for j := 1; j < len(row); j++ {
		f, in := row[j], row[j-1]
		a, b := in.mid(.45), f.mid(.45)
		gap := math.Abs((b[0]-a[0])*f.dir[1] - (b[1]-a[1])*f.dir[0])
		f.off = in.off - max(0, clear-f.rollAt(.45)*gap)
	}
}

// curve reads a list of [v, value] keys, eased between them.
func curve(v float64, keys ...vec2) float64 {
	if v <= keys[0][0] {
		return keys[0][1]
	}
	for k := 1; k < len(keys); k++ {
		if v <= keys[k][0] {
			return lerp(keys[k-1][1], keys[k][1], (v-keys[k-1][0])/(keys[k][0]-keys[k-1][0]))
		}
	}
	return keys[len(keys)-1][1]
}

// Wing lays the feathers of a wing.
func Wing(s *Spec, at WingPlace, seed int64) (*Plumage, error) {
	if err := s.check("wing"); err != nil {
		return nil, err
	}
	l, fold := at.Length, smooth(0, 1, s.Fold)
	lift := or(s.Lift, 1)
	// The plane turns from flat behind the shoulder to along the body's side.
	n := unit(mix(at.Up, at.Face, fold), at.Up)
	b := off(mix(at.Rear, at.Back, fold), n, at.Rear)
	a := cross(b, n)
	if dot(a, mix(at.Out, mul(at.Up, -1), fold)) < 0 {
		a = mul(a, -1)
	}
	sh := &sheet{org: at.Shoulder, a: a, b: b, n: n}
	sh.arch = func(a, b float64) float64 { return (.07*a*a - .3*max(0, b)*max(0, b)) / l }

	var m arm
	var away [4]float64
	hand := lerp(.22, 1.44, fold)
	if at.Joints != nil {
		for k, p := range at.Joints {
			d := sub(p, at.Shoulder)
			m.at[k], away[k] = vec2{dot(d, a), dot(d, b)}, dot(d, n)
		}
		hand = math.Atan2(m.at[3][1]-m.at[2][1], m.at[3][0]-m.at[2][0])
	} else {
		angles, sizes := [3]float64{lerp(.38, 1.35, fold), lerp(-.24, -1.15, fold), hand}, [3]float64{.19, .25, .14}
		for k, t := range angles {
			d := polar(t, sizes[k]*l)
			m.at[k+1] = vec2{m.at[k][0] + d[0], m.at[k][1] + d[1]}
		}
	}
	m.measure()
	p := &Plumage{Shape: "wing"}
	p.palette = palette{step: true, over: 1}
	if s.Fold >= foldedFrom {
		sh.arch = func(float64, float64) float64 { return 0 }
		front := vec2{-.02 * l, -.07 * l}
		if at.Joints != nil {
			front = vec2{m.at[2][0] - .065*l, m.at[2][1] - .02*l}
		}
		p.closedWing(s, at, sh, front, seed)
		return p.ready(s, l)
	}
	if at.Joints != nil {
		flat := sh.arch
		sh.arch = func(a, b float64) float64 {
			// The sheet passes through the joints, each part of it as high as the bone nearest to it.
			best, h := math.Inf(1), 0.0
			for k := 1; k < 4; k++ {
				p, q := m.at[k-1], m.at[k]
				d := vec2{q[0] - p[0], q[1] - p[1]}
				t := clamp(((a-p[0])*d[0]+(b-p[1])*d[1])/max(d[0]*d[0]+d[1]*d[1], 1e-12), 0, 1)
				if r := math.Hypot(a-p[0]-t*d[0], b-p[1]-t*d[1]); r < best {
					best, h = r, lerp(away[k-1], away[k], t)
				}
			}
			return h + flat(a, b)
		}
	}

	pointed := or(s.Pointed, 0)
	wrist, last := lerp(1.12, 1.60, fold), hand+lerp(.04, .03, fold)
	rear := lerp(1.5, 1.66, fold)
	// turn is the angle the feathers point at along the limb, and long how long the flight feathers there are.
	turn := func(v float64) float64 {
		if v > m.v[2] {
			t := (v - m.v[2]) / (1 - m.v[2])
			return lerp(wrist, last, math.Pow(t, 1.15))
		}
		return curve(v, vec2{0, rear + .06*fold}, vec2{m.v[1], rear}, vec2{m.v[2], wrist})
	}
	long := func(v float64) float64 {
		if v > m.v[2] {
			t := (v - m.v[2]) / (1 - m.v[2])
			return l * curve(t, vec2{0, .31 - .03*pointed}, vec2{.5, .405}, vec2{.85, .46 + .05*pointed}, vec2{1, .43 + .07*pointed})
		}
		return l * curve(v, vec2{0, .24}, vec2{m.v[1] * .8, lerp(.27, .29, fold)}, vec2{m.v[1], .28}, vec2{m.v[2], .31 - .03*pointed})
	}
	clear := l * lerp(.003, .0023, fold) * lift
	thick := .55 * clear
	rough := s.ruffle()
	p.grown = func(by float64) (*Plumage, error) {
		larger := *s
		larger.grow = by
		return Wing(&larger, at, seed)
	}

	np, ns, nt := orInt(s.Primaries, 10), orInt(s.Secondaries, 12), orInt(s.Tertials, 3)
	var flights []*flight
	addFlight := func(v, part float64, j int) {
		f := &flight{root: m.bone(v), v: v}
		angle := turn(v) + .02*rough*(rnd(seed, j, 1)-.5)
		f.dir = polar(angle, 1)
		f.trail = vec2{-f.dir[1], f.dir[0]}
		f.length = long(v) * (1 + .05*rough*(rnd(seed, j, 2)-.5))
		out := clamp((v-m.v[2])/(1-m.v[2]), 0, 1)
		w := .036 * l * math.Sqrt(12/float64(max(ns, 8)))
		f.half = [2]float64{w * lerp(.8, .42, out), w}
		f.tip, f.blunt = lerp(.1, .24, out), lerp(2.6, 1.9, out)
		f.bend = .05 * (1 - .6*fold) * out
		f.camber, f.thick = .12*w, thick
		f.kind = flightFeather
		f.part, f.tone = part, .1*rough*(rnd(seed, j, 3)-.5)
		if s.splits() > rnd(seed, j, 4) {
			f.cuts = append(f.cuts, cut{s: .5 + .38*rnd(seed, j, 5), side: 1, deep: .35 + .3*rnd(seed, j, 6)})
		}
		flights = append(flights, f)
	}
	j := 0
	for k := range nt {
		addFlight(m.v[1]*(.3+.62*float64(k)/float64(max(nt-1, 1))), .62, j)
		j++
	}
	for k := range ns {
		addFlight(lerp(m.v[1], m.v[2], (float64(k)+.5)/float64(ns)), .75, j)
		j++
	}
	for k := range np {
		addFlight(lerp(m.v[2], 1, (float64(k)+.3)/(float64(np)-.7)), 1, j)
		j++
	}
	lie(flights, clear)
	low, high := math.Inf(1), 0.0
	for _, f := range flights {
		for _, r := range f.roll {
			low = min(low, f.off-r*f.half[1]-f.camber-f.thick)
			high = max(high, f.off+r*f.half[0])
		}
	}
	// A folded wing lies on the body; a spread one hangs in the air about its sheet.
	ground := 0.0
	if at.Body != nil {
		ground = fold * (-low)
	}

	// topAt is how high the flight feathers come at v.
	topAt := func(v float64) float64 {
		best, h := math.Inf(1), 0.0
		for _, f := range flights {
			if d := math.Abs(f.v - v); d < best {
				best, h = d, f.off+max(f.roll[0], f.roll[1])*f.half[0]+f.thick
			}
		}
		return h
	}
	botAt := func(v float64) float64 {
		best, h := math.Inf(1), 0.0
		for _, f := range flights {
			if d := math.Abs(f.v - v); d < best {
				best, h = d, f.off-max(f.roll[0], f.roll[1])*f.half[1]-f.thick
			}
		}
		return h
	}
	type row struct{ q, len, part, wide float64 }
	// They are long enough to lie over the roots of the flight feathers when the wing closes.
	rows := []row{{.1, lerp(.62, .46, fold), .5, lerp(.3, .36, fold)}, {.34, lerp(.44, .32, fold), .3, lerp(.34, .42, fold)}, {.58, lerp(.3, .22, fold), .12, lerp(.42, .5, fold)}}
	step := 1.3*clear + thick
	put := func(f *flight, z func(s, y float64) float64) {
		f.at = func(s, y, dz float64) Vec {
			c := f.mid(s)
			return sh.point(c[0]+y*f.trail[0], c[1]+y*f.trail[1], ground+f.off-f.rollAt(s)*y+z(s, y)+dz)
		}
		p.feathers = append(p.feathers, &f.feather)
	}
	flat := func(s, y float64) float64 { return 0 }
	lo, hi := vec2{math.Inf(1), math.Inf(1)}, vec2{math.Inf(-1), math.Inf(-1)}
	for _, f := range flights {
		for _, c := range []vec2{f.mid(0), f.mid(.5), f.mid(1)} {
			for k := range c {
				lo[k], hi[k] = min(lo[k], c[k]-f.half[1]), max(hi[k], c[k]+f.half[1])
			}
		}
	}
	for _, c := range m.at {
		for k := range c {
			lo[k], hi[k] = min(lo[k], c[k]-.03*l), max(hi[k], c[k]+.03*l)
		}
	}
	if at.Body != nil && fold > 0 {
		sh.drape = smooth(.35, .95, s.Fold)
		sh.lay(at.Body, lo, hi, 1.2*l, .006*l)
	}
	for _, f := range flights {
		put(f, flat)
	}

	// The coverts lie over the roots of the flight feathers, and over each other, in rows that get shorter towards the leading edge; a spread wing has two rows of them on its lower side as well.
	sides := []float64{1}
	if fold < .6 {
		sides = append(sides, -1)
	}
	for _, side := range sides {
		for k, r := range rows {
			if side < 0 && k != 0 && k != 2 {
				continue
			}
			at := func(v float64) vec2 {
				a, b := m.bone(v), m.lead(v)
				return vec2{lerp(a[0], b[0], r.q), lerp(a[1], b[1], r.q)}
			}
			var out []*flight
			// The feathers are spaced evenly across the way they point.
			const fineSteps = 400
			need, run := 0.0, 0.0
			prev := at(.02)
			for i := 1; i <= fineSteps; i++ {
				v := lerp(.02, 1, float64(i)/fineSteps)
				c := at(v)
				d := polar(turn(v), 1)
				e := vec2{c[0] - prev[0], c[1] - prev[1]}
				run += math.Abs(e[0]*d[1]-e[1]*d[0]) + .3*math.Abs(e[0]*d[0]+e[1]*d[1])
				prev = c
				if run < need {
					continue
				}
				id := 1000*(k+1) + len(out) + int(500*(1-side))
				length := r.len * long(v) * (1 + .12*rough*(rnd(seed, id, 2)-.5))
				if v > m.v[2] {
					length *= lerp(1, .8, (v-m.v[2])/(1-m.v[2]))
				}
				w := .5 * r.wide * length * clamp(s.grow, 1, 1.6)
				need = run + 1.45*w
				f := &flight{root: c, v: v, dir: polar(turn(v)+.1*rough*(rnd(seed, id, 1)-.5), 1)}
				f.trail = vec2{-f.dir[1], f.dir[0]}
				f.length, f.half, f.tip, f.blunt = length, vec2{.92 * w, w}, .42, 2.1
				f.camber, f.thick, f.lid, f.soft = .16*w, thick, true, .35
				f.part, f.tone = r.part, .12*rough*(rnd(seed, id, 3)-.5)
				if .5*s.splits() > rnd(seed, id, 4) {
					f.cuts = []cut{{s: .55 + .3*rnd(seed, id, 5), side: int(2 * rnd(seed, id, 7)), deep: .45 + .3*rnd(seed, id, 6)}}
				}
				out = append(out, f)
			}
			lie(out, clear)
			height := (float64(k) + .9) * step
			for _, f := range out {
				base := topAt(f.v)
				if side < 0 {
					base = -botAt(f.v)
					height = (float64(k/2) + .9) * step
				}
				h := height
				off := f.off
				f.off = 0
				put(f, func(s, _ float64) float64 {
					z := base + h + off - .5*step*s
					if side > 0 {
						return z
					}
					return -z
				})
				if side < 0 {
					// Seen from below the vane is turned over, its own depth with it.
					over := f.at
					f.at = func(s, y, dz float64) Vec { return over(s, y, -dz) }
					for q := range f.roll {
						f.roll[q] = -f.roll[q]
					}
				}
			}
		}
	}

	// The leading edge closes the stack at the front, and the smallest coverts bend round it to either side.
	if r := or(s.Arm, .016); r > 0 {
		section := func(v float64) section {
			// Over the hand only the few coverts there hide what runs out behind.
			back := lerp(2.6, .9, smooth(m.v[2]-.22, m.v[2]-.02, v))
			c, e := m.lead(v), m.lead(min(v+.01, 1))
			d := m.lead(max(v-.01, 0))
			t := vec2{e[0] - d[0], e[1] - d[1]}
			q := math.Hypot(t[0], t[1])
			// fore is the way forward off the leading edge.
			fore := vec2{t[1] / q, -t[0] / q}
			if back := polar(turn(v), 1); fore[0]*back[0]+fore[1]*back[1] > 0 {
				fore = vec2{-fore[0], -fore[1]}
			}
			// Over the hand it thins out, and ends round, flush with the first primary.
			slim := 1 - smooth(m.v[2]-.05, 1, v)
			top := topAt(v) + (float64(len(rows))-.3)*step*lerp(.3, 1, slim)
			bottom := botAt(v)
			if fold < .6 {
				bottom -= 1.6 * step * lerp(.2, 1, slim)
			}
			deep := max((top-bottom)/2, r*l*(1-.55*v)*lerp(.55, 1, slim))
			wide := deep * 1.3
			if t := (v - .9) / .1; t > 0 {
				deep *= math.Sqrt(1 - .9*t*t)
			}
			return section{c, fore, ground + (top+bottom)/2, deep, wide, back}
		}
		p.limb(func(v, angle float64) Vec {
			e := section(v)
			x, h, _ := e.surface(angle)
			return sh.point(e.at[0]+e.fore[0]*x, e.at[1]+e.fore[1]*x, h)
		})
		p.marginal(s, sh, &m, section, clear, seed)
	}
	return p.ready(s, l)
}
