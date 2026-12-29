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
	mhvcDefaultPreset   = "military"
	mhvcDefaultSegments = 24
	mhvcDefaultSeed     = int64(1)

	mhvcMinSegments = 8
	mhvcMaxSegments = 64
	mhvcMinFanCount = 1
	mhvcMaxFanCount = 4

	mhvcEmissiveStrength = 2.4
)

// MeshHovercraftOptions configures BuildMeshHovercraft and WriteMeshHovercraftGLB.
type MeshHovercraftOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	SkirtHeight float64
	FanCount    int
	Segments    int
	Seed        int64
	HullColor   string
	SkirtColor  string
	GlassColor  string
	AccentColor string
}

// DefaultMeshHovercraftOptions returns the default procedural hovercraft generator options.
// Zero-valued dimensions, fan count, and empty colors resolve to preset-specific defaults.
func DefaultMeshHovercraftOptions() MeshHovercraftOptions {
	return MeshHovercraftOptions{
		Preset:      mhvcDefaultPreset,
		Length:      0,
		Width:       0,
		Height:      0,
		SkirtHeight: 0,
		FanCount:    0,
		Segments:    mhvcDefaultSegments,
		Seed:        mhvcDefaultSeed,
		HullColor:   "",
		SkirtColor:  "",
		GlassColor:  "",
		AccentColor: "",
	}
}

// MeshHovercraftReport summarizes a BuildMeshHovercraft or WriteMeshHovercraftGLB run.
type MeshHovercraftReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	SkirtHeight float64    `json:"skirtHeight"`
	FanCount    int        `json:"fanCount"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	HullColor   string     `json:"hullColor"`
	SkirtColor  string     `json:"skirtColor"`
	GlassColor  string     `json:"glassColor"`
	AccentColor string     `json:"accentColor"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mhvcPresetDefaults struct {
	length      float64
	width       float64
	height      float64
	skirtHeight float64
	fanCount    int
	hullColor   string
	skirtColor  string
	glassColor  string
	accentColor string
}

func mhvcDefaultsForPreset(preset string) mhvcPresetDefaults {
	switch preset {
	case "military":
		return mhvcPresetDefaults{
			length:      24.0,
			width:       12.2,
			height:      5.4,
			skirtHeight: 1.45,
			fanCount:    2,
			hullColor:   "#5e666b",
			skirtColor:  "#1c1e21",
			glassColor:  "#1e303b",
			accentColor: "#c88a2e",
		}
	case "rescue":
		return mhvcPresetDefaults{
			length:      12.5,
			width:       6.4,
			height:      3.9,
			skirtHeight: 0.95,
			fanCount:    2,
			hullColor:   "#e8ecef",
			skirtColor:  "#1b1d20",
			glassColor:  "#203c4f",
			accentColor: "#e8521a",
		}
	case "swamp":
		return mhvcPresetDefaults{
			length:      5.8,
			width:       3.1,
			height:      2.45,
			skirtHeight: 0.55,
			fanCount:    1,
			hullColor:   "#3d5438",
			skirtColor:  "#1e201d",
			glassColor:  "#2f4552",
			accentColor: "#e0a826",
		}
	case "ferry":
		return mhvcPresetDefaults{
			length:      21.5,
			width:       10.4,
			height:      5.6,
			skirtHeight: 1.30,
			fanCount:    4,
			hullColor:   "#eef2f5",
			skirtColor:  "#1d2024",
			glassColor:  "#1c384d",
			accentColor: "#1868a8",
		}
	case "scifi":
		return mhvcPresetDefaults{
			length:      10.8,
			width:       4.8,
			height:      2.7,
			skirtHeight: 0.62,
			fanCount:    2,
			hullColor:   "#8f7a62",
			skirtColor:  "#25282e",
			glassColor:  "#152530",
			accentColor: "#26e6ff",
		}
	default:
		return mhvcDefaultsForPreset("military")
	}
}

type mhvcNormalizedOpts struct {
	preset         string
	length         float64
	width          float64
	height         float64
	skirtHeight    float64
	fanCount       int
	segments       int
	seed           int64
	hullColorHex   string
	skirtColorHex  string
	glassColorHex  string
	accentColorHex string
	hullColor      [3]float64
	skirtColor     [3]float64
	glassColor     [3]float64
	accentColor    [3]float64
}

func mhvcNormalizeOptions(opts MeshHovercraftOptions) (mhvcNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mhvcDefaultPreset
	}
	switch preset {
	case "military", "rescue", "swamp", "ferry", "scifi":
	default:
		return mhvcNormalizedOpts{}, fmt.Errorf("gen mesh hovercraft: unsupported preset %q (want military, rescue, swamp, ferry, or scifi)", opts.Preset)
	}

	def := mhvcDefaultsForPreset(preset)

	length := opts.Length
	if !mhvcIsFinite(length) || length < 0 {
		return mhvcNormalizedOpts{}, fmt.Errorf("gen mesh hovercraft: length must be finite and >= 0, got %v", opts.Length)
	}
	if length == 0 {
		length = def.length
	}

	width := opts.Width
	if !mhvcIsFinite(width) || width < 0 {
		return mhvcNormalizedOpts{}, fmt.Errorf("gen mesh hovercraft: width must be finite and >= 0, got %v", opts.Width)
	}
	if width == 0 {
		width = def.width
	}

	height := opts.Height
	if !mhvcIsFinite(height) || height < 0 {
		return mhvcNormalizedOpts{}, fmt.Errorf("gen mesh hovercraft: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = def.height
	}

	skirtHeight := opts.SkirtHeight
	if !mhvcIsFinite(skirtHeight) || skirtHeight < 0 {
		return mhvcNormalizedOpts{}, fmt.Errorf("gen mesh hovercraft: skirt-height must be finite and >= 0, got %v", opts.SkirtHeight)
	}
	if skirtHeight == 0 {
		skirtHeight = def.skirtHeight * (height / def.height)
	}
	if skirtHeight >= height*0.65 {
		return mhvcNormalizedOpts{}, fmt.Errorf("gen mesh hovercraft: skirt-height (%v) must be less than 65%% of height (%v)", skirtHeight, height)
	}

	fanCount := opts.FanCount
	if fanCount == 0 {
		fanCount = def.fanCount
	}
	if fanCount < mhvcMinFanCount || fanCount > mhvcMaxFanCount {
		return mhvcNormalizedOpts{}, fmt.Errorf("gen mesh hovercraft: fan-count must be in [%d, %d], got %d", mhvcMinFanCount, mhvcMaxFanCount, fanCount)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mhvcDefaultSegments
	}
	if segments < mhvcMinSegments || segments > mhvcMaxSegments {
		return mhvcNormalizedOpts{}, fmt.Errorf("gen mesh hovercraft: segments must be in [%d, %d], got %d", mhvcMinSegments, mhvcMaxSegments, segments)
	}

	hullHex := strings.TrimSpace(opts.HullColor)
	if hullHex == "" {
		hullHex = def.hullColor
	}
	hullColor, err := mhvcParseHexRGBLinear(hullHex)
	if err != nil {
		return mhvcNormalizedOpts{}, diag.Usagef("-hull-color: %v", err)
	}

	skirtHex := strings.TrimSpace(opts.SkirtColor)
	if skirtHex == "" {
		skirtHex = def.skirtColor
	}
	skirtColor, err := mhvcParseHexRGBLinear(skirtHex)
	if err != nil {
		return mhvcNormalizedOpts{}, diag.Usagef("-skirt-color: %v", err)
	}

	glassHex := strings.TrimSpace(opts.GlassColor)
	if glassHex == "" {
		glassHex = def.glassColor
	}
	glassColor, err := mhvcParseHexRGBLinear(glassHex)
	if err != nil {
		return mhvcNormalizedOpts{}, diag.Usagef("-glass-color: %v", err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = def.accentColor
	}
	accentColor, err := mhvcParseHexRGBLinear(accentHex)
	if err != nil {
		return mhvcNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mhvcNormalizedOpts{
		preset:         preset,
		length:         length,
		width:          width,
		height:         height,
		skirtHeight:    skirtHeight,
		fanCount:       fanCount,
		segments:       segments,
		seed:           opts.Seed,
		hullColorHex:   hullHex,
		skirtColorHex:  skirtHex,
		glassColorHex:  glassHex,
		accentColorHex: accentHex,
		hullColor:      hullColor,
		skirtColor:     skirtColor,
		glassColor:     glassColor,
		accentColor:    accentColor,
	}, nil
}

type mhvcMeshSet struct {
	hull     *mhvcSubmesh
	skirt    *mhvcSubmesh
	metal    *mhvcSubmesh
	glass    *mhvcSubmesh
	accent   *mhvcSubmesh
	emissive *mhvcSubmesh
}

// BuildMeshHovercraft constructs a deterministic procedural hovercraft vehicle model.
func BuildMeshHovercraft(opts MeshHovercraftOptions) (*scenemodel.Built, MeshHovercraftReport, error) {
	cfg, err := mhvcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshHovercraftReport{}, err
	}

	ms := &mhvcMeshSet{
		hull:     &mhvcSubmesh{},
		skirt:    &mhvcSubmesh{},
		metal:    &mhvcSubmesh{},
		glass:    &mhvcSubmesh{},
		accent:   &mhvcSubmesh{},
		emissive: &mhvcSubmesh{},
	}
	rng := mhvcNewRNG(cfg.seed)

	switch cfg.preset {
	case "military":
		mhvcBuildMilitary(cfg, rng, ms)
	case "rescue":
		mhvcBuildRescue(cfg, rng, ms)
	case "swamp":
		mhvcBuildSwamp(cfg, rng, ms)
	case "ferry":
		mhvcBuildFerry(cfg, rng, ms)
	case "scifi":
		mhvcBuildSciFi(cfg, rng, ms)
	}

	// Material roughness/metallic profiles tuned per preset.
	hullRough, hullMetal := float32(0.42), float32(0.45)
	skirtRough, skirtMetal := float32(0.88), float32(0.04)
	metalRough, metalMetal := float32(0.28), float32(0.85)
	glassRough, glassMetal := float32(0.08), float32(0.14)
	accentRough, accentMetal := float32(0.36), float32(0.24)
	emissiveStrength := mhvcEmissiveStrength

	switch cfg.preset {
	case "military":
		hullRough, hullMetal = 0.54, 0.42
	case "rescue", "ferry":
		hullRough, hullMetal = 0.32, 0.28
	case "swamp":
		hullRough, hullMetal = 0.48, 0.52
	case "scifi":
		hullRough, hullMetal = 0.40, 0.58
		skirtRough, skirtMetal = 0.48, 0.62
		emissiveStrength = 3.0
	}

	type mhvcMatEntry struct {
		sub *mhvcSubmesh
		mat scenemodel.Material
	}
	entries := []mhvcMatEntry{
		{
			sub: ms.hull,
			mat: scenemodel.Material{
				Name: "hovercraft_hull",
				BaseColor: math3d.Vec4{
					X: float32(cfg.hullColor[0]),
					Y: float32(cfg.hullColor[1]),
					Z: float32(cfg.hullColor[2]),
					W: 1.0,
				},
				Roughness: hullRough,
				Metallic:  hullMetal,
			},
		},
		{
			sub: ms.skirt,
			mat: scenemodel.Material{
				Name: "hovercraft_skirt",
				BaseColor: math3d.Vec4{
					X: float32(cfg.skirtColor[0]),
					Y: float32(cfg.skirtColor[1]),
					Z: float32(cfg.skirtColor[2]),
					W: 1.0,
				},
				Roughness: skirtRough,
				Metallic:  skirtMetal,
			},
		},
		{
			sub: ms.metal,
			mat: scenemodel.Material{
				Name:      "hovercraft_metal",
				BaseColor: math3d.Vec4{X: 0.52, Y: 0.55, Z: 0.58, W: 1.0},
				Roughness: metalRough,
				Metallic:  metalMetal,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name: "hovercraft_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 1.0,
				},
				Roughness: glassRough,
				Metallic:  glassMetal,
			},
		},
		{
			sub: ms.accent,
			mat: scenemodel.Material{
				Name: "hovercraft_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Roughness: accentRough,
				Metallic:  accentMetal,
			},
		},
		{
			sub: ms.emissive,
			mat: scenemodel.Material{
				Name: "hovercraft_emissive",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.accentColor[0] * emissiveStrength),
					Y: float32(cfg.accentColor[1] * emissiveStrength),
					Z: float32(cfg.accentColor[2] * emissiveStrength),
				},
				Roughness: 0.20,
				Metallic:  0.10,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.FaceOutward(e.sub.positions, e.sub.normals, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hovercraft")
	if err := root.AddChild(node); err != nil {
		return nil, MeshHovercraftReport{}, fmt.Errorf("gen mesh hovercraft: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hovercraft": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hovercraft",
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

	rep := MeshHovercraftReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		SkirtHeight: cfg.skirtHeight,
		FanCount:    cfg.fanCount,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		HullColor:   cfg.hullColorHex,
		SkirtColor:  cfg.skirtColorHex,
		GlassColor:  cfg.glassColorHex,
		AccentColor: cfg.accentColorHex,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mhvcCleanVec3(bMin),
		BoundsMax:   mhvcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshHovercraftGLB generates a procedural hovercraft vehicle and writes it atomically to outPath.
func WriteMeshHovercraftGLB(outPath string, opts MeshHovercraftOptions) (MeshHovercraftReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHovercraftReport{}, errors.New("gen mesh hovercraft: output path is required")
	}

	built, rep, err := BuildMeshHovercraft(opts)
	if err != nil {
		return MeshHovercraftReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHovercraftReport{}, fmt.Errorf("gen mesh hovercraft: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHovercraftReport{}, fmt.Errorf("gen mesh hovercraft: mkdir: %w", err)
	}
	if err := mhvcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHovercraftReport{}, fmt.Errorf("gen mesh hovercraft: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Low-level geometry helpers (prefix: mhvc)
// ---------------------------------------------------------------------------

type mhvcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhvcVec3 struct {
	x, y, z float64
}

func mhvcAdd(a, b mhvcVec3) mhvcVec3 { return mhvcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mhvcSub(a, b mhvcVec3) mhvcVec3 { return mhvcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mhvcScale(a mhvcVec3, s float64) mhvcVec3 { return mhvcVec3{a.x * s, a.y * s, a.z * s} }

func mhvcCross(a, b mhvcVec3) mhvcVec3 {
	return mhvcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mhvcUnit(a mhvcVec3) mhvcVec3 {
	nx, ny, nz := mhvcNormalize3(a.x, a.y, a.z)
	return mhvcVec3{nx, ny, nz}
}

func mhvcOrthoBasis(axis mhvcVec3) (mhvcVec3, mhvcVec3, mhvcVec3) {
	w := mhvcUnit(axis)
	ref := mhvcVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mhvcVec3{1, 0, 0}
	}
	u := mhvcUnit(mhvcCross(ref, w))
	v := mhvcUnit(mhvcCross(w, u))
	return u, v, w
}

func (m *mhvcSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mhvcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhvcSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mhvcSubmesh) AddFlatQuad(a, b, c, d mhvcVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mhvcTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mhvcAddBox adds an axis-aligned box centered at (cx, cy, cz) with full dimensions (sx, sy, sz).
func mhvcAddBox(m *mhvcSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	b0 := mhvcVec3{x0, y0, z0}
	b1 := mhvcVec3{x1, y0, z0}
	b2 := mhvcVec3{x1, y0, z1}
	b3 := mhvcVec3{x0, y0, z1}
	t0 := mhvcVec3{x0, y1, z0}
	t1 := mhvcVec3{x1, y1, z0}
	t2 := mhvcVec3{x1, y1, z1}
	t3 := mhvcVec3{x0, y1, z1}

	mhvcAddPrism8(m, b0, b1, b2, b3, t0, t1, t2, t3)
}

// mhvcAddPrism8 adds a general 8-vertex hexahedron with outward flat normals and clean UVs.
// Bottom ring (b0..b3) and top ring (t0..t3) are ordered: (-x,-z), (+x,-z), (+x,+z), (-x,+z).
func mhvcAddPrism8(m *mhvcSubmesh, b0, b1, b2, b3, t0, t1, t2, t3 mhvcVec3) {
	// Top (+Y)
	m.AddFlatQuad(t3, t2, t1, t0, 0, 0, 1, 1)
	// Bottom (-Y)
	m.AddFlatQuad(b0, b1, b2, b3, 0, 0, 1, 1)
	// Front (+Z)
	m.AddFlatQuad(b3, b2, t2, t3, 0, 0, 1, 1)
	// Back (-Z)
	m.AddFlatQuad(b1, b0, t0, t1, 0, 0, 1, 1)
	// Starboard (+X)
	m.AddFlatQuad(b2, b1, t1, t2, 0, 0, 1, 1)
	// Port (-X)
	m.AddFlatQuad(b0, b3, t3, t0, 0, 0, 1, 1)
}

// mhvcAddTaperedBox adds a box centered at (cx, cz) spanning y0..y1 whose top and/or bow tapers smoothly.
func mhvcAddTaperedBox(m *mhvcSubmesh, cx, cz, y0, y1, botW, botL, topW, topL, topZShift float64) {
	if y1 <= y0 {
		return
	}
	bw, bl := botW*0.5, botL*0.5
	tw, tl := topW*0.5, topL*0.5
	tz := cz + topZShift
	mhvcAddPrism8(m,
		mhvcVec3{cx - bw, y0, cz - bl},
		mhvcVec3{cx + bw, y0, cz - bl},
		mhvcVec3{cx + bw, y0, cz + bl},
		mhvcVec3{cx - bw, y0, cz + bl},
		mhvcVec3{cx - tw, y1, tz - tl},
		mhvcVec3{cx + tw, y1, tz - tl},
		mhvcVec3{cx + tw, y1, tz + tl},
		mhvcVec3{cx - tw, y1, tz + tl},
	)
}

// mhvcAddCylinderOriented adds a cylinder/frustum along p0 -> p1 with outward normals and UVs.
func mhvcAddCylinderOriented(m *mhvcSubmesh, p0, p1 mhvcVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mhvcSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mhvcOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mhvcVec3, rad, angle float64) mhvcVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mhvcAdd(base, mhvcAdd(mhvcScale(uAxis, rad*c), mhvcScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mhvcVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mhvcAdd(mhvcScale(uAxis, c), mhvcScale(vAxis, s))
		return mhvcUnit(mhvcAdd(mhvcScale(radDir, nr), mhvcScale(wAxis, nw)))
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
		nStart := mhvcScale(wAxis, -1)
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

// mhvcAddRingDuct builds a hollow cylindrical propeller shroud/duct centered at (cx, cy, cz)
// aligned along the Z axis, with outer wall, inner wall, and front/rear end rings.
func mhvcAddRingDuct(m *mhvcSubmesh, cx, cy, cz, innerR, outerR, depth float64, segs int) {
	if segs < 8 || outerR <= innerR || depth <= 0 {
		return
	}
	z0 := cz - depth*0.5
	z1 := cz + depth*0.5

	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		// Outer cylinder wall (outward normal = (cos, sin, 0)).
		oa0 := mhvcVec3{cx + outerR*c0, cy + outerR*s0, z0}
		oa1 := mhvcVec3{cx + outerR*c1, cy + outerR*s1, z0}
		ob1 := mhvcVec3{cx + outerR*c1, cy + outerR*s1, z1}
		ob0 := mhvcVec3{cx + outerR*c0, cy + outerR*s0, z1}
		va := m.AddVertex(oa0.x, oa0.y, oa0.z, c0, s0, 0, u0, 0)
		vb := m.AddVertex(oa1.x, oa1.y, oa1.z, c1, s1, 0, u1, 0)
		vc := m.AddVertex(ob1.x, ob1.y, ob1.z, c1, s1, 0, u1, 1)
		vd := m.AddVertex(ob0.x, ob0.y, ob0.z, c0, s0, 0, u0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)

		// Inner cylinder wall (inward normal = (-cos, -sin, 0)).
		ia0 := mhvcVec3{cx + innerR*c0, cy + innerR*s0, z0}
		ia1 := mhvcVec3{cx + innerR*c1, cy + innerR*s1, z0}
		ib1 := mhvcVec3{cx + innerR*c1, cy + innerR*s1, z1}
		ib0 := mhvcVec3{cx + innerR*c0, cy + innerR*s0, z1}
		iva := m.AddVertex(ia0.x, ia0.y, ia0.z, -c0, -s0, 0, u0, 0)
		ivb := m.AddVertex(ia1.x, ia1.y, ia1.z, -c1, -s1, 0, u1, 0)
		ivc := m.AddVertex(ib1.x, ib1.y, ib1.z, -c1, -s1, 0, u1, 1)
		ivd := m.AddVertex(ib0.x, ib0.y, ib0.z, -c0, -s0, 0, u0, 1)
		m.AddTri(iva, ivc, ivb)
		m.AddTri(iva, ivd, ivc)

		// Front (+Z) ring lip.
		m.AddFlatQuad(ib0, ob0, ob1, ib1, u0, 0, u1, 1)
		// Rear (-Z) ring lip.
		m.AddFlatQuad(oa0, ia0, ia1, oa1, u0, 0, u1, 1)
	}
}

// mhvcAddPropellerUnit builds a complete rear ducted thrust fan assembly:
// pylon mount, hollow circular shroud duct, central spinner hub, pitched propeller blades,
// stator support struts, and vertical rudder vanes behind the duct.
func mhvcAddPropellerUnit(hull, metal, accent *mhvcSubmesh, cx, deckY, cz, ductR, ductDepth float64, bladeCount, rudderCount, segs int, bladePhase float64, accentRing bool) {
	cy := deckY + ductR*1.08
	outerR := ductR * 1.13

	// Support pylon connecting deck to bottom of shroud.
	pylonH := cy - outerR + ductR*0.18 - deckY
	if pylonH > 0.02 {
		mhvcAddTaperedBox(hull, cx, cz, deckY, deckY+pylonH, ductR*0.52, ductDepth*0.92, ductR*0.36, ductDepth*0.78, 0)
	}

	// Main circular shroud duct.
	mhvcAddRingDuct(metal, cx, cy, cz, ductR, outerR, ductDepth, segs)
	if accentRing {
		mhvcAddRingDuct(accent, cx, cy, cz+ductDepth*0.42, outerR*0.99, outerR*1.03, ductDepth*0.16, segs)
	}

	// Central propeller hub and aerodynamic nose cone.
	hubR := ductR * 0.20
	mhvcAddCylinderOriented(metal,
		mhvcVec3{cx, cy, cz - ductDepth*0.38},
		mhvcVec3{cx, cy, cz + ductDepth*0.26},
		hubR*0.85, hubR, 12, 0, false, true, false)
	mhvcAddCylinderOriented(metal,
		mhvcVec3{cx, cy, cz + ductDepth*0.26},
		mhvcVec3{cx, cy, cz + ductDepth*0.58},
		hubR, hubR*0.08, 12, 0, false, false, true)

	// Radial stator struts holding the hub inside the shroud.
	for i := 0; i < 3; i++ {
		ang := math.Pi/2.0 + 2.0*math.Pi*float64(i)/3.0
		p0 := mhvcVec3{cx + hubR*0.7*math.Cos(ang), cy + hubR*0.7*math.Sin(ang), cz - ductDepth*0.20}
		p1 := mhvcVec3{cx + ductR*1.02*math.Cos(ang), cy + ductR*1.02*math.Sin(ang), cz - ductDepth*0.20}
		mhvcAddCylinderOriented(metal, p0, p1, ductR*0.032, ductR*0.032, 6, 0, false, true, true)
	}

	// Pitched propeller blades.
	if bladeCount < 2 {
		bladeCount = 4
	}
	for b := 0; b < bladeCount; b++ {
		ang := bladePhase + 2.0*math.Pi*float64(b)/float64(bladeCount)
		mhvcAddPropBlade(metal, cx, cy, cz+ductDepth*0.04, hubR*0.82, ductR*0.95, ductR*0.16, ductR*0.028, ang, 0.42)
	}

	// Vertical rudder vanes mounted behind the shroud (-Z).
	if rudderCount > 0 {
		rudderH := ductR * 1.62
		rudderD := ductDepth * 0.56
		rudderT := math.Max(ductR*0.05, 0.03)
		rudderZ := cz - ductDepth*0.5 - rudderD*0.42
		for r := 0; r < rudderCount; r++ {
			offsetFrac := 0.0
			if rudderCount > 1 {
				offsetFrac = -0.52 + 1.04*float64(r)/float64(rudderCount-1)
			}
			rx := cx + offsetFrac*ductR
			mhvcAddBox(metal, rx, cy, rudderZ, rudderT, rudderH, rudderD)
			// Top & bottom rudder linkage bars back to shroud rim.
			mhvcAddBox(metal, rx, cy+rudderH*0.44, cz-ductDepth*0.42, rudderT*1.3, rudderT*1.2, ductDepth*0.46)
			mhvcAddBox(metal, rx, cy-rudderH*0.44, cz-ductDepth*0.42, rudderT*1.3, rudderT*1.2, ductDepth*0.46)
		}
	}
}

// mhvcAddPropBlade builds one twisted/pitched airfoil blade radiating from (cx, cy, cz) at angle ang.
func mhvcAddPropBlade(m *mhvcSubmesh, cx, cy, cz, rStart, rEnd, chord, thick, ang, pitchRad float64) {
	ca, sa := math.Cos(ang), math.Sin(ang)
	rad := mhvcVec3{ca, sa, 0}
	tan := mhvcVec3{-sa, ca, 0}
	ax := mhvcVec3{0, 0, 1}

	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	// Blade width direction (chord) and thickness direction tilted by pitch.
	cDir := mhvcAdd(mhvcScale(tan, cp), mhvcScale(ax, sp))
	tDir := mhvcAdd(mhvcScale(tan, -sp), mhvcScale(ax, cp))

	base := mhvcVec3{cx, cy, cz}
	p0 := mhvcAdd(base, mhvcScale(rad, rStart))
	p1 := mhvcAdd(base, mhvcScale(rad, rEnd))

	c0 := chord * 0.42
	c1 := chord * 0.58
	th0 := thick * 0.65
	th1 := thick * 0.35

	// 8 corners of the blade prism.
	b0 := mhvcAdd(p0, mhvcAdd(mhvcScale(cDir, -c0), mhvcScale(tDir, -th0)))
	b1 := mhvcAdd(p0, mhvcAdd(mhvcScale(cDir, c0), mhvcScale(tDir, -th0)))
	b2 := mhvcAdd(p0, mhvcAdd(mhvcScale(cDir, c0), mhvcScale(tDir, th0)))
	b3 := mhvcAdd(p0, mhvcAdd(mhvcScale(cDir, -c0), mhvcScale(tDir, th0)))

	t0 := mhvcAdd(p1, mhvcAdd(mhvcScale(cDir, -c1), mhvcScale(tDir, -th1)))
	t1 := mhvcAdd(p1, mhvcAdd(mhvcScale(cDir, c1), mhvcScale(tDir, -th1)))
	t2 := mhvcAdd(p1, mhvcAdd(mhvcScale(cDir, c1), mhvcScale(tDir, th1)))
	t3 := mhvcAdd(p1, mhvcAdd(mhvcScale(cDir, -c1), mhvcScale(tDir, th1)))

	mhvcAddPrism8(m, b0, b1, b2, b3, t0, t1, t2, t3)
}

// mhvcPlanformPoint evaluates a closed hovercraft perimeter loop (CCW when viewed from +Y)
// for parameter u in [0, 1), returning (x, z) inside [-halfW, halfW] x [-halfL, halfL].
// bowTaper in [0, 0.55] narrows the forward (+Z) bow while keeping the stern full width.
func mhvcPlanformPoint(u, halfW, halfL, cornerR, bowTaper float64) (float64, float64) {
	// Parameterize a superellipse-like rounded rectangle with optional bow taper.
	ang := 2.0 * math.Pi * u
	ca := math.Cos(ang)
	sa := -math.Sin(ang) // CCW from +Y: u=0 -> (+x, 0), u=0.25 -> (0, -z) ... wait:
	// Let's verify: at u=0: ca=1, sa=0 => (+x, 0). At u=0.25: ca=0, sa=-1 => (0, -z).
	// Tangent at u=0 is (0, -1). T x Up = (0,0,-1) x (0,1,0) = (+1,0,0) = outward!

	// Superellipse exponent controls corner roundness (higher = more rectangular).
	roundRatio := cornerR / math.Min(halfW, halfL)
	if roundRatio < 0.08 {
		roundRatio = 0.08
	}
	if roundRatio > 0.95 {
		roundRatio = 0.95
	}
	exp := 0.24 + 0.62*roundRatio

	sx := math.Copysign(math.Pow(math.Abs(ca), exp), ca)
	sz := math.Copysign(math.Pow(math.Abs(sa), exp), sa)

	x := sx * halfW
	z := sz * halfL

	// Taper forward bow (+Z) smoothly.
	if bowTaper > 0 && sz > 0 {
		taper := 1.0 - bowTaper*sz*sz
		x *= taper
	}
	return x, z
}

// mhvcAddPleatedSkirt builds a closed inflated rubber air-cushion skirt grounded at Y = 0
// with pleated lower fingers, an upper inflated bag lobe, and a flat underside cap.
func mhvcAddPleatedSkirt(m *mhvcSubmesh, halfW, halfL, skirtH, cornerR, bowTaper float64, segs, pleatCount int, pleatAmp float64) {
	perimSegs := segs * 2
	if perimSegs < 32 {
		perimSegs = 32
	}

	type skirtRing struct {
		y       float64
		scale   float64
		pleated bool
	}
	rings := []skirtRing{
		{y: 0.00 * skirtH, scale: 0.93, pleated: true},
		{y: 0.24 * skirtH, scale: 1.00, pleated: true},
		{y: 0.56 * skirtH, scale: 0.96, pleated: true},
		{y: 0.80 * skirtH, scale: 1.01, pleated: false},
		{y: 1.00 * skirtH, scale: 0.94, pleated: false},
	}

	evalPt := func(r skirtRing, u float64) mhvcVec3 {
		px, pz := mhvcPlanformPoint(u, halfW, halfL, cornerR, bowTaper)
		sc := r.scale
		if r.pleated && pleatCount > 0 && pleatAmp > 0 {
			sc += pleatAmp * math.Cos(2.0*math.Pi*float64(pleatCount)*u)
		}
		return mhvcVec3{px * sc, r.y, pz * sc}
	}

	for ri := 0; ri < len(rings)-1; ri++ {
		r0 := rings[ri]
		r1 := rings[ri+1]
		v0 := float64(ri) / float64(len(rings)-1)
		v1 := float64(ri+1) / float64(len(rings)-1)

		for s := 0; s < perimSegs; s++ {
			u0 := float64(s) / float64(perimSegs)
			u1 := float64(s+1) / float64(perimSegs)

			a := evalPt(r0, u0)
			b := evalPt(r0, u1)
			c := evalPt(r1, u1)
			d := evalPt(r1, u0)
			m.AddFlatQuad(a, b, c, d, u0*4.0, v0, u1*4.0, v1)
		}
	}

	// Bottom cap at Y = 0 (outward normal -Y).
	center := m.AddVertex(0, 0, 0, 0, -1, 0, 0.5, 0.5)
	ringIdx := make([]uint32, perimSegs+1)
	for s := 0; s <= perimSegs; s++ {
		u := float64(s) / float64(perimSegs)
		pt := evalPt(rings[0], u)
		ringIdx[s] = m.AddVertex(pt.x, 0, pt.z, 0, -1, 0, 0.5+0.5*pt.x/halfW, 0.5+0.5*pt.z/halfL)
	}
	for s := 0; s < perimSegs; s++ {
		m.AddTri(center, ringIdx[s+1], ringIdx[s])
	}

	// Top seal cap at Y = skirtH (outward normal +Y) so hull seams are watertight.
	topCenter := m.AddVertex(0, skirtH, 0, 0, 1, 0, 0.5, 0.5)
	topRing := make([]uint32, perimSegs+1)
	lastRing := rings[len(rings)-1]
	for s := 0; s <= perimSegs; s++ {
		u := float64(s) / float64(perimSegs)
		pt := evalPt(lastRing, u)
		topRing[s] = m.AddVertex(pt.x, skirtH, pt.z, 0, 1, 0, 0.5+0.5*pt.x/halfW, 0.5+0.5*pt.z/halfL)
	}
	for s := 0; s < perimSegs; s++ {
		m.AddTri(topCenter, topRing[s], topRing[s+1])
	}
}

// mhvcAddHullDeck builds a perimeter-matched solid hull deck slab from y0 to y1.
func mhvcAddHullDeck(m *mhvcSubmesh, halfW, halfL, y0, y1, cornerR, bowTaper, topScale float64, segs int) {
	perimSegs := segs * 2
	if perimSegs < 24 {
		perimSegs = 24
	}
	for s := 0; s < perimSegs; s++ {
		u0 := float64(s) / float64(perimSegs)
		u1 := float64(s+1) / float64(perimSegs)
		x0, z0 := mhvcPlanformPoint(u0, halfW, halfL, cornerR, bowTaper)
		x1, z1 := mhvcPlanformPoint(u1, halfW, halfL, cornerR, bowTaper)

		a := mhvcVec3{x0, y0, z0}
		b := mhvcVec3{x1, y0, z1}
		c := mhvcVec3{x1 * topScale, y1, z1 * topScale}
		d := mhvcVec3{x0 * topScale, y1, z0 * topScale}
		m.AddFlatQuad(a, b, c, d, u0*3.0, 0, u1*3.0, 1)
	}
	// Top deck cap (+Y).
	tc := m.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
	tRing := make([]uint32, perimSegs+1)
	for s := 0; s <= perimSegs; s++ {
		u := float64(s) / float64(perimSegs)
		x, z := mhvcPlanformPoint(u, halfW*topScale, halfL*topScale, cornerR, bowTaper)
		tRing[s] = m.AddVertex(x, y1, z, 0, 1, 0, 0.5+0.5*x/halfW, 0.5+0.5*z/halfL)
	}
	for s := 0; s < perimSegs; s++ {
		m.AddTri(tc, tRing[s], tRing[s+1])
	}
	// Bottom deck cap (-Y).
	bc := m.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
	bRing := make([]uint32, perimSegs+1)
	for s := 0; s <= perimSegs; s++ {
		u := float64(s) / float64(perimSegs)
		x, z := mhvcPlanformPoint(u, halfW, halfL, cornerR, bowTaper)
		bRing[s] = m.AddVertex(x, y0, z, 0, -1, 0, 0.5+0.5*x/halfW, 0.5+0.5*z/halfL)
	}
	for s := 0; s < perimSegs; s++ {
		m.AddTri(bc, bRing[s+1], bRing[s])
	}
}

// mhvcFanXPositions returns symmetrically spaced X coordinates across spanW for fanCount fans.
func mhvcFanXPositions(fanCount int, spanW float64) []float64 {
	if fanCount <= 1 {
		return []float64{0}
	}
	xs := make([]float64, fanCount)
	for i := 0; i < fanCount; i++ {
		t := float64(i)/float64(fanCount-1) - 0.5
		xs[i] = t * spanW
	}
	return xs
}

// ---------------------------------------------------------------------------
// Preset builders
// ---------------------------------------------------------------------------

// mhvcBuildMilitary constructs a wide amphibious LCAC assault hovercraft:
// segmented pleated black rubber air-cushion skirt, flat armored cargo well deck,
// articulated bow ramp, starboard control bridge with radar mast, port machinery housing,
// twin/multi rear shrouded thrust propellers with rudder vanes, and bow thrusters.
func mhvcBuildMilitary(cfg mhvcNormalizedOpts, rng *mhvcRNG, ms *mhvcMeshSet) {
	L, W, H, S := cfg.length, cfg.width, cfg.height, cfg.skirtHeight
	halfL, halfW := L*0.5, W*0.5
	segs := cfg.segments

	// 1. Segmented inflated rubber air-cushion skirt (Y = 0..S).
	mhvcAddPleatedSkirt(ms.skirt, halfW, halfL*0.92, S, W*0.18, 0.04, segs, 36, 0.022)

	// 2. Heavy flat armored hull deck slab.
	deckY := S + (H-S)*0.12
	mhvcAddHullDeck(ms.hull, halfW*0.96, halfL*0.88, S*0.97, deckY, W*0.14, 0.03, 0.99, segs)

	// Side rub-rail bumper strip in accent color.
	mhvcAddBox(ms.accent, -halfW*0.955, S+(deckY-S)*0.5, 0, W*0.025, (deckY-S)*0.42, L*0.76)
	mhvcAddBox(ms.accent, halfW*0.955, S+(deckY-S)*0.5, 0, W*0.025, (deckY-S)*0.42, L*0.76)

	// 3. Open central cargo well deck with raised port/starboard armored machinery sponsons.
	sponsonW := W * 0.21
	sponsonH := (H - deckY) * 0.30
	sponsonL := L * 0.72
	for _, sign := range []float64{-1, 1} {
		sx := sign * (halfW*0.92 - sponsonW*0.5)
		mhvcAddTaperedBox(ms.hull, sx, -L*0.02, deckY, deckY+sponsonH, sponsonW, sponsonL, sponsonW*0.88, sponsonL*0.94, 0)
		// Armored louver intake grilles along outer sponson wall.
		for k := 0; k < 4; k++ {
			kz := -L*0.24 + float64(k)*L*0.14
			mhvcAddBox(ms.metal, sx+sign*sponsonW*0.47, deckY+sponsonH*0.55, kz, W*0.015, sponsonH*0.42, L*0.085)
		}
	}

	// Non-skid metallic cargo well floor plates + tie-down rails.
	wellW := W*0.92 - sponsonW*2.04
	mhvcAddBox(ms.metal, 0, deckY+0.02, L*0.02, wellW*0.96, 0.04, L*0.72)
	for _, sign := range []float64{-1, 1} {
		mhvcAddBox(ms.accent, sign*wellW*0.46, deckY+0.045, L*0.02, wellW*0.03, 0.02, L*0.70)
	}

	// 4. Bow assault ramp (+Z) with reinforced ribs and hydraulic hinges.
	rampW := wellW * 0.96
	rampL := L * 0.14
	rampBaseZ := halfL * 0.84
	rampPitch := 0.24 + rng.Float64()*0.18 // Subtle deterministic ramp angle variation.
	rampTipZ := rampBaseZ + rampL*math.Cos(rampPitch)
	if rampTipZ > halfL {
		rampTipZ = halfL
	}
	rampTipY := deckY + rampL*math.Sin(rampPitch)
	rampThick := math.Max(0.14, (H-S)*0.04)
	mhvcAddPrism8(ms.hull,
		mhvcVec3{-rampW * 0.5, deckY - rampThick*0.4, rampBaseZ},
		mhvcVec3{rampW * 0.5, deckY - rampThick*0.4, rampBaseZ},
		mhvcVec3{rampW * 0.5, rampTipY - rampThick, rampTipZ},
		mhvcVec3{-rampW * 0.5, rampTipY - rampThick, rampTipZ},
		mhvcVec3{-rampW * 0.5, deckY + rampThick*0.6, rampBaseZ},
		mhvcVec3{rampW * 0.5, deckY + rampThick*0.6, rampBaseZ},
		mhvcVec3{rampW * 0.5, rampTipY, rampTipZ},
		mhvcVec3{-rampW * 0.5, rampTipY, rampTipZ},
	)
	// Warning stripe along top edge of bow ramp + hinge cylinders.
	mhvcAddBox(ms.accent, 0, rampTipY+0.02, rampTipZ-0.06, rampW*0.94, 0.05, 0.14)
	for _, sign := range []float64{-1, 1} {
		hx := sign * rampW * 0.44
		mhvcAddCylinderOriented(ms.metal,
			mhvcVec3{hx, deckY + 0.08, rampBaseZ - 0.18},
			mhvcVec3{hx, rampTipY - 0.05, rampTipZ - 0.08},
			rampThick*0.35, rampThick*0.30, 8, 0, false, true, true)
	}

	// Rear stern transom ramp wall.
	mhvcAddBox(ms.hull, 0, deckY+sponsonH*0.38, -halfL*0.84, wellW*0.98, sponsonH*0.76, L*0.025)

	// Deterministic armored cargo crates strapped in well deck.
	crateCount := 2
	for c := 0; c < crateCount; c++ {
		cz := -L*0.08 + float64(c)*L*0.24 + (rng.Float64()-0.5)*L*0.04
		cx := (rng.Float64() - 0.5) * wellW * 0.22
		cw := wellW * (0.34 + rng.Float64()*0.08)
		cl := L * 0.14
		ch := sponsonH * (0.72 + rng.Float64()*0.18)
		mhvcAddBox(ms.hull, cx, deckY+0.04+ch*0.5, cz, cw, ch, cl)
		mhvcAddBox(ms.accent, cx, deckY+0.04+ch*0.85, cz, cw*1.02, ch*0.09, cl*1.02)
	}

	// 5. Starboard (+X) armored control bridge / wheelhouse + radar mast reaching exact Y = H.
	bridgeW := sponsonW * 1.18
	bridgeL := L * 0.22
	bridgeX := halfW*0.92 - sponsonW*0.52
	bridgeZ := L * 0.16
	bridgeBaseY := deckY + sponsonH
	bridgeTopY := bridgeBaseY + (H-bridgeBaseY)*0.56
	mhvcAddTaperedBox(ms.hull, bridgeX, bridgeZ, bridgeBaseY, bridgeTopY, bridgeW, bridgeL, bridgeW*0.90, bridgeL*0.84, -L*0.015)

	// Raked bridge windshield & side armored glass panes.
	winY := bridgeBaseY + (bridgeTopY-bridgeBaseY)*0.58
	winH := (bridgeTopY - bridgeBaseY) * 0.36
	mhvcAddBox(ms.glass, bridgeX, winY, bridgeZ+bridgeL*0.44, bridgeW*0.76, winH, L*0.016)
	mhvcAddBox(ms.glass, bridgeX+bridgeW*0.46, winY, bridgeZ+bridgeL*0.06, W*0.014, winH, bridgeL*0.54)
	mhvcAddBox(ms.glass, bridgeX-bridgeW*0.46, winY, bridgeZ+bridgeL*0.06, W*0.014, winH, bridgeL*0.54)

	// Radar mast on bridge roof reaching exact Y = H.
	mastBase := mhvcVec3{bridgeX, bridgeTopY, bridgeZ - bridgeL*0.12}
	mastTop := mhvcVec3{bridgeX, H, bridgeZ - bridgeL*0.12}
	mhvcAddCylinderOriented(ms.metal, mastBase, mastTop, W*0.012, W*0.006, 8, 0, false, true, true)
	// Spinning radar scanner bar.
	radarY := bridgeTopY + (H-bridgeTopY)*0.68
	mhvcAddBox(ms.metal, bridgeX, radarY, bridgeZ-bridgeL*0.12, bridgeW*0.72, (H-bridgeTopY)*0.09, L*0.018)
	// Emissive masthead & port/starboard bridge nav lights.
	mhvcAddCylinderOriented(ms.emissive,
		mhvcVec3{bridgeX, H - (H-bridgeTopY)*0.10, bridgeZ - bridgeL*0.12},
		mhvcVec3{bridgeX, H, bridgeZ - bridgeL*0.12},
		W*0.014, W*0.010, 8, 0, false, true, true)
	mhvcAddBox(ms.emissive, bridgeX+bridgeW*0.48, bridgeTopY-0.06, bridgeZ+bridgeL*0.36, 0.14, 0.14, 0.18)
	mhvcAddBox(ms.emissive, -halfW*0.86, deckY+sponsonH+0.10, L*0.28, 0.14, 0.14, 0.18)

	// 6. Port (-X) auxiliary turbine exhaust stacks + rotating forward bow thrusters.
	portX := -halfW*0.92 + sponsonW*0.5
	for i := 0; i < 2; i++ {
		ez := -L*0.05 + float64(i)*L*0.14
		mhvcAddCylinderOriented(ms.metal,
			mhvcVec3{portX, deckY + sponsonH, ez},
			mhvcVec3{portX, deckY + sponsonH + (H-deckY)*0.24, ez - L*0.02},
			W*0.022, W*0.020, 10, 0, false, false, true)
	}
	for _, sign := range []float64{-1, 1} {
		tx := sign * (halfW*0.92 - sponsonW*0.5)
		tz := L * 0.34
		mhvcAddCylinderOriented(ms.metal,
			mhvcVec3{tx, deckY + sponsonH, tz},
			mhvcVec3{tx, deckY + sponsonH + (H-deckY)*0.16, tz},
			W*0.036, W*0.032, 12, 0, false, false, true)
		mhvcAddCylinderOriented(ms.metal,
			mhvcVec3{tx, deckY + sponsonH + (H-deckY)*0.12, tz},
			mhvcVec3{tx + sign*W*0.05, deckY + sponsonH + (H-deckY)*0.12, tz + L*0.04},
			W*0.028, W*0.022, 10, 0, false, false, true)
	}

	// 7. Rear shrouded thrust propellers with vertical rudder vanes.
	fanSpan := W * 0.56
	if cfg.fanCount == 1 {
		fanSpan = 0
	}
	maxDuctR := math.Min((H-deckY)*0.40, (W*0.78)/(float64(cfg.fanCount)*2.45))
	ductDepth := L * 0.085
	fanZ := -halfL*0.76 + ductDepth*0.4
	for i, fx := range mhvcFanXPositions(cfg.fanCount, fanSpan) {
		phase := rng.Float64()*math.Pi*0.5 + float64(i)*0.4
		mhvcAddPropellerUnit(ms.hull, ms.metal, ms.accent, fx, deckY, fanZ, maxDuctR, ductDepth, 4, 2, segs, phase, true)
	}
}

// mhvcBuildRescue constructs a high-visibility orange-and-white coast guard rescue hovercraft:
// tapered-bow pleated skirt, enclosed glazed cabin, roof emergency lightbar, bow grab rails,
// and rear ducted fans with rudder vanes.
func mhvcBuildRescue(cfg mhvcNormalizedOpts, rng *mhvcRNG, ms *mhvcMeshSet) {
	L, W, H, S := cfg.length, cfg.width, cfg.height, cfg.skirtHeight
	halfL, halfW := L*0.5, W*0.5
	segs := cfg.segments

	// 1. Tapered-bow pleated rubber air-cushion skirt (Y = 0..S).
	mhvcAddPleatedSkirt(ms.skirt, halfW, halfL, S, W*0.36, 0.24, segs, 28, 0.024)

	// 2. White marine hull deck with high-visibility orange rub-strake & rescue stripes.
	deckY := S + (H-S)*0.14
	mhvcAddHullDeck(ms.hull, halfW*0.95, halfL*0.94, S*0.97, deckY, W*0.34, 0.22, 0.96, segs)
	// High-visibility orange perimeter fender band.
	mhvcAddHullDeck(ms.accent, halfW*0.965, halfL*0.955, S*0.98, S+(deckY-S)*0.48, W*0.34, 0.22, 1.0, segs)

	// 3. Enclosed aerodynamic glazed rescue cabin.
	cabinW := W * 0.62
	cabinL := L * 0.48
	cabinZ := L * 0.06
	cabinTopY := deckY + (H-deckY)*0.66
	mhvcAddTaperedBox(ms.hull, 0, cabinZ, deckY, cabinTopY, cabinW, cabinL, cabinW*0.80, cabinL*0.78, -L*0.03)

	// High-vis orange rescue stripes on cabin sides and roof.
	mhvcAddBox(ms.accent, 0, cabinTopY+0.015, cabinZ-L*0.03, cabinW*0.76, 0.03, cabinL*0.24)
	for _, sign := range []float64{-1, 1} {
		mhvcAddBox(ms.accent, sign*cabinW*0.465, deckY+(cabinTopY-deckY)*0.24, cabinZ, W*0.018, (cabinTopY-deckY)*0.18, cabinL*0.78)
	}

	// Raked panoramic windshield & side observation windows.
	winY := deckY + (cabinTopY-deckY)*0.62
	winH := (cabinTopY - deckY) * 0.38
	mhvcAddTaperedBox(ms.glass, 0, cabinZ+cabinL*0.42, winY-winH*0.5, winY+winH*0.5, cabinW*0.78, L*0.045, cabinW*0.68, L*0.03, -L*0.045)
	for _, sign := range []float64{-1, 1} {
		mhvcAddBox(ms.glass, sign*cabinW*0.455, winY, cabinZ+cabinL*0.02, W*0.018, winH*0.86, cabinL*0.56)
	}

	// 4. Roof emergency lightbar, searchlight, radar pod, and VHF whip antenna reaching Y = H.
	barY := cabinTopY + (H-cabinTopY)*0.20
	barH := (H - cabinTopY) * 0.20
	barZ := cabinZ + cabinL*0.18
	mhvcAddBox(ms.metal, 0, cabinTopY+barH*0.35, barZ, cabinW*0.58, barH*0.5, L*0.025)
	mhvcAddBox(ms.emissive, 0, barY+barH*0.5, barZ, cabinW*0.56, barH, L*0.042)

	// Radar dome behind lightbar.
	radomeZ := cabinZ - cabinL*0.12
	mhvcAddCylinderOriented(ms.hull,
		mhvcVec3{0, cabinTopY, radomeZ},
		mhvcVec3{0, cabinTopY + (H-cabinTopY)*0.34, radomeZ},
		W*0.065, W*0.055, 14, 0, false, false, true)
	// VHF antenna mast reaching exact Y = H.
	antX := cabinW * 0.28 * (0.8 + rng.Float64()*0.3)
	mhvcAddCylinderOriented(ms.metal,
		mhvcVec3{antX, cabinTopY, radomeZ - L*0.06},
		mhvcVec3{antX, H, radomeZ - L*0.06},
		W*0.008, W*0.004, 6, 0, false, false, true)

	// 5. Bow stainless steel grab rails & tow bollard.
	railH := (H - deckY) * 0.24
	railR := math.Max(W*0.009, 0.022)
	for _, sign := range []float64{-1, 1} {
		pBack := mhvcVec3{sign * W * 0.34, deckY + railH, L * 0.30}
		pMid := mhvcVec3{sign * W * 0.26, deckY + railH, L * 0.41}
		pBow := mhvcVec3{sign * W * 0.10, deckY + railH, L * 0.455}
		// Stanchions.
		for _, p := range []mhvcVec3{pBack, pMid, pBow} {
			mhvcAddCylinderOriented(ms.metal, mhvcVec3{p.x, deckY, p.z}, p, railR, railR, 6, 0, false, false, true)
		}
		// Top rail segments.
		mhvcAddCylinderOriented(ms.metal, pBack, pMid, railR, railR, 6, 0, false, true, true)
		mhvcAddCylinderOriented(ms.metal, pMid, pBow, railR, railR, 6, 0, false, true, true)
	}
	// Bow crossbar & tow bollard.
	mhvcAddCylinderOriented(ms.metal,
		mhvcVec3{-W * 0.10, deckY + railH, L * 0.455},
		mhvcVec3{W * 0.10, deckY + railH, L * 0.455},
		railR, railR, 6, 0, false, true, true)
	mhvcAddCylinderOriented(ms.metal,
		mhvcVec3{0, deckY, L * 0.40},
		mhvcVec3{0, deckY + railH*0.55, L * 0.40},
		W*0.024, W*0.020, 10, 0, false, false, true)

	// Emissive bow headlights.
	for _, sign := range []float64{-1, 1} {
		mhvcAddBox(ms.emissive, sign*W*0.18, deckY+0.08, L*0.43, W*0.04, 0.08, 0.06)
	}

	// 6. Rear ducted propulsion fans.
	fanSpan := W * 0.46
	if cfg.fanCount == 1 {
		fanSpan = 0
	}
	maxDuctR := math.Min((H-deckY)*0.36, (W*0.76)/(float64(cfg.fanCount)*2.4))
	ductDepth := L * 0.095
	fanZ := -halfL*0.76 + ductDepth*0.4
	for i, fx := range mhvcFanXPositions(cfg.fanCount, fanSpan) {
		phase := rng.Float64()*math.Pi*0.5 + float64(i)*0.6
		mhvcAddPropellerUnit(ms.hull, ms.metal, ms.accent, fx, deckY, fanZ, maxDuctR, ductDepth, 4, 2, segs, phase, true)
	}
}

// mhvcBuildSwamp constructs a compact open-cockpit marsh/bayou airboat hovercraft:
// pleated rubber skirt, low-profile olive hull, open cockpit with bucket seats,
// low windscreen, tubular roll bar, bow spotlight, and large rear caged propeller.
func mhvcBuildSwamp(cfg mhvcNormalizedOpts, rng *mhvcRNG, ms *mhvcMeshSet) {
	L, W, H, S := cfg.length, cfg.width, cfg.height, cfg.skirtHeight
	halfL, halfW := L*0.5, W*0.5
	segs := cfg.segments

	// 1. Compact pleated rubber air-cushion skirt (Y = 0..S).
	mhvcAddPleatedSkirt(ms.skirt, halfW, halfL, S, W*0.42, 0.22, segs, 22, 0.026)

	// 2. Low-profile flat aluminum hull deck.
	deckY := S + (H-S)*0.14
	mhvcAddHullDeck(ms.hull, halfW*0.95, halfL*0.94, S*0.97, deckY, W*0.38, 0.20, 0.97, segs)

	// Safety-yellow trim stripes along hull flanks.
	for _, sign := range []float64{-1, 1} {
		mhvcAddBox(ms.accent, sign*halfW*0.92, S+(deckY-S)*0.55, -L*0.02, W*0.025, (deckY-S)*0.35, L*0.58)
	}

	// 3. Open cockpit tub with low side gunwales, seats, steering console, and raked windscreen.
	cockpitW := W * 0.62
	cockpitL := L * 0.44
	cockpitZ := L * 0.08
	gunwaleH := (H - deckY) * 0.20
	for _, sign := range []float64{-1, 1} {
		mhvcAddBox(ms.hull, sign*cockpitW*0.50, deckY+gunwaleH*0.5, cockpitZ, W*0.045, gunwaleH, cockpitL)
	}
	// Front cowl & dashboard console.
	mhvcAddTaperedBox(ms.hull, 0, cockpitZ+cockpitL*0.42, deckY, deckY+gunwaleH*1.25, cockpitW*0.96, L*0.14, cockpitW*0.86, L*0.09, -L*0.02)
	// Raked low plexiglass windscreen.
	mhvcAddTaperedBox(ms.glass, 0, cockpitZ+cockpitL*0.34, deckY+gunwaleH*1.18, deckY+gunwaleH*2.05, cockpitW*0.84, L*0.04, cockpitW*0.76, L*0.02, -L*0.06)

	// Pilot & passenger seats + steering column.
	for _, sign := range []float64{-1, 1} {
		sx := sign * cockpitW * 0.22
		mhvcAddBox(ms.skirt, sx, deckY+gunwaleH*0.45, cockpitZ-L*0.04, cockpitW*0.34, gunwaleH*0.30, L*0.12)
		mhvcAddBox(ms.skirt, sx, deckY+gunwaleH*1.05, cockpitZ-L*0.09, cockpitW*0.32, gunwaleH*1.15, L*0.04)
	}
	mhvcAddCylinderOriented(ms.metal,
		mhvcVec3{-cockpitW * 0.22, deckY + gunwaleH*0.6, cockpitZ + L*0.12},
		mhvcVec3{-cockpitW * 0.22, deckY + gunwaleH*1.3, cockpitZ + L*0.05},
		W*0.015, W*0.012, 8, 0, false, true, true)

	// 4. Tubular steel roll bar arching over the cockpit.
	barR := math.Max(W*0.016, 0.026)
	rollTopY := deckY + (H-deckY)*0.76
	rollZ := cockpitZ - cockpitL*0.32
	for _, sign := range []float64{-1, 1} {
		pBot := mhvcVec3{sign * cockpitW * 0.48, deckY, rollZ}
		pTop := mhvcVec3{sign * cockpitW * 0.40, rollTopY, rollZ}
		pBrace := mhvcVec3{sign * cockpitW * 0.44, deckY, rollZ - L*0.16}
		mhvcAddCylinderOriented(ms.metal, pBot, pTop, barR, barR, 8, 0, false, false, true)
		mhvcAddCylinderOriented(ms.metal, pBrace, pTop, barR*0.85, barR*0.85, 8, 0, false, false, true)
	}
	mhvcAddCylinderOriented(ms.metal,
		mhvcVec3{-cockpitW * 0.40, rollTopY, rollZ},
		mhvcVec3{cockpitW * 0.40, rollTopY, rollZ},
		barR, barR, 8, 0, false, true, true)

	// 5. Bow spotlight (mounted on foredeck) + roll-bar work lamp (emissive).
	spotZ := L * 0.41
	mhvcAddCylinderOriented(ms.metal,
		mhvcVec3{0, deckY, spotZ},
		mhvcVec3{0, deckY + gunwaleH*0.85, spotZ},
		W*0.022, W*0.018, 8, 0, false, false, true)
	mhvcAddCylinderOriented(ms.accent,
		mhvcVec3{0, deckY + gunwaleH*0.95, spotZ - L*0.025},
		mhvcVec3{0, deckY + gunwaleH*0.95, spotZ + L*0.025},
		W*0.055, W*0.068, 12, 0, false, true, false)
	mhvcAddCylinderOriented(ms.emissive,
		mhvcVec3{0, deckY + gunwaleH*0.95, spotZ + L*0.024},
		mhvcVec3{0, deckY + gunwaleH*0.95, spotZ + L*0.036},
		W*0.062, W*0.058, 12, 0, false, false, true)

	// 6. Exposed rear engine block + large caged pusher propeller(s) reaching Y = H.
	engZ := -L * 0.20
	mhvcAddBox(ms.metal, 0, deckY+gunwaleH*0.65, engZ, W*0.26, gunwaleH*1.3, L*0.16)

	fanSpan := W * 0.44
	if cfg.fanCount == 1 {
		fanSpan = 0
	}
	cageR := math.Min((H-deckY)*0.47, (W*0.86)/(float64(cfg.fanCount)*2.15))
	cageCY := H - cageR*1.04
	if cageCY-cageR < deckY+0.04 {
		cageCY = deckY + cageR + 0.04
	}
	fanZ := -halfL * 0.74
	cageDepth := L * 0.11

	for i, fx := range mhvcFanXPositions(cfg.fanCount, fanSpan) {
		// Engine tripod struts to propeller hub.
		hub := mhvcVec3{fx, cageCY, fanZ}
		for _, sign := range []float64{-1, 1} {
			mhvcAddCylinderOriented(ms.metal,
				mhvcVec3{fx + sign*cageR*0.55, deckY, fanZ + L*0.09},
				hub, barR*0.75, barR*0.75, 6, 0, false, true, true)
		}
		// Wire-frame safety cage: front & rear thin outer rings + radial guard spokes.
		ringThick := math.Max(cageR*0.045, 0.022)
		mhvcAddRingDuct(ms.metal, fx, cageCY, fanZ+cageDepth*0.42, cageR, cageR+ringThick, ringThick*1.4, segs)
		mhvcAddRingDuct(ms.metal, fx, cageCY, fanZ-cageDepth*0.42, cageR, cageR+ringThick, ringThick*1.4, segs)
		mhvcAddRingDuct(ms.accent, fx, cageCY, fanZ, cageR*1.005, cageR+ringThick*1.15, ringThick*1.1, segs)

		spokes := 8
		for s := 0; s < spokes; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(spokes)
			ca, sa := math.Cos(a), math.Sin(a)
			pF := mhvcVec3{fx + cageR*ca, cageCY + cageR*sa, fanZ + cageDepth*0.42}
			pB := mhvcVec3{fx + cageR*ca, cageCY + cageR*sa, fanZ - cageDepth*0.42}
			mhvcAddCylinderOriented(ms.metal, pF, pB, ringThick*0.45, ringThick*0.45, 6, 0, false, true, true)
		}

		// Hub + 3 pitched airboat propeller blades.
		hubR := cageR * 0.14
		mhvcAddCylinderOriented(ms.metal,
			mhvcVec3{fx, cageCY, fanZ - cageDepth*0.28},
			mhvcVec3{fx, cageCY, fanZ + cageDepth*0.28},
			hubR, hubR*0.7, 10, 0, false, true, true)
		phase := rng.Float64()*math.Pi*0.66 + float64(i)*0.5
		for b := 0; b < 3; b++ {
			ang := phase + 2.0*math.Pi*float64(b)/3.0
			mhvcAddPropBlade(ms.metal, fx, cageCY, fanZ, hubR*0.8, cageR*0.92, cageR*0.15, cageR*0.025, ang, 0.38)
		}

		// Dual airboat rudders behind the cage.
		for _, sign := range []float64{-1, 1} {
			rx := fx + sign*cageR*0.42
			mhvcAddBox(ms.accent, rx, cageCY, fanZ-cageDepth*0.78, ringThick*1.2, cageR*1.45, L*0.075)
		}
	}
}

// mhvcBuildFerry constructs a streamlined passenger commuter hovercraft:
// wide pleated skirt, side boarding sponsons with handrails, long panoramic glazed cabin,
// raised forward helm blister, roof HVAC/radar mast, and quad rear ducted fans.
func mhvcBuildFerry(cfg mhvcNormalizedOpts, rng *mhvcRNG, ms *mhvcMeshSet) {
	L, W, H, S := cfg.length, cfg.width, cfg.height, cfg.skirtHeight
	halfL, halfW := L*0.5, W*0.5
	segs := cfg.segments

	// 1. Long streamlined pleated rubber air-cushion skirt (Y = 0..S).
	mhvcAddPleatedSkirt(ms.skirt, halfW, halfL, S, W*0.32, 0.26, segs, 36, 0.020)

	// 2. Main passenger hull deck with nautical accent lower waterline band.
	deckY := S + (H-S)*0.12
	mhvcAddHullDeck(ms.hull, halfW*0.96, halfL*0.95, S*0.97, deckY, W*0.30, 0.24, 0.98, segs)
	mhvcAddHullDeck(ms.accent, halfW*0.97, halfL*0.96, S*0.98, S+(deckY-S)*0.44, W*0.30, 0.24, 1.0, segs)

	// 3. Raised side boarding sponsons (embarkation walkways) with metal safety rails.
	sponsonW := W * 0.13
	sponsonH := (H - deckY) * 0.14
	sponsonL := L * 0.62
	for _, sign := range []float64{-1, 1} {
		sx := sign * (halfW*0.90 - sponsonW*0.5)
		mhvcAddBox(ms.hull, sx, deckY+sponsonH*0.5, L*0.02, sponsonW, sponsonH, sponsonL)
		mhvcAddBox(ms.accent, sx+sign*sponsonW*0.48, deckY+sponsonH*0.65, L*0.02, W*0.014, sponsonH*0.35, sponsonL*0.96)
		// Boarding safety rail along outer walkway edge.
		railY := deckY + sponsonH + (H-deckY)*0.14
		railX := sx + sign*sponsonW*0.40
		railR := math.Max(W*0.005, 0.025)
		mhvcAddCylinderOriented(ms.metal,
			mhvcVec3{railX, railY, -sponsonL*0.45 + L*0.02},
			mhvcVec3{railX, railY, sponsonL*0.45 + L*0.02},
			railR, railR, 6, 0, false, true, true)
		for p := 0; p < 5; p++ {
			pz := -sponsonL*0.45 + L*0.02 + float64(p)*sponsonL*0.90/4.0
			mhvcAddCylinderOriented(ms.metal,
				mhvcVec3{railX, deckY + sponsonH, pz},
				mhvcVec3{railX, railY, pz},
				railR, railR, 6, 0, false, false, true)
		}
	}

	// 4. Wide streamlined passenger cabin with continuous panoramic windows.
	cabinW := W * 0.68
	cabinL := L * 0.64
	cabinZ := L * 0.05
	cabinTopY := deckY + (H-deckY)*0.54
	mhvcAddTaperedBox(ms.hull, 0, cabinZ, deckY, cabinTopY, cabinW, cabinL, cabinW*0.88, cabinL*0.86, -L*0.02)

	// Continuous panoramic side & forward windows.
	winY := deckY + (cabinTopY-deckY)*0.58
	winH := (cabinTopY - deckY) * 0.42
	for _, sign := range []float64{-1, 1} {
		mhvcAddBox(ms.glass, sign*cabinW*0.478, winY, cabinZ, W*0.018, winH, cabinL*0.78)
		// Nautical stripe beneath window band.
		mhvcAddBox(ms.accent, sign*cabinW*0.482, deckY+(cabinTopY-deckY)*0.22, cabinZ, W*0.018, (cabinTopY-deckY)*0.14, cabinL*0.86)
	}
	mhvcAddTaperedBox(ms.glass, 0, cabinZ+cabinL*0.455, winY-winH*0.5, winY+winH*0.5, cabinW*0.82, L*0.04, cabinW*0.74, L*0.025, -L*0.04)

	// 5. Raised upper helm / pilot cockpit blister on forward cabin roof.
	helmW := cabinW * 0.46
	helmL := L * 0.16
	helmZ := cabinZ + cabinL*0.18
	helmTopY := cabinTopY + (H-cabinTopY)*0.52
	mhvcAddTaperedBox(ms.hull, 0, helmZ, cabinTopY, helmTopY, helmW, helmL, helmW*0.80, helmL*0.74, -L*0.015)
	mhvcAddBox(ms.glass, 0, cabinTopY+(helmTopY-cabinTopY)*0.58, helmZ+helmL*0.40, helmW*0.72, (helmTopY-cabinTopY)*0.40, L*0.018)
	for _, sign := range []float64{-1, 1} {
		mhvcAddBox(ms.glass, sign*helmW*0.45, cabinTopY+(helmTopY-cabinTopY)*0.58, helmZ+helmL*0.04, W*0.014, (helmTopY-cabinTopY)*0.38, helmL*0.52)
	}

	// Roof HVAC pods behind helm + radar mast reaching exact Y = H.
	for i := 0; i < 2; i++ {
		hz := cabinZ - L*0.05 - float64(i)*L*0.12
		mhvcAddBox(ms.metal, 0, cabinTopY+(H-cabinTopY)*0.12, hz, cabinW*0.36, (H-cabinTopY)*0.22, L*0.08)
	}
	mastZ := helmZ - helmL*0.18
	mhvcAddCylinderOriented(ms.metal,
		mhvcVec3{0, helmTopY, mastZ},
		mhvcVec3{0, H, mastZ},
		W*0.012, W*0.007, 8, 0, false, false, true)
	mhvcAddBox(ms.metal, 0, helmTopY+(H-helmTopY)*0.62, mastZ, helmW*0.58, (H-helmTopY)*0.10, L*0.018)
	// Emissive masthead beacon + bow nav lights.
	mhvcAddCylinderOriented(ms.emissive,
		mhvcVec3{0, H - (H-helmTopY)*0.14, mastZ},
		mhvcVec3{0, H, mastZ},
		W*0.014, W*0.010, 8, 0, false, true, true)
	for _, sign := range []float64{-1, 1} {
		mhvcAddBox(ms.emissive, sign*cabinW*0.46, cabinTopY+0.06, cabinZ+cabinL*0.34, 0.16, 0.12, 0.16)
	}

	// 6. Quad (or FanCount) rear ducted fan units across the wide stern.
	fanSpan := W * 0.68
	if cfg.fanCount == 1 {
		fanSpan = 0
	}
	maxDuctR := math.Min((H-deckY)*0.32, (W*0.86)/(float64(cfg.fanCount)*2.35))
	ductDepth := L * 0.075
	fanZ := -halfL*0.80 + ductDepth*0.4
	for i, fx := range mhvcFanXPositions(cfg.fanCount, fanSpan) {
		phase := rng.Float64()*math.Pi*0.5 + float64(i)*0.35
		mhvcAddPropellerUnit(ms.hull, ms.metal, ms.accent, fx, deckY, fanZ, maxDuctR, ductDepth, 4, 2, segs, phase, true)
	}
}

// mhvcBuildSciFi constructs a sleek angular anti-grav desert repulsor skiff:
// faceted repulsor plenum with glowing cyan skirt vents and landing skids,
// wedged composite armor hull, forward sensor prongs, polarized canopy,
// dorsal stabilizer fin, and rear ion tail thrusters.
func mhvcBuildSciFi(cfg mhvcNormalizedOpts, rng *mhvcRNG, ms *mhvcMeshSet) {
	L, W, H, S := cfg.length, cfg.width, cfg.height, cfg.skirtHeight
	halfL, halfW := L*0.5, W*0.5
	segs := cfg.segments

	// 1. Landing skids touching Y = 0 + angular faceted repulsor skirt plenum (Y = 0.25*S..S).
	skidY := S * 0.26
	for _, sign := range []float64{-1, 1} {
		sx := sign * halfW * 0.62
		mhvcAddBox(ms.metal, sx, skidY*0.35, -L*0.02, W*0.055, skidY*0.70, L*0.62)
		// Struts up into plenum.
		for _, sz := range []float64{-L * 0.22, L * 0.18} {
			mhvcAddCylinderOriented(ms.metal,
				mhvcVec3{sx, skidY * 0.65, sz},
				mhvcVec3{sx * 0.94, S * 0.45, sz},
				W*0.018, W*0.018, 6, 0, false, true, true)
		}
	}

	// Faceted dark carbon-titanium repulsor plenum skirt.
	plenumSides := 12
	if segs < 12 {
		plenumSides = segs
	}
	mhvcAddHullDeck(ms.skirt, halfW*0.92, halfL*0.80, skidY*0.85, S, W*0.24, 0.36, 1.04, plenumSides)

	// Glowing cyan emissive repulsor skirt vents wrapping the plenum flanks and underside emitter rings.
	for _, sign := range []float64{-1, 1} {
		for k := 0; k < 4; k++ {
			vz := -L*0.22 + float64(k)*L*0.13
			taper := 1.0
			if vz > 0 {
				taper = 1.0 - 0.30*(vz/(halfL*0.80))*(vz/(halfL*0.80))
			}
			vx := sign * halfW * 0.93 * taper
			mhvcAddBox(ms.emissive, vx, S*0.64, vz, W*0.032, S*0.22, L*0.085)
		}
	}
	// Underside repulsor glow pads.
	for _, vz := range []float64{-L * 0.18, L * 0.12} {
		mhvcAddCylinderOriented(ms.emissive,
			mhvcVec3{0, skidY * 0.72, vz},
			mhvcVec3{0, skidY * 0.90, vz},
			W*0.16, W*0.18, 12, 0, false, true, false)
	}

	// 2. Sleek angular armored wedge chassis.
	deckY := S + (H-S)*0.24
	mhvcAddTaperedBox(ms.hull, 0, -L*0.04, S*0.96, deckY, W*0.92, L*0.76, W*0.74, L*0.68, -L*0.03)
	// Angled nose cone tapering forward.
	mhvcAddTaperedBox(ms.hull, 0, L*0.32, S*0.96, deckY*0.96, W*0.66, L*0.18, W*0.34, L*0.12, L*0.02)

	// Side chamfered armor strakes & glowing accent trim strips.
	for _, sign := range []float64{-1, 1} {
		mhvcAddTaperedBox(ms.hull, sign*halfW*0.84, -L*0.08, S*0.94, deckY*0.92, W*0.18, L*0.56, W*0.10, L*0.48, -L*0.02)
		mhvcAddBox(ms.accent, sign*halfW*0.86, S+(deckY-S)*0.52, -L*0.06, W*0.024, (deckY-S)*0.24, L*0.46)
	}

	// 3. Twin forward sensor prongs / mandibles projecting to +L/2.
	prongBaseZ := L * 0.34
	prongTipZ := halfL
	for _, sign := range []float64{-1, 1} {
		px := sign * W * 0.19
		mhvcAddPrism8(ms.hull,
			mhvcVec3{px - W*0.055, S * 0.98, prongBaseZ},
			mhvcVec3{px + W*0.055, S * 0.98, prongBaseZ},
			mhvcVec3{px + W*0.022, S * 1.06, prongTipZ},
			mhvcVec3{px - W*0.022, S * 1.06, prongTipZ},
			mhvcVec3{px - W*0.045, deckY * 0.92, prongBaseZ},
			mhvcVec3{px + W*0.045, deckY * 0.92, prongBaseZ},
			mhvcVec3{px + W*0.018, S + (deckY-S)*0.55, prongTipZ},
			mhvcVec3{px - W*0.018, S + (deckY-S)*0.55, prongTipZ},
		)
		// Glowing cyan sensor tip emitters.
		mhvcAddBox(ms.emissive, px, S+(deckY-S)*0.36, prongTipZ-L*0.012, W*0.036, (deckY-S)*0.26, L*0.024)
	}

	// 4. Low-slung faceted polarized canopy + armored dorsal spine fin reaching Y = H.
	canopyTopY := deckY + (H-deckY)*0.48
	mhvcAddTaperedBox(ms.glass, 0, L*0.04, deckY*0.98, canopyTopY, W*0.44, L*0.36, W*0.26, L*0.20, -L*0.04)
	// Armored canopy frame ribs.
	mhvcAddBox(ms.hull, 0, canopyTopY, -L*0.02, W*0.08, 0.05, L*0.22)
	// Rear engine cowling spine.
	mhvcAddTaperedBox(ms.hull, 0, -L*0.24, deckY*0.98, canopyTopY*0.98, W*0.46, L*0.28, W*0.32, L*0.22, -L*0.02)

	// Swept dorsal stabilizer fin reaching exact Y = H.
	finBaseZ := -L * 0.26
	finH := H - canopyTopY*0.96
	mhvcAddPrism8(ms.hull,
		mhvcVec3{-W * 0.025, canopyTopY * 0.96, finBaseZ - L*0.12},
		mhvcVec3{W * 0.025, canopyTopY * 0.96, finBaseZ - L*0.12},
		mhvcVec3{W * 0.025, canopyTopY * 0.96, finBaseZ + L*0.12},
		mhvcVec3{-W * 0.025, canopyTopY * 0.96, finBaseZ + L*0.12},
		mhvcVec3{-W * 0.014, H, finBaseZ - L*0.16},
		mhvcVec3{W * 0.014, H, finBaseZ - L*0.16},
		mhvcVec3{W * 0.014, H, finBaseZ - L*0.04},
		mhvcVec3{-W * 0.014, H, finBaseZ - L*0.04},
	)
	mhvcAddBox(ms.emissive, 0, canopyTopY*0.96+finH*0.86, finBaseZ-L*0.14, W*0.036, finH*0.12, L*0.04)

	// 5. Rear ion tail thrusters (FanCount, default 2) with armored cowlings & glowing ion cores.
	fanSpan := W * 0.42
	if cfg.fanCount == 1 {
		fanSpan = 0
	}
	thrusterR := math.Min((H-S)*0.24, (W*0.64)/(float64(cfg.fanCount)*2.4))
	thrusterCY := deckY + thrusterR*0.52
	thrusterZ := -halfL * 0.82
	thrusterDepth := L * 0.18

	for i, fx := range mhvcFanXPositions(cfg.fanCount, fanSpan) {
		jitter := (rng.Float64() - 0.5) * 0.02
		// Armored thruster cowling.
		mhvcAddRingDuct(ms.metal, fx, thrusterCY, thrusterZ, thrusterR*0.76, thrusterR, thrusterDepth, segs)
		mhvcAddRingDuct(ms.hull, fx, thrusterCY, thrusterZ+thrusterDepth*0.15, thrusterR*0.98, thrusterR*1.10, thrusterDepth*0.65, 8)
		// Glowing cyan ion core recessed inside thruster nozzle.
		mhvcAddCylinderOriented(ms.emissive,
			mhvcVec3{fx, thrusterCY, thrusterZ - thrusterDepth*0.42},
			mhvcVec3{fx, thrusterCY, thrusterZ + thrusterDepth*0.10},
			thrusterR*0.72, thrusterR*0.64, segs, jitter, false, true, true)
		// Twin vectored exhaust vanes.
		for _, sign := range []float64{-1, 1} {
			mhvcAddBox(ms.accent, fx+sign*thrusterR*0.92, thrusterCY, thrusterZ-thrusterDepth*0.52, W*0.014, thrusterR*1.15, thrusterDepth*0.36)
		}
		_ = i
	}
}

// ---------------------------------------------------------------------------
// Math, PRNG, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mhvcTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mhvcNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mhvcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mhvcRNG struct {
	state uint64
}

func mhvcNewRNG(seed int64) *mhvcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhvcRNG{state: s}
}

func (r *mhvcRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhvcRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mhvcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mhvcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhvcCleanZero(v[0]), mhvcCleanZero(v[1]), mhvcCleanZero(v[2])}
}

func mhvcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhvcParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mhvcSRGBToLinear(float64(r) / 255.0),
		mhvcSRGBToLinear(float64(g) / 255.0),
		mhvcSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mhvcSRGBToLinear(c float64) float64 {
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

func mhvcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhovercraft-*.tmp")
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
