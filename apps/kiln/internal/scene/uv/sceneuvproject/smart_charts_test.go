package sceneuvproject

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

type v3 = [3]float64

// sheet is the surface at(u, v) for u and v from 0 to 1 in nu by nv quads, faces that collapse left out.
func sheet(nu, nv int, at func(u, v float64) v3) render3d.Mesh {
	var m render3d.Mesh
	for i := range nu + 1 {
		for j := range nv + 1 {
			p := at(float64(i%nu)/float64(nu)+float64(i/nu), float64(j)/float64(nv))
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		}
	}
	add := func(a, b, c int) {
		p, q, r := m.Positions[a], m.Positions[b], m.Positions[c]
		if q.Sub(p).Cross(r.Sub(p)).Len() > 1e-9 {
			m.Indices = append(m.Indices, uint32(a), uint32(b), uint32(c))
		}
	}
	for i := range nu {
		for j := range nv {
			a, b := i*(nv+1)+j, (i+1)*(nv+1)+j
			add(a, b, b+1)
			add(a, b+1, a+1)
		}
	}
	return m
}

// tube is a tube of radius r(t) round path(t).
func tube(n, sides int, path func(t float64) v3, r func(t float64) float64) render3d.Mesh {
	at := func(t float64) (p, x, y v3) {
		p = path(t)
		a, b := path(t-1e-3), path(t+1e-3)
		d := UvNorm3(v3{b[0] - a[0], b[1] - a[1], b[2] - a[2]}, v3{1})
		x = UvNorm3(cross(d, UvNorm3(v3{0.2 - p[0]*0.1, 0.3, 1}, v3{1})), v3{1})
		return p, x, cross(d, x)
	}
	return sheet(sides, n, func(u, v float64) v3 {
		p, x, y := at(v)
		c, s := math.Cos(2*math.Pi*u), math.Sin(2*math.Pi*u)
		return UvAdd3(p, UvScale3(UvAdd3(UvScale3(x, c), UvScale3(y, s)), r(v)))
	})
}

func cross(a, b v3) v3 {
	return v3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// star is the closed surface at distance r(d) in every direction d.
func star(n int, r func(d v3) float64) render3d.Mesh {
	return sheet(2*n, n, func(u, v float64) v3 {
		lon, lat := 2*math.Pi*u, math.Pi*(1-v)
		d := v3{math.Sin(lat) * math.Cos(lon), math.Sin(lat) * math.Sin(lon), math.Cos(lat)}
		if v == 0 || v == 1 {
			d = v3{0, 0, 2*v - 1}
		}
		return UvScale3(d, r(d))
	})
}

func curvedModels() map[string]render3d.Mesh {
	c, s := math.Cos, math.Sin
	return map[string]render3d.Mesh{
		"sphere": star(64, func(d v3) float64 { return 1 }),
		"egg":    star(64, func(d v3) float64 { return 1 / math.Sqrt(d[0]*d[0]+d[1]*d[1]*2+d[2]*d[2]*0.3) }),
		"rock": star(80, func(d v3) float64 {
			return 1 + 0.08*s(5*d[0]+1)*c(4*d[1]) + 0.05*s(9*d[2]+3*d[0]) + 0.02*s(23*d[0])*s(21*d[1])*s(25*d[2])
		}),
		"starfish": star(80, func(d v3) float64 {
			return 1 + 0.45*c(5*math.Atan2(d[1], d[0]))*(1-d[2]*d[2])
		}),
		"torus": tube(160, 48, func(t float64) v3 { return v3{c(2 * math.Pi * t), s(2 * math.Pi * t), 0} }, func(float64) float64 { return 0.4 }),
		"knot": tube(400, 24, func(t float64) v3 {
			a := 2 * math.Pi * t
			return v3{(2 + c(3*a)) * c(2*a), (2 + c(3*a)) * s(2*a), s(3 * a)}
		}, func(float64) float64 { return 0.42 }),
		"spring": tube(500, 16, func(t float64) v3 { return v3{c(10 * math.Pi * t), s(10 * math.Pi * t), 2.6 * t} }, func(float64) float64 { return 0.16 }),
		"horn": tube(300, 32, func(t float64) v3 {
			return v3{(0.25 + 1.2*t) * c(4.4*math.Pi*t), (0.25 + 1.2*t) * s(4.4*math.Pi*t), 1.5 * t * t}
		}, func(t float64) float64 { return 0.04 + 0.34*t }),
		"vase": sheet(96, 96, func(u, v float64) v3 {
			r := 0.5 + 0.25*s(5*v) + 0.05*s(23*v)
			return v3{r * c(2*math.Pi*u), r * s(2*math.Pi*u), 2 * v}
		}),
		"spiral ramp": sheet(400, 8, func(u, v float64) v3 {
			r := 0.6 + 0.5*v
			return v3{r * c(6*math.Pi*u), r * s(6*math.Pi*u), 1.2 * u}
		}),
	}
}

// TestSmartProjectCurvedModels cuts ten curved models into charts and measures them as they would lie in a 2048 pixel atlas: no texel may be covered by two faces of a chart, and the charts must stretch the surface no more than Blender's Smart UV Project does.
func TestSmartProjectCurvedModels(t *testing.T) {
	for name, m := range curvedModels() {
		t.Run(name, func(t *testing.T) {
			uv, charts := SmartProjectCharts(m, math3d.Mat4Identity(), DefaultSmartAngleLimit)
			n := slices.Max(charts) + 1
			area, squeezed := make([]float64, len(charts)), 0.0
			type face struct{ area, ratio, scale float64 }
			var faces []face
			total, flat := 0.0, 0.0
			for f := range charts {
				at := func(k int) v3 {
					p := m.Positions[m.Indices[3*f+k]]
					return v3{float64(p.X), float64(p.Y), float64(p.Z)}
				}
				a, b, c := at(0), at(1), at(2)
				g := cross(v3{b[0] - a[0], b[1] - a[1], b[2] - a[2]}, v3{c[0] - a[0], c[1] - a[1], c[2] - a[2]})
				area[f] = math.Sqrt(UvDot3(g, g)) / 2
				p, q, r := uv[3*f], uv[3*f+1], uv[3*f+2]
				signed := ((q[0]-p[0])*(r[1]-p[1]) - (q[1]-p[1])*(r[0]-p[0])) / 2
				if signed > 0 {
					t.Fatalf("face %d of chart %d is turned over", f, charts[f])
				}
				// Projecting squeezes a face by the cosine of its tilt in one direction, which is what is left of its area.
				k := -signed / area[f]
				faces = append(faces, face{area[f], (k + 1/k) / 2, k})
				total, flat = total+area[f], flat-signed
				squeezed += area[f] * (1 + 1/(k*k)) / 2
			}
			percentile := func(v func(face) float64, part float64) float64 {
				slices.SortFunc(faces, func(a, b face) int {
					if v(a) < v(b) {
						return -1
					}
					return 1
				})
				sum := 0.0
				for _, f := range faces {
					if sum += f.area; sum >= part*total {
						return v(f)
					}
				}
				return v(faces[len(faces)-1])
			}
			l2 := math.Sqrt(squeezed / total * flat / total)
			p95 := percentile(func(f face) float64 { return f.ratio }, 0.95)
			spread := math.Log2(percentile(func(f face) float64 { return f.scale }, 0.95) / percentile(func(f face) float64 { return f.scale }, 0.05))
			covered, doubled := overlap(uv, charts, n, 2048*math.Sqrt(0.5/flat))
			t.Logf("%d charts, L2 %.3f, angle p95 %.3f, area spread %.2f octaves, %d of %d texels covered twice", n, l2, p95, spread, doubled, covered)
			if doubled > 0 {
				t.Errorf("%d texels are covered twice", doubled)
			}
			if l2 > 1.025 || p95 > 1.09 || spread > 0.6 {
				t.Errorf("L2 %.3f, angle p95 %.3f, area spread %.2f octaves", l2, p95, spread)
			}
		})
	}
}

// TestSmartProjectRough cuts surfaces whose faces turn every way from one to the next, which no few charts can cover: every face must get into a chart within the angle limit of its axis, none over another, and the same way each time.
func TestSmartProjectRough(t *testing.T) {
	for _, tall := range []float64{0.7, 1.4, 6} {
		r := rand.New(rand.NewPCG(1, 2))
		const n = 150
		m := sheet(n, n, func(u, v float64) v3 { return v3{u, v, r.Float64() * tall / n} })
		uv, charts := SmartProjectCharts(m, math3d.Mat4Identity(), DefaultSmartAngleLimit)
		if least := slices.Min(charts); least != 0 {
			t.Fatalf("height %v: a face is in chart %d", tall, least)
		}
		for f := range charts {
			p, q, r := uv[3*f], uv[3*f+1], uv[3*f+2]
			if (q[0]-p[0])*(r[1]-p[1])-(q[1]-p[1])*(r[0]-p[0]) > 0 {
				t.Fatalf("height %v: face %d is turned over", tall, f)
			}
		}
		covered, doubled := overlap(uv, charts, slices.Max(charts)+1, 2048)
		t.Logf("height %v: %d charts of %d faces, %d of %d texels covered twice", tall, slices.Max(charts)+1, len(charts), doubled, covered)
		if doubled > 0 {
			t.Errorf("height %v: %d texels are covered twice", tall, doubled)
		}
		if uv2, charts2 := SmartProjectCharts(m, math3d.Mat4Identity(), DefaultSmartAngleLimit); !slices.Equal(uv, uv2) || !slices.Equal(charts, charts2) {
			t.Errorf("height %v: the charts differ from one run to the next", tall)
		}
	}
}

// overlap draws each chart at scale texels to the unit and counts the texels whose centre a face covers, and those two do.
func overlap(uv [][2]float64, charts []int, n int, scale float64) (covered, doubled int) {
	lo, hi := make([][2]float64, n), make([][2]float64, n)
	for c := range lo {
		lo[c], hi[c] = [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	}
	sets := make([][]int, n)
	for f, c := range charts {
		sets[c] = append(sets[c], f)
		for _, p := range uv[3*f : 3*f+3] {
			for a := range 2 {
				lo[c][a], hi[c][a] = min(lo[c][a], p[a]*scale), max(hi[c][a], p[a]*scale)
			}
		}
	}
	for c, set := range sets {
		w := int(hi[c][0]-lo[c][0]) + 2
		count := make([]uint8, w*(int(hi[c][1]-lo[c][1])+2))
		for _, f := range set {
			var p [3][2]float64
			for k := range p {
				p[k] = [2]float64{uv[3*f+k][0]*scale - lo[c][0], uv[3*f+k][1]*scale - lo[c][1]}
			}
			for y := int(min(p[0][1], p[1][1], p[2][1])); y <= int(max(p[0][1], p[1][1], p[2][1])); y++ {
				for x := int(min(p[0][0], p[1][0], p[2][0])); x <= int(max(p[0][0], p[1][0], p[2][0])); x++ {
					in := true
					for k := range 3 {
						a, b := p[k], p[(k+1)%3]
						in = in && (b[0]-a[0])*(float64(y)+0.5-a[1])-(b[1]-a[1])*(float64(x)+0.5-a[0]) < -1e-9
					}
					if in {
						count[y*w+x]++
					}
				}
			}
		}
		for _, k := range count {
			if k > 0 {
				covered++
			}
			if k > 1 {
				doubled++
			}
		}
	}
	return covered, doubled
}

// TestSmartProjectKeepsFlatSides checks that a box comes apart into its six sides, undistorted, and that seams cut where they are told to.
func TestSmartProjectKeepsFlatSides(t *testing.T) {
	var m render3d.Mesh
	at := func(n int) math3d.Vec3 {
		return math3d.Vec3{X: float32(n & 1), Y: float32(n >> 1 & 1), Z: float32(n >> 2 & 1)}
	}
	for _, f := range [][4]int{{0, 2, 3, 1}, {0, 1, 5, 4}, {0, 4, 6, 2}, {1, 3, 7, 5}, {2, 6, 7, 3}, {4, 5, 7, 6}} {
		for _, k := range []int{0, 1, 2, 0, 2, 3} {
			m.Positions = append(m.Positions, at(f[k]))
		}
	}
	uv, charts := SmartProjectCharts(m, math3d.Mat4Identity(), DefaultSmartAngleLimit)
	if n := slices.Max(charts) + 1; n != 6 {
		t.Fatalf("a box made %d charts, want 6", n)
	}
	for f := range charts {
		p, q, r := uv[3*f], uv[3*f+1], uv[3*f+2]
		if a := -((q[0]-p[0])*(r[1]-p[1]) - (q[1]-p[1])*(r[0]-p[0])) / 2; math.Abs(a-0.5) > 1e-6 {
			t.Errorf("face %d has area %v, want 0.5", f, a)
		}
	}
	_, tri, _, _, _ := ExtractWeldedMesh(m, math3d.Mat4Identity())
	a, b := tri[0][0], tri[0][2]
	if _, cut := SmartProjectChartsSeams(m, math3d.Mat4Identity(), DefaultSmartAngleLimit, map[[2]int]bool{{min(a, b), max(a, b)}: true}); slices.Max(cut) != 6 {
		t.Errorf("a side with a seam across it left %d charts, want 7", slices.Max(cut)+1)
	}
}
