package authormeshpotion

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
	mpstDefaultPreset    = "classical"
	mpstDefaultColumns   = 4
	mpstDefaultSteps     = 4
	mpstDefaultFlagpole  = true
	mpstDefaultMailboxes = 2
	mpstDefaultSegments  = 16
	mpstDefaultSeed      = int64(1)

	mpstMinColumns   = 2
	mpstMaxColumns   = 8
	mpstMinSteps     = 1
	mpstMaxSteps     = 8
	mpstMinMailboxes = 0
	mpstMaxMailboxes = 4
	mpstMinSegments  = 8
	mpstMaxSegments  = 48
)

// MeshPostofficeOptions configures BuildMeshPostoffice and WriteMeshPostofficeGLB.
type MeshPostofficeOptions struct {
	Preset      string
	Width       float64
	Depth       float64
	Height      float64
	Columns     int
	Steps       int
	Flagpole    bool
	Mailboxes   int
	Segments    int
	Seed        int64
	WallColor   string
	RoofColor   string
	TrimColor   string
	AccentColor string
	GlassColor  string
}

// DefaultMeshPostofficeOptions returns the default procedural post office building generator options.
func DefaultMeshPostofficeOptions() MeshPostofficeOptions {
	return MeshPostofficeOptions{
		Preset:    mpstDefaultPreset,
		Width:     0,
		Depth:     0,
		Height:    0,
		Columns:   mpstDefaultColumns,
		Steps:     mpstDefaultSteps,
		Flagpole:  mpstDefaultFlagpole,
		Mailboxes: mpstDefaultMailboxes,
		Segments:  mpstDefaultSegments,
		Seed:      mpstDefaultSeed,
	}
}

// MeshPostofficeReport summarizes a BuildMeshPostoffice or WriteMeshPostofficeGLB run.
type MeshPostofficeReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Columns     int        `json:"columns"`
	Steps       int        `json:"steps"`
	Flagpole    bool       `json:"flagpole"`
	Mailboxes   int        `json:"mailboxes"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	WallColor   string     `json:"wallColor"`
	RoofColor   string     `json:"roofColor"`
	TrimColor   string     `json:"trimColor"`
	AccentColor string     `json:"accentColor"`
	GlassColor  string     `json:"glassColor"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mpstPresetSpec struct {
	width       float64
	depth       float64
	height      float64
	wallHex     string
	roofHex     string
	trimHex     string
	accentHex   string
	doorHex     string
	glassHex    string
	wallRough   float32
	wallMetal   float32
	roofRough   float32
	roofMetal   float32
	trimRough   float32
	trimMetal   float32
	accentRough float32
	accentMetal float32
	doorRough   float32
	doorMetal   float32
	glassRough  float32
	glassMetal  float32
}

func mpstPresetDefaults(preset string) (mpstPresetSpec, bool) {
	switch preset {
	case "classical":
		return mpstPresetSpec{
			width: 16.0, depth: 11.0, height: 8.8,
			wallHex: "#d8d1c2", roofHex: "#4a5159", trimHex: "#ebe5d8",
			accentHex: "#1c4a82", doorHex: "#5c4328", glassHex: "#f2d699",
			wallRough: 0.78, wallMetal: 0.0,
			roofRough: 0.56, roofMetal: 0.18,
			trimRough: 0.66, trimMetal: 0.04,
			accentRough: 0.34, accentMetal: 0.42,
			doorRough: 0.36, doorMetal: 0.52,
			glassRough: 0.12, glassMetal: 0.10,
		}, true
	case "village":
		return mpstPresetSpec{
			width: 9.2, depth: 7.4, height: 5.6,
			wallHex: "#9b4738", roofHex: "#3e464e", trimHex: "#f0ece2",
			accentHex: "#c2302a", doorHex: "#3b5e4c", glassHex: "#f5dc9e",
			wallRough: 0.84, wallMetal: 0.0,
			roofRough: 0.68, roofMetal: 0.06,
			trimRough: 0.52, trimMetal: 0.0,
			accentRough: 0.38, accentMetal: 0.28,
			doorRough: 0.46, doorMetal: 0.08,
			glassRough: 0.14, glassMetal: 0.08,
		}, true
	case "frontier":
		return mpstPresetSpec{
			width: 8.4, depth: 7.2, height: 5.8,
			wallHex: "#8c6845", roofHex: "#554233", trimHex: "#5d432c",
			accentHex: "#c8963e", doorHex: "#4a3322", glassHex: "#f0cb82",
			wallRough: 0.88, wallMetal: 0.0,
			roofRough: 0.86, roofMetal: 0.0,
			trimRough: 0.80, trimMetal: 0.04,
			accentRough: 0.48, accentMetal: 0.22,
			doorRough: 0.76, doorMetal: 0.12,
			glassRough: 0.18, glassMetal: 0.06,
		}, true
	case "british":
		return mpstPresetSpec{
			width: 10.4, depth: 8.2, height: 7.4,
			wallHex: "#8e4036", roofHex: "#333940", trimHex: "#d6cbb6",
			accentHex: "#b81d24", doorHex: "#2d2622", glassHex: "#f4d89a",
			wallRough: 0.82, wallMetal: 0.0,
			roofRough: 0.62, roofMetal: 0.08,
			trimRough: 0.72, trimMetal: 0.02,
			accentRough: 0.30, accentMetal: 0.32,
			doorRough: 0.40, doorMetal: 0.24,
			glassRough: 0.12, glassMetal: 0.10,
		}, true
	case "modern":
		return mpstPresetSpec{
			width: 14.0, depth: 9.5, height: 5.2,
			wallHex: "#c8ccc9", roofHex: "#3c4248", trimHex: "#4d555e",
			accentHex: "#1d5fa8", doorHex: "#2e353d", glassHex: "#9bc4de",
			wallRough: 0.74, wallMetal: 0.02,
			roofRough: 0.58, roofMetal: 0.24,
			trimRough: 0.32, trimMetal: 0.72,
			accentRough: 0.28, accentMetal: 0.36,
			doorRough: 0.30, doorMetal: 0.64,
			glassRough: 0.08, glassMetal: 0.18,
		}, true
	default:
		return mpstPresetSpec{}, false
	}
}

type mpstNormalizedOpts struct {
	preset      string
	spec        mpstPresetSpec
	width       float64
	depth       float64
	height      float64
	columns     int
	steps       int
	flagpole    bool
	mailboxes   int
	segments    int
	seed        int64
	wallHex     string
	roofHex     string
	trimHex     string
	accentHex   string
	glassHex    string
	wallColor   [3]float64
	roofColor   [3]float64
	trimColor   [3]float64
	accentColor [3]float64
	doorColor   [3]float64
	glassColor  [3]float64
}

func mpstNormalizeOptions(opts MeshPostofficeOptions) (mpstNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mpstDefaultPreset
	}
	spec, ok := mpstPresetDefaults(preset)
	if !ok {
		return mpstNormalizedOpts{}, fmt.Errorf("gen mesh postoffice: unsupported preset %q (want classical, village, frontier, british, or modern)", opts.Preset)
	}

	width := opts.Width
	if width == 0 {
		width = spec.width
	}
	if !mpstIsFinite(width) || width <= 0 {
		return mpstNormalizedOpts{}, fmt.Errorf("gen mesh postoffice: width must be finite and > 0, got %v", opts.Width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = spec.depth
	}
	if !mpstIsFinite(depth) || depth <= 0 {
		return mpstNormalizedOpts{}, fmt.Errorf("gen mesh postoffice: depth must be finite and > 0, got %v", opts.Depth)
	}

	height := opts.Height
	if height == 0 {
		height = spec.height
	}
	if !mpstIsFinite(height) || height <= 0 {
		return mpstNormalizedOpts{}, fmt.Errorf("gen mesh postoffice: height must be finite and > 0, got %v", opts.Height)
	}

	columns := opts.Columns
	if columns == 0 {
		columns = mpstDefaultColumns
	}
	if columns < mpstMinColumns || columns > mpstMaxColumns {
		return mpstNormalizedOpts{}, fmt.Errorf("gen mesh postoffice: columns must be in [%d, %d], got %d", mpstMinColumns, mpstMaxColumns, columns)
	}

	steps := opts.Steps
	if steps == 0 {
		steps = mpstDefaultSteps
	}
	if steps < mpstMinSteps || steps > mpstMaxSteps {
		return mpstNormalizedOpts{}, fmt.Errorf("gen mesh postoffice: steps must be in [%d, %d], got %d", mpstMinSteps, mpstMaxSteps, steps)
	}

	if opts.Mailboxes < mpstMinMailboxes || opts.Mailboxes > mpstMaxMailboxes {
		return mpstNormalizedOpts{}, fmt.Errorf("gen mesh postoffice: mailboxes must be in [%d, %d], got %d", mpstMinMailboxes, mpstMaxMailboxes, opts.Mailboxes)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mpstDefaultSegments
	}
	if segments < mpstMinSegments || segments > mpstMaxSegments {
		return mpstNormalizedOpts{}, fmt.Errorf("gen mesh postoffice: segments must be in [%d, %d], got %d", mpstMinSegments, mpstMaxSegments, segments)
	}

	wallHex := strings.TrimSpace(opts.WallColor)
	if wallHex == "" {
		wallHex = spec.wallHex
	}
	wallCol, err := mpstParseHexRGBLinear(wallHex)
	if err != nil {
		return mpstNormalizedOpts{}, diag.Usagef("-wall-color: %v", err)
	}

	roofHex := strings.TrimSpace(opts.RoofColor)
	if roofHex == "" {
		roofHex = spec.roofHex
	}
	roofCol, err := mpstParseHexRGBLinear(roofHex)
	if err != nil {
		return mpstNormalizedOpts{}, diag.Usagef("-roof-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = spec.trimHex
	}
	trimCol, err := mpstParseHexRGBLinear(trimHex)
	if err != nil {
		return mpstNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = spec.accentHex
	}
	accentCol, err := mpstParseHexRGBLinear(accentHex)
	if err != nil {
		return mpstNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	glassHex := strings.TrimSpace(opts.GlassColor)
	if glassHex == "" {
		glassHex = spec.glassHex
	}
	glassCol, err := mpstParseHexRGBLinear(glassHex)
	if err != nil {
		return mpstNormalizedOpts{}, diag.Usagef("-glass-color: %v", err)
	}

	doorCol, _ := mpstParseHexRGBLinear(spec.doorHex)

	return mpstNormalizedOpts{
		preset:      preset,
		spec:        spec,
		width:       width,
		depth:       depth,
		height:      height,
		columns:     columns,
		steps:       steps,
		flagpole:    opts.Flagpole,
		mailboxes:   opts.Mailboxes,
		segments:    segments,
		seed:        opts.Seed,
		wallHex:     wallHex,
		roofHex:     roofHex,
		trimHex:     trimHex,
		accentHex:   accentHex,
		glassHex:    glassHex,
		wallColor:   wallCol,
		roofColor:   roofCol,
		trimColor:   trimCol,
		accentColor: accentCol,
		doorColor:   doorCol,
		glassColor:  glassCol,
	}, nil
}

type mpstBuckets struct {
	wall   *mpstSubmesh
	roof   *mpstSubmesh
	trim   *mpstSubmesh
	accent *mpstSubmesh
	door   *mpstSubmesh
	glass  *mpstSubmesh
}

// BuildMeshPostoffice constructs a deterministic procedural post office civic building model.
func BuildMeshPostoffice(opts MeshPostofficeOptions) (*scenemodel.Built, MeshPostofficeReport, error) {
	cfg, err := mpstNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPostofficeReport{}, err
	}

	b := mpstBuckets{
		wall:   &mpstSubmesh{},
		roof:   &mpstSubmesh{},
		trim:   &mpstSubmesh{},
		accent: &mpstSubmesh{},
		door:   &mpstSubmesh{},
		glass:  &mpstSubmesh{},
	}
	rng := mpstNewRNG(cfg.seed)

	switch cfg.preset {
	case "classical":
		mpstBuildClassical(cfg, rng, b)
	case "village":
		mpstBuildVillage(cfg, rng, b)
	case "frontier":
		mpstBuildFrontier(cfg, rng, b)
	case "british":
		mpstBuildBritish(cfg, rng, b)
	case "modern":
		mpstBuildModern(cfg, rng, b)
	}

	type matEntry struct {
		name  string
		mesh  *mpstSubmesh
		color [3]float64
		rough float32
		metal float32
	}
	entries := []matEntry{
		{"postoffice_wall", b.wall, cfg.wallColor, cfg.spec.wallRough, cfg.spec.wallMetal},
		{"postoffice_roof", b.roof, cfg.roofColor, cfg.spec.roofRough, cfg.spec.roofMetal},
		{"postoffice_trim", b.trim, cfg.trimColor, cfg.spec.trimRough, cfg.spec.trimMetal},
		{"postoffice_accent", b.accent, cfg.accentColor, cfg.spec.accentRough, cfg.spec.accentMetal},
		{"postoffice_door", b.door, cfg.doorColor, cfg.spec.doorRough, cfg.spec.doorMetal},
		{"postoffice_glass", b.glass, cfg.glassColor, cfg.spec.glassRough, cfg.spec.glassMetal},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   e.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: e.name,
				BaseColor: math3d.Vec4{
					X: float32(e.color[0]),
					Y: float32(e.color[1]),
					Z: float32(e.color[2]),
					W: 1.0,
				},
				Roughness: e.rough,
				Metallic:  e.metal,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("postoffice")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPostofficeReport{}, fmt.Errorf("gen mesh postoffice: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"postoffice": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "postoffice",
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

	rep := MeshPostofficeReport{
		Preset:      cfg.preset,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Columns:     cfg.columns,
		Steps:       cfg.steps,
		Flagpole:    cfg.flagpole,
		Mailboxes:   cfg.mailboxes,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		WallColor:   cfg.wallHex,
		RoofColor:   cfg.roofHex,
		TrimColor:   cfg.trimHex,
		AccentColor: cfg.accentHex,
		GlassColor:  cfg.glassHex,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mpstCleanVec3(bMin),
		BoundsMax:   mpstCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPostofficeGLB generates a procedural post office building and writes it atomically to outPath.
func WriteMeshPostofficeGLB(outPath string, opts MeshPostofficeOptions) (MeshPostofficeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPostofficeReport{}, errors.New("gen mesh postoffice: output path is required")
	}

	built, rep, err := BuildMeshPostoffice(opts)
	if err != nil {
		return MeshPostofficeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPostofficeReport{}, fmt.Errorf("gen mesh postoffice: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPostofficeReport{}, fmt.Errorf("gen mesh postoffice: mkdir: %w", err)
	}
	if err := mpstWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPostofficeReport{}, fmt.Errorf("gen mesh postoffice: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Geometry primitives (mpst-prefixed)
// -----------------------------------------------------------------------------

type mpstSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mpstVec3 struct {
	x, y, z float64
}

func mpstAdd(a, b mpstVec3) mpstVec3 { return mpstVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mpstSub(a, b mpstVec3) mpstVec3 { return mpstVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mpstScale(a mpstVec3, s float64) mpstVec3 { return mpstVec3{a.x * s, a.y * s, a.z * s} }

func mpstCross(a, b mpstVec3) mpstVec3 {
	return mpstVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mpstDot(a, b mpstVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mpstNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mpstUnit(v mpstVec3) mpstVec3 {
	nx, ny, nz := mpstNormalize3(v.x, v.y, v.z)
	return mpstVec3{nx, ny, nz}
}

func mpstOrthoBasis(axis mpstVec3) (mpstVec3, mpstVec3, mpstVec3) {
	w := mpstUnit(axis)
	ref := mpstVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mpstVec3{1, 0, 0}
	}
	u := mpstUnit(mpstCross(ref, w))
	v := mpstUnit(mpstCross(w, u))
	return u, v, w
}

func (m *mpstSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpstNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpstSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func mpstAddQuad(m *mpstSubmesh, a, b, c, d mpstVec3, uScale, vScale float64) {
	e1 := mpstSub(b, a)
	e2 := mpstSub(d, a)
	n := mpstUnit(mpstCross(e1, e2))
	uLen := math.Sqrt(mpstDot(e1, e1))
	vLen := math.Sqrt(mpstDot(e2, e2))
	u1 := uLen * uScale
	v1 := vLen * vScale
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func mpstAddFlatTri(m *mpstSubmesh, a, b, c mpstVec3, au, av, bu, bv, cu, cv float64) {
	n := mpstUnit(mpstCross(mpstSub(b, a), mpstSub(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, cu, cv)
	m.AddTri(ia, ib, ic)
}

// mpstAddBox adds an axis-aligned box centered in X/Z at (cx, cz), spanning Y in [y0, y0+sy].
func mpstAddBox(m *mpstSubmesh, cx, y0, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	x0, x1 := cx-sx*0.5, cx+sx*0.5
	y1 := y0 + sy
	z0, z1 := cz-sz*0.5, cz+sz*0.5
	const uv = 0.5

	// +Z front
	mpstAddQuad(m, mpstVec3{x0, y0, z1}, mpstVec3{x1, y0, z1}, mpstVec3{x1, y1, z1}, mpstVec3{x0, y1, z1}, uv, uv)
	// -Z back
	mpstAddQuad(m, mpstVec3{x1, y0, z0}, mpstVec3{x0, y0, z0}, mpstVec3{x0, y1, z0}, mpstVec3{x1, y1, z0}, uv, uv)
	// +X right
	mpstAddQuad(m, mpstVec3{x1, y0, z1}, mpstVec3{x1, y0, z0}, mpstVec3{x1, y1, z0}, mpstVec3{x1, y1, z1}, uv, uv)
	// -X left
	mpstAddQuad(m, mpstVec3{x0, y0, z0}, mpstVec3{x0, y0, z1}, mpstVec3{x0, y1, z1}, mpstVec3{x0, y1, z0}, uv, uv)
	// +Y top
	mpstAddQuad(m, mpstVec3{x0, y1, z1}, mpstVec3{x1, y1, z1}, mpstVec3{x1, y1, z0}, mpstVec3{x0, y1, z0}, uv, uv)
	// -Y bottom
	mpstAddQuad(m, mpstVec3{x0, y0, z0}, mpstVec3{x1, y0, z0}, mpstVec3{x1, y0, z1}, mpstVec3{x0, y0, z1}, uv, uv)
}

// mpstAddBoxRotY adds a box rotated around the Y axis by angleY radians at (cx, y0, cz).
func mpstAddBoxRotY(m *mpstSubmesh, cx, y0, cz, sx, sy, sz, angleY float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	ca, sa := math.Cos(angleY), math.Sin(angleY)
	xf := func(lx, ly, lz float64) mpstVec3 {
		return mpstVec3{
			x: cx + lx*ca + lz*sa,
			y: y0 + ly,
			z: cz - lx*sa + lz*ca,
		}
	}
	hx, hz := sx*0.5, sz*0.5
	const uv = 0.5

	p000 := xf(-hx, 0, -hz)
	p100 := xf(hx, 0, -hz)
	p101 := xf(hx, 0, hz)
	p001 := xf(-hx, 0, hz)
	p010 := xf(-hx, sy, -hz)
	p110 := xf(hx, sy, -hz)
	p111 := xf(hx, sy, hz)
	p011 := xf(-hx, sy, hz)

	mpstAddQuad(m, p001, p101, p111, p011, uv, uv) // +Z
	mpstAddQuad(m, p100, p000, p010, p110, uv, uv) // -Z
	mpstAddQuad(m, p101, p100, p110, p111, uv, uv) // +X
	mpstAddQuad(m, p000, p001, p011, p010, uv, uv) // -X
	mpstAddQuad(m, p011, p111, p110, p010, uv, uv) // +Y
	mpstAddQuad(m, p000, p100, p101, p001, uv, uv) // -Y
}

// mpstAddGablePrism adds a triangular gable prism along Z (ridge runs along Z, faces +/-Z).
func mpstAddGablePrism(m *mpstSubmesh, cx, y0, cz, spanX, riseY, lengthZ float64) {
	if spanX <= 1e-6 || riseY <= 1e-6 || lengthZ <= 1e-6 {
		return
	}
	x0, x1 := cx-spanX*0.5, cx+spanX*0.5
	z0, z1 := cz-lengthZ*0.5, cz+lengthZ*0.5
	yt := y0 + riseY

	fl := mpstVec3{x0, y0, z1}
	fr := mpstVec3{x1, y0, z1}
	ft := mpstVec3{cx, yt, z1}
	bl := mpstVec3{x0, y0, z0}
	br := mpstVec3{x1, y0, z0}
	bt := mpstVec3{cx, yt, z0}

	// Front +Z triangle, Back -Z triangle.
	mpstAddFlatTri(m, fl, fr, ft, 0, 0, 1, 0, 0.5, 1)
	mpstAddFlatTri(m, br, bl, bt, 0, 0, 1, 0, 0.5, 1)
	// Left slope (-X, +Y), Right slope (+X, +Y), Bottom (-Y).
	mpstAddQuad(m, bl, fl, ft, bt, 0.5, 0.5)
	mpstAddQuad(m, fr, br, bt, ft, 0.5, 0.5)
	mpstAddQuad(m, bl, br, fr, fl, 0.5, 0.5)
}

// mpstAddGableRoofX adds a pitched roof whose ridge runs along X (gables face +/-X, slopes face +/-Z).
func mpstAddGableRoofX(roof, wall *mpstSubmesh, cx, y0, cz, lengthX, spanZ, riseY, overhang float64) {
	// Gable wall triangles at +/-X.
	hx := lengthX * 0.5
	hz := spanZ * 0.5
	yt := y0 + riseY
	if wall != nil {
		// +X gable triangle
		mpstAddFlatTri(wall,
			mpstVec3{cx + hx, y0, cz + hz},
			mpstVec3{cx + hx, y0, cz - hz},
			mpstVec3{cx + hx, yt, cz},
			0, 0, 1, 0, 0.5, 1)
		// -X gable triangle
		mpstAddFlatTri(wall,
			mpstVec3{cx - hx, y0, cz - hz},
			mpstVec3{cx - hx, y0, cz + hz},
			mpstVec3{cx - hx, yt, cz},
			0, 0, 1, 0, 0.5, 1)
	}
	// Thick sloped roof slabs on +Z and -Z sides.
	lx := lengthX + overhang*2
	thick := 0.14
	slopeZ := hz + overhang
	slopeLen := math.Hypot(slopeZ, riseY)
	nz := riseY / slopeLen
	ny := slopeZ / slopeLen
	// +Z roof slope (top & underside + edges).
	for _, side := range []float64{1, -1} {
		// Outer eave and ridge points.
		eaveY := y0 - overhang*(riseY/hz)
		eaveZ := cz + side*slopeZ
		ridgeZ := cz
		ridgeY := yt
		// Offset normal outward by thick.
		offY := ny * thick
		offZ := side * nz * thick

		x0, x1 := cx-lx*0.5, cx+lx*0.5
		// Four corners of top surface and bottom surface.
		bEL := mpstVec3{x0, eaveY, eaveZ}
		bER := mpstVec3{x1, eaveY, eaveZ}
		bRL := mpstVec3{x0, ridgeY, ridgeZ}
		bRR := mpstVec3{x1, ridgeY, ridgeZ}

		tEL := mpstVec3{x0, eaveY + offY, eaveZ + offZ}
		tER := mpstVec3{x1, eaveY + offY, eaveZ + offZ}
		tRL := mpstVec3{x0, ridgeY + offY, ridgeZ + offZ}
		tRR := mpstVec3{x1, ridgeY + offY, ridgeZ + offZ}

		if side > 0 {
			mpstAddQuad(roof, tEL, tER, tRR, tRL, 0.5, 0.5) // top
			mpstAddQuad(roof, bRL, bRR, bER, bEL, 0.5, 0.5) // underside
			mpstAddQuad(roof, bEL, bER, tER, tEL, 0.5, 0.5) // eave fascia
			mpstAddQuad(roof, bRR, bRL, tRL, tRR, 0.5, 0.5) // ridge seam
			mpstAddQuad(roof, bER, bRR, tRR, tER, 0.5, 0.5) // +X barge
			mpstAddQuad(roof, bRL, bEL, tEL, tRL, 0.5, 0.5) // -X barge
		} else {
			mpstAddQuad(roof, tER, tEL, tRL, tRR, 0.5, 0.5) // top
			mpstAddQuad(roof, bRR, bRL, bEL, bER, 0.5, 0.5) // underside
			mpstAddQuad(roof, bER, bEL, tEL, tER, 0.5, 0.5) // eave fascia
			mpstAddQuad(roof, bRL, bRR, tRR, tRL, 0.5, 0.5) // ridge seam
			mpstAddQuad(roof, bRR, bER, tER, tRR, 0.5, 0.5) // +X barge
			mpstAddQuad(roof, bEL, bRL, tRL, tEL, 0.5, 0.5) // -X barge
		}
	}
}

// mpstAddHipRoof adds a truncated hip/mansard roof centered at (cx, cz) from y0 to y0+riseY.
func mpstAddHipRoof(m *mpstSubmesh, cx, y0, cz, baseX, baseZ, topX, topZ, riseY float64) {
	if riseY <= 1e-6 || baseX <= 1e-6 || baseZ <= 1e-6 {
		return
	}
	bx0, bx1 := cx-baseX*0.5, cx+baseX*0.5
	bz0, bz1 := cz-baseZ*0.5, cz+baseZ*0.5
	tx0, tx1 := cx-topX*0.5, cx+topX*0.5
	tz0, tz1 := cz-topZ*0.5, cz+topZ*0.5
	y1 := y0 + riseY

	b00 := mpstVec3{bx0, y0, bz0}
	b10 := mpstVec3{bx1, y0, bz0}
	b11 := mpstVec3{bx1, y0, bz1}
	b01 := mpstVec3{bx0, y0, bz1}
	t00 := mpstVec3{tx0, y1, tz0}
	t10 := mpstVec3{tx1, y1, tz0}
	t11 := mpstVec3{tx1, y1, tz1}
	t01 := mpstVec3{tx0, y1, tz1}

	mpstAddQuad(m, b01, b11, t11, t01, 0.5, 0.5) // +Z
	mpstAddQuad(m, b10, b00, t00, t10, 0.5, 0.5) // -Z
	mpstAddQuad(m, b11, b10, t10, t11, 0.5, 0.5) // +X
	mpstAddQuad(m, b00, b01, t01, t00, 0.5, 0.5) // -X
	if topX > 1e-5 && topZ > 1e-5 {
		mpstAddQuad(m, t01, t11, t10, t00, 0.5, 0.5) // top deck
	}
	mpstAddQuad(m, b00, b10, b11, b01, 0.5, 0.5) // underside
}

// mpstAddCylinderOriented adds a frustum/cylinder along p0 -> p1 with outward normals and UVs.
func mpstAddCylinderOriented(m *mpstSubmesh, p0, p1 mpstVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mpstSub(p1, p0)
	length := math.Sqrt(mpstDot(axis, axis))
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mpstOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mpstVec3, rad, angle float64) mpstVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mpstAdd(base, mpstAdd(mpstScale(uAxis, rad*c), mpstScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mpstVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mpstAdd(mpstScale(uAxis, c), mpstScale(vAxis, s))
		return mpstUnit(mpstAdd(mpstScale(radDir, nr), mpstScale(wAxis, nw)))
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
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
		if r0 > 1e-7 {
			m.AddTri(va, vb, vc)
		}
		if r1 > 1e-7 {
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mpstScale(wAxis, -1)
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

// mpstAddDome adds a hemisphere/dome at (cx, y0, cz) with radius r and vertical scale yScale.
func mpstAddDome(m *mpstSubmesh, cx, y0, cz, r, yScale float64, segs int) {
	if r <= 1e-6 || segs < 4 {
		return
	}
	rings := segs / 2
	if rings < 4 {
		rings = 4
	}
	for i := 0; i < rings; i++ {
		phi0 := (math.Pi * 0.5) * float64(i) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(i+1) / float64(rings)
		r0, h0 := r*math.Cos(phi0), r*math.Sin(phi0)*yScale
		r1, h1 := r*math.Cos(phi1), r*math.Sin(phi1)*yScale
		v0 := float64(i) / float64(rings)
		v1 := float64(i+1) / float64(rings)

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			n00x, n00y, n00z := mpstNormalize3(math.Cos(phi0)*c0, math.Sin(phi0)/math.Max(yScale, 0.2), math.Cos(phi0)*s0)
			n01x, n01y, n01z := mpstNormalize3(math.Cos(phi0)*c1, math.Sin(phi0)/math.Max(yScale, 0.2), math.Cos(phi0)*s1)
			n10x, n10y, n10z := mpstNormalize3(math.Cos(phi1)*c0, math.Sin(phi1)/math.Max(yScale, 0.2), math.Cos(phi1)*s0)
			n11x, n11y, n11z := mpstNormalize3(math.Cos(phi1)*c1, math.Sin(phi1)/math.Max(yScale, 0.2), math.Cos(phi1)*s1)

			va := m.AddVertex(cx+r0*c0, y0+h0, cz+r0*s0, n00x, n00y, n00z, u0, v0)
			vb := m.AddVertex(cx+r0*c1, y0+h0, cz+r0*s1, n01x, n01y, n01z, u1, v0)
			vc := m.AddVertex(cx+r1*c1, y0+h1, cz+r1*s1, n11x, n11y, n11z, u1, v1)
			vd := m.AddVertex(cx+r1*c0, y0+h1, cz+r1*s0, n10x, n10y, n10z, u0, v1)

			if i < rings-1 {
				m.AddTri(va, vd, vc)
				m.AddTri(va, vc, vb)
			} else {
				m.AddTri(va, vd, vb)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Shared architectural & postal props
// -----------------------------------------------------------------------------

// mpstAddSteps builds a flight of entrance steps rising from Y=0 to Y=topY along +Z.
func mpstAddSteps(m *mpstSubmesh, cx, zBack, width, topY, runDepth float64, count int) {
	if count < 1 || topY <= 1e-4 || runDepth <= 1e-4 {
		return
	}
	stepH := topY / float64(count)
	stepD := runDepth / float64(count)
	for i := 0; i < count; i++ {
		h := stepH * float64(count-i)
		d := stepD * float64(i+1)
		// Each tread slab extends from zBack to zBack + d so the flight is solid underneath.
		mpstAddBox(m, cx, float64(count-1-i)*stepH, zBack+d*0.5, width, stepH, d)
		_ = h
	}
}

// mpstAddWindow builds a framed multi-pane window on a +Z/-Z/+X/-X wall surface.
func mpstAddWindow(trim, glass *mpstSubmesh, cx, cy, cz, w, h float64, face string, panesX, panesY int) {
	frameT := 0.08
	depth := 0.12
	sillOver := 0.08
	switch face {
	case "+z", "-z":
		sign := 1.0
		if face == "-z" {
			sign = -1.0
		}
		// Outer surround.
		mpstAddBox(trim, cx, cy-h*0.5-frameT*0.5, cz+sign*depth*0.5, w+sillOver*2, frameT*1.3, depth*1.5) // sill
		mpstAddBox(trim, cx, cy+h*0.5-frameT*0.2, cz+sign*depth*0.45, w+frameT*2, frameT*1.4, depth*1.3)  // lintel
		mpstAddBox(trim, cx-w*0.5-frameT*0.5, cy-h*0.5, cz+sign*depth*0.35, frameT, h, depth)             // left jamb
		mpstAddBox(trim, cx+w*0.5+frameT*0.5, cy-h*0.5, cz+sign*depth*0.35, frameT, h, depth)             // right jamb
		// Glass pane.
		mpstAddBox(glass, cx, cy-h*0.5, cz+sign*0.02, w, h, 0.05)
		// Muntins.
		for i := 1; i < panesX; i++ {
			mx := cx - w*0.5 + w*float64(i)/float64(panesX)
			mpstAddBox(trim, mx, cy-h*0.5, cz+sign*0.055, 0.04, h, 0.05)
		}
		for j := 1; j < panesY; j++ {
			my := cy - h*0.5 + h*float64(j)/float64(panesY)
			mpstAddBox(trim, cx, my-0.02, cz+sign*0.055, w, 0.04, 0.05)
		}
	case "+x", "-x":
		sign := 1.0
		if face == "-x" {
			sign = -1.0
		}
		mpstAddBox(trim, cx+sign*depth*0.5, cy-h*0.5-frameT*0.5, cz, depth*1.5, frameT*1.3, w+sillOver*2)
		mpstAddBox(trim, cx+sign*depth*0.45, cy+h*0.5-frameT*0.2, cz, depth*1.3, frameT*1.4, w+frameT*2)
		mpstAddBox(trim, cx+sign*depth*0.35, cy-h*0.5, cz-w*0.5-frameT*0.5, depth, h, frameT)
		mpstAddBox(trim, cx+sign*depth*0.35, cy-h*0.5, cz+w*0.5+frameT*0.5, depth, h, frameT)
		mpstAddBox(glass, cx+sign*0.02, cy-h*0.5, cz, 0.05, h, w)
		for i := 1; i < panesX; i++ {
			mz := cz - w*0.5 + w*float64(i)/float64(panesX)
			mpstAddBox(trim, cx+sign*0.055, cy-h*0.5, mz, 0.05, h, 0.04)
		}
		for j := 1; j < panesY; j++ {
			my := cy - h*0.5 + h*float64(j)/float64(panesY)
			mpstAddBox(trim, cx+sign*0.055, my-0.02, cz, 0.05, 0.04, w)
		}
	}
}

// mpstAddClassicalColumn builds a classical column with plinth, base rings, tapered shaft, and capital.
func mpstAddClassicalColumn(m *mpstSubmesh, cx, y0, cz, r, h float64, segs int) {
	plinthH := math.Min(0.24, h*0.07)
	capH := math.Min(0.26, h*0.08)
	mpstAddBox(m, cx, y0, cz, r*2.5, plinthH, r*2.5)
	mpstAddCylinderOriented(m, mpstVec3{cx, y0 + plinthH, cz}, mpstVec3{cx, y0 + plinthH + r*0.35, cz}, r*1.18, r*1.04, segs, true, true)
	shaftY0 := y0 + plinthH + r*0.35
	shaftY1 := y0 + h - capH
	if shaftY1 > shaftY0+0.05 {
		mpstAddCylinderOriented(m, mpstVec3{cx, shaftY0, cz}, mpstVec3{cx, shaftY1, cz}, r, r*0.86, segs, false, false)
	}
	mpstAddCylinderOriented(m, mpstVec3{cx, shaftY1, cz}, mpstVec3{cx, y0 + h - capH*0.42, cz}, r*0.92, r*1.26, segs, true, true)
	mpstAddBox(m, cx, y0+h-capH*0.42, cz, r*2.55, capH*0.42, r*2.55)
}

// mpstAddFlagpole builds a vertical mast with finial orb and waving postal flag.
func mpstAddFlagpole(pole, accent, trim *mpstSubmesh, cx, y0, cz, height float64, segs int, phase float64) {
	if height <= 0.5 {
		return
	}
	rBase := 0.065
	rTop := 0.032
	mpstAddCylinderOriented(trim, mpstVec3{cx, y0, cz}, mpstVec3{cx, y0 + 0.18, cz}, rBase*2.4, rBase*1.4, segs, true, true)
	mpstAddCylinderOriented(pole, mpstVec3{cx, y0 + 0.16, cz}, mpstVec3{cx, y0 + height, cz}, rBase, rTop, segs, false, true)
	// Brass finial orb at top.
	mpstAddDome(accent, cx, y0+height-0.02, cz, 0.09, 1.0, segs)
	// Waving flag banner in +X direction made of 5 articulated cloth strips.
	flagW := math.Min(1.55, height*0.42)
	flagH := flagW * 0.58
	flagY0 := y0 + height - flagH - 0.14
	strips := 5
	for i := 0; i < strips; i++ {
		t0 := float64(i) / float64(strips)
		t1 := float64(i+1) / float64(strips)
		x0 := cx + rTop + flagW*t0
		x1 := cx + rTop + flagW*t1
		z0 := cz + math.Sin(phase+t0*4.2)*0.09*t0
		z1 := cz + math.Sin(phase+t1*4.2)*0.09*t1
		// Double-sided thin flag strip.
		a := mpstVec3{x0, flagY0, z0}
		b := mpstVec3{x1, flagY0, z1}
		c := mpstVec3{x1, flagY0 + flagH, z1}
		d := mpstVec3{x0, flagY0 + flagH, z0}
		mpstAddQuad(accent, a, b, c, d, 0.5, 0.5)
		mpstAddQuad(accent, b, a, d, c, 0.5, 0.5)
	}
}

// mpstAddUSMailbox builds a classic curved-top street mail collection box grounded at Y=0.
func mpstAddUSMailbox(accent, trim, door *mpstSubmesh, cx, cz, yaw float64, segs int) {
	// 4 short legs + main rectangular cabinet + arched roof + pull-down mail chute.
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	loc := func(lx, lz float64) (float64, float64) {
		return cx + lx*ca + lz*sa, cz - lx*sa + lz*ca
	}
	for _, lx := range []float64{-0.20, 0.20} {
		for _, lz := range []float64{-0.18, 0.18} {
			px, pz := loc(lx, lz)
			mpstAddBoxRotY(door, px, 0, pz, 0.06, 0.22, 0.06, yaw)
		}
	}
	mpstAddBoxRotY(accent, cx, 0.20, cz, 0.52, 0.86, 0.48, yaw)
	// Curved hood top approximated with oriented cylinder along X.
	h0x, h0z := loc(-0.26, 0)
	h1x, h1z := loc(0.26, 0)
	mpstAddCylinderOriented(accent, mpstVec3{h0x, 1.06, h0z}, mpstVec3{h1x, 1.06, h1z}, 0.24, 0.24, segs, true, true)
	// Front mail slot hood & handle.
	sx, sz := loc(0, 0.26)
	mpstAddBoxRotY(trim, sx, 0.86, sz, 0.38, 0.12, 0.10, yaw)
	hx, hz := loc(0, 0.32)
	mpstAddBoxRotY(door, hx, 0.90, hz, 0.22, 0.03, 0.04, yaw)
}

// mpstAddUKPillarBox builds a classic British cylindrical red pillar postbox grounded at Y=0.
func mpstAddUKPillarBox(accent, door, trim *mpstSubmesh, cx, cz float64, segs int) {
	// Dark cast-iron base plinth.
	mpstAddCylinderOriented(door, mpstVec3{cx, 0, cz}, mpstVec3{cx, 0.22, cz}, 0.30, 0.28, segs, true, true)
	// Crimson cylindrical body.
	mpstAddCylinderOriented(accent, mpstVec3{cx, 0.22, cz}, mpstVec3{cx, 1.38, cz}, 0.26, 0.26, segs, false, true)
	// Overhanging cornice cap and dome with finial.
	mpstAddCylinderOriented(accent, mpstVec3{cx, 1.38, cz}, mpstVec3{cx, 1.46, cz}, 0.31, 0.30, segs, true, true)
	mpstAddDome(accent, cx, 1.46, cz, 0.28, 0.55, segs)
	mpstAddCylinderOriented(accent, mpstVec3{cx, 1.60, cz}, mpstVec3{cx, 1.69, cz}, 0.04, 0.015, 8, false, true)
	// Mail slot aperture plate on +Z face.
	mpstAddBox(door, cx, 1.12, cz+0.26, 0.24, 0.08, 0.06)
	mpstAddBox(trim, cx, 0.84, cz+0.265, 0.18, 0.20, 0.03) // collection times plate
}

// mpstAddRuralMailbox builds a roadside tunnel-top mailbox on a timber post with red flag.
func mpstAddRuralMailbox(accent, trim, door *mpstSubmesh, cx, cz, flagTilt float64, segs int) {
	// Timber post + brace.
	mpstAddBox(door, cx, 0, cz, 0.11, 1.08, 0.11)
	mpstAddBox(door, cx, 1.06, cz+0.04, 0.16, 0.05, 0.44)
	// Mailbox body & arched top.
	mpstAddBox(trim, cx, 1.11, cz+0.04, 0.24, 0.16, 0.48)
	mpstAddCylinderOriented(trim, mpstVec3{cx, 1.27, cz - 0.20}, mpstVec3{cx, 1.27, cz + 0.28}, 0.12, 0.12, segs, true, true)
	// Red signal flag on +X side.
	mpstAddBoxRotY(accent, cx+0.14, 1.18, cz+0.12, 0.025, 0.22, 0.05, flagTilt)
	mpstAddBoxRotY(accent, cx+0.14, 1.34, cz+0.15, 0.025, 0.07, 0.10, flagTilt)
}

// mpstAddModernDropbox builds a sleek angled modern express parcel drop box grounded at Y=0.
func mpstAddModernDropbox(accent, trim, door *mpstSubmesh, cx, cz, yaw float64) {
	mpstAddBoxRotY(door, cx, 0, cz, 0.56, 0.10, 0.52, yaw)
	mpstAddBoxRotY(accent, cx, 0.10, cz, 0.54, 1.12, 0.48, yaw)
	mpstAddBoxRotY(trim, cx, 1.22, cz, 0.58, 0.08, 0.54, yaw)
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	sx, sz := cx+0.27*sa, cz+0.27*ca
	mpstAddBoxRotY(trim, sx, 0.88, sz, 0.42, 0.16, 0.12, yaw)
}

// mpstAddMailCrate builds a wooden shipping crate with corner battens.
func mpstAddMailCrate(door, trim *mpstSubmesh, cx, y0, cz, size, yaw float64) {
	mpstAddBoxRotY(door, cx, y0, cz, size, size*0.85, size, yaw)
	mpstAddBoxRotY(trim, cx, y0, cz, size*1.04, size*0.12, size*1.04, yaw)
	mpstAddBoxRotY(trim, cx, y0+size*0.73, cz, size*1.04, size*0.12, size*1.04, yaw)
}

// -----------------------------------------------------------------------------
// Preset 1: Classical Beaux-Arts Central Post Office
// -----------------------------------------------------------------------------

func mpstBuildClassical(cfg mpstNormalizedOpts, rng *mpstRNG, b mpstBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := math.Min(1.25, H*0.14)
	bodyH := H * 0.62
	corniceH := H * 0.08
	parapetH := H * 0.08
	porticoD := math.Max(2.2, D*0.24)
	porticoW := W * 0.58
	stepRun := math.Max(1.6, float64(cfg.steps)*0.40)

	// Stepped stone terrace podium extending under building and portico.
	mpstAddBox(b.trim, 0, 0, porticoD*0.5, W+0.8, plinthH, D+porticoD+0.6)
	// Front stone steps + flanking cheek walls.
	stepZBack := D*0.5 + porticoD + 0.3
	stepW := porticoW * 0.92
	mpstAddSteps(b.trim, 0, stepZBack, stepW, plinthH, stepRun, cfg.steps)
	for _, sign := range []float64{-1, 1} {
		cheekX := sign * (stepW*0.5 + 0.32)
		mpstAddBox(b.trim, cheekX, 0, stepZBack+stepRun*0.5, 0.56, plinthH+0.34, stepRun+0.3)
		// Pedestal bronze lantern on each cheek wall.
		mpstAddBox(b.door, cheekX, plinthH+0.34, stepZBack+stepRun*0.85, 0.24, 0.36, 0.24)
		mpstAddBox(b.glass, cheekX, plinthH+0.70, stepZBack+stepRun*0.85, 0.20, 0.28, 0.20)
		mpstAddBox(b.door, cheekX, plinthH+0.98, stepZBack+stepRun*0.85, 0.28, 0.08, 0.28)
	}

	// Main limestone building block + rusticated lower band + corner pilasters.
	mpstAddBox(b.wall, 0, plinthH, 0, W, bodyH, D)
	mpstAddBox(b.trim, 0, plinthH, 0, W+0.16, bodyH*0.24, D+0.16)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mpstAddBox(b.trim, sx*(W*0.5-0.25), plinthH, sz*(D*0.5-0.25), 0.72, bodyH, 0.72)
		}
	}

	// Entablature cornice + stone parapet balustrade + hipped slate roof behind parapet.
	eaveY := plinthH + bodyH
	mpstAddBox(b.trim, 0, eaveY, 0, W+0.65, corniceH, D+0.65)
	mpstAddBox(b.trim, 0, eaveY+corniceH, 0, W+0.22, parapetH, D+0.22)
	roofBaseY := eaveY + corniceH + parapetH*0.4
	roofRise := math.Max(0.8, H-roofBaseY)
	mpstAddHipRoof(b.roof, 0, roofBaseY, 0, W*0.92, D*0.88, W*0.46, D*0.36, roofRise)

	// Colonnaded entry portico with classical columns, entablature, and triangular pediment.
	colZ := D*0.5 + porticoD - 0.45
	colR := math.Min(0.36, porticoW/(float64(cfg.columns)*5.2))
	colH := bodyH * 0.90
	for i := 0; i < cfg.columns; i++ {
		t := float64(i) / float64(cfg.columns-1)
		cx := -porticoW*0.45 + porticoW*0.90*t
		mpstAddClassicalColumn(b.trim, cx, plinthH, colZ, colR, colH, cfg.segments)
	}
	porticoTopY := plinthH + colH
	mpstAddBox(b.trim, 0, porticoTopY, D*0.5+porticoD*0.5, porticoW+0.5, corniceH*1.1, porticoD+0.5)
	// Postal frieze plaque on portico architrave.
	mpstAddBox(b.accent, 0, porticoTopY+corniceH*0.18, D*0.5+porticoD+0.28, porticoW*0.64, corniceH*0.62, 0.08)

	// Triangular pediment over portico.
	pedY := porticoTopY + corniceH*1.1
	pedRise := math.Min(2.1, porticoW*0.21)
	mpstAddGablePrism(b.trim, 0, pedY, D*0.5+porticoD*0.5, porticoW+0.7, pedRise, porticoD+0.4)
	mpstAddGablePrism(b.roof, 0, pedY+0.14, D*0.5+porticoD*0.5, porticoW+0.95, pedRise+0.08, porticoD+0.55)

	// Civic clock & gilded eagle emblem in the pediment tympanum.
	clockY := pedY + pedRise*0.42
	clockZ := D*0.5 + porticoD + 0.24
	clockR := math.Min(0.55, pedRise*0.30)
	mpstAddCylinderOriented(b.accent, mpstVec3{0, clockY, clockZ - 0.04}, mpstVec3{0, clockY, clockZ + 0.08}, clockR*1.14, clockR*1.14, cfg.segments, true, true)
	mpstAddCylinderOriented(b.glass, mpstVec3{0, clockY, clockZ + 0.06}, mpstVec3{0, clockY, clockZ + 0.11}, clockR*0.94, clockR*0.94, cfg.segments, false, true)
	// Clock hands varied deterministically by seed.
	handAngle := rng.Float64() * math.Pi * 2.0
	mpstAddCylinderOriented(b.door, mpstVec3{0, clockY, clockZ + 0.12},
		mpstVec3{math.Cos(handAngle) * clockR * 0.65, clockY + math.Sin(handAngle)*clockR*0.65, clockZ + 0.12},
		0.022, 0.015, 6, true, true)
	mpstAddCylinderOriented(b.door, mpstVec3{0, clockY, clockZ + 0.12},
		mpstVec3{math.Cos(handAngle*0.25+1.1) * clockR * 0.42, clockY + math.Sin(handAngle*0.25+1.1)*clockR*0.42, clockZ + 0.12},
		0.026, 0.018, 6, true, true)
	// Sculpted eagle wings flanking the clock bezel.
	for _, sign := range []float64{-1, 1} {
		mpstAddBoxRotY(b.accent, sign*(clockR*1.45), clockY-clockR*0.18, clockZ+0.03, clockR*1.1, clockR*0.32, 0.10, sign*0.18)
	}

	// Grand bronze double entry doors + transom window.
	doorW := math.Min(2.4, porticoW*0.34)
	doorH := math.Min(3.1, bodyH*0.56)
	mpstAddBox(b.trim, 0, plinthH, D*0.5+0.08, doorW+0.42, doorH+0.95, 0.22)
	mpstAddBox(b.door, -doorW*0.25-0.02, plinthH, D*0.5+0.12, doorW*0.48, doorH, 0.14)
	mpstAddBox(b.door, doorW*0.25+0.02, plinthH, D*0.5+0.12, doorW*0.48, doorH, 0.14)
	mpstAddBox(b.glass, 0, plinthH+doorH+0.10, D*0.5+0.12, doorW, 0.68, 0.10)

	// Two-story tall neoclassical windows on front wings, sides, and rear.
	winW := 1.15
	winH1 := bodyH * 0.34
	winH2 := bodyH * 0.28
	yRow1 := plinthH + bodyH*0.26
	yRow2 := plinthH + bodyH*0.70
	wingX := porticoW*0.5 + (W*0.5-porticoW*0.5)*0.52
	for _, sign := range []float64{-1, 1} {
		mpstAddWindow(b.trim, b.glass, sign*wingX, yRow1, D*0.5, winW, winH1, "+z", 2, 3)
		mpstAddWindow(b.trim, b.glass, sign*wingX, yRow2, D*0.5, winW, winH2, "+z", 2, 2)
	}
	sideBays := 3
	for i := 0; i < sideBays; i++ {
		tz := -D*0.32 + D*0.64*float64(i)/float64(sideBays-1)
		mpstAddWindow(b.trim, b.glass, W*0.5, yRow1, tz, winW, winH1, "+x", 2, 3)
		mpstAddWindow(b.trim, b.glass, W*0.5, yRow2, tz, winW, winH2, "+x", 2, 2)
		mpstAddWindow(b.trim, b.glass, -W*0.5, yRow1, tz, winW, winH1, "-x", 2, 3)
		mpstAddWindow(b.trim, b.glass, -W*0.5, yRow2, tz, winW, winH2, "-x", 2, 2)
	}
	rearBays := 4
	for i := 0; i < rearBays; i++ {
		tx := -W*0.36 + W*0.72*float64(i)/float64(rearBays-1)
		mpstAddWindow(b.trim, b.glass, tx, yRow1, -D*0.5, winW, winH1, "-z", 2, 3)
		mpstAddWindow(b.trim, b.glass, tx, yRow2, -D*0.5, winW, winH2, "-z", 2, 2)
	}

	// Optional rooftop flagpole on central roof plinth.
	if cfg.flagpole {
		poleBaseY := roofBaseY + roofRise - 0.1
		mpstAddBox(b.trim, 0, poleBaseY-0.25, 0, 0.9, 0.35, 0.9)
		mpstAddFlagpole(b.door, b.accent, b.trim, 0, poleBaseY+0.08, 0, math.Max(3.2, H*0.42), cfg.segments, rng.Float64()*math.Pi*2)
	}

	// Sidewalk US collection mailboxes flanking the front steps.
	if cfg.mailboxes > 0 {
		mbZ := stepZBack + stepRun + 0.55
		for i := 0; i < cfg.mailboxes; i++ {
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			slot := float64(i / 2)
			mbX := side * (stepW*0.5 + 1.15 + slot*0.85)
			yaw := (rng.Float64() - 0.5) * 0.14
			mpstAddUSMailbox(b.accent, b.trim, b.door, mbX, mbZ, yaw, cfg.segments)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Cozy Red-Brick Rural Village Post Office
// -----------------------------------------------------------------------------

func mpstBuildVillage(cfg mpstNormalizedOpts, rng *mpstRNG, b mpstBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := math.Min(0.68, H*0.12)
	wallH := H * 0.54
	roofRise := H - plinthH - wallH
	if roofRise < 1.2 {
		roofRise = 1.2
	}
	porchD := math.Max(1.8, D*0.26)
	stepRun := math.Max(0.9, float64(cfg.steps)*0.30)

	// Stone foundation plinth + front timber porch deck.
	mpstAddBox(b.trim, 0, 0, 0, W+0.25, plinthH, D+0.25)
	mpstAddBox(b.door, 0, 0, D*0.5+porchD*0.5, W*0.94, plinthH, porchD)

	// Front steps.
	stepW := math.Min(2.4, W*0.34)
	stepZBack := D*0.5 + porchD
	mpstAddSteps(b.trim, 0, stepZBack, stepW, plinthH, stepRun, cfg.steps)

	// Main red-brick cottage body + corner stone quoins.
	mpstAddBox(b.wall, 0, plinthH, 0, W, wallH, D)
	quoinLevels := 6
	qh := wallH / float64(quoinLevels)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for q := 0; q < quoinLevels; q += 2 {
				mpstAddBox(b.trim, sx*(W*0.5-0.12), plinthH+float64(q)*qh, sz*(D*0.5-0.12), 0.34, qh*0.92, 0.34)
			}
		}
	}

	// Steep pitched slate gable roof (ridge along X) + brick chimney + central dormer.
	eaveY := plinthH + wallH
	mpstAddGableRoofX(b.roof, b.wall, 0, eaveY, 0, W, D, roofRise, 0.42)
	// Ridge cap.
	mpstAddBox(b.trim, 0, eaveY+roofRise+0.04, 0, W+0.88, 0.14, 0.22)
	// Brick chimney on -X roof slope.
	chimX := -W * 0.30
	chimZ := -D * 0.16
	mpstAddBox(b.wall, chimX, eaveY+roofRise*0.45, chimZ, 0.72, roofRise*0.92, 0.72)
	mpstAddBox(b.trim, chimX, eaveY+roofRise*1.36, chimZ, 0.84, 0.12, 0.84)

	// Front dormer window on +Z slope.
	dormW := math.Min(1.5, W*0.18)
	dormH := roofRise * 0.48
	dormY := eaveY + roofRise*0.24
	dormZ := D * 0.26
	mpstAddBox(b.trim, 0, dormY, dormZ, dormW, dormH, 1.1)
	mpstAddGablePrism(b.roof, 0, dormY+dormH, dormZ, dormW+0.26, dormH*0.52, 1.28)
	mpstAddWindow(b.trim, b.glass, 0, dormY+dormH*0.48, dormZ+0.55, dormW*0.66, dormH*0.64, "+z", 2, 2)

	// Covered front porch roof + chamfered white timber columns + railings.
	porchRoofY := eaveY - 0.18
	mpstAddHipRoof(b.roof, 0, porchRoofY, D*0.5+porchD*0.5, W*0.98, porchD+0.35, W*0.92, 0.18, 0.65)
	mpstAddBox(b.trim, 0, porchRoofY-0.16, D*0.5+porchD+0.02, W*0.96, 0.20, 0.22)
	// Painted "POST OFFICE" fascia signboard over porch.
	mpstAddBox(b.accent, 0, porchRoofY-0.14, D*0.5+porchD+0.15, math.Min(3.4, W*0.44), 0.34, 0.08)
	mpstAddBox(b.trim, 0, porchRoofY-0.14, D*0.5+porchD+0.13, math.Min(3.52, W*0.46), 0.42, 0.05)

	colZ := D*0.5 + porchD - 0.16
	colH := porchRoofY - 0.16 - plinthH
	for i := 0; i < cfg.columns; i++ {
		t := float64(i) / float64(cfg.columns-1)
		cx := -W*0.43 + W*0.86*t
		mpstAddBox(b.trim, cx, plinthH, colZ, 0.18, colH, 0.18)
		mpstAddBox(b.trim, cx, plinthH, colZ, 0.26, 0.16, 0.26)
		mpstAddBox(b.trim, cx, plinthH+colH-0.14, colZ, 0.26, 0.14, 0.26)
	}
	// Porch railings flanking the steps.
	railH := 0.82
	railSpan := (W*0.43 - stepW*0.5)
	if railSpan > 0.3 {
		for _, sign := range []float64{-1, 1} {
			rcx := sign * (stepW*0.5 + railSpan*0.5)
			mpstAddBox(b.trim, rcx, plinthH+railH, colZ, railSpan, 0.07, 0.09)
			mpstAddBox(b.trim, rcx, plinthH+0.12, colZ, railSpan, 0.06, 0.07)
			balusters := int(math.Max(2, math.Round(railSpan/0.30)))
			for k := 0; k < balusters; k++ {
				bx := rcx - railSpan*0.42 + railSpan*0.84*float64(k)/float64(math.Max(1, float64(balusters-1)))
				mpstAddBox(b.trim, bx, plinthH+0.16, colZ, 0.045, railH-0.16, 0.045)
			}
		}
	}

	// White timber transom door + porch bulletin board + cottage windows.
	doorW := 1.18
	doorH := math.Min(2.2, wallH*0.72)
	mpstAddBox(b.trim, 0, plinthH, D*0.5+0.05, doorW+0.26, doorH+0.52, 0.16)
	mpstAddBox(b.door, 0, plinthH, D*0.5+0.08, doorW, doorH, 0.10)
	mpstAddBox(b.glass, 0, plinthH+doorH+0.06, D*0.5+0.09, doorW*0.92, 0.36, 0.06)
	// Porch wooden bulletin board to the right of the door.
	bbX := math.Min(W*0.24, doorW*0.5+0.88)
	mpstAddBox(b.door, bbX, plinthH+1.10, D*0.5+0.06, 0.92, 0.72, 0.08)
	mpstAddBox(b.trim, bbX-0.18, plinthH+1.26, D*0.5+0.11, 0.24, 0.30, 0.02)
	mpstAddBox(b.accent, bbX+0.18, plinthH+1.34, D*0.5+0.11, 0.22, 0.24, 0.02)

	// Shuttered front & side windows.
	winY := plinthH + wallH*0.48
	for _, sign := range []float64{-1, 1} {
		wx := sign * (W * 0.35)
		mpstAddWindow(b.trim, b.glass, wx, winY, D*0.5, 1.05, 1.25, "+z", 2, 2)
		// Twin shutters.
		mpstAddBox(b.door, wx-0.76, winY-0.62, D*0.5+0.06, 0.32, 1.25, 0.05)
		mpstAddBox(b.door, wx+0.76, winY-0.62, D*0.5+0.06, 0.32, 1.25, 0.05)
	}
	for _, side := range []string{"+x", "-x"} {
		sx := W * 0.5
		if side == "-x" {
			sx = -W * 0.5
		}
		mpstAddWindow(b.trim, b.glass, sx, winY, -D*0.18, 1.0, 1.2, side, 2, 2)
		mpstAddWindow(b.trim, b.glass, sx, winY, D*0.20, 1.0, 1.2, side, 2, 2)
	}
	mpstAddWindow(b.trim, b.glass, -W*0.24, winY, -D*0.5, 1.0, 1.2, "-z", 2, 2)
	mpstAddWindow(b.trim, b.glass, W*0.24, winY, -D*0.5, 1.0, 1.2, "-z", 2, 2)

	// Optional front yard flagpole.
	if cfg.flagpole {
		mpstAddFlagpole(b.trim, b.accent, b.door, -W*0.46, 0, stepZBack+stepRun*0.4, math.Max(4.2, H*0.86), cfg.segments, rng.Float64()*math.Pi*2)
	}

	// Rural curbside mailboxes on timber posts.
	if cfg.mailboxes > 0 {
		mbZ := stepZBack + stepRun + 0.45
		for i := 0; i < cfg.mailboxes; i++ {
			mbX := stepW*0.5 + 0.65 + float64(i)*0.55
			if mbX > W*0.55 {
				mbX = -stepW*0.5 - 0.65 - float64(i-2)*0.55
			}
			flagTilt := (rng.Float64() - 0.5) * 0.35
			mpstAddRuralMailbox(b.accent, b.trim, b.door, mbX, mbZ, flagTilt, cfg.segments)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Wild West Pony Express Mail & Telegraph Station
// -----------------------------------------------------------------------------

func mpstBuildFrontier(cfg mpstNormalizedOpts, rng *mpstRNG, b mpstBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	deckH := math.Min(0.62, H*0.11)
	wallH := H * 0.58
	falseFrontH := H - deckH
	porchD := math.Max(1.9, D*0.28)
	stepRun := math.Max(0.85, float64(cfg.steps)*0.28)

	// Timber pilings & raised boardwalk porch deck.
	mpstAddBox(b.trim, 0, 0, 0, W, deckH, D)
	mpstAddBox(b.trim, 0, 0, D*0.5+porchD*0.5, W+0.2, deckH, porchD)
	stepW := math.Min(2.4, W*0.36)
	stepZBack := D*0.5 + porchD
	mpstAddSteps(b.trim, 0, stepZBack, stepW, deckH, stepRun, cfg.steps)

	// Main weathered clapboard timber cabin + pitched shingle roof behind false front.
	mpstAddBox(b.wall, 0, deckH, 0, W, wallH, D)
	mpstAddGableRoofX(b.roof, b.wall, 0, deckH+wallH, 0, W, D, math.Max(1.1, H*0.24), 0.25)

	// Iconic stepped Western false-front facade rising to full height H.
	ffThick := 0.36
	ffZ := D*0.5 - ffThick*0.4
	mpstAddBox(b.wall, 0, deckH, ffZ, W+0.12, falseFrontH*0.86, ffThick)
	// Stepped central crown of false front reaching exact H.
	mpstAddBox(b.wall, 0, deckH+falseFrontH*0.84, ffZ, W*0.62, falseFrontH*0.16, ffThick)
	// Timber crown cornice moldings.
	mpstAddBox(b.trim, 0, deckH+falseFrontH*0.86, ffZ+0.08, W+0.32, 0.16, ffThick+0.18)
	mpstAddBox(b.trim, 0, deckH+falseFrontH-0.14, ffZ+0.08, W*0.66, 0.14, ffThick+0.18)

	// Prominent Pony Express / Telegraph wooden signboard on upper false front.
	signY := deckH + wallH*0.92
	mpstAddBox(b.trim, 0, signY, ffZ+ffThick*0.5+0.06, W*0.82, 0.92, 0.10)
	mpstAddBox(b.accent, 0, signY+0.08, ffZ+ffThick*0.5+0.11, W*0.76, 0.76, 0.06)

	// Covered boardwalk porch roof with rough-hewn posts, knee braces, and hitching rail.
	porchRoofY := deckH + wallH*0.84
	mpstAddHipRoof(b.roof, 0, porchRoofY, D*0.5+porchD*0.5, W+0.3, porchD+0.25, W+0.2, 0.15, 0.45)
	colZ := D*0.5 + porchD - 0.16
	colH := porchRoofY - deckH
	for i := 0; i < cfg.columns; i++ {
		t := float64(i) / float64(cfg.columns-1)
		cx := -W*0.45 + W*0.90*t
		mpstAddBox(b.trim, cx, deckH, colZ, 0.16, colH, 0.16)
		// Diagonal knee braces at top of post.
		mpstAddBoxRotY(b.trim, cx, deckH+colH-0.36, colZ-0.18, 0.10, 0.36, 0.10, 0.35)
	}
	// Hitching rail in front of boardwalk.
	hitchZ := stepZBack + stepRun*0.65
	hitchX := W * 0.36
	mpstAddBox(b.trim, hitchX-0.75, 0, hitchZ, 0.11, 1.02, 0.11)
	mpstAddBox(b.trim, hitchX+0.75, 0, hitchZ, 0.11, 1.02, 0.11)
	mpstAddCylinderOriented(b.trim, mpstVec3{hitchX - 0.85, 0.92, hitchZ}, mpstVec3{hitchX + 0.85, 0.92, hitchZ}, 0.045, 0.045, 8, true, true)

	// Heavy plank double doors + frontier sash windows.
	doorW := 1.48
	doorH := math.Min(2.25, wallH*0.74)
	mpstAddBox(b.trim, 0, deckH, D*0.5+0.04, doorW+0.24, doorH+0.20, 0.14)
	mpstAddBox(b.door, -doorW*0.25-0.015, deckH, D*0.5+0.08, doorW*0.47, doorH, 0.10)
	mpstAddBox(b.door, doorW*0.25+0.015, deckH, D*0.5+0.08, doorW*0.47, doorH, 0.10)
	winY := deckH + wallH*0.46
	for _, sign := range []float64{-1, 1} {
		mpstAddWindow(b.trim, b.glass, sign*W*0.32, winY, D*0.5, 1.05, 1.18, "+z", 2, 2)
		mpstAddWindow(b.trim, b.glass, sign*W*0.5, winY, 0, 1.0, 1.15, map[bool]string{true: "+x", false: "-x"}[sign > 0], 2, 2)
	}
	mpstAddWindow(b.trim, b.glass, 0, winY, -D*0.5, 1.1, 1.15, "-z", 2, 2)

	// Stacked wooden mail crates on the boardwalk (subtle seed jitter).
	crateX := -W * 0.34
	crateZ := D*0.5 + porchD*0.46
	mpstAddMailCrate(b.door, b.trim, crateX, deckH, crateZ, 0.62, (rng.Float64()-0.5)*0.22)
	mpstAddMailCrate(b.door, b.trim, crateX+0.68, deckH, crateZ+0.06, 0.52, (rng.Float64()-0.5)*0.28)
	mpstAddMailCrate(b.door, b.trim, crateX+0.14, deckH+0.53, crateZ-0.02, 0.46, (rng.Float64()-0.5)*0.35)

	// Optional telegraph pole insulator mast.
	if cfg.flagpole {
		px := W*0.5 + 0.55
		pz := D*0.5 - 0.65
		poleH := math.Max(H+1.6, 7.2)
		mpstAddCylinderOriented(b.trim, mpstVec3{px, 0, pz}, mpstVec3{px, poleH, pz}, 0.13, 0.08, cfg.segments, true, true)
		// Twin wooden crossarms with glass insulators.
		for _, armY := range []float64{poleH - 0.35, poleH - 0.95} {
			mpstAddBox(b.trim, px, armY, pz, 1.55, 0.11, 0.11)
			for _, ix := range []float64{-0.62, -0.26, 0.26, 0.62} {
				mpstAddCylinderOriented(b.glass, mpstVec3{px + ix, armY + 0.11, pz}, mpstVec3{px + ix, armY + 0.25, pz}, 0.042, 0.028, 8, true, true)
			}
		}
	}

	// Stagecoach/boardwalk mail drop boxes.
	if cfg.mailboxes > 0 {
		for i := 0; i < cfg.mailboxes; i++ {
			bx := W*0.24 + float64(i)*0.68
			if bx > W*0.46 {
				bx = -W*0.22 - float64(i-2)*0.65
			}
			mpstAddBoxRotY(b.accent, bx, deckH, D*0.5+0.34, 0.46, 0.72, 0.36, (rng.Float64()-0.5)*0.12)
			mpstAddBoxRotY(b.trim, bx, deckH+0.72, D*0.5+0.34, 0.50, 0.08, 0.42, 0)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: British Victorian Red-Pillar-Box Town Post Office
// -----------------------------------------------------------------------------

func mpstBuildBritish(cfg mpstNormalizedOpts, rng *mpstRNG, b mpstBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := math.Min(0.55, H*0.08)
	groundH := H * 0.40
	upperH := H * 0.34
	roofRise := H - plinthH - groundH - upperH
	if roofRise < 1.1 {
		roofRise = 1.1
	}
	stepRun := math.Max(0.8, float64(cfg.steps)*0.26)

	// Dressed sandstone plinth & front pavement steps.
	mpstAddBox(b.trim, 0, 0, 0, W+0.24, plinthH, D+0.24)
	stepW := math.Min(2.4, W*0.28)
	mpstAddSteps(b.trim, 0, D*0.5+0.12, stepW, plinthH, stepRun, cfg.steps)

	// Two-story Victorian brick main building + sandstone quoins & belt course.
	mpstAddBox(b.wall, 0, plinthH, 0, W, groundH+upperH, D)
	beltY := plinthH + groundH
	mpstAddBox(b.trim, 0, beltY-0.12, 0, W+0.26, 0.24, D+0.26)
	eaveY := plinthH + groundH + upperH
	mpstAddBox(b.trim, 0, eaveY-0.18, 0, W+0.42, 0.28, D+0.42)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for q := 0; q < 8; q += 2 {
				qh := (groundH + upperH) / 8.0
				mpstAddBox(b.trim, sx*(W*0.5-0.10), plinthH+float64(q)*qh, sz*(D*0.5-0.10), 0.34, qh*0.92, 0.34)
			}
		}
	}

	// Welsh slate hipped roof + twin brick chimneys with terracotta pots.
	mpstAddHipRoof(b.roof, 0, eaveY+0.10, 0, W+0.36, D+0.36, W*0.56, D*0.36, roofRise)
	for _, sx := range []float64{-1, 1} {
		cx := sx * W * 0.34
		mpstAddBox(b.wall, cx, eaveY+roofRise*0.45, -D*0.12, 0.72, roofRise*0.85, 0.72)
		mpstAddBox(b.trim, cx, eaveY+roofRise*1.28, -D*0.12, 0.84, 0.12, 0.84)
		for _, pz := range []float64{-0.16, 0.16} {
			mpstAddCylinderOriented(b.accent, mpstVec3{cx, eaveY + roofRise*1.40, -D*0.12 + pz},
				mpstVec3{cx, eaveY + roofRise*1.68, -D*0.12 + pz}, 0.11, 0.08, 8, false, true)
		}
	}

	// Iconic crimson-painted Victorian storefront fascia + pilasters + display glazing.
	fasciaH := 0.62
	mpstAddBox(b.accent, 0, beltY-fasciaH-0.08, D*0.5+0.14, W*0.94, fasciaH, 0.24)
	mpstAddBox(b.trim, 0, beltY-fasciaH-0.16, D*0.5+0.16, W*0.96, 0.10, 0.28)
	mpstAddBox(b.trim, 0, beltY-0.08, D*0.5+0.18, W*0.98, 0.14, 0.32)

	// Storefront pilasters (controlled by columns).
	pilH := groundH - fasciaH - 0.16
	for i := 0; i < cfg.columns; i++ {
		t := float64(i) / float64(cfg.columns-1)
		px := -W*0.45 + W*0.90*t
		mpstAddBox(b.accent, px, plinthH, D*0.5+0.10, 0.28, pilH, 0.20)
		mpstAddBox(b.trim, px, plinthH, D*0.5+0.12, 0.34, 0.26, 0.24)
	}
	// Recessed double doors + fanlight + flanking shopfront display windows.
	doorW := math.Min(1.65, W*0.20)
	doorH := pilH * 0.84
	mpstAddBox(b.door, -doorW*0.25-0.02, plinthH, D*0.5+0.05, doorW*0.46, doorH, 0.10)
	mpstAddBox(b.door, doorW*0.25+0.02, plinthH, D*0.5+0.05, doorW*0.46, doorH, 0.10)
	mpstAddBox(b.glass, 0, plinthH+doorH+0.04, D*0.5+0.05, doorW, pilH-doorH-0.08, 0.08)
	for _, sign := range []float64{-1, 1} {
		shopX := sign * (W * 0.29)
		mpstAddBox(b.accent, shopX, plinthH, D*0.5+0.08, W*0.30, 0.62, 0.14)
		mpstAddWindow(b.trim, b.glass, shopX, plinthH+0.62+(pilH-0.68)*0.5, D*0.5+0.04, W*0.28, pilH-0.78, "+z", 3, 2)
	}

	// Arched upper-story Victorian windows with sandstone arch hoods & keystones.
	upperWinY := beltY + upperH*0.46
	upperBays := 4
	for i := 0; i < upperBays; i++ {
		wx := -W*0.35 + W*0.70*float64(i)/float64(upperBays-1)
		mpstAddWindow(b.trim, b.glass, wx, upperWinY, D*0.5, 1.02, upperH*0.52, "+z", 2, 2)
		// Semicircular sandstone arch hood + keystone.
		archY := upperWinY + upperH*0.26
		mpstAddCylinderOriented(b.trim, mpstVec3{wx, archY, D*0.5 - 0.02}, mpstVec3{wx, archY, D*0.5 + 0.12}, 0.56, 0.56, cfg.segments, false, true)
		mpstAddCylinderOriented(b.glass, mpstVec3{wx, archY, D*0.5 + 0.04}, mpstVec3{wx, archY, D*0.5 + 0.13}, 0.44, 0.44, cfg.segments, false, true)
		mpstAddBox(b.trim, wx, archY+0.44, D*0.5+0.10, 0.18, 0.24, 0.16)
	}
	for _, side := range []string{"+x", "-x"} {
		sx := W * 0.5
		if side == "-x" {
			sx = -W * 0.5
		}
		mpstAddWindow(b.trim, b.glass, sx, upperWinY, -D*0.18, 1.0, upperH*0.50, side, 2, 2)
		mpstAddWindow(b.trim, b.glass, sx, upperWinY, D*0.18, 1.0, upperH*0.50, side, 2, 2)
	}

	// Optional rooftop flagpole behind front eave.
	if cfg.flagpole {
		mpstAddFlagpole(b.door, b.accent, b.trim, 0, eaveY+roofRise, 0, math.Max(2.8, H*0.38), cfg.segments, rng.Float64()*math.Pi*2)
	}

	// Classic cylindrical red British pillar postboxes outside on the pavement.
	if cfg.mailboxes > 0 {
		pbZ := D*0.5 + stepRun + 0.65
		for i := 0; i < cfg.mailboxes; i++ {
			side := 1.0
			if i%2 == 1 {
				side = -1.0
			}
			slot := float64(i / 2)
			pbX := side * (stepW*0.5 + 0.85 + slot*0.95)
			mpstAddUKPillarBox(b.accent, b.door, b.trim, pbX, pbZ, cfg.segments)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Modern Concrete-and-Glass Parcel Logistics Branch
// -----------------------------------------------------------------------------

func mpstBuildModern(cfg mpstNormalizedOpts, rng *mpstRNG, b mpstBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := math.Min(0.42, H*0.09)
	bodyH := H - plinthH - 0.35
	awningD := math.Max(2.4, D*0.28)
	stepRun := math.Max(0.75, float64(cfg.steps)*0.26)

	// Low architectural concrete plinth + wide minimalist steps.
	mpstAddBox(b.trim, 0, 0, 0, W+0.4, plinthH, D+0.4)
	stepW := math.Min(4.2, W*0.36)
	mpstAddSteps(b.trim, 0, D*0.5+0.20, stepW, plinthH, stepRun, cfg.steps)

	// Main architectural concrete volume + dark rooftop parapet coping + flat roof deck.
	mpstAddBox(b.wall, 0, plinthH, 0, W, bodyH, D)
	roofY := plinthH + bodyH
	mpstAddBox(b.roof, 0, roofY, 0, W*0.96, 0.14, D*0.94)
	// Perimeter parapet walls.
	mpstAddBox(b.trim, 0, roofY, D*0.5-0.12, W+0.12, 0.35, 0.24)
	mpstAddBox(b.trim, 0, roofY, -D*0.5+0.12, W+0.12, 0.35, 0.24)
	mpstAddBox(b.trim, W*0.5-0.12, roofY, 0, 0.24, 0.35, D)
	mpstAddBox(b.trim, -W*0.5+0.12, roofY, 0, 0.24, 0.35, D)

	// Rooftop HVAC mechanical louver boxes (subtle seed offset).
	hvacX := -W*0.24 + (rng.Float64()-0.5)*0.4
	mpstAddBox(b.trim, hvacX, roofY+0.14, -D*0.18, 2.2, 0.72, 1.5)
	mpstAddBox(b.roof, hvacX+2.6, roofY+0.14, -D*0.20, 1.4, 0.56, 1.2)

	// Sleek cantilevered steel-and-glass entry awning.
	awningY := plinthH + bodyH*0.64
	awningW := W * 0.76
	mpstAddBox(b.trim, 0, awningY, D*0.5+awningD*0.5, awningW, 0.22, awningD)
	mpstAddBox(b.accent, 0, awningY+0.04, D*0.5+awningD+0.02, awningW, 0.14, 0.06)
	// Illuminated postal fascia signage above the cantilevered awning.
	signW := math.Min(5.2, W*0.42)
	mpstAddBox(b.accent, 0, awningY+0.48, D*0.5+0.18, signW, 0.76, 0.22)
	mpstAddBox(b.glass, 0, awningY+0.58, D*0.5+0.30, signW*0.86, 0.54, 0.05)

	// Floor-to-ceiling curtain-wall glass facade + vertical aluminum fins (columns).
	glazeW := W * 0.72
	glazeH := bodyH * 0.84
	mpstAddBox(b.glass, 0, plinthH+0.08, D*0.5+0.04, glazeW, glazeH, 0.08)
	for i := 0; i < cfg.columns; i++ {
		t := float64(i) / float64(cfg.columns-1)
		fx := -glazeW*0.5 + glazeW*t
		mpstAddBox(b.trim, fx, plinthH, D*0.5+0.14, 0.16, bodyH, 0.34)
	}
	// Automatic sliding glass double doors with dark aluminum frames.
	doorW := math.Min(2.4, glazeW*0.30)
	doorH := math.Min(2.55, bodyH*0.60)
	mpstAddBox(b.door, 0, plinthH, D*0.5+0.10, doorW+0.24, doorH+0.12, 0.12)
	mpstAddBox(b.glass, -doorW*0.24, plinthH+0.06, D*0.5+0.14, doorW*0.44, doorH-0.10, 0.06)
	mpstAddBox(b.glass, doorW*0.24, plinthH+0.06, D*0.5+0.14, doorW*0.44, doorH-0.10, 0.06)

	// Side parcel-locker bank (+X) and service bay (-X).
	mpstAddBox(b.accent, W*0.5+0.14, plinthH, 0, 0.28, bodyH*0.58, D*0.52)
	mpstAddBox(b.trim, W*0.5+0.28, plinthH+bodyH*0.28, 0, 0.06, 0.45, 0.55)
	mpstAddBox(b.door, -W*0.5-0.06, plinthH, -D*0.10, 0.14, bodyH*0.68, D*0.38)
	// Rear ribbon window.
	mpstAddWindow(b.trim, b.glass, 0, plinthH+bodyH*0.56, -D*0.5, W*0.64, bodyH*0.32, "-z", 5, 1)

	// Optional modern brushed-steel flagpole on front plaza.
	if cfg.flagpole {
		mpstAddFlagpole(b.trim, b.accent, b.door, -W*0.44, 0, D*0.5+awningD*0.75, math.Max(4.6, H*1.10), cfg.segments, rng.Float64()*math.Pi*2)
	}

	// Drive-up modern express parcel drop boxes.
	if cfg.mailboxes > 0 {
		dbZ := D*0.5 + awningD + 0.55
		for i := 0; i < cfg.mailboxes; i++ {
			dbX := stepW*0.5 + 0.75 + float64(i)*0.78
			if dbX > W*0.52 {
				dbX = -stepW*0.5 - 0.75 - float64(i-2)*0.78
			}
			yaw := (rng.Float64() - 0.5) * 0.10
			mpstAddModernDropbox(b.accent, b.trim, b.door, dbX, dbZ, yaw)
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG, color, and I/O helpers
// -----------------------------------------------------------------------------

type mpstRNG struct {
	state uint64
}

func mpstNewRNG(seed int64) *mpstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpstRNG{state: s}
}

func (r *mpstRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpstRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mpstCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpstCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpstCleanZero(v[0]), mpstCleanZero(v[1]), mpstCleanZero(v[2])}
}

func mpstIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpstParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mpstSRGBToLinear(float64(r) / 255.0),
		mpstSRGBToLinear(float64(g) / 255.0),
		mpstSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mpstSRGBToLinear(c float64) float64 {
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

func mpstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpostoffice-*.tmp")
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
