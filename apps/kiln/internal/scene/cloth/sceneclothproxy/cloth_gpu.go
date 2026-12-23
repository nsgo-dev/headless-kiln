package sceneclothproxy

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d/gpuxpbd"
	"github.com/nsgo-dev/nsgo/gpu"
)

// clothGPUContact is how close to the floor's contact height, in metres, a GPU particle must end a frame to count as a collision hit.
const clothGPUContact = 1e-4

// ClothGPUGap names the first feature of opts that NSGo Game's gpuxpbd.GPUSoftSim cannot simulate, or returns "" when SimulateCloth can run opts on the GPU. GPUSoftSim adds only a constant acceleration to gravity, collides only with at most 16 spheres and 8 planes, takes its particles once at creation and has no pressure, self contact or tearing (pkg/physics3d/gpuxpbd/gpuxpbd.go:21-23, 83-89 and 339), so kiln's per-triangle aerodynamic wind, mesh obstacles, air pressure, self collision, tears and a body's capsules and moving pins keep the CPU solver.
func ClothGPUGap(opts ClothSimOptions) string {
	w := opts.Wind
	switch {
	case w[0]*w[0]+w[1]*w[1]+w[2]*w[2] > 1e-24:
		return "aerodynamic wind"
	case opts.CollideScene != nil:
		return "mesh obstacle"
	case opts.Pressure != nil:
		return "air pressure"
	case opts.SelfCollision != nil:
		return "self collision"
	case opts.Tear != nil:
		return "tearing"
	case opts.Body != nil:
		return "animated body"
	}
	return ""
}

// clothGPU runs SimulateCloth's frames on NSGo Game's gpuxpbd.GPUSoftSim: kiln's distance constraints, tethers, inverse masses, pins, gravity, damping and floor, with each constraint's PBD stiffness turned into the XPBD compliance that removes the same share of its error in a substep.
type clothGPU struct {
	hw    *gpu.HardwareRenderer
	sim   *gpuxpbd.GPUSoftSim
	frame time.Duration
	free  []bool
	// floor is the height a particle resting on the floor ends a frame at, NaN without a floor.
	floor float64
}

// newClothGPU uploads the cloth's particles at pos and its constraints and tethers to hw, for frames of dtFrame seconds split into substeps; stiff is each constraint kind's stiffness in [0, 1], indexed by clothConstraintKind.
func newClothGPU(hw *gpu.HardwareRenderer, pos [][3]float64, invMass []float64, constraints []clothConstraint, tethers []clothTether, stiff [clothConstraintInternal + 1]float64, norm normalizedClothSimOptions, dtFrame float64) (*clothGPU, error) {
	dev := hw.Device()
	if !dev.SupportsCompute() {
		return nil, errors.New("clothsim: the hardware GPU has no compute shaders")
	}
	frame := time.Duration(math.Round(dtFrame * float64(time.Second)))
	// GPUSoftSim splits a frame as the CPU does; its substep is what the compliances and damping below are scaled by.
	h := frame.Seconds() / float64(norm.substeps)
	g := &clothGPU{hw: hw, frame: frame, free: make([]bool, len(pos)), floor: math.NaN()}

	sw := &physics3d.SoftWorld{
		Gravity:    physics3d.Vec3{Y: float32(norm.gravity)},
		Substeps:   norm.substeps,
		Iterations: clothSolverIterations,
	}
	// The CPU damps each substep's velocity by (1-damping)^(1/substeps); GPUSoftSim by 1/(1+Damping*h).
	substepDamp := math.Pow(1-norm.damping, 1/float64(norm.substeps))
	sw.Damping = float32((1/substepDamp - 1) / h)
	sw.Particles = make([]physics3d.Particle, len(pos))
	for i, p := range pos {
		v := physics3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		sw.Particles[i] = physics3d.Particle{Pos: v, PrevPos: v, InvMass: float32(invMass[i]), Pinned: invMass[i] == 0, Friction: clothSurfaceFriction}
		g.free[i] = invMass[i] > 0
	}
	for _, c := range constraints {
		k := min(max(stiff[c.kind], 0), 1)
		w := invMass[c.a] + invMass[c.b]
		if k == 0 || w == 0 {
			continue
		}
		// A PBD constraint of stiffness k removes the share k of its error over the CPU's iterations; an XPBD one removes w/(w+alpha/h^2) of it.
		sw.Distances = append(sw.Distances, physics3d.DistanceConstraint{A: c.a, B: c.b, RestLength: float32(c.restLength), Compliance: float32(w * (1 - k) / k * h * h)})
	}
	// Each tether pulls on its own pinned copy of its pin, appended after the cloth's particles where step never reads: GPUSoftSim's graph colouring keeps two constraints on one particle out of a batch even when that particle is pinned, so the hundreds of tethers on one pin of a fine sheet would each take a batch of their own (https://github.com/nsgo-dev/nsgo-game/issues/4994). The copy stays put because GPUSoftSim has no moving pins (ClothGPUGap keeps a body's on the CPU).
	for _, t := range tethers {
		sw.Distances = append(sw.Distances, physics3d.DistanceConstraint{A: t.p, B: len(sw.Particles), RestLength: float32(t.length), MaxOnly: true})
		sw.Particles = append(sw.Particles, physics3d.Particle{Pos: sw.Particles[t.pin].Pos, PrevPos: sw.Particles[t.pin].Pos, Pinned: true})
	}
	var planes []gpuxpbd.PlaneCollider
	if norm.hasFloorY {
		// GPUSoftSim keeps a particle at least max(Radius, 1e-4) above a plane, which kiln's zero radius leaves at 1e-4.
		contact := norm.floorY + norm.thickness
		planes = append(planes, gpuxpbd.PlaneCollider{Normal: physics3d.Vec3{Y: 1}, Offset: float32(contact - 1e-4), Friction: clothSurfaceFriction})
		g.floor = contact
	}
	sim, err := gpuxpbd.NewGPUSoftSim(nil, dev, sw, gpuxpbd.Options{Label: "kiln.cloth", PlaneColliders: planes})
	if err != nil {
		return nil, fmt.Errorf("clothsim GPU: %w", err)
	}
	if !sim.UsesGPU() {
		sim.Close()
		return nil, errors.New("clothsim GPU: gpuxpbd fell back to the CPU")
	}
	g.sim = sim
	return g, nil
}

// step advances one frame on the GPU, reads the particles back into pos and returns how many free ones ended it on the floor.
func (g *clothGPU) step(pos [][3]float64) (int, error) {
	dev := g.hw.Device()
	enc := dev.BeginEncoder()
	if err := g.sim.Step(enc, g.frame); err != nil {
		return 0, fmt.Errorf("clothsim GPU: %w", err)
	}
	dev.Submit(enc.Finish())
	size := uint64(len(pos) * gpuxpbd.VertexStride)
	var data []byte
	var readErr error
	dev.ReadBuffer(g.sim.VertexBuffer(), 0, size, func(d []byte, e error) {
		data, readErr = append([]byte(nil), d...), e
	})
	g.hw.WaitIdle()
	if err := g.hw.LastError(); err != nil {
		return 0, fmt.Errorf("clothsim GPU: %w", err)
	}
	if readErr != nil {
		return 0, fmt.Errorf("clothsim GPU: %w", readErr)
	}
	if uint64(len(data)) != size {
		return 0, fmt.Errorf("clothsim GPU: read back %d bytes, want %d", len(data), size)
	}
	hits := 0
	for i := range pos {
		o := i * gpuxpbd.VertexStride
		for c := range 3 {
			pos[i][c] = float64(math.Float32frombits(binary.LittleEndian.Uint32(data[o+4*c:])))
		}
		if g.free[i] && pos[i][1] <= g.floor+clothGPUContact {
			hits++
		}
	}
	return hits, nil
}

func (g *clothGPU) close() {
	if g != nil && g.sim != nil {
		g.sim.Close()
	}
}
