package scenebillboardcloud

import (
	"math"
	"reflect"
	"testing"
)

// quad appends the two triangles of the quad a, b, c, d (counter-clockwise seen from its front).
func quad(tris []Triangle, a, b, c, d [3]float64, twoSided bool) []Triangle {
	tris = append(tris, NewTriangle(0, len(tris), a, b, c, twoSided))
	return append(tris, NewTriangle(0, len(tris), a, c, d, twoSided))
}

// boxTriangles returns the 12 outward-facing triangles of an axis-aligned box of half size h.
func boxTriangles(h float64) []Triangle {
	p := func(x, y, z float64) [3]float64 { return [3]float64{x * h, y * h, z * h} }
	var t []Triangle
	t = quad(t, p(1, -1, -1), p(1, 1, -1), p(1, 1, 1), p(1, -1, 1), false)
	t = quad(t, p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1), false)
	t = quad(t, p(-1, 1, -1), p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), false)
	t = quad(t, p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1), false)
	t = quad(t, p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1), false)
	t = quad(t, p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1), p(1, -1, -1), false)
	return t
}

// treeTriangles returns a tree-like model: an 8-sided trunk 1.5 m tall and four clusters of six double-sided leaf cards, each cluster nearly flat (cards within 2 cm of its plane) and turned its own way, with the triangle index ranges of the clusters.
func treeTriangles() ([]Triangle, [][2]int) {
	var t []Triangle
	const sides, r, h = 8, 0.1, 1.5
	for i := range sides {
		a0 := 2 * math.Pi * float64(i) / sides
		a1 := 2 * math.Pi * float64(i+1) / sides
		p0 := [3]float64{r * math.Cos(a0), 0, -r * math.Sin(a0)}
		p1 := [3]float64{r * math.Cos(a1), 0, -r * math.Sin(a1)}
		t = quad(t, p0, p1, [3]float64{p1[0], h, p1[2]}, [3]float64{p0[0], h, p0[2]}, false)
	}
	clusters := []struct{ y, yaw, tilt float64 }{
		{1.3, 0.3, 0.2},
		{1.5, 1.9, -0.3},
		{1.8, 3.4, 0.4},
		{1.1, 4.8, 0.1},
	}
	var ranges [][2]int
	for ci, c := range clusters {
		// The cluster's plane: normal turned by yaw about Y and tilted by tilt toward Y, 0.4 m out from the trunk along it.
		n := [3]float64{math.Cos(c.tilt) * math.Sin(c.yaw), math.Sin(c.tilt), math.Cos(c.tilt) * math.Cos(c.yaw)}
		center := [3]float64{0.4 * math.Sin(c.yaw), c.y, 0.4 * math.Cos(c.yaw)}
		u, v := planeBasis(n)
		start := len(t)
		for k := range 6 {
			ox := 0.2 * float64(k%3-1)
			oy := 0.18*float64(k/3) - 0.09
			lift := 0.015 * math.Sin(float64(3*ci+k))
			at := func(x, y float64) [3]float64 {
				return add(center, add(scale(n, lift), add(scale(u, ox+x), scale(v, oy+y))))
			}
			t = quad(t, at(-0.08, -0.07), at(0.08, -0.07), at(0.08, 0.07), at(-0.08, 0.07), true)
		}
		ranges = append(ranges, [2]int{start, len(t)})
	}
	for i := range t {
		t[i].Index = i
	}
	return t, ranges
}

// checkCloud checks the invariants every cloud keeps: at most the budget of planes, each triangle on exactly one plane or uncovered, and every covered vertex within epsilon of its plane.
func checkCloud(t *testing.T, tris []Triangle, c *Cloud) {
	t.Helper()
	if len(c.Planes) > c.Options.MaxPlanes {
		t.Fatalf("%d planes, budget %d", len(c.Planes), c.Options.MaxPlanes)
	}
	seen := make([]int, len(tris))
	for pi, p := range c.Planes {
		if math.Abs(length(p.Normal)-1) > 1e-9 || math.Abs(dot(cross(p.U, p.V), p.Normal)-1) > 1e-9 {
			t.Errorf("plane %d frame is not right-handed orthonormal: n=%v u=%v v=%v", pi, p.Normal, p.U, p.V)
		}
		if p.MaxError > c.Epsilon*(1+1e-9) {
			t.Errorf("plane %d max error %g above epsilon %g", pi, p.MaxError, c.Epsilon)
		}
		for _, ti := range p.Triangles {
			seen[ti]++
			for _, v := range tris[ti].P {
				if d := math.Abs(dot(p.Normal, v) - p.Offset); d > c.Epsilon*(1+1e-9) {
					t.Errorf("plane %d triangle %d vertex %v lies %g from the plane, epsilon %g", pi, ti, v, d, c.Epsilon)
				}
				x, y := dot(p.U, v), dot(p.V, v)
				if math.Abs(x-p.Center[0]) > p.HalfW+1e-9 || math.Abs(y-p.Center[1]) > p.HalfH+1e-9 {
					t.Errorf("plane %d triangle %d vertex %v falls outside its rectangle", pi, ti, v)
				}
			}
		}
	}
	for _, ti := range c.Uncovered {
		seen[ti]++
	}
	for ti, n := range seen {
		if n != 1 {
			t.Errorf("triangle %d is on %d planes or lists", ti, n)
		}
	}
}

func TestFitBox(t *testing.T) {
	tris := boxTriangles(0.5)
	c, err := Fit(tris, Options{})
	if err != nil {
		t.Fatal(err)
	}
	checkCloud(t, tris, c)
	if len(c.Planes) != 6 || len(c.Uncovered) != 0 {
		t.Fatalf("box: %d planes, %d uncovered; want 6 and 0", len(c.Planes), len(c.Uncovered))
	}
	for i, p := range c.Planes {
		if len(p.Triangles) != 2 || p.MaxError > 1e-9 {
			t.Errorf("plane %d: %d triangles, max error %g; want one face exactly", i, len(p.Triangles), p.MaxError)
		}
		if math.Abs(p.HalfW-0.5) > 1e-9 || math.Abs(p.HalfH-0.5) > 1e-9 {
			t.Errorf("plane %d rectangle %gx%g, want the 1x1 face", i, 2*p.HalfW, 2*p.HalfH)
		}
		if math.Abs(p.Normal[1]) < 0.5 && p.V[1] < 0.999 {
			t.Errorf("plane %d is a side face but V = %v does not point up", i, p.V)
		}
	}
	r := c.Report()
	if r.Coverage != 1 || r.AreaCoverage != 1 || r.MaxGeometricError != 0 {
		t.Errorf("box report = %+v", r)
	}
}

func TestFitTree(t *testing.T) {
	tris, clusters := treeTriangles()
	c, err := Fit(tris, Options{})
	if err != nil {
		t.Fatal(err)
	}
	checkCloud(t, tris, c)
	if len(c.Uncovered) != 0 {
		t.Errorf("tree: %d triangles uncovered within %d planes", len(c.Uncovered), len(c.Planes))
	}
	planeOf := map[int]int{}
	for pi, p := range c.Planes {
		for _, ti := range p.Triangles {
			planeOf[ti] = pi
		}
	}
	// Each leaf cluster is flat within epsilon and far from the others' planes, so one plane takes it whole.
	for ci, rg := range clusters {
		for ti := rg[0]; ti < rg[1]; ti++ {
			if planeOf[ti] != planeOf[rg[0]] {
				t.Errorf("cluster %d split across planes %d and %d", ci, planeOf[rg[0]], planeOf[ti])
				break
			}
		}
	}
	again, err := Fit(tris, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c, again) {
		t.Error("two fits of the same triangles differ")
	}
}

func TestFitBudget(t *testing.T) {
	tris, _ := treeTriangles()
	c, err := Fit(tris, Options{MaxPlanes: 2})
	if err != nil {
		t.Fatal(err)
	}
	checkCloud(t, tris, c)
	if len(c.Planes) != 2 || len(c.Uncovered) == 0 {
		t.Fatalf("budget 2: %d planes, %d uncovered", len(c.Planes), len(c.Uncovered))
	}
	r := c.Report()
	if r.UncoveredTriangles != len(c.Uncovered) || r.CoveredTriangles+r.UncoveredTriangles != len(tris) || r.Coverage >= 1 {
		t.Errorf("budget 2 report = %+v", r)
	}
	// The greedy order takes the largest slab first.
	if c.Planes[0].Area < c.Planes[1].Area {
		t.Errorf("first plane covers %g, less than the second's %g", c.Planes[0].Area, c.Planes[1].Area)
	}
}

func TestFitErrors(t *testing.T) {
	if _, err := Fit(nil, Options{}); err != ErrNoGeometry {
		t.Errorf("empty input: %v", err)
	}
	for _, o := range []Options{{MaxPlanes: -1}, {MaxPlanes: MaxPlanesLimit + 1}, {Error: 0.6}, {Error: -1}, {MaxAngle: 90}} {
		if _, err := Fit(boxTriangles(1), o); err == nil {
			t.Errorf("options %+v accepted", o)
		}
	}
}

func TestMinAreaRect(t *testing.T) {
	// A 2 x 1 rectangle turned 30 degrees, with points inside it.
	a := math.Pi / 6
	ax, ay := [2]float64{math.Cos(a), math.Sin(a)}, [2]float64{-math.Sin(a), math.Cos(a)}
	var pts [][2]float64
	for _, c := range [][2]float64{{-1, -0.5}, {1, -0.5}, {1, 0.5}, {-1, 0.5}, {0.2, 0.1}, {-0.5, 0.3}} {
		pts = append(pts, [2]float64{3 + c[0]*ax[0] + c[1]*ay[0], -1 + c[0]*ax[1] + c[1]*ay[1]})
	}
	r := minAreaRect(pts)
	if area := 4 * r.halfW * r.halfH; math.Abs(area-2) > 1e-9 {
		t.Errorf("area %g, want 2", area)
	}
	if math.Abs(r.center[0]-3) > 1e-9 || math.Abs(r.center[1]+1) > 1e-9 {
		t.Errorf("center %v, want (3, -1)", r.center)
	}
	if r := minAreaRect([][2]float64{{1, 1}, {2, 2}, {3, 3}}); r.halfH > 1e-12 || math.Abs(r.halfW-math.Sqrt2) > 1e-9 {
		t.Errorf("collinear points: %+v", r)
	}
}
