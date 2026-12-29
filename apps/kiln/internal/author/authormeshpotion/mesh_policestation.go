package authormeshpotion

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
	mpolDefaultPreset   = "precinct"
	mpolDefaultBollards = 6
	mpolDefaultSegments = 16
	mpolDefaultSeed     = int64(1)

	mpolMinStories  = 1
	mpolMaxStories  = 12
	mpolMinBollards = 0
	mpolMaxBollards = 24
	mpolMinSegments = 8
	mpolMaxSegments = 48
)

// MeshPolicestationOptions configures BuildMeshPolicestation and WriteMeshPolicestationGLB.
type MeshPolicestationOptions struct {
	Preset        string
	Width         float64
	Depth         float64
	Height        float64
	Stories       int
	AntennaHeight float64
	Bollards      int
	Segments      int
	Seed          int64
	WallColor     string
	TrimColor     string
	GlassColor    string
	BlueColor     string
	LightColor    string
}

// DefaultMeshPolicestationOptions returns default procedural police station generator options.
// Zero dimension/story/antenna values and empty hex colors resolve to preset-specific defaults.
func DefaultMeshPolicestationOptions() MeshPolicestationOptions {
	return MeshPolicestationOptions{
		Preset:        mpolDefaultPreset,
		Width:         0,
		Depth:         0,
		Height:        0,
		Stories:       0,
		AntennaHeight: 0,
		Bollards:      mpolDefaultBollards,
		Segments:      mpolDefaultSegments,
		Seed:          mpolDefaultSeed,
	}
}

// MeshPolicestationReport summarizes a BuildMeshPolicestation or WriteMeshPolicestationGLB run.
type MeshPolicestationReport struct {
	Output        string     `json:"output,omitempty"`
	Preset        string     `json:"preset"`
	Width         float64    `json:"width"`
	Depth         float64    `json:"depth"`
	Height        float64    `json:"height"`
	Stories       int        `json:"stories"`
	AntennaHeight float64    `json:"antennaHeight"`
	Bollards      int        `json:"bollards"`
	Segments      int        `json:"segments"`
	Seed          int64      `json:"seed"`
	WallColor     string     `json:"wallColor"`
	TrimColor     string     `json:"trimColor"`
	GlassColor    string     `json:"glassColor"`
	BlueColor     string     `json:"blueColor"`
	LightColor    string     `json:"lightColor"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	Submeshes     int        `json:"submeshes"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

type mpolPresetDefaults struct {
	width         float64
	depth         float64
	height        float64
	stories       int
	antennaHeight float64
	wallColor     string
	trimColor     string
	glassColor    string
	blueColor     string
	lightColor    string
	metalColor    string
	wallRough     float32
	wallMetal     float32
	trimRough     float32
	trimMetal     float32
}

func mpolDefaultsForPreset(preset string) mpolPresetDefaults {
	switch preset {
	case "modern":
		return mpolPresetDefaults{
			width:         22.0,
			depth:         14.0,
			height:        15.2,
			stories:       4,
			antennaHeight: 6.0,
			wallColor:     "#c4c9ce",
			trimColor:     "#6a737d",
			glassColor:    "#23496d",
			blueColor:     "#1e88ff",
			lightColor:    "#ff4d3d",
			metalColor:    "#2f3740",
			wallRough:     0.68,
			wallMetal:     0.06,
			trimRough:     0.55,
			trimMetal:     0.18,
		}
	case "koban":
		return mpolPresetDefaults{
			width:         5.2,
			depth:         4.2,
			height:        3.8,
			stories:       1,
			antennaHeight: 1.5,
			wallColor:     "#dfe2e0",
			trimColor:     "#555d66",
			glassColor:    "#2c4a5e",
			blueColor:     "#2078e8",
			lightColor:    "#ff2929",
			metalColor:    "#2b3036",
			wallRough:     0.62,
			wallMetal:     0.04,
			trimRough:     0.50,
			trimMetal:     0.20,
		}
	case "sheriff":
		return mpolPresetDefaults{
			width:         12.0,
			depth:         8.4,
			height:        4.2,
			stories:       1,
			antennaHeight: 4.5,
			wallColor:     "#9a4d3a",
			trimColor:     "#6b4b32",
			glassColor:    "#2a3f4d",
			blueColor:     "#2468c8",
			lightColor:    "#ffbe5c",
			metalColor:    "#32363b",
			wallRough:     0.82,
			wallMetal:     0.02,
			trimRough:     0.76,
			trimMetal:     0.02,
		}
	case "cyberpunk":
		return mpolPresetDefaults{
			width:         18.0,
			depth:         13.0,
			height:        14.5,
			stories:       3,
			antennaHeight: 7.0,
			wallColor:     "#3a3f47",
			trimColor:     "#232830",
			glassColor:    "#152738",
			blueColor:     "#19d3ff",
			lightColor:    "#ff2442",
			metalColor:    "#1c2128",
			wallRough:     0.64,
			wallMetal:     0.22,
			trimRough:     0.46,
			trimMetal:     0.42,
		}
	default: // precinct
		return mpolPresetDefaults{
			width:         16.0,
			depth:         11.0,
			height:        11.4,
			stories:       3,
			antennaHeight: 6.5,
			wallColor:     "#8e4334",
			trimColor:     "#cbc2b1",
			glassColor:    "#223445",
			blueColor:     "#1d74ff",
			lightColor:    "#ffd07b",
			metalColor:    "#282d33",
			wallRough:     0.82,
			wallMetal:     0.02,
			trimRough:     0.74,
			trimMetal:     0.02,
		}
	}
}

type mpolNormalizedOpts struct {
	preset        string
	width         float64
	depth         float64
	height        float64
	stories       int
	antennaHeight float64
	bollards      int
	segments      int
	seed          int64
	wallHex       string
	trimHex       string
	glassHex      string
	blueHex       string
	lightHex      string
	wallLin       [3]float64
	trimLin       [3]float64
	glassLin      [3]float64
	blueLin       [3]float64
	lightLin      [3]float64
	metalLin      [3]float64
	spec          mpolPresetDefaults
}

func mpolNormalizeOptions(opts MeshPolicestationOptions) (mpolNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mpolDefaultPreset
	}
	switch preset {
	case "precinct", "modern", "koban", "sheriff", "cyberpunk":
	default:
		return mpolNormalizedOpts{}, fmt.Errorf("gen mesh policestation: unsupported preset %q (want precinct, modern, koban, sheriff, or cyberpunk)", opts.Preset)
	}

	spec := mpolDefaultsForPreset(preset)

	if !mpolIsFinite(opts.Width) || opts.Width < 0 {
		return mpolNormalizedOpts{}, fmt.Errorf("gen mesh policestation: width must be finite and >= 0, got %v", opts.Width)
	}
	width := opts.Width
	if width == 0 {
		width = spec.width
	}

	if !mpolIsFinite(opts.Depth) || opts.Depth < 0 {
		return mpolNormalizedOpts{}, fmt.Errorf("gen mesh policestation: depth must be finite and >= 0, got %v", opts.Depth)
	}
	depth := opts.Depth
	if depth == 0 {
		depth = spec.depth
	}

	if !mpolIsFinite(opts.Height) || opts.Height < 0 {
		return mpolNormalizedOpts{}, fmt.Errorf("gen mesh policestation: height must be finite and >= 0, got %v", opts.Height)
	}
	height := opts.Height
	if height == 0 {
		height = spec.height
	}

	if opts.Stories < 0 || opts.Stories > mpolMaxStories {
		return mpolNormalizedOpts{}, fmt.Errorf("gen mesh policestation: stories must be in [0, %d], got %d", mpolMaxStories, opts.Stories)
	}
	stories := opts.Stories
	if stories == 0 {
		stories = spec.stories
	}
	if stories < mpolMinStories {
		stories = mpolMinStories
	}

	if !mpolIsFinite(opts.AntennaHeight) || opts.AntennaHeight < 0 {
		return mpolNormalizedOpts{}, fmt.Errorf("gen mesh policestation: antenna-height must be finite and >= 0, got %v", opts.AntennaHeight)
	}
	antennaHeight := opts.AntennaHeight
	if antennaHeight == 0 {
		antennaHeight = spec.antennaHeight
	}

	if opts.Bollards < mpolMinBollards || opts.Bollards > mpolMaxBollards {
		return mpolNormalizedOpts{}, fmt.Errorf("gen mesh policestation: bollards must be in [%d, %d], got %d", mpolMinBollards, mpolMaxBollards, opts.Bollards)
	}

	if opts.Segments < mpolMinSegments || opts.Segments > mpolMaxSegments {
		return mpolNormalizedOpts{}, fmt.Errorf("gen mesh policestation: segments must be in [%d, %d], got %d", mpolMinSegments, mpolMaxSegments, opts.Segments)
	}

	wallHex, wallLin, err := mpolResolveColor("wall-color", opts.WallColor, spec.wallColor)
	if err != nil {
		return mpolNormalizedOpts{}, err
	}
	trimHex, trimLin, err := mpolResolveColor("trim-color", opts.TrimColor, spec.trimColor)
	if err != nil {
		return mpolNormalizedOpts{}, err
	}
	glassHex, glassLin, err := mpolResolveColor("glass-color", opts.GlassColor, spec.glassColor)
	if err != nil {
		return mpolNormalizedOpts{}, err
	}
	blueHex, blueLin, err := mpolResolveColor("blue-color", opts.BlueColor, spec.blueColor)
	if err != nil {
		return mpolNormalizedOpts{}, err
	}
	lightHex, lightLin, err := mpolResolveColor("light-color", opts.LightColor, spec.lightColor)
	if err != nil {
		return mpolNormalizedOpts{}, err
	}
	_, metalLin, err := mpolResolveColor("metal-color", "", spec.metalColor)
	if err != nil {
		return mpolNormalizedOpts{}, err
	}

	return mpolNormalizedOpts{
		preset:        preset,
		width:         width,
		depth:         depth,
		height:        height,
		stories:       stories,
		antennaHeight: antennaHeight,
		bollards:      opts.Bollards,
		segments:      opts.Segments,
		seed:          opts.Seed,
		wallHex:       wallHex,
		trimHex:       trimHex,
		glassHex:      glassHex,
		blueHex:       blueHex,
		lightHex:      lightHex,
		wallLin:       wallLin,
		trimLin:       trimLin,
		glassLin:      glassLin,
		blueLin:       blueLin,
		lightLin:      lightLin,
		metalLin:      metalLin,
		spec:          spec,
	}, nil
}

func mpolResolveColor(flagName, raw, fallback string) (string, [3]float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	lin, err := mpolParseHexRGBLinear(s)
	if err != nil {
		return "", [3]float64{}, diag.Usagef("-%s: %v", flagName, err)
	}
	return strings.ToLower(s), lin, nil
}

// mpolBuckets holds the six distinct PBR material submeshes for a police station.
type mpolBuckets struct {
	wall  mpolSubmesh
	trim  mpolSubmesh
	metal mpolSubmesh
	glass mpolSubmesh
	blue  mpolSubmesh
	light mpolSubmesh
}

// BuildMeshPolicestation constructs a deterministic procedural police station building model.
func BuildMeshPolicestation(opts MeshPolicestationOptions) (*scenemodel.Built, MeshPolicestationReport, error) {
	cfg, err := mpolNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPolicestationReport{}, err
	}

	b := &mpolBuckets{}
	rng := mpolNewRNG(cfg.seed)

	switch cfg.preset {
	case "precinct":
		mpolBuildPrecinct(cfg, rng, b)
	case "modern":
		mpolBuildModern(cfg, rng, b)
	case "koban":
		mpolBuildKoban(cfg, rng, b)
	case "sheriff":
		mpolBuildSheriff(cfg, rng, b)
	case "cyberpunk":
		mpolBuildCyberpunk(cfg, rng, b)
	}

	wallMat := scenemodel.Material{
		Name:      "police_wall",
		BaseColor: math3d.Vec4{X: float32(cfg.wallLin[0]), Y: float32(cfg.wallLin[1]), Z: float32(cfg.wallLin[2]), W: 1.0},
		Roughness: cfg.spec.wallRough,
		Metallic:  cfg.spec.wallMetal,
	}
	trimMat := scenemodel.Material{
		Name:      "police_trim",
		BaseColor: math3d.Vec4{X: float32(cfg.trimLin[0]), Y: float32(cfg.trimLin[1]), Z: float32(cfg.trimLin[2]), W: 1.0},
		Roughness: cfg.spec.trimRough,
		Metallic:  cfg.spec.trimMetal,
	}
	metalMat := scenemodel.Material{
		Name:      "police_metal",
		BaseColor: math3d.Vec4{X: float32(cfg.metalLin[0]), Y: float32(cfg.metalLin[1]), Z: float32(cfg.metalLin[2]), W: 1.0},
		Roughness: 0.34,
		Metallic:  0.84,
	}
	glassMat := scenemodel.Material{
		Name:      "police_glass",
		BaseColor: math3d.Vec4{X: float32(cfg.glassLin[0]), Y: float32(cfg.glassLin[1]), Z: float32(cfg.glassLin[2]), W: 1.0},
		Roughness: 0.12,
		Metallic:  0.22,
	}
	blueGain := float32(1.9)
	if cfg.preset == "cyberpunk" {
		blueGain = 2.6
	}
	blueMat := scenemodel.Material{
		Name:      "police_blue_glow",
		BaseColor: math3d.Vec4{X: float32(cfg.blueLin[0]), Y: float32(cfg.blueLin[1]), Z: float32(cfg.blueLin[2]), W: 1.0},
		Roughness: 0.18,
		Metallic:  0.05,
		Emissive: math3d.Vec3{
			X: float32(cfg.blueLin[0]) * blueGain,
			Y: float32(cfg.blueLin[1]) * blueGain,
			Z: float32(cfg.blueLin[2]) * blueGain,
		},
	}
	lightGain := float32(1.7)
	if cfg.preset == "koban" || cfg.preset == "cyberpunk" {
		lightGain = 2.4
	}
	lightMat := scenemodel.Material{
		Name:      "police_light",
		BaseColor: math3d.Vec4{X: float32(cfg.lightLin[0]), Y: float32(cfg.lightLin[1]), Z: float32(cfg.lightLin[2]), W: 1.0},
		Roughness: 0.20,
		Metallic:  0.05,
		Emissive: math3d.Vec3{
			X: float32(cfg.lightLin[0]) * lightGain,
			Y: float32(cfg.lightLin[1]) * lightGain,
			Z: float32(cfg.lightLin[2]) * lightGain,
		},
	}

	type mpolSlot struct {
		mesh *mpolSubmesh
		mat  scenemodel.Material
	}
	slots := []mpolSlot{
		{&b.wall, wallMat},
		{&b.trim, trimMat},
		{&b.metal, metalMat},
		{&b.glass, glassMat},
		{&b.blue, blueMat},
		{&b.light, lightMat},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, s := range slots {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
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
	node := scene3d.NewNode("policestation")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPolicestationReport{}, fmt.Errorf("gen mesh policestation: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"policestation": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "policestation",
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

	rep := MeshPolicestationReport{
		Preset:        cfg.preset,
		Width:         cfg.width,
		Depth:         cfg.depth,
		Height:        cfg.height,
		Stories:       cfg.stories,
		AntennaHeight: cfg.antennaHeight,
		Bollards:      cfg.bollards,
		Segments:      cfg.segments,
		Seed:          cfg.seed,
		WallColor:     cfg.wallHex,
		TrimColor:     cfg.trimHex,
		GlassColor:    cfg.glassHex,
		BlueColor:     cfg.blueHex,
		LightColor:    cfg.lightHex,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Submeshes:     len(parts),
		BoundsMin:     mpolCleanVec3(bMin),
		BoundsMax:     mpolCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPolicestationGLB generates a procedural police station building and writes it atomically to outPath.
func WriteMeshPolicestationGLB(outPath string, opts MeshPolicestationOptions) (MeshPolicestationReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPolicestationReport{}, errors.New("gen mesh policestation: output path is required")
	}

	built, rep, err := BuildMeshPolicestation(opts)
	if err != nil {
		return MeshPolicestationReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPolicestationReport{}, fmt.Errorf("gen mesh policestation: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPolicestationReport{}, fmt.Errorf("gen mesh policestation: mkdir: %w", err)
	}
	if err := mpolWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPolicestationReport{}, fmt.Errorf("gen mesh policestation: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Preset 1: Classic 3-story limestone & red-brick metropolitan police precinct
// ============================================================================

func mpolBuildPrecinct(cfg mpolNormalizedOpts, rng *mpolRNG, b *mpolBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	plinthH := math.Min(1.65, h*0.18)
	bodyH := h - plinthH
	parapetH := math.Min(0.75, h*0.07)

	// Raised limestone basement plinth.
	b.trim.AddBox(0, plinthH*0.5, 0, w+0.24, plinthH, d+0.24)
	// Water-table stone belt at top of plinth.
	b.trim.AddBox(0, plinthH+0.09, 0, w+0.36, 0.18, d+0.36)

	// Main red-brick upper masonry volume.
	b.wall.AddBox(0, plinthH+bodyH*0.5, 0, w, bodyH, d)

	// Limestone corner quoins up all 4 corners.
	quoinSteps := int(math.Max(4, math.Round(bodyH/0.62)))
	quoinH := bodyH / float64(quoinSteps)
	for i := 0; i < quoinSteps; i++ {
		qy := plinthH + (float64(i)+0.5)*quoinH
		qLong := 0.52
		qShort := 0.34
		if i%2 == 1 {
			qLong, qShort = qShort, qLong
		}
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				b.trim.AddBox(sx*(w*0.5-qLong*0.5+0.04), qy, sz*(d*0.5+0.03), qLong, quoinH*0.86, 0.08)
				b.trim.AddBox(sx*(w*0.5+0.03), qy, sz*(d*0.5-qShort*0.5+0.04), 0.08, quoinH*0.86, qShort)
			}
		}
	}

	// Horizontal limestone stringcourses between stories.
	storyH := bodyH / float64(cfg.stories)
	for s := 1; s < cfg.stories; s++ {
		sy := plinthH + float64(s)*storyH
		b.trim.AddBox(0, sy, 0, w+0.22, 0.16, d+0.22)
	}

	// Crown cornice and parapet coping.
	b.trim.AddBox(0, h+0.14, 0, w+0.56, 0.28, d+0.56)
	b.wall.AddBox(0, h+parapetH*0.5+0.28, d*0.5-0.18, w, parapetH, 0.36)
	b.wall.AddBox(0, h+parapetH*0.5+0.28, -d*0.5+0.18, w, parapetH, 0.36)
	b.wall.AddBox(w*0.5-0.18, h+parapetH*0.5+0.28, 0, 0.36, parapetH, d-0.72)
	b.wall.AddBox(-w*0.5+0.18, h+parapetH*0.5+0.28, 0, 0.36, parapetH, d-0.72)
	b.trim.AddBox(0, h+parapetH+0.34, d*0.5-0.18, w+0.12, 0.12, 0.44)
	b.trim.AddBox(0, h+parapetH+0.34, -d*0.5+0.18, w+0.12, 0.12, 0.44)
	b.trim.AddBox(w*0.5-0.18, h+parapetH+0.34, 0, 0.44, 0.12, d-0.64)
	b.trim.AddBox(-w*0.5+0.18, h+parapetH+0.34, 0, 0.44, 0.12, d-0.64)

	// Barred basement windows along front and sides of limestone plinth.
	baseWinW := math.Min(1.25, w*0.10)
	baseWinH := plinthH * 0.56
	baseWinY := plinthH * 0.52
	frontBaseCols := mpolMaxInt(2, int(w/3.2))
	for i := 0; i < frontBaseCols; i++ {
		fx := -w*0.38 + float64(i)*(w*0.76)/float64(mpolMaxInt(1, frontBaseCols-1))
		if math.Abs(fx) < math.Min(2.4, w*0.18) {
			continue // keep clear of front stone entry steps
		}
		mpolAddBarredWindow(fx, baseWinY, d*0.5+0.13, baseWinW, baseWinH, 0, 4, b)
	}
	sideBaseCols := mpolMaxInt(2, int(d/3.4))
	for i := 0; i < sideBaseCols; i++ {
		fz := -d*0.34 + float64(i)*(d*0.68)/float64(mpolMaxInt(1, sideBaseCols-1))
		mpolAddBarredWindow(w*0.5+0.13, baseWinY, fz, baseWinW, baseWinH, math.Pi*0.5, 4, b)
		mpolAddBarredWindow(-w*0.5-0.13, baseWinY, fz, baseWinW, baseWinH, -math.Pi*0.5, 4, b)
	}

	// Wide stone entry steps protruding on +Z.
	stepW := math.Min(4.6, w*0.34)
	stepDepthTotal := 2.0
	stepCount := 5
	for i := 0; i < stepCount; i++ {
		frac := float64(i+1) / float64(stepCount)
		sh := plinthH / float64(stepCount)
		sy := float64(i)*sh + sh*0.5
		sd := stepDepthTotal * (1.0 - float64(i)/float64(stepCount)*0.78)
		sw := stepW + (1.0-frac)*0.55
		b.trim.AddBox(0, sy, d*0.5+0.12+sd*0.5, sw, sh, sd)
	}
	// Flanking limestone cheek walls beside the steps.
	cheekZ := d*0.5 + 0.12 + stepDepthTotal*0.48
	for _, side := range []float64{-1, 1} {
		b.trim.AddBox(side*(stepW*0.5+0.34), plinthH*0.58, cheekZ, 0.44, plinthH*1.16, stepDepthTotal*0.92)
		b.trim.AddBox(side*(stepW*0.5+0.34), plinthH*1.20, cheekZ, 0.52, 0.12, stepDepthTotal*0.98)
	}

	// Iconic glowing blue glass globe lanterns flanking the entry steps.
	for _, side := range []float64{-1, 1} {
		lx := side * (stepW*0.5 + 0.34)
		lz := d*0.5 + 0.12 + stepDepthTotal*0.86
		baseY := plinthH * 1.26
		// Dark steel ornate lamp pedestal.
		b.metal.AddCylinder(lx, baseY, lz, lx, baseY+0.16, lz, 0.18, 0.14, cfg.segments, true, true)
		b.metal.AddCylinder(lx, baseY+0.16, lz, lx, baseY+1.05, lz, 0.065, 0.05, cfg.segments, true, true)
		b.metal.AddCylinder(lx, baseY+1.05, lz, lx, baseY+1.18, lz, 0.12, 0.15, cfg.segments, true, true)
		// Luminous cobalt-blue glass globe lantern.
		globeR := 0.24
		b.blue.AddSphere(lx, baseY+1.18+globeR*0.92, lz, globeR, globeR*1.08, globeR, cfg.segments)
		// Finial cap on top of globe.
		b.metal.AddCylinder(lx, baseY+1.18+globeR*1.92, lz, lx, baseY+1.18+globeR*2.26, lz, 0.08, 0.015, cfg.segments, true, true)
	}

	// Grand arched limestone doorway and illuminated blue precinct sign header.
	archW := math.Min(2.4, stepW*0.56)
	archH := math.Min(storyH*0.86, 3.1)
	b.trim.AddBox(0, plinthH+archH*0.5+0.35, d*0.5+0.16, archW+1.1, archH+0.7, 0.32)
	b.trim.addArchway(0, plinthH, d*0.5+0.34, archW, archH, 0.36, 0.28, cfg.segments)
	// Recessed dark steel double doors with glass upper panels.
	b.metal.AddBox(0, plinthH+archH*0.42, d*0.5+0.08, archW*0.92, archH*0.84, 0.14)
	b.glass.AddBox(-archW*0.22, plinthH+archH*0.56, d*0.5+0.16, archW*0.32, archH*0.34, 0.04)
	b.glass.AddBox(archW*0.22, plinthH+archH*0.56, d*0.5+0.16, archW*0.32, archH*0.34, 0.04)
	// Glowing precinct header plaque above archway.
	signY := plinthH + archH + 0.52
	b.metal.AddBox(0, signY, d*0.5+0.36, archW+0.9, 0.44, 0.14)
	b.blue.AddBox(0, signY, d*0.5+0.44, archW+0.72, 0.28, 0.05)

	// Upper story windows on all four facades.
	frontCols := mpolMaxInt(3, int(w/2.6))
	sideCols := mpolMaxInt(2, int(d/2.8))
	winW := math.Min(1.25, (w/float64(frontCols))*0.52)
	winH := math.Min(1.9, storyH*0.58)
	for s := 0; s < cfg.stories; s++ {
		wy := plinthH + (float64(s)+0.52)*storyH
		for i := 0; i < frontCols; i++ {
			fx := -w*0.40 + float64(i)*(w*0.80)/float64(mpolMaxInt(1, frontCols-1))
			if s == 0 && math.Abs(fx) < archW*0.78 {
				continue
			}
			lit := rng.Float64() < 0.35
			mpolAddClassicWindow(fx, wy, d*0.5+0.03, winW, winH, 0, lit, b)
			mpolAddClassicWindow(fx, wy, -d*0.5-0.03, winW, winH, math.Pi, rng.Float64() < 0.25, b)
		}
		for i := 0; i < sideCols; i++ {
			fz := -d*0.36 + float64(i)*(d*0.72)/float64(mpolMaxInt(1, sideCols-1))
			mpolAddClassicWindow(w*0.5+0.03, wy, fz, winW, winH, math.Pi*0.5, rng.Float64() < 0.30, b)
			mpolAddClassicWindow(-w*0.5-0.03, wy, fz, winW, winH, -math.Pi*0.5, rng.Float64() < 0.30, b)
		}
	}

	// Rooftop stair bulkhead, seeded HVAC units, and bold radio communications lattice tower.
	roofY := h + 0.28
	b.wall.AddBox(-w*0.26, roofY+1.05, -d*0.20, math.Min(3.4, w*0.24), 2.1, math.Min(2.8, d*0.28))
	b.trim.AddBox(-w*0.26, roofY+2.16, -d*0.20, math.Min(3.6, w*0.26), 0.14, math.Min(3.0, d*0.30))
	hvacX := w * (0.20 + rng.Float64()*0.10)
	hvacZ := -d * (0.14 + rng.Float64()*0.14)
	b.metal.AddBox(hvacX, roofY+0.48, hvacZ, 1.8, 0.96, 1.4)
	b.metal.AddCylinder(hvacX-0.4, roofY+0.96, hvacZ, hvacX-0.4, roofY+1.06, hvacZ, 0.38, 0.38, cfg.segments, true, true)
	b.metal.AddCylinder(hvacX+0.4, roofY+0.96, hvacZ, hvacX+0.4, roofY+1.06, hvacZ, 0.38, 0.38, cfg.segments, true, true)

	// Radio communications lattice tower on roof.
	towerBaseW := math.Min(2.2, math.Min(w, d)*0.22)
	mpolAddLatticeTower(w*0.18, roofY, d*0.05, towerBaseW, towerBaseW*0.24, cfg.antennaHeight, 5, cfg.segments, rng, b)

	// Security bollards along the front apron.
	mpolAddSecurityBollards(0, d*0.5+stepDepthTotal+0.75, w*0.86, cfg.bollards, cfg.segments, rng, b)
}

// ============================================================================
// Preset 2: Sleek concrete-and-blue-glass modern metropolitan police HQ
// ============================================================================

func mpolBuildModern(cfg mpolNormalizedOpts, rng *mpolRNG, b *mpolBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	podiumH := math.Min(4.2, h/float64(mpolMaxInt(2, cfg.stories))*1.18)
	upperH := math.Max(2.4, h-podiumH)

	// Ground-level concrete podium.
	b.wall.AddBox(0, podiumH*0.5, 0, w, podiumH, d)

	// Upper glazed HQ tower with horizontal concrete floor bands.
	towerW := w * 0.96
	towerD := d * 0.90
	b.glass.AddBox(0, podiumH+upperH*0.5, -d*0.03, towerW-0.26, upperH-0.12, towerD-0.26)

	upperStories := mpolMaxInt(1, cfg.stories-1)
	storyH := upperH / float64(upperStories)
	for s := 0; s <= upperStories; s++ {
		sy := podiumH + float64(s)*storyH
		b.wall.AddBox(0, sy, -d*0.03, towerW+0.12, 0.38, towerD+0.12)
	}
	// Vertical architectural concrete piers and aluminum curtain-wall mullions.
	mullionCount := mpolMaxInt(5, int(towerW/2.2))
	for i := 0; i <= mullionCount; i++ {
		mx := -towerW*0.5 + float64(i)*towerW/float64(mullionCount)
		thick := 0.10
		if i == 0 || i == mullionCount || i == mullionCount/2 {
			thick = 0.42
			b.wall.AddBox(mx, podiumH+upperH*0.5, towerD*0.5-d*0.03, thick, upperH, 0.34)
			b.wall.AddBox(mx, podiumH+upperH*0.5, -towerD*0.5-d*0.03, thick, upperH, 0.34)
		} else {
			b.metal.AddBox(mx, podiumH+upperH*0.5, towerD*0.5-d*0.03-0.06, thick, upperH, 0.14)
			b.metal.AddBox(mx, podiumH+upperH*0.5, -towerD*0.5-d*0.03+0.06, thick, upperH, 0.14)
		}
	}
	sideMullions := mpolMaxInt(3, int(towerD/2.4))
	for i := 1; i < sideMullions; i++ {
		mz := -towerD*0.5 - d*0.03 + float64(i)*towerD/float64(sideMullions)
		b.metal.AddBox(towerW*0.5-0.06, podiumH+upperH*0.5, mz, 0.14, upperH, 0.10)
		b.metal.AddBox(-towerW*0.5+0.06, podiumH+upperH*0.5, mz, 0.14, upperH, 0.10)
	}

	// Seeded illuminated interior office window bands.
	for s := 0; s < upperStories; s++ {
		wy := podiumH + (float64(s)+0.5)*storyH
		for i := 0; i < mullionCount; i++ {
			if rng.Float64() < 0.28 {
				wx := -towerW*0.5 + (float64(i)+0.5)*towerW/float64(mullionCount)
				b.light.AddBox(wx, wy, towerD*0.5-d*0.03-0.16, (towerW/float64(mullionCount))*0.72, storyH*0.52, 0.05)
			}
		}
	}

	// Cantilevered steel-and-glass main lobby canopy on left-center (+Z).
	lobbyX := -w * 0.22
	canopyW := math.Min(8.2, w*0.42)
	canopyD := 3.4
	canopyY := podiumH * 0.86
	// Recessed glass lobby doors.
	b.glass.AddBox(lobbyX, podiumH*0.44, d*0.5+0.04, canopyW*0.84, podiumH*0.82, 0.12)
	b.metal.AddBox(lobbyX, podiumH*0.44, d*0.5+0.11, 0.14, podiumH*0.82, 0.10)
	b.metal.AddBox(lobbyX-canopyW*0.24, podiumH*0.44, d*0.5+0.11, 0.10, podiumH*0.82, 0.10)
	b.metal.AddBox(lobbyX+canopyW*0.24, podiumH*0.44, d*0.5+0.11, 0.10, podiumH*0.82, 0.10)
	// Cantilevered canopy slab, glass skylight inset, and glowing blue HQ fascia band.
	b.trim.AddBox(lobbyX, canopyY, d*0.5+canopyD*0.5, canopyW, 0.34, canopyD)
	b.glass.AddBox(lobbyX, canopyY+0.16, d*0.5+canopyD*0.5, canopyW*0.82, 0.06, canopyD*0.72)
	b.blue.AddBox(lobbyX, canopyY, d*0.5+canopyD+0.03, canopyW*0.92, 0.16, 0.06)
	// Angled steel tension tie-rods holding the canopy.
	for _, side := range []float64{-1, 1} {
		tx := lobbyX + side*canopyW*0.38
		b.metal.AddCylinder(tx, canopyY+0.12, d*0.5+canopyD*0.82, tx, canopyY+1.65, d*0.5+0.06, 0.045, 0.045, cfg.segments, true, true)
	}
	// Illuminated blue police stripe across the upper facade.
	b.blue.AddBox(0, h-0.45, towerD*0.5-d*0.03+0.12, towerW*0.88, 0.24, 0.08)

	// Cruiser garage bays on the right wing (+X) of the ground podium.
	bayCount := 2
	if w >= 20.0 {
		bayCount = 3
	}
	garageSpan := w * 0.44
	bayW := (garageSpan / float64(bayCount)) * 0.80
	bayH := math.Min(3.1, podiumH*0.76)
	garageStartX := w*0.04 + (garageSpan/float64(bayCount))*0.5
	for i := 0; i < bayCount; i++ {
		bx := garageStartX + float64(i)*(garageSpan/float64(bayCount))
		// Dark steel frame & slatted roll-up door.
		b.trim.AddBox(bx, bayH+0.14, d*0.5+0.08, bayW+0.26, 0.22, 0.20)
		b.metal.AddBox(bx, bayH*0.5, d*0.5+0.03, bayW, bayH, 0.12)
		slats := 7
		for k := 1; k < slats; k++ {
			sy := float64(k) * bayH / float64(slats)
			b.trim.AddBox(bx, sy, d*0.5+0.10, bayW*0.96, 0.04, 0.04)
		}
		// Overhead garage beacon.
		b.blue.AddSphere(bx-bayW*0.26, bayH+0.32, d*0.5+0.16, 0.09, 0.09, 0.09, cfg.segments)
		b.light.AddSphere(bx+bayW*0.26, bayH+0.32, d*0.5+0.16, 0.09, 0.09, 0.09, cfg.segments)
	}

	// Rooftop helipad & comms array.
	roofY := h + 0.19
	padR := math.Min(4.2, math.Min(towerW, towerD)*0.34)
	padX := -towerW * 0.18
	padZ := -d * 0.03
	b.trim.AddCylinder(padX, roofY, padZ, padX, roofY+0.32, padZ, padR, padR*0.96, cfg.segments, true, true)
	// Helipad "H" markings and corner perimeter lights.
	hScale := padR * 0.48
	b.light.AddBox(padX-hScale*0.55, roofY+0.35, padZ, 0.24, 0.04, hScale*1.5)
	b.light.AddBox(padX+hScale*0.55, roofY+0.35, padZ, 0.24, 0.04, hScale*1.5)
	b.light.AddBox(padX, roofY+0.35, padZ, hScale*1.1, 0.04, 0.24)
	for i := 0; i < 6; i++ {
		ang := float64(i) * 2.0 * math.Pi / 6.0
		b.blue.AddSphere(padX+math.Cos(ang)*(padR*0.88), roofY+0.38, padZ+math.Sin(ang)*(padR*0.88), 0.11, 0.08, 0.11, cfg.segments)
	}

	// Rooftop comms array & radar dome on +X side.
	commsX := towerW * 0.28
	commsZ := -d * 0.08
	b.trim.AddBox(commsX, roofY+0.65, commsZ, 2.8, 1.3, 2.4)
	b.metal.AddCylinder(commsX-0.6, roofY+1.3, commsZ, commsX-0.6, roofY+1.3+cfg.antennaHeight, commsZ, 0.11, 0.03, cfg.segments, true, true)
	b.metal.AddCylinder(commsX+0.7, roofY+1.3, commsZ+0.3, commsX+0.7, roofY+1.3+cfg.antennaHeight*0.72, commsZ+0.3, 0.08, 0.025, cfg.segments, true, true)
	// Crossbars & radome.
	for k := 0; k < 3; k++ {
		cy := roofY + 1.3 + cfg.antennaHeight*(0.45+float64(k)*0.18)
		b.metal.addBoxRotatedY(commsX-0.6, cy, commsZ, 1.4-float64(k)*0.25, 0.05, 0.05, rng.Float64()*math.Pi)
	}
	b.trim.AddSphere(commsX+0.45, roofY+1.75, commsZ-0.45, 0.62, 0.56, 0.62, cfg.segments)
	b.light.AddSphere(commsX-0.6, roofY+1.3+cfg.antennaHeight+0.12, commsZ, 0.12, 0.12, 0.12, cfg.segments)

	// Security bollards along the lobby plaza.
	mpolAddSecurityBollards(0, d*0.5+canopyD+0.55, w*0.88, cfg.bollards, cfg.segments, rng, b)
}

// ============================================================================
// Preset 3: Compact Japanese neighborhood Koban police box
// ============================================================================

func mpolBuildKoban(cfg mpolNormalizedOpts, rng *mpolRNG, b *mpolBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	plinthH := 0.24
	corniceH := 0.42
	wallH := h - plinthH - corniceH
	if wallH < 1.8 {
		wallH = 1.8
	}

	// Ground curb plinth.
	b.trim.AddBox(0, plinthH*0.5, 0, w+0.36, plinthH, d+0.36)

	// Main tiled/concrete L-shaped rear-and-right body leaving front-left for curved glass booth.
	curveR := math.Min(w*0.38, d*0.44)
	bodyW := w - curveR*0.45
	b.wall.AddBox(curveR*0.22, plinthH+wallH*0.5, -d*0.04, bodyW, wallH, d*0.92)
	b.wall.AddBox(-w*0.5+curveR*0.5, plinthH+wallH*0.5, -d*0.5+d*0.30, curveR, wallH, d*0.60)

	// Curved corner glass observation booth at front-left (-X, +Z).
	boothCX := -w*0.5 + curveR
	boothCZ := d*0.5 - curveR
	sillH := 0.92
	// Lower curved knee wall.
	b.wall.addCurvedArcWall(boothCX, boothCZ, plinthH, plinthH+sillH, curveR-0.18, curveR, math.Pi*0.5, math.Pi, cfg.segments)
	// Curved panoramic glass pane.
	b.glass.addCurvedArcWall(boothCX, boothCZ, plinthH+sillH, plinthH+wallH-0.18, curveR-0.12, curveR-0.04, math.Pi*0.5, math.Pi, cfg.segments)
	// Warm interior glow desk cylinder inside the booth.
	b.light.AddCylinder(boothCX-curveR*0.28, plinthH+sillH*0.95, boothCZ+curveR*0.28, boothCX-curveR*0.28, plinthH+sillH+0.08, boothCZ+curveR*0.28, curveR*0.45, curveR*0.45, cfg.segments, true, true)
	// Curved vertical window mullions.
	for i := 0; i <= 3; i++ {
		ang := math.Pi*0.5 + float64(i)*(math.Pi*0.5)/3.0
		mx := boothCX + math.Cos(ang)*(curveR-0.06)
		mz := boothCZ + math.Sin(ang)*(curveR-0.06)
		b.metal.AddCylinder(mx, plinthH+sillH, mz, mx, plinthH+wallH-0.14, mz, 0.045, 0.045, 8, true, true)
	}

	// Overhanging roofline cornice & curved front-left eaves.
	eaveY0 := plinthH + wallH
	b.trim.AddBox(0, eaveY0+corniceH*0.5, 0, w+0.52, corniceH, d+0.52)
	b.trim.addCurvedArcWall(boothCX, boothCZ, eaveY0, eaveY0+corniceH, 0.02, curveR+0.26, math.Pi*0.5, math.Pi, cfg.segments)
	// Illuminated blue "KOBAN" fascia band wrapping front eaves.
	b.blue.AddBox(w*0.10, eaveY0+corniceH*0.52, d*0.5+0.28, w*0.72, corniceH*0.42, 0.06)

	// Sliding glass entry door on front-right.
	doorX := w * 0.16
	doorW := math.Min(1.35, w*0.28)
	doorH := math.Min(2.25, wallH*0.78)
	b.metal.AddBox(doorX, plinthH+doorH*0.5, d*0.5-0.12, doorW+0.14, doorH+0.10, 0.14)
	b.glass.AddBox(doorX, plinthH+doorH*0.52, d*0.5-0.08, doorW*0.86, doorH*0.86, 0.08)
	b.metal.AddBox(doorX, plinthH+doorH*0.52, d*0.5-0.02, 0.05, doorH*0.86, 0.06)

	// Iconic glowing RED police globe lamp mounted on a steel wall bracket above the door.
	lampY := plinthH + doorH + 0.36
	b.metal.AddCylinder(doorX, lampY, d*0.5-0.04, doorX, lampY, d*0.5+0.44, 0.03, 0.03, 8, true, true)
	b.metal.AddCylinder(doorX, lampY-0.06, d*0.5+0.44, doorX, lampY+0.06, d*0.5+0.44, 0.08, 0.08, cfg.segments, true, true)
	b.light.AddSphere(doorX, lampY+0.22, d*0.5+0.44, 0.19, 0.21, 0.19, cfg.segments)
	// Gold/blue Japanese police crest plaque beside the red globe.
	b.blue.AddCylinder(doorX-doorW*0.55, lampY+0.10, d*0.5-0.02, doorX-doorW*0.55, lampY+0.10, d*0.5+0.08, 0.18, 0.18, cfg.segments, true, true)

	// Community notice board beside the door (front-right).
	boardX := w * 0.38
	boardY := plinthH + 1.35
	b.trim.AddBox(boardX, boardY, d*0.5-0.04, 1.05, 0.85, 0.12)
	b.glass.AddBox(boardX, boardY, d*0.5+0.03, 0.92, 0.72, 0.04)
	// Small posted notice flyers inside.
	for k := 0; k < 3; k++ {
		fx := boardX - 0.26 + float64(k)*0.26
		fy := boardY + (rng.Float64()-0.5)*0.12
		b.wall.AddBox(fx, fy, d*0.5+0.01, 0.18, 0.24, 0.03)
	}

	// Patrol bicycle rack along the right side (+X).
	rackX := w*0.5 + 0.52
	b.metal.AddBox(rackX, 0.05, 0.15, 0.65, 0.06, 1.75)
	for i := 0; i < 4; i++ {
		rz := -0.55 + float64(i)*0.44
		b.metal.AddCylinder(rackX-0.22, 0.06, rz, rackX-0.22, 0.56, rz, 0.024, 0.024, 8, true, true)
		b.metal.AddCylinder(rackX+0.22, 0.06, rz, rackX+0.22, 0.56, rz, 0.024, 0.024, 8, true, true)
		b.metal.AddCylinder(rackX-0.22, 0.56, rz, rackX+0.22, 0.56, rz, 0.024, 0.024, 8, true, true)
	}

	// Compact rooftop comms mast & AC outdoor condenser.
	roofY := eaveY0 + corniceH
	acX := -w * 0.16
	acZ := -d * 0.18
	b.metal.AddBox(acX, roofY+0.34, acZ, 0.85, 0.68, 0.45)
	mastX := w * 0.22
	mastZ := -d * 0.16
	b.metal.AddCylinder(mastX, roofY, mastZ, mastX, roofY+cfg.antennaHeight, mastZ, 0.045, 0.018, cfg.segments, true, true)
	b.metal.addBoxRotatedY(mastX, roofY+cfg.antennaHeight*0.72, mastZ, 0.72, 0.03, 0.03, rng.Float64()*math.Pi)
	b.light.AddSphere(mastX, roofY+cfg.antennaHeight+0.07, mastZ, 0.07, 0.07, 0.07, cfg.segments)

	// Optional front curb bollards.
	mpolAddSecurityBollards(0, d*0.5+0.78, w*0.92, cfg.bollards, cfg.segments, rng, b)
}

// ============================================================================
// Preset 4: Small-town brick-and-timber county sheriff station
// ============================================================================

func mpolBuildSheriff(cfg mpolNormalizedOpts, rng *mpolRNG, b *mpolBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	// Reserve right-side wing for the cruiser carport.
	mainW := w * 0.68
	carportW := w - mainW
	mainCX := -carportW * 0.5
	carportCX := mainW * 0.5

	foundH := 0.42
	eaveH := h * 0.72
	ridgeH := h - eaveH
	if ridgeH < 0.8 {
		ridgeH = 0.8
	}

	// Stone foundation & single-story brick main cabin.
	b.trim.AddBox(mainCX, foundH*0.5, 0, mainW+0.20, foundH, d+0.20)
	b.wall.AddBox(mainCX, foundH+(eaveH-foundH)*0.5, 0, mainW, eaveH-foundH, d)

	// Pitched gable roof with timber eaves overhang.
	b.trim.AddGableRoof(mainCX, eaveH, 0, mainW, d, ridgeH, 0.45)

	// Front gable false-front sign board & glowing sheriff star badge.
	signY := eaveH + ridgeH*0.42
	b.trim.AddBox(mainCX, signY, d*0.5+0.24, math.Min(4.2, mainW*0.52), 0.72, 0.16)
	b.blue.AddBox(mainCX, signY, d*0.5+0.34, math.Min(3.8, mainW*0.46), 0.48, 0.06)
	// Star emblem medallion on sign center.
	b.light.AddCylinder(mainCX, signY, d*0.5+0.36, mainCX, signY, d*0.5+0.42, 0.22, 0.22, 6, true, true)

	// Covered timber front porch on +Z.
	porchD := 2.2
	porchW := mainW * 0.94
	porchZ := d*0.5 + porchD*0.5
	b.trim.AddBox(mainCX, foundH*0.5, porchZ, porchW, foundH, porchD)
	// Porch steps.
	b.trim.AddBox(mainCX, foundH*0.25, d*0.5+porchD+0.32, 2.2, foundH*0.5, 0.64)
	// Timber porch posts & knee braces.
	postCount := 4
	porchRoofY := eaveH - 0.18
	for i := 0; i < postCount; i++ {
		px := mainCX - porchW*0.46 + float64(i)*porchW*0.92/float64(postCount-1)
		b.trim.AddBox(px, foundH+(porchRoofY-foundH)*0.5, d*0.5+porchD-0.14, 0.18, porchRoofY-foundH, 0.18)
		// Diagonal knee braces near top of each post.
		b.trim.addBoxRotatedY(px, porchRoofY-0.36, d*0.5+porchD-0.14, 0.42, 0.10, 0.10, 0)
	}
	// Porch railing (with center opening for steps).
	railY := foundH + 0.82
	b.trim.AddBox(mainCX-porchW*0.29, railY, d*0.5+porchD-0.14, porchW*0.34, 0.09, 0.10)
	b.trim.AddBox(mainCX+porchW*0.29, railY, d*0.5+porchD-0.14, porchW*0.34, 0.09, 0.10)
	// Sloped porch roof canopy.
	b.trim.AddBox(mainCX, porchRoofY+0.12, porchZ+0.10, porchW+0.36, 0.22, porchD+0.36)

	// Front timber entry door & flanking windows with warm interior light.
	doorH := math.Min(2.25, (eaveH-foundH)*0.82)
	b.trim.AddBox(mainCX, foundH+doorH*0.5, d*0.5+0.04, 1.32, doorH, 0.12)
	b.glass.AddBox(mainCX, foundH+doorH*0.64, d*0.5+0.11, 0.78, doorH*0.36, 0.04)
	// Warm porch lantern & blue police globe flanking door.
	b.light.AddSphere(mainCX-0.95, foundH+doorH*0.78, d*0.5+0.26, 0.13, 0.16, 0.13, cfg.segments)
	b.blue.AddSphere(mainCX+0.95, foundH+doorH*0.78, d*0.5+0.26, 0.13, 0.16, 0.13, cfg.segments)

	// Front and side windows.
	winY := foundH + (eaveH-foundH)*0.54
	for _, sx := range []float64{-1, 1} {
		wx := mainCX + sx*mainW*0.30
		mpolAddClassicWindow(wx, winY, d*0.5+0.03, 1.25, 1.35, 0, rng.Float64() < 0.55, b)
		mpolAddClassicWindow(wx, winY, -d*0.5-0.03, 1.25, 1.35, math.Pi, rng.Float64() < 0.35, b)
	}
	for _, sz := range []float64{-0.26, 0.26} {
		mpolAddClassicWindow(mainCX-mainW*0.5-0.03, winY, d*sz, 1.20, 1.35, -math.Pi*0.5, rng.Float64() < 0.40, b)
	}

	// Cruiser carport on the +X wing.
	carportH := eaveH * 0.92
	// Concrete apron pad & wheel stop curb.
	b.trim.AddBox(carportCX, 0.06, 0, carportW+0.20, 0.12, d*0.92)
	b.trim.AddBox(carportCX, 0.16, -d*0.28, carportW*0.64, 0.14, 0.22)
	// Steel support posts along outer edge of carport.
	for _, pz := range []float64{-d * 0.38, 0, d * 0.38} {
		b.metal.AddCylinder(carportCX+carportW*0.42, 0.12, pz, carportCX+carportW*0.42, carportH, pz, 0.09, 0.09, cfg.segments, true, true)
	}
	// Carport roof beams & flat corrugated deck.
	b.metal.AddBox(carportCX, carportH+0.12, 0, carportW+0.32, 0.22, d*0.94)
	b.light.AddBox(carportCX, carportH-0.03, 0, 1.1, 0.08, 0.22)

	// County dispatch steel radio mast beside the gable.
	mastX := mainCX + mainW*0.38
	mastZ := -d * 0.24
	mastBase := eaveH + ridgeH*0.25
	b.metal.AddCylinder(mastX, mastBase, mastZ, mastX, mastBase+cfg.antennaHeight, mastZ, 0.085, 0.025, cfg.segments, true, true)
	// Yagi-style directional crossbars.
	yaw := rng.Float64() * math.Pi
	for k := 0; k < 4; k++ {
		cy := mastBase + cfg.antennaHeight*(0.52+float64(k)*0.13)
		b.metal.addBoxRotatedY(mastX, cy, mastZ, 1.5-float64(k)*0.22, 0.04, 0.04, yaw)
	}
	b.light.AddSphere(mastX, mastBase+cfg.antennaHeight+0.10, mastZ, 0.10, 0.10, 0.10, cfg.segments)

	// Curb bollards if requested.
	mpolAddSecurityBollards(0, d*0.5+porchD+0.95, w*0.86, cfg.bollards, cfg.segments, rng, b)
}

// ============================================================================
// Preset 5: Heavily armored brutalist cyberpunk precinct bunker
// ============================================================================

func mpolBuildCyberpunk(cfg mpolNormalizedOpts, rng *mpolRNG, b *mpolBuckets) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	tier1H := h * 0.36
	tier2H := h * 0.40
	tier3H := h - tier1H - tier2H

	// Tier 1: Wide armored concrete blast base.
	b.wall.AddBox(0, tier1H*0.5, 0, w, tier1H, d)
	// Tier 2: Slightly stepped-in armored operations block.
	b.wall.AddBox(0, tier1H+tier2H*0.5, -d*0.03, w*0.90, tier2H, d*0.88)
	// Tier 3: Fortified upper command bunker.
	b.wall.AddBox(0, tier1H+tier2H+tier3H*0.5, -d*0.06, w*0.72, tier3H, d*0.74)

	// Heavy brutalist angled corner buttresses on all 4 corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.trim.addBoxRotatedY(sx*(w*0.5-0.25), tier1H*0.56, sz*(d*0.5-0.25), 1.35, tier1H*1.12, 1.35, math.Pi*0.25)
			b.trim.addBoxRotatedY(sx*(w*0.45-0.2), tier1H+tier2H*0.5, sz*(d*0.44-0.2)-d*0.03, 1.05, tier2H*1.04, 1.05, math.Pi*0.25)
		}
	}

	// Armored vertical rib fins along the facade.
	ribCount := mpolMaxInt(4, int(w/3.2))
	for i := 0; i < ribCount; i++ {
		rx := -w*0.36 + float64(i)*(w*0.72)/float64(mpolMaxInt(1, ribCount-1))
		b.trim.AddBox(rx, tier1H+tier2H*0.5, d*0.44-d*0.03+0.18, 0.32, tier2H*0.92, 0.38)
	}

	// Armored airlock entrance portal with blast doors.
	gateW := math.Min(4.6, w*0.28)
	gateH := math.Min(3.8, tier1H*0.78)
	b.trim.AddBox(0, gateH*0.5+0.25, d*0.5+0.55, gateW+1.4, gateH+0.5, 1.1)
	b.metal.AddBox(0, gateH*0.5, d*0.5+1.06, gateW, gateH, 0.18)
	// Blast door center seam & glowing red/blue perimeter status bars.
	b.trim.AddBox(0, gateH*0.5, d*0.5+1.16, 0.14, gateH*0.94, 0.06)
	b.blue.AddBox(0, gateH+0.28, d*0.5+1.14, gateW+0.9, 0.18, 0.08)
	b.light.AddBox(-gateW*0.5-0.36, gateH*0.5, d*0.5+1.14, 0.14, gateH*0.76, 0.08)
	b.light.AddBox(gateW*0.5+0.36, gateH*0.5, d*0.5+1.14, 0.14, gateH*0.76, 0.08)

	// Recessed armored slit windows with dark-steel louvered blast shutters.
	shutterCols := mpolMaxInt(3, int(w/3.8))
	for s := 0; s < cfg.stories; s++ {
		var wy, wz, spanW float64
		if s == 0 {
			wy = tier1H * 0.62
			wz = d*0.5 + 0.06
			spanW = w * 0.78
		} else if s == 1 {
			wy = tier1H + tier2H*0.52
			wz = d*0.44 - d*0.03 + 0.06
			spanW = w * 0.70
		} else {
			wy = tier1H + tier2H + tier3H*0.52
			wz = d*0.37 - d*0.06 + 0.06
			spanW = w * 0.56
		}
		for i := 0; i < shutterCols; i++ {
			fx := -spanW*0.5 + float64(i)*spanW/float64(mpolMaxInt(1, shutterCols-1))
			if s == 0 && math.Abs(fx) < gateW*0.72 {
				continue
			}
			sw := math.Min(1.8, spanW/float64(shutterCols)*0.56)
			sh := 0.88
			b.glass.AddBox(fx, wy, wz, sw, sh, 0.08)
			// Louvered blast shutter slats.
			for k := 0; k < 3; k++ {
				sy := wy - sh*0.30 + float64(k)*sh*0.30
				b.metal.AddBox(fx, sy, wz+0.08, sw+0.12, 0.11, 0.12)
			}
			if rng.Float64() < 0.35 {
				b.blue.AddBox(fx, wy-sh*0.46, wz+0.06, sw*0.85, 0.06, 0.05)
			}
		}
	}

	// Glowing blue/red neon badge holo-signs mounted on the upper facade.
	holoY := tier1H + tier2H*0.78
	holoZ := d*0.44 - d*0.03 + 0.65
	// Cantilevered steel sign frame.
	b.metal.AddBox(0, holoY, holoZ-0.25, 4.4, 2.2, 0.18)
	b.metal.AddBox(-2.0, holoY, holoZ-0.50, 0.16, 0.16, 0.60)
	b.metal.AddBox(2.0, holoY, holoZ-0.50, 0.16, 0.16, 0.60)
	// Glowing blue shield/badge holo-panel & red neon banner strip.
	b.blue.AddBox(0, holoY+0.12, holoZ, 3.9, 1.45, 0.08)
	b.light.AddBox(0, holoY-0.78, holoZ+0.04, 4.1, 0.28, 0.08)
	// Vertical neon precinct light blades on both flanks.
	for _, side := range []float64{-1, 1} {
		bx := side * (w*0.45 + 0.38)
		by := tier1H + tier2H*0.58
		bz := d*0.26 - d*0.03
		b.metal.AddBox(bx, by, bz, 0.16, tier2H*0.86, 0.52)
		if side < 0 {
			b.blue.AddBox(bx-0.09, by, bz+0.12, 0.06, tier2H*0.78, 0.26)
		} else {
			b.light.AddBox(bx+0.09, by, bz+0.12, 0.06, tier2H*0.78, 0.26)
		}
	}

	// Cantilevered rooftop drone docking gantry on +X side.
	roofY := h
	gantryX := w*0.36 + 1.35
	gantryY := tier1H + tier2H + tier3H*0.65
	b.metal.AddBox(gantryX, gantryY, -d*0.06, 3.6, 0.26, 4.8)
	// Support truss struts under gantry.
	b.metal.AddCylinder(w*0.36, gantryY-1.8, -d*0.06-1.6, gantryX+1.2, gantryY-0.12, -d*0.06-1.6, 0.11, 0.11, 8, true, true)
	b.metal.AddCylinder(w*0.36, gantryY-1.8, -d*0.06+1.6, gantryX+1.2, gantryY-0.12, -d*0.06+1.6, 0.11, 0.11, 8, true, true)
	// Two circular drone landing pads with glowing guide beacons.
	for _, pz := range []float64{-d*0.06 - 1.25, -d*0.06 + 1.25} {
		b.trim.AddCylinder(gantryX+0.2, gantryY+0.13, pz, gantryX+0.2, gantryY+0.22, pz, 0.95, 0.92, cfg.segments, true, true)
		b.blue.AddCylinder(gantryX+0.2, gantryY+0.22, pz, gantryX+0.2, gantryY+0.25, pz, 0.62, 0.62, cfg.segments, true, true)
		b.light.AddSphere(gantryX+1.25, gantryY+0.26, pz, 0.09, 0.09, 0.09, cfg.segments)
	}

	// Armored communications spire on top of command tier.
	spireX := -w * 0.10
	spireZ := -d * 0.08
	b.trim.AddCylinder(spireX, roofY, spireZ, spireX, roofY+cfg.antennaHeight*0.38, spireZ, 0.92, 0.42, cfg.segments, true, true)
	b.metal.AddCylinder(spireX, roofY+cfg.antennaHeight*0.38, spireZ, spireX, roofY+cfg.antennaHeight, spireZ, 0.22, 0.05, cfg.segments, true, true)
	// Glowing status rings along spire.
	b.blue.AddCylinder(spireX, roofY+cfg.antennaHeight*0.42, spireZ, spireX, roofY+cfg.antennaHeight*0.46, spireZ, 0.46, 0.46, cfg.segments, true, true)
	b.light.AddCylinder(spireX, roofY+cfg.antennaHeight*0.68, spireZ, spireX, roofY+cfg.antennaHeight*0.71, spireZ, 0.24, 0.24, cfg.segments, true, true)
	b.light.AddSphere(spireX, roofY+cfg.antennaHeight+0.14, spireZ, 0.14, 0.14, 0.14, cfg.segments)
	// Directional scanner fins.
	for k := 0; k < 3; k++ {
		ang := float64(k)*2.0*math.Pi/3.0 + rng.Float64()*0.5
		b.metal.addBoxRotatedY(spireX+math.Cos(ang)*0.65, roofY+cfg.antennaHeight*0.24, spireZ+math.Sin(ang)*0.65, 0.95, 1.4, 0.12, ang)
	}

	// Heavy anti-ram security bollards along the front apron.
	mpolAddSecurityBollards(0, d*0.5+1.85, w*0.88, cfg.bollards, cfg.segments, rng, b)
}

// ============================================================================
// Shared architectural detail helpers
// ============================================================================

func mpolAddClassicWindow(cx, cy, cz, w, h, rotY float64, lit bool, b *mpolBuckets) {
	// Stone sill and lintel.
	b.trim.addBoxRotatedY(cx, cy-h*0.5-0.07, cz, w+0.20, 0.12, 0.22, rotY)
	b.trim.addBoxRotatedY(cx, cy+h*0.5+0.09, cz, w+0.22, 0.16, 0.20, rotY)
	// Window glass pane (or warm lit interior panel).
	if lit {
		b.light.addBoxRotatedY(cx, cy, cz, w, h, 0.06, rotY)
	} else {
		b.glass.addBoxRotatedY(cx, cy, cz, w, h, 0.06, rotY)
	}
	// Dark steel cross mullions.
	b.metal.addBoxRotatedY(cx, cy, cz, 0.05, h, 0.09, rotY)
	b.metal.addBoxRotatedY(cx, cy, cz, w, 0.05, 0.09, rotY)
}

func mpolAddBarredWindow(cx, cy, cz, w, h, rotY float64, bars int, b *mpolBuckets) {
	b.trim.addBoxRotatedY(cx, cy-h*0.5-0.05, cz, w+0.14, 0.09, 0.16, rotY)
	b.trim.addBoxRotatedY(cx, cy+h*0.5+0.05, cz, w+0.14, 0.09, 0.16, rotY)
	b.glass.addBoxRotatedY(cx, cy, cz, w, h, 0.05, rotY)
	// Vertical security bars rotated with the window face.
	cosY := math.Cos(rotY)
	sinY := math.Sin(rotY)
	for i := 0; i < bars; i++ {
		localX := -w*0.38 + float64(i)*(w*0.76)/float64(mpolMaxInt(1, bars-1))
		localZ := 0.055
		wx := cx + localX*cosY + localZ*sinY
		wz := cz - localX*sinY + localZ*cosY
		b.metal.addBoxRotatedY(wx, cy, wz, 0.032, h, 0.032, rotY)
	}
}

func mpolAddLatticeTower(cx, yBase, cz, baseW, topW, height float64, tiers, segs int, rng *mpolRNG, b *mpolBuckets) {
	if height <= 0.1 {
		return
	}
	if tiers < 2 {
		tiers = 2
	}
	legSegs := mpolMaxInt(6, segs/2)
	cornerSign := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}

	// 4 tapered corner legs.
	for _, cs := range cornerSign {
		x0 := cx + cs[0]*baseW*0.5
		z0 := cz + cs[1]*baseW*0.5
		x1 := cx + cs[0]*topW*0.5
		z1 := cz + cs[1]*topW*0.5
		b.metal.AddCylinder(x0, yBase, z0, x1, yBase+height*0.78, z1, 0.075, 0.045, legSegs, true, true)
	}

	// Horizontal rings and X-bracing diagonals on each tier.
	latticeH := height * 0.78
	for t := 0; t < tiers; t++ {
		f0 := float64(t) / float64(tiers)
		f1 := float64(t+1) / float64(tiers)
		y0 := yBase + f0*latticeH
		y1 := yBase + f1*latticeH
		w0 := baseW + (topW-baseW)*f0
		w1 := baseW + (topW-baseW)*f1
		for side := 0; side < 4; side++ {
			a := cornerSign[side]
			c := cornerSign[(side+1)%4]
			ax0, az0 := cx+a[0]*w0*0.5, cz+a[1]*w0*0.5
			cx0, cz0 := cx+c[0]*w0*0.5, cz+c[1]*w0*0.5
			ax1, az1 := cx+a[0]*w1*0.5, cz+a[1]*w1*0.5
			cx1, cz1 := cx+c[0]*w1*0.5, cz+c[1]*w1*0.5
			// Top horizontal rung.
			b.metal.AddCylinder(ax1, y1, az1, cx1, y1, cz1, 0.032, 0.032, 6, true, true)
			// X-braces.
			b.metal.AddCylinder(ax0, y0, az0, cx1, y1, cz1, 0.026, 0.026, 6, true, true)
			b.metal.AddCylinder(cx0, y0, cz0, ax1, y1, az1, 0.026, 0.026, 6, true, true)
		}
	}

	// Top antenna whip mast and glowing red aviation beacon.
	b.metal.AddCylinder(cx, yBase+latticeH, cz, cx, yBase+height, cz, 0.065, 0.02, segs, true, true)
	b.light.AddSphere(cx, yBase+height+0.11, cz, 0.11, 0.11, 0.11, segs)

	// Side-mounted microwave dish with seeded azimuth.
	az := rng.Float64() * 2.0 * math.Pi
	dishY := yBase + latticeH*0.64
	dishR := math.Min(0.55, baseW*0.30)
	dx := cx + math.Cos(az)*(topW*0.75)
	dz := cz + math.Sin(az)*(topW*0.75)
	b.metal.AddCylinder(cx, dishY, cz, dx, dishY, dz, 0.04, 0.04, 6, true, true)
	b.trim.AddCylinder(dx, dishY, dz, dx+math.Cos(az)*0.18, dishY, dz+math.Sin(az)*0.18, dishR, dishR*0.25, segs, true, true)
}

func mpolAddSecurityBollards(yBase, zFront, spanW float64, count, segs int, rng *mpolRNG, b *mpolBuckets) {
	if count <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		var bx float64
		if count == 1 {
			bx = 0
		} else {
			bx = -spanW*0.5 + float64(i)*spanW/float64(count-1)
		}
		jitterZ := (rng.Float64() - 0.5) * 0.04
		bz := zFront + jitterZ
		h := 0.88 + (rng.Float64()-0.5)*0.04
		// Heavy steel base flange & main cylinder.
		b.metal.AddCylinder(bx, yBase, bz, bx, yBase+0.06, bz, 0.16, 0.14, segs, true, true)
		b.metal.AddCylinder(bx, yBase+0.06, bz, bx, yBase+h-0.12, bz, 0.11, 0.105, segs, true, true)
		// Glowing blue top safety collar band.
		b.blue.AddCylinder(bx, yBase+h-0.12, bz, bx, yBase+h-0.05, bz, 0.112, 0.112, segs, true, true)
		// Domed steel cap.
		b.metal.AddSphere(bx, yBase+h-0.05, bz, 0.105, 0.075, 0.105, segs)
	}
}

// ============================================================================
// Low-level procedural mesh builder (prefixed mpol)
// ============================================================================

type mpolSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpolSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpolNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpolSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mpolSubmesh) AddQuadFlat(
	ax, ay, az, bx, by, bz, cx, cy, cz, dx, dy, dz float64,
	au, av, bu, bv, cu, cv, du, dv float64,
) {
	nx, ny, nz := mpolTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	id := m.AddVertex(dx, dy, dz, nx, ny, nz, du, dv)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *mpolSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.AddQuadFlat(x0, y0, z1, x1, y0, z1, x1, y1, z1, x0, y1, z1, 0, 0, sx, 0, sx, sy, 0, sy)
	// -Z back
	m.AddQuadFlat(x1, y0, z0, x0, y0, z0, x0, y1, z0, x1, y1, z0, 0, 0, sx, 0, sx, sy, 0, sy)
	// +X right
	m.AddQuadFlat(x1, y0, z1, x1, y0, z0, x1, y1, z0, x1, y1, z1, 0, 0, sz, 0, sz, sy, 0, sy)
	// -X left
	m.AddQuadFlat(x0, y0, z0, x0, y0, z1, x0, y1, z1, x0, y1, z0, 0, 0, sz, 0, sz, sy, 0, sy)
	// +Y top
	m.AddQuadFlat(x0, y1, z1, x1, y1, z1, x1, y1, z0, x0, y1, z0, 0, 0, sx, 0, sx, sz, 0, sz)
	// -Y bottom
	m.AddQuadFlat(x0, y0, z0, x1, y0, z0, x1, y0, z1, x0, y0, z1, 0, 0, sx, 0, sx, sz, 0, sz)
}

func (m *mpolSubmesh) addBoxRotatedY(cx, cy, cz, sx, sy, sz, angleY float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	if math.Abs(angleY) < 1e-9 {
		m.AddBox(cx, cy, cz, sx, sy, sz)
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosA, sinA := math.Cos(angleY), math.Sin(angleY)
	xf := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cosA + lz*sinA, cy + ly, cz - lx*sinA + lz*cosA
	}
	p000x, p000y, p000z := xf(-hx, -hy, -hz)
	p100x, p100y, p100z := xf(hx, -hy, -hz)
	p110x, p110y, p110z := xf(hx, hy, -hz)
	p010x, p010y, p010z := xf(-hx, hy, -hz)
	p001x, p001y, p001z := xf(-hx, -hy, hz)
	p101x, p101y, p101z := xf(hx, -hy, hz)
	p111x, p111y, p111z := xf(hx, hy, hz)
	p011x, p011y, p011z := xf(-hx, hy, hz)

	m.AddQuadFlat(p001x, p001y, p001z, p101x, p101y, p101z, p111x, p111y, p111z, p011x, p011y, p011z, 0, 0, sx, 0, sx, sy, 0, sy)
	m.AddQuadFlat(p100x, p100y, p100z, p000x, p000y, p000z, p010x, p010y, p010z, p110x, p110y, p110z, 0, 0, sx, 0, sx, sy, 0, sy)
	m.AddQuadFlat(p101x, p101y, p101z, p100x, p100y, p100z, p110x, p110y, p110z, p111x, p111y, p111z, 0, 0, sz, 0, sz, sy, 0, sy)
	m.AddQuadFlat(p000x, p000y, p000z, p001x, p001y, p001z, p011x, p011y, p011z, p010x, p010y, p010z, 0, 0, sz, 0, sz, sy, 0, sy)
	m.AddQuadFlat(p011x, p011y, p011z, p111x, p111y, p111z, p110x, p110y, p110z, p010x, p010y, p010z, 0, 0, sx, 0, sx, sz, 0, sz)
	m.AddQuadFlat(p000x, p000y, p000z, p100x, p100y, p100z, p101x, p101y, p101z, p001x, p001y, p001z, 0, 0, sx, 0, sx, sz, 0, sz)
}

func (m *mpolSubmesh) AddCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	ax, ay, az := x1-x0, y1-y0, z1-z0
	length := math.Sqrt(ax*ax + ay*ay + az*az)
	if length < 1e-8 || (r0 <= 0 && r1 <= 0) {
		return
	}
	ux, uy, uz := ax/length, ay/length, az/length

	// Build orthonormal basis (tx, ty, tz) and (bx, by, bz) perpendicular to axis u.
	var rx, ry, rz float64
	if math.Abs(uy) < 0.9 {
		rx, ry, rz = 0, 1, 0
	} else {
		rx, ry, rz = 1, 0, 0
	}
	tx, ty, tz := mpolNormalize3(uy*rz-uz*ry, uz*rx-ux*rz, ux*ry-uy*rx)
	bx, by, bz := mpolNormalize3(uy*tz-uz*ty, uz*tx-ux*tz, ux*ty-uy*tx)

	slope := (r0 - r1) / length
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		d0x, d0y, d0z := c0*tx+s0*bx, c0*ty+s0*by, c0*tz+s0*bz
		d1x, d1y, d1z := c1*tx+s1*bx, c1*ty+s1*by, c1*tz+s1*bz

		n0x, n0y, n0z := mpolNormalize3(d0x+slope*ux, d0y+slope*uy, d0z+slope*uz)
		n1x, n1y, n1z := mpolNormalize3(d1x+slope*ux, d1y+slope*uy, d1z+slope*uz)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p00 := m.AddVertex(x0+r0*d0x, y0+r0*d0y, z0+r0*d0z, n0x, n0y, n0z, u0, 0)
		p10 := m.AddVertex(x0+r0*d1x, y0+r0*d1y, z0+r0*d1z, n1x, n1y, n1z, u1, 0)
		p11 := m.AddVertex(x1+r1*d1x, y1+r1*d1y, z1+r1*d1z, n1x, n1y, n1z, u1, length)
		p01 := m.AddVertex(x1+r1*d0x, y1+r1*d0y, z1+r1*d0z, n0x, n0y, n0z, u0, length)
		m.AddTri(p00, p11, p10)
		m.AddTri(p00, p01, p11)
	}

	if capBottom && r0 > 1e-6 {
		center := m.AddVertex(x0, y0, z0, -ux, -uy, -uz, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := m.AddVertex(x0+r0*(c0*tx+s0*bx), y0+r0*(c0*ty+s0*by), z0+r0*(c0*tz+s0*bz), -ux, -uy, -uz, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.AddVertex(x0+r0*(c1*tx+s1*bx), y0+r0*(c1*ty+s1*by), z0+r0*(c1*tz+s1*bz), -ux, -uy, -uz, 0.5+0.5*c1, 0.5+0.5*s1)
			m.AddTri(center, v0, v1)
		}
	}
	if capTop && r1 > 1e-6 {
		center := m.AddVertex(x1, y1, z1, ux, uy, uz, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2.0 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := m.AddVertex(x1+r1*(c0*tx+s0*bx), y1+r1*(c0*ty+s0*by), z1+r1*(c0*tz+s0*bz), ux, uy, uz, 0.5+0.5*c0, 0.5+0.5*s0)
			v1 := m.AddVertex(x1+r1*(c1*tx+s1*bx), y1+r1*(c1*ty+s1*by), z1+r1*(c1*tz+s1*bz), ux, uy, uz, 0.5+0.5*c1, 0.5+0.5*s1)
			m.AddTri(center, v0, v1)
		}
	}
}

func (m *mpolSubmesh) AddSphere(cx, cy, cz, rx, ry, rz float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rings := mpolMaxInt(4, segs/2)
	for r := 0; r < rings; r++ {
		phi0 := -math.Pi*0.5 + float64(r)*math.Pi/float64(rings)
		phi1 := -math.Pi*0.5 + float64(r+1)*math.Pi/float64(rings)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)

		for s := 0; s < segs; s++ {
			th0 := float64(s) * 2.0 * math.Pi / float64(segs)
			th1 := float64(s+1) * 2.0 * math.Pi / float64(segs)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00 := m.AddVertex(cx+rx*cp0*ct0, cy+ry*sp0, cz+rz*cp0*st0, cp0*ct0/rx, sp0/ry, cp0*st0/rz, u0, v0)
			p10 := m.AddVertex(cx+rx*cp0*ct1, cy+ry*sp0, cz+rz*cp0*st1, cp0*ct1/rx, sp0/ry, cp0*st1/rz, u1, v0)
			p11 := m.AddVertex(cx+rx*cp1*ct1, cy+ry*sp1, cz+rz*cp1*st1, cp1*ct1/rx, sp1/ry, cp1*st1/rz, u1, v1)
			p01 := m.AddVertex(cx+rx*cp1*ct0, cy+ry*sp1, cz+rz*cp1*st0, cp1*ct0/rx, sp1/ry, cp1*st0/rz, u0, v1)
			if r > 0 {
				m.AddTri(p00, p01, p10)
			}
			if r < rings-1 {
				m.AddTri(p10, p01, p11)
			}
		}
	}
}

func (m *mpolSubmesh) addArchway(cx, yBase, zFront, openingW, openingH, depth, thickness float64, segs int) {
	halfW := openingW * 0.5
	springY := yBase + math.Max(0.4, openingH-halfW)
	// Left & right piers.
	m.AddBox(cx-halfW-thickness*0.5, yBase+(springY-yBase)*0.5, zFront-depth*0.5, thickness, springY-yBase, depth)
	m.AddBox(cx+halfW+thickness*0.5, yBase+(springY-yBase)*0.5, zFront-depth*0.5, thickness, springY-yBase, depth)

	// Semicircular arch ring.
	arcSegs := mpolMaxInt(8, segs/2)
	rIn := halfW
	rOut := halfW + thickness
	z0, z1 := zFront-depth, zFront
	for i := 0; i < arcSegs; i++ {
		a0 := float64(i) * math.Pi / float64(arcSegs)
		a1 := float64(i+1) * math.Pi / float64(arcSegs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ix0, iy0 := cx+rIn*c0, springY+rIn*s0
		ox0, oy0 := cx+rOut*c0, springY+rOut*s0
		ix1, iy1 := cx+rIn*c1, springY+rIn*s1
		ox1, oy1 := cx+rOut*c1, springY+rOut*s1

		u0 := float64(i) / float64(arcSegs)
		u1 := float64(i+1) / float64(arcSegs)
		// Front face (+Z).
		m.AddQuadFlat(ix0, iy0, z1, ox0, oy0, z1, ox1, oy1, z1, ix1, iy1, z1, u0, 0, u0, 1, u1, 1, u1, 0)
		// Back face (-Z).
		m.AddQuadFlat(ox0, oy0, z0, ix0, iy0, z0, ix1, iy1, z0, ox1, oy1, z0, u0, 0, u0, 1, u1, 1, u1, 0)
		// Outer rim.
		m.AddQuadFlat(ox0, oy0, z1, ox0, oy0, z0, ox1, oy1, z0, ox1, oy1, z1, u0, 0, u0, depth, u1, depth, u1, 0)
		// Inner soffit.
		m.AddQuadFlat(ix0, iy0, z0, ix0, iy0, z1, ix1, iy1, z1, ix1, iy1, z0, u0, 0, u0, depth, u1, depth, u1, 0)
	}
}

func (m *mpolSubmesh) addCurvedArcWall(cx, cz, y0, y1, rInner, rOuter, a0, a1 float64, segs int) {
	if y1 <= y0 || rOuter <= rInner {
		return
	}
	arcSegs := mpolMaxInt(6, segs/2)
	h := y1 - y0
	for i := 0; i < arcSegs; i++ {
		t0 := a0 + float64(i)*(a1-a0)/float64(arcSegs)
		t1 := a0 + float64(i+1)*(a1-a0)/float64(arcSegs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		ox0, oz0 := cx+rOuter*c0, cz+rOuter*s0
		ox1, oz1 := cx+rOuter*c1, cz+rOuter*s1
		ix0, iz0 := cx+rInner*c0, cz+rInner*s0
		ix1, iz1 := cx+rInner*c1, cz+rInner*s1

		u0 := float64(i) / float64(arcSegs)
		u1 := float64(i+1) / float64(arcSegs)
		// Outer curved face.
		m.AddQuadFlat(ox1, y0, oz1, ox0, y0, oz0, ox0, y1, oz0, ox1, y1, oz1, u1, 0, u0, 0, u0, h, u1, h)
		// Inner curved face.
		m.AddQuadFlat(ix0, y0, iz0, ix1, y0, iz1, ix1, y1, iz1, ix0, y1, iz0, u0, 0, u1, 0, u1, h, u0, h)
		// Top ring.
		m.AddQuadFlat(ix0, y1, iz0, ix1, y1, iz1, ox1, y1, oz1, ox0, y1, oz0, u0, 0, u1, 0, u1, 1, u0, 1)
		// Bottom ring.
		m.AddQuadFlat(ox0, y0, oz0, ox1, y0, oz1, ix1, y0, iz1, ix0, y0, iz0, u0, 0, u1, 0, u1, 1, u0, 1)
	}
	// End caps at a0 and a1.
	c0, s0 := math.Cos(a0), math.Sin(a0)
	c1, s1 := math.Cos(a1), math.Sin(a1)
	m.AddQuadFlat(cx+rInner*c0, y0, cz+rInner*s0, cx+rOuter*c0, y0, cz+rOuter*s0, cx+rOuter*c0, y1, cz+rOuter*s0, cx+rInner*c0, y1, cz+rInner*s0, 0, 0, 1, 0, 1, h, 0, h)
	m.AddQuadFlat(cx+rOuter*c1, y0, cz+rOuter*s1, cx+rInner*c1, y0, cz+rInner*s1, cx+rInner*c1, y1, cz+rInner*s1, cx+rOuter*c1, y1, cz+rOuter*s1, 0, 0, 1, 0, 1, h, 0, h)
}

func (m *mpolSubmesh) AddGableRoof(cx, yBase, cz, width, depth, ridgeH, overhang float64) {
	hw := width*0.5 + overhang
	hd := depth*0.5 + overhang
	x0, x1 := cx-hw, cx+hw
	z0, z1 := cz-hd, cz+hd
	yTop := yBase + ridgeH

	// Left roof slope.
	m.AddQuadFlat(x0, yBase, z0, x0, yBase, z1, cx, yTop, z1, cx, yTop, z0, 0, 0, depth, 0, depth, ridgeH, 0, ridgeH)
	// Right roof slope.
	m.AddQuadFlat(x1, yBase, z1, x1, yBase, z0, cx, yTop, z0, cx, yTop, z1, 0, 0, depth, 0, depth, ridgeH, 0, ridgeH)
	// Bottom soffit.
	m.AddQuadFlat(x0, yBase, z0, x1, yBase, z0, x1, yBase, z1, x0, yBase, z1, 0, 0, width, 0, width, depth, 0, depth)
	// Front (+Z) gable triangle.
	nx, ny, nz := mpolTriNormal(x0, yBase, z1, x1, yBase, z1, cx, yTop, z1)
	a := m.AddVertex(x0, yBase, z1, nx, ny, nz, 0, 0)
	bb := m.AddVertex(x1, yBase, z1, nx, ny, nz, width, 0)
	c := m.AddVertex(cx, yTop, z1, nx, ny, nz, width*0.5, ridgeH)
	m.AddTri(a, bb, c)
	// Back (-Z) gable triangle.
	nx, ny, nz = mpolTriNormal(x1, yBase, z0, x0, yBase, z0, cx, yTop, z0)
	a = m.AddVertex(x1, yBase, z0, nx, ny, nz, 0, 0)
	bb = m.AddVertex(x0, yBase, z0, nx, ny, nz, width, 0)
	c = m.AddVertex(cx, yTop, z0, nx, ny, nz, width*0.5, ridgeH)
	m.AddTri(a, bb, c)
}

// ============================================================================
// Math, color, RNG, and atomic I/O utilities (prefixed mpol)
// ============================================================================

type mpolRNG struct {
	state uint64
}

func mpolNewRNG(seed int64) *mpolRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpolRNG{state: s}
}

func (r *mpolRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mpolRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func mpolTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mpolNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mpolNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mpolIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpolMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mpolCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mpolParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	r, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", s)
	}
	g, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", s)
	}
	bl, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q", s)
	}
	return [3]float64{
		mpolSRGBToLinear(float64(r) / 255.0),
		mpolSRGBToLinear(float64(g) / 255.0),
		mpolSRGBToLinear(float64(bl) / 255.0),
	}, nil
}

func mpolSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mpolWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mpol-*.tmp")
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
