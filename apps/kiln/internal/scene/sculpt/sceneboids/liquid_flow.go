package sceneboids

import (
	"math"
	"slices"
)

// The steps of the CPU solver. Particles are kept in the order of their cells, so what a particle touches lies near what the one before it touched, and every loop either writes only its own rows or works on layers far enough apart, so the result does not depend on how many cores run it.
const (
	// liquidSlab is how many layers of cells one task of particlesToGrid takes. A particle reaches one layer beyond its own, so every other task may run at once.
	liquidSlab = 4
	// liquidStepCells is how many cells the fastest particle may cross in a step on a grid of liquidStepGrid cells or fewer; finer ones take the same steps in time rather than in cells, up to liquidStepMax cells.
	liquidStepGrid = 64
	liquidStepMax  = 3
	// liquidExtrapolation is how many faces beyond the liquid its velocity is carried, which the midpoint of the longest step stays within.
	liquidExtrapolation = 3
)

// stepCells is how many cells the fastest particle may cross in one step. The GPU solver, which looks for obstacles only where a particle ends up, keeps to one.
func (s *liquidSim) stepCells() float64 {
	if s.gpu != nil {
		return 1
	}
	return min(max(float64(s.opts.Resolution)/liquidStepGrid, 1), liquidStepMax)
}

// sortParticles orders the particles by cell, keeping the order of those in one cell, and counts them: count holds each cell's and layer the first particle of each z layer.
func (s *liquidSim) sortParticles() {
	n := len(s.pos)
	if cap(s.posNext) < n {
		s.posNext, s.velNext = make([][3]float64, n, cap(s.pos)), make([][3]float64, n, cap(s.pos))
	}
	pos, vel := s.posNext[:n], s.velNext[:n]
	var ids []int32
	if s.ids != nil {
		for len(s.ids) < n {
			s.ids = append(s.ids, int32(len(s.ids)))
		}
		ids = make([]int32, n)
	}
	// First into layers, each block of particles to its own places, then within each layer into cells.
	const block = 1 << 16
	blocks := (n + block - 1) / block
	at := make([]int32, blocks*s.nz)
	layerOf := func(p [3]float64) int { return min(max(int((p[2]-s.lo[2])/s.h), 0), s.nz-1) }
	parallelBlocks(n, block, func(b, lo, hi int) {
		h := at[b*s.nz : (b+1)*s.nz]
		for _, p := range s.pos[lo:hi] {
			h[layerOf(p)]++
		}
	})
	s.layer = slices.Grow(s.layer[:0], s.nz+1)[:s.nz+1]
	var sum int32
	for k := range s.nz {
		s.layer[k] = sum
		for b := range blocks {
			sum, at[b*s.nz+k] = sum+at[b*s.nz+k], sum
		}
	}
	s.layer[s.nz] = sum
	parallelBlocks(n, block, func(b, lo, hi int) {
		h := at[b*s.nz : (b+1)*s.nz]
		for i := lo; i < hi; i++ {
			k := layerOf(s.pos[i])
			pos[h[k]], vel[h[k]] = s.pos[i], s.vel[i]
			if ids != nil {
				ids[h[k]] = s.ids[i]
			}
			h[k]++
		}
	})
	clear(s.count)
	parallelBlocks(s.nz, 1, func(_, k, _ int) {
		lo, hi := s.layer[k], s.layer[k+1]
		if lo == hi {
			return
		}
		count := s.count[k*s.nx*s.ny : (k+1)*s.nx*s.ny]
		cells := make([]int32, hi-lo)
		for i := lo; i < hi; i++ {
			c := int32(s.CellOf(pos[i]) - k*s.nx*s.ny)
			cells[i-lo] = c
			count[c]++
		}
		next := make([]int32, len(count))
		at := lo
		for c, m := range count {
			next[c] = at
			at += m
		}
		for i := lo; i < hi; i++ {
			c := cells[i-lo]
			s.pos[next[c]], s.vel[next[c]] = pos[i], vel[i]
			if ids != nil {
				s.ids[next[c]] = ids[i]
			}
			next[c]++
		}
	})
}

// facePoint is where grid position g, in cells from the corner of the domain, lies among the faces of fc: the index of the lowest of the eight faces round it and how far past it the point is along each axis.
func facePoint(fc *faceComponent, g [3]float64) (int, float64, float64, float64) {
	x := min(max(g[0]-fc.off[0], 0), float64(fc.n[0]-1))
	y := min(max(g[1]-fc.off[1], 0), float64(fc.n[1]-1))
	z := min(max(g[2]-fc.off[2], 0), float64(fc.n[2]-1))
	i, j, k := min(int(x), fc.n[0]-2), min(int(y), fc.n[1]-2), min(int(z), fc.n[2]-2)
	return i + fc.n[0]*(j+fc.n[1]*k), x - float64(i), y - float64(j), z - float64(k)
}

// faceValue interpolates v between the eight faces from at on, rows row apart and layers layer apart.
func faceValue(v []float64, at, row, layer int, x, y, z float64) float64 {
	a, b := v[at:at+2:at+2], v[at+row:at+row+2:at+row+2]
	c, d := v[at+layer:at+layer+2:at+layer+2], v[at+layer+row:at+layer+row+2:at+layer+row+2]
	p := a[0] + x*(a[1]-a[0])
	q := b[0] + x*(b[1]-b[0])
	r := c[0] + x*(c[1]-c[0])
	t := d[0] + x*(d[1]-d[0])
	p += y * (q - p)
	r += y * (t - r)
	return p + z*(r-p)
}

// gridPoint is world point p in cells from the corner of the domain.
func (s *liquidSim) gridPoint(p [3]float64) [3]float64 {
	return [3]float64{(p[0] - s.lo[0]) / s.h, (p[1] - s.lo[1]) / s.h, (p[2] - s.lo[2]) / s.h}
}

// particlesToGrid sorts the particles, averages their velocities onto the faces and marks the cells that hold any as liquid.
func (s *liquidSim) particlesToGrid() {
	s.sortParticles()
	comps := s.components()
	parallelBlocks(6, 1, func(b, _, _ int) {
		if fc := &comps[b/2]; b%2 == 0 {
			clear(fc.val)
		} else {
			clear(fc.wt)
		}
	})
	slabs := (s.nz + liquidSlab - 1) / liquidSlab
	for odd := range 2 {
		parallelBlocks((slabs+1-odd)/2, 1, func(b, _, _ int) {
			k := (2*b + odd) * liquidSlab
			lo, hi := s.layer[k], s.layer[min(k+liquidSlab, s.nz)]
			for ci := range comps {
				fc := &comps[ci]
				row, layer, val, wt := fc.n[0], fc.n[0]*fc.n[1], fc.val, fc.wt
				for pi := lo; pi < hi; pi++ {
					at, x, y, z := facePoint(fc, s.gridPoint(s.pos[pi]))
					v := s.vel[pi][fc.axis]
					for d := range 4 {
						w, f := 1-y, at
						if d&1 != 0 {
							w, f = y, f+row
						}
						if d&2 == 0 {
							w *= 1 - z
						} else {
							w *= z
							f += layer
						}
						a, b := w*(1-x), w*x
						val[f] += a * v
						val[f+1] += b * v
						wt[f] += a
						wt[f+1] += b
					}
				}
			}
		})
	}
	for ci := range comps {
		fc := &comps[ci]
		parallelBlocks(len(fc.val), pressureBlock, func(_, lo, hi int) {
			for i := lo; i < hi; i++ {
				if fc.wt[i] > 1e-9 {
					fc.val[i] /= fc.wt[i]
				} else {
					fc.val[i] = 0
				}
			}
		})
	}
	parallelBlocks(len(s.fluid), pressureBlock, func(_, lo, hi int) {
		for c := lo; c < hi; c++ {
			s.fluid[c] = s.count[c] > 0 && !s.solid[c]
		}
	})
	s.loosen()
}

// wallFace is a face on a wall or an obstacle, with the speed the liquid has through it.
type wallFace struct {
	at    int32
	speed float64
	// under is the cell beneath a ceiling's face, and -1 elsewhere.
	under int32
}

// ceilingFilm is how many cells of liquid under a ceiling are a film that falls off it: nothing but the liquid beneath it holds liquid up there, where a face that lets none through would hang it like paint.
const ceilingFilm = 3

// down is the axis gravity pulls along most, and which way.
func (s *liquidSim) down() (axis, way int) {
	g := s.opts.Gravity
	for c := range g {
		if math.Abs(g[c]) > math.Abs(g[axis]) {
			axis = c
		}
	}
	switch {
	case g[axis] < 0:
		return axis, -1
	case g[axis] > 0:
		return axis, 1
	}
	return 0, 0
}

// loosen marks the liquid cells of the films under still ceilings in s.loose.
func (s *liquidSim) loosen() {
	axis, way := s.down()
	if s.loose == nil {
		s.loose = make([]bool, len(s.fluid))
	}
	if way == 0 {
		return
	}
	size, step := [3]int{s.nx, s.ny, s.nz}, [3]int{1, s.nx, s.nx * s.ny}[axis]*way
	parallelBlocks(s.nz, 1, func(_, k, _ int) {
		for j := range s.ny {
			for i := range s.nx {
				c, x := s.Cell(i, j, k), [3]int{i, j, k}[axis]
				s.loose[c] = false
				if !s.fluid[c] {
					continue
				}
				if up := x - way; up >= 0 && up < size[axis] && (!s.solid[c-step] || s.solidVel != nil) {
					continue
				}
				for d := 1; d <= ceilingFilm; d++ {
					if at := x + d*way; at < 0 || at >= size[axis] || s.solid[c+d*step] {
						break
					}
					if !s.fluid[c+d*step] {
						s.loose[c] = true
						break
					}
				}
			}
		}
	})
}

// enforceBoundaries zeroes the normal velocity on the domain walls and sets it to the obstacle's on faces touching an obstacle cell. Loose liquid under a ceiling may only leave it.
func (s *liquidSim) enforceBoundaries() {
	comps := s.components()
	axis, way := s.down()
	if s.walls == nil {
		s.walls = make([][]wallFace, 3*(s.nz+1))
		parallelBlocks(len(s.walls), 1, func(b, _, _ int) {
			fc, k := &comps[b/(s.nz+1)], b%(s.nz+1)
			if k >= fc.n[2] {
				return
			}
			for j := range fc.n[1] {
				for i := range fc.n[0] {
					if a, c := s.faceCells(fc.axis, i, j, k); a < 0 || c < 0 || s.solid[a] || s.solid[c] {
						f := wallFace{at: int32(faceIndex(fc, i, j, k)), speed: s.solidSpeed(a, c, fc.axis), under: -1}
						if fc.axis == axis && way < 0 {
							f.under = int32(a)
						} else if fc.axis == axis && way > 0 {
							f.under = int32(c)
						}
						s.walls[b] = append(s.walls[b], f)
					}
				}
			}
		})
	}
	parallelBlocks(len(s.walls), 1, func(b, _, _ int) {
		val := comps[b/(s.nz+1)].val
		for _, f := range s.walls[b] {
			if f.under >= 0 && s.loose[f.under] {
				val[f.at] = float64(way) * max(float64(way)*val[f.at], 0)
				continue
			}
			val[f.at] = f.speed
		}
	})
}

// wetFaces marks the faces of fc that border liquid in s.valid and returns it with the rows along x that have any.
func (s *liquidSim) wetFaces(fc *faceComponent) (valid, rows []bool) {
	if n := len(s.uw); len(s.valid) < max(n, len(s.vw), len(s.ww)) {
		s.valid = make([]bool, max(n, len(s.vw), len(s.ww)))
	}
	valid, rows = s.valid[:len(fc.val)], make([]bool, fc.n[1]*fc.n[2])
	back := [3]int{1, s.nx, s.nx * s.ny}[fc.axis]
	parallelBlocks(fc.n[2], 1, func(_, k, _ int) {
		for j := range fc.n[1] {
			row := valid[faceIndex(fc, 0, j, k):][:fc.n[0]]
			any := false
			for i := range row {
				// The cell beyond the face and the one before it.
				x := [3]int{i, j, k}
				wet := x[fc.axis] < fc.n[fc.axis]-1 && s.fluid[s.Cell(i, j, k)]
				if !wet && x[fc.axis] > 0 {
					wet = s.fluid[s.Cell(i, j, k)-back]
				}
				row[i] = wet
				any = any || wet
			}
			rows[j+fc.n[1]*k] = any
		}
	})
	return valid, rows
}

// nearRows marks the rows in rows and the four beside each.
func nearRows(rows []bool, ny, nz int) []bool {
	out := make([]bool, len(rows))
	for k := range nz {
		for j := range ny {
			r := j + ny*k
			out[r] = rows[r] || (j > 0 && rows[r-1]) || (j < ny-1 && rows[r+1]) || (k > 0 && rows[r-ny]) || (k < nz-1 && rows[r+ny])
		}
	}
	return out
}

// extrapolate carries velocities a few faces from the liquid into the air, so particles at the surface sample a meaningful field.
func (s *liquidSim) extrapolate() {
	comps := s.components()
	type newFace struct {
		at int32
		v  float64
	}
	for ci := range comps {
		fc := &comps[ci]
		valid, rows := s.wetFaces(fc)
		row, layer := fc.n[0], fc.n[0]*fc.n[1]
		for range liquidExtrapolation {
			rows = nearRows(rows, fc.n[1], fc.n[2])
			found := make([][]newFace, fc.n[2])
			parallelBlocks(fc.n[2], 1, func(_, k, _ int) {
				for j := range fc.n[1] {
					if !rows[j+fc.n[1]*k] {
						continue
					}
					base := faceIndex(fc, 0, j, k)
					for i := range fc.n[0] {
						f := base + i
						if valid[f] {
							continue
						}
						var sum float64
						nn := 0
						add := func(ok bool, g int) {
							if ok && valid[g] {
								sum += fc.val[g]
								nn++
							}
						}
						add(i > 0, f-1)
						add(i < fc.n[0]-1, f+1)
						add(j > 0, f-row)
						add(j < fc.n[1]-1, f+row)
						add(k > 0, f-layer)
						add(k < fc.n[2]-1, f+layer)
						if nn > 0 {
							found[k] = append(found[k], newFace{int32(f), sum / float64(nn)})
						}
					}
				}
			})
			parallelBlocks(fc.n[2], 1, func(_, k, _ int) {
				for _, f := range found[k] {
					fc.val[f.at], valid[f.at] = f.v, true
				}
			})
		}
	}
}

// diffuse applies kinematic viscosity to the faces bordering liquid with backward-Euler Jacobi iterations, unconditionally stable at any viscosity.
func (s *liquidSim) diffuse(dt float64) {
	alpha := s.opts.Viscosity * dt / (s.h * s.h)
	comps := s.components()
	for ci := range comps {
		fc := &comps[ci]
		active, rows := s.wetFaces(fc)
		row, layer := fc.n[0], fc.n[0]*fc.n[1]
		src := append([]float64(nil), fc.val...)
		cur := append([]float64(nil), fc.val...)
		next := append([]float64(nil), fc.val...)
		for range 20 {
			parallelBlocks(fc.n[2], 1, func(_, k, _ int) {
				for j := range fc.n[1] {
					if !rows[j+fc.n[1]*k] {
						continue
					}
					base := faceIndex(fc, 0, j, k)
					for i := range fc.n[0] {
						f := base + i
						if !active[f] {
							continue
						}
						var sum float64
						nn := 0
						add := func(ok bool, g int) {
							if ok {
								sum += cur[g]
								nn++
							}
						}
						add(i > 0, f-1)
						add(i < fc.n[0]-1, f+1)
						add(j > 0, f-row)
						add(j < fc.n[1]-1, f+row)
						add(k > 0, f-layer)
						add(k < fc.n[2]-1, f+layer)
						next[f] = (src[f] + alpha*sum) / (1 + alpha*float64(nn))
					}
				}
			})
			cur, next = next, cur
		}
		copy(fc.val, cur)
	}
}

// Project makes the liquid's velocity divergence-free, with zero pressure in air cells (the free surface) and no flow through walls and obstacles; cells whose particle density strays from the rest density get a target divergence that moves it back, so FLIP's particle drift neither clumps nor inflates the liquid.
func (s *liquidSim) Project(dt float64) {
	open := func(i, j, k int) bool {
		return i >= 0 && j >= 0 && k >= 0 && i < s.nx && j < s.ny && k < s.nz && !s.solid[s.Cell(i, j, k)]
	}
	sides := [6][3]int{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}}
	openSides := func(i, j, k int) float32 {
		var d float32
		for _, e := range sides {
			if open(i+e[0], j+e[1], k+e[2]) {
				d++
			}
		}
		if s.loose[s.Cell(i, j, k)] {
			// Its ceiling is as good as air.
			d++
		}
		return d
	}
	// A cell shut in by obstacles on every side has no row.
	system := newLiquidPressure([3]int{s.nx, s.ny, s.nz}, func(c int) bool {
		return s.fluid[c] && openSides(c%s.nx, c/s.nx%s.ny, c/(s.nx*s.ny)) > 0
	}, openSides)
	l := system.levels[0]
	if l.n == 0 {
		return
	}
	correction := s.densityCorrection(dt)
	rhs := make([]float64, l.n)
	parallelBlocks(l.n, pressureBlock, func(_, lo, hi int) {
		for a := lo; a < hi; a++ {
			c := int(l.cells[a])
			i, j, k := l.place(c)
			div := (s.u[s.uIdx(i+1, j, k)] - s.u[s.uIdx(i, j, k)] + s.v[s.vIdx(i, j+1, k)] - s.v[s.vIdx(i, j, k)] + s.w[s.wIdx(i, j, k+1)] - s.w[s.wIdx(i, j, k)]) / s.h
			// An overfull cell spreads out anywhere; an underfull one contracts only inside the liquid, since a surface cell is rightly part full.
			excess := float64(s.count[c])/liquidParticlesPerCell - 1
			if excess < 0 {
				for _, d := range sides {
					if x, y, z := i+d[0], j+d[1], k+d[2]; open(x, y, z) && !s.fluid[s.Cell(x, y, z)] {
						excess = 0
						break
					}
				}
			}
			div -= correction * min(max(excess, -1), 1) / dt
			rhs[a] = -div * s.h * s.h / dt
		}
	})
	p, _ := system.solve(rhs)
	scale := dt / s.h
	comps := s.components()
	if axis, way := s.down(); way != 0 {
		fc := &comps[axis]
		parallelBlocks(l.n, pressureBlock, func(_, lo, hi int) {
			for a := lo; a < hi; a++ {
				if c := int(l.cells[a]); s.loose[c] {
					x := [3]int{c % s.nx, c / s.nx % s.ny, c / (s.nx * s.ny)}
					if way < 0 {
						x[axis]++
					}
					fc.val[faceIndex(fc, x[0], x[1], x[2])] -= float64(way) * scale * p[a]
				}
			}
		})
	}
	at := func(c int) float64 {
		if a := l.index[c]; a >= 0 {
			return p[a]
		}
		return 0
	}
	for ci := range comps {
		fc := &comps[ci]
		back := [3]int{1, s.nx, s.nx * s.ny}[fc.axis]
		parallelBlocks(s.nz, 1, func(_, k, _ int) {
			if fc.axis == 2 && k == 0 {
				return
			}
			for j := range s.ny {
				if fc.axis == 1 && j == 0 {
					continue
				}
				for i := range s.nx {
					if fc.axis == 0 && i == 0 {
						continue
					}
					b := s.Cell(i, j, k)
					a := b - back
					if (s.fluid[a] || s.fluid[b]) && !s.solid[a] && !s.solid[b] {
						fc.val[faceIndex(fc, i, j, k)] -= scale * (at(b) - at(a))
					}
				}
			}
		})
	}
}

// velocityAt samples the faces at world point p.
func (s *liquidSim) velocityAt(comps *[3]faceComponent, p [3]float64) [3]float64 {
	var v [3]float64
	g := s.gridPoint(p)
	for c := range comps {
		fc := &comps[c]
		at, x, y, z := facePoint(fc, g)
		v[c] = faceValue(fc.val, at, fc.n[0], fc.n[0]*fc.n[1], x, y, z)
	}
	return v
}

// moveParticles gives the particles what the step changed of the grid's velocity, FLIP blended with PIC, and moves them through it by midpoint RK2. It keeps them out of the walls and obstacles, dropping the velocity that points into them. A particle that enters an obstacle stops where its path crossed the surface, so it cannot be pushed out through a face the obstacle shares with a wall.
func (s *liquidSim) moveParticles(dt float64) {
	comps := s.components()
	reach := s.stepCells()
	parallelBlocks(len(s.pos), pressureBlock, func(_, lo, hi int) {
		for pi := lo; pi < hi; pi++ {
			p := s.pos[pi]
			g := s.gridPoint(p)
			var v1 [3]float64
			for c := range comps {
				fc := &comps[c]
				at, x, y, z := facePoint(fc, g)
				row, layer := fc.n[0], fc.n[0]*fc.n[1]
				now := faceValue(fc.val, at, row, layer, x, y, z)
				was := faceValue(fc.old, at, row, layer, x, y, z)
				v1[c] = now
				s.vel[pi][c] = liquidFLIPRatio*(s.vel[pi][c]+now-was) + (1-liquidFLIPRatio)*now
			}
			if s.obstacle == nil || s.obstacle.Sample(s, p) > (1+reach)*s.h {
				v2 := s.velocityAt(&comps, [3]float64{p[0] + 0.5*dt*v1[0], p[1] + 0.5*dt*v1[1], p[2] + 0.5*dt*v1[2]})
				for c := range 3 {
					p[c] += dt * v2[c]
				}
				s.clampWalls(&p, &s.vel[pi])
				s.pos[pi] = p
				continue
			}
			// Near an obstacle no stride is longer than a cell, so none steps over a wall.
			strides := int(math.Ceil(reach))
			part := dt / float64(strides)
			for range strides {
				old := p
				v := s.velocityAt(&comps, p)
				v = s.velocityAt(&comps, [3]float64{p[0] + 0.5*part*v[0], p[1] + 0.5*part*v[1], p[2] + 0.5*part*v[2]})
				for c := range 3 {
					p[c] += part * v[c]
				}
				s.clampWalls(&p, &s.vel[pi])
				if s.obstacle.Sample(s, p) < s.h {
					s.pushOut(old, &p, &s.vel[pi], part)
				}
			}
			s.pos[pi] = p
		}
	})
}

// topSpeed is the speed of the fastest particle.
func (s *liquidSim) topSpeed() float64 {
	tops := make([]float64, (len(s.vel)+pressureBlock-1)/pressureBlock)
	parallelBlocks(len(s.vel), pressureBlock, func(b, lo, hi int) {
		var t float64
		for _, v := range s.vel[lo:hi] {
			t = max(t, v[0]*v[0]+v[1]*v[1]+v[2]*v[2])
		}
		tops[b] = t
	})
	var t float64
	for _, v := range tops {
		t = max(t, v)
	}
	return math.Sqrt(t)
}
