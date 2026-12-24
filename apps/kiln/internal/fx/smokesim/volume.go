package smokesim

import (
	"fmt"
	"math"
)

// VolumeOptions selects the output frames Bake keeps as 3D grids.
type VolumeOptions struct {
	// Every keeps output frames 0, Every, 2·Every and so on.
	Every int
	// Dims is the grid the cells are box-filtered down to; zero keeps the simulation's.
	Dims [3]int
	// Velocity also keeps the velocity at cell centres.
	Velocity bool
}

// Volume is one output frame's gas sampled at the centres of a grid over the whole domain: cell (i, j, k) is at index i + Dims[0]·(j + Dims[1]·k) and its centre at ((i+0.5)·sizeX/Dims[0] - sizeX/2, (j+0.5)·sizeY/Dims[1], (k+0.5)·sizeZ/Dims[2] - sizeZ/2).
type Volume struct {
	// Frame is the output frame it was taken from.
	Frame int
	Dims  [3]int
	// Density and Temperature are fluid3d's; Flame, nil for a smoke flow, is the burn that glows, in [0, 1].
	Density, Temperature, Flame []float32
	// Velocity is in m/s, nil unless VolumeOptions.Velocity.
	Velocity [][3]float32
}

// VolumeDims is the grid with n cells along the longest side of o's simulation grid and the others in proportion, none finer than the simulation's.
func VolumeDims(o Options, n int) ([3]int, error) {
	nx, ny, nz, _ := gridSize(o)
	sim := [3]int{nx, ny, nz}
	longest := max(nx, ny, nz)
	if n < 1 || n > longest {
		return [3]int{}, fmt.Errorf("volume resolution must be between 1 and the simulation's %d cells, got %d", longest, n)
	}
	var dims [3]int
	for a, c := range sim {
		dims[a] = min(c, max(1, int(math.Round(float64(n)*float64(c)/float64(longest)))))
	}
	return dims, nil
}

// GridDims is the simulation grid o sets up.
func GridDims(o Options) [3]int {
	nx, ny, nz, _ := gridSize(o)
	return [3]int{nx, ny, nz}
}

// Volume takes the current gas as a grid of dims cells, each the mean of the simulation cells it covers (cells it covers in part weighed by the fraction covered), so a channel's sum times the ratio of cell volumes is the simulation's sum. Velocities are the mean of each cell's two faces before filtering.
func (s *Sim) Volume(dims [3]int, velocity bool) *Volume {
	in := [3]int{s.NX, s.NY, s.NZ}
	n := s.NX * s.NY * s.NZ
	v := &Volume{Dims: dims}
	widen := func(src []float32) []float64 {
		out := make([]float64, n)
		for i, x := range src {
			out[i] = float64(x)
		}
		return out
	}
	v.Density = narrow(boxFilter(widen(s.D.Density()), in, dims))
	v.Temperature = narrow(boxFilter(widen(s.D.Temperature()), in, dims))
	if s.o.Flow != FlowSmoke {
		v.Flame = narrow(boxFilter(s.Flame, in, dims))
	}
	if velocity {
		var comps [3][]float64
		if s.cellVel[0] != nil {
			// The GPU read its faces back already averaged onto the cells.
			for a := range comps {
				comps[a] = widen(s.cellVel[a])
			}
		} else {
			vx, vy, vz := s.D.VelX(), s.D.VelY(), s.D.VelZ()
			for a := range comps {
				comps[a] = make([]float64, n)
			}
			for k := range s.NZ {
				for j := range s.NY {
					for i := range s.NX {
						c := s.Cell(i, j, k)
						comps[0][c] = (float64(vx[i+(s.NX+1)*(j+s.NY*k)]) + float64(vx[i+1+(s.NX+1)*(j+s.NY*k)])) / 2
						comps[1][c] = (float64(vy[i+s.NX*(j+(s.NY+1)*k)]) + float64(vy[i+s.NX*(j+1+(s.NY+1)*k)])) / 2
						comps[2][c] = (float64(vz[c]) + float64(vz[c+s.NX*s.NY])) / 2
					}
				}
			}
		}
		v.Velocity = make([][3]float32, dims[0]*dims[1]*dims[2])
		for a := range comps {
			for c, x := range boxFilter(comps[a], in, dims) {
				v.Velocity[c][a] = float32(x)
			}
		}
	}
	return v
}

// crossfade sets v to tail + (v - tail)·t, Crossfade's blend, for the frames a loop leads into.
func (v *Volume) crossfade(tail *Volume, t float64) {
	mix := func(dst, a []float32) {
		for i := range dst {
			dst[i] = float32(float64(a[i]) + (float64(dst[i])-float64(a[i]))*t)
		}
	}
	mix(v.Density, tail.Density)
	mix(v.Temperature, tail.Temperature)
	if v.Flame != nil {
		mix(v.Flame, tail.Flame)
	}
	for i := range v.Velocity {
		for a := range 3 {
			v.Velocity[i][a] = float32(float64(tail.Velocity[i][a]) + (float64(v.Velocity[i][a])-float64(tail.Velocity[i][a]))*t)
		}
	}
}

func narrow(src []float64) []float32 {
	out := make([]float32, len(src))
	for i, x := range src {
		out[i] = float32(x)
	}
	return out
}

// boxFilter resamples a grid of in cells, X fastest, to out cells over the same box, one axis at a time: each output cell is the mean of the input it covers, partly covered cells weighed by the fraction covered. Sums run in a fixed order, so the result never depends on scheduling.
func boxFilter(src []float64, in, out [3]int) []float64 {
	if in == out {
		return src
	}
	cur, dims := src, in
	for a := range 3 {
		if dims[a] == out[a] {
			continue
		}
		next := dims
		next[a] = out[a]
		taps := boxTaps(dims[a], out[a])
		dst := make([]float64, next[0]*next[1]*next[2])
		stride := [3]int{1, dims[0], dims[0] * dims[1]}[a]
		for k := range next[2] {
			for j := range next[1] {
				for i := range next[0] {
					p := [3]int{i, j, k}
					o := p[a]
					p[a] = 0
					base := p[0] + dims[0]*(p[1]+dims[1]*p[2])
					var sum float64
					for _, tp := range taps[o] {
						sum += cur[base+tp.at*stride] * tp.w
					}
					dst[i+next[0]*(j+next[1]*k)] = sum
				}
			}
		}
		cur, dims = dst, next
	}
	return cur
}

type tap struct {
	at int
	w  float64
}

// boxTaps lists, for each of out cells spanning the same length as in cells, the input cells it overlaps and the fraction of it each covers.
func boxTaps(in, out int) [][]tap {
	taps := make([][]tap, out)
	span := float64(in) / float64(out)
	for o := range out {
		lo, hi := float64(o)*span, float64(o+1)*span
		for c := int(lo); c < in && float64(c) < hi; c++ {
			if w := min(hi, float64(c+1)) - max(lo, float64(c)); w > 0 {
				taps[o] = append(taps[o], tap{c, w / span})
			}
		}
	}
	return taps
}
