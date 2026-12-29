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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural defense turret styles.
const (
	MeshTurretStyleSentry  = "sentry"
	MeshTurretStyleGatling = "gatling"
	MeshTurretStyleMissile = "missile"
	MeshTurretStyleLaser   = "laser"
	MeshTurretStyleTesla   = "tesla"
)

// Default parameters and validation limits for BuildMeshTurret and WriteMeshTurretGLB.
const (
	DefaultMeshTurretStyle  = MeshTurretStyleSentry
	DefaultMeshTurretHeight = 1.65
	MinMeshTurretHeight     = 0.40
	MaxMeshTurretHeight     = 12.0
	DefaultMeshTurretYaw    = 0.0
	MinMeshTurretYaw        = -180.0
	MaxMeshTurretYaw        = 180.0
	DefaultMeshTurretPitch  = 5.0
	MinMeshTurretPitch      = -30.0
	MaxMeshTurretPitch      = 60.0
	DefaultMeshTurretGlow   = true
	DefaultMeshTurretSeed   = int64(1)
)

// MeshTurretStyles returns the supported procedural turret styles in canonical order.
func MeshTurretStyles() []string {
	return []string{
		MeshTurretStyleSentry,
		MeshTurretStyleGatling,
		MeshTurretStyleMissile,
		MeshTurretStyleLaser,
		MeshTurretStyleTesla,
	}
}

// MeshTurretOptions configures BuildMeshTurret and WriteMeshTurretGLB.
type MeshTurretOptions struct {
	// Style selects the turret archetype: sentry, gatling, missile, laser, or tesla.
	Style string
	// Height is the overall turret height in meters (default 1.65).
	Height float64
	// Yaw is the turret head horizontal aim rotation in degrees (-180..180, default 0).
	Yaw float64
	// Pitch is the weapon barrel vertical aim pitch in degrees (-30..60, default 5).
	Pitch float64
	// Glow enables emissive illumination on sensor eyes, laser cores, and tesla orbs (default true).
	Glow bool
	// HullColor is an optional #RRGGBB sRGB hex override for the armored hull material.
	HullColor string
	// MetalColor is an optional #RRGGBB sRGB hex override for gunmetal barrels and mechanical parts.
	MetalColor string
	// GlowColor is an optional #RRGGBB sRGB hex override for emissive sensor/energy elements.
	GlowColor string
	// Seed controls deterministic procedural variation (default 1).
	Seed int64
}

// DefaultMeshTurretOptions returns the default procedural turret generator options.
func DefaultMeshTurretOptions() MeshTurretOptions {
	return MeshTurretOptions{
		Style:  DefaultMeshTurretStyle,
		Height: DefaultMeshTurretHeight,
		Yaw:    DefaultMeshTurretYaw,
		Pitch:  DefaultMeshTurretPitch,
		Glow:   DefaultMeshTurretGlow,
		Seed:   DefaultMeshTurretSeed,
	}
}

// MeshTurretReport summarizes a BuildMeshTurret or WriteMeshTurretGLB run.
type MeshTurretReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Height      float64    `json:"height"`
	Yaw         float64    `json:"yaw"`
	Pitch       float64    `json:"pitch"`
	Glow        bool       `json:"glow"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
	Bytes       int        `json:"bytes,omitempty"`
}

type mtrtMatSpec struct {
	name      string
	color     [3]float64
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

type mtrtNormalizedOpts struct {
	style    string
	height   float64
	yawDeg   float64
	pitchDeg float64
	yawRad   float64
	pitchRad float64
	glow     bool
	hullMat  mtrtMatSpec
	metalMat mtrtMatSpec
	glowMat  mtrtMatSpec
	seed     int64
}

func mtrtStyleMaterials(style string) (hullHex, metalHex, glowHex string, hullRough, hullMetal, metRough, metMetal, emissiveScale float32) {
	switch style {
	case MeshTurretStyleSentry:
		return "#8c2d25", "#323840", "#ff2a2a", 0.48, 0.35, 0.35, 0.88, 2.6
	case MeshTurretStyleGatling:
		return "#4a5344", "#2b3036", "#ffaa22", 0.58, 0.30, 0.32, 0.92, 2.2
	case MeshTurretStyleMissile:
		return "#58636d", "#2f343a", "#22dd66", 0.52, 0.40, 0.38, 0.85, 2.3
	case MeshTurretStyleLaser:
		return "#dce3ea", "#2d3642", "#00e5ff", 0.35, 0.45, 0.30, 0.90, 3.0
	case MeshTurretStyleTesla:
		return "#3a3f47", "#b86b35", "#4499ff", 0.55, 0.65, 0.28, 0.92, 3.2
	default:
		return "#8c2d25", "#323840", "#ff2a2a", 0.48, 0.35, 0.35, 0.88, 2.6
	}
}

func mtrtNormalizeOptions(opts MeshTurretOptions) (mtrtNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultMeshTurretStyle
	}
	valid := false
	for _, s := range MeshTurretStyles() {
		if style == s {
			valid = true
			break
		}
	}
	if !valid {
		return mtrtNormalizedOpts{}, fmt.Errorf("gen mesh turret: unsupported style %q (want %s)", opts.Style, strings.Join(MeshTurretStyles(), ", "))
	}

	if !mtrtIsFinite(opts.Height) || opts.Height < MinMeshTurretHeight || opts.Height > MaxMeshTurretHeight {
		return mtrtNormalizedOpts{}, fmt.Errorf("gen mesh turret: height must be in [%.2f, %.2f], got %v", MinMeshTurretHeight, MaxMeshTurretHeight, opts.Height)
	}
	if !mtrtIsFinite(opts.Yaw) || opts.Yaw < MinMeshTurretYaw || opts.Yaw > MaxMeshTurretYaw {
		return mtrtNormalizedOpts{}, fmt.Errorf("gen mesh turret: yaw must be in [%.0f, %.0f], got %v", MinMeshTurretYaw, MaxMeshTurretYaw, opts.Yaw)
	}
	if !mtrtIsFinite(opts.Pitch) || opts.Pitch < MinMeshTurretPitch || opts.Pitch > MaxMeshTurretPitch {
		return mtrtNormalizedOpts{}, fmt.Errorf("gen mesh turret: pitch must be in [%.0f, %.0f], got %v", MinMeshTurretPitch, MaxMeshTurretPitch, opts.Pitch)
	}

	defHull, defMetal, defGlow, hR, hM, mR, mM, emScale := mtrtStyleMaterials(style)

	hullHex := strings.TrimSpace(opts.HullColor)
	if hullHex == "" {
		hullHex = defHull
	}
	hullRGB, err := mtrtParseHexRGBLinear(hullHex)
	if err != nil {
		return mtrtNormalizedOpts{}, diag.Usagef("-hull-color: %v", err)
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = defMetal
	}
	metalRGB, err := mtrtParseHexRGBLinear(metalHex)
	if err != nil {
		return mtrtNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}

	glowHex := strings.TrimSpace(opts.GlowColor)
	if glowHex == "" {
		glowHex = defGlow
	}
	glowRGB, err := mtrtParseHexRGBLinear(glowHex)
	if err != nil {
		return mtrtNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	var glowEmissive math3d.Vec3
	glowBase := glowRGB
	glowRough := float32(0.18)
	glowMetal := float32(0.05)
	if opts.Glow {
		glowEmissive = math3d.Vec3{
			X: float32(glowRGB[0]) * emScale,
			Y: float32(glowRGB[1]) * emScale,
			Z: float32(glowRGB[2]) * emScale,
		}
	} else {
		glowBase = [3]float64{glowRGB[0] * 0.22, glowRGB[1] * 0.22, glowRGB[2] * 0.22}
		glowRough = 0.45
		glowMetal = 0.15
	}

	return mtrtNormalizedOpts{
		style:    style,
		height:   opts.Height,
		yawDeg:   opts.Yaw,
		pitchDeg: opts.Pitch,
		yawRad:   opts.Yaw * math.Pi / 180.0,
		pitchRad: opts.Pitch * math.Pi / 180.0,
		glow:     opts.Glow,
		hullMat: mtrtMatSpec{
			name:      "turret_hull",
			color:     hullRGB,
			roughness: hR,
			metallic:  hM,
		},
		metalMat: mtrtMatSpec{
			name:      "turret_metal",
			color:     metalRGB,
			roughness: mR,
			metallic:  mM,
		},
		glowMat: mtrtMatSpec{
			name:      "turret_glow",
			color:     glowBase,
			roughness: glowRough,
			metallic:  glowMetal,
			emissive:  glowEmissive,
		},
		seed: opts.Seed,
	}, nil
}

// BuildMeshTurret constructs a deterministic procedural defense turret scene model according to opts.
func BuildMeshTurret(opts MeshTurretOptions) (*scenemodel.Built, MeshTurretReport, error) {
	cfg, err := mtrtNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTurretReport{}, err
	}

	rng := mtrtNewRNG(cfg.seed)
	hull := &mtrtBuilder{}
	metal := &mtrtBuilder{}
	glow := &mtrtBuilder{}

	switch cfg.style {
	case MeshTurretStyleSentry:
		mtrtBuildSentry(cfg, rng, hull, metal, glow)
	case MeshTurretStyleGatling:
		mtrtBuildGatling(cfg, rng, hull, metal, glow)
	case MeshTurretStyleMissile:
		mtrtBuildMissile(cfg, rng, hull, metal, glow)
	case MeshTurretStyleLaser:
		mtrtBuildLaser(cfg, rng, hull, metal, glow)
	case MeshTurretStyleTesla:
		mtrtBuildTesla(cfg, rng, hull, metal, glow)
	}

	type mtrtSlot struct {
		builder *mtrtBuilder
		spec    mtrtMatSpec
	}
	slots := []mtrtSlot{
		{builder: hull, spec: cfg.hullMat},
		{builder: metal, spec: cfg.metalMat},
		{builder: glow, spec: cfg.glowMat},
	}

	// Ground the entire turret assembly so the lowest vertex sits exactly at Y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.positions {
				sl.builder.positions[i].Y = mtrtCleanZero32(sl.builder.positions[i].Y + shift)
			}
		}
	}

	var (
		parts       []scenemodel.Part
		matNames    []string
		totalVerts  int
		totalTris   int
		hasEmissive bool
		bMin        = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		bMax        = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		nextID      uint32
	)

	for _, sl := range slots {
		if len(sl.builder.positions) == 0 || len(sl.builder.indices) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.positions,
			Normals:   sl.builder.normals,
			UVs:       sl.builder.uvs,
			Indices:   sl.builder.indices,
		})
		_ = authorcore.GenerateGLTFAwareTangents(&mesh)

		for _, p := range mesh.Positions {
			bMin[0] = min(bMin[0], float64(p.X))
			bMin[1] = min(bMin[1], float64(p.Y))
			bMin[2] = min(bMin[2], float64(p.Z))
			bMax[0] = max(bMax[0], float64(p.X))
			bMax[1] = max(bMax[1], float64(p.Y))
			bMax[2] = max(bMax[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name: sl.spec.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.spec.color[0]),
				Y: float32(sl.spec.color[1]),
				Z: float32(sl.spec.color[2]),
				W: 1.0,
			},
			Roughness: sl.spec.roughness,
			Metallic:  sl.spec.metallic,
			Emissive:  sl.spec.emissive,
		}
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}

		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames = append(matNames, sl.spec.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshTurretReport{}, fmt.Errorf("gen mesh turret: style %q produced no geometry", cfg.style)
	}

	nodeName := "turret_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshTurretReport{}, fmt.Errorf("gen mesh turret: build scene graph: %w", err)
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

	rep := MeshTurretReport{
		Style:       cfg.style,
		Height:      cfg.height,
		Yaw:         cfg.yawDeg,
		Pitch:       cfg.pitchDeg,
		Glow:        cfg.glow,
		HasEmissive: hasEmissive,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   matNames,
		BoundsMin:   mtrtCleanVec3(bMin),
		BoundsMax:   mtrtCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTurretGLB generates a procedural defense turret mesh and writes it atomically to outPath.
func WriteMeshTurretGLB(outPath string, opts MeshTurretOptions) (MeshTurretReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTurretReport{}, errors.New("gen mesh turret: output path is required")
	}

	built, rep, err := BuildMeshTurret(opts)
	if err != nil {
		return MeshTurretReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTurretReport{}, fmt.Errorf("gen mesh turret: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTurretReport{}, fmt.Errorf("gen mesh turret: mkdir: %w", err)
	}
	if err := mtrtWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTurretReport{}, fmt.Errorf("gen mesh turret: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Sentry (Tripod-mounted dual-barrel automated machine-gun turret)
// ---------------------------------------------------------------------------

func mtrtBuildSentry(cfg mtrtNormalizedOpts, rng *mtrtRNG, hull, metal, glow *mtrtBuilder) {
	H := cfg.height
	splayJitter := 1.0 + rng.RangeF(-0.04, 0.04)
	baseAzOffset := rng.RangeF(-0.08, 0.08)

	// --- Static tripod base ---
	hubY := 0.42 * H
	hubR := 0.11 * H
	id := mtrtIdentity()

	// Central tripod hub & armored collar.
	hull.AddCylinder(id, mtrtV3(0, hubY-0.06*H, 0), mtrtV3(0, hubY+0.05*H, 0), hubR*1.08, hubR*0.92, 12, true, true)
	metal.AddCylinder(id, mtrtV3(0, hubY+0.05*H, 0), mtrtV3(0, hubY+0.11*H, 0), hubR*0.80, hubR*0.80, 16, true, true)
	// Lower stabilizer cap.
	metal.AddCylinder(id, mtrtV3(0, hubY-0.11*H, 0), mtrtV3(0, hubY-0.06*H, 0), hubR*0.60, hubR*0.88, 12, true, true)

	// Three splayed hydraulic legs.
	footRadius := 0.36 * H * splayJitter
	kneeRadius := 0.24 * H * splayJitter
	kneeY := 0.27 * H
	for i := 0; i < 3; i++ {
		az := baseAzOffset + float64(i)*2.0*math.Pi/3.0 + math.Pi/3.0
		dx, dz := math.Sin(az), math.Cos(az)

		hubAttach := mtrtV3(dx*hubR*0.85, hubY-0.01*H, dz*hubR*0.85)
		kneePos := mtrtV3(dx*kneeRadius, kneeY, dz*kneeRadius)
		footTop := mtrtV3(dx*footRadius, 0.035*H, dz*footRadius)

		// Upper armored leg strut.
		hull.AddCylinder(id, hubAttach, kneePos, 0.038*H, 0.032*H, 8, true, true)
		// Knee joint housing.
		metal.AddSphere(id, kneePos.x, kneePos.y, kneePos.z, 0.042*H, 0.042*H, 0.042*H, 8, 10)
		// Lower hydraulic cylinder & inner piston rod.
		midLeg := mtrtV3(
			kneePos.x+(footTop.x-kneePos.x)*0.55,
			kneePos.y+(footTop.y-kneePos.y)*0.55,
			kneePos.z+(footTop.z-kneePos.z)*0.55,
		)
		hull.AddCylinder(id, kneePos, midLeg, 0.030*H, 0.026*H, 8, true, true)
		metal.AddCylinder(id, midLeg, footTop, 0.018*H, 0.018*H, 8, true, true)

		// Lower diagonal stabilizer strut from hub bottom to knee.
		lowHub := mtrtV3(dx*hubR*0.52, hubY-0.09*H, dz*hubR*0.52)
		metal.AddCylinder(id, lowHub, kneePos, 0.015*H, 0.015*H, 8, true, true)

		// Wide splayed foot pad grounded at Y = 0.
		footXf := mtrtTranslate(dx*footRadius, 0, dz*footRadius).Mul(mtrtRotY(az))
		hull.AddTaperedBox(footXf, 0, 0.022*H, 0, 0.11*H, 0.14*H, 0.07*H, 0.09*H, 0.044*H)
		metal.AddBox(footXf, 0, 0.048*H, 0, 0.055*H, 0.022*H, 0.055*H)
	}

	// --- Yaw-rotated turret head yoke ---
	yawXf := mtrtRotY(cfg.yawRad)
	pivotY := 0.68 * H
	pivotZ := 0.01 * H

	// Rotating turret collar & U-shaped armored yoke.
	hull.AddCylinder(yawXf, mtrtV3(0, hubY+0.11*H, 0), mtrtV3(0, hubY+0.17*H, 0), 0.105*H, 0.115*H, 16, true, true)
	hull.AddBox(yawXf, 0, hubY+0.19*H, 0, 0.24*H, 0.045*H, 0.18*H)
	for _, side := range []float64{-1, 1} {
		hull.AddTaperedBox(yawXf, side*0.105*H, (hubY+0.19*H+pivotY)/2.0, pivotZ, 0.045*H, 0.14*H, 0.036*H, 0.10*H, pivotY-(hubY+0.19*H))
		// Trunnion axle bolt.
		metal.AddCylinder(yawXf, mtrtV3(side*0.12*H, pivotY, pivotZ), mtrtV3(side*0.145*H, pivotY, pivotZ), 0.032*H, 0.028*H, 10, true, true)
	}
	// Rear armored battery / servo counterweight on yoke.
	hull.AddBox(yawXf, 0, hubY+0.24*H, -0.11*H, 0.15*H, 0.10*H, 0.09*H)
	metal.AddBox(yawXf, 0, hubY+0.24*H, -0.16*H, 0.11*H, 0.07*H, 0.02*H)

	// --- Pitch + Yaw rotated weapon carriage ---
	aimXf := mtrtAimXform(cfg.yawRad, cfg.pitchRad, pivotY, pivotZ)

	// Sloped armored main receiver housing.
	hull.AddTaperedBox(aimXf, 0, 0.02*H, 0.02*H, 0.19*H, 0.34*H, 0.16*H, 0.28*H, 0.17*H)
	// Rear receiver cap & recoil buffer.
	metal.AddBox(aimXf, 0, 0.01*H, -0.16*H, 0.14*H, 0.11*H, 0.05*H)
	// Front armored mantlet plate.
	metal.AddBox(aimXf, 0, 0.01*H, 0.19*H, 0.17*H, 0.13*H, 0.03*H)

	// Left-mounted armored ammo box with feed chute.
	hull.AddBox(aimXf, -0.16*H, -0.01*H, -0.01*H, 0.11*H, 0.15*H, 0.18*H)
	metal.AddBox(aimXf, -0.16*H, 0.068*H, -0.01*H, 0.095*H, 0.018*H, 0.15*H)
	metal.AddBox(aimXf, -0.10*H, 0.02*H, 0.01*H, 0.04*H, 0.05*H, 0.08*H)

	// Dual parallel machine-gun barrels with perforated jackets and flash hiders.
	barrelLen := 0.44 * H * (1.0 + rng.RangeF(-0.03, 0.03))
	for _, side := range []float64{-1, 1} {
		bx := side * 0.055 * H
		by := 0.015 * H
		// Cooling jacket.
		metal.AddCylinder(aimXf, mtrtV3(bx, by, 0.19*H), mtrtV3(bx, by, 0.19*H+barrelLen*0.58), 0.026*H, 0.024*H, 12, true, true)
		// Inner rifled barrel.
		metal.AddCylinder(aimXf, mtrtV3(bx, by, 0.19*H+barrelLen*0.55), mtrtV3(bx, by, 0.19*H+barrelLen), 0.016*H, 0.015*H, 12, true, true)
		// Muzzle brake / flash hider.
		metal.AddCylinder(aimXf, mtrtV3(bx, by, 0.19*H+barrelLen*0.92), mtrtV3(bx, by, 0.19*H+barrelLen*1.04), 0.022*H, 0.020*H, 10, true, true)
		// Under-barrel recoil/gas tube.
		metal.AddCylinder(aimXf, mtrtV3(bx, by-0.028*H, 0.19*H), mtrtV3(bx, by-0.028*H, 0.19*H+barrelLen*0.48), 0.009*H, 0.009*H, 8, true, true)
	}
	// Front barrel bridge clamp.
	hull.AddBox(aimXf, 0, 0.015*H, 0.19*H+barrelLen*0.52, 0.15*H, 0.055*H, 0.035*H)

	// Top-mounted optical targeting sensor pod & glowing sensor eye.
	hull.AddTaperedBox(aimXf, 0.01*H, 0.155*H, 0.04*H, 0.12*H, 0.16*H, 0.095*H, 0.13*H, 0.095*H)
	metal.AddCylinder(aimXf, mtrtV3(0.01*H, 0.155*H, 0.10*H), mtrtV3(0.01*H, 0.155*H, 0.145*H), 0.038*H, 0.034*H, 14, true, true)
	glow.AddSphere(aimXf, 0.01*H, 0.155*H, 0.142*H, 0.028*H, 0.028*H, 0.018*H, 10, 14)

	// Right-mounted laser rangefinder module with glowing emitter.
	hull.AddBox(aimXf, 0.125*H, 0.05*H, 0.09*H, 0.055*H, 0.055*H, 0.12*H)
	glow.AddCylinder(aimXf, mtrtV3(0.125*H, 0.05*H, 0.15*H), mtrtV3(0.125*H, 0.05*H, 0.165*H), 0.014*H, 0.012*H, 10, true, true)

	// Short whip antenna on rear right of receiver.
	metal.AddCylinder(aimXf, mtrtV3(0.07*H, 0.105*H, -0.10*H), mtrtV3(0.07*H, 0.30*H, -0.12*H), 0.006*H, 0.003*H, 6, true, true)
}

// ---------------------------------------------------------------------------
// Style 2: Gatling (6-barrel rotating minigun on octagonal armored bunker pedestal)
// ---------------------------------------------------------------------------

func mtrtBuildGatling(cfg mtrtNormalizedOpts, rng *mtrtRNG, hull, metal, glow *mtrtBuilder) {
	H := cfg.height
	id := mtrtIdentity()
	barrelRoll := rng.RangeF(0, math.Pi/3.0)

	// --- Static octagonal armored bunker pedestal ---
	bunkerH := 0.36 * H
	hull.AddCylinder(id, mtrtV3(0, 0, 0), mtrtV3(0, 0.06*H, 0), 0.38*H, 0.37*H, 8, true, true)
	hull.AddCylinder(id, mtrtV3(0, 0.06*H, 0), mtrtV3(0, bunkerH, 0), 0.35*H, 0.25*H, 8, true, true)

	// Four armored corner anchor buttresses.
	for i := 0; i < 4; i++ {
		az := float64(i)*math.Pi/2.0 + math.Pi/4.0
		bXf := mtrtRotY(az)
		hull.AddTaperedBox(bXf, 0, 0.13*H, 0.31*H, 0.10*H, 0.14*H, 0.07*H, 0.07*H, 0.26*H)
		metal.AddBox(bXf, 0, 0.025*H, 0.38*H, 0.12*H, 0.05*H, 0.05*H)
	}

	// Steel turret slewing ring gear collar.
	ringTop := 0.44 * H
	metal.AddCylinder(id, mtrtV3(0, bunkerH, 0), mtrtV3(0, ringTop, 0), 0.23*H, 0.22*H, 20, true, true)
	metal.AddTorus(id, 0, bunkerH+0.02*H, 0, 0.235*H, 0.016*H, 20, 8)

	// --- Yaw-rotated turret cupola & trunnion stanchions ---
	yawXf := mtrtRotY(cfg.yawRad)
	pivotY := 0.65 * H
	pivotZ := 0.02 * H

	// Armored turret base drum.
	hull.AddCylinder(yawXf, mtrtV3(0, ringTop, 0), mtrtV3(0, ringTop+0.09*H, 0), 0.22*H, 0.20*H, 16, true, true)
	// Twin heavy armored stanchions.
	for _, side := range []float64{-1, 1} {
		hull.AddTaperedBox(yawXf, side*0.145*H, (ringTop+0.07*H+pivotY)/2.0, pivotZ, 0.065*H, 0.19*H, 0.052*H, 0.13*H, pivotY-(ringTop+0.07*H)+0.04*H)
		metal.AddCylinder(yawXf, mtrtV3(side*0.165*H, pivotY, pivotZ), mtrtV3(side*0.195*H, pivotY, pivotZ), 0.042*H, 0.036*H, 12, true, true)
	}
	// Rear armored generator/drive housing.
	hull.AddTaperedBox(yawXf, 0, ringTop+0.18*H, -0.16*H, 0.24*H, 0.16*H, 0.20*H, 0.13*H, 0.18*H)
	metal.AddBox(yawXf, 0, ringTop+0.18*H, -0.245*H, 0.17*H, 0.11*H, 0.025*H)

	// --- Pitch + Yaw rotated 6-barrel minigun assembly ---
	aimXf := mtrtAimXform(cfg.yawRad, cfg.pitchRad, pivotY, pivotZ)

	// Cylindrical motor/breech housing.
	hull.AddCylinder(aimXf, mtrtV3(0, 0, -0.18*H), mtrtV3(0, 0, 0.15*H), 0.115*H, 0.11*H, 16, true, true)
	// Armored top cowling over breech.
	hull.AddTaperedBox(aimXf, 0, 0.11*H, -0.02*H, 0.20*H, 0.30*H, 0.14*H, 0.22*H, 0.09*H)
	// Rear motor drive cap.
	metal.AddCylinder(aimXf, mtrtV3(0, 0, -0.23*H), mtrtV3(0, 0, -0.18*H), 0.085*H, 0.105*H, 14, true, true)

	// 6 rotating barrels arranged in a ring.
	clusterR := 0.064 * H
	barrelStart := 0.14 * H
	barrelEnd := 0.68 * H
	for i := 0; i < 6; i++ {
		ang := barrelRoll + float64(i)*math.Pi/3.0
		bx := math.Cos(ang) * clusterR
		by := math.Sin(ang) * clusterR
		metal.AddCylinder(aimXf, mtrtV3(bx, by, barrelStart), mtrtV3(bx, by, barrelEnd), 0.0155*H, 0.0145*H, 10, true, true)
	}
	// Central drive spindle.
	metal.AddCylinder(aimXf, mtrtV3(0, 0, barrelStart), mtrtV3(0, 0, barrelEnd-0.02*H), 0.022*H, 0.018*H, 10, true, true)

	// Three circular barrel clamps along the cluster.
	for _, frac := range []float64{0.25, 0.62, 0.93} {
		cz := barrelStart + (barrelEnd-barrelStart)*frac
		clampR := clusterR + 0.024*H
		hull.AddCylinder(aimXf, mtrtV3(0, 0, cz-0.018*H), mtrtV3(0, 0, cz+0.018*H), clampR, clampR, 16, true, true)
	}

	// Large side-mounted cylindrical ammo drum on left (-X) with feed chute.
	drumX := -0.21 * H
	drumY := -0.03 * H
	hull.AddCylinder(aimXf, mtrtV3(drumX-0.075*H, drumY, -0.03*H), mtrtV3(drumX+0.075*H, drumY, -0.03*H), 0.135*H, 0.135*H, 16, true, true)
	metal.AddCylinder(aimXf, mtrtV3(drumX-0.085*H, drumY, -0.03*H), mtrtV3(drumX+0.085*H, drumY, -0.03*H), 0.048*H, 0.048*H, 12, true, true)
	metal.AddBox(aimXf, -0.11*H, -0.01*H, -0.02*H, 0.08*H, 0.07*H, 0.10*H)

	// Top targeting optic pod & glowing sensor window.
	hull.AddBox(aimXf, 0.04*H, 0.20*H, 0.02*H, 0.11*H, 0.09*H, 0.15*H)
	metal.AddBox(aimXf, 0.04*H, 0.20*H, 0.095*H, 0.085*H, 0.065*H, 0.02*H)
	glow.AddBox(aimXf, 0.04*H, 0.20*H, 0.106*H, 0.065*H, 0.042*H, 0.012*H)
	// Side status indicator strip.
	glow.AddBox(aimXf, 0.112*H, 0.08*H, 0.01*H, 0.012*H, 0.022*H, 0.12*H)
}

// ---------------------------------------------------------------------------
// Style 3: Missile (Tower-defense SAM/rocket launcher with dual multi-cell pods & radar dish)
// ---------------------------------------------------------------------------

func mtrtBuildMissile(cfg mtrtNormalizedOpts, rng *mtrtRNG, hull, metal, glow *mtrtBuilder) {
	H := cfg.height
	id := mtrtIdentity()
	radarTilt := 0.22 + rng.RangeF(-0.06, 0.06)

	// --- Static armored plinth & pedestal ---
	hull.AddTaperedBox(id, 0, 0.07*H, 0, 0.64*H, 0.64*H, 0.54*H, 0.54*H, 0.14*H)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			metal.AddBox(id, sx*0.29*H, 0.025*H, sz*0.29*H, 0.11*H, 0.05*H, 0.11*H)
		}
	}
	pedTop := 0.42 * H
	hull.AddCylinder(id, mtrtV3(0, 0.14*H, 0), mtrtV3(0, pedTop, 0), 0.22*H, 0.19*H, 12, true, true)
	metal.AddCylinder(id, mtrtV3(0, pedTop, 0), mtrtV3(0, pedTop+0.05*H, 0), 0.205*H, 0.205*H, 16, true, true)

	// --- Yaw-rotated central turret house & radar dish ---
	yawXf := mtrtRotY(cfg.yawRad)
	pivotY := 0.62 * H
	pivotZ := 0.0

	// Central armored fire-control housing.
	hull.AddTaperedBox(yawXf, 0, 0.58*H, -0.02*H, 0.26*H, 0.34*H, 0.22*H, 0.28*H, 0.23*H)
	// Horizontal elevation axle spanning both missile pods.
	metal.AddCylinder(yawXf, mtrtV3(-0.26*H, pivotY, pivotZ), mtrtV3(0.26*H, pivotY, pivotZ), 0.042*H, 0.042*H, 12, true, true)

	// Rear radar mast and parabolic radar dish.
	mastBase := mtrtV3(0, 0.69*H, -0.09*H)
	mastTop := mtrtV3(0, 0.85*H, -0.11*H)
	metal.AddCylinder(yawXf, mastBase, mastTop, 0.028*H, 0.022*H, 10, true, true)
	dishXf := yawXf.Mul(mtrtTranslate(0, 0.88*H, -0.10*H)).Mul(mtrtRotPitch(radarTilt))
	hull.addDiskDish(dishXf, 0, 0, 0, 0.15*H, 0.048*H, 18)
	// Radar feed horn tripod & glowing emitter tip.
	metal.AddCylinder(dishXf, mtrtV3(0, 0, 0), mtrtV3(0, 0, 0.11*H), 0.012*H, 0.008*H, 8, true, true)
	glow.AddSphere(dishXf, 0, 0, 0.115*H, 0.018*H, 0.018*H, 0.018*H, 8, 10)

	// Front fire-control optical visor on central body.
	metal.AddBox(yawXf, 0, 0.60*H, 0.145*H, 0.12*H, 0.065*H, 0.025*H)
	glow.AddBox(yawXf, 0, 0.60*H, 0.158*H, 0.09*H, 0.036*H, 0.012*H)

	// --- Pitch + Yaw rotated dual multi-cell missile pods ---
	aimXf := mtrtAimXform(cfg.yawRad, cfg.pitchRad, pivotY, pivotZ)

	podW := 0.19 * H
	podH := 0.21 * H
	podL := 0.42 * H
	for _, side := range []float64{-1, 1} {
		px := side * 0.255 * H
		// Outer armored rectangular launcher pod.
		hull.AddBox(aimXf, px, 0, 0.02*H, podW, podH, podL)
		// Top & bottom armored reinforcement bands.
		metal.AddBox(aimXf, px, podH*0.52, 0.02*H, podW*1.06, 0.018*H, podL*0.86)
		metal.AddBox(aimXf, px, -podH*0.52, 0.02*H, podW*1.06, 0.018*H, podL*0.86)
		// Rear exhaust blast baffle.
		metal.AddBox(aimXf, px, 0, 0.02*H-podL*0.52, podW*0.86, podH*0.82, 0.024*H)

		// 2x2 grid of missile launch tubes & protruding warhead nose cones.
		for _, gx := range []float64{-0.044 * H, 0.044 * H} {
			for _, gy := range []float64{-0.048 * H, 0.048 * H} {
				tx := px + gx
				ty := gy
				tubeFront := 0.02*H + podL*0.50
				// Steel launch tube rim.
				metal.AddCylinder(aimXf, mtrtV3(tx, ty, tubeFront-0.02*H), mtrtV3(tx, ty, tubeFront+0.025*H), 0.036*H, 0.036*H, 12, true, true)
				// Missile body & conical warhead nose.
				hull.AddCylinder(aimXf, mtrtV3(tx, ty, tubeFront+0.01*H), mtrtV3(tx, ty, tubeFront+0.075*H), 0.027*H, 0.008*H, 10, true, true)
				// Glowing optical seeker tip.
				glow.AddSphere(aimXf, tx, ty, tubeFront+0.075*H, 0.009*H, 0.009*H, 0.009*H, 6, 8)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Style 4: Laser (Sci-fi high-energy beam turret with twin cooling-fin rails & glowing lens)
// ---------------------------------------------------------------------------

func mtrtBuildLaser(cfg mtrtNormalizedOpts, rng *mtrtRNG, hull, metal, glow *mtrtBuilder) {
	H := cfg.height
	id := mtrtIdentity()
	finCount := 6
	if rng.RangeF(0, 1) > 0.5 {
		finCount = 7
	}

	// --- Static sci-fi hexagonal base & stabilizer fins ---
	hull.AddCylinder(id, mtrtV3(0, 0, 0), mtrtV3(0, 0.07*H, 0), 0.36*H, 0.31*H, 6, true, true)
	hull.AddCylinder(id, mtrtV3(0, 0.07*H, 0), mtrtV3(0, 0.34*H, 0), 0.21*H, 0.15*H, 12, true, true)
	for i := 0; i < 3; i++ {
		az := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		finXf := mtrtRotY(az)
		hull.AddTaperedBox(finXf, 0, 0.11*H, 0.24*H, 0.08*H, 0.22*H, 0.05*H, 0.10*H, 0.22*H)
		metal.AddBox(finXf, 0, 0.022*H, 0.35*H, 0.095*H, 0.044*H, 0.06*H)
	}
	// Glowing energy conduit collar around neck.
	metal.AddCylinder(id, mtrtV3(0, 0.34*H, 0), mtrtV3(0, 0.42*H, 0), 0.165*H, 0.165*H, 16, true, true)
	glow.AddTorus(id, 0, 0.38*H, 0, 0.168*H, 0.012*H, 20, 8)

	// --- Yaw-rotated sci-fi armored yoke ---
	yawXf := mtrtRotY(cfg.yawRad)
	pivotY := 0.64 * H
	pivotZ := 0.02 * H

	// Swept yoke base & twin angled yoke arms.
	hull.AddCylinder(yawXf, mtrtV3(0, 0.42*H, 0), mtrtV3(0, 0.49*H, 0), 0.17*H, 0.15*H, 16, true, true)
	for _, side := range []float64{-1, 1} {
		// Angled lower arm from collar outward.
		hull.AddCylinder(yawXf, mtrtV3(side*0.10*H, 0.46*H, 0), mtrtV3(side*0.16*H, pivotY, pivotZ), 0.048*H, 0.042*H, 8, true, true)
		// Armored trunnion cap.
		metal.AddCylinder(yawXf, mtrtV3(side*0.15*H, pivotY, pivotZ), mtrtV3(side*0.195*H, pivotY, pivotZ), 0.046*H, 0.036*H, 12, true, true)
		glow.AddCylinder(yawXf, mtrtV3(side*0.195*H, pivotY, pivotZ), mtrtV3(side*0.205*H, pivotY, pivotZ), 0.020*H, 0.018*H, 10, true, true)
	}
	// Rear capacitor bank with glowing vertical power cells.
	hull.AddTaperedBox(yawXf, 0, 0.56*H, -0.15*H, 0.21*H, 0.16*H, 0.17*H, 0.12*H, 0.19*H)
	for _, side := range []float64{-0.055 * H, 0.055 * H} {
		glow.AddCylinder(yawXf, mtrtV3(side, 0.50*H, -0.225*H), mtrtV3(side, 0.62*H, -0.21*H), 0.015*H, 0.015*H, 10, true, true)
	}

	// --- Pitch + Yaw rotated twin cooling-fin rail laser emitter ---
	aimXf := mtrtAimXform(cfg.yawRad, cfg.pitchRad, pivotY, pivotZ)

	// Central tapered breech housing.
	hull.AddTaperedBox(aimXf, 0, 0, -0.02*H, 0.22*H, 0.34*H, 0.18*H, 0.26*H, 0.18*H)
	// Rear cooling radiator grill.
	metal.AddBox(aimXf, 0, 0, -0.195*H, 0.16*H, 0.12*H, 0.03*H)

	// Twin rail emitters with cooling fins.
	railLen := 0.52 * H
	railStart := 0.14 * H
	railEnd := railStart + railLen
	for _, side := range []float64{-1, 1} {
		rx := side * 0.072 * H
		// Main upper & lower rail beams.
		hull.AddBox(aimXf, rx, 0.038*H, railStart+railLen*0.5, 0.044*H, 0.036*H, railLen)
		hull.AddBox(aimXf, rx, -0.038*H, railStart+railLen*0.5, 0.044*H, 0.036*H, railLen)
		// Inner metal rail channel.
		metal.AddBox(aimXf, rx-side*0.016*H, 0, railStart+railLen*0.5, 0.018*H, 0.055*H, railLen*0.94)

		// Cooling fins arrayed along outer flank of each rail.
		for fi := 0; fi < finCount; fi++ {
			fz := railStart + 0.05*H + float64(fi)*(railLen-0.12*H)/float64(finCount-1)
			metal.AddBox(aimXf, rx+side*0.034*H, 0, fz, 0.032*H, 0.125*H, 0.016*H)
		}
	}

	// Central glowing plasma energy conduit running between the twin rails.
	glow.AddCylinder(aimXf, mtrtV3(0, 0, railStart-0.04*H), mtrtV3(0, 0, railEnd-0.04*H), 0.026*H, 0.020*H, 14, true, true)

	// Focusing aperture ring & prominent glowing focusing lens at muzzle.
	metal.AddCylinder(aimXf, mtrtV3(0, 0, railEnd-0.06*H), mtrtV3(0, 0, railEnd+0.02*H), 0.095*H, 0.085*H, 18, true, true)
	glow.AddSphere(aimXf, 0, 0, railEnd+0.015*H, 0.062*H, 0.062*H, 0.036*H, 12, 16)

	// Top optical sensor fin.
	hull.AddTaperedBox(aimXf, 0, 0.125*H, 0.03*H, 0.08*H, 0.20*H, 0.05*H, 0.13*H, 0.07*H)
	glow.AddBox(aimXf, 0, 0.125*H, 0.12*H, 0.042*H, 0.024*H, 0.014*H)
}

// ---------------------------------------------------------------------------
// Style 5: Tesla (RTS/tower-defense Tesla coil spire with toroidal rings & glowing orb)
// ---------------------------------------------------------------------------

func mtrtBuildTesla(cfg mtrtNormalizedOpts, rng *mtrtRNG, hull, metal, glow *mtrtBuilder) {
	H := cfg.height
	id := mtrtIdentity()
	ringJitter := 1.0 + rng.RangeF(-0.03, 0.03)

	// --- Static heavy armored generator base ---
	baseH := 0.23 * H
	hull.AddCylinder(id, mtrtV3(0, 0, 0), mtrtV3(0, 0.06*H, 0), 0.36*H, 0.34*H, 8, true, true)
	hull.AddCylinder(id, mtrtV3(0, 0.06*H, 0), mtrtV3(0, baseH, 0), 0.31*H, 0.22*H, 8, true, true)

	// Four radial transformer buttresses & insulator coils around base.
	for i := 0; i < 4; i++ {
		az := float64(i) * math.Pi / 2.0
		bXf := mtrtRotY(az)
		hull.AddTaperedBox(bXf, 0, 0.10*H, 0.27*H, 0.09*H, 0.16*H, 0.06*H, 0.09*H, 0.20*H)
		// Copper vertical capacitor tube on each buttress.
		metal.AddCylinder(bXf, mtrtV3(0, 0.18*H, 0.24*H), mtrtV3(0, 0.32*H, 0.21*H), 0.028*H, 0.024*H, 10, true, true)
		glow.AddSphere(bXf, 0, 0.33*H, 0.205*H, 0.022*H, 0.022*H, 0.022*H, 8, 10)
	}

	// --- Central mast & stacked copper/steel toroidal capacitor rings ---
	mastTopY := 0.85 * H
	hull.AddCylinder(id, mtrtV3(0, baseH, 0), mtrtV3(0, mastTopY, 0), 0.095*H, 0.052*H, 16, true, true)

	// Four tapered toroidal capacitor rings.
	ringHeights := [4]float64{0.34 * H, 0.47 * H, 0.60 * H, 0.72 * H}
	ringMajors := [4]float64{0.21 * H * ringJitter, 0.185 * H * ringJitter, 0.155 * H * ringJitter, 0.125 * H * ringJitter}
	ringMinors := [4]float64{0.030 * H, 0.028 * H, 0.026 * H, 0.024 * H}
	for i := 0; i < 4; i++ {
		metal.AddTorus(id, 0, ringHeights[i], 0, ringMajors[i], ringMinors[i], 24, 10)
		// Glowing ceramic/arc insulator ring hugging the mast between toroids.
		glow.AddTorus(id, 0, ringHeights[i]+0.055*H, 0, 0.075*H-float64(i)*0.005*H, 0.011*H, 18, 8)
		// Radial copper spokes connecting mast to toroid.
		for sp := 0; sp < 3; sp++ {
			az := float64(sp)*2.0*math.Pi/3.0 + float64(i)*math.Pi/3.0
			dx, dz := math.Sin(az), math.Cos(az)
			metal.AddCylinder(id, mtrtV3(0, ringHeights[i], 0), mtrtV3(dx*ringMajors[i], ringHeights[i], dz*ringMajors[i]), 0.011*H, 0.011*H, 6, true, true)
		}
	}

	// Glowing top discharge orb crowning the spire.
	orbY := 0.90 * H
	orbR := 0.095 * H
	metal.AddCylinder(id, mtrtV3(0, mastTopY-0.02*H, 0), mtrtV3(0, orbY-orbR*0.75, 0), 0.072*H, 0.048*H, 14, true, true)
	glow.AddSphere(id, 0, orbY, 0, orbR, orbR, orbR, 14, 20)
	// Crown finial spike.
	metal.AddCylinder(id, mtrtV3(0, orbY+orbR*0.85, 0), mtrtV3(0, orbY+orbR*1.45, 0), 0.014*H, 0.003*H, 8, true, true)

	// --- Yaw-rotated targeting collar & pitch-articulated arc director prong ---
	collarY := 0.78 * H
	yawXf := mtrtRotY(cfg.yawRad)
	hull.AddCylinder(yawXf, mtrtV3(0, collarY-0.025*H, 0), mtrtV3(0, collarY+0.025*H, 0), 0.088*H, 0.082*H, 16, true, true)
	// Twin rear stabilizer fins on the rotating collar.
	for _, side := range []float64{-1, 1} {
		metal.AddBox(yawXf, side*0.09*H, collarY, -0.05*H, 0.025*H, 0.055*H, 0.11*H)
	}

	// Pitch + Yaw rotated forward directional arc-focusing emitter arm.
	aimXf := mtrtAimXform(cfg.yawRad, cfg.pitchRad, collarY, 0.07*H)
	metal.AddCylinder(aimXf, mtrtV3(0, 0, 0), mtrtV3(0, 0, 0.24*H), 0.022*H, 0.010*H, 10, true, true)
	// Focusing copper ring around the emitter arm.
	metal.AddCylinder(aimXf, mtrtV3(0, 0, 0.11*H), mtrtV3(0, 0, 0.14*H), 0.048*H, 0.044*H, 14, true, true)
	// Glowing spark-gap emitter tip.
	glow.AddSphere(aimXf, 0, 0, 0.25*H, 0.024*H, 0.024*H, 0.024*H, 8, 12)
}

// ---------------------------------------------------------------------------
// Rigid 3D Transforms (proper orthogonal rotations with det = +1)
// ---------------------------------------------------------------------------

type mtrtVec3 struct {
	x, y, z float64
}

func mtrtV3(x, y, z float64) mtrtVec3 {
	return mtrtVec3{x: x, y: y, z: z}
}

func (v mtrtVec3) Add(o mtrtVec3) mtrtVec3 {
	return mtrtVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mtrtVec3) Sub(o mtrtVec3) mtrtVec3 {
	return mtrtVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mtrtVec3) Scale(s float64) mtrtVec3 {
	return mtrtVec3{v.x * s, v.y * s, v.z * s}
}

func (v mtrtVec3) Dot(o mtrtVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mtrtVec3) Cross(o mtrtVec3) mtrtVec3 {
	return mtrtVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}

func (v mtrtVec3) Norm() mtrtVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-12 {
		return mtrtVec3{0, 1, 0}
	}
	return mtrtVec3{v.x / l, v.y / l, v.z / l}
}

type mtrtXform struct {
	// 3x3 row-major rotation matrix and translation vector.
	m [9]float64
	t mtrtVec3
}

func mtrtIdentity() mtrtXform {
	return mtrtXform{
		m: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1},
	}
}

func mtrtTranslate(x, y, z float64) mtrtXform {
	return mtrtXform{
		m: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1},
		t: mtrtVec3{x, y, z},
	}
}

func mtrtRotY(rad float64) mtrtXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtrtXform{
		m: [9]float64{
			c, 0, s,
			0, 1, 0,
			-s, 0, c,
		},
	}
}

// mtrtRotPitch rotates around +X so positive pitch elevates +Z toward +Y.
func mtrtRotPitch(rad float64) mtrtXform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mtrtXform{
		m: [9]float64{
			1, 0, 0,
			0, c, s,
			0, -s, c,
		},
	}
}

// mtrtAimXform builds the world transform for a weapon carriage mounted at (0, pivotY, pivotZ)
// in the yaw-rotated turret head frame, elevated by pitchRad.
func mtrtAimXform(yawRad, pitchRad, pivotY, pivotZ float64) mtrtXform {
	return mtrtRotY(yawRad).Mul(mtrtTranslate(0, pivotY, pivotZ)).Mul(mtrtRotPitch(pitchRad))
}

func (a mtrtXform) Mul(b mtrtXform) mtrtXform {
	var out mtrtXform
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			out.m[r*3+c] = a.m[r*3+0]*b.m[0*3+c] + a.m[r*3+1]*b.m[1*3+c] + a.m[r*3+2]*b.m[2*3+c]
		}
	}
	out.t = a.applyPoint(b.t)
	return out
}

func (a mtrtXform) applyPoint(p mtrtVec3) mtrtVec3 {
	return mtrtVec3{
		x: a.m[0]*p.x + a.m[1]*p.y + a.m[2]*p.z + a.t.x,
		y: a.m[3]*p.x + a.m[4]*p.y + a.m[5]*p.z + a.t.y,
		z: a.m[6]*p.x + a.m[7]*p.y + a.m[8]*p.z + a.t.z,
	}
}

func (a mtrtXform) applyNormal(n mtrtVec3) mtrtVec3 {
	return mtrtVec3{
		x: a.m[0]*n.x + a.m[1]*n.y + a.m[2]*n.z,
		y: a.m[3]*n.x + a.m[4]*n.y + a.m[5]*n.z,
		z: a.m[6]*n.x + a.m[7]*n.y + a.m[8]*n.z,
	}.Norm()
}

// ---------------------------------------------------------------------------
// Mesh Builder & Procedural Primitives
// ---------------------------------------------------------------------------

type mtrtBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mtrtBuilder) AddVert(xf mtrtXform, p, n mtrtVec3, u, v float64) uint32 {
	wp := xf.applyPoint(p)
	wn := xf.applyNormal(n)
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{
		X: mtrtCleanZero32(float32(wp.x)),
		Y: mtrtCleanZero32(float32(wp.y)),
		Z: mtrtCleanZero32(float32(wp.z)),
	})
	b.normals = append(b.normals, math3d.Vec3{
		X: mtrtCleanZero32(float32(wn.x)),
		Y: mtrtCleanZero32(float32(wn.y)),
		Z: mtrtCleanZero32(float32(wn.z)),
	})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mtrtBuilder) AddQuadFlat(xf mtrtXform, p0, p1, p2, p3 mtrtVec3) {
	n := p1.Sub(p0).Cross(p2.Sub(p0)).Norm()
	i0 := b.AddVert(xf, p0, n, 0, 0)
	i1 := b.AddVert(xf, p1, n, 1, 0)
	i2 := b.AddVert(xf, p2, n, 1, 1)
	i3 := b.AddVert(xf, p3, n, 0, 1)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mtrtBuilder) AddBox(xf mtrtXform, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.AddQuadFlat(xf, mtrtV3(x0, y0, z1), mtrtV3(x1, y0, z1), mtrtV3(x1, y1, z1), mtrtV3(x0, y1, z1))
	// -Z back
	b.AddQuadFlat(xf, mtrtV3(x1, y0, z0), mtrtV3(x0, y0, z0), mtrtV3(x0, y1, z0), mtrtV3(x1, y1, z0))
	// +X right
	b.AddQuadFlat(xf, mtrtV3(x1, y0, z1), mtrtV3(x1, y0, z0), mtrtV3(x1, y1, z0), mtrtV3(x1, y1, z1))
	// -X left
	b.AddQuadFlat(xf, mtrtV3(x0, y0, z0), mtrtV3(x0, y0, z1), mtrtV3(x0, y1, z1), mtrtV3(x0, y1, z0))
	// +Y top
	b.AddQuadFlat(xf, mtrtV3(x0, y1, z1), mtrtV3(x1, y1, z1), mtrtV3(x1, y1, z0), mtrtV3(x0, y1, z0))
	// -Y bottom
	b.AddQuadFlat(xf, mtrtV3(x0, y0, z0), mtrtV3(x1, y0, z0), mtrtV3(x1, y0, z1), mtrtV3(x0, y0, z1))
}

func (b *mtrtBuilder) AddTaperedBox(xf mtrtXform, cx, cy, cz, botSX, botSZ, topSX, topSZ, height float64) {
	hy := height * 0.5
	y0, y1 := cy-hy, cy+hy
	bx, bz := botSX*0.5, botSZ*0.5
	tx, tz := topSX*0.5, topSZ*0.5

	b00 := mtrtV3(cx-bx, y0, cz-bz)
	b10 := mtrtV3(cx+bx, y0, cz-bz)
	b11 := mtrtV3(cx+bx, y0, cz+bz)
	b01 := mtrtV3(cx-bx, y0, cz+bz)

	t00 := mtrtV3(cx-tx, y1, cz-tz)
	t10 := mtrtV3(cx+tx, y1, cz-tz)
	t11 := mtrtV3(cx+tx, y1, cz+tz)
	t01 := mtrtV3(cx-tx, y1, cz+tz)

	// +Z front
	b.AddQuadFlat(xf, b01, b11, t11, t01)
	// -Z back
	b.AddQuadFlat(xf, b10, b00, t00, t10)
	// +X right
	b.AddQuadFlat(xf, b11, b10, t10, t11)
	// -X left
	b.AddQuadFlat(xf, b00, b01, t01, t00)
	// +Y top
	b.AddQuadFlat(xf, t01, t11, t10, t00)
	// -Y bottom
	b.AddQuadFlat(xf, b00, b10, b11, b01)
}

func (b *mtrtBuilder) AddCylinder(xf mtrtXform, p0, p1 mtrtVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.Sub(p0)
	length := math.Sqrt(axis.Dot(axis))
	if length < 1e-7 || segs < 3 {
		return
	}
	up := axis.Scale(1.0 / length)
	ref := mtrtV3(0, 1, 0)
	if math.Abs(up.y) > 0.95 {
		ref = mtrtV3(1, 0, 0)
	}
	right := ref.Cross(up).Norm()
	fwd := up.Cross(right).Norm()

	slope := (r0 - r1) / length

	// Side wall
	base := uint32(len(b.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := right.Scale(ca).Add(fwd.Scale(sa))
		n := radial.Add(up.Scale(slope)).Norm()

		q0 := p0.Add(radial.Scale(r0))
		q1 := p1.Add(radial.Scale(r1))
		b.AddVert(xf, q0, n, u, 0)
		b.AddVert(xf, q1, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		a0 := base + uint32(i*2)
		a1 := a0 + 1
		b0 := a0 + 2
		b1 := a0 + 3
		// Check orientation: (q0_next - q0) x (q1 - q0) = (+tangential) x (+up) = +radial!
		// With right x fwd = up, d/d(ang)(cos*right + sin*fwd) = -sin*right + cos*fwd.
		// (-sin*right + cos*fwd) x up = (-sin)(-fwd) + cos(right) = cos*right + sin*fwd = +radial.
		b.indices = append(b.indices, a0, b0, b1, a0, b1, a1)
	}

	// Bottom cap (normal = -up)
	if cap0 && r0 > 1e-7 {
		nBot := up.Scale(-1)
		centerIdx := b.AddVert(xf, p0, nBot, 0.5, 0.5)
		ringBase := uint32(len(b.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.Scale(ca).Add(fwd.Scale(sa))
			b.AddVert(xf, p0.Add(radial.Scale(r0)), nBot, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.indices = append(b.indices, centerIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	// Top cap (normal = +up)
	if cap1 && r1 > 1e-7 {
		centerIdx := b.AddVert(xf, p1, up, 0.5, 0.5)
		ringBase := uint32(len(b.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := right.Scale(ca).Add(fwd.Scale(sa))
			b.AddVert(xf, p1.Add(radial.Scale(r1)), up, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			b.indices = append(b.indices, centerIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func (b *mtrtBuilder) AddSphere(xf mtrtXform, cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 {
		return
	}
	base := uint32(len(b.positions))
	stride := uint32(segs + 1)

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi // 0 at +Y pole, Pi at -Y pole
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)

			nx := sp * ct
			ny := cp
			nz := sp * st
			p := mtrtV3(cx+rx*nx, cy+ry*ny, cz+rz*nz)
			n := mtrtV3(nx/rx, ny/ry, nz/rz).Norm()
			b.AddVert(xf, p, n, u, v)
		}
	}

	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i0 := base + uint32(r)*stride + uint32(s)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			// Verify winding: (i2-i0) is +phi (south), (i1-i0) is +theta (east toward +Z at theta=0).
			// Wait: at theta=0, phi=pi/2: p=(1,0,0), d/dphi=(0,-1,0), d/dtheta=(0,0,1).
			// d/dphi x d/dtheta = (0,-1,0) x (0,0,1) = (-1,0,0) inward!
			// So (i0, i1, i2) has (i1-i0) x (i2-i0) = d/dtheta x d/dphi = (+1,0,0) OUTWARD!
			if r > 0 {
				b.indices = append(b.indices, i0, i1, i2)
			}
			if r < rings-1 {
				b.indices = append(b.indices, i1, i3, i2)
			}
		}
	}
}

func (b *mtrtBuilder) AddTorus(xf mtrtXform, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 {
		return
	}
	base := uint32(len(b.positions))
	stride := uint32(minorSegs + 1)

	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			rr := majorR + minorR*cp
			p := mtrtV3(cx+rr*ct, cy+minorR*sp, cz+rr*st)
			n := mtrtV3(cp*ct, sp, cp*st).Norm()
			b.AddVert(xf, p, n, u, v)
		}
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := base + uint32(i)*stride + uint32(j)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			// At theta=0, phi=0: p=(R+r, 0, 0), n=(1, 0, 0).
			// i1-i0 = d/dphi = (0, r, 0). i2-i0 = d/dtheta = (0, 0, R+r).
			// (i1-i0) x (i2-i0) = (0, r, 0) x (0, 0, R+r) = (+r*(R+r), 0, 0) OUTWARD!
			b.indices = append(b.indices, i0, i1, i3, i0, i3, i2)
		}
	}
}

// addDiskDish creates a solid parabolic radar dish centered at (cx, cy, cz), concave facing +Z.
func (b *mtrtBuilder) addDiskDish(xf mtrtXform, cx, cy, cz, radius, depth float64, segs int) {
	if segs < 8 {
		return
	}
	rings := 4
	thick := radius * 0.12

	// Front concave surface (facing +Z).
	frontCenter := b.AddVert(xf, mtrtV3(cx, cy, cz), mtrtV3(0, 0, 1), 0.5, 0.5)
	frontRings := make([]uint32, rings)
	for r := 1; r <= rings; r++ {
		t := float64(r) / float64(rings)
		rad := radius * t
		zOff := depth * t * t
		dzdr := 2.0 * depth * t / radius
		frontRings[r-1] = uint32(len(b.positions))
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mtrtV3(cx+rad*ca, cy+rad*sa, cz+zOff)
			n := mtrtV3(-dzdr*ca, -dzdr*sa, 1.0).Norm()
			b.AddVert(xf, p, n, 0.5+0.5*t*ca, 0.5+0.5*t*sa)
		}
	}
	// Center fan (front, +Z): (center, s, s+1) has (ca,sa,0) x (-sa,ca,0) = (0,0,+1) outward!
	for s := 0; s < segs; s++ {
		b.indices = append(b.indices, frontCenter, frontRings[0]+uint32(s), frontRings[0]+uint32(s+1))
	}
	for r := 1; r < rings; r++ {
		prev := frontRings[r-1]
		curr := frontRings[r]
		for s := 0; s < segs; s++ {
			a0 := prev + uint32(s)
			a1 := a0 + 1
			b0 := curr + uint32(s)
			b1 := b0 + 1
			b.indices = append(b.indices, a0, b0, b1, a0, b1, a1)
		}
	}

	// Back convex surface (facing -Z).
	backCenter := b.AddVert(xf, mtrtV3(cx, cy, cz-thick), mtrtV3(0, 0, -1), 0.5, 0.5)
	backRings := make([]uint32, rings)
	for r := 1; r <= rings; r++ {
		t := float64(r) / float64(rings)
		rad := radius * t
		zOff := depth*t*t - thick
		dzdr := 2.0 * depth * t / radius
		backRings[r-1] = uint32(len(b.positions))
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mtrtV3(cx+rad*ca, cy+rad*sa, cz+zOff)
			n := mtrtV3(dzdr*ca, dzdr*sa, -1.0).Norm()
			b.AddVert(xf, p, n, 0.5+0.5*t*ca, 0.5+0.5*t*sa)
		}
	}
	for s := 0; s < segs; s++ {
		b.indices = append(b.indices, backCenter, backRings[0]+uint32(s+1), backRings[0]+uint32(s))
	}
	for r := 1; r < rings; r++ {
		prev := backRings[r-1]
		curr := backRings[r]
		for s := 0; s < segs; s++ {
			a0 := prev + uint32(s)
			a1 := a0 + 1
			b0 := curr + uint32(s)
			b1 := b0 + 1
			b.indices = append(b.indices, a0, a1, b1, a0, b1, b0)
		}
	}

	// Outer rim connecting front edge to back edge.
	rimBase := uint32(len(b.positions))
	for s := 0; s <= segs; s++ {
		u := float64(s) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mtrtV3(ca, sa, 0)
		pf := mtrtV3(cx+radius*ca, cy+radius*sa, cz+depth)
		pb := mtrtV3(cx+radius*ca, cy+radius*sa, cz+depth-thick)
		b.AddVert(xf, pb, n, u, 0)
		b.AddVert(xf, pf, n, u, 1)
	}
	for s := 0; s < segs; s++ {
		a0 := rimBase + uint32(s*2)
		a1 := a0 + 1
		b0 := a0 + 2
		b1 := a0 + 3
		// At ang=0: pb=(R,0,d-t), pf=(R,0,d). (b0-a0) = (0,+dTheta,0), (a1-a0) = (0,0,+t).
		// (b0-a0) x (a1-a0) = (+dTheta*t, 0, 0) OUTWARD!
		b.indices = append(b.indices, a0, b0, b1, a0, b1, a1)
	}
}

// ---------------------------------------------------------------------------
// Helpers (RNG, Color, Math, Atomic Write)
// ---------------------------------------------------------------------------

type mtrtRNG struct {
	state uint64
}

func mtrtNewRNG(seed int64) *mtrtRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mtrtRNG{state: s}
}

func (r *mtrtRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mtrtRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mtrtRNG) RangeF(lo, hi float64) float64 {
	return lo + r.NextF()*(hi-lo)
}

func mtrtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrtCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mtrtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mtrtSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtrtParseHexRGBLinear(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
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
		mtrtSRGBToLinear(r),
		mtrtSRGBToLinear(g),
		mtrtSRGBToLinear(b),
	}, nil
}

func mtrtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshturret-*.tmp")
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
