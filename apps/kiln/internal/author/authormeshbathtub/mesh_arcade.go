package authormeshbathtub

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
	macdDefaultStyle       = "upright"
	macdDefaultPlayers     = 2
	macdDefaultTrimColor   = "#1a1d24"
	macdDefaultScreenColor = "#28e0ff"
	macdDefaultSeed        = int64(1)

	macdMinPlayers = 1
	macdMaxPlayers = 2
)

// MeshArcadeOptions configures BuildMeshArcade and WriteMeshArcadeGLB.
type MeshArcadeOptions struct {
	Style       string
	Players     int
	Lit         bool
	BodyColor   string
	TrimColor   string
	ScreenColor string
	Seed        int64
}

// DefaultMeshArcadeOptions returns the default procedural arcade cabinet options.
func DefaultMeshArcadeOptions() MeshArcadeOptions {
	return MeshArcadeOptions{
		Style:       macdDefaultStyle,
		Players:     macdDefaultPlayers,
		Lit:         true,
		BodyColor:   "",
		TrimColor:   macdDefaultTrimColor,
		ScreenColor: macdDefaultScreenColor,
		Seed:        macdDefaultSeed,
	}
}

// MeshArcadeReport summarizes a BuildMeshArcade or WriteMeshArcadeGLB run.
type MeshArcadeReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Players   int        `json:"players"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type macdNormalizedOpts struct {
	style       string
	players     int
	lit         bool
	bodyColor   [3]float64
	trimColor   [3]float64
	screenColor [3]float64
	seed        int64
}

func macdDefaultBodyColor(style string) string {
	switch style {
	case "candy":
		return "#eceef2"
	case "cocktail":
		return "#4a3222"
	case "pinball":
		return "#a82428"
	case "racing":
		return "#cc2626"
	default:
		return "#243b6b"
	}
}

func macdNormalizeOptions(opts MeshArcadeOptions) (macdNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = macdDefaultStyle
	}
	switch style {
	case "upright", "candy", "cocktail", "pinball", "racing":
	default:
		return macdNormalizedOpts{}, fmt.Errorf("gen mesh arcade: unsupported style %q (want upright, candy, cocktail, pinball, or racing)", opts.Style)
	}

	players := opts.Players
	if players == 0 {
		players = macdDefaultPlayers
	}
	if players < macdMinPlayers || players > macdMaxPlayers {
		return macdNormalizedOpts{}, fmt.Errorf("gen mesh arcade: players must be in [%d, %d], got %d", macdMinPlayers, macdMaxPlayers, players)
	}

	rawBody := strings.TrimSpace(opts.BodyColor)
	if rawBody == "" {
		rawBody = macdDefaultBodyColor(style)
	}
	bodyColor, err := macdParseHexRGBLinear(rawBody)
	if err != nil {
		return macdNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	rawTrim := strings.TrimSpace(opts.TrimColor)
	if rawTrim == "" {
		rawTrim = macdDefaultTrimColor
	}
	trimColor, err := macdParseHexRGBLinear(rawTrim)
	if err != nil {
		return macdNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	rawScreen := strings.TrimSpace(opts.ScreenColor)
	if rawScreen == "" {
		rawScreen = macdDefaultScreenColor
	}
	screenColor, err := macdParseHexRGBLinear(rawScreen)
	if err != nil {
		return macdNormalizedOpts{}, diag.Usagef("-screen-color: %v", err)
	}

	return macdNormalizedOpts{
		style:       style,
		players:     players,
		lit:         opts.Lit,
		bodyColor:   bodyColor,
		trimColor:   trimColor,
		screenColor: screenColor,
		seed:        opts.Seed,
	}, nil
}

type macdParts struct {
	body     *macdSubmesh
	trim     *macdSubmesh
	metal    *macdSubmesh
	controls *macdSubmesh
	screen   *macdSubmesh
	marquee  *macdSubmesh
}

// BuildMeshArcade constructs a deterministic procedural retro arcade cabinet model.
func BuildMeshArcade(opts MeshArcadeOptions) (*scenemodel.Built, MeshArcadeReport, error) {
	cfg, err := macdNormalizeOptions(opts)
	if err != nil {
		return nil, MeshArcadeReport{}, err
	}

	rng := macdNewRNG(cfg.seed)
	mp := &macdParts{
		body:     &macdSubmesh{},
		trim:     &macdSubmesh{},
		metal:    &macdSubmesh{},
		controls: &macdSubmesh{},
		screen:   &macdSubmesh{},
		marquee:  &macdSubmesh{},
	}

	switch cfg.style {
	case "upright":
		macdBuildUpright(cfg, rng, mp)
	case "candy":
		macdBuildCandy(cfg, rng, mp)
	case "cocktail":
		macdBuildCocktail(cfg, rng, mp)
	case "pinball":
		macdBuildPinball(cfg, rng, mp)
	case "racing":
		macdBuildRacing(cfg, rng, mp)
	}

	// Ground the entire assembly cleanly at Y = 0.
	allSubmeshes := []*macdSubmesh{mp.body, mp.trim, mp.metal, mp.controls, mp.screen, mp.marquee}
	minY := math.Inf(1)
	for _, sm := range allSubmeshes {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range allSubmeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	bodyRough := float32(0.46)
	bodyMetal := float32(0.05)
	bodyCoat := float32(0.0)
	switch cfg.style {
	case "candy":
		bodyRough = 0.28
		bodyMetal = 0.02
		bodyCoat = 0.35
	case "racing":
		bodyRough = 0.32
		bodyMetal = 0.08
		bodyCoat = 0.30
	case "cocktail":
		bodyRough = 0.52
		bodyMetal = 0.0
		bodyCoat = 0.15
	}

	bodyMat := scenemodel.Material{
		Name: "arcade_body",
		BaseColor: math3d.Vec4{
			X: float32(cfg.bodyColor[0]),
			Y: float32(cfg.bodyColor[1]),
			Z: float32(cfg.bodyColor[2]),
			W: 1.0,
		},
		Roughness:          bodyRough,
		Metallic:           bodyMetal,
		Clearcoat:          bodyCoat,
		ClearcoatRoughness: 0.14,
	}

	trimMat := scenemodel.Material{
		Name: "arcade_trim",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trimColor[0]),
			Y: float32(cfg.trimColor[1]),
			Z: float32(cfg.trimColor[2]),
			W: 1.0,
		},
		Roughness: 0.52,
		Metallic:  0.12,
	}

	metalMat := scenemodel.Material{
		Name:      "arcade_metal",
		BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.79, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.88,
	}

	controlsMat := scenemodel.Material{
		Name:               "arcade_controls",
		BaseColor:          math3d.Vec4{X: 0.76, Y: 0.07, Z: 0.07, W: 1.0},
		Roughness:          0.22,
		Metallic:           0.04,
		Clearcoat:          0.40,
		ClearcoatRoughness: 0.10,
	}

	var screenMat scenemodel.Material
	var marqueeMat scenemodel.Material
	if cfg.lit {
		screenMat = scenemodel.Material{
			Name: "arcade_screen",
			BaseColor: math3d.Vec4{
				X: float32(cfg.screenColor[0]),
				Y: float32(cfg.screenColor[1]),
				Z: float32(cfg.screenColor[2]),
				W: 1.0,
			},
			Roughness:          0.12,
			Metallic:           0.0,
			Clearcoat:          0.70,
			ClearcoatRoughness: 0.08,
			Emissive: math3d.Vec3{
				X: float32(cfg.screenColor[0] * 2.2),
				Y: float32(cfg.screenColor[1] * 2.2),
				Z: float32(cfg.screenColor[2] * 2.2),
			},
		}
		// Warm backlit marquee blending screen color with bright acrylic white.
		mr := math.Min(1.0, cfg.screenColor[0]*0.65+0.35)
		mg := math.Min(1.0, cfg.screenColor[1]*0.65+0.35)
		mb := math.Min(1.0, cfg.screenColor[2]*0.65+0.35)
		marqueeMat = scenemodel.Material{
			Name:               "arcade_marquee",
			BaseColor:          math3d.Vec4{X: float32(mr), Y: float32(mg), Z: float32(mb), W: 1.0},
			Roughness:          0.18,
			Metallic:           0.0,
			Clearcoat:          0.35,
			ClearcoatRoughness: 0.12,
			Emissive: math3d.Vec3{
				X: float32(mr * 1.8),
				Y: float32(mg * 1.8),
				Z: float32(mb * 1.8),
			},
		}
	} else {
		screenMat = scenemodel.Material{
			Name:               "arcade_screen",
			BaseColor:          math3d.Vec4{X: 0.015, Y: 0.018, Z: 0.022, W: 1.0},
			Roughness:          0.14,
			Metallic:           0.0,
			Clearcoat:          0.70,
			ClearcoatRoughness: 0.08,
		}
		marqueeMat = scenemodel.Material{
			Name:               "arcade_marquee",
			BaseColor:          math3d.Vec4{X: 0.06, Y: 0.065, Z: 0.075, W: 1.0},
			Roughness:          0.24,
			Metallic:           0.0,
			Clearcoat:          0.25,
			ClearcoatRoughness: 0.15,
		}
	}

	entries := []struct {
		sm  *macdSubmesh
		mat scenemodel.Material
	}{
		{mp.body, bodyMat},
		{mp.trim, trimMat},
		{mp.metal, metalMat},
		{mp.controls, controlsMat},
		{mp.screen, screenMat},
		{mp.marquee, marqueeMat},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sm.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sm.positions,
				Normals:   e.sm.normals,
				UVs:       e.sm.uvs,
				Indices:   e.sm.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("arcade_" + cfg.style)
	if err := root.AddChild(node); err != nil {
		return nil, MeshArcadeReport{}, fmt.Errorf("gen mesh arcade: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{node.Name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: node.Name,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := MeshArcadeReport{
		Style:     cfg.style,
		Players:   cfg.players,
		Lit:       cfg.lit,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: macdCleanVec3(bMin),
		BoundsMax: macdCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshArcadeGLB generates a procedural arcade cabinet and writes it atomically to outPath.
func WriteMeshArcadeGLB(outPath string, opts MeshArcadeOptions) (MeshArcadeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshArcadeReport{}, errors.New("gen mesh arcade: output path is required")
	}

	built, rep, err := BuildMeshArcade(opts)
	if err != nil {
		return MeshArcadeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshArcadeReport{}, fmt.Errorf("gen mesh arcade: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshArcadeReport{}, fmt.Errorf("gen mesh arcade: mkdir: %w", err)
	}
	if err := macdWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshArcadeReport{}, fmt.Errorf("gen mesh arcade: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Upright (Classic 1980s Western wooden upright arcade cabinet)
// -----------------------------------------------------------------------------

func macdBuildUpright(cfg macdNormalizedOpts, rng *macdRNG, mp *macdParts) {
	// Subtle deterministic proportion jitter.
	wScale := 1.0 + (rng.Float64()-0.5)*0.03
	hScale := 1.0 + (rng.Float64()-0.5)*0.02

	halfW := 0.34 * wScale
	panelT := 0.024
	innerW := halfW - panelT
	footH := 0.02

	// 4 rubber leveler feet at Y = 0..footH.
	for _, sx := range []float64{-halfW + 0.05, halfW - 0.05} {
		for _, sz := range []float64{-0.31, 0.21} {
			mp.trim.AddCylinder(sx, 0, sz, 0.025, 0.022, footH, 10)
		}
	}

	// Side panel 2D silhouette in (z, y), counter-clockwise in the Z-Y plane.
	profile := [][2]float64{
		{-0.38, footH},
		{0.26, footH},
		{0.26, 0.78 * hScale},
		{0.42, 0.85 * hScale},
		{0.42, 0.94 * hScale},
		{0.18, 0.99 * hScale},
		{0.05, 1.48 * hScale},
		{0.34, 1.56 * hScale},
		{0.34, 1.72 * hScale},
		{-0.38, 1.78 * hScale},
	}

	// Left & right sculpted wooden side panels.
	mp.body.addExtrudedProfileX(profile, -halfW, -innerW)
	mp.body.addExtrudedProfileX(profile, innerW, halfW)

	// T-molding trim along the front edge of both side panels.
	tMoldHalf := 0.015
	for i := 1; i < len(profile)-1; i++ {
		p0 := profile[i]
		p1 := profile[i+1]
		mp.trim.addBeamZYE(p0[0], p0[1], p1[0], p1[1], -halfW-0.003, -innerW+0.003, tMoldHalf)
		mp.trim.addBeamZYE(p0[0], p0[1], p1[0], p1[1], innerW-0.003, halfW+0.003, tMoldHalf)
	}

	// Lower cabinet body & back wall.
	mp.body.AddBox(-innerW, footH, -0.375, innerW, 0.85*hScale, 0.255)
	mp.body.AddBox(-innerW, 0.85*hScale, -0.375, innerW, 1.74*hScale, -0.34)
	// Top roof panel.
	mp.body.AddBox(-innerW, 1.72*hScale, -0.375, innerW, 1.75*hScale, 0.33)
	// Speaker soffit under the marquee.
	mp.body.AddBox(-innerW, 1.48*hScale, 0.05, innerW, 1.55*hScale, 0.33)
	// Speaker grille slats.
	for i := 0; i < 6; i++ {
		z := 0.10 + float64(i)*0.032
		mp.trim.AddBox(-innerW*0.68, 1.474*hScale, z, innerW*0.68, 1.482*hScale, z+0.012)
	}

	// Lower coin door on front panel (z = 0.255).
	macdAddCoinDoor(mp, 0, 0.22*hScale, 0.62*hScale, 0.255, 0.34*wScale)

	// Control deck housing (sloped slightly toward player).
	deckYBack := 0.945 * hScale
	deckYFront := 0.895 * hScale
	mp.body.AddBox(-innerW, 0.80*hScale, 0.16, innerW, deckYFront, 0.415)
	mp.trim.addSlopedDeck(-innerW, innerW, 0.16, 0.425, deckYBack, deckYFront, 0.022)

	// Player joystick & button clusters on the control deck.
	macdAddPlayerClusters(mp, cfg.players, rng, innerW*0.92, 0.21, 0.39, deckYBack+0.012, deckYFront+0.012, false)

	// Recessed angled CRT bezel and curved glowing CRT screen.
	scrY0 := 1.00 * hScale
	scrY1 := 1.46 * hScale
	scrZ0 := 0.19
	scrZ1 := 0.06
	// Dark CRT surround bezel frame (top, bottom, left, right).
	mp.trim.addBezelFrame(-innerW, innerW, scrY0, scrY1, scrZ0, scrZ1, 0.065, 0.04)
	// Curved CRT glass screen with clean [0,1]^2 UV.
	mp.screen.AddCurvedScreen(-innerW+0.062, innerW-0.062, scrY0+0.045, scrY1-0.045, scrZ0-0.012, scrZ1-0.012, 0.026, 6, 4)

	// Upper backlit marquee box.
	mqY0 := 1.56 * hScale
	mqY1 := 1.72 * hScale
	mqZ := 0.332
	mp.trim.addBezelFrame(-innerW, innerW, mqY0, mqY1, mqZ, mqZ, 0.024, 0.022)
	mp.marquee.addScreenQuad(-innerW+0.022, innerW-0.022, mqY0+0.018, mqY1-0.018, mqZ+0.002, mqZ+0.002)
}

// -----------------------------------------------------------------------------
// Style 2: Candy (Japanese white rounded-plastic sit-down Astro City cab)
// -----------------------------------------------------------------------------

func macdBuildCandy(cfg macdNormalizedOpts, rng *macdRNG, mp *macdParts) {
	wScale := 1.0 + (rng.Float64()-0.5)*0.025
	hScale := 1.0 + (rng.Float64()-0.5)*0.02

	halfW := 0.37 * wScale
	footH := 0.025

	// 4 low caster/leveler feet at Y = 0.
	for _, sx := range []float64{-halfW + 0.06, halfW - 0.06} {
		for _, sz := range []float64{-0.30, 0.22} {
			mp.trim.AddCylinder(sx, 0, sz, 0.028, 0.028, footH, 10)
		}
	}

	// Lower molded pedestal base with recessed dark toe-kick.
	mp.trim.AddBox(-halfW+0.03, footH, -0.34, halfW-0.03, 0.10*hScale, 0.25)
	mp.body.AddBox(-halfW, 0.10*hScale, -0.36, halfW, 0.63*hScale, 0.28)
	// Molded vertical side cheeks.
	mp.body.AddBox(-halfW-0.015, 0.12*hScale, -0.32, -halfW+0.01, 0.65*hScale, 0.24)
	mp.body.AddBox(halfW-0.01, 0.12*hScale, -0.32, halfW+0.015, 0.65*hScale, 0.24)

	// Coin box door on lower pedestal.
	macdAddCoinDoor(mp, 0, 0.16*hScale, 0.50*hScale, 0.28, 0.30*wScale)

	// Low ergonomic sit-down control deck cantilevered forward.
	deckYBack := 0.715 * hScale
	deckYFront := 0.680 * hScale
	mp.body.AddBox(-halfW-0.01, 0.61*hScale, 0.18, halfW+0.01, deckYFront, 0.45)
	// Curved front wrist rest bolster.
	mp.body.AddCylinderX(0, deckYFront-0.015, 0.45, 0.028, (halfW+0.01)*2, 10)
	// Control panel top plate.
	mp.trim.addSlopedDeck(-halfW+0.03, halfW-0.03, 0.21, 0.43, deckYBack, deckYFront+0.008, 0.018)

	// Twin-player Sanwa-style joysticks + 6-button layouts.
	macdAddPlayerClusters(mp, cfg.players, rng, (halfW-0.04)*0.94, 0.24, 0.41, deckYBack+0.01, deckYFront+0.018, true)

	// Curved CRT monitor hood / shroud.
	hoodY0 := 0.72 * hScale
	hoodY1 := 1.29 * hScale
	// Rear rounded CRT shell housing.
	mp.body.AddBox(-halfW, hoodY0, -0.40, halfW, hoodY1-0.06, 0.14)
	// Sculpted curved hood arch over the CRT.
	archSegs := 10
	for i := 0; i < archSegs; i++ {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		a0 := t0 * math.Pi
		a1 := t1 * math.Pi
		x0 := -halfW * math.Cos(a0)
		x1 := -halfW * math.Cos(a1)
		y0 := hoodY1 - 0.06 + 0.08*math.Sin(a0)
		y1 := hoodY1 - 0.06 + 0.08*math.Sin(a1)
		mp.body.AddQuad(
			x0, y0, 0.22,
			x1, y1, 0.22,
			x1, y1, -0.38,
			x0, y0, -0.38,
		)
	}
	// Side cheeks around the monitor hood.
	mp.body.AddBox(-halfW-0.015, hoodY0, -0.36, -halfW+0.03, hoodY1-0.05, 0.22)
	mp.body.AddBox(halfW-0.03, hoodY0, -0.36, halfW+0.015, hoodY1-0.05, 0.22)

	// Twin upper stereo speaker pods.
	for _, sx := range []float64{-halfW + 0.10, halfW - 0.10} {
		mp.trim.AddBox(sx-0.07, hoodY1-0.04, 0.14, sx+0.07, hoodY1+0.01, 0.225)
	}

	// Dark curved CRT bezel and large 29-inch curved screen.
	scrY0 := hoodY0 + 0.03
	scrY1 := hoodY1 - 0.05
	mp.trim.addBezelFrame(-halfW+0.03, halfW-0.03, scrY0, scrY1, 0.205, 0.135, 0.055, 0.035)
	mp.screen.AddCurvedScreen(-halfW+0.082, halfW-0.082, scrY0+0.04, scrY1-0.04, 0.195, 0.125, 0.034, 8, 6)

	// Top backlit marquee header bracket.
	mqY0 := hoodY1 + 0.02
	mqY1 := 1.44 * hScale
	mqZ := 0.18
	mp.body.AddBox(-halfW*0.76, mqY0-0.01, mqZ-0.035, -halfW*0.72, mqY1+0.01, mqZ+0.015)
	mp.body.AddBox(halfW*0.72, mqY0-0.01, mqZ-0.035, halfW*0.76, mqY1+0.01, mqZ+0.015)
	mp.trim.AddBox(-halfW*0.72, mqY0-0.008, mqZ-0.03, halfW*0.72, mqY1+0.008, mqZ)
	mp.marquee.addScreenQuad(-halfW*0.71, halfW*0.71, mqY0, mqY1, mqZ+0.002, mqZ+0.002)
}

// -----------------------------------------------------------------------------
// Style 3: Cocktail (Low glass-top tabletop cocktail arcade machine)
// -----------------------------------------------------------------------------

func macdBuildCocktail(cfg macdNormalizedOpts, rng *macdRNG, mp *macdParts) {
	wScale := 1.0 + (rng.Float64()-0.5)*0.03
	hScale := 1.0 + (rng.Float64()-0.5)*0.02

	topHalfW := 0.43 * wScale
	topHalfD := 0.31 * wScale
	tableH := 0.74 * hScale
	pedHalfW := 0.27 * wScale
	pedHalfD := 0.22 * wScale
	pedY0 := 0.18 * hScale
	pedY1 := tableH - 0.05

	// 4 slender chrome legs with rubber feet grounded at Y = 0.
	legX := pedHalfW - 0.03
	legZ := pedHalfD - 0.03
	for _, sx := range []float64{-legX, legX} {
		for _, sz := range []float64{-legZ, legZ} {
			mp.trim.AddCylinder(sx, 0, sz, 0.024, 0.022, 0.018, 10)
			mp.metal.AddCylinder(sx, 0.018, sz, 0.016, 0.016, pedY0+0.04, 12)
		}
	}
	// Chrome leg crossbars.
	mp.metal.AddBox(-legX, 0.09*hScale, -legZ-0.008, legX, 0.106*hScale, -legZ+0.008)
	mp.metal.AddBox(-legX, 0.09*hScale, legZ-0.008, legX, 0.106*hScale, legZ+0.008)

	// Central wooden pedestal body.
	mp.body.AddBox(-pedHalfW, pedY0, -pedHalfD, pedHalfW, pedY1, pedHalfD)
	// Side coin door on +X face of pedestal.
	mp.trim.AddBox(pedHalfW, pedY0+0.06, -0.09, pedHalfW+0.014, pedY1-0.08, 0.09)
	mp.metal.AddBox(pedHalfW+0.014, pedY0+0.12, -0.03, pedHalfW+0.022, pedY0+0.20, 0.03)

	// Overhanging tabletop with chrome bumper rim and dark inner well.
	mp.body.AddBox(-topHalfW+0.012, pedY1, -topHalfD+0.012, topHalfW-0.012, tableH-0.012, topHalfD-0.012)
	// Chrome edge trim around all 4 sides of tabletop.
	mp.metal.AddBox(-topHalfW, pedY1+0.004, topHalfD-0.014, topHalfW, tableH, topHalfD)
	mp.metal.AddBox(-topHalfW, pedY1+0.004, -topHalfD, topHalfW, tableH, -topHalfD+0.014)
	mp.metal.AddBox(-topHalfW, pedY1+0.004, -topHalfD+0.014, -topHalfW+0.014, tableH, topHalfD-0.014)
	mp.metal.AddBox(topHalfW-0.014, pedY1+0.004, -topHalfD+0.014, topHalfW, tableH, topHalfD-0.014)

	// Recessed dark glass bezel deck on top face.
	mp.trim.AddBox(-topHalfW+0.018, tableH-0.012, -topHalfD+0.018, topHalfW-0.018, tableH-0.002, topHalfD-0.018)

	// Horizontal recessed CRT screen facing +Y with clean [0,1]^2 UV.
	scrHalfW := topHalfW * 0.62
	scrHalfD := topHalfD * 0.60
	mp.screen.addHorizontalScreen(-scrHalfW, scrHalfW, -scrHalfD, scrHalfD, tableH+0.001, 0.012, 6, 4)

	// Backlit title/instruction placard under glass along +Z edge of bezel.
	mp.marquee.addHorizontalQuad(-scrHalfW*0.75, scrHalfW*0.75, scrHalfD+0.022, topHalfD-0.026, tableH+0.001)

	// Opposing player control panels cantilevered on +Z (and -Z when Players == 2).
	cpHalfW := 0.16 * wScale
	cpDepth := 0.11
	cpY0 := pedY1 - 0.07
	cpY1 := pedY1 - 0.005
	sides := []float64{1.0}
	if cfg.players == 2 {
		sides = append(sides, -1.0)
	}
	for _, dir := range sides {
		zInner := dir * pedHalfD
		zOuter := dir * (topHalfD + cpDepth*0.65)
		zMin, zMax := zInner, zOuter
		if zMin > zMax {
			zMin, zMax = zMax, zMin
		}
		mp.trim.AddBox(-cpHalfW, cpY0, zMin, cpHalfW, cpY1, zMax)
		mp.metal.AddBox(-cpHalfW-0.006, cpY1-0.012, zMin, cpHalfW+0.006, cpY1+0.002, zMax)

		// Joystick & 3 buttons per cocktail player.
		stickX := -0.065 * dir
		stickZ := dir * (topHalfD + cpDepth*0.18)
		macdAddJoystick(mp, stickX, cpY1+0.002, stickZ, (rng.Float64()-0.5)*0.08, (rng.Float64()-0.5)*0.08)
		for b := 0; b < 3; b++ {
			bx := (0.02 + float64(b)*0.042) * dir
			bz := stickZ + dir*(float64(b%2)*0.015-0.008)
			macdAddButton(mp, bx, cpY1+0.002, bz, 0.015)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 4: Pinball (Classic slanted-playfield arcade pinball table)
// -----------------------------------------------------------------------------

func macdBuildPinball(cfg macdNormalizedOpts, rng *macdRNG, mp *macdParts) {
	wScale := 1.0 + (rng.Float64()-0.5)*0.025
	hScale := 1.0 + (rng.Float64()-0.5)*0.02

	halfW := 0.29 * wScale
	zBack := -0.64
	zFront := 0.64
	// Authentic ~6.5 degree playfield pitch: higher at back, lower at front.
	yFrontBot := 0.72 * hScale
	yFrontTop := 0.92 * hScale
	yBackBot := 0.84 * hScale
	yBackTop := 1.06 * hScale

	// 4 slender chrome legs with rubber foot pads grounded at Y = 0.
	legOffsets := [][3]float64{
		{-halfW + 0.025, zFront - 0.05, yFrontBot + 0.08},
		{halfW - 0.025, zFront - 0.05, yFrontBot + 0.08},
		{-halfW + 0.025, zBack + 0.07, yBackBot + 0.08},
		{halfW - 0.025, zBack + 0.07, yBackBot + 0.08},
	}
	for _, lo := range legOffsets {
		mp.trim.AddCylinder(lo[0], 0, lo[1], 0.024, 0.020, 0.02, 10)
		mp.metal.AddCylinder(lo[0], 0.02, lo[1], 0.017, 0.021, lo[2]-0.02, 10)
	}

	// Main slanted playfield cabinet body (extruded side profile along X).
	cabProfile := [][2]float64{
		{zBack, yBackBot},
		{zFront, yFrontBot},
		{zFront, yFrontTop},
		{zBack, yBackTop},
	}
	mp.body.addExtrudedProfileX(cabProfile, -halfW, halfW)

	// Brushed chrome side rails & front lockdown bar.
	mp.metal.addBeamZYE(zBack, yBackTop+0.008, zFront, yFrontTop+0.008, -halfW-0.01, -halfW+0.018, 0.014)
	mp.metal.addBeamZYE(zBack, yBackTop+0.008, zFront, yFrontTop+0.008, halfW-0.018, halfW+0.01, 0.014)
	mp.metal.AddBox(-halfW-0.012, yFrontTop-0.01, zFront-0.02, halfW+0.012, yFrontTop+0.024, zFront+0.024)

	// Front coin door.
	macdAddCoinDoor(mp, -0.02, yFrontBot+0.02, yFrontTop-0.04, zFront, 0.24*wScale)

	// Side flipper buttons (left & right).
	mp.controls.AddCylinderX(-halfW-0.012, yFrontTop-0.06, zFront-0.14, 0.018, 0.024, 12)
	mp.controls.AddCylinderX(halfW+0.012, yFrontTop-0.06, zFront-0.14, 0.018, 0.024, 12)

	// Front right spring plunger (chrome rod + red knob).
	plungerX := halfW - 0.065
	plungerY := yFrontTop - 0.075
	mp.metal.AddCylinderZ(plungerX, plungerY, zFront, 0.010, 0.085, 10)
	mp.controls.AddSphere(plungerX, plungerY, zFront+0.09, 0.022, 10, 8)

	// Slanted recessed playfield surface with clean [0,1]^2 UV.
	pfZ0 := zFront - 0.04
	pfZ1 := zBack + 0.08
	pfY := func(z float64) float64 {
		t := (z - zFront) / (zBack - zFront)
		return yFrontTop + t*(yBackTop-yFrontTop) + 0.004
	}
	mp.screen.addScreenQuad(-halfW+0.025, halfW-0.025, pfY(pfZ0), pfY(pfZ1), pfZ0, pfZ1)

	// 3D pinball playfield props: 3 pop bumpers, 2 angled flippers, side guide lanes.
	bumpers := [][2]float64{
		{-0.09 + (rng.Float64()-0.5)*0.015, -0.22},
		{0.09 + (rng.Float64()-0.5)*0.015, -0.22},
		{(rng.Float64() - 0.5) * 0.02, -0.06},
	}
	for _, b := range bumpers {
		by := pfY(b[1])
		mp.metal.AddCylinder(b[0], by, b[1], 0.036, 0.032, 0.022, 12)
		mp.controls.AddCylinder(b[0], by+0.022, b[1], 0.040, 0.034, 0.016, 12)
	}
	// Left & right flippers near front drain.
	for _, s := range []float64{-1, 1} {
		fz := zFront - 0.22
		fy := pfY(fz)
		mp.controls.AddBox(s*0.14-0.045, fy, fz-0.015, s*0.04+0.045, fy+0.022, fz+0.015)
	}
	// Chrome shooter lane divider on right side.
	mp.metal.addBeamZYE(zBack+0.12, pfY(zBack+0.12)+0.012, zFront-0.06, pfY(zFront-0.06)+0.012, halfW-0.075, halfW-0.065, 0.012)

	// Tall upright backlit backglass headbox at the rear.
	hbHalfW := halfW + 0.04
	hbY0 := yBackTop - 0.02
	hbY1 := 1.88 * hScale
	hbZ0 := zBack - 0.02
	hbZ1 := zBack + 0.24
	mp.body.AddBox(-hbHalfW, hbY0, hbZ0, hbHalfW, hbY1, hbZ1)
	// Speaker / DMD lower panel on headbox front.
	dmdY1 := hbY0 + 0.16*hScale
	mp.trim.AddBox(-hbHalfW+0.025, hbY0+0.015, hbZ1, hbHalfW-0.025, dmdY1, hbZ1+0.016)
	// Backlit backglass display with clean [0,1]^2 UV.
	mp.trim.addBezelFrame(-hbHalfW+0.02, hbHalfW-0.02, dmdY1+0.015, hbY1-0.02, hbZ1+0.008, hbZ1+0.008, 0.022, 0.022)
	mp.marquee.addScreenQuad(-hbHalfW+0.04, hbHalfW-0.04, dmdY1+0.035, hbY1-0.04, hbZ1+0.012, hbZ1+0.012)
}

// -----------------------------------------------------------------------------
// Style 5: Racing (Sit-down arcade driving cabinet with bucket seat & wheel)
// -----------------------------------------------------------------------------

func macdBuildRacing(cfg macdNormalizedOpts, rng *macdRNG, mp *macdParts) {
	wScale := 1.0 + (rng.Float64()-0.5)*0.025
	hScale := 1.0 + (rng.Float64()-0.5)*0.02

	halfW := 0.41 * wScale
	footH := 0.02

	// Continuous floor baseplate & rubber levelers grounded at Y = 0.
	for _, sx := range []float64{-halfW + 0.06, halfW - 0.06} {
		for _, sz := range []float64{-0.76, 0.0, 0.74} {
			mp.trim.AddCylinder(sx, 0, sz, 0.028, 0.024, footH, 10)
		}
	}
	mp.trim.AddBox(-halfW+0.02, footH, -0.82, halfW-0.02, 0.09*hScale, 0.80)
	// Metallic side kick-rails along platform.
	mp.metal.AddBox(-halfW, footH+0.01, -0.80, -halfW+0.022, 0.10*hScale, 0.78)
	mp.metal.AddBox(halfW-0.022, footH+0.01, -0.80, halfW, 0.10*hScale, 0.78)

	// Front monitor & dashboard fiberglass unit (-Z end, facing +Z toward driver).
	mp.body.AddBox(-halfW, 0.09*hScale, -0.82, halfW, 0.72*hScale, -0.18)
	// Angled dashboard console.
	mp.trim.AddBox(-halfW+0.04, 0.56*hScale, -0.26, halfW-0.04, 0.76*hScale, -0.02)

	// Recessed footwell pedals (gas + brake).
	mp.trim.AddBox(-0.14, 0.10*hScale, -0.28, -0.04, 0.24*hScale, -0.16)
	mp.metal.AddBox(-0.13, 0.12*hScale, -0.17, -0.05, 0.26*hScale, -0.14)
	mp.trim.AddBox(0.05, 0.10*hScale, -0.28, 0.15, 0.27*hScale, -0.16)
	mp.metal.AddBox(0.06, 0.12*hScale, -0.17, 0.14, 0.29*hScale, -0.14)

	// Steering column & circular steering wheel facing driver (+Z).
	wheelY := 0.76 * hScale
	wheelZ := 0.07
	mp.metal.AddCylinderZ(0, wheelY-0.02, -0.08, 0.024, 0.15, 12)
	wheelTilt := 0.28 + (rng.Float64()-0.5)*0.04
	mp.trim.addTorusTiltedX(0, wheelY, wheelZ, 0.145, 0.020, wheelTilt, 20, 8)
	// 3 steering wheel spokes + center horn cap.
	mp.metal.AddBox(-0.135, wheelY-0.012, wheelZ-0.01, 0.135, wheelY+0.012, wheelZ+0.01)
	mp.metal.AddBox(-0.012, wheelY-0.13, wheelZ-0.01, 0.012, wheelY, wheelZ+0.01)
	mp.controls.AddCylinderZ(0, wheelY, wheelZ-0.015, 0.038, 0.036, 12)

	// Right-side sequential gear shifter & start button.
	shiftX := halfW - 0.10
	mp.trim.AddBox(shiftX-0.045, 0.62*hScale, -0.14, shiftX+0.045, 0.72*hScale, 0.02)
	mp.metal.AddCylinder(shiftX, 0.72*hScale, -0.05, 0.009, 0.009, 0.11, 10)
	mp.controls.AddSphere(shiftX, 0.83*hScale, -0.05, 0.022, 10, 8)
	macdAddButton(mp, -halfW+0.12, 0.76*hScale, -0.06, 0.018)

	// Hooded widescreen display.
	scrY0 := 0.76 * hScale
	scrY1 := 1.24 * hScale
	mp.body.AddBox(-halfW, scrY0, -0.80, halfW, scrY1+0.05, -0.22)
	// Glare-shield hood visor projecting toward driver.
	mp.body.AddBox(-halfW, scrY1+0.02, -0.26, halfW, scrY1+0.06, -0.04)
	mp.body.AddBox(-halfW, scrY0, -0.26, -halfW+0.04, scrY1+0.05, -0.08)
	mp.body.AddBox(halfW-0.04, scrY0, -0.26, halfW, scrY1+0.05, -0.08)
	// Dark bezel + wide glowing display with clean [0,1]^2 UV.
	mp.trim.addBezelFrame(-halfW+0.04, halfW-0.04, scrY0+0.01, scrY1+0.02, -0.20, -0.22, 0.04, 0.03)
	mp.screen.addScreenQuad(-halfW+0.075, halfW-0.075, scrY0+0.04, scrY1-0.01, -0.195, -0.215)

	// Upper illuminated race marquee / topper sign on twin chrome struts.
	mqY0 := scrY1 + 0.11
	mqY1 := 1.56 * hScale
	for _, sx := range []float64{-halfW * 0.55, halfW * 0.55} {
		mp.metal.AddCylinder(sx, scrY1+0.05, -0.24, 0.016, 0.016, mqY0-scrY1-0.04, 10)
	}
	mp.body.AddBox(-halfW*0.86, mqY0-0.015, -0.28, halfW*0.86, mqY1+0.015, -0.20)
	mp.marquee.addScreenQuad(-halfW*0.82, halfW*0.82, mqY0, mqY1, -0.198, -0.198)

	// Rear racing bucket seat assembly (+Z side, facing -Z toward wheel & screen).
	seatZ := 0.50
	seatW := 0.27 * wScale
	// Slide rails & riser pedestal.
	mp.metal.AddBox(-seatW+0.04, 0.09*hScale, seatZ-0.22, -seatW+0.07, 0.14*hScale, seatZ+0.20)
	mp.metal.AddBox(seatW-0.07, 0.09*hScale, seatZ-0.22, seatW-0.04, 0.14*hScale, seatZ+0.20)
	mp.trim.AddBox(-seatW+0.02, 0.14*hScale, seatZ-0.18, seatW-0.02, 0.34*hScale, seatZ+0.18)
	// Seat cushion & side thigh bolsters.
	mp.trim.AddBox(-seatW, 0.34*hScale, seatZ-0.22, seatW, 0.43*hScale, seatZ+0.20)
	mp.body.AddBox(-seatW-0.03, 0.33*hScale, seatZ-0.20, -seatW+0.02, 0.48*hScale, seatZ+0.20)
	mp.body.AddBox(seatW-0.02, 0.33*hScale, seatZ-0.20, seatW+0.03, 0.48*hScale, seatZ+0.20)
	// Reclined bucket seat backrest shell + cushion.
	backProfile := [][2]float64{
		{seatZ + 0.12, 0.40 * hScale},
		{seatZ + 0.24, 0.40 * hScale},
		{seatZ + 0.34, 1.06 * hScale},
		{seatZ + 0.22, 1.08 * hScale},
	}
	mp.body.addExtrudedProfileX(backProfile, -seatW-0.02, seatW+0.02)
	cushProfile := [][2]float64{
		{seatZ + 0.09, 0.42 * hScale},
		{seatZ + 0.14, 0.42 * hScale},
		{seatZ + 0.23, 1.02 * hScale},
		{seatZ + 0.18, 1.02 * hScale},
	}
	mp.trim.addExtrudedProfileX(cushProfile, -seatW+0.03, seatW-0.03)
	// Headrest stereo speaker pods.
	mp.trim.AddBox(-seatW+0.04, 1.04*hScale, seatZ+0.20, seatW-0.04, 1.18*hScale, seatZ+0.33)
}

// -----------------------------------------------------------------------------
// Shared Arcade Component Builders
// -----------------------------------------------------------------------------

func macdAddCoinDoor(mp *macdParts, cx, y0, y1, zFront, width float64) {
	hw := width * 0.5
	mp.trim.AddBox(cx-hw, y0, zFront, cx+hw, y1, zFront+0.018)
	// Twin coin-entry slots & reject buttons.
	slotY0 := y0 + (y1-y0)*0.56
	slotY1 := y0 + (y1-y0)*0.84
	for _, s := range []float64{-0.26, 0.26} {
		sx := cx + s*width
		mp.metal.AddBox(sx-0.028, slotY0, zFront+0.018, sx+0.028, slotY1, zFront+0.026)
		mp.controls.AddBox(sx-0.014, slotY0+0.012, zFront+0.026, sx+0.014, slotY0+0.044, zFront+0.034)
	}
	// Lower coin return flap & lock cylinder.
	mp.metal.AddBox(cx-hw*0.55, y0+(y1-y0)*0.16, zFront+0.018, cx+hw*0.55, y0+(y1-y0)*0.40, zFront+0.025)
	mp.metal.AddCylinderZ(cx, y1-0.026, zFront+0.018, 0.011, 0.012, 10)
}

func macdAddPlayerClusters(mp *macdParts, players int, rng *macdRNG, halfSpan, zBack, zFront, yBack, yFront float64, curvedButtons bool) {
	evalY := func(z float64) float64 {
		t := (z - zBack) / (zFront - zBack)
		return yBack + t*(yFront-yBack)
	}

	centers := []float64{0.0}
	if players == 2 {
		centers = []float64{-halfSpan * 0.48, halfSpan * 0.48}
	}

	zMid := 0.5 * (zBack + zFront)
	for idx, cx := range centers {
		// Joystick on left side of player cluster.
		stickX := cx - 0.072
		stickZ := zMid + 0.005
		leanX := (rng.Float64() - 0.5) * 0.09
		leanZ := (rng.Float64() - 0.5) * 0.09
		macdAddJoystick(mp, stickX, evalY(stickZ), stickZ, leanX, leanZ)

		// 6-button arcade layout (2 rows of 3) on right side of cluster.
		for row := 0; row < 2; row++ {
			for col := 0; col < 3; col++ {
				bx := cx + 0.012 + float64(col)*0.038
				curveOffset := 0.0
				if curvedButtons && col == 1 {
					curveOffset = -0.009
				}
				bz := zMid - 0.016 + float64(row)*0.038 + curveOffset
				macdAddButton(mp, bx, evalY(bz), bz, 0.014)
			}
		}

		// Start button near top-left of cluster.
		startX := cx - 0.065 + float64(idx)*0.01
		startZ := zBack + 0.026
		macdAddButton(mp, startX, evalY(startZ), startZ, 0.012)
	}
}

func macdAddJoystick(mp *macdParts, x, y, z, leanX, leanZ float64) {
	// Dust washer.
	mp.trim.AddCylinder(x, y, z, 0.024, 0.022, 0.006, 12)
	// Chrome shaft (optionally slightly leaned by seed).
	shaftH := 0.056
	topX := x + leanX*shaftH
	topY := y + 0.006 + shaftH
	topZ := z + leanZ*shaftH
	mp.metal.AddCylinderBetween(x, y+0.004, z, topX, topY, topZ, 0.0055, 10)
	// Glossy ball-top knob.
	mp.controls.AddSphere(topX, topY+0.012, topZ, 0.018, 12, 8)
}

func macdAddButton(mp *macdParts, x, y, z, radius float64) {
	mp.trim.AddCylinder(x, y, z, radius*1.15, radius*1.10, 0.006, 12)
	mp.controls.AddCylinder(x, y+0.005, z, radius*0.88, radius*0.84, 0.009, 12)
}

// -----------------------------------------------------------------------------
// Low-level Geometry Accumulator (all outward unit normals, finite UVs)
// -----------------------------------------------------------------------------

type macdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *macdSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = macdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *macdSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *macdSubmesh) AddQuad(
	ax, ay, az,
	bx, by, bz,
	cx, cy, cz,
	dx, dy, dz float64,
) {
	m.AddQuadUV(ax, ay, az, bx, by, bz, cx, cy, cz, dx, dy, dz, 0, 1, 1, 1, 1, 0, 0, 0)
}

func (m *macdSubmesh) AddQuadUV(
	ax, ay, az,
	bx, by, bz,
	cx, cy, cz,
	dx, dy, dz float64,
	au, av, bu, bv, cu, cv, du, dv float64,
) {
	nx, ny, nz := macdTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz)
	ia := m.AddVertex(ax, ay, az, nx, ny, nz, au, av)
	ib := m.AddVertex(bx, by, bz, nx, ny, nz, bu, bv)
	ic := m.AddVertex(cx, cy, cz, nx, ny, nz, cu, cv)
	id := m.AddVertex(dx, dy, dz, nx, ny, nz, du, dv)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *macdSubmesh) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	// Front (+Z)
	m.AddQuad(x0, y0, z1, x1, y0, z1, x1, y1, z1, x0, y1, z1)
	// Back (-Z)
	m.AddQuad(x1, y0, z0, x0, y0, z0, x0, y1, z0, x1, y1, z0)
	// Right (+X)
	m.AddQuad(x1, y0, z1, x1, y0, z0, x1, y1, z0, x1, y1, z1)
	// Left (-X)
	m.AddQuad(x0, y0, z0, x0, y0, z1, x0, y1, z1, x0, y1, z0)
	// Top (+Y)
	m.AddQuad(x0, y1, z1, x1, y1, z1, x1, y1, z0, x0, y1, z0)
	// Bottom (-Y)
	m.AddQuad(x0, y0, z0, x1, y0, z0, x1, y0, z1, x0, y0, z1)
}

// addSlopedDeck adds a solid deck slab between zBack and zFront with top face sloping from yBack to yFront.
func (m *macdSubmesh) addSlopedDeck(x0, x1, zBack, zFront, yBack, yFront, thickness float64) {
	prof := [][2]float64{
		{zBack, yBack - thickness},
		{zFront, yFront - thickness},
		{zFront, yFront},
		{zBack, yBack},
	}
	m.addExtrudedProfileX(prof, x0, x1)
}

// addBezelFrame adds a 4-sided rectangular frame tilted from (y0, z0) at bottom to (y1, z1) at top.
func (m *macdSubmesh) addBezelFrame(x0, x1, y0, y1, z0, z1, borderX, borderY float64) {
	evalZ := func(y float64) float64 {
		if math.Abs(y1-y0) < 1e-9 {
			return z0
		}
		return z0 + ((y-y0)/(y1-y0))*(z1-z0)
	}
	depth := 0.024
	// Bottom bar
	yb1 := y0 + borderY
	m.addTiltedSlab(x0, x1, y0, yb1, evalZ(y0), evalZ(yb1), depth)
	// Top bar
	yt0 := y1 - borderY
	m.addTiltedSlab(x0, x1, yt0, y1, evalZ(yt0), evalZ(y1), depth)
	// Left bar
	m.addTiltedSlab(x0, x0+borderX, yb1, yt0, evalZ(yb1), evalZ(yt0), depth)
	// Right bar
	m.addTiltedSlab(x1-borderX, x1, yb1, yt0, evalZ(yb1), evalZ(yt0), depth)
}

func (m *macdSubmesh) addTiltedSlab(x0, x1, y0, y1, z0, z1, depth float64) {
	prof := [][2]float64{
		{z0 - depth, y0},
		{z0, y0},
		{z1, y1},
		{z1 - depth, y1},
	}
	m.addExtrudedProfileX(prof, x0, x1)
}

// addScreenQuad emits a single flat display quad facing +Z with clean [0,1]^2 UV.
func (m *macdSubmesh) addScreenQuad(x0, x1, y0, y1, z0, z1 float64) {
	m.AddQuadUV(
		x0, y0, z0,
		x1, y0, z0,
		x1, y1, z1,
		x0, y1, z1,
		0, 1,
		1, 1,
		1, 0,
		0, 0,
	)
}

// addCurvedScreen emits a gently bulged CRT glass grid facing +Z with clean [0,1]^2 UV.
func (m *macdSubmesh) AddCurvedScreen(x0, x1, y0, y1, z0, z1, bulge float64, cols, rows int) {
	if cols < 2 {
		cols = 2
	}
	if rows < 2 {
		rows = 2
	}
	// Compute tilted surface normal for bulge direction.
	dy := y1 - y0
	dz := z1 - z0
	bnx, bny, bnz := macdNormalize3(0, -dz, dy)

	grid := make([][]uint32, rows+1)
	for r := 0; r <= rows; r++ {
		vFrac := float64(r) / float64(rows) // 0 = bottom, 1 = top
		grid[r] = make([]uint32, cols+1)
		for c := 0; c <= cols; c++ {
			uFrac := float64(c) / float64(cols) // 0 = left, 1 = right
			x := x0 + uFrac*(x1-x0)
			y := y0 + vFrac*(y1-y0)
			z := z0 + vFrac*(z1-z0)

			// Smooth cosine bulge peaking at center (0.5, 0.5).
			bx := math.Sin(uFrac * math.Pi)
			by := math.Sin(vFrac * math.Pi)
			offset := bulge * bx * by
			px := x + bnx*offset
			py := y + bny*offset
			pz := z + bnz*offset

			// Approximate smooth outward normal on the curved glass.
			dOdu := bulge * math.Pi * math.Cos(uFrac*math.Pi) * by
			dOdv := bulge * math.Pi * bx * math.Cos(vFrac*math.Pi)
			tx, ty, tz := (x1 - x0), bny*dOdu, bnz*dOdu
			ux, uy, uz := 0.0, (y1-y0)+bny*dOdv, (z1-z0)+bnz*dOdv
			nx, ny, nz := macdCross3(tx, ty, tz, ux, uy, uz)

			// Standard glTF UV: u in [0,1] left->right, v in [0,1] top->bottom.
			grid[r][c] = m.AddVertex(px, py, pz, nx, ny, nz, uFrac, 1.0-vFrac)
		}
	}

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			a := grid[r][c]
			b := grid[r][c+1]
			cc := grid[r+1][c+1]
			d := grid[r+1][c]
			m.AddTri(a, b, cc)
			m.AddTri(a, cc, d)
		}
	}
}

// addHorizontalScreen emits a gently domed upward-facing (+Y) CRT screen with clean [0,1]^2 UV.
func (m *macdSubmesh) addHorizontalScreen(x0, x1, z0, z1, yBase, bulge float64, cols, rows int) {
	grid := make([][]uint32, rows+1)
	for r := 0; r <= rows; r++ {
		vFrac := float64(r) / float64(rows) // 0 = -Z (top), 1 = +Z (bottom)
		grid[r] = make([]uint32, cols+1)
		for c := 0; c <= cols; c++ {
			uFrac := float64(c) / float64(cols)
			x := x0 + uFrac*(x1-x0)
			z := z0 + vFrac*(z1-z0)
			bx := math.Sin(uFrac * math.Pi)
			bz := math.Sin(vFrac * math.Pi)
			y := yBase + bulge*bx*bz

			dYdx := (bulge * math.Pi * math.Cos(uFrac*math.Pi) * bz) / (x1 - x0)
			dYdz := (bulge * math.Pi * bx * math.Cos(vFrac*math.Pi)) / (z1 - z0)
			nx, ny, nz := macdNormalize3(-dYdx, 1.0, -dYdz)
			grid[r][c] = m.AddVertex(x, y, z, nx, ny, nz, uFrac, vFrac)
		}
	}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			a := grid[r][c]
			b := grid[r+1][c]
			cc := grid[r+1][c+1]
			d := grid[r][c+1]
			m.AddTri(a, b, cc)
			m.AddTri(a, cc, d)
		}
	}
}

// addHorizontalQuad emits an upward-facing (+Y) quad with clean [0,1]^2 UV.
func (m *macdSubmesh) addHorizontalQuad(x0, x1, z0, z1, y float64) {
	m.AddQuadUV(
		x0, y, z1,
		x1, y, z1,
		x1, y, z0,
		x0, y, z0,
		0, 1,
		1, 1,
		1, 0,
		0, 0,
	)
}

// addExtrudedProfileX extrudes a simple 2D polygon in (z, y) along X from x0 to x1.
// Profile vertices must be ordered counter-clockwise in the (Z, Y) plane.
func (m *macdSubmesh) addExtrudedProfileX(profile [][2]float64, x0, x1 float64) {
	n := len(profile)
	if n < 3 {
		return
	}
	if x0 > x1 {
		x0, x1 = x1, x0
	}

	// Compute bounds for planar UV mapping.
	minZ, maxZ := profile[0][0], profile[0][0]
	minY, maxY := profile[0][1], profile[0][1]
	for _, p := range profile[1:] {
		if p[0] < minZ {
			minZ = p[0]
		}
		if p[0] > maxZ {
			maxZ = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	spanZ := math.Max(1e-6, maxZ-minZ)
	spanY := math.Max(1e-6, maxY-minY)

	// Triangulate simple polygon via ear clipping in 2D (z, y).
	tris := macdEarClip2D(profile)

	// +X cap (normal +X): viewing from +X, +Z is left and +Y is up, so CCW in (z,y) becomes CW from +X -> reverse winding.
	rightVerts := make([]uint32, n)
	for i, p := range profile {
		u := (p[0] - minZ) / spanZ
		v := 1.0 - (p[1]-minY)/spanY
		rightVerts[i] = m.AddVertex(x1, p[1], p[0], 1, 0, 0, u, v)
	}
	for i := 0; i < len(tris); i += 3 {
		m.AddTri(rightVerts[tris[i]], rightVerts[tris[i+2]], rightVerts[tris[i+1]])
	}

	// -X cap (normal -X): viewing from -X, +Z is right and +Y is up, so CCW in (z,y) stays CCW.
	leftVerts := make([]uint32, n)
	for i, p := range profile {
		u := (p[0] - minZ) / spanZ
		v := 1.0 - (p[1]-minY)/spanY
		leftVerts[i] = m.AddVertex(x0, p[1], p[0], -1, 0, 0, u, v)
	}
	for i := 0; i < len(tris); i += 3 {
		m.AddTri(leftVerts[tris[i]], leftVerts[tris[i+1]], leftVerts[tris[i+2]])
	}

	// Perimeter quads along the extruded edges.
	for i := 0; i < n; i++ {
		p0 := profile[i]
		p1 := profile[(i+1)%n]
		// For CCW polygon in (z, y), edge (dz, dy) has outward normal (dy, -dz) in (z, y) -> (0, -dz, dy) in (x, y, z).
		// Quad (x0, p0) -> (x1, p0) -> (x1, p1) -> (x0, p1):
		// (B-A) = (+dx, 0, 0), (C-A) = (+dx, dy, dz) -> cross = (0, -dx*dz, dx*dy) -> matches outward normal!
		m.AddQuad(
			x0, p0[1], p0[0],
			x1, p0[1], p0[0],
			x1, p1[1], p1[0],
			x0, p1[1], p1[0],
		)
	}
}

// addBeamZYE adds a thin rectangular trim beam from (z0, y0) to (z1, y1) extruded along X from x0 to x1.
func (m *macdSubmesh) addBeamZYE(z0, y0, z1, y1, x0, x1, halfThick float64) {
	dz := z1 - z0
	dy := y1 - y0
	l := math.Hypot(dz, dy)
	if l < 1e-6 {
		return
	}
	// Perpendicular in (z, y).
	nz := dy / l * halfThick
	ny := -dz / l * halfThick
	prof := [][2]float64{
		{z0 - nz, y0 - ny},
		{z0 + nz, y0 + ny},
		{z1 + nz, y1 + ny},
		{z1 - nz, y1 - ny},
	}
	m.addExtrudedProfileX(prof, x0, x1)
}

func (m *macdSubmesh) AddCylinder(cx, y0, cz, rBot, rTop, height float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	y1 := y0 + height
	slope := (rBot - rTop) / math.Max(1e-6, height)

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Side quad (CCW from outside).
		n0x, n0y, n0z := macdNormalize3(c0, slope, s0)
		n1x, n1y, n1z := macdNormalize3(c1, slope, s1)
		ia := m.AddVertex(cx+rBot*c0, y0, cz+rBot*s0, n0x, n0y, n0z, u0, 1)
		ib := m.AddVertex(cx+rBot*c1, y0, cz+rBot*s1, n1x, n1y, n1z, u1, 1)
		ic := m.AddVertex(cx+rTop*c1, y1, cz+rTop*s1, n1x, n1y, n1z, u1, 0)
		id := m.AddVertex(cx+rTop*c0, y1, cz+rTop*s0, n0x, n0y, n0z, u0, 0)
		// Wait: with (c0, s0) going CCW in X-Z (from +X toward +Z), from outside +Z/+X,
		// a0->a1 goes RIGHT to LEFT! Let's verify: at a=0 (1,0,0), a=pi/2 (0,0,1).
		// (B-A)=(-1,0,1), (C-A)=(-1,1,1) -> cross = (0-1, 0-(-1), -1-0) = (-1, 1, -1) -> INWARD!
		// So side winding must be (ia, ic, ib) and (ia, id, ic).
		m.AddTri(ia, ic, ib)
		m.AddTri(ia, id, ic)

		// Top cap (+Y): center -> (c1, s1) -> (c0, s0).
		tc := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		t1 := m.AddVertex(cx+rTop*c1, y1, cz+rTop*s1, 0, 1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
		t0 := m.AddVertex(cx+rTop*c0, y1, cz+rTop*s0, 0, 1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
		m.AddTri(tc, t1, t0)

		// Bottom cap (-Y): center -> (c0, s0) -> (c1, s1).
		bc := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		b0 := m.AddVertex(cx+rBot*c0, y0, cz+rBot*s0, 0, -1, 0, 0.5+0.5*c0, 0.5+0.5*s0)
		b1 := m.AddVertex(cx+rBot*c1, y0, cz+rBot*s1, 0, -1, 0, 0.5+0.5*c1, 0.5+0.5*s1)
		m.AddTri(bc, b0, b1)
	}
}

func (m *macdSubmesh) AddCylinderX(cx, cy, cz, radius, length float64, segs int) {
	m.AddCylinderBetween(cx-length*0.5, cy, cz, cx+length*0.5, cy, cz, radius, segs)
}

func (m *macdSubmesh) AddCylinderZ(cx, cy, z0, radius, length float64, segs int) {
	m.AddCylinderBetween(cx, cy, z0, cx, cy, z0+length, radius, segs)
}

func (m *macdSubmesh) AddCylinderBetween(ax, ay, az, bx, by, bz, radius float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	// Pick orthonormal basis (vx, vy, vz), (wx, wy, wz) such that v x w = u.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	vx, vy, vz := macdCross3(refX, refY, refZ, ux, uy, uz)
	vx, vy, vz = macdNormalize3(vx, vy, vz)
	wx, wy, wz := macdCross3(ux, uy, uz, vx, vy, vz)

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0x, n0y, n0z := vx*c0+wx*s0, vy*c0+wy*s0, vz*c0+wz*s0
		n1x, n1y, n1z := vx*c1+wx*s1, vy*c1+wy*s1, vz*c1+wz*s1

		p0a := m.AddVertex(ax+radius*n0x, ay+radius*n0y, az+radius*n0z, n0x, n0y, n0z, u0, 1)
		p1a := m.AddVertex(ax+radius*n1x, ay+radius*n1y, az+radius*n1z, n1x, n1y, n1z, u1, 1)
		p1b := m.AddVertex(bx+radius*n1x, by+radius*n1y, bz+radius*n1z, n1x, n1y, n1z, u1, 0)
		p0b := m.AddVertex(bx+radius*n0x, by+radius*n0y, bz+radius*n0z, n0x, n0y, n0z, u0, 0)
		// Since v x w = u, going from a0 to a1 wraps around +u by right-hand rule:
		// (p1a - p0a) is along +tangent, (p0b - p0a) is along +u -> tangent x u = outward normal!
		m.AddTri(p0a, p1a, p1b)
		m.AddTri(p0a, p1b, p0b)

		// End cap at B (+u): center -> p0 -> p1.
		bc := m.AddVertex(bx, by, bz, ux, uy, uz, 0.5, 0.5)
		be0 := m.AddVertex(bx+radius*n0x, by+radius*n0y, bz+radius*n0z, ux, uy, uz, 0.5+0.5*c0, 0.5+0.5*s0)
		be1 := m.AddVertex(bx+radius*n1x, by+radius*n1y, bz+radius*n1z, ux, uy, uz, 0.5+0.5*c1, 0.5+0.5*s1)
		m.AddTri(bc, be0, be1)

		// Start cap at A (-u): center -> p1 -> p0.
		ac := m.AddVertex(ax, ay, az, -ux, -uy, -uz, 0.5, 0.5)
		ae0 := m.AddVertex(ax+radius*n0x, ay+radius*n0y, az+radius*n0z, -ux, -uy, -uz, 0.5+0.5*c0, 0.5+0.5*s0)
		ae1 := m.AddVertex(ax+radius*n1x, ay+radius*n1y, az+radius*n1z, -ux, -uy, -uz, 0.5+0.5*c1, 0.5+0.5*s1)
		m.AddTri(ac, ae1, ae0)
	}
}

func (m *macdSubmesh) AddSphere(cx, cy, cz, radius float64, segs, rings int) {
	if segs < 8 {
		segs = 8
	}
	if rings < 6 {
		rings = 6
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi // 0 = +Y pole, pi = -Y pole
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			grid[r][s] = m.AddVertex(cx+radius*nx, cy+radius*ny, cz+radius*nz, nx, ny, nz, u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r][s+1]
			c := grid[r+1][s+1]
			d := grid[r+1][s]
			if r > 0 {
				m.AddTri(a, b, c)
			}
			if r < rings-1 {
				m.AddTri(a, c, d)
			}
		}
	}
}

// addTorusTiltedX adds a steering-wheel torus in the X-Y plane tilted around X by tiltRad.
func (m *macdSubmesh) addTorusTiltedX(cx, cy, cz, majorR, minorR, tiltRad float64, majSegs, minSegs int) {
	cosT, sinT := math.Cos(tiltRad), math.Sin(tiltRad)
	rotX := func(x, y, z float64) (float64, float64, float64) {
		return x, y*cosT - z*sinT, y*sinT + z*cosT
	}

	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		a := u * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		grid[i] = make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			b := v * 2.0 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)

			lx := (majorR + minorR*cb) * ca
			ly := (majorR + minorR*cb) * sa
			lz := minorR * sb
			lnx := cb * ca
			lny := cb * sa
			lnz := sb

			rx, ry, rz := rotX(lx, ly, lz)
			rnx, rny, rnz := rotX(lnx, lny, lnz)
			grid[i][j] = m.AddVertex(cx+rx, cy+ry, cz+rz, rnx, rny, rnz, u, v)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			m.AddTri(a, b, c)
			m.AddTri(a, c, d)
		}
	}
}

// -----------------------------------------------------------------------------
// 2D Ear-Clipping Triangulator for Simple CCW Polygons
// -----------------------------------------------------------------------------

func macdEarClip2D(pts [][2]float64) []int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	out := make([]int, 0, (n-2)*3)
	for len(idx) > 3 {
		clipped := false
		m := len(idx)
		for i := 0; i < m; i++ {
			prev := idx[(i+m-1)%m]
			curr := idx[i]
			next := idx[(i+1)%m]
			a, b, c := pts[prev], pts[curr], pts[next]
			if macdCross2D(a, b, c) <= 1e-10 {
				continue
			}
			inside := false
			for j := 0; j < m; j++ {
				p := idx[j]
				if p == prev || p == curr || p == next {
					continue
				}
				if macdPointInTri2D(pts[p], a, b, c) {
					inside = true
					break
				}
			}
			if !inside {
				out = append(out, prev, curr, next)
				idx = append(idx[:i], idx[i+1:]...)
				clipped = true
				break
			}
		}
		if !clipped {
			// Fallback fan for degenerate vertices.
			for i := 1; i < len(idx)-1; i++ {
				out = append(out, idx[0], idx[i], idx[i+1])
			}
			return out
		}
	}
	if len(idx) == 3 {
		out = append(out, idx[0], idx[1], idx[2])
	}
	return out
}

func macdCross2D(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func macdPointInTri2D(p, a, b, c [2]float64) bool {
	c1 := macdCross2D(a, b, p)
	c2 := macdCross2D(b, c, p)
	c3 := macdCross2D(c, a, p)
	return c1 >= -1e-10 && c2 >= -1e-10 && c3 >= -1e-10
}

// -----------------------------------------------------------------------------
// Math, RNG, Color & Atomic File Helpers
// -----------------------------------------------------------------------------

func macdCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func macdTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	nx, ny, nz := macdCross3(bx-ax, by-ay, bz-az, cx-ax, cy-ay, cz-az)
	return macdNormalize3(nx, ny, nz)
}

func macdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type macdRNG struct {
	state uint64
}

func macdNewRNG(seed int64) *macdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &macdRNG{state: s}
}

func (r *macdRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *macdRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func macdCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func macdCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{macdCleanZero(v[0]), macdCleanZero(v[1]), macdCleanZero(v[2])}
}

func macdParseHexRGBLinear(raw string) ([3]float64, error) {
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
		macdSRGBToLinear(float64(r) / 255.0),
		macdSRGBToLinear(float64(g) / 255.0),
		macdSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func macdSRGBToLinear(c float64) float64 {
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

func macdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mesharcade-*.tmp")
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
