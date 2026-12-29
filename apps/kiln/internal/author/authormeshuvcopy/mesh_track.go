package authormeshuvcopy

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
	mtrkDefaultStyle  = "railroad"
	mtrkDefaultLength = 6.0
	mtrkDefaultCurve  = 0.0

	mtrkMinLength = 1.0
	mtrkMaxLength = 40.0
	mtrkMinGauge  = 0.4
	mtrkMaxGauge  = 3.0
	mtrkMinCurve  = -90.0
	mtrkMaxCurve  = 90.0

	mtrkGlowEmissiveScale = float32(2.2)
)

// MeshTrackOptions configures BuildMeshTrack and WriteMeshTrackGLB for procedural
// modular railway tracks, minecart rails, curved track arcs, streetcar tramways,
// railroad buffer stops, and sci-fi monorail guideways.
type MeshTrackOptions struct {
	// Style selects the track archetype:
	// railroad, minecart, tram, bumper, or monorail (default "railroad").
	Style string
	// Length is the track segment arc length in meters (default 6.0, range [1.0, 40.0]).
	Length float64
	// Gauge is the rail gauge spacing in meters (0 uses style default:
	// 1.435 standard, 0.75 minecart, 0.85 monorail beam width; otherwise [0.4, 3.0]).
	Gauge float64
	// Curve is the horizontal bend arc angle in degrees (default 0, range [-90, 90]).
	Curve float64
	// Ballast controls trapezoidal gravel ballast embankment bed generation.
	// When nil, defaults to true for railroad and bumper, false for others.
	Ballast *bool
	// Glow controls emissive alignment guide strips on monorail guideways.
	// When nil, defaults to true for monorail and false for others.
	Glow *bool
	// RailColor overrides the steel rail base color in #RRGGBB hex (empty uses style default).
	RailColor string
	// TieColor overrides the sleeper/tie or structural concrete base color in #RRGGBB hex.
	TieColor string
	// BallastColor overrides the ballast/slab base color in #RRGGBB hex.
	BallastColor string
}

// DefaultMeshTrackOptions returns the default options for BuildMeshTrack and WriteMeshTrackGLB.
func DefaultMeshTrackOptions() MeshTrackOptions {
	return MeshTrackOptions{
		Style:  mtrkDefaultStyle,
		Length: mtrkDefaultLength,
		Gauge:  0,
		Curve:  mtrkDefaultCurve,
	}
}

// MeshTrackStyleDefaultGauge returns the default rail gauge (in meters) for a track style.
func MeshTrackStyleDefaultGauge(style string) float64 {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "minecart":
		return 0.75
	case "monorail":
		return 0.85
	default:
		return 1.435
	}
}

// MeshTrackStyleDefaultBallast reports whether a track style enables a ballast bed by default.
func MeshTrackStyleDefaultBallast(style string) bool {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "railroad", "bumper":
		return true
	default:
		return false
	}
}

// MeshTrackStyleDefaultGlow reports whether a track style enables emissive guide strips by default.
func MeshTrackStyleDefaultGlow(style string) bool {
	return strings.ToLower(strings.TrimSpace(style)) == "monorail"
}

// MeshTrackReport summarizes a BuildMeshTrack or WriteMeshTrackGLB run.
type MeshTrackReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Length      float64    `json:"length"`
	Gauge       float64    `json:"gauge"`
	Curve       float64    `json:"curve"`
	Ballast     bool       `json:"ballast"`
	Glow        bool       `json:"glow"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mtrkNormalizedOpts struct {
	style        string
	length       float64
	gauge        float64
	curveDeg     float64
	ballast      bool
	glow         bool
	railColor    [3]float64
	tieColor     [3]float64
	ballastColor [3]float64
}

func mtrkStyleDefaultColors(style string) (railHex, tieHex, ballastHex string) {
	switch style {
	case "minecart":
		return "#6e6964", "#5c432b", "#4e4740"
	case "tram":
		return "#8a8f96", "#6c6a66", "#7e7c76"
	case "bumper":
		return "#7f868e", "#5a422e", "#6b665e"
	case "monorail":
		return "#9ea7b2", "#c8ced6", "#58606a"
	default: // railroad
		return "#838a92", "#523d2a", "#6e6961"
	}
}

func mtrkNormalizeOptions(opts MeshTrackOptions) (mtrkNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtrkDefaultStyle
	}
	switch style {
	case "railroad", "minecart", "tram", "bumper", "monorail":
	default:
		return mtrkNormalizedOpts{}, fmt.Errorf("gen mesh track: unsupported style %q (want railroad, minecart, tram, bumper, or monorail)", opts.Style)
	}

	length := opts.Length
	if length == 0 {
		length = mtrkDefaultLength
	}
	if !mtrkIsFinite(length) || length < mtrkMinLength || length > mtrkMaxLength {
		return mtrkNormalizedOpts{}, fmt.Errorf("gen mesh track: length must be finite and in [%v, %v], got %v", mtrkMinLength, mtrkMaxLength, opts.Length)
	}

	gauge := opts.Gauge
	if gauge == 0 {
		gauge = MeshTrackStyleDefaultGauge(style)
	}
	if !mtrkIsFinite(gauge) || gauge < mtrkMinGauge || gauge > mtrkMaxGauge {
		return mtrkNormalizedOpts{}, fmt.Errorf("gen mesh track: gauge must be 0 (style default) or finite in [%v, %v], got %v", mtrkMinGauge, mtrkMaxGauge, opts.Gauge)
	}

	if !mtrkIsFinite(opts.Curve) || opts.Curve < mtrkMinCurve || opts.Curve > mtrkMaxCurve {
		return mtrkNormalizedOpts{}, fmt.Errorf("gen mesh track: curve must be finite and in [%v, %v], got %v", mtrkMinCurve, mtrkMaxCurve, opts.Curve)
	}

	ballast := MeshTrackStyleDefaultBallast(style)
	if opts.Ballast != nil {
		ballast = *opts.Ballast
	}

	glow := MeshTrackStyleDefaultGlow(style)
	if opts.Glow != nil {
		glow = *opts.Glow
	}

	defRail, defTie, defBallast := mtrkStyleDefaultColors(style)
	railHex := strings.TrimSpace(opts.RailColor)
	if railHex == "" {
		railHex = defRail
	}
	tieHex := strings.TrimSpace(opts.TieColor)
	if tieHex == "" {
		tieHex = defTie
	}
	ballastHex := strings.TrimSpace(opts.BallastColor)
	if ballastHex == "" {
		ballastHex = defBallast
	}

	railCol, err := mtrkParseHexRGBLinear(railHex)
	if err != nil {
		return mtrkNormalizedOpts{}, diag.Usagef("-rail-color: %v", err)
	}
	tieCol, err := mtrkParseHexRGBLinear(tieHex)
	if err != nil {
		return mtrkNormalizedOpts{}, diag.Usagef("-tie-color: %v", err)
	}
	ballastCol, err := mtrkParseHexRGBLinear(ballastHex)
	if err != nil {
		return mtrkNormalizedOpts{}, diag.Usagef("-ballast-color: %v", err)
	}

	return mtrkNormalizedOpts{
		style:        style,
		length:       length,
		gauge:        gauge,
		curveDeg:     opts.Curve,
		ballast:      ballast,
		glow:         glow,
		railColor:    railCol,
		tieColor:     tieCol,
		ballastColor: ballastCol,
	}, nil
}

// BuildMeshTrack procedurally constructs a multi-material railway/track segment as a scenemodel.Built.
func BuildMeshTrack(opts MeshTrackOptions) (*scenemodel.Built, MeshTrackReport, error) {
	cfg, err := mtrkNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTrackReport{}, err
	}

	b := mtrkNewBuilder(cfg)
	switch cfg.style {
	case "railroad":
		mtrkBuildRailroad(b, cfg)
	case "minecart":
		mtrkBuildMinecart(b, cfg)
	case "tram":
		mtrkBuildTram(b, cfg)
	case "bumper":
		mtrkBuildBumper(b, cfg)
	case "monorail":
		mtrkBuildMonorail(b, cfg)
	}

	return b.Finalize(cfg)
}

// WriteMeshTrackGLB generates a procedural track segment and writes it atomically to outPath.
func WriteMeshTrackGLB(outPath string, opts MeshTrackOptions) (MeshTrackReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTrackReport{}, errors.New("gen mesh track: output path is required")
	}

	built, rep, err := BuildMeshTrack(opts)
	if err != nil {
		return MeshTrackReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTrackReport{}, fmt.Errorf("gen mesh track: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTrackReport{}, fmt.Errorf("gen mesh track: mkdir: %w", err)
	}
	if err := mtrkWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTrackReport{}, fmt.Errorf("gen mesh track: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mtrkMatSlot int

const (
	mtrkMatRail mtrkMatSlot = iota
	mtrkMatTie
	mtrkMatBallast
	mtrkMatHardware
	mtrkMatAccent
	mtrkMatGlow
	mtrkMatCount
)

type mtrkBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtrkBuilder struct {
	buckets [mtrkMatCount]*mtrkBucket
}

func mtrkNewBuilder(cfg mtrkNormalizedOpts) *mtrkBuilder {
	hwCol := [3]float64{
		mtrkSRGBToLinear(0.20),
		mtrkSRGBToLinear(0.21),
		mtrkSRGBToLinear(0.23),
	}
	accentCol := [3]float64{
		mtrkSRGBToLinear(0.86),
		mtrkSRGBToLinear(0.64),
		mtrkSRGBToLinear(0.12),
	}
	accentRough := float32(0.48)
	accentMetal := float32(0.15)
	if cfg.style == "monorail" {
		accentCol = [3]float64{
			mtrkSRGBToLinear(0.76),
			mtrkSRGBToLinear(0.48),
			mtrkSRGBToLinear(0.24),
		}
		accentRough = 0.34
		accentMetal = 0.85
	}

	glowCol := [3]float64{
		mtrkSRGBToLinear(0.16),
		mtrkSRGBToLinear(0.82),
		mtrkSRGBToLinear(0.98),
	}

	railRough := float32(0.28)
	railMetal := float32(0.88)
	if cfg.style == "minecart" {
		railRough = 0.46
		railMetal = 0.78
	}

	tieRough := float32(0.84)
	tieMetal := float32(0.0)
	if cfg.style == "monorail" {
		tieRough = 0.62
		tieMetal = 0.12
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32, emissive math3d.Vec3) *mtrkBucket {
		return &mtrkBucket{
			name: name,
			material: scenemodel.Material{
				Name: name,
				BaseColor: math3d.Vec4{
					X: float32(col[0]),
					Y: float32(col[1]),
					Z: float32(col[2]),
					W: 1.0,
				},
				Roughness: rough,
				Metallic:  metal,
				Emissive:  emissive,
			},
		}
	}

	var zeroEm math3d.Vec3
	glowEm := math3d.Vec3{
		X: float32(glowCol[0]) * mtrkGlowEmissiveScale,
		Y: float32(glowCol[1]) * mtrkGlowEmissiveScale,
		Z: float32(glowCol[2]) * mtrkGlowEmissiveScale,
	}

	b := &mtrkBuilder{}
	b.buckets[mtrkMatRail] = makeBucket("track_rail", cfg.railColor, railRough, railMetal, zeroEm)
	b.buckets[mtrkMatTie] = makeBucket("track_tie", cfg.tieColor, tieRough, tieMetal, zeroEm)
	b.buckets[mtrkMatBallast] = makeBucket("track_ballast", cfg.ballastColor, 0.92, 0.0, zeroEm)
	b.buckets[mtrkMatHardware] = makeBucket("track_hardware", hwCol, 0.52, 0.78, zeroEm)
	b.buckets[mtrkMatAccent] = makeBucket("track_accent", accentCol, accentRough, accentMetal, zeroEm)
	b.buckets[mtrkMatGlow] = makeBucket("track_glow", glowCol, 0.22, 0.05, glowEm)
	return b
}

func (b *mtrkBuilder) Finalize(cfg mtrkNormalizedOpts) (*scenemodel.Built, MeshTrackReport, error) {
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
		return nil, MeshTrackReport{}, errors.New("gen mesh track: generated empty geometry")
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
	hasEmissive := false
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
		em := bk.material.Emissive
		if em.X > 0 || em.Y > 0 || em.Z > 0 {
			hasEmissive = true
		}
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   bk.indices,
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(bk.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("track")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTrackReport{}, fmt.Errorf("gen mesh track: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"track": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "track",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshTrackReport{
		Style:       cfg.style,
		Length:      cfg.length,
		Gauge:       cfg.gauge,
		Curve:       cfg.curveDeg,
		Ballast:     cfg.ballast,
		Glow:        cfg.glow,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   matNames,
		BoundsMin:   mtrkCleanVec3(bMin),
		BoundsMax:   mtrkCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Curve path evaluator (Blender Array + Curve spline frame)
// ---------------------------------------------------------------------------

type mtrkPath struct {
	length     float64
	radius     float64 // signed curvature radius; 0 means straight
	straight   bool
	sweepSteps int
}

func mtrkNewPath(length, curveDeg, maxHalfWidth float64) mtrkPath {
	theta := curveDeg * math.Pi / 180.0
	if math.Abs(theta) < 1e-4 {
		steps := int(math.Ceil(length / 1.5))
		if steps < 4 {
			steps = 4
		}
		return mtrkPath{
			length:     length,
			straight:   true,
			sweepSteps: steps,
		}
	}

	r := length / theta
	// Guard against inner-edge self-intersection on extreme short-length + sharp-curve combinations.
	minR := maxHalfWidth + 0.20
	if math.Abs(r) < minR {
		if r >= 0 {
			r = minR
		} else {
			r = -minR
		}
	}

	steps := int(math.Ceil(math.Max(math.Abs(curveDeg)/3.0, length/0.5)))
	if steps < 12 {
		steps = 12
	}
	if steps > 96 {
		steps = 96
	}
	return mtrkPath{
		length:     length,
		radius:     r,
		straight:   false,
		sweepSteps: steps,
	}
}

// eval returns world position, right vector, and forward tangent at arc-length s in [-L/2, +L/2].
// Frame is right-handed: right x up(0,1,0) == tangent.
func (p mtrkPath) Eval(s float64) (pos, right, tangent [3]float64) {
	if p.straight {
		return [3]float64{0, 0, s}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}
	}
	a := s / p.radius
	ca, sa := math.Cos(a), math.Sin(a)
	pos = [3]float64{p.radius * (1.0 - ca), 0, p.radius * sa}
	right = [3]float64{ca, 0, -sa}
	tangent = [3]float64{sa, 0, ca}
	return pos, right, tangent
}

func (p mtrkPath) MapPoint(s, u, y float64) [3]float64 {
	pos, right, _ := p.Eval(s)
	return [3]float64{
		pos[0] + right[0]*u,
		y,
		pos[2] + right[2]*u,
	}
}

// ---------------------------------------------------------------------------
// Style 1: Railroad (standard-gauge heavy track with ballast, ties, tie-plates & I-rails)
// ---------------------------------------------------------------------------

func mtrkBuildRailroad(b *mtrkBuilder, cfg mtrkNormalizedOpts) {
	halfGauge := cfg.gauge * 0.5
	tieHalfLen := halfGauge + 0.56
	ballastTopHW := tieHalfLen + 0.24
	ballastBotHW := ballastTopHW + 0.42
	path := mtrkNewPath(cfg.length, cfg.curveDeg, ballastBotHW)

	tieBaseY := 0.0
	if cfg.ballast {
		ballastH := 0.22
		mtrkAddBallastBed(b.buckets[mtrkMatBallast], path, -cfg.length*0.5, cfg.length*0.5, 0.0, ballastH, ballastBotHW, ballastTopHW)
		tieBaseY = ballastH - 0.04
	}

	tieH := 0.16
	tieW := 0.24
	plateH := 0.022
	railBaseY := tieBaseY + tieH + plateH

	// Array wooden crossties and iron tie-plates along the curve.
	tieSpacing := 0.60
	nTies := int(math.Round(cfg.length / tieSpacing))
	if nTies < 2 {
		nTies = 2
	}
	step := cfg.length / float64(nTies)
	for i := 0; i < nTies; i++ {
		s := -cfg.length*0.5 + (float64(i)+0.5)*step
		pos, right, tang := path.Eval(s)
		mtrkAddOrientedBox(b.buckets[mtrkMatTie], pos, right, tang, 0, tieBaseY+tieH*0.5, 0, tieHalfLen*2, tieH, tieW)
		for _, side := range []float64{-1, 1} {
			u := side * halfGauge
			// Iron tie-plate
			mtrkAddOrientedBox(b.buckets[mtrkMatHardware], pos, right, tang, u, tieBaseY+tieH+plateH*0.5, 0, 0.26, plateH, 0.28)
			// Twin rail clips/spikes on inner and outer sides of rail foot
			for _, clipOff := range []float64{-0.095, 0.095} {
				mtrkAddOrientedBox(b.buckets[mtrkMatHardware], pos, right, tang, u+clipOff, tieBaseY+tieH+plateH+0.018, 0.05, 0.032, 0.036, 0.032)
				mtrkAddOrientedBox(b.buckets[mtrkMatHardware], pos, right, tang, u+clipOff, tieBaseY+tieH+plateH+0.018, -0.05, 0.032, 0.036, 0.032)
			}
		}
	}

	// Twin profiled I-section steel rails swept along the curve.
	for _, side := range []float64{-1, 1} {
		mtrkAddIRail(b.buckets[mtrkMatRail], path, -cfg.length*0.5, cfg.length*0.5, side*halfGauge, railBaseY, 0.172, 0.15, 0.026, 0.072)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Minecart (narrow-gauge dungeon sleepers + irregular hand-hewn timber & strap rails)
// ---------------------------------------------------------------------------

func mtrkBuildMinecart(b *mtrkBuilder, cfg mtrkNormalizedOpts) {
	halfGauge := cfg.gauge * 0.5
	tieHalfLen := halfGauge + 0.30
	ballastTopHW := tieHalfLen + 0.16
	ballastBotHW := ballastTopHW + 0.28
	path := mtrkNewPath(cfg.length, cfg.curveDeg, ballastBotHW)
	rng := mtrkNewRNG(42)

	tieBaseY := 0.0
	if cfg.ballast {
		ballastH := 0.14
		mtrkAddBallastBed(b.buckets[mtrkMatBallast], path, -cfg.length*0.5, cfg.length*0.5, 0.0, ballastH, ballastBotHW, ballastTopHW)
		tieBaseY = ballastH - 0.03
	}

	tieH := 0.10
	tieW := 0.17
	railBaseY := tieBaseY + tieH

	tieSpacing := 0.50
	nTies := int(math.Round(cfg.length / tieSpacing))
	if nTies < 2 {
		nTies = 2
	}
	step := cfg.length / float64(nTies)
	for i := 0; i < nTies; i++ {
		s := -cfg.length*0.5 + (float64(i)+0.5)*step
		pos, right, tang := path.Eval(s)

		// Deterministic rough hand-hewn jitter in tie length, width, and slight yaw.
		lenJitter := (rng.Float64()*2.0 - 1.0) * 0.07
		wJitter := (rng.Float64()*2.0 - 1.0) * 0.025
		yaw := (rng.Float64()*2.0 - 1.0) * (2.5 * math.Pi / 180.0)
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		jRight := [3]float64{right[0]*cy + tang[0]*sy, 0, right[2]*cy + tang[2]*sy}
		jTang := [3]float64{-right[0]*sy + tang[0]*cy, 0, -right[2]*sy + tang[2]*cy}

		mtrkAddOrientedBox(b.buckets[mtrkMatTie], pos, jRight, jTang, 0, tieBaseY+tieH*0.5, 0, tieHalfLen*2+lenJitter, tieH, tieW+wJitter)

		// Forged iron rail spikes on each sleeper.
		for _, side := range []float64{-1, 1} {
			u := side * halfGauge
			mtrkAddOrientedBox(b.buckets[mtrkMatHardware], pos, right, tang, u-0.055, railBaseY+0.014, 0, 0.026, 0.028, 0.026)
			mtrkAddOrientedBox(b.buckets[mtrkMatHardware], pos, right, tang, u+0.055, railBaseY+0.014, 0, 0.026, 0.028, 0.026)
		}
	}

	// Twin compact iron strap / light T-rails swept along curve.
	for _, side := range []float64{-1, 1} {
		mtrkAddIRail(b.buckets[mtrkMatRail], path, -cfg.length*0.5, cfg.length*0.5, side*halfGauge, railBaseY, 0.095, 0.085, 0.022, 0.048)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Tram (flush urban streetcar grooved steel rails in concrete/cobble slab)
// ---------------------------------------------------------------------------

func mtrkBuildTram(b *mtrkBuilder, cfg mtrkNormalizedOpts) {
	halfGauge := cfg.gauge * 0.5
	slabHW := halfGauge + 0.65
	path := mtrkNewPath(cfg.length, cfg.curveDeg, slabHW+0.12)

	slabH := 0.14
	grooveW := 0.045
	railHeadW := 0.058
	guardW := 0.026
	railDepth := 0.055
	topY := slabH

	// Three slab sections separated by the twin grooved rail channels:
	// center paving, left shoulder, right shoulder.
	innerChannelEdge := halfGauge - railHeadW*0.5 - grooveW - guardW
	outerChannelEdge := halfGauge + railHeadW*0.5

	// Full lower concrete bed underneath rails so the slab is solid from Y=0.
	baseSubH := slabH - railDepth
	mtrkAddSweptConvexProfile(b.buckets[mtrkMatBallast], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
		{-slabHW, 0},
		{slabHW, 0},
		{slabHW, baseSubH},
		{-slabHW, baseSubH},
	})

	// Upper center cobble/concrete strip between the two grooved rails.
	if innerChannelEdge > 0.05 {
		mtrkAddSweptConvexProfile(b.buckets[mtrkMatBallast], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
			{-innerChannelEdge, baseSubH},
			{innerChannelEdge, baseSubH},
			{innerChannelEdge, topY},
			{-innerChannelEdge, topY},
		})
	}

	// Upper outer pavement shoulders with subtle beveled curb edge.
	for _, side := range []float64{-1, 1} {
		uIn := side * outerChannelEdge
		uOut := side * slabHW
		if side < 0 {
			uIn, uOut = uOut, uIn
		}
		mtrkAddSweptConvexProfile(b.buckets[mtrkMatBallast], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
			{uIn, baseSubH},
			{uOut, baseSubH},
			{uOut, topY},
			{uIn, topY},
		})
		// Outer granite/concrete curb trim strip
		cIn := side * slabHW
		cOut := side * (slabHW + 0.10)
		if side < 0 {
			cIn, cOut = cOut, cIn
		}
		mtrkAddSweptConvexProfile(b.buckets[mtrkMatTie], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
			{cIn, 0},
			{cOut, 0},
			{cOut, topY + 0.015},
			{cIn, topY + 0.015},
		})
	}

	// Transverse paving/expansion joint bands every ~1.2m.
	nJoints := int(math.Round(cfg.length / 1.2))
	if nJoints < 2 {
		nJoints = 2
	}
	jStep := cfg.length / float64(nJoints)
	for i := 0; i < nJoints; i++ {
		s := -cfg.length*0.5 + (float64(i)+0.5)*jStep
		pos, right, tang := path.Eval(s)
		if innerChannelEdge > 0.08 {
			mtrkAddOrientedBox(b.buckets[mtrkMatTie], pos, right, tang, 0, topY+0.002, 0, innerChannelEdge*1.96, 0.006, 0.045)
		}
	}

	// Twin flush grooved steel tram rails (running head + recessed groove floor + inner guard lip).
	for _, side := range []float64{-1, 1} {
		uCenter := side * halfGauge
		// Running rail head (flush with slab top, slight +4mm crown)
		headMin := uCenter - railHeadW*0.5
		headMax := uCenter + railHeadW*0.5
		mtrkAddSweptConvexProfile(b.buckets[mtrkMatRail], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
			{headMin, baseSubH},
			{headMax, baseSubH},
			{headMax, topY + 0.004},
			{headMin, topY + 0.004},
		})

		// Flangeway groove bottom & inner guard lip (always on the inside of the gauge)
		var grooveMin, grooveMax, lipMin, lipMax float64
		if side > 0 {
			grooveMax = headMin
			grooveMin = headMin - grooveW
			lipMax = grooveMin
			lipMin = grooveMin - guardW
		} else {
			grooveMin = headMax
			grooveMax = headMax + grooveW
			lipMin = grooveMax
			lipMax = grooveMax + guardW
		}
		mtrkAddSweptConvexProfile(b.buckets[mtrkMatHardware], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
			{grooveMin, baseSubH},
			{grooveMax, baseSubH},
			{grooveMax, baseSubH + 0.018},
			{grooveMin, baseSubH + 0.018},
		})
		mtrkAddSweptConvexProfile(b.buckets[mtrkMatRail], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
			{lipMin, baseSubH},
			{lipMax, baseSubH},
			{lipMax, topY + 0.002},
			{lipMin, topY + 0.002},
		})
	}
}

// ---------------------------------------------------------------------------
// Style 4: Bumper (end-of-line railway buffer stop with twin impact buffers & hazard beam)
// ---------------------------------------------------------------------------

func mtrkBuildBumper(b *mtrkBuilder, cfg mtrkNormalizedOpts) {
	// Build the underlying rail stub first.
	mtrkBuildRailroad(b, cfg)

	halfGauge := cfg.gauge * 0.5
	ballastBotHW := halfGauge + 0.56 + 0.24 + 0.42
	path := mtrkNewPath(cfg.length, cfg.curveDeg, ballastBotHW)

	tieBaseY := 0.0
	if cfg.ballast {
		tieBaseY = 0.18
	}
	railTopY := tieBaseY + 0.16 + 0.022 + 0.172

	// Mount the buffer stop frame near the +Z end of the track stub.
	frameS := cfg.length*0.5 - math.Min(1.25, cfg.length*0.35)
	pos, right, tang := path.Eval(frameS)

	beamY := railTopY + 1.02
	beamW := cfg.gauge + 0.72
	beamH := 0.28
	beamD := 0.22

	// Heavy horizontal timber/steel impact crossbeam.
	mtrkAddOrientedBox(b.buckets[mtrkMatTie], pos, right, tang, 0, beamY, 0, beamW, beamH, beamD)
	// Hazard stripe front face plates (alternating yellow accent & dark hardware bands).
	nBands := 5
	bandW := (beamW - 0.10) / float64(nBands)
	for i := 0; i < nBands; i++ {
		u := -(beamW-0.10)*0.5 + (float64(i)+0.5)*bandW
		slot := mtrkMatAccent
		if i%2 == 1 {
			slot = mtrkMatHardware
		}
		mtrkAddOrientedBox(b.buckets[mtrkMatSlot(slot)], pos, right, tang, u, beamY, -beamD*0.5-0.015, bandW*0.92, beamH*0.82, 0.03)
	}

	// A-frame compression and tension steel struts clamped to both rails.
	frontFootZ := -math.Min(0.95, cfg.length*0.26)
	rearFootZ := math.Min(0.85, cfg.length*0.24)
	for _, side := range []float64{-1, 1} {
		u := side * halfGauge
		// Rail clamp shoes
		mtrkAddOrientedBox(b.buckets[mtrkMatHardware], pos, right, tang, u, railTopY+0.04, frontFootZ, 0.18, 0.10, 0.26)
		mtrkAddOrientedBox(b.buckets[mtrkMatHardware], pos, right, tang, u, railTopY+0.04, rearFootZ, 0.18, 0.10, 0.26)

		// Front inclined steel strut (from frontFootZ up to beam)
		pFrontBot := mtrkLocalToWorld(pos, right, tang, u, railTopY+0.04, frontFootZ)
		pTopFront := mtrkLocalToWorld(pos, right, tang, u, beamY, -beamD*0.2)
		mtrkAddBeamBetween(b.buckets[mtrkMatRail], pFrontBot, pTopFront, 0.11, 0.11)

		// Rear inclined steel brace (from rearFootZ up to beam)
		pRearBot := mtrkLocalToWorld(pos, right, tang, u, railTopY+0.04, rearFootZ)
		pTopRear := mtrkLocalToWorld(pos, right, tang, u, beamY, beamD*0.2)
		mtrkAddBeamBetween(b.buckets[mtrkMatRail], pRearBot, pTopRear, 0.11, 0.11)

		// Mid-height horizontal tie strut connecting front and rear legs
		midY := railTopY + 0.50
		pMidF := mtrkLocalToWorld(pos, right, tang, u, midY, frontFootZ*0.52)
		pMidR := mtrkLocalToWorld(pos, right, tang, u, midY, rearFootZ*0.52)
		mtrkAddBeamBetween(b.buckets[mtrkMatHardware], pMidF, pMidR, 0.075, 0.075)

		// Twin cylindrical spring-loaded impact buffers facing -Z (incoming train)
		pBufBase := mtrkLocalToWorld(pos, right, tang, u, beamY, -beamD*0.5)
		pBufMid := mtrkLocalToWorld(pos, right, tang, u, beamY, -beamD*0.5-0.28)
		pBufFace := mtrkLocalToWorld(pos, right, tang, u, beamY, -beamD*0.5-0.34)
		mtrkAddCylinderBetween(b.buckets[mtrkMatHardware], pBufBase, pBufMid, 0.10, 0.085, 12)
		mtrkAddCylinderBetween(b.buckets[mtrkMatRail], pBufMid, pBufFace, 0.17, 0.17, 14)
	}

	// Cross-brace between left and right A-frames at mid-height.
	mtrkAddOrientedBox(b.buckets[mtrkMatHardware], pos, right, tang, 0, railTopY+0.48, rearFootZ*0.48, cfg.gauge, 0.08, 0.08)

	// Top stop-sign target marker mounted above center of buffer beam.
	mtrkAddOrientedBox(b.buckets[mtrkMatHardware], pos, right, tang, 0, beamY+beamH*0.5+0.14, 0, 0.06, 0.28, 0.06)
	mtrkAddOrientedBox(b.buckets[mtrkMatAccent], pos, right, tang, 0, beamY+beamH*0.5+0.34, -0.02, 0.34, 0.24, 0.05)
}

// ---------------------------------------------------------------------------
// Style 5: Monorail (futuristic elevated concrete/alloy box-beam with power bus & glow strips)
// ---------------------------------------------------------------------------

func mtrkBuildMonorail(b *mtrkBuilder, cfg mtrkNormalizedOpts) {
	beamW := cfg.gauge
	halfW := beamW * 0.5
	path := mtrkNewPath(cfg.length, cfg.curveDeg, halfW+0.25)

	pierH := 1.10
	beamBotY := pierH
	beamH := 0.92
	beamTopY := beamBotY + beamH

	// Chamfered futuristic concrete/alloy box-beam swept along curve.
	chamfer := math.Min(0.12, halfW*0.28)
	mtrkAddSweptConvexProfile(b.buckets[mtrkMatTie], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
		{-halfW + chamfer, beamBotY},
		{halfW - chamfer, beamBotY},
		{halfW, beamBotY + chamfer},
		{halfW, beamTopY - chamfer},
		{halfW - chamfer, beamTopY},
		{-halfW + chamfer, beamTopY},
		{-halfW, beamTopY - chamfer},
		{-halfW, beamBotY + chamfer},
	})

	// Top central steel linear-motor / running guide rail.
	guideHW := math.Min(0.16, halfW*0.36)
	mtrkAddSweptConvexProfile(b.buckets[mtrkMatRail], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
		{-guideHW, beamTopY},
		{guideHW, beamTopY},
		{guideHW * 0.82, beamTopY + 0.08},
		{-guideHW * 0.82, beamTopY + 0.08},
	})

	// Twin side power-bus rails and glowing alignment guide strips.
	glowSlot := mtrkMatGlow
	if !cfg.glow {
		glowSlot = mtrkMatHardware
	}
	busY0 := beamBotY + beamH*0.30
	busY1 := busY0 + 0.11
	stripY0 := beamTopY - chamfer - 0.12
	stripY1 := stripY0 + 0.065

	for _, side := range []float64{-1, 1} {
		// Recessed mounting bracket rail
		u0 := side * halfW
		u1 := side * (halfW + 0.055)
		if side < 0 {
			u0, u1 = u1, u0
		}
		mtrkAddSweptConvexProfile(b.buckets[mtrkMatHardware], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
			{u0, busY0 - 0.02},
			{u1, busY0 - 0.02},
			{u1, busY1 + 0.02},
			{u0, busY1 + 0.02},
		})
		// Copper/alloy conductor power-bus bar
		c0 := side * (halfW + 0.055)
		c1 := side * (halfW + 0.095)
		if side < 0 {
			c0, c1 = c1, c0
		}
		mtrkAddSweptConvexProfile(b.buckets[mtrkMatAccent], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
			{c0, busY0},
			{c1, busY0},
			{c1, busY1},
			{c0, busY1},
		})
		// Upper alignment guide strip (emissive when -lit=true)
		g0 := side * halfW
		g1 := side * (halfW + 0.032)
		if side < 0 {
			g0, g1 = g1, g0
		}
		mtrkAddSweptConvexProfile(b.buckets[glowSlot], path, -cfg.length*0.5, cfg.length*0.5, [][2]float64{
			{g0, stripY0},
			{g1, stripY0},
			{g1, stripY1},
			{g0, stripY1},
		})
	}

	// Grounded support piers along the guideway.
	nPiers := int(math.Max(1, math.Round(cfg.length/3.2)))
	pStep := cfg.length / float64(nPiers)
	for i := 0; i < nPiers; i++ {
		s := -cfg.length*0.5 + (float64(i)+0.5)*pStep
		pos, right, tang := path.Eval(s)
		// Base plinth grounded at Y=0
		mtrkAddOrientedBox(b.buckets[mtrkMatBallast], pos, right, tang, 0, 0.12, 0, beamW*1.15, 0.24, 0.92)
		// Vertical concrete pylon shaft
		mtrkAddOrientedBox(b.buckets[mtrkMatTie], pos, right, tang, 0, 0.24+(pierH-0.42)*0.5, 0, beamW*0.72, pierH-0.42, 0.56)
		// Flared saddle capital supporting the box-beam
		mtrkAddOrientedBox(b.buckets[mtrkMatHardware], pos, right, tang, 0, pierH-0.09, 0, beamW*1.02, 0.18, 0.76)
	}
}

// ---------------------------------------------------------------------------
// Track profile & primitive geometry helpers
// ---------------------------------------------------------------------------

func mtrkAddBallastBed(bk *mtrkBucket, path mtrkPath, s0, s1, y0, y1, botHW, topHW float64) {
	mtrkAddSweptConvexProfile(bk, path, s0, s1, [][2]float64{
		{-botHW, y0},
		{botHW, y0},
		{topHW, y1},
		{-topHW, y1},
	})
}

// mtrkAddIRail sweeps a realistic profiled I-section steel rail (foot + web + head) along path.
// Splitting into 3 stacked convex sections guarantees watertight, non-degenerate end caps.
func mtrkAddIRail(bk *mtrkBucket, path mtrkPath, s0, s1, uCenter, baseY, height, footW, webW, headW float64) {
	footH := height * 0.18
	headH := height * 0.28
	webTopY := baseY + height - headH
	footTopY := baseY + footH
	topY := baseY + height

	// Base foot (slight trapezoid taper into web)
	mtrkAddSweptConvexProfile(bk, path, s0, s1, [][2]float64{
		{uCenter - footW*0.5, baseY},
		{uCenter + footW*0.5, baseY},
		{uCenter + footW*0.42, baseY + footH*0.55},
		{uCenter + webW*0.65, footTopY},
		{uCenter - webW*0.65, footTopY},
		{uCenter - footW*0.42, baseY + footH*0.55},
	})
	// Vertical web
	mtrkAddSweptConvexProfile(bk, path, s0, s1, [][2]float64{
		{uCenter - webW*0.5, footTopY},
		{uCenter + webW*0.5, footTopY},
		{uCenter + webW*0.5, webTopY},
		{uCenter - webW*0.5, webTopY},
	})
	// Running rail head (crowned top)
	crown := headH * 0.18
	mtrkAddSweptConvexProfile(bk, path, s0, s1, [][2]float64{
		{uCenter - headW*0.46, webTopY},
		{uCenter + headW*0.46, webTopY},
		{uCenter + headW*0.5, topY - crown},
		{uCenter + headW*0.34, topY},
		{uCenter - headW*0.34, topY},
		{uCenter - headW*0.5, topY - crown},
	})
}

// mtrkAddSweptConvexProfile sweeps a CCW 2D convex polygon profile (u, y) along path from s0 to s1,
// adding outward-normal side quads and closed start/end caps.
func mtrkAddSweptConvexProfile(bk *mtrkBucket, path mtrkPath, s0, s1 float64, prof [][2]float64) {
	nProf := len(prof)
	if nProf < 3 || s1 <= s0 {
		return
	}
	steps := path.sweepSteps
	if steps < 2 {
		steps = 2
	}

	// Cumulative perimeter for continuous V-axis UV mapping around profile.
	perim := make([]float64, nProf+1)
	for i := 0; i < nProf; i++ {
		a := prof[i]
		c := prof[(i+1)%nProf]
		du, dy := c[0]-a[0], c[1]-a[1]
		perim[i+1] = perim[i] + math.Sqrt(du*du+dy*dy)
	}

	// Side faces between consecutive stations.
	for st := 0; st < steps; st++ {
		t0 := float64(st) / float64(steps)
		t1 := float64(st+1) / float64(steps)
		sa := s0 + (s1-s0)*t0
		sb := s0 + (s1-s0)*t1

		_, rightA, _ := path.Eval(sa)
		_, rightB, _ := path.Eval(sb)

		for i := 0; i < nProf; i++ {
			j := (i + 1) % nProf
			uA, yA := prof[i][0], prof[i][1]
			uB, yB := prof[j][0], prof[j][1]

			du, dy := uB-uA, yB-yA
			el := math.Sqrt(du*du + dy*dy)
			if el < 1e-12 {
				continue
			}
			// Outward 2D normal for CCW profile is (dy, -du) in (right, up).
			n2u, n2y := dy/el, -du/el

			p00 := path.MapPoint(sa, uA, yA)
			p10 := path.MapPoint(sa, uB, yB)
			p11 := path.MapPoint(sb, uB, yB)
			p01 := path.MapPoint(sb, uA, yA)

			// Compute face normal from average station right vector.
			rx := (rightA[0] + rightB[0]) * 0.5
			rz := (rightA[2] + rightB[2]) * 0.5
			nx, ny, nz := mtrkNormalize3(rx*n2u, n2y, rz*n2u)

			uv00 := [2]float64{sa, perim[i]}
			uv10 := [2]float64{sa, perim[i+1]}
			uv11 := [2]float64{sb, perim[i+1]}
			uv01 := [2]float64{sb, perim[i]}

			mtrkAddQuad(bk, p00, p10, p11, p01, [3]float64{nx, ny, nz}, uv00, uv10, uv11, uv01)
		}
	}

	// Start cap at s0 (outward normal = -tangent(s0), reversed winding).
	_, _, tang0 := path.Eval(s0)
	nStart := [3]float64{-tang0[0], -tang0[1], -tang0[2]}
	p0Start := path.MapPoint(s0, prof[0][0], prof[0][1])
	uv0Start := [2]float64{prof[0][0], prof[0][1]}
	for i := 1; i+1 < nProf; i++ {
		pa := path.MapPoint(s0, prof[i][0], prof[i][1])
		pb := path.MapPoint(s0, prof[i+1][0], prof[i+1][1])
		mtrkAddTri(bk, p0Start, pb, pa, nStart, uv0Start, [2]float64{prof[i+1][0], prof[i+1][1]}, [2]float64{prof[i][0], prof[i][1]})
	}

	// End cap at s1 (outward normal = +tangent(s1), CCW winding).
	_, _, tang1 := path.Eval(s1)
	nEnd := [3]float64{tang1[0], tang1[1], tang1[2]}
	p0End := path.MapPoint(s1, prof[0][0], prof[0][1])
	uv0End := [2]float64{prof[0][0], prof[0][1]}
	for i := 1; i+1 < nProf; i++ {
		pa := path.MapPoint(s1, prof[i][0], prof[i][1])
		pb := path.MapPoint(s1, prof[i+1][0], prof[i+1][1])
		mtrkAddTri(bk, p0End, pa, pb, nEnd, uv0End, [2]float64{prof[i][0], prof[i][1]}, [2]float64{prof[i+1][0], prof[i+1][1]})
	}
}

func mtrkLocalToWorld(origin, right, tang [3]float64, u, y, z float64) [3]float64 {
	return [3]float64{
		origin[0] + right[0]*u + tang[0]*z,
		origin[1] + y,
		origin[2] + right[2]*u + tang[2]*z,
	}
}

// mtrkAddOrientedBox adds a closed axis-aligned box in the local (right, up, tang) frame.
func mtrkAddOrientedBox(bk *mtrkBucket, origin, right, tang [3]float64, cu, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(du, dy, dz float64) [3]float64 {
		return mtrkLocalToWorld(origin, right, tang, cu+du, cy+dy, cz+dz)
	}

	// 8 corners
	c000 := pt(-hx, -hy, -hz)
	c100 := pt(hx, -hy, -hz)
	c110 := pt(hx, hy, -hz)
	c010 := pt(-hx, hy, -hz)
	c001 := pt(-hx, -hy, hz)
	c101 := pt(hx, -hy, hz)
	c111 := pt(hx, hy, hz)
	c011 := pt(-hx, hy, hz)

	up := [3]float64{0, 1, 0}
	down := [3]float64{0, -1, 0}
	negR := [3]float64{-right[0], -right[1], -right[2]}
	negT := [3]float64{-tang[0], -tang[1], -tang[2]}

	// +Z (front / +tang)
	mtrkAddQuad(bk, c001, c101, c111, c011, tang, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// -Z (back / -tang)
	mtrkAddQuad(bk, c100, c000, c010, c110, negT, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	// +X (+right)
	mtrkAddQuad(bk, c101, c100, c110, c111, right, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// -X (-right)
	mtrkAddQuad(bk, c000, c001, c011, c010, negR, [2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	// +Y (+up)
	mtrkAddQuad(bk, c011, c111, c110, c010, up, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// -Y (-up)
	mtrkAddQuad(bk, c000, c100, c101, c001, down, [2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
}

// mtrkAddBeamBetween adds a closed rectangular strut from p0 to p1 with cross-section (w x h).
func mtrkAddBeamBetween(bk *mtrkBucket, p0, p1 [3]float64, w, h float64) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if l < 1e-6 {
		return
	}
	ax, ay, az := dx/l, dy/l, dz/l
	// Choose a non-collinear reference vector to build an orthonormal basis.
	ref := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	// uAxis = normalize(ref x axis)
	ux, uy, uz := mtrkNormalize3(
		ref[1]*az-ref[2]*ay,
		ref[2]*ax-ref[0]*az,
		ref[0]*ay-ref[1]*ax,
	)
	// vAxis = axis x uAxis
	vx, vy, vz := mtrkNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	hw, hh := w*0.5, h*0.5
	corner := func(base [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			base[0] + ux*su + vx*sv,
			base[1] + uy*su + vy*sv,
			base[2] + uz*su + vz*sv,
		}
	}

	a0 := corner(p0, -hw, -hh)
	b0 := corner(p0, hw, -hh)
	c0 := corner(p0, hw, hh)
	d0 := corner(p0, -hw, hh)

	a1 := corner(p1, -hw, -hh)
	b1 := corner(p1, hw, -hh)
	c1 := corner(p1, hw, hh)
	d1 := corner(p1, -hw, hh)

	// Note: uAxis x vAxis = -axis because vAxis = axis x uAxis => u x (a x u) = a?
	// Check: (u x v) = u x (a x u) = a*(u.u) - u*(u.a) = +axis!
	// So (uAxis, vAxis, axis) is right-handed!
	// Side quads outward normals: -v, +u, +v, -u.
	mtrkAddQuad(bk, a0, b0, b1, a1, [3]float64{-vx, -vy, -vz}, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, l}, [2]float64{0, l})
	mtrkAddQuad(bk, b0, c0, c1, b1, [3]float64{ux, uy, uz}, [2]float64{0, 0}, [2]float64{h, 0}, [2]float64{h, l}, [2]float64{0, l})
	mtrkAddQuad(bk, c0, d0, d1, c1, [3]float64{vx, vy, vz}, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, l}, [2]float64{0, l})
	mtrkAddQuad(bk, d0, a0, a1, d1, [3]float64{-ux, -uy, -uz}, [2]float64{0, 0}, [2]float64{h, 0}, [2]float64{h, l}, [2]float64{0, l})
	// End caps
	mtrkAddQuad(bk, a0, d0, c0, b0, [3]float64{-ax, -ay, -az}, [2]float64{0, 0}, [2]float64{0, h}, [2]float64{w, h}, [2]float64{w, 0})
	mtrkAddQuad(bk, a1, b1, c1, d1, [3]float64{ax, ay, az}, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, h}, [2]float64{0, h})
}

// mtrkAddCylinderBetween adds a closed tapered cylinder from p0 (radius r0) to p1 (radius r1).
func mtrkAddCylinderBetween(bk *mtrkBucket, p0, p1 [3]float64, r0, r1 float64, segs int) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	l := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if l < 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/l, dy/l, dz/l
	ref := [3]float64{0, 1, 0}
	if math.Abs(ay) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mtrkNormalize3(
		ref[1]*az-ref[2]*ay,
		ref[2]*ax-ref[0]*az,
		ref[0]*ay-ref[1]*ax,
	)
	vx, vy, vz := mtrkNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	ringPt := func(base [3]float64, r, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			base[0] + (ux*c+vx*s)*r,
			base[1] + (uy*c+vy*s)*r,
			base[2] + (uz*c+vz*s)*r,
		}
	}

	dr := r0 - r1
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2.0 * math.Pi
		a1 := t1 * 2.0 * math.Pi
		am := (a0 + a1) * 0.5

		q00 := ringPt(p0, r0, a0)
		q10 := ringPt(p0, r0, a1)
		q11 := ringPt(p1, r1, a1)
		q01 := ringPt(p1, r1, a0)

		cm, sm := math.Cos(am), math.Sin(am)
		rx, ry, rz := ux*cm+vx*sm, uy*cm+vy*sm, uz*cm+vz*sm
		nx, ny, nz := mtrkNormalize3(rx*l+ax*dr, ry*l+ay*dr, rz*l+az*dr)
		// With right-handed (u, v, axis), ring goes CCW around +axis, so (q10-q00) x (q11-q00) points outward.
		mtrkAddQuad(bk, q00, q10, q11, q01, [3]float64{nx, ny, nz}, [2]float64{t0, 0}, [2]float64{t1, 0}, [2]float64{t1, l}, [2]float64{t0, l})

		// Start cap (-axis)
		mtrkAddTri(bk, p0, q10, q00, [3]float64{-ax, -ay, -az}, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		// End cap (+axis)
		mtrkAddTri(bk, p1, q01, q11, [3]float64{ax, ay, az}, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
	}
}

func mtrkAddTri(bk *mtrkBucket, a, b, c, n [3]float64, uva, uvb, uvc [2]float64) {
	// Enforce outward winding consistency with n.
	e1x, e1y, e1z := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	e2x, e2y, e2z := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	area := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if area < 1e-12 {
		return
	}
	nx, ny, nz := mtrkNormalize3(n[0], n[1], n[2])
	if cx*nx+cy*ny+cz*nz < 0 {
		b, c = c, b
		uvb, uvc = uvc, uvb
	}
	base := uint32(len(bk.positions))
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	bk.normals = append(bk.normals, nv, nv, nv)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2)
}

func mtrkAddQuad(bk *mtrkBucket, a, b, c, d, n [3]float64, uva, uvb, uvc, uvd [2]float64) {
	mtrkAddTri(bk, a, b, c, n, uva, uvb, uvc)
	mtrkAddTri(bk, a, c, d, n, uva, uvc, uvd)
}

// ---------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mtrkNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtrkCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtrkCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtrkCleanZero(v[0]), mtrkCleanZero(v[1]), mtrkCleanZero(v[2])}
}

func mtrkIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

type mtrkRNG struct {
	state uint64
}

func mtrkNewRNG(seed int64) *mtrkRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtrkRNG{state: s}
}

func (r *mtrkRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtrkRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mtrkParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mtrkSRGBToLinear(float64(r) / 255.0),
		mtrkSRGBToLinear(float64(g) / 255.0),
		mtrkSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mtrkSRGBToLinear(c float64) float64 {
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

func mtrkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtrack-*.tmp")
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
