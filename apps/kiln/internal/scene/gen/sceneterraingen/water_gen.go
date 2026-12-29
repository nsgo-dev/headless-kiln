package sceneterraingen

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WaterPreset identifies a built-in Blender Ocean-style wave spectrum preset.
type WaterPreset string

const (
	WaterPresetCalm     WaterPreset = "calm"
	WaterPresetOcean    WaterPreset = "ocean"
	WaterPresetChoppy   WaterPreset = "choppy"
	WaterPresetStylized WaterPreset = "stylized"
)

// FlowMode identifies a built-in 2D game water flow-map pattern.
type FlowMode string

const (
	FlowModeRiver     FlowMode = "river"
	FlowModeVortex    FlowMode = "vortex"
	FlowModeRadial    FlowMode = "radial"
	FlowModeTurbulent FlowMode = "turbulent"
)

const (
	DefaultWaterPreset  = WaterPresetOcean
	DefaultFlowMode     = FlowModeRiver
	DefaultWaterRes     = 128
	MinWaterRes         = 2
	MaxWaterRes         = 1024
	DefaultWaterSize    = 64.0
	DefaultWaterUVScale = 1.0
	DefaultWaterTexSize = 512
	MinWaterTexSize     = 16
	MaxWaterTexSize     = 4096
	waterGravity        = 9.81
)

var waterPresets = []WaterPreset{
	WaterPresetCalm,
	WaterPresetOcean,
	WaterPresetChoppy,
	WaterPresetStylized,
}

var flowModes = []FlowMode{
	FlowModeRiver,
	FlowModeVortex,
	FlowModeRadial,
	FlowModeTurbulent,
}

// WaterPresets returns the canonical ordered list of built-in water preset names.
func WaterPresets() []string {
	out := make([]string, len(waterPresets))
	for i, p := range waterPresets {
		out[i] = string(p)
	}
	return out
}

// ParseWaterPreset validates and normalizes a water preset name.
func ParseWaterPreset(name string) (WaterPreset, error) {
	p := WaterPreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(waterPresets, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown water preset %q (valid: %s)", name, strings.Join(WaterPresets(), ", "))
}

// FlowModes returns the canonical ordered list of built-in flow-map mode names.
func FlowModes() []string {
	out := make([]string, len(flowModes))
	for i, m := range flowModes {
		out[i] = string(m)
	}
	return out
}

// ParseFlowMode validates and normalizes a flow-map mode name.
func ParseFlowMode(name string) (FlowMode, error) {
	m := FlowMode(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(flowModes, m) {
		return m, nil
	}
	return "", fmt.Errorf("unknown flow mode %q (valid: %s)", name, strings.Join(FlowModes(), ", "))
}

type waterPresetSpec struct {
	amplitude     float64
	choppiness    float64
	waveCount     int
	minFreq       float64
	maxFreq       float64
	angularSpread float64 // half-angle in radians around primary wind direction
	falloff       float64 // spectral amplitude falloff exponent
	causticScale1 int
	causticScale2 int
	causticWarp   float64
}

func waterPresetSpecFor(p WaterPreset) waterPresetSpec {
	switch p {
	case WaterPresetCalm:
		return waterPresetSpec{
			amplitude:     0.18,
			choppiness:    0.35,
			waveCount:     8,
			minFreq:       2.0,
			maxFreq:       8.0,
			angularSpread: 1.35,
			falloff:       1.40,
			causticScale1: 5,
			causticScale2: 8,
			causticWarp:   0.04,
		}
	case WaterPresetChoppy:
		return waterPresetSpec{
			amplitude:     1.60,
			choppiness:    1.55,
			waveCount:     16,
			minFreq:       1.0,
			maxFreq:       11.0,
			angularSpread: 1.15,
			falloff:       1.15,
			causticScale1: 7,
			causticScale2: 12,
			causticWarp:   0.09,
		}
	case WaterPresetStylized:
		return waterPresetSpec{
			amplitude:     0.65,
			choppiness:    0.85,
			waveCount:     6,
			minFreq:       1.0,
			maxFreq:       5.0,
			angularSpread: 0.45,
			falloff:       1.50,
			causticScale1: 4,
			causticScale2: 7,
			causticWarp:   0.03,
		}
	default: // WaterPresetOcean
		return waterPresetSpec{
			amplitude:     0.85,
			choppiness:    1.00,
			waveCount:     12,
			minFreq:       1.0,
			maxFreq:       9.0,
			angularSpread: 0.85,
			falloff:       1.30,
			causticScale1: 6,
			causticScale2: 10,
			causticWarp:   0.06,
		}
	}
}

// WaterMeshOptions configures procedural Gerstner wave water mesh construction.
type WaterMeshOptions struct {
	Name       string      // mesh and node name (default "water")
	Preset     WaterPreset // calm|ocean|choppy|stylized (default ocean)
	Seed       int64       // deterministic seed for wave directions and phases
	Time       float64     // simulation time in seconds
	Amplitude  float64     // wave amplitude in metres (0 uses preset default)
	Choppiness float64     // horizontal Gerstner displacement factor (0 uses preset default)
	SizeX      float64     // world width along X in metres (default 64)
	SizeZ      float64     // world depth along Z in metres (default 64)
	ResX       int         // grid vertices along X (default 128)
	ResZ       int         // grid vertices along Z (default 128)
	UVScale    float64     // UV0 repeat factor across the mesh (default 1.0)
}

// WaterMeshStats summarizes a generated Gerstner water mesh.
type WaterMeshStats struct {
	Preset          string  `json:"preset"`
	ResX            int     `json:"resX"`
	ResZ            int     `json:"resZ"`
	SizeX           float64 `json:"sizeX"`
	SizeZ           float64 `json:"sizeZ"`
	Seed            int64   `json:"seed"`
	Time            float64 `json:"time"`
	Amplitude       float64 `json:"amplitude"`
	Choppiness      float64 `json:"choppiness"`
	WaveCount       int     `json:"waveCount"`
	MinHeight       float64 `json:"minHeight"`
	MaxHeight       float64 `json:"maxHeight"`
	MeanFoam        float64 `json:"meanFoam"`
	MaxFoam         float64 `json:"maxFoam"`
	Vertices        int     `json:"vertices"`
	Triangles       int     `json:"triangles"`
	HasTangents     bool    `json:"hasTangents"`
	HasVertexColors bool    `json:"hasVertexColors"`
	MaskAttribute   string  `json:"maskAttribute,omitempty"` // custom vertex attribute holding the wave mask (R height, G foam and crest, B slope, A 1), kept out of COLOR_0
}

// WaveMaskAttribute is the custom vertex attribute (glTF `_WAVE_MASK`, four floats) on the mesh kiln gen mesh water builds, holding the mask a game's water shader reads: R the height normalized over the mesh, G the Jacobian foam and crest mask, B the slope and A 1.
const WaveMaskAttribute = "_WAVE_MASK"

// WaterMeshResult holds the built water scene and summary statistics.
type WaterMeshResult struct {
	Scene *sceneclothedit1.Scene
	Stats WaterMeshStats
}

// WaterMapsOptions configures baking seamless tileable water shader maps.
type WaterMapsOptions struct {
	Preset       WaterPreset // calm|ocean|choppy|stylized (default ocean)
	Seed         int64       // deterministic seed
	Time         float64     // simulation time in seconds
	Amplitude    float64     // wave amplitude in metres (0 uses preset default)
	Choppiness   float64     // horizontal Gerstner displacement factor (0 uses preset default)
	SizeX        float64     // world tile width in metres (default 64)
	SizeZ        float64     // world tile depth in metres (default 64)
	TexSize      int         // output square PNG resolution in pixels (default 512)
	FlowMode     FlowMode    // river|vortex|radial|turbulent (default river)
	WantNormal   bool        // bake tangent-space Gerstner normal map
	WantCaustics bool        // bake Voronoi-ridge caustics map
	WantFlowmap  bool        // bake 2D flow-map
}

// WaterMapsResult holds the baked water shader texture images.
type WaterMapsResult struct {
	NormalMap   *image.NRGBA
	CausticsMap *image.NRGBA
	FlowMap     *image.NRGBA
	TexSize     int
	FlowMode    FlowMode
}

// gerstnerWave is a single periodic directional Gerstner wave component.
type gerstnerWave struct {
	nx, nz    int     // integer wavevector cycles per tile so the surface is strictly periodic
	kx, kz    float64 // angular wavenumber components (rad/m)
	k         float64 // wavenumber magnitude |k|
	dx, dz    float64 // unit propagation direction k/|k|
	amp       float64 // vertical amplitude A_i (m)
	steepness float64 // dimensionless steepness s_i = k_i * H_i
	horizAmp  float64 // horizontal displacement amplitude H_i = s_i / k_i (m)
	omega     float64 // deep-water angular frequency sqrt(g * k)
	phase     float64 // initial phase offset in [0, 2*pi)
}

type gerstnerSample struct {
	px, py, pz float64
	normal     [3]float64
	jacobian   float64
	foam       float64
	slope      float64
}

// BuildWaterMesh constructs a deterministic multi-component Gerstner wave water mesh
// with analytical normals, seamless tiling UV0, glTF tangents, and the WaveMaskAttribute custom attribute, not COLOR_0, which glTF multiplies into the base colour, encoding R=normalized height, G=Jacobian foam/crest mask, B=slope, A=1.0.
func BuildWaterMesh(opts WaterMeshOptions) (*WaterMeshResult, error) {
	norm, err := normalizeWaterMeshOptions(opts)
	if err != nil {
		return nil, err
	}

	waves := buildGerstnerSpectrum(norm.Preset, norm.SizeX, norm.SizeZ, norm.Amplitude, norm.Choppiness, uint64(norm.Seed), false)
	resX, resZ := norm.ResX, norm.ResZ
	nVerts := resX * resZ
	nTris := (resX - 1) * (resZ - 1) * 2

	samples := make([]gerstnerSample, nVerts)
	minH, maxH := math.Inf(1), math.Inf(-1)
	sumFoam, maxFoam := 0.0, 0.0

	for iz := range resZ {
		v := float64(iz) / float64(resZ-1)
		z := (v - 0.5) * norm.SizeZ
		for ix := range resX {
			u := float64(ix) / float64(resX-1)
			x := (u - 0.5) * norm.SizeX
			s := evalGerstner(waves, x, z, norm.Time)
			samples[iz*resX+ix] = s
			if s.py < minH {
				minH = s.py
			}
			if s.py > maxH {
				maxH = s.py
			}
			sumFoam += s.foam
			if s.foam > maxFoam {
				maxFoam = s.foam
			}
		}
	}

	heightSpan := maxH - minH
	positions := make([]math3d.Vec3, nVerts)
	normals := make([]math3d.Vec3, nVerts)
	uvs := make([]math3d.Vec2, nVerts)
	vcolors := make([]math3d.Vec4, nVerts)

	for iz := range resZ {
		v := float64(iz) / float64(resZ-1)
		for ix := range resX {
			idx := iz*resX + ix
			s := samples[idx]
			positions[idx] = math3d.Vec3{X: float32(s.px), Y: float32(s.py), Z: float32(s.pz)}
			normals[idx] = math3d.Vec3{X: float32(s.normal[0]), Y: float32(s.normal[1]), Z: float32(s.normal[2])}
			uvs[idx] = math3d.Vec2{X: float32(float64(ix) / float64(resX-1) * norm.UVScale), Y: float32(v * norm.UVScale)}

			normH := 0.5
			if heightSpan > 1e-9 {
				normH = scenesculpt.ClampF64((s.py-minH)/heightSpan, 0, 1)
			}
			vcolors[idx] = math3d.Vec4{
				X: float32(normH),
				Y: float32(s.foam),
				Z: float32(s.slope),
				W: 1.0,
			}
		}
	}

	indices := make([]uint32, 0, nTris*3)
	for iz := range resZ - 1 {
		row0 := uint32(iz * resX)
		row1 := uint32((iz + 1) * resX)
		for ix := range resX - 1 {
			v00 := row0 + uint32(ix)
			v10 := v00 + 1
			v01 := row1 + uint32(ix)
			v11 := v01 + 1
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		Indices:      indices,
		LinearColors: vcolors,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, fmt.Errorf("water: tangents: %w", err)
	}

	mat := scenemodel.Material{
		Name:      "water",
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: 0.08,
		Metallic:  0,
	}

	nodeName := norm.Name
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, err
	}
	part := scenemodel.Part{
		Mesh:       scenescatter.MaskMesh(mesh, WaveMaskAttribute),
		MeshID:     1,
		MaterialID: 1,
		Material:   mat,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}
	if len(mesh.Positions) == 0 {
		return nil, errors.New("water: generated empty mesh")
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".water.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: mat.Name},
	}
	stats := WaterMeshStats{
		Preset:          string(norm.Preset),
		ResX:            resX,
		ResZ:            resZ,
		SizeX:           scenescatter.Round6(norm.SizeX),
		SizeZ:           scenescatter.Round6(norm.SizeZ),
		Seed:            norm.Seed,
		Time:            scenescatter.Round6(norm.Time),
		Amplitude:       scenescatter.Round6(norm.Amplitude),
		Choppiness:      scenescatter.Round6(norm.Choppiness),
		WaveCount:       len(waves),
		MinHeight:       scenescatter.Round6(minH),
		MaxHeight:       scenescatter.Round6(maxH),
		MeanFoam:        scenescatter.Round6(sumFoam / float64(nVerts)),
		MaxFoam:         scenescatter.Round6(maxFoam),
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: len(part.VertexColors) == len(mesh.Positions),
		MaskAttribute:   scenescatter.MaskAttributeName(part.Mesh, WaveMaskAttribute),
	}
	return &WaterMeshResult{Scene: sc, Stats: stats}, nil
}

// BakeWaterMaps generates seamlessly tileable game water shader maps:
// tangent-space Gerstner wave normal map, Voronoi-ridge caustics map, and 2D flow-map.
func BakeWaterMaps(opts WaterMapsOptions) (*WaterMapsResult, error) {
	norm, err := normalizeWaterMapsOptions(opts)
	if err != nil {
		return nil, err
	}

	wantAll := !norm.WantNormal && !norm.WantCaustics && !norm.WantFlowmap
	res := &WaterMapsResult{
		TexSize:  norm.TexSize,
		FlowMode: norm.FlowMode,
	}

	if wantAll || norm.WantNormal {
		res.NormalMap = bakeWaterNormalMap(norm)
	}
	if wantAll || norm.WantCaustics {
		res.CausticsMap = bakeWaterCausticsMap(norm)
	}
	if wantAll || norm.WantFlowmap {
		res.FlowMap = bakeWaterFlowMap(norm)
	}
	return res, nil
}

func normalizeWaterMeshOptions(opts WaterMeshOptions) (WaterMeshOptions, error) {
	if opts.Name == "" {
		opts.Name = "water"
	}
	if opts.Preset == "" {
		opts.Preset = DefaultWaterPreset
	}
	p, err := ParseWaterPreset(string(opts.Preset))
	if err != nil {
		return opts, fmt.Errorf("water: %w", err)
	}
	opts.Preset = p
	spec := waterPresetSpecFor(p)

	if math.IsNaN(opts.Time) || math.IsInf(opts.Time, 0) {
		return opts, fmt.Errorf("water: time must be finite, got %v", opts.Time)
	}
	if opts.Amplitude == 0 {
		opts.Amplitude = spec.amplitude
	}
	if !IsFinitePositive(opts.Amplitude) {
		return opts, fmt.Errorf("water: amplitude must be positive and finite, got %v", opts.Amplitude)
	}
	if opts.Choppiness == 0 {
		opts.Choppiness = spec.choppiness
	}
	if math.IsNaN(opts.Choppiness) || math.IsInf(opts.Choppiness, 0) || opts.Choppiness < 0 {
		return opts, fmt.Errorf("water: choppiness must be finite and >= 0, got %v", opts.Choppiness)
	}
	if opts.SizeX == 0 {
		opts.SizeX = DefaultWaterSize
	}
	if opts.SizeZ == 0 {
		opts.SizeZ = opts.SizeX
	}
	if !IsFinitePositive(opts.SizeX) || !IsFinitePositive(opts.SizeZ) {
		return opts, fmt.Errorf("water: size must be positive and finite, got %vx%v", opts.SizeX, opts.SizeZ)
	}
	if opts.ResX == 0 {
		opts.ResX = DefaultWaterRes
	}
	if opts.ResZ == 0 {
		opts.ResZ = opts.ResX
	}
	if opts.ResX < MinWaterRes || opts.ResX > MaxWaterRes || opts.ResZ < MinWaterRes || opts.ResZ > MaxWaterRes {
		return opts, fmt.Errorf("water: resolution %dx%d must be within %d..%d", opts.ResX, opts.ResZ, MinWaterRes, MaxWaterRes)
	}
	if opts.UVScale == 0 {
		opts.UVScale = DefaultWaterUVScale
	}
	if !IsFinitePositive(opts.UVScale) {
		return opts, fmt.Errorf("water: uv-scale must be positive and finite, got %v", opts.UVScale)
	}
	return opts, nil
}

func normalizeWaterMapsOptions(opts WaterMapsOptions) (WaterMapsOptions, error) {
	if opts.Preset == "" {
		opts.Preset = DefaultWaterPreset
	}
	p, err := ParseWaterPreset(string(opts.Preset))
	if err != nil {
		return opts, fmt.Errorf("water: %w", err)
	}
	opts.Preset = p
	spec := waterPresetSpecFor(p)

	if opts.FlowMode == "" {
		opts.FlowMode = DefaultFlowMode
	}
	fm, err := ParseFlowMode(string(opts.FlowMode))
	if err != nil {
		return opts, fmt.Errorf("water: %w", err)
	}
	opts.FlowMode = fm

	if math.IsNaN(opts.Time) || math.IsInf(opts.Time, 0) {
		return opts, fmt.Errorf("water: time must be finite, got %v", opts.Time)
	}
	if opts.Amplitude == 0 {
		opts.Amplitude = spec.amplitude
	}
	if !IsFinitePositive(opts.Amplitude) {
		return opts, fmt.Errorf("water: amplitude must be positive and finite, got %v", opts.Amplitude)
	}
	if opts.Choppiness == 0 {
		opts.Choppiness = spec.choppiness
	}
	if math.IsNaN(opts.Choppiness) || math.IsInf(opts.Choppiness, 0) || opts.Choppiness < 0 {
		return opts, fmt.Errorf("water: choppiness must be finite and >= 0, got %v", opts.Choppiness)
	}
	if opts.SizeX == 0 {
		opts.SizeX = DefaultWaterSize
	}
	if opts.SizeZ == 0 {
		opts.SizeZ = opts.SizeX
	}
	if !IsFinitePositive(opts.SizeX) || !IsFinitePositive(opts.SizeZ) {
		return opts, fmt.Errorf("water: size must be positive and finite, got %vx%v", opts.SizeX, opts.SizeZ)
	}
	if opts.TexSize == 0 {
		opts.TexSize = DefaultWaterTexSize
	}
	if opts.TexSize < MinWaterTexSize || opts.TexSize > MaxWaterTexSize {
		return opts, fmt.Errorf("water: tex-size must be within %d..%d, got %d", MinWaterTexSize, MaxWaterTexSize, opts.TexSize)
	}
	return opts, nil
}

// --- Gerstner Wave Spectrum & Analytical Evaluation ---

func buildGerstnerSpectrum(preset WaterPreset, sizeX, sizeZ, amplitude, choppiness float64, seed uint64, includeRipples bool) []gerstnerWave {
	spec := waterPresetSpecFor(preset)
	rngState := seed ^ 0x9e3779b97f4a7c15
	nextFloat := func() float64 {
		rngState += 0x9e3779b97f4a7c15
		h := scenesculpt.Splitmix64(rngState)
		return float64(h>>11) * (1.0 / (1 << 53))
	}

	// Deterministic primary wind direction.
	baseAngle := 0.38 + (nextFloat()-0.5)*0.70
	totalCount := spec.waveCount
	if includeRipples {
		totalCount += 8
	}

	used := make(map[[2]int]bool, totalCount*2)
	waves := make([]gerstnerWave, 0, totalCount)

	addWave := func(freq float64, spread float64, ampWeight float64) {
		for attempt := range 24 {
			ang := baseAngle + (nextFloat()*2.0-1.0)*spread + float64(attempt)*0.17
			nx := int(math.Round(freq * math.Cos(ang)))
			nz := int(math.Round(freq * math.Sin(ang)))
			if nx == 0 && nz == 0 {
				nx = 1
			}
			key := [2]int{nx, nz}
			if used[key] {
				continue
			}
			used[key] = true

			kx := 2.0 * math.Pi * float64(nx) / sizeX
			kz := 2.0 * math.Pi * float64(nz) / sizeZ
			k := math.Hypot(kx, kz)
			dx, dz := kx/k, kz/k

			// Directional alignment boosts waves moving along the dominant wind axis.
			align := math.Cos(ang - baseAngle)
			dirWeight := 0.35 + 0.65*align*align
			rawAmp := ampWeight * dirWeight * math.Pow(k, -spec.falloff) * (0.75 + 0.50*nextFloat())

			waves = append(waves, gerstnerWave{
				nx:    nx,
				nz:    nz,
				kx:    kx,
				kz:    kz,
				k:     k,
				dx:    dx,
				dz:    dz,
				amp:   rawAmp,
				omega: math.Sqrt(waterGravity * k),
				phase: nextFloat() * 2.0 * math.Pi,
			})
			return
		}
	}

	for i := range spec.waveCount {
		t := 0.0
		if spec.waveCount > 1 {
			t = float64(i) / float64(spec.waveCount-1)
		}
		freq := spec.minFreq * math.Pow(spec.maxFreq/spec.minFreq, t)
		addWave(freq, spec.angularSpread, 1.0)
	}
	if includeRipples {
		// High-frequency integer capillary ripples for normal map micro-detail.
		for i := range 8 {
			t := float64(i) / 7.0
			freq := (spec.maxFreq + 2.0) * math.Pow(2.2, t)
			addWave(freq, math.Pi, 0.35)
		}
	}

	// Normalize vertical amplitudes so sum(A_i) equals the target amplitude.
	ampSum := 0.0
	for _, w := range waves {
		ampSum += w.amp
	}
	if ampSum > 0 {
		scale := amplitude / ampSum
		for i := range waves {
			waves[i].amp *= scale
		}
	}

	// Distribute dimensionless steepness budget S_total <= 0.92 proportionally to k_i * A_i
	// so the surface produces realistic peaked crests without self-intersecting.
	steepBudget := math.Min(0.92, 0.45*choppiness)
	slopeSum := 0.0
	for _, w := range waves {
		slopeSum += w.k * w.amp
	}
	if slopeSum > 0 && steepBudget > 0 {
		for i := range waves {
			s := steepBudget * (waves[i].k * waves[i].amp) / slopeSum
			waves[i].steepness = s
			waves[i].horizAmp = s / waves[i].k
		}
	}

	return waves
}

// evalGerstner evaluates position, analytical normal, Jacobian determinant, foam mask, and slope.
func evalGerstner(waves []gerstnerWave, x, z, t float64) gerstnerSample {
	px, py, pz := x, 0.0, z
	// Partial derivatives: T = dP/dx, B = dP/dz
	tx, ty, tz := 1.0, 0.0, 0.0
	bx, by, bz := 0.0, 0.0, 1.0

	for i := range waves {
		w := &waves[i]
		theta := w.kx*x + w.kz*z - w.omega*t + w.phase
		sinT, cosT := math.Sincos(theta)

		px -= w.dx * w.horizAmp * sinT
		py += w.amp * cosT
		pz -= w.dz * w.horizAmp * sinT

		sCos := w.steepness * cosT
		tx -= w.dx * w.dx * sCos
		ty -= w.kx * w.amp * sinT
		tz -= w.dx * w.dz * sCos

		bx -= w.dx * w.dz * sCos
		by -= w.kz * w.amp * sinT
		bz -= w.dz * w.dz * sCos
	}

	// Upward normal N = normalize(B x T).
	n := scenesculpt.Unit3(scenecore3.Cross3([3]float64{bx, by, bz}, [3]float64{tx, ty, tz}))
	if n[1] <= 0 || scenecore3.Dot3(n, n) < 1e-12 {
		n = [3]float64{0, 1, 0}
	}

	// Horizontal 2x2 Jacobian determinant J = J_xx*J_zz - J_xz^2.
	// J < 1 at pinched crests; J > 1 in stretched troughs.
	jac := tx*bz - tz*bx
	foam := sceneproctex.Smoothstep(0.12, 0.65, scenesculpt.ClampF64(1.0-jac, 0, 1))
	slope := scenesculpt.ClampF64(1.0-scenesculpt.ClampF64(n[1], 0, 1), 0, 1)

	return gerstnerSample{
		px:       px,
		py:       py,
		pz:       pz,
		normal:   n,
		jacobian: jac,
		foam:     foam,
		slope:    slope,
	}
}

// --- Seamless Tileable Water Maps ---

func bakeWaterNormalMap(opts WaterMapsOptions) *image.NRGBA {
	sz := opts.TexSize
	waves := buildGerstnerSpectrum(opts.Preset, opts.SizeX, opts.SizeZ, opts.Amplitude, opts.Choppiness, uint64(opts.Seed), true)
	img := image.NewNRGBA(image.Rect(0, 0, sz, sz))

	invSz := 1.0 / float64(sz)
	for py := range sz {
		v := float64(py) * invSz
		z := v * opts.SizeZ
		for px := range sz {
			u := float64(px) * invSz
			x := u * opts.SizeX
			s := evalGerstner(waves, x, z, opts.Time)

			// Encode world normal (nx, ny, nz) into OpenGL tangent space:
			// +X = +U (east), +Y = -V (north / up in texture space), +Z = +Y (up).
			tnx := s.normal[0]
			tny := -s.normal[2]
			tnz := s.normal[1]

			img.SetNRGBA(px, py, color.NRGBA{
				R: floatToByte(tnx*0.5 + 0.5),
				G: floatToByte(tny*0.5 + 0.5),
				B: floatToByte(tnz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func bakeWaterCausticsMap(opts WaterMapsOptions) *image.NRGBA {
	sz := opts.TexSize
	spec := waterPresetSpecFor(opts.Preset)
	seed := uint64(opts.Seed) ^ 0x517cc1b727220a95
	img := image.NewNRGBA(image.Rect(0, 0, sz, sz))

	invSz := 1.0 / float64(sz)
	// Smooth periodic drift over time on the torus [0, 1)^2.
	drift1U := math.Mod(opts.Time*0.045, 1.0)
	drift1V := math.Mod(opts.Time*0.030, 1.0)
	drift2U := math.Mod(-opts.Time*0.035, 1.0)
	drift2V := math.Mod(opts.Time*0.050, 1.0)

	p1 := spec.causticScale1
	p2 := spec.causticScale2
	warp := spec.causticWarp

	for py := range sz {
		v := float64(py) * invSz
		for px := range sz {
			u := float64(px) * invSz

			// Periodic domain warp keeps refraction webs organic and 100% tileable.
			wu := warp * periodicPerlinSigned(u, v, 3, 3, seed^0x10101)
			wv := warp * periodicPerlinSigned(u, v, 3, 3, seed^0x20202)

			u1 := wrapUnit(u + wu + drift1U)
			v1 := wrapUnit(v + wv + drift1V)
			u2 := wrapUnit(u - wu*0.8 + drift2U)
			v2 := wrapUnit(v - wv*0.8 + drift2V)

			vor1 := periodicVoronoiEx(u1, v1, p1, p1, seed^0x30303, sceneassembly.MetricEuclidean, 0)
			vor2 := periodicVoronoiEx(u2, v2, p2, p2, seed^0x40404, sceneassembly.MetricEuclidean, 0)

			// Voronoi cell boundaries have edge = f2 - f1 == 0; invert & sharpen for bright caustic webs.
			r1 := math.Pow(1.0-scenesculpt.ClampF64(vor1[1]*2.2, 0, 1), 3.0)
			r2 := math.Pow(1.0-scenesculpt.ClampF64(vor2[1]*2.4, 0, 1), 3.2)
			glow := math.Pow(1.0-scenesculpt.ClampF64(vor1[1]*1.15, 0, 1), 1.6)

			val := scenesculpt.ClampF64(0.70*max(r1, r2)+0.35*(r1*r2)+0.20*glow, 0, 1)
			b := floatToByte(val)
			img.SetNRGBA(px, py, color.NRGBA{R: b, G: b, B: b, A: 255})
		}
	}
	return img
}

func bakeWaterFlowMap(opts WaterMapsOptions) *image.NRGBA {
	sz := opts.TexSize
	seed := uint64(opts.Seed) ^ 0xa24baed4963ee407
	img := image.NewNRGBA(image.Rect(0, 0, sz, sz))

	invSz := 1.0 / float64(sz)

	switch opts.FlowMode {
	case FlowModeTurbulent:
		// Incompressible 2D curl-noise flow on the periodic torus [0, 1)^2.
		psi := make([]float64, sz*sz)
		driftU := math.Mod(opts.Time*0.03, 1.0)
		driftV := math.Mod(opts.Time*0.02, 1.0)
		for py := range sz {
			v := wrapUnit(float64(py)*invSz + driftV)
			for px := range sz {
				u := wrapUnit(float64(px)*invSz + driftU)
				psi[py*sz+px] = periodicPerlinFBM(u, v, 4, 4, 3, 2.0, 0.5, seed)
			}
		}
		fxBuf := make([]float64, sz*sz)
		fyBuf := make([]float64, sz*sz)
		maxMag := 0.0
		for py := range sz {
			ym := (py - 1 + sz) % sz
			yp := (py + 1) % sz
			for px := range sz {
				xm := (px - 1 + sz) % sz
				xp := (px + 1) % sz
				dpsidu := (psi[py*sz+xp] - psi[py*sz+xm]) * 0.5 * float64(sz)
				dpsidv := (psi[yp*sz+px] - psi[ym*sz+px]) * 0.5 * float64(sz)
				fx := dpsidv
				fy := -dpsidu
				idx := py*sz + px
				fxBuf[idx] = fx
				fyBuf[idx] = fy
				if m := math.Hypot(fx, fy); m > maxMag {
					maxMag = m
				}
			}
		}
		invMax := 1.0
		if maxMag > 1e-12 {
			invMax = 1.0 / maxMag
		}
		for py := range sz {
			for px := range sz {
				idx := py*sz + px
				fx := fxBuf[idx] * invMax
				fy := fyBuf[idx] * invMax
				speed := scenesculpt.ClampF64(math.Hypot(fx, fy), 0, 1)
				img.SetNRGBA(px, py, encodeFlowPixel(fx, fy, speed))
			}
		}
		return img

	case FlowModeVortex:
		for py := range sz {
			v := (float64(py) + 0.5) * invSz
			dy := v - 0.5
			for px := range sz {
				u := (float64(px) + 0.5) * invSz
				dx := u - 0.5
				r := math.Hypot(dx, dy)
				var fx, fy, speed float64
				if r > 1e-6 && r < 0.5 {
					// Smooth eye at r=0 and smooth outer taper to 0 at r=0.5.
					inner := sceneproctex.Smoothstep(0.02, 0.16, r)
					outer := 1.0 - sceneproctex.Smoothstep(0.30, 0.50, r)
					speed = scenesculpt.ClampF64(inner*outer, 0, 1)
					// Tangential swirl with subtle inward spiral pull.
					tx, ty := -dy/r, dx/r
					ix, iy := -dx/r, -dy/r
					dirX := tx*0.92 + ix*0.25
					dirY := ty*0.92 + iy*0.25
					dLen := math.Hypot(dirX, dirY)
					fx = (dirX / dLen) * speed
					fy = (dirY / dLen) * speed
				}
				img.SetNRGBA(px, py, encodeFlowPixel(fx, fy, speed))
			}
		}
		return img

	case FlowModeRadial:
		for py := range sz {
			v := (float64(py) + 0.5) * invSz
			dy := v - 0.5
			for px := range sz {
				u := (float64(px) + 0.5) * invSz
				dx := u - 0.5
				r := math.Hypot(dx, dy)
				var fx, fy, speed float64
				if r > 1e-6 && r < 0.5 {
					inner := sceneproctex.Smoothstep(0.02, 0.12, r)
					outer := 1.0 - sceneproctex.Smoothstep(0.32, 0.50, r)
					ripple := 0.85 + 0.15*math.Sin((r*16.0-opts.Time*2.0)*math.Pi)
					speed = scenesculpt.ClampF64(inner*outer*ripple, 0, 1)
					fx = (dx / r) * speed
					fy = (dy / r) * speed
				}
				img.SetNRGBA(px, py, encodeFlowPixel(fx, fy, speed))
			}
		}
		return img

	default: // FlowModeRiver
		for py := range sz {
			v := float64(py) * invSz
			// Faster current in the center channel, slower near top/bottom banks.
			bankDist := 1.0 - math.Abs(v*2.0-1.0)
			channelSpeed := 0.35 + 0.65*sceneproctex.Smoothstep(0.0, 0.65, bankDist)
			for px := range sz {
				u := float64(px) * invSz
				meander := 0.28 * math.Sin(2.0*math.Pi*u+opts.Time*0.5)
				turbX := 0.15 * periodicPerlinSigned(u, v, 3, 3, seed^0x1111)
				turbY := 0.20 * periodicPerlinSigned(u, v, 3, 3, seed^0x2222)
				dirX := 1.0 + turbX
				dirY := meander + turbY
				dLen := math.Hypot(dirX, dirY)
				speed := scenesculpt.ClampF64(channelSpeed*(0.85+0.15*periodicPerlinSigned(u, v, 2, 2, seed^0x3333)), 0, 1)
				fx := (dirX / dLen) * speed
				fy := (dirY / dLen) * speed
				img.SetNRGBA(px, py, encodeFlowPixel(fx, fy, speed))
			}
		}
		return img
	}
}

func encodeFlowPixel(fx, fy, speed float64) color.NRGBA {
	return color.NRGBA{
		R: floatToByte(fx*0.5 + 0.5),
		G: floatToByte(fy*0.5 + 0.5),
		B: floatToByte(speed),
		A: 255,
	}
}

func wrapUnit(v float64) float64 {
	return v - math.Floor(v)
}

func floatToByte(v float64) uint8 {
	return uint8(math.Round(scenesculpt.ClampF64(v, 0, 1) * 255.0))
}
