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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshMicroscopePreset selects the laboratory microscope archetype for BuildMeshMicroscope.
type MeshMicroscopePreset string

const (
	// MeshMicroscopeLab is a modern white-and-black clinical binocular compound microscope.
	MeshMicroscopeLab MeshMicroscopePreset = "lab"
	// MeshMicroscopeAntique is a 19th-century Victorian lacquered-brass monocular microscope.
	MeshMicroscopeAntique MeshMicroscopePreset = "antique"
	// MeshMicroscopeStereo is a dual-path industrial stereo dissecting microscope on a post stand.
	MeshMicroscopeStereo MeshMicroscopePreset = "stereo"
	// MeshMicroscopeElectron is a floor-standing scanning electron microscope (SEM) column and console.
	MeshMicroscopeElectron MeshMicroscopePreset = "electron"
	// MeshMicroscopeSciFi is a futuristic white-and-cyan bio-lab holo-microscope projecting a DNA/cell hologram.
	MeshMicroscopeSciFi MeshMicroscopePreset = "scifi"
)

const (
	mmcrDefaultPreset   = MeshMicroscopeLab
	mmcrDefaultScale    = 1.0
	mmcrDefaultSegments = 20
	mmcrDefaultSeed     = int64(1)

	mmcrMinSegments   = 8
	mmcrMaxSegments   = 64
	mmcrMinObjectives = 1
	mmcrMaxObjectives = 6
	mmcrMinArmAngle   = -35.0
	mmcrMaxArmAngle   = 35.0
	mmcrAreaEps       = 1e-12
	mmcrNormEps       = 1e-12
)

// MeshMicroscopeOptions configures BuildMeshMicroscope and WriteMeshMicroscopeGLB.
type MeshMicroscopeOptions struct {
	// Preset selects the microscope archetype (default "lab").
	Preset MeshMicroscopePreset
	// Scale is a uniform multiplier applied to the final prop dimensions (default 1.0, must be > 0).
	Scale float64
	// Height is the base prop height in meters before Scale (0 uses preset default).
	Height float64
	// Objectives is the number of objective barrels on the nosepiece/emitter array (0 uses preset default; otherwise 1..6).
	Objectives int
	// ArmAngle tilts the stand arm / viewing head in degrees (-35..35, default 0).
	ArmAngle float64
	// Slide toggles the glass specimen slide, cover slip, and stage spring clips (default true).
	Slide bool
	// Segments is the radial tessellation for lathed/cylindrical geometry (8..64, default 20).
	Segments int
	// Seed controls deterministic subtle hardware variation (default 1).
	Seed int64
	// BodyColor overrides the primary frame sRGB #RRGGBB color when non-empty.
	BodyColor string
	// MetalColor overrides the metallic barrels, knobs, and hardware sRGB #RRGGBB color when non-empty.
	MetalColor string
	// StageColor overrides the matte specimen stage and trim sRGB #RRGGBB color when non-empty.
	StageColor string
	// GlassColor overrides the optical lens and glass slide sRGB #RRGGBB color when non-empty.
	GlassColor string
	// LightColor overrides the emissive illuminator, monitor, or hologram sRGB #RRGGBB color when non-empty.
	LightColor string
}

// DefaultMeshMicroscopeOptions returns the default procedural laboratory microscope generator options.
func DefaultMeshMicroscopeOptions() MeshMicroscopeOptions {
	return MeshMicroscopeOptions{
		Preset:     mmcrDefaultPreset,
		Scale:      mmcrDefaultScale,
		Height:     0,
		Objectives: 0,
		ArmAngle:   0,
		Slide:      true,
		Segments:   mmcrDefaultSegments,
		Seed:       mmcrDefaultSeed,
	}
}

// MeshMicroscopeReport summarizes a BuildMeshMicroscope or WriteMeshMicroscopeGLB run.
type MeshMicroscopeReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Scale      float64    `json:"scale"`
	Height     float64    `json:"height"`
	Objectives int        `json:"objectives"`
	ArmAngle   float64    `json:"armAngle"`
	Slide      bool       `json:"slide"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	BodyColor  string     `json:"bodyColor"`
	MetalColor string     `json:"metalColor"`
	StageColor string     `json:"stageColor"`
	GlassColor string     `json:"glassColor"`
	LightColor string     `json:"lightColor"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mmcrPresetSpec struct {
	defaultHeight     float64
	defaultObjectives int
	bodyHex           string
	metalHex          string
	stageHex          string
	glassHex          string
	lightHex          string
	bodyRough         float32
	bodyMetal         float32
	metalRough        float32
	metalMetal        float32
	stageRough        float32
	stageMetal        float32
	emissiveGain      float32
}

func mmcrSpecForPreset(p MeshMicroscopePreset) (mmcrPresetSpec, bool) {
	switch p {
	case MeshMicroscopeLab:
		return mmcrPresetSpec{
			defaultHeight:     0.38,
			defaultObjectives: 4,
			bodyHex:           "#EEF1F5",
			metalHex:          "#C8D0D8",
			stageHex:          "#20242A",
			glassHex:          "#B8E0F4",
			lightHex:          "#FFF4DC",
			bodyRough:         0.28,
			bodyMetal:         0.08,
			metalRough:        0.20,
			metalMetal:        0.92,
			stageRough:        0.72,
			stageMetal:        0.12,
			emissiveGain:      2.4,
		}, true
	case MeshMicroscopeAntique:
		return mmcrPresetSpec{
			defaultHeight:     0.34,
			defaultObjectives: 3,
			bodyHex:           "#C89C3C",
			metalHex:          "#D9B352",
			stageHex:          "#1E1D1B",
			glassHex:          "#C4DCE6",
			lightHex:          "#FFD488",
			bodyRough:         0.26,
			bodyMetal:         0.88,
			metalRough:        0.22,
			metalMetal:        0.92,
			stageRough:        0.68,
			stageMetal:        0.30,
			emissiveGain:      1.6,
		}, true
	case MeshMicroscopeStereo:
		return mmcrPresetSpec{
			defaultHeight:     0.42,
			defaultObjectives: 2,
			bodyHex:           "#D8DEE6",
			metalHex:          "#BCC4CC",
			stageHex:          "#282D34",
			glassHex:          "#B4DCF2",
			lightHex:          "#E8F6FF",
			bodyRough:         0.36,
			bodyMetal:         0.18,
			metalRough:        0.24,
			metalMetal:        0.88,
			stageRough:        0.65,
			stageMetal:        0.18,
			emissiveGain:      2.5,
		}, true
	case MeshMicroscopeElectron:
		return mmcrPresetSpec{
			defaultHeight:     1.85,
			defaultObjectives: 1,
			bodyHex:           "#DCE1E8",
			metalHex:          "#AEB6C0",
			stageHex:          "#252A32",
			glassHex:          "#9EC8E2",
			lightHex:          "#46D8FF",
			bodyRough:         0.38,
			bodyMetal:         0.24,
			metalRough:        0.25,
			metalMetal:        0.90,
			stageRough:        0.58,
			stageMetal:        0.22,
			emissiveGain:      2.2,
		}, true
	case MeshMicroscopeSciFi:
		return mmcrPresetSpec{
			defaultHeight:     0.48,
			defaultObjectives: 3,
			bodyHex:           "#F2F6FA",
			metalHex:          "#8EA0B4",
			stageHex:          "#1A222E",
			glassHex:          "#78E6FF",
			lightHex:          "#22E6FF",
			bodyRough:         0.22,
			bodyMetal:         0.16,
			metalRough:        0.22,
			metalMetal:        0.88,
			stageRough:        0.48,
			stageMetal:        0.35,
			emissiveGain:      2.8,
		}, true
	default:
		return mmcrPresetSpec{}, false
	}
}

type mmcrNormalizedOpts struct {
	preset     MeshMicroscopePreset
	scale      float64
	height     float64
	objectives int
	armAngle   float64
	slide      bool
	segments   int
	seed       int64
	bodyHex    string
	metalHex   string
	stageHex   string
	glassHex   string
	lightHex   string
	bodyLin    [3]float32
	metalLin   [3]float32
	stageLin   [3]float32
	glassLin   [3]float32
	lightLin   [3]float32
	spec       mmcrPresetSpec
}

func mmcrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmcrParseHexColor(input, fallback, field string) (string, [3]float32, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		raw = fallback
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return "", [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, input)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return "", [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, input)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return "#" + strings.ToUpper(hexStr), [3]float32{
		float32(authorcrowd.SrgbToLinear(r)),
		float32(authorcrowd.SrgbToLinear(g)),
		float32(authorcrowd.SrgbToLinear(b)),
	}, nil
}

func mmcrNormalizeOptions(opts MeshMicroscopeOptions) (mmcrNormalizedOpts, error) {
	preset := MeshMicroscopePreset(strings.ToLower(strings.TrimSpace(string(opts.Preset))))
	if preset == "" {
		preset = mmcrDefaultPreset
	}
	spec, ok := mmcrSpecForPreset(preset)
	if !ok {
		return mmcrNormalizedOpts{}, fmt.Errorf("gen mesh microscope: unsupported preset %q (want lab, antique, stereo, electron, or scifi)", opts.Preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mmcrDefaultScale
	}
	if !mmcrIsFinite(scale) || scale <= 0 {
		return mmcrNormalizedOpts{}, fmt.Errorf("gen mesh microscope: scale must be finite and > 0, got %v", opts.Scale)
	}

	height := opts.Height
	if !mmcrIsFinite(height) || height < 0 {
		return mmcrNormalizedOpts{}, fmt.Errorf("gen mesh microscope: height must be finite and >= 0 (0 = preset default), got %v", opts.Height)
	}
	if height == 0 {
		height = spec.defaultHeight
	}

	objectives := opts.Objectives
	if objectives == 0 {
		objectives = spec.defaultObjectives
	}
	if objectives < mmcrMinObjectives || objectives > mmcrMaxObjectives {
		return mmcrNormalizedOpts{}, fmt.Errorf("gen mesh microscope: objectives must be 0 (preset default) or in [%d, %d], got %d", mmcrMinObjectives, mmcrMaxObjectives, opts.Objectives)
	}

	if !mmcrIsFinite(opts.ArmAngle) || opts.ArmAngle < mmcrMinArmAngle || opts.ArmAngle > mmcrMaxArmAngle {
		return mmcrNormalizedOpts{}, fmt.Errorf("gen mesh microscope: arm-angle must be in [%.0f, %.0f], got %v", mmcrMinArmAngle, mmcrMaxArmAngle, opts.ArmAngle)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mmcrDefaultSegments
	}
	if segments < mmcrMinSegments || segments > mmcrMaxSegments {
		return mmcrNormalizedOpts{}, fmt.Errorf("gen mesh microscope: segments must be in [%d, %d], got %d", mmcrMinSegments, mmcrMaxSegments, opts.Segments)
	}

	bodyHex, bodyLin, err := mmcrParseHexColor(opts.BodyColor, spec.bodyHex, "body-color")
	if err != nil {
		return mmcrNormalizedOpts{}, err
	}
	metalHex, metalLin, err := mmcrParseHexColor(opts.MetalColor, spec.metalHex, "metal-color")
	if err != nil {
		return mmcrNormalizedOpts{}, err
	}
	stageHex, stageLin, err := mmcrParseHexColor(opts.StageColor, spec.stageHex, "stage-color")
	if err != nil {
		return mmcrNormalizedOpts{}, err
	}
	glassHex, glassLin, err := mmcrParseHexColor(opts.GlassColor, spec.glassHex, "glass-color")
	if err != nil {
		return mmcrNormalizedOpts{}, err
	}
	lightHex, lightLin, err := mmcrParseHexColor(opts.LightColor, spec.lightHex, "light-color")
	if err != nil {
		return mmcrNormalizedOpts{}, err
	}

	return mmcrNormalizedOpts{
		preset:     preset,
		scale:      scale,
		height:     height,
		objectives: objectives,
		armAngle:   opts.ArmAngle,
		slide:      opts.Slide,
		segments:   segments,
		seed:       opts.Seed,
		bodyHex:    bodyHex,
		metalHex:   metalHex,
		stageHex:   stageHex,
		glassHex:   glassHex,
		lightHex:   lightHex,
		bodyLin:    bodyLin,
		metalLin:   metalLin,
		stageLin:   stageLin,
		glassLin:   glassLin,
		lightLin:   lightLin,
		spec:       spec,
	}, nil
}

// BuildMeshMicroscope constructs a deterministic multi-material procedural laboratory microscope prop.
func BuildMeshMicroscope(opts MeshMicroscopeOptions) (*scenemodel.Built, MeshMicroscopeReport, error) {
	cfg, err := mmcrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshMicroscopeReport{}, err
	}

	body := &mmcrSubmesh{}
	metal := &mmcrSubmesh{}
	stage := &mmcrSubmesh{}
	glass := &mmcrSubmesh{}
	light := &mmcrSubmesh{}
	rng := mmcrNewRNG(cfg.seed)

	switch cfg.preset {
	case MeshMicroscopeLab:
		mmcrBuildLab(cfg, rng, body, metal, stage, glass, light)
	case MeshMicroscopeAntique:
		mmcrBuildAntique(cfg, rng, body, metal, stage, glass, light)
	case MeshMicroscopeStereo:
		mmcrBuildStereo(cfg, rng, body, metal, stage, glass, light)
	case MeshMicroscopeElectron:
		mmcrBuildElectron(cfg, rng, body, metal, stage, glass, light)
	case MeshMicroscopeSciFi:
		mmcrBuildSciFi(cfg, rng, body, metal, stage, glass, light)
	}

	all := []*mmcrSubmesh{body, metal, stage, glass, light}
	bMin, bMax := mmcrCombinedBounds(all)
	rawH := bMax[1] - bMin[1]
	if rawH <= 1e-9 {
		return nil, MeshMicroscopeReport{}, fmt.Errorf("gen mesh microscope: preset %q produced degenerate geometry", cfg.preset)
	}

	targetHeight := cfg.height * cfg.scale
	uniformScale := targetHeight / rawH
	shiftY := -bMin[1]
	for _, sm := range all {
		sm.GroundAndScale(shiftY, uniformScale)
	}

	bMin, bMax = mmcrCombinedBounds(all)
	bMin = mmcrCleanVec3(bMin)
	bMax = mmcrCleanVec3(bMax)

	bodyMat := scenemodel.Material{
		Name:      "microscope_body",
		BaseColor: math3d.Vec4{X: cfg.bodyLin[0], Y: cfg.bodyLin[1], Z: cfg.bodyLin[2], W: 1},
		Metallic:  cfg.spec.bodyMetal,
		Roughness: cfg.spec.bodyRough,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}
	metalMat := scenemodel.Material{
		Name:      "microscope_metal",
		BaseColor: math3d.Vec4{X: cfg.metalLin[0], Y: cfg.metalLin[1], Z: cfg.metalLin[2], W: 1},
		Metallic:  cfg.spec.metalMetal,
		Roughness: cfg.spec.metalRough,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}
	stageMat := scenemodel.Material{
		Name:        "microscope_stage",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: cfg.stageLin[0], Y: cfg.stageLin[1], Z: cfg.stageLin[2], W: 1},
		Metallic:    cfg.spec.stageMetal,
		Roughness:   cfg.spec.stageRough,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaOpaque,
	}
	glassAlpha := float32(0.36)
	if cfg.preset == MeshMicroscopeSciFi {
		glassAlpha = 0.30
	}
	glassMat := scenemodel.Material{
		Name:        "microscope_glass",
		BaseColor:   math3d.Vec4{X: cfg.glassLin[0], Y: cfg.glassLin[1], Z: cfg.glassLin[2], W: glassAlpha},
		Metallic:    0.0,
		Roughness:   0.05,
		IOR:         1.52,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}
	g := cfg.spec.emissiveGain
	lightMat := scenemodel.Material{
		Name:      "microscope_light",
		BaseColor: math3d.Vec4{X: cfg.lightLin[0], Y: cfg.lightLin[1], Z: cfg.lightLin[2], W: 1},
		Metallic:  0.0,
		Roughness: 0.14,
		Emissive: math3d.Vec3{
			X: cfg.lightLin[0] * g,
			Y: cfg.lightLin[1] * g,
			Z: cfg.lightLin[2] * g,
		},
		AlphaMode: render3d.AlphaOpaque,
	}

	type mmcrBucket struct {
		name string
		sm   *mmcrSubmesh
		mat  scenemodel.Material
	}
	buckets := []mmcrBucket{
		{name: "microscope_body", sm: body, mat: bodyMat},
		{name: "microscope_metal", sm: metal, mat: metalMat},
		{name: "microscope_stage", sm: stage, mat: stageMat},
		{name: "microscope_glass", sm: glass, mat: glassMat},
		{name: "microscope_light", sm: light, mat: lightMat},
	}

	parts := make([]scenemodel.Part, 0, len(buckets))
	matNames := make(map[uint32]string, len(buckets))
	totalVerts := 0
	totalTris := 0
	nextID := uint32(1)
	for _, bk := range buckets {
		if len(bk.sm.indices) == 0 {
			continue
		}
		matNames[nextID] = bk.name
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.sm.positions,
				Normals:   bk.sm.normals,
				UVs:       bk.sm.uvs,
				Indices:   authorwinding.FaceOutward(bk.sm.positions, bk.sm.normals, bk.sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   bk.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	nodeName := "microscope_" + string(cfg.preset)
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshMicroscopeReport{}, fmt.Errorf("gen mesh microscope: build scene graph: %w", err)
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

	rep := MeshMicroscopeReport{
		Preset:     string(cfg.preset),
		Scale:      cfg.scale,
		Height:     targetHeight,
		Objectives: cfg.objectives,
		ArmAngle:   cfg.armAngle,
		Slide:      cfg.slide,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		BodyColor:  cfg.bodyHex,
		MetalColor: cfg.metalHex,
		StageColor: cfg.stageHex,
		GlassColor: cfg.glassHex,
		LightColor: cfg.lightHex,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  bMin,
		BoundsMax:  bMax,
	}
	return built, rep, nil
}

// WriteMeshMicroscopeGLB generates a procedural microscope prop and writes it atomically as a GLB file.
func WriteMeshMicroscopeGLB(outPath string, opts MeshMicroscopeOptions) (MeshMicroscopeReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshMicroscopeReport{}, errors.New("gen mesh microscope: output path is required")
	}

	built, rep, err := BuildMeshMicroscope(opts)
	if err != nil {
		return MeshMicroscopeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshMicroscopeReport{}, fmt.Errorf("gen mesh microscope: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMicroscopeReport{}, fmt.Errorf("gen mesh microscope: mkdir: %w", err)
	}
	if err := mmcrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMicroscopeReport{}, fmt.Errorf("gen mesh microscope: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Deterministic PRNG & Atomic Write ---

type mmcrRNG struct {
	state uint64
}

func mmcrNewRNG(seed int64) *mmcrRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mmcrRNG{state: s}
}

func (r *mmcrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmcrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func mmcrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mmcr-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

// --- Math & Submesh Primitives ---

type mmcrVec3 struct {
	x, y, z float64
}

func mmcrAdd(a, b mmcrVec3) mmcrVec3 { return mmcrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mmcrSub(a, b mmcrVec3) mmcrVec3 { return mmcrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mmcrScale(a mmcrVec3, s float64) mmcrVec3 { return mmcrVec3{a.x * s, a.y * s, a.z * s} }

func mmcrDot(a, b mmcrVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mmcrCross(a, b mmcrVec3) mmcrVec3 {
	return mmcrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mmcrLen(a mmcrVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mmcrUnit(a mmcrVec3) mmcrVec3 {
	l := mmcrLen(a)
	if l < mmcrNormEps {
		return mmcrVec3{0, 1, 0}
	}
	return mmcrVec3{a.x / l, a.y / l, a.z / l}
}

func mmcrRotX(p mmcrVec3, rad float64) mmcrVec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	return mmcrVec3{p.x, p.y*c - p.z*s, p.y*s + p.z*c}
}

func mmcrRotAroundX(p, pivot mmcrVec3, rad float64) mmcrVec3 {
	return mmcrAdd(pivot, mmcrRotX(mmcrSub(p, pivot), rad))
}

func mmcrOrthoBasis(axis mmcrVec3) (mmcrVec3, mmcrVec3, mmcrVec3) {
	w := mmcrUnit(axis)
	ref := mmcrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mmcrVec3{1, 0, 0}
	}
	u := mmcrUnit(mmcrCross(ref, w))
	v := mmcrUnit(mmcrCross(w, u))
	return u, v, w
}

type mmcrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmcrSubmesh) AddVertex(p, n mmcrVec3, u, v float64) uint32 {
	nn := mmcrUnit(n)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmcrSubmesh) AddFlatTri(p0, p1, p2 mmcrVec3, u0, v0, u1, v1, u2, v2 float64) {
	c := mmcrCross(mmcrSub(p1, p0), mmcrSub(p2, p0))
	if mmcrDot(c, c) < mmcrAreaEps {
		return
	}
	n := mmcrUnit(c)
	i0 := m.AddVertex(p0, n, u0, v0)
	i1 := m.AddVertex(p1, n, u1, v1)
	i2 := m.AddVertex(p2, n, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mmcrSubmesh) AddFlatQuad(p0, p1, p2, p3 mmcrVec3, u0, v0, u1, v1 float64) {
	m.AddFlatTri(p0, p1, p2, u0, v0, u1, v0, u1, v1)
	m.AddFlatTri(p0, p2, p3, u0, v0, u1, v1, u0, v1)
}

func (m *mmcrSubmesh) AddSmoothTri(p0, p1, p2, n0, n1, n2 mmcrVec3, u0, v0, u1, v1, u2, v2 float64) {
	c := mmcrCross(mmcrSub(p1, p0), mmcrSub(p2, p0))
	if mmcrDot(c, c) < mmcrAreaEps {
		return
	}
	avgN := mmcrAdd(mmcrAdd(n0, n1), n2)
	if mmcrDot(c, avgN) < 0 {
		p1, p2 = p2, p1
		n1, n2 = n2, n1
		u1, u2 = u2, u1
		v1, v2 = v2, v1
	}
	i0 := m.AddVertex(p0, n0, u0, v0)
	i1 := m.AddVertex(p1, n1, u1, v1)
	i2 := m.AddVertex(p2, n2, u2, v2)
	m.indices = append(m.indices, i0, i1, i2)
}

func (m *mmcrSubmesh) AddSmoothQuad(p0, p1, p2, p3, n0, n1, n2, n3 mmcrVec3, u0, v0, u1, v1 float64) {
	m.AddSmoothTri(p0, p1, p2, n0, n1, n2, u0, v0, u1, v0, u1, v1)
	m.AddSmoothTri(p0, p2, p3, n0, n2, n3, u0, v0, u1, v1, u0, v1)
}

func (m *mmcrSubmesh) GroundAndScale(shiftY, scale float64) {
	for i := range m.positions {
		m.positions[i].X = float32(float64(m.positions[i].X) * scale)
		m.positions[i].Y = float32((float64(m.positions[i].Y) + shiftY) * scale)
		m.positions[i].Z = float32(float64(m.positions[i].Z) * scale)
	}
}

func mmcrCombinedBounds(submeshes []*mmcrSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	any := false
	for _, sm := range submeshes {
		for _, p := range sm.positions {
			any = true
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mmcrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// mmcrAddBox adds an axis-aligned box centered at c with full dimensions (sx, sy, sz).
func mmcrAddBox(m *mmcrSubmesh, c mmcrVec3, sx, sy, sz float64) {
	mmcrAddOrientedBox(m, c, mmcrVec3{1, 0, 0}, mmcrVec3{0, 1, 0}, mmcrVec3{0, 0, 1}, sx, sy, sz)
}

// mmcrAddOrientedBox adds a box centered at c along orthonormal basis (ux, uy, uz) with full dimensions (sx, sy, sz).
func mmcrAddOrientedBox(m *mmcrSubmesh, c, ux, uy, uz mmcrVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-8 || hy <= 1e-8 || hz <= 1e-8 {
		return
	}
	vx := mmcrScale(ux, hx)
	vy := mmcrScale(uy, hy)
	vz := mmcrScale(uz, hz)

	pt := func(ax, ay, az float64) mmcrVec3 {
		return mmcrAdd(c, mmcrAdd(mmcrScale(vx, ax), mmcrAdd(mmcrScale(vy, ay), mmcrScale(vz, az))))
	}

	// +Z face
	m.AddFlatQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, 1, 1)
	// -Z face
	m.AddFlatQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, 1, 1)
	// +X face
	m.AddFlatQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, 1, 1)
	// -X face
	m.AddFlatQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, 1, 1)
	// +Y face
	m.AddFlatQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, 1, 1)
	// -Y face
	m.AddFlatQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, 1, 1)
}

// mmcrAddCylinder adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mmcrAddCylinder(m *mmcrSubmesh, p0, p1 mmcrVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mmcrSub(p1, p0)
	length := mmcrLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mmcrOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mmcrVec3, rad, angle float64) mmcrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mmcrAdd(base, mmcrAdd(mmcrScale(uAxis, rad*c), mmcrScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mmcrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mmcrAdd(mmcrScale(uAxis, c), mmcrScale(vAxis, s))
		return mmcrUnit(mmcrAdd(mmcrScale(radDir, nr), mmcrScale(wAxis, nw)))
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
			m.AddSmoothQuad(a, b, c, d, n0, n1, n1, n0, u0, 0, u1, 1)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mmcrScale(wAxis, -1)
		for s := 0; s < sides; s++ {
			t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
			pa := ringPt(p0, r0, t1)
			pb := ringPt(p0, r0, t0)
			m.AddSmoothTri(p0, pa, pb, nStart, nStart, nStart, 0.5, 0.5, 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1), 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0))
		}
	}
	if capEnd && r1 > 1e-6 {
		for s := 0; s < sides; s++ {
			t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
			pa := ringPt(p1, r1, t0)
			pb := ringPt(p1, r1, t1)
			m.AddSmoothTri(p1, pa, pb, wAxis, wAxis, wAxis, 0.5, 0.5, 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0), 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1))
		}
	}
}

type mmcrProfilePt struct {
	y float64
	r float64
}

// mmcrAddLathe revolves a vertical (y, r) profile around the vertical axis at (cx, cz).
func mmcrAddLathe(m *mmcrSubmesh, cx, cz float64, pts []mmcrProfilePt, sides int, capBottom, capTop bool) {
	if len(pts) < 2 || sides < 3 {
		return
	}
	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		totalArc += math.Hypot(pts[i].y-pts[i-1].y, pts[i].r-pts[i-1].r)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dy, dr := p1.y-p0.y, p1.r-p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < sides; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(sides)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
			u0 := float64(s) / float64(sides)
			u1 := float64(s+1) / float64(sides)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			a := mmcrVec3{cx + p0.r*c0, p0.y, cz + p0.r*s0}
			b := mmcrVec3{cx + p0.r*c1, p0.y, cz + p0.r*s1}
			c := mmcrVec3{cx + p1.r*c1, p1.y, cz + p1.r*s1}
			d := mmcrVec3{cx + p1.r*c0, p1.y, cz + p1.r*s0}
			n0 := mmcrUnit(mmcrVec3{nr * c0, ny, nr * s0})
			n1 := mmcrUnit(mmcrVec3{nr * c1, ny, nr * s1})
			m.AddSmoothQuad(a, d, c, b, n0, n0, n1, n1, u0, vCoords[i], u1, vCoords[i+1])
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		ctr := mmcrVec3{cx, y0, cz}
		n := mmcrVec3{0, -1, 0}
		for s := 0; s < sides; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(sides)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
			pa := mmcrVec3{cx + pts[0].r*math.Cos(t0), y0, cz + pts[0].r*math.Sin(t0)}
			pb := mmcrVec3{cx + pts[0].r*math.Cos(t1), y0, cz + pts[0].r*math.Sin(t1)}
			m.AddSmoothTri(ctr, pa, pb, n, n, n, 0.5, 0.5, 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0), 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1))
		}
	}
	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		ctr := mmcrVec3{cx, y1, cz}
		n := mmcrVec3{0, 1, 0}
		for s := 0; s < sides; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(sides)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
			pa := mmcrVec3{cx + last.r*math.Cos(t1), y1, cz + last.r*math.Sin(t1)}
			pb := mmcrVec3{cx + last.r*math.Cos(t0), y1, cz + last.r*math.Sin(t0)}
			m.AddSmoothTri(ctr, pa, pb, n, n, n, 0.5, 0.5, 0.5+0.5*math.Cos(t1), 0.5+0.5*math.Sin(t1), 0.5+0.5*math.Cos(t0), 0.5+0.5*math.Sin(t0))
		}
	}
}

// mmcrAddTorus builds a closed torus centered at center with symmetry normal along axis.
func mmcrAddTorus(m *mmcrSubmesh, center, axis mmcrVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mmcrOrthoBasis(axis)
	eval := func(a, b float64) (mmcrVec3, mmcrVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mmcrAdd(mmcrScale(uAxis, ca), mmcrScale(vAxis, sa))
		n := mmcrUnit(mmcrAdd(mmcrScale(radDir, cb), mmcrScale(wAxis, sb)))
		p := mmcrAdd(center, mmcrAdd(mmcrScale(radDir, majorR+minorR*cb), mmcrScale(wAxis, minorR*sb)))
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
			p00, n00 := eval(a0, b0)
			p10, n10 := eval(a1, b0)
			p11, n11 := eval(a1, b1)
			p01, n01 := eval(a0, b1)
			m.AddSmoothQuad(p00, p10, p11, p01, n00, n10, n11, n01, u0, v0, u1, v1)
		}
	}
}

// mmcrAddEllipsoid builds a smooth sphere/ellipsoid centered at center with semi-axes (rx, ry, rz).
func mmcrAddEllipsoid(m *mmcrSubmesh, center mmcrVec3, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 6 || vSegs < 4 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	eval := func(theta, phi float64) (mmcrVec3, mmcrVec3) {
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		nx, ny, nz := sp*ct, cp, sp*st
		p := mmcrVec3{center.x + rx*nx, center.y + ry*ny, center.z + rz*nz}
		n := mmcrUnit(mmcrVec3{nx / rx, ny / ry, nz / rz})
		return p, n
	}
	for j := 0; j < vSegs; j++ {
		phi0 := math.Pi * float64(j) / float64(vSegs)
		phi1 := math.Pi * float64(j+1) / float64(vSegs)
		v0 := float64(j) / float64(vSegs)
		v1 := float64(j+1) / float64(vSegs)
		for i := 0; i < uSegs; i++ {
			t0 := 2.0 * math.Pi * float64(i) / float64(uSegs)
			t1 := 2.0 * math.Pi * float64(i+1) / float64(uSegs)
			u0 := float64(i) / float64(uSegs)
			u1 := float64(i+1) / float64(uSegs)
			p00, n00 := eval(t0, phi0)
			p10, n10 := eval(t1, phi0)
			p11, n11 := eval(t1, phi1)
			p01, n01 := eval(t0, phi1)
			m.AddSmoothQuad(p00, p01, p11, p10, n00, n01, n11, n10, u0, v0, u1, v1)
		}
	}
}

// mmcrAddRectSweep sweeps a rectangular cross-section (width along X, depth along spine normal in YZ plane) along a 3D spine.
func mmcrAddRectSweep(m *mmcrSubmesh, pts []mmcrVec3, widths, depths []float64, capStart, capEnd bool) {
	n := len(pts)
	if n < 2 || len(widths) != n || len(depths) != n {
		return
	}
	right := mmcrVec3{1, 0, 0}
	rings := make([][4]mmcrVec3, n)
	tangents := make([]mmcrVec3, n)

	for i := 0; i < n; i++ {
		var t mmcrVec3
		switch {
		case i == 0:
			t = mmcrSub(pts[1], pts[0])
		case i == n-1:
			t = mmcrSub(pts[n-1], pts[n-2])
		default:
			t = mmcrSub(pts[i+1], pts[i-1])
		}
		t = mmcrUnit(t)
		tangents[i] = t
		up := mmcrUnit(mmcrCross(right, t))
		hw := widths[i] * 0.5
		hd := depths[i] * 0.5
		p := pts[i]
		rings[i] = [4]mmcrVec3{
			mmcrAdd(p, mmcrAdd(mmcrScale(right, -hw), mmcrScale(up, -hd))),
			mmcrAdd(p, mmcrAdd(mmcrScale(right, hw), mmcrScale(up, -hd))),
			mmcrAdd(p, mmcrAdd(mmcrScale(right, hw), mmcrScale(up, hd))),
			mmcrAdd(p, mmcrAdd(mmcrScale(right, -hw), mmcrScale(up, hd))),
		}
	}

	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		r0, r1 := rings[i], rings[i+1]
		for f := 0; f < 4; f++ {
			fn := (f + 1) % 4
			u0 := float64(f) / 4.0
			u1 := float64(f+1) / 4.0
			m.AddFlatQuad(r0[fn], r0[f], r1[f], r1[fn], u1, v0, u0, v1)
		}
	}
	if capStart {
		r := rings[0]
		m.AddFlatQuad(r[0], r[3], r[2], r[1], 0, 0, 1, 1)
	}
	if capEnd {
		r := rings[n-1]
		m.AddFlatQuad(r[0], r[1], r[2], r[3], 0, 0, 1, 1)
	}
}

// mmcrAddTubeSweep sweeps a circular pipe along a 3D polyline.
func mmcrAddTubeSweep(m *mmcrSubmesh, pts []mmcrVec3, radius float64, sides int, capStart, capEnd bool) {
	if len(pts) < 2 || radius <= 0 || sides < 4 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mmcrAddCylinder(m, pts[i], pts[i+1], radius, radius, sides, 0, false, i == 0 && capStart, i == len(pts)-2 && capEnd)
		if i > 0 {
			mmcrAddEllipsoid(m, pts[i], radius*1.01, radius*1.01, radius*1.01, sides, max(4, sides/2))
		}
	}
}

// mmcrAddFocusKnob adds a coaxial coarse + fine focus knob pair along axis.
func mmcrAddFocusKnob(body, metal, stage *mmcrSubmesh, origin, axis mmcrVec3, rCoarse, length float64, sides int) {
	d := mmcrUnit(axis)
	p0 := origin
	p1 := mmcrAdd(p0, mmcrScale(d, length*0.25))
	p2 := mmcrAdd(p0, mmcrScale(d, length*0.65))
	p3 := mmcrAdd(p0, mmcrScale(d, length*0.72))
	p4 := mmcrAdd(p0, mmcrScale(d, length))

	mmcrAddCylinder(body, p0, p1, rCoarse*0.58, rCoarse*0.62, sides, 0, false, false, true)
	mmcrAddCylinder(stage, p1, p2, rCoarse, rCoarse*0.96, sides, 0, false, true, true)
	mmcrAddCylinder(metal, p2, p3, rCoarse*0.72, rCoarse*0.72, sides, 0, false, true, true)
	mmcrAddCylinder(metal, p3, p4, rCoarse*0.52, rCoarse*0.48, sides, 0, false, true, true)
}

// mmcrAddSlideAndClips adds a glass specimen slide, cover slip, and twin metallic spring clips on top of stageY.
func mmcrAddSlideAndClips(glass, metal *mmcrSubmesh, cx, stageY, cz, width, depth float64) {
	slideH := 0.0022
	// Main rectangular glass microscope slide.
	mmcrAddBox(glass, mmcrVec3{cx, stageY + slideH*0.5, cz}, width, slideH, depth)
	// Thin central cover slip.
	mmcrAddBox(glass, mmcrVec3{cx, stageY + slideH + 0.0008, cz}, depth*0.85, 0.0012, depth*0.85)

	// Twin flexible steel spring clips pinning the slide corners.
	for _, sign := range []float64{-1, 1} {
		xPin := cx + sign*width*0.36
		zBack := cz - depth*0.72
		mmcrAddCylinder(metal, mmcrVec3{xPin, stageY, zBack}, mmcrVec3{xPin, stageY + 0.006, zBack}, 0.0032, 0.0032, 8, 0, false, false, true)
		mmcrAddBox(metal, mmcrVec3{xPin, stageY + slideH + 0.0025, cz - depth*0.28}, 0.0055, 0.0014, depth*0.92)
		mmcrAddBox(metal, mmcrVec3{xPin, stageY + slideH + 0.0038, cz + depth*0.16}, 0.0065, 0.0014, 0.008)
	}
}

// mmcrAddObjectiveTurret builds a revolving nosepiece turret with N angled objective barrels and recessed optical lenses.
func mmcrAddObjectiveTurret(body, metal, stage, glass *mmcrSubmesh, center mmcrVec3, count int, turretR, barrelLen, barrelR float64, sides int, rng *mmcrRNG) {
	// Upper revolving knurled turret housing.
	mmcrAddCylinder(stage, mmcrVec3{center.x, center.y + 0.016, center.z}, mmcrVec3{center.x, center.y + 0.005, center.z}, turretR*0.90, turretR*1.05, sides, 0, false, true, true)
	mmcrAddCylinder(body, mmcrVec3{center.x, center.y + 0.006, center.z}, mmcrVec3{center.x, center.y - 0.008, center.z}, turretR*1.02, turretR*0.78, sides, 0, false, true, true)

	objSegs := max(8, min(16, sides))
	// First objective points straight down (active optical axis); remaining objectives fan outward around the turret.
	for i := 0; i < count; i++ {
		magScale := 0.74 + 0.34*float64(i)/math.Max(1, float64(count-1))
		if count == 1 {
			magScale = 1.0
		}
		curLen := barrelLen * magScale * (0.97 + rng.Float64()*0.06)
		var basePt, dir mmcrVec3
		if i == 0 {
			basePt = mmcrVec3{center.x, center.y - 0.006, center.z}
			dir = mmcrVec3{0, -1, 0}
		} else {
			az := 2.0 * math.Pi * float64(i) / float64(count)
			if count == 2 {
				az = math.Pi * 0.65
			}
			radial := mmcrVec3{math.Cos(az), 0, math.Sin(az)}
			basePt = mmcrAdd(mmcrVec3{center.x, center.y - 0.004, center.z}, mmcrScale(radial, turretR*0.54))
			dir = mmcrUnit(mmcrAdd(mmcrVec3{0, -0.82, 0}, mmcrScale(radial, 0.57)))
		}
		p0 := basePt
		p1 := mmcrAdd(p0, mmcrScale(dir, curLen*0.18))
		p2 := mmcrAdd(p0, mmcrScale(dir, curLen*0.30))
		p3 := mmcrAdd(p0, mmcrScale(dir, curLen*0.76))
		p4 := mmcrAdd(p0, mmcrScale(dir, curLen))

		// Collar, color-coded/knurled band, chrome barrel, tapered nose tip, and glass lens.
		mmcrAddCylinder(metal, p0, p1, barrelR*1.08, barrelR*1.05, objSegs, 0, false, true, true)
		mmcrAddCylinder(stage, p1, p2, barrelR*1.12, barrelR*1.12, objSegs, 0, false, true, true)
		mmcrAddCylinder(metal, p2, p3, barrelR, barrelR*0.94, objSegs, 0, false, true, true)
		mmcrAddCylinder(metal, p3, p4, barrelR*0.92, barrelR*0.60, objSegs, 0, false, true, true)
		mmcrAddEllipsoid(glass, mmcrAdd(p4, mmcrScale(dir, 0.001)), barrelR*0.48, barrelR*0.48, barrelR*0.48, max(8, objSegs/2), 6)
	}
}

// --- Preset 1: Modern Clinical Binocular Compound Microscope ("lab") ---

func mmcrBuildLab(cfg mmcrNormalizedOpts, rng *mmcrRNG, body, metal, stage, glass, light *mmcrSubmesh) {
	segs := cfg.segments
	tiltRad := cfg.armAngle * math.Pi / 180.0
	jitter := 1.0 + (rng.Float64()-0.5)*0.02

	// Weighted ergonomic illuminator base with 4 rubber feet.
	for _, sx := range []float64{-0.072, 0.072} {
		for _, sz := range []float64{-0.095, 0.095} {
			mmcrAddCylinder(stage, mmcrVec3{sx, 0, sz}, mmcrVec3{sx, 0.008, sz}, 0.014, 0.012, 12, 0, false, true, true)
		}
	}
	// Main lower white-enameled base body + sloped front deck.
	mmcrAddBox(body, mmcrVec3{0, 0.026, -0.005}, 0.175*jitter, 0.038, 0.235)
	mmcrAddBox(body, mmcrVec3{0, 0.050, -0.045}, 0.140, 0.022, 0.145)
	// Side dimmer wheel on base.
	mmcrAddCylinder(stage, mmcrVec3{0.086, 0.026, 0.045}, mmcrVec3{0.096, 0.026, 0.045}, 0.012, 0.011, 14, 0, false, true, true)

	// Bottom LED illuminator lamp & substage condenser lens.
	lampZ := 0.045
	mmcrAddCylinder(stage, mmcrVec3{0, 0.045, lampZ}, mmcrVec3{0, 0.058, lampZ}, 0.032, 0.028, segs, 0, false, true, true)
	mmcrAddCylinder(light, mmcrVec3{0, 0.056, lampZ}, mmcrVec3{0, 0.062, lampZ}, 0.022, 0.020, segs, 0, false, false, true)
	mmcrAddEllipsoid(glass, mmcrVec3{0, 0.063, lampZ}, 0.021, 0.005, 0.021, segs, 6)

	// Substage Abbe condenser cylinder + aperture lever.
	mmcrAddCylinder(stage, mmcrVec3{0, 0.105, lampZ}, mmcrVec3{0, 0.132, lampZ}, 0.028, 0.030, segs, 0, false, true, true)
	mmcrAddEllipsoid(glass, mmcrVec3{0, 0.133, lampZ}, 0.018, 0.004, 0.018, segs, 6)
	mmcrAddCylinder(metal, mmcrVec3{0.024, 0.118, lampZ}, mmcrVec3{0.046, 0.118, lampZ + 0.010}, 0.003, 0.0025, 8, 0, false, true, true)

	// C-shaped curved stand arm swept from rear of base up and forward over the optical axis.
	armPivot := mmcrVec3{0, 0.075, -0.075}
	rawArm := []mmcrVec3{
		{0, 0.052, -0.072},
		{0, 0.105, -0.092},
		{0, 0.168, -0.098},
		{0, 0.225, -0.082},
		{0, 0.268, -0.044},
		{0, 0.285, 0.018},
		{0, 0.282, 0.052},
	}
	armW := []float64{0.074, 0.064, 0.056, 0.052, 0.050, 0.054, 0.056}
	armD := []float64{0.052, 0.048, 0.044, 0.042, 0.042, 0.040, 0.036}
	armPts := make([]mmcrVec3, len(rawArm))
	for i, p := range rawArm {
		if i == 0 {
			armPts[i] = p
		} else {
			armPts[i] = mmcrRotAroundX(p, armPivot, tiltRad*0.35)
		}
	}
	mmcrAddRectSweep(body, armPts, armW, armD, true, true)

	// Dual coaxial coarse + fine focus knobs on left and right of lower arm.
	for _, sign := range []float64{-1, 1} {
		mmcrAddFocusKnob(body, metal, stage, mmcrVec3{sign * 0.032, 0.112, -0.082}, mmcrVec3{sign, 0, 0}, 0.024, 0.034, segs)
	}

	// Flat matte-black mechanical specimen stage with cantilevered bracket & X/Y translation knobs.
	stageY := 0.148
	mmcrAddBox(metal, mmcrVec3{0, stageY - 0.014, -0.032}, 0.036, 0.026, 0.075)
	mmcrAddBox(stage, mmcrVec3{0, stageY - 0.005, lampZ}, 0.132, 0.010, 0.122)
	// Vernier slide rail along rear edge of stage.
	mmcrAddBox(metal, mmcrVec3{0, stageY + 0.002, lampZ - 0.052}, 0.116, 0.006, 0.012)
	// Coaxial X/Y stage control shaft hanging from right side.
	mmcrAddCylinder(metal, mmcrVec3{0.058, stageY - 0.008, lampZ - 0.012}, mmcrVec3{0.058, stageY - 0.065, lampZ - 0.012}, 0.0045, 0.0045, 10, 0, false, true, true)
	mmcrAddCylinder(stage, mmcrVec3{0.058, stageY - 0.055, lampZ - 0.012}, mmcrVec3{0.058, stageY - 0.072, lampZ - 0.012}, 0.009, 0.0085, 12, 0, false, true, true)

	if cfg.slide {
		mmcrAddSlideAndClips(glass, metal, 0, stageY, lampZ, 0.076, 0.026)
	}

	// Revolving objective turret mounted below the upper arm tip.
	headAnchor := armPts[len(armPts)-1]
	turretCenter := mmcrVec3{0, headAnchor.y - 0.026, lampZ}
	mmcrAddObjectiveTurret(body, metal, stage, glass, turretCenter, cfg.objectives, 0.034, 0.056, 0.010, segs, rng)

	// Siedentopf binocular viewing head + angled twin ocular eyepiece tubes.
	headBase := mmcrVec3{0, headAnchor.y + 0.014, headAnchor.z - 0.010}
	headTilt := 0.58 + tiltRad*0.65
	uy := mmcrVec3{0, math.Cos(headTilt), math.Sin(headTilt)}
	uz := mmcrVec3{0, -math.Sin(headTilt), math.Cos(headTilt)}
	ux := mmcrVec3{1, 0, 0}
	mmcrAddOrientedBox(body, mmcrAdd(headBase, mmcrScale(uz, 0.022)), ux, uy, uz, 0.078, 0.044, 0.082)
	mmcrAddCylinder(metal, mmcrVec3{0, headAnchor.y + 0.002, headAnchor.z - 0.008}, mmcrVec3{0, headAnchor.y + 0.018, headAnchor.z - 0.008}, 0.024, 0.024, segs, 0, false, true, true)

	// Twin diverging ocular eyepiece tubes pointing up and toward the viewer (+Z, +Y).
	eyeDirBase := mmcrUnit(mmcrVec3{0, math.Sin(0.72 - tiltRad*0.5), math.Cos(0.72 - tiltRad*0.5)})
	for _, sign := range []float64{-1, 1} {
		epStart := mmcrAdd(headBase, mmcrVec3{sign * 0.026, 0.016, 0.042})
		epDir := mmcrUnit(mmcrAdd(eyeDirBase, mmcrVec3{sign * 0.06, 0, 0}))
		epMid := mmcrAdd(epStart, mmcrScale(epDir, 0.056))
		epEnd := mmcrAdd(epStart, mmcrScale(epDir, 0.076))
		mmcrAddCylinder(metal, epStart, epMid, 0.0135, 0.0125, segs, 0, false, true, true)
		mmcrAddCylinder(stage, epMid, epEnd, 0.0155, 0.0165, segs, 0, false, true, true)
		mmcrAddEllipsoid(glass, mmcrAdd(epEnd, mmcrScale(epDir, -0.002)), 0.011, 0.011, 0.011, max(8, segs/2), 6)
	}
}

// --- Preset 2: 19th-Century Victorian Lacquered-Brass Monocular Microscope ("antique") ---

func mmcrBuildAntique(cfg mmcrNormalizedOpts, rng *mmcrRNG, body, metal, stage, glass, light *mmcrSubmesh) {
	segs := cfg.segments
	tiltRad := (12.0 + cfg.armAngle) * math.Pi / 180.0

	// Heavy matte-black cast-iron horseshoe foot (swept U-curve at Y = 0..0.022).
	footSegs := max(10, segs/2)
	footPts := make([]mmcrVec3, 0, footSegs+1)
	footW := make([]float64, 0, footSegs+1)
	footD := make([]float64, 0, footSegs+1)
	for i := 0; i <= footSegs; i++ {
		t := float64(i) / float64(footSegs)
		a := -math.Pi*0.72 + t*math.Pi*1.44
		r := 0.072
		px := r * math.Sin(a)
		pz := -0.025 + r*math.Cos(a)*1.15
		footPts = append(footPts, mmcrVec3{px, 0.011, pz})
		w := 0.024 + 0.010*(1.0-math.Abs(2.0*t-1.0))
		footW = append(footW, w)
		footD = append(footD, 0.022)
	}
	// Build horseshoe using cylindrical segments along the U-arch for clean 3D silhouette.
	for i := 0; i < len(footPts)-1; i++ {
		mmcrAddCylinder(stage, footPts[i], footPts[i+1], 0.013, 0.013, 10, 0, false, i == 0, i == len(footPts)-2)
	}
	// Central rear heel plinth on horseshoe foot.
	mmcrAddCylinder(stage, mmcrVec3{0, 0.0, -0.068}, mmcrVec3{0, 0.032, -0.068}, 0.028, 0.022, segs, 0, false, true, true)

	// Twin upright brass trunnion pillars + inclination hinge pin.
	hinge := mmcrVec3{0, 0.088, -0.068}
	for _, sign := range []float64{-1, 1} {
		mmcrAddCylinder(metal, mmcrVec3{sign * 0.016, 0.028, -0.068}, mmcrVec3{sign * 0.016, 0.094, -0.068}, 0.0075, 0.0065, 12, 0, false, true, true)
	}
	mmcrAddCylinder(metal, mmcrVec3{-0.028, hinge.y, hinge.z}, mmcrVec3{0.028, hinge.y, hinge.z}, 0.0065, 0.0065, 12, 0, false, true, true)
	// Decorative brass inclination lock thumbscrew.
	mmcrAddCylinder(metal, mmcrVec3{0.026, hinge.y, hinge.z}, mmcrVec3{0.038, hinge.y, hinge.z}, 0.012, 0.012, 14, 0, false, true, true)

	rot := func(p mmcrVec3) mmcrVec3 {
		return mmcrRotAroundX(p, hinge, tiltRad)
	}

	// Curved Victorian lacquered-brass limb sweeping up from the inclination hinge.
	limbRaw := []mmcrVec3{
		{0, 0.086, -0.068},
		{0, 0.132, -0.080},
		{0, 0.185, -0.072},
		{0, 0.228, -0.038},
		{0, 0.242, 0.008},
	}
	limbPts := make([]mmcrVec3, len(limbRaw))
	for i, p := range limbRaw {
		limbPts[i] = rot(p)
	}
	mmcrAddRectSweep(body, limbPts,
		[]float64{0.022, 0.020, 0.019, 0.020, 0.024},
		[]float64{0.022, 0.024, 0.022, 0.020, 0.020}, true, true)

	// Substage pivoted concave reflector mirror on U-shaped brass gimbal fork.
	mirrorC := rot(mmcrVec3{0, 0.072, 0.014})
	mmcrAddCylinder(metal, rot(mmcrVec3{0, 0.125, -0.018}), rot(mmcrVec3{0, 0.068, 0.004}), 0.0045, 0.0045, 10, 0, false, true, true)
	mirrorAxis := mmcrUnit(mmcrRotX(mmcrVec3{0, 0.85, 0.52}, tiltRad))
	mmcrAddTorus(metal, mirrorC, mirrorAxis, 0.024, 0.0032, segs, 8)
	mmcrAddCylinder(metal, mmcrAdd(mirrorC, mmcrScale(mirrorAxis, -0.004)), mmcrAdd(mirrorC, mmcrScale(mirrorAxis, 0.001)), 0.023, 0.023, segs, 0, false, true, true)
	mmcrAddCylinder(glass, mmcrAdd(mirrorC, mmcrScale(mirrorAxis, 0.001)), mmcrAdd(mirrorC, mmcrScale(mirrorAxis, 0.003)), 0.021, 0.021, segs, 0, false, false, true)
	// Warm candlelight reflection highlight on the substage condenser iris.
	mmcrAddCylinder(light, rot(mmcrVec3{0, 0.122, 0.014}), rot(mmcrVec3{0, 0.126, 0.014}), 0.011, 0.011, segs, 0, false, true, true)

	// Square matte-black vulcanite specimen stage.
	stageC := rot(mmcrVec3{0, 0.132, 0.014})
	uX := mmcrVec3{1, 0, 0}
	uY := mmcrRotX(mmcrVec3{0, 1, 0}, tiltRad)
	uZ := mmcrRotX(mmcrVec3{0, 0, 1}, tiltRad)
	mmcrAddOrientedBox(stage, stageC, uX, uY, uZ, 0.098, 0.008, 0.098)
	if cfg.slide {
		slideC := mmcrAdd(stageC, mmcrScale(uY, 0.0052))
		mmcrAddOrientedBox(glass, slideC, uX, uY, uZ, 0.068, 0.0022, 0.024)
		for _, sign := range []float64{-1, 1} {
			clipP := mmcrAdd(slideC, mmcrAdd(mmcrScale(uX, sign*0.025), mmcrScale(uY, 0.002)))
			mmcrAddOrientedBox(metal, clipP, uX, uY, uZ, 0.005, 0.0014, 0.032)
		}
	}

	// Rack-and-pinion dovetail slide + large knurled brass thumbwheels.
	rackBot := rot(mmcrVec3{0, 0.185, -0.014})
	rackTop := rot(mmcrVec3{0, 0.278, -0.014})
	mmcrAddCylinder(metal, rackBot, rackTop, 0.008, 0.008, 6, 0, true, true, true)
	wheelC := rot(mmcrVec3{0, 0.236, -0.016})
	mmcrAddCylinder(metal, mmcrAdd(wheelC, mmcrVec3{-0.044, 0, 0}), mmcrAdd(wheelC, mmcrVec3{0.044, 0, 0}), 0.0045, 0.0045, 10, 0, false, true, true)
	for _, sign := range []float64{-1, 1} {
		mmcrAddCylinder(metal,
			mmcrAdd(wheelC, mmcrVec3{sign * 0.034, 0, 0}),
			mmcrAdd(wheelC, mmcrVec3{sign * 0.046, 0, 0}),
			0.022, 0.022, segs, 0, false, true, true)
	}

	// Tall lathed lacquered-brass monocular optical body tube + drawtube + flared eyepiece.
	tubeBot := rot(mmcrVec3{0, 0.192, 0.014})
	tubeMid := rot(mmcrVec3{0, 0.305, 0.014})
	drawTop := rot(mmcrVec3{0, 0.342, 0.014})
	eyeTop := rot(mmcrVec3{0, 0.362, 0.014})
	mmcrAddCylinder(body, tubeBot, tubeMid, 0.021, 0.021, segs, 0, false, true, true)
	mmcrAddCylinder(metal, mmcrAdd(tubeBot, mmcrScale(uY, 0.008)), mmcrAdd(tubeBot, mmcrScale(uY, 0.018)), 0.0235, 0.0235, segs, 0, false, true, true)
	mmcrAddCylinder(metal, mmcrAdd(tubeMid, mmcrScale(uY, -0.006)), mmcrAdd(tubeMid, mmcrScale(uY, 0.006)), 0.024, 0.022, segs, 0, false, true, true)
	mmcrAddCylinder(metal, tubeMid, drawTop, 0.0155, 0.0155, segs, 0, false, true, true)
	mmcrAddCylinder(body, drawTop, eyeTop, 0.017, 0.022, segs, 0, false, true, true)
	mmcrAddEllipsoid(glass, mmcrAdd(eyeTop, mmcrScale(uY, -0.002)), 0.014, 0.006, 0.014, max(8, segs/2), 6)

	// Brass nosepiece with configurable objective barrels.
	mmcrAddObjectiveTurret(body, metal, stage, glass, mmcrAdd(tubeBot, mmcrScale(uY, -0.004)), cfg.objectives, 0.024, 0.042, 0.0085, segs, rng)
}

// --- Preset 3: Dual-Path Industrial Stereo Dissecting Microscope ("stereo") ---

func mmcrBuildStereo(cfg mmcrNormalizedOpts, rng *mmcrRNG, body, metal, stage, glass, light *mmcrSubmesh) {
	segs := cfg.segments
	tiltRad := cfg.armAngle * math.Pi / 180.0

	// Wide heavy industrial baseplate with chamfered white skirt and dark inspection stage pad.
	mmcrAddBox(body, mmcrVec3{0, 0.014, 0}, 0.250, 0.028, 0.290)
	mmcrAddBox(stage, mmcrVec3{0, 0.030, 0.025}, 0.210, 0.006, 0.200)
	// Frosted circular glass inspection insert in baseplate center.
	mmcrAddCylinder(glass, mmcrVec3{0, 0.032, 0.040}, mmcrVec3{0, 0.036, 0.040}, 0.048, 0.048, segs, 0, false, true, true)
	if cfg.slide {
		mmcrAddSlideAndClips(glass, metal, 0, 0.036, 0.040, 0.072, 0.026)
	}

	// Rear vertical solid chrome pillar post + mounting flange + safety stop collar.
	postZ := -0.105
	mmcrAddCylinder(stage, mmcrVec3{0, 0.028, postZ}, mmcrVec3{0, 0.046, postZ}, 0.028, 0.024, segs, 0, false, true, true)
	mmcrAddCylinder(metal, mmcrVec3{0, 0.044, postZ}, mmcrVec3{0, 0.365, postZ}, 0.016, 0.016, segs, 0, false, false, true)
	mmcrAddCylinder(stage, mmcrVec3{0, 0.195, postZ}, mmcrVec3{0, 0.212, postZ}, 0.022, 0.022, segs, 0, false, true, true)

	// Rack-and-pinion focusing carrier block on the pillar + dual focus knobs.
	carrierY := 0.255
	mmcrAddBox(body, mmcrVec3{0, carrierY, postZ + 0.014}, 0.056, 0.068, 0.064)
	for _, sign := range []float64{-1, 1} {
		mmcrAddFocusKnob(body, metal, stage, mmcrVec3{sign * 0.028, carrierY, postZ + 0.010}, mmcrVec3{sign, 0, 0}, 0.022, 0.036, segs)
	}

	// Horizontal cantilevered support arm extending forward to the optical pod.
	armPivot := mmcrVec3{0, carrierY, postZ + 0.040}
	podCenter := mmcrRotAroundX(mmcrVec3{0, carrierY - 0.005, 0.040}, armPivot, tiltRad*0.4)
	mmcrAddCylinder(metal, armPivot, mmcrVec3{0, podCenter.y, podCenter.z - 0.035}, 0.014, 0.014, 14, 0, false, true, true)
	mmcrAddTorus(stage, mmcrVec3{0, podCenter.y, podCenter.z}, mmcrVec3{0, 1, 0}, 0.042, 0.008, segs, 8)

	// Wide dual-path stereo zoom optical pod with side zoom drums.
	mmcrAddCylinder(body, mmcrVec3{0, podCenter.y - 0.048, podCenter.z}, mmcrVec3{0, podCenter.y + 0.048, podCenter.z}, 0.038, 0.044, segs, 0, false, true, true)
	for _, sign := range []float64{-1, 1} {
		mmcrAddCylinder(stage, mmcrVec3{sign * 0.038, podCenter.y + 0.006, podCenter.z}, mmcrVec3{sign * 0.058, podCenter.y + 0.006, podCenter.z}, 0.016, 0.015, 16, 0, false, true, true)
		mmcrAddCylinder(metal, mmcrVec3{sign * 0.056, podCenter.y + 0.006, podCenter.z}, mmcrVec3{sign * 0.062, podCenter.y + 0.006, podCenter.z}, 0.012, 0.011, 14, 0, false, false, true)
	}

	// Twin (or configured N) stereo objective lenses under the pod.
	for i := 0; i < cfg.objectives; i++ {
		var ox, oz float64
		if cfg.objectives == 1 {
			ox, oz = 0, podCenter.z
		} else if cfg.objectives == 2 {
			ox = (float64(i)*2 - 1) * 0.015
			oz = podCenter.z
		} else {
			a := 2.0 * math.Pi * float64(i) / float64(cfg.objectives)
			ox = 0.018 * math.Cos(a)
			oz = podCenter.z + 0.018*math.Sin(a)
		}
		p0 := mmcrVec3{ox, podCenter.y - 0.046, oz}
		p1 := mmcrVec3{ox, podCenter.y - 0.072, oz}
		mmcrAddCylinder(metal, p0, p1, 0.011, 0.010, max(10, segs/2), 0, false, true, true)
		mmcrAddEllipsoid(glass, mmcrVec3{ox, p1.y - 0.001, oz}, 0.0085, 0.003, 0.0085, 10, 6)
	}

	// Suspended circular LED ring illuminator surrounding the lower objective pod.
	ringY := podCenter.y - 0.064
	mmcrAddTorus(stage, mmcrVec3{0, ringY + 0.006, podCenter.z}, mmcrVec3{0, 1, 0}, 0.044, 0.009, segs, 10)
	mmcrAddTorus(light, mmcrVec3{0, ringY - 0.002, podCenter.z}, mmcrVec3{0, 1, 0}, 0.042, 0.0055, segs, 8)
	// Power cord from ring light back to post.
	mmcrAddTubeSweep(stage, []mmcrVec3{
		{0, ringY + 0.006, podCenter.z - 0.044},
		{0.025, ringY + 0.002, -0.045},
		{0.018, ringY - 0.012, postZ + 0.010},
	}, 0.0035, 8, true, true)

	// Angled 45-degree binocular head + twin stereo eyepiece tubes.
	headBase := mmcrVec3{0, podCenter.y + 0.052, podCenter.z}
	mmcrAddBox(body, mmcrVec3{0, headBase.y + 0.022, headBase.z + 0.012}, 0.094, 0.048, 0.088)
	eyeDir := mmcrUnit(mmcrVec3{0, math.Sin(0.76 - tiltRad*0.5), math.Cos(0.76 - tiltRad*0.5)})
	for _, sign := range []float64{-1, 1} {
		epStart := mmcrVec3{sign * 0.028, headBase.y + 0.026, headBase.z + 0.044}
		epMid := mmcrAdd(epStart, mmcrScale(eyeDir, 0.054))
		epEnd := mmcrAdd(epStart, mmcrScale(eyeDir, 0.074))
		mmcrAddCylinder(metal, epStart, epMid, 0.0145, 0.0135, segs, 0, false, true, true)
		mmcrAddCylinder(stage, epMid, epEnd, 0.017, 0.018, segs, 0, false, true, true)
		mmcrAddEllipsoid(glass, mmcrAdd(epEnd, mmcrScale(eyeDir, -0.002)), 0.012, 0.012, 0.012, max(8, segs/2), 6)
	}
	_ = rng
}

// --- Preset 4: Floor-Standing Scanning Electron Microscope ("electron") ---

func mmcrBuildElectron(cfg mmcrNormalizedOpts, rng *mmcrRNG, body, metal, stage, glass, light *mmcrSubmesh) {
	segs := cfg.segments
	tiltRad := cfg.armAngle * math.Pi / 180.0

	// Vibration-isolated steel floor plinth + lower equipment cabinet (1.85m canonical).
	mmcrAddBox(stage, mmcrVec3{0, 0.045, 0}, 0.92, 0.090, 0.82)
	mmcrAddBox(body, mmcrVec3{0, 0.440, 0}, 0.98, 0.720, 0.86)
	// Front dark recessed control panel & access door seam.
	mmcrAddBox(stage, mmcrVec3{0, 0.420, 0.432}, 0.84, 0.560, 0.016)
	mmcrAddBox(metal, mmcrVec3{-0.36, 0.460, 0.444}, 0.018, 0.140, 0.018)
	// Status indicator LED strip on cabinet front.
	mmcrAddBox(light, mmcrVec3{0.26, 0.640, 0.444}, 0.16, 0.018, 0.010)

	// Heavy stainless-steel vacuum specimen chamber sitting atop the cabinet.
	colX, colZ := -0.14, -0.04
	chamberProfile := []mmcrProfilePt{
		{y: 0.80, r: 0.25},
		{y: 0.84, r: 0.27},
		{y: 0.86, r: 0.24},
		{y: 1.12, r: 0.24},
		{y: 1.14, r: 0.27},
		{y: 1.18, r: 0.26},
		{y: 1.20, r: 0.19},
	}
	mmcrAddLathe(metal, colX, colZ, chamberProfile, segs, true, true)

	// Front circular bolted vacuum viewport + glass inspection window (and optional specimen stub inside).
	vpOrig := mmcrVec3{colX, 0.98, colZ + 0.23}
	vpEnd := mmcrVec3{colX, 0.98, colZ + 0.29}
	mmcrAddCylinder(metal, vpOrig, vpEnd, 0.088, 0.088, segs, 0, false, false, true)
	mmcrAddCylinder(glass, mmcrVec3{colX, 0.98, colZ + 0.285}, mmcrVec3{colX, 0.98, colZ + 0.296}, 0.068, 0.068, segs, 0, false, false, true)
	if cfg.slide {
		// Metallic SEM specimen stub visible behind the viewport.
		mmcrAddCylinder(metal, mmcrVec3{colX, 0.94, colZ + 0.255}, mmcrVec3{colX, 0.98, colZ + 0.255}, 0.024, 0.024, 12, 0, false, true, true)
	}

	// Tall multi-stage vertical electron-optics column with bolted ConFlat flanges & magnetic lenses.
	colProfile := []mmcrProfilePt{
		{y: 1.20, r: 0.145},
		{y: 1.23, r: 0.175},
		{y: 1.25, r: 0.175},
		{y: 1.27, r: 0.130},
		{y: 1.44, r: 0.128},
		{y: 1.46, r: 0.162},
		{y: 1.48, r: 0.162},
		{y: 1.50, r: 0.118},
		{y: 1.66, r: 0.112},
		{y: 1.68, r: 0.140},
		{y: 1.71, r: 0.135},
		{y: 1.74, r: 0.095},
		{y: 1.80, r: 0.088},
		{y: 1.85, r: 0.045},
	}
	mmcrAddLathe(body, colX, colZ, colProfile, segs, false, true)

	// Bolted flange collars and magnetic-lens cooling rings (scaled by objectives count for extra detector ports).
	for _, fy := range []float64{1.24, 1.47, 1.69} {
		mmcrAddTorus(metal, mmcrVec3{colX, fy, colZ}, mmcrVec3{0, 1, 0}, 0.165, 0.012, segs, 8)
	}
	for i := 0; i < cfg.objectives; i++ {
		az := -math.Pi*0.25 + float64(i)*math.Pi*0.32
		dir := mmcrVec3{math.Cos(az), 0.22, math.Sin(az)}
		p0 := mmcrAdd(mmcrVec3{colX, 1.02, colZ}, mmcrScale(mmcrUnit(dir), 0.22))
		p1 := mmcrAdd(p0, mmcrScale(mmcrUnit(dir), 0.13))
		mmcrAddCylinder(metal, p0, p1, 0.036, 0.028, 12, 0, false, true, true)
		mmcrAddCylinder(light, p1, mmcrAdd(p1, mmcrScale(mmcrUnit(dir), 0.012)), 0.016, 0.016, 10, 0, false, false, true)
	}

	// Side turbo-molecular vacuum pump + curved cryo-cooling pipes swept along the column.
	pumpX, pumpZ := colX-0.30, colZ-0.06
	mmcrAddCylinder(stage, mmcrVec3{pumpX, 0.80, pumpZ}, mmcrVec3{pumpX, 1.16, pumpZ}, 0.075, 0.070, segs, 0, false, true, true)
	mmcrAddCylinder(metal, mmcrVec3{pumpX, 1.02, pumpZ}, mmcrVec3{colX - 0.22, 1.02, colZ - 0.02}, 0.038, 0.038, 12, 0, false, true, true)
	mmcrAddTubeSweep(metal, []mmcrVec3{
		{pumpX, 1.15, pumpZ},
		{pumpX - 0.04, 1.38, pumpZ + 0.04},
		{colX - 0.18, 1.56, colZ + 0.02},
		{colX - 0.12, 1.62, colZ},
	}, 0.018, 10, true, true)
	mmcrAddTubeSweep(metal, []mmcrVec3{
		{colX - 0.15, 0.88, colZ - 0.18},
		{colX - 0.24, 1.18, colZ - 0.22},
		{colX - 0.16, 1.46, colZ - 0.14},
		{colX - 0.10, 1.48, colZ - 0.08},
	}, 0.015, 10, true, true)

	// Cantilevered operator display console + glowing micrograph monitor screen on right side.
	armBase := mmcrVec3{0.34, 0.80, 0.14}
	mmcrAddCylinder(metal, armBase, mmcrVec3{0.34, 1.14, 0.14}, 0.026, 0.024, 14, 0, false, true, true)
	monPivot := mmcrVec3{0.34, 1.18, 0.18}
	monTilt := -0.18 + tiltRad*0.6
	mX := mmcrVec3{1, 0, 0}
	mY := mmcrRotX(mmcrVec3{0, 1, 0}, monTilt)
	mZ := mmcrRotX(mmcrVec3{0, 0, 1}, monTilt)
	// Monitor bezel + bright emissive display screen.
	mmcrAddOrientedBox(stage, monPivot, mX, mY, mZ, 0.44, 0.30, 0.036)
	mmcrAddOrientedBox(light, mmcrAdd(monPivot, mmcrScale(mZ, 0.019)), mX, mY, mZ, 0.39, 0.25, 0.004)
	// Keyboard control deck below monitor.
	mmcrAddBox(stage, mmcrVec3{0.30, 0.825, 0.32}, 0.42, 0.032, 0.20)
	mmcrAddBox(light, mmcrVec3{0.44, 0.844, 0.30}, 0.06, 0.006, 0.04)
	_ = rng
}

// --- Preset 5: Sleek White-and-Cyan Futuristic Bio-Lab Holo-Microscope ("scifi") ---

func mmcrBuildSciFi(cfg mmcrNormalizedOpts, rng *mmcrRNG, body, metal, stage, glass, light *mmcrSubmesh) {
	segs := cfg.segments
	tiltRad := cfg.armAngle * math.Pi / 180.0

	// Sculpted hexagonal-profile hover-style futuristic base with glowing cyan perimeter ring.
	baseProfile := []mmcrProfilePt{
		{y: 0.000, r: 0.108},
		{y: 0.010, r: 0.118},
		{y: 0.022, r: 0.124},
		{y: 0.042, r: 0.114},
		{y: 0.056, r: 0.095},
	}
	mmcrAddLathe(body, 0, 0, baseProfile, segs, true, true)
	mmcrAddTorus(light, mmcrVec3{0, 0.020, 0}, mmcrVec3{0, 1, 0}, 0.122, 0.0045, segs, 8)
	mmcrAddCylinder(stage, mmcrVec3{0, 0.054, 0}, mmcrVec3{0, 0.068, 0}, 0.072, 0.066, segs, 0, false, true, true)
	mmcrAddTorus(light, mmcrVec3{0, 0.068, 0}, mmcrVec3{0, 1, 0}, 0.052, 0.004, segs, 8)

	// Floating illuminated bio-stage containment disc.
	stageY := 0.072
	mmcrAddCylinder(glass, mmcrVec3{0, stageY - 0.002, 0}, mmcrVec3{0, stageY + 0.004, 0}, 0.050, 0.050, segs, 0, false, true, true)
	if cfg.slide {
		mmcrAddSlideAndClips(glass, metal, 0, stageY+0.004, 0, 0.064, 0.024)
	}

	// Swept futuristic C-arch gantry curving from rear base up over the holographic projection zone.
	pivot := mmcrVec3{0, 0.060, -0.095}
	gantryRaw := []mmcrVec3{
		{0, 0.042, -0.092},
		{0, 0.125, -0.122},
		{0, 0.225, -0.132},
		{0, 0.315, -0.102},
		{0, 0.375, -0.038},
		{0, 0.392, 0.020},
	}
	gantryPts := make([]mmcrVec3, len(gantryRaw))
	for i, p := range gantryRaw {
		if i == 0 {
			gantryPts[i] = p
		} else {
			gantryPts[i] = mmcrRotAroundX(p, pivot, tiltRad*0.4)
		}
	}
	mmcrAddRectSweep(body, gantryPts,
		[]float64{0.068, 0.056, 0.048, 0.046, 0.054, 0.064},
		[]float64{0.038, 0.034, 0.030, 0.028, 0.028, 0.026}, true, true)

	// Glowing cyan conduit strips flanking the gantry spine.
	for _, sign := range []float64{-1, 1} {
		stripPts := make([]mmcrVec3, len(gantryPts))
		for i, p := range gantryPts {
			stripPts[i] = mmcrVec3{p.x + sign*0.027, p.y, p.z + 0.006}
		}
		mmcrAddTubeSweep(light, stripPts, 0.0032, 6, true, true)
	}

	// Articulated brushed-titanium side focus dials on the gantry.
	for _, sign := range []float64{-1, 1} {
		mmcrAddCylinder(metal, mmcrVec3{sign * 0.026, 0.145, -0.118}, mmcrVec3{sign * 0.046, 0.145, -0.118}, 0.018, 0.016, segs, 0, false, true, true)
		mmcrAddTorus(light, mmcrVec3{sign * 0.044, 0.145, -0.118}, mmcrVec3{sign, 0, 0}, 0.015, 0.0022, segs, 6)
	}

	// Upper multi-emitter optical scanner array pointing downward at the holographic stage.
	headTip := gantryPts[len(gantryPts)-1]
	emitterHub := mmcrVec3{0, headTip.y - 0.018, 0}
	mmcrAddCylinder(stage, mmcrVec3{0, emitterHub.y + 0.014, 0}, mmcrVec3{0, emitterHub.y - 0.010, 0}, 0.042, 0.034, segs, 0, false, true, true)
	for i := 0; i < cfg.objectives; i++ {
		az := 2.0 * math.Pi * float64(i) / float64(cfg.objectives)
		rad := 0.022
		if cfg.objectives == 1 {
			rad = 0
		}
		p0 := mmcrVec3{rad * math.Cos(az), emitterHub.y - 0.008, rad * math.Sin(az)}
		target := mmcrVec3{0, stageY + 0.04, 0}
		dir := mmcrUnit(mmcrSub(target, p0))
		p1 := mmcrAdd(p0, mmcrScale(dir, 0.034))
		mmcrAddCylinder(metal, p0, p1, 0.009, 0.007, max(8, segs/2), 0, false, true, true)
		mmcrAddTorus(light, p1, dir, 0.0072, 0.0018, 12, 6)
		mmcrAddEllipsoid(glass, mmcrAdd(p1, mmcrScale(dir, 0.002)), 0.0055, 0.0055, 0.0055, 8, 6)
	}

	// Sleek digital visor ocular head on top front of gantry.
	visorC := mmcrVec3{0, headTip.y + 0.022, headTip.z + 0.024}
	mmcrAddBox(body, visorC, 0.096, 0.038, 0.062)
	mmcrAddBox(stage, mmcrVec3{0, visorC.y, visorC.z + 0.032}, 0.084, 0.024, 0.008)
	mmcrAddBox(light, mmcrVec3{0, visorC.y + 0.004, visorC.z + 0.037}, 0.068, 0.006, 0.003)

	// Projecting translucent glowing DNA double-helix & cell containment hologram above the stage.
	holoY0 := stageY + 0.032
	holoY1 := emitterHub.y - 0.056
	if holoY1 > holoY0+0.04 {
		steps := 18
		helixR := 0.022
		strandA := make([]mmcrVec3, steps+1)
		strandB := make([]mmcrVec3, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			y := holoY0 + (holoY1-holoY0)*t
			ang := t*math.Pi*2.8 + rng.Float64()*0.0001
			strandA[i] = mmcrVec3{helixR * math.Cos(ang), y, helixR * math.Sin(ang)}
			strandB[i] = mmcrVec3{-helixR * math.Cos(ang), y, -helixR * math.Sin(ang)}
			if i%3 == 1 && i < steps {
				// Base-pair rung connecting the two glowing DNA strands.
				mmcrAddCylinder(light, strandA[i], strandB[i], 0.0022, 0.0022, 6, 0, false, false, false)
			}
		}
		mmcrAddTubeSweep(light, strandA, 0.0032, 6, true, true)
		mmcrAddTubeSweep(light, strandB, 0.0032, 6, true, true)

		// Translucent holographic projection cone/rings framing the DNA helix.
		midY := 0.5 * (holoY0 + holoY1)
		mmcrAddTorus(light, mmcrVec3{0, holoY0 + 0.006, 0}, mmcrVec3{0, 1, 0}, 0.038, 0.0022, segs, 6)
		mmcrAddTorus(light, mmcrVec3{0, holoY1 - 0.006, 0}, mmcrVec3{0, 1, 0}, 0.038, 0.0022, segs, 6)
		mmcrAddEllipsoid(glass, mmcrVec3{0, midY, 0}, 0.044, (holoY1-holoY0)*0.48, 0.044, max(12, segs), 10)
	}
}
