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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mlthDefaultPreset        = "coastal"
	mlthDefaultHeight        = 24.0
	mlthDefaultBaseRadius    = 3.2
	mlthDefaultTopRadius     = 1.8
	mlthDefaultStripes       = 5
	mlthDefaultGalleryRadius = 2.4
	mlthDefaultSegments      = 24
	mlthDefaultSeed          = int64(1)
	mlthDefaultTowerColor    = "#e8e6e0"
	mlthDefaultStripeColor   = "#c42820"
	mlthDefaultRoofColor     = "#2d5c4e"
	mlthDefaultLightColor    = "#ffdf7a"
	mlthDefaultStoneColor    = "#787670"

	mlthMinSegments = 8
	mlthMaxSegments = 64
	mlthMinStripes  = 0
	mlthMaxStripes  = 24
)

// MeshLighthouseOptions configures BuildMeshLighthouse and WriteMeshLighthouseGLB.
type MeshLighthouseOptions struct {
	Preset        string
	Height        float64
	BaseRadius    float64
	TopRadius     float64
	Stripes       int
	GalleryRadius float64
	Segments      int
	Seed          int64
	TowerColor    string
	StripeColor   string
	RoofColor     string
	LightColor    string
	StoneColor    string
}

// DefaultMeshLighthouseOptions returns the default procedural lighthouse landmark options.
func DefaultMeshLighthouseOptions() MeshLighthouseOptions {
	return MeshLighthouseOptions{
		Preset:        mlthDefaultPreset,
		Height:        mlthDefaultHeight,
		BaseRadius:    mlthDefaultBaseRadius,
		TopRadius:     mlthDefaultTopRadius,
		Stripes:       mlthDefaultStripes,
		GalleryRadius: mlthDefaultGalleryRadius,
		Segments:      mlthDefaultSegments,
		Seed:          mlthDefaultSeed,
		TowerColor:    mlthDefaultTowerColor,
		StripeColor:   mlthDefaultStripeColor,
		RoofColor:     mlthDefaultRoofColor,
		LightColor:    mlthDefaultLightColor,
		StoneColor:    mlthDefaultStoneColor,
	}
}

// MeshLighthouseReport summarizes a BuildMeshLighthouse or WriteMeshLighthouseGLB run.
type MeshLighthouseReport struct {
	Output        string     `json:"output,omitempty"`
	Preset        string     `json:"preset"`
	Height        float64    `json:"height"`
	BaseRadius    float64    `json:"baseRadius"`
	TopRadius     float64    `json:"topRadius"`
	Stripes       int        `json:"stripes"`
	GalleryRadius float64    `json:"galleryRadius"`
	Segments      int        `json:"segments"`
	Seed          int64      `json:"seed"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	Submeshes     int        `json:"submeshes"`
	HasEmissive   bool       `json:"hasEmissive"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

type mlthNormalizedOpts struct {
	preset        string
	height        float64
	baseRadius    float64
	topRadius     float64
	stripes       int
	galleryRadius float64
	segments      int
	seed          int64
	towerColor    [3]float64
	stripeColor   [3]float64
	roofColor     [3]float64
	lightColor    [3]float64
	stoneColor    [3]float64
}

func mlthNormalizeOptions(opts MeshLighthouseOptions) (mlthNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mlthDefaultPreset
	}
	switch preset {
	case "coastal", "stone", "harbor", "pharos", "scifi":
	default:
		return mlthNormalizedOpts{}, fmt.Errorf("gen mesh lighthouse: unsupported preset %q (want coastal, stone, harbor, pharos, or scifi)", opts.Preset)
	}

	if !mlthIsFinite(opts.Height) || opts.Height <= 0 {
		return mlthNormalizedOpts{}, fmt.Errorf("gen mesh lighthouse: height must be finite and > 0, got %v", opts.Height)
	}
	if !mlthIsFinite(opts.BaseRadius) || opts.BaseRadius <= 0 {
		return mlthNormalizedOpts{}, fmt.Errorf("gen mesh lighthouse: base-radius must be finite and > 0, got %v", opts.BaseRadius)
	}
	if !mlthIsFinite(opts.TopRadius) || opts.TopRadius <= 0 {
		return mlthNormalizedOpts{}, fmt.Errorf("gen mesh lighthouse: top-radius must be finite and > 0, got %v", opts.TopRadius)
	}
	if !mlthIsFinite(opts.GalleryRadius) || opts.GalleryRadius <= 0 {
		return mlthNormalizedOpts{}, fmt.Errorf("gen mesh lighthouse: gallery-radius must be finite and > 0, got %v", opts.GalleryRadius)
	}
	if opts.Stripes < mlthMinStripes || opts.Stripes > mlthMaxStripes {
		return mlthNormalizedOpts{}, fmt.Errorf("gen mesh lighthouse: stripes must be in [%d, %d], got %d", mlthMinStripes, mlthMaxStripes, opts.Stripes)
	}
	if opts.Segments < mlthMinSegments || opts.Segments > mlthMaxSegments {
		return mlthNormalizedOpts{}, fmt.Errorf("gen mesh lighthouse: segments must be in [%d, %d], got %d", mlthMinSegments, mlthMaxSegments, opts.Segments)
	}

	parseColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mlthParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	towerColor, err := parseColor(opts.TowerColor, mlthDefaultTowerColor, "tower-color")
	if err != nil {
		return mlthNormalizedOpts{}, err
	}
	stripeColor, err := parseColor(opts.StripeColor, mlthDefaultStripeColor, "stripe-color")
	if err != nil {
		return mlthNormalizedOpts{}, err
	}
	roofColor, err := parseColor(opts.RoofColor, mlthDefaultRoofColor, "roof-color")
	if err != nil {
		return mlthNormalizedOpts{}, err
	}
	lightColor, err := parseColor(opts.LightColor, mlthDefaultLightColor, "light-color")
	if err != nil {
		return mlthNormalizedOpts{}, err
	}
	stoneColor, err := parseColor(opts.StoneColor, mlthDefaultStoneColor, "stone-color")
	if err != nil {
		return mlthNormalizedOpts{}, err
	}

	return mlthNormalizedOpts{
		preset:        preset,
		height:        opts.Height,
		baseRadius:    opts.BaseRadius,
		topRadius:     opts.TopRadius,
		stripes:       opts.Stripes,
		galleryRadius: opts.GalleryRadius,
		segments:      opts.Segments,
		seed:          opts.Seed,
		towerColor:    towerColor,
		stripeColor:   stripeColor,
		roofColor:     roofColor,
		lightColor:    lightColor,
		stoneColor:    stoneColor,
	}, nil
}

type mlthBuckets struct {
	tower  *mlthSubmesh
	stripe *mlthSubmesh
	roof   *mlthSubmesh
	light  *mlthSubmesh
	stone  *mlthSubmesh
}

// BuildMeshLighthouse constructs a deterministic procedural lighthouse landmark model.
func BuildMeshLighthouse(opts MeshLighthouseOptions) (*scenemodel.Built, MeshLighthouseReport, error) {
	cfg, err := mlthNormalizeOptions(opts)
	if err != nil {
		return nil, MeshLighthouseReport{}, err
	}

	b := &mlthBuckets{
		tower:  &mlthSubmesh{},
		stripe: &mlthSubmesh{},
		roof:   &mlthSubmesh{},
		light:  &mlthSubmesh{},
		stone:  &mlthSubmesh{},
	}
	rng := mlthNewRNG(cfg.seed)

	switch cfg.preset {
	case "coastal":
		mlthBuildCoastal(cfg, rng, b)
	case "stone":
		mlthBuildStone(cfg, rng, b)
	case "harbor":
		mlthBuildHarbor(cfg, rng, b)
	case "pharos":
		mlthBuildPharos(cfg, rng, b)
	case "scifi":
		mlthBuildScifi(cfg, rng, b)
	}

	towerRough, towerMetal := float32(0.76), float32(0.04)
	stripeRough, stripeMetal := float32(0.58), float32(0.08)
	roofRough, roofMetal := float32(0.36), float32(0.72)
	lightRough, lightMetal := float32(0.12), float32(0.05)
	stoneRough, stoneMetal := float32(0.88), float32(0.02)
	emissiveScale := float32(2.4)

	switch cfg.preset {
	case "stone":
		towerRough, towerMetal = 0.86, 0.02
		stripeRough, stripeMetal = 0.78, 0.05
		roofRough, roofMetal = 0.48, 0.42
	case "harbor":
		towerRough, towerMetal = 0.42, 0.68
		stripeRough, stripeMetal = 0.36, 0.72
		roofRough, roofMetal = 0.32, 0.82
	case "pharos":
		towerRough, towerMetal = 0.84, 0.02
		stripeRough, stripeMetal = 0.68, 0.14
		roofRough, roofMetal = 0.38, 0.65
		emissiveScale = 2.8
	case "scifi":
		towerRough, towerMetal = 0.30, 0.62
		stripeRough, stripeMetal = 0.26, 0.75
		roofRough, roofMetal = 0.24, 0.86
		stoneRough, stoneMetal = 0.54, 0.35
		emissiveScale = 3.2
	}

	type matSpec struct {
		name     string
		mesh     *mlthSubmesh
		color    [3]float64
		rough    float32
		metal    float32
		emissive math3d.Vec3
	}

	specs := []matSpec{
		{
			name:  "lighthouse_tower",
			mesh:  b.tower,
			color: cfg.towerColor,
			rough: towerRough,
			metal: towerMetal,
		},
		{
			name:  "lighthouse_stripe",
			mesh:  b.stripe,
			color: cfg.stripeColor,
			rough: stripeRough,
			metal: stripeMetal,
		},
		{
			name:  "lighthouse_roof",
			mesh:  b.roof,
			color: cfg.roofColor,
			rough: roofRough,
			metal: roofMetal,
		},
		{
			name:  "lighthouse_light",
			mesh:  b.light,
			color: cfg.lightColor,
			rough: lightRough,
			metal: lightMetal,
			emissive: math3d.Vec3{
				X: float32(cfg.lightColor[0]) * emissiveScale,
				Y: float32(cfg.lightColor[1]) * emissiveScale,
				Z: float32(cfg.lightColor[2]) * emissiveScale,
			},
		},
		{
			name:  "lighthouse_stone",
			mesh:  b.stone,
			color: cfg.stoneColor,
			rough: stoneRough,
			metal: stoneMetal,
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        s.name,
			DoubleSided: s.name == "lighthouse_roof", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(s.color[0]),
				Y: float32(s.color[1]),
				Z: float32(s.color[2]),
				W: 1.0,
			},
			Roughness: s.rough,
			Metallic:  s.metal,
			Emissive:  s.emissive,
		}
		if s.emissive.X > 0 || s.emissive.Y > 0 || s.emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("lighthouse")
	if err := root.AddChild(node); err != nil {
		return nil, MeshLighthouseReport{}, fmt.Errorf("gen mesh lighthouse: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"lighthouse": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "lighthouse",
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

	rep := MeshLighthouseReport{
		Preset:        cfg.preset,
		Height:        cfg.height,
		BaseRadius:    cfg.baseRadius,
		TopRadius:     cfg.topRadius,
		Stripes:       cfg.stripes,
		GalleryRadius: cfg.galleryRadius,
		Segments:      cfg.segments,
		Seed:          cfg.seed,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Submeshes:     len(parts),
		HasEmissive:   hasEmissive,
		BoundsMin:     mlthCleanVec3(bMin),
		BoundsMax:     mlthCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshLighthouseGLB generates a procedural lighthouse landmark and writes it atomically to outPath.
func WriteMeshLighthouseGLB(outPath string, opts MeshLighthouseOptions) (MeshLighthouseReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshLighthouseReport{}, errors.New("gen mesh lighthouse: output path is required")
	}

	built, rep, err := BuildMeshLighthouse(opts)
	if err != nil {
		return MeshLighthouseReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshLighthouseReport{}, fmt.Errorf("gen mesh lighthouse: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshLighthouseReport{}, fmt.Errorf("gen mesh lighthouse: mkdir: %w", err)
	}
	if err := mlthWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshLighthouseReport{}, fmt.Errorf("gen mesh lighthouse: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mlthSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mlthSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mlthSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mlthNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mlthSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mlthVec3 struct {
	x, y, z float64
}

func mlthAdd(a, b mlthVec3) mlthVec3 { return mlthVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mlthSub(a, b mlthVec3) mlthVec3 { return mlthVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mlthScale(a mlthVec3, s float64) mlthVec3 { return mlthVec3{a.x * s, a.y * s, a.z * s} }

func mlthCross(a, b mlthVec3) mlthVec3 {
	return mlthVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mlthUnit(a mlthVec3) mlthVec3 {
	nx, ny, nz := mlthNormalize3(a.x, a.y, a.z)
	return mlthVec3{nx, ny, nz}
}

func mlthOrthoBasis(axis mlthVec3) (mlthVec3, mlthVec3, mlthVec3) {
	w := mlthUnit(axis)
	ref := mlthVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mlthVec3{1, 0, 0}
	}
	u := mlthUnit(mlthCross(ref, w))
	v := mlthUnit(mlthCross(w, u))
	return u, v, w
}

// mlthAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mlthAddCylinderOriented(m *mlthSubmesh, p0, p1 mlthVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mlthSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mlthOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mlthVec3, rad, angle float64) mlthVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mlthAdd(base, mlthAdd(mlthScale(uAxis, rad*c), mlthScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mlthVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mlthAdd(mlthScale(uAxis, c), mlthScale(vAxis, s))
		return mlthUnit(mlthAdd(mlthScale(radDir, nr), mlthScale(wAxis, nw)))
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
			if r0 > 1e-8 {
				m.AddTri(va, vb, vc)
			}
			if r1 > 1e-8 {
				m.AddTri(va, vc, vd)
			}
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			if r0 > 1e-8 {
				m.AddTri(va, vb, vc)
			}
			if r1 > 1e-8 {
				m.AddTri(va, vc, vd)
			}
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mlthScale(wAxis, -1)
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

// mlthAddBox adds a Y-rotated box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mlthAddBox(m *mlthSubmesh, cx, cy, cz, sx, sy, sz, rotY float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ca, sa := math.Cos(rotY), math.Sin(rotY)

	xform := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*ca + lz*sa, cy + ly, cz - lx*sa + lz*ca
	}
	rotN := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*ca + nz*sa, ny, -nx*sa + nz*ca
	}

	type face struct {
		n    [3]float64
		quad [4][3]float64
	}
	faces := []face{
		// +Z front
		{n: [3]float64{0, 0, 1}, quad: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z back
		{n: [3]float64{0, 0, -1}, quad: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		// +X right
		{n: [3]float64{1, 0, 0}, quad: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X left
		{n: [3]float64{-1, 0, 0}, quad: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y top
		{n: [3]float64{0, 1, 0}, quad: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y bottom
		{n: [3]float64{0, -1, 0}, quad: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}

	for _, f := range faces {
		nx, ny, nz := rotN(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := xform(f.quad[i][0], f.quad[i][1], f.quad[i][2])
			idx[i] = m.AddVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.AddTri(idx[0], idx[1], idx[2])
		m.AddTri(idx[0], idx[2], idx[3])
	}
}

// mlthAddTorusOriented builds a closed torus ring centered at center with normal along axis.
func mlthAddTorusOriented(m *mlthSubmesh, center, axis mlthVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mlthOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mlthVec3, mlthVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mlthAdd(mlthScale(uAxis, ca), mlthScale(vAxis, sa))
		n := mlthUnit(mlthAdd(mlthScale(radDir, cb), mlthScale(wAxis, sb)))
		p := mlthAdd(center, mlthAdd(mlthScale(radDir, majorR+minorR*cb), mlthScale(wAxis, minorR*sb)))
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

// mlthAddDome builds a smooth rounded cupola dome centered on the Y axis from yBase to yBase+domeH.
func mlthAddDome(m *mlthSubmesh, yBase, radius, domeH float64, segs, rings int, capBottom bool) {
	if radius <= 0 || domeH <= 0 || segs < 6 || rings < 2 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := 0.5 * math.Pi * float64(r) / float64(rings)
		phi1 := 0.5 * math.Pi * float64(r+1) / float64(rings)
		r0 := radius * math.Cos(phi0)
		r1 := radius * math.Cos(phi1)
		y0 := yBase + domeH*math.Sin(phi0)
		y1 := yBase + domeH*math.Sin(phi1)
		mlthAddCylinderOriented(m, mlthVec3{0, y0, 0}, mlthVec3{0, y1, 0}, r0, r1, segs, 0, false, r == 0 && capBottom, false)
	}
}

// mlthAddSphere adds a UV sphere centered at (cx, cy, cz) with radius r.
func mlthAddSphere(m *mlthSubmesh, cx, cy, cz, rad float64, segs, rings int) {
	if rad <= 0 || segs < 6 || rings < 4 {
		return
	}
	for i := 0; i < rings; i++ {
		phi0 := -0.5*math.Pi + math.Pi*float64(i)/float64(rings)
		phi1 := -0.5*math.Pi + math.Pi*float64(i+1)/float64(rings)
		r0 := rad * math.Cos(phi0)
		r1 := rad * math.Cos(phi1)
		y0 := cy + rad*math.Sin(phi0)
		y1 := cy + rad*math.Sin(phi1)
		mlthAddCylinderOriented(m, mlthVec3{cx, y0, cz}, mlthVec3{cx, y1, cz}, r0, r1, segs, 0, false, false, false)
	}
}

// mlthAddGableRoof adds a pitched gable roof over a rectangular cottage centered at (cx, cz).
func mlthAddGableRoof(m *mlthSubmesh, cx, yBase, cz, width, depth, ridgeH, overhang, rotY float64) {
	hx := (width + 2*overhang) * 0.5
	hz := (depth + 2*overhang) * 0.5
	thick := math.Max(0.08, ridgeH*0.14)
	slopeLen := math.Hypot(hz, ridgeH)
	slopeAngle := math.Atan2(ridgeH, hz)
	ca, sa := math.Cos(rotY), math.Sin(rotY)

	xform := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*ca + lz*sa, yBase + ly, cz - lx*sa + lz*ca
	}
	rotN := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*ca + nz*sa, ny, -nx*sa + nz*ca
	}

	// Build two pitched roof slopes as thin slabs.
	for _, side := range []float64{-1, 1} {
		// Slope center in local coords.
		cs := math.Cos(slopeAngle)
		sn := math.Sin(slopeAngle)
		// Outward slope normal in local space: (0, cs, side*sn)
		nyL := cs
		nzL := side * sn
		// Tangent down-slope from ridge to eaves: (0, -sn, side*cs)
		ridgeTop := [3]float64{0, ridgeH + thick*0.5, 0}
		eaveTop := [3]float64{0, thick * 0.5, side * hz}
		ridgeBot := [3]float64{0, ridgeH - thick*0.5, 0}
		eaveBot := [3]float64{0, -thick * 0.5, side * hz}

		addQuad := func(p0, p1, p2, p3 [3]float64, n [3]float64) {
			nx, ny, nz := rotN(n[0], n[1], n[2])
			a := m.AddVertex(mlthXformAndNorm(xform, p0, nx, ny, nz, 0, 0))
			b := m.AddVertex(mlthXformAndNorm(xform, p1, nx, ny, nz, 1, 0))
			c := m.AddVertex(mlthXformAndNorm(xform, p2, nx, ny, nz, 1, slopeLen))
			d := m.AddVertex(mlthXformAndNorm(xform, p3, nx, ny, nz, 0, slopeLen))
			m.AddTri(a, b, c)
			m.AddTri(a, c, d)
		}

		// Top roof surface.
		if side > 0 {
			addQuad(
				[3]float64{-hx, eaveTop[1], eaveTop[2]},
				[3]float64{hx, eaveTop[1], eaveTop[2]},
				[3]float64{hx, ridgeTop[1], ridgeTop[2]},
				[3]float64{-hx, ridgeTop[1], ridgeTop[2]},
				[3]float64{0, nyL, nzL},
			)
			// Underside.
			addQuad(
				[3]float64{-hx, ridgeBot[1], ridgeBot[2]},
				[3]float64{hx, ridgeBot[1], ridgeBot[2]},
				[3]float64{hx, eaveBot[1], eaveBot[2]},
				[3]float64{-hx, eaveBot[1], eaveBot[2]},
				[3]float64{0, -nyL, -nzL},
			)
			// Eave fascia.
			addQuad(
				[3]float64{-hx, eaveBot[1], eaveBot[2]},
				[3]float64{hx, eaveBot[1], eaveBot[2]},
				[3]float64{hx, eaveTop[1], eaveTop[2]},
				[3]float64{-hx, eaveTop[1], eaveTop[2]},
				[3]float64{0, 0, 1},
			)
		} else {
			addQuad(
				[3]float64{hx, eaveTop[1], eaveTop[2]},
				[3]float64{-hx, eaveTop[1], eaveTop[2]},
				[3]float64{-hx, ridgeTop[1], ridgeTop[2]},
				[3]float64{hx, ridgeTop[1], ridgeTop[2]},
				[3]float64{0, nyL, nzL},
			)
			addQuad(
				[3]float64{hx, ridgeBot[1], ridgeBot[2]},
				[3]float64{-hx, ridgeBot[1], ridgeBot[2]},
				[3]float64{-hx, eaveBot[1], eaveBot[2]},
				[3]float64{hx, eaveBot[1], eaveBot[2]},
				[3]float64{0, -nyL, -nzL},
			)
			addQuad(
				[3]float64{hx, eaveBot[1], eaveBot[2]},
				[3]float64{-hx, eaveBot[1], eaveBot[2]},
				[3]float64{-hx, eaveTop[1], eaveTop[2]},
				[3]float64{hx, eaveTop[1], eaveTop[2]},
				[3]float64{0, 0, -1},
			)
		}
	}

	// Gable end triangles (+X and -X).
	for _, xSide := range []float64{-1, 1} {
		x := xSide * (width * 0.5)
		nx, ny, nz := rotN(xSide, 0, 0)
		p0 := [3]float64{x, 0, -depth * 0.5}
		p1 := [3]float64{x, 0, depth * 0.5}
		p2 := [3]float64{x, ridgeH, 0}
		if xSide > 0 {
			a := m.AddVertex(mlthXformAndNorm(xform, p1, nx, ny, nz, 0, 0))
			b := m.AddVertex(mlthXformAndNorm(xform, p0, nx, ny, nz, 1, 0))
			c := m.AddVertex(mlthXformAndNorm(xform, p2, nx, ny, nz, 0.5, 1))
			m.AddTri(a, b, c)
		} else {
			a := m.AddVertex(mlthXformAndNorm(xform, p0, nx, ny, nz, 0, 0))
			b := m.AddVertex(mlthXformAndNorm(xform, p1, nx, ny, nz, 1, 0))
			c := m.AddVertex(mlthXformAndNorm(xform, p2, nx, ny, nz, 0.5, 1))
			m.AddTri(a, b, c)
		}
	}
}

func mlthXformAndNorm(xform func(lx, ly, lz float64) (float64, float64, float64), p [3]float64, nx, ny, nz, u, v float64) (float64, float64, float64, float64, float64, float64, float64, float64) {
	px, py, pz := xform(p[0], p[1], p[2])
	return px, py, pz, nx, ny, nz, u, v
}

// mlthAddBandedShaft builds a tapered shaft split into alternating tower and stripe bands.
func mlthAddBandedShaft(tower, stripe *mlthSubmesh, y0, y1, r0, r1 float64, sides int, rotOffset float64, flatSides bool, stripes int) {
	if stripes <= 1 {
		mlthAddCylinderOriented(tower, mlthVec3{0, y0, 0}, mlthVec3{0, y1, 0}, r0, r1, sides, rotOffset, flatSides, true, true)
		return
	}
	for i := 0; i < stripes; i++ {
		t0 := float64(i) / float64(stripes)
		t1 := float64(i+1) / float64(stripes)
		by0 := y0 + (y1-y0)*t0
		by1 := y0 + (y1-y0)*t1
		br0 := r0 + (r1-r0)*t0
		br1 := r0 + (r1-r0)*t1
		target := tower
		if i%2 == 1 {
			target = stripe
		}
		mlthAddCylinderOriented(target, mlthVec3{0, by0, 0}, mlthVec3{0, by1, 0}, br0, br1, sides, rotOffset, flatSides, i == 0, i == stripes-1)
	}
}

// mlthAddRailing adds a gallery perimeter railing with vertical posts and top/mid rails.
func mlthAddRailing(m *mlthSubmesh, yDeck, radius, railH float64, posts int, postR float64, rotOffset float64) {
	if posts < 4 || radius <= 0 || railH <= 0 {
		return
	}
	ptsTop := make([]mlthVec3, posts)
	ptsMid := make([]mlthVec3, posts)
	for i := 0; i < posts; i++ {
		a := rotOffset + 2.0*math.Pi*float64(i)/float64(posts)
		px := radius * math.Cos(a)
		pz := radius * math.Sin(a)
		mlthAddCylinderOriented(m, mlthVec3{px, yDeck, pz}, mlthVec3{px, yDeck + railH, pz}, postR, postR*0.92, 6, a, false, false, true)
		ptsTop[i] = mlthVec3{px, yDeck + railH, pz}
		ptsMid[i] = mlthVec3{px, yDeck + railH*0.52, pz}
	}
	railR := postR * 0.88
	for i := 0; i < posts; i++ {
		j := (i + 1) % posts
		mlthAddCylinderOriented(m, ptsTop[i], ptsTop[j], railR, railR, 6, 0, false, true, true)
		mlthAddCylinderOriented(m, ptsMid[i], ptsMid[j], railR*0.72, railR*0.72, 6, 0, false, true, true)
	}
}

// mlthAddDoorway adds a projecting stone entrance portal with recessed door and entry steps at azimuth angle.
func mlthAddDoorway(stoneM, doorM *mlthSubmesh, wallR, yBase, angle, width, height, depth float64) {
	ca, sa := math.Cos(angle), math.Sin(angle)
	cx := (wallR + depth*0.35) * sa
	cz := (wallR + depth*0.35) * ca

	// Outer stone portal frame.
	mlthAddBox(stoneM, cx, yBase+height*0.52, cz, width*1.28, height*1.04, depth, angle)
	// Pediment lintel cap.
	mlthAddBox(stoneM, cx, yBase+height*1.08, cz, width*1.46, height*0.14, depth*1.18, angle)
	// Recessed door leaf slightly proud of portal face.
	doorDist := wallR + depth*0.82
	mlthAddBox(doorM, doorDist*sa, yBase+height*0.46, doorDist*ca, width*0.78, height*0.86, depth*0.16, angle)

	// Two stone entry steps descending toward Y=0 if yBase > 0.
	if yBase > 0.05 {
		steps := 3
		for i := 0; i < steps; i++ {
			frac := float64(steps-i) / float64(steps)
			sh := yBase * frac
			sd := depth * (0.65 + 0.35*float64(i+1))
			dist := wallR + depth*0.75 + sd*0.35
			mlthAddBox(stoneM, dist*sa, sh*0.5, dist*ca, width*(1.25+0.12*float64(i)), sh, sd*0.55, angle)
		}
	}
}

// mlthAddWallWindow places a framed glowing window flush on a cylindrical/tapered tower surface.
func mlthAddWallWindow(frameM, lightM *mlthSubmesh, wallR, yCenter, angle, width, height, depth float64) {
	ca, sa := math.Cos(angle), math.Sin(angle)
	fx := (wallR + depth*0.25) * sa
	fz := (wallR + depth*0.25) * ca
	mlthAddBox(frameM, fx, yCenter, fz, width*1.24, height*1.20, depth, angle)
	// Sill & lintel ledges.
	sx := (wallR + depth*0.42) * sa
	sz := (wallR + depth*0.42) * ca
	mlthAddBox(frameM, sx, yCenter-height*0.58, sz, width*1.38, height*0.14, depth*1.3, angle)
	mlthAddBox(frameM, sx, yCenter+height*0.58, sz, width*1.36, height*0.12, depth*1.2, angle)
	// Glowing pane.
	gx := (wallR + depth*0.74) * sa
	gz := (wallR + depth*0.74) * ca
	mlthAddBox(lightM, gx, yCenter, gz, width*0.82, height*0.84, depth*0.14, angle)
}

// mlthAddLadder builds a steel exterior service ladder along a sloped face from (r0, y0) to (r1, y1).
func mlthAddLadder(m *mlthSubmesh, r0, y0, r1, y1, angle, width, rungStep float64) {
	ca, sa := math.Cos(angle), math.Sin(angle)
	tx, tz := ca, -sa // Tangent perpendicular to outward radial (sa, ca).
	railR := math.Max(0.035, width*0.07)

	for _, side := range []float64{-0.5, 0.5} {
		p0 := mlthVec3{r0*sa + side*width*tx, y0, r0*ca + side*width*tz}
		p1 := mlthVec3{r1*sa + side*width*tx, y1, r1*ca + side*width*tz}
		mlthAddCylinderOriented(m, p0, p1, railR, railR, 6, 0, false, true, true)
	}

	span := y1 - y0
	rungs := int(math.Floor(span / rungStep))
	if rungs < 3 {
		rungs = 3
	}
	for i := 1; i < rungs; i++ {
		t := float64(i) / float64(rungs)
		ry := y0 + span*t
		rr := r0 + (r1-r0)*t
		a := mlthVec3{rr*sa - 0.5*width*tx, ry, rr*ca - 0.5*width*tz}
		b := mlthVec3{rr*sa + 0.5*width*tx, ry, rr*ca + 0.5*width*tz}
		mlthAddCylinderOriented(m, a, b, railR*0.75, railR*0.75, 6, 0, false, true, true)
	}
}

// mlthAddFresnelLantern builds the watch-room parapet, glass mullions, and glowing Fresnel lens core.
func mlthAddFresnelLantern(b *mlthBuckets, yParapet, yLanternBot, yLanternTop, lanternR float64, segs, mullionCount int) {
	// Parapet drum.
	mlthAddCylinderOriented(b.tower, mlthVec3{0, yParapet, 0}, mlthVec3{0, yLanternBot, 0}, lanternR*1.04, lanternR*1.02, segs, 0, false, true, true)
	// Sill & cornice rings.
	ringR := math.Max(0.04, lanternR*0.045)
	mlthAddTorusOriented(b.roof, mlthVec3{0, yLanternBot, 0}, mlthVec3{0, 1, 0}, lanternR*0.98, ringR, segs, 8)
	mlthAddTorusOriented(b.roof, mlthVec3{0, yLanternTop, 0}, mlthVec3{0, 1, 0}, lanternR*0.98, ringR, segs, 8)

	// Vertical iron glazing mullions.
	mullionR := math.Max(0.03, lanternR*0.032)
	for i := 0; i < mullionCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(mullionCount)
		mx := lanternR * 0.96 * math.Cos(a)
		mz := lanternR * 0.96 * math.Sin(a)
		mlthAddCylinderOriented(b.roof, mlthVec3{mx, yLanternBot, mz}, mlthVec3{mx, yLanternTop, mz}, mullionR, mullionR, 6, a, false, false, false)
	}

	// Emissive Fresnel lens drum + concentric bullseye torus rings.
	lensH := yLanternTop - yLanternBot
	lensY0 := yLanternBot + lensH*0.12
	lensY1 := yLanternTop - lensH*0.12
	lensR := lanternR * 0.62
	mlthAddCylinderOriented(b.light, mlthVec3{0, lensY0, 0}, mlthVec3{0, lensY1, 0}, lensR*0.92, lensR*0.92, segs, 0, false, true, true)
	for _, frac := range []float64{0.25, 0.50, 0.75} {
		ry := lensY0 + (lensY1-lensY0)*frac
		mlthAddTorusOriented(b.light, mlthVec3{0, ry, 0}, mlthVec3{0, 1, 0}, lensR*0.96, lensR*0.11, segs, 8)
	}
}

// mlthBuildCoastal constructs a classic tapered red-and-white banded coastal masonry lighthouse.
func mlthBuildCoastal(cfg mlthNormalizedOpts, rng *mlthRNG, b *mlthBuckets) {
	H := cfg.height
	baseR := cfg.baseRadius
	topR := cfg.topRadius
	galR := math.Max(cfg.galleryRadius, topR*1.12)
	segs := cfg.segments

	// Subtle seed variation on window azimuth & finial ball.
	winPhase := rng.Float64() * 2.0 * math.Pi

	// 1. Stepped stone plinth (grounded at Y = 0).
	yPlinth1 := 0.045 * H
	yPlinth2 := 0.085 * H
	mlthAddCylinderOriented(b.stone, mlthVec3{0, 0, 0}, mlthVec3{0, yPlinth1, 0}, baseR*1.20, baseR*1.16, segs, 0, false, true, true)
	mlthAddCylinderOriented(b.stone, mlthVec3{0, yPlinth1, 0}, mlthVec3{0, yPlinth2, 0}, baseR*1.12, baseR*1.05, segs, 0, false, false, true)

	// 2. Tapered banded masonry tower shaft.
	yShaftEnd := 0.71 * H
	mlthAddBandedShaft(b.tower, b.stripe, yPlinth2, yShaftEnd, baseR, topR, segs, 0, false, cfg.stripes)
	if cfg.stripes <= 1 {
		// Ensure stripe material is still present as a trim collar under the gallery.
		mlthAddCylinderOriented(b.stripe, mlthVec3{0, yShaftEnd - 0.02*H, 0}, mlthVec3{0, yShaftEnd, 0}, topR*1.05, topR*1.06, segs, 0, false, true, true)
	}

	// Entry doorway on +Z face.
	doorH := math.Min(0.11*H, baseR*1.05)
	doorW := math.Min(baseR*0.58, doorH*0.56)
	mlthAddDoorway(b.stone, b.roof, baseR*0.97, yPlinth2*0.95, 0, doorW, doorH, baseR*0.26)

	// Spiral tower windows.
	for i := 0; i < 4; i++ {
		t := 0.24 + 0.16*float64(i)
		wy := yPlinth2 + (yShaftEnd-yPlinth2)*t
		wr := baseR + (topR-baseR)*t
		ang := winPhase + float64(i)*math.Pi*0.62
		mlthAddWallWindow(b.roof, b.light, wr*0.98, wy, ang, topR*0.28, topR*0.42, topR*0.12)
	}

	// 3. Cantilevered corbel & gallery deck.
	yGalBot := 0.71 * H
	yGalTop := 0.755 * H
	mlthAddCylinderOriented(b.stone, mlthVec3{0, yGalBot, 0}, mlthVec3{0, yGalBot + 0.025*H, 0}, topR, galR*0.96, segs, 0, false, false, true)
	mlthAddCylinderOriented(b.stone, mlthVec3{0, yGalBot + 0.025*H, 0}, mlthVec3{0, yGalTop, 0}, galR, galR, segs, 0, false, true, true)
	mlthAddTorusOriented(b.stripe, mlthVec3{0, yGalTop - 0.008*H, 0}, mlthVec3{0, 1, 0}, galR, 0.007*H, segs, 8)

	// Corbel brackets underneath gallery deck.
	bracketCount := 12
	for i := 0; i < bracketCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(bracketCount)
		p0 := mlthVec3{topR * 0.96 * math.Cos(a), yGalBot - 0.022*H, topR * 0.96 * math.Sin(a)}
		p1 := mlthVec3{galR * 0.92 * math.Cos(a), yGalBot + 0.025*H, galR * 0.92 * math.Sin(a)}
		mlthAddCylinderOriented(b.stone, p0, p1, topR*0.07, topR*0.09, 6, a, true, true, true)
	}

	// Iron gallery railing.
	mlthAddRailing(b.roof, yGalTop, galR*0.94, 0.046*H, 16, math.Max(0.03, topR*0.025), 0)

	// 4. Watch room & glass lantern room with Fresnel lens.
	yLanternBot := 0.795 * H
	yLanternTop := 0.895 * H
	lanternR := topR * 0.80
	mlthAddFresnelLantern(b, yGalTop, yLanternBot, yLanternTop, lanternR, segs, 10)

	// 5. Copper cupola dome, vent ball & lightning rod finial reaching exact Y = H.
	yDomeTop := 0.952 * H
	mlthAddDome(b.roof, yLanternTop, lanternR*1.08, yDomeTop-yLanternTop, segs, 6, true)
	ballR := math.Max(0.08, lanternR*0.14)
	mlthAddSphere(b.stripe, 0, yDomeTop+ballR*0.65, 0, ballR, 12, 8)
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yDomeTop + ballR*1.1, 0}, mlthVec3{0, H, 0}, ballR*0.26, ballR*0.05, 8, 0, false, false, true)
}

// mlthBuildStone constructs a weathered granite headland lighthouse with a square keeper's annex cottage.
func mlthBuildStone(cfg mlthNormalizedOpts, rng *mlthRNG, b *mlthBuckets) {
	H := cfg.height
	baseR := cfg.baseRadius
	topR := cfg.topRadius
	galR := math.Max(cfg.galleryRadius, topR*1.15)
	segs := cfg.segments

	cottageSide := 1.0
	if rng.Float64() < 0.5 {
		cottageSide = -1.0
	}

	// 1. Broad weathered granite headland foundation.
	yBase := 0.085 * H
	mlthAddCylinderOriented(b.stone, mlthVec3{0, 0, 0}, mlthVec3{0, yBase, 0}, baseR*1.32, baseR*1.16, segs, 0, false, true, true)

	// 2. Square keeper's annex cottage grounded at Y = 0.
	cotW := baseR * 1.45
	cotD := baseR * 1.25
	cotH := math.Min(0.24*H, baseR*1.75)
	cotX := cottageSide * (baseR*0.86 + cotW*0.42)
	mlthAddBox(b.stone, cotX, cotH*0.5, 0, cotW, cotH, cotD, 0)
	// Pitched slate gable roof.
	mlthAddGableRoof(b.roof, cotX, cotH, 0, cotW, cotD, cotH*0.42, baseR*0.12, 0)
	// Stone chimney.
	chimX := cotX + cottageSide*cotW*0.28
	chimH := cotH * 0.62
	mlthAddBox(b.stone, chimX, cotH+chimH*0.45, -cotD*0.22, baseR*0.28, chimH, baseR*0.28, 0)
	mlthAddBox(b.stripe, chimX, cotH+chimH*0.92, -cotD*0.22, baseR*0.34, baseR*0.10, baseR*0.34, 0)
	// Cottage front & back glowing windows + door.
	for _, zSide := range []float64{-1, 1} {
		mlthAddBox(b.roof, cotX+cottageSide*cotW*0.15, cotH*0.54, zSide*(cotD*0.505), cotW*0.22, cotH*0.32, baseR*0.06, 0)
		mlthAddBox(b.light, cotX+cottageSide*cotW*0.15, cotH*0.54, zSide*(cotD*0.53), cotW*0.16, cotH*0.24, baseR*0.03, 0)
	}
	// Cottage entry door on +Z.
	mlthAddBox(b.roof, cotX-cottageSide*cotW*0.18, cotH*0.34, cotD*0.51, cotW*0.20, cotH*0.64, baseR*0.07, 0)

	// 3. Tapered granite tower shaft with stone string-course bands.
	yShaftEnd := 0.73 * H
	mlthAddCylinderOriented(b.tower, mlthVec3{0, yBase, 0}, mlthVec3{0, yShaftEnd, 0}, baseR, topR, segs, 0, false, true, true)
	bandCount := cfg.stripes
	if bandCount < 2 {
		bandCount = 2
	}
	if bandCount > 8 {
		bandCount = 8
	}
	for i := 1; i <= bandCount; i++ {
		t := float64(i) / float64(bandCount+1)
		by := yBase + (yShaftEnd-yBase)*t
		br := baseR + (topR-baseR)*t
		mlthAddCylinderOriented(b.stripe, mlthVec3{0, by - 0.008*H, 0}, mlthVec3{0, by + 0.008*H, 0}, br*1.045, br*1.045, segs, 0, false, true, true)
	}

	// Arched windows spiraling up the stone shaft.
	for i := 0; i < 4; i++ {
		t := 0.25 + 0.17*float64(i)
		wy := yBase + (yShaftEnd-yBase)*t
		wr := baseR + (topR-baseR)*t
		ang := float64(i)*math.Pi*0.68 + 0.45
		mlthAddWallWindow(b.stone, b.light, wr*0.99, wy, ang, topR*0.26, topR*0.44, topR*0.13)
	}

	// 4. Heavy corbeled stone gallery & timber/iron railing.
	yGalTop := 0.775 * H
	mlthAddCylinderOriented(b.stone, mlthVec3{0, yShaftEnd, 0}, mlthVec3{0, yGalTop - 0.015*H, 0}, topR, galR, segs, 0, false, false, true)
	mlthAddCylinderOriented(b.stone, mlthVec3{0, yGalTop - 0.015*H, 0}, mlthVec3{0, yGalTop, 0}, galR, galR, segs, 0, false, true, true)
	mlthAddRailing(b.roof, yGalTop, galR*0.93, 0.045*H, 14, math.Max(0.035, topR*0.028), 0)

	// 5. Lantern room with Fresnel core.
	yLanternBot := 0.81 * H
	yLanternTop := 0.90 * H
	lanternR := topR * 0.78
	mlthAddFresnelLantern(b, yGalTop, yLanternBot, yLanternTop, lanternR, segs, 8)

	// 6. Steep conical slate roof & weathervane finial reaching Y = H.
	yRoofTop := 0.958 * H
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yLanternTop, 0}, mlthVec3{0, yRoofTop, 0}, lanternR*1.12, lanternR*0.08, segs, 0, false, true, true)
	mlthAddSphere(b.stripe, 0, yRoofTop, 0, math.Max(0.07, lanternR*0.11), 10, 6)
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yRoofTop, 0}, mlthVec3{0, H, 0}, lanternR*0.03, lanternR*0.015, 6, 0, false, false, true)
	// Crossbar weathervane arrow.
	vaneY := yRoofTop + (H-yRoofTop)*0.55
	mlthAddCylinderOriented(b.roof, mlthVec3{-lanternR * 0.35, vaneY, 0}, mlthVec3{lanternR * 0.35, vaneY, 0}, lanternR*0.02, lanternR*0.02, 6, 0, false, true, true)
}

// mlthBuildHarbor constructs a compact octagonal cast-iron pier beacon with bolted flanges and steel ladder.
func mlthBuildHarbor(cfg mlthNormalizedOpts, rng *mlthRNG, b *mlthBuckets) {
	H := cfg.height
	baseR := cfg.baseRadius
	topR := cfg.topRadius
	galR := math.Max(cfg.galleryRadius, topR*1.16)
	oct := 8
	rotOff := math.Pi / 8.0

	// 1. Octagonal concrete/stone pier base.
	yPlinth := 0.11 * H
	mlthAddCylinderOriented(b.stone, mlthVec3{0, 0, 0}, mlthVec3{0, yPlinth, 0}, baseR*1.18, baseR*1.10, oct, rotOff, true, true, true)

	// 2. Octagonal cast-iron tapered tower with alternating bands & bolted flange collars.
	yShaftEnd := 0.70 * H
	mlthAddBandedShaft(b.tower, b.stripe, yPlinth, yShaftEnd, baseR*0.96, topR, oct, rotOff, true, cfg.stripes)
	if cfg.stripes <= 1 {
		mlthAddCylinderOriented(b.stripe, mlthVec3{0, yShaftEnd - 0.02*H, 0}, mlthVec3{0, yShaftEnd, 0}, topR*1.04, topR*1.04, oct, rotOff, true, true, true)
	}

	// Bolted cast-iron flange rings along the octagonal tower.
	flanges := 4
	for i := 0; i < flanges; i++ {
		t := float64(i) / float64(flanges)
		fy := yPlinth + (yShaftEnd-yPlinth)*t
		fr := baseR*0.96 + (topR-baseR*0.96)*t
		flangeR := fr * 1.10
		flangeH := 0.014 * H
		mlthAddCylinderOriented(b.roof, mlthVec3{0, fy, 0}, mlthVec3{0, fy + flangeH, 0}, flangeR, flangeR, oct, rotOff, true, true, true)
		// Hex bolts around each flange.
		boltR := math.Max(0.03, fr*0.035)
		for k := 0; k < oct; k++ {
			a := rotOff + 2.0*math.Pi*float64(k)/float64(oct)
			bx := flangeR * 0.90 * math.Cos(a)
			bz := flangeR * 0.90 * math.Sin(a)
			mlthAddCylinderOriented(b.stripe, mlthVec3{bx, fy + flangeH, bz}, mlthVec3{bx, fy + flangeH + boltR*1.2, bz}, boltR, boltR, 6, a, true, false, true)
		}
	}

	// Cast-iron access hatch door on +Z face.
	mlthAddDoorway(b.roof, b.stone, baseR*0.88, yPlinth*0.96, 0, baseR*0.48, math.Min(0.13*H, baseR*0.95), baseR*0.18)

	// Exterior steel service ladder on opposite face (-Z, slightly shifted by seed).
	ladAngle := math.Pi + (rng.Float64()-0.5)*0.02
	mlthAddLadder(b.roof, baseR*1.03, yPlinth, topR*1.06, yShaftEnd+0.035*H, ladAngle, topR*0.26, math.Max(0.32, H*0.028))

	// 3. Octagonal steel gallery deck & railing.
	yGalTop := 0.74 * H
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yShaftEnd, 0}, mlthVec3{0, yGalTop, 0}, topR*1.02, galR, oct, rotOff, true, true, true)
	mlthAddRailing(b.roof, yGalTop, galR*0.92, 0.048*H, oct, math.Max(0.03, topR*0.026), rotOff)

	// 4. Octagonal signal lantern housing & bright cylindrical signal core.
	yLanternBot := 0.775 * H
	yLanternTop := 0.90 * H
	lanternR := topR * 0.82
	mlthAddFresnelLantern(b, yGalTop, yLanternBot, yLanternTop, lanternR, oct, oct)

	// 5. Octagonal pitched iron cap & topmark finial reaching Y = H.
	yCapTop := 0.952 * H
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yLanternTop, 0}, mlthVec3{0, yCapTop, 0}, lanternR*1.10, lanternR*0.12, oct, rotOff, true, true, true)
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yCapTop, 0}, mlthVec3{0, H, 0}, lanternR*0.04, lanternR*0.02, 6, 0, false, false, true)
	mlthAddSphere(b.stripe, 0, yCapTop+(H-yCapTop)*0.55, 0, math.Max(0.08, lanternR*0.13), 10, 6)
}

// mlthBuildPharos constructs an ancient tiered limestone harbor lighthouse inspired by Alexandria.
func mlthBuildPharos(cfg mlthNormalizedOpts, rng *mlthRNG, b *mlthBuckets) {
	H := cfg.height
	baseR := cfg.baseRadius
	topR := cfg.topRadius
	galR := math.Max(cfg.galleryRadius, topR*1.12)
	segs := cfg.segments
	sqRot := math.Pi / 4.0

	flameScale := 0.94 + rng.Float64()*0.12

	// 1. Stepped square stone podium & Tier 1 battered square tower.
	yPodium := 0.06 * H
	mlthAddCylinderOriented(b.stone, mlthVec3{0, 0, 0}, mlthVec3{0, yPodium, 0}, baseR*1.40, baseR*1.32, 4, sqRot, true, true, true)

	yTier1Top := 0.44 * H
	mlthAddCylinderOriented(b.tower, mlthVec3{0, yPodium, 0}, mlthVec3{0, yTier1Top, 0}, baseR*1.24, baseR*1.04, 4, sqRot, true, false, true)
	// Cornice & parapet merlons atop Tier 1.
	mlthAddCylinderOriented(b.stripe, mlthVec3{0, yTier1Top - 0.02*H, 0}, mlthVec3{0, yTier1Top + 0.012*H, 0}, baseR*1.08, baseR*1.12, 4, sqRot, true, true, true)
	for i := 0; i < 4; i++ {
		a := sqRot + float64(i)*math.Pi*0.5
		mx := baseR * 0.98 * math.Cos(a)
		mz := baseR * 0.98 * math.Sin(a)
		mlthAddBox(b.stone, mx, yTier1Top+0.026*H, mz, baseR*0.24, 0.032*H, baseR*0.24, 0)
	}
	// Grand monumental doorway on +Z face.
	mlthAddDoorway(b.stone, b.roof, baseR*0.85, yPodium, 0, baseR*0.56, 0.12*H, baseR*0.28)

	// 2. Tier 2 octagonal limestone mid-tower.
	yTier2Top := 0.72 * H
	octR0 := baseR * 0.84
	octR1 := math.Max(topR*1.05, baseR*0.64)
	pharosBands := cfg.stripes
	if pharosBands < 2 {
		pharosBands = 2
	}
	if pharosBands > 5 {
		pharosBands = 5
	}
	mlthAddBandedShaft(b.tower, b.stripe, yTier1Top, yTier2Top, octR0, octR1, 8, math.Pi/8.0, true, pharosBands)
	mlthAddCylinderOriented(b.stone, mlthVec3{0, yTier2Top - 0.018*H, 0}, mlthVec3{0, yTier2Top + 0.014*H, 0}, octR1*1.04, galR, 8, math.Pi/8.0, true, true, true)

	// Narrow slit windows on Tier 1 and Tier 2.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		mlthAddWallWindow(b.stone, b.light, baseR*0.80, 0.28*H, ang, baseR*0.18, baseR*0.36, baseR*0.10)
	}

	// 3. Tier 3 circular pillared brazier crown.
	yCrownBot := yTier2Top + 0.014*H
	yCrownTop := 0.89 * H
	colRingR := topR * 0.84
	colR := math.Max(0.08, topR*0.10)
	for i := 0; i < 8; i++ {
		a := 2.0 * math.Pi * float64(i) / 8.0
		cx := colRingR * math.Cos(a)
		cz := colRingR * math.Sin(a)
		mlthAddCylinderOriented(b.stone, mlthVec3{cx, yCrownBot, cz}, mlthVec3{cx, yCrownTop, cz}, colR*1.12, colR*0.92, 10, a, false, true, true)
	}
	// Bronze fire brazier bowl + glowing multi-layered fire beacon.
	brazierY := yCrownBot + (yCrownTop-yCrownBot)*0.22
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yCrownBot, 0}, mlthVec3{0, brazierY, 0}, topR*0.36, topR*0.58, segs, 0, false, true, true)
	mlthAddCylinderOriented(b.light, mlthVec3{0, brazierY, 0}, mlthVec3{0, yCrownTop - 0.025*H, 0}, topR*0.48*flameScale, topR*0.08, segs, 0, false, true, true)
	mlthAddSphere(b.light, 0, brazierY+topR*0.24, 0, topR*0.36*flameScale, 14, 10)

	// 4. Entablature, bronze tholos cupola, and pinnacle finial reaching exact Y = H.
	mlthAddCylinderOriented(b.stripe, mlthVec3{0, yCrownTop, 0}, mlthVec3{0, yCrownTop + 0.018*H, 0}, colRingR*1.14, colRingR*1.10, segs, 0, false, true, true)
	yDomeTop := 0.955 * H
	mlthAddDome(b.roof, yCrownTop+0.018*H, colRingR*1.04, yDomeTop-(yCrownTop+0.018*H), segs, 6, true)
	mlthAddSphere(b.stripe, 0, yDomeTop+0.008*H, 0, math.Max(0.09, topR*0.14), 12, 8)
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yDomeTop + 0.012*H, 0}, mlthVec3{0, H, 0}, topR*0.06, topR*0.015, 8, 0, false, false, true)
}

// mlthBuildScifi constructs a sleek tapered composite navigation spire with holographic beacon rings and plasma core.
func mlthBuildScifi(cfg mlthNormalizedOpts, rng *mlthRNG, b *mlthBuckets) {
	H := cfg.height
	baseR := cfg.baseRadius
	topR := cfg.topRadius
	galR := math.Max(cfg.galleryRadius, topR*1.18)
	segs := cfg.segments

	ringTiltA := 0.26 + rng.Float64()*0.18
	ringTiltB := -(0.22 + rng.Float64()*0.18)

	// 1. Hexagonal armored pad foundation (grounded at Y = 0).
	yPad := 0.065 * H
	mlthAddCylinderOriented(b.stone, mlthVec3{0, 0, 0}, mlthVec3{0, yPad, 0}, baseR*1.32, baseR*1.16, 6, 0, true, true, true)

	// 2. Sleek tapered composite spire body with accent bands.
	yShaftEnd := 0.74 * H
	mlthAddBandedShaft(b.tower, b.stripe, yPad, yShaftEnd, baseR*0.92, topR*0.86, segs, 0, false, cfg.stripes)
	if cfg.stripes <= 1 {
		mlthAddTorusOriented(b.stripe, mlthVec3{0, 0.42 * H, 0}, mlthVec3{0, 1, 0}, (baseR+topR)*0.48, topR*0.06, segs, 8)
	}

	// 4 armored structural buttress fins rising from the pad + emissive vertical telemetry strips.
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(a), math.Sin(a)
		p0 := mlthVec3{baseR * 1.12 * ca, yPad * 0.55, baseR * 1.12 * sa}
		p1 := mlthVec3{topR * 0.94 * ca, 0.52 * H, topR * 0.94 * sa}
		mlthAddCylinderOriented(b.roof, p0, p1, baseR*0.16, topR*0.09, 4, a+math.Pi/4.0, true, true, true)

		// Vertical emissive strip between fins.
		sa2 := a + math.Pi*0.25
		lp0 := mlthVec3{baseR * 0.93 * math.Cos(sa2), yPad + 0.04*H, baseR * 0.93 * math.Sin(sa2)}
		lp1 := mlthVec3{topR * 0.88 * math.Cos(sa2), yShaftEnd - 0.04*H, topR * 0.88 * math.Sin(sa2)}
		mlthAddCylinderOriented(b.light, lp0, lp1, topR*0.032, topR*0.024, 6, sa2, false, true, true)
	}

	// 3. Cantilevered sensor/comms ring deck.
	yDeckTop := 0.77 * H
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yShaftEnd, 0}, mlthVec3{0, yDeckTop, 0}, topR*0.92, galR, segs, 0, false, true, true)
	mlthAddTorusOriented(b.stripe, mlthVec3{0, yDeckTop, 0}, mlthVec3{0, 1, 0}, galR*0.98, topR*0.045, segs, 8)

	// External comms pods on the deck edge.
	for i := 0; i < 3; i++ {
		a := float64(i)*2.0*math.Pi/3.0 + 0.3
		px := galR * 0.92 * math.Cos(a)
		pz := galR * 0.92 * math.Sin(a)
		mlthAddCylinderOriented(b.roof, mlthVec3{px, yDeckTop, pz}, mlthVec3{px, yDeckTop + 0.06*H, pz}, topR*0.045, topR*0.015, 6, a, false, true, true)
		mlthAddSphere(b.light, px, yDeckTop+0.062*H, pz, topR*0.042, 8, 6)
	}

	// 4. Magnetic containment emitter cage, glowing plasma core & holographic beacon rings.
	yCoreBot := yDeckTop
	yCoreTop := 0.915 * H
	yCoreMid := 0.5 * (yCoreBot + yCoreTop)
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(a), math.Sin(a)
		p0 := mlthVec3{topR * 0.88 * ca, yCoreBot, topR * 0.88 * sa}
		pMid := mlthVec3{topR * 1.05 * ca, yCoreMid, topR * 1.05 * sa}
		p1 := mlthVec3{topR * 0.72 * ca, yCoreTop, topR * 0.72 * sa}
		mlthAddCylinderOriented(b.roof, p0, pMid, topR*0.08, topR*0.07, 6, a, true, true, true)
		mlthAddCylinderOriented(b.roof, pMid, p1, topR*0.07, topR*0.06, 6, a, true, true, true)
	}

	// Plasma core sphere + vertical energy column.
	mlthAddSphere(b.light, 0, yCoreMid, 0, topR*0.46, segs, 10)
	mlthAddCylinderOriented(b.light, mlthVec3{0, yCoreBot + 0.01*H, 0}, mlthVec3{0, yCoreTop - 0.01*H, 0}, topR*0.18, topR*0.18, segs, 0, false, true, true)

	// Two tilted holographic beacon torus rings orbiting the plasma core.
	axisA := mlthUnit(mlthVec3{math.Sin(ringTiltA), math.Cos(ringTiltA), 0})
	axisB := mlthUnit(mlthVec3{0, math.Cos(ringTiltB), math.Sin(ringTiltB)})
	mlthAddTorusOriented(b.light, mlthVec3{0, yCoreMid, 0}, axisA, galR*0.92, topR*0.045, segs, 8)
	mlthAddTorusOriented(b.light, mlthVec3{0, yCoreMid, 0}, axisB, galR*1.10, topR*0.036, segs, 8)

	// 5. Crown emitter cap & central navigation spire needle reaching exact Y = H.
	yCapTop := 0.945 * H
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yCoreTop, 0}, mlthVec3{0, yCapTop, 0}, topR*0.76, topR*0.24, segs, 0, false, true, true)
	mlthAddTorusOriented(b.stripe, mlthVec3{0, yCapTop - 0.008*H, 0}, mlthVec3{0, 1, 0}, topR*0.42, topR*0.04, segs, 8)
	mlthAddCylinderOriented(b.roof, mlthVec3{0, yCapTop, 0}, mlthVec3{0, H, 0}, topR*0.08, topR*0.015, 8, 0, false, false, true)
}

func mlthNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mlthRNG struct {
	state uint64
}

func mlthNewRNG(seed int64) *mlthRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mlthRNG{state: s}
}

func (r *mlthRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlthRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mlthCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mlthCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mlthCleanZero(v[0]), mlthCleanZero(v[1]), mlthCleanZero(v[2])}
}

func mlthIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mlthParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mlthSRGBToLinear(float64(r) / 255.0),
		mlthSRGBToLinear(float64(g) / 255.0),
		mlthSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mlthSRGBToLinear(c float64) float64 {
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

func mlthWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshlighthouse-*.tmp")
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
