package match3art

import "math"

// Shape is a piece silhouette.
type Shape string

const (
	ShapeCircle   Shape = "circle"
	ShapeSquare   Shape = "square"
	ShapeStar     Shape = "star"
	ShapeTriangle Shape = "triangle"
	ShapeDiamond  Shape = "diamond"
	ShapeHexagon  Shape = "hexagon"
	ShapeHeart    Shape = "heart"
	ShapeCrescent Shape = "crescent"
)

// Shapes are the silhouettes in the order the built-in colours take them.
func Shapes() []Shape {
	out := make([]Shape, len(hues))
	for i, h := range hues {
		out[i] = h.shape
	}
	return out
}

// sdf is the signed distance from (x, y) to shape s, negative inside, in the cell's normalized coordinates: -1 to 1 across, x right and y down. Each silhouette fits in about 0.85 of the half cell, so outlines, halos and wrappers have room around it.
func sdf(s Shape, x, y float64) float64 {
	switch s {
	case ShapeCircle:
		return math.Hypot(x, y) - 0.74
	case ShapeSquare:
		return sdRoundBox(x, y, 0.7, 0.7, 0.16)
	case ShapeStar:
		return sdStar5(x, -y+0.085, 0.92, 0.5) - 0.03
	case ShapeTriangle:
		r := 0.8
		return sdTriangle(x, -y+0.2887*r, r) - 0.05
	case ShapeDiamond:
		return sdRhombus(x, y, 0.7, 0.86) - 0.05
	case ShapeHexagon:
		return sdHexagon(x, y, 0.72) - 0.04
	case ShapeHeart:
		const k = 1.4
		return sdHeart(x/k, -y/k+0.552) * k
	case ShapeCrescent:
		x -= 0.1
		return math.Max(math.Hypot(x, y)-0.82, -(math.Hypot(x-0.36, y+0.24) - 0.66))
	}
	return math.Hypot(x, y) - 0.74
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func sdRoundBox(x, y, hx, hy, r float64) float64 {
	qx, qy := math.Abs(x)-hx+r, math.Abs(y)-hy+r
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

// The functions below follow Inigo Quilez's catalogue of exact 2D distance functions, y up.

func sdStar5(x, y, r, rf float64) float64 {
	k1x, k1y := 0.809016994375, -0.587785252292
	k2x, k2y := -k1x, k1y
	x = math.Abs(x)
	d := 2 * math.Max(k1x*x+k1y*y, 0)
	x, y = x-d*k1x, y-d*k1y
	d = 2 * math.Max(k2x*x+k2y*y, 0)
	x, y = x-d*k2x, y-d*k2y
	x = math.Abs(x)
	y -= r
	bax, bay := rf*-k1y, rf*k1x-1
	h := clamp((x*bax+y*bay)/(bax*bax+bay*bay), 0, r)
	return math.Hypot(x-bax*h, y-bay*h) * sign(y*bax-x*bay)
}

func sdTriangle(x, y, r float64) float64 {
	k := math.Sqrt(3)
	x = math.Abs(x) - r
	y += r / k
	if x+k*y > 0 {
		x, y = (x-k*y)/2, (-k*x-y)/2
	}
	x -= clamp(x, -2*r, 0)
	return -math.Hypot(x, y) * sign(y)
}

func sdRhombus(x, y, bx, by float64) float64 {
	x, y = math.Abs(x), math.Abs(y)
	h := clamp(((bx-2*x)*bx-(by-2*y)*by)/(bx*bx+by*by), -1, 1)
	d := math.Hypot(x-0.5*bx*(1-h), y-0.5*by*(1+h))
	return d * sign(x*by+y*bx-bx*by)
}

func sdHexagon(x, y, r float64) float64 {
	kx, ky, kz := -0.866025404, 0.5, 0.577350269
	x, y = math.Abs(x), math.Abs(y)
	d := 2 * math.Min(kx*x+ky*y, 0)
	x, y = x-d*kx, y-d*ky
	x -= clamp(x, -kz*r, kz*r)
	y -= r
	return math.Hypot(x, y) * sign(y)
}

func sdHeart(x, y float64) float64 {
	x = math.Abs(x)
	if y+x > 1 {
		return math.Hypot(x-0.25, y-0.75) - math.Sqrt2/4
	}
	m := math.Max(x+y, 0) * 0.5
	return math.Sqrt(math.Min(x*x+(y-1)*(y-1), (x-m)*(x-m)+(y-m)*(y-m))) * sign(x-y)
}

func sign(v float64) float64 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}
