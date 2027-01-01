package sceneboids

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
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
	// liquidFullCell is the fewest particles in a cell of solid liquid.
	liquidFullCell = 3
)

// liquidCells sorts particles into the simulation's cells, with pad cells more on every side.
type liquidCells struct {
	n     [3]int
	lo    [3]float64
	h     float64
	start []int32
	pos   [][3]float64
	// liquid is how much each particle is liquid rather than spray, from 0 to 1.
	liquid []float64
}

// surfacePad is the padding of liquidCells, the cells a kernel of the widest neighbourhood may reach past a wall.
func (s *liquidSim) surfacePad(reach float64) int { return int(math.Ceil(reach/s.h)) + 1 }

// surfaceParticles are the liquid's particles and their reflections in the walls within reach of them, so the surface meets a wall square instead of rounding away from it, sorted by cell.
func (s *liquidSim) surfaceParticles(reach float64) *liquidCells {
	pad := s.surfacePad(reach)
	g := &liquidCells{h: s.h, n: [3]int{s.nx + 2*pad, s.ny + 2*pad, s.nz + 2*pad}}
	for c := range 3 {
		g.lo[c] = s.lo[c] - float64(pad)*s.h
	}
	pts := append([][3]float64(nil), s.pos...)
	size := [3]int{s.nx, s.ny, s.nz}
	for c := range 3 {
		lo, hi := s.lo[c], s.lo[c]+float64(size[c])*s.h
		for _, p := range pts[:len(pts):len(pts)] {
			q := p
			if p[c]-lo < reach {
				q[c] = 2*lo - p[c]
				pts = append(pts, q)
			}
			if hi-p[c] < reach {
				q[c] = 2*hi - p[c]
				pts = append(pts, q)
			}
		}
	}
	g.start = make([]int32, g.n[0]*g.n[1]*g.n[2]+1)
	at := make([]int32, len(pts))
	for i, p := range pts {
		x := g.cellOf(p)
		at[i] = int32(x[0] + g.n[0]*(x[1]+g.n[1]*x[2]))
		g.start[at[i]+1]++
	}
	for c := range len(g.start) - 1 {
		g.start[c+1] += g.start[c]
	}
	next := append([]int32(nil), g.start...)
	g.pos = make([][3]float64, len(pts))
	for i, p := range pts {
		g.pos[next[at[i]]] = p
		next[at[i]]++
	}
	return g
}

func (g *liquidCells) cellOf(p [3]float64) [3]int {
	var x [3]int
	for c := range 3 {
		x[c] = min(max(int((p[c]-g.lo[c])/g.h), 0), g.n[c]-1)
	}
	return x
}

// around calls fn with the range of particles in every run of cells along x within r cells of cell x.
func (g *liquidCells) around(x [3]int, r int, fn func(a, b int32)) {
	i0, i1 := max(x[0]-r, 0), min(x[0]+r, g.n[0]-1)
	for k := max(x[2]-r, 0); k <= min(x[2]+r, g.n[2]-1); k++ {
		for j := max(x[1]-r, 0); j <= min(x[1]+r, g.n[1]-1); j++ {
			row := g.n[0] * (j + g.n[1]*k)
			fn(g.start[row+i0], g.start[row+i1+1])
		}
	}
}

// deep marks the cells with no cell of fewer than liquidFullCell particles within r cells of them, each axis in turn.
func (g *liquidCells) deep(r int) []bool {
	in := make([]bool, len(g.start)-1)
	for c := range in {
		in[c] = g.start[c+1]-g.start[c] >= liquidFullCell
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
	g = s.surfaceParticles(reach)
	r := int(math.Ceil(reach / s.h))
	buried = g.deep(r)
	skip := g.erode(buried, r+1)
	used = make([]bool, len(skip))
	for c := range skip {
		used[c] = !skip[c]
	}
	n := len(g.pos)
	shift := make([][3]float64, n)
	// Neighbours weigh 1-(d/reach)³, as in the paper.
	near := func(p [3]float64, x [3]int, fn func(j int32, w float64)) {
		g.around(x, r, func(a, b int32) {
			for j := a; j < b; j++ {
				q := g.pos[j]
				d2 := scenesculpt.Sq(q[0]-p[0]) + scenesculpt.Sq(q[1]-p[1]) + scenesculpt.Sq(q[2]-p[2])
				if d2 < reach*reach {
					d := math.Sqrt(d2) / reach
					fn(j, 1-d*d*d)
				}
			}
		})
	}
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
	each(func(i int, x [3]int, cell int) {
		if buried[cell] {
			return
		}
		p := g.pos[i]
		var sum float64
		var m [3]float64
		near(p, x, func(j int32, w float64) {
			q := g.pos[j]
			sum += w
			for c := range 3 {
				m[c] += w * (q[c] - p[c])
			}
			count[i]++
		})
		for c := range 3 {
			shift[i][c] = m[c] / sum
		}
	})
	g.liquid = make([]float64, n)
	moved := append([][3]float64(nil), g.pos...)
	each(func(i int, x [3]int, cell int) {
		g.liquid[i] = 1
		if buried[cell] {
			return
		}
		var sum float64
		var mean [3]float64
		near(g.pos[i], x, func(j int32, w float64) {
			sum += w
			for c := range 3 {
				mean[c] += w * shift[j][c]
			}
		})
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

// Surface meshes the liquid: the distance to its particles sampled on a grid MeshScale times finer than the simulation's, closed at the domain walls, polygonised by kiln sculpt's Surface Nets mesher and smoothed MeshSmoothing times.
func (s *liquidSim) Surface() (render3d.Mesh, [3]int, error) {
	ms := s.opts.MeshScale
	hf := s.h / float64(ms)
	n := [3]int{s.nx*ms + 1, s.ny*ms + 1, s.nz*ms + 1}
	if len(s.pos) == 0 {
		return render3d.Mesh{}, n, nil
	}
	// No kernel or drop is too small for the surface grid to follow.
	reach := liquidKernelReach * max(s.opts.ParticleRadius*s.h, 0.9*hf)
	drop := max(liquidDropRadius*s.opts.ParticleRadius*s.h, 0.9*hf)
	g, used, buried := s.averagedParticles(reach)
	phi := make([]float64, n[0]*n[1]*n[2])
	parallelSlabs(n[2], func(k0, k1 int) {
		w := make([]float64, n[0]*n[1])
		sum := make([][3]float64, len(w))
		spray := make([]float64, len(w))
		for k := k0; k < k1; k++ {
			s.surfaceLayer(g, used, buried, n, hf, reach, drop, k, w, spray, sum, phi[k*len(w):(k+1)*len(w)])
		}
	})
	hiB := [3]float64{s.lo[0] + float64(s.nx)*s.h, s.lo[1] + float64(s.ny)*s.h, s.lo[2] + float64(s.nz)*s.h}
	lo := s.lo
	field := func(x, y, z float64) float64 {
		p := [3]float64{x, y, z}
		var outside float64
		box := math.Inf(-1)
		for c := range 3 {
			d := max(lo[c]-p[c], p[c]-hiB[c])
			box = max(box, d)
			if d > 0 {
				outside += d * d
			}
		}
		if outside > 0 {
			box = math.Sqrt(outside)
		}
		return max(s.filled(phi, n, hf, p), box)
	}
	inside := false
	for _, v := range phi {
		if v < 0 {
			inside = true
			break
		}
	}
	if !inside {
		return render3d.Mesh{}, n, nil
	}
	res := max(n[0]-1, n[1]-1, n[2]-1, scenesculpt.SculptMinResolution)
	m, err := scenedistillery.PolygonizeSDF(lo, hiB, res, field)
	if errors.Is(err, scenesculpt.ErrSculptEmpty) || errors.Is(err, scenesculpt.ErrSculptNoTriangles) {
		// What little liquid there is slips between the mesher's points.
		return render3d.Mesh{}, n, nil
	}
	if err != nil {
		return render3d.Mesh{}, n, err
	}
	smoothSurface(&m, lo, hiB, s.h, s.opts.MeshSmoothing)
	return m, n, nil
}

// filled samples phi at p, clamped to the grid.
func (s *liquidSim) filled(phi []float64, n [3]int, hf float64, p [3]float64) float64 {
	var i0 [3]int
	var t [3]float64
	for c := range 3 {
		g := min(max((p[c]-s.lo[c])/hf, 0), float64(n[c]-1))
		i0[c] = min(int(g), n[c]-2)
		t[c] = g - float64(i0[c])
	}
	var acc float64
	for d := range 8 {
		x, y, z := d&1, d>>1&1, d>>2
		acc += lerpWeight(t[0], x) * lerpWeight(t[1], y) * lerpWeight(t[2], z) * phi[i0[0]+x+n[0]*(i0[1]+y+n[1]*(i0[2]+z))]
	}
	return acc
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
