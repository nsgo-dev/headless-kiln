package authormeshrocket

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mprjDefaultPreset     = "cinema"
	mprjDefaultScale      = 1.0
	mprjDefaultReelRadius = 0.16
	mprjDefaultLensLength = 0.14
	mprjDefaultBeamLength = 0.65
	mprjDefaultTiltAngle  = 0.0
	mprjDefaultSegments   = 24
	mprjDefaultSeed       = int64(1)

	mprjMinScale      = 0.05
	mprjMaxScale      = 50.0
	mprjMinReelRadius = 0.04
	mprjMaxReelRadius = 0.50
	mprjMinLensLength = 0.03
	mprjMaxLensLength = 0.60
	mprjMinBeamLength = 0.0
	mprjMaxBeamLength = 5.0
	mprjMinTiltAngle  = -45.0
	mprjMaxTiltAngle  = 45.0
	mprjMinSegments   = 8
	mprjMaxSegments   = 64
)

// MeshProjectorOptions configures BuildMeshProjector and WriteMeshProjectorGLB.
type MeshProjectorOptions struct {
	Preset     string
	Scale      float64
	ReelRadius float64
	LensLength float64
	BeamLength float64
	TiltAngle  float64
	Segments   int
	Seed       int64
	BodyColor  string
	MetalColor string
	ReelColor  string
	GlassColor string
	LightColor string
}

// DefaultMeshProjectorOptions returns the default procedural projector generator options.
func DefaultMeshProjectorOptions() MeshProjectorOptions {
	return MeshProjectorOptions{
		Preset:     mprjDefaultPreset,
		Scale:      mprjDefaultScale,
		ReelRadius: mprjDefaultReelRadius,
		LensLength: mprjDefaultLensLength,
		BeamLength: mprjDefaultBeamLength,
		TiltAngle:  mprjDefaultTiltAngle,
		Segments:   mprjDefaultSegments,
		Seed:       mprjDefaultSeed,
	}
}

// MeshProjectorPresets returns all supported projector preset names in canonical order.
func MeshProjectorPresets() []string {
	return []string{"cinema", "carousel", "digital", "magiclantern", "holo"}
}

// MeshProjectorReport summarizes a BuildMeshProjector or WriteMeshProjectorGLB run.
type MeshProjectorReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Scale      float64    `json:"scale"`
	ReelRadius float64    `json:"reelRadius"`
	LensLength float64    `json:"lensLength"`
	BeamLength float64    `json:"beamLength"`
	TiltAngle  float64    `json:"tiltAngle"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mprjPresetPalette struct {
	bodyHex    string
	metalHex   string
	reelHex    string
	glassHex   string
	lightHex   string
	bodyRough  float32
	bodyMetal  float32
	metalRough float32
	metalMetal float32
	reelRough  float32
	reelMetal  float32
	beamAlpha  float32
	emissive   float32
	beamGlow   float32
}

func mprjPaletteForPreset(preset string) (mprjPresetPalette, bool) {
	switch preset {
	case "cinema":
		return mprjPresetPalette{
			bodyHex: "#2C3036", metalHex: "#C6B282", reelHex: "#A8B0B8",
			glassHex: "#9AD0E8", lightHex: "#FFE2A8",
			bodyRough: 0.52, bodyMetal: 0.45,
			metalRough: 0.24, metalMetal: 0.88,
			reelRough: 0.30, reelMetal: 0.85,
			beamAlpha: 0.22, emissive: 2.2, beamGlow: 1.1,
		}, true
	case "carousel":
		return mprjPresetPalette{
			bodyHex: "#3C3834", metalHex: "#C8CDD2", reelHex: "#1E2024",
			glassHex: "#A8D4EC", lightHex: "#FFF0C8",
			bodyRough: 0.58, bodyMetal: 0.08,
			metalRough: 0.24, metalMetal: 0.86,
			reelRough: 0.48, reelMetal: 0.12,
			beamAlpha: 0.20, emissive: 2.0, beamGlow: 1.0,
		}, true
	case "digital":
		return mprjPresetPalette{
			bodyHex: "#E6E8EC", metalHex: "#2A2E35", reelHex: "#464C56",
			glassHex: "#7EC4F0", lightHex: "#D8F0FF",
			bodyRough: 0.32, bodyMetal: 0.06,
			metalRough: 0.34, metalMetal: 0.72,
			reelRough: 0.42, reelMetal: 0.45,
			beamAlpha: 0.18, emissive: 2.4, beamGlow: 1.05,
		}, true
	case "magiclantern":
		return mprjPresetPalette{
			bodyHex: "#222428", metalHex: "#CFA042", reelHex: "#6E4427",
			glassHex: "#B4D8E0", lightHex: "#FFBF64",
			bodyRough: 0.46, bodyMetal: 0.55,
			metalRough: 0.22, metalMetal: 0.90,
			reelRough: 0.62, reelMetal: 0.05,
			beamAlpha: 0.24, emissive: 2.3, beamGlow: 1.15,
		}, true
	case "holo":
		return mprjPresetPalette{
			bodyHex: "#262D38", metalHex: "#68788C", reelHex: "#1B222C",
			glassHex: "#56E6FF", lightHex: "#28E8FF",
			bodyRough: 0.38, bodyMetal: 0.62,
			metalRough: 0.26, metalMetal: 0.85,
			reelRough: 0.36, reelMetal: 0.70,
			beamAlpha: 0.28, emissive: 2.8, beamGlow: 1.65,
		}, true
	default:
		return mprjPresetPalette{}, false
	}
}

type mprjNormalizedOpts struct {
	preset     string
	scale      float64
	reelRadius float64
	lensLength float64
	beamLength float64
	tiltAngle  float64
	tiltRad    float64
	segments   int
	seed       int64
	bodyColor  [3]float64
	metalColor [3]float64
	reelColor  [3]float64
	glassColor [3]float64
	lightColor [3]float64
	palette    mprjPresetPalette
}

func mprjNormalizeOptions(opts MeshProjectorOptions) (mprjNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mprjDefaultPreset
	}
	pal, ok := mprjPaletteForPreset(preset)
	if !ok {
		return mprjNormalizedOpts{}, fmt.Errorf("gen mesh projector: unsupported preset %q (want cinema, carousel, digital, magiclantern, or holo)", opts.Preset)
	}

	if !mprjIsFinite(opts.Scale) || opts.Scale < mprjMinScale || opts.Scale > mprjMaxScale {
		return mprjNormalizedOpts{}, fmt.Errorf("gen mesh projector: scale must be in [%g, %g], got %v", mprjMinScale, mprjMaxScale, opts.Scale)
	}
	if !mprjIsFinite(opts.ReelRadius) || opts.ReelRadius < mprjMinReelRadius || opts.ReelRadius > mprjMaxReelRadius {
		return mprjNormalizedOpts{}, fmt.Errorf("gen mesh projector: reel-radius must be in [%g, %g], got %v", mprjMinReelRadius, mprjMaxReelRadius, opts.ReelRadius)
	}
	if !mprjIsFinite(opts.LensLength) || opts.LensLength < mprjMinLensLength || opts.LensLength > mprjMaxLensLength {
		return mprjNormalizedOpts{}, fmt.Errorf("gen mesh projector: lens-length must be in [%g, %g], got %v", mprjMinLensLength, mprjMaxLensLength, opts.LensLength)
	}
	if !mprjIsFinite(opts.BeamLength) || opts.BeamLength < mprjMinBeamLength || opts.BeamLength > mprjMaxBeamLength {
		return mprjNormalizedOpts{}, fmt.Errorf("gen mesh projector: beam-length must be in [%g, %g], got %v", mprjMinBeamLength, mprjMaxBeamLength, opts.BeamLength)
	}
	if !mprjIsFinite(opts.TiltAngle) || opts.TiltAngle < mprjMinTiltAngle || opts.TiltAngle > mprjMaxTiltAngle {
		return mprjNormalizedOpts{}, fmt.Errorf("gen mesh projector: tilt-angle must be in [%g, %g], got %v", mprjMinTiltAngle, mprjMaxTiltAngle, opts.TiltAngle)
	}
	if opts.Segments < mprjMinSegments || opts.Segments > mprjMaxSegments {
		return mprjNormalizedOpts{}, fmt.Errorf("gen mesh projector: segments must be in [%d, %d], got %d", mprjMinSegments, mprjMaxSegments, opts.Segments)
	}

	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mprjParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	bodyColor, err := parseColor(opts.BodyColor, pal.bodyHex, "body-color")
	if err != nil {
		return mprjNormalizedOpts{}, err
	}
	metalColor, err := parseColor(opts.MetalColor, pal.metalHex, "metal-color")
	if err != nil {
		return mprjNormalizedOpts{}, err
	}
	reelColor, err := parseColor(opts.ReelColor, pal.reelHex, "reel-color")
	if err != nil {
		return mprjNormalizedOpts{}, err
	}
	glassColor, err := parseColor(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mprjNormalizedOpts{}, err
	}
	lightColor, err := parseColor(opts.LightColor, pal.lightHex, "light-color")
	if err != nil {
		return mprjNormalizedOpts{}, err
	}

	return mprjNormalizedOpts{
		preset:     preset,
		scale:      opts.Scale,
		reelRadius: opts.ReelRadius,
		lensLength: opts.LensLength,
		beamLength: opts.BeamLength,
		tiltAngle:  opts.TiltAngle,
		tiltRad:    opts.TiltAngle * math.Pi / 180.0,
		segments:   opts.Segments,
		seed:       opts.Seed,
		bodyColor:  bodyColor,
		metalColor: metalColor,
		reelColor:  reelColor,
		glassColor: glassColor,
		lightColor: lightColor,
		palette:    pal,
	}, nil
}

type mprjBuilders struct {
	body  mprjSubmesh
	metal mprjSubmesh
	reel  mprjSubmesh
	glass mprjSubmesh
	light mprjSubmesh
	beam  mprjSubmesh
}

// BuildMeshProjector constructs a deterministic multi-material procedural projector prop model.
func BuildMeshProjector(opts MeshProjectorOptions) (*scenemodel.Built, MeshProjectorReport, error) {
	cfg, err := mprjNormalizeOptions(opts)
	if err != nil {
		return nil, MeshProjectorReport{}, err
	}

	var bs mprjBuilders
	rng := mprjNewRNG(cfg.seed)

	switch cfg.preset {
	case "cinema":
		mprjBuildCinema(cfg, rng, &bs)
	case "carousel":
		mprjBuildCarousel(cfg, rng, &bs)
	case "digital":
		mprjBuildDigital(cfg, rng, &bs)
	case "magiclantern":
		mprjBuildMagicLantern(cfg, rng, &bs)
	case "holo":
		mprjBuildHolo(cfg, rng, &bs)
	}

	// Ground solid projector chassis at Y = 0, then apply uniform scale.
	chassisSubs := []*mprjSubmesh{&bs.body, &bs.metal, &bs.reel, &bs.glass, &bs.light}
	allSubs := []*mprjSubmesh{&bs.body, &bs.metal, &bs.reel, &bs.glass, &bs.light, &bs.beam}
	minChassisY := math.Inf(1)
	for _, sm := range chassisSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minChassisY {
				minChassisY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minChassisY, 0) && math.Abs(minChassisY) > 1e-7 {
		dy := float32(-minChassisY)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].Y += dy
			}
		}
	}
	if cfg.scale != 1.0 {
		sc := float32(cfg.scale)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].X *= sc
				sm.positions[i].Y *= sc
				sm.positions[i].Z *= sc
			}
		}
	}

	pal := cfg.palette
	slots := []struct {
		name string
		sm   *mprjSubmesh
		mat  scenemodel.Material
	}{
		{
			name: "projector_body",
			sm:   &bs.body,
			mat: scenemodel.Material{
				Name: "projector_body",
				BaseColor: math3d.Vec4{
					X: float32(cfg.bodyColor[0]),
					Y: float32(cfg.bodyColor[1]),
					Z: float32(cfg.bodyColor[2]),
					W: 1.0,
				},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "projector_metal",
			sm:   &bs.metal,
			mat: scenemodel.Material{
				Name: "projector_metal",
				BaseColor: math3d.Vec4{
					X: float32(cfg.metalColor[0]),
					Y: float32(cfg.metalColor[1]),
					Z: float32(cfg.metalColor[2]),
					W: 1.0,
				},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "projector_reel",
			sm:   &bs.reel,
			mat: scenemodel.Material{
				Name: "projector_reel",
				BaseColor: math3d.Vec4{
					X: float32(cfg.reelColor[0]),
					Y: float32(cfg.reelColor[1]),
					Z: float32(cfg.reelColor[2]),
					W: 1.0,
				},
				Roughness: pal.reelRough,
				Metallic:  pal.reelMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "projector_glass",
			sm:   &bs.glass,
			mat: scenemodel.Material{
				Name: "projector_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 0.52,
				},
				Roughness:   0.06,
				Metallic:    0.10,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			name: "projector_light",
			sm:   &bs.light,
			mat: scenemodel.Material{
				Name: "projector_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Roughness: 0.14,
				Metallic:  0.04,
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * pal.emissive,
					Y: float32(cfg.lightColor[1]) * pal.emissive,
					Z: float32(cfg.lightColor[2]) * pal.emissive,
				},
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "projector_beam",
			sm:   &bs.beam,
			mat: scenemodel.Material{
				Name: "projector_beam",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: pal.beamAlpha,
				},
				Roughness: 0.20,
				Metallic:  0.0,
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * pal.beamGlow,
					Y: float32(cfg.lightColor[1]) * pal.beamGlow,
					Z: float32(cfg.lightColor[2]) * pal.beamGlow,
				},
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make(map[uint32]string, len(slots))
	usedMats := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.sm.positions) == 0 || len(sl.sm.indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sm.positions,
				Normals:   sl.sm.normals,
				UVs:       sl.sm.uvs,
				Indices:   sl.sm.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   sl.mat,
		})
		matNames[matID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sl.sm.indices) / 3
		for _, v := range sl.sm.positions {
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

	nodeName := "projector_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshProjectorReport{}, fmt.Errorf("gen mesh projector: build scene graph: %w", err)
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
	scenelod.NameMaterials(built, matNames)

	rep := MeshProjectorReport{
		Preset:     cfg.preset,
		Scale:      cfg.scale,
		ReelRadius: cfg.reelRadius,
		LensLength: cfg.lensLength,
		BeamLength: cfg.beamLength,
		TiltAngle:  cfg.tiltAngle,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  usedMats,
		BoundsMin:  mprjCleanVec3(bMin),
		BoundsMax:  mprjCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshProjectorGLB generates a procedural projector prop and writes it atomically to outPath.
func WriteMeshProjectorGLB(outPath string, opts MeshProjectorOptions) (MeshProjectorReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshProjectorReport{}, errors.New("gen mesh projector: output path is required")
	}

	built, rep, err := BuildMeshProjector(opts)
	if err != nil {
		return MeshProjectorReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshProjectorReport{}, fmt.Errorf("gen mesh projector: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshProjectorReport{}, fmt.Errorf("gen mesh projector: mkdir: %w", err)
	}
	if err := mprjWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshProjectorReport{}, fmt.Errorf("gen mesh projector: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mprjSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mprjSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mprjVec3 struct {
	x, y, z float64
}

func mprjAdd(a, b mprjVec3) mprjVec3 { return mprjVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mprjSub(a, b mprjVec3) mprjVec3 { return mprjVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mprjScale(a mprjVec3, s float64) mprjVec3 { return mprjVec3{a.x * s, a.y * s, a.z * s} }

func mprjCross(a, b mprjVec3) mprjVec3 {
	return mprjVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mprjUnit(a mprjVec3) mprjVec3 {
	nx, ny, nz := mprjNormalize3(a.x, a.y, a.z)
	return mprjVec3{nx, ny, nz}
}

func mprjOrthoBasis(axis mprjVec3) (mprjVec3, mprjVec3, mprjVec3) {
	w := mprjUnit(axis)
	ref := mprjVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mprjVec3{1, 0, 0}
	}
	u := mprjUnit(mprjCross(ref, w))
	v := mprjUnit(mprjCross(w, u))
	return u, v, w
}

// mprjPitchTransform rotates points and normals around the X axis at pivot so positive angle tilts +Z upward toward +Y.
type mprjPitchTransform struct {
	pivot mprjVec3
	cosA  float64
	sinA  float64
}

func mprjNewPitch(pivot mprjVec3, tiltRad float64) mprjPitchTransform {
	return mprjPitchTransform{
		pivot: pivot,
		cosA:  math.Cos(tiltRad),
		sinA:  math.Sin(tiltRad),
	}
}

func (xf mprjPitchTransform) Point(p mprjVec3) mprjVec3 {
	if xf.sinA == 0 {
		return p
	}
	dy := p.y - xf.pivot.y
	dz := p.z - xf.pivot.z
	// Pitch +Z upward toward +Y by tiltRad:
	// y' = y*cos + z*sin, z' = -y*sin + z*cos
	return mprjVec3{
		x: p.x,
		y: xf.pivot.y + dy*xf.cosA + dz*xf.sinA,
		z: xf.pivot.z - dy*xf.sinA + dz*xf.cosA,
	}
}

func (xf mprjPitchTransform) Dir(d mprjVec3) mprjVec3 {
	if xf.sinA == 0 {
		return d
	}
	return mprjVec3{
		x: d.x,
		y: d.y*xf.cosA + d.z*xf.sinA,
		z: -d.y*xf.sinA + d.z*xf.cosA,
	}
}

func (m *mprjSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mprjNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mprjSubmesh) addVertexX(p, n mprjVec3, u, v float64, xf mprjPitchTransform) uint32 {
	pt := xf.Point(p)
	nt := xf.Dir(n)
	return m.AddVertex(pt.x, pt.y, pt.z, nt.x, nt.y, nt.z, u, v)
}

func (m *mprjSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mprjSubmesh) addFlatQuadX(a, b, c, d mprjVec3, xf mprjPitchTransform) {
	n := mprjUnit(mprjCross(mprjSub(b, a), mprjSub(c, a)))
	va := m.addVertexX(a, n, 0, 0, xf)
	vb := m.addVertexX(b, n, 1, 0, xf)
	vc := m.addVertexX(c, n, 1, 1, xf)
	vd := m.addVertexX(d, n, 0, 1, xf)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

// mprjAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz), transformed by xf.
func mprjAddBox(m *mprjSubmesh, cx, cy, cz, sx, sy, sz float64, xf mprjPitchTransform) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	x0, x1 := cx-sx*0.5, cx+sx*0.5
	y0, y1 := cy-sy*0.5, cy+sy*0.5
	z0, z1 := cz-sz*0.5, cz+sz*0.5

	p000 := mprjVec3{x0, y0, z0}
	p100 := mprjVec3{x1, y0, z0}
	p110 := mprjVec3{x1, y1, z0}
	p010 := mprjVec3{x0, y1, z0}
	p001 := mprjVec3{x0, y0, z1}
	p101 := mprjVec3{x1, y0, z1}
	p111 := mprjVec3{x1, y1, z1}
	p011 := mprjVec3{x0, y1, z1}

	m.addFlatQuadX(p001, p101, p111, p011, xf) // +Z
	m.addFlatQuadX(p100, p000, p010, p110, xf) // -Z
	m.addFlatQuadX(p101, p100, p110, p111, xf) // +X
	m.addFlatQuadX(p000, p001, p011, p010, xf) // -X
	m.addFlatQuadX(p011, p111, p110, p010, xf) // +Y
	m.addFlatQuadX(p000, p100, p101, p001, xf) // -Y
}

// mprjAddTaperedBox adds a tapered frustum box from y0 to y1 centered at (cx, cz).
func mprjAddTaperedBox(m *mprjSubmesh, cx, y0, y1, cz, sx0, sz0, sx1, sz1 float64, xf mprjPitchTransform) {
	if y1 <= y0 || sx0 <= 0 || sz0 <= 0 || sx1 <= 0 || sz1 <= 0 {
		return
	}
	b00 := mprjVec3{cx - sx0*0.5, y0, cz - sz0*0.5}
	b10 := mprjVec3{cx + sx0*0.5, y0, cz - sz0*0.5}
	b11 := mprjVec3{cx + sx0*0.5, y0, cz + sz0*0.5}
	b01 := mprjVec3{cx - sx0*0.5, y0, cz + sz0*0.5}

	t00 := mprjVec3{cx - sx1*0.5, y1, cz - sz1*0.5}
	t10 := mprjVec3{cx + sx1*0.5, y1, cz - sz1*0.5}
	t11 := mprjVec3{cx + sx1*0.5, y1, cz + sz1*0.5}
	t01 := mprjVec3{cx - sx1*0.5, y1, cz + sz1*0.5}

	m.addFlatQuadX(b01, b11, t11, t01, xf) // +Z
	m.addFlatQuadX(b10, b00, t00, t10, xf) // -Z
	m.addFlatQuadX(b11, b10, t10, t11, xf) // +X
	m.addFlatQuadX(b00, b01, t01, t00, xf) // -X
	m.addFlatQuadX(t01, t11, t10, t00, xf) // +Y
	m.addFlatQuadX(b00, b10, b11, b01, xf) // -Y
}

// mprjAddCylinder adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mprjAddCylinder(m *mprjSubmesh, p0, p1 mprjVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool, xf mprjPitchTransform) {
	axis := mprjSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mprjOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mprjVec3, rad, angle float64) mprjVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mprjAdd(base, mprjAdd(mprjScale(uAxis, rad*c), mprjScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mprjVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mprjAdd(mprjScale(uAxis, c), mprjScale(vAxis, s))
		return mprjUnit(mprjAdd(mprjScale(radDir, nr), mprjScale(wAxis, nw)))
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
			va := m.addVertexX(a, n, u0, 0, xf)
			vb := m.addVertexX(b, n, u1, 0, xf)
			vc := m.addVertexX(c, n, u1, 1, xf)
			vd := m.addVertexX(d, n, u0, 1, xf)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.addVertexX(a, n0, u0, 0, xf)
			vb := m.addVertexX(b, n1, u1, 0, xf)
			vc := m.addVertexX(c, n1, u1, 1, xf)
			vd := m.addVertexX(d, n0, u0, 1, xf)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mprjScale(wAxis, -1)
		center := m.addVertexX(p0, nStart, 0.5, 0.5, xf)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.addVertexX(pt, nStart, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t), xf)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.addVertexX(p1, wAxis, 0.5, 0.5, xf)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.addVertexX(pt, wAxis, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t), xf)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mprjAddTorus builds a closed torus ring centered at center with normal along axis.
func mprjAddTorus(m *mprjSubmesh, center, axis mprjVec3, majorR, minorR float64, majorSegs, minorSegs int, xf mprjPitchTransform) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mprjOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mprjVec3, mprjVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mprjAdd(mprjScale(uAxis, ca), mprjScale(vAxis, sa))
		n := mprjUnit(mprjAdd(mprjScale(radDir, cb), mprjScale(wAxis, sb)))
		p := mprjAdd(center, mprjAdd(mprjScale(radDir, majorR+minorR*cb), mprjScale(wAxis, minorR*sb)))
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

			va := m.addVertexX(p00, n00, u0, v0, xf)
			vb := m.addVertexX(p10, n10, u1, v0, xf)
			vc := m.addVertexX(p11, n11, u1, v1, xf)
			vd := m.addVertexX(p01, n01, u0, v1, xf)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// mprjAddSphere builds a UV sphere with outward normals centered at center with radius r.
func mprjAddSphere(m *mprjSubmesh, center mprjVec3, r float64, lonSegs, latSegs int, xf mprjPitchTransform) {
	if r <= 0 || lonSegs < 6 || latSegs < 4 {
		return
	}
	for i := 0; i < latSegs; i++ {
		phi0 := -0.5*math.Pi + math.Pi*float64(i)/float64(latSegs)
		phi1 := -0.5*math.Pi + math.Pi*float64(i+1)/float64(latSegs)
		v0 := float64(i) / float64(latSegs)
		v1 := float64(i+1) / float64(latSegs)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for j := 0; j < lonSegs; j++ {
			th0 := 2.0 * math.Pi * float64(j) / float64(lonSegs)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(lonSegs)
			u0 := float64(j) / float64(lonSegs)
			u1 := float64(j+1) / float64(lonSegs)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			n00 := mprjVec3{cp0 * ct0, sp0, cp0 * st0}
			n10 := mprjVec3{cp0 * ct1, sp0, cp0 * st1}
			n11 := mprjVec3{cp1 * ct1, sp1, cp1 * st1}
			n01 := mprjVec3{cp1 * ct0, sp1, cp1 * st0}

			p00 := mprjAdd(center, mprjScale(n00, r))
			p10 := mprjAdd(center, mprjScale(n10, r))
			p11 := mprjAdd(center, mprjScale(n11, r))
			p01 := mprjAdd(center, mprjScale(n01, r))

			va := m.addVertexX(p00, n00, u0, v0, xf)
			vb := m.addVertexX(p10, n10, u1, v0, xf)
			vc := m.addVertexX(p11, n11, u1, v1, xf)
			vd := m.addVertexX(p01, n01, u0, v1, xf)

			if i > 0 {
				m.AddTri(va, vd, vb)
			}
			if i < latSegs-1 {
				m.AddTri(vb, vd, vc)
			}
		}
	}
}

// mprjAddStrut builds a rectangular beam/strut connecting p0 to p1 with cross-section (w, h).
func mprjAddStrut(m *mprjSubmesh, p0, p1 mprjVec3, w, h float64, xf mprjPitchTransform) {
	axis := mprjSub(p1, p0)
	if math.Sqrt(axis.x*axis.x+axis.y*axis.y+axis.z*axis.z) < 1e-8 || w <= 0 || h <= 0 {
		return
	}
	uAxis, vAxis, _ := mprjOrthoBasis(axis)
	hw, hh := w*0.5, h*0.5
	off := func(base mprjVec3, su, sv float64) mprjVec3 {
		return mprjAdd(base, mprjAdd(mprjScale(uAxis, su), mprjScale(vAxis, sv)))
	}
	a0 := off(p0, -hw, -hh)
	a1 := off(p0, hw, -hh)
	a2 := off(p0, hw, hh)
	a3 := off(p0, -hw, hh)
	b0 := off(p1, -hw, -hh)
	b1 := off(p1, hw, -hh)
	b2 := off(p1, hw, hh)
	b3 := off(p1, -hw, hh)

	m.addFlatQuadX(a0, a1, b1, b0, xf)
	m.addFlatQuadX(a1, a2, b2, b1, xf)
	m.addFlatQuadX(a2, a3, b3, b2, xf)
	m.addFlatQuadX(a3, a0, b0, b3, xf)
	m.addFlatQuadX(a3, a2, a1, a0, xf)
	m.addFlatQuadX(b0, b1, b2, b3, xf)
}

// mprjAddLensAssembly adds a multi-element optical projection lens barrel, glass lens, lamp core, and optional beam cone.
func mprjAddLensAssembly(bs *mprjBuilders, origin mprjVec3, baseR, lensLen, beamLen float64, segs int, xf mprjPitchTransform) {
	p0 := origin
	p1 := mprjVec3{origin.x, origin.y, origin.z + lensLen*0.30}
	p2 := mprjVec3{origin.x, origin.y, origin.z + lensLen*0.58}
	p3 := mprjVec3{origin.x, origin.y, origin.z + lensLen*0.85}
	p4 := mprjVec3{origin.x, origin.y, origin.z + lensLen}

	// Rear mount collar + stepped focus barrel + knurled ring + front lens hood.
	mprjAddCylinder(&bs.metal, p0, p1, baseR*1.12, baseR*1.04, segs, 0, false, true, true, xf)
	mprjAddCylinder(&bs.body, p1, p2, baseR*0.98, baseR*0.98, segs, 0, false, false, true, xf)
	// Knurled focus ring (ridged collar).
	mprjAddCylinder(&bs.metal,
		mprjVec3{origin.x, origin.y, origin.z + lensLen*0.38},
		mprjVec3{origin.x, origin.y, origin.z + lensLen*0.54},
		baseR*1.08, baseR*1.08, segs, 0, true, true, true, xf)
	mprjAddCylinder(&bs.metal, p2, p3, baseR*0.92, baseR*0.96, segs, 0, false, false, true, xf)
	mprjAddCylinder(&bs.metal, p3, p4, baseR*0.98, baseR*1.06, segs, 0, false, false, false, xf)

	// Glowing internal condenser lamp core right behind the front glass element.
	lampP0 := mprjVec3{origin.x, origin.y, origin.z + lensLen*0.72}
	lampP1 := mprjVec3{origin.x, origin.y, origin.z + lensLen*0.86}
	mprjAddCylinder(&bs.light, lampP0, lampP1, baseR*0.74, baseR*0.72, segs, 0, false, false, true, xf)

	// Convex optical front glass element.
	glassP0 := mprjVec3{origin.x, origin.y, origin.z + lensLen*0.88}
	glassP1 := mprjVec3{origin.x, origin.y, origin.z + lensLen*0.97}
	mprjAddCylinder(&bs.glass, glassP0, glassP1, baseR*0.84, baseR*0.76, segs, 0, false, true, true, xf)
	mprjAddTorus(&bs.metal, mprjVec3{origin.x, origin.y, origin.z + lensLen*0.98}, mprjVec3{0, 0, 1}, baseR*0.96, baseR*0.09, segs, 8, xf)

	// Translucent volumetric projection beam cone.
	if beamLen > 0 {
		beamStart := mprjVec3{origin.x, origin.y, origin.z + lensLen*0.96}
		beamEnd := mprjVec3{origin.x, origin.y, origin.z + lensLen*0.96 + beamLen}
		rStart := baseR * 0.78
		rEnd := rStart + beamLen*0.26
		mprjAddCylinder(&bs.beam, beamStart, beamEnd, rStart, rEnd, segs, 0, false, false, false, xf)
		// Subtle inner core beam for volumetric depth.
		mprjAddCylinder(&bs.beam, beamStart, mprjVec3{origin.x, origin.y, origin.z + lensLen*0.96 + beamLen*0.72}, rStart*0.48, rEnd*0.44, segs, 0, false, false, false, xf)
	}
}

// mprjAddSpokedReel adds a twin-flanged spoked metal cinema film reel with wound film strip centered at center, axis along +X.
func mprjAddSpokedReel(bs *mprjBuilders, center mprjVec3, radius, filmFill float64, segs int, spokeRot float64, xf mprjPitchTransform) {
	halfW := 0.017
	rimMinor := radius * 0.045
	if rimMinor < 0.004 {
		rimMinor = 0.004
	}
	hubR := radius * 0.22
	spokeCount := 6

	// Twin outer metal flanges (rim torus + inner hub + radial spokes).
	for _, side := range []float64{-1, 1} {
		fx := center.x + side*halfW
		fCenter := mprjVec3{fx, center.y, center.z}
		mprjAddTorus(&bs.reel, fCenter, mprjVec3{1, 0, 0}, radius, rimMinor, segs, 6, xf)
		mprjAddCylinder(&bs.reel,
			mprjVec3{fx - 0.003, center.y, center.z},
			mprjVec3{fx + 0.003, center.y, center.z},
			hubR, hubR, segs, 0, false, true, true, xf)

		spokeW := radius * 0.11
		spokeT := 0.0045
		for i := 0; i < spokeCount; i++ {
			a := spokeRot + 2.0*math.Pi*float64(i)/float64(spokeCount)
			p0 := mprjVec3{fx, center.y + hubR*0.85*math.Cos(a), center.z + hubR*0.85*math.Sin(a)}
			p1 := mprjVec3{fx, center.y + radius*0.96*math.Cos(a), center.z + radius*0.96*math.Sin(a)}
			mprjAddStrut(&bs.reel, p0, p1, spokeT, spokeW, xf)
		}
	}

	// Wound dark film strip cylinder nested between the flanges.
	filmR := hubR + (radius*0.90-hubR)*filmFill
	mprjAddCylinder(&bs.body,
		mprjVec3{center.x - halfW*0.82, center.y, center.z},
		mprjVec3{center.x + halfW*0.82, center.y, center.z},
		filmR, filmR, segs, 0, false, true, true, xf)

	// Center spindle axle & chrome locking nut.
	mprjAddCylinder(&bs.metal,
		mprjVec3{center.x - halfW - 0.022, center.y, center.z},
		mprjVec3{center.x + halfW + 0.016, center.y, center.z},
		hubR*0.36, hubR*0.34, 12, 0, false, true, true, xf)
}

// mprjBuildCinema constructs a vintage 1940s twin-reel 35mm/16mm cast-iron cinema film projector.
func mprjBuildCinema(cfg mprjNormalizedOpts, rng *mprjRNG, bs *mprjBuilders) {
	idXf := mprjNewPitch(mprjVec3{}, 0)
	pivot := mprjVec3{0, 0.145, 0}
	headXf := mprjNewPitch(pivot, cfg.tiltRad)
	segs := cfg.segments

	// Grounded cast-iron stepped base plate & 4 leveling feet.
	mprjAddBox(&bs.body, 0, 0.032, 0, 0.28, 0.034, 0.34, idXf)
	mprjAddTaperedBox(&bs.body, 0, 0.049, 0.072, 0, 0.25, 0.30, 0.18, 0.22, idXf)
	for _, sx := range []float64{-0.115, 0.115} {
		for _, sz := range []float64{-0.145, 0.145} {
			mprjAddCylinder(&bs.metal, mprjVec3{sx, 0, sz}, mprjVec3{sx, 0.016, sz}, 0.018, 0.015, 12, 0, false, true, true, idXf)
		}
	}
	// Pedestal yoke & side tilt-lock knob.
	mprjAddTaperedBox(&bs.body, 0, 0.072, 0.145, 0, 0.12, 0.11, 0.095, 0.085, idXf)
	mprjAddCylinder(&bs.metal, mprjVec3{-0.072, 0.145, 0}, mprjVec3{0.072, 0.145, 0}, 0.020, 0.020, 14, 0, false, true, true, idXf)
	mprjAddCylinder(&bs.metal, mprjVec3{-0.095, 0.145, 0}, mprjVec3{-0.072, 0.145, 0}, 0.026, 0.024, 12, 0, true, true, true, idXf)

	// Main cast-iron lamphouse & drive mechanism body (tilted with headXf).
	mprjAddBox(&bs.body, 0, 0.245, -0.01, 0.165, 0.20, 0.27, headXf)
	// Rounded top lamphouse ventilator dome.
	mprjAddTaperedBox(&bs.body, 0, 0.345, 0.395, -0.03, 0.155, 0.20, 0.12, 0.15, headXf)
	mprjAddBox(&bs.metal, 0, 0.402, -0.03, 0.128, 0.014, 0.158, headXf)

	// Cooling louvers along both sides of the lamphouse.
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 6; i++ {
			ly := 0.205 + float64(i)*0.022
			mprjAddBox(&bs.metal, side*0.085, ly, -0.04, 0.008, 0.009, 0.14, headXf)
		}
	}

	// Front shutter drum & film gate channel on +X side.
	mprjAddCylinder(&bs.body, mprjVec3{0, 0.255, 0.115}, mprjVec3{0, 0.255, 0.145}, 0.068, 0.064, segs, 0, false, true, true, headXf)
	mprjAddBox(&bs.metal, 0.092, 0.255, 0.085, 0.022, 0.12, 0.065, headXf)

	// Side control switches, rotary framing knob & pilot lamp on -X side.
	mprjAddBox(&bs.metal, -0.086, 0.195, 0.065, 0.010, 0.068, 0.095, headXf)
	for i := 0; i < 2; i++ {
		sz := 0.042 + float64(i)*0.030
		mprjAddCylinder(&bs.metal, mprjVec3{-0.090, 0.186, sz}, mprjVec3{-0.106, 0.194, sz}, 0.005, 0.004, 8, 0, false, true, true, headXf)
	}
	// Pilot lamp indicator.
	mprjAddCylinder(&bs.light, mprjVec3{-0.090, 0.214, 0.085}, mprjVec3{-0.100, 0.214, 0.085}, 0.008, 0.007, 10, 0, false, true, true, headXf)

	// Twin large spoked film reels (upper feed & rear-lower take-up) mounted on cast arms.
	rR := cfg.reelRadius
	upperCenter := mprjVec3{0.118, 0.39 + rR*0.92, 0.055 + rR*0.28}
	lowerCenter := mprjVec3{0.118, 0.24 + rR*0.35, -0.155 - rR*0.92}

	// Reel support arms.
	mprjAddStrut(&bs.body, mprjVec3{0.075, 0.33, 0.03}, mprjVec3{upperCenter.x - 0.022, upperCenter.y, upperCenter.z}, 0.022, 0.032, headXf)
	mprjAddStrut(&bs.body, mprjVec3{0.075, 0.22, -0.11}, mprjVec3{lowerCenter.x - 0.022, lowerCenter.y, lowerCenter.z}, 0.022, 0.032, headXf)

	upperFill := 0.68 + rng.Float64()*0.18
	lowerFill := 0.42 + rng.Float64()*0.20
	rotU := rng.Float64() * math.Pi / 3.0
	rotL := rng.Float64() * math.Pi / 3.0
	mprjAddSpokedReel(bs, upperCenter, rR, upperFill, segs, rotU, headXf)
	mprjAddSpokedReel(bs, lowerCenter, rR, lowerFill, segs, rotL, headXf)

	// Sprocket guide rollers and threaded film strip ribbon.
	topRoller := mprjVec3{0.118, 0.315, 0.095}
	botRoller := mprjVec3{0.118, 0.195, 0.085}
	for _, rp := range []mprjVec3{topRoller, botRoller} {
		mprjAddCylinder(&bs.metal, mprjVec3{0.082, rp.y, rp.z}, mprjVec3{0.132, rp.y, rp.z}, 0.014, 0.014, 12, 0, false, true, true, headXf)
	}
	mprjAddStrut(&bs.reel, mprjVec3{0.118, upperCenter.y - rR*0.45, upperCenter.z}, topRoller, 0.022, 0.003, headXf)
	mprjAddStrut(&bs.reel, topRoller, botRoller, 0.022, 0.003, headXf)
	mprjAddStrut(&bs.reel, botRoller, mprjVec3{0.118, lowerCenter.y + rR*0.35, lowerCenter.z}, 0.022, 0.003, headXf)

	// Multi-element optical projection lens barrel + glowing warm projection beam cone.
	mprjAddLensAssembly(bs, mprjVec3{0, 0.255, 0.145}, 0.038, cfg.lensLength, cfg.beamLength, segs, headXf)
}

// mprjBuildCarousel constructs a retro 1970s Kodak Carousel rotary slide projector.
func mprjBuildCarousel(cfg mprjNormalizedOpts, rng *mprjRNG, bs *mprjBuilders) {
	idXf := mprjNewPitch(mprjVec3{}, 0)
	pivot := mprjVec3{0, 0.04, -0.10}
	headXf := mprjNewPitch(pivot, cfg.tiltRad)
	segs := cfg.segments

	// 4 rubber leveling feet (front elevating screw foot in metal).
	for _, sx := range []float64{-0.115, 0.115} {
		mprjAddCylinder(&bs.metal, mprjVec3{sx, 0, -0.115}, mprjVec3{sx, 0.020, -0.115}, 0.016, 0.014, 10, 0, false, true, true, idXf)
		mprjAddCylinder(&bs.metal, mprjVec3{sx, 0, 0.115}, mprjVec3{sx, 0.024, 0.115}, 0.015, 0.012, 10, 0, false, true, true, idXf)
	}

	// Square retro low-profile chassis with chamfered upper collar.
	mprjAddBox(&bs.body, 0, 0.072, 0, 0.30, 0.092, 0.30, headXf)
	mprjAddTaperedBox(&bs.body, 0, 0.118, 0.132, 0, 0.30, 0.30, 0.282, 0.282, headXf)
	// Brushed chrome trim band around waist.
	mprjAddBox(&bs.metal, 0, 0.076, 0, 0.305, 0.012, 0.305, headXf)

	// Circular top slotted Kodak Carousel slide tray.
	trayR := cfg.reelRadius * 0.88
	if trayR > 0.155 {
		trayR = 0.155
	}
	trayY0 := 0.132
	trayY1 := 0.194
	// Outer drum wall & inner recessed hub.
	mprjAddCylinder(&bs.reel, mprjVec3{0, trayY0, -0.005}, mprjVec3{0, trayY1, -0.005}, trayR, trayR*0.97, segs, 0, false, true, true, headXf)
	mprjAddCylinder(&bs.metal, mprjVec3{0, trayY1, -0.005}, mprjVec3{0, trayY1 + 0.016, -0.005}, trayR*0.26, trayR*0.22, segs, 0, false, false, true, headXf)
	mprjAddTorus(&bs.metal, mprjVec3{0, trayY1 + 0.002, -0.005}, mprjVec3{0, 1, 0}, trayR*0.95, 0.005, segs, 6, headXf)

	// Radial slide slot dividers and inserted slides around the rotary tray.
	slotCount := 24
	if segs < 16 {
		slotCount = 16
	}
	for i := 0; i < slotCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(slotCount)
		ca, sa := math.Cos(a), math.Sin(a)
		p0 := mprjVec3{trayR * 0.36 * ca, trayY1 + 0.004, -0.005 + trayR*0.36*sa}
		p1 := mprjVec3{trayR * 0.94 * ca, trayY1 + 0.004, -0.005 + trayR*0.94*sa}
		mprjAddStrut(&bs.reel, p0, p1, 0.004, 0.009, headXf)
		// Deterministic subset of slightly raised white/metallic slide mounts.
		if rng.Float64() < 0.38 {
			s0 := mprjVec3{trayR * 0.42 * ca, trayY1 + 0.010, -0.005 + trayR*0.42*sa}
			s1 := mprjVec3{trayR * 0.88 * ca, trayY1 + 0.010, -0.005 + trayR*0.88*sa}
			mprjAddStrut(&bs.metal, s0, s1, 0.003, 0.008, headXf)
		}
	}

	// Side rotary focus knob, advance buttons & status lamp on +X side.
	mprjAddCylinder(&bs.metal, mprjVec3{0.150, 0.078, 0.065}, mprjVec3{0.180, 0.078, 0.065}, 0.022, 0.020, 16, 0, true, false, true, headXf)
	mprjAddBox(&bs.metal, 0.153, 0.078, -0.035, 0.010, 0.022, 0.055, headXf)
	mprjAddCylinder(&bs.light, mprjVec3{0.152, 0.098, -0.085}, mprjVec3{0.160, 0.098, -0.085}, 0.007, 0.006, 10, 0, false, false, true, headXf)

	// Rear cooling ventilation grille slats.
	for i := 0; i < 5; i++ {
		ly := 0.048 + float64(i)*0.014
		mprjAddBox(&bs.metal, 0, ly, -0.152, 0.18, 0.006, 0.006, headXf)
	}

	// Recessed front lens bay & glowing lens + volumetric beam.
	mprjAddBox(&bs.metal, 0.065, 0.076, 0.148, 0.082, 0.068, 0.012, headXf)
	mprjAddLensAssembly(bs, mprjVec3{0.065, 0.076, 0.145}, 0.030, cfg.lensLength, cfg.beamLength, segs, headXf)
}

// mprjBuildDigital constructs a sleek modern 4K conference-room / home-theater DLP digital projector.
func mprjBuildDigital(cfg mprjNormalizedOpts, rng *mprjRNG, bs *mprjBuilders) {
	idXf := mprjNewPitch(mprjVec3{}, 0)
	pivot := mprjVec3{0, 0.035, -0.08}
	headXf := mprjNewPitch(pivot, cfg.tiltRad)
	segs := cfg.segments

	// Low-profile rubber feet (grounded).
	for _, sx := range []float64{-0.145, 0.145} {
		for _, sz := range []float64{-0.105, 0.105} {
			mprjAddCylinder(&bs.metal, mprjVec3{sx, 0, sz}, mprjVec3{sx, 0.014, sz}, 0.017, 0.015, 12, 0, false, true, true, idXf)
		}
	}

	// Sleek tapered low-profile housing.
	mprjAddTaperedBox(&bs.reel, 0, 0.014, 0.038, 0, 0.34, 0.25, 0.375, 0.282, headXf)
	mprjAddBox(&bs.body, 0, 0.068, 0, 0.38, 0.062, 0.285, headXf)
	mprjAddTaperedBox(&bs.body, 0, 0.099, 0.114, 0, 0.38, 0.285, 0.355, 0.260, headXf)

	// Offset recessed optical lens bay on front-right (+X) side.
	lensX := 0.092
	lensY := 0.066
	mprjAddCylinder(&bs.metal, mprjVec3{lensX, lensY, 0.125}, mprjVec3{lensX, lensY, 0.146}, 0.044, 0.048, segs, 0, false, true, true, headXf)
	// Digital projectors have shorter protruding barrels.
	mprjAddLensAssembly(bs, mprjVec3{lensX, lensY, 0.130}, 0.034, cfg.lensLength*0.65, cfg.beamLength, segs, headXf)

	// Front-left intake ventilation grille with horizontal slats.
	mprjAddBox(&bs.metal, -0.075, 0.066, 0.142, 0.185, 0.056, 0.008, headXf)
	for i := 0; i < 6; i++ {
		ly := 0.044 + float64(i)*0.009
		mprjAddBox(&bs.reel, -0.075, ly, 0.146, 0.175, 0.004, 0.006, headXf)
	}
	// Side exhaust louvers.
	for _, side := range []float64{-1, 1} {
		for i := 0; i < 5; i++ {
			ly := 0.048 + float64(i)*0.010
			mprjAddBox(&bs.metal, side*0.191, ly, -0.01, 0.006, 0.005, 0.14, headXf)
		}
	}

	// Rear I/O port panel recess (HDMI / power connectors).
	mprjAddBox(&bs.metal, 0, 0.064, -0.144, 0.24, 0.038, 0.006, headXf)
	for i := 0; i < 4; i++ {
		px := -0.08 + float64(i)*0.048
		mprjAddBox(&bs.reel, px, 0.064, -0.147, 0.022, 0.012, 0.005, headXf)
	}

	// Top control keypad bezel + focus/zoom slider ring + 3 glowing status LEDs.
	mprjAddBox(&bs.reel, -0.04, 0.116, -0.02, 0.12, 0.005, 0.075, headXf)
	mprjAddCylinder(&bs.metal, mprjVec3{lensX, 0.112, 0.045}, mprjVec3{lensX, 0.119, 0.045}, 0.032, 0.030, segs, 0, true, false, true, headXf)
	ledOffset := (rng.Float64() - 0.5) * 0.004
	for i := 0; i < 3; i++ {
		lx := -0.075 + float64(i)*0.026 + ledOffset
		mprjAddCylinder(&bs.light, mprjVec3{lx, 0.118, 0.002}, mprjVec3{lx, 0.123, 0.002}, 0.005, 0.0045, 10, 0, false, false, true, headXf)
	}
}

// mprjBuildMagicLantern constructs a Victorian riveted-tin and brass oil-lamp magic lantern projector.
func mprjBuildMagicLantern(cfg mprjNormalizedOpts, rng *mprjRNG, bs *mprjBuilders) {
	idXf := mprjNewPitch(mprjVec3{}, 0)
	pivot := mprjVec3{0, 0.045, 0}
	headXf := mprjNewPitch(pivot, cfg.tiltRad)
	segs := cfg.segments

	// Ornate stepped plinth base with 4 turned brass ball feet.
	mprjAddBox(&bs.body, 0, 0.036, 0.02, 0.24, 0.026, 0.34, idXf)
	mprjAddTaperedBox(&bs.metal, 0, 0.049, 0.062, 0.02, 0.23, 0.33, 0.21, 0.31, idXf)
	for _, sx := range []float64{-0.10, 0.10} {
		for _, sz := range []float64{-0.13, 0.17} {
			mprjAddSphere(&bs.metal, mprjVec3{sx, 0.013, sz}, 0.014, 10, 8, idXf)
		}
	}

	// Upright riveted japanned-tin lamphouse box.
	mprjAddBox(&bs.body, 0, 0.172, -0.03, 0.175, 0.22, 0.21, headXf)
	// Brass corner angle strips & decorative rivets along vertical seams.
	for _, sx := range []float64{-0.088, 0.088} {
		for _, sz := range []float64{-0.135, 0.075} {
			mprjAddBox(&bs.metal, sx, 0.172, sz, 0.012, 0.224, 0.012, headXf)
			for r := 0; r < 5; r++ {
				ry := 0.085 + float64(r)*0.044
				mprjAddSphere(&bs.metal, mprjVec3{sx * 1.04, ry, sz}, 0.0045, 8, 6, headXf)
			}
		}
	}

	// Hinged side access door on +X with brass hinges, latch, and glowing ruby peephole.
	mprjAddBox(&bs.body, 0.091, 0.168, -0.03, 0.008, 0.155, 0.135, headXf)
	for _, hy := range []float64{0.12, 0.215} {
		mprjAddCylinder(&bs.metal, mprjVec3{0.095, hy, -0.098}, mprjVec3{0.095, hy + 0.018, -0.098}, 0.005, 0.005, 8, 0, false, true, true, headXf)
	}
	// Door latch handle.
	mprjAddCylinder(&bs.metal, mprjVec3{0.094, 0.168, 0.025}, mprjVec3{0.112, 0.168, 0.025}, 0.005, 0.007, 10, 0, false, false, true, headXf)
	// Circular brass peephole frame + glowing warm oil-lamp window.
	mprjAddTorus(&bs.metal, mprjVec3{0.096, 0.176, -0.03}, mprjVec3{1, 0, 0}, 0.022, 0.004, 16, 6, headXf)
	mprjAddCylinder(&bs.light, mprjVec3{0.092, 0.176, -0.03}, mprjVec3{0.096, 0.176, -0.03}, 0.019, 0.019, 14, 0, false, false, true, headXf)

	// Tall multi-tiered Victorian chimney flue with brass collar and spark-arrester dome cap.
	chimJitter := (rng.Float64() - 0.5) * 0.012
	mprjAddTaperedBox(&bs.body, 0, 0.282, 0.345, -0.03, 0.175, 0.21, 0.095, 0.095, headXf)
	mprjAddCylinder(&bs.body, mprjVec3{0, 0.345, -0.03}, mprjVec3{0, 0.475 + chimJitter, -0.03}, 0.044, 0.040, segs, 0, false, false, true, headXf)
	mprjAddTorus(&bs.metal, mprjVec3{0, 0.352, -0.03}, mprjVec3{0, 1, 0}, 0.046, 0.006, segs, 6, headXf)
	mprjAddCylinder(&bs.metal, mprjVec3{0, 0.468 + chimJitter, -0.03}, mprjVec3{0, 0.492 + chimJitter, -0.03}, 0.056, 0.052, segs, 0, false, true, true, headXf)
	// Domed chimney rain/spark cap supported on 4 small struts.
	capY := 0.520 + chimJitter
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		mprjAddStrut(&bs.metal,
			mprjVec3{0.038 * math.Cos(a), 0.488 + chimJitter, -0.03 + 0.038*math.Sin(a)},
			mprjVec3{0.038 * math.Cos(a), capY, -0.03 + 0.038*math.Sin(a)},
			0.005, 0.005, headXf)
	}
	mprjAddCylinder(&bs.body, mprjVec3{0, capY, -0.03}, mprjVec3{0, capY + 0.022, -0.03}, 0.062, 0.018, segs, 0, false, true, true, headXf)
	mprjAddSphere(&bs.metal, mprjVec3{0, capY + 0.026, -0.03}, 0.011, 10, 8, headXf)

	// Wooden/mahogany lantern slide carrier stage sticking out on both sides.
	mprjAddBox(&bs.reel, 0, 0.168, 0.105, 0.24, 0.105, 0.022, headXf)
	mprjAddBox(&bs.metal, 0, 0.168, 0.088, 0.125, 0.125, 0.018, headXf)

	// Pleated condenser bellows between slide stage and brass telescoping lens barrel.
	for i := 0; i < 4; i++ {
		z0 := 0.118 + float64(i)*0.016
		rA := 0.054 - float64(i)*0.004
		mprjAddCylinder(&bs.body, mprjVec3{0, 0.168, z0}, mprjVec3{0, 0.168, z0 + 0.008}, rA, rA*0.86, 12, 0, true, false, false, headXf)
		mprjAddCylinder(&bs.body, mprjVec3{0, 0.168, z0 + 0.008}, mprjVec3{0, 0.168, z0 + 0.016}, rA*0.86, rA*0.95, 12, 0, true, false, false, headXf)
	}

	// Rack-and-pinion brass focus knob underneath the lens barrel.
	mprjAddCylinder(&bs.metal, mprjVec3{-0.048, 0.122, 0.21}, mprjVec3{0.048, 0.122, 0.21}, 0.006, 0.006, 10, 0, false, true, true, headXf)
	for _, side := range []float64{-0.052, 0.052} {
		mprjAddCylinder(&bs.metal, mprjVec3{side, 0.122, 0.21}, mprjVec3{side * 1.15, 0.122, 0.21}, 0.017, 0.017, 14, 0, true, true, true, headXf)
	}

	// Brass telescoping objective lens + warm glowing limelight beam.
	mprjAddLensAssembly(bs, mprjVec3{0, 0.168, 0.182}, 0.036, cfg.lensLength, cfg.beamLength, segs, headXf)
}

// mprjBuildHolo constructs a sci-fi armored circular tabletop tactical hologram projector
// emitting a glowing cyan translucent volumetric cone and floating holographic terrain/orb.
func mprjBuildHolo(cfg mprjNormalizedOpts, rng *mprjRNG, bs *mprjBuilders) {
	idXf := mprjNewPitch(mprjVec3{}, 0)
	pivot := mprjVec3{0, 0.085, 0}
	headXf := mprjNewPitch(pivot, cfg.tiltRad)
	segs := cfg.segments

	baseR := 0.21 + (cfg.reelRadius-mprjDefaultReelRadius)*0.35
	if baseR < 0.14 {
		baseR = 0.14
	}

	// Armored octagonal/circular base pad (grounded at Y = 0).
	mprjAddCylinder(&bs.body, mprjVec3{0, 0, 0}, mprjVec3{0, 0.038, 0}, baseR*1.06, baseR*0.98, segs, 0, false, true, true, idXf)
	mprjAddCylinder(&bs.metal, mprjVec3{0, 0.038, 0}, mprjVec3{0, 0.068, 0}, baseR*0.92, baseR*0.84, segs, 0, false, false, true, idXf)
	mprjAddCylinder(&bs.body, mprjVec3{0, 0.068, 0}, mprjVec3{0, 0.095, 0}, baseR*0.86, baseR*0.72, segs, 0, false, false, true, idXf)

	// 6 radial armored buttress stabilizer legs + glowing cyan accent strips.
	legCount := 6
	for i := 0; i < legCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(legCount)
		ca, sa := math.Cos(a), math.Sin(a)
		pInner := mprjVec3{baseR * 0.66 * ca, 0.088, baseR * 0.66 * sa}
		pOuter := mprjVec3{baseR * 1.12 * ca, 0.018, baseR * 1.12 * sa}
		mprjAddStrut(&bs.body, pInner, pOuter, 0.036, 0.032, idXf)
		// Stabilizer foot pad grounded at Y=0.
		mprjAddCylinder(&bs.metal,
			mprjVec3{baseR * 1.10 * ca, 0, baseR * 1.10 * sa},
			mprjVec3{baseR * 1.10 * ca, 0.022, baseR * 1.10 * sa},
			0.024, 0.020, 8, a, true, true, true, idXf)
		// Glowing cyan accent slit on each buttress.
		mprjAddStrut(&bs.light,
			mprjVec3{baseR * 0.78 * ca, 0.075, baseR * 0.78 * sa},
			mprjVec3{baseR * 1.02 * ca, 0.038, baseR * 1.02 * sa},
			0.010, 0.007, idXf)
	}

	// Tilted tactical emitter ring, radial emitter fins/petals, and optical crystal core.
	emitR := baseR * 0.62
	mprjAddTorus(&bs.metal, mprjVec3{0, 0.098, 0}, mprjVec3{0, 1, 0}, emitR, 0.016, segs, 8, headXf)
	finCount := 8
	for i := 0; i < finCount; i++ {
		a := 2.0*math.Pi*float64(i)/float64(finCount) + math.Pi/8.0
		ca, sa := math.Cos(a), math.Sin(a)
		mprjAddStrut(&bs.reel,
			mprjVec3{emitR * 1.10 * ca, 0.092, emitR * 1.10 * sa},
			mprjVec3{emitR * 0.64 * ca, 0.125 + cfg.lensLength*0.18, emitR * 0.64 * sa},
			0.022, 0.010, headXf)
	}

	// Central glowing emitter dish + multi-ring cyan optical lens.
	dishTop := 0.105 + cfg.lensLength*0.16
	mprjAddCylinder(&bs.light, mprjVec3{0, 0.088, 0}, mprjVec3{0, dishTop, 0}, emitR*0.56, emitR*0.48, segs, 0, false, false, true, headXf)
	mprjAddCylinder(&bs.glass, mprjVec3{0, dishTop, 0}, mprjVec3{0, dishTop + 0.018, 0}, emitR*0.58, emitR*0.42, segs, 0, false, true, true, headXf)

	// Upward glowing cyan volumetric hologram cone & floating tactical orb/terrain.
	if cfg.beamLength > 0 {
		coneH := cfg.beamLength * 0.72
		if coneH < 0.18 {
			coneH = 0.18
		}
		coneY0 := dishTop + 0.012
		coneY1 := coneY0 + coneH
		r0 := emitR * 0.44
		r1 := r0 + coneH*0.42

		// Outer & inner translucent volumetric projection cones.
		mprjAddCylinder(&bs.beam, mprjVec3{0, coneY0, 0}, mprjVec3{0, coneY1, 0}, r0, r1, segs, 0, false, false, false, headXf)
		mprjAddCylinder(&bs.beam, mprjVec3{0, coneY0, 0}, mprjVec3{0, coneY0 + coneH*0.82, 0}, r0*0.52, r1*0.52, segs, 0, false, false, false, headXf)

		// Floating tactical hologram orb + orbiting data rings + terraced tactical terrain peaks.
		orbCenter := mprjVec3{0, coneY0 + coneH*0.66, 0}
		orbR := r1 * 0.34
		mprjAddSphere(&bs.beam, orbCenter, orbR, segs, max(8, segs/2), headXf)
		mprjAddTorus(&bs.light, orbCenter, mprjUnit(mprjVec3{0.25, 1.0, 0.18}), orbR*1.48, orbR*0.055, segs, 6, headXf)
		mprjAddTorus(&bs.light, orbCenter, mprjUnit(mprjVec3{-0.38, 0.85, 0.35}), orbR*1.22, orbR*0.04, segs, 6, headXf)

		// Floating holographic tactical terrain disc below the orb with deterministic seed peaks.
		discY := coneY0 + coneH*0.36
		discR := r0 + (r1-r0)*0.36
		mprjAddTorus(&bs.light, mprjVec3{0, discY, 0}, mprjVec3{0, 1, 0}, discR*0.78, 0.004, segs, 6, headXf)
		for i := 0; i < 5; i++ {
			ang := rng.Float64() * 2.0 * math.Pi
			dist := (0.12 + rng.Float64()*0.50) * discR
			peakH := (0.04 + rng.Float64()*0.07) * coneH
			peakR := 0.018 + rng.Float64()*0.022
			px := dist * math.Cos(ang)
			pz := dist * math.Sin(ang)
			mprjAddCylinder(&bs.beam, mprjVec3{px, discY, pz}, mprjVec3{px, discY + peakH, pz}, peakR, peakR*0.18, 6, ang, true, true, true, headXf)
		}
	}
}

func mprjNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mprjRNG struct {
	state uint64
}

func mprjNewRNG(seed int64) *mprjRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mprjRNG{state: s}
}

func (r *mprjRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mprjRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mprjCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mprjCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mprjCleanZero(v[0]), mprjCleanZero(v[1]), mprjCleanZero(v[2])}
}

func mprjIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mprjParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mprjSRGBToLinear(float64(r) / 255.0),
		mprjSRGBToLinear(float64(g) / 255.0),
		mprjSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mprjSRGBToLinear(c float64) float64 {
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

func mprjWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshprojector-*.tmp")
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
