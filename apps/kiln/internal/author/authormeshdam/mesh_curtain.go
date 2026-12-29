package authormeshdam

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
	mctnDefaultStyle      = "drapes"
	mctnDefaultWidth      = 2.0
	mctnDefaultHeight     = 2.4
	mctnDefaultOpen       = 0.35
	mctnDefaultFolds      = 7
	mctnDefaultRod        = true
	mctnDefaultWind       = 0.25
	mctnDefaultClothColor = "#8b2332"
	mctnDefaultRodColor   = "#3b342d"
	mctnDefaultTrimColor  = "#d4af37"
	mctnDefaultSeed       = int64(42)

	mctnMinFolds = 3
	mctnMaxFolds = 16
)

// MeshCurtainOptions configures BuildMeshCurtain and WriteMeshCurtainGLB.
type MeshCurtainOptions struct {
	Style      string
	Width      float64
	Height     float64
	Open       float64
	Folds      int
	Rod        bool
	Wind       float64
	ClothColor string
	RodColor   string
	TrimColor  string
	Seed       int64
}

// DefaultMeshCurtainOptions returns the default procedural curtain generator options.
func DefaultMeshCurtainOptions() MeshCurtainOptions {
	return MeshCurtainOptions{
		Style:      mctnDefaultStyle,
		Width:      mctnDefaultWidth,
		Height:     mctnDefaultHeight,
		Open:       mctnDefaultOpen,
		Folds:      mctnDefaultFolds,
		Rod:        mctnDefaultRod,
		Wind:       mctnDefaultWind,
		ClothColor: mctnDefaultClothColor,
		RodColor:   mctnDefaultRodColor,
		TrimColor:  mctnDefaultTrimColor,
		Seed:       mctnDefaultSeed,
	}
}

// MeshCurtainReport summarizes a BuildMeshCurtain or WriteMeshCurtainGLB run.
type MeshCurtainReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Folds     int        `json:"folds"`
	Rod       bool       `json:"rod"`
	Wind      float64    `json:"wind"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mctnNormalizedOpts struct {
	style      string
	width      float64
	height     float64
	open       float64
	folds      int
	rod        bool
	wind       float64
	clothColor [3]float64
	rodColor   [3]float64
	trimColor  [3]float64
	seed       int64
}

func mctnNormalizeOptions(opts MeshCurtainOptions) (mctnNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mctnDefaultStyle
	}
	switch style {
	case "drapes", "tieback", "stage", "blinds", "sheer":
	default:
		return mctnNormalizedOpts{}, fmt.Errorf("gen mesh curtain: unsupported style %q (want drapes, tieback, stage, blinds, or sheer)", opts.Style)
	}

	if !mctnIsFinite(opts.Width) || opts.Width <= 0 {
		return mctnNormalizedOpts{}, fmt.Errorf("gen mesh curtain: width must be finite and > 0, got %v", opts.Width)
	}
	if !mctnIsFinite(opts.Height) || opts.Height <= 0 {
		return mctnNormalizedOpts{}, fmt.Errorf("gen mesh curtain: height must be finite and > 0, got %v", opts.Height)
	}
	if !mctnIsFinite(opts.Open) || opts.Open < 0 || opts.Open > 1 {
		return mctnNormalizedOpts{}, fmt.Errorf("gen mesh curtain: open must be in [0, 1], got %v", opts.Open)
	}
	if opts.Folds < mctnMinFolds || opts.Folds > mctnMaxFolds {
		return mctnNormalizedOpts{}, fmt.Errorf("gen mesh curtain: folds must be in [%d, %d], got %d", mctnMinFolds, mctnMaxFolds, opts.Folds)
	}
	if !mctnIsFinite(opts.Wind) || opts.Wind < 0 || opts.Wind > 1 {
		return mctnNormalizedOpts{}, fmt.Errorf("gen mesh curtain: wind must be in [0, 1], got %v", opts.Wind)
	}

	clothHex := strings.TrimSpace(opts.ClothColor)
	if clothHex == "" {
		clothHex = mctnDefaultClothColor
	}
	clothColor, err := mctnParseHexRGBLinear(clothHex)
	if err != nil {
		return mctnNormalizedOpts{}, diag.Usagef("-cloth-color: %v", err)
	}

	rodHex := strings.TrimSpace(opts.RodColor)
	if rodHex == "" {
		rodHex = mctnDefaultRodColor
	}
	rodColor, err := mctnParseHexRGBLinear(rodHex)
	if err != nil {
		return mctnNormalizedOpts{}, diag.Usagef("-rod-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = mctnDefaultTrimColor
	}
	trimColor, err := mctnParseHexRGBLinear(trimHex)
	if err != nil {
		return mctnNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	return mctnNormalizedOpts{
		style:      style,
		width:      opts.Width,
		height:     opts.Height,
		open:       opts.Open,
		folds:      opts.Folds,
		rod:        opts.Rod,
		wind:       opts.Wind,
		clothColor: clothColor,
		rodColor:   rodColor,
		trimColor:  trimColor,
		seed:       opts.Seed,
	}, nil
}

// BuildMeshCurtain constructs a deterministic procedural curtain scene model according to opts.
func BuildMeshCurtain(opts MeshCurtainOptions) (*scenemodel.Built, MeshCurtainReport, error) {
	cfg, err := mctnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCurtainReport{}, err
	}

	rng := mctnNewRNG(cfg.seed)
	clothBuf := &mctnMeshBuf{}
	rodBuf := &mctnMeshBuf{}
	trimBuf := &mctnMeshBuf{}

	switch cfg.style {
	case "drapes":
		mctnBuildDrapes(cfg, rng, clothBuf, rodBuf, trimBuf)
	case "tieback":
		mctnBuildTieback(cfg, rng, clothBuf, rodBuf, trimBuf)
	case "stage":
		mctnBuildStage(cfg, rng, clothBuf, rodBuf, trimBuf)
	case "blinds":
		mctnBuildBlinds(cfg, rng, clothBuf, rodBuf, trimBuf)
	case "sheer":
		mctnBuildSheer(cfg, rng, clothBuf, rodBuf, trimBuf)
	}

	clothMat, rodMat, trimMat := mctnBuildMaterials(cfg)

	var parts []scenemodel.Part
	appendPart := func(buf *mctnMeshBuf, mat scenemodel.Material) {
		if len(buf.positions) == 0 || len(buf.indices) == 0 {
			return
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: buf.positions,
				Normals:   buf.normals,
				UVs:       buf.uvs,
				Indices:   authorwinding.FaceOutward(buf.positions, buf.normals, buf.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	appendPart(clothBuf, clothMat)
	appendPart(rodBuf, rodMat)
	appendPart(trimBuf, trimMat)

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		pMin, pMax := mctnComputeBounds(p.Mesh.Positions)
		for k := 0; k < 3; k++ {
			if pMin[k] < bMin[k] {
				bMin[k] = pMin[k]
			}
			if pMax[k] > bMax[k] {
				bMax[k] = pMax[k]
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("curtain")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCurtainReport{}, fmt.Errorf("gen mesh curtain: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"curtain": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "curtain",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshCurtainReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Height:    cfg.height,
		Open:      cfg.open,
		Folds:     cfg.folds,
		Rod:       cfg.rod,
		Wind:      cfg.wind,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mctnCleanVec3(bMin),
		BoundsMax: mctnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCurtainGLB generates a procedural curtain mesh and writes it atomically to outPath.
func WriteMeshCurtainGLB(outPath string, opts MeshCurtainOptions) (MeshCurtainReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCurtainReport{}, errors.New("gen mesh curtain: output path is required")
	}

	built, rep, err := BuildMeshCurtain(opts)
	if err != nil {
		return MeshCurtainReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCurtainReport{}, fmt.Errorf("gen mesh curtain: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCurtainReport{}, fmt.Errorf("gen mesh curtain: mkdir: %w", err)
	}
	if err := mctnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCurtainReport{}, fmt.Errorf("gen mesh curtain: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mctnBuildMaterials(cfg mctnNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	clothRough := float32(0.88)
	clothMetal := float32(0.0)
	clothAlpha := float32(1.0)
	clothAlphaMode := render3d.AlphaOpaque

	switch cfg.style {
	case "blinds":
		clothRough = 0.42
		clothMetal = 0.15
	case "sheer":
		clothRough = 0.80
		clothMetal = 0.0
		clothAlpha = 0.55
		clothAlphaMode = render3d.AlphaBlend
	case "stage", "tieback":
		clothRough = 0.92
		clothMetal = 0.0
	}

	clothMat := scenemodel.Material{
		Name: "curtain_cloth",
		BaseColor: math3d.Vec4{
			X: float32(cfg.clothColor[0]),
			Y: float32(cfg.clothColor[1]),
			Z: float32(cfg.clothColor[2]),
			W: clothAlpha,
		},
		Roughness:   clothRough,
		Metallic:    clothMetal,
		IOR:         1.5,
		AlphaMode:   clothAlphaMode,
		DoubleSided: true,
	}

	rodMat := scenemodel.Material{
		Name: "curtain_rod",
		BaseColor: math3d.Vec4{
			X: float32(cfg.rodColor[0]),
			Y: float32(cfg.rodColor[1]),
			Z: float32(cfg.rodColor[2]),
			W: 1.0,
		},
		Roughness:   0.28,
		Metallic:    0.82,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaOpaque,
		DoubleSided: false,
	}

	trimMat := scenemodel.Material{
		Name: "curtain_trim",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trimColor[0]),
			Y: float32(cfg.trimColor[1]),
			Z: float32(cfg.trimColor[2]),
			W: 1.0,
		},
		Roughness:   0.38,
		Metallic:    0.45,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaOpaque,
		DoubleSided: true,
	}

	return clothMat, rodMat, trimMat
}

// mctnPanelParams configures a pleated cloth panel hanging along Y in [yBottom, yTop].
type mctnPanelParams struct {
	xOuter       float64
	xInner       float64
	yBottom      float64
	yTop         float64
	zCenter      float64
	folds        int
	ampBase      float64
	wind         float64
	cinchActive  bool
	cinchV       float64
	cinchSigma   float64
	cinchPull    float64 // fraction of panel width pulled toward xOuter at cinchV
	stageSwag    float64 // diagonal draw-up pull on inner edge
	phaseOffset  float64
	organicAmp   float64
	organicFreq  float64
	organicPhase float64
}

func mctnBuildPleatedPanel(buf *mctnMeshBuf, p mctnPanelParams, addRings bool, ringBuf *mctnMeshBuf, rodY, rodR float64) {
	uSteps := p.folds * 8
	if uSteps < 24 {
		uSteps = 24
	}
	if uSteps > 128 {
		uSteps = 128
	}
	vSteps := 28

	// Ensure left-to-right ordering so front face normals point +Z.
	xLeft := p.xOuter
	xRight := p.xInner
	innerAtRight := true
	if xLeft > xRight {
		xLeft, xRight = xRight, xLeft
		innerAtRight = false
	}
	spanX := xRight - xLeft
	spanY := p.yTop - p.yBottom

	positions := make([][3]float64, (vSteps+1)*(uSteps+1))
	uvs := make([][2]float64, (vSteps+1)*(uSteps+1))

	for iv := 0; iv <= vSteps; iv++ {
		v := float64(iv) / float64(vSteps) // 0 at hem, 1 at top header
		y := p.yBottom + v*spanY

		// Gravity softens folds slightly near the hem and tightens near header.
		foldScale := 0.85 + 0.30*(1.0-v)
		cinchFactor := 0.0
		if p.cinchActive {
			dv := (v - p.cinchV) / p.cinchSigma
			cinchFactor = math.Exp(-dv * dv)
			foldScale *= (1.0 + 0.45*cinchFactor)
		}

		// Gentle outward wind billow peaking in mid-lower body, zero at top rod.
		windEnv := math.Sin(math.Pi*v) * (0.35 + 0.65*(1.0-v))
		if iv == 0 {
			windEnv = 0.25
		}
		if iv == vSteps {
			windEnv = 0.0
		}

		for iu := 0; iu <= uSteps; iu++ {
			u := float64(iu) / float64(uSteps) // 0 at left edge, 1 at right edge

			// Normalized distance from outer edge (0 at outer edge, 1 at inner edge).
			innerT := u
			if !innerAtRight {
				innerT = 1.0 - u
			}

			// Base X position.
			x := xLeft + u*spanX

			// Tieback cinch pulls cloth toward outer edge around cinchV, flaring back out at hem.
			if p.cinchActive {
				pull := p.cinchPull * cinchFactor * spanX * math.Pow(innerT, 0.85)
				if innerAtRight {
					x -= pull
				} else {
					x += pull
				}
			}

			// Stage diagonal draw-up pull on inner edge.
			yVert := y
			if p.stageSwag > 0 && iv > 0 && iv < vSteps {
				pullX := p.stageSwag * spanX * 0.38 * math.Sin(math.Pi*v) * math.Pow(innerT, 1.35)
				if innerAtRight {
					x -= pullX
				} else {
					x += pullX
				}
			}

			// Primary sinusoidal vertical pleats + subtle organic secondary wave.
			angle := u*float64(p.folds)*2.0*math.Pi + p.phaseOffset
			organic := p.organicAmp * math.Sin(u*p.organicFreq*2.0*math.Pi+p.organicPhase+v*1.4)
			pleatZ := p.ampBase * foldScale * (math.Sin(angle) + organic)

			// Forward billow from wind.
			billowZ := p.wind * 0.22 * spanY * 0.35 * windEnv * (0.4 + 0.6*math.Sin(math.Pi*u))

			// Slight forward flare at cinch waist so tieback cord wraps cleanly.
			cinchZ := 0.0
			if p.cinchActive {
				cinchZ = p.ampBase * 0.35 * cinchFactor * math.Sin(math.Pi*u)
			}

			z := p.zCenter + pleatZ + billowZ + cinchZ

			idx := iv*(uSteps+1) + iu
			positions[idx] = [3]float64{x, yVert, z}
			uvs[idx] = [2]float64{u, v}
		}
	}

	mctnAddGridMesh(buf, positions, uvs, uSteps, vSteps)

	// Add curtain rings threaded along the rod above pleat crests.
	if addRings && ringBuf != nil && p.folds >= 2 {
		ringCount := p.folds + 1
		ringR := rodR * 1.48
		ringTube := math.Max(rodR*0.24, 0.0035)
		for i := 0; i < ringCount; i++ {
			t := float64(i) / float64(ringCount-1)
			rx := xLeft + (0.04+0.92*t)*spanX
			mctnAddTorusX(ringBuf, [3]float64{rx, rodY, p.zCenter}, ringR, ringTube, 14, 8)
		}
	}
}

// mctnBuildDrapes builds twin pleated window curtains with optional finial rod, brackets, and rings.
func mctnBuildDrapes(cfg mctnNormalizedOpts, rng *mctnRNG, clothBuf, rodBuf, trimBuf *mctnMeshBuf) {
	w, h := cfg.width, cfg.height
	rodR := mctnClamp(math.Min(w, h)*0.011, 0.012, 0.026)
	ringDrop := rodR * 1.55
	yTop := h - ringDrop
	if !cfg.rod {
		yTop = h
	}

	halfW := w * 0.5
	minPanelFrac := 0.24
	panelFrac := 1.0 - cfg.open*(1.0-minPanelFrac)
	panelW := halfW * panelFrac
	gapHalf := 0.004
	if cfg.open == 0 && panelW > gapHalf*2 {
		panelW -= gapHalf
	}

	// Deeper pleats as the curtain is gathered open.
	amp := mctnClamp(w*0.022*(1.0+0.65*cfg.open), 0.018, 0.095)

	leftP := mctnPanelParams{
		xOuter:       -halfW,
		xInner:       -halfW + panelW,
		yBottom:      0,
		yTop:         yTop,
		zCenter:      0,
		folds:        cfg.folds,
		ampBase:      amp,
		wind:         cfg.wind * 0.25,
		phaseOffset:  rng.FloatRange(-0.25, 0.25),
		organicAmp:   0.14,
		organicFreq:  float64(cfg.folds)*0.45 + 0.7,
		organicPhase: rng.FloatRange(0, 2*math.Pi),
	}
	rightP := mctnPanelParams{
		xOuter:       halfW,
		xInner:       halfW - panelW,
		yBottom:      0,
		yTop:         yTop,
		zCenter:      0,
		folds:        cfg.folds,
		ampBase:      amp,
		wind:         cfg.wind * 0.25,
		phaseOffset:  rng.FloatRange(-0.25, 0.25),
		organicAmp:   0.14,
		organicFreq:  float64(cfg.folds)*0.45 + 0.7,
		organicPhase: rng.FloatRange(0, 2*math.Pi),
	}

	mctnBuildPleatedPanel(clothBuf, leftP, cfg.rod, rodBuf, h, rodR)
	mctnBuildPleatedPanel(clothBuf, rightP, cfg.rod, rodBuf, h, rodR)

	if cfg.rod {
		mctnBuildCurtainRod(rodBuf, trimBuf, w, h, rodR, false)
	}
}

// mctnBuildTieback builds Victorian/castle velvet curtains cinched at mid-height by braided tieback bands.
func mctnBuildTieback(cfg mctnNormalizedOpts, rng *mctnRNG, clothBuf, rodBuf, trimBuf *mctnMeshBuf) {
	w, h := cfg.width, cfg.height
	rodR := mctnClamp(math.Min(w, h)*0.012, 0.014, 0.028)
	ringDrop := rodR * 1.55
	yTop := h - ringDrop
	if !cfg.rod {
		yTop = h
	}

	halfW := w * 0.5
	minPanelFrac := 0.34
	panelFrac := 1.0 - cfg.open*(1.0-minPanelFrac)
	panelW := halfW * panelFrac
	if cfg.open == 0 && panelW > 0.01 {
		panelW -= 0.004
	}

	amp := mctnClamp(w*0.024*(1.0+0.55*cfg.open), 0.02, 0.10)
	cinchV := 0.42
	cinchSigma := 0.19
	cinchPull := 0.48 + 0.22*cfg.open

	leftP := mctnPanelParams{
		xOuter:       -halfW,
		xInner:       -halfW + panelW,
		yBottom:      0,
		yTop:         yTop,
		zCenter:      0,
		folds:        cfg.folds,
		ampBase:      amp,
		wind:         cfg.wind * 0.15,
		cinchActive:  true,
		cinchV:       cinchV,
		cinchSigma:   cinchSigma,
		cinchPull:    cinchPull,
		phaseOffset:  rng.FloatRange(-0.2, 0.2),
		organicAmp:   0.12,
		organicFreq:  float64(cfg.folds)*0.5 + 0.5,
		organicPhase: rng.FloatRange(0, 2*math.Pi),
	}
	rightP := mctnPanelParams{
		xOuter:       halfW,
		xInner:       halfW - panelW,
		yBottom:      0,
		yTop:         yTop,
		zCenter:      0,
		folds:        cfg.folds,
		ampBase:      amp,
		wind:         cfg.wind * 0.15,
		cinchActive:  true,
		cinchV:       cinchV,
		cinchSigma:   cinchSigma,
		cinchPull:    cinchPull,
		phaseOffset:  rng.FloatRange(-0.2, 0.2),
		organicAmp:   0.12,
		organicFreq:  float64(cfg.folds)*0.5 + 0.5,
		organicPhase: rng.FloatRange(0, 2*math.Pi),
	}

	mctnBuildPleatedPanel(clothBuf, leftP, cfg.rod, rodBuf, h, rodR)
	mctnBuildPleatedPanel(clothBuf, rightP, cfg.rod, rodBuf, h, rodR)

	// Braided gold/rope tieback bands and tassels wrapping the cinched waists.
	cinchY := yTop * cinchV
	waistW := panelW * (1.0 - cinchPull*0.85)
	cordR := mctnClamp(math.Min(w, h)*0.010, 0.010, 0.022)
	bandZ := amp * 1.65

	for _, side := range []float64{-1.0, 1.0} {
		cx := side * (halfW - waistW*0.48)
		rx := math.Max(waistW*0.56, cordR*2.5)
		rz := math.Max(bandZ, cordR*2.5)
		mctnAddEllipticBandY(trimBuf, [3]float64{cx, cinchY, 0}, rx, rz, cordR, 24, 10)

		// Wall rosette hook on outer side.
		rosetteX := side * (halfW + cordR*0.6)
		mctnAddCylinderZ(trimBuf, [3]float64{rosetteX, cinchY, -rz * 0.55}, cordR*1.5, cordR*0.8, 12)

		// Hanging braided tassel on inner waist edge.
		tasselX := side * (halfW - waistW*0.95)
		tasselLen := mctnClamp(h*0.065, 0.08, 0.18)
		tasselTop := cinchY - cordR*0.6
		mctnAddCylinderY(trimBuf, [3]float64{tasselX, tasselTop - tasselLen*0.25, rz * 0.35}, cordR*0.55, tasselLen*0.5, 10)
		mctnAddConeFrustumY(trimBuf, [3]float64{tasselX, tasselTop - tasselLen, rz * 0.35}, cordR*1.25, cordR*0.55, tasselLen*0.6, 12)
	}

	if cfg.rod {
		mctnBuildCurtainRod(rodBuf, trimBuf, w, h, rodR, false)
	}
}

// mctnBuildStage builds a grand theater proscenium curtain with scalloped top valance swag and gold trim.
func mctnBuildStage(cfg mctnNormalizedOpts, rng *mctnRNG, clothBuf, rodBuf, trimBuf *mctnMeshBuf) {
	w, h := cfg.width, cfg.height
	rodR := mctnClamp(math.Min(w, h)*0.014, 0.016, 0.032)
	yTop := h - rodR*1.2
	if !cfg.rod {
		yTop = h
	}

	halfW := w * 0.5
	minPanelFrac := 0.22
	panelFrac := 1.0 - cfg.open*(1.0-minPanelFrac)
	panelW := halfW * panelFrac
	if cfg.open == 0 && panelW > 0.01 {
		panelW -= 0.004
	}

	amp := mctnClamp(w*0.028*(1.0+0.6*cfg.open), 0.024, 0.12)

	leftP := mctnPanelParams{
		xOuter:       -halfW,
		xInner:       -halfW + panelW,
		yBottom:      0,
		yTop:         yTop,
		zCenter:      0,
		folds:        cfg.folds,
		ampBase:      amp,
		wind:         cfg.wind * 0.10,
		stageSwag:    cfg.open,
		phaseOffset:  rng.FloatRange(-0.2, 0.2),
		organicAmp:   0.10,
		organicFreq:  float64(cfg.folds)*0.5 + 0.5,
		organicPhase: rng.FloatRange(0, 2*math.Pi),
	}
	rightP := mctnPanelParams{
		xOuter:       halfW,
		xInner:       halfW - panelW,
		yBottom:      0,
		yTop:         yTop,
		zCenter:      0,
		folds:        cfg.folds,
		ampBase:      amp,
		wind:         cfg.wind * 0.10,
		stageSwag:    cfg.open,
		phaseOffset:  rng.FloatRange(-0.2, 0.2),
		organicAmp:   0.10,
		organicFreq:  float64(cfg.folds)*0.5 + 0.5,
		organicPhase: rng.FloatRange(0, 2*math.Pi),
	}

	mctnBuildPleatedPanel(clothBuf, leftP, cfg.rod, rodBuf, h, rodR)
	mctnBuildPleatedPanel(clothBuf, rightP, cfg.rod, rodBuf, h, rodR)

	// Scalloped top proscenium valance swag in front of the main curtains.
	valanceDrop := mctnClamp(h*0.18, 0.20, 0.55)
	valanceZ := amp*1.45 + 0.025
	scallops := 3
	if w >= 3.2 {
		scallops = 5
	}
	uSteps := scallops * 16
	vSteps := 10
	valPos := make([][3]float64, (vSteps+1)*(uSteps+1))
	valUV := make([][2]float64, (vSteps+1)*(uSteps+1))

	for iv := 0; iv <= vSteps; iv++ {
		v := float64(iv) / float64(vSteps)
		for iu := 0; iu <= uSteps; iu++ {
			u := float64(iu) / float64(uSteps)
			x := -halfW + u*w
			// Scallop arch shape along bottom edge (v = 0).
			sPhase := math.Mod(u*float64(scallops), 1.0)
			dip := math.Sin(math.Pi * sPhase)
			localDrop := valanceDrop * (0.48 + 0.52*dip)
			y := h - (1.0-v)*localDrop
			pleat := amp * 0.42 * math.Sin(u*float64(cfg.folds*2)*2.0*math.Pi) * (0.3 + 0.7*(1.0-v))
			catenaryZ := 0.025 * dip * (1.0 - v)
			z := valanceZ + pleat + catenaryZ

			idx := iv*(uSteps+1) + iu
			valPos[idx] = [3]float64{x, y, z}
			valUV[idx] = [2]float64{u, v}
		}
	}
	mctnAddGridMesh(clothBuf, valPos, valUV, uSteps, vSteps)

	// Gold scalloped fringe ribbon along the bottom edge of the top valance.
	fringeH := mctnClamp(valanceDrop*0.14, 0.025, 0.065)
	fringePos := make([][3]float64, 2*(uSteps+1))
	fringeUV := make([][2]float64, 2*(uSteps+1))
	for iu := 0; iu <= uSteps; iu++ {
		topP := valPos[iu] // iv=0 row of valance
		u := float64(iu) / float64(uSteps)
		fringePos[iu] = [3]float64{topP[0], topP[1] - fringeH, topP[2] + 0.004}
		fringeUV[iu] = [2]float64{u, 0}
		fringePos[(uSteps+1)+iu] = [3]float64{topP[0], topP[1] + 0.003, topP[2] + 0.004}
		fringeUV[(uSteps+1)+iu] = [2]float64{u, 1}
	}
	mctnAddGridMesh(trimBuf, fringePos, fringeUV, uSteps, 1)

	if cfg.rod {
		mctnBuildCurtainRod(rodBuf, trimBuf, w, h, rodR, false)
	}
}

// mctnBuildBlinds builds horizontal Venetian slat blinds with top headrail box, tilted louvers, and pull cord.
func mctnBuildBlinds(cfg mctnNormalizedOpts, rng *mctnRNG, clothBuf, rodBuf, trimBuf *mctnMeshBuf) {
	w, h := cfg.width, cfg.height
	headH := mctnClamp(h*0.032, 0.035, 0.075)
	headD := mctnClamp(w*0.028, 0.04, 0.075)
	bottomH := mctnClamp(h*0.014, 0.015, 0.03)
	bottomD := headD * 0.72

	if cfg.rod {
		// Top headrail box anchored so top is at Y = height.
		mctnAddBox(rodBuf, [3]float64{0, h - headH*0.5, 0}, [3]float64{w, headH, headD})
		// Mounting brackets at left and right ends.
		brW := math.Min(w*0.03, 0.04)
		for _, side := range []float64{-1.0, 1.0} {
			mctnAddBox(rodBuf, [3]float64{side * (w*0.5 - brW*0.5), h - headH*0.5, -headD * 0.55}, [3]float64{brW, headH * 0.9, headD * 0.35})
		}
	}

	// Weighted bottom rail grounded cleanly at Y = 0.
	bottomTarget := rodBuf
	if !cfg.rod {
		bottomTarget = clothBuf
	}
	mctnAddBox(bottomTarget, [3]float64{0, bottomH * 0.5, 0}, [3]float64{w * 0.995, bottomH, bottomD})

	// Horizontal Venetian louver slats spanning between bottom rail and headrail.
	slatCount := cfg.folds * 4
	if slatCount < 14 {
		slatCount = 14
	}
	yStart := bottomH + 0.012
	yEnd := h - headH - 0.012
	if !cfg.rod {
		yEnd = h - 0.012
	}
	if yEnd <= yStart {
		yEnd = yStart + 0.1
	}

	slatSpan := yEnd - yStart
	slatStep := slatSpan / float64(slatCount)
	slatDepth := mctnClamp(slatStep*1.12, 0.022, headD*0.92)
	slatThick := mctnClamp(slatDepth*0.08, 0.002, 0.005)

	// Open 0 -> nearly vertical (82 deg, closed); Open 1 -> horizontal (4 deg, open).
	tiltDeg := 82.0*(1.0-cfg.open) + 4.0*cfg.open
	tiltRad := tiltDeg * math.Pi / 180.0
	cosT := math.Cos(tiltRad)
	sinT := math.Sin(tiltRad)

	for i := 0; i < slatCount; i++ {
		t := (float64(i) + 0.5) / float64(slatCount)
		cy := yStart + t*slatSpan
		// Tiny deterministic tilt jitter for realism.
		jitter := rng.FloatRange(-0.012, 0.012)
		c := math.Cos(tiltRad + jitter)
		s := math.Sin(tiltRad + jitter)
		mctnAddTiltedSlat(clothBuf, [3]float64{0, cy, 0}, w*0.99, slatThick, slatDepth, c, s)
	}
	_ = cosT
	_ = sinT

	// Vertical ladder cords at 1/4 and 3/4 width.
	cordR := mctnClamp(w*0.0022, 0.0025, 0.005)
	cordLen := yEnd - bottomH
	cordMidY := bottomH + cordLen*0.5
	for _, side := range []float64{-0.32, 0.32} {
		cx := side * w
		mctnAddCylinderY(trimBuf, [3]float64{cx, cordMidY, headD * 0.28}, cordR, cordLen, 6)
		mctnAddCylinderY(trimBuf, [3]float64{cx, cordMidY, -headD * 0.28}, cordR, cordLen, 6)
	}

	// Side pull cord + weighted acorn tassel on the right side.
	pullX := w*0.5 - math.Min(w*0.04, 0.05)
	pullDrop := h * (0.45 + 0.20*cfg.open)
	pullTop := h - headH
	if !cfg.rod {
		pullTop = h
	}
	pullBot := math.Max(bottomH+0.04, pullTop-pullDrop)
	pullLen := pullTop - pullBot
	if pullLen > 0.05 {
		mctnAddCylinderY(trimBuf, [3]float64{pullX, pullBot + pullLen*0.5, headD * 0.35}, cordR*1.2, pullLen, 8)
		tasselH := mctnClamp(h*0.022, 0.025, 0.05)
		mctnAddConeFrustumY(trimBuf, [3]float64{pullX, pullBot - tasselH*0.5, headD * 0.35}, cordR*3.4, cordR*1.8, tasselH, 10)
	}
}

// mctnBuildSheer builds a single-panel translucent breeze-billowing window curtain on a minimalist rod.
func mctnBuildSheer(cfg mctnNormalizedOpts, rng *mctnRNG, clothBuf, rodBuf, trimBuf *mctnMeshBuf) {
	w, h := cfg.width, cfg.height
	rodR := mctnClamp(math.Min(w, h)*0.008, 0.008, 0.018)
	ringDrop := rodR * 1.45
	yTop := h - ringDrop
	if !cfg.rod {
		yTop = h
	}

	// Single panel anchored at left edge, swept leftward as open increases.
	minPanelFrac := 0.32
	panelFrac := 1.0 - cfg.open*(1.0-minPanelFrac)
	panelW := w * panelFrac
	xLeft := -w * 0.5
	xRight := xLeft + panelW

	// Soft, delicate sinusoidal pleats.
	amp := mctnClamp(w*0.014*(1.0+0.45*cfg.open), 0.012, 0.06)

	panel := mctnPanelParams{
		xOuter:       xLeft,
		xInner:       xRight,
		yBottom:      0,
		yTop:         yTop,
		zCenter:      0,
		folds:        cfg.folds,
		ampBase:      amp,
		wind:         cfg.wind,
		phaseOffset:  rng.FloatRange(-0.25, 0.25),
		organicAmp:   0.18,
		organicFreq:  float64(cfg.folds)*0.4 + 0.6,
		organicPhase: rng.FloatRange(0, 2*math.Pi),
	}

	mctnBuildPleatedPanel(clothBuf, panel, cfg.rod, rodBuf, h, rodR)

	if cfg.rod {
		mctnBuildCurtainRod(rodBuf, trimBuf, w, h, rodR, true)
	}
}

// mctnBuildCurtainRod constructs the horizontal rod, wall mounting brackets, and endcap finials.
func mctnBuildCurtainRod(rodBuf, trimBuf *mctnMeshBuf, w, h, rodR float64, minimalist bool) {
	overhang := mctnClamp(w*0.06, 0.06, 0.16)
	rodLen := w + 2.0*overhang

	// Main horizontal rod cylinder along X at Y = h.
	mctnAddCylinderX(rodBuf, [3]float64{0, h, 0}, rodR, rodLen, 16)

	// Wall mounting brackets at outer window edges.
	wallZ := -mctnClamp(w*0.055, 0.06, 0.12)
	brOffsetX := w*0.5 + overhang*0.35
	armLen := -wallZ
	armR := rodR * 0.45
	plateR := rodR * 1.65
	plateT := rodR * 0.45

	for _, side := range []float64{-1.0, 1.0} {
		bx := side * brOffsetX
		// Collar around rod.
		mctnAddCylinderX(rodBuf, [3]float64{bx, h, 0}, rodR*1.32, rodR*1.2, 12)
		// Horizontal standoff arm to wall.
		mctnAddCylinderZ(rodBuf, [3]float64{bx, h, wallZ * 0.5}, armR, armLen, 10)
		// Wall mounting backplate.
		mctnAddCylinderZ(rodBuf, [3]float64{bx, h, wallZ}, plateR, plateT, 12)
	}

	// Finials at both rod ends (trim material).
	for _, side := range []float64{-1.0, 1.0} {
		endX := side * (rodLen * 0.5)
		if minimalist {
			// Sleek cylindrical disc endcap.
			capLen := rodR * 0.9
			mctnAddCylinderX(trimBuf, [3]float64{endX + side*capLen*0.5, h, 0}, rodR*1.45, capLen, 16)
		} else {
			// Ornate stepped sphere/acorn finial.
			collarL := rodR * 0.8
			mctnAddCylinderX(trimBuf, [3]float64{endX + side*collarL*0.5, h, 0}, rodR*1.55, collarL, 14)
			ballR := rodR * 1.95
			ballX := endX + side*(collarL+ballR*0.85)
			mctnAddSphere(trimBuf, [3]float64{ballX, h, 0}, ballR, 14, 10)
			tipL := rodR * 1.1
			tipX := ballX + side*(ballR*0.85+tipL*0.5)
			mctnAddConeFrustumX(trimBuf, [3]float64{tipX, h, 0}, rodR*0.85, rodR*0.18, tipL, side, 12)
		}
	}
}

// --- Mesh Buffer & Geometry Primitives ---

type mctnMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mctnMeshBuf) AddVertex(p, n [3]float64, uv [2]float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	nn := mctnNorm3(n)
	b.normals = append(b.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(mctnClamp(uv[0], 0, 1)), Y: float32(mctnClamp(uv[1], 0, 1))})
	return idx
}

func (b *mctnMeshBuf) AddTri(a, c, d uint32) {
	b.indices = append(b.indices, a, c, d)
}

// mctnAddGridMesh appends a (vSteps+1) x (uSteps+1) curved grid with smooth area-weighted unit normals.
func mctnAddGridMesh(buf *mctnMeshBuf, positions [][3]float64, uvs [][2]float64, uSteps, vSteps int) {
	nVerts := len(positions)
	accum := make([][3]float64, nVerts)

	cols := uSteps + 1
	for iv := 0; iv < vSteps; iv++ {
		for iu := 0; iu < uSteps; iu++ {
			i00 := iv*cols + iu
			i10 := iv*cols + (iu + 1)
			i11 := (iv+1)*cols + (iu + 1)
			i01 := (iv+1)*cols + iu

			p00, p10, p11, p01 := positions[i00], positions[i10], positions[i11], positions[i01]
			n1 := mctnCross3(mctnSub3(p10, p00), mctnSub3(p11, p00))
			n2 := mctnCross3(mctnSub3(p11, p00), mctnSub3(p01, p00))

			for _, k := range []int{i00, i10, i11} {
				accum[k] = mctnAdd3(accum[k], n1)
			}
			for _, k := range []int{i00, i11, i01} {
				accum[k] = mctnAdd3(accum[k], n2)
			}
		}
	}

	base := uint32(len(buf.positions))
	for i := 0; i < nVerts; i++ {
		n := accum[i]
		if mctnLen3(n) <= 1e-12 {
			n = [3]float64{0, 0, 1}
		}
		buf.AddVertex(positions[i], n, uvs[i])
	}

	for iv := 0; iv < vSteps; iv++ {
		for iu := 0; iu < uSteps; iu++ {
			i00 := base + uint32(iv*cols+iu)
			i10 := base + uint32(iv*cols+(iu+1))
			i11 := base + uint32((iv+1)*cols+(iu+1))
			i01 := base + uint32((iv+1)*cols+iu)
			buf.AddTri(i00, i10, i11)
			buf.AddTri(i00, i11, i01)
		}
	}
}

func mctnAddQuad(buf *mctnMeshBuf, p0, p1, p2, p3 [3]float64) {
	n := mctnNorm3(mctnCross3(mctnSub3(p1, p0), mctnSub3(p2, p0)))
	v0 := buf.AddVertex(p0, n, [2]float64{0, 0})
	v1 := buf.AddVertex(p1, n, [2]float64{1, 0})
	v2 := buf.AddVertex(p2, n, [2]float64{1, 1})
	v3 := buf.AddVertex(p3, n, [2]float64{0, 1})
	buf.AddTri(v0, v1, v2)
	buf.AddTri(v0, v2, v3)
}

func mctnAddBox(buf *mctnMeshBuf, center, size [3]float64) {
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

	mctnAddQuad(buf, p001, p101, p111, p011) // +Z
	mctnAddQuad(buf, p100, p000, p010, p110) // -Z
	mctnAddQuad(buf, p101, p100, p110, p111) // +X
	mctnAddQuad(buf, p000, p001, p011, p010) // -X
	mctnAddQuad(buf, p011, p111, p110, p010) // +Y
	mctnAddQuad(buf, p000, p100, p101, p001) // -Y
}

// mctnAddTiltedSlat adds a box rotated around the X axis by angle with cosT, sinT.
func mctnAddTiltedSlat(buf *mctnMeshBuf, center [3]float64, w, h, d, cosT, sinT float64) {
	hx, hy, hz := w*0.5, h*0.5, d*0.5
	rot := func(lx, ly, lz float64) [3]float64 {
		ry := ly*cosT - lz*sinT
		rz := ly*sinT + lz*cosT
		return [3]float64{center[0] + lx, center[1] + ry, center[2] + rz}
	}

	p000 := rot(-hx, -hy, -hz)
	p100 := rot(+hx, -hy, -hz)
	p110 := rot(+hx, +hy, -hz)
	p010 := rot(-hx, +hy, -hz)
	p001 := rot(-hx, -hy, +hz)
	p101 := rot(+hx, -hy, +hz)
	p111 := rot(+hx, +hy, +hz)
	p011 := rot(-hx, +hy, +hz)

	mctnAddQuad(buf, p001, p101, p111, p011)
	mctnAddQuad(buf, p100, p000, p010, p110)
	mctnAddQuad(buf, p101, p100, p110, p111)
	mctnAddQuad(buf, p000, p001, p011, p010)
	mctnAddQuad(buf, p011, p111, p110, p010)
	mctnAddQuad(buf, p000, p100, p101, p001)
}

func mctnAddCylinderX(buf *mctnMeshBuf, center [3]float64, radius, length float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	hx := length * 0.5
	x0 := center[0] - hx
	x1 := center[0] + hx

	// Side wall.
	base := uint32(len(buf.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		cy := math.Cos(ang)
		sz := math.Sin(ang)
		n := [3]float64{0, cy, sz}
		buf.AddVertex([3]float64{x0, center[1] + radius*cy, center[2] + radius*sz}, n, [2]float64{u, 0})
		buf.AddVertex([3]float64{x1, center[1] + radius*cy, center[2] + radius*sz}, n, [2]float64{u, 1})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(2*i)
		b := a + 1
		c := a + 2
		d := a + 3
		buf.AddTri(a, d, b)
		buf.AddTri(a, c, d)
	}

	// Endcaps.
	cL := buf.AddVertex([3]float64{x0, center[1], center[2]}, [3]float64{-1, 0, 0}, [2]float64{0.5, 0.5})
	cR := buf.AddVertex([3]float64{x1, center[1], center[2]}, [3]float64{1, 0, 0}, [2]float64{0.5, 0.5})
	ringL := make([]uint32, segs)
	ringR := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cy := math.Cos(ang)
		sz := math.Sin(ang)
		uv := [2]float64{0.5 + 0.5*cy, 0.5 + 0.5*sz}
		ringL[i] = buf.AddVertex([3]float64{x0, center[1] + radius*cy, center[2] + radius*sz}, [3]float64{-1, 0, 0}, uv)
		ringR[i] = buf.AddVertex([3]float64{x1, center[1] + radius*cy, center[2] + radius*sz}, [3]float64{1, 0, 0}, uv)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		buf.AddTri(cL, ringL[next], ringL[i])
		buf.AddTri(cR, ringR[i], ringR[next])
	}
}

func mctnAddCylinderY(buf *mctnMeshBuf, center [3]float64, radius, length float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	hy := length * 0.5
	y0 := center[1] - hy
	y1 := center[1] + hy

	base := uint32(len(buf.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		cx := math.Cos(ang)
		sz := math.Sin(ang)
		n := [3]float64{cx, 0, sz}
		buf.AddVertex([3]float64{center[0] + radius*cx, y0, center[2] + radius*sz}, n, [2]float64{u, 0})
		buf.AddVertex([3]float64{center[0] + radius*cx, y1, center[2] + radius*sz}, n, [2]float64{u, 1})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(2*i)
		b := a + 1
		c := a + 2
		d := a + 3
		buf.AddTri(a, c, d)
		buf.AddTri(a, d, b)
	}

	cB := buf.AddVertex([3]float64{center[0], y0, center[2]}, [3]float64{0, -1, 0}, [2]float64{0.5, 0.5})
	cT := buf.AddVertex([3]float64{center[0], y1, center[2]}, [3]float64{0, 1, 0}, [2]float64{0.5, 0.5})
	ringB := make([]uint32, segs)
	ringT := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cx := math.Cos(ang)
		sz := math.Sin(ang)
		uv := [2]float64{0.5 + 0.5*cx, 0.5 + 0.5*sz}
		ringB[i] = buf.AddVertex([3]float64{center[0] + radius*cx, y0, center[2] + radius*sz}, [3]float64{0, -1, 0}, uv)
		ringT[i] = buf.AddVertex([3]float64{center[0] + radius*cx, y1, center[2] + radius*sz}, [3]float64{0, 1, 0}, uv)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		buf.AddTri(cB, ringB[i], ringB[next])
		buf.AddTri(cT, ringT[next], ringT[i])
	}
}

func mctnAddCylinderZ(buf *mctnMeshBuf, center [3]float64, radius, length float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	hz := length * 0.5
	z0 := center[2] - hz
	z1 := center[2] + hz

	base := uint32(len(buf.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		cx := math.Cos(ang)
		sy := math.Sin(ang)
		n := [3]float64{cx, sy, 0}
		buf.AddVertex([3]float64{center[0] + radius*cx, center[1] + radius*sy, z0}, n, [2]float64{u, 0})
		buf.AddVertex([3]float64{center[0] + radius*cx, center[1] + radius*sy, z1}, n, [2]float64{u, 1})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(2*i)
		b := a + 1
		c := a + 2
		d := a + 3
		buf.AddTri(a, d, b)
		buf.AddTri(a, c, d)
	}

	cBack := buf.AddVertex([3]float64{center[0], center[1], z0}, [3]float64{0, 0, -1}, [2]float64{0.5, 0.5})
	cFront := buf.AddVertex([3]float64{center[0], center[1], z1}, [3]float64{0, 0, 1}, [2]float64{0.5, 0.5})
	ring0 := make([]uint32, segs)
	ring1 := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cx := math.Cos(ang)
		sy := math.Sin(ang)
		uv := [2]float64{0.5 + 0.5*cx, 0.5 + 0.5*sy}
		ring0[i] = buf.AddVertex([3]float64{center[0] + radius*cx, center[1] + radius*sy, z0}, [3]float64{0, 0, -1}, uv)
		ring1[i] = buf.AddVertex([3]float64{center[0] + radius*cx, center[1] + radius*sy, z1}, [3]float64{0, 0, 1}, uv)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		buf.AddTri(cBack, ring0[next], ring0[i])
		buf.AddTri(cFront, ring1[i], ring1[next])
	}
}

func mctnAddConeFrustumY(buf *mctnMeshBuf, center [3]float64, rBottom, rTop, height float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	hy := height * 0.5
	y0 := center[1] - hy
	y1 := center[1] + hy
	slope := (rBottom - rTop) / math.Max(height, 1e-6)

	base := uint32(len(buf.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		cx := math.Cos(ang)
		sz := math.Sin(ang)
		n := mctnNorm3([3]float64{cx, slope, sz})
		buf.AddVertex([3]float64{center[0] + rBottom*cx, y0, center[2] + rBottom*sz}, n, [2]float64{u, 0})
		buf.AddVertex([3]float64{center[0] + rTop*cx, y1, center[2] + rTop*sz}, n, [2]float64{u, 1})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(2*i)
		b := a + 1
		c := a + 2
		d := a + 3
		buf.AddTri(a, c, d)
		buf.AddTri(a, b, d)
	}

	cB := buf.AddVertex([3]float64{center[0], y0, center[2]}, [3]float64{0, -1, 0}, [2]float64{0.5, 0.5})
	cT := buf.AddVertex([3]float64{center[0], y1, center[2]}, [3]float64{0, 1, 0}, [2]float64{0.5, 0.5})
	ringB := make([]uint32, segs)
	ringT := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cx := math.Cos(ang)
		sz := math.Sin(ang)
		uv := [2]float64{0.5 + 0.5*cx, 0.5 + 0.5*sz}
		ringB[i] = buf.AddVertex([3]float64{center[0] + rBottom*cx, y0, center[2] + rBottom*sz}, [3]float64{0, -1, 0}, uv)
		ringT[i] = buf.AddVertex([3]float64{center[0] + rTop*cx, y1, center[2] + rTop*sz}, [3]float64{0, 1, 0}, uv)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		buf.AddTri(cB, ringB[i], ringB[next])
		buf.AddTri(cT, ringT[next], ringT[i])
	}
}

func mctnAddConeFrustumX(buf *mctnMeshBuf, center [3]float64, rInner, rOuter, length, dir float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	hx := length * 0.5
	x0 := center[0] - hx
	x1 := center[0] + hx
	r0, r1 := rInner, rOuter
	if dir < 0 {
		r0, r1 = rOuter, rInner
	}
	slope := (r0 - r1) / math.Max(length, 1e-6)

	base := uint32(len(buf.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		cy := math.Cos(ang)
		sz := math.Sin(ang)
		n := mctnNorm3([3]float64{slope, cy, sz})
		buf.AddVertex([3]float64{x0, center[1] + r0*cy, center[2] + r0*sz}, n, [2]float64{u, 0})
		buf.AddVertex([3]float64{x1, center[1] + r1*cy, center[2] + r1*sz}, n, [2]float64{u, 1})
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(2*i)
		b := a + 1
		c := a + 2
		d := a + 3
		buf.AddTri(a, d, b)
		buf.AddTri(a, c, d)
	}

	cL := buf.AddVertex([3]float64{x0, center[1], center[2]}, [3]float64{-1, 0, 0}, [2]float64{0.5, 0.5})
	cR := buf.AddVertex([3]float64{x1, center[1], center[2]}, [3]float64{1, 0, 0}, [2]float64{0.5, 0.5})
	ringL := make([]uint32, segs)
	ringR := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		cy := math.Cos(ang)
		sz := math.Sin(ang)
		uv := [2]float64{0.5 + 0.5*cy, 0.5 + 0.5*sz}
		ringL[i] = buf.AddVertex([3]float64{x0, center[1] + r0*cy, center[2] + r0*sz}, [3]float64{-1, 0, 0}, uv)
		ringR[i] = buf.AddVertex([3]float64{x1, center[1] + r1*cy, center[2] + r1*sz}, [3]float64{1, 0, 0}, uv)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		buf.AddTri(cL, ringL[next], ringL[i])
		buf.AddTri(cR, ringR[i], ringR[next])
	}
}

func mctnAddSphere(buf *mctnMeshBuf, center [3]float64, radius float64, segsU, segsV int) {
	if segsU < 8 {
		segsU = 8
	}
	if segsV < 6 {
		segsV = 6
	}
	base := uint32(len(buf.positions))
	for iv := 0; iv <= segsV; iv++ {
		v := float64(iv) / float64(segsV)
		phi := v * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		for iu := 0; iu <= segsU; iu++ {
			u := float64(iu) / float64(segsU)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			p := [3]float64{center[0] + radius*nx, center[1] + radius*ny, center[2] + radius*nz}
			buf.AddVertex(p, [3]float64{nx, ny, nz}, [2]float64{u, v})
		}
	}
	cols := segsU + 1
	for iv := 0; iv < segsV; iv++ {
		for iu := 0; iu < segsU; iu++ {
			i00 := base + uint32(iv*cols+iu)
			i10 := base + uint32(iv*cols+(iu+1))
			i11 := base + uint32((iv+1)*cols+(iu+1))
			i01 := base + uint32((iv+1)*cols+iu)
			if iv > 0 {
				buf.AddTri(i00, i10, i11)
			}
			if iv < segsV-1 {
				buf.AddTri(i00, i11, i01)
			}
		}
	}
}

// mctnAddTorusX builds a torus whose ring lies in the YZ plane (threaded onto an X-axis rod).
func mctnAddTorusX(buf *mctnMeshBuf, center [3]float64, majorR, minorR float64, segsU, segsV int) {
	base := uint32(len(buf.positions))
	for iu := 0; iu <= segsU; iu++ {
		u := float64(iu) / float64(segsU)
		theta := u * 2.0 * math.Pi
		cosT := math.Cos(theta)
		sinT := math.Sin(theta)
		for iv := 0; iv <= segsV; iv++ {
			v := float64(iv) / float64(segsV)
			phi := v * 2.0 * math.Pi
			cosP := math.Cos(phi)
			sinP := math.Sin(phi)

			r := majorR + minorR*cosP
			px := center[0] + minorR*sinP
			py := center[1] + r*cosT
			pz := center[2] + r*sinT

			nx := sinP
			ny := cosP * cosT
			nz := cosP * sinT
			buf.AddVertex([3]float64{px, py, pz}, [3]float64{nx, ny, nz}, [2]float64{u, v})
		}
	}
	cols := segsV + 1
	for iu := 0; iu < segsU; iu++ {
		for iv := 0; iv < segsV; iv++ {
			i00 := base + uint32(iu*cols+iv)
			i10 := base + uint32((iu+1)*cols+iv)
			i11 := base + uint32((iu+1)*cols+(iv+1))
			i01 := base + uint32(iu*cols+(iv+1))
			buf.AddTri(i00, i10, i11)
			buf.AddTri(i00, i11, i01)
		}
	}
}

// mctnAddEllipticBandY builds an elliptical horizontal rope/tieback torus in the XZ plane.
func mctnAddEllipticBandY(buf *mctnMeshBuf, center [3]float64, rx, rz, tubeR float64, segsU, segsV int) {
	base := uint32(len(buf.positions))
	for iu := 0; iu <= segsU; iu++ {
		u := float64(iu) / float64(segsU)
		theta := u * 2.0 * math.Pi
		cosT := math.Cos(theta)
		sinT := math.Sin(theta)

		// Outward normal of ellipse in XZ plane.
		radDir := mctnNorm3([3]float64{cosT / math.Max(rx, 1e-6), 0, sinT / math.Max(rz, 1e-6)})
		ringCenter := [3]float64{center[0] + rx*cosT, center[1], center[2] + rz*sinT}

		for iv := 0; iv <= segsV; iv++ {
			v := float64(iv) / float64(segsV)
			phi := v * 2.0 * math.Pi
			cosP := math.Cos(phi)
			sinP := math.Sin(phi)

			nx := radDir[0] * cosP
			ny := sinP
			nz := radDir[2] * cosP

			px := ringCenter[0] + tubeR*nx
			py := ringCenter[1] + tubeR*ny
			pz := ringCenter[2] + tubeR*nz
			buf.AddVertex([3]float64{px, py, pz}, [3]float64{nx, ny, nz}, [2]float64{u, v})
		}
	}
	cols := segsV + 1
	for iu := 0; iu < segsU; iu++ {
		for iv := 0; iv < segsV; iv++ {
			i00 := base + uint32(iu*cols+iv)
			i10 := base + uint32((iu+1)*cols+iv)
			i11 := base + uint32((iu+1)*cols+(iv+1))
			i01 := base + uint32(iu*cols+(iv+1))
			buf.AddTri(i00, i11, i10)
			buf.AddTri(i00, i01, i11)
		}
	}
}

// --- Deterministic PRNG & Math Helpers ---

type mctnRNG struct {
	state uint64
}

func mctnNewRNG(seed int64) *mctnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mctnRNG{state: s}
}

func (r *mctnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mctnRNG) Float01() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mctnRNG) FloatRange(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float01()
}

func mctnAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mctnSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mctnCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mctnLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mctnNorm3(v [3]float64) [3]float64 {
	l := mctnLen3(v)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mctnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mctnComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
	if len(pos) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{float64(pos[0].X), float64(pos[0].Y), float64(pos[0].Z)}
	bMax := bMin
	for _, p := range pos[1:] {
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
	return bMin, bMax
}

func mctnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return v
}

func mctnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mctnCleanZero(v[0]), mctnCleanZero(v[1]), mctnCleanZero(v[2])}
}

func mctnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mctnParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mctnSRGBToLinear(float64(r) / 255.0),
		mctnSRGBToLinear(float64(g) / 255.0),
		mctnSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mctnSRGBToLinear(c float64) float64 {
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

func mctnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcurtain-*.tmp")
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
