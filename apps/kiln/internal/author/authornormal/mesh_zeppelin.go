package authornormal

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
	mzplDefaultPreset    = "transatlantic"
	mzplDefaultLength    = 48.0
	mzplDefaultRadius    = 6.8
	mzplDefaultFinSpan   = 6.4
	mzplDefaultEngines   = 4
	mzplDefaultRibs      = 14
	mzplDefaultPropAngle = 22.0
	mzplDefaultSegments  = 24
	mzplDefaultSeed      = int64(1)

	mzplMinEngines  = 0
	mzplMaxEngines  = 8
	mzplMinRibs     = 4
	mzplMaxRibs     = 48
	mzplMinSegments = 8
	mzplMaxSegments = 64
)

// MeshZeppelinOptions configures BuildMeshZeppelin and WriteMeshZeppelinGLB.
type MeshZeppelinOptions struct {
	Preset       string
	Length       float64
	Radius       float64
	FinSpan      float64
	Engines      int
	Ribs         int
	PropAngle    float64
	Segments     int
	Seed         int64
	HullColor    string
	StripeColor  string
	GondolaColor string
	MetalColor   string
	LightColor   string
}

// DefaultMeshZeppelinOptions returns the default procedural zeppelin airship generator options.
func DefaultMeshZeppelinOptions() MeshZeppelinOptions {
	return MeshZeppelinOptions{
		Preset:    mzplDefaultPreset,
		Length:    mzplDefaultLength,
		Radius:    mzplDefaultRadius,
		FinSpan:   mzplDefaultFinSpan,
		Engines:   mzplDefaultEngines,
		Ribs:      mzplDefaultRibs,
		PropAngle: mzplDefaultPropAngle,
		Segments:  mzplDefaultSegments,
		Seed:      mzplDefaultSeed,
	}
}

// MeshZeppelinReport summarizes a BuildMeshZeppelin or WriteMeshZeppelinGLB run.
type MeshZeppelinReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Radius    float64    `json:"radius"`
	FinSpan   float64    `json:"finSpan"`
	Engines   int        `json:"engines"`
	Ribs      int        `json:"ribs"`
	PropAngle float64    `json:"propAngle"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mzplPresetPalette struct {
	hullHex     string
	stripeHex   string
	gondolaHex  string
	metalHex    string
	lightHex    string
	accentHex   string
	hullRough   float32
	hullMetal   float32
	stripeRough float32
	stripeMetal float32
	gondRough   float32
	gondMetal   float32
	metalRough  float32
	metalMetal  float32
	lightEmit   float32
	accentEmit  float32
}

func mzplPaletteForPreset(preset string) mzplPresetPalette {
	switch preset {
	case "military":
		return mzplPresetPalette{
			hullHex:     "#767c82",
			stripeHex:   "#242930",
			gondolaHex:  "#3b4147",
			metalHex:    "#5c636b",
			lightHex:    "#ffaa44",
			hullRough:   0.78,
			hullMetal:   0.08,
			stripeRough: 0.86,
			stripeMetal: 0.05,
			gondRough:   0.62,
			gondMetal:   0.32,
			metalRough:  0.42,
			metalMetal:  0.78,
			lightEmit:   1.55,
		}
	case "steampunk":
		return mzplPresetPalette{
			hullHex:     "#dfd2b5",
			stripeHex:   "#9e4d2c",
			gondolaHex:  "#6a3e24",
			metalHex:    "#c99a3b",
			lightHex:    "#ffbe55",
			hullRough:   0.74,
			hullMetal:   0.04,
			stripeRough: 0.56,
			stripeMetal: 0.25,
			gondRough:   0.64,
			gondMetal:   0.08,
			metalRough:  0.28,
			metalMetal:  0.88,
			lightEmit:   1.70,
		}
	case "cyberpunk":
		return mzplPresetPalette{
			hullHex:     "#1d222b",
			stripeHex:   "#2e3748",
			gondolaHex:  "#151921",
			metalHex:    "#586478",
			lightHex:    "#00f0ff",
			accentHex:   "#ff24b8",
			hullRough:   0.46,
			hullMetal:   0.52,
			stripeRough: 0.38,
			stripeMetal: 0.62,
			gondRough:   0.44,
			gondMetal:   0.58,
			metalRough:  0.26,
			metalMetal:  0.86,
			lightEmit:   2.10,
			accentEmit:  2.00,
		}
	case "dreadnought":
		return mzplPresetPalette{
			hullHex:     "#59616a",
			stripeHex:   "#8a2e24",
			gondolaHex:  "#333940",
			metalHex:    "#7c848d",
			lightHex:    "#ff7828",
			hullRough:   0.58,
			hullMetal:   0.48,
			stripeRough: 0.64,
			stripeMetal: 0.20,
			gondRough:   0.54,
			gondMetal:   0.55,
			metalRough:  0.34,
			metalMetal:  0.85,
			lightEmit:   2.05,
		}
	default: // transatlantic
		return mzplPresetPalette{
			hullHex:     "#cfd5dc",
			stripeHex:   "#9e2424",
			gondolaHex:  "#48525e",
			metalHex:    "#bcc4cc",
			lightHex:    "#ffe098",
			hullRough:   0.38,
			hullMetal:   0.42,
			stripeRough: 0.46,
			stripeMetal: 0.16,
			gondRough:   0.42,
			gondMetal:   0.48,
			metalRough:  0.24,
			metalMetal:  0.90,
			lightEmit:   1.65,
		}
	}
}

type mzplNormalizedOpts struct {
	preset       string
	length       float64
	radius       float64
	finSpan      float64
	engines      int
	ribs         int
	propAngle    float64
	propRad      float64
	segments     int
	seed         int64
	hullColor    [3]float64
	stripeColor  [3]float64
	gondolaColor [3]float64
	metalColor   [3]float64
	lightColor   [3]float64
	accentColor  [3]float64
	hasAccent    bool
	palette      mzplPresetPalette
}

func mzplNormalizeOptions(opts MeshZeppelinOptions) (mzplNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mzplDefaultPreset
	}
	switch preset {
	case "transatlantic", "military", "steampunk", "cyberpunk", "dreadnought":
	default:
		return mzplNormalizedOpts{}, fmt.Errorf("gen mesh zeppelin: unsupported preset %q (want transatlantic, military, steampunk, cyberpunk, or dreadnought)", opts.Preset)
	}

	if !mzplIsFinite(opts.Length) || opts.Length <= 0 {
		return mzplNormalizedOpts{}, fmt.Errorf("gen mesh zeppelin: length must be finite and > 0, got %v", opts.Length)
	}
	if !mzplIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mzplNormalizedOpts{}, fmt.Errorf("gen mesh zeppelin: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mzplIsFinite(opts.FinSpan) || opts.FinSpan <= 0 {
		return mzplNormalizedOpts{}, fmt.Errorf("gen mesh zeppelin: fin-span must be finite and > 0, got %v", opts.FinSpan)
	}
	if opts.Engines < mzplMinEngines || opts.Engines > mzplMaxEngines {
		return mzplNormalizedOpts{}, fmt.Errorf("gen mesh zeppelin: engines must be in [%d, %d], got %d", mzplMinEngines, mzplMaxEngines, opts.Engines)
	}
	if opts.Ribs < mzplMinRibs || opts.Ribs > mzplMaxRibs {
		return mzplNormalizedOpts{}, fmt.Errorf("gen mesh zeppelin: ribs must be in [%d, %d], got %d", mzplMinRibs, mzplMaxRibs, opts.Ribs)
	}
	if !mzplIsFinite(opts.PropAngle) {
		return mzplNormalizedOpts{}, fmt.Errorf("gen mesh zeppelin: prop-angle must be finite, got %v", opts.PropAngle)
	}
	if opts.Segments < mzplMinSegments || opts.Segments > mzplMaxSegments {
		return mzplNormalizedOpts{}, fmt.Errorf("gen mesh zeppelin: segments must be in [%d, %d], got %d", mzplMinSegments, mzplMaxSegments, opts.Segments)
	}

	pal := mzplPaletteForPreset(preset)

	parseOrDefault := func(flagName, raw, def string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		col, err := mzplParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", flagName, err)
		}
		return col, nil
	}

	hullColor, err := parseOrDefault("hull-color", opts.HullColor, pal.hullHex)
	if err != nil {
		return mzplNormalizedOpts{}, err
	}
	stripeColor, err := parseOrDefault("stripe-color", opts.StripeColor, pal.stripeHex)
	if err != nil {
		return mzplNormalizedOpts{}, err
	}
	gondolaColor, err := parseOrDefault("gondola-color", opts.GondolaColor, pal.gondolaHex)
	if err != nil {
		return mzplNormalizedOpts{}, err
	}
	metalColor, err := parseOrDefault("metal-color", opts.MetalColor, pal.metalHex)
	if err != nil {
		return mzplNormalizedOpts{}, err
	}
	lightColor, err := parseOrDefault("light-color", opts.LightColor, pal.lightHex)
	if err != nil {
		return mzplNormalizedOpts{}, err
	}

	var accentColor [3]float64
	hasAccent := false
	if pal.accentHex != "" {
		accentColor, err = mzplParseHexRGBLinear(pal.accentHex)
		if err != nil {
			return mzplNormalizedOpts{}, err
		}
		hasAccent = true
	}

	return mzplNormalizedOpts{
		preset:       preset,
		length:       opts.Length,
		radius:       opts.Radius,
		finSpan:      opts.FinSpan,
		engines:      opts.Engines,
		ribs:         opts.Ribs,
		propAngle:    opts.PropAngle,
		propRad:      opts.PropAngle * math.Pi / 180.0,
		segments:     opts.Segments,
		seed:         opts.Seed,
		hullColor:    hullColor,
		stripeColor:  stripeColor,
		gondolaColor: gondolaColor,
		metalColor:   metalColor,
		lightColor:   lightColor,
		accentColor:  accentColor,
		hasAccent:    hasAccent,
		palette:      pal,
	}, nil
}

type mzplMaterialBuckets struct {
	hull    *mzplSubmesh
	stripe  *mzplSubmesh
	gondola *mzplSubmesh
	metal   *mzplSubmesh
	light   *mzplSubmesh
	accent  *mzplSubmesh
}

// BuildMeshZeppelin constructs a deterministic procedural rigid zeppelin / dirigible airship model.
func BuildMeshZeppelin(opts MeshZeppelinOptions) (*scenemodel.Built, MeshZeppelinReport, error) {
	cfg, err := mzplNormalizeOptions(opts)
	if err != nil {
		return nil, MeshZeppelinReport{}, err
	}

	mb := &mzplMaterialBuckets{
		hull:    &mzplSubmesh{},
		stripe:  &mzplSubmesh{},
		gondola: &mzplSubmesh{},
		metal:   &mzplSubmesh{},
		light:   &mzplSubmesh{},
		accent:  &mzplSubmesh{},
	}
	rng := mzplNewRNG(cfg.seed)

	switch cfg.preset {
	case "transatlantic":
		mzplBuildTransatlantic(cfg, rng, mb)
	case "military":
		mzplBuildMilitary(cfg, rng, mb)
	case "steampunk":
		mzplBuildSteampunk(cfg, rng, mb)
	case "cyberpunk":
		mzplBuildCyberpunk(cfg, rng, mb)
	case "dreadnought":
		mzplBuildDreadnought(cfg, rng, mb)
	}

	// Ground the airship so the lowest vertex sits at Y = 0.
	allBuckets := []*mzplSubmesh{mb.hull, mb.stripe, mb.gondola, mb.metal, mb.light, mb.accent}
	minY := math.Inf(1)
	for _, b := range allBuckets {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, b := range allBuckets {
			for i := range b.positions {
				b.positions[i].Y += shift
			}
		}
	}

	pal := cfg.palette
	type matSpec struct {
		name      string
		sub       *mzplSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	specs := []matSpec{
		{
			name:      "zeppelin_hull",
			sub:       mb.hull,
			color:     cfg.hullColor,
			roughness: pal.hullRough,
			metallic:  pal.hullMetal,
		},
		{
			name:      "zeppelin_stripe",
			sub:       mb.stripe,
			color:     cfg.stripeColor,
			roughness: pal.stripeRough,
			metallic:  pal.stripeMetal,
		},
		{
			name:      "zeppelin_gondola",
			sub:       mb.gondola,
			color:     cfg.gondolaColor,
			roughness: pal.gondRough,
			metallic:  pal.gondMetal,
		},
		{
			name:      "zeppelin_metal",
			sub:       mb.metal,
			color:     cfg.metalColor,
			roughness: pal.metalRough,
			metallic:  pal.metalMetal,
		},
		{
			name:      "zeppelin_light",
			sub:       mb.light,
			color:     cfg.lightColor,
			roughness: 0.18,
			metallic:  0.05,
			emissive: math3d.Vec3{
				X: float32(cfg.lightColor[0]) * pal.lightEmit,
				Y: float32(cfg.lightColor[1]) * pal.lightEmit,
				Z: float32(cfg.lightColor[2]) * pal.lightEmit,
			},
		},
	}
	if cfg.hasAccent && len(mb.accent.positions) > 0 {
		specs = append(specs, matSpec{
			name:      "zeppelin_holo_accent",
			sub:       mb.accent,
			color:     cfg.accentColor,
			roughness: 0.16,
			metallic:  0.05,
			emissive: math3d.Vec3{
				X: float32(cfg.accentColor[0]) * pal.accentEmit,
				Y: float32(cfg.accentColor[1]) * pal.accentEmit,
				Z: float32(cfg.accentColor[2]) * pal.accentEmit,
			},
		})
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 || len(sp.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        sp.name,
			DoubleSided: sp.name == "zeppelin_metal", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(sp.color[0]),
				Y: float32(sp.color[1]),
				Z: float32(sp.color[2]),
				W: 1.0,
			},
			Roughness: sp.roughness,
			Metallic:  sp.metallic,
			Emissive:  sp.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   sp.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sp.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("zeppelin")
	if err := root.AddChild(node); err != nil {
		return nil, MeshZeppelinReport{}, fmt.Errorf("gen mesh zeppelin: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"zeppelin": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "zeppelin",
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

	rep := MeshZeppelinReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Radius:    cfg.radius,
		FinSpan:   cfg.finSpan,
		Engines:   cfg.engines,
		Ribs:      cfg.ribs,
		PropAngle: cfg.propAngle,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mzplCleanVec3(bMin),
		BoundsMax: mzplCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshZeppelinGLB generates a procedural zeppelin airship and writes it atomically to outPath.
func WriteMeshZeppelinGLB(outPath string, opts MeshZeppelinOptions) (MeshZeppelinReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshZeppelinReport{}, errors.New("gen mesh zeppelin: output path is required")
	}

	built, rep, err := BuildMeshZeppelin(opts)
	if err != nil {
		return MeshZeppelinReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshZeppelinReport{}, fmt.Errorf("gen mesh zeppelin: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshZeppelinReport{}, fmt.Errorf("gen mesh zeppelin: mkdir: %w", err)
	}
	if err := mzplWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshZeppelinReport{}, fmt.Errorf("gen mesh zeppelin: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mzplSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mzplSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mzplSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mzplNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mzplSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mzplSubmesh) AddFlatQuad(a, b, c, d mzplVec3, u0, v0, u1, v1 float64) {
	e1 := mzplSub(b, a)
	e2 := mzplSub(c, a)
	n := mzplUnit(mzplCross(e1, e2))
	va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

type mzplVec3 struct {
	x, y, z float64
}

func mzplAdd(a, b mzplVec3) mzplVec3 { return mzplVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mzplSub(a, b mzplVec3) mzplVec3 { return mzplVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mzplScale(a mzplVec3, s float64) mzplVec3 { return mzplVec3{a.x * s, a.y * s, a.z * s} }

func mzplCross(a, b mzplVec3) mzplVec3 {
	return mzplVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mzplUnit(a mzplVec3) mzplVec3 {
	nx, ny, nz := mzplNormalize3(a.x, a.y, a.z)
	return mzplVec3{nx, ny, nz}
}

func mzplOrthoBasis(axis mzplVec3) (mzplVec3, mzplVec3, mzplVec3) {
	w := mzplUnit(axis)
	ref := mzplVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mzplVec3{1, 0, 0}
	}
	u := mzplUnit(mzplCross(ref, w))
	v := mzplUnit(mzplCross(w, u))
	return u, v, w
}

// mzplAddBox adds an axis-aligned box with outward normals and clean [0,1] UVs per face.
func mzplAddBox(m *mzplSubmesh, center, half mzplVec3) {
	mzplAddOrientedBox(m, center, mzplVec3{1, 0, 0}, mzplVec3{0, 1, 0}, mzplVec3{0, 0, 1}, half.x, half.y, half.z)
}

// mzplAddOrientedBox adds a box oriented by orthonormal basis (xAxis, yAxis, zAxis).
func mzplAddOrientedBox(m *mzplSubmesh, center, xAxis, yAxis, zAxis mzplVec3, hx, hy, hz float64) {
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}
	dx := mzplScale(xAxis, hx)
	dy := mzplScale(yAxis, hy)
	dz := mzplScale(zAxis, hz)

	pt := func(sx, sy, sz float64) mzplVec3 {
		return mzplAdd(center, mzplAdd(mzplScale(dx, sx), mzplAdd(mzplScale(dy, sy), mzplScale(dz, sz))))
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
	m.AddFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	// -Z back
	m.AddFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	// +X right
	m.AddFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	// -X left
	m.AddFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	// +Y top
	m.AddFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	// -Y bottom
	m.AddFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

// mzplAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mzplAddCylinderOriented(m *mzplSubmesh, p0, p1 mzplVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mzplSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mzplOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mzplVec3, rad, angle float64) mzplVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mzplAdd(base, mzplAdd(mzplScale(uAxis, rad*c), mzplScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mzplVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mzplAdd(mzplScale(uAxis, c), mzplScale(vAxis, s))
		return mzplUnit(mzplAdd(mzplScale(radDir, nr), mzplScale(wAxis, nw)))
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
		nStart := mzplScale(wAxis, -1)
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

// mzplHullRadius returns the rigid dirigible envelope radius at normalized longitudinal coordinate t in [0, 1]
// (t=0 stern at -L/2, t=1 bow at +L/2). Peak radius occurs around t ≈ 0.60.
func mzplHullRadius(t, maxR float64) float64 {
	if t <= 0 || t >= 1 {
		return 0
	}
	u := math.Pow(t, 1.35)
	s := math.Sin(math.Pi * u)
	if s <= 0 {
		return 0
	}
	return maxR * math.Pow(s, 0.78)
}

type mzplHullStripeMode int

const (
	mzplStripeEquatorial mzplHullStripeMode = iota
	mzplStripeCamoBelly
	mzplStripeSteampunkBands
	mzplStripeArmoredBands
)

// mzplAddDirigibleHull constructs a rigid multi-ribbed dirigible envelope centered at (offsetX, offsetY) along Z in [-L/2, +L/2].
func mzplAddDirigibleHull(hull, stripe, metal *mzplSubmesh, offsetX, offsetY, length, maxR float64, segments, ribs int, flatGirderFacets bool, stripeMode mzplHullStripeMode, addRibRings bool) {
	halfL := length * 0.5
	// Ensure longitudinal resolution is smooth and aligns with rib stations.
	stations := ribs * 2
	if stations < 24 {
		stations = 24
	}
	if stations > 72 {
		stations = 72
	}

	ts := make([]float64, stations+1)
	for i := 0; i <= stations; i++ {
		// Cosine-clustered ends for crisp bow and stern curvature.
		u := float64(i) / float64(stations)
		ts[i] = 0.5 * (1.0 - math.Cos(math.Pi*u))
	}

	for i := 0; i < stations; i++ {
		t0, t1 := ts[i], ts[i+1]
		z0 := -halfL + t0*length
		z1 := -halfL + t1*length
		r0 := mzplHullRadius(t0, maxR)
		r1 := mzplHullRadius(t1, maxR)
		dz := z1 - z0
		dr := r1 - r0
		lenM := math.Hypot(dz, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dz / lenM
		nz := -dr / lenM
		tMid := 0.5 * (t0 + t1)

		for s := 0; s < segments; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(segments)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			aMid := 0.5 * (a0 + a1)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)

			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			target := hull
			switch stripeMode {
			case mzplStripeEquatorial:
				// Classic equatorial pinstripe + nose/tail accent bands.
				if (math.Abs(math.Sin(aMid)) < 0.14 && tMid > 0.12 && tMid < 0.88) ||
					(tMid > 0.78 && tMid < 0.83) || (tMid > 0.16 && tMid < 0.20) {
					target = stripe
				}
			case mzplStripeCamoBelly:
				// Dark night-camouflage underside covering the lower arc.
				if math.Sin(aMid) < -0.18 && tMid > 0.05 && tMid < 0.95 {
					target = stripe
				}
			case mzplStripeSteampunkBands:
				// Alternating canvas/copper longitudinal panels near equator & mid-hull.
				if (math.Abs(math.Sin(aMid)) < 0.22 && tMid > 0.10 && tMid < 0.90) ||
					(tMid > 0.45 && tMid < 0.53) {
					target = stripe
				}
			case mzplStripeArmoredBands:
				// Armored hull ribs & flank accent bands.
				if (tMid > 0.24 && tMid < 0.29) || (tMid > 0.68 && tMid < 0.73) ||
					(math.Abs(math.Sin(aMid)) < 0.16 && tMid > 0.15 && tMid < 0.85) {
					target = stripe
				}
			}

			var n0, n1 mzplVec3
			if flatGirderFacets {
				cm, sm := math.Cos(aMid), math.Sin(aMid)
				nm := mzplUnit(mzplVec3{nr * cm, nr * sm, nz})
				n0, n1 = nm, nm
			} else {
				n0 = mzplUnit(mzplVec3{nr * c0, nr * s0, nz})
				n1 = mzplUnit(mzplVec3{nr * c1, nr * s1, nz})
			}

			va := target.AddVertex(offsetX+r0*c0, offsetY+r0*s0, z0, n0.x, n0.y, n0.z, u0, t0)
			vb := target.AddVertex(offsetX+r0*c1, offsetY+r0*s1, z0, n1.x, n1.y, n1.z, u1, t0)
			vc := target.AddVertex(offsetX+r1*c1, offsetY+r1*s1, z1, n1.x, n1.y, n1.z, u1, t1)
			vd := target.AddVertex(offsetX+r1*c0, offsetY+r1*s0, z1, n0.x, n0.y, n0.z, u0, t1)

			if r0 > 1e-7 {
				target.AddTri(va, vb, vc)
			}
			if r1 > 1e-7 {
				target.AddTri(va, vc, vd)
			}
		}
	}

	// Add raised circumferential structural rib rings along the hull.
	if addRibRings && ribs >= 4 {
		ringTarget := metal
		ringW := length * 0.0065
		if ringW < maxR*0.015 {
			ringW = maxR * 0.015
		}
		for i := 1; i <= ribs; i++ {
			t := 0.08 + 0.84*float64(i-1)/float64(ribs-1)
			r := mzplHullRadius(t, maxR)
			if r < maxR*0.18 {
				continue
			}
			z := -halfL + t*length
			mzplAddCylinderOriented(ringTarget,
				mzplVec3{offsetX, offsetY, z - ringW*0.5},
				mzplVec3{offsetX, offsetY, z + ringW*0.5},
				r*1.016, r*1.016, segments, 0, flatGirderFacets, false, false)
		}
	}
}

// mzplAddMooringCone adds a bow mooring cone and docking probe at the +Z nose tip.
func mzplAddMooringCone(metal *mzplSubmesh, offsetX, offsetY, length, maxR float64, segments int, ornate bool) {
	halfL := length * 0.5
	zBase := halfL * 0.945
	rBase := mzplHullRadius(0.9725, maxR) * 1.03
	zTip := halfL * 1.012
	if ornate {
		// Brass armor nose cap + bowsprit spike.
		zBase = halfL * 0.895
		rBase = mzplHullRadius(0.9475, maxR) * 1.025
		mzplAddCylinderOriented(metal,
			mzplVec3{offsetX, offsetY, zBase},
			mzplVec3{offsetX, offsetY, halfL * 0.985},
			rBase, rBase*0.32, segments, 0, true, false, true)
		mzplAddCylinderOriented(metal,
			mzplVec3{offsetX, offsetY, halfL * 0.985},
			mzplVec3{offsetX, offsetY, halfL * 1.055},
			rBase*0.18, rBase*0.02, 8, 0, false, false, true)
		return
	}
	mzplAddCylinderOriented(metal,
		mzplVec3{offsetX, offsetY, zBase},
		mzplVec3{offsetX, offsetY, zTip},
		rBase, rBase*0.16, segments, 0, false, false, true)
	mzplAddCylinderOriented(metal,
		mzplVec3{offsetX, offsetY, zTip},
		mzplVec3{offsetX, offsetY, zTip + maxR*0.14},
		rBase*0.12, rBase*0.04, 8, 0, false, false, true)
}

// mzplAddStabilizerFin adds a tapered tail stabilizer fin radiating from (offsetX, offsetY) at dirAngle,
// with a contrasting trailing-edge rudder trim tab.
func mzplAddStabilizerFin(finSub, trimSub *mzplSubmesh, offsetX, offsetY, rootZ0, rootZ1, tipZ0, tipZ1, rootR, tipR, rootThick, tipThick, dirAngle float64) {
	ca, sa := math.Cos(dirAngle), math.Sin(dirAngle)
	// Radial outward direction and lateral thickness direction.
	rad := mzplVec3{ca, sa, 0}
	lat := mzplVec3{-sa, ca, 0}
	base := mzplVec3{offsetX, offsetY, 0}

	makePt := func(r, z, side float64) mzplVec3 {
		return mzplVec3{
			x: base.x + rad.x*r + lat.x*side,
			y: base.y + rad.y*r + lat.y*side,
			z: z,
		}
	}

	// Split fin into main stabilizer (front 74%) and rudder trim flap (aft 26%).
	splitRootZ := rootZ0 + (rootZ1-rootZ0)*0.26
	splitTipZ := tipZ0 + (tipZ1-tipZ0)*0.26

	addFinSection := func(m *mzplSubmesh, rz0, rz1, tz0, tz1, thR, thT float64) {
		p0L := makePt(rootR, rz0, -thR*0.5)
		p0R := makePt(rootR, rz0, thR*0.5)
		p1L := makePt(rootR, rz1, -thR*0.5)
		p1R := makePt(rootR, rz1, thR*0.5)
		q0L := makePt(tipR, tz0, -thT*0.5)
		q0R := makePt(tipR, tz0, thT*0.5)
		q1L := makePt(tipR, tz1, -thT*0.5)
		q1R := makePt(tipR, tz1, thT*0.5)

		// +lat side
		m.AddFlatQuad(p0R, p1R, q1R, q0R, 0, 0, 1, 1)
		// -lat side
		m.AddFlatQuad(p1L, p0L, q0L, q1L, 0, 0, 1, 1)
		// Leading edge (+Z)
		m.AddFlatQuad(p1R, p1L, q1L, q1R, 0, 0, 1, 1)
		// Trailing edge (-Z)
		m.AddFlatQuad(p0L, p0R, q0R, q0L, 0, 0, 1, 1)
		// Outer tip cap
		m.AddFlatQuad(q0R, q1R, q1L, q0L, 0, 0, 1, 1)
	}

	addFinSection(finSub, splitRootZ, rootZ1, splitTipZ, tipZ1, rootThick, tipThick)
	addFinSection(trimSub, rootZ0, splitRootZ, tipZ0, splitTipZ, rootThick*0.82, tipThick*0.78)
}

// mzplAddCruciformTail adds 4 stabilizer fins (dorsal, ventral, port, starboard) plus bracing struts.
func mzplAddCruciformTail(hull, stripe, metal *mzplSubmesh, offsetX, offsetY, length, maxR, finSpan float64, cantedX bool) {
	halfL := length * 0.5
	rootZ0 := -halfL * 0.90
	rootZ1 := -halfL * 0.56
	tipZ0 := -halfL * 0.91
	tipZ1 := -halfL * 0.70

	rootR := mzplHullRadius(0.18, maxR) * 0.78
	tipR := rootR + finSpan*0.82
	if tipR < maxR*1.05 {
		tipR = maxR * 1.05
	}
	rootThick := maxR * 0.085
	tipThick := maxR * 0.030

	angles := []float64{0, math.Pi * 0.5, math.Pi, math.Pi * 1.5}
	if cantedX {
		angles = []float64{math.Pi * 0.25, math.Pi * 0.75, math.Pi * 1.25, math.Pi * 1.75}
	}

	for _, ang := range angles {
		mzplAddStabilizerFin(hull, stripe, offsetX, offsetY, rootZ0, rootZ1, tipZ0, tipZ1, rootR, tipR, rootThick, tipThick, ang)
	}

	// Diagonal tail bracing wires/struts between adjacent fins.
	strutZ := -halfL * 0.79
	braceR := rootR + (tipR-rootR)*0.58
	strutRad := maxR * 0.012
	for i := 0; i < 4; i++ {
		a0 := angles[i]
		a1 := angles[(i+1)%4]
		p0 := mzplVec3{offsetX + braceR*math.Cos(a0), offsetY + braceR*math.Sin(a0), strutZ}
		p1 := mzplVec3{offsetX + braceR*math.Cos(a1), offsetY + braceR*math.Sin(a1), strutZ}
		mzplAddCylinderOriented(metal, p0, p1, strutRad, strutRad, 6, 0, false, true, true)
	}
}

// mzplAddPropeller adds a spinner hub and pitched blades rotating around axis (assumed unit length).
func mzplAddPropeller(metal *mzplSubmesh, hubCenter, axis mzplVec3, bladeR float64, bladeCount int, propRad float64) {
	uAxis, vAxis, wAxis := mzplOrthoBasis(axis)
	hubR := bladeR * 0.16
	hubLen := bladeR * 0.28
	mzplAddCylinderOriented(metal,
		mzplSub(hubCenter, mzplScale(wAxis, hubLen*0.35)),
		mzplAdd(hubCenter, mzplScale(wAxis, hubLen*0.65)),
		hubR, hubR*0.22, 10, 0, false, true, true)

	for i := 0; i < bladeCount; i++ {
		ang := propRad + 2.0*math.Pi*float64(i)/float64(bladeCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mzplAdd(mzplScale(uAxis, ca), mzplScale(vAxis, sa))
		tangDir := mzplAdd(mzplScale(uAxis, -sa), mzplScale(vAxis, ca))
		// Pitch blade slightly into airflow.
		pitch := 0.34
		chordDir := mzplUnit(mzplAdd(mzplScale(tangDir, math.Cos(pitch)), mzplScale(wAxis, math.Sin(pitch))))
		thickDir := mzplUnit(mzplCross(radDir, chordDir))

		bladeCenter := mzplAdd(hubCenter, mzplScale(radDir, bladeR*0.54))
		mzplAddOrientedBox(metal, bladeCenter, radDir, chordDir, thickDir, bladeR*0.44, bladeR*0.105, bladeR*0.024)
	}
}

// mzplAddEngineNacelle builds a streamlined outboard engine pod with mounting struts and propeller or thruster.
func mzplAddEngineNacelle(gondola, metal, light *mzplSubmesh, hullAnchor, podCenter mzplVec3, podLen, podR, propRad float64, isThruster bool) {
	halfP := podLen * 0.5
	// Streamlined teardrop engine pod along Z.
	pTail := mzplVec3{podCenter.x, podCenter.y, podCenter.z - halfP}
	pAft := mzplVec3{podCenter.x, podCenter.y, podCenter.z - halfP*0.55}
	pFwd := mzplVec3{podCenter.x, podCenter.y, podCenter.z + halfP*0.55}
	pNose := mzplVec3{podCenter.x, podCenter.y, podCenter.z + halfP}

	mzplAddCylinderOriented(metal, pTail, pAft, podR*0.45, podR*0.92, 12, 0, false, true, false)
	mzplAddCylinderOriented(gondola, pAft, pFwd, podR*0.92, podR, 12, 0, false, false, false)
	mzplAddCylinderOriented(metal, pFwd, pNose, podR, podR*0.48, 12, 0, false, false, true)

	// V-shaped mounting struts to the hull.
	strutR := podR * 0.14
	anchorFwd := mzplVec3{hullAnchor.x, hullAnchor.y, hullAnchor.z + podLen*0.30}
	anchorAft := mzplVec3{hullAnchor.x, hullAnchor.y, hullAnchor.z - podLen*0.30}
	podTopFwd := mzplVec3{podCenter.x, podCenter.y + podR*0.65, podCenter.z + podLen*0.22}
	podTopAft := mzplVec3{podCenter.x, podCenter.y + podR*0.65, podCenter.z - podLen*0.22}
	mzplAddCylinderOriented(metal, podTopFwd, anchorFwd, strutR, strutR, 6, 0, false, true, true)
	mzplAddCylinderOriented(metal, podTopAft, anchorAft, strutR, strutR, 6, 0, false, true, true)

	if isThruster {
		// Glowing thruster exhaust nozzle at aft end + intake ring at front.
		mzplAddCylinderOriented(light,
			mzplVec3{podCenter.x, podCenter.y, pTail.z - podR*0.35},
			mzplVec3{podCenter.x, podCenter.y, pTail.z + podR*0.10},
			podR*0.58, podR*0.44, 12, 0, false, true, true)
		mzplAddPropeller(metal, mzplVec3{podCenter.x, podCenter.y, pNose.z + podR*0.08}, mzplVec3{0, 0, 1}, podR*0.82, 6, propRad)
	} else {
		// Pusher propeller at aft end + exhaust stack on top.
		mzplAddPropeller(metal, mzplVec3{podCenter.x, podCenter.y, pTail.z - podR*0.18}, mzplVec3{0, 0, -1}, podR*1.65, 4, propRad)
		mzplAddCylinderOriented(metal,
			mzplVec3{podCenter.x, podCenter.y + podR*0.75, podCenter.z - podLen*0.05},
			mzplVec3{podCenter.x, podCenter.y + podR*1.45, podCenter.z - podLen*0.22},
			podR*0.15, podR*0.12, 8, 0, false, false, true)
	}
}

// mzplBuildTransatlantic constructs a 1930s Graf Zeppelin / Hindenburg rigid passenger airship.
func mzplBuildTransatlantic(cfg mzplNormalizedOpts, rng *mzplRNG, mb *mzplMaterialBuckets) {
	L := cfg.length
	R := cfg.radius * (1.0 + (rng.Float64()-0.5)*0.02)
	halfL := L * 0.5

	// Multi-ribbed silver-doped rigid hull with longitudinal girder facets & equatorial stripe.
	mzplAddDirigibleHull(mb.hull, mb.stripe, mb.metal, 0, 0, L, R, cfg.segments, cfg.ribs, true, mzplStripeEquatorial, true)
	mzplAddMooringCone(mb.metal, 0, 0, L, R, cfg.segments, false)
	mzplAddCruciformTail(mb.hull, mb.stripe, mb.metal, 0, 0, L, R, cfg.finSpan, false)

	// Underslung streamlined glazed control gondola forward-ventral.
	gondZ := halfL * 0.34
	gondLen := L * 0.21
	gondW := R * 0.34
	gondH := R * 0.28
	hullAtGond := mzplHullRadius(0.67, R)
	gondY := -hullAtGond - gondH*0.36

	// Gondola main body + tapered bow/stern fairings.
	mzplAddBox(mb.gondola, mzplVec3{0, gondY, gondZ}, mzplVec3{gondW * 0.5, gondH * 0.5, gondLen * 0.38})
	mzplAddCylinderOriented(mb.gondola,
		mzplVec3{0, gondY, gondZ + gondLen*0.36},
		mzplVec3{0, gondY + gondH*0.12, gondZ + gondLen*0.56},
		gondW*0.48, gondW*0.14, 8, math.Pi/8, true, false, true)
	mzplAddCylinderOriented(mb.gondola,
		mzplVec3{0, gondY, gondZ - gondLen*0.36},
		mzplVec3{0, gondY + gondH*0.16, gondZ - gondLen*0.56},
		gondW*0.48, gondW*0.10, 8, math.Pi/8, true, false, true)

	// Slanted glazed control bridge windows (front + sides).
	mzplAddBox(mb.light, mzplVec3{0, gondY + gondH*0.08, gondZ + gondLen*0.40}, mzplVec3{gondW * 0.36, gondH * 0.20, gondLen * 0.06})
	for _, side := range []float64{-1, 1} {
		mzplAddBox(mb.light, mzplVec3{side * (gondW*0.5 + 0.015*R), gondY + gondH*0.06, gondZ + gondLen*0.04}, mzplVec3{0.015 * R, gondH * 0.18, gondLen * 0.28})
	}
	// Landing bumper wheel pod under gondola.
	mzplAddCylinderOriented(mb.metal,
		mzplVec3{0, gondY - gondH*0.48, gondZ - gondLen*0.18},
		mzplVec3{0, gondY - gondH*0.66, gondZ - gondLen*0.18},
		gondW*0.14, gondW*0.10, 8, 0, false, true, true)

	// Passenger promenade window strips embedded in lower hull flanks.
	promZ0 := -halfL * 0.04
	promZ1 := halfL * 0.28
	promSlots := 6
	for _, side := range []float64{-1, 1} {
		for i := 0; i < promSlots; i++ {
			f := (float64(i) + 0.5) / float64(promSlots)
			wz := promZ0 + (promZ1-promZ0)*f
			t := (wz + halfL) / L
			rHull := mzplHullRadius(t, R)
			ang := -0.46
			wx := side * rHull * math.Cos(ang)
			wy := rHull * math.Sin(ang)
			// Metallic frame + warm glowing promenade glass.
			mzplAddBox(mb.metal, mzplVec3{wx, wy, wz}, mzplVec3{R * 0.032, R * 0.055, (promZ1 - promZ0) / float64(promSlots) * 0.42})
			mzplAddBox(mb.light, mzplVec3{wx + side*R*0.022, wy, wz}, mzplVec3{R * 0.018, R * 0.038, (promZ1 - promZ0) / float64(promSlots) * 0.34})
		}
	}

	// Outboard streamlined propeller engine nacelles along port and starboard flanks.
	mzplPlaceOutboardEngines(mb.gondola, mb.metal, mb.light, 0, 0, L, R, cfg.engines, cfg.propRad, false)
}

// mzplBuildMilitary constructs a matte-grey WWI armored military bombardment dirigible.
func mzplBuildMilitary(cfg mzplNormalizedOpts, rng *mzplRNG, mb *mzplMaterialBuckets) {
	L := cfg.length
	R := cfg.radius * 0.92 * (1.0 + (rng.Float64()-0.5)*0.02)
	halfL := L * 0.5

	// Matte-grey rigid hull with dark camouflage belly.
	mzplAddDirigibleHull(mb.hull, mb.stripe, mb.metal, 0, 0, L, R, cfg.segments, cfg.ribs, true, mzplStripeCamoBelly, true)
	mzplAddMooringCone(mb.metal, 0, 0, L, R, cfg.segments, false)
	mzplAddCruciformTail(mb.hull, mb.stripe, mb.metal, 0, 0, L, R, cfg.finSpan*0.95, false)

	// Dorsal machine-gun observation platform atop forward-mid spine.
	platZ := halfL * 0.22
	rTop := mzplHullRadius(0.61, R)
	platY := rTop + R*0.05
	platW := R * 0.34
	platL := L * 0.085
	mzplAddBox(mb.gondola, mzplVec3{0, platY, platZ}, mzplVec3{platW * 0.5, R * 0.06, platL * 0.5})
	// Platform parapet ring & twin swivel machine guns.
	mzplAddCylinderOriented(mb.metal,
		mzplVec3{0, platY + R*0.06, platZ},
		mzplVec3{0, platY + R*0.18, platZ},
		platW*0.36, platW*0.36, 10, 0, true, false, true)
	for _, side := range []float64{-1, 1} {
		gunBase := mzplVec3{side * platW * 0.16, platY + R*0.21, platZ}
		gunTip := mzplVec3{side * platW * 0.22, platY + R*0.29, platZ + platL*0.42}
		mzplAddCylinderOriented(mb.metal, gunBase, gunTip, R*0.022, R*0.015, 6, 0, false, true, true)
	}

	// Forward armored control gondola & aft bomb-bay car slung beneath keel.
	for idx, gz := range []float64{halfL * 0.36, -halfL * 0.18} {
		t := (gz + halfL) / L
		rBot := mzplHullRadius(t, R)
		cLen := L * 0.14
		cW := R * 0.26
		cH := R * 0.24
		if idx == 1 {
			cLen = L * 0.17
		}
		cy := -rBot - cH*0.72
		mzplAddBox(mb.gondola, mzplVec3{0, cy, gz}, mzplVec3{cW * 0.5, cH * 0.5, cLen * 0.42})
		mzplAddCylinderOriented(mb.gondola,
			mzplVec3{0, cy, gz + cLen*0.40},
			mzplVec3{0, cy + cH*0.1, gz + cLen*0.56},
			cW*0.44, cW*0.12, 6, 0, true, false, true)
		// Armored viewport slits.
		mzplAddBox(mb.light, mzplVec3{0, cy + cH*0.12, gz + cLen*0.44}, mzplVec3{cW * 0.32, cH * 0.12, cLen * 0.05})
		// Suspension struts up into hull keel.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-0.28, 0.28} {
				p0 := mzplVec3{sx * cW * 0.40, cy + cH*0.45, gz + sz*cLen}
				p1 := mzplVec3{sx * cW * 0.52, -rBot * 0.92, gz + sz*cLen}
				mzplAddCylinderOriented(mb.metal, p0, p1, R*0.018, R*0.018, 6, 0, false, true, true)
			}
		}
	}

	// Underslung / low-flank engine cars.
	mzplPlaceOutboardEngines(mb.gondola, mb.metal, mb.light, 0, 0, L, R, cfg.engines, cfg.propRad, false)
}

// mzplBuildSteampunk constructs a ribbed cream-and-copper canvas gasbag with brass armor nose cone
// and a suspended wooden sky-ship galleon gondola with broadside cannons and warm glowing portholes.
func mzplBuildSteampunk(cfg mzplNormalizedOpts, rng *mzplRNG, mb *mzplMaterialBuckets) {
	L := cfg.length
	R := cfg.radius * 1.06 * (1.0 + (rng.Float64()-0.5)*0.025)
	halfL := L * 0.5

	// Ribbed cream-and-copper canvas gasbag with brass structural rib bands and ornate brass nose cone.
	mzplAddDirigibleHull(mb.hull, mb.stripe, mb.metal, 0, 0, L, R, cfg.segments, cfg.ribs, false, mzplStripeSteampunkBands, true)
	mzplAddMooringCone(mb.metal, 0, 0, L, R, cfg.segments, true)
	mzplAddCruciformTail(mb.hull, mb.stripe, mb.metal, 0, 0, L, R, cfg.finSpan*1.05, false)

	// Suspended wooden sky-galleon hull below the gasbag.
	shipLen := L * 0.50
	shipW := R * 0.68
	shipH := R * 0.42
	shipZ := halfL * 0.04
	shipY := -R - shipH*0.95

	// Tapered wooden ship hull built from stepped keel/deck profiles.
	mzplAddBox(mb.gondola, mzplVec3{0, shipY, shipZ}, mzplVec3{shipW * 0.46, shipH * 0.45, shipLen * 0.34})
	// Tapered prow (+Z) and bowsprit.
	mzplAddCylinderOriented(mb.gondola,
		mzplVec3{0, shipY + shipH*0.04, shipZ + shipLen*0.33},
		mzplVec3{0, shipY + shipH*0.24, shipZ + shipLen*0.56},
		shipW*0.44, shipW*0.10, 6, math.Pi/6, true, false, true)
	mzplAddCylinderOriented(mb.metal,
		mzplVec3{0, shipY + shipH*0.24, shipZ + shipLen*0.52},
		mzplVec3{0, shipY + shipH*0.42, shipZ + shipLen*0.72},
		shipW*0.06, shipW*0.02, 6, 0, false, false, true)
	// Raised stern quarterdeck cabin (-Z).
	mzplAddBox(mb.gondola, mzplVec3{0, shipY + shipH*0.46, shipZ - shipLen*0.26}, mzplVec3{shipW * 0.42, shipH * 0.32, shipLen * 0.16})
	// Brass trim gunwale rails along deck.
	for _, side := range []float64{-1, 1} {
		mzplAddBox(mb.metal, mzplVec3{side * shipW * 0.47, shipY + shipH*0.48, shipZ + shipLen*0.02}, mzplVec3{shipW * 0.03, shipH * 0.08, shipLen * 0.35})
	}
	// Stern captain's glowing gallery windows.
	mzplAddBox(mb.light, mzplVec3{0, shipY + shipH*0.50, shipZ - shipLen*0.425}, mzplVec3{shipW * 0.30, shipH * 0.14, shipW * 0.03})

	// Broadside brass cannons and warm glowing cabin portholes along both flanks.
	cannonCount := 4
	for _, side := range []float64{-1, 1} {
		for i := 0; i < cannonCount; i++ {
			f := -0.24 + 0.48*float64(i)/float64(cannonCount-1)
			cz := shipZ + f*shipLen
			// Brass cannon barrel protruding outward.
			pIn := mzplVec3{side * shipW * 0.40, shipY + shipH*0.14, cz}
			pOut := mzplVec3{side * shipW * 0.72, shipY + shipH*0.16, cz}
			mzplAddCylinderOriented(mb.metal, pIn, pOut, shipH*0.09, shipH*0.065, 8, 0, false, false, true)

			// Glowing porthole below/between cannons.
			pz := cz + shipLen*0.06
			mzplAddCylinderOriented(mb.metal,
				mzplVec3{side * shipW * 0.45, shipY - shipH*0.10, pz},
				mzplVec3{side * shipW * 0.49, shipY - shipH*0.10, pz},
				shipH*0.11, shipH*0.11, 10, 0, false, false, true)
			mzplAddCylinderOriented(mb.light,
				mzplVec3{side * shipW * 0.48, shipY - shipH*0.10, pz},
				mzplVec3{side * shipW * 0.505, shipY - shipH*0.10, pz},
				shipH*0.082, shipH*0.082, 10, 0, false, false, true)
		}
	}

	// Suspension rigging cables connecting wooden hull to the gasbag.
	rigPairs := 5
	for _, side := range []float64{-1, 1} {
		for i := 0; i < rigPairs; i++ {
			f := -0.34 + 0.68*float64(i)/float64(rigPairs-1)
			rz := shipZ + f*shipLen
			t := (rz + halfL) / L
			rHull := mzplHullRadius(t, R)
			pLow := mzplVec3{side * shipW * 0.44, shipY + shipH*0.44, rz}
			pHigh := mzplVec3{side * rHull * 0.78, -rHull * 0.55, rz}
			mzplAddCylinderOriented(mb.metal, pLow, pHigh, R*0.015, R*0.015, 6, 0, false, true, true)
		}
	}

	// Brass propeller nacelles on outrigger booms.
	mzplPlaceOutboardEngines(mb.gondola, mb.metal, mb.light, 0, 0, L, R, cfg.engines, cfg.propRad, false)
}

// mzplBuildCyberpunk constructs a dark armored urban sky-blimp with giant glowing cyan/magenta
// holographic billboard panels along both flanks and underside searchlights.
func mzplBuildCyberpunk(cfg mzplNormalizedOpts, rng *mzplRNG, mb *mzplMaterialBuckets) {
	L := cfg.length
	R := cfg.radius * 1.02 * (1.0 + (rng.Float64()-0.5)*0.02)
	halfL := L * 0.5

	// Dark armored urban blimp envelope with heavy rib bands and X-canted tail fins.
	mzplAddDirigibleHull(mb.hull, mb.stripe, mb.metal, 0, 0, L, R, cfg.segments, cfg.ribs, true, mzplStripeArmoredBands, true)
	mzplAddMooringCone(mb.metal, 0, 0, L, R, cfg.segments, false)
	mzplAddCruciformTail(mb.hull, mb.stripe, mb.metal, 0, 0, L, R, cfg.finSpan*0.88, true)

	// Giant glowing cyan & magenta holographic billboard panels along both flanks.
	boardLen := L * 0.44
	boardH := R * 0.74
	boardZ := halfL * 0.04
	boardThick := R * 0.045
	for _, side := range []float64{-1, 1} {
		bx := side * (R * 1.18)
		// Structural metal billboard truss frame.
		mzplAddBox(mb.metal, mzplVec3{bx - side*boardThick*0.7, 0, boardZ}, mzplVec3{boardThick * 0.6, boardH * 0.54, boardLen * 0.52})
		// Primary glowing cyan holographic display panel.
		mzplAddBox(mb.light, mzplVec3{bx, 0, boardZ}, mzplVec3{boardThick * 0.4, boardH * 0.44, boardLen * 0.46})
		// Glowing magenta holographic header/footer accent strips.
		mzplAddBox(mb.accent, mzplVec3{bx + side*boardThick*0.18, boardH * 0.48, boardZ}, mzplVec3{boardThick * 0.35, boardH * 0.075, boardLen * 0.48})
		mzplAddBox(mb.accent, mzplVec3{bx + side*boardThick*0.18, -boardH * 0.48, boardZ}, mzplVec3{boardThick * 0.35, boardH * 0.075, boardLen * 0.48})
		// Support outrigger arms into hull.
		for _, sz := range []float64{-0.36, 0.0, 0.36} {
			az := boardZ + sz*boardLen
			t := (az + halfL) / L
			rHull := mzplHullRadius(t, R)
			mzplAddCylinderOriented(mb.metal,
				mzplVec3{side * rHull * 0.88, boardH * 0.28, az},
				mzplVec3{bx - side*boardThick, boardH * 0.28, az},
				R*0.025, R*0.025, 6, 0, false, true, true)
			mzplAddCylinderOriented(mb.metal,
				mzplVec3{side * rHull * 0.88, -boardH * 0.28, az},
				mzplVec3{bx - side*boardThick, -boardH * 0.28, az},
				R*0.025, R*0.025, 6, 0, false, true, true)
		}
	}

	// Underslung surveillance & broadcast gondola with downward-aimed underside searchlights.
	gondLen := L * 0.28
	gondW := R * 0.42
	gondH := R * 0.26
	gondZ := halfL * 0.18
	gondY := -mzplHullRadius(0.59, R) - gondH*0.42
	mzplAddBox(mb.gondola, mzplVec3{0, gondY, gondZ}, mzplVec3{gondW * 0.5, gondH * 0.5, gondLen * 0.46})
	mzplAddBox(mb.light, mzplVec3{0, gondY + gondH*0.05, gondZ + gondLen*0.47}, mzplVec3{gondW * 0.36, gondH * 0.18, gondLen * 0.03})

	// Three underside searchlight housings with glowing lenses.
	for _, slZ := range []float64{gondZ + gondLen*0.26, gondZ - gondLen*0.04, gondZ - gondLen*0.32} {
		lampTop := mzplVec3{0, gondY - gondH*0.46, slZ}
		lampBot := mzplVec3{0, gondY - gondH*0.78, slZ}
		mzplAddCylinderOriented(mb.metal, lampTop, lampBot, R*0.08, R*0.14, 10, 0, false, true, false)
		mzplAddCylinderOriented(mb.light, lampBot, mzplVec3{0, lampBot.y - R*0.04, slZ}, R*0.125, R*0.11, 10, 0, false, false, true)
	}

	// Vectored-thrust ducted fan pods.
	mzplPlaceOutboardEngines(mb.gondola, mb.metal, mb.light, 0, 0, L, R, cfg.engines, cfg.propRad, true)
}

// mzplBuildDreadnought constructs a massive twin-hull dieselpunk sky-carrier zeppelin
// with armored bridge deck, anti-air turret pods, and glowing exhaust thrusters.
func mzplBuildDreadnought(cfg mzplNormalizedOpts, rng *mzplRNG, mb *mzplMaterialBuckets) {
	L := cfg.length
	subR := cfg.radius * 0.68 * (1.0 + (rng.Float64()-0.5)*0.02)
	halfL := L * 0.5
	hullSep := subR * 1.48

	// Twin parallel armored rigid hulls.
	for _, side := range []float64{-1, 1} {
		ox := side * hullSep
		mzplAddDirigibleHull(mb.hull, mb.stripe, mb.metal, ox, 0, L, subR, cfg.segments, cfg.ribs, true, mzplStripeArmoredBands, true)
		mzplAddMooringCone(mb.metal, ox, 0, L, subR, cfg.segments, false)

		// Outer horizontal & dorsal/ventral stabilizer fins on each twin hull.
		rootZ0 := -halfL * 0.90
		rootZ1 := -halfL * 0.56
		tipZ0 := -halfL * 0.91
		tipZ1 := -halfL * 0.70
		rootR := mzplHullRadius(0.18, subR) * 0.78
		tipR := rootR + cfg.finSpan*0.65
		if tipR < subR*1.08 {
			tipR = subR * 1.08
		}
		outAngle := 0.0
		if side < 0 {
			outAngle = math.Pi
		}
		for _, ang := range []float64{outAngle, math.Pi * 0.5, math.Pi * 1.5} {
			mzplAddStabilizerFin(mb.hull, mb.stripe, ox, 0, rootZ0, rootZ1, tipZ0, tipZ1, rootR, tipR, subR*0.10, subR*0.035, ang)
		}
	}

	// Central armored carrier flight deck & cross-bracing structure spanning between the twin hulls.
	deckLen := L * 0.58
	deckW := hullSep * 1.85
	deckH := subR * 0.24
	deckY := -subR * 0.16
	deckZ := halfL * 0.02
	mzplAddBox(mb.gondola, mzplVec3{0, deckY, deckZ}, mzplVec3{deckW * 0.5, deckH * 0.5, deckLen * 0.5})
	// Carrier runway stripe down the center of the deck.
	mzplAddBox(mb.stripe, mzplVec3{0, deckY + deckH*0.51, deckZ}, mzplVec3{deckW * 0.10, deckH * 0.04, deckLen * 0.46})

	// Armored conning bridge superstructure rising above the central deck.
	bridgeW := hullSep * 0.62
	bridgeH := subR * 0.55
	bridgeLen := L * 0.14
	bridgeZ := halfL * 0.16
	bridgeY := deckY + deckH*0.5 + bridgeH*0.5
	mzplAddBox(mb.gondola, mzplVec3{0, bridgeY, bridgeZ}, mzplVec3{bridgeW * 0.5, bridgeH * 0.5, bridgeLen * 0.5})
	// Glowing armored command bridge visor slits.
	mzplAddBox(mb.light, mzplVec3{0, bridgeY + bridgeH*0.20, bridgeZ + bridgeLen*0.51}, mzplVec3{bridgeW * 0.42, bridgeH * 0.14, bridgeLen * 0.03})
	// Mast / radar spire atop conning bridge.
	mzplAddCylinderOriented(mb.metal,
		mzplVec3{0, bridgeY + bridgeH*0.5, bridgeZ - bridgeLen*0.12},
		mzplVec3{0, bridgeY + bridgeH*1.25, bridgeZ - bridgeLen*0.12},
		subR*0.06, subR*0.025, 6, 0, false, false, true)

	// Dorsal & ventral anti-air turret pods with twin elevated gun barrels.
	turretPositions := []struct {
		pos    mzplVec3
		upSign float64
	}{
		{mzplVec3{0, deckY + deckH*0.5, halfL * 0.34}, 1},
		{mzplVec3{0, deckY + deckH*0.5, -halfL * 0.26}, 1},
		{mzplVec3{0, deckY - deckH*0.5, halfL * 0.12}, -1},
		{mzplVec3{0, deckY - deckH*0.5, -halfL * 0.16}, -1},
	}
	for _, tp := range turretPositions {
		tR := subR * 0.22
		tH := subR * 0.18
		p0 := tp.pos
		p1 := mzplVec3{tp.pos.x, tp.pos.y + tp.upSign*tH, tp.pos.z}
		mzplAddCylinderOriented(mb.metal, p0, p1, tR, tR*0.75, 10, 0, true, true, true)
		for _, gx := range []float64{-1, 1} {
			bStart := mzplVec3{tp.pos.x + gx*tR*0.32, tp.pos.y + tp.upSign*tH*0.65, tp.pos.z}
			bEnd := mzplVec3{tp.pos.x + gx*tR*0.32, tp.pos.y + tp.upSign*(tH*0.95), tp.pos.z + tR*2.2}
			mzplAddCylinderOriented(mb.metal, bStart, bEnd, tR*0.11, tR*0.075, 6, 0, false, true, true)
		}
	}

	// Heavy dieselpunk thruster pods with glowing exhaust nozzles along outer hull flanks & aft deck.
	if cfg.engines > 0 {
		perSide := (cfg.engines + 1) / 2
		placed := 0
		for i := 0; i < perSide && placed < cfg.engines; i++ {
			f := 0.28 + 0.44*float64(i)/math.Max(1, float64(perSide-1))
			if perSide == 1 {
				f = 0.40
			}
			ez := -halfL + f*L
			rHull := mzplHullRadius(f, subR)
			podLen := L * 0.12
			podR := subR * 0.24
			for _, side := range []float64{-1, 1} {
				if placed >= cfg.engines {
					break
				}
				ox := side * hullSep
				anchor := mzplVec3{ox + side*rHull*0.85, -rHull * 0.35, ez}
				podPos := mzplVec3{ox + side*(rHull+podR*1.35), -rHull * 0.55, ez}
				mzplAddEngineNacelle(mb.gondola, mb.metal, mb.light, anchor, podPos, podLen, podR, cfg.propRad+float64(placed)*0.4, true)
				placed++
			}
		}
	}
}

// mzplPlaceOutboardEngines places up to `engines` symmetric outboard engine nacelles along port/starboard flanks.
func mzplPlaceOutboardEngines(gondola, metal, light *mzplSubmesh, offsetX, offsetY, length, maxR float64, engines int, propRad float64, isThruster bool) {
	if engines <= 0 {
		return
	}
	halfL := length * 0.5
	podLen := length * 0.105
	podR := maxR * 0.155
	perSide := (engines + 1) / 2
	placed := 0
	for i := 0; i < perSide && placed < engines; i++ {
		f := 0.32 + 0.34*float64(i)/math.Max(1, float64(perSide-1))
		if perSide == 1 {
			f = 0.46
		}
		ez := -halfL + f*length
		rHull := mzplHullRadius(f, maxR)
		for _, side := range []float64{-1, 1} {
			if placed >= engines {
				break
			}
			// If odd count and last engine, center it beneath the keel.
			if placed == engines-1 && engines%2 == 1 {
				anchor := mzplVec3{offsetX, offsetY - rHull*0.92, ez}
				podPos := mzplVec3{offsetX, offsetY - rHull - podR*1.55, ez}
				mzplAddEngineNacelle(gondola, metal, light, anchor, podPos, podLen, podR, propRad+float64(placed)*0.35, isThruster)
				placed++
				break
			}
			anchor := mzplVec3{offsetX + side*rHull*0.76, offsetY - rHull*0.58, ez}
			podPos := mzplVec3{offsetX + side*(rHull*0.92+podR*1.35), offsetY - rHull*0.86, ez}
			mzplAddEngineNacelle(gondola, metal, light, anchor, podPos, podLen, podR, propRad+float64(placed)*0.35, isThruster)
			placed++
		}
	}
}

func mzplNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mzplRNG struct {
	state uint64
}

func mzplNewRNG(seed int64) *mzplRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mzplRNG{state: s}
}

func (r *mzplRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mzplRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mzplCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mzplCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mzplCleanZero(v[0]), mzplCleanZero(v[1]), mzplCleanZero(v[2])}
}

func mzplIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mzplParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mzplSRGBToLinear(float64(r) / 255.0),
		mzplSRGBToLinear(float64(g) / 255.0),
		mzplSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mzplSRGBToLinear(c float64) float64 {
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

func mzplWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshzeppelin-*.tmp")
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
