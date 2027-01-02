// Package smokesim bakes Blender-style Mantaflow smoke and fire. Its own gas solver (gas.go) keeps the small eddies that make smoke billow; NSGo Game's fluid3d, which a game runs live and which also runs on the GPU, can step the gas instead. To either kiln adds Blender's absolute-value flow emission from discs, spheres, boxes, planes and voxelized meshes, and Mantaflow's fuel, reaction and flame burn. Both solvers are bit-exact on every architecture; the burn and the renderer here are bit-exact within a GOARCH, splitting every loop into z slices written or summed in slice order.
package smokesim

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/fluid3d"
)

// Flow types, Blender's flow Smoke, Fire and Fire + Smoke.
const (
	FlowSmoke = "smoke"
	FlowFire  = "fire"
	FlowBoth  = "both"
)

// Domain boundaries: open lets gas leave through every side, closed walls it in.
const (
	BoundaryOpen   = "open"
	BoundaryClosed = "closed"
)

// Gas solvers: sharp is kiln's own, in as many steps a frame as the gas's speed needs; nsgo is NSGo Game's fluid3d.
const (
	SolverSharp = "sharp"
	SolverNSGo  = "nsgo"
)

// Emitter shapes; a mesh emitter carries its triangles in Emitter.Mesh.
const (
	ShapeDisc   = "disc"
	ShapeSphere = "sphere"
	ShapeBox    = "box"
	ShapePlane  = "plane"
	ShapeMesh   = "mesh"
)

// MaxRes is the most cells along one side, fluid3d's limit.
const MaxRes = fluid3d.MaxAxisResolution

// buoyancyAccel is the upward acceleration, in m/s², of one unit of density or heat at a buoyancy coefficient of 1: gravity, as Mantaflow scales its buoyancy.
const buoyancyAccel = 9.81

// Mesh is a closed triangle mesh in metres.
type Mesh struct {
	Verts [][3]float64
	Tris  [][3]int32
}

// Emitter is one flow object. Positions are in metres in the domain's frame: x and z centred on the domain, y up from its floor.
type Emitter struct {
	Shape string
	// Center is the shape's centre; a mesh's bounding box is centred on it.
	Center [3]float64
	// Size is the full extent of a box or of a disc lying flat, which is as wide as Size[0] and Size[2] and as thick as Size[1], the diameter of a sphere (Size[0]) and the width and depth of a plane (one cell thick); a mesh is scaled uniformly so its longest side is the largest component.
	Size     [3]float64
	Mesh     *Mesh
	Velocity [3]float64
	// Temperature is the heat set in the emitter, Blender's flow Temperature Difference.
	Temperature float64
	// Density is the smoke density set in the emitter.
	Density float64
	// FuelAmount is the fuel set in the emitter of a fire flow, Blender's Flame Rate.
	FuelAmount float64
	// Burst, when > 0, stops emission after that many seconds; 0 emits for the whole run.
	Burst float64
}

// Options configures a domain.
type Options struct {
	// Res is the number of cells along the domain's longest side.
	Res int
	// Domain is the domain's size in metres; each side gets round(side/dx) cells, at least 4.
	Domain [3]float64
	// DT is the step in seconds, at least 1/240 s, fluid3d's highest step rate, with SolverNSGo.
	DT float64
	// Solver is SolverSharp, the default, or SolverNSGo.
	Solver   string
	Flow     string
	Boundary string
	// PressureIters is fluid3d's fixed count of red-black Gauss-Seidel pressure iterations per step; SolverSharp solves the pressure exactly.
	PressureIters int
	// BuoyancyDensity and BuoyancyHeat scale the upward force of density and heat, Blender's Buoyancy Density and Heat.
	BuoyancyDensity, BuoyancyHeat float64
	Vorticity                     float64
	// Dissipation is the rate per second at which smoke fades.
	Dissipation float64
	// Burn is the fuel burnt per second (Blender's Reaction Speed), FlameSmoke the smoke a burn gives off, IgnitionTemp and MaxTemp the heat of a flame's edge and core.
	Burn, FlameSmoke, IgnitionTemp, MaxTemp float64
	// Turbulence is the amplitude in m/s of the seeded noise added to the emitter's velocity.
	Turbulence float64
	// Detail is the strength of the eddies finer than the grid that SolverSharp adds to the picture, 1 being about what the flow would have on a finer grid; 0 leaves the picture at the grid's own.
	Detail   float64
	Seed     int64
	Emitters []Emitter
}

// Validate reports the first option out of range.
func (o *Options) Validate() error {
	switch {
	case o.Res < 8 || o.Res > MaxRes:
		return fmt.Errorf("resolution must be between 8 and %d, got %d", MaxRes, o.Res)
	case !(o.Domain[0] > 0 && o.Domain[1] > 0 && o.Domain[2] > 0) || anyNotFinite(o.Domain[:]...):
		return fmt.Errorf("domain sides must be > 0, got %v", o.Domain)
	case !(o.DT > 0) || anyNotFinite(o.DT) || o.Solver == SolverNSGo && 1/o.DT > float64(fluid3d.MaxStepRate)+1e-6:
		return fmt.Errorf("time step must be at least 1/%v s, got %v", fluid3d.MaxStepRate, o.DT)
	case o.Solver != "" && o.Solver != SolverSharp && o.Solver != SolverNSGo:
		return fmt.Errorf("solver must be %s or %s, got %q", SolverSharp, SolverNSGo, o.Solver)
	case o.Flow != FlowSmoke && o.Flow != FlowFire && o.Flow != FlowBoth:
		return fmt.Errorf("flow type must be %s, %s or %s, got %q", FlowSmoke, FlowFire, FlowBoth, o.Flow)
	case o.Boundary != BoundaryOpen && o.Boundary != BoundaryClosed:
		return fmt.Errorf("boundary must be %s or %s, got %q", BoundaryOpen, BoundaryClosed, o.Boundary)
	case o.PressureIters < 1 || o.PressureIters > fluid3d.MaxPressureIterations:
		return fmt.Errorf("pressure iterations must be between 1 and %d, got %d", fluid3d.MaxPressureIterations, o.PressureIters)
	case anyNotFinite(o.BuoyancyDensity, o.BuoyancyHeat, o.Turbulence, o.IgnitionTemp, o.MaxTemp):
		return errors.New("buoyancy, turbulence and flame temperatures must be finite")
	case o.Vorticity < 0 || anyNotFinite(o.Vorticity):
		return fmt.Errorf("vorticity must be >= 0, got %v", o.Vorticity)
	case o.Dissipation < 0 || anyNotFinite(o.Dissipation):
		return fmt.Errorf("dissipation must be >= 0, got %v", o.Dissipation)
	case o.Burn < 0 || anyNotFinite(o.Burn):
		return fmt.Errorf("burn rate must be >= 0, got %v", o.Burn)
	case o.FlameSmoke < 0 || anyNotFinite(o.FlameSmoke):
		return fmt.Errorf("flame smoke must be >= 0, got %v", o.FlameSmoke)
	case o.Turbulence < 0:
		return fmt.Errorf("turbulence must be >= 0, got %v", o.Turbulence)
	case o.Detail < 0 || anyNotFinite(o.Detail):
		return fmt.Errorf("detail must be >= 0, got %v", o.Detail)
	}
	if nx, ny, nz, _ := gridSize(*o); nx*ny*nz > fluid3d.MaxCells || max(nx, ny, nz) > MaxRes {
		return fmt.Errorf("a %dx%dx%d grid exceeds fluid3d's %d cells or %d per side", nx, ny, nz, fluid3d.MaxCells, MaxRes)
	}
	for i, e := range o.Emitters {
		switch e.Shape {
		case ShapeDisc, ShapeSphere, ShapeBox, ShapePlane:
		case ShapeMesh:
			if e.Mesh == nil || len(e.Mesh.Tris) == 0 {
				return fmt.Errorf("emitter %d: mesh has no triangles", i)
			}
		default:
			return fmt.Errorf("emitter %d: unknown shape %q", i, e.Shape)
		}
		if anyNotFinite(append(append(e.Center[:], e.Size[:]...), e.Velocity[:]...)...) || anyNotFinite(e.Temperature, e.Density, e.FuelAmount, e.Burst) {
			return fmt.Errorf("emitter %d: values must be finite", i)
		}
		if !(e.Size[0] > 0) || e.Size[1] < 0 || e.Size[2] < 0 || ((e.Shape == ShapeBox || e.Shape == ShapeDisc) && !(e.Size[1] > 0 && e.Size[2] > 0)) || (e.Shape == ShapePlane && !(e.Size[2] > 0)) {
			return fmt.Errorf("emitter %d: size must be > 0, got %v", i, e.Size)
		}
		if e.Density < 0 || e.FuelAmount < 0 || e.Burst < 0 || e.Temperature < 0 {
			return fmt.Errorf("emitter %d: density, temperature, flame rate and burst must be >= 0", i)
		}
	}
	return nil
}

func anyNotFinite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return true
		}
	}
	return false
}

// gridSize is the cells along each side of o's domain and their size in metres; the cells are cubes, so each side is rounded to whole cells.
func gridSize(o Options) (nx, ny, nz int, dx float64) {
	dx = max(o.Domain[0], o.Domain[1], o.Domain[2]) / float64(o.Res)
	cells := func(side float64) int { return max(4, int(math.Round(side/dx))) }
	return cells(o.Domain[0]), cells(o.Domain[1]), cells(o.Domain[2]), dx
}

// Sim is a running domain. Cell (i, j, k) is at index i + NX*(j + NY*k); its centre is at ((i+0.5)*DX - sizeX/2, (j+0.5)*DX, (k+0.5)*DX - sizeZ/2).
type Sim struct {
	NX, NY, NZ int
	DX         float64
	// D is the fluid3d domain holding density, heat and the face velocities, which SolverSharp steps in place. It swaps its buffers every step, so its slices are fetched afresh after each. When Bake steps on the GPU, D is never stepped and holds the GPU's density and heat as last read back; its face velocities stay zero.
	D *fluid3d.Domain
	// Fuel, React and Flame are the fire's cell fields; Flame is the burn of the last step, the only thing that glows.
	Fuel, React []float32
	Flame       []float64
	// Time is the simulated time in seconds, Steps the steps taken.
	Time  float64
	Steps int

	o       Options
	cover   [][]float64 // per emitter, per cell coverage in [0, 1]
	scratch []float32
	back    [3][]float64 // cell back-trace positions
	pool    *pool
	gas     *gas    // nil with SolverNSGo
	detail  *detail // nil without Options.Detail
	// push is the stirring of the last step at cell centres, rode how many cells its eddies have risen.
	push [3][]float32
	rode float64
	// cellVel holds the cell-centred velocities a GPU step last read back; the CPU path leaves it nil and reads D's faces.
	cellVel [3][]float32
}

// New sets up an empty domain at rest and voxelizes its emitters.
func New(o Options) (*Sim, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	nx, ny, nz, dx := gridSize(o)
	rate := 1 / o.DT
	if o.Solver != SolverNSGo {
		// The domain only holds SolverSharp's fields and never steps.
		rate = 1
	}
	boundary := fluid3d.BoundaryOpen
	if o.Boundary == BoundaryClosed {
		boundary = fluid3d.BoundaryClosed
	}
	d, err := fluid3d.NewDomain(fluid3d.Config{
		NX: nx, NY: ny, NZ: nz,
		Size:               [3]float32{float32(float64(nx) * dx), float32(float64(ny) * dx), float32(float64(nz) * dx)},
		StepRate:           float32(rate),
		Substeps:           1,
		Seed:               uint64(o.Seed),
		Boundary:           boundary,
		Buoyancy:           float32(o.BuoyancyDensity * buoyancyAccel),
		HeatBuoyancy:       float32(o.BuoyancyHeat * buoyancyAccel),
		Vorticity:          float32(o.Vorticity),
		Dissipation:        float32(o.Dissipation),
		PressureIterations: o.PressureIters,
	})
	if err != nil {
		return nil, err
	}
	s := &Sim{NX: nx, NY: ny, NZ: nz, DX: dx, D: d, o: o}
	n := nx * ny * nz
	s.Fuel, s.React, s.Flame, s.scratch = make([]float32, n), make([]float32, n), make([]float64, n), make([]float32, n)
	for i := range s.back {
		s.back[i] = make([]float64, n)
	}
	s.pool = newPool(nz + 1)
	skin := meshSkin
	if o.Solver == SolverNSGo {
		skin = 0
	}
	for _, e := range o.Emitters {
		s.cover = append(s.cover, s.voxelize(e, skin))
	}
	if o.Solver != SolverNSGo {
		s.gas = newGas(s)
		if o.Detail > 0 {
			s.detail = newDetail(s)
		}
	}
	return s, nil
}

// Size is the domain's size in metres, rounded to whole cells.
func (s *Sim) Size() [3]float64 {
	return [3]float64{float64(s.NX) * s.DX, float64(s.NY) * s.DX, float64(s.NZ) * s.DX}
}

// Cell returns the index of cell (i, j, k).
func (s *Sim) Cell(i, j, k int) int { return i + s.NX*(j+s.NY*k) }

// EmitterCoverage is the fraction of each cell emitter e fills.
func (s *Sim) EmitterCoverage(e int) []float64 { return s.cover[e] }

// Density is the smoke density of every cell after the last step.
func (s *Sim) Density() []float32 { return s.D.Density() }

// Step emits, burns and advances the gas by Options.DT.
func (s *Sim) Step() { s.advance(s.o.DT) }

// Frame advances the gas by dt seconds in steps equal steps, or, at 0, in as many as its speed needs with SolverSharp and one with SolverNSGo, whose steps are Options.DT long.
func (s *Sim) Frame(dt float64, steps int) {
	if steps == 0 {
		steps = 1
		if s.gas != nil {
			steps = s.gas.steps(dt)
		}
	}
	for range steps {
		s.advance(dt / float64(steps))
	}
}

// advance emits, burns and moves the gas by dt: the solver adds buoyancy and vorticity, projects, carries density and heat and dissipates, and the fire's fuel follows the same velocity.
func (s *Sim) advance(dt float64) {
	s.emit(dt)
	fire := s.o.Flow != FlowSmoke
	if fire {
		s.burn(dt)
		if s.detail != nil {
			s.burnDetail(dt)
		}
	}
	switch {
	case s.gas != nil:
		fields := [][]float32{s.D.Density(), s.D.Temperature()}
		if fire {
			fields = append(fields, s.Fuel, s.React)
		}
		s.stir(dt)
		s.gas.step(dt, fields...)
		if fire {
			keep, heat := float32(math.Exp(-radiates*dt)), s.D.Temperature()
			for c := range heat {
				heat[c] *= keep
			}
		}
		if s.o.Dissipation > 0 {
			keep := float32(math.Exp(-s.o.Dissipation * dt))
			dens := s.D.Density()
			for c := range dens {
				dens[c] *= keep
			}
			if s.detail != nil {
				for c := range s.detail.dens {
					s.detail.dens[c] *= keep
				}
			}
		}
	default:
		s.D.Step()
		if fire {
			s.advectFire(dt)
		}
	}
	s.Time += dt
	s.Steps++
}

// emit sets each active emitter's density, heat, fuel and reaction to at least its value times its coverage, as Blender's flow does, and blends the velocity of the faces around it toward its own plus turbulence; an emitter without a velocity leaves the gas to rise through it and stirs it with the turbulence alone, which SolverNSGo, whose look games were tuned to, holds the gas to instead. It writes the grids itself: fluid3d's EmitReplace holds density and heat the same way, but its fuel is a rate it adds (pkg/fluid3d/config.go:192), it has no reaction field, and it injects inside Step after advecting velocity, blending the velocity in at 10 per second with its own seeded jitter (pkg/fluid3d/domain.go:676-684).
func (s *Sim) emit(dt float64) {
	dens, heat := s.D.Density(), s.D.Temperature()
	smoke := s.o.Flow != FlowFire
	fire := s.o.Flow != FlowSmoke
	for ei, e := range s.o.Emitters {
		if !s.active(e) {
			continue
		}
		cov := s.cover[ei]
		size, follow := s.Size(), s.follow(dt)
		s.pool.slices(s.NZ, func(k int) {
			for c := k * s.NX * s.NY; c < (k+1)*s.NX*s.NY; c++ {
				a := cov[c]
				if a <= 0 {
					continue
				}
				share, thick := 1.0, 1.0
				if s.gas != nil {
					share = s.bed(&e, (float64(c%s.NX)+0.5)*s.DX-size[0]/2, (float64(c/s.NX%s.NY)+0.5)*s.DX, (float64(k)+0.5)*s.DX-size[2]/2, s.DX)
					thick = 1 - smokeDepth*(1-share)
				} else if fire {
					share = s.patches(&e, c%s.NX, c/s.NX%s.NY, k)
				}
				if smoke {
					dens[c] = settle(dens[c], a*e.Density*thick, follow)
				}
				if fire {
					a *= share
				}
				heat[c] = max(heat[c], float32(a*e.Temperature))
				if fire {
					if e.FuelAmount > 0 {
						s.Fuel[c] = settle(s.Fuel[c], a*e.FuelAmount, follow)
						react := a
						if s.gas != nil {
							react *= a
						}
						s.React[c] = settle(s.React[c], react, follow)
					}
				}
			}
		})
		if s.detail != nil {
			s.emitDetail(ei, dt)
		}
		if e.Velocity == [3]float64{} && (s.gas != nil || s.o.Turbulence == 0) {
			continue
		}
		t, seed, turb := s.Time, s.o.Seed, s.o.Turbulence
		if s.gas != nil {
			turb = 0
		}
		at := func(i, j, k int) float64 {
			if i < 0 || j < 0 || k < 0 || i >= s.NX || j >= s.NY || k >= s.NZ {
				return 0
			}
			return cov[s.Cell(i, j, k)]
		}
		for comp, l := range [3]lattice{s.uLattice(), s.vLattice(), s.wLattice()} {
			vel := [3][]float32{s.D.VelX(), s.D.VelY(), s.D.VelZ()}[comp]
			s.pool.slices(l.nz, func(k int) {
				for j := range l.ny {
					for i := range l.nx {
						// A face takes the larger coverage of the two cells it separates.
						a, b := at(i, j, k), 0.0
						switch comp {
						case 0:
							b = at(i-1, j, k)
						case 1:
							b = at(i, j-1, k)
						default:
							b = at(i, j, k-1)
						}
						w := max(a, b)
						if w <= 0 {
							continue
						}
						target := e.Velocity[comp]
						if turb > 0 {
							const freq = 4.0 // noise cells per metre
							x := (float64(i)+l.ox)*s.DX - size[0]/2
							y := (float64(j) + l.oy) * s.DX
							z := (float64(k)+l.oz)*s.DX - size[2]/2
							target += turb * valueNoise4(x*freq, y*freq, z*freq, t*3, seed+int64(comp)*7919)
						}
						idx := i + l.nx*(j+l.ny*k)
						vel[idx] += float32((target - float64(vel[idx])) * w)
					}
				}
			})
		}
	}
}

// active reports whether e still emits: a burst stops after its seconds.
func (s *Sim) active(e Emitter) bool { return e.Burst <= 0 || s.Time < e.Burst-1e-9 }

// emitting reports whether any emitter still emits.
func (s *Sim) emitting() bool {
	for _, e := range s.o.Emitters {
		if s.active(e) {
			return true
		}
	}
	return false
}

// burn is Mantaflow's processBurn: fuel burns at the reaction speed, the reaction coordinate falls with it, the flame is its square root, burning fuel gives off smoke and a flame heats its cell between the ignition and maximum temperature. It lives here because fluid3d's burn is a different model: fuel above the ignition burns at a fixed rate into smoke and heat it adds, with no reaction coordinate and no flame temperature to heat towards (pkg/fluid3d/domain.go:1787-1823).
func (s *Sim) burn(dt float64) {
	rate := s.o.Burn * dt
	if rate <= 0 {
		// Fuel that does not burn gives no flame.
		clear(s.Flame)
		return
	}
	dens, heat := s.D.Density(), s.D.Temperature()
	s.pool.slices(s.NZ, func(k int) {
		for c := k * s.NX * s.NY; c < (k+1)*s.NX*s.NY; c++ {
			orig := float64(s.Fuel[c])
			if orig <= 1e-9 {
				s.Fuel[c], s.React[c], s.Flame[c] = 0, 0, 0
				continue
			}
			fuel := max(orig-rate, 0)
			s.Fuel[c] = float32(fuel)
			s.React[c] *= float32(fuel / orig)
			flame := math.Sqrt(max(float64(s.React[c]), 0))
			s.Flame[c] = flame
			dens[c] = float32(min(float64(dens[c])+burntSmoke(orig, fuel)*s.o.FlameSmoke, 1))
			if flame > 0 {
				heat[c] = max(heat[c], float32((1-flame)*s.o.IgnitionTemp+flame*s.o.MaxTemp))
			}
		}
	})
}
