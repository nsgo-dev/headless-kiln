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
	mpirDefaultPreset       = "fishing"
	mpirDefaultLength       = 12.0
	mpirDefaultWidth        = 3.6
	mpirDefaultDeckHeight   = 1.4
	mpirDefaultPilingDepth  = 2.0
	mpirDefaultBays         = 5
	mpirDefaultLanternCount = 2
	mpirDefaultSegments     = 12
	mpirDefaultSeed         = int64(1)

	mpirMinBays         = 2
	mpirMaxBays         = 24
	mpirMinLanternCount = 0
	mpirMaxLanternCount = 16
	mpirMinSegments     = 6
	mpirMaxSegments     = 48
)

// MeshPierOptions configures BuildMeshPier and WriteMeshPierGLB.
type MeshPierOptions struct {
	Preset       string
	Length       float64
	Width        float64
	DeckHeight   float64
	PilingDepth  float64
	Bays         int
	LanternCount int
	Segments     int
	Seed         int64
	WoodColor    string
	PilingColor  string
	MetalColor   string
	RopeColor    string
	LightColor   string
}

// DefaultMeshPierOptions returns the default waterfront pier generator options.
func DefaultMeshPierOptions() MeshPierOptions {
	return MeshPierOptions{
		Preset:       mpirDefaultPreset,
		Length:       mpirDefaultLength,
		Width:        mpirDefaultWidth,
		DeckHeight:   mpirDefaultDeckHeight,
		PilingDepth:  mpirDefaultPilingDepth,
		Bays:         mpirDefaultBays,
		LanternCount: mpirDefaultLanternCount,
		Segments:     mpirDefaultSegments,
		Seed:         mpirDefaultSeed,
	}
}

// MeshPierReport summarizes a BuildMeshPier or WriteMeshPierGLB run.
type MeshPierReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Length       float64    `json:"length"`
	Width        float64    `json:"width"`
	DeckHeight   float64    `json:"deckHeight"`
	PilingDepth  float64    `json:"pilingDepth"`
	Bays         int        `json:"bays"`
	LanternCount int        `json:"lanternCount"`
	Segments     int        `json:"segments"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mpirPresetPalette struct {
	wood   string
	piling string
	metal  string
	rope   string
	light  string
}

func mpirPaletteForPreset(preset string) mpirPresetPalette {
	switch preset {
	case "boardwalk":
		return mpirPresetPalette{
			wood:   "#9e734c",
			piling: "#4a3c2e",
			metal:  "#2b3438",
			rope:   "#6b4932",
			light:  "#ffe6a8",
		}
	case "wharf":
		return mpirPresetPalette{
			wood:   "#8a8e92",
			piling: "#4a5256",
			metal:  "#4c5258",
			rope:   "#d4a418",
			light:  "#e8f4ff",
		}
	case "boathouse":
		return mpirPresetPalette{
			wood:   "#8b6240",
			piling: "#4c3b2c",
			metal:  "#3d4044",
			rope:   "#5b3a29",
			light:  "#ffd88c",
		}
	case "stone":
		return mpirPresetPalette{
			wood:   "#8d8c86",
			piling: "#535854",
			metal:  "#3c4246",
			rope:   "#706c64",
			light:  "#ff5a36",
		}
	default: // fishing
		return mpirPresetPalette{
			wood:   "#8c7258",
			piling: "#443c32",
			metal:  "#4e3d35",
			rope:   "#b89c6c",
			light:  "#ffcf78",
		}
	}
}

type mpirNormalizedOpts struct {
	preset       string
	length       float64
	width        float64
	deckHeight   float64
	pilingDepth  float64
	bays         int
	lanternCount int
	segments     int
	seed         int64
	woodColor    [3]float64
	pilingColor  [3]float64
	metalColor   [3]float64
	ropeColor    [3]float64
	lightColor   [3]float64
}

func mpirNormalizeOptions(opts MeshPierOptions) (mpirNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mpirDefaultPreset
	}
	switch preset {
	case "fishing", "boardwalk", "wharf", "boathouse", "stone":
	default:
		return mpirNormalizedOpts{}, fmt.Errorf("gen mesh pier: unsupported preset %q (want fishing, boardwalk, wharf, boathouse, or stone)", opts.Preset)
	}

	if !mpirIsFinite(opts.Length) || opts.Length <= 0 {
		return mpirNormalizedOpts{}, fmt.Errorf("gen mesh pier: length must be finite and > 0, got %v", opts.Length)
	}
	if !mpirIsFinite(opts.Width) || opts.Width <= 0 {
		return mpirNormalizedOpts{}, fmt.Errorf("gen mesh pier: width must be finite and > 0, got %v", opts.Width)
	}
	if !mpirIsFinite(opts.DeckHeight) || opts.DeckHeight <= 0 {
		return mpirNormalizedOpts{}, fmt.Errorf("gen mesh pier: deck-height must be finite and > 0, got %v", opts.DeckHeight)
	}
	if !mpirIsFinite(opts.PilingDepth) || opts.PilingDepth < 0 {
		return mpirNormalizedOpts{}, fmt.Errorf("gen mesh pier: piling-depth must be finite and >= 0, got %v", opts.PilingDepth)
	}
	if opts.Bays < mpirMinBays || opts.Bays > mpirMaxBays {
		return mpirNormalizedOpts{}, fmt.Errorf("gen mesh pier: bays must be in [%d, %d], got %d", mpirMinBays, mpirMaxBays, opts.Bays)
	}
	if opts.LanternCount < mpirMinLanternCount || opts.LanternCount > mpirMaxLanternCount {
		return mpirNormalizedOpts{}, fmt.Errorf("gen mesh pier: lantern-count must be in [%d, %d], got %d", mpirMinLanternCount, mpirMaxLanternCount, opts.LanternCount)
	}
	if opts.Segments < mpirMinSegments || opts.Segments > mpirMaxSegments {
		return mpirNormalizedOpts{}, fmt.Errorf("gen mesh pier: segments must be in [%d, %d], got %d", mpirMinSegments, mpirMaxSegments, opts.Segments)
	}

	pal := mpirPaletteForPreset(preset)
	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		rgb, err := mpirParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	woodColor, err := parseOrDefault(opts.WoodColor, pal.wood, "wood-color")
	if err != nil {
		return mpirNormalizedOpts{}, err
	}
	pilingColor, err := parseOrDefault(opts.PilingColor, pal.piling, "piling-color")
	if err != nil {
		return mpirNormalizedOpts{}, err
	}
	metalColor, err := parseOrDefault(opts.MetalColor, pal.metal, "metal-color")
	if err != nil {
		return mpirNormalizedOpts{}, err
	}
	ropeColor, err := parseOrDefault(opts.RopeColor, pal.rope, "rope-color")
	if err != nil {
		return mpirNormalizedOpts{}, err
	}
	lightColor, err := parseOrDefault(opts.LightColor, pal.light, "light-color")
	if err != nil {
		return mpirNormalizedOpts{}, err
	}

	return mpirNormalizedOpts{
		preset:       preset,
		length:       opts.Length,
		width:        opts.Width,
		deckHeight:   opts.DeckHeight,
		pilingDepth:  opts.PilingDepth,
		bays:         opts.Bays,
		lanternCount: opts.LanternCount,
		segments:     opts.Segments,
		seed:         opts.Seed,
		woodColor:    woodColor,
		pilingColor:  pilingColor,
		metalColor:   metalColor,
		ropeColor:    ropeColor,
		lightColor:   lightColor,
	}, nil
}

type mpirMaterials struct {
	deck   *mpirSubmesh
	piling *mpirSubmesh
	metal  *mpirSubmesh
	accent *mpirSubmesh
	light  *mpirSubmesh
}

// BuildMeshPier constructs a deterministic procedural waterfront pier, boardwalk, wharf, boathouse dock, or stone breakwater model.
func BuildMeshPier(opts MeshPierOptions) (*scenemodel.Built, MeshPierReport, error) {
	cfg, err := mpirNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPierReport{}, err
	}

	mats := &mpirMaterials{
		deck:   &mpirSubmesh{},
		piling: &mpirSubmesh{},
		metal:  &mpirSubmesh{},
		accent: &mpirSubmesh{},
		light:  &mpirSubmesh{},
	}
	rng := mpirNewRNG(cfg.seed)

	switch cfg.preset {
	case "fishing":
		mpirBuildFishing(cfg, rng, mats)
	case "boardwalk":
		mpirBuildBoardwalk(cfg, rng, mats)
	case "wharf":
		mpirBuildWharf(cfg, rng, mats)
	case "boathouse":
		mpirBuildBoathouse(cfg, rng, mats)
	case "stone":
		mpirBuildStone(cfg, rng, mats)
	}

	deckRough, deckMetal := float32(0.78), float32(0.02)
	pilingRough, pilingMetal := float32(0.42), float32(0.04)
	metalRough, metalMetal := float32(0.48), float32(0.82)
	accentRough, accentMetal := float32(0.84), float32(0.03)
	switch cfg.preset {
	case "boardwalk":
		deckRough = 0.72
		metalRough, metalMetal = 0.36, 0.86
	case "wharf":
		deckRough, deckMetal = 0.86, 0.04
		pilingRough, pilingMetal = 0.50, 0.25
		metalRough, metalMetal = 0.38, 0.88
		accentRough, accentMetal = 0.56, 0.08
	case "boathouse":
		deckRough = 0.76
		accentRough = 0.82
	case "stone":
		deckRough, deckMetal = 0.88, 0.02
		pilingRough, pilingMetal = 0.45, 0.02
		metalRough, metalMetal = 0.42, 0.84
		accentRough = 0.86
	}

	matDefs := []struct {
		sub *mpirSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.deck,
			mat: scenemodel.Material{
				Name: "pier_deck",
				BaseColor: math3d.Vec4{
					X: float32(cfg.woodColor[0]),
					Y: float32(cfg.woodColor[1]),
					Z: float32(cfg.woodColor[2]),
					W: 1.0,
				},
				Roughness: deckRough,
				Metallic:  deckMetal,
			},
		},
		{
			sub: mats.piling,
			mat: scenemodel.Material{
				Name: "pier_piling",
				BaseColor: math3d.Vec4{
					X: float32(cfg.pilingColor[0]),
					Y: float32(cfg.pilingColor[1]),
					Z: float32(cfg.pilingColor[2]),
					W: 1.0,
				},
				Roughness: pilingRough,
				Metallic:  pilingMetal,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name: "pier_metal",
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
				Name: "pier_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.ropeColor[0]),
					Y: float32(cfg.ropeColor[1]),
					Z: float32(cfg.ropeColor[2]),
					W: 1.0,
				},
				Roughness: accentRough,
				Metallic:  accentMetal,
			},
		},
		{
			sub: mats.light,
			mat: scenemodel.Material{
				Name: "pier_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0] * 1.6),
					Y: float32(cfg.lightColor[1] * 1.6),
					Z: float32(cfg.lightColor[2] * 1.6),
				},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pier")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPierReport{}, fmt.Errorf("gen mesh pier: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pier": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pier",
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

	rep := MeshPierReport{
		Preset:       cfg.preset,
		Length:       cfg.length,
		Width:        cfg.width,
		DeckHeight:   cfg.deckHeight,
		PilingDepth:  cfg.pilingDepth,
		Bays:         cfg.bays,
		LanternCount: cfg.lanternCount,
		Segments:     cfg.segments,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mpirCleanVec3(bMin),
		BoundsMax:    mpirCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPierGLB generates a procedural pier model and writes it atomically to outPath.
func WriteMeshPierGLB(outPath string, opts MeshPierOptions) (MeshPierReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPierReport{}, errors.New("gen mesh pier: output path is required")
	}

	built, rep, err := BuildMeshPier(opts)
	if err != nil {
		return MeshPierReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPierReport{}, fmt.Errorf("gen mesh pier: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPierReport{}, fmt.Errorf("gen mesh pier: mkdir: %w", err)
	}
	if err := mpirWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPierReport{}, fmt.Errorf("gen mesh pier: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mpirSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mpirSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpirSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpirNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpirSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mpirSubmesh) AddQuad(a, b, c, d mpirVec3, n mpirVec3, u0, v0, u1, v1 float64) {
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mpirVec3 struct {
	x, y, z float64
}

func mpirAdd(a, b mpirVec3) mpirVec3 { return mpirVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mpirSub(a, b mpirVec3) mpirVec3 { return mpirVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mpirScale(a mpirVec3, s float64) mpirVec3 { return mpirVec3{a.x * s, a.y * s, a.z * s} }

func mpirCross(a, b mpirVec3) mpirVec3 {
	return mpirVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mpirUnit(a mpirVec3) mpirVec3 {
	nx, ny, nz := mpirNormalize3(a.x, a.y, a.z)
	return mpirVec3{nx, ny, nz}
}

func mpirOrthoBasis(axis mpirVec3) (mpirVec3, mpirVec3, mpirVec3) {
	w := mpirUnit(axis)
	ref := mpirVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mpirVec3{1, 0, 0}
	}
	u := mpirUnit(mpirCross(ref, w))
	v := mpirUnit(mpirCross(w, u))
	return u, v, w
}

// mpirAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mpirAddBox(m *mpirSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Y top
	m.AddQuad(
		mpirVec3{x0, y1, z0}, mpirVec3{x0, y1, z1}, mpirVec3{x1, y1, z1}, mpirVec3{x1, y1, z0},
		mpirVec3{0, 1, 0}, 0, 0, sz, sx,
	)
	// -Y bottom
	m.AddQuad(
		mpirVec3{x0, y0, z1}, mpirVec3{x0, y0, z0}, mpirVec3{x1, y0, z0}, mpirVec3{x1, y0, z1},
		mpirVec3{0, -1, 0}, 0, 0, sz, sx,
	)
	// +Z front
	m.AddQuad(
		mpirVec3{x0, y0, z1}, mpirVec3{x1, y0, z1}, mpirVec3{x1, y1, z1}, mpirVec3{x0, y1, z1},
		mpirVec3{0, 0, 1}, 0, 0, sx, sy,
	)
	// -Z back
	m.AddQuad(
		mpirVec3{x1, y0, z0}, mpirVec3{x0, y0, z0}, mpirVec3{x0, y1, z0}, mpirVec3{x1, y1, z0},
		mpirVec3{0, 0, -1}, 0, 0, sx, sy,
	)
	// +X right
	m.AddQuad(
		mpirVec3{x1, y0, z1}, mpirVec3{x1, y0, z0}, mpirVec3{x1, y1, z0}, mpirVec3{x1, y1, z1},
		mpirVec3{1, 0, 0}, 0, 0, sz, sy,
	)
	// -X left
	m.AddQuad(
		mpirVec3{x0, y0, z0}, mpirVec3{x0, y0, z1}, mpirVec3{x0, y1, z1}, mpirVec3{x0, y1, z0},
		mpirVec3{-1, 0, 0}, 0, 0, sz, sy,
	)
}

// mpirAddBeam adds a rectangular timber or steel beam oriented along p0 -> p1.
func mpirAddBeam(m *mpirSubmesh, p0, p1 mpirVec3, width, height float64) {
	axis := mpirSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || width <= 0 || height <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mpirOrthoBasis(axis)
	hw, hh := width*0.5, height*0.5

	corner := func(base mpirVec3, su, sv float64) mpirVec3 {
		return mpirAdd(base, mpirAdd(mpirScale(uAxis, su*hw), mpirScale(vAxis, sv*hh)))
	}

	c000 := corner(p0, -1, -1)
	c100 := corner(p0, 1, -1)
	c110 := corner(p0, 1, 1)
	c010 := corner(p0, -1, 1)

	c001 := corner(p1, -1, -1)
	c101 := corner(p1, 1, -1)
	c111 := corner(p1, 1, 1)
	c011 := corner(p1, -1, 1)

	// +u side
	m.AddQuad(c100, c110, c111, c101, uAxis, 0, 0, height, length)
	// -u side
	m.AddQuad(c010, c000, c001, c011, mpirScale(uAxis, -1), 0, 0, height, length)
	// +v side
	m.AddQuad(c110, c010, c011, c111, vAxis, 0, 0, width, length)
	// -v side
	m.AddQuad(c000, c100, c101, c001, mpirScale(vAxis, -1), 0, 0, width, length)
	// start cap (-w)
	m.AddQuad(c000, c010, c110, c100, mpirScale(wAxis, -1), 0, 0, height, width)
	// end cap (+w)
	m.AddQuad(c101, c111, c011, c001, wAxis, 0, 0, height, width)
}

// mpirAddCylinder adds an oriented cylinder/frustum from p0 to p1 with outward normals and UVs.
func mpirAddCylinder(m *mpirSubmesh, p0, p1 mpirVec3, r0, r1 float64, sides int, flatSides, capStart, capEnd bool) {
	axis := mpirSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mpirOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mpirVec3, rad, angle float64) mpirVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mpirAdd(base, mpirAdd(mpirScale(uAxis, rad*c), mpirScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mpirVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mpirAdd(mpirScale(uAxis, c), mpirScale(vAxis, s))
		return mpirUnit(mpirAdd(mpirScale(radDir, nr), mpirScale(wAxis, nw)))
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
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, length)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, length)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, length)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, length)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mpirScale(wAxis, -1)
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

// mpirAddSphere adds a UV ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func mpirAddSphere(m *mpirSubmesh, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	if rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}

	ptNorm := func(phi, theta float64) (mpirVec3, mpirVec3) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := mpirVec3{
			x: cx + rx*sp*ct,
			y: cy + ry*cp,
			z: cz + rz*sp*st,
		}
		n := mpirUnit(mpirVec3{
			x: sp * ct / rx,
			y: cp / ry,
			z: sp * st / rz,
		})
		return p, n
	}

	for r := 0; r < rings; r++ {
		phi0 := math.Pi * float64(r) / float64(rings)
		phi1 := math.Pi * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00, n00 := ptNorm(phi0, t0)
			p10, n10 := ptNorm(phi0, t1)
			p11, n11 := ptNorm(phi1, t1)
			p01, n01 := ptNorm(phi1, t0)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			if r > 0 {
				m.AddTri(va, vb, vc)
			}
			if r < rings-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// mpirAddTorus builds a closed torus ring centered at center with normal along axis.
func mpirAddTorus(m *mpirSubmesh, center, axis mpirVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mpirOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mpirVec3, mpirVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mpirAdd(mpirScale(uAxis, ca), mpirScale(vAxis, sa))
		n := mpirUnit(mpirAdd(mpirScale(radDir, cb), mpirScale(wAxis, sb)))
		p := mpirAdd(center, mpirAdd(mpirScale(radDir, majorR+minorR*cb), mpirScale(wAxis, minorR*sb)))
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

// mpirAddRope builds a sagging catenary rope between p0 and p1.
func mpirAddRope(m *mpirSubmesh, p0, p1 mpirVec3, sag, radius float64, segs, radialSegs int) {
	if segs < 2 || radius <= 0 {
		return
	}
	if radialSegs < 5 {
		radialSegs = 5
	}
	pts := make([]mpirVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		pts[i] = mpirVec3{
			x: p0.x + (p1.x-p0.x)*t,
			y: p0.y + (p1.y-p0.y)*t - sag*4.0*t*(1.0-t),
			z: p0.z + (p1.z-p0.z)*t,
		}
	}
	for i := 0; i < segs; i++ {
		mpirAddCylinder(m, pts[i], pts[i+1], radius, radius, radialSegs, false, i == 0, i == segs-1)
	}
}

// mpirAddPlankedDeck adds transverse weathered timber planks from z0 to z1, centered at cx with total width w.
func mpirAddPlankedDeck(m *mpirSubmesh, cx, deckY, z0, z1, width, plankThick, plankPitch, gap float64, rng *mpirRNG) {
	span := z1 - z0
	if span <= 0 || width <= 0 || plankPitch <= gap {
		return
	}
	count := int(math.Max(1, math.Round(span/plankPitch)))
	actualPitch := span / float64(count)
	plankDepth := actualPitch - gap
	if plankDepth < actualPitch*0.5 {
		plankDepth = actualPitch * 0.85
	}
	for i := 0; i < count; i++ {
		zc := z0 + (float64(i)+0.5)*actualPitch
		yJitter := (rng.Float64() - 0.5) * 0.008
		wJitter := (rng.Float64() - 0.5) * 0.025
		mpirAddBox(m, cx, deckY-plankThick*0.5+yJitter, zc, width+wJitter, plankThick, plankDepth)
	}
}

// mpirAddPilingRow adds a transverse row of pilings with optional barnacle collars, cap beam, and X cross-bracing.
func mpirAddPilingRow(mats *mpirMaterials, z, width, deckY, pilingDepth, radius float64, cols, segs int, barnacles, crossBrace bool, rng *mpirRNG) {
	if cols < 2 {
		cols = 2
	}
	edgeInset := math.Min(0.32, width*0.14)
	span := width - 2*edgeInset
	if span < 0.2 {
		span = width * 0.7
	}

	xs := make([]float64, cols)
	for c := 0; c < cols; c++ {
		t := float64(c) / float64(cols-1)
		xs[c] = -span*0.5 + t*span
	}

	capH := 0.18
	capY := deckY - 0.08 - capH*0.5
	for _, x := range xs {
		rJitter := radius * (0.95 + rng.Float64()*0.10)
		mpirAddCylinder(mats.piling,
			mpirVec3{x, -pilingDepth, z},
			mpirVec3{x, deckY - 0.08, z},
			rJitter*1.06, rJitter, segs, false, true, true)
		if barnacles && pilingDepth > 0 {
			// Wet barnacle/algae encrustation collar around waterline Y = 0.
			bBot := math.Max(-pilingDepth, -0.38)
			bTop := math.Min(deckY-0.20, 0.24)
			if bTop > bBot+0.05 {
				mpirAddCylinder(mats.piling,
					mpirVec3{x, bBot, z},
					mpirVec3{x, bTop, z},
					rJitter*1.16, rJitter*1.10, segs, true, true, true)
			}
		}
	}

	// Transverse timber cap beam tying the piling row together.
	mpirAddBox(mats.piling, 0, capY, z, width*0.98, capH, radius*2.1)

	// Diagonal X cross-bracing between adjacent pilings above waterline.
	if crossBrace && deckY > 0.55 {
		yLow := math.Max(-pilingDepth*0.25, 0.08)
		yHigh := deckY - 0.28
		if yHigh > yLow+0.25 {
			for c := 0; c < cols-1; c++ {
				xL, xR := xs[c], xs[c+1]
				mpirAddBeam(mats.piling, mpirVec3{xL, yLow, z - radius*0.7}, mpirVec3{xR, yHigh, z - radius*0.7}, 0.08, 0.14)
				mpirAddBeam(mats.piling, mpirVec3{xR, yLow, z + radius*0.7}, mpirVec3{xL, yHigh, z + radius*0.7}, 0.08, 0.14)
			}
		}
	}
}

// mpirAddLanternPost builds a timber or iron lantern post with bracket arm, metal cage, and emissive glass core.
func mpirAddLanternPost(mats *mpirMaterials, x, deckY, z, postH, armDirX float64, segs int, timberPost bool) {
	postSegs := mpirClampInt(segs, 6, 16)
	postSub := mats.metal
	if timberPost {
		postSub = mats.piling
	}
	mpirAddCylinder(postSub,
		mpirVec3{x, deckY, z},
		mpirVec3{x, deckY + postH, z},
		0.075, 0.058, postSegs, false, true, true)
	// Post cap.
	mpirAddBox(mats.metal, x, deckY+postH+0.03, z, 0.16, 0.06, 0.16)

	// Iron overhang arm and diagonal brace.
	armLen := 0.42
	armY := deckY + postH - 0.14
	tipX := x + armDirX*armLen
	mpirAddBeam(mats.metal, mpirVec3{x, armY, z}, mpirVec3{tipX, armY, z}, 0.04, 0.04)
	mpirAddBeam(mats.metal, mpirVec3{x, armY - 0.26, z}, mpirVec3{x + armDirX*armLen*0.65, armY, z}, 0.03, 0.03)

	// Hanging lantern housing + emissive glass core.
	topY := armY - 0.06
	botY := topY - 0.30
	mpirAddCylinder(mats.metal, mpirVec3{tipX, armY, z}, mpirVec3{tipX, topY, z}, 0.014, 0.014, 6, false, true, true)
	mpirAddCylinder(mats.metal, mpirVec3{tipX, topY, z}, mpirVec3{tipX, topY + 0.08, z}, 0.13, 0.025, 6, true, true, true)
	mpirAddCylinder(mats.metal, mpirVec3{tipX, botY - 0.04, z}, mpirVec3{tipX, botY, z}, 0.09, 0.11, 6, true, true, true)
	mpirAddCylinder(mats.light, mpirVec3{tipX, botY, z}, mpirVec3{tipX, topY, z}, 0.075, 0.09, 6, true, true, true)
}

// mpirBuildFishing constructs a weathered wooden fishing pier with planked timber deck,
// barnacle-stained pilings with cross-bracing, rope-strung mooring bollards, wooden railing, and end lantern posts.
func mpirBuildFishing(cfg mpirNormalizedOpts, rng *mpirRNG, mats *mpirMaterials) {
	L, W, H, D := cfg.length, cfg.width, cfg.deckHeight, cfg.pilingDepth
	segs := cfg.segments

	// Planks & longitudinal stringers.
	plankThick := 0.08
	mpirAddPlankedDeck(mats.deck, 0, H, 0, L, W, plankThick, 0.24, 0.022, rng)

	stringerCount := 3
	if W > 4.2 {
		stringerCount = 4
	}
	for i := 0; i < stringerCount; i++ {
		t := float64(i) / float64(stringerCount-1)
		sx := -W*0.42 + t*W*0.84
		mpirAddBox(mats.piling, sx, H-plankThick-0.11, L*0.5, 0.14, 0.22, L*0.99)
	}
	// Edge curb fascia beams.
	for _, side := range []float64{-1, 1} {
		mpirAddBox(mats.deck, side*(W*0.5-0.06), H+0.04, L*0.5, 0.11, 0.08, L)
	}

	// Pilings and X cross-bracing at each bay.
	pilingCols := 2
	if W >= 4.5 {
		pilingCols = 3
	}
	pilingR := math.Min(0.16, W*0.048)
	bayStep := L / float64(cfg.bays)
	bollardZ := make([]float64, 0, cfg.bays+1)
	for b := 0; b <= cfg.bays; b++ {
		z := float64(b) * bayStep
		if b == 0 {
			z = math.Min(0.35, bayStep*0.25)
		} else if b == cfg.bays {
			z = L - math.Min(0.35, bayStep*0.25)
		}
		mpirAddPilingRow(mats, z, W, H, D, pilingR, pilingCols, segs, true, true, rng)
		bollardZ = append(bollardZ, z)
	}

	// Mooring bollards along both edges with iron caps and drooping mooring ropes.
	bollardH := 0.72
	bollardX := W*0.5 - 0.22
	for _, side := range []float64{-1, 1} {
		bx := side * bollardX
		for i, z := range bollardZ {
			postTop := H + bollardH + (rng.Float64()-0.5)*0.04
			mpirAddCylinder(mats.piling,
				mpirVec3{bx, H, z},
				mpirVec3{bx, postTop, z},
				pilingR*0.88, pilingR*0.82, segs, false, true, true)
			// Rusted iron cap and collar band.
			mpirAddCylinder(mats.metal,
				mpirVec3{bx, postTop - 0.02, z},
				mpirVec3{bx, postTop + 0.05, z},
				pilingR*0.92, pilingR*0.76, segs, false, true, true)
			mpirAddTorus(mats.accent, mpirVec3{bx, H + bollardH*0.62, z}, mpirVec3{0, 1, 0}, pilingR*0.92, 0.028, mpirClampInt(segs, 8, 18), 6)

			if i > 0 {
				prevZ := bollardZ[i-1]
				p0 := mpirVec3{bx, H + bollardH*0.62, prevZ}
				p1 := mpirVec3{bx, H + bollardH*0.62, z}
				sag := math.Min(0.28, (z-prevZ)*0.11)
				mpirAddRope(mats.accent, p0, p1, sag, 0.024, 8, 6)
			}
		}
	}

	// Wooden railing along the left (-X) side.
	railX := -W*0.5 + 0.12
	railH := 0.96
	for _, z := range bollardZ {
		mpirAddBox(mats.deck, railX, H+railH*0.5, z, 0.10, railH, 0.10)
	}
	mpirAddBox(mats.deck, railX, H+railH, L*0.5, 0.13, 0.07, L-0.3)
	mpirAddBox(mats.deck, railX, H+railH*0.52, L*0.5, 0.08, 0.06, L-0.3)

	// Lantern posts starting from the seaward end.
	if cfg.lanternCount > 0 {
		for i := 0; i < cfg.lanternCount; i++ {
			var z float64
			if cfg.lanternCount == 1 {
				z = L - 0.45
			} else {
				t := float64(i) / float64(cfg.lanternCount-1)
				z = 0.8 + t*(L-1.25)
			}
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			lx := side * (W*0.5 - 0.22)
			mpirAddLanternPost(mats, lx, H, z, 2.35, -side, segs, true)
		}
	}
}

// mpirAddBench builds a Victorian/boardwalk slatted wooden bench with cast-iron frame.
func mpirAddBench(mats *mpirMaterials, cx, deckY, cz, faceDirX float64) {
	benchLen := 1.45
	seatY := deckY + 0.44
	// Cast-iron legs & side armrests.
	for _, dz := range []float64{-benchLen * 0.42, benchLen * 0.42} {
		mpirAddBox(mats.metal, cx-faceDirX*0.18, deckY+0.22, cz+dz, 0.06, 0.44, 0.06)
		mpirAddBox(mats.metal, cx+faceDirX*0.18, deckY+0.22, cz+dz, 0.06, 0.44, 0.06)
		mpirAddBox(mats.metal, cx, seatY, cz+dz, 0.44, 0.05, 0.05)
		mpirAddBox(mats.metal, cx-faceDirX*0.20, seatY+0.22, cz+dz, 0.05, 0.44, 0.05)
		mpirAddBox(mats.metal, cx, seatY+0.18, cz+dz, 0.42, 0.04, 0.05)
	}
	// Slatted timber seat and backrest.
	for i := 0; i < 4; i++ {
		off := -0.15 + float64(i)*0.10
		mpirAddBox(mats.accent, cx+faceDirX*off, seatY+0.03, cz, 0.075, 0.035, benchLen)
	}
	for i := 0; i < 3; i++ {
		by := seatY + 0.14 + float64(i)*0.11
		mpirAddBox(mats.accent, cx-faceDirX*0.18, by, cz, 0.035, 0.075, benchLen)
	}
}

// mpirAddGlobeLamp builds a vintage Victorian globe streetlamp.
func mpirAddGlobeLamp(mats *mpirMaterials, x, deckY, z float64, segs int) {
	postSegs := mpirClampInt(segs, 8, 20)
	// Ornate cast-iron pedestal base.
	mpirAddCylinder(mats.metal, mpirVec3{x, deckY, z}, mpirVec3{x, deckY + 0.28, z}, 0.16, 0.12, postSegs, false, true, true)
	mpirAddCylinder(mats.metal, mpirVec3{x, deckY + 0.28, z}, mpirVec3{x, deckY + 0.52, z}, 0.12, 0.075, postSegs, false, true, true)
	// Fluted shaft.
	mpirAddCylinder(mats.metal, mpirVec3{x, deckY + 0.52, z}, mpirVec3{x, deckY + 2.55, z}, 0.068, 0.045, postSegs, false, true, true)
	// Capital collar & globe gallery.
	mpirAddCylinder(mats.metal, mpirVec3{x, deckY + 2.50, z}, mpirVec3{x, deckY + 2.66, z}, 0.05, 0.13, postSegs, false, true, true)
	// Emissive glass globe + top finial.
	globeY := deckY + 2.86
	mpirAddSphere(mats.light, x, globeY, z, 0.19, 0.21, 0.19, postSegs, 8)
	mpirAddCylinder(mats.metal, mpirVec3{x, globeY + 0.19, z}, mpirVec3{x, globeY + 0.30, z}, 0.07, 0.012, 8, false, true, true)
}

// mpirBuildBoardwalk constructs a wide Victorian seaside promenade pier with ornate iron balustrades,
// vintage globe streetlamps, wooden benches, and an octagonal end pavilion gazebo.
func mpirBuildBoardwalk(cfg mpirNormalizedOpts, rng *mpirRNG, mats *mpirMaterials) {
	L, W, H, D := cfg.length, cfg.width, cfg.deckHeight, cfg.pilingDepth
	segs := cfg.segments

	// Promenade planked deck + widened end plaza.
	plazaLen := math.Min(L*0.32, math.Max(W*1.05, 3.2))
	walkLen := math.Max(1.0, L-plazaLen)
	plazaW := W * 1.38
	plankThick := 0.09

	mpirAddPlankedDeck(mats.deck, 0, H, 0, walkLen, W, plankThick, 0.22, 0.014, rng)
	mpirAddPlankedDeck(mats.deck, 0, H, walkLen, L, plazaW, plankThick, 0.22, 0.014, rng)

	// Decorative skirt fascia trim along boardwalk edges.
	for _, side := range []float64{-1, 1} {
		mpirAddBox(mats.accent, side*(W*0.5+0.04), H-0.14, walkLen*0.5, 0.08, 0.28, walkLen)
		mpirAddBox(mats.accent, side*(plazaW*0.5+0.04), H-0.14, walkLen+plazaLen*0.5, 0.08, 0.28, plazaLen)
	}
	mpirAddBox(mats.accent, 0, H-0.14, L+0.04, plazaW+0.16, 0.28, 0.08)

	// Substructure pilings and cross-bracing.
	pilingR := math.Min(0.15, W*0.042)
	bayStep := L / float64(cfg.bays)
	for b := 0; b <= cfg.bays; b++ {
		z := float64(b) * bayStep
		if b == 0 {
			z = math.Min(0.35, bayStep*0.25)
		} else if b == cfg.bays {
			z = L - math.Min(0.4, bayStep*0.25)
		}
		rowW := W
		cols := 3
		if z >= walkLen-0.1 {
			rowW = plazaW
			cols = 4
		}
		mpirAddPilingRow(mats, z, rowW, H, D, pilingR, cols, segs, false, true, rng)
	}

	// Victorian ornate iron balustrades along both sides of the promenade.
	railH := 1.02
	for _, side := range []float64{-1, 1} {
		rx := side * (W*0.5 - 0.10)
		mpirAddBox(mats.metal, rx, H+railH, walkLen*0.5, 0.08, 0.055, walkLen)
		mpirAddBox(mats.metal, rx, H+0.12, walkLen*0.5, 0.06, 0.045, walkLen)
		mpirAddBox(mats.metal, rx, H+railH-0.14, walkLen*0.5, 0.045, 0.035, walkLen)

		// Newel posts and vertical balusters with decorative ring medallions.
		newelCount := mpirClampInt(int(math.Round(walkLen/2.2)), 2, 14)
		newelStep := walkLen / float64(newelCount)
		for i := 0; i <= newelCount; i++ {
			nz := float64(i) * newelStep
			mpirAddCylinder(mats.metal, mpirVec3{rx, H, nz}, mpirVec3{rx, H + railH + 0.08, nz}, 0.055, 0.045, 8, false, true, true)
			mpirAddSphere(mats.metal, rx, H+railH+0.13, nz, 0.06, 0.06, 0.06, 8, 6)
			if i < newelCount {
				midZ := nz + newelStep*0.5
				mpirAddTorus(mats.metal, mpirVec3{rx, H + railH*0.52, midZ}, mpirVec3{1, 0, 0}, 0.16, 0.018, 12, 5)
				balCount := mpirClampInt(int(math.Round(newelStep/0.28)), 3, 10)
				for k := 1; k < balCount; k++ {
					bz := nz + newelStep*float64(k)/float64(balCount)
					mpirAddCylinder(mats.metal, mpirVec3{rx, H + 0.12, bz}, mpirVec3{rx, H + railH, bz}, 0.015, 0.015, 6, false, false, false)
				}
			}
		}
	}

	// Vintage globe streetlamps along the promenade.
	if cfg.lanternCount > 0 {
		for i := 0; i < cfg.lanternCount; i++ {
			t := (float64(i) + 0.5) / float64(cfg.lanternCount)
			lz := 0.6 + t*math.Max(0.5, walkLen-1.2)
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			mpirAddGlobeLamp(mats, side*(W*0.5-0.22), H, lz, segs)
		}
	}

	// Wooden promenade benches facing inward.
	benchSlots := mpirClampInt(int(walkLen/4.0), 1, 4)
	for i := 0; i < benchSlots; i++ {
		bz := (float64(i) + 0.5) * (walkLen / float64(benchSlots))
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		mpirAddBench(mats, side*(W*0.5-0.52), H, bz, -side)
	}

	// End Victorian pavilion gazebo centered on the seaward plaza.
	gzZ := walkLen + plazaLen*0.5
	gzR := math.Min(plazaW, plazaLen) * 0.40
	gzColH := 2.75
	gzSides := 8
	// Raised octagonal pavilion floor plinth.
	mpirAddCylinder(mats.deck, mpirVec3{0, H, gzZ}, mpirVec3{0, H + 0.16, gzZ}, gzR*1.08, gzR*1.05, gzSides, true, true, true)
	for s := 0; s < gzSides; s++ {
		a := (float64(s) + 0.5) * 2.0 * math.Pi / float64(gzSides)
		cx := gzR * math.Cos(a)
		cz := gzZ + gzR*math.Sin(a)
		mpirAddCylinder(mats.metal, mpirVec3{cx, H + 0.16, cz}, mpirVec3{cx, H + 0.16 + gzColH, cz}, 0.075, 0.06, 8, false, true, true)
		// Decorative frieze ring & railing segments on all sides except shore-facing entrance.
		aNext := (float64(s+1) + 0.5) * 2.0 * math.Pi / float64(gzSides)
		nx := gzR * math.Cos(aNext)
		nz := gzZ + gzR*math.Sin(aNext)
		mpirAddBeam(mats.metal, mpirVec3{cx, H + 0.16 + gzColH - 0.12, cz}, mpirVec3{nx, H + 0.16 + gzColH - 0.12, nz}, 0.09, 0.18)
		if math.Sin(0.5*(a+aNext)) > -0.65 {
			mpirAddBeam(mats.metal, mpirVec3{cx, H + 0.16 + 0.85, cz}, mpirVec3{nx, H + 0.16 + 0.85, nz}, 0.06, 0.06)
		}
	}
	// Octagonal pitched gazebo roof and spire finial.
	roofBaseY := H + 0.16 + gzColH
	roofH := gzR * 0.72
	mpirAddCylinder(mats.accent, mpirVec3{0, roofBaseY, gzZ}, mpirVec3{0, roofBaseY + roofH, gzZ}, gzR*1.20, 0.14, gzSides, true, true, true)
	mpirAddCylinder(mats.metal, mpirVec3{0, roofBaseY + roofH, gzZ}, mpirVec3{0, roofBaseY + roofH + 0.65, gzZ}, 0.08, 0.015, 8, false, true, true)
	mpirAddSphere(mats.metal, 0, roofBaseY+roofH+0.14, gzZ, 0.12, 0.12, 0.12, 8, 6)
	// Central hanging pavilion globe light.
	mpirAddCylinder(mats.metal, mpirVec3{0, roofBaseY, gzZ}, mpirVec3{0, roofBaseY - 0.52, gzZ}, 0.02, 0.02, 6, false, true, true)
	mpirAddSphere(mats.light, 0, roofBaseY-0.68, gzZ, 0.18, 0.18, 0.18, mpirClampInt(segs, 8, 16), 8)
}

// mpirAddCleat builds a heavy marine cast-iron mooring cleat on the deck.
func mpirAddCleat(m *mpirSubmesh, x, deckY, z float64, segs int) {
	cSegs := mpirClampInt(segs, 6, 12)
	// Base plate.
	mpirAddBox(m, x, deckY+0.03, z, 0.24, 0.06, 0.46)
	// Twin stanchion posts.
	mpirAddCylinder(m, mpirVec3{x, deckY + 0.06, z - 0.10}, mpirVec3{x, deckY + 0.22, z - 0.10}, 0.055, 0.048, cSegs, false, true, true)
	mpirAddCylinder(m, mpirVec3{x, deckY + 0.06, z + 0.10}, mpirVec3{x, deckY + 0.22, z + 0.10}, 0.055, 0.048, cSegs, false, true, true)
	// Horned top bar.
	mpirAddCylinder(m, mpirVec3{x, deckY + 0.22, z - 0.34}, mpirVec3{x, deckY + 0.22, z + 0.34}, 0.055, 0.055, cSegs, false, true, true)
	mpirAddCylinder(m, mpirVec3{x, deckY + 0.22, z - 0.34}, mpirVec3{x, deckY + 0.26, z - 0.44}, 0.055, 0.028, cSegs, false, false, true)
	mpirAddCylinder(m, mpirVec3{x, deckY + 0.22, z + 0.34}, mpirVec3{x, deckY + 0.26, z + 0.44}, 0.055, 0.028, cSegs, false, false, true)
}

// mpirBuildWharf constructs a heavy industrial concrete & steel cargo pier with rubber ship fenders,
// cast-iron mooring cleats, safety hazard edge striping, crane rails, and floodlight masts.
func mpirBuildWharf(cfg mpirNormalizedOpts, rng *mpirRNG, mats *mpirMaterials) {
	L, W, H, D := cfg.length, cfg.width, cfg.deckHeight, cfg.pilingDepth
	segs := cfg.segments

	// Monolithic reinforced concrete deck slab + edge copings.
	slabT := 0.42
	mpirAddBox(mats.deck, 0, H-slabT*0.5, L*0.5, W, slabT, L)
	// Concrete expansion joint panels on top for crisp silhouette/detail.
	bayStep := L / float64(cfg.bays)
	for b := 0; b < cfg.bays; b++ {
		zc := (float64(b) + 0.5) * bayStep
		mpirAddBox(mats.deck, 0, H+0.015, zc, W-0.36, 0.03, bayStep-0.06)
	}

	// Heavy steel I-beam under-deck girders.
	for _, gx := range []float64{-W * 0.38, 0, W * 0.38} {
		mpirAddBox(mats.metal, gx, H-slabT-0.18, L*0.5, 0.16, 0.36, L*0.98)
		mpirAddBox(mats.metal, gx, H-slabT-0.35, L*0.5, 0.34, 0.06, L*0.98)
	}

	// Massive cylindrical concrete/steel caisson pilings with horizontal steel braces.
	pilingR := math.Min(0.28, W*0.065)
	cols := 2
	if W >= 4.0 {
		cols = 3
	}
	for b := 0; b <= cfg.bays; b++ {
		z := float64(b) * bayStep
		if b == 0 {
			z = math.Min(0.5, bayStep*0.25)
		} else if b == cfg.bays {
			z = L - math.Min(0.5, bayStep*0.25)
		}
		mpirAddPilingRow(mats, z, W*0.94, H-slabT+0.10, D, pilingR, cols, segs, false, false, rng)
		// Horizontal steel tie beam between pilings.
		if H-slabT > 0.35 {
			mpirAddBox(mats.metal, 0, 0.22, z, W*0.86, 0.16, 0.16)
		}
	}

	// Safety hazard edge striping along both sides (alternating accent blocks).
	stripeLen := 0.75
	stripeCount := int(math.Max(2, math.Floor(L/(stripeLen*1.8))))
	stripePitch := L / float64(stripeCount)
	for _, side := range []float64{-1, 1} {
		sx := side * (W*0.5 - 0.11)
		for i := 0; i < stripeCount; i++ {
			zc := (float64(i) + 0.5) * stripePitch
			mpirAddBox(mats.accent, sx, H+0.04, zc, 0.22, 0.08, stripePitch*0.55)
		}
	}

	// Heavy rubber ship fenders mounted on steel brackets along both wharf sides.
	fenderR := 0.18
	for _, side := range []float64{-1, 1} {
		fx := side * (W*0.5 + fenderR*0.82)
		for b := 0; b < cfg.bays; b++ {
			zc := (float64(b) + 0.5) * bayStep
			// Vertical cylindrical rubber fender.
			mpirAddCylinder(mats.piling,
				mpirVec3{fx, H - 1.05, zc},
				mpirVec3{fx, H - 0.06, zc},
				fenderR, fenderR, segs, false, true, true)
			// Steel mounting chains/brackets.
			mpirAddBox(mats.metal, side*(W*0.5+0.04), H-0.22, zc, 0.16, 0.08, 0.26)
			mpirAddBox(mats.metal, side*(W*0.5+0.04), H-0.88, zc, 0.16, 0.08, 0.26)
		}
	}

	// Cast-iron mooring cleats along both edges.
	for _, side := range []float64{-1, 1} {
		cx := side * (W*0.5 - 0.34)
		for b := 0; b <= cfg.bays; b++ {
			z := float64(b) * bayStep
			if b == 0 {
				z = 0.65
			} else if b == cfg.bays {
				z = L - 0.65
			}
			mpirAddCleat(mats.accent, cx, H, z, segs)
		}
	}

	// Dual steel gantry crane rails running the length of the wharf + end bumper stops.
	railHalfSpan := W * 0.27
	for _, side := range []float64{-1, 1} {
		rx := side * railHalfSpan
		// Rail tie plate and steel rail head.
		mpirAddBox(mats.metal, rx, H+0.02, L*0.5, 0.24, 0.04, L-0.4)
		mpirAddBox(mats.metal, rx, H+0.08, L*0.5, 0.07, 0.10, L-0.4)
		mpirAddBox(mats.metal, rx, H+0.14, L*0.5, 0.11, 0.04, L-0.4)
		// End steel bumper stop.
		mpirAddBox(mats.accent, rx, H+0.26, L-0.32, 0.28, 0.32, 0.26)
	}

	// Industrial floodlight masts.
	if cfg.lanternCount > 0 {
		for i := 0; i < cfg.lanternCount; i++ {
			t := (float64(i) + 0.5) / float64(cfg.lanternCount)
			lz := 0.8 + t*math.Max(0.5, L-1.6)
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			mx := side * (W*0.5 - 0.30)
			mastH := 3.6
			mpirAddCylinder(mats.metal, mpirVec3{mx, H, lz}, mpirVec3{mx, H + mastH, lz}, 0.09, 0.06, 8, false, true, true)
			// Floodlight crossbar and emissive lamp panel.
			mpirAddBox(mats.metal, mx-side*0.18, H+mastH-0.08, lz, 0.42, 0.10, 0.56)
			mpirAddBox(mats.light, mx-side*0.26, H+mastH-0.14, lz, 0.24, 0.08, 0.46)
		}
	}
}

// mpirAddGableRoof builds a pitched gable roof centered at (cx, baseY, cz) with span width (X), length (Z), and ridge height.
func mpirAddGableRoof(m *mpirSubmesh, cx, baseY, cz, width, length, ridgeH, thick float64) {
	halfW := width * 0.5
	halfL := length * 0.5
	slopeLen := math.Hypot(halfW, ridgeH)
	if slopeLen < 1e-6 {
		return
	}

	// Build two angled roof slabs as oriented beams along the slope, extruded along Z.
	for _, side := range []float64{-1, 1} {
		// Slope from eave (cx + side*halfW, baseY) to ridge (cx, baseY + ridgeH).
		eaveX := cx + side*halfW
		// Normal pointing up-and-outward.
		nx := side * ridgeH / slopeLen
		ny := halfW / slopeLen
		tOffX := nx * thick
		tOffY := ny * thick

		pEaveB := mpirVec3{eaveX, baseY, cz - halfL}
		pEaveF := mpirVec3{eaveX, baseY, cz + halfL}
		pRidgeB := mpirVec3{cx, baseY + ridgeH, cz - halfL}
		pRidgeF := mpirVec3{cx, baseY + ridgeH, cz + halfL}

		pEaveBT := mpirVec3{eaveX + tOffX, baseY + tOffY, cz - halfL}
		pEaveFT := mpirVec3{eaveX + tOffX, baseY + tOffY, cz + halfL}
		pRidgeBT := mpirVec3{cx + tOffX, baseY + ridgeH + tOffY, cz - halfL}
		pRidgeFT := mpirVec3{cx + tOffX, baseY + ridgeH + tOffY, cz + halfL}

		nUp := mpirVec3{nx, ny, 0}
		nDn := mpirVec3{-nx, -ny, 0}

		if side > 0 {
			m.AddQuad(pRidgeBT, pRidgeFT, pEaveFT, pEaveBT, nUp, 0, 0, length, slopeLen)
			m.AddQuad(pEaveB, pEaveF, pRidgeF, pRidgeB, nDn, 0, 0, length, slopeLen)
			// Eave fascia
			nEave := mpirUnit(mpirVec3{halfW, -ridgeH, 0})
			m.AddQuad(pEaveB, pEaveBT, pEaveFT, pEaveF, nEave, 0, 0, thick, length)
			// Front & back gable edges
			m.AddQuad(pEaveF, pEaveFT, pRidgeFT, pRidgeF, mpirVec3{0, 0, 1}, 0, 0, thick, slopeLen)
			m.AddQuad(pRidgeB, pRidgeBT, pEaveBT, pEaveB, mpirVec3{0, 0, -1}, 0, 0, thick, slopeLen)
		} else {
			m.AddQuad(pEaveBT, pEaveFT, pRidgeFT, pRidgeBT, nUp, 0, 0, length, slopeLen)
			m.AddQuad(pRidgeB, pRidgeF, pEaveF, pEaveB, nDn, 0, 0, length, slopeLen)
			nEave := mpirUnit(mpirVec3{-halfW, -ridgeH, 0})
			m.AddQuad(pEaveF, pEaveFT, pEaveBT, pEaveB, nEave, 0, 0, thick, length)
			m.AddQuad(pRidgeF, pRidgeFT, pEaveFT, pEaveF, mpirVec3{0, 0, 1}, 0, 0, thick, slopeLen)
			m.AddQuad(pEaveB, pEaveBT, pRidgeBT, pRidgeB, mpirVec3{0, 0, -1}, 0, 0, thick, slopeLen)
		}
	}
	// Ridge cap beam.
	mpirAddBox(m, cx, baseY+ridgeH+thick*0.65, cz, 0.18, 0.14, length+0.06)
}

// mpirBuildBoathouse constructs a T-shaped rustic lakeside dock with slip fingers,
// pitched-roof timber boat shed, and iron mooring rings.
func mpirBuildBoathouse(cfg mpirNormalizedOpts, rng *mpirRNG, mats *mpirMaterials) {
	L, W, H, D := cfg.length, cfg.width, cfg.deckHeight, cfg.pilingDepth
	segs := cfg.segments

	plankThick := 0.08
	tHeadDepth := math.Min(L*0.26, math.Max(2.2, W*0.75))
	mainLen := math.Max(2.0, L-tHeadDepth)
	tHeadW := W * 2.15

	// Main timber walkway + transverse T-head platform.
	mpirAddPlankedDeck(mats.deck, 0, H, 0, mainLen, W, plankThick, 0.24, 0.02, rng)
	mpirAddPlankedDeck(mats.deck, 0, H, mainLen, L, tHeadW, plankThick, 0.24, 0.02, rng)

	// Substructure pilings along main dock.
	pilingR := math.Min(0.14, W*0.045)
	mainBays := mpirClampInt(cfg.bays-1, 2, cfg.bays)
	bayStep := mainLen / float64(mainBays)
	for b := 0; b <= mainBays; b++ {
		z := float64(b) * bayStep
		if b == 0 {
			z = 0.30
		}
		mpirAddPilingRow(mats, z, W, H, D, pilingR, 2, segs, true, true, rng)
	}
	// T-head pilings.
	mpirAddPilingRow(mats, L-0.35, tHeadW, H, D, pilingR, 4, segs, true, true, rng)

	// Twin boat slip fingers projecting back toward shore from the T-head wings.
	fingerW := math.Max(0.95, W*0.30)
	fingerLen := math.Min(mainLen*0.58, math.Max(2.6, L*0.38))
	for _, side := range []float64{-1, 1} {
		fx := side * (tHeadW*0.5 - fingerW*0.5)
		fz0 := mainLen - fingerLen
		mpirAddPlankedDeck(mats.deck, fx, H, fz0, mainLen, fingerW, plankThick, 0.24, 0.02, rng)
		// Supporting pilings under each slip finger.
		for _, pz := range []float64{fz0 + 0.30, fz0 + fingerLen*0.52} {
			mpirAddCylinder(mats.piling, mpirVec3{fx - fingerW*0.32, -D, pz}, mpirVec3{fx - fingerW*0.32, H - 0.08, pz}, pilingR*0.95, pilingR*0.88, segs, false, true, true)
			mpirAddCylinder(mats.piling, mpirVec3{fx + fingerW*0.32, -D, pz}, mpirVec3{fx + fingerW*0.32, H - 0.08, pz}, pilingR*0.95, pilingR*0.88, segs, false, true, true)
			mpirAddBox(mats.piling, fx, H-0.16, pz, fingerW*0.96, 0.14, 0.18)
		}
		// Iron mooring rings along the inside edge of each slip finger.
		ringX := fx - side*(fingerW*0.5+0.02)
		for k := 0; k < 2; k++ {
			rz := fz0 + (float64(k)+0.5)*(fingerLen*0.5)
			mpirAddBox(mats.metal, fx-side*(fingerW*0.5-0.02), H-0.04, rz, 0.05, 0.12, 0.12)
			mpirAddTorus(mats.metal, mpirVec3{ringX - side*0.05, H - 0.08, rz}, mpirVec3{0, 0, 1}, 0.08, 0.018, 10, 5)
		}
	}

	// Mooring rings on the seaward face of the T-head.
	for _, rx := range []float64{-tHeadW * 0.36, 0, tHeadW * 0.36} {
		mpirAddBox(mats.metal, rx, H-0.04, L-0.02, 0.14, 0.12, 0.05)
		mpirAddTorus(mats.metal, mpirVec3{rx, H - 0.08, L + 0.06}, mpirVec3{1, 0, 0}, 0.085, 0.018, 10, 5)
	}

	// Pitched-roof rustic timber boat shed built over the landward portion of the dock.
	shedLen := math.Min(mainLen*0.55, math.Max(2.8, L*0.34))
	shedW := W * 1.18
	shedZ0 := math.Min(0.6, mainLen*0.12)
	shedZC := shedZ0 + shedLen*0.5
	wallH := 2.45
	ridgeH := shedW * 0.36

	// Corner and mid timber shed posts.
	for _, side := range []float64{-1, 1} {
		px := side * (shedW*0.5 - 0.10)
		for _, pz := range []float64{shedZ0 + 0.12, shedZC, shedZ0 + shedLen - 0.12} {
			mpirAddBox(mats.piling, px, H+wallH*0.5, pz, 0.16, wallH, 0.16)
		}
		// Side horizontal timber wall siding with open window strip in the middle.
		mpirAddBox(mats.deck, px, H+0.55, shedZC, 0.08, 1.10, shedLen-0.16)
		mpirAddBox(mats.deck, px, H+wallH-0.25, shedZC, 0.08, 0.50, shedLen-0.16)
		// Window frame mullions.
		mpirAddBox(mats.piling, px, H+1.12, shedZC, 0.12, 0.06, shedLen-0.20)
		mpirAddBox(mats.piling, px, H+wallH-0.52, shedZC, 0.12, 0.06, shedLen-0.20)
	}
	// Gable tie beams at front and back.
	for _, pz := range []float64{shedZ0 + 0.12, shedZ0 + shedLen - 0.12} {
		mpirAddBox(mats.piling, 0, H+wallH-0.08, pz, shedW, 0.16, 0.16)
	}
	// Pitched timber shingle roof.
	mpirAddGableRoof(mats.accent, 0, H+wallH-0.04, shedZC, shedW+0.56, shedLen+0.52, ridgeH, 0.10)

	// Rustic dock lanterns on boat shed front and T-head corners.
	if cfg.lanternCount > 0 {
		for i := 0; i < cfg.lanternCount; i++ {
			if i == 0 {
				// Hanging gable lantern over boat shed entrance.
				lz := shedZ0 + shedLen + 0.18
				mpirAddCylinder(mats.metal, mpirVec3{0, H + wallH + ridgeH*0.5, lz}, mpirVec3{0, H + wallH - 0.05, lz}, 0.018, 0.018, 6, false, true, true)
				mpirAddCylinder(mats.metal, mpirVec3{0, H + wallH - 0.05, lz}, mpirVec3{0, H + wallH + 0.04, lz}, 0.14, 0.03, 6, true, true, true)
				mpirAddCylinder(mats.light, mpirVec3{0, H + wallH - 0.28, lz}, mpirVec3{0, H + wallH - 0.05, lz}, 0.08, 0.095, 6, true, true, true)
			} else {
				side := -1.0
				if i%2 == 0 {
					side = 1.0
				}
				frac := float64(i) / float64(cfg.lanternCount)
				lz := mainLen + frac*tHeadDepth*0.85
				lx := side * (tHeadW*0.5 - 0.26)
				mpirAddLanternPost(mats, lx, H, lz, 2.05, -side, segs, true)
			}
		}
	}
}

// mpirBuildStone constructs a massive cut-granite harbor breakwater jetty with stepped seawall parapet,
// carved stone mooring bollards, and an end navigation beacon tower.
func mpirBuildStone(cfg mpirNormalizedOpts, rng *mpirRNG, mats *mpirMaterials) {
	L, W, H, D := cfg.length, cfg.width, cfg.deckHeight, cfg.pilingDepth
	segs := cfg.segments

	// Submerged & waterline stepped riprap/ashlar foundation courses (battered wider at base).
	totalBaseH := H + D
	courses := 3
	courseH := totalBaseH / float64(courses)
	for c := 0; c < courses; c++ {
		y0 := -D + float64(c)*courseH
		yc := y0 + courseH*0.5
		expand := float64(courses-1-c) * 0.42
		sub := mats.piling
		if c == courses-1 {
			sub = mats.deck
		}
		mpirAddBox(sub, 0, yc, L*0.5, W+expand*2.0, courseH, L+expand)
	}

	// Cut-granite paving blocks across the top deck with subtle deterministic height relief.
	blockPitchZ := L / float64(mpirClampInt(cfg.bays*2, 4, 32))
	blockCols := mpirClampInt(int(math.Round(W/0.95)), 2, 8)
	blockW := (W - 0.30) / float64(blockCols)
	rows := int(math.Round(L / blockPitchZ))
	for r := 0; r < rows; r++ {
		zc := (float64(r) + 0.5) * blockPitchZ
		for c := 0; c < blockCols; c++ {
			xc := -(W-0.30)*0.5 + (float64(c)+0.5)*blockW
			dh := (rng.Float64() - 0.5) * 0.016
			mpirAddBox(mats.deck, xc, H+0.04+dh, zc, blockW-0.03, 0.08, blockPitchZ-0.03)
		}
	}

	// Heavy granite coping stones along the sheltered (+X) edge.
	mpirAddBox(mats.accent, W*0.5-0.16, H+0.11, L*0.5, 0.34, 0.14, L)

	// Stepped seawall parapet along the windward (-X) side with bay buttresses.
	paraW := math.Min(0.68, W*0.22)
	paraH := 1.18
	paraX := -W*0.5 + paraW*0.5
	// Lower step bench inside the parapet.
	mpirAddBox(mats.accent, paraX+paraW*0.55, H+0.24, L*0.5, 0.32, 0.48, L-0.4)
	// Main parapet wall and coping cap.
	mpirAddBox(mats.deck, paraX, H+paraH*0.5, L*0.5, paraW, paraH, L)
	mpirAddBox(mats.accent, paraX, H+paraH+0.08, L*0.5, paraW+0.12, 0.16, L+0.08)

	// Buttress pilasters at each bay along the parapet.
	bayStep := L / float64(cfg.bays)
	for b := 0; b <= cfg.bays; b++ {
		z := float64(b) * bayStep
		if b == 0 {
			z = 0.35
		} else if b == cfg.bays {
			z = L - 0.35
		}
		mpirAddBox(mats.accent, paraX-paraW*0.42, H+paraH*0.45, z, 0.30, paraH*0.92, 0.46)
	}

	// Carved stone mooring bollards along the sheltered (+X) edge with iron collar bands.
	bollardX := W*0.5 - 0.42
	for b := 0; b < cfg.bays; b++ {
		z := (float64(b) + 0.5) * bayStep
		if z > L-1.8 {
			continue
		}
		// Stone shaft + mushroom cap.
		mpirAddCylinder(mats.accent, mpirVec3{bollardX, H + 0.08, z}, mpirVec3{bollardX, H + 0.58, z}, 0.18, 0.15, segs, false, true, true)
		mpirAddCylinder(mats.accent, mpirVec3{bollardX, H + 0.56, z}, mpirVec3{bollardX, H + 0.72, z}, 0.21, 0.16, segs, false, true, true)
		// Iron mooring band.
		mpirAddCylinder(mats.metal, mpirVec3{bollardX, H + 0.40, z}, mpirVec3{bollardX, H + 0.48, z}, 0.175, 0.175, segs, false, true, true)
	}

	// End navigation beacon tower at the seaward tip (Z = L - beaconR*1.1).
	beaconR := math.Min(W*0.34, 1.25)
	beaconZ := L - beaconR*1.05
	beaconX := W * 0.06
	towerSegs := mpirClampInt(segs, 8, 24)
	// Circular stone plinth and tapered beacon tower shaft.
	mpirAddCylinder(mats.accent, mpirVec3{beaconX, H + 0.04, beaconZ}, mpirVec3{beaconX, H + 0.45, beaconZ}, beaconR*1.10, beaconR*1.02, towerSegs, true, true, true)
	towerTopY := H + 3.45
	mpirAddCylinder(mats.deck, mpirVec3{beaconX, H + 0.45, beaconZ}, mpirVec3{beaconX, towerTopY, beaconZ}, beaconR*0.86, beaconR*0.58, towerSegs, false, true, true)
	// Iron gallery platform & railing ring.
	mpirAddCylinder(mats.metal, mpirVec3{beaconX, towerTopY, beaconZ}, mpirVec3{beaconX, towerTopY + 0.14, beaconZ}, beaconR*0.82, beaconR*0.84, towerSegs, false, true, true)
	mpirAddTorus(mats.metal, mpirVec3{beaconX, towerTopY + 0.68, beaconZ}, mpirVec3{0, 1, 0}, beaconR*0.78, 0.025, towerSegs, 6)
	for s := 0; s < 8; s++ {
		a := 2.0 * math.Pi * float64(s) / 8.0
		px := beaconX + beaconR*0.78*math.Cos(a)
		pz := beaconZ + beaconR*0.78*math.Sin(a)
		mpirAddCylinder(mats.metal, mpirVec3{px, towerTopY + 0.14, pz}, mpirVec3{px, towerTopY + 0.68, pz}, 0.02, 0.02, 6, false, false, false)
	}
	// Navigation beacon emissive lantern room + domed metal roof + lightning rod.
	lanternBot := towerTopY + 0.14
	lanternTop := lanternBot + 0.72
	mpirAddCylinder(mats.light, mpirVec3{beaconX, lanternBot, beaconZ}, mpirVec3{beaconX, lanternTop, beaconZ}, beaconR*0.44, beaconR*0.44, towerSegs, false, true, true)
	mpirAddSphere(mats.metal, beaconX, lanternTop, beaconZ, beaconR*0.52, beaconR*0.36, beaconR*0.52, towerSegs, 6)
	mpirAddCylinder(mats.metal, mpirVec3{beaconX, lanternTop + beaconR*0.32, beaconZ}, mpirVec3{beaconX, lanternTop + beaconR*0.32 + 0.48, beaconZ}, 0.03, 0.01, 6, false, true, true)

	// Additional harbor marker lamps along the parapet if lanternCount > 1.
	if cfg.lanternCount > 1 {
		extra := cfg.lanternCount - 1
		for i := 0; i < extra; i++ {
			t := (float64(i) + 0.5) / float64(extra)
			lz := 0.8 + t*math.Max(0.5, beaconZ-beaconR-1.4)
			mpirAddLanternPost(mats, paraX, H+paraH+0.16, lz, 1.55, 1.0, segs, false)
		}
	}
}

func mpirClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mpirNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mpirRNG struct {
	state uint64
}

func mpirNewRNG(seed int64) *mpirRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpirRNG{state: s}
}

func (r *mpirRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpirRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mpirCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpirCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpirCleanZero(v[0]), mpirCleanZero(v[1]), mpirCleanZero(v[2])}
}

func mpirIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpirParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mpirSRGBToLinear(float64(r) / 255.0),
		mpirSRGBToLinear(float64(g) / 255.0),
		mpirSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mpirSRGBToLinear(c float64) float64 {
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

func mpirWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpier-*.tmp")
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
