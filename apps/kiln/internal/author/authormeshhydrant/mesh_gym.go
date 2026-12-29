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
	mgymDefaultPreset      = "powerrack"
	mgymDefaultWidth       = 1.45
	mgymDefaultDepth       = 1.55
	mgymDefaultHeight      = 2.20
	mgymDefaultPlates      = 3
	mgymDefaultBench       = true
	mgymDefaultSegments    = 20
	mgymDefaultSeed        = int64(1)
	mgymDefaultFrameColor  = "#1e2126"
	mgymDefaultChromeColor = "#d4d8de"
	mgymDefaultRubberColor = "#181a1e"
	mgymDefaultPadColor    = "#242024"
	mgymDefaultAccentColor = "#d62828"

	mgymMinPlates   = 0
	mgymMaxPlates   = 8
	mgymMinSegments = 8
	mgymMaxSegments = 64
)

// MeshGymOptions configures BuildMeshGym and WriteMeshGymGLB.
type MeshGymOptions struct {
	Preset      string
	Width       float64
	Depth       float64
	Height      float64
	Plates      int
	Bench       bool
	Segments    int
	Seed        int64
	FrameColor  string
	ChromeColor string
	RubberColor string
	PadColor    string
	AccentColor string
}

// DefaultMeshGymOptions returns the default gym and fitness equipment generator options.
func DefaultMeshGymOptions() MeshGymOptions {
	return MeshGymOptions{
		Preset:      mgymDefaultPreset,
		Width:       mgymDefaultWidth,
		Depth:       mgymDefaultDepth,
		Height:      mgymDefaultHeight,
		Plates:      mgymDefaultPlates,
		Bench:       mgymDefaultBench,
		Segments:    mgymDefaultSegments,
		Seed:        mgymDefaultSeed,
		FrameColor:  mgymDefaultFrameColor,
		ChromeColor: mgymDefaultChromeColor,
		RubberColor: mgymDefaultRubberColor,
		PadColor:    mgymDefaultPadColor,
		AccentColor: mgymDefaultAccentColor,
	}
}

// MeshGymReport summarizes a BuildMeshGym or WriteMeshGymGLB run.
type MeshGymReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Plates      int        `json:"plates"`
	Bench       bool       `json:"bench"`
	Segments    int        `json:"segments"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mgymNormalizedOpts struct {
	preset      string
	width       float64
	depth       float64
	height      float64
	plates      int
	bench       bool
	segments    int
	seed        int64
	frameColor  [3]float64
	chromeColor [3]float64
	rubberColor [3]float64
	padColor    [3]float64
	accentColor [3]float64
}

func mgymNormalizeOptions(opts MeshGymOptions) (mgymNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mgymDefaultPreset
	}
	switch preset {
	case "powerrack", "cable", "dumbbells", "calisthenics", "cardio":
	default:
		return mgymNormalizedOpts{}, fmt.Errorf("gen mesh gym: unsupported preset %q (want powerrack, cable, dumbbells, calisthenics, or cardio)", opts.Preset)
	}

	if !mgymIsFinite(opts.Width) || opts.Width <= 0 {
		return mgymNormalizedOpts{}, fmt.Errorf("gen mesh gym: width must be finite and > 0, got %v", opts.Width)
	}
	if !mgymIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mgymNormalizedOpts{}, fmt.Errorf("gen mesh gym: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mgymIsFinite(opts.Height) || opts.Height <= 0 {
		return mgymNormalizedOpts{}, fmt.Errorf("gen mesh gym: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Plates < mgymMinPlates || opts.Plates > mgymMaxPlates {
		return mgymNormalizedOpts{}, fmt.Errorf("gen mesh gym: plates must be in [%d, %d], got %d", mgymMinPlates, mgymMaxPlates, opts.Plates)
	}
	if opts.Segments < mgymMinSegments || opts.Segments > mgymMaxSegments {
		return mgymNormalizedOpts{}, fmt.Errorf("gen mesh gym: segments must be in [%d, %d], got %d", mgymMinSegments, mgymMaxSegments, opts.Segments)
	}

	parseColor := func(name, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mgymParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	frameColor, err := parseColor("frame-color", opts.FrameColor, mgymDefaultFrameColor)
	if err != nil {
		return mgymNormalizedOpts{}, err
	}
	chromeColor, err := parseColor("chrome-color", opts.ChromeColor, mgymDefaultChromeColor)
	if err != nil {
		return mgymNormalizedOpts{}, err
	}
	rubberColor, err := parseColor("rubber-color", opts.RubberColor, mgymDefaultRubberColor)
	if err != nil {
		return mgymNormalizedOpts{}, err
	}
	padColor, err := parseColor("pad-color", opts.PadColor, mgymDefaultPadColor)
	if err != nil {
		return mgymNormalizedOpts{}, err
	}
	accentColor, err := parseColor("accent-color", opts.AccentColor, mgymDefaultAccentColor)
	if err != nil {
		return mgymNormalizedOpts{}, err
	}

	return mgymNormalizedOpts{
		preset:      preset,
		width:       opts.Width,
		depth:       opts.Depth,
		height:      opts.Height,
		plates:      opts.Plates,
		bench:       opts.Bench,
		segments:    opts.Segments,
		seed:        opts.Seed,
		frameColor:  frameColor,
		chromeColor: chromeColor,
		rubberColor: rubberColor,
		padColor:    padColor,
		accentColor: accentColor,
	}, nil
}

type mgymLayers struct {
	frame   *mgymSubmesh
	chrome  *mgymSubmesh
	rubber  *mgymSubmesh
	pad     *mgymSubmesh
	accent  *mgymSubmesh
	console *mgymSubmesh
}

// BuildMeshGym constructs a deterministic procedural gym/fitness equipment prop model.
func BuildMeshGym(opts MeshGymOptions) (*scenemodel.Built, MeshGymReport, error) {
	cfg, err := mgymNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGymReport{}, err
	}

	layers := &mgymLayers{
		frame:   &mgymSubmesh{},
		chrome:  &mgymSubmesh{},
		rubber:  &mgymSubmesh{},
		pad:     &mgymSubmesh{},
		accent:  &mgymSubmesh{},
		console: &mgymSubmesh{},
	}
	rng := mgymNewRNG(cfg.seed)

	switch cfg.preset {
	case "powerrack":
		mgymBuildPowerRack(cfg, rng, layers)
	case "cable":
		mgymBuildCable(cfg, rng, layers)
	case "dumbbells":
		mgymBuildDumbbells(cfg, rng, layers)
	case "calisthenics":
		mgymBuildCalisthenics(cfg, rng, layers)
	case "cardio":
		mgymBuildCardio(cfg, rng, layers)
	}

	// Emissive LED console tint blends subtle cyan-white with the configured accent color.
	ledR := float32(0.18 + 0.62*cfg.accentColor[0])
	ledG := float32(0.55 + 0.25*cfg.accentColor[1])
	ledB := float32(0.72 + 0.18*cfg.accentColor[2])

	specs := []struct {
		mesh *mgymSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: layers.frame,
			mat: scenemodel.Material{
				Name: "gym_frame",
				BaseColor: math3d.Vec4{
					X: float32(cfg.frameColor[0]),
					Y: float32(cfg.frameColor[1]),
					Z: float32(cfg.frameColor[2]),
					W: 1.0,
				},
				Roughness: 0.42,
				Metallic:  0.58,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: layers.chrome,
			mat: scenemodel.Material{
				Name: "gym_chrome",
				BaseColor: math3d.Vec4{
					X: float32(cfg.chromeColor[0]),
					Y: float32(cfg.chromeColor[1]),
					Z: float32(cfg.chromeColor[2]),
					W: 1.0,
				},
				Roughness: 0.18,
				Metallic:  0.94,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: layers.rubber,
			mat: scenemodel.Material{
				Name: "gym_rubber",
				BaseColor: math3d.Vec4{
					X: float32(cfg.rubberColor[0]),
					Y: float32(cfg.rubberColor[1]),
					Z: float32(cfg.rubberColor[2]),
					W: 1.0,
				},
				Roughness: 0.86,
				Metallic:  0.04,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: layers.pad,
			mat: scenemodel.Material{
				Name: "gym_pad",
				BaseColor: math3d.Vec4{
					X: float32(cfg.padColor[0]),
					Y: float32(cfg.padColor[1]),
					Z: float32(cfg.padColor[2]),
					W: 1.0,
				},
				Roughness: 0.56,
				Metallic:  0.02,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: layers.accent,
			mat: scenemodel.Material{
				Name: "gym_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Roughness: 0.36,
				Metallic:  0.44,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			mesh: layers.console,
			mat: scenemodel.Material{
				Name: "gym_console_led",
				BaseColor: math3d.Vec4{
					X: ledR * 0.45,
					Y: ledG * 0.45,
					Z: ledB * 0.45,
					W: 1.0,
				},
				Roughness: 0.16,
				Metallic:  0.08,
				AlphaMode: render3d.AlphaOpaque,
				Emissive: math3d.Vec3{
					X: ledR * 1.35,
					Y: ledG * 1.35,
					Z: ledB * 1.35,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	hasEmissive := false
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 || len(sp.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		if sp.mat.Emissive.X > 0 || sp.mat.Emissive.Y > 0 || sp.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sp.mesh.positions, sp.mesh.normals, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gym")
	if err := root.AddChild(node); err != nil {
		return nil, MeshGymReport{}, fmt.Errorf("gen mesh gym: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"gym": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "gym",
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

	rep := MeshGymReport{
		Preset:      cfg.preset,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Plates:      cfg.plates,
		Bench:       cfg.bench,
		Segments:    cfg.segments,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mgymCleanVec3(bMin),
		BoundsMax:   mgymCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshGymGLB generates a procedural gym/fitness equipment prop and writes it atomically to outPath.
func WriteMeshGymGLB(outPath string, opts MeshGymOptions) (MeshGymReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGymReport{}, errors.New("gen mesh gym: output path is required")
	}

	built, rep, err := BuildMeshGym(opts)
	if err != nil {
		return MeshGymReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGymReport{}, fmt.Errorf("gen mesh gym: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGymReport{}, fmt.Errorf("gen mesh gym: mkdir: %w", err)
	}
	if err := mgymWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGymReport{}, fmt.Errorf("gen mesh gym: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mgymSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mgymSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgymSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgymNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgymSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgymSubmesh) AddQuad(a, b, c, d mgymVec3, n mgymVec3, uScale, vScale float64) {
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, uScale, 0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uScale, vScale)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, vScale)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mgymVec3 struct {
	x, y, z float64
}

func mgymAdd(a, b mgymVec3) mgymVec3 { return mgymVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mgymSub(a, b mgymVec3) mgymVec3 { return mgymVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mgymScale(a mgymVec3, s float64) mgymVec3 { return mgymVec3{a.x * s, a.y * s, a.z * s} }

func mgymCross(a, b mgymVec3) mgymVec3 {
	return mgymVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mgymUnit(a mgymVec3) mgymVec3 {
	nx, ny, nz := mgymNormalize3(a.x, a.y, a.z)
	return mgymVec3{nx, ny, nz}
}

func mgymOrthoBasis(axis mgymVec3) (mgymVec3, mgymVec3, mgymVec3) {
	w := mgymUnit(axis)
	ref := mgymVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mgymVec3{1, 0, 0}
	}
	u := mgymUnit(mgymCross(ref, w))
	v := mgymUnit(mgymCross(w, u))
	return u, v, w
}

// mgymAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mgymAddBox(m *mgymSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mgymAddOrientedBox(m, mgymVec3{cx, cy, cz}, mgymVec3{1, 0, 0}, mgymVec3{0, 1, 0}, mgymVec3{0, 0, 1}, sx, sy, sz)
}

// mgymAddOrientedBox appends a box with center c and right-handed orthonormal axes (ux, uy, uz).
func mgymAddOrientedBox(m *mgymSubmesh, c, ux, uy, uz mgymVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(fx, fy, fz float64) mgymVec3 {
		return mgymAdd(c, mgymAdd(mgymScale(ux, fx*hx), mgymAdd(mgymScale(uy, fy*hy), mgymScale(uz, fz*hz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	// +Z front
	m.AddQuad(p001, p101, p111, p011, uz, sx, sy)
	// -Z back
	m.AddQuad(p100, p000, p010, p110, mgymScale(uz, -1), sx, sy)
	// +X right
	m.AddQuad(p101, p100, p110, p111, ux, sz, sy)
	// -X left
	m.AddQuad(p000, p001, p011, p010, mgymScale(ux, -1), sz, sy)
	// +Y top
	m.AddQuad(p011, p111, p110, p010, uy, sx, sz)
	// -Y bottom
	m.AddQuad(p000, p100, p101, p001, mgymScale(uy, -1), sx, sz)
}

// mgymAddBeamBox appends a rectangular bar connecting p0 -> p1 with cross-section (thickU, thickV).
func mgymAddBeamBox(m *mgymSubmesh, p0, p1 mgymVec3, thickU, thickV float64) {
	axis := mgymSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 {
		return
	}
	u, v, w := mgymOrthoBasis(axis)
	center := mgymScale(mgymAdd(p0, p1), 0.5)
	mgymAddOrientedBox(m, center, u, v, w, thickU, thickV, length)
}

// mgymAddCylinder adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mgymAddCylinder(m *mgymSubmesh, p0, p1 mgymVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mgymSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mgymOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mgymVec3, rad, angle float64) mgymVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mgymAdd(base, mgymAdd(mgymScale(uAxis, rad*c), mgymScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mgymVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mgymAdd(mgymScale(uAxis, c), mgymScale(vAxis, s))
		return mgymUnit(mgymAdd(mgymScale(radDir, nr), mgymScale(wAxis, nw)))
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
		nStart := mgymScale(wAxis, -1)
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

// mgymAddTorus builds a closed torus ring centered at center with normal along axis.
func mgymAddTorus(m *mgymSubmesh, center, axis mgymVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mgymOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mgymVec3, mgymVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mgymAdd(mgymScale(uAxis, ca), mgymScale(vAxis, sa))
		n := mgymUnit(mgymAdd(mgymScale(radDir, cb), mgymScale(wAxis, sb)))
		p := mgymAdd(center, mgymAdd(mgymScale(radDir, majorR+minorR*cb), mgymScale(wAxis, minorR*sb)))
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

// mgymAddBumperPlate appends a beveled Olympic rubber bumper plate with chrome center hub and accent rim.
func mgymAddBumperPlate(layers *mgymLayers, center mgymVec3, axis mgymVec3, outerR, thickness float64, segs int, rot float64) {
	ax := mgymUnit(axis)
	halfT := thickness * 0.5
	bevelT := thickness * 0.14
	pNeg := mgymAdd(center, mgymScale(ax, -halfT))
	pNegIn := mgymAdd(center, mgymScale(ax, -halfT+bevelT))
	pPosIn := mgymAdd(center, mgymScale(ax, halfT-bevelT))
	pPos := mgymAdd(center, mgymScale(ax, halfT))

	// Rubber plate body with chamfered shoulders.
	mgymAddCylinder(layers.rubber, pNeg, pNegIn, outerR*0.92, outerR, segs, rot, false, true, false)
	mgymAddCylinder(layers.rubber, pNegIn, pPosIn, outerR, outerR, segs, rot, false, false, false)
	mgymAddCylinder(layers.rubber, pPosIn, pPos, outerR, outerR*0.92, segs, rot, false, false, true)

	// Accent trim ring around outer shoulder on both faces.
	mgymAddTorus(layers.accent, mgymAdd(center, mgymScale(ax, halfT*0.92)), ax, outerR*0.76, thickness*0.10, segs, 6)
	mgymAddTorus(layers.accent, mgymAdd(center, mgymScale(ax, -halfT*0.92)), ax, outerR*0.76, thickness*0.10, segs, 6)

	// Chrome center bushing.
	mgymAddCylinder(layers.chrome,
		mgymAdd(center, mgymScale(ax, -halfT*1.04)),
		mgymAdd(center, mgymScale(ax, halfT*1.04)),
		outerR*0.19, outerR*0.19, mgymClampInt(segs/2, 8, 24), rot, false, true, true)
}

// mgymAddWeightBench builds an adjustable leather-padded gym weight bench grounded at yBase.
func mgymAddWeightBench(layers *mgymLayers, yBase, zCenter, scale, inclineRad float64, segs int) {
	benchL := 1.24 * scale
	seatY := yBase + 0.44*scale
	footW := 0.46 * scale
	spineY := yBase + 0.14*scale

	// Front and rear steel T-feet with rubber caps.
	for _, zOff := range []float64{-benchL * 0.38, benchL * 0.36} {
		z := zCenter + zOff
		mgymAddBox(layers.frame, 0, yBase+0.032*scale, z, footW, 0.05*scale, 0.055*scale)
		for _, sx := range []float64{-1, 1} {
			mgymAddBox(layers.rubber, sx*(footW*0.5+0.015*scale), yBase+0.030*scale, z, 0.032*scale, 0.060*scale, 0.064*scale)
		}
	}

	// Main steel spine and vertical support posts.
	mgymAddBox(layers.frame, 0, spineY, zCenter-0.01*scale, 0.065*scale, 0.065*scale, benchL*0.78)
	mgymAddBox(layers.frame, 0, (spineY+seatY)*0.5, zCenter+benchL*0.26, 0.055*scale, seatY-spineY, 0.055*scale)
	mgymAddBox(layers.frame, 0, (spineY+seatY)*0.5, zCenter-benchL*0.04, 0.055*scale, seatY-spineY, 0.055*scale)

	// Chrome incline adjustment ladder & accent pull-pin.
	mgymAddBox(layers.chrome, 0, spineY+0.045*scale, zCenter-benchL*0.22, 0.04*scale, 0.03*scale, benchL*0.30)
	mgymAddCylinder(layers.accent,
		mgymVec3{-0.055 * scale, spineY + 0.045*scale, zCenter - benchL*0.18},
		mgymVec3{0.055 * scale, spineY + 0.045*scale, zCenter - benchL*0.18},
		0.016*scale, 0.016*scale, mgymClampInt(segs/2, 8, 16), 0, false, true, true)

	// Flat front seat cushion (stitched leather pad + steel backing plate).
	seatL := 0.34 * scale
	seatW := 0.29 * scale
	seatZ := zCenter + benchL*0.24
	mgymAddBox(layers.frame, 0, seatY-0.022*scale, seatZ, seatW*0.86, 0.018*scale, seatL*0.92)
	mgymAddBox(layers.pad, 0, seatY+0.018*scale, seatZ, seatW, 0.062*scale, seatL)
	// Subtle side bolster trim lines.
	for _, sx := range []float64{-1, 1} {
		mgymAddBox(layers.accent, sx*(seatW*0.48), seatY+0.018*scale, seatZ, 0.012*scale, 0.045*scale, seatL*0.96)
	}

	// Adjustable backrest cushion hinged at z = zCenter + 0.04*scale.
	backL := 0.78 * scale
	backW := 0.28 * scale
	hingeZ := zCenter + benchL*0.04
	hingeY := seatY - 0.005*scale

	cosA := math.Cos(inclineRad)
	sinA := math.Sin(inclineRad)
	// Along backrest toward rear (-Z, +Y):
	uz := mgymVec3{0, sinA, -cosA}
	// Normal upward from backrest (+Y, +Z):
	uy := mgymVec3{0, cosA, sinA}
	ux := mgymVec3{1, 0, 0}

	backCenter := mgymAdd(mgymVec3{0, hingeY, hingeZ}, mgymAdd(mgymScale(uz, backL*0.52), mgymScale(uy, 0.025*scale)))
	backPlate := mgymAdd(mgymVec3{0, hingeY, hingeZ}, mgymAdd(mgymScale(uz, backL*0.52), mgymScale(uy, -0.016*scale)))
	mgymAddOrientedBox(layers.frame, backPlate, ux, uy, uz, backW*0.84, 0.018*scale, backL*0.94)
	mgymAddOrientedBox(layers.pad, backCenter, ux, uy, uz, backW, 0.064*scale, backL)
	for _, sx := range []float64{-1, 1} {
		trimC := mgymAdd(backCenter, mgymScale(ux, sx*backW*0.48))
		mgymAddOrientedBox(layers.accent, trimC, ux, uy, uz, 0.012*scale, 0.046*scale, backL*0.96)
	}

	// Angled chrome support strut under backrest.
	strutTop := mgymAdd(mgymVec3{0, hingeY, hingeZ}, mgymScale(uz, backL*0.55))
	strutBot := mgymVec3{0, spineY + 0.04*scale, zCenter - benchL*0.26}
	mgymAddCylinder(layers.chrome, strutBot, strutTop, 0.016*scale, 0.016*scale, mgymClampInt(segs/2, 8, 16), 0, false, true, true)
}

// mgymBuildPowerRack builds a 4-post commercial squat power cage with Olympic loaded barbell,
// J-hooks, safety spotter bars, pull-up crossbar, plate storage pegs, and optional adjustable weight bench.
func mgymBuildPowerRack(cfg mgymNormalizedOpts, rng *mgymRNG, layers *mgymLayers) {
	W := cfg.width
	D := cfg.depth
	H := cfg.height
	segs := cfg.segments

	// Grounded rubber gym mat (Y = 0..matH).
	matH := 0.024
	matW := W + 0.50
	matD := D + 0.60
	mgymAddBox(layers.rubber, 0, matH*0.5, 0.08, matW, matH, matD)
	// Subtle perimeter border strip on mat.
	borderW := 0.025
	mgymAddBox(layers.frame, 0, matH*0.5+0.001, 0.08+matD*0.5-borderW*0.5, matW, matH, borderW)
	mgymAddBox(layers.frame, 0, matH*0.5+0.001, 0.08-matD*0.5+borderW*0.5, matW, matH, borderW)

	postSize := mgymClampFloat(W*0.052, 0.055, 0.095)
	halfW := W*0.5 - postSize*0.5
	halfD := D*0.5 - postSize*0.5
	postH := H - matH

	// 4 vertical powder-coated steel uprights with bolted base plates & chrome pin markers.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * halfW
			pz := sz * halfD
			// Foot mounting plate.
			mgymAddBox(layers.frame, px, matH+0.008, pz, postSize*2.1, 0.016, postSize*2.1)
			// Main upright post.
			mgymAddBox(layers.frame, px, matH+postH*0.5, pz, postSize, postH, postSize)
			// Top end cap.
			mgymAddBox(layers.rubber, px, H-0.004, pz, postSize*1.04, 0.012, postSize*1.04)
			// Chrome Westside-style hole/pin markers along front face of front posts.
			if sz > 0 {
				for h := 0.22 * H; h <= 0.80*H; h += 0.095 * H {
					mgymAddCylinder(layers.chrome,
						mgymVec3{px, h, pz + postSize*0.48},
						mgymVec3{px, h, pz + postSize*0.56},
						postSize*0.11, postSize*0.11, 8, 0, false, false, true)
				}
			}
		}
	}

	// Lower side rails, rear bottom crossbeam, upper side beams, and rear top crossbeam.
	railSize := postSize * 0.92
	lowY := matH + railSize*0.5 + 0.016
	topY := H - railSize*0.75
	for _, sx := range []float64{-1, 1} {
		mgymAddBox(layers.frame, sx*halfW, lowY, 0, railSize, railSize, D-postSize)
		mgymAddBox(layers.frame, sx*halfW, topY, 0, railSize, railSize, D-postSize)
		// Red corner gusset plates at top joints.
		mgymAddBeamBox(layers.accent,
			mgymVec3{sx * halfW, topY - 0.16, -halfD + postSize*0.5},
			mgymVec3{sx * halfW, topY - 0.03, -halfD + 0.18},
			postSize*0.32, 0.045)
		mgymAddBeamBox(layers.accent,
			mgymVec3{sx * halfW, topY - 0.16, halfD - postSize*0.5},
			mgymVec3{sx * halfW, topY - 0.03, halfD - 0.18},
			postSize*0.32, 0.045)
	}
	mgymAddBox(layers.frame, 0, lowY, -halfD, W-postSize, railSize, railSize)
	mgymAddBox(layers.frame, 0, topY, -halfD, W-postSize, railSize, railSize)
	// Rear accent nameplate cross-brace.
	mgymAddBox(layers.accent, 0, topY-railSize*1.05, -halfD, W*0.56, railSize*0.65, postSize*0.35)

	// Front multi-grip knurled chrome pull-up crossbar.
	pullY := topY
	barR := 0.017
	mgymAddCylinder(layers.chrome,
		mgymVec3{-halfW, pullY, halfD},
		mgymVec3{halfW, pullY, halfD},
		barR, barR, mgymClampInt(segs, 10, 28), 0, false, false, false)
	// Forward neutral-grip pull-up handles.
	for _, sx := range []float64{-1, 1} {
		hx := sx * W * 0.19
		mgymAddCylinder(layers.frame,
			mgymVec3{hx, pullY, halfD},
			mgymVec3{hx, pullY - 0.02, halfD + 0.18},
			barR*0.95, barR*0.95, 10, 0, false, false, true)
		mgymAddCylinder(layers.rubber,
			mgymVec3{hx, pullY - 0.02, halfD + 0.07},
			mgymVec3{hx, pullY - 0.02, halfD + 0.18},
			barR*1.25, barR*1.25, 10, 0, false, true, true)
	}

	// Twin chrome safety spotter bars with red locking collars.
	safetyY := matH + 0.34*postH
	spotR := 0.016
	for _, sx := range []float64{-1, 1} {
		px := sx * halfW
		mgymAddCylinder(layers.chrome,
			mgymVec3{px, safetyY, -halfD - postSize*0.75},
			mgymVec3{px, safetyY, halfD + postSize*0.75},
			spotR, spotR, mgymClampInt(segs/2, 8, 20), 0, false, true, true)
		mgymAddBox(layers.accent, px, safetyY, halfD+postSize*0.60, postSize*0.72, postSize*0.72, 0.028)
		mgymAddBox(layers.accent, px, safetyY, -halfD-postSize*0.60, postSize*0.72, postSize*0.72, 0.028)
	}

	// J-hooks mounted on front uprights.
	barY := matH + 0.58*postH
	if cfg.bench {
		barY = matH + 0.46*postH
	}
	barZ := halfD + postSize*0.75
	for _, sx := range []float64{-1, 1} {
		px := sx * halfW
		// Bracket wrapping upright.
		mgymAddBox(layers.accent, px, barY, halfD, postSize*1.24, postSize*1.5, postSize*1.24)
		// Forward J-hook cradle & rubber liner.
		mgymAddBox(layers.accent, px, barY-0.032, barZ, postSize*0.85, 0.028, 0.095)
		mgymAddBox(layers.accent, px, barY+0.005, barZ+0.042, postSize*0.85, 0.075, 0.022)
		mgymAddBox(layers.rubber, px, barY-0.016, barZ, postSize*0.80, 0.010, 0.072)
	}

	// Olympic barbell loaded with 45-lb rubber bumper plates.
	barTotalL := math.Max(W+0.78, 2.15)
	shaftHalf := W*0.5 + 0.14
	sleeveLen := barTotalL*0.5 - shaftHalf
	barSegs := mgymClampInt(segs, 12, 32)
	// Main knurled chrome shaft.
	mgymAddCylinder(layers.chrome,
		mgymVec3{-shaftHalf, barY, barZ},
		mgymVec3{shaftHalf, barY, barZ},
		0.0145, 0.0145, barSegs, 0, false, false, false)
	// Center knurl band accent.
	mgymAddCylinder(layers.frame,
		mgymVec3{-0.065, barY, barZ},
		mgymVec3{0.065, barY, barZ},
		0.0152, 0.0152, barSegs, 0, false, false, false)

	plateR := 0.225
	plateThick := 0.044
	for _, sx := range []float64{-1, 1} {
		collarStart := sx * shaftHalf
		collarEnd := sx * (shaftHalf + 0.032)
		sleeveEnd := sx * (barTotalL * 0.5)
		// Inner stop collar & rotating Olympic loading sleeve.
		mgymAddCylinder(layers.chrome,
			mgymVec3{collarStart, barY, barZ},
			mgymVec3{collarEnd, barY, barZ},
			0.036, 0.036, barSegs, 0, false, true, true)
		mgymAddCylinder(layers.chrome,
			mgymVec3{collarEnd, barY, barZ},
			mgymVec3{sleeveEnd, barY, barZ},
			0.025, 0.025, barSegs, 0, false, false, true)

		// Load cfg.plates pairs of 45-lb bumper plates onto each sleeve.
		loaded := cfg.plates
		availLen := sleeveLen - 0.06
		step := plateThick + 0.006
		if loaded > 0 && float64(loaded)*step > availLen {
			step = availLen / float64(loaded)
		}
		for i := 0; i < loaded; i++ {
			px := sx * (shaftHalf + 0.036 + step*(float64(i)+0.5))
			rot := rng.Float64() * math.Pi * 2.0
			mgymAddBumperPlate(layers, mgymVec3{px, barY, barZ}, mgymVec3{1, 0, 0}, plateR, math.Min(plateThick, step*0.88), barSegs, rot)
		}
		if loaded > 0 {
			lockX := sx * (shaftHalf + 0.042 + step*float64(loaded))
			mgymAddCylinder(layers.accent,
				mgymVec3{lockX, barY, barZ},
				mgymVec3{lockX + sx*0.034, barY, barZ},
				0.038, 0.038, mgymClampInt(barSegs/2, 8, 20), 0, false, true, true)
		}
	}

	// Rear plate storage pegs with spare graduated bumper plates.
	pegRadii := []float64{0.205, 0.172, 0.138}
	pegHeights := []float64{matH + 0.24*postH, matH + 0.46*postH, matH + 0.68*postH}
	pegLen := 0.24
	for _, sx := range []float64{-1, 1} {
		for pi := 0; pi < len(pegHeights); pi++ {
			py := pegHeights[pi]
			p0 := mgymVec3{sx * (halfW + postSize*0.5), py, -halfD}
			p1 := mgymVec3{sx * (halfW + postSize*0.5 + pegLen), py, -halfD}
			mgymAddCylinder(layers.chrome, p0, p1, 0.023, 0.023, 12, 0, false, false, true)
			if cfg.plates > 0 {
				spareC := mgymVec3{sx * (halfW + postSize*0.5 + 0.055 + rng.Float64()*0.015), py, -halfD}
				mgymAddBumperPlate(layers, spareC, mgymVec3{1, 0, 0}, pegRadii[pi], 0.038, mgymClampInt(segs, 10, 24), rng.Float64()*math.Pi)
			}
		}
	}

	// Optional adjustable leather-padded weight bench inside the cage.
	if cfg.bench {
		inclineDeg := 6.0 + rng.Float64()*16.0
		benchScale := mgymClampFloat(D/1.55, 0.78, 1.18)
		mgymAddWeightBench(layers, matH, 0.12, benchScale, inclineDeg*math.Pi/180.0, segs)
	}
}

// mgymBuildCable builds a commercial twin-tower functional trainer cable-crossover machine
// with iron weight stacks, overhead chin-up bridge, grooved pulleys, cables, and stirrup handles.
func mgymBuildCable(cfg mgymNormalizedOpts, rng *mgymRNG, layers *mgymLayers) {
	W := cfg.width * 1.45
	D := cfg.depth * 0.72
	H := cfg.height
	segs := cfg.segments

	padH := 0.022
	towerW := mgymClampFloat(W*0.21, 0.34, 0.56)
	towerX := W*0.5 - towerW*0.5
	colSize := 0.068

	// Floor rubber mats beneath both towers.
	for _, sx := range []float64{-1, 1} {
		cx := sx * towerX
		mgymAddBox(layers.rubber, cx, padH*0.5, 0, towerW+0.16, padH, D+0.16)
	}

	// Build left and right weight-stack towers.
	stackCount := 5 + cfg.plates*2
	if stackCount > 16 {
		stackCount = 16
	}
	blockH := 0.044
	blockGap := 0.008
	stackBaseY := padH + 0.14
	for _, sx := range []float64{-1, 1} {
		cx := sx * towerX
		// Base and top rectangular steel frames.
		mgymAddBox(layers.frame, cx, padH+0.035, 0, towerW, 0.065, D)
		mgymAddBox(layers.frame, cx, H-0.045, 0, towerW, 0.075, D*0.78)

		// 3 vertical structural columns per tower (front inward column is pulley rail).
		frontX := cx - sx*(towerW*0.42)
		rearX := cx + sx*(towerW*0.42)
		mgymAddBox(layers.frame, frontX, padH+(H-padH)*0.5, D*0.36, colSize, H-padH, colSize)
		mgymAddBox(layers.frame, rearX, padH+(H-padH)*0.5, -D*0.36, colSize, H-padH, colSize)
		mgymAddBox(layers.frame, frontX, padH+(H-padH)*0.5, -D*0.36, colSize*0.85, H-padH, colSize*0.85)

		// Protective steel rear/outer shroud panel.
		mgymAddBox(layers.frame, cx+sx*(towerW*0.46), padH+(H-padH)*0.48, 0, 0.024, (H-padH)*0.84, D*0.64)
		mgymAddBox(layers.accent, cx+sx*(towerW*0.48), padH+(H-padH)*0.72, 0, 0.010, (H-padH)*0.18, D*0.54)

		// Twin vertical chrome guide rods inside tower.
		for _, gz := range []float64{-0.11, 0.11} {
			mgymAddCylinder(layers.chrome,
				mgymVec3{cx, padH + 0.06, gz},
				mgymVec3{cx, H - 0.08, gz},
				0.012, 0.012, 10, 0, false, false, false)
		}

		// Stacked iron weight blocks with top accent head plate & selector pin.
		selectedIdx := stackCount / 2
		if selectedIdx >= stackCount {
			selectedIdx = stackCount - 1
		}
		for i := 0; i < stackCount; i++ {
			by := stackBaseY + float64(i)*(blockH+blockGap)
			if by+blockH > H-0.30 {
				break
			}
			target := layers.rubber
			if i == stackCount-1 {
				target = layers.accent
			}
			mgymAddBox(target, cx, by+blockH*0.5, 0, towerW*0.56, blockH, 0.30)
			if i == selectedIdx {
				// Chrome selector pin sticking out toward front.
				mgymAddCylinder(layers.chrome,
					mgymVec3{cx, by + blockH*0.5, 0.14},
					mgymVec3{cx, by + blockH*0.5, 0.22},
					0.008, 0.008, 8, 0, false, false, true)
				mgymAddCylinder(layers.accent,
					mgymVec3{cx, by + blockH*0.5, 0.21},
					mgymVec3{cx, by + blockH*0.5, 0.24},
					0.018, 0.018, 8, 0, false, true, true)
			}
		}

		// Adjustable pulley carriage on front inward column.
		carriageY := H * (0.48 + (rng.Float64()-0.5)*0.12)
		mgymAddBox(layers.accent, frontX, carriageY, D*0.36, colSize*1.42, 0.15, colSize*1.42)
		// Grooved pulley wheel at carriage and top of tower.
		wheelR := 0.055
		pulleySegs := mgymClampInt(segs, 12, 28)
		carriageWheelPos := mgymVec3{frontX - sx*0.075, carriageY, D*0.36 + 0.03}
		mgymAddCylinder(layers.chrome,
			mgymVec3{carriageWheelPos.x, carriageWheelPos.y, carriageWheelPos.z - 0.014},
			mgymVec3{carriageWheelPos.x, carriageWheelPos.y, carriageWheelPos.z + 0.014},
			wheelR, wheelR, pulleySegs, 0, false, true, true)
		mgymAddTorus(layers.frame, carriageWheelPos, mgymVec3{0, 0, 1}, wheelR, 0.010, pulleySegs, 6)

		topWheelPos := mgymVec3{cx, H - 0.10, 0}
		mgymAddCylinder(layers.chrome,
			mgymVec3{topWheelPos.x, topWheelPos.y, topWheelPos.z - 0.016},
			mgymVec3{topWheelPos.x, topWheelPos.y, topWheelPos.z + 0.016},
			wheelR*1.15, wheelR*1.15, pulleySegs, 0, false, true, true)

		// Steel cable strand routing from stack -> top pulley -> carriage -> hanging stirrup handle.
		stackTopY := stackBaseY + float64(stackCount)*(blockH+blockGap)
		if stackTopY > H-0.30 {
			stackTopY = H - 0.30
		}
		mgymAddCylinder(layers.chrome,
			mgymVec3{cx, stackTopY, 0},
			topWheelPos,
			0.0045, 0.0045, 6, 0, false, false, false)
		mgymAddCylinder(layers.chrome,
			topWheelPos,
			mgymVec3{frontX, H - 0.10, D * 0.36},
			0.0045, 0.0045, 6, 0, false, false, false)
		mgymAddCylinder(layers.chrome,
			mgymVec3{frontX, H - 0.10, D * 0.36},
			carriageWheelPos,
			0.0045, 0.0045, 6, 0, false, false, false)

		// Hanging stirrup D-handle descending inward from carriage pulley.
		handleTop := mgymVec3{carriageWheelPos.x - sx*0.14, carriageY - 0.18, carriageWheelPos.z + 0.04}
		mgymAddCylinder(layers.chrome, carriageWheelPos, handleTop, 0.0045, 0.0045, 6, 0, false, false, false)
		mgymAddCylinder(layers.rubber,
			mgymVec3{handleTop.x, handleTop.y + 0.02, handleTop.z},
			mgymVec3{handleTop.x, handleTop.y - 0.02, handleTop.z},
			0.020, 0.020, 8, 0, false, true, true)
		// Triangular stirrup strap + rubber grip bar.
		gripY := handleTop.y - 0.13
		gripL := mgymVec3{handleTop.x, gripY, handleTop.z - 0.065}
		gripR := mgymVec3{handleTop.x, gripY, handleTop.z + 0.065}
		mgymAddCylinder(layers.chrome, handleTop, gripL, 0.0055, 0.0055, 6, 0, false, false, false)
		mgymAddCylinder(layers.chrome, handleTop, gripR, 0.0055, 0.0055, 6, 0, false, false, false)
		mgymAddCylinder(layers.rubber, gripL, gripR, 0.015, 0.015, 10, 0, false, true, true)
	}

	// Overhead chin-up bridge connecting the two towers.
	bridgeY := H - 0.045
	mgymAddBox(layers.frame, 0, bridgeY, 0, W-towerW*0.8, 0.075, 0.095)
	mgymAddBox(layers.accent, 0, bridgeY-0.055, 0, (W-towerW)*0.45, 0.032, 0.045)
	// Angled multi-grip chin-up handles on the bridge.
	for _, sx := range []float64{-1, 1} {
		p0 := mgymVec3{sx * 0.24, bridgeY, 0.04}
		p1 := mgymVec3{sx * 0.34, bridgeY - 0.03, 0.20}
		mgymAddCylinder(layers.chrome, p0, p1, 0.016, 0.016, 10, 0, false, false, true)
		mgymAddCylinder(layers.rubber,
			mgymAdd(p0, mgymScale(mgymSub(p1, p0), 0.35)),
			p1,
			0.020, 0.020, 10, 0, false, true, true)
	}

	// Optional center utility bench when bench=true.
	if cfg.bench {
		mgymAddWeightBench(layers, 0, 0.08, 0.85, 0, segs)
	}
}

// mgymBuildDumbbells builds an angled 3-tier heavy steel dumbbell rack holding 6-8 pairs
// of graduated rubber-coated hex dumbbells with knurled chrome handles.
func mgymBuildDumbbells(cfg mgymNormalizedOpts, rng *mgymRNG, layers *mgymLayers) {
	rackW := cfg.width * 1.10
	rackD := cfg.depth * 0.45
	rackH := cfg.height * 0.46
	segs := cfg.segments

	footH := 0.024
	sideX := rackW * 0.46

	// Heavy A-frame steel side uprights + rubber feet.
	for _, sx := range []float64{-1, 1} {
		x := sx * sideX
		// Rubber foot pads grounded at Y = 0.
		mgymAddBox(layers.rubber, x, footH*0.5, rackD*0.42, 0.09, footH, 0.11)
		mgymAddBox(layers.rubber, x, footH*0.5, -rackD*0.42, 0.09, footH, 0.11)
		// Base runner bar.
		mgymAddBox(layers.frame, x, footH+0.030, 0, 0.065, 0.060, rackD*0.92)
		// Front angled leg & rear vertical/angled leg forming A-frame.
		mgymAddBeamBox(layers.frame,
			mgymVec3{x, footH + 0.04, rackD * 0.38},
			mgymVec3{x, rackH - 0.03, -rackD * 0.04},
			0.062, 0.062)
		mgymAddBeamBox(layers.frame,
			mgymVec3{x, footH + 0.04, -rackD * 0.38},
			mgymVec3{x, rackH - 0.03, -rackD * 0.18},
			0.062, 0.062)
		// Top side cap & accent badge plate.
		mgymAddBox(layers.accent, x, rackH-0.02, -rackD*0.11, 0.072, 0.055, rackD*0.24)
	}
	// Rear horizontal stabilizer crossbars.
	mgymAddBox(layers.frame, 0, footH+0.045, -rackD*0.36, rackW*0.92, 0.050, 0.050)
	mgymAddBox(layers.frame, 0, rackH*0.56, -rackD*0.28, rackW*0.92, 0.045, 0.045)

	// 3 angled steel tray shelves tilted forward at 14 degrees.
	tilt := 14.0 * math.Pi / 180.0
	cosT, sinT := math.Cos(tilt), math.Sin(tilt)
	ux := mgymVec3{1, 0, 0}
	uy := mgymVec3{0, cosT, sinT}
	uz := mgymVec3{0, -sinT, cosT}

	tierHeights := []float64{rackH * 0.24, rackH * 0.56, rackH * 0.86}
	tierZ := []float64{rackD * 0.14, rackD * 0.02, -rackD * 0.10}
	trayD := rackD * 0.38
	trayW := rackW * 0.94

	for ti := 0; ti < 3; ti++ {
		tc := mgymVec3{0, tierHeights[ti], tierZ[ti]}
		// Main angled tray deck.
		mgymAddOrientedBox(layers.frame, tc, ux, uy, uz, trayW, 0.022, trayD)
		// Rubber cradle strip on tray surface.
		cradleC := mgymAdd(tc, mgymScale(uy, 0.015))
		mgymAddOrientedBox(layers.rubber, cradleC, ux, uy, uz, trayW*0.97, 0.008, trayD*0.86)
		// Raised front lip guard (accent steel).
		lipC := mgymAdd(tc, mgymAdd(mgymScale(uz, trayD*0.5-0.012), mgymScale(uy, 0.026)))
		mgymAddOrientedBox(layers.accent, lipC, ux, uy, uz, trayW, 0.036, 0.018)
	}

	// Distribute 6 to 8 pairs (12 to 16 individual hex dumbbells) graduated bottom (heaviest) to top (lightest).
	totalPairs := 6 + cfg.plates/3
	if totalPairs > 8 {
		totalPairs = 8
	}
	// Tier distribution: bottom -> middle -> top.
	tierPairs := [3]int{2, 2, 2}
	if totalPairs == 7 {
		tierPairs = [3]int{2, 2, 3}
	} else if totalPairs == 8 {
		tierPairs = [3]int{2, 3, 3}
	}

	handleSegs := mgymClampInt(segs/2, 8, 20)
	pairIdx := 0
	for ti := 0; ti < 3; ti++ {
		nPairs := tierPairs[ti]
		nBalls := nPairs * 2
		usableW := trayW - 0.12
		tc := mgymVec3{0, tierHeights[ti], tierZ[ti]}

		for bi := 0; bi < nBalls; bi++ {
			// Weight graduation: heaviest at tier 0 left, lightest at tier 2 right.
			frac := float64(pairIdx) / float64(totalPairs-1)
			if bi%2 == 1 && bi+1 < nBalls {
				// Advance pair index after placing the second dumbbell of each pair.
			}
			// Size decreases smoothly with frac.
			headR := (0.088 - 0.036*frac) * mgymClampFloat(rackW/1.60, 0.75, 1.25)
			headThick := headR * 0.72
			handleLen := 0.125 + 0.015*(1.0-frac)
			handleR := 0.0165 - 0.0025*frac

			x := -usableW*0.5 + usableW*(float64(bi)+0.5)/float64(nBalls)
			// Rest dumbbell on top of tray cradle along tilted uz axis.
			dbCenter := mgymAdd(tc, mgymAdd(mgymScale(ux, x), mgymScale(uy, 0.019+headR*0.866)))
			rot := (rng.Float64() - 0.5) * 0.14

			pNeg := mgymAdd(dbCenter, mgymScale(uz, -handleLen*0.5))
			pPos := mgymAdd(dbCenter, mgymScale(uz, handleLen*0.5))
			// Knurled chrome handle with subtle ergonomic center swell.
			mgymAddCylinder(layers.chrome, pNeg, dbCenter, handleR, handleR*1.12, handleSegs, 0, false, false, false)
			mgymAddCylinder(layers.chrome, dbCenter, pPos, handleR*1.12, handleR, handleSegs, 0, false, false, false)

			// Twin flat-faceted hexagonal rubber-coated heads.
			for _, dir := range []float64{-1, 1} {
				hStart := mgymAdd(dbCenter, mgymScale(uz, dir*(handleLen*0.5)))
				hMid1 := mgymAdd(dbCenter, mgymScale(uz, dir*(handleLen*0.5+headThick*0.16)))
				hMid2 := mgymAdd(dbCenter, mgymScale(uz, dir*(handleLen*0.5+headThick*0.84)))
				hEnd := mgymAdd(dbCenter, mgymScale(uz, dir*(handleLen*0.5+headThick)))
				mgymAddCylinder(layers.rubber, hStart, hMid1, headR*0.84, headR, 6, rot, true, true, false)
				mgymAddCylinder(layers.rubber, hMid1, hMid2, headR, headR, 6, rot, true, false, false)
				mgymAddCylinder(layers.rubber, hMid2, hEnd, headR, headR*0.84, 6, rot, true, false, true)
				// Accent weight badge on outer hex face.
				badgeEnd := mgymAdd(dbCenter, mgymScale(uz, dir*(handleLen*0.5+headThick+0.004)))
				mgymAddCylinder(layers.accent, hEnd, badgeEnd, headR*0.36, headR*0.34, 6, rot, true, false, true)
			}

			if bi%2 == 1 {
				pairIdx++
			}
		}
	}
}

// mgymBuildCalisthenics builds an outdoor urban park steel calisthenics street-workout rig
// with high pull-up bars, Swedish ladder wall, and parallel dip bars on safety surfacing.
func mgymBuildCalisthenics(cfg mgymNormalizedOpts, rng *mgymRNG, layers *mgymLayers) {
	W := cfg.width * 1.85
	D := cfg.depth * 1.15
	H := cfg.height * 1.08
	segs := cfg.segments
	postSegs := mgymClampInt(segs, 10, 24)

	// Grounded outdoor rubber safety surfacing pad (Y = 0..matH).
	matH := 0.026
	mgymAddBox(layers.rubber, 0, matH*0.5, 0, W+0.45, matH, D+0.45)

	postR := 0.046
	barR := 0.018

	addPost := func(x, z, topY float64) {
		// Bolted accent base flange + chrome anchor bolts.
		mgymAddCylinder(layers.accent,
			mgymVec3{x, matH, z},
			mgymVec3{x, matH + 0.022, z},
			postR*2.1, postR*2.0, postSegs, 0, false, false, true)
		for bi := 0; bi < 4; bi++ {
			a := float64(bi)*math.Pi*0.5 + math.Pi*0.25
			bx := x + postR*1.55*math.Cos(a)
			bz := z + postR*1.55*math.Sin(a)
			mgymAddCylinder(layers.chrome,
				mgymVec3{bx, matH + 0.020, bz},
				mgymVec3{bx, matH + 0.042, bz},
				0.010, 0.010, 6, rng.Float64(), true, false, true)
		}
		// Main round steel post.
		mgymAddCylinder(layers.frame,
			mgymVec3{x, matH + 0.020, z},
			mgymVec3{x, topY, z},
			postR, postR, postSegs, 0, false, false, true)
		// Rounded rubber top cap.
		mgymAddCylinder(layers.rubber,
			mgymVec3{x, topY, z},
			mgymVec3{x, topY + 0.018, z},
			postR*1.04, postR*0.86, postSegs, 0, false, false, true)
	}

	addClampedBar := func(p0, p1 mgymVec3) {
		mgymAddCylinder(layers.chrome, p0, p1, barR, barR, mgymClampInt(segs/2, 8, 20), 0, false, true, true)
		dir := mgymUnit(mgymSub(p1, p0))
		// Clamp collars at both ends.
		mgymAddCylinder(layers.accent, p0, mgymAdd(p0, mgymScale(dir, 0.065)), postR*1.12, postR*1.12, 12, 0, false, true, true)
		mgymAddCylinder(layers.accent, mgymAdd(p1, mgymScale(dir, -0.065)), p1, postR*1.12, postR*1.12, 12, 0, false, true, true)
	}

	// Section 1 (Left-Center): High pull-up bar bay + freestyle mid bar.
	xLeft := -W * 0.44
	xMid := -W * 0.04
	xRight := W * 0.44
	zRear := -D * 0.24
	zFront := D * 0.24

	addPost(xLeft, zRear, H)
	addPost(xMid, zRear, H)
	addPost(xLeft, zFront, H*0.88)

	// High pull-up bar (rear bay) & freestyle bar (left side bay).
	addClampedBar(mgymVec3{xLeft, H - 0.14, zRear}, mgymVec3{xMid, H - 0.14, zRear})
	addClampedBar(mgymVec3{xLeft, H*0.88 - 0.12, zRear}, mgymVec3{xLeft, H*0.88 - 0.12, zFront})
	// Overhead monkey-bar ladder rungs between left-mid bay.
	addPost(xMid, zFront, H*0.88)
	addClampedBar(mgymVec3{xLeft, H*0.88 - 0.12, zFront}, mgymVec3{xMid, H*0.88 - 0.12, zFront})
	for ri := 1; ri <= 4; ri++ {
		rx := xLeft + (xMid-xLeft)*float64(ri)/5.0
		mgymAddCylinder(layers.chrome,
			mgymVec3{rx, H*0.88 - 0.12, zRear},
			mgymVec3{rx, H*0.88 - 0.12, zFront},
			barR*0.88, barR*0.88, 10, 0, false, false, false)
	}

	// Section 2 (Right-Rear): Swedish ladder wall.
	swLeft := xMid + W*0.14
	swRight := xRight
	addPost(swLeft, zRear, H*0.96)
	addPost(swRight, zRear, H*0.96)
	rungCount := 8
	for ri := 0; ri < rungCount; ri++ {
		ry := matH + 0.28 + (H*0.84-0.28)*float64(ri)/float64(rungCount-1)
		addClampedBar(mgymVec3{swLeft, ry, zRear}, mgymVec3{swRight, ry, zRear})
	}

	// Section 3 (Front-Right): Parallel dip bars.
	dipY := matH + H*0.52
	dipSpread := 0.56
	dipZ0 := zFront - 0.22
	dipZ1 := zFront + 0.22
	dipX0 := swLeft + 0.04
	dipX1 := swRight - 0.04
	for _, dz := range []float64{dipZ0, dipZ1} {
		if math.Abs(dipZ1-dipZ0) < dipSpread*0.6 {
			// Keep dip rails well separated.
		}
		// Vertical support legs.
		mgymAddCylinder(layers.frame, mgymVec3{dipX0, matH, dz}, mgymVec3{dipX0, dipY, dz}, postR*0.72, postR*0.72, 12, 0, false, false, true)
		mgymAddCylinder(layers.frame, mgymVec3{dipX1, matH, dz}, mgymVec3{dipX1, dipY, dz}, postR*0.72, postR*0.72, 12, 0, false, false, true)
		mgymAddCylinder(layers.accent, mgymVec3{dipX0, matH, dz}, mgymVec3{dipX0, matH + 0.02, dz}, postR*1.4, postR*1.3, 10, 0, false, false, true)
		mgymAddCylinder(layers.accent, mgymVec3{dipX1, matH, dz}, mgymVec3{dipX1, matH + 0.02, dz}, postR*1.4, postR*1.3, 10, 0, false, false, true)
		// Horizontal chrome dip rail with rubber grip sleeves.
		mgymAddCylinder(layers.chrome, mgymVec3{dipX0 - 0.06, dipY, dz}, mgymVec3{dipX1 + 0.06, dipY, dz}, barR*1.15, barR*1.15, 12, 0, false, true, true)
		mgymAddCylinder(layers.rubber,
			mgymVec3{dipX0 + (dipX1-dipX0)*0.22, dipY, dz},
			mgymVec3{dipX0 + (dipX1-dipX0)*0.78, dipY, dz},
			barR*1.35, barR*1.35, 12, 0, false, true, true)
	}

	// Optional angled ab/core workout bench when bench=true.
	if cfg.bench {
		abX := xLeft + (xMid-xLeft)*0.5
		abZ := zFront + 0.14
		mgymAddBox(layers.frame, abX, matH+0.18, abZ-0.25, 0.055, 0.36, 0.055)
		mgymAddBox(layers.frame, abX, matH+0.09, abZ+0.25, 0.055, 0.18, 0.055)
		ux := mgymVec3{1, 0, 0}
		ang := 16.0 * math.Pi / 180.0
		uy := mgymVec3{0, math.Cos(ang), math.Sin(ang)}
		uz := mgymVec3{0, -math.Sin(ang), math.Cos(ang)}
		mgymAddOrientedBox(layers.pad, mgymVec3{abX, matH + 0.28, abZ}, ux, uy, uz, 0.34, 0.055, 0.92)
	}
}

// mgymBuildCardio builds a modern commercial motorized running treadmill with tilted glowing LED
// console paired beside a sleek flywheel stationary spin bike on a rubber gym mat.
func mgymBuildCardio(cfg mgymNormalizedOpts, rng *mgymRNG, layers *mgymLayers) {
	totalW := cfg.width * 1.35
	totalD := cfg.depth * 1.25
	refH := cfg.height * 0.68
	segs := cfg.segments

	// Grounded rubber floor mat (Y = 0..matH).
	matH := 0.018
	mgymAddBox(layers.rubber, 0, matH*0.5, 0, totalW+0.26, matH, totalD+0.22)

	// --- Left Machine: Motorized Running Treadmill ---
	tmX := -totalW * 0.22
	tmW := totalW * 0.46
	tmL := totalD * 0.96
	deckSlope := (3.5 + rng.Float64()*2.5) * math.Pi / 180.0
	cosS, sinS := math.Cos(deckSlope), math.Sin(deckSlope)
	ux := mgymVec3{1, 0, 0}
	uy := mgymVec3{0, cosS, sinS}
	uz := mgymVec3{0, -sinS, cosS}

	// Front & rear rubber support feet / incline lift struts.
	mgymAddBox(layers.rubber, tmX, matH+0.025, tmL*0.44, tmW*0.88, 0.050, 0.09)
	mgymAddBox(layers.frame, tmX, matH+0.075, -tmL*0.36, tmW*0.78, 0.15, 0.14)

	// Sloped heavy steel running deck & recessed matte rubber belt.
	deckCenter := mgymVec3{tmX, matH + 0.135, 0.04}
	mgymAddOrientedBox(layers.frame, deckCenter, ux, uy, uz, tmW, 0.095, tmL*0.84)
	beltCenter := mgymAdd(deckCenter, mgymScale(uy, 0.046))
	mgymAddOrientedBox(layers.rubber, beltCenter, ux, uy, uz, tmW*0.74, 0.016, tmL*0.78)
	// Side foot rails with red safety trim strips.
	for _, sx := range []float64{-1, 1} {
		railC := mgymAdd(deckCenter, mgymAdd(mgymScale(ux, sx*tmW*0.43), mgymScale(uy, 0.052)))
		mgymAddOrientedBox(layers.accent, railC, ux, uy, uz, tmW*0.08, 0.012, tmL*0.78)
	}
	// Rear belt tension roller.
	rollerPos := mgymAdd(deckCenter, mgymScale(uz, tmL*0.43))
	mgymAddCylinder(layers.chrome,
		mgymAdd(rollerPos, mgymVec3{-tmW * 0.38, 0, 0}),
		mgymAdd(rollerPos, mgymVec3{tmW * 0.38, 0, 0}),
		0.032, 0.032, mgymClampInt(segs/2, 8, 20), 0, false, true, true)

	// Sculpted front motor hood.
	hoodZ := -tmL * 0.38
	mgymAddBox(layers.frame, tmX, matH+0.21, hoodZ, tmW*0.96, 0.19, tmL*0.20)
	mgymAddBox(layers.accent, tmX, matH+0.305, hoodZ, tmW*0.72, 0.018, tmL*0.14)

	// Twin angled upright masts & safety handrails.
	consoleY := matH + refH*0.84
	consoleZ := -tmL * 0.30
	for _, sx := range []float64{-1, 1} {
		mx := tmX + sx*(tmW*0.44)
		pBot := mgymVec3{mx, matH + 0.18, hoodZ + 0.04}
		pTop := mgymVec3{mx, consoleY, consoleZ}
		mgymAddBeamBox(layers.frame, pBot, pTop, 0.068, 0.088)
		// Sweeping side handrail extending back along runner zone.
		railStart := mgymVec3{mx, consoleY - 0.16, consoleZ + 0.04}
		railEnd := mgymVec3{mx, consoleY - 0.24, consoleZ + tmL*0.34}
		mgymAddCylinder(layers.frame, railStart, railEnd, 0.024, 0.024, 12, 0, false, true, true)
		mgymAddCylinder(layers.rubber,
			mgymAdd(railStart, mgymScale(mgymSub(railEnd, railStart), 0.15)),
			mgymAdd(railStart, mgymScale(mgymSub(railEnd, railStart), 0.85)),
			0.028, 0.028, 12, 0, false, true, true)
	}
	// Front heart-rate crossbar with chrome pulse plates.
	hrY := consoleY - 0.16
	hrZ := consoleZ + 0.11
	mgymAddCylinder(layers.frame,
		mgymVec3{tmX - tmW*0.44, hrY, hrZ},
		mgymVec3{tmX + tmW*0.44, hrY, hrZ},
		0.020, 0.020, 10, 0, false, false, false)
	for _, sx := range []float64{-1, 1} {
		mgymAddCylinder(layers.chrome,
			mgymVec3{tmX + sx*0.14, hrY, hrZ},
			mgymVec3{tmX + sx*0.28, hrY, hrZ},
			0.022, 0.022, 10, 0, false, true, true)
	}

	// Tilted commercial LED console housing & glowing display screen.
	conTilt := 32.0 * math.Pi / 180.0
	cCos, cSin := math.Cos(conTilt), math.Sin(conTilt)
	cuy := mgymVec3{0, cCos, cSin}
	cuz := mgymVec3{0, -cSin, cCos}
	conCenter := mgymVec3{tmX, consoleY + 0.06, consoleZ - 0.02}
	mgymAddOrientedBox(layers.frame, conCenter, ux, cuy, cuz, tmW*0.94, 0.085, 0.36)
	// Glowing emissive LED screen inset facing the runner (+cuy).
	ledCenter := mgymAdd(conCenter, mgymScale(cuy, 0.044))
	mgymAddOrientedBox(layers.console, ledCenter, ux, cuy, cuz, tmW*0.64, 0.012, 0.22)
	// Accent emergency stop key & side bottle tray trim.
	stopCenter := mgymAdd(conCenter, mgymAdd(mgymScale(cuy, 0.048), mgymScale(cuz, 0.135)))
	mgymAddOrientedBox(layers.accent, stopCenter, ux, cuy, cuz, 0.075, 0.018, 0.042)

	// --- Right Machine: Flywheel Stationary Spin Bike ---
	bkX := totalW * 0.29
	bkW := totalW * 0.28
	bkL := totalD * 0.62
	wheelSegs := mgymClampInt(segs, 14, 32)

	// Front and rear steel stabilizer bars with rubber leveling feet.
	for _, sz := range []float64{-bkL * 0.44, bkL * 0.44} {
		mgymAddBox(layers.frame, bkX, matH+0.036, sz, bkW, 0.048, 0.056)
		for _, sx := range []float64{-1, 1} {
			mgymAddCylinder(layers.rubber,
				mgymVec3{bkX + sx*bkW*0.46, matH, sz},
				mgymVec3{bkX + sx*bkW*0.46, matH + 0.025, sz},
				0.026, 0.026, 10, 0, false, false, true)
		}
	}
	// Front transport wheels.
	for _, sx := range []float64{-1, 1} {
		mgymAddCylinder(layers.accent,
			mgymVec3{bkX + sx*bkW*0.42 - 0.012, matH + 0.036, -bkL*0.44 - 0.035},
			mgymVec3{bkX + sx*bkW*0.42 + 0.012, matH + 0.036, -bkL*0.44 - 0.035},
			0.032, 0.032, 12, 0, false, true, true)
	}

	// Sleek A-frame steel bike chassis.
	bbPos := mgymVec3{bkX, matH + 0.34, 0.08}
	hubPos := mgymVec3{bkX, matH + 0.42, -bkL * 0.34}
	headTop := mgymVec3{bkX, matH + 0.74, -bkL * 0.26}
	seatJoint := mgymVec3{bkX, matH + 0.72, bkL * 0.26}
	rearFoot := mgymVec3{bkX, matH + 0.05, bkL * 0.42}
	frontFoot := mgymVec3{bkX, matH + 0.05, -bkL * 0.42}

	mgymAddBeamBox(layers.frame, frontFoot, headTop, 0.052, 0.068)
	mgymAddBeamBox(layers.frame, rearFoot, seatJoint, 0.052, 0.068)
	mgymAddBeamBox(layers.frame, bbPos, headTop, 0.055, 0.072)
	mgymAddBeamBox(layers.frame, bbPos, seatJoint, 0.050, 0.064)
	mgymAddBeamBox(layers.frame, hubPos, bbPos, 0.044, 0.055)
	// Accent belt-guard shroud along right side.
	mgymAddBox(layers.accent, bkX+0.048, matH+0.38, -0.06, 0.022, 0.14, bkL*0.42)

	// Heavy front flywheel (machined chrome rim + dark inner disc + red resistance caliper).
	flyR := 0.225
	mgymAddCylinder(layers.frame,
		mgymVec3{bkX - 0.018, hubPos.y, hubPos.z},
		mgymVec3{bkX + 0.018, hubPos.y, hubPos.z},
		flyR*0.86, flyR*0.86, wheelSegs, 0, false, true, true)
	mgymAddTorus(layers.chrome, hubPos, mgymVec3{1, 0, 0}, flyR*0.92, 0.026, wheelSegs, 8)
	// Resistance brake pad & top tension knob.
	mgymAddBox(layers.accent, bkX, hubPos.y+flyR+0.025, hubPos.z+0.02, 0.075, 0.045, 0.09)
	mgymAddCylinder(layers.accent,
		mgymVec3{bkX, headTop.y - 0.04, headTop.z + 0.04},
		mgymVec3{bkX, headTop.y + 0.04, headTop.z + 0.04},
		0.024, 0.028, 12, 0, false, true, true)

	// Crankset, chrome pedal arms, and caged pedals.
	mgymAddCylinder(layers.chrome,
		mgymVec3{bkX - 0.085, bbPos.y, bbPos.z},
		mgymVec3{bkX + 0.085, bbPos.y, bbPos.z},
		0.022, 0.022, 12, 0, false, true, true)
	crankAngle := 0.35 + rng.Float64()*0.8
	crankLen := 0.165
	for _, side := range []float64{-1, 1} {
		ang := crankAngle
		if side < 0 {
			ang += math.Pi
		}
		px := bkX + side*0.095
		pedalPos := mgymVec3{px, bbPos.y + crankLen*math.Sin(ang), bbPos.z + crankLen*math.Cos(ang)}
		mgymAddBeamBox(layers.chrome, mgymVec3{px, bbPos.y, bbPos.z}, pedalPos, 0.018, 0.026)
		mgymAddBox(layers.rubber, px+side*0.045, pedalPos.y, pedalPos.z, 0.085, 0.024, 0.115)
	}

	// Adjustable chrome seat post & ergonomic leather saddle.
	saddlePos := mgymVec3{bkX, matH + refH*0.66, bkL * 0.30}
	mgymAddCylinder(layers.chrome, seatJoint, saddlePos, 0.018, 0.018, 12, 0, false, false, true)
	mgymAddBox(layers.pad, bkX, saddlePos.y+0.025, saddlePos.z+0.01, 0.165, 0.048, 0.25)
	mgymAddBox(layers.pad, bkX, saddlePos.y+0.024, saddlePos.z-0.11, 0.075, 0.040, 0.12)

	// Adjustable chrome handlebar stem, multi-position drop handlebars, and compact LED cadence monitor.
	barStemTop := mgymVec3{bkX, matH + refH*0.72, -bkL * 0.26}
	mgymAddCylinder(layers.chrome, headTop, barStemTop, 0.018, 0.018, 12, 0, false, false, true)
	mgymAddCylinder(layers.rubber,
		mgymVec3{bkX - bkW*0.44, barStemTop.y, barStemTop.z},
		mgymVec3{bkX + bkW*0.44, barStemTop.y, barStemTop.z},
		0.017, 0.017, 12, 0, false, true, true)
	for _, sx := range []float64{-1, 1} {
		mgymAddCylinder(layers.rubber,
			mgymVec3{bkX + sx*bkW*0.42, barStemTop.y, barStemTop.z},
			mgymVec3{bkX + sx*bkW*0.38, barStemTop.y + 0.05, barStemTop.z - 0.18},
			0.017, 0.017, 10, 0, false, true, true)
	}
	// Compact glowing LED cadence display on spin bike handlebars.
	mgymAddOrientedBox(layers.frame, mgymVec3{bkX, barStemTop.y + 0.055, barStemTop.z - 0.04}, ux, cuy, cuz, 0.13, 0.026, 0.10)
	mgymAddOrientedBox(layers.console, mgymVec3{bkX, barStemTop.y + 0.069, barStemTop.z - 0.036}, ux, cuy, cuz, 0.10, 0.008, 0.072)
}

func mgymNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mgymRNG struct {
	state uint64
}

func mgymNewRNG(seed int64) *mgymRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgymRNG{state: s}
}

func (r *mgymRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgymRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mgymClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mgymClampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mgymCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgymCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgymCleanZero(v[0]), mgymCleanZero(v[1]), mgymCleanZero(v[2])}
}

func mgymIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgymParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mgymSRGBToLinear(float64(r) / 255.0),
		mgymSRGBToLinear(float64(g) / 255.0),
		mgymSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mgymSRGBToLinear(c float64) float64 {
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

func mgymWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgym-*.tmp")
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
