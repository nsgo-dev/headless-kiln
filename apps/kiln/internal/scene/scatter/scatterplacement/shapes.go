package scatterplacement

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
)

// round4 keeps shape coordinates to a tenth of a millimetre so the file stays readable.
func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// roundSig keeps v to 6 significant digits.
func roundSig(v float64) float64 {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return v
	}
	e := math.Pow(10, 5-math.Floor(math.Log10(math.Abs(v))))
	return math.Round(v*e) / e
}

func circleShape(x, z, r float64) procgen.PlacementShape {
	return procgen.PlacementShape{Circle: &procgen.PlacementCircle{X: round4(x), Y: round4(z), Radius: round4(r)}}
}

func polygonShape(pts [][2]float64) procgen.PlacementShape {
	out := make([][2]float64, len(pts))
	for i, p := range pts {
		out[i] = [2]float64{round4(p[0]), round4(p[1])}
	}
	return procgen.PlacementShape{Polygon: out}
}

// edgeQuad is the rectangle of points within m of segment ab, without its round ends.
func edgeQuad(a, b [2]float64, m float64) (procgen.PlacementShape, bool) {
	dx, dz := b[0]-a[0], b[1]-a[1]
	l := math.Hypot(dx, dz)
	if l < 1e-9 {
		return procgen.PlacementShape{}, false
	}
	nx, nz := -dz/l*m, dx/l*m
	return polygonShape([][2]float64{{a[0] + nx, a[1] + nz}, {b[0] + nx, b[1] + nz}, {b[0] - nx, b[1] - nz}, {a[0] - nx, a[1] - nz}}), true
}

func polyArea(p [][2]float64) float64 {
	var s float64
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		s += p[j][0]*p[i][1] - p[i][0]*p[j][1]
	}
	return s / 2
}

// zoneShapes writes one zone's primitives as NSGo Game subtract shapes whose union is exactly the zone: a disc as a circle, a segment grown by its margin as a rectangle and two end circles, and polygons as themselves with, when grown, a rectangle along and a circle at each end of every edge that only one of them has, which is the outline of their union.
func zoneShapes(prims []scenescatter.ScatterZonePrim) []procgen.PlacementShape {
	var out []procgen.PlacementShape
	circles := map[[3]float64]bool{}
	addCircle := func(p [2]float64, r float64) {
		k := [3]float64{round4(p[0]), round4(p[1]), round4(r)}
		if r <= 0 || circles[k] {
			return
		}
		circles[k] = true
		out = append(out, circleShape(p[0], p[1], r))
	}
	type edgeKey [4]float64
	key := func(a, b [2]float64) edgeKey {
		ka, kb := [2]float64{round4(a[0]), round4(a[1])}, [2]float64{round4(b[0]), round4(b[1])}
		if ka[0] > kb[0] || (ka[0] == kb[0] && ka[1] > kb[1]) {
			ka, kb = kb, ka
		}
		return edgeKey{ka[0], ka[1], kb[0], kb[1]}
	}
	type edge struct {
		a, b [2]float64
		m    float64
	}
	edgeUse := map[edgeKey]int{}
	var edges []edge
	for _, p := range prims {
		disc, seg, poly, m := p.Parts()
		switch {
		case disc != nil:
			addCircle([2]float64{disc.X, disc.Z}, disc.Radius+m)
		case seg != nil:
			if q, ok := edgeQuad(seg[0], seg[1], m); ok {
				out = append(out, q)
			}
			addCircle(seg[0], m)
			addCircle(seg[1], m)
		case len(poly) >= 3:
			if math.Abs(polyArea(poly)) < 1e-9 {
				continue
			}
			out = append(out, polygonShape(poly))
			if m <= 0 {
				continue
			}
			for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
				k := key(poly[j], poly[i])
				if edgeUse[k] == 0 {
					edges = append(edges, edge{poly[j], poly[i], m})
				}
				edgeUse[k]++
			}
		}
	}
	for _, e := range edges {
		if edgeUse[key(e.a, e.b)] != 1 {
			continue
		}
		if q, ok := edgeQuad(e.a, e.b, e.m); ok {
			out = append(out, q)
		}
		addCircle(e.a, e.m)
		addCircle(e.b, e.m)
	}
	return out
}
