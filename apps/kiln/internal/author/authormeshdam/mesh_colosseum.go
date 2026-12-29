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
	mclsDefaultPreset   = "roman"
	mclsDefaultRadiusX  = 28.0
	mclsDefaultRadiusZ  = 22.0
	mclsDefaultHeight   = 16.0
	mclsDefaultTiers    = 3
	mclsDefaultBays     = 28
	mclsDefaultSeatRows = 10
	mclsDefaultDamage   = 0.45
	mclsDefaultSeed     = int64(1)

	mclsMinTiers    = 1
	mclsMaxTiers    = 5
	mclsMinBays     = 8
	mclsMaxBays     = 64
	mclsMinSeatRows = 3
	mclsMaxSeatRows = 24

	mclsRomanStone  = "#d4c5a9"
	mclsRomanSand   = "#c9ab7a"
	mclsRomanTrim   = "#bfb094"
	mclsRomanAccent = "#9e2a2b"
	mclsGreekStone  = "#dcd8ce"
	mclsGreekSand   = "#b8a98e"
	mclsGreekTrim   = "#cfc9bc"
	mclsGreekAccent = "#a8844c"
	mclsTournStone  = "#9c9588"
	mclsTournSand   = "#c7aa78"
	mclsTournTrim   = "#6e4b2e"
	mclsTournAccent = "#b52626"
	mclsSciFiStone  = "#2d3540"
	mclsSciFiSand   = "#183044"
	mclsSciFiTrim   = "#475569"
	mclsSciFiAccent = "#22d3ee"
)

// MeshColosseumOptions configures BuildMeshColosseum and WriteMeshColosseumGLB.
type MeshColosseumOptions struct {
	Preset      string
	RadiusX     float64
	RadiusZ     float64
	Height      float64
	Tiers       int
	Bays        int
	SeatRows    int
	Damage      float64
	Seed        int64
	StoneColor  string
	SandColor   string
	TrimColor   string
	AccentColor string
}

// DefaultMeshColosseumOptions returns the default procedural colosseum/amphitheater landmark options.
func DefaultMeshColosseumOptions() MeshColosseumOptions {
	return MeshColosseumOptions{
		Preset:      mclsDefaultPreset,
		RadiusX:     mclsDefaultRadiusX,
		RadiusZ:     mclsDefaultRadiusZ,
		Height:      mclsDefaultHeight,
		Tiers:       mclsDefaultTiers,
		Bays:        mclsDefaultBays,
		SeatRows:    mclsDefaultSeatRows,
		Damage:      mclsDefaultDamage,
		Seed:        mclsDefaultSeed,
		StoneColor:  "",
		SandColor:   "",
		TrimColor:   "",
		AccentColor: "",
	}
}

// MeshColosseumReport summarizes a BuildMeshColosseum or WriteMeshColosseumGLB run.
type MeshColosseumReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	RadiusX     float64    `json:"radiusX"`
	RadiusZ     float64    `json:"radiusZ"`
	Height      float64    `json:"height"`
	Tiers       int        `json:"tiers"`
	Bays        int        `json:"bays"`
	SeatRows    int        `json:"seatRows"`
	Damage      float64    `json:"damage"`
	Seed        int64      `json:"seed"`
	StoneColor  string     `json:"stoneColor"`
	SandColor   string     `json:"sandColor"`
	TrimColor   string     `json:"trimColor"`
	AccentColor string     `json:"accentColor"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mclsNormalizedOpts struct {
	preset         string
	radiusX        float64
	radiusZ        float64
	height         float64
	tiers          int
	bays           int
	seatRows       int
	damage         float64
	seed           int64
	stoneColorHex  string
	stoneColor     [3]float64
	sandColorHex   string
	sandColor      [3]float64
	trimColorHex   string
	trimColor      [3]float64
	accentColorHex string
	accentColor    [3]float64
}

func mclsDefaultColorsForPreset(preset string) (stone, sand, trim, accent string) {
	switch preset {
	case "greek":
		return mclsGreekStone, mclsGreekSand, mclsGreekTrim, mclsGreekAccent
	case "tournament":
		return mclsTournStone, mclsTournSand, mclsTournTrim, mclsTournAccent
	case "scifi":
		return mclsSciFiStone, mclsSciFiSand, mclsSciFiTrim, mclsSciFiAccent
	default:
		return mclsRomanStone, mclsRomanSand, mclsRomanTrim, mclsRomanAccent
	}
}

func mclsNormalizeOptions(opts MeshColosseumOptions) (mclsNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mclsDefaultPreset
	}
	switch preset {
	case "roman", "ruined", "greek", "tournament", "scifi":
	default:
		return mclsNormalizedOpts{}, fmt.Errorf("gen mesh colosseum: unsupported preset %q (want roman, ruined, greek, tournament, or scifi)", opts.Preset)
	}

	if !mclsIsFinite(opts.RadiusX) || opts.RadiusX <= 0 {
		return mclsNormalizedOpts{}, fmt.Errorf("gen mesh colosseum: radius-x must be finite and > 0, got %v", opts.RadiusX)
	}
	if !mclsIsFinite(opts.RadiusZ) || opts.RadiusZ <= 0 {
		return mclsNormalizedOpts{}, fmt.Errorf("gen mesh colosseum: radius-z must be finite and > 0, got %v", opts.RadiusZ)
	}
	if !mclsIsFinite(opts.Height) || opts.Height <= 0 {
		return mclsNormalizedOpts{}, fmt.Errorf("gen mesh colosseum: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Tiers < mclsMinTiers || opts.Tiers > mclsMaxTiers {
		return mclsNormalizedOpts{}, fmt.Errorf("gen mesh colosseum: tiers must be in [%d, %d], got %d", mclsMinTiers, mclsMaxTiers, opts.Tiers)
	}
	if opts.Bays < mclsMinBays || opts.Bays > mclsMaxBays {
		return mclsNormalizedOpts{}, fmt.Errorf("gen mesh colosseum: bays must be in [%d, %d], got %d", mclsMinBays, mclsMaxBays, opts.Bays)
	}
	if opts.SeatRows < mclsMinSeatRows || opts.SeatRows > mclsMaxSeatRows {
		return mclsNormalizedOpts{}, fmt.Errorf("gen mesh colosseum: seat-rows must be in [%d, %d], got %d", mclsMinSeatRows, mclsMaxSeatRows, opts.SeatRows)
	}
	if !mclsIsFinite(opts.Damage) || opts.Damage < 0 || opts.Damage > 1 {
		return mclsNormalizedOpts{}, fmt.Errorf("gen mesh colosseum: damage must be finite and in [0, 1], got %v", opts.Damage)
	}

	defStone, defSand, defTrim, defAccent := mclsDefaultColorsForPreset(preset)

	stoneHex := strings.TrimSpace(opts.StoneColor)
	if stoneHex == "" {
		stoneHex = defStone
	}
	stoneLin, err := mclsParseHexRGBLinear(stoneHex)
	if err != nil {
		return mclsNormalizedOpts{}, diag.Usagef("-stone-color: %v", err)
	}

	sandHex := strings.TrimSpace(opts.SandColor)
	if sandHex == "" {
		sandHex = defSand
	}
	sandLin, err := mclsParseHexRGBLinear(sandHex)
	if err != nil {
		return mclsNormalizedOpts{}, diag.Usagef("-sand-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = defTrim
	}
	trimLin, err := mclsParseHexRGBLinear(trimHex)
	if err != nil {
		return mclsNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = defAccent
	}
	accentLin, err := mclsParseHexRGBLinear(accentHex)
	if err != nil {
		return mclsNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mclsNormalizedOpts{
		preset:         preset,
		radiusX:        opts.RadiusX,
		radiusZ:        opts.RadiusZ,
		height:         opts.Height,
		tiers:          opts.Tiers,
		bays:           opts.Bays,
		seatRows:       opts.SeatRows,
		damage:         opts.Damage,
		seed:           opts.Seed,
		stoneColorHex:  strings.ToLower(stoneHex),
		stoneColor:     stoneLin,
		sandColorHex:   strings.ToLower(sandHex),
		sandColor:      sandLin,
		trimColorHex:   strings.ToLower(trimHex),
		trimColor:      trimLin,
		accentColorHex: strings.ToLower(accentHex),
		accentColor:    accentLin,
	}, nil
}

// BuildMeshColosseum constructs a deterministic procedural amphitheater/colosseum landmark model.
func BuildMeshColosseum(opts MeshColosseumOptions) (*scenemodel.Built, MeshColosseumReport, error) {
	cfg, err := mclsNormalizeOptions(opts)
	if err != nil {
		return nil, MeshColosseumReport{}, err
	}

	facade := &mclsSubmesh{}
	seating := &mclsSubmesh{}
	arena := &mclsSubmesh{}
	accent := &mclsSubmesh{}
	rng := mclsNewRNG(cfg.seed)

	switch cfg.preset {
	case "roman":
		mclsBuildRoman(cfg, rng, facade, seating, arena, accent)
	case "ruined":
		mclsBuildRuined(cfg, rng, facade, seating, arena, accent)
	case "greek":
		mclsBuildGreek(cfg, rng, facade, seating, arena, accent)
	case "tournament":
		mclsBuildTournament(cfg, rng, facade, seating, arena, accent)
	case "scifi":
		mclsBuildSciFi(cfg, rng, facade, seating, arena, accent)
	}

	facadeRough, facadeMetal := float32(0.84), float32(0.02)
	seatRough, seatMetal := float32(0.80), float32(0.02)
	arenaRough, arenaMetal := float32(0.92), float32(0.0)
	accentRough, accentMetal := float32(0.62), float32(0.15)
	var accentEmissive math3d.Vec3

	switch cfg.preset {
	case "greek":
		facadeRough, facadeMetal = 0.68, 0.04
		seatRough, seatMetal = 0.72, 0.03
		arenaRough, arenaMetal = 0.88, 0.0
		accentRough, accentMetal = 0.42, 0.55
	case "tournament":
		facadeRough, facadeMetal = 0.86, 0.02
		seatRough, seatMetal = 0.78, 0.02
		arenaRough, arenaMetal = 0.94, 0.0
		accentRough, accentMetal = 0.76, 0.04
	case "scifi":
		facadeRough, facadeMetal = 0.34, 0.78
		seatRough, seatMetal = 0.42, 0.62
		arenaRough, arenaMetal = 0.28, 0.45
		accentRough, accentMetal = 0.20, 0.35
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 2.2),
			Y: float32(cfg.accentColor[1] * 2.2),
			Z: float32(cfg.accentColor[2] * 2.2),
		}
	}

	mats := []struct {
		sub *mclsSubmesh
		mat scenemodel.Material
	}{
		{
			sub: facade,
			mat: scenemodel.Material{
				Name:        "colosseum_facade",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.stoneColor[0]),
					Y: float32(cfg.stoneColor[1]),
					Z: float32(cfg.stoneColor[2]),
					W: 1.0,
				},
				Roughness: facadeRough,
				Metallic:  facadeMetal,
			},
		},
		{
			sub: seating,
			mat: scenemodel.Material{
				Name: "colosseum_seating",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Roughness: seatRough,
				Metallic:  seatMetal,
			},
		},
		{
			sub: arena,
			mat: scenemodel.Material{
				Name: "colosseum_arena",
				BaseColor: math3d.Vec4{
					X: float32(cfg.sandColor[0]),
					Y: float32(cfg.sandColor[1]),
					Z: float32(cfg.sandColor[2]),
					W: 1.0,
				},
				Roughness: arenaRough,
				Metallic:  arenaMetal,
			},
		},
		{
			sub: accent,
			mat: scenemodel.Material{
				Name: "colosseum_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Roughness: accentRough,
				Metallic:  accentMetal,
				Emissive:  accentEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(mats))
	for _, entry := range mats {
		if len(entry.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: entry.sub.positions,
				Normals:   entry.sub.normals,
				UVs:       entry.sub.uvs,
				Indices:   authorwinding.FaceOutward(entry.sub.positions, entry.sub.normals, entry.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   entry.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("colosseum")
	if err := root.AddChild(node); err != nil {
		return nil, MeshColosseumReport{}, fmt.Errorf("gen mesh colosseum: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"colosseum": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "colosseum",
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

	rep := MeshColosseumReport{
		Preset:      cfg.preset,
		RadiusX:     cfg.radiusX,
		RadiusZ:     cfg.radiusZ,
		Height:      cfg.height,
		Tiers:       cfg.tiers,
		Bays:        cfg.bays,
		SeatRows:    cfg.seatRows,
		Damage:      cfg.damage,
		Seed:        cfg.seed,
		StoneColor:  cfg.stoneColorHex,
		SandColor:   cfg.sandColorHex,
		TrimColor:   cfg.trimColorHex,
		AccentColor: cfg.accentColorHex,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mclsCleanVec3(bMin),
		BoundsMax:   mclsCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshColosseumGLB generates a procedural colosseum/amphitheater landmark and writes it atomically to outPath.
func WriteMeshColosseumGLB(outPath string, opts MeshColosseumOptions) (MeshColosseumReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshColosseumReport{}, errors.New("gen mesh colosseum: output path is required")
	}

	built, rep, err := BuildMeshColosseum(opts)
	if err != nil {
		return MeshColosseumReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshColosseumReport{}, fmt.Errorf("gen mesh colosseum: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshColosseumReport{}, fmt.Errorf("gen mesh colosseum: mkdir: %w", err)
	}
	if err := mclsWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshColosseumReport{}, fmt.Errorf("gen mesh colosseum: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mclsSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mclsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mclsVec3 struct {
	x, y, z float64
}

func mclsAdd(a, b mclsVec3) mclsVec3 { return mclsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mclsSub(a, b mclsVec3) mclsVec3 { return mclsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mclsScale(a mclsVec3, s float64) mclsVec3 { return mclsVec3{a.x * s, a.y * s, a.z * s} }

func mclsDot(a, b mclsVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mclsLen(a mclsVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mclsCross(a, b mclsVec3) mclsVec3 {
	return mclsVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mclsUnit(a mclsVec3) mclsVec3 {
	nx, ny, nz := mclsNormalize3(a.x, a.y, a.z)
	return mclsVec3{nx, ny, nz}
}

func mclsOrthoBasis(axis mclsVec3) (mclsVec3, mclsVec3, mclsVec3) {
	w := mclsUnit(axis)
	ref := mclsVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mclsVec3{1, 0, 0}
	}
	u := mclsUnit(mclsCross(ref, w))
	v := mclsUnit(mclsCross(w, u))
	return u, v, w
}

func (m *mclsSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mclsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mclsSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mclsSubmesh) AddFlatQuad(p0, p1, p2, p3 mclsVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mclsTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	ia := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *mclsSubmesh) AddFlatTri(p0, p1, p2 mclsVec3, u0, v0, u1, v1, u2, v2 float64) {
	nx, ny, nz := mclsTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	ia := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v1)
	ic := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u2, v2)
	m.AddTri(ia, ib, ic)
}

// mclsAddBoxOriented adds a closed oriented rectangular box with outward normals and UVs.
// ux, uy, uz must form a right-handed orthonormal basis.
func mclsAddBoxOriented(m *mclsSubmesh, center, ux, uy, uz mclsVec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	// Turning one axis round makes a left-handed frame right-handed and leaves the box where it is, so its faces always look out.
	if mclsDot(mclsCross(ux, uy), uz) < 0 {
		ux = mclsScale(ux, -1)
	}
	ex := mclsScale(ux, hx)
	ey := mclsScale(uy, hy)
	ez := mclsScale(uz, hz)

	pt := func(sxSign, sySign, szSign float64) mclsVec3 {
		return mclsAdd(center, mclsAdd(mclsScale(ex, sxSign), mclsAdd(mclsScale(ey, sySign), mclsScale(ez, szSign))))
	}

	c000 := pt(-1, -1, -1)
	c100 := pt(1, -1, -1)
	c110 := pt(1, 1, -1)
	c010 := pt(-1, 1, -1)
	c001 := pt(-1, -1, 1)
	c101 := pt(1, -1, 1)
	c111 := pt(1, 1, 1)
	c011 := pt(-1, 1, 1)

	// +Z face
	m.AddFlatQuad(c001, c101, c111, c011, 0, 0, sx, sy)
	// -Z face
	m.AddFlatQuad(c100, c000, c010, c110, 0, 0, sx, sy)
	// +X face
	m.AddFlatQuad(c101, c100, c110, c111, 0, 0, sz, sy)
	// -X face
	m.AddFlatQuad(c000, c001, c011, c010, 0, 0, sz, sy)
	// +Y face
	m.AddFlatQuad(c011, c111, c110, c010, 0, 0, sx, sz)
	// -Y face
	m.AddFlatQuad(c000, c100, c101, c001, 0, 0, sx, sz)
}

// mclsAddBox adds an axis-aligned box from (x0,y0,z0) to (x1,y1,z1).
func mclsAddBox(m *mclsSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	cx := 0.5 * (x0 + x1)
	cy := 0.5 * (y0 + y1)
	cz := 0.5 * (z0 + z1)
	mclsAddBoxOriented(m, mclsVec3{cx, cy, cz}, mclsVec3{1, 0, 0}, mclsVec3{0, 1, 0}, mclsVec3{0, 0, 1}, x1-x0, y1-y0, z1-z0)
}

// mclsAddCylinder adds an oriented frustum/cylinder from p0 to p1 with outward normals.
func mclsAddCylinder(m *mclsSubmesh, p0, p1 mclsVec3, r0, r1 float64, sides int, flatSides, capStart, capEnd bool) {
	axis := mclsSub(p1, p0)
	length := mclsLen(axis)
	if length < 1e-6 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mclsOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mclsVec3, rad, angle float64) mclsVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mclsAdd(base, mclsAdd(mclsScale(uAxis, rad*c), mclsScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mclsVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mclsAdd(mclsScale(uAxis, c), mclsScale(vAxis, s))
		return mclsUnit(mclsAdd(mclsScale(radDir, nr), mclsScale(wAxis, nw)))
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
		nStart := mclsScale(wAxis, -1)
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

// mclsAddEllipticalRing builds a hollow elliptical ring or arc sector from y0 to y1.
func mclsAddEllipticalRing(m *mclsSubmesh, y0, y1, rxIn, rzIn, rxOut, rzOut, a0, a1 float64, segs int, capEnds bool) {
	if segs < 1 || y1 <= y0 || rxOut <= rxIn || rzOut <= rzIn || a1 <= a0 {
		return
	}
	for i := 0; i < segs; i++ {
		t0 := a0 + (a1-a0)*float64(i)/float64(segs)
		t1 := a0 + (a1-a0)*float64(i+1)/float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		o0b := mclsVec3{rxOut * c0, y0, rzOut * s0}
		o1b := mclsVec3{rxOut * c1, y0, rzOut * s1}
		o1t := mclsVec3{rxOut * c1, y1, rzOut * s1}
		o0t := mclsVec3{rxOut * c0, y1, rzOut * s0}

		i0b := mclsVec3{rxIn * c0, y0, rzIn * s0}
		i1b := mclsVec3{rxIn * c1, y0, rzIn * s1}
		i1t := mclsVec3{rxIn * c1, y1, rzIn * s1}
		i0t := mclsVec3{rxIn * c0, y1, rzIn * s0}

		// Outer wall (facing outward: angle increases clockwise in X-Z since +X=0, +Z=pi/2, so (o1b-o0b)x(o0t-o0b) points outward)
		m.AddFlatQuad(o0b, o0t, o1t, o1b, u0, 0, u1, 1)
		// Inner wall (facing inward)
		m.AddFlatQuad(i1b, i1t, i0t, i0b, u0, 0, u1, 1)
		// Top surface (+Y)
		m.AddFlatQuad(i0t, i1t, o1t, o0t, u0, 0, u1, 1)
		// Bottom surface (-Y)
		m.AddFlatQuad(o0b, o1b, i1b, i0b, u0, 0, u1, 1)
	}

	if capEnds {
		c0, s0 := math.Cos(a0), math.Sin(a0)
		o0b := mclsVec3{rxOut * c0, y0, rzOut * s0}
		o0t := mclsVec3{rxOut * c0, y1, rzOut * s0}
		i0b := mclsVec3{rxIn * c0, y0, rzIn * s0}
		i0t := mclsVec3{rxIn * c0, y1, rzIn * s0}
		m.AddFlatQuad(i0b, i0t, o0t, o0b, 0, 0, 1, 1)

		c1, s1 := math.Cos(a1), math.Sin(a1)
		o1b := mclsVec3{rxOut * c1, y0, rzOut * s1}
		o1t := mclsVec3{rxOut * c1, y1, rzOut * s1}
		i1b := mclsVec3{rxIn * c1, y0, rzIn * s1}
		i1t := mclsVec3{rxIn * c1, y1, rzIn * s1}
		m.AddFlatQuad(o1b, o1t, i1t, i1b, 0, 0, 1, 1)
	}
}

// mclsAddEllipticalDisk builds a solid elliptical slab from y0 to y1.
func mclsAddEllipticalDisk(m *mclsSubmesh, y0, y1, rx, rz, a0, a1 float64, segs int) {
	if segs < 3 || y1 <= y0 || rx <= 0 || rz <= 0 || a1 <= a0 {
		return
	}
	full := math.Abs((a1-a0)-2.0*math.Pi) < 1e-6

	cTop := m.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
	cBot := m.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
	topRing := make([]uint32, segs+1)
	botRing := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := a0 + (a1-a0)*float64(i)/float64(segs)
		c, s := math.Cos(t), math.Sin(t)
		px, pz := rx*c, rz*s
		topRing[i] = m.AddVertex(px, y1, pz, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		botRing[i] = m.AddVertex(px, y0, pz, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
	}

	for i := 0; i < segs; i++ {
		// Top (+Y): looking from +Y, angle increases from +X toward +Z (clockwise), so CCW is (center, i+1, i).
		m.AddTri(cTop, topRing[i+1], topRing[i])
		// Bottom (-Y): CCW from -Y is (center, i, i+1).
		m.AddTri(cBot, botRing[i], botRing[i+1])

		t0 := a0 + (a1-a0)*float64(i)/float64(segs)
		t1 := a0 + (a1-a0)*float64(i+1)/float64(segs)
		p0b := mclsVec3{rx * math.Cos(t0), y0, rz * math.Sin(t0)}
		p1b := mclsVec3{rx * math.Cos(t1), y0, rz * math.Sin(t1)}
		p1t := mclsVec3{rx * math.Cos(t1), y1, rz * math.Sin(t1)}
		p0t := mclsVec3{rx * math.Cos(t0), y1, rz * math.Sin(t0)}
		m.AddFlatQuad(p0b, p0t, p1t, p1b, float64(i)/float64(segs), 0, float64(i+1)/float64(segs), 1)
	}

	if !full {
		p0b := mclsVec3{rx * math.Cos(a0), y0, rz * math.Sin(a0)}
		p0t := mclsVec3{rx * math.Cos(a0), y1, rz * math.Sin(a0)}
		m.AddFlatQuad(mclsVec3{0, y0, 0}, mclsVec3{0, y1, 0}, p0t, p0b, 0, 0, 1, 1)

		p1b := mclsVec3{rx * math.Cos(a1), y0, rz * math.Sin(a1)}
		p1t := mclsVec3{rx * math.Cos(a1), y1, rz * math.Sin(a1)}
		m.AddFlatQuad(p1b, p1t, mclsVec3{0, y1, 0}, mclsVec3{0, y0, 0}, 0, 0, 1, 1)
	}
}

// mclsAddArchedBay builds a 3D Roman arcade bay spanning from p0 to p1 at height [y0, y1]
// with wall thickness depth directed inward along -outDir.
func mclsAddArchedBay(m *mclsSubmesh, p0, p1 mclsVec3, y0, y1, depth, pierFrac, archFrac float64, archSegs int) {
	span := mclsSub(p1, p0)
	bayW := mclsLen(span)
	bayH := y1 - y0
	if bayW < 1e-4 || bayH < 1e-4 || depth < 1e-4 {
		return
	}
	ux := mclsUnit(span)
	uy := mclsVec3{0, 1, 0}
	// Outward horizontal normal (p0 -> p1 goes clockwise from +X to +Z, so uy x ux points outward).
	uz := mclsUnit(mclsCross(uy, ux))

	pierW := bayW * pierFrac
	openW := bayW - 2.0*pierW
	if openW < bayW*0.2 {
		// Too narrow for an arch: solid wall block.
		mid := mclsScale(mclsAdd(p0, p1), 0.5)
		center := mclsAdd(mid, mclsAdd(mclsScale(uy, 0.5*(y0+y1)), mclsScale(uz, -0.5*depth)))
		mclsAddBoxOriented(m, center, ux, uy, uz, bayW, bayH, depth)
		return
	}

	archR := 0.5 * openW
	springY := y0 + bayH*archFrac - archR
	if springY < y0+bayH*0.22 {
		springY = y0 + bayH*0.22
		archR = math.Min(archR, y1-springY-bayH*0.12)
	}
	if archR < bayH*0.05 {
		archR = bayH * 0.05
	}
	archTopY := springY + archR
	if archTopY > y1-bayH*0.08 {
		archTopY = y1 - bayH*0.08
		archR = math.Max(0.05*bayH, archTopY-springY)
	}

	// Left and right full-height piers.
	pierMidY := 0.5 * (y0 + y1)
	leftCenter := mclsAdd(p0, mclsAdd(mclsScale(ux, 0.5*pierW), mclsAdd(mclsScale(uy, pierMidY), mclsScale(uz, -0.5*depth))))
	rightCenter := mclsAdd(p1, mclsAdd(mclsScale(ux, -0.5*pierW), mclsAdd(mclsScale(uy, pierMidY), mclsScale(uz, -0.5*depth))))
	mclsAddBoxOriented(m, leftCenter, ux, uy, uz, pierW, bayH, depth)
	mclsAddBoxOriented(m, rightCenter, ux, uy, uz, pierW, bayH, depth)

	// Segmented arch spandrel & intrados soffit above the opening.
	if archSegs < 4 {
		archSegs = 4
	}
	midBase := mclsScale(mclsAdd(p0, p1), 0.5)
	for s := 0; s < archSegs; s++ {
		a0 := math.Pi * (1.0 - float64(s)/float64(archSegs))
		a1 := math.Pi * (1.0 - float64(s+1)/float64(archSegs))
		x0Local := 0.5 * openW * math.Cos(a0)
		x1Local := 0.5 * openW * math.Cos(a1)
		ay0 := springY + archR*math.Sin(a0)
		ay1 := springY + archR*math.Sin(a1)

		pt := func(lx, ly, lz float64) mclsVec3 {
			return mclsAdd(midBase, mclsAdd(mclsScale(ux, lx), mclsAdd(mclsScale(uy, ly), mclsScale(uz, lz))))
		}

		// Front (+uz, lz=0) and back (-uz, lz=-depth) spandrel quads.
		fB0 := pt(x0Local, ay0, 0)
		fB1 := pt(x1Local, ay1, 0)
		fT1 := pt(x1Local, y1, 0)
		fT0 := pt(x0Local, y1, 0)

		bB0 := pt(x0Local, ay0, -depth)
		bB1 := pt(x1Local, ay1, -depth)
		bT1 := pt(x1Local, y1, -depth)
		bT0 := pt(x0Local, y1, -depth)

		u0 := float64(s) / float64(archSegs)
		u1 := float64(s+1) / float64(archSegs)

		// Front spandrel face (+uz)
		m.AddFlatQuad(fB1, fB0, fT0, fT1, u1, 0, u0, 1)
		// Back spandrel face (-uz)
		m.AddFlatQuad(bB0, bB1, bT1, bT0, u0, 0, u1, 1)
		// Top lintel face (+uy)
		m.AddFlatQuad(bT0, bT1, fT1, fT0, u0, 0, u1, 1)
		// Arch soffit underside (facing down/inward into the opening)
		m.AddFlatQuad(bB1, bB0, fB0, fB1, u1, 0, u0, 1)
	}
}

// mclsBuildRoman builds the classic elliptical multi-tier Roman Colosseum.
func mclsBuildRoman(cfg mclsNormalizedOpts, rng *mclsRNG, facade, seating, arena, accent *mclsSubmesh) {
	rx, rz, H := cfg.radiusX, cfg.radiusZ, cfg.height
	bays := cfg.bays
	tiers := cfg.tiers
	rows := cfg.seatRows

	arenaRX := rx * 0.46
	arenaRZ := rz * 0.46
	wallThick := math.Min(rx, rz) * 0.085
	plinthH := H * 0.04
	atticBaseY := H * 0.80
	tierSpanH := (atticBaseY - plinthH) / float64(tiers)
	corniceH := math.Min(tierSpanH*0.14, H*0.032)

	// 1. Grounded travertine stylobate / outer plinth ring (Y = 0..plinthH).
	mclsAddEllipticalRing(facade, 0, plinthH, rx-wallThick*1.25, rz-wallThick*1.25, rx+wallThick*0.15, rz+wallThick*0.15, 0, 2*math.Pi, bays*2, false)

	// 2. Stacked arched arcade tiers with engaged half-columns and projecting cornices.
	for t := 0; t < tiers; t++ {
		y0 := plinthH + float64(t)*tierSpanH
		y1 := y0 + tierSpanH - corniceH
		inset := float64(t) * wallThick * 0.04
		trx := rx - inset
		trz := rz - inset

		for b := 0; b < bays; b++ {
			a0 := 2.0 * math.Pi * float64(b) / float64(bays)
			a1 := 2.0 * math.Pi * float64(b+1) / float64(bays)
			p0 := mclsVec3{trx * math.Cos(a0), 0, trz * math.Sin(a0)}
			p1 := mclsVec3{trx * math.Cos(a1), 0, trz * math.Sin(a1)}
			mclsAddArchedBay(facade, p0, p1, y0, y1, wallThick, 0.22, 0.72, 6)

			// Engaged classical half-column at each pier junction.
			colR := math.Min(wallThick*0.24, mclsLen(mclsSub(p1, p0))*0.09)
			colPos := mclsVec3{(trx + colR*0.35) * math.Cos(a0), y0, (trz + colR*0.35) * math.Sin(a0)}
			colTop := mclsVec3{colPos.x, y1, colPos.z}
			mclsAddCylinder(facade, colPos, colTop, colR*1.05, colR*0.92, 8, false, true, true)
		}

		// Projecting cornice band between tiers.
		mclsAddEllipticalRing(facade, y1, y1+corniceH, trx-wallThick*1.05, trz-wallThick*1.05, trx+wallThick*0.20, trz+wallThick*0.20, 0, 2*math.Pi, bays*2, false)
	}

	// 3. Upper attic wall (Y = atticBaseY..H) with pilasters and top crowning cornice.
	atticInset := float64(tiers) * wallThick * 0.04
	arx := rx - atticInset
	arz := rz - atticInset
	crownH := H * 0.035
	mclsAddEllipticalRing(facade, atticBaseY, H-crownH, arx-wallThick*0.85, arz-wallThick*0.85, arx, arz, 0, 2*math.Pi, bays*2, false)
	mclsAddEllipticalRing(facade, H-crownH, H, arx-wallThick*0.95, arz-wallThick*0.95, arx+wallThick*0.22, arz+wallThick*0.22, 0, 2*math.Pi, bays*2, false)

	// Attic decorative bronze shields/medallions & velarium corbels (accent).
	for b := 0; b < bays; b++ {
		if b%2 != 0 {
			continue
		}
		am := 2.0 * math.Pi * (float64(b) + 0.5) / float64(bays)
		cm, sm := math.Cos(am), math.Sin(am)
		outDir := mclsUnit(mclsVec3{cm / arx, 0, sm / arz})
		sideDir := mclsUnit(mclsCross(mclsVec3{0, 1, 0}, outDir))
		medY := atticBaseY + 0.5*(H-crownH-atticBaseY)
		medSize := math.Min((H-atticBaseY)*0.38, wallThick*0.55)
		medCenter := mclsVec3{arx*cm + outDir.x*0.08*wallThick, medY, arz*sm + outDir.z*0.08*wallThick}
		mclsAddBoxOriented(accent, medCenter, sideDir, mclsVec3{0, 1, 0}, outDir, medSize, medSize, wallThick*0.14)
	}

	// 4. Sandy oval arena floor & podium retaining wall.
	arenaFloorH := H * 0.03
	mclsAddEllipticalDisk(arena, 0, arenaFloorH, arenaRX, arenaRZ, 0, 2*math.Pi, bays*2)
	podiumH := H * 0.14
	podiumThick := math.Min(rx, rz) * 0.045
	mclsAddEllipticalRing(facade, 0, podiumH, arenaRX, arenaRZ, arenaRX+podiumThick, arenaRZ+podiumThick, 0, 2*math.Pi, bays*2, false)

	// 5. Interior stepped radial seating cavea (seating).
	caveaInRX := arenaRX + podiumThick
	caveaInRZ := arenaRZ + podiumThick
	caveaOutRX := rx - wallThick*1.05
	caveaOutRZ := rz - wallThick*1.05
	seatBaseY := podiumH
	seatTopY := atticBaseY - corniceH - H*0.002 // clear of the plane of the top tier's lintels, which the last row runs under
	for r := 0; r < rows; r++ {
		f0 := float64(r) / float64(rows)
		f1 := float64(r+1) / float64(rows)
		rInX := caveaInRX + (caveaOutRX-caveaInRX)*f0
		rOutX := caveaInRX + (caveaOutRX-caveaInRX)*f1
		rInZ := caveaInRZ + (caveaOutRZ-caveaInRZ)*f0
		rOutZ := caveaInRZ + (caveaOutRZ-caveaInRZ)*f1
		yStep := seatBaseY + (seatTopY-seatBaseY)*f1
		// Grounded under-structure for the first and last rows so the bowl is solid from below.
		yBot := seatBaseY + (seatTopY-seatBaseY)*f0 - H*0.02
		if r == 0 || yBot < 0 {
			yBot = 0
		}
		mclsAddEllipticalRing(seating, yBot, yStep, rInX, rInZ, rOutX, rOutZ, 0, 2*math.Pi, bays*2, false)
	}

	// Radial stair dividers (scalaria) around the cavea.
	aisles := 8
	if bays >= 24 {
		aisles = 12
	}
	for a := 0; a < aisles; a++ {
		ang := 2.0 * math.Pi * float64(a) / float64(aisles)
		da := 0.018
		mclsAddEllipticalRing(seating, seatBaseY, seatTopY+H*0.012, caveaInRX, caveaInRZ, caveaOutRX, caveaOutRZ, ang-da, ang+da, 2, true)
	}

	// 6. Imperial podium box on the +Z minor axis facing the arena.
	boxAng := math.Pi * 0.5
	boxW := math.Min(rx, rz) * 0.24
	boxD := (caveaOutRZ - caveaInRZ) * 0.34
	boxZ := caveaInRZ + boxD*0.5
	boxBaseY := podiumH
	boxRoofY := podiumH + H*0.24
	// Crimson draped podium front & dais.
	mclsAddBox(accent, -boxW*0.5, boxBaseY, caveaInRZ-podiumThick*0.2, boxW*0.5, boxBaseY+H*0.075, boxZ+boxD*0.45)
	// Four marble columns supporting the imperial baldachin canopy.
	colR := boxW * 0.045
	for _, sx := range []float64{-0.42, 0.42} {
		for _, sz := range []float64{-0.35, 0.35} {
			cx := sx * boxW
			cz := boxZ + sz*boxD
			mclsAddCylinder(facade, mclsVec3{cx, boxBaseY + H*0.07, cz}, mclsVec3{cx, boxRoofY, cz}, colR, colR*0.9, 8, false, true, true)
		}
	}
	// Canopy entablature & crimson banner cornice.
	mclsAddBox(facade, -boxW*0.54, boxRoofY, boxZ-boxD*0.46, boxW*0.54, boxRoofY+H*0.035, boxZ+boxD*0.46)
	mclsAddBox(accent, -boxW*0.52, boxRoofY+H*0.035, boxZ-boxD*0.44, boxW*0.52, boxRoofY+H*0.06, boxZ+boxD*0.44)

	// Subtle deterministic stone bollards around the exterior piazza (uses rng so seed varies output).
	bollardCount := bays / 2
	if bollardCount < 6 {
		bollardCount = 6
	}
	for i := 0; i < bollardCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(bollardCount) + (rng.Float64()-0.5)*0.03
		bx := (rx + wallThick*0.65) * math.Cos(ang)
		bz := (rz + wallThick*0.65) * math.Sin(ang)
		bh := H * (0.045 + rng.Float64()*0.012)
		br := wallThick * 0.14
		mclsAddCylinder(facade, mclsVec3{bx, 0, bz}, mclsVec3{bx, bh, bz}, br, br*0.85, 6, true, true, true)
	}
	_ = boxAng
}

// mclsBuildRuined builds the iconic half-broken Roman Colosseum with intact northern multi-tier outer wall,
// jagged stepped collapse, exposed hypogeum floor walls, and scattered rubble.
func mclsBuildRuined(cfg mclsNormalizedOpts, rng *mclsRNG, facade, seating, arena, accent *mclsSubmesh) {
	rx, rz, H := cfg.radiusX, cfg.radiusZ, cfg.height
	bays := cfg.bays
	tiers := cfg.tiers
	rows := cfg.seatRows
	damage := cfg.damage

	arenaRX := rx * 0.46
	arenaRZ := rz * 0.46
	wallThick := math.Min(rx, rz) * 0.085
	plinthH := H * 0.04
	atticBaseY := H * 0.80
	tierSpanH := (atticBaseY - plinthH) / float64(tiers)
	corniceH := math.Min(tierSpanH*0.14, H*0.032)

	// Per-bay surviving tier count (0..tiers+1, where tiers+1 includes the attic wall up to H).
	// Northern hemisphere (sin(a) < 0, i.e. -Z) stays intact; southern hemisphere (+Z) collapses in jagged steps.
	bayMaxTier := make([]int, bays)
	for b := 0; b < bays; b++ {
		am := 2.0 * math.Pi * (float64(b) + 0.5) / float64(bays)
		// southness in [-1, 1]: -1 at north (-Z), +1 at south (+Z).
		southness := math.Sin(am)
		// Map damage [0..1] to how far north the collapse reaches.
		threshold := 0.85 - damage*1.35
		if southness < threshold {
			bayMaxTier[b] = tiers + 1 // full height including attic
		} else {
			progress := (southness - threshold) / math.Max(0.2, 1.0-threshold)
			jitter := (rng.Float64() - 0.5) * 0.35
			rem := float64(tiers+1) * (1.0 - progress*(0.55+0.45*damage) + jitter)
			lvl := int(math.Round(rem))
			if lvl < 1 {
				lvl = 1
			}
			if lvl > tiers+1 {
				lvl = tiers + 1
			}
			// Keep at least one fully intact northern anchor bay reaching exact H.
			bayMaxTier[b] = lvl
		}
	}
	// Guarantee at least 3 contiguous northern bays at full height (tiers+1) so Y reaches exact H.
	northBay := (3 * bays) / 4
	for d := -1; d <= 1; d++ {
		idx := (northBay + d + bays) % bays
		bayMaxTier[idx] = tiers + 1
	}

	// 1. Grounded outer plinth ring around the full perimeter.
	mclsAddEllipticalRing(facade, 0, plinthH, rx-wallThick*1.25, rz-wallThick*1.25, rx+wallThick*0.15, rz+wallThick*0.15, 0, 2*math.Pi, bays*2, false)

	// 2. Surviving outer facade arcades and stepped attic segments.
	crownH := H * 0.035
	for b := 0; b < bays; b++ {
		a0 := 2.0 * math.Pi * float64(b) / float64(bays)
		a1 := 2.0 * math.Pi * float64(b+1) / float64(bays)
		maxLvl := bayMaxTier[b]

		for t := 0; t < tiers && t < maxLvl; t++ {
			y0 := plinthH + float64(t)*tierSpanH
			y1 := y0 + tierSpanH - corniceH
			inset := float64(t) * wallThick * 0.04
			trx := rx - inset
			trz := rz - inset

			p0 := mclsVec3{trx * math.Cos(a0), 0, trz * math.Sin(a0)}
			p1 := mclsVec3{trx * math.Cos(a1), 0, trz * math.Sin(a1)}
			mclsAddArchedBay(facade, p0, p1, y0, y1, wallThick, 0.22, 0.72, 5)
			mclsAddEllipticalRing(facade, y1, y1+corniceH, trx-wallThick*1.05, trz-wallThick*1.05, trx+wallThick*0.18, trz+wallThick*0.18, a0, a1, 2, true)
		}

		if maxLvl > tiers {
			atticInset := float64(tiers) * wallThick * 0.04
			arx := rx - atticInset
			arz := rz - atticInset
			mclsAddEllipticalRing(facade, atticBaseY, H-crownH, arx-wallThick*0.85, arz-wallThick*0.85, arx, arz, a0, a1, 2, true)
			mclsAddEllipticalRing(facade, H-crownH, H, arx-wallThick*0.95, arz-wallThick*0.95, arx+wallThick*0.20, arz+wallThick*0.20, a0, a1, 2, true)

			// Intact bronze shield medallion on surviving attic bays.
			if b%2 == 0 {
				am := 0.5 * (a0 + a1)
				cm, sm := math.Cos(am), math.Sin(am)
				outDir := mclsUnit(mclsVec3{cm / arx, 0, sm / arz})
				sideDir := mclsUnit(mclsCross(mclsVec3{0, 1, 0}, outDir))
				medY := atticBaseY + 0.5*(H-crownH-atticBaseY)
				medSize := math.Min((H-atticBaseY)*0.36, wallThick*0.5)
				medCenter := mclsVec3{arx*cm + outDir.x*0.08*wallThick, medY, arz*sm + outDir.z*0.08*wallThick}
				mclsAddBoxOriented(accent, medCenter, sideDir, mclsVec3{0, 1, 0}, outDir, medSize, medSize, wallThick*0.14)
			}
		}
	}

	// 3. Exposed hypogeum subterranean labyrinth floor & partial reconstructed timber/sand deck.
	hypoFloorH := H * 0.018
	mclsAddEllipticalDisk(arena, 0, hypoFloorH, arenaRX, arenaRZ, 0, 2*math.Pi, bays*2)
	hypoWallH := H * 0.095
	hypoThick := math.Min(arenaRX, arenaRZ) * 0.045
	// Concentric hypogeum corridor rings (broken into passage segments).
	for _, frac := range []float64{0.35, 0.62, 0.86} {
		for s := 0; s < 6; s++ {
			a0 := 2.0*math.Pi*float64(s)/6.0 + 0.08
			a1 := 2.0*math.Pi*float64(s+1)/6.0 - 0.08
			mclsAddEllipticalRing(facade, hypoFloorH, hypoWallH, arenaRX*frac-hypoThick*0.5, arenaRZ*frac-hypoThick*0.5, arenaRX*frac+hypoThick*0.5, arenaRZ*frac+hypoThick*0.5, a0, a1, 4, true)
		}
	}
	// Central axial hypogeum corridor walls along X.
	mclsAddBox(facade, -arenaRX*0.85, hypoFloorH, -arenaRZ*0.14, arenaRX*0.85, hypoWallH, -arenaRZ*0.14+hypoThick)
	mclsAddBox(facade, -arenaRX*0.85, hypoFloorH, arenaRZ*0.14-hypoThick, arenaRX*0.85, hypoWallH, arenaRZ*0.14)

	// Partial reconstructed arena deck platform on the eastern end (+X).
	mclsAddEllipticalDisk(arena, hypoWallH, hypoWallH+H*0.025, arenaRX*0.96, arenaRZ*0.96, -0.45, 0.45, 8)
	// Timber/crimson walkway railing along reconstructed deck edge (accent).
	mclsAddBox(accent, arenaRX*0.35, hypoWallH+H*0.025, -arenaRZ*0.38, arenaRX*0.39, hypoWallH+H*0.085, arenaRZ*0.38)

	// 4. Stepped cavea seating following the surviving outer wall height per bay.
	podiumH := H * 0.13
	podiumThick := math.Min(rx, rz) * 0.045
	mclsAddEllipticalRing(facade, 0, podiumH, arenaRX, arenaRZ, arenaRX+podiumThick, arenaRZ+podiumThick, 0, 2*math.Pi, bays*2, false)

	caveaInRX := arenaRX + podiumThick
	caveaInRZ := arenaRZ + podiumThick
	caveaOutRX := rx - wallThick*1.05
	caveaOutRZ := rz - wallThick*1.05
	seatTopMax := atticBaseY - corniceH - H*0.002 // clear of the plane of the top tier's lintels, which the last row runs under

	for b := 0; b < bays; b++ {
		a0 := 2.0 * math.Pi * float64(b) / float64(bays)
		a1 := 2.0 * math.Pi * float64(b+1) / float64(bays)
		surviveFrac := float64(bayMaxTier[b]) / float64(tiers+1)
		maxRow := int(math.Ceil(float64(rows) * surviveFrac))
		if maxRow < 2 {
			maxRow = 2
		}
		for r := 0; r < maxRow; r++ {
			f0 := float64(r) / float64(rows)
			f1 := float64(r+1) / float64(rows)
			rInX := caveaInRX + (caveaOutRX-caveaInRX)*f0
			rOutX := caveaInRX + (caveaOutRX-caveaInRX)*f1
			rInZ := caveaInRZ + (caveaOutRZ-caveaInRZ)*f0
			rOutZ := caveaInRZ + (caveaOutRZ-caveaInRZ)*f1
			yStep := podiumH + (seatTopMax-podiumH)*f1
			yBot := podiumH + (seatTopMax-podiumH)*f0 - H*0.02
			if r == 0 || yBot < 0 {
				yBot = 0
			}
			mclsAddEllipticalRing(seating, yBot, yStep, rInX, rInZ, rOutX, rOutZ, a0, a1, 1, true)
		}
	}

	// 5. Scattered fallen travertine rubble blocks & broken column drums around collapsed zone.
	rubbleCount := int(14 + damage*34)
	for i := 0; i < rubbleCount; i++ {
		// Concentrate rubble in the southern collapsed hemisphere (+Z, angle 0..pi).
		ang := rng.Float64() * math.Pi
		radFrac := 0.72 + rng.Float64()*0.38
		px := rx * radFrac * math.Cos(ang)
		pz := rz * radFrac * math.Sin(ang)
		sx := wallThick * (0.35 + rng.Float64()*0.55)
		sy := wallThick * (0.25 + rng.Float64()*0.40)
		sz := wallThick * (0.35 + rng.Float64()*0.55)
		yaw := rng.Float64() * 2.0 * math.Pi
		ux := mclsVec3{math.Cos(yaw), 0, math.Sin(yaw)}
		uy := mclsVec3{0, 1, 0}
		uz := mclsVec3{-math.Sin(yaw), 0, math.Cos(yaw)}
		target := facade
		if i%3 == 0 {
			target = seating
		}
		mclsAddBoxOriented(target, mclsVec3{px, 0.5 * sy, pz}, ux, uy, uz, sx, sy, sz)
	}
}

// mclsBuildGreek builds a semicircular stepped stone hillside theater + circular orchestra + columned skene backdrop.
func mclsBuildGreek(cfg mclsNormalizedOpts, rng *mclsRNG, facade, seating, arena, accent *mclsSubmesh) {
	rx, rz, H := cfg.radiusX, cfg.radiusZ, cfg.height
	bays := cfg.bays
	rows := cfg.seatRows

	// Circular orchestra centered at origin.
	rOrch := math.Min(rx, rz) * 0.32
	orchH := H * 0.03
	mclsAddEllipticalDisk(arena, 0, orchH, rOrch, rOrch, 0, 2*math.Pi, bays)

	// Central thymele altar stone in the orchestra (accent).
	altarR := rOrch * 0.11
	mclsAddCylinder(accent, mclsVec3{0, orchH, 0}, mclsVec3{0, orchH + H*0.06, 0}, altarR*1.1, altarR, 8, true, true, true)

	// Semicircular bowl spans from aStart to aEnd around -Z (pi .. 2*pi, slightly wider at 195 deg).
	aStart := math.Pi - 0.13
	aEnd := 2.0*math.Pi + 0.13
	wallThick := math.Min(rx, rz) * 0.075
	bowlInRX := rOrch * 1.08
	bowlInRZ := rOrch * 1.08
	bowlOutRX := rx - wallThick
	bowlOutRZ := rz - wallThick
	bowlTopY := H * 0.92

	// Stepped semicircular seating rows (seating) with a mid-height diazoma walkway.
	diazomaRow := rows / 2
	for r := 0; r < rows; r++ {
		f0 := float64(r) / float64(rows)
		f1 := float64(r+1) / float64(rows)
		rInX := bowlInRX + (bowlOutRX-bowlInRX)*f0
		rOutX := bowlInRX + (bowlOutRX-bowlInRX)*f1
		rInZ := bowlInRZ + (bowlOutRZ-bowlInRZ)*f0
		rOutZ := bowlInRZ + (bowlOutRZ-bowlInRZ)*f1
		yStep := orchH + (bowlTopY-orchH)*f1
		if r == diazomaRow {
			// Wider horizontal walkway tier.
			yStep = orchH + (bowlTopY-orchH)*f0 + (bowlTopY-orchH)*0.04
		}
		mclsAddEllipticalRing(seating, 0, yStep, rInX, rInZ, rOutX, rOutZ, aStart, aEnd, bays, true)
	}

	// Radial stairways dividing the koilon into kerkides (wedges).
	stairs := 7
	for s := 1; s < stairs; s++ {
		ang := aStart + (aEnd-aStart)*float64(s)/float64(stairs)
		da := 0.02
		mclsAddEllipticalRing(facade, orchH, bowlTopY+H*0.015, bowlInRX, bowlInRZ, bowlOutRX, bowlOutRZ, ang-da, ang+da, 2, true)
	}

	// Curved outer retaining wall (analemma) rising to exact H.
	mclsAddEllipticalRing(facade, 0, H*0.985, bowlOutRX, bowlOutRZ, rx, rz, aStart, aEnd, bays, true)
	// Crown cornice along top of outer bowl wall.
	mclsAddEllipticalRing(accent, H*0.95, H, bowlOutRX-wallThick*0.15, bowlOutRZ-wallThick*0.15, rx+wallThick*0.15, rz+wallThick*0.15, aStart, aEnd, bays, true)

	// Columned skene stage building across the front (+Z side, facing -Z seating).
	skeneW := rx * 1.12
	skeneD := rz * 0.24
	skeneZ := rOrch + skeneD*0.55
	stageH := H * 0.14
	colTopY := H * 0.62
	entabTopY := H * 0.72
	pedPeakY := H * 0.88

	// Proskenion raised stage platform.
	mclsAddBox(facade, -skeneW*0.52, 0, skeneZ-skeneD*0.55, skeneW*0.52, stageH, skeneZ+skeneD*0.55)
	// Skene rear backdrop wall with 3 doorway gaps.
	wallZ0 := skeneZ + skeneD*0.18
	wallZ1 := skeneZ + skeneD*0.48
	doorW := skeneW * 0.11
	// 4 wall piers separating 3 stage doors.
	pierXs := [][2]float64{
		{-skeneW * 0.48, -skeneW*0.26 - doorW*0.5},
		{-skeneW*0.26 + doorW*0.5, -doorW * 0.5},
		{doorW * 0.5, skeneW*0.26 - doorW*0.5},
		{skeneW*0.26 + doorW*0.5, skeneW * 0.48},
	}
	for _, px := range pierXs {
		mclsAddBox(facade, px[0], stageH, wallZ0, px[1], colTopY, wallZ1)
	}
	// Door lintels above the 3 openings.
	mclsAddBox(facade, -skeneW*0.48, colTopY-H*0.09, wallZ0, skeneW*0.48, colTopY, wallZ1)

	// Front Doric colonnade along the proskenion.
	colCount := 8
	if bays >= 32 {
		colCount = 10
	}
	colR := math.Min(skeneW/float64(colCount)*0.16, skeneD*0.12)
	colZ := skeneZ - skeneD*0.36
	for i := 0; i < colCount; i++ {
		f := float64(i) / float64(colCount-1)
		cx := -skeneW*0.46 + f*(skeneW*0.92) + (rng.Float64()-0.5)*colR*0.04
		// Base plinth + shaft + capital.
		mclsAddBox(facade, cx-colR*1.3, stageH, colZ-colR*1.3, cx+colR*1.3, stageH+colR*0.7, colZ+colR*1.3)
		mclsAddCylinder(facade, mclsVec3{cx, stageH + colR*0.7, colZ}, mclsVec3{cx, colTopY - colR*0.8, colZ}, colR, colR*0.84, 10, false, true, true)
		mclsAddBox(facade, cx-colR*1.35, colTopY-colR*0.8, colZ-colR*1.35, cx+colR*1.35, colTopY, colZ+colR*1.35)
	}

	// Architrave & bronze frieze band (accent).
	mclsAddBox(facade, -skeneW*0.52, colTopY, skeneZ-skeneD*0.50, skeneW*0.52, entabTopY, skeneZ+skeneD*0.52)
	mclsAddBox(accent, -skeneW*0.53, colTopY+H*0.03, skeneZ-skeneD*0.52, skeneW*0.53, colTopY+H*0.065, skeneZ-skeneD*0.48)

	// Triangular pediment prism over the skene.
	pedZ0 := skeneZ - skeneD*0.50
	pedZ1 := skeneZ + skeneD*0.52
	pL0 := mclsVec3{-skeneW * 0.52, entabTopY, pedZ0}
	pR0 := mclsVec3{skeneW * 0.52, entabTopY, pedZ0}
	pT0 := mclsVec3{0, pedPeakY, pedZ0}
	pL1 := mclsVec3{-skeneW * 0.52, entabTopY, pedZ1}
	pR1 := mclsVec3{skeneW * 0.52, entabTopY, pedZ1}
	pT1 := mclsVec3{0, pedPeakY, pedZ1}
	// Front pediment (-Z) & back pediment (+Z)
	facade.AddFlatTri(pL0, pT0, pR0, 0, 0, 0.5, 1, 1, 0)
	facade.AddFlatTri(pR1, pT1, pL1, 0, 0, 0.5, 1, 1, 0)
	// Two roof slopes (accent terracotta/bronze roof)
	accent.AddFlatQuad(pL0, pL1, pT1, pT0, 0, 0, 1, 1)
	accent.AddFlatQuad(pT0, pT1, pR1, pR0, 0, 0, 1, 1)
}

// mclsBuildTournament builds a medieval octagonal timber-and-stone jousting amphitheater
// with covered royal viewing stands, pennants, and sand tilt list.
func mclsBuildTournament(cfg mclsNormalizedOpts, rng *mclsRNG, facade, seating, arena, accent *mclsSubmesh) {
	rx, rz, H := cfg.radiusX, cfg.radiusZ, cfg.height
	rows := cfg.seatRows

	const sides = 8
	arenaRX := rx * 0.56
	arenaRZ := rz * 0.56
	wallThick := math.Min(rx, rz) * 0.08
	curtainH := H * 0.52
	standTopY := H * 0.48

	// 1. Octagonal sand list arena floor (Y = 0..0.03*H).
	sandH := H * 0.03
	mclsAddEllipticalDisk(arena, 0, sandH, arenaRX, arenaRZ, math.Pi/8.0, 2*math.Pi+math.Pi/8.0, sides)

	// 2. Octagonal outer stone curtain wall with crenellations & 8 corner turret bastions.
	aOff := math.Pi / 8.0
	mclsAddEllipticalRing(facade, 0, curtainH, rx-wallThick, rz-wallThick, rx, rz, aOff, 2*math.Pi+aOff, sides, false)
	// Crenellations (merlons) along top of curtain wall.
	for i := 0; i < sides; i++ {
		a0 := aOff + 2.0*math.Pi*float64(i)/float64(sides)
		a1 := aOff + 2.0*math.Pi*float64(i+1)/float64(sides)
		p0 := mclsVec3{rx * math.Cos(a0), 0, rz * math.Sin(a0)}
		p1 := mclsVec3{rx * math.Cos(a1), 0, rz * math.Sin(a1)}

		// Corner stone bastion pier at p0.
		bastionR := wallThick * 0.92
		bastionH := H * 0.64
		mclsAddCylinder(facade, mclsVec3{p0.x, 0, p0.z}, mclsVec3{p0.x, bastionH, p0.z}, bastionR, bastionR*0.95, 8, true, true, true)
		// Conical timber cap on corner bastion.
		mclsAddCylinder(seating, mclsVec3{p0.x, bastionH, p0.z}, mclsVec3{p0.x, bastionH + H*0.14, p0.z}, bastionR*1.12, bastionR*0.05, 8, true, true, true)

		// Merlons along the wall span.
		ux := mclsUnit(mclsSub(p1, p0))
		uy := mclsVec3{0, 1, 0}
		uz := mclsUnit(mclsCross(uy, ux))
		spanLen := mclsLen(mclsSub(p1, p0))
		merlons := 5
		for k := 0; k < merlons; k++ {
			f := (float64(k) + 0.5) / float64(merlons)
			mp := mclsAdd(p0, mclsScale(ux, f*spanLen))
			mCenter := mclsAdd(mp, mclsAdd(mclsScale(uy, curtainH+H*0.03), mclsScale(uz, -wallThick*0.35)))
			mclsAddBoxOriented(facade, mCenter, ux, uy, uz, spanLen/float64(merlons)*0.55, H*0.06, wallThick*0.55)
		}
	}

	// 3. Interior octagonal tiered timber viewing stands (seating).
	standInRX := arenaRX
	standInRZ := arenaRZ
	standOutRX := rx - wallThick
	standOutRZ := rz - wallThick
	podiumH := H * 0.10
	mclsAddEllipticalRing(seating, 0, podiumH, standInRX, standInRZ, standInRX+wallThick*0.35, standInRZ+wallThick*0.35, aOff, 2*math.Pi+aOff, sides, false)
	for r := 0; r < rows; r++ {
		f0 := float64(r) / float64(rows)
		f1 := float64(r+1) / float64(rows)
		rInX := standInRX + (standOutRX-standInRX)*f0
		rOutX := standInRX + (standOutRX-standInRX)*f1
		rInZ := standInRZ + (standOutRZ-standInRZ)*f0
		rOutZ := standInRZ + (standOutRZ-standInRZ)*f1
		yStep := podiumH + (standTopY-podiumH)*f1
		yBot := podiumH + (standTopY-podiumH)*f0 - H*0.02
		if r == 0 || yBot < 0 {
			yBot = 0
		}
		mclsAddEllipticalRing(seating, yBot, yStep, rInX, rInZ, rOutX, rOutZ, aOff, 2*math.Pi+aOff, sides, false)
	}

	// 4. Covered royal viewing stands on +Z and -Z sides with pitched roofs & heraldic pennants reaching exact H.
	pavW := rx * 0.62
	pavD := (standOutRZ - standInRZ) * 0.88
	pavBaseY := standTopY
	pavEaveY := H * 0.74
	pavPeakY := H * 0.86
	postR := math.Min(pavW, pavD) * 0.045

	for _, zSign := range []float64{-1, 1} {
		zCenter := zSign * (standInRZ + pavD*0.52)
		z0 := zCenter - pavD*0.5
		z1 := zCenter + pavD*0.5

		// Timber pavilion support posts.
		for _, fx := range []float64{-0.46, -0.15, 0.15, 0.46} {
			for _, fz := range []float64{-0.42, 0.42} {
				px := fx * pavW
				pz := zCenter + fz*pavD
				mclsAddCylinder(seating, mclsVec3{px, podiumH, pz}, mclsVec3{px, pavEaveY, pz}, postR, postR*0.92, 6, true, true, true)
			}
		}

		// Heraldic front valance banner facing the arena (accent).
		faceZ := zCenter - zSign*pavD*0.48
		mclsAddBox(accent, -pavW*0.49, pavEaveY-H*0.08, faceZ-postR*0.6, pavW*0.49, pavEaveY, faceZ+postR*0.6)
		// Royal parapet drape along front of box.
		mclsAddBox(accent, -pavW*0.48, podiumH, faceZ-postR*0.5, pavW*0.48, podiumH+H*0.09, faceZ+postR*0.5)

		// Pitched pavilion roof (ridge along X).
		r00 := mclsVec3{-pavW * 0.54, pavEaveY, z0}
		r10 := mclsVec3{pavW * 0.54, pavEaveY, z0}
		r01 := mclsVec3{-pavW * 0.54, pavEaveY, z1}
		r11 := mclsVec3{pavW * 0.54, pavEaveY, z1}
		pk0 := mclsVec3{-pavW * 0.54, pavPeakY, zCenter}
		pk1 := mclsVec3{pavW * 0.54, pavPeakY, zCenter}

		// Roof slopes (accent canopy) & gables (seating timber).
		accent.AddFlatQuad(r00, pk0, pk1, r10, 0, 0, 1, 1)
		accent.AddFlatQuad(r11, pk1, pk0, r01, 0, 0, 1, 1)
		seating.AddFlatTri(r01, pk0, r00, 0, 0, 0.5, 1, 1, 0)
		seating.AddFlatTri(r10, pk1, r11, 0, 0, 0.5, 1, 1, 0)
		// Roof soffit underside.
		seating.AddFlatQuad(r00, r10, r11, r01, 0, 0, 1, 1)

		// Three tall heraldic pennant poles along the roof ridge reaching exact Y = H.
		for _, fx := range []float64{-0.42, 0.0, 0.42} {
			px := fx * pavW
			poleH := H
			if fx != 0 {
				poleH = H * (0.94 + rng.Float64()*0.04)
			}
			poleR := postR * 0.42
			mclsAddCylinder(seating, mclsVec3{px, pavPeakY - H*0.02, zCenter}, mclsVec3{px, poleH, zCenter}, poleR, poleR*0.7, 6, false, true, true)
			// Triangular fluttering heraldic pennant flag (double-sided thickness via two triangles).
			flagLen := pavW * 0.14
			flagH := H * 0.065
			flutter := (rng.Float64() - 0.5) * flagLen * 0.22
			pTop := mclsVec3{px, poleH - H*0.01, zCenter}
			pBot := mclsVec3{px, poleH - H*0.01 - flagH, zCenter}
			pTip := mclsVec3{px + flagLen, poleH - H*0.01 - flagH*0.5, zCenter + flutter}
			accent.AddFlatTri(pTop, pBot, pTip, 0, 1, 0, 0, 1, 0.5)
			accent.AddFlatTri(pTop, pTip, pBot, 0, 1, 1, 0.5, 0, 0)
		}
	}

	// 5. Central wooden jousting tilt barrier dividing the sand list along X.
	listLen := arenaRX * 1.25
	tiltH := H * 0.11
	tiltT := math.Min(rx, rz) * 0.018
	mclsAddBox(seating, -listLen*0.5, sandH, -tiltT*0.5, listLen*0.5, sandH+tiltH, tiltT*0.5)
	// Decorative heraldic shields along the tilt barrier (accent).
	shieldCount := 5
	for i := 0; i < shieldCount; i++ {
		sx := -listLen*0.40 + float64(i)/float64(shieldCount-1)*(listLen*0.80)
		sw := listLen * 0.055
		mclsAddBox(accent, sx-sw*0.5, sandH+tiltH*0.22, -tiltT*0.9, sx+sw*0.5, sandH+tiltH*0.88, tiltT*0.9)
	}
	_ = pavBaseY
}

// mclsBuildSciFi builds a sleek futuristic circular/elliptical holo-stadium with cantilevered
// armored roof ribs, glowing neon tier rings, and elevated energy arena floor.
func mclsBuildSciFi(cfg mclsNormalizedOpts, rng *mclsRNG, facade, seating, arena, accent *mclsSubmesh) {
	rx, rz, H := cfg.radiusX, cfg.radiusZ, cfg.height
	bays := cfg.bays
	tiers := cfg.tiers
	rows := cfg.seatRows

	arenaRX := rx * 0.44
	arenaRZ := rz * 0.44
	wallThick := math.Min(rx, rz) * 0.08
	shellTopY := H * 0.72

	// 1. Grounded armored base foundation ring (Y = 0..0.06*H).
	mclsAddEllipticalRing(facade, 0, H*0.06, arenaRX*0.85, arenaRZ*0.85, rx, rz, 0, 2*math.Pi, bays*2, false)

	// 2. Stepped faceted outer armored shell with recessed glowing neon tier rings.
	tierH := (shellTopY - H*0.06) / float64(tiers)
	for t := 0; t < tiers; t++ {
		y0 := H*0.06 + float64(t)*tierH
		y1 := y0 + tierH
		flare0 := 0.94 + 0.06*float64(t)/float64(tiers)
		flare1 := 0.94 + 0.06*float64(t+1)/float64(tiers)
		rOutX := rx * flare1
		rOutZ := rz * flare1
		rInX := rx*flare0 - wallThick
		rInZ := rz*flare0 - wallThick
		// Armored band.
		mclsAddEllipticalRing(facade, y0, y1-tierH*0.14, rInX, rInZ, rOutX, rOutZ, 0, 2*math.Pi, bays*2, false)
		// Glowing neon tier ring (accent, emissive).
		mclsAddEllipticalRing(accent, y1-tierH*0.14, y1, rOutX-wallThick*0.35, rOutZ-wallThick*0.35, rOutX+wallThick*0.12, rOutZ+wallThick*0.12, 0, 2*math.Pi, bays*2, false)
	}

	// 3. Cantilevered armored roof ribs curving upward & inward to an open oculus ring at exact Y = H.
	ribCount := bays / 2
	if ribCount < 8 {
		ribCount = 8
	}
	oculusRX := rx * 0.56
	oculusRZ := rz * 0.56
	ribSegs := 5
	ribW := math.Min(rx, rz) * 0.048
	ribH := H * 0.055

	for i := 0; i < ribCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(ribCount) + (rng.Float64()-0.5)*0.008
		ca, sa := math.Cos(ang), math.Sin(ang)
		outDir := mclsUnit(mclsVec3{ca, 0, sa})
		sideDir := mclsUnit(mclsCross(mclsVec3{0, 1, 0}, outDir))

		// Grounded exterior buttress fin anchored into the base ring up to shellTopY.
		finBot := mclsVec3{(rx + wallThick*0.25) * ca, H * 0.03, (rz + wallThick*0.25) * sa}
		finTop := mclsVec3{rx * ca, shellTopY, rz * sa}
		finMid := mclsScale(mclsAdd(finBot, finTop), 0.5)
		finAxis := mclsUnit(mclsSub(finTop, finBot))
		finNorm := mclsUnit(mclsCross(sideDir, finAxis))
		mclsAddBoxOriented(facade, finMid, sideDir, finAxis, finNorm, ribW*0.85, mclsLen(mclsSub(finTop, finBot)), wallThick*0.42)

		// Curved cantilevered roof rib segments from outer rim (shellTopY) to oculus (H - ribH*0.5).
		for s := 0; s < ribSegs; s++ {
			f0 := float64(s) / float64(ribSegs)
			f1 := float64(s+1) / float64(ribSegs)
			rx0 := rx + (oculusRX-rx)*f0
			rz0 := rz + (oculusRZ-rz)*f0
			rx1 := rx + (oculusRX-rx)*f1
			rz1 := rz + (oculusRZ-rz)*f1
			// Smooth arch curve peaking near the oculus rim.
			y0 := shellTopY + (H-ribH*0.5-shellTopY)*math.Sin(f0*math.Pi*0.5)
			y1 := shellTopY + (H-ribH*0.5-shellTopY)*math.Sin(f1*math.Pi*0.5)

			p0 := mclsVec3{rx0 * ca, y0, rz0 * sa}
			p1 := mclsVec3{rx1 * ca, y1, rz1 * sa}
			segDir := mclsUnit(mclsSub(p1, p0))
			segUp := mclsUnit(mclsCross(segDir, sideDir))
			segMid := mclsScale(mclsAdd(p0, p1), 0.5)
			segLen := mclsLen(mclsSub(p1, p0)) * 1.04
			mclsAddBoxOriented(facade, segMid, sideDir, segUp, segDir, ribW, ribH, segLen)
		}
	}

	// Crowning oculus armored ring & glowing inner neon halo reaching exact Y = H.
	mclsAddEllipticalRing(facade, H-ribH, H, oculusRX-wallThick*0.2, oculusRZ-wallThick*0.2, oculusRX+wallThick*0.45, oculusRZ+wallThick*0.45, 0, 2*math.Pi, bays*2, false)
	mclsAddEllipticalRing(accent, H-ribH*0.85, H-ribH*0.25, oculusRX-wallThick*0.32, oculusRZ-wallThick*0.32, oculusRX-wallThick*0.18, oculusRZ-wallThick*0.18, 0, 2*math.Pi, bays*2, false)

	// 4. Interior tiered futuristic seating decks (seating).
	seatInRX := arenaRX * 1.14
	seatInRZ := arenaRZ * 1.14
	seatOutRX := rx - wallThick*1.1
	seatOutRZ := rz - wallThick*1.1
	seatBaseY := H * 0.14
	seatTopY := shellTopY - H*0.04
	for r := 0; r < rows; r++ {
		f0 := float64(r) / float64(rows)
		f1 := float64(r+1) / float64(rows)
		rInX := seatInRX + (seatOutRX-seatInRX)*f0
		rOutX := seatInRX + (seatOutRX-seatInRX)*f1
		rInZ := seatInRZ + (seatOutRZ-seatInRZ)*f0
		rOutZ := seatInRZ + (seatOutRZ-seatInRZ)*f1
		yStep := seatBaseY + (seatTopY-seatBaseY)*f1
		yBot := seatBaseY + (seatTopY-seatBaseY)*f0 - H*0.02
		if r == 0 || yBot < H*0.06 {
			yBot = H * 0.06
		}
		mclsAddEllipticalRing(seating, yBot, yStep, rInX, rInZ, rOutX, rOutZ, 0, 2*math.Pi, bays*2, false)
	}

	// 5. Elevated energy arena floor & glowing perimeter energy moat (arena + accent).
	deckY0 := H * 0.06
	deckY1 := H * 0.11
	mclsAddEllipticalDisk(arena, deckY0, deckY1, arenaRX, arenaRZ, 0, 2*math.Pi, bays*2)
	// Glowing perimeter energy moat ring around the elevated arena deck.
	mclsAddEllipticalRing(accent, deckY0, deckY1+H*0.012, arenaRX, arenaRZ, arenaRX*1.09, arenaRZ*1.09, 0, 2*math.Pi, bays*2, false)
	// Central holo-projector ring embedded in the arena deck.
	mclsAddEllipticalRing(accent, deckY1, deckY1+H*0.015, arenaRX*0.26, arenaRZ*0.26, arenaRX*0.32, arenaRZ*0.32, 0, 2*math.Pi, bays, false)
}

func mclsTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mclsNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mclsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mclsRNG struct {
	state uint64
}

func mclsNewRNG(seed int64) *mclsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mclsRNG{state: s}
}

func (r *mclsRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mclsRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mclsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mclsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mclsCleanZero(v[0]), mclsCleanZero(v[1]), mclsCleanZero(v[2])}
}

func mclsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mclsParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mclsSRGBToLinear(float64(r) / 255.0),
		mclsSRGBToLinear(float64(g) / 255.0),
		mclsSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mclsSRGBToLinear(c float64) float64 {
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

func mclsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcolosseum-*.tmp")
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
