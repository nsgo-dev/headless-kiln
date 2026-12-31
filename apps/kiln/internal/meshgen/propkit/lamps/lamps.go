// Package lamps models the floor lamps of kiln gen mesh floorlamp, each with its shade open at both ends, the bulb and socket inside it, the joints that hold it up and the cable that leads away.
package lamps

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Styles are the styles of Floor.
var Styles = []string{"tripod", "arc", "classic", "pharmacy"}

// sizes are each style's own height in metres, the height it has as modelled, and how much of a change in height its stem takes up.
var sizes = map[string]struct{ own, modelled, stem float64 }{"tripod": {1.5, 1.43, 0.985}, "arc": {2, 1.99, 1.98}, "classic": {1.6, 1.46, 0.962}, "pharmacy": {1.3, 1.12, 1.11}}

var upward = Vec{0, 1, 0}

// lamp is a lamp under way: its light, on or off, and the materials every style has.
type lamp struct {
	m   *Model
	o   *Options
	lit bool
	// h scales what grows with the lamp's height.
	h float64
}

// Floor builds a floor lamp that stands on y = 0.
func Floor(o *Options) (*Model, error) {
	l := &lamp{m: &Model{}, o: o, lit: !o.On("off"), h: 1 + (o.Or("height", sizes[o.Style].own)-sizes[o.Style].modelled)/sizes[o.Style].stem}
	switch o.Style {
	case "tripod":
		l.tripod()
	case "arc":
		l.arc()
	case "classic":
		l.classic()
	default:
		l.pharmacy()
	}
	return l.m, nil
}

// bulb adds a lamp bulb whose cap is at p, hanging or standing along dir, with its socket.
func (l *lamp) bulb(p, dir Vec, r float64) {
	glass := l.m.Mat("bulb_glow", "#fff3dc", 0.3, 0)
	if l.lit {
		glass.Glow("#ffd9a0", 6)
	}
	k := r / 0.03
	place := func(s *Shell) *Shell { return s.Map(func(q Vec) Vec { return Add(p, turned(q, dir)) }) }
	glass.Add(place(Lathe(Profile([][2]float64{{0, 0}, {0.013 * k, 0}, {0.013 * k, 0}, {0.014 * k, 0.012 * k}, {0.022 * k, 0.032 * k}, {0.0295 * k, 0.053 * k}, {0.028 * k, 0.074 * k}, {0.017 * k, 0.09 * k}, {0, 0.095 * k}}, 4), 24)))
	socket := l.m.Mat("socket_plastic", "#1d1b19", 0.45, 0)
	socket.Add(place(Lathe(Profile([][2]float64{{0, -0.045 * k}, {0.011 * k, -0.045 * k}, {0.017 * k, -0.04 * k}, {0.0175 * k, -0.02 * k}, {0.0175 * k, -0.02 * k}, {0.0168 * k, -0.02 * k}, {0.0168 * k, 0.003 * k}, {0.0168 * k, 0.003 * k}, {0.0135 * k, 0.003 * k}, {0.0135 * k, 0.001}, {0, 0.001}}, 3), 24)))
}

// turned carries a point modelled along +Y over to the direction dir.
func turned(q, dir Vec) Vec {
	y := Unit(dir)
	ref := Vec{0, 0, 1}
	if math.Abs(Dot(ref, y)) > 0.9 {
		ref = Vec{1, 0, 0}
	}
	x := Unit(Cross(y, ref))
	z := Cross(x, y)
	return Add(Scale(x, q[0]), Add(Scale(y, q[1]), Scale(z, q[2])))
}

// lead runs a cable from the foot of the lamp away over the floor, with a switch on the way.
func (l *lamp) lead(from ...Vec) {
	r := l.o.Rand
	const rad = 0.0028
	end := from[len(from)-1]
	z := -1.0
	path := append([]Vec{}, from...)
	x := end[0]
	for k := range 5 {
		x += r.Off(0.11)
		path = append(path, Vec{x, rad, end[2] + z*0.09*float64(k+1)})
	}
	line := Spline(path, 12*(len(path)-1))
	for i := range line {
		line[i][1] = max(line[i][1], rad)
	}
	black := l.m.Mat("cable_rubber", "#1b1a19", 0.6, 0)
	black.Add(Tube(line, upward, 8, Round(rad)))
	// The plug lies at the end.
	tip, back := line[len(line)-1], line[len(line)-4]
	dir := Unit(Sub(tip, back))
	yaw := math.Atan2(dir[0], dir[2])
	black.Add(Lathe(Profile([][2]float64{{0, -0.012}, {0.0045, -0.012}, {0.006, 0.004}, {0.0165, 0.012}, {0.0175, 0.018}, {0.0175, 0.03}, {0.016, 0.033}, {0, 0.033}}, 3), 20).Map(func(q Vec) Vec {
		return rot(Vec{q[0], max(q[2]*0.62, -0.0102) + 0.0102, q[1]}, yaw)
	}).Move(tip[0], 0, tip[2]))
	pins := l.m.Mat("plug_brass", "#b89656", 0.3, 1)
	for _, s := range []float64{-0.0095, 0.0095} {
		pins.Add(Tube([]Vec{{0, 0, 0.03}, {0, 0, 0.05}}, upward, 8, Round(0.0022)).Move(s, 0.0102, 0).Map(func(q Vec) Vec { return rot(q, yaw) }).Move(tip[0], 0, tip[2]))
	}
	at := len(line) * 2 / 3
	dir = Unit(Sub(line[at+1], line[at]))
	black.Add(Box(0.022, 0.016, 0.058, 0.007, 3).RotY(math.Atan2(dir[0], dir[2])).Move(line[at][0], 0.008, line[at][2]))
	knob := l.m.Mat("switch_plastic", "#b9b2a4", 0.4, 0)
	knob.Add(Box(0.007, 0.006, 0.015, 0.002, 2).RotY(math.Atan2(dir[0], dir[2])).Move(line[at][0], 0.0172, line[at][2]))
}

func rot(q Vec, a float64) Vec {
	sin, cos := math.Sincos(a)
	return Vec{q[0]*cos + q[2]*sin, q[1], q[2]*cos - q[0]*sin}
}

// linen paints the weave of a shade that girth metres go round, and how brightly the bulb behind it lights each height.
func (l *lamp) linen(mat *Mat, color string, pleats int) {
	c := NewCanvas(1024, 256, RGB(color), 0.9)
	glow := NewCanvas(1024, 256, Vec{}, 1)
	seed := uint64(l.o.Seed)
	c.Each(func(i int, x, y float64) {
		slubs := Noise(x/2.2, y/46, 1024*10/22, 0, seed)*0.5 + Noise(x/50, y/1.6, 0, 0, seed+1)*0.5
		weave := 0.5 + 0.25*math.Sin(x*math.Pi/2) + 0.25*math.Sin(y*math.Pi/1.5+math.Pi*math.Floor(x/2))
		fold := 1.0
		if pleats > 0 {
			fold = 0.82 + 0.18*math.Cos(x/1024*2*math.Pi*float64(pleats))
		}
		c.Color[i] = Scale(c.Color[i], (0.84+0.2*slubs+0.06*weave)*fold)
		c.Height[i] = 1.2*weave + 1.6*slubs
		t := y / 256
		b := math.Exp(-math.Pow((t-0.55)/0.42, 2)) * (0.86 + 0.22*slubs) * fold
		glow.Color[i] = Scale(RGB(color), 0.25+0.75*b)
	})
	mat.Paint(c.Base(), c.Normal(0.35), nil, true)
	mat.Roughness = 0.9
	if l.lit {
		mat.EmissiveTexture = &scenemodel.Texture{Name: "shade_glow", Image: glow.Base(), Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
		mat.Emissive = math3d.Vec3{X: 0.75, Y: 0.47, Z: 0.24}
	}
}

// shade is an open wall of thickness between two radii: r0 at y0 below and r1 at y1 above, bowed in by bow, in the linen's layout.
func shade(r0, y0, r1, y1, bow, wall float64, segs, pleats int, depth float64) *Shell {
	const n = 10
	var p [][2]float64
	for i := range n + 1 {
		t := float64(i) / n
		p = append(p, [2]float64{Mix(r0, r1, t) - bow*4*t*(1-t), Mix(y0, y1, t)})
	}
	for i := n; i >= 0; i-- {
		p = append(p, [2]float64{p[i][0] - wall, p[i][1]})
	}
	p = append(p, p[0])
	s := Lathe(p, segs)
	for i := range s.P {
		row, k := i/(segs+1), i%(segs+1)
		t := float64(row) / n
		if row > n {
			t = float64(2*n+1-row) / n
		}
		if row == 2*n+2 {
			t = 0
		}
		// The image covers the wall once, outside and in.
		s.UV[i] = [2]float64{float64(k) / float64(segs), 1 - t}
		if row > n && row < 2*n+2 {
			s.UV[i][0] = 1 - s.UV[i][0]
		}
		if pleats > 0 {
			r := math.Hypot(s.P[i][0], s.P[i][2])
			f := (r + depth*math.Cos(2*math.Pi*float64(k)/float64(segs)*float64(pleats))) / r
			s.P[i][0], s.P[i][2] = s.P[i][0]*f, s.P[i][2]*f
		}
	}
	// Drop the two rims, where the image turns round: the trims cover them.
	var keep [][3]int
	for _, t := range s.T {
		row := min(t[0], t[1], t[2]) / (segs + 1)
		if row != n && row != 2*n+1 {
			keep = append(keep, t)
		}
	}
	s.T = keep
	return s
}

func (l *lamp) spider(brass *Mat, y, r float64) {
	brass.Add(Torus(0.018, y, 0.0035, 0.0016, 24, 8))
	for k := range 3 {
		sin, cos := math.Sincos(2*math.Pi*float64(k)/3 + 0.4)
		brass.Add(Tube(Spline([]Vec{{0.018 * sin, y, 0.018 * cos}, {r * 0.6 * sin, y - 0.004, r * 0.6 * cos}, {r * sin, y + 0.004, r * cos}}, 8), upward, 6, Round(0.0016)))
	}
}

func (l *lamp) tripod() {
	h, o, m := l.h, l.o, l.m
	wood := m.Mat("leg_oak", o.Color("wood-color", "#a8794a"), 0.5, 0)
	brass := m.Mat("brass", o.Color("metal-color", "#b58a45"), 0.3, 1)
	hub := 0.985 * h
	turn := math.Pi / 3
	var foot Vec
	for k := range 3 {
		sin, cos := math.Sincos(turn + 2*math.Pi*float64(k)/3)
		low := Vec{0.31 * sin, 0, 0.31 * cos}
		high := Vec{0.012 * sin, hub + 0.055, 0.012 * cos}
		// Each leg passes the hub on its own side.
		skew := Scale(Vec{cos, 0, -sin}, 0.021)
		low, high = Add(low, skew), Add(high, skew)
		if k == 1 {
			foot = low
		}
		var path []Vec
		const n = 14
		for i := range n + 1 {
			path = append(path, Lerp(low, high, float64(i)/n))
		}
		leg := Tube(path, Vec{cos, 0, -sin}, 14, func(t float64) (float64, float64) {
			r := 0.0105 + 0.0062*math.Sin(math.Pi*Clamp(t*1.05, 0, 1)) + 0.002*t
			if t == 1 {
				r *= 0.8
			}
			return r * 0.92, r
		})
		wood.Add(leg.Map(func(p Vec) Vec { return Vec{p[0], max(p[1], 0.012), p[2]} }))
		// A brass shoe on the floor.
		brass.Add(Tube([]Vec{Lerp(low, high, 0.004), Lerp(low, high, 0.04), Lerp(low, high, 0.042)}, Vec{cos, 0, -sin}, 16, func(t float64) (float64, float64) {
			return 0.0128, 0.0136
		}).Map(func(p Vec) Vec { return Vec{p[0], max(p[1], 0), p[2]} }))
		// The bolt that clamps the leg to the hub.
		pin := Lerp(low, high, 0.945)
		out := Unit(Vec{sin, 0.1, cos})
		brass.Add(Tube([]Vec{Sub(pin, Scale(out, 0.02)), Add(pin, Scale(out, 0.016))}, upward, 12, Round(0.004)))
		brass.Add(Lathe(Profile([][2]float64{{0, 0}, {0.009, 0}, {0.0095, 0.002}, {0.0095, 0.006}, {0.006, 0.009}, {0, 0.0095}}, 3), 20).Map(func(q Vec) Vec { return Add(Add(pin, Scale(out, 0.0135)), turned(q, out)) }))
		// A stay to the ring between the legs.
		at := Lerp(low, high, 0.36)
		brass.Add(Tube([]Vec{at, {0, at[1] + 0.012, 0}}, upward, 8, Round(0.0032)))
	}
	ring := 0.36*(hub+0.055) + 0.012
	brass.Add(Lathe(Profile([][2]float64{{0, ring - 0.012}, {0.011, ring - 0.012}, {0.013, ring - 0.009}, {0.013, ring + 0.009}, {0.011, ring + 0.012}, {0.004, ring + 0.016}, {0, ring + 0.017}}, 3), 24))
	brass.Add(Lathe(Profile([][2]float64{
		{0, hub - 0.045}, {0.012, hub - 0.045}, {0.0165, hub - 0.04}, {0.0165, hub - 0.04}, {0.0165, hub + 0.03}, {0.0165, hub + 0.03}, {0.026, hub + 0.036}, {0.028, hub + 0.041}, {0.026, hub + 0.046}, {0.012, hub + 0.052}, {0.012, hub + 0.052},
		{0.0075, hub + 0.056}, {0.0075, hub + 0.056}, {0.0075, hub + 0.13}, {0.0075, hub + 0.13}, {0, hub + 0.13},
	}, 3), 28))
	y := hub + 0.17
	l.bulb(Vec{0, y, 0}, upward, 0.03)
	top, low, r0, r1 := y+0.27, y-0.02, 0.23, 0.2
	linen := m.Mat("shade_linen", o.Color("shade-color", "#e6dcc6"), 0.9, 0)
	l.linen(linen, o.Color("shade-color", "#e6dcc6"), 0)
	tilt := o.Rand.Off(0.018)
	lean := func(s *Shell) *Shell { return s.Move(0, -y, 0).RotZ(tilt).Move(0, y, 0) }
	linen.Add(lean(shade(r0, low, r1, top, 0, 0.0016, 64, 0, 0)))
	trim := m.Mat("trim_cloth", "#c9bb9c", 0.9, 0)
	trim.Add(lean(Torus(r0-0.0008, low, 0.003, 0.0045, 64, 8)), lean(Torus(r1-0.0008, top, 0.003, 0.0045, 64, 8)))
	l.spider(brass, y+0.012, r0-0.004-(r0-r1)*0.12)
	l.lead(Vec{0, hub - 0.03, 0}, Vec{foot[0] * 0.4, hub * 0.55, foot[2]*0.4 - 0.012}, Vec{foot[0] * 0.86, hub * 0.12, foot[2]*0.86 - 0.02}, Vec{foot[0] * 0.98, 0.0028, foot[2] - 0.05})
}

// marble paints a white marble with a net of grey veins on a repeating image of side metres.
func marble(mat *Mat, seed uint64) {
	c := NewCanvas(512, 512, RGB("#e4e1db"), 0.2)
	c.Each(func(i int, x, y float64) {
		u, v := x/512, y/512
		wx := Fractal(u*3, v*3, 3, 3, 4, seed)
		wy := Fractal(u*3, v*3, 3, 3, 4, seed+11)
		vein := func(f float64, s uint64) float64 {
			n := Fractal((u+wx*0.5)*f, (v+wy*0.5)*f, 0, 0, 3, seed+s)
			return 1 - Smooth(0, 0.035, math.Abs(n-0.5))
		}
		// The warp repeats, so blending the edges closes the seam.
		c.Color[i] = Scale(c.Color[i], 0.86+0.2*wx)
		c.Over(i, RGB("#6e6c6c"), 0.5*vein(4, 21)*Smooth(0.35, 0.6, wy))
		c.Over(i, RGB("#8d8680"), 0.3*vein(9, 31))
		c.Rough[i] = 0.16 + 0.1*wx
	})
	mat.Paint(c.Base(), nil, c.ORM(0), true)
	mat.Image = false
}

func (l *lamp) arc() {
	h, o, m := l.h, l.o, l.m
	stone := m.Mat("base_marble", "#e4e1db", 0.2, 0)
	marble(stone, uint64(o.Seed))
	block := Box(0.3, 0.075, 0.3, 0.004, 2).Move(0, 0.0405, 0)
	for i, uv := range block.UV {
		block.UV[i] = [2]float64{uv[0] / 0.4, uv[1] / 0.4}
	}
	stone.Add(block)
	felt := m.Mat("felt", "#2a2a2a", 0.95, 0)
	felt.Add(Box(0.28, 0.004, 0.28, 0, 1).Move(0, 0.002, 0))
	steel := m.Mat("chrome", o.Color("metal-color", "#c9ccd0"), 0.14, 1)
	const foot = -0.07
	steel.Add(Lathe(Profile([][2]float64{{0, 0.077}, {0.03, 0.077}, {0.03, 0.077}, {0.031, 0.081}, {0.029, 0.084}, {0.018, 0.086}, {0.018, 0.086}, {0.0165, 0.13}, {0.015, 0.132}, {0, 0.132}}, 3), 32).Move(foot, 0, 0))
	top, reach := 1.98*h, 1.08*h
	arch := Spline([]Vec{{foot, 0.1, 0}, {foot - 0.004, 0.75 * h, 0}, {foot + 0.06*h, 1.35 * h, 0}, {foot + 0.32*h, 1.83 * h, 0}, {foot + 0.68*h, top, 0}, {foot + 0.96*h, 1.93 * h, 0}, {foot + reach, 1.76 * h, 0}}, 90)
	// Two tubes slide into one another.
	cut := 40
	steel.Add(Tube(arch[:cut+1], Vec{0, 0, 1}, 18, Round(0.0125)), Tube(arch[cut-2:], Vec{0, 0, 1}, 18, Round(0.0098)))
	joint := arch[cut]
	steel.Add(Lathe(Profile([][2]float64{{0, -0.014}, {0.0145, -0.014}, {0.0155, -0.012}, {0.0155, 0.01}, {0.0125, 0.0145}, {0, 0.0145}}, 3), 24).Map(func(q Vec) Vec { return Add(joint, turned(q, Sub(arch[cut+1], arch[cut-1]))) }))
	end := arch[len(arch)-1]
	dir := Unit(Add(Unit(Sub(end, arch[len(arch)-3])), Vec{0, -0.9, 0}))
	// The dome hangs from the end by a ball joint.
	steel.Add(Box(0.034, 0.034, 0.034, 0.017, 5).Move(end[0], end[1], end[2]))
	at := Add(end, Scale(dir, 0.012))
	hang := func(s *Shell) *Shell { return s.Map(func(q Vec) Vec { return Add(at, turned(q, Scale(dir, -1))) }) }
	outer := m.Mat("shade_enamel", o.Color("shade-color", "#1e1f22"), 0.32, 0).Coat(0.6, 0.12)
	inner := m.Mat("shade_reflector", "#d8b36a", 0.35, 0.7)
	if l.lit {
		inner.Glow("#ffb765", 0.55)
	}
	wall := [][2]float64{{0.0, 0}, {0.024, 0.0}, {0.026, -0.004}, {0.026, -0.03}, {0.026, -0.03}, {0.07, -0.046}, {0.125, -0.09}, {0.156, -0.155}, {0.162, -0.195}}
	profile := Profile(wall, 5)
	rev := make([][2]float64, 0, len(profile))
	for i := len(profile) - 1; i >= 0; i-- {
		rev = append(rev, profile[i])
	}
	shell := append([][2]float64{}, [2]float64{0, -0.036}, [2]float64{0.026, -0.036})
	for _, p := range profile {
		if p[1] < -0.037 && p[0] > 0.03 {
			shell = append(shell, [2]float64{p[0] - 0.0016, p[1] - 0.0012})
		}
	}
	shell = append(shell, [2]float64{0.1622, -0.1965})
	outer.Add(hang(Lathe(append(shell, rev...), 56)))
	lining := [][2]float64{{0, -0.0365}, {0.0262, -0.0365}}
	for _, p := range profile {
		if p[1] < -0.0385 && p[0] > 0.033 {
			lining = append(lining, [2]float64{p[0] - 0.0022, p[1] - 0.0014})
		}
	}
	back := append([][2]float64{}, lining...)
	for i := len(lining) - 1; i >= 0; i-- {
		back = append(back, [2]float64{max(0, lining[i][0]-0.0004), lining[i][1] - 0.0008})
	}
	// The lining is drawn from below: its lower side is the one that shows.
	for i, j := 0, len(back)-1; i < j; i, j = i+1, j-1 {
		back[i], back[j] = back[j], back[i]
	}
	inner.Add(hang(Lathe(back, 56)))
	steel.Add(hang(Torus(0.1622, -0.196, 0.0018, 0.0024, 56, 8)))
	l.bulb(Add(at, Scale(dir, 0.075)), dir, 0.042)
	l.lead(Vec{foot, 0.11, -0.012}, Vec{foot, 0.083, -0.07}, Vec{foot, 0.081, -0.148}, Vec{foot, 0.03, -0.158}, Vec{foot, 0.0028, -0.175})
}

func (l *lamp) classic() {
	h, o, m := l.h, l.o, l.m
	brass := m.Mat("brass", o.Color("metal-color", "#a97f3e"), 0.32, 1)
	wood := m.Mat("column_mahogany", o.Color("wood-color", "#5b2f1e"), 0.35, 0).Coat(0.4, 0.2)
	brass.Add(Lathe(Profile([][2]float64{
		{0, 0.004}, {0.128, 0.004}, {0.128, 0.004}, {0.128, 0}, {0.139, 0}, {0.139, 0}, {0.142, 0.006}, {0.138, 0.013}, {0.138, 0.013}, {0.128, 0.017}, {0.12, 0.021}, {0.12, 0.021}, {0.112, 0.026}, {0.078, 0.036}, {0.05, 0.052}, {0.036, 0.074}, {0.036, 0.074},
		{0.041, 0.079}, {0.041, 0.086}, {0.034, 0.091}, {0.034, 0.091}, {0.026, 0.1}, {0.022, 0.112}, {0.022, 0.112}, {0, 0.112},
	}, 4), 56))
	at := func(y float64) float64 { return 0.108 + (y-0.108)*h }
	wood.Add(Lathe(Profile([][2]float64{
		{0, 0.108}, {0.02, 0.108}, {0.02, 0.108}, {0.027, at(0.125)}, {0.027, at(0.14)}, {0.019, at(0.156)}, {0.019, at(0.156)}, {0.023, at(0.162)}, {0.019, at(0.168)}, {0.019, at(0.168)}, {0.03, at(0.21)}, {0.033, at(0.25)}, {0.026, at(0.32)}, {0.018, at(0.37)}, {0.018, at(0.37)},
		{0.024, at(0.376)}, {0.024, at(0.386)}, {0.018, at(0.392)}, {0.018, at(0.392)}, {0.0205, at(0.52)}, {0.0195, at(0.75)}, {0.0165, at(0.98)}, {0.0165, at(0.98)}, {0.022, at(0.988)}, {0.022, at(1.0)}, {0.0155, at(1.01)}, {0.0155, at(1.01)}, {0.02, at(1.04)}, {0.013, at(1.075)}, {0.013, at(1.075)}, {0, at(1.075)},
	}, 5), 32))
	y := at(1.07)
	brass.Add(Lathe(Profile([][2]float64{{0, y}, {0.016, y}, {0.019, y + 0.004}, {0.016, y + 0.009}, {0.0085, y + 0.013}, {0.0085, y + 0.013}, {0.0085, y + 0.13}, {0.0085, y + 0.13}, {0, y + 0.13}}, 3), 28))
	b := y + 0.16
	l.bulb(Vec{0, b, 0}, upward, 0.03)
	// A pull chain of beads from the socket.
	for k := range 16 {
		sway := 0.004 * math.Sin(float64(k)*0.35)
		brass.Add(Box(0.0042, 0.0042, 0.0042, 0.0021, 2).Move(0.019+sway, b-0.03-0.0052*float64(k), 0.004))
	}
	brass.Add(Lathe(Profile([][2]float64{{0, 0}, {0.003, 0.001}, {0.0052, 0.008}, {0.004, 0.017}, {0.0016, 0.022}, {0, 0.022}}, 3), 12).Move(0.019, b-0.03-0.0052*16-0.02, 0.004))
	silk := m.Mat("shade_silk", o.Color("shade-color", "#d9b98c"), 0.8, 0)
	const pleats = 48
	l.linen(silk, o.Color("shade-color", "#d9b98c"), pleats)
	low, top := b-0.045, b+0.2
	r0, r1 := 0.225, 0.105
	silk.Add(shade(r0, low, r1, top, 0.026, 0.0014, pleats*4, pleats, 0.0034))
	trim := m.Mat("trim_velvet", "#7c4a2a", 0.85, 0)
	trim.Add(Torus(r0-0.0005, low, 0.0058, 0.0062, 72, 8), Torus(r1-0.0005, top, 0.0055, 0.0055, 48, 8))
	// A fringe of short tassels under the lower trim.
	for k := range 96 {
		sin, cos := math.Sincos(2 * math.Pi * float64(k) / 96)
		drop := 0.03 + o.Rand.Off(0.003)
		trim.Add(Tube([]Vec{{r0 * sin, low, r0 * cos}, {(r0 + o.Rand.Off(0.002)) * sin, low - drop*0.4, r0 * cos}, {r0 * sin, low - drop, r0 * cos}}, Vec{cos, 0, -sin}, 5, func(t float64) (float64, float64) {
			w := 0.0021 + 0.0022*t
			return w, w * 0.8
		}))
	}
	l.spider(brass, b+0.012, r0-0.04)
	// The harp carries the shade from a finial.
	for _, s := range []float64{-1, 1} {
		brass.Add(Tube(Spline([]Vec{{s * 0.016, b - 0.01, 0}, {s * 0.045, b + 0.03, 0}, {s * 0.05, b + 0.09, 0}, {s * 0.034, b + 0.155, 0}, {0, b + 0.19, 0}}, 18), Vec{0, 0, 1}, 8, Round(0.0021)))
	}
	for k := range 3 {
		sin, cos := math.Sincos(2*math.Pi*float64(k)/3 + 0.9)
		brass.Add(Tube([]Vec{{0, b + 0.19, 0}, {r1 * sin * 0.97, top - 0.001, r1 * cos * 0.97}}, upward, 6, Round(0.0016)))
	}
	f := b + 0.188
	brass.Add(Lathe(Profile([][2]float64{{0, f}, {0.008, f}, {0.0085, f + 0.003}, {0.004, f + 0.007}, {0.0042, f + 0.011}, {0.0095, f + 0.02}, {0.0075, f + 0.031}, {0.002, f + 0.038}, {0, f + 0.0385}}, 3), 20))
	l.lead(Vec{0, 0.02, -0.12}, Vec{0, 0.006, -0.142}, Vec{0.004, 0.0028, -0.17})
}

func (l *lamp) pharmacy() {
	h, o, m := l.h, l.o, l.m
	brass := m.Mat("brass", o.Color("metal-color", "#a98a55"), 0.26, 1)
	brass.Add(Lathe(Profile([][2]float64{{0, 0.003}, {0.108, 0.003}, {0.108, 0.003}, {0.108, 0}, {0.1135, 0}, {0.115, 0.004}, {0.115, 0.012}, {0.112, 0.0165}, {0.104, 0.019}, {0.05, 0.0225}, {0.03, 0.025}, {0.03, 0.025}, {0.022, 0.034}, {0.015, 0.05}, {0.0135, 0.058}, {0.0135, 0.058}, {0, 0.058}}, 4), 56))
	top := 1.02 * h
	brass.Add(Tube([]Vec{{0, 0.05, 0}, {0, top * 0.62, 0}}, Vec{0, 0, 1}, 20, Round(0.0088)))
	brass.Add(Tube([]Vec{{0, top * 0.6, 0}, {0, top, 0}}, Vec{0, 0, 1}, 20, Round(0.0066)))
	clamp := top * 0.62
	brass.Add(Lathe(Profile([][2]float64{{0, clamp - 0.02}, {0.0105, clamp - 0.02}, {0.0115, clamp - 0.018}, {0.0115, clamp + 0.012}, {0.008, clamp + 0.017}, {0, clamp + 0.017}}, 3), 24))
	screw := func(p, dir Vec) {
		brass.Add(Tube([]Vec{p, Add(p, Scale(dir, 0.02))}, upward, 10, Round(0.0026)))
		brass.Add(Lathe(Profile([][2]float64{{0, 0}, {0.0085, 0}, {0.0095, 0.0016}, {0.0095, 0.0055}, {0.0085, 0.007}, {0, 0.007}}, 2), 18).Map(func(q Vec) Vec {
			// A knurled edge.
			r := math.Hypot(q[0], q[2])
			if r > 0.008 {
				k := 1 + 0.035*math.Cos(18*math.Atan2(q[0], q[2]))
				q[0], q[2] = q[0]*k, q[2]*k
			}
			return Add(Add(p, Scale(dir, 0.018)), turned(q, dir))
		}))
	}
	screw(Vec{0, clamp - 0.003, 0.009}, Vec{0, 0, 1})
	// The arm turns in a knuckle at the top and slides through it.
	pivot := Vec{0, top + 0.012, 0}
	brass.Add(Box(0.03, 0.03, 0.03, 0.015, 5).Move(pivot[0], pivot[1], pivot[2]))
	rise := 0.26 + o.Rand.Off(0.08)
	dir := Unit(Vec{math.Cos(rise), math.Sin(rise), 0})
	brass.Add(Tube([]Vec{Sub(pivot, Scale(dir, 0.16)), Add(pivot, Scale(dir, 0.36*h))}, Vec{0, 0, 1}, 16, Round(0.0052)))
	brass.Add(Lathe(Profile([][2]float64{{0, -0.008}, {0.0062, -0.0075}, {0.0085, 0}, {0.0062, 0.0075}, {0, 0.008}}, 3), 16).Map(func(q Vec) Vec { return Add(Sub(pivot, Scale(dir, 0.16)), turned(q, dir)) }))
	screw(Add(pivot, Vec{0, 0, 0.012}), Vec{0, 0, 1})
	end := Add(pivot, Scale(dir, 0.36*h))
	brass.Add(Box(0.022, 0.022, 0.022, 0.011, 4).Move(end[0], end[1], end[2]))
	face := Unit(Vec{0.34, -1, 0.08})
	place := func(s *Shell) *Shell { return s.Map(func(q Vec) Vec { return Add(end, turned(q, Scale(face, -1))) }) }
	outside := [][2]float64{{0.0165, 0.004}, {0.018, 0.0}, {0.018, -0.045}, {0.018, -0.045}, {0.024, -0.054}, {0.052, -0.09}, {0.078, -0.128}, {0.0835, -0.142}, {0.0835, -0.142}, {0.0835, -0.152}}
	var p [][2]float64
	for _, q := range Profile(outside, 4) {
		p = append(p, q)
	}
	closed := [][2]float64{{0, -0.04}, {0.0165, -0.04}}
	for _, q := range p {
		if q[1] < -0.041 {
			closed = append(closed, [2]float64{q[0] - 0.0012, q[1] - 0.0006})
		}
	}
	for i := len(p) - 1; i >= 0; i-- {
		closed = append(closed, p[i])
	}
	closed = append(closed, [2]float64{0.012, 0.0085}, [2]float64{0, 0.0095})
	brass.Add(place(Lathe(closed, 48)))
	white := m.Mat("shade_reflector", "#efe9dc", 0.5, 0)
	if l.lit {
		white.Glow("#ffd9a0", 0.9)
	}
	var lining [][2]float64
	for _, q := range closed {
		if q[1] < -0.0415 && len(lining) < 200 {
			if len(lining) > 0 && q[0] < lining[len(lining)-1][0] {
				break
			}
			lining = append(lining, [2]float64{q[0] - 0.0006, q[1] - 0.0004})
		}
	}
	under := append([][2]float64{{0, -0.0412}}, lining...)
	n := len(under)
	for i := n - 1; i >= 0; i-- {
		under = append(under, [2]float64{max(0, under[i][0]-0.0003), under[i][1] - 0.0006})
	}
	for i, j := 0, len(under)-1; i < j; i, j = i+1, j-1 {
		under[i], under[j] = under[j], under[i]
	}
	white.Add(place(Lathe(under, 48)))
	l.bulb(Add(end, Scale(face, 0.062)), face, 0.024)
	l.lead(Vec{-0.09, 0.012, -0.05}, Vec{-0.112, 0.006, -0.065}, Vec{-0.135, 0.0028, -0.08})
}
