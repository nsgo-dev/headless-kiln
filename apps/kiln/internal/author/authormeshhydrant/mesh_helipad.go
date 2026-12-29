package authormeshhydrant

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
	mhlpDefaultPreset       = "rooftop"
	mhlpDefaultRadius       = 7.5
	mhlpDefaultDeckHeight   = 1.8
	mhlpDefaultLightCount   = 8
	mhlpDefaultWindsock     = true
	mhlpDefaultSafetyNet    = true
	mhlpDefaultSegments     = 24
	mhlpDefaultSeed         = int64(1)
	mhlpDefaultDeckColor    = "#4c5259"
	mhlpDefaultMarkingColor = "#e6b81c"
	mhlpDefaultSteelColor   = "#606a73"
	mhlpDefaultLightColor   = "#28e070"

	mhlpMinSegments   = 6
	mhlpMaxSegments   = 64
	mhlpMinLightCount = 0
	mhlpMaxLightCount = 64
)

// MeshHelipadOptions configures BuildMeshHelipad and WriteMeshHelipadGLB.
type MeshHelipadOptions struct {
	Preset       string
	Radius       float64
	DeckHeight   float64
	LightCount   int
	Windsock     bool
	SafetyNet    bool
	Segments     int
	Seed         int64
	DeckColor    string
	MarkingColor string
	SteelColor   string
	LightColor   string
}

// DefaultMeshHelipadOptions returns the default procedural helipad generator options.
func DefaultMeshHelipadOptions() MeshHelipadOptions {
	return MeshHelipadOptions{
		Preset:       mhlpDefaultPreset,
		Radius:       mhlpDefaultRadius,
		DeckHeight:   mhlpDefaultDeckHeight,
		LightCount:   mhlpDefaultLightCount,
		Windsock:     mhlpDefaultWindsock,
		SafetyNet:    mhlpDefaultSafetyNet,
		Segments:     mhlpDefaultSegments,
		Seed:         mhlpDefaultSeed,
		DeckColor:    mhlpDefaultDeckColor,
		MarkingColor: mhlpDefaultMarkingColor,
		SteelColor:   mhlpDefaultSteelColor,
		LightColor:   mhlpDefaultLightColor,
	}
}

// MeshHelipadReport summarizes a BuildMeshHelipad or WriteMeshHelipadGLB run.
type MeshHelipadReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Radius     float64    `json:"radius"`
	DeckHeight float64    `json:"deckHeight"`
	LightCount int        `json:"lightCount"`
	Windsock   bool       `json:"windsock"`
	SafetyNet  bool       `json:"safetyNet"`
	Segments   int        `json:"segments"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mhlpNormalizedOpts struct {
	preset       string
	radius       float64
	deckHeight   float64
	lightCount   int
	windsock     bool
	safetyNet    bool
	segments     int
	seed         int64
	deckColor    [3]float64
	markingColor [3]float64
	steelColor   [3]float64
	lightColor   [3]float64
}

func mhlpNormalizeOptions(opts MeshHelipadOptions) (mhlpNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mhlpDefaultPreset
	}
	switch preset {
	case "rooftop", "offshore", "hospital", "military", "scifi":
	default:
		return mhlpNormalizedOpts{}, fmt.Errorf("gen mesh helipad: unsupported preset %q (want rooftop, offshore, hospital, military, or scifi)", opts.Preset)
	}

	if !mhlpIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mhlpNormalizedOpts{}, fmt.Errorf("gen mesh helipad: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mhlpIsFinite(opts.DeckHeight) || opts.DeckHeight <= 0 {
		return mhlpNormalizedOpts{}, fmt.Errorf("gen mesh helipad: deck-height must be finite and > 0, got %v", opts.DeckHeight)
	}
	if opts.LightCount < mhlpMinLightCount || opts.LightCount > mhlpMaxLightCount {
		return mhlpNormalizedOpts{}, fmt.Errorf("gen mesh helipad: light-count must be in [%d, %d], got %d", mhlpMinLightCount, mhlpMaxLightCount, opts.LightCount)
	}
	if opts.Segments < mhlpMinSegments || opts.Segments > mhlpMaxSegments {
		return mhlpNormalizedOpts{}, fmt.Errorf("gen mesh helipad: segments must be in [%d, %d], got %d", mhlpMinSegments, mhlpMaxSegments, opts.Segments)
	}

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		val := strings.TrimSpace(raw)
		if val == "" {
			val = def
		}
		c, err := mhlpParseHexRGBLinear(val)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	deckColor, err := parseOrDefault(opts.DeckColor, mhlpDefaultDeckColor, "deck-color")
	if err != nil {
		return mhlpNormalizedOpts{}, err
	}
	markingColor, err := parseOrDefault(opts.MarkingColor, mhlpDefaultMarkingColor, "marking-color")
	if err != nil {
		return mhlpNormalizedOpts{}, err
	}
	steelColor, err := parseOrDefault(opts.SteelColor, mhlpDefaultSteelColor, "steel-color")
	if err != nil {
		return mhlpNormalizedOpts{}, err
	}
	lightColor, err := parseOrDefault(opts.LightColor, mhlpDefaultLightColor, "light-color")
	if err != nil {
		return mhlpNormalizedOpts{}, err
	}

	return mhlpNormalizedOpts{
		preset:       preset,
		radius:       opts.Radius,
		deckHeight:   opts.DeckHeight,
		lightCount:   opts.LightCount,
		windsock:     opts.Windsock,
		safetyNet:    opts.SafetyNet,
		segments:     opts.Segments,
		seed:         opts.Seed,
		deckColor:    deckColor,
		markingColor: markingColor,
		steelColor:   steelColor,
		lightColor:   lightColor,
	}, nil
}

// BuildMeshHelipad constructs a deterministic procedural helipad environment GLB model.
func BuildMeshHelipad(opts MeshHelipadOptions) (*scenemodel.Built, MeshHelipadReport, error) {
	cfg, err := mhlpNormalizeOptions(opts)
	if err != nil {
		return nil, MeshHelipadReport{}, err
	}

	deck := &mhlpSubmesh{}
	marking := &mhlpSubmesh{}
	steel := &mhlpSubmesh{}
	light := &mhlpSubmesh{}
	rng := mhlpNewRNG(cfg.seed)

	switch cfg.preset {
	case "rooftop":
		mhlpBuildRooftop(cfg, rng, deck, marking, steel, light)
	case "offshore":
		mhlpBuildOffshore(cfg, rng, deck, marking, steel, light)
	case "hospital":
		mhlpBuildHospital(cfg, rng, deck, marking, steel, light)
	case "military":
		mhlpBuildMilitary(cfg, rng, deck, marking, steel, light)
	case "scifi":
		mhlpBuildScifi(cfg, rng, deck, marking, steel, light)
	}

	deckRough, deckMetal := float32(0.84), float32(0.08)
	markRough, markMetal := float32(0.58), float32(0.04)
	steelRough, steelMetal := float32(0.42), float32(0.78)
	lightRough, lightMetal := float32(0.18), float32(0.10)
	emissiveGain := float32(1.4)

	switch cfg.preset {
	case "offshore":
		deckRough, deckMetal = 0.62, 0.55
		steelRough, steelMetal = 0.46, 0.72
	case "hospital":
		deckRough, deckMetal = 0.88, 0.04
		markRough, markMetal = 0.52, 0.02
	case "military":
		deckRough, deckMetal = 0.86, 0.22
		steelRough, steelMetal = 0.54, 0.62
		emissiveGain = 1.25
	case "scifi":
		deckRough, deckMetal = 0.36, 0.72
		markRough, markMetal = 0.28, 0.35
		steelRough, steelMetal = 0.30, 0.86
		emissiveGain = 2.0
	}

	deckMat := scenemodel.Material{
		Name: "helipad_deck",
		BaseColor: math3d.Vec4{
			X: float32(cfg.deckColor[0]),
			Y: float32(cfg.deckColor[1]),
			Z: float32(cfg.deckColor[2]),
			W: 1.0,
		},
		Roughness: deckRough,
		Metallic:  deckMetal,
	}
	markingMat := scenemodel.Material{
		Name: "helipad_marking",
		BaseColor: math3d.Vec4{
			X: float32(cfg.markingColor[0]),
			Y: float32(cfg.markingColor[1]),
			Z: float32(cfg.markingColor[2]),
			W: 1.0,
		},
		Roughness: markRough,
		Metallic:  markMetal,
	}
	steelMat := scenemodel.Material{
		Name: "helipad_steel",
		BaseColor: math3d.Vec4{
			X: float32(cfg.steelColor[0]),
			Y: float32(cfg.steelColor[1]),
			Z: float32(cfg.steelColor[2]),
			W: 1.0,
		},
		Roughness: steelRough,
		Metallic:  steelMetal,
	}
	lightMat := scenemodel.Material{
		Name: "helipad_light",
		BaseColor: math3d.Vec4{
			X: float32(cfg.lightColor[0]),
			Y: float32(cfg.lightColor[1]),
			Z: float32(cfg.lightColor[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(cfg.lightColor[0]) * emissiveGain,
			Y: float32(cfg.lightColor[1]) * emissiveGain,
			Z: float32(cfg.lightColor[2]) * emissiveGain,
		},
		Roughness: lightRough,
		Metallic:  lightMetal,
	}

	type mhlpPartSpec struct {
		sub *mhlpSubmesh
		mat scenemodel.Material
	}
	specs := []mhlpPartSpec{
		{deck, deckMat},
		{marking, markingMat},
		{steel, steelMat},
		{light, lightMat},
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
	node := scene3d.NewNode("helipad")
	if err := root.AddChild(node); err != nil {
		return nil, MeshHelipadReport{}, fmt.Errorf("gen mesh helipad: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"helipad": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "helipad",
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

	rep := MeshHelipadReport{
		Preset:     cfg.preset,
		Radius:     cfg.radius,
		DeckHeight: cfg.deckHeight,
		LightCount: cfg.lightCount,
		Windsock:   cfg.windsock,
		SafetyNet:  cfg.safetyNet,
		Segments:   cfg.segments,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mhlpCleanVec3(bMin),
		BoundsMax:  mhlpCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshHelipadGLB generates a procedural helipad environment model and writes it atomically to outPath.
func WriteMeshHelipadGLB(outPath string, opts MeshHelipadOptions) (MeshHelipadReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHelipadReport{}, errors.New("gen mesh helipad: output path is required")
	}

	built, rep, err := BuildMeshHelipad(opts)
	if err != nil {
		return MeshHelipadReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHelipadReport{}, fmt.Errorf("gen mesh helipad: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHelipadReport{}, fmt.Errorf("gen mesh helipad: mkdir: %w", err)
	}
	if err := mhlpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHelipadReport{}, fmt.Errorf("gen mesh helipad: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mhlpSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mhlpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhlpSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mhlpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhlpSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mhlpSubmesh) AddQuad(a, b, c, d mhlpVec3, n mhlpVec3, u0, v0, u1, v1 float64) {
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mhlpVec3 struct {
	x, y, z float64
}

func mhlpAdd(a, b mhlpVec3) mhlpVec3 { return mhlpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mhlpSub(a, b mhlpVec3) mhlpVec3 { return mhlpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mhlpScale(a mhlpVec3, s float64) mhlpVec3 { return mhlpVec3{a.x * s, a.y * s, a.z * s} }

func mhlpCross(a, b mhlpVec3) mhlpVec3 {
	return mhlpVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mhlpUnit(a mhlpVec3) mhlpVec3 {
	nx, ny, nz := mhlpNormalize3(a.x, a.y, a.z)
	return mhlpVec3{nx, ny, nz}
}

func mhlpOrthoBasis(axis mhlpVec3) (mhlpVec3, mhlpVec3, mhlpVec3) {
	w := mhlpUnit(axis)
	ref := mhlpVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mhlpVec3{1, 0, 0}
	}
	u := mhlpUnit(mhlpCross(ref, w))
	v := mhlpUnit(mhlpCross(w, u))
	return u, v, w
}

// mhlpAddOrientedBox adds a solid box centered at center with right-handed orthonormal frame (u, v, w)
// and half-extents (hu, hv, hw).
func mhlpAddOrientedBox(m *mhlpSubmesh, center, u, v, w mhlpVec3, hu, hv, hw float64) {
	if hu <= 1e-8 || hv <= 1e-8 || hw <= 1e-8 {
		return
	}
	u = mhlpUnit(u)
	v = mhlpUnit(v)
	w = mhlpUnit(mhlpCross(u, v))
	v = mhlpUnit(mhlpCross(w, u))

	pt := func(su, sv, sw float64) mhlpVec3 {
		return mhlpAdd(center, mhlpAdd(mhlpScale(u, su*hu), mhlpAdd(mhlpScale(v, sv*hv), mhlpScale(w, sw*hw))))
	}

	// +u
	m.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u, 0, 0, 1, 1)
	// -u
	m.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mhlpScale(u, -1), 0, 0, 1, 1)
	// +v
	m.AddQuad(pt(-1, 1, -1), pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), v, 0, 0, 1, 1)
	// -v
	m.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mhlpScale(v, -1), 0, 0, 1, 1)
	// +w
	m.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w, 0, 0, 1, 1)
	// -w
	m.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mhlpScale(w, -1), 0, 0, 1, 1)
}

// mhlpAddBox adds an axis-aligned box with min corner (x0,y0,z0) and max corner (x1,y1,z1).
func mhlpAddBox(m *mhlpSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	c := mhlpVec3{0.5 * (x0 + x1), 0.5 * (y0 + y1), 0.5 * (z0 + z1)}
	mhlpAddOrientedBox(m, c, mhlpVec3{1, 0, 0}, mhlpVec3{0, 1, 0}, mhlpVec3{0, 0, 1}, 0.5*(x1-x0), 0.5*(y1-y0), 0.5*(z1-z0))
}

// mhlpAddBoxYaw adds a box centered at center rotated around Y by yaw radians.
func mhlpAddBoxYaw(m *mhlpSubmesh, center mhlpVec3, hx, hy, hz, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	u := mhlpVec3{c, 0, -s}
	v := mhlpVec3{0, 1, 0}
	w := mhlpVec3{s, 0, c}
	mhlpAddOrientedBox(m, center, u, v, w, hx, hy, hz)
}

// mhlpAddBeam connects p0 to p1 with a rectangular cross-section beam of width wBeam and height hBeam.
func mhlpAddBeam(m *mhlpSubmesh, p0, p1 mhlpVec3, wBeam, hBeam float64) {
	diff := mhlpSub(p1, p0)
	length := math.Sqrt(diff.x*diff.x + diff.y*diff.y + diff.z*diff.z)
	if length < 1e-6 || wBeam <= 0 || hBeam <= 0 {
		return
	}
	u, v, w := mhlpOrthoBasis(diff)
	center := mhlpScale(mhlpAdd(p0, p1), 0.5)
	mhlpAddOrientedBox(m, center, u, v, w, 0.5*wBeam, 0.5*hBeam, 0.5*length)
}

// mhlpAddCylinderOriented builds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mhlpAddCylinderOriented(m *mhlpSubmesh, p0, p1 mhlpVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mhlpSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mhlpOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mhlpVec3, rad, angle float64) mhlpVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mhlpAdd(base, mhlpAdd(mhlpScale(uAxis, rad*c), mhlpScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mhlpVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mhlpAdd(mhlpScale(uAxis, c), mhlpScale(vAxis, s))
		return mhlpUnit(mhlpAdd(mhlpScale(radDir, nr), mhlpScale(wAxis, nw)))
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
		nStart := mhlpScale(wAxis, -1)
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

// mhlpAddAnnulus builds a horizontal extruded polygonal ring between y0 and y1 with radii rIn..rOut.
func mhlpAddAnnulus(m *mhlpSubmesh, y0, y1, rIn, rOut float64, sides int, rotOffset float64) {
	if sides < 3 || rOut <= rIn || y1 <= y0 {
		return
	}
	mhlpAddAnnulusArc(m, y0, y1, rIn, rOut, sides, rotOffset, rotOffset+2.0*math.Pi, false)
}

// mhlpAddAnnulusArc builds a horizontal extruded ring arc from startAngle to endAngle.
func mhlpAddAnnulusArc(m *mhlpSubmesh, y0, y1, rIn, rOut float64, segs int, startAngle, endAngle float64, capEnds bool) {
	if segs < 1 || rOut <= rIn || y1 <= y0 {
		return
	}
	span := endAngle - startAngle
	if math.Abs(span) < 1e-6 {
		return
	}
	nUp := mhlpVec3{0, 1, 0}
	nDown := mhlpVec3{0, -1, 0}

	for i := 0; i < segs; i++ {
		t0 := startAngle + span*float64(i)/float64(segs)
		t1 := startAngle + span*float64(i+1)/float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		in0Top := mhlpVec3{rIn * c0, y1, rIn * s0}
		in1Top := mhlpVec3{rIn * c1, y1, rIn * s1}
		out0Top := mhlpVec3{rOut * c0, y1, rOut * s0}
		out1Top := mhlpVec3{rOut * c1, y1, rOut * s1}

		in0Bot := mhlpVec3{rIn * c0, y0, rIn * s0}
		in1Bot := mhlpVec3{rIn * c1, y0, rIn * s1}
		out0Bot := mhlpVec3{rOut * c0, y0, rOut * s0}
		out1Bot := mhlpVec3{rOut * c1, y0, rOut * s1}

		// Top face (+Y): CCW viewed from +Y
		m.AddQuad(out0Top, in0Top, in1Top, out1Top, nUp, u1, 0, u0, 1)
		// Bottom face (-Y)
		m.AddQuad(in0Bot, in1Bot, out1Bot, out0Bot, nDown, u0, 0, u1, 1)

		// Outer side (outward radial)
		tm := 0.5 * (t0 + t1)
		nOut := mhlpVec3{math.Cos(tm), 0, math.Sin(tm)}
		m.AddQuad(out0Bot, out1Bot, out1Top, out0Top, nOut, u0, 0, u1, 1)

		// Inner side (inward radial)
		nIn := mhlpVec3{-math.Cos(tm), 0, -math.Sin(tm)}
		m.AddQuad(in0Bot, in1Bot, in1Top, in0Top, nIn, u1, 0, u0, 1)
	}

	if capEnds {
		cs, ss := math.Cos(startAngle), math.Sin(startAngle)
		ns := mhlpVec3{ss, 0, -cs}
		m.AddQuad(
			mhlpVec3{rOut * cs, y0, rOut * ss},
			mhlpVec3{rIn * cs, y0, rIn * ss},
			mhlpVec3{rIn * cs, y1, rIn * ss},
			mhlpVec3{rOut * cs, y1, rOut * ss},
			ns, 1, 0, 0, 1,
		)
		ce, se := math.Cos(endAngle), math.Sin(endAngle)
		ne := mhlpVec3{-se, 0, ce}
		m.AddQuad(
			mhlpVec3{rIn * ce, y0, rIn * se},
			mhlpVec3{rOut * ce, y0, rOut * se},
			mhlpVec3{rOut * ce, y1, rOut * se},
			mhlpVec3{rIn * ce, y1, rIn * se},
			ne, 1, 0, 0, 1,
		)
	}
}

// mhlpAddHMarking adds a crisp raised painted "H" emblem centered at (0, yTop, 0).
func mhlpAddHMarking(m *mhlpSubmesh, yBottom, yTop, size, yaw float64) {
	halfH := 0.5 * size
	halfW := 0.36 * size
	barT := 0.13 * size
	cy := 0.5 * (yBottom + yTop)
	hy := 0.5 * (yTop - yBottom)
	c, s := math.Cos(yaw), math.Sin(yaw)

	place := func(lx, lz, hx, hz float64) {
		wx := lx*c + lz*s
		wz := -lx*s + lz*c
		mhlpAddBoxYaw(m, mhlpVec3{wx, cy, wz}, hx, hy, hz, yaw)
	}

	// Left and right vertical stems.
	stemOffset := halfW - 0.5*barT
	place(-stemOffset, 0, 0.5*barT, halfH)
	place(stemOffset, 0, 0.5*barT, halfH)
	// Horizontal crossbar strictly between the two stems (no overlap).
	crossHalfW := stemOffset - 0.5*barT
	if crossHalfW > 1e-4 {
		place(0, 0, crossHalfW, 0.5*barT)
	}
}

// mhlpAddCrossMarking adds a non-overlapping raised medical cross emblem.
func mhlpAddCrossMarking(m *mhlpSubmesh, yBottom, yTop, armHalfLen, armHalfWidth, yaw float64) {
	cy := 0.5 * (yBottom + yTop)
	hy := 0.5 * (yTop - yBottom)
	c, s := math.Cos(yaw), math.Sin(yaw)

	place := func(lx, lz, hx, hz float64) {
		wx := lx*c + lz*s
		wz := -lx*s + lz*c
		mhlpAddBoxYaw(m, mhlpVec3{wx, cy, wz}, hx, hy, hz, yaw)
	}

	// Center square + 4 distinct arms to avoid coplanar overlap.
	place(0, 0, armHalfWidth, armHalfWidth)
	ext := 0.5 * (armHalfLen - armHalfWidth)
	mid := armHalfWidth + ext
	if ext > 1e-4 {
		place(mid, 0, ext, armHalfWidth)
		place(-mid, 0, ext, armHalfWidth)
		place(0, mid, armHalfWidth, ext)
		place(0, -mid, armHalfWidth, ext)
	}
}

// mhlpAddPerimeterLights places low-profile helipad perimeter beacon lights around a polygon or circle.
func mhlpAddPerimeterLights(steel, light *mhlpSubmesh, deckY, ringR float64, count, segs int, rotOffset float64, stalked bool) {
	if count <= 0 {
		return
	}
	lampSegs := segs / 2
	if lampSegs < 6 {
		lampSegs = 6
	}
	if lampSegs > 16 {
		lampSegs = 16
	}
	baseR := math.Max(0.11, math.Min(0.22, ringR*0.025))
	for i := 0; i < count; i++ {
		a := rotOffset + 2.0*math.Pi*float64(i)/float64(count)
		lx := ringR * math.Cos(a)
		lz := ringR * math.Sin(a)
		yBase := deckY
		if stalked {
			// Short tripod/post mount for tactical LZ.
			mhlpAddCylinderOriented(steel, mhlpVec3{lx, deckY, lz}, mhlpVec3{lx, deckY + 0.24, lz}, baseR*0.35, baseR*0.28, 6, a, true, true, true)
			yBase = deckY + 0.24
		}
		// Metallic housing collar.
		mhlpAddCylinderOriented(steel, mhlpVec3{lx, yBase, lz}, mhlpVec3{lx, yBase + 0.09, lz}, baseR, baseR*0.88, lampSegs, a, false, true, true)
		// Emissive glass dome.
		mhlpAddCylinderOriented(light, mhlpVec3{lx, yBase + 0.085, lz}, mhlpVec3{lx, yBase + 0.19, lz}, baseR*0.72, baseR*0.58, lampSegs, a, false, true, true)
		mhlpAddCylinderOriented(light, mhlpVec3{lx, yBase + 0.19, lz}, mhlpVec3{lx, yBase + 0.24, lz}, baseR*0.58, baseR*0.18, lampSegs, a, false, false, true)
	}
}

// mhlpAddWindsock builds a galvanized steel windsock mast with tapered fabric cone oriented along windYaw.
func mhlpAddWindsock(steel, light *mhlpSubmesh, base mhlpVec3, poleH, windYaw float64, segs int) {
	poleSegs := segs / 2
	if poleSegs < 6 {
		poleSegs = 6
	}
	if poleSegs > 16 {
		poleSegs = 16
	}
	top := mhlpVec3{base.x, base.y + poleH, base.z}
	// Base flange and tapered steel pole.
	mhlpAddCylinderOriented(steel, base, mhlpVec3{base.x, base.y + 0.08, base.z}, 0.22, 0.20, 8, 0, true, true, true)
	mhlpAddCylinderOriented(steel, mhlpVec3{base.x, base.y + 0.08, base.z}, top, 0.075, 0.045, poleSegs, 0, false, true, true)

	// Obstruction cap beacon on top of mast.
	mhlpAddCylinderOriented(light, top, mhlpVec3{top.x, top.y + 0.14, top.z}, 0.065, 0.04, poleSegs, 0, false, true, true)

	// Swivel arm and throat hoop.
	dir := mhlpVec3{math.Cos(windYaw), 0, math.Sin(windYaw)}
	swivelY := top.y - 0.22
	armStart := mhlpVec3{base.x, swivelY, base.z}
	armEnd := mhlpAdd(armStart, mhlpScale(dir, 0.36))
	mhlpAddCylinderOriented(steel, armStart, armEnd, 0.025, 0.025, 6, 0, false, true, true)

	// Tapered windsock cone in 4 drooped segments (high-visibility emissive/orange-lit indicator).
	sockLen := 1.45
	pCur := armEnd
	rCur := 0.22
	for i := 0; i < 4; i++ {
		t1 := float64(i+1) / 4.0
		segLen := sockLen / 4.0
		droop := -0.05 - 0.12*t1
		step := mhlpAdd(mhlpScale(dir, segLen), mhlpVec3{0, droop * segLen, 0})
		pNext := mhlpAdd(pCur, step)
		rNext := 0.22 * (1.0 - 0.62*t1)
		target := light
		if i%2 == 1 {
			target = steel
		}
		mhlpAddCylinderOriented(target, pCur, pNext, rCur, rNext, poleSegs, 0, false, i == 0, i == 3)
		pCur = pNext
		rCur = rNext
	}
}

// mhlpAddSafetyNetEdge adds an angled outward safety net frame and grid mesh along edge p0->p1.
func mhlpAddSafetyNetEdge(steel *mhlpSubmesh, p0, p1 mhlpVec3, outDir mhlpVec3, netWidth, tiltRise float64) {
	out := mhlpUnit(mhlpVec3{outDir.x, 0, outDir.z})
	offset := mhlpAdd(mhlpScale(out, netWidth), mhlpVec3{0, tiltRise, 0})
	q0 := mhlpAdd(p0, offset)
	q1 := mhlpAdd(p1, offset)

	// Perimeter frame rails.
	mhlpAddBeam(steel, p0, q0, 0.065, 0.065)
	mhlpAddBeam(steel, p1, q1, 0.065, 0.065)
	mhlpAddBeam(steel, q0, q1, 0.07, 0.07)

	// Longitudinal tension cables/bars.
	for _, f := range []float64{0.33, 0.67} {
		a := mhlpAdd(p0, mhlpScale(offset, f))
		b := mhlpAdd(p1, mhlpScale(offset, f))
		mhlpAddBeam(steel, a, b, 0.025, 0.025)
	}
	// Cross ribs.
	ribs := 4
	for r := 1; r < ribs; r++ {
		f := float64(r) / float64(ribs)
		a := mhlpAdd(p0, mhlpScale(mhlpSub(p1, p0), f))
		b := mhlpAdd(q0, mhlpScale(mhlpSub(q1, q0), f))
		mhlpAddBeam(steel, a, b, 0.025, 0.025)
	}
}

// mhlpAddAccessStairs builds a grounded steel stairwell descending from topEdge outward along outDir to Y = 0.
func mhlpAddAccessStairs(steel *mhlpSubmesh, topCenter, outDir mhlpVec3, width, deckH float64) {
	if deckH <= 0.15 {
		return
	}
	out := mhlpUnit(mhlpVec3{outDir.x, 0, outDir.z})
	right := mhlpUnit(mhlpCross(mhlpVec3{0, 1, 0}, out))

	runLen := math.Max(1.2, deckH*1.35)
	steps := int(math.Round(deckH / 0.22))
	if steps < 3 {
		steps = 3
	}
	if steps > 18 {
		steps = 18
	}

	// Small top landing platform.
	landLen := 0.85
	landStart := topCenter
	landEnd := mhlpAdd(topCenter, mhlpScale(out, landLen))
	landMid := mhlpScale(mhlpAdd(landStart, landEnd), 0.5)
	mhlpAddOrientedBox(steel, mhlpVec3{landMid.x, deckH - 0.06, landMid.z}, right, mhlpVec3{0, 1, 0}, out, 0.5*width, 0.06, 0.5*landLen)

	// Side stringers from landing end to ground.
	botCenter := mhlpAdd(landEnd, mhlpScale(out, runLen))
	botCenter.y = 0
	for _, side := range []float64{-0.5 * width, 0.5 * width} {
		off := mhlpScale(right, side)
		sTop := mhlpAdd(mhlpVec3{landEnd.x, deckH - 0.06, landEnd.z}, off)
		sBot := mhlpAdd(mhlpVec3{botCenter.x, 0.10, botCenter.z}, off)
		mhlpAddBeam(steel, sTop, sBot, 0.08, 0.16)

		// Ground anchor pad.
		foot := mhlpAdd(botCenter, off)
		mhlpAddOrientedBox(steel, mhlpVec3{foot.x, 0.04, foot.z}, right, mhlpVec3{0, 1, 0}, out, 0.12, 0.04, 0.16)

		// Handrails along landing + stair slope.
		hrDeck := mhlpAdd(mhlpVec3{landStart.x, deckH + 0.95, landStart.z}, off)
		hrLand := mhlpAdd(mhlpVec3{landEnd.x, deckH + 0.95, landEnd.z}, off)
		hrBot := mhlpAdd(mhlpVec3{botCenter.x, 0.95, botCenter.z}, off)
		mhlpAddBeam(steel, hrDeck, hrLand, 0.045, 0.045)
		mhlpAddBeam(steel, hrLand, hrBot, 0.045, 0.045)
		// Handrail posts.
		mhlpAddBeam(steel, mhlpAdd(mhlpVec3{landStart.x, deckH, landStart.z}, off), hrDeck, 0.045, 0.045)
		mhlpAddBeam(steel, mhlpAdd(mhlpVec3{landEnd.x, deckH, landEnd.z}, off), hrLand, 0.045, 0.045)
		mhlpAddBeam(steel, mhlpAdd(botCenter, off), hrBot, 0.045, 0.045)
	}

	// Individual stair treads.
	treadDepth := (runLen / float64(steps)) * 0.92
	for i := 0; i < steps; i++ {
		f := (float64(i) + 0.5) / float64(steps)
		ty := deckH * (1.0 - f)
		tc := mhlpAdd(landEnd, mhlpScale(out, runLen*f))
		mhlpAddOrientedBox(steel, mhlpVec3{tc.x, ty, tc.z}, right, mhlpVec3{0, 1, 0}, out, 0.48*width, 0.025, 0.5*treadDepth)
	}
}

// mhlpBuildRooftop builds an elevated octagonal steel-truss rooftop helipad deck with crisp raised
// painted "H" marking & aiming circle, angled perimeter safety net frame, perimeter beacon lights,
// access stairwell, and windsock pole.
func mhlpBuildRooftop(cfg mhlpNormalizedOpts, rng *mhlpRNG, deck, marking, steel, light *mhlpSubmesh) {
	R := cfg.radius
	H := cfg.deckHeight
	deckThick := math.Min(0.32, math.Max(0.16, H*0.18))
	deckBot := math.Max(0.0, H-deckThick)
	rot := math.Pi / 8.0
	windYaw := rng.Float64() * 2.0 * math.Pi

	// Octagonal landing deck slab + subtle beveled rim.
	mhlpAddCylinderOriented(deck, mhlpVec3{0, deckBot, 0}, mhlpVec3{0, H, 0}, R, R, 8, rot, true, true, true)
	mhlpAddAnnulus(steel, deckBot-0.06, H+0.03, R*0.955, R*1.008, 8, rot)

	// Steel truss under-structure grounded at Y = 0.
	ringR := R * 0.78
	colR := math.Max(0.14, R*0.025)
	if deckBot > 0.08 {
		// Central hub column + 8 perimeter support columns with baseplates.
		mhlpAddCylinderOriented(steel, mhlpVec3{0, 0, 0}, mhlpVec3{0, 0.08, 0}, colR*2.4, colR*2.2, 8, rot, true, true, true)
		mhlpAddCylinderOriented(steel, mhlpVec3{0, 0.08, 0}, mhlpVec3{0, deckBot, 0}, colR*1.45, colR*1.45, 8, rot, true, true, true)

		colPts := make([]mhlpVec3, 8)
		for i := 0; i < 8; i++ {
			a := rot + 2.0*math.Pi*float64(i)/8.0
			cx, cz := ringR*math.Cos(a), ringR*math.Sin(a)
			colPts[i] = mhlpVec3{cx, 0, cz}
			mhlpAddCylinderOriented(steel, mhlpVec3{cx, 0, cz}, mhlpVec3{cx, 0.08, cz}, colR*1.85, colR*1.75, 6, a, true, true, true)
			mhlpAddCylinderOriented(steel, mhlpVec3{cx, 0.08, cz}, mhlpVec3{cx, deckBot, cz}, colR, colR, 8, a, false, true, true)
			// Radial girder beam under deck.
			mhlpAddBeam(steel, mhlpVec3{0, deckBot - 0.14, 0}, mhlpVec3{R * 0.94 * math.Cos(a), deckBot - 0.14, R * 0.94 * math.Sin(a)}, 0.18, 0.22)
		}
		// Perimeter ring girder and X-bracing between columns.
		for i := 0; i < 8; i++ {
			j := (i + 1) % 8
			p0Top := mhlpVec3{colPts[i].x, deckBot - 0.14, colPts[i].z}
			p1Top := mhlpVec3{colPts[j].x, deckBot - 0.14, colPts[j].z}
			p0Bot := mhlpVec3{colPts[i].x, 0.18, colPts[i].z}
			p1Bot := mhlpVec3{colPts[j].x, 0.18, colPts[j].z}
			mhlpAddBeam(steel, p0Top, p1Top, 0.16, 0.22)
			if deckBot > 0.65 {
				mhlpAddBeam(steel, p0Bot, p1Top, 0.08, 0.08)
				mhlpAddBeam(steel, p1Bot, p0Top, 0.08, 0.08)
			}
		}
	}

	// Raised aiming circle, octagonal border, and crisp "H" marking.
	ringSegs := cfg.segments
	if ringSegs < 16 {
		ringSegs = 16
	}
	mhlpAddAnnulus(marking, H-0.002, H+0.016, R*0.66, R*0.74, ringSegs, 0)
	mhlpAddAnnulus(marking, H-0.002, H+0.014, R*0.89, R*0.935, 8, rot)
	mhlpAddHMarking(marking, H-0.002, H+0.018, R*0.72, 0)

	// Angled perimeter safety net frames around 7 of 8 edges (edge 0 open for access stairwell).
	stairEdge := 0
	verts := make([]mhlpVec3, 8)
	for i := 0; i < 8; i++ {
		a := rot + 2.0*math.Pi*float64(i)/8.0
		verts[i] = mhlpVec3{R * math.Cos(a), H - 0.04, R * math.Sin(a)}
	}
	if cfg.safetyNet {
		netW := math.Max(1.1, R*0.17)
		for i := 0; i < 8; i++ {
			if i == stairEdge {
				continue
			}
			j := (i + 1) % 8
			mid := mhlpScale(mhlpAdd(verts[i], verts[j]), 0.5)
			mhlpAddSafetyNetEdge(steel, verts[i], verts[j], mid, netW, netW*0.20)
		}
	}

	// Access stairwell descending from stairEdge to Y = 0.
	s0, s1 := verts[stairEdge], verts[(stairEdge+1)%8]
	stairTop := mhlpScale(mhlpAdd(s0, s1), 0.5)
	stairTop.y = H
	stairOut := mhlpUnit(mhlpVec3{stairTop.x, 0, stairTop.z})
	mhlpAddAccessStairs(steel, stairTop, stairOut, math.Min(1.6, R*0.26), H)

	// Perimeter beacon lights.
	mhlpAddPerimeterLights(steel, light, H, R*0.92, cfg.lightCount, cfg.segments, rot+rng.Float64()*0.05, false)

	// Windsock mast on an outrigger bracket.
	if cfg.windsock {
		wsAngle := rot + 2.0*math.Pi*5.5/8.0
		wsOut := mhlpVec3{math.Cos(wsAngle), 0, math.Sin(wsAngle)}
		wsBase := mhlpVec3{wsOut.x * (R + 0.55), H - 0.08, wsOut.z * (R + 0.55)}
		mhlpAddBeam(steel, mhlpVec3{wsOut.x * R * 0.85, H - 0.14, wsOut.z * R * 0.85}, wsBase, 0.16, 0.16)
		mhlpAddWindsock(steel, light, wsBase, math.Max(3.2, R*0.46), windYaw, cfg.segments)
	}
}

// mhlpBuildOffshore builds a cantilevered steel-truss oil-rig helideck supported by diagonal
// under-braces, corrugated anti-slip grating, foam-monitor firefighting turrets, and safety netting.
func mhlpBuildOffshore(cfg mhlpNormalizedOpts, rng *mhlpRNG, deck, marking, steel, light *mhlpSubmesh) {
	R := cfg.radius
	H := cfg.deckHeight
	deckThick := math.Min(0.36, math.Max(0.18, H*0.18))
	deckBot := math.Max(0.0, H-deckThick)
	rot := math.Pi / 8.0
	windYaw := rng.Float64() * 2.0 * math.Pi

	// Octagonal marine aluminum/steel deck + gutter rim.
	mhlpAddCylinderOriented(deck, mhlpVec3{0, deckBot, 0}, mhlpVec3{0, H, 0}, R, R, 8, rot, true, true, true)
	mhlpAddAnnulus(steel, deckBot-0.08, H+0.04, R*0.95, R*1.015, 8, rot)

	// Corrugated anti-slip grating strips across the landing deck.
	grateCount := 11
	for i := -grateCount / 2; i <= grateCount/2; i++ {
		z := float64(i) * (R * 1.48 / float64(grateCount))
		halfX := math.Sqrt(math.Max(0, R*R*0.76-z*z))
		if halfX < 0.4 {
			continue
		}
		mhlpAddBox(deck, -halfX, H-0.002, z-0.045, halfX, H+0.012, z+0.045)
	}

	// Cantilevered offshore steel-truss under-frame anchored to a rear (-Z) jacket bulkhead at Y = 0.
	if deckBot > 0.08 {
		rearZ := -R * 0.72
		spanX := R * 0.74
		colR := math.Max(0.18, R*0.032)

		// Rear 3 heavy offshore jacket columns grounded at Y = 0.
		rearXs := []float64{-spanX, 0, spanX}
		for _, rx := range rearXs {
			mhlpAddCylinderOriented(steel, mhlpVec3{rx, 0, rearZ}, mhlpVec3{rx, 0.12, rearZ}, colR*1.9, colR*1.8, 8, 0, true, true, true)
			mhlpAddCylinderOriented(steel, mhlpVec3{rx, 0.12, rearZ}, mhlpVec3{rx, deckBot, rearZ}, colR, colR, 10, 0, false, true, true)
			// Long diagonal under-braces cantilevering forward (+Z) to support the outer helideck.
			mhlpAddBeam(steel, mhlpVec3{rx, 0.22, rearZ}, mhlpVec3{rx * 0.85, deckBot - 0.12, R * 0.62}, 0.24, 0.24)
			mhlpAddBeam(steel, mhlpVec3{rx, deckBot * 0.45, rearZ}, mhlpVec3{rx * 0.95, deckBot - 0.12, 0.15 * R}, 0.18, 0.18)
		}
		// Rear jacket cross-bracing and horizontal tie beams.
		mhlpAddBeam(steel, mhlpVec3{-spanX, 0.22, rearZ}, mhlpVec3{spanX, 0.22, rearZ}, 0.22, 0.22)
		mhlpAddBeam(steel, mhlpVec3{-spanX, deckBot - 0.15, rearZ}, mhlpVec3{spanX, deckBot - 0.15, rearZ}, 0.24, 0.28)
		mhlpAddBeam(steel, mhlpVec3{-spanX, 0.22, rearZ}, mhlpVec3{0, deckBot - 0.15, rearZ}, 0.14, 0.14)
		mhlpAddBeam(steel, mhlpVec3{spanX, 0.22, rearZ}, mhlpVec3{0, deckBot - 0.15, rearZ}, 0.14, 0.14)

		// Longitudinal cantilevered steel I-beams directly beneath the deck.
		for _, gx := range []float64{-spanX * 0.85, -spanX * 0.35, spanX * 0.35, spanX * 0.85} {
			halfZ := math.Sqrt(math.Max(0.2, R*R*0.84-gx*gx))
			mhlpAddBeam(steel, mhlpVec3{gx, deckBot - 0.14, -halfZ}, mhlpVec3{gx, deckBot - 0.14, halfZ}, 0.20, 0.26)
		}
		for _, gz := range []float64{-R * 0.55, 0, R * 0.55} {
			halfX := math.Sqrt(math.Max(0.2, R*R*0.84-gz*gz))
			mhlpAddBeam(steel, mhlpVec3{-halfX, deckBot - 0.14, gz}, mhlpVec3{halfX, deckBot - 0.14, gz}, 0.18, 0.24)
		}
	}

	// Aiming circle and crisp "H" marking slightly above grating.
	ringSegs := cfg.segments
	if ringSegs < 16 {
		ringSegs = 16
	}
	mhlpAddAnnulus(marking, H+0.006, H+0.024, R*0.68, R*0.76, ringSegs, 0)
	mhlpAddHMarking(marking, H+0.006, H+0.026, R*0.74, 0)

	// Foam-monitor firefighting turrets on 2 side outrigger platforms (+X and -X).
	for _, sign := range []float64{-1, 1} {
		tx := sign * (R + 0.55)
		tz := -R * 0.22
		// Outrigger steel platform.
		mhlpAddBox(steel, tx-0.55, H-0.22, tz-0.55, tx+0.55, H-0.02, tz+0.55)
		mhlpAddBeam(steel, mhlpVec3{sign * R * 0.78, deckBot - 0.12, tz}, mhlpVec3{tx, H - 0.14, tz}, 0.16, 0.18)
		// Pedestal pipe + swivel turret body + twin foam nozzle aimed toward pad center.
		mhlpAddCylinderOriented(steel, mhlpVec3{tx, H - 0.02, tz}, mhlpVec3{tx, H + 0.85, tz}, 0.14, 0.12, 10, 0, false, true, true)
		mhlpAddCylinderOriented(marking, mhlpVec3{tx, H + 0.82, tz}, mhlpVec3{tx, H + 1.05, tz}, 0.16, 0.15, 10, 0, false, true, true)
		aimDir := mhlpUnit(mhlpVec3{-sign, 0.24, 0.20})
		barrelStart := mhlpVec3{tx, H + 0.96, tz}
		barrelMid := mhlpAdd(barrelStart, mhlpScale(aimDir, 0.72))
		barrelTip := mhlpAdd(barrelStart, mhlpScale(aimDir, 0.95))
		mhlpAddCylinderOriented(marking, barrelStart, barrelMid, 0.095, 0.085, 10, 0, false, true, true)
		mhlpAddCylinderOriented(steel, barrelMid, barrelTip, 0.11, 0.075, 10, 0, false, true, true)
	}

	// Outward safety netting on 7 of 8 edges (rear -Z edge open for rig access).
	verts := make([]mhlpVec3, 8)
	for i := 0; i < 8; i++ {
		a := rot + 2.0*math.Pi*float64(i)/8.0
		verts[i] = mhlpVec3{R * math.Cos(a), H - 0.04, R * math.Sin(a)}
	}
	if cfg.safetyNet {
		netW := math.Max(1.25, R*0.18)
		for i := 0; i < 8; i++ {
			j := (i + 1) % 8
			mid := mhlpScale(mhlpAdd(verts[i], verts[j]), 0.5)
			if mid.z < -R*0.80 {
				continue
			}
			mhlpAddSafetyNetEdge(steel, verts[i], verts[j], mid, netW, netW*0.16)
		}
	}

	// Perimeter marine beacons.
	mhlpAddPerimeterLights(steel, light, H, R*0.92, cfg.lightCount, cfg.segments, rot+rng.Float64()*0.05, false)

	// Offshore windsock mast.
	if cfg.windsock {
		wsBase := mhlpVec3{R * 0.72, H - 0.04, -R * 0.72}
		mhlpAddWindsock(steel, light, wsBase, math.Max(3.4, R*0.48), windYaw, cfg.segments)
	}
}

// mhlpBuildHospital builds a concrete rooftop medevac pad with medical cross/H emblem, dual
// floodlight stanchions, weatherproof stretcher shelter, and safety railings.
func mhlpBuildHospital(cfg mhlpNormalizedOpts, rng *mhlpRNG, deck, marking, steel, light *mhlpSubmesh) {
	R := cfg.radius
	H := cfg.deckHeight
	deckThick := math.Min(0.45, math.Max(0.22, H*0.24))
	deckBot := math.Max(0.0, H-deckThick)
	padSegs := cfg.segments
	if padSegs < 12 {
		padSegs = 12
	}
	windYaw := rng.Float64() * 2.0 * math.Pi

	// Circular reinforced concrete landing deck + raised perimeter drainage curb.
	mhlpAddCylinderOriented(deck, mhlpVec3{0, deckBot, 0}, mhlpVec3{0, H, 0}, R, R, padSegs, 0, false, true, true)
	mhlpAddAnnulus(deck, H-0.02, H+0.09, R*0.955, R, padSegs, 0)

	// Concrete rooftop core plinth + perimeter concrete piers grounded at Y = 0.
	if deckBot > 0.06 {
		mhlpAddCylinderOriented(deck, mhlpVec3{0, 0, 0}, mhlpVec3{0, deckBot, 0}, R*0.42, R*0.40, padSegs, 0, false, true, true)
		pierR := math.Max(0.28, R*0.048)
		for i := 0; i < 6; i++ {
			a := 2.0 * math.Pi * float64(i) / 6.0
			px, pz := R*0.76*math.Cos(a), R*0.76*math.Sin(a)
			mhlpAddCylinderOriented(deck, mhlpVec3{px, 0, pz}, mhlpVec3{px, deckBot, pz}, pierR, pierR, 10, a, false, true, true)
		}
	}

	// Hospital aiming ring, bold medical cross emblem, and inner "H" mark.
	mhlpAddAnnulus(marking, H-0.002, H+0.016, R*0.66, R*0.74, padSegs, 0)
	mhlpAddCrossMarking(marking, H-0.002, H+0.016, R*0.52, R*0.16, 0)
	// Crisp raised steel-tone/white inner "H" centered on the cross.
	mhlpAddHMarking(steel, H+0.014, H+0.026, R*0.30, 0)

	// Dual floodlight stanchions on opposite sides (+X and -X).
	poleH := math.Max(2.8, R*0.38)
	for _, sign := range []float64{-1, 1} {
		fx := sign * (R * 0.90)
		fz := R * 0.25
		mhlpAddCylinderOriented(steel, mhlpVec3{fx, H, fz}, mhlpVec3{fx, H + poleH, fz}, 0.11, 0.075, 10, 0, false, true, true)
		// Crossbar with dual angled floodlight heads.
		mhlpAddBeam(steel, mhlpVec3{fx, H + poleH - 0.08, fz - 0.55}, mhlpVec3{fx, H + poleH - 0.08, fz + 0.55}, 0.09, 0.09)
		for _, dz := range []float64{-0.38, 0.38} {
			lampCenter := mhlpVec3{fx - sign*0.12, H + poleH - 0.10, fz + dz}
			u := mhlpVec3{-sign * 0.85, -0.52, 0}
			v := mhlpVec3{0, 0, 1}
			w := mhlpCross(u, v)
			mhlpAddOrientedBox(steel, lampCenter, u, v, w, 0.12, 0.22, 0.14)
			lensCenter := mhlpAdd(lampCenter, mhlpScale(mhlpUnit(u), 0.125))
			mhlpAddOrientedBox(light, lensCenter, u, v, w, 0.02, 0.19, 0.11)
		}
	}

	// Weatherproof stretcher shelter kiosk at the rear (-Z) access edge.
	shW := math.Min(2.8, R*0.42)
	shD := math.Min(1.7, R*0.26)
	shH := 2.35
	shZ := -R - shD*0.42
	// Shelter concrete deck extension & support legs to Y = 0.
	mhlpAddBox(deck, -0.55*shW, deckBot, -R*0.92, 0.55*shW, H, shZ-0.55*shD)
	if deckBot > 0.06 {
		for _, sx := range []float64{-0.45 * shW, 0.45 * shW} {
			mhlpAddCylinderOriented(deck, mhlpVec3{sx, 0, shZ - 0.42*shD}, mhlpVec3{sx, deckBot, shZ - 0.42*shD}, 0.22, 0.22, 8, 0, false, true, true)
		}
	}
	// Back wall, side walls, and sloped canopy roof.
	mhlpAddBox(steel, -0.5*shW, H, shZ-0.5*shD, 0.5*shW, H+shH, shZ-0.5*shD+0.12)
	mhlpAddBox(steel, -0.5*shW, H, shZ-0.5*shD, -0.5*shW+0.12, H+shH, shZ+0.35*shD)
	mhlpAddBox(steel, 0.5*shW-0.12, H, shZ-0.5*shD, 0.5*shW, H+shH, shZ+0.35*shD)
	mhlpAddBox(steel, -0.56*shW, H+shH, shZ-0.56*shD, 0.56*shW, H+shH+0.14, shZ+0.56*shD)
	// Interior stretcher gurney bench.
	mhlpAddBox(marking, -0.34*shW, H+0.68, shZ-0.25*shD, 0.34*shW, H+0.78, shZ+0.18*shD)
	for _, lx := range []float64{-0.28 * shW, 0.28 * shW} {
		for _, lz := range []float64{shZ - 0.20*shD, shZ + 0.12*shD} {
			mhlpAddCylinderOriented(steel, mhlpVec3{lx, H, lz}, mhlpVec3{lx, H + 0.68, lz}, 0.035, 0.035, 6, 0, false, true, true)
		}
	}

	// Perimeter safety railings (when safetyNet is enabled), leaving access gap at -Z shelter.
	if cfg.safetyNet {
		railSegs := 16
		railR := R * 0.975
		railH := 1.05
		for i := 0; i < railSegs; i++ {
			a0 := 2.0 * math.Pi * float64(i) / float64(railSegs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(railSegs)
			am := 0.5 * (a0 + a1)
			// Skip gap at -Z (angle near 3*Pi/2).
			if math.Sin(am) < -0.82 {
				continue
			}
			p0 := mhlpVec3{railR * math.Cos(a0), H + 0.08, railR * math.Sin(a0)}
			p1 := mhlpVec3{railR * math.Cos(a1), H + 0.08, railR * math.Sin(a1)}
			// Vertical post at p0.
			mhlpAddCylinderOriented(steel, p0, mhlpVec3{p0.x, p0.y + railH, p0.z}, 0.038, 0.038, 6, 0, false, true, true)
			// Top rail & mid rail.
			mhlpAddBeam(steel, mhlpVec3{p0.x, p0.y + railH, p0.z}, mhlpVec3{p1.x, p1.y + railH, p1.z}, 0.045, 0.045)
			mhlpAddBeam(steel, mhlpVec3{p0.x, p0.y + railH*0.52, p0.z}, mhlpVec3{p1.x, p1.y + railH*0.52, p1.z}, 0.032, 0.032)
		}
	}

	// Access stairs on +Z side down to Y = 0.
	mhlpAddAccessStairs(steel, mhlpVec3{0, H, R}, mhlpVec3{0, 0, 1}, math.Min(1.5, R*0.24), H)

	// Perimeter beacon lights.
	mhlpAddPerimeterLights(steel, light, H+0.09, R*0.975, cfg.lightCount, cfg.segments, rng.Float64()*0.05, false)

	// Hospital windsock pole.
	if cfg.windsock {
		wsBase := mhlpVec3{R * 0.78, H, -R * 0.70}
		mhlpAddWindsock(steel, light, wsBase, math.Max(3.2, R*0.44), windYaw, cfg.segments)
	}
}

// mhlpBuildMilitary builds a rugged ground-level Marston-mat / concrete tactical LZ pad with
// sandbagged perimeter wall, radio mast, fuel drums, and amber approach beacons.
func mhlpBuildMilitary(cfg mhlpNormalizedOpts, rng *mhlpRNG, deck, marking, steel, light *mhlpSubmesh) {
	R := cfg.radius
	H := cfg.deckHeight
	windYaw := rng.Float64() * 2.0 * math.Pi

	// Beveled square concrete/earthen tactical LZ pad grounded cleanly at Y = 0 up to Y = H.
	// Using a 4-sided frustum rotated 45 deg gives a crisp square pad with sloped approach berms.
	baseR := R * 1.12
	mhlpAddCylinderOriented(deck, mhlpVec3{0, 0, 0}, mhlpVec3{0, H, 0}, baseR, R, 4, math.Pi/4.0, true, true, true)

	// Interlocking Marston-mat steel planking ribs across the landing zone.
	halfPad := R * math.Cos(math.Pi/4.0) * 0.90
	plankCount := 14
	for i := 0; i < plankCount; i++ {
		f := (float64(i) + 0.5) / float64(plankCount)
		z := -halfPad + 2.0*halfPad*f
		mhlpAddBox(steel, -halfPad, H-0.002, z-0.09, halfPad, H+0.014, z+0.09)
	}

	// Tactical segmented aiming ring (4 arc quadrants) + bold "H" marking.
	arcSegs := cfg.segments / 4
	if arcSegs < 4 {
		arcSegs = 4
	}
	for q := 0; q < 4; q++ {
		a0 := float64(q)*0.5*math.Pi + 0.14
		a1 := float64(q+1)*0.5*math.Pi - 0.14
		mhlpAddAnnulusArc(marking, H+0.008, H+0.026, halfPad*0.64, halfPad*0.74, arcSegs, a0, a1, true)
	}
	mhlpAddHMarking(marking, H+0.008, H+0.028, halfPad*0.76, 0)

	// Sandbagged perimeter revetment walls (when safetyNet is enabled), leaving +Z approach corridor open.
	if cfg.safetyNet {
		wallR := halfPad * 0.95
		bagLen := 0.62
		bagW := 0.34
		bagH := 0.22
		for side := 0; side < 3; side++ {
			// Sides: -Z (back), -X (left), +X (right).
			bagsPerRow := int(math.Max(4, math.Round((wallR*1.65)/bagLen)))
			for row := 0; row < 3; row++ {
				y := H + 0.01 + float64(row)*bagH*0.92 + 0.5*bagH
				stagger := 0.0
				if row%2 == 1 {
					stagger = 0.5 * bagLen
				}
				for b := 0; b < bagsPerRow; b++ {
					t := -wallR*0.80 + stagger + float64(b)*bagLen
					if math.Abs(t) > wallR*0.86 {
						continue
					}
					jit := (rng.Float64() - 0.5) * 0.05
					yawJit := (rng.Float64() - 0.5) * 0.09
					var pos mhlpVec3
					var yaw float64
					switch side {
					case 0: // -Z
						pos = mhlpVec3{t, y, -wallR + jit}
						yaw = yawJit
					case 1: // -X
						pos = mhlpVec3{-wallR + jit, y, t}
						yaw = 0.5*math.Pi + yawJit
					case 2: // +X
						pos = mhlpVec3{wallR + jit, y, t}
						yaw = 0.5*math.Pi + yawJit
					}
					mhlpAddBoxYaw(deck, pos, 0.48*bagLen, 0.5*bagH, 0.5*bagW, yaw)
				}
			}
		}
	}

	// Tactical radio communications mast grounded at Y = 0 outside the -X/-Z corner.
	mastX := -halfPad * 1.18
	mastZ := -halfPad * 1.12
	mastH := H + math.Max(4.2, R*0.58)
	mhlpAddBox(deck, mastX-0.45, 0, mastZ-0.45, mastX+0.45, 0.28, mastZ+0.45)
	// 3-leg lattice mast tower.
	legR := 0.24
	for i := 0; i < 3; i++ {
		a := 2.0 * math.Pi * float64(i) / 3.0
		bPt := mhlpVec3{mastX + legR*math.Cos(a), 0.25, mastZ + legR*math.Sin(a)}
		tPt := mhlpVec3{mastX + 0.35*legR*math.Cos(a), mastH - 0.3, mastZ + 0.35*legR*math.Sin(a)}
		mhlpAddCylinderOriented(steel, bPt, tPt, 0.04, 0.028, 6, a, false, true, true)
	}
	// Cross-arm dipole antennas & top aviation obstruction beacon.
	mhlpAddBeam(steel, mhlpVec3{mastX - 0.85, mastH - 0.9, mastZ}, mhlpVec3{mastX + 0.85, mastH - 0.9, mastZ}, 0.04, 0.04)
	mhlpAddBeam(steel, mhlpVec3{mastX, mastH - 0.55, mastZ - 0.65}, mhlpVec3{mastX, mastH - 0.55, mastZ + 0.65}, 0.035, 0.035)
	mhlpAddCylinderOriented(light, mhlpVec3{mastX, mastH - 0.30, mastZ}, mhlpVec3{mastX, mastH, mastZ}, 0.09, 0.06, 8, 0, false, true, true)

	// Cluster of ribbed 55-gallon JP-8 fuel drums near the +X/-Z corner.
	drumBaseX := halfPad * 1.12
	drumBaseZ := -halfPad * 0.92
	drumOffsets := [][2]float64{{0, 0}, {0.72, 0.14}, {0.32, 0.72}, {0.98, 0.78}}
	for idx, off := range drumOffsets {
		dx := drumBaseX + off[0] + (rng.Float64()-0.5)*0.08
		dz := drumBaseZ + off[1] + (rng.Float64()-0.5)*0.08
		dR := 0.29
		dH := 0.88
		// Grounded at Y = 0 on tactical gravel/apron.
		target := steel
		if idx%2 == 1 {
			target = marking
		}
		mhlpAddCylinderOriented(target, mhlpVec3{dx, 0, dz}, mhlpVec3{dx, dH, dz}, dR, dR, 12, 0, false, true, true)
		// Two rolling hoops.
		for _, ry := range []float64{0.28, 0.60} {
			mhlpAddCylinderOriented(steel, mhlpVec3{dx, ry - 0.025, dz}, mhlpVec3{dx, ry + 0.025, dz}, dR*1.06, dR*1.06, 12, 0, false, true, true)
		}
	}

	// Stalked amber approach beacons around the LZ perimeter.
	mhlpAddPerimeterLights(steel, light, H, halfPad*0.92, cfg.lightCount, cfg.segments, math.Pi/4.0+rng.Float64()*0.05, true)

	// Tactical windsock mast.
	if cfg.windsock {
		wsBase := mhlpVec3{halfPad * 1.15, 0, halfPad * 0.78}
		mhlpAddWindsock(steel, light, wsBase, H+math.Max(3.0, R*0.42), windYaw, cfg.segments)
	}
}

// mhlpBuildScifi builds a beveled hexagonal VTOL dropship landing pad with recessed glowing
// holographic guide rings, blast deflectors, and perimeter guidance pylons.
func mhlpBuildScifi(cfg mhlpNormalizedOpts, rng *mhlpRNG, deck, marking, steel, light *mhlpSubmesh) {
	R := cfg.radius
	H := cfg.deckHeight
	rot := 0.0
	windYaw := rng.Float64() * 2.0 * math.Pi

	// Tiered beveled hexagonal armored landing plinth grounded at Y = 0 up to Y = H.
	midY := H * 0.68
	mhlpAddCylinderOriented(steel, mhlpVec3{0, 0, 0}, mhlpVec3{0, midY, 0}, R*1.12, R*1.03, 6, rot, true, true, true)
	mhlpAddCylinderOriented(deck, mhlpVec3{0, midY, 0}, mhlpVec3{0, H, 0}, R*1.02, R*0.96, 6, rot, true, true, true)

	// 6 radial armored deck seam ribs + center landing receptor plate.
	for i := 0; i < 6; i++ {
		a := rot + 2.0*math.Pi*float64(i)/6.0
		p0 := mhlpVec3{R * 0.22 * math.Cos(a), H + 0.008, R * 0.22 * math.Sin(a)}
		p1 := mhlpVec3{R * 0.90 * math.Cos(a), H + 0.008, R * 0.90 * math.Sin(a)}
		mhlpAddBeam(steel, p0, p1, 0.14, 0.025)
	}

	// Glowing holographic guide rings (outer hexagonal ring + inner circular guide ring + floating halo).
	ringSegs := cfg.segments
	if ringSegs < 18 {
		ringSegs = 18
	}
	mhlpAddAnnulus(light, H+0.004, H+0.028, R*0.76, R*0.81, 6, rot)
	mhlpAddAnnulus(light, H+0.004, H+0.026, R*0.54, R*0.58, ringSegs, 0)
	// Elevated subtle holographic projection ring.
	mhlpAddAnnulus(light, H+0.26, H+0.30, R*0.64, R*0.665, ringSegs, 0)

	// High-contrast angular VTOL marking ring + "H" reticle.
	mhlpAddAnnulus(marking, H+0.002, H+0.020, R*0.84, R*0.89, 6, rot)
	mhlpAddHMarking(marking, H+0.004, H+0.024, R*0.60, 0)

	// 6 perimeter guidance pylons at the hexagonal vertices.
	pylonH := math.Max(1.65, R*0.24)
	for i := 0; i < 6; i++ {
		a := rot + 2.0*math.Pi*float64(i)/6.0
		px, pz := R*0.95*math.Cos(a), R*0.95*math.Sin(a)
		// Tapered hexagonal guidance pylon.
		mhlpAddCylinderOriented(steel, mhlpVec3{px, H - 0.04, pz}, mhlpVec3{px, H + pylonH, pz}, 0.28, 0.14, 6, a, true, true, true)
		// Emissive vertical guidance strip facing inward toward pad center.
		inDir := mhlpVec3{-math.Cos(a), 0, -math.Sin(a)}
		stripPos := mhlpAdd(mhlpVec3{px, H + 0.52*pylonH, pz}, mhlpScale(inDir, 0.19))
		u := inDir
		v := mhlpVec3{0, 1, 0}
		w := mhlpCross(u, v)
		mhlpAddOrientedBox(light, stripPos, u, v, w, 0.03, 0.36*pylonH, 0.06)
		// Top beacon emitter crystal.
		mhlpAddCylinderOriented(light, mhlpVec3{px, H + pylonH, pz}, mhlpVec3{px, H + pylonH + 0.24, pz}, 0.12, 0.03, 6, a, true, true, true)
	}

	// Angled blast deflectors along the 6 hexagonal edges (when safetyNet is enabled).
	if cfg.safetyNet {
		defW := R * 0.56
		defH := math.Max(0.85, R*0.13)
		for i := 0; i < 6; i++ {
			a0 := rot + 2.0*math.Pi*float64(i)/6.0
			a1 := rot + 2.0*math.Pi*float64(i+1)/6.0
			am := 0.5 * (a0 + a1)
			// Leave one edge open for dropship crew boarding ramp.
			if i == 0 {
				continue
			}
			out := mhlpVec3{math.Cos(am), 0, math.Sin(am)}
			edgeR := R * math.Cos(math.Pi/6.0) * 0.96
			base := mhlpVec3{out.x * edgeR, H + 0.38*defH, out.z * edgeR}
			// Tilted outward at ~35 degrees to deflect VTOL thruster exhaust.
			vTilt := mhlpUnit(mhlpAdd(mhlpVec3{0, 0.82, 0}, mhlpScale(out, 0.57)))
			tang := mhlpUnit(mhlpCross(mhlpVec3{0, 1, 0}, out))
			nFace := mhlpUnit(mhlpCross(vTilt, tang))
			mhlpAddOrientedBox(steel, base, tang, vTilt, nFace, 0.5*defW, 0.5*defH, 0.07)
			// Hazard stripe along top lip of deflector.
			lipPos := mhlpAdd(base, mhlpScale(vTilt, 0.44*defH))
			mhlpAddOrientedBox(marking, lipPos, tang, vTilt, nFace, 0.46*defW, 0.07, 0.085)
			// Twin hydraulic rear struts.
			for _, side := range []float64{-0.32 * defW, 0.32 * defW} {
				pDeck := mhlpAdd(mhlpVec3{out.x * (edgeR + 0.32), H - 0.05, out.z * (edgeR + 0.32)}, mhlpScale(tang, side))
				pTop := mhlpAdd(mhlpAdd(base, mhlpScale(vTilt, 0.25*defH)), mhlpScale(tang, side))
				mhlpAddCylinderOriented(steel, pDeck, pTop, 0.055, 0.045, 6, 0, false, true, true)
			}
		}
	}

	// Boarding ramp on open edge 0 down to Y = 0.
	rampA := rot + math.Pi/6.0
	rampOut := mhlpVec3{math.Cos(rampA), 0, math.Sin(rampA)}
	edgeR := R * math.Cos(math.Pi/6.0) * 0.96
	mhlpAddAccessStairs(steel, mhlpVec3{rampOut.x * edgeR, H, rampOut.z * edgeR}, rampOut, math.Min(1.8, R*0.26), H)

	// Additional perimeter guidance lights around the beveled rim.
	mhlpAddPerimeterLights(steel, light, H, R*0.86, cfg.lightCount, cfg.segments, rot+math.Pi/6.0+rng.Float64()*0.05, false)

	// Sci-fi atmospheric sensor / holographic wind vane spire.
	if cfg.windsock {
		spA := rot + 2.0*math.Pi*4.0/6.0
		spBase := mhlpVec3{R * 1.06 * math.Cos(spA), H - 0.12, R * 1.06 * math.Sin(spA)}
		spH := math.Max(3.2, R*0.44)
		mhlpAddCylinderOriented(steel, spBase, mhlpVec3{spBase.x, spBase.y + spH, spBase.z}, 0.12, 0.045, 6, spA, true, true, true)
		// Glowing atmospheric ring vane pointing along windYaw.
		vaneC := mhlpVec3{spBase.x, spBase.y + spH - 0.35, spBase.z}
		vaneDir := mhlpVec3{math.Cos(windYaw), 0, math.Sin(windYaw)}
		mhlpAddCylinderOriented(light, mhlpAdd(vaneC, mhlpScale(vaneDir, -0.35)), mhlpAdd(vaneC, mhlpScale(vaneDir, 0.75)), 0.14, 0.04, 8, 0, false, true, true)
		mhlpAddCylinderOriented(light, mhlpVec3{spBase.x, spBase.y + spH, spBase.z}, mhlpVec3{spBase.x, spBase.y + spH + 0.25, spBase.z}, 0.08, 0.02, 6, 0, true, true, true)
	}
}

func mhlpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mhlpRNG struct {
	state uint64
}

func mhlpNewRNG(seed int64) *mhlpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhlpRNG{state: s}
}

func (r *mhlpRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhlpRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mhlpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mhlpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhlpCleanZero(v[0]), mhlpCleanZero(v[1]), mhlpCleanZero(v[2])}
}

func mhlpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhlpParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mhlpSRGBToLinear(float64(r) / 255.0),
		mhlpSRGBToLinear(float64(g) / 255.0),
		mhlpSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mhlpSRGBToLinear(c float64) float64 {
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

func mhlpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhelipad-*.tmp")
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
