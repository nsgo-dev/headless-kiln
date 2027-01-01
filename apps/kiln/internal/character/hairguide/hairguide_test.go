package hairguide

import (
	"math"
	"reflect"
	"testing"
)

// tube adds a closed tube of radius r along path to m and returns its vertices, from and to.
func tube(m *Mesh, r float64, path ...Vec) [2]int {
	const sides = 6
	from := len(m.Pos)
	for i, p := range path {
		a, b := path[max(i-1, 0)], path[min(i+1, len(path)-1)]
		d := b.sub(a).dir()
		x := d.cross(Vec{0, 0, 1})
		if x.len() < 0.1 {
			x = d.cross(Vec{1, 0, 0})
		}
		x = x.dir()
		y := d.cross(x)
		for s := range sides {
			t := 2 * math.Pi * float64(s) / sides
			m.Pos = append(m.Pos, p.plus(x, r*math.Cos(t)).plus(y, r*math.Sin(t)))
		}
	}
	quad := func(a, b, c, d int) {
		m.Tris = append(m.Tris, [3]int32{int32(a), int32(b), int32(c)}, [3]int32{int32(a), int32(c), int32(d)})
	}
	for i := range len(path) - 1 {
		for s := range sides {
			a, b := from+i*sides, from+(i+1)*sides
			quad(a+s, a+(s+1)%sides, b+(s+1)%sides, b+s)
		}
	}
	for s := 1; s+1 < sides; s++ {
		end := len(m.Pos) - sides
		m.Tris = append(m.Tris, [3]int32{int32(from), int32(from + s + 1), int32(from + s)}, [3]int32{int32(end), int32(end + s), int32(end + s + 1)})
	}
	return [2]int{from, len(m.Pos)}
}

// ball adds a ball.
func ball(m *Mesh, c Vec, r float64) {
	var path []Vec
	from := len(m.Pos)
	for i := range 9 {
		path = append(path, c.add(Vec{0, r * math.Cos(math.Pi*(0.02+0.96*float64(i)/8)), 0}))
	}
	tube(m, 1, path...)
	for v := from; v < len(m.Pos); v++ {
		p := &m.Pos[v]
		out := math.Sqrt(max(0, r*r-(p[1]-c[1])*(p[1]-c[1])))
		p[0], p[2] = c[0]+(p[0]-c[0])*out, c[2]+(p[2]-c[2])*out
	}
}

// figure is a head, a neck and a trunk of a 1.6 m figure.
func figure() (Mesh, Skull) {
	var m Mesh
	ball(&m, Vec{0, 1.5, 0}, 0.1)
	tube(&m, 0.05, Vec{0, 1.3, 0}, Vec{0, 1.45, 0})
	tube(&m, 0.11, Vec{0, 0, 0}, Vec{0, 0.7, 0}, Vec{0, 1.3, 0})
	return m, Skull{Pivot: Vec{0, 1.4, 0}, Top: 1.6, Hips: 0.9, Ground: 0}
}

// lock hangs a lock at angle a round the head down to low.
func lock(m *Mesh, a, low float64) [2]int {
	s, c := math.Sin(a), math.Cos(a)
	path := []Vec{{0.06 * s, 1.58, 0.06 * c}, {0.1 * s, 1.52, 0.1 * c}, {0.125 * s, 1.44, 0.125 * c}}
	for y := 1.38; y > low; y -= 0.05 {
		path = append(path, Vec{0.14 * s, y, 0.14 * c})
	}
	return tube(m, 0.012, append(path, Vec{0.14 * s, low, 0.14 * c})...)
}

func TestFind(t *testing.T) {
	back := []float64{110, 130, 150, 170, 190, 210, 230, 250}
	build := func(low float64) (Mesh, Skull, [2]int) {
		m, sk := figure()
		from := len(m.Pos)
		for _, a := range back {
			lock(&m, a*math.Pi/180, low)
		}
		return m, sk, [2]int{from, len(m.Pos)}
	}
	m, sk, hair := build(1.1)
	// What is no hair: a scarf round the neck with its end on the back, a staff beside the head, a beard and a whisker beside it.
	var ring []Vec
	for i := range 13 {
		ring = append(ring, Vec{0.07 * math.Sin(float64(i)*math.Pi/6), 1.37, 0.07 * math.Cos(float64(i)*math.Pi/6)})
	}
	tube(&m, 0.02, append(ring, Vec{0, 1.2, -0.16})...)
	tube(&m, 0.015, Vec{0.35, 0, 0.05}, Vec{0.35, 1, 0.05}, Vec{0.35, 1.7, 0.05})
	tube(&m, 0.02, Vec{0, 1.43, 0.1}, Vec{0, 1.35, 0.11}, Vec{0, 1.22, 0.12})
	tube(&m, 0.02, Vec{0.1, 1.44, 0.045}, Vec{0.1, 1.35, 0.05}, Vec{0.07, 1.22, 0.08})
	h := Find(m, sk)
	if h == nil || !h.Long || len(h.Verts) != hair[1]-hair[0] || int(h.Verts[0]) != hair[0] {
		t.Fatalf("hair = %+v, want the vertices %v, long", h, hair)
	}
	for i, d := range h.down {
		if p := m.Pos[h.Verts[i]]; p[1] < 1.11 && (d < 0.3 || d > 0.5) {
			t.Errorf("a tip at %v lies %.3f down its lock", p, d)
		}
	}

	m, sk, _ = build(1.36)
	if h := Find(m, sk); h == nil || h.Long {
		t.Errorf("hair to the nape = %+v, want hair, not long", h)
	}
	m, sk = figure()
	if h := Find(m, sk); h != nil {
		t.Errorf("a bald figure has %d vertices of hair", len(h.Verts))
	}
	// A part named hair is hair in one piece too, and then nothing else is.
	m, sk, hair = build(1.1)
	m.Named = make([]bool, len(m.Pos))
	for v := hair[0]; v < hair[0]+(hair[1]-hair[0])/2; v++ {
		m.Named[v] = true
	}
	if h := Find(m, sk); h == nil || len(h.Verts) != (hair[1]-hair[0])/2 {
		t.Errorf("named hair = %+v, want half of %v", h, hair)
	}
}

func TestNamed(t *testing.T) {
	for name, want := range map[string]bool{"hair": true, "Hair_Back": true, "PonytailMesh": true, "HAIR": true, "M_hair.001": true, "hairband": false, "HairBand": false, "beard hair": false, "eyebrow": false, "chair": false, "": false} {
		if Named(name) != want {
			t.Errorf("Named(%q) = %v", name, !want)
		}
	}
}

func TestLay(t *testing.T) {
	m, sk := figure()
	for a := 110.0; a <= 250; a += 10 {
		lock(&m, a*math.Pi/180, 1.0)
	}
	l := Lay(m, Find(m, sk), sk, MostGuides, MostSegments)
	if n := len(l.Guides); n < 3 || n > MostGuides {
		t.Fatalf("%d guides down a sheet of hair", n)
	}
	for g, gd := range l.Guides {
		if gd.Strand != 0 || len(gd.Points) < 4 {
			t.Errorf("guide %d of one sheet = %+v", g, gd)
		}
		for k := 0; k+1 < len(gd.Points); k++ {
			if d := gd.Points[k+1].sub(gd.Points[k]).len(); d < 0.05 || d > 0.15 {
				t.Errorf("guide %d segment %d is %.3f m long", g, k, d)
			}
		}
	}
	for i, in := range l.Influences {
		sum := 0.0
		for _, x := range in {
			sum += x.Weight
			if x.Guide >= len(l.Guides) || x.Guide >= 0 && x.Joint > len(l.Guides[x.Guide].Points)-2 {
				t.Fatalf("vertex %d follows %+v", i, x)
			}
		}
		if len(in) == 0 || len(in) > 4 || math.Abs(sum-1) > 1e-9 {
			t.Fatalf("vertex %d follows %+v", i, in)
		}
	}

	m, sk = figure()
	for _, a := range []float64{80, 90, 100, 260, 270, 280} {
		lock(&m, a*math.Pi/180, 1.0)
	}
	l = Lay(m, Find(m, sk), sk, MostGuides, MostSegments)
	strands := map[int]bool{}
	for _, gd := range l.Guides {
		strands[gd.Strand] = true
	}
	if len(strands) != 2 {
		t.Errorf("two pigtails are %d strands of %d guides", len(strands), len(l.Guides))
	}
}

// TestSimulate swings the hair of a figure that turns its head and runs on the spot with the wind in its hair, an arm swinging through it, and measures the strands apart from Simulate's own report.
func TestSimulate(t *testing.T) {
	m, sk := figure()
	for a := 110.0; a <= 250; a += 10 {
		lock(&m, a*math.Pi/180, 1.0)
	}
	h := Find(m, sk)
	l := Lay(m, h, sk, MostGuides, MostSegments)
	caps := []Capsule{{Bone: "Chest", A: Vec{-0.02, 1.2, 0}, B: Vec{0.02, 1.2, 0}, Radius: 0.1}, {Bone: "Chest", A: Vec{-0.02, 1.1, 0}, B: Vec{0.02, 1.1, 0}, Radius: 0.1}, {Bone: "Head", A: Vec{0, 1.5, 0}, B: Vec{0, 1.5, 0}, Radius: 0.09}, {Bone: "LeftUpperArm", A: Vec{0.2, 1.25, 0}, B: Vec{0.24, 1, 0}, Radius: 0.03}}
	l.Thicken(m, h, sk, caps)
	var strands []Strand
	for g, gd := range l.Guides {
		st := Strand{Rest: gd.Points, Thick: gd.Thick}
		if g > 0 {
			st.Beside = append(st.Beside, g-1)
		}
		if g+1 < len(l.Guides) {
			st.Beside = append(st.Beside, g+1)
		}
		strands = append(strands, st)
	}
	var cols []Collider
	for _, c := range caps {
		cols = append(cols, Collider{A: c.A, B: c.B, Radius: c.Radius, Head: c.Bone == "Head", Limb: limb(c.Bone)})
	}
	rest := Frame{Pos: sk.Pivot, Rot: Quat{0, 0, 0, 1}}
	motion := func(still bool) Motion {
		mo := Motion{Loop: true, Ground: math.Inf(-1)}
		if !still {
			mo.Air = Vec{0, 0, -3}
		}
		for k := range 25 {
			u := 2 * math.Pi * float64(k) / 24
			a := 0.0
			if !still {
				a = 1
			}
			turn := 0.35 * a * math.Sin(u)
			up := Vec{0, 0.03 * a * math.Cos(2*u), 0}
			mo.Times = append(mo.Times, float64(k)/30)
			mo.Head = append(mo.Head, Frame{Pos: rest.Pos.add(up), Rot: Quat{0, math.Sin(turn / 2), 0, math.Cos(turn / 2)}})
			var ends [][2]Vec
			for i, c := range caps {
				e := [2]Vec{c.A.add(up), c.B.add(up)}
				if i == 3 {
					e[1] = e[1].add(Vec{-0.1 * a, 0.1 * a, -0.2 * a * (1 - math.Cos(u)) / 2})
				}
				ends = append(ends, e)
			}
			mo.Ends = append(mo.Ends, ends)
		}
		return mo
	}
	mo := motion(false)
	res := Simulate(strands, rest, cols, mo, 1)
	far := 0.0
	for k, pose := range res.Points {
		for i, x := range pose {
			for s := 0; s+1 < len(x); s++ {
				long := strands[i].Rest[s+1].sub(strands[i].Rest[s]).len()
				if d := math.Abs(x[s+1].sub(x[s]).len()/long - 1); d > 0.01 {
					t.Errorf("key %d strand %d segment %d is %.2f%% off its length", k, i, s, 100*d)
				}
				for c, e := range mo.Ends[k] {
					if s == 0 && cols[c].Head {
						continue
					}
					for q := range 11 {
						p := x[s].plus(x[s+1].sub(x[s]), float64(q)/10)
						if in := cols[c].Radius - p.sub(closest(e[0], e[1], p)).len(); in > 1e-3 {
							t.Errorf("key %d strand %d segment %d lies %.1f mm in collider %d", k, i, s, 1000*in, c)
						}
					}
				}
			}
			last := len(x) - 1
			far = max(far, mo.Head[k].local(x[last]).sub(rest.local(strands[i].Rest[last])).len())
		}
	}
	if far < 0.03 || far > 0.4 {
		t.Errorf("the tips swing %.3f m about the head", far)
	}
	if res.Seam > res.Step || res.Step <= 0 {
		t.Errorf("the seam is %.4f m and a step %.4f m", res.Seam, res.Step)
	}
	if !reflect.DeepEqual(res.Turns[0], res.Turns[len(res.Turns)-1]) {
		t.Error("the cycle does not end as it starts")
	}
	if !reflect.DeepEqual(res, Simulate(strands, rest, cols, motion(false), 1)) {
		t.Error("the same strands swing another way the second time")
	}

	res = Simulate(strands, rest, cols, motion(true), 1)
	for i, x := range res.Points[12] {
		for s, p := range x {
			if d := p.sub(strands[i].Rest[s]).len(); d > 2e-3 {
				t.Errorf("strand %d joint %d of a still figure moves %.1f mm", i, s, 1000*d)
			}
		}
	}
}
