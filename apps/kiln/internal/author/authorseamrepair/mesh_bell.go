package authorseamrepair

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
	mbelDefaultStyle     = "church"
	mbelDefaultWoodColor = "#5c3d24"
	mbelIronColorHex     = "#2c3036"
	mbelDeskPlinthHex    = "#1d1f24"

	mbelBellColorChurch   = "#9e7b47"
	mbelBellColorTemple   = "#4f5d4e"
	mbelBellColorShip     = "#d4af37"
	mbelBellColorHandbell = "#cfa33a"
	mbelBellColorDesk     = "#d6b244"
)

// MeshBellOptions configures BuildMeshBell and WriteMeshBellGLB.
type MeshBellOptions struct {
	Style     string
	Radius    float64
	Swing     float64
	Frame     bool
	BellColor string
	WoodColor string
}

// DefaultMeshBellOptions returns the default procedural bell prop options.
func DefaultMeshBellOptions() MeshBellOptions {
	return MeshBellOptions{
		Style:     mbelDefaultStyle,
		Radius:    0,
		Swing:     0,
		Frame:     true,
		BellColor: "",
		WoodColor: mbelDefaultWoodColor,
	}
}

// MeshBellReport summarizes a BuildMeshBell or WriteMeshBellGLB run.
type MeshBellReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Radius    float64    `json:"radius"`
	Swing     float64    `json:"swing"`
	Frame     bool       `json:"frame"`
	BellColor string     `json:"bellColor"`
	WoodColor string     `json:"woodColor"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbelNormalizedOpts struct {
	style        string
	radius       float64
	swing        float64
	frame        bool
	bellColorHex string
	bellColor    [3]float64
	woodColorHex string
	woodColor    [3]float64
}

func mbelDefaultRadiusForStyle(style string) float64 {
	switch style {
	case "church", "temple":
		return 0.45
	case "ship":
		return 0.16
	case "handbell", "desk":
		return 0.06
	default:
		return 0.45
	}
}

func mbelDefaultBellColorForStyle(style string) string {
	switch style {
	case "temple":
		return mbelBellColorTemple
	case "ship":
		return mbelBellColorShip
	case "handbell":
		return mbelBellColorHandbell
	case "desk":
		return mbelBellColorDesk
	default:
		return mbelBellColorChurch
	}
}

func mbelNormalizeOptions(opts MeshBellOptions) (mbelNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbelDefaultStyle
	}
	switch style {
	case "church", "temple", "ship", "handbell", "desk":
	default:
		return mbelNormalizedOpts{}, fmt.Errorf("gen mesh bell: unsupported style %q (want church, temple, ship, handbell, or desk)", opts.Style)
	}

	radius := opts.Radius
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
		return mbelNormalizedOpts{}, fmt.Errorf("gen mesh bell: radius must be finite and >= 0, got %v", opts.Radius)
	}
	if radius == 0 {
		radius = mbelDefaultRadiusForStyle(style)
	}

	swing := opts.Swing
	if math.IsNaN(swing) || math.IsInf(swing, 0) || swing < -45 || swing > 45 {
		return mbelNormalizedOpts{}, fmt.Errorf("gen mesh bell: swing must be between -45 and 45 degrees, got %v", opts.Swing)
	}

	bellHex := strings.TrimSpace(opts.BellColor)
	if bellHex == "" {
		bellHex = mbelDefaultBellColorForStyle(style)
	}
	bellColor, bellCanonHex, err := mbelParseHexColor(bellHex)
	if err != nil {
		return mbelNormalizedOpts{}, diag.Usagef("-bell-color: %v", err)
	}

	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = mbelDefaultWoodColor
	}
	woodColor, woodCanonHex, err := mbelParseHexColor(woodHex)
	if err != nil {
		return mbelNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}

	hasFrame := false
	if style == "church" || style == "temple" {
		hasFrame = opts.Frame
	}

	return mbelNormalizedOpts{
		style:        style,
		radius:       radius,
		swing:        swing,
		frame:        hasFrame,
		bellColorHex: bellCanonHex,
		bellColor:    bellColor,
		woodColorHex: woodCanonHex,
		woodColor:    woodColor,
	}, nil
}

// BuildMeshBell builds a grounded multi-material procedural bell prop.
func BuildMeshBell(opts MeshBellOptions) (*scenemodel.Built, MeshBellReport, error) {
	cfg, err := mbelNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBellReport{}, err
	}

	bell := &mbelBuilder{}
	wood := &mbelBuilder{}
	iron := &mbelBuilder{}

	switch cfg.style {
	case "church":
		mbelBuildChurch(bell, wood, iron, cfg.radius, cfg.swing, cfg.frame)
	case "temple":
		mbelBuildTemple(bell, wood, iron, cfg.radius, cfg.swing, cfg.frame)
	case "ship":
		mbelBuildShip(bell, wood, iron, cfg.radius, cfg.swing)
	case "handbell":
		mbelBuildHandbell(bell, wood, iron, cfg.radius, cfg.swing)
	case "desk":
		mbelBuildDesk(bell, iron, cfg.radius, cfg.swing)
	}

	if len(bell.pos) == 0 {
		return nil, MeshBellReport{}, fmt.Errorf("gen mesh bell: style %q produced empty bell geometry", cfg.style)
	}

	// Ground combined geometry at Y = 0.
	bMin, bMax := mbelCombinedBounds(bell, wood, iron)
	shiftY := -bMin[1]
	bell.TranslateY(shiftY)
	wood.TranslateY(shiftY)
	iron.TranslateY(shiftY)

	bMin, bMax = mbelCombinedBounds(bell, wood, iron)
	if math.Abs(bMin[1]) < 1e-6 {
		bMin[1] = 0
	}

	bellMetallic := float32(0.86)
	bellRoughness := float32(0.36)
	switch cfg.style {
	case "temple":
		bellMetallic = 0.78
		bellRoughness = 0.48
	case "ship", "desk":
		bellMetallic = 0.92
		bellRoughness = 0.24
	case "handbell":
		bellMetallic = 0.90
		bellRoughness = 0.30
	}

	ironHex := mbelIronColorHex
	ironMetallic := float32(0.82)
	ironRoughness := float32(0.45)
	if cfg.style == "desk" {
		ironHex = mbelDeskPlinthHex
		ironMetallic = 0.35
		ironRoughness = 0.32
	}
	ironColor, _, _ := mbelParseHexColor(ironHex)

	type mbelPartSpec struct {
		builder *mbelBuilder
		mat     scenemodel.Material
	}
	specs := []mbelPartSpec{
		{
			builder: bell,
			mat: scenemodel.Material{
				Name: "bell_metal",
				BaseColor: math3d.Vec4{
					X: float32(cfg.bellColor[0]),
					Y: float32(cfg.bellColor[1]),
					Z: float32(cfg.bellColor[2]),
					W: 1,
				},
				Metallic:  bellMetallic,
				Roughness: bellRoughness,
			},
		},
		{
			builder: wood,
			mat: scenemodel.Material{
				Name: "bell_wood",
				BaseColor: math3d.Vec4{
					X: float32(cfg.woodColor[0]),
					Y: float32(cfg.woodColor[1]),
					Z: float32(cfg.woodColor[2]),
					W: 1,
				},
				Metallic:  0.04,
				Roughness: 0.76,
			},
		},
		{
			builder: iron,
			mat: scenemodel.Material{
				Name: "bell_iron",
				BaseColor: math3d.Vec4{
					X: float32(ironColor[0]),
					Y: float32(ironColor[1]),
					Z: float32(ironColor[2]),
					W: 1,
				},
				Metallic:  ironMetallic,
				Roughness: ironRoughness,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	totalVerts := 0
	totalTris := 0
	for _, s := range specs {
		if len(s.builder.pos) == 0 || len(s.builder.idx) == 0 {
			continue
		}
		id := uint32(len(parts) + 1)
		parts = append(parts, scenemodel.Part{
			Mesh:       s.builder.ToMesh(),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	nodeName := "bell_" + cfg.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshBellReport{}, fmt.Errorf("gen mesh bell: attach node: %w", err)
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

	rep := MeshBellReport{
		Style:     cfg.style,
		Radius:    cfg.radius,
		Swing:     cfg.swing,
		Frame:     cfg.frame,
		BellColor: cfg.bellColorHex,
		WoodColor: cfg.woodColorHex,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mbelCleanVec3(bMin),
		BoundsMax: mbelCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBellGLB generates a bell prop mesh and writes it atomically to outPath.
func WriteMeshBellGLB(outPath string, opts MeshBellOptions) (MeshBellReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBellReport{}, errors.New("gen mesh bell: output path is required")
	}

	built, rep, err := BuildMeshBell(opts)
	if err != nil {
		return MeshBellReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBellReport{}, fmt.Errorf("gen mesh bell: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBellReport{}, fmt.Errorf("gen mesh bell: mkdir: %w", err)
	}
	if err := mbelWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBellReport{}, fmt.Errorf("gen mesh bell: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style builders
// -----------------------------------------------------------------------------

// mbelBuildChurch builds a classic flared gothic tower bell with hollow interior,
// spherical clapper, heavy timber headstock yoke, iron straps, and optional belfry A-frame.
func mbelBuildChurch(bell, wood, iron *mbelBuilder, r, swingDeg float64, withFrame bool) {
	h := 1.65 * r
	pivotY := 2.35 * r
	bellBotY := pivotY - h - 0.16*r

	bellStart := len(bell.pos)
	woodStart := len(wood.pos)
	ironStart := len(iron.pos)

	// Hollow gothic bell lathe profile (r, y) from inner crown -> inner wall -> lip -> outer wall -> outer crown.
	profile := [][2]float64{
		{0.000 * r, bellBotY + 0.85*h},
		{0.260 * r, bellBotY + 0.84*h},
		{0.380 * r, bellBotY + 0.78*h},
		{0.440 * r, bellBotY + 0.64*h},
		{0.500 * r, bellBotY + 0.44*h},
		{0.620 * r, bellBotY + 0.24*h},
		{0.800 * r, bellBotY + 0.10*h},
		{0.895 * r, bellBotY + 0.02*h},
		{0.945 * r, bellBotY + 0.00*h},
		{1.000 * r, bellBotY + 0.025*h},
		{0.970 * r, bellBotY + 0.09*h},
		{0.915 * r, bellBotY + 0.15*h},
		{0.930 * r, bellBotY + 0.17*h}, // lower sound-bow inscription band
		{0.880 * r, bellBotY + 0.19*h},
		{0.730 * r, bellBotY + 0.32*h},
		{0.610 * r, bellBotY + 0.48*h},
		{0.555 * r, bellBotY + 0.68*h},
		{0.525 * r, bellBotY + 0.82*h},
		{0.545 * r, bellBotY + 0.845*h}, // shoulder fillet ring
		{0.500 * r, bellBotY + 0.87*h},
		{0.380 * r, bellBotY + 0.94*h},
		{0.220 * r, bellBotY + 0.985*h},
		{0.000 * r, bellBotY + 1.00*h},
	}
	bell.AddLathe(profile, 32)

	// Four cast bronze crown cannons (suspension arches) bolted to the headstock.
	crownY := bellBotY + 0.96*h
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{0.22 * r * ca, crownY, 0.22 * r * sa}
		p1 := [3]float64{0.20 * r * ca, crownY + 0.18*r, 0.20 * r * sa}
		p2 := [3]float64{0.08 * r * ca, crownY + 0.22*r, 0.08 * r * sa}
		bell.AddTube(p0, p1, 0.042*r, 0.038*r, 8, true, false)
		bell.AddTube(p1, p2, 0.038*r, 0.034*r, 8, false, true)
	}
	// Central crown argent boss.
	bell.AddPrism(0, 0, crownY, crownY+0.20*r, 0.11*r, 0.09*r, 12, 0, true, true)

	// Heavy timber headstock yoke along Z axis.
	yokeHalfZ := 1.25 * r
	yokeHalfX := 0.22 * r
	wood.AddBox(-yokeHalfX, pivotY-0.16*r, -yokeHalfZ, yokeHalfX, pivotY+0.22*r, yokeHalfZ)
	// Stepped central saddle block over the bell crown.
	wood.AddBox(-0.26*r, pivotY-0.10*r, -0.52*r, 0.26*r, pivotY+0.34*r, 0.52*r)
	// Ringing lever arm & curved counterweight rim on +Z side.
	leverZ := 0.88 * r
	wood.AddTube([3]float64{0, pivotY + 0.12*r, leverZ}, [3]float64{0.92 * r, pivotY + 0.55*r, leverZ}, 0.055*r, 0.045*r, 8, true, true)
	wood.AddTube([3]float64{0, pivotY + 0.12*r, leverZ}, [3]float64{0.98 * r, pivotY - 0.15*r, leverZ}, 0.050*r, 0.045*r, 8, true, true)
	wood.AddTube([3]float64{0.92 * r, pivotY + 0.55*r, leverZ}, [3]float64{0.98 * r, pivotY - 0.15*r, leverZ}, 0.048*r, 0.048*r, 8, true, true)

	// Wrought-iron U-straps clamping the bell crown to the headstock + axle gudgeon pins.
	for _, zs := range []float64{-0.26 * r, 0.26 * r} {
		iron.AddBox(-0.29*r, pivotY-0.14*r, zs-0.04*r, -0.24*r, pivotY+0.37*r, zs+0.04*r)
		iron.AddBox(0.24*r, pivotY-0.14*r, zs-0.04*r, 0.29*r, pivotY+0.37*r, zs+0.04*r)
		iron.AddBox(-0.29*r, pivotY+0.33*r, zs-0.04*r, 0.29*r, pivotY+0.38*r, zs+0.04*r)
	}
	// Iron axle gudgeon pins protruding from headstock ends along Z.
	iron.AddTube([3]float64{0, pivotY, -yokeHalfZ - 0.28*r}, [3]float64{0, pivotY, -yokeHalfZ + 0.04*r}, 0.055*r, 0.055*r, 10, true, true)
	iron.AddTube([3]float64{0, pivotY, yokeHalfZ - 0.04*r}, [3]float64{0, pivotY, yokeHalfZ + 0.28*r}, 0.055*r, 0.055*r, 10, true, true)

	// Rotate bell, headstock, and straps around headstock pivot Z axis.
	swingRad := swingDeg * math.Pi / 180.0
	if swingDeg != 0 {
		bell.rotateZRange(bellStart, len(bell.pos), 0, pivotY, swingRad)
		wood.rotateZRange(woodStart, len(wood.pos), 0, pivotY, swingRad)
		iron.rotateZRange(ironStart, len(iron.pos), 0, pivotY, swingRad)
	}

	// Internal forged-iron clapper (built separately so it lags/swings dynamically inside the bell).
	clapperStart := len(iron.pos)
	clapperPivotY := bellBotY + 0.83*h
	iron.AddTorus([3]float64{0, clapperPivotY, 0}, [3]float64{0, 0, 1}, 0.055*r, 0.018*r, 12, 6)
	ballY := bellBotY + 0.11*h
	iron.AddTube([3]float64{0, clapperPivotY - 0.03*r, 0}, [3]float64{0, ballY, 0}, 0.028*r, 0.045*r, 10, true, true)
	iron.AddSphere(0, ballY, 0, 0.145*r, 0.145*r, 0.145*r, 14, 10)
	// Clapper flight tail below the striking ball.
	iron.AddTube([3]float64{0, ballY - 0.12*r, 0}, [3]float64{0, bellBotY - 0.08*r, 0}, 0.040*r, 0.022*r, 8, true, true)
	iron.AddSphere(0, bellBotY-0.09*r, 0, 0.036*r, 0.036*r, 0.036*r, 8, 6)

	if swingDeg != 0 {
		// First swing the clapper slightly relative to the bell crown pivot, then apply the bell's swing around headstock pivot.
		extraClapperRad := math.Max(-0.22, math.Min(0.22, swingRad*0.24))
		iron.rotateZRange(clapperStart, len(iron.pos), 0, clapperPivotY, extraClapperRad)
		iron.rotateZRange(clapperStart, len(iron.pos), 0, pivotY, swingRad)
	}

	if !withFrame {
		return
	}

	// Heavy timber belfry A-frame stand grounded at Y = 0.
	frameZ := 1.44 * r
	sillHalfX := 1.45 * r
	sillH := 0.20 * r
	beamT := 0.18 * r
	topY := pivotY - 0.04*r

	for _, side := range []float64{-1, 1} {
		z := side * frameZ
		// Grounded sill beam.
		wood.AddBox(-sillHalfX, 0, z-beamT*0.65, sillHalfX, sillH, z+beamT*0.65)
		// Twin angled A-frame legs rising to bearing cap.
		wood.AddTube([3]float64{-1.15 * r, sillH * 0.8, z}, [3]float64{-0.18 * r, topY, z}, 0.095*r, 0.085*r, 8, true, true)
		wood.AddTube([3]float64{1.15 * r, sillH * 0.8, z}, [3]float64{0.18 * r, topY, z}, 0.095*r, 0.085*r, 8, true, true)
		// Horizontal mid collar tie between A-frame legs.
		midY := 0.48 * topY
		wood.AddBox(-0.74*r, midY-0.07*r, z-0.07*r, 0.74*r, midY+0.07*r, z+0.07*r)
		// Bearing cap block at top of A-frame.
		wood.AddBox(-0.34*r, topY-0.14*r, z-0.12*r, 0.34*r, topY+0.02*r, z+0.12*r)
		// Iron pillow-block bearing cap holding the headstock gudgeon pin.
		iron.AddBox(-0.14*r, topY, z-0.10*r, 0.14*r, pivotY+0.09*r, z+0.10*r)
	}

	// Longitudinal floor tie beams connecting front and back A-frames at ±X.
	for _, sx := range []float64{-1.18 * r, 1.18 * r} {
		wood.AddBox(sx-0.09*r, 0, -frameZ-0.10*r, sx+0.09*r, sillH*0.95, frameZ+0.10*r)
		// Diagonal knee braces for lateral rigidity.
		wood.AddTube([3]float64{sx, sillH * 0.8, -frameZ}, [3]float64{sx * 0.84, 0.75 * r, -frameZ + 0.55*r}, 0.055*r, 0.055*r, 8, true, true)
		wood.AddTube([3]float64{sx, sillH * 0.8, frameZ}, [3]float64{sx * 0.84, 0.75 * r, frameZ - 0.55*r}, 0.055*r, 0.055*r, 8, true, true)
	}
}

// mbelBuildTemple builds an East-Asian cylindrical bronze bonsho temple bell
// with raised horizontal bands, 3x3 boss panels, top dragon-hook (ryuzu),
// and optional heavy timber pavilion frame + suspended wooden striking log (shumoku).
func mbelBuildTemple(bell, wood, iron *mbelBuilder, r, swingDeg float64, withFrame bool) {
	h := 2.60 * r
	bellBotY := 0.80 * r
	ryuzuTopY := bellBotY + h + 0.48*r
	pivotY := ryuzuTopY - 0.08*r

	bellStart := len(bell.pos)
	ironStart := len(iron.pos)

	// Cylindrical bonsho bell hollow lathe profile with raised yokotai horizontal bands.
	profile := [][2]float64{
		{0.000 * r, bellBotY + 0.88*h},
		{0.620 * r, bellBotY + 0.86*h},
		{0.760 * r, bellBotY + 0.76*h},
		{0.815 * r, bellBotY + 0.50*h},
		{0.845 * r, bellBotY + 0.22*h},
		{0.855 * r, bellBotY + 0.02*h},
		{0.910 * r, bellBotY + 0.00*h},
		{1.000 * r, bellBotY + 0.00*h},
		{1.005 * r, bellBotY + 0.06*h}, // thick lower lip band (koma-no-tsume)
		{0.975 * r, bellBotY + 0.08*h},
		{0.968 * r, bellBotY + 0.28*h},
		{0.992 * r, bellBotY + 0.30*h}, // lower yokotai horizontal band
		{0.992 * r, bellBotY + 0.34*h},
		{0.955 * r, bellBotY + 0.35*h},
		{0.940 * r, bellBotY + 0.56*h},
		{0.968 * r, bellBotY + 0.58*h}, // middle yokotai horizontal band
		{0.968 * r, bellBotY + 0.62*h},
		{0.922 * r, bellBotY + 0.63*h},
		{0.895 * r, bellBotY + 0.82*h},
		{0.925 * r, bellBotY + 0.84*h}, // upper shoulder band
		{0.915 * r, bellBotY + 0.87*h},
		{0.845 * r, bellBotY + 0.90*h},
		{0.680 * r, bellBotY + 0.955*h},
		{0.420 * r, bellBotY + 0.990*h},
		{0.000 * r, bellBotY + 1.000*h},
	}
	bell.AddLathe(profile, 32)

	// Four vertical ribs (juta) separating the boss panels.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{0.965 * r * ca, bellBotY + 0.08*h, 0.965 * r * sa}
		p1 := [3]float64{0.905 * r * ca, bellBotY + 0.86*h, 0.905 * r * sa}
		bell.AddTube(p0, p1, 0.032*r, 0.028*r, 6, true, true)
	}

	// Raised decorative boss studs (nyu) arranged in 4 panels of 3x3 around the upper register.
	for panel := 0; panel < 4; panel++ {
		baseAng := float64(panel) * math.Pi * 0.5
		for row := 0; row < 3; row++ {
			tRow := float64(row) / 2.0
			by := bellBotY + (0.66+0.13*tRow)*h
			br := (0.918 - 0.020*tRow) * r
			for col := -1; col <= 1; col++ {
				ang := baseAng + float64(col)*0.22
				bx := br * math.Cos(ang)
				bz := br * math.Sin(ang)
				bell.AddSphere(bx, by, bz, 0.036*r, 0.036*r, 0.036*r, 8, 6)
			}
		}
	}

	// Twin lotus striking medallions (tsukiza) on the lower band at +X and -X.
	strikeY := bellBotY + 0.19*h
	for _, sx := range []float64{-1, 1} {
		pIn := [3]float64{sx * 0.95 * r, strikeY, 0}
		pOut := [3]float64{sx * 1.015 * r, strikeY, 0}
		bell.AddTube(pIn, pOut, 0.16*r, 0.14*r, 14, true, true)
		bell.AddSphere(sx*1.01*r, strikeY, 0, 0.045*r, 0.065*r, 0.065*r, 10, 6)
	}

	// Decorative top dragon-loop hook (ryuzu) rising from the crown.
	crownY := bellBotY + h
	bell.AddPrism(0, 0, crownY-0.02*r, crownY+0.10*r, 0.24*r, 0.18*r, 14, 0, true, true)
	const archSegs = 12
	for i := 0; i < archSegs; i++ {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		a0 := t0 * math.Pi
		a1 := t1 * math.Pi
		p0 := [3]float64{0.24 * r * math.Cos(a0), crownY + 0.06*r + 0.36*r*math.Sin(a0), 0}
		p1 := [3]float64{0.24 * r * math.Cos(a1), crownY + 0.06*r + 0.36*r*math.Sin(a1), 0}
		bell.AddTube(p0, p1, 0.068*r, 0.068*r, 10, i == 0, i == archSegs-1)
	}
	// Central crest jewel atop the ryuzu arch.
	bell.AddSphere(0, crownY+0.44*r, 0, 0.085*r, 0.075*r, 0.075*r, 10, 8)

	// Forged iron hanging shackle ring engaging the ryuzu loop.
	iron.AddTorus([3]float64{0, pivotY + 0.08*r, 0}, [3]float64{1, 0, 0}, 0.14*r, 0.035*r, 16, 8)

	// Subtle bell tilt from swing (temple bells swing less dramatically than church bells).
	swingRad := swingDeg * math.Pi / 180.0
	if swingDeg != 0 {
		bell.rotateZRange(bellStart, len(bell.pos), 0, pivotY, swingRad*0.55)
		iron.rotateZRange(ironStart, len(iron.pos), 0, pivotY, swingRad*0.55)
	}

	if !withFrame {
		return
	}

	// Heavy timber pavilion belfry frame (shoro) grounded at Y = 0.
	ridgeY := ryuzuTopY + 0.42*r
	postX := 1.75 * r
	postZ := 1.55 * r
	postTopX := 1.52 * r
	postTopZ := 1.35 * r

	// Iron hook rod connecting ridge beam to ryuzu shackle.
	iron.AddTube([3]float64{0, pivotY + 0.18*r, 0}, [3]float64{0, ridgeY + 0.04*r, 0}, 0.045*r, 0.045*r, 10, true, true)
	iron.AddBox(-0.14*r, ridgeY-0.14*r, -0.14*r, 0.14*r, ridgeY+0.14*r, 0.14*r)

	// Four battered heavy corner timber pillars with grounded plinth blocks.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx, bz := sx*postX, sz*postZ
			tx, tz := sx*postTopX, sz*postTopZ
			wood.AddBox(bx-0.22*r, 0, bz-0.22*r, bx+0.22*r, 0.22*r, bz+0.22*r)
			wood.AddTube([3]float64{bx, 0.18 * r, bz}, [3]float64{tx, ridgeY + 0.18*r, tz}, 0.14*r, 0.12*r, 10, true, true)
		}
	}

	// Lower tie beams (sills) along X and Z.
	for _, sz := range []float64{-1, 1} {
		wood.AddBox(-postX-0.16*r, 0.02*r, sz*postZ-0.11*r, postX+0.16*r, 0.22*r, sz*postZ+0.11*r)
		// Upper eave beams (keta) along X.
		wood.AddBox(-postTopX-0.55*r, ridgeY-0.06*r, sz*postTopZ-0.12*r, postTopX+0.55*r, ridgeY+0.18*r, sz*postTopZ+0.12*r)
	}
	for _, sx := range []float64{-1, 1} {
		wood.AddBox(sx*postX-0.11*r, 0.02*r, -postZ-0.16*r, sx*postX+0.11*r, 0.22*r, postZ+0.16*r)
		// Upper cross tie beams along Z.
		wood.AddBox(sx*postTopX-0.12*r, ridgeY-0.18*r, -postTopZ-0.45*r, sx*postTopX+0.12*r, ridgeY+0.06*r, postTopZ+0.45*r)
	}

	// Central heavy suspension ridge beam (hari) spanning Z across the top eave beams.
	wood.AddBox(-0.18*r, ridgeY-0.14*r, -postTopZ-0.35*r, 0.18*r, ridgeY+0.14*r, postTopZ+0.35*r)
	// Overhanging ridge cap beam along X.
	wood.AddBox(-postTopX-0.65*r, ridgeY+0.18*r, -0.14*r, postTopX+0.65*r, ridgeY+0.42*r, 0.14*r)

	// Suspended wooden striking log (shumoku) aimed at the +X tsukiza medallion.
	logLen := 2.35 * r
	logR := 0.145 * r
	// Offset along +X based on swing angle so positive swing pulls the striking log back.
	pullOffset := 0.55 * r * math.Sin(math.Abs(swingRad))
	logStartX := 1.18*r + pullOffset
	logEndX := logStartX + logLen
	logY := strikeY + 0.12*r*math.Sin(math.Abs(swingRad))

	wood.AddTube([3]float64{logStartX, logY, 0}, [3]float64{logEndX, logY, 0}, logR, logR*0.92, 14, true, true)
	// Twin iron bands & hanging ropes suspending the striking log from the +X upper cross beam.
	for _, frac := range []float64{0.25, 0.72} {
		rx := logStartX + frac*logLen
		iron.AddTorus([3]float64{rx, logY, 0}, [3]float64{1, 0, 0}, logR*1.04, 0.022*r, 14, 6)
		anchorX := postTopX
		if frac > 0.5 {
			anchorX = postTopX + 0.48*r
		}
		iron.AddTube([3]float64{rx, logY + logR, 0}, [3]float64{anchorX, ridgeY, -0.35 * r}, 0.022*r, 0.022*r, 6, true, true)
		iron.AddTube([3]float64{rx, logY + logR, 0}, [3]float64{anchorX, ridgeY, 0.35 * r}, 0.022*r, 0.022*r, 6, true, true)
	}
}

// mbelBuildShip builds a nautical bulkhead-mounted polished brass ship bell
// with curved bracket arm, internal clapper, wooden wall plaque, and braided pull lanyard rope.
func mbelBuildShip(bell, wood, iron *mbelBuilder, r, swingDeg float64) {
	h := 1.72 * r
	pivotY := 2.85 * r
	bellBotY := pivotY - h - 0.15*r

	// Beveled mahogany bulkhead mounting plaque at -X.
	plaqueX := -1.58 * r
	wood.AddBox(plaqueX-0.16*r, pivotY-1.65*r, -0.58*r, plaqueX, pivotY+0.85*r, 0.58*r)
	wood.AddBox(plaqueX-0.06*r, pivotY-1.45*r, -0.46*r, plaqueX+0.08*r, pivotY+0.68*r, 0.46*r)
	// Four brass mounting bolts on the plaque corners.
	for _, sy := range []float64{-1.25 * r, 0.48 * r} {
		for _, sz := range []float64{-0.34 * r, 0.34 * r} {
			bell.AddSphere(plaqueX+0.09*r, pivotY+sy, sz, 0.045*r, 0.045*r, 0.045*r, 8, 6)
		}
	}

	// Curved S-scroll bulkhead bracket arm sweeping from plaque to clevis pivot at (0, pivotY, 0).
	const armSegs = 12
	armPts := make([][3]float64, armSegs+1)
	for i := 0; i <= armSegs; i++ {
		t := float64(i) / float64(armSegs)
		x := plaqueX + 0.06*r + t*(0-(plaqueX+0.06*r))
		y := pivotY - 0.55*r*(1-t)*(1-t) + 0.32*r*math.Sin(t*math.Pi) + 0.14*r
		armPts[i] = [3]float64{x, y, 0}
	}
	for i := 0; i < armSegs; i++ {
		t0 := float64(i) / float64(armSegs)
		t1 := float64(i+1) / float64(armSegs)
		r0 := (0.105 - 0.035*t0) * r
		r1 := (0.105 - 0.035*t1) * r
		iron.AddTube(armPts[i], armPts[i+1], r0, r1, 10, i == 0, i == armSegs-1)
	}
	// Lower diagonal scroll strut bracing the arm back to the plaque.
	iron.AddTube([3]float64{plaqueX + 0.06*r, pivotY - 1.05*r, 0}, [3]float64{-0.52 * r, pivotY + 0.18*r, 0}, 0.065*r, 0.052*r, 8, true, true)
	// Clevis hanger loop at the bracket tip.
	iron.AddTorus([3]float64{0, pivotY + 0.06*r, 0}, [3]float64{0, 0, 1}, 0.11*r, 0.036*r, 14, 8)

	// Swinging bell + clapper + braided pull lanyard assembly.
	bellStart := len(bell.pos)
	ironStart := len(iron.pos)
	woodStart := len(wood.pos)

	profile := [][2]float64{
		{0.000 * r, bellBotY + 0.86*h},
		{0.260 * r, bellBotY + 0.84*h},
		{0.390 * r, bellBotY + 0.72*h},
		{0.480 * r, bellBotY + 0.46*h},
		{0.640 * r, bellBotY + 0.22*h},
		{0.840 * r, bellBotY + 0.06*h},
		{0.910 * r, bellBotY + 0.01*h},
		{0.955 * r, bellBotY + 0.00*h},
		{1.000 * r, bellBotY + 0.03*h},
		{0.950 * r, bellBotY + 0.11*h},
		{0.820 * r, bellBotY + 0.24*h},
		{0.640 * r, bellBotY + 0.42*h},
		{0.665 * r, bellBotY + 0.445*h}, // twin nautical waist rings
		{0.610 * r, bellBotY + 0.47*h},
		{0.530 * r, bellBotY + 0.68*h},
		{0.480 * r, bellBotY + 0.84*h},
		{0.340 * r, bellBotY + 0.94*h},
		{0.180 * r, bellBotY + 0.99*h},
		{0.000 * r, bellBotY + 1.00*h},
	}
	bell.AddLathe(profile, 32)
	// Turned crown finial stem + mounting eye.
	bell.AddPrism(0, 0, bellBotY+0.96*h, pivotY, 0.14*r, 0.09*r, 12, 0, true, true)
	bell.AddTorus([3]float64{0, pivotY - 0.02*r, 0}, [3]float64{1, 0, 0}, 0.095*r, 0.032*r, 14, 8)

	// Internal iron clapper shaft + striker ball + bottom lanyard eye.
	clapperTopY := bellBotY + 0.82*h
	ballY := bellBotY + 0.12*h
	iron.AddTube([3]float64{0, clapperTopY, 0}, [3]float64{0, bellBotY - 0.14*r, 0}, 0.032*r, 0.038*r, 8, true, true)
	iron.AddSphere(0, ballY, 0, 0.15*r, 0.15*r, 0.15*r, 12, 8)
	iron.AddTorus([3]float64{0, bellBotY - 0.18*r, 0}, [3]float64{0, 0, 1}, 0.065*r, 0.022*r, 12, 6)

	// Braided hemp pull lanyard rope hanging below the clapper eye with monkey's-fist knot.
	const ropeSegs = 10
	ropeLen := 1.25 * r
	ropeTopY := bellBotY - 0.22*r
	for i := 0; i < ropeSegs; i++ {
		t0 := float64(i) / float64(ropeSegs)
		t1 := float64(i+1) / float64(ropeSegs)
		y0 := ropeTopY - t0*ropeLen
		y1 := ropeTopY - t1*ropeLen
		// Subtle braided twist undulation.
		x0 := 0.022 * r * math.Sin(t0*4.0*math.Pi)
		z0 := 0.022 * r * math.Cos(t0*4.0*math.Pi)
		x1 := 0.022 * r * math.Sin(t1*4.0*math.Pi)
		z1 := 0.022 * r * math.Cos(t1*4.0*math.Pi)
		rad0 := (0.048 + 0.012*math.Sin(t0*6.0*math.Pi)) * r
		rad1 := (0.048 + 0.012*math.Sin(t1*6.0*math.Pi)) * r
		wood.AddTube([3]float64{x0, y0, z0}, [3]float64{x1, y1, z1}, rad0, rad1, 8, i == 0, i == ropeSegs-1)
	}
	// Monkey's-fist knot at bottom of lanyard.
	wood.AddSphere(0, ropeTopY-ropeLen-0.06*r, 0, 0.12*r, 0.13*r, 0.12*r, 12, 8)

	if swingDeg != 0 {
		swingRad := swingDeg * math.Pi / 180.0
		bell.rotateZRange(bellStart, len(bell.pos), 0, pivotY, swingRad)
		iron.rotateZRange(ironStart, len(iron.pos), 0, pivotY, swingRad)
		wood.rotateZRange(woodStart, len(wood.pos), 0, pivotY, swingRad)
	}
}

// mbelBuildHandbell builds a tabletop/RPG brass crier or ritual handbell
// with a flanged hollow brass skirt, internal clapper, and turned wooden handle.
func mbelBuildHandbell(bell, wood, iron *mbelBuilder, r, swingDeg float64) {
	hBell := 1.68 * r
	bellBotY := 0.0

	// Hollow flanged brass bell skirt.
	profile := [][2]float64{
		{0.000 * r, bellBotY + 0.88*hBell},
		{0.240 * r, bellBotY + 0.86*hBell},
		{0.370 * r, bellBotY + 0.72*hBell},
		{0.480 * r, bellBotY + 0.44*hBell},
		{0.680 * r, bellBotY + 0.18*hBell},
		{0.880 * r, bellBotY + 0.03*hBell},
		{0.945 * r, bellBotY + 0.00*hBell},
		{1.000 * r, bellBotY + 0.025*hBell},
		{0.930 * r, bellBotY + 0.10*hBell},
		{0.730 * r, bellBotY + 0.28*hBell},
		{0.560 * r, bellBotY + 0.50*hBell},
		{0.585 * r, bellBotY + 0.53*hBell}, // decorative brass bead ring
		{0.520 * r, bellBotY + 0.56*hBell},
		{0.440 * r, bellBotY + 0.78*hBell},
		{0.310 * r, bellBotY + 0.94*hBell},
		{0.180 * r, bellBotY + 1.00*hBell},
		{0.220 * r, bellBotY + 1.06*hBell}, // brass handle ferrule collar
		{0.200 * r, bellBotY + 1.15*hBell},
		{0.000 * r, bellBotY + 1.15*hBell},
	}
	bell.AddLathe(profile, 32)

	// Turned baluster wooden handle rising from the ferrule collar.
	handleBaseY := bellBotY + 1.12*hBell
	handleH := 2.05 * r
	handleProfile := [][2]float64{
		{0.000 * r, handleBaseY},
		{0.185 * r, handleBaseY},
		{0.155 * r, handleBaseY + 0.14*handleH},
		{0.135 * r, handleBaseY + 0.24*handleH}, // neck cove
		{0.195 * r, handleBaseY + 0.44*handleH},
		{0.245 * r, handleBaseY + 0.64*handleH}, // ergonomic grip swell
		{0.235 * r, handleBaseY + 0.78*handleH},
		{0.165 * r, handleBaseY + 0.89*handleH},
		{0.195 * r, handleBaseY + 0.94*handleH}, // pommel bead
		{0.120 * r, handleBaseY + 0.985*handleH},
		{0.000 * r, handleBaseY + 1.00*handleH},
	}
	wood.AddLathe(handleProfile, 24)

	// Internal iron clapper shaft + striking ball.
	clapperPivotY := bellBotY + 0.84*hBell
	clapperStart := len(iron.pos)
	iron.AddTube([3]float64{0, clapperPivotY, 0}, [3]float64{0, bellBotY + 0.16*hBell, 0}, 0.032*r, 0.038*r, 8, true, true)
	iron.AddSphere(0, bellBotY+0.15*hBell, 0, 0.16*r, 0.16*r, 0.16*r, 12, 8)

	if swingDeg != 0 {
		swingRad := swingDeg * math.Pi / 180.0
		// Swing clapper slightly inside the bell first.
		extraClapperRad := math.Max(-0.24, math.Min(0.24, swingRad*0.28))
		iron.rotateZRange(clapperStart, len(iron.pos), 0, clapperPivotY, extraClapperRad)
		// Tilt the entire handbell around the handle grip center.
		gripY := handleBaseY + 0.55*handleH
		bell.rotateZRange(0, len(bell.pos), 0, gripY, swingRad)
		wood.rotateZRange(0, len(wood.pos), 0, gripY, swingRad)
		iron.rotateZRange(0, len(iron.pos), 0, gripY, swingRad)
	}
}

// mbelBuildDesk builds a classic hotel/tavern counter service call bell
// with a domed brass shell, stepped black plinth base, and top push-button plunger.
func mbelBuildDesk(bell, iron *mbelBuilder, r, swingDeg float64) {
	plinthH := 0.32 * r
	// Stepped black plinth base grounded at Y = 0.
	plinthProfile := [][2]float64{
		{0.000 * r, 0.000 * r},
		{1.180 * r, 0.000 * r},
		{1.200 * r, 0.080 * r},
		{1.140 * r, 0.150 * r},
		{1.080 * r, 0.240 * r},
		{0.960 * r, plinthH},
		{0.000 * r, plinthH},
	}
	iron.AddLathe(plinthProfile, 32)

	// Domed metallic acoustic shell resting slightly above the plinth rim.
	domeBaseY := plinthH - 0.04*r
	domeH := 0.80 * r
	const domeSteps = 12
	domeProfile := make([][2]float64, 0, domeSteps*2+4)
	// Inner dome cavity.
	domeProfile = append(domeProfile, [2]float64{0.000 * r, domeBaseY + 0.90*domeH})
	for i := 1; i <= domeSteps; i++ {
		t := float64(i) / float64(domeSteps)
		phi := t * (math.Pi * 0.5)
		ir := 0.91 * r * math.Sin(phi)
		iy := domeBaseY + 0.90*domeH*math.Cos(phi)
		domeProfile = append(domeProfile, [2]float64{ir, iy})
	}
	// Outer dome shell curving up from lip to top crown.
	for i := domeSteps; i >= 0; i-- {
		t := float64(i) / float64(domeSteps)
		phi := t * (math.Pi * 0.5)
		or := 1.00 * r * math.Sin(phi)
		oy := domeBaseY + domeH*math.Cos(phi)
		domeProfile = append(domeProfile, [2]float64{or, oy})
	}
	bell.AddLathe(domeProfile, 32)

	// Top plunger bushing + push-button plunger (depresses when swing != 0).
	domeTopY := domeBaseY + domeH
	pressFrac := math.Abs(swingDeg) / 45.0
	plungerDrop := 0.11 * r * pressFrac

	// Dark collar bushing at dome apex.
	iron.AddPrism(0, 0, domeTopY-0.02*r, domeTopY+0.08*r, 0.16*r, 0.13*r, 18, 0, true, true)
	// Plunger stem.
	stemTopY := domeTopY + 0.22*r - plungerDrop
	iron.AddPrism(0, 0, domeTopY+0.02*r, stemTopY, 0.075*r, 0.075*r, 14, 0, true, true)
	// Flanged brass push-button cap.
	capProfile := [][2]float64{
		{0.000 * r, stemTopY - 0.01*r},
		{0.210 * r, stemTopY - 0.01*r},
		{0.230 * r, stemTopY + 0.04*r},
		{0.190 * r, stemTopY + 0.08*r},
		{0.000 * r, stemTopY + 0.095*r},
	}
	bell.AddLathe(capProfile, 24)
}

// -----------------------------------------------------------------------------
// Procedural geometry builder (clean outward normals, UVs, and grounding)
// -----------------------------------------------------------------------------

type mbelBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mbelBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.WithArea(b.pos, b.idx),
	})
}

func (b *mbelBuilder) TranslateY(dy float64) {
	if dy == 0 {
		return
	}
	for i, p := range b.pos {
		b.pos[i] = math3d.Vec3{
			X: p.X,
			Y: float32(float64(p.Y) + dy),
			Z: p.Z,
		}
	}
}

func (b *mbelBuilder) rotateZRange(start, end int, pivotX, pivotY, angleRad float64) {
	if start >= end || angleRad == 0 {
		return
	}
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	for i := start; i < end; i++ {
		dx := float64(b.pos[i].X) - pivotX
		dy := float64(b.pos[i].Y) - pivotY
		b.pos[i] = math3d.Vec3{
			X: float32(pivotX + dx*c - dy*s),
			Y: float32(pivotY + dx*s + dy*c),
			Z: b.pos[i].Z,
		}
		nx := float64(b.nrm[i].X)
		ny := float64(b.nrm[i].Y)
		rn := mbelVecNorm([3]float64{nx*c - ny*s, nx*s + ny*c, float64(b.nrm[i].Z)})
		b.nrm[i] = math3d.Vec3{X: float32(rn[0]), Y: float32(rn[1]), Z: float32(rn[2])}
	}
}

func (b *mbelBuilder) AddVert(p, n [3]float64, u, v float64) uint32 {
	n = mbelVecNorm(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

// addTri appends a triangle and enforces outward winding relative to the average vertex normal.
func (b *mbelBuilder) AddTri(i0, i1, i2 uint32) {
	p0 := [3]float64{float64(b.pos[i0].X), float64(b.pos[i0].Y), float64(b.pos[i0].Z)}
	p1 := [3]float64{float64(b.pos[i1].X), float64(b.pos[i1].Y), float64(b.pos[i1].Z)}
	p2 := [3]float64{float64(b.pos[i2].X), float64(b.pos[i2].Y), float64(b.pos[i2].Z)}
	face := mbelVecCross(mbelVecSub(p1, p0), mbelVecSub(p2, p0))
	if mbelVecLen(face) < 1e-14 {
		return
	}
	avgN := [3]float64{
		float64(b.nrm[i0].X + b.nrm[i1].X + b.nrm[i2].X),
		float64(b.nrm[i0].Y + b.nrm[i1].Y + b.nrm[i2].Y),
		float64(b.nrm[i0].Z + b.nrm[i1].Z + b.nrm[i2].Z),
	}
	if mbelVecDot(face, avgN) < 0 {
		i1, i2 = i2, i1
	}
	b.idx = append(b.idx, i0, i1, i2)
}

// addLathe revolves a 2D (r, y) profile around the Y axis.
// Outward profile normals follow (nr, ny) = (dy, -dr), so tracing inner-ceiling -> inner-wall ->
// bottom-lip -> outer-wall -> outer-crown produces outward normals everywhere.
func (b *mbelBuilder) AddLathe(profile [][2]float64, radialSegs int) {
	if len(profile) < 2 {
		return
	}
	if radialSegs < 6 {
		radialSegs = 6
	}

	// Cumulative arc length for clean V texture coordinates.
	vCoords := make([]float64, len(profile))
	totalArc := 0.0
	for i := 1; i < len(profile); i++ {
		totalArc += math.Hypot(profile[i][0]-profile[i-1][0], profile[i][1]-profile[i-1][1])
		vCoords[i] = totalArc
	}
	if totalArc > 1e-9 {
		for i := range vCoords {
			vCoords[i] /= totalArc
		}
	}

	// Per-segment outward 2D normals (nr, ny).
	segN := make([][2]float64, len(profile)-1)
	for i := 0; i < len(profile)-1; i++ {
		dr := profile[i+1][0] - profile[i][0]
		dy := profile[i+1][1] - profile[i][1]
		l := math.Hypot(dr, dy)
		if l < 1e-12 {
			segN[i] = [2]float64{1, 0}
		} else {
			segN[i] = [2]float64{dy / l, -dr / l}
		}
	}

	for i := 0; i < len(profile)-1; i++ {
		r0, y0 := profile[i][0], profile[i][1]
		r1, y1 := profile[i+1][0], profile[i+1][1]
		if math.Hypot(r1-r0, y1-y0) < 1e-10 {
			continue
		}

		// Smooth normals across gentle curves, keep sharp crease normals at corners.
		n0 := segN[i]
		if i > 0 && segN[i-1][0]*segN[i][0]+segN[i-1][1]*segN[i][1] > 0.55 {
			nx := segN[i-1][0] + segN[i][0]
			ny := segN[i-1][1] + segN[i][1]
			if l := math.Hypot(nx, ny); l > 1e-9 {
				n0 = [2]float64{nx / l, ny / l}
			}
		}
		n1 := segN[i]
		if i+1 < len(segN) && segN[i][0]*segN[i+1][0]+segN[i][1]*segN[i+1][1] > 0.55 {
			nx := segN[i][0] + segN[i+1][0]
			ny := segN[i][1] + segN[i+1][1]
			if l := math.Hypot(nx, ny); l > 1e-9 {
				n1 = [2]float64{nx / l, ny / l}
			}
		}

		v0Coord := vCoords[i]
		v1Coord := vCoords[i+1]

		for s := 0; s < radialSegs; s++ {
			u0 := float64(s) / float64(radialSegs)
			u1 := float64(s+1) / float64(radialSegs)
			a0 := u0 * 2.0 * math.Pi
			a1 := u1 * 2.0 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{r0 * c0, y0, r0 * s0}
			p10 := [3]float64{r0 * c1, y0, r0 * s1}
			p11 := [3]float64{r1 * c1, y1, r1 * s1}
			p01 := [3]float64{r1 * c0, y1, r1 * s0}

			nv00 := [3]float64{n0[0] * c0, n0[1], n0[0] * s0}
			nv10 := [3]float64{n0[0] * c1, n0[1], n0[0] * s1}
			nv11 := [3]float64{n1[0] * c1, n1[1], n1[0] * s1}
			nv01 := [3]float64{n1[0] * c0, n1[1], n1[0] * s0}

			if r0 < 1e-7 {
				nv00 = [3]float64{0, math.Copysign(1, n0[1]), 0}
				nv10 = nv00
			}
			if r1 < 1e-7 {
				nv01 = [3]float64{0, math.Copysign(1, n1[1]), 0}
				nv11 = nv01
			}

			i00 := b.AddVert(p00, nv00, u0, v0Coord)
			i10 := b.AddVert(p10, nv10, u1, v0Coord)
			i11 := b.AddVert(p11, nv11, u1, v1Coord)
			i01 := b.AddVert(p01, nv01, u0, v1Coord)

			if r0 > 1e-7 {
				b.AddTri(i00, i10, i11)
			}
			if r1 > 1e-7 {
				b.AddTri(i00, i11, i01)
			}
		}
	}
}

func (b *mbelBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	v0 := b.AddVert(p0, n, 0, 0)
	v1 := b.AddVert(p1, n, 1, 0)
	v2 := b.AddVert(p2, n, 1, 1)
	v3 := b.AddVert(p3, n, 0, 1)
	b.AddTri(v0, v1, v2)
	b.AddTri(v0, v2, v3)
}

func (b *mbelBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	cx := 0.5 * (x0 + x1)
	cy := 0.5 * (y0 + y1)
	cz := 0.5 * (z0 + z1)
	hx := 0.5 * math.Abs(x1-x0)
	hy := 0.5 * math.Abs(y1-y0)
	hz := 0.5 * math.Abs(z1-z0)
	b.AddOrientedBox([3]float64{cx, cy, cz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, hx, hy, hz)
}

func (b *mbelBuilder) AddOrientedBox(center, axX, axY, axZ [3]float64, hx, hy, hz float64) {
	axX = mbelVecNorm(axX)
	axY = mbelVecNorm(axY)
	axZ = mbelVecNorm(axZ)

	pt := func(sx, sy, sz float64) [3]float64 {
		p := mbelVecAdd(center, mbelVecScale(axX, sx*hx))
		p = mbelVecAdd(p, mbelVecScale(axY, sy*hy))
		p = mbelVecAdd(p, mbelVecScale(axZ, sz*hz))
		return p
	}

	b.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), axX)
	b.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mbelVecScale(axX, -1))
	b.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), axY)
	b.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mbelVecScale(axY, -1))
	b.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), axZ)
	b.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mbelVecScale(axZ, -1))
}

func (b *mbelBuilder) AddPrism(cx, cz, y0, y1, r0, r1 float64, sides int, angleOffset float64, capBottom, capTop bool) {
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

func (b *mbelBuilder) AddTube(p0, p1 [3]float64, r0, r1 float64, sides int, capStart, capEnd bool) {
	if sides < 3 {
		sides = 3
	}
	delta := mbelVecSub(p1, p0)
	length := mbelVecLen(delta)
	if length < 1e-9 {
		return
	}
	axis := mbelVecScale(delta, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mbelVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mbelVecNorm(mbelVecCross(ref, axis))
	vAxis := mbelVecNorm(mbelVecCross(axis, uAxis))

	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nAxial := dr / slopeLen
	nRadial := length / slopeLen

	for i := 0; i < sides; i++ {
		f0 := float64(i) / float64(sides)
		f1 := float64(i+1) / float64(sides)
		a0 := f0 * 2.0 * math.Pi
		a1 := f1 * 2.0 * math.Pi

		dir0 := mbelVecAdd(mbelVecScale(uAxis, math.Cos(a0)), mbelVecScale(vAxis, math.Sin(a0)))
		dir1 := mbelVecAdd(mbelVecScale(uAxis, math.Cos(a1)), mbelVecScale(vAxis, math.Sin(a1)))

		q00 := mbelVecAdd(p0, mbelVecScale(dir0, r0))
		q10 := mbelVecAdd(p0, mbelVecScale(dir1, r0))
		q11 := mbelVecAdd(p1, mbelVecScale(dir1, r1))
		q01 := mbelVecAdd(p1, mbelVecScale(dir0, r1))

		n0 := mbelVecAdd(mbelVecScale(dir0, nRadial), mbelVecScale(axis, nAxial))
		n1 := mbelVecAdd(mbelVecScale(dir1, nRadial), mbelVecScale(axis, nAxial))

		v00 := b.AddVert(q00, n0, f0, 0)
		v10 := b.AddVert(q10, n1, f1, 0)
		v11 := b.AddVert(q11, n1, f1, 1)
		v01 := b.AddVert(q01, n0, f0, 1)
		b.AddTri(v00, v10, v11)
		b.AddTri(v00, v11, v01)
	}

	if capStart && r0 > 1e-6 {
		n := mbelVecScale(axis, -1)
		center := b.AddVert(p0, n, 0.5, 0.5)
		ring := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			a := float64(i) / float64(sides) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			dir := mbelVecAdd(mbelVecScale(uAxis, c), mbelVecScale(vAxis, s))
			ring[i] = b.AddVert(mbelVecAdd(p0, mbelVecScale(dir, r0)), n, 0.5+0.5*c, 0.5+0.5*s)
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
			dir := mbelVecAdd(mbelVecScale(uAxis, c), mbelVecScale(vAxis, s))
			ring[i] = b.AddVert(mbelVecAdd(p1, mbelVecScale(dir, r1)), n, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < sides; i++ {
			b.AddTri(center, ring[i], ring[(i+1)%sides])
		}
	}
}

func (b *mbelBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, slices, stacks int) {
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

func (b *mbelBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	axis = mbelVecNorm(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mbelVecDot(axis, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mbelVecNorm(mbelVecCross(ref, axis))
	vAxis := mbelVecNorm(mbelVecCross(axis, uAxis))

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		radial := mbelVecAdd(mbelVecScale(uAxis, math.Cos(theta)), mbelVecScale(vAxis, math.Sin(theta)))
		ringCenter := mbelVecAdd(center, mbelVecScale(radial, majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			n := mbelVecAdd(mbelVecScale(radial, math.Cos(phi)), mbelVecScale(axis, math.Sin(phi)))
			p := mbelVecAdd(ringCenter, mbelVecScale(n, minorR))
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

func mbelCombinedBounds(builders ...*mbelBuilder) ([3]float64, [3]float64) {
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

func mbelParseHexColor(raw string) ([3]float64, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, "", errors.New("expected #RRGGBB hex color")
	}
	r := mbelSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mbelSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mbelSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, strings.ToLower(s), nil
}

func mbelSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mbelCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}

func mbelVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbelVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbelVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mbelVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mbelVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbelVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mbelVecNorm(a [3]float64) [3]float64 {
	l := mbelVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mbelWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshbell-*.tmp")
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
