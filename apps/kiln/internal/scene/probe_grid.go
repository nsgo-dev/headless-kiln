package scene

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

const (
	// DefaultProbeSpacing is the default 3D probe grid spacing in metres.
	DefaultProbeSpacing = 2.0
	// DefaultProbeSamples is the default number of Fibonacci-sphere rays traced per probe.
	DefaultProbeSamples = 64
	// DefaultProbeBounces is the default indirect diffuse bounce count (1 = direct lit albedo bounce).
	DefaultProbeBounces = 1
	// MaxProbeGridPoints caps generated candidate probe counts to prevent accidental memory exhaustion.
	MaxProbeGridPoints = 100000
	// MaxProbeSamples caps rays per probe to keep baking bounded.
	MaxProbeSamples = 4096
	// MaxProbeBounces caps multi-bounce radiosity iterations.
	MaxProbeBounces = 8
)

// Self-contained real L2 spherical harmonic basis constants and cosine-lobe convolution weights
// matching render3d.IrradianceSH and Ramamoorthi & Hanrahan (2001).
var (
	probeSHBasisC0 = 0.5 * math.Sqrt(1.0/math.Pi)
	probeSHBasisC1 = 0.5 * math.Sqrt(3.0/math.Pi)
	probeSHBasisC2 = 0.5 * math.Sqrt(15.0/math.Pi)
	probeSHBasisC3 = 0.25 * math.Sqrt(5.0/math.Pi)
	probeSHBasisC4 = 0.25 * math.Sqrt(15.0/math.Pi)

	probeSHCosineWeights = [9]float64{
		math.Pi,
		2.0 * math.Pi / 3.0,
		2.0 * math.Pi / 3.0,
		2.0 * math.Pi / 3.0,
		math.Pi / 4.0,
		math.Pi / 4.0,
		math.Pi / 4.0,
		math.Pi / 4.0,
		math.Pi / 4.0,
	}
)

// ProbeDirectionalLight adds an optional external directional light (for example from a Nishita sky preset)
// during probe baking when the level itself has no authored scene lights.
type ProbeDirectionalLight struct {
	Direction [3]float64 // world-space travel direction of light rays (e.g. (0,-1,0) shines down)
	Color     [3]float64 // linear RGB color
	Intensity float64    // linear illuminance multiplier
}

// ProbeGridOptions configures automatic 3D probe placement and deterministic L2 SH9 GI baking.
type ProbeGridOptions struct {
	// Min and Max optionally override the volume bounds; when HasMin/HasMax is false, the scene bounds are used.
	Min    [3]float64
	Max    [3]float64
	HasMin bool
	HasMax bool
	// Spacing is the target distance in metres between adjacent probes (default DefaultProbeSpacing).
	Spacing float64
	// Grid, when all three entries are positive, sets explicit probe counts [nx, ny, nz] instead of Spacing.
	Grid [3]int
	// PruneInside casts multi-axis rays against the scene BVH to discard probes buried inside solid walls or beneath terrain.
	PruneInside bool
	// FloorOffset, when > 0, snaps probes to this height in metres above walkable floors in each (X, Z) column.
	FloorOffset float64
	// Samples is the number of deterministic Fibonacci-sphere rays traced per probe (default DefaultProbeSamples).
	Samples int
	// Bounces is the diffuse GI bounce count: 0 = sky+emissive only, 1 = 1-bounce direct lit albedo, >=2 = multi-bounce probe radiosity.
	Bounces int
	// SkySampler optionally overrides sky radiance lookup for rays missing all geometry (e.g. Nishita physical sky).
	SkySampler func(dir [3]float64) [3]float64
	// ExtraDirectionalLights appends extra directional lights (e.g. Nishita sun) to direct illumination on geometry hits.
	ExtraDirectionalLights []ProbeDirectionalLight
}

// DefaultProbeGridOptions returns the default playable-volume probe grid and 1-bounce SH9 bake settings.
func DefaultProbeGridOptions() ProbeGridOptions {
	return ProbeGridOptions{
		Spacing:     DefaultProbeSpacing,
		PruneInside: true,
		Samples:     DefaultProbeSamples,
		Bounces:     DefaultProbeBounces,
	}
}

// ProbeSample is one baked 3D light probe with cosine-convolved L2 SH9 irradiance and sky visibility.
type ProbeSample struct {
	Pos           [3]float64    `json:"pos"`
	SH9           [9][3]float32 `json:"sh9"`
	SkyVisibility float64       `json:"skyVisibility"`
}

// ProbeGridStats reports probe placement and pruning counts.
type ProbeGridStats struct {
	Candidates   int `json:"candidates"`
	PrunedInside int `json:"prunedInside"`
	FloorSnapped int `json:"floorSnapped"`
	BakedProbes  int `json:"bakedProbes"`
	SceneTris    int `json:"sceneTris"`
	SceneLights  int `json:"sceneLights"`
}

// ProbeGridData is the engine-ready baked 3D GI light-probe grid JSON payload.
type ProbeGridData struct {
	Bounds  Box            `json:"bounds"`
	Spacing float64        `json:"spacing"`
	Grid    [3]int         `json:"grid"`
	Samples int            `json:"samples"`
	Bounces int            `json:"bounces"`
	Stats   ProbeGridStats `json:"stats"`
	Probes  []ProbeSample  `json:"probes"`
}

type probeTri struct {
	normal      [3]float64
	albedo      [3]float64
	emissive    [3]float64
	baseColor   [3]float64
	unlit       bool
	doubleSided bool
}

type probeDirLight struct {
	toLight [3]float64 // unit vector toward the light
	color   [3]float64 // linear RGB * intensity
}

type probePointLight struct {
	pos      [3]float64
	color    [3]float64 // linear RGB * intensity
	lightRng float64
}

type probeSpotLight struct {
	pos      [3]float64
	dir      [3]float64 // unit vector the spot shines along
	color    [3]float64 // linear RGB * intensity
	lightRng float64
	innerCos float64
	outerCos float64
}

type probeLightSet struct {
	ambient [3]float64
	dirs    []probeDirLight
	points  []probePointLight
	spots   []probeSpotLight
}

// probeSH9Basis evaluates the 9 real L2 spherical harmonic basis functions for unit direction (x, y, z).
func probeSH9Basis(x, y, z float64) [9]float64 {
	return [9]float64{
		probeSHBasisC0,
		probeSHBasisC1 * y,
		probeSHBasisC1 * z,
		probeSHBasisC1 * x,
		probeSHBasisC2 * x * y,
		probeSHBasisC2 * y * z,
		probeSHBasisC3 * (3.0*z*z - 1.0),
		probeSHBasisC2 * x * z,
		probeSHBasisC4 * (x*x - y*y),
	}
}

// EvaluateProbeSH9 evaluates cosine-weighted diffuse irradiance E(dir) from a probe's L2 SH9 coefficients.
func EvaluateProbeSH9(sh [9][3]float32, dir [3]float64) [3]float32 {
	lenSq := dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2]
	if lenSq < 1e-24 {
		return [3]float32{}
	}
	invLen := 1.0 / math.Sqrt(lenSq)
	basis := probeSH9Basis(dir[0]*invLen, dir[1]*invLen, dir[2]*invLen)
	var sum [3]float64
	for k := range 9 {
		bk := basis[k]
		sum[0] += float64(sh[k][0]) * bk
		sum[1] += float64(sh[k][1]) * bk
		sum[2] += float64(sh[k][2]) * bk
	}
	return [3]float32{
		float32(max(0.0, sum[0])),
		float32(max(0.0, sum[1])),
		float32(max(0.0, sum[2])),
	}
}

// closestHit finds the nearest triangle intersected by ray o + t*d for t in (tmin, tmax], skipping skip.
func (b *surfaceBVH) closestHit(o, d [3]float64, tmin, tmax float64, skip int32) (int32, float64, bool) {
	if len(b.nodes) == 0 {
		return -1, 0, false
	}
	inv := reciprocal(d)
	bestT := tmax
	bestTri := int32(-1)
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.nodes[stack[sp]]
		if !surfaceRayBox(o, inv, n.lo, n.hi, tmin, bestT) {
			continue
		}
		if n.left < 0 {
			for _, ti := range b.order[n.start : n.start+n.count] {
				if ti == skip {
					continue
				}
				if t, ok := rayTri(o, d, &b.tris[ti]); ok && t > tmin && t < bestT {
					bestT = t
					bestTri = ti
				}
			}
			continue
		}
		stack[sp], stack[sp+1] = n.right, n.left
		sp += 2
	}
	return bestTri, bestT, bestTri >= 0
}

// BuildProbeGrid places a 3D light-probe grid over sc, prunes probes inside solid geometry,
// and bakes deterministic L2 SH9 diffuse GI with shadow-tested 1-bounce (or multi-bounce) indirect lighting.
func BuildProbeGrid(sc *Scene, opts ProbeGridOptions) (*ProbeGridData, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("scene: nil built scene")
	}
	if opts.Spacing <= 0 && (opts.Grid[0] <= 0 || opts.Grid[1] <= 0 || opts.Grid[2] <= 0) {
		opts.Spacing = DefaultProbeSpacing
	}
	if opts.Samples <= 0 {
		opts.Samples = DefaultProbeSamples
	}
	if opts.Samples > MaxProbeSamples {
		return nil, fmt.Errorf("scene: probe samples %d exceeds maximum %d", opts.Samples, MaxProbeSamples)
	}
	if opts.Bounces < 0 {
		return nil, fmt.Errorf("scene: probe bounces must be >= 0, got %d", opts.Bounces)
	}
	if opts.Bounces > MaxProbeBounces {
		return nil, fmt.Errorf("scene: probe bounces %d exceeds maximum %d", opts.Bounces, MaxProbeBounces)
	}
	if opts.FloorOffset < 0 || math.IsNaN(opts.FloorOffset) || math.IsInf(opts.FloorOffset, 0) {
		return nil, fmt.Errorf("scene: floor offset must be >= 0, got %v", opts.FloorOffset)
	}

	tris, meta, sceneLo, sceneHi := extractProbeGeometry(sc.Built)
	if len(tris) == 0 && (!opts.HasMin || !opts.HasMax) {
		return nil, errors.New("scene: no visible geometry to build a probe grid")
	}

	lo, hi := sceneLo, sceneHi
	if opts.HasMin {
		lo = opts.Min
	}
	if opts.HasMax {
		hi = opts.Max
	}
	for a := range 3 {
		if math.IsNaN(lo[a]) || math.IsInf(lo[a], 0) || math.IsNaN(hi[a]) || math.IsInf(hi[a], 0) {
			return nil, errors.New("scene: probe grid bounds must be finite")
		}
		if lo[a] > hi[a] {
			return nil, fmt.Errorf("scene: probe grid min[%d] (%v) > max[%d] (%v)", a, lo[a], a, hi[a])
		}
	}

	bvh := newSurfaceBVH(tris)
	lights := extractProbeLights(sc.Built, opts.ExtraDirectionalLights)
	skyFn := buildProbeSkySampler(sc.Built, opts.SkySampler)

	gridCounts, spacing := resolveProbeGridCounts(lo, hi, opts)
	if opts.FloorOffset <= 0 {
		total := gridCounts[0] * gridCounts[1] * gridCounts[2]
		if total > MaxProbeGridPoints {
			return nil, fmt.Errorf("scene: probe grid %dx%dx%d (%d probes) exceeds limit %d; increase -spacing",
				gridCounts[0], gridCounts[1], gridCounts[2], total, MaxProbeGridPoints)
		}
	} else {
		cols := gridCounts[0] * gridCounts[2]
		if cols > MaxProbeGridPoints {
			return nil, fmt.Errorf("scene: probe grid columns %dx%d (%d) exceeds limit %d; increase -spacing",
				gridCounts[0], gridCounts[2], cols, MaxProbeGridPoints)
		}
	}

	var (
		candidates   [][3]float64
		floorSnapped int
	)
	if opts.FloorOffset > 0 && len(tris) > 0 {
		candidates = generateFloorSnappedCandidates(lo, hi, gridCounts, opts.FloorOffset, bvh, meta)
		floorSnapped = len(candidates)
	} else {
		candidates = generateVolumeCandidates(lo, hi, gridCounts)
	}

	surviving := make([][3]float64, 0, len(candidates))
	prunedInside := 0
	for _, p := range candidates {
		if opts.PruneInside && len(tris) > 0 && isProbeInsideSolid(p, bvh, meta) {
			prunedInside++
			continue
		}
		surviving = append(surviving, p)
	}

	dirs := fibonacciSphereDirs(opts.Samples)
	basisTable := make([][9]float64, len(dirs))
	for i, d := range dirs {
		basisTable[i] = probeSH9Basis(d[0], d[1], d[2])
	}

	probes := bakeProbeSamples(surviving, dirs, basisTable, bvh, meta, lights, skyFn, opts.Bounces)

	return &ProbeGridData{
		Bounds: Box{
			Min: Vec{round4(lo[0]), round4(lo[1]), round4(lo[2])},
			Max: Vec{round4(hi[0]), round4(hi[1]), round4(hi[2])},
		},
		Spacing: round4(spacing),
		Grid:    gridCounts,
		Samples: opts.Samples,
		Bounces: opts.Bounces,
		Stats: ProbeGridStats{
			Candidates:   len(candidates),
			PrunedInside: prunedInside,
			FloorSnapped: floorSnapped,
			BakedProbes:  len(probes),
			SceneTris:    len(tris),
			SceneLights:  len(lights.dirs) + len(lights.points) + len(lights.spots),
		},
		Probes: probes,
	}, nil
}

func extractProbeGeometry(b *scenemodel.Built) ([][3][3]float64, []probeTri, [3]float64, [3]float64) {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var (
		tris [][3][3]float64
		meta []probeTri
		jm   []math3d.Mat4
	)
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			mesh := p.Mesh
			world := partWorldPositions(d, pi, &jm)
			n := len(world) / 3
			if len(mesh.Indices) >= 3 {
				n = len(mesh.Indices) / 3
			}
			m := p.Material
			base := [3]float64{
				max(0.0, float64(m.BaseColor.X)),
				max(0.0, float64(m.BaseColor.Y)),
				max(0.0, float64(m.BaseColor.Z)),
			}
			diffuseFactor := 1.0 - clampF64Probe(float64(m.Metallic), 0.0, 1.0)
			albedo := [3]float64{
				base[0] * diffuseFactor,
				base[1] * diffuseFactor,
				base[2] * diffuseFactor,
			}
			emissive := [3]float64{
				max(0.0, float64(m.Emissive.X)),
				max(0.0, float64(m.Emissive.Y)),
				max(0.0, float64(m.Emissive.Z)),
			}
			for t := range n {
				i0, i1, i2 := t*3, t*3+1, t*3+2
				if len(mesh.Indices) >= 3 {
					i0, i1, i2 = int(mesh.Indices[t*3]), int(mesh.Indices[t*3+1]), int(mesh.Indices[t*3+2])
				}
				if i0 >= len(world) || i1 >= len(world) || i2 >= len(world) {
					continue
				}
				v0 := [3]float64{float64(world[i0].X), float64(world[i0].Y), float64(world[i0].Z)}
				v1 := [3]float64{float64(world[i1].X), float64(world[i1].Y), float64(world[i1].Z)}
				v2 := [3]float64{float64(world[i2].X), float64(world[i2].Y), float64(world[i2].Z)}
				cr := cross3(sub3(v1, v0), sub3(v2, v0))
				lenSq := dot3(cr, cr)
				if lenSq < 1e-18 {
					continue
				}
				invL := 1.0 / math.Sqrt(lenSq)
				nrm := [3]float64{cr[0] * invL, cr[1] * invL, cr[2] * invL}
				tris = append(tris, [3][3]float64{v0, v1, v2})
				meta = append(meta, probeTri{
					normal:      nrm,
					albedo:      albedo,
					emissive:    emissive,
					baseColor:   base,
					unlit:       m.Unlit,
					doubleSided: m.DoubleSided,
				})
				for _, v := range [3][3]float64{v0, v1, v2} {
					for a := range 3 {
						lo[a] = math.Min(lo[a], v[a])
						hi[a] = math.Max(hi[a], v[a])
					}
				}
			}
		}
	}
	if len(tris) == 0 {
		return nil, nil, [3]float64{}, [3]float64{}
	}
	return tris, meta, lo, hi
}

func extractProbeLights(b *scenemodel.Built, extraDirs []ProbeDirectionalLight) probeLightSet {
	var ls probeLightSet
	rig, local := b.SceneLights()
	if rig.Ambient.Intensity > 0 {
		ai := float64(rig.Ambient.Intensity)
		ls.ambient = [3]float64{
			max(0.0, float64(rig.Ambient.Color.X)*ai),
			max(0.0, float64(rig.Ambient.Color.Y)*ai),
			max(0.0, float64(rig.Ambient.Color.Z)*ai),
		}
	}
	for _, dl := range rig.Directional {
		if dl.Intensity <= 0 {
			continue
		}
		dir := [3]float64{-float64(dl.Direction.X), -float64(dl.Direction.Y), -float64(dl.Direction.Z)}
		nrm, ok := normalize3Probe(dir)
		if !ok {
			continue
		}
		inten := float64(dl.Intensity)
		ls.dirs = append(ls.dirs, probeDirLight{
			toLight: nrm,
			color: [3]float64{
				max(0.0, float64(dl.Color.X)*inten),
				max(0.0, float64(dl.Color.Y)*inten),
				max(0.0, float64(dl.Color.Z)*inten),
			},
		})
	}
	for _, dl := range extraDirs {
		if dl.Intensity <= 0 {
			continue
		}
		dir := [3]float64{-dl.Direction[0], -dl.Direction[1], -dl.Direction[2]}
		nrm, ok := normalize3Probe(dir)
		if !ok {
			continue
		}
		ls.dirs = append(ls.dirs, probeDirLight{
			toLight: nrm,
			color: [3]float64{
				max(0.0, dl.Color[0]*dl.Intensity),
				max(0.0, dl.Color[1]*dl.Intensity),
				max(0.0, dl.Color[2]*dl.Intensity),
			},
		})
	}
	for _, pl := range rig.Point {
		if pl.Intensity <= 0 {
			continue
		}
		inten := float64(pl.Intensity)
		ls.points = append(ls.points, probePointLight{
			pos: [3]float64{float64(pl.Position.X), float64(pl.Position.Y), float64(pl.Position.Z)},
			color: [3]float64{
				max(0.0, float64(pl.Color.X)*inten),
				max(0.0, float64(pl.Color.Y)*inten),
				max(0.0, float64(pl.Color.Z)*inten),
			},
			lightRng: max(0.0, float64(pl.Range)),
		})
	}
	for _, sl := range rig.Spot {
		if sl.Intensity <= 0 {
			continue
		}
		dir, ok := normalize3Probe([3]float64{float64(sl.Direction.X), float64(sl.Direction.Y), float64(sl.Direction.Z)})
		if !ok {
			continue
		}
		inten := float64(sl.Intensity)
		ls.spots = append(ls.spots, probeSpotLight{
			pos: [3]float64{float64(sl.Position.X), float64(sl.Position.Y), float64(sl.Position.Z)},
			dir: dir,
			color: [3]float64{
				max(0.0, float64(sl.Color.X)*inten),
				max(0.0, float64(sl.Color.Y)*inten),
				max(0.0, float64(sl.Color.Z)*inten),
			},
			lightRng: max(0.0, float64(sl.Range)),
			innerCos: math.Cos(float64(sl.InnerConeAngle)),
			outerCos: math.Cos(float64(sl.OuterConeAngle)),
		})
	}
	// Local cluster lights cover additional lights beyond the primary rig slots.
	// SceneLights puts all point/spot lights into local as well as the first N into rig,
	// so only include local entries when rig is empty or deduplicated by position.
	for _, cl := range local {
		if cl.Intensity <= 0 {
			continue
		}
		pos := [3]float64{float64(cl.Position.X), float64(cl.Position.Y), float64(cl.Position.Z)}
		inten := float64(cl.Intensity)
		col := [3]float64{
			max(0.0, float64(cl.Color.X)*inten),
			max(0.0, float64(cl.Color.Y)*inten),
			max(0.0, float64(cl.Color.Z)*inten),
		}
		switch cl.Kind {
		case render3d.ClusterLightPoint:
			if !hasPointLightNear(ls.points, pos) {
				ls.points = append(ls.points, probePointLight{
					pos:      pos,
					color:    col,
					lightRng: max(0.0, float64(cl.Range)),
				})
			}
		case render3d.ClusterLightSpot:
			if !hasSpotLightNear(ls.spots, pos) {
				dir, ok := normalize3Probe([3]float64{float64(cl.Direction.X), float64(cl.Direction.Y), float64(cl.Direction.Z)})
				if !ok {
					dir = [3]float64{0, -1, 0}
				}
				ls.spots = append(ls.spots, probeSpotLight{
					pos:      pos,
					dir:      dir,
					color:    col,
					lightRng: max(0.0, float64(cl.Range)),
					innerCos: float64(cl.InnerConeCos),
					outerCos: float64(cl.OuterConeCos),
				})
			}
		}
	}
	return ls
}

func hasPointLightNear(list []probePointLight, pos [3]float64) bool {
	for _, l := range list {
		d := sub3(l.pos, pos)
		if dot3(d, d) < 1e-8 {
			return true
		}
	}
	return false
}

func hasSpotLightNear(list []probeSpotLight, pos [3]float64) bool {
	for _, l := range list {
		d := sub3(l.pos, pos)
		if dot3(d, d) < 1e-8 {
			return true
		}
	}
	return false
}

func buildProbeSkySampler(b *scenemodel.Built, override func([3]float64) [3]float64) func([3]float64) [3]float64 {
	if override != nil {
		return override
	}
	env := b.Environment
	if env.SkyCubemap != nil {
		cm := env.SkyCubemap
		return func(dir [3]float64) [3]float64 {
			c := cm.Sample(math3d.Vec3{X: float32(dir[0]), Y: float32(dir[1]), Z: float32(dir[2])})
			return [3]float64{max(0.0, float64(c[0])), max(0.0, float64(c[1])), max(0.0, float64(c[2]))}
		}
	}
	if env.Present {
		if env.SkyKind == sceneformat.SkyColor {
			c := [3]float64{
				max(0.0, float64(env.SkyColor.X)),
				max(0.0, float64(env.SkyColor.Y)),
				max(0.0, float64(env.SkyColor.Z)),
			}
			return func([3]float64) [3]float64 { return c }
		}
		if env.Ambient.Intensity > 0 {
			ai := float64(env.Ambient.Intensity)
			c := [3]float64{
				max(0.0, float64(env.Ambient.Color.X)*ai),
				max(0.0, float64(env.Ambient.Color.Y)*ai),
				max(0.0, float64(env.Ambient.Color.Z)*ai),
			}
			return func([3]float64) [3]float64 { return c }
		}
		return func([3]float64) [3]float64 { return [3]float64{} }
	}
	// Standalone models (.glb/.obj) have no authored environment section; provide a neutral outdoor sky gradient.
	return func(dir [3]float64) [3]float64 {
		y := clampF64Probe(dir[1], -1.0, 1.0)
		if y >= 0 {
			t := math.Pow(y, 0.6)
			return [3]float64{
				0.72*(1-t) + 0.35*t,
				0.78*(1-t) + 0.52*t,
				0.85*(1-t) + 0.82*t,
			}
		}
		t := -y
		return [3]float64{
			0.22*(1-t) + 0.12*t,
			0.20*(1-t) + 0.11*t,
			0.18*(1-t) + 0.10*t,
		}
	}
}

func resolveProbeGridCounts(lo, hi [3]float64, opts ProbeGridOptions) ([3]int, float64) {
	if opts.Grid[0] > 0 && opts.Grid[1] > 0 && opts.Grid[2] > 0 {
		var sumStep float64
		for a := range 3 {
			sumStep += (hi[a] - lo[a]) / float64(opts.Grid[a])
		}
		return opts.Grid, sumStep / 3.0
	}
	spacing := opts.Spacing
	if spacing <= 0 {
		spacing = DefaultProbeSpacing
	}
	var counts [3]int
	for a := range 3 {
		span := hi[a] - lo[a]
		if span <= 1e-6 {
			counts[a] = 1
		} else {
			counts[a] = max(1, int(math.Ceil(span/spacing)))
		}
	}
	return counts, spacing
}

func generateVolumeCandidates(lo, hi [3]float64, counts [3]int) [][3]float64 {
	out := make([][3]float64, 0, counts[0]*counts[1]*counts[2])
	axisCoord := func(a, i int) float64 {
		span := hi[a] - lo[a]
		if counts[a] <= 1 || span <= 1e-6 {
			return 0.5 * (lo[a] + hi[a])
		}
		step := span / float64(counts[a])
		return lo[a] + (float64(i)+0.5)*step
	}
	for iy := range counts[1] {
		y := axisCoord(1, iy)
		for iz := range counts[2] {
			z := axisCoord(2, iz)
			for ix := range counts[0] {
				x := axisCoord(0, ix)
				out = append(out, [3]float64{x, y, z})
			}
		}
	}
	return out
}

// generateFloorSnappedCandidates casts vertical rays down each (X, Z) column to find walkable floors
// and places probes at floorY + floorOffset when headroom is unobstructed.
func generateFloorSnappedCandidates(lo, hi [3]float64, counts [3]int, floorOffset float64, bvh *surfaceBVH, meta []probeTri) [][3]float64 {
	axisCoord := func(a, i int) float64 {
		span := hi[a] - lo[a]
		if counts[a] <= 1 || span <= 1e-6 {
			return 0.5 * (lo[a] + hi[a])
		}
		step := span / float64(counts[a])
		return lo[a] + (float64(i)+0.5)*step
	}
	down := [3]float64{0, -1, 0}
	up := [3]float64{0, 1, 0}
	var out [][3]float64
	for iz := range counts[2] {
		z := axisCoord(2, iz)
		for ix := range counts[0] {
			x := axisCoord(0, ix)
			var floors []float64
			curY := hi[1] + 0.25
			minY := lo[1] - 0.25
			for steps := 0; steps < 64 && curY > minY; steps++ {
				ti, t, ok := bvh.closestHit([3]float64{x, curY, z}, down, 1e-4, curY-minY, -1)
				if !ok {
					break
				}
				hitY := curY - t
				n := meta[ti].normal
				if n[1] >= 0.5 || (meta[ti].doubleSided && math.Abs(n[1]) >= 0.5) {
					dup := false
					for _, prev := range floors {
						if math.Abs(prev-hitY) < 0.25 {
							dup = true
							break
						}
					}
					if !dup {
						// Verify no ceiling blocks the space between the floor and the probe offset.
						if !bvh.anyHit([3]float64{x, hitY + 1e-3, z}, up, 1e-4, floorOffset, ti) {
							floors = append(floors, hitY)
						}
					}
				}
				curY = hitY - 2e-3
			}
			slices.Sort(floors)
			for _, fy := range floors {
				out = append(out, [3]float64{x, fy + floorOffset, z})
			}
		}
	}
	return out
}

// pruneDirs holds 14 deterministic unit rays (6 cardinal axes + 8 octant diagonals) for solid-interior detection.
var pruneDirs = func() [14][3]float64 {
	d := 1.0 / math.Sqrt(3.0)
	return [14][3]float64{
		{1, 0, 0}, {-1, 0, 0},
		{0, 1, 0}, {0, -1, 0},
		{0, 0, 1}, {0, 0, -1},
		{d, d, d}, {d, d, -d}, {d, -d, d}, {d, -d, -d},
		{-d, d, d}, {-d, d, -d}, {-d, -d, d}, {-d, -d, -d},
	}
}()

// isProbeInsideSolid reports whether p is buried inside a closed solid mesh or directly beneath terrain.
func isProbeInsideSolid(p [3]float64, bvh *surfaceBVH, meta []probeTri) bool {
	backfaceHits := 0
	totalHits := 0
	oddParity := 0
	upBackface := false
	downHit := false

	for i, d := range pruneDirs {
		ti, _, ok := bvh.closestHit(p, d, 1e-4, math.Inf(1), -1)
		if !ok {
			continue
		}
		totalHits++
		if i == 3 { // -Y
			downHit = true
		}
		tri := meta[ti]
		if !tri.doubleSided && dot3(d, tri.normal) > 1e-4 {
			backfaceHits++
			if i == 2 && tri.normal[1] > 0.5 { // +Y hitting underside of upward-facing floor/terrain
				upBackface = true
			}
		}
		if bvh.crossings(p, d)%2 == 1 {
			oddParity++
		}
	}

	// Beneath single-sided terrain or floor with nothing underneath.
	if upBackface && !downHit {
		return true
	}
	// Inside a closed solid wall/box/pillar: majority of rays hit backfaces.
	if totalHits >= 10 && backfaceHits*4 >= totalHits*3 {
		return true
	}
	if backfaceHits >= 7 && oddParity >= 7 {
		return true
	}
	return false
}

// fibonacciSphereDirs returns n deterministic unit vectors distributed uniformly over the unit sphere.
func fibonacciSphereDirs(n int) [][3]float64 {
	goldenAngle := math.Pi * (3.0 - math.Sqrt(5.0))
	dirs := make([][3]float64, n)
	invN := 1.0 / float64(n)
	for i := range n {
		y := 1.0 - 2.0*(float64(i)+0.5)*invN
		r := math.Sqrt(max(0.0, 1.0-y*y))
		phi := goldenAngle * float64(i)
		dirs[i] = [3]float64{math.Cos(phi) * r, y, math.Sin(phi) * r}
	}
	return dirs
}

func bakeProbeSamples(
	positions [][3]float64,
	dirs [][3]float64,
	basisTable [][9]float64,
	bvh *surfaceBVH,
	meta []probeTri,
	lights probeLightSet,
	skyFn func([3]float64) [3]float64,
	bounces int,
) []ProbeSample {
	probes := make([]ProbeSample, len(positions))
	if len(positions) == 0 {
		return probes
	}

	dOmega := (4.0 * math.Pi) / float64(len(dirs))
	invPi := 1.0 / math.Pi

	runPass := func(prevProbes []ProbeSample) {
		parallelProbes(len(positions), func(start, end int) {
			for pi := start; pi < end; pi++ {
				pos := positions[pi]
				var acc [9][3]float64
				skyHits := 0

				for di, dir := range dirs {
					ti, t, hit := bvh.closestHit(pos, dir, 1e-4, math.Inf(1), -1)
					var rad [3]float64
					if !hit {
						skyHits++
						rad = skyFn(dir)
					} else {
						tri := meta[ti]
						if tri.unlit {
							rad = tri.baseColor
						} else {
							rad = tri.emissive
							if bounces > 0 {
								hitPos := [3]float64{
									pos[0] + dir[0]*t,
									pos[1] + dir[1]*t,
									pos[2] + dir[2]*t,
								}
								nrm := tri.normal
								if dot3(dir, nrm) > 0 {
									nrm = [3]float64{-nrm[0], -nrm[1], -nrm[2]}
								}
								directIrr := evalDirectIrradiance(hitPos, nrm, ti, bvh, lights)
								var indirectIrr [3]float64
								if prevProbes != nil {
									if nearSH, ok := sampleNearestProbeSH(prevProbes, hitPos); ok {
										irr := EvaluateProbeSH9(nearSH, nrm)
										indirectIrr = [3]float64{float64(irr[0]), float64(irr[1]), float64(irr[2])}
									}
								}
								for c := range 3 {
									rad[c] += tri.albedo[c] * ((directIrr[c]+indirectIrr[c])*invPi + lights.ambient[c])
								}
							}
						}
					}

					basis := basisTable[di]
					for k := range 9 {
						wb := basis[k] * dOmega
						acc[k][0] += rad[0] * wb
						acc[k][1] += rad[1] * wb
						acc[k][2] += rad[2] * wb
					}
				}

				var sh [9][3]float32
				for k := range 9 {
					w := probeSHCosineWeights[k]
					sh[k][0] = float32(acc[k][0] * w)
					sh[k][1] = float32(acc[k][1] * w)
					sh[k][2] = float32(acc[k][2] * w)
				}
				probes[pi] = ProbeSample{
					Pos:           [3]float64{round4(pos[0]), round4(pos[1]), round4(pos[2])},
					SH9:           sh,
					SkyVisibility: round4(float64(skyHits) / float64(len(dirs))),
				}
			}
		})
	}

	// Pass 1: sky + emissive + 1-bounce direct lit albedo.
	runPass(nil)

	// Optional multi-bounce probe-to-probe radiosity for bounces >= 2.
	for b := 2; b <= bounces; b++ {
		prev := make([]ProbeSample, len(probes))
		copy(prev, probes)
		runPass(prev)
	}

	return probes
}

func evalDirectIrradiance(hitPos, nrm [3]float64, hitTri int32, bvh *surfaceBVH, lights probeLightSet) [3]float64 {
	var irr [3]float64
	shadowOrig := [3]float64{
		hitPos[0] + nrm[0]*1e-3,
		hitPos[1] + nrm[1]*1e-3,
		hitPos[2] + nrm[2]*1e-3,
	}

	for _, dl := range lights.dirs {
		ndotl := dot3(nrm, dl.toLight)
		if ndotl <= 0 {
			continue
		}
		if bvh.anyHit(shadowOrig, dl.toLight, 1e-4, math.Inf(1), hitTri) {
			continue
		}
		irr[0] += dl.color[0] * ndotl
		irr[1] += dl.color[1] * ndotl
		irr[2] += dl.color[2] * ndotl
	}

	for _, pl := range lights.points {
		toL := sub3(pl.pos, hitPos)
		distSq := dot3(toL, toL)
		if distSq < 1e-12 {
			continue
		}
		dist := math.Sqrt(distSq)
		if pl.lightRng > 0 && dist >= pl.lightRng {
			continue
		}
		invD := 1.0 / dist
		lDir := [3]float64{toL[0] * invD, toL[1] * invD, toL[2] * invD}
		ndotl := dot3(nrm, lDir)
		if ndotl <= 0 {
			continue
		}
		if bvh.anyHit(shadowOrig, lDir, 1e-4, max(1e-4, dist-2e-3), hitTri) {
			continue
		}
		atten := pointAttenuationProbe(dist, distSq, pl.lightRng)
		w := atten * ndotl
		irr[0] += pl.color[0] * w
		irr[1] += pl.color[1] * w
		irr[2] += pl.color[2] * w
	}

	for _, sl := range lights.spots {
		toL := sub3(sl.pos, hitPos)
		distSq := dot3(toL, toL)
		if distSq < 1e-12 {
			continue
		}
		dist := math.Sqrt(distSq)
		if sl.lightRng > 0 && dist >= sl.lightRng {
			continue
		}
		invD := 1.0 / dist
		lDir := [3]float64{toL[0] * invD, toL[1] * invD, toL[2] * invD}
		ndotl := dot3(nrm, lDir)
		if ndotl <= 0 {
			continue
		}
		// Light travels along sl.dir, so angle from cone axis uses -lDir.
		cosTheta := -(lDir[0]*sl.dir[0] + lDir[1]*sl.dir[1] + lDir[2]*sl.dir[2])
		if cosTheta <= sl.outerCos {
			continue
		}
		cone := 1.0
		if cosTheta < sl.innerCos {
			denom := max(1e-6, sl.innerCos-sl.outerCos)
			t := clampF64Probe((cosTheta-sl.outerCos)/denom, 0.0, 1.0)
			cone = t * t
		}
		if bvh.anyHit(shadowOrig, lDir, 1e-4, max(1e-4, dist-2e-3), hitTri) {
			continue
		}
		atten := pointAttenuationProbe(dist, distSq, sl.lightRng) * cone
		w := atten * ndotl
		irr[0] += sl.color[0] * w
		irr[1] += sl.color[1] * w
		irr[2] += sl.color[2] * w
	}

	return irr
}

func pointAttenuationProbe(dist, distSq, lightRng float64) float64 {
	invDistSq := 1.0 / max(distSq, 1e-4)
	if lightRng <= 0 {
		return invDistSq
	}
	ratio := dist / lightRng
	r4 := ratio * ratio * ratio * ratio
	w := clampF64Probe(1.0-r4, 0.0, 1.0)
	return w * w * invDistSq
}

func sampleNearestProbeSH(probes []ProbeSample, pos [3]float64) ([9][3]float32, bool) {
	if len(probes) == 0 {
		return [9][3]float32{}, false
	}
	bestIdx := 0
	bestDistSq := math.Inf(1)
	for i := range probes {
		d := sub3(probes[i].Pos, pos)
		dsq := dot3(d, d)
		if dsq < bestDistSq {
			bestDistSq = dsq
			bestIdx = i
		}
	}
	return probes[bestIdx].SH9, true
}

func parallelProbes(n int, fn func(start, end int)) {
	workers := runtime.GOMAXPROCS(0)
	if workers <= 1 || n < 16 {
		fn(0, n)
		return
	}
	if workers > n {
		workers = n
	}
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := range workers {
		s := (w * n) / workers
		e := ((w + 1) * n) / workers
		go func(start, end int) {
			defer wg.Done()
			fn(start, end)
		}(s, e)
	}
	wg.Wait()
}

// BuildProbeGridDebugScene builds a single-mesh unlit scene placing small SH9-shaded spheres
// at every probe location in grid. Each vertex stores tone-mapped directional SH9 irradiance in COLOR_0.
func BuildProbeGridDebugScene(grid *ProbeGridData, radius float64) (*Scene, error) {
	if grid == nil {
		return nil, errors.New("scene: nil probe grid")
	}
	if len(grid.Probes) == 0 {
		return nil, errors.New("scene: probe grid has no probes to export")
	}
	if radius <= 0 {
		radius = clampF64Probe(grid.Spacing*0.12, 0.08, 0.35)
	}

	const segs = 12
	const rings = 8
	unitPos, unitNrm, unitIdx := buildUnitSphere(segs, rings)

	vPerSphere := len(unitPos)
	iPerSphere := len(unitIdx)
	positions := make([]math3d.Vec3, 0, len(grid.Probes)*vPerSphere)
	normals := make([]math3d.Vec3, 0, len(grid.Probes)*vPerSphere)
	colors := make([]math3d.Vec4, 0, len(grid.Probes)*vPerSphere)
	indices := make([]uint32, 0, len(grid.Probes)*iPerSphere)

	const invPi = 1.0 / math.Pi
	for _, pr := range grid.Probes {
		base := uint32(len(positions))
		cx, cy, cz := float32(pr.Pos[0]), float32(pr.Pos[1]), float32(pr.Pos[2])
		r := float32(radius)
		for vi := range vPerSphere {
			up := unitPos[vi]
			un := unitNrm[vi]
			positions = append(positions, math3d.Vec3{
				X: cx + up.X*r,
				Y: cy + up.Y*r,
				Z: cz + up.Z*r,
			})
			normals = append(normals, un)

			// Evaluate directional diffuse SH9 radiance E(n)/pi and apply soft Reinhard compression
			// so HDR probes remain visually legible in any glTF viewer.
			irr := EvaluateProbeSH9(pr.SH9, [3]float64{float64(un.X), float64(un.Y), float64(un.Z)})
			lr := max(0.0, float64(irr[0])*invPi)
			lg := max(0.0, float64(irr[1])*invPi)
			lb := max(0.0, float64(irr[2])*invPi)
			colors = append(colors, math3d.Vec4{
				X: float32(lr / (1.0 + lr)),
				Y: float32(lg / (1.0 + lg)),
				Z: float32(lb / (1.0 + lb)),
				W: 1.0,
			})
		}
		for _, idx := range unitIdx {
			indices = append(indices, base+idx)
		}
	}

	part := scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions:    positions,
			Normals:      normals,
			Indices:      indices,
			LinearColors: colors,
		},
		VertexColors: colors,
		MeshID:       1,
		MaterialID:   1,
		Material: scenemodel.Material{
			Name:      "probe_grid_sh9",
			BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
			Roughness: 1.0,
			Unlit:     true,
		},
	}

	root := scene3d.NewNode("main")
	probeNode := scene3d.NewNode("light_probes")
	if err := root.AddChild(probeNode); err != nil {
		return nil, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"light_probes": probeNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   probeNode,
			Object: "light_probes",
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &Scene{
		Path:          "probes.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: "probe_grid_sh9"},
	}, nil
}

// EncodeProbeGridGLB encodes grid as a visual debug .glb containing SH9-tinted spheres at every probe position.
func EncodeProbeGridGLB(grid *ProbeGridData, radius float64) ([]byte, error) {
	sc, err := BuildProbeGridDebugScene(grid, radius)
	if err != nil {
		return nil, err
	}
	return EncodeGLBFull(sc.Built, nil)
}

func buildUnitSphere(segs, rings int) ([]math3d.Vec3, []math3d.Vec3, []uint32) {
	positions := make([]math3d.Vec3, 0, (rings+1)*(segs+1))
	normals := make([]math3d.Vec3, 0, (rings+1)*(segs+1))
	for r := 0; r <= rings; r++ {
		theta := float64(r) * math.Pi / float64(rings)
		sinT := math.Sin(theta)
		cosT := math.Cos(theta)
		for s := 0; s <= segs; s++ {
			phi := float64(s) * 2.0 * math.Pi / float64(segs)
			x := float32(sinT * math.Cos(phi))
			y := float32(cosT)
			z := float32(sinT * math.Sin(phi))
			v := math3d.Vec3{X: x, Y: y, Z: z}
			positions = append(positions, v)
			normals = append(normals, v)
		}
	}
	stride := uint32(segs + 1)
	indices := make([]uint32, 0, rings*segs*6)
	for r := range rings {
		for s := range segs {
			i0 := uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if r > 0 {
				indices = append(indices, i0, i1, i2)
			}
			if r < rings-1 {
				indices = append(indices, i1, i3, i2)
			}
		}
	}
	return positions, normals, indices
}

func normalize3Probe(v [3]float64) ([3]float64, bool) {
	lenSq := dot3(v, v)
	if lenSq < 1e-24 {
		return [3]float64{}, false
	}
	inv := 1.0 / math.Sqrt(lenSq)
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func clampF64Probe(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
