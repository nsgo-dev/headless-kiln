package authorcrowd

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	msvrDefaultPreset   = "datacenter"
	msvrDefaultDoorOpen = 0.0
	msvrDefaultCables   = true
	msvrDefaultSegments = 14
	msvrDefaultSeed     = int64(1)

	msvrMinUnits    = 4
	msvrMaxUnits    = 48
	msvrMinSegments = 6
	msvrMaxSegments = 48
	msvrMaxDoorOpen = 135.0
	msvrNormalEps   = 1e-12
)

// MeshServerrackOptions configures BuildMeshServerrack and WriteMeshServerrackGLB.
type MeshServerrackOptions struct {
	Preset       string
	Width        float64
	Depth        float64
	Height       float64
	Units        int
	DoorOpen     float64
	Cables       bool
	Segments     int
	Seed         int64
	ChassisColor string
	MetalColor   string
	GlassColor   string
	LedAColor    string
	LedBColor    string
}

// DefaultMeshServerrackOptions returns default options for the procedural server rack generator.
// Zero values for Width, Depth, Height, Units, and color strings resolve to each preset's defaults.
func DefaultMeshServerrackOptions() MeshServerrackOptions {
	return MeshServerrackOptions{
		Preset:   msvrDefaultPreset,
		DoorOpen: msvrDefaultDoorOpen,
		Cables:   msvrDefaultCables,
		Segments: msvrDefaultSegments,
		Seed:     msvrDefaultSeed,
	}
}

// MeshServerrackPresets returns the canonical list of supported server rack presets.
func MeshServerrackPresets() []string {
	return []string{"datacenter", "network", "retro", "tactical", "quantum"}
}

// MeshServerrackReport summarizes a BuildMeshServerrack or WriteMeshServerrackGLB run.
type MeshServerrackReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Units     int        `json:"units"`
	DoorOpen  float64    `json:"doorOpen"`
	Cables    bool       `json:"cables"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type msvrPresetSpec struct {
	width        float64
	depth        float64
	height       float64
	units        int
	chassisHex   string
	metalHex     string
	darkHex      string
	cableHex     string
	glassHex     string
	ledAHex      string
	ledBHex      string
	chassisRough float32
	chassisMetal float32
	metalRough   float32
	metalMetal   float32
	darkRough    float32
	darkMetal    float32
	cableRough   float32
	cableMetal   float32
	glassRough   float32
	glassAlpha   float32
	ledAStrength float32
	ledBStrength float32
}

func msvrPresetDefaults(preset string) msvrPresetSpec {
	switch preset {
	case "network":
		return msvrPresetSpec{
			width: 0.58, depth: 0.52, height: 2.00, units: 36,
			chassisHex: "#23272e", metalHex: "#b8c0ca", darkHex: "#15181d",
			cableHex: "#2468c4", glassHex: "#628aa8", ledAHex: "#2ee86c", ledBHex: "#ffaa22",
			chassisRough: 0.48, chassisMetal: 0.65,
			metalRough: 0.28, metalMetal: 0.85,
			darkRough: 0.68, darkMetal: 0.18,
			cableRough: 0.52, cableMetal: 0.05,
			glassRough: 0.10, glassAlpha: 0.30,
			ledAStrength: 2.2, ledBStrength: 2.0,
		}
	case "retro":
		return msvrPresetSpec{
			width: 0.78, depth: 0.72, height: 1.82, units: 24,
			chassisHex: "#2b5b8c", metalHex: "#c8cdd4", darkHex: "#1c1e22",
			cableHex: "#d8cfb8", glassHex: "#9bc0d6", ledAHex: "#ff9a24", ledBHex: "#ee3628",
			chassisRough: 0.38, chassisMetal: 0.25,
			metalRough: 0.24, metalMetal: 0.88,
			darkRough: 0.58, darkMetal: 0.22,
			cableRough: 0.44, cableMetal: 0.12,
			glassRough: 0.08, glassAlpha: 0.28,
			ledAStrength: 2.3, ledBStrength: 2.2,
		}
	case "tactical":
		return msvrPresetSpec{
			width: 0.64, depth: 0.76, height: 1.18, units: 12,
			chassisHex: "#4b563b", metalHex: "#8d9388", darkHex: "#1e201d",
			cableHex: "#2c2f2a", glassHex: "#556a5d", ledAHex: "#38e258", ledBHex: "#ff981c",
			chassisRough: 0.74, chassisMetal: 0.14,
			metalRough: 0.38, metalMetal: 0.78,
			darkRough: 0.82, darkMetal: 0.08,
			cableRough: 0.70, cableMetal: 0.06,
			glassRough: 0.16, glassAlpha: 0.34,
			ledAStrength: 2.2, ledBStrength: 2.1,
		}
	case "quantum":
		return msvrPresetSpec{
			width: 0.74, depth: 0.84, height: 2.20, units: 32,
			chassisHex: "#e6ebf0", metalHex: "#96a0ae", darkHex: "#151922",
			cableHex: "#232a36", glassHex: "#3a6e92", ledAHex: "#1ae8ff", ledBHex: "#3c7aff",
			chassisRough: 0.24, chassisMetal: 0.18,
			metalRough: 0.22, metalMetal: 0.90,
			darkRough: 0.36, darkMetal: 0.42,
			cableRough: 0.40, cableMetal: 0.30,
			glassRough: 0.06, glassAlpha: 0.28,
			ledAStrength: 2.8, ledBStrength: 2.4,
		}
	default: // datacenter
		return msvrPresetSpec{
			width: 0.60, depth: 1.00, height: 2.05, units: 42,
			chassisHex: "#1d2026", metalHex: "#adb6c2", darkHex: "#121418",
			cableHex: "#28303c", glassHex: "#5884a6", ledAHex: "#26e864", ledBHex: "#2c9cff",
			chassisRough: 0.52, chassisMetal: 0.48,
			metalRough: 0.28, metalMetal: 0.86,
			darkRough: 0.72, darkMetal: 0.20,
			cableRough: 0.56, cableMetal: 0.08,
			glassRough: 0.08, glassAlpha: 0.30,
			ledAStrength: 2.3, ledBStrength: 2.1,
		}
	}
}

type msvrNormalizedOpts struct {
	preset     string
	width      float64
	depth      float64
	height     float64
	units      int
	doorOpen   float64
	cables     bool
	segments   int
	seed       int64
	spec       msvrPresetSpec
	chassisLin [3]float32
	metalLin   [3]float32
	darkLin    [3]float32
	cableLin   [3]float32
	glassLin   [3]float32
	ledALin    [3]float32
	ledBLin    [3]float32
}

func msvrNormalizeOptions(opts MeshServerrackOptions) (msvrNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msvrDefaultPreset
	}
	switch preset {
	case "datacenter", "network", "retro", "tactical", "quantum":
	default:
		return msvrNormalizedOpts{}, fmt.Errorf("gen mesh serverrack: unsupported preset %q (want datacenter, network, retro, tactical, or quantum)", opts.Preset)
	}

	spec := msvrPresetDefaults(preset)

	width := opts.Width
	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return msvrNormalizedOpts{}, fmt.Errorf("gen mesh serverrack: width must be finite and >= 0, got %v", opts.Width)
	}
	if width == 0 {
		width = spec.width
	}

	depth := opts.Depth
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return msvrNormalizedOpts{}, fmt.Errorf("gen mesh serverrack: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if depth == 0 {
		depth = spec.depth
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return msvrNormalizedOpts{}, fmt.Errorf("gen mesh serverrack: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = spec.height
	}

	units := opts.Units
	if units == 0 {
		units = spec.units
	}
	if units < msvrMinUnits || units > msvrMaxUnits {
		return msvrNormalizedOpts{}, fmt.Errorf("gen mesh serverrack: units must be in [%d, %d], got %d", msvrMinUnits, msvrMaxUnits, opts.Units)
	}

	doorOpen := opts.DoorOpen
	if math.IsNaN(doorOpen) || math.IsInf(doorOpen, 0) || doorOpen < 0 || doorOpen > msvrMaxDoorOpen {
		return msvrNormalizedOpts{}, fmt.Errorf("gen mesh serverrack: door-open must be in [0, %.0f], got %v", msvrMaxDoorOpen, opts.DoorOpen)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = msvrDefaultSegments
	}
	if segments < msvrMinSegments || segments > msvrMaxSegments {
		return msvrNormalizedOpts{}, fmt.Errorf("gen mesh serverrack: segments must be in [%d, %d], got %d", msvrMinSegments, msvrMaxSegments, opts.Segments)
	}

	chassisLin, err := msvrParseHexColor("chassis-color", opts.ChassisColor, spec.chassisHex)
	if err != nil {
		return msvrNormalizedOpts{}, err
	}
	metalLin, err := msvrParseHexColor("metal-color", opts.MetalColor, spec.metalHex)
	if err != nil {
		return msvrNormalizedOpts{}, err
	}
	darkLin, err := msvrParseHexColor("dark-color", "", spec.darkHex)
	if err != nil {
		return msvrNormalizedOpts{}, err
	}
	cableLin, err := msvrParseHexColor("cable-color", "", spec.cableHex)
	if err != nil {
		return msvrNormalizedOpts{}, err
	}
	glassLin, err := msvrParseHexColor("glass-color", opts.GlassColor, spec.glassHex)
	if err != nil {
		return msvrNormalizedOpts{}, err
	}
	ledALin, err := msvrParseHexColor("led-a-color", opts.LedAColor, spec.ledAHex)
	if err != nil {
		return msvrNormalizedOpts{}, err
	}
	ledBLin, err := msvrParseHexColor("led-b-color", opts.LedBColor, spec.ledBHex)
	if err != nil {
		return msvrNormalizedOpts{}, err
	}

	return msvrNormalizedOpts{
		preset:     preset,
		width:      width,
		depth:      depth,
		height:     height,
		units:      units,
		doorOpen:   doorOpen,
		cables:     opts.Cables,
		segments:   segments,
		seed:       opts.Seed,
		spec:       spec,
		chassisLin: chassisLin,
		metalLin:   metalLin,
		darkLin:    darkLin,
		cableLin:   cableLin,
		glassLin:   glassLin,
		ledALin:    ledALin,
		ledBLin:    ledBLin,
	}, nil
}

// BuildMeshServerrack constructs a deterministic procedural server rack prop model.
func BuildMeshServerrack(opts MeshServerrackOptions) (*scenemodel.Built, MeshServerrackReport, error) {
	cfg, err := msvrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshServerrackReport{}, err
	}

	bs := &msvrBuilderSet{}
	rng := msvrNewRNG(cfg.seed)

	switch cfg.preset {
	case "datacenter":
		msvrBuildDatacenter(cfg, rng, bs)
	case "network":
		msvrBuildNetwork(cfg, rng, bs)
	case "retro":
		msvrBuildRetro(cfg, rng, bs)
	case "tactical":
		msvrBuildTactical(cfg, rng, bs)
	case "quantum":
		msvrBuildQuantum(cfg, rng, bs)
	}

	type msvrSlotDef struct {
		name string
		mesh *msvrSubmesh
		mat  scenemodel.Material
	}

	spec := cfg.spec
	slots := []msvrSlotDef{
		{
			name: "serverrack_chassis",
			mesh: &bs.chassis,
			mat: scenemodel.Material{
				Name:      "serverrack_chassis",
				BaseColor: math3d.Vec4{X: cfg.chassisLin[0], Y: cfg.chassisLin[1], Z: cfg.chassisLin[2], W: 1.0},
				Roughness: spec.chassisRough,
				Metallic:  spec.chassisMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "serverrack_metal",
			mesh: &bs.metal,
			mat: scenemodel.Material{
				Name:      "serverrack_metal",
				BaseColor: math3d.Vec4{X: cfg.metalLin[0], Y: cfg.metalLin[1], Z: cfg.metalLin[2], W: 1.0},
				Roughness: spec.metalRough,
				Metallic:  spec.metalMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "serverrack_dark",
			mesh: &bs.dark,
			mat: scenemodel.Material{
				Name:      "serverrack_dark",
				BaseColor: math3d.Vec4{X: cfg.darkLin[0], Y: cfg.darkLin[1], Z: cfg.darkLin[2], W: 1.0},
				Roughness: spec.darkRough,
				Metallic:  spec.darkMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "serverrack_cable",
			mesh: &bs.cable,
			mat: scenemodel.Material{
				Name:      "serverrack_cable",
				BaseColor: math3d.Vec4{X: cfg.cableLin[0], Y: cfg.cableLin[1], Z: cfg.cableLin[2], W: 1.0},
				Roughness: spec.cableRough,
				Metallic:  spec.cableMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "serverrack_glass",
			mesh: &bs.glass,
			mat: scenemodel.Material{
				Name:        "serverrack_glass",
				BaseColor:   math3d.Vec4{X: cfg.glassLin[0], Y: cfg.glassLin[1], Z: cfg.glassLin[2], W: spec.glassAlpha},
				Roughness:   spec.glassRough,
				Metallic:    0.05,
				IOR:         1.5,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			name: "serverrack_led_a",
			mesh: &bs.ledA,
			mat: scenemodel.Material{
				Name:      "serverrack_led_a",
				BaseColor: math3d.Vec4{X: cfg.ledALin[0], Y: cfg.ledALin[1], Z: cfg.ledALin[2], W: 1.0},
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: cfg.ledALin[0] * spec.ledAStrength,
					Y: cfg.ledALin[1] * spec.ledAStrength,
					Z: cfg.ledALin[2] * spec.ledAStrength,
				},
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "serverrack_led_b",
			mesh: &bs.ledB,
			mat: scenemodel.Material{
				Name:      "serverrack_led_b",
				BaseColor: math3d.Vec4{X: cfg.ledBLin[0], Y: cfg.ledBLin[1], Z: cfg.ledBLin[2], W: 1.0},
				Roughness: 0.16,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: cfg.ledBLin[0] * spec.ledBStrength,
					Y: cfg.ledBLin[1] * spec.ledBStrength,
					Z: cfg.ledBLin[2] * spec.ledBStrength,
				},
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make(map[uint32]string, len(slots))
	usedMats := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		m := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.mesh.positions,
			Normals:   sl.mesh.normals,
			UVs:       sl.mesh.uvs,
			Indices:   sl.mesh.indices,
		})
		for _, v := range m.Positions {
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
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		nextID++
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	nodeName := "serverrack_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshServerrackReport{}, fmt.Errorf("gen mesh serverrack: build scene graph: %w", err)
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
	scenelod.NameMaterials(built, matNames)

	rep := MeshServerrackReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Units:     cfg.units,
		DoorOpen:  cfg.doorOpen,
		Cables:    cfg.cables,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: usedMats,
		BoundsMin: msvrCleanVec3(bMin),
		BoundsMax: msvrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshServerrackGLB generates a procedural server rack prop and writes it atomically to outPath.
func WriteMeshServerrackGLB(outPath string, opts MeshServerrackOptions) (MeshServerrackReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshServerrackReport{}, errors.New("gen mesh serverrack: output path is required")
	}

	built, rep, err := BuildMeshServerrack(opts)
	if err != nil {
		return MeshServerrackReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshServerrackReport{}, fmt.Errorf("gen mesh serverrack: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshServerrackReport{}, fmt.Errorf("gen mesh serverrack: mkdir: %w", err)
	}
	if err := msvrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshServerrackReport{}, fmt.Errorf("gen mesh serverrack: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Geometry builder & math helpers
// -----------------------------------------------------------------------------

type msvrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msvrBuilderSet struct {
	chassis msvrSubmesh
	metal   msvrSubmesh
	dark    msvrSubmesh
	cable   msvrSubmesh
	glass   msvrSubmesh
	ledA    msvrSubmesh
	ledB    msvrSubmesh
}

type msvrVec3 struct {
	x, y, z float64
}

func msvrAdd(a, b msvrVec3) msvrVec3 { return msvrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func msvrSub(a, b msvrVec3) msvrVec3 { return msvrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func msvrScale(a msvrVec3, s float64) msvrVec3 { return msvrVec3{a.x * s, a.y * s, a.z * s} }

func msvrDot(a, b msvrVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func msvrCross(a, b msvrVec3) msvrVec3 {
	return msvrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func msvrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < msvrNormalEps {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msvrUnit(a msvrVec3) msvrVec3 {
	nx, ny, nz := msvrNormalize3(a.x, a.y, a.z)
	return msvrVec3{nx, ny, nz}
}

func msvrOrthoBasis(axis msvrVec3) (msvrVec3, msvrVec3, msvrVec3) {
	w := msvrUnit(axis)
	ref := msvrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = msvrVec3{1, 0, 0}
	}
	u := msvrUnit(msvrCross(ref, w))
	v := msvrUnit(msvrCross(w, u))
	return u, v, w
}

func (m *msvrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msvrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msvrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msvrSubmesh) AddQuad(a, b, c, d msvrVec3, n msvrVec3, uLen, vLen float64) {
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, uLen, 0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uLen, vLen)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, vLen)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// msvrAddBox appends an axis-aligned box with outward unit normals and metric UVs.
func msvrAddBox(m *msvrSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	// +Z front
	m.AddQuad(
		msvrVec3{x0, y0, z1}, msvrVec3{x1, y0, z1}, msvrVec3{x1, y1, z1}, msvrVec3{x0, y1, z1},
		msvrVec3{0, 0, 1}, dx, dy,
	)
	// -Z back
	m.AddQuad(
		msvrVec3{x1, y0, z0}, msvrVec3{x0, y0, z0}, msvrVec3{x0, y1, z0}, msvrVec3{x1, y1, z0},
		msvrVec3{0, 0, -1}, dx, dy,
	)
	// +X right
	m.AddQuad(
		msvrVec3{x1, y0, z1}, msvrVec3{x1, y0, z0}, msvrVec3{x1, y1, z0}, msvrVec3{x1, y1, z1},
		msvrVec3{1, 0, 0}, dz, dy,
	)
	// -X left
	m.AddQuad(
		msvrVec3{x0, y0, z0}, msvrVec3{x0, y0, z1}, msvrVec3{x0, y1, z1}, msvrVec3{x0, y1, z0},
		msvrVec3{-1, 0, 0}, dz, dy,
	)
	// +Y top
	m.AddQuad(
		msvrVec3{x0, y1, z1}, msvrVec3{x1, y1, z1}, msvrVec3{x1, y1, z0}, msvrVec3{x0, y1, z0},
		msvrVec3{0, 1, 0}, dx, dz,
	)
	// -Y bottom
	m.AddQuad(
		msvrVec3{x0, y0, z0}, msvrVec3{x1, y0, z0}, msvrVec3{x1, y0, z1}, msvrVec3{x0, y0, z1},
		msvrVec3{0, -1, 0}, dx, dz,
	)
}

// msvrAddOrientedBox appends a box centered at center with orthonormal axes ux, uy, uz and half-extents hx, hy, hz.
func msvrAddOrientedBox(m *msvrSubmesh, center, ux, uy, uz msvrVec3, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	ex := msvrScale(ux, hx)
	ey := msvrScale(uy, hy)
	ez := msvrScale(uz, hz)

	pt := func(sx, sy, sz float64) msvrVec3 {
		return msvrAdd(center, msvrAdd(msvrAdd(msvrScale(ex, sx), msvrScale(ey, sy)), msvrScale(ez, sz)))
	}
	dx, dy, dz := 2*hx, 2*hy, 2*hz

	// +uz
	m.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz, dx, dy)
	// -uz
	m.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), msvrScale(uz, -1), dx, dy)
	// +ux
	m.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux, dz, dy)
	// -ux
	m.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), msvrScale(ux, -1), dz, dy)
	// +uy
	m.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy, dx, dz)
	// -uy
	m.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), msvrScale(uy, -1), dx, dz)
}

// msvrAddDoorBox appends a box defined in door-local coordinates (lx0..lx1 along door width from hinge,
// ly0..ly1 in world Y, lz0..lz1 along door thickness) rotated around vertical hinge (hx, hz) by angleRad.
func msvrAddDoorBox(m *msvrSubmesh, hx, hz, angleRad, lx0, ly0, lz0, lx1, ly1, lz1 float64) {
	if lx1 <= lx0 || ly1 <= ly0 || lz1 <= lz0 {
		return
	}
	// Door swings outward from +Z toward -X when angleRad > 0:
	// At angle=0: door +X is world +X, door +Z is world +Z.
	// Rotating around Y by -angleRad swings (+lx, 0) to (lx*cos, +lx*sin) in +Z!
	// Wait: hinge is on the LEFT (-X edge). When swinging open outward (+Z),
	// the right edge (+lx) moves from (hx+lx, hz) toward (hx+lx*cos, hz+lx*sin).
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	ux := msvrVec3{c, 0, s}
	uy := msvrVec3{0, 1, 0}
	uz := msvrVec3{-s, 0, c}

	cx := 0.5 * (lx0 + lx1)
	cy := 0.5 * (ly0 + ly1)
	cz := 0.5 * (lz0 + lz1)
	worldC := msvrVec3{
		x: hx + ux.x*cx + uz.x*cz,
		y: cy,
		z: hz + ux.z*cx + uz.z*cz,
	}
	msvrAddOrientedBox(m, worldC, ux, uy, uz, 0.5*(lx1-lx0), 0.5*(ly1-ly0), 0.5*(lz1-lz0))
}

// msvrAddCylinder appends an oriented cylinder/frustum from p0 to p1 with outward normals and UVs.
func msvrAddCylinder(m *msvrSubmesh, p0, p1 msvrVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := msvrSub(p1, p0)
	length := math.Sqrt(msvrDot(axis, axis))
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := msvrOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base msvrVec3, rad, angle float64) msvrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return msvrAdd(base, msvrAdd(msvrScale(uAxis, rad*c), msvrScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) msvrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := msvrAdd(msvrScale(uAxis, c), msvrScale(vAxis, s))
		return msvrUnit(msvrAdd(msvrScale(radDir, nr), msvrScale(wAxis, nw)))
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
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, length)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, length)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	if capStart && r0 > 1e-6 {
		nStart := msvrScale(wAxis, -1)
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

// msvrAddTube sweeps a circular tube of radius along polyline pts using parallel-transport frames.
func msvrAddTube(m *msvrSubmesh, pts []msvrVec3, radius float64, sides int, capEnds bool) {
	if len(pts) < 2 || radius <= 0 || sides < 4 {
		return
	}
	nPts := len(pts)
	tangents := make([]msvrVec3, nPts)
	for i := 0; i < nPts; i++ {
		var d msvrVec3
		if i == 0 {
			d = msvrSub(pts[1], pts[0])
		} else if i == nPts-1 {
			d = msvrSub(pts[nPts-1], pts[nPts-2])
		} else {
			d = msvrSub(pts[i+1], pts[i-1])
		}
		tangents[i] = msvrUnit(d)
	}

	us := make([]msvrVec3, nPts)
	vs := make([]msvrVec3, nPts)
	u0, v0, _ := msvrOrthoBasis(tangents[0])
	us[0], vs[0] = u0, v0
	for i := 1; i < nPts; i++ {
		t := tangents[i]
		// Project previous u onto plane perpendicular to t.
		proj := msvrSub(us[i-1], msvrScale(t, msvrDot(us[i-1], t)))
		if math.Sqrt(msvrDot(proj, proj)) < 1e-6 {
			us[i], vs[i], _ = msvrOrthoBasis(t)
		} else {
			us[i] = msvrUnit(proj)
			vs[i] = msvrUnit(msvrCross(t, us[i]))
		}
	}

	arcLen := make([]float64, nPts)
	for i := 1; i < nPts; i++ {
		d := msvrSub(pts[i], pts[i-1])
		arcLen[i] = arcLen[i-1] + math.Sqrt(msvrDot(d, d))
	}

	for i := 0; i < nPts-1; i++ {
		for s := 0; s < sides; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(sides)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			uCoord0 := float64(s) / float64(sides)
			uCoord1 := float64(s+1) / float64(sides)

			n00 := msvrUnit(msvrAdd(msvrScale(us[i], c0), msvrScale(vs[i], s0)))
			n01 := msvrUnit(msvrAdd(msvrScale(us[i], c1), msvrScale(vs[i], s1)))
			n10 := msvrUnit(msvrAdd(msvrScale(us[i+1], c0), msvrScale(vs[i+1], s0)))
			n11 := msvrUnit(msvrAdd(msvrScale(us[i+1], c1), msvrScale(vs[i+1], s1)))

			p00 := msvrAdd(pts[i], msvrScale(n00, radius))
			p01 := msvrAdd(pts[i], msvrScale(n01, radius))
			p11 := msvrAdd(pts[i+1], msvrScale(n11, radius))
			p10 := msvrAdd(pts[i+1], msvrScale(n10, radius))

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, uCoord0, arcLen[i])
			vb := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, uCoord1, arcLen[i])
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, uCoord1, arcLen[i+1])
			vd := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, uCoord0, arcLen[i+1])
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capEnds {
		// Start cap
		nStart := msvrScale(tangents[0], -1)
		cStart := m.AddVertex(pts[0].x, pts[0].y, pts[0].z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring0 := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			c, sn := math.Cos(a), math.Sin(a)
			p := msvrAdd(pts[0], msvrScale(msvrAdd(msvrScale(us[0], c), msvrScale(vs[0], sn)), radius))
			ring0[s] = m.AddVertex(p.x, p.y, p.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(cStart, ring0[s+1], ring0[s])
		}
		// End cap
		last := nPts - 1
		nEnd := tangents[last]
		cEnd := m.AddVertex(pts[last].x, pts[last].y, pts[last].z, nEnd.x, nEnd.y, nEnd.z, 0.5, 0.5)
		ring1 := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			c, sn := math.Cos(a), math.Sin(a)
			p := msvrAdd(pts[last], msvrScale(msvrAdd(msvrScale(us[last], c), msvrScale(vs[last], sn)), radius))
			ring1[s] = m.AddVertex(p.x, p.y, p.z, nEnd.x, nEnd.y, nEnd.z, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(cEnd, ring1[s], ring1[s+1])
		}
	}
}

// msvrAddCableArc adds a smooth catenary-like cable between p0 and p1 bowing outward by bulgeZ and sagging by sagY.
func msvrAddCableArc(m *msvrSubmesh, p0, p1 msvrVec3, bulgeZ, sagY, radius float64, steps, sides int) {
	if steps < 4 {
		steps = 4
	}
	pts := make([]msvrVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		arch := 4.0 * t * (1.0 - t)
		pts[i] = msvrVec3{
			x: p0.x + (p1.x-p0.x)*t,
			y: p0.y + (p1.y-p0.y)*t - sagY*arch,
			z: p0.z + (p1.z-p0.z)*t + bulgeZ*arch,
		}
		if pts[i].y < radius*1.2 {
			pts[i].y = radius * 1.2
		}
	}
	msvrAddTube(m, pts, radius, sides, true)
}

// -----------------------------------------------------------------------------
// Preset 1: Datacenter 42U Glass-Door Blade Server Cabinet
// -----------------------------------------------------------------------------

func msvrBuildDatacenter(cfg msvrNormalizedOpts, rng *msvrRNG, bs *msvrBuilderSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5
	segs := cfg.segments

	footH := math.Min(0.045, H*0.03)
	plinthH := math.Min(0.055, H*0.04)
	trayH := math.Min(0.055, H*0.035)
	roofT := math.Min(0.045, H*0.03)

	cabBot := footH
	cabTop := H - trayH
	bayBot := cabBot + plinthH
	bayTop := cabTop - roofT

	// 1. Leveling feet grounded at Y = 0.
	footInsetX := math.Min(0.065, W*0.14)
	footInsetZ := math.Min(0.085, D*0.12)
	footR := math.Min(0.022, W*0.04)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (hw - footInsetX)
			fz := sz * (hd - footInsetZ)
			msvrAddCylinder(&bs.dark, msvrVec3{fx, 0, fz}, msvrVec3{fx, footH * 0.42, fz}, footR*1.15, footR*1.05, segs, true, true)
			msvrAddCylinder(&bs.metal, msvrVec3{fx, footH * 0.40, fz}, msvrVec3{fx, footH, fz}, footR*0.48, footR*0.48, segs, false, true)
		}
	}

	// 2. Base plinth, roof cap, structural corner posts, side & rear panels.
	msvrAddBox(&bs.chassis, -hw, cabBot, -hd, hw, bayBot, hd-0.02)
	msvrAddBox(&bs.chassis, -hw, bayTop, -hd, hw, cabTop, hd-0.02)

	postW := math.Min(0.038, W*0.075)
	postD := math.Min(0.042, D*0.06)
	for _, sx := range []float64{-1, 1} {
		x0 := sx*hw - postW
		x1 := sx * hw
		if sx < 0 {
			x0, x1 = -hw, -hw+postW
		}
		// Front and rear corner posts
		msvrAddBox(&bs.chassis, x0, bayBot, hd-0.02-postD, x1, bayTop, hd-0.02)
		msvrAddBox(&bs.chassis, x0, bayBot, -hd, x1, bayTop, -hd+postD)
	}

	// Side panels with recessed dark ventilation bands.
	wallT := math.Min(0.016, W*0.03)
	msvrAddBox(&bs.chassis, -hw, bayBot, -hd+postD, -hw+wallT, bayTop, hd-0.02-postD)
	msvrAddBox(&bs.chassis, hw-wallT, bayBot, -hd+postD, hw, bayTop, hd-0.02-postD)
	// Rear perforated steel panel.
	msvrAddBox(&bs.chassis, -hw+postW, bayBot, -hd, hw-postW, bayTop, -hd+wallT)
	msvrAddBox(&bs.dark, -hw+postW+0.02, bayBot+0.08, -hd-0.003, hw-postW-0.02, bayTop-0.08, -hd+0.002)

	// Internal 19-inch brushed aluminum mounting rails.
	railInX := hw - postW - 0.018
	railFrontZ := hd - 0.085
	for _, sx := range []float64{-1, 1} {
		rx0, rx1 := sx*railInX-0.010, sx*railInX+0.010
		msvrAddBox(&bs.metal, rx0, bayBot, railFrontZ-0.014, rx1, bayTop, railFrontZ+0.008)
	}

	// 3. Stacked 1U / 2U / 4U blade server chassis, hot-swap drive bays, and blinking status LEDs.
	bayH := bayTop - bayBot
	unitH := bayH / float64(cfg.units)
	srvX0 := -railInX + 0.010
	srvX1 := railInX - 0.010
	srvW := srvX1 - srvX0
	srvBackZ := -hd + wallT + 0.04
	srvFrontZ := railFrontZ

	u := 0
	for u < cfg.units {
		rem := cfg.units - u
		roll := rng.Float64()
		span := 1
		if roll < 0.22 && rem >= 4 {
			span = 4
		} else if roll < 0.62 && rem >= 2 {
			span = 2
		}

		// Occasional blanking plate / airflow gap.
		if span == 1 && rng.Float64() < 0.10 {
			y0 := bayBot + float64(u)*unitH + 0.001
			y1 := bayBot + float64(u+1)*unitH - 0.001
			msvrAddBox(&bs.dark, srvX0, y0, srvFrontZ-0.015, srvX1, y1, srvFrontZ)
			u++
			continue
		}

		y0 := bayBot + float64(u)*unitH + 0.0015
		y1 := bayBot + float64(u+span)*unitH - 0.0015
		if y1 <= y0 {
			u += span
			continue
		}
		sh := y1 - y0

		// Main server chassis body & brushed aluminum front bezel.
		msvrAddBox(&bs.dark, srvX0+0.004, y0+0.002, srvBackZ, srvX1-0.004, y1-0.002, srvFrontZ-0.008)
		msvrAddBox(&bs.metal, srvX0, y0, srvFrontZ-0.010, srvX1, y1, srvFrontZ+0.004)
		// Rack ears on left and right.
		earW := 0.014
		msvrAddBox(&bs.metal, srvX0-earW, y0+0.002, srvFrontZ-0.004, srvX0, y1-0.002, srvFrontZ+0.006)
		msvrAddBox(&bs.metal, srvX1, y0+0.002, srvFrontZ-0.004, srvX1+earW, y1-0.002, srvFrontZ+0.006)

		// Hot-swap drive bays or vertical blade slots.
		bayPadX := srvW * 0.06
		ledZoneW := srvW * 0.14
		driveX0 := srvX0 + bayPadX
		driveX1 := srvX1 - bayPadX - ledZoneW
		if span >= 4 {
			// High-density vertical blade server slots.
			blades := 8
			bw := (driveX1 - driveX0) / float64(blades)
			for b := 0; b < blades; b++ {
				bx0 := driveX0 + float64(b)*bw + 0.003
				bx1 := driveX0 + float64(b+1)*bw - 0.003
				msvrAddBox(&bs.dark, bx0, y0+0.006, srvFrontZ+0.002, bx1, y1-0.006, srvFrontZ+0.010)
				msvrAddBox(&bs.metal, bx0+0.003, y0+sh*0.18, srvFrontZ+0.009, bx1-0.003, y0+sh*0.26, srvFrontZ+0.016)
				// Per-blade status LED.
				ledSlot := &bs.ledA
				if rng.Float64() < 0.35 {
					ledSlot = &bs.ledB
				}
				msvrAddBox(ledSlot, bx0+0.004, y1-0.018, srvFrontZ+0.010, bx0+0.011, y1-0.011, srvFrontZ+0.014)
			}
		} else {
			// Horizontal hot-swap drive caddies.
			cols := 4
			if span == 1 {
				cols = 6
			}
			cw := (driveX1 - driveX0) / float64(cols)
			for c := 0; c < cols; c++ {
				cx0 := driveX0 + float64(c)*cw + 0.003
				cx1 := driveX0 + float64(c+1)*cw - 0.003
				msvrAddBox(&bs.dark, cx0, y0+sh*0.14, srvFrontZ+0.003, cx1, y1-sh*0.14, srvFrontZ+0.009)
				// Drive release handle latch.
				msvrAddBox(&bs.metal, cx0+0.004, y0+sh*0.36, srvFrontZ+0.009, cx0+0.012, y1-sh*0.36, srvFrontZ+0.014)
			}
		}

		// Right-side status LED cluster (green power + blue/amber activity).
		ledX := srvX1 - bayPadX - ledZoneW + 0.008
		ledSize := math.Min(0.008, sh*0.22)
		if ledSize < 0.003 {
			ledSize = 0.003
		}
		ledY := 0.5 * (y0 + y1)
		msvrAddBox(&bs.ledA, ledX, ledY-ledSize*0.5, srvFrontZ+0.004, ledX+ledSize, ledY+ledSize*0.5, srvFrontZ+0.009)
		if rng.Float64() < 0.72 {
			msvrAddBox(&bs.ledB, ledX+ledSize*1.8, ledY-ledSize*0.5, srvFrontZ+0.004, ledX+ledSize*2.8, ledY+ledSize*0.5, srvFrontZ+0.009)
		}
		if rng.Float64() < 0.45 {
			msvrAddBox(&bs.ledA, ledX+ledSize*3.6, ledY-ledSize*0.5, srvFrontZ+0.004, ledX+ledSize*4.6, ledY+ledSize*0.5, srvFrontZ+0.009)
		}

		u += span
	}

	// 4. Hinged front glass-and-steel door (hinged on left -X edge).
	doorAngle := cfg.doorOpen * math.Pi / 180.0
	hingeX := -hw + 0.010
	hingeZ := hd - 0.010
	doorW := W - 0.020
	stileW := math.Min(0.055, doorW*0.11)
	railH := math.Min(0.060, H*0.035)
	doorT := 0.020

	// Perimeter frame.
	msvrAddDoorBox(&bs.chassis, hingeX, hingeZ, doorAngle, 0, cabBot+0.01, -doorT*0.5, stileW, cabTop-0.01, doorT*0.5)
	msvrAddDoorBox(&bs.chassis, hingeX, hingeZ, doorAngle, doorW-stileW, cabBot+0.01, -doorT*0.5, doorW, cabTop-0.01, doorT*0.5)
	msvrAddDoorBox(&bs.chassis, hingeX, hingeZ, doorAngle, stileW, cabBot+0.01, -doorT*0.5, doorW-stileW, cabBot+0.01+railH, doorT*0.5)
	msvrAddDoorBox(&bs.chassis, hingeX, hingeZ, doorAngle, stileW, cabTop-0.01-railH, -doorT*0.5, doorW-stileW, cabTop-0.01, doorT*0.5)
	// Tinted glass door pane.
	msvrAddDoorBox(&bs.glass, hingeX, hingeZ, doorAngle, stileW-0.004, cabBot+0.01+railH-0.004, -0.003, doorW-stileW+0.004, cabTop-0.01-railH+0.004, 0.003)
	// Brushed aluminum vertical door handle & lock escutcheon on right stile.
	handleY0 := cabBot + (cabTop-cabBot)*0.42
	handleY1 := cabBot + (cabTop-cabBot)*0.56
	msvrAddDoorBox(&bs.metal, hingeX, hingeZ, doorAngle, doorW-stileW*0.72, handleY0, doorT*0.5, doorW-stileW*0.28, handleY1, doorT*0.5+0.024)
	// Top & bottom hinge pins.
	for _, hy := range []float64{cabBot + 0.12, cabTop - 0.12} {
		msvrAddCylinder(&bs.metal, msvrVec3{hingeX, hy - 0.025, hingeZ}, msvrVec3{hingeX, hy + 0.025, hingeZ}, 0.008, 0.008, 8, true, true)
	}

	// 5. Top cable-tray conduit & ladder rack reaching exact Y = H.
	trayX0 := -hw * 0.72
	trayX1 := hw * 0.72
	trayZ0 := -hd * 0.65
	trayZ1 := hd * 0.35
	railT := 0.012
	msvrAddBox(&bs.metal, trayX0, cabTop, trayZ0, trayX0+railT, H, trayZ1)
	msvrAddBox(&bs.metal, trayX1-railT, cabTop, trayZ0, trayX1, H, trayZ1)
	rungs := 5
	for i := 0; i < rungs; i++ {
		t := float64(i) / float64(rungs-1)
		rz := trayZ0 + t*(trayZ1-trayZ0)
		msvrAddBox(&bs.metal, trayX0+railT, cabTop+trayH*0.25, rz-0.008, trayX1-railT, cabTop+trayH*0.55, rz+0.008)
	}
	if cfg.cables {
		// Overhead power & fiber bundles curving into top roof grommet.
		bundleCount := 3
		for b := 0; b < bundleCount; b++ {
			bx := trayX0 + 0.06 + float64(b)*((trayX1-trayX0-0.12)/float64(bundleCount-1))
			pts := []msvrVec3{
				{bx, H - 0.015, trayZ0 + 0.02},
				{bx, H - 0.015, 0.0},
				{bx, cabTop + 0.018, trayZ1 - 0.08},
				{bx, cabTop - 0.01, trayZ1 - 0.05},
			}
			msvrAddTube(&bs.cable, pts, 0.011, max(6, segs/2), true)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Open Two-Post Network Switch & Patch-Panel Telecom Rack
// -----------------------------------------------------------------------------

func msvrBuildNetwork(cfg msvrNormalizedOpts, rng *msvrRNG, bs *msvrBuilderSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5
	segs := cfg.segments

	baseH := math.Min(0.045, H*0.03)
	topBarH := math.Min(0.045, H*0.03)
	postW := math.Min(0.045, W*0.085)
	postD := math.Min(0.075, D*0.16)

	// 1. Heavy H-frame bolted floor feet grounded at Y = 0.
	msvrAddBox(&bs.chassis, -hw, 0, -hd, -hw+postW*1.6, baseH, hd)
	msvrAddBox(&bs.chassis, hw-postW*1.6, 0, -hd, hw, baseH, hd)
	msvrAddBox(&bs.chassis, -hw+postW*1.6, 0, -postD*0.6, hw-postW*1.6, baseH*0.8, postD*0.6)
	// Floor anchor bolts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (hw - postW*0.8)
			bz := sz * (hd - 0.05)
			msvrAddCylinder(&bs.metal, msvrVec3{bx, baseH, bz}, msvrVec3{bx, baseH + 0.014, bz}, 0.011, 0.011, 6, false, true)
		}
	}

	// 2. Twin vertical steel C-channel telecom posts + top cross-tie bar reaching exact Y = H.
	postBot := baseH
	postTop := H - topBarH
	msvrAddBox(&bs.chassis, -hw, postBot, -postD*0.5, -hw+postW, postTop, postD*0.5)
	msvrAddBox(&bs.chassis, hw-postW, postBot, -postD*0.5, hw, postTop, postD*0.5)
	msvrAddBox(&bs.chassis, -hw, postTop, -postD*0.55, hw, H, postD*0.55)

	// Side vertical cable-management D-rings.
	ringCount := 6
	for i := 0; i < ringCount; i++ {
		ry := postBot + (postTop-postBot)*(float64(i)+0.5)/float64(ringCount)
		for _, sx := range []float64{-1, 1} {
			rx := sx * (hw + 0.022)
			msvrAddBox(&bs.dark, sx*hw, ry-0.010, postD*0.25, rx+sx*0.018, ry+0.010, postD*0.42)
			msvrAddBox(&bs.dark, rx+sx*0.010, ry-0.010, postD*0.25, rx+sx*0.018, ry+0.010, postD*0.5+0.045)
			msvrAddBox(&bs.dark, sx*hw, ry-0.010, postD*0.5+0.036, rx+sx*0.018, ry+0.010, postD*0.5+0.045)
		}
	}

	// 3. Packed switches, patch panels, and cable-management brush bars.
	eqX0 := -hw + postW
	eqX1 := hw - postW
	eqW := eqX1 - eqX0
	eqFrontZ := postD*0.5 + 0.012
	eqBackZ := -math.Min(hd*0.85, 0.34)

	bayBot := postBot + 0.08
	bayTop := postTop - 0.06
	unitH := (bayTop - bayBot) / float64(cfg.units)

	type portAnchor struct {
		pos msvrVec3
	}
	var patchPorts []portAnchor
	var switchPorts []portAnchor

	u := 0
	for u < cfg.units {
		rem := cfg.units - u
		// Alternate between 1U/2U patch panels and 1U/2U Ethernet switches.
		isPatch := (u/2)%2 == 0
		span := 1
		if !isPatch && rem >= 2 && rng.Float64() < 0.45 {
			span = 2
		}
		if rng.Float64() < 0.14 {
			// Leave small open rack space for realism.
			u++
			continue
		}

		y0 := bayBot + float64(u)*unitH + 0.0015
		y1 := bayBot + float64(u+span)*unitH - 0.0015
		if y1 <= y0 {
			u += span
			continue
		}
		ym := 0.5 * (y0 + y1)
		sh := y1 - y0

		if isPatch {
			// Patch panel (shallow depth, dark faceplate, metal port banks).
			msvrAddBox(&bs.dark, eqX0, y0, -postD*0.35, eqX1, y1, eqFrontZ)
			msvrAddBox(&bs.metal, eqX0-0.012, y0+0.002, postD*0.42, eqX0, y1-0.002, eqFrontZ+0.002)
			msvrAddBox(&bs.metal, eqX1, y0+0.002, postD*0.42, eqX1+0.012, y1-0.002, eqFrontZ+0.002)
			ports := 12
			pw := (eqW - 0.04) / float64(ports)
			for p := 0; p < ports; p++ {
				px := eqX0 + 0.02 + (float64(p)+0.5)*pw
				msvrAddBox(&bs.metal, px-pw*0.34, ym-sh*0.24, eqFrontZ, px+pw*0.34, ym+sh*0.24, eqFrontZ+0.006)
				patchPorts = append(patchPorts, portAnchor{pos: msvrVec3{px, ym, eqFrontZ + 0.006}})
			}
		} else {
			// Managed Ethernet switch (deeper body, brushed aluminum faceplate, RJ45/SFP ports + status LEDs).
			msvrAddBox(&bs.chassis, eqX0+0.004, y0+0.002, eqBackZ, eqX1-0.004, y1-0.002, eqFrontZ-0.008)
			msvrAddBox(&bs.metal, eqX0, y0, eqFrontZ-0.008, eqX1, y1, eqFrontZ+0.004)
			ports := 10
			pw := (eqW - 0.08) / float64(ports)
			for p := 0; p < ports; p++ {
				px := eqX0 + 0.02 + (float64(p)+0.5)*pw
				msvrAddBox(&bs.dark, px-pw*0.35, ym-sh*0.22, eqFrontZ+0.002, px+pw*0.35, ym+sh*0.22, eqFrontZ+0.008)
				switchPorts = append(switchPorts, portAnchor{pos: msvrVec3{px, ym, eqFrontZ + 0.008}})
				// Link/activity LED above each port.
				if rng.Float64() < 0.78 {
					ledSlot := &bs.ledA
					if rng.Float64() < 0.28 {
						ledSlot = &bs.ledB
					}
					msvrAddBox(ledSlot, px-0.0025, ym+sh*0.28, eqFrontZ+0.004, px+0.0025, ym+sh*0.38, eqFrontZ+0.008)
				}
			}
			// Right-side power/system LEDs.
			msvrAddBox(&bs.ledA, eqX1-0.035, ym-0.004, eqFrontZ+0.004, eqX1-0.027, ym+0.004, eqFrontZ+0.009)
			msvrAddBox(&bs.ledB, eqX1-0.022, ym-0.004, eqFrontZ+0.004, eqX1-0.014, ym+0.004, eqFrontZ+0.009)
		}

		u += span
	}

	// 4. Vertical Power Distribution Unit (PDU) strip mounted along right rear post.
	pduX0 := hw - postW*0.4
	pduX1 := hw + 0.032
	pduZ0 := -postD*0.5 - 0.055
	pduZ1 := -postD*0.5 - 0.008
	msvrAddBox(&bs.dark, pduX0, postBot+0.12, pduZ0, pduX1, postTop-0.12, pduZ1)
	outlets := 10
	for i := 0; i < outlets; i++ {
		oy := postBot + 0.20 + float64(i)*((postTop-postBot-0.40)/float64(outlets-1))
		msvrAddBox(&bs.metal, pduX0-0.004, oy-0.014, pduZ0+0.008, pduX0+0.004, oy+0.014, pduZ1-0.008)
	}
	msvrAddBox(&bs.ledB, pduX0+0.008, postTop-0.15, pduZ0-0.004, pduX1-0.008, postTop-0.135, pduZ0+0.002)

	// 5. Looped colorful patch cables & PDU power cord.
	if cfg.cables && len(patchPorts) > 0 && len(switchPorts) > 0 {
		cableCount := min(24, min(len(patchPorts), len(switchPorts)))
		cableSides := max(5, segs/2)
		for i := 0; i < cableCount; i++ {
			pIdx := (i * 7) % len(patchPorts)
			sIdx := (i*5 + int(rng.Float64()*3)) % len(switchPorts)
			p0 := patchPorts[pIdx].pos
			p1 := switchPorts[sIdx].pos
			bulge := 0.045 + rng.Float64()*0.055
			sag := 0.030 + rng.Float64()*0.045
			msvrAddCableArc(&bs.cable, p0, p1, bulge, sag, 0.0042, 8, cableSides)
		}
		// Draped power cord from bottom of PDU to floor.
		msvrAddCableArc(&bs.dark,
			msvrVec3{0.5 * (pduX0 + pduX1), postBot + 0.14, 0.5 * (pduZ0 + pduZ1)},
			msvrVec3{hw - 0.04, 0.01, -hd + 0.05},
			-0.04, 0.06, 0.0075, 8, cableSides)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Retro 1970s IBM Magnetic-Tape Mainframe Cabinet
// -----------------------------------------------------------------------------

func msvrBuildRetro(cfg msvrNormalizedOpts, rng *msvrRNG, bs *msvrBuilderSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5
	segs := cfg.segments

	toeH := math.Min(0.08, H*0.05)
	lowerTop := H * 0.44
	consoleTop := H * 0.52
	upperTop := H - 0.05

	// 1. Recessed dark steel toe-kick plinth grounded at Y = 0.
	msvrAddBox(&bs.dark, -hw+0.03, 0, -hd+0.03, hw-0.03, toeH, hd-0.04)

	// 2. Two-tone vintage enclosure: warm beige side/rear panels (`cable` slot) + IBM blue front/crown (`chassis` slot).
	sideT := 0.028
	msvrAddBox(&bs.cable, -hw, toeH, -hd, -hw+sideT, H, hd-0.02)
	msvrAddBox(&bs.cable, hw-sideT, toeH, -hd, hw, H, hd-0.02)
	msvrAddBox(&bs.cable, -hw+sideT, toeH, -hd, hw-sideT, H, -hd+sideT)
	// Top IBM-blue crown cap reaching exact Y = H.
	msvrAddBox(&bs.chassis, -hw+sideT*0.5, upperTop, -hd+sideT*0.5, hw-sideT*0.5, H, hd)
	// Lower IBM-blue service door with horizontal ventilation louvers.
	msvrAddBox(&bs.chassis, -hw+sideT, toeH, hd-0.04, hw-sideT, lowerTop, hd)
	msvrAddBox(&bs.dark, -hw+sideT+0.05, toeH+0.06, hd-0.002, hw-sideT-0.05, lowerTop-0.08, hd+0.006)
	louverCount := 7
	for i := 0; i < louverCount; i++ {
		ly := toeH + 0.09 + float64(i)*((lowerTop-toeH-0.19)/float64(louverCount-1))
		msvrAddBox(&bs.metal, -hw+sideT+0.06, ly-0.005, hd+0.002, hw-sideT-0.06, ly+0.005, hd+0.012)
	}

	// Brushed chrome vertical edge strips.
	msvrAddBox(&bs.metal, -hw+sideT-0.008, toeH, hd-0.022, -hw+sideT+0.008, H, hd+0.004)
	msvrAddBox(&bs.metal, hw-sideT-0.008, toeH, hd-0.022, hw-sideT+0.008, H, hd+0.004)

	// 3. Operator console deck with metallic toggle switches & illuminated indicator lamps.
	msvrAddBox(&bs.dark, -hw+sideT, lowerTop, hd-0.12, hw-sideT, consoleTop, hd+0.025)
	msvrAddBox(&bs.metal, -hw+sideT, lowerTop-0.008, hd-0.01, hw-sideT, lowerTop+0.006, hd+0.030)
	msvrAddBox(&bs.metal, -hw+sideT, consoleTop-0.006, hd-0.01, hw-sideT, consoleTop+0.006, hd+0.030)

	lampY := 0.5 * (lowerTop + consoleTop)
	lampCount := 6
	for i := 0; i < lampCount; i++ {
		lx := -hw + sideT + 0.06 + float64(i)*0.048
		slot := &bs.ledA
		if i%3 == 0 {
			slot = &bs.ledB
		}
		msvrAddBox(slot, lx-0.012, lampY-0.010, hd+0.022, lx+0.012, lampY+0.010, hd+0.032)
	}
	// Toggle switches on right half of console.
	toggleCount := 8
	for i := 0; i < toggleCount; i++ {
		tx := 0.04 + float64(i)*((hw-sideT-0.09)/float64(toggleCount-1))
		tilt := 0.012
		if rng.Float64() < 0.5 {
			tilt = -0.012
		}
		msvrAddCylinder(&bs.metal,
			msvrVec3{tx, lampY, hd + 0.022},
			msvrVec3{tx, lampY + tilt, hd + 0.046},
			0.004, 0.003, 6, true, true)
	}

	// 4. Upper recessed tape-transport bay with twin large magnetic tape reels.
	backPlateZ := hd - 0.16
	msvrAddBox(&bs.dark, -hw+sideT, consoleTop, backPlateZ-0.03, hw-sideT, upperTop, backPlateZ)
	msvrAddBox(&bs.chassis, -hw+sideT, consoleTop, backPlateZ, hw-sideT, consoleTop+0.02, hd-0.02)

	reelR := math.Min((W-2*sideT)*0.22, (upperTop-consoleTop)*0.28)
	reelY := upperTop - reelR - 0.09
	reelZ := backPlateZ + 0.055
	reelSep := reelR * 1.18

	for _, sx := range []float64{-1, 1} {
		rx := sx * reelSep
		// Rear metallic flange.
		msvrAddCylinder(&bs.metal, msvrVec3{rx, reelY, reelZ - 0.022}, msvrVec3{rx, reelY, reelZ - 0.016}, reelR, reelR, segs, true, true)
		// Wound magnetic tape spool (dark).
		tapeR := reelR * (0.74 + rng.Float64()*0.14)
		msvrAddCylinder(&bs.dark, msvrVec3{rx, reelY, reelZ - 0.016}, msvrVec3{rx, reelY, reelZ + 0.014}, tapeR, tapeR, segs, true, true)
		// Front flange rim & spokes.
		msvrAddCylinder(&bs.metal, msvrVec3{rx, reelY, reelZ + 0.014}, msvrVec3{rx, reelY, reelZ + 0.020}, reelR, reelR, segs, true, true)
		// Central locking hub.
		msvrAddCylinder(&bs.chassis, msvrVec3{rx, reelY, reelZ + 0.020}, msvrVec3{rx, reelY, reelZ + 0.036}, reelR*0.26, reelR*0.22, segs, false, true)
		msvrAddCylinder(&bs.metal, msvrVec3{rx, reelY, reelZ + 0.036}, msvrVec3{rx, reelY, reelZ + 0.044}, reelR*0.12, reelR*0.12, 8, false, true)
	}

	// Read/write magnetic head assembly & tension rollers below the reels.
	headY := consoleTop + (reelY-reelR-consoleTop)*0.55
	msvrAddBox(&bs.metal, -0.055, headY-0.032, backPlateZ, 0.055, headY+0.032, reelZ+0.02)
	msvrAddBox(&bs.dark, -0.028, headY-0.018, reelZ+0.015, 0.028, headY+0.018, reelZ+0.028)
	for _, sx := range []float64{-1, 1} {
		msvrAddCylinder(&bs.metal, msvrVec3{sx * reelSep * 0.65, headY + 0.01, backPlateZ}, msvrVec3{sx * reelSep * 0.65, headY + 0.01, reelZ + 0.02}, 0.018, 0.018, 10, false, true)
	}
	// Magnetic tape ribbon path.
	tapePts := []msvrVec3{
		{-reelSep, reelY - reelR*0.7, reelZ},
		{-reelSep * 0.65, headY + 0.01, reelZ},
		{0, headY, reelZ + 0.008},
		{reelSep * 0.65, headY + 0.01, reelZ},
		{reelSep, reelY - reelR*0.7, reelZ},
	}
	msvrAddTube(&bs.dark, tapePts, 0.005, 6, true)

	// 5. Hinged upper glass viewing door (respects doorOpen).
	doorAngle := cfg.doorOpen * math.Pi / 180.0
	hingeX := -hw + sideT
	hingeZ := hd - 0.012
	winW := W - 2*sideT
	frameW := 0.032
	msvrAddDoorBox(&bs.metal, hingeX, hingeZ, doorAngle, 0, consoleTop+0.01, -0.010, frameW, upperTop-0.01, 0.010)
	msvrAddDoorBox(&bs.metal, hingeX, hingeZ, doorAngle, winW-frameW, consoleTop+0.01, -0.010, winW, upperTop-0.01, 0.010)
	msvrAddDoorBox(&bs.metal, hingeX, hingeZ, doorAngle, frameW, consoleTop+0.01, -0.010, winW-frameW, consoleTop+0.01+frameW, 0.010)
	msvrAddDoorBox(&bs.metal, hingeX, hingeZ, doorAngle, frameW, upperTop-0.01-frameW, -0.010, winW-frameW, upperTop-0.01, 0.010)
	msvrAddDoorBox(&bs.glass, hingeX, hingeZ, doorAngle, frameW-0.004, consoleTop+0.01+frameW-0.004, -0.003, winW-frameW+0.004, upperTop-0.01-frameW+0.004, 0.003)

	// 6. Rear vintage bus-and-tag mainframe cables.
	if cfg.cables {
		for i := -1; i <= 1; i++ {
			cx := float64(i) * 0.08
			msvrAddCableArc(&bs.dark,
				msvrVec3{cx, toeH + 0.16, -hd},
				msvrVec3{cx + 0.04, 0.015, -hd - 0.14},
				-0.06, 0.04, 0.012, 8, max(6, segs/2))
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Military Ruggedized Field-Case Tactical Server Rack
// -----------------------------------------------------------------------------

func msvrBuildTactical(cfg msvrNormalizedOpts, rng *msvrRNG, bs *msvrBuilderSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5
	segs := cfg.segments

	bumpT := math.Min(0.045, math.Min(W, H)*0.075)
	shellX0, shellX1 := -hw+bumpT*0.45, hw-bumpT*0.45
	shellY0, shellY1 := bumpT*0.55, H-bumpT*0.55
	shellZ0, shellZ1 := -hd+bumpT*0.45, hd-bumpT*0.45

	// 1. Heavy olive-drab rotational-molded outer transit shell.
	wallT := math.Min(0.036, W*0.06)
	msvrAddBox(&bs.chassis, shellX0, shellY0, shellZ0, shellX1, shellY0+wallT, shellZ1)
	msvrAddBox(&bs.chassis, shellX0, shellY1-wallT, shellZ0, shellX1, shellY1, shellZ1)
	msvrAddBox(&bs.chassis, shellX0, shellY0+wallT, shellZ0, shellX0+wallT, shellY1-wallT, shellZ1)
	msvrAddBox(&bs.chassis, shellX1-wallT, shellY0+wallT, shellZ0, shellX1, shellY1-wallT, shellZ1)
	msvrAddBox(&bs.chassis, shellX0+wallT, shellY0+wallT, shellZ0, shellX1-wallT, shellY1-wallT, shellZ0+wallT)

	// Structural reinforcement ribs along top and sides.
	ribCount := 4
	for i := 0; i < ribCount; i++ {
		rz := shellZ0 + 0.10 + float64(i)*((shellZ1-shellZ0-0.20)/float64(ribCount-1))
		msvrAddBox(&bs.chassis, shellX0+0.04, shellY1, rz-0.016, shellX1-0.04, shellY1+0.016, rz+0.016)
		msvrAddBox(&bs.chassis, shellX0-0.014, shellY0+0.08, rz-0.016, shellX0, shellY1-0.08, rz+0.016)
		msvrAddBox(&bs.chassis, shellX1, shellY0+0.08, rz-0.016, shellX1+0.014, shellY1-0.08, rz+0.016)
	}

	// 2. 8 oversized rugged rubber corner bumpers grounded at Y = 0 and capping at Y = H.
	bumpW := math.Min(0.11, W*0.18)
	bumpH := math.Min(0.10, H*0.11)
	bumpD := math.Min(0.11, D*0.16)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				bx0, bx1 := -hw, -hw+bumpW
				if sx > 0 {
					bx0, bx1 = hw-bumpW, hw
				}
				by0, by1 := 0.0, bumpH
				if sy > 0 {
					by0, by1 = H-bumpH, H
				}
				bz0, bz1 := -hd, -hd+bumpD
				if sz > 0 {
					bz0, bz1 = hd-bumpD, hd
				}
				msvrAddBox(&bs.dark, bx0, by0, bz0, bx1, by1, bz1)
			}
		}
	}

	// 3. Armored side carry handles & butterfly twist latches.
	handleY := 0.5 * H
	for _, sx := range []float64{-1, 1} {
		hx := sx * (shellX1 + 0.014)
		// Recessed handle pan & armored grip bar.
		msvrAddBox(&bs.dark, hx-sx*0.008, handleY-0.07, -0.11, hx+sx*0.008, handleY+0.07, 0.11)
		msvrAddCylinder(&bs.metal, msvrVec3{hx + sx*0.022, handleY, -0.08}, msvrVec3{hx + sx*0.022, handleY, 0.08}, 0.011, 0.011, 8, true, true)
		msvrAddBox(&bs.metal, hx, handleY-0.010, -0.085, hx+sx*0.026, handleY+0.010, -0.072)
		msvrAddBox(&bs.metal, hx, handleY-0.010, 0.072, hx+sx*0.026, handleY+0.010, 0.085)
	}
	// Butterfly latches along left and right front bezel edges.
	for _, sx := range []float64{-1, 1} {
		for _, fy := range []float64{shellY0 + (shellY1-shellY0)*0.28, shellY0 + (shellY1-shellY0)*0.72} {
			lx := sx * (shellX1 + 0.006)
			msvrAddBox(&bs.metal, lx-0.012, fy-0.032, shellZ1-0.055, lx+0.012, fy+0.032, shellZ1-0.005)
		}
	}

	// 4. Shock-mounted internal 19-inch cage & ruggedized tactical server units.
	cagePad := 0.028
	cageX0 := shellX0 + wallT + cagePad
	cageX1 := shellX1 - wallT - cagePad
	cageY0 := shellY0 + wallT + cagePad
	cageY1 := shellY1 - wallT - cagePad
	cageFrontZ := shellZ1 - 0.055
	cageBackZ := shellZ0 + wallT + 0.03

	// Elastomer shock isolators at corners.
	for _, sx := range []float64{cageX0 - 0.014, cageX1 + 0.014} {
		for _, sy := range []float64{cageY0 - 0.014, cageY1 + 0.014} {
			msvrAddCylinder(&bs.dark, msvrVec3{sx, sy, cageFrontZ - 0.03}, msvrVec3{sx, sy, cageFrontZ + 0.01}, 0.014, 0.014, 8, true, true)
		}
	}

	unitH := (cageY1 - cageY0) / float64(cfg.units)
	u := 0
	for u < cfg.units {
		span := 2
		if cfg.units-u == 1 {
			span = 1
		} else if cfg.units-u >= 3 && rng.Float64() < 0.35 {
			span = 3
		}
		y0 := cageY0 + float64(u)*unitH + 0.002
		y1 := cageY0 + float64(u+span)*unitH - 0.002
		if y1 <= y0 {
			u += span
			continue
		}
		ym := 0.5 * (y0 + y1)
		sh := y1 - y0

		msvrAddBox(&bs.dark, cageX0+0.004, y0+0.002, cageBackZ, cageX1-0.004, y1-0.002, cageFrontZ-0.008)
		msvrAddBox(&bs.metal, cageX0, y0, cageFrontZ-0.008, cageX1, y1, cageFrontZ+0.004)
		// Twin rugged pull-handles on faceplate.
		for _, hx := range []float64{cageX0 + 0.024, cageX1 - 0.024} {
			msvrAddBox(&bs.dark, hx-0.006, y0+sh*0.2, cageFrontZ+0.004, hx+0.006, y1-sh*0.2, cageFrontZ+0.022)
		}
		// MIL-SPEC circular bulkhead connectors.
		msvrAddCylinder(&bs.metal, msvrVec3{cageX0 + 0.075, ym, cageFrontZ + 0.004}, msvrVec3{cageX0 + 0.075, ym, cageFrontZ + 0.022}, 0.013, 0.012, max(8, segs/2), false, true)
		// Recessed armored vent grille.
		msvrAddBox(&bs.dark, cageX0+0.11, y0+sh*0.22, cageFrontZ+0.002, cageX1-0.11, y1-sh*0.22, cageFrontZ+0.009)
		// Tactical status LEDs.
		msvrAddBox(&bs.ledA, cageX1-0.08, ym-0.004, cageFrontZ+0.004, cageX1-0.07, ym+0.004, cageFrontZ+0.010)
		if rng.Float64() < 0.65 {
			msvrAddBox(&bs.ledB, cageX1-0.06, ym-0.004, cageFrontZ+0.004, cageX1-0.05, ym+0.004, cageFrontZ+0.010)
		}
		u += span
	}

	// 5. Hinged front protective transit hatch with armored inspection window (respects doorOpen).
	doorAngle := cfg.doorOpen * math.Pi / 180.0
	hingeX := shellX0 + 0.015
	hingeZ := shellZ1
	lidW := (shellX1 - shellX0) - 0.030
	frameT := 0.048
	msvrAddDoorBox(&bs.chassis, hingeX, hingeZ, doorAngle, 0, shellY0+0.01, -0.014, frameT, shellY1-0.01, 0.014)
	msvrAddDoorBox(&bs.chassis, hingeX, hingeZ, doorAngle, lidW-frameT, shellY0+0.01, -0.014, lidW, shellY1-0.01, 0.014)
	msvrAddDoorBox(&bs.chassis, hingeX, hingeZ, doorAngle, frameT, shellY0+0.01, -0.014, lidW-frameT, shellY0+0.01+frameT, 0.014)
	msvrAddDoorBox(&bs.chassis, hingeX, hingeZ, doorAngle, frameT, shellY1-0.01-frameT, -0.014, lidW-frameT, shellY1-0.01, 0.014)
	msvrAddDoorBox(&bs.glass, hingeX, hingeZ, doorAngle, frameT-0.004, shellY0+0.01+frameT-0.004, -0.004, lidW-frameT+0.004, shellY1-0.01-frameT+0.004, 0.004)

	// 6. Field umbilical power/comms cables plugged into rear bulkhead.
	if cfg.cables {
		for _, sx := range []float64{-0.12, 0.12} {
			msvrAddCableArc(&bs.cable,
				msvrVec3{sx, shellY0 + 0.18, shellZ0},
				msvrVec3{sx * 1.4, 0.015, -hd - 0.12},
				-0.05, 0.04, 0.011, 8, max(6, segs/2))
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Sci-Fi Liquid-Cooled AI Quantum Server Monolith
// -----------------------------------------------------------------------------

func msvrBuildQuantum(cfg msvrNormalizedOpts, rng *msvrRNG, bs *msvrBuilderSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	hw, hd := W*0.5, D*0.5
	segs := cfg.segments

	plinthH := math.Min(0.11, H*0.06)
	crownH := math.Min(0.12, H*0.06)
	coreBot := plinthH
	coreTop := H - crownH

	// 1. Wide obsidian plinth base grounded at Y = 0 with cyan under-glow strip.
	msvrAddBox(&bs.dark, -hw, 0, -hd, hw, plinthH*0.72, hd)
	msvrAddBox(&bs.ledA, -hw*0.92, plinthH*0.72, -hd*0.92, hw*0.92, plinthH*0.84, hd*0.92)
	msvrAddBox(&bs.dark, -hw*0.96, plinthH*0.84, -hd*0.96, hw*0.96, plinthH, hd*0.96)

	// 2. Sculpted matte-white armored side cowlings & obsidian monolith core.
	coreX := hw * 0.72
	coreZ := hd * 0.88
	msvrAddBox(&bs.dark, -coreX, coreBot, -coreZ, coreX, coreTop, coreZ-0.08)

	// Sleek white outer armor side wings with recessed bevels.
	wingW := hw - coreX
	for _, sx := range []float64{-1, 1} {
		wx0, wx1 := -hw, -coreX
		if sx > 0 {
			wx0, wx1 = coreX, hw
		}
		msvrAddBox(&bs.chassis, wx0, coreBot+0.02, -hd*0.94, wx1, coreTop-0.02, hd*0.84)
		// Forward chamfered armor blade.
		msvrAddBox(&bs.chassis, wx0+wingW*0.18, coreBot+0.06, hd*0.84, wx1-wingW*0.18, coreTop-0.06, hd*0.96)
	}

	// Angled heat-sink louver arrays along both flanks.
	louverCount := max(8, cfg.units/2)
	louverAngle := 28.0 * math.Pi / 180.0
	ca, sa := math.Cos(louverAngle), math.Sin(louverAngle)
	for i := 0; i < louverCount; i++ {
		ly := coreBot + 0.14 + float64(i)*((coreTop-coreBot-0.28)/float64(louverCount-1))
		for _, sx := range []float64{-1, 1} {
			lx := sx * (hw + 0.008)
			msvrAddOrientedBox(&bs.metal,
				msvrVec3{lx, ly, -0.04},
				msvrVec3{1, 0, 0},
				msvrVec3{0, ca, sa},
				msvrVec3{0, -sa, ca},
				0.014, 0.006, hd*0.58)
		}
	}

	// 3. Top cryocooler crown manifold reaching exact Y = H.
	msvrAddBox(&bs.chassis, -hw*0.94, coreTop, -hd*0.94, hw*0.94, H-0.025, hd*0.94)
	msvrAddBox(&bs.metal, -hw*0.62, H-0.025, -hd*0.68, hw*0.62, H, hd*0.68)

	// 4. Stacked AI compute monolith modules & glowing telemetry bars.
	modCount := max(4, cfg.units/4)
	modH := (coreTop - coreBot - 0.12) / float64(modCount)
	frontFaceZ := coreZ - 0.06
	for i := 0; i < modCount; i++ {
		my0 := coreBot + 0.06 + float64(i)*modH + 0.008
		my1 := coreBot + 0.06 + float64(i+1)*modH - 0.008
		if my1 <= my0 {
			continue
		}
		mh := my1 - my0
		// Machined titanium heatsink module.
		msvrAddBox(&bs.dark, -coreX+0.03, my0, frontFaceZ-0.02, coreX-0.03, my1, frontFaceZ+0.03)
		msvrAddBox(&bs.metal, -coreX+0.05, my0+mh*0.18, frontFaceZ+0.025, coreX-0.05, my0+mh*0.32, frontFaceZ+0.045)
		msvrAddBox(&bs.metal, -coreX+0.05, my1-mh*0.32, frontFaceZ+0.025, coreX-0.05, my1-mh*0.18, frontFaceZ+0.045)
		// Illuminated horizontal status monolith bar (ledB).
		barW := (coreX - 0.08) * (0.65 + rng.Float64()*0.30)
		msvrAddBox(&bs.ledB, -barW, my0+mh*0.44, frontFaceZ+0.028, barW, my0+mh*0.56, frontFaceZ+0.048)
	}

	// Central vertical glowing quantum status core strip.
	msvrAddBox(&bs.ledA, -0.014, coreBot+0.10, frontFaceZ+0.034, 0.014, coreTop-0.10, frontFaceZ+0.052)

	// 5. Glowing cyan liquid-coolant tubes & titanium manifold collars.
	if cfg.cables {
		tubeSides := max(8, segs)
		tubeR := math.Min(0.016, W*0.024)
		for _, sx := range []float64{-1, 1} {
			txOuter := sx * (coreX - 0.04)
			txInner := sx * (coreX * 0.56)
			pts := []msvrVec3{
				{txInner, coreTop + 0.02, frontFaceZ + 0.02},
				{txOuter, coreTop - 0.08, frontFaceZ + 0.065},
				{txOuter, coreBot + (coreTop-coreBot)*0.65, frontFaceZ + 0.075},
				{txOuter, coreBot + (coreTop-coreBot)*0.35, frontFaceZ + 0.075},
				{txOuter, coreBot + 0.08, frontFaceZ + 0.065},
				{txInner, coreBot - 0.01, frontFaceZ + 0.02},
			}
			msvrAddTube(&bs.ledA, pts, tubeR, tubeSides, true)
			// Titanium manifold collars along each vertical coolant line.
			for _, cy := range []float64{coreBot + 0.14, 0.5 * (coreBot + coreTop), coreTop - 0.14} {
				msvrAddCylinder(&bs.metal,
					msvrVec3{txOuter, cy - 0.022, frontFaceZ + 0.072},
					msvrVec3{txOuter, cy + 0.022, frontFaceZ + 0.072},
					tubeR*1.38, tubeR*1.38, tubeSides, true, true)
			}
		}
	}

	// 6. Hinged smoked-glass front fascia (respects doorOpen).
	doorAngle := cfg.doorOpen * math.Pi / 180.0
	hingeX := -coreX
	hingeZ := hd * 0.94
	fasciaW := 2.0 * coreX
	trimW := 0.022
	msvrAddDoorBox(&bs.metal, hingeX, hingeZ, doorAngle, 0, coreBot+0.04, -0.008, trimW, coreTop-0.04, 0.008)
	msvrAddDoorBox(&bs.metal, hingeX, hingeZ, doorAngle, fasciaW-trimW, coreBot+0.04, -0.008, fasciaW, coreTop-0.04, 0.008)
	msvrAddDoorBox(&bs.glass, hingeX, hingeZ, doorAngle, trimW-0.002, coreBot+0.04, -0.004, fasciaW-trimW+0.002, coreTop-0.04, 0.004)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG, color & I/O utilities
// -----------------------------------------------------------------------------

type msvrRNG struct {
	state uint64
}

func msvrNewRNG(seed int64) *msvrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &msvrRNG{state: s}
}

func (r *msvrRNG) Next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *msvrRNG) Float64() float64 {
	return float64(r.Next()>>11) / float64(uint64(1)<<53)
}

func msvrParseHexColor(label, raw, fallback string) ([3]float32, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	hexStr := strings.TrimPrefix(s, "#")
	if len(hexStr) != 6 {
		return [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(SrgbToLinear(r)),
		float32(SrgbToLinear(g)),
		float32(SrgbToLinear(b)),
	}, nil
}

func msvrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func msvrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-serverrack-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
