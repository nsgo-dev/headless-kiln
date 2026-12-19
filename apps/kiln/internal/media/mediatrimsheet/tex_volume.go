package mediatrimsheet

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// The tileable 3D noises of kiln texvolume.
const (
	VolumePerlinWorley = "perlin-worley"
	VolumeWorley       = "worley"
	VolumePerlin       = "perlin"
	VolumeCurl         = "curl"
)

// VolumeNoiseTypes lists the volume noises in the order the help lists them.
var VolumeNoiseTypes = []string{VolumePerlinWorley, VolumeWorley, VolumePerlin, VolumeCurl}

// VolumeNoise is one channel of a tileable volume (three for curl) over the unit cube: every octave's lattice wraps a whole number of cells across each side, so the volume repeats seamlessly on all three axes.
type VolumeNoise struct {
	Type string
	// Octaves holds each octave's cell count along X, Y and Z, finest last; VolumeOctaves derives them.
	Octaves [][3]int
	Seed    int64
}

// VolumeOctaves returns the cell counts of up to octaves octaves for dims voxels: the first has frequency cells along the longest side and, on the others, as many as keep the cells closest to cubes, at least one, and each further octave twice the last's on every side. An octave whose cells would span fewer than two voxels on a side is left out, with all finer ones, since the samples could only alias it, so the result may be shorter than octaves or empty.
func VolumeOctaves(dims [3]int, frequency, octaves int) [][3]int {
	longest := max(dims[0], dims[1], dims[2])
	var base [3]int
	for a := range 3 {
		base[a] = max(1, int(math.Round(float64(frequency)*float64(dims[a])/float64(longest))))
	}
	var out [][3]int
	for o := range octaves {
		p := [3]int{base[0] << o, base[1] << o, base[2] << o}
		for a := range 3 {
			if dims[a] > 1 && 2*p[a] > dims[a] {
				return out
			}
		}
		out = append(out, p)
	}
	return out
}

// Components is the number of values the noise has per voxel: 3 for curl, else 1.
func (n VolumeNoise) Components() int {
	if n.Type == VolumeCurl {
		return 3
	}
	return 1
}

// Validate reports a noise that Sample cannot evaluate.
func (n VolumeNoise) Validate() error {
	switch n.Type {
	case VolumePerlinWorley, VolumeWorley, VolumePerlin, VolumeCurl:
	default:
		return fmt.Errorf("unknown volume noise %q (want %s)", n.Type, strings.Join(VolumeNoiseTypes, ", "))
	}
	if len(n.Octaves) == 0 {
		return fmt.Errorf("%s: no octaves", n.Type)
	}
	for _, p := range n.Octaves {
		if p[0] < 1 || p[1] < 1 || p[2] < 1 {
			return fmt.Errorf("%s: cell counts must be positive, got %v", n.Type, p)
		}
	}
	if n.Type == VolumeCurl {
		// curlNoise3D doubles the first octave's period, so the octaves must do the same.
		for o, p := range n.Octaves {
			if p != [3]int{n.Octaves[0][0] << o, n.Octaves[0][1] << o, n.Octaves[0][2] << o} {
				return fmt.Errorf("curl: octave %d must double the cells of the one before it, got %v", o, n.Octaves)
			}
		}
	}
	return nil
}

// Sample writes the noise at (u, v, w) of the unit cube into out, which holds Components values. Scalars lie in [0, 1]: octave o weighs 2^-o, the weights summing to 1; worley is one minus the distance in cells to the nearest feature point, inverted so cells are bright and their borders dark, perlin is gradient noise mapped from [-1, 1], and perlin-worley is the perlin fBm remapped from [0, 1] to [worley fBm, 1], Nubis's billowy base shape. Curl is the velocity of CurlNoise3D, divergence-free, each component clamped to [-1, 1].
func (n VolumeNoise) Sample(u, v, w float64, out []float64) {
	switch n.Type {
	case VolumeCurl:
		p := n.Octaves[0]
		vx, vy, vz := curlNoise3D(u*float64(p[0]), v*float64(p[1]), w*float64(p[2]), p, len(n.Octaves), n.Seed)
		out[0], out[1], out[2] = clampUnit(vx), clampUnit(vy), clampUnit(vz)
	case VolumeWorley:
		out[0] = n.worleyFBM(u, v, w)
	case VolumePerlin:
		out[0] = n.perlinFBM(u, v, w)
	default:
		wo := n.worleyFBM(u, v, w)
		out[0] = wo + n.perlinFBM(u, v, w)*(1-wo)
	}
}

func clampUnit(x float64) float64 { return max(-1, min(1, x)) }

func (n VolumeNoise) perlinFBM(u, v, w float64) float64 {
	var sum, norm float64
	amp := 1.0
	for o, p := range n.Octaves {
		val, _ := tflwPerlin3D(u*float64(p[0]), v*float64(p[1]), w*float64(p[2]), p, n.Seed+int64(o)*1009)
		sum += amp * mediatexpack.Clamp01(val*0.5+0.5)
		norm += amp
		amp *= 0.5
	}
	return sum / norm
}

func (n VolumeNoise) worleyFBM(u, v, w float64) float64 {
	var sum, norm float64
	amp := 1.0
	for o, p := range n.Octaves {
		sum += amp * (1 - mediatexpack.Clamp01(worley3D(u, v, w, p, n.Seed, o)))
		norm += amp
		amp *= 0.5
	}
	return sum / norm
}

// worley3D is the distance, in cells, from (u, v, w) to the nearest of one jittered feature point per cell of a lattice of cells cells that wraps on every axis.
func worley3D(u, v, w float64, cells [3]int, seed int64, octave int) float64 {
	pos := [3]float64{u * float64(cells[0]), v * float64(cells[1]), w * float64(cells[2])}
	var base [3]int
	var frac [3]float64
	for a := range 3 {
		fl := math.Floor(pos[a])
		base[a], frac[a] = int(fl), pos[a]-fl
	}
	best := math.Inf(1)
	for dz := -1; dz <= 1; dz++ {
		cz := twrlWrapCell(base[2]+dz, cells[2])
		for dy := -1; dy <= 1; dy++ {
			cy := twrlWrapCell(base[1]+dy, cells[1])
			for dx := -1; dx <= 1; dx++ {
				cx := twrlWrapCell(base[0]+dx, cells[0])
				salt := uint64(cz)*0x9e3779b97f4a7c15 + uint64(octave)*3
				px := float64(dx) + twrlHashToFloat(twrlHashCell(cx, cy, seed, salt+1)) - frac[0]
				py := float64(dy) + twrlHashToFloat(twrlHashCell(cx, cy, seed, salt+2)) - frac[1]
				pz := float64(dz) + twrlHashToFloat(twrlHashCell(cx, cy, seed, salt+3)) - frac[2]
				best = min(best, px*px+py*py+pz*pz)
			}
		}
	}
	return math.Sqrt(best)
}

// Fill samples the noise at the centres of dims voxels, voxel (i, j, k) at ((i+0.5)/X, (j+0.5)/Y, (k+0.5)/Z), and returns one array per component with X varying fastest, then Y, then Z. Slices are spread over the CPUs; every voxel is computed on its own, so the result does not depend on their number.
func (n VolumeNoise) Fill(dims [3]int) [][]float32 {
	nx, ny, nz := dims[0], dims[1], dims[2]
	comps := n.Components()
	out := make([][]float32, comps)
	for c := range out {
		out[c] = make([]float32, nx*ny*nz)
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), nz) {
		wg.Go(func() {
			s := make([]float64, comps)
			for k := int(next.Add(1) - 1); k < nz; k = int(next.Add(1) - 1) {
				w := (float64(k) + 0.5) / float64(nz)
				for j := range ny {
					v := (float64(j) + 0.5) / float64(ny)
					for i := range nx {
						n.Sample((float64(i)+0.5)/float64(nx), v, w, s)
						idx := (k*ny+j)*nx + i
						for c := range comps {
							out[c][idx] = float32(s[c])
						}
					}
				}
			}
		})
	}
	wg.Wait()
	return out
}

// CloudWeatherMap draws a size×size weather map that tiles on both axes, the 2D map a Nubis-style cloud renderer samples over the sky: R is coverage, 0 for clear sky to 1 for overcast, from perlin and worley fBm at frequency cells across; G is the cloud type, 0 stratus, 0.5 stratocumulus and 1 cumulus, from coarser perlin fBm; B is 0 and A opaque.
func CloudWeatherMap(size, frequency, octaves int, seed int64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	typeSeed := HashUint64(s, 7, 0x517cc1b727220a95)
	for y := range size {
		v := (float64(y) + 0.5) / float64(size)
		for x := range size {
			u := (float64(x) + 0.5) / float64(size)
			base := 0.55*EvalFBM2D(u, v, frequency, octaves, s) + 0.45*evalWorleyFBM2D(u, v, frequency, octaves, s^0x2545f4914f6cdd1d)
			coverage := Smoothstep(0.42, 0.68, base)
			kind := Smoothstep(0.38, 0.62, EvalFBM2D(u, v, max(1, frequency/2), min(octaves, 2), typeSeed))
			off := y*img.Stride + 4*x
			img.Pix[off] = mediatexpack.QuantizeU8(coverage)
			img.Pix[off+1] = mediatexpack.QuantizeU8(kind)
			img.Pix[off+3] = 0xff
		}
	}
	return img
}
