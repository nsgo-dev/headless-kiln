package authorcore

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// CauldronStyle identifies one of the 5 procedural cauldron / brewing vessel styles.
type CauldronStyle string

const (
	CauldronStyleWitch   CauldronStyle = "witch"
	CauldronStyleTripod  CauldronStyle = "tripod"
	CauldronStyleAlchemy CauldronStyle = "alchemy"
	CauldronStyleRitual  CauldronStyle = "ritual"
	CauldronStyleKettle  CauldronStyle = "kettle"

	// DefaultCauldronStyle is the default cauldron style when Style is empty.
	DefaultCauldronStyle CauldronStyle = CauldronStyleWitch
	// DefaultCauldronRadius is the default belly radius in metres.
	DefaultCauldronRadius = 0.36
	// DefaultCauldronHeight is the default witch cauldron height in metres.
	DefaultCauldronHeight = 0.55
	// DefaultCauldronSegments is the default radial segment count for lathe bodies.
	DefaultCauldronSegments = 20
	// MinCauldronSegments is the minimum allowed radial segment count.
	MinCauldronSegments = 6
	// MaxCauldronSegments is the maximum allowed radial segment count.
	MaxCauldronSegments = 96
	// MinCauldronRadius is the minimum allowed belly radius in metres.
	MinCauldronRadius = 0.08
	// MaxCauldronRadius is the maximum allowed belly radius in metres.
	MaxCauldronRadius = 5.0
	// MinCauldronHeight is the minimum allowed vessel/assembly height in metres.
	MinCauldronHeight = 0.10
	// MaxCauldronHeight is the maximum allowed vessel/assembly height in metres.
	MaxCauldronHeight = 10.0
	// DefaultCauldronSeed is the default deterministic RNG seed.
	DefaultCauldronSeed int64 = 1
)

// CauldronStyles returns all supported cauldron styles in canonical order.
func CauldronStyles() []CauldronStyle {
	return []CauldronStyle{
		CauldronStyleWitch,
		CauldronStyleTripod,
		CauldronStyleAlchemy,
		CauldronStyleRitual,
		CauldronStyleKettle,
	}
}

// CauldronStyleNames returns the canonical string names of all supported cauldron styles.
func CauldronStyleNames() []string {
	styles := CauldronStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// DefaultCauldronHeightForStyle returns the default height in metres for a given style.
func DefaultCauldronHeightForStyle(style CauldronStyle) float64 {
	switch style {
	case CauldronStyleTripod:
		return 1.45
	case CauldronStyleAlchemy:
		return 0.58
	case CauldronStyleRitual:
		return 0.62
	case CauldronStyleKettle:
		return 0.42
	default:
		return DefaultCauldronHeight
	}
}

// CauldronOptions configures BuildMeshCauldron and WriteMeshCauldronGLB.
type CauldronOptions struct {
	// Style selects the vessel archetype: witch, tripod, alchemy, ritual, kettle (default witch).
	Style CauldronStyle
	// Radius is the belly radius in metres (default 0.36).
	Radius float64
	// Height is the vessel/assembly height in metres (0 uses style default: 0.55 for witch, 1.45 for tripod, etc.).
	Height float64
	// Segments is the radial lathe segment count (6..96, default 20).
	Segments int
	// Liquid controls whether the interior liquid disc and bubbling spheres submesh are generated.
	Liquid bool
	// Glow controls whether the liquid material emits an HDR emissive glow.
	Glow bool
	// BodyColor is an optional sRGB #RRGGBB override for the vessel body material.
	BodyColor string
	// LiquidColor is an optional sRGB #RRGGBB override for the interior liquid material.
	LiquidColor string
	// TrimColor is an optional sRGB #RRGGBB override for handles, bands, legs, and tripod hardware.
	TrimColor string
	// Seed is the deterministic RNG seed for bubble placement and subtle surface variation.
	Seed int64
}

// DefaultCauldronOptions returns default cauldron generation settings.
func DefaultCauldronOptions() CauldronOptions {
	return CauldronOptions{
		Style:    DefaultCauldronStyle,
		Radius:   DefaultCauldronRadius,
		Height:   0,
		Segments: DefaultCauldronSegments,
		Liquid:   true,
		Glow:     true,
		Seed:     DefaultCauldronSeed,
	}
}

// CauldronReport summarizes the generated procedural cauldron geometry and materials.
type CauldronReport struct {
	Style       CauldronStyle  `json:"style"`
	Radius      float64        `json:"radius"`
	Height      float64        `json:"height"`
	Segments    int            `json:"segments"`
	Liquid      bool           `json:"liquid"`
	Glow        bool           `json:"glow"`
	Bubbles     int            `json:"bubbles"`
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

// ParseCauldronColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB [0, 1].
func ParseCauldronColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("gen mesh cauldron: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh cauldron: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mcldSRGBToLinear(r)),
		float32(mcldSRGBToLinear(g)),
		float32(mcldSRGBToLinear(b)),
	}, nil
}

func mcldSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

type mcldNormOpts struct {
	style     CauldronStyle
	radius    float64
	height    float64
	segments  int
	liquid    bool
	glow      bool
	bodyLin   [3]float32
	liquidLin [3]float32
	trimLin   [3]float32
	seed      int64
}

type mcldPalette struct {
	bodyHex      string
	bodyRough    float32
	bodyMetal    float32
	trimHex      string
	trimRough    float32
	trimMetal    float32
	liquidHex    string
	liquidRough  float32
	emissiveGain float32
	woodHex      string
	woodRough    float32
	woodMetal    float32
}

func mcldStylePalette(style CauldronStyle) mcldPalette {
	switch style {
	case CauldronStyleTripod:
		return mcldPalette{
			bodyHex:      "#24262a",
			bodyRough:    0.58,
			bodyMetal:    0.82,
			trimHex:      "#34373d",
			trimRough:    0.52,
			trimMetal:    0.88,
			liquidHex:    "#d4722c",
			liquidRough:  0.18,
			emissiveGain: 1.4,
			woodHex:      "#6b4628",
			woodRough:    0.78,
			woodMetal:    0.0,
		}
	case CauldronStyleAlchemy:
		return mcldPalette{
			bodyHex:      "#2e292b",
			bodyRough:    0.44,
			bodyMetal:    0.78,
			trimHex:      "#c89a42",
			trimRough:    0.32,
			trimMetal:    0.92,
			liquidHex:    "#39c8f0",
			liquidRough:  0.14,
			emissiveGain: 2.0,
			woodHex:      "#7a4e2c",
			woodRough:    0.72,
			woodMetal:    0.0,
		}
	case CauldronStyleRitual:
		return mcldPalette{
			bodyHex:      "#4c4f56",
			bodyRough:    0.84,
			bodyMetal:    0.08,
			trimHex:      "#9c783c",
			trimRough:    0.42,
			trimMetal:    0.84,
			liquidHex:    "#9c3ef5",
			liquidRough:  0.15,
			emissiveGain: 2.2,
			woodHex:      "#5a3d28",
			woodRough:    0.80,
			woodMetal:    0.0,
		}
	case CauldronStyleKettle:
		return mcldPalette{
			bodyHex:      "#2a2625",
			bodyRough:    0.55,
			bodyMetal:    0.84,
			trimHex:      "#443f3c",
			trimRough:    0.48,
			trimMetal:    0.88,
			liquidHex:    "#c25e28",
			liquidRough:  0.20,
			emissiveGain: 1.3,
			woodHex:      "#6b4426",
			woodRough:    0.75,
			woodMetal:    0.0,
		}
	default: // witch
		return mcldPalette{
			bodyHex:      "#25272b",
			bodyRough:    0.56,
			bodyMetal:    0.85,
			trimHex:      "#383b42",
			trimRough:    0.46,
			trimMetal:    0.90,
			liquidHex:    "#3be858",
			liquidRough:  0.14,
			emissiveGain: 2.0,
			woodHex:      "#6b4426",
			woodRough:    0.76,
			woodMetal:    0.0,
		}
	}
}

func mcldNormalizeOptions(o CauldronOptions) (mcldNormOpts, mcldPalette, error) {
	style := CauldronStyle(strings.ToLower(strings.TrimSpace(string(o.Style))))
	if style == "" {
		style = DefaultCauldronStyle
	}
	switch style {
	case CauldronStyleWitch, CauldronStyleTripod, CauldronStyleAlchemy, CauldronStyleRitual, CauldronStyleKettle:
	default:
		return mcldNormOpts{}, mcldPalette{}, fmt.Errorf("gen mesh cauldron: unknown style %q (want one of: %s)",
			o.Style, strings.Join(CauldronStyleNames(), ", "))
	}

	radius := o.Radius
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
		return mcldNormOpts{}, mcldPalette{}, fmt.Errorf("gen mesh cauldron: radius must be positive, got %v", o.Radius)
	}
	if radius == 0 {
		radius = DefaultCauldronRadius
	}
	if radius < MinCauldronRadius || radius > MaxCauldronRadius {
		return mcldNormOpts{}, mcldPalette{}, fmt.Errorf("gen mesh cauldron: radius must be in [%.2f, %.2f], got %v",
			MinCauldronRadius, MaxCauldronRadius, radius)
	}

	height := o.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return mcldNormOpts{}, mcldPalette{}, fmt.Errorf("gen mesh cauldron: height must be positive, got %v", o.Height)
	}
	if height == 0 {
		height = DefaultCauldronHeightForStyle(style)
	}
	if height < MinCauldronHeight || height > MaxCauldronHeight {
		return mcldNormOpts{}, mcldPalette{}, fmt.Errorf("gen mesh cauldron: height must be in [%.2f, %.2f], got %v",
			MinCauldronHeight, MaxCauldronHeight, height)
	}

	segments := o.Segments
	if segments == 0 {
		segments = DefaultCauldronSegments
	}
	if segments < MinCauldronSegments || segments > MaxCauldronSegments {
		return mcldNormOpts{}, mcldPalette{}, fmt.Errorf("gen mesh cauldron: segments must be in [%d, %d], got %d",
			MinCauldronSegments, MaxCauldronSegments, segments)
	}

	pal := mcldStylePalette(style)

	bodyHex := strings.TrimSpace(o.BodyColor)
	if bodyHex == "" {
		bodyHex = pal.bodyHex
	}
	bodyLin, err := ParseCauldronColor(bodyHex)
	if err != nil {
		return mcldNormOpts{}, mcldPalette{}, diag.Usagef("-body-color: %v", err)
	}

	liquidHex := strings.TrimSpace(o.LiquidColor)
	if liquidHex == "" {
		liquidHex = pal.liquidHex
	}
	liquidLin, err := ParseCauldronColor(liquidHex)
	if err != nil {
		return mcldNormOpts{}, mcldPalette{}, diag.Usagef("-liquid-color: %v", err)
	}

	trimHex := strings.TrimSpace(o.TrimColor)
	if trimHex == "" {
		trimHex = pal.trimHex
	}
	trimLin, err := ParseCauldronColor(trimHex)
	if err != nil {
		return mcldNormOpts{}, mcldPalette{}, diag.Usagef("-trim-color: %v", err)
	}

	return mcldNormOpts{
		style:     style,
		radius:    radius,
		height:    height,
		segments:  segments,
		liquid:    o.Liquid,
		glow:      o.Glow,
		bodyLin:   bodyLin,
		liquidLin: liquidLin,
		trimLin:   trimLin,
		seed:      o.Seed,
	}, pal, nil
}

// BuildMeshCauldron generates a procedural RPG cauldron / brewing vessel as a scenemodel.Built.
func BuildMeshCauldron(opts CauldronOptions) (*scenemodel.Built, CauldronReport, error) {
	norm, pal, err := mcldNormalizeOptions(opts)
	if err != nil {
		return nil, CauldronReport{}, err
	}

	bs := &mcldBuilderSet{}
	rng := mcldNewRNG(norm.seed)
	var bubbleCount int

	switch norm.style {
	case CauldronStyleWitch:
		bubbleCount = mcldBuildWitch(bs, norm, rng)
	case CauldronStyleTripod:
		bubbleCount = mcldBuildTripod(bs, norm, rng)
	case CauldronStyleAlchemy:
		bubbleCount = mcldBuildAlchemy(bs, norm, rng)
	case CauldronStyleRitual:
		bubbleCount = mcldBuildRitual(bs, norm, rng)
	case CauldronStyleKettle:
		bubbleCount = mcldBuildKettle(bs, norm, rng)
	}

	// Ground the complete assembly cleanly at Y = 0.
	mcldGroundBuilderSet(bs)

	woodLin, _ := ParseCauldronColor(pal.woodHex)
	var liquidEmissive math3d.Vec3
	if norm.glow {
		liquidEmissive = math3d.Vec3{
			X: norm.liquidLin[0] * pal.emissiveGain,
			Y: norm.liquidLin[1] * pal.emissiveGain,
			Z: norm.liquidLin[2] * pal.emissiveGain,
		}
	}

	type mcldSlot struct {
		name      string
		builder   *mcldMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mcldSlot{
		{
			name:      "cauldron_body",
			builder:   &bs.body,
			color:     math3d.Vec4{X: norm.bodyLin[0], Y: norm.bodyLin[1], Z: norm.bodyLin[2], W: 1},
			roughness: pal.bodyRough,
			metallic:  pal.bodyMetal,
		},
		{
			name:      "cauldron_trim",
			builder:   &bs.trim,
			color:     math3d.Vec4{X: norm.trimLin[0], Y: norm.trimLin[1], Z: norm.trimLin[2], W: 1},
			roughness: pal.trimRough,
			metallic:  pal.trimMetal,
		},
		{
			name:      "cauldron_wood",
			builder:   &bs.wood,
			color:     math3d.Vec4{X: woodLin[0], Y: woodLin[1], Z: woodLin[2], W: 1},
			roughness: pal.woodRough,
			metallic:  pal.woodMetal,
		},
		{
			name:      "cauldron_liquid",
			builder:   &bs.liquid,
			color:     math3d.Vec4{X: norm.liquidLin[0], Y: norm.liquidLin[1], Z: norm.liquidLin[2], W: 1},
			roughness: pal.liquidRough,
			metallic:  0.0,
			emissive:  liquidEmissive,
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
			Indices:   sl.builder.idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := GenerateGLTFAwareTangents(&mesh); err != nil || len(mesh.Tangents) != len(mesh.Positions) {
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
		return nil, CauldronReport{}, fmt.Errorf("gen mesh cauldron: style %q produced no geometry", norm.style)
	}

	nodeName := "cauldron_" + string(norm.style)
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, CauldronReport{}, err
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

	report := CauldronReport{
		Style:       norm.style,
		Radius:      norm.radius,
		Height:      bounds.Max[1] - bounds.Min[1],
		Segments:    norm.segments,
		Liquid:      norm.liquid,
		Glow:        norm.glow && norm.liquid,
		Bubbles:     bubbleCount,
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

// WriteMeshCauldronGLB builds the requested procedural cauldron and writes it as a binary glTF (.glb) file.
func WriteMeshCauldronGLB(path string, opts CauldronOptions) (CauldronReport, error) {
	if strings.TrimSpace(path) == "" {
		return CauldronReport{}, fmt.Errorf("gen mesh cauldron: output path is empty")
	}
	built, report, err := BuildMeshCauldron(opts)
	if err != nil {
		return CauldronReport{}, err
	}
	glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return CauldronReport{}, fmt.Errorf("gen mesh cauldron: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return CauldronReport{}, err
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		return CauldronReport{}, err
	}
	report.File = path
	report.Bytes = len(glbBytes)
	report.Meshes = glbReport.Meshes
	return report, nil
}

// -----------------------------------------------------------------------------
// Style 1: witch — Cast-iron pot-bellied cauldron, 3 splayed feet, twin rings
// -----------------------------------------------------------------------------

func mcldBuildWitch(bs *mcldBuilderSet, o mcldNormOpts, rng *mcldRNG) int {
	R := o.radius
	H := o.height
	segs := o.segments

	footH := H * 0.16
	bodyBot := footH * 0.72
	bodyH := H - bodyBot
	wall := math.Max(R*0.075, 0.012)
	neckR := R * 0.78
	lipR := R * 0.89

	// Pot-bellied cast-iron vessel profile (bottom -> belly -> neck -> flared lip -> inner cavity).
	profile := []mcldProfilePt{
		{r: 0, y: bodyBot},
		{r: R * 0.42, y: bodyBot + bodyH*0.01},
		{r: R * 0.74, y: bodyBot + bodyH*0.10},
		{r: R * 0.96, y: bodyBot + bodyH*0.28},
		{r: R * 1.00, y: bodyBot + bodyH*0.48},
		{r: R * 0.94, y: bodyBot + bodyH*0.68},
		{r: neckR, y: bodyBot + bodyH*0.84},
		{r: lipR, y: bodyBot + bodyH*0.95},
		{r: lipR, y: bodyBot + bodyH*1.00},
		{r: lipR - wall*0.75, y: bodyBot + bodyH*1.00},
		{r: neckR - wall, y: bodyBot + bodyH*0.85},
		{r: R*0.88 - wall, y: bodyBot + bodyH*0.52},
		{r: R*0.62 - wall, y: bodyBot + bodyH*0.18},
		{r: 0, y: bodyBot + bodyH*0.12},
	}
	mcldAddLathe(&bs.body, profile, segs)

	// Decorative cast waist bead around the widest belly.
	mcldAddTorus(&bs.trim, [3]float64{0, bodyBot + bodyH*0.50, 0}, R*1.005, wall*0.42, segs, 8)

	// 3 stubby splayed lion/peg feet evenly spaced around the underside.
	for i := range 3 {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		top := [3]float64{ca * R * 0.56, bodyBot + bodyH*0.12, sa * R * 0.56}
		bot := [3]float64{ca * R * 0.74, 0, sa * R * 0.74}
		mcldAddFrustum(&bs.body, bot, top, R*0.105, R*0.135, 10)
		// Rounded foot pad at ground contact.
		mcldAddSphere(&bs.body, [3]float64{bot[0], R * 0.055, bot[2]}, R*0.115, 10, 6)
	}

	// Twin side ear lugs + hanging iron ring handles on +X and -X.
	lugY := bodyBot + bodyH*0.68
	lugR := R * 0.94
	ringMajor := R * 0.22
	ringTube := math.Max(R*0.036, 0.008)
	for _, sign := range []float64{-1, 1} {
		lugInner := [3]float64{sign * (lugR - wall*0.5), lugY, 0}
		lugOuter := [3]float64{sign * (lugR + R*0.12), lugY, 0}
		mcldAddFrustum(&bs.trim, lugInner, lugOuter, R*0.07, R*0.06, 8)
		mcldAddSphere(&bs.trim, lugOuter, R*0.062, 8, 6)

		// Hanging ring tilted slightly outward from the belly.
		ringCenter := [3]float64{sign * (lugR + R*0.16), lugY - ringMajor*0.85, 0}
		mcldAddVerticalRing(&bs.trim, ringCenter, ringMajor, ringTube, sign, 0.22, 16, 8)
	}

	if o.liquid {
		liqY := bodyBot + bodyH*0.83
		liqR := neckR - wall*0.85
		return mcldAddLiquidAndBubbles(&bs.liquid, liqY, liqR, segs, rng, 14)
	}
	return 0
}

// -----------------------------------------------------------------------------
// Style 2: tripod — Camp iron kettle suspended from a tall 3-legged tripod
// -----------------------------------------------------------------------------

func mcldBuildTripod(bs *mcldBuilderSet, o mcldNormOpts, rng *mcldRNG) int {
	R := o.radius
	H := o.height
	segs := o.segments

	// Tall 3-legged wrought-iron tripod frame.
	apexY := H * 0.94
	spreadR := math.Max(R*1.85, H*0.42)
	poleR := math.Max(R*0.055, 0.014)
	apexRingR := poleR * 2.8

	for i := range 3 {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot := [3]float64{ca * spreadR, 0, sa * spreadR}
		top := [3]float64{ca * apexRingR * 0.75, apexY, sa * apexRingR * 0.75}
		// Slight extension past apex for crossed-pole silhouette.
		ext := [3]float64{
			top[0] - ca*spreadR*0.06,
			H,
			top[2] - sa*spreadR*0.06,
		}
		mcldAddFrustum(&bs.trim, bot, ext, poleR*1.08, poleR*0.85, 8)
		// Foot stake cap.
		mcldAddFrustum(&bs.trim, [3]float64{bot[0], 0, bot[2]}, [3]float64{bot[0], poleR * 1.4, bot[2]}, poleR*1.35, poleR*1.1, 8)
	}

	// Apex iron collar ring and center suspension eye.
	mcldAddTorus(&bs.trim, [3]float64{0, apexY, 0}, apexRingR, poleR*0.72, 14, 8)
	mcldAddSphere(&bs.trim, [3]float64{0, apexY, 0}, poleR*1.3, 10, 6)

	// Suspended camp kettle dimensions.
	kettleH := math.Min(H*0.36, R*1.35)
	kettleBot := math.Max(H*0.16, kettleH*0.35)
	kettleTop := kettleBot + kettleH
	wall := math.Max(R*0.07, 0.011)
	neckR := R * 0.80
	lipR := R * 0.88

	profile := []mcldProfilePt{
		{r: 0, y: kettleBot},
		{r: R * 0.48, y: kettleBot + kettleH*0.02},
		{r: R * 0.82, y: kettleBot + kettleH*0.16},
		{r: R * 1.00, y: kettleBot + kettleH*0.44},
		{r: R * 0.94, y: kettleBot + kettleH*0.72},
		{r: neckR, y: kettleBot + kettleH*0.88},
		{r: lipR, y: kettleTop},
		{r: lipR - wall*0.75, y: kettleTop},
		{r: neckR - wall, y: kettleBot + kettleH*0.88},
		{r: R*0.88 - wall, y: kettleBot + kettleH*0.46},
		{r: R*0.58 - wall, y: kettleBot + kettleH*0.16},
		{r: 0, y: kettleBot + kettleH*0.12},
	}
	mcldAddLathe(&bs.body, profile, segs)

	// Arched iron bail handle over the kettle.
	bailArchH := R * 0.72
	bailTopY := kettleTop + bailArchH
	bailTube := math.Max(R*0.032, 0.007)
	mcldAddBailArch(&bs.trim, lipR*0.98, kettleTop-kettleH*0.05, bailTopY, bailTube, 18, 8)

	// Ear lugs where bail attaches.
	for _, sign := range []float64{-1, 1} {
		mcldAddSphere(&bs.trim, [3]float64{sign * lipR * 0.98, kettleTop - kettleH*0.05, 0}, bailTube*1.9, 8, 6)
	}

	// Vertical forged chain links from apex down to the bail arch top.
	chainStart := apexY - poleR*1.2
	chainEnd := bailTopY + bailTube*0.8
	if chainStart > chainEnd+0.02 {
		linkPitch := math.Max(R*0.14, 0.04)
		linkCount := max(2, int(math.Round((chainStart-chainEnd)/linkPitch)))
		actualStep := (chainStart - chainEnd) / float64(linkCount)
		linkR := actualStep * 0.62
		linkTube := math.Max(R*0.024, 0.0055)
		for i := range linkCount {
			cy := chainStart - (float64(i)+0.5)*actualStep
			rotY := 0.0
			if i%2 == 1 {
				rotY = math.Pi * 0.5
			}
			mcldAddChainLink(&bs.trim, [3]float64{0, cy, 0}, linkR*0.58, linkR, linkTube, rotY)
		}
	}

	if o.liquid {
		liqY := kettleBot + kettleH*0.84
		liqR := neckR - wall*0.85
		return mcldAddLiquidAndBubbles(&bs.liquid, liqY, liqR, segs, rng, 10)
	}
	return 0
}

// -----------------------------------------------------------------------------
// Style 3: alchemy — Brass-banded apothecary vessel, pedestal ring, wood ladle
// -----------------------------------------------------------------------------

func mcldBuildAlchemy(bs *mcldBuilderSet, o mcldNormOpts, rng *mcldRNG) int {
	R := o.radius
	H := o.height
	segs := o.segments

	pedH := H * 0.14
	bodyBot := pedH * 0.85
	bodyH := H - bodyBot
	wall := math.Max(R*0.07, 0.012)
	neckR := R * 0.72
	lipR := R * 0.86

	// Raised brass pedestal foot ring.
	pedProfile := []mcldProfilePt{
		{r: R * 0.50, y: 0},
		{r: R * 0.72, y: 0},
		{r: R * 0.72, y: pedH * 0.30},
		{r: R * 0.62, y: pedH * 0.55},
		{r: R * 0.56, y: pedH * 0.95},
		{r: R * 0.64, y: pedH * 1.05},
		{r: R * 0.48, y: pedH * 1.05},
		{r: R * 0.48, y: pedH * 0.30},
		{r: R * 0.50, y: 0},
	}
	mcldAddLathe(&bs.trim, pedProfile, segs)

	// Elegant rounded alchemy vessel body.
	profile := []mcldProfilePt{
		{r: 0, y: bodyBot},
		{r: R * 0.54, y: bodyBot + bodyH*0.03},
		{r: R * 0.84, y: bodyBot + bodyH*0.16},
		{r: R * 1.00, y: bodyBot + bodyH*0.42},
		{r: R * 0.95, y: bodyBot + bodyH*0.64},
		{r: neckR, y: bodyBot + bodyH*0.82},
		{r: lipR, y: bodyBot + bodyH*0.95},
		{r: lipR, y: bodyBot + bodyH*1.00},
		{r: lipR - wall*0.75, y: bodyBot + bodyH*1.00},
		{r: neckR - wall, y: bodyBot + bodyH*0.82},
		{r: R*0.88 - wall, y: bodyBot + bodyH*0.46},
		{r: R*0.60 - wall, y: bodyBot + bodyH*0.16},
		{r: 0, y: bodyBot + bodyH*0.11},
	}
	mcldAddLathe(&bs.body, profile, segs)

	// Two riveted brass collar bands (belly band + neck collar).
	bellyY := bodyBot + bodyH*0.44
	neckY := bodyBot + bodyH*0.81
	bandThick := wall * 0.45
	mcldAddBand(&bs.trim, bellyY, R*1.00, R*1.00+bandThick, bodyH*0.085, segs)
	mcldAddBand(&bs.trim, neckY, neckR, neckR+bandThick, bodyH*0.075, segs)

	// Brass rivets around both bands.
	rivetCount := max(8, segs/2)
	rivetR := math.Max(R*0.028, 0.006)
	for i := range rivetCount {
		ang := float64(i) * 2.0 * math.Pi / float64(rivetCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		mcldAddSphere(&bs.trim, [3]float64{ca * (R + bandThick), bellyY, sa * (R + bandThick)}, rivetR, 8, 5)
		mcldAddSphere(&bs.trim, [3]float64{ca * (neckR + bandThick), neckY, sa * (neckR + bandThick)}, rivetR*0.85, 8, 5)
	}

	// Ornate lip collar ring.
	mcldAddTorus(&bs.trim, [3]float64{0, bodyBot + bodyH*0.975, 0}, lipR, bandThick*0.75, segs, 8)

	// Wooden stirring ladle resting diagonally across the rim.
	rimY := bodyBot + bodyH
	ladleStart := [3]float64{-neckR * 0.35, bodyBot + bodyH*0.66, 0.02 * R}
	ladleEnd := [3]float64{lipR * 1.25, rimY + bodyH*0.30, 0.02 * R}
	handleR := math.Max(R*0.032, 0.007)
	mcldAddFrustum(&bs.wood, ladleStart, ladleEnd, handleR*0.85, handleR*1.15, 8)
	mcldAddSphere(&bs.wood, ladleEnd, handleR*1.3, 8, 6)
	// Ladle spoon bowl submerged near the lower end.
	mcldAddSphere(&bs.wood, ladleStart, R*0.13, 10, 6)

	if o.liquid {
		liqY := bodyBot + bodyH*0.82
		liqR := neckR - wall*0.85
		return mcldAddLiquidAndBubbles(&bs.liquid, liqY, liqR, segs, rng, 16)
	}
	return 0
}

// -----------------------------------------------------------------------------
// Style 4: ritual — Carved stone/bronze dungeon basin on a stepped plinth
// -----------------------------------------------------------------------------

func mcldBuildRitual(bs *mcldBuilderSet, o mcldNormOpts, rng *mcldRNG) int {
	R := o.radius
	H := o.height
	segs := o.segments
	// Ritual basin uses slightly faceted stone aesthetic if segments is high,
	// while still honoring user segment count cleanly.

	plinthH1 := H * 0.12
	plinthH2 := H * 0.11
	plinthTop := plinthH1 + plinthH2
	basinBot := plinthTop * 0.96
	basinH := H - basinBot
	wall := math.Max(R*0.12, 0.02)
	topR := R * 1.04
	innerR := topR - wall

	// Two-tier stepped stone plinth.
	mcldAddBox(&bs.body, [3]float64{0, plinthH1 * 0.5, 0}, [3]float64{R * 2.15, plinthH1, R * 2.15})
	mcldAddBox(&bs.body, [3]float64{0, plinthH1 + plinthH2*0.5, 0}, [3]float64{R * 1.65, plinthH2, R * 1.65})

	// Carved heavy ritual basin profile.
	profile := []mcldProfilePt{
		{r: 0, y: basinBot},
		{r: R * 0.62, y: basinBot},
		{r: R * 0.68, y: basinBot + basinH*0.18},
		{r: R * 0.92, y: basinBot + basinH*0.42},
		{r: R * 1.00, y: basinBot + basinH*0.72},
		{r: topR, y: basinBot + basinH*0.88},
		{r: topR, y: basinBot + basinH*1.00},
		{r: innerR, y: basinBot + basinH*1.00},
		{r: innerR * 0.94, y: basinBot + basinH*0.62},
		{r: R * 0.58, y: basinBot + basinH*0.26},
		{r: 0, y: basinBot + basinH*0.22},
	}
	mcldAddLathe(&bs.body, profile, segs)

	// Bronze ritual rim band and 4 cardinal rune bosses.
	mcldAddBand(&bs.trim, basinBot+basinH*0.92, topR*0.995, topR+wall*0.25, basinH*0.11, segs)
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		bossPos := [3]float64{ca * (R * 1.01), basinBot + basinH*0.60, sa * (R * 1.01)}
		mcldAddBox(&bs.trim, bossPos, [3]float64{R * 0.14, basinH * 0.16, R * 0.14})
	}

	// Twin angular bronze dungeon handles on +X and -X.
	hTopY := basinBot + basinH*0.82
	hBotY := basinBot + basinH*0.48
	barT := math.Max(R*0.07, 0.014)
	for _, sign := range []float64{-1, 1} {
		xInner := sign * R * 0.96
		xOuter := sign * (R * 1.24)
		// Top & bottom horizontal struts.
		mcldAddBox(&bs.trim, [3]float64{(xInner + xOuter) * 0.5, hTopY, 0}, [3]float64{math.Abs(xOuter - xInner), barT, barT * 1.2})
		mcldAddBox(&bs.trim, [3]float64{(xInner + xOuter) * 0.5, hBotY, 0}, [3]float64{math.Abs(xOuter - xInner), barT, barT * 1.2})
		// Vertical grip bar.
		mcldAddBox(&bs.trim, [3]float64{xOuter, (hTopY + hBotY) * 0.5, 0}, [3]float64{barT, hTopY - hBotY + barT, barT * 1.2})
	}

	if o.liquid {
		liqY := basinBot + basinH*0.86
		liqR := innerR * 0.98
		return mcldAddLiquidAndBubbles(&bs.liquid, liqY, liqR, segs, rng, 12)
	}
	return 0
}

// -----------------------------------------------------------------------------
// Style 5: kettle — Compact wide-bottomed tavern stew pot with arched bail
// -----------------------------------------------------------------------------

func mcldBuildKettle(bs *mcldBuilderSet, o mcldNormOpts, rng *mcldRNG) int {
	R := o.radius
	H := o.height
	segs := o.segments

	// Reserve upper ~36% of total height for the arched bail handle so overall height matches H.
	potH := H * 0.64
	bailTopY := H
	wall := math.Max(R*0.068, 0.011)
	neckR := R * 0.86
	lipR := R * 0.93

	// Wide-bottomed flat-seated tavern hearth kettle.
	profile := []mcldProfilePt{
		{r: 0, y: 0},
		{r: R * 0.72, y: 0},
		{r: R * 0.92, y: potH * 0.14},
		{r: R * 1.00, y: potH * 0.36},
		{r: R * 0.97, y: potH * 0.64},
		{r: neckR, y: potH * 0.84},
		{r: lipR, y: potH * 0.95},
		{r: lipR, y: potH},
		{r: lipR - wall*0.75, y: potH},
		{r: neckR - wall, y: potH * 0.85},
		{r: R*0.92 - wall, y: potH * 0.42},
		{r: R*0.70 - wall, y: potH * 0.12},
		{r: 0, y: potH * 0.10},
	}
	mcldAddLathe(&bs.body, profile, segs)

	// Rolled iron rim bead.
	mcldAddTorus(&bs.trim, [3]float64{0, potH * 0.97, 0}, lipR, wall*0.42, segs, 8)

	// Ear lugs + arched bail handle curving cleanly over the top.
	bailTube := math.Max(R*0.034, 0.007)
	lugY := potH * 0.94
	for _, sign := range []float64{-1, 1} {
		mcldAddBox(&bs.trim, [3]float64{sign * lipR * 1.02, lugY, 0}, [3]float64{R * 0.10, potH * 0.14, R * 0.10})
	}
	mcldAddBailArch(&bs.trim, lipR*1.02, lugY, bailTopY-bailTube, bailTube, 20, 8)

	// Center grip sleeve on top of bail arch.
	mcldAddFrustum(&bs.trim,
		[3]float64{-R * 0.16, bailTopY - bailTube, 0},
		[3]float64{R * 0.16, bailTopY - bailTube, 0},
		bailTube*1.55, bailTube*1.55, 8)

	if o.liquid {
		liqY := potH * 0.84
		liqR := neckR - wall*0.85
		return mcldAddLiquidAndBubbles(&bs.liquid, liqY, liqR, segs, rng, 9)
	}
	return 0
}

// -----------------------------------------------------------------------------
// Liquid surface disc + deterministic bubbling spheres
// -----------------------------------------------------------------------------

func mcldAddLiquidAndBubbles(b *mcldMeshBuilder, y, radius float64, segs int, rng *mcldRNG, targetBubbles int) int {
	if radius <= 1e-4 {
		return 0
	}
	rings := 4
	base := uint32(len(b.pos))

	// Center vertex.
	b.pos = append(b.pos, math3d.Vec3{X: 0, Y: float32(y), Z: 0})
	b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
	b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})

	// Concentric rings with subtle deterministic surface ripple.
	phase := rng.Float64() * 2.0 * math.Pi
	for r := 1; r <= rings; r++ {
		frac := float64(r) / float64(rings)
		rr := radius * frac
		ripple := math.Sin(frac*math.Pi*2.0+phase) * radius * 0.012 * (1.0 - frac*0.6)
		for s := 0; s <= segs; s++ {
			theta := float64(s) * 2.0 * math.Pi / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			px := rr * ct
			pz := rr * st
			py := y + ripple
			b.pos = append(b.pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
			b.uv = append(b.uv, math3d.Vec2{
				X: float32(0.5 + 0.5*frac*ct),
				Y: float32(0.5 + 0.5*frac*st),
			})
		}
	}

	stride := segs + 1
	// Inner fan: (center, s+1, s) gives +Y outward normal in right-handed Y-up coords.
	for s := range segs {
		v0 := base
		v1 := base + 1 + uint32(s)
		v2 := base + 1 + uint32(s+1)
		b.idx = append(b.idx, v0, v2, v1)
	}
	// Outer rings.
	for r := 1; r < rings; r++ {
		ringA := base + 1 + uint32((r-1)*stride)
		ringB := base + 1 + uint32(r*stride)
		for s := range segs {
			a0 := ringA + uint32(s)
			a1 := a0 + 1
			b0 := ringB + uint32(s)
			b1 := b0 + 1
			b.idx = append(b.idx, a0, a1, b1, a0, b1, b0)
		}
	}

	// Deterministic potion bubbles clustered organically across the liquid surface.
	count := 0
	for range targetBubbles {
		br := radius * (0.045 + rng.Float64()*0.075)
		maxDist := math.Max(0, radius-br*1.35)
		dist := math.Sqrt(rng.Float64()) * maxDist
		ang := rng.Float64() * 2.0 * math.Pi
		cx := dist * math.Cos(ang)
		cz := dist * math.Sin(ang)
		// Slightly submerged hemisphere-to-sphere emergence.
		cy := y + br*(0.20+rng.Float64()*0.35)
		mcldAddSphere(b, [3]float64{cx, cy, cz}, br, 10, 6)
		count++
	}
	return count
}

// -----------------------------------------------------------------------------
// Mesh builder primitives (all outward unit normals, clean UVs)
// -----------------------------------------------------------------------------

type mcldMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mcldBuilderSet struct {
	body   mcldMeshBuilder
	trim   mcldMeshBuilder
	wood   mcldMeshBuilder
	liquid mcldMeshBuilder
}

func mcldGroundBuilderSet(bs *mcldBuilderSet) {
	builders := []*mcldMeshBuilder{&bs.body, &bs.trim, &bs.wood, &bs.liquid}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, b := range builders {
		for i := range b.pos {
			b.pos[i].Y = mcldCleanZero(b.pos[i].Y + shift)
		}
	}
}

type mcldProfilePt struct {
	r float64
	y float64
}

// mcldAddLathe revolves a 2D (r, y) profile around the Y axis with consistent outward normals.
// Profile order: bottom-center -> outer wall upward -> over lip -> inner wall downward -> inner floor center.
func mcldAddLathe(b *mcldMeshBuilder, pts []mcldProfilePt, segs int) {
	if len(pts) < 2 || segs < 3 {
		return
	}

	// Compute cumulative arc length for clean V coordinates.
	arc := make([]float64, len(pts))
	for i := 1; i < len(pts); i++ {
		dr := pts[i].r - pts[i-1].r
		dy := pts[i].y - pts[i-1].y
		arc[i] = arc[i-1] + math.Hypot(dr, dy)
	}
	totalArc := arc[len(arc)-1]
	if totalArc <= 1e-9 {
		totalArc = 1
	}

	// Compute per-point 2D outward profile normal (nr, ny) = normalize(dy, -dr).
	pnr := make([]float64, len(pts))
	pny := make([]float64, len(pts))
	for i := range pts {
		var nr, ny float64
		if i > 0 {
			dr := pts[i].r - pts[i-1].r
			dy := pts[i].y - pts[i-1].y
			l := math.Hypot(dr, dy)
			if l > 1e-9 {
				nr += dy / l
				ny += -dr / l
			}
		}
		if i+1 < len(pts) {
			dr := pts[i+1].r - pts[i].r
			dy := pts[i+1].y - pts[i].y
			l := math.Hypot(dr, dy)
			if l > 1e-9 {
				nr += dy / l
				ny += -dr / l
			}
		}
		l := math.Hypot(nr, ny)
		if l <= 1e-9 {
			pnr[i], pny[i] = 0, 1
		} else {
			pnr[i], pny[i] = nr/l, ny/l
		}
		// Axis poles have pure vertical normals.
		if pts[i].r <= 1e-7 {
			if pny[i] < 0 {
				pnr[i], pny[i] = 0, -1
			} else {
				pnr[i], pny[i] = 0, 1
			}
		}
	}

	base := uint32(len(b.pos))
	stride := segs + 1

	for i, pt := range pts {
		vCoord := float32(arc[i] / totalArc)
		for s := 0; s <= segs; s++ {
			uCoord := float32(s) / float32(segs)
			theta := float64(s) * 2.0 * math.Pi / float64(segs)
			ct, st := math.Cos(theta), math.Sin(theta)
			b.pos = append(b.pos, math3d.Vec3{
				X: mcldCleanZero(float32(pt.r * ct)),
				Y: mcldCleanZero(float32(pt.y)),
				Z: mcldCleanZero(float32(pt.r * st)),
			})
			n := mcldNormalize64([3]float64{pnr[i] * ct, pny[i], pnr[i] * st})
			b.nrm = append(b.nrm, math3d.Vec3{
				X: mcldCleanZero(float32(n[0])),
				Y: mcldCleanZero(float32(n[1])),
				Z: mcldCleanZero(float32(n[2])),
			})
			b.uv = append(b.uv, math3d.Vec2{X: uCoord, Y: vCoord})
		}
	}

	for i := 0; i < len(pts)-1; i++ {
		r0 := pts[i].r
		r1 := pts[i+1].r
		if r0 <= 1e-7 && r1 <= 1e-7 {
			continue
		}
		row0 := base + uint32(i*stride)
		row1 := base + uint32((i+1)*stride)
		for s := range segs {
			p00 := row0 + uint32(s)
			p01 := p00 + 1
			p10 := row1 + uint32(s)
			p11 := p10 + 1
			if r0 > 1e-7 {
				b.idx = append(b.idx, p00, p10, p01)
			}
			if r1 > 1e-7 {
				b.idx = append(b.idx, p01, p10, p11)
			}
		}
	}
}

// mcldAddBand adds a cylindrical hoop band centered vertically at y.
func mcldAddBand(b *mcldMeshBuilder, y, innerR, outerR, height float64, segs int) {
	hy := height * 0.5
	profile := []mcldProfilePt{
		{r: innerR, y: y - hy},
		{r: outerR, y: y - hy},
		{r: outerR, y: y + hy},
		{r: innerR, y: y + hy},
	}
	mcldAddLathe(b, profile, segs)
}

// mcldAddTorus adds a horizontal torus ring centered at center.
func mcldAddTorus(b *mcldMeshBuilder, center [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 3 || minorSegs < 3 {
		return
	}
	base := uint32(len(b.pos))
	stride := minorSegs + 1

	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)

			rr := majorR + minorR*cp
			px := center[0] + rr*ct
			py := center[1] + minorR*sp
			pz := center[2] + rr*st

			nx := cp * ct
			ny := sp
			nz := cp * st

			b.pos = append(b.pos, math3d.Vec3{
				X: mcldCleanZero(float32(px)),
				Y: mcldCleanZero(float32(py)),
				Z: mcldCleanZero(float32(pz)),
			})
			b.nrm = append(b.nrm, math3d.Vec3{
				X: mcldCleanZero(float32(nx)),
				Y: mcldCleanZero(float32(ny)),
				Z: mcldCleanZero(float32(nz)),
			})
			b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	// Verify winding: dP/dtheta = (-rr*st, 0, rr*ct), dP/dphi = (-minor*sp*ct, minor*cp, -minor*sp*st).
	// dP/dphi x dP/dtheta = outward normal (+cp*ct, +sp, +cp*st).
	for i := range majorSegs {
		row0 := base + uint32(i*stride)
		row1 := base + uint32((i+1)*stride)
		for j := range minorSegs {
			p00 := row0 + uint32(j)
			p01 := p00 + 1
			p10 := row1 + uint32(j)
			p11 := p10 + 1
			b.idx = append(b.idx, p00, p01, p11, p00, p11, p10)
		}
	}
}

// mcldAddVerticalRing adds a hanging circular handle ring lying in the Y-Z plane, tilted outward by tiltRad.
func mcldAddVerticalRing(b *mcldMeshBuilder, center [3]float64, majorR, minorR, sideSign, tiltRad float64, majorSegs, minorSegs int) {
	path := make([][3]float64, majorSegs+1)
	ctTilt, stTilt := math.Cos(tiltRad), math.Sin(tiltRad)
	for i := 0; i <= majorSegs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(majorSegs)
		localY := majorR * math.Cos(ang)
		localZ := majorR * math.Sin(ang)
		// Tilt bottom of ring outward along sideSign * X.
		dx := sideSign * (-localY) * stTilt
		dy := localY * ctTilt
		path[i] = [3]float64{center[0] + dx, center[1] + dy, center[2] + localZ}
	}
	mcldAddTubePath(b, path, minorR, minorSegs, true)
}

// mcldAddChainLink adds an elongated oval chain link centered at center, rotated by rotY around Y.
func mcldAddChainLink(b *mcldMeshBuilder, center [3]float64, halfW, halfH, tubeR, rotY float64) {
	segs := 14
	path := make([][3]float64, segs+1)
	cr, sr := math.Cos(rotY), math.Sin(rotY)
	for i := 0; i <= segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		lx := halfW * math.Cos(ang)
		ly := halfH * math.Sin(ang)
		path[i] = [3]float64{
			center[0] + lx*cr,
			center[1] + ly,
			center[2] + lx*sr,
		}
	}
	mcldAddTubePath(b, path, tubeR, 6, true)
}

// mcldAddBailArch adds a semicircular/elliptical iron bail arch spanning X from -spanR to +spanR.
func mcldAddBailArch(b *mcldMeshBuilder, spanR, baseY, topY, tubeR float64, archSegs, radialSegs int) {
	path := make([][3]float64, archSegs+1)
	archH := math.Max(topY-baseY, tubeR*2)
	for i := 0; i <= archSegs; i++ {
		t := float64(i) / float64(archSegs)
		ang := math.Pi * (1.0 - t) // pi -> 0 so X goes -spanR -> +spanR
		path[i] = [3]float64{
			spanR * math.Cos(ang),
			baseY + archH*math.Sin(ang),
			0,
		}
	}
	mcldAddTubePath(b, path, tubeR, radialSegs, false)
}

// mcldAddTubePath sweeps a circular tube of radius tubeR along a 3D polyline using parallel transport.
func mcldAddTubePath(b *mcldMeshBuilder, pts [][3]float64, tubeR float64, radialSegs int, closed bool) {
	n := len(pts)
	if n < 2 || radialSegs < 3 {
		return
	}

	tangents := make([][3]float64, n)
	for i := range n {
		var d [3]float64
		if closed && (i == 0 || i == n-1) {
			d = mcldSub64(pts[1], pts[n-2])
		} else if i == 0 {
			d = mcldSub64(pts[1], pts[0])
		} else if i == n-1 {
			d = mcldSub64(pts[n-1], pts[n-2])
		} else {
			d = mcldSub64(pts[i+1], pts[i-1])
		}
		tangents[i] = mcldNormalize64(d)
	}

	// Build initial frame perpendicular to tangents[0].
	ref := [3]float64{0, 1, 0}
	if math.Abs(mcldDot64(tangents[0], ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	normal := mcldNormalize64(mcldCross64(tangents[0], ref))
	binormal := mcldNormalize64(mcldCross64(tangents[0], normal))
	firstNormal, firstBinormal := normal, binormal

	base := uint32(len(b.pos))
	stride := radialSegs + 1

	for i := range n {
		if i > 0 {
			// Parallel transport normal along the tangent change.
			t := tangents[i]
			proj := mcldDot64(normal, t)
			nextN := [3]float64{
				normal[0] - proj*t[0],
				normal[1] - proj*t[1],
				normal[2] - proj*t[2],
			}
			if mcldLen64(nextN) > 1e-9 {
				normal = mcldNormalize64(nextN)
			}
			binormal = mcldNormalize64(mcldCross64(t, normal))
		}
		u := float32(i) / float32(n-1)
		p := pts[i]
		for j := 0; j <= radialSegs; j++ {
			v := float32(j) / float32(radialSegs)
			phi := float64(j) * 2.0 * math.Pi / float64(radialSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			dir := [3]float64{
				cp*normal[0] + sp*binormal[0],
				cp*normal[1] + sp*binormal[1],
				cp*normal[2] + sp*binormal[2],
			}
			b.pos = append(b.pos, math3d.Vec3{
				X: mcldCleanZero(float32(p[0] + tubeR*dir[0])),
				Y: mcldCleanZero(float32(p[1] + tubeR*dir[1])),
				Z: mcldCleanZero(float32(p[2] + tubeR*dir[2])),
			})
			b.nrm = append(b.nrm, math3d.Vec3{
				X: mcldCleanZero(float32(dir[0])),
				Y: mcldCleanZero(float32(dir[1])),
				Z: mcldCleanZero(float32(dir[2])),
			})
			b.uv = append(b.uv, math3d.Vec2{X: u, Y: v})
		}
	}

	// Since binormal = tangent x normal, as phi increases:
	// dP/dphi = -sp*N + cp*B, dP/di = +T.
	// dP/di x dP/dphi = T x (-sp*N + cp*B) = -sp*B - cp*N = -dir (inward).
	// Therefore (p00, p01, p11) and (p00, p11, p10) give dP/dphi x dP/di = +dir (outward)!
	for i := 0; i < n-1; i++ {
		row0 := base + uint32(i*stride)
		row1 := base + uint32((i+1)*stride)
		for j := range radialSegs {
			p00 := row0 + uint32(j)
			p01 := p00 + 1
			p10 := row1 + uint32(j)
			p11 := p10 + 1
			b.idx = append(b.idx, p00, p01, p11, p00, p11, p10)
		}
	}

	if !closed {
		mcldAddDiskCap(b, pts[0], mcldNeg64(tangents[0]), firstNormal, firstBinormal, tubeR, radialSegs, true)
		mcldAddDiskCap(b, pts[n-1], tangents[n-1], normal, binormal, tubeR, radialSegs, false)
	}
}

func mcldAddDiskCap(b *mcldMeshBuilder, center, capNormal, uAxis, vAxis [3]float64, radius float64, segs int, flip bool) {
	base := uint32(len(b.pos))
	n32 := math3d.Vec3{
		X: mcldCleanZero(float32(capNormal[0])),
		Y: mcldCleanZero(float32(capNormal[1])),
		Z: mcldCleanZero(float32(capNormal[2])),
	}
	b.pos = append(b.pos, math3d.Vec3{
		X: mcldCleanZero(float32(center[0])),
		Y: mcldCleanZero(float32(center[1])),
		Z: mcldCleanZero(float32(center[2])),
	})
	b.nrm = append(b.nrm, n32)
	b.uv = append(b.uv, math3d.Vec2{X: 0.5, Y: 0.5})

	for j := 0; j <= segs; j++ {
		phi := float64(j) * 2.0 * math.Pi / float64(segs)
		cp, sp := math.Cos(phi), math.Sin(phi)
		px := center[0] + radius*(cp*uAxis[0]+sp*vAxis[0])
		py := center[1] + radius*(cp*uAxis[1]+sp*vAxis[1])
		pz := center[2] + radius*(cp*uAxis[2]+sp*vAxis[2])
		b.pos = append(b.pos, math3d.Vec3{
			X: mcldCleanZero(float32(px)),
			Y: mcldCleanZero(float32(py)),
			Z: mcldCleanZero(float32(pz)),
		})
		b.nrm = append(b.nrm, n32)
		b.uv = append(b.uv, math3d.Vec2{X: float32(0.5 + 0.5*cp), Y: float32(0.5 + 0.5*sp)})
	}
	for j := range segs {
		v0 := base
		v1 := base + 1 + uint32(j)
		v2 := base + 1 + uint32(j+1)
		if flip {
			b.idx = append(b.idx, v0, v2, v1)
		} else {
			b.idx = append(b.idx, v0, v1, v2)
		}
	}
}

// mcldAddFrustum adds a capped tapered cylinder between p0 (radius r0) and p1 (radius r1).
func mcldAddFrustum(b *mcldMeshBuilder, p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := mcldSub64(p1, p0)
	length := mcldLen64(axis)
	if length <= 1e-8 || segs < 3 {
		return
	}
	t := [3]float64{axis[0] / length, axis[1] / length, axis[2] / length}
	ref := [3]float64{0, 1, 0}
	if math.Abs(mcldDot64(t, ref)) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mcldNormalize64(mcldCross64(t, ref))
	vAxis := mcldNormalize64(mcldCross64(t, uAxis))

	// Slope adjustment for cone normal.
	dr := r0 - r1
	nRadial := length / math.Hypot(length, dr)
	nAxial := dr / math.Hypot(length, dr)

	base := uint32(len(b.pos))
	stride := segs + 1

	for ring := range 2 {
		c := p0
		rad := r0
		vCoord := float32(0)
		if ring == 1 {
			c = p1
			rad = r1
			vCoord = 1
		}
		for j := 0; j <= segs; j++ {
			phi := float64(j) * 2.0 * math.Pi / float64(segs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			radDir := [3]float64{
				cp*uAxis[0] + sp*vAxis[0],
				cp*uAxis[1] + sp*vAxis[1],
				cp*uAxis[2] + sp*vAxis[2],
			}
			nrm := mcldNormalize64([3]float64{
				nRadial*radDir[0] + nAxial*t[0],
				nRadial*radDir[1] + nAxial*t[1],
				nRadial*radDir[2] + nAxial*t[2],
			})
			b.pos = append(b.pos, math3d.Vec3{
				X: mcldCleanZero(float32(c[0] + rad*radDir[0])),
				Y: mcldCleanZero(float32(c[1] + rad*radDir[1])),
				Z: mcldCleanZero(float32(c[2] + rad*radDir[2])),
			})
			b.nrm = append(b.nrm, math3d.Vec3{
				X: mcldCleanZero(float32(nrm[0])),
				Y: mcldCleanZero(float32(nrm[1])),
				Z: mcldCleanZero(float32(nrm[2])),
			})
			b.uv = append(b.uv, math3d.Vec2{X: float32(j) / float32(segs), Y: vCoord})
		}
	}

	row0 := base
	row1 := base + uint32(stride)
	for j := range segs {
		p00 := row0 + uint32(j)
		p01 := p00 + 1
		p10 := row1 + uint32(j)
		p11 := p10 + 1
		b.idx = append(b.idx, p00, p01, p11, p00, p11, p10)
	}

	if r0 > 1e-7 {
		mcldAddDiskCap(b, p0, mcldNeg64(t), uAxis, vAxis, r0, segs, true)
	}
	if r1 > 1e-7 {
		mcldAddDiskCap(b, p1, t, uAxis, vAxis, r1, segs, false)
	}
}

// mcldAddSphere adds a UV sphere centered at center with outward unit normals.
func mcldAddSphere(b *mcldMeshBuilder, center [3]float64, radius float64, lonSegs, latSegs int) {
	if radius <= 1e-7 || lonSegs < 3 || latSegs < 2 {
		return
	}
	base := uint32(len(b.pos))
	stride := lonSegs + 1
	for r := 0; r <= latSegs; r++ {
		v := float64(r) / float64(latSegs)
		phi := v * math.Pi // 0 (+Y north pole) -> pi (-Y south pole)
		sp, cp := math.Sin(phi), math.Cos(phi)
		for c := 0; c <= lonSegs; c++ {
			u := float64(c) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			b.pos = append(b.pos, math3d.Vec3{
				X: mcldCleanZero(float32(center[0] + radius*nx)),
				Y: mcldCleanZero(float32(center[1] + radius*ny)),
				Z: mcldCleanZero(float32(center[2] + radius*nz)),
			})
			b.nrm = append(b.nrm, math3d.Vec3{
				X: mcldCleanZero(float32(nx)),
				Y: mcldCleanZero(float32(ny)),
				Z: mcldCleanZero(float32(nz)),
			})
			b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	// As r increases (+phi, southward) and c increases (+theta, +X->+Z):
	// dP/dtheta = (-sp*st, 0, sp*ct), dP/dphi = (cp*ct, -sp, cp*st).
	// dP/dtheta x dP/dphi = (+sp²*ct, +sp*cp, +sp²*st) = +sp * outward normal!
	for r := range latSegs {
		for c := range lonSegs {
			p00 := base + uint32(r*stride+c)
			p01 := p00 + 1
			p10 := p00 + uint32(stride)
			p11 := p10 + 1
			if r != 0 {
				b.idx = append(b.idx, p00, p01, p11)
			}
			if r != latSegs-1 {
				b.idx = append(b.idx, p00, p11, p10)
			}
		}
	}
}

// mcldAddBox adds an axis-aligned box centered at center with extents size = (w, h, d).
func mcldAddBox(b *mcldMeshBuilder, center, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cx, cy, cz := center[0], center[1], center[2]

	type face struct {
		n [3]float64
		v [4][3]float64
	}
	faces := []face{
		// +X
		{n: [3]float64{1, 0, 0}, v: [4][3]float64{
			{cx + hx, cy - hy, cz + hz},
			{cx + hx, cy - hy, cz - hz},
			{cx + hx, cy + hy, cz - hz},
			{cx + hx, cy + hy, cz + hz},
		}},
		// -X
		{n: [3]float64{-1, 0, 0}, v: [4][3]float64{
			{cx - hx, cy - hy, cz - hz},
			{cx - hx, cy - hy, cz + hz},
			{cx - hx, cy + hy, cz + hz},
			{cx - hx, cy + hy, cz - hz},
		}},
		// +Y
		{n: [3]float64{0, 1, 0}, v: [4][3]float64{
			{cx - hx, cy + hy, cz + hz},
			{cx + hx, cy + hy, cz + hz},
			{cx + hx, cy + hy, cz - hz},
			{cx - hx, cy + hy, cz - hz},
		}},
		// -Y
		{n: [3]float64{0, -1, 0}, v: [4][3]float64{
			{cx - hx, cy - hy, cz - hz},
			{cx + hx, cy - hy, cz - hz},
			{cx + hx, cy - hy, cz + hz},
			{cx - hx, cy - hy, cz + hz},
		}},
		// +Z
		{n: [3]float64{0, 0, 1}, v: [4][3]float64{
			{cx - hx, cy - hy, cz + hz},
			{cx + hx, cy - hy, cz + hz},
			{cx + hx, cy + hy, cz + hz},
			{cx - hx, cy + hy, cz + hz},
		}},
		// -Z
		{n: [3]float64{0, 0, -1}, v: [4][3]float64{
			{cx + hx, cy - hy, cz - hz},
			{cx - hx, cy - hy, cz - hz},
			{cx - hx, cy + hy, cz - hz},
			{cx + hx, cy + hy, cz - hz},
		}},
	}

	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		base := uint32(len(b.pos))
		n32 := math3d.Vec3{
			X: mcldCleanZero(float32(f.n[0])),
			Y: mcldCleanZero(float32(f.n[1])),
			Z: mcldCleanZero(float32(f.n[2])),
		}
		for i := range 4 {
			b.pos = append(b.pos, math3d.Vec3{
				X: mcldCleanZero(float32(f.v[i][0])),
				Y: mcldCleanZero(float32(f.v[i][1])),
				Z: mcldCleanZero(float32(f.v[i][2])),
			})
			b.nrm = append(b.nrm, n32)
			b.uv = append(b.uv, uvs[i])
		}
		b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
	}
}

// -----------------------------------------------------------------------------
// Math & deterministic SplitMix64 RNG helpers (mcld prefix)
// -----------------------------------------------------------------------------

type mcldRNG struct {
	state uint64
}

func mcldNewRNG(seed int64) *mcldRNG {
	return &mcldRNG{state: uint64(seed) ^ 0x9e3779b97f4a7c15}
}

func (r *mcldRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcldRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func mcldSub64(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcldNeg64(v [3]float64) [3]float64 {
	return [3]float64{-v[0], -v[1], -v[2]}
}

func mcldDot64(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcldCross64(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcldLen64(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mcldNormalize64(v [3]float64) [3]float64 {
	l := mcldLen64(v)
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mcldCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}
