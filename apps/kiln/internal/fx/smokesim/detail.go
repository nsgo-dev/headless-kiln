package smokesim

import "math"

// detail carries the smoke and the fuel on a second grid of fineRatio times the gas's cells a side, along the same flow with eddies added that the gas's own grid is too coarse for, after Kim, Thürey, James and Gross, "Wavelet Turbulence for Fluid Simulation" (2008): the eddies are as strong as the flow is sheared and ride on the gas by coordinates it carries along. It changes nothing in the gas itself, so the same run has the same motion with and without it. Only blocks the smoke or fuel can reach in a step are worked on.
type detail struct {
	s          *Sim
	nx, ny, nz int
	l          lattice
	dens       []float32
	// lit is how much of its glow a flame shows in each cell: in the bed the gas only begins to burn and brightens towards the top.
	lit []float32
	// fuel, react and flame are nil for a smoke flow.
	fuel, react, flame []float32
	cover              [][]float32
	trace              [3][]float32
	from, next         [3][]float32
	// drift is, for each of two sets, how many of the gas's cells the gas now in a cell has moved since the set began; age is the set's age in seconds and turn how often it has begun.
	drift [2][3][]float32
	age   [2]float64
	turn  [2]int
	moved [2][3][]float32
	// fresh is, for each set, how far its coordinates are still from being pulled out of shape, from 1 down to 0.
	fresh [2][]float32
	// even is the same for the flames' licks, which only the drift across them pulls out of shape.
	even [2][]float32
	// shear is how much the cells crossed in a step differ between neighbours.
	shear []float32
	// bx, by and bz are the blocks a side, each fineBlock fine cells; full marks those that hold something, live those worked on in a step.
	bx, by, bz int
	full, live []bool
}

// The fine grid has fineRatio cells to one of the gas's, worked on in blocks of fineBlock.
const (
	fineRatio = 2
	fineBlock = 4
)

// The fine grid's eddies are eddyCells of the gas's cells across, with eddies half as wide and halfEddies as strong on top. Their speed is shearEddies of the difference of speed between neighbouring cells at a detail of 1, with burnEddies metres a second more in burning fuel, which swells as it burns, and at most maxEddy cells a step. A set of coordinates starts afresh after driftLife seconds, and gives no eddies once neighbours have drifted apart by wornAt cells, by when the flow has pulled it out of shape.
const (
	eddyCells   = 3
	halfEddies  = 0.5
	shearEddies = 0.5
	burnEddies  = 1
	maxEddy     = 0.6
	driftLife   = 0.4
	wornAt      = 2.5
)

func newDetail(s *Sim) *detail {
	d := &detail{s: s, nx: s.NX * fineRatio, ny: s.NY * fineRatio, nz: s.NZ * fineRatio}
	d.l = lattice{d.nx, d.ny, d.nz, 0.5, 0.5, 0.5}
	n, coarse := d.nx*d.ny*d.nz, s.NX*s.NY*s.NZ
	d.dens = make([]float32, n)
	if s.o.Flow != FlowSmoke {
		d.fuel, d.react, d.flame = make([]float32, n), make([]float32, n), make([]float32, n)
	}
	for a := range len(d.fields()) {
		d.from[a], d.next[a] = make([]float32, n), make([]float32, n)
	}
	for a := range 3 {
		d.trace[a] = make([]float32, n)
		d.drift[0][a], d.drift[1][a] = make([]float32, coarse), make([]float32, coarse)
		d.moved[0][a], d.moved[1][a] = make([]float32, coarse), make([]float32, coarse)
	}
	d.age[1] = driftLife / 2
	for n := range d.fresh {
		d.fresh[n] = make([]float32, coarse)
		if s.o.Flow != FlowSmoke {
			d.even[n] = make([]float32, coarse)
		}
	}
	d.shear = make([]float32, coarse)
	blocks := func(n int) int { return (n + fineBlock - 1) / fineBlock }
	d.bx, d.by, d.bz = blocks(d.nx), blocks(d.ny), blocks(d.nz)
	d.full, d.live = make([]bool, d.bx*d.by*d.bz), make([]bool, d.bx*d.by*d.bz)
	// The emitters are voxelized again rather than interpolated, so that their edges are as fine as the grid.
	fine := &Sim{NX: d.nx, NY: d.ny, NZ: d.nz, DX: s.DX / fineRatio}
	for _, e := range s.o.Emitters {
		d.cover = append(d.cover, narrow(fine.voxelize(e, meshSkin*fineRatio)))
	}
	if d.fuel != nil {
		d.lit = make([]float32, n)
		s.kindle(d.lit, d.nx, d.ny, d.nz)
	}
	return d
}

func (d *detail) fields() [][]float32 {
	if d.fuel == nil {
		return [][]float32{d.dens}
	}
	return [][]float32{d.dens, d.fuel, d.react}
}

// rows runs fn on the fine cells from i0 to i1 of row j, k wherever a block of mark holds them.
func (d *detail) rows(mark []bool, fn func(c, i0, i1, j, k int)) {
	d.s.pool.slices(d.nz, func(k int) {
		for j := range d.ny {
			row := mark[d.bx*(j/fineBlock+d.by*(k/fineBlock)):][:d.bx]
			for b, on := range row {
				if on {
					i0 := b * fineBlock
					fn(i0+d.nx*(j+d.ny*k), i0, min(i0+fineBlock, d.nx), j, k)
				}
			}
		}
	})
}

// move carries the fields over the step that trace, the cells the gas at each of the gas's cells crosses, describes. kept is the share of each field that the gas's own grid kept inside the domain.
func (d *detail) move(trace [3][]float32, dt float64, kept []float64) {
	d.ride(trace, dt)
	d.reach(trace)
	s, tile := d.s, eddyTile()
	cl := s.cellLattice()
	tr, dr := trace, d.drift
	var w [2]float32
	var off [2]float64
	for n := range 2 {
		w[n] = float32(math.Sin(math.Pi * min(d.age[n]/driftLife, 1)))
		off[n] = float64(d.turn[n])*3.71 + float64(n)*7.3 + float64(s.o.Seed%991)*0.83
	}
	str := float32(s.o.Detail * shearEddies)
	burning := float32(burnEddies * dt / s.DX)
	d.rows(d.live, func(c, i0, i1, j, k int) {
		y, z := (float32(j)+0.5)/fineRatio, (float32(k)+0.5)/fineRatio
		for i := i0; i < i1; i++ {
			x := (float32(i) + 0.5) / fineRatio
			p := cl.spot(x, y, z)
			tx, ty, tz := p.of(tr[0]), p.of(tr[1]), p.of(tr[2])
			g := str * p.of(d.shear)
			if d.fuel != nil {
				g += str * burning * p.of(s.React)
			}
			if g = min(g, maxEddy); g > 1e-4 {
				for n := range 2 {
					g := g * w[n]
					if g <= 1e-4 {
						continue
					}
					if g *= p.of(d.fresh[n]); g <= 1e-4 {
						continue
					}
					px, py, pz := float64(x-p.of(dr[n][0]))/eddyCells+off[n], float64(y-p.of(dr[n][1]))/eddyCells+off[n], float64(z-p.of(dr[n][2]))/eddyCells+off[n]
					ex, ey, ez := eddy(tile, px, py, pz)
					fx, fy, fz := eddy(tile, 2*px+5, 2*py+9, 2*pz)
					ex, ey, ez = ex+halfEddies*fx, ey+halfEddies*fy, ez+halfEddies*fz
					tx, ty, tz = tx+g*ex, ty+g*ey, tz+g*ez
				}
			}
			d.trace[0][c], d.trace[1][c], d.trace[2][c] = fineRatio*tx, fineRatio*ty, fineRatio*tz
			c++
		}
	})
	d.carry(kept, dt)
	d.mark()
}

// spot is a place between the cells of a lattice, for reading several of its fields there.
type spot struct {
	c, sy, sz  int
	fx, fy, fz float32
}

func (l lattice) spot(x, y, z float32) spot {
	i, fx := corner32(x-float32(l.ox), l.nx)
	j, fy := corner32(y-float32(l.oy), l.ny)
	k, fz := corner32(z-float32(l.oz), l.nz)
	return spot{i + l.nx*(j+l.ny*k), l.nx, l.nx * l.ny, fx, fy, fz}
}

// of is the trilinear value of f at the spot.
func (p *spot) of(f []float32) float32 {
	a, b := f[p.c:p.c+2:p.c+2], f[p.c+p.sy:p.c+p.sy+2:p.c+p.sy+2]
	q, r := f[p.c+p.sz:p.c+p.sz+2:p.c+p.sz+2], f[p.c+p.sz+p.sy:p.c+p.sz+p.sy+2:p.c+p.sz+p.sy+2]
	x0, x1 := a[0]+(a[1]-a[0])*p.fx, b[0]+(b[1]-b[0])*p.fx
	x2, x3 := q[0]+(q[1]-q[0])*p.fx, r[0]+(r[1]-r[0])*p.fx
	y0, y1 := x0+(x1-x0)*p.fy, x2+(x3-x2)*p.fy
	return y0 + (y1-y0)*p.fz
}

// ride moves the two sets of coordinates along trace, starts a set afresh when its time is up, and measures the shear.
func (d *detail) ride(trace [3][]float32, dt float64) {
	s := d.s
	cl := s.cellLattice()
	for n := range 2 {
		d.age[n] += dt
		if d.age[n] >= driftLife {
			d.age[n] = math.Mod(d.age[n], driftLife)
			d.turn[n]++
			for a := range 3 {
				clear(d.drift[n][a])
			}
		}
	}
	s.pool.slices(s.NZ, func(k int) {
		c := s.NX * s.NY * k
		for j := range s.NY {
			for i := range s.NX {
				p := cl.spot(float32(i)+0.5-trace[0][c], float32(j)+0.5-trace[1][c], float32(k)+0.5-trace[2][c])
				for n := range 2 {
					for a := range 3 {
						d.moved[n][a][c] = p.of(d.drift[n][a]) + trace[a][c]
					}
				}
				c++
			}
		}
	})
	d.drift, d.moved = d.moved, d.drift
	d.differ(trace, func(c int, v float32) { d.shear[c] = v })
	for n := range 2 {
		d.differ(d.drift[n], func(c int, v float32) { d.fresh[n][c] = min(max((wornAt-v)/wornAt*2, 0), 1) })
		if d.even[n] != nil {
			d.differ([3][]float32{d.drift[n][0], nil, d.drift[n][2]}, func(c int, v float32) { d.even[n][c] = min(max((lickFolds-v)/lickFolds*2, 0), 1) })
		}
	}
}

// differ calls put with how much f, whose nil parts count for nothing, differs between the neighbours of each of the gas's cells, per cell.
func (d *detail) differ(f [3][]float32, put func(c int, v float32)) {
	s := d.s
	step, n := [3]int{1, s.NX, s.NX * s.NY}, [3]int{s.NX, s.NY, s.NZ}
	s.pool.slices(s.NZ, func(k int) {
		for j := range s.NY {
			for i := range s.NX {
				c := s.Cell(i, j, k)
				at, sum := [3]int{i, j, k}, float32(0)
				for b := range 3 {
					lo, hi := c, c
					if at[b] > 0 {
						lo -= step[b]
					}
					if at[b] < n[b]-1 {
						hi += step[b]
					}
					for a := range 3 {
						if f[a] == nil {
							continue
						}
						v := 0.5 * (f[a][hi] - f[a][lo])
						sum += v * v
					}
				}
				put(c, float32(math.Sqrt(float64(sum))))
			}
		}
	})
}

// reach marks live the blocks that gas of a full one can be in after the step.
func (d *detail) reach(trace [3][]float32) {
	s, side := d.s, fineBlock/fineRatio
	d.s.pool.slices(d.bz, func(bk int) {
		for bj := range d.by {
			for bi := range d.bx {
				at, n := [3]int{bi, bj, bk}, [3]int{s.NX, s.NY, s.NZ}
				// The cells of the block and of its border, whose values its edge blends with.
				var lo, hi [3]int
				for a := range 3 {
					lo[a], hi[a] = max(at[a]*side-1, 0), min((at[a]+1)*side+1, n[a])
				}
				least, most := [3]float32{}, [3]float32{}
				for k := lo[2]; k < hi[2]; k++ {
					for j := lo[1]; j < hi[1]; j++ {
						for i := lo[0]; i < hi[0]; i++ {
							c := s.Cell(i, j, k)
							for a := range 3 {
								least[a], most[a] = min(least[a], trace[a][c]), max(most[a], trace[a][c])
							}
						}
					}
				}
				blocks := [3]int{d.bx, d.by, d.bz}
				const margin = float32(1 + 2*maxEddy)
				for a := range 3 {
					lo[a] = max(int(math.Floor(float64((float32(at[a]*side)-most[a]-margin)/float32(side)))), 0)
					hi[a] = min(int(math.Floor(float64((float32((at[a]+1)*side)-least[a]+margin)/float32(side)))), blocks[a]-1)
				}
				on := false
				for k := lo[2]; k <= hi[2] && !on; k++ {
					for j := lo[1]; j <= hi[1] && !on; j++ {
						for i := lo[0]; i <= hi[0] && !on; i++ {
							on = d.full[i+d.bx*(j+d.by*k)]
						}
					}
				}
				d.live[bi+d.bx*(bj+d.by*bk)] = on
			}
		}
	})
}

// carry moves the fields along the fine trace as gas.carry does, takes back what that added beyond the share kept of each, and thins them at an open domain's sides.
func (d *detail) carry(kept []float64, dt float64) {
	var fields, from, next [][]float32
	var left []float64
	for n, f := range d.fields() {
		sum := sumOf(f)
		if sum == 0 {
			continue
		}
		if n > 0 {
			// The gas's own fields have the heat after the density.
			n++
		}
		fields, left = append(fields, f), append(left, sum*kept[n])
		from, next = append(from, d.from[len(from)]), append(next, d.next[len(next)])
		clear(from[len(from)-1])
		clear(next[len(next)-1])
	}
	nx, ny, nz := float32(d.nx), float32(d.ny), float32(d.nz)
	open := d.s.o.Boundary != BoundaryClosed
	tx, ty, tz := d.trace[0], d.trace[1], d.trace[2]
	outside := func(x, y, z float32) bool { return x < 0 || y < 0 || z < 0 || x > nx || y > ny || z > nz }
	d.rows(d.live, func(c, i0, i1, j, k int) {
		y, z := float32(j)+0.5, float32(k)+0.5
		for i := i0; i < i1; i++ {
			if px, py, pz := float32(i)+0.5-tx[c], y-ty[c], z-tz[c]; !open || !outside(px, py, pz) {
				p := d.l.spot(px, py, pz)
				for n, f := range fields {
					from[n][c] = p.of(f)
				}
			}
			c++
		}
	})
	d.rows(d.live, func(c, i0, i1, j, k int) {
		y, z := float32(j)+0.5, float32(k)+0.5
		for i := i0; i < i1; i++ {
			x := float32(i) + 0.5
			dx, dy, dz := tx[c], ty[c], tz[c]
			if outside(x-dx, y-dy, z-dz) || outside(x+dx, y+dy, z+dz) {
				for n := range fields {
					next[n][c] = from[n][c]
				}
				c++
				continue
			}
			p, q := d.l.spot(x-dx, y-dy, z-dz), d.l.spot(x+dx, y+dy, z+dz)
			for n, f := range fields {
				v := from[n][c]
				if v == 0 {
					// Nothing comes from there.
					continue
				}
				if lo, hi := p.around(f); lo != hi {
					v = min(max(v+0.5*(f[c]-q.of(from[n])), lo), hi)
				}
				next[n][c] = v
			}
			c++
		}
	})
	for n, f := range fields {
		keep := 1.0
		if sum := sumOf(next[n]); sum > left[n] && sum > 0 {
			keep = left[n] / sum
		}
		var fade [edgeCells*fineRatio + 1]float32
		for m := range fade {
			e := 1 - float64(m)/float64(len(fade)-1)
			if !open {
				e = 0
			}
			fade[m] = float32(keep * math.Exp(-edgeFade*dt*e*e))
		}
		clear(f)
		d.rows(d.live, func(c, i0, i1, j, k int) {
			near := min(k, d.nz-1-k, d.ny-1-j, len(fade)-1)
			for i := i0; i < i1; i++ {
				f[c] = next[n][c] * fade[min(near, i, d.nx-1-i)]
				c++
			}
		})
	}
}

// around is the least and the greatest of the values of blends.
func (p *spot) around(f []float32) (float32, float32) {
	a, b := f[p.c:p.c+2:p.c+2], f[p.c+p.sy:p.c+p.sy+2:p.c+p.sy+2]
	q, r := f[p.c+p.sz:p.c+p.sz+2:p.c+p.sz+2], f[p.c+p.sz+p.sy:p.c+p.sz+p.sy+2:p.c+p.sz+p.sy+2]
	return min(a[0], a[1], b[0], b[1], q[0], q[1], r[0], r[1]), max(a[0], a[1], b[0], b[1], q[0], q[1], r[0], r[1])
}

// mark finds the blocks that hold smoke or fuel.
func (d *detail) mark() {
	clear(d.full)
	fields := d.fields()
	d.s.pool.slices(d.bz, func(bk int) {
		for k := bk * fineBlock; k < min((bk+1)*fineBlock, d.nz); k++ {
			for j := range d.ny {
				for i := range d.nx {
					c := i + d.nx*(j+d.ny*k)
					for _, f := range fields {
						if f[c] > 5e-4 {
							d.full[i/fineBlock+d.bx*(j/fineBlock+d.by*bk)] = true
							break
						}
					}
				}
			}
		}
	})
}

// soften returns the flame blended with the cells around each, without which an outline that burns away sharply shows the steps of the grid; nil for a smoke flow.
func (d *detail) soften() []float32 {
	if d.flame == nil {
		return nil
	}
	f, out := d.flame, d.next[0]
	clear(out)
	sy, sz := d.nx, d.nx*d.ny
	d.rows(d.live, func(c, i0, i1, j, k int) {
		for i := i0; i < i1; i++ {
			out[c] = f[c]
			if i > 0 && j > 0 && k > 0 && i < d.nx-1 && j < d.ny-1 && k < d.nz-1 {
				out[c] = 0.25*f[c] + 0.125*(f[c-1]+f[c+1]+f[c-sy]+f[c+sy]+f[c-sz]+f[c+sz])
			}
			c++
		}
	})
	return out
}

// A flame is made of long thin licks, finer than any grid: size/lickWidths across and lickLong times as long, brighter or fainter by the power lickDepth. They ride on the gas by the eddies' coordinates, and are gone where neighbours have drifted apart across them by lickFolds cells, where they would close to rings like the grain of wood.
const (
	lickWidths = 15
	lickLong   = 10
	lickDepth  = 0.7
	lickFolds  = 2
)

// licks returns how many times brighter the flame burns at a place, in the gas's cells, than the grids hold; nil for a flow without them.
func (s *Sim) licks() func(x, y, z float64) float64 {
	d := s.detail
	if d == nil || d.fuel == nil || s.o.Turbulence <= 0 {
		return nil
	}
	size := 0.0
	for _, e := range s.o.Emitters {
		size = max(size, e.Size[0])
	}
	wide := max(size, s.DX) / lickWidths / s.DX
	tile, cl, depth := eddyTile(), s.cellLattice(), lickDepth*min(s.o.Detail, 2)
	var w, off [2]float64
	for n := range 2 {
		w[n] = math.Sin(math.Pi * min(d.age[n]/driftLife, 1))
		off[n] = float64(d.turn[n])*5.17 + float64(n)*8.9 + float64(s.o.Seed%991)*0.61
	}
	return func(x, y, z float64) float64 {
		p, v := cl.spot(float32(x), float32(y), float32(z)), 0.0
		for n := range 2 {
			px, py, pz := (x-float64(p.of(d.drift[n][0])))/wide+off[n], (y-float64(p.of(d.drift[n][1])))/(wide*lickLong)+off[n], (z-float64(p.of(d.drift[n][2])))/wide
			a, _, _ := eddy(tile, px, py, pz)
			b, _, _ := eddy(tile, 2*px, 2*py, 2*pz)
			v += w[n] * float64(p.of(d.even[n])) * (0.8*float64(a) + 0.5*float64(b))
		}
		return math.Exp(depth * min(max(v, -2.5), 2.5))
	}
}
