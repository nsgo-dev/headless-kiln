package authorcrowd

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
	mblpDefaultPreset    = "stadium"
	mblpDefaultLength    = 24.0
	mblpDefaultRadius    = 4.2
	mblpDefaultFinSpan   = 4.6
	mblpDefaultPropAngle = 0.0
	mblpDefaultLEDSign   = true
	mblpDefaultSegments  = 24
	mblpDefaultSeed      = int64(1)

	mblpMinSegments = 8
	mblpMaxSegments = 64
)

// MeshBlimpOptions configures BuildMeshBlimp and WriteMeshBlimpGLB.
type MeshBlimpOptions struct {
	Preset       string
	Length       float64
	Radius       float64
	FinSpan      float64
	PropAngle    float64
	LEDSign      bool
	Segments     int
	Seed         int64
	HullColor    string
	StripeColor  string
	GondolaColor string
	MetalColor   string
	LightColor   string
}

// DefaultMeshBlimpOptions returns the default procedural blimp generator options.
func DefaultMeshBlimpOptions() MeshBlimpOptions {
	return MeshBlimpOptions{
		Preset:    mblpDefaultPreset,
		Length:    mblpDefaultLength,
		Radius:    mblpDefaultRadius,
		FinSpan:   mblpDefaultFinSpan,
		PropAngle: mblpDefaultPropAngle,
		LEDSign:   mblpDefaultLEDSign,
		Segments:  mblpDefaultSegments,
		Seed:      mblpDefaultSeed,
	}
}

// MeshBlimpReport summarizes a BuildMeshBlimp or WriteMeshBlimpGLB run.
type MeshBlimpReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Radius      float64    `json:"radius"`
	FinSpan     float64    `json:"finSpan"`
	PropAngle   float64    `json:"propAngle"`
	LEDSign     bool       `json:"ledSign"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mblpPresetPalette struct {
	hullHex    string
	stripeHex  string
	gondolaHex string
	metalHex   string
	lightHex   string
}

func mblpPaletteForPreset(preset string) mblpPresetPalette {
	switch preset {
	case "patrol":
		return mblpPresetPalette{
			hullHex:    "#b8bec4",
			stripeHex:  "#2b3a4a",
			gondolaHex: "#5f6870",
			metalHex:   "#8a929a",
			lightHex:   "#ffaa28",
		}
	case "barrage":
		return mblpPresetPalette{
			hullHex:    "#7b8072",
			stripeHex:  "#52574c",
			gondolaHex: "#444840",
			metalHex:   "#666a6e",
			lightHex:   "#ff3b28",
		}
	case "tour":
		return mblpPresetPalette{
			hullHex:    "#ebeef2",
			stripeHex:  "#1a659e",
			gondolaHex: "#20334a",
			metalHex:   "#b8c0c8",
			lightHex:   "#66d9ff",
		}
	case "survey":
		return mblpPresetPalette{
			hullHex:    "#d8dfe6",
			stripeHex:  "#2c3846",
			gondolaHex: "#1c2838",
			metalHex:   "#98a4b0",
			lightHex:   "#18e0ff",
		}
	default: // stadium
		return mblpPresetPalette{
			hullHex:    "#1f4e8c",
			stripeHex:  "#e8b923",
			gondolaHex: "#d6dce2",
			metalHex:   "#adb5bd",
			lightHex:   "#ffcf38",
		}
	}
}

type mblpNormalizedOpts struct {
	preset       string
	length       float64
	radius       float64
	finSpan      float64
	propAngle    float64
	ledSign      bool
	segments     int
	seed         int64
	hullColor    [3]float64
	stripeColor  [3]float64
	gondolaColor [3]float64
	metalColor   [3]float64
	lightColor   [3]float64
}

func mblpNormalizeOptions(opts MeshBlimpOptions) (mblpNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mblpDefaultPreset
	}
	switch preset {
	case "stadium", "patrol", "barrage", "tour", "survey":
	default:
		return mblpNormalizedOpts{}, fmt.Errorf("gen mesh blimp: unsupported preset %q (want stadium, patrol, barrage, tour, or survey)", opts.Preset)
	}

	if !mblpIsFinite(opts.Length) || opts.Length <= 0 {
		return mblpNormalizedOpts{}, fmt.Errorf("gen mesh blimp: length must be finite and > 0, got %v", opts.Length)
	}
	if !mblpIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mblpNormalizedOpts{}, fmt.Errorf("gen mesh blimp: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mblpIsFinite(opts.FinSpan) || opts.FinSpan <= 0 {
		return mblpNormalizedOpts{}, fmt.Errorf("gen mesh blimp: fin-span must be finite and > 0, got %v", opts.FinSpan)
	}
	if !mblpIsFinite(opts.PropAngle) {
		return mblpNormalizedOpts{}, fmt.Errorf("gen mesh blimp: prop-angle must be finite, got %v", opts.PropAngle)
	}
	if opts.Segments < mblpMinSegments || opts.Segments > mblpMaxSegments {
		return mblpNormalizedOpts{}, fmt.Errorf("gen mesh blimp: segments must be in [%d, %d], got %d", mblpMinSegments, mblpMaxSegments, opts.Segments)
	}

	pal := mblpPaletteForPreset(preset)

	parseColor := func(raw, fallback, name string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mblpParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	hullColor, err := parseColor(opts.HullColor, pal.hullHex, "hull-color")
	if err != nil {
		return mblpNormalizedOpts{}, err
	}
	stripeColor, err := parseColor(opts.StripeColor, pal.stripeHex, "stripe-color")
	if err != nil {
		return mblpNormalizedOpts{}, err
	}
	gondolaColor, err := parseColor(opts.GondolaColor, pal.gondolaHex, "gondola-color")
	if err != nil {
		return mblpNormalizedOpts{}, err
	}
	metalColor, err := parseColor(opts.MetalColor, pal.metalHex, "metal-color")
	if err != nil {
		return mblpNormalizedOpts{}, err
	}
	lightColor, err := parseColor(opts.LightColor, pal.lightHex, "light-color")
	if err != nil {
		return mblpNormalizedOpts{}, err
	}

	return mblpNormalizedOpts{
		preset:       preset,
		length:       opts.Length,
		radius:       opts.Radius,
		finSpan:      opts.FinSpan,
		propAngle:    opts.PropAngle,
		ledSign:      opts.LEDSign,
		segments:     opts.Segments,
		seed:         opts.Seed,
		hullColor:    hullColor,
		stripeColor:  stripeColor,
		gondolaColor: gondolaColor,
		metalColor:   metalColor,
		lightColor:   lightColor,
	}, nil
}

type mblpBuilders struct {
	hull    mblpSubmesh
	stripe  mblpSubmesh
	gondola mblpSubmesh
	glass   mblpSubmesh
	metal   mblpSubmesh
	light   mblpSubmesh
}

// BuildMeshBlimp constructs a deterministic procedural blimp aerial prop model.
func BuildMeshBlimp(opts MeshBlimpOptions) (*scenemodel.Built, MeshBlimpReport, error) {
	cfg, err := mblpNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBlimpReport{}, err
	}

	bs := &mblpBuilders{}
	rng := mblpNewRNG(cfg.seed)

	switch cfg.preset {
	case "stadium":
		mblpBuildStadium(cfg, rng, bs)
	case "patrol":
		mblpBuildPatrol(cfg, rng, bs)
	case "barrage":
		mblpBuildBarrage(cfg, rng, bs)
	case "tour":
		mblpBuildTour(cfg, rng, bs)
	case "survey":
		mblpBuildSurvey(cfg, rng, bs)
	}

	hullRough := float32(0.58)
	hullMetal := float32(0.08)
	stripeRough := float32(0.46)
	stripeMetal := float32(0.12)
	gondolaRough := float32(0.38)
	gondolaMetal := float32(0.24)
	metalRough := float32(0.30)
	metalMetal := float32(0.84)

	switch cfg.preset {
	case "patrol":
		hullRough = 0.46
		hullMetal = 0.45
		stripeRough = 0.56
		stripeMetal = 0.10
		gondolaRough = 0.48
		gondolaMetal = 0.42
	case "barrage":
		hullRough = 0.72
		hullMetal = 0.04
		stripeRough = 0.74
		stripeMetal = 0.04
		metalRough = 0.42
		metalMetal = 0.76
	case "tour":
		hullRough = 0.44
		hullMetal = 0.14
		stripeRough = 0.34
		stripeMetal = 0.22
		gondolaRough = 0.28
		gondolaMetal = 0.35
	case "survey":
		hullRough = 0.42
		hullMetal = 0.28
		stripeRough = 0.36
		stripeMetal = 0.45
		gondolaRough = 0.24
		gondolaMetal = 0.52
	}

	lightBase := math3d.Vec4{X: 0.07, Y: 0.08, Z: 0.10, W: 1.0}
	lightEmissive := math3d.Vec3{}
	lightRough := float32(0.28)
	hasEmissive := false
	if cfg.ledSign && len(bs.light.positions) > 0 {
		lightBase = math3d.Vec4{
			X: float32(cfg.lightColor[0]),
			Y: float32(cfg.lightColor[1]),
			Z: float32(cfg.lightColor[2]),
			W: 1.0,
		}
		emScale := float32(1.85)
		if cfg.preset == "survey" {
			emScale = 2.15
		}
		lightEmissive = math3d.Vec3{
			X: float32(cfg.lightColor[0]) * emScale,
			Y: float32(cfg.lightColor[1]) * emScale,
			Z: float32(cfg.lightColor[2]) * emScale,
		}
		lightRough = 0.16
		hasEmissive = true
	}

	type mblpSlot struct {
		name      string
		sub       *mblpSubmesh
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mblpSlot{
		{
			name: "blimp_hull",
			sub:  &bs.hull,
			color: math3d.Vec4{
				X: float32(cfg.hullColor[0]),
				Y: float32(cfg.hullColor[1]),
				Z: float32(cfg.hullColor[2]),
				W: 1.0,
			},
			roughness: hullRough,
			metallic:  hullMetal,
		},
		{
			name: "blimp_stripe",
			sub:  &bs.stripe,
			color: math3d.Vec4{
				X: float32(cfg.stripeColor[0]),
				Y: float32(cfg.stripeColor[1]),
				Z: float32(cfg.stripeColor[2]),
				W: 1.0,
			},
			roughness: stripeRough,
			metallic:  stripeMetal,
		},
		{
			name: "blimp_gondola",
			sub:  &bs.gondola,
			color: math3d.Vec4{
				X: float32(cfg.gondolaColor[0]),
				Y: float32(cfg.gondolaColor[1]),
				Z: float32(cfg.gondolaColor[2]),
				W: 1.0,
			},
			roughness: gondolaRough,
			metallic:  gondolaMetal,
		},
		{
			name:      "blimp_glass",
			sub:       &bs.glass,
			color:     math3d.Vec4{X: 0.04, Y: 0.09, Z: 0.14, W: 1.0},
			roughness: 0.10,
			metallic:  0.18,
		},
		{
			name: "blimp_metal",
			sub:  &bs.metal,
			color: math3d.Vec4{
				X: float32(cfg.metalColor[0]),
				Y: float32(cfg.metalColor[1]),
				Z: float32(cfg.metalColor[2]),
				W: 1.0,
			},
			roughness: metalRough,
			metallic:  metalMetal,
		},
		{
			name:      "blimp_light",
			sub:       &bs.light,
			color:     lightBase,
			roughness: lightRough,
			metallic:  0.06,
			emissive:  lightEmissive,
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
		matNames = append(matNames, sl.name)
	}

	nodeName := "blimp_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBlimpReport{}, fmt.Errorf("gen mesh blimp: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := MeshBlimpReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Radius:      cfg.radius,
		FinSpan:     cfg.finSpan,
		PropAngle:   cfg.propAngle,
		LEDSign:     cfg.ledSign,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		Materials:   matNames,
		BoundsMin:   mblpCleanVec3(bMin),
		BoundsMax:   mblpCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBlimpGLB generates a procedural blimp aerial prop and writes it atomically to outPath.
func WriteMeshBlimpGLB(outPath string, opts MeshBlimpOptions) (MeshBlimpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBlimpReport{}, errors.New("gen mesh blimp: output path is required")
	}

	built, rep, err := BuildMeshBlimp(opts)
	if err != nil {
		return MeshBlimpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBlimpReport{}, fmt.Errorf("gen mesh blimp: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBlimpReport{}, fmt.Errorf("gen mesh blimp: mkdir: %w", err)
	}
	if err := mblpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBlimpReport{}, fmt.Errorf("gen mesh blimp: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mblpSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mblpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mblpSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mblpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mblpSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mblpSubmesh) AddFlatQuad(a, b, c, d mblpVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mblpTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mblpVec3 struct {
	x, y, z float64
}

func mblpAdd(a, b mblpVec3) mblpVec3 { return mblpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mblpSub(a, b mblpVec3) mblpVec3 { return mblpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mblpScale(a mblpVec3, s float64) mblpVec3 { return mblpVec3{a.x * s, a.y * s, a.z * s} }

func mblpCross(a, b mblpVec3) mblpVec3 {
	return mblpVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mblpUnit(a mblpVec3) mblpVec3 {
	nx, ny, nz := mblpNormalize3(a.x, a.y, a.z)
	return mblpVec3{nx, ny, nz}
}

func mblpOrthoBasis(axis mblpVec3) (mblpVec3, mblpVec3, mblpVec3) {
	w := mblpUnit(axis)
	ref := mblpVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mblpVec3{1, 0, 0}
	}
	u := mblpUnit(mblpCross(ref, w))
	v := mblpUnit(mblpCross(w, u))
	return u, v, w
}

// mblpTeardropRadius evaluates a smooth aerodynamic teardrop envelope profile in [0, 1].
// u=0 is tail (-L/2), u=1 is nose (+L/2). Peak radius is normalized to 1.0.
func mblpTeardropRadius(u, noseExp, tailExp float64) float64 {
	if u <= 0 || u >= 1 {
		return 0
	}
	// Peak of u^tailExp * (1-u)^noseExp occurs at uPeak = tailExp / (tailExp + noseExp).
	uPeak := tailExp / (tailExp + noseExp)
	peakVal := math.Pow(uPeak, tailExp) * math.Pow(1.0-uPeak, noseExp)
	val := math.Pow(u, tailExp) * math.Pow(1.0-u, noseExp)
	if peakVal <= 1e-12 {
		return 0
	}
	return val / peakVal
}

// mblpAddEnvelopeZ builds a revolved blimp envelope along Z in [-L/2, +L/2] with smooth outward normals.
// assignFn selects which submesh owns each quad cell (uMid in [0,1], thetaMid in [0, 2*Pi)).
func mblpAddEnvelopeZ(
	L, R float64,
	uSteps, radSegs int,
	profileFn func(u float64) float64,
	assignFn func(uMid, thetaMid float64) *mblpSubmesh,
) {
	if uSteps < 4 || radSegs < 3 {
		return
	}

	// Cosine-clustered longitudinal samples give extra resolution at the rounded nose and tapered tail.
	us := make([]float64, uSteps+1)
	zs := make([]float64, uSteps+1)
	rs := make([]float64, uSteps+1)
	for i := 0; i <= uSteps; i++ {
		t := float64(i) / float64(uSteps)
		u := 0.5 * (1.0 - math.Cos(math.Pi*t))
		us[i] = u
		zs[i] = (u - 0.5) * L
		rs[i] = math.Max(0, R*profileFn(u))
	}
	rs[0] = 0
	rs[uSteps] = 0

	// Compute smooth meridian normals (nr, nz) at each longitudinal station.
	nrs := make([]float64, uSteps+1)
	nzs := make([]float64, uSteps+1)
	nrs[0], nzs[0] = 0, -1
	nrs[uSteps], nzs[uSteps] = 0, 1
	for i := 1; i < uSteps; i++ {
		dz := zs[i+1] - zs[i-1]
		dr := rs[i+1] - rs[i-1]
		lenM := math.Hypot(dz, dr)
		if lenM < 1e-12 {
			nrs[i], nzs[i] = 1, 0
		} else {
			nrs[i] = dz / lenM
			nzs[i] = -dr / lenM
		}
	}

	for i := 0; i < uSteps; i++ {
		uMid := 0.5 * (us[i] + us[i+1])
		z0, z1 := zs[i], zs[i+1]
		r0, r1 := rs[i], rs[i+1]
		nr0, nz0 := nrs[i], nzs[i]
		nr1, nz1 := nrs[i+1], nzs[i+1]

		for s := 0; s < radSegs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(radSegs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(radSegs)
			tMid := 0.5 * (t0 + t1)
			m := assignFn(uMid, tMid)

			u0 := float64(s) / float64(radSegs)
			u1 := float64(s+1) / float64(radSegs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			if i == 0 {
				// Tail pole fan: single triangle per radial segment.
				vp := m.AddVertex(0, 0, z0, 0, 0, -1, 0.5*(u0+u1), us[i])
				vc := m.AddVertex(r1*c1, r1*s1, z1, nr1*c1, nr1*s1, nz1, u1, us[i+1])
				vd := m.AddVertex(r1*c0, r1*s0, z1, nr1*c0, nr1*s0, nz1, u0, us[i+1])
				m.AddTri(vp, vc, vd)
				continue
			}
			if i == uSteps-1 {
				// Nose pole fan: single triangle per radial segment.
				va := m.AddVertex(r0*c0, r0*s0, z0, nr0*c0, nr0*s0, nz0, u0, us[i])
				vb := m.AddVertex(r0*c1, r0*s1, z0, nr0*c1, nr0*s1, nz0, u1, us[i])
				vp := m.AddVertex(0, 0, z1, 0, 0, 1, 0.5*(u0+u1), us[i+1])
				m.AddTri(va, vb, vp)
				continue
			}

			va := m.AddVertex(r0*c0, r0*s0, z0, nr0*c0, nr0*s0, nz0, u0, us[i])
			vb := m.AddVertex(r0*c1, r0*s1, z0, nr0*c1, nr0*s1, nz0, u1, us[i])
			vc := m.AddVertex(r1*c1, r1*s1, z1, nr1*c1, nr1*s1, nz1, u1, us[i+1])
			vd := m.AddVertex(r1*c0, r1*s0, z1, nr1*c0, nr1*s0, nz1, u0, us[i+1])
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// mblpAddCylinderOriented adds a frustum or prism along p0 -> p1 with outward normals and UVs.
func mblpAddCylinderOriented(m *mblpSubmesh, p0, p1 mblpVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mblpSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mblpOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mblpVec3, rad, angle float64) mblpVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mblpAdd(base, mblpAdd(mblpScale(uAxis, rad*c), mblpScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mblpVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mblpAdd(mblpScale(uAxis, c), mblpScale(vAxis, s))
		return mblpUnit(mblpAdd(mblpScale(radDir, nr), mblpScale(wAxis, nw)))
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
		nStart := mblpScale(wAxis, -1)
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

// mblpAddOrientedBox adds a closed oriented box with outward normals and UVs.
func mblpAddOrientedBox(m *mblpSubmesh, center, xAxis, yAxis, zAxis mblpVec3, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	ux := mblpUnit(xAxis)
	uy := mblpUnit(yAxis)
	uz := mblpUnit(zAxis)

	corner := func(sx, sy, sz float64) mblpVec3 {
		return mblpAdd(center, mblpAdd(mblpAdd(mblpScale(ux, sx*hx), mblpScale(uy, sy*hy)), mblpScale(uz, sz*hz)))
	}

	p000 := corner(-1, -1, -1)
	p100 := corner(1, -1, -1)
	p110 := corner(1, 1, -1)
	p010 := corner(-1, 1, -1)
	p001 := corner(-1, -1, 1)
	p101 := corner(1, -1, 1)
	p111 := corner(1, 1, 1)
	p011 := corner(-1, 1, 1)

	// +Z face
	m.AddFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	// -Z face
	m.AddFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	// +X face
	m.AddFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	// -X face
	m.AddFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	// +Y face
	m.AddFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	// -Y face
	m.AddFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

func mblpAddBox(m *mblpSubmesh, center mblpVec3, sx, sy, sz float64) {
	mblpAddOrientedBox(m, center, mblpVec3{1, 0, 0}, mblpVec3{0, 1, 0}, mblpVec3{0, 0, 1}, sx*0.5, sy*0.5, sz*0.5)
}

// mblpAddEllipsoid builds a smooth UV-mapped ellipsoid centered at center with semi-axes (rx, ry, rz).
func mblpAddEllipsoid(m *mblpSubmesh, center mblpVec3, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || latSegs < 4 || lonSegs < 6 {
		return
	}
	eval := func(phi, theta float64) (mblpVec3, mblpVec3) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		px := center.x + rx*sp*ct
		py := center.y + ry*cp
		pz := center.z + rz*sp*st
		nx, ny, nz := mblpNormalize3(sp*ct/rx, cp/ry, sp*st/rz)
		return mblpVec3{px, py, pz}, mblpVec3{nx, ny, nz}
	}

	for i := 0; i < latSegs; i++ {
		p0 := math.Pi * float64(i) / float64(latSegs)
		p1 := math.Pi * float64(i+1) / float64(latSegs)
		v0 := float64(i) / float64(latSegs)
		v1 := float64(i+1) / float64(latSegs)
		for j := 0; j < lonSegs; j++ {
			t0 := 2.0 * math.Pi * float64(j) / float64(lonSegs)
			t1 := 2.0 * math.Pi * float64(j+1) / float64(lonSegs)
			u0 := float64(j) / float64(lonSegs)
			u1 := float64(j+1) / float64(lonSegs)

			a, na := eval(p0, t0)
			b, nb := eval(p0, t1)
			c, nc := eval(p1, t1)
			d, nd := eval(p1, t0)

			if i == 0 {
				vp := m.AddVertex(center.x, center.y+ry, center.z, 0, 1, 0, 0.5*(u0+u1), 0)
				vc := m.AddVertex(c.x, c.y, c.z, nc.x, nc.y, nc.z, u1, v1)
				vd := m.AddVertex(d.x, d.y, d.z, nd.x, nd.y, nd.z, u0, v1)
				m.AddTri(vp, vc, vd)
				continue
			}
			if i == latSegs-1 {
				va := m.AddVertex(a.x, a.y, a.z, na.x, na.y, na.z, u0, v0)
				vb := m.AddVertex(b.x, b.y, b.z, nb.x, nb.y, nb.z, u1, v0)
				vp := m.AddVertex(center.x, center.y-ry, center.z, 0, -1, 0, 0.5*(u0+u1), 1)
				m.AddTri(va, vb, vp)
				continue
			}

			va := m.AddVertex(a.x, a.y, a.z, na.x, na.y, na.z, u0, v0)
			vb := m.AddVertex(b.x, b.y, b.z, nb.x, nb.y, nb.z, u1, v0)
			vc := m.AddVertex(c.x, c.y, c.z, nc.x, nc.y, nc.z, u1, v1)
			vd := m.AddVertex(d.x, d.y, d.z, nd.x, nd.y, nd.z, u0, v1)
			m.AddTri(va, vc, vd)
			m.AddTri(va, vb, vc)
		}
	}
}

// mblpAddAirfoilFin adds a tapered, swept stabilizer fin extending radially at angleRad around Z.
// rootZ0 < rootZ1 (tail to leading edge at hull root), tipZ0 < tipZ1 at outer fin tip.
func mblpAddAirfoilFin(m *mblpSubmesh, rootZ0, rootZ1, tipZ0, tipZ1, rootR, tipR, rootHalfThick, tipHalfThick, angleRad float64) {
	if tipR <= rootR+1e-6 || rootZ1 <= rootZ0 || tipZ1 <= tipZ0 {
		return
	}
	radDir := mblpVec3{math.Cos(angleRad), math.Sin(angleRad), 0}
	latDir := mblpVec3{-math.Sin(angleRad), math.Cos(angleRad), 0}

	// 4-point diamond airfoil cross-section: trailing edge, +lat mid, leading edge, -lat mid.
	makeRing := func(r, z0, z1, ht float64) [4]mblpVec3 {
		zMid := z0 + 0.62*(z1-z0)
		base := mblpScale(radDir, r)
		return [4]mblpVec3{
			mblpAdd(base, mblpVec3{0, 0, z0}),                                    // 0: trailing edge
			mblpAdd(mblpAdd(base, mblpScale(latDir, ht)), mblpVec3{0, 0, zMid}),  // 1: +lat max thickness
			mblpAdd(base, mblpVec3{0, 0, z1}),                                    // 2: leading edge
			mblpAdd(mblpAdd(base, mblpScale(latDir, -ht)), mblpVec3{0, 0, zMid}), // 3: -lat max thickness
		}
	}

	r0 := makeRing(rootR, rootZ0, rootZ1, rootHalfThick)
	r1 := makeRing(tipR, tipZ0, tipZ1, tipHalfThick)

	// Side faces around the airfoil perimeter (outward CCW).
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		u0 := float64(i) / 4.0
		u1 := float64(i+1) / 4.0
		m.AddFlatQuad(r0[i], r0[j], r1[j], r1[i], u0, 0, u1, 1)
	}
	// Tip cap (outward along +radDir).
	m.AddFlatQuad(r1[0], r1[1], r1[2], r1[3], 0, 0, 1, 1)
	// Root cap (outward along -radDir).
	m.AddFlatQuad(r0[3], r0[2], r0[1], r0[0], 0, 0, 1, 1)
}

// mblpAddDuctedPropeller builds a hollow annular duct shroud, central spinner hub,
// radial mounting struts, and pitched propeller blades rotated by propAngleRad.
func mblpAddDuctedPropeller(m *mblpSubmesh, center, axis mblpVec3, shroudR, shroudLen float64, bladeCount int, propAngleRad float64, segs int) {
	if shroudR <= 0 || shroudLen <= 0 {
		return
	}
	if segs < 10 {
		segs = 10
	}
	if segs > 24 {
		segs = 24
	}
	if bladeCount < 2 {
		bladeCount = 3
	}

	uAxis, vAxis, wAxis := mblpOrthoBasis(axis)
	outerR := shroudR
	innerR := shroudR * 0.84
	halfL := shroudLen * 0.5
	pBack := mblpAdd(center, mblpScale(wAxis, -halfL))
	pFront := mblpAdd(center, mblpScale(wAxis, halfL))

	ringPt := func(base mblpVec3, rad, a float64) mblpVec3 {
		c, s := math.Cos(a), math.Sin(a)
		return mblpAdd(base, mblpAdd(mblpScale(uAxis, rad*c), mblpScale(vAxis, rad*s)))
	}
	radDir := func(a float64) mblpVec3 {
		return mblpAdd(mblpScale(uAxis, math.Cos(a)), mblpScale(vAxis, math.Sin(a)))
	}

	// Hollow shroud: outer wall, inner wall, front lip, back lip.
	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		oB0, oB1 := ringPt(pBack, outerR, t0), ringPt(pBack, outerR, t1)
		oF0, oF1 := ringPt(pFront, outerR, t0), ringPt(pFront, outerR, t1)
		iB0, iB1 := ringPt(pBack, innerR, t0), ringPt(pBack, innerR, t1)
		iF0, iF1 := ringPt(pFront, innerR, t0), ringPt(pFront, innerR, t1)

		n0, n1 := radDir(t0), radDir(t1)
		// Outer wall (outward normal).
		va := m.AddVertex(oB0.x, oB0.y, oB0.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(oB1.x, oB1.y, oB1.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(oF1.x, oF1.y, oF1.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(oF0.x, oF0.y, oF0.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)

		// Inner wall (inward normal).
		ia := m.AddVertex(iB0.x, iB0.y, iB0.z, -n0.x, -n0.y, -n0.z, u0, 0)
		ib := m.AddVertex(iB1.x, iB1.y, iB1.z, -n1.x, -n1.y, -n1.z, u1, 0)
		ic := m.AddVertex(iF1.x, iF1.y, iF1.z, -n1.x, -n1.y, -n1.z, u1, 1)
		id := m.AddVertex(iF0.x, iF0.y, iF0.z, -n0.x, -n0.y, -n0.z, u0, 1)
		m.AddTri(ia, ic, ib)
		m.AddTri(ia, id, ic)

		// Front lip (+wAxis normal).
		m.AddFlatQuad(iF0, oF0, oF1, iF1, u0, 0, u1, 1)
		// Back lip (-wAxis normal).
		m.AddFlatQuad(oB0, iB0, iB1, oB1, u0, 0, u1, 1)
	}

	// Central hub & nose spinner.
	hubR := shroudR * 0.22
	mblpAddCylinderOriented(m,
		mblpAdd(center, mblpScale(wAxis, -halfL*0.85)),
		mblpAdd(center, mblpScale(wAxis, halfL*0.65)),
		hubR*0.85, hubR, 10, 0, false, true, false)
	mblpAddCylinderOriented(m,
		mblpAdd(center, mblpScale(wAxis, halfL*0.65)),
		mblpAdd(center, mblpScale(wAxis, halfL*1.25)),
		hubR, hubR*0.18, 10, 0, false, false, true)

	// 3 stator struts anchoring hub to duct wall.
	for i := 0; i < 3; i++ {
		sa := 2.0 * math.Pi * float64(i) / 3.0
		d := radDir(sa)
		s0 := mblpAdd(center, mblpAdd(mblpScale(wAxis, -halfL*0.35), mblpScale(d, hubR*0.7)))
		s1 := mblpAdd(center, mblpAdd(mblpScale(wAxis, -halfL*0.35), mblpScale(d, innerR*1.02)))
		mblpAddCylinderOriented(m, s0, s1, shroudR*0.045, shroudR*0.045, 6, 0, false, false, false)
	}

	// Pitched propeller blades rotated by propAngleRad.
	bladeSpan := innerR * 0.92
	bladeChord := shroudR * 0.20
	bladeThick := shroudR * 0.035
	pitchCos, pitchSin := math.Cos(0.42), math.Sin(0.42)
	for i := 0; i < bladeCount; i++ {
		ba := propAngleRad + 2.0*math.Pi*float64(i)/float64(bladeCount)
		bRad := radDir(ba)
		bTan := mblpUnit(mblpCross(wAxis, bRad))
		bChordAxis := mblpUnit(mblpAdd(mblpScale(bTan, pitchCos), mblpScale(wAxis, pitchSin)))
		bThickAxis := mblpUnit(mblpCross(bRad, bChordAxis))
		bCenter := mblpAdd(center, mblpScale(bRad, hubR*0.6+bladeSpan*0.48))
		mblpAddOrientedBox(m, bCenter, bRad, bChordAxis, bThickAxis, bladeSpan*0.48, bladeChord*0.5, bladeThick*0.5)
	}
}

// mblpAddOpenPropeller builds an unshrouded pusher/tractor propeller hub + blades rotated by propAngleRad.
func mblpAddOpenPropeller(m *mblpSubmesh, center, axis mblpVec3, propR float64, bladeCount int, propAngleRad float64) {
	if propR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mblpOrthoBasis(axis)
	hubR := propR * 0.16
	mblpAddCylinderOriented(m,
		mblpAdd(center, mblpScale(wAxis, -hubR*1.4)),
		mblpAdd(center, mblpScale(wAxis, hubR*1.2)),
		hubR, hubR*0.25, 10, 0, false, true, true)

	pitchCos, pitchSin := math.Cos(0.38), math.Sin(0.38)
	for i := 0; i < bladeCount; i++ {
		ba := propAngleRad + 2.0*math.Pi*float64(i)/float64(bladeCount)
		bRad := mblpAdd(mblpScale(uAxis, math.Cos(ba)), mblpScale(vAxis, math.Sin(ba)))
		bTan := mblpUnit(mblpCross(wAxis, bRad))
		bChord := mblpUnit(mblpAdd(mblpScale(bTan, pitchCos), mblpScale(wAxis, pitchSin)))
		bThick := mblpUnit(mblpCross(bRad, bChord))
		bCenter := mblpAdd(center, mblpScale(bRad, propR*0.52))
		mblpAddOrientedBox(m, bCenter, bRad, bChord, bThick, propR*0.46, propR*0.095, propR*0.022)
	}
}

// mblpAddCurvedSidePanel conforms a curved bezel + glowing LED sign panel onto one flank of the envelope.
// sideSign is +1 for starboard (+X, theta=0) or -1 for port (-X, theta=Pi).
func mblpAddCurvedSidePanel(
	frame, light *mblpSubmesh,
	L, R float64,
	profileFn func(u float64) float64,
	uStart, uEnd, arcHalfRad, sideSign float64,
	zSteps, aSteps int,
) {
	if zSteps < 2 || aSteps < 2 {
		return
	}
	centerTheta := 0.0
	if sideSign < 0 {
		centerTheta = math.Pi
	}

	rLift := R * 0.022
	thick := R * 0.028

	evalPt := func(u, th, rDelta float64) (mblpVec3, mblpVec3) {
		z := (u - 0.5) * L
		rad := R*profileFn(u) + rDelta
		c, s := math.Cos(th), math.Sin(th)
		// Approximate outward normal via finite difference along u.
		du := 0.005
		rPrev := R * profileFn(math.Max(0.01, u-du))
		rNext := R * profileFn(math.Min(0.99, u+du))
		dz := (math.Min(0.99, u+du) - math.Max(0.01, u-du)) * L
		dr := rNext - rPrev
		lenM := math.Hypot(dz, dr)
		nr, nz := dz/lenM, -dr/lenM
		return mblpVec3{rad * c, rad * s, z}, mblpUnit(mblpVec3{nr * c, nr * s, nz})
	}

	// Build outer curved glowing LED display surface + dark bezel rim around perimeter.
	for i := 0; i < zSteps; i++ {
		u0 := uStart + (uEnd-uStart)*float64(i)/float64(zSteps)
		u1 := uStart + (uEnd-uStart)*float64(i+1)/float64(zSteps)
		v0 := float64(i) / float64(zSteps)
		v1 := float64(i+1) / float64(zSteps)

		for j := 0; j < aSteps; j++ {
			a0 := centerTheta - arcHalfRad + 2.0*arcHalfRad*float64(j)/float64(aSteps)
			a1 := centerTheta - arcHalfRad + 2.0*arcHalfRad*float64(j+1)/float64(aSteps)
			tu0 := float64(j) / float64(aSteps)
			tu1 := float64(j+1) / float64(aSteps)

			isBezel := i == 0 || i == zSteps-1 || j == 0 || j == aSteps-1
			target := light
			rOff := rLift + thick
			if isBezel {
				target = frame
				rOff = rLift + thick*1.08
			}

			p00, n00 := evalPt(u0, a0, rOff)
			p10, n10 := evalPt(u0, a1, rOff)
			p11, n11 := evalPt(u1, a1, rOff)
			p01, n01 := evalPt(u1, a0, rOff)

			va := target.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, tu0, v0)
			vb := target.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, tu1, v0)
			vc := target.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, tu1, v1)
			vd := target.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, tu0, v1)
			target.AddTri(va, vb, vc)
			target.AddTri(va, vc, vd)

			// Close perimeter skirt edges back into the hull.
			if i == 0 {
				b00, _ := evalPt(u0, a0, 0)
				b10, _ := evalPt(u0, a1, 0)
				frame.AddFlatQuad(b00, b10, p10, p00, tu0, 0, tu1, 1)
			}
			if i == zSteps-1 {
				b01, _ := evalPt(u1, a0, 0)
				b11, _ := evalPt(u1, a1, 0)
				frame.AddFlatQuad(p01, p11, b11, b01, tu0, 0, tu1, 1)
			}
			if j == 0 {
				b00, _ := evalPt(u0, a0, 0)
				b01, _ := evalPt(u1, a0, 0)
				frame.AddFlatQuad(p00, p01, b01, b00, v0, 0, v1, 1)
			}
			if j == aSteps-1 {
				b10, _ := evalPt(u0, a1, 0)
				b11, _ := evalPt(u1, a1, 0)
				frame.AddFlatQuad(b10, b11, p11, p10, v0, 0, v1, 1)
			}
		}
	}
}

// mblpBuildStadium constructs a Goodyear-style stadium advertising blimp with bold livery stripes,
// cruciform tail fins, compact glazed cabin gondola with twin side ducted propellers, landing wheel,
// and glowing side LED video banner signs.
func mblpBuildStadium(cfg mblpNormalizedOpts, rng *mblpRNG, bs *mblpBuilders) {
	L := cfg.length
	R := cfg.radius
	segs := cfg.segments
	propRad := cfg.propAngle * math.Pi / 180.0
	profile := func(u float64) float64 {
		return mblpTeardropRadius(u, 0.52, 0.78)
	}

	// Smooth teardrop envelope with bold nose cap, longitudinal side cheatline, and stern ring.
	uSteps := segs + 8
	mblpAddEnvelopeZ(L, R, uSteps, segs, profile, func(uMid, thetaMid float64) *mblpSubmesh {
		if uMid > 0.90 || (uMid > 0.14 && uMid < 0.20) {
			return &bs.stripe
		}
		// Longitudinal cheatline along both flanks (near theta=0 and theta=Pi).
		sinAbs := math.Abs(math.Sin(thetaMid))
		if uMid >= 0.20 && uMid <= 0.86 && sinAbs < 0.16 {
			return &bs.stripe
		}
		return &bs.hull
	})

	// Nose mooring cone + hardware cap.
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{0, 0, 0.495 * L},
		mblpVec3{0, 0, 0.522 * L},
		R*0.09, R*0.025, 10, 0, false, true, true)

	// 4 cruciform tail stabilizer fins (top, bottom, port, starboard).
	finAngles := []float64{0, math.Pi * 0.5, math.Pi, math.Pi * 1.5}
	for _, ang := range finAngles {
		rootZ0 := -0.455 * L
		rootZ1 := -0.235 * L
		tipZ0 := -0.445 * L
		tipZ1 := -0.320 * L
		rootR := R * profile(0.16) * 0.78
		tipR := rootR + cfg.finSpan
		mblpAddAirfoilFin(&bs.stripe, rootZ0, rootZ1, tipZ0, tipZ1, rootR, tipR, R*0.055, R*0.020, ang)
		// Fin bracing cable/strut to hull.
		anchor := mblpVec3{math.Cos(ang) * (rootR + cfg.finSpan*0.62), math.Sin(ang) * (rootR + cfg.finSpan*0.62), -0.38 * L}
		hullPt := mblpVec3{math.Cos(ang+0.35) * R * profile(0.24), math.Sin(ang+0.35) * R * profile(0.24), -0.26 * L}
		mblpAddCylinderOriented(&bs.metal, anchor, hullPt, R*0.012, R*0.012, 6, 0, false, false, false)
	}

	// Compact underslung glazed cabin gondola.
	gondolaZ := 0.05 * L
	gondolaLen := 0.24 * L
	gondolaW := R * 0.42
	gondolaH := R * 0.46
	hullBottomY := -R * profile(0.55)
	gondolaCenterY := hullBottomY - gondolaH*0.52

	// Suspension fairing collar between hull and cabin roof.
	mblpAddBox(&bs.gondola, mblpVec3{0, hullBottomY - gondolaH*0.05, gondolaZ}, gondolaW*0.72, gondolaH*0.32, gondolaLen*0.76)
	// Lower cabin body.
	mblpAddBox(&bs.gondola, mblpVec3{0, gondolaCenterY - gondolaH*0.24, gondolaZ}, gondolaW, gondolaH*0.48, gondolaLen)
	// Cabin roof cap.
	mblpAddBox(&bs.gondola, mblpVec3{0, gondolaCenterY + gondolaH*0.36, gondolaZ}, gondolaW*0.92, gondolaH*0.18, gondolaLen*0.92)
	// Wraparound tinted glass cabin band.
	mblpAddBox(&bs.glass, mblpVec3{0, gondolaCenterY + gondolaH*0.09, gondolaZ + gondolaLen*0.03}, gondolaW*0.96, gondolaH*0.38, gondolaLen*0.94)
	// Rounded cockpit nose & tapered tail cone.
	mblpAddEllipsoid(&bs.gondola, mblpVec3{0, gondolaCenterY - gondolaH*0.08, gondolaZ + gondolaLen*0.48}, gondolaW*0.46, gondolaH*0.38, gondolaLen*0.18, 8, 12)
	mblpAddEllipsoid(&bs.gondola, mblpVec3{0, gondolaCenterY - gondolaH*0.08, gondolaZ - gondolaLen*0.48}, gondolaW*0.42, gondolaH*0.34, gondolaLen*0.20, 8, 12)

	// Landing wheel strut + rubberized wheel under gondola.
	wheelStrutTop := mblpVec3{0, gondolaCenterY - gondolaH*0.44, gondolaZ - gondolaLen*0.05}
	wheelAxle := mblpVec3{0, gondolaCenterY - gondolaH*0.92, gondolaZ - gondolaLen*0.05}
	mblpAddCylinderOriented(&bs.metal, wheelStrutTop, wheelAxle, R*0.032, R*0.026, 8, 0, false, true, true)
	wheelR := R * 0.13
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{-R * 0.055, wheelAxle.y, wheelAxle.z},
		mblpVec3{R * 0.055, wheelAxle.y, wheelAxle.z},
		wheelR, wheelR, 14, 0, false, true, true)

	// Twin side-mounted ducted propellers on outrigger pylons.
	pylonY := gondolaCenterY - gondolaH*0.04
	pylonZ := gondolaZ - gondolaLen*0.14
	ductR := R * 0.24
	ductLen := R * 0.22
	propOffsetX := gondolaW*0.5 + ductR*1.45
	for _, sign := range []float64{-1, 1} {
		p0 := mblpVec3{sign * gondolaW * 0.45, pylonY, pylonZ}
		p1 := mblpVec3{sign * (propOffsetX - ductR*0.85), pylonY, pylonZ}
		mblpAddCylinderOriented(&bs.metal, p0, p1, R*0.045, R*0.038, 8, 0, false, false, false)
		propCenter := mblpVec3{sign * propOffsetX, pylonY, pylonZ}
		mblpAddDuctedPropeller(&bs.metal, propCenter, mblpVec3{0, 0, 1}, ductR, ductLen, 4, propRad*sign, 16)
	}

	// Glowing curved side LED video banner signs (when ledSign is enabled).
	if cfg.ledSign {
		for _, sign := range []float64{-1, 1} {
			mblpAddCurvedSidePanel(&bs.metal, &bs.light, L, R, profile, 0.34, 0.74, 0.32, sign, 8, 6)
		}
	}

	// Navigation beacons (dorsal fin tip, port/starboard fin tips, nose light).
	beaconR := R * 0.048 * (1.0 + (rng.Float64()-0.5)*0.08)
	mblpAddEllipsoid(&bs.light, mblpVec3{0, R*profile(0.16)*0.78 + cfg.finSpan + beaconR*0.4, -0.38 * L}, beaconR, beaconR, beaconR*1.2, 6, 8)
	for _, sign := range []float64{-1, 1} {
		mblpAddEllipsoid(&bs.light, mblpVec3{sign * (R*profile(0.16)*0.78 + cfg.finSpan + beaconR*0.4), 0, -0.38 * L}, beaconR, beaconR, beaconR*1.2, 6, 8)
	}
	mblpAddEllipsoid(&bs.light, mblpVec3{0, gondolaCenterY - gondolaH*0.20, gondolaZ + gondolaLen*0.64}, beaconR*0.9, beaconR*0.9, beaconR*0.7, 6, 8)
}

// mblpBuildPatrol constructs a WWII matte-silver naval anti-submarine K-class patrol blimp
// with elongated underslung control car, dorsal radar dome, and outboard pusher engines.
func mblpBuildPatrol(cfg mblpNormalizedOpts, rng *mblpRNG, bs *mblpBuilders) {
	L := cfg.length
	R := cfg.radius
	segs := cfg.segments
	propRad := cfg.propAngle * math.Pi / 180.0
	profile := func(u float64) float64 {
		// Slightly fuller cylindrical mid-body typical of WWII K-class patrol airships.
		base := mblpTeardropRadius(u, 0.44, 0.66)
		return math.Pow(base, 0.86)
	}

	uSteps := segs + 8
	mblpAddEnvelopeZ(L, R, uSteps, segs, profile, func(uMid, thetaMid float64) *mblpSubmesh {
		// Naval identification band near aft hull and nose reinforcement patch.
		if uMid > 0.93 || (uMid > 0.24 && uMid < 0.29) {
			return &bs.stripe
		}
		return &bs.hull
	})

	// Nose mooring mast attachment ring + battens.
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{0, 0, 0.492 * L},
		mblpVec3{0, 0, 0.525 * L},
		R*0.12, R*0.03, 12, 0, false, true, true)

	// Dorsal radar dome mounted atop the upper spine + radio mast.
	radomeZ := 0.14 * L
	radomeY := R * profile(0.64)
	mblpAddCylinderOriented(&bs.gondola,
		mblpVec3{0, radomeY - R*0.06, radomeZ},
		mblpVec3{0, radomeY + R*0.12, radomeZ},
		R*0.26, R*0.24, 14, 0, false, true, true)
	mblpAddEllipsoid(&bs.glass, mblpVec3{0, radomeY + R*0.14, radomeZ}, R*0.23, R*0.17, R*0.28, 8, 14)
	// Aft dorsal radio mast.
	mastZ := -0.06 * L
	mastY := R * profile(0.44)
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{0, mastY - R*0.04, mastZ},
		mblpVec3{0, mastY + R*0.36, mastZ},
		R*0.022, R*0.010, 6, 0, false, false, true)

	// 4 large cruciform naval tail fins with structural bracing struts.
	for _, ang := range []float64{0, math.Pi * 0.5, math.Pi, math.Pi * 1.5} {
		rootR := R * profile(0.15) * 0.76
		tipR := rootR + cfg.finSpan
		mblpAddAirfoilFin(&bs.stripe, -0.470*L, -0.215*L, -0.455*L, -0.290*L, rootR, tipR, R*0.060, R*0.024, ang)
		// Twin diagonal brace wires per fin.
		for _, off := range []float64{-0.42, 0.42} {
			pFin := mblpVec3{math.Cos(ang) * (rootR + cfg.finSpan*0.68), math.Sin(ang) * (rootR + cfg.finSpan*0.68), -0.36 * L}
			pHull := mblpVec3{math.Cos(ang+off) * R * profile(0.24), math.Sin(ang+off) * R * profile(0.24), -0.26 * L}
			mblpAddCylinderOriented(&bs.metal, pFin, pHull, R*0.011, R*0.011, 6, 0, false, false, false)
		}
	}

	// Elongated underslung naval control car.
	carZ := 0.08 * L
	carLen := 0.35 * L
	carW := R * 0.44
	carH := R * 0.50
	hullBotY := -R * profile(0.58)
	carCenterY := hullBotY - carH*0.50

	// Upper attachment fairing + main control car fuselage.
	mblpAddBox(&bs.gondola, mblpVec3{0, hullBotY - carH*0.06, carZ}, carW*0.74, carH*0.26, carLen*0.86)
	mblpAddBox(&bs.gondola, mblpVec3{0, carCenterY - carH*0.18, carZ}, carW, carH*0.54, carLen)
	mblpAddBox(&bs.gondola, mblpVec3{0, carCenterY + carH*0.36, carZ}, carW*0.92, carH*0.16, carLen*0.92)
	// Multi-pane side & bow observation windows.
	mblpAddBox(&bs.glass, mblpVec3{0, carCenterY + carH*0.12, carZ + carLen*0.10}, carW*0.97, carH*0.32, carLen*0.76)
	// Sloped armored observation nose and tapered stern.
	mblpAddEllipsoid(&bs.gondola, mblpVec3{0, carCenterY - carH*0.04, carZ + carLen*0.50}, carW*0.47, carH*0.40, carLen*0.14, 8, 12)
	mblpAddEllipsoid(&bs.gondola, mblpVec3{0, carCenterY - carH*0.04, carZ - carLen*0.50}, carW*0.42, carH*0.36, carLen*0.18, 8, 12)

	// Twin landing gear wheels beneath control car.
	for _, sign := range []float64{-1, 1} {
		wx := sign * carW * 0.38
		wz := carZ - carLen*0.08
		top := mblpVec3{wx, carCenterY - carH*0.42, wz}
		bot := mblpVec3{wx, carCenterY - carH*0.88, wz}
		mblpAddCylinderOriented(&bs.metal, top, bot, R*0.028, R*0.022, 8, 0, false, true, true)
		mblpAddCylinderOriented(&bs.metal,
			mblpVec3{wx - R*0.045, bot.y, wz},
			mblpVec3{wx + R*0.045, bot.y, wz},
			R*0.11, R*0.11, 12, 0, false, true, true)
	}

	// Twin outboard pusher engine nacelles on triangulated outrigger struts.
	engY := carCenterY - carH*0.06
	engZ := carZ - carLen*0.12
	engX := carW*0.5 + R*0.46
	nacR := R * 0.14
	nacLen := R * 0.52
	for _, sign := range []float64{-1, 1} {
		// Upper and lower outrigger struts.
		mblpAddCylinderOriented(&bs.metal,
			mblpVec3{sign * carW * 0.45, carCenterY + carH*0.15, engZ + nacLen*0.15},
			mblpVec3{sign * engX, engY, engZ},
			R*0.028, R*0.024, 6, 0, false, false, false)
		mblpAddCylinderOriented(&bs.metal,
			mblpVec3{sign * carW * 0.45, carCenterY - carH*0.28, engZ - nacLen*0.15},
			mblpVec3{sign * engX, engY, engZ},
			R*0.028, R*0.024, 6, 0, false, false, false)
		// Streamlined engine nacelle.
		mblpAddCylinderOriented(&bs.metal,
			mblpVec3{sign * engX, engY, engZ - nacLen*0.5},
			mblpVec3{sign * engX, engY, engZ + nacLen*0.5},
			nacR*0.85, nacR, 12, 0, false, true, true)
		mblpAddEllipsoid(&bs.metal, mblpVec3{sign * engX, engY, engZ + nacLen*0.5}, nacR, nacR, nacR*1.1, 6, 10)
		// Aft pusher 3-blade propeller.
		mblpAddOpenPropeller(&bs.metal, mblpVec3{sign * engX, engY, engZ - nacLen*0.58}, mblpVec3{0, 0, -1}, R*0.38, 3, propRad*sign)
	}

	// Searchlight / signal beacons.
	bR := R * 0.052 * (1.0 + (rng.Float64()-0.5)*0.08)
	mblpAddEllipsoid(&bs.light, mblpVec3{0, carCenterY - carH*0.22, carZ + carLen*0.62}, bR*1.4, bR*1.4, bR*0.9, 6, 10)
	mblpAddEllipsoid(&bs.light, mblpVec3{0, R*profile(0.15)*0.76 + cfg.finSpan + bR*0.4, -0.37 * L}, bR, bR, bR, 6, 8)
	if cfg.ledSign {
		// Illuminated naval formation lights along flanks.
		for _, sign := range []float64{-1, 1} {
			mblpAddEllipsoid(&bs.light, mblpVec3{sign * R * profile(0.55) * 1.01, 0, 0.05 * L}, bR*0.8, bR*0.8, bR*1.8, 6, 8)
		}
	}
}

// mblpBuildBarrage constructs a compact fat tethered wartime defense barrage balloon
// with 3 inflated rear stabilizer lobes and a dangling steel mooring cable.
func mblpBuildBarrage(cfg mblpNormalizedOpts, rng *mblpRNG, bs *mblpBuilders) {
	L := cfg.length
	R := cfg.radius
	segs := cfg.segments
	profile := func(u float64) float64 {
		// Plump, high-volume barrage balloon envelope.
		base := mblpTeardropRadius(u, 0.42, 0.62)
		return math.Pow(base, 0.82)
	}

	uSteps := segs + 8
	mblpAddEnvelopeZ(L, R, uSteps, segs, profile, func(uMid, thetaMid float64) *mblpSubmesh {
		// Circumferential rigging seam bands.
		if (uMid > 0.28 && uMid < 0.32) || (uMid > 0.72 && uMid < 0.76) || uMid > 0.93 {
			return &bs.stripe
		}
		return &bs.hull
	})

	// Nose inflation valve plate.
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{0, 0, 0.494 * L},
		mblpVec3{0, 0, 0.515 * L},
		R*0.14, R*0.09, 10, 0, false, true, true)

	// 3 inflated rear stabilizer lobes at 90 deg (dorsal), 210 deg (lower-left), 330 deg (lower-right).
	lobeAngles := []float64{math.Pi * 0.5, math.Pi * 7.0 / 6.0, math.Pi * 11.0 / 6.0}
	lobeZ := -0.32 * L
	lobeLen := 0.29 * L
	lobeThick := R * 0.30
	lobeRadial := cfg.finSpan * 0.58
	rootBaseR := R * profile(0.20) * 0.62
	for _, ang := range lobeAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		centerR := rootBaseR + lobeRadial*0.68
		// Build each inflated lobe as an oriented elongated ellipsoid merged into the aft hull.
		lobeCenter := mblpVec3{ca * centerR, sa * centerR, lobeZ}
		mblpAddOrientedEllipsoid(&bs.stripe,
			lobeCenter,
			mblpVec3{ca, sa, 0},
			mblpVec3{-sa, ca, 0},
			mblpVec3{0, 0, 1},
			lobeRadial*0.72, lobeThick, lobeLen*0.5, 10, 14)
	}

	// Ventral harness patch + steel shackle ring.
	harnessZ := 0.10 * L
	harnessY := -R * profile(0.60)
	mblpAddBox(&bs.gondola, mblpVec3{0, harnessY + R*0.02, harnessZ}, R*0.42, R*0.12, L*0.16)
	shackleY := harnessY - R*0.18
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{0, harnessY, harnessZ},
		mblpVec3{0, shackleY, harnessZ},
		R*0.06, R*0.04, 8, 0, false, true, true)

	// Diagonal bridle lines from envelope flank patches to shackle.
	for _, sign := range []float64{-1, 1} {
		for _, dz := range []float64{-0.16 * L, 0.16 * L} {
			uAttach := 0.60 + dz/L
			rAttach := R * profile(uAttach)
			attachPt := mblpVec3{sign * rAttach * 0.68, -rAttach * 0.72, harnessZ + dz}
			mblpAddCylinderOriented(&bs.metal, attachPt, mblpVec3{0, shackleY, harnessZ}, R*0.014, R*0.014, 6, 0, false, false, false)
		}
	}

	// Dangling steel mooring cable with gentle deterministic wind curve from seed.
	cableLen := math.Max(R*2.4, L*0.45)
	cableSegs := 10
	windX := (rng.Float64() - 0.5) * R * 0.45
	windZ := -R * (0.30 + rng.Float64()*0.25)
	prev := mblpVec3{0, shackleY, harnessZ}
	for i := 1; i <= cableSegs; i++ {
		t := float64(i) / float64(cableSegs)
		cur := mblpVec3{
			x: windX * t * t,
			y: shackleY - cableLen*t,
			z: harnessZ + windZ*t*t,
		}
		mblpAddCylinderOriented(&bs.metal, prev, cur, R*0.022, R*0.020, 6, 0, false, i == 1, i == cableSegs)
		prev = cur
	}
	// Weighted mooring anchor thimble at cable end.
	mblpAddEllipsoid(&bs.metal, prev, R*0.07, R*0.10, R*0.07, 6, 8)

	// Aviation obstruction warning beacon on dorsal lobe and nose.
	bR := R * 0.055
	mblpAddEllipsoid(&bs.light, mblpVec3{0, rootBaseR + lobeRadial*1.36, lobeZ}, bR, bR, bR, 6, 8)
	mblpAddEllipsoid(&bs.light, mblpVec3{0, 0, 0.518 * L}, bR*0.85, bR*0.85, bR*0.85, 6, 8)
}

// mblpBuildTour constructs a sleek modern panoramic glass-walled passenger sightseeing blimp
// with twin vectoring ducted fans.
func mblpBuildTour(cfg mblpNormalizedOpts, rng *mblpRNG, bs *mblpBuilders) {
	L := cfg.length
	R := cfg.radius
	segs := cfg.segments
	propRad := cfg.propAngle * math.Pi / 180.0
	profile := func(u float64) float64 {
		// Sleek modern semi-rigid sightseeing envelope.
		return mblpTeardropRadius(u, 0.58, 0.85)
	}

	uSteps := segs + 8
	mblpAddEnvelopeZ(L, R, uSteps, segs, profile, func(uMid, thetaMid float64) *mblpSubmesh {
		// Sweeping modern diagonal-feel livery swoosh + tail accent.
		if uMid > 0.92 {
			return &bs.stripe
		}
		// Lower belly accent stripe along flanks.
		s := math.Sin(thetaMid)
		if uMid > 0.16 && uMid < 0.88 && s > -0.35 && s < -0.10 {
			return &bs.stripe
		}
		return &bs.hull
	})

	// Sleek metallic nose cap.
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{0, 0, 0.495 * L},
		mblpVec3{0, 0, 0.518 * L},
		R*0.08, R*0.02, 12, 0, false, true, true)

	// X-tail 4 swept modern stabilizer fins (45, 135, 225, 315 deg).
	for _, ang := range []float64{math.Pi * 0.25, math.Pi * 0.75, math.Pi * 1.25, math.Pi * 1.75} {
		rootR := R * profile(0.16) * 0.78
		tipR := rootR + cfg.finSpan
		mblpAddAirfoilFin(&bs.stripe, -0.450*L, -0.220*L, -0.475*L, -0.335*L, rootR, tipR, R*0.050, R*0.018, ang)
	}

	// Wide modern panoramic glass-walled passenger sightseeing gondola.
	gZ := 0.06 * L
	gLen := 0.30 * L
	gW := R * 0.56
	gH := R * 0.48
	hullBotY := -R * profile(0.56)
	gCenterY := hullBotY - gH*0.50

	// Sleek ceiling collar & floor deck.
	mblpAddBox(&bs.gondola, mblpVec3{0, hullBotY - gH*0.04, gZ}, gW*0.84, gH*0.20, gLen*0.90)
	mblpAddBox(&bs.gondola, mblpVec3{0, gCenterY - gH*0.36, gZ}, gW*0.96, gH*0.24, gLen*0.98)
	// Floor-to-ceiling panoramic glass enclosure.
	mblpAddBox(&bs.glass, mblpVec3{0, gCenterY + gH*0.04, gZ}, gW, gH*0.56, gLen*0.96)
	// Structural metallic window mullions along both sides.
	for i := -2; i <= 2; i++ {
		mz := gZ + float64(i)*gLen*0.18
		for _, sign := range []float64{-1, 1} {
			mblpAddCylinderOriented(&bs.metal,
				mblpVec3{sign * gW * 0.505, gCenterY - gH*0.24, mz},
				mblpVec3{sign * gW * 0.505, gCenterY + gH*0.32, mz},
				R*0.016, R*0.016, 6, 0, false, false, false)
		}
	}
	// Streamlined glass/composite bow and stern cones.
	mblpAddEllipsoid(&bs.glass, mblpVec3{0, gCenterY + gH*0.02, gZ + gLen*0.48}, gW*0.48, gH*0.36, gLen*0.16, 8, 12)
	mblpAddEllipsoid(&bs.gondola, mblpVec3{0, gCenterY - gH*0.04, gZ - gLen*0.48}, gW*0.46, gH*0.36, gLen*0.18, 8, 12)

	// Dual sleek landing skids beneath passenger cabin.
	for _, sign := range []float64{-1, 1} {
		sx := sign * gW * 0.34
		skidY := gCenterY - gH*0.72
		mblpAddCylinderOriented(&bs.metal,
			mblpVec3{sx, skidY, gZ - gLen*0.32},
			mblpVec3{sx, skidY, gZ + gLen*0.32},
			R*0.026, R*0.026, 8, 0, false, true, true)
		for _, dz := range []float64{-gLen * 0.22, gLen * 0.22} {
			mblpAddCylinderOriented(&bs.metal,
				mblpVec3{sx * 0.85, gCenterY - gH*0.44, gZ + dz},
				mblpVec3{sx, skidY, gZ + dz},
				R*0.020, R*0.020, 6, 0, false, false, false)
		}
	}

	// Twin vectoring ducted fans on lateral stub wings; propAngle pitches the thrust vector and spins rotors.
	fanY := gCenterY + gH*0.04
	fanZ := gZ - gLen*0.05
	fanR := R * 0.26
	fanLen := R * 0.24
	fanX := gW*0.5 + fanR*1.55
	vecTilt := math.Sin(propRad) * 0.55 // up to ~31 deg vectoring tilt
	fanAxis := mblpUnit(mblpVec3{0, math.Sin(vecTilt), math.Cos(vecTilt)})
	for _, sign := range []float64{-1, 1} {
		mblpAddBox(&bs.gondola, mblpVec3{sign * (gW*0.5 + fanR*0.38), fanY, fanZ}, fanR*0.85, R*0.09, R*0.26)
		mblpAddDuctedPropeller(&bs.metal, mblpVec3{sign * fanX, fanY, fanZ}, fanAxis, fanR, fanLen, 5, propRad*sign, 16)
	}

	// Sleek illuminated side branding light-bar and cabin accent beacons.
	if cfg.ledSign {
		for _, sign := range []float64{-1, 1} {
			mblpAddCurvedSidePanel(&bs.metal, &bs.light, L, R, profile, 0.36, 0.72, 0.16, sign, 6, 4)
		}
	}
	bR := R * 0.044 * (1.0 + (rng.Float64()-0.5)*0.06)
	mblpAddEllipsoid(&bs.light, mblpVec3{0, gCenterY - gH*0.26, gZ + gLen*0.60}, bR*1.2, bR*0.8, bR*0.8, 6, 8)
	mblpAddEllipsoid(&bs.light, mblpVec3{0, 0, -0.502 * L}, bR, bR, bR, 6, 8)
}

// mblpBuildSurvey constructs an unmanned scientific/sci-fi planetary atmospheric research blimp
// with solar dorsal skin strip, sensor pod turret, and glowing cyan telemetry beacons.
func mblpBuildSurvey(cfg mblpNormalizedOpts, rng *mblpRNG, bs *mblpBuilders) {
	L := cfg.length
	R := cfg.radius
	segs := cfg.segments
	propRad := cfg.propAngle * math.Pi / 180.0
	profile := func(u float64) float64 {
		// High-altitude aerodynamic research profile.
		return mblpTeardropRadius(u, 0.55, 0.72)
	}

	// Envelope with dorsal photovoltaic solar skin strip along the top spine (theta around Pi/2).
	uSteps := segs + 10
	mblpAddEnvelopeZ(L, R, uSteps, segs, profile, func(uMid, thetaMid float64) *mblpSubmesh {
		// Dorsal solar array strip: top arc (sin(theta) > 0.76) from u=0.22..0.82.
		if uMid >= 0.22 && uMid <= 0.82 && math.Sin(thetaMid) > 0.76 {
			return &bs.gondola
		}
		// Structural aero rib rings and nose sensor fairing.
		if uMid > 0.90 || (uMid > 0.47 && uMid < 0.51) || (uMid > 0.18 && uMid < 0.22) {
			return &bs.stripe
		}
		return &bs.hull
	})

	// Forward atmospheric pitot / nose telemetry probe boom.
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{0, 0, 0.490 * L},
		mblpVec3{0, 0, 0.575 * L},
		R*0.055, R*0.012, 8, 0, false, true, true)
	mblpAddEllipsoid(&bs.light, mblpVec3{0, 0, 0.580 * L}, R*0.036, R*0.036, R*0.036, 6, 8)

	// 3-fin inverted-Y tail stabilizers (dorsal + 2 lower-angled) with wingtip telemetry pods.
	for _, ang := range []float64{math.Pi * 0.5, math.Pi * 7.0 / 6.0, math.Pi * 11.0 / 6.0} {
		rootR := R * profile(0.16) * 0.76
		tipR := rootR + cfg.finSpan
		mblpAddAirfoilFin(&bs.stripe, -0.460*L, -0.225*L, -0.485*L, -0.340*L, rootR, tipR, R*0.052, R*0.018, ang)
		// Tip pod + cyan telemetry beacon.
		tipPos := mblpVec3{math.Cos(ang) * tipR, math.Sin(ang) * tipR, -0.41 * L}
		mblpAddCylinderOriented(&bs.metal,
			mblpAdd(tipPos, mblpVec3{0, 0, -R * 0.16}),
			mblpAdd(tipPos, mblpVec3{0, 0, R * 0.16}),
			R*0.045, R*0.045, 8, 0, false, true, true)
		mblpAddEllipsoid(&bs.light, mblpAdd(tipPos, mblpVec3{0, 0, R * 0.18}), R*0.048, R*0.048, R*0.048, 6, 8)
	}

	// Unmanned underslung avionics keel + spherical multi-spectral sensor pod turret.
	keelZ := 0.08 * L
	keelLen := 0.28 * L
	keelW := R * 0.34
	keelH := R * 0.28
	hullBotY := -R * profile(0.58)
	keelY := hullBotY - keelH*0.42
	mblpAddBox(&bs.gondola, mblpVec3{0, keelY, keelZ}, keelW, keelH, keelLen)

	// Sensor pod gimbal turret below forward keel.
	turretZ := keelZ + keelLen*0.24
	turretY := keelY - keelH*0.50 - R*0.20
	turretR := R * 0.24
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{0, keelY - keelH*0.45, turretZ},
		mblpVec3{0, turretY + turretR*0.75, turretZ},
		R*0.12, R*0.10, 10, 0, false, true, true)
	mblpAddEllipsoid(&bs.metal, mblpVec3{0, turretY, turretZ}, turretR, turretR, turretR, 10, 14)
	// Forward optical sensor aperture glass lens.
	mblpAddEllipsoid(&bs.glass, mblpVec3{0, turretY - turretR*0.12, turretZ + turretR*0.76}, turretR*0.54, turretR*0.54, turretR*0.36, 8, 12)
	// Glowing scanner ring around sensor turret.
	mblpAddCylinderOriented(&bs.light,
		mblpVec3{0, turretY - turretR*0.12, turretZ + turretR*0.70},
		mblpVec3{0, turretY - turretR*0.12, turretZ + turretR*0.86},
		turretR*0.64, turretR*0.60, 12, 0, false, false, false)

	// Ventral parabolic telemetry dish aft of sensor turret.
	dishZ := keelZ - keelLen*0.26
	dishY := keelY - keelH*0.62
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{0, keelY - keelH*0.42, dishZ},
		mblpVec3{0, dishY, dishZ},
		R*0.03, R*0.03, 6, 0, false, false, false)
	mblpAddCylinderOriented(&bs.metal,
		mblpVec3{0, dishY, dishZ},
		mblpVec3{0, dishY - R*0.08, dishZ},
		R*0.06, R*0.22, 12, 0, false, true, true)

	// Twin side electric ducted thruster pods on aero arms.
	podZ := keelZ - keelLen*0.18
	podY := keelY + keelH*0.05
	podR := R * 0.22
	podX := keelW*0.5 + podR*1.65
	for _, sign := range []float64{-1, 1} {
		mblpAddCylinderOriented(&bs.metal,
			mblpVec3{sign * keelW * 0.48, podY, podZ},
			mblpVec3{sign * (podX - podR*0.85), podY, podZ},
			R*0.038, R*0.032, 8, 0, false, false, false)
		mblpAddDuctedPropeller(&bs.metal, mblpVec3{sign * podX, podY, podZ}, mblpVec3{0, 0, 1}, podR, R*0.24, 4, propRad*sign, 14)
	}

	// Glowing cyan side telemetry strips & dorsal status beacons.
	if cfg.ledSign {
		for _, sign := range []float64{-1, 1} {
			mblpAddCurvedSidePanel(&bs.metal, &bs.light, L, R, profile, 0.36, 0.68, 0.10, sign, 6, 4)
		}
	}
	bR := R * 0.052 * (1.0 + (rng.Float64()-0.5)*0.08)
	mblpAddEllipsoid(&bs.light, mblpVec3{0, R*profile(0.55) + bR*0.5, 0.05 * L}, bR, bR*0.7, bR*1.6, 6, 8)
}

// mblpAddOrientedEllipsoid builds a smooth ellipsoid aligned to orthonormal axes (ux, uy, uz).
func mblpAddOrientedEllipsoid(m *mblpSubmesh, center, xAxis, yAxis, zAxis mblpVec3, rx, ry, rz float64, latSegs, lonSegs int) {
	if rx <= 0 || ry <= 0 || rz <= 0 || latSegs < 4 || lonSegs < 6 {
		return
	}
	ux := mblpUnit(xAxis)
	uy := mblpUnit(yAxis)
	uz := mblpUnit(zAxis)

	eval := func(phi, theta float64) (mblpVec3, mblpVec3) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		lx, ly, lz := rx*sp*ct, ry*cp, rz*sp*st
		p := mblpAdd(center, mblpAdd(mblpAdd(mblpScale(ux, lx), mblpScale(uy, ly)), mblpScale(uz, lz)))
		nlx, nly, nlz := sp*ct/rx, cp/ry, sp*st/rz
		n := mblpUnit(mblpAdd(mblpAdd(mblpScale(ux, nlx), mblpScale(uy, nly)), mblpScale(uz, nlz)))
		return p, n
	}

	for i := 0; i < latSegs; i++ {
		p0 := math.Pi * float64(i) / float64(latSegs)
		p1 := math.Pi * float64(i+1) / float64(latSegs)
		v0 := float64(i) / float64(latSegs)
		v1 := float64(i+1) / float64(latSegs)
		for j := 0; j < lonSegs; j++ {
			t0 := 2.0 * math.Pi * float64(j) / float64(lonSegs)
			t1 := 2.0 * math.Pi * float64(j+1) / float64(lonSegs)
			u0 := float64(j) / float64(lonSegs)
			u1 := float64(j+1) / float64(lonSegs)

			a, na := eval(p0, t0)
			b, nb := eval(p0, t1)
			c, nc := eval(p1, t1)
			d, nd := eval(p1, t0)

			if i == 0 {
				topP := mblpAdd(center, mblpScale(uy, ry))
				vp := m.AddVertex(topP.x, topP.y, topP.z, uy.x, uy.y, uy.z, 0.5*(u0+u1), 0)
				vc := m.AddVertex(c.x, c.y, c.z, nc.x, nc.y, nc.z, u1, v1)
				vd := m.AddVertex(d.x, d.y, d.z, nd.x, nd.y, nd.z, u0, v1)
				m.AddTri(vp, vc, vd)
				continue
			}
			if i == latSegs-1 {
				botP := mblpAdd(center, mblpScale(uy, -ry))
				va := m.AddVertex(a.x, a.y, a.z, na.x, na.y, na.z, u0, v0)
				vb := m.AddVertex(b.x, b.y, b.z, nb.x, nb.y, nb.z, u1, v0)
				vp := m.AddVertex(botP.x, botP.y, botP.z, -uy.x, -uy.y, -uy.z, 0.5*(u0+u1), 1)
				m.AddTri(va, vb, vp)
				continue
			}

			va := m.AddVertex(a.x, a.y, a.z, na.x, na.y, na.z, u0, v0)
			vb := m.AddVertex(b.x, b.y, b.z, nb.x, nb.y, nb.z, u1, v0)
			vc := m.AddVertex(c.x, c.y, c.z, nc.x, nc.y, nc.z, u1, v1)
			vd := m.AddVertex(d.x, d.y, d.z, nd.x, nd.y, nd.z, u0, v1)
			m.AddTri(va, vc, vd)
			m.AddTri(va, vb, vc)
		}
	}
}

func mblpTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mblpNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mblpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mblpRNG struct {
	state uint64
}

func mblpNewRNG(seed int64) *mblpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mblpRNG{state: s}
}

func (r *mblpRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mblpRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mblpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mblpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mblpCleanZero(v[0]), mblpCleanZero(v[1]), mblpCleanZero(v[2])}
}

func mblpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mblpParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mblpSRGBToLinear(float64(r) / 255.0),
		mblpSRGBToLinear(float64(g) / 255.0),
		mblpSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mblpSRGBToLinear(c float64) float64 {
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

func mblpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshblimp-*.tmp")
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
