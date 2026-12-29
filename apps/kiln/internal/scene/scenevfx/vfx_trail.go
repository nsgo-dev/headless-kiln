package scenevfx

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported game weapon/projectile trail VFX mesh types for BuildVFXTrail.
const (
	VFXTrailSlashArc         = "slash-arc"
	VFXTrailSpinVortex       = "spin-vortex"
	VFXTrailThrustCone       = "thrust-cone"
	VFXTrailProjectileRibbon = "projectile-ribbon"
	VFXTrailClawSwipe        = "claw-swipe"
	VFXTrailShockwaveRing    = "shockwave-ring"
)

// Default VFX trail parameters.
const (
	DefaultVFXTrailAngleDeg    = 150.0
	DefaultVFXTrailClawAngle   = 135.0
	DefaultVFXTrailShockAngle  = 360.0
	DefaultVFXTrailInnerRadius = 0.6
	DefaultVFXTrailOuterRadius = 1.6
	DefaultVFXTrailTurns       = 1.5
	DefaultVFXTrailVortexH     = 1.8
	DefaultVFXTrailThrustH     = 2.2
	DefaultVFXTrailClawH       = 0.5
	DefaultVFXTrailShockH      = 0.65
	DefaultVFXTrailClawBlades  = 3
	DefaultVFXTrailThrustFins  = 4
	DefaultVFXTrailSegs        = 32
	DefaultVFXTrailVortexSegs  = 64
	DefaultVFXTrailThrustSegs  = 24
	DefaultVFXTrailShockSegs   = 48
	DefaultVFXTrailHeadColor   = "#66eeff"
	DefaultVFXTrailTailColor   = "#1144ff"
	DefaultVFXTrailEmissive    = 2.5
	DefaultVFXTrailSeed        = int64(1)
)

// VFXTrailTypes returns the canonical list of supported trail VFX types.
func VFXTrailTypes() []string {
	return []string{
		VFXTrailSlashArc,
		VFXTrailSpinVortex,
		VFXTrailThrustCone,
		VFXTrailProjectileRibbon,
		VFXTrailClawSwipe,
		VFXTrailShockwaveRing,
	}
}

// VFXTrailSpec configures procedural generation of a game weapon, projectile, or impact trail VFX mesh.
type VFXTrailSpec struct {
	Type        string
	Name        string
	AngleDeg    float64
	InnerRadius *float64
	OuterRadius *float64
	TiltDeg     float64
	TwistDeg    float64
	Turns       float64
	Height      float64
	Blades      int
	Points      []math3d.Vec3
	Segments    int
	HeadColor   string
	TailColor   string
	Emissive    *float64
	WithTexture bool
	Seed        int64
}

// VFXTrailStats summarizes a generated weapon/projectile trail VFX mesh and its shader attributes.
type VFXTrailStats struct {
	Type            string    `json:"type"`
	Name            string    `json:"name"`
	Vertices        int       `json:"vertices"`
	Triangles       int       `json:"triangles"`
	Blades          int       `json:"blades"`
	Bounds          VFXBounds `json:"bounds"`
	HasUVs          bool      `json:"hasUVs"`
	HasNormals      bool      `json:"hasNormals"`
	HasTangents     bool      `json:"hasTangents"`
	HasVertexColors bool      `json:"hasVertexColors"`
	HasTexture      bool      `json:"hasTexture"`
	AlphaMin        float64   `json:"alphaMin"`
	AlphaMax        float64   `json:"alphaMax"`
	DoubleSided     bool      `json:"doubleSided"`
	Emissive        float64   `json:"emissive"`
	HeadColor       string    `json:"headColor"`
	TailColor       string    `json:"tailColor"`
}

// ParseTrailPoints parses a semicolon-separated list of "x,y,z" 3D waypoints (e.g. "0,0.2,0;0,1.1,1.5;0,0.4,3.0").
func ParseTrailPoints(raw string) ([]math3d.Vec3, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ";")
	pts := make([]math3d.Vec3, 0, len(parts))
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		coords := strings.Split(p, ",")
		if len(coords) != 3 {
			return nil, fmt.Errorf("scene: trail point %d (%q) must have 3 comma-separated coordinates x,y,z", i, p)
		}
		var v [3]float64
		for c := range 3 {
			val, err := strconv.ParseFloat(strings.TrimSpace(coords[c]), 64)
			if err != nil || !isFiniteF64(val) {
				return nil, fmt.Errorf("scene: trail point %d coordinate %d (%q) is not a finite number", i, c, coords[c])
			}
			v[c] = val
		}
		pts = append(pts, math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("scene: trail points must contain at least 2 waypoints, got %d", len(pts))
	}
	return pts, nil
}

type vfxTrailNorm struct {
	trailType   string
	name        string
	angleDeg    float64
	innerRadius float64
	outerRadius float64
	tiltDeg     float64
	twistDeg    float64
	turns       float64
	height      float64
	blades      int
	points      []math3d.Vec3
	segments    int
	headColor   string
	tailColor   string
	headLinRGB  [3]float32
	tailLinRGB  [3]float32
	headSRGB    [3]float64
	tailSRGB    [3]float64
	emissive    float64
	withTexture bool
	seed        int64
}

type vfxTrailGeo struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	vcolors   []math3d.Vec4
	indices   []uint32
	blades    int
}

// BuildVFXTrail generates a deterministic, shader-ready game weapon/projectile trail VFX mesh
// with lifetime-mapped TEXCOORD_0 (U=0 tail -> U=1 leading edge, V=0 inner -> V=1 outer),
// linear RGBA COLOR_0 gradient (alpha 0 at tail -> 1 at head), smooth normals, glTF tangents,
// double-sided emissive PBR material, and optional procedural streak/alpha-gradient PNG textures.
func BuildVFXTrail(spec VFXTrailSpec) (*sceneclothedit1.Scene, VFXTrailStats, error) {
	norm, err := normalizeVFXTrailSpec(spec)
	if err != nil {
		return nil, VFXTrailStats{}, err
	}

	var geo vfxTrailGeo
	switch norm.trailType {
	case VFXTrailSlashArc:
		geo = buildTrailSlashArc(norm)
	case VFXTrailSpinVortex:
		geo = buildTrailSpinVortex(norm)
	case VFXTrailThrustCone:
		geo = buildTrailThrustCone(norm)
	case VFXTrailProjectileRibbon:
		geo, err = buildTrailProjectileRibbon(norm)
		if err != nil {
			return nil, VFXTrailStats{}, err
		}
	case VFXTrailClawSwipe:
		geo = buildTrailClawSwipe(norm)
	case VFXTrailShockwaveRing:
		geo = buildTrailShockwaveRing(norm)
	default:
		return nil, VFXTrailStats{}, fmt.Errorf("scene: unsupported vfxtrail type %q", norm.trailType)
	}

	if norm.tiltDeg != 0 {
		tiltRad := norm.tiltDeg * math.Pi / 180.0
		for i := range geo.positions {
			geo.positions[i] = rotateVec3X(geo.positions[i], tiltRad)
			geo.normals[i] = normalizeVec3(rotateVec3X(geo.normals[i], tiltRad))
		}
	}

	mesh := render3d.Mesh{
		Positions:    geo.positions,
		Normals:      geo.normals,
		UVs:          geo.uvs,
		LinearColors: geo.vcolors,
		Indices:      geo.indices,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, VFXTrailStats{}, fmt.Errorf("scene: vfxtrail tangents: %w", err)
	}

	mat := scenemodel.Material{
		Name:        norm.name + "_mat",
		BaseColor:   math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:   0.9,
		Metallic:    0.0,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}
	if norm.withTexture {
		baseImg, emissiveImg := generateTrailStreakTextures(norm)
		mat.BaseColorTexture = &scenemodel.Texture{
			Name:    norm.name + "_streak.png",
			Image:   baseImg,
			Mipmaps: true,
			Sampler: sceneprop.DefaultClampSampler(),
		}
		if norm.emissive > 0 {
			em := float32(norm.emissive)
			mat.Emissive = math3d.Vec3{X: em, Y: em, Z: em}
			mat.EmissiveTexture = &scenemodel.Texture{
				Name:    norm.name + "_emissive.png",
				Image:   emissiveImg,
				Mipmaps: true,
				Sampler: sceneprop.DefaultClampSampler(),
			}
		}
	} else if norm.emissive > 0 {
		mat.Emissive = math3d.Vec3{
			X: float32(float64(norm.headLinRGB[0]) * norm.emissive),
			Y: float32(float64(norm.headLinRGB[1]) * norm.emissive),
			Z: float32(float64(norm.headLinRGB[2]) * norm.emissive),
		}
	}

	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(norm.name)
	if err := root.AddChild(meshNode); err != nil {
		return nil, VFXTrailStats{}, err
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     mat,
		VertexColors: geo.vcolors,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{norm.name: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: norm.name,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	bounds := computeVFXBounds(geo.positions)
	alphaMin, alphaMax := computeVFXAlphaRange(geo.vcolors)

	sc := &sceneclothedit1.Scene{
		Path:          norm.name + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: mat.Name},
	}
	stats := VFXTrailStats{
		Type:            norm.trailType,
		Name:            norm.name,
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Blades:          geo.blades,
		Bounds:          bounds,
		HasUVs:          len(mesh.UVs) == len(mesh.Positions),
		HasNormals:      len(mesh.Normals) == len(mesh.Positions),
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: len(geo.vcolors) == len(mesh.Positions),
		HasTexture:      norm.withTexture,
		AlphaMin:        scenescatter.Round6(alphaMin),
		AlphaMax:        scenescatter.Round6(alphaMax),
		DoubleSided:     mat.DoubleSided,
		Emissive:        scenescatter.Round6(norm.emissive),
		HeadColor:       norm.headColor,
		TailColor:       norm.tailColor,
	}
	return sc, stats, nil
}

func normalizeVFXTrailSpec(spec VFXTrailSpec) (vfxTrailNorm, error) {
	t := strings.ToLower(strings.TrimSpace(spec.Type))
	switch t {
	case VFXTrailSlashArc, VFXTrailSpinVortex, VFXTrailThrustCone,
		VFXTrailProjectileRibbon, VFXTrailClawSwipe, VFXTrailShockwaveRing:
	case "":
		return vfxTrailNorm{}, errors.New("scene: vfxtrail type is required (slash-arc, spin-vortex, thrust-cone, projectile-ribbon, claw-swipe or shockwave-ring)")
	default:
		return vfxTrailNorm{}, fmt.Errorf("scene: unsupported vfxtrail type %q (want slash-arc, spin-vortex, thrust-cone, projectile-ribbon, claw-swipe or shockwave-ring)", t)
	}

	name := strings.TrimSpace(spec.Name)
	if name == "" {
		name = "vfxtrail_" + strings.ReplaceAll(t, "-", "_")
	}

	headColor := strings.TrimSpace(spec.HeadColor)
	if headColor == "" {
		headColor = DefaultVFXTrailHeadColor
	}
	tailColor := strings.TrimSpace(spec.TailColor)
	if tailColor == "" {
		tailColor = DefaultVFXTrailTailColor
	}
	hr, hg, hb, _, _, err := scenelod.ParseHexColorRGBA(headColor)
	if err != nil {
		return vfxTrailNorm{}, diag.Usagef("-head-color: %v", err)
	}
	tr, tg, tb, _, _, err := scenelod.ParseHexColorRGBA(tailColor)
	if err != nil {
		return vfxTrailNorm{}, diag.Usagef("-tail-color: %v", err)
	}

	emissive := DefaultVFXTrailEmissive
	if spec.Emissive != nil {
		emissive = *spec.Emissive
	}
	if !isFiniteF64(emissive) || emissive < 0 {
		return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail emissive must be finite and >= 0, got %v", emissive)
	}
	if !isFiniteF64(spec.TiltDeg) {
		return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail tilt must be finite, got %v", spec.TiltDeg)
	}
	if !isFiniteF64(spec.TwistDeg) {
		return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail twist must be finite, got %v", spec.TwistDeg)
	}

	out := vfxTrailNorm{
		trailType:   t,
		name:        name,
		angleDeg:    spec.AngleDeg,
		tiltDeg:     spec.TiltDeg,
		twistDeg:    spec.TwistDeg,
		turns:       spec.Turns,
		height:      spec.Height,
		blades:      spec.Blades,
		points:      spec.Points,
		segments:    spec.Segments,
		headColor:   headColor,
		tailColor:   tailColor,
		headLinRGB:  [3]float32{srgbUnitToLinear(hr), srgbUnitToLinear(hg), srgbUnitToLinear(hb)},
		tailLinRGB:  [3]float32{srgbUnitToLinear(tr), srgbUnitToLinear(tg), srgbUnitToLinear(tb)},
		headSRGB:    [3]float64{hr, hg, hb},
		tailSRGB:    [3]float64{tr, tg, tb},
		emissive:    emissive,
		withTexture: spec.WithTexture,
		seed:        spec.Seed,
	}

	// Set type-specific defaults.
	switch t {
	case VFXTrailSlashArc:
		out.innerRadius = DefaultVFXTrailInnerRadius
		out.outerRadius = DefaultVFXTrailOuterRadius
		if out.angleDeg == 0 {
			out.angleDeg = DefaultVFXTrailAngleDeg
		}
		if out.segments == 0 {
			out.segments = DefaultVFXTrailSegs
		}
	case VFXTrailSpinVortex:
		out.innerRadius = 0.5
		out.outerRadius = 1.4
		if out.turns == 0 {
			out.turns = DefaultVFXTrailTurns
		}
		if out.height == 0 {
			out.height = DefaultVFXTrailVortexH
		}
		if out.segments == 0 {
			out.segments = DefaultVFXTrailVortexSegs
		}
	case VFXTrailThrustCone:
		out.innerRadius = 0.04
		out.outerRadius = 0.45
		if out.height == 0 {
			out.height = DefaultVFXTrailThrustH
		}
		if out.blades == 0 {
			out.blades = DefaultVFXTrailThrustFins
		}
		if out.segments == 0 {
			out.segments = DefaultVFXTrailThrustSegs
		}
	case VFXTrailProjectileRibbon:
		out.innerRadius = 0.0
		out.outerRadius = 0.35
		if out.segments == 0 {
			out.segments = DefaultVFXTrailSegs
		}
	case VFXTrailClawSwipe:
		out.innerRadius = 0.5
		out.outerRadius = 1.5
		if out.angleDeg == 0 {
			out.angleDeg = DefaultVFXTrailClawAngle
		}
		if out.height == 0 {
			out.height = DefaultVFXTrailClawH
		}
		if out.blades == 0 {
			out.blades = DefaultVFXTrailClawBlades
		}
		if out.segments == 0 {
			out.segments = DefaultVFXTrailSegs
		}
	case VFXTrailShockwaveRing:
		out.innerRadius = 0.6
		out.outerRadius = 1.8
		if out.angleDeg == 0 {
			out.angleDeg = DefaultVFXTrailShockAngle
		}
		if out.height == 0 {
			out.height = DefaultVFXTrailShockH
		}
		if out.segments == 0 {
			out.segments = DefaultVFXTrailShockSegs
		}
	}

	if spec.InnerRadius != nil {
		out.innerRadius = *spec.InnerRadius
	}
	if spec.OuterRadius != nil {
		out.outerRadius = *spec.OuterRadius
	}

	if !isFiniteF64(out.innerRadius) || out.innerRadius < 0 {
		return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail inner-radius must be finite and >= 0, got %v", out.innerRadius)
	}
	if !isFiniteF64(out.outerRadius) || out.outerRadius <= out.innerRadius {
		return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail outer-radius (%v) must be > inner-radius (%v)", out.outerRadius, out.innerRadius)
	}
	if out.segments < 4 {
		return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail segments must be >= 4, got %d", out.segments)
	}

	switch t {
	case VFXTrailSlashArc, VFXTrailClawSwipe, VFXTrailShockwaveRing:
		if !isFiniteF64(out.angleDeg) || out.angleDeg <= 0 || out.angleDeg > 360 {
			return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail angle must be in (0, 360], got %v", out.angleDeg)
		}
	case VFXTrailSpinVortex:
		if !isFiniteF64(out.turns) || out.turns <= 0 {
			return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail turns must be positive, got %v", out.turns)
		}
		if !isFiniteF64(out.height) || out.height <= 0 {
			return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail height must be positive, got %v", out.height)
		}
	case VFXTrailThrustCone:
		if !isFiniteF64(out.height) || out.height <= 0 {
			return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail height must be positive, got %v", out.height)
		}
		if out.blades < 0 {
			return vfxTrailNorm{}, fmt.Errorf("scene: vfxtrail blades must be >= 0, got %d", out.blades)
		}
	}
	if t == VFXTrailClawSwipe {
		if out.blades < 1 {
			return vfxTrailNorm{}, fmt.Errorf("scene: claw-swipe blades must be >= 1, got %d", out.blades)
		}
		if !isFiniteF64(out.height) || out.height < 0 {
			return vfxTrailNorm{}, fmt.Errorf("scene: claw-swipe height must be finite and >= 0, got %v", out.height)
		}
	}
	if t == VFXTrailShockwaveRing && (!isFiniteF64(out.height) || out.height < 0) {
		return vfxTrailNorm{}, fmt.Errorf("scene: shockwave-ring height must be finite and >= 0, got %v", out.height)
	}
	if t == VFXTrailProjectileRibbon && len(out.points) == 1 {
		return vfxTrailNorm{}, errors.New("scene: projectile-ribbon points must contain at least 2 waypoints")
	}

	return out, nil
}

// trailVertexColor computes linear RGBA for a vertex at lifetime u in [0,1] and width v in [0,1].
// Alpha fades monotonically from 0 at u=0 (trailing tail) to 1 at u=1 (leading edge).
func trailVertexColor(u, v float64, tailRGB, headRGB [3]float32, coreCenter bool) math3d.Vec4 {
	u = vfxClamp01(u)
	v = vfxClamp01(v)
	colorT := math.Pow(u, 0.85)
	// Slight edge highlight toward the cutting edge (v=1) or ribbon spine (v=0.5) while keeping endpoints exact.
	edgeBias := v
	if coreCenter {
		edgeBias = 1.0 - math.Abs(2.0*v-1.0)
	}
	mixT := vfxClamp01(colorT*(0.85+0.15*edgeBias) + (1.0-u)*0.0)
	if u == 0 {
		mixT = 0
	} else if u == 1 {
		mixT = 1
	}

	r := float32(float64(tailRGB[0])*(1.0-mixT) + float64(headRGB[0])*mixT)
	g := float32(float64(tailRGB[1])*(1.0-mixT) + float64(headRGB[1])*mixT)
	b := float32(float64(tailRGB[2])*(1.0-mixT) + float64(headRGB[2])*mixT)
	a := float32(math.Pow(u, 1.35))
	return math3d.Vec4{X: r, Y: g, Z: b, W: a}
}

// appendArcRibbon appends one crescent slash ribbon to geo.
func appendArcRibbon(geo *vfxTrailGeo, segs int, startRad, arcRad, innerR, outerR, yOffset, twistRad float64, tailRGB, headRGB [3]float32) {
	const acrossRows = 3 // v=0 inner, v=0.5 core, v=1 outer cutting edge
	baseVert := uint32(len(geo.positions))
	fullWidth := outerR - innerR
	minTipWidth := max(fullWidth*1e-4, 1e-5)

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := startRad + arcRad*u
		cosT, sinT := math.Cos(theta), math.Sin(theta)

		// Asymmetric crescent width taper: slender tail from u=0, full sweep belly near u~0.68, sharp point at u=1.
		taper := math.Sin(math.Pi * math.Pow(u, 1.8))
		effWidth := max(fullWidth*taper, minTipWidth)
		rOuter := outerR
		rInner := max(0.0, rOuter-effWidth)
		rMid := 0.5 * (rInner + rOuter)

		tw := twistRad * (u - 0.5)
		cosTw, sinTw := math.Cos(tw), math.Sin(tw)

		radDir := math3d.Vec3{X: float32(cosT), Y: 0, Z: float32(sinT)}
		upDir := math3d.Vec3{X: 0, Y: 1, Z: 0}
		widthDir := addVec3(scaleVec3(radDir, float32(cosTw)), scaleVec3(upDir, float32(sinTw)))
		normalDir := normalizeVec3(addVec3(scaleVec3(radDir, float32(-sinTw)), scaleVec3(upDir, float32(cosTw))))
		center := math3d.Vec3{X: float32(rMid * cosT), Y: float32(yOffset), Z: float32(rMid * sinT)}

		for j := 0; j < acrossRows; j++ {
			v := float64(j) / float64(acrossRows-1)
			offset := (v - 0.5) * effWidth
			pos := addVec3(center, scaleVec3(widthDir, float32(offset)))

			geo.positions = append(geo.positions, pos)
			geo.normals = append(geo.normals, normalDir)
			geo.uvs = append(geo.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			geo.vcolors = append(geo.vcolors, trailVertexColor(u, v, tailRGB, headRGB, false))
		}
	}

	for i := 0; i < segs; i++ {
		row0 := baseVert + uint32(i*acrossRows)
		row1 := baseVert + uint32((i+1)*acrossRows)
		for j := 0; j < acrossRows-1; j++ {
			v00 := row0 + uint32(j)
			v01 := row0 + uint32(j+1)
			v10 := row1 + uint32(j)
			v11 := row1 + uint32(j+1)
			geo.indices = append(geo.indices, v00, v10, v11, v00, v11, v01)
		}
	}
}

// buildTrailSlashArc builds a crescent sword-slash ribbon sweeping angleDeg from innerRadius to outerRadius.
func buildTrailSlashArc(norm vfxTrailNorm) vfxTrailGeo {
	var geo vfxTrailGeo
	arcRad := norm.angleDeg * math.Pi / 180.0
	twistRad := norm.twistDeg * math.Pi / 180.0
	appendArcRibbon(&geo, norm.segments, -0.5*arcRad, arcRad, norm.innerRadius, norm.outerRadius, 0, twistRad, norm.tailLinRGB, norm.headLinRGB)
	geo.blades = 1
	return geo
}

// buildTrailSpinVortex builds a 360+ degree helical whirlwind attack ribbon spiraling upward and outward.
func buildTrailSpinVortex(norm vfxTrailNorm) vfxTrailGeo {
	const acrossRows = 3
	segs := norm.segments
	totalRad := norm.turns * 2.0 * math.Pi
	twistRad := norm.twistDeg * math.Pi / 180.0
	fullWidth := norm.outerRadius - norm.innerRadius
	minTipWidth := max(fullWidth*1e-4, 1e-5)

	var geo vfxTrailGeo
	geo.blades = 1

	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := totalRad * u
		cosT, sinT := math.Cos(theta), math.Sin(theta)

		// Spiral upward and outward.
		expand := 0.65 + 0.35*u
		taper := math.Sin(math.Pi * math.Pow(u, 1.4))
		effWidth := max(fullWidth*expand*taper, minTipWidth)
		rOuter := norm.outerRadius * expand
		rInner := max(0.0, rOuter-effWidth)
		rMid := 0.5 * (rInner + rOuter)
		y := norm.height * u

		tw := twistRad * u
		cosTw, sinTw := math.Cos(tw), math.Sin(tw)

		radDir := math3d.Vec3{X: float32(cosT), Y: 0, Z: float32(sinT)}
		upDir := math3d.Vec3{X: 0, Y: 1, Z: 0}
		widthDir := addVec3(scaleVec3(radDir, float32(cosTw)), scaleVec3(upDir, float32(sinTw)))
		normalDir := normalizeVec3(addVec3(scaleVec3(radDir, float32(-sinTw)), scaleVec3(upDir, float32(cosTw))))
		center := math3d.Vec3{X: float32(rMid * cosT), Y: float32(y), Z: float32(rMid * sinT)}

		for j := 0; j < acrossRows; j++ {
			v := float64(j) / float64(acrossRows-1)
			offset := (v - 0.5) * effWidth
			pos := addVec3(center, scaleVec3(widthDir, float32(offset)))

			geo.positions = append(geo.positions, pos)
			geo.normals = append(geo.normals, normalDir)
			geo.uvs = append(geo.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			geo.vcolors = append(geo.vcolors, trailVertexColor(u, v, norm.tailLinRGB, norm.headLinRGB, false))
		}
	}

	for i := 0; i < segs; i++ {
		row0 := uint32(i * acrossRows)
		row1 := uint32((i + 1) * acrossRows)
		for j := 0; j < acrossRows-1; j++ {
			v00 := row0 + uint32(j)
			v01 := row0 + uint32(j+1)
			v10 := row1 + uint32(j)
			v11 := row1 + uint32(j+1)
			geo.indices = append(geo.indices, v00, v10, v11, v00, v11, v01)
		}
	}
	return geo
}

// buildTrailThrustCone builds a spear/lance piercing cone along +Z with streaked radial velocity-fin speed-lines.
func buildTrailThrustCone(norm vfxTrailNorm) vfxTrailGeo {
	segs := norm.segments
	radialSegs := max(16, segs)
	twistRad := norm.twistDeg * math.Pi / 180.0

	var geo vfxTrailGeo
	geo.blades = 1 + norm.blades

	coneRadius := func(u float64) float64 {
		// Sleek aerodynamic taper from outerRadius at u=0 (trailing skirt) to innerRadius at u=1 (piercing tip).
		return norm.innerRadius + (norm.outerRadius-norm.innerRadius)*math.Pow(1.0-u, 0.85)
	}

	// 1. Piercing cone shell.
	coneBase := uint32(len(geo.positions))
	stride := radialSegs + 1
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		z := norm.height * u
		r := coneRadius(u)
		// Numerical slope dr/dz for outward normal.
		du := 1e-4
		rPrev := coneRadius(vfxClamp01(u - du))
		rNext := coneRadius(vfxClamp01(u + du))
		drdz := (rNext - rPrev) / (max(vfxClamp01(u+du)-vfxClamp01(u-du), 1e-6) * norm.height)
		tw := twistRad * u

		for j := 0; j <= radialSegs; j++ {
			v := float64(j) / float64(radialSegs)
			theta := 2.0*math.Pi*v + tw
			cosT, sinT := math.Cos(theta), math.Sin(theta)

			pos := math3d.Vec3{X: float32(r * cosT), Y: float32(r * sinT), Z: float32(z)}
			n := normalizeVec3(math3d.Vec3{X: float32(cosT), Y: float32(sinT), Z: float32(-drdz)})

			geo.positions = append(geo.positions, pos)
			geo.normals = append(geo.normals, n)
			geo.uvs = append(geo.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			geo.vcolors = append(geo.vcolors, trailVertexColor(u, v, norm.tailLinRGB, norm.headLinRGB, false))
		}
	}
	for i := 0; i < segs; i++ {
		r0 := coneBase + uint32(i*stride)
		r1 := coneBase + uint32((i+1)*stride)
		for j := 0; j < radialSegs; j++ {
			v00 := r0 + uint32(j)
			v01 := r0 + uint32(j+1)
			v10 := r1 + uint32(j)
			v11 := r1 + uint32(j+1)
			geo.indices = append(geo.indices, v00, v01, v11, v00, v11, v10)
		}
	}

	// 2. Streaked radial velocity-fin speed-lines.
	rng := vfxPRNG(norm.seed)
	finSpan := max(norm.outerRadius-norm.innerRadius, 0.1)
	minFin := max(finSpan*1e-4, 1e-5)

	for f := 0; f < norm.blades; f++ {
		baseAngle := 2.0 * math.Pi * float64(f) / float64(norm.blades)
		finScale := 0.8 + 0.35*(0.5+0.5*rng.nextSigned())
		finBase := uint32(len(geo.positions))
		const finRows = 2 // v=0 inner root on cone, v=1 outer speed-line edge

		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			z := norm.height * u
			rRoot := coneRadius(u)
			finW := max(finSpan*finScale*math.Sin(math.Pi*math.Pow(u, 1.3)), minFin)
			theta := baseAngle + twistRad*u
			cosT, sinT := math.Cos(theta), math.Sin(theta)
			n := normalizeVec3(math3d.Vec3{X: float32(-sinT), Y: float32(cosT), Z: 0})

			for j := 0; j < finRows; j++ {
				v := float64(j) / float64(finRows-1)
				r := rRoot + finW*v
				pos := math3d.Vec3{X: float32(r * cosT), Y: float32(r * sinT), Z: float32(z)}
				geo.positions = append(geo.positions, pos)
				geo.normals = append(geo.normals, n)
				geo.uvs = append(geo.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
				geo.vcolors = append(geo.vcolors, trailVertexColor(u, v, norm.tailLinRGB, norm.headLinRGB, false))
			}
		}
		for i := 0; i < segs; i++ {
			r0 := finBase + uint32(i*finRows)
			r1 := finBase + uint32((i+1)*finRows)
			geo.indices = append(geo.indices, r0, r1, r1+1, r0, r1+1, r0+1)
		}
	}
	return geo
}

// buildTrailProjectileRibbon builds a crossed 2-plane (X-section) ribbon trail along a curved spline.
func buildTrailProjectileRibbon(norm vfxTrailNorm) (vfxTrailGeo, error) {
	ctrl := norm.points
	if len(ctrl) == 0 {
		ctrl = []math3d.Vec3{
			{X: 0, Y: 0.2, Z: 0.0},
			{X: 0, Y: 0.85, Z: 0.75},
			{X: 0, Y: 1.1, Z: 1.5},
			{X: 0, Y: 0.85, Z: 2.25},
			{X: 0, Y: 0.25, Z: 3.0},
		}
	}

	segs := norm.segments
	spine, err := sampleTrailSpline(ctrl, segs)
	if err != nil {
		return vfxTrailGeo{}, err
	}

	// Parallel-transport (Bishop) frames along spine to prevent Frenet flips.
	tangents := make([]math3d.Vec3, len(spine))
	normals := make([]math3d.Vec3, len(spine))
	binormals := make([]math3d.Vec3, len(spine))

	for i := range spine {
		var d math3d.Vec3
		switch {
		case i == 0:
			d = subVec3(spine[1], spine[0])
		case i == len(spine)-1:
			d = subVec3(spine[i], spine[i-1])
		default:
			d = subVec3(spine[i+1], spine[i-1])
		}
		tangents[i] = normalizeVec3(d)
	}

	refUp := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dotVec3(tangents[0], refUp))) > 0.95 {
		refUp = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	binormals[0] = normalizeVec3(crossVec3(tangents[0], refUp))
	normals[0] = normalizeVec3(crossVec3(binormals[0], tangents[0]))

	for i := 1; i < len(spine); i++ {
		tPrev, tCur := tangents[i-1], tangents[i]
		n := normals[i-1]
		// Project previous normal orthogonal to new tangent.
		proj := dotVec3(n, tCur)
		n = subVec3(n, scaleVec3(tCur, proj))
		if lenVec3(n) < 1e-5 {
			alt := math3d.Vec3{X: 0, Y: 1, Z: 0}
			if math.Abs(float64(dotVec3(tCur, alt))) > 0.95 {
				alt = math3d.Vec3{X: 1, Y: 0, Z: 0}
			}
			n = crossVec3(tCur, alt)
		}
		_ = tPrev
		normals[i] = normalizeVec3(n)
		binormals[i] = normalizeVec3(crossVec3(tCur, normals[i]))
	}

	fullWidth := norm.outerRadius - norm.innerRadius
	minTipWidth := max(fullWidth*1e-4, 1e-5)
	twistRad := norm.twistDeg * math.Pi / 180.0
	const acrossRows = 3 // v=0 edge, v=0.5 spine center, v=1 opposite edge

	var geo vfxTrailGeo
	geo.blades = 2 // crossed X-section: 2 orthogonal planes

	planeOffsets := [2]float64{math.Pi * 0.25, math.Pi * 0.75}
	for _, baseAngle := range planeOffsets {
		planeBase := uint32(len(geo.positions))
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			// Tear-drop projectile width profile: pinches to tail at u=0, fullest near u=0.82, crisp nose at u=1.
			noseTaper := 1.0
			if u > 0.82 {
				s := (u - 0.82) / 0.18
				noseTaper = 1.0 - 0.75*s*s
			}
			effWidth := max(fullWidth*math.Pow(u, 0.7)*noseTaper, minTipWidth)

			ang := baseAngle + twistRad*u
			cosA, sinA := float32(math.Cos(ang)), float32(math.Sin(ang))
			wDir := normalizeVec3(addVec3(scaleVec3(normals[i], cosA), scaleVec3(binormals[i], sinA)))
			nDir := normalizeVec3(addVec3(scaleVec3(normals[i], -sinA), scaleVec3(binormals[i], cosA)))

			for j := 0; j < acrossRows; j++ {
				v := float64(j) / float64(acrossRows-1)
				offset := (v - 0.5) * effWidth
				pos := addVec3(spine[i], scaleVec3(wDir, float32(offset)))

				geo.positions = append(geo.positions, pos)
				geo.normals = append(geo.normals, nDir)
				geo.uvs = append(geo.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
				geo.vcolors = append(geo.vcolors, trailVertexColor(u, v, norm.tailLinRGB, norm.headLinRGB, true))
			}
		}
		for i := 0; i < segs; i++ {
			r0 := planeBase + uint32(i*acrossRows)
			r1 := planeBase + uint32((i+1)*acrossRows)
			for j := 0; j < acrossRows-1; j++ {
				v00 := r0 + uint32(j)
				v01 := r0 + uint32(j+1)
				v10 := r1 + uint32(j)
				v11 := r1 + uint32(j+1)
				geo.indices = append(geo.indices, v00, v10, v11, v00, v11, v01)
			}
		}
	}
	return geo, nil
}

// buildTrailClawSwipe builds N parallel staggered curved slash ribbons.
func buildTrailClawSwipe(norm vfxTrailNorm) vfxTrailGeo {
	var geo vfxTrailGeo
	geo.blades = norm.blades
	arcRad := norm.angleDeg * math.Pi / 180.0
	twistRad := norm.twistDeg * math.Pi / 180.0
	rng := vfxPRNG(norm.seed)

	for b := 0; b < norm.blades; b++ {
		var s float64
		if norm.blades > 1 {
			s = 2.0*float64(b)/float64(norm.blades-1) - 1.0
		}
		edgeDist := math.Abs(s)
		yOff := s * (norm.height * 0.5)

		// Center blade leads slightly; outer blades stagger back and narrow slightly.
		jitter := 0.03 * rng.nextSigned()
		bladeArc := arcRad * (1.0 - 0.12*edgeDist)
		startRad := -0.5*bladeArc - edgeDist*0.14*arcRad + jitter*arcRad
		bladeOuter := norm.outerRadius * (1.0 - 0.06*edgeDist)
		widthScale := 1.0 - 0.18*edgeDist
		bladeWidth := (norm.outerRadius - norm.innerRadius) * widthScale * (0.45 / max(1.0, float64(norm.blades)*0.33))
		bladeInner := max(0.0, bladeOuter-max(bladeWidth, (norm.outerRadius-norm.innerRadius)*0.15))

		appendArcRibbon(&geo, norm.segments, startRad, bladeArc, bladeInner, bladeOuter, yOff, twistRad, norm.tailLinRGB, norm.headLinRGB)
	}
	return geo
}

// buildTrailShockwaveRing builds a ground impact ring plus an upward-flared energy skirt.
// Both components map U=0 (trailing dissipating edge, alpha=0) to U=1 (leading shock rim, alpha=1).
func buildTrailShockwaveRing(norm vfxTrailNorm) vfxTrailGeo {
	const radialRings = 6
	segs := norm.segments
	arcRad := norm.angleDeg * math.Pi / 180.0
	startRad := -0.5 * arcRad
	twistRad := norm.twistDeg * math.Pi / 180.0
	stride := segs + 1

	var geo vfxTrailGeo
	geo.blades = 2 // ground impact ring + upward-flared skirt

	// 1. Ground impact ring: u=0 inner trailing edge -> u=1 outer leading impact front.
	ringBase := uint32(len(geo.positions))
	for i := 0; i <= radialRings; i++ {
		u := float64(i) / float64(radialRings)
		r := norm.innerRadius + (norm.outerRadius-norm.innerRadius)*u
		y := 0.015 + 0.02*math.Sin(math.Pi*u)

		for j := 0; j <= segs; j++ {
			v := float64(j) / float64(segs)
			theta := startRad + arcRad*v
			cosT, sinT := math.Cos(theta), math.Sin(theta)

			pos := math3d.Vec3{X: float32(r * cosT), Y: float32(y), Z: float32(r * sinT)}
			n := math3d.Vec3{X: 0, Y: 1, Z: 0}

			geo.positions = append(geo.positions, pos)
			geo.normals = append(geo.normals, n)
			geo.uvs = append(geo.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			geo.vcolors = append(geo.vcolors, trailVertexColor(u, v, norm.tailLinRGB, norm.headLinRGB, false))
		}
	}
	for i := 0; i < radialRings; i++ {
		r0 := ringBase + uint32(i*stride)
		r1 := ringBase + uint32((i+1)*stride)
		for j := 0; j < segs; j++ {
			v00 := r0 + uint32(j)
			v01 := r0 + uint32(j+1)
			v10 := r1 + uint32(j)
			v11 := r1 + uint32(j+1)
			geo.indices = append(geo.indices, v00, v10, v11, v00, v11, v01)
		}
	}

	// 2. Upward-flared energy skirt: u=0 top dissipating lip -> u=1 ground impact rim.
	skirtBase := uint32(len(geo.positions))
	skirtH := max(norm.height, 0.05)
	flareOut := 0.25 * skirtH
	for i := 0; i <= radialRings; i++ {
		u := float64(i) / float64(radialRings)
		inv := 1.0 - u
		r := norm.outerRadius + flareOut*math.Pow(inv, 1.5)
		y := 0.015 + skirtH*math.Pow(inv, 1.25)

		// Outward skirt normal from (dr/du, dy/du).
		dr := -1.5 * flareOut * math.Pow(max(inv, 1e-4), 0.5)
		dy := -1.25 * skirtH * math.Pow(max(inv, 1e-4), 0.25)
		tw := twistRad * inv

		for j := 0; j <= segs; j++ {
			v := float64(j) / float64(segs)
			theta := startRad + arcRad*v + tw
			cosT, sinT := math.Cos(theta), math.Sin(theta)

			pos := math3d.Vec3{X: float32(r * cosT), Y: float32(y), Z: float32(r * sinT)}
			// Outward normal perpendicular to meridional tangent (dr*rad, dy*up).
			n := normalizeVec3(math3d.Vec3{X: float32(-dy * cosT), Y: float32(dr), Z: float32(-dy * sinT)})

			geo.positions = append(geo.positions, pos)
			geo.normals = append(geo.normals, n)
			geo.uvs = append(geo.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			geo.vcolors = append(geo.vcolors, trailVertexColor(u, v, norm.tailLinRGB, norm.headLinRGB, false))
		}
	}
	for i := 0; i < radialRings; i++ {
		r0 := skirtBase + uint32(i*stride)
		r1 := skirtBase + uint32((i+1)*stride)
		for j := 0; j < segs; j++ {
			v00 := r0 + uint32(j)
			v01 := r0 + uint32(j+1)
			v10 := r1 + uint32(j)
			v11 := r1 + uint32(j+1)
			geo.indices = append(geo.indices, v00, v01, v11, v00, v11, v10)
		}
	}
	return geo
}

// sampleTrailSpline evaluates a Catmull-Rom spline through ctrl and resamples it uniformly by arc length.
func sampleTrailSpline(ctrl []math3d.Vec3, segs int) ([]math3d.Vec3, error) {
	if len(ctrl) < 2 {
		return nil, errors.New("scene: trail spline requires at least 2 control points")
	}
	const oversample = 16
	denseN := (len(ctrl) - 1) * oversample
	dense := make([]math3d.Vec3, denseN+1)
	cumLen := make([]float64, denseN+1)

	getCtrl := func(idx int) math3d.Vec3 {
		if idx < 0 {
			// Extrapolate phantom start point.
			return subVec3(scaleVec3(ctrl[0], 2), ctrl[1])
		}
		if idx >= len(ctrl) {
			last := len(ctrl) - 1
			return subVec3(scaleVec3(ctrl[last], 2), ctrl[last-1])
		}
		return ctrl[idx]
	}

	idx := 0
	for seg := 0; seg < len(ctrl)-1; seg++ {
		p0 := getCtrl(seg - 1)
		p1 := getCtrl(seg)
		p2 := getCtrl(seg + 1)
		p3 := getCtrl(seg + 2)
		steps := oversample
		if seg == len(ctrl)-2 {
			steps = oversample + 1
		}
		for s := 0; s < steps; s++ {
			t := float64(s) / float64(oversample)
			pt := catmullRomVec3(p0, p1, p2, p3, t)
			dense[idx] = pt
			if idx > 0 {
				cumLen[idx] = cumLen[idx-1] + float64(lenVec3(subVec3(dense[idx], dense[idx-1])))
			}
			idx++
		}
	}

	totalLen := cumLen[len(cumLen)-1]
	if totalLen < 1e-6 {
		return nil, errors.New("scene: projectile-ribbon control points have zero total arc length")
	}

	out := make([]math3d.Vec3, segs+1)
	out[0] = dense[0]
	out[segs] = dense[len(dense)-1]
	cursor := 0
	for i := 1; i < segs; i++ {
		target := totalLen * float64(i) / float64(segs)
		for cursor < len(cumLen)-2 && cumLen[cursor+1] < target {
			cursor++
		}
		segL := cumLen[cursor+1] - cumLen[cursor]
		var frac float64
		if segL > 1e-9 {
			frac = (target - cumLen[cursor]) / segL
		}
		out[i] = lerpVec3(dense[cursor], dense[cursor+1], float32(frac))
	}
	return out, nil
}

func catmullRomVec3(p0, p1, p2, p3 math3d.Vec3, t float64) math3d.Vec3 {
	t2 := t * t
	t3 := t2 * t
	eval := func(a, b, c, d float32) float32 {
		fa, fb, fc, fd := float64(a), float64(b), float64(c), float64(d)
		return float32(0.5 * ((2.0 * fb) + (-fa+fc)*t + (2.0*fa-5.0*fb+4.0*fc-fd)*t2 + (-fa+3.0*fb-3.0*fc+fd)*t3))
	}
	return math3d.Vec3{
		X: eval(p0.X, p1.X, p2.X, p3.X),
		Y: eval(p0.Y, p1.Y, p2.Y, p3.Y),
		Z: eval(p0.Z, p1.Z, p2.Z, p3.Z),
	}
}

// generateTrailStreakTextures synthesizes deterministic 256x128 streak/alpha-gradient RGBA PNG images
// for BaseColorTexture (white streak luminance + alpha) and EmissiveTexture (tinted streak glow).
func generateTrailStreakTextures(norm vfxTrailNorm) (baseImg, emissiveImg *image.NRGBA) {
	const w, h = 256, 128
	baseImg = image.NewNRGBA(image.Rect(0, 0, w, h))
	emissiveImg = image.NewNRGBA(image.Rect(0, 0, w, h))

	rng := vfxPRNG(norm.seed ^ 0x517cc1b727220a95)
	// Generate deterministic 1D streak harmonics across V so streaks flow cleanly along U.
	const numStreaks = 12
	var freqs [numStreaks]float64
	var phases [numStreaks]float64
	var amps [numStreaks]float64
	for k := range numStreaks {
		freqs[k] = 2.0 + float64(k)*1.75
		phases[k] = rng.nextSigned() * math.Pi
		amps[k] = 1.0 / (1.0 + 0.35*float64(k))
	}

	coreCenter := norm.trailType == VFXTrailProjectileRibbon

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h-1)
		// Soft cross-ribbon edge profile.
		var edgeMask float64
		if coreCenter {
			edgeMask = math.Pow(math.Sin(math.Pi*v), 0.7)
		} else {
			// Brighter cutting edge near v=0.82..0.95, soft inner fade.
			edgeMask = math.Pow(v, 0.55) * vfxSmoothstep(0.0, 0.08, 1.0-v)
		}

		// Multi-harmonic streak profile across V.
		streakV := 0.0
		ampSum := 0.0
		for k := range numStreaks {
			wave := 0.5 + 0.5*math.Sin(v*freqs[k]*math.Pi+phases[k])
			streakV += amps[k] * math.Pow(wave, 2.2)
			ampSum += amps[k]
		}
		streakV /= ampSum

		for x := 0; x < w; x++ {
			u := float64(x) / float64(w-1)
			// Longitudinal fade: 0 at tail (u=0) -> 1 at leading edge (u=1).
			lifeFade := math.Pow(u, 1.25)
			// Subtle longitudinal wisps synchronized with V streaks.
			wisp := 0.72 + 0.28*math.Sin(u*6.0*math.Pi+v*14.0+phases[0])
			streak := vfxClamp01(0.35 + 0.65*streakV*wisp)
			// Bright leading-edge crest near u=1.
			headBoost := vfxSmoothstep(0.75, 1.0, u)
			alpha := vfxClamp01(lifeFade * (0.35 + 0.65*edgeMask) * (0.45 + 0.55*streak + 0.35*headBoost))
			lum := vfxClamp01(0.65 + 0.35*streak + 0.25*headBoost)

			lum8 := uint8(math.Round(lum * 255.0))
			a8 := uint8(math.Round(alpha * 255.0))
			baseImg.SetNRGBA(x, y, color.NRGBA{R: lum8, G: lum8, B: lum8, A: a8})

			// Emissive texture premultiplied by alpha so dark tail emits zero glow.
			ct := math.Pow(u, 0.85)
			er := (norm.tailSRGB[0]*(1.0-ct) + norm.headSRGB[0]*ct) * lum * alpha
			eg := (norm.tailSRGB[1]*(1.0-ct) + norm.headSRGB[1]*ct) * lum * alpha
			eb := (norm.tailSRGB[2]*(1.0-ct) + norm.headSRGB[2]*ct) * lum * alpha
			emissiveImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(vfxClamp01(er) * 255.0)),
				G: uint8(math.Round(vfxClamp01(eg) * 255.0)),
				B: uint8(math.Round(vfxClamp01(eb) * 255.0)),
				A: 255,
			})
		}
	}
	return baseImg, emissiveImg
}

func rotateVec3X(v math3d.Vec3, rad float64) math3d.Vec3 {
	c, s := math.Cos(rad), math.Sin(rad)
	y := float64(v.Y)*c - float64(v.Z)*s
	z := float64(v.Y)*s + float64(v.Z)*c
	return math3d.Vec3{X: v.X, Y: float32(y), Z: float32(z)}
}

func addVec3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func subVec3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func scaleVec3(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func lerpVec3(a, b math3d.Vec3, t float32) math3d.Vec3 {
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*t,
		Y: a.Y + (b.Y-a.Y)*t,
		Z: a.Z + (b.Z-a.Z)*t,
	}
}

func dotVec3(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func crossVec3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func lenVec3(a math3d.Vec3) float32 {
	return float32(math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z)))
}

func normalizeVec3(a math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(a.X*a.X + a.Y*a.Y + a.Z*a.Z))
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: a.X * inv, Y: a.Y * inv, Z: a.Z * inv}
}
