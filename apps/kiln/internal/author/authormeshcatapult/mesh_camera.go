package authormeshcatapult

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
	mcamDefaultPreset     = "slr"
	mcamDefaultScale      = 1.0
	mcamDefaultLensLength = 1.0
	mcamDefaultLensRadius = 1.0
	mcamDefaultTiltAngle  = 0.0
	mcamDefaultSegments   = 24
	mcamDefaultSeed       = int64(1)

	mcamMinSegments   = 8
	mcamMaxSegments   = 64
	mcamMinLensLength = 0.3
	mcamMaxLensLength = 3.0
	mcamMinLensRadius = 0.5
	mcamMaxLensRadius = 2.0
	mcamMinTiltAngle  = -60.0
	mcamMaxTiltAngle  = 60.0
)

// MeshCameraOptions configures BuildCamera and WriteMeshCameraGLB.
type MeshCameraOptions struct {
	Preset       string
	Scale        float64
	LensLength   float64
	LensRadius   float64
	Tripod       *bool
	TiltAngle    float64
	Segments     int
	Seed         int64
	BodyColor    string
	LeatherColor string
	ChromeColor  string
	GlassColor   string
	LEDColor     string
}

// DefaultMeshCameraOptions returns the default procedural camera prop options.
func DefaultMeshCameraOptions() MeshCameraOptions {
	return MeshCameraOptions{
		Preset:     mcamDefaultPreset,
		Scale:      mcamDefaultScale,
		LensLength: mcamDefaultLensLength,
		LensRadius: mcamDefaultLensRadius,
		TiltAngle:  mcamDefaultTiltAngle,
		Segments:   mcamDefaultSegments,
		Seed:       mcamDefaultSeed,
	}
}

// MeshCameraReport summarizes a BuildCamera or WriteMeshCameraGLB run.
type MeshCameraReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Scale       float64    `json:"scale"`
	LensLength  float64    `json:"lensLength"`
	LensRadius  float64    `json:"lensRadius"`
	Tripod      bool       `json:"tripod"`
	TiltAngle   float64    `json:"tiltAngle"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcamPalette struct {
	bodyHex    string
	leatherHex string
	chromeHex  string
	glassHex   string
	ledHex     string
	bodyRough  float32
	bodyMetal  float32
	leathRough float32
	leathMetal float32
	chrRough   float32
	chrMetal   float32
	emissive   float32
}

func mcamPresetPalette(preset string) mcamPalette {
	switch preset {
	case "cinema":
		return mcamPalette{
			bodyHex:    "#1e2024",
			leatherHex: "#151618",
			chromeHex:  "#b8bec6",
			glassHex:   "#102238",
			ledHex:     "#e82020",
			bodyRough:  0.48,
			bodyMetal:  0.35,
			leathRough: 0.82,
			leathMetal: 0.04,
			chrRough:   0.22,
			chrMetal:   0.88,
			emissive:   2.4,
		}
	case "cctv":
		return mcamPalette{
			bodyHex:    "#d8dce0",
			leatherHex: "#1c1e22",
			chromeHex:  "#889098",
			glassHex:   "#0e1c2e",
			ledHex:     "#ff1c1c",
			bodyRough:  0.40,
			bodyMetal:  0.22,
			leathRough: 0.78,
			leathMetal: 0.06,
			chrRough:   0.30,
			chrMetal:   0.78,
			emissive:   2.8,
		}
	case "bellows":
		return mcamPalette{
			bodyHex:    "#5c2a18",
			leatherHex: "#2d1215",
			chromeHex:  "#c89e44",
			glassHex:   "#122434",
			ledHex:     "#e82020",
			bodyRough:  0.46,
			bodyMetal:  0.04,
			leathRough: 0.86,
			leathMetal: 0.02,
			chrRough:   0.24,
			chrMetal:   0.90,
			emissive:   0.0,
		}
	case "rig":
		return mcamPalette{
			bodyHex:    "#191b1f",
			leatherHex: "#121316",
			chromeHex:  "#68707a",
			glassHex:   "#10243a",
			ledHex:     "#28b8e8",
			bodyRough:  0.50,
			bodyMetal:  0.30,
			leathRough: 0.84,
			leathMetal: 0.04,
			chrRough:   0.26,
			chrMetal:   0.86,
			emissive:   1.8,
		}
	default: // slr
		return mcamPalette{
			bodyHex:    "#1e2024",
			leatherHex: "#141517",
			chromeHex:  "#cfd4da",
			glassHex:   "#10243a",
			ledHex:     "#e82424",
			bodyRough:  0.44,
			bodyMetal:  0.32,
			leathRough: 0.85,
			leathMetal: 0.04,
			chrRough:   0.20,
			chrMetal:   0.90,
			emissive:   2.2,
		}
	}
}

type mcamNormalizedOpts struct {
	preset       string
	scale        float64
	lensLength   float64
	lensRadius   float64
	tripod       bool
	tiltAngle    float64
	segments     int
	seed         int64
	bodyColor    [3]float64
	leatherColor [3]float64
	chromeColor  [3]float64
	glassColor   [3]float64
	ledColor     [3]float64
	palette      mcamPalette
}

func mcamNormalizeOptions(opts MeshCameraOptions) (mcamNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcamDefaultPreset
	}
	switch preset {
	case "slr", "cinema", "cctv", "bellows", "rig":
	default:
		return mcamNormalizedOpts{}, fmt.Errorf("gen mesh camera: unsupported preset %q (want slr, cinema, cctv, bellows, or rig)", opts.Preset)
	}

	if !mcamIsFinite(opts.Scale) || opts.Scale <= 0 {
		return mcamNormalizedOpts{}, fmt.Errorf("gen mesh camera: scale must be finite and > 0, got %v", opts.Scale)
	}
	if !mcamIsFinite(opts.LensLength) || opts.LensLength < mcamMinLensLength || opts.LensLength > mcamMaxLensLength {
		return mcamNormalizedOpts{}, fmt.Errorf("gen mesh camera: lens-length must be in [%.1f, %.1f], got %v", mcamMinLensLength, mcamMaxLensLength, opts.LensLength)
	}
	if !mcamIsFinite(opts.LensRadius) || opts.LensRadius < mcamMinLensRadius || opts.LensRadius > mcamMaxLensRadius {
		return mcamNormalizedOpts{}, fmt.Errorf("gen mesh camera: lens-radius must be in [%.1f, %.1f], got %v", mcamMinLensRadius, mcamMaxLensRadius, opts.LensRadius)
	}
	if !mcamIsFinite(opts.TiltAngle) || opts.TiltAngle < mcamMinTiltAngle || opts.TiltAngle > mcamMaxTiltAngle {
		return mcamNormalizedOpts{}, fmt.Errorf("gen mesh camera: tilt must be in [%.0f, %.0f], got %v", mcamMinTiltAngle, mcamMaxTiltAngle, opts.TiltAngle)
	}
	if opts.Segments < mcamMinSegments || opts.Segments > mcamMaxSegments {
		return mcamNormalizedOpts{}, fmt.Errorf("gen mesh camera: segments must be in [%d, %d], got %d", mcamMinSegments, mcamMaxSegments, opts.Segments)
	}

	tripod := preset == "cinema" || preset == "bellows"
	if opts.Tripod != nil {
		tripod = *opts.Tripod
	}

	pal := mcamPresetPalette(preset)

	parseColor := func(raw, def, label string) ([3]float64, error) {
		c := strings.TrimSpace(raw)
		if c == "" {
			c = def
		}
		rgb, err := mcamParseHexRGBLinear(c)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	bodyColor, err := parseColor(opts.BodyColor, pal.bodyHex, "body-color")
	if err != nil {
		return mcamNormalizedOpts{}, err
	}
	leatherColor, err := parseColor(opts.LeatherColor, pal.leatherHex, "leather-color")
	if err != nil {
		return mcamNormalizedOpts{}, err
	}
	chromeColor, err := parseColor(opts.ChromeColor, pal.chromeHex, "chrome-color")
	if err != nil {
		return mcamNormalizedOpts{}, err
	}
	glassColor, err := parseColor(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mcamNormalizedOpts{}, err
	}
	ledColor, err := parseColor(opts.LEDColor, pal.ledHex, "led-color")
	if err != nil {
		return mcamNormalizedOpts{}, err
	}

	return mcamNormalizedOpts{
		preset:       preset,
		scale:        opts.Scale,
		lensLength:   opts.LensLength,
		lensRadius:   opts.LensRadius,
		tripod:       tripod,
		tiltAngle:    opts.TiltAngle,
		segments:     opts.Segments,
		seed:         opts.Seed,
		bodyColor:    bodyColor,
		leatherColor: leatherColor,
		chromeColor:  chromeColor,
		glassColor:   glassColor,
		ledColor:     ledColor,
		palette:      pal,
	}, nil
}

type mcamParts struct {
	body    *mcamSubmesh
	leather *mcamSubmesh
	chrome  *mcamSubmesh
	glass   *mcamSubmesh
	led     *mcamSubmesh
}

func mcamNewParts() *mcamParts {
	return &mcamParts{
		body:    &mcamSubmesh{},
		leather: &mcamSubmesh{},
		chrome:  &mcamSubmesh{},
		glass:   &mcamSubmesh{},
		led:     &mcamSubmesh{},
	}
}

func (p *mcamParts) All() []*mcamSubmesh {
	return []*mcamSubmesh{p.body, p.leather, p.chrome, p.glass, p.led}
}

func (p *mcamParts) mergeFrom(src *mcamParts) {
	p.body.InternalAppendFrom(src.body)
	p.leather.InternalAppendFrom(src.leather)
	p.chrome.InternalAppendFrom(src.chrome)
	p.glass.InternalAppendFrom(src.glass)
	p.led.InternalAppendFrom(src.led)
}

func (p *mcamParts) RotateX(pivot mcamVec3, pitchRad float64) {
	if math.Abs(pitchRad) < 1e-9 {
		return
	}
	for _, sm := range p.All() {
		sm.RotateX(pivot, pitchRad)
	}
}

func (p *mcamParts) Translate(dx, dy, dz float64) {
	for _, sm := range p.All() {
		sm.Translate(dx, dy, dz)
	}
}

func (p *mcamParts) ScaleUniform(s float64) {
	if math.Abs(s-1.0) < 1e-12 {
		return
	}
	for _, sm := range p.All() {
		sm.ScaleUniform(s)
	}
}

func (p *mcamParts) Bounds() ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	any := false
	for _, sm := range p.All() {
		for _, v := range sm.positions {
			any = true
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
	if !any {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

// BuildCamera constructs a deterministic procedural camera prop model.
func BuildCamera(opts MeshCameraOptions) (*scenemodel.Built, MeshCameraReport, error) {
	cfg, err := mcamNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCameraReport{}, err
	}

	rng := mcamNewRNG(cfg.seed)
	out := mcamNewParts()

	switch cfg.preset {
	case "slr":
		mcamBuildSLR(cfg, rng, out)
	case "cinema":
		mcamBuildCinema(cfg, rng, out)
	case "cctv":
		mcamBuildCCTV(cfg, rng, out)
	case "bellows":
		mcamBuildBellows(cfg, rng, out)
	case "rig":
		mcamBuildRig(cfg, rng, out)
	}

	// Ground standing presets at Y = 0; align wall-mounted CCTV backplate flush at Z = 0.
	if bMin, _, ok := out.Bounds(); ok {
		if cfg.preset == "cctv" && !cfg.tripod {
			out.Translate(0, 0, -bMin[2])
		} else {
			out.Translate(0, -bMin[1], 0)
		}
	}

	out.ScaleUniform(cfg.scale)

	pal := cfg.palette
	matDefs := []struct {
		name string
		sm   *mcamSubmesh
		mat  scenemodel.Material
	}{
		{
			name: "camera_body",
			sm:   out.body,
			mat: scenemodel.Material{
				Name:        "camera_body",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.bodyColor[0]),
					Y: float32(cfg.bodyColor[1]),
					Z: float32(cfg.bodyColor[2]),
					W: 1.0,
				},
				Roughness: pal.bodyRough,
				Metallic:  pal.bodyMetal,
			},
		},
		{
			name: "camera_leather",
			sm:   out.leather,
			mat: scenemodel.Material{
				Name: "camera_leather",
				BaseColor: math3d.Vec4{
					X: float32(cfg.leatherColor[0]),
					Y: float32(cfg.leatherColor[1]),
					Z: float32(cfg.leatherColor[2]),
					W: 1.0,
				},
				Roughness: pal.leathRough,
				Metallic:  pal.leathMetal,
			},
		},
		{
			name: "camera_chrome",
			sm:   out.chrome,
			mat: scenemodel.Material{
				Name: "camera_chrome",
				BaseColor: math3d.Vec4{
					X: float32(cfg.chromeColor[0]),
					Y: float32(cfg.chromeColor[1]),
					Z: float32(cfg.chromeColor[2]),
					W: 1.0,
				},
				Roughness: pal.chrRough,
				Metallic:  pal.chrMetal,
			},
		},
		{
			name: "camera_glass",
			sm:   out.glass,
			mat: scenemodel.Material{
				Name: "camera_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 1.0,
				},
				Roughness: 0.06,
				Metallic:  0.18,
			},
		},
		{
			name: "camera_led",
			sm:   out.led,
			mat: scenemodel.Material{
				Name: "camera_led",
				BaseColor: math3d.Vec4{
					X: float32(cfg.ledColor[0]),
					Y: float32(cfg.ledColor[1]),
					Z: float32(cfg.ledColor[2]),
					W: 1.0,
				},
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.ledColor[0]) * pal.emissive,
					Y: float32(cfg.ledColor[1]) * pal.emissive,
					Z: float32(cfg.ledColor[2]) * pal.emissive,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	hasEmissive := false
	for _, md := range matDefs {
		if len(md.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sm.positions,
				Normals:   md.sm.normals,
				UVs:       md.sm.uvs,
				Indices:   authorwinding.FaceOutward(md.sm.positions, md.sm.normals, md.sm.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
		matNames = append(matNames, md.name)
		if md.mat.Emissive.X > 0 || md.mat.Emissive.Y > 0 || md.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("camera")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCameraReport{}, fmt.Errorf("gen mesh camera: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"camera": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "camera",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax, _ := out.Bounds()

	rep := MeshCameraReport{
		Preset:      cfg.preset,
		Scale:       cfg.scale,
		LensLength:  cfg.lensLength,
		LensRadius:  cfg.lensRadius,
		Tripod:      cfg.tripod,
		TiltAngle:   cfg.tiltAngle,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   mcamCleanVec3(bMin),
		BoundsMax:   mcamCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCameraGLB generates a procedural camera prop and writes it atomically to outPath.
func WriteMeshCameraGLB(outPath string, opts MeshCameraOptions) (MeshCameraReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCameraReport{}, errors.New("gen mesh camera: output path is required")
	}

	built, rep, err := BuildCamera(opts)
	if err != nil {
		return MeshCameraReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCameraReport{}, fmt.Errorf("gen mesh camera: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCameraReport{}, fmt.Errorf("gen mesh camera: mkdir: %w", err)
	}
	if err := mcamWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCameraReport{}, fmt.Errorf("gen mesh camera: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset Builders
// -----------------------------------------------------------------------------

// mcamBuildSLR builds a 1970s brushed-silver and black-leatherette 35mm SLR camera.
func mcamBuildSLR(cfg mcamNormalizedOpts, rng *mcamRNG, out *mcamParts) {
	segs := cfg.segments
	head := mcamNewParts()

	bodyW := 0.142 * (1.0 + (rng.Float64()-0.5)*0.02)
	bodyH := 0.086
	bodyD := 0.038
	basePlateH := 0.010
	topPlateH := 0.018
	midH := bodyH - basePlateH - topPlateH
	midCenterY := basePlateH + midH*0.5

	// Brushed-chrome bottom baseplate & top deck.
	mcamAddBeveledBox(head.chrome, mcamVec3{0, basePlateH * 0.5, 0}, mcamVec3{bodyW, basePlateH, bodyD}, 0.004)
	mcamAddBeveledBox(head.chrome, mcamVec3{0, bodyH - topPlateH*0.5, 0}, mcamVec3{bodyW, topPlateH, bodyD}, 0.004)

	// Black-leatherette wrapped chassis midsection & subtle front grip contour.
	mcamAddBeveledBox(head.leather, mcamVec3{0, midCenterY, 0}, mcamVec3{bodyW * 0.99, midH + 0.001, bodyD * 0.99}, 0.0045)
	mcamAddBox(head.body, mcamVec3{0, midCenterY, -bodyD*0.5 - 0.001}, mcamVec3{bodyW * 0.84, midH * 0.86, 0.003})
	// Subtle ergonomic front grip ridge on camera-right (-X when viewed from front).
	mcamAddCylinderOriented(head.leather,
		mcamVec3{-bodyW * 0.40, basePlateH + 0.004, bodyD * 0.45},
		mcamVec3{-bodyW * 0.40, bodyH - topPlateH - 0.004, bodyD * 0.45},
		0.007, 0.007, 10, 0, false, true, true)

	// Classic angled pentaprism viewfinder hump centered on top deck.
	prismBaseY := bodyH
	prismH := 0.028
	mcamAddFrustumBox(head.chrome,
		mcamVec3{0, prismBaseY, 0.001}, mcamVec3{0, prismBaseY + prismH*0.72, 0.003},
		0.056, bodyD*0.92, 0.044, bodyD*0.74)
	mcamAddFrustumBox(head.chrome,
		mcamVec3{0, prismBaseY + prismH*0.72, 0.003}, mcamVec3{0, prismBaseY + prismH, 0.004},
		0.044, bodyD*0.74, 0.022, bodyD*0.56)
	// Front pentaprism nameplate bezel.
	mcamAddBox(head.body, mcamVec3{0, prismBaseY + prismH*0.42, bodyD*0.46 + 0.001}, mcamVec3{0.036, 0.011, 0.003})

	// Hot-shoe accessory mount on top of pentaprism.
	shoeY := prismBaseY + prismH
	mcamAddBox(head.chrome, mcamVec3{0, shoeY + 0.002, 0.003}, mcamVec3{0.019, 0.003, 0.019})
	mcamAddBox(head.chrome, mcamVec3{-0.008, shoeY + 0.0045, 0.003}, mcamVec3{0.003, 0.003, 0.019})
	mcamAddBox(head.chrome, mcamVec3{0.008, shoeY + 0.0045, 0.003}, mcamVec3{0.003, 0.003, 0.019})
	mcamAddBox(head.body, mcamVec3{0, shoeY + 0.0035, 0.003}, mcamVec3{0.011, 0.0015, 0.014})

	// Rear viewfinder eyepiece frame & glass.
	eyepieceY := bodyH + 0.010
	mcamAddBox(head.body, mcamVec3{0, eyepieceY, -bodyD*0.5 - 0.004}, mcamVec3{0.022, 0.016, 0.007})
	mcamAddBox(head.glass, mcamVec3{0, eyepieceY, -bodyD*0.5 - 0.0075}, mcamVec3{0.015, 0.010, 0.002})

	// Top controls (camera-right is -X, camera-left is +X when lens faces +Z).
	// Knurled shutter-speed dial.
	dialRot := rng.Float64() * math.Pi * 2.0
	mcamAddKnurledRing(head.chrome, mcamVec3{-0.035, bodyH, 0.002}, mcamVec3{-0.035, bodyH + 0.009, 0.002}, 0.011, 0.0008, 16, 16)
	mcamAddCylinderOriented(head.body, mcamVec3{-0.035, bodyH + 0.0085, 0.002}, mcamVec3{-0.035, bodyH + 0.010, 0.002}, 0.009, 0.009, 14, dialRot, false, false, true)

	// Shutter release button & collar.
	mcamAddCylinderOriented(head.chrome, mcamVec3{-0.056, bodyH, 0.008}, mcamVec3{-0.056, bodyH + 0.008, 0.008}, 0.0065, 0.0055, 12, 0, false, false, true)
	mcamAddCylinderOriented(head.chrome, mcamVec3{-0.056, bodyH + 0.008, 0.008}, mcamVec3{-0.056, bodyH + 0.013, 0.008}, 0.0042, 0.0042, 12, 0, false, false, true)

	// Film-advance lever (pivot hub + angled chrome arm + black plastic thumb tip).
	leverPivot := mcamVec3{-0.052, bodyH + 0.006, -0.005}
	mcamAddCylinderOriented(head.chrome, mcamVec3{-0.052, bodyH, -0.005}, mcamVec3{-0.052, bodyH + 0.009, -0.005}, 0.0075, 0.0075, 12, 0, false, false, true)
	leverMid := mcamVec3{-0.072, bodyH + 0.0065, -0.014}
	leverTip := mcamVec3{-0.068, bodyH + 0.0065, -0.025}
	mcamAddCylinderOriented(head.chrome, leverPivot, leverMid, 0.0028, 0.0026, 8, 0, false, true, true)
	mcamAddCylinderOriented(head.leather, leverMid, leverTip, 0.0038, 0.0032, 8, 0, false, true, true)

	// Film-rewind knob & folding crank on +X side.
	mcamAddCylinderOriented(head.chrome, mcamVec3{0.050, bodyH, 0.0}, mcamVec3{0.050, bodyH + 0.012, 0.0}, 0.0115, 0.0115, 16, 0, false, false, true)
	mcamAddBox(head.chrome, mcamVec3{0.054, bodyH + 0.0135, 0.0}, mcamVec3{0.016, 0.003, 0.0045})
	mcamAddCylinderOriented(head.chrome, mcamVec3{0.061, bodyH + 0.0135, 0.0}, mcamVec3{0.061, bodyH + 0.019, 0.0}, 0.0025, 0.0025, 8, 0, false, false, true)

	// Strap lugs on left and right sides.
	for _, sign := range []float64{-1, 1} {
		mcamAddTorusOriented(head.chrome, mcamVec3{sign * (bodyW*0.5 + 0.003), bodyH - 0.018, 0}, mcamVec3{0, 0, 1}, 0.0045, 0.0013, 10, 6)
	}

	// Self-timer lever and glowing red meter/self-timer indicator LED on front.
	mcamAddCylinderOriented(head.chrome, mcamVec3{0.044, midCenterY - 0.002, bodyD*0.5 + 0.002}, mcamVec3{0.044, midCenterY - 0.018, bodyD*0.5 + 0.004}, 0.0025, 0.002, 8, 0, false, true, true)
	mcamAddCylinderOriented(head.led, mcamVec3{-0.044, bodyH - topPlateH - 0.009, bodyD * 0.49}, mcamVec3{-0.044, bodyH - topPlateH - 0.009, bodyD*0.5 + 0.0035}, 0.0028, 0.0024, 10, 0, false, false, true)

	// Stepped cylindrical telephoto lens barrel along +Z.
	lensCenterY := midCenterY + 0.002
	lensBaseZ := bodyD * 0.5
	lensR := 0.031 * cfg.lensRadius
	lensL := 0.088 * cfg.lensLength

	z0 := lensBaseZ
	z1 := z0 + 0.009
	z2 := z0 + lensL*0.26
	z3 := z0 + lensL*0.68
	z4 := z0 + lensL*0.86
	z5 := z0 + lensL

	// Bayonet mount flange (chrome).
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, lensCenterY, z0 - 0.002}, mcamVec3{0, lensCenterY, z1}, lensR*1.04, lensR*1.02, segs, 0, false, true, true)
	// Aperture ring (matte black).
	mcamAddCylinderOriented(head.body, mcamVec3{0, lensCenterY, z1}, mcamVec3{0, lensCenterY, z2}, lensR*0.97, lensR*0.97, segs, 0, false, false, true)
	// Knurled rubber focus ring (leatherette/rubber).
	mcamAddKnurledRing(head.leather, mcamVec3{0, lensCenterY, z2}, mcamVec3{0, lensCenterY, z3}, lensR*1.01, lensR*0.035, 28, segs)
	// Chrome trim ring.
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, lensCenterY, z3}, mcamVec3{0, lensCenterY, z3 + 0.004}, lensR*0.98, lensR*0.98, segs, 0, false, true, true)
	// Front barrel + filter thread lip.
	mcamAddCylinderOriented(head.body, mcamVec3{0, lensCenterY, z3 + 0.004}, mcamVec3{0, lensCenterY, z4}, lensR*0.96, lensR*0.99, segs, 0, false, false, true)
	mcamAddCylinderOriented(head.body, mcamVec3{0, lensCenterY, z4}, mcamVec3{0, lensCenterY, z5}, lensR*1.00, lensR*1.00, segs, 0, false, false, false)
	// Inner lens barrel lip ring.
	mcamAddTorusOriented(head.body, mcamVec3{0, lensCenterY, z5}, mcamVec3{0, 0, 1}, lensR*0.93, lensR*0.07, segs, 8)
	// Concave reflective multi-coated glass front element.
	mcamAddConcaveLens(head.glass, mcamVec3{0, lensCenterY, z5 - lensR*0.16}, mcamVec3{0, 0, 1}, lensR*0.86, lensR*0.14, segs, 5)

	pivot := mcamVec3{0, 0, 0}
	head.RotateX(pivot, -cfg.tiltAngle*math.Pi/180.0)

	if cfg.tripod {
		tripodH := 1.10
		mcamAddTripod(out.body, out.leather, out.chrome, tripodH, 0.38, 0.011, false, segs)
		head.Translate(0, tripodH, 0)
	}
	out.mergeFrom(head)
}

// mcamBuildCinema builds a classic Hollywood 35mm twin-reel studio motion-picture camera.
func mcamBuildCinema(cfg mcamNormalizedOpts, rng *mcamRNG, out *mcamParts) {
	segs := cfg.segments
	head := mcamNewParts()

	bodyW := 0.165
	bodyH := 0.185
	bodyD := 0.255
	bodyY := bodyH * 0.5

	// Heavy cast-aluminum camera chassis with beveled corners.
	mcamAddBeveledBox(head.body, mcamVec3{0, bodyY, 0}, mcamVec3{bodyW, bodyH, bodyD}, 0.012)
	// Side film-gate access door panel & chrome latch.
	mcamAddBox(head.leather, mcamVec3{bodyW*0.5 + 0.002, bodyY, -0.01}, mcamVec3{0.006, bodyH * 0.72, bodyD * 0.68})
	mcamAddCylinderOriented(head.chrome, mcamVec3{bodyW*0.5 + 0.005, bodyY, 0.035}, mcamVec3{bodyW*0.5 + 0.014, bodyY, 0.035}, 0.012, 0.010, 12, 0, false, false, true)
	// Rear motor housing & counter dial.
	mcamAddCylinderOriented(head.body, mcamVec3{0, bodyY - 0.01, -bodyD * 0.5}, mcamVec3{0, bodyY - 0.01, -bodyD*0.5 - 0.055}, 0.048, 0.042, segs, 0, false, false, true)
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, bodyY - 0.01, -bodyD*0.5 - 0.055}, mcamVec3{0, bodyY - 0.01, -bodyD*0.5 - 0.062}, 0.036, 0.032, segs, 0, false, false, true)

	// Top magazine throat neck & twin circular 35mm film-magazine reels ("Mickey Mouse ears").
	mcamAddBox(head.body, mcamVec3{0, bodyH + 0.020, -0.02}, mcamVec3{0.092, 0.045, 0.125})
	reelR := 0.118 * (1.0 + (rng.Float64()-0.5)*0.03)
	reelW := 0.052
	reelY := bodyH + 0.115
	for _, zOff := range []float64{-0.105, 0.075} {
		// Outer film can cylinder along X axis.
		mcamAddCylinderOriented(head.body, mcamVec3{-reelW * 0.5, reelY, zOff}, mcamVec3{reelW * 0.5, reelY, zOff}, reelR, reelR, segs, 0, false, true, true)
		// Chrome rim bands on both sides of the film can.
		mcamAddTorusOriented(head.chrome, mcamVec3{-reelW * 0.48, reelY, zOff}, mcamVec3{1, 0, 0}, reelR*0.92, 0.0045, segs, 6)
		mcamAddTorusOriented(head.chrome, mcamVec3{reelW * 0.48, reelY, zOff}, mcamVec3{1, 0, 0}, reelR*0.92, 0.0045, segs, 6)
		// Central locking hub & spindle knob.
		mcamAddCylinderOriented(head.chrome, mcamVec3{-reelW*0.5 - 0.008, reelY, zOff}, mcamVec3{reelW*0.5 + 0.008, reelY, zOff}, 0.024, 0.024, 14, 0, false, true, true)
		// Support throat strut connecting magazine to camera body.
		mcamAddCylinderOriented(head.body, mcamVec3{0, bodyH + 0.02, zOff * 0.55}, mcamVec3{0, reelY - reelR*0.45, zOff * 0.92}, 0.024, 0.026, 12, 0, false, true, true)
	}

	// Front circular rotating lens turret plate (chrome).
	turretZ := bodyD * 0.5
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, bodyY, turretZ}, mcamVec3{0, bodyY, turretZ + 0.014}, 0.068, 0.068, segs, 0, false, false, true)

	// Primary cinema prime lens barrel (scaled by lensLength/lensRadius).
	lensR := 0.036 * cfg.lensRadius
	lensL := 0.110 * cfg.lensLength
	lensY := bodyY + 0.008
	z0 := turretZ + 0.012
	z1 := z0 + lensL*0.35
	z2 := z0 + lensL*0.72
	z3 := z0 + lensL

	mcamAddCylinderOriented(head.body, mcamVec3{0, lensY, z0}, mcamVec3{0, lensY, z1}, lensR*0.94, lensR*0.94, segs, 0, false, false, true)
	mcamAddKnurledRing(head.leather, mcamVec3{0, lensY, z1}, mcamVec3{0, lensY, z2}, lensR*1.04, lensR*0.04, 24, segs)
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, lensY, z2}, mcamVec3{0, lensY, z3}, lensR*0.98, lensR*1.02, segs, 0, false, false, false)
	mcamAddConcaveLens(head.glass, mcamVec3{0, lensY, z3 - lensR*0.14}, mcamVec3{0, 0, 1}, lensR*0.88, lensR*0.12, segs, 5)

	// Two secondary short turret lenses below.
	for _, xOff := range []float64{-0.034, 0.034} {
		sy := bodyY - 0.034
		mcamAddCylinderOriented(head.body, mcamVec3{xOff, sy, turretZ + 0.012}, mcamVec3{xOff, sy, turretZ + 0.042}, 0.016, 0.015, 14, 0, false, false, true)
		mcamAddConcaveLens(head.glass, mcamVec3{xOff, sy, turretZ + 0.040}, mcamVec3{0, 0, 1}, 0.012, 0.003, 12, 3)
	}

	// Rectangular matte-box lens hood mounted on twin chrome support rods.
	rodY := bodyY - 0.072
	matteZ0 := z3 - 0.010
	matteZ1 := matteZ0 + 0.078
	for _, xOff := range []float64{-0.042, 0.042} {
		mcamAddCylinderOriented(head.chrome, mcamVec3{xOff, rodY, turretZ - 0.02}, mcamVec3{xOff, rodY, matteZ0 + 0.02}, 0.0055, 0.0055, 10, 0, false, true, true)
	}
	mcamAddBox(head.chrome, mcamVec3{0, rodY, matteZ0 + 0.01}, mcamVec3{0.098, 0.018, 0.020})
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, rodY + 0.008, matteZ0 + 0.01}, mcamVec3{0, lensY - lensR*1.1, matteZ0 + 0.01}, 0.007, 0.007, 8, 0, false, true, true)
	// Matte-box hollow flared hood (4 tapered walls).
	mbW0, mbH0 := lensR*2.5, lensR*2.1
	mbW1, mbH1 := lensR*4.2, lensR*3.2
	mcamAddHollowMatteBox(head.body, mcamVec3{0, lensY, matteZ0}, matteZ1-matteZ0, mbW0, mbH0, mbW1, mbH1, 0.006)
	// Top hinged eyebrow flag.
	mcamAddBox(head.body, mcamVec3{0, lensY + mbH1*0.5 + 0.012, matteZ1 + 0.022}, mcamVec3{mbW1 * 1.02, 0.005, 0.052})

	// Side optical viewfinder tube on -X side with rubber eyecup & optical glass.
	vfX := -bodyW*0.5 - 0.036
	vfY := bodyY + 0.024
	mcamAddCylinderOriented(head.chrome, mcamVec3{-bodyW * 0.5, vfY, 0.02}, mcamVec3{vfX, vfY, 0.02}, 0.010, 0.010, 10, 0, false, true, true)
	mcamAddCylinderOriented(head.chrome, mcamVec3{-bodyW * 0.5, vfY, -0.08}, mcamVec3{vfX, vfY, -0.08}, 0.008, 0.008, 10, 0, false, true, true)
	mcamAddCylinderOriented(head.body, mcamVec3{vfX, vfY, -0.155}, mcamVec3{vfX, vfY, 0.085}, 0.018, 0.022, 16, 0, false, true, true)
	mcamAddCylinderOriented(head.leather, mcamVec3{vfX, vfY, -0.185}, mcamVec3{vfX, vfY, -0.155}, 0.026, 0.018, 16, 0, false, false, true)
	mcamAddConcaveLens(head.glass, mcamVec3{vfX, vfY, 0.084}, mcamVec3{0, 0, 1}, 0.018, 0.004, 14, 3)

	// Side hand crank on +X side.
	crankX := bodyW * 0.5
	mcamAddCylinderOriented(head.chrome, mcamVec3{crankX, bodyY - 0.02, -0.04}, mcamVec3{crankX + 0.032, bodyY - 0.02, -0.04}, 0.007, 0.007, 10, 0, false, true, true)
	mcamAddCylinderOriented(head.chrome, mcamVec3{crankX + 0.030, bodyY - 0.02, -0.04}, mcamVec3{crankX + 0.030, bodyY - 0.085, -0.04}, 0.005, 0.005, 8, 0, false, true, true)
	mcamAddCylinderOriented(head.leather, mcamVec3{crankX + 0.030, bodyY - 0.085, -0.04}, mcamVec3{crankX + 0.078, bodyY - 0.085, -0.04}, 0.009, 0.008, 10, 0, false, true, true)

	// Glowing red tally recording light on top front brow.
	mcamAddCylinderOriented(head.chrome, mcamVec3{0.052, bodyH, bodyD*0.5 - 0.025}, mcamVec3{0.052, bodyH + 0.010, bodyD*0.5 - 0.025}, 0.010, 0.009, 12, 0, false, false, true)
	mcamAddCylinderOriented(head.led, mcamVec3{0.052, bodyH + 0.010, bodyD*0.5 - 0.025}, mcamVec3{0.052, bodyH + 0.022, bodyD*0.5 - 0.025}, 0.0085, 0.007, 12, 0, false, false, true)

	// Apply camera head pitch.
	head.RotateX(mcamVec3{0, 0, 0}, -cfg.tiltAngle*math.Pi/180.0)

	if cfg.tripod {
		tripodH := 1.24
		mcamAddTripod(out.body, out.leather, out.chrome, tripodH, 0.46, 0.015, false, segs)
		head.Translate(0, tripodH, 0)
	}
	out.mergeFrom(head)
}

// mcamBuildCCTV builds a wall-mounted articulated security surveillance camera with visor, armored cable, and IR LED ring.
func mcamBuildCCTV(cfg mcamNormalizedOpts, rng *mcamRNG, out *mcamParts) {
	segs := cfg.segments
	head := mcamNewParts()

	bodyW := 0.118
	bodyH := 0.098
	bodyD := 0.235

	// Weatherproof aluminum camera housing centered around local origin (head pivot at (0, -bodyH*0.55, -0.02)).
	mcamAddBeveledBox(head.body, mcamVec3{0, 0, 0}, mcamVec3{bodyW, bodyH, bodyD}, 0.010)

	// Overhanging weather visor hood (top + angled side shields extending past front lens).
	visorZ0 := -bodyD*0.5 - 0.008
	visorZ1 := bodyD*0.5 + 0.072
	visorLen := visorZ1 - visorZ0
	visorMidZ := 0.5 * (visorZ0 + visorZ1)
	mcamAddBox(head.body, mcamVec3{0, bodyH*0.5 + 0.009, visorMidZ}, mcamVec3{bodyW + 0.022, 0.009, visorLen})
	for _, sign := range []float64{-1, 1} {
		mcamAddBox(head.body, mcamVec3{sign * (bodyW*0.5 + 0.007), bodyH*0.26 + 0.008, visorMidZ}, mcamVec3{0.008, bodyH * 0.52, visorLen})
		// Visor mounting bolts.
		mcamAddCylinderOriented(head.chrome,
			mcamVec3{sign * (bodyW*0.5 + 0.011), bodyH * 0.30, -0.03},
			mcamVec3{sign * (bodyW*0.5 + 0.017), bodyH * 0.30, -0.03},
			0.005, 0.005, 6, 0, true, false, true)
	}

	// Recessed dark front optical faceplate.
	frontZ := bodyD * 0.5
	mcamAddBox(head.leather, mcamVec3{0, 0, frontZ + 0.002}, mcamVec3{bodyW * 0.84, bodyH * 0.80, 0.006})

	// Central optical lens barrel + concave glass front element.
	lensR := 0.024 * cfg.lensRadius
	lensL := 0.036 * cfg.lensLength
	mcamAddCylinderOriented(head.body, mcamVec3{0, 0, frontZ + 0.003}, mcamVec3{0, 0, frontZ + 0.003 + lensL}, lensR, lensR*0.95, segs, 0, false, false, false)
	mcamAddTorusOriented(head.chrome, mcamVec3{0, 0, frontZ + 0.003 + lensL}, mcamVec3{0, 0, 1}, lensR*0.90, lensR*0.09, segs, 8)
	mcamAddConcaveLens(head.glass, mcamVec3{0, 0, frontZ + 0.003 + lensL - lensR*0.18}, mcamVec3{0, 0, 1}, lensR*0.84, lensR*0.14, segs, 5)

	// Glowing red IR LED ring encircling the optical lens + status LED.
	irRingR := lensR*1.28 + 0.006
	irCount := 12
	irOffset := rng.Float64() * math.Pi / float64(irCount)
	for i := 0; i < irCount; i++ {
		a := irOffset + 2.0*math.Pi*float64(i)/float64(irCount)
		lx := irRingR * math.Cos(a)
		ly := irRingR * math.Sin(a)
		if math.Abs(lx) < bodyW*0.40 && math.Abs(ly) < bodyH*0.36 {
			mcamAddCylinderOriented(head.led,
				mcamVec3{lx, ly, frontZ + 0.004},
				mcamVec3{lx, ly, frontZ + 0.011},
				0.0034, 0.0028, 8, 0, false, false, true)
		}
	}
	// Bright status LED at upper right corner of faceplate.
	mcamAddCylinderOriented(head.led,
		mcamVec3{bodyW * 0.32, bodyH * 0.28, frontZ + 0.004},
		mcamVec3{bodyW * 0.32, bodyH * 0.28, frontZ + 0.012},
		0.0042, 0.0036, 10, 0, false, false, true)

	// Rear cable gland nut.
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, -0.012, -bodyD * 0.5}, mcamVec3{0, -0.012, -bodyD*0.5 - 0.020}, 0.012, 0.010, 6, 0, true, false, true)

	// Bottom swivel knuckle block.
	pivot := mcamVec3{0, -bodyH*0.5 - 0.022, -0.020}
	mcamAddBox(head.chrome, mcamVec3{0, -bodyH*0.5 - 0.008, -0.020}, mcamVec3{0.038, 0.018, 0.044})

	// Apply surveillance pitch (natural -18° downward angle when wall-mounted + user tiltAngle).
	basePitch := -18.0
	if cfg.tripod {
		basePitch = 0.0
	}
	pitchRad := -(basePitch + cfg.tiltAngle) * math.Pi / 180.0
	head.RotateX(pivot, pitchRad)

	if cfg.tripod {
		tripodH := 1.35
		mcamAddTripod(out.body, out.leather, out.chrome, tripodH, 0.40, 0.013, false, segs)
		head.Translate(0, tripodH-pivot.y, 0)
		out.mergeFrom(head)
		return
	}

	// Wall-mounted articulated bracket arm & backplate at Z = 0.
	armLen := 0.22
	wallZ := -armLen
	headShiftZ := -wallZ // shift head forward so wall plate sits at Z = 0
	head.Translate(0, 0, headShiftZ)
	pivW := mcamVec3{pivot.x, pivot.y, pivot.z + headShiftZ}

	// Wall backplate (flush at Z = 0) with 4 hex corner bolts.
	plateW, plateH, plateT := 0.125, 0.145, 0.014
	plateY := pivW.y - 0.035
	mcamAddBeveledBox(out.chrome, mcamVec3{0, plateY, plateT * 0.5}, mcamVec3{plateW, plateH, plateT}, 0.005)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			bx := sx * (plateW*0.5 - 0.018)
			by := plateY + sy*(plateH*0.5-0.018)
			mcamAddCylinderOriented(out.chrome, mcamVec3{bx, by, plateT}, mcamVec3{bx, by, plateT + 0.009}, 0.0065, 0.0065, 6, 0, true, false, true)
		}
	}

	// Articulated boom arm from wall plate to swivel knuckle.
	armElbow := mcamVec3{0, pivW.y - 0.035, pivW.z * 0.88}
	mcamAddCylinderOriented(out.chrome, mcamVec3{0, plateY, plateT}, armElbow, 0.018, 0.015, 14, 0, false, false, true)
	mcamAddCylinderOriented(out.chrome, armElbow, pivW, 0.015, 0.014, 14, 0, false, true, true)
	// Swivel knuckle locking cylinder along X.
	mcamAddCylinderOriented(out.chrome, mcamVec3{-0.024, pivW.y, pivW.z}, mcamVec3{0.024, pivW.y, pivW.z}, 0.016, 0.016, 14, 0, false, true, true)

	// Curved armored cable looping from rear of housing to wall plate.
	cableStart := mcamVec3{0, -0.012, -bodyD*0.5 - 0.016 + headShiftZ}
	cablePts := []mcamVec3{
		cableStart,
		{0, cableStart.y - 0.035, cableStart.z - 0.028},
		{0, plateY - 0.055, (cableStart.z + plateT) * 0.52},
		{0, plateY - 0.048, plateT + 0.025},
		{0, plateY - 0.030, plateT},
	}
	mcamAddTubeArc(out.leather, cablePts, 0.0075, 10)

	out.mergeFrom(head)
}

// mcamBuildBellows builds an antique Victorian mahogany-and-brass accordion-pleated bellows field camera.
func mcamBuildBellows(cfg mcamNormalizedOpts, rng *mcamRNG, out *mcamParts) {
	segs := cfg.segments
	head := mcamNewParts()

	bedW := 0.225
	bedH := 0.022
	bedD := 0.340

	// Mahogany folding baseboard bed.
	mcamAddBeveledBox(head.body, mcamVec3{0, bedH * 0.5, 0}, mcamVec3{bedW, bedH, bedD}, 0.004)
	// Brass bed track rails running along Z.
	for _, sx := range []float64{-1, 1} {
		rx := sx * (bedW*0.5 - 0.022)
		mcamAddBox(head.chrome, mcamVec3{rx, bedH + 0.004, 0.01}, mcamVec3{0.010, 0.008, bedD * 0.88})
		// Brass corner plates on baseboard.
		for _, sz := range []float64{-1, 1} {
			mcamAddBox(head.chrome, mcamVec3{sx * (bedW*0.5 - 0.012), bedH * 0.5, sz * (bedD*0.5 - 0.012)}, mcamVec3{0.028, bedH + 0.002, 0.028})
		}
	}
	// Front brass rack-and-pinion focus shaft & twin knurled brass focus knobs.
	knobZ := bedD*0.5 - 0.035
	mcamAddCylinderOriented(head.chrome, mcamVec3{-bedW*0.5 - 0.028, bedH * 0.5, knobZ}, mcamVec3{bedW*0.5 + 0.028, bedH * 0.5, knobZ}, 0.0045, 0.0045, 10, 0, false, true, true)
	for _, sx := range []float64{-1, 1} {
		mcamAddKnurledRing(head.chrome,
			mcamVec3{sx * (bedW*0.5 + 0.016), bedH * 0.5, knobZ},
			mcamVec3{sx * (bedW*0.5 + 0.032), bedH * 0.5, knobZ},
			0.017, 0.0014, 18, 18)
	}

	// Rear mahogany wooden film-plate standard frame.
	rearW, rearH, rearT := 0.215, 0.225, 0.036
	rearZ := -bedD*0.5 + 0.045
	rearCenterY := bedH + rearH*0.5
	mcamAddBeveledBox(head.body, mcamVec3{0, rearCenterY, rearZ}, mcamVec3{rearW, rearH, rearT}, 0.005)
	// Rear brass corner reinforcements & top carrying handle.
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			mcamAddBox(head.chrome,
				mcamVec3{sx * (rearW*0.5 - 0.010), rearCenterY + sy*(rearH*0.5-0.010), rearZ},
				mcamVec3{0.024, 0.024, rearT + 0.003})
		}
	}
	// Ground-glass viewing screen on rear face.
	mcamAddBox(head.glass, mcamVec3{0, rearCenterY, rearZ - rearT*0.5 - 0.001}, mcamVec3{rearW * 0.72, rearH * 0.72, 0.003})
	// Leather carrying handle on top of rear standard.
	mcamAddBox(head.leather, mcamVec3{0, bedH + rearH + 0.012, rearZ}, mcamVec3{0.095, 0.007, 0.020})
	for _, sx := range []float64{-1, 1} {
		mcamAddCylinderOriented(head.chrome, mcamVec3{sx * 0.048, bedH + rearH, rearZ}, mcamVec3{sx * 0.048, bedH + rearH + 0.014, rearZ}, 0.005, 0.005, 8, 0, false, false, true)
	}

	// Front mahogany lens standard supported by twin brass vertical struts.
	frontW, frontH, frontT := 0.128, 0.138, 0.022
	frontZ := bedD*0.5 - 0.068
	frontCenterY := rearCenterY - 0.006
	mcamAddBeveledBox(head.body, mcamVec3{0, frontCenterY, frontZ}, mcamVec3{frontW, frontH, frontT}, 0.004)
	for _, sx := range []float64{-1, 1} {
		strutX := sx * (frontW*0.5 + 0.012)
		mcamAddBox(head.chrome, mcamVec3{strutX, bedH + (frontCenterY-bedH)*0.65, frontZ}, mcamVec3{0.012, frontH * 1.18, 0.016})
		// Brass thumbscrews locking front standard tilt.
		mcamAddKnurledRing(head.chrome,
			mcamVec3{strutX + sx*0.006, frontCenterY, frontZ},
			mcamVec3{strutX + sx*0.018, frontCenterY, frontZ},
			0.011, 0.001, 14, 14)
	}

	// Accordion-pleated tapered cloth bellows between rear standard and front standard.
	bellowsZ0 := rearZ + rearT*0.5
	bellowsZ1 := frontZ - frontT*0.5
	pleats := 9 + int(rng.Float64()*3)
	mcamAddPleatedBellows(head.leather,
		mcamVec3{0, rearCenterY, bellowsZ0},
		mcamVec3{0, frontCenterY, bellowsZ1},
		rearW*0.86, rearH*0.86, frontW*0.86, frontH*0.86,
		pleats, 0.014)

	// Stepped polished brass Petzval portrait lens barrel along +Z.
	lensR := 0.032 * cfg.lensRadius
	lensL := 0.095 * cfg.lensLength
	lz0 := frontZ + frontT*0.5
	lz1 := lz0 + 0.012
	lz2 := lz0 + lensL*0.62
	lz3 := lz0 + lensL*0.76
	lz4 := lz0 + lensL

	// Brass lens mounting flange with bolts.
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, frontCenterY, lz0 - 0.002}, mcamVec3{0, frontCenterY, lz1}, lensR*1.28, lensR*1.24, segs, 0, false, true, true)
	// Main brass barrel & decorative collar rings.
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, frontCenterY, lz1}, mcamVec3{0, frontCenterY, lz2}, lensR*0.96, lensR*0.96, segs, 0, false, false, true)
	mcamAddTorusOriented(head.chrome, mcamVec3{0, frontCenterY, lz2}, mcamVec3{0, 0, 1}, lensR*1.02, lensR*0.08, segs, 8)
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, frontCenterY, lz2}, mcamVec3{0, frontCenterY, lz3}, lensR*1.00, lensR*1.06, segs, 0, false, false, true)
	// Brass lens hood lip.
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, frontCenterY, lz3}, mcamVec3{0, frontCenterY, lz4}, lensR*1.08, lensR*1.12, segs, 0, false, false, false)
	mcamAddTorusOriented(head.chrome, mcamVec3{0, frontCenterY, lz4}, mcamVec3{0, 0, 1}, lensR*1.07, lensR*0.06, segs, 8)
	// Brass Petzval side focus pinion knob.
	mcamAddCylinderOriented(head.chrome, mcamVec3{lensR * 0.9, frontCenterY - lensR*0.55, (lz1 + lz2) * 0.5}, mcamVec3{lensR * 1.55, frontCenterY - lensR*0.55, (lz1 + lz2) * 0.5}, 0.004, 0.004, 8, 0, false, true, true)
	mcamAddKnurledRing(head.chrome, mcamVec3{lensR * 1.48, frontCenterY - lensR*0.55, (lz1 + lz2) * 0.5}, mcamVec3{lensR * 1.66, frontCenterY - lensR*0.55, (lz1 + lz2) * 0.5}, 0.011, 0.001, 14, 14)
	// Concave optical glass element.
	mcamAddConcaveLens(head.glass, mcamVec3{0, frontCenterY, lz4 - lensR*0.26}, mcamVec3{0, 0, 1}, lensR*0.92, lensR*0.14, segs, 5)

	head.RotateX(mcamVec3{0, 0, 0}, -cfg.tiltAngle*math.Pi/180.0)

	if cfg.tripod {
		tripodH := 1.28
		mcamAddTripod(out.body, out.leather, out.chrome, tripodH, 0.48, 0.014, true, segs)
		head.Translate(0, tripodH, 0)
	}
	out.mergeFrom(head)
}

// mcamBuildRig builds a modern matte-black digital cinema camera rig with cage, top handle,
// dual 15mm follow-focus rods, matte box, side monitor screen, and V-mount battery.
func mcamBuildRig(cfg mcamNormalizedOpts, rng *mcamRNG, out *mcamParts) {
	segs := cfg.segments
	head := mcamNewParts()

	brainW := 0.118
	brainH := 0.112
	brainD := 0.148
	baseH := 0.022
	brainCenterY := baseH + 0.012 + brainH*0.5

	// Baseplate rail block.
	mcamAddBeveledBox(head.body, mcamVec3{0, baseH * 0.5, 0.01}, mcamVec3{brainW * 1.06, baseH, brainD * 1.15}, 0.004)

	// Matte-black digital cinema camera brain.
	mcamAddBeveledBox(head.body, mcamVec3{0, brainCenterY, 0}, mcamVec3{brainW, brainH, brainD}, 0.008)
	// Side vent grille accents.
	for _, sx := range []float64{-1, 1} {
		mcamAddBox(head.leather, mcamVec3{sx * (brainW*0.5 + 0.001), brainCenterY, -0.01}, mcamVec3{0.004, brainH * 0.55, brainD * 0.45})
	}

	// Machined aluminum skeletonized camera cage (4 uprights + top/bottom perimeter rails).
	cageW := brainW + 0.024
	cageBotY := baseH + 0.004
	cageTopY := brainCenterY + brainH*0.5 + 0.014
	railT := 0.011
	for _, sx := range []float64{-1, 1} {
		// Vertical side posts.
		mcamAddBox(head.chrome, mcamVec3{sx * cageW * 0.5, 0.5 * (cageBotY + cageTopY), 0.042}, mcamVec3{railT, cageTopY - cageBotY, railT})
		mcamAddBox(head.chrome, mcamVec3{sx * cageW * 0.5, 0.5 * (cageBotY + cageTopY), -0.046}, mcamVec3{railT, cageTopY - cageBotY, railT})
		// Longitudinal top & bottom side rails.
		mcamAddBox(head.chrome, mcamVec3{sx * cageW * 0.5, cageTopY, -0.002}, mcamVec3{railT, railT, brainD * 0.96})
		mcamAddBox(head.chrome, mcamVec3{sx * cageW * 0.5, cageBotY, -0.002}, mcamVec3{railT, railT, brainD * 0.96})
	}
	// Top crossbars.
	mcamAddBox(head.chrome, mcamVec3{0, cageTopY, 0.042}, mcamVec3{cageW + railT, railT, railT})
	mcamAddBox(head.chrome, mcamVec3{0, cageTopY, -0.046}, mcamVec3{cageW + railT, railT, railT})

	// Ergonomic NATO top handle with rubberized grip.
	handleY := cageTopY + 0.058
	mcamAddBox(head.chrome, mcamVec3{0, cageTopY + 0.028, 0.036}, mcamVec3{0.020, 0.056, 0.022})
	mcamAddBox(head.chrome, mcamVec3{0, cageTopY + 0.028, -0.040}, mcamVec3{0.020, 0.056, 0.022})
	mcamAddBeveledBox(head.body, mcamVec3{0, handleY, -0.005}, mcamVec3{0.028, 0.024, 0.165}, 0.005)
	mcamAddCylinderOriented(head.leather, mcamVec3{0, handleY, -0.068}, mcamVec3{0, handleY, 0.048}, 0.0155, 0.0155, 14, 0, false, true, true)

	// Dual 15mm horizontal follow-focus support rods extending forward & rearward.
	rodY := baseH * 0.5
	lensL := 0.105 * cfg.lensLength
	lensR := 0.038 * cfg.lensRadius
	lensZ0 := brainD * 0.5
	lensZ3 := lensZ0 + lensL
	rodFrontZ := lensZ3 + 0.055
	rodRearZ := -brainD*0.5 - 0.075
	for _, sx := range []float64{-1, 1} {
		mcamAddCylinderOriented(head.chrome, mcamVec3{sx * 0.030, rodY, rodRearZ}, mcamVec3{sx * 0.030, rodY, rodFrontZ}, 0.0075, 0.0075, 12, 0, false, true, true)
	}

	// Cinema prime lens barrel with geared focus ring & concave multi-coated glass.
	lensY := brainCenterY
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, lensY, lensZ0 - 0.002}, mcamVec3{0, lensY, lensZ0 + 0.012}, lensR*1.06, lensR*1.04, segs, 0, false, false, true)
	mcamAddCylinderOriented(head.body, mcamVec3{0, lensY, lensZ0 + 0.012}, mcamVec3{0, lensY, lensZ0 + lensL*0.38}, lensR*0.98, lensR*0.98, segs, 0, false, false, true)
	mcamAddKnurledRing(head.leather, mcamVec3{0, lensY, lensZ0 + lensL*0.38}, mcamVec3{0, lensY, lensZ0 + lensL*0.72}, lensR*1.05, lensR*0.042, 30, segs)
	mcamAddCylinderOriented(head.body, mcamVec3{0, lensY, lensZ0 + lensL*0.72}, mcamVec3{0, lensY, lensZ3}, lensR*1.00, lensR*1.02, segs, 0, false, false, false)
	mcamAddConcaveLens(head.glass, mcamVec3{0, lensY, lensZ3 - lensR*0.14}, mcamVec3{0, 0, 1}, lensR*0.88, lensR*0.13, segs, 5)

	// Side follow-focus wheel clamped to -X 15mm rod.
	ffZ := lensZ0 + lensL*0.55
	mcamAddBox(head.chrome, mcamVec3{-0.030, rodY + 0.014, ffZ}, mcamVec3{0.026, 0.032, 0.026})
	mcamAddCylinderOriented(head.chrome, mcamVec3{-0.038, rodY + 0.024, ffZ}, mcamVec3{-0.082, lensY - 0.022, ffZ}, 0.008, 0.008, 10, 0, false, true, true)
	mcamAddKnurledRing(head.leather, mcamVec3{-0.095, lensY - 0.022, ffZ}, mcamVec3{-0.072, lensY - 0.022, ffZ}, 0.028, 0.0022, 22, 20)
	mcamAddCylinderOriented(head.chrome, mcamVec3{-0.099, lensY - 0.022, ffZ}, mcamVec3{-0.094, lensY - 0.022, ffZ}, 0.022, 0.022, 16, 0, false, true, false)

	// Wide 16:9 clip-on matte box with top French flag visor.
	mbZ0 := lensZ3 - 0.008
	mbLen := 0.068
	mbW0, mbH0 := lensR*2.4, lensR*2.0
	mbW1, mbH1 := lensR*4.4, lensR*2.9
	mcamAddHollowMatteBox(head.body, mcamVec3{0, lensY, mbZ0}, mbLen, mbW0, mbH0, mbW1, mbH1, 0.0055)
	// Matte box rod clamp.
	mcamAddBox(head.chrome, mcamVec3{0, rodY + 0.006, mbZ0 + 0.014}, mcamVec3{0.082, 0.022, 0.020})
	mcamAddCylinderOriented(head.chrome, mcamVec3{0, rodY + 0.016, mbZ0 + 0.014}, mcamVec3{0, lensY - mbH0*0.5, mbZ0 + 0.014}, 0.007, 0.007, 8, 0, false, true, true)
	// Top French flag visor.
	mcamAddBox(head.body, mcamVec3{0, lensY + mbH1*0.5 + 0.014, mbZ0 + mbLen + 0.028}, mcamVec3{mbW1 * 1.04, 0.0045, 0.062})

	// Articulated side monitor screen on -X side with backlit emissive display.
	monX := -cageW*0.5 - 0.068
	monY := cageTopY + 0.022
	monZ := -0.015 + (rng.Float64()-0.5)*0.01
	mcamAddCylinderOriented(head.chrome, mcamVec3{-cageW * 0.5, cageTopY, 0.01}, mcamVec3{monX + 0.015, monY - 0.025, monZ}, 0.0065, 0.0065, 10, 0, false, true, true)
	mcamAddBeveledBox(head.body, mcamVec3{monX, monY, monZ}, mcamVec3{0.020, 0.088, 0.138}, 0.004)
	// Glowing monitor screen facing -X.
	mcamAddBox(head.led, mcamVec3{monX - 0.0105, monY, monZ}, mcamVec3{0.003, 0.072, 0.122})

	// Rear V-mount cinema battery pack mounted on rear rods.
	batZ := -brainD*0.5 - 0.044
	mcamAddBox(head.chrome, mcamVec3{0, brainCenterY - 0.005, -brainD*0.5 - 0.012}, mcamVec3{0.086, 0.108, 0.014})
	mcamAddBeveledBox(head.body, mcamVec3{0, brainCenterY, batZ}, mcamVec3{0.094, 0.122, 0.056}, 0.007)
	mcamAddBox(head.leather, mcamVec3{0, brainCenterY, batZ - 0.028}, mcamVec3{0.078, 0.098, 0.004})
	// Small battery charge indicator bar.
	mcamAddBox(head.led, mcamVec3{0.0475, brainCenterY + 0.025, batZ}, mcamVec3{0.003, 0.024, 0.008})

	head.RotateX(mcamVec3{0, 0, 0}, -cfg.tiltAngle*math.Pi/180.0)

	if cfg.tripod {
		tripodH := 1.22
		mcamAddTripod(out.body, out.leather, out.chrome, tripodH, 0.45, 0.014, false, segs)
		head.Translate(0, tripodH, 0)
	}
	out.mergeFrom(head)
}

// -----------------------------------------------------------------------------
// Tripod & Compound Geometry Builders
// -----------------------------------------------------------------------------

// mcamAddTripod builds a 3-leg studio or wooden field tripod grounded at Y = 0 up to Y = headY.
func mcamAddTripod(body, leather, chrome *mcamSubmesh, headY, spreadR, legR float64, wooden bool, segs int) {
	legSegs := segs
	if legSegs > 14 {
		legSegs = 14
	}
	if legSegs < 8 {
		legSegs = 8
	}

	// Fluid pan/tilt head cradle & quick-release plate at top.
	plateH := 0.022
	headBaseY := headY - 0.095
	mcamAddBox(body, mcamVec3{0, headY - plateH*0.5, 0}, mcamVec3{0.115, plateH, 0.125})
	mcamAddCylinderOriented(chrome, mcamVec3{0, headBaseY, 0}, mcamVec3{0, headY - plateH, 0}, 0.046, 0.042, legSegs, 0, false, true, true)
	// Tripod crown spider hub.
	crownY := headBaseY - 0.026
	mcamAddCylinderOriented(body, mcamVec3{0, crownY, 0}, mcamVec3{0, headBaseY, 0}, 0.068, 0.056, legSegs, 0, false, true, true)

	// Panning handle arm extending rearward (-Z).
	if !wooden {
		pStart := mcamVec3{0.038, headY - 0.042, -0.02}
		pMid := mcamVec3{0.055, headY - 0.065, -0.22}
		pEnd := mcamVec3{0.058, headY - 0.075, -0.34}
		mcamAddCylinderOriented(chrome, pStart, pMid, 0.008, 0.007, 8, 0, false, true, true)
		mcamAddCylinderOriented(leather, pMid, pEnd, 0.012, 0.011, 10, 0, false, true, true)
	}

	// Mid-level central spreader hub.
	spreaderY := headY * 0.42
	mcamAddCylinderOriented(chrome, mcamVec3{0, spreaderY - 0.012, 0}, mcamVec3{0, spreaderY + 0.012, 0}, 0.028, 0.028, 12, 0, false, true, true)

	// Three splayed legs 120° apart.
	legMat := body
	if !wooden {
		legMat = leather
	}
	for i := 0; i < 3; i++ {
		angle := math.Pi/6.0 + 2.0*math.Pi*float64(i)/3.0
		ca, sa := math.Cos(angle), math.Sin(angle)
		tx, tz := -sa, ca // tangent perpendicular to radial direction

		topR := 0.054
		footR := spreadR
		midT := 0.56

		foot := mcamVec3{footR * ca, 0.018, footR * sa}
		midX := (topR + (footR-topR)*midT) * ca
		midZ := (topR + (footR-topR)*midT) * sa
		midY := crownY * (1.0 - midT)
		mid := mcamVec3{midX, midY, midZ}

		// Dual upper leg struts for studio/Victorian rigidity.
		sep := 0.022
		for _, sign := range []float64{-1, 1} {
			pTop := mcamVec3{topR*ca + sign*sep*tx, crownY + 0.005, topR*sa + sign*sep*tz}
			pMid := mcamVec3{midX + sign*sep*0.55*tx, midY, midZ + sign*sep*0.55*tz}
			mcamAddCylinderOriented(legMat, pTop, pMid, legR*0.78, legR*0.74, legSegs, 0, false, true, true)
		}

		// Mid-leg brass/chrome locking collar clamp.
		mcamAddCylinderOriented(chrome,
			mcamVec3{midX, midY + 0.024, midZ},
			mcamVec3{midX, midY - 0.024, midZ},
			legR*1.45, legR*1.35, 10, angle, false, true, true)

		// Single lower telescoping leg section down to foot.
		mcamAddCylinderOriented(legMat, mid, foot, legR*0.92, legR*0.72, legSegs, 0, false, true, true)

		// Ground foot (rubber pad or brass ferrule touching Y = 0).
		footMat := leather
		if wooden {
			footMat = chrome
		}
		mcamAddCylinderOriented(footMat, mcamVec3{foot.x, 0, foot.z}, mcamVec3{foot.x, 0.024, foot.z}, legR*1.25, legR*0.85, 10, 0, false, true, true)

		// Spreader arm from center spreader hub to leg.
		spLegT := 1.0 - spreaderY/crownY
		spLeg := mcamVec3{
			(topR + (footR-topR)*spLegT) * ca,
			spreaderY,
			(topR + (footR-topR)*spLegT) * sa,
		}
		mcamAddCylinderOriented(chrome, mcamVec3{0, spreaderY, 0}, spLeg, legR*0.52, legR*0.48, 8, 0, false, true, true)
	}
}

// mcamAddHollowMatteBox builds a 4-walled flared rectangular matte-box hood along +Z.
func mcamAddHollowMatteBox(m *mcamSubmesh, backCenter mcamVec3, length, w0, h0, w1, h1, wallT float64) {
	z0 := backCenter.z
	z1 := z0 + length
	cx, cy := backCenter.x, backCenter.y

	// Top wall.
	mcamAddFrustumBox(m,
		mcamVec3{cx, cy + h0*0.5, z0}, mcamVec3{cx, cy + h1*0.5, z1},
		w0+wallT, wallT, w1+wallT, wallT)
	// Bottom wall.
	mcamAddFrustumBox(m,
		mcamVec3{cx, cy - h0*0.5, z0}, mcamVec3{cx, cy - h1*0.5, z1},
		w0+wallT, wallT, w1+wallT, wallT)
	// Left wall.
	mcamAddFrustumBox(m,
		mcamVec3{cx - w0*0.5, cy, z0}, mcamVec3{cx - w1*0.5, cy, z1},
		wallT, h0, wallT, h1)
	// Right wall.
	mcamAddFrustumBox(m,
		mcamVec3{cx + w0*0.5, cy, z0}, mcamVec3{cx + w1*0.5, cy, z1},
		wallT, h0, wallT, h1)
}

// mcamAddPleatedBellows builds an accordion-pleated rectangular bellows tapering along Z.
func mcamAddPleatedBellows(m *mcamSubmesh, p0, p1 mcamVec3, w0, h0, w1, h1 float64, pleats int, pleatDepth float64) {
	if pleats < 2 {
		pleats = 2
	}
	steps := pleats * 2
	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)

		c0 := mcamLerpVec3(p0, p1, t0)
		c1 := mcamLerpVec3(p0, p1, t1)

		bw0 := w0 + (w1-w0)*t0
		bh0 := h0 + (h1-h0)*t0
		bw1 := w0 + (w1-w0)*t1
		bh1 := h0 + (h1-h0)*t1

		if i%2 == 1 {
			bw0 -= pleatDepth * 2.0
			bh0 -= pleatDepth * 2.0
		} else {
			bw1 -= pleatDepth * 2.0
			bh1 -= pleatDepth * 2.0
		}
		if bw0 < 0.01 {
			bw0 = 0.01
		}
		if bh0 < 0.01 {
			bh0 = 0.01
		}
		if bw1 < 0.01 {
			bw1 = 0.01
		}
		if bh1 < 0.01 {
			bh1 = 0.01
		}

		// Connect the 4 side quads of this bellows segment with outward flat normals.
		r0 := [4]mcamVec3{
			{c0.x - bw0*0.5, c0.y - bh0*0.5, c0.z},
			{c0.x + bw0*0.5, c0.y - bh0*0.5, c0.z},
			{c0.x + bw0*0.5, c0.y + bh0*0.5, c0.z},
			{c0.x - bw0*0.5, c0.y + bh0*0.5, c0.z},
		}
		r1 := [4]mcamVec3{
			{c1.x - bw1*0.5, c1.y - bh1*0.5, c1.z},
			{c1.x + bw1*0.5, c1.y - bh1*0.5, c1.z},
			{c1.x + bw1*0.5, c1.y + bh1*0.5, c1.z},
			{c1.x - bw1*0.5, c1.y + bh1*0.5, c1.z},
		}
		for side := 0; side < 4; side++ {
			next := (side + 1) % 4
			// Outward winding when advancing +Z: (r0[side], r0[next], r1[next], r1[side]) has outward normal?
			// Check bottom side (side=0): r0[0]=(-x,-y,z0), r0[1]=(+x,-y,z0), r1[1]=(+x,-y,z1).
			// (r0[1]-r0[0]) = (+1,0,0); (r1[1]-r0[0]) = (+1,0,+1). Cross = (0, -1, 0) -> outward (-Y)!
			mcamAddFlatQuad(m, r0[side], r0[next], r1[next], r1[side], 0, t0, 1, t0, 1, t1, 0, t1)
		}
	}
}

// -----------------------------------------------------------------------------
// Low-Level Submesh & Geometry Primitives
// -----------------------------------------------------------------------------

type mcamSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcamSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcamNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcamSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcamSubmesh) InternalAppendFrom(src *mcamSubmesh) {
	if len(src.positions) == 0 {
		return
	}
	base := uint32(len(m.positions))
	m.positions = append(m.positions, src.positions...)
	m.normals = append(m.normals, src.normals...)
	m.uvs = append(m.uvs, src.uvs...)
	for _, idx := range src.indices {
		m.indices = append(m.indices, base+idx)
	}
}

func (m *mcamSubmesh) RotateX(pivot mcamVec3, rad float64) {
	c, s := math.Cos(rad), math.Sin(rad)
	for i := range m.positions {
		p := m.positions[i]
		dy := float64(p.Y) - pivot.y
		dz := float64(p.Z) - pivot.z
		m.positions[i].Y = float32(pivot.y + dy*c - dz*s)
		m.positions[i].Z = float32(pivot.z + dy*s + dz*c)

		n := m.normals[i]
		ny := float64(n.Y)*c - float64(n.Z)*s
		nz := float64(n.Y)*s + float64(n.Z)*c
		nx, ny, nz := mcamNormalize3(float64(n.X), ny, nz)
		m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	}
}

func (m *mcamSubmesh) Translate(dx, dy, dz float64) {
	fx, fy, fz := float32(dx), float32(dy), float32(dz)
	for i := range m.positions {
		m.positions[i].X += fx
		m.positions[i].Y += fy
		m.positions[i].Z += fz
	}
}

func (m *mcamSubmesh) ScaleUniform(s float64) {
	fs := float32(s)
	for i := range m.positions {
		m.positions[i].X *= fs
		m.positions[i].Y *= fs
		m.positions[i].Z *= fs
	}
}

type mcamVec3 struct {
	x, y, z float64
}

func mcamAdd(a, b mcamVec3) mcamVec3 { return mcamVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcamSub(a, b mcamVec3) mcamVec3 { return mcamVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcamScale(a mcamVec3, s float64) mcamVec3 { return mcamVec3{a.x * s, a.y * s, a.z * s} }

func mcamLerpVec3(a, b mcamVec3, t float64) mcamVec3 {
	return mcamVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mcamCross(a, b mcamVec3) mcamVec3 {
	return mcamVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcamUnit(a mcamVec3) mcamVec3 {
	nx, ny, nz := mcamNormalize3(a.x, a.y, a.z)
	return mcamVec3{nx, ny, nz}
}

func mcamOrthoBasis(axis mcamVec3) (mcamVec3, mcamVec3, mcamVec3) {
	w := mcamUnit(axis)
	ref := mcamVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcamVec3{1, 0, 0}
	}
	u := mcamUnit(mcamCross(ref, w))
	v := mcamUnit(mcamCross(w, u))
	return u, v, w
}

func mcamAddFlatQuad(m *mcamSubmesh, a, b, c, d mcamVec3, au, av, bu, bv, cu, cv, du, dv float64) {
	nx, ny, nz := mcamTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	va := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, au, av)
	vb := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, bu, bv)
	vc := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, cu, cv)
	vd := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, du, dv)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

func mcamAddBox(m *mcamSubmesh, center, size mcamVec3) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	x0, x1 := center.x-hx, center.x+hx
	y0, y1 := center.y-hy, center.y+hy
	z0, z1 := center.z-hz, center.z+hz

	// +Z front
	mcamAddFlatQuad(m, mcamVec3{x0, y0, z1}, mcamVec3{x1, y0, z1}, mcamVec3{x1, y1, z1}, mcamVec3{x0, y1, z1}, 0, 0, 1, 0, 1, 1, 0, 1)
	// -Z back
	mcamAddFlatQuad(m, mcamVec3{x1, y0, z0}, mcamVec3{x0, y0, z0}, mcamVec3{x0, y1, z0}, mcamVec3{x1, y1, z0}, 0, 0, 1, 0, 1, 1, 0, 1)
	// +X right
	mcamAddFlatQuad(m, mcamVec3{x1, y0, z1}, mcamVec3{x1, y0, z0}, mcamVec3{x1, y1, z0}, mcamVec3{x1, y1, z1}, 0, 0, 1, 0, 1, 1, 0, 1)
	// -X left
	mcamAddFlatQuad(m, mcamVec3{x0, y0, z0}, mcamVec3{x0, y0, z1}, mcamVec3{x0, y1, z1}, mcamVec3{x0, y1, z0}, 0, 0, 1, 0, 1, 1, 0, 1)
	// +Y top
	mcamAddFlatQuad(m, mcamVec3{x0, y1, z1}, mcamVec3{x1, y1, z1}, mcamVec3{x1, y1, z0}, mcamVec3{x0, y1, z0}, 0, 0, 1, 0, 1, 1, 0, 1)
	// -Y bottom
	mcamAddFlatQuad(m, mcamVec3{x0, y0, z0}, mcamVec3{x1, y0, z0}, mcamVec3{x1, y0, z1}, mcamVec3{x0, y0, z1}, 0, 0, 1, 0, 1, 1, 0, 1)
}

// mcamAddBeveledBox adds an axis-aligned box with 45-degree chamfered vertical corners.
func mcamAddBeveledBox(m *mcamSubmesh, center, size mcamVec3, bevel float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	maxB := math.Min(hx, hz) * 0.45
	if bevel > maxB {
		bevel = maxB
	}
	if bevel <= 1e-6 {
		mcamAddBox(m, center, size)
		return
	}
	y0, y1 := center.y-hy, center.y+hy
	// 8-point CCW footprint in XZ when viewed from +Y:
	// Wait: in right-handed (X right, Y up, Z towards viewer), CCW around +Y goes (+X, +Z) -> (+X, -Z) -> (-X, -Z) -> (-X, +Z).
	pts := [8][2]float64{
		{center.x - hx + bevel, center.z + hz},
		{center.x + hx - bevel, center.z + hz},
		{center.x + hx, center.z + hz - bevel},
		{center.x + hx, center.z - hz + bevel},
		{center.x + hx - bevel, center.z - hz},
		{center.x - hx + bevel, center.z - hz},
		{center.x - hx, center.z - hz + bevel},
		{center.x - hx, center.z + hz - bevel},
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		a := mcamVec3{pts[i][0], y0, pts[i][1]}
		b := mcamVec3{pts[j][0], y0, pts[j][1]}
		c := mcamVec3{pts[j][0], y1, pts[j][1]}
		d := mcamVec3{pts[i][0], y1, pts[i][1]}
		u0 := float64(i) / 8.0
		u1 := float64(i+1) / 8.0
		mcamAddFlatQuad(m, a, b, c, d, u0, 0, u1, 0, u1, 1, u0, 1)
	}
	// Top cap (+Y).
	tc := m.AddVertex(center.x, y1, center.z, 0, 1, 0, 0.5, 0.5)
	topRing := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := 0.5 + (pts[i][0]-center.x)/(size.x+1e-9)
		v := 0.5 + (pts[i][1]-center.z)/(size.z+1e-9)
		topRing[i] = m.AddVertex(pts[i][0], y1, pts[i][1], 0, 1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		m.AddTri(tc, topRing[i], topRing[(i+1)%8])
	}
	// Bottom cap (-Y).
	bc := m.AddVertex(center.x, y0, center.z, 0, -1, 0, 0.5, 0.5)
	botRing := make([]uint32, 8)
	for i := 0; i < 8; i++ {
		u := 0.5 + (pts[i][0]-center.x)/(size.x+1e-9)
		v := 0.5 + (pts[i][1]-center.z)/(size.z+1e-9)
		botRing[i] = m.AddVertex(pts[i][0], y0, pts[i][1], 0, -1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		m.AddTri(bc, botRing[(i+1)%8], botRing[i])
	}
}

// mcamAddFrustumBox adds a closed 6-faced rectangular frustum from p0 (w0 x h0) to p1 (w1 x h1).
// Works along Y (vertical prism) or Z (horizontal hood) automatically based on dominant axis.
func mcamAddFrustumBox(m *mcamSubmesh, p0, p1 mcamVec3, w0, h0, w1, h1 float64) {
	d := mcamSub(p1, p0)
	if math.Abs(d.y) >= math.Abs(d.z) && math.Abs(d.y) >= math.Abs(d.x) {
		// Vertical frustum along Y (w along X, h along Z).
		if d.y < 0 {
			p0, p1 = p1, p0
			w0, w1 = w1, w0
			h0, h1 = h1, h0
		}
		b := [4]mcamVec3{
			{p0.x - w0*0.5, p0.y, p0.z + h0*0.5},
			{p0.x + w0*0.5, p0.y, p0.z + h0*0.5},
			{p0.x + w0*0.5, p0.y, p0.z - h0*0.5},
			{p0.x - w0*0.5, p0.y, p0.z - h0*0.5},
		}
		t := [4]mcamVec3{
			{p1.x - w1*0.5, p1.y, p1.z + h1*0.5},
			{p1.x + w1*0.5, p1.y, p1.z + h1*0.5},
			{p1.x + w1*0.5, p1.y, p1.z - h1*0.5},
			{p1.x - w1*0.5, p1.y, p1.z - h1*0.5},
		}
		for i := 0; i < 4; i++ {
			j := (i + 1) % 4
			mcamAddFlatQuad(m, b[i], b[j], t[j], t[i], 0, 0, 1, 0, 1, 1, 0, 1)
		}
		mcamAddFlatQuad(m, t[0], t[1], t[2], t[3], 0, 0, 1, 0, 1, 1, 0, 1)
		mcamAddFlatQuad(m, b[3], b[2], b[1], b[0], 0, 0, 1, 0, 1, 1, 0, 1)
		return
	}

	// Horizontal frustum along Z (w along X, h along Y).
	if d.z < 0 {
		p0, p1 = p1, p0
		w0, w1 = w1, w0
		h0, h1 = h1, h0
	}
	b := [4]mcamVec3{
		{p0.x - w0*0.5, p0.y - h0*0.5, p0.z},
		{p0.x + w0*0.5, p0.y - h0*0.5, p0.z},
		{p0.x + w0*0.5, p0.y + h0*0.5, p0.z},
		{p0.x - w0*0.5, p0.y + h0*0.5, p0.z},
	}
	f := [4]mcamVec3{
		{p1.x - w1*0.5, p1.y - h1*0.5, p1.z},
		{p1.x + w1*0.5, p1.y - h1*0.5, p1.z},
		{p1.x + w1*0.5, p1.y + h1*0.5, p1.z},
		{p1.x - w1*0.5, p1.y + h1*0.5, p1.z},
	}
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		mcamAddFlatQuad(m, b[i], b[j], f[j], f[i], 0, 0, 1, 0, 1, 1, 0, 1)
	}
	mcamAddFlatQuad(m, f[0], f[1], f[2], f[3], 0, 0, 1, 0, 1, 1, 0, 1)
	mcamAddFlatQuad(m, b[3], b[2], b[1], b[0], 0, 0, 1, 0, 1, 1, 0, 1)
}

func mcamAddCylinderOriented(m *mcamSubmesh, p0, p1 mcamVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mcamSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mcamOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mcamVec3, rad, angle float64) mcamVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcamAdd(base, mcamAdd(mcamScale(uAxis, rad*c), mcamScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcamVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcamAdd(mcamScale(uAxis, c), mcamScale(vAxis, s))
		return mcamUnit(mcamAdd(mcamScale(radDir, nr), mcamScale(wAxis, nw)))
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
		nStart := mcamScale(wAxis, -1)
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

// mcamAddKnurledRing builds a ribbed cylindrical focus ring or machined dial along p0 -> p1.
func mcamAddKnurledRing(m *mcamSubmesh, p0, p1 mcamVec3, r, ribDepth float64, ribCount, segs int) {
	axis := mcamSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || r <= 0 {
		return
	}
	sides := ribCount * 2
	if sides < segs {
		sides = segs
	}
	if sides > 72 {
		sides = 72
	}
	uAxis, vAxis, wAxis := mcamOrthoBasis(axis)

	radAt := func(s int) float64 {
		if s%2 == 0 {
			return r + ribDepth
		}
		return r - ribDepth*0.5
	}
	ptAt := func(base mcamVec3, s int) mcamVec3 {
		t := 2.0 * math.Pi * float64(s) / float64(sides)
		rad := radAt(s)
		return mcamAdd(base, mcamAdd(mcamScale(uAxis, rad*math.Cos(t)), mcamScale(vAxis, rad*math.Sin(t))))
	}

	for s := 0; s < sides; s++ {
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)
		a := ptAt(p0, s)
		b := ptAt(p0, s+1)
		c := ptAt(p1, s+1)
		d := ptAt(p1, s)
		mcamAddFlatQuad(m, a, b, c, d, u0, 0, u1, 0, u1, 1, u0, 1)
	}

	// End caps.
	nStart := mcamScale(wAxis, -1)
	c0 := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
	c1 := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
	rStart := make([]uint32, sides+1)
	rEnd := make([]uint32, sides+1)
	for s := 0; s <= sides; s++ {
		t := 2.0 * math.Pi * float64(s) / float64(sides)
		ps := ptAt(p0, s)
		pe := ptAt(p1, s)
		rStart[s] = m.AddVertex(ps.x, ps.y, ps.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		rEnd[s] = m.AddVertex(pe.x, pe.y, pe.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
	}
	for s := 0; s < sides; s++ {
		m.AddTri(c0, rStart[s+1], rStart[s])
		m.AddTri(c1, rEnd[s], rEnd[s+1])
	}
}

func mcamAddTorusOriented(m *mcamSubmesh, center, axis mcamVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mcamOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mcamVec3, mcamVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mcamAdd(mcamScale(uAxis, ca), mcamScale(vAxis, sa))
		n := mcamUnit(mcamAdd(mcamScale(radDir, cb), mcamScale(wAxis, sb)))
		p := mcamAdd(center, mcamAdd(mcamScale(radDir, majorR+minorR*cb), mcamScale(wAxis, minorR*sb)))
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

// mcamAddConcaveLens builds a smooth concave optical glass dish facing along +axis.
func mcamAddConcaveLens(m *mcamSubmesh, center, axis mcamVec3, radius, depth float64, segs, rings int) {
	if segs < 6 || rings < 2 || radius <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mcamOrthoBasis(axis)

	// Center point recessed by depth along -wAxis, normal along +wAxis.
	cPt := mcamAdd(center, mcamScale(wAxis, -depth))
	cIdx := m.AddVertex(cPt.x, cPt.y, cPt.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)

	ringVerts := make([][]uint32, rings)
	for ri := 1; ri <= rings; ri++ {
		frac := float64(ri) / float64(rings)
		r := radius * frac
		// Parabolic concave profile: z(r) = depth * (frac^2 - 1), slope dz/dr = 2*depth*frac/radius.
		zOff := depth * (frac*frac - 1.0)
		slope := 2.0 * depth * frac / radius

		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			cs, sn := math.Cos(t), math.Sin(t)
			radDir := mcamAdd(mcamScale(uAxis, cs), mcamScale(vAxis, sn))
			pt := mcamAdd(center, mcamAdd(mcamScale(radDir, r), mcamScale(wAxis, zOff)))
			// Normal tilts slightly inward toward optical axis.
			n := mcamUnit(mcamAdd(wAxis, mcamScale(radDir, -slope)))
			row[s] = m.AddVertex(pt.x, pt.y, pt.z, n.x, n.y, n.z, 0.5+0.5*frac*cs, 0.5+0.5*frac*sn)
		}
		ringVerts[ri-1] = row
	}

	// Inner fan around center (CCW looking from +wAxis).
	first := ringVerts[0]
	for s := 0; s < segs; s++ {
		m.AddTri(cIdx, first[s], first[s+1])
	}
	// Outer concentric bands.
	for ri := 0; ri < rings-1; ri++ {
		inner := ringVerts[ri]
		outer := ringVerts[ri+1]
		for s := 0; s < segs; s++ {
			m.AddTri(inner[s], outer[s], outer[s+1])
			m.AddTri(inner[s], outer[s+1], inner[s+1])
		}
	}
}

func mcamAddTubeArc(m *mcamSubmesh, pts []mcamVec3, radius float64, sides int) {
	for i := 0; i < len(pts)-1; i++ {
		mcamAddCylinderOriented(m, pts[i], pts[i+1], radius, radius, sides, 0, false, i == 0, i == len(pts)-2)
	}
}

// -----------------------------------------------------------------------------
// Math, RNG, Color & I/O Helpers
// -----------------------------------------------------------------------------

func mcamTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mcamNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mcamNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mcamRNG struct {
	state uint64
}

func mcamNewRNG(seed int64) *mcamRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcamRNG{state: s}
}

func (r *mcamRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcamRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcamCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcamCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcamCleanZero(v[0]), mcamCleanZero(v[1]), mcamCleanZero(v[2])}
}

func mcamIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcamParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcamSRGBToLinear(float64(r) / 255.0),
		mcamSRGBToLinear(float64(g) / 255.0),
		mcamSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcamSRGBToLinear(c float64) float64 {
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

func mcamWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcamera-*.tmp")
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
