package groundpatch

import (
	"image"
	"math"
)

// field is a value sampled evenly over the patch, for what changes too slowly to work out for every texel.
type field struct {
	n    int
	v    []float32
	w, d float64
}

func (g *Ground) field(n int, f func(x, z float64) float64) *field {
	t := &field{n: n, v: make([]float32, n*n), w: g.o.Width, d: g.o.Depth}
	rows(n, func(j int) {
		for i := range n {
			t.v[j*n+i] = float32(f((float64(i)/float64(n-1)-0.5)*g.o.Width, (float64(j)/float64(n-1)-0.5)*g.o.Depth))
		}
	})
	return t
}

func (f *field) at(x, z float64) float64 {
	n := float64(f.n - 1)
	u, v := clamp01(x/f.w+0.5)*n, clamp01(z/f.d+0.5)*n
	i, j := min(int(u), f.n-2), min(int(v), f.n-2)
	u, v = u-float64(i), v-float64(j)
	k := j*f.n + i
	return mix(mix(float64(f.v[k]), float64(f.v[k+1]), u), mix(float64(f.v[k+f.n]), float64(f.v[k+f.n+1]), u), v)
}

// tone is how sunlit the grass at x, z looks, from 0 to 1, in drifts of several sizes.
func (g *Ground) tone(x, z float64) float64 {
	side := min(g.o.Width, g.o.Depth)
	return 0.5 + 0.42*fbm(x*4/side, z*4/side, 2, g.seed+21) + 0.3*fbm(x*1.3, z*1.3, 2, g.seed+22)
}

// parch is how dry the grass at x, z is.
func (g *Ground) parch(x, z float64) float64 {
	side := min(g.o.Width, g.o.Depth)
	return g.b.parched * 2.6 * smooth(0.02, 0.5, fbm(x*3.1/side+7, z*3.1/side, 3, g.seed+23)+0.25*noise(x*1.7, z*1.7, g.seed+24))
}

// turf is the colour of the grass at x, z.
func (g *Ground) turf(x, z float64) rgb {
	return blend(ramp(g.b.grass, g.tone(x, z)), g.b.dry, min(0.8, g.parch(x, z)))
}

// canvas is the picture of the ground being painted: colour in sRGB, and the height in metres of what lies on top, against which everything painted is tested.
type canvas struct {
	n      int
	sx, sz float64
	c      []float32
	h      []float32
	rough  []uint8
}

// put paints one texel unless something higher lies there.
func (c *canvas) put(i, j int, h float64, col rgb, rough float64) {
	if i < 0 || j < 0 || i >= c.n || j >= c.n {
		return
	}
	k := j*c.n + i
	if float32(h) <= c.h[k] {
		return
	}
	c.h[k] = float32(h)
	c.c[3*k], c.c[3*k+1], c.c[3*k+2] = float32(col[0]), float32(col[1]), float32(col[2])
	c.rough[k] = uint8(255*clamp01(rough) + 0.5)
}

// oval paints a round lump, or a leaf when it comes to two points, of the given half sides in metres.
func (c *canvas) oval(x, z, a, l, w, h, dome float64, leaf bool, col rgb, rough float64) {
	sin, cos := math.Sincos(a)
	r := max(l, w)
	i0, i1 := int((x-r)*c.sx+float64(c.n)/2), int((x+r)*c.sx+float64(c.n)/2)+1
	j0, j1 := int((z-r)*c.sz+float64(c.n)/2), int((z+r)*c.sz+float64(c.n)/2)+1
	for j := j0; j <= j1; j++ {
		for i := i0; i <= i1; i++ {
			dx, dz := (float64(i)+0.5-float64(c.n)/2)/c.sx-x, (float64(j)+0.5-float64(c.n)/2)/c.sz-z
			u, v := (dx*cos+dz*sin)/l, (dz*cos-dx*sin)/w
			d := u*u + v*v
			if leaf {
				d = math.Abs(u) * math.Abs(u)
				if e := 1 - u*u; e > 0 {
					d = max(d, math.Abs(v)/e)
				} else {
					d = 2
				}
			}
			if d >= 1 {
				continue
			}
			k := 0.78 + 0.3*math.Sqrt(1-d)
			if leaf {
				k = 0.86 + 0.2*math.Abs(v)
				if math.Abs(v) < 0.12 {
					k = 1.15
				}
			}
			c.put(i, j, h+dome*math.Sqrt(1-d), col.times(k), rough)
		}
	}
}

func (g *Ground) paint() {
	n, b := g.o.Texture, &g.b
	c := &canvas{n: n, sx: float64(n) / g.o.Width, sz: float64(n) / g.o.Depth, c: make([]float32, 3*n*n), h: make([]float32, n*n), rough: make([]uint8, n*n)}
	texel := 1 / min(c.sx, c.sz)
	area := g.o.Width * g.o.Depth
	fn := min(n, 768)
	soft := g.o.Edge == "soft"
	worn := g.field(fn, func(x, z float64) float64 {
		w := g.worn(x, z)
		if soft {
			w = max(w, smooth(0.86, 1, g.edgeAt(x, z)+0.1*fbm(x*1.5, z*1.5, 2, g.seed+61)))
		}
		return w
	})
	tone, dry := g.field(fn/2, g.tone), g.field(fn/2, g.parch)
	// touch is the shade where props and stones meet the ground.
	touch := g.field(fn, func(x, z float64) float64 {
		t := 0.75 * smooth(0.028*min(g.o.Width, g.o.Depth), 0, g.fromProps(x, z))
		for _, s := range g.spots {
			if d := math.Hypot(x-s.x, z-s.z); d < 1.7*s.r {
				t = max(t, 0.62*smooth(1.45*s.r, 0.8*s.r, d))
			}
		}
		return t
	})
	// green is how likely a blade grows, which leaves bare patches where the biome covers only part of its ground.
	green := g.field(fn, func(x, z float64) float64 {
		w := g.worn(x, z)
		k := b.cover
		if k < 1 && k > 0.1 {
			k = smooth(0.5-k, 0.95-k, 0.5+0.9*fbm(x*0.8, z*0.8, 3, g.seed+27))
		}
		return k*math.Pow(1-w, 1.5) + 0.025
	})
	speck := func(x, z float64) float64 {
		return 0.55*fbm(x*1.1, z*1.1, 3, g.seed+41) + 0.3*fbm(x*7, z*7, 2, g.seed+42) + 0.22*noise(x*31, z*31, g.seed+43)
	}
	rows(n, func(j int) {
		z := (float64(j)+0.5)/c.sz - g.o.Depth/2
		for i := range n {
			x := (float64(i)+0.5)/c.sx - g.o.Width/2
			w, t := worn.at(x, z), speck(x, z)
			col, h, rough := ramp(b.soil, 0.45+0.85*t), 0.006*t, 0.95
			switch {
			case b.base != nil:
				top := ramp(b.base, 0.6+0.7*t)
				lift := 0.0
				if b.ripple > 0 {
					// Ripples fork and fade as the wind that made them did.
					p := (x*0.55+z)*3.6 + 2.4*fbm(x*0.45, z*0.45, 3, g.seed+44)
					s := math.Sin(2*math.Pi*p) + 0.25*math.Sin(4*math.Pi*p+0.6)
					s *= smooth(-0.35, 0.3, fbm(x*0.5, z*0.5, 2, g.seed+49))
					lift = b.ripple * s * (1 - w)
					top = top.times(1 + 0.045*s)
				} else {
					lift = 0.012 * fbm(x*1.6, z*1.6, 3, g.seed+45)
				}
				k := smooth(0.25, 0.75, w+0.5*t)
				if b.ripple == 0 {
					// Trodden snow keeps patches of white.
					k *= 0.85
				}
				col, h, rough = blend(top, col, k), h+lift, mix(b.rough, 0.93, k)
			default:
				// Between the blades the soil lies in shade.
				under := blend(col.times(0.62), ramp(b.grass, tone.at(x, z)).times(0.6), 0.45)
				if b.moss > 0 {
					m := smooth(0.62-b.moss*0.5, 0.8-b.moss*0.5, 0.5+0.9*fbm(x*1.2, z*1.2, 3, g.seed+46)) * (1 - w)
					fuzz := 0.5*noise(x*55, z*55, g.seed+47) + 0.5*noise(x*24, z*24, g.seed+48)
					moss := blend(hex(0x435a24), hex(0x7d9440), 0.5+0.55*fuzz)
					under, h = blend(col.times(0.85), moss, m), h+m*(0.012+0.006*fuzz)
				}
				col = blend(under, col, smooth(0.15, 0.8, w))
			}
			k := j*n + i
			c.h[k] = float32(h)
			c.c[3*k], c.c[3*k+1], c.c[3*k+2] = float32(col[0]), float32(col[1]), float32(col[2])
			c.rough[k] = uint8(255*rough + 0.5)
		}
	})
	s := source(hash(17, 4, g.seed))
	spot := func() (x, z float64) { return (s.unit() - 0.5) * g.o.Width, (s.unit() - 0.5) * g.o.Depth }
	// Pebbles lie thick in the worn ground.
	for range int(min(22*area, 250000)) {
		x, z := spot()
		if s.unit() > 0.08+worn.at(x, z) {
			continue
		}
		r := max(texel*0.9, 0.006+0.022*math.Pow(s.unit(), 4))
		col := blend(ramp(b.stone, s.unit()), ramp(b.soil, 0.6), 0.3).times(s.between(0.85, 1.1))
		c.oval(x, z, s.unit()*math.Pi, r, r*s.between(0.6, 0.95), 0.004, r*0.5, false, col, 0.85)
	}
	// Blades lie over one another, most of them along the drift they grow in.
	length, width := max(b.blade, 5*texel), max(0.0065, texel)
	if b.cover > 0 {
		for range int(min(2.6*area/(length*width), 2.5e6)) {
			x, z := spot()
			if s.unit() > green.at(x, z) {
				continue
			}
			t := tone.at(x, z) + s.between(-0.2, 0.2)
			col := blend(ramp(b.grass, t), b.dry, min(0.85, dry.at(x, z)*s.between(0.4, 1.5))).times(s.between(0.9, 1.1))
			a := 2.6*fbm(x*0.7, z*0.7, 1, g.seed+51)*math.Pi + s.between(-1.3, 1.3)
			sin, cos := math.Sincos(a)
			l, h, bend := length*s.between(0.6, 1.25), s.between(0.006, 0.034), s.between(-0.5, 0.5)
			steps := int(l/texel*1.25) + 1
			for k := range steps + 1 {
				t := float64(k) / float64(steps)
				r := l * (t - 0.5)
				q := bend * l * t * t
				lift := h + 0.008*math.Sin(math.Pi*t)
				// What lies deep lies in shade.
				shade := 0.66 + 0.40*smooth(0.004, 0.04, lift) + 0.08*t
				px, pz := (x+r*cos-q*sin)*c.sx+float64(n)/2, (z+r*sin+q*cos)*c.sz+float64(n)/2
				c.put(int(px), int(pz), lift, col.times(shade), b.rough)
				if t < 0.7 && width > 1.2*texel {
					c.put(int(px-sin), int(pz+cos), lift-0.001, col.times(shade*0.94), b.rough)
				}
			}
		}
	}
	if len(b.litter) > 0 {
		heaps := g.field(fn, func(x, z float64) float64 {
			return smooth(-0.35, 0.35, fbm(x*0.7, z*0.7, 2, g.seed+31)) * (1 - 0.75*g.worn(x, z))
		})
		l := max(0.03, 2.2*texel)
		for range int(min(1.5*b.fallen*area/(l*l*1.1), 700000)) {
			x, z := spot()
			if s.unit() > heaps.at(x, z) {
				continue
			}
			col := b.litter[s.next()%uint64(len(b.litter))].times(s.between(0.72, 1.12))
			q := l * s.between(0.7, 1.25)
			c.oval(x, z, s.unit()*math.Pi, q, q*s.between(0.42, 0.6), s.between(0.018, 0.045), 0.004, true, col, 0.85)
		}
	}
	g.Color = image.NewRGBA(image.Rect(0, 0, n, n))
	rows(n, func(j int) {
		z := (float64(j)+0.5)/c.sz - g.o.Depth/2
		for i := range n {
			x := (float64(i)+0.5)/c.sx - g.o.Width/2
			shade := 1 - 0.5*touch.at(x, z)
			k := j*n + i
			for q := range 3 {
				g.Color.Pix[4*k+q] = uint8(255*clamp01(float64(c.c[3*k+q])*shade) + 0.5)
			}
			g.Color.Pix[4*k+3] = 255
		}
	})
	g.Normal, g.ORM = c.maps(n/2, 0.22), nil
	m := n / 4
	g.ORM = image.NewRGBA(image.Rect(0, 0, m, m))
	rows(m, func(j int) {
		for i := range m {
			sum, rough := 0.0, 0.0
			for y := range 4 {
				for x := range 4 {
					k := (4*j+y)*n + 4*i + x
					sum, rough = sum+float64(c.h[k]), rough+float64(c.rough[k])
				}
			}
			p := g.ORM.Pix[4*(j*m+i):]
			p[0], p[1], p[2], p[3] = uint8(255*clamp01(0.8+4*sum/16)), uint8(rough/16+0.5), 0, 255
		}
	})
}

// maps returns the normal map of the canvas's heights with sides of n texels, its slopes scaled by strength.
func (c *canvas) maps(n int, strength float64) *image.RGBA {
	f := c.n / n
	low := make([]float64, n*n)
	rows(n, func(j int) {
		for i := range n {
			for y := range f {
				for x := range f {
					low[j*n+i] += float64(c.h[(f*j+y)*c.n+f*i+x])
				}
			}
			low[j*n+i] /= float64(f * f)
		}
	})
	return slopes(low, n, n, c.sx/float64(f)*strength, c.sz/float64(f)*strength)
}

// slopes turns heights in metres into a normal map; sx and sy are the texels in a metre.
func slopes(h []float64, w, d int, sx, sy float64) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, d))
	rows(d, func(j int) {
		for i := range w {
			at := func(i, j int) float64 { return h[min(max(j, 0), d-1)*w+min(max(i, 0), w-1)] }
			// Green points up the picture, against Z.
			v := normalize(vec3{-(at(i+1, j) - at(i-1, j)) / 2 * sx, (at(i, j+1) - at(i, j-1)) / 2 * sy, 1})
			p := out.Pix[4*(j*w+i):]
			for q := range v {
				p[q] = uint8(127.5 + 127.5*v[q] + 0.5)
			}
			p[3] = 255
		}
	})
	return out
}

// paintSides paints the cut soil for a run of length metres and a depth of depth metres: turf, dark topsoil and paler subsoil with stones and roots.
func (g *Ground) paintSides(length, depth float64) {
	const w, h = 2048, 256
	b := &g.b
	c := &canvas{n: w, c: make([]float32, 3*w*h), h: make([]float32, w*h), rough: make([]uint8, w*h)}
	top := 0.03
	switch {
	case b.base != nil && b.ripple == 0:
		top = 0.12
	case b.base != nil:
		top = 0.3
	}
	top = min(top, 0.4*depth)
	low := make([]float64, w*h)
	rows(h, func(j int) {
		y := (float64(j) + 0.5) / h * depth
		for i := range w {
			x := (float64(i) + 0.5) / w * length
			t := 0.6*fbm(x*1.1, y*7, 3, g.seed+71) + 0.4*fbm(x*8, y*14, 3, g.seed+72)
			grain := noise(x*40, y*40, g.seed+73)
			// Dark topsoil gives way to paler ground below.
			d := smooth(0.04, 0.32, y-top+0.12*fbm(x*0.8, 3, 2, g.seed+74))
			col := blend(ramp(b.soil, 0.12+0.35*t), ramp(b.soil, 0.62+0.5*t), d).times(1 + 0.08*grain)
			lift := 0.01*t + 0.003*grain
			edge := top * (1 + 0.5*fbm(x*1.6, 1, 2, g.seed+75))
			if b.base == nil {
				edge = top * (1 + 0.7*fbm(x*6, 1, 3, g.seed+75) + 0.5*noise(x*28, 5, g.seed+76))
			}
			if y < edge {
				lift += 0.012
				if b.base != nil {
					col = ramp(b.base, 0.45+0.6*t-0.35*y/top)
				} else {
					col = blend(ramp(b.grass, 0.35+0.7*noise(x*60, y*6, g.seed+77)), b.dry, 0.25).times(1 - 0.35*y/top)
				}
			}
			k := j*w + i
			low[k] = lift
			c.c[3*k], c.c[3*k+1], c.c[3*k+2] = float32(col[0]), float32(col[1]), float32(col[2])
		}
	})
	s := source(hash(29, 8, g.seed))
	for range int(length * depth * 34) {
		x, y := s.unit()*length, s.between(top+0.04, depth)
		r := 0.012 + 0.04*math.Pow(s.unit(), 3)
		l, q := r*s.between(0.9, 1.5), r*s.between(0.6, 0.9)
		col := blend(ramp(b.stone, s.unit()), ramp(b.soil, 0.6), 0.35)
		for j := int((y - q) / depth * h); j <= int((y+q)/depth*h); j++ {
			for i := int((x - l) / length * w); i <= int((x+l)/length*w); i++ {
				u, v := ((float64(i)+0.5)/w*length-x)/l, ((float64(j)+0.5)/h*depth-y)/q
				if e := u*u + v*v; e < 1 && i >= 0 && i < w && j >= 0 && j < h {
					k := j*w + i
					low[k] = 0.012 + 0.6*q*math.Sqrt(1-e)
					// The upper half catches the light.
					m := col.times(0.8 + 0.22*math.Sqrt(1-e) - 0.12*v)
					c.c[3*k], c.c[3*k+1], c.c[3*k+2] = float32(m[0]), float32(m[1]), float32(m[2])
				}
			}
		}
	}
	g.SideColor = image.NewRGBA(image.Rect(0, 0, w, h))
	for k := range w * h {
		for q := range 3 {
			g.SideColor.Pix[4*k+q] = uint8(255*clamp01(float64(c.c[3*k+q])) + 0.5)
		}
		g.SideColor.Pix[4*k+3] = 255
	}
	g.SideNormal = slopes(low, w, h, w/length*0.8, h/depth*0.8)
}
