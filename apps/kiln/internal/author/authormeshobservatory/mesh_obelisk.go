package authormeshobservatory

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
	moblDefaultPreset          = "egyptian"
	moblDefaultHeight          = 6.0
	moblDefaultBaseWidth       = 1.10
	moblDefaultTopWidth        = 0.68
	moblDefaultPedestalHeight  = 0.95
	moblDefaultPyramidionRatio = 0.14
	moblDefaultRuneBands       = 4
	moblDefaultDamage          = 0.0
	moblDefaultSeed            = int64(1)

	moblMinPyramidionRatio = 0.05
	moblMaxPyramidionRatio = 0.40
	moblMaxRuneBands       = 16
	moblMaxPedestalFrac    = 0.65
)

// MeshObeliskOptions configures BuildMeshObelisk and WriteMeshObeliskGLB.
type MeshObeliskOptions struct {
	Preset          string
	Height          float64
	BaseWidth       float64
	TopWidth        float64
	PedestalHeight  float64
	PyramidionRatio float64
	RuneBands       int
	Damage          float64
	Seed            int64
	StoneColor      string
	CapColor        string
	GlowColor       string
	PedestalColor   string
}

// DefaultMeshObeliskOptions returns the default landmark obelisk generator options.
func DefaultMeshObeliskOptions() MeshObeliskOptions {
	return MeshObeliskOptions{
		Preset:          moblDefaultPreset,
		Height:          moblDefaultHeight,
		BaseWidth:       moblDefaultBaseWidth,
		TopWidth:        moblDefaultTopWidth,
		PedestalHeight:  moblDefaultPedestalHeight,
		PyramidionRatio: moblDefaultPyramidionRatio,
		RuneBands:       moblDefaultRuneBands,
		Damage:          moblDefaultDamage,
		Seed:            moblDefaultSeed,
	}
}

// MeshObeliskReport summarizes a BuildMeshObelisk or WriteMeshObeliskGLB run.
type MeshObeliskReport struct {
	Output          string     `json:"output,omitempty"`
	Preset          string     `json:"preset"`
	Height          float64    `json:"height"`
	BaseWidth       float64    `json:"baseWidth"`
	TopWidth        float64    `json:"topWidth"`
	PedestalHeight  float64    `json:"pedestalHeight"`
	PyramidionRatio float64    `json:"pyramidionRatio"`
	RuneBands       int        `json:"runeBands"`
	Damage          float64    `json:"damage"`
	Vertices        int        `json:"vertices"`
	Triangles       int        `json:"triangles"`
	Submeshes       int        `json:"submeshes"`
	BoundsMin       [3]float64 `json:"boundsMin"`
	BoundsMax       [3]float64 `json:"boundsMax"`
}

type moblPalette struct {
	stoneHex    string
	pedestalHex string
	capHex      string
	glowHex     string

	stoneRough    float32
	stoneMetal    float32
	pedestalRough float32
	pedestalMetal float32
	capRough      float32
	capMetal      float32
	glowRough     float32
	glowGain      float32
}

func moblPresetPalette(preset string) moblPalette {
	switch preset {
	case "runic":
		return moblPalette{
			stoneHex:      "#363c42",
			pedestalHex:   "#4a5244",
			capHex:        "#7a6a52",
			glowHex:       "#2ce8b5",
			stoneRough:    0.84,
			stoneMetal:    0.05,
			pedestalRough: 0.88,
			pedestalMetal: 0.03,
			capRough:      0.46,
			capMetal:      0.74,
			glowRough:     0.18,
			glowGain:      2.4,
		}
	case "scifi":
		return moblPalette{
			stoneHex:      "#1a1e26",
			pedestalHex:   "#262d38",
			capHex:        "#6c7a8c",
			glowHex:       "#18d8ff",
			stoneRough:    0.28,
			stoneMetal:    0.64,
			pedestalRough: 0.34,
			pedestalMetal: 0.72,
			capRough:      0.22,
			capMetal:      0.88,
			glowRough:     0.14,
			glowGain:      2.8,
		}
	case "ruined":
		return moblPalette{
			stoneHex:      "#9c8e78",
			pedestalHex:   "#7c7160",
			capHex:        "#8c7448",
			glowHex:       "#d88a32",
			stoneRough:    0.88,
			stoneMetal:    0.03,
			pedestalRough: 0.90,
			pedestalMetal: 0.02,
			capRough:      0.54,
			capMetal:      0.66,
			glowRough:     0.26,
			glowGain:      1.2,
		}
	case "pylon":
		return moblPalette{
			stoneHex:      "#2c2840",
			pedestalHex:   "#484454",
			capHex:        "#d4ae52",
			glowHex:       "#78e4ff",
			stoneRough:    0.42,
			stoneMetal:    0.20,
			pedestalRough: 0.68,
			pedestalMetal: 0.14,
			capRough:      0.20,
			capMetal:      0.92,
			glowRough:     0.12,
			glowGain:      2.8,
		}
	default: // egyptian
		return moblPalette{
			stoneHex:      "#b89474",
			pedestalHex:   "#9e8264",
			capHex:        "#e0b84c",
			glowHex:       "#f0be52",
			stoneRough:    0.74,
			stoneMetal:    0.04,
			pedestalRough: 0.80,
			pedestalMetal: 0.03,
			capRough:      0.22,
			capMetal:      0.92,
			glowRough:     0.22,
			glowGain:      1.35,
		}
	}
}

type moblNormalizedOpts struct {
	preset          string
	height          float64
	baseWidth       float64
	topWidth        float64
	pedestalHeight  float64
	pyramidionRatio float64
	runeBands       int
	damage          float64
	seed            int64
	palette         moblPalette
	stoneColor      [3]float64
	pedestalColor   [3]float64
	capColor        [3]float64
	glowColor       [3]float64
}

func moblNormalizeOptions(opts MeshObeliskOptions) (moblNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = moblDefaultPreset
	}
	switch preset {
	case "egyptian", "runic", "scifi", "ruined", "pylon":
	default:
		return moblNormalizedOpts{}, fmt.Errorf("gen mesh obelisk: unsupported preset %q (want egyptian, runic, scifi, ruined, or pylon)", opts.Preset)
	}

	if !moblIsFinite(opts.Height) || opts.Height <= 0 {
		return moblNormalizedOpts{}, fmt.Errorf("gen mesh obelisk: height must be finite and > 0, got %v", opts.Height)
	}
	if !moblIsFinite(opts.BaseWidth) || opts.BaseWidth <= 0 {
		return moblNormalizedOpts{}, fmt.Errorf("gen mesh obelisk: base-width must be finite and > 0, got %v", opts.BaseWidth)
	}
	if !moblIsFinite(opts.TopWidth) || opts.TopWidth <= 0 {
		return moblNormalizedOpts{}, fmt.Errorf("gen mesh obelisk: top-width must be finite and > 0, got %v", opts.TopWidth)
	}
	if opts.TopWidth > opts.BaseWidth {
		return moblNormalizedOpts{}, fmt.Errorf("gen mesh obelisk: top-width (%v) must be <= base-width (%v)", opts.TopWidth, opts.BaseWidth)
	}
	if !moblIsFinite(opts.PedestalHeight) || opts.PedestalHeight < 0 || opts.PedestalHeight >= opts.Height*moblMaxPedestalFrac {
		return moblNormalizedOpts{}, fmt.Errorf("gen mesh obelisk: pedestal-height must be in [0, %.2f), got %v", opts.Height*moblMaxPedestalFrac, opts.PedestalHeight)
	}
	if !moblIsFinite(opts.PyramidionRatio) || opts.PyramidionRatio < moblMinPyramidionRatio || opts.PyramidionRatio > moblMaxPyramidionRatio {
		return moblNormalizedOpts{}, fmt.Errorf("gen mesh obelisk: pyramidion-ratio must be in [%.2f, %.2f], got %v", moblMinPyramidionRatio, moblMaxPyramidionRatio, opts.PyramidionRatio)
	}
	if opts.RuneBands < 0 || opts.RuneBands > moblMaxRuneBands {
		return moblNormalizedOpts{}, fmt.Errorf("gen mesh obelisk: rune-bands must be in [0, %d], got %d", moblMaxRuneBands, opts.RuneBands)
	}
	if !moblIsFinite(opts.Damage) || opts.Damage < 0 || opts.Damage > 1 {
		return moblNormalizedOpts{}, fmt.Errorf("gen mesh obelisk: damage must be in [0, 1], got %v", opts.Damage)
	}

	pal := moblPresetPalette(preset)

	resolveColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := moblParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := resolveColor(opts.StoneColor, pal.stoneHex, "stone-color")
	if err != nil {
		return moblNormalizedOpts{}, err
	}
	pedestalColor, err := resolveColor(opts.PedestalColor, pal.pedestalHex, "pedestal-color")
	if err != nil {
		return moblNormalizedOpts{}, err
	}
	capColor, err := resolveColor(opts.CapColor, pal.capHex, "cap-color")
	if err != nil {
		return moblNormalizedOpts{}, err
	}
	glowColor, err := resolveColor(opts.GlowColor, pal.glowHex, "glow-color")
	if err != nil {
		return moblNormalizedOpts{}, err
	}

	return moblNormalizedOpts{
		preset:          preset,
		height:          opts.Height,
		baseWidth:       opts.BaseWidth,
		topWidth:        opts.TopWidth,
		pedestalHeight:  opts.PedestalHeight,
		pyramidionRatio: opts.PyramidionRatio,
		runeBands:       opts.RuneBands,
		damage:          opts.Damage,
		seed:            opts.Seed,
		palette:         pal,
		stoneColor:      stoneColor,
		pedestalColor:   pedestalColor,
		capColor:        capColor,
		glowColor:       glowColor,
	}, nil
}

// BuildMeshObelisk constructs a deterministic procedural landmark obelisk, monolith, or pylon model.
func BuildMeshObelisk(opts MeshObeliskOptions) (*scenemodel.Built, MeshObeliskReport, error) {
	cfg, err := moblNormalizeOptions(opts)
	if err != nil {
		return nil, MeshObeliskReport{}, err
	}

	stone := &moblSubmesh{}
	pedestal := &moblSubmesh{}
	capMesh := &moblSubmesh{}
	glow := &moblSubmesh{}
	rng := moblNewRNG(cfg.seed)

	switch cfg.preset {
	case "egyptian":
		moblBuildEgyptian(cfg, rng, stone, pedestal, capMesh, glow)
	case "runic":
		moblBuildRunic(cfg, rng, stone, pedestal, capMesh, glow)
	case "scifi":
		moblBuildSciFi(cfg, rng, stone, pedestal, capMesh, glow)
	case "ruined":
		moblBuildRuined(cfg, rng, stone, pedestal, capMesh, glow)
	case "pylon":
		moblBuildPylon(cfg, rng, stone, pedestal, capMesh, glow)
	}

	pal := cfg.palette
	stoneMat := scenemodel.Material{
		Name: "obelisk_stone",
		BaseColor: math3d.Vec4{
			X: float32(cfg.stoneColor[0]),
			Y: float32(cfg.stoneColor[1]),
			Z: float32(cfg.stoneColor[2]),
			W: 1.0,
		},
		Roughness: pal.stoneRough,
		Metallic:  pal.stoneMetal,
	}
	pedestalMat := scenemodel.Material{
		Name: "obelisk_pedestal",
		BaseColor: math3d.Vec4{
			X: float32(cfg.pedestalColor[0]),
			Y: float32(cfg.pedestalColor[1]),
			Z: float32(cfg.pedestalColor[2]),
			W: 1.0,
		},
		Roughness: pal.pedestalRough,
		Metallic:  pal.pedestalMetal,
	}
	capMat := scenemodel.Material{
		Name: "obelisk_cap",
		BaseColor: math3d.Vec4{
			X: float32(cfg.capColor[0]),
			Y: float32(cfg.capColor[1]),
			Z: float32(cfg.capColor[2]),
			W: 1.0,
		},
		Roughness: pal.capRough,
		Metallic:  pal.capMetal,
	}
	glowMat := scenemodel.Material{
		Name: "obelisk_glow",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glowColor[0]),
			Y: float32(cfg.glowColor[1]),
			Z: float32(cfg.glowColor[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(cfg.glowColor[0]) * pal.glowGain,
			Y: float32(cfg.glowColor[1]) * pal.glowGain,
			Z: float32(cfg.glowColor[2]) * pal.glowGain,
		},
		Roughness: pal.glowRough,
		Metallic:  0.10,
	}

	type moblSlot struct {
		sub *moblSubmesh
		mat scenemodel.Material
	}
	slots := []moblSlot{
		{stone, stoneMat},
		{pedestal, pedestalMat},
		{capMesh, capMat},
		{glow, glowMat},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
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
	node := scene3d.NewNode("obelisk")
	if err := root.AddChild(node); err != nil {
		return nil, MeshObeliskReport{}, fmt.Errorf("gen mesh obelisk: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"obelisk": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "obelisk",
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

	rep := MeshObeliskReport{
		Preset:          cfg.preset,
		Height:          cfg.height,
		BaseWidth:       cfg.baseWidth,
		TopWidth:        cfg.topWidth,
		PedestalHeight:  cfg.pedestalHeight,
		PyramidionRatio: cfg.pyramidionRatio,
		RuneBands:       cfg.runeBands,
		Damage:          cfg.damage,
		Vertices:        totalVerts,
		Triangles:       totalTris,
		Submeshes:       len(parts),
		BoundsMin:       moblCleanVec3(bMin),
		BoundsMax:       moblCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshObeliskGLB generates a procedural obelisk/monolith/pylon landmark and writes it atomically to outPath.
func WriteMeshObeliskGLB(outPath string, opts MeshObeliskOptions) (MeshObeliskReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshObeliskReport{}, errors.New("gen mesh obelisk: output path is required")
	}

	built, rep, err := BuildMeshObelisk(opts)
	if err != nil {
		return MeshObeliskReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshObeliskReport{}, fmt.Errorf("gen mesh obelisk: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshObeliskReport{}, fmt.Errorf("gen mesh obelisk: mkdir: %w", err)
	}
	if err := moblWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshObeliskReport{}, fmt.Errorf("gen mesh obelisk: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// moblSubmesh accumulates indexed triangles with outward unit normals and finite UVs.
type moblSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *moblSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = moblNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *moblSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *moblSubmesh) AddFlatTri(a, b, c moblVec3, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := moblTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

func (m *moblSubmesh) AddFlatQuad(a, b, c, d moblVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := moblTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type moblVec3 struct {
	x, y, z float64
}

func moblAdd(a, b moblVec3) moblVec3 { return moblVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func moblSub(a, b moblVec3) moblVec3 { return moblVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func moblScale(a moblVec3, s float64) moblVec3 { return moblVec3{a.x * s, a.y * s, a.z * s} }

func moblCross(a, b moblVec3) moblVec3 {
	return moblVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func moblUnit(a moblVec3) moblVec3 {
	nx, ny, nz := moblNormalize3(a.x, a.y, a.z)
	return moblVec3{nx, ny, nz}
}

func moblOrthoBasis(axis moblVec3) (moblVec3, moblVec3, moblVec3) {
	w := moblUnit(axis)
	ref := moblVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = moblVec3{1, 0, 0}
	}
	u := moblUnit(moblCross(ref, w))
	v := moblUnit(moblCross(w, u))
	return u, v, w
}

// moblXform is a rigid local-to-world transform (orthonormal basis + translation).
type moblXform struct {
	origin moblVec3
	rx     moblVec3
	ry     moblVec3
	rz     moblVec3
}

func moblIdentityXform() moblXform {
	return moblXform{
		rx: moblVec3{1, 0, 0},
		ry: moblVec3{0, 1, 0},
		rz: moblVec3{0, 0, 1},
	}
}

func moblMakeXformEuler(origin moblVec3, rotX, rotY, rotZ float64) moblXform {
	rot := func(v moblVec3) moblVec3 {
		// Apply Z, then X, then Y.
		cz, sz := math.Cos(rotZ), math.Sin(rotZ)
		v = moblVec3{v.x*cz - v.y*sz, v.x*sz + v.y*cz, v.z}
		cx, sx := math.Cos(rotX), math.Sin(rotX)
		v = moblVec3{v.x, v.y*cx - v.z*sx, v.y*sx + v.z*cx}
		cy, sy := math.Cos(rotY), math.Sin(rotY)
		v = moblVec3{v.x*cy + v.z*sy, v.y, -v.x*sy + v.z*cy}
		return v
	}
	return moblXform{
		origin: origin,
		rx:     rot(moblVec3{1, 0, 0}),
		ry:     rot(moblVec3{0, 1, 0}),
		rz:     rot(moblVec3{0, 0, 1}),
	}
}

func (xf moblXform) Pt(p moblVec3) moblVec3 {
	return moblVec3{
		x: xf.origin.x + xf.rx.x*p.x + xf.ry.x*p.y + xf.rz.x*p.z,
		y: xf.origin.y + xf.rx.y*p.x + xf.ry.y*p.y + xf.rz.y*p.z,
		z: xf.origin.z + xf.rx.z*p.x + xf.ry.z*p.y + xf.rz.z*p.z,
	}
}

func (xf moblXform) Dir(d moblVec3) moblVec3 {
	return moblUnit(moblVec3{
		x: xf.rx.x*d.x + xf.ry.x*d.y + xf.rz.x*d.z,
		y: xf.rx.y*d.x + xf.ry.y*d.y + xf.rz.y*d.z,
		z: xf.rx.z*d.x + xf.ry.z*d.y + xf.rz.z*d.z,
	})
}

// moblSquareRing returns a CCW (viewed from +Y) polygon ring of a rectangle with optional corner chamfer.
func moblSquareRing(hx, hz, chamfer float64) [][2]float64 {
	c := chamfer
	maxC := math.Min(hx, hz) * 0.45
	if c > maxC {
		c = maxC
	}
	if c <= 1e-6 {
		// CCW in XZ when viewed from +Y: (+x,+z) -> (+x,-z) -> (-x,-z) -> (-x,+z)
		// Wait: in right-handed Y-up, cross((+x,-z)-(+x,+z), +y) = cross((0,-2z), (0,1,0)) = 0;
		// check outward normal for side quad (a=bot[i], b=bot[i+1], c=top[i+1], d=top[i]):
		// (b-a) x (c-a) should point outward.
		// If a=(-hx,y0,+hz), b=(+hx,y0,+hz), c=(+hx,y1,+hz):
		// b-a = (+2hx, 0, 0), c-a = (+2hx, dy, 0) -> (b-a) x (c-a) = (0, 0, +2hx*dy) -> +Z outward!
		return [][2]float64{
			{-hx, hz},
			{hx, hz},
			{hx, -hz},
			{-hx, -hz},
		}
	}
	return [][2]float64{
		{-hx + c, hz},
		{hx - c, hz},
		{hx, hz - c},
		{hx, -hz + c},
		{hx - c, -hz},
		{-hx + c, -hz},
		{-hx, -hz + c},
		{-hx, hz - c},
	}
}

// moblAddPrismXform builds a lofted tapered prism between y0 and y1 using matching bottom/top rings.
func moblAddPrismXform(m *moblSubmesh, xf moblXform, y0, y1 float64, botRing, topRing [][2]float64, capBot, capTop bool, v0, v1 float64) {
	n := len(botRing)
	if n < 3 || len(topRing) != n || math.Abs(y1-y0) < 1e-9 {
		return
	}

	// Compute perimeter for U coordinates.
	uCoords := make([]float64, n+1)
	perim := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		perim += math.Hypot(botRing[j][0]-botRing[i][0], botRing[j][1]-botRing[i][1])
		uCoords[i+1] = perim
	}
	if perim < 1e-9 {
		perim = 1.0
	}
	for i := range uCoords {
		uCoords[i] /= perim
	}

	for i := 0; i < n; i++ {
		j := (i + 1) % n
		a := xf.Pt(moblVec3{botRing[i][0], y0, botRing[i][1]})
		b := xf.Pt(moblVec3{botRing[j][0], y0, botRing[j][1]})
		c := xf.Pt(moblVec3{topRing[j][0], y1, topRing[j][1]})
		d := xf.Pt(moblVec3{topRing[i][0], y1, topRing[i][1]})
		m.AddFlatQuad(a, b, c, d, uCoords[i], v0, uCoords[i+1], v1)
	}

	if capBot {
		// Outward normal is -Y in local space.
		center := xf.Pt(moblVec3{0, y0, 0})
		nDir := xf.Dir(moblVec3{0, -1, 0})
		ic := m.AddVertex(center.x, center.y, center.z, nDir.x, nDir.y, nDir.z, 0.5, 0.5)
		ringIdx := make([]uint32, n)
		for i := 0; i < n; i++ {
			p := xf.Pt(moblVec3{botRing[i][0], y0, botRing[i][1]})
			u := 0.5 + 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
			v := 0.5 + 0.5*math.Sin(2*math.Pi*float64(i)/float64(n))
			ringIdx[i] = m.AddVertex(p.x, p.y, p.z, nDir.x, nDir.y, nDir.z, u, v)
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			m.AddTri(ic, ringIdx[j], ringIdx[i])
		}
	}

	if capTop {
		// Outward normal is +Y in local space.
		center := xf.Pt(moblVec3{0, y1, 0})
		nDir := xf.Dir(moblVec3{0, 1, 0})
		ic := m.AddVertex(center.x, center.y, center.z, nDir.x, nDir.y, nDir.z, 0.5, 0.5)
		ringIdx := make([]uint32, n)
		for i := 0; i < n; i++ {
			p := xf.Pt(moblVec3{topRing[i][0], y1, topRing[i][1]})
			u := 0.5 + 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
			v := 0.5 + 0.5*math.Sin(2*math.Pi*float64(i)/float64(n))
			ringIdx[i] = m.AddVertex(p.x, p.y, p.z, nDir.x, nDir.y, nDir.z, u, v)
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			m.AddTri(ic, ringIdx[i], ringIdx[j])
		}
	}
}

// moblAddBoxXform adds a box centered in XZ at (cx, cz) spanning [y0, y1] with half-extents (hx, hz).
func moblAddBoxXform(m *moblSubmesh, xf moblXform, cx, cz, y0, y1, hx, hz, chamfer float64) {
	ring := moblSquareRing(hx, hz, chamfer)
	shifted := make([][2]float64, len(ring))
	for i, p := range ring {
		shifted[i] = [2]float64{p[0] + cx, p[1] + cz}
	}
	moblAddPrismXform(m, xf, y0, y1, shifted, shifted, true, true, 0, 1)
}

// moblAddPyramidXform builds a pointed pyramidion from baseRing at y0 to apex at (0, y1, 0).
func moblAddPyramidXform(m *moblSubmesh, xf moblXform, y0, y1 float64, baseRing [][2]float64, capBase bool) {
	n := len(baseRing)
	if n < 3 {
		return
	}
	apex := xf.Pt(moblVec3{0, y1, 0})
	up := y1 >= y0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		a := xf.Pt(moblVec3{baseRing[i][0], y0, baseRing[i][1]})
		b := xf.Pt(moblVec3{baseRing[j][0], y0, baseRing[j][1]})
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)
		if up {
			m.AddFlatTri(a, b, apex, u0, 0, u1, 0, 0.5*(u0+u1), 1)
		} else {
			m.AddFlatTri(b, a, apex, u1, 0, u0, 0, 0.5*(u0+u1), 1)
		}
	}
	if capBase {
		center := xf.Pt(moblVec3{0, y0, 0})
		ny := -1.0
		if !up {
			ny = 1.0
		}
		nDir := xf.Dir(moblVec3{0, ny, 0})
		ic := m.AddVertex(center.x, center.y, center.z, nDir.x, nDir.y, nDir.z, 0.5, 0.5)
		ringIdx := make([]uint32, n)
		for i := 0; i < n; i++ {
			p := xf.Pt(moblVec3{baseRing[i][0], y0, baseRing[i][1]})
			ringIdx[i] = m.AddVertex(p.x, p.y, p.z, nDir.x, nDir.y, nDir.z,
				0.5+0.5*math.Cos(2*math.Pi*float64(i)/float64(n)),
				0.5+0.5*math.Sin(2*math.Pi*float64(i)/float64(n)))
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			if up {
				m.AddTri(ic, ringIdx[j], ringIdx[i])
			} else {
				m.AddTri(ic, ringIdx[i], ringIdx[j])
			}
		}
	}
}

// moblAddTorusXform adds a closed torus ring in xf local space centered at center with normal along axis.
func moblAddTorusXform(m *moblSubmesh, xf moblXform, center, axis moblVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := moblOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (moblVec3, moblVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := moblAdd(moblScale(uAxis, ca), moblScale(vAxis, sa))
		nLoc := moblUnit(moblAdd(moblScale(radDir, cb), moblScale(wAxis, sb)))
		pLoc := moblAdd(center, moblAdd(moblScale(radDir, majorR+minorR*cb), moblScale(wAxis, minorR*sb)))
		return xf.Pt(pLoc), xf.Dir(nLoc)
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

// moblAddCylinderXform adds a polygonal cylinder/frustum from p0 to p1 in xf local space.
func moblAddCylinderXform(m *moblSubmesh, xf moblXform, p0, p1 moblVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := moblSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := moblOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base moblVec3, rad, angle float64) moblVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return xf.Pt(moblAdd(base, moblAdd(moblScale(uAxis, rad*c), moblScale(vAxis, rad*s))))
	}
	ringNorm := func(angle float64) moblVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := moblAdd(moblScale(uAxis, c), moblScale(vAxis, s))
		return xf.Dir(moblUnit(moblAdd(moblScale(radDir, nr), moblScale(wAxis, nw))))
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
			m.AddFlatQuad(a, b, c, d, u0, 0, u1, 1)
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
		nStart := xf.Dir(moblScale(wAxis, -1))
		cp := xf.Pt(p0)
		ic := m.AddVertex(cp.x, cp.y, cp.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides)
		for s := 0; s < sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(ic, ring[(s+1)%sides], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		nEnd := xf.Dir(wAxis)
		cp := xf.Pt(p1)
		ic := m.AddVertex(cp.x, cp.y, cp.z, nEnd.x, nEnd.y, nEnd.z, 0.5, 0.5)
		ring := make([]uint32, sides)
		for s := 0; s < sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nEnd.x, nEnd.y, nEnd.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(ic, ring[s], ring[(s+1)%sides])
		}
	}
}

// moblAddRubbleRock builds a faceted weathered stone boulder grounded at Y = 0.
func moblAddRubbleRock(m *moblSubmesh, cx, cz, rx, ry, rz, yaw float64, rng *moblRNG) {
	if rx <= 1e-5 || ry <= 1e-5 || rz <= 1e-5 {
		return
	}
	sides := 7
	xf := moblMakeXformEuler(moblVec3{cx, 0, cz}, 0, yaw, 0)

	// Three-ring faceted stone: flat grounded base at y=0, mid waist, top cap.
	botRing := make([][2]float64, sides)
	midRing := make([][2]float64, sides)
	topRing := make([][2]float64, sides)
	for i := 0; i < sides; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(sides)
		jitter := 0.78 + rng.Float64()*0.36
		c, s := math.Cos(a), math.Sin(a)
		// Reverse angle direction so ring is CCW from +Y matching moblSquareRing winding.
		botRing[i] = [2]float64{rx * 0.85 * jitter * c, -rz * 0.85 * jitter * s}
		midRing[i] = [2]float64{rx * 1.00 * jitter * c, -rz * 1.00 * jitter * s}
		topRing[i] = [2]float64{rx * 0.48 * jitter * c, -rz * 0.48 * jitter * s}
	}

	moblAddPrismXform(m, xf, 0, ry*0.52, botRing, midRing, true, false, 0, 0.55)
	moblAddPrismXform(m, xf, ry*0.52, ry, midRing, topRing, false, true, 0.55, 1.0)
}

// moblAddSteppedPlinth builds a multi-tier rectangular stepped plinth grounded at Y = 0.
func moblAddSteppedPlinth(m *moblSubmesh, xf moblXform, yStart, height, topHalfX, topHalfZ, spread, chamfer float64, steps int, damage float64, rng *moblRNG) {
	if height <= 1e-6 || steps < 1 {
		return
	}
	stepH := height / float64(steps)
	for i := 0; i < steps; i++ {
		t := 1.0 - float64(i)/float64(steps)
		hx := topHalfX * (1.0 + spread*t)
		hz := topHalfZ * (1.0 + spread*t)
		y0 := yStart + float64(i)*stepH
		y1 := yStart + float64(i+1)*stepH
		if i == steps-1 {
			y1 = yStart + height
		}
		bot := moblSquareRing(hx, hz, chamfer)
		top := moblSquareRing(hx*0.985, hz*0.985, chamfer)
		if damage > 0 {
			moblPerturbRing(top, damage*0.035*math.Min(hx, hz), rng)
			if i > 0 {
				moblPerturbRing(bot, damage*0.025*math.Min(hx, hz), rng)
			}
		}
		moblAddPrismXform(m, xf, y0, y1, bot, top, i == 0, true, 0, 1)
	}
}

func moblPerturbRing(ring [][2]float64, amp float64, rng *moblRNG) {
	if amp <= 1e-7 {
		return
	}
	for i := range ring {
		ring[i][0] += (rng.Float64()*2.0 - 1.0) * amp
		ring[i][1] += (rng.Float64()*2.0 - 1.0) * amp
	}
}

// moblAddFaceGlyphBar places a raised/inset strip flush against one of the 4 tapered faces of a shaft.
// face: 0=+Z, 1=+X, 2=-Z, 3=-X.
func moblAddFaceGlyphBar(m *moblSubmesh, xf moblXform, face int, y0, y1, halfW0, halfW1, uStart, uEnd, protrude float64) {
	if y1 <= y0+1e-6 {
		return
	}
	// Map local (s, y, out) onto each cardinal face.
	facePt := func(s, y, out float64) moblVec3 {
		switch face {
		case 0: // +Z
			return moblVec3{s, y, out}
		case 1: // +X
			return moblVec3{out, y, -s}
		case 2: // -Z
			return moblVec3{-s, y, -out}
		default: // -X
			return moblVec3{-out, y, s}
		}
	}

	s0a, s0b := uStart*halfW0, uEnd*halfW0
	s1a, s1b := uStart*halfW1, uEnd*halfW1
	out0 := halfW0 + protrude
	out1 := halfW1 + protrude
	in0 := halfW0 - protrude*0.35
	in1 := halfW1 - protrude*0.35

	// Front face.
	f0 := xf.Pt(facePt(s0a, y0, out0))
	f1 := xf.Pt(facePt(s0b, y0, out0))
	f2 := xf.Pt(facePt(s1b, y1, out1))
	f3 := xf.Pt(facePt(s1a, y1, out1))
	m.AddFlatQuad(f0, f1, f2, f3, 0, 0, 1, 1)

	// Back vertices (slightly embedded into shaft so no floating seam).
	b0 := xf.Pt(facePt(s0a, y0, in0))
	b1 := xf.Pt(facePt(s0b, y0, in0))
	b2 := xf.Pt(facePt(s1b, y1, in1))
	b3 := xf.Pt(facePt(s1a, y1, in1))

	// Side walls (left, right, top, bottom).
	m.AddFlatQuad(b0, f0, f3, b3, 0, 0, 1, 1)
	m.AddFlatQuad(f1, b1, b2, f2, 0, 0, 1, 1)
	m.AddFlatQuad(f3, f2, b2, b3, 0, 0, 1, 1)
	m.AddFlatQuad(b0, b1, f1, f0, 0, 0, 1, 1)
}

// moblShaftHalfWidth linearly interpolates the shaft half-width at height y in [yBase, yTop].
func moblShaftHalfWidth(y, yBase, yTop, baseHalf, topHalf float64) float64 {
	if yTop <= yBase+1e-9 {
		return baseHalf
	}
	t := (y - yBase) / (yTop - yBase)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return baseHalf + (topHalf-baseHalf)*t
}

// moblAddShaftRuneBands adds recessed relief frames and emissive glyph/rune segments along all 4 faces.
func moblAddShaftRuneBands(stone, glow *moblSubmesh, xf moblXform, yBase, yTop, baseHalf, topHalf float64, bands int, style string, rng *moblRNG) {
	if bands <= 0 || yTop <= yBase+1e-4 {
		return
	}
	span := yTop - yBase
	margin := span * 0.08
	usable := span - 2*margin
	if usable <= 1e-4 {
		return
	}
	bandStep := usable / float64(bands)
	bandH := bandStep * 0.62
	protrude := math.Max(0.010, baseHalf*0.028)

	for b := 0; b < bands; b++ {
		yb0 := yBase + margin + float64(b)*bandStep + (bandStep-bandH)*0.5
		yb1 := yb0 + bandH
		ym := 0.5 * (yb0 + yb1)
		w0 := moblShaftHalfWidth(yb0, yBase, yTop, baseHalf, topHalf)
		w1 := moblShaftHalfWidth(yb1, yBase, yTop, baseHalf, topHalf)
		wm := moblShaftHalfWidth(ym, yBase, yTop, baseHalf, topHalf)

		for face := 0; face < 4; face++ {
			switch style {
			case "egyptian":
				// Raised stone cartouche frame bars (left & right vertical rails).
				moblAddFaceGlyphBar(stone, xf, face, yb0, yb1, w0, w1, -0.58, -0.48, protrude*0.85)
				moblAddFaceGlyphBar(stone, xf, face, yb0, yb1, w0, w1, 0.48, 0.58, protrude*0.85)
				// Hieroglyphic horizontal & vertical inlaid glyph strokes.
				moblAddFaceGlyphBar(glow, xf, face, yb0+bandH*0.14, yb0+bandH*0.26,
					moblShaftHalfWidth(yb0+bandH*0.14, yBase, yTop, baseHalf, topHalf),
					moblShaftHalfWidth(yb0+bandH*0.26, yBase, yTop, baseHalf, topHalf),
					-0.36, 0.36, protrude*0.65)
				moblAddFaceGlyphBar(glow, xf, face, yb0+bandH*0.74, yb0+bandH*0.86,
					moblShaftHalfWidth(yb0+bandH*0.74, yBase, yTop, baseHalf, topHalf),
					moblShaftHalfWidth(yb0+bandH*0.86, yBase, yTop, baseHalf, topHalf),
					-0.36, 0.36, protrude*0.65)
				// Deterministic inner glyph motif per band.
				glyphShift := (rng.Float64() - 0.5) * 0.14
				moblAddFaceGlyphBar(glow, xf, face, yb0+bandH*0.30, yb0+bandH*0.70,
					moblShaftHalfWidth(yb0+bandH*0.30, yBase, yTop, baseHalf, topHalf),
					moblShaftHalfWidth(yb0+bandH*0.70, yBase, yTop, baseHalf, topHalf),
					-0.08+glyphShift, 0.08+glyphShift, protrude*0.72)

			case "runic":
				// Bold vertical glowing rune channel + asymmetric cross-strokes.
				moblAddFaceGlyphBar(glow, xf, face, yb0, yb1, w0, w1, -0.09, 0.09, protrude*0.9)
				side := 1.0
				if (b+face)%2 == 1 {
					side = -1.0
				}
				uA, uB := 0.06, 0.46
				if side < 0 {
					uA, uB = -0.46, -0.06
				}
				moblAddFaceGlyphBar(glow, xf, face, ym-bandH*0.09, ym+bandH*0.09, wm, wm, uA, uB, protrude*0.9)
				if rng.Float64() > 0.35 {
					moblAddFaceGlyphBar(glow, xf, face, yb0+bandH*0.68, yb0+bandH*0.84,
						moblShaftHalfWidth(yb0+bandH*0.68, yBase, yTop, baseHalf, topHalf),
						moblShaftHalfWidth(yb0+bandH*0.84, yBase, yTop, baseHalf, topHalf),
						-0.34, 0.34, protrude*0.85)
				}

			case "scifi":
				// Sleek horizontal telemetry slit + twin corner pips.
				moblAddFaceGlyphBar(glow, xf, face, ym-bandH*0.08, ym+bandH*0.08, wm, wm, -0.62, 0.62, protrude*0.75)
				moblAddFaceGlyphBar(glow, xf, face, yb0+bandH*0.18, yb0+bandH*0.32,
					moblShaftHalfWidth(yb0+bandH*0.18, yBase, yTop, baseHalf, topHalf),
					moblShaftHalfWidth(yb0+bandH*0.32, yBase, yTop, baseHalf, topHalf),
					-0.55, -0.35, protrude*0.75)
				moblAddFaceGlyphBar(glow, xf, face, yb0+bandH*0.18, yb0+bandH*0.32,
					moblShaftHalfWidth(yb0+bandH*0.18, yBase, yTop, baseHalf, topHalf),
					moblShaftHalfWidth(yb0+bandH*0.32, yBase, yTop, baseHalf, topHalf),
					0.35, 0.55, protrude*0.75)

			case "pylon":
				// Arcane diamond-like twin glowing chevrons and central vein.
				moblAddFaceGlyphBar(glow, xf, face, yb0, yb1, w0, w1, -0.07, 0.07, protrude*1.0)
				moblAddFaceGlyphBar(glow, xf, face, ym-bandH*0.12, ym+bandH*0.12, wm, wm, -0.44, 0.44, protrude*1.0)
			}
		}
	}
}

// moblBuildEgyptian constructs a tall tapered four-sided granite shaft on a stepped pedestal plinth
// with a gilded electrum pyramidion capstone and recessed hieroglyphic relief bands.
func moblBuildEgyptian(cfg moblNormalizedOpts, rng *moblRNG, stone, pedestal, capMesh, glow *moblSubmesh) {
	xf := moblIdentityXform()
	H := cfg.height
	baseHalf := cfg.baseWidth * 0.5
	topHalf := cfg.topWidth * 0.5
	pedH := cfg.pedestalHeight
	pyrH := H * cfg.pyramidionRatio
	shaftTop := H - pyrH
	if shaftTop <= pedH+0.15*H {
		shaftTop = pedH + 0.15*H
		pyrH = H - shaftTop
	}
	chamfer := baseHalf * 0.055

	// 1. Stepped granite pedestal plinth grounded at Y = 0.
	if pedH > 1e-4 {
		moblAddSteppedPlinth(pedestal, xf, 0, pedH*0.86, baseHalf*1.12, baseHalf*1.12, 0.52, chamfer*1.2, 3, cfg.damage, rng)
		// Top cavetto cornice molding lip.
		lipBot := moblSquareRing(baseHalf*1.10, baseHalf*1.10, chamfer)
		lipTop := moblSquareRing(baseHalf*1.18, baseHalf*1.18, chamfer)
		moblAddPrismXform(pedestal, xf, pedH*0.86, pedH, lipBot, lipTop, false, true, 0, 1)
	}

	// 2. Gilded collar transition between plinth and shaft.
	collarH := math.Min(0.05*H, (shaftTop-pedH)*0.08)
	if collarH > 1e-4 {
		cBot := moblSquareRing(baseHalf*1.05, baseHalf*1.05, chamfer)
		cTop := moblSquareRing(baseHalf*1.01, baseHalf*1.01, chamfer)
		moblAddPrismXform(capMesh, xf, pedH, pedH+collarH, cBot, cTop, true, true, 0, 1)
	}

	// 3. Tall tapered four-sided granite shaft segmented with subtle masonry seams.
	segs := 6
	if cfg.runeBands > segs {
		segs = cfg.runeBands
	}
	shaftStart := pedH + collarH*0.5
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		y0 := shaftStart + (shaftTop-shaftStart)*t0
		y1 := shaftStart + (shaftTop-shaftStart)*t1
		w0 := moblShaftHalfWidth(y0, shaftStart, shaftTop, baseHalf, topHalf)
		w1 := moblShaftHalfWidth(y1, shaftStart, shaftTop, baseHalf, topHalf)
		r0 := moblSquareRing(w0, w0, chamfer*(1-0.3*t0))
		r1 := moblSquareRing(w1, w1, chamfer*(1-0.3*t1))
		if cfg.damage > 0 {
			moblPerturbRing(r1, cfg.damage*0.04*w1, rng)
		}
		moblAddPrismXform(stone, xf, y0, y1, r0, r1, i == 0, i == segs-1, t0, t1)
	}

	// 4. Gilded neck collar & electrum pyramidion capstone reaching exact Y = H.
	neckH := pyrH * 0.14
	neckY0 := shaftTop - neckH*0.5
	neckY1 := shaftTop + neckH*0.5
	nBot := moblSquareRing(topHalf*1.05, topHalf*1.05, chamfer*0.6)
	nTop := moblSquareRing(topHalf*1.02, topHalf*1.02, chamfer*0.6)
	moblAddPrismXform(capMesh, xf, neckY0, neckY1, nBot, nTop, true, true, 0, 1)

	pyrBase := moblSquareRing(topHalf*1.01, topHalf*1.01, chamfer*0.4)
	moblAddPyramidXform(capMesh, xf, neckY1, H, pyrBase, true)

	// 5. Recessed hieroglyphic relief bands + subtle gilded collar accent.
	moblAddShaftRuneBands(stone, glow, xf, shaftStart, neckY0, baseHalf, topHalf, cfg.runeBands, "egyptian", rng)
	// Thin luminous gold band beneath the pyramidion so glow submesh is always populated.
	gBot := moblSquareRing(topHalf*1.06, topHalf*1.06, chamfer*0.6)
	moblAddPrismXform(glow, xf, neckY0-0.012*H, neckY0, gBot, gBot, true, true, 0, 1)
}

// moblBuildRunic constructs a weathered dark monolith encircled by a low stone altar ring,
// glowing carved rune channels, and mossy base stones.
func moblBuildRunic(cfg moblNormalizedOpts, rng *moblRNG, stone, pedestal, capMesh, glow *moblSubmesh) {
	xf := moblIdentityXform()
	H := cfg.height
	baseHalf := cfg.baseWidth * 0.5
	topHalf := cfg.topWidth * 0.5
	pedH := cfg.pedestalHeight
	if pedH < 0.08*H {
		pedH = 0.08 * H
	}
	pyrH := H * cfg.pyramidionRatio
	shaftTop := H - pyrH

	// 1. Circular stone dais and encircling low altar ring grounded at Y = 0.
	daisR := baseHalf * 2.15
	moblAddCylinderXform(pedestal, xf, moblVec3{0, 0, 0}, moblVec3{0, pedH * 0.55, 0}, daisR, daisR*0.95, 16, 0, true, true, true)
	moblAddCylinderXform(pedestal, xf, moblVec3{0, pedH * 0.55, 0}, moblVec3{0, pedH, 0}, daisR*0.72, daisR*0.66, 12, math.Pi/12, true, false, true)

	// Encircling altar ring curb (torus/segmented ring around the dais perimeter).
	ringR := daisR * 1.18
	ringMinor := math.Max(0.10, pedH*0.28)
	moblAddTorusXform(pedestal, xf, moblVec3{0, ringMinor, 0}, moblVec3{0, 1, 0}, ringR, ringMinor, 20, 8)

	// Glowing rune channel inlaid around the dais upper perimeter.
	moblAddTorusXform(glow, xf, moblVec3{0, pedH * 0.58, 0}, moblVec3{0, 1, 0}, daisR*0.84, math.Max(0.025, pedH*0.05), 24, 6)

	// 4 low carved altar boundary stones with aged metal trim caps around the ring.
	for i := 0; i < 4; i++ {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		sx := ringR * math.Cos(a)
		sz := ringR * math.Sin(a)
		postH := pedH * (0.95 + rng.Float64()*0.30)
		postW := baseHalf * 0.24
		postXf := moblMakeXformEuler(moblVec3{sx, 0, sz}, 0, -a, 0)
		moblAddBoxXform(pedestal, postXf, 0, 0, 0, postH, postW, postW*0.85, postW*0.18)
		moblAddBoxXform(capMesh, postXf, 0, 0, postH*0.84, postH*0.96, postW*1.08, postW*0.93, postW*0.15)
	}

	// 2. Mossy base stones clustered around the monolith foot (grounded at Y = 0).
	stoneCount := 8
	for i := 0; i < stoneCount; i++ {
		a := float64(i)*2.0*math.Pi/float64(stoneCount) + (rng.Float64()-0.5)*0.35
		dist := daisR*0.75 + rng.Float64()*daisR*0.55
		rx := baseHalf * (0.24 + rng.Float64()*0.26)
		ry := pedH * (0.35 + rng.Float64()*0.55)
		rz := baseHalf * (0.22 + rng.Float64()*0.24)
		moblAddRubbleRock(pedestal, dist*math.Cos(a), dist*math.Sin(a), rx, ry, rz, rng.Float64()*math.Pi*2, rng)
	}

	// 3. Weathered dark monolith shaft with organic chamfered profile and craggy crown.
	chamfer := baseHalf * 0.22
	segs := 7
	weatherAmp := (0.045 + 0.08*cfg.damage) * baseHalf
	prevRing := moblSquareRing(baseHalf, baseHalf*0.88, chamfer)
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		y0 := pedH*0.92 + (shaftTop-pedH*0.92)*t0
		y1 := pedH*0.92 + (shaftTop-pedH*0.92)*t1
		w1 := moblShaftHalfWidth(y1, pedH*0.92, shaftTop, baseHalf, topHalf)
		// Subtle organic waist bulge.
		bulge := 1.0 + 0.05*math.Sin(t1*math.Pi)
		nextRing := moblSquareRing(w1*bulge, w1*0.88*bulge, chamfer*(1-0.2*t1))
		moblPerturbRing(nextRing, weatherAmp, rng)
		moblAddPrismXform(stone, xf, y0, y1, prevRing, nextRing, i == 0, false, t0, t1)
		prevRing = nextRing
	}
	// Pointed weathered monolith apex reaching exact Y = H.
	moblAddPyramidXform(stone, xf, shaftTop, H, prevRing, false)

	// 4. Aged bronze/iron binding bands clasping the monolith waist and shoulders.
	for _, frac := range []float64{0.26, 0.72} {
		by := pedH + (shaftTop-pedH)*frac
		bw := moblShaftHalfWidth(by, pedH, shaftTop, baseHalf, topHalf) * 1.07
		bRing := moblSquareRing(bw, bw*0.91, chamfer*0.8)
		moblAddPrismXform(capMesh, xf, by-0.025*H, by+0.025*H, bRing, bRing, true, true, 0, 1)
	}

	// 5. Glowing carved rune channels along the monolith faces.
	moblAddShaftRuneBands(stone, glow, xf, pedH, shaftTop, baseHalf, topHalf, cfg.runeBands, "runic", rng)
}

// moblBuildSciFi constructs a sleek matte-black alien obelisk with beveled geometric seams,
// a levitating crown segment, and glowing cyan/amber energy conduits.
func moblBuildSciFi(cfg moblNormalizedOpts, rng *moblRNG, stone, pedestal, capMesh, glow *moblSubmesh) {
	xf := moblIdentityXform()
	H := cfg.height
	baseHalf := cfg.baseWidth * 0.5
	topHalf := cfg.topWidth * 0.5
	pedH := cfg.pedestalHeight
	pyrH := H * cfg.pyramidionRatio
	hoverGap := math.Max(0.055*H, 0.14)
	crownBaseY := H - pyrH
	shaftTop := crownBaseY - hoverGap
	if shaftTop <= pedH+0.18*H {
		shaftTop = pedH + 0.18*H
		hoverGap = math.Max(0.04*H, (H-shaftTop)*0.30)
		crownBaseY = shaftTop + hoverGap
	}
	chamfer := baseHalf * 0.24

	// 1. Sleek armored beveled pedestal with 4 angled buttress fins grounded at Y = 0.
	if pedH > 1e-4 {
		moblAddSteppedPlinth(pedestal, xf, 0, pedH, baseHalf*1.28, baseHalf*1.28, 0.45, chamfer*1.4, 2, 0, rng)
		// 4 metallic armor buttress fins locking the plinth.
		for i := 0; i < 4; i++ {
			a := float64(i) * math.Pi * 0.5
			finXf := moblMakeXformEuler(moblVec3{0, 0, 0}, 0, a, 0)
			finBot := [][2]float64{
				{-baseHalf * 0.22, baseHalf * 1.92},
				{baseHalf * 0.22, baseHalf * 1.92},
				{baseHalf * 0.22, baseHalf * 0.96},
				{-baseHalf * 0.22, baseHalf * 0.96},
			}
			finTop := [][2]float64{
				{-baseHalf * 0.14, baseHalf * 1.15},
				{baseHalf * 0.14, baseHalf * 1.15},
				{baseHalf * 0.14, baseHalf * 0.92},
				{-baseHalf * 0.14, baseHalf * 0.92},
			}
			moblAddPrismXform(capMesh, finXf, 0, pedH*1.18, finBot, finTop, true, true, 0, 1)
		}
	}

	// 2. Modular matte-black beveled shaft with geometric recessed seams.
	modules := 4
	if cfg.runeBands > modules {
		modules = cfg.runeBands
	}
	if modules > 8 {
		modules = 8
	}
	seamFrac := 0.08
	shaftSpan := shaftTop - pedH
	modStep := shaftSpan / float64(modules)
	for i := 0; i < modules; i++ {
		y0 := pedH + float64(i)*modStep
		y1 := y0 + modStep*(1.0-seamFrac)
		if i == modules-1 {
			y1 = shaftTop
		}
		w0 := moblShaftHalfWidth(y0, pedH, crownBaseY, baseHalf, topHalf)
		w1 := moblShaftHalfWidth(y1, pedH, crownBaseY, baseHalf, topHalf)
		r0 := moblSquareRing(w0, w0, chamfer*(w0/baseHalf))
		r1 := moblSquareRing(w1, w1, chamfer*(w1/baseHalf))
		moblAddPrismXform(stone, xf, y0, y1, r0, r1, true, true, float64(i)/float64(modules), float64(i+1)/float64(modules))

		// Recessed metallic seam core between modules.
		if i < modules-1 {
			ys1 := y0 + modStep
			ws := moblShaftHalfWidth(0.5*(y1+ys1), pedH, crownBaseY, baseHalf, topHalf) * 0.86
			rs := moblSquareRing(ws, ws, chamfer*0.7)
			moblAddPrismXform(capMesh, xf, y1, ys1, rs, rs, false, false, 0, 1)
		}
	}

	// 3. Vertical metallic corner spine ribs + glowing energy conduits along the 4 faces.
	conduitW := math.Max(0.02, baseHalf*0.06)
	for face := 0; face < 4; face++ {
		moblAddFaceGlyphBar(glow, xf, face, pedH+0.02*H, shaftTop-0.02*H, baseHalf, moblShaftHalfWidth(shaftTop, pedH, crownBaseY, baseHalf, topHalf), -0.055, 0.055, conduitW)
		moblAddFaceGlyphBar(capMesh, xf, face, pedH, shaftTop, baseHalf, moblShaftHalfWidth(shaftTop, pedH, crownBaseY, baseHalf, topHalf), -0.72, -0.62, conduitW*0.9)
		moblAddFaceGlyphBar(capMesh, xf, face, pedH, shaftTop, baseHalf, moblShaftHalfWidth(shaftTop, pedH, crownBaseY, baseHalf, topHalf), 0.62, 0.72, conduitW*0.9)
	}
	moblAddShaftRuneBands(stone, glow, xf, pedH, shaftTop, baseHalf, moblShaftHalfWidth(shaftTop, pedH, crownBaseY, baseHalf, topHalf), cfg.runeBands, "scifi", rng)

	// 4. Levitation emitter collar on shaft top + energy beam core across the hover gap.
	wGap := moblShaftHalfWidth(shaftTop, pedH, crownBaseY, baseHalf, topHalf)
	emitRing := moblSquareRing(wGap*1.06, wGap*1.06, chamfer*0.6)
	moblAddPrismXform(capMesh, xf, shaftTop-0.018*H, shaftTop+0.012*H, emitRing, emitRing, true, true, 0, 1)
	// Hovering energy core suspended inside the gap.
	coreR := topHalf * 0.24
	moblAddCylinderXform(glow, xf, moblVec3{0, shaftTop + hoverGap*0.18, 0}, moblVec3{0, crownBaseY - hoverGap*0.18, 0}, coreR, coreR, 8, math.Pi/8, true, true, true)

	// 5. Levitating crown segment (beveled underside + obsidian pyramidion + metallic collar) reaching exact Y = H.
	crownMidY := crownBaseY + (H-crownBaseY)*0.22
	crownBot := moblSquareRing(topHalf*0.72, topHalf*0.72, chamfer*0.45)
	crownMid := moblSquareRing(topHalf*1.04, topHalf*1.04, chamfer*0.55)
	moblAddPrismXform(capMesh, xf, crownBaseY, crownMidY, crownBot, crownMid, true, false, 0, 0.25)
	moblAddPyramidXform(stone, xf, crownMidY, H, crownMid, false)
	// Subtle glowing crown seam ring.
	glowCrown := moblSquareRing(topHalf*1.06, topHalf*1.06, chamfer*0.55)
	moblAddPrismXform(glow, xf, crownMidY-0.01*H, crownMidY+0.01*H, glowCrown, glowCrown, true, true, 0, 1)
}

// moblBuildRuined constructs a fractured leaning monument with a sheared top section lying beside
// the cracked plinth and scattered stone rubble, all grounded at Y = 0.
func moblBuildRuined(cfg moblNormalizedOpts, rng *moblRNG, stone, pedestal, capMesh, glow *moblSubmesh) {
	H := cfg.height
	baseHalf := cfg.baseWidth * 0.5
	topHalf := cfg.topWidth * 0.5
	pedH := cfg.pedestalHeight
	pyrH := H * cfg.pyramidionRatio
	intactShaftTop := H - pyrH
	effDamage := math.Max(0.35, cfg.damage)
	chamfer := baseHalf * 0.08

	// 1. Cracked stepped plinth grounded at Y = 0.
	xfGround := moblIdentityXform()
	if pedH > 1e-4 {
		moblAddSteppedPlinth(pedestal, xfGround, 0, pedH, baseHalf*1.20, baseHalf*1.20, 0.55, chamfer*1.2, 2, effDamage, rng)
	}

	// 2. Fractured leaning lower shaft sheared diagonally around 58%..68% of total height.
	leanX := (0.06 + 0.08*effDamage) * (0.7 + rng.Float64()*0.6)
	leanZ := (rng.Float64()*2.0 - 1.0) * 0.06 * effDamage
	minLeanY := baseHalf * (math.Abs(math.Sin(leanX)) + math.Abs(math.Sin(leanZ)))
	leanBaseY := math.Max(pedH*0.92, minLeanY)
	leanXf := moblMakeXformEuler(moblVec3{0, leanBaseY, 0}, leanX, 0, leanZ)

	breakH := (intactShaftTop - pedH) * (0.56 + rng.Float64()*0.10 - 0.08*cfg.damage)
	if breakH < 0.25*H {
		breakH = 0.25 * H
	}
	breakHalf := moblShaftHalfWidth(pedH+breakH, pedH, intactShaftTop, baseHalf, topHalf)

	segs := 5
	prevRing := moblSquareRing(baseHalf, baseHalf, chamfer)
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		y0 := breakH * t0
		y1 := breakH * t1
		w1 := baseHalf + (breakHalf-baseHalf)*t1
		nextRing := moblSquareRing(w1, w1, chamfer)
		moblPerturbRing(nextRing, effDamage*0.055*w1, rng)
		moblAddPrismXform(stone, leanXf, y0, y1, prevRing, nextRing, i == 0, i == segs-1, t0, t1)
		prevRing = nextRing
	}

	// Jagged fracture teeth protruding from the sheared break plane.
	for i := 0; i < 4; i++ {
		sx := (rng.Float64()*2.0 - 1.0) * breakHalf * 0.48
		sz := (rng.Float64()*2.0 - 1.0) * breakHalf * 0.48
		toothR := breakHalf * (0.28 + rng.Float64()*0.20)
		toothH := breakHalf * (0.35 + rng.Float64()*0.55)
		toothRing := moblSquareRing(toothR, toothR, toothR*0.15)
		moblPerturbRing(toothRing, toothR*0.18, rng)
		tXf := moblMakeXformEuler(leanXf.Pt(moblVec3{sx, breakH * 0.96, sz}), leanX, rng.Float64()*math.Pi, leanZ)
		moblAddPyramidXform(stone, tXf, 0, toothH, toothRing, true)
	}

	// Residual carved rune bands on the standing broken shaft + faint break glow.
	moblAddShaftRuneBands(stone, glow, leanXf, 0.04*H, breakH*0.88, baseHalf, breakHalf, cfg.runeBands, "egyptian", rng)
	fissureRing := moblSquareRing(breakHalf*0.42, breakHalf*0.42, chamfer*0.4)
	moblAddPrismXform(glow, leanXf, breakH-0.02*H, breakH+0.015*H, fissureRing, fissureRing, true, true, 0, 1)

	// 3. Fallen sheared upper section + damaged pyramidion lying on the ground (Y >= 0) beside the plinth.
	remShaftH := intactShaftTop - (pedH + breakH)
	if remShaftH < 0.14*H {
		remShaftH = 0.14 * H
	}
	fallYaw := 0.35 + rng.Float64()*0.75
	fallDist := baseHalf*2.35 + remShaftH*0.28
	fallCX := fallDist * math.Cos(fallYaw)
	fallCZ := fallDist * math.Sin(fallYaw)
	// Place horizontally along local +Y rotated 90 deg around X, resting safely at or above Y = 0.
	fallRestY := math.Max(breakHalf*(1.0+effDamage*0.07), topHalf*1.06)
	fallXf := moblMakeXformEuler(moblVec3{fallCX, fallRestY, fallCZ}, math.Pi*0.5, fallYaw+0.6, 0)

	fBot := moblSquareRing(breakHalf, breakHalf, chamfer)
	fTop := moblSquareRing(topHalf, topHalf, chamfer*0.7)
	moblPerturbRing(fBot, effDamage*0.06*breakHalf, rng)
	moblAddPrismXform(stone, fallXf, 0, remShaftH, fBot, fTop, true, true, 0, 1)

	// Tarnished metal collar and sheared pyramidion on the fallen top.
	colRing := moblSquareRing(topHalf*1.05, topHalf*1.05, chamfer*0.6)
	moblAddPrismXform(capMesh, fallXf, remShaftH-0.03*H, remShaftH+0.02*H, colRing, colRing, true, true, 0, 1)
	moblAddPyramidXform(capMesh, fallXf, remShaftH+0.02*H, remShaftH+pyrH*0.92, fTop, true)

	// 4. Scattered stone rubble around the cracked plinth and fallen monument (grounded at Y = 0).
	rubbleCount := 12 + int(math.Round(cfg.damage*6))
	for i := 0; i < rubbleCount; i++ {
		a := float64(i)*2.0*math.Pi/float64(rubbleCount) + (rng.Float64()-0.5)*0.4
		dist := baseHalf*1.65 + rng.Float64()*baseHalf*2.1
		rx := baseHalf * (0.14 + rng.Float64()*0.26)
		ry := baseHalf * (0.12 + rng.Float64()*0.24)
		rz := baseHalf * (0.14 + rng.Float64()*0.24)
		target := pedestal
		if i%2 == 0 {
			target = stone
		}
		moblAddRubbleRock(target, dist*math.Cos(a), dist*math.Sin(a), rx, ry, rz, rng.Float64()*math.Pi*2, rng)
	}
}

// moblBuildPylon constructs a fantasy floating crystalline/stone obelisk suspended above a stepped
// focus pedestal with orbiting metallic containment rings.
func moblBuildPylon(cfg moblNormalizedOpts, rng *moblRNG, stone, pedestal, capMesh, glow *moblSubmesh) {
	xf := moblIdentityXform()
	H := cfg.height
	baseHalf := cfg.baseWidth * 0.5
	topHalf := cfg.topWidth * 0.5
	pedH := cfg.pedestalHeight
	if pedH < 0.10*H {
		pedH = 0.10 * H
	}
	pyrH := H * cfg.pyramidionRatio
	hoverGap := math.Max(0.11*H, 0.35)
	floatBotY := pedH + hoverGap
	floatBellyY := floatBotY + 0.14*H
	shaftTop := H - pyrH
	if shaftTop <= floatBellyY+0.14*H {
		floatBellyY = floatBotY + (H-floatBotY)*0.22
		shaftTop = H - pyrH
	}
	chamfer := baseHalf * 0.22

	// 1. Stepped arcane focus pedestal grounded at Y = 0.
	moblAddSteppedPlinth(pedestal, xf, 0, pedH*0.78, baseHalf*1.38, baseHalf*1.38, 0.58, chamfer*1.4, 3, cfg.damage*0.3, rng)
	// Metallic focus ring crowning the pedestal.
	moblAddTorusXform(capMesh, xf, moblVec3{0, pedH * 0.82, 0}, moblVec3{0, 1, 0}, baseHalf*1.12, math.Max(0.04, baseHalf*0.10), 24, 8)
	// Glowing focus emitter disc on pedestal center.
	moblAddCylinderXform(glow, xf, moblVec3{0, pedH * 0.78, 0}, moblVec3{0, pedH * 0.94, 0}, baseHalf*0.52, baseHalf*0.36, 12, 0, true, true, true)

	// 4 angled focus claws rising from the pedestal corners toward the floating crystal tip.
	for i := 0; i < 4; i++ {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		clawXf := moblMakeXformEuler(moblVec3{0, 0, 0}, 0, a, 0)
		p0 := moblVec3{baseHalf * 1.28, pedH * 0.55, 0}
		p1 := moblVec3{baseHalf * 0.78, pedH + hoverGap*0.72, 0}
		moblAddCylinderXform(capMesh, clawXf, p0, p1, baseHalf*0.14, baseHalf*0.06, 6, 0, true, true, true)
		moblAddCylinderXform(glow, clawXf, p1, moblVec3{baseHalf * 0.62, pedH + hoverGap*0.85, 0}, baseHalf*0.055, baseHalf*0.015, 6, 0, true, true, true)
	}

	// 2. Floating double-ended crystalline/stone obelisk suspended above the pedestal.
	bellyRing := moblSquareRing(baseHalf, baseHalf, chamfer)
	topRing := moblSquareRing(topHalf, topHalf, chamfer*0.7)
	// Inverted lower crystalline tip pointing down to the focus emitter.
	moblAddPyramidXform(stone, xf, floatBellyY, floatBotY, bellyRing, false)
	// Tapered main floating crystal shaft.
	moblAddPrismXform(stone, xf, floatBellyY, shaftTop, bellyRing, topRing, false, false, 0, 1)
	// Upper pyramidion capstone reaching exact Y = H.
	moblAddPyramidXform(stone, xf, shaftTop, H, topRing, false)

	// Metallic collar bands gripping the floating obelisk shoulders.
	collarRing := moblSquareRing(topHalf*1.08, topHalf*1.08, chamfer*0.75)
	moblAddPrismXform(capMesh, xf, shaftTop-0.025*H, shaftTop+0.015*H, collarRing, collarRing, true, true, 0, 1)
	lowerCollar := moblSquareRing(baseHalf*1.06, baseHalf*1.06, chamfer)
	moblAddPrismXform(capMesh, xf, floatBellyY-0.02*H, floatBellyY+0.02*H, lowerCollar, lowerCollar, true, true, 0, 1)

	// 3. Glowing arcane veins & rune bands along the floating obelisk.
	moblAddShaftRuneBands(stone, glow, xf, floatBellyY, shaftTop, baseHalf, topHalf, cfg.runeBands, "pylon", rng)
	// Subtle vertical energy beam linking focus emitter to floating tip.
	moblAddCylinderXform(glow, xf, moblVec3{0, pedH * 0.90, 0}, moblVec3{0, floatBotY + 0.03*H, 0}, baseHalf*0.10, baseHalf*0.05, 8, 0, false, true, true)

	// 4. Two tilted orbiting metallic containment rings with emissive anchor nodes.
	ringConfigs := []struct {
		centerY float64
		majorR  float64
		minorR  float64
		tiltX   float64
		tiltZ   float64
	}{
		{
			centerY: floatBellyY + (shaftTop-floatBellyY)*0.36,
			majorR:  baseHalf * 1.92,
			minorR:  math.Max(0.035, baseHalf*0.085),
			tiltX:   0.38 + (rng.Float64()-0.5)*0.12,
			tiltZ:   0.22 + (rng.Float64()-0.5)*0.12,
		},
		{
			centerY: floatBellyY + (shaftTop-floatBellyY)*0.68,
			majorR:  baseHalf * 1.56,
			minorR:  math.Max(0.030, baseHalf*0.072),
			tiltX:   -0.44 + (rng.Float64()-0.5)*0.12,
			tiltZ:   0.32 + (rng.Float64()-0.5)*0.12,
		},
	}

	for _, rc := range ringConfigs {
		rXf := moblMakeXformEuler(moblVec3{0, rc.centerY, 0}, rc.tiltX, rng.Float64()*math.Pi, rc.tiltZ)
		moblAddTorusXform(capMesh, rXf, moblVec3{0, 0, 0}, moblVec3{0, 1, 0}, rc.majorR, rc.minorR, 28, 8)
		// 4 emissive containment nodes mounted evenly around each ring.
		for k := 0; k < 4; k++ {
			a := float64(k) * math.Pi * 0.5
			nx := rc.majorR * math.Cos(a)
			nz := rc.majorR * math.Sin(a)
			nodeR := rc.minorR * 1.65
			moblAddCylinderXform(glow, rXf, moblVec3{nx, -nodeR, nz}, moblVec3{nx, nodeR, nz}, nodeR*0.65, nodeR*0.65, 6, a, true, true, true)
		}
	}
}

func moblTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return moblNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func moblNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type moblRNG struct {
	state uint64
}

func moblNewRNG(seed int64) *moblRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &moblRNG{state: s}
}

func (r *moblRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *moblRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func moblCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func moblCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{moblCleanZero(v[0]), moblCleanZero(v[1]), moblCleanZero(v[2])}
}

func moblIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func moblParseHexRGBLinear(raw string) ([3]float64, error) {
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
		moblSRGBToLinear(float64(r) / 255.0),
		moblSRGBToLinear(float64(g) / 255.0),
		moblSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func moblSRGBToLinear(c float64) float64 {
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

func moblWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshobelisk-*.tmp")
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
