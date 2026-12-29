package authormeshtelevision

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
	mstdDefaultPreset        = "football"
	mstdDefaultLength        = 160.0
	mstdDefaultWidth         = 130.0
	mstdDefaultHeight        = 32.0
	mstdDefaultTiers         = 2
	mstdDefaultLightTowers   = 4
	mstdDefaultRoofCover     = 0.65
	mstdDefaultSegments      = 48
	mstdDefaultSeed          = int64(1)
	mstdDefaultConcreteColor = "#9ea4ad"
	mstdDefaultSeatColor     = "#1e5aa8"
	mstdDefaultTurfColor     = "#2d7a36"
	mstdDefaultRoofColor     = "#dde3ea"
	mstdDefaultLightColor    = "#fff4d6"

	mstdMinTiers       = 1
	mstdMaxTiers       = 4
	mstdMinLightTowers = 0
	mstdMaxLightTowers = 8
	mstdMinSegments    = 16
	mstdMaxSegments    = 96
)

// MeshStadiumOptions configures BuildMeshStadium and WriteMeshStadiumGLB.
type MeshStadiumOptions struct {
	Preset        string
	Length        float64
	Width         float64
	Height        float64
	Tiers         int
	LightTowers   int
	RoofCover     float64
	Segments      int
	Seed          int64
	ConcreteColor string
	SeatColor     string
	TurfColor     string
	RoofColor     string
	LightColor    string
}

// DefaultMeshStadiumOptions returns the default procedural stadium landmark generator options.
func DefaultMeshStadiumOptions() MeshStadiumOptions {
	return MeshStadiumOptions{
		Preset:        mstdDefaultPreset,
		Length:        mstdDefaultLength,
		Width:         mstdDefaultWidth,
		Height:        mstdDefaultHeight,
		Tiers:         mstdDefaultTiers,
		LightTowers:   mstdDefaultLightTowers,
		RoofCover:     mstdDefaultRoofCover,
		Segments:      mstdDefaultSegments,
		Seed:          mstdDefaultSeed,
		ConcreteColor: mstdDefaultConcreteColor,
		SeatColor:     mstdDefaultSeatColor,
		TurfColor:     mstdDefaultTurfColor,
		RoofColor:     mstdDefaultRoofColor,
		LightColor:    mstdDefaultLightColor,
	}
}

// MeshStadiumReport summarizes a BuildMeshStadium or WriteMeshStadiumGLB run.
type MeshStadiumReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Tiers       int        `json:"tiers"`
	LightTowers int        `json:"lightTowers"`
	RoofCover   float64    `json:"roofCover"`
	Segments    int        `json:"segments"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mstdSlot int

const (
	mstdSlotConcrete mstdSlot = iota
	mstdSlotRoof
	mstdSlotSeats
	mstdSlotTurf
	mstdSlotSurface
	mstdSlotLight
	mstdSlotCount
)

type mstdNormalizedOpts struct {
	preset        string
	length        float64
	width         float64
	height        float64
	tiers         int
	lightTowers   int
	roofCover     float64
	segments      int
	seed          int64
	concreteColor [3]float64
	seatColor     [3]float64
	turfColor     [3]float64
	roofColor     [3]float64
	lightColor    [3]float64
}

func mstdNormalizeOptions(opts MeshStadiumOptions) (mstdNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mstdDefaultPreset
	}
	switch preset {
	case "football", "baseball", "athletics", "dome", "scifi":
	default:
		return mstdNormalizedOpts{}, fmt.Errorf("gen mesh stadium: unsupported preset %q (want football, baseball, athletics, dome, or scifi)", opts.Preset)
	}

	if !mstdIsFinite(opts.Length) || opts.Length <= 0 {
		return mstdNormalizedOpts{}, fmt.Errorf("gen mesh stadium: length must be finite and > 0, got %v", opts.Length)
	}
	if !mstdIsFinite(opts.Width) || opts.Width <= 0 {
		return mstdNormalizedOpts{}, fmt.Errorf("gen mesh stadium: width must be finite and > 0, got %v", opts.Width)
	}
	if !mstdIsFinite(opts.Height) || opts.Height <= 0 {
		return mstdNormalizedOpts{}, fmt.Errorf("gen mesh stadium: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Tiers < mstdMinTiers || opts.Tiers > mstdMaxTiers {
		return mstdNormalizedOpts{}, fmt.Errorf("gen mesh stadium: tiers must be in [%d, %d], got %d", mstdMinTiers, mstdMaxTiers, opts.Tiers)
	}
	if opts.LightTowers < mstdMinLightTowers || opts.LightTowers > mstdMaxLightTowers {
		return mstdNormalizedOpts{}, fmt.Errorf("gen mesh stadium: light-towers must be in [%d, %d], got %d", mstdMinLightTowers, mstdMaxLightTowers, opts.LightTowers)
	}
	if !mstdIsFinite(opts.RoofCover) || opts.RoofCover < 0 || opts.RoofCover > 1 {
		return mstdNormalizedOpts{}, fmt.Errorf("gen mesh stadium: roof-cover must be in [0, 1], got %v", opts.RoofCover)
	}
	if opts.Segments < mstdMinSegments || opts.Segments > mstdMaxSegments {
		return mstdNormalizedOpts{}, fmt.Errorf("gen mesh stadium: segments must be in [%d, %d], got %d", mstdMinSegments, mstdMaxSegments, opts.Segments)
	}

	parseColor := func(name, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mstdParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	concreteColor, err := parseColor("concrete-color", opts.ConcreteColor, mstdDefaultConcreteColor)
	if err != nil {
		return mstdNormalizedOpts{}, err
	}
	seatColor, err := parseColor("seat-color", opts.SeatColor, mstdDefaultSeatColor)
	if err != nil {
		return mstdNormalizedOpts{}, err
	}
	turfColor, err := parseColor("turf-color", opts.TurfColor, mstdDefaultTurfColor)
	if err != nil {
		return mstdNormalizedOpts{}, err
	}
	roofColor, err := parseColor("roof-color", opts.RoofColor, mstdDefaultRoofColor)
	if err != nil {
		return mstdNormalizedOpts{}, err
	}
	lightColor, err := parseColor("light-color", opts.LightColor, mstdDefaultLightColor)
	if err != nil {
		return mstdNormalizedOpts{}, err
	}

	return mstdNormalizedOpts{
		preset:        preset,
		length:        opts.Length,
		width:         opts.Width,
		height:        opts.Height,
		tiers:         opts.Tiers,
		lightTowers:   opts.LightTowers,
		roofCover:     opts.RoofCover,
		segments:      opts.Segments,
		seed:          opts.Seed,
		concreteColor: concreteColor,
		seatColor:     seatColor,
		turfColor:     turfColor,
		roofColor:     roofColor,
		lightColor:    lightColor,
	}, nil
}

// BuildMeshStadium constructs a deterministic procedural stadium landmark model.
func BuildMeshStadium(opts MeshStadiumOptions) (*scenemodel.Built, MeshStadiumReport, error) {
	cfg, err := mstdNormalizeOptions(opts)
	if err != nil {
		return nil, MeshStadiumReport{}, err
	}

	var slots [mstdSlotCount]*mstdSubmesh
	for i := range slots {
		slots[i] = &mstdSubmesh{}
	}
	rng := mstdNewRNG(cfg.seed)

	switch cfg.preset {
	case "football":
		mstdBuildFootball(cfg, rng, &slots)
	case "baseball":
		mstdBuildBaseball(cfg, rng, &slots)
	case "athletics":
		mstdBuildAthletics(cfg, rng, &slots)
	case "dome":
		mstdBuildDome(cfg, rng, &slots)
	case "scifi":
		mstdBuildSciFi(cfg, rng, &slots)
	}

	materials := mstdPresetMaterials(cfg)
	parts := make([]scenemodel.Part, 0, int(mstdSlotCount))
	for s := mstdSlot(0); s < mstdSlotCount; s++ {
		sub := slots[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   materials[s],
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("stadium_" + cfg.preset)
	if err := root.AddChild(node); err != nil {
		return nil, MeshStadiumReport{}, fmt.Errorf("gen mesh stadium: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"stadium": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "stadium",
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

	rep := MeshStadiumReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		Tiers:       cfg.tiers,
		LightTowers: cfg.lightTowers,
		RoofCover:   cfg.roofCover,
		Segments:    cfg.segments,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mstdCleanVec3(bMin),
		BoundsMax:   mstdCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshStadiumGLB generates a procedural stadium landmark and writes it atomically to outPath.
func WriteMeshStadiumGLB(outPath string, opts MeshStadiumOptions) (MeshStadiumReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshStadiumReport{}, errors.New("gen mesh stadium: output path is required")
	}

	built, rep, err := BuildMeshStadium(opts)
	if err != nil {
		return MeshStadiumReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshStadiumReport{}, fmt.Errorf("gen mesh stadium: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshStadiumReport{}, fmt.Errorf("gen mesh stadium: mkdir: %w", err)
	}
	if err := mstdWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshStadiumReport{}, fmt.Errorf("gen mesh stadium: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mstdPresetMaterials(cfg mstdNormalizedOpts) [mstdSlotCount]scenemodel.Material {
	concreteRough := float32(0.78)
	concreteMetal := float32(0.14)
	roofRough := float32(0.38)
	roofMetal := float32(0.52)
	seatRough := float32(0.62)
	seatMetal := float32(0.06)
	turfRough := float32(0.88)
	turfMetal := float32(0.0)
	emissScale := float32(2.2)

	surfaceHex := "#eef2f5"
	surfaceName := "stadium_markings"
	surfaceRough := float32(0.72)
	surfaceMetal := float32(0.02)

	switch cfg.preset {
	case "baseball":
		surfaceHex = "#b87b48"
		surfaceName = "stadium_infield_dirt"
		surfaceRough = 0.92
		surfaceMetal = 0.0
	case "athletics":
		surfaceHex = "#b94534"
		surfaceName = "stadium_running_track"
		surfaceRough = 0.80
		surfaceMetal = 0.0
	case "dome":
		surfaceHex = "#2d557a"
		surfaceName = "stadium_glazing"
		surfaceRough = 0.14
		surfaceMetal = 0.25
		roofRough = 0.30
		roofMetal = 0.60
	case "scifi":
		surfaceHex = "#1e2736"
		surfaceName = "stadium_hover_deck"
		surfaceRough = 0.34
		surfaceMetal = 0.72
		concreteRough = 0.42
		concreteMetal = 0.62
		roofRough = 0.28
		roofMetal = 0.78
		emissScale = 3.0
	}
	surfLin, _ := mstdParseHexRGBLinear(surfaceHex)

	return [mstdSlotCount]scenemodel.Material{
		mstdSlotConcrete: {
			Name:      "stadium_concrete",
			BaseColor: mstdVec4(cfg.concreteColor, 1),
			Roughness: concreteRough,
			Metallic:  concreteMetal,
		},
		mstdSlotRoof: {
			Name:      "stadium_roof",
			BaseColor: mstdVec4(cfg.roofColor, 1),
			Roughness: roofRough,
			Metallic:  roofMetal,
		},
		mstdSlotSeats: {
			Name:      "stadium_seats",
			BaseColor: mstdVec4(cfg.seatColor, 1),
			Roughness: seatRough,
			Metallic:  seatMetal,
		},
		mstdSlotTurf: {
			Name:      "stadium_turf",
			BaseColor: mstdVec4(cfg.turfColor, 1),
			Roughness: turfRough,
			Metallic:  turfMetal,
		},
		mstdSlotSurface: {
			Name:      surfaceName,
			BaseColor: mstdVec4(surfLin, 1),
			Roughness: surfaceRough,
			Metallic:  surfaceMetal,
		},
		mstdSlotLight: {
			Name:      "stadium_light",
			BaseColor: mstdVec4(cfg.lightColor, 1),
			Roughness: 0.22,
			Metallic:  0.05,
			Emissive: math3d.Vec3{
				X: float32(cfg.lightColor[0]) * emissScale,
				Y: float32(cfg.lightColor[1]) * emissScale,
				Z: float32(cfg.lightColor[2]) * emissScale,
			},
		},
	}
}

func mstdVec4(c [3]float64, a float32) math3d.Vec4 {
	return math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: a}
}

// mstdSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mstdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mstdVec3 struct {
	x, y, z float64
}

func mstdAdd(a, b mstdVec3) mstdVec3 { return mstdVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mstdSub(a, b mstdVec3) mstdVec3 { return mstdVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mstdScale(a mstdVec3, s float64) mstdVec3 { return mstdVec3{a.x * s, a.y * s, a.z * s} }

func mstdCross(a, b mstdVec3) mstdVec3 {
	return mstdVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mstdUnit(a mstdVec3) mstdVec3 {
	nx, ny, nz := mstdNormalize3(a.x, a.y, a.z)
	return mstdVec3{nx, ny, nz}
}

func mstdOrthoBasis(axis mstdVec3) (mstdVec3, mstdVec3, mstdVec3) {
	w := mstdUnit(axis)
	ref := mstdVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mstdVec3{1, 0, 0}
	}
	u := mstdUnit(mstdCross(ref, w))
	v := mstdUnit(mstdCross(w, u))
	return u, v, w
}

func (m *mstdSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mstdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mstdSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mstdSubmesh) AddFlatQuad(a, b, c, d mstdVec3, u0, v0, u1, v1 float64) {
	n := mstdUnit(mstdCross(mstdSub(b, a), mstdSub(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mstdAddBox adds a yaw-rotated rectangular prism centered at (cx, cy, cz).
func mstdAddBox(m *mstdSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) mstdVec3 {
		return mstdVec3{
			x: cx + lx*cyaw + lz*syaw,
			y: cy + ly,
			z: cz - lx*syaw + lz*cyaw,
		}
	}
	// +Y top
	m.AddFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), 0, 0, sx*0.1, sz*0.1)
	// -Y bottom
	m.AddFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), 0, 0, sx*0.1, sz*0.1)
	// +Z front
	m.AddFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), 0, 0, sx*0.1, sy*0.1)
	// -Z back
	m.AddFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), 0, 0, sx*0.1, sy*0.1)
	// +X right
	m.AddFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), 0, 0, sz*0.1, sy*0.1)
	// -X left
	m.AddFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), 0, 0, sz*0.1, sy*0.1)
}

// mstdAddPrism adds a tapered polygonal cylinder along p0 -> p1.
func mstdAddPrism(m *mstdSubmesh, p0, p1 mstdVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mstdSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-6 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mstdOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mstdVec3, rad, angle float64) mstdVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mstdAdd(base, mstdAdd(mstdScale(uAxis, rad*c), mstdScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mstdVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mstdAdd(mstdScale(uAxis, c), mstdScale(vAxis, s))
		return mstdUnit(mstdAdd(mstdScale(radDir, nr), mstdScale(wAxis, nw)))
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
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	if capStart && r0 > 1e-6 {
		nStart := mstdScale(wAxis, -1)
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

// mstdAddEllipseSlab adds a solid extruded elliptical plinth between y0 and y1.
func mstdAddEllipseSlab(m *mstdSubmesh, cx, cz, rx, rz, y0, y1 float64, segs int) {
	if rx <= 1e-6 || rz <= 1e-6 || y1 <= y0 || segs < 8 {
		return
	}
	topCenter := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	botCenter := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	topRing := make([]uint32, segs+1)
	botRing := make([]uint32, segs+1)

	for s := 0; s <= segs; s++ {
		a := 2.0 * math.Pi * float64(s) / float64(segs)
		ca, sa := math.Cos(a), math.Sin(a)
		x := cx + rx*ca
		z := cz + rz*sa
		topRing[s] = m.AddVertex(x, y1, z, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		botRing[s] = m.AddVertex(x, y0, z, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for s := 0; s < segs; s++ {
		// Top (+Y): looking down from +Y, increasing angle in (x=cos, z=sin) is CW, so reverse for CCW.
		m.AddTri(topCenter, topRing[s+1], topRing[s])
		// Bottom (-Y): increasing angle is CCW from below.
		m.AddTri(botCenter, botRing[s], botRing[s+1])

		a0 := 2.0 * math.Pi * float64(s) / float64(segs)
		a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		p00 := mstdVec3{cx + rx*math.Cos(a0), y0, cz + rz*math.Sin(a0)}
		p01 := mstdVec3{cx + rx*math.Cos(a0), y1, cz + rz*math.Sin(a0)}
		p11 := mstdVec3{cx + rx*math.Cos(a1), y1, cz + rz*math.Sin(a1)}
		p10 := mstdVec3{cx + rx*math.Cos(a1), y0, cz + rz*math.Sin(a1)}
		m.AddFlatQuad(p00, p01, p11, p10, float64(s)/float64(segs), 0, float64(s+1)/float64(segs), 1)
	}
}

// mstdAddEllipseArcBand adds a thick curved annular band sweeping angle [a0, a1] between inner and outer ellipse radii.
func mstdAddEllipseArcBand(m *mstdSubmesh, cx, cz, rxIn, rzIn, rxOut, rzOut, yBotIn, yTopIn, yBotOut, yTopOut, a0, a1 float64, steps int, capEnds bool) {
	if steps < 2 || math.Abs(a1-a0) < 1e-6 {
		return
	}
	pt := func(rx, rz, y, a float64) mstdVec3 {
		return mstdVec3{cx + rx*math.Cos(a), y, cz + rz*math.Sin(a)}
	}
	for s := 0; s < steps; s++ {
		t0 := a0 + (a1-a0)*float64(s)/float64(steps)
		t1 := a0 + (a1-a0)*float64(s+1)/float64(steps)
		u0 := float64(s) / float64(steps)
		u1 := float64(s+1) / float64(steps)

		bi0 := pt(rxIn, rzIn, yBotIn, t0)
		bi1 := pt(rxIn, rzIn, yBotIn, t1)
		ti0 := pt(rxIn, rzIn, yTopIn, t0)
		ti1 := pt(rxIn, rzIn, yTopIn, t1)

		bo0 := pt(rxOut, rzOut, yBotOut, t0)
		bo1 := pt(rxOut, rzOut, yBotOut, t1)
		to0 := pt(rxOut, rzOut, yTopOut, t0)
		to1 := pt(rxOut, rzOut, yTopOut, t1)

		// Top face (outward +Y)
		m.AddFlatQuad(ti0, ti1, to1, to0, u0, 0, u1, 1)
		// Bottom face (outward -Y)
		m.AddFlatQuad(bi0, bo0, bo1, bi1, u0, 0, u1, 1)
		// Outer wall (outward radial)
		m.AddFlatQuad(bo0, to0, to1, bo1, u0, 0, u1, 1)
		// Inner wall (inward radial toward field)
		m.AddFlatQuad(bi0, bi1, ti1, ti0, u0, 0, u1, 1)
	}
	if capEnds {
		// Start cap at a0 (normal -tangent)
		m.AddFlatQuad(
			pt(rxIn, rzIn, yBotIn, a0),
			pt(rxIn, rzIn, yTopIn, a0),
			pt(rxOut, rzOut, yTopOut, a0),
			pt(rxOut, rzOut, yBotOut, a0),
			0, 0, 1, 1,
		)
		// End cap at a1 (normal +tangent)
		m.AddFlatQuad(
			pt(rxIn, rzIn, yBotIn, a1),
			pt(rxOut, rzOut, yBotOut, a1),
			pt(rxOut, rzOut, yTopOut, a1),
			pt(rxIn, rzIn, yTopIn, a1),
			0, 0, 1, 1,
		)
	}
}

// mstdAddFloodlightTower builds a stadium floodlight pylon with angled emissive light bank facing (targetX, targetZ).
func mstdAddFloodlightTower(concrete, light *mstdSubmesh, bx, bz, baseY, topY, mastR, targetX, targetZ float64) {
	if topY <= baseY+1.0 {
		return
	}
	dx := targetX - bx
	dz := targetZ - bz
	yaw := math.Atan2(dx, dz)

	// Tapered main pylon mast + concrete footing pedestal.
	mstdAddPrism(concrete, mstdVec3{bx, baseY, bz}, mstdVec3{bx, baseY + (topY-baseY)*0.12, bz}, mastR*1.65, mastR*1.35, 8, true, true)
	mstdAddPrism(concrete, mstdVec3{bx, baseY + (topY-baseY)*0.10, bz}, mstdVec3{bx, topY - mastR*2.2, bz}, mastR*1.25, mastR*0.62, 8, false, true)

	// Angled head frame & emissive floodlight bank facing the field.
	bankW := mastR * 5.8
	bankH := mastR * 3.4
	bankD := mastR * 1.15
	headY := topY - bankH*0.5
	dirLen := math.Hypot(dx, dz)
	nx, nz := 0.0, 1.0
	if dirLen > 1e-6 {
		nx, nz = dx/dirLen, dz/dirLen
	}
	// Housing backing box
	mstdAddBox(concrete, bx+nx*bankD*0.2, headY, bz+nz*bankD*0.2, bankW, bankH, bankD, yaw)
	// Emissive lamp panel facing field
	mstdAddBox(light, bx+nx*(bankD*0.78), headY, bz+nz*(bankD*0.78), bankW*0.88, bankH*0.82, bankD*0.35, yaw)
}

// mstdBuildFootball builds an elliptical multi-tier football/soccer stadium with cantilevered curved roof canopy,
// corner floodlight towers, green turf pitch with white field markings, and goal frames.
func mstdBuildFootball(cfg mstdNormalizedOpts, rng *mstdRNG, slots *[mstdSlotCount]*mstdSubmesh) {
	concrete := slots[mstdSlotConcrete]
	roof := slots[mstdSlotRoof]
	seats := slots[mstdSlotSeats]
	turf := slots[mstdSlotTurf]
	lines := slots[mstdSlotSurface]
	light := slots[mstdSlotLight]

	rxOuter := cfg.length * 0.5
	rzOuter := cfg.width * 0.5
	H := cfg.height
	segs := cfg.segments

	// Ground plinth at Y = 0.
	plinthH := math.Max(0.5, H*0.025)
	mstdAddEllipseSlab(concrete, 0, 0, rxOuter, rzOuter, 0, plinthH, segs)

	// Green turf pitch inside the bowl.
	pitchL := cfg.length * 0.54
	pitchW := cfg.width * 0.46
	pitchY := plinthH + 0.08
	mstdAddBox(turf, 0, plinthH+0.04, 0, pitchL+3.0, 0.08, pitchW+3.0, 0)

	// White field markings.
	lineW := math.Max(0.28, math.Min(pitchL, pitchW)*0.008)
	lineH := 0.06
	lineY := pitchY + lineH*0.5
	// Touchlines & goal lines
	mstdAddBox(lines, 0, lineY, pitchW*0.5, pitchL, lineH, lineW, 0)
	mstdAddBox(lines, 0, lineY, -pitchW*0.5, pitchL, lineH, lineW, 0)
	mstdAddBox(lines, pitchL*0.5, lineY, 0, lineW, lineH, pitchW, 0)
	mstdAddBox(lines, -pitchL*0.5, lineY, 0, lineW, lineH, pitchW, 0)
	// Halfway line
	mstdAddBox(lines, 0, lineY, 0, lineW, lineH, pitchW, 0)
	// Center circle
	circleR := pitchW * 0.145
	mstdAddEllipseArcBand(lines, 0, 0, circleR-lineW*0.5, circleR-lineW*0.5, circleR+lineW*0.5, circleR+lineW*0.5,
		pitchY, pitchY+lineH, pitchY, pitchY+lineH, 0, 2*math.Pi, 24, false)
	// Penalty areas on both ends
	penD := pitchL * 0.15
	penW := pitchW * 0.52
	for _, sign := range []float64{-1, 1} {
		gx := sign * pitchL * 0.5
		px := sign * (pitchL*0.5 - penD)
		mstdAddBox(lines, px, lineY, 0, lineW, lineH, penW, 0)
		mstdAddBox(lines, (gx+px)*0.5, lineY, penW*0.5, penD, lineH, lineW, 0)
		mstdAddBox(lines, (gx+px)*0.5, lineY, -penW*0.5, penD, lineH, lineW, 0)

		// Goal frame (posts, crossbar, back stanchions)
		goalW := pitchW * 0.15
		goalH := math.Max(2.2, H*0.095)
		goalD := goalH * 0.65
		postR := math.Max(0.10, goalH*0.04)
		for _, gz := range []float64{-goalW * 0.5, goalW * 0.5} {
			mstdAddPrism(concrete, mstdVec3{gx, pitchY, gz}, mstdVec3{gx, pitchY + goalH, gz}, postR, postR, 6, false, true)
			mstdAddPrism(concrete, mstdVec3{gx, pitchY + goalH, gz}, mstdVec3{gx + sign*goalD, pitchY, gz}, postR*0.75, postR*0.75, 6, false, true)
		}
		mstdAddPrism(concrete, mstdVec3{gx, pitchY + goalH, -goalW * 0.5}, mstdVec3{gx, pitchY + goalH, goalW * 0.5}, postR, postR, 6, true, true)
	}

	// Elliptical bowl dimensions.
	rxBowlIn := rxOuter * 0.58
	rzBowlIn := rzOuter * 0.54
	rxBowlOut := rxOuter * 0.96
	rzBowlOut := rzOuter * 0.96
	bowlTopH := H * 0.72

	// Concrete outer perimeter shell + buttress ribs.
	mstdAddEllipseArcBand(concrete, 0, 0, rxBowlOut-1.8, rzBowlOut-1.8, rxBowlOut, rzBowlOut,
		plinthH, bowlTopH, plinthH, bowlTopH, 0, 2*math.Pi, segs, false)

	ribCount := segs / 2
	if ribCount < 12 {
		ribCount = 12
	}
	ribJitter := 1.0 + (rng.Float64()-0.5)*0.08
	for i := 0; i < ribCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(ribCount)
		bx := (rxBowlOut + 0.6) * math.Cos(a)
		bz := (rzBowlOut + 0.6) * math.Sin(a)
		mstdAddBox(concrete, bx, plinthH+(bowlTopH-plinthH)*0.5, bz, 1.4*ribJitter, bowlTopH-plinthH, 2.2, -a)
	}

	// Multi-tier stepped stadium seating.
	tierSpanRX := rxBowlOut - 2.2 - rxBowlIn
	tierSpanRZ := rzBowlOut - 2.2 - rzBowlIn
	tierRise := (bowlTopH - plinthH - 1.2) / float64(cfg.tiers)
	stepsPerTier := 4

	for t := 0; t < cfg.tiers; t++ {
		frac0 := float64(t) / float64(cfg.tiers)
		frac1 := float64(t+1) / float64(cfg.tiers)
		yBase := plinthH + 1.0 + float64(t)*tierRise

		// Tier fascia wall (concrete)
		fRX := rxBowlIn + tierSpanRX*frac0
		fRZ := rzBowlIn + tierSpanRZ*frac0
		mstdAddEllipseArcBand(concrete, 0, 0, fRX-0.6, fRZ-0.6, fRX+0.4, fRZ+0.4,
			yBase-0.6, yBase+0.8, yBase-0.6, yBase+0.8, 0, 2*math.Pi, segs, false)

		// Stepped seating rows within this tier
		for s := 0; s < stepsPerTier; s++ {
			sf0 := frac0 + (frac1-frac0)*float64(s)/float64(stepsPerTier)
			sf1 := frac0 + (frac1-frac0)*float64(s+1)/float64(stepsPerTier)
			sy0 := yBase + tierRise*float64(s)/float64(stepsPerTier)
			sy1 := yBase + tierRise*float64(s+1)/float64(stepsPerTier)
			mstdAddEllipseArcBand(seats, 0, 0,
				rxBowlIn+tierSpanRX*sf0, rzBowlIn+tierSpanRZ*sf0,
				rxBowlIn+tierSpanRX*sf1, rzBowlIn+tierSpanRZ*sf1,
				plinthH, sy0+0.6, plinthH, sy1, 0, 2*math.Pi, segs, false)
		}
	}

	// Glowing perimeter ribbon scoreboards at both ends of the bowl.
	ribbonY := plinthH + (bowlTopH-plinthH)*0.52
	for _, centerA := range []float64{0, math.Pi} {
		mstdAddEllipseArcBand(light, 0, 0,
			rxBowlIn+tierSpanRX*0.42, rzBowlIn+tierSpanRZ*0.42,
			rxBowlIn+tierSpanRX*0.46, rzBowlIn+tierSpanRZ*0.46,
			ribbonY, ribbonY+math.Max(1.4, H*0.06), ribbonY, ribbonY+math.Max(1.4, H*0.06),
			centerA-0.28, centerA+0.28, 8, true)
	}

	// Cantilevered curved roof canopy scaled by roofCover.
	if cfg.roofCover > 0.02 {
		roofOutRX := rxOuter * 0.99
		roofOutRZ := rzOuter * 0.99
		roofInRX := roofOutRX - (roofOutRX-rxBowlIn*0.92)*cfg.roofCover
		roofInRZ := roofOutRZ - (roofOutRZ-rzBowlIn*0.92)*cfg.roofCover
		roofOuterY := bowlTopH + H*0.06
		roofInnerY := H * 0.86
		roofThick := math.Max(0.8, H*0.032)

		mstdAddEllipseArcBand(roof, 0, 0, roofInRX, roofInRZ, roofOutRX, roofOutRZ,
			roofInnerY-roofThick, roofInnerY, roofOuterY-roofThick, roofOuterY, 0, 2*math.Pi, segs, false)
		// Inner oculus compression ring
		mstdAddEllipseArcBand(concrete, 0, 0, roofInRX-1.2, roofInRZ-1.2, roofInRX+0.5, roofInRZ+0.5,
			roofInnerY-roofThick*1.4, roofInnerY+0.3, roofInnerY-roofThick*1.4, roofInnerY+0.3, 0, 2*math.Pi, segs, false)
		// Radial roof trusses
		for i := 0; i < ribCount; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(ribCount)
			pOut := mstdVec3{roofOutRX * 0.96 * math.Cos(a), roofOuterY - roofThick*1.1, roofOutRZ * 0.96 * math.Sin(a)}
			pIn := mstdVec3{roofInRX * 1.02 * math.Cos(a), roofInnerY - roofThick*1.1, roofInRZ * 1.02 * math.Sin(a)}
			mstdAddPrism(concrete, pOut, pIn, math.Max(0.35, H*0.015), math.Max(0.28, H*0.012), 6, true, true)
		}
	}

	// Corner floodlight towers.
	if cfg.lightTowers > 0 {
		towerTop := H
		mastR := math.Max(0.85, math.Min(cfg.length, cfg.width)*0.011)
		for i := 0; i < cfg.lightTowers; i++ {
			a := math.Pi*0.25 + 2.0*math.Pi*float64(i)/float64(cfg.lightTowers)
			tx := (rxOuter * 0.92) * math.Cos(a)
			tz := (rzOuter * 0.92) * math.Sin(a)
			mstdAddFloodlightTower(concrete, light, tx, tz, plinthH, towerTop, mastR, 0, 0)
		}
	}
}

// mstdBuildBaseball builds an asymmetric baseball ballpark with fan-shaped grandstands wrapping home plate,
// dirt diamond infield + green outfield grass, outfield wall, and giant center-field scoreboard tower.
func mstdBuildBaseball(cfg mstdNormalizedOpts, rng *mstdRNG, slots *[mstdSlotCount]*mstdSubmesh) {
	concrete := slots[mstdSlotConcrete]
	roof := slots[mstdSlotRoof]
	seats := slots[mstdSlotSeats]
	turf := slots[mstdSlotTurf]
	dirt := slots[mstdSlotSurface]
	light := slots[mstdSlotLight]

	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	plinthH := math.Max(0.5, H*0.025)
	// Ground plinth.
	mstdAddEllipseSlab(concrete, 0, 0, L*0.5, W*0.5, 0, plinthH, segs)

	// Home plate anchor toward -Z, outfield extending toward +Z.
	homeZ := -W * 0.24
	fieldY := plinthH + 0.08
	outfieldR := math.Min(L*0.42, W*0.62)

	// Green outfield grass fan (pie wedge from -45 deg to +45 deg around +Z, i.e. angle pi/4..3pi/4 in XZ).
	fanSteps := segs / 2
	if fanSteps < 12 {
		fanSteps = 12
	}
	aStart := math.Pi*0.5 - math.Pi*0.28
	aEnd := math.Pi*0.5 + math.Pi*0.28
	mstdAddEllipseArcBand(turf, 0, homeZ, 0.4, 0.4, outfieldR, outfieldR*1.04,
		plinthH, fieldY, plinthH, fieldY, aStart, aEnd, fanSteps, true)

	// Curving dirt warning track along the outfield arc.
	warnW := outfieldR * 0.08
	mstdAddEllipseArcBand(dirt, 0, homeZ, outfieldR-warnW, (outfieldR-warnW)*1.04, outfieldR, outfieldR*1.04,
		fieldY, fieldY+0.06, fieldY, fieldY+0.06, aStart, aEnd, fanSteps, true)

	// Dirt diamond infield (rotated 45 deg square centered ahead of home plate).
	diag := outfieldR * 0.34
	diamondCenterZ := homeZ + diag*0.55
	mstdAddBox(dirt, 0, fieldY+0.04, diamondCenterZ, diag*0.76, 0.08, diag*0.76, math.Pi*0.25)
	// Inner grass square inside the dirt basepaths
	mstdAddBox(turf, 0, fieldY+0.065, diamondCenterZ, diag*0.54, 0.05, diag*0.54, math.Pi*0.25)
	// Pitcher's mound
	mstdAddEllipseSlab(dirt, 0, diamondCenterZ, diag*0.09, diag*0.09, fieldY+0.05, fieldY+0.35, 12)
	// Home plate dirt circle
	mstdAddEllipseSlab(dirt, 0, homeZ+diag*0.08, diag*0.13, diag*0.13, fieldY+0.04, fieldY+0.12, 12)

	// Outfield wall (asymmetric: taller "Green Monster" section on left field -X side).
	wallH := math.Max(2.8, H*0.12)
	monsterH := wallH * (1.75 + (rng.Float64()-0.5)*0.12)
	aMid := math.Pi*0.5 + math.Pi*0.06
	// Right & center field wall
	mstdAddEllipseArcBand(concrete, 0, homeZ, outfieldR, outfieldR*1.04, outfieldR+2.2, outfieldR*1.04+2.2,
		plinthH, plinthH+wallH, plinthH, plinthH+wallH, aStart, aMid, fanSteps/2+2, true)
	// Tall left field wall
	mstdAddEllipseArcBand(concrete, 0, homeZ, outfieldR, outfieldR*1.04, outfieldR+2.4, outfieldR*1.04+2.4,
		plinthH, plinthH+monsterH, plinthH, plinthH+monsterH, aMid, aEnd, fanSteps/2+2, true)

	// Asymmetric fan-shaped grandstands wrapping home plate (-Z) and extending along 1st (+X) & 3rd (-X) baselines.
	// Sweep through -Z (angle = 3*pi/2), from aEnd around to aStart + 2*pi.
	gsA0 := aEnd + 0.04
	gsA1 := aStart + 2.0*math.Pi - 0.04

	gsInR := outfieldR * 0.30
	gsOutR := math.Min(L*0.48, W*0.44)
	if gsOutR <= gsInR+8.0 {
		gsOutR = gsInR + 12.0
	}
	bowlTopH := H * 0.72
	tierRise := (bowlTopH - plinthH - 1.0) / float64(cfg.tiers)
	gsSteps := segs * 3 / 4
	if gsSteps < 14 {
		gsSteps = 14
	}

	// Concrete back shell wrapping the grandstand fan.
	mstdAddEllipseArcBand(concrete, 0, homeZ, gsOutR-2.0, gsOutR*0.86-2.0, gsOutR, gsOutR*0.86,
		plinthH, bowlTopH, plinthH, bowlTopH, gsA0, gsA1, gsSteps, true)

	// Stacked grandstand seating tiers.
	for t := 0; t < cfg.tiers; t++ {
		f0 := float64(t) / float64(cfg.tiers)
		f1 := float64(t+1) / float64(cfg.tiers)
		yBase := plinthH + 1.0 + float64(t)*tierRise
		for s := 0; s < 4; s++ {
			sf0 := f0 + (f1-f0)*float64(s)/4.0
			sf1 := f0 + (f1-f0)*float64(s+1)/4.0
			r0 := gsInR + (gsOutR-2.2-gsInR)*sf0
			r1 := gsInR + (gsOutR-2.2-gsInR)*sf1
			sy0 := yBase + tierRise*float64(s)/4.0
			sy1 := yBase + tierRise*float64(s+1)/4.0
			mstdAddEllipseArcBand(seats, 0, homeZ, r0, r0*0.86, r1, r1*0.86,
				plinthH, sy0+0.5, plinthH, sy1, gsA0, gsA1, gsSteps, true)
		}
	}

	// Cantilevered grandstand roof canopy over home plate and baselines.
	if cfg.roofCover > 0.02 {
		roofOutR := gsOutR * 1.02
		roofInR := roofOutR - (roofOutR-gsInR*1.05)*cfg.roofCover
		roofOuterY := bowlTopH + H*0.05
		roofInnerY := H * 0.84
		thick := math.Max(0.75, H*0.03)
		mstdAddEllipseArcBand(roof, 0, homeZ, roofInR, roofInR*0.86, roofOutR, roofOutR*0.86,
			roofInnerY-thick, roofInnerY, roofOuterY-thick, roofOuterY, gsA0, gsA1, gsSteps, true)
	}

	// Giant center-field scoreboard tower behind the outfield wall (+Z).
	sbZ := homeZ + outfieldR*1.04 + 4.8
	sbW := L * 0.28
	sbH := H * 0.42
	sbBotY := plinthH + wallH + H*0.26
	sbMidY := sbBotY + sbH*0.5
	// Twin steel support columns
	for _, sign := range []float64{-1, 1} {
		mstdAddBox(concrete, sign*sbW*0.36, plinthH+(sbBotY+sbH*0.4-plinthH)*0.5, sbZ, 2.2, sbBotY+sbH*0.4-plinthH, 2.2, 0)
	}
	// Scoreboard housing & bright emissive screen facing home plate (-Z)
	mstdAddBox(concrete, 0, sbMidY, sbZ, sbW, sbH, 2.8, 0)
	mstdAddBox(light, 0, sbMidY, sbZ-1.55, sbW*0.88, sbH*0.78, 0.5, 0)

	// Floodlight towers around grandstand rim & outfield corners.
	if cfg.lightTowers > 0 {
		mastR := math.Max(0.8, math.Min(L, W)*0.010)
		for i := 0; i < cfg.lightTowers; i++ {
			frac := float64(i) / float64(cfg.lightTowers)
			a := gsA0 + (gsA1-gsA0)*frac
			tx := (gsOutR * 0.96) * math.Cos(a)
			tz := homeZ + (gsOutR*0.86*0.96)*math.Sin(a)
			mstdAddFloodlightTower(concrete, light, tx, tz, plinthH, H, mastR, 0, diamondCenterZ)
		}
	}
}

// mstdBuildAthletics builds an oval 8-lane red running track surrounding a central green field,
// grandstands on the straights, curved end bleachers, and tall stadium floodlight pylons.
func mstdBuildAthletics(cfg mstdNormalizedOpts, rng *mstdRNG, slots *[mstdSlotCount]*mstdSubmesh) {
	concrete := slots[mstdSlotConcrete]
	roof := slots[mstdSlotRoof]
	seats := slots[mstdSlotSeats]
	turf := slots[mstdSlotTurf]
	track := slots[mstdSlotSurface]
	light := slots[mstdSlotLight]

	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	plinthH := math.Max(0.5, H*0.025)
	rxOuter := L * 0.5
	rzOuter := W * 0.5
	mstdAddEllipseSlab(concrete, 0, 0, rxOuter, rzOuter, 0, plinthH, segs)

	// Oval 8-lane red running track (stadium shape approximated as elongated ellipse ring).
	trackOutRX := rxOuter * 0.72
	trackOutRZ := rzOuter * 0.56
	trackW := math.Min(rxOuter, rzOuter) * 0.16
	trackInRX := trackOutRX - trackW
	trackInRZ := trackOutRZ - trackW
	fieldY := plinthH + 0.08

	// Central green infield grass.
	mstdAddEllipseSlab(turf, 0, 0, trackInRX, trackInRZ, plinthH, fieldY, segs)

	// 8-lane red running track with subtle lane divider ridges.
	mstdAddEllipseArcBand(track, 0, 0, trackInRX, trackInRZ, trackOutRX, trackOutRZ,
		plinthH, fieldY+0.03, plinthH, fieldY+0.03, 0, 2*math.Pi, segs, false)
	for lane := 1; lane < 8; lane++ {
		f := float64(lane) / 8.0
		lrx := trackInRX + trackW*f
		lrz := trackInRZ + trackW*f
		mstdAddEllipseArcBand(concrete, 0, 0, lrx-0.08, lrz-0.08, lrx+0.08, lrz+0.08,
			fieldY+0.03, fieldY+0.07, fieldY+0.03, fieldY+0.07, 0, 2*math.Pi, segs, false)
	}

	// Main grandstands along both long straights (+Z and -Z).
	straightLen := L * 0.56
	standDepth := (rzOuter - trackOutRZ) * 0.88
	if standDepth < 6.0 {
		standDepth = 6.0
	}
	bowlTopH := H * 0.68
	tierRise := (bowlTopH - plinthH - 1.0) / float64(cfg.tiers)

	for _, sign := range []float64{-1, 1} {
		// Rear concrete grandstand wall
		backZ := sign * (trackOutRZ + standDepth)
		mstdAddBox(concrete, 0, plinthH+(bowlTopH-plinthH)*0.5, backZ, straightLen, bowlTopH-plinthH, 2.2, 0)

		// Stepped seating tiers along the straight
		for t := 0; t < cfg.tiers; t++ {
			f0 := float64(t) / float64(cfg.tiers)
			f1 := float64(t+1) / float64(cfg.tiers)
			yBase := plinthH + 0.8 + float64(t)*tierRise
			for s := 0; s < 4; s++ {
				sf0 := f0 + (f1-f0)*float64(s)/4.0
				sf1 := f0 + (f1-f0)*float64(s+1)/4.0
				zMid := sign * (trackOutRZ + 1.4 + (standDepth-2.4)*0.5*(sf0+sf1))
				stepD := (standDepth - 2.4) * (sf1 - sf0)
				stepH := yBase + tierRise*float64(s+1)/4.0 - plinthH
				mstdAddBox(seats, 0, plinthH+stepH*0.5, zMid, straightLen-1.0, stepH, stepD, 0)
			}
		}

		// Cantilevered straight canopy roof with curved arch ribs.
		if cfg.roofCover > 0.02 {
			canopyD := standDepth * (0.45 + 0.65*cfg.roofCover)
			canopyZ := sign * (trackOutRZ + standDepth - canopyD*0.5 + 1.0)
			canopyY := bowlTopH + H*0.10
			mstdAddBox(roof, 0, canopyY, canopyZ, straightLen+2.0, math.Max(0.8, H*0.03), canopyD, 0)
			// Supporting arch columns along back of straight stand
			cols := 6 + int(rng.Float64()*2)
			for c := 0; c <= cols; c++ {
				cx := -straightLen*0.48 + straightLen*0.96*float64(c)/float64(cols)
				mstdAddPrism(concrete, mstdVec3{cx, plinthH, backZ}, mstdVec3{cx, canopyY, backZ}, 0.65, 0.55, 6, false, true)
			}
		}
	}

	// Lower curved end bleachers around the oval turns (+X and -X).
	endH := bowlTopH * 0.45
	for _, centerA := range []float64{0, math.Pi} {
		mstdAddEllipseArcBand(seats, 0, 0, trackOutRX+1.5, trackOutRZ+1.5, rxOuter*0.92, rzOuter*0.92,
			plinthH, plinthH+1.2, plinthH, endH, centerA-0.68, centerA+0.68, segs/4, true)
		mstdAddEllipseArcBand(concrete, 0, 0, rxOuter*0.92, rzOuter*0.92, rxOuter*0.96, rzOuter*0.96,
			plinthH, endH, plinthH, endH, centerA-0.68, centerA+0.68, segs/4, true)
	}

	// Athletics timing scoreboard at +X end.
	mstdAddBox(concrete, rxOuter*0.86, endH+H*0.16, 0, 2.2, H*0.24, W*0.22, 0)
	mstdAddBox(light, rxOuter*0.86-1.25, endH+H*0.16, 0, 0.4, H*0.18, W*0.19, 0)

	// Tall diagonal stadium floodlight pylons.
	if cfg.lightTowers > 0 {
		mastR := math.Max(0.9, math.Min(L, W)*0.011)
		for i := 0; i < cfg.lightTowers; i++ {
			a := math.Pi*0.22 + 2.0*math.Pi*float64(i)/float64(cfg.lightTowers)
			tx := (rxOuter * 0.94) * math.Cos(a)
			tz := (rzOuter * 0.94) * math.Sin(a)
			mstdAddFloodlightTower(concrete, light, tx, tz, plinthH, H, mastR, 0, 0)
		}
	}
}

// mstdBuildDome builds an enclosed ribbed geodesic/arched roof sports & esports arena dome
// with exterior concourse colonnade, glazed entry lobbies, and bright LED fascia ribbon.
func mstdBuildDome(cfg mstdNormalizedOpts, rng *mstdRNG, slots *[mstdSlotCount]*mstdSubmesh) {
	concrete := slots[mstdSlotConcrete]
	roof := slots[mstdSlotRoof]
	seats := slots[mstdSlotSeats]
	turf := slots[mstdSlotTurf]
	glass := slots[mstdSlotSurface]
	light := slots[mstdSlotLight]

	rxOuter := cfg.length * 0.5
	rzOuter := cfg.width * 0.5
	H := cfg.height
	segs := cfg.segments

	plinthH := math.Max(0.6, H*0.03)
	mstdAddEllipseSlab(concrete, 0, 0, rxOuter, rzOuter, 0, plinthH, segs)

	// Interior arena floor & seating bowl.
	drumRX := rxOuter * 0.86
	drumRZ := rzOuter * 0.86
	drumH := H * 0.42
	mstdAddEllipseSlab(turf, 0, 0, drumRX*0.52, drumRZ*0.52, plinthH, plinthH+0.12, segs)

	// Interior tiered seating bowl.
	tierRise := (drumH - plinthH - 1.0) / float64(cfg.tiers)
	for t := 0; t < cfg.tiers; t++ {
		f0 := float64(t) / float64(cfg.tiers)
		f1 := float64(t+1) / float64(cfg.tiers)
		rInX := drumRX * (0.52 + 0.38*f0)
		rInZ := drumRZ * (0.52 + 0.38*f0)
		rOutX := drumRX * (0.52 + 0.38*f1)
		rOutZ := drumRZ * (0.52 + 0.38*f1)
		y0 := plinthH + 0.8 + float64(t)*tierRise
		y1 := y0 + tierRise
		mstdAddEllipseArcBand(seats, 0, 0, rInX, rInZ, rOutX, rOutZ, plinthH, y0, plinthH, y1, 0, 2*math.Pi, segs, false)
	}

	// Main arena drum wall.
	mstdAddEllipseArcBand(concrete, 0, 0, drumRX-1.8, drumRZ-1.8, drumRX, drumRZ,
		plinthH, drumH, plinthH, drumH, 0, 2*math.Pi, segs, false)

	// Exterior concourse colonnade (ring of perimeter columns supporting concourse overhang).
	colCount := segs / 2
	if colCount < 16 {
		colCount = 16
	}
	colRX := rxOuter * 0.95
	colRZ := rzOuter * 0.95
	colR := math.Max(0.65, math.Min(rxOuter, rzOuter)*0.015)
	for i := 0; i < colCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(colCount)
		cx := colRX * math.Cos(a)
		cz := colRZ * math.Sin(a)
		mstdAddPrism(concrete, mstdVec3{cx, plinthH, cz}, mstdVec3{cx, drumH, cz}, colR, colR*0.92, 8, false, true)
	}
	// Concourse overhang ring slab
	mstdAddEllipseArcBand(concrete, 0, 0, drumRX-0.5, drumRZ-0.5, rxOuter*0.99, rzOuter*0.99,
		drumH-1.2, drumH+0.6, drumH-1.2, drumH+0.6, 0, 2*math.Pi, segs, false)

	// Bright continuous LED fascia ribbon wrapping the upper drum.
	mstdAddEllipseArcBand(light, 0, 0, rxOuter*0.985, rzOuter*0.985, rxOuter*1.005, rzOuter*1.005,
		drumH-0.9, drumH+0.35, drumH-0.9, drumH+0.35, 0, 2*math.Pi, segs, false)

	// Glazed entry lobbies at the 4 cardinal entrances.
	lobbyH := drumH * 0.78
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		lx := (rxOuter * 0.93) * math.Cos(a)
		lz := (rzOuter * 0.93) * math.Sin(a)
		yaw := math.Atan2(math.Cos(a), math.Sin(a))
		lobbyW := math.Min(rxOuter, rzOuter) * 0.28
		lobbyD := math.Min(rxOuter, rzOuter) * 0.14
		// Glass facade volume
		mstdAddBox(glass, lx, plinthH+lobbyH*0.5, lz, lobbyW, lobbyH, lobbyD, yaw)
		// Concrete portal canopy frame
		mstdAddBox(concrete, lx, plinthH+lobbyH+0.6, lz, lobbyW*1.12, 1.2, lobbyD*1.18, yaw)
		// Entry canopy LED strip
		mstdAddBox(light, lx, plinthH+lobbyH+0.05, lz, lobbyW*1.06, 0.45, lobbyD*1.20, yaw)
	}

	// Ribbed geodesic / arched dome roof rising from drumH to H.
	domeRings := 7
	maxPhi := math.Pi * 0.5 * (0.25 + 0.75*cfg.roofCover)
	if cfg.roofCover >= 0.92 {
		maxPhi = math.Pi * 0.5
	}
	domeRise := H - drumH
	shellThick := math.Max(0.7, H*0.025)

	for r := 0; r < domeRings; r++ {
		p0 := maxPhi * float64(r) / float64(domeRings)
		p1 := maxPhi * float64(r+1) / float64(domeRings)
		rx0 := rxOuter * 0.96 * math.Cos(p0)
		rz0 := rzOuter * 0.96 * math.Cos(p0)
		rx1 := rxOuter * 0.96 * math.Cos(p1)
		rz1 := rzOuter * 0.96 * math.Cos(p1)
		y0 := drumH + domeRise*math.Sin(p0)
		y1 := drumH + domeRise*math.Sin(p1)
		if rx1 < 0.3 {
			rx1 = 0.3
		}
		if rz1 < 0.3 {
			rz1 = 0.3
		}
		mstdAddEllipseArcBand(roof, 0, 0, rx1, rz1, rx0, rz0,
			y1-shellThick, y1, y0-shellThick, y0, 0, 2*math.Pi, segs, false)
	}

	// Prominent external geodesic meridian arch ribs.
	ribCount := 12 + (int(rng.Float64()*2) * 2)
	ribR := math.Max(0.45, H*0.018)
	for i := 0; i < ribCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(ribCount)
		ca, sa := math.Cos(a), math.Sin(a)
		for r := 0; r < domeRings; r++ {
			p0 := maxPhi * float64(r) / float64(domeRings)
			p1 := maxPhi * float64(r+1) / float64(domeRings)
			pt0 := mstdVec3{rxOuter * 0.97 * math.Cos(p0) * ca, drumH + domeRise*math.Sin(p0) + ribR*0.4, rzOuter * 0.97 * math.Cos(p0) * sa}
			pt1 := mstdVec3{rxOuter * 0.97 * math.Cos(p1) * ca, drumH + domeRise*math.Sin(p1) + ribR*0.4, rzOuter * 0.97 * math.Cos(p1) * sa}
			mstdAddPrism(concrete, pt0, pt1, ribR, ribR, 6, true, true)
		}
	}

	// Optional perimeter beacon pylons when lightTowers > 0.
	if cfg.lightTowers > 0 {
		mastR := math.Max(0.6, math.Min(rxOuter, rzOuter)*0.012)
		for i := 0; i < cfg.lightTowers; i++ {
			a := math.Pi*0.25 + 2.0*math.Pi*float64(i)/float64(cfg.lightTowers)
			px := (rxOuter * 0.97) * math.Cos(a)
			pz := (rzOuter * 0.97) * math.Sin(a)
			mstdAddPrism(concrete, mstdVec3{px, plinthH, pz}, mstdVec3{px, drumH * 1.18, pz}, mastR, mastR*0.7, 6, false, true)
			mstdAddBox(light, px, drumH*1.20, pz, mastR*2.2, mastR*2.2, mastR*2.2, -a)
		}
	}
}

// mstdBuildSciFi builds a futuristic zero-G hover-sport bowl with levitating holographic scoreboard ring,
// glowing neon sideline barriers, and angled armored canopy fins.
func mstdBuildSciFi(cfg mstdNormalizedOpts, rng *mstdRNG, slots *[mstdSlotCount]*mstdSubmesh) {
	concrete := slots[mstdSlotConcrete]
	roof := slots[mstdSlotRoof]
	seats := slots[mstdSlotSeats]
	turf := slots[mstdSlotTurf]
	deck := slots[mstdSlotSurface]
	light := slots[mstdSlotLight]

	rxOuter := cfg.length * 0.5
	rzOuter := cfg.width * 0.5
	H := cfg.height
	segs := cfg.segments

	plinthH := math.Max(0.7, H*0.03)
	// Armored foundation base.
	mstdAddEllipseSlab(concrete, 0, 0, rxOuter, rzOuter, 0, plinthH, segs)

	// Zero-G hover-sport dark metallic deck + central court core.
	rxBowlIn := rxOuter * 0.54
	rzBowlIn := rzOuter * 0.52
	mstdAddEllipseSlab(deck, 0, 0, rxBowlIn, rzBowlIn, plinthH, plinthH+0.15, segs)
	mstdAddBox(turf, 0, plinthH+0.20, 0, rxBowlIn*1.18, 0.10, rzBowlIn*0.92, 0)

	// Glowing neon sideline barriers wrapping the hover-arena perimeter.
	mstdAddEllipseArcBand(light, 0, 0, rxBowlIn-0.9, rzBowlIn-0.9, rxBowlIn+0.3, rzBowlIn+0.3,
		plinthH+0.15, plinthH+1.65, plinthH+0.15, plinthH+1.65, 0, 2*math.Pi, segs, false)

	// Hover-goal energy portals at +X and -X ends of the deck.
	portalH := math.Max(3.5, H*0.18)
	portalW := rzBowlIn * 0.36
	for _, sign := range []float64{-1, 1} {
		gx := sign * rxBowlIn * 0.72
		mstdAddBox(concrete, gx, plinthH+portalH*0.5, -portalW*0.5, 1.4, portalH, 1.4, 0)
		mstdAddBox(concrete, gx, plinthH+portalH*0.5, portalW*0.5, 1.4, portalH, 1.4, 0)
		mstdAddBox(light, gx, plinthH+portalH, 0, 1.0, 1.0, portalW+1.2, 0)
	}

	// Cantilevered futuristic multi-tier seating bowl.
	rxBowlOut := rxOuter * 0.94
	rzBowlOut := rzOuter * 0.94
	bowlTopH := H * 0.66
	tierRise := (bowlTopH - plinthH - 1.2) / float64(cfg.tiers)

	// Armored outer bulkhead hull.
	mstdAddEllipseArcBand(concrete, 0, 0, rxBowlOut-2.0, rzBowlOut-2.0, rxBowlOut, rzBowlOut,
		plinthH, bowlTopH, plinthH, bowlTopH, 0, 2*math.Pi, segs, false)

	for t := 0; t < cfg.tiers; t++ {
		f0 := float64(t) / float64(cfg.tiers)
		f1 := float64(t+1) / float64(cfg.tiers)
		yBase := plinthH + 1.2 + float64(t)*tierRise
		for s := 0; s < 3; s++ {
			sf0 := f0 + (f1-f0)*float64(s)/3.0
			sf1 := f0 + (f1-f0)*float64(s+1)/3.0
			mstdAddEllipseArcBand(seats, 0, 0,
				rxBowlIn+(rxBowlOut-2.4-rxBowlIn)*sf0, rzBowlIn+(rzBowlOut-2.4-rzBowlIn)*sf0,
				rxBowlIn+(rxBowlOut-2.4-rxBowlIn)*sf1, rzBowlIn+(rzBowlOut-2.4-rzBowlIn)*sf1,
				plinthH, yBase+tierRise*float64(s)/3.0+0.6, plinthH, yBase+tierRise*float64(s+1)/3.0,
				0, 2*math.Pi, segs, false)
		}
		// Neon tier accent ring
		rxNeon := rxBowlIn + (rxBowlOut-2.4-rxBowlIn)*f0
		rzNeon := rzBowlIn + (rzBowlOut-2.4-rzBowlIn)*f0
		mstdAddEllipseArcBand(light, 0, 0, rxNeon-0.4, rzNeon-0.4, rxNeon+0.4, rzNeon+0.4,
			yBase-0.3, yBase+0.25, yBase-0.3, yBase+0.25, 0, 2*math.Pi, segs, false)
	}

	// Angled armored canopy fins sweeping around the rim (scaled by roofCover).
	if cfg.roofCover > 0.02 {
		finCount := segs / 3
		if finCount < 10 {
			finCount = 10
		}
		finSweep := (2.0 * math.Pi / float64(finCount)) * 0.62
		finInRX := rxOuter * (0.94 - 0.42*cfg.roofCover)
		finInRZ := rzOuter * (0.94 - 0.42*cfg.roofCover)
		finTipY := H * (0.76 + 0.18*cfg.roofCover)
		phaseOff := rng.Float64() * 0.12

		for i := 0; i < finCount; i++ {
			a0 := phaseOff + 2.0*math.Pi*float64(i)/float64(finCount)
			a1 := a0 + finSweep
			mstdAddEllipseArcBand(roof, 0, 0, finInRX, finInRZ, rxOuter*1.02, rzOuter*1.02,
				finTipY-1.1, finTipY, bowlTopH-0.5, bowlTopH+1.2, a0, a1, 3, true)
		}
	}

	// Levitating holographic scoreboard ring suspended above center of the arena.
	holoRX := rxBowlIn * 0.44
	holoRZ := rzBowlIn * 0.44
	holoBotY := H * 0.72
	holoTopY := H * 0.86
	mstdAddEllipseArcBand(light, 0, 0, holoRX-0.7, holoRZ-0.7, holoRX+0.7, holoRZ+0.7,
		holoBotY, holoTopY, holoBotY, holoTopY, 0, 2*math.Pi, segs, false)
	// Thin dark structural emitter halo above & below the hologram ring
	mstdAddEllipseArcBand(concrete, 0, 0, holoRX-1.0, holoRZ-1.0, holoRX+1.0, holoRZ+1.0,
		holoTopY, holoTopY+0.8, holoTopY, holoTopY+0.8, 0, 2*math.Pi, segs, false)
	mstdAddEllipseArcBand(concrete, 0, 0, holoRX-1.0, holoRZ-1.0, holoRX+1.0, holoRZ+1.0,
		holoBotY-0.8, holoBotY, holoBotY-0.8, holoBotY, 0, 2*math.Pi, segs, false)

	// Angled energy/floodlight emitter pylons around the rim.
	if cfg.lightTowers > 0 {
		mastR := math.Max(0.85, math.Min(rxOuter, rzOuter)*0.018)
		for i := 0; i < cfg.lightTowers; i++ {
			a := math.Pi*0.25 + 2.0*math.Pi*float64(i)/float64(cfg.lightTowers)
			ca, sa := math.Cos(a), math.Sin(a)
			pBase := mstdVec3{rxOuter * 0.96 * ca, plinthH, rzOuter * 0.96 * sa}
			pTop := mstdVec3{rxOuter * 0.84 * ca, H, rzOuter * 0.84 * sa}
			mstdAddPrism(concrete, pBase, pTop, mastR*1.3, mastR*0.65, 6, true, true)
			// Glowing emitter tip
			pTip := mstdVec3{rxOuter * 0.81 * ca, H - mastR*1.6, rzOuter * 0.81 * sa}
			mstdAddPrism(light, pTop, pTip, mastR*0.9, mastR*0.5, 6, true, true)
		}
	}
}

func mstdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mstdRNG struct {
	state uint64
}

func mstdNewRNG(seed int64) *mstdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mstdRNG{state: s}
}

func (r *mstdRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mstdRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mstdCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mstdCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mstdCleanZero(v[0]), mstdCleanZero(v[1]), mstdCleanZero(v[2])}
}

func mstdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mstdParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mstdSRGBToLinear(float64(r) / 255.0),
		mstdSRGBToLinear(float64(g) / 255.0),
		mstdSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mstdSRGBToLinear(c float64) float64 {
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

func mstdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshstadium-*.tmp")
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
