package scenewaterbody

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WaterbodyType identifies the procedural game waterbody geometry kind.
type WaterbodyType string

const (
	WaterbodyTypeRiver     WaterbodyType = "river"
	WaterbodyTypeWaterfall WaterbodyType = "waterfall"
	WaterbodyTypePond      WaterbodyType = "pond"
)

// Default and limit constants for procedural waterbody generation.
const (
	DefaultWaterbodyType        = WaterbodyTypeRiver
	DefaultWaterbodyWidth       = 4.0
	DefaultWaterbodyBankWidth   = 1.2
	DefaultWaterbodyHeight      = 8.0
	DefaultWaterbodyDropCurve   = 0.35
	DefaultWaterbodyDepth       = 1.5
	DefaultWaterbodyRadius      = 8.0
	DefaultWaterbodyRoughness   = 0.35
	DefaultWaterbodySubdiv      = 32
	MinWaterbodySubdiv          = 4
	MaxWaterbodySubdiv          = 256
	DefaultWaterbodyFlowmapSize = 512
	MinWaterbodyFlowmapSize     = 16
	MaxWaterbodyFlowmapSize     = 4096
)

var waterbodyTypes = []WaterbodyType{
	WaterbodyTypeRiver,
	WaterbodyTypeWaterfall,
	WaterbodyTypePond,
}

// WaterbodyTypes returns the canonical ordered list of supported waterbody types.
func WaterbodyTypes() []string {
	out := make([]string, len(waterbodyTypes))
	for i, t := range waterbodyTypes {
		out[i] = string(t)
	}
	return out
}

// ParseWaterbodyType validates and normalizes a waterbody type name.
func ParseWaterbodyType(name string) (WaterbodyType, error) {
	t := WaterbodyType(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(waterbodyTypes, t) {
		return t, nil
	}
	return "", fmt.Errorf("unknown waterbody type %q (valid: %s)", name, strings.Join(WaterbodyTypes(), ", "))
}

// WaterbodyOptions configures procedural river, waterfall, or pond mesh generation with baked shader vertex data (WaterMaskAttribute foam/depth/speed/fade and TEXCOORD_1 flow).
type WaterbodyOptions struct {
	Name        string        // base mesh and node name (default "waterbody")
	Type        WaterbodyType // river|waterfall|pond (default river)
	Points      [][3]float64  // 3D spline control points for river (optional; defaults to meandering descending spline)
	Width       float64       // river or waterfall width in metres (default 4.0)
	BankWidth   float64       // river bank width per side in metres when WithBed is true (default 1.2)
	Height      float64       // waterfall drop height in metres (default 8.0)
	DropCurve   float64       // waterfall horizontal throw / height ratio (default 0.35)
	PoolRadius  float64       // waterfall splash pool radius in metres (0 = auto-scaled from width)
	Depth       float64       // channel / pool / pond depth in metres (default 1.5)
	Radius      float64       // pond radius in metres (default 8.0)
	Roughness   *float64      // pond shoreline irregularity in [0, 1] (nil = 0.35)
	Subdiv      int           // subdivision resolution (default 32, range 4..256)
	WithBed     bool          // include sunken riverbed/bank channel or shoreline basin mesh
	WantFlowmap bool          // bake top-down 2D RG flowmap + B foam PNG texture
	FlowmapSize int           // flowmap texture resolution in pixels (default 512)
	Seed        int64         // deterministic seed
}

// WaterMaskAttribute is the custom vertex attribute (glTF `_WATER_MASK`, four floats) on every part kiln gen mesh waterbody builds, holding the mask a game's water shader reads: on the water R is the foam mask, G the normalized depth (0 shallow to 1 deep), B the flow speed and A the edge opacity fade; on the riverbed or basin R is 0, G the depth below the water surface, B the wetness and A 1.
const WaterMaskAttribute = "_WATER_MASK"

// WaterbodyStats summarizes a generated waterbody mesh and its baked shader attributes.
type WaterbodyStats struct {
	Type            string  `json:"type"`
	Seed            int64   `json:"seed"`
	Subdiv          int     `json:"subdiv"`
	WithBed         bool    `json:"withBed"`
	Parts           int     `json:"parts"`
	Vertices        int     `json:"vertices"`
	Triangles       int     `json:"triangles"`
	WaterVertices   int     `json:"waterVertices"`
	WaterTriangles  int     `json:"waterTriangles"`
	BedVertices     int     `json:"bedVertices,omitempty"`
	BedTriangles    int     `json:"bedTriangles,omitempty"`
	ArcLength       float64 `json:"arcLength,omitempty"`
	Width           float64 `json:"width,omitempty"`
	BankWidth       float64 `json:"bankWidth,omitempty"`
	Height          float64 `json:"height,omitempty"`
	DropCurve       float64 `json:"dropCurve,omitempty"`
	PoolRadius      float64 `json:"poolRadius,omitempty"`
	Radius          float64 `json:"radius,omitempty"`
	Depth           float64 `json:"depth"`
	Roughness       float64 `json:"roughness,omitempty"`
	MeanFoam        float64 `json:"meanFoam"`
	MaxFoam         float64 `json:"maxFoam"`
	MeanFlowSpeed   float64 `json:"meanFlowSpeed"`
	HasTangents     bool    `json:"hasTangents"`
	HasVertexColors bool    `json:"hasVertexColors"`
	MaskAttribute   string  `json:"maskAttribute,omitempty"` // custom vertex attribute holding the shader mask (R foam, G depth, B flow speed, A edge fade on the water; R 0, G depth below the surface, B wetness, A 1 on the bed), kept out of COLOR_0
	HasFlowUV1      bool    `json:"hasFlowUV1"`
	FlowmapSize     int     `json:"flowmapSize,omitempty"`
}

// WaterbodyResult holds the generated waterbody scene, optional top-down flowmap texture, and stats.
type WaterbodyResult struct {
	Scene   *sceneclothedit1.Scene
	FlowMap *image.NRGBA
	Stats   WaterbodyStats
}

type normalizedWaterbodyOptions struct {
	name        string
	wbType      WaterbodyType
	points      [][3]float64
	width       float64
	bankWidth   float64
	height      float64
	dropCurve   float64
	poolRadius  float64
	depth       float64
	radius      float64
	roughness   float64
	subdiv      int
	withBed     bool
	wantFlowmap bool
	flowmapSize int
	seed        int64
}

type wbPartSpec struct {
	name    string
	isWater bool
	mesh    render3d.Mesh
	vcolors []math3d.Vec4
	mat     scenemodel.Material
	matName string
}

// BuildWaterbody generates a procedural river, waterfall, or pond mesh with game-engine
// shader vertex attributes:
//   - WaterMaskAttribute (not COLOR_0, which glTF multiplies into the base colour): R=foam mask, G=normalized depth (0 shallow -> 1 deep), B=flow speed, A=edge opacity fade
//   - TEXCOORD_1: normalized 2D world-space flow direction (fx, fz) encoded as (0.5 + 0.5*dir)
//   - Optional top-down 2D RG flowmap + B foam PNG texture.
func BuildWaterbody(opts WaterbodyOptions) (*WaterbodyResult, error) {
	norm, err := normalizeWaterbodyOptions(opts)
	if err != nil {
		return nil, err
	}

	var (
		parts     []wbPartSpec
		arcLength float64
	)

	switch norm.wbType {
	case WaterbodyTypeRiver:
		parts, arcLength, err = buildRiverWaterbody(norm)
	case WaterbodyTypeWaterfall:
		parts, err = buildWaterfallWaterbody(norm)
	case WaterbodyTypePond:
		parts, err = buildPondWaterbody(norm)
	default:
		return nil, fmt.Errorf("waterbody: unsupported type %q", norm.wbType)
	}
	if err != nil {
		return nil, err
	}

	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(parts))
	drawables := make([]*scenemodel.Drawable, 0, len(parts))
	matNames := make(map[uint32]string, len(parts))

	stats := WaterbodyStats{
		Type:            string(norm.wbType),
		Seed:            norm.seed,
		Subdiv:          norm.subdiv,
		WithBed:         norm.withBed,
		Depth:           scenescatter.Round6(norm.depth),
		HasTangents:     true,
		HasVertexColors: true,
		MaskAttribute:   WaterMaskAttribute,
		HasFlowUV1:      true,
	}

	switch norm.wbType {
	case WaterbodyTypeRiver:
		stats.ArcLength = scenescatter.Round6(arcLength)
		stats.Width = scenescatter.Round6(norm.width)
		if norm.withBed {
			stats.BankWidth = scenescatter.Round6(norm.bankWidth)
		}
	case WaterbodyTypeWaterfall:
		stats.Width = scenescatter.Round6(norm.width)
		stats.Height = scenescatter.Round6(norm.height)
		stats.DropCurve = scenescatter.Round6(norm.dropCurve)
		stats.PoolRadius = scenescatter.Round6(norm.poolRadius)
	case WaterbodyTypePond:
		stats.Radius = scenescatter.Round6(norm.radius)
		stats.Roughness = scenescatter.Round6(norm.roughness)
	}

	var (
		foamSum      float64
		maxFoam      float64
		speedSum     float64
		waterVerts   int
		waterMeshes  []render3d.Mesh
		nextMeshID   uint32 = 1
		nextMatID    uint32 = 1
		matIDByTitle        = map[string]uint32{}
	)

	for i := range parts {
		ps := &parts[i]
		if err := sceneuvpack.RegeneratePartTangents(&ps.mesh); err != nil {
			return nil, fmt.Errorf("waterbody %s tangents: %w", ps.name, err)
		}
		if err := ps.mesh.Validate(); err != nil {
			return nil, fmt.Errorf("waterbody %s mesh invalid: %w", ps.name, err)
		}

		node := scene3d.NewNode(ps.name)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		objects[ps.name] = node

		matID, ok := matIDByTitle[ps.matName]
		if !ok {
			matID = nextMatID
			nextMatID++
			matIDByTitle[ps.matName] = matID
			matNames[matID] = ps.matName
		}

		mat := ps.mat
		mat.Name = ps.matName
		// The mask moves out of the colours into WaterMaskAttribute; ps.mesh keeps it in LinearColors for the flowmap bake.
		part := scenemodel.Part{
			Mesh:       scenescatter.MaskMesh(ps.mesh, WaterMaskAttribute),
			MeshID:     nextMeshID,
			MaterialID: matID,
			Material:   mat,
		}
		nextMeshID++

		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: ps.name,
			Parts:  []scenemodel.Part{part},
		})

		nv := len(ps.mesh.Positions)
		nt := len(ps.mesh.Indices) / 3
		stats.Parts++
		stats.Vertices += nv
		stats.Triangles += nt
		if len(ps.mesh.Tangents) != nv {
			stats.HasTangents = false
		}
		if len(part.VertexColors) != nv {
			stats.HasVertexColors = false
		}
		if scenescatter.MaskAttributeName(part.Mesh, WaterMaskAttribute) == "" {
			stats.MaskAttribute = ""
		}
		if len(ps.mesh.UV2s) != nv {
			stats.HasFlowUV1 = false
		}

		if ps.isWater {
			stats.WaterVertices += nv
			stats.WaterTriangles += nt
			waterVerts += nv
			waterMeshes = append(waterMeshes, ps.mesh)
			for _, c := range ps.vcolors {
				f := float64(c.X)
				foamSum += f
				if f > maxFoam {
					maxFoam = f
				}
				speedSum += float64(c.Z)
			}
		} else {
			stats.BedVertices += nv
			stats.BedTriangles += nt
		}
	}

	if waterVerts > 0 {
		stats.MeanFoam = scenescatter.Round6(foamSum / float64(waterVerts))
		stats.MaxFoam = scenescatter.Round6(maxFoam)
		stats.MeanFlowSpeed = scenescatter.Round6(speedSum / float64(waterVerts))
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(nextMeshID - 1),
		Materials: len(matIDByTitle),
	}

	sc := &sceneclothedit1.Scene{
		Path:          norm.name + ".waterbody.glb",
		Built:         built,
		MaterialNames: matNames,
	}

	var flowMap *image.NRGBA
	if norm.wantFlowmap {
		flowMap = bakeWaterbodyFlowmap(waterMeshes, norm.flowmapSize)
		stats.FlowmapSize = norm.flowmapSize
	}

	return &WaterbodyResult{
		Scene:   sc,
		FlowMap: flowMap,
		Stats:   stats,
	}, nil
}

func normalizeWaterbodyOptions(opts WaterbodyOptions) (normalizedWaterbodyOptions, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = "waterbody"
	}

	wbType := opts.Type
	if wbType == "" {
		wbType = DefaultWaterbodyType
	}
	parsed, err := ParseWaterbodyType(string(wbType))
	if err != nil {
		return normalizedWaterbodyOptions{}, err
	}
	wbType = parsed

	width := opts.Width
	if width == 0 {
		width = DefaultWaterbodyWidth
	}
	if width <= 0 || math.IsNaN(width) || math.IsInf(width, 0) {
		return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody: width must be > 0, got %v", width)
	}

	bankWidth := opts.BankWidth
	if bankWidth == 0 {
		bankWidth = DefaultWaterbodyBankWidth
	}
	if bankWidth < 0 || math.IsNaN(bankWidth) || math.IsInf(bankWidth, 0) {
		return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody: bank-width must be >= 0, got %v", bankWidth)
	}

	height := opts.Height
	if height == 0 {
		height = DefaultWaterbodyHeight
	}
	if height <= 0 || math.IsNaN(height) || math.IsInf(height, 0) {
		return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody: height must be > 0, got %v", height)
	}

	dropCurve := opts.DropCurve
	if dropCurve == 0 {
		dropCurve = DefaultWaterbodyDropCurve
	}
	if dropCurve <= 0 || dropCurve > 4.0 || math.IsNaN(dropCurve) || math.IsInf(dropCurve, 0) {
		return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody: drop-curve must be in (0, 4], got %v", dropCurve)
	}

	poolRadius := opts.PoolRadius
	if poolRadius == 0 {
		poolRadius = math.Max(width*0.9, 3.5)
	}
	if poolRadius <= 0 || math.IsNaN(poolRadius) || math.IsInf(poolRadius, 0) {
		return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody: pool-radius must be > 0, got %v", poolRadius)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = DefaultWaterbodyDepth
	}
	if depth <= 0 || math.IsNaN(depth) || math.IsInf(depth, 0) {
		return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody: depth must be > 0, got %v", depth)
	}

	radius := opts.Radius
	if radius == 0 {
		radius = DefaultWaterbodyRadius
	}
	if radius <= 0 || math.IsNaN(radius) || math.IsInf(radius, 0) {
		return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody: radius must be > 0, got %v", radius)
	}

	roughness := DefaultWaterbodyRoughness
	if opts.Roughness != nil {
		roughness = *opts.Roughness
	}
	if roughness < 0 || roughness > 1 || math.IsNaN(roughness) || math.IsInf(roughness, 0) {
		return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody: roughness must be in [0, 1], got %v", roughness)
	}

	subdiv := opts.Subdiv
	if subdiv == 0 {
		subdiv = DefaultWaterbodySubdiv
	}
	if subdiv < MinWaterbodySubdiv || subdiv > MaxWaterbodySubdiv {
		return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody: subdiv must be in [%d, %d], got %d", MinWaterbodySubdiv, MaxWaterbodySubdiv, subdiv)
	}

	flowmapSize := opts.FlowmapSize
	if flowmapSize == 0 {
		flowmapSize = DefaultWaterbodyFlowmapSize
	}
	if opts.WantFlowmap && (flowmapSize < MinWaterbodyFlowmapSize || flowmapSize > MaxWaterbodyFlowmapSize) {
		return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody: flowmap size must be in [%d, %d], got %d", MinWaterbodyFlowmapSize, MaxWaterbodyFlowmapSize, flowmapSize)
	}

	var pts [][3]float64
	if wbType == WaterbodyTypeRiver {
		if len(opts.Points) == 0 {
			pts = defaultRiverPoints()
		} else {
			if len(opts.Points) < 2 {
				return normalizedWaterbodyOptions{}, fmt.Errorf("waterbody river: need at least 2 control points, got %d", len(opts.Points))
			}
			pts = make([][3]float64, len(opts.Points))
			copy(pts, opts.Points)
		}
	}

	return normalizedWaterbodyOptions{
		name:        name,
		wbType:      wbType,
		points:      pts,
		width:       width,
		bankWidth:   bankWidth,
		height:      height,
		dropCurve:   dropCurve,
		poolRadius:  poolRadius,
		depth:       depth,
		radius:      radius,
		roughness:   roughness,
		subdiv:      subdiv,
		withBed:     opts.WithBed,
		wantFlowmap: opts.WantFlowmap,
		flowmapSize: flowmapSize,
		seed:        opts.Seed,
	}, nil
}

func defaultRiverPoints() [][3]float64 {
	return [][3]float64{
		{0, 2.0, 0},
		{6, 1.55, 2.5},
		{12, 1.05, -2.0},
		{18, 0.45, 2.0},
		{24, 0.0, 0.0},
	}
}

func wbWaterMaterial() scenemodel.Material {
	return scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.14, Y: 0.42, Z: 0.56, W: 0.85},
		Roughness: 0.08,
		Metallic:  0.0,
	}
}

func wbBedMaterial() scenemodel.Material {
	return scenemodel.Material{
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: 0.30, Y: 0.25, Z: 0.19, W: 1.0},
		Roughness:   0.90,
		Metallic:    0.0,
	}
}

// buildRiverWaterbody builds a spline-following water surface ribbon and optional sunken riverbed channel.
func buildRiverWaterbody(norm normalizedWaterbodyOptions) ([]wbPartSpec, float64, error) {
	segments := max(norm.subdiv, 8)
	samples, err := SampleRoadSplineUniform(norm.points, false, segments)
	if err != nil {
		return nil, 0, fmt.Errorf("waterbody river spline: %w", err)
	}
	nRows := len(samples)
	if nRows < 2 {
		return nil, 0, errors.New("waterbody river: spline produced fewer than 2 samples")
	}

	// Ensure even number of cross-section intervals so there is an exact centerline column.
	crossIntervals := max(8, (norm.subdiv/2)&^1)
	if crossIntervals > 48 {
		crossIntervals = 48
	}
	nCols := crossIntervals + 1

	seed := uint64(norm.seed) ^ 0x517cc1b727220a95
	arcLength := samples[nRows-1].ArcLen
	if arcLength <= 1e-6 {
		return nil, 0, errors.New("waterbody river: degenerate zero-length spline")
	}

	// Precompute per-row horizontal tangent, right vector, and downstream slope.
	rowTangents := make([][2]float64, nRows)
	rowRights := make([][2]float64, nRows)
	rowSlopes := make([]float64, nRows)
	for i := range nRows {
		tx, tz := samples[i].Tangent[0], samples[i].Tangent[2]
		hLen := math.Hypot(tx, tz)
		if hLen < 1e-8 {
			tx, tz = 1, 0
		} else {
			tx /= hLen
			tz /= hLen
		}
		rowTangents[i] = [2]float64{tx, tz}
		// Right-handed Y-up: tangent x up = (-tz, 0, tx).
		rowRights[i] = [2]float64{-tz, tx}

		// Local downward slope -dy/ds.
		i0 := max(0, i-1)
		i1 := min(nRows-1, i+1)
		ds := samples[i1].ArcLen - samples[i0].ArcLen
		if ds > 1e-6 {
			slope := -(samples[i1].Pos[1] - samples[i0].Pos[1]) / ds
			if slope > 0 {
				rowSlopes[i] = slope
			}
		}
	}

	// Build water surface ribbon.
	nVerts := nRows * nCols
	positions := make([]math3d.Vec3, nVerts)
	uvs := make([]math3d.Vec2, nVerts)
	uv2s := make([]math3d.Vec2, nVerts)
	vcolors := make([]math3d.Vec4, nVerts)

	for r := range nRows {
		center := samples[r].Pos
		tx, tz := rowTangents[r][0], rowTangents[r][1]
		rx, rz := rowRights[r][0], rowRights[r][1]
		slope := rowSlopes[r]
		rapids := scenesculpt.ClampF64(slope*4.0, 0, 1)

		// Mild organic width modulation along the stream.
		wMod := 1.0 + 0.06*wbNoise1D(samples[r].ArcLen*0.25, seed^0x1111)
		halfW := 0.5 * norm.width * wMod
		vCoord := samples[r].ArcLen / norm.width

		flowU := float32(0.5 + 0.5*tx)
		flowV := float32(0.5 + 0.5*tz)

		for c := range nCols {
			u := float64(c) / float64(crossIntervals)
			s := 2.0*u - 1.0 // -1 (left bank) .. 0 (center) .. +1 (right bank)
			edgeDist := 1.0 - math.Abs(s)

			px := center[0] + s*halfW*rx
			pz := center[2] + s*halfW*rz
			ripple := 0.015 * edgeDist * wbNoise2D(px*0.8, pz*0.8, seed^0x2222)
			py := center[1] + ripple

			depthNorm := scenesculpt.ClampF64(math.Pow(edgeDist, 0.75), 0, 1)
			bankFoam := math.Pow(1.0-edgeDist, 2.2)
			noiseMod := 0.85 + 0.15*(0.5+0.5*wbNoise2D(px*0.9, pz*0.9, seed^0x3333))
			foam := scenesculpt.ClampF64((0.82*bankFoam+0.55*rapids*(0.45+0.55*edgeDist))*noiseMod, 0, 1)
			speed := scenesculpt.ClampF64(0.25+0.55*rapids+0.20*edgeDist, 0, 1)
			opacity := sceneproctex.Smoothstep(0.0, 0.22, edgeDist)

			idx := r*nCols + c
			positions[idx] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
			// V runs downstream and columns from the left bank to the right, so U runs from the right bank for the river to read unmirrored from above.
			uvs[idx] = math3d.Vec2{X: float32(1 - u), Y: float32(vCoord)}
			uv2s[idx] = math3d.Vec2{X: flowU, Y: flowV}
			vcolors[idx] = math3d.Vec4{
				X: float32(foam),
				Y: float32(depthNorm),
				Z: float32(speed),
				W: float32(opacity),
			}
		}
	}

	indices := wbGridIndices(nRows, nCols)
	normals := wbComputeSmoothNormals(positions, indices)

	waterMesh := render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		UV2s:         uv2s,
		Indices:      indices,
		LinearColors: vcolors,
	}

	parts := []wbPartSpec{{
		name:    norm.name + "_water",
		isWater: true,
		mesh:    waterMesh,
		vcolors: vcolors,
		mat:     wbWaterMaterial(),
		matName: norm.name + "_water_mat",
	}}

	if norm.withBed {
		bedCols := max(12, crossIntervals+4)
		if bedCols%2 != 0 {
			bedCols++
		}
		bedNCols := bedCols + 1
		bedVerts := nRows * bedNCols
		bPos := make([]math3d.Vec3, bedVerts)
		bUV := make([]math3d.Vec2, bedVerts)
		bUV2 := make([]math3d.Vec2, bedVerts)
		bCol := make([]math3d.Vec4, bedVerts)

		for r := range nRows {
			center := samples[r].Pos
			tx, tz := rowTangents[r][0], rowTangents[r][1]
			rx, rz := rowRights[r][0], rowRights[r][1]
			wMod := 1.0 + 0.06*wbNoise1D(samples[r].ArcLen*0.25, seed^0x1111)
			halfW := 0.5 * norm.width * wMod
			totalHalf := halfW + norm.bankWidth
			vCoord := samples[r].ArcLen / (2.0 * totalHalf)
			flowU := float32(0.5 + 0.5*tx)
			flowV := float32(0.5 + 0.5*tz)

			for c := range bedNCols {
				u := float64(c) / float64(bedCols)
				s := 2.0*u - 1.0
				lat := s * totalHalf
				absLat := math.Abs(lat)

				var dy float64
				var wetness float64
				if absLat <= halfW {
					// Sunken U-shaped riverbed below water surface.
					t := absLat / math.Max(halfW, 1e-6)
					dy = -norm.depth * (1.0 - t*t)
					wetness = 1.0
				} else {
					// Sloped bank rising above water surface.
					t := (absLat - halfW) / math.Max(norm.bankWidth, 1e-6)
					bankHeight := 0.25*norm.depth + 0.15
					dy = bankHeight * sceneproctex.Smoothstep(0.0, 1.0, t)
					wetness = 1.0 - sceneproctex.Smoothstep(0.0, 0.5, t)
				}

				px := center[0] + lat*rx
				pz := center[2] + lat*rz
				bedNoise := 0.06 * norm.depth * wbNoise2D(px*0.6, pz*0.6, seed^0x4444)
				py := center[1] + dy + bedNoise

				idx := r*bedNCols + c
				bPos[idx] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
				bUV[idx] = math3d.Vec2{X: float32(1 - u), Y: float32(vCoord)}
				bUV2[idx] = math3d.Vec2{X: flowU, Y: flowV}
				bCol[idx] = math3d.Vec4{
					X: 0,
					Y: float32(scenesculpt.ClampF64(-dy/math.Max(norm.depth, 1e-6), 0, 1)),
					Z: float32(wetness),
					W: 1.0,
				}
			}
		}

		bIdx := wbGridIndices(nRows, bedNCols)
		bNorm := wbComputeSmoothNormals(bPos, bIdx)
		bedMesh := render3d.Mesh{
			Positions:    bPos,
			Normals:      bNorm,
			UVs:          bUV,
			UV2s:         bUV2,
			Indices:      bIdx,
			LinearColors: bCol,
		}
		parts = append(parts, wbPartSpec{
			name:    norm.name + "_bed",
			isWater: false,
			mesh:    bedMesh,
			vcolors: bCol,
			mat:     wbBedMaterial(),
			matName: norm.name + "_bed_mat",
		})
	}

	return parts, arcLength, nil
}

// buildWaterfallWaterbody builds a curved lip crest + plunging vertical water curtain + frothy splash pool
// (and optional rocky pool basin bed).
func buildWaterfallWaterbody(norm normalizedWaterbodyOptions) ([]wbPartSpec, error) {
	seed := uint64(norm.seed) ^ 0x9e3779b97f4a7c15
	rows := max(norm.subdiv, 16)
	crossIntervals := max(8, (norm.subdiv/2)&^1)
	if crossIntervals > 48 {
		crossIntervals = 48
	}
	nCols := crossIntervals + 1

	H := norm.height
	W := norm.width
	forwardThrow := H * norm.dropCurve
	lipRadius := math.Min(0.18*H, math.Min(1.2, 0.45*forwardThrow))
	approachLen := math.Max(0.25*W, 0.8)

	// Build centerline profile (z, y, arcLen, phase) for the curved lip crest + parabolic plunge.
	type wfRow struct {
		y, z   float64
		arcLen float64
		t      float64 // 0..1 along entire curtain
		crest  float64 // 0..1 crest lip intensity
		plunge float64 // 0..1 plunge progress
	}
	profile := make([]wfRow, rows+1)
	tLipStart := 0.14
	tLipEnd := 0.28
	zLipStart := 0.0
	zLipEnd := lipRadius
	yLipEnd := H - lipRadius

	for r := range rows + 1 {
		t := float64(r) / float64(rows)
		var y, z, crest, plunge float64
		switch {
		case t < tLipStart:
			// Approach stream leading to the crest lip.
			a := t / tLipStart
			z = -approachLen * (1.0 - a)
			y = H
			crest = sceneproctex.Smoothstep(0.4, 1.0, a) * 0.65
			plunge = 0
		case t <= tLipEnd:
			// Curved quarter-arc lip crest transitioning from horizontal to steep plunge.
			a := (t - tLipStart) / (tLipEnd - tLipStart)
			theta := a * (0.42 * math.Pi)
			z = zLipStart + lipRadius*math.Sin(theta)
			y = (H - lipRadius) + lipRadius*math.Cos(theta)
			crest = 1.0 - 0.35*math.Abs(2.0*a-1.0)
			plunge = 0.08 * a
		default:
			// Parabolic gravity plunge from lip end down to y = 0 at z = forwardThrow.
			p := (t - tLipEnd) / (1.0 - tLipEnd)
			z0 := zLipStart + lipRadius*math.Sin(0.42*math.Pi)
			y0 := (H - lipRadius) + lipRadius*math.Cos(0.42*math.Pi)
			_ = zLipEnd
			_ = yLipEnd
			z = z0 + (forwardThrow-z0)*p
			// Parabolic drop y(0)=y0, y(1)=0 with smooth initial downward slope.
			y = y0 * (1.0 - (0.35*p + 0.65*p*p))
			if r == rows {
				y = 0
			}
			crest = math.Exp(-math.Pow(p/0.12, 2)) * 0.65
			plunge = 0.08 + 0.92*p
		}
		profile[r] = wfRow{y: y, z: z, t: t, crest: crest, plunge: plunge}
		if r > 0 {
			dy := profile[r].y - profile[r-1].y
			dz := profile[r].z - profile[r-1].z
			profile[r].arcLen = profile[r-1].arcLen + math.Hypot(dy, dz)
		}
	}

	// Curtain mesh vertices.
	nRows := rows + 1
	nVerts := nRows * nCols
	cPos := make([]math3d.Vec3, nVerts)
	cUV := make([]math3d.Vec2, nVerts)
	cUV2 := make([]math3d.Vec2, nVerts)
	cCol := make([]math3d.Vec4, nVerts)

	for r := range nRows {
		pr := profile[r]
		localW := W * (1.0 + 0.12*pr.plunge*pr.plunge)
		vCoord := pr.arcLen / W

		for c := range nCols {
			u := float64(c) / float64(crossIntervals)
			s := 2.0*u - 1.0 // -1..+1 along X
			edgeDist := 1.0 - math.Abs(s)

			px := s * 0.5 * localW
			// Subtle organic sheet ripples & spray waviness along the falling water.
			ripple := 0.04 * W * pr.plunge * edgeDist * wbNoise2D(px*1.1, pr.arcLen*0.9, seed^0x1357)
			pz := pr.z + ripple
			py := pr.y

			// Flow vector points primarily +Z with mild outward fan.
			fx := 0.16 * s * pr.plunge
			fz := 1.0
			fLen := math.Hypot(fx, fz)
			fx /= fLen
			fz /= fLen

			// Foam: high at curved crest lip, aerated streaks on curtain, very high at bottom impact.
			impactZone := math.Exp(-math.Pow((1.0-pr.t)/0.10, 2))
			streakNoise := 0.5 + 0.5*wbNoise2D(px*2.2, pr.arcLen*0.45, seed^0x2468)
			curtainFoam := pr.plunge * (0.38 + 0.30*streakNoise)
			edgeFoam := 0.45 * math.Pow(1.0-edgeDist, 2.0)
			foam := scenesculpt.ClampF64(math.Max(math.Max(0.84*pr.crest, 0.96*impactZone), curtainFoam+edgeFoam), 0, 1)

			depthNorm := scenesculpt.ClampF64((0.65-0.30*pr.plunge)*(0.35+0.65*edgeDist), 0, 1)
			speed := scenesculpt.ClampF64(0.32+0.68*sceneproctex.Smoothstep(0.08, 0.95, pr.t), 0, 1)
			opacity := sceneproctex.Smoothstep(0.0, 0.18, edgeDist)

			idx := r*nCols + c
			cPos[idx] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
			cUV[idx] = math3d.Vec2{X: float32(u), Y: float32(vCoord)}
			cUV2[idx] = math3d.Vec2{X: float32(0.5 + 0.5*fx), Y: float32(0.5 + 0.5*fz)}
			cCol[idx] = math3d.Vec4{
				X: float32(foam),
				Y: float32(depthNorm),
				Z: float32(speed),
				W: float32(opacity),
			}
		}
	}

	// Winding check for curtain:
	// +u is +X, +v (increasing r) is +Z (at top) and -Y (on plunge).
	// (+X) x (+Z) = -Y, so reverse winding (v00, v01, v11, v00, v11, v10) gives (+Z) x (+X) = +Y at top
	// and (-Y) x (+X) = +Z on the plunging vertical sheet (outward!).
	cIdx := wbGridIndicesFlipped(nRows, nCols)
	cNorm := wbComputeSmoothNormals(cPos, cIdx)

	curtainMesh := render3d.Mesh{
		Positions:    cPos,
		Normals:      cNorm,
		UVs:          cUV,
		UV2s:         cUV2,
		Indices:      cIdx,
		LinearColors: cCol,
	}

	// Part 2: Frothy splash pool disc at y = 0 centered around (0, 0, forwardThrow).
	poolCenterZ := forwardThrow
	poolR := norm.poolRadius
	poolRings := max(norm.subdiv/2, 8)
	poolSectors := max(norm.subdiv, 16)
	poolRough := 0.12

	poolMesh, poolCol := buildOrganicWaterDisc(
		0, poolCenterZ, poolR, poolRough, poolRings, poolSectors, seed^0x7777,
		func(px, pz, rNorm, angle float64) (y float64, foam, depthNorm, speed, opacity, fx, fz float64) {
			// Distance to the curtain impact line x in [-W/2, W/2], z = poolCenterZ.
			clampedX := scenesculpt.ClampF64(px, -0.5*W, 0.5*W)
			dImpact := math.Hypot(px-clampedX, pz-poolCenterZ)
			splashRing := math.Exp(-math.Pow(dImpact/math.Max(0.40*W, 0.8), 2))

			shoreFoam := math.Pow(rNorm, 2.8) * 0.65
			nMod := 0.85 + 0.15*(0.5+0.5*wbNoise2D(px*1.2, pz*1.2, seed^0x8888))
			foam = scenesculpt.ClampF64(math.Max(0.96*splashRing, shoreFoam)*nMod, 0, 1)

			depthNorm = scenesculpt.ClampF64(1.0-rNorm*rNorm, 0, 1)
			speed = scenesculpt.ClampF64(0.18+0.78*splashRing, 0, 1)
			opacity = sceneproctex.Smoothstep(0.0, 0.22, 1.0-rNorm)

			// Outward radial flow away from the impact center.
			dx, dz := px, pz-poolCenterZ
			dLen := math.Hypot(dx, dz)
			if dLen < 1e-6 {
				fx, fz = 0, 1
			} else {
				fx, fz = dx/dLen, dz/dLen
			}
			// Subtle surface agitation near the splash zone, calm at shoreline.
			y = 0.03 * splashRing * (1.0 - rNorm) * wbNoise2D(px*1.8, pz*1.8, seed^0x9999)
			return
		},
	)

	waterMat := wbWaterMaterial()
	waterMat.DoubleSided = true // the sheet of falling water is seen from behind too
	parts := []wbPartSpec{
		{
			name:    norm.name + "_curtain",
			isWater: true,
			mesh:    curtainMesh,
			vcolors: cCol,
			mat:     waterMat,
			matName: norm.name + "_water_mat",
		},
		{
			name:    norm.name + "_pool",
			isWater: true,
			mesh:    poolMesh,
			vcolors: poolCol,
			mat:     waterMat,
			matName: norm.name + "_water_mat",
		},
	}

	if norm.withBed {
		bedMesh, bedCol := buildOrganicBasinBed(
			0, poolCenterZ, poolR, poolRough, norm.depth, poolRings+2, poolSectors, seed^0x7777,
		)
		parts = append(parts, wbPartSpec{
			name:    norm.name + "_bed",
			isWater: false,
			mesh:    bedMesh,
			vcolors: bedCol,
			mat:     wbBedMaterial(),
			matName: norm.name + "_bed_mat",
		})
	}

	return parts, nil
}

// buildPondWaterbody builds an organic noise-perturbed lake/pond water disc and optional
// gently sloped shoreline basin.
func buildPondWaterbody(norm normalizedWaterbodyOptions) ([]wbPartSpec, error) {
	seed := uint64(norm.seed) ^ 0xc2b2ae3d27d4eb4f
	rings := max(norm.subdiv/2, 8)
	sectors := max(norm.subdiv, 16)

	waterMesh, waterCol := buildOrganicWaterDisc(
		0, 0, norm.radius, norm.roughness, rings, sectors, seed,
		func(px, pz, rNorm, angle float64) (y float64, foam, depthNorm, speed, opacity, fx, fz float64) {
			nMod := 0.80 + 0.20*(0.5+0.5*wbNoise2D(px*0.7, pz*0.7, seed^0x5555))
			shoreFoam := math.Pow(rNorm, 3.0) * 0.82
			foam = scenesculpt.ClampF64((0.03+shoreFoam)*nMod, 0, 1)

			depthNorm = scenesculpt.ClampF64(math.Pow(1.0-rNorm*rNorm, 0.85), 0, 1)
			// Gentle mid-pond circulation speed.
			speed = scenesculpt.ClampF64(0.10+0.14*4.0*rNorm*(1.0-rNorm), 0, 1)
			opacity = sceneproctex.Smoothstep(0.0, 0.25, 1.0-rNorm)

			// Gentle swirl + slight breeze drift.
			swirlX := -math.Sin(angle)
			swirlZ := math.Cos(angle)
			fx = 0.70*swirlX + 0.30
			fz = 0.70*swirlZ + 0.15
			fLen := math.Hypot(fx, fz)
			if fLen > 1e-6 {
				fx /= fLen
				fz /= fLen
			}
			y = 0.012 * (1.0 - rNorm) * wbNoise2D(px*0.9, pz*0.9, seed^0x6666)
			return
		},
	)

	parts := []wbPartSpec{{
		name:    norm.name + "_water",
		isWater: true,
		mesh:    waterMesh,
		vcolors: waterCol,
		mat:     wbWaterMaterial(),
		matName: norm.name + "_water_mat",
	}}

	if norm.withBed {
		bedMesh, bedCol := buildOrganicBasinBed(
			0, 0, norm.radius, norm.roughness, norm.depth, rings+2, sectors, seed,
		)
		parts = append(parts, wbPartSpec{
			name:    norm.name + "_bed",
			isWater: false,
			mesh:    bedMesh,
			vcolors: bedCol,
			mat:     wbBedMaterial(),
			matName: norm.name + "_bed_mat",
		})
	}

	return parts, nil
}

// wbOrganicRadius returns a smooth, strictly periodic noise-perturbed radius for angle in [0, 2*pi).
func wbOrganicRadius(angle, baseRadius, roughness float64, seed uint64) float64 {
	if roughness <= 1e-9 {
		return baseRadius
	}
	harmonics := []struct {
		k   float64
		amp float64
		xor uint64
	}{
		{2, 0.24, 0x101},
		{3, 0.18, 0x202},
		{4, 0.11, 0x303},
		{5, 0.07, 0x404},
		{7, 0.04, 0x505},
	}
	delta := 0.0
	for _, h := range harmonics {
		phase := sceneproctex.Hash2D(int(h.k), 1, seed^h.xor) * 2.0 * math.Pi
		delta += h.amp * math.Sin(h.k*angle+phase)
	}
	scale := scenesculpt.ClampF64(1.0+roughness*delta, 0.45, 1.45)
	return baseRadius * scale
}

type wbDiscEvalFunc func(px, pz, rNorm, angle float64) (y, foam, depthNorm, speed, opacity, fx, fz float64)

func buildOrganicWaterDisc(
	cx, cz, radius, roughness float64,
	rings, sectors int,
	seed uint64,
	eval wbDiscEvalFunc,
) (render3d.Mesh, []math3d.Vec4) {
	nVerts := 1 + rings*sectors
	positions := make([]math3d.Vec3, nVerts)
	uvs := make([]math3d.Vec2, nVerts)
	uv2s := make([]math3d.Vec2, nVerts)
	vcolors := make([]math3d.Vec4, nVerts)

	invSpan := 1.0 / (2.0 * radius * 1.45)

	// Center vertex (index 0).
	cy, cFoam, cDepth, cSpeed, cOp, cFx, cFz := eval(cx, cz, 0, 0)
	positions[0] = math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}
	uvs[0] = math3d.Vec2{X: 0.5, Y: 0.5}
	uv2s[0] = math3d.Vec2{X: float32(0.5 + 0.5*cFx), Y: float32(0.5 + 0.5*cFz)}
	vcolors[0] = math3d.Vec4{X: float32(cFoam), Y: float32(cDepth), Z: float32(cSpeed), W: float32(cOp)}

	for ring := 1; ring <= rings; ring++ {
		rNorm := float64(ring) / float64(rings)
		for sec := range sectors {
			angle := float64(sec) / float64(sectors) * 2.0 * math.Pi
			rEdge := wbOrganicRadius(angle, radius, roughness, seed)
			r := rNorm * rEdge
			px := cx + r*math.Cos(angle)
			pz := cz + r*math.Sin(angle)

			py, foam, depthNorm, speed, op, fx, fz := eval(px, pz, rNorm, angle)
			idx := 1 + (ring-1)*sectors + sec
			positions[idx] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
			uvs[idx] = math3d.Vec2{
				X: float32(0.5 + (px-cx)*invSpan),
				Y: float32(0.5 + (pz-cz)*invSpan),
			}
			uv2s[idx] = math3d.Vec2{
				X: float32(0.5 + 0.5*fx),
				Y: float32(0.5 + 0.5*fz),
			}
			vcolors[idx] = math3d.Vec4{
				X: float32(foam),
				Y: float32(depthNorm),
				Z: float32(speed),
				W: float32(op),
			}
		}
	}

	indices := wbPolarDiscIndices(rings, sectors)
	normals := wbComputeSmoothNormals(positions, indices)

	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		UV2s:         uv2s,
		Indices:      indices,
		LinearColors: vcolors,
	}
	return mesh, vcolors
}

func buildOrganicBasinBed(
	cx, cz, radius, roughness, depth float64,
	rings, sectors int,
	seed uint64,
) (render3d.Mesh, []math3d.Vec4) {
	nVerts := 1 + rings*sectors
	positions := make([]math3d.Vec3, nVerts)
	uvs := make([]math3d.Vec2, nVerts)
	uv2s := make([]math3d.Vec2, nVerts)
	vcolors := make([]math3d.Vec4, nVerts)

	rimFactor := 1.28
	invSpan := 1.0 / (2.0 * radius * rimFactor * 1.45)

	// Center bottom vertex.
	positions[0] = math3d.Vec3{X: float32(cx), Y: float32(-depth), Z: float32(cz)}
	uvs[0] = math3d.Vec2{X: 0.5, Y: 0.5}
	uv2s[0] = math3d.Vec2{X: 0.5, Y: 0.5}
	vcolors[0] = math3d.Vec4{X: 0, Y: 1, Z: 1, W: 1}

	for ring := 1; ring <= rings; ring++ {
		tOuter := float64(ring) / float64(rings) * rimFactor // 0..1.28
		for sec := range sectors {
			angle := float64(sec) / float64(sectors) * 2.0 * math.Pi
			rEdge := wbOrganicRadius(angle, radius, roughness, seed)
			r := tOuter * rEdge
			px := cx + r*math.Cos(angle)
			pz := cz + r*math.Sin(angle)

			var py, wetness float64
			if tOuter <= 1.0 {
				py = -depth * (1.0 - tOuter*tOuter)
				wetness = 1.0
			} else {
				uBank := (tOuter - 1.0) / (rimFactor - 1.0)
				py = (0.28*depth + 0.15) * sceneproctex.Smoothstep(0.0, 1.0, uBank)
				wetness = 1.0 - sceneproctex.Smoothstep(0.0, 0.5, uBank)
			}
			py += 0.05 * depth * wbNoise2D(px*0.5, pz*0.5, seed^0xabcd)

			idx := 1 + (ring-1)*sectors + sec
			positions[idx] = math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
			uvs[idx] = math3d.Vec2{
				X: float32(0.5 + (px-cx)*invSpan),
				Y: float32(0.5 + (pz-cz)*invSpan),
			}
			uv2s[idx] = math3d.Vec2{X: 0.5, Y: 0.5}
			vcolors[idx] = math3d.Vec4{
				X: 0,
				Y: float32(scenesculpt.ClampF64(-py/math.Max(depth, 1e-6), 0, 1)),
				Z: float32(wetness),
				W: 1.0,
			}
		}
	}

	indices := wbPolarDiscIndices(rings, sectors)
	normals := wbComputeSmoothNormals(positions, indices)

	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		UV2s:         uv2s,
		Indices:      indices,
		LinearColors: vcolors,
	}
	return mesh, vcolors
}

// wbGridIndices builds upward-facing triangle indices for a (rows x cols) grid where
// +col is along right and +row is along tangent (so +col x +row = +Y).
func wbGridIndices(nRows, nCols int) []uint32 {
	indices := make([]uint32, 0, (nRows-1)*(nCols-1)*6)
	for r := range nRows - 1 {
		row0 := uint32(r * nCols)
		row1 := uint32((r + 1) * nCols)
		for c := range nCols - 1 {
			v00 := row0 + uint32(c)
			v10 := v00 + 1
			v01 := row1 + uint32(c)
			v11 := v01 + 1
			indices = append(indices, v00, v10, v11, v00, v11, v01)
		}
	}
	return indices
}

// wbGridIndicesFlipped builds triangle indices with opposite winding (for waterfall curtain
// where +col is +X and +row is +Z/-Y, so +row x +col points +Y/+Z outward).
func wbGridIndicesFlipped(nRows, nCols int) []uint32 {
	indices := make([]uint32, 0, (nRows-1)*(nCols-1)*6)
	for r := range nRows - 1 {
		row0 := uint32(r * nCols)
		row1 := uint32((r + 1) * nCols)
		for c := range nCols - 1 {
			v00 := row0 + uint32(c)
			v10 := v00 + 1
			v01 := row1 + uint32(c)
			v11 := v01 + 1
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}
	return indices
}

// wbPolarDiscIndices builds upward-facing (+Y) triangle indices for a polar disc
// where angle increases from +X toward +Z (clockwise from above, so center -> next -> curr is +Y).
func wbPolarDiscIndices(rings, sectors int) []uint32 {
	indices := make([]uint32, 0, sectors*3+(rings-1)*sectors*6)
	// Inner fan around center vertex 0.
	for s := range sectors {
		curr := uint32(1 + s)
		next := uint32(1 + (s+1)%sectors)
		indices = append(indices, 0, next, curr)
	}
	// Concentric quad rings.
	for ring := 1; ring < rings; ring++ {
		innerBase := uint32(1 + (ring-1)*sectors)
		outerBase := uint32(1 + ring*sectors)
		for s := range sectors {
			sn := uint32((s + 1) % sectors)
			i0 := innerBase + uint32(s)
			i1 := innerBase + sn
			o0 := outerBase + uint32(s)
			o1 := outerBase + sn
			indices = append(indices, i0, i1, o1, i0, o1, o0)
		}
	}
	return indices
}

// wbComputeSmoothNormals computes area-weighted vertex normals from triangle geometry.
func wbComputeSmoothNormals(positions []math3d.Vec3, indices []uint32) []math3d.Vec3 {
	acc := make([][3]float64, len(positions))
	for i := 0; i+2 < len(indices); i += 3 {
		i0, i1, i2 := indices[i], indices[i+1], indices[i+2]
		p0, p1, p2 := positions[i0], positions[i1], positions[i2]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		nx := e1y*e2z - e1z*e2y
		ny := e1z*e2x - e1x*e2z
		nz := e1x*e2y - e1y*e2x
		acc[i0][0] += nx
		acc[i0][1] += ny
		acc[i0][2] += nz
		acc[i1][0] += nx
		acc[i1][1] += ny
		acc[i1][2] += nz
		acc[i2][0] += nx
		acc[i2][1] += ny
		acc[i2][2] += nz
	}
	out := make([]math3d.Vec3, len(positions))
	for i, n := range acc {
		l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
		if l < 1e-12 {
			out[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
		} else {
			out[i] = math3d.Vec3{X: float32(n[0] / l), Y: float32(n[1] / l), Z: float32(n[2] / l)}
		}
	}
	return out
}

// bakeWaterbodyFlowmap rasterizes the water meshes top-down onto a square RGBA texture:
// R = 0.5 + 0.5*flowX, G = 0.5 + 0.5*flowZ, B = foam mask, A = 255.
func bakeWaterbodyFlowmap(meshes []render3d.Mesh, size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	nPix := size * size
	covered := make([]bool, nPix)
	yBuf := make([]float64, nPix)
	rBuf := make([]float64, nPix)
	gBuf := make([]float64, nPix)
	bBuf := make([]float64, nPix)
	for i := range nPix {
		yBuf[i] = math.Inf(-1)
		rBuf[i] = 0.5
		gBuf[i] = 0.5
		bBuf[i] = 0.0
	}

	minX, maxX := math.Inf(1), math.Inf(-1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	for _, m := range meshes {
		for _, p := range m.Positions {
			x, z := float64(p.X), float64(p.Z)
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if z < minZ {
				minZ = z
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minX, 1) {
		for py := range size {
			for px := range size {
				img.SetNRGBA(px, py, color.NRGBA{R: 128, G: 128, B: 0, A: 255})
			}
		}
		return img
	}

	spanX := maxX - minX
	spanZ := maxZ - minZ
	span := math.Max(spanX, spanZ)
	if span < 1e-6 {
		span = 1.0
	}
	pad := 0.05 * span
	totalSpan := span + 2.0*pad
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	originX := cx - 0.5*totalSpan
	originZ := cz - 0.5*totalSpan
	scale := float64(size) / totalSpan

	// Rasterize all water surface triangles in XZ.
	for _, m := range meshes {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]

			x0, z0 := (float64(p0.X)-originX)*scale, (float64(p0.Z)-originZ)*scale
			x1, z1 := (float64(p1.X)-originX)*scale, (float64(p1.Z)-originZ)*scale
			x2, z2 := (float64(p2.X)-originX)*scale, (float64(p2.Z)-originZ)*scale

			area := (x1-x0)*(z2-z0) - (x2-x0)*(z1-z0)
			if math.Abs(area) < 1e-9 {
				continue
			}
			invArea := 1.0 / area

			pxMin := max(0, int(math.Floor(math.Min(x0, math.Min(x1, x2)))))
			pxMax := min(size-1, int(math.Ceil(math.Max(x0, math.Max(x1, x2)))))
			pyMin := max(0, int(math.Floor(math.Min(z0, math.Min(z1, z2)))))
			pyMax := min(size-1, int(math.Ceil(math.Max(z0, math.Max(z1, z2)))))

			f0, f1, f2 := m.UV2s[i0], m.UV2s[i1], m.UV2s[i2]
			c0, c1, c2 := m.LinearColors[i0], m.LinearColors[i1], m.LinearColors[i2]

			for py := pyMin; py <= pyMax; py++ {
				sy := float64(py) + 0.5
				for px := pxMin; px <= pxMax; px++ {
					sx := float64(px) + 0.5
					w0 := ((x1-sx)*(z2-sy) - (x2-sx)*(z1-sy)) * invArea
					w1 := ((x2-sx)*(z0-sy) - (x0-sx)*(z2-sy)) * invArea
					w2 := 1.0 - w0 - w1
					if w0 < -1e-5 || w1 < -1e-5 || w2 < -1e-5 {
						continue
					}
					w0 = scenesculpt.ClampF64(w0, 0, 1)
					w1 = scenesculpt.ClampF64(w1, 0, 1)
					w2 = scenesculpt.ClampF64(w2, 0, 1)
					wSum := w0 + w1 + w2
					if wSum <= 1e-9 {
						continue
					}
					w0 /= wSum
					w1 /= wSum
					w2 /= wSum

					y := w0*float64(p0.Y) + w1*float64(p1.Y) + w2*float64(p2.Y)
					foam := w0*float64(c0.X) + w1*float64(c1.X) + w2*float64(c2.X)
					idx := py*size + px
					if !covered[idx] || y >= yBuf[idx] {
						yBuf[idx] = y
						rBuf[idx] = w0*float64(f0.X) + w1*float64(f1.X) + w2*float64(f2.X)
						gBuf[idx] = w0*float64(f0.Y) + w1*float64(f1.Y) + w2*float64(f2.Y)
						if covered[idx] && bBuf[idx] > foam {
							foam = bBuf[idx]
						}
						bBuf[idx] = foam
						covered[idx] = true
					} else if foam > bBuf[idx] {
						bBuf[idx] = foam
					}
				}
			}
		}
	}

	// 2-pass gutter dilation so bilinear sampling near shorelines doesn't bleed neutral flow.
	for range 2 {
		nextCovered := make([]bool, nPix)
		copy(nextCovered, covered)
		nextR := make([]float64, nPix)
		nextG := make([]float64, nPix)
		nextB := make([]float64, nPix)
		copy(nextR, rBuf)
		copy(nextG, gBuf)
		copy(nextB, bBuf)
		for py := range size {
			for px := range size {
				idx := py*size + px
				if covered[idx] {
					continue
				}
				var sr, sg, sb float64
				var cnt int
				for dy := -1; dy <= 1; dy++ {
					ny := py + dy
					if ny < 0 || ny >= size {
						continue
					}
					for dx := -1; dx <= 1; dx++ {
						nx := px + dx
						if nx < 0 || nx >= size {
							continue
						}
						nIdx := ny*size + nx
						if covered[nIdx] {
							sr += rBuf[nIdx]
							sg += gBuf[nIdx]
							sb += bBuf[nIdx]
							cnt++
						}
					}
				}
				if cnt > 0 {
					inv := 1.0 / float64(cnt)
					nextR[idx] = sr * inv
					nextG[idx] = sg * inv
					nextB[idx] = sb * inv
					nextCovered[idx] = true
				}
			}
		}
		covered = nextCovered
		rBuf, gBuf, bBuf = nextR, nextG, nextB
	}

	for py := range size {
		for px := range size {
			idx := py*size + px
			img.SetNRGBA(px, py, color.NRGBA{
				R: wbFloatToByte(rBuf[idx]),
				G: wbFloatToByte(gBuf[idx]),
				B: wbFloatToByte(bBuf[idx]),
				A: 255,
			})
		}
	}
	return img
}

func wbFloatToByte(v float64) uint8 {
	return uint8(math.Round(scenesculpt.ClampF64(v, 0, 1) * 255.0))
}

func wbNoise1D(x float64, seed uint64) float64 {
	ix := int(math.Floor(x))
	fx := x - float64(ix)
	u := fx * fx * (3.0 - 2.0*fx)
	v0 := sceneproctex.Hash2D(ix, 0, seed)*2.0 - 1.0
	v1 := sceneproctex.Hash2D(ix+1, 0, seed)*2.0 - 1.0
	return v0 + (v1-v0)*u
}

func wbNoise2D(x, y float64, seed uint64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	v00 := sceneproctex.Hash2D(ix, iy, seed)*2.0 - 1.0
	v10 := sceneproctex.Hash2D(ix+1, iy, seed)*2.0 - 1.0
	v01 := sceneproctex.Hash2D(ix, iy+1, seed)*2.0 - 1.0
	v11 := sceneproctex.Hash2D(ix+1, iy+1, seed)*2.0 - 1.0

	a := v00 + (v10-v00)*ux
	b := v01 + (v11-v01)*ux
	return a + (b-a)*uy
}
