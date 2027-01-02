package smokesim

import (
	"math"
	"sync"
)

// The eddies are one periodic tile of a swirling vector field: the curl of a smooth random potential, which makes it free of sources, so that gas it moves neither gathers nor thins (Bridson, Hourihan and Nordenstam, "Curl-Noise for Procedural Fluid Flow", 2007). tilePeriod is its period in eddies and tileFine the samples across one.
const (
	tilePeriod = 16
	tileFine   = 4
	tileSide   = tilePeriod * tileFine
)

// eddyTile holds the three components of the eddies, scaled to a mean square of 1 each over the tile.
var eddyTile = sync.OnceValue(func() *[3][]float32 {
	wrap := func(i, n int) int { return ((i % n) + n) % n }
	// A quadratic B-spline through random knots is smooth enough for its curl to be continuous.
	var knots [3][]float64
	for a := range knots {
		knots[a] = make([]float64, tilePeriod*tilePeriod*tilePeriod)
		for c := range knots[a] {
			knots[a][c] = 2*hash3(c%tilePeriod, c/tilePeriod%tilePeriod, c/tilePeriod/tilePeriod, int64(a)) - 1
		}
	}
	type tap struct {
		at [3]int
		w  [3]float64
	}
	taps := make([]tap, tileSide)
	for i := range taps {
		x := (float64(i)+0.5)/tileFine - 0.5
		f := math.Floor(x + 0.5)
		t := x - f
		taps[i] = tap{[3]int{wrap(int(f)-1, tilePeriod), wrap(int(f), tilePeriod), wrap(int(f)+1, tilePeriod)}, [3]float64{0.5 * (0.5 - t) * (0.5 - t), 0.75 - t*t, 0.5 * (0.5 + t) * (0.5 + t)}}
	}
	n := tileSide * tileSide * tileSide
	var pot [3][]float64
	for a := range pot {
		pot[a] = make([]float64, n)
		c := 0
		for k := range tileSide {
			for j := range tileSide {
				for i := range tileSide {
					v := 0.0
					for p := range 3 {
						for q := range 3 {
							row := tilePeriod * (taps[j].at[q] + tilePeriod*taps[k].at[p])
							v += taps[k].w[p] * taps[j].w[q] * (taps[i].w[0]*knots[a][row+taps[i].at[0]] + taps[i].w[1]*knots[a][row+taps[i].at[1]] + taps[i].w[2]*knots[a][row+taps[i].at[2]])
						}
					}
					pot[a][c] = v
					c++
				}
			}
		}
	}
	out, curls, sum := new([3][]float32), [3][]float64{}, 0.0
	at := func(a, i, j, k int) float64 {
		return pot[a][wrap(i, tileSide)+tileSide*(wrap(j, tileSide)+tileSide*wrap(k, tileSide))]
	}
	for a := range out {
		out[a] = make([]float32, n)
		b, d := (a+1)%3, (a+2)%3
		curl, c := make([]float64, n), 0
		for k := range tileSide {
			for j := range tileSide {
				for i := range tileSide {
					p := [3]int{i, j, k}
					var e, f [3]int
					e[b], f[d] = 1, 1
					v := at(d, p[0]+e[0], p[1]+e[1], p[2]+e[2]) - at(d, p[0]-e[0], p[1]-e[1], p[2]-e[2]) - at(b, p[0]+f[0], p[1]+f[1], p[2]+f[2]) + at(b, p[0]-f[0], p[1]-f[1], p[2]-f[2])
					curl[c] = v
					sum += v * v
					c++
				}
			}
		}
		curls[a] = curl
	}
	// One scale for the three: a scale each would leave sources.
	scale := 1 / math.Sqrt(sum/float64(3*n))
	for a, curl := range curls {
		for c, v := range curl {
			out[a][c] = float32(v * scale)
		}
	}
	return out
})

// eddy is the field at (x, y, z) in eddies.
func eddy(t *[3][]float32, x, y, z float64) (float32, float32, float32) {
	split := func(v float64) (int, int, float32) {
		v = v*tileFine - 0.5
		f := math.Floor(v)
		i := int(f) & (tileSide - 1)
		return i, (i + 1) & (tileSide - 1), float32(v - f)
	}
	i, i1, fx := split(x)
	j, j1, fy := split(y)
	k, k1, fz := split(z)
	a, b, c, d := tileSide*(j+tileSide*k), tileSide*(j1+tileSide*k), tileSide*(j+tileSide*k1), tileSide*(j1+tileSide*k1)
	var out [3]float32
	for n, f := range t {
		p := f[a+i] + (f[a+i1]-f[a+i])*fx
		q := f[b+i] + (f[b+i1]-f[b+i])*fx
		r := f[c+i] + (f[c+i1]-f[c+i])*fx
		s := f[d+i] + (f[d+i1]-f[d+i])*fx
		p += (q - p) * fy
		r += (s - r) * fy
		out[n] = p + (r-p)*fz
	}
	return out[0], out[1], out[2]
}

// The turbulence stirs the gas wherever there is some, not only at its source, with eddies from stirLargest of the emitter's size down to two cells, each half the size of the last, so that a jet breaks up along its whole length instead of swinging as one. stirRate is how often a second it adds its speed in full. A fire on a disc, a box or a plane is stirred at its foot only by stirFoot of that and in full from stirRise of its size up, so that one body stands on the fuel and breaks into tongues above, and by eddies that push 2^stirTilt times harder for each halving, which tear the tongues rather than bend the fire.
const (
	stirLargest = 0.5
	stirRate    = 16
	stirSeed    = 53
	stirFoot    = 0.2
	stirRise    = 2.5
	stirTilt    = 0.5
)

// stir pushes the gas by the turbulence over dt.
func (s *Sim) stir(dt float64) {
	turb := s.o.Turbulence
	if turb <= 0 || len(s.o.Emitters) == 0 {
		return
	}
	size := 0.0
	for _, e := range s.o.Emitters {
		size = max(size, min(e.Size[0], max(e.Size[2], e.Size[0]*0.25)))
		if e.Shape == ShapeSphere || e.Shape == ShapeMesh {
			size = max(size, e.Size[0], e.Size[1], e.Size[2])
		}
	}
	var waves []float64
	for w := size * stirLargest / s.DX; len(waves) == 0 || w >= 2; w /= 2 {
		waves = append(waves, max(w, 2))
	}
	dens, heat := s.D.Density(), s.D.Temperature()
	// The eddies ride on the gas at the pace most of it keeps.
	vy, mass, up := s.D.VelY(), 0.0, 0.0
	gasAt := func(c int) float64 { return min(float64(dens[c])+float64(heat[c]), 1) }
	for k := range s.NZ {
		for j := range s.NY {
			for i := range s.NX {
				c := s.Cell(i, j, k)
				if g := gasAt(c); g > 0 {
					mass += g
					up += g * float64(vy[i+s.NX*(j+(s.NY+1)*k)])
				}
			}
		}
	}
	if mass > 0 {
		s.rode += up / mass * dt / s.DX
	}
	tile, amp := eddyTile(), turb*stirRate*dt/math.Sqrt(float64(len(waves)))
	n := s.NX * s.NY * s.NZ
	if s.push[0] == nil {
		for a := range s.push {
			s.push[a] = make([]float32, n)
		}
	}
	tilt, sum := make([]float32, len(waves)), 0.0
	for o := range tilt {
		h := 1.0
		if s.o.Flow != FlowSmoke {
			h = math.Exp2(float64(o) * stirTilt)
		}
		tilt[o], sum = float32(h), sum+h*h
	}
	for o := range tilt {
		tilt[o] *= float32(math.Sqrt(float64(len(waves)) / sum))
	}
	low := make([]float64, s.NY)
	for j := range low {
		low[j] = 1
		if s.o.Flow != FlowSmoke {
			foot := math.Inf(1)
			for _, e := range s.o.Emitters {
				if e.Shape != ShapeSphere && e.Shape != ShapeMesh {
					foot = min(foot, e.Center[1]-e.Size[1]/2)
				}
			}
			if math.IsInf(foot, 1) {
				continue
			}
			low[j] = stirFoot + (1-stirFoot)*fade(min(max(((float64(j)+0.5)*s.DX-foot)/(stirRise*size), 0), 1))
		}
	}
	s.pool.slices(s.NZ, func(k int) {
		for j := range s.NY {
			for i := range s.NX {
				c := s.Cell(i, j, k)
				g := gasAt(c) * low[j]
				if g <= 1e-3 {
					s.push[0][c], s.push[1][c], s.push[2][c] = 0, 0, 0
					continue
				}
				var p [3]float32
				for o, w := range waves {
					// Each size turns over at its own pace, the small ones faster.
					off := float64(s.o.Seed%997)*1.37 + float64(o)*5.3 + stirSeed
					x, y, z := eddy(tile, float64(i)/w+off, (float64(j)-s.rode)/w+off*0.7, float64(k)/w+off*0.4+s.Time*(1+float64(o)))
					h := tilt[o]
					p[0], p[1], p[2] = p[0]+h*x, p[1]+h*y, p[2]+h*z
				}
				for a := range p {
					s.push[a][c] = p[a] * float32(g*amp)
				}
			}
		}
	})
	vx, vz := s.D.VelX(), s.D.VelZ()
	s.pool.slices(s.NZ, func(k int) {
		for j := range s.NY {
			for i := range s.NX {
				c := s.Cell(i, j, k)
				if i > 0 {
					vx[i+(s.NX+1)*(j+s.NY*k)] += 0.5 * (s.push[0][c-1] + s.push[0][c])
				}
				if j > 0 {
					vy[i+s.NX*(j+(s.NY+1)*k)] += 0.5 * (s.push[1][c-s.NX] + s.push[1][c])
				}
				if k > 0 {
					vz[c] += 0.5 * (s.push[2][c-s.NX*s.NY] + s.push[2][c])
				}
			}
		}
	})
}
