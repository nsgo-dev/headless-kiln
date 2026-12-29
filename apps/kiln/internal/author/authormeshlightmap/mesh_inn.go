package authormeshlightmap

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
	minnDefaultPreset   = "coaching"
	minnDefaultLength   = 14.0
	minnDefaultWidth    = 10.0
	minnDefaultHeight   = 8.5
	minnDefaultStories  = 2
	minnDefaultRooms    = 4
	minnDefaultChimney  = true
	minnDefaultSign     = true
	minnDefaultSegments = 16
	minnDefaultSeed     = int64(1)

	minnMinStories  = 1
	minnMaxStories  = 4
	minnMinRooms    = 2
	minnMaxRooms    = 8
	minnMinSegments = 6
	minnMaxSegments = 48
)

// MeshInnOptions configures BuildMeshInn and WriteMeshInnGLB.
type MeshInnOptions struct {
	Preset     string
	Length     float64
	Width      float64
	Height     float64
	Stories    int
	Rooms      int
	Chimney    bool
	Sign       bool
	Segments   int
	Seed       int64
	WallColor  string
	WoodColor  string
	RoofColor  string
	GlassColor string
	GlowColor  string
}

// DefaultMeshInnOptions returns the default procedural inn generator options.
func DefaultMeshInnOptions() MeshInnOptions {
	return MeshInnOptions{
		Preset:   minnDefaultPreset,
		Length:   minnDefaultLength,
		Width:    minnDefaultWidth,
		Height:   minnDefaultHeight,
		Stories:  minnDefaultStories,
		Rooms:    minnDefaultRooms,
		Chimney:  minnDefaultChimney,
		Sign:     minnDefaultSign,
		Segments: minnDefaultSegments,
		Seed:     minnDefaultSeed,
	}
}

// MeshInnReport summarizes a BuildMeshInn or WriteMeshInnGLB run.
type MeshInnReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	Height     float64    `json:"height"`
	Stories    int        `json:"stories"`
	Rooms      int        `json:"rooms"`
	Chimney    bool       `json:"chimney"`
	Sign       bool       `json:"sign"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	WallColor  string     `json:"wallColor"`
	WoodColor  string     `json:"woodColor"`
	RoofColor  string     `json:"roofColor"`
	GlassColor string     `json:"glassColor"`
	GlowColor  string     `json:"glowColor"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type minnPalette struct {
	wall  string
	wood  string
	roof  string
	glass string
	glow  string
}

func minnDefaultPalette(preset string) minnPalette {
	switch preset {
	case "ryokan":
		return minnPalette{
			wall:  "#e5dfd2",
			wood:  "#5c3924",
			roof:  "#3b4048",
			glass: "#6b818c",
			glow:  "#ffd28a",
		}
	case "chalet":
		return minnPalette{
			wall:  "#8a867e",
			wood:  "#6e4427",
			roof:  "#5e3a2c",
			glass: "#5f7d91",
			glow:  "#ffbe63",
		}
	case "caravanserai":
		return minnPalette{
			wall:  "#cfa97b",
			wood:  "#5a3a22",
			roof:  "#b58c5e",
			glass: "#4e6773",
			glow:  "#ffaa44",
		}
	case "motel":
		return minnPalette{
			wall:  "#e6dec8",
			wood:  "#2f6f73",
			roof:  "#c85a3a",
			glass: "#6e99ad",
			glow:  "#ff4d88",
		}
	default: // coaching
		return minnPalette{
			wall:  "#c9bfa8",
			wood:  "#4b3322",
			roof:  "#4a4f57",
			glass: "#5b7382",
			glow:  "#ffb85c",
		}
	}
}

type minnNormalizedOpts struct {
	preset     string
	length     float64
	width      float64
	height     float64
	stories    int
	rooms      int
	chimney    bool
	sign       bool
	segments   int
	seed       int64
	wallHex    string
	woodHex    string
	roofHex    string
	glassHex   string
	glowHex    string
	wallColor  [3]float64
	woodColor  [3]float64
	roofColor  [3]float64
	glassColor [3]float64
	glowColor  [3]float64
}

func minnNormalizeOptions(opts MeshInnOptions) (minnNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = minnDefaultPreset
	}
	switch preset {
	case "coaching", "ryokan", "chalet", "caravanserai", "motel":
	default:
		return minnNormalizedOpts{}, fmt.Errorf("gen mesh inn: unsupported preset %q (want coaching, ryokan, chalet, caravanserai, or motel)", opts.Preset)
	}

	if !minnIsFinite(opts.Length) || opts.Length <= 0 {
		return minnNormalizedOpts{}, fmt.Errorf("gen mesh inn: length must be finite and > 0, got %v", opts.Length)
	}
	if !minnIsFinite(opts.Width) || opts.Width <= 0 {
		return minnNormalizedOpts{}, fmt.Errorf("gen mesh inn: width must be finite and > 0, got %v", opts.Width)
	}
	if !minnIsFinite(opts.Height) || opts.Height <= 0 {
		return minnNormalizedOpts{}, fmt.Errorf("gen mesh inn: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Stories < minnMinStories || opts.Stories > minnMaxStories {
		return minnNormalizedOpts{}, fmt.Errorf("gen mesh inn: stories must be in [%d, %d], got %d", minnMinStories, minnMaxStories, opts.Stories)
	}
	if opts.Rooms < minnMinRooms || opts.Rooms > minnMaxRooms {
		return minnNormalizedOpts{}, fmt.Errorf("gen mesh inn: rooms must be in [%d, %d], got %d", minnMinRooms, minnMaxRooms, opts.Rooms)
	}
	if opts.Segments < minnMinSegments || opts.Segments > minnMaxSegments {
		return minnNormalizedOpts{}, fmt.Errorf("gen mesh inn: segments must be in [%d, %d], got %d", minnMinSegments, minnMaxSegments, opts.Segments)
	}

	pal := minnDefaultPalette(preset)
	resolveColor := func(raw, fallback, label string) ([3]float64, string, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		lin, canon, err := minnParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, "", diag.Usagef("-%s: %v", label, err)
		}
		return lin, canon, nil
	}

	wallCol, wallHex, err := resolveColor(opts.WallColor, pal.wall, "wall-color")
	if err != nil {
		return minnNormalizedOpts{}, err
	}
	woodCol, woodHex, err := resolveColor(opts.WoodColor, pal.wood, "wood-color")
	if err != nil {
		return minnNormalizedOpts{}, err
	}
	roofCol, roofHex, err := resolveColor(opts.RoofColor, pal.roof, "roof-color")
	if err != nil {
		return minnNormalizedOpts{}, err
	}
	glassCol, glassHex, err := resolveColor(opts.GlassColor, pal.glass, "glass-color")
	if err != nil {
		return minnNormalizedOpts{}, err
	}
	glowCol, glowHex, err := resolveColor(opts.GlowColor, pal.glow, "glow-color")
	if err != nil {
		return minnNormalizedOpts{}, err
	}

	return minnNormalizedOpts{
		preset:     preset,
		length:     opts.Length,
		width:      opts.Width,
		height:     opts.Height,
		stories:    opts.Stories,
		rooms:      opts.Rooms,
		chimney:    opts.Chimney,
		sign:       opts.Sign,
		segments:   opts.Segments,
		seed:       opts.Seed,
		wallHex:    wallHex,
		woodHex:    woodHex,
		roofHex:    roofHex,
		glassHex:   glassHex,
		glowHex:    glowHex,
		wallColor:  wallCol,
		woodColor:  woodCol,
		roofColor:  roofCol,
		glassColor: glassCol,
		glowColor:  glowCol,
	}, nil
}

type minnMats struct {
	wall  *minnSubmesh
	wood  *minnSubmesh
	roof  *minnSubmesh
	glass *minnSubmesh
	glow  *minnSubmesh
}

// BuildMeshInn constructs a deterministic multi-material procedural inn building model.
func BuildMeshInn(opts MeshInnOptions) (*scenemodel.Built, MeshInnReport, error) {
	cfg, err := minnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshInnReport{}, err
	}

	mats := &minnMats{
		wall:  &minnSubmesh{},
		wood:  &minnSubmesh{},
		roof:  &minnSubmesh{},
		glass: &minnSubmesh{},
		glow:  &minnSubmesh{},
	}
	rng := minnNewRNG(cfg.seed)

	switch cfg.preset {
	case "coaching":
		minnBuildCoaching(cfg, rng, mats)
	case "ryokan":
		minnBuildRyokan(cfg, rng, mats)
	case "chalet":
		minnBuildChalet(cfg, rng, mats)
	case "caravanserai":
		minnBuildCaravanserai(cfg, rng, mats)
	case "motel":
		minnBuildMotel(cfg, rng, mats)
	}

	allSubmeshes := []*minnSubmesh{mats.wall, mats.wood, mats.roof, mats.glass, mats.glow}
	bMin, bMax := minnCombinedBounds(allSubmeshes)
	rawH := bMax[1] - bMin[1]
	if rawH <= 1e-9 {
		return nil, MeshInnReport{}, fmt.Errorf("gen mesh inn: preset %q produced degenerate height", cfg.preset)
	}
	shiftY := -bMin[1]
	scaleY := cfg.height / rawH
	for _, sm := range allSubmeshes {
		sm.GroundAndScaleY(shiftY, scaleY)
	}

	pbrMats := minnBuildMaterials(cfg)
	parts := make([]scenemodel.Part, 0, len(allSubmeshes))
	for i, sm := range allSubmeshes {
		if len(sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   pbrMats[i],
		})
	}
	if len(parts) == 0 {
		return nil, MeshInnReport{}, fmt.Errorf("gen mesh inn: preset %q produced no geometry", cfg.preset)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("inn")
	if err := root.AddChild(node); err != nil {
		return nil, MeshInnReport{}, fmt.Errorf("gen mesh inn: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"inn": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "inn",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax = minnCombinedBounds(allSubmeshes)

	rep := MeshInnReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Width:      cfg.width,
		Height:     cfg.height,
		Stories:    cfg.stories,
		Rooms:      cfg.rooms,
		Chimney:    cfg.chimney,
		Sign:       cfg.sign,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		WallColor:  cfg.wallHex,
		WoodColor:  cfg.woodHex,
		RoofColor:  cfg.roofHex,
		GlassColor: cfg.glassHex,
		GlowColor:  cfg.glowHex,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  minnCleanVec3(bMin),
		BoundsMax:  minnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshInnGLB generates a procedural inn building and writes it atomically to outPath.
func WriteMeshInnGLB(outPath string, opts MeshInnOptions) (MeshInnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshInnReport{}, errors.New("gen mesh inn: output path is required")
	}

	built, rep, err := BuildMeshInn(opts)
	if err != nil {
		return MeshInnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshInnReport{}, fmt.Errorf("gen mesh inn: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshInnReport{}, fmt.Errorf("gen mesh inn: mkdir: %w", err)
	}
	if err := minnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshInnReport{}, fmt.Errorf("gen mesh inn: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func minnBuildMaterials(cfg minnNormalizedOpts) [5]scenemodel.Material {
	wallRough, wallMetal := float32(0.86), float32(0.02)
	woodRough, woodMetal := float32(0.72), float32(0.05)
	roofRough, roofMetal := float32(0.68), float32(0.08)
	glassRough, glassMetal := float32(0.14), float32(0.12)
	glowStrength := float32(1.45)

	switch cfg.preset {
	case "ryokan":
		wallRough = 0.88
		woodRough = 0.64
		roofRough = 0.48
		roofMetal = 0.14
		glowStrength = 1.35
	case "chalet":
		wallRough = 0.90
		woodRough = 0.74
		roofRough = 0.78
		glowStrength = 1.40
	case "caravanserai":
		wallRough = 0.92
		woodRough = 0.78
		roofRough = 0.90
		roofMetal = 0.02
		glowStrength = 1.50
	case "motel":
		wallRough = 0.78
		woodRough = 0.36
		woodMetal = 0.42
		roofRough = 0.56
		roofMetal = 0.18
		glowStrength = 2.10
	}

	return [5]scenemodel.Material{
		{
			Name: "inn_wall",
			BaseColor: math3d.Vec4{
				X: float32(cfg.wallColor[0]),
				Y: float32(cfg.wallColor[1]),
				Z: float32(cfg.wallColor[2]),
				W: 1.0,
			},
			Roughness: wallRough,
			Metallic:  wallMetal,
		},
		{
			Name: "inn_wood",
			BaseColor: math3d.Vec4{
				X: float32(cfg.woodColor[0]),
				Y: float32(cfg.woodColor[1]),
				Z: float32(cfg.woodColor[2]),
				W: 1.0,
			},
			Roughness: woodRough,
			Metallic:  woodMetal,
		},
		{
			Name: "inn_roof",
			BaseColor: math3d.Vec4{
				X: float32(cfg.roofColor[0]),
				Y: float32(cfg.roofColor[1]),
				Z: float32(cfg.roofColor[2]),
				W: 1.0,
			},
			Roughness: roofRough,
			Metallic:  roofMetal,
		},
		{
			Name: "inn_glass",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glassColor[0]),
				Y: float32(cfg.glassColor[1]),
				Z: float32(cfg.glassColor[2]),
				W: 1.0,
			},
			Roughness: glassRough,
			Metallic:  glassMetal,
		},
		{
			Name: "inn_glow",
			BaseColor: math3d.Vec4{
				X: float32(cfg.glowColor[0]),
				Y: float32(cfg.glowColor[1]),
				Z: float32(cfg.glowColor[2]),
				W: 1.0,
			},
			Emissive: math3d.Vec3{
				X: float32(cfg.glowColor[0]) * glowStrength,
				Y: float32(cfg.glowColor[1]) * glowStrength,
				Z: float32(cfg.glowColor[2]) * glowStrength,
			},
			Roughness: 0.25,
			Metallic:  0.02,
		},
	}
}

// ---------------------------------------------------------------------------
// Submesh and geometry primitives
// ---------------------------------------------------------------------------

type minnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *minnSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = minnNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *minnSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *minnSubmesh) AddQuad(a, b, c, d minnVec3, au, av, bu, bv, cu, cv, du, dv float64) {
	nx, ny, nz := minnTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, cu, cv)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, du, dv)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *minnSubmesh) AddFlatTri(a, b, c minnVec3, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := minnTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

func (m *minnSubmesh) GroundAndScaleY(shiftY, scaleY float64) {
	for i := range m.positions {
		m.positions[i].Y = float32((float64(m.positions[i].Y) + shiftY) * scaleY)
		if math.Abs(scaleY-1.0) > 1e-6 && scaleY > 1e-9 {
			nx := float64(m.normals[i].X)
			ny := float64(m.normals[i].Y) / scaleY
			nz := float64(m.normals[i].Z)
			nx, ny, nz = minnNormalize3(nx, ny, nz)
			m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

type minnVec3 struct {
	x, y, z float64
}

func minnAdd(a, b minnVec3) minnVec3 { return minnVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func minnSub(a, b minnVec3) minnVec3 { return minnVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func minnScale(a minnVec3, s float64) minnVec3 { return minnVec3{a.x * s, a.y * s, a.z * s} }

func minnCross(a, b minnVec3) minnVec3 {
	return minnVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func minnUnit(a minnVec3) minnVec3 {
	nx, ny, nz := minnNormalize3(a.x, a.y, a.z)
	return minnVec3{nx, ny, nz}
}

func minnRotY(v minnVec3, yaw float64) minnVec3 {
	if yaw == 0 {
		return v
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	return minnVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
}

func minnOrthoBasis(axis minnVec3) (minnVec3, minnVec3, minnVec3) {
	w := minnUnit(axis)
	ref := minnVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = minnVec3{1, 0, 0}
	}
	u := minnUnit(minnCross(ref, w))
	v := minnUnit(minnCross(w, u))
	return u, v, w
}

// minnAddBox adds an axis-aligned or yaw-rotated rectangular prism centered at (cx, cy, cz).
func minnAddBox(m *minnSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) minnVec3 {
		v := minnRotY(minnVec3{lx, ly, lz}, yaw)
		return minnVec3{cx + v.x, cy + v.y, cz + v.z}
	}

	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	// +Z front
	m.AddQuad(p001, p101, p111, p011, 0, 0, sx, 0, sx, sy, 0, sy)
	// -Z back
	m.AddQuad(p100, p000, p010, p110, 0, 0, sx, 0, sx, sy, 0, sy)
	// +X right
	m.AddQuad(p101, p100, p110, p111, 0, 0, sz, 0, sz, sy, 0, sy)
	// -X left
	m.AddQuad(p000, p001, p011, p010, 0, 0, sz, 0, sz, sy, 0, sy)
	// +Y top
	m.AddQuad(p011, p111, p110, p010, 0, 0, sx, 0, sx, sz, 0, sz)
	// -Y bottom
	m.AddQuad(p000, p100, p101, p001, 0, 0, sx, 0, sx, sz, 0, sz)
}

// minnAddCylinder builds a tapered cylinder or polygonal column from p0 to p1.
func minnAddCylinder(m *minnSubmesh, p0, p1 minnVec3, r0, r1 float64, segs int, capStart, capEnd bool) {
	axis := minnSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || segs < 3 {
		return
	}
	uAxis, vAxis, wAxis := minnOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base minnVec3, rad, angle float64) minnVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return minnAdd(base, minnAdd(minnScale(uAxis, rad*c), minnScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) minnVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := minnAdd(minnScale(uAxis, c), minnScale(vAxis, s))
		return minnUnit(minnAdd(minnScale(radDir, nr), minnScale(wAxis, nw)))
	}

	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)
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
		ns := minnScale(wAxis, -1)
		ctr := m.AddVertex(p0.x, p0.y, p0.z, ns.x, ns.y, ns.z, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, ns.x, ns.y, ns.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < segs; s++ {
			m.AddTri(ctr, ring[s+1], ring[s])
		}
	}
	if capEnd && r1 > 1e-6 {
		ctr := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < segs; s++ {
			m.AddTri(ctr, ring[s], ring[s+1])
		}
	}
}

// minnAddGableRoof builds a solid pitched gable roof prism (ridge along local X) plus optional gable fill triangles in wallMesh.
func minnAddGableRoof(roofMesh, wallMesh *minnSubmesh, cx, eaveY, cz, spanX, spanZ, ridgeH, overhangX, overhangZ, thickness, yaw float64) {
	if spanX <= 1e-6 || spanZ <= 1e-6 || ridgeH <= 1e-6 {
		return
	}
	pt := func(lx, ly, lz float64) minnVec3 {
		v := minnRotY(minnVec3{lx, ly, lz}, yaw)
		return minnVec3{cx + v.x, eaveY + v.y, cz + v.z}
	}

	// Gable end triangles (wall infill beneath the roof).
	if wallMesh != nil {
		hx := spanX * 0.5
		hz := spanZ * 0.5
		// +X gable
		wallMesh.AddFlatTri(pt(hx, 0, hz), pt(hx, 0, -hz), pt(hx, ridgeH, 0), 0, 0, spanZ, 0, spanZ*0.5, ridgeH)
		// -X gable
		wallMesh.AddFlatTri(pt(-hx, 0, -hz), pt(-hx, 0, hz), pt(-hx, ridgeH, 0), 0, 0, spanZ, 0, spanZ*0.5, ridgeH)
	}

	rx := spanX*0.5 + overhangX
	rz := spanZ*0.5 + overhangZ
	slopeLen := math.Hypot(rz, ridgeH)
	ny := rz / slopeLen
	nz := ridgeH / slopeLen

	// Build front (+Z) and back (-Z) thick roof slopes.
	for _, side := range []float64{1.0, -1.0} {
		// Top outer corners
		r0 := pt(-rx, ridgeH+thickness*ny, 0)
		r1 := pt(rx, ridgeH+thickness*ny, 0)
		e0 := pt(-rx, thickness*ny, side*rz)
		e1 := pt(rx, thickness*ny, side*rz)

		// Bottom soffit corners
		rb0 := pt(-rx, ridgeH, 0)
		rb1 := pt(rx, ridgeH, 0)
		eb0 := pt(-rx, 0, side*(rz-thickness*nz))
		eb1 := pt(rx, 0, side*(rz-thickness*nz))

		if side > 0 {
			// Top slope (+Z)
			roofMesh.AddQuad(e0, e1, r1, r0, 0, 0, 2*rx, 0, 2*rx, slopeLen, 0, slopeLen)
			// Underside soffit
			roofMesh.AddQuad(rb0, rb1, eb1, eb0, 0, 0, 2*rx, 0, 2*rx, slopeLen, 0, slopeLen)
			// Eave fascia (+Z)
			roofMesh.AddQuad(eb0, eb1, e1, e0, 0, 0, 2*rx, 0, 2*rx, thickness, 0, thickness)
			// Right verge (+X)
			roofMesh.AddQuad(eb1, rb1, r1, e1, 0, 0, slopeLen, 0, slopeLen, thickness, 0, thickness)
			// Left verge (-X)
			roofMesh.AddQuad(rb0, eb0, e0, r0, 0, 0, slopeLen, 0, slopeLen, thickness, 0, thickness)
		} else {
			// Top slope (-Z)
			roofMesh.AddQuad(e1, e0, r0, r1, 0, 0, 2*rx, 0, 2*rx, slopeLen, 0, slopeLen)
			// Underside soffit
			roofMesh.AddQuad(rb1, rb0, eb0, eb1, 0, 0, 2*rx, 0, 2*rx, slopeLen, 0, slopeLen)
			// Eave fascia (-Z)
			roofMesh.AddQuad(eb1, eb0, e0, e1, 0, 0, 2*rx, 0, 2*rx, thickness, 0, thickness)
			// Right verge (+X)
			roofMesh.AddQuad(rb1, eb1, e1, r1, 0, 0, slopeLen, 0, slopeLen, thickness, 0, thickness)
			// Left verge (-X)
			roofMesh.AddQuad(eb0, rb0, r0, e0, 0, 0, slopeLen, 0, slopeLen, thickness, 0, thickness)
		}
	}
}

// minnAddShedRoof builds a single-slope lean-to roof sloping down toward +localZ.
func minnAddShedRoof(m *minnSubmesh, cx, lowY, cz, spanX, spanZ, riseH, thickness, yaw float64) {
	pt := func(lx, ly, lz float64) minnVec3 {
		v := minnRotY(minnVec3{lx, ly, lz}, yaw)
		return minnVec3{cx + v.x, lowY + v.y, cz + v.z}
	}
	hx, hz := spanX*0.5, spanZ*0.5
	slopeLen := math.Hypot(spanZ, riseH)

	b00 := pt(-hx, riseH, -hz)
	b10 := pt(hx, riseH, -hz)
	b11 := pt(hx, 0, hz)
	b01 := pt(-hx, 0, hz)

	t00 := pt(-hx, riseH+thickness, -hz)
	t10 := pt(hx, riseH+thickness, -hz)
	t11 := pt(hx, thickness, hz)
	t01 := pt(-hx, thickness, hz)

	// Top
	m.AddQuad(t01, t11, t10, t00, 0, 0, spanX, 0, spanX, slopeLen, 0, slopeLen)
	// Bottom
	m.AddQuad(b00, b10, b11, b01, 0, 0, spanX, 0, spanX, slopeLen, 0, slopeLen)
	// Front (+Z)
	m.AddQuad(b01, b11, t11, t01, 0, 0, spanX, 0, spanX, thickness, 0, thickness)
	// Back (-Z)
	m.AddQuad(b10, b00, t00, t10, 0, 0, spanX, 0, spanX, thickness, 0, thickness)
	// Right (+X)
	m.AddQuad(b11, b10, t10, t11, 0, 0, slopeLen, 0, slopeLen, thickness, 0, thickness)
	// Left (-X)
	m.AddQuad(b00, b01, t01, t00, 0, 0, slopeLen, 0, slopeLen, thickness, 0, thickness)
}

// minnAddArchway constructs an arched portal surround with piers, segmented arch voussoirs, and upper spandrel wall.
func minnAddArchway(m *minnSubmesh, cx, baseY, cz, spanW, openH, depth, pierW, topH float64, segs int, yaw float64) {
	if segs < 6 {
		segs = 6
	}
	archSegs := segs / 2
	if archSegs < 4 {
		archSegs = 4
	}
	radius := spanW * 0.5
	springY := openH - radius
	if springY < 0.2*openH {
		springY = 0.2 * openH
		radius = openH - springY
	}
	outerHalfW := radius + pierW
	totalH := openH + topH

	pt := func(lx, ly, lz float64) minnVec3 {
		v := minnRotY(minnVec3{lx, ly, lz}, yaw)
		return minnVec3{cx + v.x, baseY + v.y, cz + v.z}
	}

	// Left and right piers up to spring line.
	minnAddBox(m,
		pt(-radius-pierW*0.5, springY*0.5, 0).x,
		baseY+springY*0.5,
		pt(-radius-pierW*0.5, springY*0.5, 0).z,
		pierW, springY, depth, yaw)
	minnAddBox(m,
		pt(radius+pierW*0.5, springY*0.5, 0).x,
		baseY+springY*0.5,
		pt(radius+pierW*0.5, springY*0.5, 0).z,
		pierW, springY, depth, yaw)

	// Segmented arch ring and spandrel blocks from springY to totalH.
	hz := depth * 0.5
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)

		ix0, iy0 := radius*math.Cos(a0), springY+radius*math.Sin(a0)
		ix1, iy1 := radius*math.Cos(a1), springY+radius*math.Sin(a1)

		ox0, oy0 := outerHalfW*math.Cos(a0), totalH
		ox1, oy1 := outerHalfW*math.Cos(a1), totalH
		if i == 0 {
			ox0 = outerHalfW
			oy0 = springY
		}
		if i == archSegs-1 {
			ox1 = -outerHalfW
			oy1 = springY
		}

		fi0 := pt(ix0, iy0, hz)
		fi1 := pt(ix1, iy1, hz)
		fo0 := pt(ox0, oy0, hz)
		fo1 := pt(ox1, oy1, hz)

		bi0 := pt(ix0, iy0, -hz)
		bi1 := pt(ix1, iy1, -hz)
		bo0 := pt(ox0, oy0, -hz)
		bo1 := pt(ox1, oy1, -hz)

		// Front face (+Z)
		m.AddQuad(fi0, fo0, fo1, fi1, 0, 0, 1, 0, 1, 1, 0, 1)
		// Back face (-Z)
		m.AddQuad(bi1, bo1, bo0, bi0, 0, 0, 1, 0, 1, 1, 0, 1)
		// Intrados (inner arch soffit)
		m.AddQuad(bi0, fi0, fi1, bi1, 0, 0, depth, 0, depth, 1, 0, 1)
		// Outer top/side edge
		m.AddQuad(fo0, bo0, bo1, fo1, 0, 0, depth, 0, depth, 1, 0, 1)
	}
}

// minnAddWindow adds a framed window with sill, lintel, mullions, glazing, and optional warm interior glow.
func minnAddWindow(wood, glass, glow *minnSubmesh, cx, cy, cz, w, h, yaw float64, lit bool) {
	frameT := math.Max(0.06, w*0.07)
	depth := 0.14
	place := func(m *minnSubmesh, lx, ly, lz, sx, sy, sz float64) {
		v := minnRotY(minnVec3{lx, ly, lz}, yaw)
		minnAddBox(m, cx+v.x, cy+ly, cz+v.z, sx, sy, sz, yaw)
	}

	// Sill and lintel
	place(wood, 0, -h*0.5-frameT*0.4, 0.04, w+frameT*2.4, frameT*1.1, depth*1.35)
	place(wood, 0, h*0.5+frameT*0.4, 0.02, w+frameT*2.0, frameT*1.0, depth*1.15)
	// Side jambs
	place(wood, -w*0.5-frameT*0.45, 0, 0.01, frameT, h, depth)
	place(wood, w*0.5+frameT*0.45, 0, 0.01, frameT, h, depth)
	// Center cross mullions
	place(wood, 0, 0, 0.03, frameT*0.55, h, depth*0.5)
	place(wood, 0, 0, 0.03, w, frameT*0.55, depth*0.5)

	if lit {
		place(glow, 0, 0, 0.01, w-frameT*0.2, h-frameT*0.2, 0.04)
		// Thin reflective glass sash strip at top/bottom edge for PBR sheen.
		place(glass, 0, h*0.32, 0.035, w*0.44, h*0.26, 0.02)
	} else {
		place(glass, 0, 0, 0.01, w-frameT*0.2, h-frameT*0.2, 0.04)
	}
}

// minnAddLantern builds a hanging or post-mounted glowing lantern.
func minnAddLantern(wood, glow *minnSubmesh, cx, cy, cz, r, h float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	lSegs := segs
	if lSegs > 14 {
		lSegs = 14
	}
	// Top cap
	minnAddCylinder(wood, minnVec3{cx, cy + h*0.32, cz}, minnVec3{cx, cy + h*0.56, cz}, r*1.25, r*0.25, lSegs, true, true)
	// Glowing body
	minnAddCylinder(glow, minnVec3{cx, cy - h*0.30, cz}, minnVec3{cx, cy + h*0.32, cz}, r*0.85, r*0.98, lSegs, true, true)
	// Bottom base finial
	minnAddCylinder(wood, minnVec3{cx, cy - h*0.46, cz}, minnVec3{cx, cy - h*0.30, cz}, r*0.30, r*1.05, lSegs, true, true)
}

// minnAddBalcony builds a cantilevered timber balcony with brackets, balustrade, and optional flower box.
func minnAddBalcony(wood, wall *minnSubmesh, cx, y, cz, w, d, yaw float64, flowerBox bool) {
	place := func(m *minnSubmesh, lx, ly, lz, sx, sy, sz float64) {
		v := minnRotY(minnVec3{lx, ly, lz}, yaw)
		minnAddBox(m, cx+v.x, y+ly, cz+v.z, sx, sy, sz, yaw)
	}
	// Deck slab
	place(wood, 0, 0, d*0.5, w, 0.14, d)
	// Support corbels under deck
	brackets := int(math.Max(2, math.Round(w/1.6)))
	for i := 0; i < brackets; i++ {
		t := -0.45 + 0.90*float64(i)/float64(brackets-1)
		place(wood, t*w, -0.22, d*0.42, 0.14, 0.34, d*0.75)
	}
	// Railing posts and rails
	railH := 0.92
	posts := int(math.Max(3, math.Round(w/0.9)))
	for i := 0; i < posts; i++ {
		t := -0.48 + 0.96*float64(i)/float64(posts-1)
		place(wood, t*w, railH*0.5, d-0.06, 0.08, railH, 0.08)
	}
	// Top and mid rails
	place(wood, 0, railH, d-0.06, w, 0.09, 0.10)
	place(wood, 0, railH*0.48, d-0.06, w, 0.24, 0.05)
	// Side rails
	place(wood, -w*0.5+0.05, railH, d*0.5, 0.09, 0.09, d)
	place(wood, w*0.5-0.05, railH, d*0.5, 0.09, 0.09, d)

	if flowerBox {
		place(wood, 0, railH*0.74, d+0.12, w*0.72, 0.24, 0.24)
		if wall != nil {
			// Soil/foliage mound block inside flower box
			place(wall, 0, railH*0.88, d+0.12, w*0.66, 0.14, 0.18)
		}
	}
}

// minnAddDormer adds a pitched gable dormer projecting from a roof slope along +localZ.
func minnAddDormer(mats *minnMats, cx, baseY, cz, w, h, d, yaw float64, lit bool) {
	place := func(m *minnSubmesh, lx, ly, lz, sx, sy, sz float64) {
		v := minnRotY(minnVec3{lx, ly, lz}, yaw)
		minnAddBox(m, cx+v.x, baseY+ly, cz+v.z, sx, sy, sz, yaw)
	}
	// Dormer box body
	place(mats.wall, 0, h*0.5, d*0.35, w, h, d)
	// Mini gable roof (ridge along local Z, so rotated by yaw+pi/2)
	v := minnRotY(minnVec3{0, 0, d * 0.42}, yaw)
	minnAddGableRoof(mats.roof, mats.wall, cx+v.x, baseY+h, cz+v.z, d*1.1, w, h*0.55, 0.14, 0.18, 0.10, yaw+math.Pi*0.5)
	// Dormer window on front (+localZ)
	wv := minnRotY(minnVec3{0, 0, d*0.85 + 0.02}, yaw)
	minnAddWindow(mats.wood, mats.glass, mats.glow, cx+wv.x, baseY+h*0.52, cz+wv.z, w*0.58, h*0.60, yaw, lit)
}

// minnAddStairs builds an exterior staircase climbing from (x0,y0,z0) to (x1,y1,z1) with handrails.
func minnAddStairs(wood *minnSubmesh, x0, y0, z0, x1, y1, z1, width float64, steps int) {
	if steps < 3 {
		steps = 3
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	horiz := math.Hypot(dx, dz)
	if horiz < 1e-4 {
		return
	}
	yaw := math.Atan2(dx, dz)
	stepDepth := horiz / float64(steps)
	stepRise := dy / float64(steps)

	for i := 0; i < steps; i++ {
		t := (float64(i) + 0.5) / float64(steps)
		sx := x0 + dx*t
		sy := y0 + dy*t
		sz := z0 + dz*t
		minnAddBox(wood, sx, sy, sz, width, math.Max(0.08, stepRise*0.42), stepDepth*1.08, yaw)
	}

	// Twin stringer rails and handrails.
	rx := math.Cos(yaw) * (width * 0.48)
	rz := -math.Sin(yaw) * (width * 0.48)
	for _, side := range []float64{-1, 1} {
		ox, oz := side*rx, side*rz
		minnAddCylinder(wood, minnVec3{x0 + ox, y0, z0 + oz}, minnVec3{x1 + ox, y1, z1 + oz}, 0.06, 0.06, 6, true, true)
		minnAddCylinder(wood, minnVec3{x0 + ox, y0 + 0.92, z0 + oz}, minnVec3{x1 + ox, y1 + 0.92, z1 + oz}, 0.04, 0.04, 6, true, true)
		// Stanchions
		for k := 0; k <= 3; k++ {
			ft := float64(k) / 3.0
			px := x0 + ox + dx*ft
			py := y0 + dy*ft
			pz := z0 + oz + dz*ft
			minnAddCylinder(wood, minnVec3{px, py, pz}, minnVec3{px, py + 0.92, pz}, 0.035, 0.035, 6, true, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 1: Coaching (Medieval L-Shaped Roadside Coaching Inn)
// ---------------------------------------------------------------------------

func minnBuildCoaching(cfg minnNormalizedOpts, rng *minnRNG, mats *minnMats) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	stories := cfg.stories

	// Split height into stories + steep gable roof.
	roofH := H * 0.36
	bodyH := H - roofH
	storyH := bodyH / float64(stories)

	// Main wing along X (rear half of Z) + L-return wing on +X side toward +Z.
	mainD := W * 0.54
	mainCZ := -W*0.5 + mainD*0.5
	wingW := L * 0.36
	wingD := W * 0.46
	wingCX := L*0.5 - wingW*0.5
	wingCZ := mainCZ + mainD*0.5 + wingD*0.5 - 0.15

	// Ground stone plinth & courtyard paving apron.
	minnAddBox(mats.wall, 0, 0.22, mainCZ, L+0.3, 0.44, mainD+0.3, 0)
	minnAddBox(mats.wall, wingCX, 0.22, wingCZ, wingW+0.3, 0.44, wingD+0.3, 0)

	// Ground floor of main wing: left block, arched carriage gateway, right block.
	gateW := math.Min(L*0.22, 3.0)
	gateX := -L * 0.10
	leftW := (gateX - gateW*0.5) - (-L * 0.5)
	rightW := (L * 0.5) - (gateX + gateW*0.5)
	if leftW > 0.4 {
		minnAddBox(mats.wall, -L*0.5+leftW*0.5, storyH*0.5, mainCZ, leftW, storyH, mainD, 0)
	}
	if rightW > 0.4 {
		minnAddBox(mats.wall, gateX+gateW*0.5+rightW*0.5, storyH*0.5, mainCZ, rightW, storyH, mainD, 0)
	}
	// Monumental arched carriage gateway through the ground floor.
	minnAddArchway(mats.wall, gateX, 0, mainCZ, gateW*0.86, storyH*0.84, mainD+0.12, gateW*0.14, storyH*0.16, cfg.segments, 0)
	// Swung-open heavy timber carriage gate leaves inside the arch.
	minnAddBox(mats.wood, gateX-gateW*0.38, storyH*0.38, mainCZ+mainD*0.26, 0.12, storyH*0.74, gateW*0.36, 0.25)
	minnAddBox(mats.wood, gateX+gateW*0.38, storyH*0.38, mainCZ+mainD*0.26, 0.12, storyH*0.74, gateW*0.36, -0.25)

	// Ground floor of side L-wing.
	minnAddBox(mats.wall, wingCX, storyH*0.5, wingCZ, wingW, storyH, wingD, 0)
	// Inn tavern front door on side wing facing courtyard (-X).
	doorZ := wingCZ + wingD*0.10
	minnAddBox(mats.wood, wingCX-wingW*0.5-0.06, storyH*0.40, doorZ, 0.16, storyH*0.76, 1.25, 0)
	// Small timber entry porch hood over tavern door.
	minnAddShedRoof(mats.roof, wingCX-wingW*0.5-0.55, storyH*0.78, doorZ, 1.9, 1.15, 0.42, 0.12, -math.Pi*0.5)

	// Upper stories with medieval jettied overhang and half-timbering.
	for s := 1; s < stories; s++ {
		y0 := float64(s) * storyH
		jetty := 0.22 * float64(s)
		mL := L + jetty*2
		mD := mainD + jetty*2
		wW := wingW + jetty*2
		wD := wingD + jetty*1.2

		minnAddBox(mats.wall, 0, y0+storyH*0.5, mainCZ, mL, storyH, mD, 0)
		minnAddBox(mats.wall, wingCX, y0+storyH*0.5, wingCZ, wW, storyH, wD, 0)

		// Half-timber bressummer beams & vertical studs on front/back of main wing.
		beamT := 0.16
		for _, fz := range []float64{mainCZ + mD*0.5 + 0.04, mainCZ - mD*0.5 - 0.04} {
			minnAddBox(mats.wood, 0, y0+0.08, fz, mL+0.08, beamT, beamT, 0)
			minnAddBox(mats.wood, 0, y0+storyH-0.08, fz, mL+0.08, beamT, beamT, 0)
			studs := cfg.rooms + 2
			for i := 0; i <= studs; i++ {
				sx := -mL*0.5 + mL*float64(i)/float64(studs)
				minnAddBox(mats.wood, sx, y0+storyH*0.5, fz, beamT*0.9, storyH, beamT, 0)
			}
		}
		// Half-timbering on side L-wing courtyard & outer walls.
		for _, fx := range []float64{wingCX - wW*0.5 - 0.04, wingCX + wW*0.5 + 0.04} {
			minnAddBox(mats.wood, fx, y0+0.08, wingCZ, beamT, beamT, wD+0.08, 0)
			minnAddBox(mats.wood, fx, y0+storyH-0.08, wingCZ, beamT, beamT, wD+0.08, 0)
			for i := 0; i <= 3; i++ {
				sz := wingCZ - wD*0.5 + wD*float64(i)/3.0
				minnAddBox(mats.wood, fx, y0+storyH*0.5, sz, beamT, storyH, beamT*0.9, 0)
			}
		}

		// Upper guest windows along main front (+Z) and rear (-Z) facades.
		winW := math.Min(1.05, mL/float64(cfg.rooms*2+1))
		winH := storyH * 0.48
		for i := 0; i < cfg.rooms; i++ {
			wx := -mL*0.42 + (mL*0.84)*(float64(i)+0.5)/float64(cfg.rooms)
			litFront := rng.Float64() < 0.72 || i == 0
			litBack := rng.Float64() < 0.55
			minnAddWindow(mats.wood, mats.glass, mats.glow, wx, y0+storyH*0.54, mainCZ+mD*0.5+0.04, winW, winH, 0, litFront)
			minnAddWindow(mats.wood, mats.glass, mats.glow, wx, y0+storyH*0.54, mainCZ-mD*0.5-0.04, winW, winH, math.Pi, litBack)
		}
		// Side wing upper windows.
		minnAddWindow(mats.wood, mats.glass, mats.glow, wingCX, y0+storyH*0.54, wingCZ+wD*0.5+0.04, winW, winH, 0, true)
		minnAddWindow(mats.wood, mats.glass, mats.glow, wingCX-wW*0.5-0.04, y0+storyH*0.54, wingCZ, winW, winH, -math.Pi*0.5, rng.Float64() < 0.75)
	}

	// Ground floor tavern windows (warmly lit common room).
	gWinW := math.Min(1.15, L*0.09)
	gWinH := storyH * 0.44
	minnAddWindow(mats.wood, mats.glass, mats.glow, wingCX, storyH*0.54, wingCZ+wingD*0.5+0.04, gWinW, gWinH, 0, true)
	minnAddWindow(mats.wood, mats.glass, mats.glow, wingCX+wingW*0.5+0.04, storyH*0.54, wingCZ, gWinW, gWinH, math.Pi*0.5, true)
	if rightW > 1.8 {
		minnAddWindow(mats.wood, mats.glass, mats.glow, gateX+gateW*0.5+rightW*0.5, storyH*0.54, mainCZ+mainD*0.5+0.04, gWinW, gWinH, 0, true)
	}

	// Covered timber stable lean-to on the left courtyard side (-X).
	stableW := L * 0.28
	stableD := W * 0.36
	stableCX := -L*0.5 + stableW*0.5 + 0.15
	stableCZ := mainCZ + mainD*0.5 + stableD*0.5
	stableH := math.Min(storyH*0.88, 2.7)
	// Rear/side timber wall and front open timber posts.
	minnAddBox(mats.wood, stableCX-stableW*0.5+0.08, stableH*0.48, stableCZ, 0.16, stableH*0.96, stableD, 0)
	for i := 0; i <= 2; i++ {
		px := stableCX - stableW*0.45 + stableW*0.90*float64(i)/2.0
		minnAddBox(mats.wood, px, stableH*0.46, stableCZ+stableD*0.46, 0.16, stableH*0.92, 0.16, 0)
	}
	// Hitching rail and stall divider.
	minnAddBox(mats.wood, stableCX, stableH*0.36, stableCZ+stableD*0.46, stableW*0.92, 0.09, 0.09, 0)
	minnAddShedRoof(mats.roof, stableCX, stableH*0.92, stableCZ, stableW+0.4, stableD+0.45, stableH*0.34, 0.14, 0)

	// Steep pitched gable roofs on main wing and L-wing.
	topJetty := 0.22 * float64(stories-1)
	minnAddGableRoof(mats.roof, mats.wall, 0, bodyH, mainCZ, L+topJetty*2, mainD+topJetty*2, roofH, 0.45, 0.45, 0.18, 0)
	minnAddGableRoof(mats.roof, mats.wall, wingCX, bodyH, wingCZ, wingD+topJetty*1.2, wingW+topJetty*2, roofH*0.88, 0.40, 0.40, 0.16, math.Pi*0.5)

	// Pitched dormers along front main roof slope.
	dormers := cfg.rooms - 1
	if dormers < 2 {
		dormers = 2
	}
	if dormers > 4 {
		dormers = 4
	}
	for i := 0; i < dormers; i++ {
		dx := -L*0.36 + (L*0.72)*(float64(i)+0.5)/float64(dormers)
		minnAddDormer(mats, dx, bodyH+roofH*0.18, mainCZ+mainD*0.24, 1.25, 1.35, 1.30, 0, i%2 == 0)
	}

	// Tall stone chimney stack with clay pots.
	if cfg.chimney {
		chimX := L * 0.24
		chimZ := mainCZ - mainD*0.18
		chimBase := bodyH * 0.45
		chimTop := bodyH + roofH*1.12
		minnAddBox(mats.wall, chimX, (chimBase+chimTop)*0.5, chimZ, 1.05, chimTop-chimBase, 1.05, 0)
		minnAddBox(mats.roof, chimX, chimTop+0.08, chimZ, 1.24, 0.16, 1.24, 0)
		for _, ox := range []float64{-0.22, 0.22} {
			minnAddCylinder(mats.roof, minnVec3{chimX + ox, chimTop + 0.14, chimZ}, minnVec3{chimX + ox, chimTop + 0.56, chimZ}, 0.15, 0.12, 8, false, true)
		}
	}

	// Hanging wrought-iron inn lantern sign on front corner.
	if cfg.sign {
		sx := wingCX - wingW*0.5 - 0.05
		sy := storyH * 1.08
		sz := wingCZ + wingD*0.42
		// Wrought-iron wall bracket & diagonal scroll brace
		minnAddBox(mats.wood, sx-0.62, sy, sz, 1.25, 0.09, 0.09, 0)
		minnAddCylinder(mats.wood, minnVec3{sx, sy - 0.55, sz}, minnVec3{sx - 0.72, sy, sz}, 0.04, 0.04, 6, true, true)
		// Hanging signboard
		minnAddBox(mats.wood, sx-0.65, sy-0.54, sz, 0.96, 0.68, 0.09, 0)
		// Warm glowing wrought-iron inn lantern hanging at tip of bracket
		minnAddLantern(mats.wood, mats.glow, sx-1.15, sy-0.36, sz, 0.18, 0.44, cfg.segments)
		// Courtyard gateway lantern
		minnAddLantern(mats.wood, mats.glow, gateX+gateW*0.54, storyH*0.74, mainCZ+mainD*0.5+0.24, 0.15, 0.36, cfg.segments)
	}
}

// ---------------------------------------------------------------------------
// Preset 2: Ryokan (Japanese Cedar Hot-Spring Inn)
// ---------------------------------------------------------------------------

func minnBuildRyokan(cfg minnNormalizedOpts, rng *minnRNG, mats *minnMats) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	stories := cfg.stories

	// Raised stone foundation plinth + stone garden entry apron.
	plinthH := 0.55
	roofH := H * 0.32
	bodyH := H - plinthH - roofH
	storyH := bodyH / float64(stories)

	coreL := L * 0.84
	coreW := W * 0.64
	coreCZ := -W * 0.08

	// Stone base & garden entry stepping stones.
	minnAddBox(mats.wall, 0, plinthH*0.5, coreCZ, coreL+0.8, plinthH, coreW+0.8, 0)
	// Stone garden entry apron in front (+Z).
	for i := 0; i < 4; i++ {
		sz := coreCZ + coreW*0.5 + 0.75 + float64(i)*0.72
		sx := (rng.Float64() - 0.5) * 0.35
		minnAddCylinder(mats.wall, minnVec3{sx, 0, sz}, minnVec3{sx, 0.14, sz}, 0.52, 0.48, 8, true, true)
	}
	// Decorative garden boulders flanking the entry.
	for _, side := range []float64{-1, 1} {
		bx := side * (coreL*0.26 + rng.Float64()*0.3)
		bz := coreCZ + coreW*0.5 + 1.35
		minnAddCylinder(mats.wall, minnVec3{bx, 0, bz}, minnVec3{bx, 0.62, bz}, 0.65, 0.38, 7, true, true)
	}

	// Stacked stories with cedar post-and-beam frame, engawa verandas, and sliding shoji screens.
	for s := 0; s < stories; s++ {
		y0 := plinthH + float64(s)*storyH
		shrink := 1.0 - float64(s)*0.08
		sL := coreL * shrink
		sW := coreW * shrink
		engawaD := 0.85

		// Plaster core walls.
		minnAddBox(mats.wall, 0, y0+storyH*0.5, coreCZ, sL, storyH, sW, 0)

		// Cedar corner & bay posts.
		for i := 0; i <= cfg.rooms; i++ {
			px := -sL*0.5 + sL*float64(i)/float64(cfg.rooms)
			minnAddBox(mats.wood, px, y0+storyH*0.5, coreCZ+sW*0.5+0.04, 0.16, storyH, 0.16, 0)
			minnAddBox(mats.wood, px, y0+storyH*0.5, coreCZ-sW*0.5-0.04, 0.16, storyH, 0.16, 0)
		}
		// Horizontal cedar tie beams.
		minnAddBox(mats.wood, 0, y0+0.10, coreCZ+sW*0.5+0.05, sL+0.2, 0.16, 0.16, 0)
		minnAddBox(mats.wood, 0, y0+storyH-0.10, coreCZ+sW*0.5+0.05, sL+0.2, 0.18, 0.18, 0)

		// Front engawa veranda deck and balustrade.
		minnAddBox(mats.wood, 0, y0+0.08, coreCZ+sW*0.5+engawaD*0.5, sL+0.9, 0.16, engawaD, 0)
		// Veranda outer posts and low wooden rail.
		for i := 0; i <= cfg.rooms; i++ {
			px := -sL*0.5 + sL*float64(i)/float64(cfg.rooms)
			minnAddBox(mats.wood, px, y0+storyH*0.5, coreCZ+sW*0.5+engawaD-0.08, 0.12, storyH, 0.12, 0)
		}
		if s > 0 {
			minnAddBox(mats.wood, 0, y0+0.88, coreCZ+sW*0.5+engawaD-0.08, sL+0.8, 0.10, 0.10, 0)
			minnAddBox(mats.wood, 0, y0+0.46, coreCZ+sW*0.5+engawaD-0.08, sL+0.8, 0.07, 0.07, 0)
		}

		// Sliding shoji screen bays (warm glowing rice paper + cedar lattice + glass transom).
		bayW := sL / float64(cfg.rooms)
		shojiH := storyH * 0.72
		for i := 0; i < cfg.rooms; i++ {
			bx := -sL*0.5 + bayW*(float64(i)+0.5)
			lit := rng.Float64() < 0.80 || s == 0
			// Glowing shoji screen panel on front facade.
			if lit {
				minnAddBox(mats.glow, bx, y0+shojiH*0.5+0.14, coreCZ+sW*0.5+0.04, bayW*0.82, shojiH, 0.05, 0)
			} else {
				minnAddBox(mats.glass, bx, y0+shojiH*0.5+0.14, coreCZ+sW*0.5+0.04, bayW*0.82, shojiH, 0.05, 0)
			}
			// Kumiko lattice strips over shoji.
			minnAddBox(mats.wood, bx, y0+shojiH*0.5+0.14, coreCZ+sW*0.5+0.07, 0.06, shojiH, 0.04, 0)
			minnAddBox(mats.wood, bx, y0+shojiH*0.35+0.14, coreCZ+sW*0.5+0.07, bayW*0.84, 0.05, 0.04, 0)
			minnAddBox(mats.wood, bx, y0+shojiH*0.68+0.14, coreCZ+sW*0.5+0.07, bayW*0.84, 0.05, 0.04, 0)
			// Glass transom above shoji.
			minnAddBox(mats.glass, bx, y0+shojiH+0.22, coreCZ+sW*0.5+0.04, bayW*0.82, storyH*0.12, 0.04, 0)

			// Rear windows.
			minnAddWindow(mats.wood, mats.glass, mats.glow, bx, y0+storyH*0.54, coreCZ-sW*0.5-0.04, bayW*0.55, storyH*0.44, math.Pi, rng.Float64() < 0.5)
		}

		// Intermediate sweeping upturned eave roof between stories.
		if s < stories-1 {
			minnAddCurvedJapaneseRoof(mats.roof, mats.wood, 0, y0+storyH-0.06, coreCZ, sL+1.8, sW+engawaD*2.2+0.8, 0.72, 0.24, 5)
		}
	}

	// Entry genkan porch roof projecting over the front center.
	genkanW := math.Min(coreL*0.32, 3.6)
	genkanD := 1.9
	genkanCZ := coreCZ + coreW*0.5 + genkanD*0.5 + 0.55
	minnAddBox(mats.wood, -genkanW*0.44, plinthH+storyH*0.48, genkanCZ+genkanD*0.40, 0.16, storyH*0.96, 0.16, 0)
	minnAddBox(mats.wood, genkanW*0.44, plinthH+storyH*0.48, genkanCZ+genkanD*0.40, 0.16, storyH*0.96, 0.16, 0)
	minnAddCurvedJapaneseRoof(mats.roof, mats.wood, 0, plinthH+storyH*0.92, genkanCZ, genkanW+0.9, genkanD+0.9, 0.85, 0.22, 4)

	// Main crowning sweeping upturned tile roof.
	topShrink := 1.0 - float64(stories-1)*0.08
	topY := plinthH + bodyH
	minnAddCurvedJapaneseRoof(mats.roof, mats.wood, 0, topY-0.08, coreCZ, coreL*topShrink+2.8, coreW*topShrink+3.2, roofH, 0.42, 6)

	// Hot-spring steam vent cupola on roof ridge.
	if cfg.chimney {
		ventY := topY + roofH*0.86
		minnAddBox(mats.wood, 0, ventY+0.42, coreCZ, 1.5, 0.84, 1.1, 0)
		minnAddBox(mats.glow, 0, ventY+0.42, coreCZ, 1.25, 0.42, 0.90, 0)
		minnAddCurvedJapaneseRoof(mats.roof, mats.wood, 0, ventY+0.82, coreCZ, 2.2, 1.7, 0.52, 0.14, 3)
	}

	// Warm glowing paper chochin lanterns flanking entry & veranda corners.
	if cfg.sign {
		for _, side := range []float64{-1, 1} {
			lx := side * (genkanW*0.46 + 0.35)
			lz := genkanCZ + genkanD*0.45
			// Wooden lantern post
			minnAddBox(mats.wood, lx, plinthH+1.25, lz, 0.14, 2.5, 0.14, 0)
			minnAddBox(mats.wood, lx-side*0.24, plinthH+2.42, lz, 0.55, 0.10, 0.10, 0)
			minnAddLantern(mats.wood, mats.glow, lx-side*0.42, plinthH+1.98, lz, 0.22, 0.56, cfg.segments)
		}
		// Hanging lanterns under front eave corners.
		for _, side := range []float64{-1, 1} {
			minnAddLantern(mats.wood, mats.glow, side*coreL*0.44, plinthH+storyH-0.46, coreCZ+coreW*0.5+0.92, 0.18, 0.46, cfg.segments)
		}
	}
}

// minnAddCurvedJapaneseRoof builds a hipped Japanese tile roof with concave sweeping upturned eaves and heavy ridge beam.
func minnAddCurvedJapaneseRoof(roof, wood *minnSubmesh, cx, baseY, cz, spanX, spanZ, height, upturn float64, rings int) {
	if rings < 2 {
		rings = 2
	}
	hx := spanX * 0.5
	hz := spanZ * 0.5
	ridgeHalfX := math.Max(0.25, hx-hz*0.55)

	ringCorners := func(t float64) [4]minnVec3 {
		// t = 0 at eave, t = 1 at ridge.
		rx := hx*(1.0-t) + ridgeHalfX*t
		rz := hz * (1.0 - t)
		// Concave upward sweep near the eaves.
		curveY := height * math.Pow(t, 1.38)
		eaveLift := upturn * math.Pow(1.0-t, 2.2)
		y := baseY + curveY + eaveLift
		return [4]minnVec3{
			{cx - rx, y, cz + rz}, // front-left
			{cx + rx, y, cz + rz}, // front-right
			{cx + rx, y, cz - rz}, // back-right
			{cx - rx, y, cz - rz}, // back-left
		}
	}

	thick := 0.14
	for r := 0; r < rings; r++ {
		t0 := float64(r) / float64(rings)
		t1 := float64(r+1) / float64(rings)
		c0 := ringCorners(t0)
		c1 := ringCorners(t1)
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			roof.AddQuad(c0[side], c0[next], c1[next], c1[side], 0, t0*4, 4, t0*4, 4, t1*4, 0, t1*4)
			// Underside soffit
			b0a := minnVec3{c0[side].x, c0[side].y - thick, c0[side].z}
			b0b := minnVec3{c0[next].x, c0[next].y - thick, c0[next].z}
			b1a := minnVec3{c1[side].x, c1[side].y - thick, c1[side].z}
			b1b := minnVec3{c1[next].x, c1[next].y - thick, c1[next].z}
			roof.AddQuad(b1a, b1b, b0b, b0a, 0, t1*4, 4, t1*4, 4, t0*4, 0, t0*4)
		}
	}

	// Eave fascia rim
	eave := ringCorners(0)
	for side := 0; side < 4; side++ {
		next := (side + 1) % 4
		a := eave[side]
		b := eave[next]
		ba := minnVec3{a.x, a.y - thick, a.z}
		bb := minnVec3{b.x, b.y - thick, b.z}
		wood.AddQuad(ba, bb, b, a, 0, 0, 4, 0, 4, thick, 0, thick)
	}

	// Heavy ceramic ridge beam and upturned end caps (onigawara).
	ridgeY := baseY + height + 0.12
	minnAddBox(roof, cx, ridgeY, cz, ridgeHalfX*2.0+0.35, 0.28, 0.34, 0)
	for _, side := range []float64{-1, 1} {
		minnAddBox(roof, cx+side*(ridgeHalfX+0.18), ridgeY+0.18, cz, 0.26, 0.48, 0.38, 0)
	}
}

// ---------------------------------------------------------------------------
// Preset 3: Chalet (Alpine Log-and-Stone Mountain Lodge Inn)
// ---------------------------------------------------------------------------

func minnBuildChalet(cfg minnNormalizedOpts, rng *minnRNG, mats *minnMats) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	stories := cfg.stories

	roofH := H * 0.34
	bodyH := H - roofH
	storyH := bodyH / float64(stories)

	coreL := L * 0.82
	coreW := W * 0.72

	// Ground floor: sturdy battered river-stone base.
	minnAddBox(mats.wall, 0, storyH*0.5, 0, coreL+0.28, storyH, coreW+0.28, 0)
	// Stone entry steps and recessed lodge door (+Z).
	minnAddBox(mats.wall, 0, 0.18, coreW*0.5+0.65, 2.8, 0.36, 1.2, 0)
	minnAddBox(mats.wood, 0, storyH*0.42, coreW*0.5+0.16, 1.55, storyH*0.76, 0.18, 0)
	minnAddBox(mats.glow, 0, storyH*0.56, coreW*0.5+0.26, 0.52, 0.56, 0.04, 0)

	// Ground floor lodge windows flanking door.
	for _, side := range []float64{-1, 1} {
		wx := side * coreL * 0.30
		minnAddWindow(mats.wood, mats.glass, mats.glow, wx, storyH*0.54, coreW*0.5+0.18, 1.35, storyH*0.46, 0, true)
	}

	// Upper stories: stacked horizontal timber log walls with interlocking protruding corner log ends.
	for s := 1; s < stories; s++ {
		y0 := float64(s) * storyH
		minnAddBox(mats.wood, 0, y0+storyH*0.5, 0, coreL, storyH, coreW, 0)

		// Protruding notched log courses along front/back and left/right corners.
		logCourses := 6
		logR := storyH / float64(logCourses*2) * 0.92
		logSegs := 8
		if cfg.segments < 10 {
			logSegs = 6
		}
		for c := 0; c < logCourses; c++ {
			ly := y0 + (float64(c)+0.5)*storyH/float64(logCourses)
			// Front & back logs extending past +-X corners.
			for _, fz := range []float64{coreW * 0.5, -coreW * 0.5} {
				minnAddCylinder(mats.wood, minnVec3{-coreL*0.5 - 0.36, ly, fz}, minnVec3{coreL*0.5 + 0.36, ly, fz}, logR, logR, logSegs, true, true)
			}
			// Left & right logs extending past +-Z corners (half-step offset).
			lySide := ly + logR*0.65
			if lySide < y0+storyH {
				for _, fx := range []float64{-coreL * 0.5, coreL * 0.5} {
					minnAddCylinder(mats.wood, minnVec3{fx, lySide, -coreW*0.5 - 0.36}, minnVec3{fx, lySide, coreW*0.5 + 0.36}, logR, logR, logSegs, true, true)
				}
			}
		}

		// Carved wooden flower-box balcony spanning front (+Z) and rear (-Z) facades.
		minnAddBalcony(mats.wood, mats.wall, 0, y0+0.06, coreW*0.5, coreL*0.92, 1.15, 0, true)
		minnAddBalcony(mats.wood, mats.wall, 0, y0+0.06, -coreW*0.5, coreL*0.72, 0.90, math.Pi, true)

		// Upper guest windows & balcony doors.
		winW := math.Min(1.15, coreL/float64(cfg.rooms*2+1))
		winH := storyH * 0.52
		for i := 0; i < cfg.rooms; i++ {
			wx := -coreL*0.40 + (coreL*0.80)*(float64(i)+0.5)/float64(cfg.rooms)
			lit := rng.Float64() < 0.78 || i%2 == 0
			minnAddWindow(mats.wood, mats.glass, mats.glow, wx, y0+storyH*0.54, coreW*0.5+0.08, winW, winH, 0, lit)
			minnAddWindow(mats.wood, mats.glass, mats.glow, wx, y0+storyH*0.54, -coreW*0.5-0.08, winW, winH, math.Pi, rng.Float64() < 0.5)
		}
	}

	// Side gable windows.
	for s := 0; s < stories; s++ {
		y0 := float64(s) * storyH
		for _, side := range []float64{-1, 1} {
			minnAddWindow(mats.wood, mats.glass, mats.glow, side*(coreL*0.5+0.14), y0+storyH*0.54, 0, 1.15, storyH*0.44, side*math.Pi*0.5, rng.Float64() < 0.65)
		}
	}

	// Deep overhanging snow-shedding Alpine gable roof (ridge along Z so broad eaves shelter the front balcony).
	minnAddGableRoof(mats.roof, mats.wood, 0, bodyH, 0, coreW, coreL, roofH, 1.45, 1.25, 0.24, math.Pi*0.5)

	// Exposed heavy ridge beam and purlins protruding under front gable overhang.
	for _, px := range []float64{-coreL * 0.34, 0, coreL * 0.34} {
		py := bodyH + roofH*(1.0-math.Abs(px)/(coreL*0.5)) - 0.15
		minnAddBox(mats.wood, px, py, 0, 0.24, 0.28, coreW+3.0, 0)
	}
	// Front attic gable window.
	minnAddWindow(mats.wood, mats.glass, mats.glow, 0, bodyH+roofH*0.44, coreW*0.5+0.06, 1.20, 1.05, 0, true)

	// Tall river-stone chimney rising up the exterior side wall and above the roofline.
	if cfg.chimney {
		chimX := coreL*0.5 + 0.58
		chimZ := -coreW * 0.14
		chimTop := bodyH + roofH*1.18
		// Tapered stone chimney base + upper shaft.
		minnAddBox(mats.wall, chimX, storyH*0.55, chimZ, 1.45, storyH*1.1, 1.65, 0)
		minnAddBox(mats.wall, chimX, (storyH+chimTop)*0.5, chimZ, 1.08, chimTop-storyH, 1.20, 0)
		// Stone cap slab and spark hood.
		minnAddBox(mats.roof, chimX, chimTop+0.10, chimZ, 1.32, 0.20, 1.42, 0)
		minnAddBox(mats.roof, chimX, chimTop+0.42, chimZ, 1.10, 0.12, 1.20, 0)
		for _, sx := range []float64{-0.42, 0.42} {
			for _, sz := range []float64{-0.46, 0.46} {
				minnAddBox(mats.wall, chimX+sx, chimTop+0.26, chimZ+sz, 0.14, 0.28, 0.14, 0)
			}
		}
	}

	// Alpine carved wooden lodge sign & warm porch lanterns.
	if cfg.sign {
		// Carved timber sign beam over front entry.
		minnAddBox(mats.wood, 0, storyH*0.92, coreW*0.5+0.36, 2.5, 0.46, 0.12, 0)
		for _, side := range []float64{-1, 1} {
			minnAddLantern(mats.wood, mats.glow, side*1.32, storyH*0.76, coreW*0.5+0.34, 0.16, 0.38, cfg.segments)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 4: Caravanserai (Fortified Desert Sandstone Courtyard Inn)
// ---------------------------------------------------------------------------

func minnBuildCaravanserai(cfg minnNormalizedOpts, rng *minnRNG, mats *minnMats) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	stories := cfg.stories

	// Flat crenellated perimeter walls around an open central courtyard.
	parapetH := 0.85
	portalBoost := H * 0.22
	wallH := H - portalBoost
	storyH := (wallH - parapetH) / float64(stories)

	wingThickX := math.Max(2.2, L*0.24)
	wingThickZ := math.Max(2.2, W*0.24)
	innerL := L - wingThickX*2
	innerW := W - wingThickZ*2
	if innerL < 2.4 {
		innerL = 2.4
		wingThickX = (L - innerL) * 0.5
	}
	if innerW < 2.4 {
		innerW = 2.4
		wingThickZ = (W - innerW) * 0.5
	}

	// Courtyard sandstone paving floor & central water well.
	minnAddBox(mats.roof, 0, 0.10, 0, L, 0.20, W, 0)
	minnAddCylinder(mats.wall, minnVec3{0, 0.18, 0}, minnVec3{0, 0.96, 0}, 0.88, 0.84, cfg.segments, true, true)
	minnAddCylinder(mats.glass, minnVec3{0, 0.72, 0}, minnVec3{0, 0.78, 0}, 0.68, 0.68, cfg.segments, false, true)

	// Four perimeter fortified wings (Back -Z, Left -X, Right +X, Front +Z split by monumental portal).
	mainWallH := wallH - parapetH
	// Back wing (-Z)
	minnAddBox(mats.wall, 0, mainWallH*0.5, -W*0.5+wingThickZ*0.5, L, mainWallH, wingThickZ, 0)
	// Left & right wings (-X, +X)
	minnAddBox(mats.wall, -L*0.5+wingThickX*0.5, mainWallH*0.5, 0, wingThickX, mainWallH, innerW, 0)
	minnAddBox(mats.wall, L*0.5-wingThickX*0.5, mainWallH*0.5, 0, wingThickX, mainWallH, innerW, 0)

	// Front wing (+Z) split around monumental arched portal.
	portalW := math.Min(L*0.30, 4.2)
	frontSideW := (L - portalW) * 0.5
	if frontSideW > 0.3 {
		minnAddBox(mats.wall, -L*0.5+frontSideW*0.5, mainWallH*0.5, W*0.5-wingThickZ*0.5, frontSideW, mainWallH, wingThickZ, 0)
		minnAddBox(mats.wall, L*0.5-frontSideW*0.5, mainWallH*0.5, W*0.5-wingThickZ*0.5, frontSideW, mainWallH, wingThickZ, 0)
	}

	// Monumental projecting pishtaq arched portal on front (+Z).
	portalD := wingThickZ + 0.95
	portalCZ := W*0.5 - wingThickZ*0.5 + 0.45
	minnAddArchway(mats.wall, 0, 0, portalCZ, portalW*0.64, mainWallH*0.78, portalD, portalW*0.24, H-mainWallH*0.78, cfg.segments, 0)
	// Carved cedar double gates inside portal.
	minnAddBox(mats.wood, -portalW*0.28, mainWallH*0.34, portalCZ-0.12, 0.16, mainWallH*0.66, portalW*0.28, 0.35)
	minnAddBox(mats.wood, portalW*0.28, mainWallH*0.34, portalCZ-0.12, 0.16, mainWallH*0.66, portalW*0.28, -0.35)

	// Four battered corner round bastions/towers.
	bastionR := math.Min(wingThickX, wingThickZ) * 0.46
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			minnAddCylinder(mats.wall,
				minnVec3{sx * (L * 0.5), 0, sz * (W * 0.5)},
				minnVec3{sx * (L * 0.5), wallH + 0.25, sz * (W * 0.5)},
				bastionR*1.12, bastionR*0.92, cfg.segments, true, true)
			minnAddCylinder(mats.roof,
				minnVec3{sx * (L * 0.5), wallH + 0.25, sz * (W * 0.5)},
				minnVec3{sx * (L * 0.5), wallH + 0.65, sz * (W * 0.5)},
				bastionR*0.86, bastionR*0.18, cfg.segments, false, true)
		}
	}

	// Inner arcaded guest alcoves facing the courtyard on all stories.
	for s := 0; s < stories; s++ {
		y0 := 0.20 + float64(s)*storyH
		// Back courtyard facade (facing +Z).
		bayW := innerL / float64(cfg.rooms)
		for i := 0; i < cfg.rooms; i++ {
			bx := -innerL*0.5 + bayW*(float64(i)+0.5)
			minnAddArchway(mats.wall, bx, y0, -innerW*0.5+0.26, bayW*0.68, storyH*0.76, 0.52, bayW*0.16, storyH*0.24, cfg.segments, 0)
			lit := rng.Float64() < 0.72 || i == 0
			minnAddWindow(mats.wood, mats.glass, mats.glow, bx, y0+storyH*0.42, -innerW*0.5+0.05, bayW*0.42, storyH*0.50, 0, lit)
		}
		// Side courtyard facades (facing +X and -X).
		sideBays := int(math.Max(2, math.Round(float64(cfg.rooms)*innerW/innerL)))
		sBayW := innerW / float64(sideBays)
		for i := 0; i < sideBays; i++ {
			bz := -innerW*0.5 + sBayW*(float64(i)+0.5)
			minnAddArchway(mats.wall, -innerL*0.5+0.26, y0, bz, sBayW*0.68, storyH*0.76, 0.52, sBayW*0.16, storyH*0.24, cfg.segments, math.Pi*0.5)
			minnAddArchway(mats.wall, innerL*0.5-0.26, y0, bz, sBayW*0.68, storyH*0.76, 0.52, sBayW*0.16, storyH*0.24, cfg.segments, -math.Pi*0.5)
			minnAddWindow(mats.wood, mats.glass, mats.glow, -innerL*0.5+0.05, y0+storyH*0.42, bz, sBayW*0.40, storyH*0.48, math.Pi*0.5, rng.Float64() < 0.65)
			minnAddWindow(mats.wood, mats.glass, mats.glow, innerL*0.5-0.05, y0+storyH*0.42, bz, sBayW*0.40, storyH*0.48, -math.Pi*0.5, rng.Float64() < 0.65)
		}

		// Upper gallery wooden railings along courtyard perimeter.
		if s > 0 {
			minnAddBox(mats.wood, 0, y0+0.82, -innerW*0.5+0.56, innerL, 0.12, 0.12, 0)
			minnAddBox(mats.wood, -innerL*0.5+0.56, y0+0.82, 0, 0.12, 0.12, innerW, 0)
			minnAddBox(mats.wood, innerL*0.5-0.56, y0+0.82, 0, 0.12, 0.12, innerW, 0)
		}
	}

	// Flat terrace roofs on the 4 wings.
	minnAddBox(mats.roof, 0, mainWallH+0.08, -W*0.5+wingThickZ*0.5, L-0.3, 0.16, wingThickZ-0.3, 0)
	minnAddBox(mats.roof, -L*0.5+wingThickX*0.5, mainWallH+0.08, 0, wingThickX-0.3, 0.16, innerW, 0)
	minnAddBox(mats.roof, L*0.5-wingThickX*0.5, mainWallH+0.08, 0, wingThickX-0.3, 0.16, innerW, 0)
	if frontSideW > 0.3 {
		minnAddBox(mats.roof, -L*0.5+frontSideW*0.5, mainWallH+0.08, W*0.5-wingThickZ*0.5, frontSideW-0.2, 0.16, wingThickZ-0.3, 0)
		minnAddBox(mats.roof, L*0.5-frontSideW*0.5, mainWallH+0.08, W*0.5-wingThickZ*0.5, frontSideW-0.2, 0.16, wingThickZ-0.3, 0)
	}

	// Stepped crenellated merlon battlements along the outer roof perimeter.
	merlonStep := 1.15
	nxMerlons := int(math.Max(4, math.Floor(L/merlonStep)))
	for i := 0; i < nxMerlons; i++ {
		mx := -L*0.5 + (float64(i)+0.5)*L/float64(nxMerlons)
		minnAddBox(mats.wall, mx, mainWallH+parapetH*0.5, -W*0.5+0.24, 0.62, parapetH, 0.36, 0)
		if math.Abs(mx) > portalW*0.55 {
			minnAddBox(mats.wall, mx, mainWallH+parapetH*0.5, W*0.5-0.24, 0.62, parapetH, 0.36, 0)
		}
	}
	nzMerlons := int(math.Max(4, math.Floor(W/merlonStep)))
	for i := 0; i < nzMerlons; i++ {
		mz := -W*0.5 + (float64(i)+0.5)*W/float64(nzMerlons)
		minnAddBox(mats.wall, -L*0.5+0.24, mainWallH+parapetH*0.5, mz, 0.36, parapetH, 0.62, 0)
		minnAddBox(mats.wall, L*0.5-0.24, mainWallH+parapetH*0.5, mz, 0.36, parapetH, 0.62, 0)
	}

	// Desert windcatcher (badgir) / kitchen chimney tower on rear wing.
	if cfg.chimney {
		wcX := L * 0.22
		wcZ := -W*0.5 + wingThickZ*0.5
		wcH := H - mainWallH
		minnAddBox(mats.wall, wcX, mainWallH+wcH*0.48, wcZ, 1.45, wcH*0.96, 1.25, 0)
		minnAddBox(mats.wood, wcX, mainWallH+wcH*0.72, wcZ+0.64, 1.05, wcH*0.32, 0.08, 0)
		minnAddBox(mats.roof, wcX, mainWallH+wcH+0.08, wcZ, 1.65, 0.16, 1.45, 0)
	}

	// Portal brazier lanterns and carved sandstone signboard.
	if cfg.sign {
		for _, side := range []float64{-1, 1} {
			bx := side * (portalW*0.46 + 0.38)
			bz := portalCZ + portalD*0.5 + 0.35
			minnAddCylinder(mats.wall, minnVec3{bx, 0, bz}, minnVec3{bx, 1.65, bz}, 0.32, 0.24, 8, true, true)
			minnAddLantern(mats.wood, mats.glow, bx, 1.98, bz, 0.24, 0.52, cfg.segments)
		}
		// Inscribed portal header plaque.
		minnAddBox(mats.wood, 0, mainWallH*0.86, portalCZ+portalD*0.5+0.06, portalW*0.54, 0.48, 0.10, 0)
	}
}

// ---------------------------------------------------------------------------
// Preset 5: Motel (Retro 1960s L-Shaped Roadside Motor-Lodge)
// ---------------------------------------------------------------------------

func minnBuildMotel(cfg minnNormalizedOpts, rng *minnRNG, mats *minnMats) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	stories := cfg.stories

	// Ensure motel height allocates room for flat mid-century fascia roof + taller neon pylon sign.
	fasciaH := 0.58
	buildingH := H * 0.84
	if !cfg.sign {
		buildingH = H
	}
	storyH := (buildingH - fasciaH) / float64(stories)

	// L-shaped motor-lodge plan: main rear wing along X + right return wing toward +Z.
	mainD := W * 0.42
	mainCZ := -W*0.5 + mainD*0.5
	wingW := L * 0.32
	wingD := W * 0.44
	wingCX := L*0.5 - wingW*0.5
	wingCZ := mainCZ + mainD*0.5 + wingD*0.5 - 0.10
	walkwayD := 1.45

	// Concrete sidewalk curb / foundation slab.
	minnAddBox(mats.wall, 0, 0.12, mainCZ+walkwayD*0.35, L+0.4, 0.24, mainD+walkwayD+0.4, 0)
	minnAddBox(mats.wall, wingCX-walkwayD*0.35, 0.12, wingCZ, wingW+walkwayD+0.4, 0.24, wingD+0.4, 0)

	// Main wing & side wing stucco boxes.
	mainBodyH := buildingH - fasciaH
	minnAddBox(mats.wall, 0, 0.24+mainBodyH*0.5, mainCZ, L, mainBodyH, mainD, 0)
	minnAddBox(mats.wall, wingCX, 0.24+mainBodyH*0.5, wingCZ, wingW, mainBodyH, wingD, 0)

	// Cantilevered mid-century flat roof with bold colored fascia covering both wings and walkways.
	roofY := 0.24 + mainBodyH + fasciaH*0.5
	minnAddBox(mats.roof, 0, roofY, mainCZ+walkwayD*0.48, L+0.7, fasciaH, mainD+walkwayD+0.8, 0)
	minnAddBox(mats.roof, wingCX-walkwayD*0.48, roofY, wingCZ, wingW+walkwayD+0.8, fasciaH, wingD+0.7, 0)

	// Repeating guest room units on every story + exterior walkway on upper stories.
	for s := 0; s < stories; s++ {
		y0 := 0.24 + float64(s)*storyH

		// Exterior walkway deck, steel columns, and railings on upper floors.
		if s > 0 {
			// Main wing walkway (+Z)
			minnAddBox(mats.wall, 0, y0, mainCZ+mainD*0.5+walkwayD*0.5, L, 0.16, walkwayD, 0)
			// Side wing walkway (-X)
			minnAddBox(mats.wall, wingCX-wingW*0.5-walkwayD*0.5, y0, wingCZ, walkwayD, 0.16, wingD, 0)
			// Railings along front of main walkway and inner edge of side walkway.
			minnAddBox(mats.wood, -wingW*0.5, y0+0.92, mainCZ+mainD*0.5+walkwayD-0.06, L-wingW-walkwayD, 0.08, 0.08, 0)
			minnAddBox(mats.wood, -wingW*0.5, y0+0.48, mainCZ+mainD*0.5+walkwayD-0.06, L-wingW-walkwayD, 0.28, 0.04, 0)
			minnAddBox(mats.wood, wingCX-wingW*0.5-walkwayD+0.06, y0+0.92, wingCZ, 0.08, 0.08, wingD, 0)
			minnAddBox(mats.wood, wingCX-wingW*0.5-walkwayD+0.06, y0+0.48, wingCZ, 0.04, 0.28, wingD, 0)
		}

		// Slender pipe columns supporting the walkway & roof overhang.
		for i := 0; i <= cfg.rooms; i++ {
			px := -L*0.48 + (L*0.96)*float64(i)/float64(cfg.rooms)
			if px < wingCX-wingW*0.5-walkwayD+0.2 {
				minnAddCylinder(mats.wood,
					minnVec3{px, y0, mainCZ + mainD*0.5 + walkwayD - 0.10},
					minnVec3{px, y0 + storyH, mainCZ + mainD*0.5 + walkwayD - 0.10},
					0.065, 0.065, 8, true, true)
			}
		}

		// Guest room doors, picture windows, and glowing porch sconces along main wing.
		usableL := L - wingW - 0.4
		bayW := usableL / float64(cfg.rooms)
		for i := 0; i < cfg.rooms; i++ {
			bx := -L*0.5 + 0.2 + bayW*(float64(i)+0.5)
			fz := mainCZ + mainD*0.5 + 0.04
			// Room door
			minnAddBox(mats.wood, bx-bayW*0.24, y0+storyH*0.39, fz, 0.88, storyH*0.76, 0.10, 0)
			// Glowing room sconce above/beside door
			minnAddBox(mats.glow, bx-bayW*0.02, y0+storyH*0.64, fz+0.05, 0.14, 0.24, 0.10, 0)
			// Large mid-century picture window
			lit := rng.Float64() < 0.70 || (s == 0 && i == 0)
			minnAddWindow(mats.wood, mats.glass, mats.glow, bx+bayW*0.20, y0+storyH*0.52, fz, bayW*0.40, storyH*0.48, 0, lit)
		}

		// Side wing room units facing courtyard (-X).
		sideUnits := 2
		sBay := wingD / float64(sideUnits)
		for i := 0; i < sideUnits; i++ {
			bz := wingCZ - wingD*0.5 + sBay*(float64(i)+0.5)
			fx := wingCX - wingW*0.5 - 0.04
			minnAddBox(mats.wood, fx, y0+storyH*0.39, bz-sBay*0.22, 0.10, storyH*0.76, 0.86, 0)
			minnAddWindow(mats.wood, mats.glass, mats.glow, fx, y0+storyH*0.52, bz+sBay*0.18, sBay*0.38, storyH*0.46, -math.Pi*0.5, rng.Float64() < 0.75)
		}
	}

	// Exterior open-riser staircase on the left end (-X) connecting stories.
	if stories > 1 {
		for s := 0; s < stories-1; s++ {
			y0 := 0.24 + float64(s)*storyH
			y1 := 0.24 + float64(s+1)*storyH
			stairX := -L*0.5 - 0.72
			stairZ0 := mainCZ + mainD*0.5 + walkwayD + 1.85
			stairZ1 := mainCZ + mainD*0.5 + walkwayD*0.55
			minnAddStairs(mats.wood, stairX, y0, stairZ0, stairX, y1, stairZ1, 1.15, 10)
			// Landing platform connecting stairs to walkway.
			minnAddBox(mats.wall, stairX+0.36, y1, stairZ1, 1.35, 0.16, 1.15, 0)
		}
	}

	// Angled mid-century check-in office canopy at the front of the side wing (+Z).
	canopyZ := wingCZ + wingD*0.5 + 1.15
	minnAddShedRoof(mats.roof, wingCX, storyH*0.92, canopyZ, wingW*0.86, 2.2, 0.36, 0.16, math.Pi)
	// Angled V-struts supporting the office canopy.
	minnAddCylinder(mats.wood, minnVec3{wingCX - wingW*0.28, 0.24, canopyZ + 0.7}, minnVec3{wingCX - wingW*0.36, storyH * 0.96, canopyZ + 0.85}, 0.07, 0.07, 8, true, true)
	minnAddCylinder(mats.wood, minnVec3{wingCX + wingW*0.28, 0.24, canopyZ + 0.7}, minnVec3{wingCX + wingW*0.36, storyH * 0.96, canopyZ + 0.85}, 0.07, 0.07, 8, true, true)
	// Check-in office glass storefront.
	minnAddWindow(mats.wood, mats.glass, mats.glow, wingCX, 0.24+storyH*0.50, wingCZ+wingD*0.5+0.04, wingW*0.66, storyH*0.68, 0, true)

	// Rooftop HVAC / mechanical vent stack.
	if cfg.chimney {
		hvacY := 0.24 + mainBodyH + fasciaH
		minnAddBox(mats.wood, -L*0.18, hvacY+0.42, mainCZ, 1.65, 0.84, 1.25, 0)
		minnAddCylinder(mats.roof, minnVec3{-L*0.18 + 1.15, hvacY, mainCZ}, minnVec3{-L*0.18 + 1.15, hvacY + 1.05, mainCZ}, 0.18, 0.18, 10, false, true)
	}

	// Iconic glowing retro 1960s neon "VACANCY" pylon sign in front of the parking courtyard.
	if cfg.sign {
		px := -L * 0.22
		pz := W*0.5 + 0.85
		// Concrete planter base
		minnAddBox(mats.wall, px, 0.32, pz, 2.2, 0.64, 1.1, 0)
		// Twin angled mid-century pylon poles reaching full height H.
		minnAddCylinder(mats.wood, minnVec3{px - 0.55, 0.58, pz}, minnVec3{px - 0.35, H, pz}, 0.12, 0.10, 10, true, true)
		minnAddCylinder(mats.wood, minnVec3{px + 0.55, 0.58, pz}, minnVec3{px + 0.35, H, pz}, 0.12, 0.10, 10, true, true)
		// Main retro marquee sign cabinet
		signY := H * 0.74
		signW := 3.10
		signH := 1.45
		minnAddBox(mats.roof, px, signY, pz, signW, signH, 0.34, 0)
		minnAddBox(mats.wall, px, signY, pz, signW-0.22, signH-0.22, 0.38, 0)
		// Glowing neon border tubes (front & back).
		for _, face := range []float64{-1, 1} {
			fz := pz + face*0.21
			minnAddBox(mats.glow, px, signY+signH*0.42, fz, signW-0.16, 0.08, 0.06, 0)
			minnAddBox(mats.glow, px, signY-signH*0.42, fz, signW-0.16, 0.08, 0.06, 0)
			// 7 glowing neon letter-glyph bars evoking "VACANCY"
			for k := 0; k < 7; k++ {
				lx := px - signW*0.36 + (signW*0.72)*float64(k)/6.0
				minnAddBox(mats.glow, lx, signY, fz, 0.22, 0.44, 0.07, 0)
			}
		}
		// Lower "VACANCY" neon sub-box hanging beneath main marquee.
		subY := signY - signH*0.78
		minnAddBox(mats.wood, px, subY, pz, 2.25, 0.54, 0.28, 0)
		minnAddBox(mats.glow, px, subY, pz+0.16, 1.98, 0.30, 0.06, 0)
		minnAddBox(mats.glow, px, subY, pz-0.16, 1.98, 0.30, 0.06, 0)
		// Starburst neon finial atop pylon.
		minnAddCylinder(mats.glow, minnVec3{px, H - 0.18, pz}, minnVec3{px, H, pz}, 0.18, 0.04, 8, true, true)
	}
}

// ---------------------------------------------------------------------------
// Math, PRNG, color, bounds, and atomic I/O utilities
// ---------------------------------------------------------------------------

func minnCombinedBounds(submeshes []*minnSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	anyVert := false
	for _, sm := range submeshes {
		for _, v := range sm.positions {
			anyVert = true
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
	if !anyVert {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func minnTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return minnNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func minnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type minnRNG struct {
	state uint64
}

func minnNewRNG(seed int64) *minnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &minnRNG{state: s}
}

func (r *minnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *minnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func minnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func minnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{minnCleanZero(v[0]), minnCleanZero(v[1]), minnCleanZero(v[2])}
}

func minnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func minnParseHexRGBLinear(raw string) ([3]float64, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	canon := fmt.Sprintf("#%02x%02x%02x", r, g, b)
	return [3]float64{
		minnSRGBToLinear(float64(r) / 255.0),
		minnSRGBToLinear(float64(g) / 255.0),
		minnSRGBToLinear(float64(b) / 255.0),
	}, canon, nil
}

func minnSRGBToLinear(c float64) float64 {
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

func minnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshinn-*.tmp")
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
