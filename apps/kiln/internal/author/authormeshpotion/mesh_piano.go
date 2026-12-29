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
	mpnoDefaultPreset   = "grand"
	mpnoDefaultLidAngle = 35.0
	mpnoDefaultBench    = true
	mpnoDefaultSegments = 20
	mpnoDefaultSeed     = int64(1)

	mpnoMinLidAngle = 0.0
	mpnoMaxLidAngle = 75.0
	mpnoMinOctaves  = 2
	mpnoMaxOctaves  = 8
	mpnoMinSegments = 8
	mpnoMaxSegments = 64
)

// MeshPianoOptions configures BuildMeshPiano and WriteMeshPianoGLB.
type MeshPianoOptions struct {
	Preset        string
	Length        float64
	Width         float64
	Height        float64
	LidAngle      float64
	Bench         bool
	Octaves       int
	Segments      int
	Seed          int64
	BodyColor     string
	WhiteKeyColor string
	BlackKeyColor string
	BrassColor    string
	FeltColor     string
}

// DefaultMeshPianoOptions returns the default procedural piano generator options.
func DefaultMeshPianoOptions() MeshPianoOptions {
	return MeshPianoOptions{
		Preset:   mpnoDefaultPreset,
		LidAngle: mpnoDefaultLidAngle,
		Bench:    mpnoDefaultBench,
		Segments: mpnoDefaultSegments,
		Seed:     mpnoDefaultSeed,
	}
}

// MeshPianoReport summarizes a BuildMeshPiano or WriteMeshPianoGLB run.
type MeshPianoReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	LidAngle  float64    `json:"lidAngle"`
	Bench     bool       `json:"bench"`
	Octaves   int        `json:"octaves"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpnoPresetDefaults struct {
	length        float64
	width         float64
	height        float64
	octaves       int
	bodyColor     string
	whiteKeyColor string
	blackKeyColor string
	brassColor    string
	feltColor     string
}

func mpnoPresetSpecs(preset string) (mpnoPresetDefaults, bool) {
	switch preset {
	case "grand":
		return mpnoPresetDefaults{
			length:        2.10,
			width:         1.52,
			height:        1.00,
			octaves:       7,
			bodyColor:     "#121216",
			whiteKeyColor: "#f4f0e4",
			blackKeyColor: "#18181c",
			brassColor:    "#cfa348",
			feltColor:     "#8b1c24",
		}, true
	case "upright":
		return mpnoPresetDefaults{
			length:        0.62,
			width:         1.48,
			height:        1.24,
			octaves:       7,
			bodyColor:     "#4d2b18",
			whiteKeyColor: "#f2ebd8",
			blackKeyColor: "#1b1715",
			brassColor:    "#c99b3e",
			feltColor:     "#7c1c20",
		}, true
	case "harpsichord":
		return mpnoPresetDefaults{
			length:        2.20,
			width:         0.96,
			height:        0.96,
			octaves:       5,
			bodyColor:     "#234236",
			whiteKeyColor: "#f3ecd8",
			blackKeyColor: "#1a1714",
			brassColor:    "#d4a842",
			feltColor:     "#8c1f28",
		}, true
	case "electric":
		return mpnoPresetDefaults{
			length:        0.62,
			width:         1.18,
			height:        0.84,
			octaves:       6,
			bodyColor:     "#1d1e22",
			whiteKeyColor: "#f4f1e8",
			blackKeyColor: "#18181b",
			brassColor:    "#c8ced6",
			feltColor:     "#4a2820",
		}, true
	case "synth":
		return mpnoPresetDefaults{
			length:        0.42,
			width:         1.28,
			height:        0.86,
			octaves:       5,
			bodyColor:     "#252830",
			whiteKeyColor: "#f4f4f6",
			blackKeyColor: "#15161a",
			brassColor:    "#9aa2ae",
			feltColor:     "#28c8ff",
		}, true
	default:
		return mpnoPresetDefaults{}, false
	}
}

type mpnoNormalizedOpts struct {
	preset        string
	length        float64
	width         float64
	height        float64
	lidAngle      float64
	bench         bool
	octaves       int
	segments      int
	seed          int64
	bodyColor     [3]float64
	whiteKeyColor [3]float64
	blackKeyColor [3]float64
	brassColor    [3]float64
	feltColor     [3]float64
}

func mpnoNormalizeOptions(opts MeshPianoOptions) (mpnoNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mpnoDefaultPreset
	}
	spec, ok := mpnoPresetSpecs(preset)
	if !ok {
		return mpnoNormalizedOpts{}, fmt.Errorf("gen mesh piano: unsupported preset %q (want grand, upright, harpsichord, electric, or synth)", opts.Preset)
	}

	length := opts.Length
	if !mpnoIsFinite(length) || length < 0 {
		return mpnoNormalizedOpts{}, fmt.Errorf("gen mesh piano: length must be finite and >= 0, got %v", opts.Length)
	}
	if length == 0 {
		length = spec.length
	}

	width := opts.Width
	if !mpnoIsFinite(width) || width < 0 {
		return mpnoNormalizedOpts{}, fmt.Errorf("gen mesh piano: width must be finite and >= 0, got %v", opts.Width)
	}
	if width == 0 {
		width = spec.width
	}

	height := opts.Height
	if !mpnoIsFinite(height) || height < 0 {
		return mpnoNormalizedOpts{}, fmt.Errorf("gen mesh piano: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = spec.height
	}

	if !mpnoIsFinite(opts.LidAngle) || opts.LidAngle < mpnoMinLidAngle || opts.LidAngle > mpnoMaxLidAngle {
		return mpnoNormalizedOpts{}, fmt.Errorf("gen mesh piano: lid-angle must be in [%v, %v], got %v", mpnoMinLidAngle, mpnoMaxLidAngle, opts.LidAngle)
	}

	octaves := opts.Octaves
	if octaves == 0 {
		octaves = spec.octaves
	}
	if octaves < mpnoMinOctaves || octaves > mpnoMaxOctaves {
		return mpnoNormalizedOpts{}, fmt.Errorf("gen mesh piano: octaves must be in [%d, %d], got %d", mpnoMinOctaves, mpnoMaxOctaves, opts.Octaves)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mpnoDefaultSegments
	}
	if segments < mpnoMinSegments || segments > mpnoMaxSegments {
		return mpnoNormalizedOpts{}, fmt.Errorf("gen mesh piano: segments must be in [%d, %d], got %d", mpnoMinSegments, mpnoMaxSegments, opts.Segments)
	}

	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mpnoParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	bodyColor, err := parseColor(opts.BodyColor, spec.bodyColor, "body-color")
	if err != nil {
		return mpnoNormalizedOpts{}, err
	}
	whiteKeyColor, err := parseColor(opts.WhiteKeyColor, spec.whiteKeyColor, "white-key-color")
	if err != nil {
		return mpnoNormalizedOpts{}, err
	}
	blackKeyColor, err := parseColor(opts.BlackKeyColor, spec.blackKeyColor, "black-key-color")
	if err != nil {
		return mpnoNormalizedOpts{}, err
	}
	brassColor, err := parseColor(opts.BrassColor, spec.brassColor, "brass-color")
	if err != nil {
		return mpnoNormalizedOpts{}, err
	}
	feltColor, err := parseColor(opts.FeltColor, spec.feltColor, "felt-color")
	if err != nil {
		return mpnoNormalizedOpts{}, err
	}

	return mpnoNormalizedOpts{
		preset:        preset,
		length:        length,
		width:         width,
		height:        height,
		lidAngle:      opts.LidAngle,
		bench:         opts.Bench,
		octaves:       octaves,
		segments:      segments,
		seed:          opts.Seed,
		bodyColor:     bodyColor,
		whiteKeyColor: whiteKeyColor,
		blackKeyColor: blackKeyColor,
		brassColor:    brassColor,
		feltColor:     feltColor,
	}, nil
}

type mpnoMeshes struct {
	body      *mpnoSubmesh
	whiteKeys *mpnoSubmesh
	blackKeys *mpnoSubmesh
	brass     *mpnoSubmesh
	felt      *mpnoSubmesh
}

// BuildMeshPiano constructs a deterministic procedural piano or keyboard musical instrument model.
func BuildMeshPiano(opts MeshPianoOptions) (*scenemodel.Built, MeshPianoReport, error) {
	cfg, err := mpnoNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPianoReport{}, err
	}

	ms := mpnoMeshes{
		body:      &mpnoSubmesh{},
		whiteKeys: &mpnoSubmesh{},
		blackKeys: &mpnoSubmesh{},
		brass:     &mpnoSubmesh{},
		felt:      &mpnoSubmesh{},
	}
	rng := mpnoNewRNG(cfg.seed)

	switch cfg.preset {
	case "grand":
		mpnoBuildGrand(cfg, rng, &ms)
	case "upright":
		mpnoBuildUpright(cfg, rng, &ms)
	case "harpsichord":
		mpnoBuildHarpsichord(cfg, rng, &ms)
	case "electric":
		mpnoBuildElectric(cfg, rng, &ms)
	case "synth":
		mpnoBuildSynth(cfg, rng, &ms)
	}

	// Preset-tuned PBR material parameters.
	bodyRough, bodyMetal := float32(0.10), float32(0.05)
	brassRough, brassMetal := float32(0.22), float32(0.90)
	feltRough, feltMetal := float32(0.78), float32(0.0)
	var feltEmissive math3d.Vec3

	switch cfg.preset {
	case "upright":
		bodyRough, bodyMetal = 0.42, 0.02
		brassRough, brassMetal = 0.28, 0.86
	case "harpsichord":
		bodyRough, bodyMetal = 0.28, 0.04
		brassRough, brassMetal = 0.24, 0.88
	case "electric":
		bodyRough, bodyMetal = 0.36, 0.06
		brassRough, brassMetal = 0.16, 0.94
		feltRough, feltMetal = 0.72, 0.0
	case "synth":
		bodyRough, bodyMetal = 0.34, 0.24
		brassRough, brassMetal = 0.26, 0.85
		feltRough, feltMetal = 0.18, 0.05
		feltEmissive = math3d.Vec3{
			X: float32(cfg.feltColor[0] * 1.4),
			Y: float32(cfg.feltColor[1] * 1.4),
			Z: float32(cfg.feltColor[2] * 1.4),
		}
	}

	type mpnoSlot struct {
		sub *mpnoSubmesh
		mat scenemodel.Material
	}
	slots := []mpnoSlot{
		{
			sub: ms.body,
			mat: scenemodel.Material{
				Name:        "piano_body",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.bodyColor[0]), Y: float32(cfg.bodyColor[1]), Z: float32(cfg.bodyColor[2]), W: 1.0},
				Roughness:   bodyRough,
				Metallic:    bodyMetal,
			},
		},
		{
			sub: ms.whiteKeys,
			mat: scenemodel.Material{
				Name:      "piano_white_keys",
				BaseColor: math3d.Vec4{X: float32(cfg.whiteKeyColor[0]), Y: float32(cfg.whiteKeyColor[1]), Z: float32(cfg.whiteKeyColor[2]), W: 1.0},
				Roughness: 0.22,
				Metallic:  0.0,
			},
		},
		{
			sub: ms.blackKeys,
			mat: scenemodel.Material{
				Name:      "piano_black_keys",
				BaseColor: math3d.Vec4{X: float32(cfg.blackKeyColor[0]), Y: float32(cfg.blackKeyColor[1]), Z: float32(cfg.blackKeyColor[2]), W: 1.0},
				Roughness: 0.48,
				Metallic:  0.02,
			},
		},
		{
			sub: ms.brass,
			mat: scenemodel.Material{
				Name:        "piano_brass",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.brassColor[0]), Y: float32(cfg.brassColor[1]), Z: float32(cfg.brassColor[2]), W: 1.0},
				Roughness:   brassRough,
				Metallic:    brassMetal,
			},
		},
		{
			sub: ms.felt,
			mat: scenemodel.Material{
				Name:      "piano_felt",
				BaseColor: math3d.Vec4{X: float32(cfg.feltColor[0]), Y: float32(cfg.feltColor[1]), Z: float32(cfg.feltColor[2]), W: 1.0},
				Roughness: feltRough,
				Metallic:  feltMetal,
				Emissive:  feltEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("piano")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPianoReport{}, fmt.Errorf("gen mesh piano: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"piano": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "piano",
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

	rep := MeshPianoReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		LidAngle:  cfg.lidAngle,
		Bench:     cfg.bench,
		Octaves:   cfg.octaves,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mpnoCleanVec3(bMin),
		BoundsMax: mpnoCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPianoGLB generates a procedural piano prop and writes it atomically to outPath.
func WriteMeshPianoGLB(outPath string, opts MeshPianoOptions) (MeshPianoReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPianoReport{}, errors.New("gen mesh piano: output path is required")
	}

	built, rep, err := BuildMeshPiano(opts)
	if err != nil {
		return MeshPianoReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPianoReport{}, fmt.Errorf("gen mesh piano: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPianoReport{}, fmt.Errorf("gen mesh piano: mkdir: %w", err)
	}
	if err := mpnoWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPianoReport{}, fmt.Errorf("gen mesh piano: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mpnoSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mpnoSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpnoSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpnoNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpnoSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mpnoVec3 struct {
	x, y, z float64
}

func mpnoAdd(a, b mpnoVec3) mpnoVec3 { return mpnoVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mpnoSub(a, b mpnoVec3) mpnoVec3 { return mpnoVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mpnoScale(a mpnoVec3, s float64) mpnoVec3 { return mpnoVec3{a.x * s, a.y * s, a.z * s} }

func mpnoCross(a, b mpnoVec3) mpnoVec3 {
	return mpnoVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mpnoUnit(a mpnoVec3) mpnoVec3 {
	nx, ny, nz := mpnoNormalize3(a.x, a.y, a.z)
	return mpnoVec3{nx, ny, nz}
}

func mpnoOrthoBasis(axis mpnoVec3) (mpnoVec3, mpnoVec3, mpnoVec3) {
	w := mpnoUnit(axis)
	ref := mpnoVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mpnoVec3{1, 0, 0}
	}
	u := mpnoUnit(mpnoCross(ref, w))
	v := mpnoUnit(mpnoCross(w, u))
	return u, v, w
}

// mpnoAddBox adds an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func mpnoAddBox(m *mpnoSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	addFace := func(p0, p1, p2, p3 mpnoVec3, nx, ny, nz float64) {
		va := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		vb := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
		vc := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
		vd := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	// +Z front
	addFace(mpnoVec3{x0, y0, z1}, mpnoVec3{x1, y0, z1}, mpnoVec3{x1, y1, z1}, mpnoVec3{x0, y1, z1}, 0, 0, 1)
	// -Z back
	addFace(mpnoVec3{x1, y0, z0}, mpnoVec3{x0, y0, z0}, mpnoVec3{x0, y1, z0}, mpnoVec3{x1, y1, z0}, 0, 0, -1)
	// +X right
	addFace(mpnoVec3{x1, y0, z1}, mpnoVec3{x1, y0, z0}, mpnoVec3{x1, y1, z0}, mpnoVec3{x1, y1, z1}, 1, 0, 0)
	// -X left
	addFace(mpnoVec3{x0, y0, z0}, mpnoVec3{x0, y0, z1}, mpnoVec3{x0, y1, z1}, mpnoVec3{x0, y1, z0}, -1, 0, 0)
	// +Y top
	addFace(mpnoVec3{x0, y1, z1}, mpnoVec3{x1, y1, z1}, mpnoVec3{x1, y1, z0}, mpnoVec3{x0, y1, z0}, 0, 1, 0)
	// -Y bottom
	addFace(mpnoVec3{x0, y0, z0}, mpnoVec3{x1, y0, z0}, mpnoVec3{x1, y0, z1}, mpnoVec3{x0, y0, z1}, 0, -1, 0)
}

// mpnoAddOrientedBox adds a box centered at center with orthonormal axes (u, v, w) and dimensions (su, sv, sw).
func mpnoAddOrientedBox(m *mpnoSubmesh, center, u, v, w mpnoVec3, su, sv, sw float64) {
	if su <= 0 || sv <= 0 || sw <= 0 {
		return
	}
	hu, hv, hw := mpnoScale(u, su*0.5), mpnoScale(v, sv*0.5), mpnoScale(w, sw*0.5)
	pt := func(du, dv, dw float64) mpnoVec3 {
		p := center
		p = mpnoAdd(p, mpnoScale(hu, du))
		p = mpnoAdd(p, mpnoScale(hv, dv))
		p = mpnoAdd(p, mpnoScale(hw, dw))
		return p
	}
	addFace := func(p0, p1, p2, p3, n mpnoVec3) {
		va := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
		vb := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
		vc := m.AddVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
		vd := m.AddVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}
	addFace(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w)
	addFace(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mpnoScale(w, -1))
	addFace(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u)
	addFace(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mpnoScale(u, -1))
	addFace(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), v)
	addFace(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mpnoScale(v, -1))
}

// mpnoAddCylinder adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mpnoAddCylinder(m *mpnoSubmesh, p0, p1 mpnoVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mpnoSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mpnoOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mpnoVec3, rad, angle float64) mpnoVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mpnoAdd(base, mpnoAdd(mpnoScale(uAxis, rad*c), mpnoScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mpnoVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mpnoAdd(mpnoScale(uAxis, c), mpnoScale(vAxis, s))
		return mpnoUnit(mpnoAdd(mpnoScale(radDir, nr), mpnoScale(wAxis, nw)))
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
		nStart := mpnoScale(wAxis, -1)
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

type mpnoProfilePt struct {
	y float64
	r float64
}

// mpnoAddLathe revolves a vertical profile around (cx, y, cz).
func mpnoAddLathe(m *mpnoSubmesh, cx, cz float64, pts []mpnoProfilePt, segments int, capBottom, capTop bool) {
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
		dy := p1.y - p0.y
		dr := p1.r - p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < segments; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segments)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			va := m.AddVertex(cx+p0.r*c0, p0.y, cz+p0.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i])
			vb := m.AddVertex(cx+p0.r*c1, p0.y, cz+p0.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i])
			vc := m.AddVertex(cx+p1.r*c1, p1.y, cz+p1.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i+1])
			vd := m.AddVertex(cx+p1.r*c0, p1.y, cz+p1.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i+1])

			if p0.r > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if p1.r > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+pts[0].r*c, y0, cz+pts[0].r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+last.r*c, y1, cz+last.r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mpnoTriangulateXZ ear-clips a simple 2D polygon in (x, z) ordered CCW when viewed from +Y (negative 2D signed area).
func mpnoTriangulateXZ(poly [][2]float64) [][3]int {
	n := len(poly)
	if n < 3 {
		return nil
	}
	idx := make([]int, n)
	for i := 0; i < n; i++ {
		idx[i] = i
	}
	crossY := func(a, b, c [2]float64) float64 {
		// Y component of (b-a) x (c-a) in XZ plane: (bz-az)*(cx-ax) - (bx-ax)*(cz-az)
		return (b[1]-a[1])*(c[0]-a[0]) - (b[0]-a[0])*(c[1]-a[1])
	}
	pointInTri := func(p, a, b, c [2]float64) bool {
		c1 := crossY(a, b, p)
		c2 := crossY(b, c, p)
		c3 := crossY(c, a, p)
		return c1 >= -1e-9 && c2 >= -1e-9 && c3 >= -1e-9
	}

	var tris [][3]int
	guard := n * n
	for len(idx) > 3 && guard > 0 {
		guard--
		m := len(idx)
		clipped := false
		for i := 0; i < m; i++ {
			iPrev := idx[(i+m-1)%m]
			iCurr := idx[i]
			iNext := idx[(i+1)%m]
			a, b, c := poly[iPrev], poly[iCurr], poly[iNext]
			if crossY(a, b, c) <= 1e-10 {
				continue
			}
			contains := false
			for j := 0; j < m; j++ {
				k := idx[j]
				if k == iPrev || k == iCurr || k == iNext {
					continue
				}
				if pointInTri(poly[k], a, b, c) {
					contains = true
					break
				}
			}
			if !contains {
				tris = append(tris, [3]int{iPrev, iCurr, iNext})
				idx = append(idx[:i], idx[i+1:]...)
				clipped = true
				break
			}
		}
		if !clipped {
			// Fallback fan for nearly-collinear vertices.
			tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
			idx = append(idx[:1], idx[2:]...)
		}
	}
	if len(idx) == 3 {
		tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
	}
	return tris
}

// mpnoTransformFn transforms a position and normal.
type mpnoTransformFn func(p, n mpnoVec3) (mpnoVec3, mpnoVec3)

func mpnoIdentityTransform(p, n mpnoVec3) (mpnoVec3, mpnoVec3) {
	return p, n
}

// mpnoAddExtrudedContour extrudes a CCW-from-+Y 2D contour from y0 to y1 with optional vertex transform.
func mpnoAddExtrudedContour(m *mpnoSubmesh, contour [][2]float64, y0, y1 float64, capBottom, capTop bool, xform mpnoTransformFn) {
	n := len(contour)
	if n < 3 || y1 <= y0 {
		return
	}
	if xform == nil {
		xform = mpnoIdentityTransform
	}

	// Ensure CCW-from-+Y winding (signed area sum(x_i*z_{i+1} - x_{i+1}*z_i) < 0).
	area2 := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area2 += contour[i][0]*contour[j][1] - contour[j][0]*contour[i][1]
	}
	pts := contour
	if area2 > 0 {
		pts = make([][2]float64, n)
		for i := 0; i < n; i++ {
			pts[i] = contour[n-1-i]
		}
	}

	minX, maxX := pts[0][0], pts[0][0]
	minZ, maxZ := pts[0][1], pts[0][1]
	perim := 0.0
	for i := 0; i < n; i++ {
		if pts[i][0] < minX {
			minX = pts[i][0]
		}
		if pts[i][0] > maxX {
			maxX = pts[i][0]
		}
		if pts[i][1] < minZ {
			minZ = pts[i][1]
		}
		if pts[i][1] > maxZ {
			maxZ = pts[i][1]
		}
		j := (i + 1) % n
		perim += math.Hypot(pts[j][0]-pts[i][0], pts[j][1]-pts[i][1])
	}
	if perim < 1e-8 {
		perim = 1.0
	}
	spanX := math.Max(maxX-minX, 1e-6)
	spanZ := math.Max(maxZ-minZ, 1e-6)

	// Side walls.
	acc := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		dx := pts[j][0] - pts[i][0]
		dz := pts[j][1] - pts[i][1]
		segLen := math.Hypot(dx, dz)
		if segLen < 1e-9 {
			continue
		}
		u0 := acc / perim
		acc += segLen
		u1 := acc / perim

		outN := mpnoUnit(mpnoVec3{-dz, 0, dx})
		pa, na := xform(mpnoVec3{pts[i][0], y0, pts[i][1]}, outN)
		pb, nb := xform(mpnoVec3{pts[j][0], y0, pts[j][1]}, outN)
		pc, nc := xform(mpnoVec3{pts[j][0], y1, pts[j][1]}, outN)
		pd, nd := xform(mpnoVec3{pts[i][0], y1, pts[i][1]}, outN)

		va := m.AddVertex(pa.x, pa.y, pa.z, na.x, na.y, na.z, u0, 0)
		vb := m.AddVertex(pb.x, pb.y, pb.z, nb.x, nb.y, nb.z, u1, 0)
		vc := m.AddVertex(pc.x, pc.y, pc.z, nc.x, nc.y, nc.z, u1, 1)
		vd := m.AddVertex(pd.x, pd.y, pd.z, nd.x, nd.y, nd.z, u0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	if capTop || capBottom {
		tris := mpnoTriangulateXZ(pts)
		if capTop {
			topVerts := make([]uint32, n)
			for i := 0; i < n; i++ {
				p, norm := xform(mpnoVec3{pts[i][0], y1, pts[i][1]}, mpnoVec3{0, 1, 0})
				topVerts[i] = m.AddVertex(p.x, p.y, p.z, norm.x, norm.y, norm.z, (pts[i][0]-minX)/spanX, (pts[i][1]-minZ)/spanZ)
			}
			for _, t := range tris {
				m.AddTri(topVerts[t[0]], topVerts[t[1]], topVerts[t[2]])
			}
		}
		if capBottom {
			botVerts := make([]uint32, n)
			for i := 0; i < n; i++ {
				p, norm := xform(mpnoVec3{pts[i][0], y0, pts[i][1]}, mpnoVec3{0, -1, 0})
				botVerts[i] = m.AddVertex(p.x, p.y, p.z, norm.x, norm.y, norm.z, (pts[i][0]-minX)/spanX, (pts[i][1]-minZ)/spanZ)
			}
			for _, t := range tris {
				m.AddTri(botVerts[t[0]], botVerts[t[2]], botVerts[t[1]])
			}
		}
	}
}

// mpnoAddKeyboard builds an accurate keyboard with individual white and black keys.
// When octaves == 7 and full88 is true, generates the iconic 88-key A0..C8 layout (52 white, 36 black).
// When inverted is true (Baroque harpsichord), naturals go to blackM and accidentals go to whiteM.
func mpnoAddKeyboard(whiteM, blackM *mpnoSubmesh, xCenter, yBase, zBack, totalWidth, keyDepth, keyHeight float64, octaves int, full88, inverted bool) {
	natM, accM := whiteM, blackM
	if inverted {
		natM, accM = blackM, whiteM
	}

	var whiteCount int
	var hasSharp func(i int) bool

	if full88 && octaves == 7 {
		// 88-key piano: A0, B0, then 7 full C..B octaves, then C8 => 52 white keys.
		whiteCount = 52
		hasSharp = func(i int) bool {
			if i >= whiteCount-1 {
				return false
			}
			if i == 0 {
				return true // A#0
			}
			if i == 1 {
				return false // B0
			}
			note := (i - 2) % 7 // 0=C,1=D,2=E,3=F,4=G,5=A,6=B
			return note != 2 && note != 6
		}
	} else {
		whiteCount = 7*octaves + 1
		hasSharp = func(i int) bool {
			if i >= whiteCount-1 {
				return false
			}
			note := i % 7
			return note != 2 && note != 6
		}
	}

	pitch := totalWidth / float64(whiteCount)
	gap := pitch * 0.08
	whiteW := pitch - gap
	blackW := pitch * 0.60
	blackD := keyDepth * 0.62
	blackH := keyHeight * 0.72

	xStart := xCenter - totalWidth*0.5
	zCenterW := zBack + keyDepth*0.5
	zCenterB := zBack + blackD*0.5

	for i := 0; i < whiteCount; i++ {
		kx := xStart + (float64(i)+0.5)*pitch
		mpnoAddBox(natM, kx, yBase+keyHeight*0.5, zCenterW, whiteW, keyHeight, keyDepth)
		if hasSharp(i) {
			bx := xStart + float64(i+1)*pitch
			mpnoAddBox(accM, bx, yBase+keyHeight+blackH*0.5-0.002, zCenterB, blackW, blackH, blackD)
		}
	}
}

// mpnoGrandContour builds the iconic S-curved grand piano outer (or inset inner) XZ contour.
// Keyboard faces +Z (zFront); tail extends toward -Z (zBack).
func mpnoGrandContour(xLeft, xRight, zFront, zBack, inset float64, curveSegs int) [][2]float64 {
	if curveSegs < 8 {
		curveSegs = 8
	}
	w := xRight - xLeft
	l := zFront - zBack

	// S-curve bentside along +X from zFront (right cheek) to tail at zBack.
	// At t=0: (xRight, zFront - 0.14*l)
	// Sweeps inward (concave S-curve) then rounds smoothly into the tail semicircle.
	pts := make([][2]float64, 0, curveSegs+12)

	// Start at front-left corner (bass cheek), go straight back along -X spine to where the tail arc starts.
	pts = append(pts, [2]float64{xLeft + inset, zFront - inset})

	// Rounded tail arc from left spine around -Z to the bentside tangent.
	tailCX := xLeft + 0.30*w
	tailCZ := zBack + 0.22*l
	tailRX := math.Max(0.30*w-inset, 0.05)
	tailRZ := math.Max(0.22*l-inset, 0.05)
	tailSegs := curveSegs / 2
	if tailSegs < 5 {
		tailSegs = 5
	}
	for i := 0; i <= tailSegs; i++ {
		// Angle from pi (left) through 1.5*pi (back -Z) to 2.05*pi (right-back)
		ang := math.Pi + float64(i)/float64(tailSegs)*(1.02*math.Pi)
		px := tailCX + tailRX*math.Cos(ang)
		pz := tailCZ + tailRZ*math.Sin(ang)
		pts = append(pts, [2]float64{px, pz})
	}

	// Concave-to-convex S-curve bentside from right-tail forward to front-right cheek.
	p0 := pts[len(pts)-1]
	p3 := [2]float64{xRight - inset, zFront - 0.12*l}
	p1 := [2]float64{xLeft + 0.56*w - inset*0.5, zBack + 0.48*l}
	p2 := [2]float64{xRight - inset, zBack + 0.62*l}

	for i := 1; i <= curveSegs; i++ {
		t := float64(i) / float64(curveSegs)
		u := 1.0 - t
		px := u*u*u*p0[0] + 3*u*u*t*p1[0] + 3*u*t*t*p2[0] + t*t*t*p3[0]
		pz := u*u*u*p0[1] + 3*u*u*t*p1[1] + 3*u*t*t*p2[1] + t*t*t*p3[1]
		pts = append(pts, [2]float64{px, pz})
	}

	// Front-right corner.
	pts = append(pts, [2]float64{xRight - inset, zFront - inset})
	return pts
}

// mpnoAddCasterLeg adds a tapered concert grand leg with brass ferrule and twin-wheel caster grounded at Y=0.
func mpnoAddCasterLeg(body, brass *mpnoSubmesh, cx, cz, topY, radius float64, sides int, swivel float64) {
	wheelR := radius * 0.42
	forkH := wheelR * 2.15
	ferruleTop := forkH + radius*1.25
	blockBot := topY - radius*1.65

	// Brass caster wheel (horizontal cylinder resting on Y=0) + fork yoke.
	dx, dz := math.Cos(swivel), math.Sin(swivel)
	axle := mpnoVec3{-dz, 0, dx}
	wheelCenter := mpnoVec3{cx + dx*wheelR*0.25, wheelR, cz + dz*wheelR*0.25}
	mpnoAddCylinder(brass,
		mpnoSub(wheelCenter, mpnoScale(axle, wheelR*0.45)),
		mpnoAdd(wheelCenter, mpnoScale(axle, wheelR*0.45)),
		wheelR, wheelR, sides, 0, false, true, true)
	// Vertical caster stem & brass cup ferrule.
	mpnoAddCylinder(brass, mpnoVec3{cx, wheelR, cz}, mpnoVec3{cx, forkH, cz}, radius*0.24, radius*0.28, 8, 0, false, true, true)
	mpnoAddCylinder(brass, mpnoVec3{cx, forkH, cz}, mpnoVec3{cx, ferruleTop, cz}, radius*0.56, radius*0.64, sides, 0, false, true, true)

	// Tapered ebony leg shaft & top mounting block.
	mpnoAddCylinder(body, mpnoVec3{cx, ferruleTop, cz}, mpnoVec3{cx, blockBot, cz}, radius*0.66, radius*1.05, 8, math.Pi/8.0, true, true, true)
	mpnoAddBox(body, cx, 0.5*(blockBot+topY), cz, radius*2.4, topY-blockBot, radius*2.4)
}

// mpnoAddTuftedBench adds a matching piano bench with 4 tapered legs grounded at Y=0 and tufted cushion.
func mpnoAddTuftedBench(body, felt, brass *mpnoSubmesh, cx, cz, width, depth, height float64, rng *mpnoRNG) {
	// Subtle deterministic seed offset.
	cz += (rng.Float64() - 0.5) * 0.025
	frameH := height * 0.14
	cushionH := height * 0.11
	legTop := height - frameH - cushionH
	legR := math.Min(width, depth) * 0.045

	// 4 tapered legs grounded at Y=0.
	ox := width*0.5 - legR*1.6
	oz := depth*0.5 - legR*1.6
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := cx+sx*ox, cz+sz*oz
			mpnoAddCylinder(brass, mpnoVec3{lx, 0, lz}, mpnoVec3{lx, height * 0.05, lz}, legR*0.62, legR*0.70, 8, 0, false, true, true)
			mpnoAddCylinder(body, mpnoVec3{lx, height * 0.05, lz}, mpnoVec3{lx, legTop, lz}, legR*0.72, legR*1.12, 4, math.Pi/4.0, true, true, true)
		}
	}

	// Apron frame & tufted cushion.
	mpnoAddBox(body, cx, legTop+frameH*0.5, cz, width, frameH, depth)
	mpnoAddBox(felt, cx, legTop+frameH+cushionH*0.5, cz, width*0.98, cushionH, depth*0.96)

	// Tufted button accents on cushion top.
	topY := legTop + frameH + cushionH
	for _, tx := range []float64{-0.28, 0, 0.28} {
		for _, tz := range []float64{-0.18, 0.18} {
			mpnoAddCylinder(body,
				mpnoVec3{cx + tx*width, topY - 0.002, cz + tz*depth},
				mpnoVec3{cx + tx*width, topY + 0.004, cz + tz*depth},
				0.009, 0.006, 8, 0, false, false, true)
		}
	}
}

// mpnoBuildGrand constructs an iconic glossy ebony concert grand piano with propped wing lid,
// interior gilded cast-iron harp & diagonal strings, 88-key keyboard, music rack, 3-pedal lyre, and bench.
func mpnoBuildGrand(cfg mpnoNormalizedOpts, rng *mpnoRNG, ms *mpnoMeshes) {
	W, L, H := cfg.width, cfg.length, cfg.height
	segs := cfg.segments

	xLeft := -W * 0.5
	xRight := W * 0.5
	// Body spans zBack .. zKeyBack; keyboard protrudes forward to zFront.
	keyProtrude := math.Min(0.24, L*0.14)
	zFront := L * 0.5
	zKeyBack := zFront - keyProtrude
	zBack := -L * 0.5

	rimBot := H * 0.66
	rimTop := H * 0.965
	lidThick := H * 0.035

	outer := mpnoGrandContour(xLeft, xRight, zKeyBack, zBack, 0, segs)
	wallThick := math.Min(W, L) * 0.042
	inner := mpnoGrandContour(xLeft, xRight, zKeyBack, zBack, wallThick, segs)

	// Main lower case floor & outer rim.
	mpnoAddExtrudedContour(ms.body, outer, rimBot, rimBot+H*0.08, true, true, nil)
	// Outer rim wall (extruded shell up to rimTop) + recessed interior floor.
	mpnoAddExtrudedContour(ms.body, outer, rimBot+H*0.07, rimTop, false, false, nil)
	// Top rim ledge ring built via stepped inner wall.
	rimCapY := rimTop - H*0.02
	mpnoAddExtrudedContour(ms.felt, inner, rimBot+H*0.08, rimBot+H*0.11, false, true, nil)

	// Gilded cast-iron soundboard harp plate & structural struts inside the case.
	harpY := rimBot + H*0.125
	harpInset := wallThick * 1.45
	harpContour := mpnoGrandContour(xLeft, xRight, zKeyBack-0.06, zBack+0.04, harpInset, segs)
	mpnoAddExtrudedContour(ms.brass, harpContour, harpY, harpY+H*0.025, true, true, nil)

	// Diagonal string bed spanning from front pinblock toward curved hitch-pin tail.
	stringY := harpY + H*0.032
	stringCount := 24
	for i := 0; i < stringCount; i++ {
		t := float64(i) / float64(stringCount-1)
		sx := xLeft + wallThick*2.2 + t*(W-wallThick*4.4)
		szFront := zKeyBack - 0.09
		// Longer bass strings reach the tail; treble strings shorten along the S-curve.
		szBack := zBack + 0.14*L + t*t*0.52*L
		if szBack > szFront-0.12 {
			szBack = szFront - 0.12
		}
		// Overstrung bass fan slight diagonal crossing.
		ex := sx - (1.0-t)*0.12*W
		if ex < xLeft+wallThick*1.8 {
			ex = xLeft + wallThick*1.8
		}
		mpnoAddCylinder(ms.brass,
			mpnoVec3{sx, stringY, szFront},
			mpnoVec3{ex, stringY, szBack},
			0.0022, 0.0022, 6, 0, false, true, true)
	}

	// Cast-iron diagonal bracing ribs across the harp.
	for _, frac := range []float64{0.25, 0.50, 0.72} {
		rx0 := xLeft + W*frac
		rx1 := xLeft + W*(frac*0.65+0.08)
		rz1 := zBack + (0.20+frac*0.42)*L
		mpnoAddCylinder(ms.brass,
			mpnoVec3{rx0, harpY + H*0.035, zKeyBack - 0.07},
			mpnoVec3{rx1, harpY + H*0.035, rz1},
			0.014, 0.012, 8, 0, false, true, true)
	}

	// Front keybed shelf, cheek blocks, keyslip, and open fallboard.
	keybedY := rimBot + H*0.06
	mpnoAddBox(ms.body, 0, rimBot+H*0.03, zKeyBack+keyProtrude*0.5, W, H*0.06, keyProtrude)
	cheekW := W * 0.055
	cheekH := H * 0.15
	mpnoAddBox(ms.body, xLeft+cheekW*0.5, keybedY+cheekH*0.5, zKeyBack+keyProtrude*0.5, cheekW, cheekH, keyProtrude)
	mpnoAddBox(ms.body, xRight-cheekW*0.5, keybedY+cheekH*0.5, zKeyBack+keyProtrude*0.5, cheekW, cheekH, keyProtrude)
	// Front keyslip rail.
	mpnoAddBox(ms.body, 0, keybedY+0.012, zFront-0.01, W, 0.024, 0.020)
	// Crimson felt nameboard strip behind keys.
	keyW := W - cheekW*2.2
	mpnoAddBox(ms.felt, 0, keybedY+0.024, zKeyBack+0.012, keyW, 0.016, 0.018)
	// Open fallboard tucked vertically behind keys.
	mpnoAddBox(ms.body, 0, keybedY+H*0.12, zKeyBack-0.015, keyW+0.04, H*0.18, 0.028)

	// Full keyboard.
	mpnoAddKeyboard(ms.whiteKeys, ms.blackKeys, 0, keybedY+0.005, zKeyBack+0.02, keyW, keyProtrude-0.038, 0.024, cfg.octaves, true, false)

	// Angled music rack above fallboard.
	rackW := W * 0.56
	rackH := H * 0.22
	rackTilt := 0.26 // radians tilted back
	uR := mpnoVec3{1, 0, 0}
	vR := mpnoVec3{0, math.Cos(rackTilt), -math.Sin(rackTilt)}
	wR := mpnoVec3{0, math.Sin(rackTilt), math.Cos(rackTilt)}
	rackCenter := mpnoVec3{0, rimTop + rackH*0.42, zKeyBack - 0.10}
	mpnoAddOrientedBox(ms.body, rackCenter, uR, vR, wR, rackW, rackH, 0.014)
	mpnoAddBox(ms.brass, 0, rimTop+0.025, zKeyBack-0.045, rackW*1.02, 0.016, 0.035)

	// Hinged S-curved wing lid rotated around the straight -X bass spine.
	lidRad := cfg.lidAngle * math.Pi / 180.0
	pivotX := xLeft
	pivotY := rimTop
	cosA, sinA := math.Cos(lidRad), math.Sin(lidRad)
	lidXform := func(p, n mpnoVec3) (mpnoVec3, mpnoVec3) {
		dx := p.x - pivotX
		dy := p.y - pivotY
		rp := mpnoVec3{
			x: pivotX + dx*cosA - dy*sinA,
			y: pivotY + dx*sinA + dy*cosA,
			z: p.z,
		}
		rn := mpnoVec3{
			x: n.x*cosA - n.y*sinA,
			y: n.x*sinA + n.y*cosA,
			z: n.z,
		}
		return rp, rn
	}
	lidContour := mpnoGrandContour(xLeft-0.01, xRight+0.01, zKeyBack+0.01, zBack-0.01, 0, segs)
	mpnoAddExtrudedContour(ms.body, lidContour, rimTop, rimTop+lidThick, true, true, lidXform)

	// Brass barrel hinges along -X spine.
	for _, zFrac := range []float64{0.22, 0.52, 0.78} {
		hz := zBack + zFrac*(zKeyBack-zBack)
		mpnoAddCylinder(ms.brass,
			mpnoVec3{xLeft - 0.008, rimTop, hz - 0.035},
			mpnoVec3{xLeft - 0.008, rimTop, hz + 0.035},
			0.009, 0.009, 8, 0, false, true, true)
	}

	// Brass prop stick when lid is open.
	if cfg.lidAngle > 2.0 {
		propZ := zKeyBack - 0.24*L
		baseP := mpnoVec3{xRight - wallThick*1.6, rimCapY, propZ}
		// Compute underside contact point on raised lid.
		contactLocal := mpnoVec3{xRight - wallThick*2.2, rimTop, propZ}
		topP, _ := lidXform(contactLocal, mpnoVec3{0, 1, 0})
		mpnoAddCylinder(ms.brass, baseP, topP, 0.011, 0.009, 10, 0, false, true, true)
		// Brass prop cup at base.
		mpnoAddCylinder(ms.brass, mpnoVec3{baseP.x, baseP.y - 0.01, baseP.z}, mpnoVec3{baseP.x, baseP.y + 0.025, baseP.z}, 0.022, 0.018, 10, 0, false, true, true)
	}

	// 3 tapered caster legs grounded at Y = 0.
	legR := math.Min(W, L) * 0.038
	legSegs := segs
	if legSegs > 16 {
		legSegs = 16
	}
	mpnoAddCasterLeg(ms.body, ms.brass, xLeft+0.14*W, zKeyBack-0.06*L, rimBot, legR, legSegs, rng.Float64()*2*math.Pi)
	mpnoAddCasterLeg(ms.body, ms.brass, xRight-0.14*W, zKeyBack-0.06*L, rimBot, legR, legSegs, rng.Float64()*2*math.Pi)
	mpnoAddCasterLeg(ms.body, ms.brass, xLeft+0.30*W, zBack+0.20*L, rimBot, legR, legSegs, rng.Float64()*2*math.Pi)

	// 3-pedal brass lyre suspended under front-center keybed.
	lyreZ := zKeyBack - 0.06
	lyreBot := H * 0.09
	lyreW := W * 0.18
	mpnoAddBox(ms.body, 0, lyreBot+0.035, lyreZ, lyreW, 0.07, 0.09)
	mpnoAddBox(ms.body, 0, rimBot-0.02, lyreZ, lyreW*1.1, 0.04, 0.09)
	for _, sx := range []float64{-1, 1} {
		px := sx * lyreW * 0.36
		mpnoAddCylinder(ms.body, mpnoVec3{px, lyreBot + 0.07, lyreZ}, mpnoVec3{px, rimBot - 0.04, lyreZ}, 0.015, 0.018, 8, 0, false, true, true)
		// Rear diagonal brass stay rods.
		mpnoAddCylinder(ms.brass, mpnoVec3{px, lyreBot + 0.05, lyreZ - 0.03}, mpnoVec3{px * 1.6, rimBot, lyreZ - 0.38*L}, 0.008, 0.008, 8, 0, false, true, true)
	}
	// 3 brass pedals + internal vertical brass pushrods.
	for _, px := range []float64{-lyreW * 0.28, 0, lyreW * 0.28} {
		mpnoAddCylinder(ms.brass, mpnoVec3{px, lyreBot + 0.07, lyreZ}, mpnoVec3{px, rimBot - 0.04, lyreZ}, 0.0045, 0.0045, 6, 0, false, true, true)
		mpnoAddBox(ms.brass, px, lyreBot+0.028, lyreZ+0.085, 0.026, 0.014, 0.12)
	}

	// Matching tufted leather bench.
	if cfg.bench {
		benchW := W * 0.54
		benchD := 0.38
		benchH := H * 0.49
		benchZ := zFront + benchD*0.5 + 0.22
		mpnoAddTuftedBench(ms.body, ms.felt, ms.brass, 0, benchZ, benchW, benchD, benchH, rng)
	}
}

// mpnoBuildUpright constructs a Wild West saloon walnut upright piano with candle sconces,
// front panel molding, 88-key keyboard, brass pedals, and a round wooden swivel stool.
func mpnoBuildUpright(cfg mpnoNormalizedOpts, rng *mpnoRNG, ms *mpnoMeshes) {
	W, L, H := cfg.width, cfg.length, cfg.height
	segs := cfg.segments

	upperDepth := L * 0.56
	keyProtrude := L - upperDepth
	zBack := -L * 0.5
	zUpperFront := zBack + upperDepth
	zFront := L * 0.5

	// Grounded toe blocks + brass casters at Y = 0.
	casterH := 0.036
	baseH := H * 0.06
	for _, sx := range []float64{-1, 1} {
		cx := sx * (W*0.5 - 0.08)
		for _, cz := range []float64{zBack + 0.08, zFront - 0.09} {
			mpnoAddCylinder(ms.brass, mpnoVec3{cx, 0, cz}, mpnoVec3{cx, casterH, cz}, 0.018, 0.016, 10, 0, false, true, true)
		}
		// Side toe rail resting on casters.
		mpnoAddBox(ms.body, sx*(W*0.5-0.06), casterH+baseH*0.5, 0, 0.12, baseH, L*0.94)
	}

	// Main tall upright cabinet body (from casterH to H - lidThick).
	lidThick := 0.032
	cabTop := H - lidThick
	mpnoAddBox(ms.body, 0, 0.5*(casterH+cabTop), zBack+upperDepth*0.5, W, cabTop-casterH, upperDepth)

	// Stepped saloon crown cornice molding at top.
	mpnoAddBox(ms.body, 0, cabTop-0.035, zBack+upperDepth*0.5+0.015, W+0.05, 0.045, upperDepth+0.05)

	// Recessed decorative upper & lower front panel moldings.
	keybedY := H * 0.57
	upperMidY := 0.5 * (keybedY + 0.18 + cabTop - 0.06)
	upperPanelH := (cabTop - 0.06) - (keybedY + 0.18)
	for _, sx := range []float64{-0.30, 0.0, 0.30} {
		px := sx * W
		pw := W * 0.24
		// Raised molding frame strips.
		mpnoAddBox(ms.body, px, upperMidY+upperPanelH*0.42, zUpperFront+0.012, pw, 0.024, 0.024)
		mpnoAddBox(ms.body, px, upperMidY-upperPanelH*0.42, zUpperFront+0.012, pw, 0.024, 0.024)
		mpnoAddBox(ms.body, px-pw*0.46, upperMidY, zUpperFront+0.012, 0.024, upperPanelH*0.86, 0.024)
		mpnoAddBox(ms.body, px+pw*0.46, upperMidY, zUpperFront+0.012, 0.024, upperPanelH*0.86, 0.024)
	}
	// Lower front recessed knee panel frame.
	lowerMidY := 0.5 * (casterH + baseH + keybedY - 0.05)
	lowerH := (keybedY - 0.05) - (casterH + baseH)
	mpnoAddBox(ms.body, 0, lowerMidY+lowerH*0.42, zUpperFront+0.01, W*0.82, 0.022, 0.020)
	mpnoAddBox(ms.body, 0, lowerMidY-lowerH*0.42, zUpperFront+0.01, W*0.82, 0.022, 0.020)

	// Protruding keybed, cheek blocks, and front turned support trusses.
	mpnoAddBox(ms.body, 0, keybedY, zUpperFront+keyProtrude*0.5, W, 0.065, keyProtrude)
	cheekW := W * 0.055
	mpnoAddBox(ms.body, -W*0.5+cheekW*0.5, keybedY+0.075, zUpperFront+keyProtrude*0.5, cheekW, 0.11, keyProtrude)
	mpnoAddBox(ms.body, W*0.5-cheekW*0.5, keybedY+0.075, zUpperFront+keyProtrude*0.5, cheekW, 0.11, keyProtrude)
	mpnoAddBox(ms.body, 0, keybedY+0.042, zFront-0.01, W, 0.024, 0.020)
	// Front support legs under keybed down to toe rails.
	legSegs := segs
	if legSegs > 16 {
		legSegs = 16
	}
	for _, sx := range []float64{-1, 1} {
		lx := sx * (W*0.5 - 0.06)
		lz := zFront - 0.07
		mpnoAddLathe(ms.body, lx, lz, []mpnoProfilePt{
			{y: casterH + baseH, r: 0.036},
			{y: casterH + baseH + 0.08, r: 0.026},
			{y: keybedY - 0.18, r: 0.032},
			{y: keybedY - 0.09, r: 0.022},
			{y: keybedY - 0.03, r: 0.038},
		}, legSegs, true, true)
	}

	// Keyboard & crimson felt strip.
	keyW := W - cheekW*2.2
	mpnoAddBox(ms.felt, 0, keybedY+0.048, zUpperFront+0.012, keyW, 0.016, 0.018)
	mpnoAddKeyboard(ms.whiteKeys, ms.blackKeys, 0, keybedY+0.032, zUpperFront+0.018, keyW, keyProtrude-0.038, 0.024, cfg.octaves, true, false)

	// Music ledge above keys.
	mpnoAddBox(ms.body, 0, keybedY+0.16, zUpperFront+0.025, W*0.62, 0.020, 0.045)
	mpnoAddBox(ms.brass, 0, keybedY+0.172, zUpperFront+0.044, W*0.60, 0.008, 0.008)

	// Twin brass saloon candle sconces on upper front panel.
	sconceY := upperMidY + upperPanelH*0.05
	for _, sx := range []float64{-1, 1} {
		bx := sx * W * 0.39
		// Brass wall backplate.
		mpnoAddCylinder(ms.brass,
			mpnoVec3{bx, sconceY, zUpperFront},
			mpnoVec3{bx, sconceY, zUpperFront + 0.016},
			0.038, 0.034, 12, 0, false, true, true)
		// Curved swing arm out to saucer.
		cupX := bx + sx*0.035
		cupZ := zUpperFront + 0.125
		mpnoAddCylinder(ms.brass,
			mpnoVec3{bx, sconceY, zUpperFront + 0.012},
			mpnoVec3{cupX, sconceY - 0.025, cupZ},
			0.007, 0.006, 8, 0, false, true, true)
		// Drip saucer & candle cup.
		mpnoAddCylinder(ms.brass,
			mpnoVec3{cupX, sconceY - 0.028, cupZ},
			mpnoVec3{cupX, sconceY - 0.012, cupZ},
			0.012, 0.038, 12, 0, false, true, true)
		// Ivory wax candle pillar.
		candleH := 0.10 + (rng.Float64()-0.5)*0.02
		mpnoAddCylinder(ms.whiteKeys,
			mpnoVec3{cupX, sconceY - 0.012, cupZ},
			mpnoVec3{cupX, sconceY - 0.012 + candleH, cupZ},
			0.013, 0.012, 10, 0, false, true, true)
		// Brass wick/flame finial.
		mpnoAddCylinder(ms.brass,
			mpnoVec3{cupX, sconceY - 0.012 + candleH, cupZ},
			mpnoVec3{cupX, sconceY + 0.012 + candleH, cupZ},
			0.006, 0.001, 8, 0, false, true, true)
	}

	// Hinged top lid opening upward from rear hinge (-Z) + visible interior brass harp bar & felt hammers.
	mpnoAddBox(ms.brass, 0, cabTop-0.012, zBack+upperDepth*0.5, W*0.86, 0.018, upperDepth*0.62)
	mpnoAddBox(ms.felt, 0, cabTop-0.002, zBack+upperDepth*0.62, W*0.82, 0.012, 0.04)

	lidRad := cfg.lidAngle * math.Pi / 180.0
	pivotZ := zBack
	pivotY := cabTop
	cosA, sinA := math.Cos(lidRad), math.Sin(lidRad)
	uL := mpnoVec3{1, 0, 0}
	vL := mpnoVec3{0, cosA, sinA}
	wL := mpnoVec3{0, -sinA, cosA}
	// Lid center in local coords is (0, lidThick/2, upperDepth/2) from (0, pivotY, pivotZ).
	dLocalY := lidThick * 0.5
	dLocalZ := (upperDepth + 0.04) * 0.5
	lidCenter := mpnoVec3{
		x: 0,
		y: pivotY + dLocalY*cosA + dLocalZ*sinA,
		z: pivotZ - dLocalY*sinA + dLocalZ*cosA,
	}
	mpnoAddOrientedBox(ms.body, lidCenter, uL, vL, wL, W+0.05, lidThick, upperDepth+0.04)

	// Brass pedals at lower front kickplate.
	mpnoAddBox(ms.brass, 0, casterH+0.045, zUpperFront+0.006, 0.28, 0.06, 0.012)
	for _, px := range []float64{-0.08, 0.0, 0.08} {
		mpnoAddBox(ms.brass, px, casterH+0.042, zUpperFront+0.065, 0.028, 0.014, 0.11)
	}

	// Round wooden swivel stool with splayed legs and brass threaded spindle.
	if cfg.bench {
		stoolZ := zFront + 0.34 + (rng.Float64()-0.5)*0.02
		stoolH := H * 0.42
		seatR := 0.175
		// Central turned hub & threaded brass spindle.
		mpnoAddLathe(ms.body, 0, stoolZ, []mpnoProfilePt{
			{y: stoolH * 0.25, r: 0.042},
			{y: stoolH * 0.42, r: 0.056},
			{y: stoolH * 0.60, r: 0.044},
		}, legSegs, true, true)
		mpnoAddCylinder(ms.brass,
			mpnoVec3{0, stoolH * 0.58, stoolZ},
			mpnoVec3{0, stoolH - 0.045, stoolZ},
			0.018, 0.018, 12, 0, false, true, true)
		// 4 splayed legs grounded at Y = 0 with brass claw tips.
		baseRot := rng.Float64() * math.Pi * 0.5
		for i := 0; i < 4; i++ {
			a := baseRot + float64(i)*math.Pi*0.5
			ca, sa := math.Cos(a), math.Sin(a)
			// Vertical claw-foot pad resting flat at Y = 0.
			mpnoAddCylinder(ms.brass, mpnoVec3{ca * 0.20, 0.0, stoolZ + sa*0.20}, mpnoVec3{ca * 0.20, 0.016, stoolZ + sa*0.20}, 0.018, 0.016, 8, 0, false, true, true)
			foot := mpnoVec3{ca * 0.20, 0.014, stoolZ + sa*0.20}
			knee := mpnoVec3{ca * 0.16, stoolH * 0.14, stoolZ + sa*0.16}
			hub := mpnoVec3{ca * 0.04, stoolH * 0.40, stoolZ + sa*0.04}
			mpnoAddCylinder(ms.brass, foot, knee, 0.015, 0.018, 8, 0, false, true, true)
			mpnoAddCylinder(ms.body, knee, hub, 0.018, 0.024, 8, 0, false, true, true)
		}
		// Round wooden seat + crimson felt cushion pad.
		mpnoAddCylinder(ms.body, mpnoVec3{0, stoolH - 0.048, stoolZ}, mpnoVec3{0, stoolH - 0.014, stoolZ}, seatR*0.95, seatR, segs, 0, false, true, true)
		mpnoAddCylinder(ms.felt, mpnoVec3{0, stoolH - 0.014, stoolZ}, mpnoVec3{0, stoolH, stoolZ}, seatR*0.92, seatR*0.86, segs, 0, false, true, true)
	}
}

// mpnoHarpsichordContour builds the slender wing-shaped Baroque harpsichord contour.
func mpnoHarpsichordContour(xLeft, xRight, zFront, zBack, inset float64, curveSegs int) [][2]float64 {
	if curveSegs < 8 {
		curveSegs = 8
	}
	w := xRight - xLeft
	l := zFront - zBack

	pts := make([][2]float64, 0, curveSegs+6)
	// Straight long bass spine along -X.
	pts = append(pts, [2]float64{xLeft + inset, zFront - inset})
	pts = append(pts, [2]float64{xLeft + inset, zBack + inset})
	// Angled narrow tail end.
	tailRight := xLeft + 0.30*w - inset*0.5
	pts = append(pts, [2]float64{tailRight, zBack + 0.08*l + inset})

	// Sweeping Baroque S-curve bentside forward to treble cheek.
	p0 := [2]float64{tailRight, zBack + 0.08*l + inset}
	p1 := [2]float64{xLeft + 0.42*w - inset*0.5, zBack + 0.42*l}
	p2 := [2]float64{xRight - inset, zBack + 0.62*l}
	p3 := [2]float64{xRight - inset, zFront - 0.16*l}
	for i := 1; i <= curveSegs; i++ {
		t := float64(i) / float64(curveSegs)
		u := 1.0 - t
		px := u*u*u*p0[0] + 3*u*u*t*p1[0] + 3*u*t*t*p2[0] + t*t*t*p3[0]
		pz := u*u*u*p0[1] + 3*u*u*t*p1[1] + 3*u*t*t*p2[1] + t*t*t*p3[1]
		pts = append(pts, [2]float64{px, pz})
	}
	pts = append(pts, [2]float64{xRight - inset, zFront - inset})
	return pts
}

// mpnoBuildHarpsichord constructs an ornate Baroque painted-and-gilded wing-shaped harpsichord
// with dual-manual inverted keyboards on turned trestle legs.
func mpnoBuildHarpsichord(cfg mpnoNormalizedOpts, rng *mpnoRNG, ms *mpnoMeshes) {
	W, L, H := cfg.width, cfg.length, cfg.height
	segs := cfg.segments

	xLeft, xRight := -W*0.5, W*0.5
	keyProtrude := math.Min(0.28, L*0.15)
	zFront := L * 0.5
	zKeyBack := zFront - keyProtrude
	zBack := -L * 0.5

	caseBot := H * 0.72
	caseTop := H * 0.975
	lidThick := H * 0.025
	wallThick := W * 0.038

	outer := mpnoHarpsichordContour(xLeft, xRight, zKeyBack, zBack, 0, segs)
	inner := mpnoHarpsichordContour(xLeft, xRight, zKeyBack, zBack, wallThick, segs)

	// Painted Baroque wing body & gilded upper/lower molding bands.
	mpnoAddExtrudedContour(ms.body, outer, caseBot, caseTop, true, false, nil)
	bands := mpnoHarpsichordContour(xLeft, xRight, zKeyBack, zBack, -0.002, segs)
	mpnoAddExtrudedContour(ms.brass, bands, caseBot, caseBot+0.018, false, false, nil)
	mpnoAddExtrudedContour(ms.brass, bands, caseTop-0.018, caseTop, false, false, nil)

	// Soundboard floor, crimson felt jackrail & ornamental rosette, and brass string choir.
	sbY := caseBot + (caseTop-caseBot)*0.55
	mpnoAddExtrudedContour(ms.felt, inner, sbY-0.015, sbY, false, true, nil)
	// Decorative gilded rosette medallion on soundboard.
	mpnoAddCylinder(ms.brass,
		mpnoVec3{xLeft + 0.38*W, sbY, zBack + 0.55*L},
		mpnoVec3{xLeft + 0.38*W, sbY + 0.008, zBack + 0.55*L},
		W*0.10, W*0.095, segs, 0, false, false, true)
	// Gilded jackrail & wrestplank bridge.
	mpnoAddBox(ms.brass, 0, sbY+0.032, zKeyBack-0.14, W-wallThick*2.6, 0.022, 0.038)
	mpnoAddBox(ms.felt, 0, sbY+0.044, zKeyBack-0.14, W-wallThick*2.8, 0.008, 0.028)

	// Fine brass strings.
	for i := 0; i < 20; i++ {
		t := float64(i) / 19.0
		sx := xLeft + wallThick*2.0 + t*(W-wallThick*4.0)
		szBack := zBack + 0.09*L + t*0.58*L
		if szBack > zKeyBack-0.18 {
			szBack = zKeyBack - 0.18
		}
		mpnoAddCylinder(ms.brass,
			mpnoVec3{sx, sbY + 0.018, zKeyBack - 0.08},
			mpnoVec3{sx, sbY + 0.018, szBack},
			0.0018, 0.0018, 6, 0, false, true, true)
	}

	// Dual-manual inverted Baroque keyboards (ebony naturals, ivory sharps).
	cheekW := W * 0.055
	keyW := W - cheekW*2.2
	mpnoAddBox(ms.body, 0, caseBot+0.025, zKeyBack+keyProtrude*0.5, W, 0.05, keyProtrude)
	mpnoAddBox(ms.body, xLeft+cheekW*0.5, caseBot+0.11, zKeyBack+keyProtrude*0.5, cheekW, 0.18, keyProtrude)
	mpnoAddBox(ms.body, xRight-cheekW*0.5, caseBot+0.11, zKeyBack+keyProtrude*0.5, cheekW, 0.18, keyProtrude)
	// Gilded cheek moldings.
	mpnoAddBox(ms.brass, xLeft+cheekW*0.5, caseBot+0.20, zKeyBack+keyProtrude*0.5, cheekW*1.06, 0.012, keyProtrude*1.01)
	mpnoAddBox(ms.brass, xRight-cheekW*0.5, caseBot+0.20, zKeyBack+keyProtrude*0.5, cheekW*1.06, 0.012, keyProtrude*1.01)

	// Lower manual (protruding forward).
	lowerDepth := keyProtrude * 0.56
	mpnoAddKeyboard(ms.whiteKeys, ms.blackKeys, 0, caseBot+0.052, zFront-lowerDepth-0.015, keyW, lowerDepth, 0.020, cfg.octaves, false, true)
	// Upper manual (stepped higher and recessed).
	upperDepth := keyProtrude * 0.44
	mpnoAddBox(ms.body, 0, caseBot+0.082, zKeyBack+upperDepth*0.5, keyW+0.02, 0.024, upperDepth)
	mpnoAddKeyboard(ms.whiteKeys, ms.blackKeys, 0, caseBot+0.095, zKeyBack+0.01, keyW, upperDepth-0.01, 0.020, cfg.octaves, false, true)

	// Hinged wing lid rotated around -X bass spine.
	lidRad := cfg.lidAngle * math.Pi / 180.0
	pivotX, pivotY := xLeft, caseTop
	cosA, sinA := math.Cos(lidRad), math.Sin(lidRad)
	lidXform := func(p, n mpnoVec3) (mpnoVec3, mpnoVec3) {
		dx, dy := p.x-pivotX, p.y-pivotY
		return mpnoVec3{pivotX + dx*cosA - dy*sinA, pivotY + dx*sinA + dy*cosA, p.z},
			mpnoVec3{n.x*cosA - n.y*sinA, n.x*sinA + n.y*cosA, n.z}
	}
	lidContour := mpnoHarpsichordContour(xLeft-0.008, xRight+0.008, zKeyBack+0.008, zBack-0.008, 0, segs)
	mpnoAddExtrudedContour(ms.body, lidContour, caseTop, caseTop+lidThick, true, true, lidXform)
	// Brass strap hinges & prop stick.
	for _, zFrac := range []float64{0.20, 0.50, 0.80} {
		hz := zBack + zFrac*(zKeyBack-zBack)
		mpnoAddCylinder(ms.brass, mpnoVec3{xLeft - 0.006, caseTop, hz - 0.03}, mpnoVec3{xLeft - 0.006, caseTop, hz + 0.03}, 0.008, 0.008, 8, 0, false, true, true)
	}
	if cfg.lidAngle > 2.0 {
		propZ := zKeyBack - 0.25*L
		baseP := mpnoVec3{xRight - wallThick*1.6, caseTop - 0.01, propZ}
		topP, _ := lidXform(mpnoVec3{xRight - wallThick*2.0, caseTop, propZ}, mpnoVec3{0, 1, 0})
		mpnoAddCylinder(ms.brass, baseP, topP, 0.009, 0.008, 8, 0, false, true, true)
	}

	// Ornate turned Baroque trestle stand (4 lathed baluster legs grounded at Y=0 + stretcher rails).
	legSegs := segs
	if legSegs > 16 {
		legSegs = 16
	}
	legPos := [][2]float64{
		{xLeft + 0.14*W, zKeyBack - 0.04*L},
		{xRight - 0.14*W, zKeyBack - 0.04*L},
		{xLeft + 0.14*W, zBack + 0.24*L},
		{xLeft + 0.42*W, zBack + 0.34*L},
	}
	for _, lp := range legPos {
		mpnoAddLathe(ms.body, lp[0], lp[1], []mpnoProfilePt{
			{y: 0.0, r: 0.022},
			{y: caseBot * 0.06, r: 0.032},
			{y: caseBot * 0.18, r: 0.020},
			{y: caseBot * 0.42, r: 0.034},
			{y: caseBot * 0.68, r: 0.022},
			{y: caseBot * 0.86, r: 0.036},
			{y: caseBot, r: 0.032},
		}, legSegs, true, true)
		// Gilded baluster accent ring.
		mpnoAddCylinder(ms.brass,
			mpnoVec3{lp[0], caseBot * 0.40, lp[1]},
			mpnoVec3{lp[0], caseBot * 0.45, lp[1]},
			0.037, 0.037, legSegs, 0, false, true, true)
	}
	// Stretcher rails connecting trestle legs.
	stretcherY := caseBot * 0.22
	mpnoAddCylinder(ms.body, mpnoVec3{legPos[0][0], stretcherY, legPos[0][1]}, mpnoVec3{legPos[1][0], stretcherY, legPos[1][1]}, 0.016, 0.016, 8, 0, false, true, true)
	mpnoAddCylinder(ms.body, mpnoVec3{legPos[0][0], stretcherY, legPos[0][1]}, mpnoVec3{legPos[2][0], stretcherY, legPos[2][1]}, 0.016, 0.016, 8, 0, false, true, true)
	mpnoAddCylinder(ms.body, mpnoVec3{legPos[1][0], stretcherY, legPos[1][1]}, mpnoVec3{legPos[3][0], stretcherY, legPos[3][1]}, 0.016, 0.016, 8, 0, false, true, true)
	mpnoAddCylinder(ms.body, mpnoVec3{legPos[2][0], stretcherY, legPos[2][1]}, mpnoVec3{legPos[3][0], stretcherY, legPos[3][1]}, 0.016, 0.016, 8, 0, false, true, true)

	if cfg.bench {
		mpnoAddTuftedBench(ms.body, ms.felt, ms.brass, 0, zFront+0.38, W*0.72, 0.34, H*0.52, rng)
	}
}

// mpnoBuildElectric constructs a vintage 1970s Rhodes-style Tolex-wrapped stage electric piano
// with rounded fiberglass top lid, chrome telescoping legs, cross-braces, and sustain pedal rod.
func mpnoBuildElectric(cfg mpnoNormalizedOpts, rng *mpnoRNG, ms *mpnoMeshes) {
	W, L, H := cfg.width, cfg.length, cfg.height
	segs := cfg.segments

	caseBot := H * 0.72
	caseH := H * 0.14
	caseTop := caseBot + caseH
	lidH := H - caseTop
	if lidH < 0.06 {
		lidH = 0.06
	}

	// Tolex-wrapped lower harp case.
	mpnoAddBox(ms.body, 0, caseBot+caseH*0.5, 0, W, caseH, L)

	// Chrome corner protectors (8 corners of lower case).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mpnoAddBox(ms.brass, sx*(W*0.5-0.012), caseBot+caseH*0.5, sz*(L*0.5-0.012), 0.036, caseH*1.04, 0.036)
		}
	}

	// Recessed keyboard bed + brushed metal front nameplate rail & volume/tone knobs.
	keyW := W * 0.88
	keyDepth := L * 0.34
	zKeyFront := L*0.5 - 0.02
	zKeyBack := zKeyFront - keyDepth
	mpnoAddBox(ms.felt, 0, caseTop+0.010, zKeyBack-0.01, keyW, 0.014, 0.018)
	mpnoAddKeyboard(ms.whiteKeys, ms.blackKeys, 0, caseTop-0.008, zKeyBack, keyW, keyDepth, 0.022, cfg.octaves, false, false)

	// Brushed aluminum nameplate panel & twin rotary knobs above keyboard.
	panelY := caseTop + 0.038
	panelZ := zKeyBack - 0.022
	mpnoAddBox(ms.brass, 0, panelY, panelZ, W*0.92, 0.048, 0.014)
	for _, kx := range []float64{-W * 0.38, -W * 0.32} {
		mpnoAddCylinder(ms.body, mpnoVec3{kx, panelY, panelZ + 0.007}, mpnoVec3{kx, panelY, panelZ + 0.028}, 0.014, 0.012, 12, rng.Float64()*2*math.Pi, false, false, true)
		mpnoAddCylinder(ms.brass, mpnoVec3{kx, panelY, panelZ + 0.028}, mpnoVec3{kx, panelY, panelZ + 0.032}, 0.010, 0.010, 12, 0, false, false, true)
	}

	// Internal chrome tone-bars visible when lid is tilted back.
	toneY := caseTop + 0.022
	for i := 0; i < 14; i++ {
		tx := -W*0.40 + float64(i)/13.0*W*0.80
		mpnoAddBox(ms.brass, tx, toneY, -L*0.18, 0.024, 0.012, L*0.36)
	}

	// Iconic rounded fiberglass top lid covering the rear harp section (tilts back with lidAngle).
	lidDepth := L * 0.62
	lidZBack := -L * 0.5
	lidRad := math.Min(cfg.lidAngle, 45.0) * math.Pi / 180.0
	cosA, sinA := math.Cos(lidRad), math.Sin(lidRad)
	pivotZ := lidZBack
	pivotY := caseTop

	// Build rounded dome profile in (Y, Z) extruded along X (-W/2 .. +W/2).
	arcSegs := segs / 2
	if arcSegs < 6 {
		arcSegs = 6
	}
	prof := make([][2]float64, 0, arcSegs+3)
	prof = append(prof, [2]float64{0, 0})
	for i := 0; i <= arcSegs; i++ {
		t := float64(i) / float64(arcSegs)
		// Smooth rounded hood from rear (z=0) to front (z=lidDepth).
		lz := t * lidDepth
		ly := lidH * math.Pow(math.Sin(t*math.Pi), 0.45)
		if ly < 0.015 {
			ly = 0.015
		}
		prof = append(prof, [2]float64{ly, lz})
	}
	prof = append(prof, [2]float64{0, lidDepth})

	// Emit extruded dome along X from -W*0.49 to +W*0.49.
	x0, x1 := -W*0.49, W*0.49
	xformYZ := func(ly, lz float64) (float64, float64) {
		ry := pivotY + ly*cosA + lz*sinA
		rz := pivotZ - ly*sinA + lz*cosA
		return ry, rz
	}
	for i := 0; i < len(prof)-1; i++ {
		yA, zA := prof[i][0], prof[i][1]
		yB, zB := prof[i+1][0], prof[i+1][1]
		dy, dz := yB-yA, zB-zA
		if math.Hypot(dy, dz) < 1e-8 {
			continue
		}
		// Outward normal in local (Y, Z) is (dz, -dy).
		nyL, nzL := dz, -dy
		ny := nyL*cosA + nzL*sinA
		nz := -nyL*sinA + nzL*cosA

		ryA, rzA := xformYZ(yA, zA)
		ryB, rzB := xformYZ(yB, zB)
		u0 := float64(i) / float64(len(prof)-1)
		u1 := float64(i+1) / float64(len(prof)-1)

		va := ms.body.AddVertex(x0, ryA, rzA, 0, ny, nz, 0, u0)
		vb := ms.body.AddVertex(x1, ryA, rzA, 0, ny, nz, 1, u0)
		vc := ms.body.AddVertex(x1, ryB, rzB, 0, ny, nz, 1, u1)
		vd := ms.body.AddVertex(x0, ryB, rzB, 0, ny, nz, 0, u1)
		ms.body.AddTri(va, vc, vb)
		ms.body.AddTri(va, vd, vc)
	}
	// End caps at x0 (-X) and x1 (+X).
	cyC, czC := xformYZ(lidH*0.35, lidDepth*0.5)
	cLeft := ms.body.AddVertex(x0, cyC, czC, -1, 0, 0, 0.5, 0.5)
	cRight := ms.body.AddVertex(x1, cyC, czC, 1, 0, 0, 0.5, 0.5)
	for i := 0; i < len(prof)-1; i++ {
		ryA, rzA := xformYZ(prof[i][0], prof[i][1])
		ryB, rzB := xformYZ(prof[i+1][0], prof[i+1][1])
		lA := ms.body.AddVertex(x0, ryA, rzA, -1, 0, 0, 0, 0)
		lB := ms.body.AddVertex(x0, ryB, rzB, -1, 0, 0, 1, 0)
		ms.body.AddTri(cLeft, lB, lA)

		rA := ms.body.AddVertex(x1, ryA, rzA, 1, 0, 0, 0, 0)
		rB := ms.body.AddVertex(x1, ryB, rzB, 1, 0, 0, 1, 0)
		ms.body.AddTri(cRight, rA, rB)
	}

	// 4 splayed chrome telescoping legs grounded at Y = 0 + rear X-brace rods.
	legSegs := segs
	if legSegs > 16 {
		legSegs = 16
	}
	topPts := make([]mpnoVec3, 0, 4)
	botPts := make([]mpnoVec3, 0, 4)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			tp := mpnoVec3{sx * (W*0.5 - 0.08), caseBot, sz * (L*0.5 - 0.08)}
			bp := mpnoVec3{sx * (W*0.5 + 0.04), 0.012, sz * (L*0.5 + 0.03)}
			mid := mpnoAdd(mpnoScale(tp, 0.55), mpnoScale(bp, 0.45))
			// Upper chrome tube, telescoping collar, lower tube, and flat-bottomed rubber foot at Y = 0.
			mpnoAddCylinder(ms.brass, mid, tp, 0.017, 0.018, legSegs, 0, false, true, true)
			mpnoAddCylinder(ms.brass, bp, mid, 0.013, 0.014, legSegs, 0, false, true, true)
			mpnoAddCylinder(ms.body, mpnoVec3{bp.x, 0.0, bp.z}, mpnoVec3{bp.x, 0.036, bp.z}, 0.019, 0.016, legSegs, 0, false, true, true)
			topPts = append(topPts, tp)
			botPts = append(botPts, bp)
		}
	}
	// Rear chrome cross-braces for stage stability.
	mpnoAddCylinder(ms.brass,
		mpnoAdd(mpnoScale(topPts[0], 0.35), mpnoScale(botPts[0], 0.65)),
		mpnoVec3{0, caseBot, -L*0.5 + 0.10},
		0.006, 0.006, 8, 0, false, true, true)
	mpnoAddCylinder(ms.brass,
		mpnoAdd(mpnoScale(topPts[2], 0.35), mpnoScale(botPts[2], 0.65)),
		mpnoVec3{0, caseBot, -L*0.5 + 0.10},
		0.006, 0.006, 8, 0, false, true, true)

	// Central vertical chrome sustain pedal rod + floor pedal box grounded at Y = 0.
	pedalZ := 0.02
	mpnoAddCylinder(ms.brass, mpnoVec3{0, 0.035, pedalZ}, mpnoVec3{0, caseBot, pedalZ}, 0.008, 0.009, 10, 0, false, true, true)
	mpnoAddBox(ms.body, 0, 0.020, pedalZ, 0.11, 0.040, 0.18)
	mpnoAddBox(ms.brass, 0, 0.034, pedalZ+0.09, 0.044, 0.014, 0.11)

	if cfg.bench {
		mpnoAddTuftedBench(ms.body, ms.felt, ms.brass, 0, L*0.5+0.36, W*0.46, 0.34, H*0.56, rng)
	}
}

// mpnoBuildSynth constructs a modern studio synthesizer workstation keyboard with
// pitch/mod wheels, glowing emissive LCD display, rotary knobs, and steel X-frame stand.
func mpnoBuildSynth(cfg mpnoNormalizedOpts, rng *mpnoRNG, ms *mpnoMeshes) {
	W, L, H := cfg.width, cfg.length, cfg.height
	segs := cfg.segments

	standTop := H * 0.84
	bodyH := H - standTop
	if bodyH < 0.07 {
		bodyH = 0.07
	}

	// Sleek workstation chassis + beveled end-cheeks.
	mpnoAddBox(ms.body, 0, standTop+bodyH*0.42, 0, W*0.96, bodyH*0.84, L)
	mpnoAddBox(ms.body, -W*0.49, standTop+bodyH*0.50, 0, W*0.04, bodyH, L*1.02)
	mpnoAddBox(ms.body, W*0.49, standTop+bodyH*0.50, 0, W*0.04, bodyH, L*1.02)

	// Keyboard recessed into front half (shifted slightly right to leave room for pitch/mod wheels).
	wheelZoneW := W * 0.11
	keyW := W*0.92 - wheelZoneW
	keyX := wheelZoneW * 0.45
	keyDepth := L * 0.42
	zKeyBack := L*0.5 - keyDepth - 0.015
	mpnoAddKeyboard(ms.whiteKeys, ms.blackKeys, keyX, standTop+bodyH*0.72, zKeyBack, keyW, keyDepth, 0.020, cfg.octaves, false, false)

	// Pitch-bend and modulation wheels on left cheek.
	wheelZ := zKeyBack + keyDepth*0.45
	wheelY := standTop + bodyH*0.84
	for i, wx := range []float64{-W * 0.43, -W * 0.39} {
		mpnoAddBox(ms.brass, wx, wheelY-0.004, wheelZ, 0.022, 0.010, 0.068)
		mpnoAddCylinder(ms.blackKeys,
			mpnoVec3{wx - 0.008, wheelY, wheelZ},
			mpnoVec3{wx + 0.008, wheelY, wheelZ},
			0.022, 0.022, 12, float64(i)*0.2, false, true, true)
	}

	// Slightly raised rear control console.
	ctrlY := standTop + bodyH*0.86
	ctrlZ := -L * 0.22
	mpnoAddBox(ms.body, 0, ctrlY, ctrlZ, W*0.92, bodyH*0.24, L*0.46)

	// Glowing emissive LCD display centered on control console.
	lcdTop := ctrlY + bodyH*0.125
	mpnoAddBox(ms.brass, 0, lcdTop+0.002, ctrlZ, W*0.18, 0.006, L*0.24)
	mpnoAddBox(ms.felt, 0, lcdTop+0.005, ctrlZ, W*0.165, 0.004, L*0.21)

	// Illuminated velocity trigger pads (right of LCD) using emissive felt material.
	for row := 0; row < 2; row++ {
		for col := 0; col < 4; col++ {
			px := W*0.16 + float64(col)*0.044
			pz := ctrlZ - 0.025 + float64(row)*0.046
			mpnoAddBox(ms.felt, px, lcdTop+0.006, pz, 0.032, 0.010, 0.032)
		}
	}

	// Rotary encoder knobs (left of LCD) + linear faders.
	knobSegs := segs
	if knobSegs > 12 {
		knobSegs = 12
	}
	for row := 0; row < 2; row++ {
		for col := 0; col < 4; col++ {
			kx := -W*0.34 + float64(col)*0.052
			kz := ctrlZ - 0.032 + float64(row)*0.056
			mpnoAddCylinder(ms.brass,
				mpnoVec3{kx, lcdTop, kz},
				mpnoVec3{kx, lcdTop + 0.020, kz},
				0.012, 0.010, knobSegs, rng.Float64()*2*math.Pi, false, false, true)
		}
	}
	// Linear fader tracks & caps on far right.
	for i := 0; i < 4; i++ {
		fx := W*0.36 + float64(i)*0.026
		mpnoAddBox(ms.blackKeys, fx, lcdTop+0.002, ctrlZ, 0.005, 0.004, 0.085)
		pos := (rng.Float64() - 0.5) * 0.06
		mpnoAddBox(ms.brass, fx, lcdTop+0.012, ctrlZ+pos, 0.016, 0.014, 0.014)
	}

	// Heavy-duty steel X-frame stand grounded at Y = 0.
	tubeR := 0.017
	standHalfW := W * 0.34
	footHalfW := W * 0.38
	footHalfD := L * 0.56
	topHalfD := L * 0.42
	hubY := standTop * 0.50

	// Two crossed X-frames at front/back Z? Real keyboard X-stands cross in the XY plane!
	// Left-top to right-bottom and right-top to left-bottom, doubled slightly in Z or single central X with horizontal top/bottom spreader bars.
	mpnoAddCylinder(ms.brass, mpnoVec3{-standHalfW, standTop, 0}, mpnoVec3{footHalfW, tubeR, 0}, tubeR, tubeR, 12, 0, false, true, true)
	mpnoAddCylinder(ms.brass, mpnoVec3{standHalfW, standTop, 0}, mpnoVec3{-footHalfW, tubeR, 0}, tubeR, tubeR, 12, 0, false, true, true)
	// Central locking clutch hub disc.
	mpnoAddCylinder(ms.body, mpnoVec3{0, hubY, -0.028}, mpnoVec3{0, hubY, 0.028}, 0.042, 0.042, 16, 0, false, true, true)

	// Top horizontal keyboard support arms (left & right) + bottom floor stabilizer bars grounded at Y = 0.
	for _, sx := range []float64{-1, 1} {
		// Top support bar running front-to-back under chassis.
		mpnoAddCylinder(ms.brass,
			mpnoVec3{sx * standHalfW, standTop - tubeR*0.6, -topHalfD},
			mpnoVec3{sx * standHalfW, standTop - tubeR*0.6, topHalfD},
			tubeR*0.95, tubeR*0.95, 10, 0, false, true, true)
		// Bottom floor stabilizer foot bar touching Y = 0.
		mpnoAddCylinder(ms.brass,
			mpnoVec3{sx * footHalfW, tubeR, -footHalfD},
			mpnoVec3{sx * footHalfW, tubeR, footHalfD},
			tubeR, tubeR, 10, 0, false, true, true)
		// Rubber end-cap feet at Y = 0.
		for _, sz := range []float64{-1, 1} {
			mpnoAddCylinder(ms.body,
				mpnoVec3{sx * footHalfW, 0, sz * footHalfD},
				mpnoVec3{sx * footHalfW, tubeR * 2.0, sz * footHalfD},
				tubeR*1.15, tubeR*1.15, 10, 0, false, true, true)
		}
	}

	if cfg.bench {
		mpnoAddTuftedBench(ms.body, ms.felt, ms.brass, 0, L*0.5+0.36, W*0.42, 0.30, H*0.56, rng)
	}
}

func mpnoNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mpnoRNG struct {
	state uint64
}

func mpnoNewRNG(seed int64) *mpnoRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpnoRNG{state: s}
}

func (r *mpnoRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpnoRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mpnoCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpnoCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpnoCleanZero(v[0]), mpnoCleanZero(v[1]), mpnoCleanZero(v[2])}
}

func mpnoIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpnoParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mpnoSRGBToLinear(float64(r) / 255.0),
		mpnoSRGBToLinear(float64(g) / 255.0),
		mpnoSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mpnoSRGBToLinear(c float64) float64 {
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

func mpnoWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpiano-*.tmp")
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
