package blendgen

import (
	"encoding/json"
	"math"
	"math/cmplx"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// oceanFoamGolden is what testdata/gen/make_ocean_foam.py records of each mesh Blender 5.2 runs through the Ocean modifier with foam on: its geometry mode, its grid's cells a side and tiles, its spatial size, size, choppiness and foam coverage, its positions, every vertex's foam byte, the foam layer's name and its colour attributes' names, domains and types.
type oceanFoamGolden struct {
	Mode                 string
	N, RepeatX, RepeatY  int
	SpatialSize, Size    float64
	Choppiness, Coverage float64
	Positions            [][3]float64
	Foam                 []int
	FoamLayer            string
	Colors               [][3]string
}

// TestOceanFoamMatchesBlender evaluates oceanfoam_b52.blend and holds kiln's foam to Blender's. kiln's waves are not Blender's, so its foam rule is held to Blender's on Blender's own surface: the smaller eigenvalue of Blender's displacement Jacobian is recomputed at every grid vertex from the heights Blender's grid takes, and with one scale per mesh, the factor between Blender's unnormalised waves and the ones it shows, oceanFoamValue must give every vertex's foam byte within 1e-4. Every mesh's colour attributes must be named as Blender's, the foam layer on the corners, grey, opaque and in whole bytes, without choppiness every byte Blender's, and a mesh with spray an error.
func TestOceanFoamMatchesBlender(t *testing.T) {
	raw, err := readGzip("testdata/oceanfoam_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]json.RawMessage
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	var unsupported []string
	if err := json.Unmarshal(golden["unsupported"], &unsupported); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/oceanfoam_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		r, ok := golden[o.Name]
		if !ok && !slices.Contains(unsupported, o.Name) {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			if len(o.Modifiers) != 1 || o.Modifiers[0].Kind != "ocean" {
				t.Fatalf("modifiers %v, want one Ocean", o.Modifiers)
			}
			m, err := Ocean(o, o.Mesh, o.Modifiers[0])
			if !ok {
				if err == nil || !strings.Contains(err.Error(), "spray") {
					t.Fatalf("got %v, want the spray layer reported", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var w oceanFoamGolden
			if err := json.Unmarshal(r, &w); err != nil {
				t.Fatal(err)
			}
			if len(m.Colors) != len(w.Colors) {
				t.Fatalf("got %d colour attributes, want %v", len(m.Colors), w.Colors)
			}
			var layer blend.ColorAttribute
			for i, c := range m.Colors {
				if c.Name != w.Colors[i][0] || c.Corner != (w.Colors[i][1] == "CORNER") {
					t.Fatalf("colour %d is %q (corner %v), want %v", i, c.Name, c.Corner, w.Colors[i])
				}
				if c.Name == w.FoamLayer {
					layer = c
				}
			}
			if len(m.Positions) != len(w.Positions) || len(layer.Data) != len(m.CornerVerts) {
				t.Fatalf("got %d vertices and %d foam corners, want %d vertices and %d corners", len(m.Positions), len(layer.Data), len(w.Positions), len(m.CornerVerts))
			}
			kiln := make([]int, len(m.Positions))
			set := make([]bool, len(m.Positions))
			for c, vi := range m.CornerVerts {
				f := layer.Data[c]
				b := int(math.Round(linearToSRGB(float64(f[0])) * 255))
				if f[1] != f[0] || f[2] != f[0] || f[3] != 1 || math.Abs(float64(f[0])-srgbToLinear(float64(b)/255)) > 1e-6 {
					t.Fatalf("corner %d foam %v, want grey, opaque and a whole byte", c, f)
				}
				if set[vi] && kiln[vi] != b {
					t.Fatalf("vertex %d has foam %d and %d at its corners", vi, kiln[vi], b)
				}
				kiln[vi], set[vi] = b, true
			}
			if w.Choppiness == 0 {
				for i, b := range w.Foam {
					if kiln[i] != b {
						t.Fatalf("vertex %d foam %d, want %d", i, kiln[i], b)
					}
				}
				return
			}
			if w.Mode != "GENERATE" {
				t.Fatalf("mode %s: only generated grids recompute Blender's Jacobian", w.Mode)
			}
			n, cols := w.N, w.RepeatX*w.N+1
			heights := make([]float64, n*n)
			bytes := make([]int, n*n)
			for y := range n {
				for x := range n {
					heights[y*n+x], bytes[y*n+x] = w.Positions[y*cols+x][2], w.Foam[y*cols+x]
				}
			}
			e := blenderJacobianShape(heights, n)
			// foam = coverage - 0.005 * (1 + choppiness * f * e) must land in each byte's range, an interval of f per vertex.
			lo, hi := math.Inf(-1), math.Inf(1)
			const tol = 1e-4
			for i, b := range bytes {
				a0, a1 := float64(b)/255-tol, float64(b+1)/255+tol
				if b == 0 {
					a0 = math.Inf(-1)
				}
				if b == 255 {
					a1 = math.Inf(1)
				}
				c := -0.005 * w.Choppiness * e[i]
				f0, f1 := (a0-w.Coverage+0.005)/c, (a1-w.Coverage+0.005)/c
				if c < 0 {
					f0, f1 = f1, f0
				}
				lo, hi = max(lo, f0), min(hi, f1)
			}
			if lo > hi {
				t.Fatalf("no one scale gives Blender's foam bytes: [%g, %g]", lo, hi)
			}
			f := (lo + hi) / 2
			var sumKiln, sumBlender float64
			for i, b := range bytes {
				got := oceanFoamValue(1+w.Choppiness*f*e[i], w.Coverage)
				if (b > 0 && got < float64(b)/255-tol) || (b < 255 && got >= float64(b+1)/255+tol) {
					t.Fatalf("grid vertex %d foam %v, want byte %d", i, got, b)
				}
				sumBlender += float64(b)
			}
			for _, b := range kiln {
				sumKiln += float64(b)
			}
			t.Logf("scale %.4g (%.2g wide); mean foam byte kiln %.1f, Blender %.1f", f, (hi-lo)/f, sumKiln/float64(len(kiln)), sumBlender/float64(len(bytes)))
		})
	}
	if want := len(golden) - 1 + len(unsupported); seen != want {
		t.Errorf("the fixture has %d of the %d objects golden records", seen, want)
	}
}

// blenderJacobianShape returns, at every point of Blender's n x n ocean grid (n odd, rows along +Y) with heights h, the smaller eigenvalue of -k k^T / |k| applied to the heights' spectrum, which Blender's displacement Jacobian less one is the choppiness times its unnormalised wave scale times. Blender's grid gives each wavenumber of negative X frequency on the half of +Y frequencies the direction and frequency of the wavenumber one step nearer the Y axis, as its horizontal displacement shows (it is i k/|k| times the height's spectrum with that k) and as scenevertex's testdata/gen/ocean.py found for the frequencies; the wavenumbers with no Y frequency carry no waves in the fixture, so their k does not matter.
func blenderJacobianShape(h []float64, n int) []float64 {
	freq := func(i int) int {
		if i <= n/2 {
			return i
		}
		return i - n
	}
	in := make([]complex128, n*n)
	for i, v := range h {
		in[i] = complex(v, 0)
	}
	spec := dft2c(in, n, -1)
	xx, yy, xy := make([]complex128, n*n), make([]complex128, n*n), make([]complex128, n*n)
	for j := range n {
		for i := range n {
			mx, my := freq(i), freq(j)
			kx, ky := mx, my
			switch {
			case my > 0 && mx < 0:
				kx = mx + 1
			case my < 0 && mx > 0:
				kx = mx - 1
			}
			k := math.Hypot(float64(kx), float64(ky))
			if k == 0 {
				continue
			}
			s := spec[j*n+i]
			xx[j*n+i] = s * complex(-float64(kx*kx)/k, 0)
			yy[j*n+i] = s * complex(-float64(ky*ky)/k, 0)
			xy[j*n+i] = s * complex(-float64(kx*ky)/k, 0)
		}
	}
	a, b, c := dft2r(xx, n), dft2r(yy, n), dft2r(xy, n)
	e := make([]float64, n*n)
	for i := range e {
		e[i] = 0.5*(a[i]+b[i]) - math.Sqrt(0.25*(a[i]-b[i])*(a[i]-b[i])+c[i]*c[i])
	}
	return e
}

// dft2r is the real part of the inverse 2D discrete Fourier transform of s, scaled by 1/n^2.
func dft2r(s []complex128, n int) []float64 {
	out := dft2c(s, n, 1)
	r := make([]float64, n*n)
	for i, v := range out {
		r[i] = real(v) / float64(n*n)
	}
	return r
}

// dft2c transforms the n x n grid in along rows then columns with exp(sign 2 pi i j k / n).
func dft2c(in []complex128, n int, sign float64) []complex128 {
	w := make([]complex128, n)
	for k := range n {
		w[k] = cmplx.Exp(complex(0, sign*2*math.Pi*float64(k)/float64(n)))
	}
	rows := make([]complex128, n*n)
	for y := range n {
		for k := range n {
			var s complex128
			for x := range n {
				s += in[y*n+x] * w[(k*x)%n]
			}
			rows[y*n+k] = s
		}
	}
	out := make([]complex128, n*n)
	for x := range n {
		for k := range n {
			var s complex128
			for y := range n {
				s += rows[y*n+x] * w[(k*y)%n]
			}
			out[k*n+x] = s
		}
	}
	return out
}
