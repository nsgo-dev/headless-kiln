package scenebillboardcloud

import (
	"cmp"
	"math"
	"slices"
)

// rect is an oriented rectangle in a plane: center, unit axis of its first side, and half extents along that axis and its perpendicular.
type rect struct {
	center       [2]float64
	axis         [2]float64
	halfW, halfH float64
}

// minAreaRect returns the smallest-area rectangle holding pts. Such a rectangle has a side on an edge of the points' convex hull (Freeman and Shapira, 1975), so each hull edge's direction is tried, as rotating calipers do; unlike the principal axes, which can leave a rectangle up to twice as large as it needs to be, this finds the smallest and wastes no atlas texels on it. Among equal areas the earlier edge of the hull, which starts at its lowest point, wins.
func minAreaRect(pts [][2]float64) rect {
	hull := convexHull(pts)
	if len(hull) == 0 {
		return rect{axis: [2]float64{1, 0}}
	}
	if len(hull) == 1 {
		return rect{center: hull[0], axis: [2]float64{1, 0}}
	}
	best := rect{}
	bestArea := math.Inf(1)
	for i := range hull {
		a, b := hull[i], hull[(i+1)%len(hull)]
		ex, ey := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(ex, ey)
		if l < 1e-15 {
			continue
		}
		ax := [2]float64{ex / l, ey / l}
		minU, maxU, minV, maxV := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, p := range hull {
			u := p[0]*ax[0] + p[1]*ax[1]
			v := -p[0]*ax[1] + p[1]*ax[0]
			minU, maxU = min(minU, u), max(maxU, u)
			minV, maxV = min(minV, v), max(maxV, v)
		}
		area := (maxU - minU) * (maxV - minV)
		if area < bestArea*(1-1e-12) {
			bestArea = area
			cu, cv := (minU+maxU)/2, (minV+maxV)/2
			best = rect{
				center: [2]float64{cu*ax[0] - cv*ax[1], cu*ax[1] + cv*ax[0]},
				axis:   ax,
				halfW:  (maxU - minU) / 2,
				halfH:  (maxV - minV) / 2,
			}
		}
	}
	return best
}

// convexHull returns the convex hull of pts counter-clockwise from the lowest-x (then lowest-y) point, by Andrew's monotone chain, without collinear points.
func convexHull(pts [][2]float64) [][2]float64 {
	s := slices.Clone(pts)
	slices.SortFunc(s, func(a, b [2]float64) int {
		if r := cmp.Compare(a[0], b[0]); r != 0 {
			return r
		}
		return cmp.Compare(a[1], b[1])
	})
	s = slices.Compact(s)
	if len(s) < 3 {
		return s
	}
	turn := func(o, a, b [2]float64) float64 {
		return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
	}
	hull := make([][2]float64, 0, 2*len(s))
	for _, p := range s {
		for len(hull) >= 2 && turn(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	lower := len(hull) + 1
	for i := len(s) - 2; i >= 0; i-- {
		p := s[i]
		for len(hull) >= lower && turn(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	return hull[:len(hull)-1]
}
