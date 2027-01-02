package sceneplume

import "math"

// section is a cut across a wing's leading edge: the edge itself, the way forward off it, the middle and the half axes of the oval round the arm, and how far it reaches back from its highest place for each metre it reaches forward: it runs out under the coverts like the section of a real wing.
type section struct {
	at, fore        vec2
	mid, deep, wide float64
	back            float64
}

// surface is the place of the oval at angle, 0 at the front of it and a quarter turn at the top, and the way out there.
func (e *section) surface(angle float64) (x, h float64, out vec2) {
	sin, cos := math.Sincos(angle)
	wide := e.wide
	if cos < 0 {
		wide *= e.back
	}
	n := math.Hypot(cos/wide, sin/e.deep)
	return cos*wide - .55*e.wide, e.mid + sin*e.deep, vec2{cos / wide / n, sin / e.deep / n}
}

// profile is how far before the leading edge and how high a feather is that left the oval at the angle from and has come d along it, over the top or, with side -1, under the bottom, and the way out of it there. Far enough back it goes on straight.
func (e *section) profile(from, d, side float64) (x, h float64, out vec2) {
	const bits, last = 24, 2.3
	angle, step, left := from, d/bits, d
	for left > 1e-9*d && angle < last {
		sin, cos := math.Sincos(angle)
		wide := e.wide
		if cos < 0 {
			wide *= e.back
		}
		angle += step / math.Hypot(wide*sin, e.deep*cos)
		left -= step
	}
	x, h, out = e.surface(side * angle)
	left = max(left, 0)
	// The stretch beyond flattens out over the coverts.
	return x - side*out[1]*left, h + .5*side*out[0]*left, out
}

// marginal lays the small coverts of the leading edge, from the front of it over the top and under the bottom.
func (p *Plumage) marginal(s *Spec, sh *sheet, m *arm, cut func(v float64) section, clear float64, seed int64) {
	rough, thick := s.ruffle(), .5*clear
	l := 0.0
	for k := 1; k < 4; k++ {
		l += math.Hypot(m.at[k][0]-m.at[k-1][0], m.at[k][1]-m.at[k-1][1])
	}
	for _, side := range []float64{1, -1} {
		for k, row := range []struct{ from, past float64 }{{1.5, .062}, {1.5, .036}, {1.5, .012}, {1.15, 0}, {.72, 0}, {.3, 0}, {-.12, 0}} {
			from := row.from
			if side < 0 && (from < 0 || row.past > .03) || s.grow > 1.5 && k&1 == 1 {
				continue
			}
			length := l * lerp(.09, .065, float64(k)/6)
			half := .3 * length * max(s.grow, 1)
			n := int(math.Round(.96 * l / (1.42 * half)))
			for j := range n + k&1 {
				v := .965 * clamp((float64(j)+.5-.5*float64(k&1))/float64(n), 0, 1)
				id := 7000 + 200*k + j + int(1000*(1-side))
				e := cut(v)
				size := lerp(1, .6, smooth(.6, 1, v)) * (1 + .12*rough*(rnd(seed, id, 2)-.5))
				trail := vec2{e.fore[1], -e.fore[0]}
				f := &feather{length: length * size, half: [2]float64{half * size, half * size}, tip: .5, blunt: 2, camber: .1 * half, thick: thick, lid: true, soft: .5, part: 0, tone: .12 * rough * (rnd(seed, id, 3) - .5)}
				over := .4 * clear * float64(j&1)
				f.at = func(s, y, z float64) Vec {
					x, h, out := e.profile(from, row.past*l*size+clamp(s, 0, 1)*f.length, side)
					rise := clear*(.2+2.4*s) + over + z
					x, h = x+out[0]*rise, h+out[1]*rise
					return sh.point(e.at[0]+e.fore[0]*x+trail[0]*y, e.at[1]+e.fore[1]*x+trail[1]*y, h)
				}
				p.feathers = append(p.feathers, f)
			}
		}
	}
}
