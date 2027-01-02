package sceneplume

import "math"

// sheet is the surface a wing's feathers lie in: the plane through org along a, out from the shoulder, and b, to the rear, raised along n by an arch for a spread wing and by what the body asks for a folded one.
type sheet struct {
	org, a, b, n Vec
	arch         func(a, b float64) float64
	// drape is how much of the height is the body's, sampled every cell from lo on.
	drape  float64
	lo     [2]float64
	cell   float64
	nx, ny int
	h      []float64
}

func (s *sheet) plane(a, b, h float64) Vec {
	return add(add(s.org, mul(s.a, a)), add(mul(s.b, b), mul(s.n, h)))
}

// height is how far the sheet stands over its plane.
func (s *sheet) height(a, b float64) float64 {
	h := (1 - s.drape) * s.arch(a, b)
	if s.drape > 0 {
		h += s.drape * s.body(a, b)
	}
	return h
}

// body reads the samples as a quadratic spline, which has no creases.
func (s *sheet) body(a, b float64) float64 {
	u, v := clamp((a-s.lo[0])/s.cell, 1, float64(s.nx)-2.001), clamp((b-s.lo[1])/s.cell, 1, float64(s.ny)-2.001)
	i, j := math.Floor(u+.5), math.Floor(v+.5)
	w := func(t float64) [3]float64 {
		return [3]float64{.5 * (.5 - t) * (.5 - t), .75 - t*t, .5 * (.5 + t) * (.5 + t)}
	}
	wu, wv := w(u-i), w(v-j)
	h := 0.0
	for y := range 3 {
		for x := range 3 {
			h += wu[x] * wv[y] * s.h[(int(j)+y-1)*s.nx+int(i)+x-1]
		}
	}
	return h
}

// point is z over the sheet at (a, b), along the sheet's own normal there.
func (s *sheet) point(a, b, z float64) Vec {
	e := .002 * (math.Abs(s.cell) + 1e-3) * 10
	h := s.height(a, b)
	da, db := (s.height(a+e, b)-h)/e, (s.height(a, b+e)-h)/e
	up := unit(sub(s.n, add(mul(s.a, da), mul(s.b, db))), s.n)
	return add(s.plane(a, b, h), mul(up, z))
}

// lay drapes the sheet over the body within the box from lo to hi of its plane, clear metres off it. Where the body turns away, and beyond its end, the sheet carries on without it.
func (s *sheet) lay(body Solid, lo, hi [2]float64, reach, clear float64) {
	const across = 44
	s.cell = max(hi[0]-lo[0], hi[1]-lo[1]) / across
	s.lo = [2]float64{lo[0] - 2*s.cell, lo[1] - 2*s.cell}
	s.nx, s.ny = int((hi[0]-lo[0])/s.cell)+6, int((hi[1]-lo[1])/s.cell)+6
	n := s.nx * s.ny
	s.h = make([]float64, n)
	on, floor := make([]bool, n), make([]float64, n)
	sum, hits := 0.0, 0
	for j := range s.ny {
		for i := range s.nx {
			k := j*s.nx + i
			floor[k] = math.Inf(-1)
			from := s.plane(s.lo[0]+float64(i)*s.cell, s.lo[1]+float64(j)*s.cell, reach)
			t, ok := body.meet(from, mul(s.n, -1), 2*reach)
			if !ok {
				continue
			}
			p := add(from, mul(s.n, -t))
			if dot(unit(body.slope(p), s.n), s.n) < .45 {
				continue
			}
			on[k], floor[k], s.h[k] = true, reach-t+clear, reach-t+clear
			sum += s.h[k]
			hits++
		}
	}
	if hits == 0 {
		s.drape = 0
		return
	}
	for k := range s.h {
		if !on[k] {
			s.h[k] = sum / float64(hits)
		}
	}
	spread := func(all bool) {
		for j := range s.ny {
			for i := range s.nx {
				k := j*s.nx + i
				if on[k] && !all {
					continue
				}
				total, w := 0.0, 0.0
				for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
					if x, y := i+d[0], j+d[1]; x >= 0 && x < s.nx && y >= 0 && y < s.ny {
						total, w = total+s.h[y*s.nx+x], w+1
					}
				}
				v := total / w
				if all {
					v = .5*s.h[k] + .5*v
				}
				s.h[k] = max(v, floor[k])
			}
		}
	}
	for range 160 {
		spread(false)
	}
	for range 14 {
		spread(true)
	}
}
