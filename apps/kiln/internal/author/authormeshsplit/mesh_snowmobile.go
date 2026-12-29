package authormeshsplit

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
	msnmDefaultPreset      = "sport"
	msnmDefaultLength      = 2.85
	msnmDefaultWidth       = 1.18
	msnmDefaultHeight      = 1.22
	msnmDefaultSkiLength   = 1.05
	msnmDefaultTrackLength = 1.65
	msnmDefaultSteerAngle  = 0.0
	msnmDefaultSegments    = 16
	msnmDefaultSeed        = int64(1)

	msnmMinSegments   = 8
	msnmMaxSegments   = 48
	msnmMaxSteerAngle = 35.0
)

// MeshSnowmobileOptions configures BuildMeshSnowmobile and WriteMeshSnowmobileGLB.
type MeshSnowmobileOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	SkiLength   float64
	TrackLength float64
	SteerAngle  float64
	Segments    int
	Seed        int64
	PaintColor  string
	TunnelColor string
	TrackColor  string
	SeatColor   string
	GlassColor  string
	LightColor  string
}

// DefaultMeshSnowmobileOptions returns the default procedural snowmobile generator options.
func DefaultMeshSnowmobileOptions() MeshSnowmobileOptions {
	return MeshSnowmobileOptions{
		Preset:      msnmDefaultPreset,
		Length:      msnmDefaultLength,
		Width:       msnmDefaultWidth,
		Height:      msnmDefaultHeight,
		SkiLength:   msnmDefaultSkiLength,
		TrackLength: msnmDefaultTrackLength,
		SteerAngle:  msnmDefaultSteerAngle,
		Segments:    msnmDefaultSegments,
		Seed:        msnmDefaultSeed,
	}
}

// MeshSnowmobileReport summarizes a BuildMeshSnowmobile or WriteMeshSnowmobileGLB run.
type MeshSnowmobileReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	SkiLength   float64    `json:"skiLength"`
	TrackLength float64    `json:"trackLength"`
	SteerAngle  float64    `json:"steerAngle"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msnmPalette struct {
	paintHex      string
	tunnelHex     string
	trackHex      string
	seatHex       string
	glassHex      string
	lightHex      string
	paintRough    float32
	paintMetal    float32
	tunnelRough   float32
	tunnelMetal   float32
	trackRough    float32
	trackMetal    float32
	seatRough     float32
	seatMetal     float32
	glassRough    float32
	glassMetal    float32
	glassAlpha    float32
	lightStrength float32
}

func msnmPaletteForPreset(preset string) msnmPalette {
	switch preset {
	case "sport":
		return msnmPalette{
			paintHex:      "#d62420",
			tunnelHex:     "#bfc7cf",
			trackHex:      "#1c1e22",
			seatHex:       "#25272b",
			glassHex:      "#18222e",
			lightHex:      "#e8f6ff",
			paintRough:    0.24,
			paintMetal:    0.18,
			tunnelRough:   0.30,
			tunnelMetal:   0.86,
			trackRough:    0.84,
			trackMetal:    0.04,
			seatRough:     0.72,
			seatMetal:     0.02,
			glassRough:    0.08,
			glassMetal:    0.12,
			glassAlpha:    0.58,
			lightStrength: 2.8,
		}
	case "rescue":
		return msnmPalette{
			paintHex:      "#e02424",
			tunnelHex:     "#e6eaee",
			trackHex:      "#1c1f24",
			seatHex:       "#22252a",
			glassHex:      "#a8c8dc",
			lightHex:      "#ff8814",
			paintRough:    0.28,
			paintMetal:    0.14,
			tunnelRough:   0.32,
			tunnelMetal:   0.64,
			trackRough:    0.86,
			trackMetal:    0.04,
			seatRough:     0.74,
			seatMetal:     0.02,
			glassRough:    0.06,
			glassMetal:    0.08,
			glassAlpha:    0.46,
			lightStrength: 3.0,
		}
	case "military":
		return msnmPalette{
			paintHex:      "#d6dce0",
			tunnelHex:     "#586159",
			trackHex:      "#1b1d1f",
			seatHex:       "#2c302c",
			glassHex:      "#202a2e",
			lightHex:      "#9ab878",
			paintRough:    0.72,
			paintMetal:    0.08,
			tunnelRough:   0.52,
			tunnelMetal:   0.68,
			trackRough:    0.88,
			trackMetal:    0.04,
			seatRough:     0.78,
			seatMetal:     0.02,
			glassRough:    0.14,
			glassMetal:    0.10,
			glassAlpha:    0.62,
			lightStrength: 1.2,
		}
	case "vintage":
		return msnmPalette{
			paintHex:      "#e6b422",
			tunnelHex:     "#d8dee4",
			trackHex:      "#1e1e20",
			seatHex:       "#22201e",
			glassHex:      "#bfd4e0",
			lightHex:      "#ffd980",
			paintRough:    0.34,
			paintMetal:    0.16,
			tunnelRough:   0.18,
			tunnelMetal:   0.92,
			trackRough:    0.84,
			trackMetal:    0.05,
			seatRough:     0.66,
			seatMetal:     0.02,
			glassRough:    0.08,
			glassMetal:    0.08,
			glassAlpha:    0.48,
			lightStrength: 2.2,
		}
	case "scifi":
		return msnmPalette{
			paintHex:      "#425264",
			tunnelHex:     "#8c9aa8",
			trackHex:      "#182028",
			seatHex:       "#232a32",
			glassHex:      "#0d2030",
			lightHex:      "#1ee6ff",
			paintRough:    0.32,
			paintMetal:    0.68,
			tunnelRough:   0.26,
			tunnelMetal:   0.88,
			trackRough:    0.62,
			trackMetal:    0.34,
			seatRough:     0.64,
			seatMetal:     0.08,
			glassRough:    0.05,
			glassMetal:    0.20,
			glassAlpha:    0.55,
			lightStrength: 3.4,
		}
	default:
		return msnmPaletteForPreset("sport")
	}
}

type msnmNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	skiLength   float64
	trackLength float64
	steerAngle  float64
	segments    int
	seed        int64
	paintColor  [3]float64
	tunnelColor [3]float64
	trackColor  [3]float64
	seatColor   [3]float64
	glassColor  [3]float64
	lightColor  [3]float64
	palette     msnmPalette
}

func msnmNormalizeOptions(opts MeshSnowmobileOptions) (msnmNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msnmDefaultPreset
	}
	switch preset {
	case "sport", "rescue", "military", "vintage", "scifi":
	default:
		return msnmNormalizedOpts{}, fmt.Errorf("gen mesh snowmobile: unsupported preset %q (want sport, rescue, military, vintage, or scifi)", opts.Preset)
	}

	if !msnmIsFinite(opts.Length) || opts.Length <= 0 {
		return msnmNormalizedOpts{}, fmt.Errorf("gen mesh snowmobile: length must be finite and > 0, got %v", opts.Length)
	}
	if !msnmIsFinite(opts.Width) || opts.Width <= 0 {
		return msnmNormalizedOpts{}, fmt.Errorf("gen mesh snowmobile: width must be finite and > 0, got %v", opts.Width)
	}
	if !msnmIsFinite(opts.Height) || opts.Height <= 0 {
		return msnmNormalizedOpts{}, fmt.Errorf("gen mesh snowmobile: height must be finite and > 0, got %v", opts.Height)
	}
	if !msnmIsFinite(opts.SkiLength) || opts.SkiLength <= 0 {
		return msnmNormalizedOpts{}, fmt.Errorf("gen mesh snowmobile: ski-length must be finite and > 0, got %v", opts.SkiLength)
	}
	if !msnmIsFinite(opts.TrackLength) || opts.TrackLength <= 0 {
		return msnmNormalizedOpts{}, fmt.Errorf("gen mesh snowmobile: track-length must be finite and > 0, got %v", opts.TrackLength)
	}
	if !msnmIsFinite(opts.SteerAngle) || opts.SteerAngle < -msnmMaxSteerAngle || opts.SteerAngle > msnmMaxSteerAngle {
		return msnmNormalizedOpts{}, fmt.Errorf("gen mesh snowmobile: steer-angle must be in [-%.0f, %.0f], got %v", msnmMaxSteerAngle, msnmMaxSteerAngle, opts.SteerAngle)
	}
	if opts.Segments < msnmMinSegments || opts.Segments > msnmMaxSegments {
		return msnmNormalizedOpts{}, fmt.Errorf("gen mesh snowmobile: segments must be in [%d, %d], got %d", msnmMinSegments, msnmMaxSegments, opts.Segments)
	}

	pal := msnmPaletteForPreset(preset)
	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		c := strings.TrimSpace(raw)
		if c == "" {
			c = fallback
		}
		rgb, err := msnmParseHexRGBLinear(c)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	paintColor, err := parseColor(opts.PaintColor, pal.paintHex, "paint-color")
	if err != nil {
		return msnmNormalizedOpts{}, err
	}
	tunnelColor, err := parseColor(opts.TunnelColor, pal.tunnelHex, "tunnel-color")
	if err != nil {
		return msnmNormalizedOpts{}, err
	}
	trackColor, err := parseColor(opts.TrackColor, pal.trackHex, "track-color")
	if err != nil {
		return msnmNormalizedOpts{}, err
	}
	seatColor, err := parseColor(opts.SeatColor, pal.seatHex, "seat-color")
	if err != nil {
		return msnmNormalizedOpts{}, err
	}
	glassColor, err := parseColor(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return msnmNormalizedOpts{}, err
	}
	lightColor, err := parseColor(opts.LightColor, pal.lightHex, "light-color")
	if err != nil {
		return msnmNormalizedOpts{}, err
	}

	return msnmNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		skiLength:   opts.SkiLength,
		trackLength: opts.TrackLength,
		steerAngle:  opts.SteerAngle,
		segments:    opts.Segments,
		seed:        opts.Seed,
		paintColor:  paintColor,
		tunnelColor: tunnelColor,
		trackColor:  trackColor,
		seatColor:   seatColor,
		glassColor:  glassColor,
		lightColor:  lightColor,
		palette:     pal,
	}, nil
}

type msnmMeshSet struct {
	paint  *msnmSubmesh
	tunnel *msnmSubmesh
	track  *msnmSubmesh
	seat   *msnmSubmesh
	glass  *msnmSubmesh
	light  *msnmSubmesh
}

// BuildMeshSnowmobile constructs a deterministic procedural snowmobile or polar hover-sled model.
func BuildMeshSnowmobile(opts MeshSnowmobileOptions) (*scenemodel.Built, MeshSnowmobileReport, error) {
	cfg, err := msnmNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSnowmobileReport{}, err
	}

	ms := msnmMeshSet{
		paint:  &msnmSubmesh{},
		tunnel: &msnmSubmesh{},
		track:  &msnmSubmesh{},
		seat:   &msnmSubmesh{},
		glass:  &msnmSubmesh{},
		light:  &msnmSubmesh{},
	}
	rng := msnmNewRNG(cfg.seed)

	switch cfg.preset {
	case "sport":
		msnmBuildSport(cfg, rng, ms)
	case "rescue":
		msnmBuildRescue(cfg, rng, ms)
	case "military":
		msnmBuildMilitary(cfg, rng, ms)
	case "vintage":
		msnmBuildVintage(cfg, rng, ms)
	case "scifi":
		msnmBuildScifi(cfg, rng, ms)
	}

	pal := cfg.palette
	specs := []struct {
		mesh *msnmSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: ms.paint,
			mat: scenemodel.Material{
				Name:        "snowmobile_paint",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.paintColor[0]),
					Y: float32(cfg.paintColor[1]),
					Z: float32(cfg.paintColor[2]),
					W: 1.0,
				},
				Roughness: pal.paintRough,
				Metallic:  pal.paintMetal,
			},
		},
		{
			mesh: ms.tunnel,
			mat: scenemodel.Material{
				Name: "snowmobile_tunnel",
				BaseColor: math3d.Vec4{
					X: float32(cfg.tunnelColor[0]),
					Y: float32(cfg.tunnelColor[1]),
					Z: float32(cfg.tunnelColor[2]),
					W: 1.0,
				},
				Roughness: pal.tunnelRough,
				Metallic:  pal.tunnelMetal,
			},
		},
		{
			mesh: ms.track,
			mat: scenemodel.Material{
				Name: "snowmobile_track",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trackColor[0]),
					Y: float32(cfg.trackColor[1]),
					Z: float32(cfg.trackColor[2]),
					W: 1.0,
				},
				Roughness: pal.trackRough,
				Metallic:  pal.trackMetal,
			},
		},
		{
			mesh: ms.seat,
			mat: scenemodel.Material{
				Name: "snowmobile_seat",
				BaseColor: math3d.Vec4{
					X: float32(cfg.seatColor[0]),
					Y: float32(cfg.seatColor[1]),
					Z: float32(cfg.seatColor[2]),
					W: 1.0,
				},
				Roughness: pal.seatRough,
				Metallic:  pal.seatMetal,
			},
		},
		{
			mesh: ms.glass,
			mat: scenemodel.Material{
				Name: "snowmobile_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: pal.glassAlpha,
				},
				Roughness: pal.glassRough,
				Metallic:  pal.glassMetal,
				AlphaMode: render3d.AlphaBlend,
			},
		},
		{
			mesh: ms.light,
			mat: scenemodel.Material{
				Name: "snowmobile_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * pal.lightStrength,
					Y: float32(cfg.lightColor[1]) * pal.lightStrength,
					Z: float32(cfg.lightColor[2]) * pal.lightStrength,
				},
				Roughness: 0.14,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   sp.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("snowmobile")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSnowmobileReport{}, fmt.Errorf("gen mesh snowmobile: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"snowmobile": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "snowmobile",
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

	rep := MeshSnowmobileReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		SkiLength:   cfg.skiLength,
		TrackLength: cfg.trackLength,
		SteerAngle:  cfg.steerAngle,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   msnmCleanVec3(bMin),
		BoundsMax:   msnmCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSnowmobileGLB generates a procedural snowmobile GLB and writes it atomically to outPath.
func WriteMeshSnowmobileGLB(outPath string, opts MeshSnowmobileOptions) (MeshSnowmobileReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSnowmobileReport{}, errors.New("gen mesh snowmobile: output path is required")
	}

	built, rep, err := BuildMeshSnowmobile(opts)
	if err != nil {
		return MeshSnowmobileReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSnowmobileReport{}, fmt.Errorf("gen mesh snowmobile: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSnowmobileReport{}, fmt.Errorf("gen mesh snowmobile: mkdir: %w", err)
	}
	if err := msnmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSnowmobileReport{}, fmt.Errorf("gen mesh snowmobile: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Geometry Primitives ---

type msnmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msnmSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msnmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msnmSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msnmSubmesh) AddQuad(a, b, c, d msnmVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := msnmTriNormal(a, b, c)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type msnmVec3 struct {
	x, y, z float64
}

func msnmAdd(a, b msnmVec3) msnmVec3 { return msnmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func msnmSub(a, b msnmVec3) msnmVec3 { return msnmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func msnmScale(a msnmVec3, s float64) msnmVec3 { return msnmVec3{a.x * s, a.y * s, a.z * s} }

func msnmCross(a, b msnmVec3) msnmVec3 {
	return msnmVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func msnmUnit(a msnmVec3) msnmVec3 {
	nx, ny, nz := msnmNormalize3(a.x, a.y, a.z)
	return msnmVec3{nx, ny, nz}
}

func msnmTriNormal(a, b, c msnmVec3) (float64, float64, float64) {
	e1 := msnmSub(b, a)
	e2 := msnmSub(c, a)
	cr := msnmCross(e1, e2)
	return msnmNormalize3(cr.x, cr.y, cr.z)
}

func msnmOrthoBasis(axis msnmVec3) (msnmVec3, msnmVec3, msnmVec3) {
	w := msnmUnit(axis)
	ref := msnmVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = msnmVec3{1, 0, 0}
	}
	u := msnmUnit(msnmCross(ref, w))
	v := msnmUnit(msnmCross(w, u))
	return u, v, w
}

func msnmRotateY(p, pivot msnmVec3, rad float64) msnmVec3 {
	if math.Abs(rad) < 1e-12 {
		return p
	}
	dx := p.x - pivot.x
	dz := p.z - pivot.z
	c, s := math.Cos(rad), math.Sin(rad)
	return msnmVec3{
		x: pivot.x + dx*c + dz*s,
		y: p.y,
		z: pivot.z - dx*s + dz*c,
	}
}

func msnmAddBox(m *msnmSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.AddQuad(msnmVec3{x0, y0, z1}, msnmVec3{x1, y0, z1}, msnmVec3{x1, y1, z1}, msnmVec3{x0, y1, z1}, 0, 0, 1, 1)
	// -Z back
	m.AddQuad(msnmVec3{x1, y0, z0}, msnmVec3{x0, y0, z0}, msnmVec3{x0, y1, z0}, msnmVec3{x1, y1, z0}, 0, 0, 1, 1)
	// +X right
	m.AddQuad(msnmVec3{x1, y0, z1}, msnmVec3{x1, y0, z0}, msnmVec3{x1, y1, z0}, msnmVec3{x1, y1, z1}, 0, 0, 1, 1)
	// -X left
	m.AddQuad(msnmVec3{x0, y0, z0}, msnmVec3{x0, y0, z1}, msnmVec3{x0, y1, z1}, msnmVec3{x0, y1, z0}, 0, 0, 1, 1)
	// +Y top
	m.AddQuad(msnmVec3{x0, y1, z1}, msnmVec3{x1, y1, z1}, msnmVec3{x1, y1, z0}, msnmVec3{x0, y1, z0}, 0, 0, 1, 1)
	// -Y bottom
	m.AddQuad(msnmVec3{x0, y0, z0}, msnmVec3{x1, y0, z0}, msnmVec3{x1, y0, z1}, msnmVec3{x0, y0, z1}, 0, 0, 1, 1)
}

func msnmAddOrientedBox(m *msnmSubmesh, center, xAxis, yAxis, zAxis msnmVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx := msnmScale(msnmUnit(xAxis), sx*0.5)
	hy := msnmScale(msnmUnit(yAxis), sy*0.5)
	hz := msnmScale(msnmUnit(zAxis), sz*0.5)

	pt := func(ix, iy, iz float64) msnmVec3 {
		return msnmAdd(center, msnmAdd(msnmScale(hx, ix), msnmAdd(msnmScale(hy, iy), msnmScale(hz, iz))))
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	m.AddQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.AddQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.AddQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.AddQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.AddQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.AddQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

func msnmAddCylinder(m *msnmSubmesh, p0, p1 msnmVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := msnmSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := msnmOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base msnmVec3, rad, angle float64) msnmVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return msnmAdd(base, msnmAdd(msnmScale(uAxis, rad*c), msnmScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) msnmVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := msnmAdd(msnmScale(uAxis, c), msnmScale(vAxis, s))
		return msnmUnit(msnmAdd(msnmScale(radDir, nr), msnmScale(wAxis, nw)))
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

	if capStart && r0 > 1e-6 {
		nStart := msnmScale(wAxis, -1)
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

	if capEnd && r1 > 1e-6 {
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

// msnmLoftSection defines an octagonal cross-section ring in the XY plane at a given Z coordinate.
// Points are ordered CCW around +Z (starting from +X bottom-right corner) so lofting from smaller Z
// to larger Z produces outward-facing triangles.
type msnmLoftSection struct {
	z     float64
	yBot  float64
	yMid  float64
	yTop  float64
	wBot  float64 // half-width at yBot
	wMid  float64 // half-width at yMid
	wTop  float64 // half-width at yTop
	crown float64 // extra center ridge height above yTop
}

func (s msnmLoftSection) ring() []msnmVec3 {
	return []msnmVec3{
		{s.wBot, s.yBot, s.z},      // 0: bottom-right
		{s.wMid, s.yMid, s.z},      // 1: mid-right
		{s.wTop, s.yTop, s.z},      // 2: top-right
		{0, s.yTop + s.crown, s.z}, // 3: top-center ridge
		{-s.wTop, s.yTop, s.z},     // 4: top-left
		{-s.wMid, s.yMid, s.z},     // 5: mid-left
		{-s.wBot, s.yBot, s.z},     // 6: bottom-left
		{0, s.yBot, s.z},           // 7: bottom-center
	}
}

func msnmAddLoftedSections(m *msnmSubmesh, secs []msnmLoftSection, capRear, capFront bool) {
	if len(secs) < 2 {
		return
	}
	rings := make([][]msnmVec3, len(secs))
	for i, s := range secs {
		rings[i] = s.ring()
	}
	n := len(rings[0])

	for i := 0; i < len(secs)-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		v0 := float64(i) / float64(len(secs)-1)
		v1 := float64(i+1) / float64(len(secs)-1)
		for k := 0; k < n; k++ {
			kn := (k + 1) % n
			u0 := float64(k) / float64(n)
			u1 := float64(k+1) / float64(n)
			m.AddQuad(r0[k], r0[kn], r1[kn], r1[k], u0, v0, u1, v1)
		}
	}

	if capRear {
		r := rings[0]
		var cx, cy float64
		for _, p := range r {
			cx += p.x
			cy += p.y
		}
		cx /= float64(n)
		cy /= float64(n)
		center := m.AddVertex(cx, cy, r[0].z, 0, 0, -1, 0.5, 0.5)
		idx := make([]uint32, n)
		for k, p := range r {
			idx[k] = m.AddVertex(p.x, p.y, p.z, 0, 0, -1, 0.5+p.x, 0.5+p.y)
		}
		for k := 0; k < n; k++ {
			kn := (k + 1) % n
			m.AddTri(center, idx[kn], idx[k])
		}
	}

	if capFront {
		r := rings[len(rings)-1]
		var cx, cy float64
		for _, p := range r {
			cx += p.x
			cy += p.y
		}
		cx /= float64(n)
		cy /= float64(n)
		center := m.AddVertex(cx, cy, r[0].z, 0, 0, 1, 0.5, 0.5)
		idx := make([]uint32, n)
		for k, p := range r {
			idx[k] = m.AddVertex(p.x, p.y, p.z, 0, 0, 1, 0.5+p.x, 0.5+p.y)
		}
		for k := 0; k < n; k++ {
			kn := (k + 1) % n
			m.AddTri(center, idx[k], idx[kn])
		}
	}
}

// msnmAddCurvedWindscreen builds a solid double-sided curved windscreen with thickness
// spanning from baseZ/baseY upward and slightly rearward to topZ/topY.
func msnmAddCurvedWindscreen(m *msnmSubmesh, baseZ, topZ, baseY, topY, halfWBot, halfWTop, bowDepth, thick float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	rows := 4
	cols := segs

	evalPt := func(u, v, offset float64) msnmVec3 {
		// u in [-1, 1] across width, v in [0, 1] from bottom to top.
		hw := halfWBot + (halfWTop-halfWBot)*v
		x := u * hw
		arch := math.Cos(u * math.Pi * 0.5)
		z := baseZ + (topZ-baseZ)*v + bowDepth*arch*(1.0-0.25*v) + offset
		y := baseY + (topY-baseY)*v - 0.04*halfWBot*(1.0-arch)*(1.0-0.3*v)
		return msnmVec3{x, y, z}
	}

	// Front outer surface (+Z facing).
	for r := 0; r < rows; r++ {
		v0 := float64(r) / float64(rows)
		v1 := float64(r+1) / float64(rows)
		for c := 0; c < cols; c++ {
			u0 := -1.0 + 2.0*float64(c)/float64(cols)
			u1 := -1.0 + 2.0*float64(c+1)/float64(cols)
			a := evalPt(u0, v0, thick*0.5)
			b := evalPt(u1, v0, thick*0.5)
			cc := evalPt(u1, v1, thick*0.5)
			d := evalPt(u0, v1, thick*0.5)
			m.AddQuad(a, b, cc, d, float64(c)/float64(cols), v0, float64(c+1)/float64(cols), v1)

			// Back inner surface (-Z facing).
			ab := evalPt(u0, v0, -thick*0.5)
			bb := evalPt(u1, v0, -thick*0.5)
			cb := evalPt(u1, v1, -thick*0.5)
			db := evalPt(u0, v1, -thick*0.5)
			m.AddQuad(bb, ab, db, cb, float64(c)/float64(cols), v0, float64(c+1)/float64(cols), v1)
		}
	}

	// Top edge cap.
	for c := 0; c < cols; c++ {
		u0 := -1.0 + 2.0*float64(c)/float64(cols)
		u1 := -1.0 + 2.0*float64(c+1)/float64(cols)
		f0 := evalPt(u0, 1, thick*0.5)
		f1 := evalPt(u1, 1, thick*0.5)
		b1 := evalPt(u1, 1, -thick*0.5)
		b0 := evalPt(u0, 1, -thick*0.5)
		m.AddQuad(f0, f1, b1, b0, 0, 0, 1, 1)
	}
	// Left & right edge caps.
	for r := 0; r < rows; r++ {
		v0 := float64(r) / float64(rows)
		v1 := float64(r+1) / float64(rows)
		// Right edge (u = +1).
		rf0 := evalPt(1, v0, thick*0.5)
		rb0 := evalPt(1, v0, -thick*0.5)
		rb1 := evalPt(1, v1, -thick*0.5)
		rf1 := evalPt(1, v1, thick*0.5)
		m.AddQuad(rf0, rb0, rb1, rf1, 0, v0, 1, v1)
		// Left edge (u = -1).
		lb0 := evalPt(-1, v0, -thick*0.5)
		lf0 := evalPt(-1, v0, thick*0.5)
		lf1 := evalPt(-1, v1, thick*0.5)
		lb1 := evalPt(-1, v1, -thick*0.5)
		m.AddQuad(lb0, lf0, lf1, lb1, 0, v0, 1, v1)
	}
}

// --- Shared Snowmobile Sub-Assemblies ---

// msnmAddTrackAssembly builds the rear rubber caterpillar drive track with cleats/lugs,
// internal slide rails, bogie/idler wheels, front drive sprockets, and rear suspension shocks.
func msnmAddTrackAssembly(ms msnmMeshSet, zRear, zFront, trackH, trackW float64, segs int, rng *msnmRNG) {
	if zFront <= zRear+0.1 || trackH <= 0.05 || trackW <= 0.05 {
		return
	}
	beltT := 0.026
	lugH := 0.022
	lugW := trackW * 0.94
	rad := (trackH - beltT) * 0.5
	if rad < 0.06 {
		rad = 0.06
	}
	yCenter := lugH + beltT*0.5 + rad
	zA := zRear + rad + lugH
	zB := zFront - rad - lugH
	if zB < zA+0.05 {
		mid := 0.5 * (zRear + zFront)
		zA = mid - 0.05
		zB = mid + 0.05
	}

	// Build closed stadium loop path in YZ plane (bottom run rests at y = lugH so lug tips hit y = 0).
	arcSegs := segs / 2
	if arcSegs < 4 {
		arcSegs = 4
	}
	type loopPt struct {
		y, z   float64
		ny, nz float64 // outward normal in YZ
	}
	pts := make([]loopPt, 0, arcSegs*2+4)
	// Front semicircle: angle from -pi/2 (bottom) to +pi/2 (top).
	for i := 0; i <= arcSegs; i++ {
		a := -math.Pi*0.5 + math.Pi*float64(i)/float64(arcSegs)
		pts = append(pts, loopPt{
			y:  yCenter + rad*math.Sin(a),
			z:  zB + rad*math.Cos(a),
			ny: math.Sin(a),
			nz: math.Cos(a),
		})
	}
	// Rear semicircle: angle from +pi/2 (top) to +3*pi/2 (bottom).
	for i := 0; i <= arcSegs; i++ {
		a := math.Pi*0.5 + math.Pi*float64(i)/float64(arcSegs)
		pts = append(pts, loopPt{
			y:  yCenter + rad*math.Sin(a),
			z:  zA + rad*math.Cos(a),
			ny: math.Sin(a),
			nz: math.Cos(a),
		})
	}

	hw := trackW * 0.5
	for i := 0; i < len(pts); i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%len(pts)]
		o0L := msnmVec3{-hw, p0.y + p0.ny*beltT*0.5, p0.z + p0.nz*beltT*0.5}
		o0R := msnmVec3{hw, p0.y + p0.ny*beltT*0.5, p0.z + p0.nz*beltT*0.5}
		o1L := msnmVec3{-hw, p1.y + p1.ny*beltT*0.5, p1.z + p1.nz*beltT*0.5}
		o1R := msnmVec3{hw, p1.y + p1.ny*beltT*0.5, p1.z + p1.nz*beltT*0.5}

		i0L := msnmVec3{-hw, p0.y - p0.ny*beltT*0.5, p0.z - p0.nz*beltT*0.5}
		i0R := msnmVec3{hw, p0.y - p0.ny*beltT*0.5, p0.z - p0.nz*beltT*0.5}
		i1L := msnmVec3{-hw, p1.y - p1.ny*beltT*0.5, p1.z - p1.nz*beltT*0.5}
		i1R := msnmVec3{hw, p1.y - p1.ny*beltT*0.5, p1.z - p1.nz*beltT*0.5}

		u0 := float64(i) / float64(len(pts))
		u1 := float64(i+1) / float64(len(pts))
		// Outer belt face.
		ms.track.AddQuad(o0L, o0R, o1R, o1L, 0, u0, 1, u1)
		// Inner belt face.
		ms.track.AddQuad(i0R, i0L, i1L, i1R, 0, u0, 1, u1)
		// Right side edge (+X).
		ms.track.AddQuad(o0R, i0R, i1R, o1R, 1, u0, 0, u1)
		// Left side edge (-X).
		ms.track.AddQuad(i0L, o0L, o1L, i1L, 1, u0, 0, u1)
	}

	// Traction lugs/cleats along bottom and top straight runs (bottom lugs grounded at Y = 0).
	runLen := zB - zA
	lugCount := int(math.Round(runLen / 0.11))
	if lugCount < 6 {
		lugCount = 6
	}
	lugPhase := (rng.Float64() - 0.5) * 0.015
	for i := 0; i < lugCount; i++ {
		t := (float64(i) + 0.5) / float64(lugCount)
		z := zA + t*runLen + lugPhase
		if z < zA+0.02 {
			z = zA + 0.02
		}
		if z > zB-0.02 {
			z = zB - 0.02
		}
		// Bottom ground-contact cleat touching Y = 0.
		msnmAddBox(ms.track, 0, lugH*0.5, z, lugW, lugH, 0.028)
		// Top cleat.
		msnmAddBox(ms.track, 0, yCenter+rad+beltT*0.5+lugH*0.5, z, lugW, lugH, 0.028)
	}

	// Internal aluminum slide rails + bogie/idler wheels + drive axle.
	railY := lugH + beltT + 0.045
	wheelSegs := segs
	if wheelSegs > 16 {
		wheelSegs = 16
	}
	for _, sx := range []float64{-trackW * 0.34, trackW * 0.34} {
		msnmAddBox(ms.tunnel, sx, railY, 0.5*(zA+zB), 0.032, 0.048, runLen*0.92)
	}
	// Front drive sprocket axle and rear idler axle.
	for _, zAx := range []float64{zA, zB} {
		msnmAddCylinder(ms.tunnel, msnmVec3{-hw * 0.96, yCenter, zAx}, msnmVec3{hw * 0.96, yCenter, zAx}, 0.024, 0.024, wheelSegs, true, true)
		for _, sx := range []float64{-trackW * 0.34, 0, trackW * 0.34} {
			msnmAddCylinder(ms.track, msnmVec3{sx - 0.022, yCenter, zAx}, msnmVec3{sx + 0.022, yCenter, zAx}, rad*0.86, rad*0.86, wheelSegs, true, true)
			msnmAddCylinder(ms.tunnel, msnmVec3{sx - 0.025, yCenter, zAx}, msnmVec3{sx + 0.025, yCenter, zAx}, rad*0.42, rad*0.42, wheelSegs, true, true)
		}
	}
	// Intermediate lower bogie wheels.
	for _, frac := range []float64{0.25, 0.55, 0.80} {
		zb := zA + runLen*frac
		yb := lugH + beltT + 0.068
		for _, sx := range []float64{-trackW * 0.38, trackW * 0.38} {
			msnmAddCylinder(ms.track, msnmVec3{sx - 0.016, yb, zb}, msnmVec3{sx + 0.016, yb, zb}, 0.062, 0.062, wheelSegs, true, true)
			msnmAddCylinder(ms.tunnel, msnmVec3{sx - 0.019, yb, zb}, msnmVec3{sx + 0.019, yb, zb}, 0.028, 0.028, wheelSegs, true, true)
		}
	}
	// Rear suspension diagonal shock struts inside track tunnel.
	for _, sx := range []float64{-trackW * 0.24, trackW * 0.24} {
		msnmAddCylinder(ms.tunnel, msnmVec3{sx, railY + 0.02, zA + runLen*0.30}, msnmVec3{sx, yCenter + rad*0.65, zA + runLen*0.62}, 0.018, 0.018, 8, true, true)
		msnmAddCylinder(ms.tunnel, msnmVec3{sx, railY + 0.02, zA + runLen*0.72}, msnmVec3{sx, yCenter + rad*0.65, zA + runLen*0.44}, 0.016, 0.016, 8, true, true)
	}
}

// msnmAddTunnelAndFootboards builds the brushed aluminum inverted-U track tunnel,
// flared running boards/footrests, rear bumper loop, and rear rubber snowflap.
func msnmAddTunnelAndFootboards(ms msnmMeshSet, zRear, zFront, yDeck, trackW, chassisW float64, segs int, chromeBumper bool) {
	tunW := trackW + 0.06
	tunLen := zFront - zRear
	zMid := 0.5 * (zRear + zFront)
	wallH := 0.14
	wallT := 0.022

	// Top deck of aluminum tunnel.
	msnmAddBox(ms.tunnel, 0, yDeck, zMid, tunW, wallT, tunLen)
	// Side skirts of tunnel.
	for _, side := range []float64{-1, 1} {
		msnmAddBox(ms.tunnel, side*(tunW*0.5-wallT*0.5), yDeck-wallH*0.5, zMid, wallT, wallH, tunLen)
		// Flared serrated running board / footrest along lower tunnel edge.
		boardW := (chassisW - tunW) * 0.45
		if boardW < 0.09 {
			boardW = 0.09
		}
		boardLen := tunLen * 0.72
		boardZ := zRear + tunLen*0.18 + boardLen*0.5
		boardX := side * (tunW*0.5 + boardW*0.5)
		msnmAddBox(ms.tunnel, boardX, yDeck-wallH+0.015, boardZ, boardW, 0.020, boardLen)
		// Rolled outer edge rail on running board.
		msnmAddCylinder(ms.tunnel,
			msnmVec3{side * (tunW*0.5 + boardW), yDeck - wallH + 0.022, boardZ - boardLen*0.5},
			msnmVec3{side * (tunW*0.5 + boardW), yDeck - wallH + 0.022, boardZ + boardLen*0.5},
			0.014, 0.014, 8, true, true)
	}

	// Rear grab bumper loop.
	bumperR := 0.016
	if chromeBumper {
		bumperR = 0.021
	}
	zBump := zRear - 0.055
	msnmAddCylinder(ms.tunnel, msnmVec3{-tunW * 0.46, yDeck + 0.01, zBump}, msnmVec3{tunW * 0.46, yDeck + 0.01, zBump}, bumperR, bumperR, 10, true, true)
	for _, side := range []float64{-1, 1} {
		msnmAddCylinder(ms.tunnel,
			msnmVec3{side * tunW * 0.46, yDeck + 0.01, zBump},
			msnmVec3{side * tunW * 0.46, yDeck + 0.01, zRear + 0.14},
			bumperR, bumperR, 8, true, true)
	}

	// Angled rubber snowflap hanging from rear tunnel lip.
	flapH := yDeck * 0.72
	if flapH > 0.34 {
		flapH = 0.34
	}
	flapCenter := msnmVec3{0, yDeck - flapH*0.5 - 0.01, zRear - 0.04}
	zAx := msnmUnit(msnmVec3{0, 0.24, 1})
	yAx := msnmUnit(msnmVec3{0, 1, -0.24})
	msnmAddOrientedBox(ms.track, flapCenter, msnmVec3{1, 0, 0}, yAx, zAx, tunW*0.92, flapH, 0.016)
}

// msnmAddFrontSkisAndSuspension builds twin upturned front steering skis (grounded at Y = 0),
// steering spindles, A-arm suspension struts, and coil-over shock absorbers.
func msnmAddFrontSkisAndSuspension(ms msnmMeshSet, zSpindle, skiStanceHalf, skiLen, chassisHalfW, bulkheadY, steerRad float64, segs int, scifi bool) {
	skiW := 0.155
	if scifi {
		skiW = 0.19
	}
	skiT := 0.024
	keelH := 0.016
	curveSegs := segs / 2
	if curveSegs < 5 {
		curveSegs = 5
	}

	for _, side := range []float64{-1, 1} {
		sx := side * skiStanceHalf
		pivot := msnmVec3{sx, 0, zSpindle}

		rot := func(p msnmVec3) msnmVec3 {
			return msnmRotateY(p, pivot, steerRad)
		}

		// Build ski blade profile from tail (z0) to upturned tip (z1).
		zTail := zSpindle - skiLen*0.36
		zCurveStart := zSpindle + skiLen*0.32
		zTip := zSpindle + skiLen*0.64
		tipLift := skiLen * 0.21

		type skiPt struct {
			y, z float64
			w    float64
		}
		pts := make([]skiPt, 0, curveSegs+3)
		pts = append(pts,
			skiPt{y: keelH + 0.012, z: zTail, w: skiW * 0.88},
			skiPt{y: keelH, z: zTail + 0.06, w: skiW},
			skiPt{y: keelH, z: zCurveStart, w: skiW},
		)
		for i := 1; i <= curveSegs; i++ {
			t := float64(i) / float64(curveSegs)
			z := zCurveStart + (zTip-zCurveStart)*t
			y := keelH + tipLift*t*t
			w := skiW * (1.0 - 0.36*t*t)
			pts = append(pts, skiPt{y: y, z: z, w: w})
		}

		bladeMesh := ms.track
		if scifi {
			bladeMesh = ms.paint
		}

		for i := 0; i < len(pts)-1; i++ {
			p0, p1 := pts[i], pts[i+1]
			dz := p1.z - p0.z
			dy := p1.y - p0.y
			l := math.Hypot(dy, dz)
			if l < 1e-8 {
				continue
			}
			// Normal perpendicular to blade top in YZ plane (pointing up/back).
			ny := dz / l
			nz := -dy / l

			b0L := rot(msnmVec3{sx - p0.w*0.5, p0.y, p0.z})
			b0R := rot(msnmVec3{sx + p0.w*0.5, p0.y, p0.z})
			b1L := rot(msnmVec3{sx - p1.w*0.5, p1.y, p1.z})
			b1R := rot(msnmVec3{sx + p1.w*0.5, p1.y, p1.z})

			t0L := rot(msnmVec3{sx - p0.w*0.5, p0.y + ny*skiT, p0.z + nz*skiT})
			t0R := rot(msnmVec3{sx + p0.w*0.5, p0.y + ny*skiT, p0.z + nz*skiT})
			t1L := rot(msnmVec3{sx - p1.w*0.5, p1.y + ny*skiT, p1.z + nz*skiT})
			t1R := rot(msnmVec3{sx + p1.w*0.5, p1.y + ny*skiT, p1.z + nz*skiT})

			v0 := float64(i) / float64(len(pts)-1)
			v1 := float64(i+1) / float64(len(pts)-1)

			// Top surface (+Y).
			bladeMesh.AddQuad(t0L, t1L, t1R, t0R, 0, v0, 1, v1)
			// Bottom surface (-Y).
			bladeMesh.AddQuad(b0L, b0R, b1R, b1L, 0, v0, 1, v1)
			// Right side (+X).
			bladeMesh.AddQuad(b0R, t0R, t1R, b1R, 0, v0, 1, v1)
			// Left side (-X).
			bladeMesh.AddQuad(t0L, b0L, b1L, t1L, 0, v0, 1, v1)
		}
		// Tail cap and tip cap.
		pFirst := pts[0]
		msnmAddOrientedBox(bladeMesh, rot(msnmVec3{sx, pFirst.y + skiT*0.5, pFirst.z}),
			rot(msnmVec3{sx + 1, 0, zSpindle}), msnmVec3{0, 1, 0}, rot(msnmVec3{sx, 0, zSpindle + 1}),
			pFirst.w, skiT, 0.02)

		// Center carbide keel runner touching Y = 0.
		keelLen := zCurveStart - (zTail + 0.06)
		keelMid := 0.5 * (zTail + 0.06 + zCurveStart)
		cAxisX := msnmSub(rot(msnmVec3{sx + 1, 0, zSpindle}), pivot)
		cAxisZ := msnmSub(rot(msnmVec3{sx, 0, zSpindle + 1}), pivot)
		msnmAddOrientedBox(ms.track, rot(msnmVec3{sx, keelH * 0.5, keelMid}), cAxisX, msnmVec3{0, 1, 0}, cAxisZ, 0.032, keelH, keelLen)

		// Tip grab loop handle (or cyan repulsor edge strips for scifi).
		tipPt := pts[len(pts)-1]
		if scifi {
			msnmAddOrientedBox(ms.light, rot(msnmVec3{sx, keelH + skiT + 0.008, zSpindle + skiLen*0.04}), cAxisX, msnmVec3{0, 1, 0}, cAxisZ, skiW*0.72, 0.014, skiLen*0.58)
		} else {
			loopTop := rot(msnmVec3{sx, tipPt.y + 0.075, tipPt.z - 0.04})
			loopTip := rot(msnmVec3{sx, tipPt.y + 0.01, tipPt.z + 0.01})
			loopBack := rot(msnmVec3{sx, tipPt.y - 0.02, tipPt.z - 0.14})
			msnmAddCylinder(ms.track, loopTip, loopTop, 0.012, 0.012, 8, true, true)
			msnmAddCylinder(ms.track, loopTop, loopBack, 0.012, 0.012, 8, true, true)
		}

		// Ski saddle mount bracket & vertical steering spindle.
		spindleTopY := bulkheadY * 0.92
		msnmAddOrientedBox(ms.tunnel, rot(msnmVec3{sx, keelH + skiT + 0.035, zSpindle}), cAxisX, msnmVec3{0, 1, 0}, cAxisZ, 0.07, 0.07, 0.14)
		msnmAddCylinder(ms.tunnel,
			msnmVec3{sx, keelH + skiT + 0.06, zSpindle},
			msnmVec3{sx - side*0.04, spindleTopY, zSpindle - 0.02},
			0.022, 0.020, 10, true, true)

		// Upper and lower A-arm suspension struts from spindle to front bulkhead.
		bx := side * chassisHalfW * 0.72
		// Lower A-arm (two converging tubes).
		lowOuter := msnmVec3{sx, keelH + skiT + 0.09, zSpindle}
		msnmAddCylinder(ms.tunnel, lowOuter, msnmVec3{bx, bulkheadY * 0.50, zSpindle + 0.12}, 0.015, 0.015, 8, true, true)
		msnmAddCylinder(ms.tunnel, lowOuter, msnmVec3{bx, bulkheadY * 0.50, zSpindle - 0.16}, 0.015, 0.015, 8, true, true)
		// Upper A-arm.
		upOuter := msnmVec3{sx - side*0.035, spindleTopY - 0.02, zSpindle - 0.02}
		msnmAddCylinder(ms.tunnel, upOuter, msnmVec3{bx, bulkheadY * 0.86, zSpindle + 0.09}, 0.013, 0.013, 8, true, true)
		msnmAddCylinder(ms.tunnel, upOuter, msnmVec3{bx, bulkheadY * 0.86, zSpindle - 0.14}, 0.013, 0.013, 8, true, true)

		// Coil-over front shock absorber strut.
		shockBot := msnmVec3{sx - side*0.05, keelH + skiT + 0.12, zSpindle - 0.01}
		shockTop := msnmVec3{bx * 0.92, bulkheadY * 1.15, zSpindle - 0.03}
		msnmAddCylinder(ms.tunnel, shockBot, shockTop, 0.016, 0.016, 8, true, true)
		// Spring sleeve around middle of shock.
		shMid0 := msnmAdd(shockBot, msnmScale(msnmSub(shockTop, shockBot), 0.25))
		shMid1 := msnmAdd(shockBot, msnmScale(msnmSub(shockTop, shockBot), 0.78))
		msnmAddCylinder(ms.paint, shMid0, shMid1, 0.028, 0.028, 10, true, true)
	}
}

// msnmAddHandlebars builds the angled steering column, riser, swept handlebars, rubber grips,
// brake lever, and optional handguards, rotated by steerRad.
func msnmAddHandlebars(ms msnmMeshSet, zPost, yBase, yTop, barHalfW, steerRad float64, segs int, handguards bool) {
	pivot := msnmVec3{0, yBase, zPost}
	rot := func(p msnmVec3) msnmVec3 {
		return msnmRotateY(p, pivot, steerRad)
	}

	topPt := msnmVec3{0, yTop, zPost - 0.08}
	// Steering post & riser clamp.
	msnmAddCylinder(ms.tunnel, pivot, rot(topPt), 0.020, 0.018, 10, true, true)
	msnmAddBox(ms.tunnel, rot(topPt).x, topPt.y, rot(topPt).z, 0.075, 0.042, 0.048)

	// Left and right swept handlebar tubes + rubber grips.
	barSegs := 8
	if segs >= 20 {
		barSegs = 10
	}
	for _, side := range []float64{-1, 1} {
		pMid := rot(msnmVec3{side * barHalfW * 0.56, yTop + 0.025, zPost - 0.11})
		pEnd := rot(msnmVec3{side * barHalfW, yTop + 0.010, zPost - 0.17})
		pGripStart := rot(msnmVec3{side * barHalfW * 0.66, yTop + 0.021, zPost - 0.125})

		msnmAddCylinder(ms.tunnel, rot(topPt), pMid, 0.014, 0.013, barSegs, true, true)
		msnmAddCylinder(ms.tunnel, pMid, pEnd, 0.013, 0.012, barSegs, true, true)
		// Rubber grip sleeve.
		msnmAddCylinder(ms.track, pGripStart, pEnd, 0.018, 0.018, barSegs, true, true)

		// Brake/throttle lever in front of grip.
		lev0 := rot(msnmVec3{side * barHalfW * 0.62, yTop + 0.015, zPost - 0.09})
		lev1 := rot(msnmVec3{side * barHalfW * 0.86, yTop + 0.008, zPost - 0.12})
		msnmAddCylinder(ms.tunnel, lev0, lev1, 0.007, 0.006, 6, true, true)

		if handguards {
			guardC := rot(msnmVec3{side * barHalfW * 0.84, yTop + 0.028, zPost - 0.075})
			axX := msnmSub(rot(msnmVec3{1, 0, zPost}), msnmVec3{0, 0, zPost})
			axZ := msnmSub(rot(msnmVec3{0, 0, zPost + 1}), msnmVec3{0, 0, zPost})
			msnmAddOrientedBox(ms.paint, guardC, axX, msnmVec3{0, 1, 0}, axZ, 0.12, 0.075, 0.022)
		}
	}
}

// --- Preset Builders ---

// msnmBuildSport constructs a sleek angular trail/mountain sport snowmobile with sculpted nose cowl,
// tinted low aerodynamic windscreen, twin upturned front steering skis on A-arms, long rear rubber
// caterpillar track under an aluminum tunnel with snowflap, contoured saddle seat, swept handlebars,
// and glowing dual LED headlights & taillight.
func msnmBuildSport(cfg msnmNormalizedOpts, rng *msnmRNG, ms msnmMeshSet) {
	L, W, H := cfg.length, cfg.width, cfg.height
	skiLen, trackLen := cfg.skiLength, cfg.trackLength
	steerRad := cfg.steerAngle * math.Pi / 180.0
	segs := cfg.segments

	zRear := -L * 0.48
	zTrackFront := zRear + trackLen
	trackW := math.Min(W*0.36, 0.42)
	trackH := H * 0.30
	yDeck := trackH + 0.05

	// 1. Rear caterpillar track & aluminum tunnel.
	msnmAddTrackAssembly(ms, zRear, zTrackFront, trackH, trackW, segs, rng)
	msnmAddTunnelAndFootboards(ms, zRear, zTrackFront+0.12, yDeck, trackW, W*0.64, segs, false)

	// 2. Front steering skis & A-arm suspension.
	zSpindle := L*0.48 - skiLen*0.64
	skiStanceHalf := W*0.5 - 0.08
	if skiStanceHalf < trackW*0.75 {
		skiStanceHalf = trackW * 0.75
	}
	msnmAddFrontSkisAndSuspension(ms, zSpindle, skiStanceHalf, skiLen, W*0.32, yDeck*1.08, steerRad, segs, false)

	// 3. Sculpted angular sport nose cowl, side panels & belly pan.
	zBulkhead := zTrackFront - 0.10
	zNoseTip := zSpindle + 0.34
	cowlHalfW := W * 0.31
	msnmAddLoftedSections(ms.paint, []msnmLoftSection{
		{z: zBulkhead - 0.14, yBot: yDeck + 0.01, yMid: yDeck + H*0.18, yTop: yDeck + H*0.28, wBot: trackW * 0.56, wMid: cowlHalfW * 0.84, wTop: cowlHalfW * 0.52, crown: 0.04},
		{z: zBulkhead + 0.14, yBot: yDeck * 0.62, yMid: yDeck + H*0.18, yTop: yDeck + H*0.35, wBot: cowlHalfW * 0.62, wMid: cowlHalfW * 1.02, wTop: cowlHalfW * 0.68, crown: 0.06},
		{z: zSpindle - 0.04, yBot: yDeck * 0.56, yMid: yDeck + H*0.14, yTop: yDeck + H*0.32, wBot: cowlHalfW * 0.54, wMid: cowlHalfW * 0.94, wTop: cowlHalfW * 0.58, crown: 0.05},
		{z: zSpindle + 0.16, yBot: yDeck * 0.60, yMid: yDeck + H*0.07, yTop: yDeck + H*0.18, wBot: cowlHalfW * 0.34, wMid: cowlHalfW * 0.58, wTop: cowlHalfW * 0.36, crown: 0.03},
		{z: zNoseTip, yBot: yDeck * 0.68, yMid: yDeck * 0.80, yTop: yDeck * 0.92, wBot: 0.07, wMid: 0.12, wTop: 0.08, crown: 0.015},
	}, true, true)

	// Matte black lower belly pan & side intake vents.
	msnmAddBox(ms.track, 0, yDeck*0.54, 0.5*(zBulkhead+zSpindle+0.12), cowlHalfW*0.86, 0.06, (zSpindle+0.12)-zBulkhead)
	for _, side := range []float64{-1, 1} {
		msnmAddBox(ms.track, side*cowlHalfW*0.95, yDeck+H*0.16, zBulkhead+0.18, 0.035, H*0.11, 0.24)
	}

	// Front tubular bumper under nose.
	msnmAddCylinder(ms.tunnel,
		msnmVec3{-cowlHalfW * 0.52, yDeck * 0.66, zNoseTip + 0.02},
		msnmVec3{cowlHalfW * 0.52, yDeck * 0.66, zNoseTip + 0.02},
		0.015, 0.015, 10, true, true)

	// 4. Contoured solo sport saddle seat.
	zSeatRear := zRear + 0.34
	zSeatFront := zBulkhead + 0.06
	msnmAddLoftedSections(ms.seat, []msnmLoftSection{
		{z: zSeatRear, yBot: yDeck + 0.01, yMid: yDeck + H*0.14, yTop: yDeck + H*0.21, wBot: trackW * 0.44, wMid: trackW * 0.40, wTop: trackW * 0.30, crown: 0.025},
		{z: zSeatRear + (zSeatFront-zSeatRear)*0.32, yBot: yDeck + 0.01, yMid: yDeck + H*0.15, yTop: yDeck + H*0.23, wBot: trackW * 0.48, wMid: trackW * 0.44, wTop: trackW * 0.34, crown: 0.03},
		{z: zSeatRear + (zSeatFront-zSeatRear)*0.72, yBot: yDeck + 0.01, yMid: yDeck + H*0.14, yTop: yDeck + H*0.20, wBot: trackW * 0.46, wMid: trackW * 0.40, wTop: trackW * 0.28, crown: 0.02},
		{z: zSeatFront, yBot: yDeck + 0.01, yMid: yDeck + H*0.16, yTop: yDeck + H*0.26, wBot: trackW * 0.38, wMid: trackW * 0.34, wTop: trackW * 0.24, crown: 0.025},
	}, true, true)

	// 5. Swept handlebars & gauge pod.
	zPost := zBulkhead + 0.10
	msnmAddHandlebars(ms, zPost, yDeck+H*0.24, H*0.86, W*0.33, steerRad, segs, true)
	msnmAddBox(ms.track, 0, yDeck+H*0.37, zPost+0.09, 0.16, 0.07, 0.08)

	// 6. Low aerodynamic smoked windscreen reaching H.
	msnmAddCurvedWindscreen(ms.glass, zSpindle+0.04, zPost+0.02, yDeck+H*0.34, H, cowlHalfW*0.64, cowlHalfW*0.44, 0.14, 0.012, segs)

	// 7. Dual angular LED headlights & rear LED taillight bar.
	for _, side := range []float64{-1, 1} {
		hlCenter := msnmVec3{side * cowlHalfW * 0.34, yDeck + H*0.16, zSpindle + 0.20}
		axX := msnmUnit(msnmVec3{1, 0, -side * 0.35})
		axZ := msnmUnit(msnmVec3{side * 0.35, 0.30, 1})
		axY := msnmUnit(msnmCross(axZ, axX))
		msnmAddOrientedBox(ms.light, hlCenter, axX, axY, axZ, 0.14, 0.052, 0.04)
	}
	// Rear LED taillight under seat tail.
	msnmAddBox(ms.light, 0, yDeck+H*0.13, zSeatRear-0.015, trackW*0.46, 0.036, 0.032)
}

// msnmBuildRescue constructs a high-visibility red-and-white ski-patrol utility snowmobile with
// tall touring windshield, rear medical cargo box, tow hitch, and amber/red emergency beacon.
func msnmBuildRescue(cfg msnmNormalizedOpts, rng *msnmRNG, ms msnmMeshSet) {
	L, W, H := cfg.length, cfg.width, cfg.height
	skiLen, trackLen := cfg.skiLength, cfg.trackLength
	steerRad := cfg.steerAngle * math.Pi / 180.0
	segs := cfg.segments

	zRear := -L * 0.48
	zTrackFront := zRear + trackLen
	trackW := math.Min(W*0.40, 0.48)
	trackH := H * 0.28
	yDeck := trackH + 0.05

	// 1. Wide utility track & white-painted/aluminum tunnel.
	msnmAddTrackAssembly(ms, zRear, zTrackFront, trackH, trackW, segs, rng)
	msnmAddTunnelAndFootboards(ms, zRear, zTrackFront+0.10, yDeck, trackW, W*0.68, segs, false)

	// 2. Front skis & heavy-duty A-arm suspension.
	zSpindle := L*0.48 - skiLen*0.64
	skiStanceHalf := W*0.5 - 0.08
	msnmAddFrontSkisAndSuspension(ms, zSpindle, skiStanceHalf, skiLen, W*0.34, yDeck*1.12, steerRad, segs, false)

	// 3. Broad high-visibility utility nose cowl.
	zBulkhead := zTrackFront - 0.08
	zNoseTip := zSpindle + 0.34
	cowlHalfW := W * 0.34
	msnmAddLoftedSections(ms.paint, []msnmLoftSection{
		{z: zBulkhead - 0.10, yBot: yDeck + 0.01, yMid: yDeck + H*0.18, yTop: yDeck + H*0.30, wBot: trackW * 0.56, wMid: cowlHalfW * 0.90, wTop: cowlHalfW * 0.62, crown: 0.035},
		{z: zBulkhead + 0.16, yBot: yDeck * 0.58, yMid: yDeck + H*0.18, yTop: yDeck + H*0.34, wBot: cowlHalfW * 0.68, wMid: cowlHalfW * 1.02, wTop: cowlHalfW * 0.72, crown: 0.045},
		{z: zSpindle - 0.02, yBot: yDeck * 0.56, yMid: yDeck + H*0.14, yTop: yDeck + H*0.28, wBot: cowlHalfW * 0.62, wMid: cowlHalfW * 0.94, wTop: cowlHalfW * 0.62, crown: 0.04},
		{z: zNoseTip, yBot: yDeck * 0.66, yMid: yDeck + H*0.04, yTop: yDeck + H*0.12, wBot: cowlHalfW * 0.38, wMid: cowlHalfW * 0.50, wTop: cowlHalfW * 0.36, crown: 0.02},
	}, true, true)
	// White rescue side stripes along cowl.
	for _, side := range []float64{-1, 1} {
		msnmAddBox(ms.tunnel, side*(cowlHalfW*0.97), yDeck+H*0.15, zBulkhead+0.18, 0.024, 0.075, 0.44)
	}
	// Heavy front wrap-around bumper.
	msnmAddCylinder(ms.tunnel,
		msnmVec3{-cowlHalfW * 0.78, yDeck * 0.72, zNoseTip + 0.04},
		msnmVec3{cowlHalfW * 0.78, yDeck * 0.72, zNoseTip + 0.04},
		0.020, 0.020, 10, true, true)

	// 4. Two-up touring seat with passenger backrest.
	zCargoFront := zRear + 0.48
	zSeatFront := zBulkhead + 0.06
	msnmAddLoftedSections(ms.seat, []msnmLoftSection{
		{z: zCargoFront + 0.04, yBot: yDeck + 0.01, yMid: yDeck + H*0.14, yTop: yDeck + H*0.21, wBot: trackW * 0.48, wMid: trackW * 0.46, wTop: trackW * 0.38, crown: 0.02},
		{z: 0.5 * (zCargoFront + zSeatFront), yBot: yDeck + 0.01, yMid: yDeck + H*0.14, yTop: yDeck + H*0.21, wBot: trackW * 0.48, wMid: trackW * 0.46, wTop: trackW * 0.38, crown: 0.02},
		{z: zSeatFront, yBot: yDeck + 0.01, yMid: yDeck + H*0.16, yTop: yDeck + H*0.25, wBot: trackW * 0.42, wMid: trackW * 0.38, wTop: trackW * 0.30, crown: 0.02},
	}, true, true)
	// Padded backrest.
	msnmAddBox(ms.seat, 0, yDeck+H*0.27, zCargoFront+0.07, trackW*0.72, H*0.16, 0.08)

	// 5. Rear medical cargo box (white body + red cross emblem) & rear tow hitch.
	boxH := H * 0.28
	boxW := trackW * 1.18
	boxL := 0.44
	boxZ := zRear + 0.24
	msnmAddBox(ms.tunnel, 0, yDeck+boxH*0.5+0.01, boxZ, boxW, boxH, boxL)
	// Red lid cap & medical cross bars on back and sides.
	msnmAddBox(ms.paint, 0, yDeck+boxH+0.025, boxZ, boxW*1.03, 0.036, boxL*1.03)
	// Rear cross.
	msnmAddBox(ms.paint, 0, yDeck+boxH*0.52, boxZ-boxL*0.5-0.008, 0.14, 0.036, 0.016)
	msnmAddBox(ms.paint, 0, yDeck+boxH*0.52, boxZ-boxL*0.5-0.008, 0.036, 0.14, 0.016)
	// Tow hitch bar & pintle ring at rear bumper.
	msnmAddBox(ms.tunnel, 0, yDeck-0.02, zRear-0.11, 0.06, 0.045, 0.12)
	msnmAddCylinder(ms.tunnel, msnmVec3{0, yDeck - 0.05, zRear - 0.16}, msnmVec3{0, yDeck + 0.02, zRear - 0.16}, 0.022, 0.022, 10, true, true)

	// 6. Emergency beacon mast & glowing amber/red strobe dome reaching H.
	mastX := boxW * 0.34
	mastZ := boxZ - boxL*0.32
	beaconBaseY := H - 0.12
	msnmAddCylinder(ms.tunnel, msnmVec3{mastX, yDeck + boxH + 0.02, mastZ}, msnmVec3{mastX, beaconBaseY, mastZ}, 0.014, 0.012, 8, true, true)
	msnmAddCylinder(ms.track, msnmVec3{mastX, beaconBaseY - 0.02, mastZ}, msnmVec3{mastX, beaconBaseY + 0.02, mastZ}, 0.052, 0.052, segs, true, true)
	msnmAddCylinder(ms.light, msnmVec3{mastX, beaconBaseY + 0.02, mastZ}, msnmVec3{mastX, H, mastZ}, 0.046, 0.036, segs, true, true)

	// 7. Handlebars & tall touring windshield.
	zPost := zBulkhead + 0.12
	msnmAddHandlebars(ms, zPost, yDeck+H*0.24, H*0.76, W*0.34, steerRad, segs, false)
	msnmAddCurvedWindscreen(ms.glass, zSpindle+0.02, zPost+0.04, yDeck+H*0.32, H*0.95, cowlHalfW*0.76, cowlHalfW*0.64, 0.16, 0.014, segs)

	// 8. Twin utility headlights & rear taillight.
	for _, side := range []float64{-1, 1} {
		msnmAddBox(ms.light, side*cowlHalfW*0.32, yDeck+H*0.14, zNoseTip-0.02, 0.14, 0.072, 0.04)
	}
	msnmAddBox(ms.light, 0, yDeck+0.05, zRear-0.01, trackW*0.42, 0.038, 0.032)
}

// msnmBuildMilitary constructs a matte winter-white Arctic recon snowmobile with rear supply rack,
// heavy brush guard, whip radio antenna, and hooded blackout lamps.
func msnmBuildMilitary(cfg msnmNormalizedOpts, rng *msnmRNG, ms msnmMeshSet) {
	L, W, H := cfg.length, cfg.width, cfg.height
	skiLen, trackLen := cfg.skiLength, cfg.trackLength
	steerRad := cfg.steerAngle * math.Pi / 180.0
	segs := cfg.segments

	zRear := -L * 0.48
	zTrackFront := zRear + trackLen
	trackW := math.Min(W*0.40, 0.46)
	trackH := H * 0.29
	yDeck := trackH + 0.05

	// 1. Heavy-duty track & gunmetal/olive tunnel.
	msnmAddTrackAssembly(ms, zRear, zTrackFront, trackH, trackW, segs, rng)
	msnmAddTunnelAndFootboards(ms, zRear, zTrackFront+0.10, yDeck, trackW, W*0.66, segs, false)

	// 2. Front skis & reinforced A-arm suspension.
	zSpindle := L*0.48 - skiLen*0.64
	skiStanceHalf := W*0.5 - 0.08
	msnmAddFrontSkisAndSuspension(ms, zSpindle, skiStanceHalf, skiLen, W*0.33, yDeck*1.10, steerRad, segs, false)

	// 3. Faceted matte winter-white tactical cowl.
	zBulkhead := zTrackFront - 0.08
	zNoseTip := zSpindle + 0.32
	cowlHalfW := W * 0.33
	msnmAddLoftedSections(ms.paint, []msnmLoftSection{
		{z: zBulkhead - 0.10, yBot: yDeck + 0.01, yMid: yDeck + H*0.17, yTop: yDeck + H*0.28, wBot: trackW * 0.56, wMid: cowlHalfW * 0.92, wTop: cowlHalfW * 0.66, crown: 0.02},
		{z: zBulkhead + 0.16, yBot: yDeck * 0.56, yMid: yDeck + H*0.17, yTop: yDeck + H*0.32, wBot: cowlHalfW * 0.70, wMid: cowlHalfW * 1.00, wTop: cowlHalfW * 0.72, crown: 0.025},
		{z: zSpindle - 0.02, yBot: yDeck * 0.56, yMid: yDeck + H*0.13, yTop: yDeck + H*0.24, wBot: cowlHalfW * 0.62, wMid: cowlHalfW * 0.90, wTop: cowlHalfW * 0.62, crown: 0.02},
		{z: zNoseTip, yBot: yDeck * 0.64, yMid: yDeck + H*0.03, yTop: yDeck + H*0.11, wBot: cowlHalfW * 0.42, wMid: cowlHalfW * 0.56, wTop: cowlHalfW * 0.44, crown: 0.01},
	}, true, true)

	// Heavy tubular front brush guard cage.
	zGuard := zNoseTip + 0.08
	guardW := cowlHalfW * 0.88
	msnmAddCylinder(ms.tunnel, msnmVec3{-guardW, yDeck * 0.68, zGuard}, msnmVec3{guardW, yDeck * 0.68, zGuard}, 0.020, 0.020, 10, true, true)
	msnmAddCylinder(ms.tunnel, msnmVec3{-guardW * 0.86, yDeck + H*0.15, zGuard - 0.03}, msnmVec3{guardW * 0.86, yDeck + H*0.15, zGuard - 0.03}, 0.018, 0.018, 10, true, true)
	for _, side := range []float64{-1, 1} {
		msnmAddCylinder(ms.tunnel, msnmVec3{side * guardW, yDeck * 0.68, zGuard}, msnmVec3{side * guardW * 0.86, yDeck + H*0.15, zGuard - 0.03}, 0.018, 0.018, 8, true, true)
		msnmAddCylinder(ms.tunnel, msnmVec3{side * guardW, yDeck * 0.68, zGuard}, msnmVec3{side * guardW * 0.92, yDeck * 0.68, zSpindle - 0.06}, 0.018, 0.018, 8, true, true)
		msnmAddCylinder(ms.tunnel, msnmVec3{side * guardW * 0.36, yDeck * 0.68, zGuard}, msnmVec3{side * guardW * 0.36, yDeck + H*0.15, zGuard - 0.03}, 0.014, 0.014, 8, true, true)
	}

	// 4. Utilitarian bench seat + rear tubular supply rack with gear crate & jerrycan.
	zRackFront := zRear + 0.52
	zSeatFront := zBulkhead + 0.06
	msnmAddLoftedSections(ms.seat, []msnmLoftSection{
		{z: zRackFront + 0.04, yBot: yDeck + 0.01, yMid: yDeck + H*0.13, yTop: yDeck + H*0.19, wBot: trackW * 0.46, wMid: trackW * 0.44, wTop: trackW * 0.38, crown: 0.012},
		{z: zSeatFront, yBot: yDeck + 0.01, yMid: yDeck + H*0.15, yTop: yDeck + H*0.22, wBot: trackW * 0.42, wMid: trackW * 0.38, wTop: trackW * 0.30, crown: 0.015},
	}, true, true)

	// Rear supply rack perimeter rail & corner posts.
	rackW := trackW * 1.14
	rackTopY := yDeck + H*0.14
	zRackRear := zRear + 0.04
	for _, side := range []float64{-1, 1} {
		msnmAddCylinder(ms.tunnel, msnmVec3{side * rackW * 0.5, yDeck + 0.01, zRackRear}, msnmVec3{side * rackW * 0.5, rackTopY, zRackRear}, 0.013, 0.013, 8, true, true)
		msnmAddCylinder(ms.tunnel, msnmVec3{side * rackW * 0.5, yDeck + 0.01, zRackFront}, msnmVec3{side * rackW * 0.5, rackTopY, zRackFront}, 0.013, 0.013, 8, true, true)
		msnmAddCylinder(ms.tunnel, msnmVec3{side * rackW * 0.5, rackTopY, zRackRear}, msnmVec3{side * rackW * 0.5, rackTopY, zRackFront}, 0.013, 0.013, 8, true, true)
	}
	msnmAddCylinder(ms.tunnel, msnmVec3{-rackW * 0.5, rackTopY, zRackRear}, msnmVec3{rackW * 0.5, rackTopY, zRackRear}, 0.013, 0.013, 8, true, true)
	// Stowed winter supply crate & fuel jerrycan inside rack.
	msnmAddBox(ms.paint, -rackW*0.16, yDeck+H*0.10, 0.5*(zRackRear+zRackFront), rackW*0.52, H*0.18, (zRackFront-zRackRear)*0.78)
	msnmAddBox(ms.tunnel, rackW*0.28, yDeck+H*0.11, 0.5*(zRackRear+zRackFront), rackW*0.26, H*0.20, (zRackFront-zRackRear)*0.56)

	// Tall whip radio antenna on rear-left corner reaching H.
	antLean := (rng.Float64() - 0.5) * 0.04
	antBase := msnmVec3{-rackW * 0.48, rackTopY, zRackRear + 0.03}
	antTip := msnmVec3{-rackW*0.50 + antLean, H, zRackRear - 0.05}
	msnmAddCylinder(ms.track, antBase, msnmVec3{antBase.x, antBase.y + 0.06, antBase.z}, 0.018, 0.014, 8, true, true)
	msnmAddCylinder(ms.tunnel, msnmVec3{antBase.x, antBase.y + 0.05, antBase.z}, antTip, 0.008, 0.003, 6, true, true)

	// 5. Tactical handlebars & low-glare angular windscreen.
	zPost := zBulkhead + 0.10
	msnmAddHandlebars(ms, zPost, yDeck+H*0.22, H*0.76, W*0.34, steerRad, segs, true)
	msnmAddCurvedWindscreen(ms.glass, zSpindle+0.03, zPost+0.03, yDeck+H*0.30, H*0.84, cowlHalfW*0.66, cowlHalfW*0.52, 0.10, 0.012, segs)

	// 6. Hooded slit blackout lamps & rear blackout marker.
	for _, side := range []float64{-1, 1} {
		lx := side * cowlHalfW * 0.34
		ly := yDeck + H*0.13
		msnmAddBox(ms.track, lx, ly+0.026, zNoseTip+0.005, 0.12, 0.022, 0.07)
		msnmAddBox(ms.light, lx, ly, zNoseTip-0.005, 0.09, 0.022, 0.03)
	}
	msnmAddBox(ms.light, 0, yDeck+0.05, zRear-0.01, 0.12, 0.024, 0.026)
}

// msnmBuildVintage constructs a retro 1970s chrome-bumpered yellow-and-black boxy snowmobile
// with a classic single round headlamp and tall upright touring windshield.
func msnmBuildVintage(cfg msnmNormalizedOpts, rng *msnmRNG, ms msnmMeshSet) {
	L, W, H := cfg.length, cfg.width, cfg.height
	skiLen, trackLen := cfg.skiLength, cfg.trackLength
	steerRad := cfg.steerAngle * math.Pi / 180.0
	segs := cfg.segments

	zRear := -L * 0.48
	zTrackFront := zRear + trackLen
	trackW := math.Min(W*0.38, 0.42)
	trackH := H * 0.25
	yDeck := trackH + 0.045

	// 1. Track & chrome-bumpered tunnel.
	msnmAddTrackAssembly(ms, zRear, zTrackFront, trackH, trackW, segs, rng)
	msnmAddTunnelAndFootboards(ms, zRear, zTrackFront+0.08, yDeck, trackW, W*0.62, segs, true)

	// 2. Front steel skis & classic leaf-spring/strut suspension.
	zSpindle := L*0.48 - skiLen*0.64
	skiStanceHalf := W*0.5 - 0.08
	msnmAddFrontSkisAndSuspension(ms, zSpindle, skiStanceHalf, skiLen, W*0.31, yDeck*1.08, steerRad, segs, false)

	// 3. Boxy 1970s flat-sided retro yellow hood with beveled top deck.
	zBulkhead := zTrackFront - 0.06
	zNoseTip := zSpindle + 0.30
	cowlHalfW := W * 0.32
	msnmAddLoftedSections(ms.paint, []msnmLoftSection{
		{z: zBulkhead - 0.06, yBot: yDeck + 0.01, yMid: yDeck + H*0.18, yTop: yDeck + H*0.29, wBot: cowlHalfW * 0.88, wMid: cowlHalfW * 0.94, wTop: cowlHalfW * 0.80, crown: 0.012},
		{z: zBulkhead + 0.22, yBot: yDeck * 0.62, yMid: yDeck + H*0.19, yTop: yDeck + H*0.30, wBot: cowlHalfW * 0.88, wMid: cowlHalfW * 0.96, wTop: cowlHalfW * 0.82, crown: 0.014},
		{z: zSpindle + 0.08, yBot: yDeck * 0.64, yMid: yDeck + H*0.15, yTop: yDeck + H*0.24, wBot: cowlHalfW * 0.80, wMid: cowlHalfW * 0.88, wTop: cowlHalfW * 0.72, crown: 0.012},
		{z: zNoseTip, yBot: yDeck * 0.68, yMid: yDeck + H*0.09, yTop: yDeck + H*0.16, wBot: cowlHalfW * 0.68, wMid: cowlHalfW * 0.74, wTop: cowlHalfW * 0.58, crown: 0.010},
	}, true, true)

	// Retro black side racing stripe & chrome trim molding.
	for _, side := range []float64{-1, 1} {
		msnmAddBox(ms.track, side*(cowlHalfW*0.93), yDeck+H*0.14, 0.5*(zBulkhead+zNoseTip), 0.020, 0.075, (zNoseTip-zBulkhead)*0.86)
		msnmAddBox(ms.tunnel, side*(cowlHalfW*0.95), yDeck+H*0.09, 0.5*(zBulkhead+zNoseTip), 0.018, 0.018, (zNoseTip-zBulkhead)*0.88)
	}
	// Prominent chrome wrap-around front bumper.
	zBump := zNoseTip + 0.065
	msnmAddCylinder(ms.tunnel, msnmVec3{-cowlHalfW * 0.84, yDeck * 0.78, zBump}, msnmVec3{cowlHalfW * 0.84, yDeck * 0.78, zBump}, 0.022, 0.022, 12, true, true)
	for _, side := range []float64{-1, 1} {
		msnmAddCylinder(ms.tunnel, msnmVec3{side * cowlHalfW * 0.84, yDeck * 0.78, zBump}, msnmVec3{side * cowlHalfW * 0.84, yDeck * 0.78, zSpindle - 0.06}, 0.020, 0.020, 10, true, true)
	}

	// 4. Thick boxy retro black vinyl bench seat extending near rear chrome grab bar.
	zSeatRear := zRear + 0.16
	zSeatFront := zBulkhead + 0.04
	msnmAddLoftedSections(ms.seat, []msnmLoftSection{
		{z: zSeatRear, yBot: yDeck + 0.01, yMid: yDeck + H*0.14, yTop: yDeck + H*0.21, wBot: trackW * 0.50, wMid: trackW * 0.49, wTop: trackW * 0.45, crown: 0.015},
		{z: 0.5 * (zSeatRear + zSeatFront), yBot: yDeck + 0.01, yMid: yDeck + H*0.14, yTop: yDeck + H*0.21, wBot: trackW * 0.50, wMid: trackW * 0.49, wTop: trackW * 0.45, crown: 0.015},
		{z: zSeatFront, yBot: yDeck + 0.01, yMid: yDeck + H*0.14, yTop: yDeck + H*0.21, wBot: trackW * 0.48, wMid: trackW * 0.46, wTop: trackW * 0.42, crown: 0.012},
	}, true, true)

	// 5. Chrome handlebars & tall upright retro touring windshield reaching H.
	zPost := zBulkhead + 0.10
	msnmAddHandlebars(ms, zPost, yDeck+H*0.22, H*0.72, W*0.33, steerRad, segs, false)
	msnmAddCurvedWindscreen(ms.glass, zSpindle+0.06, zPost+0.08, yDeck+H*0.29, H, cowlHalfW*0.78, cowlHalfW*0.72, 0.14, 0.014, segs)

	// 6. Classic single central round headlamp with chrome bezel & rectangular rear taillight.
	lampY := yDeck + H*0.13
	lampR := 0.082
	msnmAddCylinder(ms.tunnel, msnmVec3{0, lampY, zNoseTip - 0.02}, msnmVec3{0, lampY, zNoseTip + 0.032}, lampR*1.12, lampR*1.08, segs, true, true)
	msnmAddCylinder(ms.light, msnmVec3{0, lampY, zNoseTip + 0.022}, msnmVec3{0, lampY, zNoseTip + 0.042}, lampR*0.92, lampR*0.86, segs, true, true)
	msnmAddBox(ms.light, 0, yDeck+H*0.10, zSeatRear-0.015, 0.14, 0.048, 0.032)
}

// msnmBuildScifi constructs an armored futuristic ice-planet hover-skimmer sled with
// repulsor ski-blades, grav-propulsion deck, dual rear plasma thrusters, and glowing cyan vent strips.
func msnmBuildScifi(cfg msnmNormalizedOpts, rng *msnmRNG, ms msnmMeshSet) {
	L, W, H := cfg.length, cfg.width, cfg.height
	skiLen, trackLen := cfg.skiLength, cfg.trackLength
	steerRad := cfg.steerAngle * math.Pi / 180.0
	segs := cfg.segments

	zRear := -L * 0.48
	zDeckFront := zRear + trackLen
	deckW := math.Min(W*0.44, 0.52)
	yDeck := H * 0.34

	// 1. Armored grav-propulsion rear deck with low-profile landing skids grounded at Y = 0.
	deckLen := zDeckFront - zRear
	zMid := 0.5 * (zRear + zDeckFront)
	msnmAddBox(ms.tunnel, 0, yDeck, zMid, deckW, 0.08, deckLen)
	// Underside armored hover plenum + glowing cyan repulsor strips.
	msnmAddBox(ms.track, 0, yDeck-0.09, zMid, deckW*0.84, 0.10, deckLen*0.88)
	for _, side := range []float64{-1, 1} {
		// Ground-contact landing skid resting at Y = 0.
		skidX := side * deckW * 0.38
		msnmAddBox(ms.track, skidX, 0.020, zMid, 0.048, 0.040, deckLen*0.82)
		msnmAddCylinder(ms.tunnel, msnmVec3{skidX, 0.04, zMid - deckLen*0.28}, msnmVec3{skidX, yDeck - 0.12, zMid - deckLen*0.22}, 0.018, 0.018, 8, true, true)
		msnmAddCylinder(ms.tunnel, msnmVec3{skidX, 0.04, zMid + deckLen*0.28}, msnmVec3{skidX, yDeck - 0.12, zMid + deckLen*0.22}, 0.018, 0.018, 8, true, true)
		// Glowing cyan underside repulsor strip.
		msnmAddBox(ms.light, side*deckW*0.22, yDeck-0.145, zMid, 0.045, 0.018, deckLen*0.72)
		// Flared side hover-wing running boards with cyan edge trim.
		msnmAddBox(ms.paint, side*(deckW*0.5+0.10), yDeck-0.03, zMid+0.08, 0.20, 0.036, deckLen*0.70)
		msnmAddBox(ms.light, side*(deckW*0.5+0.195), yDeck-0.03, zMid+0.08, 0.018, 0.018, deckLen*0.64)
	}

	// Dual rear plasma thruster nacelles & angled stabilizer tail fins.
	thrusterSegs := segs
	if thrusterSegs < 12 {
		thrusterSegs = 12
	}
	for _, side := range []float64{-1, 1} {
		tx := side * deckW * 0.26
		ty := yDeck + 0.08
		msnmAddCylinder(ms.tunnel, msnmVec3{tx, ty, zRear + 0.18}, msnmVec3{tx, ty, zRear - 0.06}, 0.082, 0.068, thrusterSegs, true, true)
		msnmAddCylinder(ms.light, msnmVec3{tx, ty, zRear - 0.05}, msnmVec3{tx, ty, zRear - 0.075}, 0.056, 0.046, thrusterSegs, true, true)
		// Angled rear tail fin.
		finC := msnmVec3{side * (deckW*0.5 + 0.06), yDeck + H*0.16, zRear + 0.18}
		axX := msnmUnit(msnmVec3{1, -side * 0.32, 0})
		axY := msnmUnit(msnmVec3{side * 0.32, 1, 0})
		msnmAddOrientedBox(ms.paint, finC, axX, axY, msnmVec3{0, 0, 1}, 0.024, H*0.26, 0.34)
	}

	// 2. Forward repulsor ski-blades & cantilevered armored suspension struts.
	zSpindle := L*0.48 - skiLen*0.64
	skiStanceHalf := W*0.5 - 0.095
	msnmAddFrontSkisAndSuspension(ms, zSpindle, skiStanceHalf, skiLen, W*0.33, yDeck*1.04, steerRad, segs, true)

	// 3. Stealth-faceted armored polar hover-skimmer nose hull.
	zBulkhead := zDeckFront - 0.12
	zNoseTip := zSpindle + 0.38
	cowlHalfW := W * 0.34
	msnmAddLoftedSections(ms.paint, []msnmLoftSection{
		{z: zBulkhead - 0.16, yBot: yDeck + 0.02, yMid: yDeck + H*0.18, yTop: yDeck + H*0.28, wBot: deckW * 0.56, wMid: cowlHalfW * 0.90, wTop: cowlHalfW * 0.52, crown: 0.05},
		{z: zBulkhead + 0.16, yBot: yDeck * 0.58, yMid: yDeck + H*0.18, yTop: yDeck + H*0.34, wBot: cowlHalfW * 0.60, wMid: cowlHalfW * 1.06, wTop: cowlHalfW * 0.66, crown: 0.06},
		{z: zSpindle - 0.02, yBot: yDeck * 0.56, yMid: yDeck + H*0.14, yTop: yDeck + H*0.29, wBot: cowlHalfW * 0.50, wMid: cowlHalfW * 0.92, wTop: cowlHalfW * 0.52, crown: 0.05},
		{z: zSpindle + 0.20, yBot: yDeck * 0.62, yMid: yDeck + H*0.07, yTop: yDeck + H*0.15, wBot: cowlHalfW * 0.28, wMid: cowlHalfW * 0.52, wTop: cowlHalfW * 0.28, crown: 0.03},
		{z: zNoseTip, yBot: yDeck * 0.70, yMid: yDeck * 0.80, yTop: yDeck * 0.90, wBot: 0.06, wMid: 0.10, wTop: 0.06, crown: 0.015},
	}, true, true)

	// Glowing cyan side intake vent strips on armored hull.
	ventJitter := (rng.Float64() - 0.5) * 0.01
	for _, side := range []float64{-1, 1} {
		for k := 0; k < 3; k++ {
			vz := zBulkhead + 0.06 + float64(k)*0.14 + ventJitter
			msnmAddBox(ms.light, side*(cowlHalfW*0.97), yDeck+H*0.16-float64(k)*0.015, vz, 0.024, 0.026, 0.095)
		}
	}

	// 4. Sculpted armored cockpit saddle.
	zSeatRear := zRear + 0.28
	zSeatFront := zBulkhead + 0.06
	msnmAddLoftedSections(ms.seat, []msnmLoftSection{
		{z: zSeatRear, yBot: yDeck + 0.04, yMid: yDeck + H*0.16, yTop: yDeck + H*0.24, wBot: deckW * 0.44, wMid: deckW * 0.42, wTop: deckW * 0.30, crown: 0.025},
		{z: 0.5 * (zSeatRear + zSeatFront), yBot: yDeck + 0.04, yMid: yDeck + H*0.14, yTop: yDeck + H*0.20, wBot: deckW * 0.46, wMid: deckW * 0.42, wTop: deckW * 0.30, crown: 0.02},
		{z: zSeatFront, yBot: yDeck + 0.04, yMid: yDeck + H*0.16, yTop: yDeck + H*0.24, wBot: deckW * 0.40, wMid: deckW * 0.36, wTop: deckW * 0.26, crown: 0.02},
	}, true, true)

	// 5. Steering yoke / handlebars & low wrap-around tinted visor canopy reaching H.
	zPost := zBulkhead + 0.10
	msnmAddHandlebars(ms, zPost, yDeck+H*0.24, H*0.82, W*0.32, steerRad, segs, true)
	msnmAddCurvedWindscreen(ms.glass, zSpindle+0.06, zPost+0.02, yDeck+H*0.32, H, cowlHalfW*0.66, cowlHalfW*0.42, 0.18, 0.014, segs)

	// 6. Forward cyan plasma lightbar headlights.
	for _, side := range []float64{-1, 1} {
		msnmAddBox(ms.light, side*cowlHalfW*0.30, yDeck+H*0.12, zSpindle+0.24, 0.15, 0.036, 0.042)
	}
}

// --- Utility Helpers ---

func msnmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type msnmRNG struct {
	state uint64
}

func msnmNewRNG(seed int64) *msnmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msnmRNG{state: s}
}

func (r *msnmRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msnmRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func msnmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msnmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msnmCleanZero(v[0]), msnmCleanZero(v[1]), msnmCleanZero(v[2])}
}

func msnmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msnmParseHexRGBLinear(raw string) ([3]float64, error) {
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
		msnmSRGBToLinear(float64(r) / 255.0),
		msnmSRGBToLinear(float64(g) / 255.0),
		msnmSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msnmSRGBToLinear(c float64) float64 {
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

func msnmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsnowmobile-*.tmp")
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
