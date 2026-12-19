package sewing

import (
	"fmt"
	"math"
)

// v2 is a point or direction in a panel's plane, in centimetres.
type v2 = [2]float64

func sub2(a, b v2) v2           { return v2{a[0] - b[0], a[1] - b[1]} }
func add2(a, b v2) v2           { return v2{a[0] + b[0], a[1] + b[1]} }
func scale2(a v2, s float64) v2 { return v2{a[0] * s, a[1] * s} }
func dot2(a, b v2) float64      { return a[0]*b[0] + a[1]*b[1] }
func cross2(a, b v2) float64    { return a[0]*b[1] - a[1]*b[0] }
func len2(a v2) float64         { return math.Hypot(a[0], a[1]) }
func lerp2(a, b v2, t float64) v2 {
	return v2{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
}

// curveSamples is how many straight pieces an arc or a Bézier edge is flattened into before it is resampled.
const curveSamples = 64

// edgePath flattens edge i of an outline into a polyline from point i to point i+1.
func edgePath(outline []Point, i int) ([]v2, error) {
	p := outline[i]
	a, b := p.At, outline[(i+1)%len(outline)].At
	switch {
	case p.Through != nil:
		return arcPath(a, *p.Through, b)
	case len(p.Controls) == 1:
		c := p.Controls[0]
		out := make([]v2, curveSamples+1)
		for k := range out {
			t := float64(k) / curveSamples
			out[k] = lerp2(lerp2(a, c, t), lerp2(c, b, t), t)
		}
		return out, nil
	case len(p.Controls) == 2:
		c1, c2 := p.Controls[0], p.Controls[1]
		out := make([]v2, curveSamples+1)
		for k := range out {
			t := float64(k) / curveSamples
			ab, bc, cd := lerp2(a, c1, t), lerp2(c1, c2, t), lerp2(c2, b, t)
			out[k] = lerp2(lerp2(ab, bc, t), lerp2(bc, cd, t), t)
		}
		return out, nil
	}
	return []v2{a, b}, nil
}

// arcPath is the circular arc from a through m to b.
func arcPath(a, m, b v2) ([]v2, error) {
	d := 2 * cross2(sub2(m, a), sub2(b, a))
	if math.Abs(d) < 1e-9 {
		return []v2{a, b}, nil // collinear: the arc is the straight edge
	}
	am, ab := sub2(m, a), sub2(b, a)
	ux := (ab[1]*dot2(am, am) - am[1]*dot2(ab, ab)) / d
	uy := (am[0]*dot2(ab, ab) - ab[0]*dot2(am, am)) / d
	c := v2{a[0] + ux, a[1] + uy}
	r := math.Hypot(ux, uy)
	angle := func(p v2) float64 { return math.Atan2(p[1]-c[1], p[0]-c[0]) }
	t0, tm, t1 := angle(a), angle(m), angle(b)
	// sweep from t0 to t1 the way that passes tm
	norm := func(x float64) float64 {
		for x < 0 {
			x += 2 * math.Pi
		}
		for x >= 2*math.Pi {
			x -= 2 * math.Pi
		}
		return x
	}
	sweep := norm(t1 - t0)
	if norm(tm-t0) > sweep {
		sweep -= 2 * math.Pi
	}
	if r*math.Abs(sweep) > 4*maxCoordCM {
		return nil, fmt.Errorf("an arc through %v is too large", m)
	}
	out := make([]v2, curveSamples+1)
	for k := range out {
		t := t0 + sweep*float64(k)/curveSamples
		out[k] = v2{c[0] + r*math.Cos(t), c[1] + r*math.Sin(t)}
	}
	out[0], out[curveSamples] = a, b
	return out, nil
}

// pathLength is a polyline's length.
func pathLength(p []v2) float64 {
	l := 0.0
	for i := 1; i < len(p); i++ {
		l += len2(sub2(p[i], p[i-1]))
	}
	return l
}

// resample returns n+1 points along polyline p, evenly spaced by length, its ends exactly p's.
func resample(p []v2, n int) []v2 {
	total := pathLength(p)
	out := make([]v2, 0, n+1)
	out = append(out, p[0])
	seg, acc := 1, 0.0
	for k := 1; k < n; k++ {
		target := total * float64(k) / float64(n)
		for seg < len(p)-1 && acc+len2(sub2(p[seg], p[seg-1])) < target {
			acc += len2(sub2(p[seg], p[seg-1]))
			seg++
		}
		l := len2(sub2(p[seg], p[seg-1]))
		t := 0.0
		if l > 0 {
			t = (target - acc) / l
		}
		out = append(out, lerp2(p[seg-1], p[seg], min(max(t, 0), 1)))
	}
	return append(out, p[len(p)-1])
}

// apportion splits n pieces among lengths in proportion, each getting at least one, by largest remainder with ties to the earlier.
func apportion(lengths []float64, n int) []int {
	out := make([]int, len(lengths))
	total := 0.0
	for _, l := range lengths {
		total += l
	}
	n = max(n, len(lengths))
	rest := n - len(lengths)
	rem := make([]float64, len(lengths))
	for i, l := range lengths {
		share := 0.0
		if total > 0 {
			share = float64(rest) * l / total
		}
		out[i] = 1 + int(math.Floor(share))
		rem[i] = share - math.Floor(share)
	}
	given := 0
	for _, c := range out {
		given += c
	}
	for given < n {
		best := 0
		for i := range rem {
			if rem[i] > rem[best] {
				best = i
			}
		}
		out[best]++
		rem[best] = -1
		given++
	}
	return out
}

// pointInPolygon reports whether p lies inside the closed polygon poly, by the even-odd rule.
func pointInPolygon(poly []v2, p v2) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// segDist is the distance from p to segment a-b.
func segDist(p, a, b v2) float64 {
	ab := sub2(b, a)
	l := dot2(ab, ab)
	t := 0.0
	if l > 0 {
		t = min(max(dot2(sub2(p, a), ab)/l, 0), 1)
	}
	return len2(sub2(p, lerp2(a, b, t)))
}

// polygonArea is the signed area of a closed polygon, positive counter-clockwise.
func polygonArea(poly []v2) float64 {
	a := 0.0
	for i := range poly {
		a += cross2(poly[i], poly[(i+1)%len(poly)])
	}
	return a / 2
}

// selfIntersects reports whether two non-adjacent sides of a closed polygon cross.
func selfIntersects(poly []v2) bool {
	n := len(poly)
	cross := func(a, b, c, d v2) bool {
		d1, d2 := cross2(sub2(b, a), sub2(c, a)), cross2(sub2(b, a), sub2(d, a))
		d3, d4 := cross2(sub2(d, c), sub2(a, c)), cross2(sub2(d, c), sub2(b, c))
		return d1*d2 < 0 && d3*d4 < 0
	}
	for i := range n {
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			if cross(poly[i], poly[(i+1)%n], poly[j], poly[(j+1)%n]) {
				return true
			}
		}
	}
	return false
}
