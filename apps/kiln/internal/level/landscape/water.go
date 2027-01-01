package landscape

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// WaterStyle is how water looks.
type WaterStyle struct {
	Shallow, Deep Vec
	// Clear is the depth in metres past which the ground no longer shows.
	Clear float64
	// Waves is how strong the ripples are and Foam how much surf runs up the shore, from 0 to 1.
	Waves, Foam float64
	// Scum is the colour of the weed that floats on still water; none when it is zero.
	Scum Vec
	// Lava makes it molten rock instead.
	Lava bool
}

// color is the water's colour and how much of the ground it hides at a point, for texels of a size.
func (w WaterStyle) color(l *Land, x, z, texel float64) (Vec, float64) {
	depth := l.Water - l.Height(x, z)
	p := Spot{X: x, Z: z, Seed: l.Seed + 500, Texel: texel}
	k := 1 - math.Exp(-max(depth, 0)/w.Clear)
	c, a := Lerp(w.Shallow, w.Deep, k), 0.12+0.86*k
	a *= Smooth(-0.02, 0.06, depth)
	if depth <= -0.02 {
		// Dry land, where the foam and the weed below come to nothing.
		return c, a
	}
	if w.Foam > 0 {
		lace := p.noise(0.9, 5, 1)
		edge := math.Exp(-math.Pow((depth-0.05-0.06*p.noise(3, 2, 2))/0.05, 2))
		wave := math.Exp(-math.Pow((depth-0.42-0.22*p.noise(7, 3, 3))/0.07, 2)) * Smooth(-0.15, 0.25, p.noise(9, 2, 4))
		foam := w.Foam * Clamp(edge*(0.85+1.6*lace)+wave*(0.55+2.2*lace), 0, 0.95) * Smooth(-0.01, 0.02, depth)
		c, a = Lerp(c, Vec{0.86, 0.9, 0.9}, foam), max(a, foam)
	}
	if w.Scum != (Vec{}) {
		// Duckweed: single leaves at its border that close into a mat.
		s := Smooth(0.14, 0.17, p.noise(5, 5, 5)+0.25*Smooth(0.8, 0.1, depth)+0.5*p.noise(0.14, 2, 7)+0.12*p.noise(0.6, 3, 8)) * Smooth(0.03, 0.1, depth)
		c, a = Lerp(c, Scale(w.Scum, 1+0.9*p.noise(0.16, 3, 6)), 0.95*s), max(a, 0.95*s)
	}
	return c, a
}

// ripples is a pattern of waves that repeats, as a normal map.
func ripples(seed int64) *image.NRGBA {
	const n = 512
	c := NewCanvas(n, n, white, 1)
	r := NewRand(seed + 11)
	type wave struct{ u, v, a, p float64 }
	var waves []wave
	for k := range 26 {
		// Short waves run every way, long ones mostly with the wind.
		long := 2 + float64(k)*0.8
		a := 0.6 + r.Off(0.7+0.05*float64(k))
		u, v := math.Round(long*math.Cos(a)), math.Round(long*math.Sin(a))
		waves = append(waves, wave{u, v, 11 / math.Pow(math.Hypot(u, v)+2.5, 1.0), r.F()})
	}
	c.Each(func(i int, x, y float64) {
		u, v := x/n, y/n
		du, dv := 0.05*(Fractal(u*4, v*4, 4, 4, 2, uint64(seed))-0.5), 0.05*(Fractal(u*4, v*4, 4, 4, 2, uint64(seed)+3)-0.5)
		for _, w := range waves {
			c.Height[i] += w.a * math.Sin(2*math.Pi*(w.u*(u+du)+w.v*(v+dv)+w.p))
		}
	})
	return c.Normal(0.7)
}

// waterTile and lavaTile are the metres one repeat of the ripples and of the crust covers.
const (
	waterTile = 6.0
	lavaTile  = 9.0
)

// lava is a cracked crust: its colour, the glow between its plates and its relief.
func lava(seed int64) (base, glow, bumps *image.NRGBA) {
	const n = 1024
	c := NewCanvas(n, n, white, 1)
	g := image.NewNRGBA(image.Rect(0, 0, n, n))
	b := image.NewNRGBA(g.Rect)
	s := uint64(seed)
	// Cells that repeat, larger plates broken into smaller ones.
	cell := func(u, v float64, k int, salt uint64) (float64, float64) {
		fk := float64(k)
		u, v = u*fk, v*fk
		fu, fv := math.Floor(u), math.Floor(v)
		var d [2]float64
		d[0], d[1] = 9, 9
		tint := 0.0
		for j := -1; j <= 1; j++ {
			for i := -1; i <= 1; i++ {
				h := hash2(int64((int(fu)+i+k)%k), int64((int(fv)+j+k)%k), s+salt)
				e := math.Hypot(fu+float64(i)+0.1+0.8*float64(h>>40&0xffff)/65535-u, fv+float64(j)+0.1+0.8*float64(h>>16&0xffff)/65535-v)
				if e < d[0] {
					d[0], d[1], tint = e, d[0], tone(h)
				} else if e < d[1] {
					d[1] = e
				}
			}
		}
		return d[1] - d[0], tint
	}
	rows(n, func(y int) {
		for x := range n {
			u, v := (float64(x)+0.5)/n, (float64(y)+0.5)/n
			wu, wv := 0.09*(Fractal(u*5, v*5, 5, 5, 4, s+1)-0.5), 0.09*(Fractal(u*5, v*5, 5, 5, 4, s+2)-0.5)
			big, tint := cell(u+wu, v+wv, 5, 3)
			small, _ := cell(u+wu*1.4, v+wv*1.4, 14, 4)
			hot := Fractal(u*3, v*3, 3, 3, 3, s+5)
			// Most seams have crusted over; only where it runs hot do they glow along their whole length.
			live := Mix(0.25, 1, Smooth(0.42, 0.62, Fractal(u*6, v*6, 6, 6, 3, s+7)))
			open := live*Smooth(0.04+0.14*hot, 0.01, big) + 0.5*Smooth(0.08, 0.0, small)*Smooth(0.44, 0.64, hot)
			open += 0.7 * Smooth(0.66, 0.78, hot+0.12*tint)
			open = Clamp(open, 0, 1)
			grit := Fractal(u*40, v*40, 40, 40, 3, s+6)
			i := y*n + x
			c.Height[i] = 16*Smooth(0, 0.3, big)*(1-0.6*open) + 5*Smooth(0, 0.2, small) + 5*grit
			setColor(b, x, y, Scale(Vec{0.045, 0.036, 0.034}, 0.6+0.9*grit+0.25*tint))
			setColor(g, x, y, Lerp(Scale(Vec{0.8, 0.055, 0.003}, math.Pow(open, 1.5)), Vec{1, 0.33, 0.04}, Smooth(0.75, 1, open)))
		}
	})
	return b, g, c.Normal(0.5)
}

// WaterMesh is the water of the level, whose ground has n points along each side, and of the land around it.
func (st *Style) WaterMesh(name string, n int) (Object, error) {
	near, far, err := st.water(name, n)
	if err != nil {
		return Object{}, err
	}
	return object(name, near, far)
}

// Sea is the water of the level and that of the open sea around it as two models.
func (st *Style) Sea(name, farName string, n int) (near, far Object, err error) {
	a, b, err := st.water(name, n)
	if err != nil {
		return near, far, err
	}
	if near, err = object(name, a); err != nil {
		return near, far, err
	}
	far, err = object(farName, b)
	return near, far, err
}

// LavaPool is a round pool of molten rock at the origin.
func (st *Style) LavaPool(name string, radius float64) (Object, error) {
	s := &surface{}
	const segs, rings = 32, 6
	for j := range rings + 1 {
		for i := range segs + 1 {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / segs)
			r := radius * float64(j) / rings
			s.add(Vec{r * cos, 0, r * sin}, Vec{0, 1, 0}, r*cos/lavaTile, r*sin/lavaTile)
		}
	}
	for j := range uint32(rings) {
		for i := range uint32(segs) {
			a := j*(segs+1) + i
			if j == 0 {
				s.idx = append(s.idx, a, a+segs+2, a+segs+1) // the first ring is one point
				continue
			}
			s.quad(a, a+1, a+segs+2, a+segs+1)
		}
	}
	var err error
	if s.mat, err = lavaMaterial(name, int64(st.Land.Seed)); err != nil {
		return Object{}, err
	}
	return object(name, s)
}

func lavaMaterial(name string, seed int64) (scenemodel.Material, error) {
	base, glow, bumps := lava(seed)
	m := plain(name, white, 0.85)
	var err error
	if m.BaseColorTexture, err = picture(name+"_baseColor", base, 86, render3d.SamplerLinearRepeat()); err != nil {
		return m, err
	}
	if m.EmissiveTexture, err = picture(name+"_emissive", glow, 88, render3d.SamplerLinearRepeat()); err != nil {
		return m, err
	}
	if m.NormalTexture, err = picture(name+"_normal", bumps, 88, render3d.SamplerLinearRepeat()); err != nil {
		return m, err
	}
	m.NormalScale, m.Emissive = 1, math3d.Vec3{X: 2.6, Y: 2.6, Z: 2.6}
	return m, nil
}

// water makes the water of the level and of the land around it.
func (st *Style) water(name string, n int) (near, far *surface, err error) {
	l, w := st.Land, st.Water
	texels := 1024
	if l.Size > 100 || w.Scum != (Vec{}) {
		texels = 1536
	}
	texels /= Coarse
	const over = 0.12 // metres of ground above the water the mesh reaches under
	near, far = &surface{}, &surface{}
	tile := waterTile
	if w.Lava {
		tile = lavaTile
	}
	vertex := func(s *surface, x, z float64) uint32 {
		// The first UVs lie once over the level; the ripples repeat over them.
		i := s.add(Vec{x, 0, z}, Vec{0, 1, 0}, x/l.Size+0.5, z/l.Size+0.5)
		return i
	}
	// cells adds the cells of a w by h grid of points that hold any water.
	cells := func(s *surface, w, h int, at func(i, j int) (x, z float64), up bool, tint func(x, z float64)) {
		xz, low := make([][2]float64, w*h), make([]bool, w*h)
		rows(h, func(j int) {
			for i := range w {
				x, z := at(i, j)
				xz[j*w+i], low[j*w+i] = [2]float64{x, z}, l.Height(x, z) < l.Water+over
			}
		})
		ids := make([]uint32, w*h)
		id := func(k int) uint32 {
			if ids[k] == 0 {
				ids[k] = vertex(s, xz[k][0], xz[k][1]) + 1
				if tint != nil {
					tint(xz[k][0], xz[k][1])
				}
			}
			return ids[k] - 1
		}
		for j := range h - 1 {
			for i := range w - 1 {
				k := j*w + i
				if !low[k] && !low[k+1] && !low[k+w] && !low[k+w+1] {
					continue
				}
				if a, b, c, d := id(k), id(k+1), id(k+w), id(k+w+1); up {
					s.quad(a, c, d, b)
				} else {
					s.quad(a, b, d, c)
				}
			}
		}
	}
	half := max((n-1)/2, 2) + 1
	cells(near, half, half, func(i, j int) (float64, float64) {
		x, z := l.at(i, half), l.at(j, half)
		if l.Aspect[0] > 0 && l.Aspect[1] > 0 {
			x, z = x*l.Aspect[0], z*l.Aspect[1]
		}
		return x, z
	}, true, nil)
	round := 4 * (half - 1)
	var tint func(x, z float64)
	if !w.Lava {
		tint = func(x, z float64) {
			c, a := w.color(l, x, z, max(0.02*math.Hypot(x, z), 0.3))
			far.tint(c, a)
		}
	}
	cells(far, round+1, backdropRings+1, func(i, j int) (float64, float64) {
		return l.ring(float64(i%round)/float64(round), l.ringScale(float64(j)/backdropRings))
	}, false, tint)

	repeat := render3d.TextureUV{Transform: render3d.UVTransform{Scale: [2]float32{float32(l.Size / tile), float32(l.Size / tile)}}}
	m := plain(name, white, 0.06)
	if w.Lava {
		if m, err = lavaMaterial("lava", int64(l.Seed)); err != nil {
			return nil, nil, err
		}
		m.SlotUVs.BaseColor, m.SlotUVs.Emissive, m.SlotUVs.Normal = repeat, repeat, repeat
		near.mat, far.mat = m, m
		return near, far, nil
	}
	if m.NormalTexture, err = picture(name+"_normal", ripples(int64(l.Seed)), 90, render3d.SamplerLinearRepeat()); err != nil {
		return nil, nil, err
	}
	m.NormalScale = float32(w.Waves)
	m.SlotUVs.Normal = repeat
	m.AlphaMode = render3d.AlphaBlend
	near.mat, far.mat = m, m
	far.mat.Name = name + "_far"
	side := float64(texels)
	img := image.NewNRGBA(image.Rect(0, 0, texels, texels))
	rows(texels, func(y int) {
		for x := range texels {
			c, a := w.color(l, ((float64(x)+0.5)/side-0.5)*l.Size, ((float64(y)+0.5)/side-0.5)*l.Size, l.Size/side)
			setColor(img, x, y, c)
			img.Pix[img.PixOffset(x, y)+3] = uint8(math.Round(a * 255))
		}
	})
	near.mat.BaseColorTexture = &scenemodel.Texture{Name: name + "_baseColor", Image: img, Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
	return near, far, nil
}
