package blendgpmod

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// point is one point of a stroke with every value it carries, so the modifiers that make, move or merge points blend them all alike.
type point struct {
	pos                       [3]float64
	radius, opacity, rotation float64
	color                     [4]float64
	weights                   []blend.Weight
}

// points returns the points of s.
func points(s *blend.Stroke) []point {
	ps := make([]point, len(s.Positions))
	for i, x := range s.Positions {
		p := point{pos: [3]float64{float64(x[0]), float64(x[1]), float64(x[2])}, radius: float64(s.Radius[i]), opacity: float64(s.Opacity[i])}
		if s.Colors != nil {
			for k, c := range s.Colors[i] {
				p.color[k] = float64(c)
			}
		}
		if i < len(s.Weights) {
			p.weights = s.Weights[i]
		}
		if i < len(s.Rotation) {
			p.rotation = float64(s.Rotation[i])
		}
		ps[i] = p
	}
	return ps
}

// setPoints replaces the points of s with ps, keeping its vertex colours, weights and rotations absent when it had none.
func setPoints(s *blend.Stroke, ps []point) {
	colors, weights, rotations := s.Colors != nil, s.Weights != nil, s.Rotation != nil
	// The points' recorded times no longer fit points that are not the stroke's own.
	if len(ps) != len(s.DeltaTime) {
		s.DeltaTime = nil
	}
	s.Weights = nil
	if weights {
		s.Weights = make([][]blend.Weight, len(ps))
	}
	s.Positions = make([][3]float32, len(ps))
	s.Radius = make([]float32, len(ps))
	s.Opacity = make([]float32, len(ps))
	s.Colors = nil
	if colors {
		s.Colors = make([][4]float32, len(ps))
	}
	s.Rotation = nil
	if rotations {
		s.Rotation = make([]float32, len(ps))
	}
	for i, p := range ps {
		s.Positions[i] = [3]float32{float32(p.pos[0]), float32(p.pos[1]), float32(p.pos[2])}
		s.Radius[i], s.Opacity[i] = float32(p.radius), float32(p.opacity)
		if colors {
			s.Colors[i] = [4]float32{float32(p.color[0]), float32(p.color[1]), float32(p.color[2]), float32(p.color[3])}
		}
		if weights {
			s.Weights[i] = p.weights
		}
		if rotations {
			s.Rotation[i] = float32(p.rotation)
		}
	}
}

// sum returns Σ w[i]·ps[i] over every value of the points, vertex group by vertex group for their weights.
func sum(ps []point, w []float64) point {
	var out point
	for i, p := range ps {
		for _, pw := range p.weights {
			k := slices.IndexFunc(out.weights, func(x blend.Weight) bool { return x.Group == pw.Group })
			if k < 0 {
				out.weights = append(out.weights, blend.Weight{Group: pw.Group})
				k = len(out.weights) - 1
			}
			out.weights[k].Weight += float32(w[i]) * pw.Weight
		}
		for k := range 3 {
			out.pos[k] += w[i] * p.pos[k]
		}
		out.radius += w[i] * p.radius
		out.opacity += w[i] * p.opacity
		out.rotation += w[i] * p.rotation
		for k := range 4 {
			out.color[k] += w[i] * p.color[k]
		}
	}
	return out
}

// lerp returns the point a fraction t of the way from a to b.
func lerp(a, b point, t float64) point {
	return sum([]point{a, b}, []float64{1 - t, t})
}

func dist(a, b point) float64 {
	return math.Sqrt((a.pos[0]-b.pos[0])*(a.pos[0]-b.pos[0]) + (a.pos[1]-b.pos[1])*(a.pos[1]-b.pos[1]) + (a.pos[2]-b.pos[2])*(a.pos[2]-b.pos[2]))
}

// eachStroke calls fn on the points of every stroke md lets in and stores what it returns.
func eachStroke(e *Eval, md blend.Modifier, fn func(s *blend.Stroke, ps []point) []point) {
	for _, i := range e.Strokes(md) {
		s := &e.Drawing.Strokes[i]
		if len(s.Positions) == 0 {
			continue
		}
		setPoints(s, fn(s, points(s)))
	}
}

// subdivide is the Subdivide modifier: each level adds a point halfway along every segment (the closing one of a cyclic stroke too); Catmull-Clark also moves every old point to (previous + 6·itself + next) / 8, the first and last points of an open stroke staying put, which is the cubic B-spline's subdivision. The other values are interpolated linearly in both.
func subdivide(e *Eval, md blend.Modifier) error {
	v := md.Value
	simple := v.Int("type") == 1
	levels := int(v.Int("level"))
	eachStroke(e, md, func(s *blend.Stroke, ps []point) []point {
		for range levels {
			n := len(ps)
			if n < 2 {
				break
			}
			segs := n - 1
			if s.Cyclic {
				segs = n
			}
			out := make([]point, 0, n+segs)
			for i := range n {
				p := ps[i]
				if !simple && (s.Cyclic || i > 0 && i < n-1) {
					p.pos = sum([]point{ps[(i+n-1)%n], ps[i], ps[(i+1)%n]}, []float64{1.0 / 8, 6.0 / 8, 1.0 / 8}).pos
				}
				out = append(out, p)
				if i < segs {
					out = append(out, lerp(ps[i], ps[(i+1)%n], 0.5))
				}
			}
			ps = out
		}
		return ps
	})
	return nil
}

// Simplify modes (GreasePencilSimplifyModifierMode).
const (
	simplifyFixed    = 0
	simplifyAdaptive = 1
	simplifySample   = 2
	simplifyMerge    = 3
)

// simplify is the Simplify modifier. Fixed drops every other point, keeping the last, Step times; Adaptive keeps the points the Ramer-Douglas-Peucker algorithm does with the factor as its tolerance; Sample puts points evenly along the stroke, one more than the times the sample length fits in its length, their values interpolated; Merge replaces each run of inner points closer than the distance to the run's first one with their mean.
func simplify(e *Eval, md blend.Modifier) error {
	v := md.Value
	mode := v.Int("mode")
	if mode == simplifySample && v.Float("sharp_threshold") > 0 {
		return unsupported("keeping sharp corners when sampling")
	}
	eachStroke(e, md, func(s *blend.Stroke, ps []point) []point {
		switch mode {
		case simplifyFixed:
			for range int(v.Int("step")) {
				if len(ps) <= 2 {
					break
				}
				var out []point
				for i := 0; i < len(ps)-1; i += 2 {
					out = append(out, ps[i])
				}
				ps = append(out, ps[len(ps)-1])
			}
		case simplifyAdaptive:
			ps = rdp(ps, v.Float("factor"))
		case simplifySample:
			ps = sample(ps, s.Cyclic, v.Float("length"))
		case simplifyMerge:
			ps = merge(ps, v.Float("distance"))
		}
		return ps
	})
	return nil
}

// rdp keeps the first and last points and, recursively, the point farthest from the segment between two kept ones while it is farther than eps.
func rdp(ps []point, eps float64) []point {
	if len(ps) < 3 {
		return ps
	}
	keep := make([]bool, len(ps))
	keep[0], keep[len(ps)-1] = true, true
	var walk func(lo, hi int)
	walk = func(lo, hi int) {
		best, at := -1.0, -1
		for i := lo + 1; i < hi; i++ {
			if d := segDist(ps[i].pos, ps[lo].pos, ps[hi].pos); d > best {
				best, at = d, i
			}
		}
		if at >= 0 && best > eps {
			keep[at] = true
			walk(lo, at)
			walk(at, hi)
		}
	}
	walk(0, len(ps)-1)
	var out []point
	for i, k := range keep {
		if k {
			out = append(out, ps[i])
		}
	}
	return out
}

// segDist returns the distance from p to the segment from a to b.
func segDist(p, a, b [3]float64) float64 {
	var ab, ap [3]float64
	var l2, t float64
	for k := range 3 {
		ab[k], ap[k] = b[k]-a[k], p[k]-a[k]
		l2 += ab[k] * ab[k]
		t += ab[k] * ap[k]
	}
	if l2 > 0 {
		t = min(max(t/l2, 0), 1)
	} else {
		t = 0
	}
	var d float64
	for k := range 3 {
		x := ap[k] - ab[k]*t
		d += x * x
	}
	return math.Sqrt(d)
}

// sample puts points evenly along the stroke's segments, the closing one too when cyclic.
func sample(ps []point, cyclic bool, length float64) []point {
	n := len(ps)
	if n < 2 || length <= 0 {
		return ps
	}
	path := ps
	if cyclic {
		path = append(append([]point(nil), ps...), ps[0])
	}
	acc := []float64{0}
	for i := 1; i < len(path); i++ {
		acc = append(acc, acc[i-1]+dist(path[i-1], path[i]))
	}
	total := acc[len(acc)-1]
	count := int(total/length) + 1
	segs := count - 1
	if cyclic {
		segs = count
	}
	out := make([]point, 0, count)
	j := 0
	for k := range count {
		at := total * float64(k) / float64(segs)
		for j < len(path)-2 && acc[j+1] < at {
			j++
		}
		t := 0.0
		if l := acc[j+1] - acc[j]; l > 0 {
			t = min(max((at-acc[j])/l, 0), 1)
		}
		out = append(out, lerp(path[j], path[j+1], t))
	}
	return out
}

// merge replaces each run of inner points closer than d to the run's first point with their mean, the end points staying as they are.
func merge(ps []point, d float64) []point {
	n := len(ps)
	if n < 3 {
		return ps
	}
	out := []point{ps[0]}
	for i := 1; i < n-1; {
		j := i + 1
		for j < n-1 && dist(ps[i], ps[j]) < d {
			j++
		}
		w := make([]float64, j-i)
		for k := range w {
			w[k] = 1 / float64(len(w))
		}
		out = append(out, sum(ps[i:j], w))
		i = j
	}
	return append(out, ps[n-1])
}

// Smooth flags (eGreasePencilSmooth_Flag).
const (
	smoothPosition  = 1 << 0
	smoothStrength  = 1 << 1
	smoothThickness = 1 << 2
	smoothKeepShape = 1 << 4
	smoothEnds      = 1 << 5
)

// smooth is the Smooth modifier: each value it smooths (the position, the opacity, the radius) moves by the factor towards a blur of its neighbours along the stroke up to Step points away, weighted as the binomial coefficients C(2m, m+k) of a gaussian are for m = ⌊(Step+4)²/4⌋ + 8, the neighbours of a cyclic stroke wrapping round and those of an open one past its ends taken as its end points. An open stroke's end points stay put unless Smooth Ends is on.
func smooth(e *Eval, md blend.Modifier) error {
	v := md.Value
	flag := v.Int("flag")
	if flag&smoothKeepShape != 0 {
		return unsupported("keeping the shape")
	}
	f := v.Float("factor")
	step := int(v.Int("step"))
	if step < 1 {
		return nil
	}
	eachStroke(e, md, func(s *blend.Stroke, ps []point) []point {
		b := blur(ps, s.Cyclic, f, step, flag&smoothEnds != 0)
		out := slices.Clone(ps)
		for i := range ps {
			if flag&smoothPosition != 0 {
				out[i].pos = b[i].pos
			}
			if flag&smoothStrength != 0 {
				out[i].opacity = b[i].opacity
			}
			if flag&smoothThickness != 0 {
				out[i].radius = b[i].radius
			}
		}
		return out
	})
	return nil
}

// blur returns the points of a stroke each moved by factor f towards a blur of its neighbours up to step points away, as the Smooth modifier weighs them, an open stroke's end points kept unless ends says otherwise.
func blur(ps []point, cyclic bool, f float64, step int, ends bool) []point {
	m := (step+4)*(step+4)/4 + 8
	w := make([]float64, step+1)
	w[0] = 1
	total := 1.0
	for k := 1; k <= step; k++ {
		w[k] = w[k-1] * float64(m-k+1) / float64(m+k)
		total += 2 * w[k]
	}
	n := len(ps)
	out := make([]point, n)
	for i := range n {
		out[i] = ps[i]
		if !cyclic && (i == 0 || i == n-1) && !ends {
			continue
		}
		var b point
		for k := -step; k <= step; k++ {
			j := i + k
			if cyclic {
				j = ((j % n) + n) % n
			} else {
				j = max(0, min(j, n-1))
			}
			b = sum([]point{b, ps[j]}, []float64{1, w[abs(k)] / total})
		}
		out[i] = lerp(ps[i], b, f)
	}
	return out
}

func abs(k int) int {
	if k < 0 {
		return -k
	}
	return k
}
