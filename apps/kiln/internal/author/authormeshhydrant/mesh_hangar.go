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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mhngDefaultPreset   = "arched"
	mhngDefaultLength   = 24.0
	mhngDefaultWidth    = 20.0
	mhngDefaultHeight   = 9.5
	mhngDefaultDoorOpen = 0.55
	mhngDefaultRibs     = 6
	mhngDefaultSegments = 16
	mhngDefaultSeed     = int64(1)

	mhngMinRibs     = 3
	mhngMaxRibs     = 16
	mhngMinSegments = 6
	mhngMaxSegments = 48
)

// MeshHangarOptions configures BuildMeshHangar and WriteMeshHangarGLB.
type MeshHangarOptions struct {
	Preset     string
	Length     float64
	Width      float64
	Height     float64
	DoorOpen   float64
	Ribs       int
	Segments   int
	Seed       int64
	ShellColor string
	DoorColor  string
	FloorColor string
	TrimColor  string
	LightColor string
}

// DefaultMeshHangarOptions returns the default procedural aircraft hangar generator options.
func DefaultMeshHangarOptions() MeshHangarOptions {
	return MeshHangarOptions{
		Preset:   mhngDefaultPreset,
		Length:   mhngDefaultLength,
		Width:    mhngDefaultWidth,
		Height:   mhngDefaultHeight,
		DoorOpen: mhngDefaultDoorOpen,
		Ribs:     mhngDefaultRibs,
		Segments: mhngDefaultSegments,
		Seed:     mhngDefaultSeed,
	}
}

// MeshHangarReport summarizes a BuildMeshHangar or WriteMeshHangarGLB run.
type MeshHangarReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	Height     float64    `json:"height"`
	DoorOpen   float64    `json:"doorOpen"`
	Ribs       int        `json:"ribs"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	ShellColor string     `json:"shellColor"`
	DoorColor  string     `json:"doorColor"`
	FloorColor string     `json:"floorColor"`
	TrimColor  string     `json:"trimColor"`
	LightColor string     `json:"lightColor"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mhngPalette struct {
	shell string
	door  string
	floor string
	trim  string
	light string
}

func mhngDefaultPalette(preset string) mhngPalette {
	switch preset {
	case "military":
		return mhngPalette{
			shell: "#6a7064",
			door:  "#3c4240",
			floor: "#5a5c58",
			trim:  "#50584a",
			light: "#ffb838",
		}
	case "commercial":
		return mhngPalette{
			shell: "#cfd6dc",
			door:  "#4a5868",
			floor: "#64686d",
			trim:  "#2f455c",
			light: "#d8eeff",
		}
	case "starship":
		return mhngPalette{
			shell: "#323a46",
			door:  "#252c36",
			floor: "#3c424c",
			trim:  "#5b6778",
			light: "#33e6ff",
		}
	case "vintage":
		return mhngPalette{
			shell: "#7a7d76",
			door:  "#7c3428",
			floor: "#6b665d",
			trim:  "#e8dcc0",
			light: "#ffcf7a",
		}
	default: // arched
		return mhngPalette{
			shell: "#9aa4ad",
			door:  "#44515e",
			floor: "#5e6266",
			trim:  "#d8a428",
			light: "#ffe09a",
		}
	}
}

type mhngNormalizedOpts struct {
	preset        string
	length        float64
	width         float64
	height        float64
	doorOpen      float64
	ribs          int
	segments      int
	seed          int64
	shellColorHex string
	shellColor    [3]float64
	doorColorHex  string
	doorColor     [3]float64
	floorColorHex string
	floorColor    [3]float64
	trimColorHex  string
	trimColor     [3]float64
	lightColorHex string
	lightColor    [3]float64
}

func mhngNormalizeOptions(opts MeshHangarOptions) (mhngNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mhngDefaultPreset
	}
	switch preset {
	case "arched", "military", "commercial", "starship", "vintage":
	default:
		return mhngNormalizedOpts{}, fmt.Errorf("gen mesh hangar: unsupported preset %q (want arched, military, commercial, starship, or vintage)", opts.Preset)
	}

	if !mhngIsFinite(opts.Length) || opts.Length <= 0 {
		return mhngNormalizedOpts{}, fmt.Errorf("gen mesh hangar: length must be finite and > 0, got %v", opts.Length)
	}
	if !mhngIsFinite(opts.Width) || opts.Width <= 0 {
		return mhngNormalizedOpts{}, fmt.Errorf("gen mesh hangar: width must be finite and > 0, got %v", opts.Width)
	}
	if !mhngIsFinite(opts.Height) || opts.Height <= 0 {
		return mhngNormalizedOpts{}, fmt.Errorf("gen mesh hangar: height must be finite and > 0, got %v", opts.Height)
	}
	if !mhngIsFinite(opts.DoorOpen) || opts.DoorOpen < 0 || opts.DoorOpen > 1 {
		return mhngNormalizedOpts{}, fmt.Errorf("gen mesh hangar: door-open must be finite and in [0, 1], got %v", opts.DoorOpen)
	}
	if opts.Ribs < mhngMinRibs || opts.Ribs > mhngMaxRibs {
		return mhngNormalizedOpts{}, fmt.Errorf("gen mesh hangar: ribs must be in [%d, %d], got %d", mhngMinRibs, mhngMaxRibs, opts.Ribs)
	}
	if opts.Segments < mhngMinSegments || opts.Segments > mhngMaxSegments {
		return mhngNormalizedOpts{}, fmt.Errorf("gen mesh hangar: segments must be in [%d, %d], got %d", mhngMinSegments, mhngMaxSegments, opts.Segments)
	}

	pal := mhngDefaultPalette(preset)
	resolveColor := func(flagName, raw, fallback string) ([3]float64, string, error) {
		val := strings.TrimSpace(raw)
		if val == "" {
			val = fallback
		}
		lin, canon, err := mhngParseHexRGBLinear(val)
		if err != nil {
			return [3]float64{}, "", diag.Usagef("-%s: %v", flagName, err)
		}
		return lin, canon, nil
	}

	shellLin, shellHex, err := resolveColor("shell-color", opts.ShellColor, pal.shell)
	if err != nil {
		return mhngNormalizedOpts{}, err
	}
	doorLin, doorHex, err := resolveColor("door-color", opts.DoorColor, pal.door)
	if err != nil {
		return mhngNormalizedOpts{}, err
	}
	floorLin, floorHex, err := resolveColor("floor-color", opts.FloorColor, pal.floor)
	if err != nil {
		return mhngNormalizedOpts{}, err
	}
	trimLin, trimHex, err := resolveColor("trim-color", opts.TrimColor, pal.trim)
	if err != nil {
		return mhngNormalizedOpts{}, err
	}
	lightLin, lightHex, err := resolveColor("light-color", opts.LightColor, pal.light)
	if err != nil {
		return mhngNormalizedOpts{}, err
	}

	return mhngNormalizedOpts{
		preset:        preset,
		length:        opts.Length,
		width:         opts.Width,
		height:        opts.Height,
		doorOpen:      opts.DoorOpen,
		ribs:          opts.Ribs,
		segments:      opts.Segments,
		seed:          opts.Seed,
		shellColorHex: shellHex,
		shellColor:    shellLin,
		doorColorHex:  doorHex,
		doorColor:     doorLin,
		floorColorHex: floorHex,
		floorColor:    floorLin,
		trimColorHex:  trimHex,
		trimColor:     trimLin,
		lightColorHex: lightHex,
		lightColor:    lightLin,
	}, nil
}

type mhngBuckets struct {
	shell *mhngSubmesh
	door  *mhngSubmesh
	floor *mhngSubmesh
	trim  *mhngSubmesh
	light *mhngSubmesh
}

// BuildMeshHangar constructs a deterministic multi-material procedural hangar building model.
func BuildMeshHangar(opts MeshHangarOptions) (*scenemodel.Built, MeshHangarReport, error) {
	cfg, err := mhngNormalizeOptions(opts)
	if err != nil {
		return nil, MeshHangarReport{}, err
	}

	b := &mhngBuckets{
		shell: &mhngSubmesh{},
		door:  &mhngSubmesh{},
		floor: &mhngSubmesh{},
		trim:  &mhngSubmesh{},
		light: &mhngSubmesh{},
	}
	rng := mhngNewRNG(cfg.seed)

	switch cfg.preset {
	case "arched":
		mhngBuildArched(cfg, rng, b)
	case "military":
		mhngBuildMilitary(cfg, rng, b)
	case "commercial":
		mhngBuildCommercial(cfg, rng, b)
	case "starship":
		mhngBuildStarship(cfg, rng, b)
	case "vintage":
		mhngBuildVintage(cfg, rng, b)
	}

	mats := mhngBuildMaterials(cfg)
	submeshes := []*mhngSubmesh{b.shell, b.door, b.floor, b.trim, b.light}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	for i, sm := range submeshes {
		if len(sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[i],
		})
	}
	if len(parts) == 0 {
		return nil, MeshHangarReport{}, fmt.Errorf("gen mesh hangar: preset %q produced empty geometry", cfg.preset)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hangar")
	if err := root.AddChild(node); err != nil {
		return nil, MeshHangarReport{}, fmt.Errorf("gen mesh hangar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hangar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hangar",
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

	rep := MeshHangarReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Width:      cfg.width,
		Height:     cfg.height,
		DoorOpen:   cfg.doorOpen,
		Ribs:       cfg.ribs,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		ShellColor: cfg.shellColorHex,
		DoorColor:  cfg.doorColorHex,
		FloorColor: cfg.floorColorHex,
		TrimColor:  cfg.trimColorHex,
		LightColor: cfg.lightColorHex,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mhngCleanVec3(bMin),
		BoundsMax:  mhngCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshHangarGLB generates a procedural hangar building and writes it atomically to outPath.
func WriteMeshHangarGLB(outPath string, opts MeshHangarOptions) (MeshHangarReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHangarReport{}, errors.New("gen mesh hangar: output path is required")
	}

	built, rep, err := BuildMeshHangar(opts)
	if err != nil {
		return MeshHangarReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHangarReport{}, fmt.Errorf("gen mesh hangar: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHangarReport{}, fmt.Errorf("gen mesh hangar: mkdir: %w", err)
	}
	if err := mhngWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHangarReport{}, fmt.Errorf("gen mesh hangar: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mhngBuildMaterials(cfg mhngNormalizedOpts) [5]scenemodel.Material {
	shellMetal, shellRough := float32(0.62), float32(0.46)
	doorMetal, doorRough := float32(0.55), float32(0.48)
	floorMetal, floorRough := float32(0.04), float32(0.90)
	trimMetal, trimRough := float32(0.35), float32(0.52)
	emissiveGain := float64(1.8)

	switch cfg.preset {
	case "military":
		shellMetal, shellRough = 0.05, 0.90
		doorMetal, doorRough = 0.72, 0.44
		trimMetal, trimRough = 0.10, 0.84
		emissiveGain = 2.0
	case "commercial":
		shellMetal, shellRough = 0.45, 0.40
		doorMetal, doorRough = 0.58, 0.42
		trimMetal, trimRough = 0.50, 0.44
		emissiveGain = 1.6
	case "starship":
		shellMetal, shellRough = 0.78, 0.34
		doorMetal, doorRough = 0.84, 0.30
		floorMetal, floorRough = 0.38, 0.56
		trimMetal, trimRough = 0.72, 0.38
		emissiveGain = 2.6
	case "vintage":
		shellMetal, shellRough = 0.48, 0.64
		doorMetal, doorRough = 0.08, 0.78
		floorMetal, floorRough = 0.02, 0.94
		trimMetal, trimRough = 0.06, 0.74
		emissiveGain = 1.7
	}

	return [5]scenemodel.Material{
		{
			Name: "hangar_shell",
			BaseColor: math3d.Vec4{
				X: float32(cfg.shellColor[0]),
				Y: float32(cfg.shellColor[1]),
				Z: float32(cfg.shellColor[2]),
				W: 1,
			},
			Metallic:  shellMetal,
			Roughness: shellRough,
		},
		{
			Name: "hangar_door",
			BaseColor: math3d.Vec4{
				X: float32(cfg.doorColor[0]),
				Y: float32(cfg.doorColor[1]),
				Z: float32(cfg.doorColor[2]),
				W: 1,
			},
			Metallic:  doorMetal,
			Roughness: doorRough,
		},
		{
			Name: "hangar_floor",
			BaseColor: math3d.Vec4{
				X: float32(cfg.floorColor[0]),
				Y: float32(cfg.floorColor[1]),
				Z: float32(cfg.floorColor[2]),
				W: 1,
			},
			Metallic:  floorMetal,
			Roughness: floorRough,
		},
		{
			Name: "hangar_trim",
			BaseColor: math3d.Vec4{
				X: float32(cfg.trimColor[0]),
				Y: float32(cfg.trimColor[1]),
				Z: float32(cfg.trimColor[2]),
				W: 1,
			},
			Metallic:  trimMetal,
			Roughness: trimRough,
		},
		{
			Name: "hangar_light",
			BaseColor: math3d.Vec4{
				X: float32(cfg.lightColor[0]),
				Y: float32(cfg.lightColor[1]),
				Z: float32(cfg.lightColor[2]),
				W: 1,
			},
			Metallic:  0.05,
			Roughness: 0.18,
			Emissive: math3d.Vec3{
				X: float32(cfg.lightColor[0] * emissiveGain),
				Y: float32(cfg.lightColor[1] * emissiveGain),
				Z: float32(cfg.lightColor[2] * emissiveGain),
			},
		},
	}
}

// -----------------------------------------------------------------------------
// Geometry primitives
// -----------------------------------------------------------------------------

type mhngVec3 struct {
	x, y, z float64
}

func mhngAdd(a, b mhngVec3) mhngVec3 { return mhngVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mhngSub(a, b mhngVec3) mhngVec3 { return mhngVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mhngScale(a mhngVec3, s float64) mhngVec3 { return mhngVec3{a.x * s, a.y * s, a.z * s} }

func mhngDot(a, b mhngVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mhngCross(a, b mhngVec3) mhngVec3 {
	return mhngVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mhngUnit(a mhngVec3) mhngVec3 {
	nx, ny, nz := mhngNormalize3(a.x, a.y, a.z)
	return mhngVec3{nx, ny, nz}
}

func mhngOrthoBasis(axis mhngVec3) (mhngVec3, mhngVec3, mhngVec3) {
	w := mhngUnit(axis)
	ref := mhngVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mhngVec3{1, 0, 0}
	}
	u := mhngUnit(mhngCross(ref, w))
	v := mhngUnit(mhngCross(w, u))
	return u, v, w
}

type mhngSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhngSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mhngNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhngSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuadOriented adds a quad whose triangle winding is guaranteed to face along n.
func (m *mhngSubmesh) addQuadOriented(p0, p1, p2, p3, n mhngVec3, u0, v0, u1, v1 float64) {
	nu := mhngUnit(n)
	gn := mhngCross(mhngSub(p1, p0), mhngSub(p2, p0))
	if mhngDot(gn, nu) < 0 {
		p1, p3 = p3, p1
		u1, v1 = v1, u1
		// Keep simple planar UV ordering after orientation swap.
		va := m.AddVertex(p0.x, p0.y, p0.z, nu.x, nu.y, nu.z, u0, v0)
		vb := m.AddVertex(p1.x, p1.y, p1.z, nu.x, nu.y, nu.z, u0, u1)
		vc := m.AddVertex(p2.x, p2.y, p2.z, nu.x, nu.y, nu.z, v1, u1)
		vd := m.AddVertex(p3.x, p3.y, p3.z, nu.x, nu.y, nu.z, v1, v0)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
		return
	}
	va := m.AddVertex(p0.x, p0.y, p0.z, nu.x, nu.y, nu.z, u0, v0)
	vb := m.AddVertex(p1.x, p1.y, p1.z, nu.x, nu.y, nu.z, u1, v0)
	vc := m.AddVertex(p2.x, p2.y, p2.z, nu.x, nu.y, nu.z, u1, v1)
	vd := m.AddVertex(p3.x, p3.y, p3.z, nu.x, nu.y, nu.z, u0, v1)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

func (m *mhngSubmesh) AddTriOriented(p0, p1, p2, n mhngVec3, u0, v0, u1, v1, u2, v2 float64) {
	nu := mhngUnit(n)
	gn := mhngCross(mhngSub(p1, p0), mhngSub(p2, p0))
	if mhngDot(gn, nu) < 0 {
		p1, p2 = p2, p1
		u1, u2 = u2, u1
		v1, v2 = v2, v1
	}
	va := m.AddVertex(p0.x, p0.y, p0.z, nu.x, nu.y, nu.z, u0, v0)
	vb := m.AddVertex(p1.x, p1.y, p1.z, nu.x, nu.y, nu.z, u1, v1)
	vc := m.AddVertex(p2.x, p2.y, p2.z, nu.x, nu.y, nu.z, u2, v2)
	m.AddTri(va, vb, vc)
}

func mhngAddBox(m *mhngSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	mhngAddOrientedBox(m, mhngVec3{cx, cy, cz}, mhngVec3{1, 0, 0}, mhngVec3{0, 1, 0}, mhngVec3{0, 0, 1}, sx, sy, sz)
}

func mhngAddOrientedBox(m *mhngSubmesh, center, u, v, w mhngVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	uu := mhngUnit(u)
	vv := mhngUnit(v)
	ww := mhngUnit(w)
	hu := mhngScale(uu, 0.5*sx)
	hv := mhngScale(vv, 0.5*sy)
	hw := mhngScale(ww, 0.5*sz)

	pt := func(su, sv, sw float64) mhngVec3 {
		return mhngAdd(center, mhngAdd(mhngScale(hu, su), mhngAdd(mhngScale(hv, sv), mhngScale(hw, sw))))
	}

	uvScale := 0.25
	// +W front
	m.addQuadOriented(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), ww, 0, 0, sx*uvScale, sy*uvScale)
	// -W back
	m.addQuadOriented(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mhngScale(ww, -1), 0, 0, sx*uvScale, sy*uvScale)
	// +U right
	m.addQuadOriented(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), uu, 0, 0, sz*uvScale, sy*uvScale)
	// -U left
	m.addQuadOriented(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mhngScale(uu, -1), 0, 0, sz*uvScale, sy*uvScale)
	// +V top
	m.addQuadOriented(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), vv, 0, 0, sx*uvScale, sz*uvScale)
	// -V bottom
	m.addQuadOriented(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mhngScale(vv, -1), 0, 0, sx*uvScale, sz*uvScale)
}

// mhngAddBeam connects p0 to p1 with a rectangular beam of cross-section widthW x heightH.
func mhngAddBeam(m *mhngSubmesh, p0, p1 mhngVec3, widthW, heightH float64) {
	d := mhngSub(p1, p0)
	length := math.Sqrt(mhngDot(d, d))
	if length <= 1e-8 {
		return
	}
	u, v, w := mhngOrthoBasis(d)
	center := mhngScale(mhngAdd(p0, p1), 0.5)
	mhngAddOrientedBox(m, center, u, v, w, widthW, heightH, length)
}

func mhngAddCylinder(m *mhngSubmesh, p0, p1 mhngVec3, r0, r1 float64, sides int, cap0, cap1 bool) {
	axis := mhngSub(p1, p0)
	length := math.Sqrt(mhngDot(axis, axis))
	if length <= 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mhngOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mhngVec3, rad, angle float64) mhngVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mhngAdd(base, mhngAdd(mhngScale(uAxis, rad*c), mhngScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mhngVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mhngAdd(mhngScale(uAxis, c), mhngScale(vAxis, s))
		return mhngUnit(mhngAdd(mhngScale(radDir, nr), mhngScale(wAxis, nw)))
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

	if cap0 && r0 > 1e-6 {
		nStart := mhngScale(wAxis, -1)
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
	if cap1 && r1 > 1e-6 {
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

// mhngProfilePoint is a 2D (x, y) cross-section sample for extruded arch shells.
type mhngProfilePoint struct {
	x, y float64
}

// mhngArchProfile generates a symmetric barrel-vault arch profile from +X base over the crown to -X base.
func mhngArchProfile(halfW, baseY, wallH, archH float64, segs int) []mhngProfilePoint {
	pts := make([]mhngProfilePoint, 0, segs+3)
	if wallH > 1e-6 {
		pts = append(pts, mhngProfilePoint{x: halfW, y: baseY})
	}
	for i := 0; i <= segs; i++ {
		t := math.Pi * float64(i) / float64(segs)
		px := halfW * math.Cos(t)
		py := baseY + wallH + archH*math.Sin(t)
		pts = append(pts, mhngProfilePoint{x: px, y: py})
	}
	if wallH > 1e-6 {
		pts = append(pts, mhngProfilePoint{x: -halfW, y: baseY})
	}
	return pts
}

// mhngOffsetProfile offsets an open arch profile outward (+dist) or inward (-dist) along vertex normals.
func mhngOffsetProfile(pts []mhngProfilePoint, dist float64) []mhngProfilePoint {
	out := make([]mhngProfilePoint, len(pts))
	n := len(pts)
	for i := 0; i < n; i++ {
		var tx, ty float64
		switch {
		case i == 0:
			tx = pts[1].x - pts[0].x
			ty = pts[1].y - pts[0].y
		case i == n-1:
			tx = pts[n-1].x - pts[n-2].x
			ty = pts[n-1].y - pts[n-2].y
		default:
			tx = pts[i+1].x - pts[i-1].x
			ty = pts[i+1].y - pts[i-1].y
		}
		l := math.Hypot(tx, ty)
		if l < 1e-9 {
			out[i] = pts[i]
			continue
		}
		// Profile runs CCW from +X to -X over +Y, so outward normal is (+ty, -tx).
		nx := ty / l
		ny := -tx / l
		out[i] = mhngProfilePoint{x: pts[i].x + nx*dist, y: pts[i].y + ny*dist}
	}
	return out
}

// mhngAddExtrudedProfile extrudes a thick open arch profile along Z from z0 to z1 with optional corrugation.
func mhngAddExtrudedProfile(m *mhngSubmesh, innerPts, outerPts []mhngProfilePoint, z0, z1 float64, zSlices int, corrAmp float64) {
	if len(innerPts) < 2 || len(innerPts) != len(outerPts) || zSlices < 1 {
		return
	}
	n := len(innerPts)
	length := z1 - z0
	if length <= 1e-8 {
		return
	}

	sampleOuter := func(idx int, zFrac float64) mhngProfilePoint {
		p := outerPts[idx]
		if corrAmp == 0 || idx == 0 || idx == n-1 {
			return p
		}
		dx := outerPts[idx].x - innerPts[idx].x
		dy := outerPts[idx].y - innerPts[idx].y
		l := math.Hypot(dx, dy)
		if l < 1e-9 {
			return p
		}
		wave := corrAmp * math.Sin(zFrac*float64(zSlices)*math.Pi)
		return mhngProfilePoint{x: p.x + (dx/l)*wave, y: p.y + (dy/l)*wave}
	}

	// Extrude outer and inner surfaces along Z.
	for iz := 0; iz < zSlices; iz++ {
		f0 := float64(iz) / float64(zSlices)
		f1 := float64(iz+1) / float64(zSlices)
		za := z0 + f0*length
		zb := z0 + f1*length

		for i := 0; i < n-1; i++ {
			u0 := float64(i) / float64(n-1)
			u1 := float64(i+1) / float64(n-1)

			// Outer skin.
			o00 := sampleOuter(i, f0)
			o10 := sampleOuter(i+1, f0)
			o11 := sampleOuter(i+1, f1)
			o01 := sampleOuter(i, f1)
			p00 := mhngVec3{o00.x, o00.y, za}
			p10 := mhngVec3{o10.x, o10.y, za}
			p11 := mhngVec3{o11.x, o11.y, zb}
			p01 := mhngVec3{o01.x, o01.y, zb}
			outN := mhngUnit(mhngVec3{o10.y - o00.y, -(o10.x - o00.x), 0})
			m.addQuadOriented(p00, p10, p11, p01, outN, u0*4, f0*4, u1*4, f1*4)

			// Inner skin (normals face inward).
			i0 := innerPts[i]
			i1 := innerPts[i+1]
			q00 := mhngVec3{i0.x, i0.y, za}
			q10 := mhngVec3{i1.x, i1.y, za}
			q11 := mhngVec3{i1.x, i1.y, zb}
			q01 := mhngVec3{i0.x, i0.y, zb}
			inN := mhngScale(mhngUnit(mhngVec3{i1.y - i0.y, -(i1.x - i0.x), 0}), -1)
			m.addQuadOriented(q00, q01, q11, q10, inN, u0*4, f0*4, u1*4, f1*4)
		}
	}

	// Front (+Z) and Back (-Z) end thickness caps.
	for i := 0; i < n-1; i++ {
		u0 := float64(i) / float64(n-1)
		u1 := float64(i+1) / float64(n-1)
		// Back cap at z0 (-Z).
		m.addQuadOriented(
			mhngVec3{innerPts[i].x, innerPts[i].y, z0},
			mhngVec3{outerPts[i].x, outerPts[i].y, z0},
			mhngVec3{outerPts[i+1].x, outerPts[i+1].y, z0},
			mhngVec3{innerPts[i+1].x, innerPts[i+1].y, z0},
			mhngVec3{0, 0, -1}, u0, 0, u1, 1)
		// Front cap at z1 (+Z).
		m.addQuadOriented(
			mhngVec3{innerPts[i].x, innerPts[i].y, z1},
			mhngVec3{innerPts[i+1].x, innerPts[i+1].y, z1},
			mhngVec3{outerPts[i+1].x, outerPts[i+1].y, z1},
			mhngVec3{outerPts[i].x, outerPts[i].y, z1},
			mhngVec3{0, 0, 1}, u0, 0, u1, 1)
	}

	// Bottom footing caps at profile start and end.
	m.addQuadOriented(
		mhngVec3{innerPts[0].x, innerPts[0].y, z0},
		mhngVec3{innerPts[0].x, innerPts[0].y, z1},
		mhngVec3{outerPts[0].x, outerPts[0].y, z1},
		mhngVec3{outerPts[0].x, outerPts[0].y, z0},
		mhngVec3{0, -1, 0}, 0, 0, 1, 1)
	last := n - 1
	m.addQuadOriented(
		mhngVec3{outerPts[last].x, outerPts[last].y, z0},
		mhngVec3{outerPts[last].x, outerPts[last].y, z1},
		mhngVec3{innerPts[last].x, innerPts[last].y, z1},
		mhngVec3{innerPts[last].x, innerPts[last].y, z0},
		mhngVec3{0, -1, 0}, 0, 0, 1, 1)
}

// mhngAddArchEndWall builds a solid arch end wall at zCenter with thickness thick.
// When openW > 0 and openH > 0, it cuts a centered rectangular doorway [ -openW/2 .. +openW/2 ] x [ baseY .. baseY+openH ].
func mhngAddArchEndWall(m *mhngSubmesh, halfW, baseY, wallH, archH, zCenter, thick, openW, openH float64, segs int) {
	z0 := zCenter - 0.5*thick
	z1 := zCenter + 0.5*thick
	archY := func(x float64) float64 {
		r := x / halfW
		if r < -1 {
			r = -1
		}
		if r > 1 {
			r = 1
		}
		return baseY + wallH + archH*math.Sqrt(math.Max(0, 1-r*r))
	}

	// Build vertical strips across X from -halfW to +halfW.
	if openW <= 1e-6 || openH <= 1e-6 {
		cols := segs
		if cols < 6 {
			cols = 6
		}
		for i := 0; i < cols; i++ {
			x0 := -halfW + 2*halfW*float64(i)/float64(cols)
			x1 := -halfW + 2*halfW*float64(i+1)/float64(cols)
			y0 := archY(x0)
			y1 := archY(x1)
			mhngAddTrapPrismZ(m, x0, x1, baseY, y0, y1, z0, z1)
		}
		return
	}

	doorHalf := math.Min(0.5*openW, halfW*0.92)
	doorTop := baseY + openH

	// Left jamb columns: [-halfW, -doorHalf]
	sideCols := segs / 4
	if sideCols < 2 {
		sideCols = 2
	}
	for i := 0; i < sideCols; i++ {
		x0 := -halfW + (-doorHalf+halfW)*float64(i)/float64(sideCols)
		x1 := -halfW + (-doorHalf+halfW)*float64(i+1)/float64(sideCols)
		mhngAddTrapPrismZ(m, x0, x1, baseY, archY(x0), archY(x1), z0, z1)
	}
	// Right jamb columns: [+doorHalf, +halfW]
	for i := 0; i < sideCols; i++ {
		x0 := doorHalf + (halfW-doorHalf)*float64(i)/float64(sideCols)
		x1 := doorHalf + (halfW-doorHalf)*float64(i+1)/float64(sideCols)
		mhngAddTrapPrismZ(m, x0, x1, baseY, archY(x0), archY(x1), z0, z1)
	}
	// Upper spandrel above door: [-doorHalf, +doorHalf] from doorTop to archY(x).
	topCols := segs / 2
	if topCols < 4 {
		topCols = 4
	}
	for i := 0; i < topCols; i++ {
		x0 := -doorHalf + 2*doorHalf*float64(i)/float64(topCols)
		x1 := -doorHalf + 2*doorHalf*float64(i+1)/float64(topCols)
		y0 := archY(x0)
		y1 := archY(x1)
		if y0 <= doorTop+1e-4 && y1 <= doorTop+1e-4 {
			continue
		}
		if y0 < doorTop {
			y0 = doorTop
		}
		if y1 < doorTop {
			y1 = doorTop
		}
		mhngAddTrapPrismZ(m, x0, x1, doorTop, y0, y1, z0, z1)
	}
}

// mhngAddTrapPrismZ adds a closed prism over [x0, x1] x [yBottom, yTop(x)] x [z0, z1].
func mhngAddTrapPrismZ(m *mhngSubmesh, x0, x1, yBot, yTop0, yTop1, z0, z1 float64) {
	if x1-x0 <= 1e-8 || z1-z0 <= 1e-8 {
		return
	}
	if yTop0 <= yBot+1e-8 && yTop1 <= yBot+1e-8 {
		return
	}
	uv := 0.25
	// Front (+Z)
	m.addQuadOriented(
		mhngVec3{x0, yBot, z1}, mhngVec3{x1, yBot, z1},
		mhngVec3{x1, yTop1, z1}, mhngVec3{x0, yTop0, z1},
		mhngVec3{0, 0, 1}, x0*uv, yBot*uv, x1*uv, math.Max(yTop0, yTop1)*uv)
	// Back (-Z)
	m.addQuadOriented(
		mhngVec3{x1, yBot, z0}, mhngVec3{x0, yBot, z0},
		mhngVec3{x0, yTop0, z0}, mhngVec3{x1, yTop1, z0},
		mhngVec3{0, 0, -1}, x0*uv, yBot*uv, x1*uv, math.Max(yTop0, yTop1)*uv)
	// Bottom (-Y)
	m.addQuadOriented(
		mhngVec3{x0, yBot, z0}, mhngVec3{x1, yBot, z0},
		mhngVec3{x1, yBot, z1}, mhngVec3{x0, yBot, z1},
		mhngVec3{0, -1, 0}, x0*uv, z0*uv, x1*uv, z1*uv)
	// Top sloped edge
	topN := mhngUnit(mhngVec3{-(yTop1 - yTop0), x1 - x0, 0})
	m.addQuadOriented(
		mhngVec3{x0, yTop0, z1}, mhngVec3{x1, yTop1, z1},
		mhngVec3{x1, yTop1, z0}, mhngVec3{x0, yTop0, z0},
		topN, x0*uv, z0*uv, x1*uv, z1*uv)
	// Left (-X)
	if yTop0 > yBot+1e-8 {
		m.addQuadOriented(
			mhngVec3{x0, yBot, z0}, mhngVec3{x0, yBot, z1},
			mhngVec3{x0, yTop0, z1}, mhngVec3{x0, yTop0, z0},
			mhngVec3{-1, 0, 0}, z0*uv, yBot*uv, z1*uv, yTop0*uv)
	}
	// Right (+X)
	if yTop1 > yBot+1e-8 {
		m.addQuadOriented(
			mhngVec3{x1, yBot, z1}, mhngVec3{x1, yBot, z0},
			mhngVec3{x1, yTop1, z0}, mhngVec3{x1, yTop1, z1},
			mhngVec3{1, 0, 0}, z0*uv, yBot*uv, z1*uv, yTop1*uv)
	}
}

// -----------------------------------------------------------------------------
// Preset 1: arched — classic barrel-vaulted corrugated steel aircraft hangar
// -----------------------------------------------------------------------------

func mhngBuildArched(cfg mhngNormalizedOpts, rng *mhngRNG, b *mhngBuckets) {
	W, L, H := cfg.width, cfg.length, cfg.height
	halfW := 0.5 * W
	halfL := 0.5 * L
	slabH := math.Min(0.16, 0.02*H)

	// Concrete tarmac floor extending forward as an aircraft apron.
	apronFront := 0.34 * L
	apronBack := 0.08 * L
	apronW := W * 1.24
	apronL := L + apronFront + apronBack
	apronCZ := 0.5 * (apronFront - apronBack)
	mhngAddBox(b.floor, 0, 0.5*slabH, apronCZ, apronW, slabH, apronL)

	// Painted taxiway centerline, threshold bar, and wingtip clearance lines.
	stripeY := slabH + 0.008
	mhngAddBox(b.trim, 0, stripeY, apronCZ+0.06*L, math.Max(0.18, 0.014*W), 0.016, apronL*0.86)
	mhngAddBox(b.trim, 0, stripeY, halfL+0.12*L, W*0.76, 0.016, math.Max(0.24, 0.016*L))
	for _, sign := range []float64{-1, 1} {
		mhngAddBox(b.trim, sign*halfW*0.78, stripeY, apronCZ+0.08*L, math.Max(0.12, 0.009*W), 0.016, apronL*0.72)
	}

	// Barrel-vaulted corrugated steel shell.
	wallH := 0.28 * (H - slabH)
	archH := (H - slabH) - wallH
	shellThick := math.Max(0.14, 0.012*W)
	innerProf := mhngArchProfile(halfW-shellThick, slabH, wallH, archH-shellThick, cfg.segments)
	outerProf := mhngArchProfile(halfW, slabH, wallH, archH, cfg.segments)
	zSlices := cfg.ribs * 4
	if zSlices < 16 {
		zSlices = 16
	}
	corrAmp := math.Min(0.08, 0.004*W)
	mhngAddExtrudedProfile(b.shell, innerProf, outerProf, -halfL, halfL, zSlices, corrAmp)

	// Curved structural rib trusses (exterior + interior arch ribs and longitudinal purlins).
	ribThick := math.Max(0.22, 0.014*L)
	ribDepth := math.Max(0.24, 0.020*W)
	ribInner := mhngOffsetProfile(innerProf, -ribDepth*0.55)
	ribOuter := mhngOffsetProfile(outerProf, ribDepth*0.65)
	for i := 0; i < cfg.ribs; i++ {
		t := float64(i) / float64(cfg.ribs-1)
		z := -halfL + 0.5*ribThick + t*(L-ribThick)
		mhngAddExtrudedProfile(b.trim, ribInner, ribOuter, z-0.5*ribThick, z+0.5*ribThick, 1, 0)
	}
	// Longitudinal roof purlins along arch crown and shoulders.
	for _, ang := range []float64{0.25 * math.Pi, 0.5 * math.Pi, 0.75 * math.Pi} {
		px := (halfW - shellThick*1.3) * math.Cos(ang)
		py := slabH + wallH + (archH-shellThick*1.3)*math.Sin(ang)
		mhngAddBox(b.trim, px, py, 0, ribThick*0.7, ribThick*0.7, L-0.4)
	}

	// Closed back arch wall with upper ventilation louver.
	endThick := math.Max(0.20, 0.014*W)
	mhngAddArchEndWall(b.shell, halfW-0.02, slabH, wallH, archH-0.02, -halfL+0.5*endThick, endThick, 0, 0, cfg.segments)
	mhngAddBox(b.trim, 0, slabH+wallH+archH*0.42, -halfL-0.06, W*0.24, archH*0.20, 0.16)

	// Front arch wall with wide hangar doorway cutout.
	doorOpenW := W * 0.72
	doorOpenH := math.Min(wallH+archH*0.62, (H-slabH)*0.72)
	mhngAddArchEndWall(b.shell, halfW-0.02, slabH, wallH, archH-0.02, halfL-0.5*endThick, endThick, doorOpenW, doorOpenH, cfg.segments)

	// Overhead sliding door track beam & side door pockets.
	trackY := slabH + doorOpenH + 0.18
	trackW := W * 1.12
	mhngAddBox(b.trim, 0, trackY, halfL+0.22, trackW, 0.34, 0.42)
	mhngAddBox(b.trim, 0, slabH+0.04, halfL+0.22, trackW, 0.08, 0.38)
	for _, sign := range []float64{-1, 1} {
		// Side door pocket frame housing retracted leaves.
		pocketX := sign * (halfW + 0.28)
		pocketH := doorOpenH + 0.36
		mhngAddBox(b.trim, pocketX, slabH+0.5*pocketH, halfL+0.24, 0.24, pocketH, 0.62)
	}

	// Giant multi-leaf sliding pocket doors (2 leaves per side).
	leafW := 0.255 * doorOpenW
	leafH := doorOpenH - 0.08
	leafT := math.Max(0.14, 0.008*W)
	for _, sign := range []float64{-1, 1} {
		for leaf := 0; leaf < 2; leaf++ {
			closedCenter := sign * (0.5*leafW + float64(leaf)*leafW)
			retractedCenter := sign * (0.5*doorOpenW + 0.22*leafW)
			cx := closedCenter + cfg.doorOpen*(retractedCenter-closedCenter)
			cz := halfL + 0.14 + float64(leaf)*leafT*1.15
			mhngAddBox(b.door, cx, slabH+0.5*leafH+0.04, cz, leafW, leafH, leafT)
			// Vertical stiffener mullion on door leaf.
			mhngAddBox(b.trim, cx, slabH+0.5*leafH+0.04, cz+0.52*leafT, 0.09, leafH*0.96, 0.05)
		}
	}

	// Side maintenance annex along +X wall.
	annexW := math.Max(2.8, 0.22*W)
	annexL := L * 0.56
	annexH := math.Max(2.6, (H-slabH)*0.36)
	annexCX := halfW + 0.5*annexW - 0.12
	annexCZ := -0.06 * L
	mhngAddBox(b.floor, annexCX, 0.5*slabH, annexCZ, annexW+0.6, slabH, annexL+0.6)
	mhngAddBox(b.shell, annexCX, slabH+0.5*annexH, annexCZ, annexW, annexH, annexL)
	mhngAddBox(b.trim, annexCX, slabH+annexH+0.09, annexCZ, annexW+0.28, 0.18, annexL+0.28)
	// Annex personnel door and illuminated workshop windows.
	mhngAddBox(b.door, annexCX+0.5*annexW+0.03, slabH+0.44*annexH, annexCZ+0.28*annexL, 0.08, annexH*0.74, math.Min(1.2, annexL*0.14))
	for wi := -1; wi <= 1; wi++ {
		wz := annexCZ - 0.10*annexL + float64(wi)*annexL*0.22
		mhngAddBox(b.light, annexCX+0.5*annexW+0.03, slabH+0.62*annexH, wz, 0.06, annexH*0.30, annexL*0.14)
		mhngAddBox(b.trim, annexCX+0.5*annexW+0.02, slabH+0.62*annexH, wz, 0.04, annexH*0.34, annexL*0.16)
	}

	// Rooftop windsock mast near front-left shoulder, yawed deterministically by seed.
	mastX := -halfW * 0.36
	mastZ := halfL * 0.62
	mastBaseY := slabH + wallH + archH*math.Sqrt(math.Max(0, 1-(mastX/halfW)*(mastX/halfW))) - 0.1
	mastTopY := H + math.Max(1.2, 0.18*H)
	mastR := math.Max(0.05, 0.004*W)
	mhngAddCylinder(b.trim, mhngVec3{mastX, mastBaseY, mastZ}, mhngVec3{mastX, mastTopY, mastZ}, mastR, mastR*0.75, 10, true, true)
	windYaw := (rng.Float64()*2.0 - 1.0) * 0.85
	windDir := mhngUnit(mhngVec3{math.Cos(windYaw), -0.18, math.Sin(windYaw)})
	sockStart := mhngAdd(mhngVec3{mastX, mastTopY - 0.15, mastZ}, mhngScale(windDir, 0.25))
	sockEnd := mhngAdd(sockStart, mhngScale(windDir, math.Max(1.3, 0.10*W)))
	mhngAddCylinder(b.trim, mhngVec3{mastX, mastTopY - 0.15, mastZ}, sockStart, mastR*0.6, mastR*0.6, 8, true, true)
	mhngAddCylinder(b.door, sockStart, sockEnd, math.Max(0.20, 0.016*W), math.Max(0.09, 0.007*W), 10, false, true)

	// Exterior apron floodlights above entrance and interior ceiling bay lights.
	floodCount := 3
	for i := 0; i < floodCount; i++ {
		fx := -doorOpenW*0.34 + doorOpenW*0.68*float64(i)/float64(floodCount-1)
		mhngAddBox(b.trim, fx, trackY+0.42, halfL+0.34, 0.42, 0.24, 0.32)
		mhngAddBox(b.light, fx, trackY+0.34, halfL+0.48, 0.34, 0.14, 0.08)
	}
	for i := 1; i < cfg.ribs; i++ {
		z := -halfL + (float64(i)-0.5)*L/float64(cfg.ribs-1)
		mhngAddBox(b.light, 0, slabH+wallH+archH-shellThick-0.25, z, W*0.18, 0.10, 0.42)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: military — hardened reinforced-concrete fighter jet HAS bunker
// -----------------------------------------------------------------------------

func mhngBuildMilitary(cfg mhngNormalizedOpts, rng *mhngRNG, b *mhngBuckets) {
	W, L, H := cfg.width, cfg.length, cfg.height
	halfW := 0.5 * W
	halfL := 0.5 * L
	slabH := math.Min(0.22, 0.025*H)

	// Heavy reinforced-concrete tarmac pad.
	apronFront := 0.32 * L
	apronBack := 0.22 * L
	apronW := W * 1.26
	apronL := L + apronFront + apronBack
	apronCZ := 0.5 * (apronFront - apronBack)
	mhngAddBox(b.floor, 0, 0.5*slabH, apronCZ, apronW, slabH, apronL)

	// Tactical taxiway stop markings.
	mhngAddBox(b.trim, 0, slabH+0.008, apronCZ+0.08*L, math.Max(0.20, 0.016*W), 0.016, apronL*0.76)
	mhngAddBox(b.trim, 0, slabH+0.008, halfL+0.14*L, W*0.64, 0.016, math.Max(0.28, 0.02*L))

	// Thick hardened reinforced-concrete semi-circular bunker shell.
	wallH := 0.14 * (H - slabH)
	archH := (H - slabH) - wallH
	shellThick := math.Max(0.55, 0.045*W)
	innerProf := mhngArchProfile(halfW-shellThick, slabH, wallH, archH-shellThick, cfg.segments)
	outerProf := mhngArchProfile(halfW, slabH, wallH, archH, cfg.segments)
	mhngAddExtrudedProfile(b.shell, innerProf, outerProf, -halfL, halfL, cfg.ribs*2, 0)

	// Sloped earth-berm / concrete buttress footings along both sides.
	buttressW := math.Max(0.9, 0.08*W)
	buttressH := math.Max(1.4, 0.28*H)
	for _, sign := range []float64{-1, 1} {
		mhngAddBox(b.shell, sign*(halfW+0.4*buttressW), slabH+0.5*buttressH, 0, buttressW, buttressH, L*0.98)
	}

	// Camouflage reinforced-concrete rib arches along the exterior.
	ribThick := math.Max(0.45, 0.028*L)
	ribOuter := mhngOffsetProfile(outerProf, math.Max(0.24, 0.018*W))
	for i := 0; i < cfg.ribs; i++ {
		t := float64(i) / float64(cfg.ribs-1)
		jitter := (rng.Float64() - 0.5) * 0.015 * L
		if i == 0 || i == cfg.ribs-1 {
			jitter = 0
		}
		z := -halfL + 0.5*ribThick + t*(L-ribThick) + jitter
		mhngAddExtrudedProfile(b.trim, outerProf, ribOuter, z-0.5*ribThick, z+0.5*ribThick, 1, 0)
	}

	// Rear hardened concrete bulkhead wall & jet-blast exhaust vent chimney.
	endThick := math.Max(0.55, 0.04*W)
	mhngAddArchEndWall(b.shell, halfW-0.05, slabH, wallH, archH-0.05, -halfL+0.5*endThick, endThick, 0, 0, cfg.segments)
	ventW := W * 0.34
	ventH := (H - slabH) * 0.52
	ventD := math.Max(1.8, 0.14*L)
	ventCZ := -halfL - 0.5*ventD + 0.1
	mhngAddBox(b.shell, 0, slabH+0.5*ventH, ventCZ, ventW, ventH, ventD)
	// Angled exhaust chimney hood rising above the rear vent.
	chimneyH := (H - slabH) * 0.34
	mhngAddBox(b.shell, 0, slabH+ventH+0.5*chimneyH, ventCZ-0.12*ventD, ventW*0.82, chimneyH, ventD*0.65)
	// Blast deflector louvers inside the exhaust vent.
	for li := 0; li < 4; li++ {
		ly := slabH + 0.20*ventH + float64(li)*0.18*ventH
		mhngAddOrientedBox(b.trim,
			mhngVec3{0, ly, ventCZ - 0.5*ventD - 0.06},
			mhngVec3{1, 0, 0},
			mhngUnit(mhngVec3{0, 0.72, 0.69}),
			mhngUnit(mhngVec3{0, -0.69, 0.72}),
			ventW*0.84, 0.12, 0.42)
	}

	// Front armored arch wall with fighter-jet portal cutout.
	doorOpenW := W * 0.64
	doorOpenH := (H - slabH) * 0.66
	mhngAddArchEndWall(b.shell, halfW-0.05, slabH, wallH, archH-0.05, halfL-0.5*endThick, endThick, doorOpenW, doorOpenH, cfg.segments)

	// Heavy armored floor and lintel blast rails.
	railY := slabH + doorOpenH + 0.24
	mhngAddBox(b.trim, 0, railY, halfL+0.36, W*1.04, 0.48, 0.72)
	mhngAddBox(b.trim, 0, slabH+0.06, halfL+0.36, W*1.04, 0.12, 0.72)

	// Twin thick angled armored blast doors sliding outward by doorOpen.
	leafW := 0.52 * doorOpenW
	leafH := doorOpenH - 0.06
	leafT := math.Max(0.42, 0.03*W)
	for _, sign := range []float64{-1, 1} {
		closedCX := sign * 0.5 * leafW
		openCX := sign * (0.5*doorOpenW + 0.46*leafW)
		cx := closedCX + cfg.doorOpen*(openCX-closedCX)
		cz := halfL + 0.34
		// Main blast door slab.
		mhngAddBox(b.door, cx, slabH+0.5*leafH+0.06, cz, leafW, leafH, leafT)
		// Angled upper armored bevel wedge on each blast door.
		mhngAddOrientedBox(b.door,
			mhngVec3{cx, slabH + 0.5*leafH + 0.06, cz + 0.48*leafT},
			mhngVec3{1, 0, 0},
			mhngUnit(mhngVec3{0, 0.96, -0.28}),
			mhngUnit(mhngVec3{0, 0.28, 0.96}),
			leafW*0.92, leafH*0.86, leafT*0.42)
		// Heavy vertical steel blast ribs.
		for ri := -1; ri <= 1; ri++ {
			mhngAddBox(b.trim, cx+float64(ri)*leafW*0.28, slabH+0.5*leafH+0.06, cz+0.70*leafT, 0.16, leafH*0.82, 0.12)
		}
	}

	// Runway warning beacons flanking entrance and recessed interior bunker lights.
	for _, sign := range []float64{-1, 1} {
		bx := sign * (0.5*doorOpenW + 0.55)
		mhngAddCylinder(b.trim, mhngVec3{bx, slabH, halfL + 0.95}, mhngVec3{bx, slabH + 0.85, halfL + 0.95}, 0.14, 0.12, 8, true, true)
		mhngAddCylinder(b.light, mhngVec3{bx, slabH + 0.85, halfL + 0.95}, mhngVec3{bx, slabH + 1.12, halfL + 0.95}, 0.12, 0.09, 8, false, true)
	}
	for i := 0; i < cfg.ribs-1; i++ {
		z := -halfL + (float64(i)+0.5)*L/float64(cfg.ribs-1)
		mhngAddBox(b.light, 0, slabH+wallH+archH-shellThick-0.18, z, W*0.14, 0.10, 0.55)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: commercial — tall box-truss widebody jet maintenance hangar
// -----------------------------------------------------------------------------

func mhngBuildCommercial(cfg mhngNormalizedOpts, rng *mhngRNG, b *mhngBuckets) {
	W, L, H := cfg.width, cfg.length, cfg.height
	halfW := 0.5 * W
	halfL := 0.5 * L
	slabH := math.Min(0.18, 0.02*H)

	// Wide concrete apron and hangar bay floor.
	apronFront := 0.36 * L
	apronBack := 0.08 * L
	apronW := W * 1.22
	apronL := L + apronFront + apronBack
	apronCZ := 0.5 * (apronFront - apronBack)
	mhngAddBox(b.floor, 0, 0.5*slabH, apronCZ, apronW, slabH, apronL)

	// Taxiway centerline and widebody nose-gear stop bars.
	mhngAddBox(b.trim, 0, slabH+0.008, apronCZ+0.06*L, math.Max(0.22, 0.014*W), 0.016, apronL*0.86)
	for _, dz := range []float64{0.10 * L, 0.24 * L} {
		mhngAddBox(b.trim, 0, slabH+0.008, halfL+dz, W*0.26, 0.016, 0.22)
	}

	wallT := math.Max(0.24, 0.014*W)
	trussH := math.Max(1.0, 0.16*(H-slabH))
	doorH := (H - slabH) - trussH
	clerestoryH := math.Max(0.7, 0.14*(H-slabH))
	lowerWallH := doorH - clerestoryH

	// Side walls: solid lower cladding + clerestory glass strip windows + upper fascia.
	for _, sign := range []float64{-1, 1} {
		wx := sign * (halfW - 0.5*wallT)
		mhngAddBox(b.shell, wx, slabH+0.5*lowerWallH, 0, wallT, lowerWallH, L)
		// Clerestory glass strip window.
		mhngAddBox(b.light, wx, slabH+lowerWallH+0.5*clerestoryH, 0, wallT*0.55, clerestoryH*0.88, L-wallT*2)
		// Window sill and lintel trim.
		mhngAddBox(b.trim, wx, slabH+lowerWallH, 0, wallT*1.2, 0.14, L)
		mhngAddBox(b.trim, wx, slabH+doorH, 0, wallT*1.2, 0.16, L)
		// Upper box-truss fascia cladding.
		mhngAddBox(b.shell, wx, slabH+doorH+0.5*trussH, 0, wallT, trussH, L)
	}

	// Solid back wall with upper clerestory strip.
	mhngAddBox(b.shell, 0, slabH+0.5*lowerWallH, -halfL+0.5*wallT, W, lowerWallH, wallT)
	mhngAddBox(b.light, 0, slabH+lowerWallH+0.5*clerestoryH, -halfL+0.5*wallT, W-wallT*2, clerestoryH*0.86, wallT*0.55)
	mhngAddBox(b.shell, 0, slabH+doorH+0.5*trussH, -halfL+0.5*wallT, W, trussH, wallT)

	// Flat industrial roof deck and deep cantilevered front box-truss header.
	roofT := math.Max(0.22, 0.025*H)
	cantileverD := math.Max(0.9, 0.06*L)
	mhngAddBox(b.shell, 0, H-0.5*roofT, 0.5*cantileverD, W+0.4, roofT, L+cantileverD+0.4)
	// Cantilevered front fascia beam above folding doors.
	mhngAddBox(b.trim, 0, slabH+doorH+0.5*trussH, halfL+0.5*cantileverD, W+0.45, trussH, cantileverD+wallT)
	// Front upper clerestory band on the cantilevered header.
	mhngAddBox(b.light, 0, slabH+doorH+0.52*trussH, halfL+cantileverD+0.04, W*0.86, trussH*0.32, 0.08)

	// Structural vertical steel columns and deep box-truss roof bays.
	colW := math.Max(0.28, 0.018*W)
	for i := 0; i < cfg.ribs; i++ {
		t := float64(i) / float64(cfg.ribs-1)
		z := -halfL + 0.5*colW + t*(L-colW)
		for _, sign := range []float64{-1, 1} {
			mhngAddBox(b.trim, sign*(halfW-0.25*colW), slabH+0.5*(H-slabH), z, colW*1.15, H-slabH, colW)
		}
		// Top & bottom chords of interior roof box-truss.
		yBot := slabH + doorH + 0.12*trussH
		yTop := H - roofT - 0.10*trussH
		mhngAddBox(b.trim, 0, yBot, z, W-wallT*2, 0.18, 0.18)
		mhngAddBox(b.trim, 0, yTop, z, W-wallT*2, 0.18, 0.18)
		// Diagonal web struts across the truss span.
		panels := 6
		span := W - wallT*2
		for p := 0; p < panels; p++ {
			x0 := -0.5*span + span*float64(p)/float64(panels)
			x1 := -0.5*span + span*float64(p+1)/float64(panels)
			if p%2 == 0 {
				mhngAddBeam(b.trim, mhngVec3{x0, yBot, z}, mhngVec3{x1, yTop, z}, 0.11, 0.11)
			} else {
				mhngAddBeam(b.trim, mhngVec3{x0, yTop, z}, mhngVec3{x1, yBot, z}, 0.11, 0.11)
			}
		}
	}

	// Interior overhead gantry crane beam with trolley carriage (positioned by seed).
	gantryY := slabH + doorH - 0.35
	gantryZ := (rng.Float64()*0.5 - 0.25) * L
	trolleyX := (rng.Float64()*0.5 - 0.25) * W
	// Side crane runway rails.
	for _, sign := range []float64{-1, 1} {
		mhngAddBox(b.trim, sign*(halfW-wallT-0.22), gantryY-0.18, 0, 0.26, 0.30, L-0.6)
	}
	// Twin spanning bridge girders.
	for _, dz := range []float64{-0.32, 0.32} {
		mhngAddBox(b.trim, 0, gantryY+0.12, gantryZ+dz, W-wallT*2-0.3, 0.36, 0.20)
	}
	// Crane trolley hoist carriage.
	mhngAddBox(b.door, trolleyX, gantryY-0.14, gantryZ, math.Max(1.0, 0.08*W), 0.42, 0.92)

	// Cantilevered folding / stacking widebody hangar doors across front opening.
	openW := W - wallT*2 - 0.2
	panelsPerSide := 3
	panelW := (0.5 * openW) / float64(panelsPerSide)
	panelT := math.Max(0.14, 0.008*W)
	foldAngle := cfg.doorOpen * (math.Pi * 0.44)
	for _, sign := range []float64{-1, 1} {
		anchorX := sign * 0.5 * openW
		curX := anchorX
		curZ := halfL + 0.12
		for p := 0; p < panelsPerSide; p++ {
			dir := 1.0
			if p%2 == 1 {
				dir = -1.0
			}
			ang := dir * foldAngle
			dx := -sign * panelW * math.Cos(ang)
			dz := panelW * math.Sin(ang)
			midX := curX + 0.5*dx
			midZ := curZ + 0.5*dz
			uVec := mhngUnit(mhngVec3{dx, 0, dz})
			vVec := mhngVec3{0, 1, 0}
			wVec := mhngUnit(mhngCross(uVec, vVec))
			mhngAddOrientedBox(b.door, mhngVec3{midX, slabH + 0.5*doorH, midZ}, uVec, vVec, wVec, panelW*0.97, doorH-0.06, panelT)
			mhngAddOrientedBox(b.trim, mhngVec3{midX, slabH + 0.5*doorH, midZ}, uVec, vVec, wVec, 0.08, doorH-0.04, panelT*1.25)
			curX += dx
			curZ += dz
		}
	}

	// Interior high-bay LED light strips.
	for i := 0; i < cfg.ribs-1; i++ {
		z := -halfL + (float64(i)+0.5)*L/float64(cfg.ribs-1)
		for _, sign := range []float64{-0.30, 0.30} {
			mhngAddBox(b.light, sign*W, slabH+doorH+0.02, z, W*0.18, 0.08, 0.46)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: starship — sci-fi armored spaceport docking bay
// -----------------------------------------------------------------------------

func mhngBuildStarship(cfg mhngNormalizedOpts, rng *mhngRNG, b *mhngBuckets) {
	W, L, H := cfg.width, cfg.length, cfg.height
	halfW := 0.5 * W
	halfL := 0.5 * L
	slabH := math.Min(0.24, 0.026*H)

	// Armored landing-pad deck.
	apronFront := 0.36 * L
	apronBack := 0.12 * L
	apronW := W * 1.28
	apronL := L + apronFront + apronBack
	apronCZ := 0.5 * (apronFront - apronBack)
	mhngAddBox(b.floor, 0, 0.5*slabH, apronCZ, apronW, slabH, apronL)

	// Illuminated cyan landing-pad deck guide lights and docking perimeter strips.
	stripY := slabH + 0.018
	for _, sign := range []float64{-1, 1} {
		mhngAddBox(b.light, sign*halfW*0.62, stripY, apronCZ+0.04*L, 0.18, 0.036, apronL*0.80)
		mhngAddBox(b.trim, sign*halfW*0.72, stripY-0.004, apronCZ+0.04*L, 0.30, 0.028, apronL*0.82)
	}
	// Transverse docking threshold light bars.
	for _, zPos := range []float64{-halfL * 0.55, 0, halfL * 0.55, halfL + 0.16*L} {
		mhngAddBox(b.light, 0, stripY, zPos, W*0.48, 0.032, 0.16)
	}

	// Beveled armored bulkhead profile (octagonal chamfered arch).
	chamferW := 0.24 * halfW
	chamferH := 0.34 * (H - slabH)
	shellThick := math.Max(0.36, 0.028*W)
	outerProf := []mhngProfilePoint{
		{x: halfW, y: slabH},
		{x: halfW, y: H - chamferH},
		{x: halfW - chamferW, y: H},
		{x: -halfW + chamferW, y: H},
		{x: -halfW, y: H - chamferH},
		{x: -halfW, y: slabH},
	}
	innerProf := mhngOffsetProfile(outerProf, -shellThick)
	// Clamp inner profile base cleanly to slabH.
	innerProf[0].y = slabH
	innerProf[len(innerProf)-1].y = slabH
	mhngAddExtrudedProfile(b.shell, innerProf, outerProf, -halfL+0.02, halfL-0.02, cfg.ribs*2, 0)

	// Heavy chamfered exoskeleton bulkhead arches spaced by ribs.
	ribThick := math.Max(0.42, 0.026*L)
	ribOuter := mhngOffsetProfile(outerProf, math.Max(0.34, 0.024*W))
	ribInner := mhngOffsetProfile(innerProf, -math.Max(0.18, 0.012*W))
	ribInner[0].y = slabH
	ribInner[len(ribInner)-1].y = slabH
	for i := 0; i < cfg.ribs; i++ {
		t := float64(i) / float64(cfg.ribs-1)
		z := -halfL + 0.5*ribThick + t*(L-ribThick)
		mhngAddExtrudedProfile(b.trim, ribInner, ribOuter, z-0.5*ribThick, z+0.5*ribThick, 1, 0)
	}

	// Sloped armored exterior side buttresses.
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < cfg.ribs; i++ {
			t := float64(i) / float64(cfg.ribs-1)
			z := -halfL + 0.5*ribThick + t*(L-ribThick)
			mhngAddOrientedBox(b.trim,
				mhngVec3{sign * (halfW + 0.45), slabH + 0.24*(H-slabH), z},
				mhngUnit(mhngVec3{0.92, -sign * 0.39, 0}),
				mhngUnit(mhngVec3{sign * 0.39, 0.92, 0}),
				mhngVec3{0, 0, 1},
				0.75, 0.48*(H-slabH), ribThick*1.05)
		}
	}

	// Rear armored bulkhead wall with reactor/docking status light band.
	endThick := math.Max(0.40, 0.026*W)
	mhngAddBox(b.shell, 0, slabH+0.5*(H-slabH-shellThick), -halfL+0.5*endThick, W-shellThick*1.6, H-slabH-shellThick, endThick)
	mhngAddBox(b.light, 0, slabH+0.64*(H-slabH), -halfL+endThick+0.04, W*0.54, 0.28, 0.10)

	// Elevated control gallery cantilevered along the -X side wall.
	galW := math.Max(2.2, 0.18*W)
	galH := math.Max(2.2, 0.28*(H-slabH))
	galL := L * 0.54
	galY := slabH + 0.54*(H-slabH)
	galX := -halfW + shellThick + 0.5*galW
	galZ := (rng.Float64()*0.16 - 0.08) * L
	mhngAddBox(b.shell, galX, galY, galZ, galW, galH, galL)
	mhngAddBox(b.trim, galX, galY-0.5*galH-0.12, galZ, galW+0.24, 0.24, galL+0.24)
	mhngAddBox(b.trim, galX, galY+0.5*galH+0.12, galZ, galW+0.24, 0.24, galL+0.24)
	// Panoramic illuminated control gallery viewport facing into the bay (+X).
	mhngAddBox(b.light, galX+0.5*galW+0.03, galY+0.06*galH, galZ, 0.08, galH*0.46, galL*0.86)
	// Angled gallery support struts down to side wall.
	for _, dz := range []float64{-0.36 * galL, 0, 0.36 * galL} {
		mhngAddBeam(b.trim,
			mhngVec3{-halfW + shellThick, galY - 0.5*galH - 1.4, galZ + dz},
			mhngVec3{galX + 0.35*galW, galY - 0.5*galH, galZ + dz},
			0.22, 0.22)
	}

	// Front interlocking armored blast doors opening outward by doorOpen.
	doorOpenW := W * 0.72
	doorOpenH := (H - slabH) * 0.76
	// Front header lintel and side jamb pillars.
	mhngAddBox(b.shell, 0, slabH+doorOpenH+0.5*(H-slabH-doorOpenH), halfL-0.5*endThick, W-chamferW*1.6, H-slabH-doorOpenH, endThick)
	for _, sign := range []float64{-1, 1} {
		jambW := 0.5*(W-doorOpenW) - 0.05
		if jambW > 0.2 {
			mhngAddBox(b.shell, sign*(0.5*doorOpenW+0.5*jambW), slabH+0.5*doorOpenH, halfL-0.5*endThick, jambW, doorOpenH, endThick)
		}
	}
	leafW := 0.52 * doorOpenW
	leafH := doorOpenH - 0.08
	leafT := math.Max(0.32, 0.022*W)
	for _, sign := range []float64{-1, 1} {
		closedCX := sign * 0.5 * leafW
		openCX := sign * (0.5*doorOpenW + 0.44*leafW)
		cx := closedCX + cfg.doorOpen*(openCX-closedCX)
		mhngAddBox(b.door, cx, slabH+0.5*leafH+0.04, halfL+0.12, leafW, leafH, leafT)
		// Glowing cyan lock seam bar on leading edge of each blast door.
		mhngAddBox(b.light, cx-sign*(0.5*leafW-0.14), slabH+0.5*leafH+0.04, halfL+0.12+0.52*leafT, 0.14, leafH*0.78, 0.06)
	}

	// Angled exterior blast shields flanking the front landing apron.
	shieldH := math.Max(1.8, 0.28*H)
	shieldL := apronFront * 0.70
	for _, sign := range []float64{-1, 1} {
		sx := sign * (halfW * 0.96)
		sz := halfL + 0.5*apronFront
		mhngAddOrientedBox(b.trim,
			mhngVec3{sx, slabH + 0.45*shieldH, sz},
			mhngUnit(mhngVec3{0.86, sign * 0.50, 0}),
			mhngUnit(mhngVec3{-sign * 0.50, 0.86, 0}),
			mhngVec3{0, 0, 1},
			0.34, shieldH, shieldL)
		mhngAddBox(b.light, sx-sign*0.26, slabH+0.25*shieldH, sz, 0.08, 0.14, shieldL*0.85)
	}

	// Ceiling docking-bay guide light strips.
	for _, sign := range []float64{-0.22, 0.22} {
		mhngAddBox(b.light, sign*W, H-shellThick-0.12, 0, 0.20, 0.10, L*0.84)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: vintage — WWII airfield timber-and-corrugated-iron hangar
// -----------------------------------------------------------------------------

func mhngBuildVintage(cfg mhngNormalizedOpts, rng *mhngRNG, b *mhngBuckets) {
	W, L, H := cfg.width, cfg.length, cfg.height
	halfW := 0.5 * W
	halfL := 0.5 * L
	slabH := math.Min(0.14, 0.018*H)

	// Weathered airfield apron floor.
	apronFront := 0.32 * L
	apronBack := 0.08 * L
	apronW := W * 1.22
	apronL := L + apronFront + apronBack
	apronCZ := 0.5 * (apronFront - apronBack)
	mhngAddBox(b.floor, 0, 0.5*slabH, apronCZ, apronW, slabH, apronL)
	mhngAddBox(b.trim, 0, slabH+0.008, halfL+0.14*L, W*0.72, 0.016, 0.24)

	eaveH := 0.62 * (H - slabH)
	ridgeH := H - slabH
	wallT := math.Max(0.18, 0.012*W)

	// Corrugated-iron side walls + exterior timber pilasters.
	for _, sign := range []float64{-1, 1} {
		wx := sign * (halfW - 0.5*wallT)
		mhngAddBox(b.shell, wx, slabH+0.5*eaveH, 0, wallT, eaveH, L)
		// Side workshop windows with warm tungsten glow.
		winCount := cfg.ribs - 1
		for wi := 0; wi < winCount; wi++ {
			wz := -halfL + (float64(wi)+0.5)*L/float64(winCount)
			winW := (L / float64(winCount)) * 0.46
			mhngAddBox(b.light, wx+sign*0.04, slabH+0.62*eaveH, wz, wallT*0.85, eaveH*0.26, winW)
			mhngAddBox(b.trim, wx+sign*0.05, slabH+0.62*eaveH, wz, wallT*0.75, 0.08, winW+0.08)
		}
	}

	// Solid back wall + triangular back gable.
	mhngAddBox(b.shell, 0, slabH+0.5*eaveH, -halfL+0.5*wallT, W, eaveH, wallT)
	mhngAddGableTriangle(b.shell, halfW, slabH+eaveH, slabH+ridgeH, -halfL+0.5*wallT, wallT)

	// Front triangular gable above barn doorway + side jamb walls.
	doorOpenW := W * 0.68
	doorOpenH := eaveH * 0.90
	mhngAddGableTriangle(b.shell, halfW, slabH+eaveH, slabH+ridgeH, halfL-0.5*wallT, wallT)
	mhngAddBox(b.shell, 0, slabH+doorOpenH+0.5*(eaveH-doorOpenH), halfL-0.5*wallT, doorOpenW, eaveH-doorOpenH, wallT)
	for _, sign := range []float64{-1, 1} {
		jambW := 0.5 * (W - doorOpenW)
		mhngAddBox(b.shell, sign*(0.5*doorOpenW+0.5*jambW), slabH+0.5*eaveH, halfL-0.5*wallT, jambW, eaveH, wallT)
	}

	// Pitched gable roof slopes with overhang.
	overhangX := math.Max(0.45, 0.03*W)
	overhangZ := math.Max(0.45, 0.025*L)
	roofT := math.Max(0.16, 0.018*H)
	slopeRise := ridgeH - eaveH
	slopeRun := halfW + overhangX
	slopeLen := math.Hypot(slopeRun, slopeRise)
	slopeAngle := math.Atan2(slopeRise, slopeRun)

	for _, sign := range []float64{-1, 1} {
		// Slope unit vector runs from ridge (0, H) down to eave (sign*slopeRun, slabH+eaveH-drop).
		drop := overhangX * (slopeRise / halfW)
		eaveY := slabH + eaveH - drop
		midX := sign * 0.5 * slopeRun
		midY := 0.5 * (slabH + ridgeH + eaveY)
		uVec := mhngUnit(mhngVec3{sign * math.Cos(slopeAngle), -math.Sin(slopeAngle), 0})
		vVec := mhngUnit(mhngVec3{sign * math.Sin(slopeAngle), math.Cos(slopeAngle), 0})
		wVec := mhngVec3{0, 0, 1}
		mhngAddOrientedBox(b.shell, mhngVec3{midX, midY, 0}, uVec, vVec, wVec, slopeLen, roofT, L+2*overhangZ)

		// WWII checkered airfield visibility stripe along the roof slope!
		checkCols := cfg.ribs * 2
		if checkCols < 8 {
			checkCols = 8
		}
		stripeBandW := slopeLen * 0.24
		checkZ := (L + 1.4*overhangZ) / float64(checkCols)
		stripeMid := mhngAdd(mhngVec3{midX, midY, 0}, mhngScale(vVec, 0.55*roofT))
		for ci := 0; ci < checkCols; ci++ {
			cz := -0.5*(L+1.4*overhangZ) + (float64(ci)+0.5)*checkZ
			for row := 0; row < 2; row++ {
				offset := (float64(row) - 0.5) * (0.5 * stripeBandW)
				pos := mhngAdd(stripeMid, mhngAdd(mhngScale(uVec, offset), mhngVec3{0, 0, cz}))
				target := b.trim
				if (ci+row)%2 == 1 {
					target = b.door
				}
				mhngAddOrientedBox(target, pos, uVec, vVec, wVec, 0.48*stripeBandW, 0.06, checkZ*0.96)
			}
		}
	}
	// Roof ridge cap beam.
	mhngAddBox(b.trim, 0, slabH+ridgeH+0.5*roofT, 0, 0.34, 0.22, L+2*overhangZ+0.06)

	// Timber wall pilasters and interior king-post roof trusses spaced by ribs.
	postW := math.Max(0.22, 0.014*W)
	for i := 0; i < cfg.ribs; i++ {
		t := float64(i) / float64(cfg.ribs-1)
		z := -halfL + 0.5*postW + t*(L-postW)
		for _, sign := range []float64{-1, 1} {
			mhngAddBox(b.trim, sign*(halfW+0.04), slabH+0.5*eaveH, z, postW, eaveH, postW)
		}
		// Tie beam, king post, and diagonal timber rafters.
		tieY := slabH + eaveH - 0.14
		mhngAddBox(b.trim, 0, tieY, z, W-wallT*2, 0.20, 0.18)
		mhngAddBox(b.trim, 0, tieY+0.5*(ridgeH-eaveH), z, 0.18, ridgeH-eaveH-0.1, 0.18)
		for _, sign := range []float64{-1, 1} {
			mhngAddBeam(b.trim,
				mhngVec3{sign * (halfW - wallT), tieY, z},
				mhngVec3{0, slabH + ridgeH - 0.20, z},
				0.16, 0.16)
		}
	}

	// Hinged barn-style double hangar doors swinging outward by doorOpen (0..105 deg).
	leafW := 0.5 * doorOpenW
	leafH := doorOpenH - 0.06
	leafT := math.Max(0.14, 0.008*W)
	baseSwing := cfg.doorOpen * (105.0 * math.Pi / 180.0)
	for _, sign := range []float64{-1, 1} {
		// Subtle deterministic asymmetry per seed when partially open.
		asym := 0.0
		if cfg.doorOpen > 0.02 && cfg.doorOpen < 0.98 {
			asym = (rng.Float64() - 0.5) * 0.12
		}
		swing := baseSwing + asym
		if swing < 0 {
			swing = 0
		}
		hingeX := sign * 0.5 * doorOpenW
		hingeZ := halfL + 0.04
		// Leaf extends inward (-sign) when closed (swing=0) and swings outward (+Z).
		dirX := -sign * math.Cos(swing)
		dirZ := math.Sin(swing)
		uVec := mhngUnit(mhngVec3{dirX, 0, dirZ})
		vVec := mhngVec3{0, 1, 0}
		wVec := mhngUnit(mhngCross(uVec, vVec))
		mid := mhngVec3{hingeX + 0.5*leafW*dirX, slabH + 0.5*leafH + 0.03, hingeZ + 0.5*leafW*dirZ}
		mhngAddOrientedBox(b.door, mid, uVec, vVec, wVec, leafW*0.98, leafH, leafT)
		// Timber perimeter frame and diagonal barn X-bracing on the front face.
		mhngAddOrientedBox(b.trim, mid, uVec, vVec, wVec, leafW*0.98, 0.16, leafT*1.22)
		pBL := mhngAdd(mid, mhngAdd(mhngScale(uVec, -0.44*leafW), mhngScale(vVec, -0.44*leafH)))
		pTR := mhngAdd(mid, mhngAdd(mhngScale(uVec, 0.44*leafW), mhngScale(vVec, 0.44*leafH)))
		pBR := mhngAdd(mid, mhngAdd(mhngScale(uVec, 0.44*leafW), mhngScale(vVec, -0.44*leafH)))
		pTL := mhngAdd(mid, mhngAdd(mhngScale(uVec, -0.44*leafW), mhngScale(vVec, 0.44*leafH)))
		mhngAddBeam(b.trim, pBL, pTR, 0.12, leafT*1.20)
		mhngAddBeam(b.trim, pBR, pTL, 0.12, leafT*1.20)
	}

	// Vintage incandescent apron lamps above the front gable entrance.
	for _, sign := range []float64{-0.26, 0.0, 0.26} {
		lx := sign * W
		ly := slabH + eaveH + 0.30
		mhngAddCylinder(b.trim, mhngVec3{lx, ly, halfL}, mhngVec3{lx, ly, halfL + 0.55}, 0.04, 0.04, 8, true, true)
		mhngAddCylinder(b.trim, mhngVec3{lx, ly + 0.04, halfL + 0.55}, mhngVec3{lx, ly - 0.16, halfL + 0.55}, 0.12, 0.28, 10, true, false)
		mhngAddCylinder(b.light, mhngVec3{lx, ly - 0.12, halfL + 0.55}, mhngVec3{lx, ly - 0.24, halfL + 0.55}, 0.16, 0.10, 10, true, true)
	}
}

func mhngAddGableTriangle(m *mhngSubmesh, halfW, baseY, ridgeY, zCenter, thick float64) {
	z0 := zCenter - 0.5*thick
	z1 := zCenter + 0.5*thick
	pL0 := mhngVec3{-halfW, baseY, z0}
	pR0 := mhngVec3{halfW, baseY, z0}
	pT0 := mhngVec3{0, ridgeY, z0}
	pL1 := mhngVec3{-halfW, baseY, z1}
	pR1 := mhngVec3{halfW, baseY, z1}
	pT1 := mhngVec3{0, ridgeY, z1}

	// Front (+Z) & back (-Z) triangular faces.
	m.AddTriOriented(pL1, pR1, pT1, mhngVec3{0, 0, 1}, 0, 0, 1, 0, 0.5, 1)
	m.AddTriOriented(pR0, pL0, pT0, mhngVec3{0, 0, -1}, 1, 0, 0, 0, 0.5, 1)
	// Bottom edge (-Y).
	m.addQuadOriented(pL0, pR0, pR1, pL1, mhngVec3{0, -1, 0}, 0, 0, 1, 1)
	// Left & right roof slopes.
	nLeft := mhngUnit(mhngVec3{-(ridgeY - baseY), halfW, 0})
	nRight := mhngUnit(mhngVec3{ridgeY - baseY, halfW, 0})
	m.addQuadOriented(pL1, pT1, pT0, pL0, nLeft, 0, 0, 1, 1)
	m.addQuadOriented(pT1, pR1, pR0, pT0, nRight, 0, 0, 1, 1)
}

// -----------------------------------------------------------------------------
// Math, PRNG, color, and atomic I/O utilities
// -----------------------------------------------------------------------------

func mhngNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mhngRNG struct {
	state uint64
}

func mhngNewRNG(seed int64) *mhngRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhngRNG{state: s}
}

func (r *mhngRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhngRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mhngCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mhngCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhngCleanZero(v[0]), mhngCleanZero(v[1]), mhngCleanZero(v[2])}
}

func mhngIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhngParseHexRGBLinear(raw string) ([3]float64, string, error) {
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
		mhngSRGBToLinear(float64(r) / 255.0),
		mhngSRGBToLinear(float64(g) / 255.0),
		mhngSRGBToLinear(float64(b) / 255.0),
	}, canon, nil
}

func mhngSRGBToLinear(c float64) float64 {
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

func mhngWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhangar-*.tmp")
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
