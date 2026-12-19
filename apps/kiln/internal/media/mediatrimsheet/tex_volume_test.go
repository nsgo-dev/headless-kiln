package mediatrimsheet

import (
	"math"
	"slices"
	"testing"
)

func volumeTestNoises(dims [3]int) []VolumeNoise {
	var out []VolumeNoise
	for i, typ := range VolumeNoiseTypes {
		out = append(out, VolumeNoise{Type: typ, Octaves: VolumeOctaves(dims, 2, 3), Seed: int64(7 + i)})
	}
	return out
}

func TestVolumeNoiseTilesAcrossEveryFace(t *testing.T) {
	for _, dims := range [][3]int{{32, 32, 32}, {32, 16, 8}} {
		for _, n := range volumeTestNoises(dims) {
			if err := n.Validate(); err != nil {
				t.Fatal(err)
			}
			lo, hi := make([]float64, n.Components()), make([]float64, n.Components())
			for s := range 40 {
				p, q := math.Mod(float64(s)*0.6180339887, 1), math.Mod(float64(s)*0.4142135623+0.1, 1)
				for axis := range 3 {
					a, b := [3]float64{p, q, p}, [3]float64{p, q, p}
					a[axis], b[axis] = 0, 1
					n.Sample(a[0], a[1], a[2], lo)
					n.Sample(b[0], b[1], b[2], hi)
					for c := range lo {
						if math.Abs(lo[c]-hi[c]) > 1e-9 {
							t.Fatalf("%s %v: component %d differs across the %c faces at %v: %v vs %v", n.Type, dims, c, "xyz"[axis], a, lo[c], hi[c])
						}
					}
				}
			}

			// The step across the wrap is like the steps inside the volume; a seam would be a jump far beyond them.
			vals := n.Fill(dims)
			for c, v := range vals {
				for axis := range 3 {
					var inside, wrap float64
					forEachVoxel(dims, func(i [3]int) {
						j := i
						j[axis] = (i[axis] + 1) % dims[axis]
						d := math.Abs(float64(v[volIndex(dims, j)] - v[volIndex(dims, i)]))
						if j[axis] == 0 {
							wrap = max(wrap, d)
						} else {
							inside = max(inside, d)
						}
					})
					if wrap > 1.5*inside+1e-6 {
						t.Fatalf("%s %v component %d: step across the %c wrap %v exceeds the largest inside step %v", n.Type, dims, c, "xyz"[axis], wrap, inside)
					}
				}
			}
		}
	}
}

func TestVolumeNoiseRange(t *testing.T) {
	dims := [3]int{24, 24, 24}
	for _, n := range volumeTestNoises(dims) {
		lo, hi := 0.0, 1.0
		if n.Type == VolumeCurl {
			lo = -1
		}
		gotLo, gotHi := math.Inf(1), math.Inf(-1)
		for _, v := range n.Fill(dims) {
			for _, x := range v {
				if math.IsNaN(float64(x)) || float64(x) < lo || float64(x) > hi {
					t.Fatalf("%s: value %v outside [%v, %v]", n.Type, x, lo, hi)
				}
				gotLo, gotHi = min(gotLo, float64(x)), max(gotHi, float64(x))
			}
		}
		if gotHi-gotLo < 0.2 {
			t.Fatalf("%s: values span only [%v, %v]", n.Type, gotLo, gotHi)
		}
	}
}

func TestVolumeOctaves(t *testing.T) {
	for _, tc := range []struct {
		dims       [3]int
		freq, octs int
		want       [][3]int
	}{
		{[3]int{128, 128, 128}, 8, 3, [][3]int{{8, 8, 8}, {16, 16, 16}, {32, 32, 32}}},
		// 128 cells across 128 voxels would alias, so the third octave is left out.
		{[3]int{128, 128, 128}, 32, 3, [][3]int{{32, 32, 32}, {64, 64, 64}}},
		{[3]int{128, 64, 1}, 4, 2, [][3]int{{4, 2, 1}, {8, 4, 2}}},
		{[3]int{16, 16, 16}, 16, 2, nil},
	} {
		if got := VolumeOctaves(tc.dims, tc.freq, tc.octs); !slices.Equal(got, tc.want) {
			t.Fatalf("VolumeOctaves(%v, %d, %d) = %v, want %v", tc.dims, tc.freq, tc.octs, got, tc.want)
		}
	}

	// Gradient noise vanishes on its lattice, so a perlin fBm is exactly 0.5 wherever every octave has a lattice point, at multiples of one over the first octave's cells, and not between them.
	perlin := VolumeNoise{Type: VolumePerlin, Octaves: VolumeOctaves([3]int{32, 32, 16}, 4, 3), Seed: 3}
	out := make([]float64, 1)
	for m := range 4 {
		for l := range 4 {
			perlin.Sample(float64(m)/4, float64(l)/4, float64((m+l)%2)/2, out)
			if math.Abs(out[0]-0.5) > 1e-12 {
				t.Fatalf("perlin at lattice point (%d/4, %d/4) = %v, want 0.5", m, l, out[0])
			}
		}
	}
	perlin.Sample(0.13, 0.37, 0.71, out)
	if math.Abs(out[0]-0.5) < 1e-6 {
		t.Fatalf("perlin off the lattice = %v", out[0])
	}

	// One octave of worley puts one feature point in each of its cells, where it is exactly 1.
	const cells = 4
	worley := VolumeNoise{Type: VolumeWorley, Octaves: [][3]int{{cells, cells, cells}}, Seed: 3}
	for c := range cells {
		cx, cy, cz := c, (c+1)%cells, (c+3)%cells
		salt := uint64(cz) * 0x9e3779b97f4a7c15
		at := func(cell int, s uint64) float64 {
			return (float64(cell) + twrlHashToFloat(twrlHashCell(cx, cy, 3, salt+s))) / cells
		}
		worley.Sample(at(cx, 1), at(cy, 2), at(cz, 3), out)
		if math.Abs(out[0]-1) > 1e-12 {
			t.Fatalf("worley at the feature point of cell (%d %d %d) = %v, want 1", cx, cy, cz, out[0])
		}
	}
}

func TestVolumeNoiseDeterministic(t *testing.T) {
	dims := [3]int{16, 16, 8}
	for _, n := range volumeTestNoises(dims) {
		a, b := n.Fill(dims), n.Fill(dims)
		for c := range a {
			if !slices.Equal(a[c], b[c]) {
				t.Fatalf("%s: two fills differ", n.Type)
			}
		}
		n.Seed++
		other := n.Fill(dims)
		if slices.Equal(a[0], other[0]) {
			t.Fatalf("%s: another seed gave the same volume", n.Type)
		}
	}
}

func TestCurlNoise3DPeriodicMatchesUnbounded(t *testing.T) {
	// Inside the first period the wrapped lattice is the unbounded one, so CurlNoise3D keeps its values.
	x, y, z := 0.3, 1.7, 2.2
	ax, ay, az := CurlNoise3D(x, y, z, 3, 5)
	bx, by, bz := curlNoise3D(x, y, z, [3]int{8, 8, 8}, 3, 5)
	if ax != bx || ay != by || az != bz {
		t.Fatalf("periodic curl (%v %v %v) differs from unbounded (%v %v %v) inside the period", bx, by, bz, ax, ay, az)
	}
}

func TestCloudWeatherMapTiles(t *testing.T) {
	const size = 64
	img := CloudWeatherMap(size, 4, 3, 2)
	var lo, hi uint8 = 255, 0
	for c := range 2 {
		var inside, wrap int
		for y := range size {
			for x := range size {
				v := img.Pix[y*img.Stride+4*x+c]
				if c == 0 {
					lo, hi = min(lo, v), max(hi, v)
				}
				right := img.Pix[y*img.Stride+4*((x+1)%size)+c]
				down := img.Pix[((y+1)%size)*img.Stride+4*x+c]
				d := max(absDiff(v, right), absDiff(v, down))
				if x == size-1 || y == size-1 {
					wrap = max(wrap, d)
				} else {
					inside = max(inside, d)
				}
			}
		}
		if 2*wrap > 3*inside {
			t.Fatalf("channel %d: step across the wrap %d is far beyond the largest inside step %d", c, wrap, inside)
		}
	}
	if lo > 40 || hi < 215 {
		t.Fatalf("coverage spans only %d-%d", lo, hi)
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func forEachVoxel(dims [3]int, f func([3]int)) {
	for k := range dims[2] {
		for j := range dims[1] {
			for i := range dims[0] {
				f([3]int{i, j, k})
			}
		}
	}
}

func volIndex(dims [3]int, i [3]int) int { return (i[2]*dims[1]+i[1])*dims[0] + i[0] }
