package autorig

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

// limb is one swept tube of a test creature: its polyline, radius and the range of the creature's vertices it made.
type limb struct {
	pts        [][3]float64
	r          float64
	start, end int
}

// creature is a test mesh built from ellipsoids and swept tubes, with the tubes it was built from.
type creature struct {
	m     Mesh
	limbs map[string]*limb
}

func (c *creature) add(m Mesh) (start, end int) {
	start = len(c.m.Positions)
	for _, t := range m.Triangles {
		c.m.Triangles = append(c.m.Triangles, [3]int32{t[0] + int32(start), t[1] + int32(start), t[2] + int32(start)})
	}
	c.m.Positions = append(c.m.Positions, m.Positions...)
	return start, len(c.m.Positions)
}

// tube adds a tube along pts of radius r and remembers it as name.
func (c *creature) tube(name string, r float64, pts ...[3]float64) {
	s, e := c.add(sweep(pts, func(float64) float64 { return r }))
	if name != "" {
		if c.limbs == nil {
			c.limbs = map[string]*limb{}
		}
		c.limbs[name] = &limb{pts: pts, r: r, start: s, end: e}
	}
}

// ellipsoid returns a closed UV ellipsoid with centre c and radii rad.
func ellipsoid(c, rad [3]float64) Mesh {
	const nu, nv = 24, 14
	var m Mesh
	m.Positions = append(m.Positions, [3]float64{c[0], c[1] - rad[1], c[2]})
	for j := 1; j < nv; j++ {
		phi := math.Pi*float64(j)/nv - math.Pi/2
		for i := range nu {
			th := 2 * math.Pi * float64(i) / nu
			m.Positions = append(m.Positions, [3]float64{c[0] + rad[0]*math.Cos(phi)*math.Cos(th), c[1] + rad[1]*math.Sin(phi), c[2] + rad[2]*math.Cos(phi)*math.Sin(th)})
		}
	}
	top := int32(len(m.Positions))
	m.Positions = append(m.Positions, [3]float64{c[0], c[1] + rad[1], c[2]})
	ring := func(j, i int) int32 { return int32(1 + (j-1)*nu + (i % nu)) }
	for i := range nu {
		m.Triangles = append(m.Triangles, [3]int32{0, ring(1, i+1), ring(1, i)})
		m.Triangles = append(m.Triangles, [3]int32{top, ring(nv-1, i), ring(nv-1, i+1)})
	}
	for j := 1; j < nv-1; j++ {
		for i := range nu {
			a, b, cc, d := ring(j, i), ring(j, i+1), ring(j+1, i+1), ring(j+1, i)
			m.Triangles = append(m.Triangles, [3]int32{a, b, cc}, [3]int32{a, cc, d})
		}
	}
	return m
}

// sweep returns a closed tube along the polyline pts, densely resampled, of radius r(t) at the share t of its length, with flat caps; its rings follow the polyline by parallel transport.
func sweep(pts [][3]float64, r func(t float64) float64) Mesh {
	const ring = 16
	var dense [][3]float64
	for i := 1; i < len(pts); i++ {
		n := max(2, int(math.Ceil(length(sub(pts[i], pts[i-1]))/0.005)))
		for s := range n {
			dense = append(dense, lerp(pts[i-1], pts[i], float64(s)/float64(n)))
		}
	}
	dense = append(dense, pts[len(pts)-1])
	arc := arcLengths(dense)
	total := arc[len(arc)-1]
	var m Mesh
	var normal [3]float64
	for i, p := range dense {
		var t [3]float64
		switch i {
		case 0:
			t = sub(dense[1], p)
		case len(dense) - 1:
			t = sub(p, dense[i-1])
		default:
			t = sub(dense[i+1], dense[i-1])
		}
		t = scale(t, 1/length(t))
		if i == 0 {
			ref := [3]float64{0, 1, 0}
			if math.Abs(dot(t, ref)) > 0.9 {
				ref = [3]float64{1, 0, 0}
			}
			normal = cross(t, ref)
		}
		normal = sub(normal, scale(t, dot(t, normal)))
		normal = scale(normal, 1/length(normal))
		bi := cross(t, normal)
		rad := r(arc[i] / total)
		for k := range ring {
			a := 2 * math.Pi * float64(k) / ring
			m.Positions = append(m.Positions, add(p, add(scale(normal, rad*math.Cos(a)), scale(bi, rad*math.Sin(a)))))
		}
	}
	n := len(dense)
	at := func(i, k int) int32 { return int32(i*ring + k%ring) }
	for i := 1; i < n; i++ {
		for k := range ring {
			m.Triangles = append(m.Triangles, [3]int32{at(i-1, k), at(i-1, k+1), at(i, k+1)}, [3]int32{at(i-1, k), at(i, k+1), at(i, k)})
		}
	}
	c0, c1 := int32(len(m.Positions)), int32(len(m.Positions)+1)
	m.Positions = append(m.Positions, dense[0], dense[n-1])
	for k := range ring {
		m.Triangles = append(m.Triangles, [3]int32{c0, at(0, k+1), at(0, k)}, [3]int32{c1, at(n-1, k), at(n-1, k+1)})
	}
	return m
}

// polyDist is the distance from p to the polyline pts.
func polyDist(p [3]float64, pts [][3]float64) float64 {
	d := math.Inf(1)
	for i := 1; i < len(pts); i++ {
		d = math.Min(d, segmentDist(p, pts[i-1], pts[i]))
	}
	return d
}

// birdMesh is a bird 0.72 m tall facing +Z: an ellipsoid trunk, a neck tube to a round head with a beak, a flat tail slab and flat wing slabs spread to x = ±0.55, standing on two bent legs with a toe each.
func birdMesh() *creature {
	c := &creature{}
	c.add(ellipsoid([3]float64{0, 0.45, 0}, [3]float64{0.13, 0.11, 0.22}))
	c.tube("neck", 0.04, [3]float64{0, 0.48, 0.15}, [3]float64{0, 0.66, 0.25})
	c.add(ellipsoid([3]float64{0, 0.7, 0.29}, [3]float64{0.065, 0.065, 0.065}))
	c.tube("beak", 0.02, [3]float64{0, 0.7, 0.33}, [3]float64{0, 0.69, 0.43})
	c.add(box([3]float64{-0.08, 0.42, -0.42}, [3]float64{0.08, 0.45, -0.15}))
	c.add(box([3]float64{0.08, 0.47, -0.1}, [3]float64{0.55, 0.5, 0.1}))
	c.add(box([3]float64{-0.55, 0.47, -0.1}, [3]float64{-0.08, 0.5, 0.1}))
	for s, x := range [2]float64{0.06, -0.06} {
		side := sideName(s)
		c.tube("leg"+side, 0.022, [3]float64{x, 0.38, 0.02}, [3]float64{x, 0.2, -0.05}, [3]float64{x, 0.03, 0})
		c.tube("toe"+side, 0.02, [3]float64{x, 0.02, -0.03}, [3]float64{x, 0.02, 0.12})
	}
	return c
}

// spiderMesh is a spider facing +Z: a round cephalothorax joined by a short waist to an ellipsoid abdomen behind it, and legs legs (8, or 6 for an insect with a head in front) each rising from the front body to a knee above it and down to its tip on the ground, the pairs fanned from the front back.
func spiderMesh(legs int) *creature {
	c := &creature{}
	front := [3]float64{0, 0.11, 0.05}
	angles := []float64{60, 25, -10, -45}
	if legs == 6 {
		front = [3]float64{0, 0.1, 0}
		angles = []float64{50, 0, -50}
		c.add(ellipsoid(front, [3]float64{0.05, 0.045, 0.07}))
		c.tube("", 0.022, [3]float64{0, 0.105, 0.05}, [3]float64{0, 0.11, 0.09})
		c.add(ellipsoid([3]float64{0, 0.11, 0.11}, [3]float64{0.035, 0.035, 0.035}))
		c.add(ellipsoid([3]float64{0, 0.1, -0.13}, [3]float64{0.05, 0.045, 0.08}))
	} else {
		c.add(ellipsoid(front, [3]float64{0.055, 0.055, 0.055}))
		c.tube("", 0.02, [3]float64{0, 0.11, 0.02}, [3]float64{0, 0.12, -0.05})
		c.add(ellipsoid([3]float64{0, 0.12, -0.11}, [3]float64{0.07, 0.065, 0.09}))
	}
	for k, a := range angles {
		for s := range 2 {
			th := a * math.Pi / 180
			dir := [3]float64{sign(s) * math.Cos(th), 0, math.Sin(th)}
			at := func(r, y float64) [3]float64 { p := add(front, scale(dir, r)); p[1] = y; return p }
			c.tube(fmt.Sprintf("leg%d%s", k+1, sideName(s)), 0.012, at(0.02, front[1]), at(0.12, front[1]+0.09), at(0.25, 0.012))
		}
	}
	return c
}

// snakeRadius is the test snake's radius at the share t of its length from the tail's tip: a tail tapering over its first 30%, a body 35 mm thick, a neck narrowing to 26 mm at 88% and a head 42 mm thick at 94%, ending in a 20 mm snout.
func snakeRadius(t float64) float64 {
	knots := [][2]float64{{0, 0.006}, {0.3, 0.035}, {0.84, 0.035}, {0.88, 0.026}, {0.94, 0.042}, {1, 0.02}}
	for i := 1; i < len(knots); i++ {
		if t <= knots[i][0] {
			u := (t - knots[i-1][0]) / (knots[i][0] - knots[i-1][0])
			return knots[i-1][1] + u*(knots[i][1]-knots[i-1][1])
		}
	}
	return knots[len(knots)-1][1]
}

// snakeMesh is a snake 1.2 m long lying on the ground in a wave along z, its head toward +Z, swept along its centre line (also returned) with snakeRadius.
func snakeMesh() (Mesh, [][3]float64) {
	var pts [][3]float64
	for i := range 241 {
		t := float64(i) / 240
		z := -0.6 + 1.2*t
		pts = append(pts, [3]float64{0.06 * math.Sin(2*math.Pi*t*2), snakeRadius(t), z})
	}
	return sweep(pts, snakeRadius), pts
}

// insideSolid reports whether p lies in a solid voxel of m's voxelisation at res along its longest extent, or next to one.
func insideSolid(m Mesh, res int) func(p [3]float64) bool {
	g, _ := newGridAlong(m, res, true)
	return func(p [3]float64) bool {
		i, j, k := g.cell(p)
		v := g.idx(i, j, k)
		in := g.solid[v]
		g.neighbours26(v, func(u int, _ float64) { in = in || g.solid[u] })
		return in
	}
}

// checkRig checks what every creature fit must hold: the template's bones with their parents, every landmark inside the mesh, every vertex weighted to sum 1, and the same result from a second fit.
func checkRig(t *testing.T, template string, m Mesh, o Options, r *Result) {
	t.Helper()
	specs := TemplateBonesN(template, segmentsOf(o))
	if len(r.Bones) != len(specs) {
		t.Fatalf("%d bones, want %d", len(r.Bones), len(specs))
	}
	for i, b := range r.Bones {
		parent := ""
		if b.Parent >= 0 {
			if b.Parent >= i {
				t.Errorf("bone %s comes before its parent", b.Name)
			}
			parent = r.Bones[b.Parent].Name
		}
		if b.Name != specs[i].Name || parent != specs[i].Parent {
			t.Errorf("bone %d is %s under %q, want %s under %q", i, b.Name, parent, specs[i].Name, specs[i].Parent)
		}
	}
	in := insideSolid(m, o.Resolution)
	for _, l := range r.Landmarks {
		if !in(l.Pos) {
			t.Errorf("landmark %s at %v is outside the mesh", l.Name, l.Pos)
		}
	}
	if len(r.Influences) != len(m.Positions) || r.FallbackVertices != 0 {
		t.Fatalf("%d influences for %d vertices, %d fallback", len(r.Influences), len(m.Positions), r.FallbackVertices)
	}
	for v, inf := range r.Influences {
		var sum float64
		for _, w := range inf.Weights {
			sum += float64(w)
		}
		if math.Abs(sum-1) > 1e-6 {
			t.Fatalf("vertex %d: weights sum to %v", v, sum)
		}
	}
	again, err := Fit(template, m, o)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r, again) {
		t.Error("a second fit differs from the first")
	}
}

func segmentsOf(o Options) int {
	if o.Segments == 0 {
		return DefaultSegments
	}
	return o.Segments
}

// weightWhere returns the weight of vertex in on the bones whose names keep says.
func weightWhere(r *Result, in Influence, keep func(name string) bool) float64 {
	var w float64
	for k := range 4 {
		if in.Weights[k] > 0 && keep(r.Bones[in.Joints[k]].Name) {
			w += float64(in.Weights[k])
		}
	}
	return w
}

// TestBird fits the bird: wings, legs, neck and tail are found where the mesh puts them, the wing and leg joints lie on their limbs, the toe points forward, and the wing, leg and tail vertices weigh on their own chains.
func TestBird(t *testing.T) {
	c := birdMesh()
	o := Options{Resolution: 96}
	r, err := Fit(TemplateBird, c.m, o)
	if err != nil {
		t.Fatal(err)
	}
	checkRig(t, TemplateBird, c.m, o, r)
	lm := landmarks(r)
	for _, w := range r.Warnings {
		t.Errorf("warning: %s", w.Message)
	}
	h := r.VoxelSize
	for s := range 2 {
		x := sideName(s)
		for _, n := range []string{"elbow", "wrist", "handTip", "wingTip", "featherTip"} {
			p := lm[n+x].Pos
			if sign(s)*p[0] < 0.12 || math.Abs(p[1]-0.485) > 0.015+h || math.Abs(p[2]) > 0.1+h {
				t.Errorf("%s at %v is off the %s wing", n+x, p, x)
			}
		}
		if lm["wingTip"+x].Pos[0]*sign(s) < 0.5 || lm["featherTip"+x].Pos[2] > -0.08 {
			t.Errorf("wing tips %v and %v are not at the wing's outer corners", lm["wingTip"+x].Pos, lm["featherTip"+x].Pos)
		}
		leg := append(append([][3]float64{}, c.limbs["leg"+x].pts...), c.limbs["toe"+x].pts...)
		for _, n := range []string{"knee", "hock", "ball", "toe"} {
			if d := polyDist(lm[n+x].Pos, leg); d > 0.022+1.5*h {
				t.Errorf("%s at %v is %.3f m off the leg's axis", n+x, lm[n+x].Pos, d)
			}
		}
		if lm["toe"+x].Pos[2] < lm["ball"+x].Pos[2]+0.05 || lm["hock"+x].Pos[2] > lm["knee"+x].Pos[2] {
			t.Errorf("the %s leg does not bend back at the hock and forward at the toe: %v", x, []Landmark{lm["knee"+x], lm["hock"+x], lm["ball"+x], lm["toe"+x]})
		}
	}
	if b := lm["beak"].Pos; b[2] < 0.4 || math.Abs(lm["tailTip"].Pos[0]) > 2*h || lm["head"].Pos[2] < 0.2 || lm["tailTip"].Pos[2] > -0.38 || lm["tailTip.L"].Pos[0] < 0.05 || lm["tailTip.R"].Pos[0] > -0.05 {
		t.Errorf("beak %v, head %v, tail tips %v %v %v", b, lm["head"].Pos, lm["tailTip"].Pos, lm["tailTip.L"].Pos, lm["tailTip.R"].Pos)
	}
	var wing, leg, tail int
	for v, in := range r.Influences {
		p := c.m.Positions[v]
		s := 0
		if p[0] < 0 {
			s = 1
		}
		side := [2]string{"Left", "Right"}[s]
		switch {
		case math.Abs(p[0]) > 0.3:
			wing++
			if w := weightWhere(r, in, func(n string) bool { return strings.HasPrefix(n, side+"Wing") }); w < 0.95 {
				t.Errorf("wing vertex %v weighs %.3f on the %s wing", p, w, side)
			}
		case p[1] < 0.25:
			leg++
			if w := weightWhere(r, in, func(n string) bool {
				return strings.HasPrefix(n, side) && strings.Contains(n, "Leg") || n == side+"Foot" || n == side+"Toe"
			}); w < 0.95 {
				t.Errorf("leg vertex %v weighs %.3f on the %s leg", p, w, side)
			}
		case p[2] < -0.3:
			tail++
			if w := weightWhere(r, in, func(n string) bool { return strings.HasPrefix(n, "Tail") }); w < 0.95 {
				t.Errorf("tail vertex %v weighs %.3f on the tail", p, w)
			}
		}
	}
	if wing < 8 || leg < 8 || tail < 4 {
		t.Fatalf("sampled %d wing, %d leg and %d tail vertices", wing, leg, tail)
	}
}

// TestFeatheredBird fits an upright songbird with no neck to speak of and a tail that hangs to its toes: the tail is no leg, the head's joint lies in the head and not in the bill, and each feather of the wings, a sheet open along its edge, moves with one bone, with all of them together on more than three.
func TestFeatheredBird(t *testing.T) {
	c := &creature{}
	trunk := [][3]float64{{0, 0.1, -0.085}, {0, 0.14, -0.02}, {0, 0.175, 0.014}, {0, 0.215, 0.034}, {0, 0.244, 0.05}, {0, 0.262, 0.092}}
	c.add(sweep(trunk, func(t float64) float64 { return 0.012 + 0.03*math.Sin(math.Pi*math.Min(1.1*t, 0.9)) }))
	c.tube("", 0.005, [3]float64{0, 0.262, 0.085}, [3]float64{0, 0.255, 0.135})
	c.tube("", 0.012, [3]float64{0, 0.1, -0.08}, [3]float64{0, 0.03, -0.24})
	var feathers, back [][2]int
	for s := range 2 {
		x := sign(s)
		c.tube("", 0.007, [3]float64{x * 0.022, 0.13, 0}, [3]float64{x * 0.025, 0.06, 0}, [3]float64{x * 0.025, 0.03, 0.006}, [3]float64{x * 0.025, 0.027, 0.03})
		from, to := c.add(sweep([][3]float64{{x * 0.025, 0.055, 0}, {x * 0.025, 0.05, -0.015}, {x * 0.025, 0.028, -0.02}}, func(float64) float64 { return 0.005 }))
		back = append(back, [2]int{from, to})
		c.tube("", 0.008, [3]float64{x * 0.02, 0.21, 0.03}, [3]float64{x * 0.28, 0.22, 0.03})
		for i := range 24 {
			at := x * (0.06 + 0.009*float64(i))
			var m Mesh
			for j := range 4 {
				z := 0.03 - 0.02*float64(j)
				m.Positions = append(m.Positions, [3]float64{at, 0.222, z}, [3]float64{at + 0.012, 0.224, z})
			}
			for j := range int32(3) {
				m.Triangles = append(m.Triangles, [3]int32{2 * j, 2*j + 1, 2*j + 3}, [3]int32{2 * j, 2*j + 3, 2*j + 2})
			}
			from, to := c.add(m)
			feathers = append(feathers, [2]int{from, to})
		}
	}
	r, err := Fit(TemplateBird, c.m, Options{Resolution: 128})
	if err != nil {
		t.Fatal(err)
	}
	lm := landmarks(r)
	for s := range 2 {
		x := sideName(s)
		if p := lm["toe"+x].Pos; p[0]*sign(s) < 0.015 || p[2] < 0 {
			t.Errorf("toe%s at %.3f is on no leg", x, p)
		}
		for v := back[s][0]; v < back[s][1]; v++ {
			if w := weightWhere(r, r.Influences[v], func(n string) bool { return strings.HasSuffix(n, "Foot") || strings.HasSuffix(n, "Toe") }); c.m.Positions[v][1] < 0.04 && w < 0.99 {
				t.Errorf("the hind toe at %.3f weighs %.3f on the foot", c.m.Positions[v], w)
				break
			}
		}
	}
	if p := lm["tailTip"].Pos; p[2] > -0.2 {
		t.Errorf("the tail's tip at %.3f is not at its end", p)
	}
	if p := lm["head"].Pos; p[1] < 0.22 || p[2] < 0.03 || p[2] > 0.085 {
		t.Errorf("the head's joint at %.3f is not in the head", p)
	}
	bones := map[uint16]bool{}
	for _, f := range feathers {
		on := r.Influences[f[0]].Joints[0]
		bones[on] = true
		for v := f[0]; v < f[1]; v++ {
			if in := r.Influences[v]; in.Joints[0] != on || in.Weights[0] != 1 {
				t.Errorf("the feather at %.3f bends", c.m.Positions[f[0]])
				break
			}
		}
	}
	if len(bones) < 4 {
		t.Errorf("the feathers of both wings hang on %d bones", len(bones))
	}
}

// TestLegged fits the spider and the hexapod: every leg is found and numbered from the front, its joints lie on the leg's axis with the knee at its raised bend, and the outer half of each leg weighs on that leg's bones alone.
func TestLegged(t *testing.T) {
	for _, tc := range []struct {
		template string
		legs     int
	}{{TemplateSpider, 8}, {TemplateHexapod, 6}} {
		t.Run(tc.template, func(t *testing.T) {
			c := spiderMesh(tc.legs)
			o := Options{Resolution: 96}
			r, err := Fit(tc.template, c.m, o)
			if err != nil {
				t.Fatal(err)
			}
			checkRig(t, tc.template, c.m, o, r)
			for _, w := range r.Warnings {
				// The spider's head is the front of its cephalothorax, with no neck to find.
				if tc.legs == 6 || w.Landmarks[0] != "neck" {
					t.Errorf("warning: %s", w.Message)
				}
			}
			lm := landmarks(r)
			h := r.VoxelSize
			if lm["headTip"].Pos[2] < lm["neck"].Pos[2] || lm["neck"].Pos[2] < lm["waist"].Pos[2] || lm["waist"].Pos[2] < lm["abdomenTip"].Pos[2] {
				t.Errorf("the body does not run from the head %v back through the neck %v and waist %v to the abdomen %v", lm["headTip"].Pos, lm["neck"].Pos, lm["waist"].Pos, lm["abdomenTip"].Pos)
			}
			for k := 1; k <= tc.legs/2; k++ {
				for s := range 2 {
					name := fmt.Sprintf("leg%d%s", k, sideName(s))
					l := c.limbs[name]
					for _, j := range []string{"knee", "ankle", "tip"} {
						p := lm[fmt.Sprintf("%s%d%s", j, k, sideName(s))].Pos
						if d := polyDist(p, l.pts); d > l.r+1.5*h {
							t.Errorf("%s of %s at %v is %.3f m off its axis", j, name, p, d)
						}
					}
					if knee := lm[fmt.Sprintf("knee%d%s", k, sideName(s))].Pos; length(sub(knee, l.pts[1])) > 0.04 {
						t.Errorf("knee of %s at %v, want near %v", name, knee, l.pts[1])
					}
					bone := fmt.Sprintf("%s%d", [2]string{"Left", "Right"}[s], k)
					hip := l.pts[0]
					reach := length(sub(l.pts[2], hip))
					n := 0
					for v := l.start; v < l.end; v++ {
						p := c.m.Positions[v]
						if q := sub(p, hip); math.Hypot(q[0], q[2]) < 0.55*reach {
							continue
						}
						n++
						if w := weightWhere(r, r.Influences[v], func(b string) bool { return strings.HasPrefix(b, bone) }); w < 0.95 {
							t.Errorf("%s vertex %v weighs %.3f on %s", name, p, w, bone)
						}
					}
					if n < 16 {
						t.Errorf("sampled %d vertices of %s", n, name)
					}
				}
			}
		})
	}
}

// TestSerpent fits the snake with the default and a longer spine: the head is found at the +Z end, the neck at its narrowing and the tail's base where it tapers, every spine joint lies on the centre line in order from the neck back, the jaw lies below the head's axis, and the tail's tip and the head weigh on their own bones.
func TestSerpent(t *testing.T) {
	m, centre := snakeMesh()
	for _, segments := range []int{0, 12} {
		t.Run(fmt.Sprint(segments), func(t *testing.T) {
			o := Options{Resolution: 128, Segments: segments}
			r, err := Fit(TemplateSerpent, m, o)
			if err != nil {
				t.Fatal(err)
			}
			checkRig(t, TemplateSerpent, m, o, r)
			for _, w := range r.Warnings {
				t.Errorf("warning: %s", w.Message)
			}
			lm := landmarks(r)
			n := segmentsOf(o)
			h := r.VoxelSize
			// arcOf is the share of the centre line's length nearest p.
			arcOf := func(p [3]float64) float64 {
				best, bd := 0, math.Inf(1)
				for i, c := range centre {
					if d := length(sub(p, c)); d < bd {
						best, bd = i, d
					}
				}
				return float64(best) / float64(len(centre)-1)
			}
			if a := arcOf(lm["nose"].Pos); a < 0.97 {
				t.Errorf("nose at %.2f of the length", a)
			}
			if a := arcOf(lm["tailTip"].Pos); a > 0.03 {
				t.Errorf("tail tip at %.2f of the length", a)
			}
			if a := arcOf(lm["neck"].Pos); math.Abs(a-0.88) > 0.03 {
				t.Errorf("neck at %.2f of the length, want 0.88", a)
			}
			if a := arcOf(lm["tailBase"].Pos); a < 0.05 || a > 0.25 {
				t.Errorf("tail base at %.2f of the length", a)
			}
			prev := arcOf(lm["neck"].Pos)
			for k := 1; k <= n; k++ {
				name := fmt.Sprintf("spine%d", k)
				if k == n {
					name = "tailBase"
				}
				p := lm[name].Pos
				if d := polyDist(p, centre); d > 1.5*h {
					t.Errorf("%s at %v is %.3f m off the centre line", name, p, d)
				}
				a := arcOf(p)
				if a >= prev {
					t.Errorf("%s at %.3f of the length is not behind the joint before it at %.3f", name, a, prev)
				}
				prev = a
			}
			head := r.Bones[len(r.Bones)-2]
			if lm["jaw"].Pos[1] >= head.Head[1]+0.25*(head.Tail[1]-head.Head[1]) || lm["chin"].Pos[1] >= head.Tail[1] {
				t.Errorf("jaw %v and chin %v are not below the head %v to %v", lm["jaw"].Pos, lm["chin"].Pos, head.Head, head.Tail)
			}
			var tip, skull int
			for v, in := range r.Influences {
				a := arcOf(m.Positions[v])
				switch {
				case a < 0.04:
					tip++
					if w := weightWhere(r, in, func(b string) bool { return b == "Tail" }); w < 0.9 {
						t.Errorf("tail tip vertex %v weighs %.3f on Tail", m.Positions[v], w)
					}
				case a > 0.95:
					skull++
					if w := weightWhere(r, in, func(b string) bool { return b == "Head" || b == "Jaw" }); w < 0.9 {
						t.Errorf("head vertex %v weighs %.3f on Head and Jaw", m.Positions[v], w)
					}
				}
			}
			if tip < 16 || skull < 16 {
				t.Fatalf("sampled %d tail tip and %d head vertices", tip, skull)
			}
		})
	}
}

// TestCreatureErrors fits the creature templates to bodies that are not theirs, and checks their options.
func TestCreatureErrors(t *testing.T) {
	spider := spiderMesh(8).m
	if _, err := Fit(TemplateHexapod, spider, Options{Resolution: 64}); err == nil || !strings.Contains(err.Error(), "found 8 legs") {
		t.Errorf("err = %v, want one counting 8 legs", err)
	}
	if _, err := Fit(TemplateSpider, spiderMesh(6).m, Options{Resolution: 64}); err == nil || !strings.Contains(err.Error(), "found 6 legs") {
		t.Errorf("err = %v, want one counting 6 legs", err)
	}
	if _, err := Fit(TemplateSpider, spider, Options{Resolution: 64, Segments: 5}); err == nil || !strings.Contains(err.Error(), "serpent") {
		t.Errorf("err = %v, want segments refused off a serpent", err)
	}
	m, _ := snakeMesh()
	if _, err := Fit(TemplateSerpent, m, Options{Resolution: 64, Segments: 40}); err == nil || !strings.Contains(err.Error(), "outside 3 to 32") {
		t.Errorf("err = %v, want too many segments refused", err)
	}
	if _, err := Fit(TemplateBird, spider, Options{Resolution: 64, Landmarks: map[string][3]float64{"tailBase.L": {}}}); err == nil || !strings.Contains(err.Error(), `unknown bird landmark "tailBase.L"`) {
		t.Errorf("err = %v, want unknown bird landmark", err)
	}
}
