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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural sleigh presets.
const (
	MeshSleighPresetHoliday  = "holiday"
	MeshSleighPresetTroika   = "troika"
	MeshSleighPresetDogsled  = "dogsled"
	MeshSleighPresetBobsled  = "bobsled"
	MeshSleighPresetIceQueen = "icequeen"
)

const (
	mslgDefaultPreset     = MeshSleighPresetHoliday
	mslgDefaultRunnerCurl = 1.0
	mslgDefaultCargo      = true
	mslgDefaultLanterns   = true
	mslgDefaultSegments   = 20
	mslgDefaultSeed       = int64(1)

	mslgMinLength     = 1.2
	mslgMaxLength     = 6.0
	mslgMinWidth      = 0.5
	mslgMaxWidth      = 2.6
	mslgMinHeight     = 0.45
	mslgMaxHeight     = 2.4
	mslgMinRunnerCurl = 0.0
	mslgMaxRunnerCurl = 1.5
	mslgMinSegments   = 8
	mslgMaxSegments   = 48
)

// MeshSleighPresets returns all supported sleigh presets in canonical order.
func MeshSleighPresets() []string {
	return []string{
		MeshSleighPresetHoliday,
		MeshSleighPresetTroika,
		MeshSleighPresetDogsled,
		MeshSleighPresetBobsled,
		MeshSleighPresetIceQueen,
	}
}

// MeshSleighPresetDefaults returns realistic default (length, width, height) in meters for preset.
func MeshSleighPresetDefaults(preset string) (length, width, height float64) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case MeshSleighPresetTroika:
		return 3.20, 1.45, 1.65
	case MeshSleighPresetDogsled:
		return 2.60, 0.72, 1.02
	case MeshSleighPresetBobsled:
		return 3.60, 0.86, 0.72
	case MeshSleighPresetIceQueen:
		return 3.10, 1.40, 1.75
	default: // holiday
		return 2.80, 1.30, 1.35
	}
}

// MeshSleighOptions configures BuildMeshSleigh and WriteMeshSleighGLB for procedural
// winter holiday Santa sleighs, Victorian Russian troika sleighs, Arctic Inuit dog-sleds,
// Olympic racing bobsleds, and fantasy ice-queen crystal sleighs.
type MeshSleighOptions struct {
	// Preset selects the sleigh archetype: holiday, troika, dogsled, bobsled, or icequeen.
	Preset string
	// Length is the overall sleigh length in meters; 0 uses the preset default.
	Length float64
	// Width is the overall sleigh width in meters; 0 uses the preset default.
	Width float64
	// Height is the overall sleigh height in meters; 0 uses the preset default.
	Height float64
	// RunnerCurl controls the front runner upturn and scroll curl factor in [0.0, 1.5].
	RunnerCurl float64
	// Cargo adds cargo bay items (gift sack & boxes, trunk, canvas supply bag, gear, or crystal chest).
	Cargo bool
	// Lanterns adds twin carriage lanterns, trail lamps, marker lights, or frost lanterns.
	Lanterns bool
	// Segments controls curve and radial tessellation resolution in [8, 48].
	Segments int
	// Seed controls deterministic subtle variation.
	Seed int64
	// BodyColor overrides the body lacquer/wood/fiberglass/crystal color in #RRGGBB hex.
	BodyColor string
	// TrimColor overrides the gold/brass/lashing/silver trim color in #RRGGBB hex.
	TrimColor string
	// RunnerColor overrides the runner blade and stanchion color in #RRGGBB hex.
	RunnerColor string
	// SeatColor overrides the velvet/fur/canvas/foam seat color in #RRGGBB hex.
	SeatColor string
	// LightColor overrides the lantern glow / emissive rune color in #RRGGBB hex.
	LightColor string
}

// DefaultMeshSleighOptions returns the default options for BuildMeshSleigh and WriteMeshSleighGLB.
func DefaultMeshSleighOptions() MeshSleighOptions {
	return MeshSleighOptions{
		Preset:     mslgDefaultPreset,
		Length:     0,
		Width:      0,
		Height:     0,
		RunnerCurl: mslgDefaultRunnerCurl,
		Cargo:      mslgDefaultCargo,
		Lanterns:   mslgDefaultLanterns,
		Segments:   mslgDefaultSegments,
		Seed:       mslgDefaultSeed,
	}
}

// MeshSleighReport summarizes a BuildMeshSleigh or WriteMeshSleighGLB run.
type MeshSleighReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	Height     float64    `json:"height"`
	RunnerCurl float64    `json:"runnerCurl"`
	Cargo      bool       `json:"cargo"`
	Lanterns   bool       `json:"lanterns"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mslgNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	runnerCurl  float64
	cargo       bool
	lanterns    bool
	segments    int
	seed        int64
	bodyColor   [3]float64
	trimColor   [3]float64
	runnerColor [3]float64
	seatColor   [3]float64
	lightColor  [3]float64
}

func mslgPresetDefaultColors(preset string) (body, trim, runner, seat, light string) {
	switch preset {
	case MeshSleighPresetTroika:
		return "#4a1c1a", "#d4af37", "#5e646c", "#8a6f52", "#ffd488"
	case MeshSleighPresetDogsled:
		return "#8c6239", "#5c432b", "#755130", "#4d5648", "#ffbe66"
	case MeshSleighPresetBobsled:
		return "#1646a8", "#e4e8ee", "#b8c2cc", "#20242c", "#62d8ff"
	case MeshSleighPresetIceQueen:
		return "#6cc8f5", "#d8e6f4", "#c4daf0", "#284578", "#48f0ff"
	default: // holiday
		return "#9e141c", "#d8ad3c", "#c9a23b", "#6e1022", "#ffcf78"
	}
}

func mslgNormalizeOptions(opts MeshSleighOptions) (mslgNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mslgDefaultPreset
	}
	switch preset {
	case MeshSleighPresetHoliday,
		MeshSleighPresetTroika,
		MeshSleighPresetDogsled,
		MeshSleighPresetBobsled,
		MeshSleighPresetIceQueen:
	default:
		return mslgNormalizedOpts{}, fmt.Errorf(
			"gen mesh sleigh: unsupported preset %q (want holiday, troika, dogsled, bobsled, or icequeen)", opts.Preset)
	}

	defL, defW, defH := MeshSleighPresetDefaults(preset)

	length := opts.Length
	if !mslgIsFinite(length) {
		return mslgNormalizedOpts{}, fmt.Errorf("gen mesh sleigh: length must be finite, got %v", opts.Length)
	}
	if length == 0 {
		length = defL
	} else if length < mslgMinLength || length > mslgMaxLength {
		return mslgNormalizedOpts{}, fmt.Errorf(
			"gen mesh sleigh: length must be 0 or in [%v, %v], got %v", mslgMinLength, mslgMaxLength, opts.Length)
	}

	width := opts.Width
	if !mslgIsFinite(width) {
		return mslgNormalizedOpts{}, fmt.Errorf("gen mesh sleigh: width must be finite, got %v", opts.Width)
	}
	if width == 0 {
		width = defW
	} else if width < mslgMinWidth || width > mslgMaxWidth {
		return mslgNormalizedOpts{}, fmt.Errorf(
			"gen mesh sleigh: width must be 0 or in [%v, %v], got %v", mslgMinWidth, mslgMaxWidth, opts.Width)
	}

	height := opts.Height
	if !mslgIsFinite(height) {
		return mslgNormalizedOpts{}, fmt.Errorf("gen mesh sleigh: height must be finite, got %v", opts.Height)
	}
	if height == 0 {
		height = defH
	} else if height < mslgMinHeight || height > mslgMaxHeight {
		return mslgNormalizedOpts{}, fmt.Errorf(
			"gen mesh sleigh: height must be 0 or in [%v, %v], got %v", mslgMinHeight, mslgMaxHeight, opts.Height)
	}

	if !mslgIsFinite(opts.RunnerCurl) || opts.RunnerCurl < mslgMinRunnerCurl || opts.RunnerCurl > mslgMaxRunnerCurl {
		return mslgNormalizedOpts{}, fmt.Errorf(
			"gen mesh sleigh: runner-curl must be finite in [%v, %v], got %v", mslgMinRunnerCurl, mslgMaxRunnerCurl, opts.RunnerCurl)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mslgDefaultSegments
	}
	if segments < mslgMinSegments || segments > mslgMaxSegments {
		return mslgNormalizedOpts{}, fmt.Errorf(
			"gen mesh sleigh: segments must be in [%d, %d], got %d", mslgMinSegments, mslgMaxSegments, opts.Segments)
	}

	defBody, defTrim, defRunner, defSeat, defLight := mslgPresetDefaultColors(preset)
	pickHex := func(raw, def string) string {
		s := strings.TrimSpace(raw)
		if s == "" {
			return def
		}
		return s
	}

	bodyCol, err := mslgParseHexRGBLinear(pickHex(opts.BodyColor, defBody))
	if err != nil {
		return mslgNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}
	trimCol, err := mslgParseHexRGBLinear(pickHex(opts.TrimColor, defTrim))
	if err != nil {
		return mslgNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}
	runnerCol, err := mslgParseHexRGBLinear(pickHex(opts.RunnerColor, defRunner))
	if err != nil {
		return mslgNormalizedOpts{}, diag.Usagef("-runner-color: %v", err)
	}
	seatCol, err := mslgParseHexRGBLinear(pickHex(opts.SeatColor, defSeat))
	if err != nil {
		return mslgNormalizedOpts{}, diag.Usagef("-seat-color: %v", err)
	}
	lightCol, err := mslgParseHexRGBLinear(pickHex(opts.LightColor, defLight))
	if err != nil {
		return mslgNormalizedOpts{}, diag.Usagef("-light-color: %v", err)
	}

	return mslgNormalizedOpts{
		preset:      preset,
		length:      length,
		width:       width,
		height:      height,
		runnerCurl:  opts.RunnerCurl,
		cargo:       opts.Cargo,
		lanterns:    opts.Lanterns,
		segments:    segments,
		seed:        opts.Seed,
		bodyColor:   bodyCol,
		trimColor:   trimCol,
		runnerColor: runnerCol,
		seatColor:   seatCol,
		lightColor:  lightCol,
	}, nil
}

// BuildMeshSleigh procedurally constructs a multi-material winter sleigh model as a scenemodel.Built.
func BuildMeshSleigh(opts MeshSleighOptions) (*scenemodel.Built, MeshSleighReport, error) {
	cfg, err := mslgNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSleighReport{}, err
	}

	rng := mslgNewRNG(cfg.seed)
	b := mslgNewBuilder(cfg)

	switch cfg.preset {
	case MeshSleighPresetHoliday:
		mslgBuildHoliday(b, cfg, rng)
	case MeshSleighPresetTroika:
		mslgBuildTroika(b, cfg, rng)
	case MeshSleighPresetDogsled:
		mslgBuildDogsled(b, cfg, rng)
	case MeshSleighPresetBobsled:
		mslgBuildBobsled(b, cfg, rng)
	case MeshSleighPresetIceQueen:
		mslgBuildIceQueen(b, cfg, rng)
	}

	return b.Finalize(cfg)
}

// WriteMeshSleighGLB generates a procedural sleigh model and writes it atomically to outPath.
func WriteMeshSleighGLB(outPath string, opts MeshSleighOptions) (MeshSleighReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSleighReport{}, errors.New("gen mesh sleigh: output path is required")
	}

	built, rep, err := BuildMeshSleigh(opts)
	if err != nil {
		return MeshSleighReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSleighReport{}, fmt.Errorf("gen mesh sleigh: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSleighReport{}, fmt.Errorf("gen mesh sleigh: mkdir: %w", err)
	}
	if err := mslgWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSleighReport{}, fmt.Errorf("gen mesh sleigh: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry builder
// ---------------------------------------------------------------------------

type mslgMatSlot int

const (
	mslgMatBody mslgMatSlot = iota
	mslgMatTrim
	mslgMatRunner
	mslgMatSeat
	mslgMatCargo
	mslgMatLight
	mslgMatCount
)

type mslgBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mslgBuilder struct {
	buckets [mslgMatCount]*mslgBucket
}

func mslgNewBuilder(cfg mslgNormalizedOpts) *mslgBuilder {
	bodyRough := float32(0.24)
	bodyMetal := float32(0.12)
	bodyAlpha := float32(1.0)
	var bodyEmissive math3d.Vec3

	trimRough := float32(0.24)
	trimMetal := float32(0.92)

	runnerRough := float32(0.22)
	runnerMetal := float32(0.90)

	seatRough := float32(0.86)
	seatMetal := float32(0.0)

	cargoHex := "#235c36"
	cargoRough := float32(0.76)
	cargoMetal := float32(0.04)

	lightGain := float32(1.65)

	switch cfg.preset {
	case MeshSleighPresetTroika:
		bodyRough = 0.30
		bodyMetal = 0.08
		trimRough = 0.26
		trimMetal = 0.90
		runnerRough = 0.34
		runnerMetal = 0.86
		seatRough = 0.88
		cargoHex = "#5c3b22"
		cargoRough = 0.72
	case MeshSleighPresetDogsled:
		bodyRough = 0.74
		bodyMetal = 0.0
		trimRough = 0.84
		trimMetal = 0.02
		runnerRough = 0.56
		runnerMetal = 0.25
		seatRough = 0.86
		cargoHex = "#7a6e54"
		cargoRough = 0.84
	case MeshSleighPresetBobsled:
		bodyRough = 0.14
		bodyMetal = 0.18
		trimRough = 0.24
		trimMetal = 0.82
		runnerRough = 0.16
		runnerMetal = 0.96
		seatRough = 0.82
		cargoHex = "#2d333d"
		cargoRough = 0.62
		lightGain = 1.90
	case MeshSleighPresetIceQueen:
		bodyRough = 0.12
		bodyMetal = 0.10
		bodyAlpha = 0.86
		bodyEmissive = math3d.Vec3{
			X: float32(cfg.bodyColor[0]) * 0.14,
			Y: float32(cfg.bodyColor[1]) * 0.18,
			Z: float32(cfg.bodyColor[2]) * 0.24,
		}
		trimRough = 0.18
		trimMetal = 0.94
		runnerRough = 0.16
		runnerMetal = 0.95
		seatRough = 0.84
		cargoHex = "#3e78a8"
		cargoRough = 0.22
		cargoMetal = 0.30
		lightGain = 2.10
	}

	cargoCol, _ := mslgParseHexRGBLinear(cargoHex)

	makeBucket := func(name string, col [3]float64, alpha, rough, metal float32, emissive math3d.Vec3) *mslgBucket {
		return &mslgBucket{
			name: name,
			material: scenemodel.Material{
				Name:        name,
				DoubleSided: name == "sleigh_body", // seen from both sides
				BaseColor: math3d.Vec4{
					X: float32(col[0]),
					Y: float32(col[1]),
					Z: float32(col[2]),
					W: alpha,
				},
				Roughness: rough,
				Metallic:  metal,
				Emissive:  emissive,
			},
		}
	}

	lightEmissive := math3d.Vec3{
		X: float32(cfg.lightColor[0]) * lightGain,
		Y: float32(cfg.lightColor[1]) * lightGain,
		Z: float32(cfg.lightColor[2]) * lightGain,
	}

	b := &mslgBuilder{}
	b.buckets[mslgMatBody] = makeBucket("sleigh_body", cfg.bodyColor, bodyAlpha, bodyRough, bodyMetal, bodyEmissive)
	b.buckets[mslgMatTrim] = makeBucket("sleigh_trim", cfg.trimColor, 1.0, trimRough, trimMetal, math3d.Vec3{})
	b.buckets[mslgMatRunner] = makeBucket("sleigh_runner", cfg.runnerColor, 1.0, runnerRough, runnerMetal, math3d.Vec3{})
	b.buckets[mslgMatSeat] = makeBucket("sleigh_seat", cfg.seatColor, 1.0, seatRough, seatMetal, math3d.Vec3{})
	b.buckets[mslgMatCargo] = makeBucket("sleigh_cargo", cargoCol, 1.0, cargoRough, cargoMetal, math3d.Vec3{})
	b.buckets[mslgMatLight] = makeBucket("sleigh_light", cfg.lightColor, 1.0, 0.16, 0.05, lightEmissive)
	return b
}

func (b *mslgBuilder) Finalize(cfg mslgNormalizedOpts) (*scenemodel.Built, MeshSleighReport, error) {
	hasVerts := false
	minY := math.Inf(1)
	for _, bk := range b.buckets {
		for _, p := range bk.positions {
			hasVerts = true
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !hasVerts {
		return nil, MeshSleighReport{}, errors.New("gen mesh sleigh: generated empty geometry")
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, bk := range b.buckets {
			for i := range bk.positions {
				bk.positions[i].Y += shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	var parts []scenemodel.Part
	var matNames []string

	for _, bk := range b.buckets {
		if len(bk.indices) == 0 {
			continue
		}
		for _, p := range bk.positions {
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
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   authorwinding.FaceOutward(bk.positions, bk.normals, bk.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("sleigh")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSleighReport{}, fmt.Errorf("gen mesh sleigh: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sleigh": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "sleigh",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshSleighReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Width:      cfg.width,
		Height:     cfg.height,
		RunnerCurl: cfg.runnerCurl,
		Cargo:      cfg.cargo,
		Lanterns:   cfg.lanterns,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  bMin,
		BoundsMax:  bMax,
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Preset 1: Holiday (Ornate Crimson-and-Gold Santa Sleigh)
// ---------------------------------------------------------------------------

func mslgBuildHoliday(b *mslgBuilder, cfg mslgNormalizedOpts, rng *mslgRNG) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments
	bodyBk := b.buckets[mslgMatBody]
	trimBk := b.buckets[mslgMatTrim]
	runBk := b.buckets[mslgMatRunner]
	seatBk := b.buckets[mslgMatSeat]
	cargoBk := b.buckets[mslgMatCargo]
	lightBk := b.buckets[mslgMatLight]

	runnerHalfX := W * 0.41
	deckY := H * 0.24
	bladeH := math.Max(0.028, H*0.026)
	bladeW := math.Max(0.036, W*0.032)

	// 1. Twin sweeping upturned gilded steel runners with spiral prow curl.
	for _, side := range []float64{-1, 1} {
		x := side * runnerHalfX
		pts := mslgBuildCurledRunnerPath(x, bladeH*0.5, -L*0.48, L*0.30, L*0.24, H*0.36, cfg.runnerCurl, segs)
		mslgAddSweptRect(runBk, pts, bladeW*0.5, bladeH*0.5, mslgVec3{0, 1, 0}, true)
		// Decorative outer gilded edge rib along runner.
		ribPts := make([]mslgVec3, len(pts))
		for i, p := range pts {
			ribPts[i] = mslgVec3{p.x + side*bladeW*0.52, p.y, p.z}
		}
		mslgAddSweptTubeConst(trimBk, ribPts, bladeH*0.28, mslgClampInt(segs/2, 6, 12), true)
	}

	// 2. Curved stanchions & cross-braces linking runners to chassis undercarriage.
	stanchionZs := []float64{-L * 0.36, -L * 0.04, L * 0.24}
	for _, z := range stanchionZs {
		// Transverse under-deck cross-bar.
		mslgAddCylinder(runBk, mslgVec3{-runnerHalfX, deckY - bladeH*0.6, z}, mslgVec3{runnerHalfX, deckY - bladeH*0.6, z},
			bladeH*0.48, bladeH*0.48, mslgClampInt(segs/2, 8, 14), true, true)
		// Lower runner tie bar.
		mslgAddCylinder(runBk, mslgVec3{-runnerHalfX, bladeH * 1.4, z}, mslgVec3{runnerHalfX, bladeH * 1.4, z},
			bladeH*0.34, bladeH*0.34, mslgClampInt(segs/2, 6, 12), true, true)
		for _, side := range []float64{-1, 1} {
			x0 := side * runnerHalfX
			x1 := side * W * 0.36
			// S-curved stanchion from runner to deck rail.
			stPts := []mslgVec3{
				{x0, bladeH, z},
				{x0 - side*W*0.03, bladeH + (deckY-bladeH)*0.35, z + L*0.025},
				{x1 + side*W*0.02, bladeH + (deckY-bladeH)*0.72, z - L*0.015},
				{x1, deckY, z},
			}
			mslgAddSweptTubeConst(runBk, stPts, bladeH*0.42, mslgClampInt(segs/2, 6, 12), true)
			// Gold collar ring at mid-stanchion.
			mslgAddCylinder(trimBk, mslgVec3{stPts[1].x, stPts[1].y - 0.014, stPts[1].z},
				mslgVec3{stPts[1].x, stPts[1].y + 0.014, stPts[1].z}, bladeH*0.62, bladeH*0.62, 10, true, true)
		}
	}

	// 3. Floorboard deck & rear cargo floor.
	deckLen := L * 0.78
	deckW := W * 0.78
	deckThick := math.Max(0.035, H*0.032)
	mslgAddBox(bodyBk, 0, deckY+deckThick*0.5, -L*0.07, deckW, deckThick, deckLen)
	// Gold perimeter trim frame around undercarriage edge.
	mslgAddBox(trimBk, 0, deckY+deckThick*0.15, -L*0.07, deckW+0.025, deckThick*0.45, deckLen+0.02)

	// 4. Scrolled crimson side panels (flared outward toward top rim).
	panelSamples := segs + 6
	wallThick := math.Max(0.036, W*0.032)
	for _, side := range []float64{-1, 1} {
		lower := make([]mslgVec3, panelSamples+1)
		upper := make([]mslgVec3, panelSamples+1)
		for i := 0; i <= panelSamples; i++ {
			t := float64(i) / float64(panelSamples) // 0 = rear (-Z), 1 = front prow (+Z)
			z := -L*0.46 + t*L*0.80
			// Classic sleigh top profile: high rear cargo wing, high backrest peak, low curved waist, tall sweeping prow.
			var hFrac float64
			switch {
			case t < 0.22:
				// Rear cargo bay wing rising to backrest.
				u := t / 0.22
				hFrac = 0.44 + 0.34*mslgSmoothstep(u)
			case t < 0.56:
				// Backrest peak dipping smoothly into passenger waist.
				u := (t - 0.22) / 0.34
				hFrac = 0.78 - 0.40*math.Sin(u*math.Pi*0.72)
			case t < 0.85:
				// Waist rising into sweeping front dashboard prow.
				u := (t - 0.56) / 0.29
				hFrac = 0.47 + 0.38*mslgSmoothstep(u)
			default:
				// Dramatic front scrolled prow crest.
				u := (t - 0.85) / 0.15
				hFrac = 0.85 + 0.12*math.Sin(u*math.Pi*0.85)
			}
			yLow := deckY + deckThick*0.5
			if t > 0.78 {
				// Front undercarriage sweeps slightly upward toward prow.
				u := (t - 0.78) / 0.22
				yLow += H * 0.16 * u * u
			}
			yHigh := deckY + (H-deckY)*hFrac
			flare := W * (0.045 + 0.04*hFrac)
			lower[i] = mslgVec3{side * W * 0.38, yLow, z}
			upper[i] = mslgVec3{side * (W*0.38 + flare), yHigh, z}
		}
		mslgAddLoftedWall(bodyBk, lower, upper, wallThick, side)

		// Ornate gilded top rim molding following upper scrolled edge.
		mslgAddSweptTubeConst(trimBk, upper, wallThick*0.64, mslgClampInt(segs/2, 8, 14), true)

		// Decorative gilded side scrollwork curve along outer flank.
		scrollPts := make([]mslgVec3, 15)
		for i := range scrollPts {
			u := float64(i) / float64(len(scrollPts)-1)
			z := -L*0.34 + u*L*0.58
			y := deckY + (H-deckY)*(0.26+0.12*math.Sin(u*math.Pi*2.0+rng.Range(-0.12, 0.12)))
			x := side * (W*0.415 + wallThick*0.62)
			scrollPts[i] = mslgVec3{x, y, z}
		}
		mslgAddSweptTubeConst(trimBk, scrollPts, wallThick*0.30, 8, true)
	}

	// 5. Curved front prow dashboard & rear tailboard.
	prowBaseY := deckY + deckThick
	prowTopY := deckY + (H-deckY)*0.86
	prowPts := make([]mslgVec3, 9)
	for i := range prowPts {
		u := float64(i) / float64(len(prowPts)-1)
		y := prowBaseY + (prowTopY-prowBaseY)*u
		z := L*0.26 + L*0.10*math.Sin(u*math.Pi*0.75) + L*0.04*u
		prowPts[i] = mslgVec3{0, y, z}
	}
	mslgAddSweptRect(bodyBk, prowPts, W*0.42, wallThick*0.55, mslgVec3{0, 0, -1}, true)
	// Gold crest bar along front prow lip.
	topProw := prowPts[len(prowPts)-1]
	mslgAddCylinder(trimBk, mslgVec3{-W * 0.45, topProw.y, topProw.z}, mslgVec3{W * 0.45, topProw.y, topProw.z},
		wallThick*0.68, wallThick*0.68, mslgClampInt(segs/2, 8, 14), true, true)
	// Center front gold medallion on prow nose.
	midProw := prowPts[len(prowPts)/2]
	mslgAddCylinder(trimBk, mslgVec3{0, midProw.y, midProw.z + wallThick*0.4}, mslgVec3{0, midProw.y, midProw.z + wallThick*1.1},
		W*0.075, W*0.06, 12, true, true)

	// Rear curved tailboard panel.
	tailH := (H - deckY) * 0.44
	mslgAddBox(bodyBk, 0, deckY+deckThick+tailH*0.5, -L*0.45, W*0.80, tailH, wallThick)
	mslgAddCylinder(trimBk, mslgVec3{-W * 0.42, deckY + deckThick + tailH, -L * 0.45},
		mslgVec3{W * 0.42, deckY + deckThick + tailH, -L * 0.45}, wallThick*0.55, wallThick*0.55, 10, true, true)

	// 6. Plush velvet bench seat & high scrolled backrest.
	seatZ := -L * 0.08
	seatY := deckY + deckThick + H*0.13
	seatW := W * 0.72
	seatD := L * 0.24
	seatH := H * 0.14
	// Seat base box & velvet cushion.
	mslgAddBox(bodyBk, 0, deckY+deckThick+H*0.065, seatZ, seatW, H*0.13, seatD*0.92)
	mslgAddBox(seatBk, 0, seatY+seatH*0.45, seatZ+seatD*0.04, seatW*1.02, seatH*0.85, seatD)
	// Rounded front velvet bolster roll.
	mslgAddCylinder(seatBk, mslgVec3{-seatW * 0.51, seatY + seatH*0.45, seatZ + seatD*0.52},
		mslgVec3{seatW * 0.51, seatY + seatH*0.45, seatZ + seatD*0.52}, seatH*0.45, seatH*0.45, 12, true, true)
	// Angled velvet backrest cushion + wooden backing panel.
	backBotZ := seatZ - seatD*0.46
	backTopZ := backBotZ - L*0.07
	backTopY := deckY + (H-deckY)*0.76
	mslgAddOrientedBox(bodyBk, mslgVec3{0, seatY, backBotZ - 0.03}, mslgVec3{0, backTopY, backTopZ - 0.03}, seatW*1.04, wallThick)
	mslgAddOrientedBox(seatBk, mslgVec3{0, seatY + 0.02, backBotZ + 0.02}, mslgVec3{0, backTopY - 0.03, backTopZ + 0.02}, seatW*0.96, seatH*0.65)
	// Gold crest rail atop backrest.
	mslgAddCylinder(trimBk, mslgVec3{-seatW * 0.54, backTopY, backTopZ - 0.02},
		mslgVec3{seatW * 0.54, backTopY, backTopZ - 0.02}, wallThick*0.62, wallThick*0.62, 12, true, true)

	// 7. Rear gift-sack cargo bay with wrapped gift boxes.
	if cfg.cargo {
		sackX := -W*0.12 + rng.Range(-0.03, 0.03)
		sackZ := -L*0.32 + rng.Range(-0.02, 0.02)
		sackBaseY := deckY + deckThick
		sackH := (H - deckY) * 0.58
		sackR := W * 0.24
		sackProfile := [][2]float64{
			{sackR * 0.55, sackBaseY},
			{sackR * 1.00, sackBaseY + sackH*0.24},
			{sackR * 0.96, sackBaseY + sackH*0.56},
			{sackR * 0.58, sackBaseY + sackH*0.76},
			{sackR * 0.34, sackBaseY + sackH*0.84},
			{sackR * 0.56, sackBaseY + sackH*0.98},
			{sackR * 0.12, sackBaseY + sackH},
		}
		mslgAddLathe(cargoBk, sackX, sackZ, sackProfile, mslgClampInt(segs, 10, 24))
		// Gold tie cord around sack neck.
		mslgAddCylinder(trimBk, mslgVec3{sackX, sackBaseY + sackH*0.81, sackZ}, mslgVec3{sackX, sackBaseY + sackH*0.86, sackZ},
			sackR*0.38, sackR*0.38, 12, true, true)

		// Wrapped gift boxes with gold ribbon bands.
		gifts := []struct {
			cx, cy, cz, sx, sy, sz float64
			useBody                bool
		}{
			{W * 0.18, sackBaseY + H*0.11, -L * 0.31, W * 0.22, H * 0.22, L * 0.12, false},
			{W * 0.16, sackBaseY + H*0.28, -L*0.33 + rng.Range(-0.015, 0.015), W * 0.16, H * 0.13, L * 0.09, true},
			{W * 0.04, sackBaseY + H*0.09, -L * 0.40, W * 0.18, H * 0.18, L * 0.08, true},
		}
		for _, g := range gifts {
			bk := cargoBk
			if g.useBody {
				bk = bodyBk
			}
			mslgAddBox(bk, g.cx, g.cy, g.cz, g.sx, g.sy, g.sz)
			// Crossed gold ribbons.
			ribW := math.Max(0.016, g.sx*0.14)
			mslgAddBox(trimBk, g.cx, g.cy, g.cz, ribW, g.sy+0.008, g.sz+0.008)
			mslgAddBox(trimBk, g.cx, g.cy, g.cz, g.sx+0.008, g.sy+0.008, ribW)
			// Top bow knot.
			mslgAddBox(trimBk, g.cx, g.cy+g.sy*0.5+0.015, g.cz, ribW*2.2, 0.025, ribW*1.6)
		}
	}

	// 8. Twin brass carriage lanterns flanking the front dashboard.
	if cfg.lanterns {
		lanY := prowTopY - H*0.10
		lanZ := L * 0.27
		for _, side := range []float64{-1, 1} {
			mountX := side * (W*0.43 + wallThick*0.5)
			lanX := side * (W*0.50 + 0.03)
			mslgAddCarriageLantern(trimBk, lightBk, mslgVec3{mountX, lanY - 0.03, lanZ}, mslgVec3{lanX, lanY, lanZ + 0.03}, H*0.16, segs)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 2: Troika (Victorian Russian Royal Horse-Drawn Sleigh)
// ---------------------------------------------------------------------------

func mslgBuildTroika(b *mslgBuilder, cfg mslgNormalizedOpts, rng *mslgRNG) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments
	bodyBk := b.buckets[mslgMatBody]
	trimBk := b.buckets[mslgMatTrim]
	runBk := b.buckets[mslgMatRunner]
	seatBk := b.buckets[mslgMatSeat]
	cargoBk := b.buckets[mslgMatCargo]
	lightBk := b.buckets[mslgMatLight]

	runnerHalfX := W * 0.42
	deckY := H * 0.22
	bladeH := math.Max(0.030, H*0.022)
	bladeW := math.Max(0.038, W*0.030)

	// 1. Forged-steel runners with high Russian prow sweeps.
	for _, side := range []float64{-1, 1} {
		x := side * runnerHalfX
		pts := mslgBuildCurledRunnerPath(x, bladeH*0.5, -L*0.44, L*0.26, L*0.20, H*0.34, cfg.runnerCurl, segs)
		mslgAddSweptRect(runBk, pts, bladeW*0.5, bladeH*0.5, mslgVec3{0, 1, 0}, true)
	}

	// 2. Wrought-iron stanchions & knee braces.
	for _, z := range []float64{-L * 0.34, -L * 0.06, L * 0.18} {
		mslgAddCylinder(runBk, mslgVec3{-runnerHalfX, deckY - 0.02, z}, mslgVec3{runnerHalfX, deckY - 0.02, z},
			bladeH*0.45, bladeH*0.45, 8, true, true)
		for _, side := range []float64{-1, 1} {
			mslgAddOrientedBox(runBk, mslgVec3{side * runnerHalfX, bladeH, z}, mslgVec3{side * W * 0.37, deckY, z},
				bladeW*0.75, bladeW*0.75)
		}
	}

	// 3. Lower boat-hull sleigh body.
	wallThick := math.Max(0.036, W*0.028)
	mslgAddBox(bodyBk, 0, deckY+0.025, -L*0.08, W*0.76, 0.05, L*0.66)

	panelSamples := segs + 4
	for _, side := range []float64{-1, 1} {
		lower := make([]mslgVec3, panelSamples+1)
		upper := make([]mslgVec3, panelSamples+1)
		for i := 0; i <= panelSamples; i++ {
			t := float64(i) / float64(panelSamples)
			z := -L*0.40 + t*L*0.66
			var hFrac float64
			if t < 0.45 {
				hFrac = 0.56 - 0.12*mslgSmoothstep(t/0.45)
			} else {
				hFrac = 0.44 + 0.18*mslgSmoothstep((t-0.45)/0.55)
			}
			yLow := deckY + 0.03
			yHigh := deckY + (H-deckY)*hFrac
			lower[i] = mslgVec3{side * W * 0.38, yLow, z}
			upper[i] = mslgVec3{side * (W*0.42 + W*0.04*hFrac), yHigh, z}
		}
		mslgAddLoftedWall(bodyBk, lower, upper, wallThick, side)
		mslgAddSweptTubeConst(trimBk, upper, wallThick*0.58, 10, true)
	}

	// Front dashboard & brass grab rail.
	dashTopY := deckY + (H-deckY)*0.62
	mslgAddOrientedBox(bodyBk, mslgVec3{0, deckY + 0.04, L * 0.22}, mslgVec3{0, dashTopY, L * 0.27}, W*0.84, wallThick)
	mslgAddCylinder(trimBk, mslgVec3{-W * 0.44, dashTopY + 0.02, L * 0.27}, mslgVec3{W * 0.44, dashTopY + 0.02, L * 0.27},
		0.018, 0.018, 10, true, true)

	// 4. High curved Victorian back-hood arching over the royal seat.
	hoodRibCount := 5
	hoodArchSegs := mslgClampInt(segs, 10, 28)
	hoodBaseY := deckY + (H-deckY)*0.48
	hoodHalfW := W * 0.45
	hoodArchH := H - hoodBaseY - 0.02
	hoodSections := make([][]mslgVec3, hoodRibCount)
	for r := 0; r < hoodRibCount; r++ {
		u := float64(r) / float64(hoodRibCount-1) // 0 = rear wall, 1 = front visor lip
		zCenter := -L*0.38 + u*L*0.34
		archScale := 0.86 + 0.14*math.Sin(u*math.Pi*0.78)
		sec := make([]mslgVec3, hoodArchSegs+1)
		for j := 0; j <= hoodArchSegs; j++ {
			ang := math.Pi * float64(j) / float64(hoodArchSegs) // 0 (+X) -> pi (-X)
			x := math.Cos(ang) * hoodHalfW * (0.94 + 0.06*u)
			y := hoodBaseY + math.Sin(ang)*hoodArchH*archScale
			z := zCenter + math.Sin(ang)*L*0.05*u
			sec[j] = mslgVec3{x, y, z}
		}
		hoodSections[r] = sec
		// Brass hood rib hoop.
		mslgAddSweptTubeConst(trimBk, sec, 0.016, 8, false)
	}
	// Loft solid curved hood shell between consecutive ribs (outer & inner skin).
	for r := 0; r < hoodRibCount-1; r++ {
		mslgAddThickenedStrip(bodyBk, hoodSections[r], hoodSections[r+1], wallThick*0.72)
	}
	// Rear enclosed hood wall panel.
	mslgAddBox(bodyBk, 0, deckY+(H-deckY)*0.52, -L*0.39, W*0.80, (H-deckY)*0.82, wallThick)

	// 5. Quilted fur-lined seat & bolster trim.
	seatY := deckY + H*0.14
	seatZ := -L * 0.18
	mslgAddBox(bodyBk, 0, deckY+H*0.07, seatZ, W*0.74, H*0.14, L*0.26)
	mslgAddBox(seatBk, 0, seatY+H*0.06, seatZ+0.02, W*0.76, H*0.12, L*0.28)
	// Fur bolster roll along front seat edge & back cushion.
	mslgAddCylinder(seatBk, mslgVec3{-W * 0.39, seatY + H*0.06, seatZ + L*0.15},
		mslgVec3{W * 0.39, seatY + H*0.06, seatZ + L*0.15}, H*0.065, H*0.065, 12, true, true)
	mslgAddBox(seatBk, 0, seatY+H*0.24, -L*0.33, W*0.74, H*0.34, L*0.09)
	// Fur trim collar along front hood rim.
	mslgAddSweptTubeConst(seatBk, hoodSections[hoodRibCount-1], 0.032, 10, true)

	// 6. Arched wooden harness shafts + iconic Russian duga arch & hanging bell.
	shaftBaseZ := L * 0.24
	shaftTipZ := L*0.50 + rng.Range(-0.02, 0.02)
	shaftY := deckY + H*0.18
	for _, side := range []float64{-1, 1} {
		shaftPts := []mslgVec3{
			{side * W * 0.36, deckY + 0.06, shaftBaseZ - 0.06},
			{side * W * 0.33, shaftY - 0.02, shaftBaseZ + (shaftTipZ-shaftBaseZ)*0.35},
			{side * W * 0.29, shaftY + 0.03, shaftBaseZ + (shaftTipZ-shaftBaseZ)*0.72},
			{side * W * 0.26, shaftY + 0.04, shaftTipZ},
		}
		mslgAddSweptTubeConst(bodyBk, shaftPts, 0.024, 10, true)
		// Brass shaft tip ferrule.
		mslgAddCylinder(trimBk, shaftPts[2], shaftPts[3], 0.026, 0.022, 10, true, true)
	}
	// High arched duga harness bow spanning between the two shafts.
	dugaSegs := mslgClampInt(segs, 10, 24)
	dugaPts := make([]mslgVec3, dugaSegs+1)
	dugaZ := shaftBaseZ + (shaftTipZ-shaftBaseZ)*0.78
	for i := 0; i <= dugaSegs; i++ {
		ang := math.Pi * float64(i) / float64(dugaSegs)
		x := math.Cos(ang) * W * 0.28
		y := shaftY + 0.03 + math.Sin(ang)*H*0.44
		dugaPts[i] = mslgVec3{x, y, dugaZ}
	}
	mslgAddSweptTubeConst(bodyBk, dugaPts, 0.024, 10, true)
	mslgAddSweptTubeConst(trimBk, dugaPts, 0.012, 8, false)
	// Hanging brass troika bell at duga apex.
	apex := dugaPts[dugaSegs/2]
	bellProf := [][2]float64{
		{0.008, apex.y - 0.01},
		{0.018, apex.y - 0.04},
		{0.038, apex.y - 0.09},
		{0.046, apex.y - 0.11},
		{0.012, apex.y - 0.11},
	}
	mslgAddLathe(trimBk, apex.x, apex.z, bellProf, 12)

	// 7. Rear luggage rack & travel trunk.
	if cfg.cargo {
		rackZ := -L * 0.46
		mslgAddBox(runBk, 0, deckY+0.03, rackZ, W*0.64, 0.03, L*0.14)
		trunkH := H * 0.24
		trunkW := W * 0.56
		trunkD := L * 0.13
		mslgAddBox(cargoBk, 0, deckY+0.045+trunkH*0.5, rackZ, trunkW, trunkH, trunkD)
		// Brass trunk straps & clasp.
		for _, sx := range []float64{-trunkW * 0.30, trunkW * 0.30} {
			mslgAddBox(trimBk, sx, deckY+0.045+trunkH*0.5, rackZ, 0.024, trunkH+0.012, trunkD+0.012)
		}
		mslgAddBox(trimBk, 0, deckY+0.045+trunkH*0.62, rackZ-trunkD*0.52, 0.05, 0.05, 0.02)
	}

	// 8. Victorian carriage lanterns mounted on hood cheeks.
	if cfg.lanterns {
		lanY := hoodBaseY + hoodArchH*0.38
		lanZ := -L * 0.05
		for _, side := range []float64{-1, 1} {
			mslgAddCarriageLantern(trimBk, lightBk,
				mslgVec3{side * (hoodHalfW + 0.01), lanY - 0.02, lanZ},
				mslgVec3{side * (hoodHalfW + 0.09), lanY + 0.01, lanZ + 0.03},
				H*0.14, segs)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 3: Dogsled (Arctic Bentwood Lashed Musher's Dog-Sled)
// ---------------------------------------------------------------------------

func mslgBuildDogsled(b *mslgBuilder, cfg mslgNormalizedOpts, rng *mslgRNG) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments
	bodyBk := b.buckets[mslgMatBody]
	trimBk := b.buckets[mslgMatTrim]
	runBk := b.buckets[mslgMatRunner]
	seatBk := b.buckets[mslgMatSeat]
	cargoBk := b.buckets[mslgMatCargo]
	lightBk := b.buckets[mslgMatLight]

	skiHalfX := W * 0.42
	skiH := math.Max(0.022, H*0.024)
	skiW := math.Max(0.052, W*0.085)
	bedY := H * 0.22

	// 1. Long curved wooden skis extending into rear musher standing runners.
	for _, side := range []float64{-1, 1} {
		x := side * skiHalfX
		pts := mslgBuildCurledRunnerPath(x, skiH*0.5, -L*0.50, L*0.30, L*0.20, H*0.26, cfg.runnerCurl*0.75, segs)
		mslgAddSweptRect(runBk, pts, skiW*0.5, skiH*0.5, mslgVec3{0, 1, 0}, true)
		// Standing foot grip pads on rear ski tails.
		mslgAddBox(seatBk, x, skiH+0.008, -L*0.42, skiW*0.92, 0.014, L*0.14)
	}

	// 2. Bentwood stanchions, cross-bars, and rawhide lashings.
	stanchionCount := 5
	basketRearZ := -L * 0.30
	basketFrontZ := L * 0.28
	railTopY := H * 0.56
	for i := 0; i < stanchionCount; i++ {
		t := float64(i) / float64(stanchionCount-1)
		z := basketRearZ + t*(basketFrontZ-basketRearZ)
		// Transverse bed cross-bar.
		mslgAddBox(bodyBk, 0, bedY, z, W*0.86, 0.024, 0.032)
		for _, side := range []float64{-1, 1} {
			xBot := side * skiHalfX
			xTop := side * (W * 0.46)
			// Vertical bentwood stanchion from ski to upper basket rail.
			mslgAddCylinder(bodyBk, mslgVec3{xBot, skiH, z}, mslgVec3{xTop, railTopY, z}, 0.014, 0.013, 8, true, true)
			// Rawhide lashing wraps at ski joint, bed joint, and top rail joint.
			for _, ly := range []float64{skiH + 0.025, bedY, railTopY - 0.015} {
				frac := (ly - skiH) / math.Max(0.01, railTopY-skiH)
				lx := xBot + (xTop-xBot)*frac
				mslgAddCylinder(trimBk, mslgVec3{lx, ly - 0.018, z}, mslgVec3{lx, ly + 0.018, z}, 0.020, 0.020, 8, true, true)
			}
		}
	}

	// 3. Slatted wooden cargo bed floor.
	slatCount := 5
	for i := 0; i < slatCount; i++ {
		u := float64(i)/float64(slatCount-1) - 0.5
		x := u * W * 0.72
		mslgAddBox(bodyBk, x, bedY+0.018, (basketRearZ+basketFrontZ)*0.5, W*0.095, 0.014, basketFrontZ-basketRearZ+0.04)
	}

	// 4. Upper & mid bentwood side rails + front brush bow.
	for _, side := range []float64{-1, 1} {
		// Upper side rail curving down smoothly to front ski tip.
		railPts := []mslgVec3{
			{side * W * 0.46, railTopY, basketRearZ},
			{side * W * 0.46, railTopY, basketFrontZ},
			{side * W * 0.44, bedY + (railTopY-bedY)*0.55, L * 0.36},
			{side * skiHalfX, skiH + H*0.18*math.Max(0.3, cfg.runnerCurl), L * 0.44},
		}
		mslgAddSweptTubeConst(bodyBk, railPts, 0.015, 8, true)
		// Mid side slat rail.
		midY := (bedY + railTopY) * 0.52
		mslgAddCylinder(bodyBk, mslgVec3{side * W * 0.44, midY, basketRearZ}, mslgVec3{side * W * 0.44, midY, basketFrontZ},
			0.011, 0.011, 8, true, true)
	}
	// Front curved brush bow hoop.
	bowSegs := mslgClampInt(segs, 10, 24)
	bowPts := make([]mslgVec3, bowSegs+1)
	for i := 0; i <= bowSegs; i++ {
		ang := math.Pi * float64(i) / float64(bowSegs)
		x := math.Cos(ang) * W * 0.44
		z := basketFrontZ + math.Sin(ang)*L*0.20
		y := bedY + (railTopY-bedY)*0.52 + math.Sin(ang)*H*0.06
		bowPts[i] = mslgVec3{x, y, z}
	}
	mslgAddSweptTubeConst(bodyBk, bowPts, 0.016, 8, true)
	// Front lashing bridle ring.
	mslgAddCylinder(trimBk, mslgVec3{0, bowPts[bowSegs/2].y, bowPts[bowSegs/2].z},
		mslgVec3{0, bowPts[bowSegs/2].y, bowPts[bowSegs/2].z + 0.045}, 0.024, 0.024, 10, true, true)

	// 5. Upright rear musher handlebar bow & rear snow-brake claw.
	handleZ := basketRearZ - L*0.06
	handleTopY := H - 0.02
	handlePts := make([]mslgVec3, bowSegs+1)
	for i := 0; i <= bowSegs; i++ {
		t := float64(i) / float64(bowSegs)
		var x, y, z float64
		switch {
		case t < 0.30:
			u := t / 0.30
			x = W * 0.45
			y = skiH + (handleTopY-skiH-W*0.22)*u
			z = basketRearZ - L*0.06*u
		case t <= 0.70:
			ang := math.Pi * (t - 0.30) / 0.40
			x = math.Cos(ang) * W * 0.45
			y = (handleTopY - W*0.22) + math.Sin(ang)*W*0.22
			z = handleZ
		default:
			u := (t - 0.70) / 0.30
			x = -W * 0.45
			y = (handleTopY-W*0.22)*(1.0-u) + skiH*u
			z = handleZ + L*0.06*u
		}
		handlePts[i] = mslgVec3{x, y, z}
	}
	mslgAddSweptTubeConst(bodyBk, handlePts, 0.017, 10, true)
	// Padded leather/canvas grip wrap along top handlebar.
	mslgAddCylinder(seatBk, mslgVec3{-W * 0.28, handleTopY, handleZ}, mslgVec3{W * 0.28, handleTopY, handleZ},
		0.023, 0.023, 10, true, true)
	// Diagonal rear brace struts + snow brake bar.
	for _, side := range []float64{-1, 1} {
		mslgAddCylinder(bodyBk, mslgVec3{side * W * 0.45, railTopY, basketRearZ + L*0.10},
			mslgVec3{side * W * 0.45, handleTopY - W*0.18, handleZ}, 0.013, 0.013, 8, true, true)
	}
	mslgAddBox(runBk, 0, bedY*0.65, basketRearZ-L*0.08, W*0.58, 0.024, 0.04)

	// 6. Canvas supply bag & expedition pack lashed inside basket.
	if cfg.cargo {
		bagLen := (basketFrontZ - basketRearZ) * 0.84
		bagW := W * 0.72
		bagH := (railTopY - bedY) * 0.92
		bagZ := (basketRearZ+basketFrontZ)*0.5 + rng.Range(-0.02, 0.02)
		mslgAddBox(cargoBk, 0, bedY+0.025+bagH*0.5, bagZ, bagW, bagH, bagLen)
		// Rounded canvas top roll.
		mslgAddCylinder(cargoBk, mslgVec3{0, bedY + 0.025 + bagH, bagZ - bagLen*0.44},
			mslgVec3{0, bedY + 0.025 + bagH, bagZ + bagLen*0.44}, bagW*0.36, bagW*0.32, 12, true, true)
		// Crossed lashing straps over supply bag.
		for _, frac := range []float64{-0.30, 0.0, 0.30} {
			sz := bagZ + frac*bagLen
			mslgAddBox(trimBk, 0, bedY+0.025+bagH*0.65, sz, bagW+0.024, bagH*0.92, 0.024)
		}
	}

	// 7. Compact Arctic trail lanterns on front corner posts.
	if cfg.lanterns {
		for _, side := range []float64{-1, 1} {
			mslgAddCarriageLantern(trimBk, lightBk,
				mslgVec3{side * W * 0.46, railTopY, basketFrontZ},
				mslgVec3{side * (W*0.46 + 0.06), railTopY + 0.06, basketFrontZ + 0.04},
				H*0.13, segs)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 4: Bobsled (Aerodynamic Olympic 4-Man Racing Bobsled)
// ---------------------------------------------------------------------------

func mslgBuildBobsled(b *mslgBuilder, cfg mslgNormalizedOpts, rng *mslgRNG) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments
	bodyBk := b.buckets[mslgMatBody]
	trimBk := b.buckets[mslgMatTrim]
	runBk := b.buckets[mslgMatRunner]
	seatBk := b.buckets[mslgMatSeat]
	cargoBk := b.buckets[mslgMatCargo]
	lightBk := b.buckets[mslgMatLight]

	runnerHalfX := W * 0.40
	bladeH := math.Max(0.026, H*0.042)
	bladeW := math.Max(0.016, W*0.022)
	hullBaseY := H * 0.22

	// 1. Twin front articulated steel runners + twin rear fixed steel runners.
	frontRunZ0, frontRunZ1 := L*0.16, L*0.38
	rearRunZ0, rearRunZ1 := -L*0.40, -L*0.16
	for _, side := range []float64{-1, 1} {
		x := side * runnerHalfX
		// Front articulated racing blades with slight curl.
		fPts := mslgBuildCurledRunnerPath(x, bladeH*0.5, frontRunZ0, frontRunZ1, L*0.07, H*0.12, cfg.runnerCurl*0.45, mslgClampInt(segs/2, 8, 16))
		mslgAddSweptRect(runBk, fPts, bladeW*0.5, bladeH*0.5, mslgVec3{0, 1, 0}, true)
		// Rear fixed racing blades.
		rPts := []mslgVec3{
			{x, bladeH * 0.5, rearRunZ0},
			{x, bladeH * 0.5, rearRunZ1},
			{x, bladeH*0.5 + H*0.04*math.Max(0.2, cfg.runnerCurl), rearRunZ1 + L*0.03},
		}
		mslgAddSweptRect(runBk, rPts, bladeW*0.5, bladeH*0.5, mslgVec3{0, 1, 0}, true)
		// Aerodynamic suspension struts connecting runners to hull.
		mslgAddOrientedBox(runBk, mslgVec3{x, bladeH, (frontRunZ0 + frontRunZ1) * 0.5}, mslgVec3{x * 0.78, hullBaseY + 0.04, (frontRunZ0 + frontRunZ1) * 0.5}, 0.032, 0.045)
		mslgAddOrientedBox(runBk, mslgVec3{x, bladeH, (rearRunZ0 + rearRunZ1) * 0.5}, mslgVec3{x * 0.80, hullBaseY + 0.04, (rearRunZ0 + rearRunZ1) * 0.5}, 0.036, 0.055)
	}
	// Front articulated steering axle & rear axle bar.
	mslgAddCylinder(runBk, mslgVec3{-runnerHalfX, hullBaseY * 0.62, (frontRunZ0 + frontRunZ1) * 0.5},
		mslgVec3{runnerHalfX, hullBaseY * 0.62, (frontRunZ0 + frontRunZ1) * 0.5}, 0.022, 0.022, 10, true, true)
	mslgAddCylinder(runBk, mslgVec3{-runnerHalfX, hullBaseY * 0.62, (rearRunZ0 + rearRunZ1) * 0.5},
		mslgVec3{runnerHalfX, hullBaseY * 0.62, (rearRunZ0 + rearRunZ1) * 0.5}, 0.024, 0.024, 10, true, true)

	// 2. Aerodynamic lofted nose cowl (bullet nose from +0.20*L to +0.50*L).
	ringSegs := mslgClampInt(segs, 12, 32)
	noseStations := 8
	noseSections := make([][]mslgVec3, noseStations)
	for s := 0; s < noseStations; s++ {
		u := float64(s) / float64(noseStations-1) // 0 = cockpit front, 1 = nose tip
		z := L*0.18 + u*L*0.32
		rx := W * 0.48 * math.Pow(1.0-u*0.92, 0.55)
		ry := (H - hullBaseY) * 0.50 * math.Pow(1.0-u*0.90, 0.62)
		cy := hullBaseY + ry*0.95 + (1.0-u)*H*0.04
		sec := make([]mslgVec3, ringSegs)
		for j := 0; j < ringSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(ringSegs)
			x := math.Cos(ang) * rx
			y := cy + math.Sin(ang)*ry
			if y < hullBaseY {
				y = hullBaseY + (y-hullBaseY)*0.25
			}
			sec[j] = mslgVec3{x, y, z}
		}
		noseSections[s] = sec
	}
	mslgAddLoftedHull(bodyBk, noseSections, true, true)

	// 3. Aerodynamic rear tail cone & cowling (-0.50*L to -0.32*L).
	tailStations := 6
	tailSections := make([][]mslgVec3, tailStations)
	for s := 0; s < tailStations; s++ {
		u := float64(s) / float64(tailStations-1) // 0 = tail tip (-0.50*L), 1 = rear cockpit (-0.32*L)
		z := -L*0.50 + u*L*0.18
		rx := W * 0.46 * (0.28 + 0.72*math.Pow(u, 0.55))
		ry := (H - hullBaseY) * 0.48 * (0.34 + 0.66*math.Pow(u, 0.60))
		cy := hullBaseY + ry*0.95 + H*0.05
		sec := make([]mslgVec3, ringSegs)
		for j := 0; j < ringSegs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(ringSegs)
			x := math.Cos(ang) * rx
			y := cy + math.Sin(ang)*ry
			if y < hullBaseY {
				y = hullBaseY
			}
			sec[j] = mslgVec3{x, y, z}
		}
		tailSections[s] = sec
	}
	mslgAddLoftedHull(bodyBk, tailSections, true, true)

	// 4. Recessed 4-man cockpit tub (floor + sleek side fairings + racing stripe trim).
	cockpitZ0, cockpitZ1 := -L*0.33, L*0.20
	cockpitLen := cockpitZ1 - cockpitZ0
	mslgAddBox(bodyBk, 0, hullBaseY+0.025, (cockpitZ0+cockpitZ1)*0.5, W*0.86, 0.05, cockpitLen)

	wallThick := math.Max(0.032, W*0.042)
	sideSamples := segs
	for _, side := range []float64{-1, 1} {
		lower := make([]mslgVec3, sideSamples+1)
		upper := make([]mslgVec3, sideSamples+1)
		for i := 0; i <= sideSamples; i++ {
			t := float64(i) / float64(sideSamples)
			z := cockpitZ0 + t*cockpitLen
			// Subtle aerodynamic wave along cockpit coaming.
			yHigh := H * (0.90 + 0.08*math.Sin(t*math.Pi))
			lower[i] = mslgVec3{side * W * 0.44, hullBaseY + 0.02, z}
			upper[i] = mslgVec3{side * W * 0.47, yHigh, z}
		}
		mslgAddLoftedWall(bodyBk, lower, upper, wallThick, side)
		// Racing silver coaming rim trim.
		mslgAddSweptTubeConst(trimBk, upper, wallThick*0.42, 8, true)
		// Side racing stripe along outer hull.
		stripeY := hullBaseY + (H-hullBaseY)*0.48
		mslgAddBox(trimBk, side*(W*0.47+wallThick*0.52), stripeY, (cockpitZ0+cockpitZ1)*0.5, 0.012, H*0.09, cockpitLen*0.92)
		// Four foldable push-bar handles along each side.
		for k := 0; k < 4; k++ {
			pz := cockpitZ0 + cockpitLen*(0.14+float64(k)*0.24) + rng.Range(-0.008, 0.008)
			py := H * 0.78
			mslgAddCylinder(trimBk, mslgVec3{side * (W*0.47 + wallThick*0.5), py, pz},
				mslgVec3{side * (W*0.47 + wallThick*0.5 + 0.055), py, pz - 0.03}, 0.011, 0.011, 8, true, true)
		}
	}

	// 5. Four tandem racing bucket seats & pilot steering D-rings.
	for k := 0; k < 4; k++ {
		sz := cockpitZ0 + cockpitLen*(0.14+float64(k)*0.23)
		mslgAddBox(seatBk, 0, hullBaseY+0.085, sz, W*0.64, 0.07, cockpitLen*0.16)
		mslgAddOrientedBox(seatBk, mslgVec3{0, hullBaseY + 0.09, sz - cockpitLen*0.07},
			mslgVec3{0, H * 0.76, sz - cockpitLen*0.10}, W*0.60, 0.05)
	}
	// Front pilot steering rings.
	for _, side := range []float64{-1, 1} {
		mslgAddCylinder(trimBk, mslgVec3{side * W * 0.16, H * 0.62, cockpitZ1 - 0.06},
			mslgVec3{side * W * 0.16, H * 0.62, cockpitZ1 + 0.02}, 0.032, 0.032, 10, true, true)
	}

	// 6. Optional aerodynamic rear ballast / equipment pack.
	if cfg.cargo {
		mslgAddBox(cargoBk, 0, H*0.68, -L*0.36, W*0.52, H*0.24, L*0.11)
		mslgAddBox(trimBk, 0, H*0.81, -L*0.36, W*0.56, 0.02, L*0.04)
	}

	// 7. Sleek aerodynamic nose & tail LED marker lights.
	if cfg.lanterns {
		for _, side := range []float64{-1, 1} {
			mslgAddBox(lightBk, side*W*0.20, hullBaseY+(H-hullBaseY)*0.56, L*0.41, W*0.12, H*0.07, 0.04)
			mslgAddBox(lightBk, side*W*0.18, hullBaseY+(H-hullBaseY)*0.64, -L*0.48, W*0.11, H*0.06, 0.03)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 5: IceQueen (Fantasy Crystal-and-Silver Royal Winter Sleigh)
// ---------------------------------------------------------------------------

func mslgBuildIceQueen(b *mslgBuilder, cfg mslgNormalizedOpts, rng *mslgRNG) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments
	bodyBk := b.buckets[mslgMatBody]
	trimBk := b.buckets[mslgMatTrim]
	runBk := b.buckets[mslgMatRunner]
	seatBk := b.buckets[mslgMatSeat]
	cargoBk := b.buckets[mslgMatCargo]
	lightBk := b.buckets[mslgMatLight]

	runnerHalfX := W * 0.42
	deckY := H * 0.22
	bladeH := math.Max(0.026, H*0.020)
	bladeW := math.Max(0.030, W*0.026)

	// 1. Sweeping silver filigree runners with tall dramatic crystal prow curls.
	for _, side := range []float64{-1, 1} {
		x := side * runnerHalfX
		pts := mslgBuildCurledRunnerPath(x, bladeH*0.5, -L*0.46, L*0.28, L*0.24, H*0.42, cfg.runnerCurl*1.12, segs)
		mslgAddSweptRect(runBk, pts, bladeW*0.5, bladeH*0.5, mslgVec3{0, 1, 0}, true)
		// Twin silver filigree arc braces along runner waist.
		for _, z := range []float64{-L * 0.32, -L * 0.02, L * 0.22} {
			stPts := []mslgVec3{
				{x, bladeH, z},
				{x - side*W*0.05, bladeH + (deckY-bladeH)*0.45, z + L*0.04},
				{side * W * 0.36, deckY, z},
			}
			mslgAddSweptTubeConst(runBk, stPts, bladeH*0.40, 8, true)
		}
	}
	for _, z := range []float64{-L * 0.32, -L * 0.02, L * 0.22} {
		mslgAddCylinder(runBk, mslgVec3{-runnerHalfX, deckY - 0.02, z}, mslgVec3{runnerHalfX, deckY - 0.02, z},
			bladeH*0.38, bladeH*0.38, 8, true, true)
	}

	// 2. Sculpted translucent-blue crystal hull & flared wing sides.
	wallThick := math.Max(0.038, W*0.030)
	mslgAddBox(bodyBk, 0, deckY+0.028, -L*0.06, W*0.74, 0.055, L*0.74)

	panelSamples := segs + 6
	for _, side := range []float64{-1, 1} {
		lower := make([]mslgVec3, panelSamples+1)
		upper := make([]mslgVec3, panelSamples+1)
		for i := 0; i <= panelSamples; i++ {
			t := float64(i) / float64(panelSamples)
			z := -L*0.44 + t*L*0.80
			var hFrac float64
			switch {
			case t < 0.35:
				u := t / 0.35
				hFrac = 0.32 + 0.34*mslgSmoothstep(u)
			case t < 0.68:
				u := (t - 0.35) / 0.33
				hFrac = 0.66 - 0.26*math.Sin(u*math.Pi)
			default:
				u := (t - 0.68) / 0.32
				hFrac = 0.42 + 0.36*mslgSmoothstep(u)
			}
			yLow := deckY + 0.03
			if t > 0.74 {
				u := (t - 0.74) / 0.26
				yLow += H * 0.14 * u * u
			}
			yHigh := deckY + (H-deckY)*hFrac
			flare := W * (0.06 + 0.08*hFrac)
			lower[i] = mslgVec3{side * W * 0.35, yLow, z}
			upper[i] = mslgVec3{side * (W*0.35 + flare), yHigh, z}
		}
		mslgAddLoftedWall(bodyBk, lower, upper, wallThick, side)
		// Sculpted frost-silver filigree rim along wing edge.
		mslgAddSweptTubeConst(trimBk, upper, wallThick*0.52, 10, true)

		// Glowing cyan rune plaques embedded along both outer hull flanks.
		for k := 0; k < 4; k++ {
			rz := -L*0.26 + float64(k)*L*0.18
			ry := deckY + (H-deckY)*(0.24+0.04*math.Sin(float64(k)*1.3+rng.Range(-0.2, 0.2)))
			rx := side * (W*0.415 + wallThick*0.55)
			// Vertical diamond-shaped glowing rune bar + flanking cross-ticks.
			mslgAddBox(lightBk, rx, ry, rz, 0.016, H*0.085, 0.026)
			mslgAddBox(lightBk, rx, ry+H*0.02, rz+0.025, 0.014, 0.018, 0.045)
			mslgAddBox(lightBk, rx, ry-H*0.02, rz-0.025, 0.014, 0.018, 0.045)
		}
	}

	// Pointed sculpted ice prow & glowing cyan crest crystal.
	prowBaseY := deckY + 0.06
	prowTopY := deckY + (H-deckY)*0.76
	mslgAddOrientedBox(bodyBk, mslgVec3{0, prowBaseY, L * 0.28}, mslgVec3{0, prowTopY, L * 0.40}, W*0.76, wallThick*1.1)
	mslgAddCrystalSpire(bodyBk, mslgVec3{0, prowTopY - 0.04, L * 0.38}, mslgVec3{0, 0.55, 0.84}, H*0.24, W*0.08, 6)
	mslgAddCrystalSpire(lightBk, mslgVec3{0, prowTopY - 0.02, L * 0.41}, mslgVec3{0, 0.42, 0.90}, H*0.14, W*0.036, 6)

	// 3. Dramatic frost-spire crystal backrest crown.
	spireBaseZ := -L * 0.20
	spireBaseY := deckY + H*0.22
	spireCount := 7
	for i := 0; i < spireCount; i++ {
		u := float64(i)/float64(spireCount-1)*2.0 - 1.0 // -1 .. +1
		dist := math.Abs(u)
		spireLen := (H - spireBaseY) * (1.02 - 0.42*dist) * rng.Range(0.96, 1.04)
		spireRad := W * (0.075 - 0.028*dist)
		base := mslgVec3{u * W * 0.36, spireBaseY - dist*H*0.06, spireBaseZ - dist*L*0.04}
		dir := mslgVec3{u * 0.32, 0.94, -0.16}
		mslgAddCrystalSpire(bodyBk, base, dir, spireLen, spireRad, 6)
		// Inner glowing cyan core crystal at base of central spires.
		if dist < 0.6 {
			mslgAddCrystalSpire(lightBk, mslgVec3{base.x, base.y + 0.04, base.z + 0.035}, dir, spireLen*0.42, spireRad*0.44, 6)
		}
	}
	// Silver filigree arch framing the backrest base.
	archSegs := mslgClampInt(segs, 10, 24)
	archPts := make([]mslgVec3, archSegs+1)
	for i := 0; i <= archSegs; i++ {
		ang := math.Pi * float64(i) / float64(archSegs)
		archPts[i] = mslgVec3{
			math.Cos(ang) * W * 0.40,
			spireBaseY + math.Sin(ang)*(H-spireBaseY)*0.56,
			spireBaseZ - 0.02,
		}
	}
	mslgAddSweptTubeConst(trimBk, archPts, 0.018, 8, true)

	// 4. Royal frost-velvet throne seat.
	seatZ := -L * 0.06
	seatY := deckY + H*0.14
	mslgAddBox(bodyBk, 0, deckY+H*0.07, seatZ, W*0.68, H*0.14, L*0.24)
	mslgAddBox(seatBk, 0, seatY+H*0.06, seatZ+0.02, W*0.70, H*0.12, L*0.26)
	mslgAddCylinder(seatBk, mslgVec3{-W * 0.35, seatY + H*0.06, seatZ + L*0.14},
		mslgVec3{W * 0.35, seatY + H*0.06, seatZ + L*0.14}, H*0.06, H*0.06, 12, true, true)
	mslgAddBox(seatBk, 0, seatY+H*0.20, spireBaseZ+0.05, W*0.64, H*0.30, L*0.07)

	// 5. Rear crystal reliquary chest & frost-orb cluster.
	if cfg.cargo {
		cz := -L * 0.35
		cy := deckY + 0.055
		mslgAddBox(cargoBk, 0, cy+H*0.10, cz, W*0.44, H*0.20, L*0.14)
		mslgAddBox(trimBk, 0, cy+H*0.10, cz, W*0.46, 0.025, L*0.15)
		// Glowing frost crystal cluster atop chest.
		mslgAddCrystalSpire(lightBk, mslgVec3{0, cy + H*0.20, cz}, mslgVec3{0.08, 0.98, -0.05}, H*0.16, W*0.045, 6)
		mslgAddCrystalSpire(bodyBk, mslgVec3{-W * 0.08, cy + H*0.19, cz + 0.02}, mslgVec3{-0.35, 0.92, 0.12}, H*0.13, W*0.036, 6)
	}

	// 6. Floating frost crystal lanterns flanking the prow.
	if cfg.lanterns {
		for _, side := range []float64{-1, 1} {
			mount := mslgVec3{side * W * 0.42, prowTopY - H*0.12, L * 0.24}
			tip := mslgVec3{side * (W*0.50 + 0.05), prowTopY + H*0.02, L * 0.30}
			mslgAddSweptTubeConst(trimBk, []mslgVec3{mount, {tip.x, mount.y + 0.04, tip.z - 0.02}, tip}, 0.014, 8, true)
			// Double-ended glowing crystal diamond lantern.
			mslgAddCrystalSpire(lightBk, tip, mslgVec3{0, 1, 0}, H*0.09, W*0.042, 6)
			mslgAddCrystalSpire(lightBk, tip, mslgVec3{0, -1, 0}, H*0.10, W*0.042, 6)
			mslgAddCylinder(trimBk, mslgVec3{tip.x, tip.y - 0.012, tip.z}, mslgVec3{tip.x, tip.y + 0.012, tip.z}, W*0.048, W*0.048, 6, true, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Shared sleigh sub-component helpers
// ---------------------------------------------------------------------------

// mslgBuildCurledRunnerPath generates a 3D polyline along X=x from zRear to zFrontFlat
// on the ground (y=baseY), then sweeps upward and curls backward according to curl.
func mslgBuildCurledRunnerPath(x, baseY, zRear, zFrontFlat, sweepLen, sweepH, curl float64, segs int) []mslgVec3 {
	flatSteps := 4
	curveSteps := mslgClampInt(segs, 8, 32)
	pts := make([]mslgVec3, 0, flatSteps+curveSteps+1)
	for i := 0; i < flatSteps; i++ {
		t := float64(i) / float64(flatSteps)
		z := zRear + t*(zFrontFlat-zRear)
		pts = append(pts, mslgVec3{x, baseY, z})
	}
	if curl <= 1e-4 {
		// Flat runner with only a tiny snow-tip bevel.
		pts = append(pts, mslgVec3{x, baseY, zFrontFlat + sweepLen*0.35})
		pts = append(pts, mslgVec3{x, baseY + sweepH*0.10, zFrontFlat + sweepLen*0.55})
		return pts
	}
	// Smooth upward arc transitioning into a decorative spiral scroll curl.
	maxAngle := math.Pi * (0.45 + 0.92*curl) // up to ~1.83*pi spiral
	rBase := math.Max(0.06, sweepH*(0.42+0.12*curl))
	centerZ := zFrontFlat
	centerY := baseY + rBase
	for i := 0; i <= curveSteps; i++ {
		u := float64(i) / float64(curveSteps)
		ang := -math.Pi*0.5 + u*maxAngle
		// Spiral inward gently on the upper half of the curl.
		shrink := 1.0 - 0.34*math.Pow(u, 1.4)*math.Min(1.0, curl)
		rz := rBase * (sweepLen / math.Max(0.08, rBase)) * 0.62 * shrink
		if u > 0.45 {
			rz = rBase * shrink
		}
		ry := rBase * shrink
		z := centerZ + math.Cos(ang)*rz
		y := centerY + math.Sin(ang)*ry
		if y < baseY {
			y = baseY
		}
		pts = append(pts, mslgVec3{x, y, z})
	}
	return pts
}

func mslgAddCarriageLantern(trimBk, lightBk *mslgBucket, mount, center mslgVec3, size float64, segs int) {
	// Curved brass mounting bracket.
	mid := mslgVec3{(mount.x + center.x) * 0.5, mount.y - size*0.22, (mount.z + center.z) * 0.5}
	mslgAddSweptTubeConst(trimBk, []mslgVec3{mount, mid, {center.x, center.y - size*0.42, center.z}}, size*0.075, 8, true)

	hexSegs := 6
	if segs >= 24 {
		hexSegs = 8
	}
	rGlass := size * 0.28
	hGlass := size * 0.52

	// Brass base cup & finial drop.
	baseProf := [][2]float64{
		{0.004, center.y - hGlass*0.5 - size*0.24},
		{rGlass * 0.42, center.y - hGlass*0.5 - size*0.14},
		{rGlass * 1.15, center.y - hGlass*0.5},
		{rGlass * 1.15, center.y - hGlass*0.5 + size*0.06},
	}
	mslgAddLathe(trimBk, center.x, center.z, baseProf, hexSegs)

	// Glowing emissive lantern glass core.
	mslgAddCylinder(lightBk,
		mslgVec3{center.x, center.y - hGlass*0.45, center.z},
		mslgVec3{center.x, center.y + hGlass*0.45, center.z},
		rGlass*0.86, rGlass*0.98, hexSegs, true, true)

	// Corner brass cage ribs around the glass.
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * math.Pi * 0.5
		dx := math.Cos(ang) * rGlass * 1.04
		dz := math.Sin(ang) * rGlass * 1.04
		mslgAddCylinder(trimBk,
			mslgVec3{center.x + dx, center.y - hGlass*0.5, center.z + dz},
			mslgVec3{center.x + dx, center.y + hGlass*0.5, center.z + dz},
			size*0.032, size*0.032, 6, true, true)
	}

	// Stepped brass pagoda cap & top finial.
	capProf := [][2]float64{
		{rGlass * 1.24, center.y + hGlass*0.48},
		{rGlass * 0.90, center.y + hGlass*0.5 + size*0.14},
		{rGlass * 0.48, center.y + hGlass*0.5 + size*0.24},
		{rGlass * 0.22, center.y + hGlass*0.5 + size*0.30},
		{0.004, center.y + hGlass*0.5 + size*0.38},
	}
	mslgAddLathe(trimBk, center.x, center.z, capProf, hexSegs)
}

// ---------------------------------------------------------------------------
// Geometry primitives (outward normals, clean UVs, deterministic)
// ---------------------------------------------------------------------------

type mslgVec3 struct{ x, y, z float64 }

func (v mslgVec3) Add(o mslgVec3) mslgVec3 { return mslgVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mslgVec3) Sub(o mslgVec3) mslgVec3 { return mslgVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mslgVec3) Scale(s float64) mslgVec3 { return mslgVec3{v.x * s, v.y * s, v.z * s} }

func (v mslgVec3) Dot(o mslgVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mslgVec3) Len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mslgVec3) Cross(o mslgVec3) mslgVec3 {
	return mslgVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mslgVec3) Norm() mslgVec3 {
	l := v.Len()
	if l < 1e-12 {
		return mslgVec3{0, 1, 0}
	}
	return mslgVec3{v.x / l, v.y / l, v.z / l}
}

func mslgPushVert(bk *mslgBucket, p, n mslgVec3, u, v float64) uint32 {
	nn := n.Norm()
	idx := uint32(len(bk.positions))
	bk.positions = append(bk.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	bk.normals = append(bk.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	bk.uvs = append(bk.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

// mslgAddQuadFlat emits a flat-shaded quad oriented so its geometric normal matches desiredN.
func mslgAddQuadFlat(bk *mslgBucket, p0, p1, p2, p3, desiredN mslgVec3, u0, v0, u1, v1 float64) {
	gn := p1.Sub(p0).Cross(p2.Sub(p0))
	if gn.Len() < 1e-12 {
		gn = p2.Sub(p0).Cross(p3.Sub(p0))
	}
	if gn.Len() < 1e-12 {
		return
	}
	n := gn.Norm()
	flip := false
	if desiredN.Len() > 1e-12 && n.Dot(desiredN) < 0 {
		n = n.Scale(-1)
		flip = true
	}
	i0 := mslgPushVert(bk, p0, n, u0, v0)
	i1 := mslgPushVert(bk, p1, n, u1, v0)
	i2 := mslgPushVert(bk, p2, n, u1, v1)
	i3 := mslgPushVert(bk, p3, n, u0, v1)
	if flip {
		bk.indices = append(bk.indices, i0, i2, i1, i0, i3, i2)
	} else {
		bk.indices = append(bk.indices, i0, i1, i2, i0, i2, i3)
	}
}

func mslgAddBox(bk *mslgBucket, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X
	mslgAddQuadFlat(bk, mslgVec3{x1, y0, z1}, mslgVec3{x1, y0, z0}, mslgVec3{x1, y1, z0}, mslgVec3{x1, y1, z1}, mslgVec3{1, 0, 0}, 0, 0, 1, 1)
	// -X
	mslgAddQuadFlat(bk, mslgVec3{x0, y0, z0}, mslgVec3{x0, y0, z1}, mslgVec3{x0, y1, z1}, mslgVec3{x0, y1, z0}, mslgVec3{-1, 0, 0}, 0, 0, 1, 1)
	// +Y
	mslgAddQuadFlat(bk, mslgVec3{x0, y1, z1}, mslgVec3{x1, y1, z1}, mslgVec3{x1, y1, z0}, mslgVec3{x0, y1, z0}, mslgVec3{0, 1, 0}, 0, 0, 1, 1)
	// -Y
	mslgAddQuadFlat(bk, mslgVec3{x0, y0, z0}, mslgVec3{x1, y0, z0}, mslgVec3{x1, y0, z1}, mslgVec3{x0, y0, z1}, mslgVec3{0, -1, 0}, 0, 0, 1, 1)
	// +Z
	mslgAddQuadFlat(bk, mslgVec3{x0, y0, z1}, mslgVec3{x1, y0, z1}, mslgVec3{x1, y1, z1}, mslgVec3{x0, y1, z1}, mslgVec3{0, 0, 1}, 0, 0, 1, 1)
	// -Z
	mslgAddQuadFlat(bk, mslgVec3{x1, y0, z0}, mslgVec3{x0, y0, z0}, mslgVec3{x0, y1, z0}, mslgVec3{x1, y1, z0}, mslgVec3{0, 0, -1}, 0, 0, 1, 1)
}

func mslgOrthoBasis(axis mslgVec3) (right, up mslgVec3) {
	a := axis.Norm()
	ref := mslgVec3{0, 1, 0}
	if math.Abs(a.Dot(ref)) > 0.92 {
		ref = mslgVec3{1, 0, 0}
	}
	right = ref.Cross(a).Norm()
	up = a.Cross(right).Norm()
	return right, up
}

func mslgAddOrientedBox(bk *mslgBucket, p0, p1 mslgVec3, width, depth float64) {
	dir := p1.Sub(p0)
	if dir.Len() < 1e-9 {
		return
	}
	a := dir.Norm()
	// Prefer X as width axis when beam lies in YZ plane.
	var r, u mslgVec3
	if math.Abs(a.x) < 0.9 {
		r = mslgVec3{1, 0, 0}.Sub(a.Scale(a.x)).Norm()
		u = a.Cross(r).Norm()
	} else {
		r, u = mslgOrthoBasis(a)
	}
	hw := r.Scale(width * 0.5)
	hd := u.Scale(depth * 0.5)

	c00 := p0.Sub(hw).Sub(hd)
	c10 := p0.Add(hw).Sub(hd)
	c11 := p0.Add(hw).Add(hd)
	c01 := p0.Sub(hw).Add(hd)

	d00 := p1.Sub(hw).Sub(hd)
	d10 := p1.Add(hw).Sub(hd)
	d11 := p1.Add(hw).Add(hd)
	d01 := p1.Sub(hw).Add(hd)

	mslgAddQuadFlat(bk, c00, c10, d10, d00, u.Scale(-1), 0, 0, 1, 1)
	mslgAddQuadFlat(bk, c10, c11, d11, d10, r, 0, 0, 1, 1)
	mslgAddQuadFlat(bk, c11, c01, d01, d11, u, 0, 0, 1, 1)
	mslgAddQuadFlat(bk, c01, c00, d00, d01, r.Scale(-1), 0, 0, 1, 1)
	mslgAddQuadFlat(bk, c00, c01, c11, c10, a.Scale(-1), 0, 0, 1, 1)
	mslgAddQuadFlat(bk, d00, d10, d11, d01, a, 0, 0, 1, 1)
}

func mslgAddCylinder(bk *mslgBucket, p0, p1 mslgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dir := p1.Sub(p0)
	length := dir.Len()
	if length < 1e-9 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	a := dir.Scale(1.0 / length)
	right, up := mslgOrthoBasis(a)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(bk.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := right.Scale(ca).Add(up.Scale(sa))
		normal := radial.Add(a.Scale(slope)).Norm()
		v0 := p0.Add(radial.Scale(r0))
		v1 := p1.Add(radial.Scale(r1))
		mslgPushVert(bk, v0, normal, u, 0)
		mslgPushVert(bk, v1, normal, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		bk.indices = append(bk.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-7 {
		n0 := a.Scale(-1)
		cIdx := mslgPushVert(bk, p0, n0, 0.5, 0.5)
		ringStart := uint32(len(bk.positions))
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p0.Add(right.Scale(ca * r0)).Add(up.Scale(sa * r0))
			mslgPushVert(bk, pt, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			bk.indices = append(bk.indices, cIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-7 {
		n1 := a
		cIdx := mslgPushVert(bk, p1, n1, 0.5, 0.5)
		ringStart := uint32(len(bk.positions))
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := p1.Add(right.Scale(ca * r1)).Add(up.Scale(sa * r1))
			mslgPushVert(bk, pt, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			bk.indices = append(bk.indices, cIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func mslgAddLathe(bk *mslgBucket, cx, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for s := 0; s < len(profile)-1; s++ {
		r0, y0 := profile[s][0], profile[s][1]
		r1, y1 := profile[s+1][0], profile[s+1][1]
		dy := y1 - y0
		dr := r1 - r0
		if math.Hypot(dr, dy) < 1e-8 {
			continue
		}
		// Outward normal in (r, y) plane: (dy, -dr) when profile goes upward.
		nr, ny := dy, -dr
		nl := math.Hypot(nr, ny)
		nr, ny = nr/nl, ny/nl

		baseIdx := uint32(len(bk.positions))
		v0 := float64(s) / float64(len(profile)-1)
		v1 := float64(s+1) / float64(len(profile)-1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := 2.0 * math.Pi * u
			ca, sa := math.Cos(ang), math.Sin(ang)
			p0 := mslgVec3{cx + ca*r0, y0, cz + sa*r0}
			p1 := mslgVec3{cx + ca*r1, y1, cz + sa*r1}
			n := mslgVec3{ca * nr, ny, sa * nr}
			mslgPushVert(bk, p0, n, u, v0)
			mslgPushVert(bk, p1, n, u, v1)
		}
		for i := 0; i < segs; i++ {
			i0 := baseIdx + uint32(i*2)
			i1 := i0 + 1
			i2 := i0 + 2
			i3 := i0 + 3
			// Check winding against outward normal (ca*nr, ny, sa*nr) using first quad.
			bk.indices = append(bk.indices, i0, i1, i3, i0, i3, i2)
		}
	}
}

func mslgAddSweptTubeConst(bk *mslgBucket, pts []mslgVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius <= 1e-7 || segs < 3 {
		return
	}
	n := len(pts)
	tangents := make([]mslgVec3, n)
	for i := 0; i < n; i++ {
		var t mslgVec3
		if i == 0 {
			t = pts[1].Sub(pts[0])
		} else if i == n-1 {
			t = pts[n-1].Sub(pts[n-2])
		} else {
			t = pts[i+1].Sub(pts[i-1])
		}
		if t.Len() < 1e-9 {
			t = mslgVec3{0, 0, 1}
		}
		tangents[i] = t.Norm()
	}

	rights := make([]mslgVec3, n)
	ups := make([]mslgVec3, n)
	rights[0], ups[0] = mslgOrthoBasis(tangents[0])
	for i := 1; i < n; i++ {
		// Parallel transport frame to prevent twist.
		r := rights[i-1].Sub(tangents[i].Scale(rights[i-1].Dot(tangents[i])))
		if r.Len() < 1e-6 {
			r, ups[i] = mslgOrthoBasis(tangents[i])
		} else {
			r = r.Norm()
			ups[i] = tangents[i].Cross(r).Norm()
		}
		rights[i] = r
	}

	ringStride := uint32(segs + 1)
	baseIdx := uint32(len(bk.positions))
	for i := 0; i < n; i++ {
		vCoord := float64(i) / float64(n-1)
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := 2.0 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := rights[i].Scale(ca).Add(ups[i].Scale(sa))
			pos := pts[i].Add(radial.Scale(radius))
			mslgPushVert(bk, pos, radial, uCoord, vCoord)
		}
	}
	for i := 0; i < n-1; i++ {
		row0 := baseIdx + uint32(i)*ringStride
		row1 := row0 + ringStride
		for j := 0; j < segs; j++ {
			a0 := row0 + uint32(j)
			a1 := a0 + 1
			b0 := row1 + uint32(j)
			b1 := b0 + 1
			bk.indices = append(bk.indices, a0, a1, b1, a0, b1, b0)
		}
	}

	if capEnds {
		// Start cap
		nStart := tangents[0].Scale(-1)
		c0 := mslgPushVert(bk, pts[0], nStart, 0.5, 0.5)
		rs0 := uint32(len(bk.positions))
		for j := 0; j < segs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := pts[0].Add(rights[0].Scale(ca * radius)).Add(ups[0].Scale(sa * radius))
			mslgPushVert(bk, pt, nStart, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			next := (j + 1) % segs
			bk.indices = append(bk.indices, c0, rs0+uint32(next), rs0+uint32(j))
		}
		// End cap
		nEnd := tangents[n-1]
		c1 := mslgPushVert(bk, pts[n-1], nEnd, 0.5, 0.5)
		rs1 := uint32(len(bk.positions))
		for j := 0; j < segs; j++ {
			ang := 2.0 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := pts[n-1].Add(rights[n-1].Scale(ca * radius)).Add(ups[n-1].Scale(sa * radius))
			mslgPushVert(bk, pt, nEnd, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			next := (j + 1) % segs
			bk.indices = append(bk.indices, c1, rs1+uint32(j), rs1+uint32(next))
		}
	}
}

func mslgAddSweptRect(bk *mslgBucket, pts []mslgVec3, halfW, halfH float64, upHint mslgVec3, capEnds bool) {
	if len(pts) < 2 {
		return
	}
	n := len(pts)
	rings := make([][4]mslgVec3, n)
	rights := make([]mslgVec3, n)
	ups := make([]mslgVec3, n)
	tangents := make([]mslgVec3, n)

	for i := 0; i < n; i++ {
		var t mslgVec3
		if i == 0 {
			t = pts[1].Sub(pts[0])
		} else if i == n-1 {
			t = pts[n-1].Sub(pts[n-2])
		} else {
			t = pts[i+1].Sub(pts[i-1])
		}
		if t.Len() < 1e-9 {
			t = mslgVec3{0, 0, 1}
		}
		t = t.Norm()
		tangents[i] = t

		var r mslgVec3
		if i == 0 {
			r = upHint.Cross(t)
			if r.Len() < 1e-6 {
				r, _ = mslgOrthoBasis(t)
			} else {
				r = r.Norm()
			}
		} else {
			r = rights[i-1].Sub(t.Scale(rights[i-1].Dot(t)))
			if r.Len() < 1e-6 {
				r, _ = mslgOrthoBasis(t)
			} else {
				r = r.Norm()
			}
		}
		u := t.Cross(r).Norm()
		rights[i] = r
		ups[i] = u

		rw := r.Scale(halfW)
		uh := u.Scale(halfH)
		rings[i] = [4]mslgVec3{
			pts[i].Sub(rw).Sub(uh),
			pts[i].Add(rw).Sub(uh),
			pts[i].Add(rw).Add(uh),
			pts[i].Sub(rw).Add(uh),
		}
	}

	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		r0, r1 := rings[i], rings[i+1]
		uAvg := ups[i].Add(ups[i+1]).Norm()
		rAvg := rights[i].Add(rights[i+1]).Norm()

		mslgAddQuadFlat(bk, r0[0], r0[1], r1[1], r1[0], uAvg.Scale(-1), 0, v0, 1, v1)
		mslgAddQuadFlat(bk, r0[1], r0[2], r1[2], r1[1], rAvg, 0, v0, 1, v1)
		mslgAddQuadFlat(bk, r0[2], r0[3], r1[3], r1[2], uAvg, 0, v0, 1, v1)
		mslgAddQuadFlat(bk, r0[3], r0[0], r1[0], r1[3], rAvg.Scale(-1), 0, v0, 1, v1)
	}
	if capEnds {
		mslgAddQuadFlat(bk, rings[0][0], rings[0][3], rings[0][2], rings[0][1], tangents[0].Scale(-1), 0, 0, 1, 1)
		mslgAddQuadFlat(bk, rings[n-1][0], rings[n-1][1], rings[n-1][2], rings[n-1][3], tangents[n-1], 0, 0, 1, 1)
	}
}

// mslgAddLoftedWall connects lower[0..n-1] and upper[0..n-1] into a thickened solid side panel.
// side is -1 for left wall (-X outer) or +1 for right wall (+X outer).
func mslgAddLoftedWall(bk *mslgBucket, lower, upper []mslgVec3, thickness, side float64) {
	n := len(lower)
	if n < 2 || len(upper) != n {
		return
	}
	halfT := thickness * 0.5
	outOffset := mslgVec3{side * halfT, 0, 0}
	inOffset := mslgVec3{-side * halfT, 0, 0}
	outN := mslgVec3{side, 0, 0}
	inN := mslgVec3{-side, 0, 0}

	for i := 0; i < n-1; i++ {
		u0 := float64(i) / float64(n-1)
		u1 := float64(i+1) / float64(n-1)

		lo0Out := lower[i].Add(outOffset)
		lo1Out := lower[i+1].Add(outOffset)
		up0Out := upper[i].Add(outOffset)
		up1Out := upper[i+1].Add(outOffset)

		lo0In := lower[i].Add(inOffset)
		lo1In := lower[i+1].Add(inOffset)
		up0In := upper[i].Add(inOffset)
		up1In := upper[i+1].Add(inOffset)

		// Outer face
		mslgAddQuadFlat(bk, lo0Out, lo1Out, up1Out, up0Out, outN, u0, 0, u1, 1)
		// Inner face
		mslgAddQuadFlat(bk, lo1In, lo0In, up0In, up1In, inN, u0, 0, u1, 1)
		// Top rim
		mslgAddQuadFlat(bk, up0Out, up1Out, up1In, up0In, mslgVec3{0, 1, 0}, u0, 0, u1, 1)
		// Bottom rim
		mslgAddQuadFlat(bk, lo0In, lo1In, lo1Out, lo0Out, mslgVec3{0, -1, 0}, u0, 0, u1, 1)
	}
	// Start cap (rear, -Z)
	mslgAddQuadFlat(bk,
		lower[0].Add(inOffset), lower[0].Add(outOffset),
		upper[0].Add(outOffset), upper[0].Add(inOffset),
		mslgVec3{0, 0, -1}, 0, 0, 1, 1)
	// End cap (front, +Z)
	mslgAddQuadFlat(bk,
		lower[n-1].Add(outOffset), lower[n-1].Add(inOffset),
		upper[n-1].Add(inOffset), upper[n-1].Add(outOffset),
		mslgVec3{0, 0, 1}, 0, 0, 1, 1)
}

// mslgAddThickenedStrip lofts a thickened shell strip between two open arch curves c0 and c1.
func mslgAddThickenedStrip(bk *mslgBucket, c0, c1 []mslgVec3, thickness float64) {
	n := len(c0)
	if n < 2 || len(c1) != n {
		return
	}
	halfT := thickness * 0.5
	for i := 0; i < n-1; i++ {
		u0 := float64(i) / float64(n-1)
		u1 := float64(i+1) / float64(n-1)
		p00, p01 := c0[i], c0[i+1]
		p10, p11 := c1[i], c1[i+1]
		// Compute outward arch normal (pointing away from arch center below).
		mid := p00.Add(p01).Add(p10).Add(p11).Scale(0.25)
		gn := p10.Sub(p00).Cross(p01.Sub(p00)).Norm()
		if gn.y < 0 && math.Abs(mid.x) < 0.25 {
			gn = gn.Scale(-1)
		} else if mid.x*gn.x+gn.y < 0 {
			gn = gn.Scale(-1)
		}
		off := gn.Scale(halfT)
		o00, o01 := p00.Add(off), p01.Add(off)
		o10, o11 := p10.Add(off), p11.Add(off)
		i00, i01 := p00.Sub(off), p01.Sub(off)
		i10, i11 := p10.Sub(off), p11.Sub(off)

		mslgAddQuadFlat(bk, o00, o10, o11, o01, gn, u0, 0, u1, 1)
		mslgAddQuadFlat(bk, i00, i01, i11, i10, gn.Scale(-1), u0, 0, u1, 1)
	}
}

// mslgAddLoftedHull connects closed cross-section rings into a watertight lofted hull.
func mslgAddLoftedHull(bk *mslgBucket, sections [][]mslgVec3, capStart, capEnd bool) {
	if len(sections) < 2 {
		return
	}
	ringN := len(sections[0])
	if ringN < 3 {
		return
	}
	for s := 0; s < len(sections)-1; s++ {
		r0, r1 := sections[s], sections[s+1]
		if len(r0) != ringN || len(r1) != ringN {
			continue
		}
		v0 := float64(s) / float64(len(sections)-1)
		v1 := float64(s+1) / float64(len(sections)-1)
		// Compute ring centroids for outward normal orientation.
		c0, c1 := mslgVec3{}, mslgVec3{}
		for j := 0; j < ringN; j++ {
			c0 = c0.Add(r0[j])
			c1 = c1.Add(r1[j])
		}
		cMid := c0.Add(c1).Scale(0.5 / float64(ringN))
		for j := 0; j < ringN; j++ {
			jn := (j + 1) % ringN
			u0 := float64(j) / float64(ringN)
			u1 := float64(j+1) / float64(ringN)
			qMid := r0[j].Add(r0[jn]).Add(r1[jn]).Add(r1[j]).Scale(0.25)
			outDir := qMid.Sub(cMid)
			mslgAddQuadFlat(bk, r0[j], r0[jn], r1[jn], r1[j], outDir, u0, v0, u1, v1)
		}
	}

	capRing := func(ring []mslgVec3, outward mslgVec3) {
		c := mslgVec3{}
		for _, p := range ring {
			c = c.Add(p)
		}
		c = c.Scale(1.0 / float64(len(ring)))
		n := outward.Norm()
		cIdx := mslgPushVert(bk, c, n, 0.5, 0.5)
		start := uint32(len(bk.positions))
		for i, p := range ring {
			ang := 2.0 * math.Pi * float64(i) / float64(len(ring))
			mslgPushVert(bk, p, n, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		// Check winding of first triangle against outward normal.
		gn := ring[0].Sub(c).Cross(ring[1].Sub(c))
		flip := gn.Dot(n) < 0
		for i := 0; i < len(ring); i++ {
			next := (i + 1) % len(ring)
			if flip {
				bk.indices = append(bk.indices, cIdx, start+uint32(next), start+uint32(i))
			} else {
				bk.indices = append(bk.indices, cIdx, start+uint32(i), start+uint32(next))
			}
		}
	}

	if capStart {
		c0, c1 := sections[0][0], sections[1][0]
		capRing(sections[0], c0.Sub(c1))
	}
	if capEnd {
		last := len(sections) - 1
		c0, c1 := sections[last-1][0], sections[last][0]
		capRing(sections[last], c1.Sub(c0))
	}
}

func mslgAddCrystalSpire(bk *mslgBucket, base, dir mslgVec3, length, radius float64, facets int) {
	if length < 1e-6 || radius < 1e-6 {
		return
	}
	if facets < 4 {
		facets = 4
	}
	a := dir.Norm()
	right, up := mslgOrthoBasis(a)
	midP := base.Add(a.Scale(length * 0.68))
	tipP := base.Add(a.Scale(length))

	rBase := radius * 0.85
	rMid := radius
	baseRing := make([]mslgVec3, facets)
	midRing := make([]mslgVec3, facets)
	for i := 0; i < facets; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(facets)
		rad := right.Scale(math.Cos(ang)).Add(up.Scale(math.Sin(ang)))
		baseRing[i] = base.Add(rad.Scale(rBase))
		midRing[i] = midP.Add(rad.Scale(rMid))
	}
	for i := 0; i < facets; i++ {
		in := (i + 1) % facets
		u0 := float64(i) / float64(facets)
		u1 := float64(i+1) / float64(facets)
		outDir := midRing[i].Add(midRing[in]).Scale(0.5).Sub(midP)
		mslgAddQuadFlat(bk, baseRing[i], baseRing[in], midRing[in], midRing[i], outDir, u0, 0, u1, 0.7)

		// Faceted pyramid tip triangle.
		gn := midRing[in].Sub(midRing[i]).Cross(tipP.Sub(midRing[i]))
		n := gn.Norm()
		flip := false
		if n.Dot(outDir.Add(a.Scale(0.3))) < 0 {
			n = n.Scale(-1)
			flip = true
		}
		i0 := mslgPushVert(bk, midRing[i], n, u0, 0.7)
		i1 := mslgPushVert(bk, midRing[in], n, u1, 0.7)
		i2 := mslgPushVert(bk, tipP, n, (u0+u1)*0.5, 1.0)
		if flip {
			bk.indices = append(bk.indices, i0, i2, i1)
		} else {
			bk.indices = append(bk.indices, i0, i1, i2)
		}
	}
}

// ---------------------------------------------------------------------------
// Utility helpers (PRNG, hex colors, atomic write)
// ---------------------------------------------------------------------------

type mslgRNG struct{ state uint64 }

func mslgNewRNG(seed int64) *mslgRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mslgRNG{state: s}
}

func (r *mslgRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mslgRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mslgRNG) Range(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func mslgSmoothstep(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3.0 - 2.0*t)
}

func mslgClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mslgIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mslgSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mslgParseHexRGBLinear(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{
		mslgSRGBToLinear(r),
		mslgSRGBToLinear(g),
		mslgSRGBToLinear(b),
	}, nil
}

func mslgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsleigh-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
