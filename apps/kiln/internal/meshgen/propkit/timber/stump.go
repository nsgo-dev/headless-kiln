package timber

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// StumpStyles are the styles of Stump.
var StumpStyles = []string{"cut", "mossy", "chopping", "broken"}

// Stump builds a tree stump that stands on y = 0 with its roots running into the ground.
func Stump(o *Options) (*Model, error) {
	m := &Model{}
	r := o.Rand
	fresh := map[string]float64{"cut": 1, "mossy": 0.05, "chopping": 0.55, "broken": 0.35}[o.Style]
	k := newKit(m, o, fresh, o.Style == "cut" || o.Style == "chopping")
	h := o.Or("height", map[string]float64{"cut": 0.38, "mossy": 0.34, "chopping": 0.45, "broken": 0.72}[o.Style])
	rad := o.Or("radius", map[string]float64{"cut": 0.23, "mossy": 0.25, "chopping": 0.21, "broken": 0.2}[o.Style])

	// The roots: which way each runs, how broad it leaves the trunk and how far it goes.
	type root struct{ a, broad, reach float64 }
	var roots []root
	n := 5 + r.N(2)
	turn := r.In(0, 6)
	for i := range n {
		roots = append(roots, root{turn + 2*math.Pi*(float64(i)+r.Off(0.22))/float64(n), r.In(0.2, 0.32), r.In(0.7, 1.25)})
	}
	if o.Style == "chopping" {
		// Sawn from further up the trunk and stood on its end.
		roots = nil
	}
	flare := func(y, a float64) float64 {
		k := 0.1 * math.Exp(-y/0.07)
		for _, e := range roots {
			d := math.Remainder(a-e.a, 2*math.Pi) / e.broad
			k += 0.62 * e.reach * math.Exp(-d*d) * math.Exp(-math.Pow(y/(0.42*rad+0.02), 0.9))
		}
		return k
	}
	wood := oval(rad, 0.1, k.seed)
	var path []Vec
	const levels = 22
	lean := r.Off(0.02)
	for i := range levels + 1 {
		t := math.Pow(float64(i)/levels, 1.5)
		path = append(path, Vec{lean * t, h * t, 0})
	}
	t := trunk{path: path, bark: 0.017, segs: 84, r: func(f, a float64) float64 {
		y := path[int(math.Round(f*levels))][1]
		return wood(f, a) * (1 + flare(y, a))
	}}
	side, over := Frames(path, Vec{0, 1, 0})
	ground := func(p Vec) Vec { return Vec{p[0], max(p[1], 0), p[2]} }
	k.shape = ground

	switch o.Style {
	case "cut":
		// Felled from two sides: the notch lies lower than the back cut, and the hinge between them tore.
		way := r.In(0, 2*math.Pi)
		sin, cos := math.Sincos(way)
		hinge := 0.28 * rad
		k.shape = func(p Vec) Vec {
			top := Smooth(h-0.12, h-0.045, p[1])
			d := p[0]*cos + p[2]*sin
			drop := 0.03*Smooth(hinge-0.004, hinge+0.006, d) - 0.05*d*(1-Smooth(hinge-0.004, hinge+0.006, d))*0.25
			p[1] -= top * drop
			return ground(p)
		}
		k.clad(t, true)
		k.needRiven()
		for range 34 {
			across := r.Off(0.86) * math.Sqrt(max(0, rad*rad-hinge*hinge))
			d := hinge + r.In(-0.012, 0.006)
			at := Vec{d*cos - across*sin, h - 0.036, d*sin + across*cos}
			l := r.In(0.02, 0.062) * (0.4 + 0.8*r.F())
			w := r.In(0.007, 0.016)
			tip := Add(at, Vec{r.Off(0.006), 0.02 + l, r.Off(0.006)})
			shape := k.shape
			k.shape = nil
			k.rive(Tube([]Vec{at, Lerp(at, tip, 0.5), tip}, Vec{-sin, 0, cos}, 5, func(t float64) (float64, float64) {
				q := 1 - 0.92*math.Pow(t, 1.6)
				return w * q, w * 0.4 * q
			}))
			k.shape = shape
		}
	case "mossy":
		seed := k.seed
		rot := Vec{r.Off(0.3) * rad, 0, r.Off(0.3) * rad}
		k.shape = func(p Vec) Vec {
			top := Smooth(h-0.1, h-0.01, p[1])
			d := math.Hypot(p[0]-rot[0], p[2]-rot[2]) / rad
			// The middle has rotted out and the edge has weathered down here and there.
			p[1] -= top * (0.055*(1-Smooth(0.1, 0.55, d+0.3*(Fractal(p[0]*14+30, p[2]*14+30, 0, 0, 3, seed)-0.5))) + 0.075*Smooth(0.45, 0.75, Fractal(p[0]*6+60, p[2]*6+60, 0, 0, 3, seed+1))*Smooth(0.35, 0.9, d))
			return ground(p)
		}
		k.clad(t, true)
		green := MossMat(m, o.Color("moss-color", "#5f7530"), seed)
		patches := r.In(0, 40)
		cap := Grid(40, 40, func(u, v float64) Vec {
			// A square laid over the round top.
			x, z := 2*u-1, 2*v-1
			f := max(math.Abs(x), math.Abs(z))
			if l := math.Hypot(x, z); l > 0 {
				x, z = x/l*f, z/l*f
			}
			a := math.Atan2(z, x)
			reach := wood(1, a) + t.bark*0.9
			grow := Fractal(x*2.6+patches, z*2.6+patches, 0, 0, 4, seed+7) - 0.46 + 0.1*f
			y := h - 0.01 + Smooth(-0.02, 0.12, grow)*(0.02+0.02*Fractal(x*9+5, z*9+5, 0, 0, 2, seed+8))
			y -= 0.05 * math.Pow(f, 10)
			return Vec{lean + x*reach, y, z * reach}
		})
		for i, uv := range cap.UV {
			cap.UV[i] = [2]float64{uv[0] * 2 * rad / 0.16, uv[1] * 2 * rad / 0.16}
		}
		green.Add(k.shaped(cap))
		for j := range 3 {
			k.moss(green, t, r.In(0.1, 0.3), r.In(0.75, 0.97), turn+2*math.Pi*float64(j)/3+r.Off(0.5), r.In(0.9, 1.5))
		}
		mat := m.Mat("bracket_fungus", "#c08a52", 0.75, 0)
		pale := m.Mat("fungus_rim", "#ead9b8", 0.7, 0)
		a := r.In(0, 6)
		for j := range 5 {
			y := h * (0.3 + 0.12*float64(j))
			b := a + r.Off(0.35)
			i := 0
			for path[i][1] < y {
				i++
			}
			sin, cos := math.Sincos(b)
			out := Add(Scale(side[i], cos), Scale(over[i], sin))
			Bracket(mat, pale, Add(path[i], Scale(out, t.r(float64(i)/levels, b)+0.004)), out, r.In(0.035, 0.07))
		}
	case "chopping":
		k.scar()
		k.clad(t, true)
		// Chips lie about it.
		k.needRiven()
		k.shape = nil
		for range 16 {
			a, d := r.In(0, 2*math.Pi), rad*r.In(1.25, 2.1)
			l, w, thin := r.In(0.025, 0.07), r.In(0.012, 0.028), r.In(0.003, 0.007)
			chip := Slab(5, 3, func(u, v float64) Vec {
				return Vec{(u - 0.5) * l * (1 - 0.3*math.Abs(v-0.5)), thin*(0.35+math.Sin(math.Pi*u))*0.8 + 0.0006, (v - 0.5) * w * (0.6 + 0.8*u)}
			}, func(u, v float64) Vec {
				return Vec{(u - 0.5) * l * (1 - 0.3*math.Abs(v-0.5)), 0.0006 * math.Sin(math.Pi*u), (v - 0.5) * w * (0.6 + 0.8*u)}
			})
			for i, uv := range chip.UV {
				chip.UV[i] = [2]float64{uv[0] * l / 0.3, uv[1] * w / 0.15}
			}
			k.riven.Add(chip.RotY(r.In(0, 6)).Move(math.Sin(a)*d, 0, math.Cos(a)*d))
		}
	default:
		seed := k.seed
		k.shape = func(p Vec) Vec {
			top := Smooth(h-0.22, h-0.02, p[1])
			d := math.Hypot(p[0]-lean, p[2]) / rad
			p[1] -= top * (0.16*(1-Smooth(0.2, 0.8, d)) + 0.2*Smooth(0.35, 0.8, Fractal(p[0]*7+30, p[2]*7+30, 0, 0, 2, seed+1)))
			return ground(p)
		}
		k.snapped(t, 80, 0.3)
	}
	if o.Style == "chopping" {
		return m, nil
	}
	// Beyond the flare each root dips in and out of the ground.
	k.shape = func(p Vec) Vec {
		// Under the trunk a root lies a little higher than the trunk's own foot, so that the two do not share the ground.
		foot := t.r(0, math.Atan2(Dot(p, over[0]), Dot(p, side[0])))
		return Vec{p[0], max(p[1], 0.006*(1-Smooth(1, 1.06, math.Hypot(p[0], p[2])/foot))), p[2]}
	}
	for _, e := range roots {
		l := rad * (0.35 + 0.55*e.reach)
		sin, cos := math.Sincos(e.a)
		out := Add(Scale(side[0], cos), Scale(over[0], sin))
		across := Cross(Vec{0, 1, 0}, out)
		bend := r.Off(0.3) * l
		start := rad * (1 + 0.1*e.reach)
		thick := rad * 0.3 * (0.75 + 0.35*e.reach)
		var line []Vec
		for i := range 11 {
			t := float64(i) / 10
			p := Add(Scale(out, start+l*t), Scale(across, bend*t*t))
			p[1] = thick*0.2*(1-t) - thick*0.75*t*t
			line = append(line, p)
		}
		k.clad(trunk{path: line, bark: 0.008, segs: 18, r: func(t, a float64) float64 {
			return thick * (1 - 0.45*t) * (1 + 0.12*math.Sin(3*t*7+e.a)) * (1 + 0.1*math.Sin(2*a))
		}}, false)
	}
	return m, nil
}

// scar cuts axe marks into the end grain's image.
func (k *kit) scar() {
	c := Rings(512, k.kind, k.fresh, true, k.seed)
	r := k.o.Rand
	for range 26 {
		x, y := 256+r.Off(130), 256+r.Off(130)
		a, l := r.Off(0.5)+math.Pi/2*float64(r.N(4)/3), r.In(24, 62)
		sin, cos := math.Sincos(a)
		w := r.In(0.8, 2.6)
		c.Stroke(x-cos*l, y-sin*l, x+cos*l, y+sin*l, w, w*0.5, RGB("#3a2616"), 0.75)
		c.Stroke(x-cos*l+sin*w*1.8, y-sin*l-cos*w*1.8, x+cos*l+sin*w*1.8, y+sin*l-cos*w*1.8, w*0.8, w*0.4, RGB("#d9b684"), 0.45)
		c.Within(x-l-4, y-l-4, x+l+4, y+l+4, func(i int, px, py float64) {
			u, v := (px-x)*cos+(py-y)*sin, -(px-x)*sin+(py-y)*cos
			if math.Abs(u) < l && math.Abs(v) < 2*w {
				c.Height[i] -= 7 * (1 - math.Abs(v)/(2*w))
			}
		})
	}
	k.face.Paint(c.Base(), c.Normal(0.45), nil, false)
}
