package timber

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// LogStyles are the styles of Log.
var LogStyles = []string{"sawn", "fallen", "bench", "split", "pile"}

const barkRepeat = 0.45 // metres of bark in one repeat of its image

// kit holds the materials of a piece of timber.
type kit struct {
	m                 *Model
	o                 *Options
	kind              string
	bark, face, riven *Mat
	img               *Canvas
	seed              uint64
	fresh             float64
	// shape moves what is drawn, for a stump whose top is not level or whose roots end at the ground.
	shape func(Vec) Vec
}

func (k *kit) shaped(s *Shell) *Shell {
	if k.shape != nil {
		s.Map(k.shape)
	}
	return s
}

func newKit(m *Model, o *Options, fresh float64, saw bool) *kit {
	k := &kit{m: m, o: o, kind: o.Pick("wood"), seed: uint64(o.Seed), fresh: fresh}
	k.bark, k.img = BarkMat(m, k.kind+"_bark", k.kind, k.seed)
	rings := Rings(512, k.kind, fresh, saw, k.seed)
	k.face = m.Mat("end_grain_wood", "#ffffff", 0.85, 0).Paint(rings.Base(), rings.Normal(0.45), nil, false)
	k.face.Roughness = 0.85
	return k
}

// trunk is a length of tree along X, or any path, as rings of points.
type trunk struct {
	path []Vec
	r    func(t, a float64) float64 // radius of the wood under the bark
	bark float64                    // thickness of the bark
	segs int
}

// repeats is how often the bark goes round a trunk of radius r.
func repeats(r float64) float64 { return math.Max(1, math.Round(2*math.Pi*r/barkRepeat)) }

// clad draws the trunk's bark, its relief that of the bark's image, and cuts both ends flat with a ring of bark about the wood.
func (k *kit) clad(t trunk, ends bool) {
	n := len(t.path)
	side, over := Frames(t.path, Vec{0, 1, 0})
	mid := t.r(0.5, 0)
	turns := repeats(mid)
	scale := turns / (2 * math.Pi * mid)
	s := &Shell{}
	at := func(i int, a, out float64) Vec {
		sin, cos := math.Sincos(a)
		return Add(t.path[i], Add(Scale(side[i], out*cos), Scale(over[i], out*sin)))
	}
	v := 0.0
	for i := range n {
		if i > 0 {
			v += Len(Sub(t.path[i], t.path[i-1])) * scale
		}
		for j := range t.segs + 1 {
			a := 2 * math.Pi * float64(j%t.segs) / float64(t.segs)
			u := turns * float64(j) / float64(t.segs)
			r := t.r(float64(i)/float64(n-1), a) + t.bark*(0.55+0.6*relief(k.img, u, -v))
			s.P = append(s.P, at(i, a, r))
			s.UV = append(s.UV, [2]float64{u, -v})
		}
	}
	w := t.segs + 1
	quad := func(a, b, c, d int) { s.T = append(s.T, [3]int{a, b, c}, [3]int{a, c, d}) }
	for i := range n - 1 {
		for j := range t.segs {
			a := i*w + j
			quad(a, a+1, a+w+1, a+w)
		}
	}
	if !ends {
		k.bark.Add(k.shaped(s))
		return
	}
	// The bark's own thickness at the cut, and the wood inside it.
	for _, e := range []int{0, n - 1} {
		first := len(s.P)
		for j := range w {
			a := 2 * math.Pi * float64(j%t.segs) / float64(t.segs)
			p := s.P[e*w+j]
			q := at(e, a, t.r(float64(e)/float64(n-1), a))
			uv := s.UV[e*w+j]
			d := t.bark * scale
			if e == 0 {
				d = -d
			}
			s.P = append(s.P, p, q)
			s.UV = append(s.UV, uv, [2]float64{uv[0], uv[1] - d})
		}
		for j := range t.segs {
			a := first + 2*j
			if e == 0 {
				quad(a, a+1, a+3, a+2)
			} else {
				quad(a, a+2, a+3, a+1)
			}
		}
		out := 1.0
		if e == 0 {
			out = -1
		}
		k.disc(t.path[e], side[e], over[e], out, t.segs, func(a float64) float64 { return t.r(float64(e)/float64(n-1), a) })
	}
	k.bark.Add(k.shaped(s))
}

// disc draws the cut face of a trunk about c, facing out times side x over: slightly uneven, as a saw leaves it.
func (k *kit) disc(c, side, over Vec, out float64, segs int, r func(a float64) float64) {
	s := &Shell{}
	n := Scale(Unit(Cross(side, over)), out)
	const rows = 5
	turn := k.o.Rand.In(0, 2*math.Pi)
	for i := range rows + 1 {
		f := float64(i) / rows
		for j := range segs {
			a := 2 * math.Pi * float64(j) / float64(segs)
			sin, cos := math.Sincos(a)
			d := r(a) * f
			h := 0.0
			if i < rows {
				h = 0.0022 * (Noise(cos*f*3+9, sin*f*3+9, 0, 0, k.seed+uint64(turn*100)) - 0.4)
			}
			s.P = append(s.P, Add(Add(c, Scale(n, h)), Add(Scale(side, d*cos), Scale(over, d*sin))))
			su, cu := math.Sincos(a*out + turn)
			s.UV = append(s.UV, [2]float64{0.5 + 0.495*f*cu, 0.5 - 0.495*f*su})
		}
	}
	for i := range rows {
		for j := range segs {
			a, b := i*segs+j, i*segs+(j+1)%segs
			q := [4]int{a, a + segs, b + segs, b}
			if out < 0 {
				q = [4]int{a, b, b + segs, a + segs}
			}
			s.T = append(s.T, [3]int{q[0], q[1], q[2]}, [3]int{q[0], q[2], q[3]})
		}
	}
	k.face.Add(k.shaped(s))
}

// stub is a branch sawn or snapped off close to the trunk, with the collar it grew from.
func (k *kit) stub(root, dir Vec, r, length float64) {
	path := []Vec{Sub(root, Scale(dir, r*0.6)), Add(root, Scale(dir, r*0.15)), Add(root, Scale(dir, r*0.7)), Add(root, Scale(dir, (length+r)*0.6)), Add(root, Scale(dir, length+r))}
	k.clad(trunk{path: path, bark: 0.006, segs: 14, r: func(t, a float64) float64 {
		return r * (1 + 0.75*math.Pow(1-Smooth(0, 0.6, t), 2)) * (1 + 0.05*math.Sin(2*a+r*400))
	}}, true)
}

// moss lays a cushion over the top of a trunk along a stretch of it from t0 to t1, a wide in radians.
func (k *kit) moss(mat *Mat, t trunk, t0, t1, middle, wide float64) {
	n := len(t.path)
	side, over := Frames(t.path, Vec{0, 1, 0})
	r := k.o.Rand
	shift := r.In(0, 50)
	const nu, nv = 34, 16
	length := (t1 - t0) * Len(Sub(t.path[n-1], t.path[0]))
	mean := t.r(0.5, 0)
	s := Grid(nu, nv, func(u, v float64) Vec {
		f := Mix(t0, t1, u) * float64(n-1)
		i := min(int(f), n-2)
		p := Lerp(t.path[i], t.path[i+1], f-float64(i))
		a := middle + (0.5-v)*wide
		// The cushion ends in lobes, under the bark's surface, so that no edge shows.
		edge := 1 - math.Hypot(2*u-1, 2*v-1)
		grow := 1.2*edge - 0.75*(Fractal(u*length/0.11+shift, v*wide*mean/0.11, 0, 0, 3, k.seed+31)-0.3)
		lump := Fractal(u*length/0.045+shift, v*wide*mean/0.045+7, 0, 0, 2, k.seed+33)
		h := t.bark*0.35 + Smooth(-0.06, 0.4, grow)*(0.012+0.016*lump)
		if grow < 0 {
			h -= t.bark*0.8 + 0.004
		}
		sin, cos := math.Sincos(a)
		out := t.r(f/float64(n-1), a) + h
		return Add(p, Add(Scale(side[i], out*cos), Scale(over[i], out*sin)))
	})
	for i, uv := range s.UV {
		s.UV[i] = [2]float64{uv[0] * length / 0.16, uv[1] * wide * mean / 0.16}
	}
	orient(s, t.path[int((t0+t1)/2*float64(n-1))])
	mat.Add(k.shaped(s))
}

// line is a nearly straight path along X from -l/2 to l/2 at height y, bent by up to bend.
func line(l, y, bend float64, n int, r *Rand) []Vec {
	b, c := r.Off(bend), r.Off(bend*0.6)
	path := make([]Vec, n+1)
	for i := range path {
		t := float64(i) / float64(n)
		w := math.Sin(math.Pi*t) + 0.35*math.Sin(2*math.Pi*t+b*40)
		path[i] = Vec{(t - 0.5) * l, y + math.Abs(c)*w*0.4, b * w}
	}
	return path
}

// oval is the radius of a trunk of radius r that is out of round, tapers by taper and swells here and there.
func oval(r, taper float64, seed uint64) func(t, a float64) float64 {
	turn := float64(seed%97) * 0.37
	return func(t, a float64) float64 {
		sin, cos := math.Sincos(a)
		lump := Noise(cos*1.4+t*5+20, sin*1.4+t*3+20, 0, 0, seed+41) - 0.5
		return r * (1 - taper*(t-0.5)) * (1 + 0.035*math.Cos(2*a+turn) + 0.018*math.Cos(3*a+2*turn) + 0.06*lump)
	}
}

// Log builds logs that lie along X on y = 0.
func Log(o *Options) (*Model, error) {
	m := &Model{}
	r := o.Rand
	switch o.Style {
	case "fallen":
		fallen(m, o)
	case "bench":
		bench(m, o)
	case "split":
		k := newKit(m, o, 1, true)
		l := o.Or("length", 0.36)
		k.wedge(l, o.Or("radius", 0.09), math.Pi*0.5+r.Off(0.12), func(p Vec) Vec { return p })
	case "pile":
		pile(m, o)
	default:
		k := newKit(m, o, 0.9, true)
		l, rad := o.Or("length", 1.1), o.Or("radius", 0.17)
		t := trunk{path: line(l, 0, l*0.012, max(8, int(l/0.03)), r), r: oval(rad, 0.08, k.seed), bark: 0.013, segs: 60}
		k.clad(t, true)
		for range 1 + r.N(2) {
			k.branch(t, r.In(0.2, 0.8), r.In(0.5, 2.4), rad*r.In(0.16, 0.24), rad*0.12)
		}
	}
	m.Rest()
	return m, nil
}

// branch puts a stub on a trunk at t along it and angle a round it.
func (k *kit) branch(t trunk, at, a, r, length float64) {
	i := int(at * float64(len(t.path)-1))
	side, over := Frames(t.path, Vec{0, 1, 0})
	sin, cos := math.Sincos(a)
	out := Add(Scale(side[i], cos), Scale(over[i], sin))
	along := Unit(Sub(t.path[i+1], t.path[i]))
	k.stub(Add(t.path[i], Scale(out, t.r(at, a))), Unit(Add(out, Scale(along, 0.45))), r, length)
}

func fallen(m *Model, o *Options) {
	r := o.Rand
	k := newKit(m, o, 0.25, true)
	l, rad := o.Or("length", 2.2), o.Or("radius", 0.19)
	t := trunk{path: line(l, 0, l*0.02, max(12, int(l/0.035)), r), r: oval(rad, 0.22, k.seed), bark: 0.017, segs: 60}
	k.snapped(t, 46, 0.16)
	for i := range 3 {
		k.branch(t, 0.18+0.3*float64(i)+r.Off(0.08), r.In(0.3, 2.8), rad*r.In(0.17, 0.3), rad*r.In(0.3, 1.1))
	}
	green := MossMat(m, o.Color("moss-color", "#5f7530"), k.seed)
	k.moss(green, t, r.In(0.04, 0.12), r.In(0.42, 0.56), math.Pi/2+r.Off(0.3), 2.1)
	k.moss(green, t, r.In(0.62, 0.68), r.In(0.8, 0.9), math.Pi/2+r.Off(0.4), 1.5)
	k.fungi(t, r.In(0.55, 0.63), 5)
}

// snapped clads a trunk whose far end broke: a crown of splinters about a hollow.
func (k *kit) snapped(t trunk, count int, long float64) {
	n := len(t.path)
	k.clad(t, true)
	end := t.path[n-1]
	side, over := Frames(t.path, Vec{0, 1, 0})
	along := Unit(Sub(t.path[n-1], t.path[n-2]))
	k.needRiven()
	r := k.o.Rand
	for range count {
		a, f := r.In(0, 2*math.Pi), math.Sqrt(r.F())*0.92
		sin, cos := math.Sincos(a)
		d := t.r(1, a) * f
		at := Add(end, Add(Scale(side[n-1], d*cos), Scale(over[n-1], d*sin)))
		// Splinters are long on the side that tore last.
		length := long * (0.2 + 0.8*math.Pow(r.F(), 2)) * (0.55 + 0.7*Smooth(-0.6, 1, sin))
		w := long * r.In(0.08, 0.19)
		lean := Vec{r.Off(0.1), r.Off(0.1), r.Off(0.1)}
		tip := Add(at, Scale(Unit(Add(along, lean)), length))
		s := Tube([]Vec{Sub(at, Scale(along, 0.02)), Lerp(at, tip, 0.45), tip}, Add(Scale(side[n-1], -sin), Scale(over[n-1], cos)), 5, func(t float64) (float64, float64) {
			q := 1 - 0.93*math.Pow(t, 1.4)
			return w * q, w * 0.45 * q
		})
		k.rive(s)
	}
}

func (k *kit) needRiven() {
	if k.riven != nil {
		return
	}
	c := SplitWood(512, k.kind, k.seed)
	if k.fresh < 0.6 {
		for i := range c.Color {
			c.Color[i] = Lerp(c.Color[i], RGB("#7d7264"), 0.6*(1-k.fresh))
		}
	}
	k.riven = k.m.Mat("split_wood", "#ffffff", 0.9, 0).Paint(c.Base(), c.Normal(0.5), nil, true)
	k.riven.Roughness = 0.9
}

// rive draws a tube in split wood, its fibres along the tube.
func (k *kit) rive(s *Shell) {
	for i, uv := range s.UV {
		s.UV[i] = [2]float64{-uv[1] / 0.3, uv[0] / 0.15}
	}
	k.riven.Add(k.shaped(s))
}

// fungi grows n shelves of bracket fungus out of the side of a trunk about t along it.
func (k *kit) fungi(t trunk, at float64, n int) {
	mat := k.m.Mat("bracket_fungus", "#c9a878", 0.75, 0)
	pale := k.m.Mat("fungus_rim", "#e9dcc0", 0.7, 0)
	r := k.o.Rand
	side, over := Frames(t.path, Vec{0, 1, 0})
	for j := range n {
		f := Clamp(at+0.045*(float64(j)-float64(n)/2)+r.Off(0.012), 0.02, 0.98)
		i := int(f * float64(len(t.path)-1))
		a := 0.5 + r.Off(0.35)
		sin, cos := math.Sincos(a)
		out := Add(Scale(side[i], cos), Scale(over[i], sin))
		root := Add(t.path[i], Scale(out, t.r(f, a)+t.bark*0.4))
		Bracket(mat, pale, root, Vec{out[0], 0, out[2]}, r.In(0.028, 0.055))
	}
}

// Bracket is a shelf of fungus of radius w that grows out of a trunk at root towards out.
func Bracket(mat, rim *Mat, root, out Vec, w float64) {
	out = Unit(out)
	across := Cross(Vec{0, 1, 0}, out)
	shape := func(high bool, grow float64) func(u, v float64) Vec {
		return func(u, v float64) Vec {
			a := (u - 0.5) * math.Pi * 1.06
			sin, cos := math.Sincos(a)
			d := v * w * (1 + 0.05*math.Sin(a*7)) * grow
			y := -0.16 * w * v * v
			if high {
				y = w * (0.34*(1-v*v) + 0.05*math.Sin(v*19)*v)
			}
			return Add(root, Add(Add(Scale(across, d*sin), Scale(out, d*cos-0.1*w)), Vec{0, y, 0}))
		}
	}
	mat.Add(Slab(16, 7, flip(shape(true, 1)), flip(shape(false, 1))))
	edge := make([]Vec, 17)
	for i := range edge {
		edge[i] = Add(shape(true, 1)(float64(i)/16, 0.985), Vec{0, -0.05 * w, 0})
	}
	rim.Add(Tube(edge, Vec{0, 1, 0}, 6, RoundedEnds(0.06, Round(w*0.07))))
}

// flip runs a sheet's U the other way, which turns its face over.
func flip(f func(u, v float64) Vec) func(u, v float64) Vec {
	return func(u, v float64) Vec { return f(1-u, v) }
}

func bench(m *Model, o *Options) {
	r := o.Rand
	k := newKit(m, o, 0.7, true)
	k.needRiven()
	l, rad := o.Or("length", 1.5), o.Or("radius", 0.17)
	// A trunk sawn along its middle, its flat side up, on two short bolsters.
	low := 0.11
	half := func(l, rad float64, place func(Vec) Vec) {
		n := max(8, int(l/0.04))
		wood := oval(rad, 0.04, k.seed)
		turns := repeats(rad)
		scale := turns / (2 * math.Pi * rad)
		const segs = 34
		s := &Shell{}
		var plain []Vec // the points before place
		for i := range n + 1 {
			t := float64(i) / float64(n)
			for j := range segs + 1 {
				a := math.Pi + math.Pi*float64(j)/segs
				u, v := turns/2*float64(j)/segs, -t*l*scale
				sin, cos := math.Sincos(a)
				d := wood(t, a) + 0.013*(0.55+0.6*relief(k.img, u, v))
				p := Vec{(t - 0.5) * l, d * sin, -d * cos}
				plain = append(plain, p)
				s.P = append(s.P, place(p))
				s.UV = append(s.UV, [2]float64{u, v})
			}
		}
		for i := range n {
			for j := range segs {
				a := i*(segs+1) + j
				s.T = append(s.T, [3]int{a, a + 1, a + segs + 2}, [3]int{a, a + segs + 2, a + segs + 1})
			}
		}
		outwards(s)
		// The bark's own thickness, along the seat and at both ends.
		w := rad * 1.02
		strip := func(outer []int, inner func(p Vec) Vec, facing Vec) {
			for q := range len(outer) - 1 {
				first := len(s.P)
				for _, i := range outer[q : q+2] {
					uv := s.UV[i]
					s.P = append(s.P, s.P[i], place(inner(plain[i])))
					s.UV = append(s.UV, uv, [2]float64{uv[0] + 0.013*scale, uv[1] + 0.013*scale})
				}
				for _, t := range [][3]int{{first, first + 1, first + 3}, {first, first + 3, first + 2}} {
					if Dot(Cross(Sub(s.P[t[1]], s.P[t[0]]), Sub(s.P[t[2]], s.P[t[0]])), facing) < 0 {
						t[1], t[2] = t[2], t[1]
					}
					s.T = append(s.T, t)
				}
			}
		}
		for _, j := range []int{0, segs} {
			var edge []int
			for i := range n + 1 {
				edge = append(edge, i*(segs+1)+j)
			}
			strip(edge, func(p Vec) Vec { return Vec{p[0], -0.004, math.Copysign(w*0.96, p[2])} }, Vec{0, 1, 0})
		}
		for _, i := range []int{0, n} {
			e := math.Copysign(1, float64(2*i-n))
			var edge []int
			for j := range segs + 1 {
				edge = append(edge, i*(segs+1)+j)
			}
			strip(edge, func(p Vec) Vec {
				in := 1 - 0.018/math.Hypot(p[1], p[2])
				return Vec{p[0], p[1] * in, p[2] * in}
			}, Vec{e, 0, 0})
		}
		k.bark.Add(s)
		// The seat: planed, worn hollow, its long edges rounded.
		seat := Slab(n, 10, func(u, v float64) Vec {
			z := (v - 0.5) * 2 * w
			edge := math.Abs(2*v - 1)
			y := 0.004 - 0.004*(1-edge*edge)*(0.6+0.8*Noise(u*l*3, v*3, 0, 0, k.seed+51)) - 0.012*math.Pow(edge, 14)
			return place(Vec{(u - 0.5) * (l - 0.002), y, z})
		}, func(u, v float64) Vec {
			return place(Vec{(u - 0.5) * (l - 0.002), -0.02, (v - 0.5) * 2 * w * 0.97})
		})
		for i, uv := range seat.UV {
			seat.UV[i] = [2]float64{uv[0] * l / 0.5, uv[1] * 2 * w / 0.25}
		}
		k.riven.Add(seat)
		for _, e := range []float64{-1, 1} {
			face := &Shell{}
			c := place(Vec{e * l / 2, -0.001, 0})
			face.P, face.UV = append(face.P, c), append(face.UV, [2]float64{0.5, 0.5})
			t := (e + 1) / 2
			for j := range segs + 1 {
				a := math.Pi + math.Pi*float64(j)/segs
				sin, cos := math.Sincos(a)
				d := wood(t, a) + 0.006
				face.P = append(face.P, place(Vec{e * (l/2 + 0.0015), min(d*sin, -0.001), -d * cos}))
				face.UV = append(face.UV, [2]float64{0.5 + 0.495*cos*e, 0.5 - 0.495*sin})
			}
			for j := range segs {
				tri := [3]int{0, j + 1, j + 2}
				if e < 0 {
					tri[1], tri[2] = tri[2], tri[1]
				}
				face.T = append(face.T, tri)
			}
			k.face.Add(face)
		}
	}
	tilt := r.Off(0.006)
	half(l, rad, func(p Vec) Vec { return Vec{p[0], p[1] + low*2 + rad*0.62 + p[0]*tilt, p[2]} })
	for _, e := range []float64{-1, 1} {
		short := trunk{path: line(rad*2.1, 0, 0.004, 12, r), r: oval(low, 0.05, k.seed+uint64(3+e)), bark: 0.012, segs: 44}
		yaw := math.Pi/2 + r.Off(0.07)
		for i, p := range short.path {
			sin, cos := math.Sincos(yaw)
			short.path[i] = Vec{e*l*0.31 + p[0]*cos, low, p[0] * sin}
		}
		k.clad(short, true)
	}
}

// outwards turns a sheet of a half trunk whose faces look at its axis.
func outwards(s *Shell) *Shell {
	var middle Vec
	for _, p := range s.P {
		middle = Add(middle, Scale(p, 1/float64(len(s.P))))
	}
	in := 0.0
	for _, t := range s.T {
		n := Cross(Sub(s.P[t[1]], s.P[t[0]]), Sub(s.P[t[2]], s.P[t[0]]))
		in += Dot(n, Sub(s.P[t[0]], Add(middle, Vec{0, 0.1, 0})))
	}
	if in < 0 {
		for i, t := range s.T {
			s.T[i] = [3]int{t[0], t[2], t[1]}
		}
		for i := range s.UV {
			s.UV[i][0] = -s.UV[i][0]
		}
	}
	return s
}

// wedge draws a split log of length l along X: a slice of a trunk with bark on its back and two riven faces that meet at the heart.
func (k *kit) wedge(l, rad, open float64, place func(Vec) Vec) {
	k.needRiven()
	r := k.o.Rand
	n := max(6, int(l/0.03))
	shift, seed := r.In(0, 40), k.seed+uint64(r.N(1000))
	wood := oval(rad, 0.04, seed)
	turns := math.Max(1, math.Round(repeats(rad)))
	scale := turns / (2 * math.Pi * rad)
	heart := func(t float64) (y, z float64) {
		return rad * 0.06 * (Noise(t*3+shift, 1, 0, 0, seed) - 0.5), rad * 0.1 * (Noise(t*3+shift, 5, 0, 0, seed) - 0.5)
	}
	const segs = 16
	// a runs over the back, which faces up.
	back := func(t float64, j int) (Vec, [2]float64) {
		a := math.Pi/2 - open/2 + open*float64(j)/segs
		u, v := turns*(a+shift)/(2*math.Pi), t*l*scale
		sin, cos := math.Sincos(a)
		d := wood(t, a) + 0.007*(0.55+0.6*relief(k.img, u, v))
		return Vec{(t - 0.5) * l, d * sin, d * cos}, [2]float64{u, v}
	}
	s := &Shell{}
	for i := range n + 1 {
		for j := range segs + 1 {
			p, uv := back(float64(i)/float64(n), j)
			s.P, s.UV = append(s.P, place(p)), append(s.UV, uv)
		}
	}
	for i := range n {
		for j := range segs {
			a := i*(segs+1) + j
			s.T = append(s.T, [3]int{a, a + segs + 1, a + segs + 2}, [3]int{a, a + segs + 2, a + 1})
		}
	}
	orient(s, place(Vec{0, 0, 0}))
	k.bark.Add(s)
	for _, j := range []int{0, segs} {
		f := Grid(n, 7, func(u, v float64) Vec {
			p, _ := back(u, j)
			y, z := heart(u)
			q := Lerp(Vec{p[0], y, z}, p, v)
			// The face follows the grain, so it steps and curls.
			ridge := (Fractal(v*7+shift, u*1.6+float64(j), 0, 0, 3, seed+3) - 0.5) * rad * 0.16 * math.Sin(math.Pi*v)
			sign := 1.0
			if j == 0 {
				sign = -1
			}
			a := math.Pi/2 - open/2 + open*float64(j)/segs
			sin, cos := math.Sincos(a)
			return place(Add(q, Scale(Vec{0, cos, -sin}, ridge*sign)))
		})
		for i, uv := range f.UV {
			f.UV[i] = [2]float64{uv[0] * l / 0.45, 0.1 + uv[1]*rad/0.24}
		}
		orient(f, place(Vec{0, rad * 0.6, 0}))
		k.riven.Add(f)
	}
	for _, e := range []float64{-1, 1} {
		t := (e + 1) / 2
		y, z := heart(t)
		face := &Shell{P: []Vec{place(Vec{e * l / 2, y, z})}, UV: [][2]float64{{0.5, 0.5}}}
		for j := range segs + 1 {
			p, _ := back(t, j)
			a := math.Pi/2 - open/2 + open*float64(j)/segs + shift
			sin, cos := math.Sincos(a)
			face.P = append(face.P, place(p))
			face.UV = append(face.UV, [2]float64{0.5 + 0.495*cos*-e, 0.5 - 0.495*sin})
		}
		for j := range segs {
			face.T = append(face.T, [3]int{0, j + 1, j + 2})
		}
		orient(face, place(Vec{0, rad * 0.5, 0}))
		k.face.Add(face)
	}
}

// orient turns a sheet's faces away from a point inside the solid it belongs to and unmirrors its image.
func orient(s *Shell, inside Vec) {
	sum := 0.0
	for _, t := range s.T {
		n := Cross(Sub(s.P[t[1]], s.P[t[0]]), Sub(s.P[t[2]], s.P[t[0]]))
		sum += Dot(n, Sub(s.P[t[0]], inside))
	}
	if sum < 0 {
		for i, t := range s.T {
			s.T[i] = [3]int{t[0], t[2], t[1]}
		}
	}
	mirrored := 0.0
	for _, t := range s.T {
		a, b, c := s.UV[t[0]], s.UV[t[1]], s.UV[t[2]]
		mirrored += (b[0]-a[0])*(c[1]-a[1]) - (c[0]-a[0])*(b[1]-a[1])
	}
	if mirrored > 0 {
		for i := range s.UV {
			s.UV[i][0] = -s.UV[i][0]
		}
	}
}

// pile stacks split and round firewood in rows, each log in the hollow between two below it.
func pile(m *Model, o *Options) {
	r := o.Rand
	k := newKit(m, o, 0.95, true)
	k.needRiven()
	l, rad := o.Or("length", 0.4), o.Or("radius", 0.062)
	step := rad * 1.86
	const wide, rows = 8, 5
	for row := range rows {
		n := wide - row
		if row > 2 {
			n -= r.N(2)
		}
		for i := range n {
			z := (float64(i) - float64(n-1)/2) * step
			y := rad + float64(row)*step*0.86
			x, yaw, roll := r.Off(l*0.06), r.Off(0.05), r.In(0, 2*math.Pi)
			// The logs lie on one another in three points of a turn, so a quarter log's edges point down between two.
			put := func(p Vec) Vec {
				sin, cos := math.Sincos(yaw)
				return Vec{p[0]*cos + p[2]*sin + x, p[1] + y, p[2]*cos - p[0]*sin + z}
			}
			if r.F() < 0.34 {
				rr := rad * r.In(0.86, 0.98)
				t := trunk{path: []Vec{}, r: oval(rr, 0.03, k.seed+uint64(row*17+i)), bark: 0.006, segs: 26}
				for j := range 9 {
					t.path = append(t.path, put(Vec{(float64(j)/8 - 0.5) * l * r.In(0.995, 1.005), 0, 0}))
				}
				k.clad(t, true)
				continue
			}
			roll = float64(r.N(3))*2*math.Pi/3 + r.Off(0.25)
			k.wedge(l*r.In(0.95, 1.05), rad*1.75, 1.9, func(p Vec) Vec {
				sin, cos := math.Sincos(roll)
				p[1] -= rad * 0.86
				p[1], p[2] = p[1]*cos-p[2]*sin, p[1]*sin+p[2]*cos
				return put(p)
			})
		}
	}
}
