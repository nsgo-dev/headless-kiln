package authormeshhydrant

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mhrpDefaultPreset   = "concert"
	mhrpDefaultSegments = 16
	mhrpDefaultSeed     = int64(1)

	mhrpMinSegments = 6
	mhrpMaxSegments = 64
	mhrpMinStrings  = 4
	mhrpMaxStrings  = 64
	mhrpMaxPedals   = 9
)

// MeshHarpOptions configures BuildMeshHarp and WriteMeshHarpGLB.
type MeshHarpOptions struct {
	Preset          string
	Height          float64
	Width           float64
	Depth           float64
	Strings         int
	Pedals          int
	Segments        int
	Seed            int64
	WoodColor       string
	GoldColor       string
	StringColor     string
	SoundboardColor string
	GlowColor       string
}

// DefaultMeshHarpOptions returns the default procedural harp generator options.
func DefaultMeshHarpOptions() MeshHarpOptions {
	return MeshHarpOptions{
		Preset:   mhrpDefaultPreset,
		Height:   0,
		Width:    0,
		Depth:    0,
		Strings:  0,
		Pedals:   -1,
		Segments: mhrpDefaultSegments,
		Seed:     mhrpDefaultSeed,
	}
}

// MeshHarpReport summarizes a BuildMeshHarp or WriteMeshHarpGLB run.
type MeshHarpReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Height    float64    `json:"height"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Strings   int        `json:"strings"`
	Pedals    int        `json:"pedals"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhrpPresetSpec struct {
	height          float64
	width           float64
	depth           float64
	strings         int
	pedals          int
	woodColor       string
	goldColor       string
	stringColor     string
	soundboardColor string
	glowColor       string
	frameRough      float32
	frameMetal      float32
	goldRough       float32
	goldMetal       float32
	soundRough      float32
	soundMetal      float32
	hardRough       float32
	hardMetal       float32
	stringRough     float32
	stringMetal     float32
	stringEmissive  float32
	glowEmissive    float32
}

func mhrpPresetDefaults(preset string) (mhrpPresetSpec, bool) {
	switch preset {
	case "concert":
		return mhrpPresetSpec{
			height:          1.85,
			width:           0.95,
			depth:           0.46,
			strings:         32,
			pedals:          7,
			woodColor:       "#4a2818",
			goldColor:       "#d8ad46",
			stringColor:     "#e6e2d6",
			soundboardColor: "#d9b47c",
			glowColor:       "#ffe6a0",
			frameRough:      0.34,
			frameMetal:      0.10,
			goldRough:       0.22,
			goldMetal:       0.92,
			soundRough:      0.42,
			soundMetal:      0.04,
			hardRough:       0.24,
			hardMetal:       0.90,
			stringRough:     0.28,
			stringMetal:     0.65,
			stringEmissive:  0.0,
			glowEmissive:    0.0,
		}, true
	case "celtic":
		return mhrpPresetSpec{
			height:          1.10,
			width:           0.62,
			depth:           0.32,
			strings:         22,
			pedals:          0,
			woodColor:       "#5c361e",
			goldColor:       "#c99b3b",
			stringColor:     "#e8e0cf",
			soundboardColor: "#d8b37b",
			glowColor:       "#ffd27a",
			frameRough:      0.46,
			frameMetal:      0.05,
			goldRough:       0.28,
			goldMetal:       0.84,
			soundRough:      0.44,
			soundMetal:      0.04,
			hardRough:       0.26,
			hardMetal:       0.88,
			stringRough:     0.32,
			stringMetal:     0.45,
			stringEmissive:  0.0,
			glowEmissive:    0.0,
		}, true
	case "lyre":
		return mhrpPresetSpec{
			height:          0.55,
			width:           0.38,
			depth:           0.14,
			strings:         8,
			pedals:          0,
			woodColor:       "#6c3f22",
			goldColor:       "#dfb44a",
			stringColor:     "#ece2cc",
			soundboardColor: "#d7b47e",
			glowColor:       "#ffe49c",
			frameRough:      0.42,
			frameMetal:      0.08,
			goldRough:       0.22,
			goldMetal:       0.90,
			soundRough:      0.45,
			soundMetal:      0.04,
			hardRough:       0.26,
			hardMetal:       0.88,
			stringRough:     0.30,
			stringMetal:     0.55,
			stringEmissive:  0.0,
			glowEmissive:    0.0,
		}, true
	case "elven":
		return mhrpPresetSpec{
			height:          1.65,
			width:           0.88,
			depth:           0.36,
			strings:         26,
			pedals:          0,
			woodColor:       "#cfd6de",
			goldColor:       "#e8dec2",
			stringColor:     "#aef4ff",
			soundboardColor: "#eef2f6",
			glowColor:       "#5ae8ff",
			frameRough:      0.22,
			frameMetal:      0.88,
			goldRough:       0.24,
			goldMetal:       0.82,
			soundRough:      0.28,
			soundMetal:      0.18,
			hardRough:       0.20,
			hardMetal:       0.92,
			stringRough:     0.18,
			stringMetal:     0.20,
			stringEmissive:  1.4,
			glowEmissive:    2.2,
		}, true
	case "laser":
		return mhrpPresetSpec{
			height:          1.50,
			width:           1.10,
			depth:           0.32,
			strings:         12,
			pedals:          0,
			woodColor:       "#191c22",
			goldColor:       "#4c5664",
			stringColor:     "#5effb4",
			soundboardColor: "#262c36",
			glowColor:       "#24ff9c",
			frameRough:      0.58,
			frameMetal:      0.35,
			goldRough:       0.28,
			goldMetal:       0.85,
			soundRough:      0.32,
			soundMetal:      0.50,
			hardRough:       0.24,
			hardMetal:       0.90,
			stringRough:     0.12,
			stringMetal:     0.05,
			stringEmissive:  2.8,
			glowEmissive:    3.2,
		}, true
	default:
		return mhrpPresetSpec{}, false
	}
}

type mhrpNormalizedOpts struct {
	preset          string
	spec            mhrpPresetSpec
	height          float64
	width           float64
	depth           float64
	strings         int
	pedals          int
	segments        int
	seed            int64
	woodColor       [3]float64
	goldColor       [3]float64
	stringColor     [3]float64
	soundboardColor [3]float64
	glowColor       [3]float64
	glowOverride    bool
}

func mhrpNormalizeOptions(opts MeshHarpOptions) (mhrpNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mhrpDefaultPreset
	}
	spec, ok := mhrpPresetDefaults(preset)
	if !ok {
		return mhrpNormalizedOpts{}, fmt.Errorf("gen mesh harp: unsupported preset %q (want concert, celtic, lyre, elven, or laser)", opts.Preset)
	}

	if !mhrpIsFinite(opts.Height) || opts.Height < 0 {
		return mhrpNormalizedOpts{}, fmt.Errorf("gen mesh harp: height must be finite and >= 0, got %v", opts.Height)
	}
	height := opts.Height
	if height == 0 {
		height = spec.height
	}

	if !mhrpIsFinite(opts.Width) || opts.Width < 0 {
		return mhrpNormalizedOpts{}, fmt.Errorf("gen mesh harp: width must be finite and >= 0, got %v", opts.Width)
	}
	width := opts.Width
	if width == 0 {
		width = spec.width * (height / spec.height)
	}

	if !mhrpIsFinite(opts.Depth) || opts.Depth < 0 {
		return mhrpNormalizedOpts{}, fmt.Errorf("gen mesh harp: depth must be finite and >= 0, got %v", opts.Depth)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = spec.depth * (height / spec.height)
	}

	numStrings := opts.Strings
	if numStrings == 0 {
		numStrings = spec.strings
	}
	if numStrings < mhrpMinStrings || numStrings > mhrpMaxStrings {
		return mhrpNormalizedOpts{}, fmt.Errorf("gen mesh harp: strings must be in [%d, %d], got %d", mhrpMinStrings, mhrpMaxStrings, numStrings)
	}

	pedals := opts.Pedals
	if pedals == -1 {
		pedals = spec.pedals
	}
	if pedals < 0 || pedals > mhrpMaxPedals {
		return mhrpNormalizedOpts{}, fmt.Errorf("gen mesh harp: pedals must be in [0, %d], got %d", mhrpMaxPedals, pedals)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mhrpDefaultSegments
	}
	if segments < mhrpMinSegments || segments > mhrpMaxSegments {
		return mhrpNormalizedOpts{}, fmt.Errorf("gen mesh harp: segments must be in [%d, %d], got %d", mhrpMinSegments, mhrpMaxSegments, segments)
	}

	parseOrDefault := func(raw, fallback, label string) ([3]float64, bool, error) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			c, err := mhrpParseHexRGBLinear(fallback)
			return c, false, err
		}
		c, err := mhrpParseHexRGBLinear(trimmed)
		if err != nil {
			return [3]float64{}, false, diag.Usagef("-%s: %v", label, err)
		}
		return c, true, nil
	}

	woodColor, _, err := parseOrDefault(opts.WoodColor, spec.woodColor, "wood-color")
	if err != nil {
		return mhrpNormalizedOpts{}, err
	}
	goldColor, _, err := parseOrDefault(opts.GoldColor, spec.goldColor, "gold-color")
	if err != nil {
		return mhrpNormalizedOpts{}, err
	}
	stringColor, _, err := parseOrDefault(opts.StringColor, spec.stringColor, "string-color")
	if err != nil {
		return mhrpNormalizedOpts{}, err
	}
	soundboardColor, _, err := parseOrDefault(opts.SoundboardColor, spec.soundboardColor, "soundboard-color")
	if err != nil {
		return mhrpNormalizedOpts{}, err
	}
	glowColor, glowOverride, err := parseOrDefault(opts.GlowColor, spec.glowColor, "glow-color")
	if err != nil {
		return mhrpNormalizedOpts{}, err
	}

	return mhrpNormalizedOpts{
		preset:          preset,
		spec:            spec,
		height:          height,
		width:           width,
		depth:           depth,
		strings:         numStrings,
		pedals:          pedals,
		segments:        segments,
		seed:            opts.Seed,
		woodColor:       woodColor,
		goldColor:       goldColor,
		stringColor:     stringColor,
		soundboardColor: soundboardColor,
		glowColor:       glowColor,
		glowOverride:    glowOverride,
	}, nil
}

type mhrpSlot int

const (
	mhrpSlotFrame mhrpSlot = iota
	mhrpSlotGold
	mhrpSlotSoundboard
	mhrpSlotHardware
	mhrpSlotStrings
	mhrpSlotGlow
	mhrpSlotCount
)

type mhrpBuilder struct {
	slots [mhrpSlotCount]*mhrpSubmesh
}

func mhrpNewBuilder() *mhrpBuilder {
	b := &mhrpBuilder{}
	for i := range b.slots {
		b.slots[i] = &mhrpSubmesh{}
	}
	return b
}

// BuildMeshHarp constructs a deterministic procedural harp or lyre musical prop model.
func BuildMeshHarp(opts MeshHarpOptions) (*scenemodel.Built, MeshHarpReport, error) {
	cfg, err := mhrpNormalizeOptions(opts)
	if err != nil {
		return nil, MeshHarpReport{}, err
	}

	b := mhrpNewBuilder()
	rng := mhrpNewRNG(cfg.seed)

	switch cfg.preset {
	case "concert":
		mhrpBuildConcert(cfg, rng, b)
	case "celtic":
		mhrpBuildCeltic(cfg, rng, b)
	case "lyre":
		mhrpBuildLyre(cfg, rng, b)
	case "elven":
		mhrpBuildElven(cfg, rng, b)
	case "laser":
		mhrpBuildLaser(cfg, rng, b)
	}

	stringEmissiveScale := cfg.spec.stringEmissive
	if cfg.glowOverride && stringEmissiveScale == 0 {
		stringEmissiveScale = 0.65
	}

	brassLin := [3]float64{
		mhrpSRGBToLinear(0.84),
		mhrpSRGBToLinear(0.69),
		mhrpSRGBToLinear(0.30),
	}
	if cfg.preset == "elven" {
		brassLin = cfg.goldColor
	} else if cfg.preset == "laser" {
		brassLin = [3]float64{
			mhrpSRGBToLinear(0.45),
			mhrpSRGBToLinear(0.50),
			mhrpSRGBToLinear(0.58),
		}
	}

	slotMats := [mhrpSlotCount]scenemodel.Material{
		mhrpSlotFrame: {
			Name:        "harp_frame",
			DoubleSided: true,
			BaseColor: math3d.Vec4{
				X: float32(cfg.woodColor[0]),
				Y: float32(cfg.woodColor[1]),
				Z: float32(cfg.woodColor[2]),
				W: 1.0,
			},
			Roughness: cfg.spec.frameRough,
			Metallic:  cfg.spec.frameMetal,
		},
		mhrpSlotGold: {
			Name: "harp_gold",
			BaseColor: math3d.Vec4{
				X: float32(cfg.goldColor[0]),
				Y: float32(cfg.goldColor[1]),
				Z: float32(cfg.goldColor[2]),
				W: 1.0,
			},
			Roughness: cfg.spec.goldRough,
			Metallic:  cfg.spec.goldMetal,
		},
		mhrpSlotSoundboard: {
			Name:        "harp_soundboard",
			DoubleSided: true,
			BaseColor: math3d.Vec4{
				X: float32(cfg.soundboardColor[0]),
				Y: float32(cfg.soundboardColor[1]),
				Z: float32(cfg.soundboardColor[2]),
				W: 1.0,
			},
			Roughness: cfg.spec.soundRough,
			Metallic:  cfg.spec.soundMetal,
		},
		mhrpSlotHardware: {
			Name: "harp_hardware",
			BaseColor: math3d.Vec4{
				X: float32(brassLin[0]),
				Y: float32(brassLin[1]),
				Z: float32(brassLin[2]),
				W: 1.0,
			},
			Roughness: cfg.spec.hardRough,
			Metallic:  cfg.spec.hardMetal,
		},
		mhrpSlotStrings: {
			Name: "harp_strings",
			BaseColor: math3d.Vec4{
				X: float32(cfg.stringColor[0]),
				Y: float32(cfg.stringColor[1]),
				Z: float32(cfg.stringColor[2]),
				W: 1.0,
			},
			Roughness: cfg.spec.stringRough,
			Metallic:  cfg.spec.stringMetal,
			Emissive: math3d.Vec3{
				X: float32(cfg.glowColor[0]) * stringEmissiveScale,
				Y: float32(cfg.glowColor[1]) * stringEmissiveScale,
				Z: float32(cfg.glowColor[2]) * stringEmissiveScale,
			},
		},
		mhrpSlotGlow: {
			Name: "harp_glow",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glowColor[0]),
				Y: float32(cfg.glowColor[1]),
				Z: float32(cfg.glowColor[2]),
				W: 1.0,
			},
			Roughness: 0.14,
			Metallic:  0.05,
			Emissive: math3d.Vec3{
				X: float32(cfg.glowColor[0]) * cfg.spec.glowEmissive,
				Y: float32(cfg.glowColor[1]) * cfg.spec.glowEmissive,
				Z: float32(cfg.glowColor[2]) * cfg.spec.glowEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, mhrpSlotCount)
	matNames := make([]string, 0, mhrpSlotCount)
	for s := mhrpSlot(0); s < mhrpSlotCount; s++ {
		sub := b.slots[s]
		if len(sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.WithArea(sub.positions, sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   slotMats[s],
		})
		matNames = append(matNames, slotMats[s].Name)
	}

	nodeName := "harp_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshHarpReport{}, fmt.Errorf("gen mesh harp: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := MeshHarpReport{
		Preset:    cfg.preset,
		Height:    cfg.height,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Strings:   cfg.strings,
		Pedals:    cfg.pedals,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mhrpCleanVec3(bMin),
		BoundsMax: mhrpCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshHarpGLB generates a procedural harp prop and writes it atomically to outPath.
func WriteMeshHarpGLB(outPath string, opts MeshHarpOptions) (MeshHarpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHarpReport{}, errors.New("gen mesh harp: output path is required")
	}

	built, rep, err := BuildMeshHarp(opts)
	if err != nil {
		return MeshHarpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHarpReport{}, fmt.Errorf("gen mesh harp: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHarpReport{}, fmt.Errorf("gen mesh harp: mkdir: %w", err)
	}
	if err := mhrpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHarpReport{}, fmt.Errorf("gen mesh harp: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mhrpSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mhrpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhrpSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mhrpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhrpSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mhrpSubmesh) AddFlatQuad(a, b, c, d mhrpVec3) {
	nx, ny, nz := mhrpTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	va := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	vb := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, 1, 0)
	vc := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, 1, 1)
	vd := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, 1)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

type mhrpVec3 struct {
	x, y, z float64
}

func mhrpAdd(a, b mhrpVec3) mhrpVec3 { return mhrpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mhrpSub(a, b mhrpVec3) mhrpVec3 { return mhrpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mhrpScale(a mhrpVec3, s float64) mhrpVec3 { return mhrpVec3{a.x * s, a.y * s, a.z * s} }

func mhrpLerp(a, b mhrpVec3, t float64) mhrpVec3 {
	return mhrpVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mhrpCross(a, b mhrpVec3) mhrpVec3 {
	return mhrpVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mhrpDot(a, b mhrpVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mhrpUnit(a mhrpVec3) mhrpVec3 {
	nx, ny, nz := mhrpNormalize3(a.x, a.y, a.z)
	return mhrpVec3{nx, ny, nz}
}

func mhrpOrthoBasis(axis mhrpVec3) (mhrpVec3, mhrpVec3, mhrpVec3) {
	w := mhrpUnit(axis)
	ref := mhrpVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mhrpVec3{1, 0, 0}
	}
	u := mhrpUnit(mhrpCross(ref, w))
	v := mhrpUnit(mhrpCross(w, u))
	return u, v, w
}

type mhrpProfilePt struct {
	y      float64
	r      float64
	fluted bool
}

// mhrpAddLathe revolves a vertical profile around a vertical axis passing through (cx, *, cz).
func mhrpAddLathe(m *mhrpSubmesh, cx, cz float64, pts []mhrpProfilePt, segments int, fluteCount int, fluteAmp float64, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}

	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		dy := pts[i].y - pts[i-1].y
		dr := pts[i].r - pts[i-1].r
		totalArc += math.Hypot(dy, dr)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	evalRadius := func(pt mhrpProfilePt, theta float64) float64 {
		r := pt.r
		if pt.fluted && fluteCount > 0 && fluteAmp != 0 {
			r += fluteAmp * math.Cos(float64(fluteCount)*theta)
		}
		if r < 0 {
			r = 0
		}
		return r
	}

	for i := 0; i < len(pts)-1; i++ {
		p0 := pts[i]
		p1 := pts[i+1]
		dy := p1.y - p0.y
		dr := p1.r - p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < segments; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segments)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			r00 := evalRadius(p0, t0)
			r01 := evalRadius(p0, t1)
			r10 := evalRadius(p1, t0)
			r11 := evalRadius(p1, t1)

			n0x, n0y, n0z := nr*c0, ny, nr*s0
			n1x, n1y, n1z := nr*c1, ny, nr*s1
			if (p0.fluted || p1.fluted) && fluteCount > 0 && fluteAmp != 0 {
				d0 := -float64(fluteCount) * fluteAmp * math.Sin(float64(fluteCount)*t0)
				d1 := -float64(fluteCount) * fluteAmp * math.Sin(float64(fluteCount)*t1)
				if r00 > 1e-6 {
					tang := d0 / r00
					n0x, n0y, n0z = mhrpNormalize3(nr*c0+tang*s0, ny, nr*s0-tang*c0)
				}
				if r01 > 1e-6 {
					tang := d1 / r01
					n1x, n1y, n1z = mhrpNormalize3(nr*c1+tang*s1, ny, nr*s1-tang*c1)
				}
			}

			va := m.AddVertex(cx+r00*c0, p0.y, cz+r00*s0, n0x, n0y, n0z, u0, vCoords[i])
			vb := m.AddVertex(cx+r01*c1, p0.y, cz+r01*s1, n1x, n1y, n1z, u1, vCoords[i])
			vc := m.AddVertex(cx+r11*c1, p1.y, cz+r11*s1, n1x, n1y, n1z, u1, vCoords[i+1])
			vd := m.AddVertex(cx+r10*c0, p1.y, cz+r10*s0, n0x, n0y, n0z, u0, vCoords[i+1])

			if r00 > 1e-8 || r01 > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if r10 > 1e-8 || r11 > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			r := evalRadius(pts[0], t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r*c, y0, cz+r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			r := evalRadius(last, t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r*c, y1, cz+r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mhrpAddCylinder adds an oriented cylinder/frustum from p0 to p1.
func mhrpAddCylinder(m *mhrpSubmesh, p0, p1 mhrpVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mhrpSub(p1, p0)
	length := math.Sqrt(mhrpDot(axis, axis))
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mhrpOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mhrpVec3, rad, angle float64) mhrpVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mhrpAdd(base, mhrpAdd(mhrpScale(uAxis, rad*c), mhrpScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mhrpVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mhrpAdd(mhrpScale(uAxis, c), mhrpScale(vAxis, s))
		return mhrpUnit(mhrpAdd(mhrpScale(radDir, nr), mhrpScale(wAxis, nw)))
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
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mhrpScale(wAxis, -1)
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

// mhrpAddRibbonTube sweeps an elliptical cross-section (in-plane radius rx, Z-depth radius rz)
// along a planar XY curve (with optional Z offset) using stable XY-plane frames.
func mhrpAddRibbonTube(m *mhrpSubmesh, pts []mhrpVec3, rInPlane, rZ []float64, sides int, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || sides < 4 {
		return
	}

	// Compute tangents and stable normals (in XY plane perpendicular to tangent, and +Z).
	tangents := make([]mhrpVec3, n)
	inPlaneN := make([]mhrpVec3, n)
	zAxis := mhrpVec3{0, 0, 1}
	vCoords := make([]float64, n)
	totalLen := 0.0
	for i := 0; i < n; i++ {
		var t mhrpVec3
		switch {
		case i == 0:
			t = mhrpSub(pts[1], pts[0])
		case i == n-1:
			t = mhrpSub(pts[n-1], pts[n-2])
		default:
			t = mhrpSub(pts[i+1], pts[i-1])
		}
		t = mhrpUnit(t)
		tangents[i] = t
		// Cross(zAxis, t) lies in the XY plane perpendicular to tangent.
		inN := mhrpCross(zAxis, t)
		if math.Sqrt(mhrpDot(inN, inN)) < 1e-6 {
			inN = mhrpVec3{1, 0, 0}
		}
		inPlaneN[i] = mhrpUnit(inN)
		if i > 0 {
			d := mhrpSub(pts[i], pts[i-1])
			totalLen += math.Sqrt(mhrpDot(d, d))
			vCoords[i] = totalLen
		}
	}
	if totalLen < 1e-9 {
		totalLen = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalLen
	}

	ringPtNorm := func(idx int, angle float64) (mhrpVec3, mhrpVec3) {
		ca, sa := math.Cos(angle), math.Sin(angle)
		rx := rInPlane[idx]
		rz := rZ[idx]
		bAxis := mhrpUnit(mhrpCross(tangents[idx], inPlaneN[idx]))
		p := mhrpAdd(pts[idx], mhrpAdd(mhrpScale(inPlaneN[idx], rx*ca), mhrpScale(bAxis, rz*sa)))
		// Elliptical outward normal.
		nx := ca / math.Max(rx, 1e-6)
		nz := sa / math.Max(rz, 1e-6)
		nrm := mhrpUnit(mhrpAdd(mhrpScale(inPlaneN[idx], nx), mhrpScale(bAxis, nz)))
		return p, nrm
	}

	for i := 0; i < n-1; i++ {
		for s := 0; s < sides; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(sides)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
			u0 := float64(s) / float64(sides)
			u1 := float64(s+1) / float64(sides)

			p00, n00 := ringPtNorm(i, a0)
			p01, n01 := ringPtNorm(i, a1)
			p11, n11 := ringPtNorm(i+1, a1)
			p10, n10 := ringPtNorm(i+1, a0)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, vCoords[i])
			vb := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u1, vCoords[i])
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, vCoords[i+1])
			vd := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u0, vCoords[i+1])

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && rInPlane[0] > 1e-6 && rZ[0] > 1e-6 {
		nStart := mhrpScale(tangents[0], -1)
		center := m.AddVertex(pts[0].x, pts[0].y, pts[0].z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			pt, _ := ringPtNorm(0, a)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && rInPlane[n-1] > 1e-6 && rZ[n-1] > 1e-6 {
		nEnd := tangents[n-1]
		center := m.AddVertex(pts[n-1].x, pts[n-1].y, pts[n-1].z, nEnd.x, nEnd.y, nEnd.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			pt, _ := ringPtNorm(n-1, a)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nEnd.x, nEnd.y, nEnd.z, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mhrpAddTorus builds a closed torus centered at center with normal along axis.
func mhrpAddTorus(m *mhrpSubmesh, center, axis mhrpVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mhrpOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mhrpVec3, mhrpVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mhrpAdd(mhrpScale(uAxis, ca), mhrpScale(vAxis, sa))
		n := mhrpUnit(mhrpAdd(mhrpScale(radDir, cb), mhrpScale(wAxis, sb)))
		p := mhrpAdd(center, mhrpAdd(mhrpScale(radDir, majorR+minorR*cb), mhrpScale(wAxis, minorR*sb)))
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

// mhrpAddEllipsoid builds an ellipsoid centered at center with semi-axes (rx, ry, rz).
func mhrpAddEllipsoid(m *mhrpSubmesh, center mhrpVec3, rx, ry, rz float64, segs, rings int) {
	if segs < 6 || rings < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	ptNorm := func(phi, theta float64) (mhrpVec3, mhrpVec3) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := mhrpVec3{
			x: center.x + rx*sp*ct,
			y: center.y + ry*cp,
			z: center.z + rz*sp*st,
		}
		n := mhrpUnit(mhrpVec3{
			x: sp * ct / rx,
			y: cp / ry,
			z: sp * st / rz,
		})
		return p, n
	}

	for r := 0; r < rings; r++ {
		phi0 := math.Pi * float64(r) / float64(rings)
		phi1 := math.Pi * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00, n00 := ptNorm(phi0, t0)
			p01, n01 := ptNorm(phi0, t1)
			p11, n11 := ptNorm(phi1, t1)
			p10, n10 := ptNorm(phi1, t0)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u0, v1)

			if r > 0 {
				m.AddTri(va, vb, vc)
			}
			if r < rings-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// mhrpAddBox adds an axis-aligned or yaw-rotated rectangular box centered at center with full extents (sx, sy, sz).
func mhrpAddBox(m *mhrpSubmesh, center mhrpVec3, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cy, syw := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) mhrpVec3 {
		return mhrpVec3{
			x: center.x + lx*cy - lz*syw,
			y: center.y + ly,
			z: center.z + lx*syw + lz*cy,
		}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(+hx, -hy, -hz)
	p110 := xf(+hx, +hy, -hz)
	p010 := xf(-hx, +hy, -hz)
	p001 := xf(-hx, -hy, +hz)
	p101 := xf(+hx, -hy, +hz)
	p111 := xf(+hx, +hy, +hz)
	p011 := xf(-hx, +hy, +hz)

	// Outward CCW faces.
	m.AddFlatQuad(p001, p101, p111, p011) // +Z
	m.AddFlatQuad(p100, p000, p010, p110) // -Z
	m.AddFlatQuad(p101, p100, p110, p111) // +X
	m.AddFlatQuad(p000, p001, p011, p010) // -X
	m.AddFlatQuad(p011, p111, p110, p010) // +Y
	m.AddFlatQuad(p000, p100, p101, p001) // -Y
}

// mhrpAddTaperedSoundbox builds a slanted trapezoidal resonator box between p0 (bottom) and p1 (top).
// The front soundboard face faces toward the strings (in-plane normal pointing -X/+Y).
func mhrpAddTaperedSoundbox(body, board, hardware *mhrpSubmesh, p0, p1 mhrpVec3, thick0, zW0, thick1, zW1 float64) {
	axis := mhrpUnit(mhrpSub(p1, p0))
	// Normal pointing toward the strings (upper-left in XY plane).
	frontN := mhrpUnit(mhrpCross(mhrpVec3{0, 0, 1}, axis))
	if frontN.x > 0 {
		frontN = mhrpScale(frontN, -1)
	}
	zN := mhrpVec3{0, 0, 1}

	// Build 8 corners of the tapered soundbox shell.
	mkRing := func(c mhrpVec3, thick, zw float64) [4]mhrpVec3 {
		// 0: front-left (-Z), 1: front-right (+Z), 2: back-right (+Z), 3: back-left (-Z)
		fOff := mhrpScale(frontN, thick*0.25)
		bOff := mhrpScale(frontN, -thick*0.75)
		zPos := mhrpScale(zN, zw*0.5)
		zNeg := mhrpScale(zN, -zw*0.5)
		// Slightly narrower back for rounded-back feel.
		zPosB := mhrpScale(zN, zw*0.36)
		zNegB := mhrpScale(zN, -zw*0.36)
		return [4]mhrpVec3{
			mhrpAdd(mhrpAdd(c, fOff), zNeg),
			mhrpAdd(mhrpAdd(c, fOff), zPos),
			mhrpAdd(mhrpAdd(c, bOff), zPosB),
			mhrpAdd(mhrpAdd(c, bOff), zNegB),
		}
	}

	b0 := mkRing(p0, thick0, zW0)
	b1 := mkRing(p1, thick1, zW1)

	// Side and back panels on body material.
	body.AddFlatQuad(b0[1], b0[2], b1[2], b1[1]) // +Z side
	body.AddFlatQuad(b0[2], b0[3], b1[3], b1[2]) // back
	body.AddFlatQuad(b0[3], b0[0], b1[0], b1[3]) // -Z side
	// Bottom & top end caps.
	body.AddFlatQuad(b0[0], b0[3], b0[2], b0[1])
	body.AddFlatQuad(b1[0], b1[1], b1[2], b1[3])

	// Front spruce soundboard panel slightly proud of the shell.
	lift := mhrpScale(frontN, thick0*0.06)
	sb00 := mhrpAdd(b0[0], lift)
	sb01 := mhrpAdd(b0[1], lift)
	sb11 := mhrpAdd(b1[1], lift)
	sb10 := mhrpAdd(b1[0], lift)
	board.AddFlatQuad(sb00, sb01, sb11, sb10)

	// Central string-rib strip along the soundboard centerline.
	if hardware != nil {
		ribP0 := mhrpAdd(mhrpLerp(sb00, sb01, 0.5), mhrpScale(frontN, thick0*0.04))
		ribP1 := mhrpAdd(mhrpLerp(sb10, sb11, 0.5), mhrpScale(frontN, thick1*0.04))
		mhrpAddCylinder(hardware, ribP0, ribP1, zW0*0.055, zW1*0.045, 6, 0, true, true, true)
	}
}

// mhrpAddFootPedals adds hinged brass foot pedals radially around the lower pedestal base.
func mhrpAddFootPedals(hardware *mhrpSubmesh, pedals int, baseCenter mhrpVec3, baseR, H float64, rng *mhrpRNG) {
	if pedals <= 0 {
		return
	}
	// Concert harp pedals span from -135 deg to +135 deg around the rear (+X) and sides.
	startAngle := -math.Pi * 0.62
	endAngle := math.Pi * 0.62
	for i := 0; i < pedals; i++ {
		t := 0.5
		if pedals > 1 {
			t = float64(i) / float64(pedals-1)
		}
		ang := startAngle + (endAngle-startAngle)*t
		// Small deterministic height stagger (natural/flat/sharp positions).
		notch := (float64(i%3) - 1.0) * 0.005 * H
		jitter := (rng.Float64() - 0.5) * 0.003 * H
		py := baseCenter.y + 0.038*H + notch + jitter
		if py < 0.018*H {
			py = 0.018 * H
		}
		dir := mhrpVec3{math.Cos(ang), 0, math.Sin(ang)}
		pStart := mhrpAdd(mhrpVec3{baseCenter.x, py, baseCenter.z}, mhrpScale(dir, baseR*0.72))
		pEnd := mhrpAdd(mhrpVec3{baseCenter.x, py - 0.008*H, baseCenter.z}, mhrpScale(dir, baseR*1.28))
		mhrpAddCylinder(hardware, pStart, pEnd, 0.007*H, 0.006*H, 6, 0, true, true, true)
		// Foot pad at pedal tip.
		padCenter := mhrpAdd(pEnd, mhrpScale(dir, 0.012*H))
		mhrpAddBox(hardware, padCenter, 0.036*H, 0.010*H, 0.022*H, -ang)
	}
}

// mhrpEvalCubic evaluates a 3D cubic Bezier curve at t in [0, 1].
func mhrpEvalCubic(p0, p1, p2, p3 mhrpVec3, t float64) mhrpVec3 {
	u := 1.0 - t
	u2 := u * u
	u3 := u2 * u
	t2 := t * t
	t3 := t2 * t
	return mhrpVec3{
		x: u3*p0.x + 3*u2*t*p1.x + 3*u*t2*p2.x + t3*p3.x,
		y: u3*p0.y + 3*u2*t*p1.y + 3*u*t2*p2.y + t3*p3.y,
		z: u3*p0.z + 3*u2*t*p1.z + 3*u*t2*p2.z + t3*p3.z,
	}
}

// mhrpBuildConcert builds a majestic tall gilded concert grand pedal harp.
func mhrpBuildConcert(cfg mhrpNormalizedOpts, rng *mhrpRNG, b *mhrpBuilder) {
	H, W, D := cfg.height, cfg.width, cfg.depth
	segs := cfg.segments

	frame := b.slots[mhrpSlotFrame]
	gold := b.slots[mhrpSlotGold]
	board := b.slots[mhrpSlotSoundboard]
	hard := b.slots[mhrpSlotHardware]
	strs := b.slots[mhrpSlotStrings]

	pillarX := -0.36 * W
	baseR := math.Min(0.28*W, 0.48*D)

	// 1. Sculpted pedestal base grounded at Y = 0 with 4 carved gilded lion-paw feet.
	footH := 0.028 * H
	footR := 0.032 * W
	footAngles := []float64{math.Pi * 0.25, math.Pi * 0.75, math.Pi * 1.25, math.Pi * 1.75}
	for _, a := range footAngles {
		fx := -0.14*W + baseR*0.85*math.Cos(a)
		fz := baseR * 0.85 * math.Sin(a)
		mhrpAddCylinder(gold, mhrpVec3{fx, 0, fz}, mhrpVec3{fx, footH, fz}, footR*1.15, footR*0.82, 8, a, false, true, true)
	}

	pedCenterX := -0.14 * W
	pedProfile := []mhrpProfilePt{
		{y: footH * 0.65, r: baseR * 1.05},
		{y: 0.042 * H, r: baseR * 1.05},
		{y: 0.055 * H, r: baseR * 0.94},
		{y: 0.095 * H, r: baseR * 0.92},
		{y: 0.112 * H, r: baseR * 0.98},
		{y: 0.125 * H, r: baseR * 0.84},
	}
	mhrpAddLathe(gold, pedCenterX, 0, pedProfile, segs, 0, 0, true, true)

	// 2. Foot pedals around the pedestal base.
	mhrpAddFootPedals(hard, cfg.pedals, mhrpVec3{pedCenterX, 0, 0}, baseR, H, rng)

	// 3. Fluted Corinthian pillar column rising from front of pedestal to carved scroll capital.
	colR := math.Min(0.052*W, 0.11*D)
	colProfile := []mhrpProfilePt{
		{y: 0.110 * H, r: colR * 1.48},
		{y: 0.128 * H, r: colR * 1.42},
		{y: 0.148 * H, r: colR * 1.18},
		{y: 0.165 * H, r: colR * 1.02, fluted: true},
		{y: 0.500 * H, r: colR * 0.96, fluted: true},
		{y: 0.810 * H, r: colR * 0.88, fluted: true},
		{y: 0.835 * H, r: colR * 1.08},
		{y: 0.855 * H, r: colR * 1.24},
		// Corinthian acanthus bell flare.
		{y: 0.905 * H, r: colR * 1.56},
		{y: 0.940 * H, r: colR * 1.72},
		{y: 0.958 * H, r: colR * 1.40},
		{y: 0.975 * H, r: colR * 0.72},
		{y: 1.000 * H, r: 0.000},
	}
	fluteSegs := segs
	if fluteSegs < 16 {
		fluteSegs = 16
	}
	mhrpAddLathe(gold, pillarX, 0, colProfile, fluteSegs, 12, colR*0.09, true, false)

	// Carved scroll volutes around the Corinthian capital.
	voluteY := 0.925 * H
	voluteR := colR * 0.62
	for _, zSign := range []float64{-1, 1} {
		mhrpAddTorus(gold, mhrpVec3{pillarX, voluteY, zSign * colR * 1.35}, mhrpVec3{0, 0, zSign}, voluteR, colR*0.24, 12, 6)
	}
	mhrpAddTorus(gold, mhrpVec3{pillarX - colR*1.25, voluteY, 0}, mhrpVec3{1, 0, 0}, voluteR*0.9, colR*0.22, 12, 6)

	// 4. Tapered spruce soundboard resonator box slanting up to the knee.
	sbBot := mhrpVec3{-0.06 * W, 0.115 * H, 0}
	sbTop := mhrpVec3{0.44 * W, 0.650 * H, 0}
	mhrpAddTaperedSoundbox(frame, board, hard, sbBot, sbTop, 0.24*D, 0.82*D, 0.11*D, 0.24*D)

	// Gilded knee cap at top of soundboard.
	mhrpAddEllipsoid(gold, sbTop, 0.048*W, 0.036*H, 0.14*D, 10, 6)

	// 5. Sweeping S-curved harmonic neck from capital to soundbox knee.
	neckP0 := mhrpVec3{pillarX + colR*0.4, 0.925 * H, 0}
	neckP1 := mhrpVec3{pillarX + 0.30*W, 0.960 * H, 0}
	neckP2 := mhrpVec3{0.16 * W, 0.610 * H, 0}
	neckP3 := mhrpVec3{0.44 * W, 0.650 * H, 0}

	curveSteps := segs
	if curveSteps < 14 {
		curveSteps = 14
	}
	neckPts := make([]mhrpVec3, curveSteps+1)
	neckRIn := make([]float64, curveSteps+1)
	neckRZ := make([]float64, curveSteps+1)
	for i := 0; i <= curveSteps; i++ {
		t := float64(i) / float64(curveSteps)
		neckPts[i] = mhrpEvalCubic(neckP0, neckP1, neckP2, neckP3, t)
		neckRIn[i] = (0.044 - 0.016*t) * H
		neckRZ[i] = (0.065 - 0.022*t) * D
	}
	mhrpAddRibbonTube(gold, neckPts, neckRIn, neckRZ, 10, true, true)

	// Brass action plate along side of neck.
	platePts := make([]mhrpVec3, curveSteps+1)
	plateRIn := make([]float64, curveSteps+1)
	plateRZ := make([]float64, curveSteps+1)
	for i := 0; i <= curveSteps; i++ {
		p := neckPts[i]
		platePts[i] = mhrpVec3{p.x, p.y - 0.008*H, p.z + neckRZ[i]*0.85}
		plateRIn[i] = neckRIn[i] * 0.58
		plateRZ[i] = 0.012 * D
	}
	mhrpAddRibbonTube(hard, platePts, plateRIn, plateRZ, 6, true, true)

	// 6. Graduated vertical array of taut strings + brass tuning pins & discs.
	strRBase := math.Max(0.0012*H, 0.0016)
	for i := 0; i < cfg.strings; i++ {
		u := float64(i+1) / float64(cfg.strings+1)
		// Slightly denser spacing in treble (higher u).
		tCurve := 0.08 + 0.86*u
		topPt := mhrpEvalCubic(neckP0, neckP1, neckP2, neckP3, tCurve)
		topPt.y -= 0.016 * H

		// Find soundboard point directly below topPt (same X if within soundboard X span).
		tSB := (topPt.x - sbBot.x) / math.Max(sbTop.x-sbBot.x, 1e-6)
		if tSB < 0.06 {
			tSB = 0.06
		}
		if tSB > 0.94 {
			tSB = 0.94
		}
		botPt := mhrpLerp(sbBot, sbTop, tSB)
		// Slight offset onto front soundboard face.
		botPt.x -= 0.014 * W
		botPt.y += 0.012 * H

		// Bass strings slightly thicker than treble strings.
		strR := strRBase * (1.35 - 0.60*u)
		mhrpAddCylinder(strs, botPt, topPt, strR, strR, 5, 0, false, true, true)

		// Brass tuning pin protruding in Z at topPt.
		pinLen := (0.045 + rng.Float64()*0.006) * D
		pinRot := rng.Float64() * math.Pi * 2.0
		mhrpAddCylinder(hard,
			mhrpVec3{topPt.x, topPt.y + 0.010*H, -pinLen * 0.5},
			mhrpVec3{topPt.x, topPt.y + 0.010*H, pinLen},
			strR*2.2, strR*1.8, 6, pinRot, true, true, true)
	}
}

// mhrpBuildCeltic builds a warm carved-walnut Irish folk lever harp with arched forepillar.
func mhrpBuildCeltic(cfg mhrpNormalizedOpts, rng *mhrpRNG, b *mhrpBuilder) {
	H, W, D := cfg.height, cfg.width, cfg.depth
	segs := cfg.segments

	frame := b.slots[mhrpSlotFrame]
	gold := b.slots[mhrpSlotGold]
	board := b.slots[mhrpSlotSoundboard]
	hard := b.slots[mhrpSlotHardware]
	strs := b.slots[mhrpSlotStrings]

	// 1. Four turned walnut soundbox feet grounded at Y = 0.
	footH := 0.075 * H
	footCoords := [][2]float64{
		{-0.26 * W, -0.26 * D},
		{-0.26 * W, +0.26 * D},
		{+0.04 * W, -0.34 * D},
		{+0.04 * W, +0.34 * D},
	}
	for _, fc := range footCoords {
		mhrpAddCylinder(frame, mhrpVec3{fc[0], 0, fc[1]}, mhrpVec3{fc[0], footH, fc[1]}, 0.028*W, 0.040*W, 8, 0, false, true, true)
	}
	// Carved walnut base plinth connecting feet.
	mhrpAddBox(frame, mhrpVec3{-0.11 * W, footH + 0.025*H, 0}, 0.42*W, 0.055*H, 0.76*D, 0)

	// 2. Gently arched Celtic forepillar bowing gracefully forward.
	fpP0 := mhrpVec3{-0.26 * W, footH + 0.04*H, 0}
	fpP1 := mhrpVec3{-0.52 * W, 0.38 * H, 0}
	fpP2 := mhrpVec3{-0.48 * W, 0.78 * H, 0}
	fpP3 := mhrpVec3{-0.30 * W, 0.965 * H, 0}

	steps := segs
	if steps < 14 {
		steps = 14
	}
	fpPts := make([]mhrpVec3, steps+1)
	fpRIn := make([]float64, steps+1)
	fpRZ := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		fpPts[i] = mhrpEvalCubic(fpP0, fpP1, fpP2, fpP3, t)
		bulge := 1.0 + 0.25*math.Sin(math.Pi*t)
		fpRIn[i] = 0.040 * W * bulge
		fpRZ[i] = 0.095 * D * bulge
	}
	mhrpAddRibbonTube(frame, fpPts, fpRIn, fpRZ, 10, true, true)

	// Carved top scroll crest reaching exact Y = H.
	crestTop := mhrpVec3{-0.30 * W, H - 0.028*H, 0}
	mhrpAddEllipsoid(gold, crestTop, 0.055*W, 0.028*H, 0.12*D, 10, 6)
	// Decorative brass/gold inlay bands on forepillar.
	for _, tBand := range []float64{0.18, 0.50, 0.82} {
		bp := mhrpEvalCubic(fpP0, fpP1, fpP2, fpP3, tBand)
		mhrpAddTorus(gold, bp, mhrpVec3{0, 1, 0}, 0.052*W, 0.012*W, 12, 6)
	}

	// 3. Tapered walnut soundbox and warm spruce soundboard.
	sbBot := mhrpVec3{-0.06 * W, footH + 0.04*H, 0}
	sbTop := mhrpVec3{0.44 * W, 0.64 * H, 0}
	mhrpAddTaperedSoundbox(frame, board, hard, sbBot, sbTop, 0.26*D, 0.82*D, 0.12*D, 0.26*D)

	// 4. Curved Celtic harmonic neck.
	nkP0 := mhrpVec3{-0.30 * W, 0.945 * H, 0}
	nkP1 := mhrpVec3{-0.04 * W, 0.880 * H, 0}
	nkP2 := mhrpVec3{0.18 * W, 0.580 * H, 0}
	nkP3 := mhrpVec3{0.44 * W, 0.640 * H, 0}

	nkPts := make([]mhrpVec3, steps+1)
	nkRIn := make([]float64, steps+1)
	nkRZ := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		nkPts[i] = mhrpEvalCubic(nkP0, nkP1, nkP2, nkP3, t)
		nkRIn[i] = (0.048 - 0.016*t) * H
		nkRZ[i] = (0.085 - 0.025*t) * D
	}
	mhrpAddRibbonTube(frame, nkPts, nkRIn, nkRZ, 10, true, true)

	// 5. Graduated strings + brass tuning pins & Celtic sharpening levers.
	strRBase := math.Max(0.0016*H, 0.0014)
	for i := 0; i < cfg.strings; i++ {
		u := float64(i+1) / float64(cfg.strings+1)
		tCurve := 0.10 + 0.84*u
		topPt := mhrpEvalCubic(nkP0, nkP1, nkP2, nkP3, tCurve)
		topPt.y -= 0.018 * H

		tSB := (topPt.x - sbBot.x) / math.Max(sbTop.x-sbBot.x, 1e-6)
		if tSB < 0.06 {
			tSB = 0.06
		}
		if tSB > 0.94 {
			tSB = 0.94
		}
		botPt := mhrpLerp(sbBot, sbTop, tSB)
		botPt.x -= 0.015 * W
		botPt.y += 0.012 * H

		strR := strRBase * (1.35 - 0.55*u)
		mhrpAddCylinder(strs, botPt, topPt, strR, strR, 5, 0, false, true, true)

		// Tuning pin + flip lever blade.
		pinRot := rng.Float64() * math.Pi * 2.0
		mhrpAddCylinder(hard,
			mhrpVec3{topPt.x, topPt.y + 0.014*H, -0.055 * D},
			mhrpVec3{topPt.x, topPt.y + 0.014*H, +0.085 * D},
			strR*2.2, strR*1.8, 6, pinRot, true, true, true)
		// Sharpening lever tab.
		leverUp := 0.012 * H
		if rng.Float64() > 0.5 {
			leverUp = -0.010 * H
		}
		mhrpAddCylinder(hard,
			mhrpVec3{topPt.x, topPt.y - 0.016*H, 0.042 * D},
			mhrpVec3{topPt.x + 0.012*W, topPt.y - 0.016*H + leverUp, 0.055 * D},
			strR*1.6, strR*1.2, 5, 0, true, true, true)
	}

	if cfg.pedals > 0 {
		mhrpAddFootPedals(hard, cfg.pedals, mhrpVec3{-0.11 * W, 0, 0}, 0.20*W, H, rng)
	}
}

// mhrpBuildLyre builds an ancient Greek/Roman classical U-shaped wooden-and-gold lyre on a small display stand.
func mhrpBuildLyre(cfg mhrpNormalizedOpts, rng *mhrpRNG, b *mhrpBuilder) {
	H, W, D := cfg.height, cfg.width, cfg.depth
	segs := cfg.segments

	frame := b.slots[mhrpSlotFrame]
	gold := b.slots[mhrpSlotGold]
	board := b.slots[mhrpSlotSoundboard]
	hard := b.slots[mhrpSlotHardware]
	strs := b.slots[mhrpSlotStrings]

	// 1. Small classical display stand grounded at Y = 0.
	standH := 0.055 * H
	mhrpAddBox(hard, mhrpVec3{0, standH * 0.5, 0}, 0.56*W, standH, 0.92*D, 0)
	mhrpAddBox(gold, mhrpVec3{0, standH + 0.012*H, 0}, 0.46*W, 0.024*H, 0.72*D, 0)
	// Twin cradle uprights holding the lyre soundbox.
	for _, s := range []float64{-1, 1} {
		mhrpAddCylinder(hard,
			mhrpVec3{s * 0.14 * W, standH + 0.02*H, 0},
			mhrpVec3{s * 0.17 * W, 0.16 * H, 0},
			0.024*W, 0.020*W, 8, 0, false, true, true)
	}

	// 2. Rounded U-base wooden resonator soundbox with spruce face and gold trim.
	resCenter := mhrpVec3{0, 0.255 * H, 0}
	mhrpAddEllipsoid(frame, resCenter, 0.30*W, 0.145*H, 0.40*D, segs, 10)
	// Warm spruce soundboard face slightly in front (+Z) and back (-Z).
	mhrpAddEllipsoid(board, mhrpVec3{0, 0.255 * H, 0.06 * D}, 0.24*W, 0.115*H, 0.37*D, segs, 8)
	// Gold trim band & bridge bar across soundboard.
	mhrpAddBox(gold, mhrpVec3{0, 0.22 * H, 0.41 * D}, 0.36*W, 0.026*H, 0.08*D, 0)
	// Lower tailpiece anchor block.
	mhrpAddBox(hard, mhrpVec3{0, 0.145 * H, 0.34 * D}, 0.22*W, 0.030*H, 0.10*D, 0)

	// 3. Twin symmetric curved horn arms sweeping outward and curling gently inward at top.
	steps := segs
	if steps < 12 {
		steps = 12
	}
	for _, side := range []float64{-1, 1} {
		p0 := mhrpVec3{side * 0.24 * W, 0.31 * H, 0}
		p1 := mhrpVec3{side * 0.50 * W, 0.48 * H, 0}
		p2 := mhrpVec3{side * 0.48 * W, 0.78 * H, 0}
		p3 := mhrpVec3{side * 0.32 * W, 0.965 * H, 0}

		armPts := make([]mhrpVec3, steps+1)
		armRIn := make([]float64, steps+1)
		armRZ := make([]float64, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			armPts[i] = mhrpEvalCubic(p0, p1, p2, p3, t)
			armRIn[i] = (0.048 - 0.018*t) * W
			armRZ[i] = (0.14 - 0.05*t) * D
		}
		mhrpAddRibbonTube(frame, armPts, armRIn, armRZ, 10, true, true)

		// Gold ornamental collars on horn arms.
		for _, tc := range []float64{0.25, 0.72} {
			cp := mhrpEvalCubic(p0, p1, p2, p3, tc)
			mhrpAddTorus(gold, cp, mhrpVec3{0, 1, 0}, 0.050*W, 0.014*W, 12, 6)
		}
		// Gilded finial cap reaching exact Y = H.
		mhrpAddEllipsoid(gold, mhrpVec3{side * 0.32 * W, H - 0.025*H, 0}, 0.046*W, 0.025*H, 0.12*D, 10, 6)
	}

	// 4. Top crossbar (zygon) spanning between upper horn arms.
	barY := 0.875 * H
	mhrpAddCylinder(gold, mhrpVec3{-0.42 * W, barY, 0}, mhrpVec3{0.42 * W, barY, 0}, 0.026*H, 0.026*H, 10, 0, false, true, true)
	for _, side := range []float64{-1, 1} {
		mhrpAddEllipsoid(gold, mhrpVec3{side * 0.43 * W, barY, 0}, 0.036*W, 0.032*H, 0.12*D, 8, 6)
	}

	// 5. Classical strings (typically 7-10) running from crossbar to tailpiece over bridge.
	strR := math.Max(0.0024*H, 0.0012)
	spanX := 0.46 * W
	for i := 0; i < cfg.strings; i++ {
		t := 0.5
		if cfg.strings > 1 {
			t = float64(i) / float64(cfg.strings-1)
		}
		topX := -spanX*0.5 + spanX*t
		botX := -spanX*0.32 + spanX*0.64*t
		topPt := mhrpVec3{topX, barY, 0.04 * D}
		bridgePt := mhrpVec3{botX, 0.22 * H, 0.44 * D}
		tailPt := mhrpVec3{botX, 0.15 * H, 0.36 * D}

		mhrpAddCylinder(strs, bridgePt, topPt, strR, strR, 5, 0, false, true, true)
		mhrpAddCylinder(strs, tailPt, bridgePt, strR, strR, 5, 0, false, true, true)

		// Tuning peg collar on crossbar.
		pegRot := rng.Float64() * math.Pi * 2.0
		mhrpAddCylinder(hard,
			mhrpVec3{topX, barY - 0.02*H, -0.14 * D},
			mhrpVec3{topX, barY + 0.04*H, +0.16 * D},
			strR*2.4, strR*1.9, 6, pegRot, true, true, true)
	}
}

// mhrpBuildElven builds a graceful fantasy silver-and-pearl leaf-scrolled celestial harp with glowing strings.
func mhrpBuildElven(cfg mhrpNormalizedOpts, rng *mhrpRNG, b *mhrpBuilder) {
	H, W, D := cfg.height, cfg.width, cfg.depth
	segs := cfg.segments

	frame := b.slots[mhrpSlotFrame]
	gold := b.slots[mhrpSlotGold]
	board := b.slots[mhrpSlotSoundboard]
	hard := b.slots[mhrpSlotHardware]
	strs := b.slots[mhrpSlotStrings]
	glow := b.slots[mhrpSlotGlow]

	// 1. Leaf-scrolled silver pedestal base with 3 curved tendril feet touching Y = 0.
	pedX := -0.10 * W
	pedR := math.Min(0.24*W, 0.44*D)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		fx := pedX + pedR*0.95*math.Cos(ang)
		fz := pedR * 0.95 * math.Sin(ang)
		mhrpAddCylinder(frame, mhrpVec3{fx, 0, fz}, mhrpVec3{fx, 0.018 * H, fz}, 0.028*W, 0.024*W, 8, ang, false, true, true)
		mhrpAddCylinder(frame, mhrpVec3{fx, 0.016 * H, fz}, mhrpVec3{pedX + pedR*0.42*math.Cos(ang), 0.075 * H, pedR * 0.42 * math.Sin(ang)}, 0.022*W, 0.036*W, 8, ang, false, true, true)
	}
	pedProfile := []mhrpProfilePt{
		{y: 0.045 * H, r: pedR * 0.72},
		{y: 0.075 * H, r: pedR * 0.85},
		{y: 0.105 * H, r: pedR * 0.58},
		{y: 0.125 * H, r: pedR * 0.42},
	}
	mhrpAddLathe(frame, pedX, 0, pedProfile, segs, 6, pedR*0.04, true, true)
	mhrpAddTorus(gold, mhrpVec3{pedX, 0.078 * H, 0}, mhrpVec3{0, 1, 0}, pedR*0.86, 0.012*H, segs, 6)

	// 2. Graceful S-sweeping silver forepillar rising to a soaring leaf-scroll crest at Y = H.
	fpP0 := mhrpVec3{-0.22 * W, 0.095 * H, 0}
	fpP1 := mhrpVec3{-0.50 * W, 0.38 * H, 0}
	fpP2 := mhrpVec3{-0.32 * W, 0.76 * H, 0}
	fpP3 := mhrpVec3{-0.38 * W, 0.965 * H, 0}

	steps := segs
	if steps < 16 {
		steps = 16
	}
	fpPts := make([]mhrpVec3, steps+1)
	fpRIn := make([]float64, steps+1)
	fpRZ := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		fpPts[i] = mhrpEvalCubic(fpP0, fpP1, fpP2, fpP3, t)
		fpRIn[i] = (0.036 - 0.014*t) * W
		fpRZ[i] = (0.088 - 0.030*t) * D
	}
	mhrpAddRibbonTube(frame, fpPts, fpRIn, fpRZ, 10, true, true)

	// Leaf-scroll filigree vine spiraling gently along the forepillar.
	vinePts := make([]mhrpVec3, steps+1)
	vineR := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		base := fpPts[i]
		ang := t*math.Pi*4.0 + rng.Float64()*0.05
		vinePts[i] = mhrpVec3{
			x: base.x + 0.028*W*math.Cos(ang),
			y: base.y,
			z: base.z + 0.085*D*math.Sin(ang),
		}
		vineR[i] = 0.010 * W
	}
	mhrpAddRibbonTube(gold, vinePts, vineR, vineR, 6, true, true)

	// Soaring leaf crest & glowing celestial gem at crown reaching exact Y = H.
	mhrpAddEllipsoid(gold, mhrpVec3{-0.38 * W, H - 0.032*H, 0}, 0.044*W, 0.032*H, 0.08*D, 10, 6)
	mhrpAddEllipsoid(glow, mhrpVec3{-0.36 * W, 0.915 * H, 0}, 0.032*W, 0.042*H, 0.09*D, 10, 6)

	// 3. Slender crescent silver & pearl-inlaid soundbox.
	sbBot := mhrpVec3{-0.06 * W, 0.105 * H, 0}
	sbTop := mhrpVec3{0.44 * W, 0.660 * H, 0}
	mhrpAddTaperedSoundbox(frame, board, hard, sbBot, sbTop, 0.20*D, 0.72*D, 0.09*D, 0.22*D)
	// Pearl orb finial at soundbox shoulder.
	mhrpAddEllipsoid(glow, mhrpVec3{0.46 * W, 0.675 * H, 0}, 0.030*W, 0.030*H, 0.09*D, 10, 6)

	// 4. High arching celestial neck with twin filigree curve.
	nkP0 := mhrpVec3{-0.36 * W, 0.945 * H, 0}
	nkP1 := mhrpVec3{-0.04 * W, 0.990 * H, 0}
	nkP2 := mhrpVec3{0.20 * W, 0.660 * H, 0}
	nkP3 := mhrpVec3{0.44 * W, 0.660 * H, 0}

	nkPts := make([]mhrpVec3, steps+1)
	nkRIn := make([]float64, steps+1)
	nkRZ := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		nkPts[i] = mhrpEvalCubic(nkP0, nkP1, nkP2, nkP3, t)
		nkRIn[i] = (0.032 - 0.012*t) * H
		nkRZ[i] = (0.065 - 0.022*t) * D
	}
	mhrpAddRibbonTube(frame, nkPts, nkRIn, nkRZ, 10, true, true)

	// Upper gold filigree arc mirroring the neck.
	arcPts := make([]mhrpVec3, steps+1)
	arcR := make([]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		p := nkPts[i]
		lift := 0.032 * H * math.Sin(math.Pi*t)
		arcPts[i] = mhrpVec3{p.x, p.y + lift, 0}
		arcR[i] = 0.010 * W
	}
	mhrpAddRibbonTube(gold, arcPts, arcR, arcR, 6, true, true)

	// 5. Softly glowing magical strings + silver-gold tuning pins.
	strRBase := math.Max(0.0014*H, 0.0016)
	for i := 0; i < cfg.strings; i++ {
		u := float64(i+1) / float64(cfg.strings+1)
		tCurve := 0.09 + 0.85*u
		topPt := mhrpEvalCubic(nkP0, nkP1, nkP2, nkP3, tCurve)
		topPt.y -= 0.012 * H

		tSB := (topPt.x - sbBot.x) / math.Max(sbTop.x-sbBot.x, 1e-6)
		if tSB < 0.06 {
			tSB = 0.06
		}
		if tSB > 0.94 {
			tSB = 0.94
		}
		botPt := mhrpLerp(sbBot, sbTop, tSB)
		botPt.x -= 0.012 * W
		botPt.y += 0.010 * H

		strR := strRBase * (1.25 - 0.45*u)
		mhrpAddCylinder(strs, botPt, topPt, strR, strR, 5, 0, false, true, true)

		pinRot := rng.Float64() * math.Pi * 2.0
		mhrpAddCylinder(hard,
			mhrpVec3{topPt.x, topPt.y + 0.010*H, -0.045 * D},
			mhrpVec3{topPt.x, topPt.y + 0.010*H, +0.065 * D},
			strR*2.0, strR*1.5, 6, pinRot, true, true, true)
	}

	if cfg.pedals > 0 {
		mhrpAddFootPedals(hard, cfg.pedals, mhrpVec3{pedX, 0, 0}, pedR, H, rng)
	}
}

// mhrpBuildLaser builds a futuristic matte-black club/concert laser harp emitting fanned glowing laser beams.
func mhrpBuildLaser(cfg mhrpNormalizedOpts, rng *mhrpRNG, b *mhrpBuilder) {
	H, W, D := cfg.height, cfg.width, cfg.depth
	segs := cfg.segments

	frame := b.slots[mhrpSlotFrame]
	gold := b.slots[mhrpSlotGold]
	board := b.slots[mhrpSlotSoundboard]
	hard := b.slots[mhrpSlotHardware]
	strs := b.slots[mhrpSlotStrings]
	glow := b.slots[mhrpSlotGlow]

	// 1. Sleek matte-black stage pedestal grounded at Y = 0.
	baseH := 0.055 * H
	mhrpAddBox(frame, mhrpVec3{0, baseH * 0.5, 0}, 0.58*W, baseH, 0.94*D, 0)
	// Metallic beveled trim collar.
	mhrpAddBox(gold, mhrpVec3{0, baseH + 0.012*H, 0}, 0.50*W, 0.024*H, 0.78*D, 0)
	// Twin angled support stanchions rising to the emitter console bar.
	barY := 0.21 * H
	for _, s := range []float64{-1, 1} {
		mhrpAddCylinder(frame,
			mhrpVec3{s * 0.18 * W, baseH + 0.01*H, 0},
			mhrpVec3{s * 0.24 * W, barY - 0.02*H, 0},
			0.036*W, 0.028*W, 8, math.Pi/8, true, true, true)
	}

	// 2. Sleek angled emitter console bar.
	barW := 0.68 * W
	barH := 0.075 * H
	mhrpAddBox(frame, mhrpVec3{0, barY, 0}, barW, barH, 0.52*D, 0)
	// Recessed top optical deck plate.
	mhrpAddBox(board, mhrpVec3{0, barY + barH*0.48, 0}, barW*0.92, 0.014*H, 0.36*D, 0)
	// Front glowing status strip on emitter bar.
	mhrpAddBox(glow, mhrpVec3{0, barY, 0.265 * D}, barW*0.78, 0.012*H, 0.02*D, 0)

	// Angled side control fins at left & right ends of emitter bar.
	for _, s := range []float64{-1, 1} {
		finX := s * (barW*0.5 + 0.028*W)
		mhrpAddBox(gold, mhrpVec3{finX, barY + 0.018*H, 0}, 0.048*W, barH*1.35, 0.58*D, s*0.18)
	}

	// 3. Optical aperture barrels, glowing lenses, and fanned laser-beam strings reaching exact Y = H.
	beamSegs := segs / 2
	if beamSegs < 6 {
		beamSegs = 6
	}
	if beamSegs > 12 {
		beamSegs = 12
	}
	beamR := math.Max(0.0028*W, 0.0022)
	emitterSpan := barW * 0.80
	fanTopSpan := W * 0.96
	emitY := barY + barH*0.54

	for i := 0; i < cfg.strings; i++ {
		t := 0.5
		if cfg.strings > 1 {
			t = float64(i) / float64(cfg.strings-1)
		}
		ex := -emitterSpan*0.5 + emitterSpan*t
		tx := -fanTopSpan*0.5 + fanTopSpan*t
		// Subtle deterministic beam divergence variation from seed.
		tz := (rng.Float64() - 0.5) * 0.012 * D

		pEmit := mhrpVec3{ex, emitY, 0}
		pTop := mhrpVec3{tx, H, tz}
		dir := mhrpUnit(mhrpSub(pTop, pEmit))

		// Metallic optical aperture barrel aimed along the beam.
		pApertureEnd := mhrpAdd(pEmit, mhrpScale(dir, 0.032*H))
		mhrpAddCylinder(hard, mhrpVec3{ex, emitY - 0.008*H, 0}, pApertureEnd, beamR*3.4, beamR*2.8, 8, 0, false, true, true)
		// Glowing diode lens at aperture mouth.
		pLensEnd := mhrpAdd(pApertureEnd, mhrpScale(dir, 0.008*H))
		mhrpAddCylinder(glow, pApertureEnd, pLensEnd, beamR*2.1, beamR*1.6, 8, 0, false, true, true)
		// Fanned glowing laser-beam string.
		mhrpAddCylinder(strs, pLensEnd, pTop, beamR, beamR*1.15, beamSegs, 0, false, true, true)
	}

	if cfg.pedals > 0 {
		mhrpAddFootPedals(hard, cfg.pedals, mhrpVec3{0, 0, 0}, 0.24*W, H, rng)
	}
}

func mhrpTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mhrpNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mhrpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mhrpRNG struct {
	state uint64
}

func mhrpNewRNG(seed int64) *mhrpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhrpRNG{state: s}
}

func (r *mhrpRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhrpRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mhrpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mhrpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhrpCleanZero(v[0]), mhrpCleanZero(v[1]), mhrpCleanZero(v[2])}
}

func mhrpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhrpParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mhrpSRGBToLinear(float64(r) / 255.0),
		mhrpSRGBToLinear(float64(g) / 255.0),
		mhrpSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mhrpSRGBToLinear(c float64) float64 {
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

func mhrpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshharp-*.tmp")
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
