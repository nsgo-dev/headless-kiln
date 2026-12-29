package authormeshcatapult

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural historical and fantasy carriage presets.
const (
	MeshCarriagePresetLandau    = "landau"
	MeshCarriagePresetHansom    = "hansom"
	MeshCarriagePresetFairytale = "fairytale"
	MeshCarriagePresetImperial  = "imperial"
	MeshCarriagePresetNoble     = "noble"
)

const (
	mcrgDefaultPreset   = MeshCarriagePresetLandau
	mcrgDefaultSpokes   = 12
	mcrgDefaultHoodOpen = 0.35
	mcrgDefaultLanterns = true
	mcrgDefaultSegments = 16
	mcrgDefaultSeed     = int64(1)

	mcrgMinLength      = 1.2
	mcrgMaxLength      = 10.0
	mcrgMinWidth       = 0.8
	mcrgMaxWidth       = 5.0
	mcrgMinHeight      = 1.0
	mcrgMaxHeight      = 6.0
	mcrgMinRearWheelR  = 0.25
	mcrgMaxRearWheelR  = 1.60
	mcrgMinFrontWheelR = 0.20
	mcrgMaxFrontWheelR = 1.40
	mcrgMinSpokes      = 6
	mcrgMaxSpokes      = 24
	mcrgMinSegments    = 8
	mcrgMaxSegments    = 48
)

// MeshCarriagePresets returns all supported carriage presets in canonical order.
func MeshCarriagePresets() []string {
	return []string{
		MeshCarriagePresetLandau,
		MeshCarriagePresetHansom,
		MeshCarriagePresetFairytale,
		MeshCarriagePresetImperial,
		MeshCarriagePresetNoble,
	}
}

// MeshCarriageOptions configures BuildMeshCarriage and WriteMeshCarriageGLB.
type MeshCarriageOptions struct {
	Preset           string
	Length           float64
	Width            float64
	Height           float64
	RearWheelRadius  float64
	FrontWheelRadius float64
	Spokes           int
	HoodOpen         float64
	Lanterns         bool
	Segments         int
	Seed             int64
	BodyColor        string
	TrimColor        string
	SeatColor        string
	WoodColor        string
	IronColor        string
	LightColor       string
}

// DefaultMeshCarriageOptions returns default options for procedural carriage generation.
func DefaultMeshCarriageOptions() MeshCarriageOptions {
	return MeshCarriageOptions{
		Preset:           mcrgDefaultPreset,
		Length:           0,
		Width:            0,
		Height:           0,
		RearWheelRadius:  0,
		FrontWheelRadius: 0,
		Spokes:           mcrgDefaultSpokes,
		HoodOpen:         mcrgDefaultHoodOpen,
		Lanterns:         mcrgDefaultLanterns,
		Segments:         mcrgDefaultSegments,
		Seed:             mcrgDefaultSeed,
	}
}

// MeshCarriageReport summarizes a BuildMeshCarriage or WriteMeshCarriageGLB run.
type MeshCarriageReport struct {
	Output           string     `json:"output,omitempty"`
	Preset           string     `json:"preset"`
	Length           float64    `json:"length"`
	Width            float64    `json:"width"`
	Height           float64    `json:"height"`
	RearWheelRadius  float64    `json:"rearWheelRadius"`
	FrontWheelRadius float64    `json:"frontWheelRadius"`
	Spokes           int        `json:"spokes"`
	HoodOpen         float64    `json:"hoodOpen"`
	Lanterns         bool       `json:"lanterns"`
	Segments         int        `json:"segments"`
	Seed             int64      `json:"seed"`
	Vertices         int        `json:"vertices"`
	Triangles        int        `json:"triangles"`
	Submeshes        int        `json:"submeshes"`
	Materials        []string   `json:"materials"`
	BoundsMin        [3]float64 `json:"boundsMin"`
	BoundsMax        [3]float64 `json:"boundsMax"`
}

type mcrgPresetDefaults struct {
	length           float64
	width            float64
	height           float64
	rearWheelRadius  float64
	frontWheelRadius float64
	bodyColor        string
	trimColor        string
	seatColor        string
	woodColor        string
	ironColor        string
	lightColor       string
	bodyRoughness    float32
	bodyMetallic     float32
	trimRoughness    float32
	trimMetallic     float32
	seatRoughness    float32
	woodRoughness    float32
	ironRoughness    float32
	ironMetallic     float32
	emissiveScale    float32
}

func mcrgDefaultsForPreset(preset string) mcrgPresetDefaults {
	switch preset {
	case MeshCarriagePresetHansom:
		return mcrgPresetDefaults{
			length:           2.35,
			width:            1.85,
			height:           2.25,
			rearWheelRadius:  0.84,
			frontWheelRadius: 0.45,
			bodyColor:        "#181b20",
			trimColor:        "#cca03a",
			seatColor:        "#541e26",
			woodColor:        "#3d2415",
			ironColor:        "#222428",
			lightColor:       "#ffd37a",
			bodyRoughness:    0.20,
			bodyMetallic:     0.12,
			trimRoughness:    0.24,
			trimMetallic:     0.88,
			seatRoughness:    0.82,
			woodRoughness:    0.54,
			ironRoughness:    0.42,
			ironMetallic:     0.82,
			emissiveScale:    2.2,
		}
	case MeshCarriagePresetFairytale:
		return mcrgPresetDefaults{
			length:           3.60,
			width:            2.05,
			height:           2.65,
			rearWheelRadius:  0.72,
			frontWheelRadius: 0.50,
			bodyColor:        "#f4efe6",
			trimColor:        "#e8c24a",
			seatColor:        "#3458a8",
			woodColor:        "#d4ae48",
			ironColor:        "#c9a23c",
			lightColor:       "#ffe59e",
			bodyRoughness:    0.22,
			bodyMetallic:     0.10,
			trimRoughness:    0.20,
			trimMetallic:     0.92,
			seatRoughness:    0.78,
			woodRoughness:    0.38,
			ironRoughness:    0.28,
			ironMetallic:     0.88,
			emissiveScale:    2.5,
		}
	case MeshCarriagePresetImperial:
		return mcrgPresetDefaults{
			length:           3.80,
			width:            1.88,
			height:           2.30,
			rearWheelRadius:  0.86,
			frontWheelRadius: 0.48,
			bodyColor:        "#151215",
			trimColor:        "#dfb342",
			seatColor:        "#9c2424",
			woodColor:        "#5c3720",
			ironColor:        "#1f1e22",
			lightColor:       "#ffd88a",
			bodyRoughness:    0.16,
			bodyMetallic:     0.14,
			trimRoughness:    0.22,
			trimMetallic:     0.90,
			seatRoughness:    0.80,
			woodRoughness:    0.56,
			ironRoughness:    0.40,
			ironMetallic:     0.80,
			emissiveScale:    2.1,
		}
	case MeshCarriagePresetNoble:
		return mcrgPresetDefaults{
			length:           3.70,
			width:            1.90,
			height:           2.40,
			rearWheelRadius:  0.74,
			frontWheelRadius: 0.50,
			bodyColor:        "#4f181f",
			trimColor:        "#d8ae3c",
			seatColor:        "#7a1f28",
			woodColor:        "#52301a",
			ironColor:        "#282a2e",
			lightColor:       "#ffcb6b",
			bodyRoughness:    0.24,
			bodyMetallic:     0.10,
			trimRoughness:    0.24,
			trimMetallic:     0.88,
			seatRoughness:    0.82,
			woodRoughness:    0.58,
			ironRoughness:    0.42,
			ironMetallic:     0.82,
			emissiveScale:    2.2,
		}
	default: // landau
		return mcrgPresetDefaults{
			length:           3.40,
			width:            1.76,
			height:           2.05,
			rearWheelRadius:  0.66,
			frontWheelRadius: 0.46,
			bodyColor:        "#141d2e",
			trimColor:        "#d4af37",
			seatColor:        "#6b1d28",
			woodColor:        "#4a2c18",
			ironColor:        "#25272b",
			lightColor:       "#ffcf75",
			bodyRoughness:    0.18,
			bodyMetallic:     0.14,
			trimRoughness:    0.22,
			trimMetallic:     0.88,
			seatRoughness:    0.80,
			woodRoughness:    0.54,
			ironRoughness:    0.40,
			ironMetallic:     0.84,
			emissiveScale:    2.2,
		}
	}
}

type mcrgNormalizedOpts struct {
	preset           string
	length           float64
	width            float64
	height           float64
	rearWheelRadius  float64
	frontWheelRadius float64
	spokes           int
	hoodOpen         float64
	lanterns         bool
	segments         int
	seed             int64
	bodyColor        [3]float64
	trimColor        [3]float64
	seatColor        [3]float64
	woodColor        [3]float64
	ironColor        [3]float64
	lightColor       [3]float64
	matDefaults      mcrgPresetDefaults
}

func mcrgNormalizeOptions(opts MeshCarriageOptions) (mcrgNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcrgDefaultPreset
	}
	switch preset {
	case MeshCarriagePresetLandau,
		MeshCarriagePresetHansom,
		MeshCarriagePresetFairytale,
		MeshCarriagePresetImperial,
		MeshCarriagePresetNoble:
	default:
		return mcrgNormalizedOpts{}, fmt.Errorf("gen mesh carriage: unsupported preset %q (want landau, hansom, fairytale, imperial, or noble)", opts.Preset)
	}

	def := mcrgDefaultsForPreset(preset)

	length := opts.Length
	if length == 0 {
		length = def.length
	}
	if !mcrgIsFinite(length) || length < mcrgMinLength || length > mcrgMaxLength {
		return mcrgNormalizedOpts{}, fmt.Errorf("gen mesh carriage: length must be 0 or in [%.1f, %.1f], got %v", mcrgMinLength, mcrgMaxLength, opts.Length)
	}

	width := opts.Width
	if width == 0 {
		width = def.width
	}
	if !mcrgIsFinite(width) || width < mcrgMinWidth || width > mcrgMaxWidth {
		return mcrgNormalizedOpts{}, fmt.Errorf("gen mesh carriage: width must be 0 or in [%.1f, %.1f], got %v", mcrgMinWidth, mcrgMaxWidth, opts.Width)
	}

	height := opts.Height
	if height == 0 {
		height = def.height
	}
	if !mcrgIsFinite(height) || height < mcrgMinHeight || height > mcrgMaxHeight {
		return mcrgNormalizedOpts{}, fmt.Errorf("gen mesh carriage: height must be 0 or in [%.1f, %.1f], got %v", mcrgMinHeight, mcrgMaxHeight, opts.Height)
	}

	rearR := opts.RearWheelRadius
	if rearR == 0 {
		rearR = def.rearWheelRadius
	}
	if !mcrgIsFinite(rearR) || rearR < mcrgMinRearWheelR || rearR > mcrgMaxRearWheelR {
		return mcrgNormalizedOpts{}, fmt.Errorf("gen mesh carriage: rear-wheel-radius must be 0 or in [%.2f, %.2f], got %v", mcrgMinRearWheelR, mcrgMaxRearWheelR, opts.RearWheelRadius)
	}

	frontR := opts.FrontWheelRadius
	if frontR == 0 {
		frontR = def.frontWheelRadius
	}
	if !mcrgIsFinite(frontR) || frontR < mcrgMinFrontWheelR || frontR > mcrgMaxFrontWheelR {
		return mcrgNormalizedOpts{}, fmt.Errorf("gen mesh carriage: front-wheel-radius must be 0 or in [%.2f, %.2f], got %v", mcrgMinFrontWheelR, mcrgMaxFrontWheelR, opts.FrontWheelRadius)
	}

	if opts.Spokes < mcrgMinSpokes || opts.Spokes > mcrgMaxSpokes {
		return mcrgNormalizedOpts{}, fmt.Errorf("gen mesh carriage: spokes must be in [%d, %d], got %d", mcrgMinSpokes, mcrgMaxSpokes, opts.Spokes)
	}
	if !mcrgIsFinite(opts.HoodOpen) || opts.HoodOpen < 0 || opts.HoodOpen > 1 {
		return mcrgNormalizedOpts{}, fmt.Errorf("gen mesh carriage: hood-open must be in [0, 1], got %v", opts.HoodOpen)
	}
	if opts.Segments < mcrgMinSegments || opts.Segments > mcrgMaxSegments {
		return mcrgNormalizedOpts{}, fmt.Errorf("gen mesh carriage: segments must be in [%d, %d], got %d", mcrgMinSegments, mcrgMaxSegments, opts.Segments)
	}

	parseColor := func(name, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mcrgParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	bodyCol, err := parseColor("body-color", opts.BodyColor, def.bodyColor)
	if err != nil {
		return mcrgNormalizedOpts{}, err
	}
	trimCol, err := parseColor("trim-color", opts.TrimColor, def.trimColor)
	if err != nil {
		return mcrgNormalizedOpts{}, err
	}
	seatCol, err := parseColor("seat-color", opts.SeatColor, def.seatColor)
	if err != nil {
		return mcrgNormalizedOpts{}, err
	}
	woodCol, err := parseColor("wood-color", opts.WoodColor, def.woodColor)
	if err != nil {
		return mcrgNormalizedOpts{}, err
	}
	ironCol, err := parseColor("iron-color", opts.IronColor, def.ironColor)
	if err != nil {
		return mcrgNormalizedOpts{}, err
	}
	lightCol, err := parseColor("light-color", opts.LightColor, def.lightColor)
	if err != nil {
		return mcrgNormalizedOpts{}, err
	}

	return mcrgNormalizedOpts{
		preset:           preset,
		length:           length,
		width:            width,
		height:           height,
		rearWheelRadius:  rearR,
		frontWheelRadius: frontR,
		spokes:           opts.Spokes,
		hoodOpen:         opts.HoodOpen,
		lanterns:         opts.Lanterns,
		segments:         opts.Segments,
		seed:             opts.Seed,
		bodyColor:        bodyCol,
		trimColor:        trimCol,
		seatColor:        seatCol,
		woodColor:        woodCol,
		ironColor:        ironCol,
		lightColor:       lightCol,
		matDefaults:      def,
	}, nil
}

type mcrgBuckets struct {
	body  *mcrgSubmesh
	trim  *mcrgSubmesh
	seat  *mcrgSubmesh
	wood  *mcrgSubmesh
	iron  *mcrgSubmesh
	light *mcrgSubmesh
}

// BuildMeshCarriage constructs a deterministic procedural historical or fantasy carriage model.
func BuildMeshCarriage(opts MeshCarriageOptions) (*scenemodel.Built, MeshCarriageReport, error) {
	cfg, err := mcrgNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCarriageReport{}, err
	}

	b := &mcrgBuckets{
		body:  &mcrgSubmesh{},
		trim:  &mcrgSubmesh{},
		seat:  &mcrgSubmesh{},
		wood:  &mcrgSubmesh{},
		iron:  &mcrgSubmesh{},
		light: &mcrgSubmesh{},
	}
	rng := mcrgNewRNG(cfg.seed)

	switch cfg.preset {
	case MeshCarriagePresetLandau:
		mcrgBuildLandau(cfg, rng, b)
	case MeshCarriagePresetHansom:
		mcrgBuildHansom(cfg, rng, b)
	case MeshCarriagePresetFairytale:
		mcrgBuildFairytale(cfg, rng, b)
	case MeshCarriagePresetImperial:
		mcrgBuildImperial(cfg, rng, b)
	case MeshCarriagePresetNoble:
		mcrgBuildNoble(cfg, rng, b)
	}

	// Ground the entire assembly so its lowest point rests cleanly at Y = 0.
	minY := math.Inf(1)
	allSubs := []*mcrgSubmesh{b.body, b.trim, b.seat, b.wood, b.iron, b.light}
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	md := cfg.matDefaults
	type mcrgSlot struct {
		name      string
		sub       *mcrgSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	emScale := md.emissiveScale
	slots := []mcrgSlot{
		{
			name:      "carriage_body",
			sub:       b.body,
			color:     cfg.bodyColor,
			roughness: md.bodyRoughness,
			metallic:  md.bodyMetallic,
		},
		{
			name:      "carriage_trim",
			sub:       b.trim,
			color:     cfg.trimColor,
			roughness: md.trimRoughness,
			metallic:  md.trimMetallic,
		},
		{
			name:      "carriage_seat",
			sub:       b.seat,
			color:     cfg.seatColor,
			roughness: md.seatRoughness,
			metallic:  0.0,
		},
		{
			name:      "carriage_wood",
			sub:       b.wood,
			color:     cfg.woodColor,
			roughness: md.woodRoughness,
			metallic:  0.0,
		},
		{
			name:      "carriage_iron",
			sub:       b.iron,
			color:     cfg.ironColor,
			roughness: md.ironRoughness,
			metallic:  md.ironMetallic,
		},
		{
			name:      "carriage_light",
			sub:       b.light,
			color:     cfg.lightColor,
			roughness: 0.14,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: float32(cfg.lightColor[0]) * emScale,
				Y: float32(cfg.lightColor[1]) * emScale,
				Z: float32(cfg.lightColor[2]) * emScale,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("carriage")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCarriageReport{}, fmt.Errorf("gen mesh carriage: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"carriage": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "carriage",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := MeshCarriageReport{
		Preset:           cfg.preset,
		Length:           cfg.length,
		Width:            cfg.width,
		Height:           cfg.height,
		RearWheelRadius:  cfg.rearWheelRadius,
		FrontWheelRadius: cfg.frontWheelRadius,
		Spokes:           cfg.spokes,
		HoodOpen:         cfg.hoodOpen,
		Lanterns:         cfg.lanterns,
		Segments:         cfg.segments,
		Seed:             cfg.seed,
		Vertices:         totalVerts,
		Triangles:        totalTris,
		Submeshes:        len(parts),
		Materials:        matNames,
		BoundsMin:        mcrgCleanVec3(bMin),
		BoundsMax:        mcrgCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCarriageGLB generates a procedural carriage and writes it atomically as a GLB to outPath.
func WriteMeshCarriageGLB(outPath string, opts MeshCarriageOptions) (MeshCarriageReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCarriageReport{}, errors.New("gen mesh carriage: output path is required")
	}

	built, rep, err := BuildMeshCarriage(opts)
	if err != nil {
		return MeshCarriageReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCarriageReport{}, fmt.Errorf("gen mesh carriage: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCarriageReport{}, fmt.Errorf("gen mesh carriage: mkdir: %w", err)
	}
	if err := mcrgWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCarriageReport{}, fmt.Errorf("gen mesh carriage: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Geometry primitives ---

type mcrgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrgSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrgNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrgSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mcrgVec3 struct {
	x, y, z float64
}

func mcrgAdd(a, b mcrgVec3) mcrgVec3 { return mcrgVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcrgSub(a, b mcrgVec3) mcrgVec3 { return mcrgVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcrgScale(a mcrgVec3, s float64) mcrgVec3 { return mcrgVec3{a.x * s, a.y * s, a.z * s} }

func mcrgDot(a, b mcrgVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mcrgCross(a, b mcrgVec3) mcrgVec3 {
	return mcrgVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcrgUnit(a mcrgVec3) mcrgVec3 {
	nx, ny, nz := mcrgNormalize3(a.x, a.y, a.z)
	return mcrgVec3{nx, ny, nz}
}

func mcrgOrthoBasis(axis mcrgVec3) (mcrgVec3, mcrgVec3, mcrgVec3) {
	w := mcrgUnit(axis)
	ref := mcrgVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcrgVec3{1, 0, 0}
	}
	u := mcrgUnit(mcrgCross(ref, w))
	v := mcrgUnit(mcrgCross(w, u))
	return u, v, w
}

// mcrgAddBoxBasis adds an oriented box centered at c with half-extents hx, hy, hz along axes ax, ay, az.
func mcrgAddBoxBasis(m *mcrgSubmesh, c mcrgVec3, sx, sy, sz float64, ax, ay, az mcrgVec3) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(u, v, w float64) mcrgVec3 {
		return mcrgAdd(c, mcrgAdd(mcrgScale(ax, u*hx), mcrgAdd(mcrgScale(ay, v*hy), mcrgScale(az, w*hz))))
	}
	addFace := func(p0, p1, p2, p3, n mcrgVec3) {
		v0 := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
		v1 := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
		v2 := m.AddVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
		v3 := m.AddVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(v0, v1, v2)
		m.AddTri(v0, v2, v3)
	}
	// +X
	addFace(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ax)
	// -X
	addFace(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mcrgScale(ax, -1))
	// +Y
	addFace(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), ay)
	// -Y
	addFace(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mcrgScale(ay, -1))
	// +Z
	addFace(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), az)
	// -Z
	addFace(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mcrgScale(az, -1))
}

func mcrgAddBox(m *mcrgSubmesh, c mcrgVec3, sx, sy, sz float64) {
	mcrgAddBoxBasis(m, c, sx, sy, sz, mcrgVec3{1, 0, 0}, mcrgVec3{0, 1, 0}, mcrgVec3{0, 0, 1})
}

func mcrgAddBoxRotX(m *mcrgSubmesh, c mcrgVec3, sx, sy, sz, rad float64) {
	cs, sn := math.Cos(rad), math.Sin(rad)
	ax := mcrgVec3{1, 0, 0}
	ay := mcrgVec3{0, cs, sn}
	az := mcrgVec3{0, -sn, cs}
	mcrgAddBoxBasis(m, c, sx, sy, sz, ax, ay, az)
}

func mcrgAddBoxRotY(m *mcrgSubmesh, c mcrgVec3, sx, sy, sz, rad float64) {
	cs, sn := math.Cos(rad), math.Sin(rad)
	ax := mcrgVec3{cs, 0, -sn}
	ay := mcrgVec3{0, 1, 0}
	az := mcrgVec3{sn, 0, cs}
	mcrgAddBoxBasis(m, c, sx, sy, sz, ax, ay, az)
}

func mcrgAddCylinder(m *mcrgSubmesh, p0, p1 mcrgVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mcrgSub(p1, p0)
	length := math.Sqrt(mcrgDot(axis, axis))
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mcrgOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mcrgVec3, rad, angle float64) mcrgVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcrgAdd(base, mcrgAdd(mcrgScale(uAxis, rad*c), mcrgScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcrgVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcrgAdd(mcrgScale(uAxis, c), mcrgScale(vAxis, s))
		return mcrgUnit(mcrgAdd(mcrgScale(radDir, nr), mcrgScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(sides)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)
		n0 := ringNorm(t0)
		n1 := ringNorm(t1)

		va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	if capStart && r0 > 1e-6 {
		nStart := mcrgScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

func mcrgAddTorus(m *mcrgSubmesh, center, axis mcrgVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mcrgOrthoBasis(axis)
	ringPtNorm := func(a, b float64) (mcrgVec3, mcrgVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mcrgAdd(mcrgScale(uAxis, ca), mcrgScale(vAxis, sa))
		n := mcrgUnit(mcrgAdd(mcrgScale(radDir, cb), mcrgScale(wAxis, sb)))
		p := mcrgAdd(center, mcrgAdd(mcrgScale(radDir, majorR+minorR*cb), mcrgScale(wAxis, minorR*sb)))
		return p, n
	}
	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

func mcrgAddSphere(m *mcrgSubmesh, c mcrgVec3, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 6 || vSegs < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	for iv := 0; iv < vSegs; iv++ {
		phi0 := -math.Pi*0.5 + math.Pi*float64(iv)/float64(vSegs)
		phi1 := -math.Pi*0.5 + math.Pi*float64(iv+1)/float64(vSegs)
		v0 := float64(iv) / float64(vSegs)
		v1 := float64(iv+1) / float64(vSegs)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for iu := 0; iu < uSegs; iu++ {
			th0 := 2.0 * math.Pi * float64(iu) / float64(uSegs)
			th1 := 2.0 * math.Pi * float64(iu+1) / float64(uSegs)
			u0 := float64(iu) / float64(uSegs)
			u1 := float64(iu+1) / float64(uSegs)

			eval := func(cp, sp, th float64) (mcrgVec3, mcrgVec3) {
				ct, st := math.Cos(th), math.Sin(th)
				p := mcrgVec3{c.x + rx*cp*ct, c.y + ry*sp, c.z + rz*cp*st}
				n := mcrgUnit(mcrgVec3{cp * ct / rx, sp / ry, cp * st / rz})
				return p, n
			}

			p00, n00 := eval(cp0, sp0, th0)
			p10, n10 := eval(cp0, sp0, th1)
			p11, n11 := eval(cp1, sp1, th1)
			p01, n01 := eval(cp1, sp1, th0)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)
			if iv > 0 {
				m.AddTri(va, vc, vb)
			}
			if iv < vSegs-1 {
				m.AddTri(va, vd, vc)
			}
		}
	}
}

// mcrgAddTubePolyline sweeps a circular tube along a 3D polyline.
func mcrgAddTubePolyline(m *mcrgSubmesh, pts []mcrgVec3, r0, r1 float64, sides int) {
	if len(pts) < 2 || sides < 4 {
		return
	}
	n := len(pts)
	for i := 0; i < n-1; i++ {
		t0 := float64(i) / float64(n-1)
		t1 := float64(i+1) / float64(n-1)
		ra := r0 + (r1-r0)*t0
		rb := r0 + (r1-r0)*t1
		mcrgAddCylinder(m, pts[i], pts[i+1], ra, rb, sides, i == 0, i == n-2)
	}
}

// mcrgAddArchedSheet builds a curved canopy/roof sheet extruded along X from -halfW to +halfW
// over a 2D polyline in (Y, Z) with thickness thick.
func mcrgAddArchedSheet(m *mcrgSubmesh, curveYZ [][2]float64, halfW, thick float64) {
	if len(curveYZ) < 2 || halfW <= 0 || thick <= 0 {
		return
	}
	for i := 0; i < len(curveYZ)-1; i++ {
		y0, z0 := curveYZ[i][0], curveYZ[i][1]
		y1, z1 := curveYZ[i+1][0], curveYZ[i+1][1]
		dy, dz := y1-y0, z1-z0
		segLen := math.Hypot(dy, dz)
		if segLen < 1e-6 {
			continue
		}
		az := mcrgUnit(mcrgVec3{0, dy, dz})
		ax := mcrgVec3{1, 0, 0}
		ay := mcrgUnit(mcrgCross(az, ax))
		mid := mcrgVec3{0, 0.5 * (y0 + y1), 0.5 * (z0 + z1)}
		mcrgAddBoxBasis(m, mid, halfW*2.0, thick, segLen*1.04, ax, ay, az)
	}
}

// --- Shared carriage sub-assemblies ---

// mcrgAddSpokedWheel builds a wooden spoked wheel with a forged iron outer tire, turned hub, and brass cap.
// The wheel lies in the YZ plane with axle along X. Lowest point is center.y - radius.
func mcrgAddSpokedWheel(wood, iron, trim *mcrgSubmesh, center mcrgVec3, radius float64, spokes, segs int, sideSign float64, phase float64, imperialStyle bool) {
	if radius <= 0.05 {
		return
	}
	majorSegs := segs
	if majorSegs < 12 {
		majorSegs = 12
	}
	minorSegs := segs / 2
	if minorSegs < 6 {
		minorSegs = 6
	}
	if minorSegs > 12 {
		minorSegs = 12
	}

	tireMinor := math.Max(0.014, radius*0.032)
	woodMinor := math.Max(0.022, radius*0.048)
	tireMajor := radius - tireMinor
	woodMajor := radius - tireMinor*1.55 - woodMinor*0.65

	axisX := mcrgVec3{1, 0, 0}
	// Outer forged iron rim band.
	mcrgAddTorus(iron, center, axisX, tireMajor, tireMinor, majorSegs, minorSegs)
	// Wooden felloe ring just inside the iron tire.
	mcrgAddTorus(wood, center, axisX, woodMajor, woodMinor, majorSegs, minorSegs)

	// Imperial gosho-guruma wheels feature a decorative inner wooden bracing ring.
	if imperialStyle {
		mcrgAddTorus(wood, center, axisX, woodMajor*0.58, woodMinor*0.55, majorSegs, minorSegs)
		mcrgAddTorus(trim, center, axisX, woodMajor*0.58, woodMinor*0.28, majorSegs, 6)
	}

	// Turned wooden hub barrel + outer brass hubcap.
	hubR := math.Max(0.055, radius*0.13)
	hubHalfW := math.Max(0.065, radius*0.14)
	pIn := mcrgVec3{center.x - sideSign*hubHalfW*0.75, center.y, center.z}
	pOut := mcrgVec3{center.x + sideSign*hubHalfW, center.y, center.z}
	pCap := mcrgVec3{center.x + sideSign*(hubHalfW+hubR*0.65), center.y, center.z}

	hubSides := segs
	if hubSides > 16 {
		hubSides = 16
	}
	mcrgAddCylinder(wood, pIn, pOut, hubR*0.92, hubR, hubSides, true, true)
	mcrgAddCylinder(trim, pOut, pCap, hubR*0.72, hubR*0.42, hubSides, false, true)
	mcrgAddTorus(trim, mcrgVec3{center.x + sideSign*hubHalfW*0.45, center.y, center.z}, axisX, hubR*1.02, hubR*0.14, hubSides, 6)

	// Tapered wooden spokes radiating from hub to felloe.
	spokeR0 := math.Max(0.011, radius*0.025)
	spokeR1 := spokeR0 * 0.72
	spokeSides := 6
	for i := 0; i < spokes; i++ {
		ang := phase + 2.0*math.Pi*float64(i)/float64(spokes)
		cy, cz := math.Cos(ang), math.Sin(ang)
		s0 := mcrgVec3{center.x, center.y + hubR*0.75*cy, center.z + hubR*0.75*cz}
		s1 := mcrgVec3{center.x, center.y + woodMajor*cy, center.z + woodMajor*cz}
		mcrgAddCylinder(wood, s0, s1, spokeR0, spokeR1, spokeSides, false, false)
	}
}

// mcrgAddCSpring builds a scrolled forged-iron C-spring in the YZ plane at x = xPos.
func mcrgAddCSpring(iron, trim *mcrgSubmesh, bottom, top mcrgVec3, curveDirZ, tubeR float64, segs int) {
	steps := segs / 2
	if steps < 6 {
		steps = 6
	}
	pts := make([]mcrgVec3, steps+1)
	midY := 0.5 * (bottom.y + top.y)
	spanY := top.y - bottom.y
	bulge := math.Max(0.16, math.Abs(spanY)*0.52)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := -math.Pi*0.48 + math.Pi*0.96*t
		y := midY + 0.5*spanY*math.Sin(ang)
		z := bottom.z + (top.z-bottom.z)*t + curveDirZ*bulge*math.Cos(ang)
		pts[i] = mcrgVec3{bottom.x, y, z}
	}
	mcrgAddTubePolyline(iron, pts, tubeR*1.15, tubeR*0.85, 6)
	// Brass scroll bosses at both ends.
	mcrgAddSphere(trim, bottom, tubeR*1.5, tubeR*1.5, tubeR*1.5, 8, 6)
	mcrgAddSphere(trim, top, tubeR*1.6, tubeR*1.6, tubeR*1.6, 8, 6)
}

// mcrgAddCarriageLamp constructs an ornate brass Victorian/royal carriage lantern with glowing core.
func mcrgAddCarriageLamp(trim, light *mcrgSubmesh, mount mcrgVec3, sideSign, scale float64, segs int, lit bool) {
	lampX := mount.x + sideSign*0.10*scale
	lampC := mcrgVec3{lampX, mount.y + 0.06*scale, mount.z}

	// Curved brass bracket from coach body to lantern.
	mcrgAddTubePolyline(trim, []mcrgVec3{
		mount,
		{mount.x + sideSign*0.06*scale, mount.y - 0.02*scale, mount.z},
		{lampX, mount.y - 0.01*scale, mount.z},
		{lampX, lampC.y - 0.08*scale, mount.z},
	}, 0.012*scale, 0.010*scale, 6)

	// Tapered bottom brass finial tail.
	mcrgAddCylinder(trim,
		mcrgVec3{lampX, lampC.y - 0.20*scale, mount.z},
		mcrgVec3{lampX, lampC.y - 0.07*scale, mount.z},
		0.008*scale, 0.042*scale, 8, true, true)

	// Glass body (emissive when lit, otherwise dim glass in trim/light).
	glassR := 0.055 * scale
	glassH := 0.14 * scale
	if lit {
		mcrgAddCylinder(light,
			mcrgVec3{lampX, lampC.y - 0.07*scale, mount.z},
			mcrgVec3{lampX, lampC.y - 0.07*scale + glassH, mount.z},
			glassR*0.85, glassR, 6, true, true)
	} else {
		mcrgAddCylinder(trim,
			mcrgVec3{lampX, lampC.y - 0.07*scale, mount.z},
			mcrgVec3{lampX, lampC.y - 0.07*scale + glassH, mount.z},
			glassR*0.85, glassR, 6, true, true)
	}

	// 4 corner brass ribs around glass housing.
	for i := 0; i < 4; i++ {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ox := math.Cos(a) * glassR * 1.06
		oz := math.Sin(a) * glassR * 1.06
		mcrgAddCylinder(trim,
			mcrgVec3{lampX + ox, lampC.y - 0.07*scale, mount.z + oz},
			mcrgVec3{lampX + ox, lampC.y - 0.07*scale + glassH, mount.z + oz},
			0.007*scale, 0.007*scale, 5, false, false)
	}

	// Stepped brass cap and finial.
	topY := lampC.y - 0.07*scale + glassH
	mcrgAddCylinder(trim,
		mcrgVec3{lampX, topY, mount.z},
		mcrgVec3{lampX, topY + 0.055*scale, mount.z},
		glassR*1.25, glassR*0.42, 8, true, true)
	mcrgAddSphere(trim, mcrgVec3{lampX, topY + 0.07*scale, mount.z}, 0.020*scale, 0.025*scale, 0.020*scale, 8, 6)
}

// mcrgAddTuftedBench adds a tufted velvet seat cushion with backrest and brass piping.
func mcrgAddTuftedBench(seat, trim *mcrgSubmesh, center mcrgVec3, width, depth, backH, facingSign float64) {
	// Main cushion slab.
	mcrgAddBox(seat, center, width, 0.12, depth)
	// Tufted bolsters across seat width.
	tufts := 4
	tuftW := width / float64(tufts)
	for i := 0; i < tufts; i++ {
		tx := -width*0.5 + tuftW*(float64(i)+0.5)
		mcrgAddSphere(seat, mcrgVec3{center.x + tx, center.y + 0.05, center.z}, tuftW*0.46, 0.055, depth*0.44, 8, 6)
	}
	// Backrest cushion.
	backZ := center.z - facingSign*(depth*0.5-0.06)
	backC := mcrgVec3{center.x, center.y + backH*0.5 + 0.04, backZ}
	mcrgAddBox(seat, backC, width, backH, 0.11)
	// Brass trim rail along backrest crest.
	mcrgAddCylinder(trim,
		mcrgVec3{center.x - width*0.5, backC.y + backH*0.52, backZ},
		mcrgVec3{center.x + width*0.5, backC.y + backH*0.52, backZ},
		0.016, 0.016, 8, true, true)
}

// mcrgAddHarnessShafts builds twin wooden harness shafts with iron tips and a front crossbar.
func mcrgAddHarnessShafts(wood, iron, trim *mcrgSubmesh, startZ, endZ, baseY, halfSpan float64) {
	for _, s := range []float64{-1, 1} {
		p0 := mcrgVec3{s * halfSpan, baseY, startZ}
		p1 := mcrgVec3{s * halfSpan * 0.92, baseY + 0.10, startZ + (endZ-startZ)*0.45}
		p2 := mcrgVec3{s * halfSpan * 0.78, baseY + 0.16, endZ}
		mcrgAddTubePolyline(wood, []mcrgVec3{p0, p1, p2}, 0.032, 0.022, 8)
		mcrgAddCylinder(trim, p2, mcrgVec3{p2.x, p2.y + 0.01, p2.z + 0.06}, 0.023, 0.016, 8, false, true)
	}
	// Whiffletree crossbar.
	barZ := startZ + (endZ-startZ)*0.22
	mcrgAddCylinder(wood,
		mcrgVec3{-halfSpan * 1.05, baseY + 0.05, barZ},
		mcrgVec3{halfSpan * 1.05, baseY + 0.05, barZ},
		0.028, 0.028, 8, true, true)
	mcrgAddTorus(iron, mcrgVec3{0, baseY + 0.05, barZ}, mcrgVec3{0, 1, 0}, 0.045, 0.012, 10, 6)
}

// --- Preset 1: Victorian Landau Open-Top Touring Carriage ---

func mcrgBuildLandau(cfg mcrgNormalizedOpts, rng *mcrgRNG, b *mcrgBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	rRear, rFront := cfg.rearWheelRadius, cfg.frontWheelRadius
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 0.5

	trackHalf := W * 0.5
	bodyW := W * 0.66
	rearZ := -L * 0.34
	frontZ := L * 0.36

	// 4 spoked wheels grounded at Y = 0.
	for _, s := range []float64{-1, 1} {
		mcrgAddSpokedWheel(b.wood, b.iron, b.trim, mcrgVec3{s * trackHalf, rRear, rearZ}, rRear, cfg.spokes, segs, s, phase, false)
		mcrgAddSpokedWheel(b.wood, b.iron, b.trim, mcrgVec3{s * (trackHalf * 0.96), rFront, frontZ}, rFront, cfg.spokes, segs, s, phase+0.3, false)
	}

	// Forged iron axles & longitudinal undercarriage perch frame.
	mcrgAddCylinder(b.iron, mcrgVec3{-trackHalf, rRear, rearZ}, mcrgVec3{trackHalf, rRear, rearZ}, 0.032, 0.032, 8, true, true)
	mcrgAddCylinder(b.iron, mcrgVec3{-trackHalf * 0.96, rFront, frontZ}, mcrgVec3{trackHalf * 0.96, rFront, frontZ}, 0.028, 0.028, 8, true, true)

	// Swept undercarriage perch bars connecting front and rear axles.
	for _, s := range []float64{-1, 1} {
		px := s * bodyW * 0.36
		mcrgAddTubePolyline(b.iron, []mcrgVec3{
			{px, rRear, rearZ},
			{px, math.Min(rRear, rFront) * 0.72, rearZ * 0.35},
			{px, math.Min(rRear, rFront) * 0.72, frontZ * 0.35},
			{px, rFront + 0.05, frontZ},
		}, 0.026, 0.024, 6)
	}
	// Front turntable fifth-wheel steering ring.
	mcrgAddTorus(b.iron, mcrgVec3{0, rFront + 0.06, frontZ}, mcrgVec3{0, 1, 0}, bodyW*0.30, 0.018, segs, 6)

	// Coach tub elevation.
	tubBaseY := math.Max(rRear*0.92, 0.56)
	tubH := math.Max(0.46, (H-tubBaseY)*0.42)
	tubLen := L * 0.54
	tubCenterZ := -L * 0.06

	// 4 scrolled Victorian C-springs suspending the body.
	for _, s := range []float64{-1, 1} {
		sx := s * (bodyW * 0.52)
		mcrgAddCSpring(b.iron, b.trim,
			mcrgVec3{sx, rRear + 0.02, rearZ},
			mcrgVec3{sx, tubBaseY + tubH*0.72, tubCenterZ - tubLen*0.48},
			-1, 0.024, segs)
		mcrgAddCSpring(b.iron, b.trim,
			mcrgVec3{sx, rFront + 0.06, frontZ},
			mcrgVec3{sx, tubBaseY + tubH*0.58, tubCenterZ + tubLen*0.46},
			1, 0.022, segs)
	}

	// Boat-shaped open-top Landau passenger tub (lower well + sloped fore/aft quarters + side walls).
	mcrgAddBox(b.body, mcrgVec3{0, tubBaseY, tubCenterZ}, bodyW, 0.12, tubLen*0.62)
	// Side panels with brass waist molding.
	wallH := tubH
	for _, s := range []float64{-1, 1} {
		wx := s * (bodyW*0.5 - 0.04)
		mcrgAddBox(b.body, mcrgVec3{wx, tubBaseY + wallH*0.5, tubCenterZ}, 0.08, wallH, tubLen)
		// Gilded waist trim rail.
		mcrgAddBox(b.trim, mcrgVec3{wx + s*0.045, tubBaseY + wallH*0.86, tubCenterZ}, 0.022, 0.036, tubLen*1.02)
		mcrgAddBox(b.trim, mcrgVec3{wx + s*0.045, tubBaseY + wallH*0.18, tubCenterZ}, 0.020, 0.026, tubLen*0.92)
		// Side entry step plate with iron bracket.
		stepY := tubBaseY - 0.18
		mcrgAddBox(b.iron, mcrgVec3{s * (bodyW*0.5 + 0.10), stepY, tubCenterZ}, 0.18, 0.028, 0.28)
		mcrgAddCylinder(b.iron, mcrgVec3{s * (bodyW * 0.45), tubBaseY, tubCenterZ}, mcrgVec3{s * (bodyW*0.5 + 0.08), stepY, tubCenterZ}, 0.016, 0.016, 6, false, false)
	}
	// Sloped rear bulkhead and front knee-wall.
	mcrgAddBoxRotX(b.body, mcrgVec3{0, tubBaseY + wallH*0.54, tubCenterZ - tubLen*0.50}, bodyW, wallH*1.06, 0.09, -0.22)
	mcrgAddBoxRotX(b.body, mcrgVec3{0, tubBaseY + wallH*0.48, tubCenterZ + tubLen*0.50}, bodyW, wallH*0.95, 0.09, 0.20)

	// Facing tufted velvet bench seats inside the open cabin.
	seatY := tubBaseY + 0.22
	mcrgAddTuftedBench(b.seat, b.trim, mcrgVec3{0, seatY, tubCenterZ - tubLen*0.26}, bodyW-0.18, 0.44, wallH*0.65, 1)
	mcrgAddTuftedBench(b.seat, b.trim, mcrgVec3{0, seatY, tubCenterZ + tubLen*0.26}, bodyW-0.18, 0.40, wallH*0.55, -1)

	// Articulated folding leather calash hood at the rear.
	// hoodOpen = 0 -> upright protective canopy over rear seat; hoodOpen = 1 -> folded down cleanly behind seat.
	pivotY := tubBaseY + wallH*0.88
	pivotZ := tubCenterZ - tubLen*0.42
	hoodR := math.Max(0.45, H-pivotY)
	startAngle := 0.18 + cfg.hoodOpen*0.92 // radians from vertical toward rear
	endAngle := 1.48                       // rear anchored edge
	if startAngle > endAngle-0.18 {
		startAngle = endAngle - 0.18
	}
	ribCount := 4
	curveYZ := make([][2]float64, 0, ribCount*2+1)
	for i := 0; i <= ribCount*2; i++ {
		t := float64(i) / float64(ribCount*2)
		ang := startAngle + (endAngle-startAngle)*t
		cy := pivotY + hoodR*math.Cos(ang)
		cz := pivotZ - hoodR*math.Sin(ang)
		curveYZ = append(curveYZ, [2]float64{cy, cz})
	}
	mcrgAddArchedSheet(b.seat, curveYZ, bodyW*0.48, 0.032)
	// Exterior folding iron/brass landau S-joint Landau bars on both sides of the hood.
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		ang := startAngle + (endAngle-startAngle)*t
		ry := pivotY + hoodR*math.Cos(ang)
		rz := pivotZ - hoodR*math.Sin(ang)
		mcrgAddCylinder(b.iron, mcrgVec3{-bodyW * 0.48, ry, rz}, mcrgVec3{bodyW * 0.48, ry, rz}, 0.014, 0.014, 6, true, true)
		for _, s := range []float64{-1, 1} {
			mcrgAddCylinder(b.trim, mcrgVec3{s * bodyW * 0.50, pivotY, pivotZ}, mcrgVec3{s * bodyW * 0.49, ry, rz}, 0.012, 0.011, 6, true, true)
		}
	}

	// Raised front coachman's box seat with angled footboard & brass grab rail.
	boxZ := frontZ - 0.08
	boxY := tubBaseY + wallH*0.82
	mcrgAddBox(b.body, mcrgVec3{0, boxY - 0.16, boxZ}, bodyW*0.86, 0.34, 0.48)
	mcrgAddBox(b.seat, mcrgVec3{0, boxY + 0.06, boxZ - 0.02}, bodyW*0.80, 0.11, 0.38)
	// Angled leather-and-wood dashboard + footboard.
	mcrgAddBoxRotX(b.body, mcrgVec3{0, boxY - 0.12, boxZ + 0.34}, bodyW*0.82, 0.07, 0.36, -0.35)
	mcrgAddBoxRotX(b.body, mcrgVec3{0, boxY + 0.14, boxZ + 0.46}, bodyW*0.84, 0.36, 0.05, 0.25)
	mcrgAddCylinder(b.trim,
		mcrgVec3{-bodyW * 0.42, boxY + 0.32, boxZ + 0.50},
		mcrgVec3{bodyW * 0.42, boxY + 0.32, boxZ + 0.50},
		0.015, 0.015, 8, true, true)

	// Twin harness shafts extending forward.
	mcrgAddHarnessShafts(b.wood, b.iron, b.trim, frontZ, frontZ+L*0.42, rFront+0.12, bodyW*0.42)

	// Brass carriage lamps flanking the coachman's box.
	if cfg.lanterns {
		for _, s := range []float64{-1, 1} {
			mcrgAddCarriageLamp(b.trim, b.light, mcrgVec3{s * bodyW * 0.44, boxY + 0.08, boxZ + 0.18}, s, 1.0, segs, true)
		}
	}
}

// --- Preset 2: London Two-Wheeled Hansom Cab ---

func mcrgBuildHansom(cfg mcrgNormalizedOpts, rng *mcrgRNG, b *mcrgBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	rWheel := cfg.rearWheelRadius
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 0.5

	trackHalf := W * 0.5
	cabW := W * 0.64
	cabLen := L * 0.62
	axleZ := -L * 0.04

	// 2 giant London spoked wheels.
	for _, s := range []float64{-1, 1} {
		mcrgAddSpokedWheel(b.wood, b.iron, b.trim, mcrgVec3{s * trackHalf, rWheel, axleZ}, rWheel, cfg.spokes, segs, s, phase, false)
	}

	// Cranked dropped under-axle so the cab floor rides low for easy entry.
	floorY := math.Max(0.36, rWheel*0.48)
	mcrgAddTubePolyline(b.iron, []mcrgVec3{
		{-trackHalf, rWheel, axleZ},
		{-cabW * 0.56, rWheel, axleZ},
		{-cabW * 0.52, floorY - 0.06, axleZ},
		{cabW * 0.52, floorY - 0.06, axleZ},
		{cabW * 0.56, rWheel, axleZ},
		{trackHalf, rWheel, axleZ},
	}, 0.032, 0.032, 8)

	// Twin side elliptical leaf springs.
	for _, s := range []float64{-1, 1} {
		sx := s * (cabW*0.5 + 0.07)
		mcrgAddTubePolyline(b.iron, []mcrgVec3{
			{sx, rWheel - 0.10, axleZ - cabLen*0.36},
			{sx, rWheel - 0.02, axleZ},
			{sx, rWheel - 0.10, axleZ + cabLen*0.36},
		}, 0.022, 0.022, 6)
		mcrgAddTubePolyline(b.iron, []mcrgVec3{
			{sx, rWheel - 0.10, axleZ - cabLen*0.36},
			{sx, rWheel - 0.20, axleZ},
			{sx, rWheel - 0.10, axleZ + cabLen*0.36},
		}, 0.022, 0.022, 6)
	}

	// Enclosed cab body.
	roofY := math.Max(floorY+1.15, H*0.84)
	cabH := roofY - floorY
	mcrgAddBox(b.body, mcrgVec3{0, floorY, axleZ}, cabW, 0.09, cabLen)
	// Rear wall.
	mcrgAddBox(b.body, mcrgVec3{0, floorY + cabH*0.5, axleZ - cabLen*0.5}, cabW, cabH, 0.09)
	// Side walls with window cutouts (lower waist + upper header + corner pillars).
	waistH := cabH * 0.48
	for _, s := range []float64{-1, 1} {
		wx := s * (cabW*0.5 - 0.04)
		mcrgAddBox(b.body, mcrgVec3{wx, floorY + waistH*0.5, axleZ}, 0.08, waistH, cabLen)
		mcrgAddBox(b.body, mcrgVec3{wx, roofY - 0.08, axleZ}, 0.08, 0.16, cabLen)
		// Front & rear side pillars.
		mcrgAddBox(b.body, mcrgVec3{wx, floorY + cabH*0.5, axleZ - cabLen*0.44}, 0.08, cabH, 0.12)
		mcrgAddBox(b.body, mcrgVec3{wx, floorY + cabH*0.5, axleZ + cabLen*0.44}, 0.08, cabH, 0.12)
		// Brass window molding frame.
		mcrgAddBox(b.trim, mcrgVec3{wx + s*0.044, floorY + waistH, axleZ}, 0.018, 0.032, cabLen*0.96)
		// Mudguard wing over wheel.
		mcrgAddBox(b.body, mcrgVec3{s * (cabW*0.5 + 0.06), rWheel + 0.12, axleZ}, 0.06, 0.04, rWheel*0.95)
	}

	// Curved overhanging hansom roof.
	roofCurve := [][2]float64{
		{roofY - 0.02, axleZ - cabLen*0.54},
		{roofY + 0.10, axleZ - cabLen*0.18},
		{roofY + 0.12, axleZ + cabLen*0.22},
		{roofY + 0.04, axleZ + cabLen*0.64},
	}
	mcrgAddArchedSheet(b.body, roofCurve, cabW*0.53, 0.06)
	// Brass roof luggage/reins rail.
	for _, s := range []float64{-1, 1} {
		mcrgAddCylinder(b.trim,
			mcrgVec3{s * cabW * 0.48, roofY + 0.14, axleZ - cabLen*0.42},
			mcrgVec3{s * cabW * 0.48, roofY + 0.14, axleZ + cabLen*0.42},
			0.014, 0.014, 6, true, true)
	}

	// Interior tufted velvet passenger bench.
	mcrgAddTuftedBench(b.seat, b.trim, mcrgVec3{0, floorY + 0.28, axleZ - cabLen*0.20}, cabW-0.18, 0.46, cabH*0.48, 1)

	// Folding front apron doors (two hinged half-doors swung outward by cfg.hoodOpen).
	doorH := waistH * 0.96
	doorW := cabW * 0.47
	doorZ := axleZ + cabLen*0.49
	openAng := cfg.hoodOpen * 1.15 // 0 = closed, 1 = wide open
	for _, s := range []float64{-1, 1} {
		hingeX := s * (cabW*0.5 - 0.04)
		// Angle pivots outward around Y axis at the side pillar.
		ang := -s * openAng
		dirX := -s * math.Cos(ang)
		dirZ := math.Sin(math.Abs(ang))
		center := mcrgVec3{
			hingeX + dirX*doorW*0.5,
			floorY + doorH*0.5 + 0.04,
			doorZ + dirZ*doorW*0.5,
		}
		mcrgAddBoxRotY(b.body, center, doorW, doorH, 0.05, ang)
		mcrgAddBoxRotY(b.trim, mcrgVec3{center.x, center.y + doorH*0.46, center.z}, doorW*0.98, 0.032, 0.06, ang)
	}

	// Iconic high rear elevated driver's perch behind the roof.
	perchZ := axleZ - cabLen*0.5 - 0.24
	perchY := math.Min(H-0.22, roofY+0.04)
	mcrgAddBox(b.body, mcrgVec3{0, perchY - 0.18, perchZ}, cabW*0.62, 0.34, 0.40)
	mcrgAddBox(b.seat, mcrgVec3{0, perchY + 0.04, perchZ}, cabW*0.58, 0.10, 0.36)
	// Rear driver's iron armrest rails & support struts.
	for _, s := range []float64{-1, 1} {
		mcrgAddCylinder(b.iron,
			mcrgVec3{s * cabW * 0.30, floorY + 0.25, axleZ - cabLen*0.5},
			mcrgVec3{s * cabW * 0.30, perchY - 0.18, perchZ - 0.12},
			0.022, 0.020, 6, true, true)
		mcrgAddCylinder(b.trim,
			mcrgVec3{s * cabW * 0.30, perchY + 0.20, perchZ - 0.16},
			mcrgVec3{s * cabW * 0.30, perchY + 0.20, perchZ + 0.16},
			0.014, 0.014, 6, true, true)
	}

	// Twin forward harness shafts.
	mcrgAddHarnessShafts(b.wood, b.iron, b.trim, axleZ+cabLen*0.36, axleZ+cabLen*0.5+L*0.62, floorY+0.26, cabW*0.44)

	// Side brass gas/oil carriage lamps flanking the upper front corners.
	if cfg.lanterns {
		for _, s := range []float64{-1, 1} {
			mcrgAddCarriageLamp(b.trim, b.light, mcrgVec3{s * cabW * 0.50, roofY - 0.18, axleZ + cabLen*0.42}, s, 0.95, segs, true)
		}
	}
}

// --- Preset 3: Fairytale Pumpkin-Ribbed Gilded Royal Carriage ---

func mcrgBuildFairytale(cfg mcrgNormalizedOpts, rng *mcrgRNG, b *mcrgBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	rRear, rFront := cfg.rearWheelRadius, cfg.frontWheelRadius
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 0.5

	trackHalf := W * 0.5
	rearZ := -L * 0.34
	frontZ := L * 0.36

	// 4 gilded spoked wheels.
	for _, s := range []float64{-1, 1} {
		mcrgAddSpokedWheel(b.wood, b.iron, b.trim, mcrgVec3{s * trackHalf, rRear, rearZ}, rRear, cfg.spokes, segs, s, phase, false)
		mcrgAddSpokedWheel(b.wood, b.iron, b.trim, mcrgVec3{s * (trackHalf * 0.92), rFront, frontZ}, rFront, cfg.spokes, segs, s, phase+0.25, false)
	}

	// Axles & scrolled gilded swan-neck chassis beams.
	mcrgAddCylinder(b.iron, mcrgVec3{-trackHalf, rRear, rearZ}, mcrgVec3{trackHalf, rRear, rearZ}, 0.030, 0.030, 8, true, true)
	mcrgAddCylinder(b.iron, mcrgVec3{-trackHalf * 0.92, rFront, frontZ}, mcrgVec3{trackHalf * 0.92, rFront, frontZ}, 0.026, 0.026, 8, true, true)

	// Pumpkin cabin center and dimensions.
	cabinBottomY := math.Max(rRear*0.86, 0.62)
	crownH := 0.34
	cabinH := math.Max(0.95, H-cabinBottomY-crownH)
	cabinRY := cabinH * 0.5
	cabinCenterY := cabinBottomY + cabinRY
	cabinRX := W * 0.37
	cabinRZ := L * 0.29
	cabinCenterZ := -L * 0.04

	// Ornate scrolled vine chassis rails + C-springs.
	for _, s := range []float64{-1, 1} {
		px := s * cabinRX * 0.72
		mcrgAddTubePolyline(b.trim, []mcrgVec3{
			{px, rRear, rearZ},
			{px, cabinBottomY - 0.12, cabinCenterZ - cabinRZ*0.65},
			{px, cabinBottomY - 0.18, cabinCenterZ},
			{px, cabinBottomY - 0.12, cabinCenterZ + cabinRZ*0.65},
			{px, rFront + 0.06, frontZ},
		}, 0.028, 0.024, 8)
		mcrgAddCSpring(b.trim, b.trim,
			mcrgVec3{px, rRear, rearZ},
			mcrgVec3{px, cabinCenterY - cabinRY*0.2, cabinCenterZ - cabinRZ*0.92},
			-1, 0.024, segs)
		mcrgAddCSpring(b.trim, b.trim,
			mcrgVec3{px, rFront + 0.05, frontZ},
			mcrgVec3{px, cabinCenterY - cabinRY*0.25, cabinCenterZ + cabinRZ*0.92},
			1, 0.022, segs)
	}

	// Pumpkin-ribbed white-and-gold spherical coach body (12 sculpted meridian lobes + gilded vine ribs).
	lobeCount := 12
	lobeSegsU := segs / 2
	if lobeSegsU < 6 {
		lobeSegsU = 6
	}
	lobeSegsV := segs / 2
	if lobeSegsV < 6 {
		lobeSegsV = 6
	}
	for i := 0; i < lobeCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(lobeCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		lobeC := mcrgVec3{
			cabinRX * 0.24 * ca,
			cabinCenterY,
			cabinCenterZ + cabinRZ*0.24*sa,
		}
		mcrgAddSphere(b.body, lobeC, cabinRX*0.78, cabinRY*0.96, cabinRZ*0.78, lobeSegsU, lobeSegsV)

		// Gilded scrolled vine rib along the meridian seam.
		seamAng := ang + math.Pi/float64(lobeCount)
		cs, ss := math.Cos(seamAng), math.Sin(seamAng)
		ribPts := make([]mcrgVec3, 9)
		for k := 0; k <= 8; k++ {
			phi := -math.Pi*0.44 + math.Pi*0.88*float64(k)/8.0
			cp, sp := math.Cos(phi), math.Sin(phi)
			ribPts[k] = mcrgVec3{
				cabinRX * 1.03 * cp * cs,
				cabinCenterY + cabinRY*0.99*sp,
				cabinCenterZ + cabinRZ*1.03*cp*ss,
			}
		}
		mcrgAddTubePolyline(b.trim, ribPts, 0.020, 0.020, 6)
	}

	// Warm glowing crystal oval windows on both sides, front, and back, framed by gilded vine arches.
	for _, s := range []float64{-1, 1} {
		winC := mcrgVec3{s * cabinRX * 0.96, cabinCenterY + cabinRY*0.12, cabinCenterZ}
		mcrgAddSphere(b.light, winC, 0.06, cabinRY*0.44, cabinRZ*0.36, 10, 8)
		mcrgAddTorus(b.trim, mcrgVec3{s * cabinRX * 1.00, cabinCenterY + cabinRY*0.12, cabinCenterZ}, mcrgVec3{1, 0, 0}, cabinRY*0.42, 0.028, segs, 6)
		// Gilded royal side step (extends slightly further with cfg.hoodOpen).
		stepOut := 0.14 + cfg.hoodOpen*0.12
		mcrgAddBox(b.trim, mcrgVec3{s * (cabinRX + stepOut), cabinBottomY - 0.16, cabinCenterZ}, 0.22, 0.036, 0.34)
		// Velvet interior cushion visible at window base.
		mcrgAddBox(b.seat, mcrgVec3{s * cabinRX * 0.55, cabinCenterY - cabinRY*0.38, cabinCenterZ}, 0.16, 0.12, cabinRZ*0.58)
	}
	// Front & rear glowing crystal windows.
	for _, s := range []float64{-1, 1} {
		wz := cabinCenterZ + s*cabinRZ*0.96
		mcrgAddSphere(b.light, mcrgVec3{0, cabinCenterY + cabinRY*0.12, wz}, cabinRX*0.34, cabinRY*0.38, 0.06, 10, 8)
		mcrgAddTorus(b.trim, mcrgVec3{0, cabinCenterY + cabinRY*0.12, cabinCenterZ + s*cabinRZ*1.00}, mcrgVec3{0, 0, 1}, cabinRX*0.34, 0.026, segs, 6)
	}

	// Royal gilded crown finial atop the pumpkin dome.
	crownBaseY := cabinCenterY + cabinRY*0.94
	crownR := math.Min(cabinRX, cabinRZ) * 0.34
	mcrgAddTorus(b.trim, mcrgVec3{0, crownBaseY, cabinCenterZ}, mcrgVec3{0, 1, 0}, crownR, 0.028, segs, 6)
	for i := 0; i < 6; i++ {
		a := 2.0 * math.Pi * float64(i) / 6.0
		ca, sa := math.Cos(a), math.Sin(a)
		mcrgAddTubePolyline(b.trim, []mcrgVec3{
			{crownR * ca, crownBaseY, cabinCenterZ + crownR*sa},
			{crownR * 1.18 * ca, crownBaseY + crownH*0.52, cabinCenterZ + crownR*1.18*sa},
			{0, crownBaseY + crownH*0.85, cabinCenterZ},
		}, 0.020, 0.015, 6)
	}
	mcrgAddSphere(b.trim, mcrgVec3{0, crownBaseY + crownH*0.92, cabinCenterZ}, 0.055, 0.070, 0.055, 10, 8)

	// Elevated scrolled-vine coachman's perch in front.
	perchZ := frontZ - 0.02
	perchY := cabinCenterY + cabinRY*0.18
	mcrgAddBox(b.seat, mcrgVec3{0, perchY, perchZ}, W*0.42, 0.12, 0.34)
	mcrgAddBox(b.trim, mcrgVec3{0, perchY - 0.09, perchZ}, W*0.45, 0.06, 0.38)
	for _, s := range []float64{-1, 1} {
		mcrgAddTubePolyline(b.trim, []mcrgVec3{
			{s * W * 0.20, rFront + 0.06, frontZ},
			{s * W * 0.22, perchY - 0.16, perchZ + 0.18},
			{s * W * 0.20, perchY - 0.08, perchZ},
		}, 0.024, 0.018, 6)
	}

	// Twin gilded shafts.
	mcrgAddHarnessShafts(b.wood, b.iron, b.trim, frontZ, frontZ+L*0.40, rFront+0.12, W*0.26)

	// 4 fairytale gilded lanterns at front and rear corners.
	if cfg.lanterns {
		for _, sx := range []float64{-1, 1} {
			mcrgAddCarriageLamp(b.trim, b.light, mcrgVec3{sx * cabinRX * 0.72, cabinCenterY + cabinRY*0.45, cabinCenterZ + cabinRZ*0.76}, sx, 1.05, segs, true)
			mcrgAddCarriageLamp(b.trim, b.light, mcrgVec3{sx * cabinRX * 0.72, cabinCenterY + cabinRY*0.45, cabinCenterZ - cabinRZ*0.76}, sx, 0.95, segs, true)
		}
	}
}

// --- Preset 4: Japanese Imperial Ox-Drawn Gosho-Guruma ---

func mcrgBuildImperial(cfg mcrgNormalizedOpts, rng *mcrgRNG, b *mcrgBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	rWheel := cfg.rearWheelRadius
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 0.5

	trackHalf := W * 0.5
	cabinW := W * 0.66
	cabinLen := L * 0.50
	axleZ := -L * 0.08

	// Giant multi-spoked gosho-guruma wheels (use at least 16 spokes if user chose fewer? Honor cfg.spokes directly).
	for _, s := range []float64{-1, 1} {
		mcrgAddSpokedWheel(b.wood, b.iron, b.trim, mcrgVec3{s * trackHalf, rWheel, axleZ}, rWheel, cfg.spokes, segs, s, phase, true)
	}

	// Heavy lacquered axle with gilded axle-end caps.
	mcrgAddCylinder(b.body, mcrgVec3{-trackHalf * 1.06, rWheel, axleZ}, mcrgVec3{trackHalf * 1.06, rWheel, axleZ}, 0.048, 0.048, 10, true, true)
	for _, s := range []float64{-1, 1} {
		mcrgAddCylinder(b.trim, mcrgVec3{s * trackHalf * 1.05, rWheel, axleZ}, mcrgVec3{s * trackHalf * 1.14, rWheel, axleZ}, 0.056, 0.036, 10, true, true)
	}

	// Long twin ox-shafts (nagae) extending forward and supporting the under-frame.
	deckY := rWheel + 0.14
	for _, s := range []float64{-1, 1} {
		sx := s * cabinW * 0.34
		mcrgAddTubePolyline(b.body, []mcrgVec3{
			{sx, deckY - 0.06, axleZ - cabinLen*0.64},
			{sx, deckY - 0.06, axleZ + cabinLen*0.52},
			{sx * 0.92, deckY + 0.02, axleZ + cabinLen*0.52 + L*0.26},
			{sx * 0.82, deckY + 0.14, axleZ + cabinLen*0.52 + L*0.52},
		}, 0.042, 0.032, 8)
		// Gold kanagu tips on shaft ends.
		mcrgAddCylinder(b.trim,
			mcrgVec3{sx * 0.82, deckY + 0.14, axleZ + cabinLen*0.52 + L*0.52},
			mcrgVec3{sx * 0.80, deckY + 0.16, axleZ + cabinLen*0.52 + L*0.58},
			0.035, 0.024, 8, false, true)
	}
	// Front ox yoke crossbar (kubiki).
	yokeZ := axleZ + cabinLen*0.52 + L*0.46
	mcrgAddCylinder(b.wood,
		mcrgVec3{-cabinW * 0.44, deckY + 0.16, yokeZ},
		mcrgVec3{cabinW * 0.44, deckY + 0.16, yokeZ},
		0.034, 0.034, 8, true, true)

	// Black-lacquered box cabin (yagata) with gold-trimmed corner posts and lower balustrade.
	roofPeakY := math.Max(deckY+1.05, H)
	eaveY := roofPeakY - 0.28
	cabinH := eaveY - deckY

	// Lacquered floor deck & front/rear threshold platforms.
	mcrgAddBox(b.body, mcrgVec3{0, deckY, axleZ}, cabinW*1.04, 0.10, cabinLen*1.12)
	mcrgAddBox(b.trim, mcrgVec3{0, deckY + 0.055, axleZ}, cabinW*1.06, 0.024, cabinLen*1.14)

	// Lower lacquered waist panels + 4 corner pillars with gold fittings.
	waistH := cabinH * 0.44
	for _, s := range []float64{-1, 1} {
		wx := s * (cabinW*0.5 - 0.04)
		mcrgAddBox(b.body, mcrgVec3{wx, deckY + waistH*0.5, axleZ}, 0.08, waistH, cabinLen)
		// Gold waist band & decorative studs.
		mcrgAddBox(b.trim, mcrgVec3{wx + s*0.045, deckY + waistH, axleZ}, 0.020, 0.032, cabinLen*1.02)
		mcrgAddBox(b.trim, mcrgVec3{wx + s*0.045, deckY + 0.08, axleZ}, 0.020, 0.028, cabinLen*1.02)
		for _, sz := range []float64{-1, 1} {
			pz := axleZ + sz*(cabinLen*0.5-0.04)
			mcrgAddBox(b.body, mcrgVec3{wx, deckY + cabinH*0.5, pz}, 0.09, cabinH, 0.09)
			mcrgAddBox(b.trim, mcrgVec3{wx, deckY + cabinH - 0.05, pz}, 0.105, 0.08, 0.105)
			mcrgAddBox(b.trim, mcrgVec3{wx, deckY + 0.08, pz}, 0.105, 0.08, 0.105)
		}
	}

	// Interior vermilion silk cushion visible inside the cabin.
	mcrgAddBox(b.seat, mcrgVec3{0, deckY + 0.14, axleZ}, cabinW-0.20, 0.14, cabinLen-0.24)

	// Rolled bamboo blinds (sudare) with vermilion silk borders on front, rear, and upper sides.
	// hoodOpen = 0 -> blinds fully lowered; hoodOpen = 1 -> rolled up high.
	blindOpenH := cabinH * 0.54
	hangingH := blindOpenH * (1.0 - cfg.hoodOpen*0.72)
	blindTopY := eaveY - 0.04
	rollR := 0.028 + cfg.hoodOpen*0.030

	// Front & rear sudare blinds.
	for _, sz := range []float64{-1, 1} {
		bz := axleZ + sz*(cabinLen*0.5-0.02)
		mcrgAddBox(b.wood, mcrgVec3{0, blindTopY - hangingH*0.5, bz}, cabinW-0.18, hangingH, 0.024)
		// Vermilion silk border strips + rolled cylinder at bottom.
		mcrgAddBox(b.seat, mcrgVec3{0, blindTopY - 0.03, bz + sz*0.014}, cabinW-0.16, 0.06, 0.018)
		mcrgAddCylinder(b.wood,
			mcrgVec3{-(cabinW*0.5 - 0.08), blindTopY - hangingH, bz},
			mcrgVec3{cabinW*0.5 - 0.08, blindTopY - hangingH, bz},
			rollR, rollR, 8, true, true)
	}
	// Side upper blinds.
	for _, s := range []float64{-1, 1} {
		bx := s * (cabinW*0.5 - 0.03)
		mcrgAddBox(b.wood, mcrgVec3{bx, blindTopY - hangingH*0.5, axleZ}, 0.024, hangingH, cabinLen-0.20)
		mcrgAddCylinder(b.wood,
			mcrgVec3{bx, blindTopY - hangingH, axleZ - (cabinLen*0.5 - 0.10)},
			mcrgVec3{bx, blindTopY - hangingH, axleZ + (cabinLen*0.5 - 0.10)},
			rollR*0.85, rollR*0.85, 8, true, true)
	}

	// Sweeping arched bamboo roof (ajiro-guruma style) curving gracefully at front and rear eaves.
	roofCurve := [][2]float64{
		{eaveY + 0.04, axleZ - cabinLen*0.72},
		{eaveY + 0.01, axleZ - cabinLen*0.52},
		{eaveY + 0.18, axleZ - cabinLen*0.24},
		{roofPeakY - 0.03, axleZ},
		{eaveY + 0.18, axleZ + cabinLen*0.24},
		{eaveY + 0.01, axleZ + cabinLen*0.52},
		{eaveY + 0.04, axleZ + cabinLen*0.72},
	}
	mcrgAddArchedSheet(b.wood, roofCurve, cabinW*0.58, 0.065)
	// Gold ridge pole & upturned gable trim.
	mcrgAddCylinder(b.trim,
		mcrgVec3{-cabinW * 0.60, roofPeakY, axleZ},
		mcrgVec3{cabinW * 0.60, roofPeakY, axleZ},
		0.034, 0.034, 10, true, true)
	for _, s := range []float64{-1, 1} {
		mcrgAddSphere(b.trim, mcrgVec3{s * cabinW * 0.61, roofPeakY, axleZ}, 0.045, 0.045, 0.045, 8, 6)
	}

	// Hanging imperial court lanterns under the front eaves.
	if cfg.lanterns {
		for _, s := range []float64{-1, 1} {
			mcrgAddCarriageLamp(b.trim, b.light, mcrgVec3{s * cabinW * 0.48, eaveY - 0.16, axleZ + cabinLen*0.56}, s, 0.90, segs, true)
		}
	}
}

// --- Preset 5: 17th-Century European Nobleman's Enclosed Coach ---

func mcrgBuildNoble(cfg mcrgNormalizedOpts, rng *mcrgRNG, b *mcrgBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	rRear, rFront := cfg.rearWheelRadius, cfg.frontWheelRadius
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 0.5

	trackHalf := W * 0.5
	bodyW := W * 0.68
	rearZ := -L * 0.35
	frontZ := L * 0.36

	// 4 large iron-rimmed wooden spoked wheels.
	for _, s := range []float64{-1, 1} {
		mcrgAddSpokedWheel(b.wood, b.iron, b.trim, mcrgVec3{s * trackHalf, rRear, rearZ}, rRear, cfg.spokes, segs, s, phase, false)
		mcrgAddSpokedWheel(b.wood, b.iron, b.trim, mcrgVec3{s * (trackHalf * 0.94), rFront, frontZ}, rFront, cfg.spokes, segs, s, phase+0.35, false)
	}

	// Heavy forged iron axles & carved timber undercarriage beams.
	mcrgAddCylinder(b.iron, mcrgVec3{-trackHalf, rRear, rearZ}, mcrgVec3{trackHalf, rRear, rearZ}, 0.034, 0.034, 8, true, true)
	mcrgAddCylinder(b.iron, mcrgVec3{-trackHalf * 0.94, rFront, frontZ}, mcrgVec3{trackHalf * 0.94, rFront, frontZ}, 0.030, 0.030, 8, true, true)
	for _, s := range []float64{-1, 1} {
		px := s * bodyW * 0.38
		mcrgAddTubePolyline(b.wood, []mcrgVec3{
			{px, rRear + 0.02, rearZ - 0.16},
			{px, math.Min(rRear, rFront) * 0.78, -0.10},
			{px, rFront + 0.06, frontZ + 0.10},
		}, 0.040, 0.036, 6)
	}

	// Coach cabin dimensions.
	cabinBottomY := math.Max(rRear*0.90, 0.64)
	roofH := 0.24
	cabinTopY := math.Max(cabinBottomY+1.18, H-roofH)
	cabinH := cabinTopY - cabinBottomY
	cabinLen := L * 0.46
	cabinCenterZ := -L * 0.03

	// 4 tall baroque scrolled C-springs suspending the cabin.
	for _, s := range []float64{-1, 1} {
		sx := s * bodyW * 0.50
		mcrgAddCSpring(b.iron, b.trim,
			mcrgVec3{sx, rRear + 0.04, rearZ},
			mcrgVec3{sx, cabinBottomY + cabinH*0.58, cabinCenterZ - cabinLen*0.52},
			-1, 0.028, segs)
		mcrgAddCSpring(b.iron, b.trim,
			mcrgVec3{sx, rFront + 0.06, frontZ},
			mcrgVec3{sx, cabinBottomY + cabinH*0.50, cabinCenterZ + cabinLen*0.52},
			1, 0.026, segs)
	}

	// Boat-bottomed enclosed coach cabin with tumblehome lower panels.
	mcrgAddBox(b.body, mcrgVec3{0, cabinBottomY + 0.08, cabinCenterZ}, bodyW*0.92, 0.16, cabinLen*0.92)
	waistH := cabinH * 0.52
	// Front & rear walls.
	mcrgAddBox(b.body, mcrgVec3{0, cabinBottomY + cabinH*0.5, cabinCenterZ - cabinLen*0.48}, bodyW, cabinH, 0.09)
	mcrgAddBox(b.body, mcrgVec3{0, cabinBottomY + cabinH*0.5, cabinCenterZ + cabinLen*0.48}, bodyW, cabinH, 0.09)

	// Side walls with recessed upper windows, brass mullions, and raised heraldic crest panels.
	for _, s := range []float64{-1, 1} {
		wx := s * (bodyW*0.5 - 0.04)
		// Lower side door & body panels.
		mcrgAddBox(b.body, mcrgVec3{wx, cabinBottomY + waistH*0.5, cabinCenterZ}, 0.09, waistH, cabinLen)
		// Upper cornice frieze above windows.
		mcrgAddBox(b.body, mcrgVec3{wx, cabinTopY - 0.09, cabinCenterZ}, 0.09, 0.18, cabinLen)
		// Corner & central window mullions.
		for _, pz := range []float64{-0.45, -0.18, 0.18, 0.45} {
			mcrgAddBox(b.body, mcrgVec3{wx, cabinBottomY + cabinH*0.5, cabinCenterZ + cabinLen*pz}, 0.09, cabinH, 0.08)
		}
		// Gilded baroque waist & cornice moldings.
		mcrgAddBox(b.trim, mcrgVec3{wx + s*0.05, cabinBottomY + waistH, cabinCenterZ}, 0.024, 0.040, cabinLen*1.02)
		mcrgAddBox(b.trim, mcrgVec3{wx + s*0.05, cabinTopY - 0.03, cabinCenterZ}, 0.030, 0.048, cabinLen*1.04)

		// Heraldic gilded crest shield on the center door panel.
		crestY := cabinBottomY + waistH*0.54
		mcrgAddSphere(b.trim, mcrgVec3{wx + s*0.055, crestY, cabinCenterZ}, 0.026, 0.14, 0.11, 8, 6)
		mcrgAddTorus(b.trim, mcrgVec3{wx + s*0.052, crestY, cabinCenterZ}, mcrgVec3{1, 0, 0}, 0.14, 0.016, 12, 6)

		// Folding velvet-lined boarding step (extends outward with cfg.hoodOpen).
		stepExt := 0.10 + cfg.hoodOpen*0.16
		mcrgAddBox(b.iron, mcrgVec3{s * (bodyW*0.5 + stepExt), cabinBottomY - 0.18, cabinCenterZ}, 0.20, 0.030, 0.34)
		mcrgAddCylinder(b.iron, mcrgVec3{s * bodyW * 0.46, cabinBottomY, cabinCenterZ}, mcrgVec3{s * (bodyW*0.5 + stepExt), cabinBottomY - 0.18, cabinCenterZ}, 0.016, 0.016, 6, false, false)
	}

	// Plush interior velvet benches facing each other.
	mcrgAddTuftedBench(b.seat, b.trim, mcrgVec3{0, cabinBottomY + 0.24, cabinCenterZ - cabinLen*0.24}, bodyW-0.20, 0.42, cabinH*0.44, 1)
	mcrgAddTuftedBench(b.seat, b.trim, mcrgVec3{0, cabinBottomY + 0.24, cabinCenterZ + cabinLen*0.24}, bodyW-0.20, 0.42, cabinH*0.44, -1)

	// Domed baroque cornice roof with gilded corner urn finials.
	roofCurve := [][2]float64{
		{cabinTopY, cabinCenterZ - cabinLen*0.54},
		{cabinTopY + roofH*0.68, cabinCenterZ - cabinLen*0.30},
		{cabinTopY + roofH*0.82, cabinCenterZ},
		{cabinTopY + roofH*0.68, cabinCenterZ + cabinLen*0.30},
		{cabinTopY, cabinCenterZ + cabinLen*0.54},
	}
	mcrgAddArchedSheet(b.body, roofCurve, bodyW*0.52, 0.07)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * bodyW * 0.48
			fz := cabinCenterZ + sz*cabinLen*0.46
			mcrgAddCylinder(b.trim, mcrgVec3{fx, cabinTopY, fz}, mcrgVec3{fx, cabinTopY + roofH*0.55, fz}, 0.032, 0.022, 8, true, true)
			mcrgAddSphere(b.trim, mcrgVec3{fx, cabinTopY + roofH*0.72, fz}, 0.042, 0.058, 0.042, 8, 6)
		}
	}

	// Front elevated coachman's box draped in velvet hammercloth valance.
	boxZ := frontZ - 0.04
	boxY := cabinBottomY + waistH*0.90
	mcrgAddBox(b.seat, mcrgVec3{0, boxY - 0.14, boxZ}, bodyW*0.78, 0.36, 0.44)
	mcrgAddBox(b.trim, mcrgVec3{0, boxY - 0.32, boxZ}, bodyW*0.80, 0.036, 0.46)
	mcrgAddBox(b.seat, mcrgVec3{0, boxY + 0.08, boxZ}, bodyW*0.74, 0.10, 0.36)
	mcrgAddBoxRotX(b.wood, mcrgVec3{0, boxY - 0.16, boxZ + 0.32}, bodyW*0.74, 0.06, 0.34, -0.32)

	// Rear footman's standing platform with iron grab handles.
	footZ := rearZ - 0.14
	footY := rRear + 0.08
	mcrgAddBox(b.wood, mcrgVec3{0, footY, footZ}, bodyW*0.76, 0.07, 0.32)
	mcrgAddBox(b.trim, mcrgVec3{0, footY + 0.04, footZ - 0.14}, bodyW*0.78, 0.04, 0.04)
	for _, s := range []float64{-1, 1} {
		mcrgAddCylinder(b.iron,
			mcrgVec3{s * bodyW * 0.30, footY + 0.04, footZ - 0.10},
			mcrgVec3{s * bodyW * 0.32, cabinBottomY + waistH*0.90, cabinCenterZ - cabinLen*0.50},
			0.016, 0.016, 6, true, true)
	}

	// Twin harness shafts.
	mcrgAddHarnessShafts(b.wood, b.iron, b.trim, frontZ, frontZ+L*0.42, rFront+0.12, bodyW*0.40)

	// 4 ornate brass coach lanterns at the upper corners.
	if cfg.lanterns {
		for _, sx := range []float64{-1, 1} {
			mcrgAddCarriageLamp(b.trim, b.light, mcrgVec3{sx * bodyW * 0.50, cabinTopY - 0.14, cabinCenterZ + cabinLen*0.46}, sx, 1.05, segs, true)
			mcrgAddCarriageLamp(b.trim, b.light, mcrgVec3{sx * bodyW * 0.50, cabinTopY - 0.14, cabinCenterZ - cabinLen*0.46}, sx, 0.95, segs, true)
		}
	}
}

// --- Math, color, RNG, and file helpers ---

type mcrgRNG struct {
	state uint64
}

func mcrgNewRNG(seed int64) *mcrgRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcrgRNG{state: s}
}

func (r *mcrgRNG) Next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrgRNG) Float64() float64 {
	return float64(r.Next()>>11) * (1.0 / (1 << 53))
}

func mcrgIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrgNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcrgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mcrgSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mcrgParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	r, errR := strconv.ParseUint(s[1:3], 16, 8)
	g, errG := strconv.ParseUint(s[3:5], 16, 8)
	b, errB := strconv.ParseUint(s[5:7], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid #RRGGBB hex color %q", s)
	}
	return [3]float64{
		mcrgSRGBToLinear(float64(r) / 255.0),
		mcrgSRGBToLinear(float64(g) / 255.0),
		mcrgSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcrgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-carriage-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
