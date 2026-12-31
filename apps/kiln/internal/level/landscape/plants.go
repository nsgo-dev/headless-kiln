package landscape

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// PlantStyle is the look of a small plant.
type PlantStyle struct {
	// Kind is tuft, wheat, flower, reed, fern or moss.
	Kind string
	// Color and Bloom are the sRGB colours of its leaves and of its flowers or ears.
	Color, Bloom string
}

// plantForm is the size in metres of a card of a plant at scale 1.
type plantForm struct {
	wide, tall float64
	cards      int
}

var plantForms = map[string]plantForm{
	"tuft":   {0.62, 0.36, 4},
	"wheat":  {0.6, 0.66, 4},
	"flower": {0.55, 0.42, 4},
	"reed":   {0.62, 1.2, 4},
	"fern":   {0.26, 0.74, 9},
	"moss":   {0.5, 0.11, 6},
}

const plantTexels = 256

// ribbon draws a stroke that tapers and changes colour along its length on a canvas that starts out transparent.
func ribbon(c *Canvas, x0, y0, x1, y1, r0, r1 float64, a, b Vec) {
	dx, dy := x1-x0, y1-y0
	l := max(dx*dx+dy*dy, 1e-9)
	m := max(r0, r1) + 1
	w := float64(c.W)
	c.Within(max(0, min(x0, x1)-m), min(y0, y1)-m, min(w-1, max(x0, x1)+m), max(y0, y1)+m, func(i int, x, y float64) {
		t := Clamp(((x-x0)*dx+(y-y0)*dy)/l, 0, 1)
		k := Clamp(Mix(r0, r1, t)-math.Hypot(x-x0-dx*t, y-y0-dy*t)+0.5, 0, 1)
		if k <= 0 {
			return
		}
		col := Lerp(a, b, t)
		if c.Alpha[i] == 0 {
			c.Color[i] = col
		}
		c.Over(i, col, k)
		c.Alpha[i] = 1 - (1-c.Alpha[i])*(1-k)
	})
}

// plantCard paints a plant on a transparent square, growing up from its lower edge.
func plantCard(style PlantStyle, seed int64) *Canvas {
	const n = float64(plantTexels)
	green := RGB(style.Color)
	bloom := green
	if style.Bloom != "" {
		bloom = RGB(style.Bloom)
	}
	c := NewCanvas(plantTexels, plantTexels, Scale(green, 0.8), 0.9)
	for i := range c.Alpha {
		c.Alpha[i] = 0
	}
	r := NewRand(seed)
	stroke := func(x0, y0, x1, y1, r0, r1 float64, a, b Vec) { ribbon(c, x0, y0, x1, y1, r0, r1, a, b) }
	// blade bends a tapering leaf over and returns its tip and direction.
	blade := func(x, lean, bend, long, half float64, a, b Vec) (tx, ty, ta float64) {
		const steps = 12
		y, ang := n, -math.Pi/2+lean
		w := func(t float64) float64 { return max(half*math.Pow(max(1-t, 0), 0.7), 0.45) }
		for k := range steps {
			t := float64(k) / steps
			nx, ny := x+math.Cos(ang)*long/steps, y+math.Sin(ang)*long/steps
			stroke(x, y, nx, ny, w(t), w(t+1.0/steps), Lerp(a, b, t), Lerp(a, b, t+1.0/steps))
			x, y = nx, ny
			ang += bend / steps * (0.4 + 1.2*t)
		}
		return x, y, ang
	}
	shade := func() (Vec, Vec) {
		k := r.In(0.75, 1.25)
		hue := Vec{r.In(0.85, 1.25), 1, r.In(0.8, 1.1)}
		g := Vec{green[0] * hue[0] * k, green[1] * k, green[2] * hue[2] * k}
		return Scale(g, 0.38), Scale(g, 1.25)
	}
	grass := func(count int, lo, hi, half float64) {
		for range count {
			a, b := shade()
			side := r.Off(1)
			blade(n*(0.5+0.3*side), side*0.45+r.Off(0.2), side*r.In(0.2, 1.0), n*r.In(lo, hi), half*r.In(0.7, 1.2), a, b)
		}
	}
	switch style.Kind {
	case "wheat":
		grass(22, 0.25, 0.55, 2.0)
		for range 15 {
			a, b := shade()
			side := r.Off(1)
			x, y, ang := blade(n*(0.5+0.26*side), side*0.3+r.Off(0.1), side*r.In(0.1, 0.4), n*r.In(0.62, 0.82), 1.1, a, Lerp(b, bloom, 0.6))
			for k := range 9 {
				t := float64(k) / 9
				px, py := x+math.Cos(ang)*n*0.12*t, y+math.Sin(ang)*n*0.12*t
				d := ang + float64(1-2*(k%2))*0.45
				ear := Scale(bloom, r.In(0.75, 1.2))
				stroke(px, py, px+math.Cos(d)*n*0.035, py+math.Sin(d)*n*0.035, 2.1, 0.8, ear, ear)
			}
		}
	case "flower":
		grass(26, 0.25, 0.55, 1.9)
		for k := range 8 {
			a, b := shade()
			side := (float64(k)+0.5)/4 - 1
			x, y, _ := blade(n*(0.5+0.3*side), side*0.25+r.Off(0.1), side*r.In(0, 0.3), n*r.In(0.5, 0.86), 1.2, a, b)
			size := n * r.In(0.03, 0.042)
			petals := 6 + r.N(3)
			turn, flat := r.F()*6, r.In(0.55, 1)
			for p := range petals {
				t := turn + float64(p)*2*math.Pi/float64(petals)
				col := Scale(bloom, r.In(0.85, 1.1))
				stroke(x, y, x+math.Cos(t)*size, y+math.Sin(t)*size*flat, size*0.2, size*0.34, Scale(col, 0.75), col)
			}
			heart := RGB("#d8a21c")
			stroke(x, y, x, y, size*0.3, size*0.3, heart, heart)
		}
	case "reed":
		for range 17 {
			a, b := shade()
			side := r.Off(1)
			blade(n*(0.5+0.26*side), side*0.16+r.Off(0.05), side*r.In(0.05, 0.55), n*r.In(0.5, 0.93), 3.0*r.In(0.7, 1.1), a, b)
		}
		for range 3 {
			a, b := shade()
			side := r.Off(1)
			x, y, ang := blade(n*(0.5+0.2*side), side*0.08, side*0.08, n*r.In(0.72, 0.85), 1.4, a, b)
			head := RGB("#4e3019")
			stroke(x, y, x+math.Cos(ang)*n*0.1, y+math.Sin(ang)*n*0.1, 4.2, 4.2, Scale(head, 0.8), Scale(head, 1.3))
		}
	case "fern":
		// One frond: leaflets that shorten towards the tip.
		a, b := Scale(green, 0.6), Scale(green, 1.2)
		stroke(n/2, n, n/2, 3, 2, 0.8, Scale(a, 0.8), b)
		for k := range 24 {
			t := (float64(k) + 0.5) / 24
			long := n * 0.46 * math.Pow(math.Sin(math.Pi*math.Pow(1-t*0.97, 1.5)*0.5+0.12), 0.9) * Smooth(-0.05, 0.12, t)
			for _, side := range []float64{-1, 1} {
				ang := -math.Pi/2 + side*Mix(1.35, 0.85, t)
				y := n * (1 - t*0.96)
				col := Scale(b, r.In(0.8, 1.15))
				for m := range 8 {
					u := float64(m) / 8
					px, py := n/2+math.Cos(ang)*long*u, y+math.Sin(ang)*long*u
					w := n * 0.021 * (1 - 0.75*u)
					stroke(px, py, px+math.Cos(ang)*long/8, py+math.Sin(ang)*long/8, w, w*0.55, Lerp(a, col, 0.4+0.6*u), col)
				}
			}
		}
	case "moss":
		for range 420 {
			a, b := shade()
			x := n * r.In(0.06, 0.94)
			tall := n * r.In(0.35, 0.9) * math.Sqrt(max(1-math.Pow(2*x/n-1, 2), 0.05))
			blade(x, r.Off(0.35), r.Off(0.6), tall, 2.2, a, b)
		}
	default:
		grass(52, 0.45, 0.95, 2.1)
	}
	return c
}

// plantMaterial draws cards with holes.
func plantMaterial(name string, img *image.NRGBA) scenemodel.Material {
	m := plain(name, white, 0.95)
	m.BaseColorTexture = &scenemodel.Texture{Name: name + "_baseColor", Image: img, Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
	m.AlphaMode, m.AlphaCutoff = render3d.AlphaMask, 0.35
	return m
}

// card draws a quad from both sides with the same normals, so that a plant whose normals point up is as bright as the ground it stands on from every side.
func (s *surface) card(a, b, c, d uint32) {
	s.quad(a, b, c, d)
	s.quad(a, d, c, b)
}

// plant adds one plant at a point of the ground. The image of its kind fills the part of the texture from uv by size.
func plant(s *surface, kind string, cards int, at, up Vec, yaw, scale float64, uv, size [2]float64, r *Rand) {
	f := plantForms[kind]
	side := Unit(Cross(up, Vec{0, 0, 1}))
	fwd := Cross(side, up)
	place := func(x, y, z float64) Vec {
		return Add(at, Scale(Add(Add(Scale(side, x), Scale(up, y)), Scale(fwd, z)), scale))
	}
	bend := func(x, z float64) Vec { return Unit(Add(up, Add(Scale(side, x), Scale(fwd, z)))) }
	if kind == "fern" {
		for k := range cards {
			a := yaw + (float64(k)+r.Off(0.3))*2*math.Pi/float64(cards)
			sin, cos := math.Sincos(a)
			long := f.tall * r.In(0.75, 1.1)
			rise := r.In(0.95, 1.25)
			var last [2]uint32
			const steps = 4
			x, y, ang := 0.02, 0.0, rise
			for j := range steps + 1 {
				t := float64(j) / steps
				px, pz := cos*x, sin*x
				wx, wz := -sin*f.wide/2, cos*f.wide/2
				n := bend(cos*0.5, sin*0.5)
				v := uv[1] + size[1]*(1-t)
				l := s.add(place(px-wx, y, pz-wz), n, uv[0], v)
				q := s.add(place(px+wx, y, pz+wz), n, uv[0]+size[0], v)
				if j > 0 {
					s.card(last[0], last[1], q, l)
				}
				last = [2]uint32{l, q}
				x, y = x+math.Cos(ang)*long/steps, y+math.Sin(ang)*long/steps
				ang -= rise * 1.35 / steps
			}
		}
		return
	}
	for k := range cards {
		a := yaw + (float64(k)+r.Off(0.2))*math.Pi/float64(cards)
		sin, cos := math.Sincos(a)
		w, h := f.wide/2*r.In(0.85, 1.15), f.tall*r.In(0.85, 1.12)
		// Each card stands a little off the middle and leans that way.
		off, lean := r.Off(0.16)*f.wide, r.Off(0.2)*f.tall
		ox, oz := -sin*off, cos*off
		tx, tz := ox-sin*lean, oz+cos*lean
		const sink = 0.03
		n0, n1 := bend(-cos*0.35, -sin*0.35), bend(cos*0.35, sin*0.35)
		p := s.add(place(ox-cos*w, -sink, oz-sin*w), n0, uv[0], uv[1]+size[1])
		q := s.add(place(ox+cos*w, -sink, oz+sin*w), n1, uv[0]+size[0], uv[1]+size[1])
		t := s.add(place(tx+cos*w, h, tz+sin*w), n1, uv[0]+size[0], uv[1])
		u := s.add(place(tx-cos*w, h, tz-sin*w), n0, uv[0], uv[1])
		s.card(p, q, t, u)
	}
}

// Clump is one plant as a model of its own.
func Clump(name string, style PlantStyle, seed int64) (Object, error) {
	s := &surface{mat: plantMaterial(name, plantCard(style, seed).Base())}
	r := NewRand(seed + 1)
	count := 3
	if style.Kind == "fern" {
		count = 1
	}
	for k := range count {
		a := float64(k) * 2.1
		at := Vec{0.17 * math.Cos(a), 0, 0.17 * math.Sin(a)}
		if count == 1 {
			at = Vec{}
		}
		plant(s, style.Kind, plantForms[style.Kind].cards, at, Vec{0, 1, 0}, r.F()*6, r.In(0.85, 1.15), [2]float64{0, 0}, [2]float64{1, 1}, r)
	}
	return object(name, s)
}

// nearEye draws points of the level, a share of them more often the nearer they are to the camera.
func (st *Style) nearEye(r *Rand, share float64) (x, z float64) {
	half := st.Land.Size / 2 * 0.995
	if st.Even {
		half *= max(st.Past, 1)
		return r.Off(half), r.Off(half)
	}
	if r.F() > share {
		return r.Off(half), r.Off(half)
	}
	k := st.Land.scale
	reach := 1.35 * st.Land.Size
	d := 3 * k * math.Pow(reach/(3*k), r.F())
	a := r.Off(0.8)
	return st.Eye[0]*k + d*math.Sin(a), st.Eye[2]*k - d*math.Cos(a)
}

// Meadow covers the level with small plants in drifts, following the ground, and with pebbles.
func (st *Style) Meadow(name string, count, stones int, seed int64) (Object, error) {
	l := st.Land
	r := NewRand(seed + 3)
	// One image holds all kinds side by side.
	kinds := float64(len(st.Plants))
	sheet := image.NewNRGBA(image.Rect(0, 0, plantTexels*len(st.Plants), plantTexels))
	for i, p := range st.Plants {
		img := plantCard(p.PlantStyle, seed+int64(i)*17).Base()
		for y := range plantTexels {
			row := img.PixOffset(0, y)
			copy(sheet.Pix[sheet.PixOffset(i*plantTexels, y):], img.Pix[row:row+4*plantTexels])
		}
	}
	s := &surface{mat: plantMaterial(name, sheet)}
	half := l.Size / 2 * 0.995 * max(st.Past, 1)
	const pad = 1.5 / plantTexels
	for range count * 3 {
		x, z := st.nearEye(r, 0.72)
		roll, pick, yaw, size := r.F(), r.F(), r.F()*2*math.Pi, r.In(0.7, 1.25)
		if len(s.pos) > count*8 {
			break
		}
		if math.Abs(x) > half || math.Abs(z) > half || z < 0 && st.Even && !l.inside(x, z) {
			continue
		}
		p := l.Look(x, z)
		if l.Surface != nil && l.inside(x, z) {
			if p.Y = l.Surface(x, z); math.IsNaN(p.Y) {
				continue
			}
		}
		grow := st.Grow(&p) * Mix(0.35, 1, Smooth(-0.35, 0.25, p.noise(5, 4, 201))) * (1 - 0.75*p.Litter)
		if p.Foot > 0.75 {
			grow = 0
		} else {
			// Grass is left standing beside a rock, where nothing treads or grazes.
			grow = min(grow*(1+0.9*p.Foot), 1)
		}
		if roll > grow {
			continue
		}
		// Each kind keeps to drifts of its own.
		k, best := 0, math.Inf(-1)
		for i, q := range st.Plants {
			luck := pick + 0.37*float64(i)
			w := math.Log(q.Share) + 1.6*p.noise(4.5, 3, 210+uint64(i)*3) + 1.2*(luck-math.Floor(luck))
			if q.Kind == "reed" {
				w += 3 * (Smooth(0.35, 0.05, p.Dry) - 0.6)
			} else if p.Dry < 0.03 {
				w -= 9
			}
			if w > best {
				k, best = i, w
			}
		}
		kind := st.Plants[k].Kind
		if p.Dry < 0 && kind != "reed" {
			continue
		}
		cards := 2
		if kind == "fern" {
			cards = 6
		}
		size *= 0.8 + 0.35*grow
		up := Unit(Lerp(Vec{0, 1, 0}, p.N, 0.6))
		plant(s, kind, cards, Vec{x, p.Y, z}, up, yaw, size, [2]float64{(float64(k) + pad) / kinds, pad}, [2]float64{(1 - 2*pad) / kinds, 1 - 2*pad}, r)
		// The plants take the colour of the ground they stand on, so that a meadow reads as one.
		want, own := st.Tint(&p), RGB(st.Plants[k].Color)
		var tint Vec
		for c := range 3 {
			tint[c] = Clamp(want[c]/max(own[c], 0.01), 0.35, 1.5)
		}
		if kind != "tuft" {
			tint = Lerp(tint, white, 0.6)
		}
		s.tint(tint, 1)
	}
	return object(name, s, st.pebbles(stones, seed))
}

// pebbles strews small stones, sunk into the ground.
func (st *Style) pebbles(count int, seed int64) *surface {
	l := st.Land
	s := &surface{mat: plain("pebbles", white, 0.95)}
	r := NewRand(seed + 4)
	half := l.Size / 2 * 0.995 * max(st.Past, 1)
	const cells = 3
	// A few stones, worked out once: the points and normals of the five sides that show.
	type point struct{ p, n Vec }
	stones := make([][]point, 6)
	for k := range stones {
		f := rockShape(RockStyle{Kind: "pebble", Size: 1, Seed: seed + int64(k)*31})
		for _, side := range []int{0, 1, 2, 4, 5} {
			for j := range cells + 1 {
				for i := range cells + 1 {
					u, v := 2*float64(i)/cells-1, 1-2*float64(j)/cells
					stones[k] = append(stones[k], point{f(cubeDir(side, u, v)), shapeNormal(f, side, u, v, 0.12)})
				}
			}
		}
	}
	for range count {
		x, z := st.nearEye(r, 0.85)
		roll, size, yaw, k, tone := r.F(), 0.03+0.13*math.Pow(r.F(), 3), r.F()*2*math.Pi, r.N(len(stones)), r.In(0.6, 1.25)
		if math.Abs(x) > half || math.Abs(z) > half {
			continue
		}
		p := l.Look(x, z)
		if l.Surface != nil && l.inside(x, z) {
			if p.Y = l.Surface(x, z); math.IsNaN(p.Y) {
				continue
			}
		}
		if roll > st.Pebbles(&p)+0.5*p.Foot {
			continue
		}
		sin, cos := math.Sincos(yaw)
		turn := func(q Vec) Vec { return Vec{q[0]*cos + q[2]*sin, q[1], -q[0]*sin + q[2]*cos} }
		at := Vec{x, p.Y - 0.35*size, z}
		base := uint32(len(s.pos))
		for _, q := range stones[k] {
			s.add(Add(at, Scale(turn(q.p), size)), turn(q.n), 0, 0)
			s.tint(Scale(st.Stone, tone*Mix(0.55, 1.1, Smooth(0.1, 0.7, q.p[1]))), 1)
		}
		for side := range uint32(5) {
			for j := range uint32(cells) {
				for i := range uint32(cells) {
					a := base + side*(cells+1)*(cells+1) + j*(cells+1) + i
					s.quad(a, a+cells+1, a+cells+2, a+1)
				}
			}
		}
	}
	return s
}
