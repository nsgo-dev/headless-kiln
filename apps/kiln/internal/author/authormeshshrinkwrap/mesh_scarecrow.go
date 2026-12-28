package authormeshshrinkwrap

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mscrwDefaultStyle     = "farm"
	mscrwDefaultHeight    = 1.9
	mscrwDefaultSeed      = int64(1)
	mscrwDefaultWoodColor = "#6b4c32"

	mscrwGlowStrength = 2.8
)

// MeshScarecrowOptions configures BuildMeshScarecrow and WriteMeshScarecrowGLB.
type MeshScarecrowOptions struct {
	Style       string
	Height      float64
	Hat         bool
	Glow        bool
	WoodColor   string
	ClothColor  string
	AccentColor string
	Seed        int64
}

// DefaultMeshScarecrowOptions returns the default procedural scarecrow options.
func DefaultMeshScarecrowOptions() MeshScarecrowOptions {
	return MeshScarecrowOptions{
		Style:       mscrwDefaultStyle,
		Height:      mscrwDefaultHeight,
		Hat:         true,
		Glow:        false,
		WoodColor:   mscrwDefaultWoodColor,
		ClothColor:  "",
		AccentColor: "",
		Seed:        mscrwDefaultSeed,
	}
}

// MeshScarecrowReport summarizes a BuildMeshScarecrow or WriteMeshScarecrowGLB run.
type MeshScarecrowReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Height      float64    `json:"height"`
	Hat         bool       `json:"hat"`
	Glow        bool       `json:"glow"`
	WoodColor   string     `json:"woodColor"`
	ClothColor  string     `json:"clothColor"`
	AccentColor string     `json:"accentColor"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mscrwNormalizedOpts struct {
	style          string
	height         float64
	hat            bool
	glow           bool
	woodColor      [3]float64
	woodColorHex   string
	clothColor     [3]float64
	clothColorHex  string
	accentColor    [3]float64
	accentColorHex string
	seed           int64
}

func mscrwDefaultClothForStyle(style string) string {
	switch style {
	case "pumpkin":
		return "#3f3545"
	case "dummy":
		return "#bfa06a"
	case "armorstand":
		return "#4f4a46"
	case "archery":
		return "#d4b46a"
	default:
		return "#b8935a"
	}
}

func mscrwDefaultAccentForStyle(style string) string {
	switch style {
	case "pumpkin":
		return "#d9621a"
	case "dummy":
		return "#8a3324"
	case "armorstand":
		return "#8e959e"
	case "archery":
		return "#c82828"
	default:
		return "#d4a64a"
	}
}

func mscrwNormalizeOptions(opts MeshScarecrowOptions) (mscrwNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mscrwDefaultStyle
	}
	switch style {
	case "farm", "pumpkin", "dummy", "armorstand", "archery":
	default:
		return mscrwNormalizedOpts{}, fmt.Errorf("gen mesh scarecrow: unsupported style %q (want farm, pumpkin, dummy, armorstand, or archery)", opts.Style)
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return mscrwNormalizedOpts{}, fmt.Errorf("gen mesh scarecrow: height must be finite and > 0, got %v", opts.Height)
	}
	if height == 0 {
		height = mscrwDefaultHeight
	}

	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = mscrwDefaultWoodColor
	}
	woodColor, woodCanon, err := mscrwParseHexColor(woodHex)
	if err != nil {
		return mscrwNormalizedOpts{}, fmt.Errorf("gen mesh scarecrow: invalid wood-color %q: %w", opts.WoodColor, err)
	}

	clothHex := strings.TrimSpace(opts.ClothColor)
	if clothHex == "" {
		clothHex = mscrwDefaultClothForStyle(style)
	}
	clothColor, clothCanon, err := mscrwParseHexColor(clothHex)
	if err != nil {
		return mscrwNormalizedOpts{}, fmt.Errorf("gen mesh scarecrow: invalid cloth-color %q: %w", opts.ClothColor, err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = mscrwDefaultAccentForStyle(style)
	}
	accentColor, accentCanon, err := mscrwParseHexColor(accentHex)
	if err != nil {
		return mscrwNormalizedOpts{}, fmt.Errorf("gen mesh scarecrow: invalid accent-color %q: %w", opts.AccentColor, err)
	}

	// Hat applies only to farm and pumpkin styles; glow applies only to pumpkin.
	hat := opts.Hat && (style == "farm" || style == "pumpkin")
	glow := opts.Glow && style == "pumpkin"

	return mscrwNormalizedOpts{
		style:          style,
		height:         height,
		hat:            hat,
		glow:           glow,
		woodColor:      woodColor,
		woodColorHex:   woodCanon,
		clothColor:     clothColor,
		clothColorHex:  clothCanon,
		accentColor:    accentColor,
		accentColorHex: accentCanon,
		seed:           opts.Seed,
	}, nil
}

// BuildMeshScarecrow builds a grounded multi-material procedural scarecrow,
// training dummy, armor stand, or archery target prop.
func BuildMeshScarecrow(opts MeshScarecrowOptions) (*scenemodel.Built, MeshScarecrowReport, error) {
	cfg, err := mscrwNormalizeOptions(opts)
	if err != nil {
		return nil, MeshScarecrowReport{}, err
	}

	rng := mscrwNewRNG(cfg.seed)
	wood := &mscrwBuilder{}
	cloth := &mscrwBuilder{}
	accent := &mscrwBuilder{}
	extra := &mscrwBuilder{}

	switch cfg.style {
	case "farm":
		mscrwBuildFarm(wood, cloth, accent, cfg.hat, rng)
	case "pumpkin":
		mscrwBuildPumpkin(wood, cloth, accent, extra, cfg.hat, rng)
	case "dummy":
		mscrwBuildDummy(wood, cloth, accent, rng)
	case "armorstand":
		mscrwBuildArmorStand(wood, cloth, accent, rng)
	case "archery":
		mscrwBuildArchery(wood, cloth, accent, extra, rng)
	}

	builders := []*mscrwBuilder{wood, cloth, accent}
	if len(extra.pos) > 0 {
		builders = append(builders, extra)
	}

	if len(wood.pos) == 0 || len(cloth.pos) == 0 || len(accent.pos) == 0 {
		return nil, MeshScarecrowReport{}, fmt.Errorf("gen mesh scarecrow: style %q produced incomplete geometry", cfg.style)
	}

	// Ground at Y = 0 and scale uniformly to target height.
	bMin, bMax := mscrwCombinedBounds(builders...)
	rawHeight := bMax[1] - bMin[1]
	if rawHeight <= 1e-9 {
		return nil, MeshScarecrowReport{}, fmt.Errorf("gen mesh scarecrow: degenerate height for style %q", cfg.style)
	}
	scale := cfg.height / rawHeight
	shiftY := -bMin[1]
	for _, b := range builders {
		b.GroundAndScale(shiftY, scale)
	}

	bMin, bMax = mscrwCombinedBounds(builders...)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	woodMat := scenemodel.Material{
		Name: "scarecrow_wood",
		BaseColor: math3d.Vec4{
			X: float32(cfg.woodColor[0]),
			Y: float32(cfg.woodColor[1]),
			Z: float32(cfg.woodColor[2]),
			W: 1,
		},
		Metallic:  0.0,
		Roughness: 0.82,
	}

	clothMat := scenemodel.Material{
		Name: "scarecrow_cloth",
		BaseColor: math3d.Vec4{
			X: float32(cfg.clothColor[0]),
			Y: float32(cfg.clothColor[1]),
			Z: float32(cfg.clothColor[2]),
			W: 1,
		},
		Metallic:  0.0,
		Roughness: 0.90,
	}

	accentMetallic := float32(0.0)
	accentRoughness := float32(0.76)
	switch cfg.style {
	case "pumpkin":
		accentRoughness = 0.60
	case "dummy":
		accentMetallic = 0.12
		accentRoughness = 0.58
	case "armorstand":
		accentMetallic = 0.86
		accentRoughness = 0.28
	case "archery":
		accentRoughness = 0.72
	}

	accentMat := scenemodel.Material{
		Name: "scarecrow_accent",
		BaseColor: math3d.Vec4{
			X: float32(cfg.accentColor[0]),
			Y: float32(cfg.accentColor[1]),
			Z: float32(cfg.accentColor[2]),
			W: 1,
		},
		Metallic:  accentMetallic,
		Roughness: accentRoughness,
	}

	parts := []scenemodel.Part{
		{
			Mesh:       wood.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   woodMat,
		},
		{
			Mesh:       cloth.ToMesh(),
			MeshID:     2,
			MaterialID: 2,
			Material:   clothMat,
		},
		{
			Mesh:       accent.ToMesh(),
			MeshID:     3,
			MaterialID: 3,
			Material:   accentMat,
		},
	}

	if len(extra.pos) > 0 {
		var extraMat scenemodel.Material
		switch cfg.style {
		case "pumpkin":
			if cfg.glow {
				glowRGB, _, _ := mscrwParseHexColor("#ff9a24")
				extraMat = scenemodel.Material{
					Name: "scarecrow_glow",
					BaseColor: math3d.Vec4{
						X: float32(glowRGB[0]),
						Y: float32(glowRGB[1]),
						Z: float32(glowRGB[2]),
						W: 1,
					},
					Metallic:  0.0,
					Roughness: 0.20,
					Emissive: math3d.Vec3{
						X: float32(glowRGB[0] * mscrwGlowStrength),
						Y: float32(glowRGB[1] * mscrwGlowStrength),
						Z: float32(glowRGB[2] * mscrwGlowStrength),
					},
				}
			} else {
				darkRGB, _, _ := mscrwParseHexColor("#1a120d")
				extraMat = scenemodel.Material{
					Name: "scarecrow_glow",
					BaseColor: math3d.Vec4{
						X: float32(darkRGB[0]),
						Y: float32(darkRGB[1]),
						Z: float32(darkRGB[2]),
						W: 1,
					},
					Metallic:  0.0,
					Roughness: 0.85,
				}
			}
		case "archery":
			goldRGB, _, _ := mscrwParseHexColor("#e6b82e")
			extraMat = scenemodel.Material{
				Name: "scarecrow_bullseye",
				BaseColor: math3d.Vec4{
					X: float32(goldRGB[0]),
					Y: float32(goldRGB[1]),
					Z: float32(goldRGB[2]),
					W: 1,
				},
				Metallic:  0.0,
				Roughness: 0.65,
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       extra.ToMesh(),
			MeshID:     4,
			MaterialID: 4,
			Material:   extraMat,
		})
	}

	nodeName := "scarecrow_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshScarecrowReport{}, fmt.Errorf("gen mesh scarecrow: attach node: %w", err)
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

	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}

	rep := MeshScarecrowReport{
		Style:       cfg.style,
		Height:      cfg.height,
		Hat:         cfg.hat,
		Glow:        cfg.glow,
		WoodColor:   cfg.woodColorHex,
		ClothColor:  cfg.clothColorHex,
		AccentColor: cfg.accentColorHex,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mscrwCleanVec3(bMin),
		BoundsMax:   mscrwCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshScarecrowGLB generates a scarecrow prop mesh and writes it atomically to outPath.
func WriteMeshScarecrowGLB(outPath string, opts MeshScarecrowOptions) (MeshScarecrowReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshScarecrowReport{}, errors.New("gen mesh scarecrow: output path is required")
	}

	built, rep, err := BuildMeshScarecrow(opts)
	if err != nil {
		return MeshScarecrowReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshScarecrowReport{}, fmt.Errorf("gen mesh scarecrow: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshScarecrowReport{}, fmt.Errorf("gen mesh scarecrow: mkdir: %w", err)
	}
	if err := mscrwWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshScarecrowReport{}, fmt.Errorf("gen mesh scarecrow: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style builders (canonical ~1.9m units; grounded & scaled afterwards)
// -----------------------------------------------------------------------------

// mscrwBuildFarm builds a classic wooden T-cross farmland scarecrow with stuffed
// burlap torso tunic, frayed straw-tuft cuffs, stitched sack head, and optional hat.
func mscrwBuildFarm(wood, cloth, accent *mscrwBuilder, hasHat bool, rng *mscrwRNG) {
	leanX := rng.RangeF(-0.045, 0.045)
	leanZ := rng.RangeF(-0.035, 0.035)
	armTilt := rng.RangeF(-0.06, 0.06)

	postAt := func(y float64) [3]float64 {
		t := y / 1.65
		return [3]float64{leanX * t, y, leanZ * t}
	}

	// Grounded wooden stake collar & main vertical timber post.
	wood.AddPrism(0, 0, 0.00, 0.06, 0.14, 0.11, 8, math.Pi/8, true, true)
	wood.AddFrustum(postAt(0.0), postAt(1.56), 0.052, 0.038, 10, true, true)

	// Two short diagonal ground braces stabilizing the base post.
	wood.AddFrustum([3]float64{-0.22, 0.0, 0.04}, postAt(0.42), 0.026, 0.022, 6, true, true)
	wood.AddFrustum([3]float64{0.20, 0.0, -0.05}, postAt(0.38), 0.026, 0.022, 6, true, true)

	// Horizontal wooden crossbar pole (arms).
	shoulder := postAt(1.36)
	armL := [3]float64{shoulder[0] - 0.72, shoulder[1] + armTilt, shoulder[2]}
	armR := [3]float64{shoulder[0] + 0.72, shoulder[1] - armTilt, shoulder[2]}
	wood.AddFrustum(armL, armR, 0.030, 0.028, 8, true, true)

	// Rope lashing at the T-cross intersection.
	accent.AddTorus(shoulder, [3]float64{0, 0, 1}, 0.055, 0.014, 12, 6)

	// Stuffed burlap torso tunic (flared skirt at hem, cinched at waist, broad chest).
	hip := postAt(0.76)
	waist := postAt(1.02)
	chest := postAt(1.32)
	neck := postAt(1.44)
	cloth.AddFrustum(hip, waist, 0.24, 0.17, 14, true, false)
	cloth.AddFrustum(waist, chest, 0.17, 0.21, 14, false, false)
	cloth.AddFrustum(chest, neck, 0.21, 0.09, 14, false, true)

	// Rope belt around the cinched waist.
	accent.AddTorus(waist, [3]float64{0, 1, 0}, 0.175, 0.018, 16, 6)

	// Draped burlap tunic sleeves along the crossbar.
	sleeveStartL := mscrwLerp3(shoulder, armL, 0.18)
	sleeveEndL := mscrwLerp3(shoulder, armL, 0.80)
	sleeveStartR := mscrwLerp3(shoulder, armR, 0.18)
	sleeveEndR := mscrwLerp3(shoulder, armR, 0.80)
	cloth.AddFrustum(sleeveStartL, sleeveEndL, 0.095, 0.072, 10, true, true)
	cloth.AddFrustum(sleeveStartR, sleeveEndR, 0.095, 0.072, 10, true, true)

	// Frayed straw-tuft cuffs at sleeve ends, tunic hem, and neck collar.
	dirL := mscrwVecNorm(mscrwVecSub(armL, shoulder))
	dirR := mscrwVecNorm(mscrwVecSub(armR, shoulder))
	accent.addStrawTuft(sleeveEndL, dirL, 0.17, 0.011, 10, rng)
	accent.addStrawTuft(sleeveEndR, dirR, 0.17, 0.011, 10, rng)
	accent.addStrawTuft(neck, [3]float64{0, -0.3, 1}, 0.11, 0.010, 6, rng)
	for i := 0; i < 8; i++ {
		ang := float64(i) / 8.0 * 2.0 * math.Pi
		hemPt := [3]float64{hip[0] + 0.22*math.Cos(ang), hip[1] + 0.02, hip[2] + 0.22*math.Sin(ang)}
		hemDir := mscrwVecNorm([3]float64{0.35 * math.Cos(ang), -1.0, 0.35 * math.Sin(ang)})
		accent.addStrawTuft(hemPt, hemDir, 0.14, 0.009, 3, rng)
	}

	// Stitched burlap sack head.
	headCenter := postAt(1.58)
	headCenter[0] += rng.RangeF(-0.015, 0.015)
	cloth.AddEllipsoid(headCenter, [3]float64{0.145, 0.165, 0.138}, 16, 12)
	// Sack neck tie ring.
	accent.AddTorus([3]float64{headCenter[0], headCenter[1] - 0.13, headCenter[2]}, [3]float64{0, 1, 0}, 0.088, 0.015, 14, 6)
	// Stitched button eyes and grin patch on front (+Z).
	accent.AddEllipsoid([3]float64{headCenter[0] - 0.048, headCenter[1] + 0.028, headCenter[2] + 0.130}, [3]float64{0.018, 0.018, 0.012}, 8, 6)
	accent.AddEllipsoid([3]float64{headCenter[0] + 0.048, headCenter[1] + 0.028, headCenter[2] + 0.130}, [3]float64{0.018, 0.018, 0.012}, 8, 6)
	accent.AddBox([3]float64{headCenter[0], headCenter[1] - 0.045, headCenter[2] + 0.128}, [3]float64{0.09, 0.016, 0.016})

	if hasHat {
		hatBase := [3]float64{headCenter[0], headCenter[1] + 0.115, headCenter[2]}
		hatUp := mscrwVecNorm([3]float64{rng.RangeF(-0.08, 0.08), 1.0, rng.RangeF(-0.06, 0.06)})
		accent.addWideBrimHat(hatBase, hatUp, 0.34, 0.155, 0.28, [2]float64{rng.RangeF(-0.06, 0.06), rng.RangeF(-0.05, 0.05)}, 16)
	}
}

// mscrwBuildPumpkin builds an autumn/Halloween scarecrow topped with a ribbed
// carved jack-o'-lantern pumpkin head (with glowing eyes/mouth when glow=true)
// and tattered cloak sleeves.
func mscrwBuildPumpkin(wood, cloth, accent, glow *mscrwBuilder, hasHat bool, rng *mscrwRNG) {
	leanX := rng.RangeF(-0.055, 0.055)
	leanZ := rng.RangeF(-0.04, 0.04)
	armTilt := rng.RangeF(-0.08, 0.08)

	postAt := func(y float64) [3]float64 {
		t := y / 1.65
		return [3]float64{leanX * t, y, leanZ * t}
	}

	// Gnarled wooden stake & T-cross post.
	wood.AddPrism(0, 0, 0.00, 0.07, 0.15, 0.11, 7, 0, true, true)
	wood.AddFrustum(postAt(0.0), postAt(0.85), 0.054, 0.044, 9, true, false)
	wood.AddFrustum(postAt(0.85), postAt(1.50), 0.044, 0.036, 9, false, true)

	shoulder := postAt(1.34)
	armL := [3]float64{shoulder[0] - 0.76, shoulder[1] + armTilt, shoulder[2]}
	armR := [3]float64{shoulder[0] + 0.76, shoulder[1] - armTilt, shoulder[2]}
	wood.AddFrustum(armL, armR, 0.030, 0.026, 8, true, true)

	// Gnarled wooden twig fingers at the crossbar tips.
	for _, side := range []float64{-1, 1} {
		tip := armR
		if side < 0 {
			tip = armL
		}
		for f := -1; f <= 1; f++ {
			end := [3]float64{tip[0] + side*0.14, tip[1] + float64(f)*0.055, tip[2] + rng.RangeF(-0.03, 0.03)}
			wood.AddFrustum(tip, end, 0.011, 0.005, 5, true, true)
		}
	}

	// Tattered dark autumn cloak torso & flared mantle.
	hem := postAt(0.58)
	waist := postAt(0.98)
	chest := postAt(1.32)
	neck := postAt(1.42)
	cloth.AddFrustum(hem, waist, 0.28, 0.18, 12, true, false)
	cloth.AddFrustum(waist, chest, 0.18, 0.23, 12, false, false)
	cloth.AddFrustum(chest, neck, 0.23, 0.10, 12, false, true)

	// Tattered hanging cloak ribbons around hem.
	for i := 0; i < 10; i++ {
		ang := float64(i) / 10.0 * 2.0 * math.Pi
		top := [3]float64{hem[0] + 0.25*math.Cos(ang), hem[1] + 0.08, hem[2] + 0.25*math.Sin(ang)}
		drop := rng.RangeF(0.14, 0.28)
		bot := [3]float64{hem[0] + 0.29*math.Cos(ang), hem[1] - drop, hem[2] + 0.29*math.Sin(ang)}
		cloth.AddFrustum(top, bot, 0.042, 0.012, 4, true, true)
	}

	// Wide tattered cloak sleeves with hanging drapes.
	sleeveStartL := mscrwLerp3(shoulder, armL, 0.15)
	sleeveEndL := mscrwLerp3(shoulder, armL, 0.78)
	sleeveStartR := mscrwLerp3(shoulder, armR, 0.15)
	sleeveEndR := mscrwLerp3(shoulder, armR, 0.78)
	cloth.AddFrustum(sleeveStartL, sleeveEndL, 0.11, 0.085, 10, true, true)
	cloth.AddFrustum(sleeveStartR, sleeveEndR, 0.11, 0.085, 10, true, true)
	for _, s := range [][2][3]float64{{sleeveStartL, sleeveEndL}, {sleeveStartR, sleeveEndR}} {
		for k := 1; k <= 3; k++ {
			t := float64(k) / 4.0
			p := mscrwLerp3(s[0], s[1], t)
			drape := [3]float64{p[0], p[1] - rng.RangeF(0.20, 0.34), p[2]}
			cloth.AddFrustum(p, drape, 0.055, 0.014, 4, true, true)
		}
	}

	// Ribbed jack-o'-lantern pumpkin head (in accent material).
	headCenter := postAt(1.58)
	pumpkinR := [3]float64{0.195, 0.165, 0.185}
	accent.addRibbedPumpkin(headCenter, pumpkinR, 10, 30, 14)

	// Curved woody pumpkin stem on top.
	stemBase := [3]float64{headCenter[0], headCenter[1] + 0.145, headCenter[2]}
	stemMid := [3]float64{headCenter[0] + 0.015, headCenter[1] + 0.215, headCenter[2] - 0.01}
	stemTip := [3]float64{headCenter[0] + 0.045, headCenter[1] + 0.255, headCenter[2] - 0.02}
	wood.AddFrustum(stemBase, stemMid, 0.032, 0.022, 7, true, false)
	wood.AddFrustum(stemMid, stemTip, 0.022, 0.014, 7, false, true)

	// Carved jack-o'-lantern face on front (+Z) in glow submesh:
	// Two triangular glowing eyes, triangle nose, and jagged grinning mouth.
	faceZ := headCenter[2] + pumpkinR[2]*0.96
	// Left & right triangular eyes (oriented wedges protruding slightly on the front face).
	mscrwAddCarvedTriangle(glow, [3]float64{headCenter[0] - 0.068, headCenter[1] + 0.038, faceZ}, 0.046, 0.040, 0.022)
	mscrwAddCarvedTriangle(glow, [3]float64{headCenter[0] + 0.068, headCenter[1] + 0.038, faceZ}, 0.046, 0.040, 0.022)
	// Center triangle nose.
	mscrwAddCarvedTriangle(glow, [3]float64{headCenter[0], headCenter[1] - 0.005, faceZ + 0.005}, 0.030, 0.028, 0.022)
	// Jagged grinning mouth made of curved glowing teeth segments.
	const mouthSegs = 5
	for i := 0; i < mouthSegs; i++ {
		u := (float64(i)/float64(mouthSegs-1) - 0.5) * 2.0 // -1 .. +1
		mx := headCenter[0] + u*0.095
		my := headCenter[1] - 0.065 + 0.020*u*u
		mz := headCenter[2] + math.Sqrt(math.Max(0.01, 1.0-(u*0.52)*(u*0.52)))*pumpkinR[2]*0.95
		h := 0.026
		if i%2 == 1 {
			h = 0.018
		}
		glow.AddBox([3]float64{mx, my, mz}, [3]float64{0.036, h, 0.024})
	}

	if hasHat {
		hatBase := [3]float64{headCenter[0], headCenter[1] + 0.135, headCenter[2]}
		hatUp := mscrwVecNorm([3]float64{rng.RangeF(-0.09, 0.09), 1.0, rng.RangeF(-0.07, 0.07)})
		cloth.addWideBrimHat(hatBase, hatUp, 0.36, 0.165, 0.34, [2]float64{rng.RangeF(-0.09, 0.09), rng.RangeF(-0.06, 0.06)}, 16)
	}
}

// mscrwBuildDummy builds an RPG combat barracks straw-stuffed training dummy on
// a heavy crossed timber base with wrapped burlap torso cylinder, arm strike-bar,
// and padded head target.
func mscrwBuildDummy(wood, cloth, accent *mscrwBuilder, rng *mscrwRNG) {
	yaw := rng.RangeF(-0.06, 0.06)
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	xAxis := [3]float64{cy, 0, sy}
	zAxis := [3]float64{-sy, 0, cy}
	yAxis := [3]float64{0, 1, 0}

	// Heavy crossed timber base resting flat on Y = 0.
	wood.AddOrientedBox([3]float64{0, 0.05, 0}, xAxis, yAxis, zAxis, [3]float64{0.46, 0.05, 0.075})
	wood.AddOrientedBox([3]float64{0, 0.05, 0}, zAxis, yAxis, mscrwVecScale(xAxis, -1), [3]float64{0.46, 0.05, 0.075})

	// Four angled support struts from cross-base arms to the vertical post.
	for _, dir := range [][3]float64{xAxis, mscrwVecScale(xAxis, -1), zAxis, mscrwVecScale(zAxis, -1)} {
		p0 := mscrwVecAdd([3]float64{0, 0.08, 0}, mscrwVecScale(dir, 0.34))
		p1 := mscrwVecAdd([3]float64{0, 0.42, 0}, mscrwVecScale(dir, 0.05))
		wood.AddFrustum(p0, p1, 0.032, 0.028, 6, true, true)
	}

	// Sturdy vertical central post.
	wood.AddFrustum([3]float64{0, 0.08, 0}, [3]float64{0, 1.56, 0}, 0.062, 0.052, 10, true, true)

	// Wrapped burlap torso cylinder with rounded shoulders.
	cloth.AddFrustum([3]float64{0, 0.72, 0}, [3]float64{0, 1.38, 0}, 0.19, 0.21, 16, true, true)
	cloth.AddEllipsoid([3]float64{0, 1.38, 0}, [3]float64{0.21, 0.09, 0.20}, 16, 8)

	// Leather binding straps and metal collar rings around the torso.
	for _, y := range []float64{0.78, 1.05, 1.30} {
		accent.AddTorus([3]float64{0, y, 0}, [3]float64{0, 1, 0}, 0.205, 0.017, 18, 6)
	}
	// Front chest painted target bullseye medallion.
	chestCenter := mscrwVecAdd([3]float64{0, 1.16, 0}, mscrwVecScale(zAxis, 0.205))
	accent.addDiscRing(chestCenter, zAxis, 0.055, 0.090, 0.012, 16)
	accent.addDiscRing(chestCenter, zAxis, 0.0, 0.032, 0.014, 14)

	// Horizontal arm strike-bar with padded striking sleeves and end caps.
	armL := mscrwVecAdd([3]float64{0, 1.28, 0}, mscrwVecScale(xAxis, -0.58))
	armR := mscrwVecAdd([3]float64{0, 1.28, 0}, mscrwVecScale(xAxis, 0.58))
	wood.AddFrustum(armL, armR, 0.038, 0.038, 8, true, true)
	cloth.AddFrustum(mscrwLerp3(armL, armR, 0.08), mscrwLerp3(armL, armR, 0.30), 0.062, 0.062, 10, true, true)
	cloth.AddFrustum(mscrwLerp3(armL, armR, 0.70), mscrwLerp3(armL, armR, 0.92), 0.062, 0.062, 10, true, true)
	accent.AddTorus(mscrwLerp3(armL, armR, 0.19), xAxis, 0.064, 0.012, 12, 6)
	accent.AddTorus(mscrwLerp3(armL, armR, 0.81), xAxis, 0.064, 0.012, 12, 6)

	// Padded burlap head target on top of the post with brow strap.
	cloth.AddEllipsoid([3]float64{0, 1.66, 0}, [3]float64{0.135, 0.165, 0.135}, 16, 12)
	accent.AddTorus([3]float64{0, 1.52, 0}, [3]float64{0, 1, 0}, 0.082, 0.015, 14, 6)
	accent.AddTorus([3]float64{0, 1.68, 0}, [3]float64{0, 1, 0}, 0.138, 0.012, 16, 6)
}

// mscrwBuildArmorStand builds a medieval smithy/castle wooden T-post armor display
// stand with stepped octagonal timber base, curved shoulder yoke, and mounted
// steel breastplate/pauldrons silhouette.
func mscrwBuildArmorStand(wood, cloth, accent *mscrwBuilder, rng *mscrwRNG) {
	// Stepped octagonal timber plinth base.
	wood.AddPrism(0, 0, 0.00, 0.08, 0.34, 0.32, 8, math.Pi/8, true, true)
	wood.AddPrism(0, 0, 0.08, 0.16, 0.26, 0.22, 8, math.Pi/8, true, true)
	wood.AddPrism(0, 0, 0.16, 0.24, 0.16, 0.11, 8, math.Pi/8, true, true)

	// Turned wooden display pillar with decorative collar rings.
	wood.AddFrustum([3]float64{0, 0.24, 0}, [3]float64{0, 1.62, 0}, 0.056, 0.044, 12, false, true)
	wood.AddPrism(0, 0, 0.62, 0.68, 0.072, 0.072, 12, 0, true, true)
	// Turned finial knob on top for helmet resting.
	wood.AddEllipsoid([3]float64{0, 1.68, 0}, [3]float64{0.085, 0.095, 0.085}, 14, 10)

	// Curved wooden shoulder yoke.
	const yokeSegs = 8
	yokePts := make([][3]float64, yokeSegs+1)
	for i := 0; i <= yokeSegs; i++ {
		u := (float64(i)/float64(yokeSegs) - 0.5) * 2.0 // -1 .. +1
		x := u * 0.42
		y := 1.44 - 0.065*u*u
		yokePts[i] = [3]float64{x, y, 0}
	}
	for i := 0; i < yokeSegs; i++ {
		wood.AddFrustum(yokePts[i], yokePts[i+1], 0.032, 0.032, 8, i == 0, i == yokeSegs-1)
	}

	// Quilted gambeson under-tunic & waist sash (cloth material).
	cloth.AddFrustum([3]float64{0, 0.72, 0}, [3]float64{0, 0.96, 0}, 0.23, 0.18, 14, true, false)
	cloth.AddFrustum([3]float64{0, 0.96, 0}, [3]float64{0, 1.42, 0}, 0.18, 0.21, 14, false, true)
	cloth.AddTorus([3]float64{0, 0.96, 0}, [3]float64{0, 1, 0}, 0.195, 0.024, 18, 8)

	// Mounted steel breastplate cuirass (accent metallic material).
	// Sculpted waist-to-chest armored shell with central ridge & gorget collar.
	accent.AddFrustum([3]float64{0, 0.96, 0}, [3]float64{0, 1.24, 0}, 0.195, 0.235, 14, true, false)
	accent.AddFrustum([3]float64{0, 1.24, 0}, [3]float64{0, 1.43, 0}, 0.235, 0.155, 14, false, true)
	// Raised central sternum keel ridge on front (+Z).
	accent.AddBox([3]float64{0, 1.22, 0.225}, [3]float64{0.038, 0.34, 0.036})
	// Steel gorget neck collar.
	accent.AddTorus([3]float64{0, 1.45, 0}, [3]float64{0, 1, 0}, 0.125, 0.030, 16, 8)

	// Layered steel pauldrons on left and right shoulders.
	pTilt := rng.RangeF(-0.02, 0.02)
	for _, side := range []float64{-1, 1} {
		// Upper shoulder dome.
		accent.AddEllipsoid([3]float64{side * 0.29, 1.40 + pTilt*side, 0}, [3]float64{0.135, 0.105, 0.145}, 14, 10)
		// Lower articulated lame plate.
		accent.AddEllipsoid([3]float64{side * 0.34, 1.29 + pTilt*side, 0}, [3]float64{0.105, 0.075, 0.120}, 12, 8)
	}

	// Front & side armored tasset plates hanging below waist.
	for _, side := range []float64{-1, 1} {
		accent.AddBox([3]float64{side * 0.12, 0.84, 0.185}, [3]float64{0.14, 0.20, 0.028})
		accent.AddBox([3]float64{side * 0.12, 0.84, -0.185}, [3]float64{0.14, 0.20, 0.028})
	}
}

// mscrwBuildArchery builds a medieval tournament round straw-bale archery target
// butt mounted on a splayed wooden tripod easel with concentric target-ring color zones.
func mscrwBuildArchery(wood, cloth, accent, bullseye *mscrwBuilder, rng *mscrwRNG) {
	tilt := rng.RangeF(0.14, 0.19) // slight backward lean of the target face
	ct, st := math.Cos(tilt), math.Sin(tilt)
	// Target normal points forward (+Z) and slightly upward (+Y).
	faceNormal := [3]float64{0, st, ct}

	// Splayed wooden tripod easel resting on Y = 0.
	apex := [3]float64{0, 1.72, -0.10}
	legFL := [3]float64{-0.52, 0.0, 0.26}
	legFR := [3]float64{0.52, 0.0, 0.26}
	legB := [3]float64{0.0, 0.0, -0.78}
	wood.AddFrustum(legFL, apex, 0.036, 0.030, 8, true, true)
	wood.AddFrustum(legFR, apex, 0.036, 0.030, 8, true, true)
	wood.AddFrustum(legB, apex, 0.036, 0.030, 8, true, true)

	// Horizontal timber shelf crossbar supporting the straw target drum.
	shelfL := mscrwLerp3(legFL, apex, 0.36)
	shelfR := mscrwLerp3(legFR, apex, 0.36)
	wood.AddFrustum(
		[3]float64{shelfL[0] - 0.10, shelfL[1], shelfL[2]},
		[3]float64{shelfR[0] + 0.10, shelfR[1], shelfR[2]},
		0.034, 0.034, 8, true, true,
	)
	// Rear horizontal tie-brace connecting front legs to rear leg.
	braceB := mscrwLerp3(legB, apex, 0.34)
	wood.AddFrustum(shelfL, braceB, 0.024, 0.024, 6, true, true)
	wood.AddFrustum(shelfR, braceB, 0.024, 0.024, 6, true, true)

	// Round wound straw-bale target drum resting on the easel shelf.
	targetCenter := [3]float64{0, 1.12, 0.10}
	drumThickness := 0.22
	pBack := mscrwVecAdd(targetCenter, mscrwVecScale(faceNormal, -drumThickness*0.5))
	pFront := mscrwVecAdd(targetCenter, mscrwVecScale(faceNormal, drumThickness*0.5))
	cloth.AddFrustum(pBack, pFront, 0.52, 0.52, 28, true, true)
	// Outer braided straw torus rim around the drum perimeter.
	cloth.AddTorus(targetCenter, faceNormal, 0.51, 0.048, 28, 8)

	// Concentric target-ring color zones on the front face:
	// Outer straw/white ring (cloth) -> outer red ring (accent) -> inner straw gap ->
	// inner red ring (accent) -> golden bullseye center (bullseye).
	ringBase := mscrwVecAdd(pFront, mscrwVecScale(faceNormal, 0.008))
	accent.addDiscRing(ringBase, faceNormal, 0.31, 0.42, 0.014, 28)
	accent.addDiscRing(ringBase, faceNormal, 0.14, 0.23, 0.016, 28)
	bullseyeBase := mscrwVecAdd(pFront, mscrwVecScale(faceNormal, 0.012))
	bullseye.addDiscRing(bullseyeBase, faceNormal, 0.0, 0.11, 0.018, 24)
}

// mscrwAddCarvedTriangle adds a triangular prism facing +Z for jack-o'-lantern eyes/nose.
func mscrwAddCarvedTriangle(b *mscrwBuilder, center [3]float64, width, height, depth float64) {
	hw := width * 0.5
	hh := height * 0.5
	hd := depth * 0.5
	f0 := [3]float64{center[0] - hw, center[1] - hh, center[2] + hd}
	f1 := [3]float64{center[0] + hw, center[1] - hh, center[2] + hd}
	f2 := [3]float64{center[0], center[1] + hh, center[2] + hd}
	b0 := [3]float64{center[0] - hw, center[1] - hh, center[2] - hd}
	b1 := [3]float64{center[0] + hw, center[1] - hh, center[2] - hd}
	b2 := [3]float64{center[0], center[1] + hh, center[2] - hd}

	// Front face (+Z).
	nF := [3]float64{0, 0, 1}
	v0 := b.AddVert(f0, nF, 0, 0)
	v1 := b.AddVert(f1, nF, 1, 0)
	v2 := b.AddVert(f2, nF, 0.5, 1)
	b.AddTri(v0, v1, v2)

	// Back face (-Z).
	nB := [3]float64{0, 0, -1}
	u0 := b.AddVert(b0, nB, 0, 0)
	u1 := b.AddVert(b1, nB, 1, 0)
	u2 := b.AddVert(b2, nB, 0.5, 1)
	b.AddTri(u0, u2, u1)

	// Three side quads.
	sides := [][4][3]float64{
		{f0, b0, b1, f1},
		{f1, b1, b2, f2},
		{f2, b2, b0, f0},
	}
	for _, s := range sides {
		n := mscrwVecNorm(mscrwVecCross(mscrwVecSub(s[1], s[0]), mscrwVecSub(s[2], s[0])))
		q0 := b.AddVert(s[0], n, 0, 0)
		q1 := b.AddVert(s[1], n, 1, 0)
		q2 := b.AddVert(s[2], n, 1, 1)
		q3 := b.AddVert(s[3], n, 0, 1)
		b.AddTri(q0, q1, q2)
		b.AddTri(q0, q2, q3)
	}
}

// -----------------------------------------------------------------------------
// Mesh builder & primitives
// -----------------------------------------------------------------------------

type mscrwBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mscrwBuilder) AddVert(p, n [3]float64, u, v float64) uint32 {
	nn := mscrwVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mscrwBuilder) AddTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mscrwBuilder) GroundAndScale(shiftY, scale float64) {
	s := float32(scale)
	sy := float32(shiftY)
	for i := range b.pos {
		b.pos[i].X *= s
		b.pos[i].Y = (b.pos[i].Y + sy) * s
		b.pos[i].Z *= s
	}
}

func (b *mscrwBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

func (b *mscrwBuilder) AddBox(center, size [3]float64) {
	b.AddOrientedBox(
		center,
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		[3]float64{size[0] * 0.5, size[1] * 0.5, size[2] * 0.5},
	)
}

func (b *mscrwBuilder) AddOrientedBox(center, xAxis, yAxis, zAxis, half [3]float64) {
	ux := mscrwVecNorm(xAxis)
	uy := mscrwVecNorm(yAxis)
	uz := mscrwVecNorm(zAxis)

	corner := func(sx, sy, sz float64) [3]float64 {
		return mscrwVecAdd(
			center,
			mscrwVecAdd(
				mscrwVecScale(ux, sx*half[0]),
				mscrwVecAdd(mscrwVecScale(uy, sy*half[1]), mscrwVecScale(uz, sz*half[2])),
			),
		)
	}

	faces := []struct {
		n [3]float64
		c [4][3]float64
	}{
		{ux, [4][3]float64{corner(1, -1, 1), corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1)}},
		{mscrwVecScale(ux, -1), [4][3]float64{corner(-1, -1, -1), corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1)}},
		{uy, [4][3]float64{corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), corner(-1, 1, -1)}},
		{mscrwVecScale(uy, -1), [4][3]float64{corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), corner(-1, -1, 1)}},
		{uz, [4][3]float64{corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1)}},
		{mscrwVecScale(uz, -1), [4][3]float64{corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1)}},
	}

	for _, f := range faces {
		v0 := b.AddVert(f.c[0], f.n, 0, 0)
		v1 := b.AddVert(f.c[1], f.n, 1, 0)
		v2 := b.AddVert(f.c[2], f.n, 1, 1)
		v3 := b.AddVert(f.c[3], f.n, 0, 1)
		b.AddTri(v0, v1, v2)
		b.AddTri(v0, v2, v3)
	}
}

func (b *mscrwBuilder) AddPrism(cx, cz, y0, y1, r0, r1 float64, sides int, phase float64, capBottom, capTop bool) {
	if sides < 3 {
		sides = 3
	}
	h := y1 - y0
	if math.Abs(h) < 1e-9 {
		return
	}
	dr := r0 - r1
	slopeLen := math.Hypot(h, dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := phase + f0*2.0*math.Pi
		a1 := phase + f1*2.0*math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		n0 := [3]float64{c0 * nr, ny, s0 * nr}
		n1 := [3]float64{c1 * nr, ny, s1 * nr}

		v00 := b.AddVert(p00, n0, f0, 0)
		v10 := b.AddVert(p10, n1, f1, 0)
		v11 := b.AddVert(p11, n1, f1, 1)
		v01 := b.AddVert(p01, n0, f0, 1)
		b.AddTri(v00, v01, v11)
		b.AddTri(v00, v11, v10)
	}

	if capBottom && r0 > 1e-6 {
		n := [3]float64{0, -1, 0}
		center := b.AddVert([3]float64{cx, y0, cz}, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := phase + float64(i)/float64(sides)*2.0*math.Pi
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
			a := phase + float64(i)/float64(sides)*2.0*math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = b.AddVert([3]float64{cx + r1*c, y1, cz + r1*s}, n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[(i+1)%sides], ring[i])
		}
	}
}

func (b *mscrwBuilder) AddFrustum(p0, p1 [3]float64, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 3 {
		sides = 3
	}
	delta := mscrwVecSub(p1, p0)
	length := mscrwVecLen(delta)
	if length < 1e-9 {
		return
	}
	axis := mscrwVecScale(delta, 1.0/length)
	uAxis, vAxis := mscrwOrthoBasis(axis)

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := f0 * 2.0 * math.Pi
		a1 := f1 * 2.0 * math.Pi

		dir0 := mscrwVecAdd(mscrwVecScale(uAxis, math.Cos(a0)), mscrwVecScale(vAxis, math.Sin(a0)))
		dir1 := mscrwVecAdd(mscrwVecScale(uAxis, math.Cos(a1)), mscrwVecScale(vAxis, math.Sin(a1)))

		q00 := mscrwVecAdd(p0, mscrwVecScale(dir0, r0))
		q10 := mscrwVecAdd(p0, mscrwVecScale(dir1, r0))
		q11 := mscrwVecAdd(p1, mscrwVecScale(dir1, r1))
		q01 := mscrwVecAdd(p1, mscrwVecScale(dir0, r1))

		n0 := mscrwVecAdd(mscrwVecScale(dir0, nRadial), mscrwVecScale(axis, nAxial))
		n1 := mscrwVecAdd(mscrwVecScale(dir1, nRadial), mscrwVecScale(axis, nAxial))

		v00 := b.AddVert(q00, n0, f0, 0)
		v10 := b.AddVert(q10, n1, f1, 0)
		v11 := b.AddVert(q11, n1, f1, 1)
		v01 := b.AddVert(q01, n0, f0, 1)
		b.AddTri(v00, v10, v11)
		b.AddTri(v00, v11, v01)
	}

	if capStart && r0 > 1e-6 {
		n := mscrwVecScale(axis, -1)
		center := b.AddVert(p0, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mscrwVecAdd(mscrwVecScale(uAxis, c), mscrwVecScale(vAxis, s))
			ring[i] = b.AddVert(mscrwVecAdd(p0, mscrwVecScale(dir, r0)), n, 0.5+0.5*c, 0.5+0.5*s)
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
			dir := mscrwVecAdd(mscrwVecScale(uAxis, c), mscrwVecScale(vAxis, s))
			ring[i] = b.AddVert(mscrwVecAdd(p1, mscrwVecScale(dir, r1)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%sides])
		}
	}
}

func (b *mscrwBuilder) AddEllipsoid(center, radii [3]float64, slices, stacks int) {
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
			p := [3]float64{center[0] + radii[0]*dx, center[1] + radii[1]*dy, center[2] + radii[2]*dz}
			n := [3]float64{dx / radii[0], dy / radii[1], dz / radii[2]}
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
				b.AddTri(v00, v10, v01)
			}
			if st < stacks-1 {
				b.AddTri(v10, v11, v01)
			}
		}
	}
}

func (b *mscrwBuilder) addRibbedPumpkin(center, radii [3]float64, ribs, slices, stacks int) {
	if slices < 12 {
		slices = 12
	}
	if stacks < 6 {
		stacks = 6
	}
	sample := func(theta, phi float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		rib := 1.0 + 0.085*math.Cos(float64(ribs)*theta)*sp
		dimple := 1.0 - 0.16*math.Pow(math.Abs(cp), 4.0)
		x := center[0] + radii[0]*rib*sp*math.Cos(theta)
		y := center[1] + radii[1]*dimple*cp
		z := center[2] + radii[2]*rib*sp*math.Sin(theta)
		return [3]float64{x, y, z}
	}

	grid := make([][]uint32, stacks+1)
	const eps = 1e-3
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		row := make([]uint32, slices+1)
		for sl := 0; sl <= slices; sl++ {
			u := float64(sl) / float64(slices)
			theta := u * 2.0 * math.Pi
			p := sample(theta, phi)
			var n [3]float64
			if st == 0 {
				n = [3]float64{0, 1, 0}
			} else if st == stacks {
				n = [3]float64{0, -1, 0}
			} else {
				dTheta := mscrwVecSub(sample(theta+eps, phi), sample(theta-eps, phi))
				dPhi := mscrwVecSub(sample(theta, phi+eps), sample(theta, phi-eps))
				n = mscrwVecCross(dTheta, dPhi)
				if mscrwVecDot(n, mscrwVecSub(p, center)) < 0 {
					n = mscrwVecScale(n, -1)
				}
			}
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
				b.AddTri(v00, v10, v01)
			}
			if st < stacks-1 {
				b.AddTri(v10, v11, v01)
			}
		}
	}
}

func (b *mscrwBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	axis = mscrwVecNorm(axis)
	uAxis, vAxis := mscrwOrthoBasis(axis)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		radial := mscrwVecAdd(mscrwVecScale(uAxis, math.Cos(theta)), mscrwVecScale(vAxis, math.Sin(theta)))
		ringCenter := mscrwVecAdd(center, mscrwVecScale(radial, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			n := mscrwVecAdd(mscrwVecScale(radial, math.Cos(phi)), mscrwVecScale(axis, math.Sin(phi)))
			p := mscrwVecAdd(ringCenter, mscrwVecScale(n, minorR))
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

func (b *mscrwBuilder) addDiscRing(center, axis [3]float64, innerR, outerR, thickness float64, sides int) {
	if sides < 6 || outerR <= innerR {
		return
	}
	axis = mscrwVecNorm(axis)
	uAxis, vAxis := mscrwOrthoBasis(axis)
	pFront := mscrwVecAdd(center, mscrwVecScale(axis, thickness*0.5))
	pBack := mscrwVecAdd(center, mscrwVecScale(axis, -thickness*0.5))

	if innerR <= 1e-6 {
		b.AddFrustum(pBack, pFront, outerR, outerR, sides, true, true)
		return
	}

	// Front and back annular faces plus outer and inner walls.
	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := f0 * 2.0 * math.Pi
		a1 := f1 * 2.0 * math.Pi
		d0 := mscrwVecAdd(mscrwVecScale(uAxis, math.Cos(a0)), mscrwVecScale(vAxis, math.Sin(a0)))
		d1 := mscrwVecAdd(mscrwVecScale(uAxis, math.Cos(a1)), mscrwVecScale(vAxis, math.Sin(a1)))

		// Front face (+axis).
		fi0 := b.AddVert(mscrwVecAdd(pFront, mscrwVecScale(d0, innerR)), axis, f0, 0)
		fo0 := b.AddVert(mscrwVecAdd(pFront, mscrwVecScale(d0, outerR)), axis, f0, 1)
		fo1 := b.AddVert(mscrwVecAdd(pFront, mscrwVecScale(d1, outerR)), axis, f1, 1)
		fi1 := b.AddVert(mscrwVecAdd(pFront, mscrwVecScale(d1, innerR)), axis, f1, 0)
		b.AddTri(fi0, fo0, fo1)
		b.AddTri(fi0, fo1, fi1)

		// Back face (-axis).
		nBack := mscrwVecScale(axis, -1)
		bi0 := b.AddVert(mscrwVecAdd(pBack, mscrwVecScale(d0, innerR)), nBack, f0, 0)
		bo0 := b.AddVert(mscrwVecAdd(pBack, mscrwVecScale(d0, outerR)), nBack, f0, 1)
		bo1 := b.AddVert(mscrwVecAdd(pBack, mscrwVecScale(d1, outerR)), nBack, f1, 1)
		bi1 := b.AddVert(mscrwVecAdd(pBack, mscrwVecScale(d1, innerR)), nBack, f1, 0)
		b.AddTri(bi0, bo1, bo0)
		b.AddTri(bi0, bi1, bo1)

		// Outer wall.
		wo0 := b.AddVert(mscrwVecAdd(pBack, mscrwVecScale(d0, outerR)), d0, f0, 0)
		wo1 := b.AddVert(mscrwVecAdd(pBack, mscrwVecScale(d1, outerR)), d1, f1, 0)
		wo2 := b.AddVert(mscrwVecAdd(pFront, mscrwVecScale(d1, outerR)), d1, f1, 1)
		wo3 := b.AddVert(mscrwVecAdd(pFront, mscrwVecScale(d0, outerR)), d0, f0, 1)
		b.AddTri(wo0, wo1, wo2)
		b.AddTri(wo0, wo2, wo3)

		// Inner wall.
		nd0 := mscrwVecScale(d0, -1)
		nd1 := mscrwVecScale(d1, -1)
		wi0 := b.AddVert(mscrwVecAdd(pBack, mscrwVecScale(d0, innerR)), nd0, f0, 0)
		wi1 := b.AddVert(mscrwVecAdd(pBack, mscrwVecScale(d1, innerR)), nd1, f1, 0)
		wi2 := b.AddVert(mscrwVecAdd(pFront, mscrwVecScale(d1, innerR)), nd1, f1, 1)
		wi3 := b.AddVert(mscrwVecAdd(pFront, mscrwVecScale(d0, innerR)), nd0, f0, 1)
		b.AddTri(wi0, wi2, wi1)
		b.AddTri(wi0, wi3, wi2)
	}
}

func (b *mscrwBuilder) addStrawTuft(origin, dir [3]float64, length, radius float64, blades int, rng *mscrwRNG) {
	axis := mscrwVecNorm(dir)
	uAxis, vAxis := mscrwOrthoBasis(axis)
	for i := 0; i < blades; i++ {
		ang := float64(i)/float64(blades)*2.0*math.Pi + rng.RangeF(-0.25, 0.25)
		splay := rng.RangeF(0.22, 0.52)
		bladeLen := length * rng.RangeF(0.75, 1.15)
		radial := mscrwVecAdd(mscrwVecScale(uAxis, math.Cos(ang)), mscrwVecScale(vAxis, math.Sin(ang)))
		stalkDir := mscrwVecNorm(mscrwVecAdd(axis, mscrwVecScale(radial, splay)))
		start := mscrwVecAdd(origin, mscrwVecScale(radial, radius*2.4))
		end := mscrwVecAdd(start, mscrwVecScale(stalkDir, bladeLen))
		b.AddFrustum(start, end, radius, radius*0.25, 4, true, true)
	}
}

func (b *mscrwBuilder) addWideBrimHat(baseCenter, upAxis [3]float64, brimR, crownR, crownH float64, tipLean [2]float64, sides int) {
	up := mscrwVecNorm(upAxis)
	uAxis, vAxis := mscrwOrthoBasis(up)

	// Wide slightly-drooped brim (built as a thin tapered frustum disc).
	brimBot := mscrwVecAdd(baseCenter, mscrwVecScale(up, -0.014))
	brimTop := mscrwVecAdd(baseCenter, mscrwVecScale(up, 0.012))
	b.AddFrustum(brimBot, brimTop, brimR, brimR*0.97, sides, true, true)

	// Conical crown in two segments so the tip bends organically.
	midCenter := mscrwVecAdd(
		mscrwVecAdd(baseCenter, mscrwVecScale(up, crownH*0.52)),
		mscrwVecAdd(mscrwVecScale(uAxis, tipLean[0]*0.35), mscrwVecScale(vAxis, tipLean[1]*0.35)),
	)
	tipCenter := mscrwVecAdd(
		mscrwVecAdd(baseCenter, mscrwVecScale(up, crownH)),
		mscrwVecAdd(mscrwVecScale(uAxis, tipLean[0]), mscrwVecScale(vAxis, tipLean[1])),
	)
	b.AddFrustum(brimTop, midCenter, crownR, crownR*0.54, sides, false, false)
	b.AddFrustum(midCenter, tipCenter, crownR*0.54, 0.012, sides, false, true)
}

// -----------------------------------------------------------------------------
// Deterministic PRNG, math, color, and atomic file helpers
// -----------------------------------------------------------------------------

type mscrwRNG struct {
	state uint64
}

func mscrwNewRNG(seed int64) *mscrwRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mscrwRNG{state: s}
}

func (r *mscrwRNG) NextFloat64() float64 {
	// SplitMix64 deterministic step.
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return float64(z>>11) / float64(1<<53)
}

func (r *mscrwRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextFloat64()
}

func mscrwOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(mscrwVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mscrwVecNorm(mscrwVecCross(ref, axis))
	vAxis := mscrwVecNorm(mscrwVecCross(axis, uAxis))
	return uAxis, vAxis
}

func mscrwCombinedBounds(builders ...*mscrwBuilder) ([3]float64, [3]float64) {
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

func mscrwParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	r := mscrwSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mscrwSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mscrwSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mscrwSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mscrwCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mscrwLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mscrwVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mscrwVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mscrwVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mscrwVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mscrwVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mscrwVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mscrwVecNorm(a [3]float64) [3]float64 {
	l := mscrwVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mscrwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshscarecrow-*.tmp")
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
