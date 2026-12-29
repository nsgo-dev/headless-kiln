package authormeshlightmap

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
	mlampDefaultStyle        = "streetlamp"
	mlampDefaultBodyColor    = "#2a2e34"
	mlampDefaultGlowStrength = 2.5

	mlampGlowAmber = "#ffcc66"
	mlampGlowCyan  = "#66eeff"
	mlampGlowWhite = "#fff2d6"
)

// MeshLampOptions configures BuildMeshLamp and WriteMeshLampGLB.
type MeshLampOptions struct {
	Style        string
	Height       float64
	BodyColor    string
	GlowColor    string
	GlowStrength float64
}

// DefaultMeshLampOptions returns the default procedural lighting prop options.
func DefaultMeshLampOptions() MeshLampOptions {
	return MeshLampOptions{
		Style:        mlampDefaultStyle,
		Height:       0,
		BodyColor:    mlampDefaultBodyColor,
		GlowColor:    "",
		GlowStrength: mlampDefaultGlowStrength,
	}
}

// MeshLampReport summarizes a BuildMeshLamp or WriteMeshLampGLB run.
type MeshLampReport struct {
	Output       string     `json:"output,omitempty"`
	Style        string     `json:"style"`
	Height       float64    `json:"height"`
	GlowColor    string     `json:"glowColor"`
	GlowStrength float64    `json:"glowStrength"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mlampNormalizedOpts struct {
	style        string
	height       float64
	bodyColor    [3]float64
	glowColorHex string
	glowColor    [3]float64
	glowStrength float64
}

func mlampDefaultHeightForStyle(style string) float64 {
	switch style {
	case "streetlamp", "scifi":
		return 3.5
	case "bollard":
		return 1.0
	case "torch":
		return 0.6
	case "lantern":
		return 0.4
	default:
		return 3.5
	}
}

func mlampDefaultGlowForStyle(style string) string {
	switch style {
	case "scifi":
		return mlampGlowCyan
	case "bollard":
		return mlampGlowWhite
	default:
		return mlampGlowAmber
	}
}

func mlampNormalizeOptions(opts MeshLampOptions) (mlampNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mlampDefaultStyle
	}
	switch style {
	case "streetlamp", "torch", "lantern", "bollard", "scifi":
	default:
		return mlampNormalizedOpts{}, fmt.Errorf("gen mesh lamp: unsupported style %q (want streetlamp, torch, lantern, bollard, or scifi)", opts.Style)
	}

	height := opts.Height
	if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
		return mlampNormalizedOpts{}, fmt.Errorf("gen mesh lamp: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = mlampDefaultHeightForStyle(style)
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = mlampDefaultBodyColor
	}
	bodyColor, _, err := mlampParseHexColor(bodyHex)
	if err != nil {
		return mlampNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	glowHex := strings.TrimSpace(opts.GlowColor)
	if glowHex == "" {
		glowHex = mlampDefaultGlowForStyle(style)
	}
	glowColor, glowCanonHex, err := mlampParseHexColor(glowHex)
	if err != nil {
		return mlampNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	glowStrength := opts.GlowStrength
	if math.IsNaN(glowStrength) || math.IsInf(glowStrength, 0) || glowStrength < 0 {
		return mlampNormalizedOpts{}, fmt.Errorf("gen mesh lamp: glow-strength must be finite and >= 0, got %v", opts.GlowStrength)
	}

	return mlampNormalizedOpts{
		style:        style,
		height:       height,
		bodyColor:    bodyColor,
		glowColorHex: glowCanonHex,
		glowColor:    glowColor,
		glowStrength: glowStrength,
	}, nil
}

// BuildMeshLamp builds a grounded multi-material procedural game lighting prop.
func BuildMeshLamp(opts MeshLampOptions) (*scenemodel.Built, MeshLampReport, error) {
	cfg, err := mlampNormalizeOptions(opts)
	if err != nil {
		return nil, MeshLampReport{}, err
	}

	body := &mlampBuilder{}
	glow := &mlampBuilder{}

	switch cfg.style {
	case "streetlamp":
		mlampBuildStreetlamp(body, glow)
	case "torch":
		mlampBuildTorch(body, glow)
	case "lantern":
		mlampBuildLantern(body, glow)
	case "bollard":
		mlampBuildBollard(body, glow)
	case "scifi":
		mlampBuildSciFi(body, glow)
	}

	if len(body.pos) == 0 || len(glow.pos) == 0 {
		return nil, MeshLampReport{}, fmt.Errorf("gen mesh lamp: style %q produced incomplete geometry", cfg.style)
	}

	// Ground at Y = 0 and scale uniformly to target height.
	bMin, bMax := mlampCombinedBounds(body, glow)
	rawHeight := bMax[1] - bMin[1]
	if rawHeight <= 1e-9 {
		return nil, MeshLampReport{}, fmt.Errorf("gen mesh lamp: degenerate height for style %q", cfg.style)
	}
	scale := cfg.height / rawHeight
	shiftY := -bMin[1]
	body.GroundAndScale(shiftY, scale)
	glow.GroundAndScale(shiftY, scale)

	bMin, bMax = mlampCombinedBounds(body, glow)
	// Clamp tiny floating-point residual at ground plane to exact 0.
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	bodyMetallic := float32(0.78)
	bodyRoughness := float32(0.36)
	switch cfg.style {
	case "torch":
		bodyMetallic = 0.55
		bodyRoughness = 0.52
	case "scifi":
		bodyMetallic = 0.85
		bodyRoughness = 0.28
	}

	bodyMat := scenemodel.Material{
		Name:        "lamp_body",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.bodyColor[0]),
			Y: float32(cfg.bodyColor[1]),
			Z: float32(cfg.bodyColor[2]),
			W: 1,
		},
		Metallic:  bodyMetallic,
		Roughness: bodyRoughness,
	}

	glowMat := scenemodel.Material{
		Name: "lamp_glow",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glowColor[0]),
			Y: float32(cfg.glowColor[1]),
			Z: float32(cfg.glowColor[2]),
			W: 1,
		},
		Metallic:  0.0,
		Roughness: 0.18,
		Emissive: math3d.Vec3{
			X: float32(cfg.glowColor[0] * cfg.glowStrength),
			Y: float32(cfg.glowColor[1] * cfg.glowStrength),
			Z: float32(cfg.glowColor[2] * cfg.glowStrength),
		},
	}

	parts := []scenemodel.Part{
		{
			Mesh:       body.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   bodyMat,
		},
		{
			Mesh:       glow.ToMesh(),
			MeshID:     2,
			MaterialID: 2,
			Material:   glowMat,
		},
	}

	nodeName := "lamp_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshLampReport{}, fmt.Errorf("gen mesh lamp: attach node: %w", err)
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

	rep := MeshLampReport{
		Style:        cfg.style,
		Height:       cfg.height,
		GlowColor:    cfg.glowColorHex,
		GlowStrength: cfg.glowStrength,
		Vertices:     len(body.pos) + len(glow.pos),
		Triangles:    (len(body.idx) + len(glow.idx)) / 3,
		Submeshes:    len(parts),
		BoundsMin:    mlampCleanVec3(bMin),
		BoundsMax:    mlampCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshLampGLB generates a lighting prop mesh and writes it atomically to outPath.
func WriteMeshLampGLB(outPath string, opts MeshLampOptions) (MeshLampReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshLampReport{}, errors.New("gen mesh lamp: output path is required")
	}

	built, rep, err := BuildMeshLamp(opts)
	if err != nil {
		return MeshLampReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshLampReport{}, fmt.Errorf("gen mesh lamp: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshLampReport{}, fmt.Errorf("gen mesh lamp: mkdir: %w", err)
	}
	if err := mlampWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshLampReport{}, fmt.Errorf("gen mesh lamp: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style builders (canonical units; grounded and scaled to opts.Height afterwards)
// -----------------------------------------------------------------------------

// mlampBuildStreetlamp builds a classic Victorian/city cast-iron streetlamp (~3.5m).
func mlampBuildStreetlamp(body, glow *mlampBuilder) {
	// Stepped octagonal plinth base.
	body.AddPrism(0, 0, 0.00, 0.14, 0.26, 0.24, 8, math.Pi/8, true, true)
	body.AddPrism(0, 0, 0.14, 0.34, 0.21, 0.16, 8, math.Pi/8, true, true)
	body.AddPrism(0, 0, 0.34, 0.44, 0.18, 0.15, 8, math.Pi/8, true, true)
	body.AddPrism(0, 0, 0.44, 0.62, 0.14, 0.09, 8, math.Pi/8, true, true)

	// Tapered cast-iron main post with decorative collar rings.
	body.AddPrism(0, 0, 0.62, 2.74, 0.085, 0.048, 12, 0, false, true)
	body.AddPrism(0, 0, 1.56, 1.64, 0.095, 0.095, 12, 0, true, true)
	body.AddPrism(0, 0, 2.66, 2.75, 0.078, 0.068, 12, 0, true, true)

	// Arched top bracket arm curving over +X toward the lantern head.
	const armSegs = 10
	armPts := make([][3]float64, armSegs+1)
	for i := 0; i <= armSegs; i++ {
		t := float64(i) / float64(armSegs)
		theta := math.Pi * (1.0 - t) // pi -> 0
		x := 0.29 + 0.29*math.Cos(theta)
		y := 2.74 + 0.62*math.Sin(theta*0.85) + 0.12*t
		armPts[i] = [3]float64{x, y, 0}
	}
	for i := 0; i < armSegs; i++ {
		t0 := float64(i) / float64(armSegs)
		t1 := float64(i+1) / float64(armSegs)
		r0 := 0.036*(1.0-0.35*t0) + 0.014
		r1 := 0.036*(1.0-0.35*t1) + 0.014
		body.AddTube(armPts[i], armPts[i+1], r0, r1, 8, i == 0, i == armSegs-1)
	}

	// Diagonal scroll support brace under the arm.
	body.AddTube([3]float64{0.04, 2.42, 0}, [3]float64{0.34, 3.08, 0}, 0.020, 0.016, 8, true, true)

	// Hexagonal lantern housing suspended from the arm tip.
	lx := armPts[armSegs][0]
	topY := armPts[armSegs][1]
	// Finial and stepped hexagonal pagoda roof.
	body.AddPrism(lx, 0, topY+0.02, topY+0.12, 0.022, 0.004, 6, 0, true, true)
	body.AddPrism(lx, 0, topY-0.10, topY+0.02, 0.175, 0.032, 6, 0, true, true)
	body.AddPrism(lx, 0, topY-0.14, topY-0.10, 0.185, 0.175, 6, 0, true, true)

	// Lower lantern cup and finial drop.
	cupTopY := topY - 0.44
	cupBotY := topY - 0.50
	body.AddPrism(lx, 0, cupBotY, cupTopY, 0.085, 0.118, 6, 0, true, true)
	body.AddPrism(lx, 0, cupBotY-0.06, cupBotY, 0.012, 0.045, 6, 0, true, true)

	// 6 hexagonal corner mullions framing the glass core.
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2.0 * math.Pi / 6.0)
		p0 := [3]float64{lx + 0.108*math.Cos(ang), cupTopY, 0.108 * math.Sin(ang)}
		p1 := [3]float64{lx + 0.155*math.Cos(ang), topY - 0.13, 0.155 * math.Sin(ang)}
		body.AddTube(p0, p1, 0.010, 0.010, 6, true, true)
	}

	// Emissive hexagonal glass core inside the lantern housing.
	glow.AddPrism(lx, 0, cupTopY+0.005, topY-0.135, 0.088, 0.130, 6, 0, true, true)
}

// mlampBuildTorch builds a medieval wall-sconce torch (~0.6m).
func mlampBuildTorch(body, glow *mlampBuilder) {
	// Wall-mount iron backplate at Z = -0.14.
	body.AddBox(-0.045, 0.00, -0.155, 0.045, 0.32, -0.130)
	// Decorative beveled top/bottom rivets on backplate.
	body.AddBox(-0.055, 0.02, -0.150, 0.055, 0.055, -0.125)
	body.AddBox(-0.055, 0.265, -0.150, 0.055, 0.30, -0.125)

	// Upper and lower wall bracket arms + rings clamping the handle.
	body.AddBox(-0.016, 0.21, -0.135, 0.016, 0.24, -0.015)
	body.AddBox(-0.014, 0.08, -0.135, 0.014, 0.105, -0.055)
	body.AddPrism(0, 0.00, 0.205, 0.245, 0.038, 0.038, 10, 0, true, true)
	body.AddPrism(0, -0.042, 0.075, 0.108, 0.032, 0.032, 10, 0, true, true)

	// Angled wooden/iron torch handle rising forward (+Z).
	pBase := [3]float64{0, 0.02, -0.07}
	pHead := [3]float64{0, 0.40, 0.06}
	body.AddTube(pBase, pHead, 0.016, 0.024, 10, true, true)
	// Bottom iron pommel cap.
	body.AddSphere(pBase[0], pBase[1], pBase[2], 0.020, 0.020, 0.020, 8, 6)

	// Iron fire-basket cup at the top of the handle.
	cx, cy, cz := pHead[0], pHead[1], pHead[2]
	body.AddPrism(cx, cz, cy-0.02, cy+0.03, 0.028, 0.058, 8, math.Pi/8, true, true)
	body.AddPrism(cx, cz, cy+0.07, cy+0.09, 0.068, 0.072, 8, math.Pi/8, true, true)
	// 4 fire-basket vertical ribs.
	for i := 0; i < 4; i++ {
		ang := float64(i)*(math.Pi/2.0) + math.Pi/4.0
		rBot := 0.052
		rTop := 0.068
		p0 := [3]float64{cx + rBot*math.Cos(ang), cy + 0.02, cz + rBot*math.Sin(ang)}
		p1 := [3]float64{cx + rTop*math.Cos(ang), cy + 0.095, cz + rTop*math.Sin(ang)}
		body.AddTube(p0, p1, 0.007, 0.007, 6, true, true)
	}

	// Sculpted glowing emissive flame rising from the fire-basket.
	glow.AddSphere(cx, cy+0.065, cz, 0.048, 0.058, 0.048, 10, 8)
	glow.AddPrism(cx, cz, cy+0.07, cy+0.165, 0.044, 0.014, 10, 0, false, true)
	glow.AddPrism(cx, cz, cy+0.155, cy+0.200, 0.016, 0.002, 8, 0, false, true)
}

// mlampBuildLantern builds a portable/hanging hexagonal iron lantern (~0.4m).
func mlampBuildLantern(body, glow *mlampBuilder) {
	// Flat stepped hexagonal base.
	body.AddPrism(0, 0, 0.000, 0.024, 0.115, 0.108, 6, 0, true, true)
	body.AddPrism(0, 0, 0.024, 0.052, 0.102, 0.092, 6, 0, true, true)

	// 6 slender corner iron struts.
	for i := 0; i < 6; i++ {
		ang := float64(i) * (2.0 * math.Pi / 6.0)
		p0 := [3]float64{0.088 * math.Cos(ang), 0.048, 0.088 * math.Sin(ang)}
		p1 := [3]float64{0.094 * math.Cos(ang), 0.252, 0.094 * math.Sin(ang)}
		body.AddTube(p0, p1, 0.007, 0.007, 6, true, true)
	}

	// Upper hexagonal gallery rim & pointed cap roof.
	body.AddPrism(0, 0, 0.246, 0.272, 0.104, 0.112, 6, 0, true, true)
	body.AddPrism(0, 0, 0.272, 0.340, 0.112, 0.026, 6, 0, true, true)
	body.AddPrism(0, 0, 0.340, 0.358, 0.032, 0.022, 6, 0, true, true)

	// Hanging bail ring (torus in XY plane).
	body.AddTorus([3]float64{0, 0.376, 0}, [3]float64{0, 0, 1}, 0.022, 0.005, 16, 8)

	// Glowing inner hexagonal glass core.
	glow.AddPrism(0, 0, 0.052, 0.246, 0.072, 0.076, 6, 0, true, true)
}

// mlampBuildBollard builds a modern pathway bollard light (~1.0m).
func mlampBuildBollard(body, glow *mlampBuilder) {
	// Grounded anchor flange base + chamfered collar.
	body.AddPrism(0, 0, 0.000, 0.040, 0.128, 0.122, 16, 0, true, true)
	body.AddPrism(0, 0, 0.040, 0.075, 0.115, 0.094, 16, 0, true, true)

	// Main cylindrical shaft.
	body.AddPrism(0, 0, 0.075, 0.720, 0.092, 0.092, 16, 0, false, true)

	// 4 vertical guard ribs framing the recessed light band.
	for i := 0; i < 4; i++ {
		ang := float64(i) * (math.Pi / 2.0)
		p0 := [3]float64{0.088 * math.Cos(ang), 0.715, 0.088 * math.Sin(ang)}
		p1 := [3]float64{0.088 * math.Cos(ang), 0.905, 0.088 * math.Sin(ang)}
		body.AddTube(p0, p1, 0.0085, 0.0085, 6, true, true)
	}

	// Top cap and chamfered crown.
	body.AddPrism(0, 0, 0.900, 0.965, 0.098, 0.098, 16, 0, true, true)
	body.AddPrism(0, 0, 0.965, 1.000, 0.098, 0.072, 16, 0, true, true)

	// Recessed glowing emissive light band near top.
	glow.AddPrism(0, 0, 0.720, 0.900, 0.078, 0.078, 16, 0, true, true)
}

// mlampBuildSciFi builds a sleek angled sci-fi street-light mast (~3.5m).
func mlampBuildSciFi(body, glow *mlampBuilder) {
	// Heavy chamfered octagonal/rectangular base pedestal.
	body.AddBox(-0.22, 0.00, -0.18, 0.22, 0.16, 0.18)
	body.AddBox(-0.16, 0.16, -0.14, 0.16, 0.38, 0.14)

	// Canted futuristic main mast leaning forward (+X).
	mastP0 := [3]float64{0.00, 0.34, 0.00}
	mastP1 := [3]float64{0.34, 3.22, 0.00}
	mastAxis := mlampVecNorm(mlampVecSub(mastP1, mastP0))
	mastSide := [3]float64{0, 0, 1}
	mastFwd := mlampVecNorm(mlampVecCross(mastAxis, mastSide))
	mastCenter := mlampVecScale(mlampVecAdd(mastP0, mastP1), 0.5)
	mastHalfLen := mlampVecLen(mlampVecSub(mastP1, mastP0)) * 0.5

	body.AddOrientedBox(mastCenter, mastFwd, mastAxis, mastSide, 0.075, mastHalfLen, 0.095)

	// Rear structural spine fin along the mast.
	finCenter := mlampVecAdd(mastCenter, mlampVecScale(mastFwd, -0.095))
	body.AddOrientedBox(finCenter, mastFwd, mastAxis, mastSide, 0.032, mastHalfLen*0.86, 0.035)

	// Cantilevered aerodynamic head housing.
	headP0 := [3]float64{0.24, 3.24, 0.00}
	headP1 := [3]float64{1.22, 3.44, 0.00}
	headAxis := mlampVecNorm(mlampVecSub(headP1, headP0))
	headUp := mlampVecNorm(mlampVecCross(mastSide, headAxis))
	headCenter := mlampVecScale(mlampVecAdd(headP0, headP1), 0.5)
	headHalfLen := mlampVecLen(mlampVecSub(headP1, headP0)) * 0.5

	body.AddOrientedBox(headCenter, headAxis, headUp, mastSide, headHalfLen, 0.055, 0.16)
	// Upper cowl ridge.
	cowlCenter := mlampVecAdd(headCenter, mlampVecScale(headUp, 0.065))
	body.AddOrientedBox(cowlCenter, headAxis, headUp, mastSide, headHalfLen*0.72, 0.025, 0.10)

	// Emissive LED panel on the underside of the cantilevered head housing.
	ledCenter := mlampVecAdd(
		mlampVecAdd(headCenter, mlampVecScale(headAxis, 0.08)),
		mlampVecScale(headUp, -0.058),
	)
	glow.AddOrientedBox(ledCenter, headAxis, headUp, mastSide, headHalfLen*0.76, 0.018, 0.115)

	// Slim vertical accent light strip embedded on the front edge of the mast.
	stripCenter := mlampVecAdd(mastCenter, mlampVecScale(mastFwd, 0.078))
	glow.AddOrientedBox(stripCenter, mastFwd, mastAxis, mastSide, 0.012, mastHalfLen*0.62, 0.024)
}

// -----------------------------------------------------------------------------
// Geometry builder & math helpers
// -----------------------------------------------------------------------------

type mlampBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mlampBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   b.idx,
	})
}

func (b *mlampBuilder) GroundAndScale(shiftY, scale float64) {
	for i, p := range b.pos {
		b.pos[i] = math3d.Vec3{
			X: float32(float64(p.X) * scale),
			Y: float32((float64(p.Y) + shiftY) * scale),
			Z: float32(float64(p.Z) * scale),
		}
	}
}

func (b *mlampBuilder) AddVert(p, n [3]float64, u, v float64) uint32 {
	n = mlampVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

// addTri appends a triangle and enforces outward winding relative to the average vertex normal.
func (b *mlampBuilder) AddTri(i0, i1, i2 uint32) {
	p0 := [3]float64{float64(b.pos[i0].X), float64(b.pos[i0].Y), float64(b.pos[i0].Z)}
	p1 := [3]float64{float64(b.pos[i1].X), float64(b.pos[i1].Y), float64(b.pos[i1].Z)}
	p2 := [3]float64{float64(b.pos[i2].X), float64(b.pos[i2].Y), float64(b.pos[i2].Z)}
	face := mlampVecCross(mlampVecSub(p1, p0), mlampVecSub(p2, p0))
	avgN := [3]float64{
		float64(b.nrm[i0].X + b.nrm[i1].X + b.nrm[i2].X),
		float64(b.nrm[i0].Y + b.nrm[i1].Y + b.nrm[i2].Y),
		float64(b.nrm[i0].Z + b.nrm[i1].Z + b.nrm[i2].Z),
	}
	if mlampVecDot(face, avgN) < 0 {
		i1, i2 = i2, i1
	}
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mlampBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	v0 := b.AddVert(p0, n, 0, 0)
	v1 := b.AddVert(p1, n, 1, 0)
	v2 := b.AddVert(p2, n, 1, 1)
	v3 := b.AddVert(p3, n, 0, 1)
	b.AddTri(v0, v1, v2)
	b.AddTri(v0, v2, v3)
}

func (b *mlampBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	cx := 0.5 * (x0 + x1)
	cy := 0.5 * (y0 + y1)
	cz := 0.5 * (z0 + z1)
	hx := 0.5 * math.Abs(x1-x0)
	hy := 0.5 * math.Abs(y1-y0)
	hz := 0.5 * math.Abs(z1-z0)
	b.AddOrientedBox([3]float64{cx, cy, cz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, hx, hy, hz)
}

func (b *mlampBuilder) AddOrientedBox(center, axX, axY, axZ [3]float64, hx, hy, hz float64) {
	axX = mlampVecNorm(axX)
	axY = mlampVecNorm(axY)
	axZ = mlampVecNorm(axZ)

	pt := func(sx, sy, sz float64) [3]float64 {
		p := mlampVecAdd(center, mlampVecScale(axX, sx*hx))
		p = mlampVecAdd(p, mlampVecScale(axY, sy*hy))
		p = mlampVecAdd(p, mlampVecScale(axZ, sz*hz))
		return p
	}

	// +X, -X
	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), axX)
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mlampVecScale(axX, -1))
	// +Y, -Y
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), axY)
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mlampVecScale(axY, -1))
	// +Z, -Z
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), axZ)
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mlampVecScale(axZ, -1))
}

func (b *mlampBuilder) AddPrism(cx, cz, y0, y1, r0, r1 float64, sides int, angleOffset float64, capBottom, capTop bool) {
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

func (b *mlampBuilder) AddTube(p0, p1 [3]float64, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 3 {
		sides = 3
	}
	delta := mlampVecSub(p1, p0)
	length := mlampVecLen(delta)
	if length < 1e-9 {
		return
	}
	axis := mlampVecScale(delta, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mlampVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mlampVecNorm(mlampVecCross(ref, axis))
	vAxis := mlampVecNorm(mlampVecCross(axis, uAxis))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := f0 * 2.0 * math.Pi
		a1 := f1 * 2.0 * math.Pi

		dir0 := mlampVecAdd(mlampVecScale(uAxis, math.Cos(a0)), mlampVecScale(vAxis, math.Sin(a0)))
		dir1 := mlampVecAdd(mlampVecScale(uAxis, math.Cos(a1)), mlampVecScale(vAxis, math.Sin(a1)))

		q00 := mlampVecAdd(p0, mlampVecScale(dir0, r0))
		q10 := mlampVecAdd(p0, mlampVecScale(dir1, r0))
		q11 := mlampVecAdd(p1, mlampVecScale(dir1, r1))
		q01 := mlampVecAdd(p1, mlampVecScale(dir0, r1))

		n0 := mlampVecAdd(mlampVecScale(dir0, nRadial), mlampVecScale(axis, nAxial))
		n1 := mlampVecAdd(mlampVecScale(dir1, nRadial), mlampVecScale(axis, nAxial))

		v00 := b.AddVert(q00, n0, f0, 0)
		v10 := b.AddVert(q10, n1, f1, 0)
		v11 := b.AddVert(q11, n1, f1, 1)
		v01 := b.AddVert(q01, n0, f0, 1)
		b.AddTri(v00, v10, v11)
		b.AddTri(v00, v11, v01)
	}

	if capStart && r0 > 1e-6 {
		n := mlampVecScale(axis, -1)
		center := b.AddVert(p0, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mlampVecAdd(mlampVecScale(uAxis, c), mlampVecScale(vAxis, s))
			ring[i] = b.AddVert(mlampVecAdd(p0, mlampVecScale(dir, r0)), n, 0.5+0.5*c, 0.5+0.5*s)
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
			dir := mlampVecAdd(mlampVecScale(uAxis, c), mlampVecScale(vAxis, s))
			ring[i] = b.AddVert(mlampVecAdd(p1, mlampVecScale(dir, r1)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%sides])
		}
	}
}

func (b *mlampBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, slices, stacks int) {
	if slices < 4 {
		slices = 4
	}
	if stacks < 3 {
		stacks = 3
	}
	grid := make([][]uint32, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi // 0 (top) -> pi (bottom)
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

func (b *mlampBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	axis = mlampVecNorm(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mlampVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mlampVecNorm(mlampVecCross(ref, axis))
	vAxis := mlampVecNorm(mlampVecCross(axis, uAxis))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		radial := mlampVecAdd(mlampVecScale(uAxis, math.Cos(theta)), mlampVecScale(vAxis, math.Sin(theta)))
		ringCenter := mlampVecAdd(center, mlampVecScale(radial, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			n := mlampVecAdd(mlampVecScale(radial, math.Cos(phi)), mlampVecScale(axis, math.Sin(phi)))
			p := mlampVecAdd(ringCenter, mlampVecScale(n, minorR))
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

func mlampCombinedBounds(builders ...*mlampBuilder) ([3]float64, [3]float64) {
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

func mlampParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	r := mlampSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mlampSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mlampSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mlampSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mlampCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mlampVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mlampVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mlampVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mlampVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mlampVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlampVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mlampVecNorm(a [3]float64) [3]float64 {
	l := mlampVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mlampWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlamp-*.tmp")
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
