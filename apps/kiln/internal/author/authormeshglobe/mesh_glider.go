package authormeshglobe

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
	mgldDefaultPreset     = "sailplane"
	mgldDefaultDihedral   = 4.0
	mgldDefaultSweepAngle = 12.0
	mgldDefaultWinglets   = true
	mgldDefaultSegments   = 20
	mgldDefaultSeed       = int64(1)

	mgldMinWingspan   = 0.5
	mgldMaxWingspan   = 40.0
	mgldMinLength     = 0.3
	mgldMaxLength     = 25.0
	mgldMinDihedral   = -20.0
	mgldMaxDihedral   = 40.0
	mgldMinSweepAngle = -15.0
	mgldMaxSweepAngle = 55.0
	mgldMinSegments   = 8
	mgldMaxSegments   = 64
)

// MeshGliderOptions configures BuildMeshGlider and WriteMeshGliderGLB.
type MeshGliderOptions struct {
	Preset      string
	Wingspan    float64
	Length      float64
	Dihedral    float64
	SweepAngle  float64
	Winglets    bool
	Segments    int
	Seed        int64
	WingColor   string
	AccentColor string
	FrameColor  string
	GlassColor  string
	GlowColor   string
}

// DefaultMeshGliderOptions returns the default procedural glider generator options.
// Zero Wingspan or Length and empty color strings resolve to each preset's defaults.
func DefaultMeshGliderOptions() MeshGliderOptions {
	return MeshGliderOptions{
		Preset:     mgldDefaultPreset,
		Wingspan:   0,
		Length:     0,
		Dihedral:   mgldDefaultDihedral,
		SweepAngle: mgldDefaultSweepAngle,
		Winglets:   mgldDefaultWinglets,
		Segments:   mgldDefaultSegments,
		Seed:       mgldDefaultSeed,
	}
}

// DefaultMeshGliderDimensions returns the canonical wingspan and length in meters for a preset.
func DefaultMeshGliderDimensions(preset string) (wingspan, length float64) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "hangglider":
		return 9.6, 3.2
	case "rpg":
		return 2.8, 1.4
	case "davinci":
		return 7.6, 3.4
	case "scifi":
		return 3.8, 1.6
	default:
		return 15.0, 6.8
	}
}

// MeshGliderReport summarizes a BuildMeshGlider or WriteMeshGliderGLB run.
type MeshGliderReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Wingspan   float64    `json:"wingspan"`
	Length     float64    `json:"length"`
	Dihedral   float64    `json:"dihedral"`
	SweepAngle float64    `json:"sweepAngle"`
	Winglets   bool       `json:"winglets"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mgldPresetPalette struct {
	wing   string
	accent string
	frame  string
	glass  string
	glow   string
}

func mgldDefaultPalette(preset string) mgldPresetPalette {
	switch preset {
	case "hangglider":
		return mgldPresetPalette{
			wing:   "#f2991d",
			accent: "#d92638",
			frame:  "#c6cdd6",
			glass:  "#1d2e40",
			glow:   "#00d4ff",
		}
	case "rpg":
		return mgldPresetPalette{
			wing:   "#e8dcc4",
			accent: "#1f7a6c",
			frame:  "#6b4423",
			glass:  "#1d2e40",
			glow:   "#4be8ff",
		}
	case "davinci":
		return mgldPresetPalette{
			wing:   "#dfc89c",
			accent: "#b88938",
			frame:  "#5c3a1e",
			glass:  "#1d2e40",
			glow:   "#ffaa44",
		}
	case "scifi":
		return mgldPresetPalette{
			wing:   "#1d232c",
			accent: "#3c4858",
			frame:  "#12171e",
			glass:  "#0d263b",
			glow:   "#00e5ff",
		}
	default: // sailplane
		return mgldPresetPalette{
			wing:   "#f4f6f9",
			accent: "#d93025",
			frame:  "#2f353d",
			glass:  "#182a3c",
			glow:   "#00d4ff",
		}
	}
}

type mgldNormalizedOpts struct {
	preset      string
	wingspan    float64
	length      float64
	dihedral    float64
	dihedralRad float64
	sweepAngle  float64
	sweepRad    float64
	winglets    bool
	segments    int
	seed        int64
	wingColor   [3]float64
	accentColor [3]float64
	frameColor  [3]float64
	glassColor  [3]float64
	glowColor   [3]float64
}

func mgldNormalizeOptions(opts MeshGliderOptions) (mgldNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mgldDefaultPreset
	}
	switch preset {
	case "sailplane", "hangglider", "rpg", "davinci", "scifi":
	default:
		return mgldNormalizedOpts{}, fmt.Errorf("gen mesh glider: unsupported preset %q (want sailplane, hangglider, rpg, davinci, or scifi)", opts.Preset)
	}

	defSpan, defLen := DefaultMeshGliderDimensions(preset)
	wingspan := opts.Wingspan
	if wingspan == 0 {
		wingspan = defSpan
	}
	if !mgldIsFinite(wingspan) || wingspan < mgldMinWingspan || wingspan > mgldMaxWingspan {
		return mgldNormalizedOpts{}, fmt.Errorf("gen mesh glider: wingspan must be finite and in [%.1f, %.1f], got %v", mgldMinWingspan, mgldMaxWingspan, opts.Wingspan)
	}

	length := opts.Length
	if length == 0 {
		length = defLen
	}
	if !mgldIsFinite(length) || length < mgldMinLength || length > mgldMaxLength {
		return mgldNormalizedOpts{}, fmt.Errorf("gen mesh glider: length must be finite and in [%.1f, %.1f], got %v", mgldMinLength, mgldMaxLength, opts.Length)
	}

	if !mgldIsFinite(opts.Dihedral) || opts.Dihedral < mgldMinDihedral || opts.Dihedral > mgldMaxDihedral {
		return mgldNormalizedOpts{}, fmt.Errorf("gen mesh glider: dihedral must be finite and in [%.1f, %.1f], got %v", mgldMinDihedral, mgldMaxDihedral, opts.Dihedral)
	}
	if !mgldIsFinite(opts.SweepAngle) || opts.SweepAngle < mgldMinSweepAngle || opts.SweepAngle > mgldMaxSweepAngle {
		return mgldNormalizedOpts{}, fmt.Errorf("gen mesh glider: sweep-angle must be finite and in [%.1f, %.1f], got %v", mgldMinSweepAngle, mgldMaxSweepAngle, opts.SweepAngle)
	}
	if opts.Segments < mgldMinSegments || opts.Segments > mgldMaxSegments {
		return mgldNormalizedOpts{}, fmt.Errorf("gen mesh glider: segments must be in [%d, %d], got %d", mgldMinSegments, mgldMaxSegments, opts.Segments)
	}

	pal := mgldDefaultPalette(preset)
	parseCol := func(flagName, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mgldParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", flagName, err)
		}
		return c, nil
	}

	wingCol, err := parseCol("wing-color", opts.WingColor, pal.wing)
	if err != nil {
		return mgldNormalizedOpts{}, err
	}
	accentCol, err := parseCol("accent-color", opts.AccentColor, pal.accent)
	if err != nil {
		return mgldNormalizedOpts{}, err
	}
	frameCol, err := parseCol("frame-color", opts.FrameColor, pal.frame)
	if err != nil {
		return mgldNormalizedOpts{}, err
	}
	glassCol, err := parseCol("glass-color", opts.GlassColor, pal.glass)
	if err != nil {
		return mgldNormalizedOpts{}, err
	}
	glowCol, err := parseCol("glow-color", opts.GlowColor, pal.glow)
	if err != nil {
		return mgldNormalizedOpts{}, err
	}

	return mgldNormalizedOpts{
		preset:      preset,
		wingspan:    wingspan,
		length:      length,
		dihedral:    opts.Dihedral,
		dihedralRad: opts.Dihedral * math.Pi / 180.0,
		sweepAngle:  opts.SweepAngle,
		sweepRad:    opts.SweepAngle * math.Pi / 180.0,
		winglets:    opts.Winglets,
		segments:    opts.Segments,
		seed:        opts.Seed,
		wingColor:   wingCol,
		accentColor: accentCol,
		frameColor:  frameCol,
		glassColor:  glassCol,
		glowColor:   glowCol,
	}, nil
}

type mgldMeshSet struct {
	wing   mgldSubmesh
	frame  mgldSubmesh
	accent mgldSubmesh
	glass  mgldSubmesh
	glow   mgldSubmesh
}

func (ms *mgldMeshSet) All() []*mgldSubmesh {
	return []*mgldSubmesh{&ms.wing, &ms.frame, &ms.accent, &ms.glass, &ms.glow}
}

// BuildMeshGlider constructs a deterministic procedural glider model with multi-material PBR groups.
func BuildMeshGlider(opts MeshGliderOptions) (*scenemodel.Built, MeshGliderReport, error) {
	cfg, err := mgldNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGliderReport{}, err
	}

	ms := &mgldMeshSet{}
	rng := mgldNewRNG(cfg.seed)

	switch cfg.preset {
	case "sailplane":
		mgldBuildSailplane(cfg, rng, ms)
	case "hangglider":
		mgldBuildHangGlider(cfg, rng, ms)
	case "rpg":
		mgldBuildRPG(cfg, rng, ms)
	case "davinci":
		mgldBuildDaVinci(cfg, rng, ms)
	case "scifi":
		mgldBuildSciFi(cfg, rng, ms)
	}

	// Ground the assembled glider so its lowest vertex rests at Y = 0.
	minY := math.Inf(1)
	for _, sm := range ms.All() {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range ms.All() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	slots := mgldBuildMaterialSlots(cfg, ms)
	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))

	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	if len(parts) == 0 {
		return nil, MeshGliderReport{}, fmt.Errorf("gen mesh glider: preset %q produced no geometry", cfg.preset)
	}

	nodeName := "glider_" + cfg.preset
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshGliderReport{}, fmt.Errorf("gen mesh glider: build scene graph: %w", err)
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

	rep := MeshGliderReport{
		Preset:     cfg.preset,
		Wingspan:   cfg.wingspan,
		Length:     cfg.length,
		Dihedral:   cfg.dihedral,
		SweepAngle: cfg.sweepAngle,
		Winglets:   cfg.winglets,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  mgldCleanVec3(bMin),
		BoundsMax:  mgldCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshGliderGLB generates a procedural glider and writes it atomically to outPath.
func WriteMeshGliderGLB(outPath string, opts MeshGliderOptions) (MeshGliderReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGliderReport{}, errors.New("gen mesh glider: output path is required")
	}

	built, rep, err := BuildMeshGlider(opts)
	if err != nil {
		return MeshGliderReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGliderReport{}, fmt.Errorf("gen mesh glider: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGliderReport{}, fmt.Errorf("gen mesh glider: mkdir: %w", err)
	}
	if err := mgldWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGliderReport{}, fmt.Errorf("gen mesh glider: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

type mgldMatSlot struct {
	mesh *mgldSubmesh
	mat  scenemodel.Material
}

func mgldBuildMaterialSlots(cfg mgldNormalizedOpts, ms *mgldMeshSet) []mgldMatSlot {
	wingVec := math3d.Vec4{X: float32(cfg.wingColor[0]), Y: float32(cfg.wingColor[1]), Z: float32(cfg.wingColor[2]), W: 1.0}
	accentVec := math3d.Vec4{X: float32(cfg.accentColor[0]), Y: float32(cfg.accentColor[1]), Z: float32(cfg.accentColor[2]), W: 1.0}
	frameVec := math3d.Vec4{X: float32(cfg.frameColor[0]), Y: float32(cfg.frameColor[1]), Z: float32(cfg.frameColor[2]), W: 1.0}
	glassVec := math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 0.56}
	glowVec := math3d.Vec4{X: float32(cfg.glowColor[0]), Y: float32(cfg.glowColor[1]), Z: float32(cfg.glowColor[2]), W: 0.72}

	wingMat := scenemodel.Material{
		Name:      "glider_wing",
		BaseColor: wingVec,
		Roughness: 0.22,
		Metallic:  0.05,
	}
	frameMat := scenemodel.Material{
		Name:      "glider_frame",
		BaseColor: frameVec,
		Roughness: 0.35,
		Metallic:  0.75,
	}
	accentMat := scenemodel.Material{
		Name:      "glider_accent",
		BaseColor: accentVec,
		Roughness: 0.25,
		Metallic:  0.15,
	}
	glassMat := scenemodel.Material{
		Name:               "glider_canopy_glass",
		BaseColor:          glassVec,
		Roughness:          0.08,
		Metallic:           0.12,
		Clearcoat:          0.85,
		ClearcoatRoughness: 0.06,
		AlphaMode:          render3d.AlphaBlend,
		IOR:                1.52,
	}
	glowMat := scenemodel.Material{
		Name:      "glider_plasma_glow",
		BaseColor: glowVec,
		Roughness: 0.14,
		Metallic:  0.08,
		Emissive: math3d.Vec3{
			X: float32(cfg.glowColor[0] * 2.4),
			Y: float32(cfg.glowColor[1] * 2.4),
			Z: float32(cfg.glowColor[2] * 2.4),
		},
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	switch cfg.preset {
	case "sailplane":
		wingMat.Name = "glider_fiberglass"
		wingMat.Roughness = 0.16
		wingMat.Metallic = 0.04
		wingMat.Clearcoat = 0.78
		wingMat.ClearcoatRoughness = 0.10
		accentMat.Name = "glider_racing_stripe"
		accentMat.Clearcoat = 0.65
		accentMat.ClearcoatRoughness = 0.12
		frameMat.Name = "glider_gear_frame"
		frameMat.Roughness = 0.68
		frameMat.Metallic = 0.32
	case "hangglider":
		wingMat.Name = "glider_dacron_sail"
		wingMat.Roughness = 0.56
		wingMat.Metallic = 0.02
		accentMat.Name = "glider_sail_accent"
		accentMat.Roughness = 0.52
		accentMat.Metallic = 0.02
		frameMat.Name = "glider_aluminum_spars"
		frameMat.Roughness = 0.26
		frameMat.Metallic = 0.88
	case "rpg":
		wingMat.Name = "glider_stitched_canvas"
		wingMat.Roughness = 0.84
		wingMat.Metallic = 0.0
		accentMat.Name = "glider_cloth_ribbons"
		accentMat.Roughness = 0.78
		accentMat.Metallic = 0.0
		frameMat.Name = "glider_carved_wood"
		frameMat.Roughness = 0.72
		frameMat.Metallic = 0.0
	case "davinci":
		wingMat.Name = "glider_parchment_membrane"
		wingMat.Roughness = 0.86
		wingMat.Metallic = 0.0
		accentMat.Name = "glider_brass_hinges"
		accentMat.Roughness = 0.30
		accentMat.Metallic = 0.86
		frameMat.Name = "glider_timber_ribs"
		frameMat.Roughness = 0.74
		frameMat.Metallic = 0.0
	case "scifi":
		wingMat.Name = "glider_carbon_armor"
		wingMat.Roughness = 0.30
		wingMat.Metallic = 0.58
		wingMat.Clearcoat = 0.40
		wingMat.ClearcoatRoughness = 0.18
		accentMat.Name = "glider_titanium_trim"
		accentMat.Roughness = 0.24
		accentMat.Metallic = 0.84
		frameMat.Name = "glider_carbon_harness"
		frameMat.Roughness = 0.48
		frameMat.Metallic = 0.42
	}

	return []mgldMatSlot{
		{mesh: &ms.wing, mat: wingMat},
		{mesh: &ms.frame, mat: frameMat},
		{mesh: &ms.accent, mat: accentMat},
		{mesh: &ms.glass, mat: glassMat},
		{mesh: &ms.glow, mat: glowMat},
	}
}

// --- Geometry primitives ---

type mgldSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgldSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgldNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgldSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mgldVec3 struct {
	x, y, z float64
}

func mgldAdd(a, b mgldVec3) mgldVec3 { return mgldVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mgldSub(a, b mgldVec3) mgldVec3 { return mgldVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mgldScale(a mgldVec3, s float64) mgldVec3 { return mgldVec3{a.x * s, a.y * s, a.z * s} }

func mgldDot(a, b mgldVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mgldLen(a mgldVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mgldLerp(a, b mgldVec3, t float64) mgldVec3 {
	return mgldVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mgldCross(a, b mgldVec3) mgldVec3 {
	return mgldVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mgldUnit(a mgldVec3) mgldVec3 {
	nx, ny, nz := mgldNormalize3(a.x, a.y, a.z)
	return mgldVec3{nx, ny, nz}
}

func mgldOrthoBasis(axis mgldVec3) (mgldVec3, mgldVec3, mgldVec3) {
	w := mgldUnit(axis)
	ref := mgldVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mgldVec3{1, 0, 0}
	}
	u := mgldUnit(mgldCross(ref, w))
	v := mgldUnit(mgldCross(w, u))
	return u, v, w
}

// mgldAddTube adds a smooth oriented cylinder/frustum from p0 to p1 with outward normals and UVs.
func mgldAddTube(m *mgldSubmesh, p0, p1 mgldVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mgldSub(p1, p0)
	length := mgldLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mgldOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mgldVec3, rad, angle float64) mgldVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mgldAdd(base, mgldAdd(mgldScale(uAxis, rad*c), mgldScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mgldVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mgldAdd(mgldScale(uAxis, c), mgldScale(vAxis, s))
		return mgldUnit(mgldAdd(mgldScale(radDir, nr), mgldScale(wAxis, nw)))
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
		nStart := mgldScale(wAxis, -1)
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

// mgldAddPolylineTube sweeps a circular tube along a 3D polyline with per-node radii.
func mgldAddPolylineTube(m *mgldSubmesh, pts []mgldVec3, radii []float64, sides int, capStart, capEnd bool) {
	if len(pts) < 2 || len(pts) != len(radii) || sides < 3 {
		return
	}
	rings := make([][]mgldVec3, len(pts))
	var prevU, prevW mgldVec3
	for i := range pts {
		var dir mgldVec3
		switch i {
		case 0:
			dir = mgldSub(pts[1], pts[0])
		case len(pts) - 1:
			dir = mgldSub(pts[i], pts[i-1])
		default:
			dir = mgldAdd(mgldUnit(mgldSub(pts[i], pts[i-1])), mgldUnit(mgldSub(pts[i+1], pts[i])))
			if mgldLen(dir) < 1e-6 {
				dir = mgldSub(pts[i+1], pts[i-1])
			}
		}
		w := mgldUnit(dir)
		var u, v mgldVec3
		if i == 0 {
			u, v, _ = mgldOrthoBasis(w)
		} else {
			// Parallel transport to prevent twist artifacts along curved spars.
			proj := mgldSub(prevU, mgldScale(w, mgldDot(prevU, w)))
			if mgldLen(proj) < 1e-6 {
				u, v, _ = mgldOrthoBasis(w)
			} else {
				u = mgldUnit(proj)
				v = mgldUnit(mgldCross(w, u))
			}
		}
		prevU = u
		prevW = w
		_ = prevW
		ring := make([]mgldVec3, sides)
		r := radii[i]
		for s := 0; s < sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			c, sn := math.Cos(a), math.Sin(a)
			ring[s] = mgldAdd(pts[i], mgldAdd(mgldScale(u, r*c), mgldScale(v, r*sn)))
		}
		rings[i] = ring
	}
	mgldAddLoftRings(m, rings, capStart, capEnd)
}

// mgldAddBoxOriented adds a closed 6-face oriented box centered at center.
func mgldAddBoxOriented(m *mgldSubmesh, center, right, up, fwd mgldVec3, sx, sy, sz float64) {
	rx := mgldScale(mgldUnit(right), sx*0.5)
	ry := mgldScale(mgldUnit(up), sy*0.5)
	rz := mgldScale(mgldUnit(fwd), sz*0.5)

	corner := func(dx, dy, dz float64) mgldVec3 {
		return mgldAdd(center, mgldAdd(mgldScale(rx, dx), mgldAdd(mgldScale(ry, dy), mgldScale(rz, dz))))
	}
	c000 := corner(-1, -1, -1)
	c100 := corner(1, -1, -1)
	c110 := corner(1, 1, -1)
	c010 := corner(-1, 1, -1)
	c001 := corner(-1, -1, 1)
	c101 := corner(1, -1, 1)
	c111 := corner(1, 1, 1)
	c011 := corner(-1, 1, 1)

	addFace := func(a, b, c, d, n mgldVec3) {
		n = mgldUnit(n)
		// Ensure winding matches desired outward normal.
		e1 := mgldSub(b, a)
		e2 := mgldSub(c, a)
		if mgldDot(mgldCross(e1, e2), n) < 0 {
			b, d = d, b
		}
		va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	ur := mgldUnit(right)
	uu := mgldUnit(up)
	uf := mgldUnit(fwd)
	addFace(c001, c101, c111, c011, uf)
	addFace(c100, c000, c010, c110, mgldScale(uf, -1))
	addFace(c101, c100, c110, c111, ur)
	addFace(c000, c001, c011, c010, mgldScale(ur, -1))
	addFace(c011, c111, c110, c010, uu)
	addFace(c000, c100, c101, c001, mgldScale(uu, -1))
}

// mgldAddLoftRings lofts a closed tube through rings[i][0..N-1], automatically orienting
// triangle winding and vertex normals outward relative to each ring's centroid.
func mgldAddLoftRings(m *mgldSubmesh, rings [][]mgldVec3, capStart, capEnd bool) {
	numR := len(rings)
	if numR < 2 {
		return
	}
	n := len(rings[0])
	if n < 3 {
		return
	}
	for i := 1; i < numR; i++ {
		if len(rings[i]) != n {
			return
		}
	}

	centroids := make([]mgldVec3, numR)
	for i := 0; i < numR; i++ {
		var sum mgldVec3
		for j := 0; j < n; j++ {
			sum = mgldAdd(sum, rings[i][j])
		}
		centroids[i] = mgldScale(sum, 1.0/float64(n))
	}

	// Determine whether (ring[i][j] -> ring[i][j+1]) x (ring[i][j] -> ring[i+1][j]) points outward.
	outwardVotes := 0.0
	for i := 0; i < numR-1; i++ {
		cMid := mgldLerp(centroids[i], centroids[i+1], 0.5)
		for j := 0; j < n; j++ {
			jn := (j + 1) % n
			a := rings[i][j]
			b := rings[i][jn]
			d := rings[i+1][j]
			cr := mgldCross(mgldSub(b, a), mgldSub(d, a))
			if mgldLen(cr) > 1e-12 {
				rad := mgldSub(mgldLerp(a, d, 0.5), cMid)
				outwardVotes += mgldDot(cr, rad)
			}
		}
	}
	flip := outwardVotes < 0

	// Compute cumulative arc length along loft for V coordinate.
	vCoords := make([]float64, numR)
	totalV := 0.0
	for i := 1; i < numR; i++ {
		totalV += mgldLen(mgldSub(centroids[i], centroids[i-1]))
		vCoords[i] = totalV
	}
	if totalV < 1e-9 {
		totalV = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalV
	}

	// Smooth vertex normals per ring vertex.
	norms := make([][]mgldVec3, numR)
	for i := 0; i < numR; i++ {
		norms[i] = make([]mgldVec3, n)
		iPrev := i - 1
		if iPrev < 0 {
			iPrev = 0
		}
		iNext := i + 1
		if iNext >= numR {
			iNext = numR - 1
		}
		for j := 0; j < n; j++ {
			jPrev := (j - 1 + n) % n
			jNext := (j + 1) % n
			tRing := mgldSub(rings[i][jNext], rings[i][jPrev])
			tLoft := mgldSub(rings[iNext][j], rings[iPrev][j])
			nm := mgldCross(tRing, tLoft)
			if flip {
				nm = mgldScale(nm, -1)
			}
			if mgldLen(nm) < 1e-10 {
				nm = mgldSub(rings[i][j], centroids[i])
			}
			norms[i][j] = mgldUnit(nm)
		}
	}

	// Emit side quads with wrapped U seam.
	grid := make([][]uint32, numR)
	for i := 0; i < numR; i++ {
		grid[i] = make([]uint32, n+1)
		for j := 0; j <= n; j++ {
			jj := j % n
			p := rings[i][jj]
			nm := norms[i][jj]
			u := float64(j) / float64(n)
			grid[i][j] = m.AddVertex(p.x, p.y, p.z, nm.x, nm.y, nm.z, u, vCoords[i])
		}
	}
	for i := 0; i < numR-1; i++ {
		for j := 0; j < n; j++ {
			a := grid[i][j]
			b := grid[i][j+1]
			c := grid[i+1][j+1]
			d := grid[i+1][j]
			if flip {
				m.AddTri(a, d, c)
				m.AddTri(a, c, b)
			} else {
				m.AddTri(a, b, c)
				m.AddTri(a, c, d)
			}
		}
	}

	// Optional start cap.
	if capStart {
		c0 := centroids[0]
		capN := mgldUnit(mgldSub(c0, centroids[1]))
		if mgldLen(mgldSub(c0, centroids[1])) < 1e-9 {
			capN = mgldVec3{0, 0, -1}
		}
		// Verify cap normal against ring area.
		var area mgldVec3
		for j := 0; j < n; j++ {
			pA := mgldSub(rings[0][j], c0)
			pB := mgldSub(rings[0][(j+1)%n], c0)
			area = mgldAdd(area, mgldCross(pA, pB))
		}
		if mgldLen(area) > 1e-10 {
			ci := m.AddVertex(c0.x, c0.y, c0.z, capN.x, capN.y, capN.z, 0.5, 0.5)
			ringIDs := make([]uint32, n)
			for j := 0; j < n; j++ {
				p := rings[0][j]
				ang := 2.0 * math.Pi * float64(j) / float64(n)
				ringIDs[j] = m.AddVertex(p.x, p.y, p.z, capN.x, capN.y, capN.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
			}
			rev := mgldDot(area, capN) < 0
			for j := 0; j < n; j++ {
				jn := (j + 1) % n
				if rev {
					m.AddTri(ci, ringIDs[jn], ringIDs[j])
				} else {
					m.AddTri(ci, ringIDs[j], ringIDs[jn])
				}
			}
		}
	}

	// Optional end cap.
	if capEnd {
		last := numR - 1
		c1 := centroids[last]
		capN := mgldUnit(mgldSub(c1, centroids[last-1]))
		if mgldLen(mgldSub(c1, centroids[last-1])) < 1e-9 {
			capN = mgldVec3{0, 0, 1}
		}
		var area mgldVec3
		for j := 0; j < n; j++ {
			pA := mgldSub(rings[last][j], c1)
			pB := mgldSub(rings[last][(j+1)%n], c1)
			area = mgldAdd(area, mgldCross(pA, pB))
		}
		if mgldLen(area) > 1e-10 {
			ci := m.AddVertex(c1.x, c1.y, c1.z, capN.x, capN.y, capN.z, 0.5, 0.5)
			ringIDs := make([]uint32, n)
			for j := 0; j < n; j++ {
				p := rings[last][j]
				ang := 2.0 * math.Pi * float64(j) / float64(n)
				ringIDs[j] = m.AddVertex(p.x, p.y, p.z, capN.x, capN.y, capN.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
			}
			rev := mgldDot(area, capN) < 0
			for j := 0; j < n; j++ {
				jn := (j + 1) % n
				if rev {
					m.AddTri(ci, ringIDs[jn], ringIDs[j])
				} else {
					m.AddTri(ci, ringIDs[j], ringIDs[jn])
				}
			}
		}
	}
}

// mgldAirfoilRing returns a closed NACA-like cambered airfoil cross-section ring
// centered around leading-edge reference (leX, leY, leZ), extending aft along -Z.
func mgldAirfoilRing(leX, leY, leZ, chord, thickness, camber, twistRad float64, segs int) []mgldVec3 {
	// Ring starts at trailing edge, traces upper surface forward to leading edge, then lower surface back to TE.
	half := segs / 2
	if half < 4 {
		half = 4
	}
	ring := make([]mgldVec3, 0, half*2)
	cosT, sinT := math.Cos(twistRad), math.Sin(twistRad)

	sample := func(xc float64, upper bool) mgldVec3 {
		// Standard 4-digit NACA thickness distribution (scaled by thickness ratio).
		yt := 5.0 * thickness * (0.2969*math.Sqrt(math.Max(xc, 0)) - 0.1260*xc - 0.3516*xc*xc + 0.2843*xc*xc*xc - 0.1015*xc*xc*xc*xc)
		yc := 4.0 * camber * xc * (1.0 - xc)
		ly := yc + yt
		if !upper {
			ly = yc - yt
		}
		// Local Z goes from 0 (LE) to -chord (TE).
		lz := -xc * chord
		// Apply slight washout twist around quarter-chord.
		pivZ := -0.25 * chord
		dz := lz - pivZ
		ry := ly*cosT - dz*sinT
		rz := pivZ + ly*sinT + dz*cosT
		return mgldVec3{x: leX, y: leY + ry, z: leZ + rz}
	}

	// Upper surface: TE (xc=1) -> LE (xc=0).
	for i := 0; i < half; i++ {
		t := float64(i) / float64(half)
		xc := 0.5 * (1.0 + math.Cos(math.Pi*t)) // cosine spacing concentrates points near LE & TE
		ring = append(ring, sample(xc, true))
	}
	// Lower surface: LE (xc=0) -> TE (xc=1).
	for i := 0; i < half; i++ {
		t := float64(i) / float64(half)
		xc := 0.5 * (1.0 - math.Cos(math.Pi*t))
		ring = append(ring, sample(xc, false))
	}
	return ring
}

// mgldAddThinQuadPanel builds a closed thin solid panel (top + bottom + 4 perimeter edges)
// from 4 corners (p00, p10, p11, p01) with half-thickness halfT along the local normal.
func mgldAddThinQuadPanel(m *mgldSubmesh, p00, p10, p11, p01 mgldVec3, halfT float64) {
	n := mgldUnit(mgldCross(mgldSub(p10, p00), mgldSub(p01, p00)))
	off := mgldScale(n, halfT)
	t00, t10, t11, t01 := mgldAdd(p00, off), mgldAdd(p10, off), mgldAdd(p11, off), mgldAdd(p01, off)
	b00, b10, b11, b01 := mgldSub(p00, off), mgldSub(p10, off), mgldSub(p11, off), mgldSub(p01, off)

	addQuad := func(a, b, c, d, fn mgldVec3) {
		fn = mgldUnit(fn)
		if mgldDot(mgldCross(mgldSub(b, a), mgldSub(c, a)), fn) < 0 {
			b, d = d, b
		}
		va := m.AddVertex(a.x, a.y, a.z, fn.x, fn.y, fn.z, 0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, fn.x, fn.y, fn.z, 1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, fn.x, fn.y, fn.z, 1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, fn.x, fn.y, fn.z, 0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	addQuad(t00, t10, t11, t01, n)
	addQuad(b00, b01, b11, b10, mgldScale(n, -1))
	addQuad(b00, b10, t10, t00, mgldCross(mgldSub(b10, b00), n))
	addQuad(b10, b11, t11, t10, mgldCross(mgldSub(b11, b10), n))
	addQuad(b11, b01, t01, t11, mgldCross(mgldSub(b01, b11), n))
	addQuad(b01, b00, t00, t01, mgldCross(mgldSub(b00, b01), n))
}

// mgldAddThinGridSurface builds a closed thin solid cambered surface from a 2D grid[u][v] of points.
func mgldAddThinGridSurface(m *mgldSubmesh, grid [][]mgldVec3, thickness float64) {
	nu := len(grid)
	if nu < 2 {
		return
	}
	nv := len(grid[0])
	if nv < 2 {
		return
	}
	halfT := thickness * 0.5

	// Compute smooth surface normals.
	norms := make([][]mgldVec3, nu)
	for i := 0; i < nu; i++ {
		norms[i] = make([]mgldVec3, nv)
		for j := 0; j < nv; j++ {
			i0, i1 := max(0, i-1), min(nu-1, i+1)
			j0, j1 := max(0, j-1), min(nv-1, j+1)
			du := mgldSub(grid[i1][j], grid[i0][j])
			dv := mgldSub(grid[i][j1], grid[i][j0])
			nm := mgldCross(du, dv)
			if mgldLen(nm) < 1e-10 {
				nm = mgldVec3{0, 1, 0}
			} else {
				nm = mgldUnit(nm)
			}
			norms[i][j] = nm
		}
	}

	topIDs := make([][]uint32, nu)
	botIDs := make([][]uint32, nu)
	for i := 0; i < nu; i++ {
		topIDs[i] = make([]uint32, nv)
		botIDs[i] = make([]uint32, nv)
		u := float64(i) / float64(nu-1)
		for j := 0; j < nv; j++ {
			v := float64(j) / float64(nv-1)
			nm := norms[i][j]
			pt := mgldAdd(grid[i][j], mgldScale(nm, halfT))
			pb := mgldSub(grid[i][j], mgldScale(nm, halfT))
			topIDs[i][j] = m.AddVertex(pt.x, pt.y, pt.z, nm.x, nm.y, nm.z, u, v)
			botIDs[i][j] = m.AddVertex(pb.x, pb.y, pb.z, -nm.x, -nm.y, -nm.z, u, v)
		}
	}

	for i := 0; i < nu-1; i++ {
		for j := 0; j < nv-1; j++ {
			// Top surface (CCW looking down +nm).
			m.AddTri(topIDs[i][j], topIDs[i+1][j], topIDs[i+1][j+1])
			m.AddTri(topIDs[i][j], topIDs[i+1][j+1], topIDs[i][j+1])
			// Bottom surface (CCW looking along -nm).
			m.AddTri(botIDs[i][j], botIDs[i+1][j+1], botIDs[i+1][j])
			m.AddTri(botIDs[i][j], botIDs[i][j+1], botIDs[i+1][j+1])
		}
	}

	// Stitch perimeter edges so the shell is closed.
	stitchEdge := func(aT, bT, aB, bB mgldVec3, edgeOut mgldVec3) {
		en := mgldUnit(edgeOut)
		va := m.AddVertex(aB.x, aB.y, aB.z, en.x, en.y, en.z, 0, 0)
		vb := m.AddVertex(bB.x, bB.y, bB.z, en.x, en.y, en.z, 1, 0)
		vc := m.AddVertex(bT.x, bT.y, bT.z, en.x, en.y, en.z, 1, 1)
		vd := m.AddVertex(aT.x, aT.y, aT.z, en.x, en.y, en.z, 0, 1)
		if mgldDot(mgldCross(mgldSub(bB, aB), mgldSub(bT, aB)), en) < 0 {
			m.AddTri(va, vc, vb)
			m.AddTri(va, vd, vc)
		} else {
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
	ptTop := func(i, j int) mgldVec3 { return mgldAdd(grid[i][j], mgldScale(norms[i][j], halfT)) }
	ptBot := func(i, j int) mgldVec3 { return mgldSub(grid[i][j], mgldScale(norms[i][j], halfT)) }

	for i := 0; i < nu-1; i++ {
		eDir0 := mgldCross(mgldSub(grid[i+1][0], grid[i][0]), norms[i][0])
		stitchEdge(ptTop(i, 0), ptTop(i+1, 0), ptBot(i, 0), ptBot(i+1, 0), eDir0)
		eDir1 := mgldCross(norms[i][nv-1], mgldSub(grid[i+1][nv-1], grid[i][nv-1]))
		stitchEdge(ptTop(i, nv-1), ptTop(i+1, nv-1), ptBot(i, nv-1), ptBot(i+1, nv-1), eDir1)
	}
	for j := 0; j < nv-1; j++ {
		eDir0 := mgldCross(norms[0][j], mgldSub(grid[0][j+1], grid[0][j]))
		stitchEdge(ptTop(0, j), ptTop(0, j+1), ptBot(0, j), ptBot(0, j+1), eDir0)
		eDir1 := mgldCross(mgldSub(grid[nu-1][j+1], grid[nu-1][j]), norms[nu-1][j])
		stitchEdge(ptTop(nu-1, j), ptTop(nu-1, j+1), ptBot(nu-1, j), ptBot(nu-1, j+1), eDir1)
	}
}

// --- Preset 1: Competition Sailplane ---

func mgldBuildSailplane(cfg mgldNormalizedOpts, rng *mgldRNG, ms *mgldMeshSet) {
	span := cfg.wingspan
	halfSpan := span * 0.5
	L := cfg.length
	segs := cfg.segments
	jitter := 1.0 + (rng.Float64()-0.5)*0.02

	// Fuselage extends from noseZ (+0.42*L) to tailZ (-0.58*L).
	noseZ := 0.42 * L
	tailZ := -0.58 * L
	maxW := 0.048 * L * jitter
	maxH := 0.064 * L

	// Slender needle fuselage lofted along Z.
	type fuseStation struct {
		t  float64 // 0 = nose, 1 = tail
		rx float64
		ry float64
		cy float64
	}
	stations := []fuseStation{
		{0.000, 0.004 * maxW, 0.004 * maxH, -0.10 * maxH},
		{0.020, 0.24 * maxW, 0.22 * maxH, -0.09 * maxH},
		{0.060, 0.54 * maxW, 0.48 * maxH, -0.06 * maxH},
		{0.120, 0.82 * maxW, 0.74 * maxH, -0.02 * maxH},
		{0.200, 0.98 * maxW, 0.92 * maxH, 0.02 * maxH},
		{0.280, 1.00 * maxW, 1.00 * maxH, 0.04 * maxH},
		{0.370, 0.92 * maxW, 0.92 * maxH, 0.04 * maxH},
		{0.460, 0.72 * maxW, 0.72 * maxH, 0.04 * maxH},
		{0.580, 0.44 * maxW, 0.46 * maxH, 0.05 * maxH},
		{0.720, 0.28 * maxW, 0.30 * maxH, 0.06 * maxH},
		{0.860, 0.20 * maxW, 0.24 * maxH, 0.08 * maxH},
		{0.960, 0.16 * maxW, 0.22 * maxH, 0.10 * maxH},
		{1.000, 0.08 * maxW, 0.18 * maxH, 0.11 * maxH},
	}

	fuseRings := make([][]mgldVec3, len(stations))
	for i, st := range stations {
		z := noseZ + (tailZ-noseZ)*st.t
		ring := make([]mgldVec3, segs)
		for s := 0; s < segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			// Slightly egg-shaped fuselage cross-section (wider slightly below centerline).
			c, sn := math.Cos(a), math.Sin(a)
			egg := 1.0 - 0.08*sn
			ring[s] = mgldVec3{x: st.rx * c * egg, y: st.cy + st.ry*sn, z: z}
		}
		fuseRings[i] = ring
	}
	mgldAddLoftRings(&ms.wing, fuseRings, true, true)

	// Nose racing accent cone tip.
	noseTipRings := make([][]mgldVec3, 3)
	for i := 0; i < 3; i++ {
		t := float64(i) * 0.014
		z := noseZ + 0.008*L - t*L
		r := (0.04 + float64(i)*0.18) * maxW
		ring := make([]mgldVec3, segs)
		for s := 0; s < segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			ring[s] = mgldVec3{x: r * math.Cos(a), y: -0.095*maxH + r*0.92*math.Sin(a), z: z}
		}
		noseTipRings[i] = ring
	}
	mgldAddLoftRings(&ms.accent, noseTipRings, true, true)

	// Teardrop tinted bubble canopy over cockpit (t = 0.07..0.34).
	canopyStations := 10
	canopyRings := make([][]mgldVec3, canopyStations)
	for i := 0; i < canopyStations; i++ {
		u := float64(i) / float64(canopyStations-1)
		t := 0.075 + u*0.265
		z := noseZ + (tailZ-noseZ)*t
		arch := math.Sin(math.Pi * math.Pow(u, 0.78))
		rx := maxW * (0.18 + 0.78*arch)
		ry := maxH * (0.14 + 0.62*arch)
		baseY := 0.36*maxH + 0.14*maxH*arch
		ring := make([]mgldVec3, segs)
		for s := 0; s < segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(a), math.Sin(a)
			// Flatten lower canopy half into fuselage sill.
			yOff := ry * sn
			if sn < 0 {
				yOff *= 0.42
			}
			ring[s] = mgldVec3{x: rx * c, y: baseY + yOff, z: z}
		}
		canopyRings[i] = ring
	}
	mgldAddLoftRings(&ms.glass, canopyRings, true, true)

	// Canopy sill frame rail along both cockpit sides.
	for _, sign := range []float64{-1, 1} {
		railPts := make([]mgldVec3, 6)
		railR := make([]float64, 6)
		for i := 0; i < 6; i++ {
			u := float64(i) / 5.0
			t := 0.08 + u*0.255
			z := noseZ + (tailZ-noseZ)*t
			arch := math.Sin(math.Pi * math.Pow(u, 0.78))
			railPts[i] = mgldVec3{x: sign * maxW * (0.16 + 0.78*arch), y: 0.34 * maxH, z: z}
			railR[i] = 0.025 * maxW
		}
		mgldAddPolylineTube(&ms.frame, railPts, railR, 6, true, true)
	}

	// High-aspect-ratio swept tapered wings with NACA airfoil cross-sections.
	wingRootZ := noseZ - 0.31*L
	wingRootY := 0.42 * maxH
	rootChord := math.Min(0.14*L, 0.085*span)
	tipChord := rootChord * 0.34
	wingSegs := max(10, segs)
	spanSteps := 8

	tanDih := math.Tan(cfg.dihedralRad)
	tanSweep := math.Tan(cfg.sweepRad)

	for _, sign := range []float64{-1, 1} {
		rings := make([][]mgldVec3, spanSteps)
		var tipLE mgldVec3
		for i := 0; i < spanSteps; i++ {
			u := float64(i) / float64(spanSteps-1)
			// Keep main wing inside 92% of half-span if winglets are enabled so total span matches wingspan.
			maxFrac := 1.0
			if cfg.winglets {
				maxFrac = 0.94
			}
			xDist := u * halfSpan * maxFrac
			// Slight double-taper outer panel characteristic of modern competition sailplanes.
			taper := u
			if u > 0.6 {
				taper = 0.6 + (u-0.6)*1.15
				if taper > 1.0 {
					taper = 1.0
				}
			}
			chord := rootChord + (tipChord-rootChord)*taper
			thick := chord * (0.145 - 0.035*u)
			camber := chord * (0.032 - 0.008*u)
			twist := -0.025 * u // washout at tips

			leX := sign * (maxW*0.55 + xDist*(1.0-maxW*0.55/halfSpan))
			leY := wingRootY + xDist*tanDih
			leZ := wingRootZ - xDist*tanSweep
			rings[i] = mgldAirfoilRing(leX, leY, leZ, chord, thick, camber, twist, wingSegs)
			if i == spanSteps-1 {
				tipLE = mgldVec3{leX, leY, leZ}
			}
		}
		mgldAddLoftRings(&ms.wing, rings, true, !cfg.winglets)

		// Accent racing stripe band near wingtip (u = 0.84..0.93).
		stripeRings := make([][]mgldVec3, 2)
		for si, frac := range []float64{0.84, 0.93} {
			maxFrac := 1.0
			if cfg.winglets {
				maxFrac = 0.94
			}
			xDist := frac * halfSpan * maxFrac
			chord := (rootChord + (tipChord-rootChord)*frac) * 1.01
			thick := chord * (0.145 - 0.035*frac) * 1.06
			camber := chord * (0.032 - 0.008*frac)
			leX := sign * (maxW*0.55 + xDist*(1.0-maxW*0.55/halfSpan))
			leY := wingRootY + xDist*tanDih
			leZ := wingRootZ - xDist*tanSweep
			stripeRings[si] = mgldAirfoilRing(leX, leY, leZ, chord, thick, camber, -0.025*frac, wingSegs)
		}
		mgldAddLoftRings(&ms.accent, stripeRings, true, true)

		// Upturned blended winglets.
		if cfg.winglets {
			wlHeight := math.Max(0.055*span, 0.45)
			wlSteps := 5
			wlRings := make([][]mgldVec3, wlSteps)
			for i := 0; i < wlSteps; i++ {
				u := float64(i) / float64(wlSteps-1)
				// Smooth blend from horizontal to nearly vertical canted outward.
				cant := (math.Pi * 0.44) * math.Pow(u, 0.72)
				dx := sign * (halfSpan - math.Abs(tipLE.x)) * math.Sin(u*math.Pi*0.5)
				dy := wlHeight * math.Pow(u, 1.15)
				dz := -tipChord * 0.65 * u
				chord := tipChord * (1.0 - 0.58*u)
				thick := chord * 0.11
				baseRing := mgldAirfoilRing(0, 0, 0, chord, thick, chord*0.01, 0, wingSegs)
				rotRing := make([]mgldVec3, len(baseRing))
				cC, sC := math.Cos(sign*cant), math.Sin(sign*cant)
				for k, pt := range baseRing {
					rx := pt.x*cC - pt.y*sC
					ry := pt.x*sC + pt.y*cC
					rotRing[k] = mgldVec3{
						x: tipLE.x + dx + rx,
						y: tipLE.y + dy + ry,
						z: tipLE.z + dz + pt.z,
					}
				}
				wlRings[i] = rotRing
			}
			mgldAddLoftRings(&ms.accent, wlRings, true, true)
		}
	}

	// High T-tail vertical fin + rudder.
	finBaseZ := tailZ + 0.10*L
	finHeight := 0.185 * L
	finRootChord := 0.115 * L
	finTipChord := 0.065 * L
	finSteps := 5
	finRings := make([][]mgldVec3, finSteps)
	for i := 0; i < finSteps; i++ {
		u := float64(i) / float64(finSteps-1)
		y := 0.08*maxH + u*finHeight
		zLE := finBaseZ - u*0.065*L
		chord := finRootChord + (finTipChord-finRootChord)*u
		thick := chord * 0.11
		base := mgldAirfoilRing(0, 0, 0, chord, thick, 0, 0, wingSegs)
		rot := make([]mgldVec3, len(base))
		for k, pt := range base {
			// Rotate 90 deg around Z so airfoil thickness is along X.
			rot[k] = mgldVec3{x: pt.y, y: y, z: zLE + pt.z}
		}
		finRings[i] = rot
	}
	mgldAddLoftRings(&ms.wing, finRings, true, true)

	// High T-tail horizontal stabilizer atop the vertical fin.
	stabY := 0.08*maxH + finHeight*0.97
	stabLEZ := finBaseZ - 0.062*L
	stabHalfSpan := math.Min(0.18*span, 0.24*L)
	stabRootChord := finTipChord * 1.08
	stabTipChord := stabRootChord * 0.52
	for _, sign := range []float64{-1, 1} {
		sRings := make([][]mgldVec3, 4)
		for i := 0; i < 4; i++ {
			u := float64(i) / 3.0
			x := sign * u * stabHalfSpan
			chord := stabRootChord + (stabTipChord-stabRootChord)*u
			zLE := stabLEZ - u*stabHalfSpan*0.14
			sRings[i] = mgldAirfoilRing(x, stabY, zLE, chord, chord*0.10, 0, 0, wingSegs)
		}
		mgldAddLoftRings(&ms.wing, sRings, true, true)
	}

	// Single recessed belly landing wheel + axle strut + tail skid.
	wheelZ := wingRootZ + 0.02*L
	wheelR := 0.36 * maxH
	wheelW := 0.16 * maxW
	wheelCY := -0.92 * maxH
	mgldAddTube(&ms.frame,
		mgldVec3{-wheelW * 0.5, wheelCY, wheelZ},
		mgldVec3{wheelW * 0.5, wheelCY, wheelZ},
		wheelR, wheelR, max(12, segs), true, true)
	// Wheel hub & fork struts.
	mgldAddTube(&ms.accent,
		mgldVec3{-wheelW * 0.62, wheelCY, wheelZ},
		mgldVec3{wheelW * 0.62, wheelCY, wheelZ},
		wheelR*0.42, wheelR*0.42, 10, true, true)
	for _, sign := range []float64{-1, 1} {
		mgldAddTube(&ms.frame,
			mgldVec3{sign * wheelW * 0.65, wheelCY, wheelZ},
			mgldVec3{sign * wheelW * 0.55, -0.45 * maxH, wheelZ + 0.02*L},
			wheelR*0.10, wheelR*0.10, 8, true, true)
	}
	// Small tail bumper skid.
	mgldAddTube(&ms.frame,
		mgldVec3{0, -0.05 * maxH, tailZ + 0.08*L},
		mgldVec3{0, -0.18 * maxH, tailZ + 0.04*L},
		0.05*maxW, 0.04*maxW, 6, true, true)
}

// --- Preset 2: Delta-Wing Rogallo Hang Glider ---

func mgldBuildHangGlider(cfg mgldNormalizedOpts, rng *mgldRNG, ms *mgldMeshSet) {
	span := cfg.wingspan
	halfSpan := span * 0.5
	L := cfg.length
	segs := cfg.segments
	billowVar := 1.0 + (rng.Float64()-0.5)*0.06

	// Nose at +Z = +0.52*L, keel extends back to -0.48*L.
	noseZ := 0.52 * L
	wingY := 0.56 * L // elevated above A-frame control bar so pilot space is underneath
	// Combine Rogallo base delta sweep with user sweepAngle.
	effSweepRad := math.Max(0.28, 0.34+0.45*cfg.sweepRad)
	tanSweep := math.Tan(effSweepRad)
	tanDih := math.Tan(cfg.dihedralRad)

	// Leading-edge wingtip coordinates.
	tipZ := noseZ - halfSpan*tanSweep
	if noseZ-tipZ > 0.92*L {
		tipZ = noseZ - 0.92*L
	}
	tipY := wingY + halfSpan*tanDih
	keelTailZ := noseZ - 0.72*L

	sparR := math.Max(0.018, 0.0055*span)
	tubeSides := max(8, segs/2)

	// Central aluminum keel tube.
	nosePt := mgldVec3{0, wingY, noseZ}
	keelTailPt := mgldVec3{0, wingY + 0.015*L, keelTailZ}
	mgldAddTube(&ms.frame, nosePt, keelTailPt, sparR*1.08, sparR*0.95, tubeSides, true, true)

	// Nose plate bracket.
	mgldAddBoxOriented(&ms.accent,
		mgldVec3{0, wingY, noseZ + sparR},
		mgldVec3{1, 0, 0}, mgldVec3{0, 1, 0}, mgldVec3{0, 0, 1},
		sparR*4.2, sparR*2.4, sparR*5.5)

	// Leading-edge aluminum spars + crossbar + billowed Dacron delta sail.
	crossbarFrac := 0.48
	var leftCross, rightCross mgldVec3

	for _, sign := range []float64{-1, 1} {
		tipPt := mgldVec3{sign * halfSpan, tipY, tipZ}
		mgldAddTube(&ms.frame, nosePt, tipPt, sparR*1.05, sparR*0.72, tubeSides, true, true)

		cbPt := mgldLerp(nosePt, tipPt, crossbarFrac)
		if sign < 0 {
			leftCross = cbPt
		} else {
			rightCross = cbPt
		}

		// Billowed Dacron delta sail grid: u along span [0..1], v along chord [0..1] (0=LE, 1=TE).
		nu := 10
		nv := 7
		sailGrid := make([][]mgldVec3, nu)
		accentGrid := make([][]mgldVec3, nu)
		for i := 0; i < nu; i++ {
			u := float64(i) / float64(nu-1)
			le := mgldLerp(nosePt, tipPt, u)
			// Trailing edge sweeps forward slightly in a double-lobed Rogallo curve.
			teX := sign * halfSpan * (0.04 + 0.96*u)
			teZ := keelTailZ + (tipZ-keelTailZ)*math.Pow(u, 0.82) + 0.08*L*math.Sin(math.Pi*u)
			teY := wingY + u*(tipY-wingY) - 0.02*L*math.Sin(math.Pi*u)
			te := mgldVec3{teX, teY, teZ}

			sailGrid[i] = make([]mgldVec3, nv)
			accentGrid[i] = make([]mgldVec3, 3)
			for j := 0; j < nv; j++ {
				v := float64(j) / float64(nv-1)
				p := mgldLerp(le, te, v)
				// Smooth aerodynamic billow arch across chord and mid-span lobe.
				billow := 0.055 * L * billowVar * math.Sin(math.Pi*v) * math.Sin(math.Pi*math.Pow(u, 0.72))
				p.y += billow
				sailGrid[i][j] = p
			}
			// Leading-edge accent stripe panel (v = 0..0.24).
			for j := 0; j < 3; j++ {
				v := float64(j) * 0.12
				p := mgldLerp(le, te, v)
				billow := 0.055 * L * billowVar * math.Sin(math.Pi*v) * math.Sin(math.Pi*math.Pow(u, 0.72))
				p.y += billow + 0.005*L
				accentGrid[i][j] = p
			}
		}
		mgldAddThinGridSurface(&ms.wing, sailGrid, math.Max(0.012, 0.0035*span))
		mgldAddThinGridSurface(&ms.accent, accentGrid, math.Max(0.008, 0.0022*span))

		// Optional wingtip sprog fins when winglets enabled.
		if cfg.winglets {
			finH := math.Max(0.24, 0.055*span)
			p00 := tipPt
			p10 := mgldAdd(tipPt, mgldVec3{0, 0, 0.14 * L})
			p11 := mgldAdd(tipPt, mgldVec3{sign * 0.06 * span, finH, -0.02 * L})
			p01 := mgldAdd(tipPt, mgldVec3{sign * 0.06 * span, finH * 0.82, -0.14 * L})
			mgldAddThinQuadPanel(&ms.accent, p00, p10, p11, p01, sparR*0.45)
		}
	}

	// Internal aluminum crossbar connecting left & right leading edges.
	crossCenter := mgldVec3{0, wingY + 0.02*L, (leftCross.z+rightCross.z)*0.5 - 0.04*L}
	mgldAddTube(&ms.frame, leftCross, crossCenter, sparR*0.88, sparR*0.92, tubeSides, true, true)
	mgldAddTube(&ms.frame, crossCenter, rightCross, sparR*0.92, sparR*0.88, tubeSides, true, true)

	// Kingpost mast rising above the keel junction.
	kpBase := mgldVec3{0, wingY, crossCenter.z + 0.03*L}
	kpTop := mgldVec3{0, wingY + 0.28*L, crossCenter.z - 0.02*L}
	mgldAddTube(&ms.frame, kpBase, kpTop, sparR*0.80, sparR*0.58, tubeSides, true, true)

	// Triangular A-frame control bar hanging beneath the keel.
	barY := wingY - 0.44*L
	barHalfW := math.Min(0.14*span, 0.42*L)
	barZ := kpBase.z + 0.05*L
	barLeft := mgldVec3{-barHalfW, barY, barZ}
	barRight := mgldVec3{barHalfW, barY, barZ}
	mgldAddTube(&ms.frame, kpBase, barLeft, sparR*0.78, sparR*0.72, tubeSides, true, true)
	mgldAddTube(&ms.frame, kpBase, barRight, sparR*0.78, sparR*0.72, tubeSides, true, true)
	mgldAddTube(&ms.frame, barLeft, barRight, sparR*0.82, sparR*0.82, tubeSides, true, true)
	// Control bar padded grip sleeves.
	mgldAddTube(&ms.accent, mgldLerp(barLeft, barRight, 0.14), mgldLerp(barLeft, barRight, 0.34), sparR*1.12, sparR*1.12, tubeSides, true, true)
	mgldAddTube(&ms.accent, mgldLerp(barLeft, barRight, 0.66), mgldLerp(barLeft, barRight, 0.86), sparR*1.12, sparR*1.12, tubeSides, true, true)

	// Pilot hang loop strap suspended from keel apex.
	hangBot := mgldVec3{0, barY + 0.18*L, barZ - 0.08*L}
	mgldAddTube(&ms.accent, kpBase, hangBot, sparR*0.42, sparR*0.42, 6, true, true)

	// Tensioned rigging wires (kingpost top to nose, tail, and wingtips; A-frame corners to nose, tail, and crossbars).
	wireR := sparR * 0.22
	mgldAddTube(&ms.frame, kpTop, nosePt, wireR, wireR, 6, true, true)
	mgldAddTube(&ms.frame, kpTop, keelTailPt, wireR, wireR, 6, true, true)
	mgldAddTube(&ms.frame, barLeft, nosePt, wireR, wireR, 6, true, true)
	mgldAddTube(&ms.frame, barRight, nosePt, wireR, wireR, 6, true, true)
	mgldAddTube(&ms.frame, barLeft, keelTailPt, wireR, wireR, 6, true, true)
	mgldAddTube(&ms.frame, barRight, keelTailPt, wireR, wireR, 6, true, true)
	mgldAddTube(&ms.frame, kpTop, leftCross, wireR, wireR, 6, true, true)
	mgldAddTube(&ms.frame, kpTop, rightCross, wireR, wireR, 6, true, true)
	mgldAddTube(&ms.frame, barLeft, leftCross, wireR, wireR, 6, true, true)
	mgldAddTube(&ms.frame, barRight, rightCross, wireR, wireR, 6, true, true)
}

// --- Preset 3: Open-World RPG Wooden-and-Cloth Wind Paraglider ---

func mgldBuildRPG(cfg mgldNormalizedOpts, rng *mgldRNG, ms *mgldMeshSet) {
	span := cfg.wingspan
	halfSpan := span * 0.5
	L := cfg.length
	segs := cfg.segments
	flutterPhase := rng.Float64() * math.Pi * 2.0

	canopyY := 0.68 * L
	frontZ := 0.44 * L
	rearZ := -0.44 * L
	woodR := math.Max(0.018, 0.014*span)
	tubeSides := max(8, segs/2)
	tanDih := math.Tan(cfg.dihedralRad)
	tanSweep := math.Tan(cfg.sweepRad)

	// Central carved wooden spine beam.
	spineFront := mgldVec3{0, canopyY + 0.03*L, frontZ}
	spineRear := mgldVec3{0, canopyY - 0.01*L, rearZ}
	mgldAddTube(&ms.frame, spineFront, spineRear, woodR*1.15, woodR*0.95, tubeSides, true, true)
	// Decorative carved wooden finial at nose of spine.
	mgldAddTube(&ms.frame, spineFront, mgldVec3{0, canopyY + 0.06*L, frontZ + 0.09*L}, woodR*1.3, woodR*0.35, tubeSides, true, true)

	// Arched wooden main spar & canvas panels on left and right.
	for _, sign := range []float64{-1, 1} {
		// Curved wooden leading-edge spar.
		sparPts := make([]mgldVec3, 7)
		sparRadii := make([]float64, 7)
		for i := 0; i < 7; i++ {
			u := float64(i) / 6.0
			x := sign * u * halfSpan
			archY := canopyY + 0.04*L*math.Sin(math.Pi*u) + u*halfSpan*tanDih - 0.05*L*u*u
			z := frontZ - u*halfSpan*tanSweep - 0.10*L*u*u
			sparPts[i] = mgldVec3{x, archY, z}
			sparRadii[i] = woodR * (1.12 - 0.32*u)
		}
		mgldAddPolylineTube(&ms.frame, sparPts, sparRadii, tubeSides, true, true)

		// Rear curved wooden spar / batten edge.
		rearPts := make([]mgldVec3, 7)
		rearRadii := make([]float64, 7)
		for i := 0; i < 7; i++ {
			u := float64(i) / 6.0
			x := sign * u * halfSpan * 0.96
			archY := canopyY - 0.01*L + 0.03*L*math.Sin(math.Pi*u) + u*halfSpan*tanDih - 0.06*L*u*u
			z := rearZ - u*halfSpan*tanSweep*0.65 + 0.14*L*u*u
			rearPts[i] = mgldVec3{x, archY, z}
			rearRadii[i] = woodR * (0.78 - 0.22*u)
		}
		mgldAddPolylineTube(&ms.frame, rearPts, rearRadii, tubeSides, true, true)

		// 3 wooden ribs spanning front-to-rear across each wing.
		for _, ri := range []int{2, 4, 6} {
			mgldAddTube(&ms.frame, sparPts[ri], rearPts[ri], woodR*0.68, woodR*0.58, 6, true, true)
		}

		// Stitched-canvas wing panel with gentle quilted billow between ribs.
		nu := 13
		nv := 7
		canvasGrid := make([][]mgldVec3, nu)
		trimGrid := make([][]mgldVec3, nu)
		for i := 0; i < nu; i++ {
			u := float64(i) / float64(nu-1)
			fIdx := u * 6.0
			k0 := min(5, int(fIdx))
			kt := fIdx - float64(k0)
			le := mgldLerp(sparPts[k0], sparPts[k0+1], kt)
			te := mgldLerp(rearPts[k0], rearPts[k0+1], kt)

			// Scalloped quilted pillow effect between ribs at u = 0, 1/3, 2/3, 1.
			ribWave := math.Abs(math.Sin(3.0 * math.Pi * u))
			canvasGrid[i] = make([]mgldVec3, nv)
			trimGrid[i] = make([]mgldVec3, 3)
			for j := 0; j < nv; j++ {
				v := float64(j) / float64(nv-1)
				p := mgldLerp(le, te, v)
				p.y += (0.045*L + 0.018*L*ribWave) * math.Sin(math.Pi*v)
				canvasGrid[i][j] = p
			}
			// Accent embroidered trailing-edge trim band.
			for j := 0; j < 3; j++ {
				v := 0.78 + float64(j)*0.11
				p := mgldLerp(le, te, v)
				p.y += (0.045*L+0.018*L*ribWave)*math.Sin(math.Pi*v) + 0.006*L
				trimGrid[i][j] = p
			}
		}
		mgldAddThinGridSurface(&ms.wing, canvasGrid, math.Max(0.012, 0.005*span))
		mgldAddThinGridSurface(&ms.accent, trimGrid, math.Max(0.008, 0.003*span))

		// Twin fluttering cloth ribbons trailing from wingtip rear corner.
		ribOrigin := rearPts[6]
		ribLen := 0.58 * L
		ribW := math.Max(0.045, 0.032*span)
		ribSteps := 9
		ribGrid := make([][]mgldVec3, ribSteps)
		for i := 0; i < ribSteps; i++ {
			t := float64(i) / float64(ribSteps-1)
			w := ribW * (1.0 - 0.55*t)
			swayX := sign * 0.04 * span * math.Sin(t*math.Pi*2.2+flutterPhase) * t
			waveY := 0.045 * L * math.Sin(t*math.Pi*2.8+flutterPhase*1.3) * t
			cx := ribOrigin.x + swayX
			cy := ribOrigin.y - 0.08*L*t + waveY
			cz := ribOrigin.z - ribLen*t
			ribGrid[i] = []mgldVec3{
				{cx - w*0.5, cy, cz},
				{cx + w*0.5, cy, cz},
			}
		}
		mgldAddThinGridSurface(&ms.accent, ribGrid, math.Max(0.006, 0.002*span))

		// Optional carved upturned wooden wingtip curls when winglets enabled.
		if cfg.winglets {
			tip := sparPts[6]
			curlPts := []mgldVec3{
				tip,
				mgldAdd(tip, mgldVec3{sign * 0.035 * span, 0.06 * L, -0.02 * L}),
				mgldAdd(tip, mgldVec3{sign * 0.045 * span, 0.14 * L, -0.07 * L}),
				mgldAdd(tip, mgldVec3{sign * 0.025 * span, 0.19 * L, -0.11 * L}),
			}
			curlR := []float64{woodR * 0.78, woodR * 0.65, woodR * 0.48, woodR * 0.25}
			mgldAddPolylineTube(&ms.frame, curlPts, curlR, 6, true, true)
		}
	}

	// Suspended carved wooden crossbar handle + twin angled grip struts + cloth hand wraps.
	handleY := canopyY - 0.42*L
	handleZ := 0.04 * L
	handleHalfW := math.Min(0.24*span, 0.36*L)
	hLeft := mgldVec3{-handleHalfW, handleY, handleZ}
	hRight := mgldVec3{handleHalfW, handleY, handleZ}
	mgldAddTube(&ms.frame, hLeft, hRight, woodR*1.05, woodR*1.05, tubeSides, true, true)
	// Carved end knobs on handle.
	mgldAddTube(&ms.frame, hLeft, mgldVec3{-handleHalfW - woodR*2.2, handleY, handleZ}, woodR*1.35, woodR*0.65, tubeSides, true, true)
	mgldAddTube(&ms.frame, hRight, mgldVec3{handleHalfW + woodR*2.2, handleY, handleZ}, woodR*1.35, woodR*0.65, tubeSides, true, true)

	// Twin angled wooden struts up to central spine & inner wing spars.
	for _, sign := range []float64{-1, 1} {
		bot := mgldVec3{sign * handleHalfW * 0.72, handleY, handleZ}
		topFront := mgldVec3{sign * halfSpan * 0.22, canopyY + 0.02*L, frontZ * 0.55}
		topRear := mgldVec3{sign * halfSpan * 0.16, canopyY, rearZ * 0.35}
		mgldAddTube(&ms.frame, bot, topFront, woodR*0.72, woodR*0.65, 6, true, true)
		mgldAddTube(&ms.frame, bot, topRear, woodR*0.65, woodR*0.58, 6, true, true)
		// Cloth grip wrap on handle.
		mgldAddTube(&ms.accent,
			mgldVec3{sign * handleHalfW * 0.22, handleY, handleZ},
			mgldVec3{sign * handleHalfW * 0.62, handleY, handleZ},
			woodR*1.28, woodR*1.28, tubeSides, true, true)
	}
}

// --- Preset 4: Da Vinci Renaissance Flapping Ornithopter Glider ---

func mgldBuildDaVinci(cfg mgldNormalizedOpts, rng *mgldRNG, ms *mgldMeshSet) {
	span := cfg.wingspan
	halfSpan := span * 0.5
	L := cfg.length
	segs := cfg.segments
	archJitter := 1.0 + (rng.Float64()-0.5)*0.04

	bodyY := 0.22 * L
	sparR := math.Max(0.022, 0.007*span)
	tubeSides := max(8, segs/2)
	tanDih := math.Tan(cfg.dihedralRad)
	tanSweep := math.Tan(cfg.sweepRad)

	// Woven/timber pilot harness cradle frame along Z.
	cradleW := math.Min(0.11*span, 0.26*L)
	cradleFrontZ := 0.38 * L
	cradleRearZ := -0.44 * L

	for _, sign := range []float64{-1, 1} {
		// Longitudinal wooden cradle rails.
		mgldAddTube(&ms.frame,
			mgldVec3{sign * cradleW * 0.5, bodyY, cradleFrontZ},
			mgldVec3{sign * cradleW * 0.42, bodyY + 0.03*L, cradleRearZ},
			sparR*0.95, sparR*0.78, tubeSides, true, true)
		// Side upright harness hoop supports.
		mgldAddTube(&ms.frame,
			mgldVec3{sign * cradleW * 0.5, bodyY, 0.14 * L},
			mgldVec3{sign * cradleW * 0.55, bodyY + 0.16*L, 0.10 * L},
			sparR*0.78, sparR*0.72, 6, true, true)
	}
	// Cross-beams & foot stirrup bar.
	for _, zf := range []float64{0.34, 0.12, -0.14, -0.38} {
		w := cradleW * (0.5 - 0.06*(0.34-zf))
		y := bodyY + 0.03*L*(0.34-zf)/0.72
		mgldAddTube(&ms.frame, mgldVec3{-w, y, zf * L}, mgldVec3{w, y, zf * L}, sparR*0.75, sparR*0.75, 6, true, true)
	}
	// Shoulder arch yoke bar.
	yokeY := bodyY + 0.16*L
	mgldAddTube(&ms.frame, mgldVec3{-cradleW * 0.55, yokeY, 0.10 * L}, mgldVec3{cradleW * 0.55, yokeY, 0.10 * L}, sparR*0.95, sparR*0.95, tubeSides, true, true)

	// Articulated wooden-ribbed bat-wing ornithopter wings with scalloped parchment membranes & brass hinges.
	wingRootY := yokeY
	wingRootZ := 0.12 * L

	for _, sign := range []float64{-1, 1} {
		shoulder := mgldVec3{sign * cradleW * 0.54, wingRootY, wingRootZ}
		elbow := mgldVec3{
			sign * halfSpan * 0.44,
			wingRootY + halfSpan*0.44*tanDih + 0.09*L*archJitter,
			wingRootZ + 0.06*L - halfSpan*0.44*tanSweep*0.5,
		}
		wrist := mgldVec3{
			sign * halfSpan * 0.74,
			wingRootY + halfSpan*0.74*tanDih + 0.04*L*archJitter,
			wingRootZ - halfSpan*0.74*tanSweep*0.85,
		}
		tip := mgldVec3{
			sign * halfSpan,
			wingRootY + halfSpan*tanDih - 0.04*L,
			wingRootZ - halfSpan*tanSweep*1.15 - 0.08*L,
		}

		// Main articulated leading-edge wooden spar (shoulder -> elbow -> wrist -> tip).
		mgldAddTube(&ms.frame, shoulder, elbow, sparR*1.12, sparR*0.98, tubeSides, true, true)
		mgldAddTube(&ms.frame, elbow, wrist, sparR*0.98, sparR*0.82, tubeSides, true, true)
		mgldAddTube(&ms.frame, wrist, tip, sparR*0.82, sparR*0.50, tubeSides, true, true)

		// Brass hinge knuckles at shoulder, elbow, and wrist.
		for _, joint := range []mgldVec3{shoulder, elbow, wrist} {
			mgldAddBoxOriented(&ms.accent, joint,
				mgldVec3{1, 0, 0}, mgldVec3{0, 1, 0}, mgldVec3{0, 0, 1},
				sparR*3.4, sparR*3.0, sparR*3.4)
			mgldAddTube(&ms.accent,
				mgldAdd(joint, mgldVec3{0, -sparR * 2.0, 0}),
				mgldAdd(joint, mgldVec3{0, sparR * 2.0, 0}),
				sparR*0.75, sparR*0.75, 8, true, true)
		}

		// 5 radiating bat-wing finger ribs with curved profiles.
		ribStarts := []mgldVec3{
			shoulder,
			mgldLerp(shoulder, elbow, 0.60),
			elbow,
			wrist,
			wrist,
		}
		ribEnds := []mgldVec3{
			{sign * cradleW * 0.46, bodyY + 0.04*L, -0.34 * L},
			{sign * halfSpan * 0.28, wingRootY + halfSpan*0.28*tanDih - 0.05*L, -0.36 * L},
			{sign * halfSpan * 0.54, wingRootY + halfSpan*0.54*tanDih - 0.03*L, -0.32*L - halfSpan*0.35*tanSweep},
			{sign * halfSpan * 0.78, wingRootY + halfSpan*0.78*tanDih - 0.04*L, -0.24*L - halfSpan*0.70*tanSweep},
			tip,
		}

		ribCurves := make([][]mgldVec3, len(ribStarts))
		const curvePts = 6
		for r := range ribStarts {
			pts := make([]mgldVec3, curvePts)
			rads := make([]float64, curvePts)
			for k := 0; k < curvePts; k++ {
				t := float64(k) / float64(curvePts-1)
				p := mgldLerp(ribStarts[r], ribEnds[r], t)
				p.y += 0.055 * L * archJitter * math.Sin(math.Pi*t)
				pts[k] = p
				rads[k] = sparR * (0.72 - 0.34*t)
			}
			ribCurves[r] = pts
			mgldAddPolylineTube(&ms.frame, pts, rads, 6, true, true)
		}

		// Stretched parchment wing membranes spanning each adjacent rib pair with scalloped trailing edge.
		for r := 0; r < len(ribCurves)-1; r++ {
			nu := 6
			nv := curvePts
			memGrid := make([][]mgldVec3, nu)
			for i := 0; i < nu; i++ {
				u := float64(i) / float64(nu-1)
				memGrid[i] = make([]mgldVec3, nv)
				for j := 0; j < nv; j++ {
					v := float64(j) / float64(nv-1)
					p := mgldLerp(ribCurves[r][j], ribCurves[r+1][j], u)
					// Scalloped bat-wing arch along trailing edge (v -> 1).
					scallop := 0.065 * L * math.Sin(math.Pi*u) * v * v
					p.z += scallop
					p.y += 0.025 * L * math.Sin(math.Pi*u) * math.Sin(math.Pi*v)
					memGrid[i][j] = p
				}
			}
			mgldAddThinGridSurface(&ms.wing, memGrid, math.Max(0.010, 0.0032*span))
		}

		// Optional upturned Da Vinci bat-tip spur when winglets enabled.
		if cfg.winglets {
			spurPts := []mgldVec3{
				tip,
				mgldAdd(tip, mgldVec3{sign * 0.03 * span, 0.08 * L, -0.03 * L}),
				mgldAdd(tip, mgldVec3{sign * 0.04 * span, 0.16 * L, -0.07 * L}),
			}
			mgldAddPolylineTube(&ms.frame, spurPts, []float64{sparR * 0.55, sparR * 0.42, sparR * 0.22}, 6, true, true)
			mgldAddThinQuadPanel(&ms.wing,
				tip,
				mgldAdd(tip, mgldVec3{-sign * 0.04 * span, -0.01 * L, -0.06 * L}),
				spurPts[2],
				spurPts[1],
				math.Max(0.006, 0.002*span))
		}
	}

	// Renaissance parchment fan tail vane at rear of harness cradle.
	tailBase := mgldVec3{0, bodyY + 0.03*L, cradleRearZ}
	tailFanW := math.Min(0.18*span, 0.34*L)
	tailFanL := 0.22 * L
	tailGrid := make([][]mgldVec3, 5)
	for i := 0; i < 5; i++ {
		u := float64(i)/4.0*2.0 - 1.0 // -1..+1
		tailGrid[i] = []mgldVec3{
			mgldAdd(tailBase, mgldVec3{u * cradleW * 0.35, 0, 0}),
			mgldAdd(tailBase, mgldVec3{u * tailFanW * 0.5, 0.04 * L, -tailFanL}),
		}
		mgldAddTube(&ms.frame, tailGrid[i][0], tailGrid[i][1], sparR*0.42, sparR*0.26, 6, true, true)
	}
	mgldAddThinGridSurface(&ms.wing, tailGrid, math.Max(0.008, 0.0025*span))
}

// --- Preset 5: Sci-Fi Energy-Wing Exo-Glider ---

func mgldBuildSciFi(cfg mgldNormalizedOpts, rng *mgldRNG, ms *mgldMeshSet) {
	span := cfg.wingspan
	halfSpan := span * 0.5
	L := cfg.length
	segs := cfg.segments
	pulseScale := 1.0 + (rng.Float64()-0.5)*0.05

	packW := math.Min(0.24*span, 0.52*L)
	packH := 0.34 * L
	packL := 0.72 * L
	packY := 0.38 * L
	tanDih := math.Tan(cfg.dihedralRad)
	tanSweep := math.Tan(math.Max(0.22, cfg.sweepRad+0.18))
	tubeSides := max(8, segs/2)

	// Faceted dark-carbon dorsal jetpack / exo-spine chassis.
	spineRings := make([][]mgldVec3, 6)
	spineZ := []float64{0.48 * L, 0.32 * L, 0.08 * L, -0.18 * L, -0.38 * L, -0.50 * L}
	spineWX := []float64{0.28, 0.48, 0.54, 0.48, 0.36, 0.22}
	spineHY := []float64{0.24, 0.42, 0.50, 0.44, 0.32, 0.18}
	for i := 0; i < 6; i++ {
		rx := packW * spineWX[i]
		ry := packH * spineHY[i]
		z := spineZ[i]
		// Octagonal stealth armor cross-section.
		ring := []mgldVec3{
			{rx, packY - ry*0.35, z},
			{rx * 0.72, packY + ry*0.65, z},
			{rx * 0.28, packY + ry, z},
			{-rx * 0.28, packY + ry, z},
			{-rx * 0.72, packY + ry*0.65, z},
			{-rx, packY - ry*0.35, z},
			{-rx * 0.65, packY - ry*0.85, z},
			{rx * 0.65, packY - ry*0.85, z},
		}
		spineRings[i] = ring
	}
	mgldAddLoftRings(&ms.wing, spineRings, true, true)

	// Tinted forward sensor/visor pod on upper dorsal spine.
	visorRings := make([][]mgldVec3, 4)
	for i := 0; i < 4; i++ {
		u := float64(i) / 3.0
		z := 0.36*L - u*0.24*L
		s := math.Sin(math.Pi * (0.15 + 0.7*u))
		rx := packW * 0.26 * s
		ry := packH * 0.22 * s
		y0 := packY + packH*0.36
		visorRings[i] = []mgldVec3{
			{rx, y0, z},
			{rx * 0.5, y0 + ry, z},
			{-rx * 0.5, y0 + ry, z},
			{-rx, y0, z},
			{-rx * 0.6, y0 - ry*0.25, z},
			{rx * 0.6, y0 - ry*0.25, z},
		}
	}
	mgldAddLoftRings(&ms.glass, visorRings, true, true)

	// Ergonomic dark carbon chest/shoulder harness frame beneath pack.
	for _, sign := range []float64{-1, 1} {
		strapPts := []mgldVec3{
			{sign * packW * 0.34, packY + packH*0.10, 0.28 * L},
			{sign * packW * 0.42, packY - packH*0.45, 0.22 * L},
			{sign * packW * 0.36, packY - packH*0.85, 0.02 * L},
			{sign * packW * 0.30, packY - packH*0.60, -0.22 * L},
		}
		strapR := []float64{packW * 0.07, packW * 0.065, packW * 0.06, packW * 0.065}
		mgldAddPolylineTube(&ms.frame, strapPts, strapR, 8, true, true)
	}
	// Harness chest cross-latch.
	mgldAddBoxOriented(&ms.accent,
		mgldVec3{0, packY - packH*0.72, 0.14 * L},
		mgldVec3{1, 0, 0}, mgldVec3{0, 1, 0}, mgldVec3{0, 0, 1},
		packW*0.72, packH*0.14, packL*0.12)

	// Twin micro-thruster nozzles at aft lower flanks with glowing cyan inner plasma cores.
	thrusterR := math.Max(0.055, packW*0.22)
	for _, sign := range []float64{-1, 1} {
		tFront := mgldVec3{sign * packW * 0.38, packY - packH*0.18, -0.22 * L}
		tBack := mgldVec3{sign * packW * 0.44, packY - packH*0.24, -0.54 * L}
		// Outer titanium nozzle cowling.
		mgldAddTube(&ms.accent, tFront, tBack, thrusterR*1.12, thrusterR*0.86, tubeSides, true, true)
		// Glowing cyan plasma thruster core & exhaust plume cone.
		tCore := mgldVec3{sign * packW * 0.45, packY - packH*0.25, -0.56 * L}
		tPlume := mgldVec3{sign * packW * 0.48, packY - packH*0.28, -0.74 * L}
		mgldAddTube(&ms.glow, mgldLerp(tFront, tBack, 0.72), tCore, thrusterR*0.64, thrusterR*0.58, tubeSides, true, true)
		mgldAddTube(&ms.glow, tCore, tPlume, thrusterR*0.52, thrusterR*0.08, tubeSides, true, true)
	}

	// Armored wing-root emitter pylons + swept glowing cyan energy-plasma wing blades.
	wingRootY := packY + packH*0.14
	wingRootZ := 0.12 * L

	for _, sign := range []float64{-1, 1} {
		// Carbon-titanium emitter pylon extending from pack out to 28% half-span.
		pylonRoot := mgldVec3{sign * packW * 0.44, wingRootY, wingRootZ}
		pylonMid := mgldVec3{
			sign * halfSpan * 0.28,
			wingRootY + halfSpan*0.28*tanDih,
			wingRootZ - halfSpan*0.28*tanSweep*0.75,
		}
		pylonDir := mgldSub(pylonMid, pylonRoot)
		pylonLen := mgldLen(pylonDir)
		mgldAddBoxOriented(&ms.wing,
			mgldLerp(pylonRoot, pylonMid, 0.5),
			mgldUnit(pylonDir),
			mgldVec3{0, 1, 0},
			mgldVec3{0, 0, 1},
			pylonLen, packH*0.22, packL*0.34)
		// Emitter trim collar at pylon tip.
		mgldAddBoxOriented(&ms.accent,
			pylonMid,
			mgldUnit(pylonDir),
			mgldVec3{0, 1, 0},
			mgldVec3{0, 0, 1},
			packW*0.18, packH*0.28, packL*0.38)

		// Swept primary translucent glowing energy-plasma wing blade (25% -> 100% half-span).
		bladeSteps := 6
		bladeRings := make([][]mgldVec3, bladeSteps)
		maxFrac := 1.0
		if cfg.winglets {
			maxFrac = 0.93
		}
		var bladeTipLE mgldVec3
		rootChord := 0.44 * L * pulseScale
		tipChord := 0.14 * L
		for i := 0; i < bladeSteps; i++ {
			u := float64(i) / float64(bladeSteps-1)
			spanFrac := 0.24 + u*(maxFrac-0.24)
			x := sign * halfSpan * spanFrac
			y := wingRootY + halfSpan*spanFrac*tanDih
			zLE := wingRootZ - halfSpan*spanFrac*tanSweep
			chord := rootChord + (tipChord-rootChord)*math.Pow(u, 0.85)
			thick := chord * (0.075 - 0.035*u)
			// Faceted diamond-airfoil plasma blade cross-section (6 vertices).
			bladeRings[i] = []mgldVec3{
				{x, y, zLE},
				{x, y + thick*0.55, zLE - chord*0.28},
				{x, y + thick*0.22, zLE - chord*0.72},
				{x, y, zLE - chord},
				{x, y - thick*0.22, zLE - chord*0.72},
				{x, y - thick*0.55, zLE - chord*0.28},
			}
			if i == bladeSteps-1 {
				bladeTipLE = mgldVec3{x, y, zLE}
			}
		}
		mgldAddLoftRings(&ms.glow, bladeRings, true, true)

		// Secondary lower-aft energy feather blade for sleek multi-layered sci-fi silhouette.
		subRings := make([][]mgldVec3, 4)
		for i := 0; i < 4; i++ {
			u := float64(i) / 3.0
			spanFrac := 0.26 + u*0.48
			x := sign * halfSpan * spanFrac
			y := wingRootY - packH*0.14 + halfSpan*spanFrac*tanDih*0.85
			zLE := wingRootZ - 0.22*L - halfSpan*spanFrac*tanSweep*1.12
			chord := (0.24 - 0.14*u) * L
			thick := chord * 0.06
			subRings[i] = []mgldVec3{
				{x, y, zLE},
				{x, y + thick*0.5, zLE - chord*0.35},
				{x, y, zLE - chord},
				{x, y - thick*0.5, zLE - chord*0.35},
			}
		}
		mgldAddLoftRings(&ms.glow, subRings, true, true)

		// Optional upturned glowing plasma winglet fins.
		if cfg.winglets {
			wlH := math.Max(0.22, 0.09*span)
			p00 := bladeTipLE
			p10 := mgldAdd(bladeTipLE, mgldVec3{0, 0, -tipChord})
			p11 := mgldAdd(bladeTipLE, mgldVec3{sign * 0.07 * halfSpan, wlH * 0.85, -tipChord * 1.15})
			p01 := mgldAdd(bladeTipLE, mgldVec3{sign * 0.07 * halfSpan, wlH, -tipChord * 0.45})
			mgldAddThinQuadPanel(&ms.glow, p00, p10, p11, p01, 0.008*L)
		}
	}
}

// --- Math, color, RNG, and atomic I/O helpers ---

func mgldNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mgldRNG struct {
	state uint64
}

func mgldNewRNG(seed int64) *mgldRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mgldRNG{state: s}
}

func (r *mgldRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgldRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mgldCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mgldCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgldCleanZero(v[0]), mgldCleanZero(v[1]), mgldCleanZero(v[2])}
}

func mgldIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgldParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mgldSRGBToLinear(float64(r) / 255.0),
		mgldSRGBToLinear(float64(g) / 255.0),
		mgldSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mgldSRGBToLinear(c float64) float64 {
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

func mgldWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshglider-*.tmp")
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
