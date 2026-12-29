package authormeshbathtub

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
	mbskDefaultPreset          = "arena"
	mbskDefaultHeight          = 3.05
	mbskDefaultBackboardWidth  = 1.83
	mbskDefaultBackboardHeight = 1.07
	mbskDefaultRimRadius       = 0.229
	mbskDefaultShotClock       = true
	mbskDefaultBall            = true
	mbskDefaultSegments        = 20
	mbskDefaultSeed            = int64(1)

	mbskMinSegments = 8
	mbskMaxSegments = 48
)

// MeshBasketballOptions configures BuildMeshBasketball and WriteMeshBasketballGLB.
type MeshBasketballOptions struct {
	Preset          string
	Height          float64
	BackboardWidth  float64
	BackboardHeight float64
	RimRadius       float64
	ShotClock       bool
	Ball            bool
	Segments        int
	Seed            int64
	PostColor       string
	PadColor        string
	GlassColor      string
	RimColor        string
	NetColor        string
	BallColor       string
}

// DefaultMeshBasketballOptions returns regulation NBA arena defaults for the basketball hoop generator.
func DefaultMeshBasketballOptions() MeshBasketballOptions {
	return MeshBasketballOptions{
		Preset:          mbskDefaultPreset,
		Height:          mbskDefaultHeight,
		BackboardWidth:  mbskDefaultBackboardWidth,
		BackboardHeight: mbskDefaultBackboardHeight,
		RimRadius:       mbskDefaultRimRadius,
		ShotClock:       mbskDefaultShotClock,
		Ball:            mbskDefaultBall,
		Segments:        mbskDefaultSegments,
		Seed:            mbskDefaultSeed,
	}
}

// MeshBasketballReport summarizes a BuildMeshBasketball or WriteMeshBasketballGLB run.
type MeshBasketballReport struct {
	Output          string     `json:"output,omitempty"`
	Preset          string     `json:"preset"`
	Height          float64    `json:"height"`
	BackboardWidth  float64    `json:"backboardWidth"`
	BackboardHeight float64    `json:"backboardHeight"`
	RimRadius       float64    `json:"rimRadius"`
	ShotClock       bool       `json:"shotClock"`
	Ball            bool       `json:"ball"`
	Segments        int        `json:"segments"`
	Seed            int64      `json:"seed"`
	HasEmissive     bool       `json:"hasEmissive"`
	Vertices        int        `json:"vertices"`
	Triangles       int        `json:"triangles"`
	Submeshes       int        `json:"submeshes"`
	BoundsMin       [3]float64 `json:"boundsMin"`
	BoundsMax       [3]float64 `json:"boundsMax"`
}

type mbskPalette struct {
	postHex    string
	padHex     string
	glassHex   string
	rimHex     string
	netHex     string
	ballHex    string
	trimHex    string
	darkHex    string
	ledHex     string
	courtHex   string
	postRough  float32
	postMetal  float32
	padRough   float32
	padMetal   float32
	glassRough float32
	glassAlpha float32
	glassBlend bool
	netRough   float32
	netMetal   float32
}

func mbskPresetPalette(preset string) mbskPalette {
	switch preset {
	case "streetball":
		return mbskPalette{
			postHex:    "#98a2ab",
			padHex:     "#6a7076",
			glassHex:   "#e8eae6",
			rimHex:     "#e04b18",
			netHex:     "#b8c2cc",
			ballHex:    "#c95b1e",
			trimHex:    "#e04b18",
			darkHex:    "#1e2126",
			ledHex:     "#ff3318",
			courtHex:   "#c9975a",
			postRough:  0.38,
			postMetal:  0.84,
			padRough:   0.82,
			padMetal:   0.04,
			glassRough: 0.62,
			glassAlpha: 1.0,
			glassBlend: false,
			netRough:   0.30,
			netMetal:   0.88,
		}
	case "driveway":
		return mbskPalette{
			postHex:    "#23272e",
			padHex:     "#1c2026",
			glassHex:   "#d4e6f0",
			rimHex:     "#e84c14",
			netHex:     "#f2f4f7",
			ballHex:    "#d4601c",
			trimHex:    "#f5f7fa",
			darkHex:    "#16181c",
			ledHex:     "#ff3a1a",
			courtHex:   "#c9975a",
			postRough:  0.36,
			postMetal:  0.72,
			padRough:   0.64,
			padMetal:   0.06,
			glassRough: 0.14,
			glassAlpha: 0.42,
			glassBlend: true,
			netRough:   0.86,
			netMetal:   0.02,
		}
	case "court":
		return mbskPalette{
			postHex:    "#2a2f38",
			padHex:     "#193b72",
			glassHex:   "#cce4f2",
			rimHex:     "#ec4c12",
			netHex:     "#f4f6f8",
			ballHex:    "#d8621c",
			trimHex:    "#f7f9fc",
			darkHex:    "#17191e",
			ledHex:     "#ff2e14",
			courtHex:   "#d4a466",
			postRough:  0.34,
			postMetal:  0.78,
			padRough:   0.74,
			padMetal:   0.04,
			glassRough: 0.08,
			glassAlpha: 0.36,
			glassBlend: true,
			netRough:   0.88,
			netMetal:   0.02,
		}
	case "arcade":
		return mbskPalette{
			postHex:    "#242833",
			padHex:     "#1e3a6e",
			glassHex:   "#e6eef5",
			rimHex:     "#f04810",
			netHex:     "#f5f7fa",
			ballHex:    "#df651c",
			trimHex:    "#ffffff",
			darkHex:    "#14161b",
			ledHex:     "#ff3014",
			courtHex:   "#c9975a",
			postRough:  0.32,
			postMetal:  0.76,
			padRough:   0.78,
			padMetal:   0.04,
			glassRough: 0.18,
			glassAlpha: 0.50,
			glassBlend: true,
			netRough:   0.86,
			netMetal:   0.02,
		}
	default: // arena
		return mbskPalette{
			postHex:    "#252a32",
			padHex:     "#183a70",
			glassHex:   "#cce4f2",
			rimHex:     "#ec4c12",
			netHex:     "#f5f7fa",
			ballHex:    "#d8621c",
			trimHex:    "#f8fafc",
			darkHex:    "#16181d",
			ledHex:     "#ff2e14",
			courtHex:   "#d4a466",
			postRough:  0.32,
			postMetal:  0.80,
			padRough:   0.74,
			padMetal:   0.04,
			glassRough: 0.08,
			glassAlpha: 0.36,
			glassBlend: true,
			netRough:   0.88,
			netMetal:   0.02,
		}
	}
}

type mbskNormalizedOpts struct {
	preset          string
	height          float64
	backboardWidth  float64
	backboardHeight float64
	rimRadius       float64
	shotClock       bool
	ball            bool
	segments        int
	seed            int64
	palette         mbskPalette
	postColor       [3]float64
	padColor        [3]float64
	glassColor      [3]float64
	rimColor        [3]float64
	netColor        [3]float64
	ballColor       [3]float64
	trimColor       [3]float64
	darkColor       [3]float64
	ledColor        [3]float64
	courtColor      [3]float64
}

func mbskNormalizeOptions(opts MeshBasketballOptions) (mbskNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mbskDefaultPreset
	}
	switch preset {
	case "arena", "streetball", "driveway", "court", "arcade":
	default:
		return mbskNormalizedOpts{}, fmt.Errorf("gen mesh basketball: unsupported preset %q (want arena, streetball, driveway, court, or arcade)", opts.Preset)
	}

	if !mbskIsFinite(opts.Height) || opts.Height <= 0 {
		return mbskNormalizedOpts{}, fmt.Errorf("gen mesh basketball: height must be finite and > 0, got %v", opts.Height)
	}
	if !mbskIsFinite(opts.BackboardWidth) || opts.BackboardWidth <= 0 {
		return mbskNormalizedOpts{}, fmt.Errorf("gen mesh basketball: backboard-width must be finite and > 0, got %v", opts.BackboardWidth)
	}
	if !mbskIsFinite(opts.BackboardHeight) || opts.BackboardHeight <= 0 {
		return mbskNormalizedOpts{}, fmt.Errorf("gen mesh basketball: backboard-height must be finite and > 0, got %v", opts.BackboardHeight)
	}
	if !mbskIsFinite(opts.RimRadius) || opts.RimRadius <= 0 {
		return mbskNormalizedOpts{}, fmt.Errorf("gen mesh basketball: rim-radius must be finite and > 0, got %v", opts.RimRadius)
	}
	if opts.Segments < mbskMinSegments || opts.Segments > mbskMaxSegments {
		return mbskNormalizedOpts{}, fmt.Errorf("gen mesh basketball: segments must be in [%d, %d], got %d", mbskMinSegments, mbskMaxSegments, opts.Segments)
	}

	pal := mbskPresetPalette(preset)

	parseColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mbskParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	postColor, err := parseColor(opts.PostColor, pal.postHex, "post-color")
	if err != nil {
		return mbskNormalizedOpts{}, err
	}
	padColor, err := parseColor(opts.PadColor, pal.padHex, "pad-color")
	if err != nil {
		return mbskNormalizedOpts{}, err
	}
	glassColor, err := parseColor(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mbskNormalizedOpts{}, err
	}
	rimColor, err := parseColor(opts.RimColor, pal.rimHex, "rim-color")
	if err != nil {
		return mbskNormalizedOpts{}, err
	}
	netColor, err := parseColor(opts.NetColor, pal.netHex, "net-color")
	if err != nil {
		return mbskNormalizedOpts{}, err
	}
	ballColor, err := parseColor(opts.BallColor, pal.ballHex, "ball-color")
	if err != nil {
		return mbskNormalizedOpts{}, err
	}
	trimColor, err := mbskParseHexRGBLinear(pal.trimHex)
	if err != nil {
		return mbskNormalizedOpts{}, err
	}
	darkColor, err := mbskParseHexRGBLinear(pal.darkHex)
	if err != nil {
		return mbskNormalizedOpts{}, err
	}
	ledColor, err := mbskParseHexRGBLinear(pal.ledHex)
	if err != nil {
		return mbskNormalizedOpts{}, err
	}
	courtColor, err := mbskParseHexRGBLinear(pal.courtHex)
	if err != nil {
		return mbskNormalizedOpts{}, err
	}

	return mbskNormalizedOpts{
		preset:          preset,
		height:          opts.Height,
		backboardWidth:  opts.BackboardWidth,
		backboardHeight: opts.BackboardHeight,
		rimRadius:       opts.RimRadius,
		shotClock:       opts.ShotClock,
		ball:            opts.Ball,
		segments:        opts.Segments,
		seed:            opts.Seed,
		palette:         pal,
		postColor:       postColor,
		padColor:        padColor,
		glassColor:      glassColor,
		rimColor:        rimColor,
		netColor:        netColor,
		ballColor:       ballColor,
		trimColor:       trimColor,
		darkColor:       darkColor,
		ledColor:        ledColor,
		courtColor:      courtColor,
	}, nil
}

type mbskBuckets struct {
	post  *mbskSubmesh
	pad   *mbskSubmesh
	glass *mbskSubmesh
	trim  *mbskSubmesh
	rim   *mbskSubmesh
	net   *mbskSubmesh
	ball  *mbskSubmesh
	dark  *mbskSubmesh
	led   *mbskSubmesh
	court *mbskSubmesh
}

// BuildMeshBasketball constructs a deterministic procedural basketball hoop, court, or arcade prop model.
func BuildMeshBasketball(opts MeshBasketballOptions) (*scenemodel.Built, MeshBasketballReport, error) {
	cfg, err := mbskNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBasketballReport{}, err
	}

	b := &mbskBuckets{
		post:  &mbskSubmesh{},
		pad:   &mbskSubmesh{},
		glass: &mbskSubmesh{},
		trim:  &mbskSubmesh{},
		rim:   &mbskSubmesh{},
		net:   &mbskSubmesh{},
		ball:  &mbskSubmesh{},
		dark:  &mbskSubmesh{},
		led:   &mbskSubmesh{},
		court: &mbskSubmesh{},
	}
	rng := mbskNewRNG(cfg.seed)

	switch cfg.preset {
	case "arena":
		mbskBuildArena(cfg, rng, b)
	case "streetball":
		mbskBuildStreetball(cfg, rng, b)
	case "driveway":
		mbskBuildDriveway(cfg, rng, b)
	case "court":
		mbskBuildCourt(cfg, rng, b)
	case "arcade":
		mbskBuildArcade(cfg, rng, b)
	}

	type matSpec struct {
		name        string
		mesh        *mbskSubmesh
		color       [3]float64
		alpha       float32
		rough       float32
		metal       float32
		ior         float32
		alphaMode   render3d.AlphaMode
		doubleSided bool
		emissive    math3d.Vec3
	}

	glassMode := render3d.AlphaOpaque
	glassDouble := false
	glassIOR := float32(1.5)
	if cfg.palette.glassBlend {
		glassMode = render3d.AlphaBlend
		glassDouble = true
		glassIOR = 1.52
	}

	specs := []matSpec{
		{
			name:      "basketball_post",
			mesh:      b.post,
			color:     cfg.postColor,
			alpha:     1.0,
			rough:     cfg.palette.postRough,
			metal:     cfg.palette.postMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "basketball_pad",
			mesh:      b.pad,
			color:     cfg.padColor,
			alpha:     1.0,
			rough:     cfg.palette.padRough,
			metal:     cfg.palette.padMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:        "basketball_glass",
			mesh:        b.glass,
			color:       cfg.glassColor,
			alpha:       cfg.palette.glassAlpha,
			rough:       cfg.palette.glassRough,
			metal:       0.04,
			ior:         glassIOR,
			alphaMode:   glassMode,
			doubleSided: glassDouble,
		},
		{
			name:      "basketball_trim",
			mesh:      b.trim,
			color:     cfg.trimColor,
			alpha:     1.0,
			rough:     0.36,
			metal:     0.05,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "basketball_rim",
			mesh:      b.rim,
			color:     cfg.rimColor,
			alpha:     1.0,
			rough:     0.28,
			metal:     0.68,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "basketball_net",
			mesh:      b.net,
			color:     cfg.netColor,
			alpha:     1.0,
			rough:     cfg.palette.netRough,
			metal:     cfg.palette.netMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "basketball_ball",
			mesh:      b.ball,
			color:     cfg.ballColor,
			alpha:     1.0,
			rough:     0.66,
			metal:     0.02,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "basketball_dark",
			mesh:      b.dark,
			color:     cfg.darkColor,
			alpha:     1.0,
			rough:     0.56,
			metal:     0.18,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "basketball_led",
			mesh:      b.led,
			color:     cfg.ledColor,
			alpha:     1.0,
			rough:     0.16,
			metal:     0.04,
			alphaMode: render3d.AlphaOpaque,
			emissive: math3d.Vec3{
				X: float32(cfg.ledColor[0]) * 2.8,
				Y: float32(cfg.ledColor[1]) * 2.8,
				Z: float32(cfg.ledColor[2]) * 2.8,
			},
		},
		{
			name:      "basketball_court",
			mesh:      b.court,
			color:     cfg.courtColor,
			alpha:     1.0,
			rough:     0.24,
			metal:     0.04,
			alphaMode: render3d.AlphaOpaque,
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
			Name: s.name,
			BaseColor: math3d.Vec4{
				X: float32(s.color[0]),
				Y: float32(s.color[1]),
				Z: float32(s.color[2]),
				W: s.alpha,
			},
			Roughness:   s.rough,
			Metallic:    s.metal,
			IOR:         s.ior,
			AlphaMode:   s.alphaMode,
			DoubleSided: s.doubleSided,
			Emissive:    s.emissive,
		}
		if s.emissive.X > 0 || s.emissive.Y > 0 || s.emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("basketball")
	if err := root.AddChild(node); err != nil {
		return nil, MeshBasketballReport{}, fmt.Errorf("gen mesh basketball: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"basketball": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "basketball",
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

	rep := MeshBasketballReport{
		Preset:          cfg.preset,
		Height:          cfg.height,
		BackboardWidth:  cfg.backboardWidth,
		BackboardHeight: cfg.backboardHeight,
		RimRadius:       cfg.rimRadius,
		ShotClock:       cfg.shotClock,
		Ball:            cfg.ball,
		Segments:        cfg.segments,
		Seed:            cfg.seed,
		HasEmissive:     hasEmissive,
		Vertices:        totalVerts,
		Triangles:       totalTris,
		Submeshes:       len(parts),
		BoundsMin:       mbskCleanVec3(bMin),
		BoundsMax:       mbskCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBasketballGLB generates a procedural basketball prop/court model and writes it atomically to outPath.
func WriteMeshBasketballGLB(outPath string, opts MeshBasketballOptions) (MeshBasketballReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBasketballReport{}, errors.New("gen mesh basketball: output path is required")
	}

	built, rep, err := BuildMeshBasketball(opts)
	if err != nil {
		return MeshBasketballReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBasketballReport{}, fmt.Errorf("gen mesh basketball: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBasketballReport{}, fmt.Errorf("gen mesh basketball: mkdir: %w", err)
	}
	if err := mbskWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBasketballReport{}, fmt.Errorf("gen mesh basketball: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset Builders ---

// mbskBuildArena constructs a professional NBA/FIBA padded hydraulic stanchion hoop with glass backboard,
// breakaway rim, braided nylon net, glowing 24-second shot clock, and resting basketball.
func mbskBuildArena(cfg mbskNormalizedOpts, rng *mbskRNG, b *mbskBuckets) {
	mbskBuildHydraulicStanchion(cfg, rng, b, 0.0, 0.0)

	if cfg.ball {
		ballR := 0.121
		bx := (rng.Float64() - 0.5) * 0.45
		bz := 0.45 + rng.Float64()*0.35
		mbskBuildBasketball(b, bx, ballR*1.026, bz, ballR, cfg.segments, rng.Float64()*2*math.Pi, (rng.Float64()-0.5)*1.2)
	}
}

// mbskBuildHydraulicStanchion builds the shared NBA/FIBA hydraulic stanchion hoop anchored at floorY,
// with the rim centered at (0, floorY+cfg.height, rimCenterZ).
func mbskBuildHydraulicStanchion(cfg mbskNormalizedOpts, rng *mbskRNG, b *mbskBuckets, floorY, rimCenterZ float64) {
	rimY := floorY + cfg.height
	boardW := cfg.backboardWidth
	boardH := cfg.backboardHeight
	boardThick := 0.045
	rimR := cfg.rimRadius
	// Rim rear is 0.15m in front of backboard face.
	boardFrontZ := rimCenterZ - rimR - 0.15
	boardCenterZ := boardFrontZ - boardThick*0.5
	boardBottomY := rimY - 0.15
	boardCenterY := boardBottomY + boardH*0.5
	boardTopY := boardBottomY + boardH

	// Base carriage positioned behind the backboard (cantilever overhang ~2.1m).
	overhang := math.Max(1.85, cfg.height*0.66)
	baseFrontZ := boardCenterZ - overhang*0.65
	baseRearZ := baseFrontZ - 1.65
	baseMidZ := 0.5 * (baseFrontZ + baseRearZ)
	baseW := 1.06
	baseH := 0.96
	wheelR := 0.075

	// 4 caster wheels / stabilizer pads grounded at floorY.
	wheelOffsets := [][2]float64{
		{-baseW * 0.44, baseFrontZ - 0.22},
		{baseW * 0.44, baseFrontZ - 0.22},
		{-baseW * 0.44, baseRearZ + 0.22},
		{baseW * 0.44, baseRearZ + 0.22},
	}
	for _, wo := range wheelOffsets {
		mbskAddCylinder(b.dark,
			mbskVec3{wo[0] - 0.035, floorY + wheelR, wo[1]},
			mbskVec3{wo[0] + 0.035, floorY + wheelR, wo[1]},
			wheelR, wheelR, max(10, cfg.segments/2), true, true)
		// Steel caster fork connecting wheel to base frame.
		mbskAddBox(b.post, wo[0], floorY+wheelR+0.055, wo[1], 0.09, 0.11, 0.11)
	}
	// Front floor stabilizer rubber feet touching floorY.
	for _, sx := range []float64{-baseW * 0.32, baseW * 0.32} {
		mbskAddCylinder(b.dark,
			mbskVec3{sx, floorY, baseFrontZ - 0.08},
			mbskVec3{sx, floorY + 0.05, baseFrontZ - 0.08},
			0.055, 0.045, 12, true, true)
		mbskAddCylinder(b.post,
			mbskVec3{sx, floorY + 0.05, baseFrontZ - 0.08},
			mbskVec3{sx, floorY + wheelR*2.0 + 0.04, baseFrontZ - 0.08},
			0.025, 0.025, 10, true, true)
	}

	// Main steel rolling base chassis.
	chassisBottom := floorY + wheelR*1.65
	mbskAddBox(b.post, 0, chassisBottom+0.24, baseMidZ, baseW*0.92, 0.48, (baseFrontZ-baseRearZ)*0.94)
	// Rear weighted counterweight block.
	mbskAddBox(b.dark, 0, chassisBottom+0.42, baseRearZ+0.34, baseW*0.86, 0.56, 0.56)

	// Thick protective foam padding wrapping front, top, and sides of base carriage.
	padBottom := floorY + 0.14
	padTop := floorY + baseH
	padMidY := 0.5 * (padBottom + padTop)
	padH := padTop - padBottom
	// Front vertical shield pad.
	mbskAddBox(b.pad, 0, padMidY, baseFrontZ+0.06, baseW+0.08, padH, 0.14)
	// Side wrap pads.
	for _, side := range []float64{-1, 1} {
		mbskAddBox(b.pad, side*(baseW*0.5+0.04), padMidY, baseMidZ+0.06, 0.09, padH*0.92, (baseFrontZ-baseRearZ)*0.96)
	}
	// Top sloped pad cover over the front half of base.
	mbskAddBox(b.pad, 0, padTop+0.03, baseMidZ+0.12, baseW+0.06, 0.08, (baseFrontZ-baseRearZ)*0.82)

	// Vertical main stanchion mast rising from front of base.
	mastZ := baseFrontZ - 0.24
	mastBottomY := chassisBottom + 0.35
	mastTopY := rimY - 0.42
	if mastTopY < mastBottomY+0.4 {
		mastTopY = mastBottomY + 0.4
	}
	mbskAddBox(b.post, 0, 0.5*(mastBottomY+mastTopY), mastZ, 0.24, mastTopY-mastBottomY, 0.24)
	// Thick vertical stanchion safety padding facing the court (+Z).
	mbskAddBox(b.pad, 0, 0.5*(padTop+mastTopY), mastZ+0.15, 0.34, mastTopY-padTop+0.08, 0.12)

	// Rear hydraulic lift cylinder & diagonal brace struts.
	hydStart := mbskVec3{0, chassisBottom + 0.32, baseRearZ + 0.58}
	hydEnd := mbskVec3{0, mastTopY - 0.28, mastZ - 0.08}
	hydMid := mbskLerp(hydStart, hydEnd, 0.58)
	mbskAddCylinder(b.dark, hydStart, hydMid, 0.055, 0.055, 14, true, true)
	mbskAddCylinder(b.post, hydMid, hydEnd, 0.032, 0.032, 14, true, true)

	// Twin side tension linkage bars from rear base up to boom pivot.
	for _, side := range []float64{-1, 1} {
		p0 := mbskVec3{side * 0.22, chassisBottom + 0.44, baseRearZ + 0.42}
		p1 := mbskVec3{side * 0.14, mastTopY - 0.05, mastZ - 0.06}
		mbskAddCylinder(b.post, p0, p1, 0.028, 0.028, 10, true, true)
	}

	// Cantilevered forward steel boom arm reaching from mast top to backboard rear H-frame.
	boomStart := mbskVec3{0, mastTopY - 0.06, mastZ}
	boomEnd := mbskVec3{0, boardCenterY - 0.04, boardCenterZ - 0.16}
	mbskAddBeam(b.post, boomStart, boomEnd, 0.18, 0.20)

	// Protective foam wrap on underside & front of boom.
	boomPadStart := mbskLerp(boomStart, boomEnd, 0.08)
	boomPadEnd := mbskLerp(boomStart, boomEnd, 0.84)
	boomPadStart.y -= 0.10
	boomPadEnd.y -= 0.10
	mbskAddBeam(b.pad, boomPadStart, boomPadEnd, 0.24, 0.10)

	// Upper parallel leveling linkage bar above boom.
	lvlStart := mbskVec3{0, mastTopY + 0.18, mastZ - 0.02}
	lvlEnd := mbskVec3{0, boardCenterY + 0.16, boardCenterZ - 0.16}
	mbskAddCylinder(b.post, lvlStart, lvlEnd, 0.032, 0.032, 12, true, true)

	// Rear H-frame / spider mounting bracket connecting boom end to backboard corners.
	hZ := boardCenterZ - 0.08
	mbskAddBox(b.post, 0, boardCenterY, hZ-0.06, 0.26, 0.46, 0.12)
	// Four corner spider arms to backboard frame.
	spiderTargets := [][2]float64{
		{-boardW * 0.36, boardCenterY + boardH*0.34},
		{boardW * 0.36, boardCenterY + boardH*0.34},
		{-boardW * 0.36, boardCenterY - boardH*0.34},
		{boardW * 0.36, boardCenterY - boardH*0.34},
	}
	for _, st := range spiderTargets {
		mbskAddCylinder(b.post,
			mbskVec3{0, boardCenterY, hZ - 0.05},
			mbskVec3{st[0], st[1], boardCenterZ - boardThick*0.5},
			0.026, 0.022, 10, true, true)
	}

	// Tempered-glass rectangular backboard with white shooter's square & thick bottom edge padding.
	mbskBuildBackboardRect(b, 0, boardCenterY, boardCenterZ, boardW, boardH, boardThick, true)

	// Spring-loaded orange steel breakaway rim + braided white nylon net.
	mbskBuildRimAndNet(b, 0, rimY, rimCenterZ, rimR, boardFrontZ, cfg.segments, false)

	// Glowing top 24-second shot clock.
	if cfg.shotClock {
		mbskBuildShotClock(b, 0, boardTopY+0.02, boardCenterZ-0.03, 1.0, true, rng)
	}
}

// mbskBuildStreetball constructs an iconic NYC playground galvanized steel gooseneck post with
// weathered white fan-shaped backboard, heavy double-ring orange rim, and metallic chainlink net.
func mbskBuildStreetball(cfg mbskNormalizedOpts, rng *mbskRNG, b *mbskBuckets) {
	rimY := cfg.height
	boardW := cfg.backboardWidth * 0.78
	boardH := cfg.backboardHeight * 0.86
	boardThick := 0.045
	rimR := cfg.rimRadius
	rimCenterZ := 0.0
	boardFrontZ := rimCenterZ - rimR - 0.14
	boardCenterZ := boardFrontZ - boardThick*0.5
	boardBottomY := rimY - 0.14
	boardCenterY := boardBottomY + boardH*0.5
	boardTopY := boardBottomY + boardH

	// Concrete footing collar grounded at Y=0.
	postZ := boardCenterZ - 1.12
	postR := 0.072
	mbskAddCylinder(b.pad,
		mbskVec3{0, 0, postZ},
		mbskVec3{0, 0.20, postZ},
		0.22, 0.19, max(12, cfg.segments), true, true)
	// Steel base flange collar with bolts.
	mbskAddCylinder(b.post,
		mbskVec3{0, 0.20, postZ},
		mbskVec3{0, 0.26, postZ},
		0.12, 0.11, max(12, cfg.segments), true, true)

	// Smooth galvanized steel gooseneck pole path: straight vertical -> 90° curved bend -> horizontal arm.
	bendR := 0.42
	armY := boardCenterY - 0.04
	bendCenterY := armY - bendR
	bendCenterZ := postZ + bendR
	if bendCenterY < 0.8 {
		bendCenterY = 0.8
	}

	path := make([]mbskVec3, 0, 16)
	path = append(path, mbskVec3{0, 0.22, postZ})
	path = append(path, mbskVec3{0, bendCenterY, postZ})
	arcSteps := 10
	for i := 1; i <= arcSteps; i++ {
		ang := float64(i) / float64(arcSteps) * (math.Pi * 0.5)
		py := bendCenterY + bendR*math.Sin(ang)
		pz := bendCenterZ - bendR*math.Cos(ang)
		path = append(path, mbskVec3{0, py, pz})
	}
	path = append(path, mbskVec3{0, armY, boardCenterZ - boardThick*0.5 - 0.02})
	mbskAddTubePath(b.post, path, postR, cfg.segments, true, true)

	// Diagonal brace struts from vertical post to backboard corners.
	for _, side := range []float64{-1, 1} {
		mbskAddCylinder(b.post,
			mbskVec3{0, armY - 0.62, postZ + 0.05},
			mbskVec3{side * boardW * 0.34, boardBottomY + 0.14, boardCenterZ - boardThick*0.5},
			0.020, 0.020, 10, true, true)
	}
	// Backboard mounting plate.
	mbskAddBox(b.post, 0, armY, boardCenterZ-boardThick*0.5-0.02, 0.28, 0.24, 0.04)

	// Fan-shaped weathered white streetball backboard.
	mbskBuildBackboardFan(b, 0, boardBottomY, boardCenterZ, boardW, boardH, boardThick, cfg.segments)

	// Double-ring playground orange rim + metallic chainlink net.
	mbskBuildRimAndNet(b, 0, rimY, rimCenterZ, rimR, boardFrontZ, cfg.segments, true)

	// Optional compact streetball shot clock.
	if cfg.shotClock {
		mbskBuildShotClock(b, 0, boardTopY+0.02, boardCenterZ-0.02, 0.72, false, rng)
	}

	if cfg.ball {
		ballR := 0.121
		bx := (rng.Float64() - 0.5) * 0.50
		bz := 0.38 + rng.Float64()*0.30
		mbskBuildBasketball(b, bx, ballR*1.026, bz, ballR, cfg.segments, rng.Float64()*2*math.Pi, (rng.Float64()-0.5)*1.4)
	}
}

// mbskBuildDriveway constructs a suburban portable angled-pole hoop on a black molded ballast base
// with wheels, diagonal struts, and acrylic rectangular backboard.
func mbskBuildDriveway(cfg mbskNormalizedOpts, rng *mbskRNG, b *mbskBuckets) {
	rimY := cfg.height
	boardW := cfg.backboardWidth * 0.76
	boardH := cfg.backboardHeight * 0.80
	boardThick := 0.036
	rimR := cfg.rimRadius
	rimCenterZ := 0.0
	boardFrontZ := rimCenterZ - rimR - 0.13
	boardCenterZ := boardFrontZ - boardThick*0.5
	boardBottomY := rimY - 0.14
	boardCenterY := boardBottomY + boardH*0.5
	boardTopY := boardBottomY + boardH

	// Molded black blow-plastic weighted ballast tank grounded at Y=0.
	baseFrontZ := boardCenterZ - 0.22
	baseRearZ := baseFrontZ - 1.18
	baseMidZ := 0.5 * (baseFrontZ + baseRearZ)
	baseW := 0.82
	baseH := 0.22

	// Stepped/wedged ballast tank body (lower slab + upper beveled ridge).
	mbskAddBox(b.pad, 0, baseH*0.36, baseMidZ, baseW, baseH*0.72, baseFrontZ-baseRearZ)
	mbskAddBox(b.pad, 0, baseH*0.80, baseMidZ-0.06, baseW*0.84, baseH*0.38, (baseFrontZ-baseRearZ)*0.82)
	// Molded traction ribs along top of ballast tank.
	for i := 0; i < 4; i++ {
		rz := baseRearZ + 0.24 + float64(i)*0.22
		mbskAddBox(b.dark, 0, baseH*1.01, rz, baseW*0.72, 0.025, 0.05)
	}
	// Water/sand fill cap near rear top of ballast tank.
	mbskAddCylinder(b.dark,
		mbskVec3{0.18, baseH * 0.98, baseRearZ + 0.18},
		mbskVec3{0.18, baseH*0.98 + 0.04, baseRearZ + 0.18},
		0.042, 0.042, 12, true, true)

	// Two rear transport roller wheels on steel axle.
	wheelR := 0.065
	wheelZ := baseFrontZ - 0.12
	mbskAddCylinder(b.post,
		mbskVec3{-baseW*0.5 - 0.05, wheelR, wheelZ},
		mbskVec3{baseW*0.5 + 0.05, wheelR, wheelZ},
		0.014, 0.014, 10, true, true)
	for _, side := range []float64{-1, 1} {
		mbskAddCylinder(b.dark,
			mbskVec3{side * (baseW*0.5 + 0.005), wheelR, wheelZ},
			mbskVec3{side * (baseW*0.5 + 0.055), wheelR, wheelZ},
			wheelR, wheelR, max(12, cfg.segments/2), true, true)
		mbskAddCylinder(b.trim,
			mbskVec3{side * (baseW*0.5 + 0.002), wheelR, wheelZ},
			mbskVec3{side * (baseW*0.5 + 0.058), wheelR, wheelZ},
			wheelR*0.42, wheelR*0.42, 10, true, true)
	}

	// Slightly forward-angled 3-section telescoping cylindrical steel pole.
	poleBase := mbskVec3{0, baseH * 0.85, baseMidZ + 0.04}
	poleTop := mbskVec3{0, boardCenterY + 0.02, boardCenterZ - 0.24}
	pMid1 := mbskLerp(poleBase, poleTop, 0.36)
	pMid2 := mbskLerp(poleBase, poleTop, 0.70)
	mbskAddCylinder(b.post, poleBase, pMid1, 0.048, 0.048, cfg.segments, true, true)
	mbskAddCylinder(b.post, pMid1, pMid2, 0.042, 0.042, cfg.segments, true, true)
	mbskAddCylinder(b.post, pMid2, poleTop, 0.036, 0.036, cfg.segments, true, true)
	// Telescoping collar sleeves.
	mbskAddCylinder(b.dark, mbskLerp(poleBase, poleTop, 0.34), mbskLerp(poleBase, poleTop, 0.38), 0.054, 0.054, cfg.segments, true, true)
	mbskAddCylinder(b.dark, mbskLerp(poleBase, poleTop, 0.68), mbskLerp(poleBase, poleTop, 0.72), 0.048, 0.048, cfg.segments, true, true)

	// Height-adjustment actuator crank on rear of pole.
	crankY := math.Min(1.55, rimY*0.52)
	crankT := (crankY - poleBase.y) / math.Max(0.1, poleTop.y-poleBase.y)
	crankPt := mbskLerp(poleBase, poleTop, mbskClamp(crankT, 0.2, 0.6))
	mbskAddBox(b.dark, 0, crankPt.y, crankPt.z-0.08, 0.07, 0.14, 0.10)
	mbskAddCylinder(b.post,
		mbskVec3{0, crankPt.y, crankPt.z - 0.12},
		mbskVec3{0, crankPt.y - 0.14, crankPt.z - 0.22},
		0.014, 0.014, 8, true, true)

	// Twin diagonal steel base-to-pole stabilizer braces.
	braceTop := mbskLerp(poleBase, poleTop, 0.28)
	for _, side := range []float64{-1, 1} {
		mbskAddCylinder(b.post,
			mbskVec3{side * baseW * 0.40, baseH * 0.85, baseFrontZ - 0.14},
			mbskVec3{side * 0.04, braceTop.y, braceTop.z},
			0.018, 0.018, 10, true, true)
	}

	// Rear Y-frame extension arms from pole top to acrylic backboard.
	mbskAddCylinder(b.post,
		mbskVec3{0, boardCenterY - 0.08, poleTop.z},
		mbskVec3{0, boardCenterY - 0.08, boardCenterZ - boardThick*0.5},
		0.028, 0.026, 10, true, true)
	for _, side := range []float64{-1, 1} {
		mbskAddCylinder(b.post,
			mbskVec3{0, boardCenterY + 0.02, poleTop.z},
			mbskVec3{side * boardW * 0.28, boardCenterY + boardH*0.24, boardCenterZ - boardThick*0.5},
			0.020, 0.018, 10, true, true)
	}

	// Acrylic rectangular backboard with black perimeter frame & white shooter's square (no heavy arena bottom pad).
	mbskBuildBackboardRect(b, 0, boardCenterY, boardCenterZ, boardW, boardH, boardThick, false)

	// Orange steel breakaway rim + white nylon net.
	mbskBuildRimAndNet(b, 0, rimY, rimCenterZ, rimR, boardFrontZ, cfg.segments, false)

	if cfg.shotClock {
		mbskBuildShotClock(b, 0, boardTopY+0.02, boardCenterZ-0.02, 0.70, false, rng)
	}

	if cfg.ball {
		ballR := 0.121
		bx := 0.42 + (rng.Float64()-0.5)*0.24
		bz := baseFrontZ + 0.35 + rng.Float64()*0.30
		mbskBuildBasketball(b, bx, ballR*1.026, bz, ballR, cfg.segments, rng.Float64()*2*math.Pi, (rng.Float64()-0.5)*1.2)
	}
}

// mbskBuildCourt constructs a polished maple hardwood half-court slab with painted key, free-throw
// circle, 3-point arc, full hydraulic stanchion hoop, and sideline player bench.
func mbskBuildCourt(cfg mbskNormalizedOpts, rng *mbskRNG, b *mbskBuckets) {
	deckH := 0.10
	courtW := 8.80
	courtZMin := -4.20 // behind baseline for stanchion
	courtZMax := 5.60  // toward half-court
	courtMidZ := 0.5 * (courtZMin + courtZMax)
	courtLen := courtZMax - courtZMin

	// Polished maple hardwood floor deck grounded at Y=0.
	mbskAddBox(b.court, 0, deckH*0.5, courtMidZ, courtW, deckH, courtLen)
	// Dark perimeter trim skirt around the court slab.
	skirtH := deckH * 0.96
	mbskAddBox(b.dark, 0, skirtH*0.5, courtZMin-0.04, courtW+0.16, skirtH, 0.08)
	mbskAddBox(b.dark, 0, skirtH*0.5, courtZMax+0.04, courtW+0.16, skirtH, 0.08)
	mbskAddBox(b.dark, -courtW*0.5-0.04, skirtH*0.5, courtMidZ, 0.08, skirtH, courtLen)
	mbskAddBox(b.dark, courtW*0.5+0.04, skirtH*0.5, courtMidZ, 0.08, skirtH, courtLen)

	// Painted court lines slightly above deck top to avoid z-fighting.
	lineY := deckH + 0.004
	lineH := 0.008
	lineW := 0.055
	baselineZ := -1.25
	rimCenterZ := 0.0
	halfCourtZ := courtZMax - 0.35
	playHalfW := courtW*0.5 - 0.65 // 3.75m

	// Baseline, half-court line, and sidelines.
	mbskAddBox(b.trim, 0, lineY, baselineZ, playHalfW*2, lineH, lineW)
	mbskAddBox(b.trim, 0, lineY, halfCourtZ, playHalfW*2, lineH, lineW)
	mbskAddBox(b.trim, -playHalfW, lineY, 0.5*(baselineZ+halfCourtZ), lineW, lineH, halfCourtZ-baselineZ)
	mbskAddBox(b.trim, playHalfW, lineY, 0.5*(baselineZ+halfCourtZ), lineW, lineH, halfCourtZ-baselineZ)

	// Painted key / lane rectangle (slightly tinted with pad color for contrast).
	keyHalfW := 1.45
	keyTopZ := baselineZ + 3.45
	mbskAddBox(b.pad, 0, deckH+0.002, 0.5*(baselineZ+keyTopZ), keyHalfW*2-0.04, 0.004, keyTopZ-baselineZ-0.04)
	// Key boundary lines.
	mbskAddBox(b.trim, -keyHalfW, lineY, 0.5*(baselineZ+keyTopZ), lineW, lineH, keyTopZ-baselineZ)
	mbskAddBox(b.trim, keyHalfW, lineY, 0.5*(baselineZ+keyTopZ), lineW, lineH, keyTopZ-baselineZ)
	mbskAddBox(b.trim, 0, lineY, keyTopZ, keyHalfW*2+lineW, lineH, lineW)

	// Free-throw circle arc centered at (0, keyTopZ).
	mbskAddCourtArc(b.trim, 0, lineY, keyTopZ, 1.10, lineW, lineH, 0, 2*math.Pi, max(20, cfg.segments))
	// Restricted-area arc under the hoop.
	mbskAddCourtArc(b.trim, 0, lineY, rimCenterZ, 0.85, lineW, lineH, 0, math.Pi, max(14, cfg.segments/2))
	// 3-point arc centered on rim + straight corner wings.
	threeR := 3.20
	mbskAddCourtArc(b.trim, 0, lineY, rimCenterZ, threeR, lineW, lineH, 0.08*math.Pi, 0.92*math.Pi, max(24, cfg.segments))
	wingX := threeR * math.Cos(0.08*math.Pi)
	wingZEnd := rimCenterZ + threeR*math.Sin(0.08*math.Pi)
	for _, side := range []float64{-1, 1} {
		mbskAddBox(b.trim, side*wingX, lineY, 0.5*(baselineZ+wingZEnd), lineW, lineH, wingZEnd-baselineZ)
	}
	// Half-court center circle arc.
	mbskAddCourtArc(b.trim, 0, lineY, halfCourtZ, 1.10, lineW, lineH, math.Pi, 2*math.Pi, max(16, cfg.segments/2))

	// Full hydraulic arena stanchion hoop resting on the court deck.
	mbskBuildHydraulicStanchion(cfg, rng, b, deckH, rimCenterZ)

	// Sideline player bench along +X edge of court.
	benchX := courtW*0.5 - 0.34
	benchZ := 2.40
	benchLen := 2.80
	seatY := deckH + 0.45
	// Steel bench legs (3 pairs).
	for _, dz := range []float64{-benchLen * 0.42, 0, benchLen * 0.42} {
		mbskAddBox(b.post, benchX-0.14, deckH+0.22, benchZ+dz, 0.04, 0.44, 0.04)
		mbskAddBox(b.post, benchX+0.14, deckH+0.22, benchZ+dz, 0.04, 0.44, 0.04)
		mbskAddBox(b.post, benchX, deckH+0.42, benchZ+dz, 0.32, 0.04, 0.04)
		// Backrest upright posts.
		mbskAddBox(b.post, benchX+0.16, seatY+0.20, benchZ+dz, 0.035, 0.40, 0.035)
	}
	// Padded bench seat & backrest cushions.
	mbskAddBox(b.pad, benchX, seatY+0.03, benchZ, 0.38, 0.07, benchLen)
	mbskAddBox(b.pad, benchX+0.14, seatY+0.34, benchZ, 0.07, 0.24, benchLen)

	// Optional basketballs on the court & near the bench.
	if cfg.ball {
		ballR := 0.121
		bx := (rng.Float64() - 0.5) * 0.80
		bz := 1.45 + rng.Float64()*0.75
		mbskBuildBasketball(b, bx, deckH+ballR*1.026, bz, ballR, cfg.segments, rng.Float64()*2*math.Pi, (rng.Float64()-0.5)*1.2)
		// Second spare ball resting beside the player bench.
		mbskBuildBasketball(b, benchX-0.38, deckH+ballR*1.026, benchZ-0.95, ballR, max(12, cfg.segments-4), rng.Float64()*2*math.Pi, 0.4)
	}
}

// mbskBuildArcade constructs a retro Pop-A-Shot twin-hoop arcade basketball game unit with
// tubular steel frame, slanted canvas ball-return ramp, glowing digital LED scoreboard, and racked balls.
func mbskBuildArcade(cfg mbskNormalizedOpts, rng *mbskRNG, b *mbskBuckets) {
	// Scale around regulation 3.05m default so total cabinet height is ~2.35m at default height.
	scale := cfg.height / mbskDefaultHeight
	cabW := 1.48 * scale
	cabD := 2.15 * scale
	cabH := 2.34 * scale
	tubeR := 0.022 * scale
	frontZ := cabD * 0.5
	rearZ := -cabD * 0.5

	// 4 vertical steel corner uprights grounded at Y=0 (front uprights shorter than rear hoop uprights).
	frontH := 0.92 * scale
	rearH := cabH - 0.04*scale
	for _, side := range []float64{-1, 1} {
		x := side * cabW * 0.5
		// Rubber foot pads at Y=0.
		mbskAddCylinder(b.dark, mbskVec3{x, 0, frontZ}, mbskVec3{x, 0.04 * scale, frontZ}, 0.036*scale, 0.032*scale, 10, true, true)
		mbskAddCylinder(b.dark, mbskVec3{x, 0, rearZ}, mbskVec3{x, 0.04 * scale, rearZ}, 0.036*scale, 0.032*scale, 10, true, true)
		// Front & rear steel tubes.
		mbskAddCylinder(b.post, mbskVec3{x, 0.04 * scale, frontZ}, mbskVec3{x, frontH, frontZ}, tubeR, tubeR, 12, true, true)
		mbskAddCylinder(b.post, mbskVec3{x, 0.04 * scale, rearZ}, mbskVec3{x, rearH, rearZ}, tubeR, tubeR, 12, true, true)
		// Bottom side rails.
		mbskAddCylinder(b.post, mbskVec3{x, 0.14 * scale, rearZ}, mbskVec3{x, 0.14 * scale, frontZ}, tubeR, tubeR, 12, true, true)
		// Sloped upper side guard rails (keeps stray balls inside the game).
		mbskAddCylinder(b.post, mbskVec3{x, frontH, frontZ}, mbskVec3{x, rearH - 0.24*scale, rearZ}, tubeR*0.9, tubeR*0.9, 12, true, true)
		// Mid vertical side support strut.
		mbskAddCylinder(b.post, mbskVec3{x, 0.14 * scale, 0}, mbskVec3{x, 0.5 * (frontH + rearH - 0.24*scale), 0}, tubeR*0.85, tubeR*0.85, 10, true, true)
		// Translucent side mesh panels / netting rods.
		for k := 1; k <= 3; k++ {
			t := float64(k) / 4.0
			pz := rearZ + t*(frontZ-rearZ)
			topY := (rearH - 0.24*scale) + t*(frontH-(rearH-0.24*scale))
			botY := 0.88*scale - t*0.24*scale
			mbskAddCylinder(b.net, mbskVec3{x, botY, pz}, mbskVec3{x, topY, pz}, 0.006*scale, 0.006*scale, 6, true, true)
		}
	}

	// Front & rear horizontal crossbars.
	mbskAddCylinder(b.post, mbskVec3{-cabW * 0.5, 0.14 * scale, rearZ}, mbskVec3{cabW * 0.5, 0.14 * scale, rearZ}, tubeR, tubeR, 12, true, true)
	mbskAddCylinder(b.post, mbskVec3{-cabW * 0.5, frontH, frontZ}, mbskVec3{cabW * 0.5, frontH, frontZ}, tubeR, tubeR, 12, true, true)
	mbskAddCylinder(b.post, mbskVec3{-cabW * 0.5, rearH, rearZ}, mbskVec3{cabW * 0.5, rearH, rearZ}, tubeR, tubeR, 12, true, true)

	// Lower front arcade cabinet apron with coin door bezel.
	mbskAddBox(b.dark, 0, 0.44*scale, frontZ-0.04*scale, cabW*0.96, 0.68*scale, 0.08*scale)
	mbskAddBox(b.post, 0, 0.42*scale, frontZ+0.01*scale, 0.28*scale, 0.36*scale, 0.03*scale)
	// Coin return slot & start button.
	mbskAddBox(b.led, -0.06*scale, 0.50*scale, frontZ+0.028*scale, 0.05*scale, 0.04*scale, 0.015*scale)
	mbskAddBox(b.led, 0.06*scale, 0.50*scale, frontZ+0.028*scale, 0.05*scale, 0.04*scale, 0.015*scale)

	// Slanted canvas ball-return ramp sloping from rear underside forward to player pickup trough.
	rampRear := mbskVec3{0, 1.06 * scale, rearZ + 0.06*scale}
	rampFront := mbskVec3{0, 0.78 * scale, frontZ - 0.10*scale}
	mbskAddBeam(b.pad, rampRear, rampFront, cabW*0.94, 0.035*scale)
	// Front curved lip / trough bar catching rolling balls.
	mbskAddBox(b.pad, 0, 0.84*scale, frontZ-0.06*scale, cabW*0.96, 0.14*scale, 0.04*scale)

	// Twin side-by-side miniature backboards, rims, and nets.
	miniBoardW := cabW * 0.44
	miniBoardH := 0.56 * scale
	miniBoardThick := 0.028 * scale
	miniBoardY := 1.72 * scale
	miniBoardZ := rearZ + 0.06*scale
	miniRimY := miniBoardY - miniBoardH*0.24
	miniRimR := math.Min(cfg.rimRadius*0.72, cabW*0.13)
	miniRimZ := miniBoardZ + miniBoardThick*0.5 + 0.08*scale + miniRimR

	for _, side := range []float64{-1, 1} {
		hx := side * cabW * 0.25
		mbskBuildBackboardRect(b, hx, miniBoardY, miniBoardZ, miniBoardW, miniBoardH, miniBoardThick, false)
		mbskBuildRimAndNet(b, hx, miniRimY, miniRimZ, miniRimR, miniBoardZ+miniBoardThick*0.5, max(12, cfg.segments-2), false)
	}

	// Wide retro LED digital scoreboard header spanning top of rear uprights.
	if cfg.shotClock {
		sbY := rearH - 0.10*scale
		sbW := cabW * 0.94
		sbH := 0.24 * scale
		sbD := 0.11 * scale
		mbskAddBox(b.dark, 0, sbY, rearZ+0.04*scale, sbW, sbH, sbD)
		// White decorative arcade header border strips.
		mbskAddBox(b.trim, 0, sbY+sbH*0.46, rearZ+0.04*scale+sbD*0.5+0.004, sbW*0.96, 0.018*scale, 0.008)
		mbskAddBox(b.trim, 0, sbY-sbH*0.46, rearZ+0.04*scale+sbD*0.5+0.004, sbW*0.96, 0.018*scale, 0.008)
		// Glowing 7-segment LED digits: HOME (42) | TIME (30) | GUEST (28).
		digitZ := rearZ + 0.04*scale + sbD*0.5 + 0.006
		digitH := sbH * 0.56
		digitW := digitH * 0.54
		mbskAddSevenSegDigit(b.led, -sbW*0.34, sbY, digitZ, digitW, digitH, 1, 4)
		mbskAddSevenSegDigit(b.led, -sbW*0.24, sbY, digitZ, digitW, digitH, 1, 2)
		mbskAddSevenSegDigit(b.led, -sbW*0.05, sbY, digitZ, digitW, digitH, 1, 3)
		mbskAddSevenSegDigit(b.led, sbW*0.05, sbY, digitZ, digitW, digitH, 1, 0)
		mbskAddSevenSegDigit(b.led, sbW*0.24, sbY, digitZ, digitW, digitH, 1, 2)
		mbskAddSevenSegDigit(b.led, sbW*0.34, sbY, digitZ, digitW, digitH, 1, 8)
	}

	// Racked mini basketballs sitting in the front return trough and mid-ramp.
	if cfg.ball {
		miniBallR := 0.095 * scale
		troughY := 0.80*scale + miniBallR
		troughZ := frontZ - 0.18*scale
		xs := []float64{-cabW * 0.30, -cabW * 0.10, cabW * 0.12, cabW * 0.31}
		for i, bx := range xs {
			jitterZ := (rng.Float64() - 0.5) * 0.06 * scale
			by := troughY
			bz := troughZ + jitterZ
			if i == 2 {
				// Place one ball mid-way rolling down the slanted canvas ramp.
				t := 0.42 + rng.Float64()*0.15
				pt := mbskLerp(rampRear, rampFront, t)
				by = pt.y + miniBallR + 0.02*scale
				bz = pt.z
			}
			mbskBuildBasketball(b, bx, by, bz, miniBallR, max(12, cfg.segments-4), rng.Float64()*2*math.Pi, (rng.Float64()-0.5)*1.5)
		}
	}
}

// --- Shared Component Builders ---

// mbskBuildBackboardRect builds a rectangular glass/acrylic backboard with aluminum perimeter frame,
// white border tape & shooter's square, and optional arena bottom-edge safety padding.
func mbskBuildBackboardRect(b *mbskBuckets, cx, cy, cz, w, h, thick float64, bottomPad bool) {
	frameW := math.Max(0.032, math.Min(w, h)*0.042)
	innerW := math.Max(0.1, w-frameW*2)
	innerH := math.Max(0.1, h-frameW*2)

	// Clear tempered glass / acrylic inner panel.
	mbskAddBox(b.glass, cx, cy, cz, innerW, innerH, thick*0.52)

	// Perimeter aluminum/steel outer frame rails.
	mbskAddBox(b.post, cx, cy+h*0.5-frameW*0.5, cz, w, frameW, thick)
	mbskAddBox(b.post, cx, cy-h*0.5+frameW*0.5, cz, w, frameW, thick)
	mbskAddBox(b.post, cx-w*0.5+frameW*0.5, cy, cz, frameW, innerH, thick)
	mbskAddBox(b.post, cx+w*0.5-frameW*0.5, cy, cz, frameW, innerH, thick)

	// Crisp white outer border lines & shooter's square on front face (proud of glass by 3mm).
	frontZ := cz + thick*0.26 + 0.004
	tapeW := math.Max(0.018, w*0.026)
	tapeD := 0.006
	bw := innerW - tapeW*0.6
	bh := innerH - tapeW*0.6
	mbskAddBox(b.trim, cx, cy+bh*0.5-tapeW*0.5, frontZ, bw, tapeW, tapeD)
	mbskAddBox(b.trim, cx, cy-bh*0.5+tapeW*0.5, frontZ, bw, tapeW, tapeD)
	mbskAddBox(b.trim, cx-bw*0.5+tapeW*0.5, cy, frontZ, tapeW, bh, tapeD)
	mbskAddBox(b.trim, cx+bw*0.5-tapeW*0.5, cy, frontZ, tapeW, bh, tapeD)

	// Shooter's square centered horizontally, sitting just above rim mount.
	sqW := w * 0.33
	sqH := h * 0.42
	sqBottomY := cy - h*0.5 + h*0.14
	sqMidY := sqBottomY + sqH*0.5
	mbskAddBox(b.trim, cx, sqBottomY+sqH-tapeW*0.5, frontZ, sqW, tapeW, tapeD)
	mbskAddBox(b.trim, cx, sqBottomY+tapeW*0.5, frontZ, sqW, tapeW, tapeD)
	mbskAddBox(b.trim, cx-sqW*0.5+tapeW*0.5, sqMidY, frontZ, tapeW, sqH, tapeD)
	mbskAddBox(b.trim, cx+sqW*0.5-tapeW*0.5, sqMidY, frontZ, tapeW, sqH, tapeD)

	// Thick arena bottom-edge & lower-corner protective foam padding.
	if bottomPad {
		padThick := thick + 0.044
		padH := 0.068
		mbskAddBox(b.pad, cx, cy-h*0.5-padH*0.25, cz, w+0.04, padH, padThick)
		// Side wrap ears up the lower corners.
		earH := h * 0.24
		for _, side := range []float64{-1, 1} {
			mbskAddBox(b.pad, cx+side*(w*0.5+0.015), cy-h*0.5+earH*0.5-0.02, cz, 0.055, earH, padThick)
		}
	}
}

// mbskBuildBackboardFan builds a classic NYC streetball fan-shaped (arched top) backboard.
func mbskBuildBackboardFan(b *mbskBuckets, cx, bottomY, cz, w, h, thick float64, segs int) {
	halfW := w * 0.5
	straightH := h * 0.42
	archH := h - straightH
	archSteps := max(12, segs)

	pts := make([][2]float64, 0, archSteps+3)
	pts = append(pts, [2]float64{cx - halfW, bottomY})
	pts = append(pts, [2]float64{cx + halfW, bottomY})
	for i := 0; i <= archSteps; i++ {
		ang := float64(i) / float64(archSteps) * math.Pi
		px := cx + halfW*math.Cos(ang)
		py := bottomY + straightH + archH*math.Sin(ang)
		pts = append(pts, [2]float64{px, py})
	}
	mbskAddExtrudedPolygonZ(b.glass, pts, cz-thick*0.5, cz+thick*0.5)

	// Painted shooter's square on front face of fan backboard.
	frontZ := cz + thick*0.5 + 0.004
	tapeW := math.Max(0.022, w*0.028)
	sqW := w * 0.36
	sqH := h * 0.40
	sqBotY := bottomY + h*0.14
	sqMidY := sqBotY + sqH*0.5
	mbskAddBox(b.trim, cx, sqBotY+sqH-tapeW*0.5, frontZ, sqW, tapeW, 0.006)
	mbskAddBox(b.trim, cx, sqBotY+tapeW*0.5, frontZ, sqW, tapeW, 0.006)
	mbskAddBox(b.trim, cx-sqW*0.5+tapeW*0.5, sqMidY, frontZ, tapeW, sqH, 0.006)
	mbskAddBox(b.trim, cx+sqW*0.5-tapeW*0.5, sqMidY, frontZ, tapeW, sqH, 0.006)
}

// mbskBuildRimAndNet constructs the orange breakaway steel rim, mounting bracket, and tapered
// diamond-lattice net (nylon or metallic chainlink).
func mbskBuildRimAndNet(b *mbskBuckets, cx, rimY, rimZ, rimR, boardFrontZ float64, segs int, chainNet bool) {
	tubeR := math.Max(0.008, rimR*0.044)
	majorSegs := max(16, segs)
	minorSegs := max(8, segs/2)

	// Primary orange steel rim torus (horizontal in XZ plane).
	mbskAddTorusY(b.rim, cx, rimY, rimZ, rimR, tubeR, majorSegs, minorSegs)
	if chainNet {
		// Heavy-duty playground double rim ring stacked directly underneath.
		mbskAddTorusY(b.rim, cx, rimY-tubeR*2.0, rimZ, rimR, tubeR*0.82, majorSegs, minorSegs)
	}

	// Mounting backplate & spring-loaded breakaway housing box connecting rim rear to backboard.
	gap := math.Max(0.05, (rimZ-rimR)-boardFrontZ)
	bracketZ := boardFrontZ + gap*0.5
	mbskAddBox(b.rim, cx, rimY-0.025, boardFrontZ+0.012, 0.14, 0.11, 0.024)
	mbskAddBox(b.rim, cx, rimY-0.028, bracketZ, 0.095, 0.075, gap+0.02)
	// Side gusset braces flanking the breakaway spring box.
	for _, side := range []float64{-1, 1} {
		mbskAddCylinder(b.rim,
			mbskVec3{cx + side*0.055, rimY - 0.055, boardFrontZ + 0.015},
			mbskVec3{cx + side*rimR*0.38, rimY - 0.005, rimZ - rimR*0.92},
			tubeR*0.65, tubeR*0.65, 8, true, true)
	}

	// Braided diamond-lattice net (12 loops around rim, 4 vertical tiers).
	loops := 12
	tiers := 4
	netLen := rimR * 1.88
	cordR := math.Max(0.0032, rimR*0.016)
	if chainNet {
		cordR *= 1.25
	}

	ringPts := make([][]mbskVec3, tiers+1)
	for t := 0; t <= tiers; t++ {
		frac := float64(t) / float64(tiers)
		y := rimY - tubeR*1.2 - frac*netLen
		// Classic hourglass/tapered basketball net profile.
		rad := rimR * (0.96 - 0.42*frac + 0.04*math.Sin(frac*math.Pi))
		angOffset := 0.0
		if t%2 == 1 {
			angOffset = math.Pi / float64(loops)
		}
		pts := make([]mbskVec3, loops)
		for i := 0; i < loops; i++ {
			a := 2.0*math.Pi*float64(i)/float64(loops) + angOffset
			pts[i] = mbskVec3{
				x: cx + rad*math.Cos(a),
				y: y,
				z: rimZ + rad*math.Sin(a),
			}
		}
		ringPts[t] = pts
	}

	// Small rim attachment loops on top tier.
	for i := 0; i < loops; i++ {
		p := ringPts[0][i]
		mbskAddCylinder(b.rim,
			mbskVec3{p.x, rimY - tubeR*0.4, p.z},
			mbskVec3{p.x, rimY - tubeR*1.6, p.z},
			cordR*1.1, cordR*1.1, 6, true, true)
	}

	// Crisscrossing diamond net cords between adjacent tiers.
	for t := 0; t < tiers; t++ {
		curr := ringPts[t]
		next := ringPts[t+1]
		for i := 0; i < loops; i++ {
			var nA, nB int
			if t%2 == 0 {
				nA = i
				nB = (i - 1 + loops) % loops
			} else {
				nA = i
				nB = (i + 1) % loops
			}
			mbskAddCylinder(b.net, curr[i], next[nA], cordR, cordR, 6, false, false)
			mbskAddCylinder(b.net, curr[i], next[nB], cordR, cordR, 6, false, false)
		}
	}
	// Bottom cinch ring connecting final net loops.
	last := ringPts[tiers]
	for i := 0; i < loops; i++ {
		mbskAddCylinder(b.net, last[i], last[(i+1)%loops], cordR*1.1, cordR*1.1, 6, false, false)
	}
}

// mbskBuildShotClock constructs a top-mounted 24-second shot clock housing with glowing red LED digits.
func mbskBuildShotClock(b *mbskBuckets, cx, baseY, cz, scale float64, dualFace bool, rng *mbskRNG) {
	stemH := 0.16 * scale
	boxW := 0.56 * scale
	boxH := 0.40 * scale
	boxD := 0.18 * scale
	boxY := baseY + stemH + boxH*0.5

	// Steel support stem & flange.
	mbskAddBox(b.post, cx, baseY+stemH*0.5, cz, 0.08*scale, stemH, 0.08*scale)
	mbskAddBox(b.post, cx, baseY+0.015*scale, cz, 0.22*scale, 0.03*scale, 0.12*scale)

	// Matte dark shot clock cabinet housing.
	mbskAddBox(b.dark, cx, boxY, cz, boxW, boxH, boxD)
	// Top red LED buzzer light strip.
	mbskAddBox(b.led, cx, boxY+boxH*0.5+0.018*scale, cz, boxW*0.92, 0.032*scale, boxD*0.55)

	// Pick deterministic 2-digit shot clock reading (default 24 on seed 1, varied slightly otherwise).
	tens, ones := 2, 4
	if rng != nil && rng.Intn(4) == 3 {
		tens = 1
		ones = 4 + rng.Intn(6)
	}

	digitH := boxH * 0.56
	digitW := digitH * 0.52
	frontZ := cz + boxD*0.5 + 0.006
	mbskAddSevenSegDigit(b.led, cx-boxW*0.17, boxY+0.02*scale, frontZ, digitW, digitH, 1, tens)
	mbskAddSevenSegDigit(b.led, cx+boxW*0.17, boxY+0.02*scale, frontZ, digitW, digitH, 1, ones)
	// Lower game-clock LED indicator bar.
	mbskAddBox(b.led, cx, boxY-boxH*0.34, frontZ, boxW*0.58, 0.026*scale, 0.008)

	if dualFace {
		backZ := cz - boxD*0.5 - 0.006
		mbskAddSevenSegDigit(b.led, cx+boxW*0.17, boxY+0.02*scale, backZ, digitW, digitH, -1, tens)
		mbskAddSevenSegDigit(b.led, cx-boxW*0.17, boxY+0.02*scale, backZ, digitW, digitH, -1, ones)
		mbskAddBox(b.led, cx, boxY-boxH*0.34, backZ, boxW*0.58, 0.026*scale, 0.008)
	}
}

// mbskAddSevenSegDigit emits 3D emissive bar segments for a single 0..9 digital LED numeral.
func mbskAddSevenSegDigit(m *mbskSubmesh, cx, cy, cz, w, h, facingZ float64, digit int) {
	// Segments: 0=top, 1=top-right, 2=bot-right, 3=bottom, 4=bot-left, 5=top-left, 6=middle.
	patterns := [10][7]bool{
		{true, true, true, true, true, true, false},     // 0
		{false, true, true, false, false, false, false}, // 1
		{true, true, false, true, true, false, true},    // 2
		{true, true, true, true, false, false, true},    // 3
		{false, true, true, false, false, true, true},   // 4
		{true, false, true, true, false, true, true},    // 5
		{true, false, true, true, true, true, true},     // 6
		{true, true, true, false, false, false, false},  // 7
		{true, true, true, true, true, true, true},      // 8
		{true, true, true, true, false, true, true},     // 9
	}
	if digit < 0 || digit > 9 {
		digit = 0
	}
	p := patterns[digit]
	t := math.Max(0.008, w*0.20)
	d := 0.008
	halfW := w * 0.5
	halfH := h * 0.5
	segLenH := w - t*0.6
	segLenV := halfH - t*0.5
	sx := 1.0
	if facingZ < 0 {
		sx = -1.0
	}

	if p[0] {
		mbskAddBox(m, cx, cy+halfH-t*0.5, cz, segLenH, t, d)
	}
	if p[1] {
		mbskAddBox(m, cx+sx*(halfW-t*0.5), cy+halfH*0.5, cz, t, segLenV, d)
	}
	if p[2] {
		mbskAddBox(m, cx+sx*(halfW-t*0.5), cy-halfH*0.5, cz, t, segLenV, d)
	}
	if p[3] {
		mbskAddBox(m, cx, cy-halfH+t*0.5, cz, segLenH, t, d)
	}
	if p[4] {
		mbskAddBox(m, cx-sx*(halfW-t*0.5), cy-halfH*0.5, cz, t, segLenV, d)
	}
	if p[5] {
		mbskAddBox(m, cx-sx*(halfW-t*0.5), cy+halfH*0.5, cz, t, segLenV, d)
	}
	if p[6] {
		mbskAddBox(m, cx, cy, cz, segLenH, t, d)
	}
}

// mbskBuildBasketball builds a pebbled orange leather basketball with black ribbed channel seams.
func mbskBuildBasketball(b *mbskBuckets, cx, cy, cz, radius float64, segs int, yaw, pitch float64) {
	stacks := max(10, segs/2+2)
	slices := max(12, segs)
	mbskAddUVSphere(b.ball, cx, cy, cz, radius, stacks, slices)

	// Rotate seam curves around center by yaw (Y) and pitch (X).
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	cosP, sinP := math.Cos(pitch), math.Sin(pitch)
	xform := func(v mbskVec3) mbskVec3 {
		// Pitch around X.
		y1 := v.y*cosP - v.z*sinP
		z1 := v.y*sinP + v.z*cosP
		// Yaw around Y.
		x2 := v.x*cosY + z1*sinY
		z2 := -v.x*sinY + z1*cosY
		return mbskVec3{cx + x2, cy + y1, cz + z2}
	}

	seamR := radius * 0.022
	surfR := radius * 1.004
	steps := max(18, segs)

	// 1. Equator seam (XZ plane).
	eq := make([]mbskVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(steps)
		eq = append(eq, xform(mbskVec3{surfR * math.Cos(a), 0, surfR * math.Sin(a)}))
	}
	mbskAddTubePath(b.dark, eq, seamR, 6, false, false)

	// 2. Primary meridian seam (XY plane).
	mer := make([]mbskVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(steps)
		mer = append(mer, xform(mbskVec3{surfR * math.Cos(a), surfR * math.Sin(a), 0}))
	}
	mbskAddTubePath(b.dark, mer, seamR, 6, false, false)

	// 3. Two classic curved side-panel basketball channel seams.
	for _, sign := range []float64{-1, 1} {
		sideCurve := make([]mbskVec3, 0, steps+1)
		for i := 0; i <= steps; i++ {
			a := 2.0 * math.Pi * float64(i) / float64(steps)
			// Spherical wave curve wrapping the +/-Z hemispheres.
			lat := 0.58 * math.Sin(a)
			lon := a
			px := math.Cos(lat) * math.Cos(lon)
			py := math.Sin(lat)
			pz := sign * (0.55 + 0.45*math.Abs(math.Sin(lon)))
			u := mbskUnit(mbskVec3{px, py, pz})
			sideCurve = append(sideCurve, xform(mbskScale(u, surfR)))
		}
		mbskAddTubePath(b.dark, sideCurve, seamR*0.92, 6, false, false)
	}
}

// mbskAddCourtArc emits a segmented flat painted arc line on the court surface.
func mbskAddCourtArc(m *mbskSubmesh, cx, y, cz, radius, width, height, startAng, endAng float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	rIn := math.Max(0.01, radius-width*0.5)
	rOut := radius + width*0.5
	y0 := y - height*0.5
	y1 := y + height*0.5
	for i := 0; i < segs; i++ {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := mbskVec3{cx + rIn*c0, y1, cz + rIn*s0}
		p1 := mbskVec3{cx + rOut*c0, y1, cz + rOut*s0}
		p2 := mbskVec3{cx + rOut*c1, y1, cz + rOut*s1}
		p3 := mbskVec3{cx + rIn*c1, y1, cz + rIn*s1}
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Top face (+Y).
		mbskAddQuadNormal(m, p0, p3, p2, p1, mbskVec3{0, 1, 0}, u0, 0, u1, 1)
		// Outer edge strip.
		q0 := mbskVec3{p1.x, y0, p1.z}
		q1 := mbskVec3{p2.x, y0, p2.z}
		mbskAddQuadNormal(m, q0, q1, p2, p1, mbskVec3{c0, 0, s0}, u0, 0, u1, 1)
	}
}

// --- Geometry Primitives ---

type mbskSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbskSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbskNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbskSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mbskVec3 struct {
	x, y, z float64
}

func mbskAdd(a, b mbskVec3) mbskVec3 { return mbskVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mbskSub(a, b mbskVec3) mbskVec3 { return mbskVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mbskScale(a mbskVec3, s float64) mbskVec3 { return mbskVec3{a.x * s, a.y * s, a.z * s} }

func mbskLerp(a, b mbskVec3, t float64) mbskVec3 {
	return mbskVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mbskDot(a, b mbskVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mbskCross(a, b mbskVec3) mbskVec3 {
	return mbskVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mbskLen(a mbskVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mbskUnit(a mbskVec3) mbskVec3 {
	nx, ny, nz := mbskNormalize3(a.x, a.y, a.z)
	return mbskVec3{nx, ny, nz}
}

func mbskOrthoBasis(axis mbskVec3) (mbskVec3, mbskVec3, mbskVec3) {
	w := mbskUnit(axis)
	ref := mbskVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mbskVec3{1, 0, 0}
	}
	u := mbskUnit(mbskCross(ref, w))
	v := mbskUnit(mbskCross(w, u))
	return u, v, w
}

func mbskAddQuadNormal(m *mbskSubmesh, p0, p1, p2, p3, n mbskVec3, u0, v0, u1, v1 float64) {
	a := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	b := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v0)
	c := m.AddVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u1, v1)
	d := m.AddVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(a, b, c)
	m.AddTri(a, c, d)
}

// mbskAddBox emits an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mbskAddBox(m *mbskSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z face
	mbskAddQuadNormal(m,
		mbskVec3{x0, y0, z1}, mbskVec3{x1, y0, z1}, mbskVec3{x1, y1, z1}, mbskVec3{x0, y1, z1},
		mbskVec3{0, 0, 1}, 0, 0, 1, 1)
	// -Z face
	mbskAddQuadNormal(m,
		mbskVec3{x1, y0, z0}, mbskVec3{x0, y0, z0}, mbskVec3{x0, y1, z0}, mbskVec3{x1, y1, z0},
		mbskVec3{0, 0, -1}, 0, 0, 1, 1)
	// +X face
	mbskAddQuadNormal(m,
		mbskVec3{x1, y0, z1}, mbskVec3{x1, y0, z0}, mbskVec3{x1, y1, z0}, mbskVec3{x1, y1, z1},
		mbskVec3{1, 0, 0}, 0, 0, 1, 1)
	// -X face
	mbskAddQuadNormal(m,
		mbskVec3{x0, y0, z0}, mbskVec3{x0, y0, z1}, mbskVec3{x0, y1, z1}, mbskVec3{x0, y1, z0},
		mbskVec3{-1, 0, 0}, 0, 0, 1, 1)
	// +Y face
	mbskAddQuadNormal(m,
		mbskVec3{x0, y1, z1}, mbskVec3{x1, y1, z1}, mbskVec3{x1, y1, z0}, mbskVec3{x0, y1, z0},
		mbskVec3{0, 1, 0}, 0, 0, 1, 1)
	// -Y face
	mbskAddQuadNormal(m,
		mbskVec3{x0, y0, z0}, mbskVec3{x1, y0, z0}, mbskVec3{x1, y0, z1}, mbskVec3{x0, y0, z1},
		mbskVec3{0, -1, 0}, 0, 0, 1, 1)
}

// mbskAddBeam emits an oriented rectangular beam from p0 to p1 with cross-section (widthX, heightY).
func mbskAddBeam(m *mbskSubmesh, p0, p1 mbskVec3, widthX, heightY float64) {
	axis := mbskSub(p1, p0)
	if mbskLen(axis) < 1e-7 {
		return
	}
	w := mbskUnit(axis)
	// Keep width horizontal along X whenever possible.
	ref := mbskVec3{0, 1, 0}
	if math.Abs(w.y) > 0.95 {
		ref = mbskVec3{0, 0, 1}
	}
	u := mbskUnit(mbskCross(ref, w))
	v := mbskUnit(mbskCross(w, u))

	hw := mbskScale(u, widthX*0.5)
	hh := mbskScale(v, heightY*0.5)

	c00 := mbskAdd(mbskSub(p0, hw), mbskScale(hh, -1))
	c10 := mbskAdd(mbskAdd(p0, hw), mbskScale(hh, -1))
	c11 := mbskAdd(mbskAdd(p0, hw), hh)
	c01 := mbskAdd(mbskSub(p0, hw), hh)

	d00 := mbskAdd(mbskSub(p1, hw), mbskScale(hh, -1))
	d10 := mbskAdd(mbskAdd(p1, hw), mbskScale(hh, -1))
	d11 := mbskAdd(mbskAdd(p1, hw), hh)
	d01 := mbskAdd(mbskSub(p1, hw), hh)

	// 4 side faces.
	mbskAddQuadNormal(m, c01, c11, d11, d01, v, 0, 0, 1, 1)
	mbskAddQuadNormal(m, c10, c00, d00, d10, mbskScale(v, -1), 0, 0, 1, 1)
	mbskAddQuadNormal(m, c11, c10, d10, d11, u, 0, 0, 1, 1)
	mbskAddQuadNormal(m, c00, c01, d01, d00, mbskScale(u, -1), 0, 0, 1, 1)
	// End caps.
	mbskAddQuadNormal(m, c00, c10, c11, c01, mbskScale(w, -1), 0, 0, 1, 1)
	mbskAddQuadNormal(m, d10, d00, d01, d11, w, 0, 0, 1, 1)
}

// mbskAddCylinder emits a tapered cylinder from p0 (radius r0) to p1 (radius r1).
func mbskAddCylinder(m *mbskSubmesh, p0, p1 mbskVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mbskSub(p1, p0)
	length := mbskLen(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	u, v, w := mbskOrthoBasis(axis)
	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nr := length / slopeLen
	nw := dr / slopeLen

	for i := 0; i < segs; i++ {
		t0 := 2.0 * math.Pi * float64(i) / float64(segs)
		t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		rad0 := mbskAdd(mbskScale(u, c0), mbskScale(v, s0))
		rad1 := mbskAdd(mbskScale(u, c1), mbskScale(v, s1))

		n0 := mbskUnit(mbskAdd(mbskScale(rad0, nr), mbskScale(w, nw)))
		n1 := mbskUnit(mbskAdd(mbskScale(rad1, nr), mbskScale(w, nw)))

		a0 := mbskAdd(p0, mbskScale(rad0, r0))
		b0 := mbskAdd(p0, mbskScale(rad1, r0))
		a1 := mbskAdd(p1, mbskScale(rad0, r1))
		b1 := mbskAdd(p1, mbskScale(rad1, r1))

		va := m.AddVertex(a0.x, a0.y, a0.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b0.x, b0.y, b0.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(b1.x, b1.y, b1.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(a1.x, a1.y, a1.z, n0.x, n0.y, n0.z, u0, 1)

		m.AddTri(va, vd, vc)
		m.AddTri(va, vc, vb)
	}

	if cap0 && r0 > 1e-7 {
		n := mbskScale(w, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			t := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(t), math.Sin(t)
			pt := mbskAdd(p0, mbskScale(mbskAdd(mbskScale(u, c), mbskScale(v, s)), r0))
			ring[i] = m.AddVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ring[(i+1)%segs], ring[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		n := w
		center := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			t := 2.0 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(t), math.Sin(t)
			pt := mbskAdd(p1, mbskScale(mbskAdd(mbskScale(u, c), mbskScale(v, s)), r1))
			ring[i] = m.AddVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

// mbskAddTorusY emits a horizontal torus centered at (cx, cy, cz) with symmetry axis along Y.
func mbskAddTorusY(m *mbskSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ring := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		phi := 2.0 * math.Pi * u
		cp, sp := math.Cos(phi), math.Sin(phi)
		ring[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			theta := 2.0 * math.Pi * v
			ct, st := math.Cos(theta), math.Sin(theta)
			r := majorR + minorR*ct
			px := cx + r*cp
			py := cy + minorR*st
			pz := cz + r*sp
			nx := ct * cp
			ny := st
			nz := ct * sp
			ring[i][j] = m.AddVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := ring[i][j]
			b := ring[i+1][j]
			c := ring[i+1][j+1]
			d := ring[i][j+1]
			m.AddTri(a, d, c)
			m.AddTri(a, c, b)
		}
	}
}

// mbskAddTubePath sweeps a circular cross-section along a 3D polyline using parallel-transport frames.
func mbskAddTubePath(m *mbskSubmesh, pts []mbskVec3, radius float64, segs int, capStart, capEnd bool) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	n := len(pts)
	tangents := make([]mbskVec3, n)
	for i := 0; i < n; i++ {
		switch i {
		case 0:
			tangents[i] = mbskUnit(mbskSub(pts[1], pts[0]))
		case n - 1:
			tangents[i] = mbskUnit(mbskSub(pts[n-1], pts[n-2]))
		default:
			t0 := mbskUnit(mbskSub(pts[i], pts[i-1]))
			t1 := mbskUnit(mbskSub(pts[i+1], pts[i]))
			sum := mbskAdd(t0, t1)
			if mbskLen(sum) < 1e-6 {
				tangents[i] = t1
			} else {
				tangents[i] = mbskUnit(sum)
			}
		}
	}

	us := make([]mbskVec3, n)
	vs := make([]mbskVec3, n)
	us[0], vs[0], _ = mbskOrthoBasis(tangents[0])
	for i := 1; i < n; i++ {
		prevU := us[i-1]
		t := tangents[i]
		// Project prevU perpendicular to t for twist-free parallel transport.
		proj := mbskSub(prevU, mbskScale(t, mbskDot(prevU, t)))
		if mbskLen(proj) < 1e-6 {
			us[i], vs[i], _ = mbskOrthoBasis(t)
		} else {
			us[i] = mbskUnit(proj)
			vs[i] = mbskUnit(mbskCross(t, us[i]))
		}
	}

	rings := make([][]uint32, n)
	for i := 0; i < n; i++ {
		vCoord := float64(i) / float64(n-1)
		rings[i] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := 2.0 * math.Pi * uCoord
			c, sn := math.Cos(ang), math.Sin(ang)
			norm := mbskUnit(mbskAdd(mbskScale(us[i], c), mbskScale(vs[i], sn)))
			pos := mbskAdd(pts[i], mbskScale(norm, radius))
			rings[i][s] = m.AddVertex(pos.x, pos.y, pos.z, norm.x, norm.y, norm.z, uCoord, vCoord)
		}
	}
	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			a := rings[i][s]
			b := rings[i][s+1]
			c := rings[i+1][s+1]
			d := rings[i+1][s]
			m.AddTri(a, d, c)
			m.AddTri(a, b, c)
		}
	}

	if capStart {
		norm := mbskScale(tangents[0], -1)
		center := m.AddVertex(pts[0].x, pts[0].y, pts[0].z, norm.x, norm.y, norm.z, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(ang), math.Sin(ang)
			dir := mbskAdd(mbskScale(us[0], c), mbskScale(vs[0], sn))
			pos := mbskAdd(pts[0], mbskScale(dir, radius))
			capRing[s] = m.AddVertex(pos.x, pos.y, pos.z, norm.x, norm.y, norm.z, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, capRing[(s+1)%segs], capRing[s])
		}
	}
	if capEnd {
		last := n - 1
		norm := tangents[last]
		center := m.AddVertex(pts[last].x, pts[last].y, pts[last].z, norm.x, norm.y, norm.z, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for s := 0; s < segs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(ang), math.Sin(ang)
			dir := mbskAdd(mbskScale(us[last], c), mbskScale(vs[last], sn))
			pos := mbskAdd(pts[last], mbskScale(dir, radius))
			capRing[s] = m.AddVertex(pos.x, pos.y, pos.z, norm.x, norm.y, norm.z, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, capRing[s], capRing[(s+1)%segs])
		}
	}
}

// mbskAddUVSphere emits a UV sphere centered at (cx, cy, cz) with outward unit normals.
func mbskAddUVSphere(m *mbskSubmesh, cx, cy, cz, radius float64, stacks, slices int) {
	if radius <= 0 || stacks < 4 || slices < 6 {
		return
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			px := cx + radius*nx
			py := cy + radius*ny
			pz := cz + radius*nz
			grid[i][j] = m.AddVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			b := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			if i > 0 {
				m.AddTri(a, b, c)
			}
			if i < stacks-1 {
				m.AddTri(a, c, d)
			}
		}
	}
}

// mbskAddExtrudedPolygonZ extrudes a convex CCW 2D polygon in the XY plane from z0 to z1.
func mbskAddExtrudedPolygonZ(m *mbskSubmesh, pts [][2]float64, z0, z1 float64) {
	n := len(pts)
	if n < 3 || z1 <= z0 {
		return
	}
	// Centroid for fan triangulation of front and back faces.
	var cx, cy float64
	minX, maxX := pts[0][0], pts[0][0]
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts {
		cx += p[0]
		cy += p[1]
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	cx /= float64(n)
	cy /= float64(n)
	spanX := math.Max(1e-6, maxX-minX)
	spanY := math.Max(1e-6, maxY-minY)

	// Front face (+Z at z1).
	fc := m.AddVertex(cx, cy, z1, 0, 0, 1, (cx-minX)/spanX, (cy-minY)/spanY)
	fRing := make([]uint32, n)
	for i, p := range pts {
		fRing[i] = m.AddVertex(p[0], p[1], z1, 0, 0, 1, (p[0]-minX)/spanX, (p[1]-minY)/spanY)
	}
	for i := 0; i < n; i++ {
		m.AddTri(fc, fRing[i], fRing[(i+1)%n])
	}

	// Back face (-Z at z0).
	bc := m.AddVertex(cx, cy, z0, 0, 0, -1, (cx-minX)/spanX, (cy-minY)/spanY)
	bRing := make([]uint32, n)
	for i, p := range pts {
		bRing[i] = m.AddVertex(p[0], p[1], z0, 0, 0, -1, (p[0]-minX)/spanX, (p[1]-minY)/spanY)
	}
	for i := 0; i < n; i++ {
		m.AddTri(bc, bRing[(i+1)%n], bRing[i])
	}

	// Perimeter side walls.
	for i := 0; i < n; i++ {
		p0 := pts[i]
		p1 := pts[(i+1)%n]
		dx := p1[0] - p0[0]
		dy := p1[1] - p0[1]
		nx, ny, nz := mbskNormalize3(dy, -dx, 0)
		u0 := float64(i) / float64(n)
		u1 := float64(i+1) / float64(n)
		mbskAddQuadNormal(m,
			mbskVec3{p0[0], p0[1], z0},
			mbskVec3{p1[0], p1[1], z0},
			mbskVec3{p1[0], p1[1], z1},
			mbskVec3{p0[0], p0[1], z1},
			mbskVec3{nx, ny, nz}, u0, 0, u1, 1)
	}
}

// --- Math, Color, RNG, and IO Utilities ---

func mbskIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbskClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mbskNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbskCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mbskParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	r8, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	g8, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	b8, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		mbskSRGBToLinear(float64(r8) / 255.0),
		mbskSRGBToLinear(float64(g8) / 255.0),
		mbskSRGBToLinear(float64(b8) / 255.0),
	}, nil
}

func mbskSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

type mbskRNG struct {
	state uint64
}

func mbskNewRNG(seed int64) *mbskRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mbskRNG{state: s}
}

func (r *mbskRNG) Next() uint64 {
	// SplitMix64 deterministic PRNG.
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbskRNG) Float64() float64 {
	return float64(r.Next()>>11) / (1 << 53)
}

func (r *mbskRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.Next() % uint64(n))
}

func mbskWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbasketball-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
