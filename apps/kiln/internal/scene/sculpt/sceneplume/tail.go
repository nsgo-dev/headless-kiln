package sceneplume

import "math"

// FanPlace is where a tail's fan grows: its root, the way it points and the way its upper side looks.
type FanPlace struct {
	Root, Along, Up Vec
	Length          float64
}

// Fan lays the feathers of a tail, the middle ones over the outer, with two rows of coverts over their roots and one under them.
func Fan(s *Spec, at FanPlace, seed int64) (*Plumage, error) {
	if err := s.check("fan"); err != nil {
		return nil, err
	}
	l := at.Length
	back := unit(at.Along, Vec{0, 0, -1})
	up := off(at.Up, back, Vec{0, 1, 0})
	side := cross(back, up)
	sh := &sheet{org: at.Root, a: side, b: back, n: up, arch: func(a, b float64) float64 { return -.25 * a * a / l }}
	p := &Plumage{Shape: "fan"}
	lift, rough := or(s.Lift, 1), s.ruffle()
	clear := .007 * l * lift
	thick := .5 * clear
	row := func(count int, spread, length, wide, part, z float64, id int, flip bool) {
		half := make([]*flight, 0, count)
		for j := range count {
			// From the middle out, to either side in turn.
			k := float64(j) - float64(count-1)/2
			u := 0.0
			if count > 1 {
				u = 2 * k / float64(count-1)
			}
			f := &flight{root: vec2{.055 * l * u * math.Sqrt(float64(count)/12), 0}, v: u}
			angle := math.Pi/2 - spread/2*u + .02*rough*(rnd(seed, id+j, 1)-.5)
			f.dir = polar(angle, 1)
			f.trail = vec2{-math.Copysign(1, u) * f.dir[1], math.Copysign(1, u) * f.dir[0]}
			f.length = length * (1 - .25*or(s.Pointed, .15)*u*u) * (1 + .04*rough*(rnd(seed, id+j, 2)-.5))
			if or(s.Pointed, .15) < 0 {
				// A forked tail is shortest in the middle.
				f.length = length * (1 + .55**s.Pointed*(1-math.Abs(u)))
			}
			f.half = [2]float64{wide * lerp(1, .7, math.Abs(u)), wide}
			f.tip, f.blunt = .16, 2.3
			f.bend = -.04 * math.Abs(u)
			f.camber, f.thick, f.kind = .1*wide, thick, flightFeather
			f.part, f.tone = part, .1*rough*(rnd(seed, id+j, 3)-.5)
			if s.splits() > rnd(seed, id+j, 4) {
				f.cuts = []cut{{s: .5 + .35*rnd(seed, id+j, 5), side: int(2 * rnd(seed, id+j, 6)), deep: .4 + .3*rnd(seed, id+j, 7)}}
			}
			half = append(half, f)
		}
		mid := (count - 1) / 2
		out := [2][]*flight{}
		for j := mid; j >= 0; j-- {
			out[0] = append(out[0], half[j])
		}
		for j := count - 1 - mid; j < count; j++ {
			out[1] = append(out[1], half[j])
		}
		for q, f := range out {
			lie(f, clear)
			for i, g := range f {
				if q == 1 && i == 0 && count%2 == 1 {
					// The middle feather is in both halves.
					g.roll = [5]float64{}
					continue
				}
				if i == 0 {
					g.roll = [5]float64{}
					if q == 1 {
						g.off -= clear
					}
				}
				if i > 0 {
					g.off -= .6 * clear
				}
				if q == 1 && i > 0 && count%2 == 0 {
					g.off -= clear
				}
			}
		}
		for _, f := range half {
			f.at = func(s, y, dz float64) Vec {
				c := f.mid(s)
				h := z + f.off - f.rollAt(s)*y + dz
				if flip {
					h = -z - f.off + f.rollAt(s)*y - dz
				}
				return sh.point(c[0]+y*f.trail[0], c[1]+y*f.trail[1], h)
			}
			p.feathers = append(p.feathers, &f.feather)
		}
	}
	n, spread := orInt(s.Count, 12), or(s.Spread, .55)
	wide := or(s.Width, 0) * l / 2
	if s.Width == nil {
		wide = max(.085*l, .62*spread*l/float64(max(n, 2)))
	}
	row(n, spread, l, wide, 1, 0, 0, false)
	if n > 2 {
		c := max(n*2/3, 3)
		row(c, spread*.9, .42*l, max(.075*l, .3*spread*l/float64(c)), .35, 3.2*clear, 100, false)
		row(c-1, spread*.8, .24*l, max(.06*l, .2*spread*l/float64(c)), 0, 6.4*clear, 200, false)
		row(c-1, spread*.85, .36*l, max(.07*l, .28*spread*l/float64(c)), .2, (2+.6*float64(n)/2)*clear, 300, true)
	}
	p.palette = palette{step: true, over: 1}
	return p.ready(s, l)
}

// Plume lays count long thin feathers along line, from its root to its tip, that open by the spread of the spec; up is the way their upper side looks.
func Plume(s *Spec, line []Vec, up Vec, seed int64) (*Plumage, error) {
	if err := s.check("plume"); err != nil {
		return nil, err
	}
	path, total := through(line)
	along := func(t float64) (Vec, Vec) {
		q := t * float64(len(path)-1)
		k := min(max(int(q), 0), len(path)-2)
		return mix(path[k], path[k+1], q-float64(k)), unit(sub(path[k+1], path[k]), Vec{0, 0, -1})
	}
	_, first := along(0)
	side := unit(cross(first, off(up, first, Vec{0, 1, 0})), Vec{1, 0, 0})
	n, spread, rough := orInt(s.Count, 5), or(s.Spread, .35), s.ruffle()
	p := &Plumage{Shape: "plume"}
	thick := .006 * total * math.Sqrt(or(s.Width, .09)/.09)
	for j := range n {
		u := 0.0
		if n > 1 {
			u = 2*float64(j)/float64(n-1) - 1
		}
		size := (1 - .3*u*u) * (1 - .3*rough*rnd(seed, j, 1))
		// Every other feather lies over its neighbours.
		rise := (float64(j%2)*1.4 + .6*(1-math.Abs(u))) * thick * or(s.Lift, 1)
		tilt := spread * .35 * (rnd(seed, j, 2) - .5) * (.4 + rough)
		sn, cs := math.Sincos(spread / 2 * u)
		f := &feather{length: size * total, tip: .5, blunt: 1.5, thick: thick, kind: flightFeather, part: float64(j) / float64(max(n-1, 1)), tone: .1 * rough * (rnd(seed, j, 3) - .5)}
		w := or(s.Width, .09) * total / 2 * (1 - .25*rough*rnd(seed, j, 4))
		f.half, f.camber = [2]float64{w, w}, .15*w
		base := path[0]
		turn := func(v Vec) Vec {
			// About the root: aside by its place in the spread, and a little up or down.
			x := dot(v, side)
			rest := sub(v, mul(side, x))
			out := add(mul(rest, cs), mul(side, x*cs+norm(rest)*sn))
			return add(out, mul(off(up, first, Vec{0, 1, 0}), norm(v)*math.Sin(tilt)))
		}
		f.at = func(s, y, z float64) Vec {
			q, d := along(clamp(s*size, 0, 1))
			d = unit(turn(d), d)
			upward := off(up, d, Vec{0, 1, 0})
			across := cross(d, upward)
			c := add(base, turn(sub(q, base)))
			c = add(c, mul(side, .5*w*u))
			return add(add(c, mul(across, y)), mul(upward, rise*smooth(0, .15, s)+z))
		}
		p.feathers = append(p.feathers, f)
	}
	p.palette = palette{along: true}
	return p.ready(s, total)
}

// through is the curve through the points of line, evenly divided, and its length.
func through(line []Vec) ([]Vec, float64) {
	var fine []Vec
	at := func(k int) Vec {
		switch {
		case k < 0:
			return sub(mul(line[0], 2), line[1])
		case k >= len(line):
			return sub(mul(line[len(line)-1], 2), line[len(line)-2])
		}
		return line[k]
	}
	for k := 0; k+1 < len(line); k++ {
		a, b, c, d := at(k-1), at(k), at(k+1), at(k+2)
		for i := range 24 {
			t := float64(i) / 24
			var q Vec
			for x := range 3 {
				q[x] = .5 * (2*b[x] + (c[x]-a[x])*t + (2*a[x]-5*b[x]+4*c[x]-d[x])*t*t + (3*b[x]-a[x]-3*c[x]+d[x])*t*t*t)
			}
			fine = append(fine, q)
		}
	}
	fine = append(fine, line[len(line)-1])
	return even(fine, 64)
}

// even divides the polyline into n parts of one length, and returns its length.
func even(line []Vec, n int) ([]Vec, float64) {
	run := make([]float64, len(line))
	for k := 1; k < len(line); k++ {
		run[k] = run[k-1] + norm(sub(line[k], line[k-1]))
	}
	total := run[len(run)-1]
	out := []Vec{line[0]}
	k := 1
	for i := 1; i < n; i++ {
		want := total * float64(i) / float64(n)
		for k < len(line)-1 && run[k] < want {
			k++
		}
		out = append(out, mix(line[k-1], line[k], clamp((want-run[k-1])/max(run[k]-run[k-1], 1e-12), 0, 1)))
	}
	return append(out, line[len(line)-1]), total
}
