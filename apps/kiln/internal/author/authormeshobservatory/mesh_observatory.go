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
	mobsDefaultPreset         = "modern"
	mobsDefaultRadius         = 4.5
	mobsDefaultBaseHeight     = 5.5
	mobsDefaultDomeRadius     = 4.2
	mobsDefaultSlitOpen       = 0.75
	mobsDefaultTelescopePitch = 38.0
	mobsDefaultDomeYaw        = 25.0
	mobsDefaultSegments       = 28
	mobsDefaultSeed           = int64(1)

	mobsMinSegments = 8
	mobsMaxSegments = 64
)

// MeshObservatoryOptions configures BuildMeshObservatory and WriteMeshObservatoryGLB.
type MeshObservatoryOptions struct {
	Preset         string
	Radius         float64
	BaseHeight     float64
	DomeRadius     float64
	SlitOpen       float64
	TelescopePitch float64
	DomeYaw        float64
	Segments       int
	Seed           int64
	WallColor      string
	DomeColor      string
	MetalColor     string
	GlassColor     string
	AccentColor    string
}

// DefaultMeshObservatoryOptions returns the default procedural observatory generator options.
func DefaultMeshObservatoryOptions() MeshObservatoryOptions {
	return MeshObservatoryOptions{
		Preset:         mobsDefaultPreset,
		Radius:         mobsDefaultRadius,
		BaseHeight:     mobsDefaultBaseHeight,
		DomeRadius:     mobsDefaultDomeRadius,
		SlitOpen:       mobsDefaultSlitOpen,
		TelescopePitch: mobsDefaultTelescopePitch,
		DomeYaw:        mobsDefaultDomeYaw,
		Segments:       mobsDefaultSegments,
		Seed:           mobsDefaultSeed,
	}
}

// MeshObservatoryReport summarizes a BuildMeshObservatory or WriteMeshObservatoryGLB run.
type MeshObservatoryReport struct {
	Output         string     `json:"output,omitempty"`
	Preset         string     `json:"preset"`
	Radius         float64    `json:"radius"`
	BaseHeight     float64    `json:"baseHeight"`
	DomeRadius     float64    `json:"domeRadius"`
	SlitOpen       float64    `json:"slitOpen"`
	TelescopePitch float64    `json:"telescopePitch"`
	DomeYaw        float64    `json:"domeYaw"`
	Segments       int        `json:"segments"`
	Seed           int64      `json:"seed"`
	Vertices       int        `json:"vertices"`
	Triangles      int        `json:"triangles"`
	Submeshes      int        `json:"submeshes"`
	Materials      []string   `json:"materials"`
	BoundsMin      [3]float64 `json:"boundsMin"`
	BoundsMax      [3]float64 `json:"boundsMax"`
}

type mobsPalette struct {
	wallHex     string
	domeHex     string
	metalHex    string
	glassHex    string
	accentHex   string
	wallRough   float32
	wallMetal   float32
	domeRough   float32
	domeMetal   float32
	metalRough  float32
	metalMetal  float32
	glassRough  float32
	glassMetal  float32
	glassEmiss  float32
	accentRough float32
	accentMetal float32
	accentEmiss float32
}

func mobsPresetPalette(preset string) mobsPalette {
	switch preset {
	case "victorian":
		return mobsPalette{
			wallHex:     "#8b5a42", // warm brick and stone masonry
			domeHex:     "#4e8f7b", // patinated copper
			metalHex:    "#b88a3c", // polished brass & wrought iron
			glassHex:    "#2a4a66", // deep optical glass
			accentHex:   "#c8b99e", // carved limestone trim
			wallRough:   0.86,
			wallMetal:   0.04,
			domeRough:   0.42,
			domeMetal:   0.72,
			metalRough:  0.28,
			metalMetal:  0.86,
			glassRough:  0.14,
			glassMetal:  0.10,
			glassEmiss:  0.18,
			accentRough: 0.76,
			accentMetal: 0.08,
			accentEmiss: 0.0,
		}
	case "radio":
		return mobsPalette{
			wallHex:     "#8b8e90", // reinforced concrete bunker
			domeHex:     "#d8dce0", // painted white parabolic reflector
			metalHex:    "#4a525a", // galvanized structural steel truss
			glassHex:    "#22b8cf", // active feed-horn sensor tip
			accentHex:   "#d95f24", // aviation safety orange markings
			wallRough:   0.88,
			wallMetal:   0.05,
			domeRough:   0.38,
			domeMetal:   0.52,
			metalRough:  0.40,
			metalMetal:  0.82,
			glassRough:  0.16,
			glassMetal:  0.15,
			glassEmiss:  0.35,
			accentRough: 0.50,
			accentMetal: 0.12,
			accentEmiss: 0.0,
		}
	case "arcane":
		return mobsPalette{
			wallHex:     "#585468", // dark carved observatory slate
			domeHex:     "#c99d44", // ornate brass armillary ribs
			metalHex:    "#7c6438", // antiqued bronze mountings
			glassHex:    "#5cc8ff", // glowing astral crystal lens
			accentHex:   "#a970ff", // arcane celestial energy rings
			wallRough:   0.84,
			wallMetal:   0.06,
			domeRough:   0.26,
			domeMetal:   0.90,
			metalRough:  0.34,
			metalMetal:  0.84,
			glassRough:  0.10,
			glassMetal:  0.08,
			glassEmiss:  1.15,
			accentRough: 0.22,
			accentMetal: 0.30,
			accentEmiss: 0.85,
		}
	case "scifi":
		return mobsPalette{
			wallHex:     "#3b424d", // armored slate titanium hull
			domeHex:     "#7d8794", // brushed segmented titanium dome
			metalHex:    "#252a32", // dark alloy gunmetal mechanicals
			glassHex:    "#1ee3ff", // cyan holographic emitter core
			accentHex:   "#00d4ff", // cyan targeting strips & holo rings
			wallRough:   0.54,
			wallMetal:   0.55,
			domeRough:   0.30,
			domeMetal:   0.85,
			metalRough:  0.32,
			metalMetal:  0.88,
			glassRough:  0.10,
			glassMetal:  0.10,
			glassEmiss:  1.25,
			accentRough: 0.18,
			accentMetal: 0.25,
			accentEmiss: 1.05,
		}
	default: // "modern"
		return mobsPalette{
			wallHex:     "#dcded9", // white architectural concrete
			domeHex:     "#c8cfd6", // brushed aluminum dome shell
			metalHex:    "#2f353d", // dark optical tube & track rails
			glassHex:    "#1e4a73", // coated optical objective lens & windows
			accentHex:   "#5b646e", // steel railings & annex trim
			wallRough:   0.82,
			wallMetal:   0.04,
			domeRough:   0.28,
			domeMetal:   0.86,
			metalRough:  0.34,
			metalMetal:  0.82,
			glassRough:  0.12,
			glassMetal:  0.12,
			glassEmiss:  0.10,
			accentRough: 0.44,
			accentMetal: 0.68,
			accentEmiss: 0.0,
		}
	}
}

type mobsNormalizedOpts struct {
	preset         string
	radius         float64
	baseHeight     float64
	domeRadius     float64
	slitOpen       float64
	telescopePitch float64
	domeYaw        float64
	segments       int
	seed           int64
	palette        mobsPalette
	wallColor      [3]float64
	domeColor      [3]float64
	metalColor     [3]float64
	glassColor     [3]float64
	accentColor    [3]float64
}

func mobsNormalizeOptions(opts MeshObservatoryOptions) (mobsNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mobsDefaultPreset
	}
	switch preset {
	case "modern", "victorian", "radio", "arcane", "scifi":
	default:
		return mobsNormalizedOpts{}, fmt.Errorf("gen mesh observatory: unsupported preset %q (want modern, victorian, radio, arcane, or scifi)", opts.Preset)
	}

	if !mobsIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mobsNormalizedOpts{}, fmt.Errorf("gen mesh observatory: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mobsIsFinite(opts.BaseHeight) || opts.BaseHeight <= 0 {
		return mobsNormalizedOpts{}, fmt.Errorf("gen mesh observatory: base-height must be finite and > 0, got %v", opts.BaseHeight)
	}
	if !mobsIsFinite(opts.DomeRadius) || opts.DomeRadius <= 0 {
		return mobsNormalizedOpts{}, fmt.Errorf("gen mesh observatory: dome-radius must be finite and > 0, got %v", opts.DomeRadius)
	}
	if !mobsIsFinite(opts.SlitOpen) || opts.SlitOpen < 0 || opts.SlitOpen > 1 {
		return mobsNormalizedOpts{}, fmt.Errorf("gen mesh observatory: slit-open must be in [0, 1], got %v", opts.SlitOpen)
	}
	if !mobsIsFinite(opts.TelescopePitch) || opts.TelescopePitch < 0 || opts.TelescopePitch > 85 {
		return mobsNormalizedOpts{}, fmt.Errorf("gen mesh observatory: telescope-pitch must be in [0, 85], got %v", opts.TelescopePitch)
	}
	if !mobsIsFinite(opts.DomeYaw) || opts.DomeYaw < -360 || opts.DomeYaw > 360 {
		return mobsNormalizedOpts{}, fmt.Errorf("gen mesh observatory: dome-yaw must be in [-360, 360], got %v", opts.DomeYaw)
	}
	if opts.Segments < mobsMinSegments || opts.Segments > mobsMaxSegments {
		return mobsNormalizedOpts{}, fmt.Errorf("gen mesh observatory: segments must be in [%d, %d], got %d", mobsMinSegments, mobsMaxSegments, opts.Segments)
	}

	pal := mobsPresetPalette(preset)

	parseColor := func(override, fallback, label string) ([3]float64, error) {
		raw := strings.TrimSpace(override)
		if raw == "" {
			raw = fallback
		}
		c, err := mobsParseHexRGBLinear(raw)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	wallCol, err := parseColor(opts.WallColor, pal.wallHex, "wall-color")
	if err != nil {
		return mobsNormalizedOpts{}, err
	}
	domeCol, err := parseColor(opts.DomeColor, pal.domeHex, "dome-color")
	if err != nil {
		return mobsNormalizedOpts{}, err
	}
	metalCol, err := parseColor(opts.MetalColor, pal.metalHex, "metal-color")
	if err != nil {
		return mobsNormalizedOpts{}, err
	}
	glassCol, err := parseColor(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mobsNormalizedOpts{}, err
	}
	accentCol, err := parseColor(opts.AccentColor, pal.accentHex, "accent-color")
	if err != nil {
		return mobsNormalizedOpts{}, err
	}

	return mobsNormalizedOpts{
		preset:         preset,
		radius:         opts.Radius,
		baseHeight:     opts.BaseHeight,
		domeRadius:     opts.DomeRadius,
		slitOpen:       opts.SlitOpen,
		telescopePitch: opts.TelescopePitch,
		domeYaw:        opts.DomeYaw,
		segments:       opts.Segments,
		seed:           opts.Seed,
		palette:        pal,
		wallColor:      wallCol,
		domeColor:      domeCol,
		metalColor:     metalCol,
		glassColor:     glassCol,
		accentColor:    accentCol,
	}, nil
}

type mobsBuilder struct {
	wall   *mobsSubmesh
	dome   *mobsSubmesh
	metal  *mobsSubmesh
	glass  *mobsSubmesh
	accent *mobsSubmesh
}

// BuildMeshObservatory constructs a deterministic procedural astronomical observatory landmark model.
func BuildMeshObservatory(opts MeshObservatoryOptions) (*scenemodel.Built, MeshObservatoryReport, error) {
	cfg, err := mobsNormalizeOptions(opts)
	if err != nil {
		return nil, MeshObservatoryReport{}, err
	}

	b := &mobsBuilder{
		wall:   &mobsSubmesh{},
		dome:   &mobsSubmesh{},
		metal:  &mobsSubmesh{},
		glass:  &mobsSubmesh{},
		accent: &mobsSubmesh{},
	}
	rng := mobsNewRNG(cfg.seed)

	switch cfg.preset {
	case "modern":
		mobsBuildModern(cfg, rng, b)
	case "victorian":
		mobsBuildVictorian(cfg, rng, b)
	case "radio":
		mobsBuildRadio(cfg, rng, b)
	case "arcane":
		mobsBuildArcane(cfg, rng, b)
	case "scifi":
		mobsBuildScifi(cfg, rng, b)
	}

	pal := cfg.palette
	type mobsSlotDef struct {
		mesh *mobsSubmesh
		mat  scenemodel.Material
	}
	slots := []mobsSlotDef{
		{
			mesh: b.wall,
			mat: scenemodel.Material{
				Name:      "observatory_wall",
				BaseColor: math3d.Vec4{X: float32(cfg.wallColor[0]), Y: float32(cfg.wallColor[1]), Z: float32(cfg.wallColor[2]), W: 1},
				Roughness: pal.wallRough,
				Metallic:  pal.wallMetal,
			},
		},
		{
			mesh: b.dome,
			mat: scenemodel.Material{
				Name:        "observatory_dome",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.domeColor[0]), Y: float32(cfg.domeColor[1]), Z: float32(cfg.domeColor[2]), W: 1},
				Roughness:   pal.domeRough,
				Metallic:    pal.domeMetal,
			},
		},
		{
			mesh: b.metal,
			mat: scenemodel.Material{
				Name:      "observatory_metal",
				BaseColor: math3d.Vec4{X: float32(cfg.metalColor[0]), Y: float32(cfg.metalColor[1]), Z: float32(cfg.metalColor[2]), W: 1},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
			},
		},
		{
			mesh: b.glass,
			mat: scenemodel.Material{
				Name:      "observatory_glass",
				BaseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 1},
				Roughness: pal.glassRough,
				Metallic:  pal.glassMetal,
				Emissive: math3d.Vec3{
					X: float32(cfg.glassColor[0]) * pal.glassEmiss,
					Y: float32(cfg.glassColor[1]) * pal.glassEmiss,
					Z: float32(cfg.glassColor[2]) * pal.glassEmiss,
				},
			},
		},
		{
			mesh: b.accent,
			mat: scenemodel.Material{
				Name:      "observatory_accent",
				BaseColor: math3d.Vec4{X: float32(cfg.accentColor[0]), Y: float32(cfg.accentColor[1]), Z: float32(cfg.accentColor[2]), W: 1},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
				Emissive: math3d.Vec3{
					X: float32(cfg.accentColor[0]) * pal.accentEmiss,
					Y: float32(cfg.accentColor[1]) * pal.accentEmiss,
					Z: float32(cfg.accentColor[2]) * pal.accentEmiss,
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
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("observatory")
	if err := root.AddChild(node); err != nil {
		return nil, MeshObservatoryReport{}, fmt.Errorf("gen mesh observatory: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"observatory": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "observatory",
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

	rep := MeshObservatoryReport{
		Preset:         cfg.preset,
		Radius:         cfg.radius,
		BaseHeight:     cfg.baseHeight,
		DomeRadius:     cfg.domeRadius,
		SlitOpen:       cfg.slitOpen,
		TelescopePitch: cfg.telescopePitch,
		DomeYaw:        cfg.domeYaw,
		Segments:       cfg.segments,
		Seed:           cfg.seed,
		Vertices:       totalVerts,
		Triangles:      totalTris,
		Submeshes:      len(parts),
		Materials:      matNames,
		BoundsMin:      mobsCleanVec3(bMin),
		BoundsMax:      mobsCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshObservatoryGLB generates a procedural observatory landmark and writes it atomically to outPath.
func WriteMeshObservatoryGLB(outPath string, opts MeshObservatoryOptions) (MeshObservatoryReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshObservatoryReport{}, errors.New("gen mesh observatory: output path is required")
	}

	built, rep, err := BuildMeshObservatory(opts)
	if err != nil {
		return MeshObservatoryReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshObservatoryReport{}, fmt.Errorf("gen mesh observatory: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshObservatoryReport{}, fmt.Errorf("gen mesh observatory: mkdir: %w", err)
	}
	if err := mobsWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshObservatoryReport{}, fmt.Errorf("gen mesh observatory: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Geometry primitives ---

type mobsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mobsSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mobsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mobsSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mobsSubmesh) AddFlatQuad(a, b, c, d mobsVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mobsTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mobsVec3 struct {
	x, y, z float64
}

func mobsAdd(a, b mobsVec3) mobsVec3 { return mobsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mobsSub(a, b mobsVec3) mobsVec3 { return mobsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mobsScale(a mobsVec3, s float64) mobsVec3 { return mobsVec3{a.x * s, a.y * s, a.z * s} }

func mobsCross(a, b mobsVec3) mobsVec3 {
	return mobsVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mobsUnit(a mobsVec3) mobsVec3 {
	nx, ny, nz := mobsNormalize3(a.x, a.y, a.z)
	return mobsVec3{nx, ny, nz}
}

func mobsRotateY(v mobsVec3, rad float64) mobsVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mobsVec3{
		x: v.x*c + v.z*s,
		y: v.y,
		z: -v.x*s + v.z*c,
	}
}

func mobsOrthoBasis(axis mobsVec3) (mobsVec3, mobsVec3, mobsVec3) {
	w := mobsUnit(axis)
	ref := mobsVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mobsVec3{1, 0, 0}
	}
	u := mobsUnit(mobsCross(ref, w))
	v := mobsUnit(mobsCross(w, u))
	return u, v, w
}

type mobsProfilePt struct {
	y float64
	r float64
}

// mobsAddLathe revolves a vertical profile around the Y axis with outward normals and UVs.
func mobsAddLathe(m *mobsSubmesh, pts []mobsProfilePt, segments int, rotOffset float64, flatSides, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}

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
		dy, dr := p1.y-p0.y, p1.r-p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < segments; s++ {
			t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(segments)
			t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			n0x, n0y, n0z := nr*c0, ny, nr*s0
			n1x, n1y, n1z := nr*c1, ny, nr*s1
			if flatSides {
				tm := 0.5 * (t0 + t1)
				cm, sm := math.Cos(tm), math.Sin(tm)
				n0x, n0y, n0z = nr*cm, ny, nr*sm
				n1x, n1y, n1z = n0x, n0y, n0z
			}

			va := m.AddVertex(p0.r*c0, p0.y, p0.r*s0, n0x, n0y, n0z, u0, vCoords[i])
			vb := m.AddVertex(p0.r*c1, p0.y, p0.r*s1, n1x, n1y, n1z, u1, vCoords[i])
			vc := m.AddVertex(p1.r*c1, p1.y, p1.r*s1, n1x, n1y, n1z, u1, vCoords[i+1])
			vd := m.AddVertex(p1.r*c0, p1.y, p1.r*s0, n0x, n0y, n0z, u0, vCoords[i+1])

			if p0.r > 1e-8 || p1.r > 1e-8 {
				m.AddTri(va, vd, vc)
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0, r0 := pts[0].y, pts[0].r
		center := m.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(r0*c, y0, r0*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1, r1 := last.y, last.r
		center := m.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(r1*c, y1, r1*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mobsAddCylinder adds a frustum or polygonal prism from p0 to p1.
func mobsAddCylinder(m *mobsSubmesh, p0, p1 mobsVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mobsSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mobsOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mobsVec3, rad, angle float64) mobsVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mobsAdd(base, mobsAdd(mobsScale(uAxis, rad*c), mobsScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mobsVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mobsAdd(mobsScale(uAxis, c), mobsScale(vAxis, s))
		return mobsUnit(mobsAdd(mobsScale(radDir, nr), mobsScale(wAxis, nw)))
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
		nStart := mobsScale(wAxis, -1)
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

// mobsAddBox adds an axis-aligned box rotated by yawRad around Y, centered at center.
func mobsAddBox(m *mobsSubmesh, center mobsVec3, sx, sy, sz, yawRad float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) mobsVec3 {
		return mobsAdd(center, mobsRotateY(mobsVec3{lx, ly, lz}, yawRad))
	}

	// +X, -X, +Y, -Y, +Z, -Z faces with outward CCW winding.
	m.AddFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), 0, 0, 1, 1)
	m.AddFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), 0, 0, 1, 1)
	m.AddFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), 0, 0, 1, 1)
	m.AddFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), 0, 0, 1, 1)
	m.AddFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), 0, 0, 1, 1)
	m.AddFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), 0, 0, 1, 1)
}

// mobsAddTorus adds a closed torus ring centered at center with normal along axis.
func mobsAddTorus(m *mobsSubmesh, center, axis mobsVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mobsOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mobsVec3, mobsVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mobsAdd(mobsScale(uAxis, ca), mobsScale(vAxis, sa))
		n := mobsUnit(mobsAdd(mobsScale(radDir, cb), mobsScale(wAxis, sb)))
		p := mobsAdd(center, mobsAdd(mobsScale(radDir, majorR+minorR*cb), mobsScale(wAxis, minorR*sb)))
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

// mobsAddSphere adds a UV sphere centered at center with radius r.
func mobsAddSphere(m *mobsSubmesh, center mobsVec3, r float64, segs, rings int) {
	if r <= 0 || segs < 6 || rings < 4 {
		return
	}
	for i := 0; i < rings; i++ {
		p0 := -math.Pi*0.5 + math.Pi*float64(i)/float64(rings)
		p1 := -math.Pi*0.5 + math.Pi*float64(i+1)/float64(rings)
		v0 := float64(i) / float64(rings)
		v1 := float64(i+1) / float64(rings)
		cp0, sp0 := math.Cos(p0), math.Sin(p0)
		cp1, sp1 := math.Cos(p1), math.Sin(p1)

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			n00 := mobsVec3{cp0 * c0, sp0, cp0 * s0}
			n10 := mobsVec3{cp0 * c1, sp0, cp0 * s1}
			n11 := mobsVec3{cp1 * c1, sp1, cp1 * s1}
			n01 := mobsVec3{cp1 * c0, sp1, cp1 * s0}

			va := m.AddVertex(center.x+r*n00.x, center.y+r*n00.y, center.z+r*n00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(center.x+r*n10.x, center.y+r*n10.y, center.z+r*n10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(center.x+r*n11.x, center.y+r*n11.y, center.z+r*n11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(center.x+r*n01.x, center.y+r*n01.y, center.z+r*n01.z, n01.x, n01.y, n01.z, u0, v1)

			if i > 0 {
				m.AddTri(va, vd, vc)
			}
			if i < rings-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

// mobsAddSlitDome builds a thick hemispherical dome shell with an optional vertical observation slit
// oriented toward +Z rotated by yawRad, plus sliding shutter doors and optional standing-seam ribs.
func mobsAddSlitDome(dome, metal *mobsSubmesh, baseY, domeR, thickness, slitOpen, yawRad float64, segs int, faceted bool, ribCount int) {
	rings := segs / 2
	if rings < 8 {
		rings = 8
	}
	if rings > 24 {
		rings = 24
	}
	innerR := domeR - thickness
	if innerR < domeR*0.75 {
		innerR = domeR * 0.75
	}

	// Slit half-width in local X along the front (+Z) hemisphere.
	maxSlitHalf := domeR * 0.28
	slitHalf := maxSlitHalf * slitOpen
	hasSlit := slitOpen > 0.04

	// Local point on hemisphere (phi in [0, pi/2], theta in [0, 2pi], where theta=0 is +Z).
	localPt := func(rad, phi, theta float64) mobsVec3 {
		cp, sp := math.Cos(phi), math.Sin(phi)
		return mobsVec3{
			x: rad * cp * math.Sin(theta),
			y: rad * sp,
			z: rad * cp * math.Cos(theta),
		}
	}
	toWorld := func(p mobsVec3) mobsVec3 {
		r := mobsRotateY(p, yawRad)
		return mobsVec3{r.x, baseY + r.y, r.z}
	}
	rotNorm := func(n mobsVec3) mobsVec3 {
		return mobsUnit(mobsRotateY(n, yawRad))
	}

	// Determine whether a quad cell falls inside the open observation slit.
	inSlit := func(phiMid, thetaMid float64) bool {
		if !hasSlit {
			return false
		}
		p := localPt(domeR, phiMid, thetaMid)
		// Slit runs from base up over the zenith (+Z side and slightly past zenith).
		return p.z > -domeR*0.18 && math.Abs(p.x) < slitHalf
	}

	// Build outer and inner dome shells.
	for i := 0; i < rings; i++ {
		p0 := (math.Pi * 0.5) * float64(i) / float64(rings)
		p1 := (math.Pi * 0.5) * float64(i+1) / float64(rings)
		pMid := 0.5 * (p0 + p1)
		v0 := float64(i) / float64(rings)
		v1 := float64(i+1) / float64(rings)

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			tMid := 0.5 * (t0 + t1)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			if inSlit(pMid, tMid) {
				continue
			}

			// Outer shell corners.
			oa := toWorld(localPt(domeR, p0, t0))
			ob := toWorld(localPt(domeR, p0, t1))
			oc := toWorld(localPt(domeR, p1, t1))
			od := toWorld(localPt(domeR, p1, t0))

			if faceted {
				dome.AddFlatQuad(oa, ob, oc, od, u0, v0, u1, v1)
			} else {
				na := rotNorm(localPt(1, p0, t0))
				nb := rotNorm(localPt(1, p0, t1))
				nc := rotNorm(localPt(1, p1, t1))
				nd := rotNorm(localPt(1, p1, t0))
				va := dome.AddVertex(oa.x, oa.y, oa.z, na.x, na.y, na.z, u0, v0)
				vb := dome.AddVertex(ob.x, ob.y, ob.z, nb.x, nb.y, nb.z, u1, v0)
				vc := dome.AddVertex(oc.x, oc.y, oc.z, nc.x, nc.y, nc.z, u1, v1)
				vd := dome.AddVertex(od.x, od.y, od.z, nd.x, nd.y, nd.z, u0, v1)
				dome.AddTri(va, vb, vc)
				dome.AddTri(va, vc, vd)
			}

			// Inner shell (reversed winding, inward normals) so slit view shows solid interior thickness.
			ia := toWorld(localPt(innerR, p0, t0))
			ib := toWorld(localPt(innerR, p0, t1))
			ic := toWorld(localPt(innerR, p1, t1))
			id := toWorld(localPt(innerR, p1, t0))
			dome.AddFlatQuad(ia, id, ic, ib, u0, v0, u1, v1)
		}
	}

	// Slit track rails & sliding shutter doors along the slit edges.
	shutterArcSteps := 14
	railR := math.Max(domeR*0.022, 0.04)
	for _, sign := range []float64{-1, 1} {
		// Fixed slit arch rail bounding the maximum slit opening.
		railX := sign * (maxSlitHalf + railR*0.9)
		archR := math.Sqrt(math.Max(domeR*domeR-railX*railX, 0.01))
		for k := 0; k < shutterArcSteps; k++ {
			a0 := (math.Pi * 0.62) * float64(k) / float64(shutterArcSteps)
			a1 := (math.Pi * 0.62) * float64(k+1) / float64(shutterArcSteps)
			q0 := toWorld(mobsVec3{railX, (archR + railR*0.5) * math.Sin(a0), (archR + railR*0.5) * math.Cos(a0)})
			q1 := toWorld(mobsVec3{railX, (archR + railR*0.5) * math.Sin(a1), (archR + railR*0.5) * math.Cos(a1)})
			mobsAddCylinder(metal, q0, q1, railR, railR, 6, 0, true, k == 0, k == shutterArcSteps-1)
		}

		// Sliding curved shutter panel shifted laterally by slitOpen.
		panelOffset := sign * (slitHalf + maxSlitHalf*0.52)
		panelW := maxSlitHalf * 0.88
		panelR := domeR + thickness*0.65
		for k := 0; k < shutterArcSteps; k++ {
			a0 := (math.Pi * 0.58) * float64(k) / float64(shutterArcSteps)
			a1 := (math.Pi * 0.58) * float64(k+1) / float64(shutterArcSteps)
			xIn := panelOffset - sign*panelW*0.5
			xOut := panelOffset + sign*panelW*0.5
			rIn := math.Sqrt(math.Max(panelR*panelR-xIn*xIn, 0.01))
			rOut := math.Sqrt(math.Max(panelR*panelR-xOut*xOut, 0.01))

			p00 := toWorld(mobsVec3{xIn, rIn * math.Sin(a0), rIn * math.Cos(a0)})
			p10 := toWorld(mobsVec3{xOut, rOut * math.Sin(a0), rOut * math.Cos(a0)})
			p11 := toWorld(mobsVec3{xOut, rOut * math.Sin(a1), rOut * math.Cos(a1)})
			p01 := toWorld(mobsVec3{xIn, rIn * math.Sin(a1), rIn * math.Cos(a1)})
			if sign > 0 {
				dome.AddFlatQuad(p00, p10, p11, p01, 0, float64(k)/float64(shutterArcSteps), 1, float64(k+1)/float64(shutterArcSteps))
				dome.AddFlatQuad(p00, p01, p11, p10, 0, float64(k)/float64(shutterArcSteps), 1, float64(k+1)/float64(shutterArcSteps))
			} else {
				dome.AddFlatQuad(p10, p00, p01, p11, 0, float64(k)/float64(shutterArcSteps), 1, float64(k+1)/float64(shutterArcSteps))
				dome.AddFlatQuad(p10, p11, p01, p00, 0, float64(k)/float64(shutterArcSteps), 1, float64(k+1)/float64(shutterArcSteps))
			}
		}
	}

	// Optional standing-seam exterior ribs (used on Victorian copper and Sci-Fi segmented domes).
	if ribCount > 0 {
		ribR := math.Max(domeR*0.014, 0.025)
		ribSteps := 10
		for r := 0; r < ribCount; r++ {
			theta := 2.0 * math.Pi * float64(r) / float64(ribCount)
			for k := 0; k < ribSteps; k++ {
				p0 := (math.Pi * 0.48) * float64(k) / float64(ribSteps)
				p1 := (math.Pi * 0.48) * float64(k+1) / float64(ribSteps)
				if inSlit(0.5*(p0+p1), theta) {
					continue
				}
				q0 := toWorld(localPt(domeR+ribR*0.3, p0, theta))
				q1 := toWorld(localPt(domeR+ribR*0.3, p1, theta))
				mobsAddCylinder(metal, q0, q1, ribR, ribR, 6, 0, true, k == 0, k == ribSteps-1)
			}
		}
	}
}

// mobsAddRailing places a circular perimeter railing with posts, top rail, and mid rail.
func mobsAddRailing(m *mobsSubmesh, deckY, radius, railH float64, postCount, segs int) {
	if postCount < 6 || railH <= 0 || radius <= 0 {
		return
	}
	postR := math.Max(railH*0.032, 0.025)
	mobsAddTorus(m, mobsVec3{0, deckY + railH, 0}, mobsVec3{0, 1, 0}, radius, postR*1.15, segs, 6)
	mobsAddTorus(m, mobsVec3{0, deckY + railH*0.52, 0}, mobsVec3{0, 1, 0}, radius, postR*0.78, segs, 6)

	for i := 0; i < postCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(postCount)
		px := radius * math.Cos(a)
		pz := radius * math.Sin(a)
		mobsAddCylinder(m, mobsVec3{px, deckY, pz}, mobsVec3{px, deckY + railH, pz}, postR, postR*0.92, 6, a, true, false, true)
	}
}

// mobsAddTelescope constructs a fork-mounted astronomical telescope assembly aimed along (yawRad, pitchRad).
func mobsAddTelescope(metal, glass, accent *mobsSubmesh, pivot mobsVec3, yawRad, pitchRad, tubeLen, tubeR float64, segs int) {
	tSegs := segs
	if tSegs > 20 {
		tSegs = 20
	}
	if tSegs < 10 {
		tSegs = 10
	}

	// Direction vector along telescope optical axis (+Z tilted up by pitch, rotated by yaw).
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	dirLocal := mobsVec3{0, sp, cp}
	dir := mobsUnit(mobsRotateY(dirLocal, yawRad))
	side := mobsUnit(mobsRotateY(mobsVec3{1, 0, 0}, yawRad))
	up := mobsUnit(mobsCross(dir, side))

	// Central pedestal & twin fork mount arms.
	pedBase := mobsVec3{pivot.x, math.Max(0, pivot.y-tubeR*2.4), pivot.z}
	mobsAddCylinder(metal, pedBase, mobsVec3{pivot.x, pivot.y - tubeR*1.1, pivot.z}, tubeR*0.85, tubeR*0.62, 12, yawRad, false, true, true)
	for _, sign := range []float64{-1, 1} {
		armBot := mobsAdd(mobsVec3{pivot.x, pivot.y - tubeR*1.15, pivot.z}, mobsScale(side, sign*tubeR*1.25))
		armTop := mobsAdd(pivot, mobsScale(side, sign*tubeR*1.25))
		mobsAddCylinder(metal, mobsVec3{pivot.x, pivot.y - tubeR*1.15, pivot.z}, armBot, tubeR*0.24, tubeR*0.22, 8, 0, false, true, true)
		mobsAddCylinder(metal, armBot, armTop, tubeR*0.24, tubeR*0.20, 8, 0, false, true, true)
		// Trunnion hub cap.
		hubOut := mobsAdd(armTop, mobsScale(side, sign*tubeR*0.22))
		mobsAddCylinder(accent, armTop, hubOut, tubeR*0.30, tubeR*0.26, 10, 0, false, false, true)
	}

	// Main optical tube (rear counterweight cell -> primary barrel -> dew shield -> objective lens).
	pRear := mobsAdd(pivot, mobsScale(dir, -tubeLen*0.32))
	pMid := mobsAdd(pivot, mobsScale(dir, tubeLen*0.44))
	pDew := mobsAdd(pivot, mobsScale(dir, tubeLen*0.68))
	pLens := mobsAdd(pivot, mobsScale(dir, tubeLen*0.64))

	mobsAddCylinder(metal, pRear, pMid, tubeR*1.04, tubeR*0.92, tSegs, 0, false, true, true)
	mobsAddCylinder(accent, mobsAdd(pivot, mobsScale(dir, -tubeLen*0.08)), mobsAdd(pivot, mobsScale(dir, tubeLen*0.08)), tubeR*1.12, tubeR*1.12, tSegs, 0, false, true, true)
	mobsAddCylinder(metal, pMid, pDew, tubeR*1.02, tubeR*1.06, tSegs, 0, false, true, false)

	// Coated objective lens disc inside the dew shield.
	mobsAddCylinder(glass, pLens, mobsAdd(pLens, mobsScale(dir, tubeR*0.18)), tubeR*0.90, tubeR*0.86, tSegs, 0, false, true, true)

	// Eyepiece focuser at rear.
	pEye := mobsAdd(pRear, mobsScale(dir, -tubeLen*0.14))
	mobsAddCylinder(accent, pRear, pEye, tubeR*0.34, tubeR*0.24, 10, 0, false, false, true)

	// Parallel finder scope mounted on top of the main tube.
	finderOff := mobsScale(up, tubeR*1.28)
	fStart := mobsAdd(mobsAdd(pivot, mobsScale(dir, -tubeLen*0.08)), finderOff)
	fEnd := mobsAdd(mobsAdd(pivot, mobsScale(dir, tubeLen*0.34)), finderOff)
	mobsAddCylinder(accent, fStart, fEnd, tubeR*0.20, tubeR*0.22, 10, 0, false, true, true)
	mobsAddCylinder(glass, fEnd, mobsAdd(fEnd, mobsScale(dir, tubeR*0.06)), tubeR*0.18, tubeR*0.16, 10, 0, false, false, true)
	// Finder brackets.
	for _, frac := range []float64{0.02, 0.24} {
		bTube := mobsAdd(pivot, mobsScale(dir, tubeLen*frac))
		bFind := mobsAdd(bTube, finderOff)
		mobsAddCylinder(metal, bTube, bFind, tubeR*0.08, tubeR*0.08, 6, 0, true, false, false)
	}
}

// mobsAddParabolicDish builds a thick parabolic reflector dish with backing truss ribs and tripod feed horn.
func mobsAddParabolicDish(dish, metal, glass, accent *mobsSubmesh, pivot mobsVec3, yawRad, pitchRad, dishR float64, segs int) {
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	axis := mobsUnit(mobsRotateY(mobsVec3{0, sp, cp}, yawRad))
	uAxis, vAxis, wAxis := mobsOrthoBasis(axis)

	depth := dishR * 0.30
	thick := math.Max(dishR*0.045, 0.08)
	rings := 8
	if segs > 36 {
		rings = 10
	}

	dishPt := func(rFrac, theta, backOffset float64) mobsVec3 {
		r := dishR * rFrac
		z := depth*(rFrac*rFrac) - backOffset
		c, s := math.Cos(theta), math.Sin(theta)
		radVec := mobsAdd(mobsScale(uAxis, r*c), mobsScale(vAxis, r*s))
		return mobsAdd(pivot, mobsAdd(radVec, mobsScale(wAxis, z)))
	}

	for i := 0; i < rings; i++ {
		f0 := float64(i) / float64(rings)
		f1 := float64(i+1) / float64(rings)
		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			// Front concave reflector surface.
			fa := dishPt(f0, t0, 0)
			fb := dishPt(f0, t1, 0)
			fc := dishPt(f1, t1, 0)
			fd := dishPt(f1, t0, 0)
			if i == 0 {
				nx, ny, nz := mobsTriNormal(fa.x, fa.y, fa.z, fd.x, fd.y, fd.z, fc.x, fc.y, fc.z)
				ia := dish.AddVertex(fa.x, fa.y, fa.z, nx, ny, nz, 0.5, 0)
				id := dish.AddVertex(fd.x, fd.y, fd.z, nx, ny, nz, u0, f1)
				ic := dish.AddVertex(fc.x, fc.y, fc.z, nx, ny, nz, u1, f1)
				dish.AddTri(ia, id, ic)
			} else {
				dish.AddFlatQuad(fa, fd, fc, fb, u0, f0, u1, f1)
			}

			// Back convex structural shell.
			ba := dishPt(f0, t0, thick)
			bb := dishPt(f0, t1, thick)
			bc := dishPt(f1, t1, thick)
			bd := dishPt(f1, t0, thick)
			if i == 0 {
				nx, ny, nz := mobsTriNormal(ba.x, ba.y, ba.z, bc.x, bc.y, bc.z, bd.x, bd.y, bd.z)
				ia := metal.AddVertex(ba.x, ba.y, ba.z, nx, ny, nz, 0.5, 0)
				ic := metal.AddVertex(bc.x, bc.y, bc.z, nx, ny, nz, u1, f1)
				id := metal.AddVertex(bd.x, bd.y, bd.z, nx, ny, nz, u0, f1)
				metal.AddTri(ia, ic, id)
			} else {
				metal.AddFlatQuad(ba, bb, bc, bd, u0, f0, u1, f1)
			}

			// Outer rim closing strip.
			if i == rings-1 {
				accent.AddFlatQuad(fd, bd, bc, fc, u0, 0, u1, 1)
			}
		}
	}

	// Radial backing truss ribs behind the dish.
	ribCount := 8
	ribR := math.Max(dishR*0.025, 0.04)
	hubBack := mobsAdd(pivot, mobsScale(wAxis, -thick*2.2))
	mobsAddCylinder(metal, hubBack, pivot, dishR*0.20, dishR*0.24, 12, 0, false, true, false)
	for r := 0; r < ribCount; r++ {
		theta := 2.0 * math.Pi * float64(r) / float64(ribCount)
		rimPt := dishPt(0.92, theta, thick*1.2)
		mobsAddCylinder(metal, hubBack, rimPt, ribR, ribR*0.75, 6, 0, true, false, true)
	}

	// Tripod feed-horn receiver at the focal point.
	focalDist := dishR * 0.62
	feedBase := mobsAdd(pivot, mobsScale(wAxis, focalDist))
	feedTip := mobsAdd(pivot, mobsScale(wAxis, focalDist-dishR*0.14))
	feedCap := mobsAdd(pivot, mobsScale(wAxis, focalDist+dishR*0.10))

	legR := math.Max(dishR*0.024, 0.035)
	for i := 0; i < 3; i++ {
		theta := 2.0*math.Pi*float64(i)/3.0 + math.Pi/6.0
		anchor := dishPt(0.66, theta, 0)
		mobsAddCylinder(metal, anchor, feedBase, legR, legR*0.8, 6, 0, true, true, true)
	}
	mobsAddCylinder(accent, feedTip, feedCap, dishR*0.10, dishR*0.14, 12, 0, false, true, true)
	mobsAddSphere(glass, feedTip, dishR*0.075, 10, 6)
}

// --- Preset builders ---

// mobsBuildModern builds a modern concrete drum + rotating aluminum dome with open slit,
// protruding optical telescope, perimeter observation deck railing, and side control annex.
func mobsBuildModern(cfg mobsNormalizedOpts, rng *mobsRNG, b *mobsBuilder) {
	R := cfg.radius
	H := cfg.baseHeight
	domeR := cfg.domeRadius
	segs := cfg.segments
	yawRad := cfg.domeYaw * math.Pi / 180.0
	pitchRad := cfg.telescopePitch * math.Pi / 180.0

	// Grounded concrete foundation plinth & cylindrical drum building.
	drumProfile := []mobsProfilePt{
		{y: 0.0, r: R * 1.12},
		{y: H * 0.08, r: R * 1.12},
		{y: H * 0.10, r: R * 1.03},
		{y: H * 0.48, r: R * 1.01},
		{y: H * 0.50, r: R * 0.98},
		{y: H * 0.52, r: R * 1.01},
		{y: H * 0.88, r: R * 1.00},
		// Cantilevered perimeter observation deck slab.
		{y: H * 0.90, r: R * 1.18},
		{y: H * 0.96, r: R * 1.18},
		{y: H * 0.97, r: R * 0.98},
		{y: H * 1.00, r: domeR * 1.02},
	}
	mobsAddLathe(b.wall, drumProfile, segs, 0, false, true, true)

	// Structural vertical concrete pilasters around the drum.
	pilasterCount := 12
	for i := 0; i < pilasterCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(pilasterCount)
		px := R * 1.01 * math.Cos(a)
		pz := R * 1.01 * math.Sin(a)
		mobsAddBox(b.wall, mobsVec3{px, H * 0.49, pz}, R*0.08, H*0.78, R*0.10, -a)
	}

	// Perimeter observation deck safety railing.
	mobsAddRailing(b.accent, H*0.96, R*1.15, math.Min(H*0.20, 1.15), 24, segs)

	// Rotating steel dome track collar.
	mobsAddTorus(b.metal, mobsVec3{0, H * 1.00, 0}, mobsVec3{0, 1, 0}, domeR*1.01, math.Max(domeR*0.032, 0.07), segs, 8)

	// Rotating brushed aluminum hemisphere dome with open shutter slit.
	mobsAddSlitDome(b.dome, b.metal, H*1.00, domeR, domeR*0.06, cfg.slitOpen, yawRad, segs, false, 0)

	// Protruding optical reflector/refractor telescope tube mounted inside dome.
	pivot := mobsVec3{0, H*1.00 + domeR*0.26, 0}
	tubeLen := domeR * (1.28 + 0.16*cfg.slitOpen)
	mobsAddTelescope(b.metal, b.glass, b.accent, pivot, yawRad, pitchRad, tubeLen, domeR*0.16, segs)

	// Side control annex wing (azimuth subtly nudged by seed).
	annexYaw := -math.Pi*0.72 + (rng.Float64()-0.5)*0.22
	annexW := R * 0.92
	annexH := H * 0.54
	annexD := R * 0.78
	annexCenter := mobsRotateY(mobsVec3{0, annexH * 0.5, R*0.92 + annexD*0.36}, annexYaw)
	mobsAddBox(b.wall, annexCenter, annexW, annexH, annexD, annexYaw)
	// Annex roof parapet cap.
	roofCap := mobsRotateY(mobsVec3{0, annexH + H*0.025, R*0.92 + annexD*0.36}, annexYaw)
	mobsAddBox(b.accent, roofCap, annexW*1.04, H*0.05, annexD*1.04, annexYaw)
	// Annex panoramic control-room window & entry door.
	winCenter := mobsRotateY(mobsVec3{0, annexH * 0.62, R*0.92 + annexD*0.86 + 0.03}, annexYaw)
	mobsAddBox(b.glass, winCenter, annexW*0.72, annexH*0.30, 0.08, annexYaw)
	doorCenter := mobsRotateY(mobsVec3{-annexW * 0.25, annexH * 0.24, R*0.92 + annexD*0.86 + 0.02}, annexYaw)
	mobsAddBox(b.metal, doorCenter, annexW*0.22, annexH*0.46, 0.07, annexYaw)

	// Rooftop telemetry antenna on the annex.
	antBase := mobsRotateY(mobsVec3{annexW * 0.28, annexH + H*0.05, R*0.92 + annexD*0.30}, annexYaw)
	antTop := mobsVec3{antBase.x, antBase.y + H*0.32, antBase.z}
	mobsAddCylinder(b.metal, antBase, antTop, 0.04, 0.02, 6, 0, true, false, true)
	mobsAddSphere(b.accent, antTop, 0.07, 8, 5)
}

// mobsBuildVictorian builds a stone & brick masonry rotunda with ribbed patinated copper dome,
// arched windows, brass telescope barrel, and wrought-iron balcony.
func mobsBuildVictorian(cfg mobsNormalizedOpts, rng *mobsRNG, b *mobsBuilder) {
	R := cfg.radius
	H := cfg.baseHeight
	domeR := cfg.domeRadius
	segs := cfg.segments
	yawRad := cfg.domeYaw * math.Pi / 180.0
	pitchRad := cfg.telescopePitch * math.Pi / 180.0

	// Stepped masonry plinth + rotunda wall + upper entablature.
	wallProfile := []mobsProfilePt{
		{y: 0.0, r: R * 1.15},
		{y: H * 0.09, r: R * 1.15},
		{y: H * 0.12, r: R * 1.07},
		{y: H * 0.16, r: R * 1.00},
		{y: H * 0.84, r: R * 0.99},
		{y: H * 0.88, r: R * 1.05},
		{y: H * 0.94, r: R * 1.03},
		{y: H * 1.00, r: domeR * 1.02},
	}
	mobsAddLathe(b.wall, wallProfile, segs, 0, false, true, true)

	// Carved limestone belt courses & cornice rings.
	for _, yf := range []float64{0.15, 0.52, 0.86, 0.95} {
		mobsAddTorus(b.accent, mobsVec3{0, H * yf, 0}, mobsVec3{0, 1, 0}, R*1.03, math.Max(R*0.028, 0.06), segs, 8)
	}

	// Cantilevered balcony deck & wrought-iron balustrade.
	balcY := H * 0.86
	balcR := R * 1.22
	balcProfile := []mobsProfilePt{
		{y: balcY - H*0.04, r: R * 1.02},
		{y: balcY, r: balcR},
		{y: balcY + H*0.035, r: balcR},
		{y: balcY + H*0.035, r: R * 1.02},
	}
	mobsAddLathe(b.accent, balcProfile, segs, 0, false, false, true)
	mobsAddRailing(b.metal, balcY+H*0.035, balcR*0.97, math.Min(H*0.19, 1.05), 28, segs)

	// Decorative corbel brackets under the balcony.
	corbelCount := 16
	for i := 0; i < corbelCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(corbelCount)
		c0 := mobsVec3{R * 0.98 * math.Cos(a), balcY - H*0.13, R * 0.98 * math.Sin(a)}
		c1 := mobsVec3{balcR * 0.92 * math.Cos(a), balcY - H*0.01, balcR * 0.92 * math.Sin(a)}
		mobsAddCylinder(b.accent, c0, c1, R*0.035, R*0.045, 6, a, true, true, true)
	}

	// Arched windows spaced around the rotunda + grand arched entry door.
	winCount := 8
	winAngleOff := rng.Float64() * 0.15
	for i := 0; i < winCount; i++ {
		a := winAngleOff + 2.0*math.Pi*float64(i)/float64(winCount)
		wx := R * 1.00 * math.Sin(a)
		wz := R * 1.00 * math.Cos(a)
		if i == 0 {
			// Grand arched entrance portal at ground level.
			doorH := H * 0.42
			frameH := doorH * 1.08
			doorW := R * 0.34
			mobsAddBox(b.accent, mobsVec3{wx * 1.03, frameH * 0.5, wz * 1.03}, doorW*1.28, frameH, R*0.14, a)
			mobsAddBox(b.metal, mobsVec3{wx * 1.05, doorH * 0.5, wz * 1.05}, doorW, doorH, R*0.12, a)
			continue
		}
		// Upper & lower arched windows.
		winW := R * 0.24
		winH := H * 0.25
		winY := H * 0.68
		mobsAddBox(b.accent, mobsVec3{wx * 1.02, winY, wz * 1.02}, winW*1.22, winH*1.12, R*0.09, a)
		mobsAddBox(b.glass, mobsVec3{wx * 1.04, winY, wz * 1.04}, winW, winH, R*0.08, a)
		// Arch fanlight cap.
		archPos := mobsVec3{wx * 1.03, winY + winH*0.52, wz * 1.03}
		mobsAddCylinder(b.accent, mobsAdd(archPos, mobsRotateY(mobsVec3{0, 0, -R * 0.04}, a)), mobsAdd(archPos, mobsRotateY(mobsVec3{0, 0, R * 0.05}, a)), winW*0.58, winW*0.58, 10, 0, false, true, true)
	}

	// Ribbed patinated copper dome with standing-seam ribs and open shutter slit.
	mobsAddSlitDome(b.dome, b.metal, H*1.00, domeR, domeR*0.065, cfg.slitOpen, yawRad, segs, false, 16)

	// Brass refractor telescope barrel protruding through the slit.
	pivot := mobsVec3{0, H*1.00 + domeR*0.24, 0}
	tubeLen := domeR * (1.36 + 0.18*cfg.slitOpen)
	mobsAddTelescope(b.metal, b.glass, b.accent, pivot, yawRad, pitchRad, tubeLen, domeR*0.14, segs)
}

// mobsBuildRadio builds a concrete bunker base supporting a steerable lattice truss pedestal
// and giant parabolic radio dish with tripod feed horn.
func mobsBuildRadio(cfg mobsNormalizedOpts, rng *mobsRNG, b *mobsBuilder) {
	R := cfg.radius
	H := cfg.baseHeight
	dishR := cfg.domeRadius
	segs := cfg.segments
	yawRad := cfg.domeYaw * math.Pi / 180.0
	pitchRad := cfg.telescopePitch * math.Pi / 180.0

	// Heavy sloped octagonal reinforced concrete bunker base (grounded at Y = 0).
	bunkerProfile := []mobsProfilePt{
		{y: 0.0, r: R * 1.18},
		{y: H * 0.16, r: R * 1.12},
		{y: H * 0.62, r: R * 0.94},
		{y: H * 0.68, r: R * 0.98},
		{y: H * 0.74, r: R * 0.98},
		{y: H * 0.76, r: R * 0.62},
		// Concrete central pier rising to the azimuth turntable.
		{y: H * 1.00, r: R * 0.52},
	}
	mobsAddLathe(b.wall, bunkerProfile, 8, math.Pi/8.0, true, true, true)

	// Bunker blast door and equipment louver boxes.
	doorYaw := math.Pi + (rng.Float64()-0.5)*0.20
	doorPos := mobsRotateY(mobsVec3{0, H * 0.24, R * 0.99}, doorYaw)
	mobsAddBox(b.metal, doorPos, R*0.36, H*0.44, R*0.16, doorYaw)
	// Safety handrail around bunker roof deck.
	mobsAddRailing(b.accent, H*0.74, R*0.92, math.Min(H*0.16, 1.05), 16, 16)

	// Azimuth turntable ring on top of pier.
	turnY := H * 1.00
	mobsAddCylinder(b.metal, mobsVec3{0, turnY, 0}, mobsVec3{0, turnY + H*0.09, 0}, R*0.58, R*0.55, segs, 0, false, true, true)
	mobsAddTorus(b.accent, mobsVec3{0, turnY + H*0.045, 0}, mobsVec3{0, 1, 0}, R*0.58, math.Max(R*0.024, 0.05), segs, 6)

	// Steerable lattice truss pedestal rotating with domeYaw.
	trussBotY := turnY + H*0.09
	pivotY := trussBotY + dishR*0.62
	pivot := mobsVec3{0, pivotY, 0}

	legR := math.Max(dishR*0.028, 0.05)
	spreadX := R * 0.36
	spreadZ := R * 0.34
	footPts := []mobsVec3{
		mobsRotateY(mobsVec3{-spreadX, trussBotY, -spreadZ}, yawRad),
		mobsRotateY(mobsVec3{spreadX, trussBotY, -spreadZ}, yawRad),
		mobsRotateY(mobsVec3{spreadX, trussBotY, spreadZ}, yawRad),
		mobsRotateY(mobsVec3{-spreadX, trussBotY, spreadZ}, yawRad),
	}
	topL := mobsAdd(pivot, mobsRotateY(mobsVec3{-R * 0.22, 0, 0}, yawRad))
	topR := mobsAdd(pivot, mobsRotateY(mobsVec3{R * 0.22, 0, 0}, yawRad))

	// Four main pyramidal lattice legs + horizontal & X-bracing struts.
	mobsAddCylinder(b.metal, footPts[0], topL, legR, legR*0.85, 6, 0, true, true, true)
	mobsAddCylinder(b.metal, footPts[3], topL, legR, legR*0.85, 6, 0, true, true, true)
	mobsAddCylinder(b.metal, footPts[1], topR, legR, legR*0.85, 6, 0, true, true, true)
	mobsAddCylinder(b.metal, footPts[2], topR, legR, legR*0.85, 6, 0, true, true, true)
	// Elevation axle bar.
	mobsAddCylinder(b.accent, topL, topR, legR*1.4, legR*1.4, 10, 0, false, true, true)
	// Cross braces.
	mid0 := mobsScale(mobsAdd(footPts[0], topL), 0.5)
	mid1 := mobsScale(mobsAdd(footPts[1], topR), 0.5)
	mid2 := mobsScale(mobsAdd(footPts[2], topR), 0.5)
	mid3 := mobsScale(mobsAdd(footPts[3], topL), 0.5)
	mobsAddCylinder(b.metal, mid0, mid1, legR*0.65, legR*0.65, 6, 0, true, false, false)
	mobsAddCylinder(b.metal, mid1, mid2, legR*0.65, legR*0.65, 6, 0, true, false, false)
	mobsAddCylinder(b.metal, mid2, mid3, legR*0.65, legR*0.65, 6, 0, true, false, false)
	mobsAddCylinder(b.metal, mid3, mid0, legR*0.65, legR*0.65, 6, 0, true, false, false)
	mobsAddCylinder(b.metal, footPts[0], mid1, legR*0.55, legR*0.55, 6, 0, true, false, false)
	mobsAddCylinder(b.metal, footPts[1], mid0, legR*0.55, legR*0.55, 6, 0, true, false, false)
	mobsAddCylinder(b.metal, footPts[2], mid3, legR*0.55, legR*0.55, 6, 0, true, false, false)
	mobsAddCylinder(b.metal, footPts[3], mid2, legR*0.55, legR*0.55, 6, 0, true, false, false)

	// Counterweight boom opposite the dish axis.
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	axis := mobsUnit(mobsRotateY(mobsVec3{0, sp, cp}, yawRad))
	cwEnd := mobsAdd(pivot, mobsScale(axis, -dishR*0.42))
	if cwEnd.y < trussBotY+0.25 {
		cwEnd.y = trussBotY + 0.25
	}
	mobsAddCylinder(b.metal, pivot, cwEnd, legR*1.1, legR*0.9, 8, 0, false, false, true)
	mobsAddBox(b.accent, cwEnd, dishR*0.28, dishR*0.18, dishR*0.22, yawRad)

	// Giant parabolic radio dish with tripod feed horn (offset slightly forward along axis so it clears the truss).
	dishPivot := mobsAdd(pivot, mobsScale(axis, dishR*(0.18+0.08*cfg.slitOpen)))
	mobsAddParabolicDish(b.dome, b.metal, b.glass, b.accent, dishPivot, yawRad, pitchRad, dishR, segs)
}

// mobsBuildArcane builds an ornate wizard astronomy tower with open-ribbed brass armillary dome,
// levitating celestial rings, and glowing astral lens.
func mobsBuildArcane(cfg mobsNormalizedOpts, rng *mobsRNG, b *mobsBuilder) {
	R := cfg.radius
	H := cfg.baseHeight
	domeR := cfg.domeRadius
	segs := cfg.segments
	yawRad := cfg.domeYaw * math.Pi / 180.0
	pitchRad := cfg.telescopePitch * math.Pi / 180.0

	// Tapered octagonal/flared wizard astronomy tower shaft grounded at Y = 0.
	towerProfile := []mobsProfilePt{
		{y: 0.0, r: R * 1.18},
		{y: H * 0.10, r: R * 1.10},
		{y: H * 0.22, r: R * 0.94},
		{y: H * 0.72, r: R * 0.84},
		// Corbeled upper observatory gallery.
		{y: H * 0.84, r: R * 1.06},
		{y: H * 0.95, r: R * 1.10},
		{y: H * 1.00, r: domeR * 0.98},
	}
	mobsAddLathe(b.wall, towerProfile, 12, 0, true, true, true)

	// Eight stone flying buttress fins around the lower tower.
	for i := 0; i < 8; i++ {
		a := 2.0 * math.Pi * float64(i) / 8.0
		bx := R * 1.02 * math.Cos(a)
		bz := R * 1.02 * math.Sin(a)
		mobsAddBox(b.wall, mobsVec3{bx, H * 0.22, bz}, R*0.18, H*0.44, R*0.26, -a)
	}

	// Glowing gothic lancet windows around the upper shaft.
	for i := 0; i < 6; i++ {
		a := 2.0*math.Pi*float64(i)/6.0 + math.Pi/6.0
		wx := R * 0.88 * math.Sin(a)
		wz := R * 0.88 * math.Cos(a)
		mobsAddBox(b.glass, mobsVec3{wx, H * 0.56, wz}, R*0.14, H*0.30, R*0.08, a)
		mobsAddBox(b.dome, mobsVec3{wx * 0.99, H * 0.56, wz * 0.99}, R*0.18, H*0.34, R*0.05, a)
	}

	// Upper gallery parapet pillars & brass zodiac ring.
	deckY := H * 0.95
	pillarCount := 10
	for i := 0; i < pillarCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(pillarCount)
		px := R * 1.04 * math.Cos(a)
		pz := R * 1.04 * math.Sin(a)
		mobsAddCylinder(b.wall, mobsVec3{px, deckY, pz}, mobsVec3{px, deckY + H*0.15, pz}, R*0.06, R*0.05, 6, a, true, false, true)
		mobsAddSphere(b.dome, mobsVec3{px, deckY + H*0.17, pz}, R*0.065, 8, 5)
	}

	// Open-ribbed brass armillary dome (meridian arches + equatorial ring, open toward slit).
	domeCenterY := H * 1.00
	ribR := math.Max(domeR*0.032, 0.055)
	mobsAddTorus(b.dome, mobsVec3{0, domeCenterY + ribR, 0}, mobsVec3{0, 1, 0}, domeR, ribR*1.25, segs, 8)
	mobsAddTorus(b.dome, mobsVec3{0, domeCenterY + domeR*0.48, 0}, mobsVec3{0, 1, 0}, domeR*0.87, ribR*0.85, segs, 8)

	ribCount := 8
	arcSteps := 14
	for r := 0; r < ribCount; r++ {
		theta := yawRad + 2.0*math.Pi*float64(r)/float64(ribCount)
		// Leave front observation gap when slitOpen > 0.2.
		rel := math.Mod(2.0*math.Pi*float64(r)/float64(ribCount), 2.0*math.Pi)
		if cfg.slitOpen > 0.2 && (rel < 0.35 || rel > 2.0*math.Pi-0.35) {
			continue
		}
		for k := 0; k < arcSteps; k++ {
			p0 := (math.Pi * 0.49) * float64(k) / float64(arcSteps)
			p1 := (math.Pi * 0.49) * float64(k+1) / float64(arcSteps)
			q0 := mobsVec3{domeR * math.Cos(p0) * math.Sin(theta), domeCenterY + domeR*math.Sin(p0), domeR * math.Cos(p0) * math.Cos(theta)}
			q1 := mobsVec3{domeR * math.Cos(p1) * math.Sin(theta), domeCenterY + domeR*math.Sin(p1), domeR * math.Cos(p1) * math.Cos(theta)}
			mobsAddCylinder(b.dome, q0, q1, ribR, ribR*0.92, 8, 0, false, k == 0, k == arcSteps-1)
		}
	}

	// Crown finial orb at the apex of the armillary dome.
	apexY := domeCenterY + domeR
	mobsAddCylinder(b.dome, mobsVec3{0, apexY - domeR*0.04, 0}, mobsVec3{0, apexY + domeR*0.32, 0}, ribR*1.3, ribR*0.35, 8, 0, false, true, true)
	mobsAddSphere(b.accent, mobsVec3{0, apexY + domeR*0.35, 0}, domeR*0.10, 12, 8)

	// Levitating celestial rings tilted around the upper spire with orbiting spheres.
	levCenter := mobsVec3{0, domeCenterY + domeR*0.58, 0}
	phase := rng.Float64() * math.Pi * 2.0
	ringAxes := []mobsVec3{
		mobsUnit(mobsRotateY(mobsVec3{0.42, 0.85, 0.30}, yawRad+phase)),
		mobsUnit(mobsRotateY(mobsVec3{-0.55, 0.72, -0.42}, yawRad-phase*0.7)),
		mobsUnit(mobsRotateY(mobsVec3{0.20, 0.94, -0.28}, yawRad+phase*1.3)),
	}
	ringRadii := []float64{domeR * 1.18, domeR * 1.32, domeR * 1.46}
	for i := range ringAxes {
		mobsAddTorus(b.accent, levCenter, ringAxes[i], ringRadii[i], ribR*0.65, segs, 6)
		uA, vA, _ := mobsOrthoBasis(ringAxes[i])
		orbAng := phase + float64(i)*2.1
		orbPos := mobsAdd(levCenter, mobsAdd(mobsScale(uA, ringRadii[i]*math.Cos(orbAng)), mobsScale(vA, ringRadii[i]*math.Sin(orbAng))))
		mobsAddSphere(b.glass, orbPos, domeR*0.075, 10, 6)
	}

	// Central ornate astrolabe telescope + glowing astral crystal lens.
	pivot := mobsVec3{0, domeCenterY + domeR*0.26, 0}
	mobsAddTelescope(b.metal, b.glass, b.dome, pivot, yawRad, pitchRad, domeR*1.34, domeR*0.15, segs)
	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	dir := mobsUnit(mobsRotateY(mobsVec3{0, sp, cp}, yawRad))
	astralPos := mobsAdd(pivot, mobsScale(dir, domeR*0.92))
	mobsAddSphere(b.glass, astralPos, domeR*0.14, 14, 10)
}

// mobsBuildScifi builds an armored hexagonal planetary scanner outpost with segmented titanium dome,
// twin sensor arrays, and cyan holographic targeting emitter.
func mobsBuildScifi(cfg mobsNormalizedOpts, rng *mobsRNG, b *mobsBuilder) {
	R := cfg.radius
	H := cfg.baseHeight
	domeR := cfg.domeRadius
	segs := cfg.segments
	yawRad := cfg.domeYaw * math.Pi / 180.0
	pitchRad := cfg.telescopePitch * math.Pi / 180.0

	// Armored hexagonal outpost hull grounded at Y = 0.
	hexProfile := []mobsProfilePt{
		{y: 0.0, r: R * 1.24},
		{y: H * 0.14, r: R * 1.16},
		{y: H * 0.45, r: R * 1.04},
		{y: H * 0.52, r: R * 1.08},
		{y: H * 0.88, r: R * 1.02},
		{y: H * 0.94, r: R * 1.10},
		{y: H * 1.00, r: domeR * 1.02},
	}
	mobsAddLathe(b.wall, hexProfile, 6, math.Pi/6.0, true, true, true)

	// Six heavy armored corner stabilizer buttresses & cyan status strips.
	for i := 0; i < 6; i++ {
		a := math.Pi/6.0 + 2.0*math.Pi*float64(i)/6.0
		bx := R * 1.12 * math.Cos(a)
		bz := R * 1.12 * math.Sin(a)
		mobsAddBox(b.metal, mobsVec3{bx, H * 0.26, bz}, R*0.24, H*0.52, R*0.30, -a)
		// Glowing cyan status strip on each hexagonal face.
		fa := 2.0 * math.Pi * float64(i) / 6.0
		fx := R * 0.95 * math.Cos(fa)
		fz := R * 0.95 * math.Sin(fa)
		mobsAddBox(b.accent, mobsVec3{fx, H * 0.68, fz}, R*0.04, H*0.06, R*0.56, -fa)
	}

	// Reinforced airlock bay protruding from front-left face.
	airYaw := math.Pi + (rng.Float64()-0.5)*0.16
	airPos := mobsRotateY(mobsVec3{0, H * 0.24, R * 1.06}, airYaw)
	mobsAddBox(b.metal, airPos, R*0.52, H*0.48, R*0.42, airYaw)
	airVisor := mobsRotateY(mobsVec3{0, H * 0.28, R*1.28 + 0.02}, airYaw)
	mobsAddBox(b.glass, airVisor, R*0.28, H*0.18, 0.06, airYaw)

	// Armored dome collar ring.
	mobsAddTorus(b.metal, mobsVec3{0, H * 1.00, 0}, mobsVec3{0, 1, 0}, domeR*1.03, math.Max(domeR*0.04, 0.08), 12, 6)

	// Segmented faceted titanium dome with open shutter jaws & armor ribs.
	domeSegs := segs
	if domeSegs > 24 {
		domeSegs = 24
	}
	mobsAddSlitDome(b.dome, b.metal, H*1.00, domeR, domeR*0.08, cfg.slitOpen, yawRad, domeSegs, true, 12)

	// Twin flanking sensor array pylons mounted on the hexagonal deck wings.
	for _, sign := range []float64{-1, 1} {
		pylonBase := mobsRotateY(mobsVec3{sign * R * 1.04, H * 0.92, -R * 0.18}, yawRad)
		pylonTop := mobsVec3{pylonBase.x, pylonBase.y + domeR*0.72, pylonBase.z}
		mobsAddCylinder(b.metal, pylonBase, pylonTop, R*0.08, R*0.055, 6, yawRad, true, true, true)
		// Sensor pod box + glowing scanner lens + vertical antenna whip.
		mobsAddBox(b.dome, pylonTop, R*0.26, R*0.22, R*0.34, yawRad)
		podFront := mobsAdd(pylonTop, mobsRotateY(mobsVec3{0, 0, R * 0.18}, yawRad))
		mobsAddSphere(b.glass, podFront, R*0.08, 10, 6)
		mobsAddCylinder(b.metal, pylonTop, mobsVec3{pylonTop.x, pylonTop.y + domeR*0.48, pylonTop.z}, R*0.022, R*0.01, 6, 0, true, false, true)
	}

	// Main deep-space scanner emitter cannon + cyan holographic targeting rings.
	pivot := mobsVec3{0, H*1.00 + domeR*0.28, 0}
	mobsAddTelescope(b.metal, b.glass, b.accent, pivot, yawRad, pitchRad, domeR*1.32, domeR*0.17, segs)

	cp, sp := math.Cos(pitchRad), math.Sin(pitchRad)
	dir := mobsUnit(mobsRotateY(mobsVec3{0, sp, cp}, yawRad))
	for i := 1; i <= 3; i++ {
		dist := domeR * (0.96 + float64(i)*0.24)
		ringCenter := mobsAdd(pivot, mobsScale(dir, dist))
		ringR := domeR * (0.14 + float64(i)*0.07)
		mobsAddTorus(b.accent, ringCenter, dir, ringR, math.Max(domeR*0.012, 0.025), 18, 6)
	}
}

// --- Math, PRNG, color, and atomic file helpers ---

func mobsTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mobsNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mobsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mobsRNG struct {
	state uint64
}

func mobsNewRNG(seed int64) *mobsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mobsRNG{state: s}
}

func (r *mobsRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mobsRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mobsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mobsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mobsCleanZero(v[0]), mobsCleanZero(v[1]), mobsCleanZero(v[2])}
}

func mobsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mobsParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mobsSRGBToLinear(float64(r) / 255.0),
		mobsSRGBToLinear(float64(g) / 255.0),
		mobsSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mobsSRGBToLinear(c float64) float64 {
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

func mobsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshobservatory-*.tmp")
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
