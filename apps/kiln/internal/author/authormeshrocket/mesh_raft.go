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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mrftDefaultPreset     = "castaway"
	mrftDefaultLength     = 3.6
	mrftDefaultWidth      = 2.2
	mrftDefaultLogCount   = 7
	mrftDefaultTubeRadius = 0.22
	mrftDefaultSail       = true
	mrftDefaultCargo      = true
	mrftDefaultSegments   = 16
	mrftDefaultSeed       = int64(1)

	mrftMinLogCount = 3
	mrftMaxLogCount = 16
	mrftMinSegments = 8
	mrftMaxSegments = 64
)

// MeshRaftOptions configures BuildMeshRaft and WriteMeshRaftGLB.
type MeshRaftOptions struct {
	Preset      string
	Length      float64
	Width       float64
	LogCount    int
	TubeRadius  float64
	Sail        bool
	Cargo       bool
	Segments    int
	Seed        int64
	HullColor   string
	RopeColor   string
	SailColor   string
	AccentColor string
	LightColor  string
}

// DefaultMeshRaftOptions returns the default procedural raft generator options.
func DefaultMeshRaftOptions() MeshRaftOptions {
	return MeshRaftOptions{
		Preset:     mrftDefaultPreset,
		Length:     mrftDefaultLength,
		Width:      mrftDefaultWidth,
		LogCount:   mrftDefaultLogCount,
		TubeRadius: mrftDefaultTubeRadius,
		Sail:       mrftDefaultSail,
		Cargo:      mrftDefaultCargo,
		Segments:   mrftDefaultSegments,
		Seed:       mrftDefaultSeed,
	}
}

// MeshRaftReport summarizes a BuildMeshRaft or WriteMeshRaftGLB run.
type MeshRaftReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	LogCount   int        `json:"logCount"`
	TubeRadius float64    `json:"tubeRadius"`
	Sail       bool       `json:"sail"`
	Cargo      bool       `json:"cargo"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mrftPalette struct {
	hullHex     string
	ropeHex     string
	sailHex     string
	accentHex   string
	lightHex    string
	hullRough   float32
	hullMetal   float32
	ropeRough   float32
	ropeMetal   float32
	sailRough   float32
	sailMetal   float32
	accentRough float32
	accentMetal float32
	lightGain   float32
}

type mrftNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	logCount    int
	tubeRadius  float64
	sail        bool
	cargo       bool
	segments    int
	seed        int64
	hullColor   [3]float64
	ropeColor   [3]float64
	sailColor   [3]float64
	accentColor [3]float64
	lightColor  [3]float64
	palette     mrftPalette
}

func mrftPresetPalette(preset string) (mrftPalette, bool) {
	switch preset {
	case "castaway":
		return mrftPalette{
			hullHex:     "#7c6349",
			ropeHex:     "#b59a6e",
			sailHex:     "#e2d5bc",
			accentHex:   "#5d432c",
			lightHex:    "#ffaa44",
			hullRough:   0.86,
			hullMetal:   0.00,
			ropeRough:   0.90,
			ropeMetal:   0.00,
			sailRough:   0.84,
			sailMetal:   0.00,
			accentRough: 0.78,
			accentMetal: 0.08,
			lightGain:   2.2,
		}, true
	case "whitewater":
		return mrftPalette{
			hullHex:     "#e8b820",
			ropeHex:     "#2a3038",
			sailHex:     "#1e5cb3",
			accentHex:   "#d64528",
			lightHex:    "#38e8ff",
			hullRough:   0.42,
			hullMetal:   0.05,
			ropeRough:   0.78,
			ropeMetal:   0.10,
			sailRough:   0.48,
			sailMetal:   0.05,
			accentRough: 0.44,
			accentMetal: 0.15,
			lightGain:   2.0,
		}, true
	case "zodiac":
		return mrftPalette{
			hullHex:     "#23262b",
			ropeHex:     "#3c4138",
			sailHex:     "#383d44",
			accentHex:   "#1a1d21",
			lightHex:    "#ff3b28",
			hullRough:   0.58,
			hullMetal:   0.08,
			ropeRough:   0.82,
			ropeMetal:   0.12,
			sailRough:   0.50,
			sailMetal:   0.45,
			accentRough: 0.36,
			accentMetal: 0.62,
			lightGain:   2.4,
		}, true
	case "liferaft":
		return mrftPalette{
			hullHex:     "#f25518",
			ropeHex:     "#e6e8ea",
			sailHex:     "#e84812",
			accentHex:   "#282c32",
			lightHex:    "#fff2a8",
			hullRough:   0.45,
			hullMetal:   0.04,
			ropeRough:   0.75,
			ropeMetal:   0.10,
			sailRough:   0.52,
			sailMetal:   0.02,
			accentRough: 0.55,
			accentMetal: 0.25,
			lightGain:   3.5,
		}, true
	case "bamboo":
		return mrftPalette{
			hullHex:     "#c6a452",
			ropeHex:     "#6e4f30",
			sailHex:     "#d4b87a",
			accentHex:   "#5e3c22",
			lightHex:    "#ffb84d",
			hullRough:   0.62,
			hullMetal:   0.02,
			ropeRough:   0.90,
			ropeMetal:   0.00,
			sailRough:   0.86,
			sailMetal:   0.00,
			accentRough: 0.74,
			accentMetal: 0.04,
			lightGain:   2.2,
		}, true
	default:
		return mrftPalette{}, false
	}
}

func mrftNormalizeOptions(opts MeshRaftOptions) (mrftNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mrftDefaultPreset
	}
	pal, ok := mrftPresetPalette(preset)
	if !ok {
		return mrftNormalizedOpts{}, fmt.Errorf("gen mesh raft: unsupported preset %q (want castaway, whitewater, zodiac, liferaft, or bamboo)", opts.Preset)
	}
	if !mrftIsFinite(opts.Length) || opts.Length <= 0 {
		return mrftNormalizedOpts{}, fmt.Errorf("gen mesh raft: length must be finite and > 0, got %v", opts.Length)
	}
	if !mrftIsFinite(opts.Width) || opts.Width <= 0 {
		return mrftNormalizedOpts{}, fmt.Errorf("gen mesh raft: width must be finite and > 0, got %v", opts.Width)
	}
	if opts.LogCount < mrftMinLogCount || opts.LogCount > mrftMaxLogCount {
		return mrftNormalizedOpts{}, fmt.Errorf("gen mesh raft: log-count must be in [%d, %d], got %d", mrftMinLogCount, mrftMaxLogCount, opts.LogCount)
	}
	if !mrftIsFinite(opts.TubeRadius) || opts.TubeRadius <= 0 {
		return mrftNormalizedOpts{}, fmt.Errorf("gen mesh raft: tube-radius must be finite and > 0, got %v", opts.TubeRadius)
	}
	if opts.Segments < mrftMinSegments || opts.Segments > mrftMaxSegments {
		return mrftNormalizedOpts{}, fmt.Errorf("gen mesh raft: segments must be in [%d, %d], got %d", mrftMinSegments, mrftMaxSegments, opts.Segments)
	}

	parseColor := func(flagName, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mrftParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", flagName, err)
		}
		return c, nil
	}

	hullColor, err := parseColor("hull-color", opts.HullColor, pal.hullHex)
	if err != nil {
		return mrftNormalizedOpts{}, err
	}
	ropeColor, err := parseColor("rope-color", opts.RopeColor, pal.ropeHex)
	if err != nil {
		return mrftNormalizedOpts{}, err
	}
	sailColor, err := parseColor("sail-color", opts.SailColor, pal.sailHex)
	if err != nil {
		return mrftNormalizedOpts{}, err
	}
	accentColor, err := parseColor("accent-color", opts.AccentColor, pal.accentHex)
	if err != nil {
		return mrftNormalizedOpts{}, err
	}
	lightColor, err := parseColor("light-color", opts.LightColor, pal.lightHex)
	if err != nil {
		return mrftNormalizedOpts{}, err
	}

	return mrftNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		logCount:    opts.LogCount,
		tubeRadius:  opts.TubeRadius,
		sail:        opts.Sail,
		cargo:       opts.Cargo,
		segments:    opts.Segments,
		seed:        opts.Seed,
		hullColor:   hullColor,
		ropeColor:   ropeColor,
		sailColor:   sailColor,
		accentColor: accentColor,
		lightColor:  lightColor,
		palette:     pal,
	}, nil
}

// BuildMeshRaft constructs a deterministic procedural raft/watercraft prop model.
func BuildMeshRaft(opts MeshRaftOptions) (*scenemodel.Built, MeshRaftReport, error) {
	cfg, err := mrftNormalizeOptions(opts)
	if err != nil {
		return nil, MeshRaftReport{}, err
	}

	hull := &mrftSubmesh{}
	rope := &mrftSubmesh{}
	sail := &mrftSubmesh{}
	accent := &mrftSubmesh{}
	light := &mrftSubmesh{}
	rng := mrftNewRNG(cfg.seed)

	switch cfg.preset {
	case "castaway":
		mrftBuildCastaway(cfg, rng, hull, rope, sail, accent, light)
	case "whitewater":
		mrftBuildWhitewater(cfg, rng, hull, rope, sail, accent, light)
	case "zodiac":
		mrftBuildZodiac(cfg, rng, hull, rope, sail, accent, light)
	case "liferaft":
		mrftBuildLiferaft(cfg, rng, hull, rope, sail, accent, light)
	case "bamboo":
		mrftBuildBamboo(cfg, rng, hull, rope, sail, accent, light)
	}

	// Ground all geometry so the lowest vertex sits at Y = 0.
	builders := []*mrftSubmesh{hull, rope, sail, accent, light}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if mrftIsFinite(minY) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, b := range builders {
			for i := range b.positions {
				b.positions[i].Y += shift
			}
		}
	}

	pal := cfg.palette
	mats := []scenemodel.Material{
		{
			Name: "raft_hull",
			BaseColor: math3d.Vec4{
				X: float32(cfg.hullColor[0]),
				Y: float32(cfg.hullColor[1]),
				Z: float32(cfg.hullColor[2]),
				W: 1.0,
			},
			Roughness: pal.hullRough,
			Metallic:  pal.hullMetal,
		},
		{
			Name:        "raft_rope",
			DoubleSided: true,
			BaseColor: math3d.Vec4{
				X: float32(cfg.ropeColor[0]),
				Y: float32(cfg.ropeColor[1]),
				Z: float32(cfg.ropeColor[2]),
				W: 1.0,
			},
			Roughness: pal.ropeRough,
			Metallic:  pal.ropeMetal,
		},
		{
			Name:        "raft_sail",
			DoubleSided: true,
			BaseColor: math3d.Vec4{
				X: float32(cfg.sailColor[0]),
				Y: float32(cfg.sailColor[1]),
				Z: float32(cfg.sailColor[2]),
				W: 1.0,
			},
			Roughness: pal.sailRough,
			Metallic:  pal.sailMetal,
		},
		{
			Name: "raft_accent",
			BaseColor: math3d.Vec4{
				X: float32(cfg.accentColor[0]),
				Y: float32(cfg.accentColor[1]),
				Z: float32(cfg.accentColor[2]),
				W: 1.0,
			},
			Roughness: pal.accentRough,
			Metallic:  pal.accentMetal,
		},
		{
			Name: "raft_light",
			BaseColor: math3d.Vec4{
				X: float32(cfg.lightColor[0]),
				Y: float32(cfg.lightColor[1]),
				Z: float32(cfg.lightColor[2]),
				W: 1.0,
			},
			Roughness: 0.16,
			Metallic:  0.0,
			Emissive: math3d.Vec3{
				X: float32(cfg.lightColor[0]) * pal.lightGain,
				Y: float32(cfg.lightColor[1]) * pal.lightGain,
				Z: float32(cfg.lightColor[2]) * pal.lightGain,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(builders))
	for i, b := range builders {
		if len(b.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: b.positions,
				Normals:   b.normals,
				UVs:       b.uvs,
				Indices:   authorwinding.FaceOutward(b.positions, b.normals, b.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[i],
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("raft")
	if err := root.AddChild(node); err != nil {
		return nil, MeshRaftReport{}, fmt.Errorf("gen mesh raft: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"raft": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "raft",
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

	rep := MeshRaftReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Width:      cfg.width,
		LogCount:   cfg.logCount,
		TubeRadius: cfg.tubeRadius,
		Sail:       cfg.sail,
		Cargo:      cfg.cargo,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mrftCleanVec3(bMin),
		BoundsMax:  mrftCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshRaftGLB generates a procedural raft GLB and writes it atomically to outPath.
func WriteMeshRaftGLB(outPath string, opts MeshRaftOptions) (MeshRaftReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshRaftReport{}, errors.New("gen mesh raft: output path is required")
	}

	built, rep, err := BuildMeshRaft(opts)
	if err != nil {
		return MeshRaftReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRaftReport{}, fmt.Errorf("gen mesh raft: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRaftReport{}, fmt.Errorf("gen mesh raft: mkdir: %w", err)
	}
	if err := mrftWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRaftReport{}, fmt.Errorf("gen mesh raft: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mrftSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mrftSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrftSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mrftNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrftSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mrftSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mrftVec3 struct {
	x, y, z float64
}

func mrftAdd(a, b mrftVec3) mrftVec3 { return mrftVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mrftSub(a, b mrftVec3) mrftVec3 { return mrftVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mrftScale(a mrftVec3, s float64) mrftVec3 { return mrftVec3{a.x * s, a.y * s, a.z * s} }

func mrftDot(a, b mrftVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mrftLen(a mrftVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mrftCross(a, b mrftVec3) mrftVec3 {
	return mrftVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mrftUnit(a mrftVec3) mrftVec3 {
	nx, ny, nz := mrftNormalize3(a.x, a.y, a.z)
	return mrftVec3{nx, ny, nz}
}

func mrftLerp(a, b mrftVec3, t float64) mrftVec3 {
	return mrftVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mrftOrthoBasis(axis mrftVec3) (mrftVec3, mrftVec3, mrftVec3) {
	w := mrftUnit(axis)
	ref := mrftVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mrftVec3{1, 0, 0}
	}
	u := mrftUnit(mrftCross(ref, w))
	v := mrftUnit(mrftCross(w, u))
	return u, v, w
}

// mrftAddBoxOriented adds a 3D box centered at center with axes (right, up, fwd) and full dimensions (sx, sy, sz).
func mrftAddBoxOriented(m *mrftSubmesh, center, right, up, fwd mrftVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	r := mrftUnit(right)
	u := mrftUnit(up)
	f := mrftUnit(fwd)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	corner := func(dx, dy, dz float64) mrftVec3 {
		return mrftAdd(center, mrftAdd(mrftScale(r, dx), mrftAdd(mrftScale(u, dy), mrftScale(f, dz))))
	}

	addFace := func(p0, p1, p2, p3, n mrftVec3) {
		va := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
		vb := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
		vc := m.AddVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
		vd := m.AddVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
		m.AddQuad(va, vb, vc, vd)
	}

	// +Z (fwd)
	addFace(corner(-hx, -hy, hz), corner(hx, -hy, hz), corner(hx, hy, hz), corner(-hx, hy, hz), f)
	// -Z (-fwd)
	addFace(corner(hx, -hy, -hz), corner(-hx, -hy, -hz), corner(-hx, hy, -hz), corner(hx, hy, -hz), mrftScale(f, -1))
	// +X (right)
	addFace(corner(hx, -hy, hz), corner(hx, -hy, -hz), corner(hx, hy, -hz), corner(hx, hy, hz), r)
	// -X (-right)
	addFace(corner(-hx, -hy, -hz), corner(-hx, -hy, hz), corner(-hx, hy, hz), corner(-hx, hy, -hz), mrftScale(r, -1))
	// +Y (up)
	addFace(corner(-hx, hy, hz), corner(hx, hy, hz), corner(hx, hy, -hz), corner(-hx, hy, -hz), u)
	// -Y (-up)
	addFace(corner(-hx, -hy, -hz), corner(hx, -hy, -hz), corner(hx, -hy, hz), corner(-hx, -hy, hz), mrftScale(u, -1))
}

func mrftAddBoxYaw(m *mrftSubmesh, center mrftVec3, sx, sy, sz, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	right := mrftVec3{c, 0, -s}
	up := mrftVec3{0, 1, 0}
	fwd := mrftVec3{s, 0, c}
	mrftAddBoxOriented(m, center, right, up, fwd, sx, sy, sz)
}

// mrftAddCylinder builds an oriented cylinder/frustum from p0 to p1 with outward normals and UVs.
func mrftAddCylinder(m *mrftSubmesh, p0, p1 mrftVec3, r0, r1 float64, sides int, rotOffset float64, capStart, capEnd bool) {
	axis := mrftSub(p1, p0)
	length := mrftLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mrftOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mrftVec3, rad, angle float64) mrftVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mrftAdd(base, mrftAdd(mrftScale(uAxis, rad*c), mrftScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mrftVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mrftAdd(mrftScale(uAxis, c), mrftScale(vAxis, s))
		return mrftUnit(mrftAdd(mrftScale(radDir, nr), mrftScale(wAxis, nw)))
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
		n0 := ringNorm(t0)
		n1 := ringNorm(t1)

		va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddQuad(va, vb, vc, vd)
	}

	if capStart && r0 > 1e-6 {
		nStart := mrftScale(wAxis, -1)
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

// mrftAddTubePath sweeps a circular cross-section along pts with parallel-transport frames.
func mrftAddTubePath(m *mrftSubmesh, pts []mrftVec3, radii []float64, sides int, closed bool) {
	n := len(pts)
	if n < 2 || len(radii) != n || sides < 4 {
		return
	}

	tangents := make([]mrftVec3, n)
	for i := 0; i < n; i++ {
		var t mrftVec3
		switch {
		case closed:
			prev := pts[(i-1+n)%n]
			next := pts[(i+1)%n]
			t = mrftSub(next, prev)
		case i == 0:
			t = mrftSub(pts[1], pts[0])
		case i == n-1:
			t = mrftSub(pts[n-1], pts[n-2])
		default:
			t = mrftSub(pts[i+1], pts[i-1])
		}
		tangents[i] = mrftUnit(t)
	}

	uFrames := make([]mrftVec3, n)
	vFrames := make([]mrftVec3, n)
	u0, v0, _ := mrftOrthoBasis(tangents[0])
	uFrames[0] = u0
	vFrames[0] = v0

	for i := 1; i < n; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		// Parallel transport uFrames[i-1] onto plane perpendicular to tCur.
		uPrev := uFrames[i-1]
		dot := mrftDot(uPrev, tCur)
		uProj := mrftSub(uPrev, mrftScale(tCur, dot))
		if mrftLen(uProj) < 1e-6 {
			uProj, _, _ = mrftOrthoBasis(tCur)
		} else {
			uProj = mrftUnit(uProj)
		}
		_ = tPrev
		vProj := mrftUnit(mrftCross(tCur, uProj))
		uFrames[i] = uProj
		vFrames[i] = vProj
	}

	// If closed, distribute any residual twist evenly around the loop so the seam matches cleanly.
	twistPerStep := 0.0
	if closed {
		uLast := uFrames[n-1]
		t0 := tangents[0]
		uProj := mrftSub(uLast, mrftScale(t0, mrftDot(uLast, t0)))
		if mrftLen(uProj) > 1e-6 {
			uProj = mrftUnit(uProj)
			cosA := mrftClamp(mrftDot(uProj, uFrames[0]), -1, 1)
			sinA := mrftDot(mrftCross(uProj, uFrames[0]), t0)
			totalTwist := math.Atan2(sinA, cosA)
			twistPerStep = totalTwist / float64(n)
		}
	}

	ringCount := n
	if closed {
		ringCount = n + 1
	}

	evalRing := func(idx int, angle float64) (mrftVec3, mrftVec3) {
		k := idx % n
		twist := twistPerStep * float64(idx)
		a := angle + twist
		c, s := math.Cos(a), math.Sin(a)
		dir := mrftUnit(mrftAdd(mrftScale(uFrames[k], c), mrftScale(vFrames[k], s)))
		p := mrftAdd(pts[k], mrftScale(dir, radii[k]))
		return p, dir
	}

	for i := 0; i < ringCount-1; i++ {
		v0Coord := float64(i) / float64(ringCount-1)
		v1Coord := float64(i+1) / float64(ringCount-1)
		for s := 0; s < sides; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(sides)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
			u0Coord := float64(s) / float64(sides)
			u1Coord := float64(s+1) / float64(sides)

			p00, n00 := evalRing(i, a0)
			p01, n01 := evalRing(i, a1)
			p11, n11 := evalRing(i+1, a1)
			p10, n10 := evalRing(i+1, a0)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0Coord, v0Coord)
			vb := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u1Coord, v0Coord)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1Coord, v1Coord)
			vd := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u0Coord, v1Coord)
			m.AddQuad(va, vb, vc, vd)
		}
	}

	if !closed {
		// Cap start
		if radii[0] > 1e-6 {
			nStart := mrftScale(tangents[0], -1)
			cIdx := m.AddVertex(pts[0].x, pts[0].y, pts[0].z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
			ring := make([]uint32, sides+1)
			for s := 0; s <= sides; s++ {
				a := 2.0 * math.Pi * float64(s) / float64(sides)
				pt, _ := evalRing(0, a)
				ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
			}
			for s := 0; s < sides; s++ {
				m.AddTri(cIdx, ring[s+1], ring[s])
			}
		}
		// Cap end
		last := n - 1
		if radii[last] > 1e-6 {
			nEnd := tangents[last]
			cIdx := m.AddVertex(pts[last].x, pts[last].y, pts[last].z, nEnd.x, nEnd.y, nEnd.z, 0.5, 0.5)
			ring := make([]uint32, sides+1)
			for s := 0; s <= sides; s++ {
				a := 2.0 * math.Pi * float64(s) / float64(sides)
				pt, _ := evalRing(last, a)
				ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nEnd.x, nEnd.y, nEnd.z, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
			}
			for s := 0; s < sides; s++ {
				m.AddTri(cIdx, ring[s], ring[s+1])
			}
		}
	}
}

// mrftAddEllipsoid adds an axis-aligned ellipsoid centered at center with semi-axes (rx, ry, rz).
func mrftAddEllipsoid(m *mrftSubmesh, center mrftVec3, rx, ry, rz float64, uSegs, vSegs int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || uSegs < 4 || vSegs < 3 {
		return
	}
	eval := func(u, v float64) (mrftVec3, mrftVec3) {
		theta := u * 2.0 * math.Pi
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		px := center.x + rx*sp*ct
		py := center.y + ry*cp
		pz := center.z + rz*sp*st
		nx := (sp * ct) / rx
		ny := cp / ry
		nz := (sp * st) / rz
		return mrftVec3{px, py, pz}, mrftUnit(mrftVec3{nx, ny, nz})
	}
	for iv := 0; iv < vSegs; iv++ {
		v0 := float64(iv) / float64(vSegs)
		v1 := float64(iv+1) / float64(vSegs)
		for iu := 0; iu < uSegs; iu++ {
			u0 := float64(iu) / float64(uSegs)
			u1 := float64(iu+1) / float64(uSegs)
			p00, n00 := eval(u0, v0)
			p10, n10 := eval(u1, v0)
			p11, n11 := eval(u1, v1)
			p01, n01 := eval(u0, v1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)
			if iv > 0 {
				m.AddTri(va, vb, vc)
			}
			if iv < vSegs-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// mrftAddLogOrBamboo builds a weathered driftwood log or segmented bamboo culm from p0 to p1.
func mrftAddLogOrBamboo(m *mrftSubmesh, p0, p1 mrftVec3, radius float64, sides, rings int, gnarlAmp float64, bamboo bool, rng *mrftRNG) {
	if rings < 3 {
		rings = 3
	}
	axis := mrftSub(p1, p0)
	uAxis, vAxis, _ := mrftOrthoBasis(axis)
	phaseU := rng.Float64() * 2.0 * math.Pi
	phaseV := rng.Float64() * 2.0 * math.Pi

	pts := make([]mrftVec3, rings+1)
	radii := make([]float64, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		base := mrftLerp(p0, p1, t)
		// Subtle organic bend/gnarl along the log.
		wobble := math.Sin(t*math.Pi) * gnarlAmp
		offU := wobble * math.Sin(t*2.0*math.Pi+phaseU)
		offV := wobble * 0.5 * math.Cos(t*2.0*math.Pi+phaseV)
		pts[i] = mrftAdd(base, mrftAdd(mrftScale(uAxis, offU), mrftScale(vAxis, offV)))

		r := radius
		// Slight end chamfer/taper.
		if i == 0 || i == rings {
			r *= 0.88
		}
		if bamboo {
			// Periodic raised bamboo internode rings.
			nodeWave := math.Abs(math.Sin(t * 5.0 * math.Pi))
			if nodeWave < 0.16 && i > 0 && i < rings {
				r *= 1.13
			}
		} else {
			r *= 1.0 + 0.05*math.Sin(t*3.0*math.Pi+phaseU)
		}
		radii[i] = r
	}
	mrftAddTubePath(m, pts, radii, sides, false)
}

// mrftAddRopeWrap adds multiple tight rope coils around a cylinder/joint centered at center along axis.
func mrftAddRopeWrap(m *mrftSubmesh, center, axis mrftVec3, wrapR, ropeR float64, turns, segs int) {
	if turns < 1 || segs < 6 {
		return
	}
	uAxis, vAxis, wAxis := mrftOrthoBasis(axis)
	totalSteps := turns * segs
	pts := make([]mrftVec3, totalSteps+1)
	radii := make([]float64, totalSteps+1)
	span := float64(turns) * ropeR * 1.9
	for i := 0; i <= totalSteps; i++ {
		t := float64(i) / float64(totalSteps)
		ang := t * float64(turns) * 2.0 * math.Pi
		along := (t - 0.5) * span
		dir := mrftAdd(mrftScale(uAxis, math.Cos(ang)), mrftScale(vAxis, math.Sin(ang)))
		pts[i] = mrftAdd(center, mrftAdd(mrftScale(dir, wrapR), mrftScale(wAxis, along)))
		radii[i] = ropeR
	}
	mrftAddTubePath(m, pts, radii, 6, false)
}

// mrftAddBillowingSheet builds a thin two-sided billowing cloth/canopy surface with outward normals on both sides.
func mrftAddBillowingSheet(m *mrftSubmesh, pBL, pBR, pTL, pTR, bulgeDir mrftVec3, bulgeAmp, thickness float64, uSegs, vSegs int) {
	if uSegs < 2 || vSegs < 2 {
		return
	}
	bDir := mrftUnit(bulgeDir)
	halfT := thickness * 0.5

	evalSurf := func(u, v float64) mrftVec3 {
		bot := mrftLerp(pBL, pBR, u)
		top := mrftLerp(pTL, pTR, u)
		p := mrftLerp(bot, top, v)
		billow := math.Sin(u*math.Pi) * math.Sin(v*math.Pi)
		return mrftAdd(p, mrftScale(bDir, bulgeAmp*billow))
	}

	grid := make([][]mrftVec3, vSegs+1)
	norms := make([][]mrftVec3, vSegs+1)
	for iv := 0; iv <= vSegs; iv++ {
		grid[iv] = make([]mrftVec3, uSegs+1)
		norms[iv] = make([]mrftVec3, uSegs+1)
		v := float64(iv) / float64(vSegs)
		for iu := 0; iu <= uSegs; iu++ {
			u := float64(iu) / float64(uSegs)
			grid[iv][iu] = evalSurf(u, v)
		}
	}

	for iv := 0; iv <= vSegs; iv++ {
		for iu := 0; iu <= uSegs; iu++ {
			iu0, iu1 := iu-1, iu+1
			if iu0 < 0 {
				iu0 = 0
			}
			if iu1 > uSegs {
				iu1 = uSegs
			}
			iv0, iv1 := iv-1, iv+1
			if iv0 < 0 {
				iv0 = 0
			}
			if iv1 > vSegs {
				iv1 = vSegs
			}
			du := mrftSub(grid[iv][iu1], grid[iv][iu0])
			dv := mrftSub(grid[iv1][iu], grid[iv0][iu])
			n := mrftUnit(mrftCross(du, dv))
			if mrftDot(n, bDir) < 0 {
				n = mrftScale(n, -1)
			}
			norms[iv][iu] = n
		}
	}

	// Front and back vertex grids.
	front := make([][]uint32, vSegs+1)
	back := make([][]uint32, vSegs+1)
	for iv := 0; iv <= vSegs; iv++ {
		front[iv] = make([]uint32, uSegs+1)
		back[iv] = make([]uint32, uSegs+1)
		v := float64(iv) / float64(vSegs)
		for iu := 0; iu <= uSegs; iu++ {
			u := float64(iu) / float64(uSegs)
			p := grid[iv][iu]
			n := norms[iv][iu]
			pf := mrftAdd(p, mrftScale(n, halfT))
			pb := mrftSub(p, mrftScale(n, halfT))
			front[iv][iu] = m.AddVertex(pf.x, pf.y, pf.z, n.x, n.y, n.z, u, v)
			back[iv][iu] = m.AddVertex(pb.x, pb.y, pb.z, -n.x, -n.y, -n.z, 1.0-u, v)
		}
	}

	for iv := 0; iv < vSegs; iv++ {
		for iu := 0; iu < uSegs; iu++ {
			// Verify winding matches front normal.
			p00 := grid[iv][iu]
			p10 := grid[iv][iu+1]
			p01 := grid[iv+1][iu]
			triN := mrftCross(mrftSub(p10, p00), mrftSub(p01, p00))
			if mrftDot(triN, norms[iv][iu]) >= 0 {
				m.AddQuad(front[iv][iu], front[iv][iu+1], front[iv+1][iu+1], front[iv+1][iu])
				m.AddQuad(back[iv][iu], back[iv+1][iu], back[iv+1][iu+1], back[iv][iu+1])
			} else {
				m.AddQuad(front[iv][iu], front[iv+1][iu], front[iv+1][iu+1], front[iv][iu+1])
				m.AddQuad(back[iv][iu], back[iv][iu+1], back[iv+1][iu+1], back[iv+1][iu])
			}
		}
	}
}

// mrftAddCrate builds a wooden supply crate with corner/edge battens.
func mrftAddCrate(mWood, mTrim *mrftSubmesh, center mrftVec3, sx, sy, sz, yaw float64) {
	mrftAddBoxYaw(mWood, center, sx*0.92, sy*0.92, sz*0.92, yaw)
	c, s := math.Cos(yaw), math.Sin(yaw)
	right := mrftVec3{c, 0, -s}
	up := mrftVec3{0, 1, 0}
	fwd := mrftVec3{s, 0, c}
	b := math.Min(sx, math.Min(sy, sz)) * 0.12

	// 4 vertical corner posts.
	for _, dx := range []float64{-0.46 * sx, 0.46 * sx} {
		for _, dz := range []float64{-0.46 * sz, 0.46 * sz} {
			p := mrftAdd(center, mrftAdd(mrftScale(right, dx), mrftScale(fwd, dz)))
			mrftAddBoxOriented(mTrim, p, right, up, fwd, b, sy, b)
		}
	}
	// Top and bottom rails along X and Z.
	for _, dy := range []float64{-0.44 * sy, 0.44 * sy} {
		for _, dz := range []float64{-0.46 * sz, 0.46 * sz} {
			p := mrftAdd(center, mrftAdd(mrftScale(up, dy), mrftScale(fwd, dz)))
			mrftAddBoxOriented(mTrim, p, right, up, fwd, sx, b, b)
		}
		for _, dx := range []float64{-0.46 * sx, 0.46 * sx} {
			p := mrftAdd(center, mrftAdd(mrftScale(up, dy), mrftScale(right, dx)))
			mrftAddBoxOriented(mTrim, p, right, up, fwd, b, b, sz)
		}
	}
}

// mrftAddBarrel builds a coopered wooden water barrel with iron/rope hoops.
func mrftAddBarrel(mWood, mBands *mrftSubmesh, baseCenter mrftVec3, radius, height float64, segs int) {
	rings := 6
	pts := make([]mrftVec3, rings+1)
	radii := make([]float64, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		pts[i] = mrftVec3{baseCenter.x, baseCenter.y + t*height, baseCenter.z}
		bulge := 1.0 + 0.16*math.Sin(t*math.Pi)
		radii[i] = radius * bulge
	}
	mrftAddTubePath(mWood, pts, radii, segs, false)

	// Two binding hoops.
	for _, frac := range []float64{0.22, 0.78} {
		y := baseCenter.y + frac*height
		r := radius * (1.0 + 0.16*math.Sin(frac*math.Pi)) * 1.03
		mrftAddCylinder(mBands, mrftVec3{baseCenter.x, y - 0.025*height, baseCenter.z}, mrftVec3{baseCenter.x, y + 0.025*height, baseCenter.z}, r, r, segs, 0, false, false)
	}
}

// mrftAddOar builds an oar or paddle from handlePos to bladeTipPos.
func mrftAddOar(mShaft, mBlade *mrftSubmesh, handlePos, bladeTipPos mrftVec3, shaftR, bladeW, bladeL, bladeThick float64, segs int, tGrip bool) {
	axis := mrftSub(bladeTipPos, handlePos)
	totalLen := mrftLen(axis)
	if totalLen < 1e-4 {
		return
	}
	uAxis, vAxis, wAxis := mrftOrthoBasis(axis)
	shaftEnd := mrftAdd(handlePos, mrftScale(wAxis, math.Max(totalLen-bladeL*0.85, totalLen*0.35)))
	mrftAddCylinder(mShaft, handlePos, shaftEnd, shaftR, shaftR*0.95, segs, 0, true, true)

	bladeCenter := mrftAdd(bladeTipPos, mrftScale(wAxis, -bladeL*0.5))
	mrftAddBoxOriented(mBlade, bladeCenter, uAxis, vAxis, wAxis, bladeW, bladeThick, bladeL)

	if tGrip {
		g0 := mrftAdd(handlePos, mrftScale(uAxis, -shaftR*3.4))
		g1 := mrftAdd(handlePos, mrftScale(uAxis, shaftR*3.4))
		mrftAddCylinder(mBlade, g0, g1, shaftR*1.15, shaftR*1.15, 8, 0, true, true)
	}
}

// mrftBuildCastaway builds a lashed weathered driftwood survival raft with mast, billowing patched sail,
// hemp rope cross-ties, wooden rudder oar, supply crate, and water barrel.
func mrftBuildCastaway(cfg mrftNormalizedOpts, rng *mrftRNG, hull, rope, sail, accent, light *mrftSubmesh) {
	L := cfg.length
	W := cfg.width
	nLogs := cfg.logCount
	logSegs := mrftClampInt(cfg.segments, 8, 24)

	// Fit log radius to width while respecting tubeRadius hint.
	spacing := W / float64(nLogs)
	logR := math.Min(cfg.tubeRadius, spacing*0.52)
	if logR < 0.04 {
		logR = 0.04
	}
	deckY := logR * 2.0

	// Longitudinal driftwood logs.
	logX := make([]float64, nLogs)
	for i := 0; i < nLogs; i++ {
		frac := 0.0
		if nLogs > 1 {
			frac = float64(i)/float64(nLogs-1) - 0.5
		}
		x := frac * (W - 2.0*logR)
		logX[i] = x

		// Slight prow taper: center logs slightly longer than outer logs.
		edgeFactor := math.Abs(frac) * 2.0
		lScale := 1.0 - 0.12*edgeFactor + (rng.Float64()-0.5)*0.05
		halfLen := 0.5 * L * lScale
		rJitter := logR * (0.94 + rng.Float64()*0.12)
		p0 := mrftVec3{x, rJitter, -halfLen}
		p1 := mrftVec3{x, rJitter, halfLen}
		mrftAddLogOrBamboo(hull, p0, p1, rJitter, logSegs, 8, logR*0.10, false, rng)
	}

	// Three transverse cross-beams resting on top of the main logs.
	beamR := logR * 0.58
	beamY := deckY + beamR*0.75
	beamZs := []float64{-0.34 * L, 0.02 * L, 0.34 * L}
	for _, bz := range beamZs {
		p0 := mrftVec3{-0.5*W - beamR*0.3, beamY, bz}
		p1 := mrftVec3{0.5*W + beamR*0.3, beamY, bz}
		mrftAddLogOrBamboo(hull, p0, p1, beamR, mrftClampInt(logSegs-2, 8, 16), 6, beamR*0.06, false, rng)

		// Hemp rope lashings at outer, mid, and center log intersections.
		for i, lx := range logX {
			if nLogs > 6 && i%2 == 1 && i != nLogs-1 {
				continue
			}
			joint := mrftVec3{lx, deckY, bz}
			mrftAddRopeWrap(rope, joint, mrftVec3{0.7, 0.0, 0.7}, logR*0.82, logR*0.14, 3, 10)
			mrftAddRopeWrap(rope, joint, mrftVec3{-0.7, 0.0, 0.7}, logR*0.82, logR*0.14, 2, 10)
		}
	}

	// Sail mast, yardarm, billowing patched canvas sailcloth, and rigging stays.
	if cfg.sail {
		mastZ := 0.10 * L
		mastH := math.Max(L*0.88, 1.8)
		mastR := math.Max(logR*0.42, 0.045)
		mastBase := mrftVec3{0, deckY, mastZ}
		mastTop := mrftVec3{0, deckY + mastH, mastZ}
		mrftAddLogOrBamboo(accent, mastBase, mastTop, mastR, 12, 6, mastR*0.12, false, rng)

		// Diagonal mast-step brace struts and lashing collar.
		for _, sx := range []float64{-1, 1} {
			foot := mrftVec3{sx * W * 0.24, beamY, mastZ - 0.14*L}
			braceTop := mrftVec3{0, deckY + mastH*0.24, mastZ}
			mrftAddCylinder(accent, foot, braceTop, mastR*0.65, mastR*0.58, 8, 0, true, true)
		}
		mrftAddRopeWrap(rope, mrftVec3{0, deckY + mastH*0.24, mastZ}, mrftVec3{0, 1, 0}, mastR*1.25, mastR*0.22, 4, 10)

		// Yardarm & lower boom.
		sailW := W * 0.88
		yardY := deckY + mastH*0.86
		boomY := deckY + mastH*0.28
		yardZ := mastZ + mastR*1.2
		mrftAddCylinder(accent, mrftVec3{-sailW * 0.52, yardY, yardZ}, mrftVec3{sailW * 0.52, yardY, yardZ}, mastR*0.65, mastR*0.65, 10, 0, true, true)
		mrftAddCylinder(accent, mrftVec3{-sailW * 0.48, boomY, yardZ}, mrftVec3{sailW * 0.48, boomY, yardZ}, mastR*0.58, mastR*0.58, 10, 0, true, true)
		mrftAddRopeWrap(rope, mrftVec3{0, yardY, mastZ + mastR*0.5}, mrftVec3{0, 0, 1}, mastR*1.15, mastR*0.18, 3, 10)

		// Billowing cream canvas sailcloth.
		pBL := mrftVec3{-sailW * 0.44, boomY + 0.02, yardZ + 0.02}
		pBR := mrftVec3{sailW * 0.44, boomY + 0.02, yardZ + 0.02}
		pTL := mrftVec3{-sailW * 0.48, yardY - 0.02, yardZ + 0.02}
		pTR := mrftVec3{sailW * 0.48, yardY - 0.02, yardZ + 0.02}
		bulgeAmp := sailW * 0.22
		mrftAddBillowingSheet(sail, pBL, pBR, pTL, pTR, mrftVec3{0, 0, 1}, bulgeAmp, 0.018, 10, 10)

		// Sewn cloth patches on the sail face.
		patchCenter := mrftVec3{-sailW * 0.16, boomY + (yardY-boomY)*0.42, yardZ + bulgeAmp*0.78}
		mrftAddBoxYaw(rope, patchCenter, sailW*0.18, (yardY-boomY)*0.18, 0.026, 0.14)
		patchCenter2 := mrftVec3{sailW * 0.18, boomY + (yardY-boomY)*0.68, yardZ + bulgeAmp*0.64}
		mrftAddBoxYaw(rope, patchCenter2, sailW*0.14, (yardY-boomY)*0.15, 0.026, -0.18)

		// Rope stays from masthead to bow and stern corners.
		stayR := mastR * 0.18
		stayTop := mrftVec3{0, deckY + mastH*0.92, mastZ}
		for _, anchor := range []mrftVec3{
			{-W * 0.42, beamY, 0.34 * L},
			{W * 0.42, beamY, 0.34 * L},
			{-W * 0.42, beamY, -0.34 * L},
			{W * 0.42, beamY, -0.34 * L},
		} {
			mrftAddCylinder(rope, stayTop, anchor, stayR, stayR, 6, 0, true, true)
		}
	}

	// Cargo: supply crate, water barrel, stern rudder oar, and small deck lantern.
	if cfg.cargo {
		crateSize := math.Min(W*0.28, L*0.20)
		crateCenter := mrftVec3{-W * 0.22, deckY + crateSize*0.44, -0.18 * L}
		mrftAddCrate(accent, rope, crateCenter, crateSize*1.15, crateSize*0.86, crateSize, 0.18)

		barrelR := math.Min(W*0.13, L*0.09)
		barrelH := barrelR * 2.4
		barrelBase := mrftVec3{W * 0.24, deckY + 0.01, -0.20 * L}
		mrftAddBarrel(accent, rope, barrelBase, barrelR, barrelH, 12)

		// Stern rudder crutch & rudder oar.
		crutchBase := mrftVec3{0, deckY, -0.44 * L}
		crutchTop := mrftVec3{0, deckY + logR*1.7, -0.44 * L}
		mrftAddCylinder(accent, crutchBase, crutchTop, logR*0.24, logR*0.22, 8, 0, true, true)
		oarHandle := mrftVec3{0.04, deckY + logR*2.5, -0.18 * L}
		oarTip := mrftVec3{-0.04, logR * 0.4, -0.66 * L}
		mrftAddOar(accent, accent, oarHandle, oarTip, logR*0.16, logR*0.95, L*0.22, logR*0.14, 8, false)

		// Small warm survival lantern on crate top.
		lanternBase := mrftVec3{crateCenter.x, crateCenter.y + crateSize*0.43, crateCenter.z}
		mrftAddCylinder(accent, lanternBase, mrftVec3{lanternBase.x, lanternBase.y + 0.05, lanternBase.z}, 0.06, 0.055, 8, 0, true, true)
		mrftAddCylinder(light, mrftVec3{lanternBase.x, lanternBase.y + 0.05, lanternBase.z}, mrftVec3{lanternBase.x, lanternBase.y + 0.17, lanternBase.z}, 0.048, 0.048, 8, 0, true, true)
		mrftAddCylinder(accent, mrftVec3{lanternBase.x, lanternBase.y + 0.17, lanternBase.z}, mrftVec3{lanternBase.x, lanternBase.y + 0.22, lanternBase.z}, 0.062, 0.025, 8, 0, true, true)
	}
}

// mrftBuildWhitewater builds an inflatable yellow/blue hypalon river raft with upturned oval perimeter
// pontoon tubes, transverse inflatable thwarts, perimeter grab-rope D-rings, and resting paddles.
func mrftBuildWhitewater(cfg mrftNormalizedOpts, rng *mrftRNG, hull, rope, sail, accent, light *mrftSubmesh) {
	L := cfg.length
	W := cfg.width
	tubeR := math.Min(cfg.tubeRadius, math.Min(W*0.24, L*0.16))
	if tubeR < 0.08 {
		tubeR = 0.08
	}
	ringSegs := mrftClampInt(cfg.segments*2, 20, 64)
	tubeSides := mrftClampInt(cfg.segments, 10, 28)

	rx := 0.5*W - tubeR
	rz := 0.5*L - tubeR
	rockerH := tubeR * 0.72

	// Upturned oval perimeter pontoon tube (closed stadium/oval curve with bow & stern rocker).
	pts := make([]mrftVec3, ringSegs)
	radii := make([]float64, ringSegs)
	for i := 0; i < ringSegs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(ringSegs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Slightly squared-off oval (superellipse exponent 1.7) for authentic raft planform.
		x := rx * mrftSignedPow(ca, 0.85)
		z := rz * mrftSignedPow(sa, 0.85)
		// Upturned bow & stern rocker where |z| approaches rz.
		zNorm := math.Abs(z) / math.Max(rz, 1e-6)
		y := tubeR + rockerH*math.Pow(zNorm, 3.0)
		pts[i] = mrftVec3{x, y, z}
		radii[i] = tubeR * (1.0 - 0.06*math.Pow(zNorm, 2.0))
	}
	mrftAddTubePath(hull, pts, radii, tubeSides, true)

	// Rub-strake fender molding around outer equator of the pontoon.
	strakePts := make([]mrftVec3, ringSegs)
	strakeR := make([]float64, ringSegs)
	for i := 0; i < ringSegs; i++ {
		p := pts[i]
		outDir := mrftUnit(mrftVec3{p.x / math.Max(rx, 1e-6), 0, p.z / math.Max(rz, 1e-6)})
		strakePts[i] = mrftAdd(p, mrftScale(outDir, radii[i]*0.98))
		strakeR[i] = tubeR * 0.14
	}
	mrftAddTubePath(rope, strakePts, strakeR, 6, true)

	// Self-bailing blue inflatable floor cushion seated inside the perimeter tube.
	floorY := tubeR * 0.58
	floorThick := tubeR * 0.42
	mrftAddBoxYaw(sail, mrftVec3{0, floorY, 0}, rx*1.82, floorThick, rz*1.48, 0)
	// Rounded floor ends.
	mrftAddCylinder(sail, mrftVec3{0, floorY - floorThick*0.5, 0.72 * rz}, mrftVec3{0, floorY + floorThick*0.5, 0.72 * rz}, rx*0.86, rx*0.86, 14, 0, true, true)
	mrftAddCylinder(sail, mrftVec3{0, floorY - floorThick*0.5, -0.72 * rz}, mrftVec3{0, floorY + floorThick*0.5, -0.72 * rz}, rx*0.86, rx*0.86, 14, 0, true, true)

	// Transverse inflatable thwarts spanning port to starboard.
	thwartCount := 2
	if L >= 3.2 {
		thwartCount = 3
	}
	thwartR := tubeR * 0.68
	thwartY := tubeR * 1.12
	for i := 0; i < thwartCount; i++ {
		frac := 0.0
		if thwartCount > 1 {
			frac = float64(i)/float64(thwartCount-1) - 0.5
		}
		tz := frac * rz * 1.05
		mrftAddCylinder(hull, mrftVec3{-rx * 0.94, thwartY, tz}, mrftVec3{rx * 0.94, thwartY, tz}, thwartR, thwartR, tubeSides, 0, true, true)
		// Blue wear-patch band on thwart center.
		mrftAddCylinder(sail, mrftVec3{-rx * 0.25, thwartY, tz}, mrftVec3{rx * 0.25, thwartY, tz}, thwartR*1.02, thwartR*1.02, tubeSides, 0, false, false)
	}

	// Perimeter grab-rope threaded through D-ring patches.
	dRingCount := 10
	grabPts := make([]mrftVec3, 0, dRingCount*4)
	grabRadii := make([]float64, 0, dRingCount*4)
	for i := 0; i < dRingCount; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(dRingCount)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(dRingCount)
		evalAnchor := func(a float64) mrftVec3 {
			ca, sa := math.Cos(a), math.Sin(a)
			x := rx * mrftSignedPow(ca, 0.85)
			z := rz * mrftSignedPow(sa, 0.85)
			zNorm := math.Abs(z) / math.Max(rz, 1e-6)
			y := tubeR + rockerH*math.Pow(zNorm, 3.0)
			outDir := mrftUnit(mrftVec3{x / math.Max(rx, 1e-6), 0.55, z / math.Max(rz, 1e-6)})
			return mrftAdd(mrftVec3{x, y, z}, mrftScale(outDir, tubeR*1.02))
		}
		pA := evalAnchor(a0)
		pB := evalAnchor(a1)
		// D-ring patch at pA.
		mrftAddEllipsoid(rope, pA, tubeR*0.18, tubeR*0.14, tubeR*0.18, 8, 6)
		// Catenary rope span between pA and pB.
		for k := 0; k < 4; k++ {
			t := float64(k) / 4.0
			p := mrftLerp(pA, pB, t)
			p.y -= tubeR * 0.14 * 4.0 * t * (1.0 - t)
			grabPts = append(grabPts, p)
			grabRadii = append(grabRadii, tubeR*0.065)
		}
	}
	mrftAddTubePath(rope, grabPts, grabRadii, 6, true)

	// Optional bow spray-deck apron / gear frame when sail is enabled.
	if cfg.sail {
		apronY := tubeR*1.75 + rockerH*0.55
		pBL := mrftVec3{-rx * 0.76, apronY, 0.42 * rz}
		pBR := mrftVec3{rx * 0.76, apronY, 0.42 * rz}
		pTL := mrftVec3{-rx * 0.48, apronY + rockerH*0.42, 0.92 * rz}
		pTR := mrftVec3{rx * 0.48, apronY + rockerH*0.42, 0.92 * rz}
		mrftAddBillowingSheet(sail, pBL, pBR, pTL, pTR, mrftVec3{0, 1, 0}, tubeR*0.24, 0.02, 6, 6)
	}

	// Cargo: pair of resting whitewater T-grip paddles + waterproof dry-bag + safety clip strobe.
	if cfg.cargo {
		paddleLen := math.Min(L*0.58, 1.85)
		jitter := (rng.Float64() - 0.5) * 0.08
		for _, side := range []float64{-1, 1} {
			hPos := mrftVec3{side * rx * 0.85, tubeR*1.92 + thwartR*0.25, -0.28*L + jitter*side}
			bPos := mrftVec3{side * rx * 0.72, tubeR*1.86 + thwartR*0.25, -0.28*L + paddleLen + jitter*side}
			mrftAddOar(rope, accent, hPos, bPos, 0.022, 0.19, 0.46, 0.018, 8, true)
		}
		// Strapped cylindrical dry-bag on aft floor.
		bagY := floorY + floorThick*0.5 + tubeR*0.42
		mrftAddCylinder(accent, mrftVec3{-rx * 0.42, bagY, -0.35 * rz}, mrftVec3{rx * 0.42, bagY, -0.35 * rz}, tubeR*0.38, tubeR*0.38, 12, 0, true, true)
		// Small safety clip strobe on stern tube.
		strobePos := mrftVec3{0, tubeR*1.95 + rockerH, -rz}
		mrftAddEllipsoid(light, strobePos, 0.045, 0.04, 0.045, 8, 6)
	}
}

// mrftBuildZodiac builds a matte-black military inflatable assault boat with flat slatted deck,
// horseshoe pontoons with stern end-cones, rigid transom with outboard motor, and bow grab handles.
func mrftBuildZodiac(cfg mrftNormalizedOpts, rng *mrftRNG, hull, rope, sail, accent, light *mrftSubmesh) {
	L := cfg.length
	W := cfg.width
	tubeR := math.Min(cfg.tubeRadius, math.Min(W*0.23, L*0.14))
	if tubeR < 0.08 {
		tubeR = 0.08
	}
	tubeSides := mrftClampInt(cfg.segments, 10, 28)

	rx := 0.5*W - tubeR
	sternZ := -0.5*L + tubeR*1.6
	transomZ := sternZ + tubeR*1.15
	bowBaseZ := 0.5*L - rx - tubeR

	// Build open horseshoe pontoon path from port stern cone -> bow arc -> starboard stern cone.
	var pts []mrftVec3
	var radii []float64

	// Port stern cone tip and straight port pontoon.
	pts = append(pts, mrftVec3{-rx, tubeR, sternZ - tubeR*1.3})
	radii = append(radii, tubeR*0.22)
	pts = append(pts, mrftVec3{-rx, tubeR, sternZ})
	radii = append(radii, tubeR)
	pts = append(pts, mrftVec3{-rx, tubeR, bowBaseZ})
	radii = append(radii, tubeR)

	// Pointed/rounded upturned bow arc from port (-rx) to starboard (+rx).
	bowSteps := mrftClampInt(cfg.segments, 8, 24)
	for i := 1; i < bowSteps; i++ {
		t := float64(i) / float64(bowSteps)
		ang := math.Pi * (1.0 - t) // pi -> 0
		x := rx * math.Cos(ang)
		z := bowBaseZ + (0.5*L-tubeR-bowBaseZ)*math.Sin(ang)
		// Upturned tactical bow sheer.
		y := tubeR + tubeR*0.58*math.Pow(math.Sin(ang), 2.0)
		pts = append(pts, mrftVec3{x, y, z})
		radii = append(radii, tubeR*(1.0-0.08*math.Sin(ang)))
	}

	// Starboard pontoon and stern end-cone.
	pts = append(pts, mrftVec3{rx, tubeR, bowBaseZ})
	radii = append(radii, tubeR)
	pts = append(pts, mrftVec3{rx, tubeR, sternZ})
	radii = append(radii, tubeR)
	pts = append(pts, mrftVec3{rx, tubeR, sternZ - tubeR*1.3})
	radii = append(radii, tubeR*0.22)

	mrftAddTubePath(hull, pts, radii, tubeSides, false)

	// Flat slatted tactical aluminum/composite deck spanning between pontoons.
	deckY := tubeR * 0.42
	deckThick := tubeR * 0.22
	slatCount := cfg.logCount
	deckZ0 := transomZ + 0.06
	deckZ1 := bowBaseZ + rx*0.55
	deckSpanZ := deckZ1 - deckZ0
	if deckSpanZ < 0.3 {
		deckSpanZ = 0.3
	}
	slatDepth := (deckSpanZ / float64(slatCount)) * 0.88
	for i := 0; i < slatCount; i++ {
		t := (float64(i) + 0.5) / float64(slatCount)
		z := deckZ0 + t*deckSpanZ
		// Taper forward slats near bow.
		wScale := 1.0
		if z > bowBaseZ {
			u := (z - bowBaseZ) / math.Max(0.5*L-tubeR-bowBaseZ, 1e-6)
			wScale = math.Sqrt(math.Max(1.0-u*u, 0.15))
		}
		mrftAddBoxYaw(sail, mrftVec3{0, deckY, z}, rx*1.84*wScale, deckThick, slatDepth, 0)
	}

	// Rigid transom board between aft pontoons.
	transomH := tubeR * 1.85
	transomY := deckY + transomH*0.48
	mrftAddBoxYaw(accent, mrftVec3{0, transomY, transomZ}, rx*1.92, transomH, 0.085, 0)

	// Bow grab handles (port, starboard, and bow nose) + tactical side grab lines.
	for _, side := range []float64{-1, 1} {
		// Side grab line from aft to bow shoulder.
		g0 := mrftVec3{side * (rx + tubeR*0.45), tubeR * 1.88, transomZ + 0.15}
		g1 := mrftVec3{side * (rx + tubeR*0.45), tubeR * 1.95, bowBaseZ}
		mrftAddCylinder(rope, g0, g1, tubeR*0.07, tubeR*0.07, 6, 0, true, true)
		// Molded carry handles along outer flank.
		for _, hz := range []float64{transomZ + 0.3*deckSpanZ, transomZ + 0.72*deckSpanZ} {
			hCenter := mrftVec3{side * (rx + tubeR*0.95), tubeR * 1.18, hz}
			mrftAddBoxYaw(rope, hCenter, 0.06, 0.05, 0.24, 0)
		}
		// Bow grab handles on the upturned bow shoulder.
		bHandle := mrftVec3{side * rx * 0.62, tubeR * 2.15, bowBaseZ + (0.5*L-tubeR-bowBaseZ)*0.72}
		mrftAddBoxYaw(rope, bHandle, 0.22, 0.055, 0.065, side*0.55)
	}
	// Heavy bow tow D-ring nose patch.
	mrftAddEllipsoid(rope, mrftVec3{0, tubeR * 1.65, 0.5*L - 0.02}, 0.09, 0.08, 0.06, 8, 6)

	// Optional bow tactical spray-dodger hood when sail is enabled.
	if cfg.sail {
		pBL := mrftVec3{-rx * 0.85, tubeR * 1.92, bowBaseZ}
		pBR := mrftVec3{rx * 0.85, tubeR * 1.92, bowBaseZ}
		pTL := mrftVec3{-rx * 0.45, tubeR * 2.48, bowBaseZ + (0.5*L-tubeR-bowBaseZ)*0.78}
		pTR := mrftVec3{rx * 0.45, tubeR * 2.48, bowBaseZ + (0.5*L-tubeR-bowBaseZ)*0.78}
		mrftAddBillowingSheet(rope, pBL, pBR, pTL, pTR, mrftVec3{0, 1, 0}, tubeR*0.32, 0.022, 8, 6)
	}

	// Cargo: stern outboard motor, tactical gear case, and stern navigation strobe.
	if cfg.cargo {
		// Outboard motor clamped to transom center.
		motorTopY := transomY + transomH*0.5 + 0.22
		cowlZ := transomZ - 0.14
		// Engine cowling.
		mrftAddBoxYaw(accent, mrftVec3{0, motorTopY, cowlZ}, 0.28, 0.34, 0.40, 0)
		mrftAddEllipsoid(accent, mrftVec3{0, motorTopY + 0.14, cowlZ}, 0.14, 0.08, 0.20, 10, 6)
		// Clamp bracket & vertical shaft leg.
		mrftAddBoxYaw(sail, mrftVec3{0, transomY + transomH*0.35, transomZ - 0.02}, 0.16, 0.22, 0.14, 0)
		legBotY := math.Max(0.12, deckY-0.18)
		mrftAddBoxYaw(accent, mrftVec3{0, 0.5 * (motorTopY - 0.15 + legBotY), transomZ - 0.14}, 0.08, motorTopY-0.15-legBotY, 0.16, 0)
		// Gearcase torpedo & 3-blade propeller.
		propY := legBotY + 0.04
		mrftAddCylinder(accent, mrftVec3{0, propY, transomZ - 0.08}, mrftVec3{0, propY, transomZ - 0.28}, 0.055, 0.032, 10, 0, true, true)
		propHub := mrftVec3{0, propY, transomZ - 0.26}
		for b := 0; b < 3; b++ {
			ba := float64(b)*2.0*math.Pi/3.0 + rng.Float64()*0.4
			dir := mrftVec3{math.Cos(ba), math.Sin(ba), 0}
			bCenter := mrftAdd(propHub, mrftScale(dir, 0.085))
			mrftAddBoxOriented(sail, bCenter, dir, mrftVec3{-dir.y, dir.x, 0}, mrftVec3{0, 0, 1}, 0.13, 0.05, 0.015)
		}
		// Forward tiller handle with throttle grip.
		tillerStart := mrftVec3{-0.10, motorTopY - 0.06, transomZ + 0.02}
		tillerEnd := mrftVec3{-0.16, motorTopY + 0.02, transomZ + 0.58}
		mrftAddCylinder(sail, tillerStart, tillerEnd, 0.018, 0.022, 8, 0, true, true)

		// Tactical waterproof gear case strapped midship.
		caseH := 0.28
		mrftAddBoxYaw(rope, mrftVec3{0, deckY + deckThick*0.5 + caseH*0.5, 0.05 * L}, rx*0.85, caseH, 0.44, 0)

		// Stern tactical nav/strobe light post on starboard transom corner.
		postBase := mrftVec3{rx * 0.72, transomY + transomH*0.5, transomZ}
		postTop := mrftVec3{rx * 0.72, transomY + transomH*0.5 + 0.42, transomZ}
		mrftAddCylinder(sail, postBase, postTop, 0.014, 0.014, 8, 0, true, true)
		mrftAddEllipsoid(light, mrftVec3{postTop.x, postTop.y + 0.04, postTop.z}, 0.042, 0.052, 0.042, 10, 6)
	}
}

// mrftBuildLiferaft builds a high-visibility safety-orange hexagonal/oval maritime emergency liferaft
// with double-stacked buoyancy tubes, arched inflatable weather canopy, boarding ramp, and glowing strobe beacon.
func mrftBuildLiferaft(cfg mrftNormalizedOpts, rng *mrftRNG, hull, rope, sail, accent, light *mrftSubmesh) {
	L := cfg.length
	W := cfg.width
	tubeR := math.Min(cfg.tubeRadius, math.Min(W*0.20, L*0.16))
	if tubeR < 0.08 {
		tubeR = 0.08
	}
	tubeSides := mrftClampInt(cfg.segments, 10, 24)

	// Hexagonal/oval planform (8-sided or 6-sided maritime raft ring with beveled corners).
	rx := 0.5*W - tubeR
	rz := 0.5*L - tubeR
	hexSides := 8
	ringPts := func(y float64, scale float64) ([]mrftVec3, []float64) {
		pts := make([]mrftVec3, hexSides)
		rads := make([]float64, hexSides)
		for i := 0; i < hexSides; i++ {
			a := 2.0*math.Pi*float64(i)/float64(hexSides) + math.Pi/float64(hexSides)
			pts[i] = mrftVec3{rx * scale * math.Cos(a), y, rz * scale * math.Sin(a)}
			rads[i] = tubeR
		}
		return pts, rads
	}

	// Double-stacked orange buoyancy tubes (lower + upper).
	lowY := tubeR
	highY := tubeR * 2.75
	lowPts, lowRads := ringPts(lowY, 1.0)
	highPts, highRads := ringPts(highY, 0.98)
	mrftAddTubePath(hull, lowPts, lowRads, tubeSides, true)
	mrftAddTubePath(hull, highPts, highRads, tubeSides, true)

	// Insulated deck floor inside lower buoyancy tube.
	floorY := tubeR * 0.55
	mrftAddCylinder(accent, mrftVec3{0, floorY - 0.06, 0}, mrftVec3{0, floorY + 0.06, 0}, math.Min(rx, rz)*0.94, math.Min(rx, rz)*0.94, hexSides, math.Pi/float64(hexSides), true, true)
	// Extend oval floor if length != width.
	mrftAddBoxYaw(accent, mrftVec3{0, floorY, 0}, rx*1.45, 0.12, rz*1.45, 0)

	// High-contrast exterior perimeter lifeline rope & grommet patches.
	ropePts := make([]mrftVec3, hexSides)
	ropeRads := make([]float64, hexSides)
	for i := 0; i < hexSides; i++ {
		p := highPts[i]
		outDir := mrftUnit(mrftVec3{p.x, 0, p.z})
		ropePts[i] = mrftAdd(p, mrftScale(outDir, tubeR*1.04))
		ropeRads[i] = tubeR * 0.08
		mrftAddEllipsoid(rope, ropePts[i], tubeR*0.16, tubeR*0.16, tubeR*0.16, 8, 6)
	}
	mrftAddTubePath(rope, ropePts, ropeRads, 6, true)

	// Inflatable boarding ramp at +Z entrance with ladder rungs.
	rampW := math.Min(W*0.42, 0.95)
	rampL := tubeR * 2.8
	rampZ := rz + tubeR*1.35
	rampR := tubeR * 0.45
	mrftAddCylinder(accent, mrftVec3{-rampW * 0.45, rampR * 1.1, rampZ - rampL*0.4}, mrftVec3{-rampW * 0.45, rampR * 0.85, rampZ + rampL*0.5}, rampR, rampR*0.85, 10, 0, true, true)
	mrftAddCylinder(accent, mrftVec3{rampW * 0.45, rampR * 1.1, rampZ - rampL*0.4}, mrftVec3{rampW * 0.45, rampR * 0.85, rampZ + rampL*0.5}, rampR, rampR*0.85, 10, 0, true, true)
	mrftAddBoxYaw(hull, mrftVec3{0, rampR * 1.0, rampZ + rampL*0.05}, rampW*0.86, rampR*0.85, rampL*0.82, 0)
	// Boarding ladder steps.
	for _, rzFrac := range []float64{-0.15, 0.15, 0.42} {
		mrftAddCylinder(rope, mrftVec3{-rampW * 0.35, rampR * 1.5, rampZ + rampL*rzFrac}, mrftVec3{rampW * 0.35, rampR * 1.5, rampZ + rampL*rzFrac}, 0.022, 0.022, 6, 0, true, true)
	}

	canopyPeakY := highY + math.Max(math.Min(W, L)*0.48, 0.95)
	strobePos := mrftVec3{0, highY + tubeR*1.2, -rz * 0.88}

	// Arched inflatable weather canopy with entrance opening at +Z.
	if cfg.sail {
		archSteps := mrftClampInt(cfg.segments, 10, 24)
		archTubeR := tubeR * 0.56

		// Two transverse inflatable canopy arch ribs.
		for _, az := range []float64{-0.32 * rz, 0.32 * rz} {
			archPts := make([]mrftVec3, archSteps+1)
			archRads := make([]float64, archSteps+1)
			spanX := rx * 0.92
			for i := 0; i <= archSteps; i++ {
				t := float64(i) / float64(archSteps)
				ang := math.Pi * (1.0 - t)
				x := spanX * math.Cos(ang)
				y := highY + (canopyPeakY-highY)*math.Sin(ang)
				archPts[i] = mrftVec3{x, y, az}
				archRads[i] = archTubeR
			}
			mrftAddTubePath(hull, archPts, archRads, 10, false)
		}

		// Longitudinal spine rib along canopy top.
		mrftAddCylinder(hull, mrftVec3{0, canopyPeakY, -0.45 * rz}, mrftVec3{0, canopyPeakY, 0.45 * rz}, archTubeR*0.85, archTubeR*0.85, 10, 0, true, true)

		// Canopy fabric panels (port, starboard, stern) leaving +Z arched entrance open.
		panelSteps := 8
		for _, side := range []float64{-1, 1} {
			pBL := mrftVec3{side * rx * 0.90, highY + tubeR*0.35, -0.45 * rz}
			pBR := mrftVec3{side * rx * 0.90, highY + tubeR*0.35, 0.45 * rz}
			pTL := mrftVec3{0, canopyPeakY, -0.45 * rz}
			pTR := mrftVec3{0, canopyPeakY, 0.45 * rz}
			mrftAddBillowingSheet(sail, pBL, pBR, pTL, pTR, mrftVec3{side * 0.65, 0.76, 0}, rx*0.24, 0.02, panelSteps, panelSteps)
		}
		// Rear canopy enclosure wall (-Z).
		mrftAddBillowingSheet(sail,
			mrftVec3{-rx * 0.72, highY + tubeR*0.35, -0.82 * rz},
			mrftVec3{rx * 0.72, highY + tubeR*0.35, -0.82 * rz},
			mrftVec3{-rx * 0.18, canopyPeakY - 0.04, -0.45 * rz},
			mrftVec3{rx * 0.18, canopyPeakY - 0.04, -0.45 * rz},
			mrftVec3{0, 0.45, -0.88}, rz*0.22, 0.02, panelSteps, panelSteps)

		// Reflective safety tape bands on canopy roof.
		mrftAddBoxYaw(rope, mrftVec3{0, canopyPeakY + archTubeR*0.88, 0}, 0.14, 0.02, rz*0.62, 0)

		strobePos = mrftVec3{0, canopyPeakY + archTubeR*0.95, 0}
	}

	// Glowing rescue strobe beacon (on canopy apex when sail=true, else on stern tube).
	mrftAddCylinder(accent, mrftVec3{strobePos.x, strobePos.y - 0.04, strobePos.z}, mrftVec3{strobePos.x, strobePos.y + 0.05, strobePos.z}, 0.065, 0.055, 10, 0, true, true)
	mrftAddEllipsoid(light, mrftVec3{strobePos.x, strobePos.y + 0.10, strobePos.z}, 0.058, 0.075, 0.058, 12, 8)

	// Cargo: emergency survival pack, water canister, and compact paddles inside the raft.
	if cfg.cargo {
		jitter := (rng.Float64() - 0.5) * 0.06
		mrftAddBoxYaw(accent, mrftVec3{-rx * 0.30, floorY + 0.18, -0.18*rz + jitter}, 0.38, 0.24, 0.28, 0.22)
		mrftAddCylinder(rope, mrftVec3{rx * 0.32, floorY + 0.06, -0.22 * rz}, mrftVec3{rx * 0.32, floorY + 0.34, -0.22 * rz}, 0.11, 0.11, 10, 0, true, true)
		mrftAddOar(rope, accent,
			mrftVec3{-rx * 0.55, floorY + 0.12, -0.35 * rz},
			mrftVec3{-rx * 0.42, floorY + 0.12, 0.32 * rz},
			0.018, 0.15, 0.34, 0.015, 8, true)
	}
}

// mrftBuildBamboo builds a lashed golden bamboo-culm Polynesian Kon-Tiki expedition raft
// with thatched deck shelter, twin steering oars, and woven sail.
func mrftBuildBamboo(cfg mrftNormalizedOpts, rng *mrftRNG, hull, rope, sail, accent, light *mrftSubmesh) {
	L := cfg.length
	W := cfg.width
	nCulms := cfg.logCount
	culmSegs := mrftClampInt(cfg.segments, 8, 22)

	spacing := W / float64(nCulms)
	culmR := math.Min(cfg.tubeRadius*0.88, spacing*0.50)
	if culmR < 0.04 {
		culmR = 0.04
	}
	deckBaseY := culmR * 2.0

	// Golden bamboo hull culms with tapered Polynesian prow.
	culmX := make([]float64, nCulms)
	for i := 0; i < nCulms; i++ {
		frac := 0.0
		if nCulms > 1 {
			frac = float64(i)/float64(nCulms-1) - 0.5
		}
		x := frac * (W - 2.0*culmR)
		culmX[i] = x

		edgeFactor := math.Abs(frac) * 2.0
		bowLen := 0.5 * L * (1.0 - 0.22*edgeFactor*edgeFactor)
		sternLen := 0.5 * L * (1.0 - 0.06*edgeFactor)
		r := culmR * (0.95 + rng.Float64()*0.10)
		mrftAddLogOrBamboo(hull, mrftVec3{x, r, -sternLen}, mrftVec3{x, r, bowLen}, r, culmSegs, 10, culmR*0.05, true, rng)
	}

	// Transverse bamboo cross-poles & coir rope lashings.
	crossR := culmR * 0.52
	crossY := deckBaseY + crossR*0.72
	for _, cz := range []float64{-0.36 * L, -0.10 * L, 0.16 * L, 0.34 * L} {
		mrftAddLogOrBamboo(hull, mrftVec3{-0.5 * W, crossY, cz}, mrftVec3{0.5 * W, crossY, cz}, crossR, 10, 6, crossR*0.04, true, rng)
		for i, cx := range culmX {
			if nCulms > 6 && i%2 == 1 && i != nCulms-1 {
				continue
			}
			mrftAddRopeWrap(rope, mrftVec3{cx, deckBaseY, cz}, mrftVec3{0.7, 0, 0.7}, culmR*0.85, culmR*0.13, 3, 8)
		}
	}

	// Raised woven bamboo deck platform.
	deckY := crossY + crossR*1.05
	mrftAddBoxYaw(sail, mrftVec3{0, deckY, -0.06 * L}, W*0.78, 0.055, L*0.58, 0)

	// Optional thatched deck shelter (aft) and A-frame bipod mast with woven sail (fore).
	if cfg.sail {
		// Thatched Polynesian deck shelter on aft section.
		shW := W * 0.62
		shL := L * 0.34
		shZ := -0.17 * L
		shWallH := math.Max(W*0.38, 0.72)
		shPeakH := shWallH + math.Max(W*0.26, 0.44)
		postR := math.Max(culmR*0.34, 0.032)

		// Four bamboo shelter corner posts + ridge pole.
		for _, dx := range []float64{-0.5 * shW, 0.5 * shW} {
			for _, dz := range []float64{-0.5 * shL, 0.5 * shL} {
				p0 := mrftVec3{dx, deckY, shZ + dz}
				p1 := mrftVec3{dx, deckY + shWallH, shZ + dz}
				mrftAddLogOrBamboo(accent, p0, p1, postR, 8, 4, 0, true, rng)
			}
			// Eave beam along Z.
			mrftAddCylinder(accent, mrftVec3{dx, deckY + shWallH, shZ - shL*0.56}, mrftVec3{dx, deckY + shWallH, shZ + shL*0.56}, postR*0.85, postR*0.85, 8, 0, true, true)
		}
		ridgeY := deckY + shPeakH
		mrftAddCylinder(accent, mrftVec3{0, ridgeY, shZ - shL*0.60}, mrftVec3{0, ridgeY, shZ + shL*0.60}, postR, postR, 8, 0, true, true)
		// Gable rafters.
		for _, dz := range []float64{-0.5 * shL, 0, 0.5 * shL} {
			for _, dx := range []float64{-0.5 * shW, 0.5 * shW} {
				mrftAddCylinder(accent, mrftVec3{dx, deckY + shWallH, shZ + dz}, mrftVec3{0, ridgeY, shZ + dz}, postR*0.75, postR*0.75, 6, 0, true, true)
			}
		}

		// Layered thatched roof slopes (port and starboard).
		for _, side := range []float64{-1, 1} {
			mrftAddBillowingSheet(sail,
				mrftVec3{side * shW * 0.62, deckY + shWallH - 0.06, shZ - shL*0.58},
				mrftVec3{side * shW * 0.62, deckY + shWallH - 0.06, shZ + shL*0.58},
				mrftVec3{0, ridgeY + 0.04, shZ - shL*0.58},
				mrftVec3{0, ridgeY + 0.04, shZ + shL*0.58},
				mrftVec3{side * 0.6, 0.8, 0}, 0.04, 0.055, 6, 6)
		}

		// A-frame bipod bamboo mast forward of shelter.
		mastZ := 0.18 * L
		mastH := math.Max(L*0.84, 1.75)
		mastR := math.Max(culmR*0.40, 0.04)
		mastApex := mrftVec3{0, deckY + mastH, mastZ}
		for _, side := range []float64{-1, 1} {
			foot := mrftVec3{side * W * 0.34, deckY, mastZ}
			mrftAddLogOrBamboo(accent, foot, mastApex, mastR, 10, 6, mastR*0.05, true, rng)
		}
		mrftAddRopeWrap(rope, mrftVec3{0, deckY + mastH*0.93, mastZ}, mrftVec3{0, 0, 1}, mastR*1.45, mastR*0.24, 4, 8)

		// Yardarm, lower boom, and billowing woven sail.
		sailW := W * 0.86
		yardY := deckY + mastH*0.84
		boomY := deckY + mastH*0.24
		yardZ := mastZ + mastR*1.3
		mrftAddCylinder(accent, mrftVec3{-sailW * 0.52, yardY, yardZ}, mrftVec3{sailW * 0.52, yardY, yardZ}, mastR*0.68, mastR*0.68, 8, 0, true, true)
		mrftAddCylinder(accent, mrftVec3{-sailW * 0.46, boomY, yardZ}, mrftVec3{sailW * 0.46, boomY, yardZ}, mastR*0.58, mastR*0.58, 8, 0, true, true)
		mrftAddBillowingSheet(sail,
			mrftVec3{-sailW * 0.44, boomY + 0.02, yardZ + 0.02},
			mrftVec3{sailW * 0.44, boomY + 0.02, yardZ + 0.02},
			mrftVec3{-sailW * 0.48, yardY - 0.02, yardZ + 0.02},
			mrftVec3{sailW * 0.48, yardY - 0.02, yardZ + 0.02},
			mrftVec3{0, 0, 1}, sailW*0.20, 0.02, 10, 10)

		// Fore and aft rope stays.
		for _, anchor := range []mrftVec3{
			{0, crossY, 0.44 * L},
			{-W * 0.38, crossY, -0.36 * L},
			{W * 0.38, crossY, -0.36 * L},
		} {
			mrftAddCylinder(rope, mrftVec3{0, deckY + mastH*0.90, mastZ}, anchor, mastR*0.18, mastR*0.18, 6, 0, true, true)
		}

		// Warm hanging lantern under forward shelter ridge.
		if cfg.cargo {
			lanTop := mrftVec3{0, ridgeY - 0.05, shZ + shL*0.48}
			mrftAddCylinder(rope, lanTop, mrftVec3{0, lanTop.y - 0.14, lanTop.z}, 0.012, 0.012, 6, 0, true, true)
			mrftAddEllipsoid(light, mrftVec3{0, lanTop.y - 0.22, lanTop.z}, 0.065, 0.085, 0.065, 10, 6)
		}
	}

	// Cargo: twin carved steering oars and woven expedition basket/water jug.
	if cfg.cargo {
		for _, side := range []float64{-1, 1} {
			hPos := mrftVec3{side * W * 0.28, deckY + 0.42, -0.24 * L}
			bPos := mrftVec3{side * W * 0.36, culmR * 0.45, -0.68 * L}
			mrftAddOar(accent, accent, hPos, bPos, culmR*0.15, culmR*0.92, L*0.22, culmR*0.14, 8, false)
		}
		// Woven supply basket & water jug on forward deck.
		baskR := math.Min(W*0.12, 0.24)
		mrftAddBarrel(rope, accent, mrftVec3{-W * 0.20, deckY + 0.02, 0.05 * L}, baskR, baskR*1.6, 10)
		mrftAddEllipsoid(accent, mrftVec3{W * 0.18, deckY + 0.16, 0.06 * L}, 0.11, 0.14, 0.11, 10, 6)
	}
}

func mrftSignedPow(v, exp float64) float64 {
	if v < 0 {
		return -math.Pow(-v, exp)
	}
	return math.Pow(v, exp)
}

func mrftClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mrftClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mrftNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mrftRNG struct {
	state uint64
}

func mrftNewRNG(seed int64) *mrftRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrftRNG{state: s}
}

func (r *mrftRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrftRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mrftCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrftCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrftCleanZero(v[0]), mrftCleanZero(v[1]), mrftCleanZero(v[2])}
}

func mrftIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrftParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mrftSRGBToLinear(float64(r) / 255.0),
		mrftSRGBToLinear(float64(g) / 255.0),
		mrftSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mrftSRGBToLinear(c float64) float64 {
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

func mrftWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshraft-*.tmp")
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
