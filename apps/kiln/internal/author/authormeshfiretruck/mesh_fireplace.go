package authormeshfiretruck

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
	mfplDefaultStyle       = "stone"
	mfplDefaultWidth       = 1.8
	mfplDefaultHeight      = 2.4
	mfplStoveDefaultWidth  = 0.75
	mfplStoveDefaultHeight = 2.1
	mfplDefaultSeed        = int64(1)
)

// MeshFireplaceOptions configures BuildMeshFireplace and WriteMeshFireplaceGLB.
type MeshFireplaceOptions struct {
	Style      string
	Width      float64
	Height     float64
	Lit        bool
	Chimney    bool
	StoneColor string
	TrimColor  string
	FireColor  string
	Seed       int64
}

// DefaultMeshFireplaceOptions returns the default procedural fireplace generator options.
func DefaultMeshFireplaceOptions() MeshFireplaceOptions {
	return MeshFireplaceOptions{
		Style:   mfplDefaultStyle,
		Width:   mfplDefaultWidth,
		Height:  mfplDefaultHeight,
		Lit:     true,
		Chimney: true,
		Seed:    mfplDefaultSeed,
	}
}

// MeshFireplaceReport summarizes a BuildMeshFireplace or WriteMeshFireplaceGLB run.
type MeshFireplaceReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Chimney   bool       `json:"chimney"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mfplNormalizedOpts struct {
	style      string
	width      float64
	height     float64
	lit        bool
	chimney    bool
	stoneColor [3]float64
	trimColor  [3]float64
	fireColor  [3]float64
	seed       int64
}

func mfplDefaultStyleColors(style string) (stoneHex, trimHex, fireHex string) {
	switch style {
	case "stone":
		return "#7C766E", "#5A3C26", "#FF6A1A"
	case "victorian":
		return "#DCD6CC", "#4E2A1E", "#FF7020"
	case "stove":
		return "#2C3035", "#B38B4D", "#FF5E14"
	case "forge":
		return "#5E4A42", "#26292E", "#FF4E0E"
	case "modern":
		return "#3C4046", "#24282E", "#FF7822"
	default:
		return "#7C766E", "#5A3C26", "#FF6A1A"
	}
}

// MeshFireplaceStyleDefaults returns the default width and height for a fireplace style.
func MeshFireplaceStyleDefaults(style string) (width, height float64) {
	if strings.ToLower(strings.TrimSpace(style)) == "stove" {
		return mfplStoveDefaultWidth, mfplStoveDefaultHeight
	}
	return mfplDefaultWidth, mfplDefaultHeight
}

func mfplNormalizeOptions(opts MeshFireplaceOptions) (mfplNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mfplDefaultStyle
	}
	switch style {
	case "stone", "victorian", "stove", "forge", "modern":
	default:
		return mfplNormalizedOpts{}, fmt.Errorf("gen mesh fireplace: unsupported style %q (want stone, victorian, stove, forge, or modern)", opts.Style)
	}

	if !mfplIsFinite(opts.Width) || opts.Width <= 0 {
		return mfplNormalizedOpts{}, fmt.Errorf("gen mesh fireplace: width must be finite and > 0, got %v", opts.Width)
	}
	if !mfplIsFinite(opts.Height) || opts.Height <= 0 {
		return mfplNormalizedOpts{}, fmt.Errorf("gen mesh fireplace: height must be finite and > 0, got %v", opts.Height)
	}

	defStoneHex, defTrimHex, defFireHex := mfplDefaultStyleColors(style)

	stoneHex := strings.TrimSpace(opts.StoneColor)
	if stoneHex == "" {
		stoneHex = defStoneHex
	}
	stoneColor, err := mfplParseHexRGBLinear(stoneHex)
	if err != nil {
		return mfplNormalizedOpts{}, diag.Usagef("-stone-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = defTrimHex
	}
	trimColor, err := mfplParseHexRGBLinear(trimHex)
	if err != nil {
		return mfplNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	fireHex := strings.TrimSpace(opts.FireColor)
	if fireHex == "" {
		fireHex = defFireHex
	}
	fireColor, err := mfplParseHexRGBLinear(fireHex)
	if err != nil {
		return mfplNormalizedOpts{}, diag.Usagef("-fire-color: %v", err)
	}

	return mfplNormalizedOpts{
		style:      style,
		width:      opts.Width,
		height:     opts.Height,
		lit:        opts.Lit,
		chimney:    opts.Chimney,
		stoneColor: stoneColor,
		trimColor:  trimColor,
		fireColor:  fireColor,
		seed:       opts.Seed,
	}, nil
}

// BuildMeshFireplace constructs a deterministic procedural fireplace or stove scene model.
func BuildMeshFireplace(opts MeshFireplaceOptions) (*scenemodel.Built, MeshFireplaceReport, error) {
	cfg, err := mfplNormalizeOptions(opts)
	if err != nil {
		return nil, MeshFireplaceReport{}, err
	}

	rng := mfplNewRNG(cfg.seed)
	var submeshes []*mfplSubmesh

	switch cfg.style {
	case "stone":
		submeshes = mfplBuildStone(cfg, rng)
	case "victorian":
		submeshes = mfplBuildVictorian(cfg, rng)
	case "stove":
		submeshes = mfplBuildStove(cfg, rng)
	case "forge":
		submeshes = mfplBuildForge(cfg, rng)
	case "modern":
		submeshes = mfplBuildModern(cfg, rng)
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, p := range sm.positions {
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

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sm.positions,
			Normals:   sm.normals,
			UVs:       sm.uvs,
			Indices:   sm.indices,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(mesh.Positions)
		totalTris += len(sm.indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshFireplaceReport{}, fmt.Errorf("gen mesh fireplace: style %q produced no geometry", cfg.style)
	}

	nodeName := "fireplace_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshFireplaceReport{}, fmt.Errorf("gen mesh fireplace: build scene graph: %w", err)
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

	rep := MeshFireplaceReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Height:    cfg.height,
		Lit:       cfg.lit,
		Chimney:   cfg.chimney,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: mfplCleanVec3(bMin),
		BoundsMax: mfplCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshFireplaceGLB generates a procedural fireplace GLB and writes it atomically to outPath.
func WriteMeshFireplaceGLB(outPath string, opts MeshFireplaceOptions) (MeshFireplaceReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshFireplaceReport{}, errors.New("gen mesh fireplace: output path is required")
	}

	built, rep, err := BuildMeshFireplace(opts)
	if err != nil {
		return MeshFireplaceReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFireplaceReport{}, fmt.Errorf("gen mesh fireplace: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFireplaceReport{}, fmt.Errorf("gen mesh fireplace: mkdir: %w", err)
	}
	if err := mfplWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFireplaceReport{}, fmt.Errorf("gen mesh fireplace: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Material helpers ---

func mfplFireMaterials(cfg mfplNormalizedOpts) (logsMat, emberMat, flameMat scenemodel.Material) {
	logsMat = scenemodel.Material{
		Name:      "fireplace_logs",
		BaseColor: math3d.Vec4{X: 0.045, Y: 0.028, Z: 0.018, W: 1.0},
		Roughness: 0.90,
		Metallic:  0.0,
	}
	if cfg.lit {
		emberEm := math3d.Vec3{
			X: float32(cfg.fireColor[0] * 1.5),
			Y: float32(cfg.fireColor[1] * 1.15),
			Z: float32(cfg.fireColor[2] * 0.85),
		}
		emberMat = scenemodel.Material{
			Name:      "fireplace_embers",
			BaseColor: mfplVec4Color(cfg.fireColor),
			Roughness: 0.45,
			Metallic:  0.0,
			Emissive:  emberEm,
		}
		flameBase := [3]float64{
			math.Min(1.0, cfg.fireColor[0]*1.15+0.15),
			math.Min(1.0, cfg.fireColor[1]*1.35+0.25),
			math.Min(1.0, cfg.fireColor[2]*0.9+0.05),
		}
		flameMat = scenemodel.Material{
			Name:      "fireplace_flames",
			BaseColor: mfplVec4Color(flameBase),
			Roughness: 0.20,
			Metallic:  0.0,
			Emissive: math3d.Vec3{
				X: float32(flameBase[0] * 2.4),
				Y: float32(flameBase[1] * 2.2),
				Z: float32(flameBase[2] * 1.4),
			},
		}
	} else {
		emberMat = scenemodel.Material{
			Name:      "fireplace_ash",
			BaseColor: math3d.Vec4{X: 0.05, Y: 0.05, Z: 0.052, W: 1.0},
			Roughness: 0.95,
			Metallic:  0.0,
		}
		flameMat = scenemodel.Material{
			Name:      "fireplace_soot",
			BaseColor: math3d.Vec4{X: 0.03, Y: 0.03, Z: 0.03, W: 1.0},
			Roughness: 0.94,
			Metallic:  0.0,
		}
	}
	return logsMat, emberMat, flameMat
}

// --- Style 1: Stone (Medieval RPG Tavern / Castle Hearth) ---

func mfplBuildStone(cfg mfplNormalizedOpts, rng *mfplRNG) []*mfplSubmesh {
	stone := mfplNewSubmesh(scenemodel.Material{
		Name:      "hearth_stone",
		BaseColor: mfplVec4Color(cfg.stoneColor),
		Roughness: 0.90,
		Metallic:  0.0,
	})
	timber := mfplNewSubmesh(scenemodel.Material{
		Name:      "mantel_timber",
		BaseColor: mfplVec4Color(cfg.trimColor),
		Roughness: 0.78,
		Metallic:  0.0,
	})
	iron := mfplNewSubmesh(scenemodel.Material{
		Name:      "hearth_iron",
		BaseColor: math3d.Vec4{X: 0.025, Y: 0.028, Z: 0.032, W: 1.0},
		Roughness: 0.48,
		Metallic:  0.85,
	})
	soot := mfplNewSubmesh(scenemodel.Material{
		Name:      "firebox_soot",
		BaseColor: math3d.Vec4{X: 0.018, Y: 0.016, Z: 0.015, W: 1.0},
		Roughness: 0.95,
		Metallic:  0.0,
	})
	logsMat, emberMat, flameMat := mfplFireMaterials(cfg)
	logs := mfplNewSubmesh(logsMat)
	embers := mfplNewSubmesh(emberMat)
	flames := mfplNewSubmesh(flameMat)

	W := cfg.width
	H := cfg.height
	D := math.Min(0.88, math.Max(0.52, W*0.44))
	halfW := W * 0.5
	zBack := -D * 0.5
	zFront := D * 0.5

	// Stepped hearthstone apron grounded at Y = 0.
	apronH1 := math.Min(0.08, H*0.035)
	apronH2 := math.Min(0.14, H*0.060)
	apronFront := zFront + D*0.36
	mfplAddBox(stone, -halfW, 0, zBack, halfW, apronH1, apronFront)
	mfplAddBox(stone, -halfW*0.95, apronH1, zBack, halfW*0.95, apronH2, apronFront-D*0.10)

	// Decorative rough flagstone bevel blocks along the apron front.
	numFlagstones := 6
	flagW := (W * 0.94) / float64(numFlagstones)
	for i := 0; i < numFlagstones; i++ {
		x0 := -halfW*0.94 + float64(i)*flagW + 0.008
		x1 := x0 + flagW - 0.016
		dz := (rng.Float64()*2 - 1) * 0.012
		dy := (rng.Float64()*2 - 1) * 0.006
		mfplAddBox(stone, x0, 0, apronFront-0.06, x1, apronH1+0.008+dy, apronFront+0.015+dz)
	}

	// Main surround geometry: jambs + back wall + firebox opening.
	mantelH := math.Min(0.18, H*0.075)
	mantelBaseY := math.Min(H-mantelH-0.05, math.Max(apronH2+0.45, H*0.46))
	if mantelBaseY < apronH2+0.20 {
		mantelBaseY = apronH2 + (H-apronH2)*0.65
	}
	openW := W * 0.52
	jambW := (W*0.88 - openW) * 0.5
	outerX := openW*0.5 + jambW
	innerX := openW * 0.5
	boxBackZ := zBack + D*0.24

	// Left and right stone piers with stacked rough-stone ashlar courses.
	courses := 5
	courseH := (mantelBaseY - apronH2) / float64(courses)
	for c := 0; c < courses; c++ {
		y0 := apronH2 + float64(c)*courseH
		y1 := y0 + courseH - 0.006
		jxL := (rng.Float64()*2 - 1) * 0.014
		jzL := (rng.Float64()*2 - 1) * 0.015
		jxR := (rng.Float64()*2 - 1) * 0.014
		jzR := (rng.Float64()*2 - 1) * 0.015
		mfplAddBox(stone, -outerX-jxL, y0, zBack, -innerX, y1, zFront+jzL)
		mfplAddBox(stone, innerX, y0, zBack, outerX+jxR, y1, zFront+jzR)
	}

	// Solid stone back wall behind the firebox.
	mfplAddBox(stone, -outerX, apronH2, zBack, outerX, mantelBaseY, boxBackZ)

	// Soot-darkened firebox interior lining (back plate + angled side splays + top throat).
	mfplAddBox(soot, -innerX+0.01, apronH2, boxBackZ, innerX-0.01, mantelBaseY-0.02, boxBackZ+0.04)
	mfplAddFrustumBox(soot, apronH2, mantelBaseY-0.02,
		-innerX, -innerX+0.04, boxBackZ+0.04, zFront-0.06,
		-innerX, -innerX+0.04, boxBackZ+0.04, zFront-0.06)
	mfplAddFrustumBox(soot, apronH2, mantelBaseY-0.02,
		innerX-0.04, innerX, boxBackZ+0.04, zFront-0.06,
		innerX-0.04, innerX, boxBackZ+0.04, zFront-0.06)
	mfplAddBox(soot, -innerX, apronH2, boxBackZ+0.04, innerX, apronH2+0.015, zFront-0.04)

	// Stone corbel brackets supporting the timber mantel.
	corbelH := math.Min(0.16, (mantelBaseY-apronH2)*0.24)
	corbelW := jambW * 0.62
	mfplAddFrustumBox(stone, mantelBaseY-corbelH, mantelBaseY,
		-outerX+0.04, -outerX+0.04+corbelW, zFront-0.02, zFront+0.05,
		-outerX+0.02, -outerX+0.06+corbelW, zFront-0.02, zFront+0.16)
	mfplAddFrustumBox(stone, mantelBaseY-corbelH, mantelBaseY,
		outerX-0.04-corbelW, outerX-0.04, zFront-0.02, zFront+0.05,
		outerX-0.06-corbelW, outerX-0.02, zFront-0.02, zFront+0.16)

	// Massive timber mantel lintel beam + iron strap brackets.
	mantelTopY := mantelBaseY + mantelH
	mantelHalfW := halfW * 0.98
	mantelFrontZ := zFront + 0.17
	mfplAddBox(timber, -mantelHalfW, mantelBaseY, zBack, mantelHalfW, mantelTopY, mantelFrontZ)
	// Decorative iron straps wrapping the timber lintel.
	strapW := 0.035
	for _, sx := range []float64{-innerX - jambW*0.5, innerX + jambW*0.5} {
		mfplAddBox(iron, sx-strapW*0.5, mantelBaseY-0.008, zFront-0.02, sx+strapW*0.5, mantelTopY+0.008, mantelFrontZ+0.012)
	}

	// Iron andiron log grate + firewood logs + glowing embers/flames inside firebox.
	mfplAddLogGrateAndFire(iron, logs, embers, flames, openW*0.76, apronH2+0.015, (boxBackZ+zFront)*0.5+0.02, D*0.44, cfg.lit, rng)

	// Tapered stone chimney breast rising to Y = H.
	if cfg.chimney && H > mantelTopY+0.05 {
		crownH := math.Min(0.10, (H-mantelTopY)*0.12)
		shaftTopY := H - crownH
		botHalfW := outerX * 0.92
		topHalfW := outerX * 0.56
		botFrontZ := zFront * 0.92
		topFrontZ := zBack + (zFront-zBack)*0.56

		mfplAddFrustumBox(stone, mantelTopY, shaftTopY,
			-botHalfW, botHalfW, zBack, botFrontZ,
			-topHalfW, topHalfW, zBack, topFrontZ)

		// Corner stone quoins along the tapered chimney breast.
		quoinRows := 4
		for i := 0; i < quoinRows; i++ {
			t0 := float64(i) / float64(quoinRows)
			t1 := (float64(i) + 0.72) / float64(quoinRows)
			y0 := mantelTopY + (shaftTopY-mantelTopY)*t0
			y1 := mantelTopY + (shaftTopY-mantelTopY)*t1
			hw0 := botHalfW + (topHalfW-botHalfW)*t0
			hw1 := botHalfW + (topHalfW-botHalfW)*t1
			fz0 := botFrontZ + (topFrontZ-botFrontZ)*t0
			fz1 := botFrontZ + (topFrontZ-botFrontZ)*t1
			qw := 0.09 + (rng.Float64()*2-1)*0.015
			mfplAddFrustumBox(stone, y0, y1,
				-hw0-0.018, -hw0+qw, fz0-0.08, fz0+0.022,
				-hw1-0.018, -hw1+qw, fz1-0.08, fz1+0.022)
			mfplAddFrustumBox(stone, y0, y1,
				hw0-qw, hw0+0.018, fz0-0.08, fz0+0.022,
				hw1-qw, hw1+0.018, fz1-0.08, fz1+0.022)
		}

		// Top stone crown cap reaching exact H.
		mfplAddBox(stone, -topHalfW-0.04, shaftTopY, zBack-0.01, topHalfW+0.04, H, topFrontZ+0.04)
	}

	return []*mfplSubmesh{stone, timber, iron, soot, logs, embers, flames}
}

// --- Style 2: Victorian (Ornate Carved Wood & Marble Manor Fireplace) ---

func mfplBuildVictorian(cfg mfplNormalizedOpts, rng *mfplRNG) []*mfplSubmesh {
	marble := mfplNewSubmesh(scenemodel.Material{
		Name:      "victorian_marble",
		BaseColor: mfplVec4Color(cfg.stoneColor),
		Roughness: 0.35,
		Metallic:  0.0,
	})
	wood := mfplNewSubmesh(scenemodel.Material{
		Name:      "victorian_mahogany",
		BaseColor: mfplVec4Color(cfg.trimColor),
		Roughness: 0.42,
		Metallic:  0.0,
	})
	iron := mfplNewSubmesh(scenemodel.Material{
		Name:      "victorian_castiron",
		BaseColor: math3d.Vec4{X: 0.022, Y: 0.024, Z: 0.028, W: 1.0},
		Roughness: 0.44,
		Metallic:  0.86,
	})
	tileColor := [3]float64{
		math.Min(1.0, cfg.stoneColor[0]*0.62+0.05),
		math.Min(1.0, cfg.stoneColor[1]*0.55+0.04),
		math.Min(1.0, cfg.stoneColor[2]*0.48+0.03),
	}
	tile := mfplNewSubmesh(scenemodel.Material{
		Name:      "victorian_tile",
		BaseColor: mfplVec4Color(tileColor),
		Roughness: 0.25,
		Metallic:  0.05,
	})
	logsMat, emberMat, flameMat := mfplFireMaterials(cfg)
	logs := mfplNewSubmesh(logsMat)
	embers := mfplNewSubmesh(emberMat)
	flames := mfplNewSubmesh(flameMat)

	W := cfg.width
	H := cfg.height
	D := math.Min(0.62, math.Max(0.40, W*0.32))
	halfW := W * 0.5
	zBack := -D * 0.5
	zFront := D * 0.5

	// Polished marble hearth slab grounded at Y = 0.
	hearthH := math.Min(0.075, H*0.032)
	hearthFront := zFront + D*0.42
	mfplAddBox(marble, -halfW, 0, zBack, halfW, hearthH, hearthFront)
	// Brass/iron fender curb along hearth perimeter.
	curbH := hearthH + 0.045
	mfplAddBox(iron, -halfW*0.92, hearthH, hearthFront-0.05, halfW*0.92, curbH, hearthFront-0.015)
	mfplAddBox(iron, -halfW*0.92, hearthH, zFront-0.02, -halfW*0.92+0.035, curbH, hearthFront-0.015)
	mfplAddBox(iron, halfW*0.92-0.035, hearthH, zFront-0.02, halfW*0.92, curbH, hearthFront-0.015)

	mantelTopY := math.Min(H*0.58, math.Max(hearthH+0.60, H*0.52))
	if mantelTopY > H {
		mantelTopY = H
	}
	shelfH := math.Min(0.09, mantelTopY*0.08)
	friezeH := math.Min(0.22, mantelTopY*0.18)
	friezeY0 := mantelTopY - shelfH - friezeH

	// Surround carcass + tiled firebox surround.
	surroundHalfW := halfW * 0.86
	openHalfW := surroundHalfW * 0.52
	tileHalfW := surroundHalfW * 0.72
	boxBackZ := zBack + D*0.20

	// Solid masonry/marble backing behind the surround.
	mfplAddBox(marble, -surroundHalfW+0.01, hearthH, zBack+0.01, surroundHalfW-0.01, mantelTopY-shelfH-0.01, boxBackZ)
	// Tiled firebox inner frame.
	mfplAddBox(tile, -tileHalfW, hearthH, boxBackZ, -openHalfW, friezeY0, zFront-0.04)
	mfplAddBox(tile, openHalfW, hearthH, boxBackZ, tileHalfW, friezeY0, zFront-0.04)
	mfplAddBox(tile, -tileHalfW, friezeY0-0.12, boxBackZ, tileHalfW, friezeY0, zFront-0.04)

	// Cast-iron firebox lining & decorative inner hood.
	mfplAddBox(iron, -openHalfW, hearthH, boxBackZ, openHalfW, friezeY0-0.12, boxBackZ+0.04)
	mfplAddBox(iron, -openHalfW, hearthH, boxBackZ+0.04, -openHalfW+0.03, friezeY0-0.12, zFront-0.05)
	mfplAddBox(iron, openHalfW-0.03, hearthH, boxBackZ+0.04, openHalfW, friezeY0-0.12, zFront-0.05)
	mfplAddFrustumBox(iron, friezeY0-0.22, friezeY0-0.12,
		-openHalfW, openHalfW, boxBackZ+0.04, zFront-0.03,
		-openHalfW, openHalfW, boxBackZ+0.04, zFront-0.10)

	// Carved mahogany fluted side pilasters with plinths & capitals.
	pilW := surroundHalfW - tileHalfW
	plinthH := (friezeY0 - hearthH) * 0.14
	capH := (friezeY0 - hearthH) * 0.10
	for _, side := range []float64{-1, 1} {
		x0 := side * tileHalfW
		x1 := side * surroundHalfW
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		// Base plinth
		mfplAddBox(wood, x0-0.012, hearthH, zBack, x1+0.012, hearthH+plinthH, zFront+0.04)
		// Main pilaster shaft
		mfplAddBox(wood, x0, hearthH+plinthH, zBack, x1, friezeY0-capH, zFront+0.01)
		// 3 vertical fluted ribs on front face
		fluteW := (x1 - x0) / 7.0
		for f := 0; f < 3; f++ {
			fx0 := x0 + fluteW*(float64(f)*2+1)
			fx1 := fx0 + fluteW
			mfplAddBox(wood, fx0, hearthH+plinthH+0.02, zFront+0.01, fx1, friezeY0-capH-0.02, zFront+0.032)
		}
		// Capital block
		mfplAddFrustumBox(wood, friezeY0-capH, friezeY0,
			x0, x1, zBack, zFront+0.02,
			x0-0.02, x1+0.02, zBack, zFront+0.06)
		_ = pilW
	}

	// Ornate frieze panel + central carved medallion.
	mfplAddBox(wood, -surroundHalfW-0.02, friezeY0, zBack, surroundHalfW+0.02, mantelTopY-shelfH, zFront+0.04)
	medW := openHalfW * 0.55
	mfplAddBox(marble, -medW, friezeY0+friezeH*0.2, zFront+0.04, medW, mantelTopY-shelfH-friezeH*0.2, zFront+0.065)

	// Stepped mantel cornice shelf.
	mfplAddFrustumBox(wood, mantelTopY-shelfH, mantelTopY-shelfH*0.42,
		-surroundHalfW-0.02, surroundHalfW+0.02, zBack, zFront+0.05,
		-halfW*0.97, halfW*0.97, zBack, zFront+0.14)
	mfplAddBox(wood, -halfW*0.98, mantelTopY-shelfH*0.42, zBack, halfW*0.98, mantelTopY, zFront+0.15)

	// Cast-iron basket grate + glowing coals/logs.
	mfplAddBasketGrateAndFire(iron, logs, embers, flames, openHalfW*1.55, hearthH+0.01, (boxBackZ+zFront)*0.5, D*0.42, cfg.lit, rng)

	// Paneled overmantel chimney breast rising to Y = H.
	if cfg.chimney && H > mantelTopY+0.05 {
		crownH := math.Min(0.09, (H-mantelTopY)*0.10)
		breastHalfW := surroundHalfW * 0.90
		breastFrontZ := zFront * 0.85
		mfplAddBox(marble, -breastHalfW, mantelTopY, zBack, breastHalfW, H-crownH, breastFrontZ)
		// Decorative recessed wood molding frame on the overmantel.
		frameW := breastHalfW * 0.72
		frameY0 := mantelTopY + (H-crownH-mantelTopY)*0.14
		frameY1 := H - crownH - (H-crownH-mantelTopY)*0.14
		bar := 0.045
		mfplAddBox(wood, -frameW, frameY0, breastFrontZ, frameW, frameY0+bar, breastFrontZ+0.03)
		mfplAddBox(wood, -frameW, frameY1-bar, breastFrontZ, frameW, frameY1, breastFrontZ+0.03)
		mfplAddBox(wood, -frameW, frameY0+bar, breastFrontZ, -frameW+bar, frameY1-bar, breastFrontZ+0.03)
		mfplAddBox(wood, frameW-bar, frameY0+bar, breastFrontZ, frameW, frameY1-bar, breastFrontZ+0.03)
		// Top crown cornice reaching exact H.
		mfplAddFrustumBox(wood, H-crownH, H,
			-breastHalfW, breastHalfW, zBack, breastFrontZ,
			-breastHalfW-0.05, breastHalfW+0.05, zBack, breastFrontZ+0.06)
	}

	return []*mfplSubmesh{marble, wood, iron, tile, logs, embers, flames}
}

// --- Style 3: Stove (Freestanding Cast-Iron Potbelly Wood Stove) ---

func mfplBuildStove(cfg mfplNormalizedOpts, rng *mfplRNG) []*mfplSubmesh {
	castIron := mfplNewSubmesh(scenemodel.Material{
		Name:      "stove_castiron",
		BaseColor: mfplVec4Color(cfg.stoneColor),
		Roughness: 0.56,
		Metallic:  0.84,
	})
	brass := mfplNewSubmesh(scenemodel.Material{
		Name:      "stove_brass",
		BaseColor: mfplVec4Color(cfg.trimColor),
		Roughness: 0.34,
		Metallic:  0.88,
	})
	flueMat := mfplNewSubmesh(scenemodel.Material{
		Name:      "stove_flue",
		BaseColor: math3d.Vec4{X: 0.02, Y: 0.022, Z: 0.025, W: 1.0},
		Roughness: 0.52,
		Metallic:  0.82,
	})
	logsMat, emberMat, flameMat := mfplFireMaterials(cfg)
	logs := mfplNewSubmesh(logsMat)
	embers := mfplNewSubmesh(emberMat)
	flames := mfplNewSubmesh(flameMat)

	W := cfg.width
	H := cfg.height
	// Stove radius fits within W/2.
	baseR := W * 0.44
	bodyH := math.Min(H*0.54, math.Max(0.55, W*1.35))
	if bodyH > H*0.65 {
		bodyH = H * 0.65
	}

	legH := bodyH * 0.20
	segs := 20

	// 4 splayed curved cast-iron legs grounded at Y = 0.
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		rFoot := baseR * 1.08
		rTop := baseR * 0.78
		// Foot pad at Y = 0
		fx, fz := ca*rFoot, sa*rFoot
		mfplAddCylinderY(castIron, fx, fz, 0, legH*0.18, baseR*0.14, baseR*0.10, 10, true, true)
		// Splayed curved leg strut in two segments
		midR := (rFoot + rTop) * 0.54
		p0 := math3d.Vec3{X: float32(fx), Y: float32(legH * 0.12), Z: float32(fz)}
		p1 := math3d.Vec3{X: float32(ca * midR), Y: float32(legH * 0.58), Z: float32(sa * midR)}
		p2 := math3d.Vec3{X: float32(ca * rTop), Y: float32(legH * 1.06), Z: float32(sa * rTop)}
		mfplAddCylinderAxis(castIron, p0, p1, baseR*0.09, baseR*0.08, 8, true, true)
		mfplAddCylinderAxis(castIron, p1, p2, baseR*0.08, baseR*0.095, 8, true, true)
	}

	// Potbelly body profile (lathed surface of revolution).
	yBase := legH
	yTop := bodyH
	bellySpan := yTop - yBase
	profile := [][2]float64{
		{baseR * 0.94, yBase},
		{baseR * 1.00, yBase + bellySpan*0.06},
		{baseR * 0.88, yBase + bellySpan*0.14},
		{baseR * 0.92, yBase + bellySpan*0.30},
		{baseR * 1.06, yBase + bellySpan*0.50},
		{baseR * 1.08, yBase + bellySpan*0.60},
		{baseR * 0.96, yBase + bellySpan*0.74},
		{baseR * 0.86, yBase + bellySpan*0.86},
		{baseR * 0.94, yBase + bellySpan*0.94},
		{baseR * 0.96, yTop},
	}
	mfplAddLatheY(castIron, 0, 0, profile, segs, true, true)

	// Decorative cast-iron belly bands & brass trim rings.
	for _, t := range []float64{0.28, 0.56, 0.84} {
		ry := yBase + bellySpan*t
		rr := baseR * 1.09
		if t > 0.7 {
			rr = baseR * 0.94
		}
		mfplAddCylinderY(brass, 0, 0, ry-0.012, ry+0.012, rr, rr, segs, true, true)
	}

	// Front ash-lip shelf protruding at +Z.
	mfplAddBox(castIron, -baseR*0.52, yBase, baseR*0.72, baseR*0.52, yBase+0.035, baseR*1.22)

	// Hinged front grate door frame + mullions + brass latch handle.
	doorY0 := yBase + bellySpan*0.24
	doorY1 := yBase + bellySpan*0.68
	doorHalfW := baseR * 0.44
	doorZ0 := baseR * 0.86
	doorZ1 := baseR * 1.12
	frameT := baseR * 0.11

	// Door outer frame (left, right, top, bottom).
	mfplAddBox(castIron, -doorHalfW, doorY0, doorZ0, -doorHalfW+frameT, doorY1, doorZ1)
	mfplAddBox(castIron, doorHalfW-frameT, doorY0, doorZ0, doorHalfW, doorY1, doorZ1)
	mfplAddBox(castIron, -doorHalfW, doorY0, doorZ0, doorHalfW, doorY0+frameT, doorZ1)
	mfplAddBox(castIron, -doorHalfW, doorY1-frameT, doorZ0, doorHalfW, doorY1, doorZ1)

	// Hinge barrels on left edge + brass latch handle on right edge.
	for _, hy := range []float64{doorY0 + frameT*1.4, doorY1 - frameT*1.4} {
		mfplAddCylinderY(brass, -doorHalfW-0.014, doorZ1-0.01, hy-0.025, hy+0.025, 0.016, 0.016, 8, true, true)
	}
	handleY := (doorY0 + doorY1) * 0.5
	mfplAddCylinderAxis(brass,
		math3d.Vec3{X: float32(doorHalfW - frameT*0.4), Y: float32(handleY), Z: float32(doorZ1)},
		math3d.Vec3{X: float32(doorHalfW + 0.045), Y: float32(handleY), Z: float32(doorZ1 + 0.035)},
		0.013, 0.011, 8, true, true)

	// Vertical iron grate bars across the fire window.
	for i := 0; i < 3; i++ {
		t := float64(i+1) / 4.0
		bx := (-doorHalfW + frameT) + (2*(doorHalfW-frameT))*t
		mfplAddBox(castIron, bx-0.008, doorY0+frameT, doorZ1-0.025, bx+0.008, doorY1-frameT, doorZ1-0.004)
	}

	// Glowing fire window core & inner logs visible through the grate door.
	winW := (doorHalfW - frameT) * 0.96
	mfplAddBox(embers, -winW, doorY0+frameT, doorZ0+0.02, winW, doorY0+frameT+(doorY1-doorY0-2*frameT)*0.45, doorZ1-0.032)
	if cfg.lit {
		mfplAddBox(flames, -winW*0.86, doorY0+frameT+(doorY1-doorY0-2*frameT)*0.32, doorZ0+0.025, winW*0.86, doorY1-frameT-0.01, doorZ1-0.036)
	} else {
		mfplAddBox(logs, -winW*0.86, doorY0+frameT+(doorY1-doorY0-2*frameT)*0.32, doorZ0+0.025, winW*0.86, doorY1-frameT-0.01, doorZ1-0.036)
	}
	// Small ember/log accents peeking out.
	_ = rng.Float64()

	// Top concentric cast-iron cookplate rings.
	mfplAddCylinderY(castIron, 0, 0, yTop-0.01, yTop, baseR*0.62, baseR*0.60, segs, false, true)

	// Vertical black stovepipe flue rising to Y = H.
	if cfg.chimney && H > yTop+0.05 {
		flueR := math.Min(0.095, baseR*0.30)
		flueZ := -baseR * 0.34
		// Flue collar
		mfplAddCylinderY(castIron, 0, flueZ, yTop-0.02, yTop+0.08, flueR*1.25, flueR*1.08, 16, true, true)
		// Main stovepipe stack reaching exact H.
		mfplAddCylinderY(flueMat, 0, flueZ, yTop+0.06, H, flueR, flueR, 16, true, true)
		// Slip-joint rings + brass damper handle.
		span := H - (yTop + 0.06)
		for _, frac := range []float64{0.35, 0.70} {
			jy := yTop + 0.06 + span*frac
			mfplAddCylinderY(flueMat, 0, flueZ, jy-0.014, jy+0.014, flueR*1.08, flueR*1.08, 16, true, true)
		}
		damperY := yTop + 0.06 + span*0.22
		mfplAddCylinderAxis(brass,
			math3d.Vec3{X: float32(flueR * 0.8), Y: float32(damperY), Z: float32(flueZ)},
			math3d.Vec3{X: float32(flueR + 0.08), Y: float32(damperY), Z: float32(flueZ)},
			0.009, 0.009, 8, true, true)
	}

	return []*mfplSubmesh{castIron, brass, flueMat, logs, embers, flames}
}

// --- Style 4: Forge (Medieval Blacksmith Coal Forge Hearth) ---

func mfplBuildForge(cfg mfplNormalizedOpts, rng *mfplRNG) []*mfplSubmesh {
	masonry := mfplNewSubmesh(scenemodel.Material{
		Name:      "forge_brick",
		BaseColor: mfplVec4Color(cfg.stoneColor),
		Roughness: 0.88,
		Metallic:  0.0,
	})
	iron := mfplNewSubmesh(scenemodel.Material{
		Name:      "forge_iron",
		BaseColor: mfplVec4Color(cfg.trimColor),
		Roughness: 0.48,
		Metallic:  0.86,
	})
	leather := mfplNewSubmesh(scenemodel.Material{
		Name:      "forge_bellows_leather",
		BaseColor: math3d.Vec4{X: 0.14, Y: 0.075, Z: 0.042, W: 1.0},
		Roughness: 0.76,
		Metallic:  0.0,
	})
	coalMat, emberMat, flameMat := mfplFireMaterials(cfg)
	coalMat.Name = "forge_coal"
	coal := mfplNewSubmesh(coalMat)
	embers := mfplNewSubmesh(emberMat)
	flames := mfplNewSubmesh(flameMat)

	W := cfg.width
	H := cfg.height
	D := math.Min(1.05, math.Max(0.68, W*0.52))
	halfW := W * 0.5
	zBack := -D * 0.5
	zFront := D * 0.5

	// Waist-high stone-and-brick hearth base grounded at Y = 0.
	tableY := math.Min(0.92, math.Max(0.45, H*0.36))
	if tableY > H*0.50 {
		tableY = H * 0.50
	}
	hearthHalfW := halfW * 0.74 // leave side clearance for bellows & tool rack
	alcoveHalfW := hearthHalfW * 0.44
	alcoveH := tableY * 0.58

	// Left & right masonry piers + solid back wall + bridge over fuel alcove.
	mfplAddBox(masonry, -hearthHalfW, 0, zBack, -alcoveHalfW, tableY, zFront)
	mfplAddBox(masonry, alcoveHalfW, 0, zBack, hearthHalfW, tableY, zFront)
	mfplAddBox(masonry, -alcoveHalfW, 0, zBack, alcoveHalfW, tableY, zBack+D*0.26)
	mfplAddBox(masonry, -alcoveHalfW, alcoveH, zBack+D*0.26, alcoveHalfW, tableY, zFront)

	// Raised refractory brick table lip around the coal firepot.
	lipH := math.Min(0.11, H*0.048)
	lipT := 0.10
	mfplAddBox(masonry, -hearthHalfW-0.03, tableY, zBack-0.02, hearthHalfW+0.03, tableY+lipH, zBack+lipT)
	mfplAddBox(masonry, -hearthHalfW-0.03, tableY, zFront-lipT, hearthHalfW+0.03, tableY+lipH, zFront+0.03)
	mfplAddBox(masonry, -hearthHalfW-0.03, tableY, zBack+lipT, -hearthHalfW+lipT, tableY+lipH, zFront-lipT)
	mfplAddBox(masonry, hearthHalfW-lipT, tableY, zBack+lipT, hearthHalfW+0.03, tableY+lipH, zFront-lipT)
	// Firepot floor.
	mfplAddBox(iron, -hearthHalfW+lipT, tableY, zBack+lipT, hearthHalfW-lipT, tableY+0.02, zFront-lipT)

	// Glowing coal bed & coke chunks in the firepot.
	coalW := (hearthHalfW - lipT) * 1.45
	coalD := (D - 2*lipT) * 0.72
	mfplAddFrustumBox(coal, tableY+0.02, tableY+0.12,
		-coalW*0.5, coalW*0.5, -coalD*0.5, coalD*0.5,
		-coalW*0.32, coalW*0.32, -coalD*0.32, coalD*0.32)

	// Individual coal/ember chunks with deterministic seed variation.
	for i := 0; i < 12; i++ {
		ang := float64(i)*math.Pi*2/12.0 + rng.Float64()*0.3
		rad := (0.10 + rng.Float64()*0.28) * coalW * 0.5
		cx := math.Cos(ang) * rad
		cz := math.Sin(ang) * rad * 0.75
		sz := 0.04 + rng.Float64()*0.035
		target := coal
		if i%2 == 0 {
			target = embers
		}
		mfplAddBox(target, cx-sz, tableY+0.07, cz-sz, cx+sz, tableY+0.07+sz*1.3, cz+sz)
	}
	if cfg.lit {
		mfplAddEmberAndFlames(embers, flames, 0, tableY+0.11, 0, coalW*0.42, math.Min(0.28, H*0.12), rng)
	}

	// Side bellows assembly on the left (-X) feeding the tuyere.
	bX0 := -halfW
	bX1 := -hearthHalfW - 0.03
	bY0 := tableY * 0.58
	bY1 := tableY * 0.94
	if bX1-bX0 > 0.08 {
		// Bellows timber/iron support stand grounded at Y = 0.
		standX := (bX0 + bX1) * 0.5
		mfplAddBox(iron, standX-0.035, 0, -0.14, standX+0.035, bY0, -0.07)
		mfplAddBox(iron, standX-0.035, 0, 0.07, standX+0.035, bY0, 0.14)
		// Pleated leather bellows body.
		mfplAddFrustumBox(leather, bY0, bY1,
			bX0+0.02, bX1-0.02, -0.18, 0.18,
			bX0+0.05, bX1-0.02, -0.14, 0.14)
		// Top & bottom iron-trimmed boards + tuyere pipe into forge wall.
		mfplAddBox(iron, bX0, bY0-0.02, -0.19, bX1, bY0+0.01, 0.19)
		mfplAddBox(iron, bX0, bY1-0.01, -0.15, bX1, bY1+0.02, 0.15)
		mfplAddCylinderAxis(iron,
			math3d.Vec3{X: float32(bX1), Y: float32((bY0 + bY1) * 0.5), Z: 0},
			math3d.Vec3{X: float32(-hearthHalfW + 0.06), Y: float32(tableY + 0.04), Z: 0},
			0.032, 0.024, 10, true, true)
	}

	// Side tongs & hammer rack on the right (+X).
	rX0 := hearthHalfW + 0.03
	rX1 := math.Min(halfW, hearthHalfW+0.26)
	if rX1-rX0 > 0.05 {
		rackY := tableY - 0.06
		mfplAddBox(iron, rX0, rackY, -D*0.32, rX1, rackY+0.03, D*0.32)
		// Hanging forged tongs & poker.
		for ti, tz := range []float64{-D * 0.18, 0.0, D * 0.18} {
			tx := (rX0 + rX1) * 0.55
			toolLen := tableY * (0.58 + float64(ti%2)*0.12)
			mfplAddCylinderY(iron, tx, tz, rackY-toolLen, rackY+0.04, 0.012, 0.012, 8, true, true)
		}
	}

	// Overhead tapered iron chimney hood & flue stack rising to Y = H.
	if cfg.chimney && H > tableY+lipH+0.40 {
		hoodBaseY := tableY + lipH + math.Min(0.55, (H-tableY)*0.32)
		hoodTopY := hoodBaseY + (H-hoodBaseY)*0.48
		// 4 corner iron stanchions supporting the hood.
		stR := 0.024
		for _, sx := range []float64{-hearthHalfW + 0.04, hearthHalfW - 0.04} {
			for _, sz := range []float64{zBack + 0.04, zFront - 0.04} {
				mfplAddCylinderY(iron, sx, sz, tableY+lipH, hoodBaseY+0.03, stR, stR, 8, true, true)
			}
		}
		// Tapered iron smoke hood skirt + pyramid.
		mfplAddBox(iron, -hearthHalfW-0.02, hoodBaseY, zBack-0.02, hearthHalfW+0.02, hoodBaseY+0.08, zFront+0.02)
		flueHalfW := math.Min(0.20, hearthHalfW*0.32)
		flueHalfD := math.Min(0.20, D*0.26)
		mfplAddFrustumBox(iron, hoodBaseY+0.08, hoodTopY,
			-hearthHalfW-0.02, hearthHalfW+0.02, zBack-0.02, zFront+0.02,
			-flueHalfW, flueHalfW, -flueHalfD, flueHalfD)
		// Vertical iron flue stack reaching exact H.
		mfplAddBox(iron, -flueHalfW, hoodTopY, -flueHalfD, flueHalfW, H, flueHalfD)
		mfplAddBox(iron, -flueHalfW-0.025, H-0.045, -flueHalfD-0.025, flueHalfW+0.025, H, flueHalfD+0.025)
	}

	return []*mfplSubmesh{masonry, iron, leather, coal, embers, flames}
}

// --- Style 5: Modern (Contemporary Minimalist Linear Fireplace) ---

func mfplBuildModern(cfg mfplNormalizedOpts, rng *mfplRNG) []*mfplSubmesh {
	surround := mfplNewSubmesh(scenemodel.Material{
		Name:      "modern_slate",
		BaseColor: mfplVec4Color(cfg.stoneColor),
		Roughness: 0.62,
		Metallic:  0.06,
	})
	metal := mfplNewSubmesh(scenemodel.Material{
		Name:      "modern_steel_trim",
		BaseColor: mfplVec4Color(cfg.trimColor),
		Roughness: 0.30,
		Metallic:  0.88,
	})
	interior := mfplNewSubmesh(scenemodel.Material{
		Name:      "modern_firebox_interior",
		BaseColor: math3d.Vec4{X: 0.015, Y: 0.016, Z: 0.018, W: 1.0},
		Roughness: 0.45,
		Metallic:  0.40,
	})
	logsMat, emberMat, flameMat := mfplFireMaterials(cfg)
	logsMat.Name = "modern_pebbles"
	pebbles := mfplNewSubmesh(logsMat)
	embers := mfplNewSubmesh(emberMat)
	flames := mfplNewSubmesh(flameMat)

	W := cfg.width
	H := cfg.height
	D := math.Min(0.55, math.Max(0.34, W*0.24))
	halfW := W * 0.5
	zBack := -D * 0.5
	zFront := D * 0.5

	// Monolithic low-profile hearth bench grounded at Y = 0.
	benchH := math.Min(0.32, H*0.14)
	benchFront := zFront + D*0.28
	mfplAddBox(surround, -halfW, 0, zBack, halfW, benchH, benchFront)
	// Crisp dark recessed toe-kick accent strip.
	mfplAddBox(metal, -halfW+0.01, benchH-0.02, benchFront-0.01, halfW-0.01, benchH, benchFront+0.008)

	// Wide linear firebox surround fascia.
	fasciaTopY := math.Min(H*0.54, math.Max(benchH+0.50, H*0.46))
	if fasciaTopY > H*0.70 {
		fasciaTopY = H * 0.70
	}
	openY0 := benchH + (fasciaTopY-benchH)*0.16
	openY1 := fasciaTopY - (fasciaTopY-benchH)*0.22
	openHalfW := halfW * 0.72
	boxBackZ := zBack + D*0.24

	// Surrounding slate fascia blocks (below, above, left, right, back).
	mfplAddBox(surround, -halfW*0.94, benchH, zBack, halfW*0.94, openY0, zFront)
	mfplAddBox(surround, -halfW*0.94, openY1, zBack, halfW*0.94, fasciaTopY, zFront)
	mfplAddBox(surround, -halfW*0.94, openY0, zBack, -openHalfW, openY1, zFront)
	mfplAddBox(surround, openHalfW, openY0, zBack, halfW*0.94, openY1, zFront)
	mfplAddBox(surround, -openHalfW, openY0, zBack, openHalfW, openY1, boxBackZ)

	// Dark matte recessed firebox interior lining.
	mfplAddBox(interior, -openHalfW+0.01, openY0+0.01, boxBackZ, openHalfW-0.01, openY1-0.01, boxBackZ+0.025)
	mfplAddBox(interior, -openHalfW+0.01, openY0+0.01, boxBackZ+0.025, openHalfW-0.01, openY0+0.03, zFront-0.03)
	mfplAddBox(interior, -openHalfW+0.01, openY1-0.03, boxBackZ+0.025, openHalfW-0.01, openY1-0.01, zFront-0.03)

	// Slim anodized steel bezel trim framing the panoramic window.
	bezel := 0.026
	mfplAddBox(metal, -openHalfW-bezel, openY0-bezel, zFront-0.02, openHalfW+bezel, openY0, zFront+0.015)
	mfplAddBox(metal, -openHalfW-bezel, openY1, zFront-0.02, openHalfW+bezel, openY1+bezel, zFront+0.015)
	mfplAddBox(metal, -openHalfW-bezel, openY0, zFront-0.02, -openHalfW, openY1, zFront+0.015)
	mfplAddBox(metal, openHalfW, openY0, zFront-0.02, openHalfW+bezel, openY1, zFront+0.015)

	// Linear burner media bed: geometric obsidian pebbles + glowing ember line + ribbon flames.
	burnerZ := (boxBackZ + zFront) * 0.52
	burnerHalfW := openHalfW * 0.86
	mfplAddBox(embers, -burnerHalfW, openY0+0.03, burnerZ-0.045, burnerHalfW, openY0+0.065, burnerZ+0.045)

	numPebbles := 14
	for i := 0; i < numPebbles; i++ {
		t := (float64(i) + 0.5) / float64(numPebbles)
		px := -burnerHalfW + 2*burnerHalfW*t + (rng.Float64()*2-1)*0.015
		pz := burnerZ + (rng.Float64()*2-1)*0.055
		pr := 0.022 + rng.Float64()*0.014
		mfplAddBox(pebbles, px-pr, openY0+0.03, pz-pr, px+pr, openY0+0.03+pr*1.1, pz+pr)
	}

	if cfg.lit {
		ribbonCount := 9
		maxFlameH := math.Min(0.18, (openY1-openY0)*0.48)
		for i := 0; i < ribbonCount; i++ {
			t := (float64(i) + 0.5) / float64(ribbonCount)
			fx := -burnerHalfW*0.88 + 2*burnerHalfW*0.88*t
			fh := maxFlameH * (0.65 + 0.35*math.Sin(t*math.Pi) + (rng.Float64()*2-1)*0.12)
			fw := (burnerHalfW * 1.4) / float64(ribbonCount) * 0.36
			mfplAddFrustumBox(flames, openY0+0.06, openY0+0.06+fh,
				fx-fw, fx+fw, burnerZ-0.022, burnerZ+0.022,
				fx-fw*0.2, fx+fw*0.2, burnerZ-0.006, burnerZ+0.006)
		}
	}

	// Minimalist vertical architectural chimney chase rising to Y = H.
	if cfg.chimney && H > fasciaTopY+0.05 {
		chaseHalfW := halfW * 0.84
		chaseFrontZ := zFront * 0.90
		// Shadow-gap trim reveal between surround and chase.
		gapH := 0.025
		mfplAddBox(metal, -chaseHalfW+0.02, fasciaTopY, zBack, chaseHalfW-0.02, fasciaTopY+gapH, chaseFrontZ-0.02)
		mfplAddBox(surround, -chaseHalfW, fasciaTopY+gapH, zBack, chaseHalfW, H, chaseFrontZ)
	}

	return []*mfplSubmesh{surround, metal, interior, pebbles, embers, flames}
}

// --- Shared fire, grate, and log builders ---

func mfplAddLogGrateAndFire(iron, logs, embers, flames *mfplSubmesh, width, floorY, centerZ, depth float64, lit bool, rng *mfplRNG) {
	halfW := width * 0.5
	grateY := floorY + 0.08
	z0 := centerZ - depth*0.42
	z1 := centerZ + depth*0.42

	// Twin iron andirons (firedogs) with front posts & spherical finials.
	for _, side := range []float64{-1, 1} {
		ax := side * halfW * 0.72
		mfplAddBox(iron, ax-0.02, floorY, z0, ax+0.02, grateY, z1+0.06)
		mfplAddCylinderY(iron, ax, z1+0.04, floorY, grateY+0.16, 0.022, 0.018, 10, true, true)
		mfplAddSphere(iron, ax, grateY+0.185, z1+0.04, 0.032, 10, 6)
	}
	// Cross grate bars.
	for i := 0; i < 4; i++ {
		t := float64(i) / 3.0
		gz := z0 + (z1-z0)*t
		mfplAddBox(iron, -halfW*0.86, grateY-0.012, gz-0.012, halfW*0.86, grateY+0.012, gz+0.012)
	}

	// Ash/ember bed beneath the grate.
	mfplAddFrustumBox(embers, floorY, floorY+0.055,
		-halfW*0.76, halfW*0.76, z0, z1,
		-halfW*0.52, halfW*0.52, z0+0.04, z1-0.04)

	// Stacked charred firewood logs resting on the grate.
	logR := math.Min(0.052, width*0.075)
	logLen := width * 0.74
	y1 := grateY + logR*0.95
	mfplAddCylinderAxis(logs,
		math3d.Vec3{X: float32(-logLen * 0.48), Y: float32(y1), Z: float32(centerZ - 0.05)},
		math3d.Vec3{X: float32(logLen * 0.48), Y: float32(y1 + 0.01), Z: float32(centerZ - 0.03)},
		logR, logR*0.92, 10, true, true)
	mfplAddCylinderAxis(logs,
		math3d.Vec3{X: float32(-logLen * 0.44), Y: float32(y1), Z: float32(centerZ + 0.055)},
		math3d.Vec3{X: float32(logLen * 0.46), Y: float32(y1 + 0.015), Z: float32(centerZ + 0.04)},
		logR*0.95, logR*0.88, 10, true, true)
	// Angled top log.
	mfplAddCylinderAxis(logs,
		math3d.Vec3{X: float32(-logLen * 0.34), Y: float32(y1 + logR*0.6), Z: float32(centerZ + 0.04)},
		math3d.Vec3{X: float32(logLen * 0.36), Y: float32(y1 + logR*1.9), Z: float32(centerZ - 0.05)},
		logR*0.88, logR*0.80, 10, true, true)

	if lit {
		mfplAddEmberAndFlames(embers, flames, 0, y1+logR*0.9, centerZ, width*0.44, math.Min(0.32, width*0.42), rng)
	}
}

func mfplAddBasketGrateAndFire(iron, logs, embers, flames *mfplSubmesh, width, floorY, centerZ, depth float64, lit bool, rng *mfplRNG) {
	halfW := width * 0.5
	grateY := floorY + 0.09
	z0 := centerZ - depth*0.40
	z1 := centerZ + depth*0.40

	// Cast-iron basket legs & cradle.
	for _, sx := range []float64{-halfW * 0.78, halfW * 0.78} {
		for _, sz := range []float64{z0, z1} {
			mfplAddBox(iron, sx-0.018, floorY, sz-0.018, sx+0.018, grateY+0.12, sz+0.018)
		}
	}
	mfplAddBox(iron, -halfW*0.82, grateY-0.015, z0, halfW*0.82, grateY+0.015, z1)
	// Vertical front basket bars.
	for i := 0; i < 6; i++ {
		t := float64(i) / 5.0
		bx := -halfW*0.76 + (halfW*1.52)*t
		mfplAddBox(iron, bx-0.01, grateY, z1-0.015, bx+0.01, grateY+0.13, z1+0.015)
	}
	mfplAddBox(iron, -halfW*0.82, grateY+0.11, z1-0.018, halfW*0.82, grateY+0.135, z1+0.018)

	// Coals/logs & glowing core.
	mfplAddFrustumBox(embers, grateY+0.015, grateY+0.09,
		-halfW*0.72, halfW*0.72, z0+0.02, z1-0.02,
		-halfW*0.50, halfW*0.50, z0+0.05, z1-0.05)

	logR := math.Min(0.042, width*0.07)
	mfplAddCylinderAxis(logs,
		math3d.Vec3{X: float32(-halfW * 0.62), Y: float32(grateY + 0.08), Z: float32(centerZ)},
		math3d.Vec3{X: float32(halfW * 0.62), Y: float32(grateY + 0.11), Z: float32(centerZ - 0.02)},
		logR, logR*0.9, 10, true, true)

	if lit {
		mfplAddEmberAndFlames(embers, flames, 0, grateY+0.10, centerZ, width*0.42, math.Min(0.28, width*0.40), rng)
	}
}

func mfplAddEmberAndFlames(embers, flames *mfplSubmesh, cx, baseY, cz, spanW, maxH float64, rng *mfplRNG) {
	// Glowing ember chunks along the fire core.
	for i := 0; i < 5; i++ {
		t := (float64(i) - 2.0) / 2.5
		ex := cx + t*spanW*0.55 + (rng.Float64()*2-1)*0.02
		ez := cz + (rng.Float64()*2-1)*0.04
		er := 0.025 + rng.Float64()*0.018
		mfplAddBox(embers, ex-er, baseY-0.02, ez-er, ex+er, baseY+er*1.1, ez+er)
	}

	// Stylized sculpted multi-tongue flame cluster (tapered frustum tongues).
	tongues := 5
	for i := 0; i < tongues; i++ {
		t := (float64(i) - float64(tongues-1)*0.5) / (float64(tongues) * 0.5)
		fx := cx + t*spanW*0.48 + (rng.Float64()*2-1)*0.015
		fz := cz + (rng.Float64()*2-1)*0.03
		centerBoost := 1.0 - 0.35*math.Abs(t)
		fh := maxH * centerBoost * (0.80 + rng.Float64()*0.30)
		fw := math.Max(0.032, spanW*0.16*centerBoost)
		leanX := (rng.Float64()*2 - 1) * fw * 0.45
		mfplAddFrustumBox(flames, baseY, baseY+fh,
			fx-fw, fx+fw, fz-fw*0.7, fz+fw*0.7,
			fx+leanX-fw*0.14, fx+leanX+fw*0.14, fz-fw*0.12, fz+fw*0.12)
	}
}

// --- Submesh & watertight geometry primitives ---

type mfplSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mfplNewSubmesh(mat scenemodel.Material) *mfplSubmesh {
	return &mfplSubmesh{material: mat}
}

func (sm *mfplSubmesh) AddVertex(pos, norm math3d.Vec3, uv math3d.Vec2) uint32 {
	nx, ny, nz := mfplNormalize3(float64(norm.X), float64(norm.Y), float64(norm.Z))
	idx := uint32(len(sm.positions))
	sm.positions = append(sm.positions, pos)
	sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	sm.uvs = append(sm.uvs, uv)
	return idx
}

// mfplAddQuad appends a flat-shaded quad oriented so its geometric normal aligns with wantN.
func mfplAddQuad(sm *mfplSubmesh, p0, p1, p2, p3, wantN math3d.Vec3) {
	e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
	gn := math3d.Vec3{
		X: e1.Y*e2.Z - e1.Z*e2.Y,
		Y: e1.Z*e2.X - e1.X*e2.Z,
		Z: e1.X*e2.Y - e1.Y*e2.X,
	}
	dot := gn.X*wantN.X + gn.Y*wantN.Y + gn.Z*wantN.Z
	if dot < 0 {
		p1, p3 = p3, p1
		gn = math3d.Vec3{X: -gn.X, Y: -gn.Y, Z: -gn.Z}
	}
	nx, ny, nz := mfplNormalize3(float64(gn.X), float64(gn.Y), float64(gn.Z))
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

	i0 := sm.AddVertex(p0, n, math3d.Vec2{X: 0, Y: 0})
	i1 := sm.AddVertex(p1, n, math3d.Vec2{X: 1, Y: 0})
	i2 := sm.AddVertex(p2, n, math3d.Vec2{X: 1, Y: 1})
	i3 := sm.AddVertex(p3, n, math3d.Vec2{X: 0, Y: 1})
	sm.indices = append(sm.indices, i0, i1, i2, i0, i2, i3)
}

func mfplAddBox(sm *mfplSubmesh, minX, minY, minZ, maxX, maxY, maxZ float64) {
	if maxX <= minX+1e-6 || maxY <= minY+1e-6 || maxZ <= minZ+1e-6 {
		return
	}
	x0, y0, z0 := float32(minX), float32(minY), float32(minZ)
	x1, y1, z1 := float32(maxX), float32(maxY), float32(maxZ)

	p000 := math3d.Vec3{X: x0, Y: y0, Z: z0}
	p100 := math3d.Vec3{X: x1, Y: y0, Z: z0}
	p110 := math3d.Vec3{X: x1, Y: y1, Z: z0}
	p010 := math3d.Vec3{X: x0, Y: y1, Z: z0}
	p001 := math3d.Vec3{X: x0, Y: y0, Z: z1}
	p101 := math3d.Vec3{X: x1, Y: y0, Z: z1}
	p111 := math3d.Vec3{X: x1, Y: y1, Z: z1}
	p011 := math3d.Vec3{X: x0, Y: y1, Z: z1}

	mfplAddQuad(sm, p001, p101, p111, p011, math3d.Vec3{Z: 1})  // +Z front
	mfplAddQuad(sm, p100, p000, p010, p110, math3d.Vec3{Z: -1}) // -Z back
	mfplAddQuad(sm, p101, p100, p110, p111, math3d.Vec3{X: 1})  // +X right
	mfplAddQuad(sm, p000, p001, p011, p010, math3d.Vec3{X: -1}) // -X left
	mfplAddQuad(sm, p011, p111, p110, p010, math3d.Vec3{Y: 1})  // +Y top
	mfplAddQuad(sm, p000, p100, p101, p001, math3d.Vec3{Y: -1}) // -Y bottom
}

func mfplAddFrustumBox(sm *mfplSubmesh, y0, y1, x0Min, x0Max, z0Min, z0Max, x1Min, x1Max, z1Min, z1Max float64) {
	if y1 <= y0+1e-6 {
		return
	}
	b00 := math3d.Vec3{X: float32(x0Min), Y: float32(y0), Z: float32(z0Min)}
	b10 := math3d.Vec3{X: float32(x0Max), Y: float32(y0), Z: float32(z0Min)}
	b11 := math3d.Vec3{X: float32(x0Max), Y: float32(y0), Z: float32(z0Max)}
	b01 := math3d.Vec3{X: float32(x0Min), Y: float32(y0), Z: float32(z0Max)}

	t00 := math3d.Vec3{X: float32(x1Min), Y: float32(y1), Z: float32(z1Min)}
	t10 := math3d.Vec3{X: float32(x1Max), Y: float32(y1), Z: float32(z1Min)}
	t11 := math3d.Vec3{X: float32(x1Max), Y: float32(y1), Z: float32(z1Max)}
	t01 := math3d.Vec3{X: float32(x1Min), Y: float32(y1), Z: float32(z1Max)}

	mfplAddQuad(sm, b01, b11, t11, t01, math3d.Vec3{Z: 1})  // +Z
	mfplAddQuad(sm, b10, b00, t00, t10, math3d.Vec3{Z: -1}) // -Z
	mfplAddQuad(sm, b11, b10, t10, t11, math3d.Vec3{X: 1})  // +X
	mfplAddQuad(sm, b00, b01, t01, t00, math3d.Vec3{X: -1}) // -X
	mfplAddQuad(sm, t01, t11, t10, t00, math3d.Vec3{Y: 1})  // +Y
	mfplAddQuad(sm, b00, b10, b11, b01, math3d.Vec3{Y: -1}) // -Y
}

func mfplAddCylinderY(sm *mfplSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if y1 <= y0+1e-6 || segs < 3 {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(ca * nr), Y: float32(ny), Z: float32(sa * nr)}
		ring0[i] = sm.AddVertex(
			math3d.Vec3{X: float32(cx + ca*r0), Y: float32(y0), Z: float32(cz + sa*r0)},
			n, math3d.Vec2{X: float32(u), Y: 0})
		ring1[i] = sm.AddVertex(
			math3d.Vec3{X: float32(cx + ca*r1), Y: float32(y1), Z: float32(cz + sa*r1)},
			n, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		// Outward winding around +Y with X=cos, Z=sin (clockwise from +Y): (ring0[i], ring1[i], ring1[i+1])
		sm.indices = append(sm.indices, ring0[i], ring1[i], ring1[i+1], ring0[i], ring1[i+1], ring0[i+1])
	}

	if capTop && r1 > 1e-6 {
		center := sm.AddVertex(math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}, math3d.Vec3{Y: 1}, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = sm.AddVertex(
				math3d.Vec3{X: float32(cx + ca*r1), Y: float32(y1), Z: float32(cz + sa*r1)},
				math3d.Vec3{Y: 1}, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.indices = append(sm.indices, center, rim[next], rim[i])
		}
	}
	if capBottom && r0 > 1e-6 {
		center := sm.AddVertex(math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}, math3d.Vec3{Y: -1}, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rim[i] = sm.AddVertex(
				math3d.Vec3{X: float32(cx + ca*r0), Y: float32(y0), Z: float32(cz + sa*r0)},
				math3d.Vec3{Y: -1}, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.indices = append(sm.indices, center, rim[i], rim[next])
		}
	}
}

func mfplAddCylinderAxis(sm *mfplSubmesh, p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	axisLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if axisLen < 1e-6 || segs < 3 {
		return
	}
	ax, ay, az := dx/axisLen, dy/axisLen, dz/axisLen

	// Build orthonormal basis (u, v, axis) where u x v = axis.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mfplNormalize3(
		refY*az-refZ*ay,
		refZ*ax-refX*az,
		refX*ay-refY*ax,
	)
	vx, vy, vz := mfplNormalize3(
		ay*uz-az*uy,
		az*ux-ax*uz,
		ax*uy-ay*ux,
	)

	dr := r0 - r1
	slopeLen := math.Hypot(axisLen, dr)
	na := dr / slopeLen
	nr := axisLen / slopeLen

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*ux + sa*vx
		ry := ca*uy + sa*vy
		rz := ca*uz + sa*vz
		n := math3d.Vec3{
			X: float32(rx*nr + ax*na),
			Y: float32(ry*nr + ay*na),
			Z: float32(rz*nr + az*na),
		}
		ring0[i] = sm.AddVertex(math3d.Vec3{
			X: float32(float64(p0.X) + rx*r0),
			Y: float32(float64(p0.Y) + ry*r0),
			Z: float32(float64(p0.Z) + rz*r0),
		}, n, math3d.Vec2{X: float32(u), Y: 0})
		ring1[i] = sm.AddVertex(math3d.Vec3{
			X: float32(float64(p1.X) + rx*r1),
			Y: float32(float64(p1.Y) + ry*r1),
			Z: float32(float64(p1.Z) + rz*r1),
		}, n, math3d.Vec2{X: float32(u), Y: 1})
	}
	for i := 0; i < segs; i++ {
		// Since u x v = axis, angle advances CCW around +axis -> outward winding is (ring0[i], ring0[i+1], ring1[i+1]).
		sm.indices = append(sm.indices, ring0[i], ring0[i+1], ring1[i+1], ring0[i], ring1[i+1], ring1[i])
	}

	if cap1 && r1 > 1e-6 {
		n := math3d.Vec3{X: float32(ax), Y: float32(ay), Z: float32(az)}
		center := sm.AddVertex(p1, n, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx, ry, rz := ca*ux+sa*vx, ca*uy+sa*vy, ca*uz+sa*vz
			rim[i] = sm.AddVertex(math3d.Vec3{
				X: float32(float64(p1.X) + rx*r1),
				Y: float32(float64(p1.Y) + ry*r1),
				Z: float32(float64(p1.Z) + rz*r1),
			}, n, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.indices = append(sm.indices, center, rim[i], rim[next])
		}
	}
	if cap0 && r0 > 1e-6 {
		n := math3d.Vec3{X: float32(-ax), Y: float32(-ay), Z: float32(-az)}
		center := sm.AddVertex(p0, n, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx, ry, rz := ca*ux+sa*vx, ca*uy+sa*vy, ca*uz+sa*vz
			rim[i] = sm.AddVertex(math3d.Vec3{
				X: float32(float64(p0.X) + rx*r0),
				Y: float32(float64(p0.Y) + ry*r0),
				Z: float32(float64(p0.Z) + rz*r0),
			}, n, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			sm.indices = append(sm.indices, center, rim[next], rim[i])
		}
	}
}

func mfplAddLatheY(sm *mfplSubmesh, cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	for k := 0; k+1 < len(profile); k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		mfplAddCylinderY(sm, cx, cz, y0, y1, r0, r1, segs, capBottom && k == 0, capTop && k == len(profile)-2)
	}
}

func mfplAddSphere(sm *mfplSubmesh, cx, cy, cz, r float64, segs, rings int) {
	if r <= 1e-6 || segs < 4 || rings < 3 {
		return
	}
	profile := make([][2]float64, rings+1)
	for i := 0; i <= rings; i++ {
		t := float64(i) / float64(rings)
		phi := (t - 0.5) * math.Pi
		rad := math.Max(1e-4, math.Cos(phi)*r)
		py := cy + math.Sin(phi)*r
		profile[i] = [2]float64{rad, py}
	}
	mfplAddLatheY(sm, cx, cz, profile, segs, true, true)
}

// --- PRNG, color, math, and atomic I/O helpers ---

type mfplRNG struct {
	state uint64
}

func mfplNewRNG(seed int64) *mfplRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfplRNG{state: s}
}

func (r *mfplRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfplRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mfplNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mfplVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mfplCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfplCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfplCleanZero(v[0]), mfplCleanZero(v[1]), mfplCleanZero(v[2])}
}

func mfplIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfplParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mfplSRGBToLinear(float64(r) / 255.0),
		mfplSRGBToLinear(float64(g) / 255.0),
		mfplSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mfplSRGBToLinear(c float64) float64 {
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

func mfplWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshfireplace-*.tmp")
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
