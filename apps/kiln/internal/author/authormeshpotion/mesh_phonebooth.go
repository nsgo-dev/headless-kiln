package authormeshpotion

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
	mphbDefaultStyle     = "british"
	mphbDefaultHeight    = 2.4
	mphbDefaultDoorAngle = 0.0
	mphbMaxDoorAngle     = 110.0
	mphbDefaultSeed      = int64(1)
	mphbDefaultLit       = true
)

// MeshPhoneboothOptions configures BuildMeshPhonebooth and WriteMeshPhoneboothGLB.
type MeshPhoneboothOptions struct {
	Style      string
	Height     float64
	DoorAngle  float64
	Lit        bool
	BodyColor  string
	GlassColor string
	GlowColor  string
	Seed       int64
}

// DefaultMeshPhoneboothOptions returns the default procedural phone booth options.
func DefaultMeshPhoneboothOptions() MeshPhoneboothOptions {
	return MeshPhoneboothOptions{
		Style:      mphbDefaultStyle,
		Height:     mphbDefaultHeight,
		DoorAngle:  mphbDefaultDoorAngle,
		Lit:        mphbDefaultLit,
		BodyColor:  "",
		GlassColor: "",
		GlowColor:  "",
		Seed:       mphbDefaultSeed,
	}
}

// MeshPhoneboothReport summarizes a BuildMeshPhonebooth or WriteMeshPhoneboothGLB run.
type MeshPhoneboothReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Height     float64    `json:"height"`
	DoorAngle  float64    `json:"doorAngle"`
	Lit        bool       `json:"lit"`
	BodyColor  string     `json:"bodyColor"`
	GlassColor string     `json:"glassColor"`
	GlowColor  string     `json:"glowColor"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mphbNormalizedOpts struct {
	style         string
	height        float64
	doorAngle     float64
	doorRad       float64
	lit           bool
	bodyColorHex  string
	bodyColor     [3]float64
	glassColorHex string
	glassColor    [3]float64
	glowColorHex  string
	glowColor     [3]float64
	seed          int64
}

func mphbStyleDefaultColors(style string) (bodyHex, glassHex, glowHex string) {
	switch style {
	case "retro":
		return "#9aa4b0", "#b8d6e6", "#fff1cc"
	case "japanese":
		return "#e6ecee", "#c2e4ee", "#f2fff8"
	case "police":
		return "#162b4d", "#c8dbe8", "#fff3cc"
	case "cyberpunk":
		return "#1d232e", "#50c8e8", "#00f0ff"
	default: // british K6
		return "#b81d18", "#c6dce8", "#ffe9b8"
	}
}

func mphbNormalizeOptions(opts MeshPhoneboothOptions) (mphbNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mphbDefaultStyle
	}
	switch style {
	case "british", "retro", "japanese", "police", "cyberpunk":
	default:
		return mphbNormalizedOpts{}, fmt.Errorf("gen mesh phonebooth: unsupported style %q (want british, retro, japanese, police, or cyberpunk)", opts.Style)
	}

	height := opts.Height
	if !mphbIsFinite(height) || height < 0 {
		return mphbNormalizedOpts{}, fmt.Errorf("gen mesh phonebooth: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = mphbDefaultHeight
	}

	doorAngle := opts.DoorAngle
	if !mphbIsFinite(doorAngle) || doorAngle < 0 || doorAngle > mphbMaxDoorAngle {
		return mphbNormalizedOpts{}, fmt.Errorf("gen mesh phonebooth: door-angle must be in [0, %.0f], got %v", mphbMaxDoorAngle, opts.DoorAngle)
	}

	defBody, defGlass, defGlow := mphbStyleDefaultColors(style)

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = defBody
	}
	bodyColor, bodyCanon, err := mphbParseHexColor(bodyHex)
	if err != nil {
		return mphbNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	glassHex := strings.TrimSpace(opts.GlassColor)
	if glassHex == "" {
		glassHex = defGlass
	}
	glassColor, glassCanon, err := mphbParseHexColor(glassHex)
	if err != nil {
		return mphbNormalizedOpts{}, diag.Usagef("-glass-color: %v", err)
	}

	glowHex := strings.TrimSpace(opts.GlowColor)
	if glowHex == "" {
		glowHex = defGlow
	}
	glowColor, glowCanon, err := mphbParseHexColor(glowHex)
	if err != nil {
		return mphbNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	return mphbNormalizedOpts{
		style:         style,
		height:        height,
		doorAngle:     doorAngle,
		doorRad:       doorAngle * math.Pi / 180.0,
		lit:           opts.Lit,
		bodyColorHex:  bodyCanon,
		bodyColor:     bodyColor,
		glassColorHex: glassCanon,
		glassColor:    glassColor,
		glowColorHex:  glowCanon,
		glowColor:     glowColor,
		seed:          opts.Seed,
	}, nil
}

// BuildMeshPhonebooth constructs a grounded, four-submesh procedural streetscape phone booth
// (body frame, interior equipment, translucent glass panes, and emissive lamp/sign/beacon).
func BuildMeshPhonebooth(opts MeshPhoneboothOptions) (*scenemodel.Built, MeshPhoneboothReport, error) {
	cfg, err := mphbNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPhoneboothReport{}, err
	}

	bodyB := &mphbBuilder{}
	interiorB := &mphbBuilder{}
	glassB := &mphbBuilder{}
	glowB := &mphbBuilder{}
	rng := mphbNewRNG(cfg.seed)

	switch cfg.style {
	case "british":
		mphbBuildBritish(bodyB, interiorB, glassB, glowB, cfg, rng)
	case "retro":
		mphbBuildRetro(bodyB, interiorB, glassB, glowB, cfg, rng)
	case "japanese":
		mphbBuildJapanese(bodyB, interiorB, glassB, glowB, cfg, rng)
	case "police":
		mphbBuildPolice(bodyB, interiorB, glassB, glowB, cfg, rng)
	case "cyberpunk":
		mphbBuildCyberpunk(bodyB, interiorB, glassB, glowB, cfg, rng)
	}

	if len(bodyB.pos) == 0 || len(interiorB.pos) == 0 || len(glassB.pos) == 0 || len(glowB.pos) == 0 {
		return nil, MeshPhoneboothReport{}, fmt.Errorf("gen mesh phonebooth: style %q produced incomplete geometry", cfg.style)
	}

	// Ground exactly at Y = 0 and scale uniformly so BoundsMax[1] == cfg.height.
	bMin, bMax := mphbCombinedBounds(bodyB, interiorB, glassB, glowB)
	rawHeight := bMax[1] - bMin[1]
	if rawHeight <= 1e-9 {
		return nil, MeshPhoneboothReport{}, fmt.Errorf("gen mesh phonebooth: degenerate height for style %q", cfg.style)
	}
	scale := cfg.height / rawHeight
	shiftY := -bMin[1]
	bodyB.GroundAndScale(shiftY, scale)
	interiorB.GroundAndScale(shiftY, scale)
	glassB.GroundAndScale(shiftY, scale)
	glowB.GroundAndScale(shiftY, scale)

	bMin, bMax = mphbCombinedBounds(bodyB, interiorB, glassB, glowB)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	bodyMat, interiorMat, glassMat, glowMat := mphbMaterials(cfg)

	parts := []scenemodel.Part{
		{
			Mesh:       bodyB.ToMesh(),
			MeshID:     0,
			MaterialID: 0,
			Material:   bodyMat,
		},
		{
			Mesh:       interiorB.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   interiorMat,
		},
		{
			Mesh:       glassB.ToMesh(),
			MeshID:     2,
			MaterialID: 2,
			Material:   glassMat,
		},
		{
			Mesh:       glowB.ToMesh(),
			MeshID:     3,
			MaterialID: 3,
			Material:   glowMat,
		},
	}

	nodeName := "phonebooth_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshPhoneboothReport{}, fmt.Errorf("gen mesh phonebooth: build scene graph: %w", err)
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

	totalVerts := len(bodyB.pos) + len(interiorB.pos) + len(glassB.pos) + len(glowB.pos)
	totalTris := (len(bodyB.idx) + len(interiorB.idx) + len(glassB.idx) + len(glowB.idx)) / 3

	rep := MeshPhoneboothReport{
		Style:      cfg.style,
		Height:     cfg.height,
		DoorAngle:  cfg.doorAngle,
		Lit:        cfg.lit,
		BodyColor:  cfg.bodyColorHex,
		GlassColor: cfg.glassColorHex,
		GlowColor:  cfg.glowColorHex,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mphbCleanVec3(bMin),
		BoundsMax:  mphbCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPhoneboothGLB generates a procedural phone booth GLB and writes it atomically to outPath.
func WriteMeshPhoneboothGLB(outPath string, opts MeshPhoneboothOptions) (MeshPhoneboothReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPhoneboothReport{}, errors.New("gen mesh phonebooth: output path is required")
	}

	built, rep, err := BuildMeshPhonebooth(opts)
	if err != nil {
		return MeshPhoneboothReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPhoneboothReport{}, fmt.Errorf("gen mesh phonebooth: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPhoneboothReport{}, fmt.Errorf("gen mesh phonebooth: mkdir: %w", err)
	}
	if err := mphbWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPhoneboothReport{}, fmt.Errorf("gen mesh phonebooth: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mphbMaterials(cfg mphbNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	bodyMetallic := float32(0.25)
	bodyRoughness := float32(0.38)
	intColor := [3]float64{0.05, 0.055, 0.06}
	intMetallic := float32(0.55)
	intRoughness := float32(0.45)
	glassAlpha := float32(0.34)
	glassRoughness := float32(0.08)
	glowStrength := 2.4

	switch cfg.style {
	case "british":
		// Glossy painted cast iron.
		bodyMetallic = 0.25
		bodyRoughness = 0.34
	case "retro":
		// Anodized extruded aluminum.
		bodyMetallic = 0.85
		bodyRoughness = 0.28
		intColor = [3]float64{0.10, 0.11, 0.12}
		intMetallic = 0.72
		intRoughness = 0.32
	case "japanese":
		// Enameled white frame with classic green payphone interior accents.
		bodyMetallic = 0.20
		bodyRoughness = 0.30
		intColor = [3]float64{0.03, 0.22, 0.11}
		intMetallic = 0.25
		intRoughness = 0.38
		glassAlpha = 0.28
	case "police":
		// Painted dark-blue timber.
		bodyMetallic = 0.04
		bodyRoughness = 0.68
		intColor = [3]float64{0.08, 0.07, 0.06}
		intMetallic = 0.20
		intRoughness = 0.65
	case "cyberpunk":
		// Dark brushed gunmetal chassis with bright neon accents.
		bodyMetallic = 0.88
		bodyRoughness = 0.26
		intColor = [3]float64{0.04, 0.05, 0.08}
		intMetallic = 0.82
		intRoughness = 0.28
		glassAlpha = 0.40
		glassRoughness = 0.06
		glowStrength = 3.2
	}

	bodyMat := scenemodel.Material{
		Name: "booth_body",
		BaseColor: math3d.Vec4{
			X: float32(cfg.bodyColor[0]),
			Y: float32(cfg.bodyColor[1]),
			Z: float32(cfg.bodyColor[2]),
			W: 1.0,
		},
		Metallic:  bodyMetallic,
		Roughness: bodyRoughness,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	interiorMat := scenemodel.Material{
		Name: "booth_interior",
		BaseColor: math3d.Vec4{
			X: float32(intColor[0]),
			Y: float32(intColor[1]),
			Z: float32(intColor[2]),
			W: 1.0,
		},
		Metallic:  intMetallic,
		Roughness: intRoughness,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	glassMat := scenemodel.Material{
		Name: "booth_glass",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glassColor[0]),
			Y: float32(cfg.glassColor[1]),
			Z: float32(cfg.glassColor[2]),
			W: glassAlpha,
		},
		Metallic:    0.0,
		Roughness:   glassRoughness,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	glowScale := 1.0
	var emissive math3d.Vec3
	if cfg.lit {
		emissive = math3d.Vec3{
			X: float32(cfg.glowColor[0] * glowStrength),
			Y: float32(cfg.glowColor[1] * glowStrength),
			Z: float32(cfg.glowColor[2] * glowStrength),
		}
	} else {
		glowScale = 0.35
	}

	glowMat := scenemodel.Material{
		Name: "booth_glow",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glowColor[0] * glowScale),
			Y: float32(cfg.glowColor[1] * glowScale),
			Z: float32(cfg.glowColor[2] * glowScale),
			W: 1.0,
		},
		Metallic:  0.0,
		Roughness: 0.20,
		Emissive:  emissive,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	return bodyMat, interiorMat, glassMat, glowMat
}

// -----------------------------------------------------------------------------
// Style 1: British Red K6 Telephone Kiosk
// -----------------------------------------------------------------------------

func mphbBuildBritish(bodyB, intB, glassB, glowB *mphbBuilder, cfg mphbNormalizedOpts, rng *mphbRNG) {
	const (
		w      = 0.92
		d      = 0.92
		halfW  = w * 0.5
		halfD  = d * 0.5
		postW  = 0.085
		plinth = 0.12
		kickH  = 0.44
		winTop = 1.88
		signH  = 0.16
		roofY  = winTop + signH // 2.04
	)

	// Stepped cast-iron base plinth and interior floor.
	bodyB.AddBox(0, plinth*0.35, 0, w+0.06, plinth*0.70, d+0.06)
	bodyB.AddBox(0, plinth*0.85, 0, w+0.02, plinth*0.30, d+0.02)
	intB.AddBox(0, plinth+0.015, 0, w-postW*1.6, 0.03, d-postW*1.6)

	// Four corner pilasters with subtle horizontal flutes.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (halfW - postW*0.5)
			pz := sz * (halfD - postW*0.5)
			bodyB.AddBox(px, (plinth+roofY)*0.5, pz, postW, roofY-plinth, postW)
		}
	}

	// Solid cast-iron back wall (-Z) with recessed molding frames.
	backZ := -halfD + 0.028
	spanW := w - 2*postW
	bodyB.AddBox(0, (plinth+winTop)*0.5, backZ, spanW+0.02, winTop-plinth, 0.045)
	// Decorative molding rails on back exterior.
	bodyB.AddBox(0, 0.95, -halfD-0.004, spanW*0.78, 0.035, 0.016)
	bodyB.AddBox(0, 1.45, -halfD-0.004, spanW*0.78, 0.035, 0.016)

	// Left (-X) and Right (+X) windowed walls with K6 3-col x 6-row mullion grid.
	for _, side := range []float64{-1, 1} {
		wx := side * (halfW - 0.028)
		// Kickplate
		bodyB.AddBox(wx, (plinth+kickH)*0.5, 0, 0.045, kickH-plinth, spanW+0.02)
		// Window glass
		glassB.AddBox(wx, (kickH+winTop)*0.5, 0, 0.012, winTop-kickH-0.02, spanW-0.02)
		// Perimeter frame & K6 mullions (2 inner vertical bars, 5 inner horizontal bars)
		bodyB.AddBox(wx, kickH+0.015, 0, 0.042, 0.03, spanW)
		bodyB.AddBox(wx, winTop-0.015, 0, 0.042, 0.03, spanW)
		// Narrow side columns + wider center column (classic K6 proportion: 22% / 56% / 22%)
		for _, mz := range []float64{-spanW * 0.28, spanW * 0.28} {
			bodyB.AddBox(wx, (kickH+winTop)*0.5, mz, 0.032, winTop-kickH, 0.024)
		}
		for r := 1; r <= 5; r++ {
			my := kickH + (winTop-kickH)*float64(r)/6.0
			bodyB.AddBox(wx, my, 0, 0.030, 0.022, spanW)
		}
	}

	// Front hinged door (+Z) swinging outward around left jamb.
	doorW := spanW - 0.01
	pivotX := -doorW * 0.5
	pivotZ := halfD - 0.028
	rotY := -cfg.doorRad
	mphbBuildBritishDoor(bodyB, intB, glassB, doorW, plinth+0.01, kickH, winTop-0.01, pivotX, pivotZ, rotY)

	// Top cornice and illuminated "TELEPHONE" header fascia on all 4 sides.
	signMidY := winTop + signH*0.5
	bodyB.AddBox(0, winTop+0.015, 0, w+0.03, 0.03, d+0.03)
	bodyB.AddBox(0, roofY-0.015, 0, w+0.05, 0.035, d+0.05)
	// Four glowing header panels inset slightly inside the fascia frame.
	signSpan := w - 2*postW - 0.04
	signHInner := signH - 0.065
	glowB.AddBox(0, signMidY, halfD-0.015, signSpan, signHInner, 0.016)
	glowB.AddBox(0, signMidY, -halfD+0.015, signSpan, signHInner, 0.016)
	glowB.AddBox(halfW-0.015, signMidY, 0, 0.016, signHInner, signSpan)
	glowB.AddBox(-halfW+0.015, signMidY, 0, 0.016, signHInner, signSpan)

	// Classic K6 domed arched roof.
	domeH := 0.34 + rng.Signed(0.015)
	bodyB.addArchDome(0, roofY, 0, w+0.02, d+0.02, domeH, 10, 10)
	// Crown relief medallions on the 4 arched roof faces.
	crestY := roofY + domeH*0.36
	for _, sz := range []float64{-1, 1} {
		bodyB.AddBox(0, crestY, sz*(halfD-0.01), 0.12, 0.09, 0.024)
	}
	for _, sx := range []float64{-1, 1} {
		bodyB.AddBox(sx*(halfW-0.01), crestY, 0, 0.024, 0.09, 0.12)
	}

	// Interior payphone unit mounted on back wall, corner shelf, and ceiling lamp.
	mphbAddWallPayphone(intB, 0.0, 1.32, backZ+0.055, rng)
	intB.AddBox(-0.22, 0.94, backZ+0.14, 0.28, 0.03, 0.22)
	glowB.AddCylinder(0, roofY-0.08, roofY-0.01, 0, 0.085, 0.065, 12, true, true)
}

func mphbBuildBritishDoor(bodyB, intB, glassB *mphbBuilder, doorW, y0, kickH, y1, pivotX, pivotZ, rotY float64) {
	cx := pivotX + doorW*0.5
	cz := pivotZ
	doorT := 0.042
	frameW := 0.048

	// Perimeter stiles & rails.
	bodyB.addRotBox(pivotX+frameW*0.5, (y0+y1)*0.5, cz, frameW, y1-y0, doorT, rotY, pivotX, pivotZ)
	bodyB.addRotBox(pivotX+doorW-frameW*0.5, (y0+y1)*0.5, cz, frameW, y1-y0, doorT, rotY, pivotX, pivotZ)
	bodyB.addRotBox(cx, y0+frameW*0.5, cz, doorW, frameW, doorT, rotY, pivotX, pivotZ)
	bodyB.addRotBox(cx, y1-frameW*0.5, cz, doorW, frameW, doorT, rotY, pivotX, pivotZ)
	// Kickplate.
	bodyB.addRotBox(cx, (y0+kickH)*0.5, cz, doorW-frameW, kickH-y0, doorT*0.9, rotY, pivotX, pivotZ)

	// Glass pane.
	innerW := doorW - 2*frameW
	glassB.addRotBox(cx, (kickH+y1-frameW)*0.5, cz, innerW, y1-frameW-kickH, 0.012, rotY, pivotX, pivotZ)

	// 3x6 K6 mullion grid.
	for _, off := range []float64{-innerW * 0.26, innerW * 0.26} {
		bodyB.addRotBox(cx+off, (kickH+y1-frameW)*0.5, cz, 0.022, y1-frameW-kickH, 0.028, rotY, pivotX, pivotZ)
	}
	for r := 1; r <= 5; r++ {
		my := kickH + (y1-frameW-kickH)*float64(r)/6.0
		bodyB.addRotBox(cx, my, cz, innerW, 0.020, 0.026, rotY, pivotX, pivotZ)
	}

	// Exterior vertical pull handle near right stile.
	hx := pivotX + doorW - frameW*0.5
	intB.addRotBox(hx, 1.08, cz+doorT*0.5+0.025, 0.020, 0.24, 0.020, rotY, pivotX, pivotZ)
	intB.addRotBox(hx, 1.18, cz+doorT*0.5+0.012, 0.020, 0.020, 0.028, rotY, pivotX, pivotZ)
	intB.addRotBox(hx, 0.98, cz+doorT*0.5+0.012, 0.020, 0.020, 0.028, rotY, pivotX, pivotZ)
}

// -----------------------------------------------------------------------------
// Style 2: Retro 1960s-90s American Aluminum & Glass Phone Booth
// -----------------------------------------------------------------------------

func mphbBuildRetro(bodyB, intB, glassB, glowB *mphbBuilder, cfg mphbNormalizedOpts, rng *mphbRNG) {
	const (
		w      = 0.88
		d      = 0.88
		halfW  = w * 0.5
		halfD  = d * 0.5
		postW  = 0.055
		baseH  = 0.06
		kickH  = 0.26
		midY   = 1.02
		winTop = 2.02
		signH  = 0.20
		roofY  = winTop + signH // 2.22
	)

	// Slim dark floor threshold plate.
	intB.AddBox(0, baseH*0.5, 0, w, baseH, d)

	// Extruded aluminum corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bodyB.AddBox(sx*(halfW-postW*0.5), (baseH+roofY)*0.5, sz*(halfD-postW*0.5), postW, roofY-baseH, postW)
		}
	}

	spanW := w - 2*postW
	// Back wall (-Z): aluminum lower panel + tall glass + mid-rail.
	backZ := -halfD + 0.022
	bodyB.AddBox(0, (baseH+kickH)*0.5, backZ, spanW, kickH-baseH, 0.036)
	bodyB.AddBox(0, midY, backZ, spanW, 0.032, 0.034)
	glassB.AddBox(0, (kickH+winTop)*0.5, backZ, spanW-0.01, winTop-kickH-0.01, 0.010)
	// Solid aluminum backing panel behind the payphone.
	bodyB.AddBox(0, 1.32, backZ+0.018, 0.42, 0.64, 0.025)

	// Left & Right full-height glass walls with waist-high aluminum rail.
	for _, side := range []float64{-1, 1} {
		wx := side * (halfW - 0.022)
		bodyB.AddBox(wx, (baseH+kickH)*0.5, 0, 0.036, kickH-baseH, spanW)
		bodyB.AddBox(wx, midY, 0, 0.034, 0.030, spanW)
		bodyB.AddBox(wx, winTop-0.015, 0, 0.038, 0.032, spanW)
		glassB.AddBox(wx, (kickH+winTop)*0.5, 0, 0.010, winTop-kickH-0.01, spanW-0.01)
	}

	// Front hinged aluminum-and-glass door (+Z) with vertical bi-fold center seam.
	doorW := spanW - 0.01
	pivotX := -doorW * 0.5
	pivotZ := halfD - 0.022
	rotY := -cfg.doorRad
	cx := pivotX + doorW*0.5
	// Perimeter aluminum rails & stiles.
	bodyB.addRotBox(pivotX+0.024, (baseH+winTop)*0.5, pivotZ, 0.048, winTop-baseH, 0.034, rotY, pivotX, pivotZ)
	bodyB.addRotBox(pivotX+doorW-0.024, (baseH+winTop)*0.5, pivotZ, 0.048, winTop-baseH, 0.034, rotY, pivotX, pivotZ)
	bodyB.addRotBox(cx, baseH+0.024, pivotZ, doorW, 0.048, 0.034, rotY, pivotX, pivotZ)
	bodyB.addRotBox(cx, winTop-0.024, pivotZ, doorW, 0.048, 0.034, rotY, pivotX, pivotZ)
	// Center bi-fold mullion & mid rail.
	bodyB.addRotBox(cx, (baseH+winTop)*0.5, pivotZ, 0.034, winTop-baseH, 0.032, rotY, pivotX, pivotZ)
	bodyB.addRotBox(cx, midY, pivotZ, doorW-0.04, 0.028, 0.030, rotY, pivotX, pivotZ)
	// Door glass.
	glassB.addRotBox(cx, (baseH+0.04+winTop-0.04)*0.5, pivotZ, doorW-0.08, winTop-baseH-0.09, 0.010, rotY, pivotX, pivotZ)
	// Chrome handle.
	intB.addRotBox(pivotX+doorW-0.032, 1.06, pivotZ+0.036, 0.018, 0.22, 0.022, rotY, pivotX, pivotZ)

	// Glowing top sign fascia on all 4 sides.
	signMidY := winTop + signH*0.5
	bodyB.AddBox(0, winTop+0.016, 0, w+0.01, 0.032, d+0.01)
	glowB.AddBox(0, signMidY, 0, w-0.02, signH-0.04, d-0.02)
	// Corner fascia trim strips.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bodyB.AddBox(sx*(halfW-0.022), signMidY, sz*(halfD-0.022), 0.050, signH, 0.050)
		}
	}

	// Flat overhanging roof slab with slight bevel cap.
	overhang := 0.14 + rng.Signed(0.015)
	bodyB.AddBox(0, roofY+0.045, 0, w+overhang, 0.09, d+overhang)
	bodyB.AddBox(0, roofY+0.115, 0, w+overhang*0.4, 0.05, d+overhang*0.4)

	// Interior writing shelf, Bell payphone, and recessed fluorescent ceiling panel.
	intB.AddBox(0, 0.96, backZ+0.16, spanW-0.08, 0.035, 0.26)
	mphbAddWallPayphone(intB, 0, 1.35, backZ+0.05, rng)
	glowB.AddBox(0, winTop-0.025, 0, 0.44, 0.028, 0.44)
}

// -----------------------------------------------------------------------------
// Style 3: Japanese Modern Glass Payphone Box
// -----------------------------------------------------------------------------

func mphbBuildJapanese(bodyB, intB, glassB, glowB *mphbBuilder, cfg mphbNormalizedOpts, rng *mphbRNG) {
	const (
		w      = 0.90
		d      = 0.90
		halfW  = w * 0.5
		halfD  = d * 0.5
		postW  = 0.050
		baseH  = 0.08
		winTop = 2.08
	)

	// Clean curb plinth & slip-resistant floor.
	bodyB.AddBox(0, baseH*0.5, 0, w+0.04, baseH, d+0.04)
	intB.AddBox(0, baseH+0.01, 0, w-0.06, 0.02, d-0.06)

	// Minimalist white aluminum corner mullions.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bodyB.AddBox(sx*(halfW-postW*0.5), (baseH+winTop)*0.5, sz*(halfD-postW*0.5), postW, winTop-baseH, postW)
		}
	}

	spanW := w - 2*postW
	glassH := winTop - baseH - 0.06
	glassMidY := (baseH + winTop) * 0.5

	// Full-height clear glass on back, left, and right with clean horizontal safety bar.
	backZ := -halfD + 0.020
	glassB.AddBox(0, glassMidY, backZ, spanW-0.01, glassH, 0.010)
	intB.AddBox(0, 0.98, backZ, spanW, 0.055, 0.022) // iconic green accent stripe
	bodyB.AddBox(0, winTop-0.02, backZ, spanW, 0.04, 0.042)

	for _, side := range []float64{-1, 1} {
		wx := side * (halfW - 0.020)
		glassB.AddBox(wx, glassMidY, 0, 0.010, glassH, spanW-0.01)
		intB.AddBox(wx, 0.98, 0, 0.022, 0.055, spanW) // green safety band
		bodyB.AddBox(wx, winTop-0.02, 0, 0.042, 0.04, spanW)
	}

	// Front hinged frameless-look glass door (+Z).
	doorW := spanW - 0.01
	pivotX := -doorW * 0.5
	pivotZ := halfD - 0.020
	rotY := -cfg.doorRad
	cx := pivotX + doorW*0.5
	bodyB.addRotBox(pivotX+0.020, glassMidY, pivotZ, 0.040, winTop-baseH-0.02, 0.032, rotY, pivotX, pivotZ)
	bodyB.addRotBox(pivotX+doorW-0.020, glassMidY, pivotZ, 0.040, winTop-baseH-0.02, 0.032, rotY, pivotX, pivotZ)
	bodyB.addRotBox(cx, baseH+0.025, pivotZ, doorW, 0.042, 0.032, rotY, pivotX, pivotZ)
	bodyB.addRotBox(cx, winTop-0.025, pivotZ, doorW, 0.042, 0.032, rotY, pivotX, pivotZ)
	glassB.addRotBox(cx, glassMidY, pivotZ, doorW-0.07, glassH-0.02, 0.010, rotY, pivotX, pivotZ)
	intB.addRotBox(cx, 0.98, pivotZ, doorW-0.07, 0.055, 0.018, rotY, pivotX, pivotZ)
	// Vertical tubular handle.
	bodyB.addRotBox(pivotX+doorW-0.032, 1.05, pivotZ+0.035, 0.016, 0.34, 0.016, rotY, pivotX, pivotZ)

	// Sloped rain canopy roof overhanging the front (+Z).
	pitch := 0.14 + rng.Signed(0.015) // ~8 deg slope, higher in front
	bodyB.addTiltedBox(0, winTop+0.12, 0.08, w+0.20, 0.075, d+0.28, -pitch)
	// Roof fascia support collar.
	bodyB.AddBox(0, winTop+0.035, 0, w+0.02, 0.07, d+0.02)
	// Illuminated front signboard & interior LED ceiling strip.
	glowB.AddBox(0, winTop+0.045, halfD+0.01, w*0.72, 0.065, 0.025)
	glowB.AddBox(0, winTop-0.035, 0, 0.56, 0.022, 0.14)

	// Freestanding Japanese green payphone pedestal & angled card-phone terminal.
	pedZ := backZ + 0.24
	intB.AddBox(0, 0.56, pedZ, 0.26, 0.94, 0.22)         // pedestal column
	intB.AddBox(0, 1.04, pedZ+0.04, 0.42, 0.04, 0.32)    // writing counter
	intB.AddBox(0, 1.24, pedZ-0.01, 0.28, 0.34, 0.20)    // payphone body
	bodyB.AddBox(0, 1.26, pedZ+0.095, 0.16, 0.12, 0.025) // keypad/display faceplate
	// Handset resting on left cradle.
	intB.addRotBox(-0.155, 1.24, pedZ+0.02, 0.045, 0.22, 0.050, rng.Signed(0.06), -0.155, pedZ+0.02)
}

// -----------------------------------------------------------------------------
// Style 4: British Police Call Box
// -----------------------------------------------------------------------------

func mphbBuildPolice(bodyB, intB, glassB, glowB *mphbBuilder, cfg mphbNormalizedOpts, rng *mphbRNG) {
	const (
		w      = 1.04
		d      = 1.04
		halfW  = w * 0.5
		halfD  = d * 0.5
		postW  = 0.11
		plinth = 0.14
		winBot = 1.38
		winTop = 1.76
		signY0 = 1.80
		signY1 = 1.98
	)

	// Wide stepped timber/stone base plinth.
	bodyB.AddBox(0, plinth*0.40, 0, w+0.10, plinth*0.80, d+0.10)
	bodyB.AddBox(0, plinth*0.90, 0, w+0.04, plinth*0.20, d+0.04)
	intB.AddBox(0, plinth+0.015, 0, w-postW*1.6, 0.03, d-postW*1.6)

	// Thick square corner posts rising through the top sign box.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bodyB.AddBox(sx*(halfW-postW*0.5), (plinth+signY1+0.03)*0.5, sz*(halfD-postW*0.5), postW, signY1+0.03-plinth, postW)
		}
	}

	spanW := w - 2*postW
	// Back (-Z), Left (-X), Right (+X): timber paneled walls + 6-pane upper window.
	// Back wall
	mphbBuildPoliceWallZ(bodyB, glassB, -halfD+0.035, spanW, plinth, winBot, winTop, -1)
	// Left & Right walls
	mphbBuildPoliceWallX(bodyB, glassB, -halfW+0.035, spanW, plinth, winBot, winTop, -1)
	mphbBuildPoliceWallX(bodyB, glassB, halfW-0.035, spanW, plinth, winBot, winTop, 1)

	// Front hinged timber paneled door (+Z) with 6-pane window & pull-to-open sign plaque.
	doorW := spanW - 0.01
	pivotX := -doorW * 0.5
	pivotZ := halfD - 0.035
	rotY := -cfg.doorRad
	mphbBuildPoliceDoor(bodyB, intB, glassB, doorW, plinth+0.01, winBot, winTop, pivotX, pivotZ, rotY)

	// Projecting "POLICE BOX" header sign boxes on all 4 sides.
	signMidY := (signY0 + signY1) * 0.5
	signH := signY1 - signY0
	bodyB.AddBox(0, signMidY, 0, w+0.06, signH, d+0.06)
	// Glowing backlit sign face panels on all 4 sides.
	glowB.AddBox(0, signMidY, halfD+0.032, spanW+0.02, signH-0.06, 0.014)
	glowB.AddBox(0, signMidY, -halfD-0.032, spanW+0.02, signH-0.06, 0.014)
	glowB.AddBox(halfW+0.032, signMidY, 0, 0.014, signH-0.06, spanW+0.02)
	glowB.AddBox(-halfW-0.032, signMidY, 0, 0.014, signH-0.06, spanW+0.02)

	// Two-tier stepped pyramidal roof.
	bodyB.addSteppedPyramid(0, signY1, 0, w+0.04, d+0.04, w*0.72, d*0.72, 0.11)
	bodyB.addSteppedPyramid(0, signY1+0.11, 0, w*0.72, d*0.72, 0.24, 0.24, 0.12)

	// Top glowing signal beacon lantern.
	beaconBaseY := signY1 + 0.23
	beaconH := 0.15 + rng.Signed(0.01)
	bodyB.AddCylinder(0, beaconBaseY, beaconBaseY+0.025, 0, 0.095, 0.090, 8, true, true)
	glowB.AddCylinder(0, beaconBaseY+0.025, beaconBaseY+beaconH-0.025, 0, 0.062, 0.062, 8, true, true)
	glassB.AddCylinder(0, beaconBaseY+0.025, beaconBaseY+beaconH-0.025, 0, 0.082, 0.082, 8, false, false)
	// Finial cap.
	bodyB.AddCylinder(0, beaconBaseY+beaconH-0.025, beaconBaseY+beaconH+0.03, 0, 0.095, 0.012, 8, true, true)

	// Interior shelf, phone unit, and overhead interior lamp.
	intB.AddBox(0, 0.96, -halfD+0.16, spanW-0.12, 0.035, 0.22)
	mphbAddWallPayphone(intB, 0, 1.24, -halfD+0.08, rng)
	glowB.AddCylinder(0, signY0-0.06, signY0-0.01, 0, 0.075, 0.060, 10, true, true)
}

func mphbBuildPoliceWallZ(bodyB, glassB *mphbBuilder, wz, spanW, y0, winBot, winTop, outSign float64) {
	// Lower solid timber wall with 2x3 recessed panel stiles/rails.
	bodyB.AddBox(0, (y0+winBot)*0.5, wz, spanW+0.02, winBot-y0, 0.048)
	// Center vertical stile & horizontal rails protruding slightly on exterior.
	extZ := wz + outSign*0.028
	bodyB.AddBox(0, (y0+winBot)*0.5, extZ, 0.055, winBot-y0, 0.018)
	for _, ry := range []float64{y0 + 0.04, y0 + (winBot-y0)*0.34, y0 + (winBot-y0)*0.67, winBot - 0.02} {
		bodyB.AddBox(0, ry, extZ, spanW, 0.048, 0.018)
	}
	// Upper 6-pane (3x2) window.
	winH := winTop - winBot
	winMidY := (winBot + winTop) * 0.5
	glassB.AddBox(0, winMidY, wz, spanW-0.04, winH-0.04, 0.012)
	bodyB.AddBox(0, winTop+0.02, wz, spanW+0.02, 0.042, 0.048)
	// 2 vertical mullions + 1 horizontal mullion.
	for _, mx := range []float64{-spanW / 6.0, spanW / 6.0} {
		bodyB.AddBox(mx, winMidY, wz, 0.024, winH, 0.036)
	}
	bodyB.AddBox(0, winMidY, wz, spanW, 0.024, 0.036)
}

func mphbBuildPoliceWallX(bodyB, glassB *mphbBuilder, wx, spanW, y0, winBot, winTop, outSign float64) {
	bodyB.AddBox(wx, (y0+winBot)*0.5, 0, 0.048, winBot-y0, spanW+0.02)
	extX := wx + outSign*0.028
	bodyB.AddBox(extX, (y0+winBot)*0.5, 0, 0.018, winBot-y0, 0.055)
	for _, ry := range []float64{y0 + 0.04, y0 + (winBot-y0)*0.34, y0 + (winBot-y0)*0.67, winBot - 0.02} {
		bodyB.AddBox(extX, ry, 0, 0.018, 0.048, spanW)
	}
	winH := winTop - winBot
	winMidY := (winBot + winTop) * 0.5
	glassB.AddBox(wx, winMidY, 0, 0.012, winH-0.04, spanW-0.04)
	bodyB.AddBox(wx, winTop+0.02, 0, 0.048, 0.042, spanW+0.02)
	for _, mz := range []float64{-spanW / 6.0, spanW / 6.0} {
		bodyB.AddBox(wx, winMidY, mz, 0.036, winH, 0.024)
	}
	bodyB.AddBox(wx, winMidY, 0, 0.036, 0.024, spanW)
}

func mphbBuildPoliceDoor(bodyB, intB, glassB *mphbBuilder, doorW, y0, winBot, winTop, pivotX, pivotZ, rotY float64) {
	cx := pivotX + doorW*0.5
	// Lower solid paneled timber door leaf.
	bodyB.addRotBox(cx, (y0+winBot)*0.5, pivotZ, doorW, winBot-y0, 0.048, rotY, pivotX, pivotZ)
	// Raised center stile & rails.
	bodyB.addRotBox(cx, (y0+winBot)*0.5, pivotZ+0.028, 0.055, winBot-y0, 0.018, rotY, pivotX, pivotZ)
	for _, ry := range []float64{y0 + 0.04, y0 + (winBot-y0)*0.34, y0 + (winBot-y0)*0.67, winBot - 0.02} {
		bodyB.addRotBox(cx, ry, pivotZ+0.028, doorW-0.02, 0.048, 0.018, rotY, pivotX, pivotZ)
	}
	// Small "PULL TO OPEN" phone hatch plaque on left door panel.
	intB.addRotBox(pivotX+doorW*0.26, 1.12, pivotZ+0.034, 0.16, 0.22, 0.014, rotY, pivotX, pivotZ)
	// Exterior door handle on right stile.
	intB.addRotBox(pivotX+doorW-0.055, 1.02, pivotZ+0.044, 0.024, 0.16, 0.026, rotY, pivotX, pivotZ)

	// Upper 6-pane window.
	winH := winTop - winBot
	winMidY := (winBot + winTop) * 0.5
	bodyB.addRotBox(pivotX+0.028, winMidY, pivotZ, 0.056, winH+0.04, 0.048, rotY, pivotX, pivotZ)
	bodyB.addRotBox(pivotX+doorW-0.028, winMidY, pivotZ, 0.056, winH+0.04, 0.048, rotY, pivotX, pivotZ)
	bodyB.addRotBox(cx, winTop+0.02, pivotZ, doorW, 0.044, 0.048, rotY, pivotX, pivotZ)
	glassB.addRotBox(cx, winMidY, pivotZ, doorW-0.08, winH-0.02, 0.012, rotY, pivotX, pivotZ)
	for _, mx := range []float64{-doorW * 0.16, doorW * 0.16} {
		bodyB.addRotBox(cx+mx, winMidY, pivotZ, 0.024, winH, 0.034, rotY, pivotX, pivotZ)
	}
	bodyB.addRotBox(cx, winMidY, pivotZ, doorW-0.08, 0.024, 0.034, rotY, pivotX, pivotZ)
}

// -----------------------------------------------------------------------------
// Style 5: Cyberpunk Futuristic Holo-Comms Pod
// -----------------------------------------------------------------------------

func mphbBuildCyberpunk(bodyB, intB, glassB, glowB *mphbBuilder, cfg mphbNormalizedOpts, rng *mphbRNG) {
	const (
		w      = 1.00
		d      = 1.00
		halfW  = w * 0.5
		halfD  = d * 0.5
		baseH  = 0.12
		hoodY0 = 2.04
	)

	// Beveled dark-metallic deck platform with glowing under-edge neon strips.
	bodyB.AddCylinder(0, 0, baseH*0.55, 0, 0.62, 0.58, 8, true, true)
	bodyB.AddCylinder(0, baseH*0.55, baseH, 0, 0.56, 0.54, 8, true, true)
	glowB.AddBox(0, baseH*0.55, 0.48, 0.52, 0.022, 0.024)
	glowB.AddBox(-0.48, baseH*0.55, 0, 0.024, 0.022, 0.52)
	glowB.AddBox(0.48, baseH*0.55, 0, 0.024, 0.022, 0.52)

	// Armored rear tech spine (-Z) with vertical cooling ribs & neon side rails.
	bodyB.AddBox(0, (baseH+hoodY0)*0.5, -0.36, 0.56, hoodY0-baseH, 0.16)
	intB.AddBox(0, (baseH+hoodY0)*0.5, -0.45, 0.36, hoodY0-baseH-0.16, 0.05)
	for _, sx := range []float64{-1, 1} {
		// Vertical neon accent strips flanking the rear spine.
		glowB.AddBox(sx*0.30, (baseH+hoodY0)*0.5, -0.31, 0.022, hoodY0-baseH-0.14, 0.026)
		// Canted front/side structural pylons.
		bodyB.AddBox(sx*0.43, (baseH+hoodY0)*0.5, 0.18, 0.075, hoodY0-baseH, 0.11)
		glowB.AddBox(sx*0.47, (baseH+hoodY0)*0.5, 0.21, 0.018, hoodY0-baseH-0.20, 0.020)
	}

	// Curved wrap-around privacy visor glass on left and right arcs.
	glassB.addCurvedPanel(0, 0.42, hoodY0-0.06, 0.0, 0.46, 0.016, -math.Pi*0.86, -math.Pi*0.22, 10)
	glassB.addCurvedPanel(0, 0.42, hoodY0-0.06, 0.0, 0.46, 0.016, math.Pi*0.22, math.Pi*0.86, 10)
	// Lower armored side skirt guards.
	bodyB.addCurvedPanel(0, baseH, 0.44, 0.0, 0.47, 0.034, -math.Pi*0.86, -math.Pi*0.22, 8)
	bodyB.addCurvedPanel(0, baseH, 0.44, 0.0, 0.47, 0.034, math.Pi*0.22, math.Pi*0.86, 8)

	// Front hinged futuristic visor door (+Z).
	doorW := 0.74
	pivotX := -doorW * 0.5
	pivotZ := 0.38
	rotY := -cfg.doorRad
	cx := pivotX + doorW*0.5
	doorY0 := baseH + 0.02
	doorY1 := hoodY0 - 0.04
	doorMidY := (doorY0 + doorY1) * 0.5
	// Angled metallic door frame stiles & rails.
	bodyB.addRotBox(pivotX+0.028, doorMidY, pivotZ, 0.056, doorY1-doorY0, 0.036, rotY, pivotX, pivotZ)
	bodyB.addRotBox(pivotX+doorW-0.028, doorMidY, pivotZ, 0.056, doorY1-doorY0, 0.036, rotY, pivotX, pivotZ)
	bodyB.addRotBox(cx, doorY0+0.12, pivotZ, doorW, 0.24, 0.038, rotY, pivotX, pivotZ)
	bodyB.addRotBox(cx, doorY1-0.03, pivotZ, doorW, 0.06, 0.038, rotY, pivotX, pivotZ)
	// Tinted visor glass panel.
	glassB.addRotBox(cx, (doorY0+0.24+doorY1-0.06)*0.5, pivotZ, doorW-0.10, doorY1-doorY0-0.30, 0.014, rotY, pivotX, pivotZ)
	// Neon biometric lock bar on door edge.
	glowB.addRotBox(pivotX+doorW-0.035, 1.12, pivotZ+0.024, 0.020, 0.32, 0.016, rotY, pivotX, pivotZ)

	// Cantilevered armored tech hood with cooling louvers and dorsal comms mast.
	bodyB.AddBox(0, hoodY0+0.09, 0.04, w+0.08, 0.18, d+0.14)
	bodyB.addTiltedBox(0, hoodY0+0.21, -0.02, w*0.82, 0.09, d*0.86, 0.08)
	// Front glowing status header strip.
	glowB.AddBox(0, hoodY0+0.09, halfD+0.115, w*0.72, 0.048, 0.020)
	// Dorsal comms antenna mast.
	antX := 0.24 + rng.Signed(0.03)
	intB.AddCylinder(antX, hoodY0+0.22, hoodY0+0.44, -0.22, 0.020, 0.008, 8, true, true)
	glowB.AddCylinder(antX, hoodY0+0.44, hoodY0+0.48, -0.22, 0.014, 0.014, 8, true, true)

	// Interior holo-console pedestal, angled holographic display, and overhead ring light.
	intB.AddBox(0, 0.56, -0.18, 0.34, 0.88, 0.20)
	intB.addTiltedBox(0, 1.02, -0.10, 0.44, 0.045, 0.26, 0.38)
	// Floating holographic emitter screen.
	glowB.addTiltedBox(0, 1.36, -0.16, 0.46, 0.30, 0.014, -0.16)
	// Overhead interior ring/bar light.
	glowB.AddBox(0, hoodY0-0.02, 0.04, 0.42, 0.024, 0.42)
}

// -----------------------------------------------------------------------------
// Shared Interior Payphone Helper
// -----------------------------------------------------------------------------

func mphbAddWallPayphone(b *mphbBuilder, cx, cy, cz float64, rng *mphbRNG) {
	// Main coin-box chassis.
	b.AddBox(cx, cy, cz, 0.24, 0.42, 0.14)
	// Coin return pocket & keypad/dial bezel.
	b.AddBox(cx, cy+0.06, cz+0.075, 0.14, 0.14, 0.025)
	b.AddBox(cx, cy-0.12, cz+0.075, 0.10, 0.08, 0.025)
	// Handset resting on left side hook.
	hx := cx - 0.145
	tilt := rng.Signed(0.06)
	b.addRotBox(hx, cy+0.02, cz+0.02, 0.042, 0.22, 0.045, tilt, hx, cz+0.02)
	b.AddBox(hx, cy+0.11, cz+0.04, 0.052, 0.055, 0.058)
	b.AddBox(hx, cy-0.07, cz+0.04, 0.052, 0.055, 0.058)
	// Armored handset cord drop.
	b.AddCylinder(hx+0.015, cy-0.22, cy-0.07, cz+0.02, 0.010, 0.010, 6, true, true)
}

// -----------------------------------------------------------------------------
// Geometry Builder (Outward Unit Normals & Clean UVs)
// -----------------------------------------------------------------------------

type mphbBuilder struct {
	pos [][3]float64
	nrm [][3]float64
	uv  [][2]float64
	idx []uint32
}

func (b *mphbBuilder) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64, desiredNormal [3]float64) {
	e1 := mphbVecSub(p1, p0)
	e2 := mphbVecSub(p2, p0)
	fn := mphbVecCross(e1, e2)
	if mphbVecLen(fn) < 1e-12 {
		return
	}
	n := mphbVecNorm(desiredNormal)
	if mphbVecDot(fn, n) < 0 {
		p1, p2 = p2, p1
		uv1, uv2 = uv2, uv1
	}
	base := uint32(len(b.pos))
	b.pos = append(b.pos, p0, p1, p2)
	b.nrm = append(b.nrm, n, n, n)
	b.uv = append(b.uv, uv0, uv1, uv2)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mphbBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64, desiredNormal [3]float64) {
	b.AddTri(p0, p1, p2, uv0, uv1, uv2, desiredNormal)
	b.AddTri(p0, p2, p3, uv0, uv2, uv3, desiredNormal)
}

func (b *mphbBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.addRotBox(cx, cy, cz, sx, sy, sz, 0, cx, cz)
}

func (b *mphbBuilder) addRotBox(cx, cy, cz, sx, sy, sz, rotY, pivotX, pivotZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosY := math.Cos(rotY)
	sinY := math.Sin(rotY)

	xform := func(lx, ly, lz float64) [3]float64 {
		wx := cx + lx - pivotX
		wz := cz + lz - pivotZ
		rx := wx*cosY + wz*sinY
		rz := -wx*sinY + wz*cosY
		return [3]float64{pivotX + rx, cy + ly, pivotZ + rz}
	}
	xformN := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx*cosY + nz*sinY, ny, -nx*sinY + nz*cosY}
	}

	c000 := xform(-hx, -hy, -hz)
	c100 := xform(hx, -hy, -hz)
	c110 := xform(hx, hy, -hz)
	c010 := xform(-hx, hy, -hz)
	c001 := xform(-hx, -hy, hz)
	c101 := xform(hx, -hy, hz)
	c111 := xform(hx, hy, hz)
	c011 := xform(-hx, hy, hz)

	u00 := [2]float64{0, 0}
	u10 := [2]float64{1, 0}
	u11 := [2]float64{1, 1}
	u01 := [2]float64{0, 1}

	// +Z front
	b.AddQuad(c001, c101, c111, c011, u00, u10, u11, u01, xformN(0, 0, 1))
	// -Z back
	b.AddQuad(c100, c000, c010, c110, u00, u10, u11, u01, xformN(0, 0, -1))
	// +X right
	b.AddQuad(c101, c100, c110, c111, u00, u10, u11, u01, xformN(1, 0, 0))
	// -X left
	b.AddQuad(c000, c001, c011, c010, u00, u10, u11, u01, xformN(-1, 0, 0))
	// +Y top
	b.AddQuad(c011, c111, c110, c010, u00, u10, u11, u01, xformN(0, 1, 0))
	// -Y bottom
	b.AddQuad(c000, c100, c101, c001, u00, u10, u11, u01, xformN(0, -1, 0))
}

func (b *mphbBuilder) addTiltedBox(cx, cy, cz, sx, sy, sz, pitchX float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosP := math.Cos(pitchX)
	sinP := math.Sin(pitchX)

	xform := func(lx, ly, lz float64) [3]float64 {
		ry := ly*cosP - lz*sinP
		rz := ly*sinP + lz*cosP
		return [3]float64{cx + lx, cy + ry, cz + rz}
	}
	xformN := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx, ny*cosP - nz*sinP, ny*sinP + nz*cosP}
	}

	c000 := xform(-hx, -hy, -hz)
	c100 := xform(hx, -hy, -hz)
	c110 := xform(hx, hy, -hz)
	c010 := xform(-hx, hy, -hz)
	c001 := xform(-hx, -hy, hz)
	c101 := xform(hx, -hy, hz)
	c111 := xform(hx, hy, hz)
	c011 := xform(-hx, hy, hz)

	u00 := [2]float64{0, 0}
	u10 := [2]float64{1, 0}
	u11 := [2]float64{1, 1}
	u01 := [2]float64{0, 1}

	b.AddQuad(c001, c101, c111, c011, u00, u10, u11, u01, xformN(0, 0, 1))
	b.AddQuad(c100, c000, c010, c110, u00, u10, u11, u01, xformN(0, 0, -1))
	b.AddQuad(c101, c100, c110, c111, u00, u10, u11, u01, xformN(1, 0, 0))
	b.AddQuad(c000, c001, c011, c010, u00, u10, u11, u01, xformN(-1, 0, 0))
	b.AddQuad(c011, c111, c110, c010, u00, u10, u11, u01, xformN(0, 1, 0))
	b.AddQuad(c000, c100, c101, c001, u00, u10, u11, u01, xformN(0, -1, 0))
}

func (b *mphbBuilder) AddCylinder(cx, y0, y1, cz, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := rBot - rTop
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		am := (a0 + a1) * 0.5
		n := mphbVecNorm([3]float64{math.Cos(am) * dy, dr, math.Sin(am) * dy})
		b.AddQuad(p00, p10, p11, p01, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1}, n)

		if capTop && rTop > 1e-6 {
			center := [3]float64{cx, y1, cz}
			b.AddTri(center, p11, p01, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [3]float64{0, 1, 0})
		}
		if capBot && rBot > 1e-6 {
			center := [3]float64{cx, y0, cz}
			b.AddTri(center, p00, p10, [2]float64{0.5, 0.5}, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0}, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1}, [3]float64{0, -1, 0})
		}
	}
}

func (b *mphbBuilder) addSteppedPyramid(cx, baseY, cz, bw, bd, tw, td, h float64) {
	bhx, bhz := bw*0.5, bd*0.5
	thx, thz := tw*0.5, td*0.5
	y0, y1 := baseY, baseY+h

	b00 := [3]float64{cx - bhx, y0, cz - bhz}
	b10 := [3]float64{cx + bhx, y0, cz - bhz}
	b11 := [3]float64{cx + bhx, y0, cz + bhz}
	b01 := [3]float64{cx - bhx, y0, cz + bhz}

	t00 := [3]float64{cx - thx, y1, cz - thz}
	t10 := [3]float64{cx + thx, y1, cz - thz}
	t11 := [3]float64{cx + thx, y1, cz + thz}
	t01 := [3]float64{cx - thx, y1, cz + thz}

	u00 := [2]float64{0, 0}
	u10 := [2]float64{1, 0}
	u11 := [2]float64{1, 1}
	u01 := [2]float64{0, 1}

	// Front (+Z)
	b.AddQuad(b01, b11, t11, t01, u00, u10, u11, u01, mphbVecNorm([3]float64{0, bhz - thz, h}))
	// Back (-Z)
	b.AddQuad(b10, b00, t00, t10, u00, u10, u11, u01, mphbVecNorm([3]float64{0, bhz - thz, -h}))
	// Right (+X)
	b.AddQuad(b11, b10, t10, t11, u00, u10, u11, u01, mphbVecNorm([3]float64{h, bhx - thx, 0}))
	// Left (-X)
	b.AddQuad(b00, b01, t01, t00, u00, u10, u11, u01, mphbVecNorm([3]float64{-h, bhx - thx, 0}))
	// Top (+Y)
	b.AddQuad(t01, t11, t10, t00, u00, u10, u11, u01, [3]float64{0, 1, 0})
	// Bottom (-Y)
	b.AddQuad(b00, b10, b11, b01, u00, u10, u11, u01, [3]float64{0, -1, 0})
}

// addArchDome creates a smooth cross-arched domed roof (iconic British K6 profile).
func (b *mphbBuilder) addArchDome(cx, baseY, cz, width, depth, archH float64, segsX, segsZ int) {
	hx, hz := width*0.5, depth*0.5
	domeY := func(u, v float64) float64 {
		// u, v in [-1, 1]; smooth K6 vaulted dome peaking at center and arching along edges.
		ax := math.Sqrt(math.Max(0, 1.0-0.82*u*u))
		az := math.Sqrt(math.Max(0, 1.0-0.82*v*v))
		return baseY + archH*ax*az
	}

	// Top curved dome surface.
	for ix := 0; ix < segsX; ix++ {
		fx0 := float64(ix) / float64(segsX)
		fx1 := float64(ix+1) / float64(segsX)
		u0 := -1 + 2*fx0
		u1 := -1 + 2*fx1
		for iz := 0; iz < segsZ; iz++ {
			fz0 := float64(iz) / float64(segsZ)
			fz1 := float64(iz+1) / float64(segsZ)
			v0 := -1 + 2*fz0
			v1 := -1 + 2*fz1

			p00 := [3]float64{cx + u0*hx, domeY(u0, v0), cz + v0*hz}
			p10 := [3]float64{cx + u1*hx, domeY(u1, v0), cz + v0*hz}
			p11 := [3]float64{cx + u1*hx, domeY(u1, v1), cz + v1*hz}
			p01 := [3]float64{cx + u0*hx, domeY(u0, v1), cz + v1*hz}

			// Compute outward normal from surface tangent cross product.
			t1 := mphbVecSub(p10, p00)
			t2 := mphbVecSub(p01, p00)
			n := mphbVecCross(t2, t1)
			if n[1] < 0 {
				n = mphbVecScale(n, -1)
			}
			b.AddQuad(p00, p01, p11, p10, [2]float64{fx0, fz0}, [2]float64{fx0, fz1}, [2]float64{fx1, fz1}, [2]float64{fx1, fz0}, mphbVecNorm(n))
		}
	}

	// Four arched side spandrel walls closing the dome down to baseY.
	for ix := 0; ix < segsX; ix++ {
		fx0 := float64(ix) / float64(segsX)
		fx1 := float64(ix+1) / float64(segsX)
		u0 := -1 + 2*fx0
		u1 := -1 + 2*fx1
		// Front (+Z, v=1)
		b.AddQuad(
			[3]float64{cx + u0*hx, baseY, cz + hz},
			[3]float64{cx + u1*hx, baseY, cz + hz},
			[3]float64{cx + u1*hx, domeY(u1, 1), cz + hz},
			[3]float64{cx + u0*hx, domeY(u0, 1), cz + hz},
			[2]float64{fx0, 0}, [2]float64{fx1, 0}, [2]float64{fx1, 1}, [2]float64{fx0, 1},
			[3]float64{0, 0, 1},
		)
		// Back (-Z, v=-1)
		b.AddQuad(
			[3]float64{cx + u1*hx, baseY, cz - hz},
			[3]float64{cx + u0*hx, baseY, cz - hz},
			[3]float64{cx + u0*hx, domeY(u0, -1), cz - hz},
			[3]float64{cx + u1*hx, domeY(u1, -1), cz - hz},
			[2]float64{fx0, 0}, [2]float64{fx1, 0}, [2]float64{fx1, 1}, [2]float64{fx0, 1},
			[3]float64{0, 0, -1},
		)
	}
	for iz := 0; iz < segsZ; iz++ {
		fz0 := float64(iz) / float64(segsZ)
		fz1 := float64(iz+1) / float64(segsZ)
		v0 := -1 + 2*fz0
		v1 := -1 + 2*fz1
		// Right (+X, u=1)
		b.AddQuad(
			[3]float64{cx + hx, baseY, cz + v1*hz},
			[3]float64{cx + hx, baseY, cz + v0*hz},
			[3]float64{cx + hx, domeY(1, v0), cz + v0*hz},
			[3]float64{cx + hx, domeY(1, v1), cz + v1*hz},
			[2]float64{fz0, 0}, [2]float64{fz1, 0}, [2]float64{fz1, 1}, [2]float64{fz0, 1},
			[3]float64{1, 0, 0},
		)
		// Left (-X, u=-1)
		b.AddQuad(
			[3]float64{cx - hx, baseY, cz + v0*hz},
			[3]float64{cx - hx, baseY, cz + v1*hz},
			[3]float64{cx - hx, domeY(-1, v1), cz + v1*hz},
			[3]float64{cx - hx, domeY(-1, v0), cz + v0*hz},
			[2]float64{fz0, 0}, [2]float64{fz1, 0}, [2]float64{fz1, 1}, [2]float64{fz0, 1},
			[3]float64{-1, 0, 0},
		)
	}
	// Bottom ceiling cap.
	b.AddQuad(
		[3]float64{cx - hx, baseY, cz - hz},
		[3]float64{cx + hx, baseY, cz - hz},
		[3]float64{cx + hx, baseY, cz + hz},
		[3]float64{cx - hx, baseY, cz + hz},
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
		[3]float64{0, -1, 0},
	)
}

// addCurvedPanel builds a watertight cylindrical arc shell with thickness.
func (b *mphbBuilder) addCurvedPanel(cx, y0, y1, cz, radius, thickness, startAngle, endAngle float64, segs int) {
	if segs < 2 {
		segs = 2
	}
	rOut := radius + thickness*0.5
	rIn := math.Max(0.01, radius-thickness*0.5)

	pt := func(r, a, y float64) [3]float64 {
		// Angle 0 points along +Z, +pi/2 along +X.
		return [3]float64{cx + r*math.Sin(a), y, cz + r*math.Cos(a)}
	}

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAngle + (endAngle-startAngle)*t0
		a1 := startAngle + (endAngle-startAngle)*t1
		am := (a0 + a1) * 0.5
		nOut := [3]float64{math.Sin(am), 0, math.Cos(am)}
		nIn := [3]float64{-nOut[0], 0, -nOut[2]}

		o00, o10 := pt(rOut, a0, y0), pt(rOut, a1, y0)
		o11, o01 := pt(rOut, a1, y1), pt(rOut, a0, y1)
		i00, i10 := pt(rIn, a0, y0), pt(rIn, a1, y0)
		i11, i01 := pt(rIn, a1, y1), pt(rIn, a0, y1)

		// Outer face
		b.AddQuad(o00, o10, o11, o01, [2]float64{t0, 0}, [2]float64{t1, 0}, [2]float64{t1, 1}, [2]float64{t0, 1}, nOut)
		// Inner face
		b.AddQuad(i10, i00, i01, i11, [2]float64{t0, 0}, [2]float64{t1, 0}, [2]float64{t1, 1}, [2]float64{t0, 1}, nIn)
		// Top rim
		b.AddQuad(o01, o11, i11, i01, [2]float64{t0, 0}, [2]float64{t1, 0}, [2]float64{t1, 1}, [2]float64{t0, 1}, [3]float64{0, 1, 0})
		// Bottom rim
		b.AddQuad(i00, i10, o10, o00, [2]float64{t0, 0}, [2]float64{t1, 0}, [2]float64{t1, 1}, [2]float64{t0, 1}, [3]float64{0, -1, 0})
	}

	// End caps at startAngle and endAngle.
	nStart := [3]float64{-math.Cos(startAngle), 0, math.Sin(startAngle)}
	b.AddQuad(pt(rIn, startAngle, y0), pt(rOut, startAngle, y0), pt(rOut, startAngle, y1), pt(rIn, startAngle, y1),
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}, nStart)
	nEnd := [3]float64{math.Cos(endAngle), 0, -math.Sin(endAngle)}
	b.AddQuad(pt(rOut, endAngle, y0), pt(rIn, endAngle, y0), pt(rIn, endAngle, y1), pt(rOut, endAngle, y1),
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}, nEnd)
}

func (b *mphbBuilder) GroundAndScale(shiftY, scale float64) {
	for i := range b.pos {
		b.pos[i][0] *= scale
		b.pos[i][1] = (b.pos[i][1] + shiftY) * scale
		b.pos[i][2] *= scale
	}
}

func (b *mphbBuilder) ToMesh() render3d.Mesh {
	n := len(b.pos)
	positions := make([]math3d.Vec3, n)
	normals := make([]math3d.Vec3, n)
	uvs := make([]math3d.Vec2, n)
	for i := 0; i < n; i++ {
		positions[i] = math3d.Vec3{
			X: float32(b.pos[i][0]),
			Y: float32(b.pos[i][1]),
			Z: float32(b.pos[i][2]),
		}
		normals[i] = math3d.Vec3{
			X: float32(b.nrm[i][0]),
			Y: float32(b.nrm[i][1]),
			Z: float32(b.nrm[i][2]),
		}
		uvs[i] = math3d.Vec2{
			X: float32(b.uv[i][0]),
			Y: float32(b.uv[i][1]),
		}
	}
	indices := make([]uint32, len(b.idx))
	copy(indices, b.idx)
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	})
}

// -----------------------------------------------------------------------------
// Deterministic PRNG, Color & Math Utilities
// -----------------------------------------------------------------------------

type mphbRNG struct {
	state uint64
}

func mphbNewRNG(seed int64) *mphbRNG {
	return &mphbRNG{state: uint64(seed)}
}

func (r *mphbRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mphbRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mphbRNG) Signed(amp float64) float64 {
	return (r.Float64()*2.0 - 1.0) * amp
}

func mphbCombinedBounds(builders ...*mphbBuilder) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, b := range builders {
		for _, p := range b.pos {
			for k := 0; k < 3; k++ {
				if p[k] < bMin[k] {
					bMin[k] = p[k]
				}
				if p[k] > bMax[k] {
					bMax[k] = p[k]
				}
			}
		}
	}
	return bMin, bMax
}

func mphbParseHexColor(s string) ([3]float64, string, error) {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := mphbSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mphbSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mphbSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mphbSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mphbIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mphbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mphbVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mphbVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mphbVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mphbVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mphbVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mphbVecNorm(a [3]float64) [3]float64 {
	l := mphbVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mphbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshphonebooth-*.tmp")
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
