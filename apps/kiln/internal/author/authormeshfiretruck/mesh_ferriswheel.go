package authormeshfiretruck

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
	mfrwDefaultPreset   = "carnival"
	mfrwDefaultSegments = 14
	mfrwDefaultSeed     = int64(1)

	mfrwMinRadius    = 3.0
	mfrwMaxRadius    = 80.0
	mfrwMinHubClear  = 1.5
	mfrwMaxHubHeight = 100.0
	mfrwMinGondolas  = 4
	mfrwMaxGondolas  = 48
	mfrwMinSpokes    = 4
	mfrwMaxSpokes    = 48
	mfrwMinSegments  = 8
	mfrwMaxSegments  = 32
)

// MeshFerrisWheelOptions configures BuildMeshFerrisWheel and WriteMeshFerrisWheelGLB
// for procedural carnival, observation, vintage Victorian, abandoned Pripyat, and
// cyberpunk neon Ferris wheel landmarks.
type MeshFerrisWheelOptions struct {
	// Preset selects the Ferris wheel archetype:
	// carnival, observation, vintage, abandoned, or cyberpunk (default "carnival").
	Preset string
	// Radius is the outer wheel radius in meters (0 uses preset default; otherwise [3.0, 80.0]).
	Radius float64
	// HubHeight is the wheel hub axle height above Y=0 in meters (0 uses preset default; otherwise >= radius+1.5 and <= 100.0).
	HubHeight float64
	// Gondolas is the number of passenger gondolas/capsules (0 uses preset default; otherwise [4, 48]).
	Gondolas int
	// WheelAngle is the initial wheel rotation angle in degrees (gondolas remain gravity-aligned).
	WheelAngle float64
	// Spokes is the number of radial spoke pairs (0 uses preset default; otherwise [4, 48]).
	Spokes int
	// Segments controls tubular and curved radial resolution ([8, 32], default 14).
	Segments int
	// Seed controls deterministic PRNG variation (default 1).
	Seed int64
	// FrameColor overrides the support A-frame/pylon color in #RRGGBB hex (empty uses preset default).
	FrameColor string
	// RimColor overrides the wheel rim and spoke color in #RRGGBB hex (empty uses preset default).
	RimColor string
	// GondolaColor overrides the primary gondola/capsule color in #RRGGBB hex (empty uses preset default).
	GondolaColor string
	// LightColor overrides the marquee bulb/neon LED/starburst color in #RRGGBB hex (empty uses preset default).
	LightColor string
	// DeckColor overrides the boarding deck, stairs, and foundation color in #RRGGBB hex (empty uses preset default).
	DeckColor string
}

// DefaultMeshFerrisWheelOptions returns the default options for BuildMeshFerrisWheel
// and WriteMeshFerrisWheelGLB.
func DefaultMeshFerrisWheelOptions() MeshFerrisWheelOptions {
	return MeshFerrisWheelOptions{
		Preset:   mfrwDefaultPreset,
		Segments: mfrwDefaultSegments,
		Seed:     mfrwDefaultSeed,
	}
}

// MeshFerrisWheelPresetDefaults returns the default (radius, hubHeight, gondolas, spokes)
// for a given Ferris wheel preset.
func MeshFerrisWheelPresetDefaults(preset string) (radius, hubHeight float64, gondolas, spokes int) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "observation":
		return 22.0, 26.5, 20, 20
	case "vintage":
		return 9.0, 11.8, 12, 12
	case "abandoned":
		return 12.0, 15.0, 16, 16
	case "cyberpunk":
		return 14.0, 17.5, 16, 16
	default: // carnival
		return 10.0, 13.0, 14, 14
	}
}

// MeshFerrisWheelReport summarizes a BuildMeshFerrisWheel or WriteMeshFerrisWheelGLB run.
type MeshFerrisWheelReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Radius     float64    `json:"radius"`
	HubHeight  float64    `json:"hubHeight"`
	Gondolas   int        `json:"gondolas"`
	WheelAngle float64    `json:"wheelAngle"`
	Spokes     int        `json:"spokes"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mfrwPresetPalette struct {
	frameHex         string
	rimHex           string
	gondolaHex       string
	gondolaAccentHex string
	lightHex         string
	deckHex          string

	frameRough, frameMetal     float32
	rimRough, rimMetal         float32
	gondolaRough, gondolaMetal float32
	accentRough, accentMetal   float32
	deckRough, deckMetal       float32
	lightRough, lightMetal     float32
	lightEmissive              float64
	accentEmissive             float64
}

func mfrwPaletteForPreset(preset string) mfrwPresetPalette {
	switch preset {
	case "observation":
		return mfrwPresetPalette{
			frameHex: "#dce2e8", rimHex: "#c4cdd6", gondolaHex: "#6eb5e5",
			gondolaAccentHex: "#2b3440", lightHex: "#a8d8ff", deckHex: "#7a8088",
			frameRough: 0.36, frameMetal: 0.65,
			rimRough: 0.30, rimMetal: 0.78,
			gondolaRough: 0.08, gondolaMetal: 0.25,
			accentRough: 0.42, accentMetal: 0.55,
			deckRough: 0.82, deckMetal: 0.05,
			lightRough: 0.15, lightMetal: 0.10,
			lightEmissive: 2.2, accentEmissive: 0.0,
		}
	case "vintage":
		return mfrwPresetPalette{
			frameHex: "#4a3222", rimHex: "#c89b3c", gondolaHex: "#7c1d24",
			gondolaAccentHex: "#e8d8b8", lightHex: "#ffbe5c", deckHex: "#6e4c30",
			frameRough: 0.72, frameMetal: 0.12,
			rimRough: 0.32, rimMetal: 0.82,
			gondolaRough: 0.58, gondolaMetal: 0.15,
			accentRough: 0.78, accentMetal: 0.05,
			deckRough: 0.76, deckMetal: 0.06,
			lightRough: 0.18, lightMetal: 0.10,
			lightEmissive: 2.6, accentEmissive: 0.0,
		}
	case "abandoned":
		return mfrwPresetPalette{
			frameHex: "#5c4738", rimHex: "#784930", gondolaHex: "#c9a838",
			gondolaAccentHex: "#4f4236", lightHex: "#4a4d48", deckHex: "#68665e",
			frameRough: 0.88, frameMetal: 0.35,
			rimRough: 0.86, rimMetal: 0.40,
			gondolaRough: 0.82, gondolaMetal: 0.22,
			accentRough: 0.90, accentMetal: 0.30,
			deckRough: 0.92, deckMetal: 0.04,
			lightRough: 0.78, lightMetal: 0.18,
			lightEmissive: 0.0, accentEmissive: 0.0,
		}
	case "cyberpunk":
		return mfrwPresetPalette{
			frameHex: "#1e222b", rimHex: "#282d38", gondolaHex: "#222938",
			gondolaAccentHex: "#00e5ff", lightHex: "#ff2a9d", deckHex: "#252830",
			frameRough: 0.34, frameMetal: 0.78,
			rimRough: 0.28, rimMetal: 0.85,
			gondolaRough: 0.22, gondolaMetal: 0.65,
			accentRough: 0.15, accentMetal: 0.15,
			deckRough: 0.55, deckMetal: 0.35,
			lightRough: 0.12, lightMetal: 0.10,
			lightEmissive: 3.0, accentEmissive: 2.6,
		}
	default: // carnival
		return mfrwPresetPalette{
			frameHex: "#e8e4dc", rimHex: "#d63228", gondolaHex: "#2563c8",
			gondolaAccentHex: "#eab308", lightHex: "#ffdf85", deckHex: "#8c6239",
			frameRough: 0.44, frameMetal: 0.48,
			rimRough: 0.36, rimMetal: 0.58,
			gondolaRough: 0.38, gondolaMetal: 0.22,
			accentRough: 0.42, accentMetal: 0.18,
			deckRough: 0.78, deckMetal: 0.05,
			lightRough: 0.15, lightMetal: 0.10,
			lightEmissive: 2.8, accentEmissive: 0.0,
		}
	}
}

type mfrwNormalizedOpts struct {
	preset       string
	radius       float64
	hubHeight    float64
	gondolas     int
	wheelAngle   float64
	spokes       int
	segments     int
	seed         int64
	frameColor   [3]float64
	rimColor     [3]float64
	gondolaColor [3]float64
	accentColor  [3]float64
	lightColor   [3]float64
	deckColor    [3]float64
	palette      mfrwPresetPalette
}

func mfrwNormalizeOptions(opts MeshFerrisWheelOptions) (mfrwNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mfrwDefaultPreset
	}
	switch preset {
	case "carnival", "observation", "vintage", "abandoned", "cyberpunk":
	default:
		return mfrwNormalizedOpts{}, fmt.Errorf("gen mesh ferriswheel: unsupported preset %q (want carnival, observation, vintage, abandoned, or cyberpunk)", opts.Preset)
	}

	defR, defH, defG, defS := MeshFerrisWheelPresetDefaults(preset)

	radius := opts.Radius
	if !mfrwIsFinite(radius) {
		return mfrwNormalizedOpts{}, fmt.Errorf("gen mesh ferriswheel: radius must be finite, got %v", opts.Radius)
	}
	if radius == 0 {
		radius = defR
	} else if radius < mfrwMinRadius || radius > mfrwMaxRadius {
		return mfrwNormalizedOpts{}, fmt.Errorf("gen mesh ferriswheel: radius must be 0 or in [%.1f, %.1f], got %v", mfrwMinRadius, mfrwMaxRadius, opts.Radius)
	}

	hubHeight := opts.HubHeight
	if !mfrwIsFinite(hubHeight) {
		return mfrwNormalizedOpts{}, fmt.Errorf("gen mesh ferriswheel: hub-height must be finite, got %v", opts.HubHeight)
	}
	if hubHeight == 0 {
		if opts.Radius == 0 {
			hubHeight = defH
		} else {
			hubHeight = radius + math.Max(2.6, radius*0.26)
			if hubHeight > mfrwMaxHubHeight {
				hubHeight = mfrwMaxHubHeight
			}
		}
	}
	if hubHeight < radius+mfrwMinHubClear || hubHeight > mfrwMaxHubHeight {
		return mfrwNormalizedOpts{}, fmt.Errorf("gen mesh ferriswheel: hub-height must be in [radius+%.1f, %.1f], got %v (radius=%v)", mfrwMinHubClear, mfrwMaxHubHeight, hubHeight, radius)
	}

	gondolas := opts.Gondolas
	if gondolas == 0 {
		gondolas = defG
	} else if gondolas < mfrwMinGondolas || gondolas > mfrwMaxGondolas {
		return mfrwNormalizedOpts{}, fmt.Errorf("gen mesh ferriswheel: gondolas must be 0 or in [%d, %d], got %d", mfrwMinGondolas, mfrwMaxGondolas, opts.Gondolas)
	}

	if !mfrwIsFinite(opts.WheelAngle) {
		return mfrwNormalizedOpts{}, fmt.Errorf("gen mesh ferriswheel: wheel-angle must be finite, got %v", opts.WheelAngle)
	}

	spokes := opts.Spokes
	if spokes == 0 {
		spokes = defS
	} else if spokes < mfrwMinSpokes || spokes > mfrwMaxSpokes {
		return mfrwNormalizedOpts{}, fmt.Errorf("gen mesh ferriswheel: spokes must be 0 or in [%d, %d], got %d", mfrwMinSpokes, mfrwMaxSpokes, opts.Spokes)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mfrwDefaultSegments
	}
	if segments < mfrwMinSegments || segments > mfrwMaxSegments {
		return mfrwNormalizedOpts{}, fmt.Errorf("gen mesh ferriswheel: segments must be in [%d, %d], got %d", mfrwMinSegments, mfrwMaxSegments, segments)
	}

	pal := mfrwPaletteForPreset(preset)
	parseColor := func(override, fallback, label string) ([3]float64, error) {
		raw := strings.TrimSpace(override)
		if raw == "" {
			raw = fallback
		}
		c, err := mfrwParseHexRGBLinear(raw)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	frameColor, err := parseColor(opts.FrameColor, pal.frameHex, "frame-color")
	if err != nil {
		return mfrwNormalizedOpts{}, err
	}
	rimColor, err := parseColor(opts.RimColor, pal.rimHex, "rim-color")
	if err != nil {
		return mfrwNormalizedOpts{}, err
	}
	gondolaColor, err := parseColor(opts.GondolaColor, pal.gondolaHex, "gondola-color")
	if err != nil {
		return mfrwNormalizedOpts{}, err
	}
	accentColor, err := parseColor("", pal.gondolaAccentHex, "accent-color")
	if err != nil {
		return mfrwNormalizedOpts{}, err
	}
	lightColor, err := parseColor(opts.LightColor, pal.lightHex, "light-color")
	if err != nil {
		return mfrwNormalizedOpts{}, err
	}
	deckColor, err := parseColor(opts.DeckColor, pal.deckHex, "deck-color")
	if err != nil {
		return mfrwNormalizedOpts{}, err
	}

	return mfrwNormalizedOpts{
		preset:       preset,
		radius:       radius,
		hubHeight:    hubHeight,
		gondolas:     gondolas,
		wheelAngle:   opts.WheelAngle,
		spokes:       spokes,
		segments:     segments,
		seed:         opts.Seed,
		frameColor:   frameColor,
		rimColor:     rimColor,
		gondolaColor: gondolaColor,
		accentColor:  accentColor,
		lightColor:   lightColor,
		deckColor:    deckColor,
		palette:      pal,
	}, nil
}

type mfrwLayers struct {
	frame  *mfrwSubmesh
	rim    *mfrwSubmesh
	gond   *mfrwSubmesh
	accent *mfrwSubmesh
	deck   *mfrwSubmesh
	lights *mfrwSubmesh
}

// BuildMeshFerrisWheel constructs a deterministic procedural Ferris wheel GLB landmark model.
func BuildMeshFerrisWheel(opts MeshFerrisWheelOptions) (*scenemodel.Built, MeshFerrisWheelReport, error) {
	cfg, err := mfrwNormalizeOptions(opts)
	if err != nil {
		return nil, MeshFerrisWheelReport{}, err
	}

	layers := mfrwLayers{
		frame:  &mfrwSubmesh{},
		rim:    &mfrwSubmesh{},
		gond:   &mfrwSubmesh{},
		accent: &mfrwSubmesh{},
		deck:   &mfrwSubmesh{},
		lights: &mfrwSubmesh{},
	}
	rng := mfrwNewRNG(cfg.seed)

	switch cfg.preset {
	case "carnival":
		mfrwBuildCarnival(cfg, rng, layers)
	case "observation":
		mfrwBuildObservation(cfg, rng, layers)
	case "vintage":
		mfrwBuildVintage(cfg, rng, layers)
	case "abandoned":
		mfrwBuildAbandoned(cfg, rng, layers)
	case "cyberpunk":
		mfrwBuildCyberpunk(cfg, rng, layers)
	}

	pal := cfg.palette
	slots := []struct {
		name      string
		mesh      *mfrwSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  float64
	}{
		{"ferris_frame", layers.frame, cfg.frameColor, pal.frameRough, pal.frameMetal, 0},
		{"ferris_rim", layers.rim, cfg.rimColor, pal.rimRough, pal.rimMetal, 0},
		{"ferris_gondola", layers.gond, cfg.gondolaColor, pal.gondolaRough, pal.gondolaMetal, 0},
		{"ferris_gondola_accent", layers.accent, cfg.accentColor, pal.accentRough, pal.accentMetal, pal.accentEmissive},
		{"ferris_deck", layers.deck, cfg.deckColor, pal.deckRough, pal.deckMetal, 0},
		{"ferris_lights", layers.lights, cfg.lightColor, pal.lightRough, pal.lightMetal, pal.lightEmissive},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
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
		}
		if sl.emissive > 0 {
			mat.Emissive = math3d.Vec3{
				X: float32(sl.color[0] * sl.emissive),
				Y: float32(sl.color[1] * sl.emissive),
				Z: float32(sl.color[2] * sl.emissive),
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sl.mesh.indices) / 3
		for _, v := range sl.mesh.positions {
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

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ferris_wheel")
	if err := root.AddChild(node); err != nil {
		return nil, MeshFerrisWheelReport{}, fmt.Errorf("gen mesh ferriswheel: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ferris_wheel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ferris_wheel",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshFerrisWheelReport{
		Preset:     cfg.preset,
		Radius:     cfg.radius,
		HubHeight:  cfg.hubHeight,
		Gondolas:   cfg.gondolas,
		WheelAngle: cfg.wheelAngle,
		Spokes:     cfg.spokes,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mfrwCleanVec3(bMin),
		BoundsMax:  mfrwCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshFerrisWheelGLB generates a procedural Ferris wheel landmark and writes it atomically to outPath.
func WriteMeshFerrisWheelGLB(outPath string, opts MeshFerrisWheelOptions) (MeshFerrisWheelReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshFerrisWheelReport{}, errors.New("gen mesh ferriswheel: output path is required")
	}

	built, rep, err := BuildMeshFerrisWheel(opts)
	if err != nil {
		return MeshFerrisWheelReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFerrisWheelReport{}, fmt.Errorf("gen mesh ferriswheel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFerrisWheelReport{}, fmt.Errorf("gen mesh ferriswheel: mkdir: %w", err)
	}
	if err := mfrwWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFerrisWheelReport{}, fmt.Errorf("gen mesh ferriswheel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Geometry Primitives
// ============================================================================

type mfrwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfrwSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mfrwNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfrwSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mfrwSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mfrwVec3 struct {
	x, y, z float64
}

func mfrwAdd(a, b mfrwVec3) mfrwVec3 { return mfrwVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mfrwSub(a, b mfrwVec3) mfrwVec3 { return mfrwVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mfrwScale(a mfrwVec3, s float64) mfrwVec3 { return mfrwVec3{a.x * s, a.y * s, a.z * s} }

func mfrwCross(a, b mfrwVec3) mfrwVec3 {
	return mfrwVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mfrwUnit(a mfrwVec3) mfrwVec3 {
	nx, ny, nz := mfrwNormalize3(a.x, a.y, a.z)
	return mfrwVec3{nx, ny, nz}
}

func mfrwOrthoBasis(axis mfrwVec3) (mfrwVec3, mfrwVec3, mfrwVec3) {
	w := mfrwUnit(axis)
	ref := mfrwVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mfrwVec3{1, 0, 0}
	}
	u := mfrwUnit(mfrwCross(ref, w))
	v := mfrwUnit(mfrwCross(w, u))
	return u, v, w
}

// mfrwAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mfrwAddBox(m *mfrwSubmesh, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-8 || hy <= 1e-8 || hz <= 1e-8 {
		return
	}
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	addFace := func(p0, p1, p2, p3 mfrwVec3, nx, ny, nz float64) {
		a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
		c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
		d := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
		m.AddQuad(a, b, c, d)
	}

	// +Z front
	addFace(mfrwVec3{x0, y0, z1}, mfrwVec3{x1, y0, z1}, mfrwVec3{x1, y1, z1}, mfrwVec3{x0, y1, z1}, 0, 0, 1)
	// -Z back
	addFace(mfrwVec3{x1, y0, z0}, mfrwVec3{x0, y0, z0}, mfrwVec3{x0, y1, z0}, mfrwVec3{x1, y1, z0}, 0, 0, -1)
	// +X right
	addFace(mfrwVec3{x1, y0, z1}, mfrwVec3{x1, y0, z0}, mfrwVec3{x1, y1, z0}, mfrwVec3{x1, y1, z1}, 1, 0, 0)
	// -X left
	addFace(mfrwVec3{x0, y0, z0}, mfrwVec3{x0, y0, z1}, mfrwVec3{x0, y1, z1}, mfrwVec3{x0, y1, z0}, -1, 0, 0)
	// +Y top
	addFace(mfrwVec3{x0, y1, z1}, mfrwVec3{x1, y1, z1}, mfrwVec3{x1, y1, z0}, mfrwVec3{x0, y1, z0}, 0, 1, 0)
	// -Y bottom
	addFace(mfrwVec3{x0, y0, z0}, mfrwVec3{x1, y0, z0}, mfrwVec3{x1, y0, z1}, mfrwVec3{x0, y0, z1}, 0, -1, 0)
}

// mfrwAddBoxTiltedZ appends a box centered at (cx, cy, cz), rotated around Z by angleRad about (pivotX, pivotY).
func mfrwAddBoxTiltedZ(m *mfrwSubmesh, cx, cy, cz, sx, sy, sz, pivotX, pivotY, angleRad float64) {
	if math.Abs(angleRad) < 1e-8 {
		mfrwAddBox(m, cx, cy, cz, sx, sy, sz)
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-8 || hy <= 1e-8 || hz <= 1e-8 {
		return
	}
	ca, sa := math.Cos(angleRad), math.Sin(angleRad)
	rotPt := func(x, y, z float64) mfrwVec3 {
		dx, dy := x-pivotX, y-pivotY
		return mfrwVec3{pivotX + dx*ca - dy*sa, pivotY + dx*sa + dy*ca, z}
	}
	rotN := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*ca - ny*sa, nx*sa + ny*ca, nz
	}

	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	addFace := func(p0, p1, p2, p3 mfrwVec3, nx, ny, nz float64) {
		rnx, rny, rnz := rotN(nx, ny, nz)
		rp0 := rotPt(p0.x, p0.y, p0.z)
		rp1 := rotPt(p1.x, p1.y, p1.z)
		rp2 := rotPt(p2.x, p2.y, p2.z)
		rp3 := rotPt(p3.x, p3.y, p3.z)
		a := m.AddVertex(rp0.x, rp0.y, rp0.z, rnx, rny, rnz, 0, 0)
		b := m.AddVertex(rp1.x, rp1.y, rp1.z, rnx, rny, rnz, 1, 0)
		c := m.AddVertex(rp2.x, rp2.y, rp2.z, rnx, rny, rnz, 1, 1)
		d := m.AddVertex(rp3.x, rp3.y, rp3.z, rnx, rny, rnz, 0, 1)
		m.AddQuad(a, b, c, d)
	}

	addFace(mfrwVec3{x0, y0, z1}, mfrwVec3{x1, y0, z1}, mfrwVec3{x1, y1, z1}, mfrwVec3{x0, y1, z1}, 0, 0, 1)
	addFace(mfrwVec3{x1, y0, z0}, mfrwVec3{x0, y0, z0}, mfrwVec3{x0, y1, z0}, mfrwVec3{x1, y1, z0}, 0, 0, -1)
	addFace(mfrwVec3{x1, y0, z1}, mfrwVec3{x1, y0, z0}, mfrwVec3{x1, y1, z0}, mfrwVec3{x1, y1, z1}, 1, 0, 0)
	addFace(mfrwVec3{x0, y0, z0}, mfrwVec3{x0, y0, z1}, mfrwVec3{x0, y1, z1}, mfrwVec3{x0, y1, z0}, -1, 0, 0)
	addFace(mfrwVec3{x0, y1, z1}, mfrwVec3{x1, y1, z1}, mfrwVec3{x1, y1, z0}, mfrwVec3{x0, y1, z0}, 0, 1, 0)
	addFace(mfrwVec3{x0, y0, z0}, mfrwVec3{x1, y0, z0}, mfrwVec3{x1, y0, z1}, mfrwVec3{x0, y0, z1}, 0, -1, 0)
}

// mfrwAddCylinderOriented builds a cylinder or frustum along p0 -> p1 with outward normals and UVs.
func mfrwAddCylinderOriented(m *mfrwSubmesh, p0, p1 mfrwVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mfrwSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mfrwOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mfrwVec3, rad, angle float64) mfrwVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mfrwAdd(base, mfrwAdd(mfrwScale(uAxis, rad*c), mfrwScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mfrwVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mfrwAdd(mfrwScale(uAxis, c), mfrwScale(vAxis, s))
		return mfrwUnit(mfrwAdd(mfrwScale(radDir, nr), mfrwScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddQuad(va, vb, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddQuad(va, vb, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mfrwScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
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
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mfrwAddTorusOriented builds a closed torus ring centered at center with normal along axis.
func mfrwAddTorusOriented(m *mfrwSubmesh, center, axis mfrwVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mfrwOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mfrwVec3, mfrwVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mfrwAdd(mfrwScale(uAxis, ca), mfrwScale(vAxis, sa))
		n := mfrwUnit(mfrwAdd(mfrwScale(radDir, cb), mfrwScale(wAxis, sb)))
		p := mfrwAdd(center, mfrwAdd(mfrwScale(radDir, majorR+minorR*cb), mfrwScale(wAxis, minorR*sb)))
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

			m.AddQuad(va, vb, vc, vd)
		}
	}
}

// mfrwAddEllipsoid builds a UV-mapped ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func mfrwAddEllipsoid(m *mfrwSubmesh, cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 || vSegs < 3 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	invRx, invRy, invRz := 1.0/rx, 1.0/ry, 1.0/rz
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

			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			pt := func(cp, sp, ct, st float64) (float64, float64, float64, float64, float64, float64) {
				lx, ly, lz := cp*ct, sp, cp*st
				return cx + rx*lx, cy + ry*ly, cz + rz*lz, lx * invRx, ly * invRy, lz * invRz
			}

			x00, y00, z00, nx00, ny00, nz00 := pt(cp0, sp0, ct0, st0)
			x10, y10, z10, nx10, ny10, nz10 := pt(cp0, sp0, ct1, st1)
			x11, y11, z11, nx11, ny11, nz11 := pt(cp1, sp1, ct1, st1)
			x01, y01, z01, nx01, ny01, nz01 := pt(cp1, sp1, ct0, st0)

			va := m.AddVertex(x00, y00, z00, nx00, ny00, nz00, u0, v0)
			vb := m.AddVertex(x10, y10, z10, nx10, ny10, nz10, u1, v0)
			vc := m.AddVertex(x11, y11, z11, nx11, ny11, nz11, u1, v1)
			vd := m.AddVertex(x01, y01, z01, nx01, ny01, nz01, u0, v1)

			if iv > 0 {
				m.AddTri(va, vc, vb)
			}
			if iv < vSegs-1 {
				m.AddTri(va, vd, vc)
			}
		}
	}
}

// mfrwAddPitchedRoof builds a gable roof prism above baseY with ridge along Z.
func mfrwAddPitchedRoof(m *mfrwSubmesh, cx, baseY, cz, sx, sy, sz float64) {
	hx, hz := sx*0.5, sz*0.5
	if hx <= 1e-6 || sy <= 1e-6 || hz <= 1e-6 {
		return
	}
	y0, y1 := baseY, baseY+sy
	x0, x1 := cx-hx, cx+hx
	z0, z1 := cz-hz, cz+hz

	addFlatQuad := func(p0, p1, p2, p3 mfrwVec3) {
		nx, ny, nz := mfrwTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
		a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
		c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
		d := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
		m.AddQuad(a, b, c, d)
	}
	addFlatTri := func(p0, p1, p2 mfrwVec3) {
		nx, ny, nz := mfrwTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
		a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
		c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, 0.5, 1)
		m.AddTri(a, b, c)
	}

	// Left slope (-X)
	addFlatQuad(mfrwVec3{x0, y0, z0}, mfrwVec3{x0, y0, z1}, mfrwVec3{cx, y1, z1}, mfrwVec3{cx, y1, z0})
	// Right slope (+X)
	addFlatQuad(mfrwVec3{x1, y0, z1}, mfrwVec3{x1, y0, z0}, mfrwVec3{cx, y1, z0}, mfrwVec3{cx, y1, z1})
	// Front gable (+Z)
	addFlatTri(mfrwVec3{x0, y0, z1}, mfrwVec3{x1, y0, z1}, mfrwVec3{cx, y1, z1})
	// Back gable (-Z)
	addFlatTri(mfrwVec3{x1, y0, z0}, mfrwVec3{x0, y0, z0}, mfrwVec3{cx, y1, z0})
	// Bottom soffit
	addFlatQuad(mfrwVec3{x0, y0, z0}, mfrwVec3{x1, y0, z0}, mfrwVec3{x1, y0, z1}, mfrwVec3{x0, y0, z1})
}

// ============================================================================
// Shared Architectural Sub-Assemblies
// ============================================================================

func mfrwWheelSegs(segments int) (majorSegs, minorSegs, tubeSegs int) {
	majorSegs = segments * 3
	if majorSegs < 32 {
		majorSegs = 32
	}
	if majorSegs > 72 {
		majorSegs = 72
	}
	minorSegs = segments / 2
	if minorSegs < 6 {
		minorSegs = 6
	}
	if minorSegs > 12 {
		minorSegs = 12
	}
	tubeSegs = segments / 2
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	if tubeSegs > 10 {
		tubeSegs = 10
	}
	return majorSegs, minorSegs, tubeSegs
}

// mfrwGondolaSize computes gondola dimensions scaled to wheel radius while guaranteeing
// ground clearance above Y=0 even when HubHeight is near its minimum.
func mfrwGondolaSize(cfg mfrwNormalizedOpts) (w, h, d, hangerDrop float64) {
	scale := math.Min(1.6, math.Max(0.55, cfg.radius/10.0))
	w = 1.45 * scale
	h = 1.65 * scale
	d = 1.25 * scale
	hangerDrop = 0.45 * scale

	// Ensure lowest gondola clears ground (Y >= 0.15) at the wheel nadir.
	clearance := cfg.hubHeight - cfg.radius
	maxTotalDrop := clearance - 0.18
	if h+hangerDrop > maxTotalDrop && maxTotalDrop > 0.6 {
		ratio := maxTotalDrop / (h + hangerDrop)
		h *= ratio
		hangerDrop *= ratio
		w *= math.Max(0.65, ratio)
		d *= math.Max(0.65, ratio)
	}
	return w, h, d, hangerDrop
}

// mfrwAddTwinAFrame builds twin braced steel/timber A-frame support towers at ±towerZ,
// grounded at Y=0 with footings, cross-bracing, pillow-block hub bearings, and axle shaft.
func mfrwAddTwinAFrame(layers mfrwLayers, cfg mfrwNormalizedOpts, towerZ, spreadX, legR float64, tubeSegs int, ornateFinials bool, rusted bool, rng *mfrwRNG) {
	hubY := cfg.hubHeight
	footH := math.Min(0.45, hubY*0.035)
	footW := math.Max(legR*4.4, 0.85)

	for _, sideZ := range []float64{-towerZ, towerZ} {
		// Grounded footings at Y=0
		mfrwAddBox(layers.deck, -spreadX, footH*0.5, sideZ, footW, footH, footW)
		mfrwAddBox(layers.deck, spreadX, footH*0.5, sideZ, footW, footH, footW)

		// Main A-frame legs from footings to axle bearing
		pLeft := mfrwVec3{-spreadX, footH * 0.7, sideZ}
		pRight := mfrwVec3{spreadX, footH * 0.7, sideZ}
		pTop := mfrwVec3{0, hubY, sideZ}

		mfrwAddCylinderOriented(layers.frame, pLeft, pTop, legR*1.12, legR*0.92, tubeSegs, 0, false, true, true)
		mfrwAddCylinderOriented(layers.frame, pRight, pTop, legR*1.12, legR*0.92, tubeSegs, 0, false, true, true)

		// Horizontal cross-braces & diagonal X-bracing at two heights
		tiers := []float64{0.34, 0.64}
		for ti, frac := range tiers {
			y := footH + (hubY-footH)*frac
			x := spreadX * (1.0 - frac)
			mfrwAddCylinderOriented(layers.frame, mfrwVec3{-x, y, sideZ}, mfrwVec3{x, y, sideZ}, legR*0.56, legR*0.56, tubeSegs, 0, false, true, true)
			if ti > 0 {
				yPrev := footH + (hubY-footH)*tiers[ti-1]
				xPrev := spreadX * (1.0 - tiers[ti-1])
				// In abandoned mode, occasionally skip one diagonal brace for corroded decay.
				if !rusted || rng.Float64() > 0.25 {
					mfrwAddCylinderOriented(layers.frame, mfrwVec3{-xPrev, yPrev, sideZ}, mfrwVec3{x, y, sideZ}, legR*0.36, legR*0.36, tubeSegs, 0, false, true, true)
				}
				if !rusted || rng.Float64() > 0.25 {
					mfrwAddCylinderOriented(layers.frame, mfrwVec3{xPrev, yPrev, sideZ}, mfrwVec3{-x, y, sideZ}, legR*0.36, legR*0.36, tubeSegs, 0, false, true, true)
				}
			}
		}

		// Top bearing housing block
		mfrwAddBox(layers.frame, 0, hubY, sideZ, legR*4.4, legR*3.4, legR*3.2)

		if ornateFinials {
			// Victorian brass finial atop each A-frame apex
			mfrwAddCylinderOriented(layers.rim, mfrwVec3{0, hubY + legR*1.7, sideZ}, mfrwVec3{0, hubY + legR*3.6, sideZ}, legR*0.85, legR*0.18, tubeSegs, 0, false, true, true)
			mfrwAddEllipsoid(layers.rim, 0, hubY+legR*3.8, sideZ, legR*0.45, legR*0.45, legR*0.45, 8, 6)
		}
	}

	// Longitudinal tie-beams connecting front and back footings along Z
	tieH := math.Min(legR*1.4, footH*0.88)
	tieY := tieH * 0.5
	mfrwAddBox(layers.frame, -spreadX, tieY, 0, legR*1.8, tieH, towerZ*2.0)
	mfrwAddBox(layers.frame, spreadX, tieY, 0, legR*1.8, tieH, towerZ*2.0)

	// Main central horizontal axle shaft spanning between towers
	axleR := legR * 1.45
	mfrwAddCylinderOriented(layers.frame, mfrwVec3{0, hubY, -towerZ - legR*1.8}, mfrwVec3{0, hubY, towerZ + legR*1.8}, axleR, axleR, tubeSegs+2, 0, false, true, true)
}

// mfrwAddBoardingDeck builds a grounded boarding platform deck (at Y=0) with access steps,
// safety guardrails, and an optional ticket booth.
func mfrwAddBoardingDeck(layers mfrwLayers, deckW, deckD, deckH float64, withBooth bool, boothStyle string, tubeSegs int) {
	// Main platform slab grounded at Y=0
	mfrwAddBox(layers.deck, 0, deckH*0.5, 0, deckW, deckH, deckD)

	// Boarding steps on the front (+Z) side grounded at Y=0
	stepCount := 4
	stepW := math.Min(deckW*0.42, 3.6)
	stepRun := 0.36
	stepRise := deckH / float64(stepCount)
	for i := 0; i < stepCount; i++ {
		sh := stepRise * float64(stepCount-i)
		sz := deckD*0.5 + stepRun*(float64(i)+0.5)
		mfrwAddBox(layers.deck, 0, sh*0.5, sz, stepW, sh, stepRun*1.04)
	}

	// Guardrails along deck perimeter (leaving front stair opening clear)
	railH := 0.95
	postR := 0.045
	hx, hz := deckW*0.5-0.12, deckD*0.5-0.12

	// Back rail (-Z)
	mfrwAddCylinderOriented(layers.frame, mfrwVec3{-hx, deckH + railH, -hz}, mfrwVec3{hx, deckH + railH, -hz}, postR, postR, 6, 0, false, true, true)
	mfrwAddCylinderOriented(layers.frame, mfrwVec3{-hx, deckH + railH*0.5, -hz}, mfrwVec3{hx, deckH + railH*0.5, -hz}, postR*0.7, postR*0.7, 6, 0, false, true, true)
	postsBack := 6
	for i := 0; i <= postsBack; i++ {
		px := -hx + (2*hx)*float64(i)/float64(postsBack)
		mfrwAddCylinderOriented(layers.frame, mfrwVec3{px, deckH, -hz}, mfrwVec3{px, deckH + railH, -hz}, postR, postR, 6, 0, false, true, true)
	}

	// Left and right side rails
	for _, sx := range []float64{-hx, hx} {
		mfrwAddCylinderOriented(layers.frame, mfrwVec3{sx, deckH + railH, -hz}, mfrwVec3{sx, deckH + railH, hz}, postR, postR, 6, 0, false, true, true)
		mfrwAddCylinderOriented(layers.frame, mfrwVec3{sx, deckH + railH*0.5, -hz}, mfrwVec3{sx, deckH + railH*0.5, hz}, postR*0.7, postR*0.7, 6, 0, false, true, true)
		for i := 0; i <= 4; i++ {
			pz := -hz + (2*hz)*float64(i)/4.0
			mfrwAddCylinderOriented(layers.frame, mfrwVec3{sx, deckH, pz}, mfrwVec3{sx, deckH + railH, pz}, postR, postR, 6, 0, false, true, true)
		}
	}

	// Front rails flanking the stairs (+Z)
	stairHalf := stepW*0.5 + 0.15
	if hx > stairHalf+0.2 {
		for _, sign := range []float64{-1, 1} {
			x0 := sign * stairHalf
			x1 := sign * hx
			mfrwAddCylinderOriented(layers.frame, mfrwVec3{x0, deckH + railH, hz}, mfrwVec3{x1, deckH + railH, hz}, postR, postR, 6, 0, false, true, true)
			mfrwAddCylinderOriented(layers.frame, mfrwVec3{x0, deckH, hz}, mfrwVec3{x0, deckH + railH, hz}, postR, postR, 6, 0, false, true, true)
		}
	}

	if !withBooth {
		return
	}

	// Ticket booth placed on the front-right side of the boarding approach, grounded at Y=0
	bx := deckW*0.5 + 1.55
	bz := deckD*0.32 + 0.65
	bw, bh, bd := 1.85, 2.35, 1.55

	// Booth plinth & lower counter walls
	mfrwAddBox(layers.deck, bx, 0.12, bz, bw+0.24, 0.24, bd+0.24)
	mfrwAddBox(layers.deck, bx, 0.24+0.50, bz, bw, 1.00, bd)
	// Counter ledge
	mfrwAddBox(layers.accent, bx, 1.28, bz+bd*0.5+0.10, bw*0.85, 0.08, 0.24)
	// Corner window mullions
	for _, cx := range []float64{bx - bw*0.46, bx + bw*0.46} {
		for _, cz := range []float64{bz - bd*0.46, bz + bd*0.46} {
			mfrwAddBox(layers.frame, cx, 1.24+0.48, cz, 0.12, 0.96, 0.12)
		}
	}
	// Upper fascia band
	mfrwAddBox(layers.rim, bx, bh-0.14, bz, bw+0.14, 0.28, bd+0.14)

	switch boothStyle {
	case "cyberpunk":
		// Sleek angled visor canopy + neon marquee bar
		mfrwAddBox(layers.frame, bx, bh+0.08, bz+0.18, bw+0.55, 0.14, bd+0.65)
		mfrwAddBox(layers.lights, bx, bh+0.02, bz+bd*0.5+0.46, bw+0.35, 0.12, 0.08)
		mfrwAddBox(layers.accent, bx, 1.26, bz+bd*0.5+0.20, bw*0.72, 0.05, 0.05)
	case "vintage":
		// Ornate pyramidal/mansard canopy + finial
		mfrwAddPitchedRoof(layers.accent, bx, bh, bz, bw+0.44, 0.72, bd+0.44)
		mfrwAddCylinderOriented(layers.rim, mfrwVec3{bx, bh + 0.70, bz}, mfrwVec3{bx, bh + 1.05, bz}, 0.06, 0.015, tubeSegs, 0, false, true, true)
		mfrwAddEllipsoid(layers.lights, bx, bh-0.06, bz+bd*0.5+0.12, 0.08, 0.08, 0.08, 6, 4)
	case "abandoned":
		// Flat weathered concrete slab roof, no glowing marquee
		mfrwAddBox(layers.deck, bx, bh+0.08, bz, bw+0.32, 0.16, bd+0.32)
	default: // carnival
		// Classic pitched carnival roof + glowing marquee sign strip
		mfrwAddPitchedRoof(layers.accent, bx, bh, bz, bw+0.42, 0.65, bd+0.42)
		mfrwAddBox(layers.lights, bx, bh-0.06, bz+bd*0.5+0.14, bw*0.82, 0.16, 0.08)
	}
}

// mfrwAddDoubleRimWheel builds the classic spoked double-rim wheel structure in the XY plane
// centered at (0, hubHeight, 0) with half-width halfW along Z.
func mfrwAddDoubleRimWheel(layers mfrwLayers, cfg mfrwNormalizedOpts, halfW, rimTubeR, innerRatio float64, majorSegs, minorSegs, tubeSegs int, rusted bool, rng *mfrwRNG) {
	R := cfg.radius
	hubY := cfg.hubHeight
	ang0 := cfg.wheelAngle * math.Pi / 180.0
	innerR := R * innerRatio

	// Twin outer rims & twin inner rims
	for _, z := range []float64{-halfW, halfW} {
		mfrwAddTorusOriented(layers.rim, mfrwVec3{0, hubY, z}, mfrwVec3{0, 0, 1}, R, rimTubeR, majorSegs, minorSegs)
		mfrwAddTorusOriented(layers.rim, mfrwVec3{0, hubY, z}, mfrwVec3{0, 0, 1}, innerR, rimTubeR*0.72, majorSegs, minorSegs)
	}

	// Radial spokes + cross-rim struts + diagonal rim lattice
	spokeR := rimTubeR * 0.52
	hubDrumR := math.Max(R*0.10, 0.75)
	for i := 0; i < cfg.spokes; i++ {
		a := ang0 + 2.0*math.Pi*float64(i)/float64(cfg.spokes)
		ca, sa := math.Cos(a), math.Sin(a)

		for _, z := range []float64{-halfW, halfW} {
			pHub := mfrwVec3{hubDrumR * ca, hubY + hubDrumR*sa, z * 0.45}
			pRim := mfrwVec3{R * ca, hubY + R*sa, z}
			mfrwAddCylinderOriented(layers.rim, pHub, pRim, spokeR, spokeR*0.88, tubeSegs, 0, false, true, true)
		}

		// Transverse strut tying front and back outer rims
		if !rusted || rng.Float64() > 0.14 {
			mfrwAddCylinderOriented(layers.rim,
				mfrwVec3{R * ca, hubY + R*sa, -halfW},
				mfrwVec3{R * ca, hubY + R*sa, halfW},
				rimTubeR*0.55, rimTubeR*0.55, tubeSegs, 0, false, true, true)
		}
		// Transverse strut tying inner rims
		mfrwAddCylinderOriented(layers.rim,
			mfrwVec3{innerR * ca, hubY + innerR*sa, -halfW},
			mfrwVec3{innerR * ca, hubY + innerR*sa, halfW},
			rimTubeR*0.42, rimTubeR*0.42, tubeSegs, 0, false, true, true)

		// Diagonal truss strut between outer rim i and inner rim i+1
		aNext := ang0 + 2.0*math.Pi*float64(i+1)/float64(cfg.spokes)
		cn, sn := math.Cos(aNext), math.Sin(aNext)
		if !rusted || rng.Float64() > 0.20 {
			for _, z := range []float64{-halfW, halfW} {
				mfrwAddCylinderOriented(layers.rim,
					mfrwVec3{R * ca, hubY + R*sa, z},
					mfrwVec3{innerR * cn, hubY + innerR*sn, z},
					rimTubeR*0.36, rimTubeR*0.36, 6, 0, false, true, true)
			}
		}
	}

	// Central hub drum
	mfrwAddCylinderOriented(layers.frame, mfrwVec3{0, hubY, -halfW * 0.72}, mfrwVec3{0, hubY, halfW * 0.72}, hubDrumR, hubDrumR, cfg.segments+4, 0, false, true, true)
}

// mfrwAddStarburstHub adds a decorative carnival/vintage glowing starburst medallion on both hub faces.
func mfrwAddStarburstHub(layers mfrwLayers, hubY, hubZ, starR float64, rays int, ang0 float64) {
	for _, sign := range []float64{-1, 1} {
		z := sign * hubZ
		// Glowing center medallion disc
		mfrwAddCylinderOriented(layers.lights,
			mfrwVec3{0, hubY, z},
			mfrwVec3{0, hubY, z + sign*0.14},
			starR*0.38, starR*0.34, 14, 0, false, true, true)
		// Decorative starburst rays
		for i := 0; i < rays; i++ {
			a := ang0 + 2.0*math.Pi*float64(i)/float64(rays)
			p0 := mfrwVec3{starR * 0.28 * math.Cos(a), hubY + starR*0.28*math.Sin(a), z + sign*0.06}
			p1 := mfrwVec3{starR * math.Cos(a), hubY + starR*math.Sin(a), z + sign*0.04}
			mfrwAddCylinderOriented(layers.lights, p0, p1, starR*0.085, starR*0.02, 6, 0, false, true, true)
		}
	}
}

// mfrwAddRimBulbs places glowing spherical marquee bulbs along both front and back outer rims.
func mfrwAddRimBulbs(layers mfrwLayers, cfg mfrwNormalizedOpts, rimR, halfW, bulbR float64, count int) {
	hubY := cfg.hubHeight
	ang0 := cfg.wheelAngle * math.Pi / 180.0
	for i := 0; i < count; i++ {
		a := ang0 + 2.0*math.Pi*float64(i)/float64(count)
		bx := rimR * math.Cos(a)
		by := hubY + rimR*math.Sin(a)
		for _, sign := range []float64{-1, 1} {
			bz := sign * (halfW + bulbR*0.95)
			mfrwAddEllipsoid(layers.lights, bx, by, bz, bulbR, bulbR, bulbR, 6, 4)
		}
	}
}

// ============================================================================
// Preset Builders
// ============================================================================

// mfrwBuildCarnival builds the classic glowing carnival Ferris wheel:
// twin braced steel A-frames, wooden boarding deck with steps & ticket booth,
// double-rim spoked wheel, colorful canopy gondolas, decorative starburst hub, and marquee rim bulbs.
func mfrwBuildCarnival(cfg mfrwNormalizedOpts, rng *mfrwRNG, layers mfrwLayers) {
	R := cfg.radius
	hubY := cfg.hubHeight
	majorSegs, minorSegs, tubeSegs := mfrwWheelSegs(cfg.segments)

	halfW := math.Max(1.05, R*0.115)
	rimTubeR := math.Max(0.10, R*0.014)
	towerZ := halfW + math.Max(0.65, R*0.065)
	spreadX := math.Max(R*0.44, 3.6)
	legR := math.Max(0.18, R*0.022)

	// Twin braced A-frame support towers
	mfrwAddTwinAFrame(layers, cfg, towerZ, spreadX, legR, tubeSegs, false, false, rng)

	// Boarding platform deck, steps, guardrails & carnival ticket booth
	deckH := math.Min(0.75, math.Max(0.35, (hubY-R)*0.24))
	deckW := math.Max(spreadX*1.65, 6.2)
	deckD := towerZ*2.0 + 2.4
	mfrwAddBoardingDeck(layers, deckW, deckD, deckH, true, "carnival", tubeSegs)

	// Spoked double-rim tubular wheel
	mfrwAddDoubleRimWheel(layers, cfg, halfW, rimTubeR, 0.80, majorSegs, minorSegs, tubeSegs, false, rng)

	// Decorative central starburst hub on both faces
	ang0 := cfg.wheelAngle * math.Pi / 180.0
	mfrwAddStarburstHub(layers, hubY, halfW*0.76, math.Max(R*0.24, 1.8), 12, ang0)

	// Glowing warm marquee rim bulbs around both outer rims
	bulbCount := cfg.spokes * 3
	if bulbCount < 24 {
		bulbCount = 24
	}
	if bulbCount > 64 {
		bulbCount = 64
	}
	bulbR := math.Max(0.085, R*0.011)
	mfrwAddRimBulbs(layers, cfg, R, halfW, bulbR, bulbCount)

	// Hanging colorful canopy gondolas
	gw, gh, gd, drop := mfrwGondolaSize(cfg)
	if gd > halfW*1.65 {
		gd = halfW * 1.65
	}
	for i := 0; i < cfg.gondolas; i++ {
		a := ang0 + 2.0*math.Pi*float64(i)/float64(cfg.gondolas)
		px := R * math.Cos(a)
		py := hubY + R*math.Sin(a)

		// Pivot crossbar spanning twin rims
		mfrwAddCylinderOriented(layers.frame, mfrwVec3{px, py, -halfW}, mfrwVec3{px, py, halfW}, rimTubeR*0.42, rimTubeR*0.42, 6, 0, false, true, true)

		// Alternate gondola body between primary and accent colors for classic carnival vibrancy
		bodyMesh := layers.gond
		roofMesh := layers.accent
		if i%2 == 1 {
			bodyMesh = layers.accent
			roofMesh = layers.gond
		}

		roofY := py - drop
		tubTopY := roofY - gh*0.42
		tubH := gh * 0.58
		tubCenterY := tubTopY - tubH*0.5

		// Twin hanger rods from pivot bar to canopy
		for _, sign := range []float64{-1, 1} {
			hz := sign * gd * 0.42
			mfrwAddCylinderOriented(layers.frame, mfrwVec3{px, py, hz}, mfrwVec3{px, roofY, hz}, rimTubeR*0.26, rimTubeR*0.26, 6, 0, false, true, true)
		}

		// Gondola bucket tub (floor + 4 walls)
		mfrwAddBox(bodyMesh, px, tubCenterY-tubH*0.42, 0, gw, tubH*0.16, gd)
		wallT := math.Max(0.06, gw*0.06)
		mfrwAddBox(bodyMesh, px, tubCenterY, -gd*0.5+wallT*0.5, gw, tubH, wallT)
		mfrwAddBox(bodyMesh, px, tubCenterY, gd*0.5-wallT*0.5, gw, tubH, wallT)
		mfrwAddBox(bodyMesh, px-gw*0.5+wallT*0.5, tubCenterY, 0, wallT, tubH, gd-wallT*2)
		mfrwAddBox(bodyMesh, px+gw*0.5-wallT*0.5, tubCenterY, 0, wallT, tubH, gd-wallT*2)

		// Interior passenger bench
		mfrwAddBox(layers.deck, px, tubCenterY-tubH*0.12, 0, gw*0.78, tubH*0.12, gd*0.36)

		// Four corner roof stanchions
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mfrwAddCylinderOriented(layers.frame,
					mfrwVec3{px + sx*(gw*0.44), tubTopY, sz * (gd * 0.44)},
					mfrwVec3{px + sx*(gw*0.44), roofY, sz * (gd * 0.44)},
					rimTubeR*0.20, rimTubeR*0.20, 6, 0, false, true, true)
			}
		}

		// Pitched carnival canopy roof
		mfrwAddPitchedRoof(roofMesh, px, roofY, 0, gw*1.12, gh*0.24, gd*1.12)
	}
}

// mfrwBuildObservation builds a giant modern cantilevered observation wheel (London Eye style)
// with slanted single-side A-frame legs, backstay cables, deep 3-chord truss rim,
// tension cable spokes, and sleek panoramic ovoid glass passenger capsules mounted on the outer rim.
func mfrwBuildObservation(cfg mfrwNormalizedOpts, _ *mfrwRNG, layers mfrwLayers) {
	R := cfg.radius
	hubY := cfg.hubHeight
	majorSegs, minorSegs, tubeSegs := mfrwWheelSegs(cfg.segments)
	ang0 := cfg.wheelAngle * math.Pi / 180.0

	trussDepth := math.Max(1.3, R*0.075)
	halfW := math.Max(0.9, R*0.055)
	chordR := math.Max(0.14, R*0.011)
	legR := math.Max(0.45, R*0.032)

	// Cantilevered single-side A-frame support structure on -Z side (London Eye signature)
	legBaseZ := -R * 0.46
	legSpreadX := R * 0.36
	spindleBackZ := -R * 0.16
	spindleFrontZ := R * 0.08
	footH := math.Max(0.65, R*0.04)

	// Concrete foundation piers grounded at Y=0
	mfrwAddBox(layers.deck, -legSpreadX, footH*0.5, legBaseZ, legR*4.6, footH, legR*4.6)
	mfrwAddBox(layers.deck, legSpreadX, footH*0.5, legBaseZ, legR*4.6, footH, legR*4.6)

	// Twin massive slanted tubular A-frame legs rising to the cantilevered spindle
	pTop := mfrwVec3{0, hubY, spindleBackZ}
	mfrwAddCylinderOriented(layers.frame, mfrwVec3{-legSpreadX, footH * 0.7, legBaseZ}, pTop, legR*1.15, legR*0.92, tubeSegs+2, 0, false, true, true)
	mfrwAddCylinderOriented(layers.frame, mfrwVec3{legSpreadX, footH * 0.7, legBaseZ}, pTop, legR*1.15, legR*0.92, tubeSegs+2, 0, false, true, true)

	// Horizontal collar tie between slanted legs
	midFrac := 0.48
	midX := legSpreadX * (1.0 - midFrac)
	midY := footH + (hubY-footH)*midFrac
	midZ := legBaseZ + (spindleBackZ-legBaseZ)*midFrac
	mfrwAddCylinderOriented(layers.frame, mfrwVec3{-midX, midY, midZ}, mfrwVec3{midX, midY, midZ}, legR*0.52, legR*0.52, tubeSegs, 0, false, true, true)

	// Backstay tension cables anchored behind the A-frame for cantilever balance
	anchorZ := legBaseZ - R*0.32
	for _, sign := range []float64{-1, 1} {
		ax := sign * legSpreadX * 0.55
		mfrwAddBox(layers.deck, ax, footH*0.5, anchorZ, legR*3.4, footH, legR*3.4)
		mfrwAddCylinderOriented(layers.rim, mfrwVec3{ax, footH * 0.85, anchorZ}, mfrwVec3{sign * legR * 0.6, hubY, spindleBackZ}, chordR*0.55, chordR*0.55, 6, 0, false, true, true)
	}

	// Massive cantilevered central spindle & hub drum
	spindleR := legR * 1.45
	mfrwAddCylinderOriented(layers.frame, mfrwVec3{0, hubY, spindleBackZ - legR*1.4}, mfrwVec3{0, hubY, spindleFrontZ + legR*0.6}, spindleR, spindleR*0.90, cfg.segments+4, 0, false, true, true)
	// Architectural LED halo ring on front hub face
	mfrwAddTorusOriented(layers.lights, mfrwVec3{0, hubY, spindleFrontZ + legR*0.65}, mfrwVec3{0, 0, 1}, spindleR*0.72, chordR*0.48, cfg.segments*2, 6)

	// Modern riverside promenade boarding deck grounded at Y=0
	deckH := math.Min(0.85, math.Max(0.45, (hubY-R)*0.22))
	deckW := math.Max(R*0.75, 9.0)
	deckD := math.Max(R*0.28, 4.8)
	mfrwAddBoardingDeck(layers, deckW, deckD, deckH, false, "observation", tubeSegs)

	// 3-chord triangular steel truss rim (outer main chord + two inner offset chords)
	innerR := R - trussDepth
	mfrwAddTorusOriented(layers.rim, mfrwVec3{0, hubY, 0}, mfrwVec3{0, 0, 1}, R, chordR*1.25, majorSegs, minorSegs)
	mfrwAddTorusOriented(layers.rim, mfrwVec3{0, hubY, -halfW}, mfrwVec3{0, 0, 1}, innerR, chordR*0.92, majorSegs, minorSegs)
	mfrwAddTorusOriented(layers.rim, mfrwVec3{0, hubY, halfW}, mfrwVec3{0, 0, 1}, innerR, chordR*0.92, majorSegs, minorSegs)

	// Subtle cool-white architectural LED strip along the outer rim face
	mfrwAddTorusOriented(layers.lights, mfrwVec3{0, hubY, halfW * 0.55}, mfrwVec3{0, 0, 1}, R-trussDepth*0.35, chordR*0.35, majorSegs, 6)

	// Triangulated truss web + slender tension cable spokes
	cableR := math.Max(0.035, R*0.003)
	for i := 0; i < cfg.spokes; i++ {
		a := ang0 + 2.0*math.Pi*float64(i)/float64(cfg.spokes)
		aNext := ang0 + 2.0*math.Pi*float64(i+1)/float64(cfg.spokes)
		ca, sa := math.Cos(a), math.Sin(a)
		cn, sn := math.Cos(aNext), math.Sin(aNext)

		pOut := mfrwVec3{R * ca, hubY + R*sa, 0}
		pInBack := mfrwVec3{innerR * ca, hubY + innerR*sa, -halfW}
		pInFront := mfrwVec3{innerR * ca, hubY + innerR*sa, halfW}
		pInBackN := mfrwVec3{innerR * cn, hubY + innerR*sn, -halfW}
		pInFrontN := mfrwVec3{innerR * cn, hubY + innerR*sn, halfW}

		// Triangular truss cross-section struts
		mfrwAddCylinderOriented(layers.rim, pInBack, pInFront, chordR*0.50, chordR*0.50, 6, 0, false, true, true)
		mfrwAddCylinderOriented(layers.rim, pInBack, pOut, chordR*0.52, chordR*0.52, 6, 0, false, true, true)
		mfrwAddCylinderOriented(layers.rim, pInFront, pOut, chordR*0.52, chordR*0.52, 6, 0, false, true, true)
		mfrwAddCylinderOriented(layers.rim, pOut, pInBackN, chordR*0.42, chordR*0.42, 6, 0, false, true, true)
		mfrwAddCylinderOriented(layers.rim, pOut, pInFrontN, chordR*0.42, chordR*0.42, 6, 0, false, true, true)

		// Twin tension cable spokes radiating from spindle to inner rim chords
		mfrwAddCylinderOriented(layers.rim, mfrwVec3{spindleR * ca, hubY + spindleR*sa, spindleBackZ * 0.4}, pInBack, cableR, cableR, 6, 0, false, true, true)
		mfrwAddCylinderOriented(layers.rim, mfrwVec3{spindleR * ca, hubY + spindleR*sa, spindleFrontZ * 0.7}, pInFront, cableR, cableR, 6, 0, false, true, true)
	}

	// Sleek panoramic ovoid glass passenger capsules mounted around the outer rim
	capScale := math.Min(1.7, math.Max(0.55, R/20.0))
	capRX := 1.15 * capScale
	capRY := 1.10 * capScale
	capRZ := 2.05 * capScale
	mountOffset := capRY * 1.15

	// Ensure lowest capsule clears Y=0
	if hubY-(R+mountOffset+capRY) < 0.15 {
		avail := hubY - R - 0.20
		if avail > 0.6 {
			ratio := avail / (mountOffset + capRY)
			capRX *= ratio
			capRY *= ratio
			capRZ *= ratio
			mountOffset *= ratio
		}
	}

	for i := 0; i < cfg.gondolas; i++ {
		a := ang0 + 2.0*math.Pi*float64(i)/float64(cfg.gondolas)
		ca, sa := math.Cos(a), math.Sin(a)
		// Capsules sit on the OUTSIDE of the rim on motorized circular mounting rings
		cx := (R + mountOffset) * ca
		cy := hubY + (R+mountOffset)*sa

		// Mounting pylon connecting outer rim chord to capsule rings
		mfrwAddCylinderOriented(layers.accent,
			mfrwVec3{R * ca, hubY + R*sa, 0},
			mfrwVec3{cx, cy, 0},
			chordR*0.65, chordR*0.55, 6, 0, false, true, true)

		// Twin circular stabilization mounting rings around the capsule
		for _, rz := range []float64{-capRZ * 0.52, capRZ * 0.52} {
			mfrwAddTorusOriented(layers.accent, mfrwVec3{cx, cy, rz}, mfrwVec3{0, 0, 1}, capRY*1.04, chordR*0.42, 16, 6)
		}

		// Panoramic ovoid glass capsule shell
		mfrwAddEllipsoid(layers.gond, cx, cy, 0, capRX, capRY, capRZ, 14, 10)

		// Dark structural floor sled & longitudinal spine bar (stays horizontal)
		mfrwAddBox(layers.accent, cx, cy-capRY*0.72, 0, capRX*1.25, capRY*0.26, capRZ*1.45)
	}
}

// mfrwBuildVintage builds an ornate Victorian brass-and-timber fairground wheel
// with decorative timber A-frame towers, wooden deck & mansard ticket kiosk,
// brass spoked wheel with ornamental inner arches, scalloped awning gondolas, and warm Edison bulbs.
func mfrwBuildVintage(cfg mfrwNormalizedOpts, rng *mfrwRNG, layers mfrwLayers) {
	R := cfg.radius
	hubY := cfg.hubHeight
	majorSegs, minorSegs, tubeSegs := mfrwWheelSegs(cfg.segments)
	ang0 := cfg.wheelAngle * math.Pi / 180.0

	halfW := math.Max(1.0, R*0.12)
	rimTubeR := math.Max(0.095, R*0.013)
	towerZ := halfW + math.Max(0.60, R*0.068)
	spreadX := math.Max(R*0.46, 3.5)
	legR := math.Max(0.18, R*0.023)

	// Ornate timber A-frame towers with brass finials
	mfrwAddTwinAFrame(layers, cfg, towerZ, spreadX, legR, tubeSegs, true, false, rng)

	// Wooden fairground boarding deck & vintage ticket kiosk
	deckH := math.Min(0.70, math.Max(0.35, (hubY-R)*0.24))
	deckW := math.Max(spreadX*1.65, 6.0)
	deckD := towerZ*2.0 + 2.3
	mfrwAddBoardingDeck(layers, deckW, deckD, deckH, true, "vintage", tubeSegs)

	// Double-rim brass wheel + decorative mid-radius brass ring
	mfrwAddDoubleRimWheel(layers, cfg, halfW, rimTubeR, 0.78, majorSegs, minorSegs, tubeSegs, false, rng)
	midR := R * 0.48
	for _, z := range []float64{-halfW * 0.72, halfW * 0.72} {
		mfrwAddTorusOriented(layers.rim, mfrwVec3{0, hubY, z}, mfrwVec3{0, 0, 1}, midR, rimTubeR*0.58, majorSegs, minorSegs)
	}

	// Ornate brass starburst hub medallion
	mfrwAddStarburstHub(layers, hubY, halfW*0.76, math.Max(R*0.22, 1.6), 16, ang0)

	// Warm Edison filament bulbs along outer rim & mid-ring
	bulbCount := cfg.spokes * 3
	if bulbCount < 24 {
		bulbCount = 24
	}
	if bulbCount > 60 {
		bulbCount = 60
	}
	mfrwAddRimBulbs(layers, cfg, R, halfW, math.Max(0.075, R*0.010), bulbCount)
	mfrwAddRimBulbs(layers, cfg, midR, halfW*0.72, math.Max(0.06, R*0.008), cfg.spokes)

	// Scalloped awning Victorian gondolas
	gw, gh, gd, drop := mfrwGondolaSize(cfg)
	if gd > halfW*1.65 {
		gd = halfW * 1.65
	}
	for i := 0; i < cfg.gondolas; i++ {
		a := ang0 + 2.0*math.Pi*float64(i)/float64(cfg.gondolas)
		px := R * math.Cos(a)
		py := hubY + R*math.Sin(a)

		// Brass pivot axle
		mfrwAddCylinderOriented(layers.rim, mfrwVec3{px, py, -halfW}, mfrwVec3{px, py, halfW}, rimTubeR*0.40, rimTubeR*0.40, 6, 0, false, true, true)

		roofY := py - drop
		tubTopY := roofY - gh*0.40
		tubH := gh * 0.60
		tubBotY := tubTopY - tubH

		// Twin ornate hanger arms
		for _, sign := range []float64{-1, 1} {
			hz := sign * gd * 0.42
			mfrwAddCylinderOriented(layers.rim, mfrwVec3{px, py, hz}, mfrwVec3{px, roofY, hz}, rimTubeR*0.25, rimTubeR*0.25, 6, 0, false, true, true)
		}

		// Classic octagonal/flared burgundy Victorian carriage tub
		tubR := math.Min(gw, gd) * 0.52
		mfrwAddCylinderOriented(layers.gond, mfrwVec3{px, tubBotY, 0}, mfrwVec3{px, tubTopY, 0}, tubR*0.82, tubR, 8, math.Pi/8.0, true, true, true)
		// Brass handrail ring around top of tub
		mfrwAddTorusOriented(layers.rim, mfrwVec3{px, tubTopY + 0.04, 0}, mfrwVec3{0, 1, 0}, tubR*0.98, rimTubeR*0.24, 12, 6)

		// Four turned brass canopy stanchions
		for k := 0; k < 4; k++ {
			ka := math.Pi*0.25 + float64(k)*math.Pi*0.5
			sx := px + tubR*0.86*math.Cos(ka)
			sz := tubR * 0.86 * math.Sin(ka)
			mfrwAddCylinderOriented(layers.rim, mfrwVec3{sx, tubTopY, sz}, mfrwVec3{sx, roofY, sz}, rimTubeR*0.22, rimTubeR*0.20, 6, 0, false, true, true)
		}

		// Scalloped Victorian awning dome + decorative valance skirt
		mfrwAddCylinderOriented(layers.accent, mfrwVec3{px, roofY, 0}, mfrwVec3{px, roofY + gh*0.26, 0}, tubR*1.16, tubR*0.22, 12, 0, false, true, true)
		// Scalloped valance drops around awning rim
		for k := 0; k < 8; k++ {
			ka := 2.0 * math.Pi * float64(k) / 8.0
			vx := px + tubR*1.10*math.Cos(ka)
			vz := tubR * 1.10 * math.Sin(ka)
			mfrwAddEllipsoid(layers.accent, vx, roofY-0.05, vz, tubR*0.22, 0.12, tubR*0.22, 6, 4)
		}
		// Brass rooftop finial
		mfrwAddEllipsoid(layers.rim, px, roofY+gh*0.30, 0, rimTubeR*0.65, rimTubeR*0.85, rimTubeR*0.65, 6, 4)
	}
}

// mfrwBuildAbandoned builds a weathered Pripyat-style rusted steel Ferris wheel
// with corroded A-frame towers, cracked concrete boarding deck, oxidized steel rims,
// faded peeling yellow Soviet gondolas with deterministically missing and tilted cars.
func mfrwBuildAbandoned(cfg mfrwNormalizedOpts, rng *mfrwRNG, layers mfrwLayers) {
	R := cfg.radius
	hubY := cfg.hubHeight
	majorSegs, minorSegs, tubeSegs := mfrwWheelSegs(cfg.segments)
	ang0 := cfg.wheelAngle * math.Pi / 180.0

	halfW := math.Max(1.05, R*0.11)
	rimTubeR := math.Max(0.10, R*0.0135)
	towerZ := halfW + math.Max(0.68, R*0.068)
	spreadX := math.Max(R*0.45, 3.8)
	legR := math.Max(0.20, R*0.023)

	// Corroded twin A-frame towers
	mfrwAddTwinAFrame(layers, cfg, towerZ, spreadX, legR, tubeSegs, false, true, rng)

	// Cracked Soviet concrete boarding platform & derelict booth
	deckH := math.Min(0.65, math.Max(0.35, (hubY-R)*0.22))
	deckW := math.Max(spreadX*1.60, 6.2)
	deckD := towerZ*2.0 + 2.2
	mfrwAddBoardingDeck(layers, deckW, deckD, deckH, true, "abandoned", tubeSegs)

	// Rusted double-rim wheel with missing braces
	mfrwAddDoubleRimWheel(layers, cfg, halfW, rimTubeR, 0.82, majorSegs, minorSegs, tubeSegs, true, rng)

	// Sparse dead/oxidized lamp housings along rim (unlit)
	for i := 0; i < cfg.spokes; i++ {
		if rng.Float64() < 0.35 {
			continue // broken/missing lamp
		}
		a := ang0 + 2.0*math.Pi*float64(i)/float64(cfg.spokes)
		bx := R * math.Cos(a)
		by := hubY + R*math.Sin(a)
		mfrwAddEllipsoid(layers.lights, bx, by, halfW+rimTubeR, rimTubeR*0.65, rimTubeR*0.65, rimTubeR*0.65, 6, 4)
	}

	// Pripyat-style faded yellow gondolas: deterministically omit 1-2 cars and tilt several others
	gw, gh, gd, drop := mfrwGondolaSize(cfg)
	if gd > halfW*1.60 {
		gd = halfW * 1.60
	}

	missingIdx := int(rng.NextUint64() % uint64(cfg.gondolas))
	missingIdx2 := -1
	if cfg.gondolas >= 10 {
		missingIdx2 = (missingIdx + cfg.gondolas/3 + 1) % cfg.gondolas
	}

	for i := 0; i < cfg.gondolas; i++ {
		a := ang0 + 2.0*math.Pi*float64(i)/float64(cfg.gondolas)
		px := R * math.Cos(a)
		py := hubY + R*math.Sin(a)

		// Rusted pivot crossbar
		mfrwAddCylinderOriented(layers.frame, mfrwVec3{px, py, -halfW}, mfrwVec3{px, py, halfW}, rimTubeR*0.42, rimTubeR*0.42, 6, 0, false, true, true)

		if i == missingIdx || i == missingIdx2 {
			// Empty dangling broken hanger yoke where gondola fell away
			mfrwAddCylinderOriented(layers.accent, mfrwVec3{px, py, -gd * 0.36}, mfrwVec3{px + 0.14, py - drop*1.15, -gd * 0.36}, rimTubeR*0.24, rimTubeR*0.20, 6, 0, false, true, true)
			continue
		}

		// Deterministic rust-seized tilt angle (some cars heavily skewed, others mildly crooked)
		tiltDeg := (rng.Float64()*2.0 - 1.0) * 6.0
		if rng.Float64() < 0.40 {
			sign := 1.0
			if rng.Float64() < 0.5 {
				sign = -1.0
			}
			tiltDeg = sign * (10.0 + rng.Float64()*14.0)
		}
		tiltRad := tiltDeg * math.Pi / 180.0

		roofY := py - drop
		tubTopY := roofY - gh*0.40
		tubH := gh * 0.56
		tubCenterY := tubTopY - tubH*0.5

		// Tilted hanger straps
		for _, sign := range []float64{-1, 1} {
			hz := sign * gd * 0.42
			mfrwAddBoxTiltedZ(layers.accent, px, py-drop*0.5, hz, rimTubeR*0.65, drop, rimTubeR*0.55, px, py, tiltRad)
		}

		// Faded yellow boxy Soviet gondola tub
		wallT := math.Max(0.06, gw*0.065)
		mfrwAddBoxTiltedZ(layers.gond, px, tubCenterY-tubH*0.42, 0, gw, tubH*0.16, gd, px, py, tiltRad)
		mfrwAddBoxTiltedZ(layers.gond, px, tubCenterY, -gd*0.5+wallT*0.5, gw, tubH, wallT, px, py, tiltRad)
		mfrwAddBoxTiltedZ(layers.gond, px, tubCenterY, gd*0.5-wallT*0.5, gw, tubH, wallT, px, py, tiltRad)
		mfrwAddBoxTiltedZ(layers.gond, px-gw*0.5+wallT*0.5, tubCenterY, 0, wallT, tubH, gd-wallT*2, px, py, tiltRad)
		mfrwAddBoxTiltedZ(layers.gond, px+gw*0.5-wallT*0.5, tubCenterY, 0, wallT, tubH, gd-wallT*2, px, py, tiltRad)

		// Rusted corner posts + weathered flat metal roof hood
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mfrwAddBoxTiltedZ(layers.accent, px+sx*(gw*0.44), (tubTopY+roofY)*0.5, sz*(gd*0.44), rimTubeR*0.45, roofY-tubTopY, rimTubeR*0.45, px, py, tiltRad)
			}
		}
		mfrwAddBoxTiltedZ(layers.accent, px, roofY+gh*0.06, 0, gw*1.08, gh*0.12, gd*1.08, px, py, tiltRad)
	}
}

// mfrwBuildCyberpunk builds a dark carbon-steel Ferris wheel ringed with glowing
// magenta/cyan neon LED strips, futuristic angled pylons, dark boardwalk deck with
// neon kiosk, and sleek lit futuristic passenger pods.
func mfrwBuildCyberpunk(cfg mfrwNormalizedOpts, rng *mfrwRNG, layers mfrwLayers) {
	R := cfg.radius
	hubY := cfg.hubHeight
	majorSegs, minorSegs, tubeSegs := mfrwWheelSegs(cfg.segments)
	ang0 := cfg.wheelAngle * math.Pi / 180.0

	halfW := math.Max(1.15, R*0.11)
	rimTubeR := math.Max(0.11, R*0.014)
	towerZ := halfW + math.Max(0.72, R*0.065)
	spreadX := math.Max(R*0.46, 4.0)
	legR := math.Max(0.24, R*0.024)

	// Futuristic dark carbon-steel twin A-frame pylons + neon LED light strips up the legs
	mfrwAddTwinAFrame(layers, cfg, towerZ, spreadX, legR, tubeSegs, false, false, rng)
	footH := math.Min(0.45, hubY*0.035)
	for _, sideZ := range []float64{-towerZ, towerZ} {
		zOff := sideZ + math.Copysign(legR*1.12, sideZ)
		mfrwAddCylinderOriented(layers.accent, mfrwVec3{-spreadX, footH + 0.3, zOff}, mfrwVec3{0, hubY - 0.3, zOff}, legR*0.22, legR*0.18, 6, 0, false, true, true)
		mfrwAddCylinderOriented(layers.lights, mfrwVec3{spreadX, footH + 0.3, zOff}, mfrwVec3{0, hubY - 0.3, zOff}, legR*0.22, legR*0.18, 6, 0, false, true, true)
	}

	// Dark metallic/concrete boardwalk deck & neon ticket kiosk
	deckH := math.Min(0.75, math.Max(0.38, (hubY-R)*0.22))
	deckW := math.Max(spreadX*1.70, 6.8)
	deckD := towerZ*2.0 + 2.6
	mfrwAddBoardingDeck(layers, deckW, deckD, deckH, true, "cyberpunk", tubeSegs)

	// Neon deck edge trim strip
	mfrwAddBox(layers.accent, 0, deckH-0.04, deckD*0.5+0.02, deckW*0.98, 0.08, 0.05)

	// Dark carbon-steel spoked double-rim wheel
	mfrwAddDoubleRimWheel(layers, cfg, halfW, rimTubeR, 0.82, majorSegs, minorSegs, tubeSegs, false, rng)

	// Continuous glowing magenta neon LED rings on both outer rims + cyan neon rings on inner rims
	for _, sign := range []float64{-1, 1} {
		zOuter := sign * (halfW + rimTubeR*1.15)
		zInner := sign * (halfW + rimTubeR*0.85)
		mfrwAddTorusOriented(layers.lights, mfrwVec3{0, hubY, zOuter}, mfrwVec3{0, 0, 1}, R, rimTubeR*0.52, majorSegs, 6)
		mfrwAddTorusOriented(layers.accent, mfrwVec3{0, hubY, zInner}, mfrwVec3{0, 0, 1}, R*0.82, rimTubeR*0.42, majorSegs, 6)
		// Glowing holo hub rings
		hubR := math.Max(R*0.16, 1.3)
		mfrwAddTorusOriented(layers.lights, mfrwVec3{0, hubY, sign * (halfW * 0.78)}, mfrwVec3{0, 0, 1}, hubR, rimTubeR*0.55, cfg.segments*2, 6)
		mfrwAddTorusOriented(layers.accent, mfrwVec3{0, hubY, sign * (halfW * 0.84)}, mfrwVec3{0, 0, 1}, hubR*0.55, rimTubeR*0.45, cfg.segments*2, 6)
	}

	// Sleek futuristic lit passenger pods
	gw, gh, gd, drop := mfrwGondolaSize(cfg)
	if gd > halfW*1.65 {
		gd = halfW * 1.65
	}
	for i := 0; i < cfg.gondolas; i++ {
		a := ang0 + 2.0*math.Pi*float64(i)/float64(cfg.gondolas)
		px := R * math.Cos(a)
		py := hubY + R*math.Sin(a)

		// Pivot crossbar
		mfrwAddCylinderOriented(layers.frame, mfrwVec3{px, py, -halfW}, mfrwVec3{px, py, halfW}, rimTubeR*0.44, rimTubeR*0.44, 6, 0, false, true, true)

		podTopY := py - drop
		podCenterY := podTopY - gh*0.5

		// Twin sleek hanger blades
		for _, sign := range []float64{-1, 1} {
			mfrwAddBox(layers.frame, px, py-drop*0.5, sign*gd*0.38, rimTubeR*0.9, drop, rimTubeR*0.5)
		}

		// Sleek beveled dark pod chassis (main body + tapered lower/upper hull)
		mfrwAddBox(layers.gond, px, podCenterY, 0, gw, gh*0.56, gd)
		mfrwAddBox(layers.gond, px, podCenterY-gh*0.36, 0, gw*0.80, gh*0.18, gd*0.82)
		mfrwAddBox(layers.gond, px, podCenterY+gh*0.36, 0, gw*0.84, gh*0.18, gd*0.84)

		// Alternating cyan / magenta glowing neon window visor band & under-glow trim
		visorMesh := layers.accent
		trimMesh := layers.lights
		if i%2 == 1 {
			visorMesh = layers.lights
			trimMesh = layers.accent
		}
		mfrwAddBox(visorMesh, px, podCenterY+gh*0.06, 0, gw+0.04, gh*0.20, gd+0.04)
		mfrwAddBox(trimMesh, px, podCenterY-gh*0.46, 0, gw*0.72, gh*0.06, gd*0.72)
	}
}

// ============================================================================
// Math, PRNG, Color & Atomic Write Helpers
// ============================================================================

func mfrwTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mfrwNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mfrwNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mfrwRNG struct {
	state uint64
}

func mfrwNewRNG(seed int64) *mfrwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfrwRNG{state: s}
}

func (r *mfrwRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfrwRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mfrwCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfrwCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfrwCleanZero(v[0]), mfrwCleanZero(v[1]), mfrwCleanZero(v[2])}
}

func mfrwIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfrwParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mfrwSRGBToLinear(float64(r) / 255.0),
		mfrwSRGBToLinear(float64(g) / 255.0),
		mfrwSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mfrwSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mfrwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshferriswheel-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
