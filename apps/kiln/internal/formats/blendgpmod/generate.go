package blendgpmod

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// multiplyFading is the Multiple Strokes modifier's Fade flag.
const multiplyFading = 1 << 2

// multiply is the Multiple Strokes modifier: with more than one duplicate it replaces every stroke it lets in with that many copies, spread evenly from Distance on one side of the stroke to Distance on the other and all moved by Offset·Distance·2√3, the copies of all the strokes first, copy by copy, then the strokes it leaves out. Each point moves along t×N, where t is the mean of the directions of its two segments (its one segment at an end) and N the stroke's normal by Newell's method, or Z×(last − first) for a straight stroke; t×N is not normalised, so a point moves less where the stroke turns out of its plane. Fading scales the radius and opacity of copy c of n by 1 − factor·|1 − c/(n−1) − Center|.
func multiply(e *Eval, md blend.Modifier) error {
	v := md.Value
	n := int(v.Int("duplications"))
	if n <= 1 {
		return nil
	}
	dist, shift := v.Float("distance"), v.Float("offset")*v.Float("distance")*2*math.Sqrt(3)
	fade := v.Int("flag")&multiplyFading != 0
	sel := e.Strokes(md)
	in := map[int]bool{}
	for _, i := range sel {
		in[i] = true
	}
	var out []blend.Stroke
	for c := range n {
		f := float64(c) / float64(n-1)
		d := dist*(1-2*f) + shift
		thick, op := 1.0, 1.0
		if fade {
			k := math.Abs(1 - f - v.Float("fading_center"))
			thick, op = 1-v.Float("fading_thickness")*k, 1-v.Float("fading_opacity")*k
		}
		for _, i := range sel {
			s := cloneStroke(e.Drawing.Strokes[i])
			ps := points(&s)
			dirs := sideways(ps, s.Cyclic)
			for k := range ps {
				ps[k].pos = vadd(ps[k].pos, vscale(dirs[k], d))
				ps[k].radius *= thick
				ps[k].opacity *= op
			}
			setPoints(&s, ps)
			out = append(out, s)
		}
	}
	for i, s := range e.Drawing.Strokes {
		if !in[i] {
			out = append(out, s)
		}
	}
	e.Drawing.Strokes = out
	return nil
}

// sideways returns t×N for every point of a stroke (see multiply).
func sideways(ps []point, cyclic bool) [][3]float64 {
	var normal [3]float64
	for i, p := range ps {
		q := ps[(i+1)%len(ps)].pos
		a := p.pos
		normal[0] += (a[1] - q[1]) * (a[2] + q[2])
		normal[1] += (a[2] - q[2]) * (a[0] + q[0])
		normal[2] += (a[0] - q[0]) * (a[1] + q[1])
	}
	if vlen(normal) < 1e-6 && len(ps) > 1 {
		normal = vcross([3]float64{0, 0, 1}, vsub(ps[len(ps)-1].pos, ps[0].pos))
	}
	normal = vnorm(normal)
	out := make([][3]float64, len(ps))
	for i := range ps {
		out[i] = vcross(tangent(ps, i, cyclic), normal)
	}
	return out
}

// tangent returns the unit direction of a stroke at point i: the normalised sum of the directions of its two segments, that of its one segment at the end of an open stroke.
func tangent(ps []point, i int, cyclic bool) [3]float64 {
	n := len(ps)
	if n < 2 {
		return [3]float64{}
	}
	prev, next := i-1, i+1
	if cyclic {
		prev, next = (i+n-1)%n, (i+1)%n
	}
	var t [3]float64
	if prev >= 0 {
		t = vadd(t, vnorm(vsub(ps[i].pos, ps[prev].pos)))
	}
	if next < n {
		t = vadd(t, vnorm(vsub(ps[next].pos, ps[i].pos)))
	}
	return vnorm(t)
}

// Envelope modes (GreasePencilEnvelopeModifierMode).
const (
	envelopeDeform   = 0
	envelopeSegments = 1
	envelopeFills    = 2
)

// envelope is the Envelope modifier, which joins each point of a stroke to the point Spread points on, the indices clamped to an open stroke's ends and wrapped round a cyclic one, whose Spread is at most half its points: segment k of a stroke of n points joins points k − Spread and k, for every Skip + 1th k from 0 to n + Spread − 2. Segments mode adds each segment as a stroke of two points after all the strokes, and opens the cyclic strokes it envelopes; Fills mode replaces every stroke, those it leaves out too as Blender does, with a polygon for each segment k, the starts of segments k + Skip + 1 down to k followed by their ends. Their points have the radius times Thickness and the opacity times Strength, and the material Material Index names, the stroke's own when it names none. Deform mode moves each point to the middle of the envelope across the stroke and widens it to span it (see deformEnvelope), which is an approximation and noted.
func envelope(e *Eval, md blend.Modifier) error {
	v := md.Value
	spread, skip := max(int(v.Int("spread")), 1), max(int(v.Int("skip")), 0)
	thick, strength := v.Float("thickness"), v.Float("strength")
	mat := int(v.Int("mat_nr"))
	mode := v.Int("mode")
	if mode == envelopeDeform {
		e.Note("the Envelope modifier %s deforms its strokes by an approximation of Blender's envelope", md.Name)
		eachStroke(e, md, func(s *blend.Stroke, ps []point) []point { return deformEnvelope(ps, s.Cyclic, spread, thick) })
		return nil
	}
	var added []blend.Stroke
	for _, i := range e.Strokes(md) {
		src := &e.Drawing.Strokes[i]
		ps := points(src)
		n := len(ps)
		if n == 0 {
			continue
		}
		spread := spread
		if src.Cyclic {
			spread = max(min(spread, n/2), 1)
		}
		at := func(k int) point {
			if src.Cyclic {
				k = ((k % n) + n) % n
			} else {
				k = max(0, min(k, n-1))
			}
			p := ps[k]
			p.radius *= thick
			p.opacity *= strength
			return p
		}
		stroke := func(pts ...point) {
			s := cloneStroke(*src)
			s.Cyclic = false
			if mat >= 0 {
				s.Material = mat
			}
			setPoints(&s, pts)
			added = append(added, s)
		}
		for k := 0; k < n+spread-1; k += skip + 1 {
			if mode == envelopeSegments {
				stroke(at(k-spread), at(k))
				continue
			}
			var pts []point
			for j := k + skip + 1; j >= k; j-- {
				pts = append(pts, at(j-spread))
			}
			for j := k + skip + 1; j >= k; j-- {
				pts = append(pts, at(j))
			}
			stroke(pts...)
		}
		src.Cyclic = false
	}
	if mode == envelopeFills {
		e.Drawing.Strokes = added
		return nil
	}
	e.Drawing.Strokes = append(e.Drawing.Strokes, added...)
	return nil
}

// deformEnvelope moves every point of a stroke, but the ends of an open one, into its envelope: for each j from i − Spread to i − 1 it takes the line through points j and j + Spread + 1 and the circle through point i, centred along the direction across the stroke towards the line (the part of the way to the line's nearest point square to the stroke), that touches the line, no larger than the circles through point i and any other point within Spread of it on that side. Of the far sides of those circles and the point itself, the two furthest apart give the new centre, halfway between them, and the new radius, half their distance plus Thickness times the point's radius. Blender's envelope matches this for strokes in a plane and differs elsewhere, which is why it is noted.
func deformEnvelope(ps []point, cyclic bool, spread int, thick float64) []point {
	n := len(ps)
	out := make([]point, n)
	copy(out, ps)
	idx := func(k int) int {
		if cyclic {
			return ((k % n) + n) % n
		}
		return max(0, min(k, n-1))
	}
	for i := range ps {
		if !cyclic && (i == 0 || i == n-1) || n < 3 {
			continue
		}
		p := ps[i].pos
		t := tangent(ps, i, cyclic)
		ends := [][3]float64{p}
		for j0 := i - spread; j0 < i; j0++ {
			j := idx(j0)
			k := idx(j0 + spread + 1)
			a, b := ps[j].pos, ps[k].pos
			u := vnorm(vsub(b, a))
			if vlen(u) == 0 {
				continue
			}
			near := vadd(a, vscale(u, vdot(vsub(p, a), u)))
			w := vsub(near, p)
			m := vnorm(vsub(w, vscale(t, vdot(w, t))))
			if vlen(m) == 0 {
				continue
			}
			s, ok := tangentCircle(p, m, a, u)
			if !ok {
				continue
			}
			for q0 := i - spread; q0 <= i+spread; q0++ {
				if q0 == i || !cyclic && (q0 < 0 || q0 >= n) {
					continue
				}
				q := idx(q0)
				d := vsub(ps[q].pos, p)
				if dn := vdot(d, m); dn > 1e-12 {
					s = min(s, vdot(d, d)/(2*dn))
				}
			}
			ends = append(ends, vadd(p, vscale(m, 2*s)))
		}
		var best float64
		c := p
		for x := range ends {
			for y := x + 1; y < len(ends); y++ {
				if d := vlen(vsub(ends[x], ends[y])); d > best {
					best, c = d, vscale(vadd(ends[x], ends[y]), 0.5)
				}
			}
		}
		out[i].pos = c
		out[i].radius = best/2 + thick*ps[i].radius
	}
	return out
}

// tangentCircle returns s > 0, the smallest, for which the circle centred at p + s·m with radius s touches the line through a along unit u.
func tangentCircle(p, m, a, u [3]float64) (float64, bool) {
	r := vsub(p, a)
	r = vsub(r, vscale(u, vdot(r, u)))
	mp := vsub(m, vscale(u, vdot(m, u)))
	qa, qb, qc := vdot(mp, mp)-1, 2*vdot(r, mp), vdot(r, r)
	var roots []float64
	if math.Abs(qa) < 1e-12 {
		if math.Abs(qb) > 1e-12 {
			roots = append(roots, -qc/qb)
		}
	} else if disc := qb*qb - 4*qa*qc; disc >= 0 {
		roots = append(roots, (-qb+math.Sqrt(disc))/(2*qa), (-qb-math.Sqrt(disc))/(2*qa))
	}
	s, ok := math.Inf(1), false
	for _, x := range roots {
		if x > 0 && x < s {
			s, ok = x, true
		}
	}
	return s, ok
}

func vadd(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func vsub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func vscale(a [3]float64, k float64) [3]float64 {
	return [3]float64{a[0] * k, a[1] * k, a[2] * k}
}
func vdot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func vlen(a [3]float64) float64    { return math.Sqrt(vdot(a, a)) }
func vcross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// vnorm returns a scaled to unit length, the zero vector as it is.
func vnorm(a [3]float64) [3]float64 {
	if l := vlen(a); l > 0 {
		return vscale(a, 1/l)
	}
	return a
}
