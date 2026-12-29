package authormeshdam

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
	mcnsDefaultPreset   = "bridge"
	mcnsDefaultWidth    = 1.80
	mcnsDefaultDepth    = 0.90
	mcnsDefaultHeight   = 1.15
	mcnsDefaultScreens  = 2
	mcnsDefaultButtons  = 24
	mcnsDefaultFaders   = 8
	mcnsDefaultSegments = 16
	mcnsDefaultSeed     = int64(1)

	mcnsMinScreens  = 0
	mcnsMaxScreens  = 6
	mcnsMinButtons  = 0
	mcnsMaxButtons  = 96
	mcnsMinFaders   = 0
	mcnsMaxFaders   = 32
	mcnsMinSegments = 8
	mcnsMaxSegments = 64
)

// MeshConsoleOptions configures BuildMeshConsole and WriteMeshConsoleGLB.
type MeshConsoleOptions struct {
	Preset       string
	Width        float64
	Depth        float64
	Height       float64
	Screens      int
	Buttons      int
	Faders       int
	Segments     int
	Seed         int64
	ChassisColor string
	TrimColor    string
	ScreenColor  string
	LedAColor    string
	LedBColor    string
}

// DefaultMeshConsoleOptions returns the default procedural console generator options.
func DefaultMeshConsoleOptions() MeshConsoleOptions {
	return MeshConsoleOptions{
		Preset:   mcnsDefaultPreset,
		Width:    mcnsDefaultWidth,
		Depth:    mcnsDefaultDepth,
		Height:   mcnsDefaultHeight,
		Screens:  mcnsDefaultScreens,
		Buttons:  mcnsDefaultButtons,
		Faders:   mcnsDefaultFaders,
		Segments: mcnsDefaultSegments,
		Seed:     mcnsDefaultSeed,
	}
}

// MeshConsoleReport summarizes a BuildMeshConsole or WriteMeshConsoleGLB run.
type MeshConsoleReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Screens   int        `json:"screens"`
	Buttons   int        `json:"buttons"`
	Faders    int        `json:"faders"`
	Segments  int        `json:"segments"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcnsPalette struct {
	chassis string
	trim    string
	screen  string
	ledA    string
	ledB    string
}

func mcnsPresetPalette(preset string) mcnsPalette {
	switch preset {
	case "nuclear":
		return mcnsPalette{
			chassis: "#4a534c",
			trim:    "#b5bac0",
			screen:  "#c8f0a4",
			ledA:    "#ef2b24",
			ledB:    "#f5a623",
		}
	case "studio":
		return mcnsPalette{
			chassis: "#2b2d30",
			trim:    "#c8cdd4",
			screen:  "#ffd278",
			ledA:    "#e53935",
			ledB:    "#22c55e",
		}
	case "radar":
		return mcnsPalette{
			chassis: "#363e38",
			trim:    "#9ea6a0",
			screen:  "#28e868",
			ledA:    "#ff5238",
			ledB:    "#facc15",
		}
	case "retro":
		return mcnsPalette{
			chassis: "#d4cab2",
			trim:    "#6e6a62",
			screen:  "#ffaa22",
			ledA:    "#22c55e",
			ledB:    "#ef4444",
		}
	default: // bridge
		return mcnsPalette{
			chassis: "#2a313c",
			trim:    "#b8c2cc",
			screen:  "#22d3ee",
			ledA:    "#ff9428",
			ledB:    "#38bdf8",
		}
	}
}

type mcnsNormalizedOpts struct {
	preset       string
	width        float64
	depth        float64
	height       float64
	screens      int
	buttons      int
	faders       int
	segments     int
	seed         int64
	chassisColor [3]float64
	trimColor    [3]float64
	screenColor  [3]float64
	ledAColor    [3]float64
	ledBColor    [3]float64
}

func mcnsNormalizeOptions(opts MeshConsoleOptions) (mcnsNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcnsDefaultPreset
	}
	switch preset {
	case "bridge", "nuclear", "studio", "radar", "retro":
	default:
		return mcnsNormalizedOpts{}, fmt.Errorf("gen mesh console: unsupported preset %q (want bridge, nuclear, studio, radar, or retro)", opts.Preset)
	}

	if !mcnsIsFinite(opts.Width) || opts.Width <= 0 {
		return mcnsNormalizedOpts{}, fmt.Errorf("gen mesh console: width must be finite and > 0, got %v", opts.Width)
	}
	if !mcnsIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mcnsNormalizedOpts{}, fmt.Errorf("gen mesh console: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mcnsIsFinite(opts.Height) || opts.Height <= 0 {
		return mcnsNormalizedOpts{}, fmt.Errorf("gen mesh console: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Screens < mcnsMinScreens || opts.Screens > mcnsMaxScreens {
		return mcnsNormalizedOpts{}, fmt.Errorf("gen mesh console: screens must be in [%d, %d], got %d", mcnsMinScreens, mcnsMaxScreens, opts.Screens)
	}
	if opts.Buttons < mcnsMinButtons || opts.Buttons > mcnsMaxButtons {
		return mcnsNormalizedOpts{}, fmt.Errorf("gen mesh console: buttons must be in [%d, %d], got %d", mcnsMinButtons, mcnsMaxButtons, opts.Buttons)
	}
	if opts.Faders < mcnsMinFaders || opts.Faders > mcnsMaxFaders {
		return mcnsNormalizedOpts{}, fmt.Errorf("gen mesh console: faders must be in [%d, %d], got %d", mcnsMinFaders, mcnsMaxFaders, opts.Faders)
	}
	if opts.Segments < mcnsMinSegments || opts.Segments > mcnsMaxSegments {
		return mcnsNormalizedOpts{}, fmt.Errorf("gen mesh console: segments must be in [%d, %d], got %d", mcnsMinSegments, mcnsMaxSegments, opts.Segments)
	}

	pal := mcnsPresetPalette(preset)
	resolveColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mcnsParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	chassisColor, err := resolveColor(opts.ChassisColor, pal.chassis, "chassis-color")
	if err != nil {
		return mcnsNormalizedOpts{}, err
	}
	trimColor, err := resolveColor(opts.TrimColor, pal.trim, "trim-color")
	if err != nil {
		return mcnsNormalizedOpts{}, err
	}
	screenColor, err := resolveColor(opts.ScreenColor, pal.screen, "screen-color")
	if err != nil {
		return mcnsNormalizedOpts{}, err
	}
	ledAColor, err := resolveColor(opts.LedAColor, pal.ledA, "led-a-color")
	if err != nil {
		return mcnsNormalizedOpts{}, err
	}
	ledBColor, err := resolveColor(opts.LedBColor, pal.ledB, "led-b-color")
	if err != nil {
		return mcnsNormalizedOpts{}, err
	}

	return mcnsNormalizedOpts{
		preset:       preset,
		width:        opts.Width,
		depth:        opts.Depth,
		height:       opts.Height,
		screens:      opts.Screens,
		buttons:      opts.Buttons,
		faders:       opts.Faders,
		segments:     opts.Segments,
		seed:         opts.Seed,
		chassisColor: chassisColor,
		trimColor:    trimColor,
		screenColor:  screenColor,
		ledAColor:    ledAColor,
		ledBColor:    ledBColor,
	}, nil
}

type mcnsBuckets struct {
	chassis *mcnsSubmesh
	trim    *mcnsSubmesh
	glass   *mcnsSubmesh
	screen  *mcnsSubmesh
	ledA    *mcnsSubmesh
	ledB    *mcnsSubmesh
}

// BuildMeshConsole constructs a deterministic procedural control console prop model.
func BuildMeshConsole(opts MeshConsoleOptions) (*scenemodel.Built, MeshConsoleReport, error) {
	cfg, err := mcnsNormalizeOptions(opts)
	if err != nil {
		return nil, MeshConsoleReport{}, err
	}

	b := &mcnsBuckets{
		chassis: &mcnsSubmesh{},
		trim:    &mcnsSubmesh{},
		glass:   &mcnsSubmesh{},
		screen:  &mcnsSubmesh{},
		ledA:    &mcnsSubmesh{},
		ledB:    &mcnsSubmesh{},
	}
	rng := mcnsNewRNG(cfg.seed)

	switch cfg.preset {
	case "bridge":
		mcnsBuildBridge(cfg, rng, b)
	case "nuclear":
		mcnsBuildNuclear(cfg, rng, b)
	case "studio":
		mcnsBuildStudio(cfg, rng, b)
	case "radar":
		mcnsBuildRadar(cfg, rng, b)
	case "retro":
		mcnsBuildRetro(cfg, rng, b)
	}

	// Ground strictly at Y = 0 and scale Y subtly if needed so top matches cfg.height cleanly.
	mcnsFitHeight(b, cfg.height)

	chassisRough := float32(0.56)
	chassisMetal := float32(0.38)
	switch cfg.preset {
	case "bridge":
		chassisRough = 0.44
		chassisMetal = 0.52
	case "nuclear":
		chassisRough = 0.60
		chassisMetal = 0.48
	case "studio":
		chassisRough = 0.54
		chassisMetal = 0.28
	case "radar":
		chassisRough = 0.58
		chassisMetal = 0.44
	case "retro":
		chassisRough = 0.66
		chassisMetal = 0.06
	}

	chassisMat := scenemodel.Material{
		Name:        "console_chassis",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.chassisColor[0]),
			Y: float32(cfg.chassisColor[1]),
			Z: float32(cfg.chassisColor[2]),
			W: 1.0,
		},
		Roughness: chassisRough,
		Metallic:  chassisMetal,
	}
	trimMat := scenemodel.Material{
		Name: "console_trim",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trimColor[0]),
			Y: float32(cfg.trimColor[1]),
			Z: float32(cfg.trimColor[2]),
			W: 1.0,
		},
		Roughness: 0.26,
		Metallic:  0.86,
	}
	glassMat := scenemodel.Material{
		Name:      "console_glass",
		BaseColor: math3d.Vec4{X: 0.015, Y: 0.020, Z: 0.026, W: 1.0},
		Roughness: 0.08,
		Metallic:  0.14,
	}
	screenMat := scenemodel.Material{
		Name: "console_screen",
		BaseColor: math3d.Vec4{
			X: float32(cfg.screenColor[0]),
			Y: float32(cfg.screenColor[1]),
			Z: float32(cfg.screenColor[2]),
			W: 1.0,
		},
		Roughness: 0.18,
		Metallic:  0.04,
		Emissive: math3d.Vec3{
			X: float32(cfg.screenColor[0] * 1.45),
			Y: float32(cfg.screenColor[1] * 1.45),
			Z: float32(cfg.screenColor[2] * 1.45),
		},
	}
	ledAMat := scenemodel.Material{
		Name: "console_led_a",
		BaseColor: math3d.Vec4{
			X: float32(cfg.ledAColor[0]),
			Y: float32(cfg.ledAColor[1]),
			Z: float32(cfg.ledAColor[2]),
			W: 1.0,
		},
		Roughness: 0.22,
		Metallic:  0.05,
		Emissive: math3d.Vec3{
			X: float32(cfg.ledAColor[0] * 1.65),
			Y: float32(cfg.ledAColor[1] * 1.65),
			Z: float32(cfg.ledAColor[2] * 1.65),
		},
	}
	ledBMat := scenemodel.Material{
		Name: "console_led_b",
		BaseColor: math3d.Vec4{
			X: float32(cfg.ledBColor[0]),
			Y: float32(cfg.ledBColor[1]),
			Z: float32(cfg.ledBColor[2]),
			W: 1.0,
		},
		Roughness: 0.22,
		Metallic:  0.05,
		Emissive: math3d.Vec3{
			X: float32(cfg.ledBColor[0] * 1.65),
			Y: float32(cfg.ledBColor[1] * 1.65),
			Z: float32(cfg.ledBColor[2] * 1.65),
		},
	}

	type bucketSpec struct {
		sub *mcnsSubmesh
		mat scenemodel.Material
	}
	specs := []bucketSpec{
		{b.chassis, chassisMat},
		{b.trim, trimMat},
		{b.glass, glassMat},
		{b.screen, screenMat},
		{b.ledA, ledAMat},
		{b.ledB, ledBMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("console")
	if err := root.AddChild(node); err != nil {
		return nil, MeshConsoleReport{}, fmt.Errorf("gen mesh console: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"console": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "console",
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

	rep := MeshConsoleReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Screens:   cfg.screens,
		Buttons:   cfg.buttons,
		Faders:    cfg.faders,
		Segments:  cfg.segments,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mcnsCleanVec3(bMin),
		BoundsMax: mcnsCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshConsoleGLB generates a procedural control console prop and writes it atomically to outPath.
func WriteMeshConsoleGLB(outPath string, opts MeshConsoleOptions) (MeshConsoleReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshConsoleReport{}, errors.New("gen mesh console: output path is required")
	}

	built, rep, err := BuildMeshConsole(opts)
	if err != nil {
		return MeshConsoleReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshConsoleReport{}, fmt.Errorf("gen mesh console: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshConsoleReport{}, fmt.Errorf("gen mesh console: mkdir: %w", err)
	}
	if err := mcnsWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshConsoleReport{}, fmt.Errorf("gen mesh console: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mcnsFitHeight shifts the console so its minimum Y is 0 and scales Y gently so its maximum Y matches targetH.
func mcnsFitHeight(b *mcnsBuckets, targetH float64) {
	subs := []*mcnsSubmesh{b.chassis, b.trim, b.glass, b.screen, b.ledA, b.ledB}
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, s := range subs {
		for _, p := range s.positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if math.IsInf(minY, 1) || maxY <= minY+1e-9 {
		return
	}
	span := maxY - minY
	scaleY := targetH / span
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y = float32((float64(s.positions[i].Y) - minY) * scaleY)
		}
		if math.Abs(scaleY-1.0) > 1e-6 {
			invScaleY := 1.0 / scaleY
			for i := range s.normals {
				nx := float64(s.normals[i].X)
				ny := float64(s.normals[i].Y) * invScaleY
				nz := float64(s.normals[i].Z)
				nx, ny, nz = mcnsNormalize3(nx, ny, nz)
				s.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			}
		}
	}
}

// mcnsSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mcnsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcnsSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcnsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcnsSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mcnsVec3 struct {
	x, y, z float64
}

func mcnsAdd(a, b mcnsVec3) mcnsVec3 { return mcnsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcnsSub(a, b mcnsVec3) mcnsVec3 { return mcnsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcnsScale(a mcnsVec3, s float64) mcnsVec3 { return mcnsVec3{a.x * s, a.y * s, a.z * s} }

func mcnsCross(a, b mcnsVec3) mcnsVec3 {
	return mcnsVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcnsUnit(a mcnsVec3) mcnsVec3 {
	nx, ny, nz := mcnsNormalize3(a.x, a.y, a.z)
	return mcnsVec3{nx, ny, nz}
}

func mcnsOrthoBasis(axis mcnsVec3) (mcnsVec3, mcnsVec3, mcnsVec3) {
	w := mcnsUnit(axis)
	ref := mcnsVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcnsVec3{1, 0, 0}
	}
	u := mcnsUnit(mcnsCross(ref, w))
	v := mcnsUnit(mcnsCross(w, u))
	return u, v, w
}

// mcnsBasisFromYawPitch constructs a right-handed orthonormal frame (right, up, forward).
// yaw rotates around +Y; pitch tilts the forward (+Z) vector upward when positive.
func mcnsBasisFromYawPitch(yaw, pitch float64) (mcnsVec3, mcnsVec3, mcnsVec3) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	right := mcnsVec3{cy, 0, -sy}
	forward := mcnsVec3{sy * cp, sp, cy * cp}
	up := mcnsUnit(mcnsCross(forward, right))
	return right, up, forward
}

// mcnsAddQuad adds a flat outward-facing quad (a, b, c, d in CCW order looking from normal).
func mcnsAddQuad(m *mcnsSubmesh, a, b, c, d, n mcnsVec3, u0, v0, u1, v1 float64) {
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mcnsAddOrientedBox adds a 6-sided box centered at center with orthonormal axes (right, up, forward).
func mcnsAddOrientedBox(m *mcnsSubmesh, center, right, up, forward mcnsVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	rx, uy, fz := mcnsScale(right, hx), mcnsScale(up, hy), mcnsScale(forward, hz)

	pt := func(sxSign, sySign, szSign float64) mcnsVec3 {
		return mcnsAdd(center, mcnsAdd(mcnsScale(rx, sxSign), mcnsAdd(mcnsScale(uy, sySign), mcnsScale(fz, szSign))))
	}

	// +forward
	mcnsAddQuad(m, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), forward, 0, 0, 1, 1)
	// -forward
	mcnsAddQuad(m, pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mcnsScale(forward, -1), 0, 0, 1, 1)
	// +right
	mcnsAddQuad(m, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), right, 0, 0, 1, 1)
	// -right
	mcnsAddQuad(m, pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mcnsScale(right, -1), 0, 0, 1, 1)
	// +up
	mcnsAddQuad(m, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), up, 0, 0, 1, 1)
	// -up
	mcnsAddQuad(m, pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mcnsScale(up, -1), 0, 0, 1, 1)
}

// mcnsAddBox adds an axis-aligned box centered at (cx, cy, cz).
func mcnsAddBox(m *mcnsSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mcnsAddOrientedBox(m, mcnsVec3{cx, cy, cz}, mcnsVec3{1, 0, 0}, mcnsVec3{0, 1, 0}, mcnsVec3{0, 0, 1}, sx, sy, sz)
}

// mcnsAddWedgeX extrudes a 2D (z, y) polygon along X from x0 to x1 (with x1 > x0).
// poly must be ordered counter-clockwise in the (z, y) plane when viewed from +X
// (i.e. normal of +X cap is +X).
func mcnsAddWedgeX(m *mcnsSubmesh, x0, x1 float64, poly [][2]float64) {
	n := len(poly)
	if n < 3 || x1 <= x0+1e-8 {
		return
	}
	// Compute signed area in (z, y) to ensure consistent winding.
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += poly[i][0]*poly[j][1] - poly[j][0]*poly[i][1]
	}
	pts := make([][2]float64, n)
	copy(pts, poly)
	if area < 0 {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}

	// Bounds for planar UVs on side caps.
	minZ, maxZ := pts[0][0], pts[0][0]
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts[1:] {
		if p[0] < minZ {
			minZ = p[0]
		}
		if p[0] > maxZ {
			maxZ = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	dzSpan := math.Max(maxZ-minZ, 1e-6)
	dySpan := math.Max(maxY-minY, 1e-6)

	// Perimeter quads.
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		z0, y0 := pts[i][0], pts[i][1]
		z1, y1 := pts[j][0], pts[j][1]
		dz, dy := z1-z0, y1-y0
		segLen := math.Hypot(dz, dy)
		if segLen < 1e-8 {
			continue
		}
		// Outward normal in (z, y) for CCW polygon is (dy, -dz) normalized.
		nz, ny := dy/segLen, -dz/segLen
		norm := mcnsVec3{0, ny, nz}
		a := mcnsVec3{x0, y0, z0}
		b := mcnsVec3{x1, y0, z0}
		c := mcnsVec3{x1, y1, z1}
		d := mcnsVec3{x0, y1, z1}
		// Check cross(b-a, c-a) against norm: (x1-x0,0,0) x (0,dy,dz) = (0, -(x1-x0)*dz, (x1-x0)*dy)
		// Wait: cross((1,0,0), (0,dy,dz)) = (0, -dz, dy) -> (ny=-dz, nz=dy).
		// Wait! Let's compute exact cross product of (b-a) and (c-a):
		// b-a = (dx, 0, 0), c-a = (dx, dy, dz) -> cross = (0, -dx*dz, dx*dy).
		// Our outward normal is (0, -dz/L, dy/L) if (z, y) is right-handed?
		// Let's test with a unit square in (z,y): (0,0)->(1,0)->(1,1)->(0,1).
		// Edge 0: (0,0)->(1,0), dz=1, dy=0. Bottom edge outward normal should be (0, -1, 0).
		// (0, -dz, dy) = (0, -1, 0)! Correct!
		norm = mcnsVec3{0, -dz / segLen, dy / segLen}
		mcnsAddQuad(m, a, b, c, d, norm, 0, 0, 1, 1)
	}

	// +X cap (fan from centroid) and -X cap.
	cz, cy := 0.0, 0.0
	for _, p := range pts {
		cz += p[0]
		cy += p[1]
	}
	cz /= float64(n)
	cy /= float64(n)

	// +X cap: looking from +X toward -X, +Z is left and +Y is up, so CCW in (z,y) is CW from +X.
	// Reverse winding for +X normal!
	cPos := m.AddVertex(x1, cy, cz, 1, 0, 0, (cz-minZ)/dzSpan, (cy-minY)/dySpan)
	ringPos := make([]uint32, n)
	for i, p := range pts {
		ringPos[i] = m.AddVertex(x1, p[1], p[0], 1, 0, 0, (p[0]-minZ)/dzSpan, (p[1]-minY)/dySpan)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.AddTri(cPos, ringPos[j], ringPos[i])
	}

	// -X cap: normal (-1, 0, 0).
	cNeg := m.AddVertex(x0, cy, cz, -1, 0, 0, (cz-minZ)/dzSpan, (cy-minY)/dySpan)
	ringNeg := make([]uint32, n)
	for i, p := range pts {
		ringNeg[i] = m.AddVertex(x0, p[1], p[0], -1, 0, 0, (p[0]-minZ)/dzSpan, (p[1]-minY)/dySpan)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.AddTri(cNeg, ringNeg[i], ringNeg[j])
	}
}

// mcnsAddCylinder adds a frustum/cylinder along p0 -> p1 with outward normals and UVs.
func mcnsAddCylinder(m *mcnsSubmesh, p0, p1 mcnsVec3, r0, r1 float64, sides int, flatSides, capStart, capEnd bool) {
	axis := mcnsSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mcnsOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mcnsVec3, rad, angle float64) mcnsVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcnsAdd(base, mcnsAdd(mcnsScale(uAxis, rad*c), mcnsScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcnsVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcnsAdd(mcnsScale(uAxis, c), mcnsScale(vAxis, s))
		return mcnsUnit(mcnsAdd(mcnsScale(radDir, nr), mcnsScale(wAxis, nw)))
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
		nStart := mcnsScale(wAxis, -1)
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

// mcnsAddTorusArc builds a torus ring or arc centered at center with normal along axis.
func mcnsAddTorusArc(m *mcnsSubmesh, center, axis mcnsVec3, majorR, minorR, startAngle, sweepAngle float64, majorSegs, minorSegs int) {
	if majorSegs < 4 || minorSegs < 4 || majorR <= 0 || minorR <= 0 || math.Abs(sweepAngle) < 1e-6 {
		return
	}
	uAxis, vAxis, wAxis := mcnsOrthoBasis(axis)
	ringPtNorm := func(a, b float64) (mcnsVec3, mcnsVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mcnsAdd(mcnsScale(uAxis, ca), mcnsScale(vAxis, sa))
		n := mcnsUnit(mcnsAdd(mcnsScale(radDir, cb), mcnsScale(wAxis, sb)))
		p := mcnsAdd(center, mcnsAdd(mcnsScale(radDir, majorR+minorR*cb), mcnsScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := startAngle + sweepAngle*float64(i)/float64(majorSegs)
		a1 := startAngle + sweepAngle*float64(i+1)/float64(majorSegs)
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

// mcnsAddDome builds a hemispherical dome centered at base, bulging along axis (+forward) with radii (rx, ry, rz).
func mcnsAddDome(m *mcnsSubmesh, base, right, up, forward mcnsVec3, rx, ry, rz float64, segs, rings int) {
	if segs < 6 || rings < 2 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	evalPtNorm := func(phi, theta float64) (mcnsVec3, mcnsVec3) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		lx, ly, lz := rx*sp*ct, ry*sp*st, rz*cp
		p := mcnsAdd(base, mcnsAdd(mcnsScale(right, lx), mcnsAdd(mcnsScale(up, ly), mcnsScale(forward, lz))))
		nx, ny, nz := sp*ct/rx, sp*st/ry, cp/rz
		n := mcnsUnit(mcnsAdd(mcnsScale(right, nx), mcnsAdd(mcnsScale(up, ny), mcnsScale(forward, nz))))
		return p, n
	}

	for r := 0; r < rings; r++ {
		phi0 := (math.Pi * 0.5) * float64(r) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00, n00 := evalPtNorm(phi0, t0)
			p10, n10 := evalPtNorm(phi1, t0)
			p11, n11 := evalPtNorm(phi1, t1)
			p01, n01 := evalPtNorm(phi0, t1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u0, v1)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u1, v0)

			if r > 0 {
				m.AddTri(va, vb, vc)
				m.AddTri(va, vc, vd)
			} else {
				m.AddTri(va, vb, vc)
			}
		}
	}
}

// mcnsAddFramedScreen builds a monitor/holo-screen panel with bezel, dark glass, and emissive screen face.
func mcnsAddFramedScreen(b *mcnsBuckets, center, right, up, forward mcnsVec3, sw, sh, depth, bezel float64) {
	// Outer housing.
	mcnsAddOrientedBox(b.chassis, center, right, up, forward, sw, sh, depth)
	// Metallic inner trim frame (4 bars around perimeter).
	innerW := math.Max(sw-2*bezel, sw*0.5)
	innerH := math.Max(sh-2*bezel, sh*0.5)
	frontOff := depth*0.5 + bezel*0.18
	barD := bezel * 0.45
	mcnsAddOrientedBox(b.trim, mcnsAdd(center, mcnsAdd(mcnsScale(up, sh*0.5-bezel*0.5), mcnsScale(forward, frontOff))), right, up, forward, sw*0.98, bezel, barD)
	mcnsAddOrientedBox(b.trim, mcnsAdd(center, mcnsAdd(mcnsScale(up, -(sh*0.5-bezel*0.5)), mcnsScale(forward, frontOff))), right, up, forward, sw*0.98, bezel, barD)
	mcnsAddOrientedBox(b.trim, mcnsAdd(center, mcnsAdd(mcnsScale(right, sw*0.5-bezel*0.5), mcnsScale(forward, frontOff))), right, up, forward, bezel, innerH, barD)
	mcnsAddOrientedBox(b.trim, mcnsAdd(center, mcnsAdd(mcnsScale(right, -(sw*0.5-bezel*0.5)), mcnsScale(forward, frontOff))), right, up, forward, bezel, innerH, barD)

	// Dark glossy glass plate.
	mcnsAddOrientedBox(b.glass, mcnsAdd(center, mcnsScale(forward, depth*0.5+bezel*0.04)), right, up, forward, innerW*1.01, innerH*1.01, bezel*0.14)
	// Emissive active screen inset.
	mcnsAddOrientedBox(b.screen, mcnsAdd(center, mcnsScale(forward, depth*0.5+bezel*0.12)), right, up, forward, innerW*0.92, innerH*0.90, bezel*0.06)
}

// mcnsAddDialGauge builds a circular analog dial gauge with bezel, glass face, backlit dial, and rotated needle.
func mcnsAddDialGauge(b *mcnsBuckets, center, right, up, forward mcnsVec3, radius, depth float64, needleAngle float64, segs int) {
	gSegs := segs
	if gSegs > 24 {
		gSegs = 24
	}
	if gSegs < 10 {
		gSegs = 10
	}
	// Outer cylindrical housing + bezel ring.
	pBack := center
	pFront := mcnsAdd(center, mcnsScale(forward, depth))
	mcnsAddCylinder(b.trim, pBack, pFront, radius*1.04, radius, gSegs, false, false, false)
	mcnsAddTorusArc(b.trim, pFront, forward, radius*0.96, radius*0.11, 0, 2*math.Pi, gSegs, 6)

	// Glowing backlit dial face.
	pDial0 := mcnsAdd(center, mcnsScale(forward, depth*0.35))
	pDial1 := mcnsAdd(center, mcnsScale(forward, depth*0.55))
	mcnsAddCylinder(b.screen, pDial0, pDial1, radius*0.86, radius*0.86, gSegs, false, false, true)

	// Metallic needle pointing at needleAngle in (right, up) plane.
	c, s := math.Cos(needleAngle), math.Sin(needleAngle)
	needleDir := mcnsAdd(mcnsScale(right, c), mcnsScale(up, s))
	needlePerp := mcnsAdd(mcnsScale(right, -s), mcnsScale(up, c))
	pNeedleCenter := mcnsAdd(center, mcnsScale(forward, depth*0.64))
	mcnsAddCylinder(b.trim, pDial1, mcnsAdd(pNeedleCenter, mcnsScale(forward, depth*0.14)), radius*0.12, radius*0.10, 8, false, false, true)
	mcnsAddOrientedBox(b.trim,
		mcnsAdd(pNeedleCenter, mcnsScale(needleDir, radius*0.26)),
		needleDir, needlePerp, forward,
		radius*0.64, radius*0.075, depth*0.08)

	// Dark glossy glass lens slightly recessed inside bezel.
	pGlass0 := mcnsAdd(center, mcnsScale(forward, depth*0.76))
	pGlass1 := mcnsAdd(center, mcnsScale(forward, depth*0.86))
	mcnsAddCylinder(b.glass, pGlass0, pGlass1, radius*0.90, radius*0.90, gSegs, false, false, true)
}

// mcnsAddFaderSlot builds a recessed vertical fader track with metallic slider cap and LED indicator.
func mcnsAddFaderSlot(b *mcnsBuckets, center, right, up, forward mcnsVec3, trackLen, slotW, posNorm float64, ledOnA bool) {
	// Dark recessed slot.
	mcnsAddOrientedBox(b.glass, mcnsAdd(center, mcnsScale(forward, slotW*0.15)), right, up, forward, slotW*0.38, trackLen, slotW*0.30)
	// Brushed track border rails.
	mcnsAddOrientedBox(b.trim, mcnsAdd(center, mcnsAdd(mcnsScale(right, slotW*0.34), mcnsScale(forward, slotW*0.18))), right, up, forward, slotW*0.14, trackLen*1.02, slotW*0.26)
	mcnsAddOrientedBox(b.trim, mcnsAdd(center, mcnsAdd(mcnsScale(right, -slotW*0.34), mcnsScale(forward, slotW*0.18))), right, up, forward, slotW*0.14, trackLen*1.02, slotW*0.26)

	// Slider stem and sculpted fader cap.
	offset := (posNorm - 0.5) * trackLen * 0.78
	knobBase := mcnsAdd(center, mcnsAdd(mcnsScale(up, offset), mcnsScale(forward, slotW*0.55)))
	mcnsAddOrientedBox(b.trim, knobBase, right, up, forward, slotW*0.32, slotW*0.26, slotW*0.75)
	knobCap := mcnsAdd(knobBase, mcnsScale(forward, slotW*0.52))
	mcnsAddOrientedBox(b.trim, knobCap, right, up, forward, slotW*1.05, slotW*0.62, slotW*0.48)
	// Center indicator stripe on fader cap.
	ledSub := b.ledB
	if ledOnA {
		ledSub = b.ledA
	}
	mcnsAddOrientedBox(ledSub, mcnsAdd(knobCap, mcnsScale(forward, slotW*0.25)), right, up, forward, slotW*0.86, slotW*0.12, slotW*0.08)
}

// mcnsBuildBridge constructs a curved sci-fi starship command helm console with angled dual/multi
// holographic touchscreens, LCARS-style illuminated button grids, throttle/joystick levers,
// status bars, and an armored pedestal base.
func mcnsBuildBridge(cfg mcnsNormalizedOpts, rng *mcnsRNG, b *mcnsBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// 1. Armored pedestal base grounded at Y = 0.
	baseH := H * 0.08
	mcnsAddBox(b.chassis, 0, baseH*0.5, -D*0.04, W*0.56, baseH, D*0.56)
	mcnsAddBox(b.trim, 0, baseH*0.92, -D*0.04, W*0.58, baseH*0.18, D*0.58)
	// Glowing under-plinth accent strip.
	mcnsAddBox(b.ledB, 0, baseH*0.45, D*0.245, W*0.44, baseH*0.26, D*0.018)

	// Tapered central pedestal column and side armored struts.
	colY0 := baseH
	colY1 := H * 0.54
	mcnsAddWedgeX(b.chassis, -W*0.20, W*0.20, [][2]float64{
		{-D * 0.28, colY0},
		{D * 0.16, colY0},
		{D * 0.06, colY1},
		{-D * 0.24, colY1},
	})
	for _, sign := range []float64{-1, 1} {
		x0 := sign * W * 0.24
		x1 := sign * W * 0.30
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		mcnsAddWedgeX(b.trim, x0, x1, [][2]float64{
			{-D * 0.22, colY0},
			{D * 0.12, colY0},
			{D * 0.04, colY1 * 0.96},
			{-D * 0.18, colY1 * 0.96},
		})
	}

	// 2. Curved 3-segment wrap-around helm deck (center + canted left/right wings).
	deskY := H * 0.56
	deskThick := H * 0.11
	deskD := D * 0.54
	centerW := W * 0.44
	wingW := W * 0.31
	wingYaw := 0.30 // ~17 degrees curved toward operator (+Z)
	deskPitch := 0.22

	type deckSeg struct {
		center  mcnsVec3
		right   mcnsVec3
		up      mcnsVec3
		forward mcnsVec3
		w       float64
	}
	deckSegs := make([]deckSeg, 3)

	// Center segment.
	rC, uC, fC := mcnsBasisFromYawPitch(0, deskPitch)
	deckSegs[1] = deckSeg{
		center:  mcnsVec3{0, deskY, -D * 0.04},
		right:   rC,
		up:      uC,
		forward: fC,
		w:       centerW,
	}
	// Left (-X) and Right (+X) wings canted forward toward +Z.
	for idx, sign := range []float64{-1, 1} {
		yaw := -sign * wingYaw
		rW, uW, fW := mcnsBasisFromYawPitch(yaw, deskPitch)
		cx := sign * (centerW*0.48 + wingW*0.46*math.Cos(wingYaw))
		cz := -D*0.04 + wingW*0.46*math.Sin(wingYaw)
		segIdx := 0
		if idx == 1 {
			segIdx = 2
		}
		deckSegs[segIdx] = deckSeg{
			center:  mcnsVec3{cx, deskY, cz},
			right:   rW,
			up:      uW,
			forward: fW,
			w:       wingW,
		}
	}

	for _, ds := range deckSegs {
		// Main armored slab.
		mcnsAddOrientedBox(b.chassis, ds.center, ds.right, ds.up, ds.forward, ds.w, deskThick, deskD)
		// Front brushed trim lip.
		lipPos := mcnsAdd(ds.center, mcnsAdd(mcnsScale(ds.forward, deskD*0.50), mcnsScale(ds.up, deskThick*0.18)))
		mcnsAddOrientedBox(b.trim, lipPos, ds.right, ds.up, ds.forward, ds.w*1.01, deskThick*0.40, D*0.03)
		// Dark glass touch surface inset on top of desk.
		topGlass := mcnsAdd(ds.center, mcnsScale(ds.up, deskThick*0.51))
		mcnsAddOrientedBox(b.glass, topGlass, ds.right, ds.up, ds.forward, ds.w*0.88, deskThick*0.06, deskD*0.76)
		// Illuminated LCARS status bar along rear lip of each segment.
		barPos := mcnsAdd(ds.center, mcnsAdd(mcnsScale(ds.forward, -deskD*0.40), mcnsScale(ds.up, deskThick*0.56)))
		mcnsAddOrientedBox(b.ledA, barPos, ds.right, ds.up, ds.forward, ds.w*0.74, deskThick*0.10, deskD*0.07)
	}

	// 3. Angled holographic touchscreens mounted along the upper rear arc.
	if cfg.screens > 0 {
		scrCount := cfg.screens
		arcSpan := math.Min(0.56, 0.16*float64(scrCount-1))
		scrW := math.Min(W*0.36, (W*0.82)/float64(scrCount)*0.86)
		scrH := H * 0.34
		scrD := D * 0.045
		scrY := H - scrH*0.52
		for i := 0; i < scrCount; i++ {
			t := 0.5
			if scrCount > 1 {
				t = float64(i) / float64(scrCount-1)
			}
			yaw := (0.5 - t) * arcSpan
			px := (t - 0.5) * (W * 0.72 * math.Min(1.0, float64(scrCount)/2.2))
			pz := -D*0.26 + math.Abs(t-0.5)*D*0.14
			rS, uS, fS := mcnsBasisFromYawPitch(yaw, -0.24)
			scrCenter := mcnsVec3{px, scrY, pz}

			// Support strut from desk to screen.
			strutP0 := mcnsVec3{px, deskY + deskThick*0.2, pz - D*0.03}
			strutP1 := mcnsAdd(scrCenter, mcnsScale(uS, -scrH*0.42))
			mcnsAddCylinder(b.trim, strutP0, strutP1, W*0.018, W*0.014, 10, false, true, true)

			mcnsAddFramedScreen(b, scrCenter, rS, uS, fS, scrW, scrH, scrD, math.Min(scrW, scrH)*0.055)

			// Holographic top projector light bar.
			holoBar := mcnsAdd(scrCenter, mcnsAdd(mcnsScale(uS, scrH*0.54), mcnsScale(fS, scrD*0.4)))
			mcnsAddOrientedBox(b.ledB, holoBar, rS, uS, fS, scrW*0.52, H*0.014, scrD*0.45)
		}
	}

	// 4. Illuminated LCARS-style button grids distributed across the 3 curved desk segments.
	if cfg.buttons > 0 {
		perSeg := (cfg.buttons + 2) / 3
		placed := 0
		for si, ds := range deckSegs {
			segCount := perSeg
			if placed+segCount > cfg.buttons {
				segCount = cfg.buttons - placed
			}
			if segCount <= 0 {
				continue
			}
			cols := int(math.Ceil(math.Sqrt(float64(segCount) * 1.6)))
			if cols < 2 {
				cols = 2
			}
			rows := (segCount + cols - 1) / cols
			gridW := ds.w * 0.68
			gridD := deskD * 0.44
			if si == 1 && cfg.faders > 0 {
				// Leave room on center segment for throttles/joystick.
				gridW = ds.w * 0.56
				gridD = deskD * 0.32
			}
			cellW := gridW / float64(cols)
			cellD := gridD / float64(math.Max(float64(rows), 1))
			for idx := 0; idx < segCount; idx++ {
				r := idx / cols
				c := idx % cols
				lx := (float64(c)+0.5)*cellW - gridW*0.5
				lz := (float64(r)+0.5)*cellD - gridD*0.5 - deskD*0.06
				pos := mcnsAdd(ds.center, mcnsAdd(mcnsScale(ds.right, lx), mcnsAdd(mcnsScale(ds.forward, lz), mcnsScale(ds.up, deskThick*0.56))))
				target := b.ledA
				if (idx+si+int(rng.NextUint64()%3))%2 == 0 {
					target = b.ledB
				}
				// Vary button aspect slightly for LCARS pill look.
				bw := cellW * (0.68 + 0.14*rng.Float64())
				bd := cellD * 0.58
				mcnsAddOrientedBox(target, pos, ds.right, ds.up, ds.forward, bw, H*0.012, bd)
			}
			placed += segCount
		}
	}

	// 5. Throttle levers and central helm joystick.
	if cfg.faders > 0 {
		ds := deckSegs[1]
		leverCount := cfg.faders
		if leverCount > 4 {
			leverCount = 4
		}
		// Twin / quad throttle levers on left & right of center segment.
		for i := 0; i < leverCount; i++ {
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			rank := float64(i / 2)
			lx := side * (ds.w*0.26 + rank*W*0.036)
			lz := deskD * 0.16
			slotCenter := mcnsAdd(ds.center, mcnsAdd(mcnsScale(ds.right, lx), mcnsAdd(mcnsScale(ds.forward, lz), mcnsScale(ds.up, deskThick*0.53))))
			// Slotted track.
			mcnsAddOrientedBox(b.glass, slotCenter, ds.right, ds.up, ds.forward, W*0.014, H*0.010, deskD*0.24)
			tilt := -0.25 + 0.55*rng.Float64()
			shaftDir := mcnsUnit(mcnsAdd(ds.up, mcnsScale(ds.forward, tilt)))
			p0 := slotCenter
			p1 := mcnsAdd(p0, mcnsScale(shaftDir, H*0.10))
			mcnsAddCylinder(b.trim, p0, p1, W*0.006, W*0.005, 8, false, false, true)
			// T-bar throttle handle.
			mcnsAddOrientedBox(b.trim, p1, ds.right, ds.up, ds.forward, W*0.036, H*0.018, D*0.022)
			mcnsAddOrientedBox(b.ledA, mcnsAdd(p1, mcnsScale(ds.up, H*0.010)), ds.right, ds.up, ds.forward, W*0.026, H*0.005, D*0.010)
		}

		// Central helm joystick with rubberized boot and glowing trigger tip.
		joyBase := mcnsAdd(ds.center, mcnsAdd(mcnsScale(ds.forward, deskD*0.22), mcnsScale(ds.up, deskThick*0.53)))
		joyTop := mcnsAdd(joyBase, mcnsScale(ds.up, H*0.12))
		mcnsAddCylinder(b.chassis, joyBase, mcnsAdd(joyBase, mcnsScale(ds.up, H*0.03)), W*0.036, W*0.018, segs/2+4, false, true, true)
		mcnsAddCylinder(b.trim, mcnsAdd(joyBase, mcnsScale(ds.up, H*0.025)), joyTop, W*0.009, W*0.011, 10, false, false, true)
		mcnsAddDome(b.chassis, joyTop, ds.right, ds.forward, ds.up, W*0.017, W*0.017, H*0.024, 10, 4)
		mcnsAddDome(b.ledB, mcnsAdd(joyTop, mcnsScale(ds.up, H*0.018)), ds.right, ds.forward, ds.up, W*0.008, W*0.008, H*0.008, 8, 3)
	}
}

// mcnsBuildNuclear constructs a retro 1970s industrial slanted steel control desk packed with
// analog circular dial gauges, backlit red/green/amber pushbuttons, toggle switches,
// and a big red emergency SCRAM button.
func mcnsBuildNuclear(cfg mcnsNormalizedOpts, rng *mcnsRNG, b *mcnsBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// 1. Heavy 1970s slanted steel cabinet body grounded at Y = 0.
	// Side profile in (z, y): recessed toe-kick at front (+Z), vertical lower cabinet,
	// sloped control apron, and angled upper gauge turret reaching Y = H.
	poly := [][2]float64{
		{-D * 0.48, 0},
		{D * 0.36, 0},
		{D * 0.36, H * 0.08},
		{D * 0.48, H * 0.08},
		{D * 0.48, H * 0.56},
		{D * 0.04, H * 0.68},
		{-D * 0.16, H * 0.98},
		{-D * 0.48, H * 0.98},
	}
	mcnsAddWedgeX(b.chassis, -W*0.49, W*0.49, poly)

	// Heavy corner steel trim strips and top cornice reaching exact Y = H.
	mcnsAddBox(b.trim, 0, H*0.99, -D*0.32, W*0.99, H*0.02, D*0.34)
	for _, sign := range []float64{-1, 1} {
		mcnsAddBox(b.trim, sign*W*0.492, H*0.32, D*0.04, W*0.016, H*0.50, D*0.86)
	}
	// Front lower access panel doors + ventilation louver slats.
	for _, sign := range []float64{-1, 1} {
		mcnsAddBox(b.trim, sign*W*0.24, H*0.30, D*0.486, W*0.42, H*0.36, D*0.014)
		for l := 0; l < 4; l++ {
			ly := H * (0.18 + float64(l)*0.032)
			mcnsAddBox(b.glass, sign*W*0.24, ly, D*0.494, W*0.30, H*0.012, D*0.008)
		}
	}

	// 2. Upper angled instrument turret: analog circular dial gauges + optional status CRT.
	// Turret face runs from (z=0.04*D, y=0.68*H) to (z=-0.16*D, y=0.98*H).
	turretBot := mcnsVec3{0, H * 0.68, D * 0.04}
	turretTop := mcnsVec3{0, H * 0.98, -D * 0.16}
	turretDir := mcnsUnit(mcnsSub(turretTop, turretBot))
	turretRight := mcnsVec3{1, 0, 0}
	turretFwd := mcnsUnit(mcnsCross(turretRight, turretDir)) // outward +Z/+Y normal
	turretCenter := mcnsScale(mcnsAdd(turretBot, turretTop), 0.5)
	turretH := math.Hypot(turretTop.y-turretBot.y, turretTop.z-turretBot.z)

	// Recessed metallic instrument faceplate.
	mcnsAddOrientedBox(b.trim, mcnsAdd(turretCenter, mcnsScale(turretFwd, D*0.008)), turretRight, turretDir, turretFwd, W*0.92, turretH*0.88, D*0.016)

	// Circular analog dial gauges.
	dialCount := 4
	if cfg.screens > 0 {
		dialCount = cfg.screens*2 + 2
		if dialCount > 10 {
			dialCount = 10
		}
	}
	dialSpanW := W * 0.84
	dialR := math.Min(turretH*0.30, (dialSpanW/float64(dialCount))*0.38)
	for i := 0; i < dialCount; i++ {
		t := 0.5
		if dialCount > 1 {
			t = float64(i) / float64(dialCount-1)
		}
		lx := (t - 0.5) * (dialSpanW - dialR*2.2)
		ly := turretH * 0.06
		gCenter := mcnsAdd(turretCenter, mcnsAdd(mcnsScale(turretRight, lx), mcnsAdd(mcnsScale(turretDir, ly), mcnsScale(turretFwd, D*0.016))))
		needleAngle := -0.4*math.Pi + rng.Float64()*1.4*math.Pi
		mcnsAddDialGauge(b, gCenter, turretRight, turretDir, turretFwd, dialR, D*0.036, needleAngle, segs)

		// Indicator warning lamp beneath each dial.
		lampPos := mcnsAdd(gCenter, mcnsAdd(mcnsScale(turretDir, -dialR*1.32), mcnsScale(turretFwd, D*0.010)))
		lampSub := b.ledB
		if i%3 == 0 {
			lampSub = b.ledA
		}
		mcnsAddCylinder(lampSub, lampPos, mcnsAdd(lampPos, mcnsScale(turretFwd, D*0.018)), dialR*0.20, dialR*0.16, 10, false, false, true)
	}

	// 3. Sloped control apron: runs from (z=0.48*D, y=0.56*H) to (z=0.04*D, y=0.68*H).
	apronFront := mcnsVec3{0, H * 0.56, D * 0.48}
	apronBack := mcnsVec3{0, H * 0.68, D * 0.04}
	apronUp := mcnsUnit(mcnsSub(apronBack, apronFront))
	apronRight := mcnsVec3{1, 0, 0}
	apronFwd := mcnsUnit(mcnsCross(apronRight, apronUp)) // outward upward-front normal
	apronCenter := mcnsScale(mcnsAdd(apronFront, apronBack), 0.5)
	apronLen := math.Hypot(apronBack.y-apronFront.y, apronBack.z-apronFront.z)

	// Backlit red/green/amber pushbuttons in left and center zones.
	if cfg.buttons > 0 {
		cols := int(math.Ceil(math.Sqrt(float64(cfg.buttons) * 1.8)))
		if cols < 3 {
			cols = 3
		}
		rows := (cfg.buttons + cols - 1) / cols
		gridW := W * 0.58
		gridH := apronLen * 0.68
		cellW := gridW / float64(cols)
		cellH := gridH / float64(math.Max(float64(rows), 1))
		btnSize := math.Min(cellW, cellH) * 0.62

		for i := 0; i < cfg.buttons; i++ {
			r := i / cols
			c := i % cols
			lx := -W*0.14 + (float64(c)+0.5)*cellW - gridW*0.5
			ly := (float64(r)+0.5)*cellH - gridH*0.5
			base := mcnsAdd(apronCenter, mcnsAdd(mcnsScale(apronRight, lx), mcnsAdd(mcnsScale(apronUp, ly), mcnsScale(apronFwd, D*0.008))))
			// Metallic bezel collar.
			mcnsAddOrientedBox(b.trim, base, apronRight, apronUp, apronFwd, btnSize*1.16, btnSize*1.16, D*0.012)
			// Backlit square cap.
			capSub := b.ledB
			if (i+int(rng.NextUint64()%4))%3 == 0 {
				capSub = b.ledA
			}
			mcnsAddOrientedBox(capSub, mcnsAdd(base, mcnsScale(apronFwd, D*0.012)), apronRight, apronUp, apronFwd, btnSize*0.92, btnSize*0.92, D*0.014)
		}
	}

	// Toggle switches and control-rod levers.
	if cfg.faders > 0 {
		swCount := cfg.faders
		if swCount > 12 {
			swCount = 12
		}
		swSpan := W * 0.24
		for i := 0; i < swCount; i++ {
			t := 0.5
			if swCount > 1 {
				t = float64(i) / float64(swCount-1)
			}
			lx := W*0.24 + (t-0.5)*swSpan
			ly := apronLen * 0.22
			base := mcnsAdd(apronCenter, mcnsAdd(mcnsScale(apronRight, lx), mcnsAdd(mcnsScale(apronUp, ly), mcnsScale(apronFwd, D*0.006))))
			mcnsAddCylinder(b.trim, base, mcnsAdd(base, mcnsScale(apronFwd, D*0.014)), W*0.008, W*0.007, 8, true, false, true)
			flip := -0.45
			if rng.Float64() > 0.5 {
				flip = 0.45
			}
			batDir := mcnsUnit(mcnsAdd(apronFwd, mcnsScale(apronUp, flip)))
			mcnsAddCylinder(b.trim, mcnsAdd(base, mcnsScale(apronFwd, D*0.012)), mcnsAdd(base, mcnsScale(batDir, D*0.052)), W*0.0032, W*0.0050, 8, false, false, true)
		}
	}

	// 4. Big Red Emergency SCRAM Button on front-right of apron.
	scramBase := mcnsAdd(apronCenter, mcnsAdd(mcnsScale(apronRight, W*0.32), mcnsAdd(mcnsScale(apronUp, -apronLen*0.18), mcnsScale(apronFwd, D*0.006))))
	scramR := math.Min(W*0.055, apronLen*0.20)
	// Protective metallic guard collar.
	mcnsAddCylinder(b.trim, scramBase, mcnsAdd(scramBase, mcnsScale(apronFwd, D*0.032)), scramR*1.28, scramR*1.22, segs, false, false, true)
	// Plunger stem.
	mcnsAddCylinder(b.trim, scramBase, mcnsAdd(scramBase, mcnsScale(apronFwd, D*0.050)), scramR*0.48, scramR*0.48, segs/2+4, false, false, true)
	// Glowing red mushroom dome cap.
	mcnsAddDome(b.ledA, mcnsAdd(scramBase, mcnsScale(apronFwd, D*0.044)), apronRight, apronUp, apronFwd, scramR*1.02, scramR*1.02, D*0.038, segs, 6)
}

// mcnsBuildStudio constructs a wide professional recording-studio analog mixing board with
// vertical fader sliders, rotary EQ knob banks, glowing VU meter bridge, and padded armrest.
func mcnsBuildStudio(cfg mcnsNormalizedOpts, rng *mcnsRNG, b *mcnsBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// 1. Twin side leg frames and lower crossbar grounded at Y = 0.
	legY := H * 0.56
	for _, sign := range []float64{-1, 1} {
		lx := sign * W * 0.44
		// Front & rear angled steel legs.
		mcnsAddBox(b.chassis, lx, legY*0.5, D*0.28, W*0.045, legY, D*0.065)
		mcnsAddBox(b.chassis, lx, legY*0.5, -D*0.30, W*0.045, legY, D*0.065)
		// Floor runner foot.
		mcnsAddBox(b.trim, lx, H*0.02, -D*0.01, W*0.055, H*0.04, D*0.72)
	}
	mcnsAddBox(b.trim, 0, H*0.24, -D*0.18, W*0.86, H*0.04, D*0.05)

	// 2. Main mixing console body (sloped deck + raised rear VU meter bridge).
	poly := [][2]float64{
		{-D * 0.46, H * 0.52},
		{D * 0.42, H * 0.52},
		{D * 0.42, H * 0.62},
		{-D * 0.22, H * 0.78},
		{-D * 0.26, H * 0.99},
		{-D * 0.46, H * 0.99},
	}
	mcnsAddWedgeX(b.chassis, -W*0.49, W*0.49, poly)

	// Side cheek plates in brushed trim.
	for _, sign := range []float64{-1, 1} {
		x0 := sign * W * 0.49
		x1 := sign * W * 0.50
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		mcnsAddWedgeX(b.trim, x0, x1, poly)
	}

	// 3. Padded leather/matte bolster armrest along front (+Z) edge.
	armR := H * 0.042
	mcnsAddCylinder(b.chassis,
		mcnsVec3{-W * 0.48, H * 0.615, D * 0.435},
		mcnsVec3{W * 0.48, H * 0.615, D * 0.435},
		armR, armR, segs, false, true, true)
	for _, sign := range []float64{-1, 1} {
		mcnsAddCylinder(b.trim,
			mcnsVec3{sign * W * 0.48, H * 0.615, D * 0.435},
			mcnsVec3{sign * W * 0.496, H * 0.615, D * 0.435},
			armR*1.04, armR*1.04, segs, false, true, true)
	}

	// 4. Sloped mixing surface frame: from (z=0.40*D, y=0.62*H) to (z=-0.22*D, y=0.78*H).
	deckFront := mcnsVec3{0, H * 0.62, D * 0.40}
	deckBack := mcnsVec3{0, H * 0.78, -D * 0.22}
	deckUp := mcnsUnit(mcnsSub(deckBack, deckFront))
	deckRight := mcnsVec3{1, 0, 0}
	deckFwd := mcnsUnit(mcnsCross(deckRight, deckUp))
	deckCenter := mcnsScale(mcnsAdd(deckFront, deckBack), 0.5)
	deckLen := math.Hypot(deckBack.y-deckFront.y, deckBack.z-deckFront.z)

	// Vertical fader channels along lower half of mixing deck.
	faderCount := cfg.faders
	if faderCount > 0 {
		usableW := W * 0.88
		chStep := usableW / float64(faderCount)
		slotW := math.Min(chStep*0.42, W*0.032)
		trackLen := deckLen * 0.34
		for i := 0; i < faderCount; i++ {
			lx := -usableW*0.5 + (float64(i)+0.5)*chStep
			fCenter := mcnsAdd(deckCenter, mcnsAdd(mcnsScale(deckRight, lx), mcnsAdd(mcnsScale(deckUp, -deckLen*0.24), mcnsScale(deckFwd, D*0.004))))
			posNorm := 0.15 + 0.72*rng.Float64()
			mcnsAddFaderSlot(b, fCenter, deckRight, deckUp, deckFwd, trackLen, slotW, posNorm, i%4 == 0)

			// Mute / Solo backlit buttons right above each fader.
			for j := 0; j < 2; j++ {
				bx := lx + (float64(j)-0.5)*slotW*0.72
				by := -deckLen * 0.02
				bPos := mcnsAdd(deckCenter, mcnsAdd(mcnsScale(deckRight, bx), mcnsAdd(mcnsScale(deckUp, by), mcnsScale(deckFwd, D*0.010))))
				bSub := b.ledB
				if j == 0 {
					bSub = b.ledA
				}
				mcnsAddOrientedBox(bSub, bPos, deckRight, deckUp, deckFwd, slotW*0.46, slotW*0.36, D*0.010)
			}
		}
	}

	// Rotary EQ / Aux / Pan knob banks across upper half of mixing deck.
	if cfg.buttons > 0 {
		cols := faderCount
		if cols < 4 {
			cols = 8
		}
		if cols > 16 {
			cols = 16
		}
		rows := (cfg.buttons + cols - 1) / cols
		if rows > 6 {
			rows = 6
		}
		usableW := W * 0.88
		gridH := deckLen * 0.42
		cellW := usableW / float64(cols)
		cellH := gridH / float64(math.Max(float64(rows), 1))
		knobR := math.Min(cellW, cellH) * 0.28
		knobH := D * 0.022
		knobSegs := 10
		if segs >= 24 {
			knobSegs = 12
		}

		placed := 0
		for r := 0; r < rows && placed < cfg.buttons; r++ {
			for c := 0; c < cols && placed < cfg.buttons; c++ {
				lx := -usableW*0.5 + (float64(c)+0.5)*cellW
				ly := deckLen*0.06 + (float64(r)+0.5)*cellH
				kBase := mcnsAdd(deckCenter, mcnsAdd(mcnsScale(deckRight, lx), mcnsAdd(mcnsScale(deckUp, ly), mcnsScale(deckFwd, D*0.004))))
				kTop := mcnsAdd(kBase, mcnsScale(deckFwd, knobH))
				mcnsAddCylinder(b.trim, kBase, kTop, knobR, knobR*0.86, knobSegs, false, false, true)
				// Colored cap dot on top row.
				if r == 0 || r == rows-1 {
					dotSub := b.ledB
					if r == 0 {
						dotSub = b.ledA
					}
					mcnsAddCylinder(dotSub, kTop, mcnsAdd(kTop, mcnsScale(deckFwd, D*0.004)), knobR*0.45, knobR*0.42, 8, false, false, true)
				}
				placed++
			}
		}
	}

	// 5. Glowing VU meter bridge along rear top edge.
	vuBot := mcnsVec3{0, H * 0.78, -D * 0.22}
	vuTop := mcnsVec3{0, H * 0.99, -D * 0.26}
	vuUp := mcnsUnit(mcnsSub(vuTop, vuBot))
	vuRight := mcnsVec3{1, 0, 0}
	vuFwd := mcnsUnit(mcnsCross(vuRight, vuUp))
	vuCenter := mcnsScale(mcnsAdd(vuBot, vuTop), 0.5)
	vuH := math.Hypot(vuTop.y-vuBot.y, vuTop.z-vuBot.z)

	vuCount := cfg.screens * 2
	if vuCount < 2 && cfg.screens > 0 {
		vuCount = 2
	}
	if vuCount > 0 {
		bridgeW := W * 0.88
		mStep := bridgeW / float64(vuCount)
		mw := mStep * 0.82
		mh := vuH * 0.62
		for i := 0; i < vuCount; i++ {
			lx := -bridgeW*0.5 + (float64(i)+0.5)*mStep
			mc := mcnsAdd(vuCenter, mcnsAdd(mcnsScale(vuRight, lx), mcnsScale(vuFwd, D*0.012)))
			// Recessed VU meter window.
			mcnsAddOrientedBox(b.trim, mc, vuRight, vuUp, vuFwd, mw*1.04, mh*1.08, D*0.014)
			mcnsAddOrientedBox(b.glass, mcnsAdd(mc, mcnsScale(vuFwd, D*0.006)), vuRight, vuUp, vuFwd, mw*0.94, mh*0.90, D*0.006)
			mcnsAddOrientedBox(b.screen, mcnsAdd(mc, mcnsScale(vuFwd, D*0.009)), vuRight, vuUp, vuFwd, mw*0.86, mh*0.78, D*0.004)
			// VU needle pivoted at bottom center.
			nAngle := 0.30*math.Pi + rng.Float64()*0.40*math.Pi
			nDir := mcnsAdd(mcnsScale(vuRight, math.Cos(nAngle)), mcnsScale(vuUp, math.Sin(nAngle)))
			nPerp := mcnsAdd(mcnsScale(vuRight, -math.Sin(nAngle)), mcnsScale(vuUp, math.Cos(nAngle)))
			nBase := mcnsAdd(mc, mcnsAdd(mcnsScale(vuUp, -mh*0.32), mcnsScale(vuFwd, D*0.013)))
			mcnsAddOrientedBox(b.trim, mcnsAdd(nBase, mcnsScale(nDir, mh*0.28)), nDir, nPerp, vuFwd, mh*0.56, mh*0.04, D*0.004)
		}
	}
	// Peak LED strip along top of meter bridge.
	mcnsAddOrientedBox(b.ledB, mcnsAdd(vuCenter, mcnsAdd(mcnsScale(vuUp, vuH*0.39), mcnsScale(vuFwd, D*0.012))), vuRight, vuUp, vuFwd, W*0.72, vuH*0.06, D*0.010)
	mcnsAddOrientedBox(b.ledA, mcnsAdd(vuCenter, mcnsAdd(mcnsScale(vuRight, W*0.38), mcnsAdd(mcnsScale(vuUp, vuH*0.39), mcnsScale(vuFwd, D*0.012)))), vuRight, vuUp, vuFwd, W*0.10, vuH*0.06, D*0.010)
}

// mcnsBuildRadar constructs a military/ATC operations terminal with twin recessed green-phosphor
// circular radar CRT scopes, keyboard shelf, trackball, and side headset hook.
func mcnsBuildRadar(cfg mcnsNormalizedOpts, rng *mcnsRNG, b *mcnsBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// 1. Ruggedized lower equipment rack cabinet grounded at Y = 0.
	rackH := H * 0.56
	mcnsAddBox(b.chassis, 0, rackH*0.5, -D*0.14, W*0.92, rackH, D*0.64)
	// Base plinth.
	mcnsAddBox(b.trim, 0, H*0.025, -D*0.14, W*0.96, H*0.05, D*0.68)
	// Rack-mount server faceplates and handles on lower front.
	for r := 0; r < 3; r++ {
		ry := H * (0.14 + float64(r)*0.13)
		mcnsAddBox(b.trim, 0, ry, D*0.186, W*0.80, H*0.10, D*0.014)
		for _, sign := range []float64{-1, 1} {
			mcnsAddBox(b.trim, sign*W*0.36, ry, D*0.205, W*0.014, H*0.065, D*0.026)
		}
		// Rack status LEDs.
		mcnsAddBox(b.ledB, -W*0.28, ry, D*0.195, W*0.022, H*0.014, D*0.008)
		mcnsAddBox(b.ledA, -W*0.24, ry, D*0.195, W*0.014, H*0.014, D*0.008)
	}

	// 2. Cantilevered keyboard shelf extending forward (+Z).
	shelfY := H * 0.58
	mcnsAddBox(b.chassis, 0, shelfY, D*0.24, W*0.94, H*0.055, D*0.44)
	mcnsAddBox(b.trim, 0, shelfY+H*0.01, D*0.462, W*0.94, H*0.036, D*0.018)
	// Support gussets under shelf.
	for _, sign := range []float64{-1, 1} {
		x0 := sign * W * 0.42
		x1 := sign * W * 0.45
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		mcnsAddWedgeX(b.trim, x0, x1, [][2]float64{
			{D * 0.18, H * 0.36},
			{D * 0.42, shelfY - H*0.025},
			{D * 0.18, shelfY - H*0.025},
		})
	}

	// 3. Upper hooded radar scope bay reaching Y = H.
	bayY0 := shelfY + H*0.025
	mcnsAddWedgeX(b.chassis, -W*0.47, W*0.47, [][2]float64{
		{-D * 0.46, bayY0},
		{D * 0.12, bayY0},
		{D * 0.02, H},
		{-D * 0.46, H},
	})
	// Top glare-shield canopy visor.
	mcnsAddBox(b.trim, 0, H-H*0.014, D*0.08, W*0.95, H*0.028, D*0.16)

	// 4. Twin (or N) recessed circular green-phosphor radar CRT scopes.
	scopeCount := cfg.screens
	if scopeCount > 0 {
		bayFrontBot := mcnsVec3{0, bayY0, D * 0.12}
		bayFrontTop := mcnsVec3{0, H, D * 0.02}
		bayUp := mcnsUnit(mcnsSub(bayFrontTop, bayFrontBot))
		bayRight := mcnsVec3{1, 0, 0}
		bayFwd := mcnsUnit(mcnsCross(bayRight, bayUp))
		bayCenter := mcnsScale(mcnsAdd(bayFrontBot, bayFrontTop), 0.5)
		bayFaceH := math.Hypot(bayFrontTop.y-bayFrontBot.y, bayFrontTop.z-bayFrontBot.z)

		usableW := W * 0.86
		scopeR := math.Min(bayFaceH*0.38, (usableW/float64(scopeCount))*0.42)
		for i := 0; i < scopeCount; i++ {
			t := 0.5
			if scopeCount > 1 {
				t = float64(i) / float64(scopeCount-1)
			}
			lx := (t - 0.5) * (usableW - scopeR*2.1)
			sc := mcnsAdd(bayCenter, mcnsAdd(mcnsScale(bayRight, lx), mcnsScale(bayFwd, D*0.008)))

			// Deep recessed glare hood ring.
			mcnsAddCylinder(b.chassis, sc, mcnsAdd(sc, mcnsScale(bayFwd, D*0.065)), scopeR*1.08, scopeR*1.04, segs, false, false, false)
			mcnsAddTorusArc(b.trim, mcnsAdd(sc, mcnsScale(bayFwd, D*0.065)), bayFwd, scopeR*1.02, scopeR*0.06, 0, 2*math.Pi, segs, 6)

			// Dark glossy curved CRT glass face.
			mcnsAddDome(b.glass, mcnsAdd(sc, mcnsScale(bayFwd, D*0.012)), bayRight, bayUp, bayFwd, scopeR*0.95, scopeR*0.95, D*0.026, segs, 5)
			// Glowing phosphor radar screen + range ring + rotating sweep line.
			mcnsAddCylinder(b.screen, mcnsAdd(sc, mcnsScale(bayFwd, D*0.014)), mcnsAdd(sc, mcnsScale(bayFwd, D*0.026)), scopeR*0.86, scopeR*0.86, segs, false, false, true)
			sweepAngle := rng.Float64() * 2.0 * math.Pi
			swDir := mcnsAdd(mcnsScale(bayRight, math.Cos(sweepAngle)), mcnsScale(bayUp, math.Sin(sweepAngle)))
			swPerp := mcnsAdd(mcnsScale(bayRight, -math.Sin(sweepAngle)), mcnsScale(bayUp, math.Cos(sweepAngle)))
			mcnsAddOrientedBox(b.ledB, mcnsAdd(sc, mcnsAdd(mcnsScale(swDir, scopeR*0.38), mcnsScale(bayFwd, D*0.030))), swDir, swPerp, bayFwd, scopeR*0.76, scopeR*0.035, D*0.006)
			// Blip dots on scope.
			for blip := 0; blip < 2; blip++ {
				ba := rng.Float64() * 2.0 * math.Pi
				br := scopeR * (0.25 + 0.48*rng.Float64())
				bp := mcnsAdd(sc, mcnsAdd(mcnsScale(bayRight, br*math.Cos(ba)), mcnsAdd(mcnsScale(bayUp, br*math.Sin(ba)), mcnsScale(bayFwd, D*0.031))))
				mcnsAddCylinder(b.ledA, bp, mcnsAdd(bp, mcnsScale(bayFwd, D*0.005)), scopeR*0.045, scopeR*0.045, 8, false, false, true)
			}
		}
	}

	// 5. Keyboard block, illuminated comms keys, trackball, and gain knobs on shelf.
	kbY := shelfY + H*0.034
	mcnsAddBox(b.trim, -W*0.10, kbY, D*0.26, W*0.48, H*0.022, D*0.22)
	if cfg.buttons > 0 {
		cols := int(math.Ceil(math.Sqrt(float64(cfg.buttons) * 2.2)))
		if cols < 4 {
			cols = 4
		}
		rows := (cfg.buttons + cols - 1) / cols
		gridW := W * 0.44
		gridD := D * 0.18
		cellW := gridW / float64(cols)
		cellD := gridD / float64(math.Max(float64(rows), 1))
		for i := 0; i < cfg.buttons; i++ {
			r := i / cols
			c := i % cols
			kx := -W*0.10 + (float64(c)+0.5)*cellW - gridW*0.5
			kz := D*0.26 + (float64(r)+0.5)*cellD - gridD*0.5
			sub := b.chassis
			if i%7 == 0 {
				sub = b.ledB
			} else if i%11 == 0 {
				sub = b.ledA
			}
			mcnsAddBox(sub, kx, kbY+H*0.016, kz, cellW*0.76, H*0.012, cellD*0.72)
		}
	}

	// Recessed ATC trackball on right of shelf.
	tbCenter := mcnsVec3{W * 0.28, shelfY + H*0.030, D * 0.26}
	tbR := math.Min(W*0.042, D*0.065)
	mcnsAddCylinder(b.trim, mcnsVec3{tbCenter.x, shelfY + H*0.025, tbCenter.z}, mcnsVec3{tbCenter.x, shelfY + H*0.040, tbCenter.z}, tbR*1.22, tbR*1.16, segs, false, false, true)
	mcnsAddDome(b.trim, tbCenter, mcnsVec3{1, 0, 0}, mcnsVec3{0, 0, -1}, mcnsVec3{0, 1, 0}, tbR, tbR, tbR*0.85, segs, 6)

	// Rotary range/gain knobs along rear of shelf.
	if cfg.faders > 0 {
		kCount := cfg.faders
		if kCount > 8 {
			kCount = 8
		}
		for i := 0; i < kCount; i++ {
			t := 0.5
			if kCount > 1 {
				t = float64(i) / float64(kCount-1)
			}
			kx := W*0.18 + (t-0.5)*W*0.26
			kz := D * 0.12
			mcnsAddCylinder(b.trim, mcnsVec3{kx, shelfY + H*0.026, kz}, mcnsVec3{kx, shelfY + H*0.052, kz}, W*0.011, W*0.009, 10, false, false, true)
		}
	}

	// 6. Side headset hook mounted on right edge (+X) of desk.
	hookAnchor := mcnsVec3{W * 0.47, shelfY - H*0.01, D * 0.28}
	mcnsAddBox(b.trim, hookAnchor.x+W*0.012, hookAnchor.y, hookAnchor.z, W*0.024, H*0.045, D*0.04)
	mcnsAddTorusArc(b.trim,
		mcnsVec3{hookAnchor.x + W*0.040, hookAnchor.y - H*0.028, hookAnchor.z},
		mcnsVec3{0, 0, 1},
		W*0.026, W*0.006, math.Pi, math.Pi*1.15, 10, 6)
}

// mcnsBuildRetro constructs a chunky beige 1980s mainframe operator terminal with curved CRT
// monitor, mechanical keyboard, floppy/tape drive bay, and glowing amber/green screen.
func mcnsBuildRetro(cfg mcnsNormalizedOpts, rng *mcnsRNG, b *mcnsBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// 1. Chunky 1980s workstation desk & integrated side mainframe/drive tower grounded at Y = 0.
	deskY := H * 0.54
	deskThick := H * 0.055
	// Desktop slab.
	mcnsAddBox(b.chassis, 0, deskY, 0, W*0.98, deskThick, D*0.92)
	mcnsAddBox(b.trim, 0, deskY-deskThick*0.42, D*0.455, W*0.98, deskThick*0.20, D*0.016)
	// Left support leg panel.
	mcnsAddBox(b.chassis, -W*0.45, deskY*0.5, 0, W*0.06, deskY, D*0.84)
	// Right integrated 1980s mainframe/floppy pedestal bay.
	bayW := W * 0.28
	mcnsAddBox(b.chassis, W*0.33, deskY*0.5, -D*0.02, bayW, deskY, D*0.84)
	// Dual 5.25" floppy / tape drive bays on front of pedestal.
	for dIdx := 0; dIdx < 2; dIdx++ {
		dy := deskY * (0.76 - float64(dIdx)*0.22)
		mcnsAddBox(b.trim, W*0.33, dy, D*0.405, bayW*0.78, H*0.075, D*0.016)
		// Horizontal disk slot.
		mcnsAddBox(b.glass, W*0.33, dy+H*0.006, D*0.415, bayW*0.64, H*0.012, D*0.008)
		// Latch lever and activity LED.
		mcnsAddBox(b.trim, W*0.33+bayW*0.24, dy-H*0.014, D*0.418, bayW*0.14, H*0.018, D*0.014)
		ledSub := b.ledA
		if dIdx == 1 {
			ledSub = b.ledB
		}
		mcnsAddBox(ledSub, W*0.33-bayW*0.28, dy-H*0.018, D*0.416, bayW*0.08, H*0.012, D*0.008)
	}
	// Rear modesty panel.
	mcnsAddBox(b.chassis, -W*0.10, deskY*0.56, -D*0.38, W*0.66, deskY*0.68, D*0.04)

	// 2. Chunky curved CRT monitor(s) sitting on monitor riser reaching Y = H.
	crtCount := cfg.screens
	if crtCount > 0 {
		riserY := deskY + deskThick*0.5
		crtBaseY := riserY + H*0.045
		crtH := H - crtBaseY
		usableW := W * 0.86
		crtW := math.Min(W*0.44, (usableW/float64(crtCount))*0.88)
		crtD := D * 0.44

		for i := 0; i < crtCount; i++ {
			t := 0.5
			if crtCount > 1 {
				t = float64(i) / float64(crtCount-1)
			}
			cx := (t - 0.5) * (usableW - crtW*1.08)
			if crtCount == 1 {
				cx = -W * 0.08
			}
			cz := -D * 0.14

			// Swivel pedestal riser.
			mcnsAddCylinder(b.trim, mcnsVec3{cx, riserY, cz}, mcnsVec3{cx, crtBaseY, cz}, crtW*0.26, crtW*0.20, segs/2+4, false, true, true)

			// Chunky tapered CRT cabinet (wide front bezel tapering to rear cathode tube housing).
			mcnsAddBox(b.chassis, cx, crtBaseY+crtH*0.50, cz+crtD*0.10, crtW, crtH, crtD*0.56)
			mcnsAddBox(b.chassis, cx, crtBaseY+crtH*0.48, cz-crtD*0.24, crtW*0.72, crtH*0.72, crtD*0.42)

			// Recessed dark trim bezel around CRT face.
			faceZ := cz + crtD*0.38
			bezel := math.Min(crtW, crtH) * 0.08
			mcnsAddBox(b.trim, cx, crtBaseY+crtH*0.52, faceZ+D*0.008, crtW*0.90, crtH*0.84, D*0.018)

			// Bulged curved dark CRT glass tube face.
			crtCenter := mcnsVec3{cx, crtBaseY + crtH*0.52, faceZ + D*0.012}
			mcnsAddDome(b.glass, crtCenter, mcnsVec3{1, 0, 0}, mcnsVec3{0, 1, 0}, mcnsVec3{0, 0, 1},
				(crtW-bezel*2)*0.48, (crtH-bezel*2)*0.44, D*0.032, segs, 6)

			// Glowing amber/green phosphor screen slightly proud of glass center.
			mcnsAddDome(b.screen, mcnsVec3{cx, crtBaseY + crtH*0.52, faceZ + D*0.016}, mcnsVec3{1, 0, 0}, mcnsVec3{0, 1, 0}, mcnsVec3{0, 0, 1},
				(crtW-bezel*2)*0.42, (crtH-bezel*2)*0.38, D*0.030, segs, 5)

			// Power LED & brightness knob on lower-right bezel chin.
			mcnsAddBox(b.ledA, cx+crtW*0.34, crtBaseY+crtH*0.06, faceZ+D*0.016, crtW*0.04, crtH*0.03, D*0.010)
		}
	}

	// 3. Stepped 1980s mechanical keyboard resting on front of desk.
	kbCenter := mcnsVec3{-W * 0.08, deskY + deskThick*0.5 + H*0.024, D * 0.25}
	kbW := W * 0.56
	kbD := D * 0.24
	rK, uK, fK := mcnsBasisFromYawPitch(0, 0.14)
	mcnsAddOrientedBox(b.chassis, kbCenter, rK, uK, fK, kbW, H*0.042, kbD)
	mcnsAddOrientedBox(b.trim, mcnsAdd(kbCenter, mcnsScale(uK, H*0.022)), rK, uK, fK, kbW*0.94, H*0.008, kbD*0.86)

	if cfg.buttons > 0 {
		cols := int(math.Ceil(math.Sqrt(float64(cfg.buttons) * 2.4)))
		if cols < 5 {
			cols = 5
		}
		rows := (cfg.buttons + cols - 1) / cols
		gridW := kbW * 0.88
		gridD := kbD * 0.72
		cellW := gridW / float64(cols)
		cellD := gridD / float64(math.Max(float64(rows), 1))
		for i := 0; i < cfg.buttons; i++ {
			r := i / cols
			c := i % cols
			lx := (float64(c)+0.5)*cellW - gridW*0.5
			lz := (float64(r)+0.5)*cellD - gridD*0.5
			kPos := mcnsAdd(kbCenter, mcnsAdd(mcnsScale(rK, lx), mcnsAdd(mcnsScale(fK, lz), mcnsScale(uK, H*0.030))))
			sub := b.chassis
			if i%9 == 0 {
				sub = b.trim
			}
			mcnsAddOrientedBox(sub, kPos, rK, uK, fK, cellW*0.78, H*0.016, cellD*0.74)
		}
	}
	// Keyboard lock LEDs (Caps/Num/Scroll).
	for i := 0; i < 3; i++ {
		lx := kbW*0.36 + float64(i)*kbW*0.042
		lPos := mcnsAdd(kbCenter, mcnsAdd(mcnsScale(rK, lx), mcnsAdd(mcnsScale(fK, -kbD*0.34), mcnsScale(uK, H*0.028))))
		sub := b.ledA
		if i == 2 && rng.Float64() > 0.4 {
			sub = b.ledB
		}
		mcnsAddOrientedBox(sub, lPos, rK, uK, fK, kbW*0.022, H*0.008, kbD*0.04)
	}

	// 4. Side control dials / fader switches on right desktop apron.
	if cfg.faders > 0 {
		dCount := cfg.faders
		if dCount > 6 {
			dCount = 6
		}
		for i := 0; i < dCount; i++ {
			dx := W*0.26 + float64(i%3)*W*0.06
			dz := D*0.20 + float64(i/3)*D*0.10
			mcnsAddCylinder(b.trim,
				mcnsVec3{dx, deskY + deskThick*0.5, dz},
				mcnsVec3{dx, deskY + deskThick*0.5 + H*0.026, dz},
				W*0.013, W*0.011, 10, false, false, true)
		}
	}
}

func mcnsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mcnsRNG struct {
	state uint64
}

func mcnsNewRNG(seed int64) *mcnsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcnsRNG{state: s}
}

func (r *mcnsRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcnsRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcnsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcnsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcnsCleanZero(v[0]), mcnsCleanZero(v[1]), mcnsCleanZero(v[2])}
}

func mcnsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcnsParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcnsSRGBToLinear(float64(r) / 255.0),
		mcnsSRGBToLinear(float64(g) / 255.0),
		mcnsSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcnsSRGBToLinear(c float64) float64 {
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

func mcnsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshconsole-*.tmp")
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
