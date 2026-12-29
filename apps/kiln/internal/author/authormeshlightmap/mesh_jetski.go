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
	mjskDefaultPreset     = "racing"
	mjskDefaultSteerAngle = 0.0
	mjskDefaultSponsons   = true
	mjskDefaultSegments   = 20
	mjskDefaultSeed       = int64(1)

	mjskMinSegments   = 8
	mjskMaxSegments   = 64
	mjskMaxSteerAngle = 40.0
)

// MeshJetskiOptions configures BuildMeshJetski and WriteMeshJetskiGLB.
type MeshJetskiOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	SteerAngle  float64
	Sponsons    bool
	Segments    int
	Seed        int64
	HullColor   string
	DeckColor   string
	AccentColor string
	SeatColor   string
	TrimColor   string
}

// DefaultMeshJetskiOptions returns the default procedural personal watercraft options.
func DefaultMeshJetskiOptions() MeshJetskiOptions {
	return MeshJetskiOptions{
		Preset:     mjskDefaultPreset,
		Length:     0, // 0 selects preset default
		Width:      0, // 0 selects preset default
		Height:     0, // 0 selects preset default
		SteerAngle: mjskDefaultSteerAngle,
		Sponsons:   mjskDefaultSponsons,
		Segments:   mjskDefaultSegments,
		Seed:       mjskDefaultSeed,
	}
}

// MeshJetskiReport summarizes a BuildMeshJetski or WriteMeshJetskiGLB run.
type MeshJetskiReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	Height     float64    `json:"height"`
	SteerAngle float64    `json:"steerAngle"`
	Sponsons   bool       `json:"sponsons"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mjskPresetSpec struct {
	length        float64
	width         float64
	height        float64
	hullHex       string
	deckHex       string
	accentHex     string
	seatHex       string
	trimHex       string
	emissiveHex   string
	glassHex      string
	hullRoughness float32
	hullMetallic  float32
	deckRoughness float32
	deckMetallic  float32
	accentRough   float32
	accentMetal   float32
	emissiveGain  float32
	glassAlpha    float32
}

func mjskSpecForPreset(preset string) mjskPresetSpec {
	switch preset {
	case "standup":
		return mjskPresetSpec{
			length:        2.25,
			width:         0.72,
			height:        0.94,
			hullHex:       "#1b2028",
			deckHex:       "#eef2f6",
			accentHex:     "#22d46b",
			seatHex:       "#1e2228",
			trimHex:       "#bcc6d0",
			emissiveHex:   "#40f0ff",
			glassHex:      "#1d2c3a",
			hullRoughness: 0.22,
			hullMetallic:  0.15,
			deckRoughness: 0.20,
			deckMetallic:  0.10,
			accentRough:   0.26,
			accentMetal:   0.18,
			emissiveGain:  1.8,
			glassAlpha:    0.72,
		}
	case "rescue":
		return mjskPresetSpec{
			length:        3.30,
			width:         1.22,
			height:        1.14,
			hullHex:       "#c81e1e",
			deckHex:       "#f4c41c",
			accentHex:     "#f5f7fa",
			seatHex:       "#20242a",
			trimHex:       "#c4ccd4",
			emissiveHex:   "#ff7b14",
			glassHex:      "#202d3a",
			hullRoughness: 0.24,
			hullMetallic:  0.12,
			deckRoughness: 0.26,
			deckMetallic:  0.08,
			accentRough:   0.28,
			accentMetal:   0.10,
			emissiveGain:  2.4,
			glassAlpha:    0.74,
		}
	case "touring":
		return mjskPresetSpec{
			length:        3.55,
			width:         1.28,
			height:        1.26,
			hullHex:       "#e8edf2",
			deckHex:       "#1d3557",
			accentHex:     "#d4a84f",
			seatHex:       "#4a3525",
			trimHex:       "#cfd6de",
			emissiveHex:   "#66ddff",
			glassHex:      "#233a4d",
			hullRoughness: 0.18,
			hullMetallic:  0.14,
			deckRoughness: 0.20,
			deckMetallic:  0.22,
			accentRough:   0.24,
			accentMetal:   0.52,
			emissiveGain:  1.8,
			glassAlpha:    0.58,
		}
	case "hydrofoil":
		return mjskPresetSpec{
			length:        2.65,
			width:         0.96,
			height:        1.22,
			hullHex:       "#171b22",
			deckHex:       "#2a3340",
			accentHex:     "#00d8ff",
			seatHex:       "#181c22",
			trimHex:       "#8c99aa",
			emissiveHex:   "#00f2ff",
			glassHex:      "#153a4a",
			hullRoughness: 0.26,
			hullMetallic:  0.34,
			deckRoughness: 0.28,
			deckMetallic:  0.30,
			accentRough:   0.20,
			accentMetal:   0.45,
			emissiveGain:  2.8,
			glassAlpha:    0.62,
		}
	default: // "racing"
		return mjskPresetSpec{
			length:        3.15,
			width:         1.18,
			height:        1.12,
			hullHex:       "#1248a8",
			deckHex:       "#edf2f7",
			accentHex:     "#ff5a1f",
			seatHex:       "#1d2128",
			trimHex:       "#bcc6d0",
			emissiveHex:   "#38e8ff",
			glassHex:      "#1b2b3a",
			hullRoughness: 0.18,
			hullMetallic:  0.16,
			deckRoughness: 0.20,
			deckMetallic:  0.12,
			accentRough:   0.22,
			accentMetal:   0.20,
			emissiveGain:  2.0,
			glassAlpha:    0.66,
		}
	}
}

type mjskNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	steerRad    float64
	steerDeg    float64
	sponsons    bool
	segments    int
	seed        int64
	hullColor   [3]float64
	deckColor   [3]float64
	accentColor [3]float64
	seatColor   [3]float64
	trimColor   [3]float64
	emissiveCol [3]float64
	glassColor  [3]float64
	spec        mjskPresetSpec
}

func mjskNormalizeOptions(opts MeshJetskiOptions) (mjskNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mjskDefaultPreset
	}
	switch preset {
	case "racing", "standup", "rescue", "touring", "hydrofoil":
	default:
		return mjskNormalizedOpts{}, fmt.Errorf("gen mesh jetski: unsupported preset %q (want racing, standup, rescue, touring, or hydrofoil)", opts.Preset)
	}

	spec := mjskSpecForPreset(preset)

	length := opts.Length
	if !mjskIsFinite(length) || length < 0 {
		return mjskNormalizedOpts{}, fmt.Errorf("gen mesh jetski: length must be finite and >= 0, got %v", opts.Length)
	}
	if length == 0 {
		length = spec.length
	}

	width := opts.Width
	if !mjskIsFinite(width) || width < 0 {
		return mjskNormalizedOpts{}, fmt.Errorf("gen mesh jetski: width must be finite and >= 0, got %v", opts.Width)
	}
	if width == 0 {
		width = spec.width
	}

	height := opts.Height
	if !mjskIsFinite(height) || height < 0 {
		return mjskNormalizedOpts{}, fmt.Errorf("gen mesh jetski: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = spec.height
	}

	if !mjskIsFinite(opts.SteerAngle) || opts.SteerAngle < -mjskMaxSteerAngle || opts.SteerAngle > mjskMaxSteerAngle {
		return mjskNormalizedOpts{}, fmt.Errorf("gen mesh jetski: steer-angle must be in [%.0f, %.0f], got %v", -mjskMaxSteerAngle, mjskMaxSteerAngle, opts.SteerAngle)
	}

	if opts.Segments < mjskMinSegments || opts.Segments > mjskMaxSegments {
		return mjskNormalizedOpts{}, fmt.Errorf("gen mesh jetski: segments must be in [%d, %d], got %d", mjskMinSegments, mjskMaxSegments, opts.Segments)
	}

	parseOptColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mjskParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	hullCol, err := parseOptColor(opts.HullColor, spec.hullHex, "hull-color")
	if err != nil {
		return mjskNormalizedOpts{}, err
	}
	deckCol, err := parseOptColor(opts.DeckColor, spec.deckHex, "deck-color")
	if err != nil {
		return mjskNormalizedOpts{}, err
	}
	accentCol, err := parseOptColor(opts.AccentColor, spec.accentHex, "accent-color")
	if err != nil {
		return mjskNormalizedOpts{}, err
	}
	seatCol, err := parseOptColor(opts.SeatColor, spec.seatHex, "seat-color")
	if err != nil {
		return mjskNormalizedOpts{}, err
	}
	trimCol, err := parseOptColor(opts.TrimColor, spec.trimHex, "trim-color")
	if err != nil {
		return mjskNormalizedOpts{}, err
	}
	emissiveCol, err := mjskParseHexRGBLinear(spec.emissiveHex)
	if err != nil {
		return mjskNormalizedOpts{}, err
	}
	glassCol, err := mjskParseHexRGBLinear(spec.glassHex)
	if err != nil {
		return mjskNormalizedOpts{}, err
	}

	return mjskNormalizedOpts{
		preset:      preset,
		length:      length,
		width:       width,
		height:      height,
		steerRad:    opts.SteerAngle * math.Pi / 180.0,
		steerDeg:    opts.SteerAngle,
		sponsons:    opts.Sponsons,
		segments:    opts.Segments,
		seed:        opts.Seed,
		hullColor:   hullCol,
		deckColor:   deckCol,
		accentColor: accentCol,
		seatColor:   seatCol,
		trimColor:   trimCol,
		emissiveCol: emissiveCol,
		glassColor:  glassCol,
		spec:        spec,
	}, nil
}

type mjskAssembly struct {
	hull     *mjskSubmesh
	deck     *mjskSubmesh
	accent   *mjskSubmesh
	seat     *mjskSubmesh
	trim     *mjskSubmesh
	emissive *mjskSubmesh
	glass    *mjskSubmesh
}

func mjskNewAssembly() *mjskAssembly {
	return &mjskAssembly{
		hull:     &mjskSubmesh{},
		deck:     &mjskSubmesh{},
		accent:   &mjskSubmesh{},
		seat:     &mjskSubmesh{},
		trim:     &mjskSubmesh{},
		emissive: &mjskSubmesh{},
		glass:    &mjskSubmesh{},
	}
}

func (a *mjskAssembly) All() []*mjskSubmesh {
	return []*mjskSubmesh{a.hull, a.deck, a.accent, a.seat, a.trim, a.emissive, a.glass}
}

// BuildMeshJetski constructs a deterministic procedural personal watercraft GLB scene graph and report.
func BuildMeshJetski(opts MeshJetskiOptions) (*scenemodel.Built, MeshJetskiReport, error) {
	cfg, err := mjskNormalizeOptions(opts)
	if err != nil {
		return nil, MeshJetskiReport{}, err
	}

	asm := mjskNewAssembly()
	rng := mjskNewRNG(cfg.seed)

	switch cfg.preset {
	case "racing":
		mjskBuildRacing(cfg, rng, asm)
	case "standup":
		mjskBuildStandup(cfg, rng, asm)
	case "rescue":
		mjskBuildRescue(cfg, rng, asm)
	case "touring":
		mjskBuildTouring(cfg, rng, asm)
	case "hydrofoil":
		mjskBuildHydrofoil(cfg, rng, asm)
	}

	// Ground model so min Y sits cleanly at Y = 0 and center X at 0.
	bMin, bMax, hasVerts := mjskComputeBounds(asm.All())
	if !hasVerts {
		return nil, MeshJetskiReport{}, fmt.Errorf("gen mesh jetski: preset %q produced no geometry", cfg.preset)
	}

	shiftX := float32(-0.5 * (bMin[0] + bMax[0]))
	shiftY := float32(-bMin[1])
	for _, sm := range asm.All() {
		for i := range sm.positions {
			sm.positions[i].X += shiftX
			sm.positions[i].Y += shiftY
		}
	}

	type mjskSlot struct {
		name string
		mesh *mjskSubmesh
		mat  scenemodel.Material
	}

	slots := []mjskSlot{
		{
			name: "jetski_hull",
			mesh: asm.hull,
			mat: scenemodel.Material{
				Name: "jetski_hull",
				BaseColor: math3d.Vec4{
					X: float32(cfg.hullColor[0]),
					Y: float32(cfg.hullColor[1]),
					Z: float32(cfg.hullColor[2]),
					W: 1.0,
				},
				Roughness: cfg.spec.hullRoughness,
				Metallic:  cfg.spec.hullMetallic,
			},
		},
		{
			name: "jetski_deck",
			mesh: asm.deck,
			mat: scenemodel.Material{
				Name: "jetski_deck",
				BaseColor: math3d.Vec4{
					X: float32(cfg.deckColor[0]),
					Y: float32(cfg.deckColor[1]),
					Z: float32(cfg.deckColor[2]),
					W: 1.0,
				},
				Roughness: cfg.spec.deckRoughness,
				Metallic:  cfg.spec.deckMetallic,
			},
		},
		{
			name: "jetski_accent",
			mesh: asm.accent,
			mat: scenemodel.Material{
				Name: "jetski_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Roughness: cfg.spec.accentRough,
				Metallic:  cfg.spec.accentMetal,
			},
		},
		{
			name: "jetski_seat",
			mesh: asm.seat,
			mat: scenemodel.Material{
				Name: "jetski_seat",
				BaseColor: math3d.Vec4{
					X: float32(cfg.seatColor[0]),
					Y: float32(cfg.seatColor[1]),
					Z: float32(cfg.seatColor[2]),
					W: 1.0,
				},
				Roughness: 0.82,
				Metallic:  0.02,
			},
		},
		{
			name: "jetski_trim",
			mesh: asm.trim,
			mat: scenemodel.Material{
				Name: "jetski_trim",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Roughness: 0.28,
				Metallic:  0.86,
			},
		},
		{
			name: "jetski_emissive",
			mesh: asm.emissive,
			mat: scenemodel.Material{
				Name: "jetski_emissive",
				BaseColor: math3d.Vec4{
					X: float32(cfg.emissiveCol[0]),
					Y: float32(cfg.emissiveCol[1]),
					Z: float32(cfg.emissiveCol[2]),
					W: 1.0,
				},
				Roughness: 0.20,
				Metallic:  0.10,
				Emissive: math3d.Vec3{
					X: float32(cfg.emissiveCol[0]) * cfg.spec.emissiveGain,
					Y: float32(cfg.emissiveCol[1]) * cfg.spec.emissiveGain,
					Z: float32(cfg.emissiveCol[2]) * cfg.spec.emissiveGain,
				},
			},
		},
		{
			name: "jetski_glass",
			mesh: asm.glass,
			mat: scenemodel.Material{
				Name: "jetski_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: cfg.spec.glassAlpha,
				},
				Roughness: 0.10,
				Metallic:  0.10,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("jetski")
	if err := root.AddChild(node); err != nil {
		return nil, MeshJetskiReport{}, fmt.Errorf("gen mesh jetski: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"jetski": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "jetski",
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
	bMin, bMax, _ = mjskComputeBounds(asm.All())

	rep := MeshJetskiReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Width:      cfg.width,
		Height:     cfg.height,
		SteerAngle: cfg.steerDeg,
		Sponsons:   cfg.sponsons,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mjskCleanVec3(bMin),
		BoundsMax:  mjskCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshJetskiGLB generates a procedural personal watercraft and writes it atomically to outPath.
func WriteMeshJetskiGLB(outPath string, opts MeshJetskiOptions) (MeshJetskiReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshJetskiReport{}, errors.New("gen mesh jetski: output path is required")
	}

	built, rep, err := BuildMeshJetski(opts)
	if err != nil {
		return MeshJetskiReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshJetskiReport{}, fmt.Errorf("gen mesh jetski: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshJetskiReport{}, fmt.Errorf("gen mesh jetski: mkdir: %w", err)
	}
	if err := mjskWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshJetskiReport{}, fmt.Errorf("gen mesh jetski: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Geometry Primitives ---

type mjskVec3 struct {
	x, y, z float64
}

func mjskAdd(a, b mjskVec3) mjskVec3 { return mjskVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mjskSub(a, b mjskVec3) mjskVec3 { return mjskVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mjskScale(a mjskVec3, s float64) mjskVec3 { return mjskVec3{a.x * s, a.y * s, a.z * s} }

func mjskDot(a, b mjskVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mjskCross(a, b mjskVec3) mjskVec3 {
	return mjskVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mjskLen(a mjskVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mjskUnit(a mjskVec3) mjskVec3 {
	nx, ny, nz := mjskNormalize3(a.x, a.y, a.z)
	return mjskVec3{nx, ny, nz}
}

func mjskRotY(p, pivot mjskVec3, rad float64) mjskVec3 {
	if math.Abs(rad) < 1e-9 {
		return p
	}
	dx := p.x - pivot.x
	dz := p.z - pivot.z
	c, s := math.Cos(rad), math.Sin(rad)
	return mjskVec3{
		x: pivot.x + dx*c + dz*s,
		y: p.y,
		z: pivot.z - dx*s + dz*c,
	}
}

func mjskOrthoBasis(axis mjskVec3) (mjskVec3, mjskVec3, mjskVec3) {
	w := mjskUnit(axis)
	ref := mjskVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mjskVec3{1, 0, 0}
	}
	u := mjskUnit(mjskCross(ref, w))
	v := mjskUnit(mjskCross(w, u))
	return u, v, w
}

type mjskSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mjskSubmesh) AddVertex(p, n mjskVec3, u, v float64) uint32 {
	nx, ny, nz := mjskNormalize3(n.x, n.y, n.z)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mjskSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mjskSubmesh) AddFlatQuad(a, b, c, d mjskVec3, u0, v0, u1, v1 float64) {
	n := mjskTriNormal(a, b, c)
	ia := m.AddVertex(a, n, u0, v0)
	ib := m.AddVertex(b, n, u1, v0)
	ic := m.AddVertex(c, n, u1, v1)
	id := m.AddVertex(d, n, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mjskAddBox adds an axis-aligned box with outward normals and UVs.
func mjskAddBox(m *mjskSubmesh, minP, maxP mjskVec3) {
	x0, y0, z0 := minP.x, minP.y, minP.z
	x1, y1, z1 := maxP.x, maxP.y, maxP.z
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	// +Z front
	m.AddFlatQuad(mjskVec3{x0, y0, z1}, mjskVec3{x1, y0, z1}, mjskVec3{x1, y1, z1}, mjskVec3{x0, y1, z1}, 0, 0, 1, 1)
	// -Z back
	m.AddFlatQuad(mjskVec3{x1, y0, z0}, mjskVec3{x0, y0, z0}, mjskVec3{x0, y1, z0}, mjskVec3{x1, y1, z0}, 0, 0, 1, 1)
	// +X right
	m.AddFlatQuad(mjskVec3{x1, y0, z1}, mjskVec3{x1, y0, z0}, mjskVec3{x1, y1, z0}, mjskVec3{x1, y1, z1}, 0, 0, 1, 1)
	// -X left
	m.AddFlatQuad(mjskVec3{x0, y0, z0}, mjskVec3{x0, y0, z1}, mjskVec3{x0, y1, z1}, mjskVec3{x0, y1, z0}, 0, 0, 1, 1)
	// +Y top
	m.AddFlatQuad(mjskVec3{x0, y1, z1}, mjskVec3{x1, y1, z1}, mjskVec3{x1, y1, z0}, mjskVec3{x0, y1, z0}, 0, 0, 1, 1)
	// -Y bottom
	m.AddFlatQuad(mjskVec3{x0, y0, z0}, mjskVec3{x1, y0, z0}, mjskVec3{x1, y0, z1}, mjskVec3{x0, y0, z1}, 0, 0, 1, 1)
}

// mjskAddOrientedBox adds a box centered at center with orthogonal unit axes (ax, ay, az) and half-extents (hx, hy, hz).
func mjskAddOrientedBox(m *mjskSubmesh, center, ax, ay, az mjskVec3, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	u := mjskUnit(ax)
	v := mjskUnit(ay)
	w := mjskUnit(az)
	// Ensure right-handed basis so face winding is outward.
	if mjskDot(mjskCross(u, v), w) < 0 {
		w = mjskScale(w, -1)
	}
	pt := func(sx, sy, sz float64) mjskVec3 {
		return mjskAdd(center, mjskAdd(mjskAdd(mjskScale(u, sx*hx), mjskScale(v, sy*hy)), mjskScale(w, sz*hz)))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	m.AddFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +w
	m.AddFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -w
	m.AddFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +u
	m.AddFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -u
	m.AddFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +v
	m.AddFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -v
}

// mjskAddCylinderOriented builds a frustum or tube along p0 -> p1 with outward normals and UVs.
func mjskAddCylinderOriented(m *mjskSubmesh, p0, p1 mjskVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mjskSub(p1, p0)
	length := mjskLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mjskOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mjskVec3, rad, angle float64) mjskVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mjskAdd(base, mjskAdd(mjskScale(uAxis, rad*c), mjskScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mjskVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mjskAdd(mjskScale(uAxis, c), mjskScale(vAxis, s))
		return mjskUnit(mjskAdd(mjskScale(radDir, nr), mjskScale(wAxis, nw)))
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
		nStart := mjskScale(wAxis, -1)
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

// mjskAddTubePath sweeps a circular tube along a 3D polyline with optional radius tapering.
func mjskAddTubePath(m *mjskSubmesh, pts []mjskVec3, radii []float64, sides int, capStart, capEnd bool) {
	if len(pts) < 2 || sides < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		r0 := radii[0]
		r1 := radii[0]
		if i < len(radii) {
			r0 = radii[i]
		}
		if i+1 < len(radii) {
			r1 = radii[i+1]
		} else {
			r1 = r0
		}
		cs := capStart && i == 0
		ce := capEnd && i == len(pts)-2
		mjskAddCylinderOriented(m, pts[i], pts[i+1], r0, r1, sides, cs, ce)
	}
}

// mjskAddLoftClosed lofts a sequence of closed rings (each ring having the same point count N)
// from station 0 (stern/-Z) to station M-1 (bow/+Z), computing outward normals per quad.
// Rings must be ordered counter-clockwise when viewed from +Z looking toward -Z (right-hand rule:
// going from station i to i+1 along +Z, and j to j+1 around the perimeter yields outward normal).
func mjskAddLoftClosed(m *mjskSubmesh, rings [][]mjskVec3, capStart, capEnd bool) {
	if len(rings) < 2 || len(rings[0]) < 3 {
		return
	}
	nStations := len(rings)
	nRing := len(rings[0])

	// Check orientation using first non-degenerate station centroid so normals always point outward.
	flip := false
	{
		mid := rings[nStations/2]
		var c mjskVec3
		for _, p := range mid {
			c = mjskAdd(c, p)
		}
		c = mjskScale(c, 1.0/float64(nRing))
		p0 := rings[nStations/2][0]
		p1 := rings[nStations/2][1]
		p2 := rings[nStations/2+1][0]
		if nStations/2+1 >= nStations {
			p2 = rings[nStations/2][0]
			p0 = rings[nStations/2-1][0]
			p1 = rings[nStations/2-1][1]
		}
		triN := mjskTriNormal(p0, p1, p2)
		outDir := mjskSub(p0, c)
		if mjskDot(triN, outDir) < 0 {
			flip = true
		}
	}

	for i := 0; i < nStations-1; i++ {
		v0 := float64(i) / float64(nStations-1)
		v1 := float64(i+1) / float64(nStations-1)
		for j := 0; j < nRing; j++ {
			jn := (j + 1) % nRing
			u0 := float64(j) / float64(nRing)
			u1 := float64(j+1) / float64(nRing)

			a := rings[i][j]
			b := rings[i][jn]
			c := rings[i+1][jn]
			d := rings[i+1][j]

			if flip {
				m.AddFlatQuad(a, d, c, b, u0, v0, u1, v1)
			} else {
				m.AddFlatQuad(a, b, c, d, u0, v0, u1, v1)
			}
		}
	}

	capRing := func(ring []mjskVec3, reverse bool) {
		var center mjskVec3
		for _, p := range ring {
			center = mjskAdd(center, p)
		}
		center = mjskScale(center, 1.0/float64(nRing))
		// Compute average cap normal.
		var nSum mjskVec3
		for j := 0; j < nRing; j++ {
			jn := (j + 1) % nRing
			var n mjskVec3
			if reverse {
				n = mjskTriNormal(center, ring[jn], ring[j])
			} else {
				n = mjskTriNormal(center, ring[j], ring[jn])
			}
			nSum = mjskAdd(nSum, n)
		}
		nCap := mjskUnit(nSum)
		ic := m.AddVertex(center, nCap, 0.5, 0.5)
		verts := make([]uint32, nRing)
		for j := 0; j < nRing; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(nRing)
			verts[j] = m.AddVertex(ring[j], nCap, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for j := 0; j < nRing; j++ {
			jn := (j + 1) % nRing
			if reverse {
				m.AddTri(ic, verts[jn], verts[j])
			} else {
				m.AddTri(ic, verts[j], verts[jn])
			}
		}
	}

	if capStart {
		capRing(rings[0], !flip)
	}
	if capEnd {
		capRing(rings[nStations-1], flip)
	}
}

// mjskAddSponson adds a contoured hydrodynamic side sponson fin on port (-1) or starboard (+1).
func mjskAddSponson(accent, trim *mjskSubmesh, side float64, zStart, zEnd, baseX, yMid, thick, h float64) {
	stations := 6
	rings := make([][]mjskVec3, stations)
	for i := 0; i < stations; i++ {
		t := float64(i) / float64(stations-1)
		z := zStart + (zEnd-zStart)*t
		// Taper leading and trailing ends smoothly.
		profile := math.Sin(math.Pi * math.Pow(t, 0.72))
		w := thick * (0.28 + 0.72*profile)
		hh := h * (0.45 + 0.55*profile)
		xIn := side * baseX
		xOut := side * (baseX + w)
		// 6-point hydrodynamic blade section.
		ring := []mjskVec3{
			{xIn, yMid - hh*0.5, z},
			{xOut, yMid - hh*0.38, z},
			{xOut + side*w*0.18, yMid, z},
			{xOut, yMid + hh*0.35, z},
			{xIn, yMid + hh*0.5, z},
		}
		if side < 0 {
			// Reverse to keep consistent winding on port side.
			for l, r := 0, len(ring)-1; l < r; l, r = l+1, r-1 {
				ring[l], ring[r] = ring[r], ring[l]
			}
		}
		rings[i] = ring
	}
	mjskAddLoftClosed(accent, rings, true, true)

	// Mounting bolts along sponson flank.
	for _, f := range []float64{0.25, 0.55, 0.80} {
		zb := zStart + (zEnd-zStart)*f
		mjskAddCylinderOriented(trim,
			mjskVec3{side * (baseX + thick*0.5), yMid, zb},
			mjskVec3{side * (baseX + thick*1.06), yMid, zb},
			h*0.12, h*0.10, 6, false, true)
	}
}

// mjskAddJetPump adds the stern jet-pump housing, steerable venturi nozzle, and boarding step.
func mjskAddJetPump(trim, seat *mjskSubmesh, zStern, yKeel, halfW, scale, steerRad float64, segs int, addStep bool) {
	nozzleSegs := segs
	if nozzleSegs > 18 {
		nozzleSegs = 18
	}
	if nozzleSegs < 8 {
		nozzleSegs = 8
	}
	yNozzle := yKeel + 0.14*scale
	// Recessed transom pump plate & intake stator ring.
	mjskAddCylinderOriented(trim,
		mjskVec3{0, yNozzle, zStern + 0.06*scale},
		mjskVec3{0, yNozzle, zStern - 0.05*scale},
		0.092*scale, 0.078*scale, nozzleSegs, true, true)

	// Steerable jet nozzle cone pivoting around transom exit.
	pivot := mjskVec3{0, yNozzle, zStern - 0.04*scale}
	tip := mjskRotY(mjskVec3{0, yNozzle, zStern - 0.21*scale}, pivot, -steerRad*0.75)
	mjskAddCylinderOriented(trim, pivot, tip, 0.074*scale, 0.054*scale, nozzleSegs, true, true)

	// Reverse-thrust bucket cowl above nozzle.
	bucketMid := mjskRotY(mjskVec3{0, yNozzle + 0.068*scale, zStern - 0.13*scale}, pivot, -steerRad*0.75)
	mjskAddOrientedBox(trim, bucketMid,
		mjskRotY(mjskVec3{1, 0, 0}, mjskVec3{}, -steerRad*0.75),
		mjskVec3{0, 1, 0},
		mjskRotY(mjskVec3{0, 0, 1}, mjskVec3{}, -steerRad*0.75),
		0.078*scale, 0.022*scale, 0.065*scale)

	// Twin trim tabs flanking the jet pump.
	for _, side := range []float64{-1, 1} {
		tx := side * halfW * 0.44
		mjskAddBox(trim,
			mjskVec3{tx - 0.055*scale, yKeel + 0.03*scale, zStern - 0.09*scale},
			mjskVec3{tx + 0.055*scale, yKeel + 0.055*scale, zStern + 0.04*scale})
	}

	// Fold-down rear boarding step bar.
	if addStep {
		stepW := halfW * 0.46
		stepY := yKeel + 0.24*scale
		stepZ := zStern - 0.12*scale
		pts := []mjskVec3{
			{-stepW, stepY + 0.06*scale, zStern + 0.01*scale},
			{-stepW, stepY, stepZ},
			{stepW, stepY, stepZ},
			{stepW, stepY + 0.06*scale, zStern + 0.01*scale},
		}
		mjskAddTubePath(trim, pts, []float64{0.014 * scale}, 8, true, true)
		// Non-slip rubber sleeve on boarding step.
		mjskAddCylinderOriented(seat,
			mjskVec3{-stepW * 0.72, stepY, stepZ},
			mjskVec3{stepW * 0.72, stepY, stepZ},
			0.020*scale, 0.020*scale, 8, true, true)
	}
}

// mjskAddHandlebars builds swept PWC handlebars, rubber grips, levers, and stem rotated by steerRad.
func mjskAddHandlebars(trim, seat, accent *mjskSubmesh, pivot mjskVec3, barSpan, scale, steerRad float64, segs int) {
	tubeSegs := segs / 2
	if tubeSegs < 6 {
		tubeSegs = 6
	}
	if tubeSegs > 14 {
		tubeSegs = 14
	}
	rot := func(p mjskVec3) mjskVec3 {
		return mjskRotY(p, pivot, steerRad)
	}

	// Steering stem neck + clamp block.
	mjskAddCylinderOriented(trim,
		mjskVec3{pivot.x, pivot.y - 0.10*scale, pivot.z},
		mjskVec3{pivot.x, pivot.y + 0.03*scale, pivot.z},
		0.032*scale, 0.028*scale, tubeSegs, true, true)
	mjskAddOrientedBox(accent,
		mjskVec3{pivot.x, pivot.y + 0.035*scale, pivot.z},
		mjskRotY(mjskVec3{1, 0, 0}, mjskVec3{}, steerRad),
		mjskVec3{0, 1, 0},
		mjskRotY(mjskVec3{0, 0, 1}, mjskVec3{}, steerRad),
		0.065*scale, 0.028*scale, 0.038*scale)

	// Left and right swept handlebar arms + rubber grips + throttle/brake levers.
	halfSpan := barSpan * 0.5
	for _, side := range []float64{-1, 1} {
		p0 := rot(mjskVec3{pivot.x + side*0.04*scale, pivot.y + 0.035*scale, pivot.z})
		p1 := rot(mjskVec3{pivot.x + side*halfSpan*0.52, pivot.y + 0.055*scale, pivot.z - 0.035*scale})
		p2 := rot(mjskVec3{pivot.x + side*halfSpan*0.72, pivot.y + 0.048*scale, pivot.z - 0.070*scale})
		p3 := rot(mjskVec3{pivot.x + side*halfSpan, pivot.y + 0.036*scale, pivot.z - 0.115*scale})

		mjskAddTubePath(trim, []mjskVec3{p0, p1, p2}, []float64{0.016 * scale, 0.015 * scale, 0.015 * scale}, tubeSegs, true, true)
		// Textured rubber grip sleeve.
		mjskAddCylinderOriented(seat, p2, p3, 0.021*scale, 0.020*scale, tubeSegs, true, true)
		// Bar end cap.
		pEnd := rot(mjskVec3{pivot.x + side*(halfSpan+0.018*scale), pivot.y + 0.034*scale, pivot.z - 0.122*scale})
		mjskAddCylinderOriented(accent, p3, pEnd, 0.021*scale, 0.016*scale, tubeSegs, false, true)
		// Throttle/brake finger lever forward of grip.
		lev0 := rot(mjskVec3{pivot.x + side*halfSpan*0.74, pivot.y + 0.030*scale, pivot.z - 0.045*scale})
		lev1 := rot(mjskVec3{pivot.x + side*halfSpan*0.95, pivot.y + 0.022*scale, pivot.z - 0.072*scale})
		mjskAddCylinderOriented(trim, lev0, lev1, 0.008*scale, 0.006*scale, 6, true, true)
	}
}

// --- Hull Profile Helper ---

type mjskHullParams struct {
	length       float64
	width        float64
	hullDepth    float64
	deckHeight   float64
	cowlPeak     float64
	bowRocker    float64
	deadrise     float64
	recessDepth  float64
	openTray     bool
	stations     int
	bowSharpness float64
}

// mjskBuildSculptedHull lofts the lower deep-V fiberglass hull, upper sculpted deck/cowl,
// perimeter rub-rail bumper, footwell traction mats, and racing stripe accents.
func mjskBuildSculptedHull(asm *mjskAssembly, hp mjskHullParams, seedJitter float64) {
	L := hp.length
	halfW := hp.width * 0.5
	zStart := -L * 0.5
	n := hp.stations
	if n < 10 {
		n = 10
	}

	hullRings := make([][]mjskVec3, n)
	deckRings := make([][]mjskVec3, n)

	// Helper width envelope along normalized t in [0=stern, 1=bow].
	beamAt := func(t float64) float64 {
		if t <= 0.05 {
			return halfW * (0.86 + 0.08*(t/0.05))
		}
		if t <= 0.55 {
			u := (t - 0.05) / 0.50
			return halfW * (0.94 + 0.06*math.Sin(u*math.Pi))
		}
		u := (t - 0.55) / 0.45
		// Smooth aerodynamic taper to sharp bow.
		w := halfW * 0.94 * math.Pow(1.0-u, hp.bowSharpness)
		if w < 0.018 {
			w = 0.018
		}
		return w
	}

	keelYAt := func(t float64) float64 {
		if t < 0.62 {
			return 0.0
		}
		u := (t - 0.62) / 0.38
		return hp.bowRocker * math.Pow(u, 2.2)
	}

	cowlRiseAt := func(t float64) float64 {
		if hp.openTray {
			// Stand-up: low rear tray, rises smoothly into forward engine hood.
			if t < 0.45 {
				return 0.0
			}
			u := (t - 0.45) / 0.55
			return hp.cowlPeak * math.Sin(math.Pi*math.Pow(u, 0.82))
		}
		// Sit-down PWC: sculpted forward nose cowl peaking around t = 0.68.
		if t < 0.50 {
			return 0.02 * hp.cowlPeak * (t / 0.50)
		}
		u := (t - 0.50) / 0.50
		return hp.cowlPeak * math.Sin(math.Pi*math.Pow(u, 0.70))
	}

	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		z := zStart + L*t
		w := beamAt(t)
		ky := keelYAt(t)
		chineY := ky + hp.deadrise*(1.0-0.35*t)
		gunwaleY := ky + hp.hullDepth*(0.92+0.14*math.Pow(t, 1.4))
		if gunwaleY < chineY+0.05 {
			gunwaleY = chineY + 0.05
		}

		// Lower deep-V hull ring (8 points, counter-clockwise from keel).
		wChine := w * 0.88
		wMid := w * 0.52
		yMid := ky + (chineY-ky)*0.48
		hullRings[i] = []mjskVec3{
			{0, ky, z},
			{wMid, yMid, z},
			{wChine, chineY, z},
			{w, gunwaleY, z},
			{w * 0.72, gunwaleY + 0.02, z},
			{-w * 0.72, gunwaleY + 0.02, z},
			{-w, gunwaleY, z},
			{-wChine, chineY, z},
			{-wMid, yMid, z},
		}

		// Upper deck & nose cowl ring sitting cleanly on top of the gunwale.
		cowl := cowlRiseAt(t)
		deckSideY := gunwaleY + hp.deckHeight*(0.35+0.25*math.Sin(t*math.Pi))
		deckCrownY := gunwaleY + hp.deckHeight + cowl
		footY := gunwaleY + 0.03
		if !hp.openTray && t >= 0.08 && t <= 0.56 {
			// Recessed footwell channel between central engine tunnel and outer gunwale.
			footY = gunwaleY - hp.recessDepth
			if footY < chineY+0.04 {
				footY = chineY + 0.04
			}
			deckCrownY = gunwaleY + hp.deckHeight*0.82
		} else if hp.openTray && t <= 0.48 {
			// Stand-up open standing tray.
			footY = gunwaleY - hp.recessDepth
			if footY < chineY+0.03 {
				footY = chineY + 0.03
			}
			deckCrownY = footY + 0.015
		}

		tunnelW := w * 0.34
		if hp.openTray && t <= 0.48 {
			tunnelW = w * 0.55
		}
		outerDeckW := w * 0.96
		innerCoamingW := w * 0.76
		deckRings[i] = []mjskVec3{
			{-outerDeckW, gunwaleY, z},
			{outerDeckW, gunwaleY, z},
			{outerDeckW * 0.94, deckSideY, z},
			{innerCoamingW, deckSideY + 0.02, z},
			{innerCoamingW * 0.88, footY, z},
			{tunnelW, deckCrownY, z},
			{0, deckCrownY + 0.025 + seedJitter*0.005, z},
			{-tunnelW, deckCrownY, z},
			{-innerCoamingW * 0.88, footY, z},
			{-innerCoamingW, deckSideY + 0.02, z},
			{-outerDeckW * 0.94, deckSideY, z},
		}
	}

	mjskAddLoftClosed(asm.hull, hullRings, true, true)
	mjskAddLoftClosed(asm.deck, deckRings, true, true)

	// Perimeter rub-rail bumper strip (matte rubber in seat submesh).
	for _, side := range []float64{-1, 1} {
		railPts := make([]mjskVec3, n)
		for i := 0; i < n; i++ {
			t := float64(i) / float64(n-1)
			z := zStart + L*t
			w := beamAt(t)
			ky := keelYAt(t)
			gunwaleY := ky + hp.hullDepth*(0.92+0.14*math.Pow(t, 1.4))
			railPts[i] = mjskVec3{side * (w + 0.014), gunwaleY + 0.005, z}
		}
		mjskAddTubePath(asm.seat, railPts, []float64{0.022 * (hp.width / 1.15)}, 6, true, true)
	}

	// Recessed footwell matte traction pads.
	if hp.openTray {
		// Stand-up wide rear standing mat.
		padZ0 := zStart + L*0.04
		padZ1 := zStart + L*0.46
		padY := hp.hullDepth*0.92 - hp.recessDepth + 0.02
		mjskAddBox(asm.seat,
			mjskVec3{-halfW * 0.62, padY, padZ0},
			mjskVec3{halfW * 0.62, padY + 0.022, padZ1})
	} else {
		// Dual port & starboard footwell traction pads + stern swim deck mat.
		padZ0 := zStart + L*0.10
		padZ1 := zStart + L*0.54
		padY := hp.hullDepth*0.93 - hp.recessDepth + 0.015
		for _, side := range []float64{-1, 1} {
			xIn := side * halfW * 0.36
			xOut := side * halfW * 0.70
			if xIn > xOut {
				xIn, xOut = xOut, xIn
			}
			mjskAddBox(asm.seat,
				mjskVec3{xIn, padY, padZ0},
				mjskVec3{xOut, padY + 0.020, padZ1})
		}
		// Rear swim platform deck pad.
		mjskAddBox(asm.seat,
			mjskVec3{-halfW * 0.66, hp.hullDepth*0.93 + hp.deckHeight*0.52, zStart + 0.04},
			mjskVec3{halfW * 0.66, hp.hullDepth*0.93 + hp.deckHeight*0.52 + 0.018, zStart + L*0.12})
	}

	// Sculpted racing accent stripes along both forward flanks and nose spine.
	for _, side := range []float64{-1, 1} {
		stripePts := make([]mjskVec3, 7)
		for i := 0; i < 7; i++ {
			t := 0.22 + 0.68*float64(i)/6.0
			z := zStart + L*t
			w := beamAt(t)
			ky := keelYAt(t)
			gunwaleY := ky + hp.hullDepth*(0.92+0.14*math.Pow(t, 1.4))
			stripePts[i] = mjskVec3{side * (w * 0.94), gunwaleY + hp.deckHeight*0.36, z}
		}
		mjskAddTubePath(asm.accent, stripePts, []float64{0.024 * (hp.width / 1.15)}, 6, true, true)
	}
	// Center hood accent crease.
	hoodPts := make([]mjskVec3, 6)
	for i := 0; i < 6; i++ {
		t := 0.58 + 0.38*float64(i)/5.0
		z := zStart + L*t
		ky := keelYAt(t)
		gunwaleY := ky + hp.hullDepth*(0.92+0.14*math.Pow(t, 1.4))
		cowl := cowlRiseAt(t)
		hoodPts[i] = mjskVec3{0, gunwaleY + hp.deckHeight + cowl + 0.026, z}
	}
	mjskAddTubePath(asm.accent, hoodPts, []float64{0.032, 0.036, 0.034, 0.026, 0.018, 0.012}, 6, true, true)
}

// mjskAddSaddleSeat builds a stepped two-tone ergonomic saddle seat on the central tunnel.
func mjskAddSaddleSeat(seat, accent, trim *mjskSubmesh, zRear, zFront, yBase, seatW, seatH float64, tiers int) {
	stations := 8
	if tiers >= 3 {
		stations = 10
	}
	rings := make([][]mjskVec3, stations)
	for i := 0; i < stations; i++ {
		t := float64(i) / float64(stations-1)
		z := zRear + (zFront-zRear)*t
		// Taper narrower toward front rider knees, wider at rear passenger cushion.
		wFactor := 0.95 - 0.34*math.Pow(t, 1.3)
		if t < 0.08 {
			wFactor *= 0.85
		}
		hw := seatW * 0.5 * wFactor
		// Ergonomic stepped profile (higher rear passenger tier, sculpted rider scoop).
		stepBoost := 0.0
		if tiers >= 2 && t < 0.42 {
			stepBoost = seatH * 0.26 * math.Sin(math.Pi*(t/0.42))
		}
		if tiers >= 3 && t < 0.65 {
			stepBoost = seatH * 0.22 * (1.0 - t/0.65)
		}
		h := seatH*(0.72+0.28*math.Sin(t*math.Pi)) + stepBoost

		rings[i] = []mjskVec3{
			{-hw * 0.95, yBase, z},
			{hw * 0.95, yBase, z},
			{hw, yBase + h*0.58, z},
			{hw * 0.72, yBase + h, z},
			{0, yBase + h*1.06, z},
			{-hw * 0.72, yBase + h, z},
			{-hw, yBase + h*0.58, z},
		}
	}
	mjskAddLoftClosed(seat, rings, true, true)

	// Two-tone side bolster strips along the saddle flanks.
	for _, side := range []float64{-1, 1} {
		pts := []mjskVec3{
			{side * seatW * 0.46, yBase + seatH*0.42, zRear + (zFront-zRear)*0.12},
			{side * seatW * 0.44, yBase + seatH*0.52, zRear + (zFront-zRear)*0.48},
			{side * seatW * 0.36, yBase + seatH*0.46, zRear + (zFront-zRear)*0.84},
		}
		mjskAddTubePath(accent, pts, []float64{0.022, 0.024, 0.018}, 6, true, true)
	}

	// Rear passenger grab handle bar behind the seat.
	grabZ := zRear - 0.05
	grabY := yBase + seatH*0.45
	mjskAddTubePath(trim, []mjskVec3{
		{-seatW * 0.36, yBase + 0.02, zRear + 0.02},
		{-seatW * 0.32, grabY, grabZ},
		{seatW * 0.32, grabY, grabZ},
		{seatW * 0.36, yBase + 0.02, zRear + 0.02},
	}, []float64{0.014}, 8, true, true)
}

// --- Preset Builders ---

func mjskBuildRacing(cfg mjskNormalizedOpts, rng *mjskRNG, asm *mjskAssembly) {
	L, W, H := cfg.length, cfg.width, cfg.height
	scale := L / 3.15
	jitter := (rng.Float64() - 0.5) * 0.04

	hullDepth := H * 0.36
	deckHeight := H * 0.16
	cowlPeak := H * 0.28

	mjskBuildSculptedHull(asm, mjskHullParams{
		length:       L,
		width:        W,
		hullDepth:    hullDepth,
		deckHeight:   deckHeight,
		cowlPeak:     cowlPeak,
		bowRocker:    H * 0.18,
		deadrise:     H * 0.19,
		recessDepth:  H * 0.10,
		openTray:     false,
		stations:     cfg.segments,
		bowSharpness: 0.72,
	}, jitter)

	// Stepped ergonomic two-tone racing saddle seat.
	seatYBase := hullDepth*0.95 + deckHeight*0.72
	mjskAddSaddleSeat(asm.seat, asm.accent, asm.trim, -L*0.35, L*0.09, seatYBase, W*0.33, H*0.20, 2)

	// Steering column, swept handlebars, and angled digital LCD dash.
	barPivot := mjskVec3{0, H * 0.87, L * 0.15}
	mjskAddHandlebars(asm.trim, asm.seat, asm.accent, barPivot, W*0.64, scale, cfg.steerRad, cfg.segments)

	// Digital dash bezel & glowing screen.
	dashCenter := mjskVec3{0, H * 0.80, L * 0.24}
	mjskAddOrientedBox(asm.seat, dashCenter, mjskVec3{1, 0, 0}, mjskVec3{0, 0.76, 0.65}, mjskVec3{0, -0.65, 0.76}, 0.12*scale, 0.065*scale, 0.025*scale)
	mjskAddOrientedBox(asm.emissive, mjskAdd(dashCenter, mjskVec3{0, 0.006 * scale, -0.020 * scale}),
		mjskVec3{1, 0, 0}, mjskVec3{0, 0.76, 0.65}, mjskVec3{0, -0.65, 0.76}, 0.095*scale, 0.046*scale, 0.008*scale)

	// Low sport windscreen visor.
	visorCenter := mjskVec3{0, H * 0.89, L * 0.29}
	mjskAddOrientedBox(asm.glass, visorCenter, mjskVec3{1, 0, 0}, mjskVec3{0, 0.62, 0.78}, mjskVec3{0, -0.78, 0.62}, 0.17*scale, 0.095*scale, 0.012*scale)

	// Aerodynamic side mirror pods on nose cowl.
	for _, side := range []float64{-1, 1} {
		podPos := mjskVec3{side * W * 0.33, H * 0.76, L * 0.26}
		mjskAddOrientedBox(asm.accent, podPos, mjskVec3{1, 0, 0}, mjskVec3{0, 1, 0}, mjskVec3{0, 0, 1}, 0.065*scale, 0.042*scale, 0.085*scale)
		// Reflective mirror face.
		mjskAddOrientedBox(asm.trim, mjskAdd(podPos, mjskVec3{0, 0, -0.082 * scale}),
			mjskVec3{1, 0, 0}, mjskVec3{0, 1, 0}, mjskVec3{0, 0, 1}, 0.052*scale, 0.032*scale, 0.006*scale)
	}

	// Bow & stern navigation lights.
	mjskAddBox(asm.emissive,
		mjskVec3{-0.045 * scale, H * 0.64, L * 0.45},
		mjskVec3{0.045 * scale, H * 0.67, L * 0.485})
	for _, side := range []float64{-1, 1} {
		mjskAddBox(asm.emissive,
			mjskVec3{side*W*0.36 - 0.02*scale, hullDepth * 1.04, -L * 0.495},
			mjskVec3{side*W*0.36 + 0.02*scale, hullDepth*1.04 + 0.035*scale, -L * 0.47})
	}

	// Side sponsons.
	if cfg.sponsons {
		for _, side := range []float64{-1, 1} {
			mjskAddSponson(asm.accent, asm.trim, side, -L*0.44, -L*0.14, W*0.47, hullDepth*0.62, 0.055*scale, 0.12*scale)
		}
	}

	// Stern jet pump nozzle + rear boarding step.
	mjskAddJetPump(asm.trim, asm.seat, -L*0.5, 0, W*0.5, scale, cfg.steerRad, cfg.segments, true)
}

func mjskBuildStandup(cfg mjskNormalizedOpts, rng *mjskRNG, asm *mjskAssembly) {
	L, W, H := cfg.length, cfg.width, cfg.height
	scale := L / 2.25
	jitter := (rng.Float64() - 0.5) * 0.03

	hullDepth := H * 0.34
	deckHeight := H * 0.14
	cowlPeak := H * 0.18

	mjskBuildSculptedHull(asm, mjskHullParams{
		length:       L,
		width:        W,
		hullDepth:    hullDepth,
		deckHeight:   deckHeight,
		cowlPeak:     cowlPeak,
		bowRocker:    H * 0.16,
		deadrise:     H * 0.18,
		recessDepth:  H * 0.11,
		openTray:     true,
		stations:     cfg.segments,
		bowSharpness: 0.66,
	}, jitter)

	// Side tray padded bolsters for rider knees/ankles.
	trayY := hullDepth*0.92 + 0.04*scale
	for _, side := range []float64{-1, 1} {
		mjskAddBox(asm.seat,
			mjskVec3{side*W*0.34 - 0.035*scale, trayY, -L * 0.44},
			mjskVec3{side*W*0.34 + 0.035*scale, trayY + 0.065*scale, -L * 0.02})
	}

	// Hinged front handlebar pole extending from bow hood pivot back to rider.
	hingePos := mjskVec3{0, hullDepth + deckHeight + cowlPeak*0.85, L * 0.34}
	// Heavy-duty bow hinge bracket.
	mjskAddBox(asm.trim,
		mjskVec3{-0.065 * scale, hingePos.y - 0.03*scale, hingePos.z - 0.05*scale},
		mjskVec3{0.065 * scale, hingePos.y + 0.04*scale, hingePos.z + 0.05*scale})

	poleMid := mjskVec3{0, H * 0.80, L * 0.06}
	poleTop := mjskVec3{0, H * 0.92, -L * 0.14}
	mjskAddTubePath(asm.deck, []mjskVec3{hingePos, poleMid, poleTop},
		[]float64{0.056 * scale, 0.050 * scale, 0.044 * scale}, 10, true, true)

	// Padded chin pad on pole top.
	mjskAddOrientedBox(asm.accent,
		mjskVec3{0, H * 0.93, -L * 0.11},
		mjskVec3{1, 0, 0}, mjskVec3{0, 0.94, 0.34}, mjskVec3{0, -0.34, 0.94},
		0.075*scale, 0.042*scale, 0.095*scale)

	// Narrow freestyle handlebars at top of hinged pole.
	mjskAddHandlebars(asm.trim, asm.seat, asm.accent, poleTop, W*0.84, scale*0.88, cfg.steerRad, cfg.segments)

	// Compact telemetry indicator LED strip on hood.
	mjskAddBox(asm.emissive,
		mjskVec3{-0.04 * scale, hingePos.y + 0.042*scale, hingePos.z - 0.04*scale},
		mjskVec3{0.04 * scale, hingePos.y + 0.056*scale, hingePos.z + 0.01*scale})

	// Compact side sponsons / freestyle chines.
	if cfg.sponsons {
		for _, side := range []float64{-1, 1} {
			mjskAddSponson(asm.accent, asm.trim, side, -L*0.44, -L*0.18, W*0.47, hullDepth*0.58, 0.040*scale, 0.085*scale)
		}
	}

	// Stern jet pump (no sit-down boarding step).
	mjskAddJetPump(asm.trim, asm.seat, -L*0.5, 0, W*0.5, scale*0.88, cfg.steerRad, cfg.segments, false)
}

func mjskBuildRescue(cfg mjskNormalizedOpts, rng *mjskRNG, asm *mjskAssembly) {
	L, W, H := cfg.length, cfg.width, cfg.height
	scale := L / 3.30
	jitter := (rng.Float64() - 0.5) * 0.03

	hullDepth := H * 0.37
	deckHeight := H * 0.16
	cowlPeak := H * 0.27

	mjskBuildSculptedHull(asm, mjskHullParams{
		length:       L,
		width:        W,
		hullDepth:    hullDepth,
		deckHeight:   deckHeight,
		cowlPeak:     cowlPeak,
		bowRocker:    H * 0.17,
		deadrise:     H * 0.18,
		recessDepth:  H * 0.10,
		openTray:     false,
		stations:     cfg.segments,
		bowSharpness: 0.70,
	}, jitter)

	// Rescue saddle seat.
	seatYBase := hullDepth*0.95 + deckHeight*0.72
	mjskAddSaddleSeat(asm.seat, asm.accent, asm.trim, -L*0.35, L*0.09, seatYBase, W*0.34, H*0.19, 2)

	// Steering & dash.
	barPivot := mjskVec3{0, H * 0.87, L * 0.15}
	mjskAddHandlebars(asm.trim, asm.seat, asm.accent, barPivot, W*0.64, scale, cfg.steerRad, cfg.segments)

	// Rescue strobe light bar / beacon mounted on forward cowl.
	beaconY := H * 0.88
	beaconZ := L * 0.27
	mjskAddCylinderOriented(asm.trim,
		mjskVec3{0, beaconY - 0.10*scale, beaconZ},
		mjskVec3{0, beaconY + 0.04*scale, beaconZ},
		0.022*scale, 0.022*scale, 10, true, true)
	mjskAddBox(asm.trim,
		mjskVec3{-0.16 * scale, beaconY + 0.03*scale, beaconZ - 0.035*scale},
		mjskVec3{0.16 * scale, beaconY + 0.06*scale, beaconZ + 0.035*scale})
	// Glowing amber/orange strobe lenses.
	mjskAddBox(asm.emissive,
		mjskVec3{-0.145 * scale, beaconY + 0.06*scale, beaconZ - 0.028*scale},
		mjskVec3{0.145 * scale, beaconY + 0.105*scale, beaconZ + 0.028*scale})

	// Bow stainless rescue tow eye.
	mjskAddCylinderOriented(asm.trim,
		mjskVec3{0, hullDepth * 1.15, L * 0.48},
		mjskVec3{0, hullDepth * 1.15, L * 0.53},
		0.024*scale, 0.024*scale, 8, true, true)

	// Side sponsons.
	if cfg.sponsons {
		for _, side := range []float64{-1, 1} {
			mjskAddSponson(asm.accent, asm.trim, side, -L*0.44, -L*0.14, W*0.47, hullDepth*0.60, 0.055*scale, 0.11*scale)
		}
	}

	// Stern jet pump.
	mjskAddJetPump(asm.trim, asm.seat, -L*0.5, 0, W*0.5, scale, cfg.steerRad, cfg.segments, false)

	// --- Attached Flat Yellow Rescue Sled Board behind stern ---
	sledLen := L * 0.46
	sledW := W * 0.78
	sledThick := 0.095 * scale
	sledZFront := -L*0.5 - 0.14*scale
	sledZRear := sledZFront - sledLen
	sledY := hullDepth * 0.28

	// Twin hinged tow-hitch coupler arms connecting stern transom to sled nose.
	for _, side := range []float64{-1, 1} {
		hx := side * sledW * 0.30
		mjskAddCylinderOriented(asm.trim,
			mjskVec3{hx, sledY + sledThick*0.65, -L*0.5 + 0.02*scale},
			mjskVec3{hx, sledY + sledThick*0.55, sledZFront + 0.03*scale},
			0.022*scale, 0.022*scale, 8, true, true)
	}

	// Sculpted surfboard-style flat buoyant sled lofted in deck color (rescue yellow).
	sledStations := 8
	sledRings := make([][]mjskVec3, sledStations)
	for i := 0; i < sledStations; i++ {
		t := float64(i) / float64(sledStations-1) // 0=rear tail, 1=front nose near transom
		z := sledZRear + sledLen*t
		wFactor := 1.0
		if t < 0.18 {
			wFactor = 0.72 + 0.28*(t/0.18)
		} else if t > 0.80 {
			wFactor = 1.0 - 0.18*((t-0.80)/0.20)
		}
		hw := sledW * 0.5 * wFactor
		rocker := 0.0
		if t > 0.75 {
			rocker = 0.045 * scale * ((t - 0.75) / 0.25)
		}
		yBot := sledY + rocker
		yTop := yBot + sledThick
		sledRings[i] = []mjskVec3{
			{-hw * 0.88, yBot, z},
			{hw * 0.88, yBot, z},
			{hw, yBot + sledThick*0.45, z},
			{hw * 0.90, yTop, z},
			{-hw * 0.90, yTop, z},
			{-hw, yBot + sledThick*0.45, z},
		}
	}
	mjskAddLoftClosed(asm.deck, sledRings, true, true)

	// Non-slip dark traction pad covering the sled deck.
	mjskAddBox(asm.seat,
		mjskVec3{-sledW * 0.38, sledY + sledThick, sledZRear + sledLen*0.08},
		mjskVec3{sledW * 0.38, sledY + sledThick + 0.016*scale, sledZFront - sledLen*0.10})

	// High-visibility perimeter grab handles along port, starboard, and tail edges of the rescue sled.
	for _, side := range []float64{-1, 1} {
		for _, f := range []float64{0.20, 0.45, 0.70} {
			zh := sledZRear + sledLen*f
			xh := side * sledW * 0.45
			yTop := sledY + sledThick + 0.01*scale
			mjskAddTubePath(asm.accent, []mjskVec3{
				{xh, yTop, zh - 0.085*scale},
				{xh + side*0.03*scale, yTop + 0.055*scale, zh - 0.055*scale},
				{xh + side*0.03*scale, yTop + 0.055*scale, zh + 0.055*scale},
				{xh, yTop, zh + 0.085*scale},
			}, []float64{0.014 * scale}, 6, true, true)
		}
	}
	// Rear tail swimmer grab handles.
	for _, side := range []float64{-1, 1} {
		xh := side * sledW * 0.20
		yTop := sledY + sledThick + 0.01*scale
		mjskAddTubePath(asm.accent, []mjskVec3{
			{xh - 0.07*scale, yTop, sledZRear + 0.04*scale},
			{xh - 0.05*scale, yTop + 0.05*scale, sledZRear - 0.02*scale},
			{xh + 0.05*scale, yTop + 0.05*scale, sledZRear - 0.02*scale},
			{xh + 0.07*scale, yTop, sledZRear + 0.04*scale},
		}, []float64{0.014 * scale}, 6, true, true)
	}
}

func mjskBuildTouring(cfg mjskNormalizedOpts, rng *mjskRNG, asm *mjskAssembly) {
	L, W, H := cfg.length, cfg.width, cfg.height
	scale := L / 3.55
	jitter := (rng.Float64() - 0.5) * 0.03

	hullDepth := H * 0.34
	deckHeight := H * 0.16
	cowlPeak := H * 0.25

	mjskBuildSculptedHull(asm, mjskHullParams{
		length:       L,
		width:        W,
		hullDepth:    hullDepth,
		deckHeight:   deckHeight,
		cowlPeak:     cowlPeak,
		bowRocker:    H * 0.16,
		deadrise:     H * 0.17,
		recessDepth:  H * 0.09,
		openTray:     false,
		stations:     cfg.segments,
		bowSharpness: 0.76,
	}, jitter)

	// Plush 3-seater luxury tiered touring saddle seat.
	seatYBase := hullDepth*0.95 + deckHeight*0.72
	mjskAddSaddleSeat(asm.seat, asm.accent, asm.trim, -L*0.32, L*0.14, seatYBase, W*0.36, H*0.20, 3)

	// Steering column, wide touring handlebars, and luxury infotainment dash.
	barPivot := mjskVec3{0, H * 0.80, L * 0.20}
	mjskAddHandlebars(asm.trim, asm.seat, asm.accent, barPivot, W*0.62, scale, cfg.steerRad, cfg.segments)

	// Wide digital touring navigation dash screen.
	dashCenter := mjskVec3{0, H * 0.75, L * 0.28}
	mjskAddOrientedBox(asm.seat, dashCenter, mjskVec3{1, 0, 0}, mjskVec3{0, 0.74, 0.67}, mjskVec3{0, -0.67, 0.74}, 0.15*scale, 0.075*scale, 0.028*scale)
	mjskAddOrientedBox(asm.emissive, mjskAdd(dashCenter, mjskVec3{0, 0.008 * scale, -0.024 * scale}),
		mjskVec3{1, 0, 0}, mjskVec3{0, 0.74, 0.67}, mjskVec3{0, -0.67, 0.74}, 0.125*scale, 0.055*scale, 0.008*scale)

	// Tall curved tinted touring windscreen with metallic perimeter frame.
	wsBaseY := H * 0.74
	wsTopY := H * 0.99
	wsZBase := L * 0.34
	wsZTop := L * 0.24
	wsHalfW := W * 0.28
	wsSegs := 8
	for i := 0; i < wsSegs; i++ {
		u0 := -1.0 + 2.0*float64(i)/float64(wsSegs)
		u1 := -1.0 + 2.0*float64(i+1)/float64(wsSegs)
		// Parabolic wrap-around curve.
		curveZ := func(u float64) float64 { return -0.08 * scale * u * u }
		b0 := mjskVec3{u0 * wsHalfW, wsBaseY, wsZBase + curveZ(u0)}
		b1 := mjskVec3{u1 * wsHalfW, wsBaseY, wsZBase + curveZ(u1)}
		t1 := mjskVec3{u1 * wsHalfW * 0.86, wsTopY, wsZTop + curveZ(u1)*0.85}
		t0 := mjskVec3{u0 * wsHalfW * 0.86, wsTopY, wsZTop + curveZ(u0)*0.85}
		thick := mjskVec3{0, 0, -0.012 * scale}
		// Outer & inner glass faces.
		asm.glass.AddFlatQuad(b0, b1, t1, t0, float64(i)/float64(wsSegs), 0, float64(i+1)/float64(wsSegs), 1)
		asm.glass.AddFlatQuad(mjskAdd(b1, thick), mjskAdd(b0, thick), mjskAdd(t0, thick), mjskAdd(t1, thick), float64(i)/float64(wsSegs), 0, float64(i+1)/float64(wsSegs), 1)
	}
	// Windscreen side frame struts.
	for _, side := range []float64{-1, 1} {
		mjskAddCylinderOriented(asm.trim,
			mjskVec3{side * wsHalfW, wsBaseY, wsZBase - 0.08*scale},
			mjskVec3{side * wsHalfW * 0.86, wsTopY, wsZTop - 0.068*scale},
			0.014*scale, 0.012*scale, 8, true, true)
	}

	// Rear storage cooler rack & insulated marine cooler box on swim platform.
	rackY := hullDepth*0.95 + deckHeight*0.56
	coolerZ0 := -L * 0.48
	coolerZ1 := -L * 0.35
	coolerHW := W * 0.29
	coolerH := 0.24 * scale
	// Tubular stainless cooler rack rails.
	rackPts := []mjskVec3{
		{-coolerHW - 0.025*scale, rackY, coolerZ1},
		{-coolerHW - 0.025*scale, rackY + 0.10*scale, coolerZ1},
		{-coolerHW - 0.025*scale, rackY + 0.10*scale, coolerZ0},
		{coolerHW + 0.025*scale, rackY + 0.10*scale, coolerZ0},
		{coolerHW + 0.025*scale, rackY + 0.10*scale, coolerZ1},
		{coolerHW + 0.025*scale, rackY, coolerZ1},
	}
	mjskAddTubePath(asm.trim, rackPts, []float64{0.014 * scale}, 8, true, true)
	// Cooler body and contrasting lid.
	mjskAddBox(asm.hull,
		mjskVec3{-coolerHW, rackY, coolerZ0 + 0.015*scale},
		mjskVec3{coolerHW, rackY + coolerH*0.80, coolerZ1 - 0.015*scale})
	mjskAddBox(asm.accent,
		mjskVec3{-coolerHW * 1.02, rackY + coolerH*0.80, coolerZ0 + 0.010*scale},
		mjskVec3{coolerHW * 1.02, rackY + coolerH, coolerZ1 - 0.010*scale})

	// Wakeboard tow pylon rising cleanly behind the rear seat.
	pylonZ := -L * 0.33
	pylonTopY := H * 0.96
	mjskAddCylinderOriented(asm.trim,
		mjskVec3{0, rackY, pylonZ},
		mjskVec3{0, pylonTopY, pylonZ},
		0.026*scale, 0.020*scale, 10, true, true)
	// Top tow rope collar & crossbar.
	mjskAddCylinderOriented(asm.trim,
		mjskVec3{-0.055 * scale, pylonTopY - 0.02*scale, pylonZ},
		mjskVec3{0.055 * scale, pylonTopY - 0.02*scale, pylonZ},
		0.012*scale, 0.012*scale, 8, true, true)
	// Diagonal pylon support struts.
	for _, side := range []float64{-1, 1} {
		mjskAddCylinderOriented(asm.trim,
			mjskVec3{side * W * 0.24, rackY + 0.02*scale, pylonZ + 0.08*scale},
			mjskVec3{0, pylonTopY - 0.14*scale, pylonZ},
			0.013*scale, 0.013*scale, 8, true, true)
	}

	// Bow & stern navigation lights.
	mjskAddBox(asm.emissive,
		mjskVec3{-0.05 * scale, H * 0.62, L * 0.455},
		mjskVec3{0.05 * scale, H * 0.65, L * 0.488})

	// Side sponsons.
	if cfg.sponsons {
		for _, side := range []float64{-1, 1} {
			mjskAddSponson(asm.accent, asm.trim, side, -L*0.43, -L*0.14, W*0.47, hullDepth*0.60, 0.052*scale, 0.11*scale)
		}
	}

	// Stern jet pump + boarding step.
	mjskAddJetPump(asm.trim, asm.seat, -L*0.5, 0, W*0.5, scale, cfg.steerRad, cfg.segments, true)
}

func mjskBuildHydrofoil(cfg mjskNormalizedOpts, rng *mjskRNG, asm *mjskAssembly) {
	L, W, H := cfg.length, cfg.width, cfg.height
	scale := L / 2.65
	jitter := (rng.Float64() - 0.5) * 0.02

	// Elevated sleek cyberpunk water-bike fuselage suspended above submerged hydrofoil wings.
	foilClearance := H * 0.38
	bodyH := H * 0.28
	halfW := W * 0.34
	n := cfg.segments
	if n < 12 {
		n = 12
	}
	zStart := -L * 0.5

	// Loft futuristic faceted carbon fuselage.
	hullRings := make([][]mjskVec3, n)
	deckRings := make([][]mjskVec3, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		z := zStart + L*t
		// Tapered aero-bike silhouette.
		wEnv := math.Sin(math.Pi * math.Pow(t, 0.68))
		w := halfW * (0.14 + 0.86*wEnv)
		yKeel := foilClearance + 0.08*scale*math.Pow(t, 1.8)
		yMid := yKeel + bodyH*0.52
		yTop := yKeel + bodyH*(0.82+0.36*math.Sin(math.Pi*math.Pow(t, 0.72)))

		hullRings[i] = []mjskVec3{
			{0, yKeel, z},
			{w * 0.78, yKeel + bodyH*0.24, z},
			{w, yMid, z},
			{w * 0.75, yMid + 0.02*scale, z},
			{-w * 0.75, yMid + 0.02*scale, z},
			{-w, yMid, z},
			{-w * 0.78, yKeel + bodyH*0.24, z},
		}
		deckRings[i] = []mjskVec3{
			{-w * 0.94, yMid, z},
			{w * 0.94, yMid, z},
			{w * 0.68, yTop - 0.02*scale, z},
			{0, yTop + 0.02*scale + jitter*0.005, z},
			{-w * 0.68, yTop - 0.02*scale, z},
		}
	}
	mjskAddLoftClosed(asm.hull, hullRings, true, true)
	mjskAddLoftClosed(asm.deck, deckRings, true, true)

	// Sculpted single-rider cyber saddle & footpegs.
	saddleY := foilClearance + bodyH*0.92
	mjskAddSaddleSeat(asm.seat, asm.accent, asm.trim, -L*0.30, L*0.06, saddleY, W*0.28, H*0.14, 1)
	for _, side := range []float64{-1, 1} {
		mjskAddCylinderOriented(asm.trim,
			mjskVec3{side * halfW * 0.65, foilClearance + bodyH*0.35, -L * 0.05},
			mjskVec3{side * (halfW + 0.14*scale), foilClearance + bodyH*0.32, -L * 0.05},
			0.020*scale, 0.016*scale, 8, true, true)
	}

	// Forward cyber clip-on handlebars & HUD holo-visor.
	barPivot := mjskVec3{0, H * 0.88, L * 0.16}
	mjskAddHandlebars(asm.trim, asm.seat, asm.accent, barPivot, W*0.72, scale*0.92, cfg.steerRad, cfg.segments)

	// Angled translucent HUD holo-visor.
	mjskAddOrientedBox(asm.glass,
		mjskVec3{0, H * 0.91, L * 0.25},
		mjskVec3{1, 0, 0}, mjskVec3{0, 0.56, 0.83}, mjskVec3{0, -0.83, 0.56},
		0.15*scale, 0.11*scale, 0.010*scale)

	// Glowing cyan LED navigation strips along both fuselage flanks and nose intake.
	for _, side := range []float64{-1, 1} {
		ledPts := make([]mjskVec3, 7)
		for i := 0; i < 7; i++ {
			t := 0.14 + 0.74*float64(i)/6.0
			z := zStart + L*t
			wEnv := math.Sin(math.Pi * math.Pow(t, 0.68))
			w := halfW * (0.14 + 0.86*wEnv)
			yKeel := foilClearance + 0.08*scale*math.Pow(t, 1.8)
			ledPts[i] = mjskVec3{side * (w + 0.008*scale), yKeel + bodyH*0.54, z}
		}
		mjskAddTubePath(asm.emissive, ledPts, []float64{0.014 * scale}, 6, true, true)
	}
	// Glowing nose headlight chevron & dash HUD glow.
	mjskAddBox(asm.emissive,
		mjskVec3{-0.06 * scale, foilClearance + bodyH*0.64, L * 0.44},
		mjskVec3{0.06 * scale, foilClearance + bodyH*0.74, L * 0.485})
	mjskAddOrientedBox(asm.emissive,
		mjskVec3{0, H * 0.84, L * 0.21},
		mjskVec3{1, 0, 0}, mjskVec3{0, 0.72, 0.69}, mjskVec3{0, -0.69, 0.72},
		0.085*scale, 0.036*scale, 0.008*scale)

	// --- Submerged Hydrofoil Mast, Fuselage Torpedo Pod & Swept Foil Wings ---
	podY := 0.055 * scale
	// Main vertical hydrofoil mast strut (airfoil cross-section loft).
	mastRings := make([][]mjskVec3, 4)
	for i := 0; i < 4; i++ {
		f := float64(i) / 3.0
		y := podY + (foilClearance+0.08*scale-podY)*f
		zOff := -0.05*scale + 0.09*scale*f // Slight forward rake
		chord := 0.22 * scale * (1.0 - 0.12*f)
		thick := 0.028 * scale
		mastRings[i] = []mjskVec3{
			{0, y, zOff + chord*0.55},
			{thick, y, zOff + chord*0.10},
			{thick * 0.7, y, zOff - chord*0.25},
			{0, y, zOff - chord*0.45},
			{-thick * 0.7, y, zOff - chord*0.25},
			{-thick, y, zOff + chord*0.10},
		}
	}
	mjskAddLoftClosed(asm.trim, mastRings, true, true)

	// Submerged torpedo fuselage pod + shrouded electric ducted thruster at the rear.
	mjskAddCylinderOriented(asm.trim,
		mjskVec3{0, podY, -L * 0.34},
		mjskVec3{0, podY, L * 0.18},
		0.042*scale, 0.046*scale, 12, true, true)
	// Nose cone of torpedo pod.
	mjskAddCylinderOriented(asm.accent,
		mjskVec3{0, podY, L * 0.18},
		mjskVec3{0, podY, L * 0.28},
		0.046*scale, 0.008*scale, 12, false, true)
	// Electric ducted thruster ring with glowing cyan rim.
	mjskAddCylinderOriented(asm.trim,
		mjskVec3{0, podY, -L * 0.42},
		mjskVec3{0, podY, -L * 0.32},
		0.072*scale, 0.072*scale, 14, true, true)
	mjskAddCylinderOriented(asm.emissive,
		mjskVec3{0, podY, -L * 0.43},
		mjskVec3{0, podY, -L * 0.41},
		0.068*scale, 0.068*scale, 14, false, true)

	// Helper to build a swept submerged hydrofoil wing (both port & starboard).
	addFoilWing := func(mat *mjskSubmesh, zRoot, yRoot, halfSpan, rootChord, tipChord, sweepBack, anhedral float64) {
		for _, side := range []float64{-1, 1} {
			wingStations := 6
			rings := make([][]mjskVec3, wingStations)
			for i := 0; i < wingStations; i++ {
				u := float64(i) / float64(wingStations-1)
				x := side * halfSpan * u
				z := zRoot - sweepBack*math.Pow(u, 1.15)
				y := yRoot - anhedral*u
				chord := rootChord*(1.0-u) + tipChord*u
				thick := chord * 0.12
				ring := []mjskVec3{
					{x, y, z + chord*0.55},
					{x, y + thick*0.55, z + chord*0.12},
					{x, y + thick*0.32, z - chord*0.25},
					{x, y, z - chord*0.45},
					{x, y - thick*0.28, z - chord*0.20},
					{x, y - thick*0.38, z + chord*0.15},
				}
				if side < 0 {
					for l, r := 0, len(ring)-1; l < r; l, r = l+1, r-1 {
						ring[l], ring[r] = ring[r], ring[l]
					}
				}
				rings[i] = ring
			}
			mjskAddLoftClosed(mat, rings, true, true)
		}
	}

	// Main forward swept hydrofoil wing (spanning W).
	addFoilWing(asm.accent, L*0.08, podY, W*0.50, 0.24*scale, 0.07*scale, 0.22*scale, 0.025*scale)
	// Rear T-foil stabilizer wing.
	addFoilWing(asm.trim, -L*0.33, podY, W*0.24, 0.14*scale, 0.05*scale, 0.09*scale, 0.010*scale)

	// Optional fuselage aero-sponsons / winglets.
	if cfg.sponsons {
		for _, side := range []float64{-1, 1} {
			mjskAddSponson(asm.accent, asm.trim, side, -L*0.30, -L*0.04, halfW*0.92, foilClearance+bodyH*0.35, 0.045*scale, 0.08*scale)
		}
	}
}

// --- Math, RNG, Color & I/O Helpers ---

func mjskTriNormal(a, b, c mjskVec3) mjskVec3 {
	u := mjskSub(b, a)
	v := mjskSub(c, a)
	return mjskUnit(mjskCross(u, v))
}

func mjskNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mjskComputeBounds(subs []*mjskSubmesh) ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, sm := range subs {
		for _, p := range sm.positions {
			found = true
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
	if !found {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

type mjskRNG struct {
	state uint64
}

func mjskNewRNG(seed int64) *mjskRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mjskRNG{state: s}
}

func (r *mjskRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mjskRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mjskCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mjskCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mjskCleanZero(v[0]), mjskCleanZero(v[1]), mjskCleanZero(v[2])}
}

func mjskIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mjskParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mjskSRGBToLinear(float64(r) / 255.0),
		mjskSRGBToLinear(float64(g) / 255.0),
		mjskSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mjskSRGBToLinear(c float64) float64 {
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

func mjskWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshjetski-*.tmp")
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
