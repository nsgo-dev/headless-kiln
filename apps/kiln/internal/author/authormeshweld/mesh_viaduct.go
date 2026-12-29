package authormeshweld

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mvdcDefaultPreset     = "railway"
	mvdcDefaultSpans      = 3
	mvdcDefaultSpanLength = 14.0
	mvdcDefaultHeight     = 16.0
	mvdcDefaultDeckWidth  = 8.0
	mvdcDefaultCurveAngle = 0.0
	mvdcDefaultDamage     = 0.0
	mvdcDefaultSegments   = 16
	mvdcDefaultSeed       = int64(1)

	mvdcMinSpans      = 1
	mvdcMaxSpans      = 12
	mvdcMinSegments   = 6
	mvdcMaxSegments   = 48
	mvdcMaxCurveAngle = 120.0
)

// MeshViaductOptions configures BuildMeshViaduct and WriteMeshViaductGLB.
type MeshViaductOptions struct {
	Preset      string
	Spans       int
	SpanLength  float64
	Height      float64
	DeckWidth   float64
	CurveAngle  float64
	Damage      float64
	Segments    int
	Seed        int64
	StoneColor  string
	DeckColor   string
	MetalColor  string
	AccentColor string
}

// DefaultMeshViaductOptions returns the default procedural viaduct generator options.
func DefaultMeshViaductOptions() MeshViaductOptions {
	return MeshViaductOptions{
		Preset:     mvdcDefaultPreset,
		Spans:      mvdcDefaultSpans,
		SpanLength: mvdcDefaultSpanLength,
		Height:     mvdcDefaultHeight,
		DeckWidth:  mvdcDefaultDeckWidth,
		CurveAngle: mvdcDefaultCurveAngle,
		Damage:     mvdcDefaultDamage,
		Segments:   mvdcDefaultSegments,
		Seed:       mvdcDefaultSeed,
	}
}

// MeshViaductReport summarizes a BuildMeshViaduct or WriteMeshViaductGLB run.
type MeshViaductReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Spans      int        `json:"spans"`
	SpanLength float64    `json:"spanLength"`
	Height     float64    `json:"height"`
	DeckWidth  float64    `json:"deckWidth"`
	CurveAngle float64    `json:"curveAngle"`
	Damage     float64    `json:"damage"`
	Segments   int        `json:"segments"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mvdcPalette struct {
	stone  string
	deck   string
	metal  string
	accent string
}

func mvdcPresetPalette(preset string) mvdcPalette {
	switch preset {
	case "highway":
		return mvdcPalette{
			stone:  "#a5a8ac",
			deck:   "#383b40",
			metal:  "#9aa2aa",
			accent: "#ffe0a3",
		}
	case "truss":
		return mvdcPalette{
			stone:  "#7d7a74",
			deck:   "#4a3e35",
			metal:  "#4c545c",
			accent: "#ff6b3d",
		}
	case "ruined":
		return mvdcPalette{
			stone:  "#766e64",
			deck:   "#46403a",
			metal:  "#5b483d",
			accent: "#ffaa44",
		}
	case "maglev":
		return mvdcPalette{
			stone:  "#e5e9ee",
			deck:   "#2e343d",
			metal:  "#8f9aa6",
			accent: "#28e8ff",
		}
	default: // railway
		return mvdcPalette{
			stone:  "#988a7a",
			deck:   "#524d47",
			metal:  "#60666e",
			accent: "#ffd17a",
		}
	}
}

type mvdcNormalizedOpts struct {
	preset      string
	spans       int
	spanLength  float64
	height      float64
	deckWidth   float64
	curveAngle  float64
	damage      float64
	segments    int
	seed        int64
	stoneColor  [3]float64
	deckColor   [3]float64
	metalColor  [3]float64
	accentColor [3]float64
}

func mvdcNormalizeOptions(opts MeshViaductOptions) (mvdcNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mvdcDefaultPreset
	}
	switch preset {
	case "railway", "highway", "truss", "ruined", "maglev":
	default:
		return mvdcNormalizedOpts{}, fmt.Errorf("gen mesh viaduct: unsupported preset %q (want railway, highway, truss, ruined, or maglev)", opts.Preset)
	}

	if opts.Spans < mvdcMinSpans || opts.Spans > mvdcMaxSpans {
		return mvdcNormalizedOpts{}, fmt.Errorf("gen mesh viaduct: spans must be in [%d, %d], got %d", mvdcMinSpans, mvdcMaxSpans, opts.Spans)
	}
	if !mvdcIsFinite(opts.SpanLength) || opts.SpanLength <= 0 {
		return mvdcNormalizedOpts{}, fmt.Errorf("gen mesh viaduct: span-length must be finite and > 0, got %v", opts.SpanLength)
	}
	if !mvdcIsFinite(opts.Height) || opts.Height <= 0 {
		return mvdcNormalizedOpts{}, fmt.Errorf("gen mesh viaduct: height must be finite and > 0, got %v", opts.Height)
	}
	if !mvdcIsFinite(opts.DeckWidth) || opts.DeckWidth <= 0 {
		return mvdcNormalizedOpts{}, fmt.Errorf("gen mesh viaduct: deck-width must be finite and > 0, got %v", opts.DeckWidth)
	}
	if !mvdcIsFinite(opts.CurveAngle) || opts.CurveAngle < -mvdcMaxCurveAngle || opts.CurveAngle > mvdcMaxCurveAngle {
		return mvdcNormalizedOpts{}, fmt.Errorf("gen mesh viaduct: curve-angle must be in [-%.0f, %.0f], got %v", mvdcMaxCurveAngle, mvdcMaxCurveAngle, opts.CurveAngle)
	}
	if !mvdcIsFinite(opts.Damage) || opts.Damage < 0 || opts.Damage > 1 {
		return mvdcNormalizedOpts{}, fmt.Errorf("gen mesh viaduct: damage must be in [0, 1], got %v", opts.Damage)
	}
	if opts.Segments < mvdcMinSegments || opts.Segments > mvdcMaxSegments {
		return mvdcNormalizedOpts{}, fmt.Errorf("gen mesh viaduct: segments must be in [%d, %d], got %d", mvdcMinSegments, mvdcMaxSegments, opts.Segments)
	}

	pal := mvdcPresetPalette(preset)
	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mvdcParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := parseColor(opts.StoneColor, pal.stone, "stone-color")
	if err != nil {
		return mvdcNormalizedOpts{}, err
	}
	deckColor, err := parseColor(opts.DeckColor, pal.deck, "deck-color")
	if err != nil {
		return mvdcNormalizedOpts{}, err
	}
	metalColor, err := parseColor(opts.MetalColor, pal.metal, "metal-color")
	if err != nil {
		return mvdcNormalizedOpts{}, err
	}
	accentColor, err := parseColor(opts.AccentColor, pal.accent, "accent-color")
	if err != nil {
		return mvdcNormalizedOpts{}, err
	}

	return mvdcNormalizedOpts{
		preset:      preset,
		spans:       opts.Spans,
		spanLength:  opts.SpanLength,
		height:      opts.Height,
		deckWidth:   opts.DeckWidth,
		curveAngle:  opts.CurveAngle,
		damage:      opts.Damage,
		segments:    opts.Segments,
		seed:        opts.Seed,
		stoneColor:  stoneColor,
		deckColor:   deckColor,
		metalColor:  metalColor,
		accentColor: accentColor,
	}, nil
}

// BuildMeshViaduct constructs a deterministic procedural viaduct or elevated guideway megastructure model.
func BuildMeshViaduct(opts MeshViaductOptions) (*scenemodel.Built, MeshViaductReport, error) {
	cfg, err := mvdcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshViaductReport{}, err
	}

	totalLen := float64(cfg.spans) * cfg.spanLength
	path := mvdcNewPath(totalLen, cfg.curveAngle, cfg.deckWidth)
	rng := mvdcNewRNG(cfg.seed)

	mats := &mvdcMeshes{
		stone:  &mvdcSubmesh{},
		deck:   &mvdcSubmesh{},
		metal:  &mvdcSubmesh{},
		accent: &mvdcSubmesh{},
	}

	switch cfg.preset {
	case "railway":
		mvdcBuildRailway(cfg, path, rng, mats)
	case "highway":
		mvdcBuildHighway(cfg, path, rng, mats)
	case "truss":
		mvdcBuildTruss(cfg, path, rng, mats)
	case "ruined":
		mvdcBuildRuined(cfg, path, rng, mats)
	case "maglev":
		mvdcBuildMaglev(cfg, path, rng, mats)
	}

	stoneRough := float32(0.84)
	stoneMetal := float32(0.03)
	deckRough := float32(0.88)
	deckMetal := float32(0.04)
	metalRough := float32(0.36)
	metalMetal := float32(0.84)
	accentEmissiveScale := float32(1.4)

	switch cfg.preset {
	case "highway":
		stoneRough = 0.78
		deckRough = 0.86
		metalRough = 0.34
		metalMetal = 0.82
		accentEmissiveScale = 1.6
	case "truss":
		stoneRough = 0.85
		metalRough = 0.42
		metalMetal = 0.86
		accentEmissiveScale = 1.5
	case "ruined":
		stoneRough = 0.90
		deckRough = 0.92
		metalRough = 0.56
		metalMetal = 0.68
		accentEmissiveScale = 1.1
	case "maglev":
		stoneRough = 0.34
		stoneMetal = 0.08
		deckRough = 0.52
		deckMetal = 0.18
		metalRough = 0.24
		metalMetal = 0.88
		accentEmissiveScale = 2.4
	}

	type mvdcPartSpec struct {
		sub *mvdcSubmesh
		mat scenemodel.Material
	}
	specs := []mvdcPartSpec{
		{
			sub: mats.stone,
			mat: scenemodel.Material{
				Name:        "viaduct_structure",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.stoneColor[0]),
					Y: float32(cfg.stoneColor[1]),
					Z: float32(cfg.stoneColor[2]),
					W: 1.0,
				},
				Roughness: stoneRough,
				Metallic:  stoneMetal,
			},
		},
		{
			sub: mats.deck,
			mat: scenemodel.Material{
				Name: "viaduct_deck",
				BaseColor: math3d.Vec4{
					X: float32(cfg.deckColor[0]),
					Y: float32(cfg.deckColor[1]),
					Z: float32(cfg.deckColor[2]),
					W: 1.0,
				},
				Roughness: deckRough,
				Metallic:  deckMetal,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name: "viaduct_metal",
				BaseColor: math3d.Vec4{
					X: float32(cfg.metalColor[0]),
					Y: float32(cfg.metalColor[1]),
					Z: float32(cfg.metalColor[2]),
					W: 1.0,
				},
				Roughness: metalRough,
				Metallic:  metalMetal,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name: "viaduct_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.accentColor[0]) * accentEmissiveScale,
					Y: float32(cfg.accentColor[1]) * accentEmissiveScale,
					Z: float32(cfg.accentColor[2]) * accentEmissiveScale,
				},
				Roughness: 0.18,
				Metallic:  0.10,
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
	node := scene3d.NewNode("viaduct")
	if err := root.AddChild(node); err != nil {
		return nil, MeshViaductReport{}, fmt.Errorf("gen mesh viaduct: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"viaduct": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "viaduct",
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

	rep := MeshViaductReport{
		Preset:     cfg.preset,
		Spans:      cfg.spans,
		SpanLength: cfg.spanLength,
		Height:     cfg.height,
		DeckWidth:  cfg.deckWidth,
		CurveAngle: cfg.curveAngle,
		Damage:     cfg.damage,
		Segments:   cfg.segments,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mvdcCleanVec3(bMin),
		BoundsMax:  mvdcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshViaductGLB generates a procedural viaduct megastructure and writes it atomically to outPath.
func WriteMeshViaductGLB(outPath string, opts MeshViaductOptions) (MeshViaductReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshViaductReport{}, errors.New("gen mesh viaduct: output path is required")
	}

	built, rep, err := BuildMeshViaduct(opts)
	if err != nil {
		return MeshViaductReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshViaductReport{}, fmt.Errorf("gen mesh viaduct: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshViaductReport{}, fmt.Errorf("gen mesh viaduct: mkdir: %w", err)
	}
	if err := mvdcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshViaductReport{}, fmt.Errorf("gen mesh viaduct: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Geometry accumulation and curved-path mapping ---

type mvdcMeshes struct {
	stone  *mvdcSubmesh
	deck   *mvdcSubmesh
	metal  *mvdcSubmesh
	accent *mvdcSubmesh
}

type mvdcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mvdcVec3 struct {
	x, y, z float64
}

func mvdcAdd(a, b mvdcVec3) mvdcVec3 { return mvdcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mvdcSub(a, b mvdcVec3) mvdcVec3 { return mvdcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mvdcScale(a mvdcVec3, s float64) mvdcVec3 { return mvdcVec3{a.x * s, a.y * s, a.z * s} }

func mvdcCross(a, b mvdcVec3) mvdcVec3 {
	return mvdcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mvdcUnit(a mvdcVec3) mvdcVec3 {
	nx, ny, nz := mvdcNormalize3(a.x, a.y, a.z)
	return mvdcVec3{nx, ny, nz}
}

func mvdcOrthoBasis(axis mvdcVec3) (mvdcVec3, mvdcVec3, mvdcVec3) {
	w := mvdcUnit(axis)
	ref := mvdcVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mvdcVec3{1, 0, 0}
	}
	u := mvdcUnit(mvdcCross(ref, w))
	v := mvdcUnit(mvdcCross(w, u))
	return u, v, w
}

func (m *mvdcSubmesh) AddVertex(p, n mvdcVec3, u, v float64) uint32 {
	nx, ny, nz := mvdcNormalize3(n.x, n.y, n.z)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mvdcSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mvdcSubmesh) AddFlatQuad(p0, p1, p2, p3 mvdcVec3, u0, v0, u1, v1 float64) {
	e1 := mvdcSub(p1, p0)
	e2 := mvdcSub(p2, p0)
	n := mvdcCross(e1, e2)
	if n.x*n.x+n.y*n.y+n.z*n.z < 1e-18 {
		e3 := mvdcSub(p3, p0)
		n = mvdcCross(e2, e3)
	}
	n = mvdcUnit(n)
	i0 := m.AddVertex(p0, n, u0, v0)
	i1 := m.AddVertex(p1, n, u1, v0)
	i2 := m.AddVertex(p2, n, u1, v1)
	i3 := m.AddVertex(p3, n, u0, v1)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

// mvdcPath maps local viaduct coordinates (s along centerline, y vertical, w transverse)
// into world (X, Y, Z), smoothly bending the entire megastructure along a circular horizontal arc.
type mvdcPath struct {
	totalLen float64
	theta    float64 // total sweep in radians
	radius   float64 // signed arc radius (0 when straight)
	curved   bool
	maxW     float64
}

func mvdcNewPath(totalLen, curveAngleDeg, deckWidth float64) mvdcPath {
	theta := curveAngleDeg * math.Pi / 180.0
	if math.Abs(theta) < 1e-4 {
		return mvdcPath{totalLen: totalLen, curved: false}
	}
	r := totalLen / theta
	maxW := math.Abs(r) * 0.82
	if maxW < deckWidth*0.1 {
		maxW = deckWidth * 0.1
	}
	return mvdcPath{
		totalLen: totalLen,
		theta:    theta,
		radius:   r,
		curved:   true,
		maxW:     maxW,
	}
}

func (p mvdcPath) mapPt(s, y, w float64) mvdcVec3 {
	if !p.curved {
		return mvdcVec3{x: s, y: y, z: w}
	}
	// Clamp transverse offset safely inside curvature center to prevent fold-over on extreme inputs.
	if p.radius > 0 && w > p.maxW {
		w = p.maxW
	} else if p.radius < 0 && w < -p.maxW {
		w = -p.maxW
	}
	phi := s / p.radius
	rad := p.radius - w
	return mvdcVec3{
		x: rad * math.Sin(phi),
		y: y,
		z: p.radius - rad*math.Cos(phi),
	}
}

func (p mvdcPath) stepsForLength(length float64, baseSegs int) int {
	if !p.curved {
		return 1
	}
	frac := math.Abs(length) / math.Max(p.totalLen, 1e-6)
	steps := int(math.Ceil(frac * float64(baseSegs) * math.Abs(p.theta) / (math.Pi / 3.0)))
	if steps < 2 {
		steps = 2
	}
	if steps > 48 {
		steps = 48
	}
	return steps
}

// mvdcAddBox maps an axis-aligned local box [s0..s1] x [y0..y1] x [w0..w1] into world space,
// optionally subdividing along s so long beams follow the curve smoothly.
func mvdcAddBox(m *mvdcSubmesh, path mvdcPath, s0, s1, y0, y1, w0, w1 float64, steps int, uvScale float64) {
	if s1 <= s0 || y1 <= y0 || w1 <= w0 {
		return
	}
	if steps < 1 {
		steps = 1
	}
	if uvScale <= 0 {
		uvScale = 0.25
	}

	// Build each slice along s.
	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		sa := s0 + (s1-s0)*t0
		sb := s0 + (s1-s0)*t1

		p000 := path.mapPt(sa, y0, w0)
		p100 := path.mapPt(sb, y0, w0)
		p101 := path.mapPt(sb, y0, w1)
		p001 := path.mapPt(sa, y0, w1)

		p010 := path.mapPt(sa, y1, w0)
		p110 := path.mapPt(sb, y1, w0)
		p111 := path.mapPt(sb, y1, w1)
		p011 := path.mapPt(sa, y1, w1)

		us0, us1 := sa*uvScale, sb*uvScale
		uy0, uy1 := y0*uvScale, y1*uvScale
		uw0, uw1 := w0*uvScale, w1*uvScale

		// Top (+Y)
		m.AddFlatQuad(p011, p111, p110, p010, us0, uw1, us1, uw0)
		// Bottom (-Y)
		m.AddFlatQuad(p000, p100, p101, p001, us0, uw0, us1, uw1)
		// Front (+W)
		m.AddFlatQuad(p001, p101, p111, p011, us0, uy0, us1, uy1)
		// Back (-W)
		m.AddFlatQuad(p100, p000, p010, p110, us1, uy0, us0, uy1)

		// End caps only at start and end of sweep.
		if i == 0 {
			m.AddFlatQuad(p000, p001, p011, p010, uw0, uy0, uw1, uy1)
		}
		if i == steps-1 {
			m.AddFlatQuad(p101, p100, p110, p111, uw1, uy0, uw0, uy1)
		}
	}
}

// mvdcAddTaperedPrism builds a vertical frustum/tapered box centered at (sc, wc) from y0 to y1.
func mvdcAddTaperedPrism(m *mvdcSubmesh, path mvdcPath, sc, wc, y0, y1, hs0, hw0, hs1, hw1, uvScale float64) {
	if y1 <= y0 || hs0 <= 0 || hw0 <= 0 || hs1 <= 0 || hw1 <= 0 {
		return
	}
	if uvScale <= 0 {
		uvScale = 0.25
	}

	b00 := path.mapPt(sc-hs0, y0, wc-hw0)
	b10 := path.mapPt(sc+hs0, y0, wc-hw0)
	b11 := path.mapPt(sc+hs0, y0, wc+hw0)
	b01 := path.mapPt(sc-hs0, y0, wc+hw0)

	t00 := path.mapPt(sc-hs1, y1, wc-hw1)
	t10 := path.mapPt(sc+hs1, y1, wc-hw1)
	t11 := path.mapPt(sc+hs1, y1, wc+hw1)
	t01 := path.mapPt(sc-hs1, y1, wc+hw1)

	uS := (hs0 + hs1) * uvScale
	uW := (hw0 + hw1) * uvScale
	uY := (y1 - y0) * uvScale

	// Top (+Y)
	m.AddFlatQuad(t01, t11, t10, t00, 0, 0, uS, uW)
	// Bottom (-Y)
	m.AddFlatQuad(b00, b10, b11, b01, 0, 0, uS, uW)
	// +W face
	m.AddFlatQuad(b01, b11, t11, t01, 0, 0, uS, uY)
	// -W face
	m.AddFlatQuad(b10, b00, t00, t10, 0, 0, uS, uY)
	// +S face
	m.AddFlatQuad(b11, b10, t10, t11, 0, 0, uW, uY)
	// -S face
	m.AddFlatQuad(b00, b01, t01, t00, 0, 0, uW, uY)
}

// mvdcAddProfileSweep sweeps a closed 2D cross-section in the (w, y) plane along s from s0 to s1.
// Profile vertices must be ordered counter-clockwise in (w, y) so outward normals point away from the interior.
type mvdcProfile2D struct {
	w, y float64
}

func mvdcAddProfileSweep(m *mvdcSubmesh, path mvdcPath, s0, s1 float64, profile []mvdcProfile2D, steps int, uvScale float64) {
	n := len(profile)
	if n < 3 || s1 <= s0 {
		return
	}
	if steps < 1 {
		steps = 1
	}
	if uvScale <= 0 {
		uvScale = 0.25
	}

	// Cumulative perimeter for V texture coordinates.
	perim := make([]float64, n+1)
	for i := 0; i < n; i++ {
		a := profile[i]
		b := profile[(i+1)%n]
		perim[i+1] = perim[i] + math.Hypot(b.w-a.w, b.y-a.y)
	}

	// Side faces.
	for st := 0; st < steps; st++ {
		sa := s0 + (s1-s0)*float64(st)/float64(steps)
		sb := s0 + (s1-s0)*float64(st+1)/float64(steps)
		ua, ub := sa*uvScale, sb*uvScale

		for i := 0; i < n; i++ {
			a := profile[i]
			b := profile[(i+1)%n]
			p00 := path.mapPt(sa, a.y, a.w)
			p10 := path.mapPt(sb, a.y, a.w)
			p11 := path.mapPt(sb, b.y, b.w)
			p01 := path.mapPt(sa, b.y, b.w)
			// In (s, y, w), CCW in (w, y) means edge (a->b) crossed with +s points outward.
			// Quad (p00, p10, p11, p01): (p10-p00)=+s, (p11-p00)=+s+(dw,dy).
			// (+s) x (0, dy, dw) = (0, -dw, dy) -> wait: let's verify!
			// Let a=(w=1, y=0), b=(w=1, y=1) (right wall going up, CCW).
			// p00=(0,0,1), p10=(1,0,1), p11=(1,1,1), p01=(0,1,1).
			// (p10-p00)=(1,0,0), (p11-p00)=(1,1,0) => cross = (0,0,+1) = +W outward! Correct!
			m.AddFlatQuad(p00, p10, p11, p01, ua, perim[i]*uvScale, ub, perim[i+1]*uvScale)
		}
	}

	// Cap start (s = s0, normal -T) and end (s = s1, normal +T) using fan from centroid.
	cw, cy := 0.0, 0.0
	for _, pt := range profile {
		cw += pt.w
		cy += pt.y
	}
	cw /= float64(n)
	cy /= float64(n)

	// Start cap (normal -S): viewing from -S, CCW is reversed relative to +S.
	cStart := path.mapPt(s0, cy, cw)
	pS0 := path.mapPt(s0, profile[0].y, profile[0].w)
	pS1 := path.mapPt(s0, profile[1].y, profile[1].w)
	nStart := mvdcUnit(mvdcCross(mvdcSub(pS0, cStart), mvdcSub(pS1, cStart)))
	// Ensure start cap points along -tangent.
	tStart := mvdcUnit(mvdcSub(path.mapPt(s0+0.1, cy, cw), cStart))
	if nStart.x*tStart.x+nStart.y*tStart.y+nStart.z*tStart.z > 0 {
		nStart = mvdcScale(nStart, -1)
	}
	icStart := m.AddVertex(cStart, nStart, cw*uvScale, cy*uvScale)
	ringStart := make([]uint32, n)
	for i, pt := range profile {
		ringStart[i] = m.AddVertex(path.mapPt(s0, pt.y, pt.w), nStart, pt.w*uvScale, pt.y*uvScale)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		// Verify winding matches nStart.
		pa := path.mapPt(s0, profile[i].y, profile[i].w)
		pb := path.mapPt(s0, profile[j].y, profile[j].w)
		triN := mvdcCross(mvdcSub(pa, cStart), mvdcSub(pb, cStart))
		if triN.x*nStart.x+triN.y*nStart.y+triN.z*nStart.z >= 0 {
			m.AddTri(icStart, ringStart[i], ringStart[j])
		} else {
			m.AddTri(icStart, ringStart[j], ringStart[i])
		}
	}

	// End cap (normal +S).
	cEnd := path.mapPt(s1, cy, cw)
	tEnd := mvdcUnit(mvdcSub(cEnd, path.mapPt(s1-0.1, cy, cw)))
	nEnd := tEnd
	icEnd := m.AddVertex(cEnd, nEnd, cw*uvScale, cy*uvScale)
	ringEnd := make([]uint32, n)
	for i, pt := range profile {
		ringEnd[i] = m.AddVertex(path.mapPt(s1, pt.y, pt.w), nEnd, pt.w*uvScale, pt.y*uvScale)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		pa := path.mapPt(s1, profile[i].y, profile[i].w)
		pb := path.mapPt(s1, profile[j].y, profile[j].w)
		triN := mvdcCross(mvdcSub(pa, cEnd), mvdcSub(pb, cEnd))
		if triN.x*nEnd.x+triN.y*nEnd.y+triN.z*nEnd.z >= 0 {
			m.AddTri(icEnd, ringEnd[i], ringEnd[j])
		} else {
			m.AddTri(icEnd, ringEnd[j], ringEnd[i])
		}
	}
}

// mvdcAddCylinderWorld builds an oriented cylinder/frustum between two world points.
func mvdcAddCylinderWorld(m *mvdcSubmesh, p0, p1 mvdcVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mvdcSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mvdcOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mvdcVec3, rad, angle float64) mvdcVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mvdcAdd(base, mvdcAdd(mvdcScale(uAxis, rad*c), mvdcScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mvdcVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mvdcAdd(mvdcScale(uAxis, c), mvdcScale(vAxis, s))
		return mvdcUnit(mvdcAdd(mvdcScale(radDir, nr), mvdcScale(wAxis, nw)))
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
		va := m.AddVertex(a, n0, u0, 0)
		vb := m.AddVertex(b, n1, u1, 0)
		vc := m.AddVertex(c, n1, u1, 1)
		vd := m.AddVertex(d, n0, u0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	if capStart && r0 > 1e-6 {
		nStart := mvdcScale(wAxis, -1)
		center := m.AddVertex(p0, nStart, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt, nStart, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1, wAxis, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt, wAxis, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mvdcAddStrut adds a structural beam/strut between two local (s, y, w) coordinates.
func mvdcAddStrut(m *mvdcSubmesh, path mvdcPath, a, b mvdcVec3, r0, r1 float64, sides int) {
	p0 := path.mapPt(a.x, a.y, a.z)
	p1 := path.mapPt(b.x, b.y, b.z)
	mvdcAddCylinderWorld(m, p0, p1, r0, r1, sides, true, true)
}

// mvdcAddArchSpan builds a semicircular stone/brick arch barrel vault, spandrel walls,
// protruding voussoir arch rings, and a central keystone between sStart and sEnd.
func mvdcAddArchSpan(m *mvdcSubmesh, path mvdcPath, sStart, sEnd, springY, deckBottomY, archR, halfW float64, archSegs int, uvScale float64) {
	if sEnd <= sStart || archSegs < 4 || deckBottomY <= springY+archR {
		return
	}
	sMid := 0.5 * (sStart + sEnd)
	rx := 0.5 * (sEnd - sStart)
	ringThick := math.Min(0.65, (deckBottomY-(springY+archR))*0.65+0.25)
	if ringThick < 0.25 {
		ringThick = 0.25
	}
	ringOut := 0.14

	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)

		s0 := sMid - rx*math.Cos(a0)
		y0 := springY + archR*math.Sin(a0)
		s1 := sMid - rx*math.Cos(a1)
		y1 := springY + archR*math.Sin(a1)

		// Spandrel + barrel vault slice from (s0,y0)-(s1,y1) up to deckBottomY.
		b0p := path.mapPt(s0, y0, halfW)
		b1p := path.mapPt(s1, y1, halfW)
		t1p := path.mapPt(s1, deckBottomY, halfW)
		t0p := path.mapPt(s0, deckBottomY, halfW)

		b0n := path.mapPt(s0, y0, -halfW)
		b1n := path.mapPt(s1, y1, -halfW)
		t1n := path.mapPt(s1, deckBottomY, -halfW)
		t0n := path.mapPt(s0, deckBottomY, -halfW)

		u0, u1 := s0*uvScale, s1*uvScale
		// Front spandrel (+W)
		m.AddFlatQuad(b0p, b1p, t1p, t0p, u0, y0*uvScale, u1, deckBottomY*uvScale)
		// Back spandrel (-W)
		m.AddFlatQuad(b1n, b0n, t0n, t1n, u1, y1*uvScale, u0, deckBottomY*uvScale)
		// Top deck interface (+Y)
		m.AddFlatQuad(t0p, t1p, t1n, t0n, u0, halfW*uvScale, u1, -halfW*uvScale)
		// Barrel vault soffit (inward/downward facing into the arch opening)
		m.AddFlatQuad(b0n, b1n, b1p, b0p, u0, -halfW*uvScale, u1, halfW*uvScale)

		// Proud stone voussoir ring on both +W and -W faces.
		ro0x := rx + ringThick
		ro0y := archR + ringThick
		os0 := sMid - ro0x*math.Cos(a0)
		oy0 := springY + ro0y*math.Sin(a0)
		os1 := sMid - ro0x*math.Cos(a1)
		oy1 := springY + ro0y*math.Sin(a1)
		if oy0 > deckBottomY {
			oy0 = deckBottomY
		}
		if oy1 > deckBottomY {
			oy1 = deckBottomY
		}

		for _, sign := range []float64{-1, 1} {
			wIn := sign * halfW
			wOut := sign * (halfW + ringOut)
			i0In := path.mapPt(s0, y0, wIn)
			i1In := path.mapPt(s1, y1, wIn)
			i0Out := path.mapPt(s0, y0, wOut)
			i1Out := path.mapPt(s1, y1, wOut)
			o0Out := path.mapPt(os0, oy0, wOut)
			o1Out := path.mapPt(os1, oy1, wOut)
			o0In := path.mapPt(os0, oy0, wIn)
			o1In := path.mapPt(os1, oy1, wIn)

			if sign > 0 {
				// Outer ring face (+W)
				m.AddFlatQuad(i0Out, i1Out, o1Out, o0Out, u0, 0, u1, 1)
				// Intrados lip
				m.AddFlatQuad(i0In, i1In, i1Out, i0Out, u0, 0, u1, 0.25)
				// Extrados lip
				m.AddFlatQuad(o0Out, o1Out, o1In, o0In, u0, 0, u1, 0.25)
			} else {
				// Outer ring face (-W)
				m.AddFlatQuad(i1Out, i0Out, o0Out, o1Out, u1, 0, u0, 1)
				// Intrados lip
				m.AddFlatQuad(i1In, i0In, i0Out, i1Out, u1, 0, u0, 0.25)
				// Extrados lip
				m.AddFlatQuad(o1Out, o0Out, o0In, o1In, u1, 0, u0, 0.25)
			}
		}
	}

	// Central projecting keystone at arch crown on both faces.
	keyH := ringThick * 1.35
	keyY0 := springY + archR - 0.08
	keyY1 := math.Min(deckBottomY, keyY0+keyH)
	for _, sign := range []float64{-1, 1} {
		w0 := sign * halfW
		w1 := sign * (halfW + ringOut + 0.12)
		if w0 > w1 {
			w0, w1 = w1, w0
		}
		mvdcAddBox(m, path, sMid-0.36, sMid+0.36, keyY0, keyY1, w0, w1, 1, uvScale)
	}
}

// mvdcAddRubblePile scatters deterministic angular stone/concrete rubble chunks on the ground (Y >= 0).
func mvdcAddRubblePile(m *mvdcSubmesh, path mvdcPath, rng *mvdcRNG, sCenter, sSpread, wSpread float64, count int) {
	for i := 0; i < count; i++ {
		ds := (rng.Float64()*2.0 - 1.0) * sSpread
		dw := (rng.Float64()*2.0 - 1.0) * wSpread
		sx := 0.35 + rng.Float64()*0.95
		sy := 0.22 + rng.Float64()*0.68
		sz := 0.35 + rng.Float64()*0.90
		// Taper top slightly for fractured masonry look.
		taper := 0.65 + rng.Float64()*0.30
		mvdcAddTaperedPrism(m, path,
			sCenter+ds, dw,
			0, sy,
			sx*0.5, sz*0.5,
			sx*0.5*taper, sz*0.5*taper,
			0.35)
	}
}

// mvdcAddTwinRails sweeps steel railway rails and wooden ties along [sStart, sEnd].
func mvdcAddTwinRails(deck, metal *mvdcSubmesh, path mvdcPath, sStart, sEnd, baseY, deckWidth float64, baseSegs int) {
	if sEnd <= sStart {
		return
	}
	steps := path.stepsForLength(sEnd-sStart, baseSegs)
	trackOffsets := []float64{0}
	if deckWidth >= 6.5 {
		sep := math.Min(deckWidth*0.24, 2.2)
		trackOffsets = []float64{-sep, sep}
	}
	gaugeHalf := 0.72 // standard gauge 1.435m
	tieLen := 2.4
	if deckWidth < 4.0 {
		gaugeHalf = deckWidth * 0.18
		tieLen = deckWidth * 0.62
	}

	// Crossties (sleepers) spaced every ~0.8m.
	tieSpacing := 0.80
	nTies := int(math.Floor((sEnd - sStart) / tieSpacing))
	for i := 0; i <= nTies; i++ {
		s := sStart + float64(i)*tieSpacing + 0.20
		if s+0.12 > sEnd {
			break
		}
		for _, tc := range trackOffsets {
			mvdcAddBox(deck, path, s-0.11, s+0.11, baseY, baseY+0.13, tc-tieLen*0.5, tc+tieLen*0.5, 1, 0.5)
		}
	}

	// Steel rails (web + railhead) sweeping smoothly along the curve.
	railY0 := baseY + 0.13
	railY1 := railY0 + 0.16
	for _, tc := range trackOffsets {
		for _, rSign := range []float64{-1, 1} {
			rw := tc + rSign*gaugeHalf
			mvdcAddBox(metal, path, sStart, sEnd, railY0, railY1, rw-0.055, rw+0.055, steps, 0.5)
		}
	}
}

// --- Preset 1: Victorian Masonry Railway Viaduct ---

func mvdcBuildRailway(cfg mvdcNormalizedOpts, path mvdcPath, rng *mvdcRNG, mats *mvdcMeshes) {
	H := cfg.height
	W := cfg.deckWidth
	halfW := W * 0.5
	totalLen := float64(cfg.spans) * cfg.spanLength
	sMin := -0.5 * totalLen
	sMax := 0.5 * totalLen

	pierTopThick := math.Min(cfg.spanLength*0.22, math.Max(1.6, H*0.14))
	pierBaseThick := pierTopThick * 1.45
	plinthH := math.Min(1.4, H*0.09)
	deckThick := math.Min(1.2, H*0.10)
	deckBottomY := H - deckThick
	clearSpan := cfg.spanLength - pierTopThick
	archR := math.Min(clearSpan*0.48, (deckBottomY-plinthH)*0.56)
	springY := deckBottomY - archR - math.Max(0.75, H*0.05)
	if springY < plinthH+0.6 {
		springY = plinthH + 0.6
		archR = math.Max(0.4, (deckBottomY-springY)*0.80)
	}

	// 1. Tall tapered stone piers with stepped plinths, impost bands, and pilaster buttresses.
	for i := 0; i <= cfg.spans; i++ {
		sc := sMin + float64(i)*cfg.spanLength
		// Stepped stone footing grounded at Y = 0.
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, 0, plinthH*0.55,
			pierBaseThick*0.62, halfW*1.12, pierBaseThick*0.58, halfW*1.08, 0.25)
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, plinthH*0.55, plinthH,
			pierBaseThick*0.56, halfW*1.06, pierBaseThick*0.52, halfW*1.02, 0.25)

		// Main tapered masonry pier shaft.
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, plinthH, springY,
			pierBaseThick*0.50, halfW*1.00, pierTopThick*0.50, halfW*0.96, 0.22)

		// Projecting stone impost molding at arch springing line.
		mvdcAddBox(mats.stone, path,
			sc-pierTopThick*0.58, sc+pierTopThick*0.58,
			springY-0.28, springY+0.12,
			-halfW*1.04, halfW*1.04, 1, 0.25)

		// Upper pier core rising between adjacent arches to deckBottomY.
		mvdcAddBox(mats.stone, path,
			sc-pierTopThick*0.50, sc+pierTopThick*0.50,
			springY, deckBottomY,
			-halfW*0.96, halfW*0.96, 1, 0.22)

		// Exterior buttress pilasters on +W and -W faces rising up to parapet refuge bays.
		for _, sign := range []float64{-1, 1} {
			wBase := sign * (halfW * 1.02)
			wTop := sign * (halfW * 0.98)
			mvdcAddTaperedPrism(mats.stone, path, sc, wBase, plinthH, springY,
				pierTopThick*0.34, 0.34, pierTopThick*0.28, 0.26, 0.25)
			mvdcAddBox(mats.stone, path,
				sc-pierTopThick*0.28, sc+pierTopThick*0.28,
				springY, H+1.18,
				wTop-0.28, wTop+0.28, 1, 0.25)
		}

		// Victorian trackside signal lantern on alternating pier refuge bays.
		if i%2 == 0 || i == cfg.spans {
			postW := halfW - 0.30
			postS := sc
			mvdcAddStrut(mats.metal, path,
				mvdcVec3{postS, H + 1.15, postW},
				mvdcVec3{postS, H + 2.35, postW},
				0.06, 0.045, 8)
			mvdcAddBox(mats.accent, path,
				postS-0.14, postS+0.14, H+2.35, H+2.72,
				postW-0.14, postW+0.14, 1, 1.0)
			mvdcAddTaperedPrism(mats.metal, path, postS, postW, H+2.72, H+2.90,
				0.18, 0.18, 0.04, 0.04, 1.0)
		}
	}

	// 2. Semicircular masonry arches and spandrel walls.
	for i := 0; i < cfg.spans; i++ {
		s0 := sMin + float64(i)*cfg.spanLength + pierTopThick*0.50
		s1 := sMin + float64(i+1)*cfg.spanLength - pierTopThick*0.50
		mvdcAddArchSpan(mats.stone, path, s0, s1, springY, deckBottomY, archR, halfW*0.96, cfg.segments, 0.22)
	}

	// 3. Continuous projecting stone cornice and deck slab.
	sweepSteps := path.stepsForLength(totalLen, cfg.segments*cfg.spans)
	mvdcAddBox(mats.stone, path, sMin-pierTopThick*0.5, sMax+pierTopThick*0.5,
		deckBottomY, H-0.38, -halfW*0.98, halfW*0.98, sweepSteps, 0.22)
	// Projecting stepped cornice band.
	mvdcAddBox(mats.stone, path, sMin-pierTopThick*0.55, sMax+pierTopThick*0.55,
		H-0.38, H, -halfW*1.08, halfW*1.08, sweepSteps, 0.22)

	// 4. Twin stone parapet walls with coping stones (optionally notched when damage > 0).
	parapetThick := 0.42
	parapetH := 1.12
	parapetSegs := cfg.spans * 6
	segLen := totalLen / float64(parapetSegs)
	for _, sign := range []float64{-1, 1} {
		wOut := sign * (halfW + 0.04)
		wIn := sign * (halfW - parapetThick + 0.04)
		if wIn > wOut {
			wIn, wOut = wOut, wIn
		}
		for k := 0; k < parapetSegs; k++ {
			sa := sMin + float64(k)*segLen
			sb := sa + segLen
			if cfg.damage > 0 && rng.Float64() < cfg.damage*0.35 {
				// Chipped parapet section.
				chipH := parapetH * (0.25 + rng.Float64()*0.45)
				mvdcAddBox(mats.stone, path, sa, sb, H, H+chipH, wIn, wOut, 1, 0.25)
				continue
			}
			mvdcAddBox(mats.stone, path, sa, sb, H, H+parapetH, wIn, wOut, 1, 0.25)
			// Coping stone cap.
			mvdcAddBox(mats.stone, path, sa, sb, H+parapetH, H+parapetH+0.12, wIn-0.05, wOut+0.05, 1, 0.25)
		}
	}

	// 5. Crushed stone ballast bed + twin steel rail tracks.
	ballastHalfW := math.Max(0.8, halfW-parapetThick-0.15)
	ballastProfile := []mvdcProfile2D{
		{w: -ballastHalfW, y: H},
		{w: ballastHalfW, y: H},
		{w: ballastHalfW * 0.88, y: H + 0.26},
		{w: -ballastHalfW * 0.88, y: H + 0.26},
	}
	mvdcAddProfileSweep(mats.deck, path, sMin-pierTopThick*0.45, sMax+pierTopThick*0.45, ballastProfile, sweepSteps, 0.35)
	mvdcAddTwinRails(mats.deck, mats.metal, path, sMin-pierTopThick*0.45, sMax+pierTopThick*0.45, H+0.26, W, cfg.segments)

	if cfg.damage > 0 {
		mvdcAddRubblePile(mats.stone, path, rng, 0, totalLen*0.42, halfW*1.35, int(math.Ceil(cfg.damage*24)))
	}
}

// --- Preset 2: Modern Concrete Box-Girder Highway Overpass ---

func mvdcBuildHighway(cfg mvdcNormalizedOpts, path mvdcPath, rng *mvdcRNG, mats *mvdcMeshes) {
	H := cfg.height
	W := cfg.deckWidth
	halfW := W * 0.5
	totalLen := float64(cfg.spans) * cfg.spanLength
	sMin := -0.5 * totalLen
	sMax := 0.5 * totalLen

	girderDepth := math.Min(2.0, math.Max(1.1, H*0.13))
	capDepth := math.Min(1.5, math.Max(0.9, H*0.10))
	girderBottomY := H - girderDepth
	capBottomY := girderBottomY - capDepth
	if capBottomY < 1.5 {
		capBottomY = math.Max(0.8, H*0.35)
		girderBottomY = math.Min(H-0.6, capBottomY+0.6)
	}
	footingH := math.Min(1.0, capBottomY*0.14)
	colHalfS := math.Min(1.3, cfg.spanLength*0.09)
	colHalfW := math.Min(1.6, halfW*0.36)

	// 1. Hammerhead T-piers grounded at Y = 0.
	for i := 0; i <= cfg.spans; i++ {
		sc := sMin + float64(i)*cfg.spanLength
		// Concrete footing pad.
		mvdcAddBox(mats.stone, path,
			sc-colHalfS*1.65, sc+colHalfS*1.65,
			0, footingH,
			-colHalfW*1.55, colHalfW*1.55, 1, 0.25)

		// Chamfered central concrete pier column.
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, footingH, capBottomY,
			colHalfS*1.08, colHalfW*1.08, colHalfS, colHalfW, 0.22)

		// Flared hammerhead T-cap beam cantilevering out under the box girder.
		capHalfW := halfW * 0.86
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, capBottomY, girderBottomY-0.18,
			colHalfS*1.05, colHalfW, colHalfS*1.12, capHalfW, 0.22)
		mvdcAddBox(mats.stone, path,
			sc-colHalfS*1.12, sc+colHalfS*1.12,
			girderBottomY-0.18, girderBottomY,
			-capHalfW, capHalfW, 1, 0.22)

		// Twin steel/elastomeric bearing pads on top of each hammerhead pier.
		for _, sign := range []float64{-1, 1} {
			bw := sign * (capHalfW * 0.62)
			mvdcAddBox(mats.metal, path,
				sc-colHalfS*0.45, sc+colHalfS*0.45,
				girderBottomY-0.12, girderBottomY+0.06,
				bw-0.45, bw+0.45, 1, 0.5)
		}
	}

	// 2. Continuous trapezoidal concrete box-girder superstructure with cantilevered deck wings.
	sweepSteps := path.stepsForLength(totalLen, cfg.segments*cfg.spans)
	boxBottomHalfW := halfW * 0.52
	boxTopHalfW := halfW * 0.68
	wingBottomY := H - 0.42
	asphaltThick := 0.14

	girderProfile := []mvdcProfile2D{
		{w: -boxBottomHalfW, y: girderBottomY},
		{w: boxBottomHalfW, y: girderBottomY},
		{w: boxTopHalfW, y: wingBottomY},
		{w: halfW, y: wingBottomY + 0.12},
		{w: halfW, y: H - asphaltThick},
		{w: -halfW, y: H - asphaltThick},
		{w: -halfW, y: wingBottomY + 0.12},
		{w: -boxTopHalfW, y: wingBottomY},
	}
	mvdcAddProfileSweep(mats.stone, path, sMin-colHalfS, sMax+colHalfS, girderProfile, sweepSteps, 0.22)

	// 3. Asphalt roadway deck surface.
	roadHalfW := math.Max(1.0, halfW-0.48)
	mvdcAddBox(mats.deck, path, sMin-colHalfS, sMax+colHalfS, H-asphaltThick, H, -roadHalfW, roadHalfW, sweepSteps, 0.20)

	// 4. Sloped concrete Jersey barriers along both outer edges (and central median if wide).
	for _, sign := range []float64{-1, 1} {
		// Profile ordered CCW in (w, y).
		var jb []mvdcProfile2D
		if sign > 0 {
			jb = []mvdcProfile2D{
				{w: halfW - 0.52, y: H - asphaltThick},
				{w: halfW, y: H - asphaltThick},
				{w: halfW, y: H + 1.02},
				{w: halfW - 0.20, y: H + 1.02},
				{w: halfW - 0.34, y: H + 0.32},
				{w: halfW - 0.52, y: H + 0.14},
			}
		} else {
			jb = []mvdcProfile2D{
				{w: -halfW, y: H - asphaltThick},
				{w: -halfW + 0.52, y: H - asphaltThick},
				{w: -halfW + 0.52, y: H + 0.14},
				{w: -halfW + 0.34, y: H + 0.32},
				{w: -halfW + 0.20, y: H + 1.02},
				{w: -halfW, y: H + 1.02},
			}
		}
		mvdcAddProfileSweep(mats.stone, path, sMin-colHalfS, sMax+colHalfS, jb, sweepSteps, 0.30)

		// Steel top guardrail pipe along Jersey barrier.
		gw := sign * (halfW - 0.10)
		mvdcAddBox(mats.metal, path, sMin-colHalfS, sMax+colHalfS, H+1.02, H+1.14, gw-0.05, gw+0.05, sweepSteps, 0.4)
	}

	// Central median Jersey divider on wide highways.
	if W >= 8.0 {
		med := []mvdcProfile2D{
			{w: -0.32, y: H},
			{w: 0.32, y: H},
			{w: 0.22, y: H + 0.28},
			{w: 0.12, y: H + 0.85},
			{w: -0.12, y: H + 0.85},
			{w: -0.22, y: H + 0.28},
		}
		mvdcAddProfileSweep(mats.stone, path, sMin-colHalfS, sMax+colHalfS, med, sweepSteps, 0.30)
	}

	// 5. Highway light poles with curved/angled mast arms and glowing streetlamp luminaires.
	poleSpacing := math.Max(10.0, cfg.spanLength)
	nPoles := int(math.Floor(totalLen/poleSpacing)) + 1
	poleH := math.Min(6.8, math.Max(4.2, H*0.42))
	armReach := math.Min(2.4, halfW*0.45)

	for i := 0; i < nPoles; i++ {
		ps := sMin + float64(i)*poleSpacing
		if ps > sMax+0.1 {
			break
		}
		for _, sign := range []float64{-1, 1} {
			// Stagger poles on opposite sides unless single span.
			if nPoles > 2 && ((i%2 == 0 && sign < 0) || (i%2 == 1 && sign > 0)) {
				continue
			}
			tilt := 0.0
			if cfg.damage > 0 {
				tilt = (rng.Float64()*2.0 - 1.0) * cfg.damage * 0.55
			}
			pw := sign * (halfW - 0.12)
			base := mvdcVec3{ps, H + 1.02, pw}
			top := mvdcVec3{ps + tilt, H + 1.02 + poleH, pw - sign*tilt*0.5}
			armTip := mvdcVec3{top.x, top.y + 0.35, top.z - sign*armReach}

			// Pole base plate, tapered mast, and cantilevered mast arm.
			mvdcAddBox(mats.metal, path, ps-0.18, ps+0.18, H+1.00, H+1.16, pw-0.16, pw+0.16, 1, 0.5)
			mvdcAddStrut(mats.metal, path, base, top, 0.11, 0.075, 8)
			mvdcAddStrut(mats.metal, path, top, armTip, 0.07, 0.055, 8)

			// Luminaire housing and glowing diffuser lens.
			mvdcAddBox(mats.metal, path, armTip.x-0.22, armTip.x+0.22, armTip.y-0.06, armTip.y+0.12,
				armTip.z-0.42, armTip.z+0.42, 1, 0.5)
			mvdcAddBox(mats.accent, path, armTip.x-0.18, armTip.x+0.18, armTip.y-0.12, armTip.y-0.05,
				armTip.z-0.36, armTip.z+0.36, 1, 0.5)
		}
	}

	// Steel expansion joints at both ends of the overpass.
	for _, endS := range []float64{sMin - colHalfS, sMax + colHalfS} {
		mvdcAddBox(mats.metal, path, endS-0.12, endS+0.12, H-0.04, H+0.02, -roadHalfW, roadHalfW, 1, 0.5)
	}

	if cfg.damage > 0 {
		mvdcAddRubblePile(mats.stone, path, rng, 0, totalLen*0.40, halfW*1.25, int(math.Ceil(cfg.damage*18)))
	}
}

// --- Preset 3: Industrial Riveted Steel Deck-Truss Railway Viaduct ---

func mvdcBuildTruss(cfg mvdcNormalizedOpts, path mvdcPath, rng *mvdcRNG, mats *mvdcMeshes) {
	H := cfg.height
	W := cfg.deckWidth
	halfW := W * 0.5
	totalLen := float64(cfg.spans) * cfg.spanLength
	sMin := -0.5 * totalLen
	sMax := 0.5 * totalLen

	trussDepth := math.Min(H*0.42, math.Max(2.2, cfg.spanLength*0.24))
	deckBottomY := H - 0.30
	bottomChordY := deckBottomY - trussDepth
	if bottomChordY < 1.8 {
		bottomChordY = math.Max(1.0, H*0.35)
		trussDepth = deckBottomY - bottomChordY
	}
	plinthH := math.Min(1.2, bottomChordY*0.14)
	pierTopHalfS := math.Min(1.4, cfg.spanLength*0.10)
	pierBaseHalfS := pierTopHalfS * 1.45
	trussHalfW := halfW * 0.78

	// 1. Tapered stone/concrete bridge piers supporting the truss bearings.
	for i := 0; i <= cfg.spans; i++ {
		sc := sMin + float64(i)*cfg.spanLength
		// Grounded footing at Y = 0.
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, 0, plinthH,
			pierBaseHalfS*1.15, halfW*1.02, pierBaseHalfS, halfW*0.95, 0.25)
		// Tapered shaft up to truss seat.
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, plinthH, bottomChordY-0.35,
			pierBaseHalfS, halfW*0.94, pierTopHalfS, halfW*0.88, 0.22)
		// Concrete bridge-seat cap.
		mvdcAddBox(mats.stone, path,
			sc-pierTopHalfS*1.12, sc+pierTopHalfS*1.12,
			bottomChordY-0.35, bottomChordY,
			-halfW*0.94, halfW*0.94, 1, 0.25)
		// Steel truss shoe bearings.
		for _, sign := range []float64{-1, 1} {
			tw := sign * trussHalfW
			mvdcAddBox(mats.metal, path,
				sc-0.55, sc+0.55,
				bottomChordY, bottomChordY+0.26,
				tw-0.42, tw+0.42, 1, 0.5)
		}
	}

	// 2. Industrial riveted steel Warren/Pratt deck-truss lattice girders per span.
	panels := int(math.Round(cfg.spanLength / 2.6))
	if panels < 4 {
		panels = 4
	}
	if panels > 12 {
		panels = 12
	}
	chordR := 0.22
	strutR := 0.13
	braceR := 0.085

	for sp := 0; sp < cfg.spans; sp++ {
		s0 := sMin + float64(sp)*cfg.spanLength
		s1 := s0 + cfg.spanLength
		panelLen := (s1 - s0) / float64(panels)

		// Top and bottom chords on both sides of the deck truss.
		steps := path.stepsForLength(cfg.spanLength, cfg.segments)
		for _, sign := range []float64{-1, 1} {
			tw := sign * trussHalfW
			mvdcAddBox(mats.metal, path, s0, s1, deckBottomY-chordR*1.6, deckBottomY,
				tw-chordR, tw+chordR, steps, 0.4)
			mvdcAddBox(mats.metal, path, s0, s1, bottomChordY+0.15, bottomChordY+0.15+chordR*1.5,
				tw-chordR, tw+chordR, steps, 0.4)
		}

		// Vertical posts, alternating diagonals, gusset plates, floor beams, and lower X-bracing.
		yBot := bottomChordY + 0.15 + chordR*0.75
		yTop := deckBottomY - chordR*0.80

		for p := 0; p <= panels; p++ {
			sp0 := s0 + float64(p)*panelLen
			// Verticals on both trusses.
			for _, sign := range []float64{-1, 1} {
				tw := sign * trussHalfW
				mvdcAddStrut(mats.metal, path,
					mvdcVec3{sp0, yBot, tw},
					mvdcVec3{sp0, yTop, tw},
					strutR, strutR, 6)
				// Riveted gusset plates at top and bottom panel nodes.
				mvdcAddBox(mats.metal, path, sp0-0.34, sp0+0.34, yTop-0.32, yTop+0.18, tw-0.25, tw+0.25, 1, 0.6)
				mvdcAddBox(mats.metal, path, sp0-0.34, sp0+0.34, yBot-0.18, yBot+0.32, tw-0.25, tw+0.25, 1, 0.6)
			}

			// Transverse top floor beam extending across full deck width + bottom tie beam.
			mvdcAddBox(mats.metal, path, sp0-0.16, sp0+0.16, deckBottomY-0.32, deckBottomY, -halfW, halfW, 1, 0.4)
			mvdcAddStrut(mats.metal, path,
				mvdcVec3{sp0, yBot, -trussHalfW},
				mvdcVec3{sp0, yBot, trussHalfW},
				braceR*1.1, braceR*1.1, 6)

			// Transverse sway X-bracing inside pier & mid-span frames.
			if p == 0 || p == panels || p == panels/2 {
				mvdcAddStrut(mats.metal, path,
					mvdcVec3{sp0, yBot, -trussHalfW},
					mvdcVec3{sp0, yTop, trussHalfW},
					braceR, braceR, 6)
				mvdcAddStrut(mats.metal, path,
					mvdcVec3{sp0, yTop, -trussHalfW},
					mvdcVec3{sp0, yBot, trussHalfW},
					braceR, braceR, 6)
			}

			// Panel diagonals and bottom lateral X-bracing.
			if p < panels {
				sp1 := sp0 + panelLen
				for _, sign := range []float64{-1, 1} {
					tw := sign * trussHalfW
					if p%2 == 0 {
						mvdcAddStrut(mats.metal, path,
							mvdcVec3{sp0, yBot, tw},
							mvdcVec3{sp1, yTop, tw},
							strutR*0.95, strutR*0.95, 6)
					} else {
						mvdcAddStrut(mats.metal, path,
							mvdcVec3{sp0, yTop, tw},
							mvdcVec3{sp1, yBot, tw},
							strutR*0.95, strutR*0.95, 6)
					}
				}
				// Bottom lateral wind X-bracing between left and right bottom chords.
				mvdcAddStrut(mats.metal, path,
					mvdcVec3{sp0, yBot, -trussHalfW},
					mvdcVec3{sp1, yBot, trussHalfW},
					braceR, braceR, 6)
				mvdcAddStrut(mats.metal, path,
					mvdcVec3{sp0, yBot, trussHalfW},
					mvdcVec3{sp1, yBot, -trussHalfW},
					braceR, braceR, 6)
			}
		}
	}

	// 3. Bridge deck planking, maintenance catwalk handrails, and steel railway tracks.
	sweepSteps := path.stepsForLength(totalLen, cfg.segments*cfg.spans)
	mvdcAddBox(mats.deck, path, sMin-pierTopHalfS, sMax+pierTopHalfS, deckBottomY, H, -halfW, halfW, sweepSteps, 0.30)
	mvdcAddTwinRails(mats.deck, mats.metal, path, sMin-pierTopHalfS, sMax+pierTopHalfS, H, W, cfg.segments)

	// Catwalk steel handrails along both deck edges.
	railH := 1.10
	postSpacing := 2.2
	nPosts := int(math.Floor(totalLen/postSpacing)) + 1
	for _, sign := range []float64{-1, 1} {
		rw := sign * (halfW - 0.08)
		mvdcAddBox(mats.metal, path, sMin-pierTopHalfS, sMax+pierTopHalfS, H+railH-0.06, H+railH, rw-0.04, rw+0.04, sweepSteps, 0.5)
		mvdcAddBox(mats.metal, path, sMin-pierTopHalfS, sMax+pierTopHalfS, H+railH*0.52-0.04, H+railH*0.52, rw-0.03, rw+0.03, sweepSteps, 0.5)
		for k := 0; k < nPosts; k++ {
			ps := sMin + float64(k)*postSpacing
			if ps > sMax {
				ps = sMax
			}
			mvdcAddBox(mats.metal, path, ps-0.04, ps+0.04, H, H+railH, rw-0.04, rw+0.04, 1, 0.5)
		}
	}

	// 4. Industrial warning beacon lanterns above pier ends.
	for i := 0; i <= cfg.spans; i++ {
		sc := sMin + float64(i)*cfg.spanLength
		for _, sign := range []float64{-1, 1} {
			bw := sign * (halfW - 0.08)
			mvdcAddStrut(mats.metal, path,
				mvdcVec3{sc, H + railH, bw},
				mvdcVec3{sc, H + railH + 0.65, bw},
				0.045, 0.04, 6)
			mvdcAddBox(mats.accent, path,
				sc-0.11, sc+0.11, H+railH+0.65, H+railH+0.92,
				bw-0.11, bw+0.11, 1, 1.0)
		}
	}

	if cfg.damage > 0 {
		mvdcAddRubblePile(mats.stone, path, rng, 0, totalLen*0.38, halfW*1.2, int(math.Ceil(cfg.damage*16)))
	}
}

// --- Preset 4: Ruined Bombed Stone Viaduct with Collapsed Central Arch Span ---

func mvdcBuildRuined(cfg mvdcNormalizedOpts, path mvdcPath, rng *mvdcRNG, mats *mvdcMeshes) {
	H := cfg.height
	W := cfg.deckWidth
	halfW := W * 0.5
	totalLen := float64(cfg.spans) * cfg.spanLength
	sMin := -0.5 * totalLen

	effDamage := 0.55 + 0.45*cfg.damage
	collapsedSpan := cfg.spans / 2

	pierTopThick := math.Min(cfg.spanLength*0.22, math.Max(1.6, H*0.14))
	pierBaseThick := pierTopThick * 1.45
	plinthH := math.Min(1.4, H*0.09)
	deckThick := math.Min(1.2, H*0.10)
	deckBottomY := H - deckThick
	clearSpan := cfg.spanLength - pierTopThick
	archR := math.Min(clearSpan*0.48, (deckBottomY-plinthH)*0.56)
	springY := deckBottomY - archR - math.Max(0.75, H*0.05)
	if springY < plinthH+0.6 {
		springY = plinthH + 0.6
		archR = math.Max(0.4, (deckBottomY-springY)*0.80)
	}

	// 1. Stone piers (piers flanking the collapsed span show scorched/chipped upper faces).
	for i := 0; i <= cfg.spans; i++ {
		sc := sMin + float64(i)*cfg.spanLength
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, 0, plinthH*0.55,
			pierBaseThick*0.62, halfW*1.12, pierBaseThick*0.58, halfW*1.08, 0.25)
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, plinthH*0.55, plinthH,
			pierBaseThick*0.56, halfW*1.06, pierBaseThick*0.52, halfW*1.02, 0.25)
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, plinthH, springY,
			pierBaseThick*0.50, halfW*1.00, pierTopThick*0.50, halfW*0.96, 0.22)
		mvdcAddBox(mats.stone, path,
			sc-pierTopThick*0.56, sc+pierTopThick*0.56,
			springY-0.26, springY+0.12,
			-halfW*1.02, halfW*1.02, 1, 0.25)
		mvdcAddBox(mats.stone, path,
			sc-pierTopThick*0.50, sc+pierTopThick*0.50,
			springY, deckBottomY,
			-halfW*0.96, halfW*0.96, 1, 0.22)

		// Pilasters (truncated near breach).
		isBreachPier := i == collapsedSpan || i == collapsedSpan+1
		pilTop := H + 1.05
		if isBreachPier {
			pilTop = H - 0.15 - rng.Float64()*0.45
		}
		for _, sign := range []float64{-1, 1} {
			wTop := sign * (halfW * 0.98)
			mvdcAddBox(mats.stone, path,
				sc-pierTopThick*0.26, sc+pierTopThick*0.26,
				springY, pilTop,
				wTop-0.26, wTop+0.26, 1, 0.25)
		}
	}

	// 2. Intact arches vs collapsed central arch with jagged fracture stubs.
	parapetThick := 0.42
	parapetH := 1.08
	ballastHalfW := math.Max(0.8, halfW-parapetThick-0.15)

	for i := 0; i < cfg.spans; i++ {
		s0 := sMin + float64(i)*cfg.spanLength + pierTopThick*0.50
		s1 := sMin + float64(i+1)*cfg.spanLength - pierTopThick*0.50
		spanStartFull := sMin + float64(i)*cfg.spanLength - pierTopThick*0.50
		spanEndFull := sMin + float64(i+1)*cfg.spanLength + pierTopThick*0.50

		if i != collapsedSpan {
			// Intact weathered masonry arch.
			mvdcAddArchSpan(mats.stone, path, s0, s1, springY, deckBottomY, archR, halfW*0.96, cfg.segments, 0.22)
			steps := path.stepsForLength(spanEndFull-spanStartFull, cfg.segments)
			mvdcAddBox(mats.stone, path, spanStartFull, spanEndFull, deckBottomY, H-0.36, -halfW*0.98, halfW*0.98, steps, 0.22)
			mvdcAddBox(mats.stone, path, spanStartFull, spanEndFull, H-0.36, H, -halfW*1.06, halfW*1.06, steps, 0.22)

			// Weathered/broken parapet blocks.
			pBlocks := 6
			bLen := (spanEndFull - spanStartFull) / float64(pBlocks)
			for _, sign := range []float64{-1, 1} {
				wOut := sign * (halfW + 0.04)
				wIn := sign * (halfW - parapetThick + 0.04)
				if wIn > wOut {
					wIn, wOut = wOut, wIn
				}
				for b := 0; b < pBlocks; b++ {
					ba := spanStartFull + float64(b)*bLen
					bb := ba + bLen
					if rng.Float64() < 0.28*effDamage {
						bh := parapetH * (0.18 + rng.Float64()*0.48)
						mvdcAddBox(mats.stone, path, ba, bb, H, H+bh, wIn, wOut, 1, 0.25)
					} else {
						mvdcAddBox(mats.stone, path, ba, bb, H, H+parapetH, wIn, wOut, 1, 0.25)
					}
				}
			}

			// Ballast and intact rail track on this span.
			mvdcAddBox(mats.deck, path, spanStartFull, spanEndFull, H, H+0.24, -ballastHalfW, ballastHalfW, steps, 0.35)
			mvdcAddTwinRails(mats.deck, mats.metal, path, spanStartFull, spanEndFull, H+0.24, W, cfg.segments)
			continue
		}

		// Collapsed central arch span: build jagged fractured arch stubs on both sides of the breach.
		sMid := 0.5 * (s0 + s1)
		rx := 0.5 * (s1 - s0)
		stubFracLeft := 0.22 + rng.Float64()*0.08
		stubFracRight := 0.22 + rng.Float64()*0.08
		stubSegs := math.Max(3, math.Round(float64(cfg.segments)*0.26))
		nStub := int(stubSegs)

		// Helper to emit one fractured arch haunch stub with jagged masonry teeth.
		buildStub := func(fromLeft bool, frac float64) float64 {
			maxAngle := math.Pi * frac
			var endS float64
			for k := 0; k < nStub; k++ {
				var a0, a1 float64
				if fromLeft {
					a0 = maxAngle * float64(k) / float64(nStub)
					a1 = maxAngle * float64(k+1) / float64(nStub)
				} else {
					a0 = math.Pi - maxAngle*float64(k+1)/float64(nStub)
					a1 = math.Pi - maxAngle*float64(k)/float64(nStub)
				}
				sa := sMid - rx*math.Cos(a0)
				ya := springY + archR*math.Sin(a0)
				sb := sMid - rx*math.Cos(a1)
				yb := springY + archR*math.Sin(a1)
				if fromLeft {
					endS = sb
				} else if k == 0 {
					endS = sa
				}
				// Slightly sloped/broken top edge near the breach.
				topA := deckBottomY
				topB := deckBottomY
				if fromLeft && k == nStub-1 {
					topB = deckBottomY - 0.35 - rng.Float64()*0.55
				} else if !fromLeft && k == 0 {
					topA = deckBottomY - 0.35 - rng.Float64()*0.55
				}

				// Subdivide transversely into 4 jagged masonry strips on the final fracture slice.
				isEdge := (fromLeft && k == nStub-1) || (!fromLeft && k == 0)
				if !isEdge {
					mvdcAddBox(mats.stone, path, sa, sb, math.Min(ya, yb), math.Max(topA, topB), -halfW*0.96, halfW*0.96, 1, 0.22)
				} else {
					strips := 5
					dw := (2.0 * halfW * 0.96) / float64(strips)
					for st := 0; st < strips; st++ {
						wa := -halfW*0.96 + float64(st)*dw
						wb := wa + dw
						jag := (rng.Float64()*0.75 + 0.25) * (sb - sa)
						jsa, jsb := sa, sa+jag
						if !fromLeft {
							jsa, jsb = sb-jag, sb
						}
						jyTop := H - 0.25 - rng.Float64()*0.95
						jyBot := math.Min(ya, yb)
						if jyTop <= jyBot+0.25 {
							jyTop = jyBot + 0.45
						}
						mvdcAddBox(mats.stone, path, jsa, jsb, jyBot, jyTop, wa, wb, 1, 0.25)
					}
				}
			}
			// Broken deck slab over the stub.
			if fromLeft {
				mvdcAddBox(mats.stone, path, s0-pierTopThick*0.5, endS-0.25, deckBottomY, H, -halfW*0.98, halfW*0.98, 1, 0.22)
				mvdcAddBox(mats.deck, path, s0-pierTopThick*0.5, endS-0.35, H, H+0.22, -ballastHalfW, ballastHalfW, 1, 0.35)
			} else {
				mvdcAddBox(mats.stone, path, endS+0.25, s1+pierTopThick*0.5, deckBottomY, H, -halfW*0.98, halfW*0.98, 1, 0.22)
				mvdcAddBox(mats.deck, path, endS+0.35, s1+pierTopThick*0.5, H, H+0.22, -ballastHalfW, ballastHalfW, 1, 0.35)
			}
			return endS
		}

		leftBreakS := buildStub(true, stubFracLeft)
		rightBreakS := buildStub(false, stubFracRight)

		// Exposed twisted steel rails & dangling wooden ties hanging down into the collapsed gap!
		trackOffsets := []float64{0}
		if W >= 6.5 {
			sep := math.Min(W*0.24, 2.2)
			trackOffsets = []float64{-sep, sep}
		}
		gaugeHalf := 0.72
		tieLen := 2.35
		if W < 4.0 {
			gaugeHalf = W * 0.18
			tieLen = W * 0.60
		}

		dangleRail := func(startS, dir float64) {
			segs := 6
			reach := (rightBreakS - leftBreakS) * (0.34 + rng.Float64()*0.10)
			if reach < 1.2 {
				reach = 1.2
			}
			dropMax := math.Min(H*0.48, 2.2+effDamage*3.6)
			for _, tc := range trackOffsets {
				ptsLeft := make([]mvdcVec3, segs+1)
				ptsRight := make([]mvdcVec3, segs+1)
				for k := 0; k <= segs; k++ {
					t := float64(k) / float64(segs)
					s := startS + dir*reach*t
					// Parabolic droop downward with slight lateral twist.
					y := H + 0.35 - dropMax*t*t
					if y < 0.35 {
						y = 0.35
					}
					twist := math.Sin(t*math.Pi) * (rng.Float64()*0.16 - 0.08)
					ptsLeft[k] = mvdcVec3{s, y, tc - gaugeHalf + twist}
					ptsRight[k] = mvdcVec3{s, y - 0.12*t, tc + gaugeHalf + twist}
				}
				for k := 0; k < segs; k++ {
					mvdcAddStrut(mats.metal, path, ptsLeft[k], ptsLeft[k+1], 0.055, 0.055, 6)
					mvdcAddStrut(mats.metal, path, ptsRight[k], ptsRight[k+1], 0.055, 0.055, 6)
					// Dangling wooden rail ties attached to the bent rails.
					if k > 0 && k < segs {
						pL := ptsLeft[k]
						pR := ptsRight[k]
						midS := 0.5 * (pL.x + pR.x)
						midY := 0.5*(pL.y+pR.y) - 0.10
						skew := (rng.Float64()*2.0 - 1.0) * 0.32
						mvdcAddStrut(mats.deck, path,
							mvdcVec3{midS - skew, midY + 0.08, tc - tieLen*0.5},
							mvdcVec3{midS + skew, midY - 0.14, tc + tieLen*0.5},
							0.11, 0.11, 4)
					}
				}
			}
		}

		dangleRail(leftBreakS-0.30, +1)
		dangleRail(rightBreakS+0.30, -1)

		// Dense fallen masonry debris field on the ground (Y = 0) beneath the collapsed arch!
		rubbleCount := int(math.Round(28 + effDamage*28))
		mvdcAddRubblePile(mats.stone, path, rng, sMid, clearSpan*0.46, halfW*1.35, rubbleCount)
		// Additional scattered smaller chunks and splintered ties in the debris field.
		mvdcAddRubblePile(mats.deck, path, rng, sMid, clearSpan*0.36, halfW*1.05, 8)
	}

	// Tilted trackside warning/signal lantern at the intact abutment end.
	lampS := sMin + 0.4
	lampW := halfW - 0.35
	mvdcAddStrut(mats.metal, path,
		mvdcVec3{lampS, H + 0.9, lampW},
		mvdcVec3{lampS + 0.25, H + 2.15, lampW - 0.15},
		0.055, 0.045, 8)
	mvdcAddBox(mats.accent, path,
		lampS+0.12, lampS+0.38, H+2.12, H+2.46,
		lampW-0.28, lampW-0.02, 1, 1.0)
}

// --- Preset 5: Futuristic Streamlined Elevated Maglev Guideway ---

func mvdcBuildMaglev(cfg mvdcNormalizedOpts, path mvdcPath, rng *mvdcRNG, mats *mvdcMeshes) {
	H := cfg.height
	W := cfg.deckWidth
	halfW := W * 0.5
	totalLen := float64(cfg.spans) * cfg.spanLength
	sMin := -0.5 * totalLen
	sMax := 0.5 * totalLen

	beamDepth := math.Min(1.65, math.Max(1.0, H*0.11))
	beamBottomY := H - beamDepth
	splitY := beamBottomY * 0.56
	baseH := math.Min(1.1, beamBottomY*0.10)
	pylonHalfS := math.Min(1.25, cfg.spanLength*0.085)
	stemHalfW := math.Min(1.15, halfW*0.26)

	// 1. Sculpted aerodynamic Y-pylons grounded at Y = 0.
	armSteps := cfg.segments / 3
	if armSteps < 3 {
		armSteps = 3
	}
	if armSteps > 8 {
		armSteps = 8
	}

	for i := 0; i <= cfg.spans; i++ {
		sc := sMin + float64(i)*cfg.spanLength

		// Aerodynamic tapered pedestal base at Y = 0.
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, 0, baseH,
			pylonHalfS*1.35, stemHalfW*1.65, pylonHalfS*1.12, stemHalfW*1.25, 0.25)

		// Sleek central pylon stem rising to Y-split.
		mvdcAddTaperedPrism(mats.stone, path, sc, 0, baseH, splitY,
			pylonHalfS*1.05, stemHalfW*1.18, pylonHalfS*0.92, stemHalfW*0.90, 0.22)

		// Brushed metallic expansion collar at the Y-neck.
		mvdcAddBox(mats.metal, path,
			sc-pylonHalfS*0.98, sc+pylonHalfS*0.98,
			splitY-0.22, splitY+0.12,
			-stemHalfW*0.98, stemHalfW*0.98, 1, 0.4)

		// Twin sculpted curved Y-arms flaring outward and upward to cradle the guideway beam.
		targetArmW := halfW * 0.72
		for _, sign := range []float64{-1, 1} {
			for k := 0; k < armSteps; k++ {
				t0 := float64(k) / float64(armSteps)
				t1 := float64(k+1) / float64(armSteps)
				// Smooth ease-out curve for sculpted Y silhouette.
				e0 := 1.0 - (1.0-t0)*(1.0-t0)
				e1 := 1.0 - (1.0-t1)*(1.0-t1)

				y0 := splitY + (beamBottomY-splitY)*t0
				y1 := splitY + (beamBottomY-splitY)*t1
				w0 := sign * (stemHalfW*0.42 + (targetArmW-stemHalfW*0.42)*e0)
				w1 := sign * (stemHalfW*0.42 + (targetArmW-stemHalfW*0.42)*e1)
				armThick0 := stemHalfW * (0.58 - 0.14*t0)
				armThick1 := stemHalfW * (0.58 - 0.14*t1)
				armS0 := pylonHalfS * (0.88 - 0.14*t0)
				armS1 := pylonHalfS * (0.88 - 0.14*t1)

				// Build skewed frustum slice for smooth curved arm.
				b00 := path.mapPt(sc-armS0, y0, w0-armThick0)
				b10 := path.mapPt(sc+armS0, y0, w0-armThick0)
				b11 := path.mapPt(sc+armS0, y0, w0+armThick0)
				b01 := path.mapPt(sc-armS0, y0, w0+armThick0)

				u00 := path.mapPt(sc-armS1, y1, w1-armThick1)
				u10 := path.mapPt(sc+armS1, y1, w1-armThick1)
				u11 := path.mapPt(sc+armS1, y1, w1+armThick1)
				u01 := path.mapPt(sc-armS1, y1, w1+armThick1)

				mats.stone.AddFlatQuad(b01, b11, u11, u01, 0, t0, 1, t1)
				mats.stone.AddFlatQuad(b10, b00, u00, u10, 0, t0, 1, t1)
				mats.stone.AddFlatQuad(b11, b10, u10, u11, 0, t0, 1, t1)
				mats.stone.AddFlatQuad(b00, b01, u01, u00, 0, t0, 1, t1)
				if k == armSteps-1 {
					mats.stone.AddFlatQuad(u01, u11, u10, u00, 0, 0, 1, 1)
				}

				// Glowing cyan vertical LED edge strip embedded along the outer face of each Y-arm.
				stripW0 := w0 + sign*(armThick0+0.04)
				stripW1 := w1 + sign*(armThick1+0.04)
				mvdcAddStrut(mats.accent, path,
					mvdcVec3{sc, y0, stripW0},
					mvdcVec3{sc, y1, stripW1},
					0.065, 0.065, 4)
			}
		}

		// Sleek horizontal cross-cradle beam uniting the Y-arms right beneath the guideway.
		mvdcAddBox(mats.metal, path,
			sc-pylonHalfS*0.72, sc+pylonHalfS*0.72,
			beamBottomY-0.24, beamBottomY,
			-targetArmW, targetArmW, 1, 0.4)
	}

	// 2. Streamlined white concrete/composite elevated guideway hull with beveled aerodynamic side fins.
	sweepSteps := path.stepsForLength(totalLen, cfg.segments*cfg.spans)
	guideProfile := []mvdcProfile2D{
		{w: -halfW * 0.56, y: beamBottomY},
		{w: halfW * 0.56, y: beamBottomY},
		{w: halfW * 0.94, y: beamBottomY + beamDepth*0.48},
		{w: halfW, y: H + 0.48},
		{w: halfW - 0.24, y: H + 0.54},
		{w: halfW - 0.34, y: H - 0.12},
		{w: -halfW + 0.34, y: H - 0.12},
		{w: -halfW + 0.24, y: H + 0.54},
		{w: -halfW, y: H + 0.48},
		{w: -halfW * 0.94, y: beamBottomY + beamDepth*0.48},
	}
	mvdcAddProfileSweep(mats.stone, path, sMin-pylonHalfS, sMax+pylonHalfS, guideProfile, sweepSteps, 0.22)

	// 3. Dark composite guideway running trough and raised central stator spine.
	troughHalfW := math.Max(0.8, halfW-0.38)
	mvdcAddBox(mats.deck, path, sMin-pylonHalfS, sMax+pylonHalfS, H-0.12, H, -troughHalfW, troughHalfW, sweepSteps, 0.25)

	// Dual or single maglev stator trackways.
	trackCenters := []float64{0}
	if W >= 7.0 {
		sep := math.Min(W*0.24, 2.1)
		trackCenters = []float64{-sep, sep}
	}
	for _, tc := range trackCenters {
		// Central composite stator beam.
		mvdcAddBox(mats.deck, path, sMin-pylonHalfS, sMax+pylonHalfS, H, H+0.24, tc-0.46, tc+0.46, sweepSteps, 0.30)
		// Metallic linear induction coil top plate.
		mvdcAddBox(mats.metal, path, sMin-pylonHalfS, sMax+pylonHalfS, H+0.24, H+0.29, tc-0.34, tc+0.34, sweepSteps, 0.40)
		// Continuous glowing cyan electromagnetic induction strips on both flanks of the stator beam.
		for _, sign := range []float64{-1, 1} {
			sw := tc + sign*0.50
			mvdcAddBox(mats.accent, path, sMin-pylonHalfS, sMax+pylonHalfS, H+0.06, H+0.22, sw-0.06, sw+0.06, sweepSteps, 0.40)
		}
	}

	// Anodized metallic trim rails and continuous exterior cyan light strips along the streamlined fairing.
	for _, sign := range []float64{-1, 1} {
		edgeW := sign * (halfW - 0.10)
		mvdcAddBox(mats.metal, path, sMin-pylonHalfS, sMax+pylonHalfS, H+0.52, H+0.60, edgeW-0.06, edgeW+0.06, sweepSteps, 0.4)
		stripW := sign * (halfW + 0.01)
		mvdcAddBox(mats.accent, path, sMin-pylonHalfS, sMax+pylonHalfS,
			beamBottomY+beamDepth*0.64, beamBottomY+beamDepth*0.74,
			stripW-0.04, stripW+0.04, sweepSteps, 0.4)
	}

	if cfg.damage > 0 {
		mvdcAddRubblePile(mats.stone, path, rng, 0, totalLen*0.36, halfW*1.15, int(math.Ceil(cfg.damage*14)))
	}
}

// --- Deterministic PRNG & utility helpers ---

func mvdcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mvdcRNG struct {
	state uint64
}

func mvdcNewRNG(seed int64) *mvdcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mvdcRNG{state: s}
}

func (r *mvdcRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mvdcRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mvdcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mvdcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mvdcCleanZero(v[0]), mvdcCleanZero(v[1]), mvdcCleanZero(v[2])}
}

func mvdcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mvdcParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mvdcSRGBToLinear(float64(r) / 255.0),
		mvdcSRGBToLinear(float64(g) / 255.0),
		mvdcSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mvdcSRGBToLinear(c float64) float64 {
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

func mvdcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshviaduct-*.tmp")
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
