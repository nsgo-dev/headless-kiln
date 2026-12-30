package groundpatch

import (
	"math"
	"runtime"
	"sync"
)

// rows runs f for every row from 0 to n on all cores.
func rows(n int, f func(j int)) {
	var wg sync.WaitGroup
	next := make(chan int, n)
	for j := range n {
		next <- j
	}
	close(next)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for j := range next {
				f(j)
			}
		})
	}
	wg.Wait()
}

// most is how many of one kind of thing a patch holds, so that a wide one stays light.
const most = 2600

// spot is a place something stands at, with the radius it takes up.
type spot struct{ x, z, r float64 }

type grower struct {
	*Ground
	stones []spot
}

func (g *Ground) scatter() error {
	w := &grower{Ground: g}
	if err := w.strewStones(); err != nil {
		return err
	}
	w.growGrass()
	w.growFerns()
	w.growFlowers()
	w.dropLeaves()
	w.dropTwigs()
	g.spots = w.stones
	return nil
}

// places tries even random spots, density of them a square metre times what keep says of each, and calls put for those that stay.
func (g *grower) places(density float64, salt uint64, keep func(x, z float64) float64, put func(s *source, x, z, y float64)) {
	area := g.o.Width * g.o.Depth
	n := math.Min(density*area, most)
	if n < 1e-6 {
		return
	}
	// A jittered grid keeps them apart as a random draw would not.
	cell := math.Sqrt(area / math.Max(n, 1))
	nx, nz := int(math.Ceil(g.o.Width/cell)), int(math.Ceil(g.o.Depth/cell))
	for j := range nz {
		for i := range nx {
			s := source(hash(int64(i), int64(j), g.seed+salt))
			x, z := (float64(i)+s.between(0.02, 0.98))*cell-g.o.Width/2, (float64(j)+s.between(0.02, 0.98))*cell-g.o.Depth/2
			if s.unit() >= keep(x, z) || g.edgeAt(x, z) > 0.965 {
				continue
			}
			if y, ok := g.Height(x, z); ok {
				put(&s, x, z, y)
			}
		}
	}
}

// edgeAt is about how near x, z is to the edge, 1 being on it.
func (g *Ground) edgeAt(x, z float64) float64 {
	u, v := 2*x/g.o.Width, 2*z/g.o.Depth
	k := 9.0
	if g.o.Edge == "soft" {
		k = 3
	}
	e := math.Pow(math.Pow(math.Abs(u), k)+math.Pow(math.Abs(v), k), 1/k)
	if g.o.Edge == "soft" {
		e *= 1.12
	}
	return e
}

// fromProps is how far x, z lies outside the nearest prop.
func (g *Ground) fromProps(x, z float64) float64 {
	d := math.Inf(1)
	for i := range g.props {
		d = min(d, g.props[i].outside(x, z))
	}
	return d
}

func (g *grower) fromStones(x, z float64) float64 {
	d := math.Inf(1)
	for _, s := range g.stones {
		d = min(d, math.Hypot(x-s.x, z-s.z)-s.r)
	}
	return d
}

func (m *Mesh) add(o Mesh) {
	base := uint32(len(m.Positions))
	m.Positions, m.Normals, m.UVs, m.Colors = append(m.Positions, o.Positions...), append(m.Normals, o.Normals...), append(m.UVs, o.UVs...), append(m.Colors, o.Colors...)
	for _, i := range o.Indices {
		m.Indices = append(m.Indices, base+i)
	}
}

func (m *Mesh) vertex(p, n vec3, uv vec2, c vec3) uint32 {
	m.Positions, m.Normals, m.UVs, m.Colors = append(m.Positions, p), append(m.Normals, n), append(m.UVs, uv), append(m.Colors, c)
	return uint32(len(m.Positions) - 1)
}

func scaled(c vec3, k float64) vec3 { return vec3{c[0] * k, c[1] * k, c[2] * k} }

// strewStones lays a few large stones away from the worn ground, smaller ones beside them and pebbles anywhere.
func (g *grower) strewStones() error {
	b, side := &g.b, min(g.o.Width, g.o.Depth)
	total := min(b.stones*g.o.Stones*g.o.Width*g.o.Depth, 160)
	if total < 0.5 || g.o.Stone == nil {
		return nil
	}
	// A few shapes are enough: turned and stretched, no two stones look alike.
	var large, small [4]Mesh
	for i := range large {
		var err error
		if large[i], err = g.o.Stone(g.o.Seed*31+int64(i)+1, 3); err != nil {
			return err
		}
		if small[i], err = g.o.Stone(g.o.Seed*31+int64(i)+11, 2); err != nil {
			return err
		}
	}
	s := source(hash(3, 5, g.seed))
	grow := math.Pow(side/12, 0.35)
	lay := func(x, z, r float64, shape *Mesh) bool {
		if g.edgeAt(x, z) > 0.93 || g.fromProps(x, z) < 1.1*r || g.fromStones(x, z) < 0.75*r {
			return false
		}
		low := math.Inf(1)
		for k := range 8 {
			a := float64(k) * math.Pi / 4
			y, ok := g.Height(x+0.8*r*math.Cos(a), z+0.8*r*math.Sin(a))
			if !ok {
				return false
			}
			low = min(low, y)
		}
		turn := s.unit() * 2 * math.Pi
		g.Stones.add(g.dress(shape, x, low-r*s.between(0.1, 0.22), z, vec3{r * s.between(0.9, 1.15), r * s.between(0.75, 1.1), r * s.between(0.8, 1)}, turn, uint64(s.next())))
		g.stones = append(g.stones, spot{x, z, r})
		g.Placed["stones"]++
		return true
	}
	near := func(x, z float64) bool { return g.fromWorn(x, z) < 0.25 }
	big := max(1, int(math.Round(total*0.2)))
	for range 40 * big {
		if big == 0 {
			break
		}
		x, z, r := (s.unit()-0.5)*g.o.Width, (s.unit()-0.5)*g.o.Depth, grow*s.between(0.26, 0.5)
		// Large stones gather towards the edges, where they frame what stands in the middle.
		// On a large ground even the large stones are small in the picture, and a quarter of the triangles shows them as well.
		shapes := &small
		if r > 0.03*side {
			shapes = &large
		}
		if near(x, z) || s.unit() > smooth(0.1, 0.8, math.Hypot(2*x/g.o.Width, 2*z/g.o.Depth)) || !lay(x, z, r, &shapes[s.next()%4]) {
			continue
		}
		big--
		for range 1 + s.next()%3 {
			a, q := s.unit()*2*math.Pi, r*s.between(0.22, 0.5)
			d := r + q*s.between(0.7, 1.7)
			if px, pz := x+d*math.Cos(a), z+d*math.Sin(a); !near(px, pz) {
				lay(px, pz, q, &small[s.next()%4])
			}
		}
	}
	for range 4 * int(total) {
		if float64(g.Placed["stones"]) >= total {
			break
		}
		x, z := (s.unit()-0.5)*g.o.Width, (s.unit()-0.5)*g.o.Depth
		// Feet kick the pebbles out of a path, to its edges.
		if d := g.fromWorn(x, z); d < 0 && s.unit() < 0.85 {
			continue
		}
		lay(x, z, grow*s.between(0.045, 0.13), &small[s.next()%4])
	}
	return nil
}

// dress stands a stone at x, y, z and colours it: weathered patches, moss or snow on top, dark where it meets the ground.
func (g *grower) dress(shape *Mesh, x, y, z float64, size vec3, turn float64, salt uint64) Mesh {
	out := Mesh{Indices: shape.Indices, UVs: shape.UVs}
	sin, cos := math.Sincos(turn)
	if len(out.UVs) != len(shape.Positions) {
		out.UVs = make([]vec2, len(shape.Positions))
	}
	tint := float64(salt&0xffff) / 65535
	for i, p := range shape.Positions {
		p = vec3{p[0] * size[0], p[1] * size[1], p[2] * size[2]}
		p = vec3{p[0]*cos + p[2]*sin, p[1], p[2]*cos - p[0]*sin}
		n := shape.Normals[i]
		n = normalize(vec3{n[0] / size[0], n[1] / size[1], n[2] / size[2]})
		n = vec3{n[0]*cos + n[2]*sin, n[1], n[2]*cos - n[0]*sin}
		q := vec3{p[0] + x, p[1] + y, p[2] + z}
		// Three planes of noise stand in for a solid one.
		f := 3.2 / size[0]
		v := (fbm(p[0]*f, p[1]*f, 3, salt) + fbm(p[2]*f, p[1]*f+9, 3, salt+1) + fbm(p[0]*f+5, p[2]*f, 3, salt+2)) / 3
		c := ramp(g.b.stone, 0.3+0.35*tint+1.1*v)
		if t := smooth(0.62, 0.3, n[1]-0.55+g.b.capped*0.42+0.9*v); g.b.capped > 0 && t < 1 {
			c = blend(g.b.cap.times(0.92+0.25*(v+0.3)), c, t)
		}
		over := q[1]
		if h, ok := g.Height(q[0], q[2]); ok {
			over -= h
		}
		out.Positions, out.Normals = append(out.Positions, q), append(out.Normals, n)
		out.Colors = append(out.Colors, scaled(linear(c), mix(0.58, 1, smooth(-0.02, 0.35*size[1], over))))
	}
	return out
}

// strip adds a blade from root that leaves along dir, bends down by droop and narrows to a point.
func (m *Mesh) strip(root, dir vec3, length, width, droop float64, low, high vec3, segments int) {
	d := normalize(dir)
	side := normalize(cross(d, vec3{0, 1, 0}))
	if math.Abs(d[1]) > 0.999 {
		side = vec3{1, 0, 0}
	}
	at := root
	step := length / float64(segments)
	first := uint32(len(m.Positions))
	for k := range segments + 1 {
		t := float64(k) / float64(segments)
		// Blades take their light from above as the ground does, or half of them would turn black.
		n := normalize(vec3{0.45 * d[0], 1, 0.45 * d[2]})
		c := vec3{mix(low[0], high[0], t), mix(low[1], high[1], t), mix(low[2], high[2], t)}
		if k == segments {
			m.vertex(at, n, vec2{0.5, 0}, c)
		} else {
			w := width / 2 * (1 - 0.45*t)
			m.vertex(vec3{at[0] - side[0]*w, at[1], at[2] - side[2]*w}, n, vec2{0, 1 - t}, c)
			m.vertex(vec3{at[0] + side[0]*w, at[1], at[2] + side[2]*w}, n, vec2{1, 1 - t}, c)
		}
		at = vec3{at[0] + d[0]*step, at[1] + d[1]*step, at[2] + d[2]*step}
		d = normalize(vec3{d[0], d[1] - droop*step/length*2, d[2]})
	}
	from := len(m.Indices)
	for k := range uint32(segments) {
		a := first + 2*k
		if int(k) == segments-1 {
			m.Indices = append(m.Indices, a, a+1, a+2)
		} else {
			m.Indices = append(m.Indices, a, a+1, a+3, a, a+3, a+2)
		}
	}
	m.back(int(first), from)
}

// thin is how far in metres the two faces of a leaf lie apart, which keeps them from sharing a plane.
const thin = 0.0012

// back gives the open faces added since vertex first and index from a second side a hair behind them. One double-sided face would do for the shape, but its back would be lit from below and so turn black, while both sides of real grass are lit by the sky.
func (m *Mesh) back(first, from int) {
	n := len(m.Positions)
	away := make([]vec3, n-first)
	for t := from; t < len(m.Indices); t += 3 {
		a, b, c := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
		q := normalize(cross(sub(m.Positions[b], m.Positions[a]), sub(m.Positions[c], m.Positions[a])))
		for _, v := range []uint32{a, b, c} {
			for k := range q {
				away[int(v)-first][k] += q[k]
			}
		}
	}
	for v := first; v < n; v++ {
		q, p := normalize(away[v-first]), m.Positions[v]
		under := vec3{-q[0], -q[1], -q[2]}
		m.vertex(vec3{p[0] - q[0]*thin, p[1] - q[1]*thin, p[2] - q[2]*thin}, lean(m.Normals[v], under), vec2{1 - m.UVs[v][0], m.UVs[v][1]}, m.Colors[v])
		m.Normals[v] = lean(m.Normals[v], q)
	}
	for t, end := from, len(m.Indices); t < end; t += 3 {
		d := uint32(n - first)
		m.Indices = append(m.Indices, m.Indices[t]+d, m.Indices[t+2]+d, m.Indices[t+1]+d)
	}
}

// lean turns the normal n no more than it takes to face the side that q points to, so that both sides of a leaf keep as much of the sky's light as they can.
func lean(n, q vec3) vec3 {
	d := n[0]*q[0] + n[1]*q[1] + n[2]*q[2]
	if d >= 0.08 {
		return n
	}
	d -= 0.08
	return normalize(vec3{n[0] - d*q[0], n[1] - d*q[1], n[2] - d*q[2]})
}

// growGrass stands tufts in drifts, thicker where the worn ground ends and beside stones and props.
func (g *grower) growGrass() {
	b := &g.b
	g.places(b.tufts*2.2*g.o.Tufts, 11, func(x, z float64) float64 {
		if g.fromProps(x, z) < 0.05 || g.fromStones(x, z) < -0.02 {
			return 0
		}
		w := g.worn(x, z)
		k := smooth(-0.25, 0.45, fbm(x*0.9, z*0.9, 2, g.seed+401)) * (1 - w) * (1 - w) * 0.75
		if d := g.fromWorn(x, z); d < 0.45 {
			k += 0.5 * (1 - w) * smooth(0.45, 0.1, d)
		}
		k += 0.6 * smooth(0.25, 0, g.fromStones(x, z))
		return k + 0.35*(1-w)*smooth(0.3, 0.05, g.fromProps(x, z))
	}, func(s *source, x, z, y float64) {
		green := g.turf(x, z)
		if s.unit() < 0.16 {
			green = blend(green, b.dry, 0.7)
		}
		low, high := linear(green.times(0.6)), linear(green.times(1.22))
		tall := b.tall * s.between(0.55, 1.35)
		blades := 5 + int(s.next()%5)
		spin := s.unit() * 2 * math.Pi
		for k := range blades {
			a := spin + (float64(k)+s.between(-0.3, 0.3))*2*math.Pi/float64(blades)
			sin, cos := math.Sincos(a)
			out, r := s.between(0.15, 0.85), s.between(0.005, 0.035)
			root := vec3{x + r*cos, y - 0.012, z + r*sin}
			k := s.between(0.88, 1.12)
			g.Grass.strip(root, vec3{out * cos, 1, out * sin}, tall*s.between(0.7, 1.1), s.between(0.01, 0.017)*math.Sqrt(tall/0.15), s.between(0.3, 1), scaled(low, k), scaled(high, k), 2+int(s.next()%2))
		}
		g.Placed["tufts"]++
	})
}

// growFerns stands ferns in loose groups off the worn ground.
func (g *grower) growFerns() {
	g.places(g.b.ferns*3*g.o.Tufts, 13, func(x, z float64) float64 {
		if g.fromProps(x, z) < 0.3 || g.fromStones(x, z) < 0.05 || g.fromWorn(x, z) < 0.3 {
			return 0
		}
		return smooth(-0.1, 0.3, fbm(x*0.45, z*0.45, 2, g.seed+403)) * 0.8
	}, func(s *source, x, z, y float64) {
		fronds, tall := 6+int(s.next()%4), s.between(0.26, 0.42)
		green := blend(hex(0x4c6b2c), hex(0x6d8a3a), s.unit())
		spin := s.unit() * 2 * math.Pi
		for k := range fronds {
			a := spin + (float64(k)+s.between(-0.25, 0.25))*2*math.Pi/float64(fronds)
			sin, cos := math.Sincos(a)
			c := linear(green.times(s.between(0.85, 1.15)))
			d := normalize(vec3{0.75 * cos, 1, 0.75 * sin})
			at := vec3{x, y - 0.01, z}
			across := vec3{-sin, 0, cos}
			first, from := len(g.Grass.Positions), len(g.Grass.Indices)
			const pairs = 9
			for n := range pairs {
				t := float64(n+1) / pairs
				at = vec3{at[0] + d[0]*tall/pairs*1.2, at[1] + d[1]*tall/pairs*1.2, at[2] + d[2]*tall/pairs*1.2}
				d = normalize(vec3{d[0], d[1] - 0.19, d[2]})
				l := tall * 0.42 * math.Sin(math.Pi*math.Pow(t, 0.75)*0.93+0.12)
				up := normalize(vec3{0.3 * cos, 1, 0.3 * sin})
				for _, w := range []float64{-1, 1} {
					tip := vec3{at[0] + w*across[0]*l + d[0]*l*0.45, at[1] + d[1]*l*0.45 - 0.18*l, at[2] + w*across[2]*l + d[2]*l*0.45}
					h := tall / pairs * 0.62
					p := g.Grass.vertex(vec3{at[0] - d[0]*h, at[1] - d[1]*h, at[2] - d[2]*h}, up, vec2{0, 1}, scaled(c, mix(0.5, 0.95, t)))
					q := g.Grass.vertex(vec3{at[0] + d[0]*h, at[1] + d[1]*h, at[2] + d[2]*h}, up, vec2{1, 1}, scaled(c, mix(0.5, 0.95, t)))
					r := g.Grass.vertex(tip, up, vec2{0.5, 0}, scaled(c, mix(0.8, 1.25, t)))
					g.Grass.Indices = append(g.Grass.Indices, p, q, r)
				}
			}
			g.Grass.back(first, from)
		}
		g.Placed["ferns"]++
	})
}

// growFlowers stands small flowers in patches of one colour.
func (g *grower) growFlowers() {
	g.places(g.b.flowers*5*g.o.Flowers, 17, func(x, z float64) float64 {
		if g.fromProps(x, z) < 0.08 || g.fromStones(x, z) < 0.02 || g.worn(x, z) > 0.1 {
			return 0
		}
		return smooth(0.02, 0.38, fbm(x*0.55, z*0.55, 2, g.seed+405)) * 0.75
	}, func(s *source, x, z, y float64) {
		petal, eye := hex(0xf3f0e6), hex(0xe0ac2c)
		switch k := fbm(x*0.3+40, z*0.3, 2, g.seed+406); {
		case k > 0.12:
			petal, eye = hex(0xe9c234), hex(0xb9801c)
		case k < -0.16:
			petal, eye = hex(0x9a7cc4), hex(0xe6cf6a)
		}
		tall, r := s.between(0.09, 0.19), s.between(0.02, 0.03)
		lean := vec3{s.between(-0.25, 0.25), 1, s.between(-0.25, 0.25)}
		stem := linear(hex(0x587634))
		g.Grass.strip(vec3{x, y - 0.01, z}, lean, tall*1.04, 0.006, 0, scaled(stem, 0.6), stem, 1)
		d := normalize(lean)
		c := vec3{x + d[0]*tall, y - 0.01 + d[1]*tall, z + d[2]*tall}
		m, pc, ec := &g.Flowers, linear(petal), linear(eye)
		first, from := len(m.Positions), len(m.Indices)
		spin := s.unit() * 2 * math.Pi
		const petals = 6
		for k := range petals {
			a := spin + float64(k)*2*math.Pi/petals
			at := func(a, r, lift float64) vec3 {
				return vec3{c[0] + r*math.Cos(a), c[1] + lift, c[2] + r*math.Sin(a)}
			}
			up := vec3{0, 1, 0}
			p := m.vertex(at(a, 0, 0), up, vec2{}, scaled(pc, 0.75))
			q := m.vertex(at(a-0.42, r, 0.25*r), up, vec2{}, pc)
			t := m.vertex(at(a+0.42, r, 0.25*r), up, vec2{}, pc)
			m.Indices = append(m.Indices, p, t, q)
			// The eye is a low cone over the petals.
			p = m.vertex(at(a, 0, 0.42*r), up, vec2{}, ec)
			q = m.vertex(at(a, 0.36*r, 0.16*r), up, vec2{}, scaled(ec, 0.7))
			t = m.vertex(at(a+2*math.Pi/petals, 0.36*r, 0.16*r), up, vec2{}, scaled(ec, 0.7))
			m.Indices = append(m.Indices, p, t, q)
		}
		m.back(first, from)
		g.Placed["flowers"]++
	})
}

// dropLeaves strews curled fallen leaves, fewer where feet go.
func (g *grower) dropLeaves() {
	if len(g.b.litter) == 0 {
		return
	}
	g.places(g.b.leaves*1.8*g.o.Tufts, 19, func(x, z float64) float64 {
		if g.fromProps(x, z) < 0.03 || g.fromStones(x, z) < -0.05 {
			return 0
		}
		return (0.15 + 0.85*smooth(-0.2, 0.3, fbm(x*0.7, z*0.7, 2, g.seed+31))) * (1 - 0.6*g.worn(x, z))
	}, func(s *source, x, z, y float64) {
		c := linear(g.b.litter[s.next()%uint64(len(g.b.litter))].times(s.between(0.9, 1.2)))
		l, w := s.between(0.045, 0.08), s.between(0.4, 0.6)
		sin, cos := math.Sincos(s.unit() * 2 * math.Pi)
		curl, tilt := s.between(0.1, 0.45), s.between(-0.25, 0.25)
		at := func(u, v float64) uint32 {
			p := vec3{x + l*(u*cos-v*sin), 0, z + l*(u*sin+v*cos)}
			h, ok := g.Height(p[0], p[2])
			if !ok {
				h = y
			}
			p[1] = h + 0.004 + l*(curl*(math.Abs(v)*1.4+0.5*u*u)+0.5*tilt*(u+0.5))
			return g.Leaves.vertex(p, normalize(vec3{-tilt * cos * 0.4, 1, -tilt * sin * 0.4}), vec2{u + 0.5, v + 0.5}, scaled(c, 1-0.35*math.Abs(u)))
		}
		first, from := len(g.Leaves.Positions), len(g.Leaves.Indices)
		tail, tip := at(-0.5, 0), at(0.5, 0)
		left, right := at(-0.05, -w/2), at(-0.05, w/2)
		mid := at(0, 0)
		m := &g.Leaves
		m.Indices = append(m.Indices, tail, mid, left, mid, tip, left, tail, right, mid, mid, right, tip)
		m.back(first, from)
		g.Placed["leaves"]++
	})
}

// dropTwigs lays thin crooked sticks flat on the ground.
func (g *grower) dropTwigs() {
	g.places(g.b.twigs*1.6*g.o.Tufts, 23, func(x, z float64) float64 {
		if g.fromProps(x, z) < 0.25 || g.fromStones(x, z) < 0.15 {
			return 0
		}
		return 0.6 * (1 - 0.8*g.worn(x, z))
	}, func(s *source, x, z, _ float64) {
		c := linear(blend(hex(0x5a4632), hex(0x86705a), s.unit()))
		l, r := s.between(0.14, 0.42), s.between(0.005, 0.011)
		a := s.unit() * 2 * math.Pi
		const parts, around = 3, 4
		first := uint32(len(g.Leaves.Positions))
		for k := range parts + 1 {
			t := float64(k) / parts
			h, _ := g.Height(x, z)
			q := r * (1 - 0.6*t)
			side := vec3{-math.Sin(a), 0, math.Cos(a)}
			for i := range around {
				sn, cs := math.Sincos(float64(i) * 2 * math.Pi / around)
				n := normalize(vec3{side[0] * cs, sn, side[2] * cs})
				g.Leaves.vertex(vec3{x + n[0]*q, h + 0.6*r + n[1]*q, z + n[2]*q}, n, vec2{t, float64(i) / around}, scaled(c, 0.8+0.3*n[1]))
			}
			if k < parts {
				a += s.between(-0.35, 0.35)
				x, z = x+l/parts*math.Cos(a), z+l/parts*math.Sin(a)
			}
		}
		if _, ok := g.Height(x, z); !ok {
			m := &g.Leaves
			m.Positions, m.Normals, m.UVs, m.Colors = m.Positions[:first], m.Normals[:first], m.UVs[:first], m.Colors[:first]
			return
		}
		for k := range uint32(parts) {
			for i := range uint32(around) {
				p, q := first+k*around+i, first+k*around+(i+1)%around
				g.Leaves.Indices = append(g.Leaves.Indices, p, q+around, q, p, p+around, q+around)
			}
		}
		g.Placed["twigs"]++
	})
}
