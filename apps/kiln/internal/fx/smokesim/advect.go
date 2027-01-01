package smokesim

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

// pool runs one job per z slice on up to GOMAXPROCS goroutines. Jobs write disjoint cells, so the result never depends on how they were scheduled.
type pool struct{ workers int }

func newPool(jobs int) *pool { return &pool{workers: max(1, min(runtime.GOMAXPROCS(0), jobs))} }

func (p *pool) slices(n int, fn func(k int)) {
	if p.workers <= 1 || n <= 1 {
		for k := range n {
			fn(k)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(p.workers, n) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				k := int(next.Add(1) - 1)
				if k >= n {
					return
				}
				fn(k)
			}
		}()
	}
	wg.Wait()
}

// lattice is a field's layout: its dimensions and the offset, in cells, of sample (0, 0, 0) from the domain's corner.
type lattice struct {
	nx, ny, nz int
	ox, oy, oz float64
}

func (s *Sim) cellLattice() lattice { return lattice{s.NX, s.NY, s.NZ, 0.5, 0.5, 0.5} }
func (s *Sim) uLattice() lattice    { return lattice{s.NX + 1, s.NY, s.NZ, 0, 0.5, 0.5} }
func (s *Sim) vLattice() lattice    { return lattice{s.NX, s.NY + 1, s.NZ, 0.5, 0, 0.5} }
func (s *Sim) wLattice() lattice    { return lattice{s.NX, s.NY, s.NZ + 1, 0.5, 0.5, 0} }

// corner returns the lower lattice index and the fraction along one axis for position x in cells, clamped to the lattice.
func corner(x, o float64, n int) (int, float64) {
	g := x - o
	if g <= 0 {
		return 0, 0
	}
	if g >= float64(n-1) {
		return max(n-2, 0), 1
	}
	i := int(g)
	return i, g - float64(i)
}

// sample is the trilinear value of f on l at (x, y, z) in cells, clamped to the lattice.
func sample[T float32 | float64](l lattice, f []T, x, y, z float64) float64 {
	i, fx := corner(x, l.ox, l.nx)
	j, fy := corner(y, l.oy, l.ny)
	k, fz := corner(z, l.oz, l.nz)
	sx, sy, sz := 1, l.nx, l.nx*l.ny
	c := i + l.nx*(j+l.ny*k)
	lerp := func(a, b T, t float64) float64 { return float64(a) + (float64(b)-float64(a))*t }
	lerp2 := func(a, b, t float64) float64 { return a + (b-a)*t }
	x00 := lerp(f[c], f[c+sx], fx)
	x10 := lerp(f[c+sy], f[c+sy+sx], fx)
	x01 := lerp(f[c+sz], f[c+sz+sx], fx)
	x11 := lerp(f[c+sz+sy], f[c+sz+sy+sx], fx)
	return lerp2(lerp2(x00, x10, fy), lerp2(x01, x11, fy), fz)
}

// Velocity is the velocity in m/s at (x, y, z), in cells from the domain's corner.
func (s *Sim) Velocity(x, y, z float64) (float64, float64, float64) {
	return sample(s.uLattice(), s.D.VelX(), x, y, z), sample(s.vLattice(), s.D.VelY(), x, y, z), sample(s.wLattice(), s.D.VelZ(), x, y, z)
}

// trace follows the velocity from (x, y, z) back over dt with a midpoint step, in cells, clamped to the domain.
func (s *Sim) trace(x, y, z, dt float64) (float64, float64, float64) {
	h := dt / s.DX
	u, v, w := s.Velocity(x, y, z)
	u, v, w = s.Velocity(x-0.5*h*u, y-0.5*h*v, z-0.5*h*w)
	return min(max(x-h*u, 0), float64(s.NX)), min(max(y-h*v, 0), float64(s.NY)), min(max(z-h*w, 0), float64(s.NZ))
}

// advectFire carries the fuel and reaction semi-Lagrangian along the velocity fluid3d moved density and heat with.
func (s *Sim) advectFire(dt float64) {
	cl := s.cellLattice()
	s.pool.slices(s.NZ, func(k int) {
		for j := range s.NY {
			for i := range s.NX {
				c := s.Cell(i, j, k)
				s.back[0][c], s.back[1][c], s.back[2][c] = s.trace(float64(i)+0.5, float64(j)+0.5, float64(k)+0.5, dt)
			}
		}
	})
	for _, f := range [][]float32{s.Fuel, s.React} {
		s.pool.slices(s.NZ, func(k int) {
			for c := k * s.NX * s.NY; c < (k+1)*s.NX*s.NY; c++ {
				s.scratch[c] = float32(sample(cl, f, s.back[0][c], s.back[1][c], s.back[2][c]))
			}
		})
		copy(f, s.scratch)
	}
}

// hash3 is a deterministic hash of a lattice point and seed in [0, 1).
func hash3(x, y, z int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(z)*0x165667B19E3779F9 ^ uint64(seed)*0x27D4EB2F165667C5
	h ^= h >> 33
	h *= 0xFF51AFD7ED558CCD
	h ^= h >> 33
	h *= 0xC4CEB9FE1A85EC53
	h ^= h >> 33
	return float64(h>>11) / (1 << 53)
}

// valueNoise4 is smooth value noise in [-1, 1] at (x, y, z), drifting with t.
func valueNoise4(x, y, z, t float64, seed int64) float64 {
	x, y, z = x+0.61*t, y-t, z+0.37*t
	fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
	ix, iy, iz := int(fx), int(fy), int(fz)
	sx, sy, sz := fade(x-fx), fade(y-fy), fade(z-fz)
	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }
	v := func(dx, dy, dz int) float64 { return hash3(ix+dx, iy+dy, iz+dz, seed) }
	a := lerp(lerp(v(0, 0, 0), v(1, 0, 0), sx), lerp(v(0, 1, 0), v(1, 1, 0), sx), sy)
	b := lerp(lerp(v(0, 0, 1), v(1, 0, 1), sx), lerp(v(0, 1, 1), v(1, 1, 1), sx), sy)
	return 2*lerp(a, b, sz) - 1
}

func fade(t float64) float64 { return t * t * (3 - 2*t) }
