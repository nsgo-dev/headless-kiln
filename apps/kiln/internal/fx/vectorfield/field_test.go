package vectorfield

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image/png"
	"math"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// testPoints are deterministic points spread through [-1, 1]³.
func testPoints(n int) []Vec {
	pts := make([]Vec, n)
	for i := range pts {
		f := float64(i)
		pts[i] = Vec{math.Sin(f*1.37) * 0.97, math.Cos(f*2.11) * 0.93, math.Sin(f*0.73+1) * 0.91}
	}
	return pts
}

// divergence is the central-difference divergence of f at p and the mean magnitude of the partial derivatives it sums, to judge it against.
func divergence(f *Field, p Vec, h float64) (div, scale float64) {
	for a := range 3 {
		var lo, hi Vec = p, p
		lo[a] -= h
		hi[a] += h
		vl, vh := f.At(lo), f.At(hi)
		for c := range 3 {
			d := (vh[c] - vl[c]) / (2 * h)
			if c == a {
				div += d
			}
			scale += math.Abs(d) / 9
		}
	}
	return div, scale
}

func TestCurlNoiseIsDivergenceFree(t *testing.T) {
	f := &Field{Curl: Curl{Strength: 2, Scale: 0.5, Octaves: 3, Seed: 7}, Scale: 1}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	var sumDiv, sumScale, sumSpeed float64
	pts := testPoints(400)
	for _, p := range pts {
		d, s := divergence(f, p, 1e-5)
		sumDiv += math.Abs(d)
		sumScale += s
		sumSpeed += length(f.At(p))
	}
	if sumSpeed/float64(len(pts)) < 0.2 {
		t.Fatalf("mean speed %v: the noise is nearly still", sumSpeed/float64(len(pts)))
	}
	if r := sumDiv / sumScale; r > 1e-5 {
		t.Errorf("mean |div| is %g of the mean partial derivative, want ~0", r)
	}
}

func TestVortexCirculationDirection(t *testing.T) {
	for _, strength := range []float64{1.5, -1.5} {
		f := &Field{Vortices: []Vortex{{Center: Vec{0, 0.3, 0}, Axis: Vec{0, 2, 0}, Strength: strength, Radius: 0.5}}, Scale: 1}
		if err := f.Validate(); err != nil {
			t.Fatal(err)
		}
		// Counterclockwise seen from +Y: +X turns toward -Z.
		v := f.At(Vec{0.5, 0.7, 0})
		if math.Abs(v[2]+strength) > 1e-12 || math.Abs(v[0]) > 1e-12 || math.Abs(v[1]) > 1e-12 {
			t.Errorf("strength %v: velocity at radius on +X = %v, want (0, 0, %v)", strength, v, -strength)
		}
		// The circulation around a counterclockwise loop has the strength's sign.
		const n = 256
		var circ float64
		for i := range n {
			th := 2 * math.Pi * (float64(i) + 0.5) / n
			p := Vec{0.4 * math.Cos(th), 0, -0.4 * math.Sin(th)}
			tangent := Vec{-math.Sin(th), 0, -math.Cos(th)}
			circ += dot(f.At(p), tangent) * 2 * math.Pi * 0.4 / n
		}
		if circ*strength <= 0 {
			t.Errorf("strength %v: circulation %v has the wrong sign", strength, circ)
		}
		d, s := divergence(f, Vec{0.2, 0.1, -0.3}, 1e-5)
		if math.Abs(d) > 1e-5*s {
			t.Errorf("vortex divergence %v", d)
		}
	}
}

func TestAttractorAndRepulsor(t *testing.T) {
	f := &Field{Attractors: []Attractor{{Center: Vec{1, 0, 0}, Strength: 2, Radius: 0.5}}, Scale: 1}
	if v := f.At(Vec{0.5, 0, 0}); math.Abs(v[0]-2) > 1e-12 {
		t.Errorf("attractor at its radius = %v, want 2 m/s toward the centre", v)
	}
	f.Attractors[0].Strength = -2
	if v := f.At(Vec{0.5, 0, 0}); math.Abs(v[0]+2) > 1e-12 {
		t.Errorf("repulsor at its radius = %v, want 2 m/s away", v)
	}
	if v := f.At(Vec{1, 0, 0}); v != (Vec{}) {
		t.Errorf("velocity at the centre = %v, want 0", v)
	}
}

// sphere is the exact signed distance to a sphere of radius r at the origin.
func sphere(r float64) func(Vec, float64) (float64, Vec) {
	return func(p Vec, limit float64) (float64, Vec) {
		l := length(p)
		return l - r, scale(p, 1/l)
	}
}

func TestFlowAroundSphere(t *testing.T) {
	wind := Vec{1.2, 0.4, -0.3}
	f := &Field{Wind: wind, Obstacle: &Obstacle{Falloff: 0.3, Nearest: sphere(0.5)}, Scale: 1}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	for i, p := range testPoints(200) {
		n := scale(p, 1/length(p))
		near := f.At(scale(n, 0.5+1e-4))
		if vn := dot(near, n); math.Abs(vn) > 1e-6 {
			t.Fatalf("point %d: normal component at the surface %v, want ~0", i, vn)
		}
		// The tangential component survives.
		tan := sub(wind, scale(n, dot(wind, n)))
		if length(sub(near, tan)) > 1e-6 {
			t.Fatalf("point %d: surface velocity %v, want the tangential wind %v", i, near, tan)
		}
		if far := f.At(scale(n, 0.5+0.3+1e-9)); far != wind {
			t.Fatalf("point %d: velocity beyond the falloff %v, want the wind %v", i, far, wind)
		}
		if in := f.At(scale(n, 0.3)); in != (Vec{}) {
			t.Fatalf("point %d: velocity inside %v, want 0", i, in)
		}
	}
	// The deflection fades monotonically: the normal component grows with distance.
	n := Vec{1, 0, 0}
	prev := -1.0
	for d := 0.0; d <= 0.3; d += 0.03 {
		vn := dot(f.At(scale(n, 0.5+d+1e-9)), n)
		if vn < prev-1e-12 {
			t.Errorf("normal component %v at %v falls below %v", vn, d, prev)
		}
		prev = vn
	}
}

func testGrid() *Grid {
	f := &Field{Wind: Vec{0.1, 0, 0}, Curl: Curl{Strength: 1, Scale: 0.7, Octaves: 2, Seed: 3}, Vortices: []Vortex{{Axis: Vec{0, 0, 1}, Strength: 1, Radius: 0.6}}, Scale: 1}
	return Sample(f, [3]int{5, 4, 3}, Vec{-1, -0.5, 0}, Vec{1.5, 0.5, 2})
}

// readFGA parses an FGA file as Unreal's importer does: comma-separated values, cell counts, then the box, then three per cell.
func readFGA(data []byte) (*Grid, error) {
	var vals []string
	for _, tok := range strings.Split(string(data), ",") {
		if tok = strings.TrimSpace(tok); tok != "" {
			vals = append(vals, tok)
		}
	}
	if len(vals) < 9 {
		return nil, errors.New("short header")
	}
	g := &Grid{}
	for a := range 3 {
		n, err := strconv.Atoi(vals[a])
		if err != nil {
			return nil, err
		}
		g.Dims[a] = n
	}
	num := func(s string) float64 { v, _ := strconv.ParseFloat(s, 32); return v }
	for a := range 3 {
		g.Min[a], g.Max[a] = num(vals[3+a]), num(vals[6+a])
	}
	cells := g.Dims[0] * g.Dims[1] * g.Dims[2]
	if len(vals) != 9+3*cells {
		return nil, fmt.Errorf("%d values for %d cells", len(vals), cells)
	}
	g.Vel = make([][3]float32, cells)
	for i := range g.Vel {
		for c := range 3 {
			g.Vel[i][c] = float32(num(vals[9+3*i+c]))
		}
	}
	return g, nil
}

// readVF parses a VF_V file as Unity's importer does.
func readVF(data []byte) (*Grid, error) {
	if len(data) < 10 || string(data[:4]) != "VF_V" {
		return nil, errors.New("not a VF_V file")
	}
	g := &Grid{}
	for a := range 3 {
		g.Dims[a] = int(binary.LittleEndian.Uint16(data[4+2*a:]))
	}
	cells := g.Dims[0] * g.Dims[1] * g.Dims[2]
	if len(data) != 10+12*cells {
		return nil, fmt.Errorf("%d bytes for %d cells", len(data), cells)
	}
	g.Vel = make([][3]float32, cells)
	for i := range g.Vel {
		for c := range 3 {
			g.Vel[i][c] = math.Float32frombits(binary.LittleEndian.Uint32(data[10+12*i+4*c:]))
		}
	}
	return g, nil
}

func TestFGARoundTrip(t *testing.T) {
	g := testGrid().In(Unreal)
	data := EncodeFGA(g)
	if !bytes.HasPrefix(data, []byte("5,3,4,\n-100,0,-50,\n150,200,50,\n")) {
		t.Fatalf("header:\n%s", data[:min(len(data), 60)])
	}
	back, err := readFGA(data)
	if err != nil {
		t.Fatal(err)
	}
	if back.Dims != g.Dims || back.Min != g.Min || back.Max != g.Max {
		t.Fatalf("read %v %v %v, wrote %v %v %v", back.Dims, back.Min, back.Max, g.Dims, g.Min, g.Max)
	}
	for i := range g.Vel {
		if back.Vel[i] != g.Vel[i] {
			t.Fatalf("cell %d: read %v, wrote %v", i, back.Vel[i], g.Vel[i])
		}
	}
}

func TestVFRoundTrip(t *testing.T) {
	g := testGrid().In(Unity)
	data, err := EncodeVF(g)
	if err != nil {
		t.Fatal(err)
	}
	back, err := readVF(data)
	if err != nil {
		t.Fatal(err)
	}
	if back.Dims != g.Dims {
		t.Fatalf("dims %v, want %v", back.Dims, g.Dims)
	}
	for i := range g.Vel {
		if back.Vel[i] != g.Vel[i] {
			t.Fatalf("cell %d: read %v, wrote %v", i, back.Vel[i], g.Vel[i])
		}
	}
}

// TestFrameConversion holds every engine grid to the field: the centre of each of its cells, mapped back to glTF, is the centre of the glTF cell whose velocity, mapped forward, it stores.
func TestFrameConversion(t *testing.T) {
	g := testGrid()
	for _, fr := range []Frame{GLTF, Unreal, Unity} {
		eg := g.In(fr)
		for k := range eg.Dims[2] {
			for j := range eg.Dims[1] {
				for i := range eg.Dims[0] {
					c := eg.Centre(i, j, k)
					var p Vec
					for a := range 3 {
						p[fr.Perm[a]] = c[a] * fr.Sign[a] / fr.PerMetre
					}
					var src [3]int
					for a := range 3 {
						src[a] = int(math.Floor((p[a] - g.Min[a]) / (g.Max[a] - g.Min[a]) * float64(g.Dims[a])))
					}
					if gc := g.Centre(src[0], src[1], src[2]); length(sub(gc, p)) > 1e-9 {
						t.Fatalf("%s cell %d,%d,%d is at glTF %v, not a cell centre (%v)", fr.Name, i, j, k, p, gc)
					}
					v := g.Vel[g.Index(src[0], src[1], src[2])]
					want := fr.Vector(Vec{float64(v[0]), float64(v[1]), float64(v[2])})
					got := eg.Vel[eg.Index(i, j, k)]
					for a := range 3 {
						if math.Abs(float64(got[a])-want[a]) > 1e-4*max(1, math.Abs(want[a])) {
							t.Fatalf("%s cell %d,%d,%d = %v, want %v", fr.Name, i, j, k, got, want)
						}
					}
				}
			}
		}
	}
	// Unreal: glTF up (+Y) is +Z, in cm/s; Unity: glTF +X is -X.
	if v := Unreal.Vector(Vec{0, 1, 0}); v != (Vec{0, 0, 100}) {
		t.Errorf("Unreal up = %v", v)
	}
	if v := Unity.Vector(Vec{1, 2, 3}); v != (Vec{-1, 2, 3}) {
		t.Errorf("Unity = %v", v)
	}
}

func TestSlicesPNGDecodes(t *testing.T) {
	g := testGrid()
	m := g.MaxMagnitude()
	data, err := EncodeSlicesPNG(g, 2, m)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 2*5 || b.Dy() != 2*4 {
		t.Fatalf("atlas %v", b)
	}
	sc, off := SliceScale(m)
	for k := range 3 {
		for j := range 4 {
			for i := range 5 {
				r, gg, b, _ := img.At((k%2)*5+i, (k/2)*4+3-j).RGBA()
				v := g.Vel[g.Index(i, j, k)]
				for c, u := range []uint32{r, gg, b} {
					if math.Abs(float64(u)*sc+off-float64(v[c])) > sc {
						t.Fatalf("cell %d,%d,%d channel %d decodes to %v, want %v", i, j, k, c, float64(u)*sc+off, v[c])
					}
				}
			}
		}
	}
	// The unused fourth tile reads as zero velocity.
	if r, _, _, _ := img.At(5, 4).RGBA(); float64(r)*sc+off != 0 {
		t.Errorf("unused tile decodes to %v", float64(r)*sc+off)
	}
}

func TestSampleIsDeterministic(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	one := EncodeRaw(testGrid(), false)
	runtime.GOMAXPROCS(4)
	if four := EncodeRaw(testGrid(), false); !bytes.Equal(one, four) {
		t.Fatal("the grid depends on the worker count")
	}
	if !bytes.Equal(EncodeFGA(testGrid().In(Unreal)), EncodeFGA(testGrid().In(Unreal))) {
		t.Fatal("FGA output differs between runs")
	}
	if len(EncodeRaw(testGrid(), true)) != 6*5*4*3 {
		t.Fatal("half raw size")
	}
}

func TestPreviewDrawsEachAxis(t *testing.T) {
	g := testGrid()
	for _, axis := range PreviewAxes {
		img, err := Preview(g, axis, g.MaxMagnitude())
		if err != nil || img.Bounds().Dx() == 0 {
			t.Fatalf("%s: %v", axis, err)
		}
	}
	if _, err := Preview(g, "w", 1); err == nil {
		t.Error("axis w accepted")
	}
}
