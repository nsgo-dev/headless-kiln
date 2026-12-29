package authormeshfiretruck

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DroneStyle identifies one of the 5 procedural flying UAV / drone archetypes.
type DroneStyle string

const (
	DroneStyleQuad   DroneStyle = "quad"
	DroneStyleOrb    DroneStyle = "orb"
	DroneStyleHex    DroneStyle = "hex"
	DroneStyleCombat DroneStyle = "combat"
	DroneStyleWing   DroneStyle = "wing"

	// DefaultDroneStyle is the default drone style when Style is empty.
	DefaultDroneStyle DroneStyle = DroneStyleQuad
	// DefaultDroneSpan is the default overall wing/rotor-tip span in metres.
	DefaultDroneSpan = 0.75
	// MinDroneSpan is the minimum allowed span in metres.
	MinDroneSpan = 0.15
	// MaxDroneSpan is the maximum allowed span in metres.
	MaxDroneSpan = 12.0
	// DefaultDroneSeed is the default deterministic RNG seed.
	DefaultDroneSeed int64 = 1
)

// DroneStyles returns all supported drone styles in canonical order.
func DroneStyles() []DroneStyle {
	return []DroneStyle{
		DroneStyleQuad,
		DroneStyleOrb,
		DroneStyleHex,
		DroneStyleCombat,
		DroneStyleWing,
	}
}

// DroneStyleNames returns the canonical string names of all supported drone styles.
func DroneStyleNames() []string {
	styles := DroneStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// DroneOptions configures BuildMeshDrone and WriteMeshDroneGLB.
type DroneOptions struct {
	// Style selects the UAV archetype: quad, orb, hex, combat, wing (default quad).
	Style DroneStyle
	// Span is the overall wing or rotor-tip span in metres (default 0.75).
	Span float64
	// RotorAngle is the propeller / fan blade rotation angle in degrees (default 0).
	RotorAngle float64
	// Glow controls whether sensor eyes and navigation LEDs emit an HDR emissive glow.
	Glow bool
	// HullColor is an optional sRGB #RRGGBB override for the painted composite hull material.
	HullColor string
	// TrimColor is an optional sRGB #RRGGBB override for carbon/metal arms, rotors and hardware.
	TrimColor string
	// GlowColor is an optional sRGB #RRGGBB override for emissive sensor eyes and nav LEDs.
	GlowColor string
	// Seed is the deterministic RNG seed for subtle mechanical variation.
	Seed int64
}

// DefaultDroneOptions returns default drone generation settings.
func DefaultDroneOptions() DroneOptions {
	return DroneOptions{
		Style:      DefaultDroneStyle,
		Span:       DefaultDroneSpan,
		RotorAngle: 0,
		Glow:       true,
		Seed:       DefaultDroneSeed,
	}
}

// DroneReport summarizes the generated procedural drone geometry and materials.
type DroneReport struct {
	Style       DroneStyle     `json:"style"`
	Span        float64        `json:"span"`
	RotorAngle  float64        `json:"rotorAngle"`
	Glow        bool           `json:"glow"`
	Rotors      int            `json:"rotors"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file,omitempty"`
	Bytes       int            `json:"bytes,omitempty"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

// ParseDroneColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB [0, 1].
func ParseDroneColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh drone: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh drone: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mdrnSRGBToLinear(r)),
		float32(mdrnSRGBToLinear(g)),
		float32(mdrnSRGBToLinear(b)),
	}, nil
}

func mdrnSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

type mdrnNormOpts struct {
	style      DroneStyle
	span       float64
	rotorAngle float64
	glow       bool
	hullLin    [3]float32
	trimLin    [3]float32
	glowLin    [3]float32
	seed       int64
}

type mdrnPalette struct {
	hullHex      string
	hullRough    float32
	hullMetal    float32
	trimHex      string
	trimRough    float32
	trimMetal    float32
	glowHex      string
	glowRough    float32
	emissiveGain float32
}

func mdrnStylePalette(style DroneStyle) mdrnPalette {
	switch style {
	case DroneStyleOrb:
		return mdrnPalette{
			hullHex:      "#d6dce5",
			hullRough:    0.30,
			hullMetal:    0.35,
			trimHex:      "#272c35",
			trimRough:    0.44,
			trimMetal:    0.82,
			glowHex:      "#00e5ff",
			glowRough:    0.10,
			emissiveGain: 2.6,
		}
	case DroneStyleHex:
		return mdrnPalette{
			hullHex:      "#e09624",
			hullRough:    0.42,
			hullMetal:    0.22,
			trimHex:      "#242830",
			trimRough:    0.50,
			trimMetal:    0.78,
			glowHex:      "#44ff77",
			glowRough:    0.14,
			emissiveGain: 2.0,
		}
	case DroneStyleCombat:
		return mdrnPalette{
			hullHex:      "#3b4248",
			hullRough:    0.46,
			hullMetal:    0.58,
			trimHex:      "#1b1e23",
			trimRough:    0.42,
			trimMetal:    0.86,
			glowHex:      "#ff2e3b",
			glowRough:    0.10,
			emissiveGain: 2.8,
		}
	case DroneStyleWing:
		return mdrnPalette{
			hullHex:      "#2c313b",
			hullRough:    0.38,
			hullMetal:    0.40,
			trimHex:      "#191c22",
			trimRough:    0.45,
			trimMetal:    0.80,
			glowHex:      "#38b6ff",
			glowRough:    0.12,
			emissiveGain: 2.2,
		}
	default: // quad
		return mdrnPalette{
			hullHex:      "#c8d0d8",
			hullRough:    0.34,
			hullMetal:    0.30,
			trimHex:      "#22262d",
			trimRough:    0.46,
			trimMetal:    0.80,
			glowHex:      "#00f0b5",
			glowRough:    0.12,
			emissiveGain: 2.4,
		}
	}
}

func mdrnNormalizeOptions(o DroneOptions) (mdrnNormOpts, mdrnPalette, error) {
	style := DroneStyle(strings.ToLower(strings.TrimSpace(string(o.Style))))
	if style == "" {
		style = DefaultDroneStyle
	}
	switch style {
	case DroneStyleQuad, DroneStyleOrb, DroneStyleHex, DroneStyleCombat, DroneStyleWing:
	default:
		return mdrnNormOpts{}, mdrnPalette{}, fmt.Errorf("gen mesh drone: unsupported style %q (want one of %s)",
			o.Style, strings.Join(DroneStyleNames(), ", "))
	}

	span := o.Span
	if span == 0 {
		span = DefaultDroneSpan
	}
	if math.IsNaN(span) || math.IsInf(span, 0) || span < MinDroneSpan || span > MaxDroneSpan {
		return mdrnNormOpts{}, mdrnPalette{}, fmt.Errorf("gen mesh drone: span %v out of range [%v, %v]",
			span, MinDroneSpan, MaxDroneSpan)
	}

	if math.IsNaN(o.RotorAngle) || math.IsInf(o.RotorAngle, 0) {
		return mdrnNormOpts{}, mdrnPalette{}, fmt.Errorf("gen mesh drone: rotor-angle must be finite, got %v", o.RotorAngle)
	}

	pal := mdrnStylePalette(style)

	hullHex := strings.TrimSpace(o.HullColor)
	if hullHex == "" {
		hullHex = pal.hullHex
	}
	hullLin, err := ParseDroneColor(hullHex)
	if err != nil {
		return mdrnNormOpts{}, mdrnPalette{}, diag.Usagef("-hull-color: %v", err)
	}

	trimHex := strings.TrimSpace(o.TrimColor)
	if trimHex == "" {
		trimHex = pal.trimHex
	}
	trimLin, err := ParseDroneColor(trimHex)
	if err != nil {
		return mdrnNormOpts{}, mdrnPalette{}, diag.Usagef("-trim-color: %v", err)
	}

	glowHex := strings.TrimSpace(o.GlowColor)
	if glowHex == "" {
		glowHex = pal.glowHex
	}
	glowLin, err := ParseDroneColor(glowHex)
	if err != nil {
		return mdrnNormOpts{}, mdrnPalette{}, diag.Usagef("-glow-color: %v", err)
	}

	return mdrnNormOpts{
		style:      style,
		span:       span,
		rotorAngle: o.RotorAngle,
		glow:       o.Glow,
		hullLin:    hullLin,
		trimLin:    trimLin,
		glowLin:    glowLin,
		seed:       o.Seed,
	}, pal, nil
}

// BuildMeshDrone generates a procedural flying UAV / drone centered at (0, 0, 0) facing +Z.
func BuildMeshDrone(opts DroneOptions) (*scenemodel.Built, DroneReport, error) {
	norm, pal, err := mdrnNormalizeOptions(opts)
	if err != nil {
		return nil, DroneReport{}, err
	}

	bs := &mdrnBuilderSet{}
	rng := mdrnNewRNG(norm.seed)
	var rotorCount int

	switch norm.style {
	case DroneStyleQuad:
		rotorCount = mdrnBuildQuad(bs, norm, rng)
	case DroneStyleOrb:
		rotorCount = mdrnBuildOrb(bs, norm, rng)
	case DroneStyleHex:
		rotorCount = mdrnBuildHex(bs, norm, rng)
	case DroneStyleCombat:
		rotorCount = mdrnBuildCombat(bs, norm, rng)
	case DroneStyleWing:
		rotorCount = mdrnBuildWing(bs, norm, rng)
	}

	// Center the complete flying drone cleanly around (0, 0, 0) for AI controllers.
	mdrnCenterBuilderSet(bs)

	var glowEmissive math3d.Vec3
	glowBase := math3d.Vec4{X: norm.glowLin[0], Y: norm.glowLin[1], Z: norm.glowLin[2], W: 1}
	glowRough := pal.glowRough
	if norm.glow {
		glowEmissive = math3d.Vec3{
			X: norm.glowLin[0] * pal.emissiveGain,
			Y: norm.glowLin[1] * pal.emissiveGain,
			Z: norm.glowLin[2] * pal.emissiveGain,
		}
	} else {
		glowBase = math3d.Vec4{
			X: norm.glowLin[0] * 0.25,
			Y: norm.glowLin[1] * 0.25,
			Z: norm.glowLin[2] * 0.25,
			W: 1,
		}
		glowRough = 0.22
	}

	type mdrnSlot struct {
		name      string
		builder   *mdrnMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mdrnSlot{
		{
			name:      "drone_hull",
			builder:   &bs.hull,
			color:     math3d.Vec4{X: norm.hullLin[0], Y: norm.hullLin[1], Z: norm.hullLin[2], W: 1},
			roughness: pal.hullRough,
			metallic:  pal.hullMetal,
		},
		{
			name:      "drone_trim",
			builder:   &bs.trim,
			color:     math3d.Vec4{X: norm.trimLin[0], Y: norm.trimLin[1], Z: norm.trimLin[2], W: 1},
			roughness: pal.trimRough,
			metallic:  pal.trimMetal,
		},
		{
			name:      "drone_glow",
			builder:   &bs.glow,
			color:     glowBase,
			roughness: glowRough,
			metallic:  0.0,
			emissive:  glowEmissive,
		},
	}

	bounds := scenecore4.Box{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.WithArea(sl.builder.pos, sl.builder.idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := authorcore.GenerateGLTFAwareTangents(&mesh); err != nil || len(mesh.Tangents) != len(mesh.Positions) {
			mesh.Tangents = nil
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, DroneReport{}, fmt.Errorf("gen mesh drone: style %q produced no geometry", norm.style)
	}

	nodeName := "drone_" + string(norm.style)
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, DroneReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	report := DroneReport{
		Style:       norm.style,
		Span:        bounds.Max[0] - bounds.Min[0],
		RotorAngle:  norm.rotorAngle,
		Glow:        norm.glow,
		Rotors:      rotorCount,
		Seed:        norm.seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, report, nil
}

// WriteMeshDroneGLB builds the requested procedural drone and writes it as a binary glTF (.glb) file.
func WriteMeshDroneGLB(path string, opts DroneOptions) (DroneReport, error) {
	if strings.TrimSpace(path) == "" {
		return DroneReport{}, fmt.Errorf("gen mesh drone: output path is empty")
	}
	built, report, err := BuildMeshDrone(opts)
	if err != nil {
		return DroneReport{}, err
	}
	glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return DroneReport{}, fmt.Errorf("gen mesh drone: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return DroneReport{}, err
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		return DroneReport{}, err
	}
	report.File = path
	report.Bytes = len(glbBytes)
	report.Meshes = glbReport.Meshes
	return report, nil
}

// -----------------------------------------------------------------------------
// Style 1: quad — 4-arm cyberpunk/recon quadcopter with ducted rotors & gimbal
// -----------------------------------------------------------------------------

func mdrnBuildQuad(bs *mdrnBuilderSet, o mdrnNormOpts, rng *mdrnRNG) int {
	S := o.span
	// Subtle deterministic seed variations (symmetric across X).
	jitterLen := 1.0 + (rng.Float64()-0.5)*0.04
	antH := S * (0.075 + rng.Float64()*0.025)

	// Central chamfered composite chassis.
	mdrnAddChamferedBox(&bs.hull, 0, 0, 0, S*0.11, S*0.042, S*0.16*jitterLen, S*0.028)
	// Upper battery / avionics canopy fairing.
	mdrnAddChamferedBox(&bs.hull, 0, S*0.048, -S*0.01, S*0.078, S*0.024, S*0.115*jitterLen, S*0.020)
	// Lower carbon electronics belly plate.
	mdrnAddChamferedBox(&bs.trim, 0, -S*0.044, 0, S*0.088, S*0.012, S*0.125, S*0.018)

	// Rear telemetry antenna & rear status LED.
	mdrnAddCylinder(&bs.trim, [3]float64{0, S * 0.068, -S * 0.085}, [3]float64{0, S*0.068 + antH, -S * 0.095}, S*0.006, S*0.003, 8, true, true)
	mdrnAddSphere(&bs.glow, 0, S*0.015, -S*0.162*jitterLen, S*0.016, S*0.008, S*0.008, 10, 6)

	// 4 symmetrical diagonal rotor booms with ducted guards and spinning props.
	// Outer duct tip reaches X = ±0.50*S.
	ductOuterR := S * 0.145
	ductInnerR := S * 0.128
	ductH := S * 0.042
	armCenterX := S*0.50 - ductOuterR
	armCenterZ := S * 0.31

	arms := [4][3]float64{
		{-armCenterX, S * 0.015, armCenterZ},  // front-left
		{armCenterX, S * 0.015, armCenterZ},   // front-right
		{-armCenterX, S * 0.015, -armCenterZ}, // rear-left
		{armCenterX, S * 0.015, -armCenterZ},  // rear-right
	}
	dirs := [4]float64{1, -1, -1, 1}

	for i, tip := range arms {
		sx := 1.0
		if tip[0] < 0 {
			sx = -1.0
		}
		sz := 1.0
		if tip[2] < 0 {
			sz = -1.0
		}
		root := [3]float64{sx * S * 0.075, S * 0.002, sz * S * 0.095}
		// Carbon boom strut.
		mdrnAddCylinder(&bs.trim, root, [3]float64{tip[0], tip[1] - S*0.012, tip[2]}, S*0.016, S*0.013, 8, true, true)
		// Motor stator housing.
		mdrnAddCylinder(&bs.trim,
			[3]float64{tip[0], tip[1] - S*0.026, tip[2]},
			[3]float64{tip[0], tip[1] + S*0.016, tip[2]},
			S*0.026, S*0.024, 14, true, true)
		// Ducted rotor shroud ring.
		mdrnAddRingTube(&bs.hull, tip[0], tip[1]+S*0.008, tip[2], ductOuterR, ductInnerR, ductH, 24)
		// Cross-struts tying motor hub to duct wall.
		for k := range 3 {
			ang := float64(k) * (2.0 * math.Pi / 3.0)
			dx := math.Cos(ang) * ductInnerR
			dz := math.Sin(ang) * ductInnerR
			mdrnAddCylinder(&bs.trim,
				[3]float64{tip[0], tip[1] - S*0.010, tip[2]},
				[3]float64{tip[0] + dx, tip[1] - S*0.006, tip[2] + dz},
				S*0.006, S*0.005, 6, true, true)
		}
		// Spinning 2-blade propeller.
		mdrnAddRotorY(&bs.trim, tip[0], tip[1]+S*0.018, tip[2], ductInnerR*0.92, 2, o.rotorAngle*dirs[i]+float64(i)*22.5, S*0.018)
		// Outer rim navigation LED.
		ledDir := mdrnNormalize64([3]float64{tip[0], 0, tip[2]})
		mdrnAddSphere(&bs.glow,
			tip[0]+ledDir[0]*(ductOuterR+S*0.003),
			tip[1]+S*0.008,
			tip[2]+ledDir[2]*(ductOuterR+S*0.003),
			S*0.010, S*0.007, S*0.010, 10, 6)
	}

	// Twin landing skids under chassis.
	skidY := -S * 0.135
	skidX := S * 0.125
	skidHalfL := S * 0.145
	for _, side := range []float64{-1, 1} {
		x := side * skidX
		// Horizontal runner tube.
		mdrnAddCylinder(&bs.trim, [3]float64{x, skidY, -skidHalfL}, [3]float64{x, skidY, skidHalfL}, S*0.009, S*0.009, 8, true, true)
		// Front & rear angled legs.
		mdrnAddCylinder(&bs.trim, [3]float64{side * S * 0.068, -S * 0.044, S * 0.075}, [3]float64{x, skidY, S * 0.085}, S*0.008, S*0.008, 8, true, true)
		mdrnAddCylinder(&bs.trim, [3]float64{side * S * 0.068, -S * 0.044, -S * 0.075}, [3]float64{x, skidY, -S * 0.085}, S*0.008, S*0.008, 8, true, true)
	}

	// Front underslung gimbal camera facing +Z.
	camZ := S * 0.165 * jitterLen
	camY := -S * 0.065
	// Gimbal yoke mount.
	mdrnAddBox(&bs.trim, 0, -S*0.048, camZ-S*0.015, S*0.052, S*0.022, S*0.036)
	// Camera sphere housing.
	mdrnAddSphere(&bs.trim, 0, camY, camZ, S*0.034, S*0.032, S*0.036, 14, 10)
	// Lens barrel ring.
	mdrnAddCylinder(&bs.trim, [3]float64{0, camY, camZ + S*0.022}, [3]float64{0, camY, camZ + S*0.044}, S*0.022, S*0.020, 14, true, true)
	// Glowing sensor eye lens facing +Z.
	mdrnAddSphere(&bs.glow, 0, camY, camZ+S*0.042, S*0.016, S*0.016, S*0.008, 12, 8)

	return 4
}

// -----------------------------------------------------------------------------
// Style 2: orb — Sci-fi hovering patrol probe with cyclops eye & rear thrusters
// -----------------------------------------------------------------------------

func mdrnBuildOrb(bs *mdrnBuilderSet, o mdrnNormOpts, rng *mdrnRNG) int {
	S := o.span
	R := S * 0.43
	antScale := 1.0 + (rng.Float64()-0.5)*0.08

	// Upper and lower armored hemispheres separated by an equatorial dark armor seam.
	mdrnAddSphereBand(&bs.hull, 0, 0, 0, R, 0.07, math.Pi*0.495, 28, 12)
	mdrnAddSphereBand(&bs.hull, 0, 0, 0, R, -math.Pi*0.495, -0.07, 28, 12)
	// Recessed equatorial dark titanium seam ring.
	mdrnAddCylinder(&bs.trim, [3]float64{0, -R * 0.085, 0}, [3]float64{0, R * 0.085, 0}, R*0.975, R*0.975, 28, true, true)
	// Top and bottom armored pole caps.
	mdrnAddCylinder(&bs.trim, [3]float64{0, R * 0.94, 0}, [3]float64{0, R * 1.02, 0}, R*0.28, R*0.22, 18, true, true)
	mdrnAddCylinder(&bs.trim, [3]float64{0, -R * 1.02, 0}, [3]float64{0, -R * 0.94, 0}, R*0.24, R*0.30, 18, true, true)

	// Symmetrical lateral ear-pod stabilizers bringing span to ~S.
	podOuterX := S * 0.50
	for _, side := range []float64{-1, 1} {
		mdrnAddCylinder(&bs.trim,
			[3]float64{side * R * 0.92, 0, 0},
			[3]float64{side * (podOuterX - S*0.025), 0, 0},
			R*0.24, R*0.20, 16, true, true)
		mdrnAddCylinder(&bs.hull,
			[3]float64{side * (podOuterX - S*0.028), 0, 0},
			[3]float64{side * podOuterX, 0, 0},
			R*0.17, R*0.12, 16, true, true)
		// Side navigation LED strip.
		mdrnAddSphere(&bs.glow, side*(podOuterX-S*0.008), 0, R*0.14, S*0.012, S*0.012, S*0.012, 10, 6)
	}

	// Front (+Z) cyclops scanner eye bezel & glowing optical core.
	mdrnAddCylinder(&bs.trim,
		[3]float64{0, 0, R * 0.80},
		[3]float64{0, 0, R * 1.05},
		R*0.34, R*0.28, 22, true, true)
	mdrnAddRingTubeZ(&bs.hull, 0, 0, R*1.02, R*0.31, R*0.23, R*0.08, 22)
	mdrnAddSphere(&bs.glow, 0, 0, R*1.01, R*0.21, R*0.21, R*0.11, 18, 12)
	// Flanking twin micro-sensor lenses.
	for _, side := range []float64{-1, 1} {
		mdrnAddCylinder(&bs.trim,
			[3]float64{side * R * 0.42, -R * 0.04, R * 0.78},
			[3]float64{side * R * 0.44, -R * 0.04, R * 0.94},
			R*0.07, R*0.055, 12, true, true)
		mdrnAddSphere(&bs.glow, side*R*0.44, -R*0.04, R*0.94, R*0.042, R*0.042, R*0.025, 10, 6)
	}

	// 3 rear (-Z) thruster nozzles arranged in a triangle + internal spinning turbine vanes.
	thrusters := [3][2]float64{
		{0, R * 0.34},
		{-R * 0.32, -R * 0.24},
		{R * 0.32, -R * 0.24},
	}
	for i, th := range thrusters {
		p0 := [3]float64{th[0] * 0.85, th[1] * 0.85, -R * 0.78}
		p1 := [3]float64{th[0], th[1], -R * 1.10}
		mdrnAddCylinder(&bs.trim, p0, p1, R*0.15, R*0.19, 16, true, true)
		// Glowing ion core inside each nozzle.
		mdrnAddSphere(&bs.glow, th[0], th[1], -R*1.05, R*0.11, R*0.11, R*0.04, 12, 8)
		// Spinning impeller vane inside each thruster (honors -rotor-angle).
		dir := 1.0
		if i == 2 {
			dir = -1.0
		}
		mdrnAddRotorZ(&bs.trim, th[0], th[1], -R*1.09, R*0.14, 3, o.rotorAngle*dir+float64(i)*40, R*0.03)
	}

	// Dorsal swept antenna spikes.
	for _, side := range []float64{-1, 1} {
		base := [3]float64{side * R * 0.26, R * 0.88, -R * 0.22}
		tip := [3]float64{side * R * 0.38, R * (1.38 * antScale), -R * 0.56}
		mdrnAddCylinder(&bs.trim, base, tip, R*0.026, R*0.010, 8, true, true)
		mdrnAddSphere(&bs.glow, tip[0], tip[1], tip[2], R*0.022, R*0.022, R*0.022, 8, 6)
	}

	return 3
}

// -----------------------------------------------------------------------------
// Style 3: hex — Heavy 6-rotor cargo delivery hexacopter with cargo box bay
// -----------------------------------------------------------------------------

func mdrnBuildHex(bs *mdrnBuilderSet, o mdrnNormOpts, rng *mdrnRNG) int {
	S := o.span
	cargoScale := 1.0 + (rng.Float64()-0.5)*0.05

	// Heavy hexagonal central frame & top avionics cowling.
	mdrnAddCylinder(&bs.hull, [3]float64{0, -S * 0.025, 0}, [3]float64{0, S * 0.042, 0}, S*0.165, S*0.150, 6, true, true)
	mdrnAddCylinder(&bs.hull, [3]float64{0, S * 0.042, 0}, [3]float64{0, S * 0.072, 0}, S*0.125, S*0.095, 6, true, true)
	mdrnAddCylinder(&bs.trim, [3]float64{0, -S * 0.040, 0}, [3]float64{0, -S * 0.024, 0}, S*0.145, S*0.155, 6, true, true)

	// 6 radial boom arms at 0, 60, 120, 180, 240, 300 deg (X span = 2*(armR + rotorR) = S).
	rotorR := S * 0.125
	armR := S*0.50 - rotorR
	for i := range 6 {
		ang := float64(i) * (math.Pi / 3.0)
		cx := math.Cos(ang) * armR
		cz := math.Sin(ang) * armR
		rx := math.Cos(ang) * S * 0.13
		rz := math.Sin(ang) * S * 0.13
		// Tubular industrial boom.
		mdrnAddCylinder(&bs.trim, [3]float64{rx, S * 0.008, rz}, [3]float64{cx, S * 0.020, cz}, S*0.017, S*0.014, 8, true, true)
		// Heavy brushless motor housing.
		mdrnAddCylinder(&bs.trim, [3]float64{cx, -S * 0.010, cz}, [3]float64{cx, S * 0.044, cz}, S*0.028, S*0.026, 14, true, true)
		// 3-blade heavy lift propeller.
		dir := 1.0
		if i%2 == 1 {
			dir = -1.0
		}
		mdrnAddRotorY(&bs.trim, cx, S*0.048, cz, rotorR, 3, o.rotorAngle*dir+float64(i)*30, S*0.020)
		// Underside motor status LED.
		mdrnAddSphere(&bs.glow, cx, -S*0.014, cz, S*0.011, S*0.008, S*0.011, 10, 6)
	}

	// Wide splayed landing legs clearing the underslung cargo container.
	skidY := -S * 0.245
	skidX := S * 0.195
	skidHalfL := S * 0.185
	for _, side := range []float64{-1, 1} {
		x := side * skidX
		mdrnAddCylinder(&bs.trim, [3]float64{x, skidY, -skidHalfL}, [3]float64{x, skidY, skidHalfL}, S*0.012, S*0.012, 8, true, true)
		mdrnAddCylinder(&bs.trim, [3]float64{side * S * 0.10, -S * 0.036, S * 0.085}, [3]float64{x, skidY, S * 0.115}, S*0.010, S*0.010, 8, true, true)
		mdrnAddCylinder(&bs.trim, [3]float64{side * S * 0.10, -S * 0.036, -S * 0.085}, [3]float64{x, skidY, -S * 0.115}, S*0.010, S*0.010, 8, true, true)
		// Cross-brace bar.
		mdrnAddCylinder(&bs.trim, [3]float64{side * S * 0.145, -S * 0.140, -S * 0.100}, [3]float64{side * S * 0.145, -S * 0.140, S * 0.100}, S*0.008, S*0.008, 8, true, true)
	}

	// Underslung detachable cargo box bay.
	boxW := S * 0.22 * cargoScale
	boxH := S * 0.145
	boxL := S * 0.25 * cargoScale
	boxY := -S * 0.135
	// Detachable clamp rails connecting frame to cargo crate.
	for _, side := range []float64{-1, 1} {
		mdrnAddBox(&bs.trim, side*boxW*0.38, -S*0.052, 0, S*0.022, S*0.030, boxL*0.86)
	}
	// Main chamfered cargo container body.
	mdrnAddChamferedBox(&bs.hull, 0, boxY, 0, boxW*0.5, boxH*0.5, boxL*0.5, S*0.016)
	// Reinforced cargo straps & corner bands.
	mdrnAddBox(&bs.trim, 0, boxY, boxL*0.32, boxW*1.04, boxH*1.04, S*0.018)
	mdrnAddBox(&bs.trim, 0, boxY, -boxL*0.32, boxW*1.04, boxH*1.04, S*0.018)
	// Front cargo bay telemetry light strip (+Z).
	mdrnAddBox(&bs.glow, 0, boxY+boxH*0.24, boxL*0.505, boxW*0.42, S*0.014, S*0.010)

	// Front (+Z) optical navigation camera pod.
	mdrnAddBox(&bs.trim, 0, S*0.005, S*0.165, S*0.058, S*0.038, S*0.048)
	mdrnAddSphere(&bs.glow, 0, S*0.005, S*0.190, S*0.016, S*0.014, S*0.010, 12, 8)

	return 6
}

// -----------------------------------------------------------------------------
// Style 4: combat — Armored twin-ducted-fan hunter-killer gun-drone
// -----------------------------------------------------------------------------

func mdrnBuildCombat(bs *mdrnBuilderSet, o mdrnNormOpts, rng *mdrnRNG) int {
	S := o.span
	barrelExt := 1.0 + (rng.Float64()-0.5)*0.06

	// Armored central fuselage core.
	mdrnAddChamferedBox(&bs.hull, 0, 0, 0, S*0.115, S*0.068, S*0.21, S*0.030)
	// Sloped angular nose prow (+Z).
	mdrnAddOrientedBox(&bs.hull,
		[3]float64{0, S * 0.010, S * 0.235},
		[3]float64{1, 0, 0},
		mdrnNormalize64([3]float64{0, 0.94, 0.34}),
		mdrnNormalize64([3]float64{0, -0.34, 0.94}),
		S*0.088, S*0.045, S*0.075)
	// Dorsal armored spine ridge.
	mdrnAddChamferedBox(&bs.hull, 0, S*0.072, -S*0.03, S*0.075, S*0.026, S*0.175, S*0.018)
	// Rear thruster exhaust shroud (-Z).
	mdrnAddCylinder(&bs.trim, [3]float64{0, 0, -S * 0.19}, [3]float64{0, 0, -S * 0.27}, S*0.065, S*0.050, 14, true, true)
	mdrnAddSphere(&bs.glow, 0, 0, -S*0.265, S*0.034, S*0.024, S*0.012, 10, 6)

	// Angled side armor shoulder plates & twin ducted-fan nacelles (X span = S).
	ductOuterR := S * 0.185
	ductInnerR := S * 0.155
	ductH := S * 0.078
	nacelleX := S*0.50 - ductOuterR
	for i, side := range []float64{-1, 1} {
		// Armored pylon joining fuselage to duct.
		mdrnAddBox(&bs.trim, side*(S*0.115+nacelleX-ductOuterR)*0.5, S*0.010, -S*0.01, S*0.11, S*0.040, S*0.11)
		// Angled dorsal armor shield over pylon.
		mdrnAddOrientedBox(&bs.hull,
			[3]float64{side * S * 0.145, S * 0.056, -S * 0.01},
			mdrnNormalize64([3]float64{0.92, -side * 0.39, 0}),
			mdrnNormalize64([3]float64{side * 0.39, 0.92, 0}),
			[3]float64{0, 0, 1},
			S*0.065, S*0.014, S*0.105)
		// Heavy armored fan shroud.
		mdrnAddRingTube(&bs.hull, side*nacelleX, S*0.012, -S*0.01, ductOuterR, ductInnerR, ductH, 26)
		// Inner dark intake lip ring.
		mdrnAddRingTube(&bs.trim, side*nacelleX, S*0.012+ductH*0.42, -S*0.01, ductOuterR*0.96, ductInnerR*0.98, S*0.018, 26)
		// Central fan hub & 4 stator vanes.
		mdrnAddCylinder(&bs.trim,
			[3]float64{side * nacelleX, S*0.012 - ductH*0.45, -S * 0.01},
			[3]float64{side * nacelleX, S*0.012 + ductH*0.30, -S * 0.01},
			S*0.036, S*0.028, 14, true, true)
		for k := range 4 {
			ang := float64(k) * (math.Pi / 2.0)
			mdrnAddCylinder(&bs.trim,
				[3]float64{side * nacelleX, S*0.012 - ductH*0.25, -S * 0.01},
				[3]float64{side*nacelleX + math.Cos(ang)*ductInnerR, S*0.012 - ductH*0.25, -S*0.01 + math.Sin(ang)*ductInnerR},
				S*0.008, S*0.007, 6, true, true)
		}
		// 4-blade counter-rotating turbofan rotor.
		dir := 1.0
		if i == 1 {
			dir = -1.0
		}
		mdrnAddRotorY(&bs.trim, side*nacelleX, S*0.018, -S*0.01, ductInnerR*0.94, 4, o.rotorAngle*dir+float64(i)*15, S*0.024)
		// Nacelle forward threat indicator LED.
		mdrnAddSphere(&bs.glow, side*nacelleX, S*0.012, -S*0.01+ductOuterR+S*0.004, S*0.013, S*0.009, S*0.010, 10, 6)
	}

	// Front (+Z) recessed visor housing & glowing target-lock eye.
	mdrnAddBox(&bs.trim, 0, -S*0.005, S*0.255, S*0.115, S*0.044, S*0.055)
	mdrnAddSphere(&bs.glow, 0, -S*0.005, S*0.282, S*0.034, S*0.018, S*0.014, 14, 8)

	// Twin underslung micro-blaster weapon pods & barrels pointing +Z.
	for _, side := range []float64{-1, 1} {
		gx := side * S * 0.088
		gy := -S * 0.095
		// Weapon receiver housing.
		mdrnAddBox(&bs.trim, gx, gy, S*0.06, S*0.042, S*0.044, S*0.165)
		// Mounting pylon.
		mdrnAddBox(&bs.trim, gx, -S*0.062, S*0.04, S*0.022, S*0.036, S*0.085)
		// Primary blaster barrel + muzzle brake.
		bEnd := S * (0.295 * barrelExt)
		mdrnAddCylinder(&bs.trim, [3]float64{gx, gy, S * 0.135}, [3]float64{gx, gy, bEnd}, S*0.014, S*0.011, 12, true, true)
		mdrnAddCylinder(&bs.trim, [3]float64{gx, gy, bEnd - S*0.025}, [3]float64{gx, gy, bEnd + S*0.008}, S*0.017, S*0.016, 12, true, true)
		// Glowing energy charge rail along barrel underside.
		mdrnAddBox(&bs.glow, gx, gy-S*0.014, S*0.185, S*0.010, S*0.008, S*0.075)
	}

	// Rear angled twin stabilizer fins.
	for _, side := range []float64{-1, 1} {
		mdrnAddAirfoilWing(&bs.hull,
			[3]float64{side * S * 0.075, S * 0.045, -S * 0.11},
			[3]float64{side * S * 0.075, S * 0.045, -S * 0.23},
			[3]float64{side * S * 0.165, S * 0.145, -S * 0.17},
			[3]float64{side * S * 0.165, S * 0.145, -S * 0.25},
			S*0.016, S*0.009)
	}

	return 2
}

// -----------------------------------------------------------------------------
// Style 5: wing — Swept-delta stealth recon UAV glider with pusher prop
// -----------------------------------------------------------------------------

func mdrnBuildWing(bs *mdrnBuilderSet, o mdrnNormOpts, rng *mdrnRNG) int {
	S := o.span
	finScale := 1.0 + (rng.Float64()-0.5)*0.06

	// Blended chined stealth fuselage tapering to sharp nose (+Z) and engine pod (-Z).
	// Center fuselage section.
	mdrnAddChamferedBox(&bs.hull, 0, 0, 0, S*0.095, S*0.042, S*0.19, S*0.028)
	// Tapered stealth nose cone (+Z).
	mdrnAddCylinder(&bs.hull, [3]float64{0, -S * 0.004, S * 0.175}, [3]float64{0, -S * 0.008, S * 0.365}, S*0.068, S*0.010, 6, true, true)
	// Aft fuselage taper (-Z).
	mdrnAddCylinder(&bs.hull, [3]float64{0, 0, -S * 0.175}, [3]float64{0, 0, -S * 0.285}, S*0.066, S*0.036, 8, true, true)

	// Dorsal stealth air intake scoop.
	mdrnAddChamferedBox(&bs.hull, 0, S*0.048, -S*0.04, S*0.048, S*0.022, S*0.135, S*0.014)
	mdrnAddBox(&bs.trim, 0, S*0.048, S*0.028, S*0.072, S*0.028, S*0.016)

	// Swept-delta main wings reaching X = ±0.50*S.
	for _, side := range []float64{-1, 1} {
		rootLE := [3]float64{side * S * 0.075, 0, S * 0.165}
		rootTE := [3]float64{side * S * 0.075, 0, -S * 0.195}
		tipLE := [3]float64{side * S * 0.50, S * 0.022, -S * 0.115}
		tipTE := [3]float64{side * S * 0.50, S * 0.022, -S * 0.235}
		mdrnAddAirfoilWing(&bs.hull, rootLE, rootTE, tipLE, tipTE, S*0.036, S*0.012)

		// Wingtip navigation strobe LED.
		mdrnAddSphere(&bs.glow, side*S*0.498, S*0.022, -S*0.135, S*0.010, S*0.007, S*0.014, 10, 6)

		// Twin canted stealth V-tail fins.
		mdrnAddAirfoilWing(&bs.hull,
			[3]float64{side * S * 0.085, S * 0.018, -S * 0.105},
			[3]float64{side * S * 0.085, S * 0.018, -S * 0.225},
			[3]float64{side * S * 0.165, S * 0.135 * finScale, -S * 0.185},
			[3]float64{side * S * 0.165, S * 0.135 * finScale, -S * 0.265},
			S*0.016, S*0.008)
	}

	// Ventral recessed EO/IR reconnaissance sensor turret (+Z forward window).
	mdrnAddSphere(&bs.trim, 0, -S*0.044, S*0.135, S*0.036, S*0.028, S*0.042, 14, 10)
	mdrnAddSphere(&bs.glow, 0, -S*0.046, S*0.172, S*0.018, S*0.014, S*0.010, 12, 8)
	// Nose pitot / sensor needle.
	mdrnAddCylinder(&bs.trim, [3]float64{0, -S * 0.008, S * 0.355}, [3]float64{0, -S * 0.008, S * 0.405}, S*0.005, S*0.002, 6, true, true)

	// Rear (-Z) pusher propeller & exhaust spinner.
	mdrnAddCylinder(&bs.trim, [3]float64{0, 0, -S * 0.275}, [3]float64{0, 0, -S * 0.325}, S*0.034, S*0.012, 12, true, true)
	mdrnAddRotorZ(&bs.trim, 0, 0, -S*0.295, S*0.115, 3, o.rotorAngle, S*0.018)

	return 1
}

// -----------------------------------------------------------------------------
// Mesh builder & geometric primitives (mdrn prefix)
// -----------------------------------------------------------------------------

type mdrnMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mdrnBuilderSet struct {
	hull mdrnMeshBuilder
	trim mdrnMeshBuilder
	glow mdrnMeshBuilder
}

func mdrnCenterBuilderSet(bs *mdrnBuilderSet) {
	builders := []*mdrnMeshBuilder{&bs.hull, &bs.trim, &bs.glow}
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	anyVert := false
	for _, b := range builders {
		for _, p := range b.pos {
			anyVert = true
			minX = min(minX, float64(p.X))
			minY = min(minY, float64(p.Y))
			minZ = min(minZ, float64(p.Z))
			maxX = max(maxX, float64(p.X))
			maxY = max(maxY, float64(p.Y))
			maxZ = max(maxZ, float64(p.Z))
		}
	}
	if !anyVert {
		return
	}
	cx := float32((minX + maxX) * 0.5)
	cy := float32((minY + maxY) * 0.5)
	cz := float32((minZ + maxZ) * 0.5)
	for _, b := range builders {
		for i := range b.pos {
			b.pos[i].X = mdrnCleanZero(b.pos[i].X - cx)
			b.pos[i].Y = mdrnCleanZero(b.pos[i].Y - cy)
			b.pos[i].Z = mdrnCleanZero(b.pos[i].Z - cz)
		}
	}
}

func mdrnAddQuad(b *mdrnMeshBuilder, p0, p1, p2, p3, n [3]float64) {
	// Ensure winding matches outward normal n.
	e1 := mdrnSub64(p1, p0)
	e2 := mdrnSub64(p2, p0)
	if mdrnDot64(mdrnCross64(e1, e2), n) < 0 {
		p1, p3 = p3, p1
	}
	n = mdrnNormalize64(n)
	n32 := math3d.Vec3{
		X: mdrnCleanZero(float32(n[0])),
		Y: mdrnCleanZero(float32(n[1])),
		Z: mdrnCleanZero(float32(n[2])),
	}
	base := uint32(len(b.pos))
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for i := range 4 {
		b.pos = append(b.pos, math3d.Vec3{
			X: mdrnCleanZero(float32(pts[i][0])),
			Y: mdrnCleanZero(float32(pts[i][1])),
			Z: mdrnCleanZero(float32(pts[i][2])),
		})
		b.nrm = append(b.nrm, n32)
		b.uv = append(b.uv, uvs[i])
	}
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

func mdrnAddBox(b *mdrnMeshBuilder, cx, cy, cz, sx, sy, sz float64) {
	mdrnAddOrientedBox(b, [3]float64{cx, cy, cz},
		[3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1},
		sx*0.5, sy*0.5, sz*0.5)
}

func mdrnAddOrientedBox(b *mdrnMeshBuilder, c, ax, ay, az [3]float64, hx, hy, hz float64) {
	ax = mdrnNormalize64(ax)
	ay = mdrnNormalize64(ay)
	az = mdrnNormalize64(az)
	// Guarantee right-handed frame.
	if mdrnDot64(mdrnCross64(ax, ay), az) < 0 {
		az = mdrnNeg64(az)
	}
	corner := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			c[0] + ax[0]*(sx*hx) + ay[0]*(sy*hy) + az[0]*(sz*hz),
			c[1] + ax[1]*(sx*hx) + ay[1]*(sy*hy) + az[1]*(sz*hz),
			c[2] + ax[2]*(sx*hx) + ay[2]*(sy*hy) + az[2]*(sz*hz),
		}
	}
	// +X
	mdrnAddQuad(b, corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1), ax)
	// -X
	mdrnAddQuad(b, corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1), mdrnNeg64(ax))
	// +Y
	mdrnAddQuad(b, corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1), ay)
	// -Y
	mdrnAddQuad(b, corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1), mdrnNeg64(ay))
	// +Z
	mdrnAddQuad(b, corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1), az)
	// -Z
	mdrnAddQuad(b, corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1), mdrnNeg64(az))
}

// mdrnAddChamferedBox creates an extruded 8-sided chamfered rectangular prism along Y.
func mdrnAddChamferedBox(b *mdrnMeshBuilder, cx, cy, cz, hx, hy, hz, bevel float64) {
	bv := math.Min(bevel, math.Min(hx, hz)*0.45)
	if bv <= 1e-6 {
		mdrnAddBox(b, cx, cy, cz, hx*2, hy*2, hz*2)
		return
	}
	// 8 CCW vertices in XZ plane (viewed from +Y).
	ring := [8][2]float64{
		{cx + hx - bv, cz + hz},
		{cx + hx, cz + hz - bv},
		{cx + hx, cz - hz + bv},
		{cx + hx - bv, cz - hz},
		{cx - hx + bv, cz - hz},
		{cx - hx, cz - hz + bv},
		{cx - hx, cz + hz - bv},
		{cx - hx + bv, cz + hz},
	}
	y0 := cy - hy
	y1 := cy + hy
	for i := range 8 {
		j := (i + 1) % 8
		p0 := [3]float64{ring[i][0], y0, ring[i][1]}
		p1 := [3]float64{ring[j][0], y0, ring[j][1]}
		p2 := [3]float64{ring[j][0], y1, ring[j][1]}
		p3 := [3]float64{ring[i][0], y1, ring[i][1]}
		// Outward normal in XZ plane: edge = p1 - p0; outward = (edge.z, 0, -edge.x) or check against center.
		mid := [3]float64{(p0[0]+p1[0])*0.5 - cx, 0, (p0[2]+p1[2])*0.5 - cz}
		edge := mdrnSub64(p1, p0)
		n := mdrnNormalize64([3]float64{edge[2], 0, -edge[0]})
		if mdrnDot64(n, mid) < 0 {
			n = mdrnNeg64(n)
		}
		mdrnAddQuad(b, p0, p1, p2, p3, n)
	}
	// Top (+Y) and bottom (-Y) caps as triangle fans.
	mdrnAddPolygonCapY(b, ring[:], cx, cz, y1, 1)
	mdrnAddPolygonCapY(b, ring[:], cx, cz, y0, -1)
}

func mdrnAddPolygonCapY(b *mdrnMeshBuilder, ring [][2]float64, cx, cz, y, ny float64) {
	base := uint32(len(b.pos))
	n32 := math3d.Vec3{Y: float32(ny)}
	// Center vertex.
	b.pos = append(b.pos, math3d.Vec3{X: mdrnCleanZero(float32(cx)), Y: mdrnCleanZero(float32(y)), Z: mdrnCleanZero(float32(cz))})
	b.nrm = append(b.nrm, n32)
	b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})
	for _, pt := range ring {
		b.pos = append(b.pos, math3d.Vec3{X: mdrnCleanZero(float32(pt[0])), Y: mdrnCleanZero(float32(y)), Z: mdrnCleanZero(float32(pt[1]))})
		b.nrm = append(b.nrm, n32)
		b.uv = append(b.uv, math3d.Vec2{
			X: float32(0.5 + (pt[0]-cx)*2.0),
			Y: float32(0.5 + (pt[1]-cz)*2.0),
		})
	}
	n := len(ring)
	for i := range n {
		j := (i + 1) % n
		v1 := [3]float64{ring[i][0] - cx, 0, ring[i][1] - cz}
		v2 := [3]float64{ring[j][0] - cx, 0, ring[j][1] - cz}
		cr := mdrnCross64(v1, v2)
		if cr[1]*ny >= 0 {
			b.idx = append(b.idx, base, base+1+uint32(i), base+1+uint32(j))
		} else {
			b.idx = append(b.idx, base, base+1+uint32(j), base+1+uint32(i))
		}
	}
}

func mdrnAddCylinder(b *mdrnMeshBuilder, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mdrnSub64(p1, p0)
	length := mdrnLen64(axis)
	if length <= 1e-8 || segs < 3 {
		return
	}
	u := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(mdrnDot64(u, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	t1 := mdrnNormalize64(mdrnCross64(ref, u))
	t2 := mdrnNormalize64(mdrnCross64(u, t1))

	slope := (r0 - r1) / length
	base := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := [3]float64{
			t1[0]*ca + t2[0]*sa,
			t1[1]*ca + t2[1]*sa,
			t1[2]*ca + t2[2]*sa,
		}
		n := mdrnNormalize64([3]float64{
			rad[0] + u[0]*slope,
			rad[1] + u[1]*slope,
			rad[2] + u[2]*slope,
		})
		n32 := math3d.Vec3{X: mdrnCleanZero(float32(n[0])), Y: mdrnCleanZero(float32(n[1])), Z: mdrnCleanZero(float32(n[2]))}

		q0 := [3]float64{p0[0] + rad[0]*r0, p0[1] + rad[1]*r0, p0[2] + rad[2]*r0}
		q1 := [3]float64{p1[0] + rad[0]*r1, p1[1] + rad[1]*r1, p1[2] + rad[2]*r1}

		b.pos = append(b.pos,
			math3d.Vec3{X: mdrnCleanZero(float32(q0[0])), Y: mdrnCleanZero(float32(q0[1])), Z: mdrnCleanZero(float32(q0[2]))},
			math3d.Vec3{X: mdrnCleanZero(float32(q1[0])), Y: mdrnCleanZero(float32(q1[1])), Z: mdrnCleanZero(float32(q1[2]))},
		)
		b.nrm = append(b.nrm, n32, n32)
		b.uv = append(b.uv, math3d.Vec2{X: float32(frac), Y: 0}, math3d.Vec2{X: float32(frac), Y: 1})
	}
	for i := range segs {
		a := base + uint32(i*2)
		b0 := a + 1
		c := a + 2
		d := a + 3
		// Check winding on first quad to ensure outward normal.
		va := [3]float64{float64(b.pos[a].X), float64(b.pos[a].Y), float64(b.pos[a].Z)}
		vb := [3]float64{float64(b.pos[b0].X), float64(b.pos[b0].Y), float64(b.pos[b0].Z)}
		vc := [3]float64{float64(b.pos[c].X), float64(b.pos[c].Y), float64(b.pos[c].Z)}
		na := [3]float64{float64(b.nrm[a].X), float64(b.nrm[a].Y), float64(b.nrm[a].Z)}
		if mdrnDot64(mdrnCross64(mdrnSub64(vc, va), mdrnSub64(vb, va)), na) >= 0 {
			b.idx = append(b.idx, a, c, b0, c, d, b0)
		} else {
			b.idx = append(b.idx, a, b0, c, c, b0, d)
		}
	}

	if cap0 && r0 > 1e-6 {
		mdrnAddDiscCap(b, p0, t1, t2, mdrnNeg64(u), r0, segs)
	}
	if cap1 && r1 > 1e-6 {
		mdrnAddDiscCap(b, p1, t1, t2, u, r1, segs)
	}
}

func mdrnAddDiscCap(b *mdrnMeshBuilder, center, t1, t2, normal [3]float64, r float64, segs int) {
	normal = mdrnNormalize64(normal)
	n32 := math3d.Vec3{X: mdrnCleanZero(float32(normal[0])), Y: mdrnCleanZero(float32(normal[1])), Z: mdrnCleanZero(float32(normal[2]))}
	base := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: mdrnCleanZero(float32(center[0])), Y: mdrnCleanZero(float32(center[1])), Z: mdrnCleanZero(float32(center[2]))})
	b.nrm = append(b.nrm, n32)
	b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})

	ringPts := make([][3]float64, segs)
	for i := range segs {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p := [3]float64{
			center[0] + (t1[0]*ca+t2[0]*sa)*r,
			center[1] + (t1[1]*ca+t2[1]*sa)*r,
			center[2] + (t1[2]*ca+t2[2]*sa)*r,
		}
		ringPts[i] = p
		b.pos = append(b.pos, math3d.Vec3{X: mdrnCleanZero(float32(p[0])), Y: mdrnCleanZero(float32(p[1])), Z: mdrnCleanZero(float32(p[2]))})
		b.nrm = append(b.nrm, n32)
		b.uv = append(b.uv, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
	}
	for i := range segs {
		j := (i + 1) % segs
		e1 := mdrnSub64(ringPts[i], center)
		e2 := mdrnSub64(ringPts[j], center)
		if mdrnDot64(mdrnCross64(e1, e2), normal) >= 0 {
			b.idx = append(b.idx, base, base+1+uint32(i), base+1+uint32(j))
		} else {
			b.idx = append(b.idx, base, base+1+uint32(j), base+1+uint32(i))
		}
	}
}

// mdrnAddRingTube builds a hollow cylindrical duct shroud aligned with the Y axis.
func mdrnAddRingTube(b *mdrnMeshBuilder, cx, cy, cz, outerR, innerR, height float64, segs int) {
	y0 := cy - height*0.5
	y1 := cy + height*0.5
	for i := range segs {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		amid := (a0 + a1) * 0.5
		nout := [3]float64{math.Cos(amid), 0, math.Sin(amid)}
		nin := [3]float64{-math.Cos(amid), 0, -math.Sin(amid)}

		o00 := [3]float64{cx + c0*outerR, y0, cz + s0*outerR}
		o10 := [3]float64{cx + c1*outerR, y0, cz + s1*outerR}
		o11 := [3]float64{cx + c1*outerR, y1, cz + s1*outerR}
		o01 := [3]float64{cx + c0*outerR, y1, cz + s0*outerR}

		i00 := [3]float64{cx + c0*innerR, y0, cz + s0*innerR}
		i10 := [3]float64{cx + c1*innerR, y0, cz + s1*innerR}
		i11 := [3]float64{cx + c1*innerR, y1, cz + s1*innerR}
		i01 := [3]float64{cx + c0*innerR, y1, cz + s0*innerR}

		// Outer wall, inner wall, top rim, bottom rim.
		mdrnAddQuad(b, o00, o10, o11, o01, nout)
		mdrnAddQuad(b, i10, i00, i01, i11, nin)
		mdrnAddQuad(b, o01, o11, i11, i01, [3]float64{0, 1, 0})
		mdrnAddQuad(b, i00, i10, o10, o00, [3]float64{0, -1, 0})
	}
}

// mdrnAddRingTubeZ builds a hollow cylindrical bezel ring aligned with the Z axis.
func mdrnAddRingTubeZ(b *mdrnMeshBuilder, cx, cy, cz, outerR, innerR, depth float64, segs int) {
	z0 := cz - depth*0.5
	z1 := cz + depth*0.5
	for i := range segs {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		amid := (a0 + a1) * 0.5
		nout := [3]float64{math.Cos(amid), math.Sin(amid), 0}
		nin := [3]float64{-math.Cos(amid), -math.Sin(amid), 0}

		o00 := [3]float64{cx + c0*outerR, cy + s0*outerR, z0}
		o10 := [3]float64{cx + c1*outerR, cy + s1*outerR, z0}
		o11 := [3]float64{cx + c1*outerR, cy + s1*outerR, z1}
		o01 := [3]float64{cx + c0*outerR, cy + s0*outerR, z1}

		i00 := [3]float64{cx + c0*innerR, cy + s0*innerR, z0}
		i10 := [3]float64{cx + c1*innerR, cy + s1*innerR, z0}
		i11 := [3]float64{cx + c1*innerR, cy + s1*innerR, z1}
		i01 := [3]float64{cx + c0*innerR, cy + s0*innerR, z1}

		mdrnAddQuad(b, o00, o10, o11, o01, nout)
		mdrnAddQuad(b, i10, i00, i01, i11, nin)
		mdrnAddQuad(b, o01, o11, i11, i01, [3]float64{0, 0, 1})
		mdrnAddQuad(b, i00, i10, o10, o00, [3]float64{0, 0, -1})
	}
}

// mdrnAddSphere adds a UV ellipsoid centered at (cx, cy, cz).
func mdrnAddSphere(b *mdrnMeshBuilder, cx, cy, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 || rings < 2 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	base := uint32(len(b.pos))
	latMin := -math.Pi * 0.498
	latMax := math.Pi * 0.498
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		lat := latMin + v*(latMax-latMin)
		cl, sl := math.Cos(lat), math.Sin(lat)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			lon := u * 2.0 * math.Pi
			co, so := math.Cos(lon), math.Sin(lon)
			px := cx + rx*cl*co
			py := cy + ry*sl
			pz := cz + rz*cl*so
			nx, ny, nz := cl*co/rx, sl/ry, cl*so/rz
			n := mdrnNormalize64([3]float64{nx, ny, nz})
			b.pos = append(b.pos, math3d.Vec3{X: mdrnCleanZero(float32(px)), Y: mdrnCleanZero(float32(py)), Z: mdrnCleanZero(float32(pz))})
			b.nrm = append(b.nrm, math3d.Vec3{X: mdrnCleanZero(float32(n[0])), Y: mdrnCleanZero(float32(n[1])), Z: mdrnCleanZero(float32(n[2]))})
			b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for j := range rings {
		for i := range segs {
			a := base + uint32(j)*stride + uint32(i)
			b0 := a + 1
			c := a + stride
			d := c + 1
			va := [3]float64{float64(b.pos[a].X), float64(b.pos[a].Y), float64(b.pos[a].Z)}
			vb := [3]float64{float64(b.pos[b0].X), float64(b.pos[b0].Y), float64(b.pos[b0].Z)}
			vc := [3]float64{float64(b.pos[c].X), float64(b.pos[c].Y), float64(b.pos[c].Z)}
			na := [3]float64{float64(b.nrm[a].X), float64(b.nrm[a].Y), float64(b.nrm[a].Z)}
			if mdrnDot64(mdrnCross64(mdrnSub64(vb, va), mdrnSub64(vc, va)), na) >= 0 {
				b.idx = append(b.idx, a, b0, c, b0, d, c)
			} else {
				b.idx = append(b.idx, a, c, b0, b0, c, d)
			}
		}
	}
}

// mdrnAddSphereBand adds a latitude band of a sphere (used for split armored hemispheres on orb).
func mdrnAddSphereBand(b *mdrnMeshBuilder, cx, cy, cz, r, latMin, latMax float64, segs, rings int) {
	if segs < 4 || rings < 1 {
		return
	}
	base := uint32(len(b.pos))
	for j := 0; j <= rings; j++ {
		v := float64(j) / float64(rings)
		lat := latMin + v*(latMax-latMin)
		cl, sl := math.Cos(lat), math.Sin(lat)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			lon := u * 2.0 * math.Pi
			co, so := math.Cos(lon), math.Sin(lon)
			nx, ny, nz := cl*co, sl, cl*so
			b.pos = append(b.pos, math3d.Vec3{
				X: mdrnCleanZero(float32(cx + r*nx)),
				Y: mdrnCleanZero(float32(cy + r*ny)),
				Z: mdrnCleanZero(float32(cz + r*nz)),
			})
			b.nrm = append(b.nrm, math3d.Vec3{
				X: mdrnCleanZero(float32(nx)),
				Y: mdrnCleanZero(float32(ny)),
				Z: mdrnCleanZero(float32(nz)),
			})
			b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for j := range rings {
		for i := range segs {
			a := base + uint32(j)*stride + uint32(i)
			b0 := a + 1
			c := a + stride
			d := c + 1
			va := [3]float64{float64(b.pos[a].X), float64(b.pos[a].Y), float64(b.pos[a].Z)}
			vb := [3]float64{float64(b.pos[b0].X), float64(b.pos[b0].Y), float64(b.pos[b0].Z)}
			vc := [3]float64{float64(b.pos[c].X), float64(b.pos[c].Y), float64(b.pos[c].Z)}
			na := [3]float64{float64(b.nrm[a].X), float64(b.nrm[a].Y), float64(b.nrm[a].Z)}
			if mdrnDot64(mdrnCross64(mdrnSub64(vb, va), mdrnSub64(vc, va)), na) >= 0 {
				b.idx = append(b.idx, a, b0, c, b0, d, c)
			} else {
				b.idx = append(b.idx, a, c, b0, b0, c, d)
			}
		}
	}
}

// mdrnAddRotorY adds a horizontal multi-blade propeller rotating around +Y.
func mdrnAddRotorY(b *mdrnMeshBuilder, cx, cy, cz, radius float64, blades int, angleDeg, chord float64) {
	// Central spinner hub.
	mdrnAddCylinder(b, [3]float64{cx, cy - chord*0.28, cz}, [3]float64{cx, cy + chord*0.35, cz}, chord*0.55, chord*0.32, 12, true, true)
	baseRad := angleDeg * math.Pi / 180.0
	pitch := 14.0 * math.Pi / 180.0
	cp, sp := math.Cos(pitch), math.Sin(pitch)

	for i := range blades {
		ang := baseRad + float64(i)*2.0*math.Pi/float64(blades)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := [3]float64{ca, 0, sa}
		tang := [3]float64{-sa, 0, ca}
		up := [3]float64{0, 1, 0}
		// Pitched blade cross-section axes.
		bChord := [3]float64{tang[0]*cp + up[0]*sp, tang[1]*cp + up[1]*sp, tang[2]*cp + up[2]*sp}
		bThick := [3]float64{-tang[0]*sp + up[0]*cp, -tang[1]*sp + up[1]*cp, -tang[2]*sp + up[2]*cp}
		center := [3]float64{cx + radial[0]*radius*0.52, cy, cz + radial[2]*radius*0.52}
		mdrnAddOrientedBox(b, center, radial, bThick, bChord, radius*0.48, chord*0.10, chord*0.48)
	}
}

// mdrnAddRotorZ adds a vertical multi-blade pusher/impeller propeller rotating around Z.
func mdrnAddRotorZ(b *mdrnMeshBuilder, cx, cy, cz, radius float64, blades int, angleDeg, chord float64) {
	mdrnAddCylinder(b, [3]float64{cx, cy, cz + chord*0.25}, [3]float64{cx, cy, cz - chord*0.35}, chord*0.48, chord*0.22, 10, true, true)
	baseRad := angleDeg * math.Pi / 180.0
	pitch := 16.0 * math.Pi / 180.0
	cp, sp := math.Cos(pitch), math.Sin(pitch)

	for i := range blades {
		ang := baseRad + float64(i)*2.0*math.Pi/float64(blades)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := [3]float64{ca, sa, 0}
		tang := [3]float64{-sa, ca, 0}
		fwd := [3]float64{0, 0, 1}
		bChord := [3]float64{tang[0]*cp + fwd[0]*sp, tang[1]*cp + fwd[1]*sp, tang[2]*cp + fwd[2]*sp}
		bThick := [3]float64{-tang[0]*sp + fwd[0]*cp, -tang[1]*sp + fwd[1]*cp, -tang[2]*sp + fwd[2]*cp}
		center := [3]float64{cx + radial[0]*radius*0.52, cy + radial[1]*radius*0.52, cz}
		mdrnAddOrientedBox(b, center, radial, bChord, bThick, radius*0.48, chord*0.46, chord*0.10)
	}
}

// mdrnAddAirfoilWing adds a closed 3D swept tapered wing or fin panel.
func mdrnAddAirfoilWing(b *mdrnMeshBuilder, rootLE, rootTE, tipLE, tipTE [3]float64, rootThick, tipThick float64) {
	// Wing plane normal perpendicular to span and chord.
	spanVec := mdrnSub64(tipLE, rootLE)
	chordVec := mdrnSub64(rootTE, rootLE)
	wNorm := mdrnNormalize64(mdrnCross64(spanVec, chordVec))
	if wNorm[1] < 0 {
		wNorm = mdrnNeg64(wNorm)
	}

	off := func(p [3]float64, d float64) [3]float64 {
		return [3]float64{p[0] + wNorm[0]*d, p[1] + wNorm[1]*d, p[2] + wNorm[2]*d}
	}
	rLEt, rLEb := off(rootLE, rootThick*0.5), off(rootLE, -rootThick*0.5)
	rTEt, rTEb := off(rootTE, rootThick*0.22), off(rootTE, -rootThick*0.22)
	tLEt, tLEb := off(tipLE, tipThick*0.5), off(tipLE, -tipThick*0.5)
	tTEt, tTEb := off(tipTE, tipThick*0.22), off(tipTE, -tipThick*0.22)

	// Top & bottom surfaces.
	mdrnAddQuad(b, rLEt, tLEt, tTEt, rTEt, wNorm)
	mdrnAddQuad(b, rLEb, rTEb, tTEb, tLEb, mdrnNeg64(wNorm))

	// Leading edge, trailing edge, tip cap, root cap.
	leOut := mdrnNormalize64(mdrnCross64(wNorm, spanVec))
	if mdrnDot64(leOut, mdrnSub64(rootLE, rootTE)) < 0 {
		leOut = mdrnNeg64(leOut)
	}
	mdrnAddQuad(b, rLEb, tLEb, tLEt, rLEt, leOut)
	mdrnAddQuad(b, rTEb, rTEt, tTEt, tTEb, mdrnNeg64(leOut))

	tipOut := mdrnNormalize64(spanVec)
	mdrnAddQuad(b, tLEb, tTEb, tTEt, tLEt, tipOut)
	mdrnAddQuad(b, rLEb, rLEt, rTEt, rTEb, mdrnNeg64(tipOut))
}

// -----------------------------------------------------------------------------
// Math & deterministic SplitMix64 RNG helpers (mdrn prefix)
// -----------------------------------------------------------------------------

type mdrnRNG struct {
	state uint64
}

func mdrnNewRNG(seed int64) *mdrnRNG {
	return &mdrnRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mdrnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdrnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func mdrnSub64(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mdrnNeg64(v [3]float64) [3]float64 {
	return [3]float64{-v[0], -v[1], -v[2]}
}

func mdrnDot64(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mdrnCross64(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mdrnLen64(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mdrnNormalize64(v [3]float64) [3]float64 {
	l := mdrnLen64(v)
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mdrnCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}
