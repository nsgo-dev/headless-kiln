package sceneuvpack

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// arc appends a flat band of a ring to m as a chart of its own: thin crescents leave most of their rectangle empty.
func arc(m *render3d.Mesh, charts []UvPackChart, inner, outer, from, to float64) []UvPackChart {
	const n = 24
	var c UvPackChart
	base := uint32(len(m.Positions))
	var pts [][2]float64
	for i := range n + 1 {
		s, k := math.Sincos(from + (to-from)*float64(i)/n)
		pts = append(pts, [2]float64{inner * k, inner * s}, [2]float64{outer * k, outer * s})
		if v := base + 2*uint32(i); i < n {
			m.Indices = append(m.Indices, v, v+1, v+3, v, v+3, v+2)
		}
	}
	c.Area = (outer*outer - inner*inner) * (to - from) / 2
	c.Pts, c.W, c.H = TranslateToOrigin(pts)
	for i := range pts {
		c.Verts = append(c.Verts, int(base)+i)
		m.Positions = append(m.Positions, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1])})
		m.UVs = append(m.UVs, math3d.Vec2{})
	}
	return append(charts, c)
}

// TestNestedChartsKeepMargin packs crescents by their outlines and by their rectangles and checks that nesting is denser, keeps the margin around every chart and keeps their shape.
func TestNestedChartsKeepMargin(t *testing.T) {
	const size, margin = 512, 6
	pack := func(nest, noRotate bool) (*render3d.Mesh, []UvPackChart, UVPackReport) {
		m := &render3d.Mesh{}
		var charts []UvPackChart
		for i := range 12 {
			r := 1 + 0.11*float64(i)
			charts = arc(m, charts, r-0.16, r, float64(i), float64(i)+2.4)
		}
		rep, err := PackExplicitCharts([]*render3d.Mesh{m}, charts, UVPackOptions{Size: size, Margin: margin, Nest: nest, NoRotate: noRotate}, false)
		if err != nil {
			t.Fatal(err)
		}
		return m, charts, rep
	}
	for _, noRotate := range []bool{false, true} {
		_, _, plain := pack(false, noRotate)
		m, charts, nested := pack(true, noRotate)
		if nested.TexelDensity < 1.15*plain.TexelDensity {
			t.Errorf("rotation locked %v: %.0f texels per metre nested, %.0f in rectangles", noRotate, nested.TexelDensity, plain.TexelDensity)
		}
		at := func(v int) [2]float64 {
			return [2]float64{float64(m.UVs[v].X) * size, float64(m.UVs[v].Y) * size}
		}
		for i := range charts {
			for _, v := range charts[i].Verts {
				if p := at(v); min(p[0], p[1]) < margin-1e-3 || max(p[0], p[1]) > size-margin+1e-3 {
					t.Fatalf("rotation locked %v: chart %d comes to %v, nearer to the border than %d", noRotate, i, p, margin)
				}
			}
			v := charts[i].Verts
			a, b := at(v[0]), at(v[len(v)-1])
			p, q := m.Positions[v[0]], m.Positions[v[len(v)-1]]
			want := math.Hypot(float64(p.X-q.X), float64(p.Y-q.Y)) * nested.TexelDensity
			if got := math.Hypot(a[0]-b[0], a[1]-b[1]); math.Abs(got-want) > 0.01 {
				t.Errorf("rotation locked %v: chart %d is %.3f texels across, want %.3f", noRotate, i, got, want)
			}
			if j := slices.IndexFunc(charts[i+1:], func(o UvPackChart) bool { return apart(at, v, o.Verts) < margin-1e-3 }); j >= 0 {
				t.Errorf("rotation locked %v: charts %d and %d are closer than %d texels", noRotate, i, i+1+j, margin)
			}
		}
	}
}

// apart is the least distance between the outlines of two arcs, from the points of each to the sides of the other.
func apart(at func(int) [2]float64, a, b []int) float64 {
	least := math.Inf(1)
	for range 2 {
		for _, v := range a {
			p := at(v)
			for i := 0; i+2 < len(b); i++ {
				q, r := at(b[i]), at(b[i+2])
				d := [2]float64{r[0] - q[0], r[1] - q[1]}
				s := min(max(((p[0]-q[0])*d[0]+(p[1]-q[1])*d[1])/(d[0]*d[0]+d[1]*d[1]), 0), 1)
				least = min(least, math.Hypot(p[0]-q[0]-s*d[0], p[1]-q[1]-s*d[1]))
			}
		}
		a, b = b, a
	}
	return least
}
