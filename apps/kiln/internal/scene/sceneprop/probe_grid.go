package sceneprop

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuildProbeGrid places a 3D light-probe grid over sc, prunes probes inside solid geometry,
// and bakes deterministic L2 SH9 diffuse GI with shadow-tested 1-bounce (or multi-bounce) indirect lighting.
func BuildProbeGrid(sc *sceneclothedit1.Scene, opts scenepyramid.ProbeGridOptions) (*scenepyramid.ProbeGridData, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("scene: nil built scene")
	}
	if opts.Spacing <= 0 && (opts.Grid[0] <= 0 || opts.Grid[1] <= 0 || opts.Grid[2] <= 0) {
		opts.Spacing = scenepyramid.DefaultProbeSpacing
	}
	if opts.Samples <= 0 {
		opts.Samples = scenepyramid.DefaultProbeSamples
	}
	if opts.Samples > scenepyramid.MaxProbeSamples {
		return nil, fmt.Errorf("scene: probe samples %d exceeds maximum %d", opts.Samples, scenepyramid.MaxProbeSamples)
	}
	if opts.Bounces < 0 {
		return nil, fmt.Errorf("scene: probe bounces must be >= 0, got %d", opts.Bounces)
	}
	if opts.Bounces > scenepyramid.MaxProbeBounces {
		return nil, fmt.Errorf("scene: probe bounces %d exceeds maximum %d", opts.Bounces, scenepyramid.MaxProbeBounces)
	}
	if opts.FloorOffset < 0 || math.IsNaN(opts.FloorOffset) || math.IsInf(opts.FloorOffset, 0) {
		return nil, fmt.Errorf("scene: floor offset must be >= 0, got %v", opts.FloorOffset)
	}

	tris, meta, sceneLo, sceneHi := scenepyramid.ExtractProbeGeometry(sc.Built)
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

	bvh := scenecore8.NewSurfaceBVH(tris)
	lights := scenepyramid.ExtractProbeLights(sc.Built, opts.ExtraDirectionalLights)
	skyFn := scenepyramid.BuildProbeSkySampler(sc.Built, opts.SkySampler)

	gridCounts, spacing := scenepyramid.ResolveProbeGridCounts(lo, hi, opts)
	if opts.FloorOffset <= 0 {
		total := gridCounts[0] * gridCounts[1] * gridCounts[2]
		if total > scenepyramid.MaxProbeGridPoints {
			return nil, fmt.Errorf("scene: probe grid %dx%dx%d (%d probes) exceeds limit %d; increase -spacing",
				gridCounts[0], gridCounts[1], gridCounts[2], total, scenepyramid.MaxProbeGridPoints)
		}
	} else {
		cols := gridCounts[0] * gridCounts[2]
		if cols > scenepyramid.MaxProbeGridPoints {
			return nil, fmt.Errorf("scene: probe grid columns %dx%d (%d) exceeds limit %d; increase -spacing",
				gridCounts[0], gridCounts[2], cols, scenepyramid.MaxProbeGridPoints)
		}
	}

	var (
		candidates   [][3]float64
		floorSnapped int
	)
	if opts.FloorOffset > 0 && len(tris) > 0 {
		candidates = scenepyramid.GenerateFloorSnappedCandidates(lo, hi, gridCounts, opts.FloorOffset, bvh, meta)
		floorSnapped = len(candidates)
	} else {
		candidates = scenepyramid.GenerateVolumeCandidates(lo, hi, gridCounts)
	}

	surviving := make([][3]float64, 0, len(candidates))
	prunedInside := 0
	for _, p := range candidates {
		if opts.PruneInside && len(tris) > 0 && scenepyramid.IsProbeInsideSolid(p, bvh, meta) {
			prunedInside++
			continue
		}
		surviving = append(surviving, p)
	}

	dirs := scenepyramid.FibonacciSphereDirs(opts.Samples)
	basisTable := make([][9]float64, len(dirs))
	for i, d := range dirs {
		basisTable[i] = scenepyramid.ProbeSH9Basis(d[0], d[1], d[2])
	}

	probes := scenepyramid.BakeProbeSamples(surviving, dirs, basisTable, bvh, meta, lights, skyFn, opts.Bounces)

	return &scenepyramid.ProbeGridData{
		Bounds: scenecore4.Box{
			Min: scenecore2.Vec{scenescatter.Round4(lo[0]), scenescatter.Round4(lo[1]), scenescatter.Round4(lo[2])},
			Max: scenecore2.Vec{scenescatter.Round4(hi[0]), scenescatter.Round4(hi[1]), scenescatter.Round4(hi[2])},
		},
		Spacing: scenescatter.Round4(spacing),
		Grid:    gridCounts,
		Samples: opts.Samples,
		Bounces: opts.Bounces,
		Stats: scenepyramid.ProbeGridStats{
			Candidates:   len(candidates),
			PrunedInside: prunedInside,
			FloorSnapped: floorSnapped,
			BakedProbes:  len(probes),
			SceneTris:    len(tris),
			SceneLights:  len(lights.Dirs) + len(lights.Points) + len(lights.Spots),
		},
		Probes: probes,
	}, nil
}

// BuildProbeGridDebugScene builds a single-mesh unlit scene placing small SH9-shaded spheres
// at every probe location in grid. Each vertex stores tone-mapped directional SH9 irradiance in COLOR_0.
func BuildProbeGridDebugScene(grid *scenepyramid.ProbeGridData, radius float64) (*sceneclothedit1.Scene, error) {
	if grid == nil {
		return nil, errors.New("scene: nil probe grid")
	}
	if len(grid.Probes) == 0 {
		return nil, errors.New("scene: probe grid has no probes to export")
	}
	if radius <= 0 {
		radius = scenepyramid.ClampF64Probe(grid.Spacing*0.12, 0.08, 0.35)
	}

	const segs = 12
	const rings = 8
	unitPos, unitNrm, unitIdx := scenepyramid.BuildUnitSphere(segs, rings)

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
			irr := scenepyramid.EvaluateProbeSH9(pr.SH9, [3]float64{float64(un.X), float64(un.Y), float64(un.Z)})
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
	return &sceneclothedit1.Scene{
		Path:          "probes.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: "probe_grid_sh9"},
	}, nil
}

// EncodeProbeGridGLB encodes grid as a visual debug .glb containing SH9-tinted spheres at every probe position.
func EncodeProbeGridGLB(grid *scenepyramid.ProbeGridData, radius float64) ([]byte, error) {
	sc, err := BuildProbeGridDebugScene(grid, radius)
	if err != nil {
		return nil, err
	}
	return sceneexportglb.EncodeGLBFull(sc.Built, nil)
}
