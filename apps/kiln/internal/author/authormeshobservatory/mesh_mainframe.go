package authormeshobservatory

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
	mmfrDefaultPreset   = "ibm360"
	mmfrDefaultWidth    = 2.80
	mmfrDefaultDepth    = 1.05
	mmfrDefaultHeight   = 2.05
	mmfrDefaultBays     = 3
	mmfrDefaultReels    = 2
	mmfrDefaultLights   = 16
	mmfrDefaultSegments = 20
	mmfrDefaultSeed     = int64(1)

	mmfrMinBays     = 1
	mmfrMaxBays     = 8
	mmfrMinReels    = 0
	mmfrMaxReels    = 8
	mmfrMinLights   = 0
	mmfrMaxLights   = 64
	mmfrMinSegments = 8
	mmfrMaxSegments = 64

	mmfrEmissiveA = 2.4
	mmfrEmissiveB = 2.1
)

// MeshMainframeOptions configures BuildMeshMainframe and WriteMeshMainframeGLB.
type MeshMainframeOptions struct {
	Preset       string
	Width        float64
	Depth        float64
	Height       float64
	Bays         int
	Reels        int
	Lights       int
	Segments     int
	Seed         int64
	ChassisColor string
	AccentColor  string
	MetalColor   string
	GlassColor   string
	LedAColor    string
	LedBColor    string
}

// DefaultMeshMainframeOptions returns the default procedural mainframe prop options.
func DefaultMeshMainframeOptions() MeshMainframeOptions {
	return MeshMainframeOptions{
		Preset:   mmfrDefaultPreset,
		Width:    mmfrDefaultWidth,
		Depth:    mmfrDefaultDepth,
		Height:   mmfrDefaultHeight,
		Bays:     mmfrDefaultBays,
		Reels:    mmfrDefaultReels,
		Lights:   mmfrDefaultLights,
		Segments: mmfrDefaultSegments,
		Seed:     mmfrDefaultSeed,
	}
}

// MeshMainframeReport summarizes a BuildMeshMainframe or WriteMeshMainframeGLB run.
type MeshMainframeReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Bays      int        `json:"bays"`
	Reels     int        `json:"reels"`
	Lights    int        `json:"lights"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmfrPalette struct {
	chassis string
	accent  string
	metal   string
	glass   string
	ledA    string
	ledB    string
}

func mmfrPresetPalette(preset string) mmfrPalette {
	switch preset {
	case "bunker":
		return mmfrPalette{
			chassis: "#4a5340",
			accent:  "#2b2e30",
			metal:   "#8e948c",
			glass:   "#7a8c78",
			ledA:    "#ff9d1c",
			ledB:    "#e63b2e",
		}
	case "vaulttec":
		return mmfrPalette{
			chassis: "#4e6b48",
			accent:  "#d4b44a",
			metal:   "#b8b29c",
			glass:   "#9ad0a8",
			ledA:    "#38ff68",
			ledB:    "#ff8428",
		}
	case "pdp":
		return mmfrPalette{
			chassis: "#23252a",
			accent:  "#b81d38",
			metal:   "#c8ccd2",
			glass:   "#5c6878",
			ledA:    "#ff9a1f",
			ledB:    "#e62868",
		}
	case "cyberpunk":
		return mmfrPalette{
			chassis: "#161922",
			accent:  "#282e3d",
			metal:   "#6a788c",
			glass:   "#38a8c8",
			ledA:    "#00e5ff",
			ledB:    "#ff2a85",
		}
	default: // ibm360
		return mmfrPalette{
			chassis: "#2255a4",
			accent:  "#e8e2d2",
			metal:   "#cfd4da",
			glass:   "#88b4cc",
			ledA:    "#ff3322",
			ledB:    "#ffbf40",
		}
	}
}

type mmfrNormalizedOpts struct {
	preset       string
	width        float64
	depth        float64
	height       float64
	bays         int
	reels        int
	lights       int
	segments     int
	seed         int64
	chassisColor [3]float64
	accentColor  [3]float64
	metalColor   [3]float64
	glassColor   [3]float64
	ledAColor    [3]float64
	ledBColor    [3]float64
}

func mmfrNormalizeOptions(opts MeshMainframeOptions) (mmfrNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmfrDefaultPreset
	}
	switch preset {
	case "ibm360", "bunker", "vaulttec", "pdp", "cyberpunk":
	default:
		return mmfrNormalizedOpts{}, fmt.Errorf("gen mesh mainframe: unsupported preset %q (want ibm360, bunker, vaulttec, pdp, or cyberpunk)", opts.Preset)
	}

	if !mmfrIsFinite(opts.Width) || opts.Width <= 0 {
		return mmfrNormalizedOpts{}, fmt.Errorf("gen mesh mainframe: width must be finite and > 0, got %v", opts.Width)
	}
	if !mmfrIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mmfrNormalizedOpts{}, fmt.Errorf("gen mesh mainframe: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mmfrIsFinite(opts.Height) || opts.Height <= 0 {
		return mmfrNormalizedOpts{}, fmt.Errorf("gen mesh mainframe: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Bays < mmfrMinBays || opts.Bays > mmfrMaxBays {
		return mmfrNormalizedOpts{}, fmt.Errorf("gen mesh mainframe: bays must be in [%d, %d], got %d", mmfrMinBays, mmfrMaxBays, opts.Bays)
	}
	if opts.Reels < mmfrMinReels || opts.Reels > mmfrMaxReels {
		return mmfrNormalizedOpts{}, fmt.Errorf("gen mesh mainframe: reels must be in [%d, %d], got %d", mmfrMinReels, mmfrMaxReels, opts.Reels)
	}
	if opts.Lights < mmfrMinLights || opts.Lights > mmfrMaxLights {
		return mmfrNormalizedOpts{}, fmt.Errorf("gen mesh mainframe: lights must be in [%d, %d], got %d", mmfrMinLights, mmfrMaxLights, opts.Lights)
	}
	if opts.Segments < mmfrMinSegments || opts.Segments > mmfrMaxSegments {
		return mmfrNormalizedOpts{}, fmt.Errorf("gen mesh mainframe: segments must be in [%d, %d], got %d", mmfrMinSegments, mmfrMaxSegments, opts.Segments)
	}

	pal := mmfrPresetPalette(preset)

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		rgb, err := mmfrParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	chassisColor, err := parseOrDefault(opts.ChassisColor, pal.chassis, "chassis-color")
	if err != nil {
		return mmfrNormalizedOpts{}, err
	}
	accentColor, err := parseOrDefault(opts.AccentColor, pal.accent, "accent-color")
	if err != nil {
		return mmfrNormalizedOpts{}, err
	}
	metalColor, err := parseOrDefault(opts.MetalColor, pal.metal, "metal-color")
	if err != nil {
		return mmfrNormalizedOpts{}, err
	}
	glassColor, err := parseOrDefault(opts.GlassColor, pal.glass, "glass-color")
	if err != nil {
		return mmfrNormalizedOpts{}, err
	}
	ledAColor, err := parseOrDefault(opts.LedAColor, pal.ledA, "led-a-color")
	if err != nil {
		return mmfrNormalizedOpts{}, err
	}
	ledBColor, err := parseOrDefault(opts.LedBColor, pal.ledB, "led-b-color")
	if err != nil {
		return mmfrNormalizedOpts{}, err
	}

	return mmfrNormalizedOpts{
		preset:       preset,
		width:        opts.Width,
		depth:        opts.Depth,
		height:       opts.Height,
		bays:         opts.Bays,
		reels:        opts.Reels,
		lights:       opts.Lights,
		segments:     opts.Segments,
		seed:         opts.Seed,
		chassisColor: chassisColor,
		accentColor:  accentColor,
		metalColor:   metalColor,
		glassColor:   glassColor,
		ledAColor:    ledAColor,
		ledBColor:    ledBColor,
	}, nil
}

type mmfrParts struct {
	chassis *mmfrSubmesh
	accent  *mmfrSubmesh
	metal   *mmfrSubmesh
	glass   *mmfrSubmesh
	ledA    *mmfrSubmesh
	ledB    *mmfrSubmesh
}

// BuildMeshMainframe constructs a deterministic procedural retro/sci-fi mainframe prop model.
func BuildMeshMainframe(opts MeshMainframeOptions) (*scenemodel.Built, MeshMainframeReport, error) {
	cfg, err := mmfrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshMainframeReport{}, err
	}

	rng := mmfrNewRNG(cfg.seed)
	mp := &mmfrParts{
		chassis: &mmfrSubmesh{},
		accent:  &mmfrSubmesh{},
		metal:   &mmfrSubmesh{},
		glass:   &mmfrSubmesh{},
		ledA:    &mmfrSubmesh{},
		ledB:    &mmfrSubmesh{},
	}

	switch cfg.preset {
	case "ibm360":
		mmfrBuildIBM360(cfg, rng, mp)
	case "bunker":
		mmfrBuildBunker(cfg, rng, mp)
	case "vaulttec":
		mmfrBuildVaultTec(cfg, rng, mp)
	case "pdp":
		mmfrBuildPDP(cfg, rng, mp)
	case "cyberpunk":
		mmfrBuildCyberpunk(cfg, rng, mp)
	}

	allSubmeshes := []*mmfrSubmesh{mp.chassis, mp.accent, mp.metal, mp.glass, mp.ledA, mp.ledB}

	// Ground the assembly cleanly at Y = 0.
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	// Material parameters tailored per preset.
	chassisRough, chassisMetal, chassisCoat := float32(0.42), float32(0.22), float32(0.25)
	accentRough, accentMetal := float32(0.46), float32(0.14)
	metalRough, metalMetal := float32(0.24), float32(0.88)
	glassAlpha := float32(0.34)
	switch cfg.preset {
	case "bunker":
		chassisRough, chassisMetal, chassisCoat = 0.56, 0.34, 0.0
		accentRough, accentMetal = 0.54, 0.38
		metalRough, metalMetal = 0.36, 0.82
		glassAlpha = 0.40
	case "vaulttec":
		chassisRough, chassisMetal, chassisCoat = 0.38, 0.20, 0.35
		accentRough, accentMetal = 0.40, 0.16
		metalRough, metalMetal = 0.28, 0.84
		glassAlpha = 0.32
	case "pdp":
		chassisRough, chassisMetal, chassisCoat = 0.50, 0.28, 0.05
		accentRough, accentMetal = 0.36, 0.10
		metalRough, metalMetal = 0.22, 0.88
		glassAlpha = 0.36
	case "cyberpunk":
		chassisRough, chassisMetal, chassisCoat = 0.34, 0.48, 0.20
		accentRough, accentMetal = 0.40, 0.42
		metalRough, metalMetal = 0.20, 0.92
		glassAlpha = 0.30
	}

	chassisMat := scenemodel.Material{
		Name: "mainframe_chassis",
		BaseColor: math3d.Vec4{
			X: float32(cfg.chassisColor[0]),
			Y: float32(cfg.chassisColor[1]),
			Z: float32(cfg.chassisColor[2]),
			W: 1.0,
		},
		Roughness:          chassisRough,
		Metallic:           chassisMetal,
		Clearcoat:          chassisCoat,
		ClearcoatRoughness: 0.18,
	}

	accentMat := scenemodel.Material{
		Name: "mainframe_accent",
		BaseColor: math3d.Vec4{
			X: float32(cfg.accentColor[0]),
			Y: float32(cfg.accentColor[1]),
			Z: float32(cfg.accentColor[2]),
			W: 1.0,
		},
		Roughness: accentRough,
		Metallic:  accentMetal,
	}

	metalMat := scenemodel.Material{
		Name: "mainframe_metal",
		BaseColor: math3d.Vec4{
			X: float32(cfg.metalColor[0]),
			Y: float32(cfg.metalColor[1]),
			Z: float32(cfg.metalColor[2]),
			W: 1.0,
		},
		Roughness: metalRough,
		Metallic:  metalMetal,
	}

	glassMat := scenemodel.Material{
		Name: "mainframe_glass",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glassColor[0]),
			Y: float32(cfg.glassColor[1]),
			Z: float32(cfg.glassColor[2]),
			W: glassAlpha,
		},
		Roughness:   0.08,
		Metallic:    0.0,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	ledAMat := scenemodel.Material{
		Name: "mainframe_led_a",
		BaseColor: math3d.Vec4{
			X: float32(cfg.ledAColor[0]),
			Y: float32(cfg.ledAColor[1]),
			Z: float32(cfg.ledAColor[2]),
			W: 1.0,
		},
		Roughness: 0.14,
		Metallic:  0.05,
		Emissive: math3d.Vec3{
			X: float32(cfg.ledAColor[0] * mmfrEmissiveA),
			Y: float32(cfg.ledAColor[1] * mmfrEmissiveA),
			Z: float32(cfg.ledAColor[2] * mmfrEmissiveA),
		},
	}

	ledBMat := scenemodel.Material{
		Name: "mainframe_led_b",
		BaseColor: math3d.Vec4{
			X: float32(cfg.ledBColor[0]),
			Y: float32(cfg.ledBColor[1]),
			Z: float32(cfg.ledBColor[2]),
			W: 1.0,
		},
		Roughness: 0.14,
		Metallic:  0.05,
		Emissive: math3d.Vec3{
			X: float32(cfg.ledBColor[0] * mmfrEmissiveB),
			Y: float32(cfg.ledBColor[1] * mmfrEmissiveB),
			Z: float32(cfg.ledBColor[2] * mmfrEmissiveB),
		},
	}

	entries := []struct {
		sm  *mmfrSubmesh
		mat scenemodel.Material
	}{
		{mp.chassis, chassisMat},
		{mp.accent, accentMat},
		{mp.metal, metalMat},
		{mp.glass, glassMat},
		{mp.ledA, ledAMat},
		{mp.ledB, ledBMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   e.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mainframe")
	if err := root.AddChild(node); err != nil {
		return nil, MeshMainframeReport{}, fmt.Errorf("gen mesh mainframe: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mainframe": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mainframe",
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

	rep := MeshMainframeReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Bays:      cfg.bays,
		Reels:     cfg.reels,
		Lights:    cfg.lights,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mmfrCleanVec3(bMin),
		BoundsMax: mmfrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshMainframeGLB generates a procedural mainframe prop and writes it atomically to outPath.
func WriteMeshMainframeGLB(outPath string, opts MeshMainframeOptions) (MeshMainframeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshMainframeReport{}, errors.New("gen mesh mainframe: output path is required")
	}

	built, rep, err := BuildMeshMainframe(opts)
	if err != nil {
		return MeshMainframeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshMainframeReport{}, fmt.Errorf("gen mesh mainframe: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMainframeReport{}, fmt.Errorf("gen mesh mainframe: mkdir: %w", err)
	}
	if err := mmfrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMainframeReport{}, fmt.Errorf("gen mesh mainframe: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Low-level mesh builder & math primitives (all prefixed mmfr)
// ---------------------------------------------------------------------------

type mmfrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmfrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mmfrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmfrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmfrSubmesh) AddQuad(a, b, c, d mmfrVec3, n mmfrVec3, u0, v0, u1, v1 float64) {
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mmfrVec3 struct {
	x, y, z float64
}

func mmfrAdd(a, b mmfrVec3) mmfrVec3 { return mmfrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mmfrSub(a, b mmfrVec3) mmfrVec3 { return mmfrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mmfrScale(a mmfrVec3, s float64) mmfrVec3 { return mmfrVec3{a.x * s, a.y * s, a.z * s} }

func mmfrCross(a, b mmfrVec3) mmfrVec3 {
	return mmfrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mmfrUnit(a mmfrVec3) mmfrVec3 {
	nx, ny, nz := mmfrNormalize3(a.x, a.y, a.z)
	return mmfrVec3{nx, ny, nz}
}

func mmfrOrthoBasis(axis mmfrVec3) (mmfrVec3, mmfrVec3, mmfrVec3) {
	w := mmfrUnit(axis)
	ref := mmfrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mmfrVec3{1, 0, 0}
	}
	u := mmfrUnit(mmfrCross(ref, w))
	v := mmfrUnit(mmfrCross(w, u))
	return u, v, w
}

// mmfrAddBox adds an axis-aligned box [x0,x1] x [y0,y1] x [z0,z1] with outward normals and clean UVs.
func mmfrAddBox(m *mmfrSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-7 || y1-y0 < 1e-7 || z1-z0 < 1e-7 {
		return
	}
	// +Z front
	m.AddQuad(mmfrVec3{x0, y0, z1}, mmfrVec3{x1, y0, z1}, mmfrVec3{x1, y1, z1}, mmfrVec3{x0, y1, z1}, mmfrVec3{0, 0, 1}, 0, 0, 1, 1)
	// -Z back
	m.AddQuad(mmfrVec3{x1, y0, z0}, mmfrVec3{x0, y0, z0}, mmfrVec3{x0, y1, z0}, mmfrVec3{x1, y1, z0}, mmfrVec3{0, 0, -1}, 0, 0, 1, 1)
	// +X right
	m.AddQuad(mmfrVec3{x1, y0, z1}, mmfrVec3{x1, y0, z0}, mmfrVec3{x1, y1, z0}, mmfrVec3{x1, y1, z1}, mmfrVec3{1, 0, 0}, 0, 0, 1, 1)
	// -X left
	m.AddQuad(mmfrVec3{x0, y0, z0}, mmfrVec3{x0, y0, z1}, mmfrVec3{x0, y1, z1}, mmfrVec3{x0, y1, z0}, mmfrVec3{-1, 0, 0}, 0, 0, 1, 1)
	// +Y top
	m.AddQuad(mmfrVec3{x0, y1, z1}, mmfrVec3{x1, y1, z1}, mmfrVec3{x1, y1, z0}, mmfrVec3{x0, y1, z0}, mmfrVec3{0, 1, 0}, 0, 0, 1, 1)
	// -Y bottom
	m.AddQuad(mmfrVec3{x0, y0, z0}, mmfrVec3{x1, y0, z0}, mmfrVec3{x1, y0, z1}, mmfrVec3{x0, y0, z1}, mmfrVec3{0, -1, 0}, 0, 0, 1, 1)
}

// mmfrAddSlantedBox adds a prism extruded along X in [x0, x1] whose YZ profile is a quad (bottom-back, bottom-front, top-front, top-back).
func mmfrAddSlantedBox(m *mmfrSubmesh, x0, x1, yBot, zBack, zBotFront, yTop, zTopFront, zTopBack float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if x1-x0 < 1e-7 || yTop-yBot < 1e-7 {
		return
	}
	// Front slanted face
	fA := mmfrVec3{x0, yBot, zBotFront}
	fB := mmfrVec3{x1, yBot, zBotFront}
	fC := mmfrVec3{x1, yTop, zTopFront}
	fD := mmfrVec3{x0, yTop, zTopFront}
	nf := mmfrUnit(mmfrCross(mmfrSub(fB, fA), mmfrSub(fD, fA)))
	m.AddQuad(fA, fB, fC, fD, nf, 0, 0, 1, 1)

	// Back face
	bA := mmfrVec3{x1, yBot, zBack}
	bB := mmfrVec3{x0, yBot, zBack}
	bC := mmfrVec3{x0, yTop, zTopBack}
	bD := mmfrVec3{x1, yTop, zTopBack}
	nb := mmfrUnit(mmfrCross(mmfrSub(bB, bA), mmfrSub(bD, bA)))
	m.AddQuad(bA, bB, bC, bD, nb, 0, 0, 1, 1)

	// Top face
	tA := mmfrVec3{x0, yTop, zTopFront}
	tB := mmfrVec3{x1, yTop, zTopFront}
	tC := mmfrVec3{x1, yTop, zTopBack}
	tD := mmfrVec3{x0, yTop, zTopBack}
	m.AddQuad(tA, tB, tC, tD, mmfrVec3{0, 1, 0}, 0, 0, 1, 1)

	// Bottom face
	dA := mmfrVec3{x0, yBot, zBack}
	dB := mmfrVec3{x1, yBot, zBack}
	dC := mmfrVec3{x1, yBot, zBotFront}
	dD := mmfrVec3{x0, yBot, zBotFront}
	m.AddQuad(dA, dB, dC, dD, mmfrVec3{0, -1, 0}, 0, 0, 1, 1)

	// +X right cap
	m.AddQuad(
		mmfrVec3{x1, yBot, zBotFront},
		mmfrVec3{x1, yBot, zBack},
		mmfrVec3{x1, yTop, zTopBack},
		mmfrVec3{x1, yTop, zTopFront},
		mmfrVec3{1, 0, 0}, 0, 0, 1, 1,
	)
	// -X left cap
	m.AddQuad(
		mmfrVec3{x0, yBot, zBack},
		mmfrVec3{x0, yBot, zBotFront},
		mmfrVec3{x0, yTop, zTopFront},
		mmfrVec3{x0, yTop, zTopBack},
		mmfrVec3{-1, 0, 0}, 0, 0, 1, 1,
	)
}

// mmfrAddCylinderOriented adds a cylinder/frustum along p0 -> p1 with outward unit normals and UVs.
func mmfrAddCylinderOriented(m *mmfrSubmesh, p0, p1 mmfrVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mmfrSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mmfrOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mmfrVec3, rad, angle float64) mmfrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mmfrAdd(base, mmfrAdd(mmfrScale(uAxis, rad*c), mmfrScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mmfrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mmfrAdd(mmfrScale(uAxis, c), mmfrScale(vAxis, s))
		return mmfrUnit(mmfrAdd(mmfrScale(radDir, nr), mmfrScale(wAxis, nw)))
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
		nStart := mmfrScale(wAxis, -1)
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

// mmfrAddTorusOriented builds a closed torus ring centered at center with normal along axis.
func mmfrAddTorusOriented(m *mmfrSubmesh, center, axis mmfrVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mmfrOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mmfrVec3, mmfrVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mmfrAdd(mmfrScale(uAxis, ca), mmfrScale(vAxis, sa))
		n := mmfrUnit(mmfrAdd(mmfrScale(radDir, cb), mmfrScale(wAxis, sb)))
		p := mmfrAdd(center, mmfrAdd(mmfrScale(radDir, majorR+minorR*cb), mmfrScale(wAxis, minorR*sb)))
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

// ---------------------------------------------------------------------------
// Reusable mainframe sub-assemblies
// ---------------------------------------------------------------------------

// mmfrAddSpokedReel builds a magnetic tape reel facing +Z with outer flange, tape pack, brushed hub, and 3 spokes.
func mmfrAddSpokedReel(mp *mmfrParts, cx, cy, zBack, radius, depth float64, segs int, rot float64) {
	if radius <= 1e-4 || depth <= 1e-4 {
		return
	}
	rSegs := segs
	if rSegs < 10 {
		rSegs = 10
	}
	// Back flange (accent)
	mmfrAddCylinderOriented(mp.accent, mmfrVec3{cx, cy, zBack}, mmfrVec3{cx, cy, zBack + depth*0.18}, radius, radius, rSegs, rot, false, true, true)
	// Magnetic tape wound pack (dark chassis/accent core)
	tapeR := radius * 0.80
	mmfrAddCylinderOriented(mp.chassis, mmfrVec3{cx, cy, zBack + depth*0.18}, mmfrVec3{cx, cy, zBack + depth*0.74}, tapeR, tapeR, rSegs, rot, false, false, true)
	// Outer rim ring on front flange (metal)
	mmfrAddTorusOriented(mp.metal, mmfrVec3{cx, cy, zBack + depth*0.80}, mmfrVec3{0, 0, 1}, radius*0.92, radius*0.08, rSegs, 6)
	// Brushed aluminum center hub
	hubR := radius * 0.28
	mmfrAddCylinderOriented(mp.metal, mmfrVec3{cx, cy, zBack + depth*0.15}, mmfrVec3{cx, cy, zBack + depth*1.02}, hubR, hubR*0.92, rSegs, rot, false, false, true)
	// Center spindle cap
	mmfrAddCylinderOriented(mp.accent, mmfrVec3{cx, cy, zBack + depth*1.02}, mmfrVec3{cx, cy, zBack + depth*1.12}, hubR*0.42, hubR*0.35, 8, rot, false, false, true)
	// 3 radial spokes connecting hub to outer rim
	for i := 0; i < 3; i++ {
		ang := rot + float64(i)*2.0*math.Pi/3.0
		p0 := mmfrVec3{cx + math.Cos(ang)*hubR*0.85, cy + math.Sin(ang)*hubR*0.85, zBack + depth*0.80}
		p1 := mmfrVec3{cx + math.Cos(ang)*radius*0.90, cy + math.Sin(ang)*radius*0.90, zBack + depth*0.80}
		mmfrAddCylinderOriented(mp.metal, p0, p1, radius*0.065, radius*0.055, 6, 0, true, true, true)
	}
}

// mmfrAddIndicatorBank places rows of recessed indicator lamps along a panel face at zFront.
func mmfrAddIndicatorBank(mp *mmfrParts, x0, x1, y0, y1, zFront float64, count int, rows int, rng *mmfrRNG) {
	if count <= 0 || rows <= 0 || x1 <= x0 || y1 <= y0 {
		return
	}
	w := x1 - x0
	h := y1 - y0
	cols := count
	if cols > 32 {
		cols = 32
	}
	cellW := w / float64(cols)
	cellH := h / float64(rows)
	lampW := math.Min(cellW*0.62, 0.032)
	lampH := math.Min(cellH*0.56, 0.026)
	lampD := 0.012

	for r := 0; r < rows; r++ {
		cy := y0 + (float64(r)+0.5)*cellH
		for c := 0; c < cols; c++ {
			cx := x0 + (float64(c)+0.5)*cellW
			roll := rng.Float64()
			var target *mmfrSubmesh
			switch {
			case roll < 0.36:
				target = mp.ledA
			case roll < 0.64:
				target = mp.ledB
			default:
				target = mp.accent
			}
			mmfrAddBox(target, cx-lampW*0.5, cy-lampH*0.5, zFront, cx+lampW*0.5, cy+lampH*0.5, zFront+lampD)
		}
	}
}

// mmfrAddCoolingLouvers places angled horizontal metal ventilation slats inside a rectangle at zFront.
func mmfrAddCoolingLouvers(m *mmfrSubmesh, x0, x1, y0, y1, zFront, depth float64, slats int) {
	if slats <= 0 || x1 <= x0 || y1 <= y0 {
		return
	}
	step := (y1 - y0) / float64(slats)
	slatH := step * 0.42
	for i := 0; i < slats; i++ {
		sy := y0 + (float64(i)+0.25)*step
		mmfrAddSlantedBox(m, x0, x1, sy, zFront-depth, zFront+depth*0.35, sy+slatH, zFront-depth*0.15, zFront-depth)
	}
}

// mmfrAddOscilloscopeCRT builds a recessed CRT monitor with glowing waveform trace bars and tinted glass screen.
func mmfrAddOscilloscopeCRT(mp *mmfrParts, cx, cy, w, h, zFace float64, segs int, rng *mmfrRNG) {
	frameT := math.Min(w, h) * 0.08
	// Outer bezel frame (metal)
	mmfrAddBox(mp.metal, cx-w*0.5, cy-h*0.5, zFace, cx+w*0.5, cy-h*0.5+frameT, zFace+0.028)
	mmfrAddBox(mp.metal, cx-w*0.5, cy+h*0.5-frameT, zFace, cx+w*0.5, cy+h*0.5, zFace+0.028)
	mmfrAddBox(mp.metal, cx-w*0.5, cy-h*0.5, zFace, cx-w*0.5+frameT, cy+h*0.5, zFace+0.028)
	mmfrAddBox(mp.metal, cx+w*0.5-frameT, cy-h*0.5, zFace, cx+w*0.5, cy+h*0.5, zFace+0.028)

	// Dark recessed screen backing
	iw := w - 2*frameT
	ih := h - 2*frameT
	mmfrAddBox(mp.accent, cx-iw*0.5, cy-ih*0.5, zFace-0.02, cx+iw*0.5, cy+ih*0.5, zFace+0.002)

	// Emissive waveform trace segments inside CRT
	steps := 10
	if segs > 16 {
		steps = 14
	}
	phase := rng.Float64() * 2.0 * math.Pi
	barR := math.Min(iw, ih) * 0.022
	var prev mmfrVec3
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		px := cx - iw*0.42 + t*iw*0.84
		py := cy + math.Sin(t*3.2*math.Pi+phase)*ih*0.24*math.Sin(t*math.Pi)
		pt := mmfrVec3{px, py, zFace + 0.008}
		if i > 0 {
			mmfrAddCylinderOriented(mp.ledA, prev, pt, barR, barR, 6, 0, false, true, true)
		}
		prev = pt
	}
	// Baseline graticule bar
	mmfrAddBox(mp.ledA, cx-iw*0.44, cy-barR*0.4, zFace+0.004, cx+iw*0.44, cy+barR*0.4, zFace+0.007)

	// Protective tinted glass faceplate
	mmfrAddBox(mp.glass, cx-iw*0.5, cy-ih*0.5, zFace+0.016, cx+iw*0.5, cy+ih*0.5, zFace+0.023)
}

// mmfrAddAnalogMeter builds a circular analog dial gauge with metal bezel, needle, and glass lens.
func mmfrAddAnalogMeter(mp *mmfrParts, cx, cy, zFace, radius float64, segs int, needleAngle float64) {
	rSegs := segs
	if rSegs > 20 {
		rSegs = 20
	}
	// Outer bezel ring
	mmfrAddCylinderOriented(mp.metal, mmfrVec3{cx, cy, zFace}, mmfrVec3{cx, cy, zFace + 0.022}, radius, radius*0.96, rSegs, 0, false, false, true)
	// Dial face
	mmfrAddCylinderOriented(mp.accent, mmfrVec3{cx, cy, zFace + 0.008}, mmfrVec3{cx, cy, zFace + 0.015}, radius*0.84, radius*0.84, rSegs, 0, false, false, true)
	// Glowing needle
	tipX := cx + math.Cos(needleAngle)*radius*0.72
	tipY := cy + math.Sin(needleAngle)*radius*0.72
	mmfrAddCylinderOriented(mp.ledA, mmfrVec3{cx, cy, zFace + 0.018}, mmfrVec3{tipX, tipY, zFace + 0.018}, radius*0.045, radius*0.02, 6, 0, false, true, true)
	// Glass cover disc
	mmfrAddCylinderOriented(mp.glass, mmfrVec3{cx, cy, zFace + 0.021}, mmfrVec3{cx, cy, zFace + 0.025}, radius*0.86, radius*0.86, rSegs, 0, false, false, true)
}

// mmfrAddVacuumTube builds a vintage glass vacuum tube with metal base, glowing filament, and glass dome.
func mmfrAddVacuumTube(mp *mmfrParts, cx, yBase, cz, radius, height float64, segs int) {
	tSegs := segs
	if tSegs > 18 {
		tSegs = 18
	}
	baseH := height * 0.22
	mmfrAddCylinderOriented(mp.metal, mmfrVec3{cx, yBase, cz}, mmfrVec3{cx, yBase + baseH, cz}, radius*1.08, radius*1.04, tSegs, 0, false, true, true)
	// Glowing inner filament column
	mmfrAddCylinderOriented(mp.ledB, mmfrVec3{cx, yBase + baseH, cz}, mmfrVec3{cx, yBase + height*0.76, cz}, radius*0.36, radius*0.26, 8, 0, false, false, true)
	// Glass envelope body + tapered dome cap
	mmfrAddCylinderOriented(mp.glass, mmfrVec3{cx, yBase + baseH, cz}, mmfrVec3{cx, yBase + height*0.80, cz}, radius*0.92, radius*0.92, tSegs, 0, false, false, false)
	mmfrAddCylinderOriented(mp.glass, mmfrVec3{cx, yBase + height*0.80, cz}, mmfrVec3{cx, yBase + height, cz}, radius*0.92, radius*0.22, tSegs, 0, false, false, true)
}

// mmfrAddToggleRow builds iconic alternating paddle toggle switches (e.g., DEC PDP-11).
func mmfrAddToggleRow(mp *mmfrParts, x0, x1, cy, zFace float64, count int, rng *mmfrRNG) {
	if count <= 0 || x1 <= x0 {
		return
	}
	step := (x1 - x0) / float64(count)
	swW := math.Min(step*0.64, 0.026)
	swH := 0.042
	for i := 0; i < count; i++ {
		cx := x0 + (float64(i)+0.5)*step
		// Metal mounting collar
		mmfrAddBox(mp.metal, cx-swW*0.38, cy-swH*0.22, zFace, cx+swW*0.38, cy+swH*0.22, zFace+0.010)
		// Alternating color groups (3 accent crimson, 3 brighter ledB magenta/red)
		var target *mmfrSubmesh
		if (i/3)%2 == 0 {
			target = mp.accent
		} else {
			target = mp.ledB
		}
		// Up or down switch tilt determined by RNG
		up := rng.Float64() > 0.45
		if up {
			mmfrAddSlantedBox(target, cx-swW*0.5, cx+swW*0.5, cy-swH*0.15, zFace+0.008, zFace+0.026, cy+swH*0.55, zFace+0.044, zFace+0.014)
		} else {
			mmfrAddSlantedBox(target, cx-swW*0.5, cx+swW*0.5, cy-swH*0.55, zFace+0.014, zFace+0.044, cy+swH*0.15, zFace+0.026, zFace+0.008)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 1: 1960s IBM System/360 multi-bay tape-drive mainframe bank
// ---------------------------------------------------------------------------

func mmfrBuildIBM360(cfg mmfrNormalizedOpts, rng *mmfrRNG, mp *mmfrParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := H * 0.055
	gap := math.Min(0.035, W*0.012)
	bayW := (W - gap*float64(cfg.bays-1)) / float64(cfg.bays)
	cabDepth := D * 0.72
	zBack := -D * 0.5
	zFront := zBack + cabDepth

	// Continuous recessed steel plinth base
	mmfrAddBox(mp.accent, -W*0.49, 0, zBack+0.02, W*0.49, plinthH, zFront-0.02)
	// Top unifying bus duct header across all bays
	topTrimH := H * 0.035
	mmfrAddBox(mp.metal, -W*0.5, H-topTrimH, zBack+0.03, W*0.5, H, zFront)

	centerBay := cfg.bays / 2
	for b := 0; b < cfg.bays; b++ {
		bx0 := -W*0.5 + float64(b)*(bayW+gap)
		bx1 := bx0 + bayW
		bcx := 0.5 * (bx0 + bx1)
		isConsoleBay := (b == centerBay) && (cfg.bays == 1 || cfg.bays >= 3)
		isTapeBay := !isConsoleBay || cfg.bays == 1

		// Main royal-blue cabinet shell
		mmfrAddBox(mp.chassis, bx0, plinthH, zBack, bx1, H-topTrimH, zFront)

		// Brushed aluminum vertical trim rails framing each bay
		railW := math.Min(0.024, bayW*0.04)
		mmfrAddBox(mp.metal, bx0, plinthH, zFront, bx0+railW, H-topTrimH, zFront+0.014)
		mmfrAddBox(mp.metal, bx1-railW, plinthH, zFront, bx1, H-topTrimH, zFront+0.014)

		// Cream upper header fascia bar
		headerY0 := H * 0.86
		mmfrAddBox(mp.accent, bx0+railW, headerY0, zFront, bx1-railW, H-topTrimH-0.01, zFront+0.018)

		if isTapeBay && cfg.reels > 0 {
			// Glass-fronted magnetic tape-drive column
			winY0 := H * 0.42
			winY1 := H * 0.84
			winX0 := bx0 + bayW*0.09
			winX1 := bx1 - bayW*0.09
			// Dark recessed interior backing
			mmfrAddBox(mp.accent, winX0, winY0, zFront-0.04, winX1, winY1, zFront+0.002)
			// Brushed aluminum window frame
			fT := 0.018
			mmfrAddBox(mp.metal, winX0-fT, winY0-fT, zFront, winX1+fT, winY0, zFront+0.048)
			mmfrAddBox(mp.metal, winX0-fT, winY1, zFront, winX1+fT, winY1+fT, zFront+0.048)
			mmfrAddBox(mp.metal, winX0-fT, winY0, zFront, winX0, winY1, zFront+0.048)
			mmfrAddBox(mp.metal, winX1, winY0, zFront, winX1+fT, winY1, zFront+0.048)

			// Place spoked magnetic tape reels inside glass bay
			reelsInBay := cfg.reels
			if reelsInBay > 4 {
				reelsInBay = 4
			}
			reelCols := 2
			if reelsInBay == 1 {
				reelCols = 1
			}
			reelRows := (reelsInBay + reelCols - 1) / reelCols
			cellW := (winX1 - winX0) / float64(reelCols)
			cellH := (winY1 - winY0) / float64(reelRows)
			reelR := math.Min(cellW, cellH) * 0.39
			placed := 0
			for r := 0; r < reelRows && placed < reelsInBay; r++ {
				for c := 0; c < reelCols && placed < reelsInBay; c++ {
					rcx := winX0 + (float64(c)+0.5)*cellW
					rcy := winY1 - (float64(r)+0.5)*cellH
					mmfrAddSpokedReel(mp, rcx, rcy, zFront+0.003, reelR, 0.032, cfg.segments, rng.Float64()*2.0*math.Pi)
					placed++
				}
			}
			// Vacuum tape-column guides & read/write head bar below reels
			mmfrAddBox(mp.metal, winX0+0.02, winY0+0.02, zFront+0.005, winX1-0.02, winY0+0.055, zFront+0.025)
			// Tinted glass sliding window door
			mmfrAddBox(mp.glass, winX0, winY0, zFront+0.040, winX1, winY1, zFront+0.047)

			// Lower cream service door with aluminum louver vent
			mmfrAddBox(mp.accent, bx0+bayW*0.08, plinthH+0.03, zFront, bx1-bayW*0.08, H*0.38, zFront+0.016)
			mmfrAddCoolingLouvers(mp.metal, bx0+bayW*0.14, bx1-bayW*0.14, plinthH+0.07, H*0.24, zFront+0.016, 0.018, 6)
			// Status indicator strip on header
			mmfrAddIndicatorBank(mp, bx0+bayW*0.14, bx1-bayW*0.14, headerY0+0.02, H-topTrimH-0.025, zFront+0.018, mmfrScaledLights(cfg.lights, 2), 1, rng)
		}

		if isConsoleBay {
			// Processor control lamp matrix (rows of glowing red/amber/white indicator lamps)
			panelY0 := H * 0.54
			panelY1 := H * 0.83
			if cfg.bays == 1 {
				panelY0 = H * 0.25
				panelY1 = H * 0.39
			}
			mmfrAddBox(mp.accent, bx0+bayW*0.07, panelY0, zFront, bx1-bayW*0.07, panelY1, zFront+0.024)
			mmfrAddBox(mp.metal, bx0+bayW*0.06, panelY1, zFront, bx1-bayW*0.06, panelY1+0.016, zFront+0.030)
			mmfrAddBox(mp.metal, bx0+bayW*0.06, panelY0-0.016, zFront, bx1-bayW*0.06, panelY0, zFront+0.030)
			rows := 3
			if cfg.bays == 1 {
				rows = 2
			}
			mmfrAddIndicatorBank(mp, bx0+bayW*0.10, bx1-bayW*0.10, panelY0+0.02, panelY1-0.02, zFront+0.024, cfg.lights, rows, rng)

			// Slanted cream operator desk console protruding forward to z = +D*0.5
			deskY := H * 0.37
			deskH := H * 0.13
			deskZFront := D * 0.5
			mmfrAddSlantedBox(mp.accent, bx0+bayW*0.04, bx1-bayW*0.04, deskY, zFront, deskZFront, deskY+deskH, zFront+0.05, zFront)
			// Metal support legs under operator desk
			legW := 0.035
			mmfrAddBox(mp.metal, bx0+bayW*0.08, 0, deskZFront-0.07, bx0+bayW*0.08+legW, deskY, deskZFront-0.03)
			mmfrAddBox(mp.metal, bx1-bayW*0.08-legW, 0, deskZFront-0.07, bx1-bayW*0.08, deskY, deskZFront-0.03)

			// Punch-card reader hopper on right side of operator desk
			hopX0 := bcx + bayW*0.06
			hopX1 := bx1 - bayW*0.10
			if hopX1 > hopX0+0.04 {
				mmfrAddBox(mp.metal, hopX0, deskY+deskH*0.35, zFront+0.04, hopX1, deskY+deskH*0.95, deskZFront-0.05)
				// Angled punch-card stack inside hopper
				mmfrAddSlantedBox(mp.accent, hopX0+0.015, hopX1-0.015, deskY+deskH*0.45, zFront+0.06, deskZFront-0.08, deskY+deskH*1.12, deskZFront-0.12, zFront+0.05)
			}

			// Operator keyboard / rotary switch strip on left side of desk
			keyX0 := bx0 + bayW*0.10
			keyX1 := bcx - bayW*0.02
			if keyX1 > keyX0+0.04 {
				mmfrAddBox(mp.chassis, keyX0, deskY+deskH*0.25, zFront+0.08, keyX1, deskY+deskH*0.48, deskZFront-0.04)
				mmfrAddIndicatorBank(mp, keyX0+0.01, keyX1-0.01, deskY+deskH*0.30, deskY+deskH*0.44, deskZFront-0.04, mmfrScaledLights(cfg.lights, 3), 1, rng)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 2: Cold War NORAD bunker missile-command mainframe wall
// ---------------------------------------------------------------------------

func mmfrBuildBunker(cfg mmfrNormalizedOpts, rng *mmfrRNG, mp *mmfrParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := H * 0.065
	zBack := -D * 0.5
	zFront := D * 0.34
	bayW := W / float64(cfg.bays)

	// Heavy bolted steel floor skirt
	mmfrAddBox(mp.accent, -W*0.5, 0, zBack, W*0.5, plinthH, zFront+0.04)
	// Overhead armored blast hood
	hoodY0 := H * 0.90
	mmfrAddSlantedBox(mp.accent, -W*0.5, W*0.5, hoodY0, zBack, zFront+0.08, H, zFront, zBack)

	// Overhead heavy conduit manifold pipes
	pipeY := H * 0.945
	mmfrAddCylinderOriented(mp.metal, mmfrVec3{-W * 0.48, pipeY, zFront + 0.03}, mmfrVec3{W * 0.48, pipeY, zFront + 0.03}, 0.024, 0.024, cfg.segments, 0, false, true, true)

	centerBay := cfg.bays / 2
	for b := 0; b < cfg.bays; b++ {
		bx0 := -W*0.5 + float64(b)*bayW
		bx1 := bx0 + bayW
		bcx := 0.5 * (bx0 + bx1)

		// Main olive-drab armored bay chassis
		mmfrAddBox(mp.chassis, bx0+0.015, plinthH, zBack, bx1-0.015, hoodY0, zFront)

		// Heavy charcoal vertical blast ribs between bays
		ribW := math.Min(0.042, bayW*0.06)
		mmfrAddBox(mp.accent, bx0, plinthH, zBack+0.02, bx0+ribW, hoodY0, zFront+0.032)
		if b == cfg.bays-1 {
			mmfrAddBox(mp.accent, bx1-ribW, plinthH, zBack+0.02, bx1, hoodY0, zFront+0.032)
		}

		// Lower heavy armored blast door with steel T-handle & hinges
		doorX0 := bx0 + bayW*0.10
		doorX1 := bx1 - bayW*0.10
		doorY0 := plinthH + 0.04
		doorY1 := H * 0.42
		mmfrAddBox(mp.accent, doorX0, doorY0, zFront, doorX1, doorY1, zFront+0.036)
		// Door hinges on left edge
		for _, hy := range []float64{doorY0 + 0.08, doorY1 - 0.08} {
			mmfrAddCylinderOriented(mp.metal, mmfrVec3{doorX0 + 0.01, hy - 0.03, zFront + 0.038}, mmfrVec3{doorX0 + 0.01, hy + 0.03, zFront + 0.038}, 0.014, 0.014, 8, 0, false, true, true)
		}
		// Steel T-handle latch on right edge
		hx := doorX1 - 0.06
		hy := 0.5 * (doorY0 + doorY1)
		mmfrAddBox(mp.metal, hx-0.012, hy-0.012, zFront+0.036, hx+0.012, hy+0.012, zFront+0.072)
		mmfrAddBox(mp.metal, hx-0.010, hy-0.055, zFront+0.064, hx+0.010, hy+0.055, zFront+0.080)

		// Upper instrumentation band
		if b == centerBay {
			// Prominent glowing amber oscilloscope CRT
			crtW := (bx1 - bx0) * 0.68
			crtH := H * 0.23
			mmfrAddOscilloscopeCRT(mp, bcx, H*0.68, crtW, crtH, zFront+0.006, cfg.segments, rng)

			// Slanted tactical missile-command console shelf below CRT
			mmfrAddSlantedBox(mp.accent, bx0+bayW*0.06, bx1-bayW*0.06, H*0.44, zFront, D*0.5, H*0.54, zFront+0.04, zFront)
			mmfrAddIndicatorBank(mp, bx0+bayW*0.12, bx1-bayW*0.12, H*0.46, H*0.52, D*0.47, cfg.lights, 2, rng)
		} else {
			// Analog circular dial meters row
			meterCount := 2
			if bayW > 0.85 {
				meterCount = 3
			}
			mStep := (bx1 - bx0 - 0.12) / float64(meterCount)
			mR := math.Min(mStep*0.38, H*0.065)
			for m := 0; m < meterCount; m++ {
				mx := bx0 + 0.06 + (float64(m)+0.5)*mStep
				ang := 0.25*math.Pi + rng.Float64()*0.5*math.Pi
				mmfrAddAnalogMeter(mp, mx, H*0.79, zFront+0.004, mR, cfg.segments, ang)
			}

			// Armored tape backup reels or cooling louvers
			if cfg.reels > 0 {
				winX0 := bx0 + bayW*0.12
				winX1 := bx1 - bayW*0.12
				winY0 := H * 0.48
				winY1 := H * 0.69
				mmfrAddBox(mp.accent, winX0, winY0, zFront-0.02, winX1, winY1, zFront+0.004)
				rCount := 2
				if cfg.reels == 1 {
					rCount = 1
				}
				rStep := (winX1 - winX0) / float64(rCount)
				reelR := math.Min(rStep*0.38, (winY1-winY0)*0.40)
				for r := 0; r < rCount; r++ {
					rx := winX0 + (float64(r)+0.5)*rStep
					mmfrAddSpokedReel(mp, rx, 0.5*(winY0+winY1), zFront+0.004, reelR, 0.028, cfg.segments, rng.Float64()*2.0*math.Pi)
				}
				mmfrAddBox(mp.glass, winX0, winY0, zFront+0.036, winX1, winY1, zFront+0.043)
			} else {
				mmfrAddCoolingLouvers(mp.metal, bx0+bayW*0.12, bx1-bayW*0.12, H*0.48, H*0.68, zFront+0.012, 0.020, 7)
			}

			// Alert lamp strip
			mmfrAddIndicatorBank(mp, bx0+bayW*0.14, bx1-bayW*0.14, H*0.84, H*0.88, zFront+0.008, mmfrScaledLights(cfg.lights, 2), 1, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 3: 1950s atompunk Fallout/Vault-Tec vacuum-tube computer bank
// ---------------------------------------------------------------------------

func mmfrBuildVaultTec(cfg mmfrNormalizedOpts, rng *mmfrRNG, mp *mmfrParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := H * 0.07
	zBack := -D * 0.5
	zFront := D * 0.30
	bayW := W / float64(cfg.bays)

	// Rounded retro steel skirt base
	mmfrAddBox(mp.accent, -W*0.48, 0, zBack+0.03, W*0.48, plinthH, zFront+0.02)
	// Retro chrome bumper rails along bottom and mid-waist
	mmfrAddCylinderOriented(mp.metal, mmfrVec3{-W * 0.49, plinthH + 0.02, zFront + 0.03}, mmfrVec3{W * 0.49, plinthH + 0.02, zFront + 0.03}, 0.018, 0.018, cfg.segments, 0, false, true, true)

	// Rounded atompunk top canopy hood (layered bevels to exact H)
	tubeDeckY := H * 0.78
	mmfrAddBox(mp.chassis, -W*0.5, plinthH, zBack, W*0.5, tubeDeckY, zFront)
	// Back wall rises behind exposed vacuum tube gallery up to rounded hood
	mmfrAddBox(mp.chassis, -W*0.5, tubeDeckY, zBack, W*0.5, H*0.93, zBack+D*0.35)
	mmfrAddSlantedBox(mp.chassis, -W*0.48, W*0.48, H*0.93, zBack, zFront-0.06, H, zFront-0.14, zBack+0.04)

	// Exposed glowing vacuum-tube array along top deck across all bays
	tubeCount := cfg.bays * 4
	if tubeCount < 4 {
		tubeCount = 4
	}
	if tubeCount > 24 {
		tubeCount = 24
	}
	tStep := (W * 0.88) / float64(tubeCount)
	tubeR := math.Min(tStep*0.32, 0.034)
	tubeH := H * 0.145
	for i := 0; i < tubeCount; i++ {
		tx := -W*0.44 + (float64(i)+0.5)*tStep
		tz := zFront - 0.10
		mmfrAddVacuumTube(mp, tx, tubeDeckY, tz, tubeR, tubeH, cfg.segments)
	}
	// Brass protective guard rail in front of vacuum tubes
	mmfrAddCylinderOriented(mp.metal, mmfrVec3{-W * 0.46, tubeDeckY + tubeH*0.52, zFront - 0.02}, mmfrVec3{W * 0.46, tubeDeckY + tubeH*0.52, zFront - 0.02}, 0.010, 0.010, 10, 0, false, true, true)

	centerBay := cfg.bays / 2
	for b := 0; b < cfg.bays; b++ {
		bx0 := -W*0.5 + float64(b)*bayW
		bx1 := bx0 + bayW
		bcx := 0.5 * (bx0 + bx1)

		// Vertical chrome rib trim between bays
		if b > 0 {
			mmfrAddCylinderOriented(mp.metal, mmfrVec3{bx0, plinthH, zFront + 0.008}, mmfrVec3{bx0, tubeDeckY, zFront + 0.008}, 0.015, 0.015, 10, 0, false, true, true)
		}

		// Retro mustard/cream control console ledge protruding to +D*0.5
		mmfrAddSlantedBox(mp.accent, bx0+bayW*0.06, bx1-bayW*0.06, H*0.32, zFront, D*0.5, H*0.44, zFront+0.04, zFront)
		// Chunky rotary control knobs on console ledge
		knobCount := 3
		kStep := (bayW * 0.72) / float64(knobCount)
		for k := 0; k < knobCount; k++ {
			kx := bx0 + bayW*0.14 + (float64(k)+0.5)*kStep
			mmfrAddCylinderOriented(mp.metal, mmfrVec3{kx, H * 0.38, D*0.46 - 0.01}, mmfrVec3{kx, H * 0.40, D*0.46 + 0.028}, 0.022, 0.018, 10, 0, false, false, true)
		}
		// Speaker grille louvers below console
		mmfrAddCoolingLouvers(mp.metal, bx0+bayW*0.14, bx1-bayW*0.14, plinthH+0.06, H*0.26, zFront+0.012, 0.016, 6)

		if b == centerBay {
			// Green phosphor CRT status monitor in center bay
			mmfrAddOscilloscopeCRT(mp, bcx, H*0.60, bayW*0.72, H*0.22, zFront+0.008, cfg.segments, rng)
			mmfrAddIndicatorBank(mp, bx0+bayW*0.12, bx1-bayW*0.12, H*0.72, H*0.76, zFront+0.010, cfg.lights, 1, rng)
		} else if cfg.reels > 0 {
			// Spinning tape reels in circular chrome porthole frames
			reelsHere := 2
			if cfg.reels == 1 {
				reelsHere = 1
			}
			rStep := (bayW * 0.80) / float64(reelsHere)
			reelR := math.Min(rStep*0.40, H*0.11)
			for r := 0; r < reelsHere; r++ {
				rx := bx0 + bayW*0.10 + (float64(r)+0.5)*rStep
				ry := H * 0.60
				mmfrAddTorusOriented(mp.metal, mmfrVec3{rx, ry, zFront + 0.015}, mmfrVec3{0, 0, 1}, reelR*1.08, 0.012, cfg.segments, 6)
				mmfrAddSpokedReel(mp, rx, ry, zFront+0.003, reelR, 0.030, cfg.segments, rng.Float64()*2.0*math.Pi)
			}
			mmfrAddIndicatorBank(mp, bx0+bayW*0.14, bx1-bayW*0.14, H*0.72, H*0.76, zFront+0.010, mmfrScaledLights(cfg.lights, 2), 1, rng)
		} else {
			mmfrAddAnalogMeter(mp, bcx, H*0.60, zFront+0.008, math.Min(bayW*0.26, H*0.09), cfg.segments, 0.35*math.Pi)
			mmfrAddIndicatorBank(mp, bx0+bayW*0.14, bx1-bayW*0.14, H*0.72, H*0.76, zFront+0.010, mmfrScaledLights(cfg.lights, 2), 1, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 4: 1970s/1980s DEC PDP-11 toggle-switch minicomputer cabinet
// ---------------------------------------------------------------------------

func mmfrBuildPDP(cfg mmfrNormalizedOpts, rng *mmfrRNG, mp *mmfrParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := H * 0.06
	gap := math.Min(0.025, W*0.010)
	bayW := (W - gap*float64(cfg.bays-1)) / float64(cfg.bays)
	zBack := -D * 0.5
	zFront := D * 0.42

	// Floor plinth
	mmfrAddBox(mp.chassis, -W*0.49, 0, zBack+0.02, W*0.49, plinthH, zFront-0.02)

	for b := 0; b < cfg.bays; b++ {
		bx0 := -W*0.5 + float64(b)*(bayW+gap)
		bx1 := bx0 + bayW
		bcx := 0.5 * (bx0 + bx1)

		// Charcoal-black 19-inch rack cabinet enclosure
		mmfrAddBox(mp.chassis, bx0, plinthH, zBack, bx1, H, zFront)

		// Brushed aluminum vertical 19-inch rack mounting rails
		railW := math.Min(0.028, bayW*0.045)
		mmfrAddBox(mp.metal, bx0+0.01, plinthH, zFront, bx0+0.01+railW, H-0.02, zFront+0.016)
		mmfrAddBox(mp.metal, bx1-0.01-railW, plinthH, zFront, bx1-0.01, H-0.02, zFront+0.016)

		innerX0 := bx0 + 0.015 + railW
		innerX1 := bx1 - 0.015 - railW

		// Iconic crimson-and-black PDP-11 front operator console module
		conY0 := H * 0.46
		conY1 := H * 0.68
		mmfrAddBox(mp.accent, innerX0, conY0, zFront, innerX1, conY1, zFront+0.026)
		// Upper dark register bezel with blinking amber LEDs behind smoked acrylic
		regY0 := conY0 + (conY1-conY0)*0.52
		regY1 := conY1 - 0.015
		mmfrAddBox(mp.chassis, innerX0+0.015, regY0, zFront+0.024, innerX1-0.015, regY1, zFront+0.032)
		mmfrAddIndicatorBank(mp, innerX0+0.025, innerX1-0.025, regY0+0.012, regY1-0.012, zFront+0.032, cfg.lights, 2, rng)
		mmfrAddBox(mp.glass, innerX0+0.015, regY0, zFront+0.045, innerX1-0.015, regY1, zFront+0.050)

		// Iconic row of alternating red/magenta paddle toggle switches
		swCount := cfg.lights
		if swCount < 6 {
			swCount = 6
		}
		if swCount > 22 {
			swCount = 22
		}
		mmfrAddToggleRow(mp, innerX0+0.02, innerX1-0.06, conY0+(conY1-conY0)*0.24, zFront+0.026, swCount, rng)
		// Keylock cylinder on right side of console
		mmfrAddCylinderOriented(mp.metal, mmfrVec3{innerX1 - 0.03, conY0 + (conY1-conY0)*0.24, zFront + 0.026}, mmfrVec3{innerX1 - 0.03, conY0 + (conY1-conY0)*0.24, zFront + 0.048}, 0.014, 0.014, 10, 0, false, false, true)

		// Upper rack unit: magnetic tape drive or disk pack drawer
		upY0 := H * 0.71
		upY1 := H * 0.96
		if cfg.reels > 0 {
			mmfrAddBox(mp.chassis, innerX0, upY0, zFront-0.02, innerX1, upY1, zFront+0.008)
			reelsInBay := 2
			if cfg.reels == 1 {
				reelsInBay = 1
			}
			rStep := (innerX1 - innerX0) / float64(reelsInBay)
			reelR := math.Min(rStep*0.38, (upY1-upY0)*0.40)
			for r := 0; r < reelsInBay; r++ {
				rx := innerX0 + (float64(r)+0.5)*rStep
				mmfrAddSpokedReel(mp, rx, 0.5*(upY0+upY1), zFront+0.008, reelR, 0.028, cfg.segments, rng.Float64()*2.0*math.Pi)
			}
			mmfrAddBox(mp.glass, innerX0, upY0, zFront+0.040, innerX1, upY1, zFront+0.046)
		} else {
			mmfrAddBox(mp.accent, innerX0, upY0, zFront, innerX1, upY1, zFront+0.020)
			mmfrAddCoolingLouvers(mp.metal, innerX0+0.02, innerX1-0.02, upY0+0.03, upY1-0.03, zFront+0.020, 0.016, 6)
		}

		// Lower rack units: removable disk-pack drawer + vented blower panel
		mmfrAddBox(mp.accent, innerX0, H*0.26, zFront, innerX1, H*0.43, zFront+0.022)
		// Chrome drawer pull handle
		mmfrAddBox(mp.metal, bcx-bayW*0.18, H*0.34, zFront+0.022, bcx+bayW*0.18, H*0.355, zFront+0.052)
		// Bottom blower louver panel
		mmfrAddCoolingLouvers(mp.metal, innerX0+0.015, innerX1-0.015, plinthH+0.04, H*0.23, zFront+0.014, 0.018, 7)
	}
}

// ---------------------------------------------------------------------------
// Preset 5: Cyberpunk megacorp neural-vault mainframe monolith
// ---------------------------------------------------------------------------

func mmfrBuildCyberpunk(cfg mmfrNormalizedOpts, rng *mmfrRNG, mp *mmfrParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := H * 0.06
	zBack := -D * 0.5
	zFront := D * 0.38
	bayW := W / float64(cfg.bays)

	// Angled armored foundation plinth
	mmfrAddSlantedBox(mp.accent, -W*0.5, W*0.5, 0, zBack, zFront+0.09, plinthH, zFront+0.03, zBack)
	// Angled monolithic crown cap reaching exact Y = H
	crownY0 := H * 0.90
	mmfrAddSlantedBox(mp.accent, -W*0.49, W*0.49, crownY0, zBack, zFront+0.04, H, zFront-0.08, zBack+0.04)

	centerBay := cfg.bays / 2
	for b := 0; b < cfg.bays; b++ {
		bx0 := -W*0.5 + float64(b)*bayW
		bx1 := bx0 + bayW
		bcx := 0.5 * (bx0 + bx1)

		// Dark armored monolith bay body
		mmfrAddBox(mp.chassis, bx0+0.02, plinthH, zBack, bx1-0.02, crownY0, zFront)

		// Glowing cyan optical fiber conduits running vertically along bay seams
		for _, cx := range []float64{bx0 + 0.014, bx1 - 0.014} {
			mmfrAddCylinderOriented(mp.ledA, mmfrVec3{cx, plinthH, zFront + 0.014}, mmfrVec3{cx, crownY0, zFront + 0.014}, 0.010, 0.010, 8, 0, false, true, true)
			// Titanium conduit clamps
			for _, cy := range []float64{H * 0.22, H * 0.50, H * 0.78} {
				mmfrAddBox(mp.metal, cx-0.016, cy-0.018, zFront, cx+0.016, cy+0.018, zFront+0.030)
			}
		}

		if b == centerBay {
			// Central holographic security core chamber
			coreY0 := H * 0.28
			coreY1 := H * 0.80
			coreX0 := bx0 + bayW*0.14
			coreX1 := bx1 - bayW*0.14
			coreR := math.Min((coreX1-coreX0)*0.42, (coreY1-coreY0)*0.24)
			coreCY := 0.5 * (coreY0 + coreY1)
			coreCZ := zFront - 0.02

			// Titanium upper & lower emitter pedestals
			mmfrAddCylinderOriented(mp.metal, mmfrVec3{bcx, coreY0, coreCZ}, mmfrVec3{bcx, coreY0 + 0.06, coreCZ}, coreR*1.05, coreR*0.85, cfg.segments, 0, false, true, true)
			mmfrAddCylinderOriented(mp.metal, mmfrVec3{bcx, coreY1 - 0.06, coreCZ}, mmfrVec3{bcx, coreY1, coreCZ}, coreR*0.85, coreR*1.05, cfg.segments, 0, false, true, true)

			// Glowing vertical holographic neural column & orbiting security rings
			mmfrAddCylinderOriented(mp.ledA, mmfrVec3{bcx, coreY0 + 0.06, coreCZ}, mmfrVec3{bcx, coreY1 - 0.06, coreCZ}, coreR*0.26, coreR*0.26, cfg.segments, 0, false, false, false)
			for i := 0; i < 3; i++ {
				ry := coreY0 + (coreY1-coreY0)*(0.25+0.25*float64(i))
				ringTarget := mp.ledA
				if i == 1 {
					ringTarget = mp.ledB
				}
				mmfrAddTorusOriented(ringTarget, mmfrVec3{bcx, ry, coreCZ}, mmfrVec3{0, 1, 0}, coreR*0.64, coreR*0.075, cfg.segments, 6)
			}

			// Tinted cyan containment glass cylinder enclosing the core
			mmfrAddCylinderOriented(mp.glass, mmfrVec3{bcx, coreY0 + 0.05, coreCZ}, mmfrVec3{bcx, coreY1 - 0.05, coreCZ}, coreR*0.95, coreR*0.95, cfg.segments, 0, false, false, false)

			// Telemetry LED strip below and above core
			mmfrAddIndicatorBank(mp, coreX0, coreX1, plinthH+0.06, coreY0-0.05, zFront+0.012, cfg.lights, 2, rng)
			mmfrAddIndicatorBank(mp, coreX0, coreX1, coreY1+0.03, crownY0-0.03, zFront+0.012, mmfrScaledLights(cfg.lights, 2), 1, rng)
			_ = coreCY
		} else {
			// Beveled composite armor plates & cooling louver stacks
			mmfrAddBox(mp.accent, bx0+bayW*0.08, H*0.60, zFront, bx1-bayW*0.08, crownY0-0.03, zFront+0.032)
			mmfrAddCoolingLouvers(mp.metal, bx0+bayW*0.14, bx1-bayW*0.14, H*0.63, crownY0-0.06, zFront+0.032, 0.022, 6)

			// Side neural-memory optical spool drums (when reels > 0)
			if cfg.reels > 0 {
				winX0 := bx0 + bayW*0.12
				winX1 := bx1 - bayW*0.12
				winY0 := H * 0.30
				winY1 := H * 0.56
				mmfrAddBox(mp.accent, winX0, winY0, zFront-0.01, winX1, winY1, zFront+0.008)
				rCount := 2
				if cfg.reels == 1 {
					rCount = 1
				}
				rStep := (winX1 - winX0) / float64(rCount)
				reelR := math.Min(rStep*0.38, (winY1-winY0)*0.40)
				for r := 0; r < rCount; r++ {
					rx := winX0 + (float64(r)+0.5)*rStep
					mmfrAddSpokedReel(mp, rx, 0.5*(winY0+winY1), zFront+0.008, reelR, 0.026, cfg.segments, rng.Float64()*2.0*math.Pi)
				}
				mmfrAddBox(mp.glass, winX0, winY0, zFront+0.038, winX1, winY1, zFront+0.044)
			} else {
				mmfrAddCoolingLouvers(mp.metal, bx0+bayW*0.14, bx1-bayW*0.14, H*0.30, H*0.56, zFront+0.022, 0.020, 7)
			}

			// Lower cooling louvers + magenta security strip
			mmfrAddCoolingLouvers(mp.metal, bx0+bayW*0.14, bx1-bayW*0.14, plinthH+0.06, H*0.24, zFront+0.018, 0.018, 5)
			mmfrAddBox(mp.ledB, bx0+bayW*0.12, H*0.26, zFront+0.014, bx1-bayW*0.12, H*0.278, zFront+0.028)
		}
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG, color parsing, numeric & IO helpers (all prefixed mmfr)
// ---------------------------------------------------------------------------

type mmfrRNG struct {
	state uint64
}

func mmfrNewRNG(seed int64) *mmfrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmfrRNG{state: s}
}

func (r *mmfrRNG) Next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mmfrRNG) Float64() float64 {
	return float64(r.Next()>>11) / float64(1<<53)
}

func mmfrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmfrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mmfrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mmfrSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mmfrParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	r, err := strconv.ParseUint(s[0:2], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	g, err := strconv.ParseUint(s[2:4], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	b, err := strconv.ParseUint(s[4:6], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		mmfrSRGBToLinear(float64(r) / 255.0),
		mmfrSRGBToLinear(float64(g) / 255.0),
		mmfrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mmfrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mainframe-*.tmp")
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

func mmfrScaledLights(lights, div int) int {
	if lights <= 0 {
		return 0
	}
	v := lights / div
	if v < 4 {
		v = 4
	}
	if v > lights {
		v = lights
	}
	return v
}
