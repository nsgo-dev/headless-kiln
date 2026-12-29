package authormeshchest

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
	mctwDefaultPreset      = "straight"
	mctwDefaultLength      = 4.0
	mctwDefaultWidth       = 1.4
	mctwDefaultDeckHeight  = 3.0
	mctwDefaultRailHeight  = 1.1
	mctwDefaultBays        = 3
	mctwDefaultStairs      = false
	mctwDefaultLadder      = false
	mctwDefaultSegments    = 12
	mctwDefaultSeed        = int64(1)
	mctwDefaultSteelColor  = "#4c5560"
	mctwDefaultGrateColor  = "#262b31"
	mctwDefaultRailColor   = "#e2b422"
	mctwDefaultAccentColor = "#28d8ff"

	mctwMinBays     = 1
	mctwMaxBays     = 16
	mctwMinSegments = 6
	mctwMaxSegments = 32
)

// MeshCatwalkOptions configures BuildMeshCatwalk and WriteMeshCatwalkGLB.
type MeshCatwalkOptions struct {
	Preset      string
	Length      float64
	Width       float64
	DeckHeight  float64
	RailHeight  float64
	Bays        int
	Stairs      bool
	Ladder      bool
	Segments    int
	Seed        int64
	SteelColor  string
	GrateColor  string
	RailColor   string
	AccentColor string
}

// DefaultMeshCatwalkOptions returns the default modular industrial catwalk generator options.
func DefaultMeshCatwalkOptions() MeshCatwalkOptions {
	return MeshCatwalkOptions{
		Preset:      mctwDefaultPreset,
		Length:      mctwDefaultLength,
		Width:       mctwDefaultWidth,
		DeckHeight:  mctwDefaultDeckHeight,
		RailHeight:  mctwDefaultRailHeight,
		Bays:        mctwDefaultBays,
		Stairs:      mctwDefaultStairs,
		Ladder:      mctwDefaultLadder,
		Segments:    mctwDefaultSegments,
		Seed:        mctwDefaultSeed,
		SteelColor:  mctwDefaultSteelColor,
		GrateColor:  mctwDefaultGrateColor,
		RailColor:   mctwDefaultRailColor,
		AccentColor: mctwDefaultAccentColor,
	}
}

// MeshCatwalkReport summarizes a BuildMeshCatwalk or WriteMeshCatwalkGLB run.
type MeshCatwalkReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	DeckHeight float64    `json:"deckHeight"`
	RailHeight float64    `json:"railHeight"`
	Bays       int        `json:"bays"`
	Stairs     bool       `json:"stairs"`
	Ladder     bool       `json:"ladder"`
	Segments   int        `json:"segments"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mctwNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	deckHeight  float64
	railHeight  float64
	bays        int
	stairs      bool
	ladder      bool
	segments    int
	seed        int64
	steelColor  [3]float64
	grateColor  [3]float64
	railColor   [3]float64
	accentColor [3]float64
}

func mctwNormalizeOptions(opts MeshCatwalkOptions) (mctwNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mctwDefaultPreset
	}
	switch preset {
	case "straight", "junction", "suspended", "refinery", "scifi":
	default:
		return mctwNormalizedOpts{}, fmt.Errorf("gen mesh catwalk: unsupported preset %q (want straight, junction, suspended, refinery, or scifi)", opts.Preset)
	}

	if !mctwIsFinite(opts.Length) || opts.Length <= 0 {
		return mctwNormalizedOpts{}, fmt.Errorf("gen mesh catwalk: length must be finite and > 0, got %v", opts.Length)
	}
	if !mctwIsFinite(opts.Width) || opts.Width <= 0 {
		return mctwNormalizedOpts{}, fmt.Errorf("gen mesh catwalk: width must be finite and > 0, got %v", opts.Width)
	}
	if !mctwIsFinite(opts.DeckHeight) || opts.DeckHeight <= 0 {
		return mctwNormalizedOpts{}, fmt.Errorf("gen mesh catwalk: deck-height must be finite and > 0, got %v", opts.DeckHeight)
	}
	if !mctwIsFinite(opts.RailHeight) || opts.RailHeight <= 0 {
		return mctwNormalizedOpts{}, fmt.Errorf("gen mesh catwalk: rail-height must be finite and > 0, got %v", opts.RailHeight)
	}
	if opts.Bays < mctwMinBays || opts.Bays > mctwMaxBays {
		return mctwNormalizedOpts{}, fmt.Errorf("gen mesh catwalk: bays must be in [%d, %d], got %d", mctwMinBays, mctwMaxBays, opts.Bays)
	}
	if opts.Segments < mctwMinSegments || opts.Segments > mctwMaxSegments {
		return mctwNormalizedOpts{}, fmt.Errorf("gen mesh catwalk: segments must be in [%d, %d], got %d", mctwMinSegments, mctwMaxSegments, opts.Segments)
	}

	rawSteel := strings.TrimSpace(opts.SteelColor)
	if rawSteel == "" {
		rawSteel = mctwDefaultSteelColor
	}
	steelColor, err := mctwParseHexRGBLinear(rawSteel)
	if err != nil {
		return mctwNormalizedOpts{}, diag.Usagef("-steel-color: %v", err)
	}

	rawGrate := strings.TrimSpace(opts.GrateColor)
	if rawGrate == "" {
		rawGrate = mctwDefaultGrateColor
	}
	grateColor, err := mctwParseHexRGBLinear(rawGrate)
	if err != nil {
		return mctwNormalizedOpts{}, diag.Usagef("-grate-color: %v", err)
	}

	rawRail := strings.TrimSpace(opts.RailColor)
	if rawRail == "" {
		rawRail = mctwDefaultRailColor
	}
	railColor, err := mctwParseHexRGBLinear(rawRail)
	if err != nil {
		return mctwNormalizedOpts{}, diag.Usagef("-rail-color: %v", err)
	}

	rawAccent := strings.TrimSpace(opts.AccentColor)
	if rawAccent == "" {
		rawAccent = mctwDefaultAccentColor
	}
	accentColor, err := mctwParseHexRGBLinear(rawAccent)
	if err != nil {
		return mctwNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mctwNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		deckHeight:  opts.DeckHeight,
		railHeight:  opts.RailHeight,
		bays:        opts.Bays,
		stairs:      opts.Stairs,
		ladder:      opts.Ladder,
		segments:    opts.Segments,
		seed:        opts.Seed,
		steelColor:  steelColor,
		grateColor:  grateColor,
		railColor:   railColor,
		accentColor: accentColor,
	}, nil
}

// BuildMeshCatwalk constructs a deterministic procedural modular industrial or sci-fi catwalk model.
func BuildMeshCatwalk(opts MeshCatwalkOptions) (*scenemodel.Built, MeshCatwalkReport, error) {
	cfg, err := mctwNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCatwalkReport{}, err
	}

	steel := &mctwSubmesh{}
	grate := &mctwSubmesh{}
	rail := &mctwSubmesh{}
	accent := &mctwSubmesh{}
	rng := mctwNewRNG(cfg.seed)

	switch cfg.preset {
	case "straight":
		mctwBuildStraight(cfg, rng, steel, grate, rail, accent)
	case "junction":
		mctwBuildJunction(cfg, rng, steel, grate, rail, accent)
	case "suspended":
		mctwBuildSuspended(cfg, rng, steel, grate, rail, accent)
	case "refinery":
		mctwBuildRefinery(cfg, rng, steel, grate, rail, accent)
	case "scifi":
		mctwBuildSciFi(cfg, rng, steel, grate, rail, accent)
	}

	steelRough := float32(0.42)
	steelMetal := float32(0.82)
	grateRough := float32(0.56)
	grateMetal := float32(0.68)
	railRough := float32(0.38)
	railMetal := float32(0.30)
	emissiveScale := 1.6

	switch cfg.preset {
	case "refinery":
		steelRough = 0.64
		steelMetal = 0.58
		grateRough = 0.68
		grateMetal = 0.52
		railRough = 0.46
		railMetal = 0.24
		emissiveScale = 1.5
	case "scifi":
		steelRough = 0.26
		steelMetal = 0.88
		grateRough = 0.36
		grateMetal = 0.78
		railRough = 0.18
		railMetal = 0.55
		emissiveScale = 2.4
	case "suspended":
		steelRough = 0.38
		steelMetal = 0.85
		railRough = 0.36
		railMetal = 0.34
		emissiveScale = 1.8
	}

	steelMat := scenemodel.Material{
		Name: "catwalk_steel",
		BaseColor: math3d.Vec4{
			X: float32(cfg.steelColor[0]),
			Y: float32(cfg.steelColor[1]),
			Z: float32(cfg.steelColor[2]),
			W: 1.0,
		},
		Roughness: steelRough,
		Metallic:  steelMetal,
	}
	grateMat := scenemodel.Material{
		Name: "catwalk_grate",
		BaseColor: math3d.Vec4{
			X: float32(cfg.grateColor[0]),
			Y: float32(cfg.grateColor[1]),
			Z: float32(cfg.grateColor[2]),
			W: 1.0,
		},
		Roughness: grateRough,
		Metallic:  grateMetal,
	}
	railMat := scenemodel.Material{
		Name: "catwalk_rail",
		BaseColor: math3d.Vec4{
			X: float32(cfg.railColor[0]),
			Y: float32(cfg.railColor[1]),
			Z: float32(cfg.railColor[2]),
			W: 1.0,
		},
		Roughness: railRough,
		Metallic:  railMetal,
	}
	accentMat := scenemodel.Material{
		Name: "catwalk_accent",
		BaseColor: math3d.Vec4{
			X: float32(cfg.accentColor[0]),
			Y: float32(cfg.accentColor[1]),
			Z: float32(cfg.accentColor[2]),
			W: 1.0,
		},
		Roughness: 0.18,
		Metallic:  0.10,
		Emissive: math3d.Vec3{
			X: float32(cfg.accentColor[0] * emissiveScale),
			Y: float32(cfg.accentColor[1] * emissiveScale),
			Z: float32(cfg.accentColor[2] * emissiveScale),
		},
	}

	type mctwGroup struct {
		mesh *mctwSubmesh
		mat  scenemodel.Material
	}
	groups := []mctwGroup{
		{steel, steelMat},
		{grate, grateMat},
		{rail, railMat},
		{accent, accentMat},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("catwalk")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCatwalkReport{}, fmt.Errorf("gen mesh catwalk: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"catwalk": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "catwalk",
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

	rep := MeshCatwalkReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Width:      cfg.width,
		DeckHeight: cfg.deckHeight,
		RailHeight: cfg.railHeight,
		Bays:       cfg.bays,
		Stairs:     cfg.stairs,
		Ladder:     cfg.ladder,
		Segments:   cfg.segments,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mctwCleanVec3(bMin),
		BoundsMax:  mctwCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCatwalkGLB generates a procedural modular catwalk and writes it atomically to outPath.
func WriteMeshCatwalkGLB(outPath string, opts MeshCatwalkOptions) (MeshCatwalkReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCatwalkReport{}, errors.New("gen mesh catwalk: output path is required")
	}

	built, rep, err := BuildMeshCatwalk(opts)
	if err != nil {
		return MeshCatwalkReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCatwalkReport{}, fmt.Errorf("gen mesh catwalk: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCatwalkReport{}, fmt.Errorf("gen mesh catwalk: mkdir: %w", err)
	}
	if err := mctwWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCatwalkReport{}, fmt.Errorf("gen mesh catwalk: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mctwSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mctwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	posts     map[[3]int64]bool // feet of the handrail posts already standing
}

// addPost reports whether no handrail post stands at (x, y, z) yet, and remembers it: two handrails that meet at a corner share its post.
func (m *mctwSubmesh) addPost(x, y, z float64) bool {
	key := [3]int64{int64(math.Round(x * 1e4)), int64(math.Round(y * 1e4)), int64(math.Round(z * 1e4))}
	if m.posts[key] {
		return false
	}
	if m.posts == nil {
		m.posts = map[[3]int64]bool{}
	}
	m.posts[key] = true
	return true
}

func (m *mctwSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mctwNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mctwSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mctwSubmesh) AddQuad(a, b, c, d mctwVec3, n mctwVec3, uScale, vScale float64) {
	va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, uScale, 0)
	vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uScale, vScale)
	vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, vScale)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

type mctwVec3 struct {
	x, y, z float64
}

func mctwAdd(a, b mctwVec3) mctwVec3 { return mctwVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mctwSub(a, b mctwVec3) mctwVec3 { return mctwVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mctwScale(a mctwVec3, s float64) mctwVec3 { return mctwVec3{a.x * s, a.y * s, a.z * s} }

func mctwCross(a, b mctwVec3) mctwVec3 {
	return mctwVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mctwUnit(a mctwVec3) mctwVec3 {
	nx, ny, nz := mctwNormalize3(a.x, a.y, a.z)
	return mctwVec3{nx, ny, nz}
}

func mctwOrthoBasis(axis mctwVec3) (mctwVec3, mctwVec3, mctwVec3) {
	w := mctwUnit(axis)
	ref := mctwVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mctwVec3{1, 0, 0}
	}
	u := mctwUnit(mctwCross(ref, w))
	v := mctwUnit(mctwCross(w, u))
	return u, v, w
}

// mctwAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mctwAddBox(m *mctwSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Y top
	m.AddQuad(
		mctwVec3{x0, y1, z1}, mctwVec3{x1, y1, z1}, mctwVec3{x1, y1, z0}, mctwVec3{x0, y1, z0},
		mctwVec3{0, 1, 0}, sx, sz,
	)
	// -Y bottom
	m.AddQuad(
		mctwVec3{x0, y0, z0}, mctwVec3{x1, y0, z0}, mctwVec3{x1, y0, z1}, mctwVec3{x0, y0, z1},
		mctwVec3{0, -1, 0}, sx, sz,
	)
	// +Z front
	m.AddQuad(
		mctwVec3{x0, y0, z1}, mctwVec3{x1, y0, z1}, mctwVec3{x1, y1, z1}, mctwVec3{x0, y1, z1},
		mctwVec3{0, 0, 1}, sx, sy,
	)
	// -Z back
	m.AddQuad(
		mctwVec3{x1, y0, z0}, mctwVec3{x0, y0, z0}, mctwVec3{x0, y1, z0}, mctwVec3{x1, y1, z0},
		mctwVec3{0, 0, -1}, sx, sy,
	)
	// +X right
	m.AddQuad(
		mctwVec3{x1, y0, z1}, mctwVec3{x1, y0, z0}, mctwVec3{x1, y1, z0}, mctwVec3{x1, y1, z1},
		mctwVec3{1, 0, 0}, sz, sy,
	)
	// -X left
	m.AddQuad(
		mctwVec3{x0, y0, z0}, mctwVec3{x0, y0, z1}, mctwVec3{x0, y1, z1}, mctwVec3{x0, y1, z0},
		mctwVec3{-1, 0, 0}, sz, sy,
	)
}

// mctwAddSlantedPanelX appends a thin rectangular panel spanning x0..x1 from (y0, z0) to (y1, z1).
func mctwAddSlantedPanelX(m *mctwSubmesh, x0, x1, y0, z0, y1, z1, thick float64) {
	spanX := x1 - x0
	dy, dz := y1-y0, z1-z0
	spanYZ := math.Hypot(dy, dz)
	if spanX <= 1e-6 || spanYZ <= 1e-6 || thick <= 1e-6 {
		return
	}
	// Unit normal in YZ plane perpendicular to panel edge.
	ny := -dz / spanYZ
	nz := dy / spanYZ
	hy := ny * thick * 0.5
	hz := nz * thick * 0.5

	// Front (+n) and back (-n) 4 corners.
	f0 := mctwVec3{x0, y0 + hy, z0 + hz}
	f1 := mctwVec3{x1, y0 + hy, z0 + hz}
	f2 := mctwVec3{x1, y1 + hy, z1 + hz}
	f3 := mctwVec3{x0, y1 + hy, z1 + hz}

	b0 := mctwVec3{x0, y0 - hy, z0 - hz}
	b1 := mctwVec3{x1, y0 - hy, z0 - hz}
	b2 := mctwVec3{x1, y1 - hy, z1 - hz}
	b3 := mctwVec3{x0, y1 - hy, z1 - hz}

	nFront := mctwVec3{0, ny, nz}
	nBack := mctwVec3{0, -ny, -nz}
	nTop := mctwUnit(mctwVec3{0, dy, dz})
	nBot := mctwScale(nTop, -1)

	m.AddQuad(f0, f1, f2, f3, nFront, spanX, spanYZ)
	m.AddQuad(b1, b0, b3, b2, nBack, spanX, spanYZ)
	m.AddQuad(f3, f2, b2, b3, nTop, spanX, thick)
	m.AddQuad(b0, b1, f1, f0, nBot, spanX, thick)
	m.AddQuad(f1, b1, b2, f2, mctwVec3{1, 0, 0}, thick, spanYZ)
	m.AddQuad(b0, f0, f3, b3, mctwVec3{-1, 0, 0}, thick, spanYZ)
}

// mctwAddOrientedBox appends a rectangular strut from p0 to p1 with cross-section (w along uAxis, h along vAxis).
func mctwAddOrientedBox(m *mctwSubmesh, p0, p1 mctwVec3, w, h float64) {
	axis := mctwSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || w <= 1e-8 || h <= 1e-8 {
		return
	}
	uAxis, vAxis, wAxis := mctwOrthoBasis(axis)
	hu := mctwScale(uAxis, w*0.5)
	hv := mctwScale(vAxis, h*0.5)

	// 4 corners at start (0) and end (1).
	c00 := mctwSub(mctwSub(p0, hu), hv)
	c01 := mctwSub(mctwAdd(p0, hu), hv)
	c02 := mctwAdd(mctwAdd(p0, hu), hv)
	c03 := mctwAdd(mctwSub(p0, hu), hv)

	c10 := mctwSub(mctwSub(p1, hu), hv)
	c11 := mctwSub(mctwAdd(p1, hu), hv)
	c12 := mctwAdd(mctwAdd(p1, hu), hv)
	c13 := mctwAdd(mctwSub(p1, hu), hv)

	// Side faces (outward CCW).
	m.AddQuad(c00, c01, c11, c10, mctwScale(vAxis, -1), w, length)
	m.AddQuad(c01, c02, c12, c11, uAxis, h, length)
	m.AddQuad(c02, c03, c13, c12, vAxis, w, length)
	m.AddQuad(c03, c00, c10, c13, mctwScale(uAxis, -1), h, length)
	// Caps.
	m.AddQuad(c03, c02, c01, c00, mctwScale(wAxis, -1), w, h)
	m.AddQuad(c10, c11, c12, c13, wAxis, w, h)
}

// mctwAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mctwAddCylinderOriented(m *mctwSubmesh, p0, p1 mctwVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mctwSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mctwOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mctwVec3, rad, angle float64) mctwVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mctwAdd(base, mctwAdd(mctwScale(uAxis, rad*c), mctwScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mctwVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mctwAdd(mctwScale(uAxis, c), mctwScale(vAxis, s))
		return mctwUnit(mctwAdd(mctwScale(radDir, nr), mctwScale(wAxis, nw)))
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
		nStart := mctwScale(wAxis, -1)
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

// mctwAddIBeamX builds a 3-part steel I-beam running along X from x0 to x1.
func mctwAddIBeamX(m *mctwSubmesh, x0, x1, yCenter, zCenter, beamH, flangeW, flangeT, webT float64) {
	span := x1 - x0
	if span <= 1e-6 {
		return
	}
	cx := 0.5 * (x0 + x1)
	webH := beamH - 2*flangeT
	if webH < 1e-4 {
		webH = beamH * 0.6
	}
	// Bottom flange, central web, top flange.
	mctwAddBox(m, cx, yCenter-beamH*0.5+flangeT*0.5, zCenter, span, flangeT, flangeW)
	mctwAddBox(m, cx, yCenter, zCenter, span, webH, webT)
	mctwAddBox(m, cx, yCenter+beamH*0.5-flangeT*0.5, zCenter, span, flangeT, flangeW)
}

// mctwAddIBeamZ builds a 3-part steel I-beam running along Z from z0 to z1.
func mctwAddIBeamZ(m *mctwSubmesh, xCenter, yCenter, z0, z1, beamH, flangeW, flangeT, webT float64) {
	span := z1 - z0
	if span <= 1e-6 {
		return
	}
	cz := 0.5 * (z0 + z1)
	webH := beamH - 2*flangeT
	if webH < 1e-4 {
		webH = beamH * 0.6
	}
	mctwAddBox(m, xCenter, yCenter-beamH*0.5+flangeT*0.5, cz, flangeW, flangeT, span)
	mctwAddBox(m, xCenter, yCenter, cz, webT, webH, span)
	mctwAddBox(m, xCenter, yCenter+beamH*0.5-flangeT*0.5, cz, flangeW, flangeT, span)
}

// mctwAddSupportColumn builds a vertical H-beam support column with bolted baseplate at y0.
func mctwAddSupportColumn(m *mctwSubmesh, x, z, y0, y1, colSize float64, rng *mctwRNG) {
	h := y1 - y0
	if h <= 1e-4 {
		return
	}
	flangeT := colSize * 0.16
	webT := colSize * 0.14
	plateH := math.Min(0.032, h*0.08)
	plateW := colSize * 1.9

	// Grounded square baseplate at Y = y0.
	mctwAddBox(m, x, y0+plateH*0.5, z, plateW, plateH, plateW)
	// Four corner hex anchor bolts on baseplate.
	boltOff := plateW * 0.36
	boltR := colSize * 0.10
	boltH := plateH * 0.85
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			rot := rng.Float64() * math.Pi / 3.0
			bx := x + sx*boltOff
			bz := z + sz*boltOff
			mctwAddCylinderOriented(m, mctwVec3{bx, y0 + plateH, bz}, mctwVec3{bx, y0 + plateH + boltH, bz}, boltR, boltR, 6, rot, true, false, true)
		}
	}

	// Vertical H-beam shaft (two flanges along X + central web along Z).
	cy := 0.5 * (y0 + plateH + y1)
	shaftH := y1 - (y0 + plateH)
	if shaftH <= 1e-4 {
		return
	}
	mctwAddBox(m, x-colSize*0.5+flangeT*0.5, cy, z, flangeT, shaftH, colSize)
	mctwAddBox(m, x+colSize*0.5-flangeT*0.5, cy, z, flangeT, shaftH, colSize)
	mctwAddBox(m, x, cy, z, colSize-2*flangeT, shaftH, webT)

	// Top capital flange plate meeting deck beam.
	capH := math.Min(0.025, shaftH*0.06)
	mctwAddBox(m, x, y1-capH*0.5, z, colSize*1.45, capH, colSize*1.45)
}

// mctwAddGratingDeck constructs a ribbed anti-slip industrial steel grating panel with top at yTop.
func mctwAddGratingDeck(grate, steel *mctwSubmesh, x0, x1, z0, z1, yTop, thick float64, bays int) {
	spanX := x1 - x0
	spanZ := z1 - z0
	if spanX <= 1e-5 || spanZ <= 1e-5 {
		return
	}
	cx := 0.5 * (x0 + x1)
	cz := 0.5 * (z0 + z1)

	// Perimeter steel curb frame around the grating panel.
	curbW := 0.035
	mctwAddBox(steel, cx, yTop-thick*0.5, z0+curbW*0.5, spanX, thick, curbW)
	mctwAddBox(steel, cx, yTop-thick*0.5, z1-curbW*0.5, spanX, thick, curbW)
	mctwAddBox(steel, x0+curbW*0.5, yTop-thick*0.5, cz, curbW, thick, spanZ-2*curbW)
	mctwAddBox(steel, x1-curbW*0.5, yTop-thick*0.5, cz, curbW, thick, spanZ-2*curbW)

	// Recessed dark grating base plate so light does not bleed through gaps at distance.
	innerX := spanX - 2*curbW
	innerZ := spanZ - 2*curbW
	if innerX <= 1e-4 || innerZ <= 1e-4 {
		return
	}
	baseT := thick * 0.42
	mctwAddBox(grate, cx, yTop-thick+baseT*0.5, cz, innerX, baseT, innerZ)

	// Longitudinal bearing bars along X with anti-slip serrated top profile.
	barCountZ := int(math.Round(innerZ / 0.14))
	if barCountZ < 4 {
		barCountZ = 4
	}
	if barCountZ > 24 {
		barCountZ = 24
	}
	barH := thick * 0.58
	barW := 0.018
	for i := 0; i < barCountZ; i++ {
		t := (float64(i) + 0.5) / float64(barCountZ)
		bz := z0 + curbW + t*innerZ
		mctwAddBox(grate, cx, yTop-barH*0.5, bz, innerX, barH, barW)
	}

	// Transverse cross-bars along Z.
	barCountX := int(math.Round(innerX / 0.24))
	if barCountX < bays*2 {
		barCountX = bays * 2
	}
	if barCountX > 48 {
		barCountX = 48
	}
	crossH := thick * 0.48
	crossW := 0.014
	for i := 0; i < barCountX; i++ {
		t := (float64(i) + 0.5) / float64(barCountX)
		bx := x0 + curbW + t*innerX
		mctwAddBox(grate, bx, yTop-crossH*0.5-0.002, cz, crossW, crossH, innerZ)
	}
}

// mctwAddHandrailX builds a tubular double handrail with stanchions and kickplate along X at fixed Z.
func mctwAddHandrailX(rail, steel *mctwSubmesh, x0, x1, z, yDeck, railH float64, posts, segs int, kickplate bool) {
	span := x1 - x0
	if span <= 1e-4 {
		return
	}
	if posts < 2 {
		posts = 2
	}
	tubeR := 0.022
	midR := 0.018
	postR := 0.022

	// Kickplate (toe-board) along deck edge.
	if kickplate {
		kickH := math.Min(0.14, railH*0.16)
		mctwAddBox(rail, 0.5*(x0+x1), yDeck+kickH*0.5, z, span, kickH, 0.016)
	}

	// Vertical tubular stanchions with steel base sockets.
	for i := 0; i < posts; i++ {
		t := float64(i) / float64(posts-1)
		px := x0 + t*span
		if !rail.addPost(px, yDeck, z) {
			continue
		}
		mctwAddBox(steel, px, yDeck+0.022, z, 0.075, 0.044, 0.075)
		mctwAddCylinderOriented(rail, mctwVec3{px, yDeck + 0.03, z}, mctwVec3{px, yDeck + railH, z}, postR, postR, segs, 0, false, false, true)
	}

	// Top handrail and mid-rail tubes.
	mctwAddCylinderOriented(rail, mctwVec3{x0, yDeck + railH, z}, mctwVec3{x1, yDeck + railH, z}, tubeR, tubeR, segs, 0, false, true, true)
	mctwAddCylinderOriented(rail, mctwVec3{x0, yDeck + railH*0.52, z}, mctwVec3{x1, yDeck + railH*0.52, z}, midR, midR, segs, 0, false, true, true)
}

// mctwAddHandrailZ builds a tubular double handrail with stanchions and kickplate along Z at fixed X.
func mctwAddHandrailZ(rail, steel *mctwSubmesh, x, z0, z1, yDeck, railH float64, posts, segs int, kickplate bool) {
	span := z1 - z0
	if span <= 1e-4 {
		return
	}
	if posts < 2 {
		posts = 2
	}
	tubeR := 0.022
	midR := 0.018
	postR := 0.022

	if kickplate {
		kickH := math.Min(0.14, railH*0.16)
		mctwAddBox(rail, x, yDeck+kickH*0.5, 0.5*(z0+z1), 0.016, kickH, span)
	}

	for i := 0; i < posts; i++ {
		t := float64(i) / float64(posts-1)
		pz := z0 + t*span
		if !rail.addPost(x, yDeck, pz) {
			continue
		}
		mctwAddBox(steel, x, yDeck+0.022, pz, 0.075, 0.044, 0.075)
		mctwAddCylinderOriented(rail, mctwVec3{x, yDeck + 0.03, pz}, mctwVec3{x, yDeck + railH, pz}, postR, postR, segs, 0, false, false, true)
	}

	mctwAddCylinderOriented(rail, mctwVec3{x, yDeck + railH, z0}, mctwVec3{x, yDeck + railH, z1}, tubeR, tubeR, segs, 0, false, true, true)
	mctwAddCylinderOriented(rail, mctwVec3{x, yDeck + railH*0.52, z0}, mctwVec3{x, yDeck + railH*0.52, z1}, midR, midR, segs, 0, false, true, true)
}

// mctwAddBeacon places a steel-mounted emissive industrial warning beacon at (x, y, z).
func mctwAddBeacon(steel, accent *mctwSubmesh, x, y, z, rad, h float64, segs int) {
	mctwAddCylinderOriented(steel, mctwVec3{x, y, z}, mctwVec3{x, y + h*0.26, z}, rad*1.15, rad*1.05, segs, 0, false, true, true)
	mctwAddCylinderOriented(accent, mctwVec3{x, y + h*0.26, z}, mctwVec3{x, y + h*0.84, z}, rad*0.88, rad*0.84, segs, 0, false, false, true)
	mctwAddCylinderOriented(steel, mctwVec3{x, y + h*0.84, z}, mctwVec3{x, y + h, z}, rad*0.92, rad*0.55, segs, 0, false, true, true)
}

// mctwAddStairFlight constructs a descending steel stair flight from (x0, deckH, z0) outward along dirZ (+1 or -1) down to Y = 0.
func mctwAddStairFlight(steel, grate, rail, accent *mctwSubmesh, xCenter, zEdge, dirZ, deckH, stairW, railH float64, segs int) {
	steps := int(math.Round(deckH / 0.21))
	if steps < 4 {
		steps = 4
	}
	if steps > 32 {
		steps = 32
	}
	runPerStep := 0.26
	totalRun := float64(steps) * runPerStep
	stepRise := deckH / float64(steps)
	halfW := stairW * 0.5

	// Twin sloped steel channel stringers.
	for _, sx := range []float64{-1, 1} {
		xS := xCenter + sx*halfW
		pTop := mctwVec3{xS, deckH - 0.08, zEdge}
		pBot := mctwVec3{xS, 0.11, zEdge + dirZ*totalRun}
		mctwAddOrientedBox(steel, pTop, pBot, 0.045, 0.16)
		// Grounded foot anchor plate at Y = 0.
		mctwAddBox(steel, xS, 0.022, zEdge+dirZ*totalRun, 0.16, 0.044, 0.22)
	}

	// Anti-slip grated stair treads + yellow safety nosing strips.
	for i := 0; i < steps; i++ {
		yTread := deckH - float64(i+1)*stepRise + 0.02
		zTread := zEdge + dirZ*(float64(i)+0.5)*runPerStep
		mctwAddBox(grate, xCenter, yTread, zTread, stairW-0.04, 0.036, runPerStep*0.92)
		mctwAddBox(rail, xCenter, yTread+0.012, zTread+dirZ*runPerStep*0.40, stairW-0.06, 0.018, 0.026)
	}

	// Sloped tubular handrails and vertical stanchions on both sides.
	postCount := int(math.Max(3, math.Round(totalRun/1.1)+1))
	for _, sx := range []float64{-1, 1} {
		xR := xCenter + sx*halfW
		topStart := mctwVec3{xR, deckH + railH, zEdge}
		topEnd := mctwVec3{xR, railH, zEdge + dirZ*totalRun}
		midStart := mctwVec3{xR, deckH + railH*0.52, zEdge}
		midEnd := mctwVec3{xR, railH * 0.52, zEdge + dirZ*totalRun}

		mctwAddCylinderOriented(rail, topStart, topEnd, 0.020, 0.020, segs, 0, false, true, true)
		mctwAddCylinderOriented(rail, midStart, midEnd, 0.016, 0.016, segs, 0, false, true, true)

		for p := 0; p < postCount; p++ {
			t := float64(p) / float64(postCount-1)
			yBase := deckH*(1.0-t) + 0.02
			zPost := zEdge + dirZ*totalRun*t
			mctwAddCylinderOriented(rail, mctwVec3{xR, yBase, zPost}, mctwVec3{xR, yBase + railH, zPost}, 0.019, 0.019, segs, 0, false, false, true)
		}
	}

	// Bottom step indicator beacon on right post.
	mctwAddBeacon(steel, accent, xCenter+halfW, railH+0.01, zEdge+dirZ*totalRun, 0.032, 0.09, segs)
}

// mctwAddCagedLadder builds a vertical industrial steel access ladder with safety cage hoops.
func mctwAddCagedLadder(steel, rail *mctwSubmesh, xCenter, zEdge, dirZ, yBottom, yTop, railH float64, segs int) {
	spanH := yTop - yBottom
	if spanH <= 0.4 {
		return
	}
	ladderW := 0.46
	standoff := 0.16
	zRail := zEdge + dirZ*standoff
	topY := yTop + railH*0.92

	// Twin vertical steel side rails extending above deck for handhold entry.
	for _, sx := range []float64{-1, 1} {
		rx := xCenter + sx*ladderW*0.5
		mctwAddBox(steel, rx, 0.5*(yBottom+topY), zRail, 0.028, topY-yBottom, 0.056)
		// Grounded foot pad at yBottom.
		mctwAddBox(steel, rx, yBottom+0.015, zRail, 0.09, 0.03, 0.11)
		// Standoff brackets attaching side rails to deck beam / structure.
		mctwAddBox(steel, rx, yTop-0.10, zEdge+dirZ*standoff*0.5, 0.036, 0.05, standoff)
		if spanH > 1.6 {
			mctwAddBox(steel, rx, yBottom+spanH*0.48, zEdge+dirZ*standoff*0.5, 0.036, 0.05, standoff)
		}
	}

	// Horizontal cylindrical steel rungs spaced ~0.30m apart.
	rungCount := int(math.Round(spanH / 0.30))
	if rungCount < 3 {
		rungCount = 3
	}
	for i := 1; i <= rungCount; i++ {
		ry := yBottom + (float64(i)-0.35)*(spanH/float64(rungCount))
		if ry > yTop-0.05 {
			continue
		}
		mctwAddCylinderOriented(steel,
			mctwVec3{xCenter - ladderW*0.5, ry, zRail},
			mctwVec3{xCenter + ladderW*0.5, ry, zRail},
			0.014, 0.014, segs, 0, false, false, false)
	}

	// Safety-yellow protective cage hoops and vertical cage straps.
	cageStart := math.Min(yBottom+1.8, yBottom+spanH*0.42)
	cageEnd := topY - 0.05
	cageR := 0.38
	cageCenterZ := zRail + dirZ*cageR*0.82
	hoopCount := int(math.Max(2, math.Round((cageEnd-cageStart)/0.75)+1))
	arcSegs := 10
	for h := 0; h < hoopCount; h++ {
		t := float64(h) / float64(hoopCount-1)
		hy := cageStart + t*(cageEnd-cageStart)
		for s := 0; s < arcSegs; s++ {
			a0 := -math.Pi*0.62 + (math.Pi*1.24)*float64(s)/float64(arcSegs)
			a1 := -math.Pi*0.62 + (math.Pi*1.24)*float64(s+1)/float64(arcSegs)
			p0 := mctwVec3{xCenter + cageR*math.Sin(a0), hy, cageCenterZ + dirZ*cageR*math.Cos(a0)}
			p1 := mctwVec3{xCenter + cageR*math.Sin(a1), hy, cageCenterZ + dirZ*cageR*math.Cos(a1)}
			mctwAddOrientedBox(rail, p0, p1, 0.018, 0.036)
		}
	}
	// Three vertical cage flat-bar straps.
	for _, ang := range []float64{-0.75, 0.0, 0.75} {
		sx := xCenter + cageR*math.Sin(ang)
		sz := cageCenterZ + dirZ*cageR*math.Cos(ang)
		mctwAddBox(rail, sx, 0.5*(cageStart+cageEnd), sz, 0.024, cageEnd-cageStart, 0.016)
	}
}

// mctwBuildStraight constructs a modular steel I-beam catwalk span with ribbed anti-slip grating,
// kickplates, tubular steel double handrails, and bolted H-beam support columns.
func mctwBuildStraight(cfg mctwNormalizedOpts, rng *mctwRNG, steel, grate, rail, accent *mctwSubmesh) {
	L := cfg.length
	W := cfg.width
	H := cfg.deckHeight
	RH := cfg.railHeight
	bays := cfg.bays
	segs := cfg.segments

	halfL := L * 0.5
	halfW := W * 0.5
	deckT := 0.055
	beamH := 0.18
	beamY := H - deckT - beamH*0.5
	colSize := 0.13
	colTopY := beamY - beamH*0.5

	// Ribbed anti-slip grating deck.
	mctwAddGratingDeck(grate, steel, -halfL, halfL, -halfW, halfW, H, deckT, bays)

	// Twin longitudinal steel I-beams along -Z and +Z edges.
	beamZ := halfW - 0.09
	mctwAddIBeamX(steel, -halfL, halfL, beamY, -beamZ, beamH, 0.11, 0.020, 0.016)
	mctwAddIBeamX(steel, -halfL, halfL, beamY, beamZ, beamH, 0.11, 0.020, 0.016)

	// Transverse cross-beams and bolted support columns at bay stations.
	for i := 0; i <= bays; i++ {
		t := float64(i) / float64(bays)
		x := -halfL + t*L
		mctwAddIBeamZ(steel, x, beamY, -beamZ, beamZ, beamH*0.86, 0.09, 0.018, 0.014)

		// Place support columns at both ends and every second bay for long spans.
		placeCol := i == 0 || i == bays || (bays >= 4 && i%2 == 0)
		if placeCol {
			colX := x
			if i == 0 {
				colX += colSize * 0.65
			} else if i == bays {
				colX -= colSize * 0.65
			}
			for _, sz := range []float64{-1, 1} {
				mctwAddSupportColumn(steel, colX, sz*beamZ, 0, colTopY, colSize, rng)
			}
			// Transverse horizontal tie strut + knee braces between column pair.
			if colTopY > 0.7 {
				tieY := colTopY * 0.42
				mctwAddOrientedBox(steel, mctwVec3{colX, tieY, -beamZ}, mctwVec3{colX, tieY, beamZ}, 0.045, 0.045)
				kneeDrop := math.Min(0.45, colTopY*0.35)
				mctwAddOrientedBox(steel, mctwVec3{colX, colTopY - kneeDrop, -beamZ}, mctwVec3{colX, colTopY, -beamZ + 0.35}, 0.04, 0.04)
				mctwAddOrientedBox(steel, mctwVec3{colX, colTopY - kneeDrop, beamZ}, mctwVec3{colX, colTopY, beamZ - 0.35}, 0.04, 0.04)
			}
		}
	}

	// Diagonal X-bracing between first and last column pairs on the sides if span is short or per bay.
	if colTopY > 0.8 {
		braceY0 := 0.18
		braceY1 := colTopY - 0.12
		xA := -halfL + colSize*0.65
		xB := halfL - colSize*0.65
		if bays >= 4 {
			xB = -halfL + (2.0/float64(bays))*L
		}
		for _, sz := range []float64{-1, 1} {
			mctwAddOrientedBox(steel, mctwVec3{xA, braceY0, sz * beamZ}, mctwVec3{xB, braceY1, sz * beamZ}, 0.028, 0.028)
			mctwAddOrientedBox(steel, mctwVec3{xA, braceY1, sz * beamZ}, mctwVec3{xB, braceY0, sz * beamZ}, 0.028, 0.028)
		}
	}

	// Tubular double handrails + kickplates on both sides.
	railZ := halfW - 0.04
	posts := bays + 1
	if posts < 3 {
		posts = 3
	}
	// Leave opening if stairs are enabled on +Z.
	if cfg.stairs {
		stairW := math.Min(W*0.78, math.Min(1.1, L*0.45))
		gapHalf := stairW * 0.52
		if -halfL < -gapHalf-0.15 {
			mctwAddHandrailX(rail, steel, -halfL, -gapHalf, railZ, H, RH, 2, segs, true)
		}
		if halfL > gapHalf+0.15 {
			mctwAddHandrailX(rail, steel, gapHalf, halfL, railZ, H, RH, 2, segs, true)
		}
		mctwAddStairFlight(steel, grate, rail, accent, 0, halfW, 1, H, stairW, RH, segs)
	} else {
		mctwAddHandrailX(rail, steel, -halfL, halfL, railZ, H, RH, posts, segs, true)
	}

	// Opposite handrail on -Z (with optional ladder).
	if cfg.ladder {
		gapHalf := 0.34
		if -halfL < -gapHalf-0.15 {
			mctwAddHandrailX(rail, steel, -halfL, -gapHalf, -railZ, H, RH, 2, segs, true)
		}
		if halfL > gapHalf+0.15 {
			mctwAddHandrailX(rail, steel, gapHalf, halfL, -railZ, H, RH, 2, segs, true)
		}
		mctwAddCagedLadder(steel, rail, 0, -halfW, -1, 0, H, RH, segs)
	} else {
		mctwAddHandrailX(rail, steel, -halfL, halfL, -railZ, H, RH, posts, segs, true)
	}

	// Emissive warning beacons at span ends + under-deck safety light strip.
	for _, sx := range []float64{-1, 1} {
		mctwAddBeacon(steel, accent, sx*(halfL-0.06), H+RH+0.01, railZ, 0.034, 0.095, segs)
		mctwAddBeacon(steel, accent, sx*(halfL-0.06), H+RH+0.01, -railZ, 0.034, 0.095, segs)
	}
	mctwAddBox(accent, 0, beamY-beamH*0.5-0.012, 0, L*0.76, 0.022, 0.06)
}

// mctwBuildJunction constructs an elevated square T/cross intersection landing platform
// with removable safety gates, corner bollards, and descending steel access stair flight.
func mctwBuildJunction(cfg mctwNormalizedOpts, rng *mctwRNG, steel, grate, rail, accent *mctwSubmesh) {
	L := cfg.length
	W := cfg.width
	H := cfg.deckHeight
	RH := cfg.railHeight
	bays := cfg.bays
	segs := cfg.segments

	// Central square landing platform with modular stub arms along X and Z.
	hubSize := math.Max(W*1.35, math.Min(L*0.65, W*2.0))
	halfHub := hubSize * 0.5
	armLen := math.Max(0.45, (L-hubSize)*0.5)
	halfW := W * 0.5
	deckT := 0.060
	beamH := 0.20
	beamY := H - deckT - beamH*0.5
	colSize := 0.15
	colTopY := beamY - beamH*0.5

	// Central square grating deck.
	mctwAddGratingDeck(grate, steel, -halfHub, halfHub, -halfHub, halfHub, H, deckT, bays)
	// Stub arms along -X, +X, and +Z (T-junction).
	mctwAddGratingDeck(grate, steel, -halfHub-armLen, -halfHub, -halfW, halfW, H, deckT, 1)
	mctwAddGratingDeck(grate, steel, halfHub, halfHub+armLen, -halfW, halfW, H, deckT, 1)
	mctwAddGratingDeck(grate, steel, -halfW, halfW, halfHub, halfHub+armLen, H, deckT, 1)

	// Perimeter steel I-beam frame beneath central landing.
	frameOff := halfHub - 0.10
	mctwAddIBeamX(steel, -halfHub, halfHub, beamY, -frameOff, beamH, 0.12, 0.022, 0.018)
	mctwAddIBeamX(steel, -halfHub, halfHub, beamY, frameOff, beamH, 0.12, 0.022, 0.018)
	mctwAddIBeamZ(steel, -frameOff, beamY, -halfHub, halfHub, beamH, 0.12, 0.022, 0.018)
	mctwAddIBeamZ(steel, frameOff, beamY, -halfHub, halfHub, beamH, 0.12, 0.022, 0.018)
	// Internal cross girders.
	mctwAddIBeamX(steel, -halfHub, halfHub, beamY, 0, beamH*0.85, 0.10, 0.018, 0.014)
	mctwAddIBeamZ(steel, 0, beamY, -halfHub, halfHub, beamH*0.85, 0.10, 0.018, 0.014)

	// Support I-beams under the 3 stub arms.
	armBeamZ := halfW - 0.08
	for _, sz := range []float64{-1, 1} {
		mctwAddIBeamX(steel, -halfHub-armLen, -halfHub, beamY, sz*armBeamZ, beamH*0.85, 0.10, 0.018, 0.014)
		mctwAddIBeamX(steel, halfHub, halfHub+armLen, beamY, sz*armBeamZ, beamH*0.85, 0.10, 0.018, 0.014)
		mctwAddIBeamZ(steel, sz*armBeamZ, beamY, halfHub, halfHub+armLen, beamH*0.85, 0.10, 0.018, 0.014)
	}

	// 4 corner H-beam support columns grounded at Y = 0 with perimeter X-bracing.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mctwAddSupportColumn(steel, sx*frameOff, sz*frameOff, 0, colTopY, colSize, rng)
		}
	}
	if colTopY > 0.8 {
		y0, y1 := 0.20, colTopY-0.12
		for _, sx := range []float64{-1, 1} {
			mctwAddOrientedBox(steel, mctwVec3{sx * frameOff, y0, -frameOff}, mctwVec3{sx * frameOff, y1, frameOff}, 0.030, 0.030)
			mctwAddOrientedBox(steel, mctwVec3{sx * frameOff, y1, -frameOff}, mctwVec3{sx * frameOff, y0, frameOff}, 0.030, 0.030)
		}
		mctwAddOrientedBox(steel, mctwVec3{-frameOff, y0, frameOff}, mctwVec3{frameOff, y1, frameOff}, 0.030, 0.030)
		mctwAddOrientedBox(steel, mctwVec3{-frameOff, y1, frameOff}, mctwVec3{frameOff, y0, frameOff}, 0.030, 0.030)
	}

	// Corner safety bollards on the 4 inner deck corners.
	bollardOff := halfHub - 0.12
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx, bz := sx*bollardOff, sz*bollardOff
			mctwAddCylinderOriented(steel, mctwVec3{bx, H, bz}, mctwVec3{bx, H + 0.05, bz}, 0.085, 0.080, segs, 0, false, false, true)
			mctwAddCylinderOriented(rail, mctwVec3{bx, H + 0.05, bz}, mctwVec3{bx, H + RH*0.72, bz}, 0.062, 0.060, segs, 0, false, false, true)
			mctwAddBeacon(steel, accent, bx, H+RH*0.72, bz, 0.044, 0.10, segs)
		}
	}

	// Handrails along stub arms and hub perimeter segments.
	railOff := halfHub - 0.04
	armRailOff := halfW - 0.04
	// -X and +X arm side rails.
	for _, sz := range []float64{-1, 1} {
		mctwAddHandrailX(rail, steel, -halfHub-armLen, -halfHub, sz*armRailOff, H, RH, 2, segs, true)
		mctwAddHandrailX(rail, steel, halfHub, halfHub+armLen, sz*armRailOff, H, RH, 2, segs, true)
	}
	// +Z arm side rails.
	for _, sx := range []float64{-1, 1} {
		mctwAddHandrailZ(rail, steel, sx*armRailOff, halfHub, halfHub+armLen, H, RH, 2, segs, true)
	}
	// Hub corner infill rails between arms.
	if railOff > armRailOff+0.08 {
		for _, sx := range []float64{-1, 1} {
			mctwAddHandrailZ(rail, steel, sx*railOff, -railOff, -armRailOff, H, RH, 2, segs, true)
			mctwAddHandrailZ(rail, steel, sx*railOff, armRailOff, railOff, H, RH, 2, segs, true)
		}
		mctwAddHandrailX(rail, steel, -railOff, -armRailOff, railOff, H, RH, 2, segs, true)
		mctwAddHandrailX(rail, steel, armRailOff, railOff, railOff, H, RH, 2, segs, true)
	}

	// Removable safety swing-gate across the +Z branch opening (hinged yellow frame + latch bar).
	gateY0 := H + 0.14
	gateY1 := H + RH*0.92
	gateZ := halfHub + armLen - 0.06
	gateSpan := W * 0.84
	mctwAddCylinderOriented(steel, mctwVec3{-gateSpan * 0.5, H, gateZ}, mctwVec3{-gateSpan * 0.5, gateY1 + 0.05, gateZ}, 0.028, 0.028, segs, 0, false, false, true)
	mctwAddCylinderOriented(rail, mctwVec3{-gateSpan * 0.5, gateY1, gateZ}, mctwVec3{gateSpan * 0.46, gateY1, gateZ}, 0.020, 0.020, segs, 0, false, true, true)
	mctwAddCylinderOriented(rail, mctwVec3{-gateSpan * 0.5, 0.5 * (gateY0 + gateY1), gateZ}, mctwVec3{gateSpan * 0.46, 0.5 * (gateY0 + gateY1), gateZ}, 0.017, 0.017, segs, 0, false, true, true)
	mctwAddCylinderOriented(rail, mctwVec3{-gateSpan * 0.5, gateY0, gateZ}, mctwVec3{gateSpan * 0.46, gateY0, gateZ}, 0.017, 0.017, segs, 0, false, true, true)
	mctwAddCylinderOriented(rail, mctwVec3{gateSpan * 0.46, gateY0, gateZ}, mctwVec3{gateSpan * 0.46, gateY1, gateZ}, 0.019, 0.019, segs, 0, false, true, true)
	// Diagonal gate brace.
	mctwAddOrientedBox(rail, mctwVec3{-gateSpan * 0.48, gateY0, gateZ}, mctwVec3{gateSpan * 0.44, gateY1, gateZ}, 0.020, 0.020)

	// Descending steel access stair flight on -Z side of the landing.
	stairW := math.Min(W*0.86, hubSize*0.68)
	if railOff > stairW*0.5+0.08 {
		mctwAddHandrailX(rail, steel, -railOff, -stairW*0.52, -railOff, H, RH, 2, segs, true)
		mctwAddHandrailX(rail, steel, stairW*0.52, railOff, -railOff, H, RH, 2, segs, true)
	}
	mctwAddStairFlight(steel, grate, rail, accent, 0, -halfHub, -1, H, stairW, RH, segs)

	// Extra stair flight if -stairs=true is explicitly requested on junction.
	if cfg.stairs {
		mctwAddStairFlight(steel, grate, rail, accent, 0, halfHub+armLen, 1, H, stairW*0.85, RH, segs)
	}
	if cfg.ladder {
		mctwAddCagedLadder(steel, rail, halfHub+armLen*0.5, -halfW, -1, 0, H, RH, segs)
	}
}

// mctwBuildSuspended constructs a ceiling-hung factory/theater lighting catwalk suspended
// by steel tension rods & open-web truss girders with an under-deck cable tray.
func mctwBuildSuspended(cfg mctwNormalizedOpts, rng *mctwRNG, steel, grate, rail, accent *mctwSubmesh) {
	L := cfg.length
	W := cfg.width
	H := cfg.deckHeight
	RH := cfg.railHeight
	bays := cfg.bays
	segs := cfg.segments

	halfL := L * 0.5
	halfW := W * 0.5
	deckT := 0.050
	trussBotY := H - deckT - 0.24
	trussTopY := H + RH
	rodTopY := trussTopY + 1.35

	// Ribbed grating deck at Y = deckHeight.
	mctwAddGratingDeck(grate, steel, -halfL, halfL, -halfW, halfW, H, deckT, bays)

	// Side open-web Warren truss girders along -Z and +Z.
	trussZ := halfW + 0.03
	bayLen := L / float64(bays)
	for _, sz := range []float64{-1, 1} {
		z := sz * trussZ
		// Lower and upper steel chords.
		mctwAddBox(steel, 0, trussBotY, z, L+0.08, 0.065, 0.065)
		mctwAddBox(steel, 0, H-deckT*0.5, z, L+0.08, 0.055, 0.055)
		// Tubular handrail top chord and mid-rail.
		mctwAddCylinderOriented(rail, mctwVec3{-halfL, trussTopY, z}, mctwVec3{halfL, trussTopY, z}, 0.022, 0.022, segs, 0, false, true, true)
		mctwAddCylinderOriented(rail, mctwVec3{-halfL, H + RH*0.52, z}, mctwVec3{halfL, H + RH*0.52, z}, 0.017, 0.017, segs, 0, false, true, true)
		// Kickplate.
		mctwAddBox(rail, 0, H+0.065, sz*(halfW-0.02), L, 0.13, 0.015)

		for i := 0; i <= bays; i++ {
			x := -halfL + float64(i)*bayLen
			// Vertical truss post from lower chord to top handrail.
			mctwAddBox(steel, x, 0.5*(trussBotY+trussTopY), z, 0.048, trussTopY-trussBotY, 0.048)

			// Ceiling suspension tension rod with turnbuckle and ceiling anchor plate.
			if i == 0 || i == bays || i%2 == 0 {
				rodR := 0.018
				mctwAddCylinderOriented(steel, mctwVec3{x, trussTopY, z}, mctwVec3{x, rodTopY - 0.04, z}, rodR, rodR, segs, 0, false, false, false)
				// Turnbuckle sleeve midway up rod.
				tbY := 0.5 * (trussTopY + rodTopY)
				rot := rng.Float64() * math.Pi / 3.0
				mctwAddCylinderOriented(steel, mctwVec3{x, tbY - 0.14, z}, mctwVec3{x, tbY + 0.14, z}, rodR*1.9, rodR*1.9, 6, rot, true, true, true)
				// Ceiling clevis bracket and square mounting plate.
				mctwAddBox(steel, x, rodTopY-0.02, z, 0.22, 0.04, 0.22)
				mctwAddBox(steel, x, rodTopY-0.07, z, 0.07, 0.08, 0.07)
			}

			// Diagonal Warren truss web struts per bay.
			if i < bays {
				xNext := x + bayLen
				if i%2 == 0 {
					mctwAddOrientedBox(steel, mctwVec3{x, trussBotY, z}, mctwVec3{xNext, H - deckT*0.5, z}, 0.032, 0.032)
					mctwAddOrientedBox(steel, mctwVec3{x, H, z}, mctwVec3{xNext, trussTopY, z}, 0.026, 0.026)
				} else {
					mctwAddOrientedBox(steel, mctwVec3{x, H - deckT*0.5, z}, mctwVec3{xNext, trussBotY, z}, 0.032, 0.032)
					mctwAddOrientedBox(steel, mctwVec3{x, trussTopY, z}, mctwVec3{xNext, H, z}, 0.026, 0.026)
				}
			}
		}
	}

	// Transverse under-deck floor beams at each bay station.
	for i := 0; i <= bays; i++ {
		x := -halfL + float64(i)*bayLen
		mctwAddIBeamZ(steel, x, trussBotY+0.08, -trussZ, trussZ, 0.14, 0.08, 0.016, 0.012)
	}

	// Under-deck cable tray suspended on C-brackets with conduit pipes.
	trayW := math.Min(W*0.42, 0.48)
	trayY := trussBotY - 0.14
	mctwAddBox(grate, 0, trayY, 0, L*0.96, 0.022, trayW)
	mctwAddBox(steel, 0, trayY+0.035, -trayW*0.5, L*0.96, 0.07, 0.016)
	mctwAddBox(steel, 0, trayY+0.035, trayW*0.5, L*0.96, 0.07, 0.016)
	for i := 0; i <= bays; i++ {
		x := -halfL + float64(i)*bayLen
		for _, sz := range []float64{-1, 1} {
			mctwAddBox(steel, x, 0.5*(trayY+trussBotY), sz*trayW*0.52, 0.028, trussBotY-trayY+0.04, 0.028)
		}
	}
	// Three parallel conduit runs inside the cable tray.
	for _, off := range []float64{-0.28, 0.0, 0.28} {
		cz := off * trayW
		mctwAddCylinderOriented(rail, mctwVec3{-halfL * 0.96, trayY + 0.032, cz}, mctwVec3{halfL * 0.96, trayY + 0.032, cz}, 0.018, 0.018, segs, 0, false, true, true)
	}

	// Emissive under-deck work light bars along both truss undersides.
	for i := 0; i < bays; i++ {
		bx := -halfL + (float64(i)+0.5)*bayLen
		for _, sz := range []float64{-1, 1} {
			mctwAddBox(steel, bx, trussBotY-0.045, sz*(halfW-0.12), bayLen*0.58, 0.032, 0.08)
			mctwAddBox(accent, bx, trussBotY-0.066, sz*(halfW-0.12), bayLen*0.52, 0.018, 0.055)
		}
	}

	if cfg.stairs {
		stairW := math.Min(W*0.75, 1.0)
		mctwAddStairFlight(steel, grate, rail, accent, 0, halfW, 1, H, stairW, RH, segs)
	}
	if cfg.ladder {
		mctwAddCagedLadder(steel, rail, 0, -halfW, -1, 0, H, RH, segs)
	}
}

// mctwBuildRefinery constructs a heavy corroded industrial mezzanine with safety-yellow handrails,
// caged vertical access ladder, and under-deck pipe-clamp brackets with process piping.
func mctwBuildRefinery(cfg mctwNormalizedOpts, rng *mctwRNG, steel, grate, rail, accent *mctwSubmesh) {
	L := cfg.length
	W := cfg.width
	H := cfg.deckHeight
	RH := cfg.railHeight
	bays := cfg.bays
	segs := cfg.segments

	halfL := L * 0.5
	halfW := W * 0.5
	deckT := 0.068
	beamH := 0.24
	beamY := H - deckT - beamH*0.5
	colSize := 0.17
	colTopY := beamY - beamH*0.5

	// Heavy industrial grating mezzanine deck.
	mctwAddGratingDeck(grate, steel, -halfL, halfL, -halfW, halfW, H, deckT, bays)

	// Extra-heavy wide-flange longitudinal I-beams and cross girders.
	beamZ := halfW - 0.11
	mctwAddIBeamX(steel, -halfL, halfL, beamY, -beamZ, beamH, 0.15, 0.026, 0.020)
	mctwAddIBeamX(steel, -halfL, halfL, beamY, beamZ, beamH, 0.15, 0.026, 0.020)
	mctwAddIBeamX(steel, -halfL, halfL, beamY, 0, beamH*0.88, 0.12, 0.020, 0.016)

	for i := 0; i <= bays; i++ {
		t := float64(i) / float64(bays)
		x := -halfL + t*L
		mctwAddIBeamZ(steel, x, beamY, -beamZ, beamZ, beamH*0.88, 0.12, 0.020, 0.016)

		if i == 0 || i == bays || (bays >= 3 && i%2 == 0) {
			colX := x
			if i == 0 {
				colX += colSize * 0.65
			} else if i == bays {
				colX -= colSize * 0.65
			}
			for _, sz := range []float64{-1, 1} {
				mctwAddSupportColumn(steel, colX, sz*beamZ, 0, colTopY, colSize, rng)
			}
			if colTopY > 0.7 {
				mctwAddOrientedBox(steel, mctwVec3{colX, colTopY * 0.45, -beamZ}, mctwVec3{colX, colTopY * 0.45, beamZ}, 0.055, 0.055)
			}
		}
	}

	// Under-deck industrial process pipes held by bolted U-clamp brackets.
	pipeY := beamY - beamH*0.5 - 0.11
	pipeOffsets := []struct {
		z float64
		r float64
	}{
		{-W * 0.24, 0.068},
		{W * 0.24, 0.054},
	}
	for _, p := range pipeOffsets {
		mctwAddCylinderOriented(steel, mctwVec3{-halfL * 1.02, pipeY, p.z}, mctwVec3{halfL * 1.02, pipeY, p.z}, p.r, p.r, segs, 0, false, true, true)
		// Pipe-clamp hanger brackets and flange rings at every bay station.
		for i := 0; i <= bays; i++ {
			x := -halfL + (float64(i)/float64(bays))*L
			// Flange collar on pipe.
			mctwAddCylinderOriented(rail, mctwVec3{x - 0.028, pipeY, p.z}, mctwVec3{x + 0.028, pipeY, p.z}, p.r*1.26, p.r*1.26, segs, 0, false, true, true)
			// Twin vertical clamp hanger rods up to cross-beam.
			for _, dz := range []float64{-1, 1} {
				mctwAddBox(steel, x, 0.5*(pipeY+beamY-beamH*0.5), p.z+dz*(p.r+0.022), 0.026, (beamY-beamH*0.5)-pipeY+p.r, 0.026)
			}
			// Bottom clamp saddle bar.
			mctwAddBox(steel, x, pipeY-p.r-0.016, p.z, 0.044, 0.024, (p.r+0.036)*2)
		}
	}

	// Safety-yellow handrails with tall kickplates, leaving access gap for the caged ladder on +Z.
	railZ := halfW - 0.04
	ladderX := 0.0
	if bays >= 2 {
		ladderX = -halfL + 0.5*(L/float64(bays))
	}
	gapHalf := 0.34
	if ladderX-gapHalf > -halfL+0.12 {
		mctwAddHandrailX(rail, steel, -halfL, ladderX-gapHalf, railZ, H, RH, 2, segs, true)
	}
	if ladderX+gapHalf < halfL-0.12 {
		mctwAddHandrailX(rail, steel, ladderX+gapHalf, halfL, railZ, H, RH, bays+1, segs, true)
	}
	mctwAddCagedLadder(steel, rail, ladderX, halfW, 1, 0, H, RH, segs)

	// Opposite handrail on -Z (with optional extra ladder or stairs).
	if cfg.stairs {
		stairW := math.Min(W*0.78, math.Min(1.05, L*0.42))
		stGap := stairW * 0.52
		if -halfL < -stGap-0.12 {
			mctwAddHandrailX(rail, steel, -halfL, -stGap, -railZ, H, RH, 2, segs, true)
		}
		if halfL > stGap+0.12 {
			mctwAddHandrailX(rail, steel, stGap, halfL, -railZ, H, RH, 2, segs, true)
		}
		mctwAddStairFlight(steel, grate, rail, accent, 0, -halfW, -1, H, stairW, RH, segs)
	} else {
		mctwAddHandrailX(rail, steel, -halfL, halfL, -railZ, H, RH, bays+1, segs, true)
	}
	if cfg.ladder {
		mctwAddCagedLadder(steel, rail, halfL*0.45, -halfW, -1, 0, H, RH, segs)
	}

	// Hazard warning beacons at ladder entry and deck corners.
	mctwAddBeacon(steel, accent, ladderX-gapHalf, H+RH+0.01, railZ, 0.040, 0.11, segs)
	mctwAddBeacon(steel, accent, ladderX+gapHalf, H+RH+0.01, railZ, 0.040, 0.11, segs)
	mctwAddBeacon(steel, accent, halfL-0.06, H+RH+0.01, -railZ, 0.038, 0.10, segs)
}

// mctwBuildSciFi constructs a sleek beveled armored starship engineering catwalk with
// illuminated cyan floor edge strips, angled glass/alloy balustrades, and glowing status beacons.
func mctwBuildSciFi(cfg mctwNormalizedOpts, rng *mctwRNG, steel, grate, rail, accent *mctwSubmesh) {
	L := cfg.length
	W := cfg.width
	H := cfg.deckHeight
	RH := cfg.railHeight
	bays := cfg.bays
	segs := cfg.segments

	halfL := L * 0.5
	halfW := W * 0.5
	deckT := 0.08
	hullDepth := 0.24
	hullBotY := H - hullDepth

	// Armored beveled deck hull: upper wide deck + tapered lower armored keel.
	mctwAddBox(steel, 0, H-deckT*0.5, 0, L, deckT, W)
	mctwAddBox(steel, 0, H-deckT-0.065, 0, L*0.99, 0.13, W*0.84)
	mctwAddBox(steel, 0, hullBotY+0.025, 0, L*0.97, 0.05, W*0.64)

	// Recessed technical grating center panels along the walkway.
	bayLen := L / float64(bays)
	grateW := W * 0.62
	for i := 0; i < bays; i++ {
		bx := -halfL + (float64(i)+0.5)*bayLen
		panelLen := bayLen * 0.84
		mctwAddBox(grate, bx, H+0.004, 0, panelLen, 0.014, grateW)
		// Transverse tech ribs inside each recessed bay panel.
		ribs := 4
		for r := 0; r < ribs; r++ {
			rx := bx - panelLen*0.42 + (float64(r)/float64(ribs-1))*panelLen*0.84
			mctwAddBox(steel, rx, H+0.008, 0, 0.022, 0.012, grateW*0.96)
		}
		// Illuminated bay divider accent strip across the deck.
		if i > 0 {
			divX := -halfL + float64(i)*bayLen
			mctwAddBox(accent, divX, H+0.006, 0, 0.028, 0.012, grateW*1.04)
		}
	}

	// Continuous illuminated cyan floor edge strips along both sides of the deck.
	stripZ := halfW - 0.11
	for _, sz := range []float64{-1, 1} {
		mctwAddBox(accent, 0, H+0.007, sz*stripZ, L*0.98, 0.014, 0.042)
		// Under-hull edge accent glow line.
		mctwAddBox(accent, 0, H-deckT-0.065, sz*(W*0.425), L*0.94, 0.022, 0.018)
	}

	// Angled futuristic A-frame support pylons grounded at Y = 0.
	for i := 0; i <= bays; i++ {
		if i != 0 && i != bays && !(bays >= 4 && i%2 == 0) {
			continue
		}
		px := -halfL + float64(i)*bayLen
		if i == 0 {
			px += 0.22
		} else if i == bays {
			px -= 0.22
		}
		topOff := W * 0.28
		botOff := W * 0.44
		for _, sz := range []float64{-1, 1} {
			// Grounded armored foot pad at Y = 0.
			mctwAddBox(steel, px, 0.032, sz*botOff, 0.24, 0.064, 0.28)
			// Canted armored leg strut.
			mctwAddOrientedBox(steel, mctwVec3{px, 0.05, sz * botOff}, mctwVec3{px, hullBotY + 0.02, sz * topOff}, 0.12, 0.14)
		}
		// Cross-beam tie between pylon legs.
		if hullBotY > 0.7 {
			mctwAddBox(steel, px, hullBotY*0.48, 0, 0.08, 0.10, W*0.74)
			mctwAddBox(accent, px, hullBotY*0.48, 0, 0.095, 0.028, W*0.52)
		}
	}

	// Angled glass/alloy balustrades canted outward along both -Z and +Z edges.
	cantOut := 0.16
	for _, sz := range []float64{-1, 1} {
		zBot := sz * (halfW - 0.03)
		zTop := sz * (halfW + cantOut)

		// Sleek beveled top alloy rail.
		mctwAddBox(steel, 0, H+RH, zTop, L+0.04, 0.052, 0.072)
		mctwAddBox(accent, 0, H+RH-0.028, zTop-sz*0.02, L*0.96, 0.014, 0.018)

		// Canted stanchion pylons at each bay station.
		for i := 0; i <= bays; i++ {
			x := -halfL + float64(i)*bayLen
			mctwAddOrientedBox(steel, mctwVec3{x, H, zBot}, mctwVec3{x, H + RH, zTop}, 0.068, 0.052)

			// Angled translucent-look alloy/glass balustrade infill panel per bay.
			if i < bays {
				pad := bayLen * 0.07
				mctwAddSlantedPanelX(rail,
					x+pad, x+bayLen-pad,
					H+RH*0.12, zBot+sz*cantOut*0.12,
					H+RH*0.90, zBot+sz*cantOut*0.90,
					0.022)
			}
		}

		// Glowing futuristic status beacons at both ends of the balustrade.
		for _, sx := range []float64{-1, 1} {
			bx := sx * (halfL - 0.04)
			jitter := (rng.Float64() - 0.5) * 0.004
			mctwAddBeacon(steel, accent, bx, H+RH+0.026, zTop+jitter, 0.038, 0.12, segs)
		}
	}

	if cfg.stairs {
		stairW := math.Min(W*0.76, 1.05)
		mctwAddStairFlight(steel, grate, rail, accent, 0, halfW, 1, H, stairW, RH, segs)
	}
	if cfg.ladder {
		mctwAddCagedLadder(steel, rail, 0, -halfW, -1, 0, H, RH, segs)
	}
}

func mctwNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mctwRNG struct {
	state uint64
}

func mctwNewRNG(seed int64) *mctwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mctwRNG{state: s}
}

func (r *mctwRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mctwRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mctwCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mctwCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mctwCleanZero(v[0]), mctwCleanZero(v[1]), mctwCleanZero(v[2])}
}

func mctwIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mctwParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mctwSRGBToLinear(float64(r) / 255.0),
		mctwSRGBToLinear(float64(g) / 255.0),
		mctwSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mctwSRGBToLinear(c float64) float64 {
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

func mctwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcatwalk-*.tmp")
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
