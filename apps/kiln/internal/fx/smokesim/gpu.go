package smokesim

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/fluid3d/gpufluid"
	"github.com/nsgo-dev/nsgo/gpu"
)

// SmokeGPUGap names the first feature of o that Bake cannot run on NSGo Game's gpufluid.GPUDomain, or returns "" when it can. Kiln emits into the GPU's density and heat by reading the grids back and writing them again (GPUDomain.ReadGrids and WriteGrid), but those reach velocity only at cell centres, averaging the solver's staggered faces (pkg/fluid3d/gpufluid/gpu_domain_grids.go:19 and 192), so whatever kiln does with the face velocities itself keeps the CPU: its own solver moves them, a fire carries its fuel along them, motion vectors sample them, and an emitter's velocity and turbulence blend the faces around it. (https://github.com/nsgo-dev/nsgo-game/issues/5038)
func SmokeGPUGap(o BakeOptions) string {
	switch {
	case o.Sim.Solver != SolverNSGo:
		return "sharp gas solver (-solver nsgo runs there)"
	case o.Sim.Flow != FlowSmoke:
		return "fire"
	case o.Render.Motion:
		return "motion vectors"
	}
	for _, e := range o.Sim.Emitters {
		switch {
		case e.Velocity != [3]float64{}:
			return "emitter velocity"
		case o.Sim.Turbulence > 0:
			return "emitter turbulence"
		}
	}
	return ""
}

// smokeGPU steps a Sim's gas on NSGo Game's gpufluid.GPUDomain, which advects, adds buoyancy and vorticity confinement, projects pressure and dissipates on the CPU's grid with the CPU's passes. The Sim's own fluid3d.Domain stays on the CPU as a mirror that the emitters write into and the renderer reads: the GPU grids are read back into it before a step that emits and before a frame renders, and its density and heat are written to the GPU after emitting. Kiln emits itself rather than through GPUDomain's SourceMask sources because they add a seeded velocity jitter wherever Vorticity is set (pkg/fluid3d/domain.go:685), which the CPU path, emitting without sources, never adds. (https://github.com/nsgo-dev/nsgo-game/issues/5038)
type smokeGPU struct {
	hw  *gpu.HardwareRenderer
	dom *gpufluid.GPUDomain
	// stale is set once the GPU has stepped past the mirror.
	stale bool
}

// newSmokeGPU allocates s's domain on hw, at rest as s is.
func newSmokeGPU(hw *gpu.HardwareRenderer, s *Sim) (*smokeGPU, error) {
	dom, err := gpufluid.NewGPUDomain(nil, hw.Device(), s.D.Config(), gpufluid.GPUDomainOptions{Label: "kiln.smoke"})
	if err != nil {
		return nil, fmt.Errorf("smokesim GPU: %w", err)
	}
	if !dom.UsesGPU() {
		dom.Close()
		return nil, errors.New("smokesim GPU: the hardware GPU has no compute shaders or 3D textures, so gpufluid fell back to the CPU")
	}
	return &smokeGPU{hw: hw, dom: dom}, nil
}

// step advances s one step as Sim.Step does for smoke: the emitters set the mirror's density and heat, which go to the GPU, and GPUDomain steps the gas.
func (g *smokeGPU) step(s *Sim) error {
	dev := g.hw.Device()
	enc := dev.BeginEncoder()
	if s.emitting() {
		if err := g.sync(s); err != nil {
			return err
		}
		s.emit(s.o.DT)
		for _, w := range []struct {
			field gpufluid.GridField
			data  []float32
		}{{gpufluid.GridDensity, s.D.Density()}, {gpufluid.GridTemperature, s.D.Temperature()}} {
			if err := g.dom.WriteGrid(enc, w.field, w.data); err != nil {
				return fmt.Errorf("smokesim GPU: %w", err)
			}
		}
	}
	if err := g.dom.Step(enc); err != nil {
		return fmt.Errorf("smokesim GPU: %w", err)
	}
	dev.Submit(enc.Finish())
	g.stale = true
	s.Time += s.o.DT
	s.Steps++
	return nil
}

// sync reads the GPU's grids back into s's mirror once the GPU has stepped past it, keeping the cell-centred velocities for Volume.
func (g *smokeGPU) sync(s *Sim) error {
	if !g.stale {
		return nil
	}
	var grids gpufluid.Grids
	var readErr error
	g.dom.ReadGrids(func(gr gpufluid.Grids, err error) { grids, readErr = gr, err })
	g.hw.WaitIdle()
	if err := g.hw.LastError(); err != nil {
		return fmt.Errorf("smokesim GPU: %w", err)
	}
	if readErr != nil {
		return fmt.Errorf("smokesim GPU: %w", readErr)
	}
	if n := s.NX * s.NY * s.NZ; len(grids.Density) != n {
		return fmt.Errorf("smokesim GPU: read back %d cells, want %d", len(grids.Density), n)
	}
	copy(s.D.Density(), grids.Density)
	copy(s.D.Temperature(), grids.Temperature)
	s.cellVel = [3][]float32{grids.VelX, grids.VelY, grids.VelZ}
	g.stale = false
	return nil
}

func (g *smokeGPU) close() {
	if g != nil && g.dom != nil {
		g.dom.Close()
	}
}
