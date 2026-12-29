package authormeshdam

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
	mcrtrDefaultPreset      = "lunar"
	mcrtrDefaultRadius      = 4.0
	mcrtrDefaultDepth       = 1.2
	mcrtrDefaultRimHeight   = 0.55
	mcrtrDefaultCentralPeak = 0.35
	mcrtrDefaultEjectaCount = 18
	mcrtrDefaultRings       = 24
	mcrtrDefaultSegments    = 48
	mcrtrDefaultNoiseAmp    = 0.25
	mcrtrDefaultSeed        = int64(1)

	mcrtrMinRings    = 8
	mcrtrMaxRings    = 96
	mcrtrMinSegments = 12
	mcrtrMaxSegments = 128
	mcrtrMaxEjecta   = 200
)

// MeshCraterOptions configures BuildMeshCrater and WriteMeshCraterGLB.
type MeshCraterOptions struct {
	Preset      string
	Radius      float64
	Depth       float64
	RimHeight   float64
	CentralPeak float64
	EjectaCount int
	Rings       int
	Segments    int
	NoiseAmp    float64
	Seed        int64
	GroundColor string
	RimColor    string
	FloorColor  string
	AccentColor string
}

// DefaultMeshCraterOptions returns the default procedural crater terrain-feature options.
func DefaultMeshCraterOptions() MeshCraterOptions {
	return MeshCraterOptions{
		Preset:      mcrtrDefaultPreset,
		Radius:      mcrtrDefaultRadius,
		Depth:       mcrtrDefaultDepth,
		RimHeight:   mcrtrDefaultRimHeight,
		CentralPeak: mcrtrDefaultCentralPeak,
		EjectaCount: mcrtrDefaultEjectaCount,
		Rings:       mcrtrDefaultRings,
		Segments:    mcrtrDefaultSegments,
		NoiseAmp:    mcrtrDefaultNoiseAmp,
		Seed:        mcrtrDefaultSeed,
	}
}

// MeshCraterReport summarizes a BuildMeshCrater or WriteMeshCraterGLB run.
type MeshCraterReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Radius      float64    `json:"radius"`
	Depth       float64    `json:"depth"`
	RimHeight   float64    `json:"rimHeight"`
	CentralPeak float64    `json:"centralPeak"`
	EjectaCount int        `json:"ejectaCount"`
	Rings       int        `json:"rings"`
	Segments    int        `json:"segments"`
	NoiseAmp    float64    `json:"noiseAmp"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcrtrPalette struct {
	groundHex string
	rimHex    string
	floorHex  string
	accentHex string

	groundRough float32
	groundMetal float32
	rimRough    float32
	rimMetal    float32
	floorRough  float32
	floorMetal  float32
	floorGlow   float32
	accentRough float32
	accentMetal float32
	accentGlow  float32

	outerScale float64
	floorSplit float64
	rimSplit   float64
}

func mcrtrPresetPalette(preset string) mcrtrPalette {
	switch preset {
	case "meteor":
		return mcrtrPalette{
			groundHex:   "#5c4d3e",
			rimHex:      "#3b312a",
			floorHex:    "#221c19",
			accentHex:   "#6b584c",
			groundRough: 0.90,
			groundMetal: 0.02,
			rimRough:    0.84,
			rimMetal:    0.05,
			floorRough:  0.78,
			floorMetal:  0.08,
			floorGlow:   0.18,
			accentRough: 0.36,
			accentMetal: 0.78,
			accentGlow:  0.35,
			outerScale:  1.90,
			floorSplit:  0.42,
			rimSplit:    1.22,
		}
	case "bomb":
		return mcrtrPalette{
			groundHex:   "#5b533e",
			rimHex:      "#453626",
			floorHex:    "#2e3d42",
			accentHex:   "#8c7d62",
			groundRough: 0.92,
			groundMetal: 0.01,
			rimRough:    0.88,
			rimMetal:    0.02,
			floorRough:  0.10,
			floorMetal:  0.04,
			floorGlow:   0.0,
			accentRough: 0.86,
			accentMetal: 0.04,
			accentGlow:  0.0,
			outerScale:  1.80,
			floorSplit:  0.46,
			rimSplit:    1.16,
		}
	case "caldera":
		return mcrtrPalette{
			groundHex:   "#3d3a38",
			rimHex:      "#2b2827",
			floorHex:    "#261d1a",
			accentHex:   "#4a433f",
			groundRough: 0.88,
			groundMetal: 0.04,
			rimRough:    0.82,
			rimMetal:    0.06,
			floorRough:  0.65,
			floorMetal:  0.05,
			floorGlow:   0.45,
			accentRough: 0.84,
			accentMetal: 0.06,
			accentGlow:  0.0,
			outerScale:  1.85,
			floorSplit:  0.54,
			rimSplit:    1.18,
		}
	case "alien":
		return mcrtrPalette{
			groundHex:   "#2f3142",
			rimHex:      "#1d202e",
			floorHex:    "#22d3ee",
			accentHex:   "#7c3aed",
			groundRough: 0.80,
			groundMetal: 0.08,
			rimRough:    0.22,
			rimMetal:    0.25,
			floorRough:  0.24,
			floorMetal:  0.12,
			floorGlow:   0.90,
			accentRough: 0.16,
			accentMetal: 0.18,
			accentGlow:  0.65,
			outerScale:  1.88,
			floorSplit:  0.46,
			rimSplit:    1.20,
		}
	default: // lunar
		return mcrtrPalette{
			groundHex:   "#8c8d90",
			rimHex:      "#75767a",
			floorHex:    "#64666b",
			accentHex:   "#98999e",
			groundRough: 0.94,
			groundMetal: 0.01,
			rimRough:    0.92,
			rimMetal:    0.02,
			floorRough:  0.90,
			floorMetal:  0.02,
			floorGlow:   0.0,
			accentRough: 0.91,
			accentMetal: 0.03,
			accentGlow:  0.0,
			outerScale:  1.85,
			floorSplit:  0.48,
			rimSplit:    1.18,
		}
	}
}

type mcrtrNormalizedOpts struct {
	preset      string
	radius      float64
	depth       float64
	rimHeight   float64
	centralPeak float64
	ejectaCount int
	rings       int
	segments    int
	noiseAmp    float64
	seed        int64
	groundColor [3]float64
	rimColor    [3]float64
	floorColor  [3]float64
	accentColor [3]float64
	palette     mcrtrPalette
}

func mcrtrNormalizeOptions(opts MeshCraterOptions) (mcrtrNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcrtrDefaultPreset
	}
	switch preset {
	case "lunar", "meteor", "bomb", "caldera", "alien":
	default:
		return mcrtrNormalizedOpts{}, fmt.Errorf("gen mesh crater: unsupported preset %q (want lunar, meteor, bomb, caldera, or alien)", opts.Preset)
	}

	if !mcrtrIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mcrtrNormalizedOpts{}, fmt.Errorf("gen mesh crater: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mcrtrIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mcrtrNormalizedOpts{}, fmt.Errorf("gen mesh crater: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mcrtrIsFinite(opts.RimHeight) || opts.RimHeight < 0 {
		return mcrtrNormalizedOpts{}, fmt.Errorf("gen mesh crater: rim-height must be finite and >= 0, got %v", opts.RimHeight)
	}
	if !mcrtrIsFinite(opts.CentralPeak) || opts.CentralPeak < 0 || opts.CentralPeak > 1 {
		return mcrtrNormalizedOpts{}, fmt.Errorf("gen mesh crater: central-peak must be in [0, 1], got %v", opts.CentralPeak)
	}
	if opts.EjectaCount < 0 || opts.EjectaCount > mcrtrMaxEjecta {
		return mcrtrNormalizedOpts{}, fmt.Errorf("gen mesh crater: ejecta must be in [0, %d], got %d", mcrtrMaxEjecta, opts.EjectaCount)
	}
	if opts.Rings < mcrtrMinRings || opts.Rings > mcrtrMaxRings {
		return mcrtrNormalizedOpts{}, fmt.Errorf("gen mesh crater: rings must be in [%d, %d], got %d", mcrtrMinRings, mcrtrMaxRings, opts.Rings)
	}
	if opts.Segments < mcrtrMinSegments || opts.Segments > mcrtrMaxSegments {
		return mcrtrNormalizedOpts{}, fmt.Errorf("gen mesh crater: segments must be in [%d, %d], got %d", mcrtrMinSegments, mcrtrMaxSegments, opts.Segments)
	}
	if !mcrtrIsFinite(opts.NoiseAmp) || opts.NoiseAmp < 0 || opts.NoiseAmp > 1 {
		return mcrtrNormalizedOpts{}, fmt.Errorf("gen mesh crater: noise must be in [0, 1], got %v", opts.NoiseAmp)
	}

	pal := mcrtrPresetPalette(preset)

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mcrtrParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	groundColor, err := parseOrDefault(opts.GroundColor, pal.groundHex, "ground-color")
	if err != nil {
		return mcrtrNormalizedOpts{}, err
	}
	rimColor, err := parseOrDefault(opts.RimColor, pal.rimHex, "rim-color")
	if err != nil {
		return mcrtrNormalizedOpts{}, err
	}
	floorColor, err := parseOrDefault(opts.FloorColor, pal.floorHex, "floor-color")
	if err != nil {
		return mcrtrNormalizedOpts{}, err
	}
	accentColor, err := parseOrDefault(opts.AccentColor, pal.accentHex, "accent-color")
	if err != nil {
		return mcrtrNormalizedOpts{}, err
	}

	return mcrtrNormalizedOpts{
		preset:      preset,
		radius:      opts.Radius,
		depth:       opts.Depth,
		rimHeight:   opts.RimHeight,
		centralPeak: opts.CentralPeak,
		ejectaCount: opts.EjectaCount,
		rings:       opts.Rings,
		segments:    opts.Segments,
		noiseAmp:    opts.NoiseAmp,
		seed:        opts.Seed,
		groundColor: groundColor,
		rimColor:    rimColor,
		floorColor:  floorColor,
		accentColor: accentColor,
		palette:     pal,
	}, nil
}

// BuildMeshCrater constructs a deterministic procedural impact crater or caldera terrain-feature model.
func BuildMeshCrater(opts MeshCraterOptions) (*scenemodel.Built, MeshCraterReport, error) {
	cfg, err := mcrtrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCraterReport{}, err
	}

	groundMesh := &mcrtrSubmesh{}
	rimMesh := &mcrtrSubmesh{}
	floorMesh := &mcrtrSubmesh{}
	accentMesh := &mcrtrSubmesh{}

	rng := mcrtrNewRNG(cfg.seed)
	field := mcrtrNewField(cfg, rng)

	// Build continuous radial crater terrain split across floor, rim, and outer ground submeshes.
	mcrtrBuildTerrain(cfg, field, groundMesh, rimMesh, floorMesh)

	// Add preset-specific 3D surface features, central objects, and scattered ejecta.
	switch cfg.preset {
	case "lunar":
		mcrtrBuildLunarDetails(cfg, field, rng, accentMesh)
	case "meteor":
		mcrtrBuildMeteorDetails(cfg, field, rng, floorMesh, accentMesh)
	case "bomb":
		mcrtrBuildBombDetails(cfg, field, rng, floorMesh, accentMesh)
	case "caldera":
		mcrtrBuildCalderaDetails(cfg, field, rng, floorMesh, accentMesh)
	case "alien":
		mcrtrBuildAlienDetails(cfg, field, rng, floorMesh, accentMesh)
	}

	pal := cfg.palette

	floorEmissive := math3d.Vec3{}
	if pal.floorGlow > 0 {
		if cfg.preset == "caldera" || cfg.preset == "meteor" {
			// Warm volcanic / molten ember glow.
			floorEmissive = math3d.Vec3{
				X: 0.95 * pal.floorGlow,
				Y: 0.28 * pal.floorGlow,
				Z: 0.05 * pal.floorGlow,
			}
		} else {
			floorEmissive = math3d.Vec3{
				X: float32(cfg.floorColor[0]) * pal.floorGlow,
				Y: float32(cfg.floorColor[1]) * pal.floorGlow,
				Z: float32(cfg.floorColor[2]) * pal.floorGlow,
			}
		}
	}

	accentEmissive := math3d.Vec3{}
	if pal.accentGlow > 0 {
		if cfg.preset == "meteor" {
			accentEmissive = math3d.Vec3{
				X: 0.90 * pal.accentGlow,
				Y: 0.30 * pal.accentGlow,
				Z: 0.06 * pal.accentGlow,
			}
		} else {
			accentEmissive = math3d.Vec3{
				X: float32(cfg.accentColor[0]) * pal.accentGlow,
				Y: float32(cfg.accentColor[1]) * pal.accentGlow,
				Z: float32(cfg.accentColor[2]) * pal.accentGlow,
			}
		}
	}

	specs := []struct {
		mesh *mcrtrSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: groundMesh,
			mat: scenemodel.Material{
				Name:      "crater_ground",
				BaseColor: math3d.Vec4{X: float32(cfg.groundColor[0]), Y: float32(cfg.groundColor[1]), Z: float32(cfg.groundColor[2]), W: 1.0},
				Roughness: pal.groundRough,
				Metallic:  pal.groundMetal,
			},
		},
		{
			mesh: rimMesh,
			mat: scenemodel.Material{
				Name:      "crater_rim",
				BaseColor: math3d.Vec4{X: float32(cfg.rimColor[0]), Y: float32(cfg.rimColor[1]), Z: float32(cfg.rimColor[2]), W: 1.0},
				Roughness: pal.rimRough,
				Metallic:  pal.rimMetal,
			},
		},
		{
			mesh: floorMesh,
			mat: scenemodel.Material{
				Name:      "crater_floor",
				BaseColor: math3d.Vec4{X: float32(cfg.floorColor[0]), Y: float32(cfg.floorColor[1]), Z: float32(cfg.floorColor[2]), W: 1.0},
				Roughness: pal.floorRough,
				Metallic:  pal.floorMetal,
				Emissive:  floorEmissive,
			},
		},
		{
			mesh: accentMesh,
			mat: scenemodel.Material{
				Name:      "crater_accent",
				BaseColor: math3d.Vec4{X: float32(cfg.accentColor[0]), Y: float32(cfg.accentColor[1]), Z: float32(cfg.accentColor[2]), W: 1.0},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
				Emissive:  accentEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("crater")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCraterReport{}, fmt.Errorf("gen mesh crater: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crater": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "crater",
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

	rep := MeshCraterReport{
		Preset:      cfg.preset,
		Radius:      cfg.radius,
		Depth:       cfg.depth,
		RimHeight:   cfg.rimHeight,
		CentralPeak: cfg.centralPeak,
		EjectaCount: cfg.ejectaCount,
		Rings:       cfg.rings,
		Segments:    cfg.segments,
		NoiseAmp:    cfg.noiseAmp,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mcrtrCleanVec3(bMin),
		BoundsMax:   mcrtrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCraterGLB generates a procedural crater terrain-feature mesh and writes it atomically to outPath.
func WriteMeshCraterGLB(outPath string, opts MeshCraterOptions) (MeshCraterReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCraterReport{}, errors.New("gen mesh crater: output path is required")
	}

	built, rep, err := BuildMeshCrater(opts)
	if err != nil {
		return MeshCraterReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCraterReport{}, fmt.Errorf("gen mesh crater: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCraterReport{}, fmt.Errorf("gen mesh crater: mkdir: %w", err)
	}
	if err := mcrtrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCraterReport{}, fmt.Errorf("gen mesh crater: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mcrtrField evaluates the deterministic crater heightfield and surface normals.
type mcrtrField struct {
	cfg        mcrtrNormalizedOpts
	outerR     float64
	phaseA     float64
	phaseB     float64
	phaseC     float64
	rayCount   int
	rayPhase   float64
	noiseSeedX float64
	noiseSeedZ float64
}

func mcrtrNewField(cfg mcrtrNormalizedOpts, rng *mcrtrRNG) *mcrtrField {
	rayCount := 7 + int(rng.NextUint64()%5)
	if cfg.preset == "meteor" {
		rayCount = 9 + int(rng.NextUint64()%6)
	} else if cfg.preset == "alien" {
		rayCount = 6 + int(rng.NextUint64()%4)
	}
	return &mcrtrField{
		cfg:        cfg,
		outerR:     cfg.radius * cfg.palette.outerScale,
		phaseA:     rng.Float64() * math.Pi * 2.0,
		phaseB:     rng.Float64() * math.Pi * 2.0,
		phaseC:     rng.Float64() * math.Pi * 2.0,
		rayCount:   rayCount,
		rayPhase:   rng.Float64() * math.Pi * 2.0,
		noiseSeedX: (rng.Float64() - 0.5) * 40.0,
		noiseSeedZ: (rng.Float64() - 0.5) * 40.0,
	}
}

// height evaluates the continuous crater elevation at world coordinates (x, z).
func (f *mcrtrField) height(x, z float64) float64 {
	r := math.Hypot(x, z)
	theta := math.Atan2(z, x)
	u := r / f.cfg.radius
	uMax := f.cfg.palette.outerScale

	// Outer boundary taper smoothly brings elevation to 0 at r = outerR.
	edgeFade := 1.0 - mcrtrSmoothstep(uMax*0.78, uMax, u)
	if edgeFade <= 0 {
		return 0
	}

	// Organic angular rim warping.
	warpAmp := 0.04 + 0.08*f.cfg.noiseAmp
	if f.cfg.preset == "bomb" {
		warpAmp *= 1.45
	} else if f.cfg.preset == "caldera" {
		warpAmp *= 1.15
	}
	rimWarp := 1.0 +
		warpAmp*0.55*math.Sin(2.0*theta+f.phaseA) +
		warpAmp*0.35*math.Sin(3.0*theta+f.phaseB) +
		warpAmp*0.25*math.Cos(5.0*theta+f.phaseC)
	uw := u / rimWarp

	D := f.cfg.depth
	H := f.cfg.rimHeight
	peak := f.cfg.centralPeak

	var y float64
	switch f.cfg.preset {
	case "lunar":
		// Wide parabolic impact basin with subtle concentric slump terraces and raised ejecta rim.
		if uw < 1.0 {
			bowl := -D * (1.0 - math.Pow(uw, 2.2))
			// Two concentric slumping terraces on the inner wall.
			terrace1 := 0.045 * D * math.Sin(math.Pi*mcrtrClamp((uw-0.50)/0.22, 0, 1))
			terrace2 := 0.032 * D * math.Sin(math.Pi*mcrtrClamp((uw-0.74)/0.18, 0, 1))
			rimRise := H * math.Pow(mcrtrSmoothstep(0.62, 1.0, uw), 1.6)
			y = bowl + terrace1 + terrace2 + rimRise
		} else {
			t := (uw - 1.0) / (uMax - 1.0)
			y = H * math.Exp(-3.4*t)
		}
		// Central rebound peak.
		if peak > 0 {
			pR := uw / 0.30
			y += peak * D * 0.62 * math.Exp(-pR*pR*1.8)
		}

	case "meteor":
		// Deep steep-walled scorched pit with strong starburst ejecta ridges.
		if uw < 1.0 {
			bowl := -D * (1.0 - math.Pow(uw, 1.75))
			rimRise := H * math.Pow(mcrtrSmoothstep(0.58, 1.0, uw), 1.8)
			y = bowl + rimRise
		} else {
			t := (uw - 1.0) / (uMax - 1.0)
			y = H * math.Exp(-2.8*t)
		}
		// Radial ejecta ridges radiating outward from rim.
		rayWave := 0.5 + 0.5*math.Cos(float64(f.rayCount)*theta+f.rayPhase)
		rayEnv := mcrtrSmoothstep(0.75, 1.02, uw) * (1.0 - mcrtrSmoothstep(1.10, uMax*0.95, uw))
		y += (0.28*H + 0.08*D) * math.Pow(rayWave, 2.0) * rayEnv
		if peak > 0 {
			pR := uw / 0.24
			y += peak * D * 0.42 * math.Exp(-pR*pR*2.4)
		}

	case "bomb":
		// Torn battlefield artillery crater with rough mud rim and flatter puddle floor.
		if uw < 1.0 {
			// Flat-ish wet bottom transitioning to steep torn mud walls.
			wallT := mcrtrSmoothstep(0.32, 0.98, uw)
			bowl := -D * (1.0 - wallT)
			rimRise := H * math.Pow(mcrtrSmoothstep(0.66, 1.0, uw), 1.5)
			y = bowl + rimRise
		} else {
			t := (uw - 1.0) / (uMax - 1.0)
			y = H * math.Exp(-3.9*t)
		}
		// Torn clods around the rim crest.
		clod := 0.5 + 0.5*math.Sin(float64(f.rayCount)*theta+f.phaseB)*math.Cos(3.0*theta-f.phaseA)
		clodEnv := math.Exp(-math.Pow((uw-1.02)/0.22, 2.0))
		y += (0.24*H + 0.05*D) * clod * clodEnv
		if peak > 0 {
			pR := uw / 0.26
			y += peak * D * 0.30 * math.Exp(-pR*pR*2.2)
		}

	case "caldera":
		// Steep collapsed volcanic rim with inner terraced shelf and flat crust floor.
		if uw < 0.52 {
			y = -D
		} else if uw < 0.72 {
			// Inner terraced basalt bench.
			t := mcrtrSmoothstep(0.52, 0.72, uw)
			y = -D + 0.34*D*t
		} else if uw < 0.82 {
			// Shelf plateau.
			y = -0.66 * D
		} else if uw < 1.0 {
			// Steep basalt cliff up to collapsed rim.
			t := mcrtrSmoothstep(0.82, 1.0, uw)
			y = -0.66*D + (0.66*D+H)*t
		} else {
			t := (uw - 1.0) / (uMax - 1.0)
			y = H * math.Exp(-2.5*t)
		}
		// Central volcanic dome / vent mound.
		if peak > 0 {
			pR := uw / 0.28
			y += peak * D * 0.48 * math.Exp(-pR*pR*2.0)
		}

	case "alien":
		// Crystalline impact basin with sharp fused glass rim and terraced energy rings.
		if uw < 1.0 {
			bowl := -D * (1.0 - math.Pow(uw, 2.5))
			stepWave := 0.04 * D * math.Sin(uw*math.Pi*6.0) * mcrtrSmoothstep(0.25, 0.9, uw)
			rimRise := H * math.Pow(mcrtrSmoothstep(0.72, 1.0, uw), 2.2)
			y = bowl + stepWave + rimRise
		} else {
			t := (uw - 1.0) / (uMax - 1.0)
			y = H * math.Exp(-4.2*t)
		}
		// Sharp radial crystalline ridge rays.
		ray := math.Abs(math.Sin(float64(f.rayCount)*0.5*theta + f.rayPhase))
		rayEnv := mcrtrSmoothstep(0.82, 1.0, uw) * (1.0 - mcrtrSmoothstep(1.06, uMax*0.92, uw))
		y += (0.22*H + 0.04*D) * math.Pow(ray, 3.0) * rayEnv
		if peak > 0 {
			pR := uw / 0.22
			y += peak * D * 0.55 * math.Exp(-pR*pR*2.6)
		}
	}

	// Procedural multi-octave fBM roughness scaled by noiseAmp.
	if f.cfg.noiseAmp > 0 {
		nx := x/f.cfg.radius*2.6 + f.noiseSeedX
		nz := z/f.cfg.radius*2.6 + f.noiseSeedZ
		n := mcrtrFBM(nx, nz, 4)
		// Dampen noise slightly inside bomb puddle and caldera flat floor for crisp contrast.
		floorDamp := 1.0
		if (f.cfg.preset == "bomb" && uw < 0.40) || (f.cfg.preset == "caldera" && uw < 0.48) {
			floorDamp = 0.28
		}
		amp := f.cfg.noiseAmp * (0.24*D + 0.36*H) * floorDamp
		y += n * amp
	}

	return y * edgeFade
}

// normal computes the upward unit normal at (x, z) via central finite differences.
func (f *mcrtrField) Normal(x, z float64) (float64, float64, float64) {
	eps := math.Max(f.cfg.radius*0.008, 1e-3)
	hx0 := f.height(x-eps, z)
	hx1 := f.height(x+eps, z)
	hz0 := f.height(x, z-eps)
	hz1 := f.height(x, z+eps)
	dhdx := (hx1 - hx0) / (2.0 * eps)
	dhdz := (hz1 - hz0) / (2.0 * eps)
	return mcrtrNormalize3(-dhdx, 1.0, -dhdz)
}

// mcrtrBuildTerrain generates a crack-free polar crater mesh split into floor, rim, and ground submeshes.
func mcrtrBuildTerrain(cfg mcrtrNormalizedOpts, f *mcrtrField, ground, rim, floor *mcrtrSubmesh) {
	rings := cfg.rings
	segs := cfg.segments
	outerR := f.outerR

	// Non-uniform radial distribution concentrating resolution near the rim and inner walls.
	radii := make([]float64, rings+1)
	radii[0] = 0
	for ri := 1; ri <= rings; ri++ {
		t := float64(ri) / float64(rings)
		// Slight power curve keeps good density inside the basin and along the rim.
		radii[ri] = outerR * math.Pow(t, 1.05)
	}

	// Precompute vertex positions, normals, and planar UVs on the polar grid.
	type gridVert struct {
		x, y, z    float64
		nx, ny, nz float64
		u, v       float64
	}
	centerY := f.height(0, 0)
	cnx, cny, cnz := f.Normal(0, 0)
	center := gridVert{
		x: 0, y: centerY, z: 0,
		nx: cnx, ny: cny, nz: cnz,
		u: 0.5, v: 0.5,
	}

	grid := make([][]gridVert, rings+1)
	for ri := 1; ri <= rings; ri++ {
		r := radii[ri]
		row := make([]gridVert, segs)
		for si := 0; si < segs; si++ {
			theta := 2.0 * math.Pi * float64(si) / float64(segs)
			x := r * math.Cos(theta)
			z := r * math.Sin(theta)
			y := f.height(x, z)
			nx, ny, nz := f.Normal(x, z)
			u := 0.5 + x/(2.0*outerR)
			v := 0.5 + z/(2.0*outerR)
			row[si] = gridVert{x: x, y: y, z: z, nx: nx, ny: ny, nz: nz, u: u, v: v}
		}
		grid[ri] = row
	}

	pickSubmesh := func(rMid float64) *mcrtrSubmesh {
		uMid := rMid / cfg.radius
		if uMid < cfg.palette.floorSplit {
			return floor
		}
		if uMid < cfg.palette.rimSplit {
			return rim
		}
		return ground
	}

	// Ring 0 -> Ring 1 center fan (assigned to floor).
	{
		dst := pickSubmesh(radii[1] * 0.5)
		cIdx := dst.AddVertex(center.x, center.y, center.z, center.nx, center.ny, center.nz, center.u, center.v)
		ringIdx := make([]uint32, segs)
		for si := 0; si < segs; si++ {
			v := grid[1][si]
			ringIdx[si] = dst.AddVertex(v.x, v.y, v.z, v.nx, v.ny, v.nz, v.u, v.v)
		}
		for si := 0; si < segs; si++ {
			next := (si + 1) % segs
			// CCW from +Y: (center, next, cur).
			dst.AddTri(cIdx, ringIdx[next], ringIdx[si])
		}
	}

	// Rings 1..rings-1 quad strips.
	for ri := 1; ri < rings; ri++ {
		rMid := 0.5 * (radii[ri] + radii[ri+1])
		dst := pickSubmesh(rMid)

		innerIdx := make([]uint32, segs)
		outerIdx := make([]uint32, segs)
		for si := 0; si < segs; si++ {
			vi := grid[ri][si]
			vo := grid[ri+1][si]
			innerIdx[si] = dst.AddVertex(vi.x, vi.y, vi.z, vi.nx, vi.ny, vi.nz, vi.u, vi.v)
			outerIdx[si] = dst.AddVertex(vo.x, vo.y, vo.z, vo.nx, vo.ny, vo.nz, vo.u, vo.v)
		}
		for si := 0; si < segs; si++ {
			next := (si + 1) % segs
			a := innerIdx[si]
			b := outerIdx[si]
			c := outerIdx[next]
			d := innerIdx[next]
			// Upward-facing (+Y) triangles: (a, d, b) and (d, c, b).
			dst.AddTri(a, d, b)
			dst.AddTri(d, c, b)
		}
	}
}

// mcrtrBuildLunarDetails scatters angular regolith boulders across the rim, floor, and ejecta apron.
func mcrtrBuildLunarDetails(cfg mcrtrNormalizedOpts, f *mcrtrField, rng *mcrtrRNG, accent *mcrtrSubmesh) {
	R := cfg.radius
	for i := 0; i < cfg.ejectaCount; i++ {
		theta := (float64(i)+0.25+0.5*rng.Float64())/float64(mcrtrMaxInt(cfg.ejectaCount, 1))*2.0*math.Pi + rng.Float64()*0.35
		// Concentrate boulders near the rim crest and outer ejecta blanket.
		distFrac := 0.85 + rng.Float64()*0.75
		if i%5 == 0 {
			distFrac = 0.25 + rng.Float64()*0.45
		}
		dist := R * distFrac
		x := dist * math.Cos(theta)
		z := dist * math.Sin(theta)
		y := f.height(x, z)

		baseSize := R * (0.032 + rng.Float64()*0.055)
		sx := baseSize * (0.8 + rng.Float64()*0.6)
		sy := baseSize * (0.55 + rng.Float64()*0.45)
		sz := baseSize * (0.8 + rng.Float64()*0.6)
		yaw := rng.Float64() * math.Pi * 2.0
		pitch := (rng.Float64() - 0.5) * 0.4
		mcrtrAddRock(accent, x, y+sy*0.35, z, sx, sy, sz, yaw, pitch, rng)
	}
}

// mcrtrBuildMeteorDetails embeds a central/offset metallic meteorite boulder and scatters charred impact chunks.
func mcrtrBuildMeteorDetails(cfg mcrtrNormalizedOpts, f *mcrtrField, rng *mcrtrRNG, floor, accent *mcrtrSubmesh) {
	R := cfg.radius
	D := cfg.depth

	// Embedded metallic/glowing meteorite boulder resting in the scorched impact pit.
	offAngle := rng.Float64() * math.Pi * 2.0
	offDist := R * 0.08 * rng.Float64()
	mx := offDist * math.Cos(offAngle)
	mz := offDist * math.Sin(offAngle)
	my := f.height(mx, mz)
	metR := R * (0.14 + 0.08*cfg.centralPeak)
	metH := math.Min(D*0.52, metR*0.85)
	mcrtrAddRock(accent, mx, my+metH*0.32, mz, metR*1.12, metH, metR*0.94, rng.Float64()*math.Pi*2.0, 0.22, rng)

	// Glowing scorched collar / ember fissures around the meteorite impact point.
	fissures := 5 + int(rng.NextUint64()%4)
	for i := 0; i < fissures; i++ {
		ang := float64(i)/float64(fissures)*2.0*math.Pi + rng.Float64()*0.3
		r0 := metR * 0.85
		r1 := R * (0.36 + rng.Float64()*0.18)
		mcrtrAddFissureStrip(floor, f, ang, r0, r1, R*0.025, 0.018*D, 5)
	}

	// Scattered scorched ejecta fragments along the radial ridges.
	for i := 0; i < cfg.ejectaCount; i++ {
		theta := float64(i)/float64(mcrtrMaxInt(cfg.ejectaCount, 1))*2.0*math.Pi + (rng.Float64()-0.5)*0.4
		dist := R * (0.90 + rng.Float64()*0.72)
		x := dist * math.Cos(theta)
		z := dist * math.Sin(theta)
		y := f.height(x, z)
		sz := R * (0.026 + rng.Float64()*0.048)
		mcrtrAddRock(accent, x, y+sz*0.30, z, sz*1.2, sz*0.7, sz*0.95, rng.Float64()*math.Pi*2.0, (rng.Float64()-0.5)*0.5, rng)
	}
}

// mcrtrBuildBombDetails adds a glossy rainwater puddle disc in the basin and torn battlefield sandbags/debris.
func mcrtrBuildBombDetails(cfg mcrtrNormalizedOpts, f *mcrtrField, rng *mcrtrRNG, floor, accent *mcrtrSubmesh) {
	R := cfg.radius
	D := cfg.depth

	// Shallow rainwater puddle nested cleanly in the lower crater bowl.
	puddleY := -D * 0.72
	puddleR := R * 0.42
	mcrtrAddFlatDisc(floor, 0, puddleY, 0, puddleR, mcrtrMaxInt(cfg.segments/2, 16))

	// Scattered battlefield sandbags and torn debris chunks around the rim.
	for i := 0; i < cfg.ejectaCount; i++ {
		theta := float64(i)/float64(mcrtrMaxInt(cfg.ejectaCount, 1))*2.0*math.Pi + (rng.Float64()-0.5)*0.35
		dist := R * (0.86 + rng.Float64()*0.58)
		x := dist * math.Cos(theta)
		z := dist * math.Sin(theta)
		y := f.height(x, z)

		if i%3 != 0 {
			// Weathered sandbag cushion lying tangentially along the rim.
			bagLen := R * (0.095 + rng.Float64()*0.035)
			bagWid := bagLen * 0.52
			bagH := bagLen * 0.30
			yaw := theta + math.Pi*0.5 + (rng.Float64()-0.5)*0.55
			mcrtrAddSandbag(accent, x, y+bagH*0.35, z, bagLen, bagH, bagWid, yaw)
		} else {
			// Concrete / soil rubble chunk.
			sz := R * (0.030 + rng.Float64()*0.042)
			mcrtrAddRock(accent, x, y+sz*0.30, z, sz*1.15, sz*0.65, sz*0.9, rng.Float64()*math.Pi*2.0, (rng.Float64()-0.5)*0.4, rng)
		}
	}
}

// mcrtrBuildCalderaDetails adds cracked volcanic crust fissure ribs and blocky basalt scree chunks.
func mcrtrBuildCalderaDetails(cfg mcrtrNormalizedOpts, f *mcrtrField, rng *mcrtrRNG, floor, accent *mcrtrSubmesh) {
	R := cfg.radius
	D := cfg.depth

	// Radial volcanic crust cracks / glowing magma seams on the flat caldera floor.
	cracks := 6 + int(rng.NextUint64()%4)
	for i := 0; i < cracks; i++ {
		ang := float64(i)/float64(cracks)*2.0*math.Pi + (rng.Float64()-0.5)*0.28
		mcrtrAddFissureStrip(floor, f, ang, R*0.04, R*0.48, R*0.022, 0.025*D, 6)
	}

	// Blocky basalt boulders and collapsed cliff scree on the inner shelf and outer rim.
	for i := 0; i < cfg.ejectaCount; i++ {
		theta := float64(i)/float64(mcrtrMaxInt(cfg.ejectaCount, 1))*2.0*math.Pi + (rng.Float64()-0.5)*0.3
		var dist float64
		if i%2 == 0 {
			// Inner terraced basalt shelf.
			dist = R * (0.64 + rng.Float64()*0.16)
		} else {
			// Collapsed volcanic rim and outer slope.
			dist = R * (0.98 + rng.Float64()*0.55)
		}
		x := dist * math.Cos(theta)
		z := dist * math.Sin(theta)
		y := f.height(x, z)
		sz := R * (0.038 + rng.Float64()*0.055)
		mcrtrAddRock(accent, x, y+sz*0.32, z, sz*1.1, sz*0.85, sz*0.95, rng.Float64()*math.Pi*2.0, (rng.Float64()-0.5)*0.3, rng)
	}
}

// mcrtrBuildAlienDetails adds glowing energy fissures, a central crystal spire cluster, and radial crystal shards.
func mcrtrBuildAlienDetails(cfg mcrtrNormalizedOpts, f *mcrtrField, rng *mcrtrRNG, floor, accent *mcrtrSubmesh) {
	R := cfg.radius
	D := cfg.depth

	// Glowing energy fissures radiating across the floor and up the fused glass walls.
	fissures := 6 + int(rng.NextUint64()%4)
	for i := 0; i < fissures; i++ {
		ang := float64(i)/float64(fissures)*2.0*math.Pi + (rng.Float64()-0.5)*0.2
		mcrtrAddFissureStrip(floor, f, ang, R*0.05, R*0.88, R*0.026, 0.024*D, 7)
	}

	// Central crystalline impact spire cluster (scaled by centralPeak).
	if cfg.centralPeak > 0.05 {
		cy := f.height(0, 0)
		mainH := (0.28 + 0.55*cfg.centralPeak) * D
		mainR := R * (0.055 + 0.035*cfg.centralPeak)
		mcrtrAddCrystalShard(accent, 0, cy-mainH*0.15, 0, mainR, mainH, 0, 0.06, 0)
		for k := 0; k < 4; k++ {
			a := float64(k)*math.Pi*0.5 + 0.4 + rng.Float64()*0.3
			sx := mainR * 1.15 * math.Cos(a)
			sz := mainR * 1.15 * math.Sin(a)
			sy := f.height(sx, sz)
			mcrtrAddCrystalShard(accent, sx, sy-mainH*0.10, sz, mainR*0.62, mainH*(0.55+0.25*rng.Float64()), a, 0.34, 0)
		}
	}

	// Radial crystal shards jutting outward around the rim and inner walls.
	for i := 0; i < cfg.ejectaCount; i++ {
		theta := float64(i)/float64(mcrtrMaxInt(cfg.ejectaCount, 1))*2.0*math.Pi + (rng.Float64()-0.5)*0.3
		dist := R * (0.58 + rng.Float64()*0.82)
		x := dist * math.Cos(theta)
		z := dist * math.Sin(theta)
		y := f.height(x, z)
		cRad := R * (0.024 + rng.Float64()*0.032)
		cHeight := R * (0.09 + rng.Float64()*0.15)
		tilt := 0.25 + rng.Float64()*0.42
		mcrtrAddCrystalShard(accent, x, y-cHeight*0.14, z, cRad, cHeight, theta, tilt, rng.Float64()*math.Pi*2.0)
	}
}

// mcrtrAddFlatDisc adds an upward-facing circular disc (e.g. rainwater puddle) at height y.
func mcrtrAddFlatDisc(m *mcrtrSubmesh, cx, cy, cz, radius float64, segs int) {
	if segs < 6 || radius <= 0 {
		return
	}
	cIdx := m.AddVertex(cx, cy, cz, 0, 1, 0, 0.5, 0.5)
	ring := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(a), math.Sin(a)
		ring[i] = m.AddVertex(cx+radius*ca, cy, cz+radius*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		// CCW from +Y: (center, next, cur).
		m.AddTri(cIdx, ring[next], ring[i])
	}
}

// mcrtrAddFissureStrip adds a slightly raised glowing fissure ribbon following the terrain heightfield.
func mcrtrAddFissureStrip(m *mcrtrSubmesh, f *mcrtrField, angle, r0, r1, halfWidth, lift float64, steps int) {
	if steps < 2 || r1 <= r0 || halfWidth <= 0 {
		return
	}
	dx, dz := math.Cos(angle), math.Sin(angle)
	// Perpendicular in XZ plane: left = (-dz, dx) so (left -> right) along +r is CCW from +Y.
	px, pz := -dz, dx

	leftIdx := make([]uint32, steps+1)
	rightIdx := make([]uint32, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		r := r0 + (r1-r0)*t
		// Taper width toward ends.
		w := halfWidth * math.Sin(math.Pi*mcrtrClamp(t*0.9+0.05, 0, 1))
		cx, cz := r*dx, r*dz

		lx, lz := cx+px*w, cz+pz*w
		rx, rz := cx-px*w, cz-pz*w
		ly := f.height(lx, lz) + lift
		ry := f.height(rx, rz) + lift
		lnx, lny, lnz := f.Normal(lx, lz)
		rnx, rny, rnz := f.Normal(rx, rz)

		leftIdx[i] = m.AddVertex(lx, ly, lz, lnx, lny, lnz, 0.0, t)
		rightIdx[i] = m.AddVertex(rx, ry, rz, rnx, rny, rnz, 1.0, t)
	}
	for i := 0; i < steps; i++ {
		// Verify winding: at angle=0, dx=1, dz=0, px=0, pz=1 (left=+Z, right=-Z).
		// a=left[i]=(r0,0,+w), b=right[i]=(r0,0,-w), c=right[i+1]=(r1,0,-w), d=left[i+1]=(r1,0,+w).
		// (c-b) x (a-b) = (+dr, 0, 0) x (0, 0, +2w) = (0, -2w*dr, 0) -> so reverse: (b, a, c) and (a, d, c).
		// Check (b, a, c): (a-b) x (c-b) = (0, 0, +2w) x (+dr, 0, 0) = (0, +2w*dr, 0) -> UP (+Y)!
		a := leftIdx[i]
		b := rightIdx[i]
		c := rightIdx[i+1]
		d := leftIdx[i+1]
		m.AddTri(b, a, c)
		m.AddTri(a, d, c)
	}
}

// mcrtrAddRock adds a deterministic angular faceted boulder with outward flat normals.
func mcrtrAddRock(m *mcrtrSubmesh, cx, cy, cz, sx, sy, sz, yaw, pitch float64, rng *mcrtrRNG) {
	// Low-poly geodesic rock based on an octahedron subdivided once (18 unique directions, 32 faces).
	// Compute deterministic per-vertex radial jitter using seeded hash of unit direction.
	seedOff := rng.Float64() * 100.0
	displace := func(ux, uy, uz float64) [3]float64 {
		l := math.Sqrt(ux*ux + uy*uy + uz*uz)
		if l > 1e-12 {
			ux, uy, uz = ux/l, uy/l, uz/l
		}
		n := 0.78 + 0.36*math.Abs(math.Sin(ux*4.3+uy*3.1+seedOff)*math.Cos(uz*4.7-uy*2.9+seedOff*0.7))
		// Flatten slightly on the bottom.
		if uy < -0.25 {
			n *= 0.82
		}
		lx, ly, lz := ux*sx*n, uy*sy*n, uz*sz*n
		// Rotate by pitch around X, then yaw around Y.
		cp, sp := math.Cos(pitch), math.Sin(pitch)
		ry := ly*cp - lz*sp
		rz := ly*sp + lz*cp
		cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
		wx := lx*cyaw + rz*syaw + cx
		wz := -lx*syaw + rz*cyaw + cz
		wy := ry + cy
		return [3]float64{wx, wy, wz}
	}

	// Base octahedron faces (CCW outward when viewed from outside).
	octVerts := [6][3]float64{
		{0, 1, 0},  // 0: +Y
		{1, 0, 0},  // 1: +X
		{0, 0, 1},  // 2: +Z
		{-1, 0, 0}, // 3: -X
		{0, 0, -1}, // 4: -Z
		{0, -1, 0}, // 5: -Y
	}
	octFaces := [8][3]int{
		{0, 2, 1},
		{0, 3, 2},
		{0, 4, 3},
		{0, 1, 4},
		{5, 1, 2},
		{5, 2, 3},
		{5, 3, 4},
		{5, 4, 1},
	}

	mid := func(a, b [3]float64) [3]float64 {
		return [3]float64{0.5 * (a[0] + b[0]), 0.5 * (a[1] + b[1]), 0.5 * (a[2] + b[2])}
	}

	for _, f := range octFaces {
		a := octVerts[f[0]]
		b := octVerts[f[1]]
		c := octVerts[f[2]]
		ab := mid(a, b)
		bc := mid(b, c)
		ca := mid(c, a)

		subTris := [4][3][3]float64{
			{a, ab, ca},
			{ab, b, bc},
			{ca, bc, c},
			{ab, bc, ca},
		}
		for _, tri := range subTris {
			p0 := displace(tri[0][0], tri[0][1], tri[0][2])
			p1 := displace(tri[1][0], tri[1][1], tri[1][2])
			p2 := displace(tri[2][0], tri[2][1], tri[2][2])
			m.AddFlatTri(
				p0[0], p0[1], p0[2],
				p1[0], p1[1], p1[2],
				p2[0], p2[1], p2[2],
				0.0, 0.0, 1.0, 0.0, 0.5, 1.0,
			)
		}
	}
}

// mcrtrAddSandbag adds a beveled pillow-shaped sandbag cushion for battlefield craters.
func mcrtrAddSandbag(m *mcrtrSubmesh, cx, cy, cz, length, height, width, yaw float64) {
	// 3-section lofted cushion along local X (length).
	hx := length * 0.5
	hy := height * 0.5
	hz := width * 0.5

	type ringSpec struct {
		x  float64
		sy float64
		sz float64
	}
	rings := []ringSpec{
		{-hx, 0.25, 0.55},
		{-hx * 0.65, 0.92, 0.96},
		{0, 1.00, 1.00},
		{hx * 0.65, 0.92, 0.96},
		{hx, 0.25, 0.55},
	}

	const profSegs = 8
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)
	toWorld := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cyaw + lz*syaw, cy + ly, cz - lx*syaw + lz*cyaw
	}

	ringPts := make([][profSegs][3]float64, len(rings))
	for ri, rs := range rings {
		for pi := 0; pi < profSegs; pi++ {
			a := 2.0 * math.Pi * float64(pi) / float64(profSegs)
			ly := math.Sin(a) * hy * rs.sy
			lz := math.Cos(a) * hz * rs.sz
			wx, wy, wz := toWorld(rs.x, ly, lz)
			ringPts[ri][pi] = [3]float64{wx, wy, wz}
		}
	}

	// Side quads along the bag length.
	for ri := 0; ri < len(rings)-1; ri++ {
		for pi := 0; pi < profSegs; pi++ {
			next := (pi + 1) % profSegs
			p00 := ringPts[ri][pi]
			p10 := ringPts[ri+1][pi]
			p11 := ringPts[ri+1][next]
			p01 := ringPts[ri][next]
			// At pi=0 (lz=+hz, ly=0), next (ly=+hy): p10-p00 = (+X), p01-p00 = (+Y).
			// (+X) x (+Y) = (+Z) outward! So CCW outward is (p00, p10, p11) and (p00, p11, p01).
			m.AddFlatTri(p00[0], p00[1], p00[2], p10[0], p10[1], p10[2], p11[0], p11[1], p11[2], 0, 0, 1, 0, 1, 1)
			m.AddFlatTri(p00[0], p00[1], p00[2], p11[0], p11[1], p11[2], p01[0], p01[1], p01[2], 0, 0, 1, 1, 0, 1)
		}
	}

	// End caps at -hx and +hx.
	startC := [3]float64{}
	startC[0], startC[1], startC[2] = toWorld(-hx*1.04, 0, 0)
	endC := [3]float64{}
	endC[0], endC[1], endC[2] = toWorld(hx*1.04, 0, 0)
	for pi := 0; pi < profSegs; pi++ {
		next := (pi + 1) % profSegs
		// -X end cap: outward normal is -X -> (startC, ring[0][pi], ring[0][next]).
		p0 := ringPts[0][pi]
		p1 := ringPts[0][next]
		m.AddFlatTri(startC[0], startC[1], startC[2], p0[0], p0[1], p0[2], p1[0], p1[1], p1[2], 0.5, 0.5, 0, 1, 1, 0)

		// +X end cap: outward normal is +X -> (endC, ring[last][next], ring[last][pi]).
		q0 := ringPts[len(rings)-1][pi]
		q1 := ringPts[len(rings)-1][next]
		m.AddFlatTri(endC[0], endC[1], endC[2], q1[0], q1[1], q1[2], q0[0], q0[1], q0[2], 0.5, 0.5, 1, 0, 0, 1)
	}
}

// mcrtrAddCrystalShard adds an angled hexagonal crystal prism with a pointed pyramidal tip.
func mcrtrAddCrystalShard(m *mcrtrSubmesh, bx, by, bz, radius, height, azimuth, tilt, spin float64) {
	const sides = 6
	shaftH := height * 0.72
	topR := radius * 0.76

	// Local frame: +Y is crystal axis tilted outward along azimuth by tilt radians.
	ca, sa := math.Cos(azimuth), math.Sin(azimuth)
	ct, st := math.Cos(tilt), math.Sin(tilt)
	// Tilted axis w = (st*ca, ct, st*sa).
	wx, wy, wz := st*ca, ct, st*sa
	// Horizontal tangent u = (-sa, 0, ca).
	ux, uy, uz := -sa, 0.0, ca
	// v = w x u.
	vx := wy*uz - wz*uy
	vy := wz*ux - wx*uz
	vz := wx*uy - wy*ux

	toWorld := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			bx + ux*lx + wx*ly + vx*lz,
			by + uy*lx + wy*ly + vy*lz,
			bz + uz*lx + wz*ly + vz*lz,
		}
	}

	bot := make([][3]float64, sides)
	mid := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		a := spin + 2.0*math.Pi*float64(i)/float64(sides)
		c, s := math.Cos(a), math.Sin(a)
		bot[i] = toWorld(radius*c, 0, radius*s)
		mid[i] = toWorld(topR*c, shaftH, topR*s)
	}
	tip := toWorld(0, height, 0)
	baseC := toWorld(0, 0, 0)

	// Note: u x w = -v, so (u, w, v) is right-handed? Check:
	// At azimuth=0, tilt=0: w=(0,1,0), u=(0,0,1), v=w x u = (1,0,0).
	// Wait: u=(0,0,1), w=(0,1,0), v=(1,0,0): u x w = (-1,0,0) = -v -> det(u,w,v) = -1 (left-handed)!
	// Let's check: a=0 gives +u = (0,0,1), a=pi/2 gives +v = (1,0,0).
	// Moving from a=0 to a=pi/2 goes from +Z to +X (CCW from +Y!).
	// Therefore (bot[i], bot[next], mid[next]) has (bot[next]-bot[i]) x (mid[next]-bot[i]) pointing OUTWARD!
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		b0, b1 := bot[i], bot[next]
		m0, m1 := mid[i], mid[next]
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)

		// Shaft quad.
		m.AddFlatTri(b0[0], b0[1], b0[2], b1[0], b1[1], b1[2], m1[0], m1[1], m1[2], u0, 0, u1, 0, u1, 0.72)
		m.AddFlatTri(b0[0], b0[1], b0[2], m1[0], m1[1], m1[2], m0[0], m0[1], m0[2], u0, 0, u1, 0.72, u0, 0.72)

		// Pyramidal tip facet.
		m.AddFlatTri(m0[0], m0[1], m0[2], m1[0], m1[1], m1[2], tip[0], tip[1], tip[2], u0, 0.72, u1, 0.72, 0.5*(u0+u1), 1.0)

		// Base cap (outward -w).
		m.AddFlatTri(baseC[0], baseC[1], baseC[2], b1[0], b1[1], b1[2], b0[0], b0[1], b0[2], 0.5, 0.5, u1, 0, u0, 0)
	}
}

// mcrtrSubmesh accumulates indexed triangles with unit normals and UVs.
type mcrtrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrtrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrtrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrtrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcrtrSubmesh) AddFlatTri(ax, ay, az, bx, by, bz, cx, cy, cz, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mcrtrTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

// mcrtrFBM evaluates deterministic 2D fractional Brownian motion value noise in [-1, 1].
func mcrtrFBM(x, z float64, octaves int) float64 {
	sum := 0.0
	amp := 0.5
	freq := 1.0
	norm := 0.0
	for i := 0; i < octaves; i++ {
		sum += amp * mcrtrValueNoise2D(x*freq, z*freq)
		norm += amp
		amp *= 0.5
		freq *= 2.03
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

func mcrtrValueNoise2D(x, z float64) float64 {
	ix := math.Floor(x)
	iz := math.Floor(z)
	fx := x - ix
	fz := z - iz
	ux := fx * fx * (3.0 - 2.0*fx)
	uz := fz * fz * (3.0 - 2.0*fz)

	n00 := mcrtrHash2D(int64(ix), int64(iz))
	n10 := mcrtrHash2D(int64(ix)+1, int64(iz))
	n01 := mcrtrHash2D(int64(ix), int64(iz)+1)
	n11 := mcrtrHash2D(int64(ix)+1, int64(iz)+1)

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return (nx0+(nx1-nx0)*uz)*2.0 - 1.0
}

func mcrtrHash2D(ix, iz int64) float64 {
	h := uint64(ix)*0x9e3779b97f4a7c15 ^ uint64(iz)*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) / (1 << 53)
}

func mcrtrSmoothstep(e0, e1, x float64) float64 {
	t := mcrtrClamp((x-e0)/(e1-e0), 0.0, 1.0)
	return t * t * (3.0 - 2.0*t)
}

func mcrtrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mcrtrMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mcrtrTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mcrtrNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mcrtrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mcrtrRNG struct {
	state uint64
}

func mcrtrNewRNG(seed int64) *mcrtrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrtrRNG{state: s}
}

func (r *mcrtrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrtrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcrtrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcrtrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcrtrCleanZero(v[0]), mcrtrCleanZero(v[1]), mcrtrCleanZero(v[2])}
}

func mcrtrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrtrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcrtrSRGBToLinear(float64(r) / 255.0),
		mcrtrSRGBToLinear(float64(g) / 255.0),
		mcrtrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcrtrSRGBToLinear(c float64) float64 {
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

func mcrtrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcrater-*.tmp")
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
