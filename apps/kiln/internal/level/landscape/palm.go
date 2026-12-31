package landscape

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Palm is a coconut palm height metres tall: a leaning ringed trunk, arching fronds of narrow leaflets and a few nuts.
func Palm(name string, height float64, green string, seed int64) (Object, error) {
	r := NewRand(seed + 60)
	// The trunk swells at its foot and leans before it rises.
	turn, lean := r.F()*2*math.Pi, r.In(0.12, 0.3)*height
	spine := func(t float64) Vec {
		out := lean * (1 - math.Pow(1-t, 1.8))
		return Vec{math.Cos(turn) * out, height*t*(1-0.04*t) - 0.25*(1-t), math.Sin(turn) * out}
	}
	const rings, segs = 26, 12
	trunk := &surface{}
	bark := NewCanvas(256, 512, RGB("#8b7d69"), 1)
	bark.Each(func(i int, x, y float64) {
		u, v := x/256, y/512
		// Scars of fallen fronds ring the trunk, split by fine cracks along it.
		ring := v*16 + 0.12*math.Sin(2*math.Pi*u) + 0.35*(Fractal(u*6, v*12, 6, 12, 3, uint64(seed))-0.5)
		t := ring - math.Floor(ring)
		crack := Fractal(u*40, v*10, 40, 10, 3, uint64(seed)+1)
		h := Smooth(0, 0.18, t)*(1-0.35*t) - 0.6*Smooth(0.6, 0.8, crack)
		bark.Height[i] = 7 * h
		bark.Color[i] = Scale(bark.Color[i], 0.45+0.55*Clamp(h, 0, 1)+0.5*(crack-0.5))
	})
	for j := range rings + 1 {
		t := float64(j) / rings
		c := spine(t)
		up := Unit(Sub(spine(min(t+0.02, 1)), spine(max(t-0.02, 0))))
		side := Unit(Cross(up, Vec{0, 0, 1}))
		fwd := Cross(side, up)
		rad := height * (0.0165 + 0.018*math.Pow(1-t, 9) - 0.004*t)
		for i := range segs + 1 {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / segs)
			n := Add(Scale(side, cos), Scale(fwd, sin))
			trunk.add(Add(c, Scale(n, rad)), n, float64(i)/segs, -t*height/3.2)
		}
	}
	for j := range uint32(rings) {
		for i := range uint32(segs) {
			a := j*(segs+1) + i
			trunk.quad(a, a+1, a+segs+2, a+segs+1)
		}
	}
	mat := &Model{}
	trunk.mat = mat.Mat("bark", "#ffffff", 0.95, 0).Paint(bark.Base(), bark.Normal(0.6), nil, true).Material
	trunk.mat.Roughness = 0.95

	frond := &surface{mat: plantMaterial("fronds", palmFrond(RGB(green), seed).Base())}
	frond.mat.DoubleSided = false
	top := spine(1)
	const count, steps = 21, 9
	for k := range count {
		// The young ones stand up, the old ones hang.
		age := (float64(k) + 0.5) / count
		a := float64(k)*2.39996 + r.Off(0.25)
		sin, cos := math.Sincos(a)
		long, wide := height*0.40*r.In(0.88, 1.1), height*0.105
		rise := Mix(1.25, -0.15, age) + r.Off(0.1)
		sag := Mix(1.0, 1.55, age) * r.In(0.9, 1.15)
		roll := r.Off(0.45)
		x, y, ang := height*0.012, 0.0, rise
		var last [3]uint32
		for j := range steps + 1 {
			t := float64(j) / steps
			at := Add(top, Vec{cos * x, y, sin * x})
			dir := Vec{cos * math.Cos(ang), math.Sin(ang), sin * math.Cos(ang)}
			over := Unit(Cross(Vec{-sin, 0, cos}, dir))
			if over[1] < 0 {
				over = Scale(over, -1)
			}
			// Leaflets fold down on either side of the rib like a roof.
			s, c := math.Sincos(roll * t)
			side := Add(Scale(Vec{-sin, 0, cos}, c), Scale(over, s))
			nrm := Unit(Add(Scale(over, 0.8), Vec{0, 0.6, 0}))
			w := wide * (0.55 + 0.45*math.Sin(math.Pi*min(t*1.1+0.1, 1)))
			edge := func(k float64) Vec { return Add(at, Add(Scale(side, k*w), Scale(over, -0.32*w))) }
			v := 1 - t
			// The crown is dark in the middle, where the fronds lie over each other.
			l, m, q := frond.add(edge(-1), Unit(Sub(nrm, Scale(side, 0.45))), 0, v), frond.add(at, nrm, 0.5, v), frond.add(edge(1), Unit(Add(nrm, Scale(side, 0.45))), 1, v)
			frond.tint(Scale(white, Mix(0.45, 1, Smooth(0, 0.5, t))*Mix(1, 0.8, age)), 1)
			if j > 0 {
				frond.card(last[0], last[1], m, l)
				frond.card(last[1], last[2], q, m)
			}
			last = [3]uint32{l, m, q}
			x, y = x+math.Cos(ang)*long/steps, y+math.Sin(ang)*long/steps
			ang -= sag * (0.35 + 1.3*t) / steps
		}
	}
	nuts := &surface{mat: plain("nuts", RGB("#6d5a2c"), 0.6)}
	for k := range 5 {
		a := float64(k)*1.3 + r.Off(0.3)
		size := height * 0.014
		at := Add(top, Vec{math.Cos(a) * height * 0.026, -height * r.In(0.012, 0.03), math.Sin(a) * height * 0.026})
		ball(nuts, at, size)
	}
	return object(name, trunk, frond, nuts)
}

// ball adds a sphere.
func ball(s *surface, at Vec, r float64) {
	const n = 4
	for side := range 6 {
		base := uint32(len(s.pos))
		for j := range n + 1 {
			for i := range n + 1 {
				d := cubeDir(side, 2*float64(i)/n-1, 1-2*float64(j)/n)
				s.add(Add(at, Scale(d, r)), d, 0, 0)
			}
		}
		for j := range uint32(n) {
			for i := range uint32(n) {
				a := base + j*(n+1) + i
				s.quad(a, a+n+1, a+n+2, a+1)
			}
		}
	}
}

// palmFrond paints a frond that grows up from the middle of the lower edge.
func palmFrond(green Vec, seed int64) *Canvas {
	const w, h = 256, 768
	c := NewCanvas(w, h, Scale(green, 0.8), 0.7)
	for i := range c.Alpha {
		c.Alpha[i] = 0
	}
	r := NewRand(seed + 61)
	const pairs = 58
	for k := range pairs {
		t := (float64(k) + 0.5) / pairs
		for _, side := range []float64{-1, 1} {
			ang := -math.Pi/2 + side*Mix(1.25, 0.35, t*t) + r.Off(0.06)
			long := w * 0.62 * math.Pow(math.Sin(math.Pi*Mix(0.12, 0.93, t)), 0.6) * r.In(0.85, 1.05)
			x, y := float64(w)/2, h*(0.93-0.86*t)
			col := Scale(green, r.In(0.6, 1.2))
			if r.F() < 0.12 {
				col = Lerp(col, RGB("#a89a55"), 0.6)
			}
			const steps = 5
			for m := range steps {
				u0, u1 := float64(m)/steps, float64(m+1)/steps
				nx, ny := x+math.Cos(ang)*long/steps, y+math.Sin(ang)*long/steps
				ribbon(c, x, y, nx, ny, 4.6*(1-0.75*u0), 4.6*(1-0.75*u1), Lerp(Scale(col, 0.65), col, u0), Lerp(Scale(col, 0.65), Scale(col, 1.15), u1))
				x, y = nx, ny
				ang -= side * 0.05
			}
		}
	}
	rib := RGB("#9a9a4c")
	ribbon(c, w/2, h, w/2, h*0.05, 3.6, 1, rib, Scale(rib, 1.1))
	return c
}
