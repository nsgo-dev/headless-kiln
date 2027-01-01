package denoisenet

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

// noisyGuides is a textured floor under a wall with a shadow across both, lit with exponential noise of the given number of samples, and the clean picture.
func noisyGuides(w, h, samples int) (*Guides, []math3d.Vec3) {
	rng := rand.New(rand.NewPCG(3, 5))
	n := w * h
	g := &Guides{
		W: w, H: h, Diffuse: make([]math3d.Vec3, n), Rest: make([]math3d.Vec3, n), Albedo: make([]math3d.Vec3, n), Reflectance: make([]math3d.Vec3, n), Normal: make([]math3d.Vec3, n),
		DiffuseDev: make([]float32, n), RestDev: make([]float32, n), Distance: make([]float32, n), Coverage: make([]float32, n),
	}
	clean := make([]math3d.Vec3, n)
	for i := range n {
		x, y := i%w, i/w
		g.Normal[i], g.Distance[i], g.Coverage[i] = math3d.Vec3{Y: 1}, float32(h)/float32(y+h/4), 1
		if y < h/2 {
			g.Normal[i], g.Distance[i] = math3d.Vec3{Z: 1}, 2
		}
		a := float32(0.2)
		if (x/4+y/4)%2 == 0 {
			a = 0.7
		}
		g.Albedo[i] = math3d.Vec3{X: a, Y: a * 0.8, Z: a * 0.6}
		g.Reflectance[i] = math3d.Vec3{X: 0.04, Y: 0.04, Z: 0.04}
		light := 0.6 + 0.3*float32(x)/float32(w)
		if x+y > w/2 && x+y < w*3/4 {
			light *= 0.2
		}
		noise := func() (mean, dev float32) {
			sum, squares := 0.0, 0.0
			for range samples {
				v := rng.ExpFloat64()
				sum, squares = sum+v, squares+v*v
			}
			m := sum / float64(samples)
			return float32(m), float32(math.Sqrt(max(squares/float64(samples)-m*m, 0) / float64(samples-1)))
		}
		d, dev := noise()
		q, qdev := noise()
		c := g.Albedo[i].Scale(light)
		clean[i] = c.Add(math3d.Vec3{X: 0.02, Y: 0.02, Z: 0.02})
		g.Diffuse[i], g.DiffuseDev[i] = c.Scale(d), luminance(c)*dev
		g.Rest[i], g.RestDev[i] = math3d.Vec3{X: 0.02 * q, Y: 0.02 * q, Z: 0.02 * q}, 0.02*qdev
	}
	return g, clean
}

func rmse(a, b []math3d.Vec3) float64 {
	sum := 0.0
	for i := range a {
		d := a[i].Sub(b[i])
		sum += float64(d.Dot(d)) / 3
	}
	return math.Sqrt(sum / float64(len(a)))
}

func noisy(g *Guides) []math3d.Vec3 {
	out := make([]math3d.Vec3, len(g.Diffuse))
	for i, d := range g.Diffuse {
		out[i] = d.Add(g.Rest[i])
	}
	return out
}

func TestDenoiseRemovesNoise(t *testing.T) {
	g, clean := noisyGuides(150, 110, 16)
	out := Denoise(g)
	before, after := rmse(noisy(g), clean), rmse(out, clean)
	if after > 0.5*before {
		t.Errorf("the error is %.4f of %.4f before", after, before)
	}
	if again := Denoise(g); !slices.Equal(out, again) {
		t.Error("two runs differ")
	}
}

// TestDenoiseTiles checks that tiles, which see only their surroundings, join without a seam.
func TestDenoiseTiles(t *testing.T) {
	g, clean := noisyGuides(380, 340, 16)
	whole := Denoise(g)
	tiles := 0
	f := newTileFilter()
	defer f.close()
	parts, err := g.denoise(352*352, func(t *tile, s scales) (func(x, y int) (d, r math3d.Vec3), error) {
		tiles++
		return f.filter(t, s)
	})
	if err != nil {
		t.Fatal(err)
	}
	if tiles < 4 {
		t.Fatalf("%d tiles", tiles)
	}
	if off, left := rmse(parts, whole), rmse(whole, clean); off > 0.1*left {
		t.Errorf("the tiles are %.5f from the whole picture, which is %.5f from the clean one", off, left)
	}
}

func TestShuffle(t *testing.T) {
	x := newTensor(3, 8, 6)
	for c := range x.c {
		for y := range x.h {
			for i := range x.w {
				x.row(c, y)[1+i] = float32(100*c + 10*y + i)
			}
		}
	}
	u := x.unshuffled(nil)
	if got, want := u.row(4*1+2+1, 2)[1+3], x.row(1, 5)[1+7]; got != want {
		t.Errorf("plane 7 at 3, 2 is %v, want %v", got, want)
	}
	if !slices.Equal(u.shuffled(nil).data, x.data) {
		t.Error("shuffled does not undo unshuffled")
	}
}

// TestConvolution holds the fast loops to the definition.
func TestConvolution(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	l := layer{in: 5, out: 3, size: 3, weights: make([]float32, 5*3*9), bias: []float32{0.1, -0.2, 0.3}}
	for i := range l.weights {
		l.weights[i] = rng.Float32() - 0.5
	}
	a, b := newTensor(2, 7, 4), newTensor(3, 7, 4)
	at := func(c, x, y int) *float32 {
		p := a
		if c >= 2 {
			p, c = b, c-2
		}
		return &p.row(c, y)[1+x]
	}
	for c := range 5 {
		for y := range 4 {
			for x := range 7 {
				*at(c, x, y) = rng.Float32()
			}
		}
	}
	out := l.apply(nil, false, a, b)
	for o := range 3 {
		for y := range 4 {
			for x := range 7 {
				want := float64(l.bias[o])
				for c := range 5 {
					for k := range 9 {
						if qx, qy := x+k%3-1, y+k/3-1; qx >= 0 && qy >= 0 && qx < 7 && qy < 4 {
							want += float64(l.weights[(o*5+c)*9+k] * *at(c, qx, qy))
						}
					}
				}
				if got := out.row(o, y)[1+x]; math.Abs(float64(got)-want) > 1e-5 {
					t.Fatalf("plane %d at %d, %d is %v, want %v", o, x, y, got, want)
				}
			}
		}
	}
}

// TestConvolutionSkipsOnlyZeros holds a layer whose input is zero in places to one that leaves out nothing, bit for bit.
func TestConvolutionSkipsOnlyZeros(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	const w, h = 75, 9
	l := layer{in: 6, out: 4, size: 3, weights: make([]float32, 6*4*9), bias: []float32{0.1, -0.2, 0, -0.4}}
	for i := range l.weights {
		l.weights[i] = rng.Float32() - 0.5
	}
	x := newTensor(l.in, w, h)
	spans := 0
	for c := range l.in {
		for y := range h {
			row := x.row(c, y)[1:]
			for i := 0; i < w; i += 1 + rng.IntN(30) {
				if rng.IntN(3) == 0 {
					row[i] = rng.Float32()
				}
			}
			spans += len(liveSpans(nil, x.row(c, y), x.row(c, y), x.row(c, y), w))
		}
	}
	if spans < l.in*h/2 {
		t.Fatalf("only %d spans: the rows are all zeros or none", spans)
	}
	got := l.apply(nil, true, x)
	for o := range l.out {
		for y := range h {
			want := make([]float32, w)
			for i := range want {
				want[i] = l.bias[o]
			}
			for c := range l.in {
				addConvolved(want, x.row(c, y-1), x.row(c, y), x.row(c, y+1), (*[9]float32)(l.weights[(o*l.in+c)*9:]))
			}
			for i, v := range got.row(o, y)[1 : w+1] {
				if v != max(want[i], 0) {
					t.Fatalf("plane %d at %d, %d is %v, want %v", o, i, y, v, max(want[i], 0))
				}
			}
		}
	}
}

// TestDenoiseReusesMemory fills the memory one picture leaves for the next with NaN, and runs the next on another number of processors.
func TestDenoiseReusesMemory(t *testing.T) {
	g, _ := noisyGuides(100, 70, 8)
	f := newTileFilter()
	defer f.close()
	run := func() []math3d.Vec3 {
		pix, err := g.denoise(tilePixels, f.filter)
		if err != nil {
			t.Fatal(err)
		}
		return pix
	}
	first := run()
	f.mem.release(f.last...)
	f.last = nil
	lent := 0
	for _, free := range f.mem.free {
		for _, data := range free {
			lent++
			for i := range data {
				data[i] = float32(math.NaN())
			}
		}
	}
	if lent == 0 {
		t.Fatal("a picture leaves no memory for the next")
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(3))
	if !slices.Equal(run(), first) {
		t.Error("a picture depends on what was in its memory or on the number of processors")
	}
}

func TestExpBelow(t *testing.T) {
	// Every 1009th float32 from 0 to where nothing is left, and the ends of the normal numbers.
	xs := []float32{0, -87, -87.00001, -87.33654, -87.33655, -103.97, -104, float32(math.Inf(-1)), float32(math.Copysign(0, -1))}
	for b := uint32(0); b <= math.Float32bits(104); b += 1009 {
		xs = append(xs, -math.Float32frombits(b))
	}
	for _, x := range xs {
		if got, want := expBelow(x), float32(math.Exp(float64(x))); got != want {
			t.Fatalf("e^%v is %v, want %v", x, got, want)
		}
	}
	if got := expBelow(float32(math.NaN())); got == got {
		t.Error("e^NaN is a number")
	}
}

func TestParseNetworkRefusesBrokenWeights(t *testing.T) {
	for name, data := range map[string][]byte{"empty": nil, "short": weightData[:len(weightData)-2], "long": append(slices.Clone(weightData), 0, 0), "other file": append([]byte("PNG1"), weightData[4:]...)} {
		if _, err := parseNetwork(data); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestHalfFloats(t *testing.T) {
	for v, want := range map[float32]uint16{0: 0, 1: 0x3c00, -2: 0xc000, 65504: 0x7bff, 1e9: 0x7bff, 0.5: 0x3800, 1.0 / (1 << 24): 1, 0.0999755859375: 0x2e66} {
		if got := halfFromFloat(v); got != want {
			t.Errorf("%v is %#04x, want %#04x", v, got, want)
		}
		if v < 1e5 && floatFromHalf(want) != v {
			t.Errorf("%#04x is %v, want %v", want, floatFromHalf(want), v)
		}
	}
	for h := range uint16(0x7c00) {
		if got := halfFromFloat(floatFromHalf(h)); got != h {
			t.Fatalf("%#04x comes back as %#04x", h, got)
		}
	}
}

// TestGPUMatchesCPU runs the shaders on the machine's own GPU where it has one.
func TestGPUMatchesCPU(t *testing.T) {
	hw, err := gpu.NewComputeRenderer()
	if err != nil {
		t.Skipf("no hardware GPU: %v", err)
	}
	defer hw.Close()
	g, err := NewGPU(hw)
	if err != nil {
		t.Skipf("no GPU denoiser: %v", err)
	}
	defer g.Close()
	guides, _ := noisyGuides(150, 110, 16)
	want := Denoise(guides)
	got, err := g.Denoise(guides)
	if err != nil {
		t.Fatal(err)
	}
	for i := range want {
		if d := got[i].Sub(want[i]); d.Len() > 0.01*(want[i].Len()+0.05) {
			t.Fatalf("pixel %d is %v, on the CPU %v", i, got[i], want[i])
		}
	}
}

func TestWriteGuides(t *testing.T) {
	g, _ := noisyGuides(6, 5, 4)
	var b writer
	if err := g.Write(&b); err != nil {
		t.Fatal(err)
	}
	if want := 16 + 2*guideChannels*6*5; len(b) != want {
		t.Fatalf("%d bytes, want %d", len(b), want)
	}
	if got := floatFromHalf(binary.LittleEndian.Uint16(b[16+2*(8*30+7):])); math.Abs(float64(got-g.Albedo[7].Z)) > 1e-3 {
		t.Errorf("blue albedo of pixel 7 is %v, want %v", got, g.Albedo[7].Z)
	}
}

type writer []byte

func (w *writer) Write(p []byte) (int, error) {
	*w = append(*w, p...)
	return len(p), nil
}
