package authormeshcatapult

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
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
	mbnkDefaultStyle      = "pillbox"
	mbnkDefaultWidth      = 4.5
	mbnkDefaultDepth      = 4.0
	mbnkDefaultHeight     = 2.6
	mbnkDefaultSlits      = 3
	mbnkDefaultSeed       = int64(1)
	mbnkDefaultWallColor  = "#7c7d78"
	mbnkDefaultMetalColor = "#3a4046"

	mbnkAccentSandbag = "#9e8b66"
	mbnkAccentHazard  = "#c48a2b"
	mbnkAccentGlass   = "#2b3d4a"
	mbnkAccentSciFi   = "#33d6ff"
)

// MeshBunkerOptions configures BuildMeshBunker and WriteMeshBunkerGLB.
type MeshBunkerOptions struct {
	Style       string
	Width       float64
	Depth       float64
	Height      float64
	Slits       int
	WallColor   string
	MetalColor  string
	AccentColor string
	Seed        int64
}

// DefaultMeshBunkerOptions returns the default procedural bunker generator options.
func DefaultMeshBunkerOptions() MeshBunkerOptions {
	return MeshBunkerOptions{
		Style:       mbnkDefaultStyle,
		Width:       mbnkDefaultWidth,
		Depth:       mbnkDefaultDepth,
		Height:      mbnkDefaultHeight,
		Slits:       mbnkDefaultSlits,
		WallColor:   mbnkDefaultWallColor,
		MetalColor:  mbnkDefaultMetalColor,
		AccentColor: "",
		Seed:        mbnkDefaultSeed,
	}
}

// MeshBunkerReport summarizes a BuildMeshBunker or WriteMeshBunkerGLB run.
type MeshBunkerReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Slits       int        `json:"slits"`
	Seed        int64      `json:"seed"`
	WallColor   string     `json:"wallColor"`
	MetalColor  string     `json:"metalColor"`
	AccentColor string     `json:"accentColor"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mbnkNormalizedOpts struct {
	style          string
	width          float64
	depth          float64
	height         float64
	slits          int
	seed           int64
	wallColorHex   string
	wallColor      [3]float64
	metalColorHex  string
	metalColor     [3]float64
	accentColorHex string
	accentColor    [3]float64
}

func mbnkDefaultAccentForStyle(style string) string {
	switch style {
	case "shelter":
		return mbnkAccentHazard
	case "guardhouse":
		return mbnkAccentGlass
	case "scifi":
		return mbnkAccentSciFi
	default:
		return mbnkAccentSandbag
	}
}

func mbnkNormalizeOptions(opts MeshBunkerOptions) (mbnkNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbnkDefaultStyle
	}
	switch style {
	case "pillbox", "shelter", "guardhouse", "dugout", "scifi":
	default:
		return mbnkNormalizedOpts{}, fmt.Errorf("gen mesh bunker: unsupported style %q (want pillbox, shelter, guardhouse, dugout, or scifi)", opts.Style)
	}

	width := opts.Width
	if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
		return mbnkNormalizedOpts{}, fmt.Errorf("gen mesh bunker: width must be finite and > 0, got %v", opts.Width)
	}
	if width == 0 {
		width = mbnkDefaultWidth
	}

	depth := opts.Depth
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
		return mbnkNormalizedOpts{}, fmt.Errorf("gen mesh bunker: depth must be finite and > 0, got %v", opts.Depth)
	}
	if depth == 0 {
		depth = mbnkDefaultDepth
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return mbnkNormalizedOpts{}, fmt.Errorf("gen mesh bunker: height must be finite and > 0, got %v", opts.Height)
	}
	if height == 0 {
		height = mbnkDefaultHeight
	}

	slits := opts.Slits
	if slits == 0 {
		slits = mbnkDefaultSlits
	}
	if slits < 1 || slits > 5 {
		return mbnkNormalizedOpts{}, fmt.Errorf("gen mesh bunker: slits must be between 1 and 5, got %d", opts.Slits)
	}

	wallHex := strings.TrimSpace(opts.WallColor)
	if wallHex == "" {
		wallHex = mbnkDefaultWallColor
	}
	wallColor, wallCanon, err := mbnkParseHexColor(wallHex)
	if err != nil {
		return mbnkNormalizedOpts{}, diag.Usagef("-wall-color: %v", err)
	}

	metalHex := strings.TrimSpace(opts.MetalColor)
	if metalHex == "" {
		metalHex = mbnkDefaultMetalColor
	}
	metalColor, metalCanon, err := mbnkParseHexColor(metalHex)
	if err != nil {
		return mbnkNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = mbnkDefaultAccentForStyle(style)
	}
	accentColor, accentCanon, err := mbnkParseHexColor(accentHex)
	if err != nil {
		return mbnkNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mbnkNormalizedOpts{
		style:          style,
		width:          width,
		depth:          depth,
		height:         height,
		slits:          slits,
		seed:           opts.Seed,
		wallColorHex:   wallCanon,
		wallColor:      wallColor,
		metalColorHex:  metalCanon,
		metalColor:     metalColor,
		accentColorHex: accentCanon,
		accentColor:    accentColor,
	}, nil
}

// BuildMeshBunker builds a grounded multi-material procedural fortified bunker structure.
func BuildMeshBunker(opts MeshBunkerOptions) (*scenemodel.Built, MeshBunkerReport, error) {
	cfg, err := mbnkNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBunkerReport{}, err
	}

	rng := rand.New(rand.NewSource(cfg.seed*0x9e3779b9 + 17))
	wall := &mbnkBuilder{}
	metal := &mbnkBuilder{}
	accent := &mbnkBuilder{}

	switch cfg.style {
	case "pillbox":
		mbnkBuildPillbox(wall, metal, accent, cfg, rng)
	case "shelter":
		mbnkBuildShelter(wall, metal, accent, cfg, rng)
	case "guardhouse":
		mbnkBuildGuardhouse(wall, metal, accent, cfg, rng)
	case "dugout":
		mbnkBuildDugout(wall, metal, accent, cfg, rng)
	case "scifi":
		mbnkBuildSciFi(wall, metal, accent, cfg, rng)
	}

	if len(wall.pos) == 0 || len(metal.pos) == 0 || len(accent.pos) == 0 {
		return nil, MeshBunkerReport{}, fmt.Errorf("gen mesh bunker: style %q produced incomplete geometry", cfg.style)
	}

	// Ground strictly at Y = 0 and normalize height cleanly to cfg.height.
	bMin, bMax := mbnkCombinedBounds(wall, metal, accent)
	rawH := bMax[1] - bMin[1]
	if rawH <= 1e-9 {
		return nil, MeshBunkerReport{}, fmt.Errorf("gen mesh bunker: degenerate height for style %q", cfg.style)
	}
	shiftY := -bMin[1]
	scaleY := cfg.height / rawH
	wall.GroundAndScaleY(shiftY, scaleY)
	metal.GroundAndScaleY(shiftY, scaleY)
	accent.GroundAndScaleY(shiftY, scaleY)

	bMin, bMax = mbnkCombinedBounds(wall, metal, accent)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	wallMat, metalMat, accentMat := mbnkBuildMaterials(cfg)
	parts := []scenemodel.Part{
		{
			Mesh:       wall.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   wallMat,
		},
		{
			Mesh:       metal.ToMesh(),
			MeshID:     2,
			MaterialID: 2,
			Material:   metalMat,
		},
		{
			Mesh:       accent.ToMesh(),
			MeshID:     3,
			MaterialID: 3,
			Material:   accentMat,
		},
	}

	nodeName := "bunker_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshBunkerReport{}, fmt.Errorf("gen mesh bunker: attach node: %w", err)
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

	totalTris := 0
	for _, p := range parts {
		totalTris += len(p.Mesh.Indices) / 3
	}
	rep := MeshBunkerReport{
		Style:       cfg.style,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Slits:       cfg.slits,
		Seed:        cfg.seed,
		WallColor:   cfg.wallColorHex,
		MetalColor:  cfg.metalColorHex,
		AccentColor: cfg.accentColorHex,
		Vertices:    len(wall.pos) + len(metal.pos) + len(accent.pos),
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mbnkCleanVec3(bMin),
		BoundsMax:   mbnkCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBunkerGLB generates a bunker mesh and writes it atomically to outPath.
func WriteMeshBunkerGLB(outPath string, opts MeshBunkerOptions) (MeshBunkerReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBunkerReport{}, errors.New("gen mesh bunker: output path is required")
	}

	built, rep, err := BuildMeshBunker(opts)
	if err != nil {
		return MeshBunkerReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBunkerReport{}, fmt.Errorf("gen mesh bunker: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBunkerReport{}, fmt.Errorf("gen mesh bunker: mkdir: %w", err)
	}
	if err := mbnkWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBunkerReport{}, fmt.Errorf("gen mesh bunker: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mbnkBuildMaterials(cfg mbnkNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	wallMetallic := float32(0.04)
	wallRoughness := float32(0.88)
	if cfg.style == "scifi" {
		wallMetallic = 0.32
		wallRoughness = 0.48
	} else if cfg.style == "dugout" {
		wallMetallic = 0.02
		wallRoughness = 0.90
	}

	wallMat := scenemodel.Material{
		Name:        "bunker_wall",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.wallColor[0]),
			Y: float32(cfg.wallColor[1]),
			Z: float32(cfg.wallColor[2]),
			W: 1,
		},
		Metallic:  wallMetallic,
		Roughness: wallRoughness,
	}

	metalMat := scenemodel.Material{
		Name: "bunker_metal",
		BaseColor: math3d.Vec4{
			X: float32(cfg.metalColor[0]),
			Y: float32(cfg.metalColor[1]),
			Z: float32(cfg.metalColor[2]),
			W: 1,
		},
		Metallic:  0.82,
		Roughness: 0.36,
	}

	accentMetallic := float32(0.05)
	accentRoughness := float32(0.88)
	var accentEmissive math3d.Vec3
	switch cfg.style {
	case "shelter":
		accentMetallic = 0.12
		accentRoughness = 0.62
	case "guardhouse":
		accentMetallic = 0.18
		accentRoughness = 0.14
	case "dugout":
		accentMetallic = 0.0
		accentRoughness = 0.94
	case "scifi":
		accentMetallic = 0.0
		accentRoughness = 0.18
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 2.2),
			Y: float32(cfg.accentColor[1] * 2.2),
			Z: float32(cfg.accentColor[2] * 2.2),
		}
	}

	accentMat := scenemodel.Material{
		Name:        "bunker_accent",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.accentColor[0]),
			Y: float32(cfg.accentColor[1]),
			Z: float32(cfg.accentColor[2]),
			W: 1,
		},
		Metallic:  accentMetallic,
		Roughness: accentRoughness,
		Emissive:  accentEmissive,
	}

	return wallMat, metalMat, accentMat
}

// -----------------------------------------------------------------------------
// Style 1: pillbox (Octagonal reinforced-concrete WWII/modern gun emplacement)
// -----------------------------------------------------------------------------

func mbnkBuildPillbox(wall, metal, accent *mbnkBuilder, cfg mbnkNormalizedOpts, rng *rand.Rand) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	rx := w * 0.46
	rz := d * 0.46
	plinthH := h * 0.08
	wallTop := h * 0.72
	roofTop := h * 0.92
	wallThick := math.Min(w, d) * 0.11

	// Octagonal reinforced concrete foundation plinth and interior floor slab.
	mbnkAddOctagonPrism(wall, 0, 0, plinthH, rx*1.04, rz*1.04, rx*1.02, rz*1.02, true, true)

	// Build 8 octagonal wall faces around the perimeter.
	// Face index k spans angle k*pi/4 - pi/8 to k*pi/4 + pi/8 where face 0 is +Z (front) and face 4 is -Z (rear).
	slitFaces := mbnkSelectSlitFaces(cfg.slits)
	outerPts := mbnkOctagonPoints(rx, rz)
	innerPts := mbnkOctagonPoints(rx-wallThick, rz-wallThick)

	for k := 0; k < 8; k++ {
		next := (k + 1) % 8
		o0, o1 := outerPts[k], outerPts[next]
		i0, i1 := innerPts[k], innerPts[next]

		switch {
		case k == 4:
			// Rear face (-Z): recessed doorway opening with steel blast door set inside.
			doorWFrac := 0.56
			doorTopY := plinthH + (wallTop-plinthH)*0.82
			mbnkAddWallOpeningSegment(wall, o0, o1, i0, i1, plinthH, wallTop, plinthH, doorTopY, doorWFrac)
			mbnkAddDoorAssembly(metal, accent, o0, o1, i0, i1, plinthH, doorTopY, doorWFrac)

		case slitFaces[k]:
			// Firing embrasure face: recessed horizontal firing slit opening into hollow chamber.
			slitBotY := plinthH + (wallTop-plinthH)*0.50
			slitTopY := plinthH + (wallTop-plinthH)*0.74
			slitWFrac := 0.62
			mbnkAddWallOpeningSegment(wall, o0, o1, i0, i1, plinthH, wallTop, slitBotY, slitTopY, slitWFrac)
			mbnkAddEmbrasureTrim(metal, accent, o0, o1, i0, i1, slitBotY, slitTopY, slitWFrac)

		default:
			// Solid reinforced concrete wall facet with exterior pilaster rib.
			mbnkAddWallSegment(wall, o0, o1, i0, i1, plinthH, wallTop)
			mx, mz := (o0[0]+o1[0])*0.5, (o0[1]+o1[1])*0.5
			nx, nz := mbnkFaceOutward2D(o0, o1)
			ribW := mbnkDist2D(o0, o1) * 0.16
			ribD := wallThick * 0.22
			mbnkAddOrientedBox(wall, mx+nx*ribD*0.5, (plinthH+wallTop)*0.5, mz+nz*ribD*0.5, ribW, wallTop-plinthH, ribD, math.Atan2(nx, nz))
		}
	}

	// Thick overhanging sloped octagonal concrete blast roof.
	roofOverX := rx * 1.08
	roofOverZ := rz * 1.08
	mbnkAddOctagonPrism(wall, 0, wallTop, wallTop+(roofTop-wallTop)*0.38, roofOverX, roofOverZ, roofOverX*0.98, roofOverZ*0.98, true, false)
	mbnkAddOctagonPrism(wall, 0, wallTop+(roofTop-wallTop)*0.38, roofTop, roofOverX*0.98, roofOverZ*0.98, rx*0.72, rz*0.72, false, true)

	// Rooftop armored ventilation mushroom hatch (metal), offset subtly by seed.
	ventOffX := (rng.Float64() - 0.5) * rx * 0.18
	ventOffZ := (rng.Float64() - 0.5) * rz * 0.18
	ventR := math.Min(w, d) * 0.07
	metal.AddCylinder(ventOffX, roofTop, h*0.97, ventOffZ, ventR*0.65, ventR*0.65, 10, false, false)
	metal.AddCylinder(ventOffX, h*0.96, h, ventOffZ, ventR*1.25, ventR*0.9, 10, true, true)

	// Defensive sandbag collar along the front base apron (accent).
	bagCount := 5
	for i := 0; i < bagCount; i++ {
		ang := -math.Pi*0.32 + (math.Pi*0.64)*float64(i)/float64(bagCount-1)
		jitterR := 1.0 + (rng.Float64()-0.5)*0.03
		bx := math.Sin(ang) * rx * 1.08 * jitterR
		bz := math.Cos(ang) * rz * 1.08 * jitterR
		bagLen := w * 0.15
		bagH := plinthH * 1.15
		bagD := wallThick * 0.65
		mbnkAddSandbag(accent, bx, bagH*0.5, bz, bagLen, bagH, bagD, ang+(rng.Float64()-0.5)*0.12)
	}
}

// mbnkSelectSlitFaces maps 1..5 slits symmetrically across the front & side octagonal faces.
// Face 0 is +Z (front), 1 is +X/+Z, 7 is -X/+Z, 2 is +X, 6 is -X.
func mbnkSelectSlitFaces(slits int) map[int]bool {
	m := map[int]bool{}
	switch slits {
	case 1:
		m[0] = true
	case 2:
		m[1], m[7] = true, true
	case 3:
		m[0], m[1], m[7] = true, true, true
	case 4:
		m[1], m[2], m[6], m[7] = true, true, true, true
	default:
		m[0], m[1], m[2], m[6], m[7] = true, true, true, true, true
	}
	return m
}

// -----------------------------------------------------------------------------
// Style 2: shelter (Half-buried arched corrugated-steel/concrete Quonset bunker)
// -----------------------------------------------------------------------------

func mbnkBuildShelter(wall, metal, accent *mbnkBuilder, cfg mbnkNormalizedOpts, rng *rand.Rand) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	baseH := h * 0.08
	archBaseY := baseH
	archH := h * 0.74
	shellHalfW := w * 0.44
	shellDepth := d * 0.84
	shellThick := math.Min(w, d) * 0.07

	// Concrete foundation pad.
	wall.AddBox(0, baseH*0.5, 0, w*0.96, baseH, d*0.96)

	// Main concrete arched Quonset shell (hollow barrel vault).
	mbnkAddArchVault(wall, 0, archBaseY, 0, shellHalfW, archH, shellDepth, shellThick, 16)

	// Exterior corrugated steel arch ribs wrapping the concrete vault.
	ribCount := 7
	ribThick := shellDepth * 0.04
	for i := 0; i < ribCount; i++ {
		t := -0.46 + 0.92*float64(i)/float64(ribCount-1)
		rz := t * shellDepth
		mbnkAddArchVault(metal, 0, archBaseY, rz, shellHalfW+shellThick*0.24, archH+shellThick*0.24, ribThick, shellThick*0.28, 16)
	}

	// Concrete angled wing-walls flanking the front (+Z) portal entrance.
	wingZ0 := shellDepth * 0.5
	wingZ1 := d * 0.5
	wingH := h * 0.44
	wingThick := w * 0.07
	for _, side := range []float64{-1, 1} {
		wx := side * (shellHalfW - wingThick*0.4)
		wall.AddTaperedBox(wx, baseH, baseH+wingH, (wingZ0+wingZ1)*0.5, wingThick, wingZ1-wingZ0, wingThick*0.75, (wingZ1-wingZ0)*0.78)
		// Wing-wall coping trim (accent).
		accent.AddBox(wx, baseH+wingH+h*0.02, (wingZ0+wingZ1)*0.5, wingThick*1.12, h*0.04, (wingZ1-wingZ0)*0.84)
	}

	// Rear solid concrete bulkhead closing the vault (-Z).
	mbnkAddArchBulkhead(wall, 0, archBaseY, -shellDepth*0.46, shellHalfW-shellThick*0.5, archH-shellThick*0.5, shellThick, 16)
	// Rear steel reinforcement cross-braces.
	metal.AddBox(0, archBaseY+archH*0.35, -shellDepth*0.5-shellThick*0.15, shellHalfW*1.15, h*0.05, shellThick*0.3)

	// Front portal wall recessed inside the arch with heavy steel blast door.
	portalZ := shellDepth * 0.40
	mbnkAddArchBulkhead(wall, 0, archBaseY, portalZ, shellHalfW-shellThick*0.5, archH-shellThick*0.5, shellThick*0.9, 16)

	// Heavy recessed steel blast door on front face.
	doorW := w * 0.30
	doorH := archH * 0.72
	doorZ := portalZ + shellThick*0.55
	frameT := doorW * 0.11
	// Steel door frame.
	metal.AddBox(-doorW*0.5-frameT*0.5, archBaseY+doorH*0.5, doorZ, frameT, doorH+frameT, shellThick*0.55)
	metal.AddBox(doorW*0.5+frameT*0.5, archBaseY+doorH*0.5, doorZ, frameT, doorH+frameT, shellThick*0.55)
	metal.AddBox(0, archBaseY+doorH+frameT*0.5, doorZ, doorW+frameT*2, frameT, shellThick*0.55)
	// Steel blast door slab + horizontal reinforcement bars + locking wheel.
	metal.AddBox(0, archBaseY+doorH*0.5, doorZ-shellThick*0.08, doorW, doorH, shellThick*0.35)
	metal.AddBox(0, archBaseY+doorH*0.25, doorZ+shellThick*0.14, doorW*0.9, doorH*0.06, shellThick*0.14)
	metal.AddBox(0, archBaseY+doorH*0.75, doorZ+shellThick*0.14, doorW*0.9, doorH*0.06, shellThick*0.14)
	// Locking wheel hub & spokes.
	wheelX := doorW * 0.22
	wheelY := archBaseY + doorH*0.50
	wheelZ := doorZ + shellThick*0.24
	metal.addHorizontalCylinder(wheelX, wheelY, wheelZ, shellThick*0.18, doorW*0.13, 'z', 10, true)
	// Hazard threshold stripe below door (accent).
	accent.AddBox(0, archBaseY+h*0.02, doorZ+shellThick*0.28, doorW+frameT*2.2, h*0.04, shellThick*0.42)

	// Rooftop air-intake vent pipe with gooseneck hood (metal + accent cap).
	ventX := (rng.Float64()-0.5)*w*0.14 + w*0.08
	ventZ := -shellDepth * 0.14
	ventBaseY := archBaseY + archH - shellThick*0.2
	ventTopY := h * 0.96
	ventR := math.Min(w, d) * 0.042
	metal.AddCylinder(ventX, ventBaseY, ventTopY, ventZ, ventR, ventR, 10, false, true)
	metal.addHorizontalCylinder(ventX, ventTopY-ventR*0.6, ventZ+ventR*1.4, ventR*2.8, ventR*0.92, 'z', 10, true)
	accent.AddCylinder(ventX, ventTopY-ventR*0.2, h, ventZ, ventR*1.38, ventR*1.1, 10, true, true)
}

// -----------------------------------------------------------------------------
// Style 3: guardhouse (Compact military checkpoint sentry booth)
// -----------------------------------------------------------------------------

func mbnkBuildGuardhouse(wall, metal, accent *mbnkBuilder, cfg mbnkNormalizedOpts, rng *rand.Rand) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	// Keep guardhouse proportions crisp within requested footprint.
	bodyW := w * 0.78
	bodyD := d * 0.78
	baseH := h * 0.10
	kneeH := h * 0.44
	winTopH := h * 0.78
	roofBotH := h * 0.84
	roofTopH := h * 0.94
	wallT := math.Min(bodyW, bodyD) * 0.10
	pillarW := wallT * 1.45

	// Raised concrete floor threshold with front entry step.
	wall.AddBox(0, baseH*0.5, 0, bodyW*1.08, baseH, bodyD*1.08)
	wall.AddBox(0, baseH*0.28, -bodyD*0.54-d*0.07, bodyW*0.48, baseH*0.56, d*0.14)
	// Hazard safety bumper strip around front threshold (accent).
	accent.AddBox(0, baseH*0.52, bodyD*0.54+wallT*0.12, bodyW*1.06, baseH*0.32, wallT*0.24)

	// Lower concrete knee-walls on front (+Z), left (-X), right (+X).
	kneeMidY := baseH + (kneeH-baseH)*0.5
	kneeSpan := kneeH - baseH
	wall.AddBox(0, kneeMidY, bodyD*0.5-wallT*0.5, bodyW, kneeSpan, wallT)
	wall.AddBox(-bodyW*0.5+wallT*0.5, kneeMidY, 0, wallT, kneeSpan, bodyD-wallT*2)
	wall.AddBox(bodyW*0.5-wallT*0.5, kneeMidY, 0, wallT, kneeSpan, bodyD-wallT*2)

	// Solid rear wall (-Z) with recessed steel sentry door.
	doorW := bodyW * 0.42
	doorH := (roofBotH - baseH) * 0.84
	sideW := (bodyW - doorW) * 0.5
	wallMidY := baseH + (roofBotH-baseH)*0.5
	wallSpan := roofBotH - baseH
	wall.AddBox(-bodyW*0.5+sideW*0.5, wallMidY, -bodyD*0.5+wallT*0.5, sideW, wallSpan, wallT)
	wall.AddBox(bodyW*0.5-sideW*0.5, wallMidY, -bodyD*0.5+wallT*0.5, sideW, wallSpan, wallT)
	lintelH := roofBotH - (baseH + doorH)
	if lintelH > 1e-4 {
		wall.AddBox(0, baseH+doorH+lintelH*0.5, -bodyD*0.5+wallT*0.5, doorW, lintelH, wallT)
	}
	// Recessed steel door & handle.
	metal.AddBox(0, baseH+doorH*0.5, -bodyD*0.5+wallT*0.55, doorW*0.94, doorH*0.96, wallT*0.42)
	metal.AddBox(doorW*0.32, baseH+doorH*0.48, -bodyD*0.5+wallT*0.22, doorW*0.08, doorH*0.12, wallT*0.25)

	// 4 reinforced corner pillars + upper fascia lintels above the 3-sided windows.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (bodyW*0.5 - pillarW*0.5)
			pz := sz * (bodyD*0.5 - pillarW*0.5)
			wall.AddBox(px, wallMidY, pz, pillarW, wallSpan, pillarW)
			// Steel corner bumper guard.
			metal.AddBox(px+sx*pillarW*0.46, baseH+kneeSpan*0.5, pz+sz*pillarW*0.46, pillarW*0.2, kneeSpan*0.9, pillarW*0.2)
		}
	}
	headerMidY := winTopH + (roofBotH-winTopH)*0.5
	headerH := roofBotH - winTopH
	wall.AddBox(0, headerMidY, bodyD*0.5-wallT*0.5, bodyW, headerH, wallT)
	wall.AddBox(-bodyW*0.5+wallT*0.5, headerMidY, 0, wallT, headerH, bodyD-wallT*2)
	wall.AddBox(bodyW*0.5-wallT*0.5, headerMidY, 0, wallT, headerH, bodyD-wallT*2)

	// 3-sided recessed observation windows (front, left, right): steel frames + armored sills + dark glass panes.
	winH := winTopH - kneeH
	winMidY := kneeH + winH*0.5
	frontWinW := bodyW - pillarW*2
	sideWinD := bodyD - pillarW*2
	frameT := wallT * 0.24

	// Front window (+Z).
	accent.AddBox(0, winMidY, bodyD*0.5-wallT*0.55, frontWinW, winH, wallT*0.18)
	metal.AddBox(0, kneeH+frameT*0.5, bodyD*0.5+wallT*0.12, frontWinW+frameT*2, frameT*1.2, wallT*1.1)
	metal.AddBox(0, winTopH-frameT*0.5, bodyD*0.5-wallT*0.35, frontWinW, frameT, wallT*0.45)
	metal.AddBox(0, winMidY, bodyD*0.5-wallT*0.35, frameT, winH, wallT*0.45)

	// Left (-X) & Right (+X) windows.
	for _, side := range []float64{-1, 1} {
		wx := side * (bodyW*0.5 - wallT*0.55)
		accent.AddBox(wx, winMidY, 0, wallT*0.18, winH, sideWinD)
		metal.AddBox(side*(bodyW*0.5+wallT*0.12), kneeH+frameT*0.5, 0, wallT*1.1, frameT*1.2, sideWinD+frameT*2)
		metal.AddBox(side*(bodyW*0.5-wallT*0.35), winTopH-frameT*0.5, 0, wallT*0.45, frameT, sideWinD)
	}

	// Overhanging roof canopy (sloped concrete fascia + metal roof deck).
	wall.AddTaperedBox(0, roofBotH, roofTopH, 0, w, d, w*0.92, d*0.92)
	metal.AddBox(0, roofTopH+h*0.015, 0, w*0.88, h*0.03, d*0.88)

	// Rooftop beacon light & comms mast (seed-varied corner offset).
	mastX := (0.28 + (rng.Float64()-0.5)*0.08) * w
	mastZ := (0.24 + (rng.Float64()-0.5)*0.08) * d
	metal.AddCylinder(mastX, roofTopH, h, mastZ, w*0.016, w*0.012, 8, false, true)
	accent.AddCylinder(-mastX*0.7, roofTopH+h*0.02, roofTopH+h*0.06, mastZ*0.6, w*0.035, w*0.03, 10, true, true)
}

// -----------------------------------------------------------------------------
// Style 4: dugout (Sandbag-and-timber fortified trench command dugout)
// -----------------------------------------------------------------------------

func mbnkBuildDugout(wall, metal, accent *mbnkBuilder, cfg mbnkNormalizedOpts, rng *rand.Rand) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	floorH := h * 0.06
	postTopY := h * 0.72
	beamTopY := h * 0.84
	postR := math.Min(w, d) * 0.045
	innerW := w * 0.76
	innerD := d * 0.78

	// Trench plank floor base (wall).
	wall.AddBox(0, floorH*0.5, 0, w*0.94, floorH, d*0.94)

	// Vertical timber wall posts along left (-X), right (+X), and front (+Z), leaving rear (-Z) open for trench entry.
	sidePosts := 4
	for i := 0; i < sidePosts; i++ {
		z := -innerD*0.46 + innerD*0.92*float64(i)/float64(sidePosts-1)
		for _, sx := range []float64{-1, 1} {
			px := sx * innerW * 0.5
			wall.AddCylinder(px, floorH, postTopY, z, postR, postR*0.94, 8, false, true)
			// Iron tie-strap collar at top of each timber post (metal).
			metal.AddCylinder(px, postTopY-h*0.06, postTopY-h*0.01, z, postR*1.12, postR*1.12, 8, true, true)
		}
	}

	// Horizontal timber retaining logs along left, right, and lower front wall.
	logCount := 5
	logH := (postTopY - floorH) / float64(logCount)
	for i := 0; i < logCount; i++ {
		ly := floorH + logH*(float64(i)+0.5)
		wall.AddBox(-innerW*0.5-postR*0.7, ly, 0, postR*1.2, logH*0.86, innerD)
		wall.AddBox(innerW*0.5+postR*0.7, ly, 0, postR*1.2, logH*0.86, innerD)
		// Front retaining logs stop below observation/firing slit opening.
		if i < 3 {
			wall.AddBox(0, ly, innerD*0.5+postR*0.5, innerW+postR*2, logH*0.86, postR*1.2)
		}
	}

	// Front steel firing-ledge rail and iron roof brace brackets (metal).
	metal.AddBox(0, floorH+logH*3.05, innerD*0.5+postR*0.5, innerW*0.92, h*0.025, postR*1.5)

	// Heavy timber roof beams spanning left-to-right across the dugout (wall).
	beamCount := 6
	beamH := beamTopY - postTopY
	beamD := (innerD * 1.12) / float64(beamCount) * 0.72
	for i := 0; i < beamCount; i++ {
		bz := -innerD*0.50 + innerD*1.00*float64(i)/float64(beamCount-1)
		wall.AddBox(0, postTopY+beamH*0.5, bz, w*0.96, beamH, beamD)
	}

	// Corrugated steel roof sheeting & iron tie-straps over timber beams (metal).
	metal.AddBox(0, beamTopY+h*0.018, 0, w*0.92, h*0.036, innerD*1.06)
	for _, sx := range []float64{-0.36, 0.36} {
		metal.AddBox(sx*w, beamTopY+h*0.04, 0, w*0.04, h*0.015, innerD*1.08)
	}

	// Layered sandbag parapet crest along roof perimeter & front/side revetments (accent).
	bagH := (h - (beamTopY + h*0.036)) * 0.52
	if bagH < h*0.05 {
		bagH = h * 0.05
	}
	bagD := math.Min(w, d) * 0.11

	// Two staggered courses of sandbags along front roof crest (+Z) and side roof edges.
	for course := 0; course < 2; course++ {
		cy := beamTopY + h*0.036 + bagH*(float64(course)+0.5)
		frontBags := 6 - course
		bagLen := (w * 0.90) / float64(frontBags)
		for i := 0; i < frontBags; i++ {
			bx := -w*0.45 + bagLen*(float64(i)+0.5) + (rng.Float64()-0.5)*bagLen*0.06
			bz := innerD*0.46 + (rng.Float64()-0.5)*bagD*0.14
			yaw := (rng.Float64() - 0.5) * 0.10
			mbnkAddSandbag(accent, bx, cy, bz, bagLen*0.94, bagH*0.94, bagD, yaw)
		}

		// Left and right parapet courses.
		sideBags := 5 - course
		sideLen := (innerD * 0.86) / float64(sideBags)
		for i := 0; i < sideBags; i++ {
			bz := -innerD*0.43 + sideLen*(float64(i)+0.5)
			for _, sx := range []float64{-1, 1} {
				bx := sx * (w*0.43 + (rng.Float64()-0.5)*bagD*0.12)
				yaw := math.Pi*0.5 + (rng.Float64()-0.5)*0.10
				mbnkAddSandbag(accent, bx, cy, bz, sideLen*0.94, bagH*0.94, bagD, yaw)
			}
		}
	}

	// Exterior sandbag revetment stacks flanking the front base wall (accent).
	for course := 0; course < 2; course++ {
		cy := floorH + bagH*(float64(course)+0.5)
		for i := 0; i < 4; i++ {
			bx := -w*0.36 + (w*0.72)*float64(i)/3.0
			bz := d*0.46 + (rng.Float64()-0.5)*bagD*0.10
			mbnkAddSandbag(accent, bx, cy, bz, w*0.20, bagH*0.95, bagD*1.05, (rng.Float64()-0.5)*0.08)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 5: scifi (Chamfered armored planetary outpost bunker)
// -----------------------------------------------------------------------------

func mbnkBuildSciFi(wall, metal, accent *mbnkBuilder, cfg mbnkNormalizedOpts, rng *rand.Rand) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	baseH := h * 0.08
	wallTop := h * 0.68
	roofTop := h * 0.80
	rx := w * 0.48
	rz := d * 0.48
	topScale := 0.84
	wallThick := math.Min(w, d) * 0.10

	// Chamfered armored foundation deck (wall) with steel docking skirt (metal).
	mbnkAddOctagonPrism(wall, 0, 0, baseH, rx*1.02, rz*1.02, rx, rz, true, true)
	mbnkAddOctagonPrism(metal, 0, baseH*0.15, baseH*0.55, rx*1.04, rz*1.04, rx*1.03, rz*1.03, false, false)

	// Sloped ballistic armor walls (inward-leaning chamfered hull) with recessed firing slits & rear blast hatch.
	slitFaces := mbnkSelectSlitFaces(cfg.slits)
	outerBot := mbnkOctagonPoints(rx, rz)
	outerTop := mbnkOctagonPoints(rx*topScale, rz*topScale)
	innerBot := mbnkOctagonPoints(rx-wallThick, rz-wallThick)
	innerTop := mbnkOctagonPoints(rx*topScale-wallThick*0.85, rz*topScale-wallThick*0.85)

	for k := 0; k < 8; k++ {
		next := (k + 1) % 8
		ob0, ob1 := outerBot[k], outerBot[next]
		ot0, ot1 := outerTop[k], outerTop[next]
		ib0, ib1 := innerBot[k], innerBot[next]
		it0, it1 := innerTop[k], innerTop[next]

		switch {
		case k == 4:
			// Rear (-Z) recessed armored blast hatch with flanking emissive status bars.
			mbnkAddSlopedWallSegment(wall, ob0, ob1, ot0, ot1, ib0, ib1, it0, it1, baseH, wallTop)
			mx := (ob0[0] + ob1[0] + ot0[0] + ot1[0]) * 0.25
			mz := (ob0[1] + ob1[1] + ot0[1] + ot1[1]) * 0.25
			hatchW := mbnkDist2D(ob0, ob1) * 0.56
			hatchH := (wallTop - baseH) * 0.78
			// Heavy steel blast hatch protruding slightly into armored recess.
			metal.AddBox(mx, baseH+hatchH*0.5, mz-wallThick*0.18, hatchW, hatchH, wallThick*0.52)
			metal.AddBox(mx, baseH+hatchH*0.5, mz-wallThick*0.44, hatchW*0.78, hatchH*0.12, wallThick*0.16)
			// Vertical emissive status bars flanking the blast hatch (accent).
			for _, side := range []float64{-1, 1} {
				accent.AddBox(mx+side*(hatchW*0.56), baseH+hatchH*0.5, mz-wallThick*0.22, hatchW*0.07, hatchH*0.76, wallThick*0.20)
			}

		case slitFaces[k]:
			// Sloped armored wall with recessed metallic firing viewport & emissive trim above.
			mbnkAddSlopedWallSegment(wall, ob0, ob1, ot0, ot1, ib0, ib1, it0, it1, baseH, wallTop)
			midT := 0.62
			p0 := mbnkLerp2D(ob0, ot0, midT)
			p1 := mbnkLerp2D(ob1, ot1, midT)
			nx, nz := mbnkFaceOutward2D(p0, p1)
			mx, mz := (p0[0]+p1[0])*0.5, (p0[1]+p1[1])*0.5
			segW := mbnkDist2D(p0, p1) * 0.66
			slitH := (wallTop - baseH) * 0.20
			slitY := baseH + (wallTop-baseH)*midT
			yaw := math.Atan2(nx, nz)
			// Armored visor frame (metal).
			mbnkAddOrientedBox(metal, mx+nx*wallThick*0.14, slitY, mz+nz*wallThick*0.14, segW, slitH, wallThick*0.36, yaw)
			// Emissive status strip above the viewport (accent).
			mbnkAddOrientedBox(accent, mx+nx*wallThick*0.24, slitY+slitH*0.64, mz+nz*wallThick*0.24, segW*0.86, slitH*0.22, wallThick*0.16, yaw)

		default:
			// Solid sloped ballistic armor panel with metallic armor rib.
			mbnkAddSlopedWallSegment(wall, ob0, ob1, ot0, ot1, ib0, ib1, it0, it1, baseH, wallTop)
			p0 := mbnkLerp2D(ob0, ot0, 0.5)
			p1 := mbnkLerp2D(ob1, ot1, 0.5)
			nx, nz := mbnkFaceOutward2D(p0, p1)
			mx, mz := (p0[0]+p1[0])*0.5, (p0[1]+p1[1])*0.5
			yaw := math.Atan2(nx, nz)
			mbnkAddOrientedBox(metal, mx+nx*wallThick*0.10, (baseH+wallTop)*0.5, mz+nz*wallThick*0.10, mbnkDist2D(p0, p1)*0.18, (wallTop-baseH)*0.76, wallThick*0.26, yaw)
		}
	}

	// Chamfered armored roof deck & emissive perimeter status strip.
	mbnkAddOctagonPrism(wall, 0, wallTop, roofTop, rx*topScale*1.02, rz*topScale*1.02, rx*topScale*0.86, rz*topScale*0.86, true, true)
	mbnkAddOctagonPrism(accent, 0, wallTop+h*0.012, wallTop+h*0.036, rx*topScale*1.035, rz*topScale*1.035, rx*topScale*1.025, rz*topScale*1.025, false, false)

	// Rooftop radiator heat-sink louver bank (metal).
	metal.AddBox(-rx*0.22, roofTop+h*0.035, -rz*0.14, rx*0.34, h*0.07, rz*0.30)

	// Rooftop articulated parabolic comms dish (metal + emissive receiver tip).
	dishX := rx * 0.24
	dishZ := rz * 0.08
	mastTopY := h * 0.90
	metal.AddCylinder(dishX, roofTop, mastTopY, dishZ, rx*0.04, rx*0.03, 10, false, true)
	dishYaw := 0.35 + (rng.Float64()-0.5)*0.6
	dishR := math.Min(w, d) * 0.11
	mbnkAddCommsDish(metal, accent, dishX, mastTopY+dishR*0.15, dishZ, dishR, dishYaw, 0.42)
}

// -----------------------------------------------------------------------------
// Geometry Helpers (outward normals, clean UVs, deterministic)
// -----------------------------------------------------------------------------

type mbnkBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mbnkBuilder) AddVert(p, n [3]float64, u, v float64) uint32 {
	un := mbnkVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(un[0]), Y: float32(un[1]), Z: float32(un[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mbnkBuilder) AddTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mbnkBuilder) addTriFace(p0, p1, p2 [3]float64) {
	e1 := mbnkVecSub(p1, p0)
	e2 := mbnkVecSub(p2, p0)
	n := mbnkVecCross(e1, e2)
	if mbnkVecLen(n) < 1e-12 {
		return
	}
	uLen := mbnkVecLen(e1)
	vLen := mbnkVecLen(e2)
	i0 := b.AddVert(p0, n, 0, 0)
	i1 := b.AddVert(p1, n, uLen, 0)
	i2 := b.AddVert(p2, n, uLen*0.5, vLen)
	b.AddTri(i0, i1, i2)
}

func (b *mbnkBuilder) AddQuad(p0, p1, p2, p3 [3]float64) {
	e1 := mbnkVecSub(p1, p0)
	e2 := mbnkVecSub(p3, p0)
	n := mbnkVecCross(e1, e2)
	if mbnkVecLen(n) < 1e-12 {
		return
	}
	uLen := mbnkVecLen(e1)
	vLen := mbnkVecLen(e2)
	i0 := b.AddVert(p0, n, 0, 0)
	i1 := b.AddVert(p1, n, uLen, 0)
	i2 := b.AddVert(p2, n, uLen, vLen)
	i3 := b.AddVert(p3, n, 0, vLen)
	b.AddTri(i0, i1, i2)
	b.AddTri(i0, i2, i3)
}

func (b *mbnkBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddTaperedBox(cx, cy-sy*0.5, cy+sy*0.5, cz, sx, sz, sx, sz)
}

func (b *mbnkBuilder) AddTaperedBox(cx, y0, y1, cz, sx0, sz0, sx1, sz1 float64) {
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5

	b0 := [3]float64{cx - hx0, y0, cz + hz0} // front-left bottom
	b1 := [3]float64{cx + hx0, y0, cz + hz0} // front-right bottom
	b2 := [3]float64{cx + hx0, y0, cz - hz0} // back-right bottom
	b3 := [3]float64{cx - hx0, y0, cz - hz0} // back-left bottom

	t0 := [3]float64{cx - hx1, y1, cz + hz1}
	t1 := [3]float64{cx + hx1, y1, cz + hz1}
	t2 := [3]float64{cx + hx1, y1, cz - hz1}
	t3 := [3]float64{cx - hx1, y1, cz - hz1}

	b.AddQuad(b0, b1, t1, t0) // +Z front
	b.AddQuad(b1, b2, t2, t1) // +X right
	b.AddQuad(b2, b3, t3, t2) // -Z back
	b.AddQuad(b3, b0, t0, t3) // -X left
	b.AddQuad(t0, t1, t2, t3) // +Y top
	b.AddQuad(b3, b2, b1, b0) // -Y bottom
}

func (b *mbnkBuilder) AddCylinder(cx, y0, y1, cz, r0, r1 float64, segs int, capBottom, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := r0 - r1
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + c0*r0, y0, cz + s0*r0}
		p10 := [3]float64{cx + c1*r0, y0, cz + s1*r0}
		p11 := [3]float64{cx + c1*r1, y1, cz + s1*r1}
		p01 := [3]float64{cx + c0*r1, y1, cz + s0*r1}

		n0 := [3]float64{c0 * dy, dr, s0 * dy}
		n1 := [3]float64{c1 * dy, dr, s1 * dy}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Outward winding around +Y axis: (p00, p01, p11, p10) has outward normal (c, 0, s).
		v00 := b.AddVert(p00, n0, u0, 0)
		v01 := b.AddVert(p01, n0, u0, 1)
		v11 := b.AddVert(p11, n1, u1, 1)
		v10 := b.AddVert(p10, n1, u1, 0)
		b.AddTri(v00, v01, v11)
		b.AddTri(v00, v11, v10)
	}
	if capTop && r1 > 1e-9 {
		center := b.AddVert([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + c*r1, y1, cz + s*r1}, [3]float64{0, 1, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(center, ring[(i+1)%segs], ring[i])
		}
	}
	if capBottom && r0 > 1e-9 {
		center := b.AddVert([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, 0.5, 0.5)
		ring := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			a := 2 * math.Pi * float64(i) / float64(segs)
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + c*r0, y0, cz + s*r0}, [3]float64{0, -1, 0}, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%segs])
		}
	}
}

func (b *mbnkBuilder) addHorizontalCylinder(cx, cy, cz, length, r float64, axis byte, segs int, caps bool) {
	if segs < 3 {
		segs = 3
	}
	half := length * 0.5
	pointAt := func(axial, ca, sa float64) ([3]float64, [3]float64) {
		switch axis {
		case 'x':
			return [3]float64{cx + axial, cy + ca*r, cz + sa*r}, [3]float64{0, ca, sa}
		default: // 'z'
			return [3]float64{cx + ca*r, cy + sa*r, cz + axial}, [3]float64{ca, sa, 0}
		}
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		p00, n0 := pointAt(-half, math.Cos(a0), math.Sin(a0))
		p01, _ := pointAt(half, math.Cos(a0), math.Sin(a0))
		p10, n1 := pointAt(-half, math.Cos(a1), math.Sin(a1))
		p11, _ := pointAt(half, math.Cos(a1), math.Sin(a1))
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		v00 := b.AddVert(p00, n0, u0, 0)
		v10 := b.AddVert(p10, n1, u1, 0)
		v11 := b.AddVert(p11, n1, u1, 1)
		v01 := b.AddVert(p01, n0, u0, 1)
		if axis == 'x' {
			b.AddTri(v00, v10, v11)
			b.AddTri(v00, v11, v01)
		} else {
			b.AddTri(v00, v11, v01)
			b.AddTri(v00, v10, v11)
		}
	}
	if caps {
		for _, sign := range []float64{-1, 1} {
			axial := sign * half
			var nCap [3]float64
			if axis == 'x' {
				nCap = [3]float64{sign, 0, 0}
			} else {
				nCap = [3]float64{0, 0, sign}
			}
			cPos, _ := pointAt(axial, 0, 0)
			center := b.AddVert(cPos, nCap, 0.5, 0.5)
			ring := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				a := 2 * math.Pi * float64(i) / float64(segs)
				p, _ := pointAt(axial, math.Cos(a), math.Sin(a))
				ring[i] = b.AddVert(p, nCap, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
			}
			for i := 0; i < segs; i++ {
				if (axis == 'x' && sign > 0) || (axis == 'z' && sign > 0) {
					b.AddTri(center, ring[i], ring[(i+1)%segs])
				} else {
					b.AddTri(center, ring[(i+1)%segs], ring[i])
				}
			}
		}
	}
}

func (b *mbnkBuilder) GroundAndScaleY(shiftY, scaleY float64) {
	for i := range b.pos {
		y := (float64(b.pos[i].Y) + shiftY) * scaleY
		if math.Abs(y) < 1e-6 {
			y = 0
		}
		b.pos[i].Y = float32(y)
	}
	// Adjust normal Y component for non-uniform Y scaling and re-normalize.
	if math.Abs(scaleY-1.0) > 1e-6 && scaleY > 1e-9 {
		invScaleY := 1.0 / scaleY
		for i := range b.nrm {
			n := mbnkVecNorm([3]float64{
				float64(b.nrm[i].X),
				float64(b.nrm[i].Y) * invScaleY,
				float64(b.nrm[i].Z),
			})
			b.nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		}
	}
}

func (b *mbnkBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.nrm, b.idx),
	})
}

// -----------------------------------------------------------------------------
// Architectural & Fortification Component Builders
// -----------------------------------------------------------------------------

// mbnkOctagonPoints returns 8 CCW vertices (when viewed from +Y looking down, so face k->k+1 has outward normal)
// where face 0 spans across +Z (front) and face 4 spans across -Z (rear).
func mbnkOctagonPoints(rx, rz float64) [8][2]float64 {
	var pts [8][2]float64
	for k := 0; k < 8; k++ {
		// Angle measured from +Z toward +X so k=0..1 is centered on +Z.
		ang := float64(k)*math.Pi/4.0 - math.Pi/8.0
		pts[k] = [2]float64{math.Sin(ang) * rx, math.Cos(ang) * rz}
	}
	return pts
}

func mbnkAddOctagonPrism(b *mbnkBuilder, cx, y0, y1, rx0, rz0, rx1, rz1 float64, capBottom, capTop bool) {
	bot := mbnkOctagonPoints(rx0, rz0)
	top := mbnkOctagonPoints(rx1, rz1)
	for k := 0; k < 8; k++ {
		n := (k + 1) % 8
		p0 := [3]float64{cx + bot[k][0], y0, bot[k][1]}
		p1 := [3]float64{cx + bot[n][0], y0, bot[n][1]}
		p2 := [3]float64{cx + top[n][0], y1, top[n][1]}
		p3 := [3]float64{cx + top[k][0], y1, top[k][1]}
		b.AddQuad(p0, p1, p2, p3)
	}
	if capTop {
		center := b.AddVert([3]float64{cx, y1, 0}, [3]float64{0, 1, 0}, 0.5, 0.5)
		ring := make([]uint32, 8)
		for k := 0; k < 8; k++ {
			ring[k] = b.AddVert([3]float64{cx + top[k][0], y1, top[k][1]}, [3]float64{0, 1, 0}, 0.5+top[k][0]/(2*rx1+1e-9), 0.5+top[k][1]/(2*rz1+1e-9))
		}
		for k := 0; k < 8; k++ {
			b.AddTri(center, ring[k], ring[(k+1)%8])
		}
	}
	if capBottom {
		center := b.AddVert([3]float64{cx, y0, 0}, [3]float64{0, -1, 0}, 0.5, 0.5)
		ring := make([]uint32, 8)
		for k := 0; k < 8; k++ {
			ring[k] = b.AddVert([3]float64{cx + bot[k][0], y0, bot[k][1]}, [3]float64{0, -1, 0}, 0.5+bot[k][0]/(2*rx0+1e-9), 0.5+bot[k][1]/(2*rz0+1e-9))
		}
		for k := 0; k < 8; k++ {
			b.AddTri(center, ring[(k+1)%8], ring[k])
		}
	}
}

func mbnkAddWallSegment(b *mbnkBuilder, o0, o1, i0, i1 [2]float64, y0, y1 float64) {
	ob0, ob1 := [3]float64{o0[0], y0, o0[1]}, [3]float64{o1[0], y0, o1[1]}
	ot0, ot1 := [3]float64{o0[0], y1, o0[1]}, [3]float64{o1[0], y1, o1[1]}
	ib0, ib1 := [3]float64{i0[0], y0, i0[1]}, [3]float64{i1[0], y0, i1[1]}
	it0, it1 := [3]float64{i0[0], y1, i0[1]}, [3]float64{i1[0], y1, i1[1]}

	b.AddQuad(ob0, ob1, ot1, ot0) // outer
	b.AddQuad(ib1, ib0, it0, it1) // inner
	b.AddQuad(ot0, ot1, it1, it0) // top
	b.AddQuad(ib0, ib1, ob1, ob0) // bottom
}

func mbnkAddSlopedWallSegment(b *mbnkBuilder, ob0, ob1, ot0, ot1, ib0, ib1, it0, it1 [2]float64, y0, y1 float64) {
	pOB0, pOB1 := [3]float64{ob0[0], y0, ob0[1]}, [3]float64{ob1[0], y0, ob1[1]}
	pOT0, pOT1 := [3]float64{ot0[0], y1, ot0[1]}, [3]float64{ot1[0], y1, ot1[1]}
	pIB0, pIB1 := [3]float64{ib0[0], y0, ib0[1]}, [3]float64{ib1[0], y0, ib1[1]}
	pIT0, pIT1 := [3]float64{it0[0], y1, it0[1]}, [3]float64{it1[0], y1, it1[1]}

	b.AddQuad(pOB0, pOB1, pOT1, pOT0) // outer sloped armor
	b.AddQuad(pIB1, pIB0, pIT0, pIT1) // inner chamber wall
	b.AddQuad(pOT0, pOT1, pIT1, pIT0) // top rim
	b.AddQuad(pIB0, pIB1, pOB1, pOB0) // bottom rim
}

// mbnkAddWallOpeningSegment builds a thick wall segment with a rectangular through-opening (doorway or firing slit)
// and recessed cheek/sill/lintel reveals connecting outer and inner walls.
func mbnkAddWallOpeningSegment(b *mbnkBuilder, o0, o1, i0, i1 [2]float64, y0, y1, openY0, openY1, openFrac float64) {
	t0 := (1.0 - openFrac) * 0.5
	t1 := 1.0 - t0

	oA := mbnkLerp2D(o0, o1, t0)
	oB := mbnkLerp2D(o0, o1, t1)
	iA := mbnkLerp2D(i0, i1, t0)
	iB := mbnkLerp2D(i0, i1, t1)

	// Left and right solid piers spanning full height y0..y1.
	mbnkAddWallSegment(b, o0, oA, i0, iA, y0, y1)
	mbnkAddWallSegment(b, oB, o1, iB, i1, y0, y1)

	// Sill below opening.
	if openY0 > y0+1e-5 {
		mbnkAddWallSegment(b, oA, oB, iA, iB, y0, openY0)
	}
	// Lintel above opening.
	if y1 > openY1+1e-5 {
		mbnkAddWallSegment(b, oA, oB, iA, iB, openY1, y1)
	}

	// Left & right recessed reveal cheeks facing into the opening.
	b.AddQuad(
		[3]float64{oA[0], openY0, oA[1]},
		[3]float64{iA[0], openY0, iA[1]},
		[3]float64{iA[0], openY1, iA[1]},
		[3]float64{oA[0], openY1, oA[1]},
	)
	b.AddQuad(
		[3]float64{iB[0], openY0, iB[1]},
		[3]float64{oB[0], openY0, oB[1]},
		[3]float64{oB[0], openY1, oB[1]},
		[3]float64{iB[0], openY1, iB[1]},
	)
}

func mbnkAddEmbrasureTrim(metal, accent *mbnkBuilder, o0, o1, i0, i1 [2]float64, slitY0, slitY1, slitFrac float64) {
	t0 := (1.0 - slitFrac) * 0.5
	t1 := 1.0 - t0
	oA := mbnkLerp2D(o0, o1, t0)
	oB := mbnkLerp2D(o0, o1, t1)
	iA := mbnkLerp2D(i0, i1, t0)
	iB := mbnkLerp2D(i0, i1, t1)

	nx, nz := mbnkFaceOutward2D(o0, o1)
	yaw := math.Atan2(nx, nz)
	mx := (oA[0] + oB[0] + iA[0] + iB[0]) * 0.25
	mz := (oA[1] + oB[1] + iA[1] + iB[1]) * 0.25
	slitW := mbnkDist2D(oA, oB)
	thick := mbnkDist2D(oA, iA)
	lipH := (slitY1 - slitY0) * 0.16

	// Armored steel upper & lower firing-slit shutters/lips (metal).
	mbnkAddOrientedBox(metal, mx+nx*thick*0.25, slitY1-lipH*0.5, mz+nz*thick*0.25, slitW*1.04, lipH, thick*0.55, yaw)
	mbnkAddOrientedBox(metal, mx+nx*thick*0.25, slitY0+lipH*0.5, mz+nz*thick*0.25, slitW*1.04, lipH, thick*0.55, yaw)

	// Exterior concrete/sandbag sill apron beneath firing slit (accent).
	ox, oz := (oA[0]+oB[0])*0.5, (oA[1]+oB[1])*0.5
	mbnkAddOrientedBox(accent, ox+nx*thick*0.16, slitY0-lipH*0.6, oz+nz*thick*0.16, slitW*1.12, lipH*1.1, thick*0.32, yaw)
}

func mbnkAddDoorAssembly(metal, accent *mbnkBuilder, o0, o1, i0, i1 [2]float64, y0, y1, openFrac float64) {
	t0 := (1.0 - openFrac) * 0.5
	t1 := 1.0 - t0
	oA := mbnkLerp2D(o0, o1, t0)
	oB := mbnkLerp2D(o0, o1, t1)
	iA := mbnkLerp2D(i0, i1, t0)
	iB := mbnkLerp2D(i0, i1, t1)

	nx, nz := mbnkFaceOutward2D(o0, o1)
	yaw := math.Atan2(nx, nz)
	mx := (oA[0] + oB[0] + iA[0] + iB[0]) * 0.25
	mz := (oA[1] + oB[1] + iA[1] + iB[1]) * 0.25
	doorW := mbnkDist2D(oA, oB) * 0.96
	doorH := (y1 - y0) * 0.96
	thick := mbnkDist2D(oA, iA)

	// Recessed steel blast door slab + horizontal locking bar (metal).
	mbnkAddOrientedBox(metal, mx, y0+doorH*0.5, mz, doorW, doorH, thick*0.28, yaw)
	mbnkAddOrientedBox(metal, mx+nx*thick*0.18, y0+doorH*0.52, mz+nz*thick*0.18, doorW*0.72, doorH*0.06, thick*0.16, yaw)
	// Threshold plate (accent).
	mbnkAddOrientedBox(accent, mx+nx*thick*0.22, y0+doorH*0.025, mz+nz*thick*0.22, doorW*1.04, doorH*0.05, thick*0.48, yaw)
}

func mbnkAddArchVault(b *mbnkBuilder, cx, y0, cz, halfW, archH, depth, thick float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	zFront := cz + depth*0.5
	zBack := cz - depth*0.5
	inW := math.Max(halfW-thick, halfW*0.5)
	inH := math.Max(archH-thick, archH*0.5)

	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)

		ox0, oy0 := cx+math.Cos(a0)*halfW, y0+math.Sin(a0)*archH
		ox1, oy1 := cx+math.Cos(a1)*halfW, y0+math.Sin(a1)*archH
		ix0, iy0 := cx+math.Cos(a0)*inW, y0+math.Sin(a0)*inH
		ix1, iy1 := cx+math.Cos(a1)*inW, y0+math.Sin(a1)*inH

		// Outer arch surface (outward normal).
		b.AddQuad(
			[3]float64{ox0, oy0, zFront},
			[3]float64{ox0, oy0, zBack},
			[3]float64{ox1, oy1, zBack},
			[3]float64{ox1, oy1, zFront},
		)
		// Inner arch surface (inward-facing vault ceiling).
		b.AddQuad(
			[3]float64{ix0, iy0, zFront},
			[3]float64{ix1, iy1, zFront},
			[3]float64{ix1, iy1, zBack},
			[3]float64{ix0, iy0, zBack},
		)
		// Front rim ring (+Z).
		b.AddQuad(
			[3]float64{ix0, iy0, zFront},
			[3]float64{ox0, oy0, zFront},
			[3]float64{ox1, oy1, zFront},
			[3]float64{ix1, iy1, zFront},
		)
		// Back rim ring (-Z).
		b.AddQuad(
			[3]float64{ox0, oy0, zBack},
			[3]float64{ix0, iy0, zBack},
			[3]float64{ix1, iy1, zBack},
			[3]float64{ox1, oy1, zBack},
		)
	}
}

func mbnkAddArchBulkhead(b *mbnkBuilder, cx, y0, cz, halfW, archH, thick float64, segs int) {
	zF := cz + thick*0.5
	zB := cz - thick*0.5
	cF := b.AddVert([3]float64{cx, y0, zF}, [3]float64{0, 0, 1}, 0.5, 0)
	cB := b.AddVert([3]float64{cx, y0, zB}, [3]float64{0, 0, -1}, 0.5, 0)

	ringF := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		a := math.Pi * float64(i) / float64(segs)
		x := cx + math.Cos(a)*halfW
		y := y0 + math.Sin(a)*archH
		u := 0.5 + 0.5*math.Cos(a)
		v := math.Sin(a)
		ringF[i] = b.AddVert([3]float64{x, y, zF}, [3]float64{0, 0, 1}, u, v)
		ringB[i] = b.AddVert([3]float64{x, y, zB}, [3]float64{0, 0, -1}, u, v)
	}
	for i := 0; i < segs; i++ {
		b.AddTri(cF, ringF[i], ringF[i+1])
		b.AddTri(cB, ringB[i+1], ringB[i])
	}
}

func mbnkAddOrientedBox(b *mbnkBuilder, cx, cy, cz, sx, sy, sz, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*c + lz*s,
			cy + ly,
			cz - lx*s + lz*c,
		}
	}
	b0 := xf(-hx, -hy, hz)
	b1 := xf(hx, -hy, hz)
	b2 := xf(hx, -hy, -hz)
	b3 := xf(-hx, -hy, -hz)
	t0 := xf(-hx, hy, hz)
	t1 := xf(hx, hy, hz)
	t2 := xf(hx, hy, -hz)
	t3 := xf(-hx, hy, -hz)

	b.AddQuad(b0, b1, t1, t0)
	b.AddQuad(b1, b2, t2, t1)
	b.AddQuad(b2, b3, t3, t2)
	b.AddQuad(b3, b0, t0, t3)
	b.AddQuad(t0, t1, t2, t3)
	b.AddQuad(b3, b2, b1, b0)
}

// mbnkAddSandbag builds a beveled pillow-shaped sandbag rotated by yaw around Y.
func mbnkAddSandbag(b *mbnkBuilder, cx, cy, cz, sx, sy, sz, yaw float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*c + lz*s,
			cy + ly,
			cz - lx*s + lz*c,
		}
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cx0, cz0 := hx*0.82, hz*0.78

	// Bottom ring (y = -hy), mid belt (y = 0), top ring (y = +hy).
	bot := [4][3]float64{
		xf(-cx0, -hy, cz0),
		xf(cx0, -hy, cz0),
		xf(cx0, -hy, -cz0),
		xf(-cx0, -hy, -cz0),
	}
	mid := [4][3]float64{
		xf(-hx, 0, hz),
		xf(hx, 0, hz),
		xf(hx, 0, -hz),
		xf(-hx, 0, -hz),
	}
	top := [4][3]float64{
		xf(-cx0, hy, cz0),
		xf(cx0, hy, cz0),
		xf(cx0, hy, -cz0),
		xf(-cx0, hy, -cz0),
	}

	for i := 0; i < 4; i++ {
		n := (i + 1) % 4
		b.AddQuad(bot[i], bot[n], mid[n], mid[i])
		b.AddQuad(mid[i], mid[n], top[n], top[i])
	}
	b.AddQuad(top[0], top[1], top[2], top[3])
	b.AddQuad(bot[3], bot[2], bot[1], bot[0])
}

func mbnkAddCommsDish(metal, accent *mbnkBuilder, cx, cy, cz, radius, yaw, tilt float64) {
	segs := 12
	cyw, syw := math.Cos(yaw), math.Sin(yaw)
	ct, st := math.Cos(tilt), math.Sin(tilt)

	// Local dish coordinates: +Z is dish aim direction, X/Y are radial.
	toWorld := func(lx, ly, lz float64) [3]float64 {
		// Tilt up around X, then rotate around Y by yaw.
		ty := ly*ct + lz*st
		tz := -ly*st + lz*ct
		return [3]float64{
			cx + lx*cyw + tz*syw,
			cy + ty,
			cz - lx*syw + tz*cyw,
		}
	}

	depth := radius * 0.34
	backThick := radius * 0.12
	apexFront := toWorld(0, 0, 0)
	apexBack := toWorld(0, 0, -backThick)

	frontRim := make([][3]float64, segs)
	backRim := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		a := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(a), math.Sin(a)
		frontRim[i] = toWorld(ca*radius, sa*radius, depth)
		backRim[i] = toWorld(ca*radius, sa*radius, depth-backThick)
	}

	for i := 0; i < segs; i++ {
		n := (i + 1) % segs
		// Concave front dish face.
		metal.addTriFace(apexFront, frontRim[i], frontRim[n])
		// Convex back dish face.
		metal.addTriFace(apexBack, backRim[n], backRim[i])
		// Outer rim thickness.
		metal.AddQuad(backRim[i], backRim[n], frontRim[n], frontRim[i])
	}

	// Emissive feed-horn receiver tip at dish focal point (accent).
	hornPos := toWorld(0, 0, depth*1.15)
	accent.AddBox(hornPos[0], hornPos[1], hornPos[2], radius*0.22, radius*0.22, radius*0.22)
}

// -----------------------------------------------------------------------------
// Math, Color, Bounds, and Atomic I/O Utilities
// -----------------------------------------------------------------------------

func mbnkLerp2D(a, b [2]float64, t float64) [2]float64 {
	return [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
}

func mbnkDist2D(a, b [2]float64) float64 {
	dx, dz := b[0]-a[0], b[1]-a[1]
	return math.Sqrt(dx*dx + dz*dz)
}

func mbnkFaceOutward2D(p0, p1 [2]float64) (float64, float64) {
	// Edge vector from p0 to p1; outward normal in XZ plane is (p0->p1) x (0,1,0) = (-dz, dx).
	dx := p1[0] - p0[0]
	dz := p1[1] - p0[1]
	nx, nz := -dz, dx
	l := math.Sqrt(nx*nx + nz*nz)
	if l < 1e-12 {
		return 0, 1
	}
	return nx / l, nz / l
}

func mbnkCombinedBounds(builders ...*mbnkBuilder) ([3]float64, [3]float64) {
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

func mbnkParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	r := mbnkSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mbnkSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mbnkSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mbnkSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbnkCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mbnkVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbnkVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbnkVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mbnkVecNorm(a [3]float64) [3]float64 {
	l := mbnkVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mbnkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbunker-*.tmp")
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
