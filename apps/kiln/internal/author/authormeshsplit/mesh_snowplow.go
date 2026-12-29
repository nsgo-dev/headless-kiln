package authormeshsplit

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

const (
	msnpDefaultPreset     = "highway"
	msnpDefaultBladeAngle = 15.0
	msnpDefaultBladeLift  = 0.0
	msnpDefaultSegments   = 18
	msnpDefaultSeed       = int64(1)

	msnpMinSegments   = 8
	msnpMaxSegments   = 48
	msnpMinBladeAngle = -45.0
	msnpMaxBladeAngle = 45.0
	msnpMinBladeLift  = 0.0
	msnpMaxBladeLift  = 1.2
	msnpEps           = 1e-12
)

// MeshSnowplowOptions configures BuildMeshSnowplow and WriteMeshSnowplowGLB.
type MeshSnowplowOptions struct {
	Preset     string
	Length     float64
	Width      float64
	Height     float64
	BladeWidth float64
	BladeAngle float64
	BladeLift  float64
	Segments   int
	Seed       int64
	PaintColor string
	BladeColor string
	SteelColor string
	TireColor  string
	GlassColor string
	LightColor string
}

// DefaultMeshSnowplowOptions returns the default procedural winter snowplow generator options.
// Zero values for Length, Width, Height, and BladeWidth resolve to the selected preset's defaults.
func DefaultMeshSnowplowOptions() MeshSnowplowOptions {
	return MeshSnowplowOptions{
		Preset:     msnpDefaultPreset,
		BladeAngle: msnpDefaultBladeAngle,
		BladeLift:  msnpDefaultBladeLift,
		Segments:   msnpDefaultSegments,
		Seed:       msnpDefaultSeed,
	}
}

// MeshSnowplowReport summarizes a BuildMeshSnowplow or WriteMeshSnowplowGLB run.
type MeshSnowplowReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	Height     float64    `json:"height"`
	BladeWidth float64    `json:"bladeWidth"`
	BladeAngle float64    `json:"bladeAngle"`
	BladeLift  float64    `json:"bladeLift"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type msnpPresetSpec struct {
	length         float64
	width          float64
	height         float64
	bladeWidth     float64
	paintHex       string
	bladeHex       string
	steelHex       string
	tireHex        string
	glassHex       string
	lightHex       string
	paintRoughness float32
	paintMetallic  float32
	bladeRoughness float32
	bladeMetallic  float32
	lightStrength  float32
}

func msnpSpecForPreset(preset string) msnpPresetSpec {
	switch preset {
	case "highway":
		return msnpPresetSpec{
			length:         8.2,
			width:          2.6,
			height:         3.3,
			bladeWidth:     3.4,
			paintHex:       "#ea580c",
			bladeHex:       "#f59e0b",
			steelHex:       "#475569",
			tireHex:        "#1d2024",
			glassHex:       "#172636",
			lightHex:       "#ff9914",
			paintRoughness: 0.34,
			paintMetallic:  0.18,
			bladeRoughness: 0.36,
			bladeMetallic:  0.68,
			lightStrength:  2.6,
		}
	case "snowcat":
		return msnpPresetSpec{
			length:         6.4,
			width:          3.6,
			height:         2.85,
			bladeWidth:     4.2,
			paintHex:       "#dc2626",
			bladeHex:       "#cbd5e1",
			steelHex:       "#3f4852",
			tireHex:        "#1b1e22",
			glassHex:       "#142332",
			lightHex:       "#ffaa1d",
			paintRoughness: 0.30,
			paintMetallic:  0.20,
			bladeRoughness: 0.32,
			bladeMetallic:  0.76,
			lightStrength:  2.6,
		}
	case "blower":
		return msnpPresetSpec{
			length:         7.8,
			width:          2.65,
			height:         3.55,
			bladeWidth:     3.1,
			paintHex:       "#eab308",
			bladeHex:       "#ea580c",
			steelHex:       "#444d57",
			tireHex:        "#1c1f23",
			glassHex:       "#162534",
			lightHex:       "#ff9810",
			paintRoughness: 0.35,
			paintMetallic:  0.18,
			bladeRoughness: 0.38,
			bladeMetallic:  0.64,
			lightStrength:  2.7,
		}
	case "pickup":
		return msnpPresetSpec{
			length:         6.0,
			width:          2.2,
			height:         2.25,
			bladeWidth:     2.45,
			paintHex:       "#1d4ed8",
			bladeHex:       "#facc15",
			steelHex:       "#3f4750",
			tireHex:        "#1e2126",
			glassHex:       "#152432",
			lightHex:       "#ffaa18",
			paintRoughness: 0.28,
			paintMetallic:  0.24,
			bladeRoughness: 0.34,
			bladeMetallic:  0.62,
			lightStrength:  2.5,
		}
	case "arctic":
		return msnpPresetSpec{
			length:         8.6,
			width:          3.1,
			height:         3.35,
			bladeWidth:     3.2,
			paintHex:       "#d9381e",
			bladeHex:       "#f97316",
			steelHex:       "#47525e",
			tireHex:        "#1a1d21",
			glassHex:       "#142535",
			lightHex:       "#ffaa22",
			paintRoughness: 0.38,
			paintMetallic:  0.16,
			bladeRoughness: 0.36,
			bladeMetallic:  0.70,
			lightStrength:  2.6,
		}
	default:
		return msnpSpecForPreset(msnpDefaultPreset)
	}
}

type msnpNormalizedOpts struct {
	preset     string
	length     float64
	width      float64
	height     float64
	bladeWidth float64
	bladeAngle float64
	bladeRad   float64
	bladeLift  float64
	segments   int
	seed       int64
	paintColor [3]float64
	bladeColor [3]float64
	steelColor [3]float64
	tireColor  [3]float64
	glassColor [3]float64
	lightColor [3]float64
	spec       msnpPresetSpec
}

func msnpNormalizeOptions(opts MeshSnowplowOptions) (msnpNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msnpDefaultPreset
	}
	switch preset {
	case "highway", "snowcat", "blower", "pickup", "arctic":
	default:
		return msnpNormalizedOpts{}, fmt.Errorf("gen mesh snowplow: unsupported preset %q (want highway, snowcat, blower, pickup, or arctic)", opts.Preset)
	}

	spec := msnpSpecForPreset(preset)

	length := opts.Length
	if !msnpIsFinite(length) || length < 0 {
		return msnpNormalizedOpts{}, fmt.Errorf("gen mesh snowplow: length must be finite and >= 0, got %v", opts.Length)
	}
	if length == 0 {
		length = spec.length
	}

	width := opts.Width
	if !msnpIsFinite(width) || width < 0 {
		return msnpNormalizedOpts{}, fmt.Errorf("gen mesh snowplow: width must be finite and >= 0, got %v", opts.Width)
	}
	if width == 0 {
		width = spec.width
	}

	height := opts.Height
	if !msnpIsFinite(height) || height < 0 {
		return msnpNormalizedOpts{}, fmt.Errorf("gen mesh snowplow: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = spec.height
	}

	bladeWidth := opts.BladeWidth
	if !msnpIsFinite(bladeWidth) || bladeWidth < 0 {
		return msnpNormalizedOpts{}, fmt.Errorf("gen mesh snowplow: blade-width must be finite and >= 0, got %v", opts.BladeWidth)
	}
	if bladeWidth == 0 {
		bladeWidth = spec.bladeWidth * (width / spec.width)
	}

	if !msnpIsFinite(opts.BladeAngle) || opts.BladeAngle < msnpMinBladeAngle || opts.BladeAngle > msnpMaxBladeAngle {
		return msnpNormalizedOpts{}, fmt.Errorf("gen mesh snowplow: blade-angle must be in [%v, %v], got %v", msnpMinBladeAngle, msnpMaxBladeAngle, opts.BladeAngle)
	}
	if !msnpIsFinite(opts.BladeLift) || opts.BladeLift < msnpMinBladeLift || opts.BladeLift > msnpMaxBladeLift {
		return msnpNormalizedOpts{}, fmt.Errorf("gen mesh snowplow: blade-lift must be in [%v, %v], got %v", msnpMinBladeLift, msnpMaxBladeLift, opts.BladeLift)
	}

	segs := opts.Segments
	if segs == 0 {
		segs = msnpDefaultSegments
	}
	if segs < msnpMinSegments || segs > msnpMaxSegments {
		return msnpNormalizedOpts{}, fmt.Errorf("gen mesh snowplow: segments must be in [%d, %d], got %d", msnpMinSegments, msnpMaxSegments, segs)
	}

	parseColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		col, err := msnpParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return col, nil
	}

	paintCol, err := parseColor(opts.PaintColor, spec.paintHex, "paint-color")
	if err != nil {
		return msnpNormalizedOpts{}, err
	}
	bladeCol, err := parseColor(opts.BladeColor, spec.bladeHex, "blade-color")
	if err != nil {
		return msnpNormalizedOpts{}, err
	}
	steelCol, err := parseColor(opts.SteelColor, spec.steelHex, "steel-color")
	if err != nil {
		return msnpNormalizedOpts{}, err
	}
	tireCol, err := parseColor(opts.TireColor, spec.tireHex, "tire-color")
	if err != nil {
		return msnpNormalizedOpts{}, err
	}
	glassCol, err := parseColor(opts.GlassColor, spec.glassHex, "glass-color")
	if err != nil {
		return msnpNormalizedOpts{}, err
	}
	lightCol, err := parseColor(opts.LightColor, spec.lightHex, "light-color")
	if err != nil {
		return msnpNormalizedOpts{}, err
	}

	return msnpNormalizedOpts{
		preset:     preset,
		length:     length,
		width:      width,
		height:     height,
		bladeWidth: bladeWidth,
		bladeAngle: opts.BladeAngle,
		bladeRad:   opts.BladeAngle * math.Pi / 180.0,
		bladeLift:  opts.BladeLift,
		segments:   segs,
		seed:       opts.Seed,
		paintColor: paintCol,
		bladeColor: bladeCol,
		steelColor: steelCol,
		tireColor:  tireCol,
		glassColor: glassCol,
		lightColor: lightCol,
		spec:       spec,
	}, nil
}

type msnpGroups struct {
	paint *msnpSubmesh
	blade *msnpSubmesh
	steel *msnpSubmesh
	tire  *msnpSubmesh
	glass *msnpSubmesh
	light *msnpSubmesh
}

// BuildMeshSnowplow constructs a deterministic procedural winter snowplow vehicle scene graph.
func BuildMeshSnowplow(opts MeshSnowplowOptions) (*scenemodel.Built, MeshSnowplowReport, error) {
	cfg, err := msnpNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSnowplowReport{}, err
	}

	g := msnpGroups{
		paint: &msnpSubmesh{},
		blade: &msnpSubmesh{},
		steel: &msnpSubmesh{},
		tire:  &msnpSubmesh{},
		glass: &msnpSubmesh{},
		light: &msnpSubmesh{},
	}
	rng := msnpNewRNG(cfg.seed)

	sx := cfg.width / cfg.spec.width
	sy := cfg.height / cfg.spec.height
	sz := cfg.length / cfg.spec.length
	localBladeW := cfg.bladeWidth / sx
	localBladeLift := cfg.bladeLift / sy

	switch cfg.preset {
	case "highway":
		msnpBuildHighway(cfg, rng, localBladeW, localBladeLift, &g)
	case "snowcat":
		msnpBuildSnowcat(cfg, rng, localBladeW, localBladeLift, &g)
	case "blower":
		msnpBuildBlower(cfg, rng, localBladeW, localBladeLift, &g)
	case "pickup":
		msnpBuildPickup(cfg, rng, localBladeW, localBladeLift, &g)
	case "arctic":
		msnpBuildArctic(cfg, rng, localBladeW, localBladeLift, &g)
	}

	all := []*msnpSubmesh{g.paint, g.blade, g.steel, g.tire, g.glass, g.light}

	// Apply requested non-uniform scale with inverse-transpose normal correction.
	if math.Abs(sx-1) > 1e-9 || math.Abs(sy-1) > 1e-9 || math.Abs(sz-1) > 1e-9 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for _, m := range all {
			for i := range m.positions {
				m.positions[i].X = float32(float64(m.positions[i].X) * sx)
				m.positions[i].Y = float32(float64(m.positions[i].Y) * sy)
				m.positions[i].Z = float32(float64(m.positions[i].Z) * sz)
				nx := float64(m.normals[i].X) * invX
				ny := float64(m.normals[i].Y) * invY
				nz := float64(m.normals[i].Z) * invZ
				nx, ny, nz = msnpNormalize3(nx, ny, nz)
				m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}

	// Ground the assembled vehicle cleanly at Y = 0.
	minY := math.Inf(1)
	for _, m := range all {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, MeshSnowplowReport{}, fmt.Errorf("gen mesh snowplow: preset %q produced no geometry", cfg.preset)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, m := range all {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	type msnpSlot struct {
		name string
		mesh *msnpSubmesh
		mat  scenemodel.Material
	}
	slots := []msnpSlot{
		{
			name: "snowplow_paint",
			mesh: g.paint,
			mat: scenemodel.Material{
				Name:      "snowplow_paint",
				BaseColor: math3d.Vec4{X: float32(cfg.paintColor[0]), Y: float32(cfg.paintColor[1]), Z: float32(cfg.paintColor[2]), W: 1},
				Roughness: cfg.spec.paintRoughness,
				Metallic:  cfg.spec.paintMetallic,
			},
		},
		{
			name: "snowplow_blade",
			mesh: g.blade,
			mat: scenemodel.Material{
				Name:      "snowplow_blade",
				BaseColor: math3d.Vec4{X: float32(cfg.bladeColor[0]), Y: float32(cfg.bladeColor[1]), Z: float32(cfg.bladeColor[2]), W: 1},
				Roughness: cfg.spec.bladeRoughness,
				Metallic:  cfg.spec.bladeMetallic,
			},
		},
		{
			name: "snowplow_steel",
			mesh: g.steel,
			mat: scenemodel.Material{
				Name:      "snowplow_steel",
				BaseColor: math3d.Vec4{X: float32(cfg.steelColor[0]), Y: float32(cfg.steelColor[1]), Z: float32(cfg.steelColor[2]), W: 1},
				Roughness: 0.38,
				Metallic:  0.82,
			},
		},
		{
			name: "snowplow_tire",
			mesh: g.tire,
			mat: scenemodel.Material{
				Name:      "snowplow_tire",
				BaseColor: math3d.Vec4{X: float32(cfg.tireColor[0]), Y: float32(cfg.tireColor[1]), Z: float32(cfg.tireColor[2]), W: 1},
				Roughness: 0.86,
				Metallic:  0.05,
			},
		},
		{
			name: "snowplow_glass",
			mesh: g.glass,
			mat: scenemodel.Material{
				Name:      "snowplow_glass",
				BaseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 1},
				Roughness: 0.08,
				Metallic:  0.16,
			},
		},
		{
			name: "snowplow_light",
			mesh: g.light,
			mat: scenemodel.Material{
				Name:      "snowplow_light",
				BaseColor: math3d.Vec4{X: float32(cfg.lightColor[0]), Y: float32(cfg.lightColor[1]), Z: float32(cfg.lightColor[2]), W: 1},
				Roughness: 0.16,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * cfg.spec.lightStrength,
					Y: float32(cfg.lightColor[1]) * cfg.spec.lightStrength,
					Z: float32(cfg.lightColor[2]) * cfg.spec.lightStrength,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, s := range slots {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("snowplow")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSnowplowReport{}, fmt.Errorf("gen mesh snowplow: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"snowplow": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "snowplow",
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

	rep := MeshSnowplowReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Width:      cfg.width,
		Height:     cfg.height,
		BladeWidth: cfg.bladeWidth,
		BladeAngle: cfg.bladeAngle,
		BladeLift:  cfg.bladeLift,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  msnpCleanVec3(bMin),
		BoundsMax:  msnpCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSnowplowGLB generates a procedural snowplow GLB and writes it atomically to outPath.
func WriteMeshSnowplowGLB(outPath string, opts MeshSnowplowOptions) (MeshSnowplowReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSnowplowReport{}, errors.New("gen mesh snowplow: output path is required")
	}

	built, rep, err := BuildMeshSnowplow(opts)
	if err != nil {
		return MeshSnowplowReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSnowplowReport{}, fmt.Errorf("gen mesh snowplow: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSnowplowReport{}, fmt.Errorf("gen mesh snowplow: mkdir: %w", err)
	}
	if err := msnpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSnowplowReport{}, fmt.Errorf("gen mesh snowplow: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset builders ---

// msnpBuildHighway constructs a heavy 6x4 municipal dump-truck snowplow with
// curved front blade on hydraulic push frame, right-side wing-plow, rear V-hopper
// salt/sand spreader with spinning disc, raised plow headlights, and amber strobe bar.
func msnpBuildHighway(cfg msnpNormalizedOpts, rng *msnpRNG, bladeW, bladeLift float64, g *msnpGroups) {
	segs := cfg.segments
	lugPhase := rng.FloatRange(0, math.Pi*2)

	// 1. Heavy steel ladder chassis frame rails & crossmembers.
	g.steel.AddBox(-0.46, 0.82, -0.35, 0.14, 0.26, 6.40)
	g.steel.AddBox(0.46, 0.82, -0.35, 0.14, 0.26, 6.40)
	for _, cz := range []float64{-3.30, -1.80, -0.20, 1.35, 2.75} {
		g.steel.AddBox(0, 0.82, cz, 1.04, 0.20, 0.14)
	}
	// Heavy front steel bumper & tow hooks.
	g.steel.AddBox(0, 0.84, 2.92, 2.38, 0.34, 0.22)
	g.steel.AddBox(-0.55, 0.72, 3.04, 0.08, 0.12, 0.14)
	g.steel.AddBox(0.55, 0.72, 3.04, 0.08, 0.12, 0.14)

	// 2. Axles & 6x4 wheel assemblies (2 front steer + 4 tandem rear dual wheels).
	wheelR := 0.54
	frontZ := 1.75
	rearZ1 := -1.35
	rearZ2 := -2.55
	g.steel.AddCylinderX(0, wheelR, frontZ, 0.09, 2.10, segs)
	g.steel.AddCylinderX(0, wheelR, rearZ1, 0.10, 2.18, segs)
	g.steel.AddCylinderX(0, wheelR, rearZ2, 0.10, 2.18, segs)
	// Front steer wheels.
	msnpAddWheel(g.tire, g.steel, -1.04, wheelR, frontZ, wheelR, 0.34, segs, lugPhase)
	msnpAddWheel(g.tire, g.steel, 1.04, wheelR, frontZ, wheelR, 0.34, segs, lugPhase+0.4)
	// Tandem rear dual tires (inner + outer per side).
	for _, rz := range []float64{rearZ1, rearZ2} {
		for _, sx := range []float64{-1.0, 1.0} {
			msnpAddWheel(g.tire, g.steel, sx*0.84, wheelR, rz, wheelR, 0.26, segs, lugPhase)
			msnpAddWheel(g.tire, g.steel, sx*1.12, wheelR, rz, wheelR, 0.26, segs, lugPhase+0.25)
		}
	}
	// Side fuel tanks, battery box, and cab entry steps.
	g.steel.AddCylinderZ(-0.98, 0.74, 0.35, 0.24, 1.10, segs)
	g.steel.AddBox(0.98, 0.74, 0.35, 0.40, 0.38, 0.96)
	g.steel.AddBox(-1.14, 0.56, 0.92, 0.22, 0.06, 0.52)
	g.steel.AddBox(1.14, 0.56, 0.92, 0.22, 0.06, 0.52)

	// 3. Safety-orange forward cab, sloped hood, grille, fenders, windows, mirrors, exhaust.
	// Lower cab tub & upper greenhouse.
	g.paint.AddBox(0, 1.54, 0.58, 2.26, 1.18, 1.62)
	g.paint.addTrapezoid(0, 2.50, 0.54, 2.22, 2.02, 1.58, 1.38, 0.76)
	// Roof visor over windshield.
	g.paint.AddRotatedBox(0, 2.86, 1.36, 2.08, 0.07, 0.28, 0.18, 0, 0)
	// Sloped engine hood & front wheel fenders.
	g.paint.addTrapezoid(0, 1.58, 2.04, 1.66, 1.48, 1.42, 1.24, 0.88)
	g.paint.AddBox(-0.98, 1.38, 1.88, 0.54, 0.34, 1.28)
	g.paint.AddBox(0.98, 1.38, 1.88, 0.54, 0.34, 1.28)
	// Front radiator grille frame & horizontal slats.
	g.steel.AddBox(0, 1.54, 2.75, 1.28, 0.74, 0.08)
	for i := -2; i <= 2; i++ {
		g.steel.AddBox(0, 1.54+float64(i)*0.12, 2.80, 1.16, 0.04, 0.04)
	}
	// Cab windshield, side windows, and rear window.
	g.glass.AddRotatedBox(0, 2.46, 1.33, 1.92, 0.62, 0.06, -0.14, 0, 0)
	g.glass.AddBox(-1.12, 2.46, 0.62, 0.06, 0.56, 1.06)
	g.glass.AddBox(1.12, 2.46, 0.62, 0.06, 0.56, 1.06)
	g.glass.AddBox(0, 2.46, -0.23, 1.66, 0.48, 0.06)
	// Side wing mirrors on steel brackets.
	for _, sx := range []float64{-1.0, 1.0} {
		g.steel.AddCylinderBetween(msnpV3(sx*1.12, 2.52, 1.16), msnpV3(sx*1.36, 2.52, 1.18), 0.025, 0.025, 8)
		g.steel.AddCylinderBetween(msnpV3(sx*1.12, 2.12, 1.16), msnpV3(sx*1.36, 2.12, 1.18), 0.025, 0.025, 8)
		g.steel.AddBox(sx*1.38, 2.34, 1.18, 0.07, 0.44, 0.18)
	}
	// Vertical exhaust stack behind left side of cab.
	g.steel.AddCylinderY(-1.04, 1.98, -0.34, 0.085, 0.085, 1.98, segs)
	g.steel.AddRotatedBox(-1.04, 3.02, -0.40, 0.14, 0.14, 0.24, -0.42, 0, 0)

	// Raised plow headlights on front fender stanchions (high enough to clear the plow blade).
	for _, sx := range []float64{-0.96, 0.96} {
		g.steel.AddBox(sx, 1.78, 2.44, 0.08, 0.52, 0.08)
		msnpAddHeadlight(g.steel, g.light, sx, 2.08, 2.50, 0.13, 0.14, segs)
	}
	// Glowing amber roof strobe bar & twin rear hopper warning beacons.
	msnpAddStrobeBar(g.steel, g.light, 0, 3.04, 0.66, 1.56, 0.16, 0.24, segs)
	msnpAddBeacon(g.steel, g.light, -0.96, 2.66, -3.38, 0.09, 0.18, segs)
	msnpAddBeacon(g.steel, g.light, 0.96, 2.66, -3.38, 0.09, 0.18, segs)

	// 4. Rear dump-bed V-hopper salt/sand spreader with top grate, rear chute & spinning disc.
	// Flat bed subframe.
	g.steel.AddBox(0, 1.04, -1.86, 2.34, 0.16, 3.36)
	// V-hopper side walls (sloped inward at bottom).
	g.paint.addTrapezoid(0, 1.82, -1.86, 1.18, 2.30, 3.16, 3.32, 1.38)
	// Side vertical stiffener ribs on hopper walls.
	for _, rz := range []float64{-3.15, -2.30, -1.45, -0.60} {
		g.paint.AddRotatedBox(-0.92, 1.80, rz, 0.10, 1.36, 0.10, 0, 0, 0.36)
		g.paint.AddRotatedBox(0.92, 1.80, rz, 0.10, 1.36, 0.10, 0, 0, -0.36)
	}
	// Top safety screen grate bars over the salt hopper.
	for _, gx := range []float64{-0.82, -0.41, 0, 0.41, 0.82} {
		g.steel.AddBox(gx, 2.53, -1.86, 0.045, 0.045, 3.24)
	}
	for _, gz := range []float64{-3.20, -2.53, -1.86, -1.19, -0.52} {
		g.steel.AddBox(0, 2.53, gz, 2.24, 0.045, 0.045)
	}
	// Rear discharge chute & spinning salt spreader disc.
	g.steel.AddBox(0, 1.12, -3.62, 0.62, 0.78, 0.34)
	g.steel.AddCylinderY(0, 0.56, -3.72, 0.34, 0.34, 0.06, segs)
	// Radial spreader vanes on the spinning disc (rotated deterministically by seed).
	vaneBase := rng.FloatRange(0, math.Pi/3)
	for i := 0; i < 6; i++ {
		ang := vaneBase + float64(i)*math.Pi/3
		vx := math.Cos(ang) * 0.16
		vz := -3.72 + math.Sin(ang)*0.16
		g.steel.AddRotatedBox(vx, 0.61, vz, 0.28, 0.04, 0.03, 0, -ang, 0)
	}
	// Rear mudflaps & taillights.
	for _, sx := range []float64{-0.98, 0.98} {
		g.tire.AddBox(sx, 0.58, -3.38, 0.52, 0.58, 0.04)
		g.light.AddBox(sx, 1.06, -3.56, 0.24, 0.11, 0.05)
	}

	// 5. Heavy hydraulic front push frame & massive curved angled front snowplow blade.
	liftY := bladeLift
	bladeCY := 0.72 + liftY
	bladeCZ := 3.74
	// Front hitch mast mounted to chassis.
	g.steel.AddBox(0, 1.24, 3.04, 1.08, 0.92, 0.16)
	g.steel.AddBox(0, 1.72, 3.08, 0.58, 0.14, 0.34)
	// Lower A-frame push arms from bumper to blade pivot.
	g.steel.AddCylinderBetween(msnpV3(-0.54, 0.68, 2.94), msnpV3(0, 0.52+liftY, 3.58), 0.07, 0.07, 10)
	g.steel.AddCylinderBetween(msnpV3(0.54, 0.68, 2.94), msnpV3(0, 0.52+liftY, 3.58), 0.07, 0.07, 10)
	// Twin angling hydraulic cylinders & overhead lift cylinder.
	yaw := cfg.bladeRad
	leftBack := msnpV3(-0.78*math.Cos(yaw), 0.62+liftY, bladeCZ-0.22+0.78*math.Sin(yaw))
	rightBack := msnpV3(0.78*math.Cos(yaw), 0.62+liftY, bladeCZ-0.22-0.78*math.Sin(yaw))
	g.steel.AddCylinderBetween(msnpV3(-0.48, 0.74, 3.02), leftBack, 0.055, 0.045, 10)
	g.steel.AddCylinderBetween(msnpV3(0.48, 0.74, 3.02), rightBack, 0.055, 0.045, 10)
	g.steel.AddCylinderBetween(msnpV3(0, 1.72, 3.16), msnpV3(0, 0.92+liftY, 3.54), 0.06, 0.05, 10)

	// Curved front snowplow moldboard blade + cutting edge + rear ribs.
	msnpAddCurvedBlade(g.blade, g.steel, 0, bladeCY, bladeCZ, bladeW, 1.18, 0.42, 0.09, yaw, 0, segs)

	// 6. Right-side (+X) municipal wing-plow blade & telescoping hydraulic struts.
	wingYaw := 0.42
	wingCX := 1.88
	wingCY := 0.56 + liftY*0.6
	wingCZ := -0.45
	msnpAddCurvedBlade(g.blade, g.steel, wingCX, wingCY, wingCZ, 1.95, 0.78, 0.24, 0.07, wingYaw, 0, segs)
	// Wing-plow front mast & rear diagonal brace struts.
	g.steel.AddBox(1.18, 1.12, 0.25, 0.14, 1.18, 0.16)
	g.steel.AddCylinderBetween(msnpV3(1.18, 0.80, 0.25), msnpV3(1.56, wingCY, 0.08), 0.055, 0.05, 8)
	g.steel.AddCylinderBetween(msnpV3(1.14, 0.88, -1.15), msnpV3(2.26, wingCY+0.05, -0.96), 0.05, 0.045, 8)
	g.steel.AddCylinderBetween(msnpV3(1.18, 1.56, 0.25), msnpV3(1.62, wingCY+0.26, -0.10), 0.045, 0.04, 8)
}

// msnpBuildSnowcat constructs a wide-tracked Alpine ski-resort snowcat groomer
// with wide panoramic cab, front 12-way curved blade, and rear snow-tiller finisher comb.
func msnpBuildSnowcat(cfg msnpNormalizedOpts, rng *msnpRNG, bladeW, bladeLift float64, g *msnpGroups) {
	segs := cfg.segments
	tillerShift := rng.FloatRange(-0.02, 0.02)

	// 1. Two ultra-wide grouser-bar tracked pods (iconic ski-groomer stance).
	for _, sx := range []float64{-1.22, 1.22} {
		msnpAddTrackPod(g.tire, g.steel, sx, 0.44, -0.05, 3.85, 1.12, 0.84, segs, 14)
	}
	// Central low-slung steel chassis bridge & suspension cross-axles.
	g.steel.AddBox(0, 0.74, -0.05, 1.48, 0.34, 3.55)
	for _, az := range []float64{-1.45, -0.55, 0.35, 1.25} {
		g.steel.AddCylinderX(0, 0.44, az, 0.08, 2.40, segs)
	}

	// 2. Wide forward panoramic Alpine cab.
	g.paint.AddBox(0, 1.36, 0.72, 2.24, 0.82, 1.72)
	g.paint.addTrapezoid(0, 2.18, 0.66, 2.18, 1.92, 1.66, 1.36, 0.88)
	// Raked panoramic windshield & wide side windows.
	g.glass.AddRotatedBox(0, 2.16, 1.48, 1.88, 0.76, 0.06, -0.22, 0, 0)
	g.glass.AddBox(-1.08, 2.16, 0.68, 0.06, 0.68, 1.18)
	g.glass.AddBox(1.08, 2.16, 0.68, 0.06, 0.68, 1.18)
	g.glass.AddBox(0, 2.16, -0.14, 1.72, 0.56, 0.06)
	// Roof equipment rails, twin forward LED work lights, and amber beacons.
	g.steel.AddBox(-0.88, 2.66, 0.64, 0.06, 0.08, 1.24)
	g.steel.AddBox(0.88, 2.66, 0.64, 0.06, 0.08, 1.24)
	msnpAddStrobeBar(g.steel, g.light, 0, 2.74, 0.52, 1.26, 0.14, 0.22, segs)
	for _, sx := range []float64{-0.68, 0.68} {
		msnpAddHeadlight(g.steel, g.light, sx, 2.66, 1.32, 0.11, 0.12, segs)
		msnpAddHeadlight(g.steel, g.light, sx*1.25, 1.56, 1.60, 0.11, 0.10, segs)
	}

	// 3. Rear engine deck, louvered cooling cowling, twin exhausts, and rear work platform.
	g.paint.AddBox(0, 1.38, -1.04, 1.68, 0.86, 1.72)
	g.steel.AddBox(0, 1.84, -1.04, 1.42, 0.08, 1.54)
	for i := -2; i <= 2; i++ {
		g.steel.AddBox(-0.86, 1.40, -1.04+float64(i)*0.26, 0.05, 0.44, 0.12)
		g.steel.AddBox(0.86, 1.40, -1.04+float64(i)*0.26, 0.05, 0.44, 0.12)
	}
	// Twin vertical exhaust stacks behind cab.
	g.steel.AddCylinderY(-0.74, 1.98, -0.34, 0.065, 0.065, 1.25, segs)
	g.steel.AddCylinderY(0.74, 1.98, -0.34, 0.065, 0.065, 1.25, segs)

	// 4. Front 12-way curved snow-grooming blade with articulated outer wing ears.
	liftY := bladeLift
	yaw := cfg.bladeRad
	bladeCZ := 2.48
	bladeCY := 0.56 + liftY
	mainW := bladeW * 0.68
	wingW := bladeW * 0.20

	// Central curved moldboard.
	msnpAddCurvedBlade(g.blade, g.steel, 0, bladeCY, bladeCZ, mainW, 0.96, 0.32, 0.08, yaw, 0, segs)
	// Articulated left & right curved wing ears canted inward to scoop snow.
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	halfMain := mainW * 0.5
	for _, side := range []float64{-1.0, 1.0} {
		earYaw := yaw - side*0.32
		cx := side*(halfMain+wingW*0.44)*cosY + 0.08*sinY
		cz := bladeCZ - side*(halfMain+wingW*0.44)*sinY + 0.12*cosY
		msnpAddCurvedBlade(g.blade, g.steel, cx, bladeCY, cz, wingW, 0.92, 0.26, 0.07, earYaw, 0, segs)
	}
	// Heavy central push beam & twin hydraulic lift/tilt rams.
	g.steel.AddCylinderBetween(msnpV3(0, 0.68, 1.65), msnpV3(0, 0.48+liftY, 2.34), 0.11, 0.10, 10)
	g.steel.AddCylinderBetween(msnpV3(-0.46, 0.98, 1.60), msnpV3(-0.36, 0.78+liftY, 2.30), 0.055, 0.045, 10)
	g.steel.AddCylinderBetween(msnpV3(0.46, 0.98, 1.60), msnpV3(0.36, 0.78+liftY, 2.30), 0.055, 0.045, 10)

	// 5. Rear snow-tiller finisher comb assembly.
	tillerW := bladeW * 0.92
	tillerZ := -2.74
	// Trailing hydraulic hitch arms.
	g.steel.AddCylinderBetween(msnpV3(-0.48, 0.84, -1.82), msnpV3(-0.56, 0.54, tillerZ+0.24), 0.065, 0.06, 10)
	g.steel.AddCylinderBetween(msnpV3(0.48, 0.84, -1.82), msnpV3(0.56, 0.54, tillerZ+0.24), 0.065, 0.06, 10)
	g.steel.AddCylinderBetween(msnpV3(0, 1.24, -1.84), msnpV3(0, 0.68, tillerZ+0.20), 0.055, 0.045, 10)
	// Tiller housing hood & rotating toothed drum.
	g.paint.AddBox(0, 0.56, tillerZ, tillerW, 0.34, 0.52)
	g.steel.AddCylinderX(0, 0.32, tillerZ, 0.22, tillerW*0.96, segs)
	// Trailing corduroy snow-finisher comb flaps.
	g.tire.AddRotatedBox(0, 0.24, tillerZ-0.46, tillerW*1.04, 0.06, 0.48, 0.18, 0, 0)
	combTeeth := 18
	for i := 0; i < combTeeth; i++ {
		tx := -tillerW*0.48 + (float64(i)+0.5)*(tillerW*0.96/float64(combTeeth)) + tillerShift
		g.tire.AddBox(tx, 0.16, tillerZ-0.64, 0.06, 0.12, 0.18)
	}
}

// msnpBuildBlower constructs an airport runway rotary snowblower truck with
// twin spinning front auger drums and a curved overhead snow-discharge chute.
func msnpBuildBlower(cfg msnpNormalizedOpts, rng *msnpRNG, bladeW, bladeLift float64, g *msnpGroups) {
	segs := cfg.segments
	lugPhase := rng.FloatRange(0, math.Pi*2)

	// 1. Heavy 4x4 airport chassis frame & deep-tread winter wheels.
	g.steel.AddBox(-0.48, 0.88, -0.35, 0.16, 0.28, 5.65)
	g.steel.AddBox(0.48, 0.88, -0.35, 0.16, 0.28, 5.65)
	for _, cz := range []float64{-2.95, -1.40, 0.20, 1.75} {
		g.steel.AddBox(0, 0.88, cz, 1.12, 0.22, 0.16)
	}
	wheelR := 0.60
	frontZ := 1.25
	rearZ := -1.85
	g.steel.AddCylinderX(0, wheelR, frontZ, 0.11, 2.22, segs)
	g.steel.AddCylinderX(0, wheelR, rearZ, 0.11, 2.22, segs)
	for _, wz := range []float64{frontZ, rearZ} {
		msnpAddWheel(g.tire, g.steel, -1.06, wheelR, wz, wheelR, 0.42, segs, lugPhase)
		msnpAddWheel(g.tire, g.steel, 1.06, wheelR, wz, wheelR, 0.42, segs, lugPhase+0.5)
	}

	// 2. Cab-over-engine boxy airport utility cab.
	g.paint.AddBox(0, 1.98, 1.12, 2.38, 1.88, 1.86)
	// Panoramic front windshield & side cab windows.
	g.glass.AddBox(0, 2.36, 2.06, 2.06, 0.86, 0.06)
	g.glass.AddBox(-1.20, 2.36, 1.18, 0.06, 0.78, 1.32)
	g.glass.AddBox(1.20, 2.36, 1.18, 0.06, 0.78, 1.32)
	// Roof warning strobe bar & elevated forward floodlights.
	msnpAddStrobeBar(g.steel, g.light, 0, 3.04, 1.18, 1.66, 0.16, 0.24, segs)
	for _, sx := range []float64{-0.96, 0.96} {
		msnpAddHeadlight(g.steel, g.light, sx, 2.98, 1.98, 0.12, 0.14, segs)
		msnpAddHeadlight(g.steel, g.light, sx*0.86, 1.48, 2.08, 0.12, 0.10, segs)
	}

	// 3. Rear auxiliary blower-drive engine enclosure, intake grilles & twin exhaust stacks.
	g.paint.AddBox(0, 1.88, -1.55, 2.26, 1.64, 3.22)
	g.steel.AddBox(0, 2.74, -1.55, 1.96, 0.10, 2.96)
	for i := -3; i <= 3; i++ {
		gz := -1.55 + float64(i)*0.38
		g.steel.AddBox(-1.14, 1.94, gz, 0.05, 0.88, 0.16)
		g.steel.AddBox(1.14, 1.94, gz, 0.05, 0.88, 0.16)
	}
	// Rear bumper & tail warning lights.
	g.steel.AddBox(0, 0.88, -3.22, 2.34, 0.28, 0.18)
	for _, sx := range []float64{-0.92, 0.92} {
		g.light.AddBox(sx, 1.18, -3.18, 0.26, 0.12, 0.05)
	}
	g.steel.AddCylinderY(-0.82, 2.98, -0.22, 0.095, 0.095, 1.12, segs)
	g.steel.AddCylinderY(0.82, 2.98, -0.22, 0.095, 0.095, 1.12, segs)

	// 4. Massive front rotary snowblower head with twin stacked spinning auger drums.
	liftY := bladeLift
	headZ := 3.12
	headH := 1.48
	headCY := 0.78 + liftY
	headDepth := 1.18

	// Heavy hydraulic push arms connecting front frame to blower housing.
	g.steel.AddCylinderBetween(msnpV3(-0.56, 0.84, 2.02), msnpV3(-0.62, 0.62+liftY, headZ-0.46), 0.08, 0.08, 10)
	g.steel.AddCylinderBetween(msnpV3(0.56, 0.84, 2.02), msnpV3(0.62, 0.62+liftY, headZ-0.46), 0.08, 0.08, 10)
	g.steel.AddCylinderBetween(msnpV3(0, 1.38, 2.04), msnpV3(0, 1.28+liftY, headZ-0.44), 0.065, 0.055, 10)

	// Shroud back wall, top hood, bottom scraper plate, and side cutter plates.
	g.blade.AddBox(0, headCY, headZ-headDepth*0.44, bladeW, headH, 0.14)
	g.blade.AddBox(0, headCY+headH*0.5-0.06, headZ, bladeW, 0.12, headDepth)
	g.steel.AddBox(0, headCY-headH*0.5+0.05, headZ+0.06, bladeW+0.06, 0.10, headDepth+0.12)
	g.blade.AddBox(-bladeW*0.5+0.06, headCY, headZ, 0.12, headH, headDepth)
	g.blade.AddBox(bladeW*0.5-0.06, headCY, headZ, 0.12, headH, headDepth)

	// Twin horizontal spinning auger drums (lower + upper) with helical paddle flights.
	augerPhase := rng.FloatRange(0, math.Pi*2)
	for drumIdx, dy := range []float64{-0.32, 0.34} {
		ay := headCY + dy
		az := headZ + 0.14
		g.steel.AddCylinderX(0, ay, az, 0.12, bladeW-0.16, segs)
		// Central bearing divider plate.
		g.steel.AddBox(0, ay, az, 0.12, 0.56, 0.56)
		// Helical auger paddles on left and right halves.
		paddles := 10
		span := (bladeW - 0.34) * 0.5
		for _, side := range []float64{-1.0, 1.0} {
			for i := 0; i < paddles; i++ {
				t := (float64(i) + 0.5) / float64(paddles)
				px := side * (0.12 + t*span)
				ang := augerPhase + float64(drumIdx)*1.1 + t*math.Pi*2.4
				py := ay + math.Sin(ang)*0.21
				pz := az + math.Cos(ang)*0.21
				g.blade.AddRotatedBox(px, py, pz, span/float64(paddles)*0.85, 0.18, 0.045, ang, side*0.32, 0)
			}
		}
	}

	// 5. Central impeller drum & tall curved overhead snow-discharge chute (aimed by bladeAngle).
	chuteYaw := cfg.bladeRad
	chuteBaseZ := headZ - 0.18
	chuteBaseY := headCY + headH*0.5
	g.steel.AddCylinderY(0, chuteBaseY+0.12, chuteBaseZ, 0.36, 0.32, 0.28, segs)
	// Vertical riser tube.
	riserH := 1.45
	g.blade.AddCylinderY(0, chuteBaseY+0.26+riserH*0.5, chuteBaseZ, 0.24, 0.22, riserH, segs)
	// Curved overhead discharge hood segments oriented by chuteYaw.
	hoodY := chuteBaseY + 0.26 + riserH
	sinY, cosY := math.Sin(chuteYaw), math.Cos(chuteYaw)
	for i := 0; i < 4; i++ {
		pitch := 0.22 + float64(i)*0.34
		dist := 0.16 + float64(i)*0.24
		cx := sinY * dist
		cz := chuteBaseZ + cosY*dist
		cy := hoodY + 0.16*math.Cos(float64(i)*0.45) - float64(i)*0.03
		g.blade.AddRotatedBox(cx, cy, cz, 0.44, 0.10, 0.34, pitch, chuteYaw, 0)
		// Side cheek walls on chute hood.
		for _, side := range []float64{-0.21, 0.21} {
			sx := cx + cosY*side
			sz := cz - sinY*side
			g.blade.AddRotatedBox(sx, cy-0.08, sz, 0.05, 0.20, 0.32, pitch, chuteYaw, 0)
		}
	}
}

// msnpBuildPickup constructs a 4x4 utility pickup truck fitted with a yellow
// hydraulic front V-plow and tailgate salt/sand spreader box.
func msnpBuildPickup(cfg msnpNormalizedOpts, rng *msnpRNG, bladeW, bladeLift float64, g *msnpGroups) {
	segs := cfg.segments
	lugPhase := rng.FloatRange(0, math.Pi*2)

	// 1. 4x4 ladder chassis, axles, and 4 winter tires.
	g.steel.AddBox(-0.42, 0.58, -0.15, 0.12, 0.18, 4.65)
	g.steel.AddBox(0.42, 0.58, -0.15, 0.12, 0.18, 4.65)
	wheelR := 0.43
	frontZ := 1.38
	rearZ := -1.42
	g.steel.AddCylinderX(0, wheelR, frontZ, 0.075, 1.88, segs)
	g.steel.AddCylinderX(0, wheelR, rearZ, 0.075, 1.88, segs)
	for _, wz := range []float64{frontZ, rearZ} {
		msnpAddWheel(g.tire, g.steel, -0.92, wheelR, wz, wheelR, 0.28, segs, lugPhase)
		msnpAddWheel(g.tire, g.steel, 0.92, wheelR, wz, wheelR, 0.28, segs, lugPhase+0.6)
	}
	// Front & rear steel bumpers.
	g.steel.AddBox(0, 0.62, 2.26, 2.04, 0.24, 0.18)
	g.steel.AddBox(0, 0.62, -2.52, 2.02, 0.22, 0.16)

	// 2. Pickup cab, hood, open cargo bed, fenders, grille, windows, and mirrors.
	// Lower cab & hood body.
	g.paint.AddBox(0, 1.04, 0.92, 1.98, 0.68, 2.52)
	// Cab greenhouse.
	g.paint.addTrapezoid(0, 1.72, 0.34, 1.92, 1.66, 1.48, 1.18, 0.72)
	// Windshield, side windows, rear cab window.
	g.glass.AddRotatedBox(0, 1.70, 1.02, 1.66, 0.56, 0.05, -0.28, 0, 0)
	g.glass.AddBox(-0.94, 1.70, 0.38, 0.05, 0.50, 0.96)
	g.glass.AddBox(0.94, 1.70, 0.38, 0.05, 0.50, 0.96)
	g.glass.AddBox(0, 1.70, -0.38, 1.54, 0.44, 0.05)
	// Front grille & headlamps.
	g.steel.AddBox(0, 1.04, 2.20, 1.18, 0.44, 0.06)
	for _, sx := range []float64{-0.76, 0.76} {
		msnpAddHeadlight(g.steel, g.light, sx, 1.08, 2.20, 0.11, 0.08, segs)
		// Raised auxiliary plow headlights on push-frame tower.
		msnpAddHeadlight(g.steel, g.light, sx*0.85, 1.44, 2.34, 0.095, 0.10, segs)
		// Side mirrors.
		g.steel.AddBox(sx*1.38, 1.52, 0.88, 0.16, 0.18, 0.10)
	}
	// Amber roof strobe bar.
	msnpAddStrobeBar(g.steel, g.light, 0, 2.16, 0.34, 1.24, 0.13, 0.20, segs)

	// Open pickup cargo bed walls & tailgate.
	g.paint.AddBox(0, 0.76, -1.42, 1.94, 0.14, 2.12)
	g.paint.AddBox(-0.92, 1.10, -1.42, 0.12, 0.62, 2.12)
	g.paint.AddBox(0.92, 1.10, -1.42, 0.12, 0.62, 2.12)
	g.paint.AddBox(0, 1.08, -2.44, 1.94, 0.56, 0.10)
	for _, sx := range []float64{-0.88, 0.88} {
		g.light.AddBox(sx, 1.06, -2.50, 0.16, 0.24, 0.05)
	}

	// 3. Tailgate-mounted salt/sand spreader hopper box & spinning disc.
	g.blade.addTrapezoid(0, 1.32, -1.78, 0.86, 1.48, 0.86, 1.12, 0.88)
	g.steel.AddBox(0, 1.78, -1.78, 1.44, 0.05, 1.08)
	g.steel.AddBox(0, 0.86, -2.68, 0.42, 0.54, 0.28)
	g.steel.AddCylinderY(0, 0.46, -2.74, 0.24, 0.24, 0.05, segs)

	// 4. Yellow hydraulic front V-plow with center hinge post & A-frame push mount.
	liftY := bladeLift
	bladeCY := 0.52 + liftY
	bladeCZ := 2.92
	yaw := cfg.bladeRad
	vAngle := 0.38 // ~22 deg V-plow sweep

	// Push mount & hydraulic lift tower.
	g.steel.AddBox(0, 1.02, 2.34, 0.78, 0.76, 0.14)
	g.steel.AddCylinderBetween(msnpV3(-0.38, 0.56, 2.24), msnpV3(0, 0.42+liftY, 2.74), 0.055, 0.055, 10)
	g.steel.AddCylinderBetween(msnpV3(0.38, 0.56, 2.24), msnpV3(0, 0.42+liftY, 2.74), 0.055, 0.055, 10)
	g.steel.AddCylinderBetween(msnpV3(0, 1.38, 2.38), msnpV3(0, 0.72+liftY, 2.76), 0.048, 0.042, 10)
	// Center hinge post on V-plow.
	g.steel.AddCylinderY(0, bladeCY, bladeCZ+0.10, 0.06, 0.06, 0.86, segs)

	// Curved V-plow moldboard wings.
	msnpAddCurvedBlade(g.blade, g.steel, 0, bladeCY, bladeCZ, bladeW, 0.86, 0.28, 0.07, yaw, vAngle, segs)
}

// msnpBuildArctic constructs a rugged polar expedition tracked snow-crawler with
// insulated cabin module, roof cargo rack, radar mast, and front snow-clearing wedge.
func msnpBuildArctic(cfg msnpNormalizedOpts, rng *msnpRNG, bladeW, bladeLift float64, g *msnpGroups) {
	segs := cfg.segments

	// 1. Long heavy tracked crawler undercarriage with armored side skirts.
	for _, sx := range []float64{-1.12, 1.12} {
		msnpAddTrackPod(g.tire, g.steel, sx, 0.50, -0.25, 5.85, 0.82, 0.96, segs, 18)
		// Armored upper track skirt fender.
		g.steel.AddBox(sx, 1.04, -0.25, 0.90, 0.14, 5.95)
	}
	// Central armored hull belly pan.
	g.steel.AddBox(0, 0.82, -0.25, 1.56, 0.42, 5.65)

	// 2. Forward armored polar cab with steeply sloped nose & heated windshields.
	g.paint.AddBox(0, 1.56, 1.88, 2.48, 0.98, 1.68)
	g.paint.addTrapezoid(0, 2.36, 1.82, 2.42, 2.12, 1.62, 1.24, 0.72)
	// Sloped armored nose glacis.
	g.paint.AddRotatedBox(0, 1.48, 2.86, 2.26, 0.74, 0.62, 0.42, 0, 0)
	// Front steel bull-bar & expedition floodlights.
	g.steel.AddBox(0, 1.22, 3.16, 2.18, 0.12, 0.12)
	g.steel.AddBox(0, 1.58, 3.16, 1.94, 0.08, 0.08)
	for _, sx := range []float64{-0.82, 0.82} {
		g.steel.AddBox(sx, 1.40, 3.16, 0.08, 0.42, 0.08)
		msnpAddHeadlight(g.steel, g.light, sx*0.72, 1.68, 3.16, 0.12, 0.12, segs)
	}
	// Recessed heated split windshields & cab side windows.
	g.glass.AddRotatedBox(-0.48, 2.32, 2.54, 0.82, 0.54, 0.06, -0.24, 0, 0)
	g.glass.AddRotatedBox(0.48, 2.32, 2.54, 0.82, 0.54, 0.06, -0.24, 0, 0)
	g.glass.AddBox(-1.22, 2.30, 1.86, 0.06, 0.48, 0.98)
	g.glass.AddBox(1.22, 2.30, 1.86, 0.06, 0.48, 0.98)
	// Amber roof warning strobe bar.
	msnpAddStrobeBar(g.steel, g.light, 0, 2.84, 1.98, 1.44, 0.14, 0.22, segs)

	// 3. Insulated rear polar research cabin module with side windows & rear access ladder.
	g.paint.AddBox(0, 1.94, -1.16, 2.68, 1.72, 4.18)
	// Side research cabin windows (3 per side).
	for _, wz := range []float64{-2.32, -1.16, 0.0} {
		g.glass.AddBox(-1.35, 2.12, wz, 0.06, 0.48, 0.72)
		g.glass.AddBox(1.35, 2.12, wz, 0.06, 0.48, 0.72)
	}
	// Rear access door frame & steel boarding ladder.
	g.steel.AddBox(0, 1.86, -3.27, 0.88, 1.38, 0.06)
	g.glass.AddBox(0, 2.18, -3.30, 0.48, 0.36, 0.04)
	for _, sx := range []float64{-0.22, 0.22} {
		g.steel.AddBox(sx+0.78, 1.65, -3.34, 0.045, 1.92, 0.045)
	}
	for i := 0; i < 6; i++ {
		g.steel.AddBox(0.78, 0.84+float64(i)*0.32, -3.34, 0.44, 0.04, 0.04)
	}
	// Rear marker lights.
	for _, sx := range []float64{-1.08, 1.08} {
		g.light.AddBox(sx, 1.24, -3.28, 0.22, 0.12, 0.05)
	}

	// 4. Roof cargo rack with expedition crates/fuel drums (varied slightly by seed) & radar mast.
	rackY := 2.86
	g.steel.AddBox(0, rackY, -1.10, 2.28, 0.08, 3.68)
	// Side rack rails.
	for _, sx := range []float64{-1.12, 1.12} {
		g.steel.AddBox(sx, rackY+0.14, -1.10, 0.06, 0.22, 3.68)
	}
	g.steel.AddBox(0, rackY+0.14, 0.72, 2.28, 0.22, 0.06)
	g.steel.AddBox(0, rackY+0.14, -2.92, 2.28, 0.22, 0.06)
	// Expedition cargo crates & spare fuel barrels on rack.
	crateShift := rng.FloatRange(-0.12, 0.12)
	g.blade.AddBox(-0.52, rackY+0.28, -0.35+crateShift, 0.82, 0.44, 0.96)
	g.steel.AddBox(0.48, rackY+0.26, -0.45-crateShift, 0.76, 0.40, 0.88)
	g.blade.AddCylinderY(-0.56, rackY+0.34, -1.58, 0.24, 0.24, 0.58, segs)
	g.blade.AddCylinderY(0.02, rackY+0.34, -1.58, 0.24, 0.24, 0.58, segs)

	// Radar dome & communications mast at rear of roof.
	mastZ := -2.55
	g.steel.AddCylinderY(0.42, rackY+0.44, mastZ, 0.065, 0.055, 0.88, segs)
	g.steel.AddCylinderY(0.42, rackY+0.96, mastZ, 0.34, 0.30, 0.22, segs)
	// Whip communications antenna on opposite rear corner.
	g.steel.AddCylinderY(-0.82, rackY+0.68, mastZ, 0.022, 0.012, 1.32, 8)
	msnpAddBeacon(g.steel, g.light, 0.42, rackY+1.14, mastZ, 0.075, 0.14, segs)

	// 5. Heavy front snow-clearing V-wedge plow on reinforced hydraulic push arms.
	liftY := bladeLift
	bladeCY := 0.64 + liftY
	bladeCZ := 3.74
	yaw := cfg.bladeRad
	vAngle := 0.46 // pronounced polar ice/snow-breaking wedge

	g.steel.AddCylinderBetween(msnpV3(-0.66, 0.78, 2.86), msnpV3(-0.48, 0.54+liftY, 3.56), 0.08, 0.075, 10)
	g.steel.AddCylinderBetween(msnpV3(0.66, 0.78, 2.86), msnpV3(0.48, 0.54+liftY, 3.56), 0.08, 0.075, 10)
	g.steel.AddCylinderBetween(msnpV3(0, 1.24, 3.04), msnpV3(0, 0.88+liftY, 3.64), 0.065, 0.055, 10)
	// Reinforced steel nose spine on wedge apex.
	g.steel.AddBox(0, bladeCY, bladeCZ+0.18, 0.14, 1.08, 0.22)
	msnpAddCurvedBlade(g.blade, g.steel, 0, bladeCY, bladeCZ, bladeW, 1.06, 0.36, 0.09, yaw, vAngle, segs)
}

// --- Shared mechanical assembly helpers ---

// msnpAddCurvedBlade builds a C-curved steel snowplow moldboard with cutting edge
// and vertical steel reinforcement ribs on the rear face. If vAngle > 0, the blade
// sweeps backward symmetrically from the center like a V-plow.
func msnpAddCurvedBlade(blade, steel *msnpSubmesh, cx, cy, cz, width, height, curveDepth, thickness, yawRad, vAngle float64, segs int) {
	uSteps := 12
	vSteps := 8
	if segs < 12 {
		uSteps = 8
		vSteps = 6
	}

	cosY, sinY := math.Cos(yawRad), math.Sin(yawRad)
	toWorld := func(lx, ly, lz float64) msnpVec3 {
		wx := cx + lx*cosY + lz*sinY
		wy := cy + ly
		wz := cz - lx*sinY + lz*cosY
		return msnpVec3{wx, wy, wz}
	}

	// Local profile point on front/back face of C-curved moldboard.
	sample := func(u, v, faceSign float64) msnpVec3 {
		lx := (u - 0.5) * width
		ly := (v - 0.5) * height
		// Parabolic C-curve: top and bottom curl forward (+Z) to roll snow.
		t := 2.0*v - 1.0 // -1 at bottom, +1 at top
		lz := curveDepth * (t * t)
		// Optional V-plow sweep backward from center.
		if vAngle != 0 {
			lz -= math.Abs(lx) * math.Tan(vAngle)
		}
		// Offset back face along -Z.
		if faceSign < 0 {
			lz -= thickness
		}
		return toWorld(lx, ly, lz)
	}

	// Front and back curved surfaces.
	for iu := 0; iu < uSteps; iu++ {
		u0 := float64(iu) / float64(uSteps)
		u1 := float64(iu+1) / float64(uSteps)
		for iv := 0; iv < vSteps; iv++ {
			v0 := float64(iv) / float64(vSteps)
			v1 := float64(iv+1) / float64(vSteps)

			// Front face (+Z outward).
			f00 := sample(u0, v0, 1)
			f10 := sample(u1, v0, 1)
			f11 := sample(u1, v1, 1)
			f01 := sample(u0, v1, 1)
			blade.AddQuad(f00, f10, f11, f01, u0, v0, u1, v1)

			// Back face (-Z outward).
			b00 := sample(u0, v0, -1)
			b10 := sample(u1, v0, -1)
			b11 := sample(u1, v1, -1)
			b01 := sample(u0, v1, -1)
			blade.AddQuad(b00, b01, b11, b10, u0, v0, u1, v1)
		}

		// Top edge cap (+Y outward).
		ft0 := sample(u0, 1, 1)
		ft1 := sample(u1, 1, 1)
		bt0 := sample(u0, 1, -1)
		bt1 := sample(u1, 1, -1)
		blade.AddQuad(ft0, ft1, bt1, bt0, u0, 0, u1, 1)

		// Bottom steel cutting edge cap (-Y outward).
		fb0 := sample(u0, 0, 1)
		fb1 := sample(u1, 0, 1)
		bb0 := sample(u0, 0, -1)
		bb1 := sample(u1, 0, -1)
		steel.AddQuad(fb0, bb0, bb1, fb1, u0, 0, u1, 1)
	}

	// Left & right end caps.
	for iv := 0; iv < vSteps; iv++ {
		v0 := float64(iv) / float64(vSteps)
		v1 := float64(iv+1) / float64(vSteps)

		// Left end (-X outward).
		lf0 := sample(0, v0, 1)
		lf1 := sample(0, v1, 1)
		lb0 := sample(0, v0, -1)
		lb1 := sample(0, v1, -1)
		blade.AddQuad(lb0, lf0, lf1, lb1, 0, v0, 1, v1)

		// Right end (+X outward).
		rf0 := sample(1, v0, 1)
		rf1 := sample(1, v1, 1)
		rb0 := sample(1, v0, -1)
		rb1 := sample(1, v1, -1)
		blade.AddQuad(rf0, rb0, rb1, rf1, 0, v0, 1, v1)
	}

	// Vertical steel reinforcement ribs on the back of the moldboard.
	ribCount := 5
	for i := 0; i < ribCount; i++ {
		u := 0.10 + 0.80*float64(i)/float64(ribCount-1)
		lx := (u - 0.5) * width
		lz := -thickness - 0.07
		if vAngle != 0 {
			lz -= math.Abs(lx) * math.Tan(vAngle)
		}
		p := toWorld(lx, 0, lz)
		steel.AddRotatedBox(p.x, p.y, p.z, 0.06, height*0.84, 0.14, 0, yawRad, 0)
	}
}

// msnpAddWheel builds a heavy winter tire with rim hub and lug bolts along the X axis.
func msnpAddWheel(tire, steel *msnpSubmesh, cx, cy, cz, radius, width float64, segs int, lugPhase float64) {
	tire.AddCylinderX(cx, cy, cz, radius, width, segs)
	// Slightly recessed steel wheel rim & hub cap.
	steel.AddCylinderX(cx, cy, cz, radius*0.56, width+0.025, segs)
	hubSign := 1.0
	if cx < 0 {
		hubSign = -1.0
	}
	steel.AddCylinderX(cx+hubSign*(width*0.5+0.02), cy, cz, radius*0.22, 0.05, segs)
	// Lug bolt ring on outer face.
	lugR := radius * 0.36
	for i := 0; i < 6; i++ {
		ang := lugPhase + float64(i)*math.Pi/3
		ly := cy + math.Sin(ang)*lugR
		lz := cz + math.Cos(ang)*lugR
		steel.AddCylinderX(cx+hubSign*(width*0.5+0.02), ly, lz, radius*0.045, 0.035, 6)
	}
}

// msnpAddTrackPod builds a tracked snow-vehicle undercarriage pod with front/rear
// sprockets, road wheels, wrap-around track belt, and transverse grouser cleats.
func msnpAddTrackPod(tire, steel *msnpSubmesh, cx, cy, cz, length, width, height float64, segs, grousers int) {
	r := height * 0.5
	span := length - 2*r
	if span < 0.2 {
		span = 0.2
	}
	halfSpan := span * 0.5

	// Main track belt loop (flat top, flat bottom, front & rear rounded ends).
	tire.AddBox(cx, cy, cz, width, height, span)
	tire.AddCylinderX(cx, cy, cz+halfSpan, r, width, segs)
	tire.AddCylinderX(cx, cy, cz-halfSpan, r, width, segs)

	// Recessed steel bogie beam, drive sprockets, and lower road wheels.
	steel.AddBox(cx, cy, cz, width*0.72, height*0.56, span*0.92)
	steel.AddCylinderX(cx, cy, cz+halfSpan, r*0.74, width+0.03, segs)
	steel.AddCylinderX(cx, cy, cz-halfSpan, r*0.74, width+0.03, segs)
	roadWheels := 4
	for i := 0; i < roadWheels; i++ {
		t := (float64(i) + 0.5) / float64(roadWheels)
		wz := cz - halfSpan + t*span
		steel.AddCylinderX(cx, cy-r*0.28, wz, r*0.52, width+0.02, segs)
	}

	// Transverse steel grouser bars across top and bottom runs of the track.
	if grousers < 6 {
		grousers = 6
	}
	for i := 0; i < grousers; i++ {
		t := (float64(i) + 0.5) / float64(grousers)
		gz := cz - halfSpan + t*span
		steel.AddBox(cx, cy+r+0.02, gz, width*1.02, 0.04, 0.05)
		steel.AddBox(cx, cy-r-0.02, gz, width*1.02, 0.04, 0.05)
	}
}

// msnpAddStrobeBar builds a roof-mounted amber warning lightbar with steel base and emissive pods.
func msnpAddStrobeBar(steel, light *msnpSubmesh, cx, cy, cz, width, height, depth float64, segs int) {
	steel.AddBox(cx, cy-height*0.35, cz, width, height*0.30, depth)
	// Stanchion feet.
	steel.AddBox(cx-width*0.38, cy-height*0.62, cz, 0.08, height*0.35, depth*0.75)
	steel.AddBox(cx+width*0.38, cy-height*0.62, cz, 0.08, height*0.35, depth*0.75)
	// Left, center, and right glowing amber strobe lenses.
	light.AddBox(cx-width*0.32, cy+height*0.12, cz, width*0.30, height*0.68, depth*0.92)
	light.AddBox(cx+width*0.32, cy+height*0.12, cz, width*0.30, height*0.68, depth*0.92)
	steel.AddBox(cx, cy+height*0.12, cz, width*0.24, height*0.64, depth*0.86)
	light.AddCylinderY(cx, cy+height*0.22, cz, depth*0.28, depth*0.26, height*0.52, segs)
}

// msnpAddBeacon builds a single cylindrical rotating warning beacon.
func msnpAddBeacon(steel, light *msnpSubmesh, cx, cy, cz, radius, height float64, segs int) {
	steel.AddCylinderY(cx, cy-height*0.35, cz, radius*1.12, radius*1.04, height*0.30, segs)
	light.AddCylinderY(cx, cy+height*0.15, cz, radius, radius*0.86, height*0.70, segs)
}

// msnpAddHeadlight builds a forward-facing (+Z) work headlight with steel housing and glowing lens.
func msnpAddHeadlight(steel, light *msnpSubmesh, cx, cy, cz, radius, depth float64, segs int) {
	steel.AddCylinderZ(cx, cy, cz-depth*0.15, radius*1.08, depth, segs)
	light.AddCylinderZ(cx, cy, cz+depth*0.38, radius*0.92, depth*0.16, segs)
}

// --- Geometry builder primitives ---

type msnpVec3 struct {
	x, y, z float64
}

func msnpV3(x, y, z float64) msnpVec3 {
	return msnpVec3{x, y, z}
}

type msnpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msnpSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msnpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msnpSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuad adds a flat-shaded quad (a, b, c, d) in CCW outward winding order.
func (m *msnpSubmesh) AddQuad(a, b, c, d msnpVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := msnpTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u0, v1)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u1, v0)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// addBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func (m *msnpSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	m.AddRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

// addRotatedBox adds a box centered at (cx, cy, cz) with Euler XYZ rotation (rx, ry, rz).
func (m *msnpSubmesh) AddRotatedBox(cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corners := [8]msnpVec3{
		{-hx, -hy, -hz}, // 0: L B Back
		{hx, -hy, -hz},  // 1: R B Back
		{hx, hy, -hz},   // 2: R T Back
		{-hx, hy, -hz},  // 3: L T Back
		{-hx, -hy, hz},  // 4: L B Front
		{hx, -hy, hz},   // 5: R B Front
		{hx, hy, hz},    // 6: R T Front
		{-hx, hy, hz},   // 7: L T Front
	}
	for i := range corners {
		p := msnpRotateEuler(corners[i], rx, ry, rz)
		corners[i] = msnpVec3{p.x + cx, p.y + cy, p.z + cz}
	}
	// Outward CCW faces.
	m.AddQuad(corners[4], corners[5], corners[6], corners[7], 0, 0, 1, 1) // +Z front
	m.AddQuad(corners[1], corners[0], corners[3], corners[2], 0, 0, 1, 1) // -Z back
	m.AddQuad(corners[5], corners[1], corners[2], corners[6], 0, 0, 1, 1) // +X right
	m.AddQuad(corners[0], corners[4], corners[7], corners[3], 0, 0, 1, 1) // -X left
	m.AddQuad(corners[7], corners[6], corners[2], corners[3], 0, 0, 1, 1) // +Y top
	m.AddQuad(corners[0], corners[1], corners[5], corners[4], 0, 0, 1, 1) // -Y bottom
}

// addTrapezoid adds a frustum/trapezoidal prism centered at (cx, cy, cz) with height h.
func (m *msnpSubmesh) addTrapezoid(cx, cy, cz, botW, topW, botL, topL, h float64) {
	hbw, htw := botW*0.5, topW*0.5
	hbl, htl := botL*0.5, topL*0.5
	y0, y1 := cy-h*0.5, cy+h*0.5

	c := [8]msnpVec3{
		{cx - hbw, y0, cz - hbl}, // 0
		{cx + hbw, y0, cz - hbl}, // 1
		{cx + htw, y1, cz - htl}, // 2
		{cx - htw, y1, cz - htl}, // 3
		{cx - hbw, y0, cz + hbl}, // 4
		{cx + hbw, y0, cz + hbl}, // 5
		{cx + htw, y1, cz + htl}, // 6
		{cx - htw, y1, cz + htl}, // 7
	}
	m.AddQuad(c[4], c[5], c[6], c[7], 0, 0, 1, 1)
	m.AddQuad(c[1], c[0], c[3], c[2], 0, 0, 1, 1)
	m.AddQuad(c[5], c[1], c[2], c[6], 0, 0, 1, 1)
	m.AddQuad(c[0], c[4], c[7], c[3], 0, 0, 1, 1)
	m.AddQuad(c[7], c[6], c[2], c[3], 0, 0, 1, 1)
	m.AddQuad(c[0], c[1], c[5], c[4], 0, 0, 1, 1)
}

// addCylinderY adds a capped vertical cylinder/frustum centered at (cx, cy, cz).
func (m *msnpSubmesh) AddCylinderY(cx, cy, cz, rBot, rTop, h float64, segs int) {
	p0 := msnpVec3{cx, cy - h*0.5, cz}
	p1 := msnpVec3{cx, cy + h*0.5, cz}
	m.AddCylinderBetween(p0, p1, rBot, rTop, segs)
}

// addCylinderX adds a capped horizontal cylinder along the X axis centered at (cx, cy, cz).
func (m *msnpSubmesh) AddCylinderX(cx, cy, cz, r, width float64, segs int) {
	p0 := msnpVec3{cx - width*0.5, cy, cz}
	p1 := msnpVec3{cx + width*0.5, cy, cz}
	m.AddCylinderBetween(p0, p1, r, r, segs)
}

// addCylinderZ adds a capped horizontal cylinder along the Z axis centered at (cx, cy, cz).
func (m *msnpSubmesh) AddCylinderZ(cx, cy, cz, r, length float64, segs int) {
	p0 := msnpVec3{cx, cy, cz - length*0.5}
	p1 := msnpVec3{cx, cy, cz + length*0.5}
	m.AddCylinderBetween(p0, p1, r, r, segs)
}

// addCylinderBetween adds a capped cylinder/frustum connecting p0 to p1 with radii r0, r1.
func (m *msnpSubmesh) AddCylinderBetween(p0, p1 msnpVec3, r0, r1 float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	ax, ay, az := p1.x-p0.x, p1.y-p0.y, p1.z-p0.z
	axisLen := math.Sqrt(ax*ax + ay*ay + az*az)
	if axisLen < msnpEps {
		return
	}
	ux, uy, uz := ax/axisLen, ay/axisLen, az/axisLen

	// Construct orthonormal basis (t, b, u) with right-handed orientation: t x b = u.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	tx, ty, tz := msnpCross(refX, refY, refZ, ux, uy, uz)
	tx, ty, tz = msnpNormalize3(tx, ty, tz)
	bx, by, bz := msnpCross(ux, uy, uz, tx, ty, tz)
	bx, by, bz = msnpNormalize3(bx, by, bz)

	slope := (r0 - r1) / axisLen

	// Side wall quads with smooth outward normals.
	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		uCoord := float64(i) / float64(segs)
		ang := uCoord * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := tx*ca + bx*sa
		ry := ty*ca + by*sa
		rz := tz*ca + bz*sa

		nx := rx + ux*slope
		ny := ry + uy*slope
		nz := rz + uz*slope

		m.AddVertex(p0.x+rx*r0, p0.y+ry*r0, p0.z+rz*r0, nx, ny, nz, uCoord, 0)
		m.AddVertex(p1.x+rx*r1, p1.y+ry*r1, p1.z+rz*r1, nx, ny, nz, uCoord, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		// Outward CCW winding when t x b = u.
		m.AddTri(i0, i2, i3)
		m.AddTri(i0, i3, i1)
	}

	// Bottom cap at p0 (normal = -u).
	if r0 > msnpEps {
		cIdx := m.AddVertex(p0.x, p0.y, p0.z, -ux, -uy, -uz, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := tx*ca + bx*sa
			ry := ty*ca + by*sa
			rz := tz*ca + bz*sa
			m.AddVertex(p0.x+rx*r0, p0.y+ry*r0, p0.z+rz*r0, -ux, -uy, -uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	// Top cap at p1 (normal = +u).
	if r1 > msnpEps {
		cIdx := m.AddVertex(p1.x, p1.y, p1.z, ux, uy, uz, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := tx*ca + bx*sa
			ry := ty*ca + by*sa
			rz := tz*ca + bz*sa
			m.AddVertex(p1.x+rx*r1, p1.y+ry*r1, p1.z+rz*r1, ux, uy, uz, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// --- Math, color, RNG, and atomic I/O helpers ---

func msnpRotateEuler(p msnpVec3, rx, ry, rz float64) msnpVec3 {
	x, y, z := p.x, p.y, p.z
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return msnpVec3{x, y, z}
}

func msnpCross(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func msnpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < msnpEps {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msnpTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	nx, ny, nz := msnpCross(bx-ax, by-ay, bz-az, cx-ax, cy-ay, cz-az)
	return msnpNormalize3(nx, ny, nz)
}

func msnpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msnpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func msnpParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "#") {
		s = s[1:]
	}
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := msnpSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := msnpSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := msnpSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func msnpSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

type msnpRNG struct {
	state uint64
}

func msnpNewRNG(seed int64) *msnpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &msnpRNG{state: s}
}

func (r *msnpRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *msnpRNG) FloatRange(lo, hi float64) float64 {
	u := float64(r.NextUint64()>>11) / float64(1<<53)
	return lo + u*(hi-lo)
}

func msnpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsnowplow-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
