package sceneboids

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"path"
	"runtime"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

// ErrLiquidMovingGPU is BakeLiquid refusing to move an obstacle on the GPU solver, which knows only still ones.
var ErrLiquidMovingGPU = errors.New("liquidsim: the GPU solver cannot move obstacles; use -device cpu")

// Liquid bake limits and defaults, named after Blender's Mantaflow liquid domain settings.
const (
	DefaultLiquidResolution     = 64
	MinLiquidResolution         = 8
	MaxLiquidResolution         = 256
	DefaultLiquidFrames         = 48
	MaxLiquidFrames             = 1000
	DefaultLiquidFPS            = 24
	MaxLiquidFPS                = 240
	DefaultLiquidParticleRadius = 0.6
	DefaultLiquidMeshScale      = 2
	MaxLiquidMeshScale          = 4
	DefaultLiquidMeshSmoothing  = 1
	MaxLiquidMeshSmoothing      = 8
	DefaultLiquidFoam           = 1
	MaxLiquidFoam               = 10
	MaxLiquidParticles          = 32 << 20
	// liquidMaxSubsteps bounds the CFL-adaptive substeps of one frame, as Blender's Maximum timesteps does.
	liquidMaxSubsteps = 32
	// liquidFLIPRatio blends FLIP's grid velocity change into each particle's own velocity over the PIC grid velocity (Blender's FLIP Ratio, 0.97 there).
	liquidFLIPRatio = 0.95
	// liquidParticlesPerCell is the 2x2x2 seeding density of a liquid cell, the rest density the pressure solve pushes overfull cells back towards.
	liquidParticlesPerCell = 8
	// liquidDensityCorrection is the fraction of a cell's particle density error against the rest density the pressure solve removes per step at the most.
	liquidDensityCorrection = 0.5
)

// LiquidSimOptions configures BakeLiquid. Node globs match the names of a scene's top drawing nodes (path.Match syntax).
type LiquidSimOptions struct {
	// Domain matches the one node whose world bounds are the simulation box; Liquid matches nodes whose volume is liquid at frame 0 (Blender's Geometry flow); Inflow matches nodes that keep emitting liquid (Inflow flow); Obstacle matches the colliders among the remaining nodes.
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
	// MeshScale is the surface grid's upres factor over the simulation grid; MeshSmoothing the number of smoothing passes over the surface.
	MeshScale, MeshSmoothing int
	Seed                     int64
	// Velocity is the initial velocity of liquid and inflow volumes in m/s.
	Velocity [3]float64
	// InflowFrames stops the inflows after that many frames; 0 keeps them on.
	InflowFrames int
	// Name prefixes the output nodes (default "liquid").
	Name string
	// Pose, when set, poses the scene at a time in seconds from the first frame, and the obstacles it moves push the liquid. Domain, liquid and inflow nodes keep their places at 0.
	Pose func(t float64)
	// Foam is how much spray, foam and bubbles there are, 1 the usual amount and 0 none.
	Foam float64
	// Scene keeps the obstacles in the GLB, moving as they moved.
	Scene bool
	// Sheet lists frames to put into LiquidSimResult.Sheet.
	Sheet []int
	// KeepParticles records every frame's particles in LiquidSimResult.Particles.
	KeepParticles bool
	// Level, when set, is called with the surface of every frame as it is baked.
	Level func(frame int, l LiquidLevel) error
	// Hardware, when set, runs the solver's substeps in compute shaders on that GPU in float32, within the CPU solver's tolerances but not bit for bit; nil keeps the float64 CPU solver, bit-exact per GOARCH. Seeding, inflow seeding, exact obstacle push-out and meshing stay on the CPU either way.
	Hardware *gpu.HardwareRenderer
}

// LiquidLevel is the surface of a liquid as how far each point of a grid is from it, negative inside: point (i, j, k) is at Min + (i, j, k)·Cell, at index i + Dims[0]·(j + Dims[1]·k). The outermost points lie on the walls of the domain. Distance is valid until the next frame.
type LiquidLevel struct {
	Dims     [3]int
	Cell     float64
	Min      [3]float64
	Distance []float32
}

// LiquidFrameStats describes one baked frame.
type LiquidFrameStats struct {
	Frame     int     `json:"frame"`
	Particles int     `json:"particles"`
	Substeps  int     `json:"substeps"`
	Vertices  int     `json:"vertices"`
	Triangles int     `json:"triangles"`
	Volume    float64 `json:"volume"`
	// Spray, Foam and Bubbles count the whitewater by kind.
	Spray   int `json:"spray,omitempty"`
	Foam    int `json:"foam,omitempty"`
	Bubbles int `json:"bubbles,omitempty"`
}

// LiquidSimStats summarises a liquid bake.
type LiquidSimStats struct {
	Domain    string   `json:"domain"`
	Liquids   []string `json:"liquids"`
	Inflows   []string `json:"inflows"`
	Obstacles []string `json:"obstacles"`
	// Moving names the obstacles the clip moves.
	Moving    []string           `json:"moving,omitempty"`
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
	GLB []byte
	// Sheet is a flipbook of the frames of LiquidSimOptions.Sheet alone, a second each, with the obstacles.
	Sheet []byte
	Stats LiquidSimStats
	// Particles holds each frame's particles when LiquidSimOptions.KeepParticles is set.
	Particles [][]LiquidParticle
}

// meshField is a signed distance field of closed meshes sampled on the simulation grid's corners, with the meshes kept for exact queries where the coarse field rounds off their edges.
type meshField struct {
	phi   []float64
	parts []meshFieldPart
	// smooth marks the cells phi is as good as exact in, nil for none.
	smooth []bool
}

type meshFieldPart struct {
	bvh    *scenecore7.SurfaceBVH
	wind   *scenemesh.WindingBVH
	lo, hi [3]float64
	// vel is the velocity at barycentric (u, v) of a triangle; nil stays put.
	vel func(ti int32, u, v float64) [3]float64
}

type liquidSim struct {
	nx, ny, nz int
	h          float64
	lo         [3]float64
	solid      []bool
	obstacle   *meshField
	// still is the part of obstacle that stays put, moving the obstacles a clip moves, and solidVel the velocity of each solid cell, nil without moving ones.
	still      *meshField
	moving     []*movingObstacle
	solidVel   [][3]float64
	liquids    []*meshField
	inflows    []*meshField
	inflowCell [][]int32

	u, v, w          []float64
	uOld, vOld, wOld []float64
	uw, vw, ww       []float64
	fluid            []bool
	count            []int32

	pos, vel [][3]float64
	// posNext and velNext are what sortParticles sorts into, layer the first particle of each z layer, and ids, kept when the particles are asked for, each particle's number in the order they were made.
	posNext, velNext [][3]float64
	layer            []int32
	ids              []int32
	// walls lists the faces enforceBoundaries sets, by component and z layer, until an obstacle moves, and valid is scratch for the faces beside the liquid.
	walls [][]wallFace
	valid []bool
	// loose marks the liquid that falls off a ceiling.
	loose []bool
	// level is the surface as Surface last found it.
	level *liquidLevel
	rng   *rand.Rand
	opts  LiquidSimOptions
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
	if opts.Pose != nil {
		opts.Pose(0)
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
	if opts.Pose != nil {
		if obstacles, s.moving, err = sampleMoving(sc.Built, opts.Pose, obstacles, opts); err != nil {
			return nil, err
		}
		for _, m := range s.moving {
			stats.Moving = append(stats.Moving, m.node.name)
		}
		if len(s.moving) > 0 && opts.Hardware != nil {
			return nil, ErrLiquidMovingGPU
		}
	}
	still := obstacles
	if len(obstacles) > 0 {
		s.still = s.meshField(obstacles)
		s.obstacle = s.still
		if len(s.moving) == 0 && opts.Hardware == nil {
			s.findSmooth(s.still)
		}
		s.markSolid()
	}
	s.moveObstacles(0, 0, 1/float64(opts.FPS))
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
	shots := make([]liquidShot, opts.Frames)
	frameDt := 1 / float64(opts.FPS)
	if opts.KeepParticles && s.gpu == nil {
		s.ids = make([]int32, 0, len(s.pos))
	}
	white := newWhitewater(s)
	for f := range opts.Frames {
		fs := LiquidFrameStats{Frame: f}
		if f > 0 {
			inflowOn := opts.InflowFrames == 0 || f <= opts.InflowFrames
			n, err := s.advanceFrame(f, frameDt, inflowOn)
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
		if opts.Level != nil {
			if err := opts.Level(f, LiquidLevel{Dims: s.level.n, Cell: s.level.hf, Min: s.level.lo, Distance: s.level.phi}); err != nil {
				return nil, fmt.Errorf("liquidsim: frame %d level set: %w", f, err)
			}
		}
		if white != nil {
			white.advance(s, frameDt)
			n := white.kinds()
			fs.Spray, fs.Foam, fs.Bubbles = n[sprayKind], n[foamKind], n[bubbleKind]
			shots[f].foam = white.meshes()
		}
		walls := s.squareWalls(&m)
		s.deepen(&m, walls)
		if m, err = s.slim(m, walls); err != nil {
			return nil, fmt.Errorf("liquidsim: frame %d surface: %w", f, err)
		}
		shots[f].water = m
		fs.Vertices = len(m.Positions)
		fs.Triangles = len(m.Indices) / 3
		fs.Volume = meshVolume(m)
		stats.Triangles += fs.Triangles
		stats.PerFrame = append(stats.PerFrame, fs)
		if opts.KeepParticles {
			ps := make([]LiquidParticle, len(s.pos))
			for i := range s.pos {
				to := i
				if i < len(s.ids) {
					to = int(s.ids[i])
				}
				for c := range 3 {
					ps[to].Pos[c] = float32(s.pos[i][c])
					ps[to].Vel[c] = float32(s.vel[i][c])
				}
			}
			res.Particles = append(res.Particles, ps)
		}
	}
	stats.Particles = len(s.pos)

	moving := s.moving
	water := s.waterMaterial()
	// The frames may need as much memory as the solver did.
	s, white = nil, nil
	book := &liquidBook{name: opts.Name, built: sc.Built, still: still, moving: moving, pose: opts.Pose, fps: opts.FPS, water: water}
	if len(opts.Sheet) > 0 {
		if res.Sheet, err = book.glb(shots, opts.Sheet, true); err != nil {
			return nil, err
		}
	}
	if res.GLB, err = book.glb(shots, nil, opts.Scene); err != nil {
		return nil, err
	}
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
	for _, f := range o.Sheet {
		if f < 0 || f >= o.Frames {
			return fmt.Errorf("liquidsim: sheet frame %d is not one of the %d baked", f, o.Frames)
		}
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
	case !finite(o.Foam) || o.Foam < 0 || o.Foam > MaxLiquidFoam:
		return fmt.Errorf("liquidsim: foam must be 0 to %v, got %v", float64(MaxLiquidFoam), o.Foam)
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
		parallelSlabs(s.nz+1, func(k0, k1 int) {
			for k := k0; k < k1; k++ {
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
		})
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

// holds reports whether the meshes hold world point p, by the field.
func (f *meshField) holds(s *liquidSim, p [3]float64) bool {
	for _, part := range f.parts {
		if p[0] > part.lo[0]-s.h && p[1] > part.lo[1]-s.h && p[2] > part.lo[2]-s.h && p[0] < part.hi[0]+s.h && p[1] < part.hi[1]+s.h && p[2] < part.hi[2]+s.h {
			return f.Sample(s, p) < 0
		}
	}
	return false
}

func (f *meshField) sampleCell(s *liquidSim, i, j, k int) float64 {
	return f.Sample(s, [3]float64{s.lo[0] + (float64(i)+0.5)*s.h, s.lo[1] + (float64(j)+0.5)*s.h, s.lo[2] + (float64(k)+0.5)*s.h})
}

// exact returns the signed distance from p to the meshes, the outward direction to the nearest surface point and its velocity.
func (f *meshField) exact(p [3]float64) (float64, [3]float64, [3]float64) {
	best := math.Inf(1)
	nrm := [3]float64{0, 1, 0}
	var vel [3]float64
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
		vel = part.speedAt(ti, p)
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
	return best, nrm, vel
}

// findSmooth marks the cells near f's surface where the field strays from the meshes by less than 0.03 of a cell, as it does all along flat and gently curved faces but not round an edge. Most liquid touches an obstacle there, and exact queries are what a scene full of glass spends its time on.
func (s *liquidSim) findSmooth(f *meshField) {
	f.smooth = make([]bool, s.nx*s.ny*s.nz)
	parallelBlocks(s.nz, 1, func(_, k, _ int) {
		for j := range s.ny {
			for i := range s.nx {
				if math.Abs(f.sampleCell(s, i, j, k)) > 2*s.h {
					continue
				}
				fits := true
				for sub := 0; sub < 27 && fits; sub++ {
					at := [3]float64{0.1 + 0.4*float64(sub%3), 0.1 + 0.4*float64(sub/3%3), 0.1 + 0.4*float64(sub/9)}
					p := [3]float64{s.lo[0] + (float64(i)+at[0])*s.h, s.lo[1] + (float64(j)+at[1])*s.h, s.lo[2] + (float64(k)+at[2])*s.h}
					d, _, _ := f.exact(p)
					fits = math.Abs(d-f.Sample(s, p)) < 0.03*s.h
				}
				f.smooth[s.Cell(i, j, k)] = fits
			}
		}
	})
}

// near is exact, by the field alone where that will do.
func (f *meshField) near(s *liquidSim, p [3]float64) (float64, [3]float64, [3]float64) {
	if f.smooth == nil || !f.smooth[s.CellOf(p)] {
		return f.exact(p)
	}
	n := [3]int{s.nx, s.ny, s.nz}
	var i, step [3]int
	var t [3]float64
	for c := range 3 {
		x := min(max((p[c]-s.lo[c])/s.h, 0), float64(n[c]))
		i[c] = min(int(x), n[c]-1)
		t[c] = x - float64(i[c])
	}
	at := s.Node(i[0], i[1], i[2])
	step = [3]int{1, s.nx + 1, (s.nx + 1) * (s.ny + 1)}
	var d float64
	var g [3]float64
	for corner := range 8 {
		o := [3]int{corner & 1, corner >> 1 & 1, corner >> 2}
		w := [3]float64{lerpWeight(t[0], o[0]), lerpWeight(t[1], o[1]), lerpWeight(t[2], o[2])}
		v := f.phi[at+o[0]*step[0]+o[1]*step[1]+o[2]*step[2]]
		d += w[0] * w[1] * w[2] * v
		for c := range 3 {
			g[c] += float64(2*o[c]-1) * w[(c+1)%3] * w[(c+2)%3] * v
		}
	}
	size := math.Sqrt(g[0]*g[0] + g[1]*g[1] + g[2]*g[2])
	if size < 0.5*s.h {
		return f.exact(p)
	}
	return d, [3]float64{g[0] / size, g[1] / size, g[2] / size}, [3]float64{}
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
					if f.Sample(s, p) >= 0 || s.insideObstacle(p) {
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

// insideObstacle reports whether an obstacle holds p.
func (s *liquidSim) insideObstacle(p [3]float64) bool {
	if s.obstacle == nil || s.obstacle.Sample(s, p) > s.h {
		return false
	}
	d, _, _ := s.obstacle.near(s, p)
	return d <= 0
}

// touchesObstacle reports whether p is closer to an obstacle than pushOut leaves a particle.
func (s *liquidSim) touchesObstacle(p [3]float64) bool {
	if s.obstacle == nil || s.obstacle.Sample(s, p) > s.h {
		return false
	}
	d, _, _ := s.obstacle.near(s, p)
	return d < 0.05*s.h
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
		parallelBlocks(len(s.pos), pressureBlock, func(_, lo, hi int) {
			for pi := lo; pi < hi; pi++ {
				if f.holds(s, s.pos[pi]) {
					s.vel[pi] = s.opts.Velocity
				}
			}
		})
	}
	return nil
}

// fillInflow seeds the cells of inflow fi that hold fewer than half the particles they have room for, by s.count. A cell half in the inflow has half the room: filling it as if it had all would pour out twice the liquid in gulps.
func (s *liquidSim) fillInflow(fi int) error {
	f := s.inflows[fi]
	for _, c32 := range s.inflowCell[fi] {
		c := int(c32)
		if s.solid[c] || s.count[c] >= liquidParticlesPerCell/2 {
			continue
		}
		i, j, k := c%s.nx, c/s.nx%s.ny, c/(s.nx*s.ny)
		room := 0
		for sub := range liquidParticlesPerCell {
			at := [3]float64{s.lo[0] + (float64(i)+0.25+0.5*float64(sub&1))*s.h, s.lo[1] + (float64(j)+0.25+0.5*float64(sub>>1&1))*s.h, s.lo[2] + (float64(k)+0.25+0.5*float64(sub>>2))*s.h}
			if f.Sample(s, at) < 0 {
				room++
			}
		}
		if 2*int(s.count[c]) >= room {
			continue
		}
		need := room - int(s.count[c])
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

// advanceFrame steps the simulation by dt to frame f in CFL-limited substeps and returns how many it took.
func (s *liquidSim) advanceFrame(f int, dt float64, inflowOn bool) (int, error) {
	if s.gpu != nil {
		return s.advanceFrameGPU(dt, inflowOn)
	}
	g := math.Sqrt(s.opts.Gravity[0]*s.opts.Gravity[0] + s.opts.Gravity[1]*s.opts.Gravity[1] + s.opts.Gravity[2]*s.opts.Gravity[2])
	left := dt
	push := s.obstacleSpeed(f, dt)
	n := 0
	for left > 1e-12 && n < liquidMaxSubsteps {
		vmax := max(s.topSpeed(), push) + math.Sqrt(s.h*g)
		step := left
		if vmax > 0 {
			step = min(left, s.stepCells()*s.h/vmax)
		}
		if n == liquidMaxSubsteps-1 {
			step = left
		}
		s.moveObstacles(f, 1-(left-step)/dt, dt)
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
	for c, by := range [3]float64{gx, gy, gz} {
		if v := [3][]float64{s.u, s.v, s.w}[c]; by != 0 {
			for i := range v {
				v[i] += by
			}
		}
	}
	if s.opts.Viscosity > 0 {
		s.diffuse(dt)
	}
	s.enforceBoundaries()
	s.Project(dt)
	s.extrapolate()
	s.enforceBoundaries()
	s.moveParticles(dt)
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

func faceIndex(fc *faceComponent, i, j, k int) int { return i + fc.n[0]*(j+fc.n[1]*k) }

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

// solidSpeed is the speed along axis of the obstacle between cells a and b, the mean where both are solid, and 0 at a wall.
func (s *liquidSim) solidSpeed(a, b, axis int) float64 {
	switch {
	case s.solidVel == nil || a < 0 || b < 0:
		return 0
	case s.solid[a] && s.solid[b]:
		return (s.solidVel[a][axis] + s.solidVel[b][axis]) / 2
	case s.solid[a]:
		return s.solidVel[a][axis]
	}
	return s.solidVel[b][axis]
}

// densityCorrection is the fraction of its density error a cell sheds in a step of dt: liquidDensityCorrection, but no faster than liquid falls through a cell or twice a frame. A rate that grew as the steps shrink would feed on itself, since the speed it gives the liquid is what shortens them, and blow the liquid up where an obstacle squeezes it.
func (s *liquidSim) densityCorrection(dt float64) float64 {
	g := math.Sqrt(s.opts.Gravity[0]*s.opts.Gravity[0] + s.opts.Gravity[1]*s.opts.Gravity[1] + s.opts.Gravity[2]*s.opts.Gravity[2])
	return min(liquidDensityCorrection, dt*max(math.Sqrt(g/s.h), float64(s.opts.FPS)/2))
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

// pushOut keeps a particle that moved from old to p within dt a twentieth of a cell outside the obstacle by exact mesh queries, dropping its velocity v into the surface, which a moving obstacle replaces with its own.
func (s *liquidSim) pushOut(old [3]float64, p, v *[3]float64, dt float64) {
	margin := 0.05 * s.h
	d, nrm, vel := s.obstacle.near(s, *p)
	if d >= margin {
		return
	}
	d0, _, carry := s.obstacle.near(s, old)
	if d0 < margin {
		// The obstacle ran over the particle: going along with it from where it was keeps it on the side it was hit from, where the nearest face may be one that stands on the domain's floor.
		q := [3]float64{old[0] + dt*carry[0], old[1] + dt*carry[1], old[2] + dt*carry[2]}
		if d1, _, _ := s.obstacle.near(s, q); d1 > d0 {
			old, d0 = q, max(d1, d0)
		}
	}
	if d0 > 0.5*margin {
		a, b := 0.0, 1.0
		for range 10 {
			t := (a + b) / 2
			q := [3]float64{old[0] + t*(p[0]-old[0]), old[1] + t*(p[1]-old[1]), old[2] + t*(p[2]-old[2])}
			if dq, _, _ := s.obstacle.near(s, q); dq >= margin {
				a = t
			} else {
				b = t
			}
		}
		*p = [3]float64{old[0] + a*(p[0]-old[0]), old[1] + a*(p[1]-old[1]), old[2] + a*(p[2]-old[2])}
		_, nrm, vel = s.obstacle.near(s, *p)
	} else {
		for c := range 3 {
			p[c] += (margin - d) * nrm[c]
		}
		s.clampWalls(p, v)
		// The nearest face may be one that stands on the domain's floor, which leaves it inside.
		if d0 > 0 && s.insideObstacle(*p) {
			*p = old
		}
	}
	if vn := (v[0]-vel[0])*nrm[0] + (v[1]-vel[1])*nrm[1] + (v[2]-vel[2])*nrm[2]; vn < 0 {
		for c := range 3 {
			v[c] -= vn * nrm[c]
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
