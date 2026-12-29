package authormeshbathtub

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
	mafdDefaultPreset       = "modern"
	mafdDefaultRunwayLength = 36.0
	mafdDefaultRunwayWidth  = 10.0
	mafdDefaultTowerHeight  = 9.5
	mafdDefaultLightPairs   = 6
	mafdDefaultWindsock     = true
	mafdDefaultSegments     = 16
	mafdDefaultSeed         = int64(1)

	mafdDefaultAsphaltColor = "#2d3138"
	mafdDefaultMarkingColor = "#e8e6de"
	mafdDefaultTowerColor   = "#9aa0a8"
	mafdDefaultGlassColor   = "#4a7c9b"
	mafdDefaultLightColor   = "#ffaa33"

	mafdMinLightPairs = 0
	mafdMaxLightPairs = 24
	mafdMinSegments   = 8
	mafdMaxSegments   = 48
)

// MeshAirfieldOptions configures BuildMeshAirfield and WriteMeshAirfieldGLB.
type MeshAirfieldOptions struct {
	Preset       string
	RunwayLength float64
	RunwayWidth  float64
	TowerHeight  float64
	LightPairs   int
	Windsock     bool
	Segments     int
	Seed         int64
	AsphaltColor string
	MarkingColor string
	TowerColor   string
	GlassColor   string
	LightColor   string
}

// DefaultMeshAirfieldOptions returns the default procedural airfield environment generator options.
func DefaultMeshAirfieldOptions() MeshAirfieldOptions {
	return MeshAirfieldOptions{
		Preset:       mafdDefaultPreset,
		RunwayLength: mafdDefaultRunwayLength,
		RunwayWidth:  mafdDefaultRunwayWidth,
		TowerHeight:  mafdDefaultTowerHeight,
		LightPairs:   mafdDefaultLightPairs,
		Windsock:     mafdDefaultWindsock,
		Segments:     mafdDefaultSegments,
		Seed:         mafdDefaultSeed,
		AsphaltColor: mafdDefaultAsphaltColor,
		MarkingColor: mafdDefaultMarkingColor,
		TowerColor:   mafdDefaultTowerColor,
		GlassColor:   mafdDefaultGlassColor,
		LightColor:   mafdDefaultLightColor,
	}
}

// MeshAirfieldReport summarizes a BuildMeshAirfield or WriteMeshAirfieldGLB run.
type MeshAirfieldReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	RunwayLength float64    `json:"runwayLength"`
	RunwayWidth  float64    `json:"runwayWidth"`
	TowerHeight  float64    `json:"towerHeight"`
	LightPairs   int        `json:"lightPairs"`
	Windsock     bool       `json:"windsock"`
	Segments     int        `json:"segments"`
	Seed         int64      `json:"seed"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mafdNormalizedOpts struct {
	preset       string
	runwayLength float64
	runwayWidth  float64
	towerHeight  float64
	lightPairs   int
	windsock     bool
	segments     int
	seed         int64
	asphaltColor [3]float64
	markingColor [3]float64
	towerColor   [3]float64
	glassColor   [3]float64
	lightColor   [3]float64
}

func mafdNormalizeOptions(opts MeshAirfieldOptions) (mafdNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mafdDefaultPreset
	}
	switch preset {
	case "modern", "ww2", "desert", "carrier", "bush":
	default:
		return mafdNormalizedOpts{}, fmt.Errorf("gen mesh airfield: unsupported preset %q (want modern, ww2, desert, carrier, or bush)", opts.Preset)
	}

	if !mafdIsFinite(opts.RunwayLength) || opts.RunwayLength <= 0 {
		return mafdNormalizedOpts{}, fmt.Errorf("gen mesh airfield: runway-length must be finite and > 0, got %v", opts.RunwayLength)
	}
	if !mafdIsFinite(opts.RunwayWidth) || opts.RunwayWidth <= 0 {
		return mafdNormalizedOpts{}, fmt.Errorf("gen mesh airfield: runway-width must be finite and > 0, got %v", opts.RunwayWidth)
	}
	if !mafdIsFinite(opts.TowerHeight) || opts.TowerHeight <= 0 {
		return mafdNormalizedOpts{}, fmt.Errorf("gen mesh airfield: tower-height must be finite and > 0, got %v", opts.TowerHeight)
	}
	if opts.LightPairs < mafdMinLightPairs || opts.LightPairs > mafdMaxLightPairs {
		return mafdNormalizedOpts{}, fmt.Errorf("gen mesh airfield: light-pairs must be in [%d, %d], got %d", mafdMinLightPairs, mafdMaxLightPairs, opts.LightPairs)
	}
	if opts.Segments < mafdMinSegments || opts.Segments > mafdMaxSegments {
		return mafdNormalizedOpts{}, fmt.Errorf("gen mesh airfield: segments must be in [%d, %d], got %d", mafdMinSegments, mafdMaxSegments, opts.Segments)
	}

	parseColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mafdParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	asphaltColor, err := parseColor(opts.AsphaltColor, mafdDefaultAsphaltColor, "asphalt-color")
	if err != nil {
		return mafdNormalizedOpts{}, err
	}
	markingColor, err := parseColor(opts.MarkingColor, mafdDefaultMarkingColor, "marking-color")
	if err != nil {
		return mafdNormalizedOpts{}, err
	}
	towerColor, err := parseColor(opts.TowerColor, mafdDefaultTowerColor, "tower-color")
	if err != nil {
		return mafdNormalizedOpts{}, err
	}
	glassColor, err := parseColor(opts.GlassColor, mafdDefaultGlassColor, "glass-color")
	if err != nil {
		return mafdNormalizedOpts{}, err
	}
	lightColor, err := parseColor(opts.LightColor, mafdDefaultLightColor, "light-color")
	if err != nil {
		return mafdNormalizedOpts{}, err
	}

	return mafdNormalizedOpts{
		preset:       preset,
		runwayLength: opts.RunwayLength,
		runwayWidth:  opts.RunwayWidth,
		towerHeight:  opts.TowerHeight,
		lightPairs:   opts.LightPairs,
		windsock:     opts.Windsock,
		segments:     opts.Segments,
		seed:         opts.Seed,
		asphaltColor: asphaltColor,
		markingColor: markingColor,
		towerColor:   towerColor,
		glassColor:   glassColor,
		lightColor:   lightColor,
	}, nil
}

type mafdBuilder struct {
	deck       *mafdSubmesh
	markings   *mafdSubmesh
	structures *mafdSubmesh
	glass      *mafdSubmesh
	lights     *mafdSubmesh
}

// BuildMeshAirfield constructs a deterministic procedural airfield environment model.
func BuildMeshAirfield(opts MeshAirfieldOptions) (*scenemodel.Built, MeshAirfieldReport, error) {
	cfg, err := mafdNormalizeOptions(opts)
	if err != nil {
		return nil, MeshAirfieldReport{}, err
	}

	b := &mafdBuilder{
		deck:       &mafdSubmesh{},
		markings:   &mafdSubmesh{},
		structures: &mafdSubmesh{},
		glass:      &mafdSubmesh{},
		lights:     &mafdSubmesh{},
	}
	rng := mafdNewRNG(cfg.seed)

	switch cfg.preset {
	case "modern":
		mafdBuildModern(cfg, rng, b)
	case "ww2":
		mafdBuildWW2(cfg, rng, b)
	case "desert":
		mafdBuildDesert(cfg, rng, b)
	case "carrier":
		mafdBuildCarrier(cfg, rng, b)
	case "bush":
		mafdBuildBush(cfg, rng, b)
	}

	deckRough, deckMetal := float32(0.86), float32(0.05)
	structRough, structMetal := float32(0.62), float32(0.28)
	markRough, markMetal := float32(0.72), float32(0.02)
	switch cfg.preset {
	case "ww2":
		deckRough, deckMetal = 0.78, 0.32
		structRough, structMetal = 0.74, 0.24
	case "desert":
		deckRough, deckMetal = 0.90, 0.04
		structRough, structMetal = 0.68, 0.22
	case "carrier":
		deckRough, deckMetal = 0.58, 0.62
		structRough, structMetal = 0.44, 0.68
	case "bush":
		deckRough, deckMetal = 0.94, 0.02
		structRough, structMetal = 0.80, 0.14
	}

	type matSpec struct {
		sub *mafdSubmesh
		mat scenemodel.Material
	}
	specs := []matSpec{
		{
			sub: b.deck,
			mat: scenemodel.Material{
				Name: "airfield_deck",
				BaseColor: math3d.Vec4{
					X: float32(cfg.asphaltColor[0]),
					Y: float32(cfg.asphaltColor[1]),
					Z: float32(cfg.asphaltColor[2]),
					W: 1.0,
				},
				Roughness: deckRough,
				Metallic:  deckMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.markings,
			mat: scenemodel.Material{
				Name: "airfield_markings",
				BaseColor: math3d.Vec4{
					X: float32(cfg.markingColor[0]),
					Y: float32(cfg.markingColor[1]),
					Z: float32(cfg.markingColor[2]),
					W: 1.0,
				},
				Roughness: markRough,
				Metallic:  markMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.structures,
			mat: scenemodel.Material{
				Name: "airfield_structures",
				BaseColor: math3d.Vec4{
					X: float32(cfg.towerColor[0]),
					Y: float32(cfg.towerColor[1]),
					Z: float32(cfg.towerColor[2]),
					W: 1.0,
				},
				Roughness: structRough,
				Metallic:  structMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			sub: b.glass,
			mat: scenemodel.Material{
				Name: "airfield_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 0.42,
				},
				Roughness: 0.12,
				Metallic:  0.18,
				AlphaMode: render3d.AlphaBlend,
			},
		},
		{
			sub: b.lights,
			mat: scenemodel.Material{
				Name: "airfield_lights",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0] * 1.4),
					Y: float32(cfg.lightColor[1] * 1.4),
					Z: float32(cfg.lightColor[2] * 1.4),
				},
				Roughness: 0.22,
				Metallic:  0.10,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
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
				Indices:   sp.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("airfield")
	if err := root.AddChild(node); err != nil {
		return nil, MeshAirfieldReport{}, fmt.Errorf("gen mesh airfield: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"airfield": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "airfield",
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

	rep := MeshAirfieldReport{
		Preset:       cfg.preset,
		RunwayLength: cfg.runwayLength,
		RunwayWidth:  cfg.runwayWidth,
		TowerHeight:  cfg.towerHeight,
		LightPairs:   cfg.lightPairs,
		Windsock:     cfg.windsock,
		Segments:     cfg.segments,
		Seed:         cfg.seed,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mafdCleanVec3(bMin),
		BoundsMax:    mafdCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshAirfieldGLB generates a procedural airfield environment and writes it atomically to outPath.
func WriteMeshAirfieldGLB(outPath string, opts MeshAirfieldOptions) (MeshAirfieldReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshAirfieldReport{}, errors.New("gen mesh airfield: output path is required")
	}

	built, rep, err := BuildMeshAirfield(opts)
	if err != nil {
		return MeshAirfieldReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshAirfieldReport{}, fmt.Errorf("gen mesh airfield: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshAirfieldReport{}, fmt.Errorf("gen mesh airfield: mkdir: %w", err)
	}
	if err := mafdWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshAirfieldReport{}, fmt.Errorf("gen mesh airfield: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mafdSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mafdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mafdSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mafdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mafdSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mafdSubmesh) AddQuad(a, b, c, d mafdVec3, n mafdVec3, uScale, vScale float64) {
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, uScale, 0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uScale, vScale)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, vScale)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mafdVec3 struct {
	x, y, z float64
}

func mafdAdd(a, b mafdVec3) mafdVec3 { return mafdVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mafdSub(a, b mafdVec3) mafdVec3 { return mafdVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mafdScale(a mafdVec3, s float64) mafdVec3 { return mafdVec3{a.x * s, a.y * s, a.z * s} }

func mafdCross(a, b mafdVec3) mafdVec3 {
	return mafdVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mafdUnit(a mafdVec3) mafdVec3 {
	nx, ny, nz := mafdNormalize3(a.x, a.y, a.z)
	return mafdVec3{nx, ny, nz}
}

func mafdOrthoBasis(axis mafdVec3) (mafdVec3, mafdVec3, mafdVec3) {
	w := mafdUnit(axis)
	ref := mafdVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mafdVec3{1, 0, 0}
	}
	u := mafdUnit(mafdCross(ref, w))
	v := mafdUnit(mafdCross(w, u))
	return u, v, w
}

func mafdRotY(p mafdVec3, yaw float64) mafdVec3 {
	if yaw == 0 {
		return p
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	return mafdVec3{
		x: p.x*c + p.z*s,
		y: p.y,
		z: -p.x*s + p.z*c,
	}
}

// mafdAddBox adds an axis-aligned or Y-rotated box centered at (cx, cy, cz) with extents (sx, sy, sz).
func mafdAddBox(m *mafdSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	center := mafdVec3{cx, cy, cz}
	pt := func(x, y, z float64) mafdVec3 {
		return mafdAdd(center, mafdRotY(mafdVec3{x, y, z}, yaw))
	}
	nm := func(x, y, z float64) mafdVec3 {
		return mafdRotY(mafdVec3{x, y, z}, yaw)
	}

	// +Y top
	m.AddQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), nm(0, 1, 0), sx, sz)
	// -Y bottom
	m.AddQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), nm(0, -1, 0), sx, sz)
	// +Z front
	m.AddQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), nm(0, 0, 1), sx, sy)
	// -Z back
	m.AddQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), nm(0, 0, -1), sx, sy)
	// +X right
	m.AddQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), nm(1, 0, 0), sz, sy)
	// -X left
	m.AddQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), nm(-1, 0, 0), sz, sy)
}

// mafdAddBoxGrounded places a box whose bottom sits at y0 with height sy.
func mafdAddBoxGrounded(m *mafdSubmesh, cx, y0, cz, sx, sy, sz, yaw float64) {
	mafdAddBox(m, cx, y0+0.5*sy, cz, sx, sy, sz, yaw)
}

// mafdAddTiltedPlate builds a rectangular plate centered at center, rotated around its local X axis (pitch) and then Y (yaw).
func mafdAddTiltedPlate(m *mafdSubmesh, cx, cy, cz, sx, sy, sz, pitch, yaw float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	center := mafdVec3{cx, cy, cz}
	xform := func(v mafdVec3) mafdVec3 {
		// Pitch around X, then yaw around Y.
		p := mafdVec3{
			x: v.x,
			y: v.y*cp - v.z*sp,
			z: v.y*sp + v.z*cp,
		}
		return mafdRotY(p, yaw)
	}
	pt := func(x, y, z float64) mafdVec3 { return mafdAdd(center, xform(mafdVec3{x, y, z})) }
	nm := func(x, y, z float64) mafdVec3 { return mafdUnit(xform(mafdVec3{x, y, z})) }

	m.AddQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), nm(0, 1, 0), sx, sz)
	m.AddQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), nm(0, -1, 0), sx, sz)
	m.AddQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), nm(0, 0, 1), sx, sy)
	m.AddQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), nm(0, 0, -1), sx, sy)
	m.AddQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), nm(1, 0, 0), sz, sy)
	m.AddQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), nm(-1, 0, 0), sz, sy)
}

// mafdAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mafdAddCylinderOriented(m *mafdSubmesh, p0, p1 mafdVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mafdSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mafdOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mafdVec3, rad, angle float64) mafdVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mafdAdd(base, mafdAdd(mafdScale(uAxis, rad*c), mafdScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mafdVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mafdAdd(mafdScale(uAxis, c), mafdScale(vAxis, s))
		return mafdUnit(mafdAdd(mafdScale(radDir, nr), mafdScale(wAxis, nw)))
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
			if r0 > 1e-8 {
				m.AddTri(va, vb, vc)
			}
			if r1 > 1e-8 {
				m.AddTri(va, vc, vd)
			}
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			if r0 > 1e-8 {
				m.AddTri(va, vb, vc)
			}
			if r1 > 1e-8 {
				m.AddTri(va, vc, vd)
			}
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mafdScale(wAxis, -1)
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

// mafdAddSphere builds a closed UV sphere (or upper hemisphere when hemiOnly is true).
func mafdAddSphere(m *mafdSubmesh, center mafdVec3, radius float64, segs, rings int, hemiOnly bool) {
	if radius <= 1e-6 || segs < 6 || rings < 3 {
		return
	}
	maxPhi := math.Pi
	if hemiOnly {
		maxPhi = 0.5 * math.Pi
	}

	for r := 0; r < rings; r++ {
		phi0 := maxPhi * float64(r) / float64(rings)
		phi1 := maxPhi * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)

		sp0, cp0 := math.Sin(phi0), math.Cos(phi0)
		sp1, cp1 := math.Sin(phi1), math.Cos(phi1)

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			ct0, st0 := math.Cos(t0), math.Sin(t0)
			ct1, st1 := math.Cos(t1), math.Sin(t1)

			n00 := mafdVec3{sp0 * ct0, cp0, sp0 * st0}
			n01 := mafdVec3{sp0 * ct1, cp0, sp0 * st1}
			n11 := mafdVec3{sp1 * ct1, cp1, sp1 * st1}
			n10 := mafdVec3{sp1 * ct0, cp1, sp1 * st0}

			p00 := mafdAdd(center, mafdScale(n00, radius))
			p01 := mafdAdd(center, mafdScale(n01, radius))
			p11 := mafdAdd(center, mafdScale(n11, radius))
			p10 := mafdAdd(center, mafdScale(n10, radius))

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u0, v1)

			// Outward CCW winding: (+theta) x (+phi/south) points outward in right-handed Y-up space.
			if r > 0 {
				m.AddTri(va, vb, vd)
			}
			if !hemiOnly && r < rings-1 {
				m.AddTri(vb, vc, vd)
			} else if hemiOnly {
				m.AddTri(vb, vc, vd)
			}
		}
	}

	if hemiOnly {
		cIdx := m.AddVertex(center.x, center.y, center.z, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			ct, st := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(center.x+radius*ct, center.y, center.z+radius*st, 0, -1, 0, 0.5+0.5*ct, 0.5+0.5*st)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(cIdx, ring[s], ring[s+1])
		}
	}
}

// mafdAddWindsock builds a grounded windsock mast with swivel frame and segmented fabric cone.
func mafdAddWindsock(b *mafdBuilder, x, y0, z, height float64, segs int, rng *mafdRNG) {
	if height <= 0.5 {
		height = 3.2
	}
	mastR := math.Max(0.04, height*0.016)
	baseR := mastR * 2.6
	// Grounded concrete footing + mast pole.
	mafdAddCylinderOriented(b.structures, mafdVec3{x, y0, z}, mafdVec3{x, y0 + 0.16, z}, baseR, baseR*0.85, 8, 0, true, true, true)
	mafdAddCylinderOriented(b.structures, mafdVec3{x, y0 + 0.14, z}, mafdVec3{x, y0 + height, z}, mastR*1.15, mastR*0.75, segs, 0, false, false, true)

	// Wind direction yaw from seed.
	yaw := (rng.Float64()*0.8 - 0.4) * math.Pi
	dir := mafdVec3{math.Cos(yaw), -0.14 - rng.Float64()*0.08, math.Sin(yaw)}
	dir = mafdUnit(dir)

	top := mafdVec3{x, y0 + height - 0.12, z}
	throat := mafdAdd(top, mafdScale(dir, 0.24))
	// Swivel bracket strut.
	mafdAddCylinderOriented(b.structures, top, throat, mastR*0.55, mastR*0.45, 6, 0, false, true, true)

	// 5 alternating high-vis fabric segments tapering along the wind direction.
	sockLen := math.Min(1.9, height*0.48)
	rStart := math.Min(0.24, height*0.065)
	rEnd := rStart * 0.42
	bands := 5
	sockSegs := segs
	if sockSegs > 16 {
		sockSegs = 16
	}
	for i := 0; i < bands; i++ {
		t0 := float64(i) / float64(bands)
		t1 := float64(i+1) / float64(bands)
		p0 := mafdAdd(throat, mafdScale(dir, sockLen*t0))
		p1 := mafdAdd(throat, mafdScale(dir, sockLen*t1))
		// Subtle gravity droop.
		p0.y -= 0.14 * t0 * t0 * sockLen
		p1.y -= 0.14 * t1 * t1 * sockLen
		ra := rStart + (rEnd-rStart)*t0
		rb := rStart + (rEnd-rStart)*t1
		target := b.markings
		if i%2 == 1 {
			target = b.structures
		}
		mafdAddCylinderOriented(target, p0, p1, ra, rb, sockSegs, 0, false, i == 0, i == bands-1)
	}
}

// mafdAddRunwayMarkings adds threshold piano-key bars, dashed centerline, edge lines, and touchdown blocks.
func mafdAddRunwayMarkings(m *mafdSubmesh, W, L, deckY float64, pianoKeys bool) {
	markH := 0.022
	halfL := 0.5 * L
	halfW := 0.5 * W

	// Side edge stripes.
	edgeX := halfW - math.Min(0.45, W*0.06)
	edgeW := math.Max(0.14, W*0.018)
	for _, sign := range []float64{-1, 1} {
		mafdAddBoxGrounded(m, sign*edgeX, deckY, 0, edgeW, markH, L-0.8, 0)
	}

	// Threshold piano-key bars at both ends (-Z and +Z).
	keyLen := math.Min(3.2, L*0.09)
	keyZ := halfL - 0.6 - 0.5*keyLen
	if pianoKeys {
		barsPerSide := 3
		if W >= 12 {
			barsPerSide = 4
		}
		usableHalf := edgeX - 0.55
		barW := math.Max(0.22, (usableHalf-0.55)/float64(barsPerSide)*0.54)
		for _, zSign := range []float64{-1, 1} {
			for _, xSign := range []float64{-1, 1} {
				for i := 0; i < barsPerSide; i++ {
					t := (float64(i) + 0.5) / float64(barsPerSide)
					x := xSign * (0.45 + t*(usableHalf-0.45))
					mafdAddBoxGrounded(m, x, deckY, zSign*keyZ, barW, markH, keyLen, 0)
				}
			}
		}
	} else {
		// Simple threshold bars.
		for _, zSign := range []float64{-1, 1} {
			mafdAddBoxGrounded(m, 0, deckY, zSign*keyZ, W*0.72, markH, math.Min(0.65, L*0.025), 0)
		}
	}

	// Dashed centerline stripes between thresholds.
	clearStart := -halfL + keyLen + 1.8
	clearEnd := halfL - keyLen - 1.8
	span := clearEnd - clearStart
	if span > 1.5 {
		dashLen := math.Min(2.4, span*0.11)
		gapLen := dashLen * 0.85
		stride := dashLen + gapLen
		count := int(math.Floor((span + gapLen) / stride))
		if count < 1 {
			count = 1
		}
		totalUsed := float64(count)*dashLen + float64(count-1)*gapLen
		z0 := -0.5*totalUsed + 0.5*dashLen
		dashW := math.Max(0.22, W*0.028)
		for i := 0; i < count; i++ {
			zc := z0 + float64(i)*stride
			mafdAddBoxGrounded(m, 0, deckY, zc, dashW, markH, dashLen, 0)
		}
	}

	// Touchdown aim-point blocks.
	if L >= 18.0 && W >= 6.0 {
		aimZ := halfL - keyLen - math.Min(4.2, L*0.12)
		aimX := halfW * 0.44
		aimW := math.Max(0.55, W*0.085)
		aimL := math.Min(2.6, L*0.07)
		for _, zSign := range []float64{-1, 1} {
			for _, xSign := range []float64{-1, 1} {
				mafdAddBoxGrounded(m, xSign*aimX, deckY, zSign*aimZ, aimW, markH, aimL, 0)
			}
		}
	}
}

// mafdAddEdgeLights places pairs of stanchion-mounted emissive runway edge lights along both sides.
func mafdAddEdgeLights(b *mafdBuilder, W, L, yBase float64, pairs int, segs int, style string, rng *mafdRNG) {
	if pairs <= 0 {
		return
	}
	lightSegs := segs
	if lightSegs > 12 {
		lightSegs = 12
	}
	if lightSegs < 6 {
		lightSegs = 6
	}
	halfL := 0.5 * L
	edgeX := 0.5*W + 0.42
	if style == "carrier" {
		edgeX = 0.5*W - 0.18
	}

	for i := 0; i < pairs; i++ {
		t := 0.5
		if pairs > 1 {
			t = float64(i) / float64(pairs-1)
		}
		z := -halfL + 1.2 + t*(L-2.4)
		for _, sign := range []float64{-1, 1} {
			x := sign * edgeX
			jitter := (rng.Float64() - 0.5) * 0.04
			switch style {
			case "bush":
				// High-vis orange runway marker cone + solar cap light.
				mafdAddCylinderOriented(b.markings, mafdVec3{x, yBase, z + jitter}, mafdVec3{x, yBase + 0.46, z + jitter}, 0.24, 0.055, lightSegs, 0, false, true, true)
				mafdAddCylinderOriented(b.structures, mafdVec3{x, yBase, z + jitter}, mafdVec3{x, yBase + 0.05, z + jitter}, 0.29, 0.27, 4, math.Pi/4, true, true, true)
				mafdAddSphere(b.lights, mafdVec3{x, yBase + 0.50, z + jitter}, 0.065, lightSegs, 4, false)
			case "carrier":
				// Low-profile recessed deck edge marker housing.
				mafdAddBoxGrounded(b.structures, x, yBase, z, 0.24, 0.08, 0.26, 0)
				mafdAddBoxGrounded(b.lights, x, yBase+0.08, z, 0.14, 0.06, 0.16, 0)
			case "ww2":
				// Gooseneck lantern stake.
				mafdAddCylinderOriented(b.structures, mafdVec3{x, yBase, z + jitter}, mafdVec3{x, yBase + 0.52, z + jitter}, 0.035, 0.025, 6, 0, false, true, true)
				mafdAddCylinderOriented(b.structures, mafdVec3{x, yBase + 0.44, z + jitter}, mafdVec3{x, yBase + 0.58, z + jitter}, 0.11, 0.08, lightSegs, 0, false, true, true)
				mafdAddSphere(b.lights, mafdVec3{x, yBase + 0.50, z + jitter}, 0.085, lightSegs, 4, false)
			default:
				// Modern / desert elevated taxi/runway edge fixture.
				mafdAddCylinderOriented(b.structures, mafdVec3{x, yBase, z + jitter}, mafdVec3{x, yBase + 0.06, z + jitter}, 0.16, 0.14, 8, 0, true, true, true)
				mafdAddCylinderOriented(b.structures, mafdVec3{x, yBase + 0.06, z + jitter}, mafdVec3{x, yBase + 0.42, z + jitter}, 0.045, 0.04, 8, 0, false, false, true)
				mafdAddSphere(b.lights, mafdVec3{x, yBase + 0.48, z + jitter}, 0.095, lightSegs, 5, false)
			}
		}
	}
}

// mafdBuildModern builds a modern paved airport runway, taxiway apron, tapered ATC control tower
// with canted panoramic glass cab & spinning radar bar, illuminated edge lights, and windsock mast.
func mafdBuildModern(cfg mafdNormalizedOpts, rng *mafdRNG, b *mafdBuilder) {
	W, L, H := cfg.runwayWidth, cfg.runwayLength, cfg.towerHeight
	segs := cfg.segments
	deckH := 0.24

	// Runway shoulder curb and dark asphalt runway slab grounded at Y = 0.
	mafdAddBoxGrounded(b.structures, 0, 0, 0, W+1.4, deckH*0.72, L+0.8, 0)
	mafdAddBoxGrounded(b.deck, 0, 0, 0, W, deckH, L, 0)

	// Taxiway connector & apron pad on +X side.
	taxiLen := math.Max(4.2, W*0.48)
	apronW := math.Max(7.0, W*0.72)
	apronL := math.Max(11.0, L*0.36)
	apronCX := 0.5*W + taxiLen + 0.5*apronW
	taxiZ := 0.16 * L
	mafdAddBoxGrounded(b.deck, 0.5*W+0.5*taxiLen, 0, taxiZ, taxiLen+0.4, deckH, math.Max(3.6, W*0.36), 0)
	mafdAddBoxGrounded(b.deck, apronCX, 0, 0, apronW, deckH, apronL, 0)

	// Runway & taxiway markings.
	mafdAddRunwayMarkings(b.markings, W, L, deckH, true)
	mafdAddBoxGrounded(b.markings, 0.5*W+0.5*taxiLen, deckH, taxiZ, taxiLen, 0.022, 0.22, 0)
	mafdAddBoxGrounded(b.markings, apronCX-0.3*apronW, deckH, 0, 0.22, 0.022, apronL*0.76, 0)

	// Tall tapered ATC control tower positioned on the +X apron.
	towerX := apronCX + 0.15*apronW
	towerZ := -0.14 * apronL
	shaftSides := 8
	baseR := math.Max(1.25, math.Min(2.4, H*0.21))
	neckR := baseR * 0.66
	cabBotR := baseR * 0.96
	cabTopR := baseR * 1.18

	// Operations annex at the tower base.
	annexW := baseR * 2.8
	annexD := baseR * 2.2
	annexH := math.Min(2.6, H*0.26)
	mafdAddBoxGrounded(b.structures, towerX+0.45*baseR, deckH, towerZ+baseR*0.65, annexW, annexH, annexD, 0)
	// Annex glass ribbon windows facing the runway (-X).
	mafdAddBoxGrounded(b.glass, towerX+0.45*baseR-0.5*annexW-0.01, deckH+annexH*0.38, towerZ+baseR*0.65, 0.06, annexH*0.38, annexD*0.74, 0)

	// Concrete tower foundation pad and tapered octagonal shaft.
	yShaft0 := deckH
	yShaft1 := deckH + (H-deckH)*0.68
	mafdAddCylinderOriented(b.structures, mafdVec3{towerX, yShaft0, towerZ}, mafdVec3{towerX, yShaft0 + 0.35, towerZ}, baseR*1.16, baseR*1.08, shaftSides, math.Pi/8, true, true, true)
	mafdAddCylinderOriented(b.structures, mafdVec3{towerX, yShaft0 + 0.35, towerZ}, mafdVec3{towerX, yShaft1, towerZ}, baseR, neckR, shaftSides, math.Pi/8, true, false, true)

	// Mid-shaft architectural floor bands.
	for i := 1; i <= 2; i++ {
		t := float64(i) / 3.0
		yb := yShaft0 + 0.35 + t*(yShaft1-yShaft0-0.35)
		rb := baseR + (neckR-baseR)*t
		mafdAddCylinderOriented(b.structures, mafdVec3{towerX, yb - 0.10, towerZ}, mafdVec3{towerX, yb + 0.10, towerZ}, rb*1.07, rb*1.07, shaftSides, math.Pi/8, true, true, true)
	}

	// Flared observation deck collar.
	yCollar1 := deckH + (H-deckH)*0.75
	mafdAddCylinderOriented(b.structures, mafdVec3{towerX, yShaft1, towerZ}, mafdVec3{towerX, yCollar1, towerZ}, neckR*1.02, cabBotR*1.10, shaftSides, math.Pi/8, true, true, true)

	// Canted outward-sloping panoramic glass control cab.
	yCab1 := deckH + (H-deckH)*0.89
	mafdAddCylinderOriented(b.glass, mafdVec3{towerX, yCollar1, towerZ}, mafdVec3{towerX, yCab1, towerZ}, cabBotR, cabTopR, shaftSides, math.Pi/8, true, false, false)

	// Structural corner mullions around the canted glass cab.
	for s := 0; s < shaftSides; s++ {
		ang := math.Pi/8 + 2.0*math.Pi*float64(s)/float64(shaftSides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mafdVec3{towerX + (cabBotR+0.03)*ca, yCollar1, towerZ + (cabBotR+0.03)*sa}
		p1 := mafdVec3{towerX + (cabTopR+0.03)*ca, yCab1, towerZ + (cabTopR+0.03)*sa}
		mafdAddCylinderOriented(b.structures, p0, p1, 0.065, 0.065, 6, ang, true, true, true)
	}

	// Cantilevered cab roof cap.
	yRoof1 := deckH + (H-deckH)*0.935
	mafdAddCylinderOriented(b.structures, mafdVec3{towerX, yCab1, towerZ}, mafdVec3{towerX, yRoof1, towerZ}, cabTopR*1.12, cabTopR*0.92, shaftSides, math.Pi/8, true, true, true)

	// Rooftop radar pedestal, spinning radar bar (seed azimuth), and top aviation beacon reaching exact Y = H.
	radarYaw := rng.Float64() * math.Pi
	radarMastTop := yRoof1 + (H-yRoof1)*0.72
	mafdAddCylinderOriented(b.structures, mafdVec3{towerX, yRoof1, towerZ}, mafdVec3{towerX, radarMastTop, towerZ}, 0.22, 0.14, segs, 0, false, false, true)
	mafdAddBox(b.structures, towerX, radarMastTop+0.08, towerZ, cabTopR*1.35, 0.16, 0.24, radarYaw)
	// Aviation beacon bulb centered so top reaches Y = H.
	beaconR := math.Max(0.10, (H-radarMastTop)*0.32)
	beaconY := H - beaconR
	if beaconY < radarMastTop+0.12 {
		beaconY = radarMastTop + 0.12
	}
	mafdAddSphere(b.lights, mafdVec3{towerX, beaconY, towerZ}, beaconR, segs, 6, false)

	// Runway edge lights and threshold end light bars.
	mafdAddEdgeLights(b, W, L, 0, cfg.lightPairs, segs, "modern", rng)
	for _, zSign := range []float64{-1, 1} {
		for k := -2; k <= 2; k++ {
			lx := float64(k) * (W * 0.16)
			lz := zSign * (0.5*L + 0.35)
			mafdAddBoxGrounded(b.structures, lx, 0, lz, 0.24, 0.18, 0.18, 0)
			mafdAddSphere(b.lights, mafdVec3{lx, 0.24, lz}, 0.085, 8, 4, false)
		}
	}

	// Windsock mast beside the taxiway.
	if cfg.windsock {
		mafdAddWindsock(b, 0.5*W+2.2, 0, -0.32*L, math.Min(4.2, H*0.45), segs, rng)
	}
}

// mafdBuildWW2 builds a forward military grass/Marston steel-mat fighter airstrip with timber watchtower,
// corrugated Quonset briefing hut, sandbag revetment, fuel drum dump, and edge lanterns.
func mafdBuildWW2(cfg mafdNormalizedOpts, rng *mafdRNG, b *mafdBuilder) {
	W, L, H := cfg.runwayWidth, cfg.runwayLength, cfg.towerHeight
	segs := cfg.segments
	bermH := 0.16
	matH := 0.08
	deckY := bermH + matH

	// Grass/earth graded strip berm grounded at Y = 0.
	mafdAddBoxGrounded(b.deck, 0, 0, 0, W+2.8, bermH, L+2.0, 0)

	// Marston pierced-steel-planking runway panels laid in interlocking rows.
	panels := int(math.Max(6, math.Round(L/3.0)))
	panelL := (L - 0.6) / float64(panels)
	for i := 0; i < panels; i++ {
		zc := -0.5*(L-0.6) + (float64(i)+0.5)*panelL
		mafdAddBoxGrounded(b.structures, 0, bermH, zc, W*0.92, matH, panelL-0.08, 0)
	}

	// Side apron pad on +X.
	apronW := math.Max(8.5, W*0.82)
	apronL := math.Max(14.0, L*0.46)
	apronCX := 0.5*W + 2.4 + 0.5*apronW
	mafdAddBoxGrounded(b.deck, apronCX, 0, 0, apronW, bermH, apronL, 0)

	// Chalk/painted runway end bars and landing-T marker.
	mafdAddRunwayMarkings(b.markings, W*0.90, L, deckY, false)
	tX := 0.5*W + 1.9
	tZ := 0.28 * L
	mafdAddBoxGrounded(b.markings, tX, bermH, tZ, 1.8, 0.04, 0.36, 0)
	mafdAddBoxGrounded(b.markings, tX, bermH, tZ+0.75, 0.36, 0.04, 1.5, 0)

	// Timber watchtower on +X side reaching Y = H.
	twX := apronCX - 0.15*apronW
	twZ := -0.28 * apronL
	twFoot := math.Max(2.2, math.Min(3.6, H*0.32))
	platY := bermH + (H-bermH)*0.60
	cabH := (H - bermH) * 0.26
	roofY := platY + cabH

	// 4 tapered corner timber stilts + cross bracing.
	corners := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, c := range corners {
		p0 := mafdVec3{twX + c[0]*0.5*twFoot, bermH, twZ + c[1]*0.5*twFoot}
		p1 := mafdVec3{twX + c[0]*0.42*twFoot, platY, twZ + c[1]*0.42*twFoot}
		mafdAddCylinderOriented(b.structures, p0, p1, 0.13, 0.11, 6, 0, true, true, true)
	}
	midY := 0.5 * (bermH + platY)
	for i := 0; i < 4; i++ {
		c0 := corners[i]
		c1 := corners[(i+1)%4]
		a0 := mafdVec3{twX + c0[0]*0.48*twFoot, bermH + 0.2, twZ + c0[1]*0.48*twFoot}
		b0 := mafdVec3{twX + c1[0]*0.45*twFoot, midY, twZ + c1[1]*0.45*twFoot}
		a1 := mafdVec3{twX + c1[0]*0.48*twFoot, bermH + 0.2, twZ + c1[1]*0.48*twFoot}
		b1 := mafdVec3{twX + c0[0]*0.45*twFoot, midY, twZ + c0[1]*0.45*twFoot}
		mafdAddCylinderOriented(b.structures, a0, b0, 0.06, 0.06, 6, 0, true, true, true)
		mafdAddCylinderOriented(b.structures, a1, b1, 0.06, 0.06, 6, 0, true, true, true)
	}

	// Lookout platform, railing, cab walls, windows, and pitched roof.
	platW := twFoot * 1.08
	mafdAddBoxGrounded(b.structures, twX, platY-0.16, twZ, platW, 0.18, platW, 0)
	cabW := twFoot * 0.82
	mafdAddBoxGrounded(b.structures, twX, platY, twZ, cabW, cabH*0.42, cabW, 0)
	// Panoramic lookout glass band.
	mafdAddBoxGrounded(b.glass, twX, platY+cabH*0.42, twZ, cabW*0.96, cabH*0.46, cabW*0.96, 0)
	// Corner cab posts.
	for _, c := range corners {
		mafdAddBoxGrounded(b.structures, twX+c[0]*0.48*cabW, platY+cabH*0.42, twZ+c[1]*0.48*cabW, 0.14, cabH*0.58, 0.14, 0)
	}
	// Pyramidal roof cap + top signal lamp reaching H.
	roofPeak := math.Max(roofY+0.3, H-0.24)
	mafdAddCylinderOriented(b.structures, mafdVec3{twX, roofY, twZ}, mafdVec3{twX, roofPeak, twZ}, platW*0.78, 0.12, 4, math.Pi/4, true, true, true)
	mafdAddSphere(b.lights, mafdVec3{twX, H - 0.12, twZ}, 0.12, segs, 5, false)

	// Corrugated Quonset briefing hut on +X side.
	hutX := apronCX + 0.05*apronW
	hutZ := 0.14 * apronL
	hutR := math.Min(2.4, apronW*0.26)
	hutLen := math.Min(6.8, apronL*0.42)
	archSegs := segs
	if archSegs < 10 {
		archSegs = 10
	}
	// Arch ribs along Z.
	ribCount := 7
	for r := 0; r < ribCount; r++ {
		z0 := hutZ - 0.5*hutLen + float64(r)*(hutLen/float64(ribCount))
		z1 := z0 + (hutLen / float64(ribCount))
		rad := hutR
		if r%2 == 1 {
			rad += 0.05
		}
		for s := 0; s < archSegs; s++ {
			a0 := math.Pi * float64(s) / float64(archSegs)
			a1 := math.Pi * float64(s+1) / float64(archSegs)
			p00 := mafdVec3{hutX + rad*math.Cos(a0), bermH + rad*math.Sin(a0), z0}
			p01 := mafdVec3{hutX + rad*math.Cos(a1), bermH + rad*math.Sin(a1), z0}
			p11 := mafdVec3{hutX + rad*math.Cos(a1), bermH + rad*math.Sin(a1), z1}
			p10 := mafdVec3{hutX + rad*math.Cos(a0), bermH + rad*math.Sin(a0), z1}
			midA := 0.5 * (a0 + a1)
			n := mafdVec3{math.Cos(midA), math.Sin(midA), 0}
			// Outward normal: (p01-p00) goes along +angle (counterclockwise in XY), (p10-p00) goes +Z.
			// (+angle) x (+Z) = outward radial!
			b.structures.AddQuad(p00, p01, p11, p10, n, 1, 1)
		}
	}
	// Quonset end bulkheads + door + windows.
	for _, zSign := range []float64{-1, 1} {
		ze := hutZ + zSign*0.5*hutLen
		mafdAddBoxGrounded(b.structures, hutX, bermH, ze, hutR*1.75, hutR*0.78, 0.16, 0)
		mafdAddBoxGrounded(b.glass, hutX-0.55*hutR, bermH+hutR*0.42, ze+zSign*0.09, 0.55, 0.45, 0.05, 0)
		mafdAddBoxGrounded(b.glass, hutX+0.55*hutR, bermH+hutR*0.42, ze+zSign*0.09, 0.55, 0.45, 0.05, 0)
	}

	// Sandbag revetment wall (U-shaped blast pen) on +X side.
	revX := apronCX - 0.18*apronW
	revZ := 0.38 * apronL
	for layer := 0; layer < 3; layer++ {
		ly := bermH + float64(layer)*0.28
		for i := -3; i <= 3; i++ {
			jitter := (rng.Float64() - 0.5) * 0.05
			mafdAddBoxGrounded(b.structures, revX+float64(i)*0.68, ly, revZ+1.4+jitter, 0.64, 0.26, 0.42, (rng.Float64()-0.5)*0.12)
		}
		for i := 0; i < 4; i++ {
			jitter := (rng.Float64() - 0.5) * 0.05
			mafdAddBoxGrounded(b.structures, revX-2.3+jitter, ly, revZ+1.1-float64(i)*0.68, 0.42, 0.26, 0.64, (rng.Float64()-0.5)*0.12)
			mafdAddBoxGrounded(b.structures, revX+2.3+jitter, ly, revZ+1.1-float64(i)*0.68, 0.42, 0.26, 0.64, (rng.Float64()-0.5)*0.12)
		}
	}

	// Fuel drum dump near watchtower.
	drumBaseX := twX + 2.4
	drumBaseZ := twZ + 1.6
	for i := 0; i < 6; i++ {
		dx := float64(i%3)*0.76 + (rng.Float64()-0.5)*0.08
		dz := float64(i/3)*0.78 + (rng.Float64()-0.5)*0.08
		cx, cz := drumBaseX+dx, drumBaseZ+dz
		mafdAddCylinderOriented(b.structures, mafdVec3{cx, bermH, cz}, mafdVec3{cx, bermH + 0.92, cz}, 0.29, 0.29, 10, 0, false, true, true)
		// Rolling ribs.
		mafdAddCylinderOriented(b.markings, mafdVec3{cx, bermH + 0.28, cz}, mafdVec3{cx, bermH + 0.34, cz}, 0.31, 0.31, 10, 0, false, true, true)
		mafdAddCylinderOriented(b.markings, mafdVec3{cx, bermH + 0.60, cz}, mafdVec3{cx, bermH + 0.66, cz}, 0.31, 0.31, 10, 0, false, true, true)
	}

	// Runway edge lanterns.
	mafdAddEdgeLights(b, W, L, 0, cfg.lightPairs, segs, "ww2", rng)

	if cfg.windsock {
		mafdAddWindsock(b, 0.5*W+1.8, 0, -0.34*L, math.Min(3.8, H*0.45), segs, rng)
	}
}

// mafdBuildDesert builds an arid military airbase concrete runway with jet blast deflector shields,
// geodesic radar dome, hardened taxi apron, observation tower, and runway approach strobe array.
func mafdBuildDesert(cfg mafdNormalizedOpts, rng *mafdRNG, b *mafdBuilder) {
	W, L, H := cfg.runwayWidth, cfg.runwayLength, cfg.towerHeight
	segs := cfg.segments
	deckH := 0.24

	// Concrete runway slab with blast pads at both ends.
	mafdAddBoxGrounded(b.deck, 0, 0, 0, W, deckH, L, 0)
	mafdAddBoxGrounded(b.structures, 0, 0, 0, W+1.6, deckH*0.65, L+1.2, 0)

	// Hardened military taxi apron on +X side.
	apronW := math.Max(8.5, W*0.85)
	apronL := math.Max(14.0, L*0.42)
	apronCX := 0.5*W + 3.2 + 0.5*apronW
	mafdAddBoxGrounded(b.deck, 0.5*W+1.6, 0, 0, 3.6, deckH, math.Max(4.2, W*0.44), 0)
	mafdAddBoxGrounded(b.deck, apronCX, 0, 0, apronW, deckH, apronL, 0)

	// Markings: piano-key thresholds, centerline, hold-short bar, and blast-pad chevrons.
	mafdAddRunwayMarkings(b.markings, W, L, deckH, true)
	mafdAddBoxGrounded(b.markings, 0.5*W+1.2, deckH, 0, 0.24, 0.022, math.Max(3.6, W*0.38), 0)
	mafdAddBoxGrounded(b.markings, 0.5*W+1.6, deckH, 0, 0.24, 0.022, math.Max(3.6, W*0.38), 0)

	// Angled jet blast deflector shields on the hardened apron.
	for i := 0; i < 2; i++ {
		bz := -0.26*apronL + float64(i)*0.52*apronL
		bx := apronCX - 0.18*apronW
		mafdAddTiltedPlate(b.structures, bx, deckH+1.15, bz, 3.4, 2.3, 0.22, -0.45, math.Pi/2)
		// Rear triangular support struts.
		for _, sz := range []float64{-1.1, 0, 1.1} {
			mafdAddCylinderOriented(b.structures,
				mafdVec3{bx + 1.35, deckH, bz + sz},
				mafdVec3{bx + 0.25, deckH + 1.85, bz + sz},
				0.09, 0.08, 6, 0, true, true, true)
		}
	}

	// Faceted military radar dome (radome) on concrete octagonal pedestal.
	radX := apronCX + 0.16*apronW
	radZ := 0.26 * apronL
	radR := math.Max(1.6, math.Min(2.8, H*0.24))
	pedH := math.Max(1.6, H*0.24)
	mafdAddCylinderOriented(b.structures, mafdVec3{radX, deckH, radZ}, mafdVec3{radX, deckH + pedH, radZ}, radR*0.86, radR*0.78, 8, math.Pi/8, true, true, true)
	domeCenterY := deckH + pedH + radR*0.72
	mafdAddSphere(b.structures, mafdVec3{radX, domeCenterY, radZ}, radR, segs, segs/2+2, false)
	// Obstruction beacon atop radome.
	mafdAddSphere(b.lights, mafdVec3{radX, domeCenterY + radR + 0.14, radZ}, 0.14, 8, 4, false)

	// Hardened concrete military ATC tower reaching exact Y = H.
	twX := apronCX + 0.16*apronW
	twZ := -0.24 * apronL
	twW := math.Max(2.6, math.Min(4.0, H*0.34))
	shaftH := (H - deckH) * 0.68
	cabH := (H - deckH) * 0.20
	mafdAddBoxGrounded(b.structures, twX, deckH, twZ, twW*1.15, shaftH*0.35, twW*1.15, 0)
	mafdAddBoxGrounded(b.structures, twX, deckH+shaftH*0.35, twZ, twW*0.82, shaftH*0.65, twW*0.82, 0)
	// Shaded panoramic observation cab.
	mafdAddBoxGrounded(b.glass, twX, deckH+shaftH, twZ, twW*1.04, cabH, twW*1.04, 0)
	// Overhanging blast-shield roof slab.
	roofY := deckH + shaftH + cabH
	mafdAddBoxGrounded(b.structures, twX, roofY, twZ, twW*1.22, (H-roofY)*0.42, twW*1.22, 0)
	// Roof comms mast & aviation beacon reaching H.
	mastTop := H - 0.14
	mafdAddCylinderOriented(b.structures, mafdVec3{twX, roofY + 0.1, twZ}, mafdVec3{twX, mastTop, twZ}, 0.10, 0.06, 8, 0, false, false, true)
	mafdAddSphere(b.lights, mafdVec3{twX, H - 0.12, twZ}, 0.12, 8, 4, false)

	// Runway approach strobe array extending off the -Z threshold end.
	for row := 1; row <= 4; row++ {
		z := -0.5*L - float64(row)*1.6
		barW := W * 0.52
		if row == 2 {
			barW = W * 0.78 // Crossbar strobe row.
		}
		gantryH := 0.75 + float64(row)*0.12
		mafdAddCylinderOriented(b.structures, mafdVec3{-0.4 * barW, 0, z}, mafdVec3{-0.4 * barW, gantryH, z}, 0.07, 0.06, 6, 0, true, true, true)
		mafdAddCylinderOriented(b.structures, mafdVec3{0.4 * barW, 0, z}, mafdVec3{0.4 * barW, gantryH, z}, 0.07, 0.06, 6, 0, true, true, true)
		mafdAddBoxGrounded(b.structures, 0, gantryH-0.08, z, barW, 0.10, 0.14, 0)
		strobeCount := 5
		for s := 0; s < strobeCount; s++ {
			lx := -0.46*barW + float64(s)*(0.92*barW/float64(strobeCount-1))
			mafdAddSphere(b.lights, mafdVec3{lx, gantryH + 0.10, z}, 0.11, 8, 4, false)
		}
	}

	// Runway edge lights.
	mafdAddEdgeLights(b, W, L, 0, cfg.lightPairs, segs, "desert", rng)

	if cfg.windsock {
		mafdAddWindsock(b, 0.5*W+2.0, 0, 0.34*L, math.Min(4.0, H*0.44), segs, rng)
	}
}

// mafdBuildCarrier builds a naval aircraft-carrier flight deck runway section with angled catapult tracks,
// arresting-wire cables, jet blast deflectors, optical landing system, and starboard island tower.
func mafdBuildCarrier(cfg mafdNormalizedOpts, rng *mafdRNG, b *mafdBuilder) {
	W, L, H := cfg.runwayWidth, cfg.runwayLength, cfg.towerHeight
	segs := cfg.segments
	deckH := 0.36
	hullH := 0.90
	deckY := hullH + deckH

	// Under-deck armored hull sponson & transverse structural ribs grounded at Y = 0.
	mafdAddBoxGrounded(b.structures, 0, 0, 0, W*0.86, hullH, L*0.96, 0)
	ribCount := 6
	for i := 0; i < ribCount; i++ {
		rz := -0.44*L + float64(i)*(0.88*L/float64(ribCount-1))
		mafdAddBoxGrounded(b.structures, 0, 0, rz, W*1.04, hullH*0.85, 0.35, 0)
	}

	// Main steel flight deck slab + overhanging port/starboard catwalks.
	mafdAddBoxGrounded(b.deck, 0, hullH, 0, W*1.12, deckH, L, 0)
	mafdAddBoxGrounded(b.structures, -0.5*W*1.12-0.35, hullH-0.12, 0, 0.70, 0.22, L*0.94, 0)
	mafdAddBoxGrounded(b.structures, 0.5*W*1.12+0.35, hullH-0.12, 0, 0.70, 0.22, L*0.94, 0)

	// Angled landing area centerline & foul lines (skewed slightly by 8 degrees).
	angleYaw := 0.14
	mafdAddBoxGrounded(b.markings, -0.06*W, deckY, 0, 0.26, 0.025, L*0.86, angleYaw)
	mafdAddBoxGrounded(b.markings, -0.38*W, deckY, 0, 0.20, 0.025, L*0.84, angleYaw)
	mafdAddBoxGrounded(b.markings, 0.26*W, deckY, 0, 0.20, 0.025, L*0.84, angleYaw)

	// Twin forward catapult track slot stripes (+Z half).
	catLen := L * 0.36
	catZ := 0.24 * L
	for _, cx := range []float64{-0.22 * W, 0.12 * W} {
		mafdAddBoxGrounded(b.markings, cx, deckY, catZ, 0.24, 0.028, catLen, 0)
		// Raised Jet Blast Deflector (JBD) behind each catapult.
		jbdZ := catZ - 0.5*catLen - 0.65
		mafdAddTiltedPlate(b.structures, cx, deckY+0.68, jbdZ, W*0.24, 1.45, 0.14, 0.52, 0)
		// Twin hydraulic actuator struts behind JBD.
		for _, sx := range []float64{-0.45, 0.45} {
			mafdAddCylinderOriented(b.structures,
				mafdVec3{cx + sx, deckY, jbdZ - 0.75},
				mafdVec3{cx + sx, deckY + 1.05, jbdZ - 0.10},
				0.06, 0.05, 6, 0, false, true, true)
		}
	}

	// 4 transverse arresting-wire cables across the aft (-Z) landing zone.
	for i := 0; i < 4; i++ {
		wz := -0.34*L + float64(i)*1.35
		p0 := mafdVec3{-0.46 * W, deckY + 0.06, wz}
		p1 := mafdVec3{0.34 * W, deckY + 0.06, wz}
		mafdAddCylinderOriented(b.structures, p0, p1, 0.032, 0.032, 6, 0, false, true, true)
		// Deck sheave anchor housings.
		mafdAddBoxGrounded(b.structures, p0.x, deckY, wz, 0.32, 0.14, 0.32, 0)
		mafdAddBoxGrounded(b.structures, p1.x, deckY, wz, 0.32, 0.14, 0.32, 0)
	}

	// Starboard side island superstructure reaching exact Y = H.
	islW := math.Max(1.8, W*0.20)
	islL := math.Max(6.5, L*0.26)
	islX := 0.5*W*1.12 - 0.45*islW
	islZ := 0.04 * L
	islH := math.Max(3.5, H-deckY)

	// Stepped armored island base, bridge level, and Pri-Fly glass decks.
	baseH := islH * 0.40
	bridgeH := islH * 0.18
	upperH := islH * 0.16
	mafdAddBoxGrounded(b.structures, islX, deckY, islZ, islW, baseH, islL, 0)
	mafdAddBoxGrounded(b.glass, islX-0.06, deckY+baseH, islZ+0.12*islL, islW*1.04, bridgeH, islL*0.64, 0)
	mafdAddBoxGrounded(b.structures, islX, deckY+baseH+bridgeH, islZ, islW*0.92, upperH, islL*0.78, 0)
	// Uptake funnel stack behind bridge.
	mafdAddBoxGrounded(b.structures, islX+0.08, deckY+baseH, islZ-0.28*islL, islW*0.72, bridgeH+upperH*1.25, islL*0.26, 0)

	// Island mast lattice, rotating radar bar, and masthead beacon reaching exact Y = H.
	mastBaseY := deckY + baseH + bridgeH + upperH
	mastTopY := H - 0.14
	if mastTopY < mastBaseY+0.4 {
		mastTopY = mastBaseY + 0.4
	}
	mafdAddCylinderOriented(b.structures, mafdVec3{islX, mastBaseY, islZ + 0.08*islL}, mafdVec3{islX, mastTopY, islZ + 0.08*islL}, 0.24, 0.11, 8, 0, true, false, true)
	radarYaw := rng.Float64() * math.Pi
	mafdAddBox(b.structures, islX, 0.5*(mastBaseY+mastTopY), islZ+0.08*islL, islW*1.45, 0.18, 0.24, radarYaw)
	mafdAddSphere(b.lights, mafdVec3{islX, H - 0.12, islZ + 0.08*islL}, 0.12, segs, 5, false)

	// Port-side optical landing system ("meatball") light array.
	olsX := -0.5*W*1.12 - 0.15
	olsZ := -0.14 * L
	mafdAddBoxGrounded(b.structures, olsX, deckY, olsZ, 0.25, 1.35, 1.65, 0)
	for k := -2; k <= 2; k++ {
		mafdAddSphere(b.lights, mafdVec3{olsX + 0.16, deckY + 0.72, olsZ + float64(k)*0.26}, 0.08, 8, 4, false)
	}

	// Recessed deck edge lights.
	mafdAddEdgeLights(b, W*1.08, L, deckY, cfg.lightPairs, segs, "carrier", rng)

	if cfg.windsock {
		mafdAddWindsock(b, -0.5*W*1.12-0.25, hullH, 0.36*L, math.Min(3.4, H*0.38), segs, rng)
	}
}

// mafdBuildBush builds a compact gravel backcountry airstrip with a small wooden hangar shed,
// vintage fuel pump station, guyed radio antenna mast, and orange runway cone markers.
func mafdBuildBush(cfg mafdNormalizedOpts, rng *mafdRNG, b *mafdBuilder) {
	W, L, H := cfg.runwayWidth, cfg.runwayLength, cfg.towerHeight
	segs := cfg.segments
	deckH := 0.20

	// Compact gravel airstrip pad with tapered shoulders grounded at Y = 0.
	mafdAddBoxGrounded(b.deck, 0, 0, 0, W+1.6, deckH*0.55, L+1.2, 0)
	mafdAddBoxGrounded(b.deck, 0, 0, 0, W, deckH, L, 0)

	// Gravel parking apron on +X side.
	apronW := math.Max(7.0, W*0.72)
	apronL := math.Max(10.0, L*0.34)
	apronCX := 0.5*W + 2.0 + 0.5*apronW
	mafdAddBoxGrounded(b.deck, apronCX, 0, 0, apronW, deckH*0.85, apronL, 0)

	// Threshold marker bars & ground landing-T.
	mafdAddRunwayMarkings(b.markings, W*0.88, L, deckH, false)

	// Small wooden gabled hangar shed on +X apron.
	hangX := apronCX + 0.08*apronW
	hangZ := -0.10 * apronL
	hangW := math.Min(5.4, apronW*0.66)
	hangL := math.Min(6.8, apronL*0.58)
	wallH := math.Min(3.1, H*0.36)
	y0 := deckH * 0.85

	// Back wall, left/right side walls, and partially open front sliding doors facing runway (-X).
	mafdAddBoxGrounded(b.structures, hangX+0.5*hangW-0.12, y0, hangZ, 0.24, wallH, hangL, 0)
	mafdAddBoxGrounded(b.structures, hangX, y0, hangZ-0.5*hangL+0.12, hangW, wallH, 0.24, 0)
	mafdAddBoxGrounded(b.structures, hangX, y0, hangZ+0.5*hangL-0.12, hangW, wallH, 0.24, 0)
	// Front sliding door leaves (parted open).
	mafdAddBoxGrounded(b.structures, hangX-0.5*hangW+0.12, y0, hangZ-0.36*hangL, 0.18, wallH*0.92, hangL*0.26, 0)
	mafdAddBoxGrounded(b.structures, hangX-0.5*hangW+0.12, y0, hangZ+0.36*hangL, 0.18, wallH*0.92, hangL*0.26, 0)
	// Side glass windows.
	mafdAddBoxGrounded(b.glass, hangX, y0+wallH*0.48, hangZ+0.5*hangL+0.02, hangW*0.46, wallH*0.32, 0.06, 0)
	mafdAddBoxGrounded(b.glass, hangX, y0+wallH*0.48, hangZ-0.5*hangL-0.02, hangW*0.46, wallH*0.32, 0.06, 0)
	// Gabled pitched roof slopes.
	roofSlopeLen := math.Hypot(0.5*hangW+0.4, wallH*0.38)
	pitch := math.Atan2(wallH*0.38, 0.5*hangW+0.4)
	ridgeY := y0 + wallH + wallH*0.38
	mafdAddTiltedPlate(b.structures, hangX-0.25*hangW, y0+wallH+wallH*0.19, hangZ, hangL+0.6, 0.16, roofSlopeLen, -pitch, math.Pi/2)
	mafdAddTiltedPlate(b.structures, hangX+0.25*hangW, y0+wallH+wallH*0.19, hangZ, hangL+0.6, 0.16, roofSlopeLen, pitch, math.Pi/2)
	// Hangar porch floodlight above front door.
	mafdAddSphere(b.lights, mafdVec3{hangX - 0.5*hangW - 0.12, y0 + wallH - 0.15, hangZ}, 0.12, 8, 4, false)
	_ = ridgeY

	// Backcountry fuel pump & horizontal storage tank beside hangar.
	pumpX := apronCX - 0.24*apronW
	pumpZ := 0.34 * apronL
	mafdAddBoxGrounded(b.structures, pumpX, y0, pumpZ, 1.8, 0.14, 1.2, 0)
	mafdAddBoxGrounded(b.markings, pumpX-0.42, y0+0.14, pumpZ, 0.54, 1.48, 0.44, 0)
	mafdAddBoxGrounded(b.glass, pumpX-0.70, y0+1.10, pumpZ, 0.04, 0.36, 0.32, 0)
	// Horizontal cylindrical fuel drum tank on cradles.
	mafdAddCylinderOriented(b.structures, mafdVec3{pumpX + 0.35, y0 + 0.72, pumpZ - 0.65}, mafdVec3{pumpX + 0.35, y0 + 0.72, pumpZ + 0.65}, 0.42, 0.42, segs, 0, false, true, true)
	mafdAddBoxGrounded(b.structures, pumpX+0.35, y0+0.14, pumpZ-0.42, 0.66, 0.32, 0.14, 0)
	mafdAddBoxGrounded(b.structures, pumpX+0.35, y0+0.14, pumpZ+0.42, 0.66, 0.32, 0.14, 0)

	// Guyed radio antenna mast reaching exact Y = H.
	antX := apronCX + 0.24*apronW
	antZ := 0.32 * apronL
	mastTop := H - 0.12
	mafdAddCylinderOriented(b.structures, mafdVec3{antX, y0, antZ}, mafdVec3{antX, mastTop, antZ}, 0.12, 0.045, segs, 0, false, true, true)
	// Crossbar Yagi antenna elements.
	yagiYaw := rng.Float64() * math.Pi
	for i := 0; i < 3; i++ {
		ey := mastTop - 0.45 - float64(i)*0.48
		if ey > y0+1.2 {
			mafdAddBox(b.structures, antX, ey, antZ, 1.35+float64(i)*0.22, 0.05, 0.05, yagiYaw)
		}
	}
	// 3 guy wires anchored to ground stakes.
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2.0 * math.Pi / 3.0)
		ax := antX + 1.8*math.Cos(ang)
		az := antZ + 1.8*math.Sin(ang)
		mafdAddCylinderOriented(b.structures, mafdVec3{ax, y0, az}, mafdVec3{antX, y0 + (mastTop-y0)*0.72, antZ}, 0.022, 0.022, 5, 0, false, true, true)
	}
	// Obstruction beacon at antenna tip reaching Y = H.
	mafdAddSphere(b.lights, mafdVec3{antX, H - 0.10, antZ}, 0.10, 8, 4, false)

	// Orange runway cone markers with solar lights.
	mafdAddEdgeLights(b, W, L, 0, cfg.lightPairs, segs, "bush", rng)

	if cfg.windsock {
		mafdAddWindsock(b, 0.5*W+1.8, 0, -0.34*L, math.Min(3.6, H*0.44), segs, rng)
	}
}

func mafdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mafdRNG struct {
	state uint64
}

func mafdNewRNG(seed int64) *mafdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mafdRNG{state: s}
}

func (r *mafdRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mafdRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mafdCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mafdCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mafdCleanZero(v[0]), mafdCleanZero(v[1]), mafdCleanZero(v[2])}
}

func mafdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mafdParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mafdSRGBToLinear(float64(r) / 255.0),
		mafdSRGBToLinear(float64(g) / 255.0),
		mafdSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mafdSRGBToLinear(c float64) float64 {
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

func mafdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshairfield-*.tmp")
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
