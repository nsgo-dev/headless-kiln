package authormeshtelevision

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
	mtlsDefaultStyle     = "brass"
	mtlsDefaultElevation = 28.0
	mtlsDefaultExtend    = 0.85

	mtlsMinElevation = -20.0
	mtlsMaxElevation = 75.0

	mtlsCanonicalTripodHeight = 1.50
	mtlsCanonicalSpyglassLen  = 0.45
)

// MeshTelescopeOptions configures BuildMeshTelescope and WriteMeshTelescopeGLB.
type MeshTelescopeOptions struct {
	Style      string
	Height     float64
	Elevation  float64
	Extend     float64
	TubeColor  string
	StandColor string
	LensColor  string
}

// DefaultMeshTelescopeOptions returns the default procedural telescope prop options.
func DefaultMeshTelescopeOptions() MeshTelescopeOptions {
	return MeshTelescopeOptions{
		Style:      mtlsDefaultStyle,
		Height:     0,
		Elevation:  mtlsDefaultElevation,
		Extend:     mtlsDefaultExtend,
		TubeColor:  "",
		StandColor: "",
		LensColor:  "",
	}
}

// MeshTelescopeReport summarizes a BuildMeshTelescope or WriteMeshTelescopeGLB run.
type MeshTelescopeReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Height     float64    `json:"height"`
	Elevation  float64    `json:"elevation"`
	Extend     float64    `json:"extend"`
	TubeColor  string     `json:"tubeColor"`
	StandColor string     `json:"standColor"`
	LensColor  string     `json:"lensColor"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mtlsNormalizedOpts struct {
	style         string
	height        float64
	elevation     float64
	extend        float64
	tubeColorHex  string
	tubeColor     [3]float64
	standColorHex string
	standColor    [3]float64
	lensColorHex  string
	lensColor     [3]float64
}

func mtlsDefaultHeightForStyle(style string) float64 {
	if style == "spyglass" {
		return mtlsCanonicalSpyglassLen
	}
	return mtlsCanonicalTripodHeight
}

func mtlsDefaultColorsForStyle(style string) (tubeHex, standHex, lensHex string) {
	switch style {
	case "spyglass":
		return "#c89b3c", "#4a2e1d", "#4a88cc"
	case "observatory":
		return "#c89b3c", "#2c3036", "#4a88cc"
	case "viewfinder":
		return "#64707c", "#2c3036", "#4a88cc"
	case "scifi":
		return "#3a4654", "#232931", "#33e6ff"
	default: // brass
		return "#c89b3c", "#5c2c18", "#4a88cc"
	}
}

func mtlsNormalizeOptions(opts MeshTelescopeOptions) (mtlsNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mtlsDefaultStyle
	}
	switch style {
	case "brass", "spyglass", "observatory", "viewfinder", "scifi":
	default:
		return mtlsNormalizedOpts{}, fmt.Errorf("gen mesh telescope: unsupported style %q (want brass, spyglass, observatory, viewfinder, or scifi)", opts.Style)
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return mtlsNormalizedOpts{}, fmt.Errorf("gen mesh telescope: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = mtlsDefaultHeightForStyle(style)
	}

	elevation := opts.Elevation
	if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < mtlsMinElevation || elevation > mtlsMaxElevation {
		return mtlsNormalizedOpts{}, fmt.Errorf("gen mesh telescope: elevation must be in [%g, %g], got %v", mtlsMinElevation, mtlsMaxElevation, opts.Elevation)
	}

	extend := opts.Extend
	if math.IsNaN(extend) || math.IsInf(extend, 0) || extend < 0 || extend > 1 {
		return mtlsNormalizedOpts{}, fmt.Errorf("gen mesh telescope: extend must be in [0, 1], got %v", opts.Extend)
	}

	defTube, defStand, defLens := mtlsDefaultColorsForStyle(style)

	tubeHex := strings.TrimSpace(opts.TubeColor)
	if tubeHex == "" {
		tubeHex = defTube
	}
	tubeColor, tubeCanonHex, err := mtlsParseHexColor(tubeHex)
	if err != nil {
		return mtlsNormalizedOpts{}, diag.Usagef("-tube-color: %v", err)
	}

	standHex := strings.TrimSpace(opts.StandColor)
	if standHex == "" {
		standHex = defStand
	}
	standColor, standCanonHex, err := mtlsParseHexColor(standHex)
	if err != nil {
		return mtlsNormalizedOpts{}, diag.Usagef("-stand-color: %v", err)
	}

	lensHex := strings.TrimSpace(opts.LensColor)
	if lensHex == "" {
		lensHex = defLens
	}
	lensColor, lensCanonHex, err := mtlsParseHexColor(lensHex)
	if err != nil {
		return mtlsNormalizedOpts{}, diag.Usagef("-lens-color: %v", err)
	}

	return mtlsNormalizedOpts{
		style:         style,
		height:        height,
		elevation:     elevation,
		extend:        extend,
		tubeColorHex:  tubeCanonHex,
		tubeColor:     tubeColor,
		standColorHex: standCanonHex,
		standColor:    standColor,
		lensColorHex:  lensCanonHex,
		lensColor:     lensColor,
	}, nil
}

// BuildMeshTelescope builds a grounded multi-material procedural telescope prop.
func BuildMeshTelescope(opts MeshTelescopeOptions) (*scenemodel.Built, MeshTelescopeReport, error) {
	cfg, err := mtlsNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTelescopeReport{}, err
	}

	tube := &mtlsBuilder{}
	stand := &mtlsBuilder{}
	lens := &mtlsBuilder{}

	elevRad := cfg.elevation * math.Pi / 180.0

	switch cfg.style {
	case "brass":
		mtlsBuildBrass(tube, stand, lens, elevRad, cfg.extend)
	case "spyglass":
		mtlsBuildSpyglass(tube, stand, lens, cfg.extend)
	case "observatory":
		mtlsBuildObservatory(tube, stand, lens, elevRad, cfg.extend)
	case "viewfinder":
		mtlsBuildViewfinder(tube, stand, lens, elevRad)
	case "scifi":
		mtlsBuildSciFi(tube, stand, lens, elevRad)
	}

	if len(tube.pos) == 0 || len(stand.pos) == 0 || len(lens.pos) == 0 {
		return nil, MeshTelescopeReport{}, fmt.Errorf("gen mesh telescope: style %q produced incomplete geometry", cfg.style)
	}

	// Ground at Y = 0 and scale uniformly relative to style canonical dimension.
	bMin, bMax := mtlsCombinedBounds(tube, stand, lens)
	if bMax[1]-bMin[1] <= 1e-9 {
		return nil, MeshTelescopeReport{}, fmt.Errorf("gen mesh telescope: degenerate height for style %q", cfg.style)
	}
	var scale float64
	if cfg.style == "spyglass" {
		scale = cfg.height / mtlsCanonicalSpyglassLen
	} else {
		scale = cfg.height / mtlsCanonicalTripodHeight
	}
	shiftY := -bMin[1]
	tube.GroundAndScale(shiftY, scale)
	stand.GroundAndScale(shiftY, scale)
	lens.GroundAndScale(shiftY, scale)

	bMin, bMax = mtlsCombinedBounds(tube, stand, lens)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	tubeMetallic, tubeRoughness := float32(0.88), float32(0.24)
	standMetallic, standRoughness := float32(0.05), float32(0.48)
	lensMetallic, lensRoughness := float32(0.10), float32(0.06)
	var lensEmissive math3d.Vec3

	switch cfg.style {
	case "spyglass":
		standMetallic, standRoughness = 0.04, 0.65
	case "observatory":
		standMetallic, standRoughness = 0.72, 0.44
	case "viewfinder":
		tubeMetallic, tubeRoughness = 0.82, 0.32
		standMetallic, standRoughness = 0.72, 0.44
	case "scifi":
		tubeMetallic, tubeRoughness = 0.86, 0.26
		standMetallic, standRoughness = 0.78, 0.34
		lensMetallic, lensRoughness = 0.15, 0.08
		lensEmissive = math3d.Vec3{
			X: float32(cfg.lensColor[0] * 2.2),
			Y: float32(cfg.lensColor[1] * 2.2),
			Z: float32(cfg.lensColor[2] * 2.2),
		}
	}

	tubeMat := scenemodel.Material{
		Name: "telescope_tube",
		BaseColor: math3d.Vec4{
			X: float32(cfg.tubeColor[0]),
			Y: float32(cfg.tubeColor[1]),
			Z: float32(cfg.tubeColor[2]),
			W: 1,
		},
		Metallic:  tubeMetallic,
		Roughness: tubeRoughness,
	}

	standMat := scenemodel.Material{
		Name: "telescope_stand",
		BaseColor: math3d.Vec4{
			X: float32(cfg.standColor[0]),
			Y: float32(cfg.standColor[1]),
			Z: float32(cfg.standColor[2]),
			W: 1,
		},
		Metallic:  standMetallic,
		Roughness: standRoughness,
	}

	lensMat := scenemodel.Material{
		Name: "telescope_lens",
		BaseColor: math3d.Vec4{
			X: float32(cfg.lensColor[0]),
			Y: float32(cfg.lensColor[1]),
			Z: float32(cfg.lensColor[2]),
			W: 1,
		},
		Metallic:  lensMetallic,
		Roughness: lensRoughness,
		Emissive:  lensEmissive,
	}

	parts := []scenemodel.Part{
		{
			Mesh:       tube.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   tubeMat,
		},
		{
			Mesh:       stand.ToMesh(),
			MeshID:     2,
			MaterialID: 2,
			Material:   standMat,
		},
		{
			Mesh:       lens.ToMesh(),
			MeshID:     3,
			MaterialID: 3,
			Material:   lensMat,
		},
	}

	nodeName := "telescope_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshTelescopeReport{}, fmt.Errorf("gen mesh telescope: attach node: %w", err)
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

	rep := MeshTelescopeReport{
		Style:      cfg.style,
		Height:     cfg.height,
		Elevation:  cfg.elevation,
		Extend:     cfg.extend,
		TubeColor:  cfg.tubeColorHex,
		StandColor: cfg.standColorHex,
		LensColor:  cfg.lensColorHex,
		Vertices:   len(tube.pos) + len(stand.pos) + len(lens.pos),
		Triangles:  (len(tube.idx) + len(stand.idx) + len(lens.idx)) / 3,
		Submeshes:  len(parts),
		BoundsMin:  mtlsCleanVec3(bMin),
		BoundsMax:  mtlsCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTelescopeGLB generates a telescope prop mesh and writes it atomically to outPath.
func WriteMeshTelescopeGLB(outPath string, opts MeshTelescopeOptions) (MeshTelescopeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTelescopeReport{}, errors.New("gen mesh telescope: output path is required")
	}

	built, rep, err := BuildMeshTelescope(opts)
	if err != nil {
		return MeshTelescopeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTelescopeReport{}, fmt.Errorf("gen mesh telescope: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTelescopeReport{}, fmt.Errorf("gen mesh telescope: mkdir: %w", err)
	}
	if err := mtlsWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTelescopeReport{}, fmt.Errorf("gen mesh telescope: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Optical frame helper for aiming tubes at arbitrary elevation angles
// -----------------------------------------------------------------------------

type mtlsFrame struct {
	origin [3]float64
	right  [3]float64
	up     [3]float64
	fwd    [3]float64
}

func mtlsNewAimFrame(pivot [3]float64, elevRad float64) mtlsFrame {
	s, c := math.Sin(elevRad), math.Cos(elevRad)
	return mtlsFrame{
		origin: pivot,
		right:  [3]float64{1, 0, 0},
		up:     [3]float64{0, c, -s},
		fwd:    [3]float64{0, s, c},
	}
}

func (f mtlsFrame) Pt(lx, ly, lz float64) [3]float64 {
	p := mtlsVecAdd(f.origin, mtlsVecScale(f.right, lx))
	p = mtlsVecAdd(p, mtlsVecScale(f.up, ly))
	p = mtlsVecAdd(p, mtlsVecScale(f.fwd, lz))
	return p
}

// -----------------------------------------------------------------------------
// Style builders (canonical units; grounded at Y = 0 and scaled afterwards)
// -----------------------------------------------------------------------------

// mtlsBuildBrass builds a Victorian/wizard study polished-brass refracting
// telescope on a splayed mahogany tripod with central spreader and finder scope.
func mtlsBuildBrass(tube, stand, lens *mtlsBuilder, elevRad, extend float64) {
	// Tripod apex hub and mahogany legs meeting Y = 0.
	const hubY = 1.04
	const footR = 0.42
	const spreaderY = 0.52

	// Brass tripod crown hub and central column collar.
	tube.AddPrism(0, 0, hubY-0.04, hubY+0.05, 0.068, 0.062, 16, 0, true, true)
	tube.AddPrism(0, 0, hubY+0.05, hubY+0.13, 0.032, 0.030, 14, 0, true, true)

	// Alt-azimuth brass yoke fork rising to pivotY = 1.24.
	const pivotY = 1.24
	tube.AddOrientedBox([3]float64{0, hubY + 0.145, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.072, 0.015, 0.026)
	for _, side := range []float64{-1, 1} {
		x := side * 0.062
		tube.AddOrientedBox([3]float64{x, 0.5 * (hubY + 0.145 + pivotY), 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.011, 0.5*(pivotY-(hubY+0.145))+0.012, 0.020)
		// Trunnion tension knob on outer side of yoke arm.
		tube.AddTube([3]float64{x, pivotY, 0}, [3]float64{x + side*0.032, pivotY, 0}, 0.016, 0.016, 12, true, true)
		tube.AddTube([3]float64{x + side*0.024, pivotY, 0}, [3]float64{x + side*0.042, pivotY, 0}, 0.024, 0.022, 14, true, true)
	}

	// Central spreader hub & eyepiece tray at spreaderY.
	tube.AddPrism(0, 0, spreaderY-0.015, spreaderY+0.015, 0.052, 0.052, 16, 0, true, true)
	stand.AddPrism(0, 0, spreaderY+0.015, spreaderY+0.030, 0.105, 0.110, 18, 0, true, true)
	tube.AddTorus([3]float64{0, spreaderY + 0.028, 0}, [3]float64{0, 1, 0}, 0.108, 0.008, 18, 8)

	// 3 splayed mahogany tripod legs with brass foot ferrules and spreader struts.
	for i := 0; i < 3; i++ {
		ang := math.Pi/2.0 + float64(i)*2.0*math.Pi/3.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		tx, tz := -sa, ca // tangent vector perpendicular to leg radial direction

		footPt := [3]float64{footR * ca, 0.0, footR * sa}
		ferruleTop := [3]float64{(footR - 0.028) * ca, 0.085, (footR - 0.028) * sa}

		// Brass foot spike/ferrule grounded at Y = 0.
		tube.AddTube(footPt, ferruleTop, 0.010, 0.019, 10, true, true)

		// Dual mahogany leg rails from upper hinge clevis to lower ferrule clamp.
		for _, off := range []float64{-0.024, 0.024} {
			topRail := [3]float64{0.058*ca + off*tx, hubY - 0.01, 0.058*sa + off*tz}
			botRail := [3]float64{(footR-0.028)*ca + 0.45*off*tx, 0.085, (footR-0.028)*sa + 0.45*off*tz}
			stand.AddTube(topRail, botRail, 0.014, 0.011, 8, true, true)
		}
		// Upper brass clevis collar & mid-leg brass clamp band.
		tube.AddSphere(0.060*ca, hubY-0.01, 0.060*sa, 0.022, 0.018, 0.022, 10, 6)
		midR := 0.058 + (footR-0.028-0.058)*(hubY-spreaderY)/(hubY-0.085)
		midPt := [3]float64{midR * ca, spreaderY, midR * sa}
		tube.AddTube(
			[3]float64{midPt[0] - 0.028*tx, spreaderY, midPt[2] - 0.028*tz},
			[3]float64{midPt[0] + 0.028*tx, spreaderY, midPt[2] + 0.028*tz},
			0.014, 0.014, 10, true, true,
		)
		// Spreader strut from center hub to leg clamp.
		tube.AddTube([3]float64{0.045 * ca, spreaderY, 0.045 * sa}, midPt, 0.009, 0.009, 8, true, true)
	}

	// Optical tube assembly aimed at elevRad around (0, pivotY, 0).
	f := mtlsNewAimFrame([3]float64{0, pivotY, 0}, elevRad)

	// Cradle collar & trunnion axle.
	tube.AddTube(f.Pt(0, 0, -0.055), f.Pt(0, 0, 0.055), 0.052, 0.053, 20, true, true)
	tube.AddTube(f.Pt(-0.065, 0, 0), f.Pt(0.065, 0, 0), 0.011, 0.011, 10, true, true)

	// Main tapered brass optical tube.
	tube.AddTube(f.Pt(0, 0, -0.22), f.Pt(0, 0, 0.42), 0.042, 0.050, 22, true, true)
	// Decorative raised brass trim rings along the main tube.
	for _, zRing := range []float64{-0.18, 0.14, 0.40} {
		rRing := 0.042 + (0.050-0.042)*(zRing+0.22)/0.64 + 0.004
		tube.AddTorus(f.Pt(0, 0, zRing), f.fwd, rRing, 0.005, 22, 8)
	}

	// Flared objective dew shield hood + rolled brass lip.
	tube.AddTube(f.Pt(0, 0, 0.41), f.Pt(0, 0, 0.56), 0.054, 0.058, 22, true, true)
	tube.AddTorus(f.Pt(0, 0, 0.56), f.fwd, 0.058, 0.006, 22, 8)

	// Recessed convex blue-tinted objective glass lens.
	mtlsAddLensDisc(lens, f, 0, 0, 0.44, 0.049, 0.012, 1, 20)

	// Rear focuser housing + dual knurled focus wheels.
	tube.AddTube(f.Pt(0, 0, -0.32), f.Pt(0, 0, -0.22), 0.032, 0.036, 18, true, true)
	tube.AddTube(f.Pt(-0.064, -0.022, -0.27), f.Pt(0.064, -0.022, -0.27), 0.006, 0.006, 8, true, true)
	for _, side := range []float64{-1, 1} {
		tube.AddTube(f.Pt(side*0.052, -0.022, -0.27), f.Pt(side*0.068, -0.022, -0.27), 0.020, 0.020, 14, true, true)
	}

	// Telescoping rear drawtube controlled by extend (0..1).
	drawLen := 0.04 + 0.16*extend
	drawEndZ := -0.32 - drawLen
	tube.AddTube(f.Pt(0, 0, drawEndZ), f.Pt(0, 0, -0.31), 0.022, 0.023, 18, true, true)
	tube.AddTorus(f.Pt(0, 0, drawEndZ+0.01), f.fwd, 0.024, 0.004, 18, 8)
	// Eyepiece cup + ocular glass lens.
	tube.AddTube(f.Pt(0, 0, drawEndZ-0.038), f.Pt(0, 0, drawEndZ), 0.024, 0.017, 16, true, true)
	mtlsAddLensDisc(lens, f, 0, 0, drawEndZ-0.036, 0.015, 0.005, -1, 14)

	// Parallel brass finder scope mounted above the main tube on two stanchions.
	const finderY = 0.092
	for _, zPost := range []float64{-0.06, 0.14} {
		tube.AddTube(f.Pt(0, 0.044, zPost), f.Pt(0, finderY, zPost), 0.006, 0.006, 8, true, true)
		tube.AddTorus(f.Pt(0, finderY, zPost), f.fwd, 0.018, 0.004, 14, 6)
	}
	tube.AddTube(f.Pt(0, finderY, -0.14), f.Pt(0, finderY, 0.21), 0.012, 0.016, 14, true, true)
	tube.AddTube(f.Pt(0, finderY, 0.20), f.Pt(0, finderY, 0.25), 0.018, 0.019, 14, true, true)
	mtlsAddLensDisc(lens, f, 0, finderY, 0.23, 0.015, 0.004, 1, 12)
	mtlsAddLensDisc(lens, f, 0, finderY, -0.14, 0.010, 0.003, -1, 12)
}

// mtlsBuildSpyglass builds a handheld pirate/explorer 4-section collapsible
// brass-and-leather spyglass resting horizontally along +Z.
func mtlsBuildSpyglass(tube, stand, lens *mtlsBuilder, extend float64) {
	f := mtlsNewAimFrame([3]float64{0, 0.042, 0}, 0)

	// Section 1: Front leather-wrapped objective barrel (fixed length 0.145).
	const s1Front = 0.145
	const s1Back = 0.0
	// Flared brass sunshade hood and rolled lip.
	tube.AddTube(f.Pt(0, 0, s1Front-0.025), f.Pt(0, 0, s1Front+0.028), 0.037, 0.040, 24, true, true)
	tube.AddTorus(f.Pt(0, 0, s1Front+0.028), f.fwd, 0.040, 0.004, 24, 8)
	// Front & rear brass retaining collars framing the leather grip sleeve.
	tube.AddTube(f.Pt(0, 0, s1Front-0.038), f.Pt(0, 0, s1Front-0.020), 0.038, 0.038, 24, true, true)
	stand.AddTube(f.Pt(0, 0, s1Back+0.018), f.Pt(0, 0, s1Front-0.036), 0.036, 0.037, 24, true, true)
	tube.AddTube(f.Pt(0, 0, s1Back), f.Pt(0, 0, s1Back+0.020), 0.037, 0.038, 24, true, true)
	tube.AddTorus(f.Pt(0, 0, s1Back+0.004), f.fwd, 0.038, 0.0035, 24, 8)

	// Recessed convex blue-tinted objective glass lens.
	mtlsAddLensDisc(lens, f, 0, 0, s1Front+0.002, 0.033, 0.008, 1, 20)

	// Section 2: Mid-front brass drawtube.
	s2Step := 0.014 + 0.092*extend
	s2Back := s1Back - s2Step
	tube.AddTube(f.Pt(0, 0, s2Back), f.Pt(0, 0, s1Back+0.010), 0.029, 0.030, 22, true, true)
	tube.AddTorus(f.Pt(0, 0, s2Back+0.005), f.fwd, 0.031, 0.0032, 22, 8)

	// Section 3: Mid-rear brass drawtube.
	s3Step := 0.012 + 0.086*extend
	s3Back := s2Back - s3Step
	tube.AddTube(f.Pt(0, 0, s3Back), f.Pt(0, 0, s2Back+0.010), 0.023, 0.024, 20, true, true)
	tube.AddTorus(f.Pt(0, 0, s3Back+0.005), f.fwd, 0.025, 0.0028, 20, 8)

	// Section 4: Rear eyepiece drawtube + flared eyepiece cup + ocular lens.
	s4Step := 0.010 + 0.076*extend
	s4Back := s3Back - s4Step
	tube.AddTube(f.Pt(0, 0, s4Back), f.Pt(0, 0, s3Back+0.010), 0.018, 0.019, 18, true, true)
	tube.AddTube(f.Pt(0, 0, s4Back-0.022), f.Pt(0, 0, s4Back+0.004), 0.022, 0.018, 18, true, true)
	tube.AddTorus(f.Pt(0, 0, s4Back-0.022), f.fwd, 0.022, 0.003, 18, 8)
	mtlsAddLensDisc(lens, f, 0, 0, s4Back-0.020, 0.014, 0.004, -1, 16)
}

// mtlsBuildObservatory builds a heavy steampunk/renaissance observatory refractor
// on a cast-iron pillar pier with equatorial counterweight shaft and brass setting circles.
func mtlsBuildObservatory(tube, stand, lens *mtlsBuilder, elevRad, extend float64) {
	// Heavy stepped cast-iron bolted base flange at Y = 0.
	stand.AddPrism(0, 0, 0.00, 0.06, 0.34, 0.32, 20, 0, true, true)
	stand.AddPrism(0, 0, 0.06, 0.14, 0.28, 0.20, 20, 0, true, true)
	stand.AddPrism(0, 0, 0.14, 0.22, 0.19, 0.15, 16, 0, true, true)
	// 6 brass floor anchor bolts around the base flange.
	for i := 0; i < 6; i++ {
		a := float64(i) * math.Pi / 3.0
		tube.AddPrism(0.285*math.Cos(a), 0.285*math.Sin(a), 0.05, 0.082, 0.018, 0.018, 6, 0, true, true)
	}

	// Tapered cast-iron pillar pier with ornamental collar rings.
	stand.AddPrism(0, 0, 0.22, 0.90, 0.135, 0.102, 20, 0, true, true)
	stand.AddTorus([3]float64{0, 0.26, 0}, [3]float64{0, 1, 0}, 0.140, 0.016, 20, 8)
	stand.AddTorus([3]float64{0, 0.60, 0}, [3]float64{0, 1, 0}, 0.122, 0.013, 20, 8)
	stand.AddPrism(0, 0, 0.90, 0.98, 0.145, 0.135, 20, 0, true, true)

	// Polar equatorial mount head housing.
	const headY = 1.08
	const polarLat = 38.0 * math.Pi / 180.0
	polarDir := [3]float64{0, math.Sin(polarLat), math.Cos(polarLat)}
	headCenter := [3]float64{0, headY, 0}

	stand.AddTube(
		mtlsVecAdd(headCenter, mtlsVecScale(polarDir, -0.14)),
		mtlsVecAdd(headCenter, mtlsVecScale(polarDir, 0.14)),
		0.072, 0.064, 18, true, true,
	)
	// Brass Right Ascension (RA) setting circle disc.
	tube.AddTube(
		mtlsVecAdd(headCenter, mtlsVecScale(polarDir, -0.095)),
		mtlsVecAdd(headCenter, mtlsVecScale(polarDir, -0.075)),
		0.115, 0.115, 24, true, true,
	)

	// Declination axis & equatorial counterweight shaft extending downward to -X.
	const pivotY = 1.21
	// Cross-block connecting polar shaft to declination shaft.
	stand.AddTube([3]float64{0, headY + 0.04, 0.02}, [3]float64{0, pivotY, 0.02}, 0.048, 0.044, 16, true, true)
	// Brass Declination setting circle disc.
	tube.AddTube([3]float64{-0.085, pivotY, 0.02}, [3]float64{-0.065, pivotY, 0.02}, 0.095, 0.095, 22, true, true)

	// Counterweight shaft & heavy cast-iron counterweights angled down-left (-X, -Y).
	cwStart := [3]float64{-0.07, pivotY, 0.02}
	cwEnd := [3]float64{-0.38, pivotY - 0.24, 0.02}
	tube.AddTube(cwStart, cwEnd, 0.016, 0.015, 12, true, true)
	cwDir := mtlsVecNorm(mtlsVecSub(cwEnd, cwStart))
	for _, dist := range []float64{0.21, 0.30} {
		c0 := mtlsVecAdd(cwStart, mtlsVecScale(cwDir, dist))
		c1 := mtlsVecAdd(cwStart, mtlsVecScale(cwDir, dist+0.062))
		stand.AddTube(c0, c1, 0.072, 0.072, 18, true, true)
		tube.AddTorus(c0, cwDir, 0.073, 0.006, 18, 8)
	}
	// Brass end cap on counterweight shaft.
	tube.AddSphere(cwEnd[0], cwEnd[1], cwEnd[2], 0.022, 0.022, 0.022, 10, 6)

	// Heavy observatory refractor tube mounted on +X side of declination head.
	f := mtlsNewAimFrame([3]float64{0.08, pivotY, 0.02}, elevRad)

	// Dovetail bar + dual brass mounting rings.
	stand.AddOrientedBox(f.Pt(-0.065, 0, 0.04), f.right, f.up, f.fwd, 0.018, 0.028, 0.16)
	for _, zClamp := range []float64{-0.08, 0.16} {
		tube.AddTube(f.Pt(0, 0, zClamp-0.022), f.Pt(0, 0, zClamp+0.022), 0.078, 0.078, 24, true, true)
	}

	// Main heavy brass optical tube.
	tube.AddTube(f.Pt(0, 0, -0.34), f.Pt(0, 0, 0.54), 0.064, 0.074, 24, true, true)
	for _, zRing := range []float64{-0.28, 0.04, 0.34, 0.52} {
		rRing := 0.064 + (0.074-0.064)*(zRing+0.34)/0.88 + 0.005
		tube.AddTorus(f.Pt(0, 0, zRing), f.fwd, rRing, 0.006, 24, 8)
	}

	// Heavy flared dew shield + objective lens.
	tube.AddTube(f.Pt(0, 0, 0.53), f.Pt(0, 0, 0.72), 0.078, 0.084, 24, true, true)
	tube.AddTorus(f.Pt(0, 0, 0.72), f.fwd, 0.084, 0.007, 24, 8)
	mtlsAddLensDisc(lens, f, 0, 0, 0.57, 0.072, 0.016, 1, 22)

	// Focuser barrel, dual spoked brass focus wheels, drawtube, and eyepiece.
	tube.AddTube(f.Pt(0, 0, -0.45), f.Pt(0, 0, -0.34), 0.046, 0.052, 20, true, true)
	tube.AddTube(f.Pt(-0.085, -0.028, -0.40), f.Pt(0.085, -0.028, -0.40), 0.008, 0.008, 10, true, true)
	for _, side := range []float64{-1, 1} {
		tube.AddTorus(f.Pt(side*0.082, -0.028, -0.40), f.right, 0.032, 0.006, 16, 8)
		tube.AddTube(f.Pt(side*0.076, -0.028, -0.40), f.Pt(side*0.088, -0.028, -0.40), 0.012, 0.012, 12, true, true)
	}
	drawLen := 0.04 + 0.14*extend
	drawEndZ := -0.45 - drawLen
	tube.AddTube(f.Pt(0, 0, drawEndZ), f.Pt(0, 0, -0.44), 0.030, 0.032, 18, true, true)
	tube.AddTube(f.Pt(0, 0, drawEndZ-0.045), f.Pt(0, 0, drawEndZ), 0.028, 0.022, 16, true, true)
	mtlsAddLensDisc(lens, f, 0, 0, drawEndZ-0.043, 0.018, 0.005, -1, 14)

	// Side-mounted brass guide/finder scope on dual brackets.
	const guideY = 0.118
	for _, zPost := range []float64{-0.12, 0.22} {
		tube.AddTube(f.Pt(0, 0.068, zPost), f.Pt(0, guideY, zPost), 0.008, 0.008, 8, true, true)
		tube.AddTorus(f.Pt(0, guideY, zPost), f.fwd, 0.026, 0.005, 16, 6)
	}
	tube.AddTube(f.Pt(0, guideY, -0.22), f.Pt(0, guideY, 0.34), 0.020, 0.024, 16, true, true)
	mtlsAddLensDisc(lens, f, 0, guideY, 0.33, 0.021, 0.005, 1, 14)
	mtlsAddLensDisc(lens, f, 0, guideY, -0.22, 0.015, 0.004, -1, 14)
}

// mtlsBuildViewfinder builds an iconic tourist/scenic-overlook coin-operated
// binocular tower viewer on a sturdy flanged cast-iron pedestal post.
func mtlsBuildViewfinder(tube, stand, lens *mtlsBuilder, elevRad float64) {
	// Flanged cast-iron circular base plate with child-step ring and gussets.
	stand.AddPrism(0, 0, 0.00, 0.055, 0.28, 0.26, 22, 0, true, true)
	stand.AddPrism(0, 0, 0.055, 0.12, 0.20, 0.12, 20, 0, true, true)
	// 4 radial reinforcing gussets on the base flange.
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi / 2.0
		ca, sa := math.Cos(a), math.Sin(a)
		stand.AddTube([3]float64{0.23 * ca, 0.05, 0.23 * sa}, [3]float64{0.08 * ca, 0.20, 0.08 * sa}, 0.022, 0.016, 8, true, true)
		tube.AddPrism(0.24*ca, 0.24*sa, 0.05, 0.072, 0.014, 0.014, 6, 0, true, true)
	}
	// Raised step ring for kids to stand on.
	stand.AddTorus([3]float64{0, 0.18, 0}, [3]float64{0, 1, 0}, 0.19, 0.018, 22, 8)
	for i := 0; i < 4; i++ {
		a := math.Pi/4.0 + float64(i)*math.Pi/2.0
		stand.AddTube([3]float64{0.07 * math.Cos(a), 0.18, 0.07 * math.Sin(a)}, [3]float64{0.18 * math.Cos(a), 0.18, 0.18 * math.Sin(a)}, 0.014, 0.014, 8, true, true)
	}

	// Sturdy cast-iron pedestal column & swivel turret.
	stand.AddPrism(0, 0, 0.12, 1.12, 0.078, 0.068, 20, 0, true, true)
	stand.AddTorus([3]float64{0, 0.62, 0}, [3]float64{0, 1, 0}, 0.078, 0.012, 20, 8)
	stand.AddPrism(0, 0, 1.12, 1.22, 0.092, 0.082, 20, 0, true, true)

	// Cast-iron yoke cradle up to pivot at Y = 1.34.
	const pivotY = 1.34
	stand.AddOrientedBox([3]float64{0, 1.235, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.115, 0.020, 0.042)
	for _, side := range []float64{-1, 1} {
		stand.AddOrientedBox([3]float64{side * 0.105, 1.295, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.016, 0.065, 0.036)
	}

	// Sculpted coin-operated binocular viewing head aimed at elevRad.
	f := mtlsNewAimFrame([3]float64{0, pivotY, 0}, elevRad)

	// Central sculpted binocular body + lower coin mechanism housing.
	tube.AddOrientedBox(f.Pt(0, 0.01, 0.02), f.right, f.up, f.fwd, 0.095, 0.056, 0.145)
	tube.AddOrientedBox(f.Pt(0, -0.055, -0.01), f.right, f.up, f.fwd, 0.064, 0.048, 0.095)
	// Side coin-slot bezel plate on right side.
	stand.AddOrientedBox(f.Pt(0.068, -0.052, -0.01), f.right, f.up, f.fwd, 0.008, 0.030, 0.024)

	// Twin side-by-side forward binocular optical barrels + angled hoods + lenses.
	for _, side := range []float64{-1, 1} {
		bx := side * 0.062
		tube.AddTube(f.Pt(bx, 0.018, -0.04), f.Pt(bx, 0.018, 0.24), 0.046, 0.056, 20, true, true)
		tube.AddTorus(f.Pt(bx, 0.018, 0.24), f.fwd, 0.056, 0.006, 20, 8)
		// Objective lens recessed inside each barrel.
		mtlsAddLensDisc(lens, f, bx, 0.018, 0.21, 0.046, 0.010, 1, 18)

		// Rear angled rubber-rimmed eyecups + ocular lenses.
		ex := side * 0.036
		tube.AddTube(f.Pt(ex, 0.015, -0.175), f.Pt(ex, 0.015, -0.11), 0.022, 0.026, 16, true, true)
		stand.AddTube(f.Pt(ex, 0.015, -0.205), f.Pt(ex, 0.015, -0.172), 0.028, 0.023, 16, true, true)
		mtlsAddLensDisc(lens, f, ex, 0.015, -0.195, 0.016, 0.004, -1, 14)

		// Side knurled aiming handles.
		stand.AddTube(f.Pt(side*0.095, -0.015, -0.05), f.Pt(side*0.185, -0.035, -0.09), 0.013, 0.016, 12, true, true)
		tube.AddSphere(f.Pt(side*0.188, -0.036, -0.092)[0], f.Pt(side*0.188, -0.036, -0.092)[1], f.Pt(side*0.188, -0.036, -0.092)[2], 0.018, 0.018, 0.018, 10, 6)
	}
}

// mtlsBuildSciFi builds a futuristic angular armored planetary sensor scope on
// a 3-strut hydraulic tripod with a glowing emissive optical lens ring.
func mtlsBuildSciFi(tube, stand, lens *mtlsBuilder, elevRad float64) {
	const hubY = 0.98
	const footR = 0.45
	const braceY = 0.48

	// Hexagonal armored tripod hub & motorized azimuth gimbal.
	stand.AddPrism(0, 0, hubY-0.06, hubY+0.04, 0.115, 0.105, 6, 0, true, true)
	tube.AddPrism(0, 0, hubY+0.04, hubY+0.13, 0.072, 0.066, 8, math.Pi/8, true, true)

	// Dual-arm angular gimbal fork yoke rising to pivotY = 1.24.
	const pivotY = 1.24
	stand.AddOrientedBox([3]float64{0, hubY + 0.145, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.118, 0.022, 0.052)
	for _, side := range []float64{-1, 1} {
		stand.AddOrientedBox([3]float64{side * 0.108, 0.5 * (hubY + 0.145 + pivotY), 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.020, 0.5*(pivotY-(hubY+0.145))+0.018, 0.046)
		// Metallic gimbal servo drum on outside of each yoke arm.
		tube.AddTube([3]float64{side * 0.115, pivotY, 0}, [3]float64{side * 0.145, pivotY, 0}, 0.036, 0.030, 8, true, true)
	}

	// Central triangular hydraulic stabilizer core at braceY.
	stand.AddPrism(0, 0, braceY-0.025, braceY+0.025, 0.075, 0.075, 6, 0, true, true)

	// 3 armored hydraulic tripod legs with flat foot pads, outer sleeves, and metallic pistons.
	for i := 0; i < 3; i++ {
		ang := math.Pi/2.0 + float64(i)*2.0*math.Pi/3.0
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Articulated flat hexagonal foot pad grounded at Y = 0.
		stand.AddPrism(footR*ca, footR*sa, 0.00, 0.035, 0.065, 0.052, 6, ang, true, true)
		tube.AddSphere(footR*ca, 0.045, footR*sa, 0.026, 0.022, 0.026, 10, 6)

		topPt := [3]float64{0.095 * ca, hubY - 0.02, 0.095 * sa}
		midPt := [3]float64{(0.095 + 0.52*(footR-0.095)) * ca, 0.48, (0.095 + 0.52*(footR-0.095)) * sa}
		botPt := [3]float64{footR * ca, 0.045, footR * sa}

		// Upper heavy hexagonal hydraulic cylinder sleeve.
		stand.AddTube(topPt, midPt, 0.034, 0.030, 6, true, true)
		// Lower chrome/titanium hydraulic piston rod.
		tube.AddTube(midPt, botPt, 0.018, 0.016, 12, true, true)
		// Secondary parallel hydraulic actuator rod on inner side of upper leg.
		tube.AddTube(
			[3]float64{0.055 * ca, hubY - 0.05, 0.055 * sa},
			[3]float64{midPt[0] - 0.035*ca, braceY, midPt[2] - 0.035*sa},
			0.010, 0.010, 8, true, true,
		)
		// Cross-brace strut to central stabilizer core.
		stand.AddTube([3]float64{0.065 * ca, braceY, 0.065 * sa}, midPt, 0.015, 0.015, 6, true, true)
	}

	// Futuristic angular armored planetary sensor scope aimed at elevRad.
	f := mtlsNewAimFrame([3]float64{0, pivotY, 0}, elevRad)

	// Chamfered octagonal armored main chassis.
	tube.AddTube(f.Pt(0, 0, -0.26), f.Pt(0, 0, 0.34), 0.078, 0.088, 8, true, true)
	// Armor side plates and top tactical sensor rail.
	stand.AddOrientedBox(f.Pt(0, 0.095, 0.04), f.right, f.up, f.fwd, 0.028, 0.016, 0.24)
	for _, side := range []float64{-1, 1} {
		// Armored side cooling fins.
		stand.AddOrientedBox(f.Pt(side*0.088, 0, -0.02), f.right, f.up, f.fwd, 0.016, 0.048, 0.18)
		for _, zFin := range []float64{-0.12, -0.05, 0.02, 0.09} {
			tube.AddOrientedBox(f.Pt(side*0.102, 0, zFin), f.right, f.up, f.fwd, 0.010, 0.040, 0.014)
		}
	}

	// Forward angular armored baffle shroud + top/bottom visor plates.
	tube.AddTube(f.Pt(0, 0, 0.33), f.Pt(0, 0, 0.48), 0.094, 0.102, 8, true, true)
	stand.AddOrientedBox(f.Pt(0, 0.102, 0.45), f.right, f.up, f.fwd, 0.062, 0.012, 0.085)
	stand.AddOrientedBox(f.Pt(0, -0.102, 0.42), f.right, f.up, f.fwd, 0.056, 0.012, 0.065)

	// Glowing emissive primary sensor aperture + outer glowing optical sensor ring!
	mtlsAddLensDisc(lens, f, 0, 0, 0.42, 0.062, 0.014, 1, 20)
	lens.AddTorus(f.Pt(0, 0, 0.475), f.fwd, 0.084, 0.009, 24, 10)

	// Side-mounted lidar/rangefinder pod with glowing emitter aperture.
	stand.AddOrientedBox(f.Pt(0.082, 0.072, 0.14), f.right, f.up, f.fwd, 0.026, 0.024, 0.12)
	mtlsAddLensDisc(lens, f, 0.082, 0.072, 0.262, 0.015, 0.004, 1, 12)

	// Rear holographic eyepiece module + glowing viewport.
	stand.AddOrientedBox(f.Pt(0, 0, -0.31), f.right, f.up, f.fwd, 0.058, 0.052, 0.055)
	tube.AddTube(f.Pt(0, 0, -0.39), f.Pt(0, 0, -0.35), 0.034, 0.038, 8, true, true)
	mtlsAddLensDisc(lens, f, 0, 0, -0.392, 0.024, 0.005, -1, 14)
}

// mtlsAddLensDisc builds a smooth convex spherical-cap optical glass lens
// facing along dirSign * f.fwd (+1 objective, -1 ocular).
func mtlsAddLensDisc(b *mtlsBuilder, f mtlsFrame, cx, cy, cz, radius, bulge, dirSign float64, segs int) {
	if segs < 8 {
		segs = 8
	}
	const rings = 4
	axis := mtlsVecScale(f.fwd, dirSign)
	center := f.Pt(cx, cy, cz)

	apex := mtlsVecAdd(center, mtlsVecScale(axis, bulge))
	apexIdx := b.AddVert(apex, axis, 0.5, 0.5)

	ringIdx := make([][]uint32, rings)
	for r := 1; r <= rings; r++ {
		t := float64(r) / float64(rings)
		rr := radius * t
		// Parabolic dome profile: z(t) = bulge * (1 - t^2)
		dz := bulge * (1.0 - t*t)
		// Outward surface normal from slope dz/dr = -2*bulge*t / radius
		slope := 2.0 * bulge * t / radius
		nAxial := 1.0 / math.Hypot(1.0, slope)
		nRadial := slope / math.Hypot(1.0, slope)

		row := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			radDir := mtlsVecAdd(mtlsVecScale(f.right, c), mtlsVecScale(f.up, s))
			p := mtlsVecAdd(center, mtlsVecScale(radDir, rr))
			p = mtlsVecAdd(p, mtlsVecScale(axis, dz))
			n := mtlsVecAdd(mtlsVecScale(axis, nAxial), mtlsVecScale(radDir, nRadial))
			u := 0.5 + 0.5*t*c
			v := 0.5 + 0.5*t*s
			row[i] = b.AddVert(p, n, u, v)
		}
		ringIdx[r-1] = row
	}

	// Inner fan from apex to ring 0.
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		b.AddTri(apexIdx, ringIdx[0][i], ringIdx[0][next])
	}
	// Quads between concentric rings.
	for r := 0; r < rings-1; r++ {
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.AddTri(ringIdx[r][i], ringIdx[r+1][i], ringIdx[r+1][next])
			b.AddTri(ringIdx[r][i], ringIdx[r+1][next], ringIdx[r][next])
		}
	}
}

// -----------------------------------------------------------------------------
// Geometry builder & math helpers
// -----------------------------------------------------------------------------

type mtlsBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mtlsBuilder) AddVert(p, n [3]float64, u, v float64) uint32 {
	nn := mtlsVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

// addTri appends a triangle and enforces outward winding relative to the average vertex normal.
func (b *mtlsBuilder) AddTri(i0, i1, i2 uint32) {
	p0 := [3]float64{float64(b.pos[i0].X), float64(b.pos[i0].Y), float64(b.pos[i0].Z)}
	p1 := [3]float64{float64(b.pos[i1].X), float64(b.pos[i1].Y), float64(b.pos[i1].Z)}
	p2 := [3]float64{float64(b.pos[i2].X), float64(b.pos[i2].Y), float64(b.pos[i2].Z)}
	face := mtlsVecCross(mtlsVecSub(p1, p0), mtlsVecSub(p2, p0))
	avgN := [3]float64{
		float64(b.nrm[i0].X + b.nrm[i1].X + b.nrm[i2].X),
		float64(b.nrm[i0].Y + b.nrm[i1].Y + b.nrm[i2].Y),
		float64(b.nrm[i0].Z + b.nrm[i1].Z + b.nrm[i2].Z),
	}
	if mtlsVecDot(face, avgN) < 0 {
		i1, i2 = i2, i1
	}
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mtlsBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	v0 := b.AddVert(p0, n, 0, 0)
	v1 := b.AddVert(p1, n, 1, 0)
	v2 := b.AddVert(p2, n, 1, 1)
	v3 := b.AddVert(p3, n, 0, 1)
	b.AddTri(v0, v1, v2)
	b.AddTri(v0, v2, v3)
}

func (b *mtlsBuilder) AddOrientedBox(center, axX, axY, axZ [3]float64, hx, hy, hz float64) {
	axX = mtlsVecNorm(axX)
	axY = mtlsVecNorm(axY)
	axZ = mtlsVecNorm(axZ)

	pt := func(sx, sy, sz float64) [3]float64 {
		p := mtlsVecAdd(center, mtlsVecScale(axX, sx*hx))
		p = mtlsVecAdd(p, mtlsVecScale(axY, sy*hy))
		p = mtlsVecAdd(p, mtlsVecScale(axZ, sz*hz))
		return p
	}

	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), axX)
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mtlsVecScale(axX, -1))
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), axY)
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mtlsVecScale(axY, -1))
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), axZ)
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mtlsVecScale(axZ, -1))
}

func (b *mtlsBuilder) AddPrism(cx, cz, y0, y1, r0, r1 float64, sides int, angleOffset float64, capBottom, capTop bool) {
	if sides < 3 {
		sides = 3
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

	for i := 0; i < sides; i++ {
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		a0 := angleOffset + u0*2.0*math.Pi
		a1 := angleOffset + u1*2.0*math.Pi

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		n0 := [3]float64{nr * c0, ny, nr * s0}
		n1 := [3]float64{nr * c1, ny, nr * s1}

		v00 := b.AddVert(p00, n0, u0, 0)
		v10 := b.AddVert(p10, n1, u1, 0)
		v11 := b.AddVert(p11, n1, u1, 1)
		v01 := b.AddVert(p01, n0, u0, 1)
		b.AddTri(v00, v11, v10)
		b.AddTri(v00, v01, v11)
	}

	if capBottom && r0 > 1e-6 {
		n := [3]float64{0, -1, 0}
		center := b.AddVert([3]float64{cx, y0, cz}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := angleOffset + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r0*c, y0, cz + r0*s}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%sides])
		}
	}

	if capTop && r1 > 1e-6 {
		n := [3]float64{0, 1, 0}
		center := b.AddVert([3]float64{cx, y1, cz}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := angleOffset + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r1*c, y1, cz + r1*s}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[(i+1)%sides], ring[i])
		}
	}
}

func (b *mtlsBuilder) AddTube(p0, p1 [3]float64, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 3 {
		sides = 3
	}
	delta := mtlsVecSub(p1, p0)
	length := mtlsVecLen(delta)
	if length < 1e-9 {
		return
	}
	axis := mtlsVecScale(delta, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mtlsVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mtlsVecNorm(mtlsVecCross(ref, axis))
	vAxis := mtlsVecNorm(mtlsVecCross(axis, uAxis))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := f0 * 2.0 * math.Pi
		a1 := f1 * 2.0 * math.Pi

		dir0 := mtlsVecAdd(mtlsVecScale(uAxis, math.Cos(a0)), mtlsVecScale(vAxis, math.Sin(a0)))
		dir1 := mtlsVecAdd(mtlsVecScale(uAxis, math.Cos(a1)), mtlsVecScale(vAxis, math.Sin(a1)))

		q00 := mtlsVecAdd(p0, mtlsVecScale(dir0, r0))
		q10 := mtlsVecAdd(p0, mtlsVecScale(dir1, r0))
		q11 := mtlsVecAdd(p1, mtlsVecScale(dir1, r1))
		q01 := mtlsVecAdd(p1, mtlsVecScale(dir0, r1))

		n0 := mtlsVecAdd(mtlsVecScale(dir0, nRadial), mtlsVecScale(axis, nAxial))
		n1 := mtlsVecAdd(mtlsVecScale(dir1, nRadial), mtlsVecScale(axis, nAxial))

		v00 := b.AddVert(q00, n0, f0, 0)
		v10 := b.AddVert(q10, n1, f1, 0)
		v11 := b.AddVert(q11, n1, f1, 1)
		v01 := b.AddVert(q01, n0, f0, 1)
		b.AddTri(v00, v10, v11)
		b.AddTri(v00, v11, v01)
	}

	if capStart && r0 > 1e-6 {
		n := mtlsVecScale(axis, -1)
		center := b.AddVert(p0, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mtlsVecAdd(mtlsVecScale(uAxis, c), mtlsVecScale(vAxis, s))
			ring[i] = b.AddVert(mtlsVecAdd(p0, mtlsVecScale(dir, r0)), n, 0.5+0.5*c, 0.5+0.5*s)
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
			dir := mtlsVecAdd(mtlsVecScale(uAxis, c), mtlsVecScale(vAxis, s))
			ring[i] = b.AddVert(mtlsVecAdd(p1, mtlsVecScale(dir, r1)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%sides])
		}
	}
}

func (b *mtlsBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, slices, stacks int) {
	if slices < 4 {
		slices = 4
	}
	if stacks < 3 {
		stacks = 3
	}
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2.0 * math.Pi
			ct, stt := math.Cos(theta), math.Sin(theta)
			dx := sp * ct
			dy := cp
			dz := sp * stt
			p := [3]float64{cx + rx*dx, cy + ry*dy, cz + rz*dz}
			n := [3]float64{dx / rx, dy / ry, dz / rz}
			row[sl] = b.AddVert(p, n, u, 1.0-v)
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

func (b *mtlsBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	axis = mtlsVecNorm(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mtlsVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mtlsVecNorm(mtlsVecCross(ref, axis))
	vAxis := mtlsVecNorm(mtlsVecCross(axis, uAxis))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		radial := mtlsVecAdd(mtlsVecScale(uAxis, math.Cos(theta)), mtlsVecScale(vAxis, math.Sin(theta)))
		ringCenter := mtlsVecAdd(center, mtlsVecScale(radial, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			n := mtlsVecAdd(mtlsVecScale(radial, math.Cos(phi)), mtlsVecScale(axis, math.Sin(phi)))
			p := mtlsVecAdd(ringCenter, mtlsVecScale(n, minorR))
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
}

func (b *mtlsBuilder) GroundAndScale(shiftY, scale float64) {
	s := float32(scale)
	dy := float32(shiftY)
	for i := range b.pos {
		b.pos[i].X *= s
		b.pos[i].Y = (b.pos[i].Y + dy) * s
		b.pos[i].Z *= s
	}
}

func (b *mtlsBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

func mtlsCombinedBounds(builders ...*mtlsBuilder) ([3]float64, [3]float64) {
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

func mtlsParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	r := mtlsSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mtlsSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mtlsSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mtlsSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtlsCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mtlsVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mtlsVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mtlsVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mtlsVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mtlsVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mtlsVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mtlsVecNorm(a [3]float64) [3]float64 {
	l := mtlsVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mtlsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshtelescope-*.tmp")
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
