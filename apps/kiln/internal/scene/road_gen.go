package scene

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// RoadMode identifies the cross-section style and surface behavior for BuildTerrainRoad.
type RoadMode string

const (
	RoadModeRoad  RoadMode = "road"
	RoadModePath  RoadMode = "path"
	RoadModeRiver RoadMode = "river"
)

// Terrain road defaults.
const (
	DefaultRoadMode        = RoadModeRoad
	DefaultRoadWidth       = 4.0
	DefaultRoadShoulder    = 0.6
	DefaultPathShoulder    = 0.5
	DefaultRiverShoulder   = 0.4
	DefaultRoadCurbHeight  = 0.12
	DefaultRoadLift        = 0.03
	DefaultRoadSpacing     = 0.5
	DefaultRoadSmoothGrade = 4
	DefaultRoadUVScale     = 1.0
	DefaultRoadBlendWidth  = 2.0
	DefaultRiverCarveDepth = 0.8
	DefaultRoadColor       = "#52565c"
	DefaultPathColor       = "#8b7355"
	DefaultRiverColor      = "#2e6f84"
	DefaultRoadRoughness   = 0.85
	DefaultPathRoughness   = 0.92
	DefaultRiverRoughness  = 0.08
)

var roadModes = []RoadMode{
	RoadModeRoad,
	RoadModePath,
	RoadModeRiver,
}

// RoadModes returns the canonical ordered list of supported road modes.
func RoadModes() []string {
	out := make([]string, len(roadModes))
	for i, m := range roadModes {
		out[i] = string(m)
	}
	return out
}

// ParseRoadMode validates and normalizes a road mode string.
func ParseRoadMode(name string) (RoadMode, error) {
	m := RoadMode(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(roadModes, m) {
		return m, nil
	}
	return "", fmt.Errorf("unknown road mode %q (valid: %s)", name, strings.Join(RoadModes(), ", "))
}

// ParseRoadPointsFlag parses semicolon-separated 2D "x,z" or 3D "x,y,z" control points.
// 2D points receive y=0 and are typically projected onto a terrain mesh via surfaceBVH.
func ParseRoadPointsFlag(s string) ([][3]float64, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return nil, errors.New("empty points list")
	}
	parts := strings.Split(raw, ";")
	pts := make([][3]float64, 0, len(parts))
	for i, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		coords := strings.Split(tok, ",")
		if len(coords) != 2 && len(coords) != 3 {
			return nil, fmt.Errorf("point %d (%q): expected x,z or x,y,z", i, tok)
		}
		vals := make([]float64, len(coords))
		for c, cs := range coords {
			v, err := strconv.ParseFloat(strings.TrimSpace(cs), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("point %d (%q): invalid coordinate %q", i, tok, cs)
			}
			vals[c] = v
		}
		if len(vals) == 2 {
			pts = append(pts, [3]float64{vals[0], 0, vals[1]})
		} else {
			pts = append(pts, [3]float64{vals[0], vals[1], vals[2]})
		}
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("need at least 2 control points, got %d", len(pts))
	}
	return pts, nil
}

// RoadOptions configures terrain-conforming spline road, path, or river generation
// and optional terrain corridor carving.
type RoadOptions struct {
	Name           string       // mesh and node name (default "road")
	Mode           RoadMode     // road|path|river (default road)
	Points         [][3]float64 // 3D or 2D (y=0) Catmull-Rom control points
	Closed         bool         // close the spline into a seamless loop
	Terrain        *Scene       // optional terrain scene for vertical projection and/or corridor carving
	Segments       int          // uniform arc-length segments (0 = auto-spaced every 0.5m)
	Width          float64      // main surface width in metres (default 4.0)
	Shoulder       *float64     // shoulder width per side in metres (nil = mode default)
	CurbHeight     *float64     // raised curb height in metres (nil = 0.12 for road, 0 for path/river)
	Lift           *float64     // vertical offset above terrain in metres (nil = 0.03)
	SmoothGrade    *int         // longitudinal elevation smoothing iterations (nil = 4)
	UVScale        float64      // V tiling scale multiplier on arcLen/width (default 1.0)
	Color          string       // optional sRGB #rrggbb base color override
	Roughness      *float64     // optional material roughness override in [0, 1]
	CarveTerrain   bool         // produce a carved/flattened copy of Terrain
	BlendWidth     *float64     // smoothstep corridor blend width in metres (nil = 2.0)
	CarveDepth     *float64     // vertical recess below smoothed road elevation (nil = 0 for road/path, 0.8 for river)
	IncludeTerrain bool         // combine carved terrain + road in the returned Scene
}

// RoadStats summarizes the generated road/path/river mesh and optional terrain carving.
type RoadStats struct {
	Mode                   string  `json:"mode"`
	ControlPoints          int     `json:"controlPoints"`
	SamplePoints           int     `json:"samplePoints"`
	ArcLength              float64 `json:"arcLength"`
	Width                  float64 `json:"width"`
	Shoulder               float64 `json:"shoulder"`
	CurbHeight             float64 `json:"curbHeight"`
	Lift                   float64 `json:"lift"`
	SmoothGrade            int     `json:"smoothGrade"`
	Closed                 bool    `json:"closed"`
	ConformedToTerrain     bool    `json:"conformedToTerrain"`
	TerrainHits            int     `json:"terrainHits"`
	MaxGradePct            float64 `json:"maxGradePct"`
	MinElevation           float64 `json:"minElevation"`
	MaxElevation           float64 `json:"maxElevation"`
	Vertices               int     `json:"vertices"`
	Triangles              int     `json:"triangles"`
	HasTangents            bool    `json:"hasTangents"`
	HasVertexColors        bool    `json:"hasVertexColors"`
	CarvedTerrain          bool    `json:"carvedTerrain"`
	CarvedVertices         int     `json:"carvedVertices,omitempty"`
	BlendWidth             float64 `json:"blendWidth,omitempty"`
	CarveDepth             float64 `json:"carveDepth,omitempty"`
	IncludedTerrainInScene bool    `json:"includedTerrainInScene,omitempty"`
}

// RoadResult holds the generated road scene (or combined carved terrain + road scene),
// the standalone carved terrain scene when requested, and summary stats.
type RoadResult struct {
	Scene         *Scene
	CarvedTerrain *Scene
	Stats         RoadStats
}

type normalizedRoadOptions struct {
	name           string
	mode           RoadMode
	points         [][3]float64
	closed         bool
	terrain        *Scene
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

type roadCenterSample struct {
	pos      [3]float64
	rawY     float64
	terrainY float64
	hasHit   bool
	arcLen   float64
	tangent  [3]float64
	right    [3]float64
}

type roadProfilePoint struct {
	offset     float64    // lateral offset along right vector (+R is right, -R is left)
	dy         float64    // vertical offset relative to road elevation
	u          float64    // normalized U coordinate in [0, 1]
	color      [4]float32 // COLOR_0: R=center-to-edge, G=curb/shoulder, B=0, A=soft edge fade
	edgeWeight float64    // 0 on carriageway, 1 on outer terrain-conforming shoulder edge
}

type terrainHeightQuery struct {
	bvh  *surfaceBVH
	yMin float64
	yMax float64
}

// BuildTerrainRoad builds a terrain-conforming Catmull-Rom spline road, path, or river ribbon
// with exact world-scale arc-length UV0, glTF tangents, and edge-fade vertex colors (COLOR_0),
// and optionally carves/flattens a smooth corridor into the input terrain mesh.
func BuildTerrainRoad(opts RoadOptions) (*RoadResult, error) {
	norm, err := normalizeRoadOptions(opts)
	if err != nil {
		return nil, err
	}

	// 1. Uniformly sample the Catmull-Rom spline by arc length.
	samples, err := sampleRoadSplineUniform(norm.points, norm.closed, norm.segments)
	if err != nil {
		return nil, err
	}

	// 2. Build terrain surfaceBVH if a terrain mesh is supplied, and project centerline samples vertically.
	var tq *terrainHeightQuery
	terrainHits := 0
	if norm.terrain != nil {
		tq, err = buildTerrainHeightQuery(norm.terrain)
		if err != nil {
			return nil, err
		}
		for i := range samples {
			if y, ok := tq.sampleY(samples[i].pos[0], samples[i].pos[2]); ok {
				samples[i].pos[1] = y
				samples[i].rawY = y
				samples[i].terrainY = y
				samples[i].hasHit = true
				terrainHits++
			} else {
				samples[i].rawY = samples[i].pos[1]
			}
		}
		if norm.closed && len(samples) > 1 {
			samples[len(samples)-1].pos[1] = samples[0].pos[1]
			samples[len(samples)-1].rawY = samples[0].rawY
			samples[len(samples)-1].terrainY = samples[0].terrainY
			samples[len(samples)-1].hasHit = samples[0].hasHit
		}
	} else {
		for i := range samples {
			samples[i].rawY = samples[i].pos[1]
		}
	}

	// 3. Smooth longitudinal elevation so roads have gentle driveable grades.
	smoothRoadElevations(samples, norm.closed, norm.smoothGrade)

	// 4. Recompute cumulative 3D arc length and horizontal tangent/right frames.
	finalizeRoadFrames(samples, norm.closed)
	totalLen := samples[len(samples)-1].arcLen
	if totalLen <= 1e-9 || math.IsNaN(totalLen) || math.IsInf(totalLen, 0) {
		return nil, errors.New("road: spline has zero arc length")
	}

	// 5. Build cross-section profile and sweep the road/path/river mesh.
	profile := buildRoadProfile(norm.mode, norm.width, norm.shoulder, norm.curbHeight)
	doCarve := norm.terrain != nil && (norm.carveTerrain || norm.includeTerrain)
	roadMesh, vcolors, minElev, maxElev, err := buildRoadRibbonMesh(norm, samples, profile, tq, doCarve)
	if err != nil {
		return nil, err
	}

	baseColor, err := parseCurveColor(norm.color)
	if err != nil {
		return nil, err
	}
	roadMat := scenemodel.Material{
		BaseColor:   baseColor,
		Roughness:   float32(norm.roughness),
		Metallic:    0,
		DoubleSided: norm.mode == RoadModeRiver,
	}

	roadPart := scenemodel.Part{
		Mesh:         roadMesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     roadMat,
		VertexColors: vcolors,
	}

	// 6. Optionally carve/flatten a smooth corridor into a cloned copy of the terrain mesh.
	var carvedTerrain *Scene
	carvedVerts := 0
	if doCarve {
		carvedTerrain, carvedVerts, err = carveTerrainCorridor(norm.terrain, samples, norm.width, norm.blendWidth, norm.carveDepth)
		if err != nil {
			return nil, err
		}
	}

	// 7. Assemble final Scene (road only, or combined carved terrain + road).
	var outScene *Scene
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

	maxGrade := computeMaxGradePct(samples)
	stats := RoadStats{
		Mode:                   string(norm.mode),
		ControlPoints:          len(norm.points),
		SamplePoints:           len(samples),
		ArcLength:              round6(totalLen),
		Width:                  round6(norm.width),
		Shoulder:               round6(norm.shoulder),
		CurbHeight:             round6(norm.curbHeight),
		Lift:                   round6(norm.lift),
		SmoothGrade:            norm.smoothGrade,
		Closed:                 norm.closed,
		ConformedToTerrain:     norm.terrain != nil,
		TerrainHits:            terrainHits,
		MaxGradePct:            round6(maxGrade),
		MinElevation:           round6(minElev),
		MaxElevation:           round6(maxElev),
		Vertices:               len(roadMesh.Positions),
		Triangles:              len(roadMesh.Indices) / 3,
		HasTangents:            len(roadMesh.Tangents) == len(roadMesh.Positions),
		HasVertexColors:        len(vcolors) == len(roadMesh.Positions),
		CarvedTerrain:          doCarve,
		CarvedVertices:         carvedVerts,
		IncludedTerrainInScene: norm.includeTerrain && carvedTerrain != nil,
	}
	if doCarve {
		stats.BlendWidth = round6(norm.blendWidth)
		stats.CarveDepth = round6(norm.carveDepth)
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
		mode = DefaultRoadMode
	}
	parsedMode, err := ParseRoadMode(string(mode))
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
		out.width = DefaultRoadWidth
	}
	if !isFinitePositive(out.width) {
		return out, fmt.Errorf("road: width must be positive and finite, got %v", out.width)
	}

	if opts.Shoulder != nil {
		out.shoulder = *opts.Shoulder
	} else {
		switch out.mode {
		case RoadModeRoad:
			out.shoulder = DefaultRoadShoulder
		case RoadModePath:
			out.shoulder = DefaultPathShoulder
		case RoadModeRiver:
			out.shoulder = DefaultRiverShoulder
		}
	}
	if math.IsNaN(out.shoulder) || math.IsInf(out.shoulder, 0) || out.shoulder < 0 {
		return out, fmt.Errorf("road: shoulder must be finite and >= 0, got %v", out.shoulder)
	}

	if opts.CurbHeight != nil {
		out.curbHeight = *opts.CurbHeight
	} else if out.mode == RoadModeRoad {
		out.curbHeight = DefaultRoadCurbHeight
	}
	if math.IsNaN(out.curbHeight) || math.IsInf(out.curbHeight, 0) || out.curbHeight < 0 {
		return out, fmt.Errorf("road: curb-height must be finite and >= 0, got %v", out.curbHeight)
	}

	if opts.Lift != nil {
		out.lift = *opts.Lift
	} else {
		out.lift = DefaultRoadLift
	}
	if math.IsNaN(out.lift) || math.IsInf(out.lift, 0) {
		return out, fmt.Errorf("road: lift must be finite, got %v", out.lift)
	}

	if opts.SmoothGrade != nil {
		out.smoothGrade = *opts.SmoothGrade
	} else {
		out.smoothGrade = DefaultRoadSmoothGrade
	}
	if out.smoothGrade < 0 {
		return out, fmt.Errorf("road: smooth-grade must be >= 0, got %d", out.smoothGrade)
	}

	out.uvScale = opts.UVScale
	if out.uvScale == 0 {
		out.uvScale = DefaultRoadUVScale
	}
	if !isFinitePositive(out.uvScale) {
		return out, fmt.Errorf("road: uv-scale must be positive and finite, got %v", out.uvScale)
	}

	out.color = strings.TrimSpace(opts.Color)
	if out.color == "" {
		switch out.mode {
		case RoadModeRoad:
			out.color = DefaultRoadColor
		case RoadModePath:
			out.color = DefaultPathColor
		case RoadModeRiver:
			out.color = DefaultRiverColor
		}
	}

	if opts.Roughness != nil {
		out.roughness = *opts.Roughness
	} else {
		switch out.mode {
		case RoadModeRoad:
			out.roughness = DefaultRoadRoughness
		case RoadModePath:
			out.roughness = DefaultPathRoughness
		case RoadModeRiver:
			out.roughness = DefaultRiverRoughness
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
		out.blendWidth = DefaultRoadBlendWidth
	}
	if math.IsNaN(out.blendWidth) || math.IsInf(out.blendWidth, 0) || out.blendWidth < 0 {
		return out, fmt.Errorf("road: blend-width must be finite and >= 0, got %v", out.blendWidth)
	}

	if opts.CarveDepth != nil {
		out.carveDepth = *opts.CarveDepth
	} else if out.mode == RoadModeRiver {
		out.carveDepth = DefaultRiverCarveDepth
	}
	if math.IsNaN(out.carveDepth) || math.IsInf(out.carveDepth, 0) {
		return out, fmt.Errorf("road: carve-depth must be finite, got %v", out.carveDepth)
	}

	return out, nil
}

// sampleRoadSplineUniform oversamples a centripetal Catmull-Rom spline and resamples it
// at exact uniform arc-length spacing (auto-spaced every DefaultRoadSpacing when segments == 0).
func sampleRoadSplineUniform(pts [][3]float64, closed bool, segments int) ([]roadCenterSample, error) {
	dense := denseRoadSpline(pts, closed)
	return resampleRoadSpline(dense, closed, segments)
}

// roadDensePerSpan is how many dense polyline steps denseRoadSpline takes per control span, so control point k sits at dense index k*roadDensePerSpan.
const roadDensePerSpan = 32

// denseRoadSpline evaluates the centripetal Catmull-Rom spline through pts at roadDensePerSpan steps per span; an open spline reflects its end points for the end tangents.
func denseRoadSpline(pts [][3]float64, closed bool) [][3]float64 {
	n := len(pts)
	spans := n - 1
	if closed {
		spans = n
	}

	dense := make([][3]float64, 0, spans*roadDensePerSpan+1)
	for s := range spans {
		i1 := s
		i2 := (s + 1) % n
		p1 := pts[i1]
		p2 := pts[i2]

		var c0, c3 [3]float64
		if closed {
			c0 = pts[(i1+n-1)%n]
			c3 = pts[(i2+1)%n]
		} else {
			if i1 == 0 {
				c0 = [3]float64{2*p1[0] - p2[0], 2*p1[1] - p2[1], 2*p1[2] - p2[2]}
			} else {
				c0 = pts[i1-1]
			}
			if i2 == n-1 {
				c3 = [3]float64{2*p2[0] - p1[0], 2*p2[1] - p1[1], 2*p2[2] - p1[2]}
			} else {
				c3 = pts[i2+1]
			}
		}

		kEnd := roadDensePerSpan
		if s == spans-1 {
			kEnd = roadDensePerSpan + 1
		}
		for k := range kEnd {
			u := float64(k) / float64(roadDensePerSpan)
			dense = append(dense, evalCentripetalCatmullRom(c0, p1, p2, c3, u))
		}
	}
	return dense
}

// resampleRoadSpline resamples a dense spline polyline at exact uniform arc-length spacing (auto-spaced every DefaultRoadSpacing when segments == 0).
func resampleRoadSpline(dense [][3]float64, closed bool, segments int) ([]roadCenterSample, error) {
	cumLen := make([]float64, len(dense))
	for i := 1; i < len(dense); i++ {
		cumLen[i] = cumLen[i-1] + cVecDist(dense[i], dense[i-1])
	}
	totalLen := cumLen[len(cumLen)-1]
	if totalLen <= 1e-9 || math.IsNaN(totalLen) || math.IsInf(totalLen, 0) {
		return nil, errors.New("road: control points have zero arc length")
	}

	segs := segments
	if segs == 0 {
		segs = max(2, int(math.Ceil(totalLen/DefaultRoadSpacing)))
	}
	if closed && segs < 3 {
		segs = 3
	}

	samples := make([]roadCenterSample, segs+1)
	cursor := 0
	for i := 0; i <= segs; i++ {
		targetS := totalLen * float64(i) / float64(segs)
		if i == segs {
			if closed {
				samples[i] = roadCenterSample{pos: dense[0], arcLen: totalLen}
			} else {
				samples[i] = roadCenterSample{pos: dense[len(dense)-1], arcLen: totalLen}
			}
			continue
		}
		for cursor+1 < len(cumLen)-1 && cumLen[cursor+1] < targetS {
			cursor++
		}
		segLen := cumLen[cursor+1] - cumLen[cursor]
		var frac float64
		if segLen > 1e-12 {
			frac = clampF64((targetS-cumLen[cursor])/segLen, 0, 1)
		}
		pos := cVecLerp(dense[cursor], dense[cursor+1], frac)
		samples[i] = roadCenterSample{pos: pos, arcLen: targetS}
	}
	return samples, nil
}

// buildTerrainHeightQuery extracts all world-space triangles from a terrain Scene and builds a surfaceBVH.
func buildTerrainHeightQuery(terrain *Scene) (*terrainHeightQuery, error) {
	if terrain == nil || terrain.Built == nil {
		return nil, errors.New("road: terrain scene is empty")
	}
	var tris [][3][3]float64
	yMin := math.Inf(1)
	yMax := math.Inf(-1)
	for _, d := range terrain.Built.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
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
	return &terrainHeightQuery{
		bvh:  newSurfaceBVH(tris),
		yMin: yMin,
		yMax: yMax,
	}, nil
}

// sampleY casts a vertical downward ray through (x, z) and returns the highest terrain surface Y.
func (q *terrainHeightQuery) sampleY(x, z float64) (float64, bool) {
	if q == nil || q.bvh == nil {
		return 0, false
	}
	pad := 10.0
	origin := [3]float64{x, q.yMax + pad, z}
	dir := [3]float64{0, -1, 0}
	tmax := (q.yMax - q.yMin) + 2*pad
	bestT := math.Inf(1)
	hit := false
	q.bvh.walk(origin, dir, 0, tmax, func(ti int32) bool {
		if t, ok := rayTri(origin, dir, &q.bvh.tris[ti]); ok && t >= 0 && t <= tmax {
			if t < bestT {
				bestT = t
				hit = true
			}
		}
		return true
	})
	if !hit {
		return 0, false
	}
	return origin[1] - bestT, true
}

// smoothRoadElevations runs 1D Laplacian smoothing along the centerline elevations so
// roads and rivers have gentle, driveable grades without abrupt terrain spikes.
func smoothRoadElevations(samples []roadCenterSample, closed bool, iters int) {
	n := len(samples)
	if iters <= 0 || n < 3 {
		return
	}
	buf := make([]float64, n)
	for range iters {
		if closed {
			m := n - 1 // samples[m] wraps to samples[0]
			for i := range m {
				prev := samples[(i+m-1)%m].pos[1]
				curr := samples[i].pos[1]
				next := samples[(i+1)%m].pos[1]
				buf[i] = 0.25*prev + 0.5*curr + 0.25*next
			}
			buf[m] = buf[0]
		} else {
			buf[0] = samples[0].pos[1]
			buf[n-1] = samples[n-1].pos[1]
			for i := 1; i < n-1; i++ {
				buf[i] = 0.25*samples[i-1].pos[1] + 0.5*samples[i].pos[1] + 0.25*samples[i+1].pos[1]
			}
		}
		for i := range n {
			samples[i].pos[1] = buf[i]
		}
	}
}

// finalizeRoadFrames recomputes 3D cumulative arc lengths and horizontal right/tangent vectors.
func finalizeRoadFrames(samples []roadCenterSample, closed bool) {
	n := len(samples)
	samples[0].arcLen = 0
	for i := 1; i < n; i++ {
		samples[i].arcLen = samples[i-1].arcLen + cVecDist(samples[i].pos, samples[i-1].pos)
	}

	for i := range n {
		var d [3]float64
		if closed && n > 2 {
			m := n - 1
			idx := i % m
			prev := samples[(idx+m-1)%m].pos
			next := samples[(idx+1)%m].pos
			d = [3]float64{next[0] - prev[0], 0, next[2] - prev[2]}
		} else {
			switch {
			case i == 0:
				d = [3]float64{samples[1].pos[0] - samples[0].pos[0], 0, samples[1].pos[2] - samples[0].pos[2]}
			case i == n-1:
				d = [3]float64{samples[n-1].pos[0] - samples[n-2].pos[0], 0, samples[n-1].pos[2] - samples[n-2].pos[2]}
			default:
				d = [3]float64{samples[i+1].pos[0] - samples[i-1].pos[0], 0, samples[i+1].pos[2] - samples[i-1].pos[2]}
			}
		}
		hLen := math.Hypot(d[0], d[2])
		if hLen < 1e-12 {
			if i > 0 {
				samples[i].tangent = samples[i-1].tangent
				samples[i].right = samples[i-1].right
				continue
			}
			d = [3]float64{0, 0, 1}
			hLen = 1
		}
		tx, tz := d[0]/hLen, d[2]/hLen
		// With Y-up and forward T=(tx, 0, tz), right vector R = up x T = (tz, 0, -tx)
		// Wait: verify cross product:
		// (0,1,0) x (tx,0,tz) = (1*tz - 0*0, 0*tx - 0*tz, 0*0 - 1*tx) = (tz, 0, -tx).
		// Check T x R: (tx,0,tz) x (tz,0,-tx) = (0, tz*tz + tx*tx, 0) = (0, +1, 0) = +Y UP!
		samples[i].tangent = [3]float64{tx, 0, tz}
		samples[i].right = [3]float64{tz, 0, -tx}
	}
	if closed && n > 1 {
		samples[n-1].tangent = samples[0].tangent
		samples[n-1].right = samples[0].right
	}
}

// buildRoadProfile builds the cross-section vertices from left (-offset) to right (+offset)
// with monotonic U coordinates in [0, 1] and COLOR_0 masks:
// R = center-to-edge mask, G = curb/shoulder mask, B = 0, A = soft edge fade.
func buildRoadProfile(mode RoadMode, width, shoulder, curbHeight float64) []roadProfilePoint {
	halfW := width * 0.5
	var raw []roadProfilePoint

	switch mode {
	case RoadModeRoad:
		crown := min(0.02, width*0.005)
		if curbHeight > 0 {
			sh := shoulder
			curbW := min(0.18, halfW*0.2)
			if sh > 0 && curbW > sh*0.45 {
				curbW = sh * 0.45
			}
			if sh > 0 {
				raw = []roadProfilePoint{
					{offset: -halfW - sh, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 1.0},
					{offset: -halfW - curbW, dy: curbHeight, color: [4]float32{0.25, 1.0, 0.0, 1.0}, edgeWeight: 0.25},
					{offset: -halfW, dy: curbHeight, color: [4]float32{0.35, 1.0, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: -halfW, dy: 0, color: [4]float32{0.45, 0.25, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: 0, dy: crown, color: [4]float32{1.0, 0.0, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: halfW, dy: 0, color: [4]float32{0.45, 0.25, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: halfW, dy: curbHeight, color: [4]float32{0.35, 1.0, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: halfW + curbW, dy: curbHeight, color: [4]float32{0.25, 1.0, 0.0, 1.0}, edgeWeight: 0.25},
					{offset: halfW + sh, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 1.0},
				}
			} else {
				raw = []roadProfilePoint{
					{offset: -halfW - curbW, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 1.0},
					{offset: -halfW - curbW, dy: curbHeight, color: [4]float32{0.25, 1.0, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: -halfW, dy: curbHeight, color: [4]float32{0.35, 1.0, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: -halfW, dy: 0, color: [4]float32{0.45, 0.25, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: 0, dy: crown, color: [4]float32{1.0, 0.0, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: halfW, dy: 0, color: [4]float32{0.45, 0.25, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: halfW, dy: curbHeight, color: [4]float32{0.35, 1.0, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: halfW + curbW, dy: curbHeight, color: [4]float32{0.25, 1.0, 0.0, 1.0}, edgeWeight: 0.0},
					{offset: halfW + curbW, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 1.0},
				}
			}
		} else if shoulder > 0 {
			raw = []roadProfilePoint{
				{offset: -halfW - shoulder, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 1.0},
				{offset: -halfW, dy: 0, color: [4]float32{0.45, 0.5, 0.0, 1.0}, edgeWeight: 0.0},
				{offset: 0, dy: crown, color: [4]float32{1.0, 0.0, 0.0, 1.0}, edgeWeight: 0.0},
				{offset: halfW, dy: 0, color: [4]float32{0.45, 0.5, 0.0, 1.0}, edgeWeight: 0.0},
				{offset: halfW + shoulder, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 1.0},
			}
		} else {
			raw = []roadProfilePoint{
				{offset: -halfW, dy: 0, color: [4]float32{0.0, 0.5, 0.0, 0.0}, edgeWeight: 1.0},
				{offset: -halfW * 0.5, dy: crown * 0.5, color: [4]float32{0.6, 0.0, 0.0, 1.0}, edgeWeight: 0.0},
				{offset: 0, dy: crown, color: [4]float32{1.0, 0.0, 0.0, 1.0}, edgeWeight: 0.0},
				{offset: halfW * 0.5, dy: crown * 0.5, color: [4]float32{0.6, 0.0, 0.0, 1.0}, edgeWeight: 0.0},
				{offset: halfW, dy: 0, color: [4]float32{0.0, 0.5, 0.0, 0.0}, edgeWeight: 1.0},
			}
		}

	case RoadModePath:
		crown := min(0.015, width*0.004)
		if shoulder > 0 {
			raw = []roadProfilePoint{
				{offset: -halfW - shoulder, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 1.0},
				{offset: -halfW, dy: 0, color: [4]float32{0.5, 0.5, 0.0, 0.85}, edgeWeight: 0.5},
				{offset: 0, dy: crown, color: [4]float32{1.0, 0.0, 0.0, 1.0}, edgeWeight: 0.0},
				{offset: halfW, dy: 0, color: [4]float32{0.5, 0.5, 0.0, 0.85}, edgeWeight: 0.5},
				{offset: halfW + shoulder, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 1.0},
			}
		} else {
			raw = []roadProfilePoint{
				{offset: -halfW, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 1.0},
				{offset: -halfW * 0.5, dy: crown * 0.5, color: [4]float32{0.6, 0.25, 0.0, 0.85}, edgeWeight: 0.5},
				{offset: 0, dy: crown, color: [4]float32{1.0, 0.0, 0.0, 1.0}, edgeWeight: 0.0},
				{offset: halfW * 0.5, dy: crown * 0.5, color: [4]float32{0.6, 0.25, 0.0, 0.85}, edgeWeight: 0.5},
				{offset: halfW, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 1.0},
			}
		}

	case RoadModeRiver:
		if shoulder > 0 {
			raw = []roadProfilePoint{
				{offset: -halfW - shoulder, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 0.0},
				{offset: -halfW, dy: 0, color: [4]float32{0.5, 0.6, 0.0, 0.85}, edgeWeight: 0.0},
				{offset: 0, dy: 0, color: [4]float32{1.0, 0.0, 0.0, 1.0}, edgeWeight: 0.0},
				{offset: halfW, dy: 0, color: [4]float32{0.5, 0.6, 0.0, 0.85}, edgeWeight: 0.0},
				{offset: halfW + shoulder, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 0.0},
			}
		} else {
			raw = []roadProfilePoint{
				{offset: -halfW, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 0.0},
				{offset: -halfW * 0.5, dy: 0, color: [4]float32{0.65, 0.3, 0.0, 0.9}, edgeWeight: 0.0},
				{offset: 0, dy: 0, color: [4]float32{1.0, 0.0, 0.0, 1.0}, edgeWeight: 0.0},
				{offset: halfW * 0.5, dy: 0, color: [4]float32{0.65, 0.3, 0.0, 0.9}, edgeWeight: 0.0},
				{offset: halfW, dy: 0, color: [4]float32{0.0, 1.0, 0.0, 0.0}, edgeWeight: 0.0},
			}
		}
	}

	// Assign monotonic U in [0, 1] by cumulative 2D profile arc length so even vertical curb faces have non-degenerate UVs.
	cum := make([]float64, len(raw))
	for i := 1; i < len(raw); i++ {
		do := raw[i].offset - raw[i-1].offset
		dy := raw[i].dy - raw[i-1].dy
		cum[i] = cum[i-1] + math.Hypot(do, dy)
	}
	totalU := cum[len(cum)-1]
	if totalU > 1e-12 {
		for i := range raw {
			raw[i].u = cum[i] / totalU
		}
	}
	raw[0].u = 0
	raw[len(raw)-1].u = 1
	return raw
}

func buildRoadRibbonMesh(
	norm normalizedRoadOptions,
	samples []roadCenterSample,
	profile []roadProfilePoint,
	tq *terrainHeightQuery,
	carvingTerrain bool,
) (render3d.Mesh, []math3d.Vec4, float64, float64, error) {
	mesh, minElev, maxElev := sweepRoadRibbon(norm, samples, profile, tq, carvingTerrain)
	vcolors := mesh.LinearColors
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
	recomputeSmoothNormals(&mesh, vertToWeld, nW)

	if err := regeneratePartTangents(&mesh); err != nil {
		return render3d.Mesh{}, nil, 0, 0, fmt.Errorf("road: tangents: %w", err)
	}
	return mesh, vcolors, minElev, maxElev, nil
}

// sweepRoadRibbon sweeps profile along samples, one ring of len(profile) vertices per sample, with UV0 (U across the profile, V the arc length over the width) and COLOR_0, and returns the mesh without normals or tangents and its elevation range.
func sweepRoadRibbon(
	norm normalizedRoadOptions,
	samples []roadCenterSample,
	profile []roadProfilePoint,
	tq *terrainHeightQuery,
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
		vCoord := float32((smp.arcLen / norm.width) * norm.uvScale)
		smoothDelta := smp.pos[1] - smp.rawY

		for _, pp := range profile {
			wx := smp.pos[0] + smp.right[0]*pp.offset
			wz := smp.pos[2] + smp.right[2]*pp.offset
			wy := smp.pos[1] + pp.dy + norm.lift

			// Project cross-section samples onto the terrain when not flattening/carving the terrain.
			if tq != nil && !carvingTerrain {
				switch norm.mode {
				case RoadModePath:
					if hitY, ok := tq.sampleY(wx, wz); ok {
						wy = hitY + smoothDelta + pp.dy + norm.lift
					}
				case RoadModeRoad:
					if pp.edgeWeight > 0 {
						if hitY, ok := tq.sampleY(wx, wz); ok {
							targetY := hitY + pp.dy + norm.lift
							wy = lerpF64(wy, targetY, pp.edgeWeight)
						}
					}
				case RoadModeRiver:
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
			uvs = append(uvs, math3d.Vec2{X: float32(pp.u), Y: vCoord})
			vcolors = append(vcolors, math3d.Vec4{
				X: pp.color[0],
				Y: pp.color[1],
				Z: pp.color[2],
				W: pp.color[3],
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
	terrain *Scene,
	samples []roadCenterSample,
	width, blendWidth, carveDepth float64,
) (*Scene, int, error) {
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
		if s.pos[0] < minX {
			minX = s.pos[0]
		}
		if s.pos[0] > maxX {
			maxX = s.pos[0]
		}
		if s.pos[2] < minZ {
			minZ = s.pos[2]
		}
		if s.pos[2] > maxZ {
			maxZ = s.pos[2]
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
		p0 := samples[i].pos
		p1 := samples[i+1].pos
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
				t = clampF64(((vx-seg.x0)*seg.dx+(vz-seg.z0)*seg.dz)*seg.invLenSq, 0, 1)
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
			w = 1.0 - smoothstep(0, 1, (dist-halfW)/blendWidth)
		}
		if w <= 0 {
			return 0, 0, false
		}
		return bestCenterY - carveDepth, w, true
	}
	return carveTerrainWith(terrain, minX, maxX, minZ, maxZ, carve)
}

// carveTerrainWith clones terrain with its world transforms baked in and moves every vertex inside the XZ box [minX, maxX] x [minZ, maxZ] toward the height carve gives for it, by carve's weight, then recomputes the normals of the parts it moved within their smoothing groups. carve reports false for a vertex it leaves alone.
func carveTerrainWith(terrain *Scene, minX, maxX, minZ, maxZ float64, carve func(x, z float64) (targetY, w float64, ok bool)) (*Scene, int, error) {
	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(terrain.Built.Drawables))
	drawables := make([]*scenemodel.Drawable, 0, len(terrain.Built.Drawables))
	matNames := make(map[uint32]string)
	nextMeshID := uint32(1)
	nextMatID := uint32(1)
	matIDMap := make(map[uint32]uint32)
	carvedVertices := 0

	for di, d := range terrain.Built.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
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
			m := cloneMesh(p.Mesh)
			// Bake world transform into cloned mesh positions/normals so carved terrain stands alone cleanly.
			for i, vp := range m.Positions {
				m.Positions[i] = wm.TransformPoint(vp)
			}
			// Preserve smoothing groups (e.g. separate border skirt normals from top surface) before carving.
			vertToWeld, nW := smoothGroups(m)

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
				newY := lerpF64(vy, targetY, w)
				if math.Abs(newY-vy) > 1e-7 {
					m.Positions[i].Y = float32(newY)
					carvedVertices++
					partModified = true
				}
			}

			if partModified {
				recomputeSmoothNormals(&m, vertToWeld, nW)
				if len(m.UVs) == len(m.Positions) && len(m.UVs) > 0 {
					if err := regeneratePartTangents(&m); err != nil {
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
	return &Scene{
		Path:          "carved_terrain.glb",
		Built:         built,
		MaterialNames: matNames,
	}, carvedVertices, nil
}

func buildSinglePartRoadScene(nodeName string, roadPart scenemodel.Part) (*Scene, error) {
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
	return &Scene{
		Path:          nodeName + ".road.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: nodeName + "_mat"},
	}, nil
}

// combineTerrainAndRoad merges the carved terrain drawables and the road drawable into one Scene.
func combineTerrainAndRoad(carvedTerrain *Scene, roadName string, roadPart scenemodel.Part) (*Scene, error) {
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
				Mesh:         cloneMesh(p.Mesh),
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
	return &Scene{
		Path:          roadName + ".road.glb",
		Built:         built,
		MaterialNames: matNames,
	}, nil
}

func computeMaxGradePct(samples []roadCenterSample) float64 {
	maxG := 0.0
	for i := range len(samples) - 1 {
		p0, p1 := samples[i].pos, samples[i+1].pos
		dh := math.Hypot(p1[0]-p0[0], p1[2]-p0[2])
		if dh <= 1e-6 {
			continue
		}
		g := math.Abs(p1[1]-p0[1]) / dh * 100.0
		if g > maxG {
			maxG = g
		}
	}
	return maxG
}
