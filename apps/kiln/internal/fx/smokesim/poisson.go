package smokesim

import "math"

// poisson solves the gas's pressure directly. The domain is a box of cubes without obstacles, so sines along x and z (cosines where the walls are closed) turn the pressure equation into one tridiagonal system along y per pair of waves (Hockney, "A Fast Direct Solution of Poisson's Equation Using Fourier Analysis", 1965). The transforms are plain matrix products, which at fluid3d's 128 cells a side cost about what its 64 Gauss-Seidel sweeps do and leave no divergence.
type poisson struct {
	nx, ny, nz int
	closed     bool
	pool       *pool
	wx, wz     waves
	p, q, up   []float64
}

// waves are the orthonormal eigenvectors of the second difference along one axis, wave m in row m, with their eigenvalues.
type waves struct {
	vec    []float64
	lambda []float64
}

func newWaves(n int, closed bool) waves {
	w := waves{vec: make([]float64, n*n), lambda: make([]float64, n)}
	for m := range n {
		row := w.vec[m*n:][:n]
		sum := 0.0
		for i := range row {
			if closed {
				row[i] = math.Cos(math.Pi * float64(m) * (float64(i) + 0.5) / float64(n))
			} else {
				row[i] = math.Sin(math.Pi * float64((m+1)*(i+1)) / float64(n+1))
			}
			sum += float64(row[i] * row[i])
		}
		for i := range row {
			row[i] /= math.Sqrt(sum)
		}
		if closed {
			w.lambda[m] = 2 - float64(2*math.Cos(math.Pi*float64(m)/float64(n)))
		} else {
			w.lambda[m] = 2 - float64(2*math.Cos(math.Pi*float64(m+1)/float64(n+1)))
		}
	}
	return w
}

func newPoisson(nx, ny, nz int, closed bool, p *pool) *poisson {
	n := nx * ny * nz
	return &poisson{nx: nx, ny: ny, nz: nz, closed: closed, pool: p, wx: newWaves(nx, closed), wz: newWaves(nz, closed), p: make([]float64, n), q: make([]float64, n), up: make([]float64, n)}
}

// project takes the divergence out of the face velocities vel. Outside an open domain the pressure is 0; a closed one's wall faces must already be still.
func (s *poisson) project(vel [3][]float32) {
	nx, ny, nz := s.nx, s.ny, s.nz
	plane := nx * ny
	u, v, w := vel[0], vel[1], vel[2]
	s.pool.slices(nz, func(k int) {
		for j := range ny {
			c := nx * (j + ny*k)
			ur, v0, v1 := u[(nx+1)*(j+ny*k):], v[nx*(j+(ny+1)*k):], v[nx*(j+1+(ny+1)*k):]
			for i := range nx {
				s.q[c+i] = (float64(ur[i]) - float64(ur[i+1])) + (float64(v0[i]) - float64(v1[i])) + (float64(w[c+i]) - float64(w[c+i+plane]))
			}
		}
	})
	s.solve()
	p := s.p
	// drop lowers the speed through a face by the pressure it climbs from a to b.
	drop := func(f *float32, a, b float64) { *f = float32(float64(*f) - (b - a)) }
	s.pool.slices(nz+1, func(k int) {
		for j := range ny {
			c := nx * (j + ny*k)
			for i := range nx {
				switch {
				case k > 0 && k < nz:
					drop(&w[c+i], p[c+i-plane], p[c+i])
				case s.closed:
				case k == 0:
					drop(&w[c+i], 0, p[c+i])
				default:
					drop(&w[c+i], p[c+i-plane], 0)
				}
			}
			if k == nz {
				continue
			}
			ur, v0 := u[(nx+1)*(j+ny*k):], v[nx*(j+(ny+1)*k):]
			for i := 1; i < nx; i++ {
				drop(&ur[i], p[c+i-1], p[c+i])
			}
			if !s.closed {
				drop(&ur[0], 0, p[c])
				drop(&ur[nx], p[c+nx-1], 0)
			}
			for i := range nx {
				if j > 0 {
					drop(&v0[i], p[c+i-nx], p[c+i])
				} else if !s.closed {
					drop(&v0[i], 0, p[c+i])
				}
				if j == ny-1 && !s.closed {
					drop(&v0[i+nx], p[c+i], 0)
				}
			}
		}
	})
}

// solve sets p to the pressure whose negated Laplacian, in cells, is q.
func (s *poisson) solve() {
	s.alongX(s.q, s.p, false)
	s.alongZ(s.p, s.q, false)
	s.columns(s.q)
	s.alongZ(s.q, s.p, true)
	s.alongX(s.p, s.q, true)
	s.p, s.q = s.q, s.p
}

// alongX writes the rows of in as waves along x to out, or back from waves.
func (s *poisson) alongX(in, out []float64, back bool) {
	n := s.nx
	s.pool.slices(s.nz, func(k int) {
		for j := range s.ny {
			c := n * (j + s.ny*k)
			a, b := in[c:][:n], out[c:][:n]
			if back {
				clear(b)
				for m, x := range a {
					row := s.wx.vec[m*n:][:n]
					for i := range b {
						b[i] += float64(x * row[i])
					}
				}
				continue
			}
			for m := range b {
				row := s.wx.vec[m*n:][:n]
				sum := 0.0
				for i, x := range a {
					sum += float64(x * row[i])
				}
				b[m] = sum
			}
		}
	})
}

// alongZ is alongX along z, a row along x at a time.
func (s *poisson) alongZ(in, out []float64, back bool) {
	n, nx, plane := s.nz, s.nx, s.nx*s.ny
	s.pool.slices(n, func(m int) {
		clear(out[m*plane:][:plane])
		for k := range n {
			x := s.wz.vec[m*n+k]
			if back {
				x = s.wz.vec[k*n+m]
			}
			for j := range s.ny {
				a, b := in[k*plane+j*nx:][:nx], out[m*plane+j*nx:][:nx]
				for i := range b {
					b[i] += float64(x * a[i])
				}
			}
		}
	})
}

// columns solves the tridiagonal system along y of each pair of waves in place, by elimination.
func (s *poisson) columns(f []float64) {
	nx, ny := s.nx, s.ny
	s.pool.slices(s.nz, func(k int) {
		f, up := f[k*nx*ny:][:nx*ny], s.up[k*nx*ny:][:nx*ny]
		for j := range ny {
			for i := range nx {
				diag := 2 + s.wx.lambda[i] + s.wz.lambda[k]
				if s.closed {
					if j == 0 {
						diag--
					}
					if j == ny-1 {
						diag--
					}
					if i == 0 && j == 0 && k == 0 {
						// Between closed walls only differences of pressure matter; this pins the constant.
						diag++
					}
				}
				c := i + j*nx
				if j > 0 {
					diag -= up[c-nx]
					f[c] += f[c-nx]
				}
				up[c] = 1 / diag
				f[c] *= up[c]
			}
		}
		for j := ny - 2; j >= 0; j-- {
			for i := range nx {
				c := i + j*nx
				f[c] += float64(up[c] * f[c+nx])
			}
		}
	})
}
