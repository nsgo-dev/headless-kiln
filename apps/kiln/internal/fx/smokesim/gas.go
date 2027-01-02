package smokesim

import "math"

// stepCells is the cells the fastest gas may cross in one of the steps Advance splits a frame into, and maxSteps the most of them.
const (
	stepCells = 4.0
	maxSteps  = 16
)

// confineShare is the strength of the vorticity confinement against fluid3d's, which has more lost spin to make up for.
const confineShare = 0.25

// Gas within edgeCells of an open side thins out at edgeFade a second at the side itself, so smoke leaves the picture softly instead of piling up under the side, where nothing outside draws it on.
const (
	edgeCells = 4
	edgeFade  = 40
)

// gas steps a Sim's domain with kiln's own solver. fluid3d advects semi-Lagrangian, whose averaging smooths small eddies away within a few steps and leaves a plume one clean column. This one advects with MacCormack's correction (Selle, Fedkiw, Kim, Liu and Rossignac, "An Unconditionally Stable MacCormack Method", 2008), reflects the velocity about its projection halfway through a step so that projecting does not drain the eddies (Zehnder, Narain and Thomaszewski, "An Advection-Reflection Solver for Detail-Preserving Fluid Simulation", 2018) and solves the pressure exactly (poisson.go). Every product is rounded by an explicit conversion, so no compiler fuses it with a sum and each architecture computes the same bits.
type gas struct {
	s    *Sim
	pois *poisson
	// trace holds the cells the gas at each point of the lattice being advected crosses in a step, from the values it departs with.
	trace [3][]float32
	from  []float32
	// half and moved are spare face velocities, cell a spare cell field.
	half, moved [3][]float32
	cell        []float32
	// vort and mag are the vorticity at cell centres and its magnitude, force the confinement it gives.
	vort, force [3][]float32
	mag         []float32
}

func newGas(s *Sim) *gas {
	n := s.NX * s.NY * s.NZ
	g := &gas{s: s, pois: newPoisson(s.NX, s.NY, s.NZ, s.o.Boundary == BoundaryClosed, s.pool), cell: make([]float32, n)}
	most := 0
	for a, l := range g.lattices() {
		faces := l.nx * l.ny * l.nz
		most = max(most, faces)
		g.half[a], g.moved[a] = make([]float32, faces), make([]float32, faces)
	}
	g.from = make([]float32, most)
	for a := range 3 {
		g.trace[a] = make([]float32, most)
		if s.o.Vorticity > 0 {
			g.vort[a], g.force[a] = make([]float32, n), make([]float32, n)
		}
	}
	if s.o.Vorticity > 0 {
		g.mag = make([]float32, n)
	}
	return g
}

func (g *gas) velocity() [3][]float32 {
	d := g.s.D
	return [3][]float32{d.VelX(), d.VelY(), d.VelZ()}
}

func (g *gas) lattices() [3]lattice {
	return [3]lattice{g.s.uLattice(), g.s.vLattice(), g.s.wLattice()}
}

// steps is how many steps over dt seconds keep the fastest gas within stepCells cells a step, counting the speed buoyancy adds on the way.
func (g *gas) steps(dt float64) int {
	s := g.s
	top := 0.0
	for _, f := range g.velocity() {
		for _, v := range f {
			top = max(top, math.Abs(float64(v)))
		}
	}
	lift := 0.0
	dens, heat := s.D.Density(), s.D.Temperature()
	for c := range dens {
		lift = max(lift, math.Abs(s.o.BuoyancyDensity*float64(dens[c])+s.o.BuoyancyHeat*float64(heat[c])))
	}
	for _, e := range s.o.Emitters {
		if s.active(e) {
			top = max(top, math.Abs(e.Velocity[0]), math.Abs(e.Velocity[1]), math.Abs(e.Velocity[2]))
			lift = max(lift, math.Abs(s.o.BuoyancyDensity*e.Density+s.o.BuoyancyHeat*e.Temperature))
		}
	}
	n := math.Ceil((top + lift*buoyancyAccel*dt) * dt / (stepCells * s.DX))
	return int(min(max(n, 1), maxSteps))
}

// step advances the gas by dt: the velocity over the first half, projected and reflected, then over the second half and projected again, and the cell fields along the velocity of the middle.
func (g *gas) step(dt float64, fields ...[]float32) {
	s, vel := g.s, g.velocity()
	g.advectVelocity(vel, vel, dt/2)
	g.accelerate(vel, dt/2)
	g.walls(vel)
	for a := range 3 {
		copy(g.half[a], vel[a])
	}
	g.pois.project(vel)
	l := s.cellLattice()
	g.follow(l, vel, dt)
	kept := make([]float64, len(fields))
	for n, f := range fields {
		had := sumOf(f)
		if had == 0 {
			continue
		}
		left := g.amount(f, vel, dt)
		kept[n] = left / had
		g.carry(l, f, g.cell, true)
		copy(f, g.cell)
		g.hold(f, left, dt)
	}
	if s.detail != nil {
		s.detail.move(g.trace, dt, kept)
	}
	for a := range 3 {
		r := g.half[a]
		for i, p := range vel[a] {
			r[i] = float32(2*p) - r[i]
		}
	}
	g.advectVelocity(g.half, vel, dt/2)
	for a := range 3 {
		copy(vel[a], g.half[a])
	}
	g.accelerate(vel, dt/2)
	g.walls(vel)
	g.pois.project(vel)
}

// amount is how much of cell field f is left after dt of flowing out through an open domain's sides.
func (g *gas) amount(f []float32, vel [3][]float32, dt float64) float64 {
	sum := sumOf(f)
	if g.s.o.Boundary == BoundaryClosed {
		return sum
	}
	out, n := 0.0, [3]int{g.s.NX, g.s.NY, g.s.NZ}
	for a, l := range g.lattices() {
		b, c := (a+1)%3, (a+2)%3
		for p := range n[b] {
			for q := range n[c] {
				var at [3]int
				at[b], at[c] = p, q
				lo := at[0] + l.nx*(at[1]+l.ny*at[2])
				cell := g.s.Cell(at[0], at[1], at[2])
				at[a] = n[a] - 1
				last := g.s.Cell(at[0], at[1], at[2])
				at[a]++
				hi := at[0] + l.nx*(at[1]+l.ny*at[2])
				out += float64(max(-vel[a][lo], 0)) * float64(f[cell])
				out += float64(max(vel[a][hi], 0)) * float64(f[last])
			}
		}
	}
	return max(sum-out*dt/g.s.DX, 0)
}

// hold takes back what advection added to f beyond left, since carrying values along a flow that spreads adds to their sum and a plume would thicken and heat as it rises, and thins it at an open domain's sides.
func (g *gas) hold(f []float32, left, dt float64) {
	s := g.s
	keep := 1.0
	if sum := sumOf(f); sum > left && sum > 0 {
		keep = left / sum
	}
	var fade [edgeCells + 1]float32
	for d := range fade {
		e := 1 - float64(d)/edgeCells
		if s.o.Boundary == BoundaryClosed {
			e = 0
		}
		fade[d] = float32(keep * math.Exp(-edgeFade*dt*e*e))
	}
	s.pool.slices(s.NZ, func(k int) {
		for j := range s.NY {
			row := f[s.NX*(j+s.NY*k):][:s.NX]
			// The floor keeps its gas: an emitter often stands on it.
			near := min(k, s.NZ-1-k, s.NY-1-j, edgeCells)
			for i := range row {
				row[i] *= fade[min(near, i, s.NX-1-i)]
			}
		}
	})
}

// walls stops the gas at a closed domain's walls.
func (g *gas) walls(vel [3][]float32) {
	if g.s.o.Boundary != BoundaryClosed {
		return
	}
	for a, l := range g.lattices() {
		for k := range l.nz {
			for j := range l.ny {
				row := vel[a][l.nx*(j+l.ny*k):][:l.nx]
				switch {
				case a == 0:
					row[0], row[l.nx-1] = 0, 0
				case a == 1 && (j == 0 || j == l.ny-1), a == 2 && (k == 0 || k == l.nz-1):
					clear(row)
				}
			}
		}
	}
}

// advectVelocity moves the face velocities f along the velocity along over dt. The two may share memory: no face is written before every one is read.
func (g *gas) advectVelocity(f, along [3][]float32, dt float64) {
	for a, l := range g.lattices() {
		g.follow(l, along, dt)
		g.carry(l, f[a], g.moved[a], false)
	}
	for a := range 3 {
		copy(f[a], g.moved[a])
	}
}

// follow fills trace with the cells the gas at each point of l crosses in dt, by the velocity halfway back.
func (g *gas) follow(l lattice, vel [3][]float32, dt float64) {
	h := float32(dt / g.s.DX)
	half := float32(0.5 * h)
	ls := g.lattices()
	u, v, w := newGrid32(ls[0], vel[0]), newGrid32(ls[1], vel[1]), newGrid32(ls[2], vel[2])
	g.s.pool.slices(l.nz, func(k int) {
		c := l.nx * l.ny * k
		z := float32(k) + float32(l.oz)
		for j := range l.ny {
			y := float32(j) + float32(l.oy)
			for i := range l.nx {
				x := float32(i) + float32(l.ox)
				vx, vy, vz := u.at(x, y, z), v.at(x, y, z), w.at(x, y, z)
				if vx != 0 || vy != 0 || vz != 0 {
					mx, my, mz := x-float32(half*vx), y-float32(half*vy), z-float32(half*vz)
					vx, vy, vz = u.at(mx, my, mz), v.at(mx, my, mz), w.at(mx, my, mz)
				}
				g.trace[0][c], g.trace[1][c], g.trace[2][c] = float32(h*vx), float32(h*vy), float32(h*vz)
				c++
			}
		}
	})
}

// carry writes f moved along trace to out: the value each point's gas departs from, plus half the error that carrying it back again shows, within the values around the departure so nothing overshoots. Gas that an open domain draws in is clean, cold and at rest: were it to come with the speed of the gas at the side, a draught once begun would feed itself until it blew the plume out. A positive f has nothing below 0, so nothing comes from where there is none.
func (g *gas) carry(l lattice, f, out []float32, positive bool) {
	nx, ny, nz := float32(g.s.NX), float32(g.s.NY), float32(g.s.NZ)
	outside := func(x, y, z float32) bool { return x < 0 || y < 0 || z < 0 || x > nx || y > ny || z > nz }
	open := g.s.o.Boundary != BoundaryClosed
	tx, ty, tz := g.trace[0], g.trace[1], g.trace[2]
	src, from := newGrid32(l, f), newGrid32(l, g.from[:len(f)])
	g.s.pool.slices(l.nz, func(k int) {
		c := l.nx * l.ny * k
		z := float32(k) + float32(l.oz)
		for j := range l.ny {
			y := float32(j) + float32(l.oy)
			for i := range l.nx {
				px, py, pz := float32(i)+float32(l.ox)-tx[c], y-ty[c], z-tz[c]
				if open && outside(px, py, pz) {
					from.f[c] = 0
				} else {
					from.f[c] = src.at(px, py, pz)
				}
				c++
			}
		}
	})
	g.s.pool.slices(l.nz, func(k int) {
		c := l.nx * l.ny * k
		z := float32(k) + float32(l.oz)
		for j := range l.ny {
			y := float32(j) + float32(l.oy)
			for i := range l.nx {
				x := float32(i) + float32(l.ox)
				v, dx, dy, dz := from.f[c], tx[c], ty[c], tz[c]
				if !(positive && v == 0) && !outside(x-dx, y-dy, z-dz) && !outside(x+dx, y+dy, z+dz) {
					if lo, hi := src.around(x-dx, y-dy, z-dz); lo != hi {
						v = min(max(v+float32(0.5*(f[c]-from.at(x+dx, y+dy, z+dz))), lo), hi)
					}
				}
				out[c] = v
				c++
			}
		}
	})
}

// grid32 samples a field on a lattice in float32.
type grid32 struct {
	f          []float32
	nx, ny, nz int
	ox, oy, oz float32
}

func newGrid32(l lattice, f []float32) *grid32 {
	return &grid32{f, l.nx, l.ny, l.nz, float32(l.ox), float32(l.oy), float32(l.oz)}
}

// corner32 is corner in float32.
func corner32(g float32, n int) (int, float32) {
	if g <= 0 {
		return 0, 0
	}
	if g >= float32(n-1) {
		return n - 2, 1
	}
	i := int(g)
	return i, g - float32(i)
}

// at is the trilinear value at (x, y, z) in cells, clamped to the lattice.
func (g *grid32) at(x, y, z float32) float32 {
	i, fx := corner32(x-g.ox, g.nx)
	j, fy := corner32(y-g.oy, g.ny)
	k, fz := corner32(z-g.oz, g.nz)
	sy, sz := g.nx, g.nx*g.ny
	c := i + sy*j + sz*k
	a, b := g.f[c:c+2:c+2], g.f[c+sy:c+sy+2:c+sy+2]
	p, q := g.f[c+sz:c+sz+2:c+sz+2], g.f[c+sz+sy:c+sz+sy+2:c+sz+sy+2]
	x00 := a[0] + float32((a[1]-a[0])*fx)
	x10 := b[0] + float32((b[1]-b[0])*fx)
	x01 := p[0] + float32((p[1]-p[0])*fx)
	x11 := q[0] + float32((q[1]-q[0])*fx)
	y0 := x00 + float32((x10-x00)*fy)
	y1 := x01 + float32((x11-x01)*fy)
	return y0 + float32((y1-y0)*fz)
}

// around is the least and the greatest of the values at blends.
func (g *grid32) around(x, y, z float32) (float32, float32) {
	i, _ := corner32(x-g.ox, g.nx)
	j, _ := corner32(y-g.oy, g.ny)
	k, _ := corner32(z-g.oz, g.nz)
	sy, sz := g.nx, g.nx*g.ny
	c := i + sy*j + sz*k
	a, b := g.f[c:c+2:c+2], g.f[c+sy:c+sy+2:c+sy+2]
	p, q := g.f[c+sz:c+sz+2:c+sz+2], g.f[c+sz+sy:c+sz+sy+2:c+sz+sy+2]
	return min(a[0], a[1], b[0], b[1], p[0], p[1], q[0], q[1]), max(a[0], a[1], b[0], b[1], p[0], p[1], q[0], q[1])
}

// accelerate lifts the gas by its density and heat and confines its vorticity (Fedkiw, Stam and Jensen, "Visual Simulation of Smoke", 2001) over dt.
func (g *gas) accelerate(vel [3][]float32, dt float64) {
	s := g.s
	nx, ny := s.NX, s.NY
	bd, bh := float32(s.o.BuoyancyDensity*buoyancyAccel*dt*0.5), float32(s.o.BuoyancyHeat*buoyancyAccel*dt*0.5)
	dens, heat := s.D.Density(), s.D.Temperature()
	s.pool.slices(s.NZ, func(k int) {
		for j := 1; j < ny; j++ {
			c := nx * (j + ny*k)
			v := vel[1][nx*(j+(ny+1)*k):][:nx]
			for i := range v {
				v[i] += float32(bd*(dens[c+i]+dens[c+i-nx])) + float32(bh*(heat[c+i]+heat[c+i-nx]))
			}
		}
	})
	if s.o.Vorticity > 0 {
		g.confine(vel, dt)
	}
}

// confine pushes the gas around the ridges of its vorticity, spinning up the eddies the grid loses. Cells on the domain's sides have no vorticity.
func (g *gas) confine(vel [3][]float32, dt float64) {
	s := g.s
	nx, ny, nz := s.NX, s.NY, s.NZ
	plane := nx * ny
	// Half for the central difference and half for averaging two faces.
	inv := float32(0.25 / s.DX)
	ux, vy, wz := vel[0], vel[1], vel[2]
	inside := func(fn func(c, i, j, k int)) {
		s.pool.slices(nz-2, func(k int) {
			k++
			for j := 1; j < ny-1; j++ {
				for i := 1; i < nx-1; i++ {
					fn(i+nx*(j+ny*k), i, j, k)
				}
			}
		})
	}
	length := func(x, y, z float32) float32 {
		return float32(math.Sqrt(float64(float32(x*x) + float32(y*y) + float32(z*z))))
	}
	inside(func(c, i, j, k int) {
		u := func(c int) float32 { return ux[c] + ux[c+1] }
		v := func(c int) float32 { return vy[c] + vy[c+nx] }
		w := func(c int) float32 { return wz[c] + wz[c+plane] }
		cu, cv := i+(nx+1)*(j+ny*k), i+nx*(j+(ny+1)*k)
		pu, pv := (nx+1)*ny, nx*(ny+1)
		x := float32(inv * ((w(c+nx) - w(c-nx)) - (v(cv+pv) - v(cv-pv))))
		y := float32(inv * ((u(cu+pu) - u(cu-pu)) - (w(c+1) - w(c-1))))
		z := float32(inv * ((v(cv+1) - v(cv-1)) - (u(cu+nx+1) - u(cu-nx-1))))
		g.vort[0][c], g.vort[1][c], g.vort[2][c], g.mag[c] = x, y, z, length(x, y, z)
	})
	str := float32(s.o.Vorticity * 10 * confineShare * s.DX * dt * 0.5)
	inside(func(c, _, _, _ int) {
		x, y, z := g.mag[c+1]-g.mag[c-1], g.mag[c+nx]-g.mag[c-nx], g.mag[c+plane]-g.mag[c-plane]
		m := float32(0)
		if l := length(x, y, z); l > 1e-6 {
			m = str / l
		}
		a, b, d := g.vort[0][c], g.vort[1][c], g.vort[2][c]
		g.force[0][c] = float32(m * (float32(y*d) - float32(z*b)))
		g.force[1][c] = float32(m * (float32(z*a) - float32(x*d)))
		g.force[2][c] = float32(m * (float32(x*b) - float32(y*a)))
	})
	s.pool.slices(nz, func(k int) {
		for j := range ny {
			c := nx * (j + ny*k)
			u := ux[(nx+1)*(j+ny*k):]
			for i := 1; i < nx; i++ {
				u[i] += g.force[0][c+i-1] + g.force[0][c+i]
			}
			if j > 0 {
				v := vy[nx*(j+(ny+1)*k):]
				for i := range nx {
					v[i] += g.force[1][c+i-nx] + g.force[1][c+i]
				}
			}
			if k > 0 {
				for i := range nx {
					wz[c+i] += g.force[2][c+i-plane] + g.force[2][c+i]
				}
			}
		}
	})
}

func sumOf(f []float32) float64 {
	sum := 0.0
	for _, v := range f {
		sum += float64(v)
	}
	return sum
}
