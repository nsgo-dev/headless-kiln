package scenevertex

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// RoadMaskAttribute is the custom vertex attribute (glTF `_ROAD_MASK`, four floats) on the surfaces kiln road and kiln roadnet build, holding the cross-section mask a game's road shader reads: R runs from 1 at the centre to 0 at the edge, G marks the curb and shoulder, A fades the outer edge.
const RoadMaskAttribute = "_ROAD_MASK"

// RoadOptions configures terrain-conforming spline road, path, or river generation
// and optional terrain corridor carving.
type RoadOptions struct {
	Name           string                  // mesh and node name (default "road")
	Mode           scenewaterbody.RoadMode // road|path|river (default road)
	Points         [][3]float64            // 3D or 2D (y=0) Catmull-Rom control points
	Closed         bool                    // close the spline into a seamless loop
	Terrain        *sceneclothedit1.Scene  // optional terrain scene for vertical projection and/or corridor carving
	Segments       int                     // uniform arc-length segments (0 = auto-spaced every 0.5m)
	Width          float64                 // main surface width in metres (default 4.0)
	Shoulder       *float64                // shoulder width per side in metres (nil = mode default)
	CurbHeight     *float64                // raised curb height in metres (nil = 0.12 for road, 0 for path/river)
	Lift           *float64                // vertical offset above terrain in metres (nil = 0.03)
	SmoothGrade    *int                    // longitudinal elevation smoothing iterations (nil = 4)
	UVScale        float64                 // V tiling scale multiplier on arcLen/width (default 1.0)
	Color          string                  // optional sRGB #rrggbb base color override
	Roughness      *float64                // optional material roughness override in [0, 1]
	CarveTerrain   bool                    // produce a carved/flattened copy of Terrain
	BlendWidth     *float64                // smoothstep corridor blend width in metres (nil = 2.0)
	CarveDepth     *float64                // vertical recess below smoothed road elevation (nil = 0 for road/path, 0.8 for river)
	IncludeTerrain bool                    // combine carved terrain + road in the returned Scene
}

// RoadResult holds the generated road scene (or combined carved terrain + road scene),
// the standalone carved terrain scene when requested, and summary stats.
type RoadResult struct {
	Scene         *sceneclothedit1.Scene
	CarvedTerrain *sceneclothedit1.Scene
	Stats         scenewaterbody.RoadStats
}

type normalizedRoadOptions struct {
	name           string
	mode           scenewaterbody.RoadMode
	points         [][3]float64
	closed         bool
	terrain        *sceneclothedit1.Scene
	segments       int
	width          float64
	shoulder       float64
	curbHeight     float64
	lift           float64
	smoothGrade    int
	uvScale        float64
	color          string
	roughness      float64
	carveTerrain   bool
	blendWidth     float64
	carveDepth     float64
	includeTerrain bool
}

// BuildTerrainRoad builds a terrain-conforming Catmull-Rom spline road, path, or river ribbon with exact world-scale arc-length UV0, glTF tangents, and its cross-section mask in the RoadMaskAttribute custom attribute rather than COLOR_0, and optionally carves/flattens a smooth corridor into the input terrain mesh.
func BuildTerrainRoad(opts RoadOptions) (*RoadResult, error) {
	norm, err := normalizeRoadOptions(opts)
	if err != nil {
		return nil, err
	}

	// 1. Uniformly sample the Catmull-Rom spline by arc length.
	samples, err := scenewaterbody.SampleRoadSplineUniform(norm.points, norm.closed, norm.segments)
	if err != nil {
		return nil, err
	}

	// 2. Build terrain surfaceBVH if a terrain mesh is supplied, and project centerline samples vertically.
	var tq *scenewaterbody.TerrainHeightQuery
	terrainHits := 0
	if norm.terrain != nil {
		tq, err = buildTerrainHeightQuery(norm.terrain)
		if err != nil {
			return nil, err
		}
		for i := range samples {
			if y, ok := tq.SampleY(samples[i].Pos[0], samples[i].Pos[2]); ok {
				samples[i].Pos[1] = y
				samples[i].RawY = y
				samples[i].TerrainY = y
				samples[i].HasHit = true
				terrainHits++
			} else {
				samples[i].RawY = samples[i].Pos[1]
			}
		}
		if norm.closed && len(samples) > 1 {
			samples[len(samples)-1].Pos[1] = samples[0].Pos[1]
			samples[len(samples)-1].RawY = samples[0].RawY
			samples[len(samples)-1].TerrainY = samples[0].TerrainY
			samples[len(samples)-1].HasHit = samples[0].HasHit
		}
	} else {
		for i := range samples {
			samples[i].RawY = samples[i].Pos[1]
		}
	}

	// 3. Smooth longitudinal elevation so roads have gentle driveable grades.
	scenewaterbody.SmoothRoadElevations(samples, norm.closed, norm.smoothGrade)

	// 4. Recompute cumulative 3D arc length and horizontal tangent/right frames.
	scenewaterbody.FinalizeRoadFrames(samples, norm.closed)
	totalLen := samples[len(samples)-1].ArcLen
	if totalLen <= 1e-9 || math.IsNaN(totalLen) || math.IsInf(totalLen, 0) {
		return nil, errors.New("road: spline has zero arc length")
	}

	// 5. Build cross-section profile and sweep the road/path/river mesh.
	profile := scenewaterbody.BuildRoadProfile(norm.mode, norm.width, norm.shoulder, norm.curbHeight)
	doCarve := norm.terrain != nil && (norm.carveTerrain || norm.includeTerrain)
	roadMesh, minElev, maxElev, err := buildRoadRibbonMesh(norm, samples, profile, tq, doCarve)
	if err != nil {
		return nil, err
	}

	baseColor, err := scenescatter.ParseCurveColor(norm.color)
	if err != nil {
		return nil, err
	}
	roadMat := scenemodel.Material{
		BaseColor:   baseColor,
		Roughness:   float32(norm.roughness),
		Metallic:    0,
		DoubleSided: norm.mode == scenewaterbody.RoadModeRiver,
	}

	roadPart := scenemodel.Part{
		Mesh:       roadMaskMesh(roadMesh),
		MeshID:     1,
		MaterialID: 1,
		Material:   roadMat,
	}

	// 6. Optionally carve/flatten a smooth corridor into a cloned copy of the terrain mesh.
	var carvedTerrain *sceneclothedit1.Scene
	carvedVerts := 0
	if doCarve {
		carvedTerrain, carvedVerts, err = carveTerrainCorridor(norm.terrain, samples, norm.width, norm.blendWidth, norm.carveDepth)
		if err != nil {
			return nil, err
		}
	}

	// 7. Assemble final Scene (road only, or combined carved terrain + road).
	var outScene *sceneclothedit1.Scene
	if norm.includeTerrain && carvedTerrain != nil {
		outScene, err = combineTerrainAndRoad(carvedTerrain, norm.name, roadPart)
		if err != nil {
			return nil, err
		}
	} else {
		outScene, err = buildSinglePartRoadScene(norm.name, roadPart)
		if err != nil {
			return nil, err
		}
	}

	maxGrade := scenewaterbody.ComputeMaxGradePct(samples)
	stats := scenewaterbody.RoadStats{
		Mode:                   string(norm.mode),
		ControlPoints:          len(norm.points),
		SamplePoints:           len(samples),
		ArcLength:              scenescatter.Round6(totalLen),
		Width:                  scenescatter.Round6(norm.width),
		Shoulder:               scenescatter.Round6(norm.shoulder),
		CurbHeight:             scenescatter.Round6(norm.curbHeight),
		Lift:                   scenescatter.Round6(norm.lift),
		SmoothGrade:            norm.smoothGrade,
		Closed:                 norm.closed,
		ConformedToTerrain:     norm.terrain != nil,
		TerrainHits:            terrainHits,
		MaxGradePct:            scenescatter.Round6(maxGrade),
		MinElevation:           scenescatter.Round6(minElev),
		MaxElevation:           scenescatter.Round6(maxElev),
		Vertices:               len(roadMesh.Positions),
		Triangles:              len(roadMesh.Indices) / 3,
		HasTangents:            len(roadMesh.Tangents) == len(roadMesh.Positions),
		HasVertexColors:        len(roadPart.Mesh.LinearColors) == len(roadMesh.Positions),
		MaskAttribute:          maskAttributeName(roadPart.Mesh),
		CarvedTerrain:          doCarve,
		CarvedVertices:         carvedVerts,
		IncludedTerrainInScene: norm.includeTerrain && carvedTerrain != nil,
	}
	if doCarve {
		stats.BlendWidth = scenescatter.Round6(norm.blendWidth)
		stats.CarveDepth = scenescatter.Round6(norm.carveDepth)
	}

	return &RoadResult{
		Scene:         outScene,
		CarvedTerrain: carvedTerrain,
		Stats:         stats,
	}, nil
}

func normalizeRoadOptions(opts RoadOptions) (normalizedRoadOptions, error) {
	var out normalizedRoadOptions
	out.name = strings.TrimSpace(opts.Name)
	if out.name == "" {
		out.name = "road"
	}
	mode := opts.Mode
	if mode == "" {
		mode = scenewaterbody.DefaultRoadMode
	}
	parsedMode, err := scenewaterbody.ParseRoadMode(string(mode))
	if err != nil {
		return out, fmt.Errorf("road: %w", err)
	}
	out.mode = parsedMode

	if len(opts.Points) < 2 {
		return out, fmt.Errorf("road: need at least 2 control points, got %d", len(opts.Points))
	}
	if opts.Closed && len(opts.Points) < 3 {
		return out, fmt.Errorf("road: closed loop needs at least 3 control points, got %d", len(opts.Points))
	}
	out.points = make([][3]float64, len(opts.Points))
	for i, p := range opts.Points {
		for c := range 3 {
			if math.IsNaN(p[c]) || math.IsInf(p[c], 0) {
				return out, fmt.Errorf("road: control point %d has non-finite coordinate", i)
			}
		}
		out.points[i] = p
	}
	out.closed = opts.Closed
	out.terrain = opts.Terrain

	if opts.Segments < 0 {
		return out, fmt.Errorf("road: segments must be >= 0, got %d", opts.Segments)
	}
	out.segments = opts.Segments

	out.width = opts.Width
	if out.width == 0 {
		out.width = scenewaterbody.DefaultRoadWidth
	}
	if !sceneterraingen.IsFinitePositive(out.width) {
		return out, fmt.Errorf("road: width must be positive and finite, got %v", out.width)
	}

	if opts.Shoulder != nil {
		out.shoulder = *opts.Shoulder
	} else {
		switch out.mode {
		case scenewaterbody.RoadModeRoad:
			out.shoulder = scenewaterbody.DefaultRoadShoulder
		case scenewaterbody.RoadModePath:
			out.shoulder = scenewaterbody.DefaultPathShoulder
		case scenewaterbody.RoadModeRiver:
			out.shoulder = scenewaterbody.DefaultRiverShoulder
		}
	}
	if math.IsNaN(out.shoulder) || math.IsInf(out.shoulder, 0) || out.shoulder < 0 {
		return out, fmt.Errorf("road: shoulder must be finite and >= 0, got %v", out.shoulder)
	}

	if opts.CurbHeight != nil {
		out.curbHeight = *opts.CurbHeight
	} else if out.mode == scenewaterbody.RoadModeRoad {
		out.curbHeight = scenewaterbody.DefaultRoadCurbHeight
	}
	if math.IsNaN(out.curbHeight) || math.IsInf(out.curbHeight, 0) || out.curbHeight < 0 {
		return out, fmt.Errorf("road: curb-height must be finite and >= 0, got %v", out.curbHeight)
	}

	if opts.Lift != nil {
		out.lift = *opts.Lift
	} else {
		out.lift = scenewaterbody.DefaultRoadLift
	}
	if math.IsNaN(out.lift) || math.IsInf(out.lift, 0) {
		return out, fmt.Errorf("road: lift must be finite, got %v", out.lift)
	}

	if opts.SmoothGrade != nil {
		out.smoothGrade = *opts.SmoothGrade
	} else {
		out.smoothGrade = scenewaterbody.DefaultRoadSmoothGrade
	}
	if out.smoothGrade < 0 {
		return out, fmt.Errorf("road: smooth-grade must be >= 0, got %d", out.smoothGrade)
	}

	out.uvScale = opts.UVScale
	if out.uvScale == 0 {
		out.uvScale = scenewaterbody.DefaultRoadUVScale
	}
	if !sceneterraingen.IsFinitePositive(out.uvScale) {
		return out, fmt.Errorf("road: uv-scale must be positive and finite, got %v", out.uvScale)
	}

	out.color = strings.TrimSpace(opts.Color)
	if out.color == "" {
		switch out.mode {
		case scenewaterbody.RoadModeRoad:
			out.color = scenewaterbody.DefaultRoadColor
		case scenewaterbody.RoadModePath:
			out.color = scenewaterbody.DefaultPathColor
		case scenewaterbody.RoadModeRiver:
			out.color = scenewaterbody.DefaultRiverColor
		}
	}

	if opts.Roughness != nil {
		out.roughness = *opts.Roughness
	} else {
		switch out.mode {
		case scenewaterbody.RoadModeRoad:
			out.roughness = scenewaterbody.DefaultRoadRoughness
		case scenewaterbody.RoadModePath:
			out.roughness = scenewaterbody.DefaultPathRoughness
		case scenewaterbody.RoadModeRiver:
			out.roughness = scenewaterbody.DefaultRiverRoughness
		}
	}
	if math.IsNaN(out.roughness) || math.IsInf(out.roughness, 0) || out.roughness < 0 || out.roughness > 1 {
		return out, fmt.Errorf("road: roughness must be in [0, 1], got %v", out.roughness)
	}

	out.carveTerrain = opts.CarveTerrain
	out.includeTerrain = opts.IncludeTerrain
	if (out.carveTerrain || out.includeTerrain) && out.terrain == nil {
		return out, errors.New("road: terrain carving or -include-terrain requires a terrain mesh")
	}

	if opts.BlendWidth != nil {
		out.blendWidth = *opts.BlendWidth
	} else {
		out.blendWidth = scenewaterbody.DefaultRoadBlendWidth
	}
	if math.IsNaN(out.blendWidth) || math.IsInf(out.blendWidth, 0) || out.blendWidth < 0 {
		return out, fmt.Errorf("road: blend-width must be finite and >= 0, got %v", out.blendWidth)
	}

	if opts.CarveDepth != nil {
		out.carveDepth = *opts.CarveDepth
	} else if out.mode == scenewaterbody.RoadModeRiver {
		out.carveDepth = scenewaterbody.DefaultRiverCarveDepth
	}
	if math.IsNaN(out.carveDepth) || math.IsInf(out.carveDepth, 0) {
		return out, fmt.Errorf("road: carve-depth must be finite, got %v", out.carveDepth)
	}

	return out, nil
}

// buildTerrainHeightQuery extracts all world-space triangles from a terrain Scene and builds a surfaceBVH.
func buildTerrainHeightQuery(terrain *sceneclothedit1.Scene) (*scenewaterbody.TerrainHeightQuery, error) {
	if terrain == nil || terrain.Built == nil {
		return nil, errors.New("road: terrain scene is empty")
	}
	var tris [][3][3]float64
	yMin := math.Inf(1)
	yMax := math.Inf(-1)
	for _, d := range terrain.Built.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			m := p.Mesh
			nV := len(m.Positions)
			if nV < 3 {
				continue
			}
			wpos := make([][3]float64, nV)
			for i, vp := range m.Positions {
				wp := wm.TransformPoint(vp)
				y := float64(wp.Y)
				if y < yMin {
					yMin = y
				}
				if y > yMax {
					yMax = y
				}
				wpos[i] = [3]float64{float64(wp.X), y, float64(wp.Z)}
			}
			if len(m.Indices) >= 3 {
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := int(m.Indices[ti]), int(m.Indices[ti+1]), int(m.Indices[ti+2])
					if i0 < nV && i1 < nV && i2 < nV {
						tris = append(tris, [3][3]float64{wpos[i0], wpos[i1], wpos[i2]})
					}
				}
			} else {
				for ti := 0; ti+2 < nV; ti += 3 {
					tris = append(tris, [3][3]float64{wpos[ti], wpos[ti+1], wpos[ti+2]})
				}
			}
		}
	}
	if len(tris) == 0 {
		return nil, errors.New("road: terrain scene contains no triangles")
	}
	return &scenewaterbody.TerrainHeightQuery{
		Bvh:  scenecore8.NewSurfaceBVH(tris),
		YMin: yMin,
		YMax: yMax,
	}, nil
}

func buildRoadRibbonMesh(
	norm normalizedRoadOptions,
	samples []scenewaterbody.RoadCenterSample,
	profile []scenewaterbody.RoadProfilePoint,
	tq *scenewaterbody.TerrainHeightQuery,
	carvingTerrain bool,
) (render3d.Mesh, float64, float64, error) {
	mesh, minElev, maxElev := sweepRoadRibbon(norm, samples, profile, tq, carvingTerrain)
	nSamples := len(samples)
	nCols := len(profile)
	nVerts := nSamples * nCols

	// Compute smooth area-weighted vertex normals (welding closed loop seam if closed).
	vertToWeld := make([]int, nVerts)
	nW := nVerts
	if norm.closed && nSamples > 1 {
		nW = (nSamples - 1) * nCols
		for i := range nSamples {
			row := i
			if i == nSamples-1 {
				row = 0
			}
			for j := range nCols {
				vertToWeld[i*nCols+j] = row*nCols + j
			}
		}
	} else {
		for i := range nVerts {
			vertToWeld[i] = i
		}
	}
	scenemesh.RecomputeSmoothNormals(&mesh, vertToWeld, nW)

	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return render3d.Mesh{}, 0, 0, fmt.Errorf("road: tangents: %w", err)
	}
	return mesh, minElev, maxElev, nil
}

// sweepRoadRibbon sweeps profile along samples, one ring of len(profile) vertices per sample, with UV0 (U across the profile, V the arc length over the width) and the cross-section mask in LinearColors, which roadMaskMesh moves out before export, and returns the mesh without normals or tangents and its elevation range.
func sweepRoadRibbon(
	norm normalizedRoadOptions,
	samples []scenewaterbody.RoadCenterSample,
	profile []scenewaterbody.RoadProfilePoint,
	tq *scenewaterbody.TerrainHeightQuery,
	carvingTerrain bool,
) (render3d.Mesh, float64, float64) {
	nSamples := len(samples)
	nCols := len(profile)
	nVerts := nSamples * nCols
	nTris := (nSamples - 1) * (nCols - 1) * 2

	positions := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	vcolors := make([]math3d.Vec4, 0, nVerts)
	indices := make([]uint32, 0, nTris*3)

	minElev := math.Inf(1)
	maxElev := math.Inf(-1)

	for i, smp := range samples {
		vCoord := float32((smp.ArcLen / norm.width) * norm.uvScale)
		smoothDelta := smp.Pos[1] - smp.RawY

		for _, pp := range profile {
			wx := smp.Pos[0] + smp.Right[0]*pp.Offset
			wz := smp.Pos[2] + smp.Right[2]*pp.Offset
			wy := smp.Pos[1] + pp.Dy + norm.lift

			// Project cross-section samples onto the terrain when not flattening/carving the terrain.
			if tq != nil && !carvingTerrain {
				switch norm.mode {
				case scenewaterbody.RoadModePath:
					if hitY, ok := tq.SampleY(wx, wz); ok {
						wy = hitY + smoothDelta + pp.Dy + norm.lift
					}
				case scenewaterbody.RoadModeRoad:
					if pp.EdgeWeight > 0 {
						if hitY, ok := tq.SampleY(wx, wz); ok {
							targetY := hitY + pp.Dy + norm.lift
							wy = sceneproctex.LerpF64(wy, targetY, pp.EdgeWeight)
						}
					}
				case scenewaterbody.RoadModeRiver:
					// River water surface stays transversely level at smoothed elevation + lift.
				}
			}

			if wy < minElev {
				minElev = wy
			}
			if wy > maxElev {
				maxElev = wy
			}
			positions = append(positions, math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)})
			uvs = append(uvs, math3d.Vec2{X: float32(pp.U), Y: vCoord})
			vcolors = append(vcolors, math3d.Vec4{
				X: pp.Color[0],
				Y: pp.Color[1],
				Z: pp.Color[2],
				W: pp.Color[3],
			})
		}

		if i < nSamples-1 {
			base0 := uint32(i * nCols)
			base1 := uint32((i + 1) * nCols)
			for j := range nCols - 1 {
				v00 := base0 + uint32(j)
				v01 := v00 + 1
				v10 := base1 + uint32(j)
				v11 := v10 + 1
				// CCW upward-facing +Y triangles: (v00, v10, v11) and (v00, v11, v01).
				indices = append(indices, v00, v10, v11, v00, v11, v01)
			}
		}
	}

	return render3d.Mesh{
		Positions:    positions,
		UVs:          uvs,
		Indices:      indices,
		LinearColors: vcolors,
	}, minElev, maxElev
}

// carveTerrainCorridor clones terrain and smoothly flattens/carves every vertex within
// width/2 + blendWidth of the road centerline to match targetY = centerY - carveDepth
// using smoothstep falloff across the blend zone, then recomputes smooth terrain normals.
func carveTerrainCorridor(
	terrain *sceneclothedit1.Scene,
	samples []scenewaterbody.RoadCenterSample,
	width, blendWidth, carveDepth float64,
) (*sceneclothedit1.Scene, int, error) {
	if terrain == nil || terrain.Built == nil {
		return nil, 0, errors.New("road: cannot carve nil terrain")
	}

	halfW := width * 0.5
	outerR := halfW + blendWidth
	outerRSq := outerR * outerR

	// Precompute centerline XZ bounding box padded by outerR for fast culling.
	minX, minZ := math.Inf(1), math.Inf(1)
	maxX, maxZ := math.Inf(-1), math.Inf(-1)
	for _, s := range samples {
		if s.Pos[0] < minX {
			minX = s.Pos[0]
		}
		if s.Pos[0] > maxX {
			maxX = s.Pos[0]
		}
		if s.Pos[2] < minZ {
			minZ = s.Pos[2]
		}
		if s.Pos[2] > maxZ {
			maxZ = s.Pos[2]
		}
	}
	minX -= outerR
	maxX += outerR
	minZ -= outerR
	maxZ += outerR

	// Precompute segment descriptors for fast 2D XZ closest-point queries.
	type roadSeg2D struct {
		x0, y0, z0 float64
		dx, dy, dz float64
		invLenSq   float64
		loX, hiX   float64
		loZ, hiZ   float64
	}
	segs := make([]roadSeg2D, 0, len(samples)-1)
	for i := range len(samples) - 1 {
		p0 := samples[i].Pos
		p1 := samples[i+1].Pos
		dx := p1[0] - p0[0]
		dy := p1[1] - p0[1]
		dz := p1[2] - p0[2]
		l2 := dx*dx + dz*dz
		inv := 0.0
		if l2 > 1e-18 {
			inv = 1.0 / l2
		}
		segs = append(segs, roadSeg2D{
			x0: p0[0], y0: p0[1], z0: p0[2],
			dx: dx, dy: dy, dz: dz,
			invLenSq: inv,
			loX:      min(p0[0], p1[0]) - outerR,
			hiX:      max(p0[0], p1[0]) + outerR,
			loZ:      min(p0[2], p1[2]) - outerR,
			hiZ:      max(p0[2], p1[2]) + outerR,
		})
	}

	carve := func(vx, vz float64) (float64, float64, bool) {
		bestDistSq := outerRSq
		bestCenterY := 0.0
		found := false
		for _, seg := range segs {
			if vx < seg.loX || vx > seg.hiX || vz < seg.loZ || vz > seg.hiZ {
				continue
			}
			var t float64
			if seg.invLenSq > 0 {
				t = scenesculpt.ClampF64(((vx-seg.x0)*seg.dx+(vz-seg.z0)*seg.dz)*seg.invLenSq, 0, 1)
			}
			cx := seg.x0 + t*seg.dx
			cz := seg.z0 + t*seg.dz
			ddx := vx - cx
			ddz := vz - cz
			dSq := ddx*ddx + ddz*ddz
			if dSq <= bestDistSq {
				bestDistSq = dSq
				bestCenterY = seg.y0 + t*seg.dy
				found = true
			}
		}
		if !found {
			return 0, 0, false
		}
		dist := math.Sqrt(bestDistSq)
		var w float64
		if dist <= halfW {
			w = 1.0
		} else if blendWidth > 1e-12 {
			w = 1.0 - sceneproctex.Smoothstep(0, 1, (dist-halfW)/blendWidth)
		}
		if w <= 0 {
			return 0, 0, false
		}
		return bestCenterY - carveDepth, w, true
	}
	return carveTerrainWith(terrain, minX, maxX, minZ, maxZ, carve)
}

// carveTerrainWith clones terrain with its world transforms baked in and moves every vertex inside the XZ box [minX, maxX] x [minZ, maxZ] toward the height carve gives for it, by carve's weight, then recomputes the normals of the parts it moved within their smoothing groups. carve reports false for a vertex it leaves alone.
func carveTerrainWith(terrain *sceneclothedit1.Scene, minX, maxX, minZ, maxZ float64, carve func(x, z float64) (targetY, w float64, ok bool)) (*sceneclothedit1.Scene, int, error) {
	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(terrain.Built.Drawables))
	drawables := make([]*scenemodel.Drawable, 0, len(terrain.Built.Drawables))
	matNames := make(map[uint32]string)
	nextMeshID := uint32(1)
	nextMatID := uint32(1)
	matIDMap := make(map[uint32]uint32)
	carvedVertices := 0

	for di, d := range terrain.Built.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		objName := d.Object
		if objName == "" {
			objName = fmt.Sprintf("terrain_%d", di)
		}
		if _, exists := objects[objName]; exists {
			objName = fmt.Sprintf("%s_%d", objName, di)
		}
		node := scene3d.NewNode(objName)
		if err := root.AddChild(node); err != nil {
			return nil, 0, err
		}
		objects[objName] = node

		parts := make([]scenemodel.Part, 0, len(d.Parts))
		for _, p := range d.Parts {
			m := scenecore2.CloneMesh(p.Mesh)
			// Bake world transform into cloned mesh positions/normals so carved terrain stands alone cleanly.
			for i, vp := range m.Positions {
				m.Positions[i] = wm.TransformPoint(vp)
			}
			// Preserve smoothing groups (e.g. separate border skirt normals from top surface) before carving.
			vertToWeld, nW := scenemesh.SmoothGroups(m)

			partModified := false
			for i, vp := range m.Positions {
				vx, vy, vz := float64(vp.X), float64(vp.Y), float64(vp.Z)
				if vx < minX || vx > maxX || vz < minZ || vz > maxZ {
					continue
				}
				targetY, w, ok := carve(vx, vz)
				if !ok {
					continue
				}
				newY := sceneproctex.LerpF64(vy, targetY, w)
				if math.Abs(newY-vy) > 1e-7 {
					m.Positions[i].Y = float32(newY)
					carvedVertices++
					partModified = true
				}
			}

			if partModified {
				scenemesh.RecomputeSmoothNormals(&m, vertToWeld, nW)
				if len(m.UVs) == len(m.Positions) && len(m.UVs) > 0 {
					if err := sceneuvpack.RegeneratePartTangents(&m); err != nil {
						return nil, 0, fmt.Errorf("road: carved terrain tangents: %w", err)
					}
				}
			}

			srcMatID := p.MaterialID
			mappedMatID, ok := matIDMap[srcMatID]
			if !ok {
				mappedMatID = nextMatID
				nextMatID++
				matIDMap[srcMatID] = mappedMatID
				if terrain.MaterialNames != nil && terrain.MaterialNames[srcMatID] != "" {
					matNames[mappedMatID] = terrain.MaterialNames[srcMatID]
				} else {
					matNames[mappedMatID] = fmt.Sprintf("terrain_mat_%d", mappedMatID)
				}
			}

			vc := p.VertexColors
			if len(vc) > 0 {
				vc = slices.Clone(vc)
			}
			parts = append(parts, scenemodel.Part{
				Mesh:         m,
				MeshID:       nextMeshID,
				MaterialID:   mappedMatID,
				Material:     p.Material,
				VertexColors: vc,
			})
			nextMeshID++
		}
		if len(parts) > 0 {
			drawables = append(drawables, &scenemodel.Drawable{
				Node:   node,
				Object: objName,
				Parts:  parts,
			})
		}
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(nextMeshID - 1),
		Materials: len(matNames),
	}
	return &sceneclothedit1.Scene{
		Path:          "carved_terrain.glb",
		Built:         built,
		MaterialNames: matNames,
	}, carvedVertices, nil
}

func buildSinglePartRoadScene(nodeName string, roadPart scenemodel.Part) (*sceneclothedit1.Scene, error) {
	root := scene3d.NewNode("main")
	roadNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(roadNode); err != nil {
		return nil, err
	}
	roadPart.MeshID = 1
	roadPart.MaterialID = 1
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: roadNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   roadNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{roadPart},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{
		Path:          nodeName + ".road.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: nodeName + "_mat"},
	}, nil
}

// combineTerrainAndRoad merges the carved terrain drawables and the road drawable into one Scene.
func combineTerrainAndRoad(carvedTerrain *sceneclothedit1.Scene, roadName string, roadPart scenemodel.Part) (*sceneclothedit1.Scene, error) {
	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(carvedTerrain.Built.Drawables)+1)
	drawables := make([]*scenemodel.Drawable, 0, len(carvedTerrain.Built.Drawables)+1)
	matNames := make(map[uint32]string)
	nextMeshID := uint32(1)
	nextMatID := uint32(1)
	matIDMap := make(map[uint32]uint32)

	for di, d := range carvedTerrain.Built.Drawables {
		if d == nil {
			continue
		}
		objName := d.Object
		if objName == "" {
			objName = fmt.Sprintf("terrain_%d", di)
		}
		node := scene3d.NewNode(objName)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		objects[objName] = node

		parts := make([]scenemodel.Part, 0, len(d.Parts))
		for _, p := range d.Parts {
			mappedMatID, ok := matIDMap[p.MaterialID]
			if !ok {
				mappedMatID = nextMatID
				nextMatID++
				matIDMap[p.MaterialID] = mappedMatID
				if carvedTerrain.MaterialNames != nil && carvedTerrain.MaterialNames[p.MaterialID] != "" {
					matNames[mappedMatID] = carvedTerrain.MaterialNames[p.MaterialID]
				} else {
					matNames[mappedMatID] = fmt.Sprintf("terrain_mat_%d", mappedMatID)
				}
			}
			parts = append(parts, scenemodel.Part{
				Mesh:         scenecore2.CloneMesh(p.Mesh),
				MeshID:       nextMeshID,
				MaterialID:   mappedMatID,
				Material:     p.Material,
				VertexColors: slices.Clone(p.VertexColors),
			})
			nextMeshID++
		}
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: objName,
			Parts:  parts,
		})
	}

	rName := roadName
	if _, exists := objects[rName]; exists {
		rName = roadName + "_road"
	}
	roadNode := scene3d.NewNode(rName)
	if err := root.AddChild(roadNode); err != nil {
		return nil, err
	}
	objects[rName] = roadNode

	roadPart.MeshID = nextMeshID
	roadPart.MaterialID = nextMatID
	matNames[nextMatID] = rName + "_mat"
	drawables = append(drawables, &scenemodel.Drawable{
		Node:   roadNode,
		Object: rName,
		Parts:  []scenemodel.Part{roadPart},
	})

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(nextMeshID),
		Materials: len(matNames),
	}
	return &sceneclothedit1.Scene{
		Path:          roadName + ".road.glb",
		Built:         built,
		MaterialNames: matNames,
	}, nil
}

// roadMaskMesh moves m's cross-section mask (R centre to edge, G curb and shoulder, B 0, A edge fade) from its colours into the RoadMaskAttribute custom attribute. glTF multiplies COLOR_0 into the base colour, so a mask written there tints the carriageway red and its shoulders green in every viewer.
func roadMaskMesh(m render3d.Mesh) render3d.Mesh {
	if len(m.LinearColors) == 0 {
		return m
	}
	data := make([]float32, 0, 4*len(m.LinearColors))
	for _, c := range m.LinearColors {
		data = append(data, c.X, c.Y, c.Z, c.W)
	}
	custom := make(map[string]render3d.VertexAttribute, len(m.Custom)+1)
	maps.Copy(custom, m.Custom)
	custom[RoadMaskAttribute] = render3d.VertexAttribute{Format: render3d.VertexAttributeFloat, Components: 4, Data: data}
	m.Custom, m.LinearColors = custom, nil
	return m
}

// maskAttributeName returns RoadMaskAttribute when m carries the cross-section mask, else "".
func maskAttributeName(m render3d.Mesh) string {
	if _, ok := m.Custom[RoadMaskAttribute]; ok {
		return RoadMaskAttribute
	}
	return ""
}
