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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mglbDefaultStyle = "desk"
	mglbDefaultTilt  = 23.5
	mglbMinTilt      = 0.0
	mglbMaxTilt      = 45.0
)

// MeshGlobeOptions configures BuildMeshGlobe and WriteMeshGlobeGLB.
type MeshGlobeOptions struct {
	Style      string
	Radius     float64
	Tilt       float64
	Glow       bool
	GlowSet    bool
	GlobeColor string
	MetalColor string
	StandColor string
}

// DefaultMeshGlobeOptions returns the default procedural globe prop options.
func DefaultMeshGlobeOptions() MeshGlobeOptions {
	return MeshGlobeOptions{
		Style:  mglbDefaultStyle,
		Radius: 0,
		Tilt:   mglbDefaultTilt,
		Glow:   false,
	}
}

// MeshGlobeReport summarizes a BuildMeshGlobe or WriteMeshGlobeGLB run.
type MeshGlobeReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Radius     float64    `json:"radius"`
	Tilt       float64    `json:"tilt"`
	Glow       bool       `json:"glow"`
	GlobeColor string     `json:"globeColor"`
	MetalColor string     `json:"metalColor"`
	StandColor string     `json:"standColor"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mglbNormalizedOpts struct {
	style         string
	radius        float64
	tiltDeg       float64
	tiltRad       float64
	glow          bool
	globeColorHex string
	globeColor    [3]float64
	metalColorHex string
	metalColor    [3]float64
	standColorHex string
	standColor    [3]float64
}

func mglbDefaultRadiusForStyle(style string) float64 {
	switch style {
	case "floor", "orrery", "holo":
		return 0.28
	default:
		return 0.16
	}
}

func mglbDefaultGlowForStyle(style string) bool {
	return style == "holo" || style == "orrery"
}

func mglbDefaultColorsForStyle(style string) (globeHex, metalHex, standHex string) {
	switch style {
	case "floor":
		return "#b99d72", "#c8a248", "#4a2518"
	case "armillary":
		return "#c59b43", "#c8a248", "#4d311f"
	case "orrery":
		return "#ffaa33", "#c8a248", "#3d281c"
	case "holo":
		return "#38d9ff", "#5e6d7e", "#1f2630"
	default: // desk
		return "#c8b08a", "#c8a248", "#5c3822"
	}
}

func mglbNormalizeOptions(opts MeshGlobeOptions) (mglbNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mglbDefaultStyle
	}
	switch style {
	case "desk", "floor", "armillary", "orrery", "holo":
	default:
		return mglbNormalizedOpts{}, fmt.Errorf("gen mesh globe: unsupported style %q (want desk, floor, armillary, orrery, or holo)", opts.Style)
	}

	radius := opts.Radius
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
		return mglbNormalizedOpts{}, fmt.Errorf("gen mesh globe: radius must be finite and >= 0, got %v", opts.Radius)
	}
	if radius == 0 {
		radius = mglbDefaultRadiusForStyle(style)
	}

	tilt := opts.Tilt
	if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < mglbMinTilt || tilt > mglbMaxTilt {
		return mglbNormalizedOpts{}, fmt.Errorf("gen mesh globe: tilt must be between %.0f and %.0f degrees, got %v", mglbMinTilt, mglbMaxTilt, opts.Tilt)
	}

	glow := opts.Glow
	if !opts.GlowSet && !opts.Glow {
		glow = mglbDefaultGlowForStyle(style)
	}

	defGlobe, defMetal, defStand := mglbDefaultColorsForStyle(style)

	globeHex := strings.TrimSpace(opts.GlobeColor)
	if globeHex == "" {
		globeHex = defGlobe
	}
	globeColor, globeCanon, err := mglbParseHexColor(globeHex)
	if err != nil {
		return mglbNormalizedOpts{}, diag.Usagef("-globe-color: %v", err)
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = defMetal
	}
	metalColor, metalCanon, err := mglbParseHexColor(metalHex)
	if err != nil {
		return mglbNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}

	standHex := strings.TrimSpace(opts.StandColor)
	if standHex == "" {
		standHex = defStand
	}
	standColor, standCanon, err := mglbParseHexColor(standHex)
	if err != nil {
		return mglbNormalizedOpts{}, diag.Usagef("-stand-color: %v", err)
	}

	return mglbNormalizedOpts{
		style:         style,
		radius:        radius,
		tiltDeg:       tilt,
		tiltRad:       tilt * math.Pi / 180.0,
		glow:          glow,
		globeColorHex: globeCanon,
		globeColor:    globeColor,
		metalColorHex: metalCanon,
		metalColor:    metalColor,
		standColorHex: standCanon,
		standColor:    standColor,
	}, nil
}

// BuildMeshGlobe builds a grounded multi-material procedural globe, armillary, orrery, or holo-planet prop.
func BuildMeshGlobe(opts MeshGlobeOptions) (*scenemodel.Built, MeshGlobeReport, error) {
	cfg, err := mglbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGlobeReport{}, err
	}

	globe := &mglbBuilder{}
	metal := &mglbBuilder{}
	stand := &mglbBuilder{}

	switch cfg.style {
	case "desk":
		mglbBuildDesk(globe, metal, stand, cfg.radius, cfg.tiltRad)
	case "floor":
		mglbBuildFloor(globe, metal, stand, cfg.radius, cfg.tiltRad)
	case "armillary":
		mglbBuildArmillary(globe, metal, stand, cfg.radius, cfg.tiltRad)
	case "orrery":
		mglbBuildOrrery(globe, metal, stand, cfg.radius, cfg.tiltRad)
	case "holo":
		mglbBuildHolo(globe, metal, stand, cfg.radius, cfg.tiltRad)
	}

	if len(globe.pos) == 0 || len(metal.pos) == 0 || len(stand.pos) == 0 {
		return nil, MeshGlobeReport{}, fmt.Errorf("gen mesh globe: style %q produced incomplete geometry", cfg.style)
	}

	// Ground combined prop strictly at Y = 0.
	bMin, _ := mglbCombinedBounds(globe, metal, stand)
	shiftY := -bMin[1]
	if shiftY != 0 {
		globe.TranslateY(shiftY)
		metal.TranslateY(shiftY)
		stand.TranslateY(shiftY)
	}
	bMin, bMax := mglbCombinedBounds(globe, metal, stand)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	globeMetallic := float32(0.04)
	globeRoughness := float32(0.46)
	standMetallic := float32(0.06)
	standRoughness := float32(0.42)
	switch cfg.style {
	case "armillary":
		globeMetallic = 0.86
		globeRoughness = 0.28
	case "orrery":
		globeMetallic = 0.22
		globeRoughness = 0.28
	case "holo":
		globeMetallic = 0.10
		globeRoughness = 0.20
		standMetallic = 0.78
		standRoughness = 0.34
	}

	var emissive math3d.Vec3
	if cfg.glow {
		strength := 1.8
		if cfg.style == "holo" || cfg.style == "orrery" {
			strength = 2.4
		}
		emissive = math3d.Vec3{
			X: float32(cfg.globeColor[0] * strength),
			Y: float32(cfg.globeColor[1] * strength),
			Z: float32(cfg.globeColor[2] * strength),
		}
	}

	globeMat := scenemodel.Material{
		Name: "globe_sphere",
		BaseColor: math3d.Vec4{
			X: float32(cfg.globeColor[0]),
			Y: float32(cfg.globeColor[1]),
			Z: float32(cfg.globeColor[2]),
			W: 1,
		},
		Metallic:  globeMetallic,
		Roughness: globeRoughness,
		Emissive:  emissive,
	}

	metalMat := scenemodel.Material{
		Name: "globe_metal",
		BaseColor: math3d.Vec4{
			X: float32(cfg.metalColor[0]),
			Y: float32(cfg.metalColor[1]),
			Z: float32(cfg.metalColor[2]),
			W: 1,
		},
		Metallic:  0.88,
		Roughness: 0.26,
	}

	standMat := scenemodel.Material{
		Name: "globe_stand",
		BaseColor: math3d.Vec4{
			X: float32(cfg.standColor[0]),
			Y: float32(cfg.standColor[1]),
			Z: float32(cfg.standColor[2]),
			W: 1,
		},
		Metallic:  standMetallic,
		Roughness: standRoughness,
	}

	parts := []scenemodel.Part{
		{
			Mesh:       globe.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   globeMat,
		},
		{
			Mesh:       metal.ToMesh(),
			MeshID:     2,
			MaterialID: 2,
			Material:   metalMat,
		},
		{
			Mesh:       stand.ToMesh(),
			MeshID:     3,
			MaterialID: 3,
			Material:   standMat,
		},
	}

	nodeName := "globe_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshGlobeReport{}, fmt.Errorf("gen mesh globe: attach node: %w", err)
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

	rep := MeshGlobeReport{
		Style:      cfg.style,
		Radius:     cfg.radius,
		Tilt:       cfg.tiltDeg,
		Glow:       cfg.glow,
		GlobeColor: cfg.globeColorHex,
		MetalColor: cfg.metalColorHex,
		StandColor: cfg.standColorHex,
		Vertices:   len(globe.pos) + len(metal.pos) + len(stand.pos),
		Triangles:  (len(globe.idx) + len(metal.idx) + len(stand.idx)) / 3,
		Submeshes:  len(parts),
		BoundsMin:  mglbCleanVec3(bMin),
		BoundsMax:  mglbCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshGlobeGLB generates a globe prop mesh and writes it atomically to outPath.
func WriteMeshGlobeGLB(outPath string, opts MeshGlobeOptions) (MeshGlobeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshGlobeReport{}, errors.New("gen mesh globe: output path is required")
	}

	built, rep, err := BuildMeshGlobe(opts)
	if err != nil {
		return MeshGlobeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGlobeReport{}, fmt.Errorf("gen mesh globe: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGlobeReport{}, fmt.Errorf("gen mesh globe: mkdir: %w", err)
	}
	if err := mglbWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGlobeReport{}, fmt.Errorf("gen mesh globe: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style builders
// -----------------------------------------------------------------------------

// mglbBuildDesk builds a classic antique study terrestrial desk globe.
func mglbBuildDesk(globe, metal, stand *mglbBuilder, r, tiltRad float64) {
	cy := r * 2.25
	center := [3]float64{0, cy, 0}

	// Equirectangular UV globe sphere tilted by tiltRad.
	globe.AddSphere(center, r, tiltRad, 48, 24)

	// Polar axis direction (north pole tilted toward +X).
	axis := mglbTiltAxis(tiltRad)
	meridianR := r * 1.12
	arcTubeR := r * 0.042

	// Brass polar pivot pins and decorative cap collars.
	southEnd := mglbVecAdd(center, mglbVecScale(axis, -meridianR-r*0.04))
	northEnd := mglbVecAdd(center, mglbVecScale(axis, meridianR+r*0.04))
	metal.AddTube(southEnd, northEnd, r*0.022, r*0.022, 10, true, true)
	metal.AddTube(
		mglbVecAdd(center, mglbVecScale(axis, r*0.98)),
		mglbVecAdd(center, mglbVecScale(axis, r*1.04)),
		r*0.075, r*0.055, 14, true, true,
	)
	metal.AddTube(
		mglbVecAdd(center, mglbVecScale(axis, -r*1.04)),
		mglbVecAdd(center, mglbVecScale(axis, -r*0.98)),
		r*0.055, r*0.075, 14, true, true,
	)
	// Top brass polar finial knob.
	metal.AddSphere(mglbVecAdd(center, mglbVecScale(axis, meridianR+r*0.065)), r*0.042, 0, 12, 8)

	// Curved brass half-meridian arc in XY plane wrapping around -X from north pole to bottom cradle.
	startAng := math.Pi/2.0 - tiltRad
	endAng := 1.5 * math.Pi
	metal.AddTorusArc(center, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, meridianR, arcTubeR, startAng, endAng, 32, 12, true)

	// Brass cradle saddle and neck collar connecting bottom of meridian arc to pedestal.
	cradleY := cy - meridianR
	metal.AddLathe(0, 0, [][2]float64{
		{r * 0.16, cradleY - r*0.14},
		{r * 0.18, cradleY - r*0.10},
		{r * 0.12, cradleY - r*0.04},
		{r * 0.14, cradleY + r*0.01},
	}, 20, true, true)

	// Turned wooden pedestal base grounded at Y = 0.
	pedTop := cradleY - r*0.13
	stand.AddLathe(0, 0, [][2]float64{
		{r * 0.80, 0.00},
		{r * 0.80, pedTop * 0.08},
		{r * 0.72, pedTop * 0.13},
		{r * 0.64, pedTop * 0.18},
		{r * 0.56, pedTop * 0.25},
		{r * 0.34, pedTop * 0.33},
		{r * 0.26, pedTop * 0.42},
		{r * 0.20, pedTop * 0.56},
		{r * 0.28, pedTop * 0.70},
		{r * 0.22, pedTop * 0.82},
		{r * 0.16, pedTop * 0.92},
		{r * 0.20, pedTop},
	}, 28, true, true)
}

// mglbBuildFloor builds an ornate Renaissance library floor globe with horizon ring and 4 turned legs.
func mglbBuildFloor(globe, metal, stand *mglbBuilder, r, tiltRad float64) {
	cy := r * 2.65
	center := [3]float64{0, cy, 0}

	// Equirectangular UV globe sphere.
	globe.AddSphere(center, r, tiltRad, 48, 24)

	// Full brass meridian ring and axial pivot pins.
	axis := mglbTiltAxis(tiltRad)
	meridianR := r * 1.10
	metal.AddTube(
		mglbVecAdd(center, mglbVecScale(axis, -meridianR)),
		mglbVecAdd(center, mglbVecScale(axis, meridianR)),
		r*0.020, r*0.020, 10, true, true,
	)
	metal.AddTorusArc(center, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, meridianR, r*0.036, 0, 2.0*math.Pi, 48, 12, false)

	// Brass meridian cradle cup at bottom of meridian ring.
	cradleY := cy - meridianR
	metal.AddLathe(0, 0, [][2]float64{
		{r * 0.14, cradleY - r*0.10},
		{r * 0.17, cradleY - r*0.03},
		{r * 0.12, cradleY + r*0.02},
	}, 20, true, true)

	// Wide wooden circular horizon ring around equator.
	horizonInner := r * 1.15
	horizonOuter := r * 1.48
	horizonThick := r * 0.10
	stand.addFlatRing(center, [3]float64{0, 1, 0}, horizonInner, horizonOuter, horizonThick, 48)

	// Lower cross-stretcher hub and central turned support spindle.
	stretcherY := r * 0.68
	stand.AddLathe(0, 0, [][2]float64{
		{r * 0.34, stretcherY - r*0.10},
		{r * 0.38, stretcherY - r*0.06},
		{r * 0.38, stretcherY + r*0.06},
		{r * 0.30, stretcherY + r*0.10},
		{r * 0.16, stretcherY + r*0.20},
		{r * 0.22, (stretcherY + cradleY) * 0.50},
		{r * 0.13, cradleY - r*0.16},
		{r * 0.18, cradleY - r*0.09},
	}, 24, true, true)

	// Decorative brass compass rose dial inset atop the lower hub.
	metal.AddLathe(0, 0, [][2]float64{
		{r * 0.26, stretcherY + r*0.09},
		{r * 0.26, stretcherY + r*0.115},
	}, 24, true, true)

	// 4 turned mahogany legs and 4 lower cross-stretchers.
	legOrbit := r * 1.32
	legTop := cy - horizonThick*0.5
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * (math.Pi / 2.0)
		lx := legOrbit * math.Cos(ang)
		lz := legOrbit * math.Sin(ang)

		stand.AddLathe(lx, lz, [][2]float64{
			{r * 0.08, 0.00},
			{r * 0.12, legTop * 0.04},
			{r * 0.10, legTop * 0.09},
			{r * 0.07, legTop * 0.16},
			{r * 0.11, legTop * 0.26},
			{r * 0.12, legTop * 0.32},
			{r * 0.075, legTop * 0.42},
			{r * 0.095, legTop * 0.58},
			{r * 0.115, legTop * 0.72},
			{r * 0.085, legTop * 0.86},
			{r * 0.12, legTop * 0.94},
			{r * 0.12, legTop},
		}, 16, true, true)

		// Lower stretcher bar connecting leg to central hub.
		pHub := [3]float64{r * 0.30 * math.Cos(ang), stretcherY, r * 0.30 * math.Sin(ang)}
		pLeg := [3]float64{lx * 0.96, stretcherY, lz * 0.96}
		stand.AddTube(pHub, pLeg, r*0.052, r*0.046, 10, true, true)

		// Brass foot ferrule collar at the bottom of each leg.
		metal.AddLathe(lx, lz, [][2]float64{
			{r * 0.09, 0.00},
			{r * 0.125, legTop * 0.035},
		}, 14, true, true)
	}
}

// mglbBuildArmillary builds an intricate brass astronomical armillary sphere with nested rings and diagonal arrow axis.
func mglbBuildArmillary(globe, metal, stand *mglbBuilder, r, tiltRad float64) {
	cy := r * 2.50
	center := [3]float64{0, cy, 0}

	// Central brass earth/sun sphere with clean equirectangular UVs.
	globe.AddSphere(center, r*0.34, tiltRad, 32, 16)

	// Polar axis and orthogonal basis for tilted astronomical rings.
	axis := mglbTiltAxis(tiltRad)
	eqU := mglbVecNorm([3]float64{math.Cos(tiltRad), -math.Sin(tiltRad), 0})
	eqV := [3]float64{0, 0, 1}

	// Outer fixed meridian ring in XY plane.
	metal.addFlatRing(center, [3]float64{0, 0, 1}, r*1.08, r*1.18, r*0.065, 48)

	// Equatorial flat band perpendicular to tilted polar axis.
	metal.addFlatRing(center, axis, r*0.91, r*1.01, r*0.055, 44)

	// Two perpendicular colure rings passing through the tilted poles.
	metal.AddTorusArc(center, eqU, axis, r*0.97, r*0.028, 0, 2.0*math.Pi, 44, 10, false)
	metal.AddTorusArc(center, eqV, axis, r*0.97, r*0.028, 0, 2.0*math.Pi, 44, 10, false)

	// Wide tilted ecliptic zodiac band inclined 23.5 deg relative to equator.
	eclipticTilt := tiltRad + 23.5*math.Pi/180.0
	eclipticAxis := mglbTiltAxis(eclipticTilt)
	metal.addFlatRing(center, eclipticAxis, r*0.96, r*1.06, r*0.16, 48)

	// Tropic of Cancer and Tropic of Capricorn parallel rings.
	tropicOffset := r * 0.39
	tropicR := math.Sqrt(math.Max(0.01, r*r*0.94*0.94-tropicOffset*tropicOffset))
	metal.AddTorusArc(mglbVecAdd(center, mglbVecScale(axis, tropicOffset)), axis, eqU, tropicR, r*0.022, 0, 2.0*math.Pi, 40, 8, false)
	metal.AddTorusArc(mglbVecAdd(center, mglbVecScale(axis, -tropicOffset)), axis, eqU, tropicR, r*0.022, 0, 2.0*math.Pi, 40, 8, false)

	// Diagonal arrow axis passing through the entire armillary sphere.
	tailPt := mglbVecAdd(center, mglbVecScale(axis, -r*1.48))
	headBase := mglbVecAdd(center, mglbVecScale(axis, r*1.32))
	headTip := mglbVecAdd(center, mglbVecScale(axis, r*1.58))
	metal.AddTube(tailPt, headBase, r*0.024, r*0.024, 10, true, true)
	// Conical arrowhead.
	metal.AddTube(headBase, headTip, r*0.082, r*0.003, 12, true, true)
	// Crossed arrow fletching fins at the tail.
	fletch0 := mglbVecAdd(center, mglbVecScale(axis, -r*1.46))
	fletch1 := mglbVecAdd(center, mglbVecScale(axis, -r*1.22))
	metal.AddFin(fletch0, fletch1, eqU, r*0.11, r*0.016)
	metal.AddFin(fletch0, fletch1, eqV, r*0.11, r*0.016)

	// Brass mounting collar at the bottom of the outer meridian ring.
	cradleY := cy - r*1.18
	metal.AddLathe(0, 0, [][2]float64{
		{r * 0.16, cradleY - r*0.10},
		{r * 0.20, cradleY - r*0.04},
		{r * 0.14, cradleY + r*0.02},
	}, 20, true, true)

	// Turned pedestal stand grounded at Y = 0.
	pedTop := cradleY - r*0.09
	stand.AddLathe(0, 0, [][2]float64{
		{r * 0.84, 0.00},
		{r * 0.84, pedTop * 0.08},
		{r * 0.72, pedTop * 0.14},
		{r * 0.60, pedTop * 0.20},
		{r * 0.30, pedTop * 0.30},
		{r * 0.22, pedTop * 0.48},
		{r * 0.30, pedTop * 0.64},
		{r * 0.18, pedTop * 0.82},
		{r * 0.22, pedTop},
	}, 28, true, true)
}

// mglbBuildOrrery builds a steampunk/wizard mechanical brass solar-system orrery.
func mglbBuildOrrery(globe, metal, stand *mglbBuilder, r, tiltRad float64) {
	drumBaseY := r * 0.10
	drumTopY := r * 0.66
	cy := r * 1.48
	sunR := r * 0.32
	sunCenter := [3]float64{0, cy, 0}

	// Central glowing sun UV sphere.
	globe.AddSphere(sunCenter, sunR, tiltRad, 36, 18)

	// Central brass spindle rising from clockwork drum to the sun.
	metal.AddLathe(0, 0, [][2]float64{
		{r * 0.22, drumTopY},
		{r * 0.18, drumTopY + r*0.10},
		{r * 0.14, drumTopY + r*0.24},
		{r * 0.11, drumTopY + r*0.38},
		{r * 0.08, drumTopY + r*0.52},
		{r * 0.06, cy - sunR*0.92},
	}, 20, true, true)

	// 4 orbiting mechanical crank arms and planet spheres.
	type planetSpec struct {
		orbitR   float64
		planetR  float64
		azDeg    float64
		sleeveY  float64
		planetY  float64
		hasMoon  bool
		hasRings bool
	}
	planets := []planetSpec{
		{orbitR: r * 0.64, planetR: r * 0.078, azDeg: 35, sleeveY: drumTopY + r*0.42, planetY: cy - r*0.04},
		{orbitR: r * 0.96, planetR: r * 0.108, azDeg: 145, sleeveY: drumTopY + r*0.32, planetY: cy + r*0.06},
		{orbitR: r * 1.32, planetR: r * 0.128, azDeg: 245, sleeveY: drumTopY + r*0.22, planetY: cy - r*0.02, hasMoon: true},
		{orbitR: r * 1.70, planetR: r * 0.155, azDeg: 325, sleeveY: drumTopY + r*0.12, planetY: cy + r*0.08, hasRings: true},
	}

	for _, p := range planets {
		ang := p.azDeg * math.Pi / 180.0
		dx, dz := math.Cos(ang), math.Sin(ang)

		// Brass sleeve collar around central spindle.
		metal.AddLathe(0, 0, [][2]float64{
			{r * 0.17, p.sleeveY - r*0.032},
			{r * 0.17, p.sleeveY + r*0.032},
		}, 18, true, true)

		// Horizontal radial crank arm out to planet orbit radius.
		pStart := [3]float64{dx * r * 0.12, p.sleeveY, dz * r * 0.12}
		pElbow := [3]float64{dx * p.orbitR, p.sleeveY, dz * p.orbitR}
		metal.AddTube(pStart, pElbow, r*0.026, r*0.022, 10, true, true)

		// Elbow joint collar and vertical stem up to planet center.
		metal.AddSphere(pElbow, r*0.036, 0, 10, 6)
		pStemTop := [3]float64{dx * p.orbitR, p.planetY - p.planetR*0.92, dz * p.orbitR}
		metal.AddTube(pElbow, pStemTop, r*0.020, r*0.016, 10, true, true)

		// Planet UV sphere.
		pCenter := [3]float64{dx * p.orbitR, p.planetY, dz * p.orbitR}
		globe.AddSphere(pCenter, p.planetR, tiltRad, 24, 12)

		if p.hasMoon {
			moonAng := ang + 1.1
			mCenter := [3]float64{
				pCenter[0] + r*0.21*math.Cos(moonAng),
				pCenter[1] + r*0.04,
				pCenter[2] + r*0.21*math.Sin(moonAng),
			}
			metal.AddTube(
				[3]float64{pCenter[0], pCenter[1] - p.planetR*1.15, pCenter[2]},
				[3]float64{mCenter[0], pCenter[1] - p.planetR*1.15, mCenter[2]},
				r*0.012, r*0.010, 8, true, true,
			)
			metal.AddTube(
				[3]float64{mCenter[0], pCenter[1] - p.planetR*1.15, mCenter[2]},
				mCenter,
				r*0.010, r*0.008, 8, true, true,
			)
			globe.AddSphere(mCenter, r*0.042, 0, 14, 8)
		}

		if p.hasRings {
			ringAxis := mglbTiltAxis(tiltRad)
			metal.addFlatRing(pCenter, ringAxis, p.planetR*1.32, p.planetR*1.88, r*0.016, 32)
		}
	}

	// Stepped clockwork drum housing.
	stand.AddLathe(0, 0, [][2]float64{
		{r * 0.96, drumBaseY},
		{r * 0.98, drumBaseY + r*0.08},
		{r * 0.90, drumBaseY + r*0.14},
		{r * 0.88, drumTopY - r*0.10},
		{r * 0.94, drumTopY - r*0.05},
		{r * 0.84, drumTopY},
	}, 32, true, true)

	// Brass zodiac bezel ring and 16 decorative clockwork gear teeth around drum top.
	metal.addFlatRing([3]float64{0, drumTopY + r*0.01, 0}, [3]float64{0, 1, 0}, r*0.72, r*0.92, r*0.032, 32)
	const gearTeeth = 16
	for i := 0; i < gearTeeth; i++ {
		ang := float64(i) * (2.0 * math.Pi / float64(gearTeeth))
		p0 := [3]float64{r * 0.88 * math.Cos(ang), drumTopY - r*0.04, r * 0.88 * math.Sin(ang)}
		p1 := [3]float64{r * 0.98 * math.Cos(ang), drumTopY - r*0.04, r * 0.98 * math.Sin(ang)}
		metal.AddTube(p0, p1, r*0.028, r*0.022, 6, true, true)
	}

	// 4 brass ball feet grounding the drum at Y = 0.
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * (math.Pi / 2.0)
		fx := r * 0.82 * math.Cos(ang)
		fz := r * 0.82 * math.Sin(ang)
		metal.AddSphere([3]float64{fx, r * 0.07, fz}, r*0.07, 0, 12, 8)
	}
}

// mglbBuildHolo builds a futuristic sci-fi war-room holographic planet projector pedestal.
func mglbBuildHolo(globe, metal, stand *mglbBuilder, r, tiltRad float64) {
	cy := r * 2.15
	center := [3]float64{0, cy, 0}

	// Hovering faceted holographic planet sphere with clean equirectangular UVs.
	globe.addFacetedSphere(center, r, tiltRad, 24, 12)

	// Glowing holographic orbital rings around the planet.
	axis := mglbTiltAxis(tiltRad)
	eqU := mglbVecNorm([3]float64{math.Cos(tiltRad), -math.Sin(tiltRad), 0})
	globe.AddTorusArc(center, axis, eqU, r*1.26, r*0.018, 0, 2.0*math.Pi, 44, 8, false)
	secTilt := -(tiltRad + 22.0*math.Pi/180.0)
	secAxis := mglbTiltAxis(secTilt)
	secU := mglbVecNorm([3]float64{math.Cos(secTilt), -math.Sin(secTilt), 0})
	globe.AddTorusArc(center, secAxis, secU, r*1.42, r*0.014, 0, 2.0*math.Pi, 48, 8, false)

	// Glowing projection core ring hovering just above the emitter dish.
	globe.addFlatRing([3]float64{0, r * 0.84, 0}, [3]float64{0, 1, 0}, r*0.24, r*0.42, r*0.025, 24)

	// Metallic emitter ring and recessed focus dish.
	emitterY := r * 0.78
	metal.AddTorusArc([3]float64{0, emitterY, 0}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, r*0.92, r*0.062, 0, 2.0*math.Pi, 32, 10, false)
	metal.addFlatRing([3]float64{0, emitterY - r*0.04, 0}, [3]float64{0, 1, 0}, r*0.42, r*0.72, r*0.045, 24)

	// 4 angled projector emitter optics aimed inward/upward toward the hovering planet.
	for i := 0; i < 4; i++ {
		ang := float64(i) * (math.Pi / 2.0)
		dx, dz := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{dx * r * 1.02, emitterY - r*0.02, dz * r * 1.02}
		p1 := [3]float64{dx * r * 0.78, emitterY + r*0.16, dz * r * 0.78}
		metal.AddTube(p0, p1, r*0.072, r*0.048, 8, true, true)
	}

	// Beveled octagonal sci-fi alloy projector pedestal grounded at Y = 0.
	stand.AddLathe(0, 0, [][2]float64{
		{r * 1.18, 0.00},
		{r * 1.18, r * 0.12},
		{r * 1.04, r * 0.22},
		{r * 0.80, r * 0.36},
		{r * 0.76, r * 0.56},
		{r * 1.02, r * 0.70},
		{r * 0.96, r * 0.76},
	}, 8, true, true)

	// 4 structural alloy buttress fins around pedestal waist.
	for i := 0; i < 4; i++ {
		ang := (float64(i) + 0.5) * (math.Pi / 2.0)
		dx, dz := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{dx * r * 1.06, r * 0.14, dz * r * 1.06}
		p1 := [3]float64{dx * r * 0.94, r * 0.68, dz * r * 0.94}
		stand.AddTube(p0, p1, r*0.065, r*0.052, 6, true, true)
	}
}

// -----------------------------------------------------------------------------
// Low-level mesh builder & geometry primitives
// -----------------------------------------------------------------------------

type mglbBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mglbBuilder) AddVert(p, n [3]float64, u, v float64) uint32 {
	n = mglbVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mglbBuilder) AddTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mglbBuilder) TranslateY(dy float64) {
	dy32 := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += dy32
	}
}

func (b *mglbBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

// mglbTiltAxis returns the unit polar axis vector tilted clockwise around Z (north pole toward +X).
func mglbTiltAxis(tiltRad float64) [3]float64 {
	return [3]float64{math.Sin(tiltRad), math.Cos(tiltRad), 0}
}

// mglbRotateTilt rotates a local point or normal by tiltRad clockwise around Z (north pole toward +X).
func mglbRotateTilt(v [3]float64, tiltRad float64) [3]float64 {
	if tiltRad == 0 {
		return v
	}
	c, s := math.Cos(tiltRad), math.Sin(tiltRad)
	return [3]float64{
		v[0]*c + v[1]*s,
		-v[0]*s + v[1]*c,
		v[2],
	}
}

// addSphere builds a smooth UV sphere with clean equirectangular [0, 1]^2 UVs and outward normals.
func (b *mglbBuilder) AddSphere(center [3]float64, radius, tiltRad float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := -u * 2.0 * math.Pi
			localN := [3]float64{sp * math.Cos(theta), cp, sp * math.Sin(theta)}
			n := mglbRotateTilt(localN, tiltRad)
			p := mglbVecAdd(center, mglbVecScale(n, radius))
			row[sl] = b.AddVert(p, n, u, v)
		}
		grid[st] = row
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			v00 := grid[st][sl]
			v10 := grid[st][sl+1]
			v01 := grid[st+1][sl]
			v11 := grid[st+1][sl+1]
			if st > 0 {
				b.AddTri(v00, v01, v10)
			}
			if st < stacks-1 {
				b.AddTri(v10, v01, v11)
			}
		}
	}
}

// addFacetedSphere builds a flat-shaded faceted sphere with equirectangular [0, 1]^2 UVs.
func (b *mglbBuilder) addFacetedSphere(center [3]float64, radius, tiltRad float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	sample := func(st, sl int) ([3]float64, float64, float64) {
		v := float64(st) / float64(stacks)
		u := float64(sl) / float64(slices)
		phi := v * math.Pi
		theta := -u * 2.0 * math.Pi
		localN := [3]float64{math.Sin(phi) * math.Cos(theta), math.Cos(phi), math.Sin(phi) * math.Sin(theta)}
		n := mglbRotateTilt(localN, tiltRad)
		return mglbVecAdd(center, mglbVecScale(n, radius)), u, v
	}
	emitFlatTri := func(p0, p1, p2 [3]float64, u0, v0, u1, v1, u2, v2 float64) {
		e1 := mglbVecSub(p1, p0)
		e2 := mglbVecSub(p2, p0)
		fn := mglbVecNorm(mglbVecCross(e1, e2))
		i0 := b.AddVert(p0, fn, u0, v0)
		i1 := b.AddVert(p1, fn, u1, v1)
		i2 := b.AddVert(p2, fn, u2, v2)
		b.AddTri(i0, i1, i2)
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			p00, u00, v00 := sample(st, sl)
			p10, u10, v10 := sample(st, sl+1)
			p01, u01, v01 := sample(st+1, sl)
			p11, u11, v11 := sample(st+1, sl+1)
			if st > 0 {
				emitFlatTri(p00, p01, p10, u00, v00, u01, v01, u10, v10)
			}
			if st < stacks-1 {
				emitFlatTri(p10, p01, p11, u10, v10, u01, v01, u11, v11)
			}
		}
	}
}

// addLathe revolves a 2D (radius, y) profile around the vertical axis (cx, *, cz).
func (b *mglbBuilder) AddLathe(cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for j := 0; j < len(profile)-1; j++ {
		r0, y0 := profile[j][0], profile[j][1]
		r1, y1 := profile[j+1][0], profile[j+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-9 {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float64(j) / float64(len(profile)-1)
		v1 := float64(j+1) / float64(len(profile)-1)

		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			a0 := u0 * 2.0 * math.Pi
			a1 := u1 * 2.0 * math.Pi
			c0, s0 := math.Cos(a0), -math.Sin(a0)
			c1, s1 := math.Cos(a1), -math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			n0 := [3]float64{nr * c0, ny, nr * s0}
			n1 := [3]float64{nr * c1, ny, nr * s1}

			i00 := b.AddVert(p00, n0, u0, v0)
			i10 := b.AddVert(p10, n1, u1, v0)
			i11 := b.AddVert(p11, n1, u1, v1)
			i01 := b.AddVert(p01, n0, u0, v1)
			b.AddTri(i00, i10, i11)
			b.AddTri(i00, i11, i01)
		}
	}

	if capBottom && profile[0][0] > 1e-6 {
		r0, y0 := profile[0][0], profile[0][1]
		n := [3]float64{0, -1, 0}
		center := b.AddVert([3]float64{cx, y0, cz}, n, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(a), -math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r0*c, y0, cz + r0*s}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(center, ring[(i+1)%segs], ring[i])
		}
	}

	last := profile[len(profile)-1]
	if capTop && last[0] > 1e-6 {
		r1, y1 := last[0], last[1]
		n := [3]float64{0, 1, 0}
		center := b.AddVert([3]float64{cx, y1, cz}, n, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(a), -math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r1*c, y1, cz + r1*s}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

// addTorusArc builds a full torus or circular arc with outward normals and optional end caps.
func (b *mglbBuilder) AddTorusArc(center, axis, startDir [3]float64, majorR, minorR, startAngle, endAngle float64, majorSegs, minorSegs int, capEnds bool) {
	if majorSegs < 4 || minorSegs < 4 {
		return
	}
	axis = mglbVecNorm(axis)
	// Project startDir orthogonal to axis to build a right-handed basis (uAxis, vAxis, axis).
	proj := mglbVecSub(startDir, mglbVecScale(axis, mglbVecDot(startDir, axis)))
	if mglbVecLen(proj) < 1e-6 {
		ref := [3]float64{1, 0, 0}
		if math.Abs(mglbVecDot(axis, ref)) > 0.92 {
			ref = [3]float64{0, 1, 0}
		}
		proj = mglbVecCross(ref, axis)
	}
	uAxis := mglbVecNorm(proj)
	vAxis := mglbVecNorm(mglbVecCross(axis, uAxis))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := startAngle + u*(endAngle-startAngle)
		radial := mglbVecAdd(mglbVecScale(uAxis, math.Cos(theta)), mglbVecScale(vAxis, math.Sin(theta)))
		ringCenter := mglbVecAdd(center, mglbVecScale(radial, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			n := mglbVecAdd(mglbVecScale(radial, math.Cos(phi)), mglbVecScale(axis, math.Sin(phi)))
			p := mglbVecAdd(ringCenter, mglbVecScale(n, minorR))
			row[j] = b.AddVert(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			v00 := grid[i][j]
			v10 := grid[i+1][j]
			v01 := grid[i][j+1]
			v11 := grid[i+1][j+1]
			b.AddTri(v00, v10, v11)
			b.AddTri(v00, v11, v01)
		}
	}

	if capEnds {
		emitCap := func(theta float64, sign float64) {
			radial := mglbVecAdd(mglbVecScale(uAxis, math.Cos(theta)), mglbVecScale(vAxis, math.Sin(theta)))
			tangent := mglbVecAdd(mglbVecScale(uAxis, -math.Sin(theta)), mglbVecScale(vAxis, math.Cos(theta)))
			capN := mglbVecScale(tangent, sign)
			ringCenter := mglbVecAdd(center, mglbVecScale(radial, majorR))
			cIdx := b.AddVert(ringCenter, capN, 0.5, 0.5)
			ring := make([]uint32, minorSegs)
			for j := 0; j < minorSegs; j++ {
				phi := float64(j) / float64(minorSegs) * 2.0 * math.Pi
				offset := mglbVecAdd(mglbVecScale(radial, math.Cos(phi)), mglbVecScale(axis, math.Sin(phi)))
				p := mglbVecAdd(ringCenter, mglbVecScale(offset, minorR))
				ring[j] = b.AddVert(p, capN, 0.5+0.5*math.Cos(phi), 0.5+0.5*math.Sin(phi))
			}
			for j := 0; j < minorSegs; j++ {
				if sign > 0 {
					b.AddTri(cIdx, ring[(j+1)%minorSegs], ring[j])
				} else {
					b.AddTri(cIdx, ring[j], ring[(j+1)%minorSegs])
				}
			}
		}
		emitCap(startAngle, -1)
		emitCap(endAngle, 1)
	}
}

// addFlatRing builds a flat annular band centered at center with normal axis.
func (b *mglbBuilder) addFlatRing(center, axis [3]float64, innerR, outerR, thickness float64, segs int) {
	if segs < 6 || outerR <= innerR || thickness <= 0 {
		return
	}
	axis = mglbVecNorm(axis)
	ref := [3]float64{1, 0, 0}
	if math.Abs(mglbVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{0, 0, 1}
	}
	uAxis := mglbVecNorm(mglbVecCross(ref, axis))
	vAxis := mglbVecNorm(mglbVecCross(axis, uAxis))

	halfT := thickness * 0.5
	topOff := mglbVecScale(axis, halfT)
	botOff := mglbVecScale(axis, -halfT)
	negAxis := mglbVecScale(axis, -1)

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2.0 * math.Pi
		a1 := u1 * 2.0 * math.Pi
		d0 := mglbVecAdd(mglbVecScale(uAxis, math.Cos(a0)), mglbVecScale(vAxis, math.Sin(a0)))
		d1 := mglbVecAdd(mglbVecScale(uAxis, math.Cos(a1)), mglbVecScale(vAxis, math.Sin(a1)))

		in0 := mglbVecAdd(center, mglbVecScale(d0, innerR))
		in1 := mglbVecAdd(center, mglbVecScale(d1, innerR))
		out0 := mglbVecAdd(center, mglbVecScale(d0, outerR))
		out1 := mglbVecAdd(center, mglbVecScale(d1, outerR))

		// Top face (+axis).
		t00 := b.AddVert(mglbVecAdd(in0, topOff), axis, u0, 0)
		t10 := b.AddVert(mglbVecAdd(out0, topOff), axis, u0, 1)
		t11 := b.AddVert(mglbVecAdd(out1, topOff), axis, u1, 1)
		t01 := b.AddVert(mglbVecAdd(in1, topOff), axis, u1, 0)
		b.AddTri(t00, t10, t11)
		b.AddTri(t00, t11, t01)

		// Bottom face (-axis).
		b00 := b.AddVert(mglbVecAdd(in0, botOff), negAxis, u0, 0)
		b10 := b.AddVert(mglbVecAdd(out0, botOff), negAxis, u0, 1)
		b11 := b.AddVert(mglbVecAdd(out1, botOff), negAxis, u1, 1)
		b01 := b.AddVert(mglbVecAdd(in1, botOff), negAxis, u1, 0)
		b.AddTri(b00, b11, b10)
		b.AddTri(b00, b01, b11)

		// Outer cylindrical rim (+d).
		o00 := b.AddVert(mglbVecAdd(out0, botOff), d0, u0, 0)
		o10 := b.AddVert(mglbVecAdd(out1, botOff), d1, u1, 0)
		o11 := b.AddVert(mglbVecAdd(out1, topOff), d1, u1, 1)
		o01 := b.AddVert(mglbVecAdd(out0, topOff), d0, u0, 1)
		b.AddTri(o00, o10, o11)
		b.AddTri(o00, o11, o01)

		// Inner cylindrical rim (-d).
		nd0 := mglbVecScale(d0, -1)
		nd1 := mglbVecScale(d1, -1)
		n00 := b.AddVert(mglbVecAdd(in0, botOff), nd0, u0, 0)
		n10 := b.AddVert(mglbVecAdd(in1, botOff), nd1, u1, 0)
		n11 := b.AddVert(mglbVecAdd(in1, topOff), nd1, u1, 1)
		n01 := b.AddVert(mglbVecAdd(in0, topOff), nd0, u0, 1)
		b.AddTri(n00, n11, n10)
		b.AddTri(n00, n01, n11)
	}
}

// addTube builds a tapered cylinder between p0 and p1 with outward normals.
func (b *mglbBuilder) AddTube(p0, p1 [3]float64, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 3 {
		sides = 3
	}
	delta := mglbVecSub(p1, p0)
	length := mglbVecLen(delta)
	if length < 1e-9 {
		return
	}
	axis := mglbVecScale(delta, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mglbVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mglbVecNorm(mglbVecCross(ref, axis))
	vAxis := mglbVecNorm(mglbVecCross(axis, uAxis))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nRadial := length / slopeLen
	nAxial := dr / slopeLen

	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := f0 * 2.0 * math.Pi
		a1 := f1 * 2.0 * math.Pi

		dir0 := mglbVecAdd(mglbVecScale(uAxis, math.Cos(a0)), mglbVecScale(vAxis, math.Sin(a0)))
		dir1 := mglbVecAdd(mglbVecScale(uAxis, math.Cos(a1)), mglbVecScale(vAxis, math.Sin(a1)))

		q00 := mglbVecAdd(p0, mglbVecScale(dir0, r0))
		q10 := mglbVecAdd(p0, mglbVecScale(dir1, r0))
		q11 := mglbVecAdd(p1, mglbVecScale(dir1, r1))
		q01 := mglbVecAdd(p1, mglbVecScale(dir0, r1))

		n0 := mglbVecAdd(mglbVecScale(dir0, nRadial), mglbVecScale(axis, nAxial))
		n1 := mglbVecAdd(mglbVecScale(dir1, nRadial), mglbVecScale(axis, nAxial))

		v00 := b.AddVert(q00, n0, f0, 0)
		v10 := b.AddVert(q10, n1, f1, 0)
		v11 := b.AddVert(q11, n1, f1, 1)
		v01 := b.AddVert(q01, n0, f0, 1)
		b.AddTri(v00, v10, v11)
		b.AddTri(v00, v11, v01)
	}

	if capStart && r0 > 1e-6 {
		n := mglbVecScale(axis, -1)
		center := b.AddVert(p0, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mglbVecAdd(mglbVecScale(uAxis, c), mglbVecScale(vAxis, s))
			ring[i] = b.AddVert(mglbVecAdd(p0, mglbVecScale(dir, r0)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[(i+1)%sides], ring[i])
		}
	}

	if capEnd && r1 > 1e-6 {
		n := axis
		center := b.AddVert(p1, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mglbVecAdd(mglbVecScale(uAxis, c), mglbVecScale(vAxis, s))
			ring[i] = b.AddVert(mglbVecAdd(p1, mglbVecScale(dir, r1)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%sides])
		}
	}
}

// addFin builds a thin double-sided fletching blade spanning p0..p1 along spanDir with thickness.
func (b *mglbBuilder) AddFin(p0, p1, spanDir [3]float64, halfWidth, thickness float64) {
	axis := mglbVecNorm(mglbVecSub(p1, p0))
	span := mglbVecNorm(spanDir)
	thickDir := mglbVecNorm(mglbVecCross(axis, span))
	ht := thickness * 0.5

	// 8 corners of an oriented thin plate: bottom-left/right, top-left/right on +thick and -thick faces.
	c := [8][3]float64{
		mglbVecAdd(mglbVecAdd(p0, mglbVecScale(span, -halfWidth)), mglbVecScale(thickDir, -ht)),
		mglbVecAdd(mglbVecAdd(p0, mglbVecScale(span, halfWidth)), mglbVecScale(thickDir, -ht)),
		mglbVecAdd(mglbVecAdd(p1, mglbVecScale(span, halfWidth*0.6)), mglbVecScale(thickDir, -ht)),
		mglbVecAdd(mglbVecAdd(p1, mglbVecScale(span, -halfWidth*0.6)), mglbVecScale(thickDir, -ht)),
		mglbVecAdd(mglbVecAdd(p0, mglbVecScale(span, -halfWidth)), mglbVecScale(thickDir, ht)),
		mglbVecAdd(mglbVecAdd(p0, mglbVecScale(span, halfWidth)), mglbVecScale(thickDir, ht)),
		mglbVecAdd(mglbVecAdd(p1, mglbVecScale(span, halfWidth*0.6)), mglbVecScale(thickDir, ht)),
		mglbVecAdd(mglbVecAdd(p1, mglbVecScale(span, -halfWidth*0.6)), mglbVecScale(thickDir, ht)),
	}
	emitQuad := func(a, bPt, cPt, d [3]float64) {
		n := mglbVecNorm(mglbVecCross(mglbVecSub(bPt, a), mglbVecSub(cPt, a)))
		i0 := b.AddVert(a, n, 0, 0)
		i1 := b.AddVert(bPt, n, 1, 0)
		i2 := b.AddVert(cPt, n, 1, 1)
		i3 := b.AddVert(d, n, 0, 1)
		b.AddTri(i0, i1, i2)
		b.AddTri(i0, i2, i3)
	}
	// +thick face, -thick face, and 4 thin perimeter edges.
	emitQuad(c[4], c[7], c[6], c[5])
	emitQuad(c[0], c[1], c[2], c[3])
	emitQuad(c[0], c[4], c[5], c[1])
	emitQuad(c[1], c[5], c[6], c[2])
	emitQuad(c[2], c[6], c[7], c[3])
	emitQuad(c[3], c[7], c[4], c[0])
}

// -----------------------------------------------------------------------------
// Math, color, bounds & atomic IO helpers
// -----------------------------------------------------------------------------

func mglbCombinedBounds(builders ...*mglbBuilder) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, b := range builders {
		for _, p := range b.pos {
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
	return bMin, bMax
}

func mglbParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	r := mglbSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mglbSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mglbSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mglbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mglbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mglbVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mglbVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mglbVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mglbVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mglbVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mglbVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mglbVecNorm(a [3]float64) [3]float64 {
	l := mglbVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mglbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshglobe-*.tmp")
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
