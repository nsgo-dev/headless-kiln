package authormeshshrinkwrap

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
	msctDefaultPreset      = "vespa"
	msctDefaultLength      = 1.78
	msctDefaultWidth       = 0.68
	msctDefaultHeight      = 1.12
	msctDefaultWheelRadius = 0.21
	msctDefaultSteerAngle  = 0.0
	msctDefaultCargoBox    = false
	msctDefaultSegments    = 20
	msctScooterDefaultSeed = int64(1)

	msctMinSegments = 8
	msctMaxSegments = 64
	msctMaxSteerDeg = 45.0
)

// MeshScooterOptions configures BuildMeshScooter and WriteMeshScooterGLB.
type MeshScooterOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	WheelRadius float64
	SteerAngle  float64
	CargoBox    bool
	Segments    int
	Seed        int64
	PaintColor  string
	ChromeColor string
	TireColor   string
	SeatColor   string
	LightColor  string
}

// DefaultMeshScooterOptions returns the default urban scooter generator options.
func DefaultMeshScooterOptions() MeshScooterOptions {
	return MeshScooterOptions{
		Preset:      msctDefaultPreset,
		Length:      msctDefaultLength,
		Width:       msctDefaultWidth,
		Height:      msctDefaultHeight,
		WheelRadius: msctDefaultWheelRadius,
		SteerAngle:  msctDefaultSteerAngle,
		CargoBox:    msctDefaultCargoBox,
		Segments:    msctDefaultSegments,
		Seed:        msctScooterDefaultSeed,
	}
}

// MeshScooterReport summarizes a BuildMeshScooter or WriteMeshScooterGLB run.
type MeshScooterReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	WheelRadius float64    `json:"wheelRadius"`
	SteerAngle  float64    `json:"steerAngle"`
	CargoBox    bool       `json:"cargoBox"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msctPalette struct {
	paintHex  string
	chromeHex string
	tireHex   string
	seatHex   string
	lightHex  string
}

func msctPresetPalette(preset string) msctPalette {
	switch preset {
	case "electric":
		return msctPalette{
			paintHex:  "#2f3742",
			chromeHex: "#b8c0c8",
			tireHex:   "#1b1d20",
			seatHex:   "#383e46",
			lightHex:  "#e8f6ff",
		}
	case "delivery":
		return msctPalette{
			paintHex:  "#c83228",
			chromeHex: "#cfd6dc",
			tireHex:   "#1c1e22",
			seatHex:   "#2c2624",
			lightHex:  "#fff0c8",
		}
	case "trike":
		return msctPalette{
			paintHex:  "#d49836",
			chromeHex: "#d2d8de",
			tireHex:   "#1d1f23",
			seatHex:   "#4a3626",
			lightHex:  "#fff2cc",
		}
	case "cyberpunk":
		return msctPalette{
			paintHex:  "#1a1e26",
			chromeHex: "#626d7a",
			tireHex:   "#15171b",
			seatHex:   "#242830",
			lightHex:  "#00e5ff",
		}
	default: // vespa
		return msctPalette{
			paintHex:  "#7ec8c0",
			chromeHex: "#dce2e8",
			tireHex:   "#1d1f22",
			seatHex:   "#8f562e",
			lightHex:  "#fff0c2",
		}
	}
}

type msctNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	wheelRadius float64
	steerAngle  float64
	cargoBox    bool
	segments    int
	seed        int64
	paintColor  [3]float64
	chromeColor [3]float64
	tireColor   [3]float64
	seatColor   [3]float64
	lightColor  [3]float64
}

func msctNormalizeOptions(opts MeshScooterOptions) (msctNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msctDefaultPreset
	}
	switch preset {
	case "vespa", "electric", "delivery", "trike", "cyberpunk":
	default:
		return msctNormalizedOpts{}, fmt.Errorf("gen mesh scooter: unsupported preset %q (want vespa, electric, delivery, trike, or cyberpunk)", opts.Preset)
	}

	if !msctIsFinite(opts.Length) || opts.Length <= 0 {
		return msctNormalizedOpts{}, fmt.Errorf("gen mesh scooter: length must be finite and > 0, got %v", opts.Length)
	}
	if !msctIsFinite(opts.Width) || opts.Width <= 0 {
		return msctNormalizedOpts{}, fmt.Errorf("gen mesh scooter: width must be finite and > 0, got %v", opts.Width)
	}
	if !msctIsFinite(opts.Height) || opts.Height <= 0 {
		return msctNormalizedOpts{}, fmt.Errorf("gen mesh scooter: height must be finite and > 0, got %v", opts.Height)
	}
	if !msctIsFinite(opts.WheelRadius) || opts.WheelRadius <= 0 {
		return msctNormalizedOpts{}, fmt.Errorf("gen mesh scooter: wheel-radius must be finite and > 0, got %v", opts.WheelRadius)
	}
	maxWheel := math.Min(opts.Length*0.32, opts.Height*0.45)
	if opts.WheelRadius > maxWheel {
		return msctNormalizedOpts{}, fmt.Errorf("gen mesh scooter: wheel-radius %v exceeds safe limit %.4f for length=%v height=%v", opts.WheelRadius, maxWheel, opts.Length, opts.Height)
	}
	if !msctIsFinite(opts.SteerAngle) || math.Abs(opts.SteerAngle) > msctMaxSteerDeg {
		return msctNormalizedOpts{}, fmt.Errorf("gen mesh scooter: steer-angle must be in [-%.0f, %.0f], got %v", msctMaxSteerDeg, msctMaxSteerDeg, opts.SteerAngle)
	}
	if opts.Segments < msctMinSegments || opts.Segments > msctMaxSegments {
		return msctNormalizedOpts{}, fmt.Errorf("gen mesh scooter: segments must be in [%d, %d], got %d", msctMinSegments, msctMaxSegments, opts.Segments)
	}

	pal := msctPresetPalette(preset)
	parseColor := func(flagName, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		rgb, err := msctParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", flagName, err)
		}
		return rgb, nil
	}

	paintColor, err := parseColor("paint-color", opts.PaintColor, pal.paintHex)
	if err != nil {
		return msctNormalizedOpts{}, err
	}
	chromeColor, err := parseColor("chrome-color", opts.ChromeColor, pal.chromeHex)
	if err != nil {
		return msctNormalizedOpts{}, err
	}
	tireColor, err := parseColor("tire-color", opts.TireColor, pal.tireHex)
	if err != nil {
		return msctNormalizedOpts{}, err
	}
	seatColor, err := parseColor("seat-color", opts.SeatColor, pal.seatHex)
	if err != nil {
		return msctNormalizedOpts{}, err
	}
	lightColor, err := parseColor("light-color", opts.LightColor, pal.lightHex)
	if err != nil {
		return msctNormalizedOpts{}, err
	}

	return msctNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		wheelRadius: opts.WheelRadius,
		steerAngle:  opts.SteerAngle,
		cargoBox:    opts.CargoBox,
		segments:    opts.Segments,
		seed:        opts.Seed,
		paintColor:  paintColor,
		chromeColor: chromeColor,
		tireColor:   tireColor,
		seatColor:   seatColor,
		lightColor:  lightColor,
	}, nil
}

type msctBuckets struct {
	paint     *msctSubmesh
	chrome    *msctSubmesh
	tire      *msctSubmesh
	seat      *msctSubmesh
	light     *msctSubmesh
	taillight *msctSubmesh
}

// BuildMeshScooter constructs a deterministic procedural urban scooter GLB model.
func BuildMeshScooter(opts MeshScooterOptions) (*scenemodel.Built, MeshScooterReport, error) {
	cfg, err := msctNormalizeOptions(opts)
	if err != nil {
		return nil, MeshScooterReport{}, err
	}

	b := &msctBuckets{
		paint:     &msctSubmesh{},
		chrome:    &msctSubmesh{},
		tire:      &msctSubmesh{},
		seat:      &msctSubmesh{},
		light:     &msctSubmesh{},
		taillight: &msctSubmesh{},
	}
	rng := msctNewRNG(cfg.seed)

	switch cfg.preset {
	case "vespa":
		msctBuildVespa(cfg, rng, b)
	case "electric":
		msctBuildElectric(cfg, rng, b)
	case "delivery":
		msctBuildDelivery(cfg, rng, b)
	case "trike":
		msctBuildTrike(cfg, rng, b)
	case "cyberpunk":
		msctBuildCyberpunk(cfg, rng, b)
	}

	paintRough, paintMetal := float32(0.24), float32(0.18)
	chromeRough, chromeMetal := float32(0.16), float32(0.92)
	lightBoost := float32(1.55)
	switch cfg.preset {
	case "electric":
		paintRough, paintMetal = 0.36, 0.68
		chromeRough, chromeMetal = 0.24, 0.86
		lightBoost = 1.75
	case "delivery":
		paintRough, paintMetal = 0.28, 0.16
		chromeRough, chromeMetal = 0.20, 0.88
	case "trike":
		paintRough, paintMetal = 0.32, 0.20
		chromeRough, chromeMetal = 0.20, 0.88
	case "cyberpunk":
		paintRough, paintMetal = 0.56, 0.42
		chromeRough, chromeMetal = 0.26, 0.84
		lightBoost = 2.35
	}

	type msctSlot struct {
		mesh *msctSubmesh
		mat  scenemodel.Material
	}
	slots := []msctSlot{
		{
			mesh: b.paint,
			mat: scenemodel.Material{
				Name: "scooter_paint",
				BaseColor: math3d.Vec4{
					X: float32(cfg.paintColor[0]),
					Y: float32(cfg.paintColor[1]),
					Z: float32(cfg.paintColor[2]),
					W: 1.0,
				},
				Roughness: paintRough,
				Metallic:  paintMetal,
			},
		},
		{
			mesh: b.chrome,
			mat: scenemodel.Material{
				Name: "scooter_chrome",
				BaseColor: math3d.Vec4{
					X: float32(cfg.chromeColor[0]),
					Y: float32(cfg.chromeColor[1]),
					Z: float32(cfg.chromeColor[2]),
					W: 1.0,
				},
				Roughness: chromeRough,
				Metallic:  chromeMetal,
			},
		},
		{
			mesh: b.tire,
			mat: scenemodel.Material{
				Name: "scooter_tire",
				BaseColor: math3d.Vec4{
					X: float32(cfg.tireColor[0]),
					Y: float32(cfg.tireColor[1]),
					Z: float32(cfg.tireColor[2]),
					W: 1.0,
				},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			mesh: b.seat,
			mat: scenemodel.Material{
				Name: "scooter_seat",
				BaseColor: math3d.Vec4{
					X: float32(cfg.seatColor[0]),
					Y: float32(cfg.seatColor[1]),
					Z: float32(cfg.seatColor[2]),
					W: 1.0,
				},
				Roughness: 0.64,
				Metallic:  0.04,
			},
		},
		{
			mesh: b.light,
			mat: scenemodel.Material{
				Name: "scooter_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * lightBoost,
					Y: float32(cfg.lightColor[1]) * lightBoost,
					Z: float32(cfg.lightColor[2]) * lightBoost,
				},
			},
		},
		{
			mesh: b.taillight,
			mat: scenemodel.Material{
				Name:      "scooter_taillight",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.04, Z: 0.03, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 1.45, Y: 0.09, Z: 0.05},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, s := range slots {
		if len(s.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("scooter")
	if err := root.AddChild(node); err != nil {
		return nil, MeshScooterReport{}, fmt.Errorf("gen mesh scooter: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"scooter": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "scooter",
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

	rep := MeshScooterReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		WheelRadius: cfg.wheelRadius,
		SteerAngle:  cfg.steerAngle,
		CargoBox:    cfg.cargoBox || cfg.preset == "delivery",
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   msctCleanVec3(bMin),
		BoundsMax:   msctCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshScooterGLB generates a procedural scooter model and writes it atomically to outPath.
func WriteMeshScooterGLB(outPath string, opts MeshScooterOptions) (MeshScooterReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshScooterReport{}, errors.New("gen mesh scooter: output path is required")
	}

	built, rep, err := BuildMeshScooter(opts)
	if err != nil {
		return MeshScooterReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshScooterReport{}, fmt.Errorf("gen mesh scooter: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshScooterReport{}, fmt.Errorf("gen mesh scooter: mkdir: %w", err)
	}
	if err := msctScooterWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshScooterReport{}, fmt.Errorf("gen mesh scooter: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Geometry accumulator & transforms
// -----------------------------------------------------------------------------

type msctSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type msctVec3 struct {
	x, y, z float64
}

func msctAdd(a, b msctVec3) msctVec3 { return msctVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func msctSub(a, b msctVec3) msctVec3 { return msctVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func msctScale(a msctVec3, s float64) msctVec3 { return msctVec3{a.x * s, a.y * s, a.z * s} }

func msctCross(a, b msctVec3) msctVec3 {
	return msctVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func msctUnit(a msctVec3) msctVec3 {
	nx, ny, nz := msctNormalize3(a.x, a.y, a.z)
	return msctVec3{nx, ny, nz}
}

func msctOrthoBasis(axis msctVec3) (msctVec3, msctVec3, msctVec3) {
	w := msctUnit(axis)
	ref := msctVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = msctVec3{1, 0, 0}
	}
	u := msctUnit(msctCross(ref, w))
	v := msctUnit(msctCross(w, u))
	return u, v, w
}

// msctXform represents a yaw rotation around a vertical pivot axis at (pivotX, *, pivotZ).
// Keeping the steering pivot vertical guarantees front-wheel ground contact stays at Y = 0.
type msctXform struct {
	pivotX float64
	pivotZ float64
	cosY   float64
	sinY   float64
	active bool
}

var msctIdentity = msctXform{cosY: 1}

func msctSteerXform(pivotZ, angleDeg float64) msctXform {
	if math.Abs(angleDeg) < 1e-9 {
		return msctIdentity
	}
	rad := angleDeg * math.Pi / 180.0
	return msctXform{
		pivotZ: pivotZ,
		cosY:   math.Cos(rad),
		sinY:   math.Sin(rad),
		active: true,
	}
}

func (xf msctXform) Point(p msctVec3) msctVec3 {
	if !xf.active {
		return p
	}
	dx := p.x - xf.pivotX
	dz := p.z - xf.pivotZ
	return msctVec3{
		x: xf.pivotX + dx*xf.cosY + dz*xf.sinY,
		y: p.y,
		z: xf.pivotZ - dx*xf.sinY + dz*xf.cosY,
	}
}

func (xf msctXform) Normal(n msctVec3) msctVec3 {
	if !xf.active {
		return n
	}
	return msctVec3{
		x: n.x*xf.cosY + n.z*xf.sinY,
		y: n.y,
		z: -n.x*xf.sinY + n.z*xf.cosY,
	}
}

func (m *msctSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64, xf msctXform) uint32 {
	p := xf.Point(msctVec3{px, py, pz})
	n := xf.Normal(msctVec3{nx, ny, nz})
	nnx, nny, nnz := msctNormalize3(n.x, n.y, n.z)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nnx), Y: float32(nny), Z: float32(nnz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msctSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msctSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

// msctAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func msctAddBox(m *msctSubmesh, cx, cy, cz, sx, sy, sz float64, xf msctXform) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-8 || hy <= 1e-8 || hz <= 1e-8 {
		return
	}
	faces := [6]struct {
		n [3]float64
		v [4][3]float64
	}{
		// +X
		{n: [3]float64{1, 0, 0}, v: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X
		{n: [3]float64{-1, 0, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y
		{n: [3]float64{0, 1, 0}, v: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y
		{n: [3]float64{0, -1, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		// +Z
		{n: [3]float64{0, 0, 1}, v: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z
		{n: [3]float64{0, 0, -1}, v: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			ids[i] = m.AddVertex(
				cx+f.v[i][0], cy+f.v[i][1], cz+f.v[i][2],
				f.n[0], f.n[1], f.n[2],
				uvs[i][0], uvs[i][1], xf,
			)
		}
		m.AddQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

// msctAddRoundedBox builds a vertically chamfered box via a 4-ring loft for sleeker panels, seats, and cargo boxes.
func msctAddRoundedBox(m *msctSubmesh, cx, cy, cz, sx, sy, sz, bevel float64, xf msctXform) {
	maxB := math.Min(math.Min(sx, sy), sz) * 0.35
	if bevel <= 1e-6 || maxB <= 1e-6 {
		msctAddBox(m, cx, cy, cz, sx, sy, sz, xf)
		return
	}
	if bevel > maxB {
		bevel = maxB
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	levels := [4]struct {
		y  float64
		in float64
	}{
		{cy - hy, bevel},
		{cy - hy + bevel, 0},
		{cy + hy - bevel, 0},
		{cy + hy, bevel},
	}
	rings := make([][]msctVec3, 4)
	for li, lv := range levels {
		rx := hx - lv.in
		rz := hz - lv.in
		cb := bevel * 0.72
		if cb > rx*0.5 {
			cb = rx * 0.5
		}
		if cb > rz*0.5 {
			cb = rz * 0.5
		}
		// 8-point chamfered rectangle in XZ plane (CCW viewed from +Y).
		rings[li] = []msctVec3{
			{cx + rx - cb, lv.y, cz + rz},
			{cx + rx, lv.y, cz + rz - cb},
			{cx + rx, lv.y, cz - rz + cb},
			{cx + rx - cb, lv.y, cz - rz},
			{cx - rx + cb, lv.y, cz - rz},
			{cx - rx, lv.y, cz - rz + cb},
			{cx - rx, lv.y, cz + rz - cb},
			{cx - rx + cb, lv.y, cz + rz},
		}
	}
	msctAddLoft(m, rings, true, true, true, xf)
}

// msctAddCylinder builds an oriented frustum or prism from p0 to p1.
func msctAddCylinder(m *msctSubmesh, p0, p1 msctVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool, xf msctXform) {
	axis := msctSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := msctOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base msctVec3, rad, angle float64) msctVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return msctAdd(base, msctAdd(msctScale(uAxis, rad*c), msctScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) msctVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := msctAdd(msctScale(uAxis, c), msctScale(vAxis, s))
		return msctUnit(msctAdd(msctScale(radDir, nr), msctScale(wAxis, nw)))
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
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0, xf)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0, xf)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1, xf)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1, xf)
			m.AddQuad(va, vb, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0, xf)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0, xf)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1, xf)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1, xf)
			m.AddQuad(va, vb, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := msctScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5, xf)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t), xf)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5, xf)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t), xf)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// msctAddTorus builds a closed torus centered at center with symmetry axis along axis.
func msctAddTorus(m *msctSubmesh, center, axis msctVec3, majorR, minorR float64, majorSegs, minorSegs int, xf msctXform) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := msctOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (msctVec3, msctVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := msctAdd(msctScale(uAxis, ca), msctScale(vAxis, sa))
		n := msctUnit(msctAdd(msctScale(radDir, cb), msctScale(wAxis, sb)))
		p := msctAdd(center, msctAdd(msctScale(radDir, majorR+minorR*cb), msctScale(wAxis, minorR*sb)))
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

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0, xf)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0, xf)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1, xf)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1, xf)
			m.AddQuad(va, vb, vc, vd)
		}
	}
}

// msctAddEllipsoid builds a smooth UV-mapped ellipsoid (used for Vespa engine cowls, fenders, headlamps).
func msctAddEllipsoid(m *msctSubmesh, center, radii msctVec3, uSegs, vSegs int, xf msctXform) {
	if uSegs < 6 || vSegs < 4 || radii.x <= 0 || radii.y <= 0 || radii.z <= 0 {
		return
	}
	eval := func(theta, phi float64) (msctVec3, msctVec3) {
		st, ct := math.Sin(theta), math.Cos(theta)
		sp, cp := math.Sin(phi), math.Cos(phi)
		dx, dy, dz := st*cp, ct, st*sp
		p := msctVec3{
			x: center.x + radii.x*dx,
			y: center.y + radii.y*dy,
			z: center.z + radii.z*dz,
		}
		n := msctUnit(msctVec3{dx / radii.x, dy / radii.y, dz / radii.z})
		return p, n
	}

	for iv := 0; iv < vSegs; iv++ {
		t0 := math.Pi * float64(iv) / float64(vSegs)
		t1 := math.Pi * float64(iv+1) / float64(vSegs)
		v0 := float64(iv) / float64(vSegs)
		v1 := float64(iv+1) / float64(vSegs)
		for iu := 0; iu < uSegs; iu++ {
			p0 := 2.0 * math.Pi * float64(iu) / float64(uSegs)
			p1 := 2.0 * math.Pi * float64(iu+1) / float64(uSegs)
			u0 := float64(iu) / float64(uSegs)
			u1 := float64(iu+1) / float64(uSegs)

			a, na := eval(t0, p0)
			b, nb := eval(t0, p1)
			c, nc := eval(t1, p1)
			d, nd := eval(t1, p0)

			va := m.AddVertex(a.x, a.y, a.z, na.x, na.y, na.z, u0, v0, xf)
			vb := m.AddVertex(b.x, b.y, b.z, nb.x, nb.y, nb.z, u1, v0, xf)
			vc := m.AddVertex(c.x, c.y, c.z, nc.x, nc.y, nc.z, u1, v1, xf)
			vd := m.AddVertex(d.x, d.y, d.z, nd.x, nd.y, nd.z, u0, v1, xf)
			if iv > 0 {
				m.AddTri(va, vb, vc)
			}
			if iv < vSegs-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// msctAddLoft connects a sequence of equal-length cross-section rings into a solid surface.
func msctAddLoft(m *msctSubmesh, rings [][]msctVec3, closedU, capStart, capEnd bool, xf msctXform) {
	if len(rings) < 2 {
		return
	}
	nPts := len(rings[0])
	if nPts < 3 {
		return
	}
	segU := nPts - 1
	if closedU {
		segU = nPts
	}

	for r := 0; r < len(rings)-1; r++ {
		v0 := float64(r) / float64(len(rings)-1)
		v1 := float64(r+1) / float64(len(rings)-1)
		for s := 0; s < segU; s++ {
			sNext := (s + 1) % nPts
			a := rings[r][s]
			b := rings[r][sNext]
			c := rings[r+1][sNext]
			d := rings[r+1][s]

			nx, ny, nz := msctTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
			u0 := float64(s) / float64(segU)
			u1 := float64(s+1) / float64(segU)

			va := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0, xf)
			vb := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0, xf)
			vc := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1, xf)
			vd := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1, xf)
			m.AddQuad(va, vb, vc, vd)
		}
	}

	addCap := func(ring []msctVec3, flip bool) {
		var center msctVec3
		for _, pt := range ring {
			center = msctAdd(center, pt)
		}
		center = msctScale(center, 1.0/float64(len(ring)))
		e1 := msctSub(ring[0], center)
		e2 := msctSub(ring[1], center)
		n := msctCross(e1, e2)
		if flip {
			n = msctScale(n, -1)
		}
		n = msctUnit(n)
		cIdx := m.AddVertex(center.x, center.y, center.z, n.x, n.y, n.z, 0.5, 0.5, xf)
		ids := make([]uint32, len(ring))
		for i, pt := range ring {
			ang := 2.0 * math.Pi * float64(i) / float64(len(ring))
			ids[i] = m.AddVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang), xf)
		}
		for i := 0; i < len(ring); i++ {
			j := (i + 1) % len(ring)
			if flip {
				m.AddTri(cIdx, ids[j], ids[i])
			} else {
				m.AddTri(cIdx, ids[i], ids[j])
			}
		}
	}

	if capStart && closedU {
		addCap(rings[0], true)
	}
	if capEnd && closedU {
		addCap(rings[len(rings)-1], false)
	}
}

// msctAddTubePath sweeps connected cylinders with spherical-like joints along pts.
func msctAddTubePath(m *msctSubmesh, pts []msctVec3, radius float64, sides int, capStart, capEnd bool, xf msctXform) {
	if len(pts) < 2 || radius <= 0 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		cs := capStart && i == 0
		ce := capEnd && i == len(pts)-2
		msctAddCylinder(m, pts[i], pts[i+1], radius, radius, sides, 0, false, cs, ce, xf)
		if i > 0 {
			msctAddEllipsoid(m, pts[i], msctVec3{radius * 1.02, radius * 1.02, radius * 1.02}, sides, 6, xf)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared scooter component builders
// -----------------------------------------------------------------------------

// msctAddWheel builds a scooter wheel grounded at Y = center.y - wheelR.
func msctAddWheel(b *msctBuckets, center msctVec3, wheelR, tireWidth float64, segs int, style string, spokePhase float64, xf msctXform) {
	majorSegs := segs
	if majorSegs < 12 {
		majorSegs = 12
	}
	minorSegs := segs / 2
	if minorSegs < 8 {
		minorSegs = 8
	}

	tubeR := tireWidth * 0.48
	if tubeR > wheelR*0.38 {
		tubeR = wheelR * 0.38
	}
	majorR := wheelR - tubeR
	if majorR < wheelR*0.45 {
		majorR = wheelR * 0.45
		tubeR = wheelR - majorR
	}

	// Outer rubber tire torus (axle along X).
	msctAddTorus(b.tire, center, msctVec3{1, 0, 0}, majorR, tubeR, majorSegs, minorSegs, xf)

	switch style {
	case "cyberpunk":
		// Hubless glowing neon-cyan rim ring + metallic inner bearing track, hollow center!
		glowR := majorR - tubeR*0.92
		if glowR < wheelR*0.35 {
			glowR = wheelR * 0.35
		}
		msctAddTorus(b.light, center, msctVec3{1, 0, 0}, glowR, tubeR*0.26, majorSegs, 8, xf)
		msctAddTorus(b.chrome, center, msctVec3{1, 0, 0}, glowR-tubeR*0.22, tubeR*0.18, majorSegs, 8, xf)
		// Perimeter magnetic drive coils spaced along inner rim (leaves center open).
		for i := 0; i < 6; i++ {
			a := spokePhase + 2.0*math.Pi*float64(i)/6.0
			cy := center.y + (glowR-tubeR*0.22)*math.Cos(a)
			cz := center.z + (glowR-tubeR*0.22)*math.Sin(a)
			msctAddBox(b.chrome, center.x, cy, cz, tireWidth*0.58, tubeR*0.24, tubeR*0.24, xf)
		}
	case "electric":
		// Compact solid alloy hub + brake disc.
		rimR := majorR - tubeR*0.58
		halfW := tireWidth * 0.36
		msctAddCylinder(b.chrome,
			msctVec3{center.x - halfW, center.y, center.z},
			msctVec3{center.x + halfW, center.y, center.z},
			rimR, rimR, majorSegs, 0, false, true, true, xf)
		// Hub cap bolts.
		msctAddCylinder(b.tire,
			msctVec3{center.x - halfW*1.12, center.y, center.z},
			msctVec3{center.x + halfW*1.12, center.y, center.z},
			rimR*0.34, rimR*0.34, 10, spokePhase, false, true, true, xf)
	default:
		// Classic motor scooter dish rim + spokes + central axle hub.
		rimR := majorR - tubeR*0.52
		if rimR < wheelR*0.28 {
			rimR = wheelR * 0.28
		}
		halfW := tireWidth * 0.34
		// Rim lip ring.
		msctAddTorus(b.chrome, center, msctVec3{1, 0, 0}, rimR, tubeR*0.22, majorSegs, 6, xf)
		// Central hub drum.
		msctAddCylinder(b.chrome,
			msctVec3{center.x - halfW*1.15, center.y, center.z},
			msctVec3{center.x + halfW*1.15, center.y, center.z},
			rimR*0.44, rimR*0.44, majorSegs, 0, false, true, true, xf)
		// Radial spokes / lug ribs.
		spokes := 5
		if style == "trike" {
			spokes = 6
		}
		for i := 0; i < spokes; i++ {
			a := spokePhase + 2.0*math.Pi*float64(i)/float64(spokes)
			p0 := msctVec3{center.x, center.y + rimR*0.35*math.Cos(a), center.z + rimR*0.35*math.Sin(a)}
			p1 := msctVec3{center.x, center.y + rimR*0.95*math.Cos(a), center.z + rimR*0.95*math.Sin(a)}
			msctAddCylinder(b.chrome, p0, p1, tubeR*0.16, tubeR*0.14, 6, 0, false, true, true, xf)
		}
		// Whitewall sidewall accent on Vespa (rendered on chrome/bright trim ring).
		if style == "vespa" {
			wwR := majorR - tubeR*0.16
			for _, side := range []float64{-1, 1} {
				wwCenter := msctVec3{center.x + side*tubeR*0.86, center.y, center.z}
				msctAddTorus(b.chrome, wwCenter, msctVec3{1, 0, 0}, wwR, tubeR*0.16, majorSegs, 6, xf)
			}
		}
	}
}

// msctAddRoundMirror adds a classic chrome mirror on a curved stalk.
func msctAddRoundMirror(b *msctBuckets, base msctVec3, side, stalkH, mirrorR, tiltJitter float64, segs int, xf msctXform) {
	mid := msctVec3{base.x + side*stalkH*0.28, base.y + stalkH*0.58, base.z + stalkH*0.04}
	top := msctVec3{base.x + side*stalkH*0.56, base.y + stalkH, base.z - stalkH*0.04}
	msctAddTubePath(b.chrome, []msctVec3{base, mid, top}, mirrorR*0.12, 8, true, true, xf)
	// Mirror housing + reflective face.
	back := msctVec3{top.x, top.y, top.z + mirrorR*0.35}
	front := msctVec3{top.x, top.y + tiltJitter*mirrorR*0.1, top.z - mirrorR*0.16}
	msctAddCylinder(b.chrome, back, front, mirrorR*0.65, mirrorR, segs, 0, false, true, true, xf)
}

// msctAddCargoBox mounts a painted insulated thermal food-delivery cargo box with chrome latches & brake light.
func msctAddCargoBox(b *msctBuckets, center msctVec3, sx, sy, sz float64, segs int) {
	// Main insulated body.
	msctAddRoundedBox(b.paint, center.x, center.y, center.z, sx, sy, sz, math.Min(sx, sy)*0.08, msctIdentity)
	// Hinged top lid overhang.
	lidY := center.y + sy*0.44
	msctAddRoundedBox(b.paint, center.x, lidY, center.z, sx*1.03, sy*0.16, sz*1.03, math.Min(sx, sy)*0.05, msctIdentity)
	// Chrome lid seam band & latches.
	msctAddBox(b.chrome, center.x, center.y+sy*0.35, center.z, sx*1.035, sy*0.035, sz*1.035, msctIdentity)
	for _, side := range []float64{-1, 1} {
		msctAddBox(b.chrome, center.x+side*sx*0.28, center.y+sy*0.33, center.z-sz*0.52, sx*0.08, sy*0.11, sz*0.04, msctIdentity)
		// Side protective bumper rails.
		msctAddCylinder(b.chrome,
			msctVec3{center.x + side*sx*0.51, center.y - sy*0.32, center.z - sz*0.42},
			msctVec3{center.x + side*sx*0.51, center.y - sy*0.32, center.z + sz*0.42},
			sy*0.024, sy*0.024, 8, 0, false, true, true, msctIdentity)
	}
	// High-mounted rear red reflector/brake bar.
	msctAddBox(b.taillight, center.x, center.y+sy*0.12, center.z-sz*0.515, sx*0.58, sy*0.11, sz*0.035, msctIdentity)
	// Mounting plate underneath.
	msctAddBox(b.tire, center.x, center.y-sy*0.52, center.z, sx*0.78, sy*0.06, sz*0.78, msctIdentity)
	_ = segs
}

// msctAddKickstand adds a deployed side kickstand on -X that stops just above Y = 0.
func msctAddKickstand(b *msctBuckets, pivot msctVec3, footX, footZ, tubeR float64) {
	foot := msctVec3{footX, tubeR * 1.1, footZ}
	msctAddCylinder(b.chrome, pivot, foot, tubeR, tubeR*0.85, 8, 0, false, true, true, msctIdentity)
	msctAddBox(b.tire, foot.x, tubeR*0.55, foot.z, tubeR*3.2, tubeR*1.1, tubeR*3.8, msctIdentity)
}

// -----------------------------------------------------------------------------
// Preset 1: Vespa (classic Italian vintage motor scooter)
// -----------------------------------------------------------------------------

func msctBuildVespa(cfg msctNormalizedOpts, rng *msctRNG, b *msctBuckets) {
	L, W, H, R := cfg.length, cfg.width, cfg.height, cfg.wheelRadius
	segs := cfg.segments
	spokePhase := rng.Float64() * math.Pi * 2.0
	mirrorTilt := (rng.Float64() - 0.5) * 0.4

	frontZ := L*0.5 - R*1.04
	rearZ := -L*0.5 + R*1.12
	steerXF := msctSteerXform(frontZ, cfg.steerAngle)

	tireW := math.Min(W*0.20, R*0.52)

	// Front and rear wheels with whitewalls & chrome dish rims.
	msctAddWheel(b, msctVec3{0, R, frontZ}, R, tireW, segs, "vespa", spokePhase, steerXF)
	msctAddWheel(b, msctVec3{0, R, rearZ}, R, tireW*1.08, segs, "vespa", spokePhase+0.7, msctIdentity)

	// Step-through floorboard deck with longitudinal matte-black rubber ribs.
	floorY := R * 0.88
	floorFrontZ := frontZ - R*0.72
	floorRearZ := rearZ + R*0.92
	floorLen := floorFrontZ - floorRearZ
	if floorLen < L*0.22 {
		floorLen = L * 0.22
	}
	floorMidZ := 0.5 * (floorFrontZ + floorRearZ)
	floorW := W * 0.62
	msctAddRoundedBox(b.paint, 0, floorY, floorMidZ, floorW, H*0.045, floorLen, H*0.014, msctIdentity)
	// Center spine tunnel.
	msctAddRoundedBox(b.paint, 0, floorY+H*0.045, floorMidZ, floorW*0.26, H*0.065, floorLen*0.96, H*0.018, msctIdentity)
	// Rubber floor ribs (3 per side).
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 3; k++ {
			rx := side * floorW * (0.22 + float64(k)*0.11)
			msctAddBox(b.tire, rx, floorY+H*0.028, floorMidZ, W*0.022, H*0.012, floorLen*0.84, msctIdentity)
		}
	}

	// Curved leg-shield fairing (lofted sweeping shield from floorboard up to neck).
	neckY := H * 0.74
	neckZ := frontZ - R*0.42
	shieldRings := make([][]msctVec3, 6)
	for i := 0; i < 6; i++ {
		t := float64(i) / 5.0
		y := floorY + t*(neckY-floorY)
		zBase := floorFrontZ + math.Sin(t*math.Pi*0.75)*R*0.36 - t*R*0.18
		halfW := floorW * (0.50 + 0.14*math.Sin(t*math.Pi) - 0.14*t)
		thick := L * 0.032 * (1.0 - 0.25*t)
		bow := L * 0.045 * math.Sin(t*math.Pi*0.85)
		shieldRings[i] = []msctVec3{
			{halfW, y, zBase},
			{halfW * 0.65, y, zBase + bow*0.75 + thick},
			{0, y, zBase + bow + thick},
			{-halfW * 0.65, y, zBase + bow*0.75 + thick},
			{-halfW, y, zBase},
			{-halfW * 0.65, y, zBase + bow*0.55},
			{0, y, zBase + bow*0.75},
			{halfW * 0.65, y, zBase + bow*0.55},
		}
	}
	msctAddLoft(b.paint, shieldRings, true, true, true, msctIdentity)

	// Classic Vespa central horncast nose & chrome grille badge.
	msctAddEllipsoid(b.paint, msctVec3{0, floorY + (neckY-floorY)*0.54, frontZ - R*0.16},
		msctVec3{W * 0.12, (neckY - floorY) * 0.36, L * 0.065}, 12, 10, msctIdentity)
	msctAddCylinder(b.chrome,
		msctVec3{0, floorY + (neckY-floorY)*0.48, frontZ - R*0.09},
		msctVec3{0, floorY + (neckY-floorY)*0.48, frontZ - R*0.05},
		W*0.055, W*0.05, 12, 0, false, false, true, msctIdentity)

	// Sculpted rear monocoque frame + bulbous tear-drop rear engine cowls.
	cowlY := R * 1.56
	cowlZ := rearZ + R*0.38
	// Central rear chassis body under seat.
	msctAddRoundedBox(b.paint, 0, cowlY, cowlZ, W*0.42, H*0.24, L*0.36, H*0.045, msctIdentity)
	// Twin bulbous tear-drop side cowls.
	for _, side := range []float64{-1, 1} {
		msctAddEllipsoid(b.paint,
			msctVec3{side * W * 0.21, cowlY - H*0.02, cowlZ - L*0.02},
			msctVec3{W * 0.16, H * 0.155, L * 0.24},
			segs, segs/2+4, msctIdentity)
		// Chrome trim strip along side cowl.
		msctAddCylinder(b.chrome,
			msctVec3{side * W * 0.355, cowlY - H*0.01, cowlZ + L*0.11},
			msctVec3{side * W * 0.335, cowlY - H*0.03, cowlZ - L*0.15},
			H*0.009, H*0.007, 8, 0, false, true, true, msctIdentity)
	}
	// Right-side air intake louvers.
	for k := 0; k < 4; k++ {
		lz := cowlZ + L*0.04 - float64(k)*L*0.038
		msctAddBox(b.tire, W*0.355, cowlY-H*0.04, lz, W*0.018, H*0.042, L*0.012, msctIdentity)
	}

	// Front fork, trailing link, and sculpted classic front mudguard (steers with front wheel).
	forkTop := msctVec3{0, neckY, neckZ}
	forkBot := msctVec3{0, R, frontZ}
	msctAddCylinder(b.chrome, forkBot, forkTop, W*0.038, W*0.032, 12, 0, false, true, true, steerXF)
	// Front fender crest over front wheel.
	msctAddEllipsoid(b.paint, msctVec3{0, R * 1.48, frontZ + R*0.12},
		msctVec3{tireW * 0.88, R * 0.56, R * 1.12}, segs, 10, steerXF)
	msctAddBox(b.chrome, 0, R*2.04, frontZ+R*0.26, W*0.022, H*0.026, R*0.52, steerXF)

	// Handlebar headset, swept bars, rubber grips, brake levers, round chrome headlamp & twin mirrors.
	barY := H * 0.81
	barZ := neckZ - L*0.02
	// Cast headset nacelle.
	msctAddEllipsoid(b.paint, msctVec3{0, barY, barZ + L*0.015}, msctVec3{W * 0.22, H * 0.068, L * 0.085}, 14, 10, steerXF)
	// Speedometer dial on top of headset.
	msctAddCylinder(b.chrome,
		msctVec3{0, barY + H*0.055, barZ},
		msctVec3{0, barY + H*0.072, barZ},
		W*0.068, W*0.064, 14, 0, false, false, true, steerXF)
	msctAddCylinder(b.light,
		msctVec3{0, barY + H*0.071, barZ},
		msctVec3{0, barY + H*0.076, barZ},
		W*0.052, W*0.052, 14, 0, false, false, true, steerXF)

	// Round chrome headlamp bezel & warm glowing lens.
	lampR := H * 0.074
	lampPos := msctVec3{0, barY + H*0.005, barZ + L*0.088}
	msctAddTorus(b.chrome, lampPos, msctVec3{0, 0, 1}, lampR, lampR*0.18, segs, 8, steerXF)
	msctAddCylinder(b.light,
		msctVec3{0, lampPos.y, lampPos.z - lampR*0.15},
		msctVec3{0, lampPos.y, lampPos.z + lampR*0.18},
		lampR*0.92, lampR*0.86, segs, 0, false, false, true, steerXF)

	// Handlebars + matte-black grips + brake levers + twin round mirrors.
	for _, side := range []float64{-1, 1} {
		barIn := msctVec3{side * W * 0.16, barY, barZ}
		barOut := msctVec3{side * W * 0.48, barY + H*0.015, barZ - L*0.045}
		gripIn := msctVec3{side * W * 0.32, barY + H*0.008, barZ - L*0.022}
		msctAddCylinder(b.paint, barIn, gripIn, H*0.024, H*0.020, 10, 0, false, true, true, steerXF)
		msctAddCylinder(b.tire, gripIn, barOut, H*0.024, H*0.023, 12, 0, false, true, true, steerXF)
		// Chrome brake lever.
		leverStart := msctVec3{side * W * 0.30, barY - H*0.006, barZ + L*0.022}
		leverEnd := msctVec3{side * W * 0.44, barY - H*0.008, barZ + L*0.015}
		msctAddCylinder(b.chrome, leverStart, leverEnd, H*0.007, H*0.006, 6, 0, false, true, true, steerXF)
		// Twin round chrome mirrors reaching top H.
		mirrorBase := msctVec3{side * W * 0.24, barY + H*0.032, barZ}
		stalkH := H - (barY + H*0.032) - H*0.045
		msctAddRoundMirror(b, mirrorBase, side, stalkH, H*0.045, mirrorTilt, 14, steerXF)
	}

	// Stitched tan leather saddle seat.
	seatY := cowlY + H*0.145
	seatZ := cowlZ + L*0.03
	seatLen := L * 0.34
	seatW := W * 0.39
	msctAddRoundedBox(b.seat, 0, seatY, seatZ, seatW, H*0.105, seatLen, H*0.032, msctIdentity)
	// Raised leather passenger grab strap & transverse stitching ribs.
	for k := 0; k < 5; k++ {
		sz := seatZ - seatLen*0.32 + float64(k)*seatLen*0.16
		msctAddBox(b.seat, 0, seatY+H*0.055, sz, seatW*0.84, H*0.009, L*0.012, msctIdentity)
	}
	msctAddBox(b.tire, 0, seatY+H*0.056, seatZ-seatLen*0.04, seatW*0.98, H*0.014, L*0.024, msctIdentity)

	// Rear chrome luggage rack.
	rackY := seatY - H*0.025
	rackFrontZ := seatZ - seatLen*0.48
	rackRearZ := rearZ - R*0.92
	rackW := W * 0.34
	rackPts := []msctVec3{
		{-rackW * 0.5, rackY, rackFrontZ},
		{-rackW * 0.5, rackY, rackRearZ},
		{rackW * 0.5, rackY, rackRearZ},
		{rackW * 0.5, rackY, rackFrontZ},
	}
	msctAddTubePath(b.chrome, rackPts, H*0.010, 8, true, true, msctIdentity)
	// Rack crossbars + backrest bar + lower support struts.
	for k := 1; k <= 2; k++ {
		tz := rackFrontZ + (rackRearZ-rackFrontZ)*float64(k)/3.0
		msctAddCylinder(b.chrome, msctVec3{-rackW * 0.5, rackY, tz}, msctVec3{rackW * 0.5, rackY, tz}, H*0.008, H*0.008, 6, 0, false, true, true, msctIdentity)
	}
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.chrome,
			msctVec3{side * rackW * 0.48, rackY, rackRearZ + L*0.04},
			msctVec3{side * W * 0.18, cowlY - H*0.04, rearZ - R*0.25},
			H*0.009, H*0.009, 6, 0, false, true, true, msctIdentity)
	}

	// Rear taillight & chrome housing.
	tailY := cowlY + H*0.015
	tailZ := cowlZ - L*0.22
	msctAddRoundedBox(b.chrome, 0, tailY, tailZ, W*0.13, H*0.095, L*0.05, H*0.015, msctIdentity)
	msctAddBox(b.taillight, 0, tailY-H*0.005, tailZ-L*0.024, W*0.095, H*0.068, L*0.018, msctIdentity)

	// Chrome exhaust pipe on +X side & kickstand on -X side.
	msctAddCylinder(b.chrome,
		msctVec3{W * 0.16, R * 0.92, rearZ + R*0.65},
		msctVec3{W * 0.24, R * 0.85, rearZ - R*0.48},
		R*0.14, R*0.16, 10, 0, false, true, true, msctIdentity)
	msctAddKickstand(b, msctVec3{-floorW * 0.42, floorY - H*0.02, floorMidZ - floorLen*0.15},
		-floorW*0.66, floorMidZ-floorLen*0.26, H*0.011)

	if cfg.cargoBox {
		boxH := H * 0.28
		msctAddCargoBox(b, msctVec3{0, rackY + boxH*0.52, 0.5 * (rackFrontZ + rackRearZ)},
			W*0.56, boxH, L*0.26, segs)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Electric (modern minimalist urban rental stand-up kick-scooter)
// -----------------------------------------------------------------------------

func msctBuildElectric(cfg msctNormalizedOpts, rng *msctRNG, b *msctBuckets) {
	L, W, H, R := cfg.length, cfg.width, cfg.height, cfg.wheelRadius
	segs := cfg.segments
	spokePhase := rng.Float64() * math.Pi * 2.0

	frontZ := L*0.5 - R*1.04
	rearZ := -L*0.5 + R*1.06
	steerXF := msctSteerXform(frontZ, cfg.steerAngle)

	tireW := math.Min(W*0.16, R*0.44)

	// Front and rear solid wheels.
	msctAddWheel(b, msctVec3{0, R, frontZ}, R, tireW, segs, "electric", spokePhase, steerXF)
	msctAddWheel(b, msctVec3{0, R, rearZ}, R, tireW, segs, "electric", spokePhase+1.1, msctIdentity)

	// Slim battery deck between wheels.
	deckY := R * 0.96
	deckH := math.Max(H*0.055, R*0.34)
	deckW := W * 0.34
	deckFrontZ := frontZ - R*1.12
	deckRearZ := rearZ + R*1.02
	deckLen := deckFrontZ - deckRearZ
	if deckLen < L*0.38 {
		deckLen = L * 0.38
		deckFrontZ = deckRearZ + deckLen
	}
	deckMidZ := 0.5 * (deckFrontZ + deckRearZ)
	msctAddRoundedBox(b.paint, 0, deckY, deckMidZ, deckW, deckH, deckLen, deckH*0.22, msctIdentity)
	// Matte-black grip tape pad on top of deck + subtle side trim in seat bucket.
	msctAddBox(b.tire, 0, deckY+deckH*0.52, deckMidZ, deckW*0.82, deckH*0.10, deckLen*0.88, msctIdentity)
	for _, side := range []float64{-1, 1} {
		msctAddBox(b.seat, side*deckW*0.505, deckY, deckMidZ, deckW*0.03, deckH*0.35, deckLen*0.82, msctIdentity)
	}

	// Rear wheel swingarm forks & curved rear fender with LED taillight.
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.paint,
			msctVec3{side * tireW * 0.72, deckY, deckRearZ + L*0.02},
			msctVec3{side * tireW * 0.72, R, rearZ},
			H*0.016, H*0.014, 8, 0, false, true, true, msctIdentity)
	}
	msctAddEllipsoid(b.paint, msctVec3{0, R * 1.44, rearZ - R*0.10},
		msctVec3{tireW * 0.74, R * 0.42, R * 0.92}, segs, 8, msctIdentity)
	msctAddBox(b.taillight, 0, R*1.58, rearZ-R*0.92, tireW*0.65, H*0.032, L*0.025, msctIdentity)

	// Angled neck gooseneck from deck to folding steering clamp.
	clampY := deckY + H*0.14
	clampZ := frontZ - R*0.38
	msctAddCylinder(b.paint,
		msctVec3{0, deckY + deckH*0.15, deckFrontZ - L*0.02},
		msctVec3{0, clampY, clampZ},
		W*0.055, W*0.050, 10, 0, false, true, true, msctIdentity)

	// Front fork arms + compact front mudguard (steered).
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.paint,
			msctVec3{side * tireW * 0.72, R, frontZ},
			msctVec3{side * tireW * 0.56, clampY, clampZ},
			H*0.015, H*0.016, 8, 0, false, true, true, steerXF)
	}
	msctAddEllipsoid(b.paint, msctVec3{0, R * 1.44, frontZ + R*0.04},
		msctVec3{tireW * 0.72, R * 0.36, R * 0.80}, segs, 8, steerXF)

	// Folding latch collar at base of stem.
	msctAddCylinder(b.chrome,
		msctVec3{0, clampY - H*0.02, clampZ},
		msctVec3{0, clampY + H*0.05, clampZ},
		W*0.068, W*0.064, 12, 0, false, true, true, steerXF)
	msctAddBox(b.chrome, 0, clampY+H*0.02, clampZ+W*0.07, W*0.042, H*0.055, W*0.045, steerXF)

	// Tall slender aluminum steering stem rising to T-bar at Y = H - barR.
	barY := H - H*0.032
	barZ := clampZ - L*0.08
	msctAddCylinder(b.paint,
		msctVec3{0, clampY + H*0.04, clampZ},
		msctVec3{0, barY, barZ},
		W*0.040, W*0.036, 14, 0, false, true, true, steerXF)

	// Central T-bar head with integrated LED display dash & front LED headlamp.
	msctAddRoundedBox(b.paint, 0, barY, barZ+L*0.01, W*0.16, H*0.052, L*0.095, H*0.012, steerXF)
	// LED speedometer display on top.
	msctAddBox(b.light, 0, barY+H*0.028, barZ+L*0.005, W*0.10, H*0.008, L*0.052, steerXF)
	// Front LED headlight lens.
	msctAddCylinder(b.light,
		msctVec3{0, barY - H*0.004, barZ + L*0.055},
		msctVec3{0, barY - H*0.004, barZ + L*0.072},
		H*0.022, H*0.020, 12, 0, false, false, true, steerXF)

	// T-handlebars, grips, brake lever, bell.
	msctAddCylinder(b.chrome,
		msctVec3{-W * 0.46, barY, barZ},
		msctVec3{W * 0.46, barY, barZ},
		H*0.016, H*0.016, 12, 0, false, true, true, steerXF)
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.tire,
			msctVec3{side * W * 0.26, barY, barZ},
			msctVec3{side * W * 0.49, barY, barZ},
			H*0.022, H*0.021, 12, 0, false, true, true, steerXF)
	}
	// Left brake lever & right thumb throttle.
	msctAddCylinder(b.chrome,
		msctVec3{-W * 0.25, barY - H*0.006, barZ + L*0.026},
		msctVec3{-W * 0.41, barY - H*0.010, barZ + L*0.020},
		H*0.007, H*0.006, 6, 0, false, true, true, steerXF)
	msctAddBox(b.tire, W*0.24, barY-H*0.018, barZ-L*0.016, W*0.04, H*0.024, L*0.022, steerXF)

	// Side kickstand on -X.
	msctAddKickstand(b, msctVec3{-deckW * 0.48, deckY - deckH*0.35, deckMidZ - deckLen*0.18},
		-deckW*0.88, deckMidZ-deckLen*0.28, H*0.010)

	if cfg.cargoBox {
		boxH := H * 0.20
		msctAddCargoBox(b, msctVec3{0, R*1.65 + boxH*0.52, rearZ + R*0.15}, W*0.42, boxH, L*0.22, segs)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Delivery (urban courier moped with tall windscreen & thermal cargo box)
// -----------------------------------------------------------------------------

func msctBuildDelivery(cfg msctNormalizedOpts, rng *msctRNG, b *msctBuckets) {
	L, W, H, R := cfg.length, cfg.width, cfg.height, cfg.wheelRadius
	segs := cfg.segments
	spokePhase := rng.Float64() * math.Pi * 2.0
	mirrorTilt := (rng.Float64() - 0.5) * 0.35

	frontZ := L*0.5 - R*1.04
	rearZ := -L*0.5 + R*1.18
	steerXF := msctSteerXform(frontZ, cfg.steerAngle)

	tireW := math.Min(W*0.20, R*0.52)

	// Wheels.
	msctAddWheel(b, msctVec3{0, R, frontZ}, R, tireW, segs, "delivery", spokePhase, steerXF)
	msctAddWheel(b, msctVec3{0, R, rearZ}, R, tireW*1.12, segs, "delivery", spokePhase+0.9, msctIdentity)

	// Sturdy moped step-through floorboard.
	floorY := R * 0.90
	floorFrontZ := frontZ - R*0.74
	floorRearZ := rearZ + R*0.95
	floorLen := floorFrontZ - floorRearZ
	if floorLen < L*0.20 {
		floorLen = L * 0.20
	}
	floorMidZ := 0.5 * (floorFrontZ + floorRearZ)
	floorW := W * 0.58
	msctAddRoundedBox(b.paint, 0, floorY, floorMidZ, floorW, H*0.052, floorLen, H*0.015, msctIdentity)
	msctAddBox(b.tire, 0, floorY+H*0.030, floorMidZ, floorW*0.86, H*0.014, floorLen*0.86, msctIdentity)

	// Front courier apron fairing.
	neckY := H * 0.64
	neckZ := frontZ - R*0.38
	msctAddRoundedBox(b.paint, 0, 0.5*(floorY+neckY), floorFrontZ+L*0.04, W*0.54, neckY-floorY, L*0.14, W*0.06, msctIdentity)
	// Rear moped body side panels & dual shock absorbers.
	bodyY := R * 1.56
	bodyZ := rearZ + R*0.52
	msctAddRoundedBox(b.paint, 0, bodyY, bodyZ, W*0.44, H*0.21, L*0.34, H*0.04, msctIdentity)
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.chrome,
			msctVec3{side * tireW * 0.95, R * 1.05, rearZ},
			msctVec3{side * W * 0.18, bodyY - H*0.02, rearZ + R*0.28},
			H*0.018, H*0.016, 10, 0, false, true, true, msctIdentity)
	}

	// Front fork + fender (steered).
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.chrome,
			msctVec3{side * tireW * 0.78, R, frontZ},
			msctVec3{side * tireW * 0.62, neckY, neckZ},
			H*0.018, H*0.016, 10, 0, false, true, true, steerXF)
	}
	msctAddEllipsoid(b.paint, msctVec3{0, R * 1.46, frontZ + R*0.06},
		msctVec3{tireW * 0.86, R * 0.48, R * 1.04}, segs, 10, steerXF)

	// Handlebars, headlamp, dual mirrors, and tall courier windscreen (steered).
	barY := H * 0.70
	barZ := neckZ - L*0.02
	msctAddRoundedBox(b.paint, 0, barY, barZ+L*0.01, W*0.24, H*0.068, L*0.09, H*0.018, steerXF)
	lampR := H * 0.062
	msctAddTorus(b.chrome, msctVec3{0, barY, barZ + L*0.072}, msctVec3{0, 0, 1}, lampR, lampR*0.18, segs, 8, steerXF)
	msctAddCylinder(b.light,
		msctVec3{0, barY, barZ + L*0.062},
		msctVec3{0, barY, barZ + L*0.082},
		lampR*0.92, lampR*0.86, segs, 0, false, false, true, steerXF)

	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.chrome,
			msctVec3{side * W * 0.12, barY, barZ},
			msctVec3{side * W * 0.46, barY + H*0.01, barZ - L*0.03},
			H*0.016, H*0.015, 10, 0, false, true, true, steerXF)
		msctAddCylinder(b.tire,
			msctVec3{side * W * 0.30, barY + H*0.006, barZ - L*0.015},
			msctVec3{side * W * 0.49, barY + H*0.012, barZ - L*0.034},
			H*0.022, H*0.021, 12, 0, false, true, true, steerXF)
		// Dual mirrors.
		msctAddRoundMirror(b, msctVec3{side * W * 0.22, barY + H*0.03, barZ}, side, H*0.16, H*0.042, mirrorTilt, 12, steerXF)
	}

	// Tall curved windscreen reaching top H.
	wsBotY := barY + H*0.035
	wsTopY := H
	wsH := wsTopY - wsBotY
	wsW := W * 0.62
	wsZ := barZ + L*0.065
	// Windscreen chrome perimeter frame & support rods.
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.chrome,
			msctVec3{side * W * 0.18, barY + H*0.02, barZ + L*0.02},
			msctVec3{side * wsW * 0.42, wsBotY + wsH*0.35, wsZ},
			H*0.009, H*0.009, 8, 0, false, true, true, steerXF)
	}
	wsFrame := []msctVec3{
		{-wsW * 0.48, wsBotY, wsZ},
		{-wsW * 0.44, wsTopY - H*0.012, wsZ - L*0.045},
		{wsW * 0.44, wsTopY - H*0.012, wsZ - L*0.045},
		{wsW * 0.48, wsBotY, wsZ},
	}
	msctAddTubePath(b.chrome, wsFrame, H*0.011, 8, true, true, steerXF)
	// Translucent-look glossy shield panel (in chrome/glass tone).
	msctAddBox(b.chrome, 0, wsBotY+wsH*0.5, wsZ-L*0.022, wsW*0.88, wsH*0.92, L*0.010, steerXF)

	// Rider saddle seat (single rider, leaving room for rear thermal cargo box).
	seatY := bodyY + H*0.135
	seatZ := bodyZ + L*0.06
	msctAddRoundedBox(b.seat, 0, seatY, seatZ, W*0.36, H*0.095, L*0.24, H*0.028, msctIdentity)

	// Heavy-duty tubular carrier frame + large insulated rear food-delivery thermal cargo box.
	rackY := bodyY + H*0.105
	boxZ := rearZ - R*0.18
	boxW := W * 0.72
	boxH := H * 0.36
	boxL := L * 0.30
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.chrome,
			msctVec3{side * W * 0.22, bodyY - H*0.05, rearZ + R*0.15},
			msctVec3{side * boxW * 0.36, rackY, boxZ - boxL*0.32},
			H*0.012, H*0.012, 8, 0, false, true, true, msctIdentity)
	}
	msctAddCargoBox(b, msctVec3{0, rackY + boxH*0.52, boxZ}, boxW, boxH, boxL, segs)

	// Lower moped taillight + exhaust + kickstand.
	msctAddBox(b.taillight, 0, bodyY-H*0.02, rearZ-R*0.65, W*0.14, H*0.055, L*0.025, msctIdentity)
	msctAddCylinder(b.chrome,
		msctVec3{W * 0.16, R * 0.90, rearZ + R*0.60},
		msctVec3{W * 0.24, R * 0.84, rearZ - R*0.45},
		R*0.14, R*0.15, 10, 0, false, true, true, msctIdentity)
	msctAddKickstand(b, msctVec3{-floorW * 0.44, floorY - H*0.02, floorMidZ - floorLen*0.15},
		-floorW*0.66, floorMidZ-floorLen*0.24, H*0.011)
}

// -----------------------------------------------------------------------------
// Preset 4: Trike (stable 3-wheel city utility/cargo scooter with front basket)
// -----------------------------------------------------------------------------

func msctBuildTrike(cfg msctNormalizedOpts, rng *msctRNG, b *msctBuckets) {
	L, W, H, R := cfg.length, cfg.width, cfg.height, cfg.wheelRadius
	segs := cfg.segments
	spokePhase := rng.Float64() * math.Pi * 2.0
	mirrorTilt := (rng.Float64() - 0.5) * 0.3

	frontZ := L*0.5 - R*1.06
	rearZ := -L*0.5 + R*1.10
	steerXF := msctSteerXform(frontZ, cfg.steerAngle)

	tireW := math.Min(W*0.18, R*0.48)
	rearTrackHalf := W*0.5 - tireW*0.56
	if rearTrackHalf < W*0.28 {
		rearTrackHalf = W * 0.28
	}

	// Single front wheel + twin rear wheels!
	msctAddWheel(b, msctVec3{0, R, frontZ}, R, tireW, segs, "trike", spokePhase, steerXF)
	msctAddWheel(b, msctVec3{-rearTrackHalf, R, rearZ}, R, tireW, segs, "trike", spokePhase+0.5, msctIdentity)
	msctAddWheel(b, msctVec3{rearTrackHalf, R, rearZ}, R, tireW, segs, "trike", spokePhase+1.2, msctIdentity)

	// Rear solid differential axle + twin rear fenders.
	msctAddCylinder(b.chrome,
		msctVec3{-rearTrackHalf, R, rearZ},
		msctVec3{rearTrackHalf, R, rearZ},
		R*0.16, R*0.16, 12, 0, false, true, true, msctIdentity)
	msctAddEllipsoid(b.chrome, msctVec3{0, R, rearZ}, msctVec3{W * 0.11, R * 0.30, R * 0.30}, 12, 8, msctIdentity)
	for _, side := range []float64{-1, 1} {
		msctAddEllipsoid(b.paint, msctVec3{side * rearTrackHalf, R * 1.48, rearZ},
			msctVec3{tireW * 0.85, R * 0.46, R * 1.02}, segs, 10, msctIdentity)
	}

	// Wide flat utility floorboard with matte-black rubber anti-slip ribs.
	floorY := R * 0.92
	floorFrontZ := frontZ - R*0.74
	floorRearZ := rearZ + R*0.72
	floorLen := floorFrontZ - floorRearZ
	if floorLen < L*0.24 {
		floorLen = L * 0.24
	}
	floorMidZ := 0.5 * (floorFrontZ + floorRearZ)
	floorW := W * 0.82
	msctAddRoundedBox(b.paint, 0, floorY, floorMidZ, floorW, H*0.055, floorLen, H*0.016, msctIdentity)
	for k := -2; k <= 2; k++ {
		msctAddBox(b.tire, float64(k)*floorW*0.16, floorY+H*0.032, floorMidZ, W*0.028, H*0.012, floorLen*0.86, msctIdentity)
	}

	// Rear utility deck housing above twin rear wheels.
	rearDeckY := R * 1.72
	rearDeckW := W * 0.84
	rearDeckL := L * 0.32
	msctAddRoundedBox(b.paint, 0, rearDeckY, rearZ+R*0.18, rearDeckW, H*0.16, rearDeckL, H*0.032, msctIdentity)
	// Dual rear red taillights.
	for _, side := range []float64{-1, 1} {
		msctAddBox(b.taillight, side*rearDeckW*0.36, rearDeckY+H*0.01, rearZ+R*0.18-rearDeckL*0.505,
			W*0.11, H*0.065, L*0.024, msctIdentity)
	}

	// Comfortable wide saddle seat + small padded backrest.
	seatY := rearDeckY + H*0.15
	seatZ := rearZ + R*0.58
	msctAddRoundedBox(b.seat, 0, seatY, seatZ, W*0.44, H*0.10, L*0.26, H*0.03, msctIdentity)
	msctAddRoundedBox(b.seat, 0, seatY+H*0.14, seatZ-L*0.12, W*0.36, H*0.16, L*0.065, H*0.02, msctIdentity)
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.chrome,
			msctVec3{side * W * 0.11, seatY + H*0.02, seatZ - L*0.12},
			msctVec3{side * W * 0.11, seatY + H*0.12, seatZ - L*0.12},
			H*0.012, H*0.012, 8, 0, false, true, true, msctIdentity)
	}

	// Front leg fairing + steering column + fork + front fender.
	neckY := H * 0.68
	neckZ := frontZ - R*0.36
	msctAddRoundedBox(b.paint, 0, 0.5*(floorY+neckY), floorFrontZ+L*0.02, W*0.44, neckY-floorY, L*0.12, W*0.05, msctIdentity)
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.chrome,
			msctVec3{side * tireW * 0.78, R, frontZ},
			msctVec3{side * tireW * 0.58, neckY, neckZ},
			H*0.017, H*0.016, 10, 0, false, true, true, steerXF)
	}
	msctAddEllipsoid(b.paint, msctVec3{0, R * 1.46, frontZ + R*0.06},
		msctVec3{tireW * 0.85, R * 0.46, R * 1.00}, segs, 10, steerXF)

	// Handlebars, headlamp, mirrors, and front wire cargo basket (steered).
	barY := H * 0.78
	barZ := neckZ - L*0.02
	msctAddCylinder(b.chrome,
		msctVec3{0, neckY, neckZ},
		msctVec3{0, barY, barZ},
		W*0.036, W*0.032, 12, 0, false, true, true, steerXF)
	msctAddCylinder(b.chrome,
		msctVec3{-W * 0.46, barY, barZ},
		msctVec3{W * 0.46, barY, barZ},
		H*0.016, H*0.016, 10, 0, false, true, true, steerXF)
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.tire,
			msctVec3{side * W * 0.28, barY, barZ},
			msctVec3{side * W * 0.49, barY, barZ},
			H*0.023, H*0.022, 12, 0, false, true, true, steerXF)
		stalkH := H - barY - H*0.045
		msctAddRoundMirror(b, msctVec3{side * W * 0.22, barY + H*0.015, barZ}, side, stalkH, H*0.042, mirrorTilt, 12, steerXF)
	}
	// Headlamp.
	lampR := H * 0.056
	msctAddTorus(b.chrome, msctVec3{0, barY - H*0.04, barZ + L*0.08}, msctVec3{0, 0, 1}, lampR, lampR*0.18, segs, 8, steerXF)
	msctAddCylinder(b.light,
		msctVec3{0, barY - H*0.04, barZ + L*0.07},
		msctVec3{0, barY - H*0.04, barZ + L*0.09},
		lampR*0.90, lampR*0.85, segs, 0, false, false, true, steerXF)

	// Front tubular wire cargo basket mounted ahead of steering column.
	baskW := W * 0.46
	baskH := H * 0.22
	baskL := L * 0.16
	baskY := barY - H*0.18
	baskZ := barZ + L*0.16
	// Solid bottom tray + 2 horizontal wire loops + 6 vertical corner/side ribs.
	msctAddBox(b.chrome, 0, baskY-baskH*0.48, baskZ, baskW, H*0.014, baskL, steerXF)
	for _, frac := range []float64{0.0, 0.48} {
		ry := baskY + baskH*frac
		loop := []msctVec3{
			{-baskW * 0.5, ry, baskZ - baskL*0.5},
			{baskW * 0.5, ry, baskZ - baskL*0.5},
			{baskW * 0.5, ry, baskZ + baskL*0.5},
			{-baskW * 0.5, ry, baskZ + baskL*0.5},
			{-baskW * 0.5, ry, baskZ - baskL*0.5},
		}
		msctAddTubePath(b.chrome, loop, H*0.008, 6, false, false, steerXF)
	}
	for _, sx := range []float64{-0.5, 0, 0.5} {
		for _, sz := range []float64{-0.5, 0.5} {
			msctAddCylinder(b.chrome,
				msctVec3{sx * baskW, baskY - baskH*0.48, baskZ + sz*baskL},
				msctVec3{sx * baskW, baskY + baskH*0.48, baskZ + sz*baskL},
				H*0.007, H*0.007, 6, 0, false, true, true, steerXF)
		}
	}

	if cfg.cargoBox {
		boxH := H * 0.28
		msctAddCargoBox(b, msctVec3{0, rearDeckY + H*0.08 + boxH*0.5, rearZ - R*0.05},
			rearDeckW*0.84, boxH, L*0.24, segs)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Cyberpunk (matte-black & neon-cyan electric scooter with hubless rims)
// -----------------------------------------------------------------------------

func msctBuildCyberpunk(cfg msctNormalizedOpts, rng *msctRNG, b *msctBuckets) {
	L, W, H, R := cfg.length, cfg.width, cfg.height, cfg.wheelRadius
	segs := cfg.segments
	spokePhase := rng.Float64() * math.Pi * 2.0

	frontZ := L*0.5 - R*1.04
	rearZ := -L*0.5 + R*1.06
	steerXF := msctSteerXform(frontZ, cfg.steerAngle)

	tireW := math.Min(W*0.24, R*0.56)

	// Hubless glowing neon-cyan rim wheels (hollow center).
	msctAddWheel(b, msctVec3{0, R, frontZ}, R, tireW, segs, "cyberpunk", spokePhase, steerXF)
	msctAddWheel(b, msctVec3{0, R, rearZ}, R, tireW*1.12, segs, "cyberpunk", spokePhase+0.6, msctIdentity)

	// Sleek angular stealth chassis (lower battery spine + faceted wedge side aero-blades).
	spineY := R * 1.12
	spineLen := (frontZ - rearZ) * 0.72
	spineMidZ := 0.5 * (frontZ + rearZ)
	msctAddRoundedBox(b.paint, 0, spineY, spineMidZ, W*0.36, H*0.18, spineLen, H*0.025, msctIdentity)

	// Lofted angular wedge fairing sweeping from rear tail to aggressive front nose.
	noseRings := [][]msctVec3{
		// Rear tail tip.
		{
			{W * 0.14, R * 1.95, rearZ - R*0.28},
			{W * 0.22, R * 1.72, rearZ - R*0.18},
			{0, R * 1.62, rearZ - R*0.16},
			{-W * 0.22, R * 1.72, rearZ - R*0.18},
			{-W * 0.14, R * 1.95, rearZ - R*0.28},
			{0, R * 2.02, rearZ - R*0.26},
		},
		// Mid-rear haunch.
		{
			{W * 0.24, H * 0.62, rearZ + R*0.72},
			{W * 0.30, R * 1.28, rearZ + R*0.78},
			{0, R * 1.05, rearZ + R*0.80},
			{-W * 0.30, R * 1.28, rearZ + R*0.78},
			{-W * 0.24, H * 0.62, rearZ + R*0.72},
			{0, H * 0.68, rearZ + R*0.72},
		},
		// Mid waist.
		{
			{W * 0.20, H * 0.56, spineMidZ + L*0.08},
			{W * 0.26, R * 1.04, spineMidZ + L*0.10},
			{0, R * 0.92, spineMidZ + L*0.12},
			{-W * 0.26, R * 1.04, spineMidZ + L*0.10},
			{-W * 0.20, H * 0.56, spineMidZ + L*0.08},
			{0, H * 0.62, spineMidZ + L*0.08},
		},
		// Front aero nose cowling.
		{
			{W * 0.26, H * 0.80, frontZ - R*0.36},
			{W * 0.30, R * 1.56, frontZ - R*0.24},
			{0, R * 1.44, frontZ - R*0.08},
			{-W * 0.30, R * 1.56, frontZ - R*0.24},
			{-W * 0.26, H * 0.80, frontZ - R*0.36},
			{0, H * 0.88, frontZ - R*0.28},
		},
		// Sharp front visor tip.
		{
			{W * 0.14, H * 0.82, frontZ + R*0.18},
			{W * 0.16, R * 1.80, frontZ + R*0.28},
			{0, R * 1.72, frontZ + R*0.36},
			{-W * 0.16, R * 1.80, frontZ + R*0.28},
			{-W * 0.14, H * 0.82, frontZ + R*0.18},
			{0, H * 0.88, frontZ + R*0.22},
		},
	}
	msctAddLoft(b.paint, noseRings, true, true, true, msctIdentity)

	// Perimeter hubless wheel caliper arms (connect chassis to rim perimeter, keeping center open).
	for _, side := range []float64{-1, 1} {
		// Rear swingarm connecting to rear wheel inner perimeter.
		msctAddCylinder(b.chrome,
			msctVec3{side * W * 0.22, spineY, rearZ + R*1.12},
			msctVec3{side * tireW * 0.66, R * 1.32, rearZ + R*0.58},
			H*0.022, H*0.018, 8, 0, false, true, true, msctIdentity)
		// Front steered perimeter fork connecting down to front wheel upper-rear perimeter.
		msctAddCylinder(b.chrome,
			msctVec3{side * W * 0.18, H * 0.82, frontZ - R*0.32},
			msctVec3{side * tireW * 0.66, R * 1.45, frontZ - R*0.48},
			H*0.022, H*0.018, 8, 0, false, true, true, steerXF)
	}

	// Neon-cyan emissive fairing edge light strips & aggressive front visor headlamp.
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.light,
			msctVec3{side * W * 0.27, H * 0.62, rearZ + R*0.76},
			msctVec3{side * W * 0.29, H * 0.78, frontZ - R*0.28},
			H*0.010, H*0.010, 8, 0, false, true, true, msctIdentity)
		// Foot pegs.
		msctAddCylinder(b.chrome,
			msctVec3{side * W * 0.18, R * 0.92, spineMidZ},
			msctVec3{side * W * 0.34, R * 0.92, spineMidZ},
			H*0.016, H*0.014, 8, 0, false, true, true, msctIdentity)
	}
	// Front glowing neon-cyan visor light bar.
	msctAddBox(b.light, 0, H*0.81, frontZ+R*0.32, W*0.28, H*0.036, L*0.032, msctIdentity)

	// Sculpted floating stealth saddle seat.
	seatY := H * 0.68
	seatZ := spineMidZ - L*0.06
	msctAddRoundedBox(b.seat, 0, seatY, seatZ, W*0.32, H*0.075, L*0.30, H*0.024, msctIdentity)

	// Angular clip-on cyber handlebars + glowing HUD dash bar (steered).
	barY := H * 0.92
	barZ := frontZ - R*0.40
	msctAddRoundedBox(b.paint, 0, barY, barZ, W*0.24, H*0.048, L*0.08, H*0.012, steerXF)
	msctAddBox(b.light, 0, barY+H*0.030, barZ, W*0.18, H*0.012, L*0.042, steerXF)
	for _, side := range []float64{-1, 1} {
		msctAddCylinder(b.chrome,
			msctVec3{side * W * 0.10, barY, barZ},
			msctVec3{side * W * 0.46, barY - H*0.03, barZ - L*0.06},
			H*0.016, H*0.015, 8, 0, false, true, true, steerXF)
		msctAddCylinder(b.tire,
			msctVec3{side * W * 0.28, barY - H*0.015, barZ - L*0.03},
			msctVec3{side * W * 0.49, barY - H*0.034, barZ - L*0.066},
			H*0.022, H*0.021, 10, 0, false, true, true, steerXF)
		// Sleek aerodynamic winglets reaching top H.
		msctAddBox(b.paint, side*W*0.16, H-H*0.028, barZ+L*0.04, W*0.06, H*0.056, L*0.08, steerXF)
	}

	// Sharp rear red LED light bar.
	msctAddBox(b.taillight, 0, R*1.88, rearZ-R*0.28, W*0.26, H*0.034, L*0.026, msctIdentity)

	if cfg.cargoBox {
		boxH := H * 0.24
		msctAddCargoBox(b, msctVec3{0, R*2.02 + boxH*0.52, rearZ - R*0.14}, W*0.48, boxH, L*0.24, segs)
	}
}

// -----------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

func msctTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return msctNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func msctNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type msctRNG struct {
	state uint64
}

func msctNewRNG(seed int64) *msctRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msctRNG{state: s}
}

func (r *msctRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msctRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func msctCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msctCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msctCleanZero(v[0]), msctCleanZero(v[1]), msctCleanZero(v[2])}
}

func msctIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msctParseHexRGBLinear(raw string) ([3]float64, error) {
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
		msctSRGBToLinear(float64(r) / 255.0),
		msctSRGBToLinear(float64(g) / 255.0),
		msctSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msctSRGBToLinear(c float64) float64 {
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

func msctScooterWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshscooter-*.tmp")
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
