package authormeshrocket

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mpwpDefaultPreset      = "nuclear"
	mpwpDefaultLength      = 84.0
	mpwpDefaultWidth       = 56.0
	mpwpDefaultTowerHeight = 48.0
	mpwpDefaultTowers      = 2
	mpwpDefaultStacks      = 2
	mpwpDefaultSegments    = 28
	mpwpDefaultSeed        = int64(1)

	mpwpMinTowers   = 1
	mpwpMaxTowers   = 4
	mpwpMinStacks   = 1
	mpwpMaxStacks   = 4
	mpwpMinSegments = 12
	mpwpMaxSegments = 64
)

// MeshPowerplantOptions configures BuildPowerplant and WriteMeshPowerplantGLB.
type MeshPowerplantOptions struct {
	Preset        string
	Length        float64
	Width         float64
	TowerHeight   float64
	Towers        int
	Stacks        int
	Segments      int
	Seed          int64
	ConcreteColor string
	SteelColor    string
	TrimColor     string
	WarningColor  string
	GlowColor     string
}

// DefaultMeshPowerplantOptions returns the default procedural power plant generator options.
func DefaultMeshPowerplantOptions() MeshPowerplantOptions {
	return MeshPowerplantOptions{
		Preset:      mpwpDefaultPreset,
		Length:      mpwpDefaultLength,
		Width:       mpwpDefaultWidth,
		TowerHeight: mpwpDefaultTowerHeight,
		Towers:      mpwpDefaultTowers,
		Stacks:      mpwpDefaultStacks,
		Segments:    mpwpDefaultSegments,
		Seed:        mpwpDefaultSeed,
	}
}

// MeshPowerplantReport summarizes a BuildPowerplant or WriteMeshPowerplantGLB run.
type MeshPowerplantReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	TowerHeight float64    `json:"towerHeight"`
	Towers      int        `json:"towers"`
	Stacks      int        `json:"stacks"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mpwpSlot int

const (
	mpwpSlotConcrete mpwpSlot = iota
	mpwpSlotSteel
	mpwpSlotTrim
	mpwpSlotWarning
	mpwpSlotGlow
	mpwpSlotCount
)

type mpwpPalette struct {
	concreteHex   string
	steelHex      string
	trimHex       string
	warningHex    string
	glowHex       string
	concreteRough float32
	concreteMetal float32
	steelRough    float32
	steelMetal    float32
	trimRough     float32
	trimMetal     float32
	warningRough  float32
	warningMetal  float32
	glowScale     float32
}

func mpwpPresetPalette(preset string) mpwpPalette {
	switch preset {
	case "thermal":
		return mpwpPalette{
			concreteHex:   "#8d4638",
			steelHex:      "#5a626b",
			trimHex:       "#343940",
			warningHex:    "#cc2e24",
			glowHex:       "#ff5432",
			concreteRough: 0.86,
			concreteMetal: 0.04,
			steelRough:    0.44,
			steelMetal:    0.72,
			trimRough:     0.38,
			trimMetal:     0.64,
			warningRough:  0.48,
			warningMetal:  0.10,
			glowScale:     2.8,
		}
	case "geothermal":
		return mpwpPalette{
			concreteHex:   "#8a8e8d",
			steelHex:      "#aeb6bc",
			trimHex:       "#3c474f",
			warningHex:    "#d87a1c",
			glowHex:       "#ffaa38",
			concreteRough: 0.85,
			concreteMetal: 0.04,
			steelRough:    0.30,
			steelMetal:    0.84,
			trimRough:     0.42,
			trimMetal:     0.58,
			warningRough:  0.46,
			warningMetal:  0.14,
			glowScale:     2.4,
		}
	case "solar":
		return mpwpPalette{
			concreteHex:   "#c2bcae",
			steelHex:      "#848d94",
			trimHex:       "#6c8ea8",
			warningHex:    "#d63a28",
			glowHex:       "#ffe28a",
			concreteRough: 0.82,
			concreteMetal: 0.04,
			steelRough:    0.38,
			steelMetal:    0.74,
			trimRough:     0.14,
			trimMetal:     0.88,
			warningRough:  0.48,
			warningMetal:  0.12,
			glowScale:     4.2,
		}
	case "fusion":
		return mpwpPalette{
			concreteHex:   "#3c434d",
			steelHex:      "#566374",
			trimHex:       "#252d38",
			warningHex:    "#e58e20",
			glowHex:       "#22e5ff",
			concreteRough: 0.64,
			concreteMetal: 0.24,
			steelRough:    0.32,
			steelMetal:    0.82,
			trimRough:     0.28,
			trimMetal:     0.86,
			warningRough:  0.42,
			warningMetal:  0.22,
			glowScale:     3.8,
		}
	default: // nuclear
		return mpwpPalette{
			concreteHex:   "#9ea29f",
			steelHex:      "#68747f",
			trimHex:       "#3b434b",
			warningHex:    "#cc2e24",
			glowHex:       "#ff3b28",
			concreteRough: 0.85,
			concreteMetal: 0.04,
			steelRough:    0.42,
			steelMetal:    0.70,
			trimRough:     0.38,
			trimMetal:     0.58,
			warningRough:  0.46,
			warningMetal:  0.12,
			glowScale:     2.8,
		}
	}
}

type mpwpNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	towerHeight float64
	towers      int
	stacks      int
	segments    int
	seed        int64
	palette     mpwpPalette
	concreteLin [3]float32
	steelLin    [3]float32
	trimLin     [3]float32
	warningLin  [3]float32
	glowLin     [3]float32
}

func mpwpNormalizeOptions(opts MeshPowerplantOptions) (mpwpNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mpwpDefaultPreset
	}
	switch preset {
	case "nuclear", "thermal", "geothermal", "solar", "fusion":
	default:
		return mpwpNormalizedOpts{}, fmt.Errorf("gen mesh powerplant: unsupported preset %q (want nuclear, thermal, geothermal, solar, or fusion)", opts.Preset)
	}

	if !mpwpIsFinite(opts.Length) || opts.Length <= 0 {
		return mpwpNormalizedOpts{}, fmt.Errorf("gen mesh powerplant: length must be finite and > 0, got %v", opts.Length)
	}
	if !mpwpIsFinite(opts.Width) || opts.Width <= 0 {
		return mpwpNormalizedOpts{}, fmt.Errorf("gen mesh powerplant: width must be finite and > 0, got %v", opts.Width)
	}
	if !mpwpIsFinite(opts.TowerHeight) || opts.TowerHeight <= 0 {
		return mpwpNormalizedOpts{}, fmt.Errorf("gen mesh powerplant: tower-height must be finite and > 0, got %v", opts.TowerHeight)
	}
	if opts.Towers < mpwpMinTowers || opts.Towers > mpwpMaxTowers {
		return mpwpNormalizedOpts{}, fmt.Errorf("gen mesh powerplant: towers must be in [%d, %d], got %d", mpwpMinTowers, mpwpMaxTowers, opts.Towers)
	}
	if opts.Stacks < mpwpMinStacks || opts.Stacks > mpwpMaxStacks {
		return mpwpNormalizedOpts{}, fmt.Errorf("gen mesh powerplant: stacks must be in [%d, %d], got %d", mpwpMinStacks, mpwpMaxStacks, opts.Stacks)
	}
	if opts.Segments < mpwpMinSegments || opts.Segments > mpwpMaxSegments {
		return mpwpNormalizedOpts{}, fmt.Errorf("gen mesh powerplant: segments must be in [%d, %d], got %d", mpwpMinSegments, mpwpMaxSegments, opts.Segments)
	}

	pal := mpwpPresetPalette(preset)

	parseCol := func(raw, fallback, label string) ([3]float32, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		lin, err := mpwpParseHexRGBLinear(s)
		if err != nil {
			return [3]float32{}, diag.Usagef("-%s: %v", label, err)
		}
		return [3]float32{float32(lin[0]), float32(lin[1]), float32(lin[2])}, nil
	}

	concreteLin, err := parseCol(opts.ConcreteColor, pal.concreteHex, "concrete-color")
	if err != nil {
		return mpwpNormalizedOpts{}, err
	}
	steelLin, err := parseCol(opts.SteelColor, pal.steelHex, "steel-color")
	if err != nil {
		return mpwpNormalizedOpts{}, err
	}
	trimLin, err := parseCol(opts.TrimColor, pal.trimHex, "trim-color")
	if err != nil {
		return mpwpNormalizedOpts{}, err
	}
	warningLin, err := parseCol(opts.WarningColor, pal.warningHex, "warning-color")
	if err != nil {
		return mpwpNormalizedOpts{}, err
	}
	glowLin, err := parseCol(opts.GlowColor, pal.glowHex, "glow-color")
	if err != nil {
		return mpwpNormalizedOpts{}, err
	}

	return mpwpNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		towerHeight: opts.TowerHeight,
		towers:      opts.Towers,
		stacks:      opts.Stacks,
		segments:    opts.Segments,
		seed:        opts.Seed,
		palette:     pal,
		concreteLin: concreteLin,
		steelLin:    steelLin,
		trimLin:     trimLin,
		warningLin:  warningLin,
		glowLin:     glowLin,
	}, nil
}

// BuildPowerplant constructs a deterministic procedural power plant landmark model.
func BuildPowerplant(opts MeshPowerplantOptions) (*scenemodel.Built, MeshPowerplantReport, error) {
	cfg, err := mpwpNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPowerplantReport{}, err
	}

	b := mpwpNewBuilder()
	rng := mpwpNewRNG(cfg.seed)

	switch cfg.preset {
	case "nuclear":
		mpwpBuildNuclear(b, cfg, rng)
	case "thermal":
		mpwpBuildThermal(b, cfg, rng)
	case "geothermal":
		mpwpBuildGeothermal(b, cfg, rng)
	case "solar":
		mpwpBuildSolar(b, cfg, rng)
	case "fusion":
		mpwpBuildFusion(b, cfg, rng)
	}

	// Ground geometry at Y = 0 and compute bounds.
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasVerts := false
	for s := mpwpSlot(0); s < mpwpSlotCount; s++ {
		for _, v := range b.slots[s].positions {
			hasVerts = true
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
	if !hasVerts {
		return nil, MeshPowerplantReport{}, fmt.Errorf("gen mesh powerplant: preset %q produced no geometry", cfg.preset)
	}
	if math.Abs(bMin[1]) > 1e-9 {
		shift := float32(-bMin[1])
		for s := mpwpSlot(0); s < mpwpSlotCount; s++ {
			for i := range b.slots[s].positions {
				b.slots[s].positions[i].Y += shift
			}
		}
		bMax[1] -= bMin[1]
		bMin[1] = 0
	}

	slotSpecs := [mpwpSlotCount]struct {
		name      string
		baseColor math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}{
		mpwpSlotConcrete: {
			name:      "powerplant_concrete",
			baseColor: math3d.Vec4{X: cfg.concreteLin[0], Y: cfg.concreteLin[1], Z: cfg.concreteLin[2], W: 1.0},
			roughness: cfg.palette.concreteRough,
			metallic:  cfg.palette.concreteMetal,
		},
		mpwpSlotSteel: {
			name:      "powerplant_steel",
			baseColor: math3d.Vec4{X: cfg.steelLin[0], Y: cfg.steelLin[1], Z: cfg.steelLin[2], W: 1.0},
			roughness: cfg.palette.steelRough,
			metallic:  cfg.palette.steelMetal,
		},
		mpwpSlotTrim: {
			name:      "powerplant_trim",
			baseColor: math3d.Vec4{X: cfg.trimLin[0], Y: cfg.trimLin[1], Z: cfg.trimLin[2], W: 1.0},
			roughness: cfg.palette.trimRough,
			metallic:  cfg.palette.trimMetal,
		},
		mpwpSlotWarning: {
			name:      "powerplant_warning",
			baseColor: math3d.Vec4{X: cfg.warningLin[0], Y: cfg.warningLin[1], Z: cfg.warningLin[2], W: 1.0},
			roughness: cfg.palette.warningRough,
			metallic:  cfg.palette.warningMetal,
		},
		mpwpSlotGlow: {
			name:      "powerplant_glow",
			baseColor: math3d.Vec4{X: cfg.glowLin[0], Y: cfg.glowLin[1], Z: cfg.glowLin[2], W: 1.0},
			roughness: 0.20,
			metallic:  0.05,
			emissive: math3d.Vec3{
				X: cfg.glowLin[0] * cfg.palette.glowScale,
				Y: cfg.glowLin[1] * cfg.palette.glowScale,
				Z: cfg.glowLin[2] * cfg.palette.glowScale,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, int(mpwpSlotCount))
	usedMats := make([]string, 0, int(mpwpSlotCount))
	totalVerts := 0
	totalTris := 0
	var nextID uint32

	for s := mpwpSlot(0); s < mpwpSlotCount; s++ {
		sub := b.slots[s]
		if len(sub.indices) == 0 {
			continue
		}
		spec := slotSpecs[s]
		mat := scenemodel.Material{
			Name:      spec.name,
			BaseColor: spec.baseColor,
			Roughness: spec.roughness,
			Metallic:  spec.metallic,
			Emissive:  spec.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.WithArea(sub.positions, sub.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, spec.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("powerplant")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPowerplantReport{}, fmt.Errorf("gen mesh powerplant: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"powerplant": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "powerplant",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshPowerplantReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		TowerHeight: cfg.towerHeight,
		Towers:      cfg.towers,
		Stacks:      cfg.stacks,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   usedMats,
		BoundsMin:   mpwpCleanVec3(bMin),
		BoundsMax:   mpwpCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPowerplantGLB generates a procedural power plant GLB and writes it atomically to outPath.
func WriteMeshPowerplantGLB(outPath string, opts MeshPowerplantOptions) (MeshPowerplantReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPowerplantReport{}, errors.New("gen mesh powerplant: output path is required")
	}

	built, rep, err := BuildPowerplant(opts)
	if err != nil {
		return MeshPowerplantReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPowerplantReport{}, fmt.Errorf("gen mesh powerplant: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPowerplantReport{}, fmt.Errorf("gen mesh powerplant: mkdir: %w", err)
	}
	if err := mpwpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPowerplantReport{}, fmt.Errorf("gen mesh powerplant: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Geometry builder & primitives
// -----------------------------------------------------------------------------

type mpwpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpwpSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpwpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpwpSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mpwpBuilder struct {
	slots [mpwpSlotCount]*mpwpSubmesh
}

func mpwpNewBuilder() *mpwpBuilder {
	b := &mpwpBuilder{}
	for i := range b.slots {
		b.slots[i] = &mpwpSubmesh{}
	}
	return b
}

type mpwpVec3 struct {
	x, y, z float64
}

func mpwpAdd(a, b mpwpVec3) mpwpVec3 { return mpwpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mpwpSub(a, b mpwpVec3) mpwpVec3 { return mpwpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mpwpScale(a mpwpVec3, s float64) mpwpVec3 { return mpwpVec3{a.x * s, a.y * s, a.z * s} }

func mpwpCross(a, b mpwpVec3) mpwpVec3 {
	return mpwpVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mpwpUnit(a mpwpVec3) mpwpVec3 {
	nx, ny, nz := mpwpNormalize3(a.x, a.y, a.z)
	return mpwpVec3{nx, ny, nz}
}

func mpwpOrthoBasis(axis mpwpVec3) (mpwpVec3, mpwpVec3, mpwpVec3) {
	w := mpwpUnit(axis)
	ref := mpwpVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mpwpVec3{1, 0, 0}
	}
	u := mpwpUnit(mpwpCross(ref, w))
	v := mpwpUnit(mpwpCross(w, u))
	return u, v, w
}

// addBox appends an oriented rectangular box centered at (cx, cy, cz) rotated by yaw around Y.
func (b *mpwpBuilder) AddBox(slot mpwpSlot, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	m := b.slots[slot]
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)

	xform := func(lx, ly, lz float64) (float64, float64, float64) {
		wx := cx + lx*cyaw + lz*syaw
		wy := cy + ly
		wz := cz - lx*syaw + lz*cyaw
		return wx, wy, wz
	}
	xformN := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*cyaw + nz*syaw, ny, -nx*syaw + nz*cyaw
	}

	addQuad := func(p0, p1, p2, p3 [3]float64, n [3]float64, uw, vh float64) {
		nx, ny, nz := xformN(n[0], n[1], n[2])
		x0, y0, z0 := xform(p0[0], p0[1], p0[2])
		x1, y1, z1 := xform(p1[0], p1[1], p1[2])
		x2, y2, z2 := xform(p2[0], p2[1], p2[2])
		x3, y3, z3 := xform(p3[0], p3[1], p3[2])
		va := m.AddVertex(x0, y0, z0, nx, ny, nz, 0, 0)
		vb := m.AddVertex(x1, y1, z1, nx, ny, nz, uw, 0)
		vc := m.AddVertex(x2, y2, z2, nx, ny, nz, uw, vh)
		vd := m.AddVertex(x3, y3, z3, nx, ny, nz, 0, vh)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	// +Z front
	addQuad([3]float64{-hx, -hy, hz}, [3]float64{hx, -hy, hz}, [3]float64{hx, hy, hz}, [3]float64{-hx, hy, hz}, [3]float64{0, 0, 1}, sx, sy)
	// -Z back
	addQuad([3]float64{hx, -hy, -hz}, [3]float64{-hx, -hy, -hz}, [3]float64{-hx, hy, -hz}, [3]float64{hx, hy, -hz}, [3]float64{0, 0, -1}, sx, sy)
	// +X right
	addQuad([3]float64{hx, -hy, hz}, [3]float64{hx, -hy, -hz}, [3]float64{hx, hy, -hz}, [3]float64{hx, hy, hz}, [3]float64{1, 0, 0}, sz, sy)
	// -X left
	addQuad([3]float64{-hx, -hy, -hz}, [3]float64{-hx, -hy, hz}, [3]float64{-hx, hy, hz}, [3]float64{-hx, hy, -hz}, [3]float64{-1, 0, 0}, sz, sy)
	// +Y top
	addQuad([3]float64{-hx, hy, hz}, [3]float64{hx, hy, hz}, [3]float64{hx, hy, -hz}, [3]float64{-hx, hy, -hz}, [3]float64{0, 1, 0}, sx, sz)
	// -Y bottom
	addQuad([3]float64{-hx, -hy, -hz}, [3]float64{hx, -hy, -hz}, [3]float64{hx, -hy, hz}, [3]float64{-hx, -hy, hz}, [3]float64{0, -1, 0}, sx, sz)
}

// addTiltedPanel adds a thin rectangular panel centered at center, facing targetDir with width w, height h, thickness t.
func (b *mpwpBuilder) addTiltedPanel(slot mpwpSlot, center, normalDir mpwpVec3, w, h, thick float64) {
	if w <= 1e-6 || h <= 1e-6 || thick <= 1e-6 {
		return
	}
	m := b.slots[slot]
	n := mpwpUnit(normalDir)
	ref := mpwpVec3{0, 1, 0}
	if math.Abs(n.y) > 0.96 {
		ref = mpwpVec3{1, 0, 0}
	}
	uAxis := mpwpUnit(mpwpCross(ref, n))
	vAxis := mpwpUnit(mpwpCross(n, uAxis))

	hw, hh, ht := w*0.5, h*0.5, thick*0.5
	pt := func(u, v, t float64) mpwpVec3 {
		return mpwpAdd(center, mpwpAdd(mpwpAdd(mpwpScale(uAxis, u), mpwpScale(vAxis, v)), mpwpScale(n, t)))
	}
	addFace := func(p0, p1, p2, p3, fn mpwpVec3, uw, vh float64) {
		va := m.AddVertex(p0.x, p0.y, p0.z, fn.x, fn.y, fn.z, 0, 0)
		vb := m.AddVertex(p1.x, p1.y, p1.z, fn.x, fn.y, fn.z, uw, 0)
		vc := m.AddVertex(p2.x, p2.y, p2.z, fn.x, fn.y, fn.z, uw, vh)
		vd := m.AddVertex(p3.x, p3.y, p3.z, fn.x, fn.y, fn.z, 0, vh)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	// Front (+n)
	addFace(pt(-hw, -hh, ht), pt(hw, -hh, ht), pt(hw, hh, ht), pt(-hw, hh, ht), n, w, h)
	// Back (-n)
	addFace(pt(hw, -hh, -ht), pt(-hw, -hh, -ht), pt(-hw, hh, -ht), pt(hw, hh, -ht), mpwpScale(n, -1), w, h)
	// Top (+v)
	addFace(pt(-hw, hh, ht), pt(hw, hh, ht), pt(hw, hh, -ht), pt(-hw, hh, -ht), vAxis, w, thick)
	// Bottom (-v)
	addFace(pt(-hw, -hh, -ht), pt(hw, -hh, -ht), pt(hw, -hh, ht), pt(-hw, -hh, ht), mpwpScale(vAxis, -1), w, thick)
	// Right (+u)
	addFace(pt(hw, -hh, ht), pt(hw, -hh, -ht), pt(hw, hh, -ht), pt(hw, hh, ht), uAxis, thick, h)
	// Left (-u)
	addFace(pt(-hw, -hh, -ht), pt(-hw, -hh, ht), pt(-hw, hh, ht), pt(-hw, hh, -ht), mpwpScale(uAxis, -1), thick, h)
}

// addCylinder appends an oriented cylinder/frustum from p0 (radius r0) to p1 (radius r1).
func (b *mpwpBuilder) AddCylinder(slot mpwpSlot, p0, p1 mpwpVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mpwpSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	m := b.slots[slot]
	uAxis, vAxis, wAxis := mpwpOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mpwpVec3, rad, angle float64) mpwpVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mpwpAdd(base, mpwpAdd(mpwpScale(uAxis, rad*c), mpwpScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mpwpVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mpwpAdd(mpwpScale(uAxis, c), mpwpScale(vAxis, s))
		return mpwpUnit(mpwpAdd(mpwpScale(radDir, nr), mpwpScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		bPt := ringPt(p0, r0, t1)
		cPt := ringPt(p1, r1, t1)
		dPt := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(bPt.x, bPt.y, bPt.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(cPt.x, cPt.y, cPt.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(dPt.x, dPt.y, dPt.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(bPt.x, bPt.y, bPt.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(cPt.x, cPt.y, cPt.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(dPt.x, dPt.y, dPt.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mpwpScale(wAxis, -1)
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

type mpwpProfilePt struct {
	y float64
	r float64
}

// addLathe revolves a vertical profile around (cx, cz) with smooth outward normals and UVs.
func (b *mpwpBuilder) AddLathe(slot mpwpSlot, cx, cz float64, pts []mpwpProfilePt, segments int, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}
	m := b.slots[slot]

	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		totalArc += math.Hypot(pts[i].y-pts[i-1].y, pts[i].r-pts[i-1].r)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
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

			va := m.AddVertex(cx+p0.r*c0, p0.y, cz+p0.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i])
			vb := m.AddVertex(cx+p0.r*c1, p0.y, cz+p0.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i])
			vc := m.AddVertex(cx+p1.r*c1, p1.y, cz+p1.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i+1])
			vd := m.AddVertex(cx+p1.r*c0, p1.y, cz+p1.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i+1])

			if p0.r > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if p1.r > 1e-8 {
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
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+pts[0].r*c, y0, cz+pts[0].r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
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
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+last.r*c, y1, cz+last.r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// addDome appends an upper hemispherical/ellipsoidal dome centered at (cx, baseY, cz).
func (b *mpwpBuilder) AddDome(slot mpwpSlot, cx, baseY, cz, rx, ry float64, segs, rings int) {
	if segs < 6 || rings < 2 || rx <= 1e-6 || ry <= 1e-6 {
		return
	}
	pts := make([]mpwpProfilePt, rings+1)
	for i := 0; i <= rings; i++ {
		phi := 0.5 * math.Pi * float64(i) / float64(rings)
		pts[i] = mpwpProfilePt{
			y: baseY + ry*math.Sin(phi),
			r: rx * math.Cos(phi),
		}
	}
	pts[rings].r = 0
	b.AddLathe(slot, cx, cz, pts, segs, false, false)
}

// addHyperboloidCoolingTower builds an iconic natural-draft hyperboloid concrete cooling tower
// with a circular water basin, diagonal X-brace air-intake struts, stiffening rings, red aviation
// warning band, thickened crown cornice, and glowing crown aviation beacons.
func (b *mpwpBuilder) addHyperboloidCoolingTower(cx, cz, baseY, height, baseR float64, segs int, rng *mpwpRNG) {
	intakeH := height * 0.13
	shellBotY := baseY + intakeH
	shellH := height - intakeH
	throatFrac := 0.74
	throatR := baseR * 0.58
	topR := baseR * 0.65

	evalR := func(u float64) float64 {
		// u in [0, 1] along shell height
		if u <= throatFrac {
			d := (throatFrac - u) / throatFrac
			return throatR + (baseR-throatR)*math.Pow(d, 1.85)
		}
		d := (u - throatFrac) / (1.0 - throatFrac)
		return throatR + (topR-throatR)*math.Pow(d, 1.65)
	}

	// Concrete cold-water basin rim at ground level.
	basinR := baseR * 1.08
	basinH := math.Max(1.0, height*0.035)
	b.AddCylinder(mpwpSlotConcrete,
		mpwpVec3{cx, baseY, cz},
		mpwpVec3{cx, baseY + basinH, cz},
		basinR, basinR, segs, 0, false, true, true)

	// Diagonal V/X-pattern reinforced concrete air-intake struts around the base perimeter.
	strutPairs := segs / 2
	if strutPairs < 10 {
		strutPairs = 10
	}
	if strutPairs > 24 {
		strutPairs = 24
	}
	strutR := math.Max(0.28, baseR*0.028)
	botRingR := baseR * 1.02
	topRingR := baseR * 0.99
	for i := 0; i < strutPairs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(strutPairs)
		aMid := 2.0 * math.Pi * (float64(i) + 0.5) / float64(strutPairs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(strutPairs)

		pBot0 := mpwpVec3{cx + botRingR*math.Cos(a0), baseY + basinH*0.8, cz + botRingR*math.Sin(a0)}
		pBot1 := mpwpVec3{cx + botRingR*math.Cos(a1), baseY + basinH*0.8, cz + botRingR*math.Sin(a1)}
		pTopMid := mpwpVec3{cx + topRingR*math.Cos(aMid), shellBotY + height*0.015, cz + topRingR*math.Sin(aMid)}

		b.AddCylinder(mpwpSlotConcrete, pBot0, pTopMid, strutR, strutR*0.92, 6, a0, true, false, false)
		b.AddCylinder(mpwpSlotConcrete, pBot1, pTopMid, strutR, strutR*0.92, 6, a1, true, false, false)
	}

	// Lower lintel ring beam above the diagonal struts.
	lintelPts := []mpwpProfilePt{
		{y: shellBotY - height*0.008, r: baseR * 1.02},
		{y: shellBotY + height*0.018, r: baseR * 1.02},
	}
	b.AddLathe(mpwpSlotConcrete, cx, cz, lintelPts, segs, true, true)

	// Main hyperboloid concrete shell (outer wall up to warning band, warning band, crown lip + inner throat lip).
	rings := 14
	warnStart := 0.85
	warnEnd := 0.94

	lowerPts := make([]mpwpProfilePt, 0, rings+2)
	for i := 0; i <= rings; i++ {
		u := warnStart * float64(i) / float64(rings)
		lowerPts = append(lowerPts, mpwpProfilePt{y: shellBotY + u*shellH, r: evalR(u)})
	}
	b.AddLathe(mpwpSlotConcrete, cx, cz, lowerPts, segs, false, false)

	// Red aviation warning stripe band near upper rim.
	warnPts := []mpwpProfilePt{
		{y: shellBotY + warnStart*shellH, r: evalR(warnStart) * 1.006},
		{y: shellBotY + 0.5*(warnStart+warnEnd)*shellH, r: evalR(0.5*(warnStart+warnEnd)) * 1.006},
		{y: shellBotY + warnEnd*shellH, r: evalR(warnEnd) * 1.006},
	}
	b.AddLathe(mpwpSlotWarning, cx, cz, warnPts, segs, false, false)

	// Upper concrete collar, flared cornice rim, and recessed inner throat wall so top reads hollow.
	wallThick := math.Max(0.45, topR*0.065)
	crownY := baseY + height
	topPts := []mpwpProfilePt{
		{y: shellBotY + warnEnd*shellH, r: evalR(warnEnd)},
		{y: crownY - height*0.014, r: topR},
		{y: crownY - height*0.012, r: topR * 1.035},
		{y: crownY, r: topR * 1.035},
		{y: crownY, r: topR - wallThick},
		{y: shellBotY + throatFrac*shellH, r: throatR - wallThick*1.1},
	}
	b.AddLathe(mpwpSlotConcrete, cx, cz, topPts, segs, false, false)

	// Dark interior baffle disk at the throat so no bottom void peeks through.
	b.AddCylinder(mpwpSlotTrim,
		mpwpVec3{cx, shellBotY + throatFrac*shellH - 0.5, cz},
		mpwpVec3{cx, shellBotY + throatFrac*shellH, cz},
		throatR-wallThick*1.05, throatR-wallThick*1.05, segs, 0, false, false, true)

	// Aviation warning beacons spaced around the crown lip.
	beaconCount := 4
	beaconOffset := rng.Float64() * math.Pi * 0.5
	beaconR := math.Max(0.32, height*0.009)
	for i := 0; i < beaconCount; i++ {
		a := beaconOffset + 2.0*math.Pi*float64(i)/float64(beaconCount)
		bx := cx + (topR*1.01)*math.Cos(a)
		bz := cz + (topR*1.01)*math.Sin(a)
		b.AddCylinder(mpwpSlotTrim,
			mpwpVec3{bx, crownY, bz},
			mpwpVec3{bx, crownY + beaconR*1.6, bz},
			beaconR*0.45, beaconR*0.35, 8, a, false, false, true)
		b.AddDome(mpwpSlotGlow, bx, crownY+beaconR*1.5, bz, beaconR, beaconR*1.1, 10, 4)
	}
}

// addBandedSmokestack builds a tall industrial exhaust stack with alternating warning/concrete bands,
// steel maintenance gallery rings, and top aviation warning lights.
func (b *mpwpBuilder) addBandedSmokestack(cx, cz, baseY, height, baseR, topR float64, segs int, rng *mpwpRNG) {
	// Concrete pedestal plinth.
	plinthH := height * 0.12
	b.AddCylinder(mpwpSlotConcrete,
		mpwpVec3{cx, baseY, cz},
		mpwpVec3{cx, baseY + plinthH, cz},
		baseR*1.28, baseR*1.12, segs, 0, false, true, true)

	// Tapered stack shaft with 5 aviation warning bands on the upper 45%.
	shaftBot := baseY + plinthH
	shaftH := height - plinthH
	evalR := func(t float64) float64 {
		return baseR + (topR-baseR)*t
	}

	// Lower concrete shaft (0..0.55).
	b.AddCylinder(mpwpSlotConcrete,
		mpwpVec3{cx, shaftBot, cz},
		mpwpVec3{cx, shaftBot + shaftH*0.55, cz},
		evalR(0), evalR(0.55), segs, 0, false, false, false)

	// Upper alternating red/warning and concrete bands (5 bands across 0.55..1.0).
	bands := 5
	for i := 0; i < bands; i++ {
		t0 := 0.55 + 0.45*float64(i)/float64(bands)
		t1 := 0.55 + 0.45*float64(i+1)/float64(bands)
		slot := mpwpSlotWarning
		if i%2 == 1 {
			slot = mpwpSlotConcrete
		}
		b.AddCylinder(slot,
			mpwpVec3{cx, shaftBot + shaftH*t0, cz},
			mpwpVec3{cx, shaftBot + shaftH*t1, cz},
			evalR(t0)*1.004, evalR(t1)*1.004, segs, 0, false, false, false)
	}

	// Crown steel exhaust collar + recessed dark flue throat.
	crownY := baseY + height
	b.AddCylinder(mpwpSlotTrim,
		mpwpVec3{cx, crownY - height*0.015, cz},
		mpwpVec3{cx, crownY, cz},
		topR*1.08, topR*1.08, segs, 0, false, true, true)
	b.AddCylinder(mpwpSlotSteel,
		mpwpVec3{cx, crownY, cz},
		mpwpVec3{cx, crownY + height*0.012, cz},
		topR*0.86, topR*0.84, segs, 0, false, false, true)

	// Two steel maintenance catwalk galleries.
	for _, frac := range []float64{0.48, 0.80} {
		gy := shaftBot + shaftH*frac
		gr := evalR(frac)
		b.AddCylinder(mpwpSlotSteel,
			mpwpVec3{cx, gy, cz},
			mpwpVec3{cx, gy + 0.45, cz},
			gr*1.28, gr*1.28, segs, 0, false, true, true)
		b.AddCylinder(mpwpSlotTrim,
			mpwpVec3{cx, gy + 0.95, cz},
			mpwpVec3{cx, gy + 1.15, cz},
			gr*1.30, gr*1.30, segs, 0, false, false, false)
	}

	// Top aviation warning beacons.
	beaconR := math.Max(0.28, height*0.008)
	off := rng.Float64() * math.Pi * 0.5
	for i := 0; i < 3; i++ {
		a := off + 2.0*math.Pi*float64(i)/3.0
		bx := cx + (topR*1.12)*math.Cos(a)
		bz := cz + (topR*1.12)*math.Sin(a)
		b.AddDome(mpwpSlotGlow, bx, crownY, bz, beaconR, beaconR*1.15, 8, 4)
	}
}

// addTransformerSubstation builds a high-voltage transformer bay with finned transformers,
// ceramic insulators, steel portal gantry frames, and overhead busbars.
func (b *mpwpBuilder) addTransformerSubstation(cx, baseY, cz, sx, sz, h float64, bays int, rng *mpwpRNG) {
	if bays < 1 {
		bays = 1
	}
	// Concrete substation curb pad.
	padH := 0.45
	b.AddBox(mpwpSlotConcrete, cx, baseY+padH*0.5, cz, sx, padH, sz, 0)

	// Portal steel gantry frames across X.
	postH := h
	postT := math.Max(0.32, math.Min(sx, sz)*0.028)
	gantryZ := []float64{cz - sz*0.32, cz + sz*0.32}
	for _, gz := range gantryZ {
		for i := 0; i <= bays; i++ {
			px := cx - sx*0.42 + sx*0.84*float64(i)/float64(bays)
			b.AddBox(mpwpSlotSteel, px, baseY+padH+postH*0.5, gz, postT, postH, postT, 0)
		}
		// Horizontal crossbeam.
		b.AddBox(mpwpSlotSteel, cx, baseY+padH+postH*0.84, gz, sx*0.88, postT*1.1, postT*1.1, 0)
		b.AddBox(mpwpSlotTrim, cx, baseY+padH+postH*0.98, gz, sx*0.88, postT*0.7, postT*0.7, 0)
	}

	// Transformer units, cooling radiator fins, and ceramic bushings.
	baySpan := (sx * 0.84) / float64(bays)
	for i := 0; i < bays; i++ {
		tx := cx - sx*0.42 + baySpan*(float64(i)+0.5)
		tw := baySpan * 0.56
		th := h * (0.44 + (rng.Float64()-0.5)*0.05)
		td := sz * 0.34
		b.AddBox(mpwpSlotSteel, tx, baseY+padH+th*0.5, cz, tw, th, td, 0)
		// Radiator fins on front and back.
		for f := -1; f <= 1; f++ {
			fx := tx + float64(f)*tw*0.30
			b.AddBox(mpwpSlotTrim, fx, baseY+padH+th*0.5, cz+td*0.58, tw*0.12, th*0.78, td*0.16, 0)
			b.AddBox(mpwpSlotTrim, fx, baseY+padH+th*0.5, cz-td*0.58, tw*0.12, th*0.78, td*0.16, 0)
		}
		// 3 high-voltage ceramic bushings (warning slot) rising from transformer top.
		for k := -1; k <= 1; k++ {
			bx := tx + float64(k)*tw*0.26
			p0 := mpwpVec3{bx, baseY + padH + th, cz}
			p1 := mpwpVec3{bx, baseY + padH + th + h*0.26, cz}
			b.AddCylinder(mpwpSlotWarning, p0, p1, postT*0.48, postT*0.26, 8, 0, false, false, true)
			// Overhead busbar connecting bushing to front gantry crossbeam.
			b.AddCylinder(mpwpSlotTrim, p1, mpwpVec3{bx, baseY + padH + postH*0.84, gantryZ[1]}, postT*0.16, postT*0.16, 6, 0, false, false, false)
		}
	}

	// Glowing substation status indicator bar on front gantry.
	b.AddBox(mpwpSlotGlow, cx, baseY+padH+postH*0.84, gantryZ[1]+postT*0.7, sx*0.16, postT*0.55, postT*0.4, 0)
}

// -----------------------------------------------------------------------------
// Preset 1: Nuclear Power Station
// -----------------------------------------------------------------------------

func mpwpBuildNuclear(b *mpwpBuilder, cfg mpwpNormalizedOpts, rng *mpwpRNG) {
	L, W, H := cfg.length, cfg.width, cfg.towerHeight
	segs := cfg.segments

	// Grounded reinforced concrete compound pad.
	padH := 0.8
	b.AddBox(mpwpSlotConcrete, 0, padH*0.5, 0, L, padH, W, 0)

	// Cooling towers arranged along the rear (-Z) side.
	towerCount := cfg.towers
	maxTowerBaseR := math.Min(H*0.32, W*0.24)
	availX := L * 0.84
	towerBaseR := math.Min(maxTowerBaseR, availX/(float64(towerCount)*2.45))
	if towerBaseR < 3.0 {
		towerBaseR = 3.0
	}
	towerZ := -W*0.5 + towerBaseR*1.28 + 1.5
	for i := 0; i < towerCount; i++ {
		var tx float64
		if towerCount == 1 {
			tx = -L * 0.14
		} else {
			tx = -L*0.42 + (L*0.84)*(float64(i)+0.5)/float64(towerCount)
		}
		hScale := 1.0 - float64(i%2)*0.02*(0.5+rng.Float64())
		b.addHyperboloidCoolingTower(tx, towerZ, padH, (H-padH)*hScale, towerBaseR, segs, rng)
	}

	// Reinforced concrete reactor containment dome on the front-left (-X, +Z).
	domeR := math.Min(L*0.14, W*0.20)
	contCylH := math.Min(H*0.42, domeR*1.65)
	contX := -L * 0.25
	contZ := W * 0.19
	b.AddCylinder(mpwpSlotConcrete,
		mpwpVec3{contX, padH, contZ},
		mpwpVec3{contX, padH + contCylH, contZ},
		domeR, domeR, segs, 0, false, true, false)
	// Vertical post-tensioning buttress ribs around the containment cylinder.
	for i := 0; i < 6; i++ {
		a := float64(i) * math.Pi / 3.0
		rx := contX + domeR*1.01*math.Cos(a)
		rz := contZ + domeR*1.01*math.Sin(a)
		b.AddBox(mpwpSlotTrim, rx, padH+contCylH*0.5, rz, domeR*0.10, contCylH*0.94, domeR*0.10, -a)
	}
	// Ring cornice and hemispherical concrete dome.
	b.AddCylinder(mpwpSlotTrim,
		mpwpVec3{contX, padH + contCylH - 0.5, contZ},
		mpwpVec3{contX, padH + contCylH + 0.5, contZ},
		domeR*1.04, domeR*1.04, segs, 0, false, true, true)
	b.AddDome(mpwpSlotConcrete, contX, padH+contCylH+0.4, contZ, domeR*0.99, domeR*0.72, segs, 10)
	// Equipment airlock housing and crown warning beacon.
	b.AddBox(mpwpSlotSteel, contX+domeR*0.88, padH+contCylH*0.22, contZ, domeR*0.45, contCylH*0.42, domeR*0.42, 0)
	b.AddDome(mpwpSlotGlow, contX, padH+contCylH+0.4+domeR*0.72, contZ, math.Max(0.35, domeR*0.05), math.Max(0.35, domeR*0.05), 10, 4)

	// Industrial steel turbine hall building (+X, center-front).
	hallL := L * 0.34
	hallW := W * 0.32
	hallH := math.Min(H*0.32, 16.0)
	hallX := L * 0.08
	hallZ := W * 0.21
	b.AddBox(mpwpSlotSteel, hallX, padH+hallH*0.5, hallZ, hallL, hallH, hallW, 0)
	// Stepped roof monitor & structural pilasters.
	b.AddBox(mpwpSlotTrim, hallX, padH+hallH+hallH*0.11, hallZ, hallL*0.86, hallH*0.22, hallW*0.42, 0)
	pilasters := 5
	for i := 0; i < pilasters; i++ {
		px := hallX - hallL*0.45 + hallL*0.90*float64(i)/float64(pilasters-1)
		b.AddBox(mpwpSlotTrim, px, padH+hallH*0.5, hallZ+hallW*0.51, hallL*0.03, hallH*0.96, 0.55, 0)
		b.AddBox(mpwpSlotTrim, px, padH+hallH*0.5, hallZ-hallW*0.51, hallL*0.03, hallH*0.96, 0.55, 0)
	}
	// Illuminated control-room window strip along turbine hall facade.
	b.AddBox(mpwpSlotGlow, hallX, padH+hallH*0.66, hallZ+hallW*0.505, hallL*0.72, hallH*0.12, 0.22, 0)
	// Insulated steam pipe bridge connecting containment to turbine hall.
	pipeY := padH + hallH*0.58
	for _, dz := range []float64{-1.4, 1.4} {
		b.AddCylinder(mpwpSlotSteel,
			mpwpVec3{contX + domeR*0.85, pipeY, contZ + dz},
			mpwpVec3{hallX - hallL*0.48, pipeY, hallZ + dz},
			0.62, 0.62, 12, 0, false, true, true)
	}

	// High-voltage transformer substation bay at (+X, +Z).
	subL := L * 0.20
	subW := W * 0.34
	subX := L*0.5 - subL*0.5 - 2.0
	subZ := W * 0.20
	b.addTransformerSubstation(subX, padH, subZ, subL, subW, math.Min(H*0.24, 11.0), cfg.stacks+1, rng)
}

// -----------------------------------------------------------------------------
// Preset 2: Coal / Thermal Brick Power Station
// -----------------------------------------------------------------------------

func mpwpBuildThermal(b *mpwpBuilder, cfg mpwpNormalizedOpts, rng *mpwpRNG) {
	L, W, H := cfg.length, cfg.width, cfg.towerHeight
	segs := cfg.segments

	// Grounded concrete apron.
	padH := 0.75
	b.AddBox(mpwpSlotTrim, 0, padH*0.5, 0, L, padH, W, 0)

	// Classic red-brick turbine & boiler hall (uses concrete slot, defaulted to industrial brick).
	hallL := L * 0.46
	hallW := W * 0.46
	hallH := math.Min(H*0.40, 20.0)
	hallX := -L * 0.04
	hallZ := W * 0.08
	b.AddBox(mpwpSlotConcrete, hallX, padH+hallH*0.5, hallZ, hallL, hallH, hallW, 0)

	// Stepped boiler annex behind the turbine hall.
	boilerH := hallH * 1.24
	boilerW := hallW * 0.48
	boilerZ := hallZ - hallW*0.5 - boilerW*0.42
	b.AddBox(mpwpSlotSteel, hallX, padH+boilerH*0.5, boilerZ, hallL*0.82, boilerH, boilerW, 0)

	// Clerestory roof monitor & dark steel window mullions / cornice.
	b.AddBox(mpwpSlotTrim, hallX, padH+hallH+0.45, hallZ, hallL*1.03, 0.9, hallW*1.03, 0)
	b.AddBox(mpwpSlotSteel, hallX, padH+hallH+hallH*0.14, hallZ, hallL*0.84, hallH*0.24, hallW*0.36, 0)
	windowBays := 6
	for i := 0; i < windowBays; i++ {
		wx := hallX - hallL*0.42 + hallL*0.84*float64(i)/float64(windowBays-1)
		// Pilaster frame + tall warm glowing turbine hall window.
		b.AddBox(mpwpSlotTrim, wx, padH+hallH*0.5, hallZ+hallW*0.51, hallL*0.025, hallH*0.92, 0.5, 0)
		if i < windowBays-1 {
			midX := wx + (hallL*0.84)/float64(windowBays-1)*0.5
			b.AddBox(mpwpSlotGlow, midX, padH+hallH*0.56, hallZ+hallW*0.505, hallL*0.08, hallH*0.48, 0.25, 0)
		}
	}

	// Tall red-and-white banded exhaust smokestacks behind the boiler house.
	stackCount := cfg.stacks
	stackBaseR := math.Max(2.2, math.Min(L*0.045, H*0.078))
	stackTopR := stackBaseR * 0.54
	stackZ := -W*0.5 + stackBaseR*1.6 + 1.5
	for i := 0; i < stackCount; i++ {
		var sx float64
		if stackCount == 1 {
			sx = hallX
		} else {
			sx = hallX - hallL*0.34 + hallL*0.68*float64(i)/float64(stackCount-1)
		}
		hFactor := 1.0 - float64(i%2)*0.03*rng.Float64()
		b.addBandedSmokestack(sx, stackZ, padH, (H-padH)*hFactor, stackBaseR, stackTopR, segs, rng)
		// Flue duct breeching linking boiler house to smokestack base.
		b.AddBox(mpwpSlotSteel, sx, padH+boilerH*0.32, 0.5*(boilerZ-boilerW*0.5+stackZ), stackBaseR*1.15, boilerH*0.24, math.Abs(stackZ-(boilerZ-boilerW*0.5)), 0)
	}

	// Coal bunker house & inclined steel coal conveyor gallery on the -X side.
	bunkerX := -L * 0.40
	bunkerZ := W * 0.14
	bunkerH := hallH * 0.42
	b.AddBox(mpwpSlotConcrete, bunkerX, padH+bunkerH*0.5, bunkerZ, L*0.12, bunkerH, W*0.24, 0)
	pConvStart := mpwpVec3{bunkerX + L*0.04, padH + bunkerH*0.85, bunkerZ}
	pConvEnd := mpwpVec3{hallX - hallL*0.42, padH + boilerH*0.82, boilerZ}
	b.AddCylinder(mpwpSlotSteel, pConvStart, pConvEnd, 1.45, 1.45, 4, math.Pi*0.25, true, true, true)
	// Support trestles under conveyor gallery.
	for _, frac := range []float64{0.35, 0.70} {
		px := pConvStart.x + (pConvEnd.x-pConvStart.x)*frac
		py := pConvStart.y + (pConvEnd.y-pConvStart.y)*frac
		pz := pConvStart.z + (pConvEnd.z-pConvStart.z)*frac
		b.AddCylinder(mpwpSlotTrim, mpwpVec3{px, padH, pz - 1.1}, mpwpVec3{px, py, pz}, 0.28, 0.24, 6, 0, true, false, false)
		b.AddCylinder(mpwpSlotTrim, mpwpVec3{px, padH, pz + 1.1}, mpwpVec3{px, py, pz}, 0.28, 0.24, 6, 0, true, false, false)
	}

	// Switchyard lattice pylons & substation on the +X side.
	yardX := L * 0.36
	yardZ := W * 0.04
	b.addTransformerSubstation(yardX, padH, yardZ, L*0.20, W*0.52, math.Min(H*0.26, 12.0), cfg.towers, rng)
}

// -----------------------------------------------------------------------------
// Preset 3: Geothermal Steam-Vent Station
// -----------------------------------------------------------------------------

func mpwpBuildGeothermal(b *mpwpBuilder, cfg mpwpNormalizedOpts, rng *mpwpRNG) {
	L, W, H := cfg.length, cfg.width, cfg.towerHeight
	segs := cfg.segments

	// Grounded concrete pad with perimeter curb.
	padH := 0.7
	b.AddBox(mpwpSlotConcrete, 0, padH*0.5, 0, L, padH, W, 0)

	// Insulated silver steam-separator drums (vertical cyclones + horizontal flash drums).
	drumCount := cfg.towers
	drumR := math.Max(2.2, math.Min(L*0.055, W*0.09))
	drumH := math.Min(H*0.72, math.Max(14.0, H*0.62))
	drumZ := -W * 0.24
	for i := 0; i < drumCount; i++ {
		var dx float64
		if drumCount == 1 {
			dx = -L * 0.24
		} else {
			dx = -L*0.38 + (L*0.34)*float64(i)/float64(drumCount-1)
		}
		// Concrete support skirt.
		skirtH := drumH * 0.22
		b.AddCylinder(mpwpSlotConcrete,
			mpwpVec3{dx, padH, drumZ},
			mpwpVec3{dx, padH + skirtH, drumZ},
			drumR*0.92, drumR*0.86, segs, 0, false, true, true)
		// Insulated silver cyclone drum body.
		bodyTop := padH + drumH*0.84
		b.AddCylinder(mpwpSlotSteel,
			mpwpVec3{dx, padH + skirtH, drumZ},
			mpwpVec3{dx, bodyTop, drumZ},
			drumR, drumR, segs, 0, false, true, false)
		// End dome cap.
		b.AddDome(mpwpSlotSteel, dx, bodyTop, drumZ, drumR, drumR*0.68, segs, 8)
		// Warning pressure band & relief stack reaching toward TowerHeight.
		b.AddCylinder(mpwpSlotWarning,
			mpwpVec3{dx, padH + drumH*0.66, drumZ},
			mpwpVec3{dx, padH + drumH*0.73, drumZ},
			drumR*1.03, drumR*1.03, segs, 0, false, false, false)
		ventTop := padH + (H-padH)*(0.95+0.05*float64(i%2))
		if i == 0 {
			ventTop = H
		}
		b.AddCylinder(mpwpSlotSteel,
			mpwpVec3{dx, bodyTop + drumR*0.55, drumZ},
			mpwpVec3{dx, ventTop, drumZ},
			drumR*0.34, drumR*0.30, segs/2+4, 0, false, false, true)
		b.AddDome(mpwpSlotGlow, dx+drumR*0.32, ventTop-0.3, drumZ, 0.35, 0.35, 8, 4)
	}

	// Cooling fan bank (multi-cell timber/steel mechanical-draft cooling tower deck) at (+X, -Z).
	fanCells := cfg.stacks + 2
	bankL := L * 0.40
	bankW := W * 0.28
	bankH := math.Min(H*0.24, 10.5)
	bankX := L * 0.24
	bankZ := -W * 0.22
	b.AddBox(mpwpSlotConcrete, bankX, padH+bankH*0.5, bankZ, bankL, bankH, bankW, 0)
	// Side louver bands.
	b.AddBox(mpwpSlotTrim, bankX, padH+bankH*0.42, bankZ+bankW*0.505, bankL*0.92, bankH*0.48, 0.3, 0)
	b.AddBox(mpwpSlotTrim, bankX, padH+bankH*0.42, bankZ-bankW*0.505, bankL*0.92, bankH*0.48, 0.3, 0)
	// Cylindrical fan shrouds & rotor hubs on deck top.
	cellSpan := (bankL * 0.88) / float64(fanCells)
	shroudR := math.Min(cellSpan*0.38, bankW*0.36)
	shroudH := bankH * 0.34
	for i := 0; i < fanCells; i++ {
		fx := bankX - bankL*0.44 + cellSpan*(float64(i)+0.5)
		b.AddCylinder(mpwpSlotSteel,
			mpwpVec3{fx, padH + bankH, bankZ},
			mpwpVec3{fx, padH + bankH + shroudH, bankZ},
			shroudR*1.06, shroudR*0.94, segs/2+6, 0, false, false, true)
		b.AddCylinder(mpwpSlotTrim,
			mpwpVec3{fx, padH + bankH + shroudH*0.4, bankZ},
			mpwpVec3{fx, padH + bankH + shroudH*0.75, bankZ},
			shroudR*0.24, shroudR*0.18, 8, 0, false, false, true)
		// 4 fan blades.
		bladeRot := rng.Float64() * math.Pi * 0.5
		for k := 0; k < 4; k++ {
			a := bladeRot + float64(k)*math.Pi*0.5
			bx := fx + shroudR*0.46*math.Cos(a)
			bz := bankZ + shroudR*0.46*math.Sin(a)
			b.AddBox(mpwpSlotTrim, bx, padH+bankH+shroudH*0.58, bz, shroudR*0.72, 0.16, shroudR*0.18, -a)
		}
	}

	// Turbine house building on front-right (+X, +Z).
	houseL := L * 0.42
	houseW := W * 0.32
	houseH := math.Min(H*0.28, 12.5)
	houseX := L * 0.16
	houseZ := W * 0.22
	b.AddBox(mpwpSlotSteel, houseX, padH+houseH*0.5, houseZ, houseL, houseH, houseW, 0)
	b.AddBox(mpwpSlotTrim, houseX, padH+houseH+0.4, houseZ, houseL*1.03, 0.8, houseW*1.03, 0)
	b.AddBox(mpwpSlotWarning, houseX, padH+houseH*0.12, houseZ+houseW*0.506, houseL*0.96, houseH*0.09, 0.25, 0)
	b.AddBox(mpwpSlotGlow, houseX, padH+houseH*0.64, houseZ+houseW*0.506, houseL*0.68, houseH*0.14, 0.25, 0)

	// Twin insulated overhead steam pipelines with expansion loops and H-frame pipe racks.
	pipeY := padH + houseH*0.46
	pipeR := math.Max(0.55, math.Min(L, W)*0.012)
	for pi, zOff := range []float64{-1.4, 1.4} {
		pz := W*0.02 + zOff
		pStart := mpwpVec3{-L * 0.45, pipeY, pz}
		pMid1 := mpwpVec3{-L * 0.16, pipeY, pz}
		pLoopTop1 := mpwpVec3{-L * 0.16, pipeY + 3.2, pz}
		pLoopTop2 := mpwpVec3{-L * 0.08, pipeY + 3.2, pz}
		pMid2 := mpwpVec3{-L * 0.08, pipeY, pz}
		pEnd := mpwpVec3{houseX - houseL*0.48, pipeY, houseZ + zOff*0.7}

		b.AddCylinder(mpwpSlotSteel, pStart, pMid1, pipeR, pipeR, 12, 0, false, true, true)
		b.AddCylinder(mpwpSlotSteel, pMid1, pLoopTop1, pipeR, pipeR, 12, 0, false, true, true)
		b.AddCylinder(mpwpSlotSteel, pLoopTop1, pLoopTop2, pipeR, pipeR, 12, 0, false, true, true)
		b.AddCylinder(mpwpSlotSteel, pLoopTop2, pMid2, pipeR, pipeR, 12, 0, false, true, true)
		b.AddCylinder(mpwpSlotSteel, pMid2, pEnd, pipeR, pipeR, 12, 0, false, true, true)

		// Pipe flange collars (warning/trim).
		if pi == 0 {
			for _, rx := range []float64{-L * 0.36, -L * 0.22, -L * 0.02} {
				b.AddBox(mpwpSlotTrim, rx, padH+pipeY*0.5-0.4, W*0.02-2.3, 0.38, pipeY-0.8, 0.38, 0)
				b.AddBox(mpwpSlotTrim, rx, padH+pipeY*0.5-0.4, W*0.02+2.3, 0.38, pipeY-0.8, 0.38, 0)
				b.AddBox(mpwpSlotTrim, rx, pipeY-pipeR-0.2, W*0.02, 0.45, 0.42, 5.2, 0)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Solar-Thermal Concentrated Mirror Tower
// -----------------------------------------------------------------------------

func mpwpBuildSolar(b *mpwpBuilder, cfg mpwpNormalizedOpts, rng *mpwpRNG) {
	L, W, H := cfg.length, cfg.width, cfg.towerHeight
	segs := cfg.segments

	// Grounded concrete pad & central circular receiver plaza.
	padH := 0.6
	b.AddBox(mpwpSlotConcrete, 0, padH*0.5, 0, L, padH, W, 0)

	// Central tapered reinforced concrete solar receiver tower.
	towerBaseR := math.Max(3.2, math.Min(L, W)*0.085)
	towerTopR := towerBaseR * 0.62
	shaftTop := padH + (H-padH)*0.76
	receiverBot := shaftTop
	receiverTop := padH + (H-padH)*0.93
	capTop := H

	b.AddCylinder(mpwpSlotConcrete,
		mpwpVec3{0, padH, 0},
		mpwpVec3{0, shaftTop, 0},
		towerBaseR, towerTopR, segs, 0, false, true, true)

	// Heat-shield collar rings framing the incandescent receiver core.
	b.AddCylinder(mpwpSlotSteel,
		mpwpVec3{0, receiverBot - 0.6, 0},
		mpwpVec3{0, receiverBot + 0.5, 0},
		towerTopR*1.28, towerTopR*1.28, segs, 0, false, true, true)
	b.AddCylinder(mpwpSlotWarning,
		mpwpVec3{0, receiverBot - 1.4, 0},
		mpwpVec3{0, receiverBot - 0.6, 0},
		towerTopR*1.06, towerTopR*1.06, segs, 0, false, false, false)

	// Glowing incandescent thermal receiver core cylinder.
	b.AddCylinder(mpwpSlotGlow,
		mpwpVec3{0, receiverBot + 0.4, 0},
		mpwpVec3{0, receiverTop, 0},
		towerTopR*1.02, towerTopR*1.02, segs, 0, false, false, false)

	// Vertical receiver heat-exchanger absorber ribs around the glowing core.
	for i := 0; i < 6; i++ {
		a := float64(i) * math.Pi / 3.0
		rx := (towerTopR * 1.07) * math.Cos(a)
		rz := (towerTopR * 1.07) * math.Sin(a)
		b.AddCylinder(mpwpSlotTrim,
			mpwpVec3{rx, receiverBot + 0.3, rz},
			mpwpVec3{rx, receiverTop + 0.2, rz},
			towerTopR*0.07, towerTopR*0.07, 6, a, true, false, false)
	}

	// Upper thermal cap & aviation beacon spire reaching H.
	b.AddCylinder(mpwpSlotSteel,
		mpwpVec3{0, receiverTop, 0},
		mpwpVec3{0, receiverTop + (capTop-receiverTop)*0.45, 0},
		towerTopR*1.24, towerTopR*0.82, segs, 0, false, true, true)
	b.AddCylinder(mpwpSlotTrim,
		mpwpVec3{0, receiverTop + (capTop-receiverTop)*0.45, 0},
		mpwpVec3{0, capTop - 0.5, 0},
		towerTopR*0.18, towerTopR*0.08, 8, 0, false, false, true)
	b.AddDome(mpwpSlotGlow, 0, capTop-0.5, 0, 0.5, 0.5, 8, 4)

	// Concentric radial heliostat mirror rings aimed toward the central thermal receiver core.
	targetPos := mpwpVec3{0, 0.5 * (receiverBot + receiverTop), 0}
	maxRingR := math.Min(L, W)*0.46 - 2.0
	minRingR := towerBaseR*2.1 + 2.5
	ringCount := 3
	if maxRingR-minRingR > 16.0 {
		ringCount = 4
	}
	mirrorW := math.Max(2.2, math.Min(4.2, (maxRingR-minRingR)*0.22))
	mirrorH := mirrorW * 0.62
	postH := mirrorH*0.72 + 0.6

	for rIdx := 0; rIdx < ringCount; rIdx++ {
		frac := float64(rIdx) / float64(math.Max(1, float64(ringCount-1)))
		ringR := minRingR + (maxRingR-minRingR)*frac
		circ := 2.0 * math.Pi * ringR
		count := int(math.Floor(circ / (mirrorW * 1.48)))
		if count < 8 {
			count = 8
		}
		if count > 28 {
			count = 28
		}
		angOffset := float64(rIdx) * math.Pi / float64(count)
		for i := 0; i < count; i++ {
			a := angOffset + 2.0*math.Pi*float64(i)/float64(count)
			mx := ringR * math.Cos(a)
			mz := ringR * math.Sin(a)
			// Keep a service corridor clear on the +Z side for the molten-salt tanks & power block.
			if mz > minRingR*0.65 && math.Abs(mx) < L*0.18 {
				continue
			}
			// Pedestal post.
			b.AddCylinder(mpwpSlotSteel,
				mpwpVec3{mx, padH, mz},
				mpwpVec3{mx, padH + postH, mz},
				0.24, 0.20, 6, a, true, false, true)
			// Reflective heliostat mirror panel angled half-way between sun (up) and central receiver.
			center := mpwpVec3{mx, padH + postH + 0.15, mz}
			toTarget := mpwpUnit(mpwpSub(targetPos, center))
			sunDir := mpwpUnit(mpwpVec3{0.25, 0.92, 0.18})
			jitter := (rng.Float64() - 0.5) * 0.06
			aimNorm := mpwpUnit(mpwpAdd(mpwpAdd(toTarget, sunDir), mpwpVec3{jitter, 0, -jitter}))
			b.addTiltedPanel(mpwpSlotTrim, center, aimNorm, mirrorW, mirrorH, 0.14)
		}
	}

	// Molten-salt thermal storage tanks (`Towers` count) & compact power block on +Z apron.
	tankR := math.Max(2.2, math.Min(L*0.055, W*0.085))
	tankH := math.Min(H*0.22, 9.5)
	tankZ := W*0.5 - tankR*1.5 - 1.5
	for i := 0; i < cfg.towers; i++ {
		tx := -L*0.12 + float64(i)*tankR*2.45
		if tx > L*0.42 {
			break
		}
		b.AddCylinder(mpwpSlotSteel,
			mpwpVec3{tx, padH, tankZ},
			mpwpVec3{tx, padH + tankH, tankZ},
			tankR, tankR, segs/2+6, 0, false, true, true)
		b.AddCylinder(mpwpSlotWarning,
			mpwpVec3{tx, padH + tankH*0.78, tankZ},
			mpwpVec3{tx, padH + tankH*0.86, tankZ},
			tankR*1.02, tankR*1.02, segs/2+6, 0, false, false, false)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Sci-Fi Fusion Grid Substation
// -----------------------------------------------------------------------------

func mpwpBuildFusion(b *mpwpBuilder, cfg mpwpNormalizedOpts, rng *mpwpRNG) {
	L, W, H := cfg.length, cfg.width, cfg.towerHeight
	segs := cfg.segments
	hexR := math.Min(L, W) * 0.48

	// Grounded hexagonal armored plinth.
	padH := 1.2
	b.AddCylinder(mpwpSlotConcrete,
		mpwpVec3{0, 0, 0},
		mpwpVec3{0, padH, 0},
		hexR*1.04, hexR, 6, 0, true, true, true)
	// Secondary recessed hex deck ring.
	b.AddCylinder(mpwpSlotTrim,
		mpwpVec3{0, padH, 0},
		mpwpVec3{0, padH + 0.55, 0},
		hexR*0.64, hexR*0.60, 6, math.Pi/6.0, true, false, true)

	// Central hexagonal tokamak reactor core housing with glowing cyan plasma ring & dome.
	coreR := hexR * 0.32
	coreH := math.Min(H*0.36, coreR*1.25)
	b.AddCylinder(mpwpSlotSteel,
		mpwpVec3{0, padH + 0.5, 0},
		mpwpVec3{0, padH + 0.5 + coreH, 0},
		coreR, coreR*0.86, 6, 0, true, false, true)
	// Glowing plasma containment ring & upper plasma core dome.
	b.AddCylinder(mpwpSlotGlow,
		mpwpVec3{0, padH + 0.5 + coreH*0.42, 0},
		mpwpVec3{0, padH + 0.5 + coreH*0.58, 0},
		coreR*0.97, coreR*0.94, segs, 0, false, false, false)
	b.AddDome(mpwpSlotGlow, 0, padH+0.5+coreH, 0, coreR*0.58, coreR*0.42, segs, 8)
	// 6 radial magnetic-containment buttress ribs around the central core.
	for i := 0; i < 6; i++ {
		a := float64(i) * math.Pi / 3.0
		bx := (coreR * 0.98) * math.Cos(a)
		bz := (coreR * 0.98) * math.Sin(a)
		b.AddBox(mpwpSlotTrim, bx, padH+0.5+coreH*0.52, bz, coreR*0.24, coreH*1.06, coreR*0.14, -a)
		b.AddBox(mpwpSlotWarning, (coreR*1.10)*math.Cos(a), padH+0.5+coreH*0.18, (coreR*1.10)*math.Sin(a), coreR*0.08, coreH*0.22, coreR*0.16, -a)
	}

	// Glowing cyan plasma-conduit towers (`Towers` count, up to 4 symmetrically placed).
	conduitOrbit := hexR * 0.62
	conduitR := math.Max(1.8, hexR*0.085)
	for i := 0; i < cfg.towers; i++ {
		a := math.Pi/6.0 + 2.0*math.Pi*float64(i)/float64(cfg.towers)
		tx := conduitOrbit * math.Cos(a)
		tz := conduitOrbit * math.Sin(a)
		th := (H - padH) * (1.0 - float64(i%2)*0.03*rng.Float64())
		if i == 0 {
			th = H - padH
		}

		// Armored hexagonal base socket.
		b.AddCylinder(mpwpSlotConcrete,
			mpwpVec3{tx, padH, tz},
			mpwpVec3{tx, padH + th*0.18, tz},
			conduitR*1.45, conduitR*1.15, 6, a, true, false, true)
		// Central glowing plasma column.
		b.AddCylinder(mpwpSlotGlow,
			mpwpVec3{tx, padH + th*0.16, tz},
			mpwpVec3{tx, padH + th*0.92, tz},
			conduitR*0.62, conduitR*0.46, segs/2+4, 0, false, false, true)
		// 3 exterior armored spine struts + 5 magnetic containment rings.
		for k := 0; k < 3; k++ {
			sa := a + float64(k)*2.0*math.Pi/3.0
			p0 := mpwpVec3{tx + conduitR*1.10*math.Cos(sa), padH + th*0.14, tz + conduitR*1.10*math.Sin(sa)}
			p1 := mpwpVec3{tx + conduitR*0.72*math.Cos(sa), padH + th*0.94, tz + conduitR*0.72*math.Sin(sa)}
			b.AddCylinder(mpwpSlotSteel, p0, p1, conduitR*0.18, conduitR*0.12, 6, sa, true, false, true)
		}
		for r := 0; r < 5; r++ {
			frac := 0.24 + 0.62*float64(r)/4.0
			ringR := conduitR * (1.12 - 0.28*frac)
			slot := mpwpSlotTrim
			if r == 4 {
				slot = mpwpSlotWarning
			}
			b.AddCylinder(slot,
				mpwpVec3{tx, padH + th*frac, tz},
				mpwpVec3{tx, padH + th*frac + 0.75, tz},
				ringR, ringR, 6, a, true, true, true)
		}
		// Crown emitter cap reaching padH + th.
		b.AddCylinder(mpwpSlotTrim,
			mpwpVec3{tx, padH + th*0.92, tz},
			mpwpVec3{tx, padH + th, tz},
			conduitR*0.68, conduitR*0.24, 6, a, true, true, true)

		// Overhead plasma energy bridge linking conduit tower back to central reactor.
		bridgeY := padH + coreH*0.72
		b.AddCylinder(mpwpSlotGlow,
			mpwpVec3{tx * 0.88, bridgeY, tz * 0.88},
			mpwpVec3{tx * 0.42, bridgeY, tz * 0.42},
			conduitR*0.22, conduitR*0.22, 8, 0, false, true, true)
	}

	// Capacitor banks & heavy transformer pylons (`Stacks` count) along outer hex edges.
	pylonOrbit := hexR * 0.80
	pylonH := math.Min(H*0.56, 26.0)
	for i := 0; i < cfg.stacks; i++ {
		a := math.Pi*0.5 + 2.0*math.Pi*float64(i)/float64(cfg.stacks)
		px := pylonOrbit * math.Cos(a)
		pz := pylonOrbit * math.Sin(a)

		// Heavy angular transformer pylon (A-frame legs + crossarm + glowing emitter tip).
		span := conduitR * 1.15
		ux, uz := -math.Sin(a)*span, math.Cos(a)*span
		b.AddCylinder(mpwpSlotSteel,
			mpwpVec3{px - ux, padH, pz - uz},
			mpwpVec3{px - ux*0.35, padH + pylonH*0.88, pz - uz*0.35},
			0.65, 0.38, 6, a, true, false, true)
		b.AddCylinder(mpwpSlotSteel,
			mpwpVec3{px + ux, padH, pz + uz},
			mpwpVec3{px + ux*0.35, padH + pylonH*0.88, pz + uz*0.35},
			0.65, 0.38, 6, a, true, false, true)
		b.AddBox(mpwpSlotTrim, px, padH+pylonH*0.74, pz, span*2.4, 0.85, 1.1, -a)
		b.AddBox(mpwpSlotWarning, px, padH+pylonH*0.88, pz, span*1.3, 0.9, 1.2, -a)
		b.AddDome(mpwpSlotGlow, px, padH+pylonH*0.92, pz, 0.72, 0.95, 10, 4)

		// Adjacent modular capacitor bank (3 armored cells).
		capAngle := a + math.Pi/float64(cfg.stacks+2)
		cx := (hexR * 0.68) * math.Cos(capAngle)
		cz := (hexR * 0.68) * math.Sin(capAngle)
		for k := -1; k <= 1; k++ {
			off := float64(k) * 2.4
			bx := cx - math.Sin(capAngle)*off
			bz := cz + math.Cos(capAngle)*off
			b.AddBox(mpwpSlotSteel, bx, padH+2.6, bz, 1.8, 5.2, 3.6, -capAngle)
			b.AddBox(mpwpSlotGlow, bx, padH+5.35, bz, 1.2, 0.32, 2.8, -capAngle)
		}
	}
}

// -----------------------------------------------------------------------------
// Math, RNG, color & atomic file helpers
// -----------------------------------------------------------------------------

func mpwpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mpwpRNG struct {
	state uint64
}

func mpwpNewRNG(seed int64) *mpwpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpwpRNG{state: s}
}

func (r *mpwpRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpwpRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mpwpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpwpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpwpCleanZero(v[0]), mpwpCleanZero(v[1]), mpwpCleanZero(v[2])}
}

func mpwpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpwpParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mpwpSRGBToLinear(float64(r) / 255.0),
		mpwpSRGBToLinear(float64(g) / 255.0),
		mpwpSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mpwpSRGBToLinear(c float64) float64 {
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

func mpwpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpowerplant-*.tmp")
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
