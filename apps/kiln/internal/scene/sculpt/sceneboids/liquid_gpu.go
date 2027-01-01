package sceneboids

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"

	"github.com/nsgo-dev/nsgo/gpu"
)

// The liquid runs on kiln's own compute shaders rather than NSGo Game's gpufluid.GPULiquidDomain, which seeds only spheres and boxes, rejects per-step inflows and has neither viscosity nor CFL substeps on the GPU (pkg/fluid3d/gpufluid/gpu_liquid.go), so it could not run the CPU solver's scenes.

const (
	// liquidGPUParamsSize is the size of liquidGPUWGSL's Params uniform.
	liquidGPUParamsSize = 112
	// liquidGPUScalars is the length of the solver's scalar buffer.
	liquidGPUScalars = 8
	// liquidGPUChunk is how many conjugate gradient iterations one submit runs before the CPU checks for convergence.
	liquidGPUChunk = 16
	// liquidGPUMaxIterations matches solveMICPCG's iteration cap.
	liquidGPUMaxIterations = 400
	// liquidGPUViscosityIterations matches diffuse's Jacobi iterations.
	liquidGPUViscosityIterations = 20
)

// liquidGPU holds a liquidSim's grids and particles on the hardware GPU for -device gpu.
type liquidGPU struct {
	hw     *gpu.HardwareRenderer
	dev    *gpu.Device
	layout *gpu.BindGroupLayout
	pipes  map[string]*gpu.ComputePipeline

	params, parts, faces, acc, cells, pcg, scal, phi, list, fix *gpu.Buffer
	group                                                       *gpu.BindGroup

	nf, nc, np, capacity, fixCap, npart int
	hasObs, nInflow                     int
}

var liquidGPUEntries = []string{
	"clear_acc", "p2g", "count", "cell_flags", "normalize", "diffuse_init", "diffuse_ab", "diffuse_ba", "diffuse_done", "boundaries",
	"pressure_init", "reduce_init", "matvec", "reduce_alpha", "update", "reduce_beta", "direction", "gradient",
	"extrap_init", "extrap_ab", "extrap_ba", "g2p", "advect", "gather", "scatter", "inflow_drive", "speed", "reduce_speed",
}

// newLiquidGPU uploads s's obstacle and inflow fields and its seeded particles to hw.
func newLiquidGPU(hw *gpu.HardwareRenderer, s *liquidSim) (*liquidGPU, error) {
	dev := hw.Device()
	if !dev.SupportsCompute() {
		return nil, errors.New("liquidsim: the hardware GPU has no compute shaders")
	}
	g := &liquidGPU{hw: hw, dev: dev, pipes: map[string]*gpu.ComputePipeline{}}
	ok := false
	defer func() {
		if !ok {
			g.close()
		}
	}()
	entries := []gpu.BindGroupLayoutEntry{{Binding: 0, Visibility: gpu.StageCompute, Type: gpu.BindingUniform}}
	for b := uint32(1); b <= 9; b++ {
		t := gpu.BindingStorage
		if b == 7 {
			t = gpu.BindingStorageRead
		}
		entries = append(entries, gpu.BindGroupLayoutEntry{Binding: b, Visibility: gpu.StageCompute, Type: t})
	}
	var err error
	if g.layout, err = dev.CreateBindGroupLayout(nil, entries); err != nil {
		return nil, err
	}
	mod, err := gpu.CompileWGSL(liquidGPUSource())
	if err != nil {
		return nil, fmt.Errorf("liquidsim GPU: %w", err)
	}
	for _, e := range liquidGPUEntries {
		p, err := dev.CreateComputePipeline(nil, gpu.ComputePipelineDesc{
			Label:   "kiln.liquid." + e,
			Compute: gpu.ShaderStage{Module: mod, EntryPoint: "lq_" + e},
			Layouts: []*gpu.BindGroupLayout{g.layout},
		})
		if err != nil {
			return nil, fmt.Errorf("liquidsim GPU %s: %w", e, err)
		}
		g.pipes[e] = p
	}

	nu, nv, nw := (s.nx+1)*s.ny*s.nz, s.nx*(s.ny+1)*s.nz, s.nx*s.ny*(s.nz+1)
	g.nf, g.nc = nu+nv+nw, s.nx*s.ny*s.nz
	var phi []float32
	if s.obstacle != nil {
		g.hasObs = 1
		phi = appendPhi(phi, s.obstacle.phi)
	}
	for _, f := range s.inflows {
		phi = appendPhi(phi, f.phi)
	}
	g.nInflow = len(s.inflows)
	if len(phi) == 0 {
		phi = []float32{0}
	}
	cellFlags := make([]uint32, g.nc+3*g.nf)
	for c, solid := range s.solid {
		if solid {
			cellFlags[c] = 1
		}
	}
	if g.params, err = g.buffer("params", nil, liquidGPUParamsSize, gpu.UsageUniform|gpu.UsageCopyDst); err != nil {
		return nil, err
	}
	if g.faces, err = g.buffer("faces", nil, uint64(4*5*g.nf), gpu.UsageStorage); err != nil {
		return nil, err
	}
	if g.acc, err = g.buffer("acc", nil, uint64(4*(2*g.nf+g.nc)), gpu.UsageStorage|gpu.UsageCopySrc); err != nil {
		return nil, err
	}
	if g.cells, err = g.buffer("cells", u32Slice(cellFlags), 0, gpu.UsageStorage); err != nil {
		return nil, err
	}
	if g.scal, err = g.buffer("scalars", nil, 4*liquidGPUScalars, gpu.UsageStorage|gpu.UsageCopySrc); err != nil {
		return nil, err
	}
	if g.phi, err = g.buffer("phi", f32Slice(phi), 0, gpu.UsageStorage); err != nil {
		return nil, err
	}
	if err := g.reserve(len(s.pos), 1); err != nil {
		return nil, err
	}
	g.upload(s, 0)
	ok = true
	return g, nil
}

func appendPhi(dst []float32, phi []float64) []float32 {
	for _, v := range phi {
		dst = append(dst, float32(min(max(v, -math.MaxFloat32), math.MaxFloat32)))
	}
	return dst
}

func (g *liquidGPU) buffer(label string, data []byte, size uint64, usage gpu.BufferUsage) (*gpu.Buffer, error) {
	desc := gpu.BufferDesc{Label: "kiln.liquid." + label, Usage: usage}
	if data != nil {
		desc.Data = data
	} else {
		desc.Size = size
	}
	b, err := g.dev.CreateBuffer(nil, desc)
	if err != nil {
		return nil, fmt.Errorf("liquidsim GPU %s: %w", label, err)
	}
	return b, nil
}

// reserve grows the particle buffers to hold n particles and the obstacle fix-up buffer to hold nfix, keeping the particles already there, and rebinds.
func (g *liquidGPU) reserve(n, nfix int) error {
	grow := n > g.capacity || g.parts == nil
	if grow {
		capacity := max(n, 2*g.capacity, 1024)
		capacity = min(capacity, MaxLiquidParticles)
		parts, err := g.buffer("particles", nil, uint64(48*capacity), gpu.UsageStorage|gpu.UsageCopySrc|gpu.UsageCopyDst)
		if err != nil {
			return err
		}
		if g.parts != nil && g.np > 0 {
			enc := g.dev.BeginEncoder()
			enc.CopyBufferToBuffer(g.parts, 0, parts, 0, uint64(48*g.np))
			g.dev.Submit(enc.Finish())
			// The old buffers close below, so the copy must finish first.
			g.hw.WaitIdle()
		}
		list, err := g.buffer("list", nil, uint64(4*(capacity+1)), gpu.UsageStorage|gpu.UsageCopySrc|gpu.UsageCopyDst)
		if err != nil {
			parts.Close()
			return err
		}
		g.npart = (max(g.nc, capacity) + 255) / 256
		pcg, err := g.buffer("pcg", nil, uint64(4*(6*g.nc+3*g.npart)), gpu.UsageStorage)
		if err != nil {
			parts.Close()
			list.Close()
			return err
		}
		for _, b := range []*gpu.Buffer{g.parts, g.list, g.pcg} {
			if b != nil {
				b.Close()
			}
		}
		g.parts, g.list, g.pcg, g.capacity = parts, list, pcg, capacity
	}
	if nfix > g.fixCap || g.fix == nil {
		fixCap := max(nfix, 2*g.fixCap, 256)
		fix, err := g.buffer("fix", nil, uint64(48*fixCap), gpu.UsageStorage|gpu.UsageCopySrc|gpu.UsageCopyDst)
		if err != nil {
			return err
		}
		if g.fix != nil {
			g.fix.Close()
		}
		g.fix, g.fixCap = fix, fixCap
		grow = true
	}
	if !grow {
		return nil
	}
	if g.group != nil {
		g.group.Close()
	}
	var err error
	g.group, err = g.dev.CreateBindGroup(nil, g.layout, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: g.params}, {Binding: 1, Buffer: g.parts}, {Binding: 2, Buffer: g.faces}, {Binding: 3, Buffer: g.acc}, {Binding: 4, Buffer: g.cells},
		{Binding: 5, Buffer: g.pcg}, {Binding: 6, Buffer: g.scal}, {Binding: 7, Buffer: g.phi}, {Binding: 8, Buffer: g.list}, {Binding: 9, Buffer: g.fix},
	})
	if err != nil {
		return fmt.Errorf("liquidsim GPU: bind group: %w", err)
	}
	return nil
}

// upload writes s's particles from index from on and makes them the GPU's particle count.
func (g *liquidGPU) upload(s *liquidSim, from int) {
	if len(s.pos) > from {
		raw := make([]byte, 48*(len(s.pos)-from))
		for i := from; i < len(s.pos); i++ {
			o := 48 * (i - from)
			for c := range 3 {
				putF32(raw[o+4*c:], s.pos[i][c])
				putF32(raw[o+16+4*c:], s.vel[i][c])
				putF32(raw[o+32+4*c:], s.pos[i][c])
			}
		}
		g.dev.WriteBuffer(g.parts, uint64(48*from), raw)
	}
	g.np = len(s.pos)
}

func putF32(b []byte, v float64) {
	binary.LittleEndian.PutUint32(b, math.Float32bits(float32(v)))
}

func getF32(b []byte) float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
}

func f32Slice(v []float32) []byte {
	out := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(out[4*i:], math.Float32bits(x))
	}
	return out
}

func u32Slice(v []uint32) []byte {
	out := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(out[4*i:], x)
	}
	return out
}

func (g *liquidGPU) close() {
	if g == nil {
		return
	}
	if g.group != nil {
		g.group.Close()
	}
	for _, b := range []*gpu.Buffer{g.params, g.parts, g.faces, g.acc, g.cells, g.pcg, g.scal, g.phi, g.list, g.fix} {
		if b != nil {
			b.Close()
		}
	}
	for _, p := range g.pipes {
		p.Close()
	}
	if g.layout != nil {
		g.layout.Close()
	}
}

// writeParams uploads the uniform for a substep of dt; nfix is the obstacle fix-up count for gather and scatter.
func (g *liquidGPU) writeParams(s *liquidSim, dt float64, nfix int) {
	b := make([]byte, liquidGPUParamsSize)
	u := func(o, v int) { binary.LittleEndian.PutUint32(b[o:], uint32(v)) }
	for c := range 3 {
		putF32(b[4*c:], s.lo[c])
		putF32(b[64+4*c:], s.opts.Gravity[c]*dt)
		putF32(b[96+4*c:], s.opts.Velocity[c])
	}
	putF32(b[12:], s.h)
	u(16, s.nx)
	u(20, s.ny)
	u(24, s.nz)
	u(28, g.np)
	u(32, (s.nx+1)*s.ny*s.nz)
	u(36, s.nx*(s.ny+1)*s.nz)
	u(40, s.nx*s.ny*(s.nz+1))
	u(44, g.nf)
	u(48, g.nc)
	u(52, g.npart)
	u(56, g.nInflow)
	u(60, g.hasObs)
	putF32(b[76:], dt)
	putF32(b[80:], s.opts.Viscosity*dt/(s.h*s.h))
	putF32(b[84:], liquidFLIPRatio)
	putF32(b[88:], s.densityCorrection(dt))
	putF32(b[92:], 1e-3*s.h)
	u(108, nfix)
	g.dev.WriteBuffer(g.params, 0, b)
}

// pass records dispatches of the named entry points over n invocations each, in order.
type liquidPass struct {
	g    *liquidGPU
	pass *gpu.ComputePass
	err  error
}

func (g *liquidGPU) begin() (*gpu.Encoder, *liquidPass) {
	enc := g.dev.BeginEncoder()
	return enc, &liquidPass{g: g, pass: enc.BeginComputePass()}
}

func (p *liquidPass) run(entry string, n, wg int) {
	if p.err != nil || n <= 0 {
		return
	}
	groups := (n + wg - 1) / wg
	gx := min(groups, 1024)
	gy := (groups + gx - 1) / gx
	p.pass.SetPipeline(p.g.pipes[entry])
	p.pass.SetBindGroup(0, p.g.group)
	p.err = p.pass.Dispatch(uint32(gx), uint32(gy), 1)
}

func (g *liquidGPU) submit(enc *gpu.Encoder, p *liquidPass) error {
	p.pass.End()
	if p.err != nil {
		return p.err
	}
	g.dev.Submit(enc.Finish())
	return nil
}

func (g *liquidGPU) read(buf *gpu.Buffer, off, size uint64) ([]byte, error) {
	var data []byte
	var readErr error
	g.dev.ReadBuffer(buf, off, size, func(d []byte, e error) {
		data, readErr = append([]byte(nil), d...), e
	})
	g.hw.WaitIdle()
	if err := g.hw.LastError(); err != nil {
		return nil, err
	}
	if readErr != nil {
		return nil, readErr
	}
	if uint64(len(data)) != size {
		return nil, fmt.Errorf("liquidsim GPU: read back %d bytes, want %d", len(data), size)
	}
	return data, nil
}

// speed is the largest particle speed, as advanceFrame's CFL limit takes it.
func (g *liquidGPU) speed(s *liquidSim) (float64, error) {
	if g.np == 0 {
		return 0, nil
	}
	g.writeParams(s, 0, 0)
	enc, p := g.begin()
	p.run("speed", g.np, 256)
	p.run("reduce_speed", 256, 256)
	if err := g.submit(enc, p); err != nil {
		return 0, err
	}
	b, err := g.read(g.scal, 4*6, 4)
	if err != nil {
		return 0, err
	}
	return getF32(b), nil
}

// emitInflows refills the inflows as liquidSim.emitInflows does: the CPU seeds new particles from the GPU's per-cell counts, and the GPU drives the particles inside an inflow.
func (g *liquidGPU) emitInflows(s *liquidSim) error {
	if len(s.inflows) == 0 {
		return nil
	}
	g.writeParams(s, 0, 0)
	enc, p := g.begin()
	p.run("clear_acc", 2*g.nf+g.nc, 64)
	p.run("count", g.np, 64)
	if err := g.submit(enc, p); err != nil {
		return err
	}
	b, err := g.read(g.acc, uint64(4*2*g.nf), uint64(4*g.nc))
	if err != nil {
		return err
	}
	for c := range s.count {
		s.count[c] = int32(binary.LittleEndian.Uint32(b[4*c:]))
	}
	from := len(s.pos)
	for fi := range s.inflows {
		if err := s.fillInflow(fi); err != nil {
			return err
		}
	}
	if err := g.reserve(len(s.pos), 0); err != nil {
		return err
	}
	g.upload(s, from)
	g.writeParams(s, 0, 0)
	enc, p = g.begin()
	p.run("inflow_drive", g.np, 64)
	return g.submit(enc, p)
}

// step runs liquidSim.Step for dt on the GPU.
func (g *liquidGPU) step(s *liquidSim, dt float64) error {
	g.writeParams(s, dt, 0)
	enc, p := g.begin()
	p.run("clear_acc", 2*g.nf+g.nc, 64)
	p.run("p2g", g.np, 64)
	p.run("cell_flags", g.nc, 64)
	p.run("normalize", g.nf, 64)
	if s.opts.Viscosity > 0 {
		p.run("diffuse_init", g.nf, 64)
		for it := range liquidGPUViscosityIterations {
			if it%2 == 0 {
				p.run("diffuse_ab", g.nf, 64)
			} else {
				p.run("diffuse_ba", g.nf, 64)
			}
		}
		p.run("diffuse_done", g.nf, 64)
	}
	p.run("boundaries", g.nf, 64)
	p.run("pressure_init", g.nc, 256)
	p.run("reduce_init", 256, 256)
	if err := g.submit(enc, p); err != nil {
		return err
	}
	for it := 0; it < liquidGPUMaxIterations; it += liquidGPUChunk {
		enc, p := g.begin()
		for range min(liquidGPUChunk, liquidGPUMaxIterations-it) {
			p.run("matvec", g.nc, 256)
			p.run("reduce_alpha", 256, 256)
			p.run("update", g.nc, 256)
			p.run("reduce_beta", 256, 256)
			p.run("direction", g.nc, 64)
		}
		if err := g.submit(enc, p); err != nil {
			return err
		}
		b, err := g.read(g.scal, 4*5, 4)
		if err != nil {
			return err
		}
		if getF32(b) != 0 {
			break
		}
	}
	g.dev.WriteBuffer(g.list, 0, make([]byte, 4))
	enc, p = g.begin()
	p.run("gradient", g.nf, 64)
	p.run("extrap_init", g.nf, 64)
	p.run("extrap_ab", g.nf, 64)
	p.run("extrap_ba", g.nf, 64)
	p.run("extrap_ab", g.nf, 64)
	p.run("boundaries", g.nf, 64)
	p.run("g2p", g.np, 64)
	p.run("advect", g.np, 64)
	if err := g.submit(enc, p); err != nil {
		return err
	}
	if g.hasObs == 0 {
		return nil
	}
	return g.pushOut(s, dt)
}

// pushOut hands the particles the GPU found within a cell of the obstacle to liquidSim.pushOut's exact mesh queries.
func (g *liquidGPU) pushOut(s *liquidSim, dt float64) error {
	b, err := g.read(g.list, 0, 4)
	if err != nil {
		return err
	}
	n := int(binary.LittleEndian.Uint32(b))
	if n == 0 {
		return nil
	}
	if err := g.reserve(g.np, n); err != nil {
		return err
	}
	g.writeParams(s, dt, n)
	enc, p := g.begin()
	p.run("gather", n, 64)
	if err := g.submit(enc, p); err != nil {
		return err
	}
	raw, err := g.read(g.fix, 0, uint64(48*n))
	if err != nil {
		return err
	}
	parallelLiquid(n, func(k int) {
		o := 48 * k
		var pos, vel, old [3]float64
		for c := range 3 {
			pos[c] = getF32(raw[o+4*c:])
			vel[c] = getF32(raw[o+16+4*c:])
			old[c] = getF32(raw[o+32+4*c:])
		}
		s.pushOut(old, &pos, &vel, dt)
		for c := range 3 {
			putF32(raw[o+4*c:], pos[c])
			putF32(raw[o+16+4*c:], vel[c])
		}
	})
	g.dev.WriteBuffer(g.fix, 0, raw)
	enc, p = g.begin()
	p.run("scatter", n, 64)
	return g.submit(enc, p)
}

// download copies the GPU's particles back into s for meshing and the report.
func (g *liquidGPU) download(s *liquidSim) error {
	s.pos, s.vel = s.pos[:0], s.vel[:0]
	if g.np == 0 {
		return nil
	}
	raw, err := g.read(g.parts, 0, uint64(48*g.np))
	if err != nil {
		return err
	}
	for i := range g.np {
		o := 48 * i
		var p, v [3]float64
		for c := range 3 {
			p[c] = getF32(raw[o+4*c:])
			v[c] = getF32(raw[o+16+4*c:])
		}
		s.pos = append(s.pos, p)
		s.vel = append(s.vel, v)
	}
	return nil
}

// parallelLiquid runs fn over [0, n) on every core; each index must touch only its own data.
func parallelLiquid(n int, fn func(i int)) {
	workers := min(runtime.GOMAXPROCS(0), (n+63)/64)
	if workers <= 1 {
		for i := range n {
			fn(i)
		}
		return
	}
	var wg sync.WaitGroup
	chunk := (n + workers - 1) / workers
	for w := range workers {
		lo, hi := w*chunk, min((w+1)*chunk, n)
		wg.Go(func() {
			for i := lo; i < hi; i++ {
				fn(i)
			}
		})
	}
	wg.Wait()
}
