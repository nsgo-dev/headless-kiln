package sceneboids

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"path"
	"runtime"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// Liquid bake limits and defaults, named after Blender's Mantaflow liquid domain settings.
const (
	DefaultLiquidResolution     = 32
	MinLiquidResolution         = 8
	MaxLiquidResolution         = 128
	DefaultLiquidFrames         = 48
	MaxLiquidFrames             = 1000
	DefaultLiquidFPS            = 24
	MaxLiquidFPS                = 240
	DefaultLiquidParticleRadius = 0.6
	DefaultLiquidMeshScale      = 2
	MaxLiquidMeshScale          = 4
	DefaultLiquidMeshSmoothing  = 1
	MaxLiquidMeshSmoothing      = 8
	MaxLiquidParticles          = 4 << 20
	// liquidMaxSubsteps bounds the CFL-adaptive substeps of one frame, as Blender's Maximum timesteps does.
	liquidMaxSubsteps = 32
	// liquidFLIPRatio blends FLIP's grid velocity change into each particle's own velocity over the PIC grid velocity (Blender's FLIP Ratio, 0.97 there).
	liquidFLIPRatio = 0.95
	// liquidParticlesPerCell is the 2x2x2 seeding density of a liquid cell, the rest density the pressure solve pushes overfull cells back towards.
	liquidParticlesPerCell = 8
	// liquidDensityCorrection is the fraction of a cell's particle density error against the rest density the pressure solve removes per step.
	liquidDensityCorrection = 0.5
)

// LiquidSimOptions configures BakeLiquid. Node globs match the names of a scene's top drawing nodes (path.Match syntax).
type LiquidSimOptions struct {
	// Domain matches the one node whose world bounds are the simulation box; Liquid matches nodes whose volume is liquid at frame 0 (Blender's Geometry flow); Inflow matches nodes that keep emitting liquid (Inflow flow); Obstacle matches the static colliders among the remaining nodes.
	Domain, Liquid, Inflow, Obstacle string
	// Roles, when set, stands for the globs and gives each node's role by its name: domain, liquid, inflow or obstacle; nodes it leaves out are ignored.
	Roles map[string]string
	// Resolution is the cell count along the domain's longest side.
	Resolution int
	// Frames is the number of baked frames, frame 0 the initial state, at FPS frames per second.
	Frames, FPS int
	Gravity     [3]float64
	// Viscosity is the kinematic viscosity in m^2/s.
	Viscosity float64
	// ParticleRadius is the surface radius of each particle in cells.
	ParticleRadius float64
	// MeshScale is the surface grid's upres factor over the simulation grid; MeshSmoothing the number of smoothing passes over the surface field.
	MeshScale, MeshSmoothing int
	Seed                     int64
	// Velocity is the initial velocity of liquid and inflow volumes in m/s.
	Velocity [3]float64
	// InflowFrames stops the inflows after that many frames; 0 keeps them on.
	InflowFrames int
	// Name prefixes the output nodes (default "liquid").
	Name string
	// KeepParticles records every frame's particles in LiquidSimResult.Particles.
	KeepParticles bool
	// Hardware, when set, runs the solver's substeps in compute shaders on that GPU in float32, within the CPU solver's tolerances but not bit for bit; nil keeps the float64 CPU solver, bit-exact per GOARCH. Seeding, inflow seeding, exact obstacle push-out and meshing stay on the CPU either way.
	Hardware *gpu.HardwareRenderer
}

// LiquidFrameStats describes one baked frame.
type LiquidFrameStats struct {
	Frame     int     `json:"frame"`
	Particles int     `json:"particles"`
	Substeps  int     `json:"substeps"`
	Vertices  int     `json:"vertices"`
	Triangles int     `json:"triangles"`
	Volume    float64 `json:"volume"`
}

// LiquidSimStats summarises a liquid bake.
type LiquidSimStats struct {
	Domain    string             `json:"domain"`
	Liquids   []string           `json:"liquids"`
	Inflows   []string           `json:"inflows"`
	Obstacles []string           `json:"obstacles"`
	Grid      [3]int             `json:"grid"`
	CellSize  float64            `json:"cellSize"`
	MeshGrid  [3]int             `json:"meshGrid"`
	Frames    int                `json:"frames"`
	FPS       int                `json:"fps"`
	Particles int                `json:"particles"`
	Triangles int                `json:"triangles"`
	PerFrame  []LiquidFrameStats `json:"perFrame"`
}

// LiquidParticle is one FLIP particle in world space.
type LiquidParticle struct {
	Pos, Vel [3]float32
}

// LiquidSimResult is the flipbook GLB, one node per frame shown in turn by a STEP scale clip, with its statistics.
type LiquidSimResult struct {
	GLB   []byte
	Stats LiquidSimStats
	// Particles holds each frame's particles when LiquidSimOptions.KeepParticles is set.
	Particles [][]LiquidParticle
}

// meshField is a signed distance field of closed meshes sampled on the simulation grid's corners, with the meshes kept for exact queries where the coarse field rounds off their edges.
type meshField struct {
	phi   []float64
	parts []meshFieldPart
}

type meshFieldPart struct {
	bvh    *scenecore7.SurfaceBVH
	wind   *scenemesh.WindingBVH
	lo, hi [3]float64
}

type liquidSim struct {
	nx, ny, nz int
	h          float64
	lo         [3]float64
	solid      []bool
	obstacle   *meshField
	liquids    []*meshField
	inflows    []*meshField
	inflowCell [][]int32

	u, v, w          []float64
	uOld, vOld, wOld []float64
	uw, vw, ww       []float64
	fluid            []bool
	count            []int32

	pos, vel [][3]float64
	rng      *rand.Rand
	opts     LiquidSimOptions
	// gpu holds the grids and particles on the hardware GPU when LiquidSimOptions.Hardware is set; pos and vel then hold the particles of the last download.
	gpu *liquidGPU
}

// BakeLiquid simulates sc as a Blender Mantaflow liquid domain with a FLIP solver and bakes the liquid surface of every frame, extracted from a particle level set, into a flipbook GLB.
// The solver lives here although NSGo Game's fluid3d now has a FLIP liquid domain (https://github.com/nsgo-dev/nsgo-game/issues/4032): fluid3d.LiquidSource fills and emits only spheres and boxes, while Liquid and Inflow nodes are arbitrary closed meshes, and fluid3d.NewLiquidDomain rejects an obstacle thinner than a cell, which BakeLiquid resolves with exact mesh queries.
func BakeLiquid(sc *sceneclothedit1.Scene, opts LiquidSimOptions) (*LiquidSimResult, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("liquidsim needs a built scene")
	}
	if err := validateLiquidOptions(&opts); err != nil {
		return nil, err
	}
	nodes := rigidNodes(sc.Built)
	var domain *rigidNode
	var liquids, inflows, obstacles []*rigidNode
	stats := LiquidSimStats{Liquids: []string{}, Inflows: []string{}, Obstacles: []string{}, Frames: opts.Frames, FPS: opts.FPS}
	for _, rn := range nodes {
		role := opts.Roles[rn.name]
		if opts.Roles == nil {
			role = liquidRole(opts, rn.name)
		}
		switch role {
		case "domain":
			if domain != nil {
				return nil, fmt.Errorf("liquidsim: -domain %q matches both %q and %q", opts.Domain, domain.name, rn.name)
			}
			domain = rn
		case "liquid":
			liquids = append(liquids, rn)
			stats.Liquids = append(stats.Liquids, rn.name)
		case "inflow":
			inflows = append(inflows, rn)
			stats.Inflows = append(stats.Inflows, rn.name)
		case "obstacle":
			obstacles = append(obstacles, rn)
			stats.Obstacles = append(stats.Obstacles, rn.name)
		}
	}
	if domain == nil && opts.Roles != nil {
		return nil, errors.New("liquidsim: no node is the domain")
	}
	if domain == nil {
		return nil, fmt.Errorf("liquidsim: no node matches -domain %q", opts.Domain)
	}
	if len(liquids)+len(inflows) == 0 && opts.Roles != nil {
		return nil, errors.New("liquidsim: no node is a liquid or inflow")
	}
	if len(liquids)+len(inflows) == 0 {
		return nil, fmt.Errorf("liquidsim: no node matches -liquid %q or -inflow %q", opts.Liquid, opts.Inflow)
	}
	stats.Domain = domain.name

	s, err := newLiquidSim(domain, opts)
	if err != nil {
		return nil, err
	}
	stats.Grid = [3]int{s.nx, s.ny, s.nz}
	stats.CellSize = s.h
	if len(obstacles) > 0 {
		s.obstacle = s.meshField(obstacles)
		for k := range s.nz {
			for j := range s.ny {
				for i := range s.nx {
					if s.obstacle.sampleCell(s, i, j, k) < 0 {
						s.solid[s.Cell(i, j, k)] = true
					}
				}
			}
		}
	}
	for _, rn := range liquids {
		s.liquids = append(s.liquids, s.meshField([]*rigidNode{rn}))
	}
	for _, rn := range inflows {
		f := s.meshField([]*rigidNode{rn})
		s.inflows = append(s.inflows, f)
		var cells []int32
		for k := range s.nz {
			for j := range s.ny {
				for i := range s.nx {
					c := s.Cell(i, j, k)
					if !s.solid[c] && f.sampleCell(s, i, j, k) < 0.5*s.h {
						cells = append(cells, int32(c))
					}
				}
			}
		}
		s.inflowCell = append(s.inflowCell, cells)
	}
	for _, f := range s.liquids {
		if err := s.seedVolume(f); err != nil {
			return nil, err
		}
	}
	if opts.Hardware != nil {
		if s.gpu, err = newLiquidGPU(opts.Hardware, s); err != nil {
			return nil, err
		}
		defer s.gpu.close()
	}

	res := &LiquidSimResult{}
	name := opts.Name
	meshes := make([]render3d.Mesh, opts.Frames)
	frameDt := 1 / float64(opts.FPS)
	for f := range opts.Frames {
		fs := LiquidFrameStats{Frame: f}
		if f > 0 {
			inflowOn := opts.InflowFrames == 0 || f <= opts.InflowFrames
			n, err := s.advanceFrame(frameDt, inflowOn)
			if err != nil {
				return nil, err
			}
			fs.Substeps = n
		} else if s.gpu != nil {
			if err := s.gpu.emitInflows(s); err != nil {
				return nil, err
			}
		} else {
			if err := s.emitInflows(); err != nil {
				return nil, err
			}
		}
		if s.gpu != nil {
			if err := s.gpu.download(s); err != nil {
				return nil, err
			}
		}
		fs.Particles = len(s.pos)
		m, grid, err := s.Surface()
		if err != nil {
			return nil, fmt.Errorf("liquidsim: frame %d surface: %w", f, err)
		}
		stats.MeshGrid = grid
		meshes[f] = m
		fs.Vertices = len(m.Positions)
		fs.Triangles = len(m.Indices) / 3
		fs.Volume = meshVolume(m)
		stats.Triangles += fs.Triangles
		stats.PerFrame = append(stats.PerFrame, fs)
		if opts.KeepParticles {
			ps := make([]LiquidParticle, len(s.pos))
			for i := range s.pos {
				for c := range 3 {
					ps[i].Pos[c] = float32(s.pos[i][c])
					ps[i].Vel[c] = float32(s.vel[i][c])
				}
			}
			res.Particles = append(res.Particles, ps)
		}
	}
	stats.Particles = len(s.pos)

	glb, err := liquidFlipbookGLB(name, meshes, opts.FPS)
	if err != nil {
		return nil, err
	}
	res.GLB = glb
	res.Stats = stats
	return res, nil
}

func validateLiquidOptions(o *LiquidSimOptions) error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	for _, g := range []struct{ flag, v string }{{"-domain", o.Domain}, {"-liquid", o.Liquid}, {"-inflow", o.Inflow}, {"-obstacle", o.Obstacle}} {
		if g.v == "" {
			continue
		}
		if _, err := path.Match(g.v, ""); err != nil {
			return fmt.Errorf("liquidsim: %s %q: %w", g.flag, g.v, err)
		}
	}
	if o.Resolution == 0 {
		o.Resolution = DefaultLiquidResolution
	}
	if o.Name == "" {
		o.Name = "liquid"
	}
	for _, c := range append(o.Gravity[:], o.Velocity[:]...) {
		if !finite(c) {
			return errors.New("liquidsim: gravity and velocity must be finite")
		}
	}
	switch {
	case o.Domain == "" && o.Roles == nil:
		return errors.New("liquidsim: empty -domain glob")
	case o.Resolution < MinLiquidResolution || o.Resolution > MaxLiquidResolution:
		return fmt.Errorf("liquidsim: resolution must be %d to %d, got %d", MinLiquidResolution, MaxLiquidResolution, o.Resolution)
	case o.Frames < 1 || o.Frames > MaxLiquidFrames:
		return fmt.Errorf("liquidsim: frames must be 1 to %d, got %d", MaxLiquidFrames, o.Frames)
	case o.FPS < 1 || o.FPS > MaxLiquidFPS:
		return fmt.Errorf("liquidsim: fps must be 1 to %d, got %d", MaxLiquidFPS, o.FPS)
	case !finite(o.Viscosity) || o.Viscosity < 0:
		return fmt.Errorf("liquidsim: viscosity must be >= 0, got %v", o.Viscosity)
	case !finite(o.ParticleRadius) || o.ParticleRadius < 0.25 || o.ParticleRadius > 4:
		return fmt.Errorf("liquidsim: particle radius must be 0.25 to 4 cells, got %v", o.ParticleRadius)
	case o.MeshScale < 1 || o.MeshScale > MaxLiquidMeshScale:
		return fmt.Errorf("liquidsim: mesh scale must be 1 to %d, got %d", MaxLiquidMeshScale, o.MeshScale)
	case o.MeshSmoothing < 0 || o.MeshSmoothing > MaxLiquidMeshSmoothing:
		return fmt.Errorf("liquidsim: mesh smoothing must be 0 to %d, got %d", MaxLiquidMeshSmoothing, o.MeshSmoothing)
	case o.InflowFrames < 0:
		return fmt.Errorf("liquidsim: inflow frames must be >= 0, got %d", o.InflowFrames)
	}
	return nil
}

// liquidRole returns the role of the node named name by the first of opts' globs that matches it, empty for none.
func liquidRole(opts LiquidSimOptions, name string) string {
	switch {
	case liquidMatch(opts.Domain, name):
		return "domain"
	case liquidMatch(opts.Liquid, name):
		return "liquid"
	case liquidMatch(opts.Inflow, name):
		return "inflow"
	case liquidMatch(opts.Obstacle, name):
		return "obstacle"
	}
	return ""
}

func liquidMatch(glob, name string) bool {
	if glob == "" {
		return false
	}
	ok, _ := path.Match(glob, name)
	return ok
}

func newLiquidSim(domain *rigidNode, opts LiquidSimOptions) (*liquidSim, error) {
	if len(domain.verts) == 0 {
		return nil, fmt.Errorf("liquidsim: domain %q has no vertices", domain.name)
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range domain.verts {
		for c := range 3 {
			lo[c] = min(lo[c], p[c])
			hi[c] = max(hi[c], p[c])
		}
	}
	side := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	if !(side > 0) {
		return nil, fmt.Errorf("liquidsim: domain %q has no extent", domain.name)
	}
	h := side / float64(opts.Resolution)
	var n [3]int
	for c := range 3 {
		n[c] = max(2, int(math.Round((hi[c]-lo[c])/h)))
		// Centre the whole-cell grid on the domain box.
		lo[c] = (lo[c]+hi[c])/2 - float64(n[c])*h/2
	}
	s := &liquidSim{nx: n[0], ny: n[1], nz: n[2], h: h, lo: lo, opts: opts}
	cells := s.nx * s.ny * s.nz
	s.solid = make([]bool, cells)
	s.fluid = make([]bool, cells)
	s.count = make([]int32, cells)
	nu, nv, nw := (s.nx+1)*s.ny*s.nz, s.nx*(s.ny+1)*s.nz, s.nx*s.ny*(s.nz+1)
	s.u, s.uOld, s.uw = make([]float64, nu), make([]float64, nu), make([]float64, nu)
	s.v, s.vOld, s.vw = make([]float64, nv), make([]float64, nv), make([]float64, nv)
	s.w, s.wOld, s.ww = make([]float64, nw), make([]float64, nw), make([]float64, nw)
	s.rng = rand.New(rand.NewPCG(uint64(opts.Seed), 0x6c697175696473)) //nolint:gosec // deterministic simulation jitter
	return s, nil
}

func (s *liquidSim) Cell(i, j, k int) int { return i + s.nx*(j+s.ny*k) }

func (s *liquidSim) uIdx(i, j, k int) int { return i + (s.nx+1)*(j+s.ny*k) }

func (s *liquidSim) vIdx(i, j, k int) int { return i + s.nx*(j+(s.ny+1)*k) }

func (s *liquidSim) wIdx(i, j, k int) int { return i + s.nx*(j+s.ny*k) }

func (s *liquidSim) Node(i, j, k int) int { return i + (s.nx+1)*(j+(s.ny+1)*k) }

// meshField samples the signed distance of the union of nodes' closed meshes on the grid corners, the sign from the generalized winding number so slightly open meshes still have an inside. Corners far outside a mesh's bounds take the distance to its bounds, a lower bound that only push-out near zero needs.
func (s *liquidSim) meshField(nodes []*rigidNode) *meshField {
	f := &meshField{phi: make([]float64, (s.nx+1)*(s.ny+1)*(s.nz+1))}
	for i := range f.phi {
		f.phi[i] = math.Inf(1)
	}
	for _, rn := range nodes {
		tris := make([][3][3]float64, 0, len(rn.tris))
		blo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		bhi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, t := range rn.tris {
			tri := [3][3]float64{rn.verts[t[0]], rn.verts[t[1]], rn.verts[t[2]]}
			tris = append(tris, tri)
			for _, p := range tri {
				for c := range 3 {
					blo[c] = min(blo[c], p[c])
					bhi[c] = max(bhi[c], p[c])
				}
			}
		}
		if len(tris) == 0 {
			continue
		}
		bvh := scenecore8.NewSurfaceBVH(tris)
		wind := scenemesh.NewWindingBVH(bvh)
		f.parts = append(f.parts, meshFieldPart{bvh: bvh, wind: wind, lo: blo, hi: bhi})
		band := 2 * s.h
		for k := range s.nz + 1 {
			for j := range s.ny + 1 {
				for i := range s.nx + 1 {
					p := [3]float64{s.lo[0] + float64(i)*s.h, s.lo[1] + float64(j)*s.h, s.lo[2] + float64(k)*s.h}
					var out float64
					for c := range 3 {
						d := max(blo[c]-p[c], p[c]-bhi[c], 0)
						out += d * d
					}
					var d float64
					if out > band*band {
						d = math.Sqrt(out)
					} else {
						_, d = bvh.Closest(p, nil)
						if wind.Eval(p) > 0.5 {
							d = -d
						}
					}
					ni := s.Node(i, j, k)
					f.phi[ni] = min(f.phi[ni], d)
				}
			}
		}
	}
	return f
}

// sample trilinearly interpolates the field at world point p, clamped to the grid.
func (f *meshField) Sample(s *liquidSim, p [3]float64) float64 {
	var g [3]float64
	n := [3]int{s.nx, s.ny, s.nz}
	var i0 [3]int
	for c := range 3 {
		x := min(max((p[c]-s.lo[c])/s.h, 0), float64(n[c]))
		i0[c] = min(int(x), n[c]-1)
		g[c] = x - float64(i0[c])
	}
	var acc float64
	for dz := range 2 {
		for dy := range 2 {
			for dx := range 2 {
				wt := lerpWeight(g[0], dx) * lerpWeight(g[1], dy) * lerpWeight(g[2], dz)
				acc += wt * f.phi[s.Node(i0[0]+dx, i0[1]+dy, i0[2]+dz)]
			}
		}
	}
	return acc
}

func (f *meshField) sampleCell(s *liquidSim, i, j, k int) float64 {
	return f.Sample(s, [3]float64{s.lo[0] + (float64(i)+0.5)*s.h, s.lo[1] + (float64(j)+0.5)*s.h, s.lo[2] + (float64(k)+0.5)*s.h})
}

// exact returns the signed distance from p to the meshes and the outward direction to the nearest surface point.
func (f *meshField) exact(p [3]float64) (float64, [3]float64) {
	best := math.Inf(1)
	nrm := [3]float64{0, 1, 0}
	for _, part := range f.parts {
		var out float64
		for c := range 3 {
			d := max(part.lo[c]-p[c], p[c]-part.hi[c], 0)
			out += d * d
		}
		if out >= best*best && best > 0 {
			continue
		}
		ti, dist := part.bvh.Closest(p, nil)
		if ti < 0 {
			continue
		}
		sign := 1.0
		if part.wind.Eval(p) > 0.5 {
			sign = -1
		}
		if sign*dist >= best {
			continue
		}
		best = sign * dist
		t := part.bvh.Tris[ti]
		q, _, _ := scenecore4.ClosestPointOnTri(p, t[0], t[1], t[2])
		d := [3]float64{p[0] - q[0], p[1] - q[1], p[2] - q[2]}
		l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
		if l > 1e-9 {
			nrm = [3]float64{sign * d[0] / l, sign * d[1] / l, sign * d[2] / l}
		} else {
			// p lies on the surface: the face normal points out of a consistently wound mesh.
			e1 := [3]float64{t[1][0] - t[0][0], t[1][1] - t[0][1], t[1][2] - t[0][2]}
			e2 := [3]float64{t[2][0] - t[0][0], t[2][1] - t[0][1], t[2][2] - t[0][2]}
			c := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
			if cl := math.Sqrt(c[0]*c[0] + c[1]*c[1] + c[2]*c[2]); cl > 0 {
				nrm = [3]float64{c[0] / cl, c[1] / cl, c[2] / cl}
			}
		}
	}
	return best, nrm
}

func lerpWeight(t float64, d int) float64 {
	if d == 0 {
		return 1 - t
	}
	return t
}

// subcellPoint is the jittered seed point of subcell (a, b, c) of cell (i, j, k), Mantaflow's 2x2x2 sampling.
func (s *liquidSim) subcellPoint(i, j, k, a, b, c int) [3]float64 {
	jit := func(base, sub int) float64 {
		return (float64(base) + (float64(sub)+0.5+0.5*(s.rng.Float64()-0.5))/2) * s.h
	}
	return [3]float64{s.lo[0] + jit(i, a), s.lo[1] + jit(j, b), s.lo[2] + jit(k, c)}
}

func (s *liquidSim) addParticle(p [3]float64) error {
	if len(s.pos) >= MaxLiquidParticles {
		return fmt.Errorf("liquidsim: more than %d particles; lower -resolution or the liquid volume", MaxLiquidParticles)
	}
	s.pos = append(s.pos, p)
	s.vel = append(s.vel, s.opts.Velocity)
	return nil
}

func (s *liquidSim) seedVolume(f *meshField) error {
	for k := range s.nz {
		for j := range s.ny {
			for i := range s.nx {
				if s.solid[s.Cell(i, j, k)] || f.sampleCell(s, i, j, k) > s.h {
					continue
				}
				for sub := range liquidParticlesPerCell {
					p := s.subcellPoint(i, j, k, sub&1, sub>>1&1, sub>>2)
					if f.Sample(s, p) >= 0 || (s.obstacle != nil && s.obstacle.Sample(s, p) <= 0) {
						continue
					}
					if err := s.addParticle(p); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (s *liquidSim) CellOf(p [3]float64) int {
	i := min(max(int((p[0]-s.lo[0])/s.h), 0), s.nx-1)
	j := min(max(int((p[1]-s.lo[1])/s.h), 0), s.ny-1)
	k := min(max(int((p[2]-s.lo[2])/s.h), 0), s.nz-1)
	return s.Cell(i, j, k)
}

// emitInflows refills every inflow cell holding fewer than half the rest density and drives the particles inside an inflow at the flow's velocity, as a Mantaflow inflow does.
func (s *liquidSim) emitInflows() error {
	if len(s.inflows) == 0 {
		return nil
	}
	clear(s.count)
	for _, p := range s.pos {
		s.count[s.CellOf(p)]++
	}
	for fi, f := range s.inflows {
		if err := s.fillInflow(fi); err != nil {
			return err
		}
		for pi, p := range s.pos {
			if f.Sample(s, p) < 0 {
				s.vel[pi] = s.opts.Velocity
			}
		}
	}
	return nil
}

// fillInflow seeds the cells of inflow fi that hold fewer than half the rest density, by s.count.
func (s *liquidSim) fillInflow(fi int) error {
	f := s.inflows[fi]
	for _, c32 := range s.inflowCell[fi] {
		c := int(c32)
		if s.count[c] >= liquidParticlesPerCell/2 {
			continue
		}
		i, j, k := c%s.nx, c/s.nx%s.ny, c/(s.nx*s.ny)
		need := liquidParticlesPerCell - int(s.count[c])
		for sub := 0; sub < liquidParticlesPerCell && need > 0; sub++ {
			p := s.subcellPoint(i, j, k, sub&1, sub>>1&1, sub>>2)
			if f.Sample(s, p) >= 0 {
				continue
			}
			if err := s.addParticle(p); err != nil {
				return err
			}
			s.count[c]++
			need--
		}
	}
	return nil
}

// advanceFrame steps the simulation by dt in CFL-limited substeps and returns how many it took.
func (s *liquidSim) advanceFrame(dt float64, inflowOn bool) (int, error) {
	if s.gpu != nil {
		return s.advanceFrameGPU(dt, inflowOn)
	}
	g := math.Sqrt(s.opts.Gravity[0]*s.opts.Gravity[0] + s.opts.Gravity[1]*s.opts.Gravity[1] + s.opts.Gravity[2]*s.opts.Gravity[2])
	left := dt
	n := 0
	for left > 1e-12 && n < liquidMaxSubsteps {
		var vmax float64
		for _, v := range s.vel {
			vmax = max(vmax, math.Sqrt(v[0]*v[0]+v[1]*v[1]+v[2]*v[2]))
		}
		vmax += math.Sqrt(s.h * g)
		step := left
		if vmax > 0 {
			step = min(left, s.h/vmax)
		}
		if n == liquidMaxSubsteps-1 {
			step = left
		}
		if inflowOn {
			if err := s.emitInflows(); err != nil {
				return n, err
			}
		}
		s.Step(step)
		left -= step
		n++
	}
	return n, nil
}

// advanceFrameGPU is advanceFrame with the substeps on the GPU.
func (s *liquidSim) advanceFrameGPU(dt float64, inflowOn bool) (int, error) {
	g := math.Sqrt(s.opts.Gravity[0]*s.opts.Gravity[0] + s.opts.Gravity[1]*s.opts.Gravity[1] + s.opts.Gravity[2]*s.opts.Gravity[2])
	left := dt
	n := 0
	for left > 1e-12 && n < liquidMaxSubsteps {
		vmax, err := s.gpu.speed(s)
		if err != nil {
			return n, err
		}
		vmax += math.Sqrt(s.h * g)
		step := left
		if vmax > 0 {
			step = min(left, s.h/vmax)
		}
		if n == liquidMaxSubsteps-1 {
			step = left
		}
		if inflowOn {
			if err := s.gpu.emitInflows(s); err != nil {
				return n, err
			}
		}
		if err := s.gpu.step(s, step); err != nil {
			return n, err
		}
		left -= step
		n++
	}
	return n, nil
}

func (s *liquidSim) Step(dt float64) {
	s.particlesToGrid()
	copy(s.uOld, s.u)
	copy(s.vOld, s.v)
	copy(s.wOld, s.w)
	gx, gy, gz := s.opts.Gravity[0]*dt, s.opts.Gravity[1]*dt, s.opts.Gravity[2]*dt
	for i := range s.u {
		s.u[i] += gx
	}
	for i := range s.v {
		s.v[i] += gy
	}
	for i := range s.w {
		s.w[i] += gz
	}
	if s.opts.Viscosity > 0 {
		s.diffuse(dt)
	}
	s.enforceBoundaries()
	s.Project(dt)
	s.extrapolate()
	s.enforceBoundaries()
	s.gridToParticles()
	s.advect(dt)
}

// faceComponent is one staggered velocity component: its grid, the FLIP copy, the weight scratch, its dimensions and its offset from the cell corner in cells.
type faceComponent struct {
	val, old, wt []float64
	n            [3]int
	off          [3]float64
	axis         int
}

func (s *liquidSim) components() [3]faceComponent {
	return [3]faceComponent{
		{s.u, s.uOld, s.uw, [3]int{s.nx + 1, s.ny, s.nz}, [3]float64{0, 0.5, 0.5}, 0},
		{s.v, s.vOld, s.vw, [3]int{s.nx, s.ny + 1, s.nz}, [3]float64{0.5, 0, 0.5}, 1},
		{s.w, s.wOld, s.ww, [3]int{s.nx, s.ny, s.nz + 1}, [3]float64{0.5, 0.5, 0}, 2},
	}
}

// stencil returns the base index and trilinear fractions of p in component fc.
func (s *liquidSim) stencil(fc *faceComponent, p [3]float64) ([3]int, [3]float64) {
	var i0 [3]int
	var t [3]float64
	for c := range 3 {
		x := (p[c]-s.lo[c])/s.h - fc.off[c]
		x = min(max(x, 0), float64(fc.n[c]-1))
		i0[c] = min(int(x), max(fc.n[c]-2, 0))
		t[c] = x - float64(i0[c])
	}
	return i0, t
}

func faceIndex(fc *faceComponent, i, j, k int) int { return i + fc.n[0]*(j+fc.n[1]*k) }

func (s *liquidSim) sampleComponent(fc *faceComponent, grid []float64, p [3]float64) float64 {
	i0, t := s.stencil(fc, p)
	var acc float64
	for dz := range 2 {
		for dy := range 2 {
			for dx := range 2 {
				acc += lerpWeight(t[0], dx) * lerpWeight(t[1], dy) * lerpWeight(t[2], dz) * grid[faceIndex(fc, i0[0]+dx, i0[1]+dy, i0[2]+dz)]
			}
		}
	}
	return acc
}

func (s *liquidSim) particlesToGrid() {
	comps := s.components()
	for ci := range comps {
		fc := &comps[ci]
		clear(fc.val)
		clear(fc.wt)
		for pi, p := range s.pos {
			i0, t := s.stencil(fc, p)
			for dz := range 2 {
				for dy := range 2 {
					for dx := range 2 {
						wt := lerpWeight(t[0], dx) * lerpWeight(t[1], dy) * lerpWeight(t[2], dz)
						fi := faceIndex(fc, i0[0]+dx, i0[1]+dy, i0[2]+dz)
						fc.val[fi] += wt * s.vel[pi][fc.axis]
						fc.wt[fi] += wt
					}
				}
			}
		}
		for i := range fc.val {
			if fc.wt[i] > 1e-9 {
				fc.val[i] /= fc.wt[i]
			} else {
				fc.val[i] = 0
			}
		}
	}
	clear(s.fluid)
	clear(s.count)
	for _, p := range s.pos {
		c := s.CellOf(p)
		s.count[c]++
		if !s.solid[c] {
			s.fluid[c] = true
		}
	}
}

// faceCells returns the cells on either side of face (i, j, k) of a component along axis, -1 beyond the domain.
func (s *liquidSim) faceCells(axis, i, j, k int) (int, int) {
	a, b := -1, -1
	switch axis {
	case 0:
		if i > 0 {
			a = s.Cell(i-1, j, k)
		}
		if i < s.nx {
			b = s.Cell(i, j, k)
		}
	case 1:
		if j > 0 {
			a = s.Cell(i, j-1, k)
		}
		if j < s.ny {
			b = s.Cell(i, j, k)
		}
	default:
		if k > 0 {
			a = s.Cell(i, j, k-1)
		}
		if k < s.nz {
			b = s.Cell(i, j, k)
		}
	}
	return a, b
}

// enforceBoundaries zeroes the normal velocity on the domain walls and on faces touching an obstacle cell.
func (s *liquidSim) enforceBoundaries() {
	comps := s.components()
	for ci := range comps {
		fc := &comps[ci]
		for k := range fc.n[2] {
			for j := range fc.n[1] {
				for i := range fc.n[0] {
					a, b := s.faceCells(fc.axis, i, j, k)
					if a < 0 || b < 0 || s.solid[a] || s.solid[b] {
						fc.val[faceIndex(fc, i, j, k)] = 0
					}
				}
			}
		}
	}
}

// diffuse applies kinematic viscosity to the faces bordering liquid with backward-Euler Jacobi iterations, unconditionally stable at any viscosity.
func (s *liquidSim) diffuse(dt float64) {
	alpha := s.opts.Viscosity * dt / (s.h * s.h)
	comps := s.components()
	for ci := range comps {
		fc := &comps[ci]
		src := append([]float64(nil), fc.val...)
		cur := append([]float64(nil), fc.val...)
		next := make([]float64, len(cur))
		active := make([]bool, len(cur))
		for k := range fc.n[2] {
			for j := range fc.n[1] {
				for i := range fc.n[0] {
					a, b := s.faceCells(fc.axis, i, j, k)
					active[faceIndex(fc, i, j, k)] = (a >= 0 && s.fluid[a]) || (b >= 0 && s.fluid[b])
				}
			}
		}
		for range 20 {
			for k := range fc.n[2] {
				for j := range fc.n[1] {
					for i := range fc.n[0] {
						fi := faceIndex(fc, i, j, k)
						if !active[fi] {
							next[fi] = cur[fi]
							continue
						}
						var sum float64
						nn := 0
						for _, d := range [6][3]int{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}} {
							x, y, z := i+d[0], j+d[1], k+d[2]
							if x < 0 || y < 0 || z < 0 || x >= fc.n[0] || y >= fc.n[1] || z >= fc.n[2] {
								continue
							}
							sum += cur[faceIndex(fc, x, y, z)]
							nn++
						}
						next[fi] = (src[fi] + alpha*sum) / (1 + alpha*float64(nn))
					}
				}
			}
			cur, next = next, cur
		}
		copy(fc.val, cur)
	}
}

// project makes the liquid's velocity divergence-free, with zero pressure in air cells (the free surface) and no flow through walls and obstacles, by MIC(0)-preconditioned conjugate gradients; cells whose particle density strays from the rest density get a target divergence that moves it back, so FLIP's particle drift neither clumps nor inflates the liquid.
func (s *liquidSim) Project(dt float64) {
	nc := s.nx * s.ny * s.nz
	diag := make([]float64, nc)
	ax := make([]float64, nc)
	ay := make([]float64, nc)
	az := make([]float64, nc)
	rhs := make([]float64, nc)
	open := func(i, j, k int) bool {
		return i >= 0 && j >= 0 && k >= 0 && i < s.nx && j < s.ny && k < s.nz && !s.solid[s.Cell(i, j, k)]
	}
	fluid := func(i, j, k int) bool { return open(i, j, k) && s.fluid[s.Cell(i, j, k)] }
	hasRow := false
	for k := range s.nz {
		for j := range s.ny {
			for i := range s.nx {
				c := s.Cell(i, j, k)
				if !s.fluid[c] {
					continue
				}
				for _, d := range [6][3]int{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}} {
					if open(i+d[0], j+d[1], k+d[2]) {
						diag[c]++
					}
				}
				if fluid(i+1, j, k) {
					ax[c] = -1
				}
				if fluid(i, j+1, k) {
					ay[c] = -1
				}
				if fluid(i, j, k+1) {
					az[c] = -1
				}
				div := (s.u[s.uIdx(i+1, j, k)] - s.u[s.uIdx(i, j, k)] + s.v[s.vIdx(i, j+1, k)] - s.v[s.vIdx(i, j, k)] + s.w[s.wIdx(i, j, k+1)] - s.w[s.wIdx(i, j, k)]) / s.h
				// An overfull cell spreads out anywhere; an underfull one contracts only inside the liquid, since a surface cell is rightly part full.
				excess := float64(s.count[c])/liquidParticlesPerCell - 1
				if excess < 0 {
					for _, d := range [6][3]int{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}} {
						if x, y, z := i+d[0], j+d[1], k+d[2]; open(x, y, z) && !fluid(x, y, z) {
							excess = 0
							break
						}
					}
				}
				div -= liquidDensityCorrection * min(max(excess, -1), 1) / dt
				rhs[c] = -div * s.h * s.h / dt
				if diag[c] > 0 {
					hasRow = true
				}
			}
		}
	}
	if !hasRow {
		return
	}
	p := solveMICPCG(s.nx, s.ny, s.nz, diag, ax, ay, az, rhs)
	scale := dt / s.h
	pAt := func(i, j, k int) float64 {
		if !fluid(i, j, k) {
			return 0
		}
		return p[s.Cell(i, j, k)]
	}
	for k := range s.nz {
		for j := range s.ny {
			for i := 1; i < s.nx; i++ {
				if open(i-1, j, k) && open(i, j, k) && (fluid(i-1, j, k) || fluid(i, j, k)) {
					s.u[s.uIdx(i, j, k)] -= scale * (pAt(i, j, k) - pAt(i-1, j, k))
				}
			}
		}
	}
	for k := range s.nz {
		for j := 1; j < s.ny; j++ {
			for i := range s.nx {
				if open(i, j-1, k) && open(i, j, k) && (fluid(i, j-1, k) || fluid(i, j, k)) {
					s.v[s.vIdx(i, j, k)] -= scale * (pAt(i, j, k) - pAt(i, j-1, k))
				}
			}
		}
	}
	for k := 1; k < s.nz; k++ {
		for j := range s.ny {
			for i := range s.nx {
				if open(i, j, k-1) && open(i, j, k) && (fluid(i, j, k-1) || fluid(i, j, k)) {
					s.w[s.wIdx(i, j, k)] -= scale * (pAt(i, j, k) - pAt(i, j, k-1))
				}
			}
		}
	}
}

// solveMICPCG solves the 7-point pressure Poisson system (Bridson, Fluid Simulation for Computer Graphics, ch. 5) with a modified incomplete Cholesky preconditioner. It runs in a fixed cell order, so the result is bit-identical on one GOARCH.
func solveMICPCG(nx, ny, nz int, diag, ax, ay, az, b []float64) []float64 {
	n := nx * ny * nz
	sx, sy, sz := 1, nx, nx*ny
	const tau, sigma = 0.97, 0.25
	precon := make([]float64, n)
	for k := range nz {
		for j := range ny {
			for i := range nx {
				c := i + j*sy + k*sz
				if diag[c] == 0 {
					continue
				}
				e := diag[c]
				if i > 0 {
					m := c - sx
					e -= scenesculpt.Sq(ax[m]*precon[m]) + tau*ax[m]*(ay[m]+az[m])*scenesculpt.Sq(precon[m])
				}
				if j > 0 {
					m := c - sy
					e -= scenesculpt.Sq(ay[m]*precon[m]) + tau*ay[m]*(ax[m]+az[m])*scenesculpt.Sq(precon[m])
				}
				if k > 0 {
					m := c - sz
					e -= scenesculpt.Sq(az[m]*precon[m]) + tau*az[m]*(ax[m]+ay[m])*scenesculpt.Sq(precon[m])
				}
				if e < sigma*diag[c] {
					e = diag[c]
				}
				precon[c] = 1 / math.Sqrt(e)
			}
		}
	}
	q := make([]float64, n)
	applyPrecon := func(r, z []float64) {
		for k := range nz {
			for j := range ny {
				for i := range nx {
					c := i + j*sy + k*sz
					if diag[c] == 0 {
						q[c] = 0
						continue
					}
					t := r[c]
					if i > 0 {
						t -= ax[c-sx] * precon[c-sx] * q[c-sx]
					}
					if j > 0 {
						t -= ay[c-sy] * precon[c-sy] * q[c-sy]
					}
					if k > 0 {
						t -= az[c-sz] * precon[c-sz] * q[c-sz]
					}
					q[c] = t * precon[c]
				}
			}
		}
		for k := nz - 1; k >= 0; k-- {
			for j := ny - 1; j >= 0; j-- {
				for i := nx - 1; i >= 0; i-- {
					c := i + j*sy + k*sz
					if diag[c] == 0 {
						z[c] = 0
						continue
					}
					t := q[c]
					if i < nx-1 {
						t -= ax[c] * precon[c] * z[c+sx]
					}
					if j < ny-1 {
						t -= ay[c] * precon[c] * z[c+sy]
					}
					if k < nz-1 {
						t -= az[c] * precon[c] * z[c+sz]
					}
					z[c] = t * precon[c]
				}
			}
		}
	}
	applyA := func(x, out []float64) {
		for k := range nz {
			for j := range ny {
				for i := range nx {
					c := i + j*sy + k*sz
					if diag[c] == 0 {
						out[c] = 0
						continue
					}
					t := diag[c] * x[c]
					if i > 0 {
						t += ax[c-sx] * x[c-sx]
					}
					if i < nx-1 {
						t += ax[c] * x[c+sx]
					}
					if j > 0 {
						t += ay[c-sy] * x[c-sy]
					}
					if j < ny-1 {
						t += ay[c] * x[c+sy]
					}
					if k > 0 {
						t += az[c-sz] * x[c-sz]
					}
					if k < nz-1 {
						t += az[c] * x[c+sz]
					}
					out[c] = t
				}
			}
		}
	}
	dot := func(a, b []float64) float64 {
		var t float64
		for i := range a {
			t += a[i] * b[i]
		}
		return t
	}
	maxAbs := func(a []float64) float64 {
		var t float64
		for _, v := range a {
			t = max(t, math.Abs(v))
		}
		return t
	}
	x := make([]float64, n)
	r := make([]float64, n)
	for c := range n {
		if diag[c] != 0 {
			r[c] = b[c]
		}
	}
	tol := 1e-6 * max(maxAbs(r), 1e-12)
	if maxAbs(r) == 0 {
		return x
	}
	z := make([]float64, n)
	applyPrecon(r, z)
	sdir := append([]float64(nil), z...)
	sigmaNew := dot(z, r)
	as := make([]float64, n)
	for range 400 {
		applyA(sdir, as)
		den := dot(sdir, as)
		if den == 0 {
			break
		}
		alpha := sigmaNew / den
		for c := range n {
			x[c] += alpha * sdir[c]
			r[c] -= alpha * as[c]
		}
		if maxAbs(r) <= tol {
			break
		}
		applyPrecon(r, z)
		sigma := dot(z, r)
		beta := sigma / sigmaNew
		for c := range n {
			sdir[c] = z[c] + beta*sdir[c]
		}
		sigmaNew = sigma
	}
	return x
}

// extrapolate carries velocities a few faces from the liquid into the air, so particles at the surface sample a meaningful field.
func (s *liquidSim) extrapolate() {
	comps := s.components()
	for ci := range comps {
		fc := &comps[ci]
		valid := make([]bool, len(fc.val))
		for k := range fc.n[2] {
			for j := range fc.n[1] {
				for i := range fc.n[0] {
					a, b := s.faceCells(fc.axis, i, j, k)
					valid[faceIndex(fc, i, j, k)] = (a >= 0 && s.fluid[a]) || (b >= 0 && s.fluid[b])
				}
			}
		}
		next := make([]bool, len(valid))
		for range 3 {
			copy(next, valid)
			for k := range fc.n[2] {
				for j := range fc.n[1] {
					for i := range fc.n[0] {
						fi := faceIndex(fc, i, j, k)
						if valid[fi] {
							continue
						}
						var sum float64
						nn := 0
						for _, d := range [6][3]int{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}} {
							x, y, z := i+d[0], j+d[1], k+d[2]
							if x < 0 || y < 0 || z < 0 || x >= fc.n[0] || y >= fc.n[1] || z >= fc.n[2] {
								continue
							}
							if ni := faceIndex(fc, x, y, z); valid[ni] {
								sum += fc.val[ni]
								nn++
							}
						}
						if nn > 0 {
							fc.val[fi] = sum / float64(nn)
							next[fi] = true
						}
					}
				}
			}
			copy(valid, next)
		}
	}
}

func (s *liquidSim) velocityAt(comps *[3]faceComponent, p [3]float64, old bool) [3]float64 {
	var v [3]float64
	for c := range 3 {
		g := comps[c].val
		if old {
			g = comps[c].old
		}
		v[c] = s.sampleComponent(&comps[c], g, p)
	}
	return v
}

func (s *liquidSim) gridToParticles() {
	comps := s.components()
	for pi, p := range s.pos {
		nv := s.velocityAt(&comps, p, false)
		ov := s.velocityAt(&comps, p, true)
		for c := range 3 {
			flip := s.vel[pi][c] + nv[c] - ov[c]
			s.vel[pi][c] = liquidFLIPRatio*flip + (1-liquidFLIPRatio)*nv[c]
		}
	}
}

// advect moves particles through the grid velocity by midpoint RK2 and keeps them out of the walls and obstacles, dropping the velocity that points into them. A particle that enters an obstacle stops where its path crossed the surface, so it cannot be pushed out through a face the obstacle shares with a wall.
func (s *liquidSim) advect(dt float64) {
	comps := s.components()
	for pi, old := range s.pos {
		p := old
		v1 := s.velocityAt(&comps, p, false)
		mid := [3]float64{p[0] + 0.5*dt*v1[0], p[1] + 0.5*dt*v1[1], p[2] + 0.5*dt*v1[2]}
		v2 := s.velocityAt(&comps, mid, false)
		for c := range 3 {
			p[c] += dt * v2[c]
		}
		s.clampWalls(&p, &s.vel[pi])
		if s.obstacle != nil && s.obstacle.Sample(s, p) < s.h {
			s.pushOut(old, &p, &s.vel[pi])
		}
		s.pos[pi] = p
	}
}

// clampWalls keeps p a thousandth of a cell inside the domain, dropping the velocity v into a wall it reached.
func (s *liquidSim) clampWalls(p, v *[3]float64) {
	eps := 1e-3 * s.h
	n := [3]int{s.nx, s.ny, s.nz}
	for c := range 3 {
		hi := s.lo[c] + float64(n[c])*s.h
		if p[c] < s.lo[c]+eps {
			p[c] = s.lo[c] + eps
			v[c] = max(v[c], 0)
		} else if p[c] > hi-eps {
			p[c] = hi - eps
			v[c] = min(v[c], 0)
		}
	}
}

// pushOut keeps a particle that moved from old to p a twentieth of a cell outside the obstacle by exact mesh queries, dropping its velocity v into the surface.
func (s *liquidSim) pushOut(old [3]float64, p, v *[3]float64) {
	margin := 0.05 * s.h
	d, nrm := s.obstacle.exact(*p)
	if d >= margin {
		return
	}
	if d0, _ := s.obstacle.exact(old); d0 >= margin {
		a, b := 0.0, 1.0
		for range 10 {
			t := (a + b) / 2
			q := [3]float64{old[0] + t*(p[0]-old[0]), old[1] + t*(p[1]-old[1]), old[2] + t*(p[2]-old[2])}
			if dq, _ := s.obstacle.exact(q); dq >= margin {
				a = t
			} else {
				b = t
			}
		}
		*p = [3]float64{old[0] + a*(p[0]-old[0]), old[1] + a*(p[1]-old[1]), old[2] + a*(p[2]-old[2])}
		_, nrm = s.obstacle.exact(*p)
	} else {
		for c := range 3 {
			p[c] += (margin - d) * nrm[c]
		}
		s.clampWalls(p, v)
	}
	if vn := v[0]*nrm[0] + v[1]*nrm[1] + v[2]*nrm[2]; vn < 0 {
		for c := range 3 {
			v[c] -= vn * nrm[c]
		}
	}
}

// surface meshes the liquid: a Zhu-Bridson particle level set on a grid MeshScale times finer than the simulation's, smoothed MeshSmoothing times, closed at the domain walls and polygonised by kiln sculpt's Surface Nets mesher.
func (s *liquidSim) Surface() (render3d.Mesh, [3]int, error) {
	ms := s.opts.MeshScale
	hf := s.h / float64(ms)
	n := [3]int{s.nx*ms + 1, s.ny*ms + 1, s.nz*ms + 1}
	if len(s.pos) == 0 {
		return render3d.Mesh{}, n, nil
	}
	r := s.opts.ParticleRadius * s.h
	R := max(2*r, s.h)
	nn := n[0] * n[1] * n[2]
	wsum := make([]float64, nn)
	wpos := make([][3]float64, nn)
	reach := int(math.Ceil(R / hf))
	// Each worker splats every particle into its own slab of grid layers, so every node still sums the particles in order.
	parallelSlabs(n[2], func(k0, k1 int) {
		s.splat(n, hf, R, reach, k0, k1, wsum, wpos)
	})
	phi := make([]float64, nn)
	far := R - r
	parallelSlabs(n[2], func(k0, k1 int) {
		for k := k0; k < k1; k++ {
			for j := range n[1] {
				for i := range n[0] {
					ni := i + n[0]*(j+n[1]*k)
					if wsum[ni] <= 0 {
						phi[ni] = far
						continue
					}
					x := [3]float64{s.lo[0] + float64(i)*hf, s.lo[1] + float64(j)*hf, s.lo[2] + float64(k)*hf}
					var d2 float64
					for c := range 3 {
						d2 += scenesculpt.Sq(x[c] - wpos[ni][c]/wsum[ni])
					}
					phi[ni] = min(math.Sqrt(d2)-r, far)
				}
			}
		}
	})
	tmp := make([]float64, nn)
	for range s.opts.MeshSmoothing {
		parallelSlabs(n[2], func(k0, k1 int) {
			for k := k0; k < k1; k++ {
				for j := range n[1] {
					for i := range n[0] {
						var sum float64
						cnt := 0
						for _, d := range [7][3]int{{0, 0, 0}, {-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}} {
							x, y, z := i+d[0], j+d[1], k+d[2]
							if x < 0 || y < 0 || z < 0 || x >= n[0] || y >= n[1] || z >= n[2] {
								continue
							}
							sum += phi[x+n[0]*(y+n[1]*z)]
							cnt++
						}
						tmp[i+n[0]*(j+n[1]*k)] = sum / float64(cnt)
					}
				}
			}
		})
		phi, tmp = tmp, phi
	}
	hiB := [3]float64{s.lo[0] + float64(s.nx)*s.h, s.lo[1] + float64(s.ny)*s.h, s.lo[2] + float64(s.nz)*s.h}
	lo := s.lo
	field := func(x, y, z float64) float64 {
		p := [3]float64{x, y, z}
		var i0 [3]int
		var t [3]float64
		var box, outside float64
		box = math.Inf(-1)
		for c := range 3 {
			g := min(max((p[c]-lo[c])/hf, 0), float64(n[c]-1))
			i0[c] = min(int(g), n[c]-2)
			t[c] = g - float64(i0[c])
			d := max(lo[c]-p[c], p[c]-hiB[c])
			box = max(box, d)
			if d > 0 {
				outside += d * d
			}
		}
		if outside > 0 {
			box = math.Sqrt(outside)
		}
		var acc float64
		for dz := range 2 {
			for dy := range 2 {
				for dx := range 2 {
					acc += lerpWeight(t[0], dx) * lerpWeight(t[1], dy) * lerpWeight(t[2], dz) * phi[i0[0]+dx+n[0]*(i0[1]+dy+n[1]*(i0[2]+dz))]
				}
			}
		}
		return max(acc, box)
	}
	inside := false
	for _, v := range phi {
		if v < 0 {
			inside = true
			break
		}
	}
	if !inside {
		return render3d.Mesh{}, n, nil
	}
	res := max(n[0]-1, n[1]-1, n[2]-1, scenesculpt.SculptMinResolution)
	m, err := scenedistillery.PolygonizeSDF(lo, hiB, res, field)
	if err != nil {
		return render3d.Mesh{}, n, err
	}
	return m, n, nil
}

// splat adds every particle's kernel weight and weighted position to the surface grid nodes of layers [k0, k1), in particle order.
func (s *liquidSim) splat(n [3]int, hf, R float64, reach, k0, k1 int, wsum []float64, wpos [][3]float64) {
	for _, p := range s.pos {
		var c0 [3]int
		for c := range 3 {
			c0[c] = int(math.Round((p[c] - s.lo[c]) / hf))
		}
		for k := max(c0[2]-reach, k0); k <= min(c0[2]+reach, k1-1); k++ {
			dz := s.lo[2] + float64(k)*hf - p[2]
			for j := max(c0[1]-reach, 0); j <= min(c0[1]+reach, n[1]-1); j++ {
				dy := s.lo[1] + float64(j)*hf - p[1]
				for i := max(c0[0]-reach, 0); i <= min(c0[0]+reach, n[0]-1); i++ {
					dx := s.lo[0] + float64(i)*hf - p[0]
					q := (dx*dx + dy*dy + dz*dz) / (R * R)
					if q >= 1 {
						continue
					}
					wt := (1 - q) * (1 - q) * (1 - q)
					ni := i + n[0]*(j+n[1]*k)
					wsum[ni] += wt
					for c := range 3 {
						wpos[ni][c] += wt * p[c]
					}
				}
			}
		}
	}
}

// parallelSlabs splits layers [0, n) into one contiguous slab per core and runs fn on each.
func parallelSlabs(n int, fn func(k0, k1 int)) {
	workers := max(min(runtime.GOMAXPROCS(0), n), 1)
	chunk := (n + workers - 1) / workers
	var wg sync.WaitGroup
	for k0 := 0; k0 < n; k0 += chunk {
		k1 := min(k0+chunk, n)
		wg.Go(func() { fn(k0, k1) })
	}
	wg.Wait()
}

// meshVolume is the enclosed volume of a closed triangle mesh by the divergence theorem.
func meshVolume(m render3d.Mesh) float64 {
	var v float64
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, b, c := m.Positions[m.Indices[t]], m.Positions[m.Indices[t+1]], m.Positions[m.Indices[t+2]]
		ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
		bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
		cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
		v += ax*(by*cz-bz*cy) - ay*(bx*cz-bz*cx) + az*(bx*cy-by*cx)
	}
	return v / 6
}

// liquidFlipbookGLB writes one child node per frame under a root node and a STEP scale clip that shows only the current frame's node, so any glTF player flips through the baked surfaces however their topology changes. At rest only frame 0 shows.
func liquidFlipbookGLB(name string, meshes []render3d.Mesh, fps int) ([]byte, error) {
	root := scene3d.NewNode("main")
	top := scene3d.NewNode(name)
	if err := root.AddChild(top); err != nil {
		return nil, err
	}
	mat := scenemodel.Material{
		Name:         name + "_water",
		BaseColor:    math3d.Vec4{X: 0.12, Y: 0.36, Z: 0.62, W: 1},
		Roughness:    0.05,
		Transmission: 0.85,
		IOR:          1.33,
		DoubleSided:  true,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: top},
	}
	names := make([]string, len(meshes))
	for f, m := range meshes {
		names[f] = liquidFrameName(name, f)
		nd := scene3d.NewNode(names[f])
		if f > 0 {
			nd.SetScale(math3d.Vec3{})
		}
		if err := top.AddChild(nd); err != nil {
			return nil, err
		}
		built.Objects[names[f]] = nd
		if len(m.Indices) == 0 {
			continue
		}
		built.Drawables = append(built.Drawables, &scenemodel.Drawable{
			Node:   nd,
			Object: names[f],
			Parts:  []scenemodel.Part{{Mesh: m, MeshID: uint32(len(built.Drawables) + 1), MaterialID: 1, Material: mat}},
		})
		built.Meshes++
	}
	if built.Meshes > 0 {
		built.Materials = 1
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return nil, fmt.Errorf("liquidsim: export glb: %w", err)
	}
	if len(meshes) < 2 {
		return glb, nil
	}
	idx, err := glbNodeIndices(glb)
	if err != nil {
		return nil, fmt.Errorf("liquidsim: %w", err)
	}
	times := make([]float32, len(meshes))
	for f := range times {
		times[f] = float32(float64(f) / float64(fps))
	}
	anim := scenecore4.GLBNodeAnimation{Name: "liquidsim", Times: times}
	for f, nm := range names {
		ni, ok := idx[nm]
		if !ok {
			return nil, fmt.Errorf("liquidsim: exported GLB lost node %q", nm)
		}
		vals := make([]float32, 3*len(meshes))
		vals[3*f], vals[3*f+1], vals[3*f+2] = 1, 1, 1
		anim.Channels = append(anim.Channels, scenecore2.GLBNodeChannel{Node: ni, Path: "scale", Values: vals, Interpolation: "STEP"})
	}
	glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{anim})
	if err != nil {
		return nil, fmt.Errorf("liquidsim: append clip: %w", err)
	}
	return glb, nil
}

// liquidFrameName names the node of frame f.
func liquidFrameName(name string, f int) string { return fmt.Sprintf("%s_%03d", name, f) }

// glbNodeIndices maps the node names of a binary glTF to their indices.
func glbNodeIndices(glb []byte) (map[string]int, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated GLB JSON chunk")
	}
	var doc struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, err
	}
	out := make(map[string]int, len(doc.Nodes))
	for i, n := range doc.Nodes {
		out[n.Name] = i
	}
	return out, nil
}
