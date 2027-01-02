package smokesim

import (
	"bytes"
	"math"
	"runtime"
	"testing"
)

// tinyOptions is a 16-cell cube domain with a hot smoke sphere near its floor.
func tinyOptions() Options {
	return Options{
		Res:             16,
		Domain:          [3]float64{1, 1, 1},
		DT:              1.0 / 24,
		Flow:            FlowSmoke,
		Boundary:        BoundaryOpen,
		PressureIters:   64,
		BuoyancyDensity: 1,
		BuoyancyHeat:    1,
		Vorticity:       0.2,
		Burn:            0.75,
		FlameSmoke:      1,
		IgnitionTemp:    1.5,
		MaxTemp:         3,
		Turbulence:      0.3,
		Seed:            7,
		Emitters: []Emitter{{
			Shape:       ShapeSphere,
			Center:      [3]float64{0, 0.2, 0},
			Size:        [3]float64{0.3, 0.3, 0.3},
			Temperature: 1,
			Density:     1,
			FuelAmount:  1,
		}},
	}
}

func newSim(t *testing.T, o Options) *Sim {
	t.Helper()
	s, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStepProjectsOutDivergence(t *testing.T) {
	for _, boundary := range []string{BoundaryOpen, BoundaryClosed} {
		o := tinyOptions()
		o.Boundary = boundary
		o.PressureIters = 128
		o.BuoyancyDensity, o.BuoyancyHeat, o.Vorticity, o.Turbulence = 0, 0, 0, 0
		o.Emitters = nil
		s := newSim(t, o)
		for i, f := range [][]float32{s.D.VelX(), s.D.VelY(), s.D.VelZ()} {
			for j := range f {
				f[j] = float32(2*hash3(j, i, 0, 1) - 1)
			}
		}
		before := s.D.MaxDivergence()
		s.Step()
		after := s.D.MaxDivergence()
		if before < 10 || after > 1e-3*before {
			t.Fatalf("%s: divergence %g -> %g", boundary, before, after)
		}
	}
}

func TestPlumeStaysNearlyDivergenceFree(t *testing.T) {
	o := tinyOptions()
	s := newSim(t, o)
	for range 24 {
		s.Step()
		// A buoyant plume accelerates by a few m/s each second; what the projection leaves is a small fraction of 1/dt.
		if d := s.D.MaxDivergence(); d > 0.1/float32(o.DT) {
			t.Fatalf("step %d: divergence %g", s.Steps, d)
		}
	}
}

func total(s *Sim) float64 { return s.D.TotalDensity() }

func TestDissipationDecreasesDensity(t *testing.T) {
	for _, boundary := range []string{BoundaryOpen, BoundaryClosed} {
		o := tinyOptions()
		o.Boundary = boundary
		o.Dissipation = 1.5
		o.Emitters[0].Burst = o.DT // one step of emission
		s := newSim(t, o)
		s.Step()
		prev := total(s)
		if prev <= 0 {
			t.Fatalf("%s: burst emitted no smoke", boundary)
		}
		for range 30 {
			s.Step()
			total := total(s)
			if !(total < prev) {
				t.Fatalf("%s: step %d: total density %g did not fall below %g", boundary, s.Steps, total, prev)
			}
			prev = total
		}
	}
}

func TestDensityBoundedWithoutDissipation(t *testing.T) {
	for _, boundary := range []string{BoundaryOpen, BoundaryClosed} {
		o := tinyOptions()
		o.Boundary = boundary
		o.Vorticity = 2
		o.Turbulence = 2
		s := newSim(t, o)
		for range 60 {
			s.Step()
			for _, d := range s.Density() {
				if math.IsNaN(float64(d)) || d < 0 || d > 1+1e-6 {
					t.Fatalf("%s: step %d: density %g outside [0, 1]", boundary, s.Steps, d)
				}
			}
			for _, f := range [][]float32{s.D.VelX(), s.D.VelY(), s.D.VelZ()} {
				for _, v := range f {
					if math.IsNaN(float64(v)) || math.Abs(float64(v)) > 50 {
						t.Fatalf("%s: step %d: velocity %g blew up", boundary, s.Steps, v)
					}
				}
			}
		}
	}
}

// centroidY is the density-weighted mean height of the smoke in cells.
func centroidY(s *Sim) float64 {
	m, my := 0.0, 0.0
	for k := range s.NZ {
		for j := range s.NY {
			for i := range s.NX {
				d := float64(s.Density()[s.Cell(i, j, k)])
				m += d
				my += d * (float64(j) + 0.5)
			}
		}
	}
	return my / m
}

func TestHotSmokeRises(t *testing.T) {
	o := tinyOptions()
	o.Domain = [3]float64{1, 2, 1}
	o.Emitters[0].Burst = 4 * o.DT
	s := newSim(t, o)
	for range 4 {
		s.Step()
	}
	prev := centroidY(s)
	start := prev
	for range 4 {
		for range 3 {
			s.Step()
		}
		c := centroidY(s)
		if !(c > prev) {
			t.Fatalf("centroid height fell from %g to %g at step %d", prev, c, s.Steps)
		}
		prev = c
	}
	if prev-start < 1 {
		t.Fatalf("smoke rose only %g cells", prev-start)
	}
	// Without heat or density buoyancy it stays put.
	o.BuoyancyDensity, o.BuoyancyHeat, o.Turbulence, o.Vorticity = 0, 0, 0, 0
	s = newSim(t, o)
	for range 16 {
		s.Step()
	}
	if c := centroidY(s); math.Abs(c-start) > 0.5 {
		t.Fatalf("smoke without buoyancy moved from %g to %g", start, c)
	}
	// Negative buoyancy, Blender's heavy smoke, makes it sink.
	o.BuoyancyDensity, o.BuoyancyHeat = -1, -1
	s = newSim(t, o)
	for range 16 {
		s.Step()
	}
	if c := centroidY(s); !(c < start-0.5) {
		t.Fatalf("smoke with negative buoyancy moved from %g to %g, want it to sink", start, c)
	}
}

func TestFireGlowsOnlyWhereFuelBurns(t *testing.T) {
	o := tinyOptions()
	o.Flow = FlowFire
	s := newSim(t, o)
	orig := make([]float32, len(s.Fuel))
	lit := 0
	for range 10 {
		s.emit(o.DT)
		copy(orig, s.Fuel)
		s.burn(o.DT)
		for c, f := range s.Flame {
			if f > 0 {
				lit++
				if !(orig[c] > 0 && s.Fuel[c] < orig[c]) {
					t.Fatalf("cell %d glows %g with fuel %g -> %g", c, f, orig[c], s.Fuel[c])
				}
			}
		}
		s.gas.step(o.DT, s.D.Density(), s.D.Temperature(), s.Fuel, s.React)
		s.Time += o.DT
	}
	if lit == 0 {
		t.Fatal("fire never lit")
	}
	// A fire flow gives off smoke as it burns; a smoke flow never glows.
	if total(s) <= 0 {
		t.Fatal("burning fuel gave off no smoke")
	}
	o.Flow = FlowSmoke
	s = newSim(t, o)
	for range 10 {
		s.Step()
	}
	for _, f := range s.Flame {
		if f != 0 {
			t.Fatal("smoke flow has a flame")
		}
	}
	// Fuel that does not burn does not glow.
	o.Flow, o.Burn = FlowFire, 0
	s = newSim(t, o)
	for range 5 {
		s.Step()
	}
	for _, f := range s.Flame {
		if f != 0 {
			t.Fatal("unburnt fuel glows")
		}
	}
}

// TestFlameOutshinesItsSmoke wants a fire that smokes as it burns to be the colour of flame where it burns hottest, not of the white smoke it is mixed with, at the intensity kiln smokesim has by default.
func TestFlameOutshinesItsSmoke(t *testing.T) {
	o := tinyOptions()
	o.Flow = FlowBoth
	look := testRender()
	look.FlameIntensity = 25
	r, err := Bake(BakeOptions{Sim: o, Render: look, Frames: 3, Substeps: 1, FPS: 24})
	if err != nil {
		t.Fatal(err)
	}
	var red, green, blue, n int
	pix := r.Frames[2].Color.Pix
	for i := 0; i < len(pix); i += 4 {
		if pix[i] > 200 {
			red, green, blue, n = red+int(pix[i]), green+int(pix[i+1]), blue+int(pix[i+2]), n+1
		}
	}
	if n == 0 || 100*green > 97*red || 100*blue > 70*red {
		t.Fatalf("the %d brightest pixels are %d, %d, %d on average, want yellow to orange", n, red/max(n, 1), green/max(n, 1), blue/max(n, 1))
	}
}

func TestRenderedFlameOnlyFromFire(t *testing.T) {
	bake := func(flow string) *BakeResult {
		o := tinyOptions()
		o.Flow = flow
		o.Emitters[0].Density = 0
		r, err := Bake(BakeOptions{Sim: o, Render: testRender(), Frames: 3, Substeps: 1, FPS: 24})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// A smoke flow emitting no density renders nothing; a fire flow glows.
	for _, fr := range bake(FlowSmoke).Frames {
		for _, p := range fr.Color.Pix {
			if p != 0 {
				t.Fatal("empty smoke flow rendered pixels")
			}
		}
	}
	warm := 0
	last := bake(FlowFire).Frames[2].Color
	for i := 0; i < len(last.Pix); i += 4 {
		if last.Pix[i] > last.Pix[i+2]+40 {
			warm++
		}
	}
	if warm == 0 {
		t.Fatal("fire rendered no warm pixels")
	}
}

func testRender() RenderOptions {
	return RenderOptions{View: ViewFront, Width: 16, Height: 16, Absorption: 12, Light: [3]float64{-1, 1.5, 1}, SelfShadow: true,
		SmokeColor: [3]float64{0.7, 0.7, 0.7}, FlameIntensity: 8, Normals: true, Motion: true, MotionRange: 0.1, SixWay: true}
}

func TestBakeDeterministicAcrossWorkers(t *testing.T) {
	o := tinyOptions()
	o.Flow = FlowBoth
	opts := BakeOptions{Sim: o, Render: testRender(), Frames: 4, Substeps: 1, FPS: 24, Loop: true, LoopFrames: 2}
	a, err := Bake(opts)
	if err != nil {
		t.Fatal(err)
	}
	prev := runtime.GOMAXPROCS(1)
	b, err := Bake(opts)
	runtime.GOMAXPROCS(prev)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Frames) != 4 || a.Steps != 6 {
		t.Fatalf("got %d frames over %d steps, want 4 over 6", len(a.Frames), a.Steps)
	}
	for i := range a.Frames {
		if !bytes.Equal(a.Frames[i].Color.Pix, b.Frames[i].Color.Pix) || !bytes.Equal(a.Frames[i].Normal.Pix, b.Frames[i].Normal.Pix) || !bytes.Equal(a.Frames[i].Motion.Pix, b.Frames[i].Motion.Pix) ||
			!bytes.Equal(a.Frames[i].SixWayPositive.Pix, b.Frames[i].SixWayPositive.Pix) || !bytes.Equal(a.Frames[i].SixWayNegative.Pix, b.Frames[i].SixWayNegative.Pix) {
			t.Fatalf("frame %d differs between runs", i)
		}
	}
}

func TestMeshEmitterVoxelizesClosedMesh(t *testing.T) {
	// A unit cube scaled to 0.5 m fills about 0.125 m³ of the domain.
	cube := &Mesh{
		Verts: [][3]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}, {0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}},
		Tris: [][3]int32{{0, 2, 1}, {0, 3, 2}, {4, 5, 6}, {4, 6, 7}, {0, 1, 5}, {0, 5, 4}, {3, 7, 6}, {3, 6, 2},
			{0, 4, 7}, {0, 7, 3}, {1, 2, 6}, {1, 6, 5}},
	}
	o := tinyOptions()
	o.Emitters = []Emitter{{Shape: ShapeMesh, Mesh: cube, Center: [3]float64{0, 0.5, 0}, Size: [3]float64{0.5, 0.5, 0.5}, Density: 1}}
	s := newSim(t, o)
	vol := 0.0
	for _, c := range s.EmitterCoverage(0) {
		vol += c
	}
	vol *= s.DX * s.DX * s.DX
	if math.Abs(vol-0.125) > 0.01 {
		t.Fatalf("mesh emitter volume %g, want about 0.125", vol)
	}
}

func TestValidateRejectsBadOptions(t *testing.T) {
	for name, mut := range map[string]func(*Options){
		"res":       func(o *Options) { o.Res = 2 },
		"domain":    func(o *Options) { o.Domain[1] = 0 },
		"boundary":  func(o *Options) { o.Boundary = "periodic" },
		"iters":     func(o *Options) { o.PressureIters = 1000 },
		"cells":     func(o *Options) { o.Res, o.Domain = 128, [3]float64{1, 1, 1} },
		"flow":      func(o *Options) { o.Flow = "water" },
		"vorticity": func(o *Options) { o.Vorticity = -1 },
		"nan":       func(o *Options) { o.BuoyancyHeat = math.NaN() },
		"shape":     func(o *Options) { o.Emitters[0].Shape = "cone" },
		"mesh":      func(o *Options) { o.Emitters[0].Shape = ShapeMesh },
		"size":      func(o *Options) { o.Emitters[0].Size[0] = 0 },
	} {
		o := tinyOptions()
		mut(&o)
		if _, err := New(o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
