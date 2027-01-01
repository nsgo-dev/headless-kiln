package sceneboids

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Spray, foam and bubbles follow Ihmsen, Akinci, Akinci and Teschner, "Unified Spray, Foam and Air Bubbles for Particle-Based Fluids" (2012). They are made where liquid traps air, particles closing in on each other near the surface, and where a wave's crest breaks, the surface curving sharply as it moves outward, each more the more energy the liquid has there, and move after the simulation with the liquid's velocity at each frame. How much liquid is round one says what it is: spray flies, foam rides the surface and decays, bubbles rise. The paper's sums over a particle's neighbours are averages here, and its limits shares of the speed liquid falls at through its domain, so the same scene foams alike at any resolution and size.
const (
	// A frame makes trappedRate and crestRate of them a second for each particle of liquid on a grid of foamGrid cells where the potentials are full.
	trappedRate = 36
	crestRate   = 48
	foamGrid    = 64
	// Potentials rise from 0 to 1 between these limits: of the speed particles close in at, of the surface's curvature in cells, and of the speed behind them.
	trappedMin, trappedMax = 0.11, 0.3
	crestMin, crestMax     = 0.35, 1.2
	energyMin, energyMax   = 0.35, 0.8
	// crestAhead is the cosine of the angle to the surface's normal within which a crest moves outward.
	crestAhead = 0.6
	// With less than sprayFill of the density of liquid round it one is spray, with more than bubbleFill a bubble: 6 and 20 neighbours of the paper's 33.
	sprayFill, bubbleFill = 0.18, 0.6
	// bubbleRise is how fast bubbles rise and foamLife how long foam lasts, of the speed liquid falls at and the time that takes.
	bubbleRise                  = 0.12
	foamLifeShort, foamLifeLong = 4, 16
	// foamRadius is the radius of the typical one, as a share of a cell of a grid of foamGrid cells.
	foamRadius = 0.14
	// foamMost is how many there may be for each cell of the resolution: the closer, the fewer a frame adds. They take up most of the file.
	foamMost = 190
	// A liquid stiller than foamStill or as thick as foamThick, in metres a second and as a Reynolds number, holds its surface together and does not foam; it does in full from foamFull and foamThin on.
	foamStill, foamFull = 0.2, 0.6
	foamThick, foamThin = 3000, 30000
	// foamChunk is how many one mesh holds; whole ones share their indices and normals in the file.
	foamChunk = 2048
)

// Kinds of foam, by how much liquid is round it.
const (
	sprayKind = iota
	foamKind
	bubbleKind
)

// foamBit is one piece of spray, foam or air.
type foamBit struct {
	pos, vel [3]float64
	// life is the seconds of foam it has left and size its radius in metres.
	life, size float64
	kind       uint8
	// landed is set once spray touches a wall or an obstacle, where it dries up.
	landed bool
}

// liquidFlow is how the liquid moves at the end of a frame: its velocity on the faces and how full each cell is.
type liquidFlow struct {
	face [3][]float32
	fill []float32
}

// whitewater is the spray, foam and bubbles of a liquid.
type whitewater struct {
	bits     []foamBit
	was, now *liquidFlow
	// speed is the speed liquid falls at through the domain, time how long that takes, radius the typical size and amount how much there is.
	speed, time, radius, amount float64
	most                        int
	up                          [3]float64
	frame                       int
}

// newWhitewater is the whitewater of s, nil when its liquid makes none.
func newWhitewater(s *liquidSim) *whitewater {
	g := s.opts.Gravity
	pull := math.Sqrt(g[0]*g[0] + g[1]*g[1] + g[2]*g[2])
	size := s.h * math.Cbrt(float64(s.nx)*float64(s.ny)*float64(s.nz))
	w := &whitewater{speed: math.Sqrt(max(pull, 1) * size), up: [3]float64{0, 1, 0}}
	w.time = size / w.speed
	if pull > 0 {
		w.up = [3]float64{-g[0] / pull, -g[1] / pull, -g[2] / pull}
	}
	side := s.h * float64(max(s.nx, s.ny, s.nz))
	w.radius = foamRadius * side / foamGrid * math.Sqrt(foamGrid/float64(s.opts.Resolution))
	w.amount = s.opts.Foam * potential(w.speed, foamStill, foamFull)
	w.most = int(float64(foamMost*s.opts.Resolution) * max(1, s.opts.Foam))
	if s.opts.Viscosity > 0 {
		w.amount *= potential(math.Log(w.speed*size/s.opts.Viscosity), math.Log(foamThick), math.Log(foamThin))
	}
	if w.amount <= 0 {
		return nil
	}
	return w
}

// potential is how far v is from lo to hi, from 0 to 1.
func potential(v, lo, hi float64) float64 { return min(max((v-lo)/(hi-lo), 0), 1) }

// foamRand is a number in [0, 1) for draw number of particle i in a frame.
func foamRand(seed int64, frame, i, draw int) float64 {
	x := uint64(seed)*0x9e3779b97f4a7c15 + uint64(frame)*0xbf58476d1ce4e5b9 + uint64(i)*0x94d049bb133111eb + uint64(draw)*0xd6e8feb86659fd93
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) / (1 << 53)
}

// advance moves the whitewater to the end of the frame s has just stepped and Surface has meshed, dt after the last one, and adds what the frame makes.
func (w *whitewater) advance(s *liquidSim, dt float64) {
	s.sortParticles()
	if s.gpu != nil || w.frame == 0 {
		s.particlesToGrid()
		s.enforceBoundaries()
		s.extrapolate()
	}
	w.was, w.now = w.now, s.flow(w.was)
	if w.frame > 0 {
		parallelBlocks(len(w.bits), 1024, func(_, lo, hi int) {
			for i := lo; i < hi; i++ {
				w.move(s, &w.bits[i], dt)
			}
		})
		kept := w.bits[:0]
		for _, b := range w.bits {
			if b.life > 0 {
				kept = append(kept, b)
			}
		}
		made := w.made(s, dt)
		if room := w.most - len(kept); len(made) > room {
			made = thinned(made, max(room, 0), s.opts.Seed, w.frame)
		}
		w.bits = append(kept, made...)
	}
	w.frame++
}

// flow records how the liquid of s moves, into f when it is not nil.
func (s *liquidSim) flow(f *liquidFlow) *liquidFlow {
	if f == nil {
		f = &liquidFlow{fill: make([]float32, len(s.count))}
		for c, v := range [3][]float64{s.u, s.v, s.w} {
			f.face[c] = make([]float32, len(v))
		}
	}
	for c, v := range [3][]float64{s.u, s.v, s.w} {
		parallelBlocks(len(v), pressureBlock, func(_, lo, hi int) {
			for i := lo; i < hi; i++ {
				f.face[c][i] = float32(v[i])
			}
		})
	}
	share := func(c int) float32 { return min(float32(s.count[c])/liquidParticlesPerCell, 1) }
	parallelBlocks(s.nz, 1, func(_, k, _ int) {
		for j := range s.ny {
			for i := range s.nx {
				c := s.Cell(i, j, k)
				f.fill[c] = share(c)
				if !s.solid[c] {
					continue
				}
				// An obstacle is as full as the fullest cell beside it, so liquid against it is not taken for a spray.
				for _, d := range [6][3]int{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}} {
					if x, y, z := i+d[0], j+d[1], k+d[2]; x >= 0 && y >= 0 && z >= 0 && x < s.nx && y < s.ny && z < s.nz {
						f.fill[c] = max(f.fill[c], share(s.Cell(x, y, z)))
					}
				}
			}
		}
	})
	return f
}

// mixed interpolates between the eight of v round grid position g, v's points off from the corner of the domain and n along each axis.
func mixed(v []float32, n [3]int, off, g [3]float64) float64 {
	var i [3]int
	var t [3]float64
	for c := range 3 {
		x := min(max(g[c]-off[c], 0), float64(n[c]-1))
		i[c] = min(int(x), n[c]-2)
		t[c] = x - float64(i[c])
	}
	row, layer := n[0], n[0]*n[1]
	at := i[0] + row*i[1] + layer*i[2]
	mix := func(at int) float64 { return float64(v[at]) + t[0]*(float64(v[at+1])-float64(v[at])) }
	a, b := mix(at), mix(at+layer)
	a += t[1] * (mix(at+row) - a)
	b += t[1] * (mix(at+layer+row) - b)
	return a + t[2]*(b-a)
}

// flowAt is the liquid's velocity and how full it is at p, the share t of the way from the last frame to this one.
func (w *whitewater) flowAt(s *liquidSim, p [3]float64, t float64) (v [3]float64, fill float64) {
	g := s.gridPoint(p)
	half := [3]float64{0.5, 0.5, 0.5}
	between := func(a, b []float32, n [3]int, off [3]float64) float64 {
		x := mixed(a, n, off, g)
		return x + t*(mixed(b, n, off, g)-x)
	}
	cells := [3]int{s.nx, s.ny, s.nz}
	for c := range 3 {
		n, off := cells, half
		n[c]++
		off[c] = 0
		v[c] = between(w.was.face[c], w.now.face[c], n, off)
	}
	return v, between(w.was.fill, w.now.fill, cells, half)
}

// move takes b through the frame of dt.
func (w *whitewater) move(s *liquidSim, b *foamBit, dt float64) {
	speed := math.Sqrt(b.vel[0]*b.vel[0] + b.vel[1]*b.vel[1] + b.vel[2]*b.vel[2])
	steps := min(max(int(math.Ceil(1.5*speed*dt/s.h)), 2), 12)
	part := dt / float64(steps)
	for i := range steps {
		flow, fill := w.flowAt(s, b.pos, (float64(i)+0.5)/float64(steps))
		switch {
		case fill < sprayFill:
			b.kind = sprayKind
			for c := range 3 {
				b.vel[c] += part * s.opts.Gravity[c]
			}
			if b.landed {
				b.life -= part
			}
		case fill > bubbleFill:
			b.kind, b.landed = bubbleKind, false
			for c := range 3 {
				b.vel[c] = flow[c] + w.up[c]*bubbleRise*w.speed
			}
		default:
			b.kind, b.landed = foamKind, false
			b.vel = flow
			b.life -= part
		}
		old := b.pos
		for c := range 3 {
			b.pos[c] += part * b.vel[c]
		}
		was := b.vel
		s.clampWalls(&b.pos, &b.vel)
		if s.obstacle != nil && s.obstacle.Sample(s, b.pos) < s.h {
			s.pushOut(old, &b.pos, &b.vel, part)
		}
		if b.kind == sprayKind && b.vel != was && !b.landed {
			b.landed = true
			b.life = min(b.life, 0.6*w.time)
		}
	}
	w.settle(s, b)
}

// settle puts foam on the surface as it was meshed, where it floats half out of the liquid.
func (w *whitewater) settle(s *liquidSim, b *foamBit) {
	if b.kind != foamKind {
		return
	}
	d := s.level.at(b.pos)
	if math.Abs(d) > 1.2*s.h {
		return
	}
	n := s.level.slope(b.pos)
	old := b.pos
	for c := range 3 {
		b.pos[c] -= d * n[c]
	}
	s.clampWalls(&b.pos, &b.vel)
	if s.touchesObstacle(b.pos) {
		b.pos = old
	}
}

// airBeside marks the cells with an empty one among the 27 round them.
func (s *liquidSim) airBeside() []bool {
	near := make([]bool, len(s.count))
	for c, n := range s.count {
		near[c] = n == 0 && !s.solid[c]
	}
	size := [3]int{s.nx, s.ny, s.nz}
	for axis, step := range [3]int{1, s.nx, s.nx * s.ny} {
		out := make([]bool, len(near))
		parallelBlocks(s.nz, 1, func(_, k, _ int) {
			for j := range s.ny {
				for i := range s.nx {
					c, x := s.Cell(i, j, k), [3]int{i, j, k}[axis]
					out[c] = near[c] || (x > 0 && near[c-step]) || (x < size[axis]-1 && near[c+step])
				}
			}
		})
		near = out
	}
	return near
}

// made is the whitewater a frame of dt makes.
func (w *whitewater) made(s *liquidSim, dt float64) []foamBit {
	near := s.airBeside()
	start := make([]int32, len(s.count)+1)
	for c, n := range s.count {
		start[c+1] = start[c] + n
	}
	rate := w.amount * dt * foamGrid / float64(s.opts.Resolution) * max(1-float64(len(w.bits))/float64(w.most), 0)
	made := make([][]foamBit, s.ny*s.nz)
	parallelBlocks(len(made), 1, func(row, _, _ int) {
		j, k := row%s.ny, row/s.ny
		for i := range s.nx {
			c := s.Cell(i, j, k)
			if !near[c] {
				continue
			}
			for pi := start[c]; pi < start[c+1]; pi++ {
				made[row] = w.madeAt(s, start, int(pi), [3]int{i, j, k}, rate, made[row])
			}
		}
	})
	n := 0
	for _, m := range made {
		n += len(m)
	}
	out := make([]foamBit, 0, n)
	for _, m := range made {
		out = append(out, m...)
	}
	return out
}

// madeAt appends the whitewater particle pi in cell x makes.
func (w *whitewater) madeAt(s *liquidSim, start []int32, pi int, x [3]int, rate float64, out []foamBit) []foamBit {
	p, v := s.pos[pi], s.vel[pi]
	speed := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	energy := potential(speed*speed, energyMin*energyMin*w.speed*w.speed, energyMax*energyMax*w.speed*w.speed)
	if energy == 0 {
		return out
	}
	trapped := potential(s.closing(start, pi, x), trappedMin*w.speed, trappedMax*w.speed)
	crest, at, normal := 0.0, p, [3]float64{}
	if d := s.level.at(p); math.Abs(d) < 0.7*s.h {
		normal = s.level.slope(p)
		if ahead := (v[0]*normal[0] + v[1]*normal[1] + v[2]*normal[2]) / speed; ahead > crestAhead {
			for c := range 3 {
				at[c] -= d * normal[c]
			}
			crest = potential(s.level.curve(at, 0.6*s.h)*s.h, crestMin, crestMax)
		}
	}
	draw := 0
	random := func() float64 {
		draw++
		return foamRand(s.opts.Seed, w.frame, pi, draw)
	}
	// Two directions across the velocity.
	a := [3]float64{0, 1, 0}
	if math.Abs(v[1]) > 0.8*speed {
		a = [3]float64{1, 0, 0}
	}
	a = crossUnit(v, a)
	b := crossUnit(v, a)
	for source, want := range [2]float64{rate * energy * trapped * trappedRate, rate * energy * crest * crestRate} {
		for range int(want + random()) {
			turn, far := 2*math.Pi*random(), math.Sqrt(random())
			along, pick := random()-0.5, random()
			bit := foamBit{kind: foamKind, life: w.time * (foamLifeShort + (foamLifeLong-foamLifeShort)*math.Max(trapped, crest)*random())}
			// Most are small, a few much larger.
			bit.size = w.radius * (0.55 + 0.9*pick*pick)
			spread, lift := 0.08*speed*far, 0.0
			if source == 1 {
				// What a crest throws off leaves it ahead of the liquid.
				spread, lift = 0.2*speed*far, s.h*(0.2+0.8*random())
				bit.kind = sprayKind
			}
			from := p
			if source == 1 {
				from = at
			}
			for c := range 3 {
				across := math.Cos(turn)*a[c] + math.Sin(turn)*b[c]
				bit.pos[c] = from[c] + 0.6*s.h*far*across + 0.8*s.h*along*v[c]/speed + lift*normal[c]
				bit.vel[c] = v[c] + spread*across
				if source == 1 {
					bit.vel[c] += 0.25 * speed * pick * normal[c]
				}
			}
			s.clampWalls(&bit.pos, &bit.vel)
			if s.touchesObstacle(bit.pos) {
				continue
			}
			w.settle(s, &bit)
			out = append(out, bit)
		}
	}
	return out
}

// crossUnit is the direction across both a and b.
func crossUnit(a, b [3]float64) [3]float64 {
	c := [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	m := math.Sqrt(c[0]*c[0] + c[1]*c[1] + c[2]*c[2])
	if m == 0 {
		return [3]float64{1, 0, 0}
	}
	return [3]float64{c[0] / m, c[1] / m, c[2] / m}
}

// closing is how fast the particles within a cell of particle pi, which lies in cell x, close in on it on average, the paper's trapped air: twice their relative speed when they run into it, nothing when they part.
func (s *liquidSim) closing(start []int32, pi int, x [3]int) float64 {
	p, v := s.pos[pi], s.vel[pi]
	var sum, weight float64
	for k := max(x[2]-1, 0); k <= min(x[2]+1, s.nz-1); k++ {
		for j := max(x[1]-1, 0); j <= min(x[1]+1, s.ny-1); j++ {
			for qi := start[s.Cell(max(x[0]-1, 0), j, k)]; qi < start[s.Cell(min(x[0]+1, s.nx-1), j, k)+1]; qi++ {
				if int(qi) == pi {
					continue
				}
				q, u := s.pos[qi], s.vel[qi]
				d := [3]float64{p[0] - q[0], p[1] - q[1], p[2] - q[2]}
				r2 := d[0]*d[0] + d[1]*d[1] + d[2]*d[2]
				if r2 >= s.h*s.h || r2 == 0 {
					continue
				}
				r := math.Sqrt(r2)
				e := [3]float64{v[0] - u[0], v[1] - u[1], v[2] - u[2]}
				w := 1 - r/s.h
				sum += w * (math.Sqrt(e[0]*e[0]+e[1]*e[1]+e[2]*e[2]) - (e[0]*d[0]+e[1]*d[1]+e[2]*d[2])/r)
				weight += w
			}
		}
	}
	// A lone drop or two close in on nothing.
	if weight < 1 {
		return 0
	}
	return sum / weight
}

// curve is the surface's curvature at p on it, the sum of its two principal ones, from the distance e away: positive where the liquid bulges.
func (l *liquidLevel) curve(p [3]float64, e float64) float64 {
	sum := -6 * l.at(p)
	for c := range 3 {
		for _, side := range [2]float64{-e, e} {
			q := p
			q[c] += side
			sum += l.at(q)
		}
	}
	return sum / (e * e)
}

// kinds counts the spray, foam and bubbles.
func (w *whitewater) kinds() (n [3]int) {
	for _, b := range w.bits {
		n[b.kind]++
	}
	return n
}

// foamTurns are the octahedra the whitewater is drawn as, turned this way and that so that they read as drops rather than as diamonds.
const foamTurns = 32

// meshes draws the whitewater as little octahedra, foamChunk to a mesh. Their normals lean up, so a patch of foam is as bright as the light it scatters instead of speckled with the shadows of its bubbles.
func (w *whitewater) meshes() []render3d.Mesh {
	faces := [24]uint32{0, 2, 4, 2, 1, 4, 1, 3, 4, 3, 0, 4, 2, 0, 5, 1, 2, 5, 3, 1, 5, 0, 3, 5}
	up := math3d.Vec3{X: float32(w.up[0]), Y: float32(w.up[1]), Z: float32(w.up[2])}
	var corners, normals [foamTurns][6]math3d.Vec3
	for t := range corners {
		a := crossUnit([3]float64{foamRand(0, 0, t, 0) - 0.5, foamRand(0, 0, t, 1) - 0.5, foamRand(0, 0, t, 2) - 0.5}, [3]float64{foamRand(0, 0, t, 3) - 0.5, foamRand(0, 0, t, 4) - 0.5, foamRand(0, 0, t, 5) - 0.5})
		b := crossUnit(a, [3]float64{a[1], a[2], -a[0]})
		for axis, v := range [3][3]float64{a, b, crossUnit(a, b)} {
			p := math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
			corners[t][2*axis], corners[t][2*axis+1] = p, p.Neg()
		}
		for i, c := range corners[t] {
			normals[t][i] = c.Scale(0.6).Add(up.Scale(0.8)).Norm()
		}
	}
	var out []render3d.Mesh
	for from := 0; from < len(w.bits); from += foamChunk {
		bits := w.bits[from:min(from+foamChunk, len(w.bits))]
		m := render3d.Mesh{Positions: make([]math3d.Vec3, 0, 6*len(bits)), Normals: make([]math3d.Vec3, 0, 6*len(bits)), Indices: make([]uint32, 0, 24*len(bits))}
		for i, b := range bits {
			p := math3d.Vec3{X: float32(b.pos[0]), Y: float32(b.pos[1]), Z: float32(b.pos[2])}
			// It shrinks away at the end of its life.
			r := float32(b.size * min(1, 0.15+b.life/(1.5*w.time)))
			for _, c := range corners[i%foamTurns] {
				m.Positions = append(m.Positions, p.Add(c.Scale(r)))
			}
			m.Normals = append(m.Normals, normals[i%foamTurns][:]...)
			for _, v := range faces {
				m.Indices = append(m.Indices, uint32(6*i)+v)
			}
		}
		out = append(out, m)
	}
	return out
}

// thinned leaves about room of bits, drawn at random.
func thinned(bits []foamBit, room int, seed int64, frame int) []foamBit {
	share := float64(room) / float64(len(bits))
	out := bits[:0]
	for i, b := range bits {
		if foamRand(seed, frame, i, -1) < share {
			out = append(out, b)
		}
	}
	return out
}
