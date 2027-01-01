package sceneboids

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// The liquid's surface is Zhu and Bridson's, "Animating Sand as a Fluid" (2005): a point is as far from the liquid as from the weighted average of the particles round it, less their radius, which is level over a level layer of them and closes the sheets they thin out into. The particles are first averaged with their neighbours as in Yu and Turk's "Reconstructing Surfaces of Particle-Based Fluids Using Anisotropic Kernels" (2013), so the surface does not follow their jitter.
const (
	// liquidKernelReach is how far a particle counts, in LiquidSimOptions.ParticleRadius.
	liquidKernelReach = 3.5
	// liquidKernelRadius is how far from the average the surface lies, in kernel reaches: 0.25 is the mean depth of a half ball under the kernel (1-d²)³, and the rest the half cell or so that averaging takes off the top layer.
	liquidKernelRadius = 0.33
	// liquidGapRadius is how far from the nearest particle the surface may lie, in kernel reaches: what keeps the average between two separate bodies of liquid from bridging them.
	liquidGapRadius = 0.55
	// liquidAveraging is how far a particle moves towards the average of its neighbours, less what they move on average, so that the liquid keeps its volume.
	liquidAveraging = 0.9
	// A particle with at most liquidSprayFew neighbours, or whose neighbours' average is liquidSprayFar reaches away as it leaps from the surface, is spray: a round drop of liquidDropRadius ParticleRadius, which the average leaves out so that it draws no cone. One with liquidSprayMany, or liquidSprayNear, is liquid.
	liquidSprayFew, liquidSprayMany = 4, 14
	liquidSprayFar, liquidSprayNear = 0.72, 0.58
	liquidDropRadius                = 0.9
	// Within liquidFitReach cells of an obstacle with liquid liquidFitDepth cells deep the surface reaches up to liquidFit cells further, and ends just inside it.
	liquidFitReach, liquidFitDepth, liquidFit = 1.5, 2.5, 0.8
	// liquidFullCell is the fewest particles in a cell of solid liquid.
	liquidFullCell = 3
)

// liquidCells sorts particles into the simulation's cells, with pad cells more on every side.
type liquidCells struct {
	n  [3]int
	lo [3]float64
	h  float64
	// count is how many particles each cell has, start the first of those kept in pos.
	count, start []int32
	pos          [][3]float64
	// liquid is how much each particle is liquid rather than spray, from 0 to 1.
	liquid []float64
}

// surfacePad is the padding of liquidCells, the cells a kernel of the widest neighbourhood may reach past a wall.
func (s *liquidSim) surfacePad(reach float64) int { return int(math.Ceil(reach/s.h)) + 1 }

// surfaceCells counts the liquid's particles and their reflections in the walls within reach of them, so the surface meets a wall square instead of rounding away from it, by cell.
func (s *liquidSim) surfaceCells(reach float64) *liquidCells {
	pad := s.surfacePad(reach)
	g := &liquidCells{h: s.h, n: [3]int{s.nx + 2*pad, s.ny + 2*pad, s.nz + 2*pad}}
	for c := range 3 {
		g.lo[c] = s.lo[c] - float64(pad)*s.h
	}
	g.count = make([]int32, g.n[0]*g.n[1]*g.n[2])
	s.eachReflected(reach, func(p [3]float64) { g.count[g.index(p)]++ })
	return g
}

// eachReflected calls fn with every particle and its reflections in the walls within reach of it.
func (s *liquidSim) eachReflected(reach float64, fn func(p [3]float64)) {
	size := [3]int{s.nx, s.ny, s.nz}
	var at [27][3]float64
	for _, p := range s.pos {
		at[0] = p
		n := 1
		for c := range 3 {
			from := n
			for _, side := range [2]float64{s.lo[c], s.lo[c] + float64(size[c])*s.h} {
				if math.Abs(p[c]-side) >= reach {
					continue
				}
				for i := range from {
					at[n] = at[i]
					at[n][c] = 2*side - p[c]
					n++
				}
			}
		}
		for _, q := range at[:n] {
			fn(q)
		}
	}
}

// keep sorts into pos the particles eachReflected gives that lie in cells skip leaves.
func (g *liquidCells) keep(s *liquidSim, reach float64, skip []bool) {
	g.start = make([]int32, len(g.count)+1)
	var n int32
	for c, m := range g.count {
		g.start[c] = n
		if !skip[c] {
			n += m
		}
	}
	g.start[len(g.count)] = n
	next := append([]int32(nil), g.start...)
	g.pos = make([][3]float64, n)
	s.eachReflected(reach, func(p [3]float64) {
		if c := g.index(p); !skip[c] {
			g.pos[next[c]] = p
			next[c]++
		}
	})
}

func (g *liquidCells) index(p [3]float64) int {
	x := g.cellOf(p)
	return x[0] + g.n[0]*(x[1]+g.n[1]*x[2])
}

func (g *liquidCells) cellOf(p [3]float64) [3]int {
	var x [3]int
	for c := range 3 {
		x[c] = min(max(int((p[c]-g.lo[c])/g.h), 0), g.n[c]-1)
	}
	return x
}

// rows calls fn with the range in pos of each row of cells that may hold particles within reach of p, which lies in cell x, r cells to either side.
func (g *liquidCells) rows(p [3]float64, x [3]int, r int, reach float64, fn func(a, b int32)) {
	// beside is how far p is from cell c along an axis.
	beside := func(axis, c int) float64 {
		lo := g.lo[axis] + float64(c)*g.h
		return max(lo-p[axis], p[axis]-lo-g.h, 0)
	}
	for k := max(x[2]-r, 0); k <= min(x[2]+r, g.n[2]-1); k++ {
		dz := beside(2, k)
		for j := max(x[1]-r, 0); j <= min(x[1]+r, g.n[1]-1); j++ {
			dy := beside(1, j)
			left := reach*reach - dz*dz - dy*dy
			if left <= 0 {
				continue
			}
			half := math.Sqrt(left)
			a := max(int((p[0]-half-g.lo[0])/g.h), 0)
			b := min(int((p[0]+half-g.lo[0])/g.h), g.n[0]-1)
			row := g.n[0] * (j + g.n[1]*k)
			if from, to := g.start[row+a], g.start[row+b+1]; from < to {
				fn(from, to)
			}
		}
	}
}

// deep marks the cells with no cell of fewer than liquidFullCell particles within r cells of them, each axis in turn.
func (g *liquidCells) deep(r int) []bool {
	in := make([]bool, len(g.count))
	for c := range in {
		in[c] = g.count[c] >= liquidFullCell
	}
	return g.erode(in, r)
}

// erode marks the cells of in all of whose cells within r along every axis are in it too.
func (g *liquidCells) erode(in []bool, r int) []bool {
	step := [3]int{1, g.n[0], g.n[0] * g.n[1]}
	for a := range 3 {
		out := make([]bool, len(in))
		parallelSlabs(g.n[2], func(k0, k1 int) {
			for k := k0; k < k1; k++ {
				for j := range g.n[1] {
					for i := range g.n[0] {
						c, x := i+g.n[0]*(j+g.n[1]*k), [3]int{i, j, k}[a]
						ok := x >= r && x+r < g.n[a]
						for d := -r; ok && d <= r; d++ {
							ok = in[c+d*step[a]]
						}
						out[c] = ok
					}
				}
			}
		})
		in = out
	}
	return in
}

// averagedParticles moves every particle the surface can feel towards the average of its neighbours within reach, at most a cell; used are the cells whose particles those are, and buried the cells the liquid fills whatever their particles.
func (s *liquidSim) averagedParticles(reach float64) (g *liquidCells, used, buried []bool) {
	g = s.surfaceCells(reach)
	r := int(math.Ceil(reach / s.h))
	buried = g.deep(r)
	skip := g.erode(buried, r+1)
	g.keep(s, reach, skip)
	used = make([]bool, len(skip))
	for c := range skip {
		used[c] = !skip[c]
	}
	n := len(g.pos)
	shift := make([][3]float64, n)
	each := func(fn func(i int, x [3]int, cell int)) {
		parallelSlabs(g.n[2], func(k0, k1 int) {
			for k := k0; k < k1; k++ {
				for j := range g.n[1] {
					for i := range g.n[0] {
						c := i + g.n[0]*(j+g.n[1]*k)
						if skip[c] {
							continue
						}
						for p := g.start[c]; p < g.start[c+1]; p++ {
							fn(int(p), [3]int{i, j, k}, c)
						}
					}
				}
			}
		})
	}
	count := make([]int32, n)
	inv := 1 / (reach * reach)
	each(func(i int, x [3]int, cell int) {
		if buried[cell] {
			return
		}
		p := g.pos[i]
		var sum, mx, my, mz float64
		near := int32(0)
		g.rows(p, x, r, reach, func(a, b int32) {
			for _, q := range g.pos[a:b] {
				dx, dy, dz := q[0]-p[0], q[1]-p[1], q[2]-p[2]
				d2 := (dx*dx + dy*dy + dz*dz) * inv
				if d2 >= 1 {
					continue
				}
				// Close to the paper's 1-d³, without the root.
				w := 1 - d2*d2
				sum += w
				mx += w * dx
				my += w * dy
				mz += w * dz
				near++
			}
		})
		count[i] = near
		shift[i] = [3]float64{mx / sum, my / sum, mz / sum}
	})
	// The average move round a particle is taken from the cells' own, weighed by how far their middles are.
	cells := make([][4]float64, len(skip))
	each(func(i int, _ [3]int, cell int) {
		cells[cell][0]++
		for c := range 3 {
			cells[cell][c+1] += shift[i][c]
		}
	})
	g.liquid = make([]float64, n)
	moved := append([][3]float64(nil), g.pos...)
	wide := (reach + s.h/2) * (reach + s.h/2)
	each(func(i int, x [3]int, cell int) {
		g.liquid[i] = 1
		if buried[cell] {
			return
		}
		p := g.pos[i]
		var sum float64
		var mean [3]float64
		for k := max(x[2]-r, 0); k <= min(x[2]+r, g.n[2]-1); k++ {
			dz := g.lo[2] + (float64(k)+0.5)*g.h - p[2]
			for j := max(x[1]-r, 0); j <= min(x[1]+r, g.n[1]-1); j++ {
				dy := g.lo[1] + (float64(j)+0.5)*g.h - p[1]
				for c, e := max(x[0]-r, 0), min(x[0]+r, g.n[0]-1); c <= e; c++ {
					at := &cells[c+g.n[0]*(j+g.n[1]*k)]
					if at[0] == 0 {
						continue
					}
					dx := g.lo[0] + (float64(c)+0.5)*g.h - p[0]
					d2 := (dx*dx + dy*dy + dz*dz) / wide
					if d2 >= 1 {
						continue
					}
					w := 1 - d2*d2
					sum += w * at[0]
					mean[0] += w * at[1]
					mean[1] += w * at[2]
					mean[2] += w * at[3]
				}
			}
		}
		off := math.Sqrt(scenesculpt.Sq(shift[i][0])+scenesculpt.Sq(shift[i][1])+scenesculpt.Sq(shift[i][2])) / reach
		g.liquid[i] = min(max(float64(count[i]-liquidSprayFew)/(liquidSprayMany-liquidSprayFew), 0), 1) * min(max((liquidSprayFar-off)/(liquidSprayFar-liquidSprayNear), 0), 1)
		by := liquidAveraging * g.liquid[i]
		for c := range 3 {
			moved[i][c] += min(max(by*(shift[i][c]-mean[c]/sum), -s.h), s.h)
		}
	})
	g.pos = moved
	return g, used, buried
}

// liquidLevel is the distance from the liquid on a grid of n points hf apart from lo on, the domain's corner, negative inside.
type liquidLevel struct {
	n   [3]int
	hf  float64
	lo  [3]float64
	phi []float32
}

// at samples the distance at p, clamped to the grid.
func (l *liquidLevel) at(p [3]float64) float64 {
	var i [3]int
	var t [3]float64
	for c := range 3 {
		g := min(max((p[c]-l.lo[c])/l.hf, 0), float64(l.n[c]-1))
		i[c] = min(int(g), l.n[c]-2)
		t[c] = g - float64(i[c])
	}
	row, layer := l.n[0], l.n[0]*l.n[1]
	v := l.phi[i[0]+row*i[1]+layer*i[2]:]
	mix := func(at int) float64 { return float64(v[at]) + t[0]*(float64(v[at+1])-float64(v[at])) }
	a, b := mix(0), mix(layer)
	a += t[1] * (mix(row) - a)
	b += t[1] * (mix(layer+row) - b)
	return a + t[2]*(b-a)
}

// slope is the direction at p out of the liquid, zero where the distance does not change.
func (l *liquidLevel) slope(p [3]float64) [3]float64 {
	var d [3]float64
	for c := range 3 {
		a, b := p, p
		a[c] -= l.hf
		b[c] += l.hf
		d[c] = l.at(b) - l.at(a)
	}
	m := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if m < 1e-6*l.hf {
		return [3]float64{}
	}
	return [3]float64{d[0] / m, d[1] / m, d[2] / m}
}

// Surface meshes the liquid: the distance to its particles sampled on a grid MeshScale times finer than the simulation's, closed at the domain walls, polygonised with Surface Nets (netSurface) and smoothed MeshSmoothing times.
func (s *liquidSim) Surface() (render3d.Mesh, [3]int, error) {
	ms := s.opts.MeshScale
	hf := s.h / float64(ms)
	n := [3]int{s.nx*ms + 1, s.ny*ms + 1, s.nz*ms + 1}
	if s.level == nil {
		s.level = &liquidLevel{n: n, hf: hf, lo: s.lo, phi: make([]float32, n[0]*n[1]*n[2])}
	}
	// No kernel or drop is too small for the surface grid to follow.
	reach := liquidKernelReach * max(s.opts.ParticleRadius*s.h, 0.65*hf)
	drop := max(liquidDropRadius*s.opts.ParticleRadius*s.h, 0.9*hf)
	g, used, buried := s.averagedParticles(reach)
	parallelSlabs(n[2], func(k0, k1 int) {
		w := make([]float64, n[0]*n[1])
		sum := make([][3]float64, len(w))
		spray, dist := make([]float64, len(w)), make([]float64, len(w))
		for k := k0; k < k1; k++ {
			s.surfaceLayer(g, used, buried, n, hf, reach, drop, k, w, spray, sum, dist)
			for i, d := range dist {
				s.level.phi[k*len(w)+i] = float32(d)
			}
		}
	})
	if s.obstacle != nil {
		s.fitObstacles()
	}
	m := netSurface(s.level)
	hi := [3]float64{s.lo[0] + float64(s.nx)*s.h, s.lo[1] + float64(s.ny)*s.h, s.lo[2] + float64(s.nz)*s.h}
	smoothSurface(&m, s.lo, hi, s.h, s.opts.MeshSmoothing)
	return m, n, nil
}

// fitObstacles lays deep liquid against the obstacles that hold it: no particle comes closer to one than its own radius, and the gap would show through glass. A film on an obstacle keeps its thickness.
func (s *liquidSim) fitObstacles() {
	l := s.level
	type fit struct {
		at  int
		phi float32
	}
	fits := make([][]fit, l.n[2])
	parallelBlocks(l.n[2], 1, func(k, _, _ int) {
		first := k * l.n[0] * l.n[1]
		for i, d := range l.phi[first:][:l.n[0]*l.n[1]] {
			if d > float32(s.h) {
				continue
			}
			p := [3]float64{l.lo[0] + float64(i%l.n[0])*l.hf, l.lo[1] + float64(i/l.n[0])*l.hf, l.lo[2] + float64(k)*l.hf}
			o := s.obstacle.Sample(s, p)
			if o >= liquidFitReach*s.h {
				continue
			}
			// The liquid is as deep as it is at this far out from the obstacle.
			var out [3]float64
			for c := range 3 {
				q := p
				q[c] += 0.5 * s.h
				a := s.obstacle.Sample(s, q)
				q[c] -= s.h
				out[c] = a - s.obstacle.Sample(s, q)
			}
			size := math.Sqrt(out[0]*out[0] + out[1]*out[1] + out[2]*out[2])
			if size == 0 {
				continue
			}
			q := p
			for c := range 3 {
				q[c] += out[c] / size * (liquidFitDepth*s.h - o)
			}
			deep := min(max(-l.at(q)/(0.5*s.h), 0), 1)
			near := max(liquidFit*deep*(1-math.Abs(o)/(liquidFitReach*s.h)), 0)
			fits[k] = append(fits[k], fit{first + i, float32(max(float64(d)-near*s.h, -o-0.05*s.h))})
		}
	})
	for _, layer := range fits {
		for _, f := range layer {
			l.phi[f.at] = f.phi
		}
	}
}

// surfaceLayer sets phi to the distance from the liquid at layer k of the surface grid, with w, spray and sum as scratch.
func (s *liquidSim) surfaceLayer(g *liquidCells, used, buried []bool, n [3]int, hf, reach, drop float64, k int, w, spray []float64, sum [][3]float64, phi []float64) {
	clear(w)
	clear(sum)
	// phi holds the squared distance to the nearest particle until the weights are in.
	far := reach * reach
	for i := range phi {
		phi[i] = far
		spray[i] = reach
	}
	z := s.lo[2] + float64(k)*hf
	// A particle may have moved a cell from the one it is sorted in.
	c0 := max(int(math.Floor((z-reach-g.lo[2])/g.h))-1, 0)
	c1 := min(int(math.Floor((z+reach-g.lo[2])/g.h))+1, g.n[2]-1)
	for c := c0 * g.n[0] * g.n[1]; c < (c1+1)*g.n[0]*g.n[1]; c++ {
		if !used[c] {
			continue
		}
		for pi := g.start[c]; pi < g.start[c+1]; pi++ {
			p, liquid := g.pos[pi], g.liquid[pi]
			dz := z - p[2]
			flat := far - dz*dz
			if flat <= 0 {
				continue
			}
			half := math.Sqrt(flat)
			i0, i1 := max(int(math.Ceil((p[0]-half-s.lo[0])/hf)), 0), min(int(math.Floor((p[0]+half-s.lo[0])/hf)), n[0]-1)
			j0, j1 := max(int(math.Ceil((p[1]-half-s.lo[1])/hf)), 0), min(int(math.Floor((p[1]+half-s.lo[1])/hf)), n[1]-1)
			for j := j0; j <= j1; j++ {
				dy := s.lo[1] + float64(j)*hf - p[1]
				row := n[0] * j
				for i := i0; i <= i1; i++ {
					dx := s.lo[0] + float64(i)*hf - p[0]
					d2 := dx*dx + dy*dy + dz*dz
					if d2 >= far {
						continue
					}
					if liquid < 1 {
						spray[row+i] = min(spray[row+i], math.Sqrt(d2)-(1-liquid)*drop)
						if liquid == 0 {
							continue
						}
					}
					q := 1 - d2/far
					q *= q * q * liquid
					w[row+i] += q
					sum[row+i][0] += q * dx
					sum[row+i][1] += q * dy
					sum[row+i][2] += q * dz
					phi[row+i] = min(phi[row+i], d2)
				}
			}
		}
	}
	for j := range n[1] {
		for i := range n[0] {
			ni := i + n[0]*j
			x := g.cellOf([3]float64{s.lo[0] + float64(i)*hf, s.lo[1] + float64(j)*hf, z})
			switch {
			case buried[x[0]+g.n[0]*(x[1]+g.n[1]*x[2])]:
				phi[ni] = -liquidKernelRadius * reach
			case w[ni] == 0:
				phi[ni] = (1 - liquidKernelRadius) * reach
			default:
				away := math.Sqrt(scenesculpt.Sq(sum[ni][0])+scenesculpt.Sq(sum[ni][1])+scenesculpt.Sq(sum[ni][2])) / w[ni]
				phi[ni] = max(away-liquidKernelRadius*reach, math.Sqrt(phi[ni])-liquidGapRadius*reach)
			}
			phi[ni] = min(phi[ni], spray[ni])
		}
	}
}
