package smokesim

import (
	"math"
	"slices"
	"testing"
)

// swirl fills a closed domain with four counter-rotating eddies about z, a divergence-free flow that lasts where nothing damps it.
func swirl(t *testing.T, solver string) *Sim {
	t.Helper()
	o := tinyOptions()
	o.Res, o.Boundary, o.Emitters, o.Solver = 32, BoundaryClosed, nil, solver
	o.BuoyancyDensity, o.BuoyancyHeat, o.Vorticity, o.Turbulence = 0, 0, 0, 0
	s := newSim(t, o)
	w := 2 * math.Pi / float64(s.NX)
	stream := func(i, j int) float64 { return math.Sin(w*float64(i)) * math.Sin(w*float64(j)) / w }
	for k := range s.NZ {
		for j := range s.NY {
			for i := range s.NX + 1 {
				s.D.VelX()[i+(s.NX+1)*(j+s.NY*k)] = float32(stream(i, j+1) - stream(i, j))
			}
		}
		for j := range s.NY + 1 {
			for i := range s.NX {
				s.D.VelY()[i+s.NX*(j+(s.NY+1)*k)] = float32(stream(i, j) - stream(i+1, j))
			}
		}
	}
	return s
}

func energy(s *Sim) float64 {
	e := 0.0
	for _, f := range [][]float32{s.D.VelX(), s.D.VelY(), s.D.VelZ()} {
		for _, v := range f {
			e += float64(v) * float64(v)
		}
	}
	return e
}

// TestSharpSolverKeepsEddies lets the eddies turn for two seconds: fluid3d's averaging drains most of their energy, the sharp solver little of it, and it may add no more than a few percent, which its clamped second-order advection can.
func TestSharpSolverKeepsEddies(t *testing.T) {
	left := map[string]float64{}
	for _, solver := range []string{SolverSharp, SolverNSGo} {
		s := swirl(t, solver)
		before := energy(s)
		for range 48 {
			s.Step()
		}
		left[solver] = energy(s) / before
	}
	t.Logf("energy left: sharp %.3f, nsgo %.3f", left[SolverSharp], left[SolverNSGo])
	if left[SolverSharp] < 0.9 || left[SolverSharp] > 1.03 || left[SolverNSGo] > 0.8 {
		t.Fatalf("energy left: %v, want the sharp solver to keep at least 0.9 and add at most 0.03", left)
	}
}

// TestSharpSolverStepsFollowTheSpeed takes one step a frame through still air and more as the gas speeds up, and lands on the frame either way.
func TestSharpSolverStepsFollowTheSpeed(t *testing.T) {
	o := tinyOptions()
	o.Res, o.Domain = 32, [3]float64{1, 2, 1}
	s := newSim(t, o)
	s.Frame(o.DT, 0)
	if s.Steps != 1 || math.Abs(s.Time-o.DT) > 1e-12 {
		t.Fatalf("the first frame took %d steps to %g s, want 1 to %g", s.Steps, s.Time, o.DT)
	}
	o.Emitters[0].Velocity = [3]float64{0, 8, 0}
	s = newSim(t, o)
	s.Frame(o.DT, 0)
	if want := int(math.Ceil(8 * o.DT / (stepCells * s.DX))); s.Steps < want || s.Steps > maxSteps {
		t.Fatalf("gas at 8 m/s took %d steps, want %d to %d", s.Steps, want, maxSteps)
	}
	if math.Abs(s.Time-o.DT) > 1e-12 {
		t.Fatalf("the frame ended at %g s, want %g", s.Time, o.DT)
	}
	n := s.Steps
	s.Frame(o.DT, 3)
	if s.Steps != n+3 {
		t.Fatalf("a frame of 3 steps took %d", s.Steps-n)
	}
}

// TestPoissonSolvesUnevenBoxes projects noise in boxes whose sides differ, open and closed.
func TestPoissonSolvesUnevenBoxes(t *testing.T) {
	for _, boundary := range []string{BoundaryOpen, BoundaryClosed} {
		o := tinyOptions()
		o.Res, o.Domain, o.Boundary = 20, [3]float64{1, 0.35, 0.8}, boundary
		s := newSim(t, o)
		for a, f := range s.gas.velocity() {
			for i := range f {
				f[i] = float32(2*hash3(i, a, 0, 1) - 1)
			}
		}
		s.gas.walls(s.gas.velocity())
		before := s.D.MaxDivergence()
		s.gas.pois.project(s.gas.velocity())
		if after := s.D.MaxDivergence(); before < 10 || after > 1e-4*before {
			t.Errorf("%s %dx%dx%d: divergence %g -> %g", boundary, s.NX, s.NY, s.NZ, before, after)
		}
	}
}

// TestOpenDomainKeepsItsPace holds a wide fire in an open domain to the speed its heat can lift gas to over the domain's height. Air drawn in through the sides at the speed of the gas there fed its own draught beyond that, which blew the flames out. The speed is the one that one face in 200 passes, since a single gust of the turbulence says nothing about the stream.
func TestOpenDomainKeepsItsPace(t *testing.T) {
	o := tinyOptions()
	o.Res, o.Domain, o.Flow, o.Burn, o.Turbulence = 32, [3]float64{1.2, 1.5, 1.2}, FlowFire, 2, 0.8
	o.Emitters[0].Center, o.Emitters[0].Size = [3]float64{0, 0.15, 0}, [3]float64{0.5, 0.5, 0.5}
	s := newSim(t, o)
	top := 0.0
	for range 48 {
		s.Frame(1.0/24, 0)
		for _, f := range s.gas.velocity() {
			speed := make([]float64, len(f))
			for i, v := range f {
				speed[i] = math.Abs(float64(v))
			}
			slices.Sort(speed)
			top = max(top, speed[len(speed)-len(speed)/200])
		}
	}
	free := math.Sqrt(2 * buoyancyAccel * o.MaxTemp * o.Domain[1])
	t.Logf("fastest gas %.1f m/s, freely lifted %.1f m/s", top, free)
	if top > free {
		t.Errorf("gas reaches %.1f m/s, more than the %.1f m/s its heat can lift it to", top, free)
	}
}

// TestTurbulentEmitterIsPatchy holds that an emitter with turbulence gives off patches of fuel, and one without the same everywhere.
func TestTurbulentEmitterIsPatchy(t *testing.T) {
	o := tinyOptions()
	o.Res, o.Flow = 32, FlowFire
	for _, turbulence := range []float64{0, 0.3} {
		o.Turbulence = turbulence
		s := newSim(t, o)
		s.emit(o.DT)
		lo, hi := 1.0, 0.0
		for c, a := range s.cover[0] {
			if a == 1 {
				lo, hi = min(lo, float64(s.Fuel[c])), max(hi, float64(s.Fuel[c]))
			}
		}
		if turbulence == 0 && (lo != 1 || hi != 1) || turbulence > 0 && (lo > 0.5 || hi < 0.9) {
			t.Errorf("turbulence %v: fuel from %.2f to %.2f within the emitter", turbulence, lo, hi)
		}
	}
}

// TestNSGoSolverEmitsEvenSmoke holds that SolverNSGo, whose look games are tuned to, keeps its emitter's smoke at one density however turbulent it is, where SolverSharp's is uneven.
func TestNSGoSolverEmitsEvenSmoke(t *testing.T) {
	for _, solver := range []string{SolverNSGo, SolverSharp} {
		o := tinyOptions()
		o.Solver, o.Turbulence = solver, 1
		s := newSim(t, o)
		s.emit(o.DT)
		even := true
		for c, a := range s.cover[0] {
			even = even && s.D.Density()[c] == float32(a*o.Emitters[0].Density)
		}
		if even != (solver == SolverNSGo) {
			t.Errorf("%s: even density %v", solver, even)
		}
	}
}
