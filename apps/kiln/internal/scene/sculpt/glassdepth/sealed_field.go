package glassdepth

import "math"

// Field is glass beside what is opaque, each as its signed distance, and the box of what is opaque at a place.
type Field struct {
	Glass, Opaque func(p [3]float64) float64
	Whose         func(p [3]float64) Box
}

// Piece is one of the shapes a glass is made of: its box and signed distance.
type Piece struct {
	Box Box
	At  func(p [3]float64) float64
}

// Sealed is [Sealed] for the glass of f, which pieces make: how much of its surface is open and how much of that lies on something.
func (f Field) Sealed(pieces []Piece) (on, all float64) {
	const grid, steps = 12, 64
	for _, pc := range pieces {
		lo, side := pc.Box[0], sub(pc.Box[1], pc.Box[0])
		second, _ := pc.Box.size()
		if !(second > 0) || math.IsInf(second, 0) {
			continue
		}
		reach, off := pc.Box.Reach(), 1e-3*second
		for look := range 6 * grid * grid {
			ax, back, u, v := look%3, look/3%2, look/6%grid, look/6/grid
			b, c := (ax+1)%3, (ax+2)%3
			var p, d [3]float64
			p[ax], d[ax] = lo[ax], 1
			if back == 1 {
				p[ax], d[ax] = lo[ax]+side[ax], -1
			}
			p[b], p[c] = lo[b]+side[b]*(float64(u)+0.5)/grid, lo[c]+side[c]*(float64(v)+0.5)/grid
			// Where the ray meets the shape.
			step, t, in := side[ax]/steps, 0.0, false
			for t <= side[ax] {
				s := pc.At(along(p, d, t))
				if s <= 0 {
					in = true
					break
				}
				t += max(s, step)
			}
			if !in {
				continue
			}
			a, z := max(t-max(step, pc.At(along(p, d, max(t-step, 0)))), 0), t
			for range 24 {
				if m := (a + z) / 2; pc.At(along(p, d, m)) > 0 {
					a = m
				} else {
					z = m
				}
			}
			p = along(p, d, z)
			if f.Glass(p) > off {
				continue // cut away
			}
			n := [3]float64{}
			for c := range 3 {
				q, r := p, p
				q[c], r[c] = q[c]+off/2, r[c]-off/2
				n[c] = f.Glass(q) - f.Glass(r)
			}
			l := math.Sqrt(dot(n, n))
			if !(l > 0) {
				continue
			}
			n = scale(n, 1/l)
			facing := -dot(n, d)
			if facing < 1/math.Sqrt(3) {
				continue // for a ray along another axis
			}
			if f.Glass(along(p, n, 2*off)) <= 0 || f.hidden(pc.Box, along(p, n, 2*off), n, reach) {
				continue
			}
			area := side[b] * side[c] / (grid * grid) / facing
			all += area
			if f.lies(pc.Box, along(p, n, -2*off), scale(n, -1), reach) {
				on += area
			}
		}
	}
	return on, all
}

// hidden reports whether something lies on the glass in box at p, whose surface faces n.
func (f Field) hidden(box Box, p, n [3]float64, reach float64) bool {
	for t := 0.0; t <= reach; {
		s := f.Opaque(along(p, n, t))
		if s <= 0 {
			return t == 0 || !box.Shows(f.Whose(along(p, n, t)), t)
		}
		t += max(s, reach/16)
	}
	return false
}

// lies reports whether the glass in box, entered at p along d, lies on something.
func (f Field) lies(box Box, p, d [3]float64, reach float64) bool {
	far := 2 * math.Sqrt(dot(sub(box[1], box[0]), sub(box[1], box[0])))
	left := -1.0
	for t := 0.0; t <= far; {
		q := along(p, d, t)
		s, g := f.Opaque(q), f.Glass(q)
		if g > 0 && left < 0 {
			left = t
		} else if g <= 0 {
			left = -1
		}
		gap := 0.0
		if left >= 0 {
			gap = t - left
		}
		if s <= 0 {
			return !box.Shows(f.Whose(q), gap)
		}
		if gap > reach {
			return false
		}
		t += max(min(s, math.Abs(g)), reach/16)
	}
	return false
}

func along(p, d [3]float64, t float64) [3]float64 {
	return [3]float64{p[0] + t*d[0], p[1] + t*d[1], p[2] + t*d[2]}
}
