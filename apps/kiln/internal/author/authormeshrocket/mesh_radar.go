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
	mrdrDefaultStyle     = "dish"
	mrdrDefaultYaw       = 0.0
	mrdrDefaultElevation = 35.0

	mrdrMinRadius    = 0.15
	mrdrMaxRadius    = 25.0
	mrdrMinYaw       = -180.0
	mrdrMaxYaw       = 180.0
	mrdrMinElevation = 0.0
	mrdrMaxElevation = 85.0

	mrdrEmissiveScale = float32(2.8)
)

// MeshRadarOptions configures BuildMeshRadar and WriteMeshRadarGLB for
// procedural parabolic satellite dishes, military surveillance radar arrays,
// naval ship scanners, rooftop uplink dishes, and deep-space radio telescopes.
type MeshRadarOptions struct {
	// Style selects the radar archetype:
	// dish, military, naval, rooftop, or observatory (default "dish").
	Style string
	// Radius is the dish radius or scanner half-width in meters.
	// When 0, uses the style default (dish/military 1.5, naval 0.85, rooftop 0.45, observatory 4.0).
	Radius float64
	// Yaw is the azimuth rotation angle in degrees (default 0, range [-180, 180]).
	Yaw float64
	// Elevation is the dish pitch tilt angle in degrees (default 35, range [0, 85]).
	Elevation float64
	// DishColor overrides the reflector/scanner base color in #RRGGBB hex (empty uses style default).
	DishColor string
	// BaseColor overrides the pedestal/pier base color in #RRGGBB hex (empty uses style default).
	BaseColor string
	// AccentColor overrides the trim/feed-horn/counterweight accent color in #RRGGBB hex (empty uses style default).
	AccentColor string
}

// DefaultMeshRadarOptions returns the default options for BuildMeshRadar and WriteMeshRadarGLB.
func DefaultMeshRadarOptions() MeshRadarOptions {
	return MeshRadarOptions{
		Style:     mrdrDefaultStyle,
		Radius:    0,
		Yaw:       mrdrDefaultYaw,
		Elevation: mrdrDefaultElevation,
	}
}

// MeshRadarStyleDefaultRadius returns the default dish radius / scanner half-width
// in meters for a given radar style.
func MeshRadarStyleDefaultRadius(style string) float64 {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "rooftop":
		return 0.45
	case "naval":
		return 0.85
	case "observatory":
		return 4.0
	case "military":
		return 1.5
	default: // dish
		return 1.5
	}
}

// MeshRadarReport summarizes a BuildMeshRadar or WriteMeshRadarGLB run.
type MeshRadarReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Radius      float64    `json:"radius"`
	Yaw         float64    `json:"yaw"`
	Elevation   float64    `json:"elevation"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mrdrNormalizedOpts struct {
	style       string
	radius      float64
	yaw         float64
	elevation   float64
	dishColor   [3]float64
	baseColor   [3]float64
	accentColor [3]float64
	beaconColor [3]float64
}

func mrdrStyleDefaultColors(style string) (dishHex, baseHex, accentHex, beaconHex string) {
	switch style {
	case "military":
		return "#6b705c", "#4b5043", "#c98a2c", "#ff2a1f"
	case "naval":
		return "#e2e6ea", "#6c7680", "#d94e28", "#ff3024"
	case "rooftop":
		return "#c8cdd2", "#4c5258", "#2d9cdb", "#ff2a2a"
	case "observatory":
		return "#eceff2", "#7a7e82", "#3a6ea5", "#24e0ff"
	default: // dish
		return "#e6e9ec", "#5e646b", "#d1492f", "#ff2e24"
	}
}

func mrdrNormalizeOptions(opts MeshRadarOptions) (mrdrNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mrdrDefaultStyle
	}
	switch style {
	case "dish", "military", "naval", "rooftop", "observatory":
	default:
		return mrdrNormalizedOpts{}, fmt.Errorf("gen mesh radar: style must be dish, military, naval, rooftop, or observatory, got %q", opts.Style)
	}

	radius := opts.Radius
	if radius == 0 {
		radius = MeshRadarStyleDefaultRadius(style)
	}
	if !mrdrIsFinite(radius) || radius < mrdrMinRadius || radius > mrdrMaxRadius {
		return mrdrNormalizedOpts{}, fmt.Errorf("gen mesh radar: radius must be finite and in [%v, %v], got %v", mrdrMinRadius, mrdrMaxRadius, radius)
	}
	if !mrdrIsFinite(opts.Yaw) || opts.Yaw < mrdrMinYaw || opts.Yaw > mrdrMaxYaw {
		return mrdrNormalizedOpts{}, fmt.Errorf("gen mesh radar: yaw must be finite and in [%v, %v], got %v", mrdrMinYaw, mrdrMaxYaw, opts.Yaw)
	}
	if !mrdrIsFinite(opts.Elevation) || opts.Elevation < mrdrMinElevation || opts.Elevation > mrdrMaxElevation {
		return mrdrNormalizedOpts{}, fmt.Errorf("gen mesh radar: elevation must be finite and in [%v, %v], got %v", mrdrMinElevation, mrdrMaxElevation, opts.Elevation)
	}

	defDish, defBase, defAccent, defBeacon := mrdrStyleDefaultColors(style)
	dishHex := strings.TrimSpace(opts.DishColor)
	if dishHex == "" {
		dishHex = defDish
	}
	baseHex := strings.TrimSpace(opts.BaseColor)
	if baseHex == "" {
		baseHex = defBase
	}
	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = defAccent
	}

	dishCol, err := mrdrParseHexRGBLinear(dishHex)
	if err != nil {
		return mrdrNormalizedOpts{}, diag.Usagef("-dish-color: %v", err)
	}
	baseCol, err := mrdrParseHexRGBLinear(baseHex)
	if err != nil {
		return mrdrNormalizedOpts{}, diag.Usagef("-base-color: %v", err)
	}
	accentCol, err := mrdrParseHexRGBLinear(accentHex)
	if err != nil {
		return mrdrNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}
	beaconCol, err := mrdrParseHexRGBLinear(defBeacon)
	if err != nil {
		return mrdrNormalizedOpts{}, fmt.Errorf("gen mesh radar: beacon-color: %w", err)
	}

	return mrdrNormalizedOpts{
		style:       style,
		radius:      radius,
		yaw:         opts.Yaw,
		elevation:   opts.Elevation,
		dishColor:   dishCol,
		baseColor:   baseCol,
		accentColor: accentCol,
		beaconColor: beaconCol,
	}, nil
}

// BuildMeshRadar procedurally constructs a multi-material radar/dish prop as a scenemodel.Built.
func BuildMeshRadar(opts MeshRadarOptions) (*scenemodel.Built, MeshRadarReport, error) {
	cfg, err := mrdrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshRadarReport{}, err
	}

	b := mrdrNewBuilder(cfg)
	switch cfg.style {
	case "dish":
		mrdrBuildDish(b, cfg)
	case "military":
		mrdrBuildMilitary(b, cfg)
	case "naval":
		mrdrBuildNaval(b, cfg)
	case "rooftop":
		mrdrBuildRooftop(b, cfg)
	case "observatory":
		mrdrBuildObservatory(b, cfg)
	}

	return b.Finalize(cfg)
}

// WriteMeshRadarGLB generates a procedural radar/dish prop and writes it atomically to outPath.
func WriteMeshRadarGLB(outPath string, opts MeshRadarOptions) (MeshRadarReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshRadarReport{}, errors.New("gen mesh radar: output path is required")
	}

	built, rep, err := BuildMeshRadar(opts)
	if err != nil {
		return MeshRadarReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRadarReport{}, fmt.Errorf("gen mesh radar: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRadarReport{}, fmt.Errorf("gen mesh radar: mkdir: %w", err)
	}
	if err := mrdrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRadarReport{}, fmt.Errorf("gen mesh radar: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mrdrMatSlot int

const (
	mrdrMatDish mrdrMatSlot = iota
	mrdrMatBase
	mrdrMatSteel
	mrdrMatAccent
	mrdrMatBeacon
	mrdrMatCount
)

type mrdrBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mrdrBuilder struct {
	buckets [mrdrMatCount]*mrdrBucket
}

func mrdrNewBuilder(cfg mrdrNormalizedOpts) *mrdrBuilder {
	steelCol := [3]float64{
		mrdrSRGBToLinear(0.28),
		mrdrSRGBToLinear(0.30),
		mrdrSRGBToLinear(0.33),
	}
	if cfg.style == "military" {
		steelCol = [3]float64{
			mrdrSRGBToLinear(0.22),
			mrdrSRGBToLinear(0.24),
			mrdrSRGBToLinear(0.21),
		}
	}

	baseRough := float32(0.72)
	baseMetal := float32(0.25)
	if cfg.style == "observatory" {
		baseRough = 0.88
		baseMetal = 0.05
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32, emissive bool) *mrdrBucket {
		mat := scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(col[0]),
				Y: float32(col[1]),
				Z: float32(col[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
		if emissive {
			mat.Emissive = math3d.Vec3{
				X: float32(col[0]) * mrdrEmissiveScale,
				Y: float32(col[1]) * mrdrEmissiveScale,
				Z: float32(col[2]) * mrdrEmissiveScale,
			}
		}
		return &mrdrBucket{
			name:     name,
			material: mat,
		}
	}

	b := &mrdrBuilder{}
	b.buckets[mrdrMatDish] = makeBucket("radar_dish", cfg.dishColor, 0.44, 0.14, false)
	b.buckets[mrdrMatBase] = makeBucket("radar_base", cfg.baseColor, baseRough, baseMetal, false)
	b.buckets[mrdrMatSteel] = makeBucket("radar_steel", steelCol, 0.36, 0.84, false)
	b.buckets[mrdrMatAccent] = makeBucket("radar_accent", cfg.accentColor, 0.46, 0.22, false)
	b.buckets[mrdrMatBeacon] = makeBucket("radar_beacon", cfg.beaconColor, 0.20, 0.05, true)
	return b
}

func (b *mrdrBuilder) Finalize(cfg mrdrNormalizedOpts) (*scenemodel.Built, MeshRadarReport, error) {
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
		return nil, MeshRadarReport{}, errors.New("gen mesh radar: generated empty geometry")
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
		if bk.material.Emissive.X > 0 || bk.material.Emissive.Y > 0 || bk.material.Emissive.Z > 0 {
			hasEmissive = true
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
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   authorwinding.WithArea(bk.positions, bk.indices),
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("radar")
	if err := root.AddChild(node); err != nil {
		return nil, MeshRadarReport{}, fmt.Errorf("gen mesh radar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"radar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "radar",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshRadarReport{
		Style:       cfg.style,
		Radius:      cfg.radius,
		Yaw:         cfg.yaw,
		Elevation:   cfg.elevation,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   matNames,
		BoundsMin:   mrdrCleanVec3(bMin),
		BoundsMax:   mrdrCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Dish (Classic Parabolic Satellite Communications Dish)
// ---------------------------------------------------------------------------

func mrdrBuildDish(b *mrdrBuilder, cfg mrdrNormalizedOpts) {
	r := cfg.radius
	yawRad := mrdrDegToRad(cfg.yaw)
	elevRad := mrdrDegToRad(cfg.elevation)

	// Grounded circular foundation plinth + bolted flange.
	plinthR := r * 0.48
	plinthH := r * 0.12
	mrdrAddCylinder(b.buckets[mrdrMatBase], mrdrIdentityXform(), 0, plinthH, plinthR*1.08, plinthR, 12)
	mrdrAddCylinder(b.buckets[mrdrMatSteel], mrdrIdentityXform(), plinthH, plinthH+r*0.04, plinthR*0.86, plinthR*0.84, 16)
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2.0 * math.Pi / 8.0)
		bx := math.Cos(ang) * plinthR * 0.74
		bz := math.Sin(ang) * plinthR * 0.74
		mrdrAddCylinderAt(b.buckets[mrdrMatSteel], mrdrIdentityXform(), bx, plinthH+r*0.04, bz, r*0.025, r*0.035, 6)
	}

	// Pedestal column rising to azimuth bearing ring.
	pedTop := plinthH + r*0.72
	pedR := r * 0.24
	mrdrAddCylinder(b.buckets[mrdrMatBase], mrdrIdentityXform(), plinthH+r*0.04, pedTop, pedR*1.12, pedR, 16)
	mrdrAddCylinder(b.buckets[mrdrMatSteel], mrdrIdentityXform(), pedTop, pedTop+r*0.07, pedR*1.28, pedR*1.28, 16)

	// Azimuth-rotated yoke cradle.
	yokeBaseY := pedTop + r*0.07
	pivotY := yokeBaseY + r*0.48
	yawXf := mrdrYawXform(yawRad, [3]float64{0, 0, 0})

	// Yoke crossbar and twin upright trunnion arms.
	yokeSpan := r * 0.56
	armThick := r * 0.10
	mrdrAddBox(b.buckets[mrdrMatSteel], yawXf, [3]float64{0, yokeBaseY + r*0.07, 0}, [3]float64{yokeSpan * 2.0, r * 0.14, r * 0.26})
	for _, side := range []float64{-1, 1} {
		ax := side * (yokeSpan - armThick*0.5)
		mrdrAddBox(b.buckets[mrdrMatSteel], yawXf, [3]float64{ax, (yokeBaseY + r*0.14 + pivotY + r*0.08) * 0.5, 0}, [3]float64{armThick, pivotY - yokeBaseY - r*0.06, r * 0.22})
		// Trunnion bearing cap.
		mrdrAddTube(b.buckets[mrdrMatAccent], yawXf, [3]float64{ax - side*armThick*0.65, pivotY, 0}, [3]float64{ax + side*armThick*0.65, pivotY, 0}, r*0.09, 12)
	}
	// Azimuth drive motor housing and glowing status beacon on yoke side.
	mrdrAddBox(b.buckets[mrdrMatAccent], yawXf, [3]float64{0, yokeBaseY + r*0.16, -r * 0.20}, [3]float64{r * 0.34, r * 0.18, r * 0.22})
	beaconPos := [3]float64{yokeSpan - armThick*0.5, pivotY + r*0.14, 0}
	mrdrAddCylinderAt(b.buckets[mrdrMatSteel], yawXf, beaconPos[0], pivotY+r*0.08, beaconPos[2], r*0.03, r*0.06, 8)
	mrdrAddSphere(b.buckets[mrdrMatBeacon], yawXf, beaconPos, r*0.045, 10, 6)

	// Elevation-and-yaw-rotated parabolic dish assembly.
	dishXf := mrdrAimXform(yawRad, elevRad, [3]float64{0, pivotY, 0})
	depth := r * 0.34
	thickness := r * 0.045
	dishZOff := r * 0.16

	// Parabolic lathe reflector shell (concave front, convex back, outer rim).
	mrdrAddParabolicDish(b.buckets[mrdrMatDish], dishXf, r, r, depth, thickness, dishZOff, 28, 8)

	// Rear structural backing hub & 8 radial steel stiffening ribs.
	mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, [3]float64{0, 0, -r * 0.06}, [3]float64{0, 0, dishZOff + 0.01}, r*0.24, 16)
	mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, [3]float64{-yokeSpan * 0.92, 0, 0}, [3]float64{yokeSpan * 0.92, 0, 0}, r*0.06, 12)
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2.0 * math.Pi / 8.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * r * 0.20, sa * r * 0.20, dishZOff - thickness*0.6}
		p1 := [3]float64{ca * r * 0.94, sa * r * 0.94, dishZOff + depth*0.94*0.94 - thickness*0.8}
		mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, p0, p1, r*0.024, 6)
	}
	// Rear circular stiffening ring at 58% radius.
	ringR := r * 0.58
	ringZ := dishZOff + depth*0.58*0.58 - thickness*1.15
	mrdrAddTorusRingZ(b.buckets[mrdrMatSteel], dishXf, ringR, r*0.022, ringZ, 20, 6)

	// 3-strut focal feed-horn tripod + waveguide feed horn + accent radome cap.
	focalZ := dishZOff + r*r/(4.0*depth)
	if focalZ > dishZOff+r*0.95 {
		focalZ = dishZOff + r*0.95
	}
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2.0*math.Pi/3.0) + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		basePt := [3]float64{ca * r * 0.88, sa * r * 0.88, dishZOff + depth*0.88*0.88}
		tipPt := [3]float64{ca * r * 0.08, sa * r * 0.08, focalZ}
		mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, basePt, tipPt, r*0.020, 6)
	}
	mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, [3]float64{0, 0, focalZ - r*0.10}, [3]float64{0, 0, focalZ + r*0.08}, r*0.095, 12)
	mrdrAddConeZ(b.buckets[mrdrMatAccent], dishXf, focalZ+r*0.08, focalZ+r*0.17, r*0.092, r*0.025, 12)
	mrdrAddTube(b.buckets[mrdrMatAccent], dishXf, [3]float64{0, 0, focalZ - r*0.16}, [3]float64{0, 0, focalZ - r*0.10}, r*0.065, 10)
}

// ---------------------------------------------------------------------------
// Style 2: Military (Rotating Wide Curved-Mesh Air-Defense Surveillance Radar)
// ---------------------------------------------------------------------------

func mrdrBuildMilitary(b *mrdrBuilder, cfg mrdrNormalizedOpts) {
	r := cfg.radius // scanner half-width
	yawRad := mrdrDegToRad(cfg.yaw)
	elevRad := mrdrDegToRad(cfg.elevation)

	// Heavy armored octagonal base plinth with beveled skirt.
	baseR := r * 0.62
	baseH := r * 0.34
	mrdrAddCylinder(b.buckets[mrdrMatBase], mrdrIdentityXform(), 0, baseH*0.65, baseR*1.10, baseR*1.04, 8)
	mrdrAddCylinder(b.buckets[mrdrMatBase], mrdrIdentityXform(), baseH*0.65, baseH, baseR*1.04, baseR*0.78, 8)
	// Armor skirt ribs around octagon.
	for i := 0; i < 8; i++ {
		ang := float64(i) * (2.0 * math.Pi / 8.0)
		rx := math.Cos(ang) * baseR * 0.96
		rz := math.Sin(ang) * baseR * 0.96
		mrdrAddBox(b.buckets[mrdrMatSteel], mrdrYawXform(ang, [3]float64{rx, baseH * 0.36, rz}), [3]float64{0, 0, 0}, [3]float64{r * 0.08, baseH * 0.60, r * 0.09})
	}

	// Octagonal turntable collar + azimuth gear ring.
	turnTop := baseH + r*0.36
	mrdrAddCylinder(b.buckets[mrdrMatSteel], mrdrIdentityXform(), baseH, baseH+r*0.09, baseR*0.72, baseR*0.72, 16)
	yawXf := mrdrYawXform(yawRad, [3]float64{0, 0, 0})
	mrdrAddCylinder(b.buckets[mrdrMatBase], yawXf, baseH+r*0.09, turnTop, baseR*0.64, baseR*0.56, 8)

	// Central armored mast + elevation trunnion head.
	pivotY := turnTop + r*0.44
	mrdrAddBox(b.buckets[mrdrMatSteel], yawXf, [3]float64{0, (turnTop + pivotY) * 0.5, 0}, [3]float64{r * 0.34, pivotY - turnTop, r * 0.32})
	mrdrAddTube(b.buckets[mrdrMatSteel], yawXf, [3]float64{-r * 0.52, pivotY, 0}, [3]float64{r * 0.52, pivotY, 0}, r*0.075, 12)

	// Twin side counterweights on outrigger arms with accent warning bands.
	cwY := turnTop + r*0.24
	for _, side := range []float64{-1, 1} {
		mrdrAddTube(b.buckets[mrdrMatSteel], yawXf, [3]float64{side * r * 0.16, cwY, -r * 0.12}, [3]float64{side * r * 0.58, cwY, -r * 0.34}, r*0.045, 8)
		mrdrAddBox(b.buckets[mrdrMatBase], yawXf, [3]float64{side * r * 0.62, cwY, -r * 0.38}, [3]float64{r * 0.24, r * 0.22, r * 0.28})
		mrdrAddBox(b.buckets[mrdrMatAccent], yawXf, [3]float64{side * r * 0.62, cwY + r*0.08, -r * 0.38}, [3]float64{r * 0.25, r * 0.05, r * 0.29})
	}

	// Aviation obstruction beacon atop rear mast post.
	mrdrAddCylinderAt(b.buckets[mrdrMatSteel], yawXf, 0, pivotY+r*0.06, -r*0.26, r*0.025, r*0.28, 8)
	mrdrAddSphere(b.buckets[mrdrMatBeacon], yawXf, [3]float64{0, pivotY + r*0.36, -r * 0.26}, r*0.05, 10, 6)

	// Elevation-and-yaw-rotated wide curved surveillance radar array bar.
	arrayXf := mrdrAimXform(yawRad, elevRad, [3]float64{0, pivotY, 0})
	halfW := r
	halfH := r * 0.42
	curveDepth := r * 0.28
	zOff := r * 0.14

	// Curved parabolic-cylindrical back frame + slatted mesh bars.
	// Horizontal curved ribs (7 rows).
	const hCols = 16
	const hRows = 7
	for row := 0; row < hRows; row++ {
		v := -1.0 + 2.0*float64(row)/float64(hRows-1)
		y := v * halfH
		barR := r * 0.022
		mat := mrdrMatDish
		if row == 0 || row == hRows-1 {
			barR = r * 0.036
			mat = mrdrMatSteel
		}
		for col := 0; col < hCols; col++ {
			u0 := -1.0 + 2.0*float64(col)/float64(hCols)
			u1 := -1.0 + 2.0*float64(col+1)/float64(hCols)
			p0 := [3]float64{u0 * halfW, y, zOff + curveDepth*(0.75*u0*u0+0.25*v*v)}
			p1 := [3]float64{u1 * halfW, y, zOff + curveDepth*(0.75*u1*u1+0.25*v*v)}
			mrdrAddTube(b.buckets[mat], arrayXf, p0, p1, barR, 6)
		}
	}

	// Vertical curved mesh slats (13 columns).
	const vCols = 13
	const vSegs = 6
	for col := 0; col < vCols; col++ {
		u := -1.0 + 2.0*float64(col)/float64(vCols-1)
		x := u * halfW
		barR := r * 0.018
		mat := mrdrMatDish
		if col == 0 || col == vCols-1 || col == vCols/2 {
			barR = r * 0.032
			mat = mrdrMatSteel
		}
		for s := 0; s < vSegs; s++ {
			v0 := -1.0 + 2.0*float64(s)/float64(vSegs)
			v1 := -1.0 + 2.0*float64(s+1)/float64(vSegs)
			p0 := [3]float64{x, v0 * halfH, zOff + curveDepth*(0.75*u*u+0.25*v0*v0)}
			p1 := [3]float64{x, v1 * halfH, zOff + curveDepth*(0.75*u*u+0.25*v1*v1)}
			mrdrAddTube(b.buckets[mat], arrayXf, p0, p1, barR, 6)
		}
	}

	// Solid accent IFF bar mounted along the top edge.
	mrdrAddBox(b.buckets[mrdrMatAccent], arrayXf, [3]float64{0, halfH + r*0.09, zOff + curveDepth*0.20}, [3]float64{halfW * 0.90, r * 0.09, r * 0.08})

	// Rear triangular bracing trusses from central pivot spine to reflector wings.
	spineBack := [3]float64{0, 0, -r * 0.14}
	mrdrAddBox(b.buckets[mrdrMatSteel], arrayXf, [3]float64{0, 0, zOff * 0.15}, [3]float64{r * 0.36, halfH * 1.1, r * 0.24})
	for _, u := range []float64{-0.85, -0.45, 0.45, 0.85} {
		for _, v := range []float64{-0.85, 0.85} {
			anchor := [3]float64{u * halfW, v * halfH, zOff + curveDepth*(0.75*u*u+0.25*v*v)}
			mrdrAddTube(b.buckets[mrdrMatSteel], arrayXf, spineBack, anchor, r*0.024, 6)
		}
	}

	// Forward dipole feed boom extending from center of array.
	boomTip := [3]float64{0, 0, zOff + r*0.62}
	mrdrAddTube(b.buckets[mrdrMatSteel], arrayXf, [3]float64{0, 0, zOff}, boomTip, r*0.032, 8)
	mrdrAddTube(b.buckets[mrdrMatSteel], arrayXf, [3]float64{0, -halfH * 0.72, zOff + curveDepth*0.13}, boomTip, r*0.018, 6)
	mrdrAddBox(b.buckets[mrdrMatAccent], arrayXf, boomTip, [3]float64{r * 0.20, r * 0.12, r * 0.14})
}

// ---------------------------------------------------------------------------
// Style 3: Naval (Compact Ship-Bridge Rotating T-Bar Marine Navigation Scanner)
// ---------------------------------------------------------------------------

func mrdrBuildNaval(b *mrdrBuilder, cfg mrdrNormalizedOpts) {
	r := cfg.radius // T-bar half-width
	yawRad := mrdrDegToRad(cfg.yaw)
	// Marine navigation T-bars stay near horizontal, with subtle pitch response to -elev.
	pitchRad := mrdrDegToRad(cfg.elevation * 0.15)

	// Flanged deck-mount circular steel baseplate with bolt lugs.
	flangeR := r * 0.38
	flangeH := r * 0.06
	mrdrAddCylinder(b.buckets[mrdrMatSteel], mrdrIdentityXform(), 0, flangeH, flangeR, flangeR, 16)
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2.0 * math.Pi / 6.0)
		mrdrAddCylinderAt(b.buckets[mrdrMatSteel], mrdrIdentityXform(), math.Cos(ang)*flangeR*0.80, flangeH, math.Sin(ang)*flangeR*0.80, r*0.025, r*0.03, 6)
	}

	// Tapered cylindrical mast pedestal + cable conduit + junction box.
	mastTop := flangeH + r*0.86
	mrdrAddCylinder(b.buckets[mrdrMatBase], mrdrIdentityXform(), flangeH, mastTop, r*0.18, r*0.13, 16)
	mrdrAddCylinder(b.buckets[mrdrMatSteel], mrdrIdentityXform(), mastTop-r*0.05, mastTop+r*0.04, r*0.22, r*0.22, 16)
	// Side cable conduit and junction box.
	mrdrAddCylinderAt(b.buckets[mrdrMatSteel], mrdrIdentityXform(), r*0.18, flangeH, 0, r*0.022, mastTop-flangeH-r*0.06, 8)
	mrdrAddBox(b.buckets[mrdrMatBase], mrdrIdentityXform(), [3]float64{r * 0.20, flangeH + r*0.34, 0}, [3]float64{r * 0.12, r * 0.18, r * 0.14})

	// Scanner motor/gearbox housing atop mast.
	gearBase := mastTop + r*0.04
	gearH := r * 0.26
	mrdrAddBox(b.buckets[mrdrMatBase], mrdrIdentityXform(), [3]float64{0, gearBase + gearH*0.5, 0}, [3]float64{r * 0.34, gearH, r * 0.36})
	// Accent trim stripe on gearbox.
	mrdrAddBox(b.buckets[mrdrMatAccent], mrdrIdentityXform(), [3]float64{0, gearBase + gearH*0.5, 0}, [3]float64{r * 0.355, gearH * 0.22, r * 0.375})
	// Side status beacon on mast collar.
	mrdrAddCylinderAt(b.buckets[mrdrMatSteel], mrdrIdentityXform(), -r*0.20, gearBase+gearH*0.65, 0, r*0.022, r*0.14, 8)
	mrdrAddSphere(b.buckets[mrdrMatBeacon], mrdrIdentityXform(), [3]float64{-r * 0.20, gearBase + gearH*0.65 + r*0.16, 0}, r*0.042, 10, 6)

	// Rotating rotary shaft + T-bar marine waveguide scanner.
	pivotY := gearBase + gearH + r*0.12
	mrdrAddCylinder(b.buckets[mrdrMatSteel], mrdrIdentityXform(), gearBase+gearH, pivotY, r*0.085, r*0.085, 14)

	barXf := mrdrAimXform(yawRad, pitchRad, [3]float64{0, pivotY, 0})
	// Central rotary collar.
	mrdrAddBox(b.buckets[mrdrMatSteel], barXf, [3]float64{0, 0, 0}, [3]float64{r * 0.26, r * 0.12, r * 0.18})
	// Tapered aerodynamic T-bar wings (left and right).
	barH := r * 0.13
	barD := r * 0.16
	mrdrAddTaperedBarX(b.buckets[mrdrMatDish], barXf, -r*0.92, r*0.92, barH, barD, 0.72)
	// Front slotted-waveguide dark face strip.
	mrdrAddBox(b.buckets[mrdrMatSteel], barXf, [3]float64{0, 0, barD * 0.48}, [3]float64{r * 1.62, barH * 0.42, r * 0.02})
	// Accent wingtip end caps.
	for _, side := range []float64{-1, 1} {
		mrdrAddBox(b.buckets[mrdrMatAccent], barXf, [3]float64{side * r * 0.96, 0, 0}, [3]float64{r * 0.09, barH * 0.74, barD * 0.74})
	}
}

// ---------------------------------------------------------------------------
// Style 4: Rooftop (Compact Urban Residential/Cyberpunk Offset Parabolic Dish)
// ---------------------------------------------------------------------------

func mrdrBuildRooftop(b *mrdrBuilder, cfg mrdrNormalizedOpts) {
	r := cfg.radius
	yawRad := mrdrDegToRad(cfg.yaw)
	elevRad := mrdrDegToRad(cfg.elevation)

	// Grounded rectangular steel mounting footplate with 4 anchor bolts.
	plateW := r * 0.56
	plateD := r * 0.56
	plateH := r * 0.055
	mrdrAddBox(b.buckets[mrdrMatBase], mrdrIdentityXform(), [3]float64{0, plateH * 0.5, 0}, [3]float64{plateW, plateH, plateD})
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mrdrAddCylinderAt(b.buckets[mrdrMatSteel], mrdrIdentityXform(), sx*plateW*0.36, plateH, sz*plateD*0.36, r*0.024, r*0.032, 6)
		}
	}

	// Angled L-bracket mast: lower stub, angled arm, gusset brace, vertical upper mast.
	pipeR := r * 0.075
	p0 := [3]float64{0, plateH, 0}
	p1 := [3]float64{0, plateH + r*0.30, -r * 0.16}
	p2 := [3]float64{0, plateH + r*0.92, -r * 0.16}
	mrdrAddTube(b.buckets[mrdrMatBase], mrdrIdentityXform(), p0, p1, pipeR, 12)
	mrdrAddSphere(b.buckets[mrdrMatSteel], mrdrIdentityXform(), p1, pipeR*1.12, 10, 6)
	mrdrAddTube(b.buckets[mrdrMatBase], mrdrIdentityXform(), p1, p2, pipeR, 12)
	// Diagonal gusset brace.
	mrdrAddTube(b.buckets[mrdrMatSteel], mrdrIdentityXform(), [3]float64{0, plateH + r*0.02, -r * 0.22}, [3]float64{0, plateH + r*0.54, -r * 0.16}, pipeR*0.55, 8)
	// Weatherproof coaxial junction box + glowing status LED on mast.
	mrdrAddBox(b.buckets[mrdrMatBase], mrdrIdentityXform(), [3]float64{r * 0.14, plateH + r*0.44, -r * 0.16}, [3]float64{r * 0.14, r * 0.20, r * 0.14})
	mrdrAddSphere(b.buckets[mrdrMatBeacon], mrdrIdentityXform(), [3]float64{r * 0.21, plateH + r*0.50, -r * 0.12}, r*0.032, 8, 6)

	// Azimuth clamp collar at top of L-bracket mast.
	pivot := [3]float64{0, plateH + r*0.82, -r * 0.16}
	yawXf := mrdrYawXform(yawRad, pivot)
	mrdrAddCylinderAt(b.buckets[mrdrMatSteel], yawXf, 0, -r*0.10, 0, pipeR*1.42, r*0.20, 12)
	mrdrAddBox(b.buckets[mrdrMatSteel], yawXf, [3]float64{0, 0, r * 0.12}, [3]float64{r * 0.14, r * 0.16, r * 0.18})

	// Elevation-and-yaw-rotated offset parabolic dish (slightly taller oval profile).
	dishXf := mrdrAimXform(yawRad, elevRad, [3]float64{pivot[0], pivot[1], pivot[2]})
	rx := r * 0.92
	ry := r * 1.08
	depth := r * 0.28
	thickness := r * 0.04
	dishZOff := r * 0.24

	mrdrAddParabolicDish(b.buckets[mrdrMatDish], dishXf, rx, ry, depth, thickness, dishZOff, 24, 7)

	// Rear stamped elevation bracket cup.
	mrdrAddBox(b.buckets[mrdrMatSteel], dishXf, [3]float64{0, 0, dishZOff * 0.55}, [3]float64{r * 0.24, r * 0.34, r * 0.16})

	// Single lower cantilevered LNB feed arm + LNB receiver head (classic offset dish silhouette).
	armStart := [3]float64{0, -ry * 0.72, dishZOff + depth*0.52}
	armElbow := [3]float64{0, -ry * 0.78, dishZOff + r*0.76}
	lnbPos := [3]float64{0, -ry * 0.36, dishZOff + r*0.92}
	mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, armStart, armElbow, r*0.035, 8)
	mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, armElbow, lnbPos, r*0.032, 8)
	// LNB receiver housing pointing back toward dish center.
	lnbDir := mrdrNorm3([3]float64{0, ry * 0.36, -r * 0.75})
	lnbBack := [3]float64{lnbPos[0] - lnbDir[0]*r*0.14, lnbPos[1] - lnbDir[1]*r*0.14, lnbPos[2] - lnbDir[2]*r*0.14}
	lnbFront := [3]float64{lnbPos[0] + lnbDir[0]*r*0.10, lnbPos[1] + lnbDir[1]*r*0.10, lnbPos[2] + lnbDir[2]*r*0.10}
	mrdrAddTube(b.buckets[mrdrMatAccent], dishXf, lnbBack, lnbFront, r*0.075, 10)
}

// ---------------------------------------------------------------------------
// Style 5: Observatory (Massive Deep-Space Radio Telescope)
// ---------------------------------------------------------------------------

func mrdrBuildObservatory(b *mrdrBuilder, cfg mrdrNormalizedOpts) {
	r := cfg.radius
	yawRad := mrdrDegToRad(cfg.yaw)
	elevRad := mrdrDegToRad(cfg.elevation)

	// Massive stepped octagonal reinforced-concrete foundation pier at Y = 0.
	pierR := r * 0.54
	pierH := r * 0.42
	mrdrAddCylinder(b.buckets[mrdrMatBase], mrdrIdentityXform(), 0, pierH*0.45, pierR*1.12, pierR*1.06, 8)
	mrdrAddCylinder(b.buckets[mrdrMatBase], mrdrIdentityXform(), pierH*0.45, pierH, pierR*0.96, pierR*0.86, 8)
	// Steel azimuth track ring atop pier.
	trackY := pierH
	mrdrAddCylinder(b.buckets[mrdrMatSteel], mrdrIdentityXform(), trackY, trackY+r*0.06, pierR*0.90, pierR*0.90, 20)

	// Azimuth-rotated heavy steel A-frame pier & equipment cabin.
	yawXf := mrdrYawXform(yawRad, [3]float64{0, 0, 0})
	aBaseY := trackY + r*0.06
	pivotY := aBaseY + r*0.74
	baseHalfX := pierR * 0.68
	baseHalfZ := pierR * 0.62
	topHalfX := r * 0.36
	legR := r * 0.055

	// 4 inclined A-frame legs meeting at left/right elevation trunnions.
	for _, sx := range []float64{-1, 1} {
		trunnion := [3]float64{sx * topHalfX, pivotY, 0}
		footF := [3]float64{sx * baseHalfX, aBaseY, baseHalfZ}
		footB := [3]float64{sx * baseHalfX, aBaseY, -baseHalfZ}
		mrdrAddTube(b.buckets[mrdrMatSteel], yawXf, footF, trunnion, legR, 8)
		mrdrAddTube(b.buckets[mrdrMatSteel], yawXf, footB, trunnion, legR, 8)
		// Horizontal tie between front/back feet and mid-height cross brace.
		mrdrAddTube(b.buckets[mrdrMatSteel], yawXf, footF, footB, legR*0.78, 8)
		midF := [3]float64{(footF[0] + trunnion[0]) * 0.5, (footF[1] + trunnion[1]) * 0.5, footF[2] * 0.5}
		midB := [3]float64{(footB[0] + trunnion[0]) * 0.5, (footB[1] + trunnion[1]) * 0.5, footB[2] * 0.5}
		mrdrAddTube(b.buckets[mrdrMatSteel], yawXf, midF, midB, legR*0.65, 8)
		// Trunnion bearing housing.
		mrdrAddBox(b.buckets[mrdrMatAccent], yawXf, trunnion, [3]float64{r * 0.14, r * 0.16, r * 0.18})
	}
	// Cross-beams linking left and right A-frames.
	mrdrAddTube(b.buckets[mrdrMatSteel], yawXf, [3]float64{-baseHalfX, aBaseY + r*0.04, baseHalfZ}, [3]float64{baseHalfX, aBaseY + r*0.04, baseHalfZ}, legR*0.78, 8)
	mrdrAddTube(b.buckets[mrdrMatSteel], yawXf, [3]float64{-baseHalfX, aBaseY + r*0.04, -baseHalfZ}, [3]float64{baseHalfX, aBaseY + r*0.04, -baseHalfZ}, legR*0.78, 8)
	mrdrAddTube(b.buckets[mrdrMatSteel], yawXf, [3]float64{-topHalfX, pivotY, 0}, [3]float64{topHalfX, pivotY, 0}, r*0.065, 12)

	// Elevated receiver/control cabin nestled inside the A-frame.
	cabinY := aBaseY + r*0.24
	mrdrAddBox(b.buckets[mrdrMatBase], yawXf, [3]float64{0, cabinY, 0}, [3]float64{r * 0.54, r * 0.28, r * 0.56})
	mrdrAddBox(b.buckets[mrdrMatAccent], yawXf, [3]float64{0, cabinY + r*0.145, 0}, [3]float64{r * 0.56, r * 0.04, r * 0.58})

	// Elevation-and-yaw-rotated massive radio telescope dish + space-frame truss + Cassegrain quadrupod.
	dishXf := mrdrAimXform(yawRad, elevRad, [3]float64{0, pivotY, 0})
	depth := r * 0.36
	thickness := r * 0.045
	dishZOff := r * 0.22

	// Massive parabolic reflector dish.
	mrdrAddParabolicDish(b.buckets[mrdrMatDish], dishXf, r, r, depth, thickness, dishZOff, 32, 10)

	// Rear structural drum hub + counterweight drum behind pivot.
	mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, [3]float64{0, 0, -r * 0.28}, [3]float64{0, 0, dishZOff + 0.01}, r*0.24, 16)
	mrdrAddBox(b.buckets[mrdrMatBase], dishXf, [3]float64{0, -r * 0.14, -r * 0.34}, [3]float64{r * 0.52, r * 0.22, r * 0.20})
	mrdrAddBox(b.buckets[mrdrMatAccent], dishXf, [3]float64{0, -r * 0.14, -r * 0.45}, [3]float64{r * 0.48, r * 0.08, r * 0.04})

	// 12 radial space-frame backing trusses + 2 concentric stiffening rings.
	for i := 0; i < 12; i++ {
		ang := float64(i) * (2.0 * math.Pi / 12.0)
		ca, sa := math.Cos(ang), math.Sin(ang)
		innerBack := [3]float64{ca * r * 0.22, sa * r * 0.22, -r * 0.12}
		midDish := [3]float64{ca * r * 0.56, sa * r * 0.56, dishZOff + depth*0.56*0.56 - thickness*0.8}
		outerDish := [3]float64{ca * r * 0.95, sa * r * 0.95, dishZOff + depth*0.95*0.95 - thickness*0.8}
		mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, innerBack, midDish, r*0.022, 6)
		mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, midDish, outerDish, r*0.020, 6)
		mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, [3]float64{ca * r * 0.22, sa * r * 0.22, dishZOff - thickness*0.5}, outerDish, r*0.018, 6)
	}
	mrdrAddTorusRingZ(b.buckets[mrdrMatSteel], dishXf, r*0.56, r*0.022, dishZOff+depth*0.56*0.56-thickness*1.2, 24, 6)
	mrdrAddTorusRingZ(b.buckets[mrdrMatSteel], dishXf, r*0.88, r*0.020, dishZOff+depth*0.88*0.88-thickness*1.1, 24, 6)

	// Central Cassegrain vertex feed cone.
	mrdrAddConeZ(b.buckets[mrdrMatAccent], dishXf, dishZOff, dishZOff+r*0.22, r*0.14, r*0.06, 14)

	// Quadrupod (4-strut) focal sub-reflector tower + secondary dish + glowing cyan status beacon.
	focalZ := dishZOff + r*0.88
	for i := 0; i < 4; i++ {
		ang := float64(i)*(math.Pi/2.0) + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		basePt := [3]float64{ca * r * 0.72, sa * r * 0.72, dishZOff + depth*0.72*0.72}
		tipPt := [3]float64{ca * r * 0.14, sa * r * 0.14, focalZ}
		mrdrAddTube(b.buckets[mrdrMatSteel], dishXf, basePt, tipPt, r*0.024, 6)
	}
	mrdrAddTube(b.buckets[mrdrMatDish], dishXf, [3]float64{0, 0, focalZ - r*0.05}, [3]float64{0, 0, focalZ + r*0.06}, r*0.18, 16)
	mrdrAddConeZ(b.buckets[mrdrMatAccent], dishXf, focalZ+r*0.06, focalZ+r*0.14, r*0.16, r*0.04, 14)
	// Glowing status beacon at apex of secondary sub-reflector.
	mrdrAddSphere(b.buckets[mrdrMatBeacon], dishXf, [3]float64{0, 0, focalZ + r*0.17}, r*0.045, 10, 6)
}

// ---------------------------------------------------------------------------
// Transform helpers (Yaw around Y, Elevation around X, Translate to Pivot)
// ---------------------------------------------------------------------------

type mrdrXform struct {
	yaw   float64
	elev  float64
	pivot [3]float64
}

func mrdrIdentityXform() mrdrXform {
	return mrdrXform{}
}

func mrdrYawXform(yawRad float64, pivot [3]float64) mrdrXform {
	return mrdrXform{yaw: yawRad, pivot: pivot}
}

func mrdrAimXform(yawRad, elevRad float64, pivot [3]float64) mrdrXform {
	return mrdrXform{yaw: yawRad, elev: elevRad, pivot: pivot}
}

func (xf mrdrXform) applyDir(v [3]float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if xf.elev != 0 {
		ce, se := math.Cos(xf.elev), math.Sin(xf.elev)
		// Pitch local +Z upward toward +Y by elev radians.
		y, z = y*ce+z*se, -y*se+z*ce
	}
	if xf.yaw != 0 {
		cy, sy := math.Cos(xf.yaw), math.Sin(xf.yaw)
		x, z = x*cy+z*sy, -x*sy+z*cy
	}
	return [3]float64{x, y, z}
}

func (xf mrdrXform) applyPt(p [3]float64) [3]float64 {
	r := xf.applyDir(p)
	return [3]float64{r[0] + xf.pivot[0], r[1] + xf.pivot[1], r[2] + xf.pivot[2]}
}

// ---------------------------------------------------------------------------
// Geometry primitives (all transformed via mrdrXform with outward unit normals)
// ---------------------------------------------------------------------------

func mrdrEmitTri(bk *mrdrBucket, xf mrdrXform, a, b, c [3]float64, na, nb, nc [3]float64, uva, uvb, uvc [2]float64) {
	pa := xf.applyPt(a)
	pb := xf.applyPt(b)
	pc := xf.applyPt(c)
	n1 := mrdrNorm3(xf.applyDir(na))
	n2 := mrdrNorm3(xf.applyDir(nb))
	n3 := mrdrNorm3(xf.applyDir(nc))

	// Ensure counter-clockwise winding agrees with outward normal.
	e1 := [3]float64{pb[0] - pa[0], pb[1] - pa[1], pb[2] - pa[2]}
	e2 := [3]float64{pc[0] - pa[0], pc[1] - pa[1], pc[2] - pa[2]}
	cx := e1[1]*e2[2] - e1[2]*e2[1]
	cy := e1[2]*e2[0] - e1[0]*e2[2]
	cz := e1[0]*e2[1] - e1[1]*e2[0]
	if cx*n1[0]+cy*n1[1]+cz*n1[2] < 0 {
		pb, pc = pc, pb
		n2, n3 = n3, n2
		uvb, uvc = uvc, uvb
	}

	base := uint32(len(bk.positions))
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(pa[0]), Y: float32(pa[1]), Z: float32(pa[2])},
		math3d.Vec3{X: float32(pb[0]), Y: float32(pb[1]), Z: float32(pb[2])},
		math3d.Vec3{X: float32(pc[0]), Y: float32(pc[1]), Z: float32(pc[2])},
	)
	bk.normals = append(bk.normals,
		math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])},
		math3d.Vec3{X: float32(n2[0]), Y: float32(n2[1]), Z: float32(n2[2])},
		math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])},
	)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2)
}

func mrdrEmitQuadFlat(bk *mrdrBucket, xf mrdrXform, a, b, c, d [3]float64, n [3]float64, uva, uvb, uvc, uvd [2]float64) {
	mrdrEmitTri(bk, xf, a, b, c, n, n, n, uva, uvb, uvc)
	mrdrEmitTri(bk, xf, a, c, d, n, n, n, uva, uvc, uvd)
}

// mrdrAddParabolicDish generates a closed, solid parabolic lathe dish facing +Z.
// rx and ry allow circular (rx == ry) or oval offset dishes (rx != ry).
func mrdrAddParabolicDish(bk *mrdrBucket, xf mrdrXform, rx, ry, depth, thickness, zOff float64, segs, rings int) {
	if segs < 8 {
		segs = 8
	}
	if rings < 3 {
		rings = 3
	}

	frontPt := func(t, ang float64) [3]float64 {
		return [3]float64{
			t * rx * math.Cos(ang),
			t * ry * math.Sin(ang),
			zOff + depth*t*t,
		}
	}
	frontNorm := func(t, ang float64) [3]float64 {
		// z(x,y) = zOff + depth * ((x/rx)^2 + (y/ry)^2)
		// Surface normal pointing toward +Z (concave side): (-dz/dx, -dz/dy, 1)
		ca, sa := math.Cos(ang), math.Sin(ang)
		dzdx := 2.0 * depth * t * ca / rx
		dzdy := 2.0 * depth * t * sa / ry
		return mrdrNorm3([3]float64{-dzdx, -dzdy, 1.0})
	}
	backPt := func(t, ang float64) [3]float64 {
		p := frontPt(t, ang)
		// Slightly thicker near center hub, tapering gently to rim.
		th := thickness * (1.0 - 0.25*t)
		return [3]float64{p[0], p[1], p[2] - th}
	}
	backNorm := func(t, ang float64) [3]float64 {
		fn := frontNorm(t, ang)
		return [3]float64{-fn[0], -fn[1], -fn[2]}
	}

	// Center fan for front and back.
	t1 := 1.0 / float64(rings)
	cFront := frontPt(0, 0)
	cFrontN := [3]float64{0, 0, 1}
	cBack := backPt(0, 0)
	cBackN := [3]float64{0, 0, -1}
	for s := 0; s < segs; s++ {
		a0 := float64(s) * (2.0 * math.Pi / float64(segs))
		a1 := float64(s+1) * (2.0 * math.Pi / float64(segs))
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		mrdrEmitTri(bk, xf,
			cFront, frontPt(t1, a0), frontPt(t1, a1),
			cFrontN, frontNorm(t1, a0), frontNorm(t1, a1),
			[2]float64{0.5, 0.5}, [2]float64{u0, t1}, [2]float64{u1, t1},
		)
		mrdrEmitTri(bk, xf,
			cBack, backPt(t1, a1), backPt(t1, a0),
			cBackN, backNorm(t1, a1), backNorm(t1, a0),
			[2]float64{0.5, 0.5}, [2]float64{u1, t1}, [2]float64{u0, t1},
		)
	}

	// Concentric rings for front concave and back convex shells.
	for ring := 1; ring < rings; ring++ {
		tr0 := float64(ring) / float64(rings)
		tr1 := float64(ring+1) / float64(rings)
		for s := 0; s < segs; s++ {
			a0 := float64(s) * (2.0 * math.Pi / float64(segs))
			a1 := float64(s+1) * (2.0 * math.Pi / float64(segs))
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			// Front quad.
			f00, f10 := frontPt(tr0, a0), frontPt(tr1, a0)
			f11, f01 := frontPt(tr1, a1), frontPt(tr0, a1)
			n00, n10 := frontNorm(tr0, a0), frontNorm(tr1, a0)
			n11, n01 := frontNorm(tr1, a1), frontNorm(tr0, a1)
			mrdrEmitTri(bk, xf, f00, f10, f11, n00, n10, n11, [2]float64{u0, tr0}, [2]float64{u0, tr1}, [2]float64{u1, tr1})
			mrdrEmitTri(bk, xf, f00, f11, f01, n00, n11, n01, [2]float64{u0, tr0}, [2]float64{u1, tr1}, [2]float64{u1, tr0})

			// Back quad (reversed winding).
			b00, b10 := backPt(tr0, a0), backPt(tr1, a0)
			b11, b01 := backPt(tr1, a1), backPt(tr0, a1)
			bn00, bn10 := backNorm(tr0, a0), backNorm(tr1, a0)
			bn11, bn01 := backNorm(tr1, a1), backNorm(tr0, a1)
			mrdrEmitTri(bk, xf, b00, b11, b10, bn00, bn11, bn10, [2]float64{u0, tr0}, [2]float64{u1, tr1}, [2]float64{u0, tr1})
			mrdrEmitTri(bk, xf, b00, b01, b11, bn00, bn01, bn11, [2]float64{u0, tr0}, [2]float64{u1, tr0}, [2]float64{u1, tr1})
		}
	}

	// Outer rim cap joining front and back shells at t = 1.
	for s := 0; s < segs; s++ {
		a0 := float64(s) * (2.0 * math.Pi / float64(segs))
		a1 := float64(s+1) * (2.0 * math.Pi / float64(segs))
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)
		f0, f1 := frontPt(1.0, a0), frontPt(1.0, a1)
		b0, b1 := backPt(1.0, a0), backPt(1.0, a1)
		n0 := mrdrNorm3([3]float64{math.Cos(a0) / rx, math.Sin(a0) / ry, 0})
		n1 := mrdrNorm3([3]float64{math.Cos(a1) / rx, math.Sin(a1) / ry, 0})
		mrdrEmitTri(bk, xf, b0, b1, f1, n0, n1, n1, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})
		mrdrEmitTri(bk, xf, b0, f1, f0, n0, n1, n0, [2]float64{u0, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
	}
}

func mrdrAddBox(bk *mrdrBucket, xf mrdrXform, center, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cx, cy, cz := center[0], center[1], center[2]

	p000 := [3]float64{cx - hx, cy - hy, cz - hz}
	p100 := [3]float64{cx + hx, cy - hy, cz - hz}
	p110 := [3]float64{cx + hx, cy + hy, cz - hz}
	p010 := [3]float64{cx - hx, cy + hy, cz - hz}
	p001 := [3]float64{cx - hx, cy - hy, cz + hz}
	p101 := [3]float64{cx + hx, cy - hy, cz + hz}
	p111 := [3]float64{cx + hx, cy + hy, cz + hz}
	p011 := [3]float64{cx - hx, cy + hy, cz + hz}

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	mrdrEmitQuadFlat(bk, xf, p001, p101, p111, p011, [3]float64{0, 0, 1}, uv00, uv10, uv11, uv01)
	mrdrEmitQuadFlat(bk, xf, p100, p000, p010, p110, [3]float64{0, 0, -1}, uv00, uv10, uv11, uv01)
	mrdrEmitQuadFlat(bk, xf, p101, p100, p110, p111, [3]float64{1, 0, 0}, uv00, uv10, uv11, uv01)
	mrdrEmitQuadFlat(bk, xf, p000, p001, p011, p010, [3]float64{-1, 0, 0}, uv00, uv10, uv11, uv01)
	mrdrEmitQuadFlat(bk, xf, p011, p111, p110, p010, [3]float64{0, 1, 0}, uv00, uv10, uv11, uv01)
	mrdrEmitQuadFlat(bk, xf, p000, p100, p101, p001, [3]float64{0, -1, 0}, uv00, uv10, uv11, uv01)
}

func mrdrAddTaperedBarX(bk *mrdrBucket, xf mrdrXform, x0, x1, midH, midD, tipScale float64) {
	// Split at x=0 into two symmetrical tapered halves for aerodynamic T-bar look.
	addHalf := func(xa, xb, ha, da, hb, db float64) {
		hyA, hzA := ha*0.5, da*0.5
		hyB, hzB := hb*0.5, db*0.5
		a00 := [3]float64{xa, -hyA, -hzA}
		a10 := [3]float64{xa, hyA, -hzA}
		a11 := [3]float64{xa, hyA, hzA}
		a01 := [3]float64{xa, -hyA, hzA}

		b00 := [3]float64{xb, -hyB, -hzB}
		b10 := [3]float64{xb, hyB, -hzB}
		b11 := [3]float64{xb, hyB, hzB}
		b01 := [3]float64{xb, -hyB, hzB}

		uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
		mrdrEmitQuadFlat(bk, xf, a01, b01, b11, a11, [3]float64{0, 0, 1}, uv00, uv10, uv11, uv01)
		mrdrEmitQuadFlat(bk, xf, b00, a00, a10, b10, [3]float64{0, 0, -1}, uv00, uv10, uv11, uv01)
		mrdrEmitQuadFlat(bk, xf, a11, b11, b10, a10, [3]float64{0, 1, 0}, uv00, uv10, uv11, uv01)
		mrdrEmitQuadFlat(bk, xf, a00, b00, b01, a01, [3]float64{0, -1, 0}, uv00, uv10, uv11, uv01)
		mrdrEmitQuadFlat(bk, xf, a00, a01, a11, a10, [3]float64{-1, 0, 0}, uv00, uv10, uv11, uv01)
		mrdrEmitQuadFlat(bk, xf, b01, b00, b10, b11, [3]float64{1, 0, 0}, uv00, uv10, uv11, uv01)
	}
	xm := (x0 + x1) * 0.5
	addHalf(x0, xm, midH*tipScale, midD*tipScale, midH, midD)
	addHalf(xm, x1, midH, midD, midH*tipScale, midD*tipScale)
}

func mrdrAddCylinder(bk *mrdrBucket, xf mrdrXform, y0, y1, r0, r1 float64, segs int) {
	mrdrAddCylinderOffset(bk, xf, 0, 0, y0, y1, r0, r1, segs)
}

func mrdrAddCylinderAt(bk *mrdrBucket, xf mrdrXform, cx, y0, cz, r, h float64, segs int) {
	mrdrAddCylinderOffset(bk, xf, cx, cz, y0, y0+h, r, r, segs)
}

func mrdrAddCylinderOffset(bk *mrdrBucket, xf mrdrXform, cx, cz, y0, y1, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		ny = dr / slopeLen
		nr = dy / slopeLen
	}

	cBot := [3]float64{cx, y0, cz}
	cTop := [3]float64{cx, y1, cz}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * (2.0 * math.Pi / float64(segs))
		a1 := float64(i+1) * (2.0 * math.Pi / float64(segs))
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p00 := [3]float64{cx + c0*r0, y0, cz + s0*r0}
		p10 := [3]float64{cx + c1*r0, y0, cz + s1*r0}
		p01 := [3]float64{cx + c0*r1, y1, cz + s0*r1}
		p11 := [3]float64{cx + c1*r1, y1, cz + s1*r1}

		n0 := mrdrNorm3([3]float64{c0 * nr, ny, s0 * nr})
		n1 := mrdrNorm3([3]float64{c1 * nr, ny, s1 * nr})

		mrdrEmitTri(bk, xf, p00, p01, p11, n0, n0, n1, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1})
		mrdrEmitTri(bk, xf, p00, p11, p10, n0, n1, n1, [2]float64{u0, 0}, [2]float64{u1, 1}, [2]float64{u1, 0})

		// Top and bottom caps.
		if r1 > 1e-6 {
			mrdrEmitTri(bk, xf, cTop, p11, p01, [3]float64{0, 1, 0}, [3]float64{0, 1, 0}, [3]float64{0, 1, 0},
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
		if r0 > 1e-6 {
			mrdrEmitTri(bk, xf, cBot, p00, p10, [3]float64{0, -1, 0}, [3]float64{0, -1, 0}, [3]float64{0, -1, 0},
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
	}
}

func mrdrAddConeZ(bk *mrdrBucket, xf mrdrXform, z0, z1, r0, r1 float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	dz := z1 - z0
	dr := r0 - r1
	slopeLen := math.Hypot(dz, dr)
	nz := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		nz = dr / slopeLen
		nr = dz / slopeLen
	}
	c0 := [3]float64{0, 0, z0}
	c1 := [3]float64{0, 0, z1}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * (2.0 * math.Pi / float64(segs))
		a1 := float64(i+1) * (2.0 * math.Pi / float64(segs))
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p00 := [3]float64{ca0 * r0, sa0 * r0, z0}
		p10 := [3]float64{ca1 * r0, sa1 * r0, z0}
		p01 := [3]float64{ca0 * r1, sa0 * r1, z1}
		p11 := [3]float64{ca1 * r1, sa1 * r1, z1}

		n0 := mrdrNorm3([3]float64{ca0 * nr, sa0 * nr, nz})
		n1 := mrdrNorm3([3]float64{ca1 * nr, sa1 * nr, nz})

		mrdrEmitTri(bk, xf, p00, p10, p11, n0, n1, n1, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})
		mrdrEmitTri(bk, xf, p00, p11, p01, n0, n1, n0, [2]float64{u0, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})

		if r1 > 1e-6 {
			mrdrEmitTri(bk, xf, c1, p01, p11, [3]float64{0, 0, 1}, [3]float64{0, 0, 1}, [3]float64{0, 0, 1},
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*ca0, 0.5 + 0.5*sa0}, [2]float64{0.5 + 0.5*ca1, 0.5 + 0.5*sa1})
		}
		if r0 > 1e-6 {
			mrdrEmitTri(bk, xf, c0, p10, p00, [3]float64{0, 0, -1}, [3]float64{0, 0, -1}, [3]float64{0, 0, -1},
				[2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*ca1, 0.5 + 0.5*sa1}, [2]float64{0.5 + 0.5*ca0, 0.5 + 0.5*sa0})
		}
	}
}

func mrdrAddTube(bk *mrdrBucket, xf mrdrXform, a, b [3]float64, radius float64, segs int) {
	if segs < 5 {
		segs = 5
	}
	dir := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if length < 1e-7 {
		return
	}
	w := [3]float64{dir[0] / length, dir[1] / length, dir[2] / length}
	up := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := mrdrNorm3(mrdrCross(up, w))
	v := mrdrCross(w, u)

	negW := [3]float64{-w[0], -w[1], -w[2]}
	for i := 0; i < segs; i++ {
		ang0 := float64(i) * (2.0 * math.Pi / float64(segs))
		ang1 := float64(i+1) * (2.0 * math.Pi / float64(segs))
		c0, s0 := math.Cos(ang0), math.Sin(ang0)
		c1, s1 := math.Cos(ang1), math.Sin(ang1)
		tu0 := float64(i) / float64(segs)
		tu1 := float64(i+1) / float64(segs)

		n0 := [3]float64{u[0]*c0 + v[0]*s0, u[1]*c0 + v[1]*s0, u[2]*c0 + v[2]*s0}
		n1 := [3]float64{u[0]*c1 + v[0]*s1, u[1]*c1 + v[1]*s1, u[2]*c1 + v[2]*s1}

		p00 := [3]float64{a[0] + n0[0]*radius, a[1] + n0[1]*radius, a[2] + n0[2]*radius}
		p10 := [3]float64{a[0] + n1[0]*radius, a[1] + n1[1]*radius, a[2] + n1[2]*radius}
		p01 := [3]float64{b[0] + n0[0]*radius, b[1] + n0[1]*radius, b[2] + n0[2]*radius}
		p11 := [3]float64{b[0] + n1[0]*radius, b[1] + n1[1]*radius, b[2] + n1[2]*radius}

		mrdrEmitTri(bk, xf, p00, p10, p11, n0, n1, n1, [2]float64{tu0, 0}, [2]float64{tu1, 0}, [2]float64{tu1, 1})
		mrdrEmitTri(bk, xf, p00, p11, p01, n0, n1, n0, [2]float64{tu0, 0}, [2]float64{tu1, 1}, [2]float64{tu0, 1})

		mrdrEmitTri(bk, xf, a, p10, p00, negW, negW, negW, [2]float64{0.5, 0.5}, [2]float64{tu1, 0}, [2]float64{tu0, 0})
		mrdrEmitTri(bk, xf, b, p01, p11, w, w, w, [2]float64{0.5, 0.5}, [2]float64{tu0, 1}, [2]float64{tu1, 1})
	}
}

func mrdrAddTorusRingZ(bk *mrdrBucket, xf mrdrXform, majorR, minorR, zCenter float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ptAndNorm := func(i, j int) ([3]float64, [3]float64) {
		a := float64(i) * (2.0 * math.Pi / float64(majorSegs))
		b := float64(j) * (2.0 * math.Pi / float64(minorSegs))
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		rad := majorR + minorR*cb
		p := [3]float64{rad * ca, rad * sa, zCenter + minorR*sb}
		n := mrdrNorm3([3]float64{cb * ca, cb * sa, sb})
		return p, n
	}
	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			p00, n00 := ptAndNorm(i, j)
			p10, n10 := ptAndNorm(i+1, j)
			p11, n11 := ptAndNorm(i+1, j+1)
			p01, n01 := ptAndNorm(i, j+1)
			mrdrEmitTri(bk, xf, p00, p10, p11, n00, n10, n11, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			mrdrEmitTri(bk, xf, p00, p11, p01, n00, n11, n01, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
}

func mrdrAddSphere(bk *mrdrBucket, xf mrdrXform, center [3]float64, radius float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	ptAndNorm := func(rIdx, sIdx int) ([3]float64, [3]float64) {
		phi := math.Pi * float64(rIdx) / float64(rings)
		theta := 2.0 * math.Pi * float64(sIdx) / float64(segs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		n := [3]float64{sp * ct, cp, sp * st}
		p := [3]float64{center[0] + n[0]*radius, center[1] + n[1]*radius, center[2] + n[2]*radius}
		return p, n
	}
	for rIdx := 0; rIdx < rings; rIdx++ {
		v0 := float64(rIdx) / float64(rings)
		v1 := float64(rIdx+1) / float64(rings)
		for sIdx := 0; sIdx < segs; sIdx++ {
			u0 := float64(sIdx) / float64(segs)
			u1 := float64(sIdx+1) / float64(segs)
			p00, n00 := ptAndNorm(rIdx, sIdx)
			p10, n10 := ptAndNorm(rIdx+1, sIdx)
			p11, n11 := ptAndNorm(rIdx+1, sIdx+1)
			p01, n01 := ptAndNorm(rIdx, sIdx+1)
			if rIdx > 0 {
				mrdrEmitTri(bk, xf, p00, p10, p11, n00, n10, n11, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			}
			if rIdx < rings-1 {
				mrdrEmitTri(bk, xf, p00, p11, p01, n00, n11, n01, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Math, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mrdrDegToRad(deg float64) float64 {
	return deg * math.Pi / 180.0
}

func mrdrCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mrdrNorm3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mrdrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrdrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrdrCleanZero(v[0]), mrdrCleanZero(v[1]), mrdrCleanZero(v[2])}
}

func mrdrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrdrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mrdrSRGBToLinear(float64(r) / 255.0),
		mrdrSRGBToLinear(float64(g) / 255.0),
		mrdrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mrdrSRGBToLinear(c float64) float64 {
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

func mrdrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshradar-*.tmp")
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
