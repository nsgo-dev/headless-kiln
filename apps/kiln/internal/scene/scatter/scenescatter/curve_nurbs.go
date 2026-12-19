package scenescatter

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// sampleNURBSCurve evaluates a rational B-spline of spec.Order through spec.Points with spec.Segments samples per knot span, like a Blender NURBS spline with its resolution. Open curves use a uniform knot vector, or a clamped one with spec.Endpoint so the curve reaches both end points; closed curves wrap order-1 points into a periodic spline. Per-point radius and tilt follow the same rational basis as the position.
func sampleNURBSCurve(spec CurveMeshSpec) []InternalCurveSample {
	k := spec.Order
	deg := k - 1
	pts := spec.Points
	if spec.Closed {
		pts = append(append(make([]CurveControlPoint, 0, len(pts)+deg), pts...), pts[:deg]...)
	}
	n := len(pts)
	knots := make([]float64, n+k)
	for i := range knots {
		switch {
		case !spec.Endpoint:
			knots[i] = float64(i)
		case i < k:
			knots[i] = 0
		case i >= n:
			knots[i] = float64(n - k + 1)
		default:
			knots[i] = float64(i - k + 1)
		}
	}
	lo, hi := knots[deg], knots[n]
	spans := n - k + 1
	total := spans*spec.Segments + 1
	samples := make([]InternalCurveSample, total)
	basis := make([]float64, k)
	left := make([]float64, k)
	right := make([]float64, k)
	for j := range total {
		u := lo + (hi-lo)*float64(j)/float64(total-1)
		// Knot span s with knots[s] <= u < knots[s+1]; the domain end belongs to the last span.
		s := deg + min(int(math.Floor(u-lo)), spans-1)
		bsplineBasis(knots, s, deg, u, basis, left, right)
		var pos [3]float64
		var radius, tilt, wsum float64
		for r := range k {
			p := pts[s-deg+r]
			w := 1.0
			if p.Weight != nil {
				w = *p.Weight
			}
			bw := basis[r] * w
			wsum += bw
			pos[0] += bw * p.Pos[0]
			pos[1] += bw * p.Pos[1]
			pos[2] += bw * p.Pos[2]
			radius += bw * pointRadius(p)
			tilt += bw * p.TiltDeg
		}
		samples[j] = InternalCurveSample{
			Pos:     [3]float64{pos[0] / wsum, pos[1] / wsum, pos[2] / wsum},
			Radius:  radius / wsum,
			tiltDeg: tilt / wsum,
		}
	}
	if spec.Closed {
		// The periodic spline ends where it starts; make the seam exact for the closed sweep.
		samples[total-1] = samples[0]
	}
	return samples
}

// bsplineBasis writes the deg+1 non-zero B-spline basis functions at u in knot span s into basis (The NURBS Book, A2.2).
func bsplineBasis(knots []float64, s, deg int, u float64, basis, left, right []float64) {
	basis[0] = 1
	for j := 1; j <= deg; j++ {
		left[j] = u - knots[s+1-j]
		right[j] = knots[s+j] - u
		saved := 0.0
		for r := range j {
			denom := right[r+1] + left[j-r]
			temp := 0.0
			if denom != 0 {
				temp = basis[r] / denom
			}
			basis[r] = saved + right[r+1]*temp
			saved = left[j-r] * temp
		}
		basis[j] = saved
	}
}

// ParseCurveTaperFlag parses semicolon-separated "t,scale" taper keys such as "0,1;0.7,1.3;1,0".
func ParseCurveTaperFlag(s string) ([][2]float64, error) {
	var keys [][2]float64
	for i, part := range strings.Split(strings.TrimSpace(s), ";") {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		fields := strings.Split(tok, ",")
		if len(fields) != 2 {
			return nil, fmt.Errorf("key %d (%q): expected t,scale", i, tok)
		}
		var key [2]float64
		for c := range 2 {
			v, err := strconv.ParseFloat(strings.TrimSpace(fields[c]), 64)
			if err != nil {
				return nil, fmt.Errorf("key %d (%q): invalid number %q", i, tok, fields[c])
			}
			key[c] = v
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil, errors.New("empty taper curve")
	}
	if err := validateTaperCurve(keys); err != nil {
		return nil, err
	}
	return keys, nil
}

func validateTaperCurve(keys [][2]float64) error {
	if keys == nil {
		return nil
	}
	if len(keys) < 2 {
		return fmt.Errorf("scene: taper curve needs at least 2 keys, got %d", len(keys))
	}
	for i, k := range keys {
		if math.IsNaN(k[0]) || math.IsInf(k[0], 0) || k[0] < 0 || k[0] > 1 {
			return fmt.Errorf("scene: taper curve key %d t must be in [0, 1], got %v", i, k[0])
		}
		if math.IsNaN(k[1]) || math.IsInf(k[1], 0) || k[1] < 0 {
			return fmt.Errorf("scene: taper curve key %d scale must be finite and >= 0, got %v", i, k[1])
		}
		if i > 0 && k[0] <= keys[i-1][0] {
			return fmt.Errorf("scene: taper curve key %d t %v must be greater than key %d t %v", i, k[0], i-1, keys[i-1][0])
		}
	}
	return nil
}

// curveScaleFunc returns the cross-section scale at normalized arc length t in [0, 1]: the linear taper factor times the taper curve, like a Blender bevel taper object. The taper curve is a monotone cubic through its keys, so it never overshoots below zero or past its keys, and holds its end values outside them.
func CurveScaleFunc(spec CurveMeshSpec) func(float64) float64 {
	taper := *spec.Taper
	keys := spec.TaperCurve
	slopes := monotoneSlopes(keys)
	return func(t float64) float64 {
		scale := 1.0 + (taper-1.0)*t
		if len(keys) >= 2 {
			scale *= evalMonotoneCubic(keys, slopes, t)
		}
		return max(scale, 0)
	}
}

// monotoneSlopes returns Fritsch-Carlson tangents for a monotone piecewise cubic Hermite through keys.
func monotoneSlopes(keys [][2]float64) []float64 {
	n := len(keys)
	if n < 2 {
		return nil
	}
	delta := make([]float64, n-1)
	for i := range n - 1 {
		delta[i] = (keys[i+1][1] - keys[i][1]) / (keys[i+1][0] - keys[i][0])
	}
	m := make([]float64, n)
	m[0], m[n-1] = delta[0], delta[n-2]
	for i := 1; i < n-1; i++ {
		if delta[i-1]*delta[i] > 0 {
			m[i] = (delta[i-1] + delta[i]) / 2
		}
	}
	for i := range n - 1 {
		if delta[i] == 0 {
			m[i], m[i+1] = 0, 0
			continue
		}
		a, b := m[i]/delta[i], m[i+1]/delta[i]
		if h := a*a + b*b; h > 9 {
			tau := 3 / math.Sqrt(h)
			m[i], m[i+1] = tau*a*delta[i], tau*b*delta[i]
		}
	}
	return m
}

func evalMonotoneCubic(keys [][2]float64, m []float64, t float64) float64 {
	n := len(keys)
	if t <= keys[0][0] {
		return keys[0][1]
	}
	if t >= keys[n-1][0] {
		return keys[n-1][1]
	}
	i := 0
	for i < n-2 && t >= keys[i+1][0] {
		i++
	}
	h := keys[i+1][0] - keys[i][0]
	s := (t - keys[i][0]) / h
	s2, s3 := s*s, s*s*s
	return (2*s3-3*s2+1)*keys[i][1] + (s3-2*s2+s)*h*m[i] + (-2*s3+3*s2)*keys[i+1][1] + (s3-s2)*h*m[i+1]
}
