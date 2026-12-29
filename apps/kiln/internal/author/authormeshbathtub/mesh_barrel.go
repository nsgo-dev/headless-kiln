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
	mbrlDefaultStyle    = "wooden"
	mbrlDefaultHeight   = 0.9
	mbrlDefaultRadius   = 0.3
	mbrlAutoBulge       = -1.0
	mbrlDefaultHoops    = 4
	mbrlDefaultSegments = 20
	mbrlDefaultSeed     = int64(1)

	mbrlMinBulge    = 0.0
	mbrlMaxBulge    = 0.4
	mbrlMinHoops    = 0
	mbrlMaxHoops    = 12
	mbrlMinSegments = 6
	mbrlMaxSegments = 128
)

// MeshBarrelOptions configures BuildMeshBarrel and WriteMeshBarrelGLB.
type MeshBarrelOptions struct {
	Style     string
	Height    float64
	Radius    float64
	Bulge     float64
	Hoops     int
	Segments  int
	OpenTop   bool
	BodyColor string
	HoopColor string
	Seed      int64
}

// DefaultMeshBarrelOptions returns the default procedural barrel prop generator options.
func DefaultMeshBarrelOptions() MeshBarrelOptions {
	return MeshBarrelOptions{
		Style:    mbrlDefaultStyle,
		Height:   mbrlDefaultHeight,
		Radius:   mbrlDefaultRadius,
		Bulge:    mbrlAutoBulge,
		Hoops:    mbrlDefaultHoops,
		Segments: mbrlDefaultSegments,
		OpenTop:  false,
		Seed:     mbrlDefaultSeed,
	}
}

// MeshBarrelReport summarizes a BuildMeshBarrel or WriteMeshBarrelGLB run.
type MeshBarrelReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Height    float64    `json:"height"`
	Radius    float64    `json:"radius"`
	Bulge     float64    `json:"bulge"`
	Hoops     int        `json:"hoops"`
	Segments  int        `json:"segments"`
	OpenTop   bool       `json:"openTop"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbrlNormalizedOpts struct {
	style     string
	height    float64
	radius    float64
	bulge     float64
	hoops     int
	segments  int
	openTop   bool
	bodyColor [3]float64
	hoopColor [3]float64
	seed      int64
}

func mbrlDefaultStyleBulge(style string) float64 {
	switch style {
	case "wooden", "keg":
		return 0.15
	default:
		return 0.0
	}
}

func mbrlDefaultStyleColors(style string) (bodyHex, hoopHex string) {
	switch style {
	case "wooden":
		return "#6E472B", "#3B3F45"
	case "oildrum":
		return "#2F5D7C", "#4A525A"
	case "explosive":
		return "#B82520", "#2B2E33"
	case "keg":
		return "#7A4E2D", "#34383E"
	case "scifi":
		return "#5A6573", "#2D333B"
	default:
		return "#6E472B", "#3B3F45"
	}
}

func mbrlNormalizeOptions(opts MeshBarrelOptions) (mbrlNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mbrlDefaultStyle
	}
	switch style {
	case "wooden", "oildrum", "explosive", "keg", "scifi":
	default:
		return mbrlNormalizedOpts{}, fmt.Errorf("gen mesh barrel: unsupported style %q (want wooden, oildrum, explosive, keg, or scifi)", opts.Style)
	}

	if !mbrlIsFinite(opts.Height) || opts.Height <= 0 {
		return mbrlNormalizedOpts{}, fmt.Errorf("gen mesh barrel: height must be finite and > 0, got %v", opts.Height)
	}
	if !mbrlIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mbrlNormalizedOpts{}, fmt.Errorf("gen mesh barrel: radius must be finite and > 0, got %v", opts.Radius)
	}

	bulge := opts.Bulge
	if !mbrlIsFinite(bulge) {
		return mbrlNormalizedOpts{}, fmt.Errorf("gen mesh barrel: bulge must be finite, got %v", bulge)
	}
	if bulge == mbrlAutoBulge {
		bulge = mbrlDefaultStyleBulge(style)
	} else if bulge < mbrlMinBulge || bulge > mbrlMaxBulge {
		return mbrlNormalizedOpts{}, fmt.Errorf("gen mesh barrel: bulge must be in [%.1f, %.1f], got %v", mbrlMinBulge, mbrlMaxBulge, bulge)
	}

	if opts.Hoops < mbrlMinHoops || opts.Hoops > mbrlMaxHoops {
		return mbrlNormalizedOpts{}, fmt.Errorf("gen mesh barrel: hoops must be in [%d, %d], got %d", mbrlMinHoops, mbrlMaxHoops, opts.Hoops)
	}
	if opts.Segments < mbrlMinSegments || opts.Segments > mbrlMaxSegments {
		return mbrlNormalizedOpts{}, fmt.Errorf("gen mesh barrel: segments must be in [%d, %d], got %d", mbrlMinSegments, mbrlMaxSegments, opts.Segments)
	}

	defBodyHex, defHoopHex := mbrlDefaultStyleColors(style)
	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = defBodyHex
	}
	bodyColor, err := mbrlParseHexRGBLinear(bodyHex)
	if err != nil {
		return mbrlNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	hoopHex := strings.TrimSpace(opts.HoopColor)
	if hoopHex == "" {
		hoopHex = defHoopHex
	}
	hoopColor, err := mbrlParseHexRGBLinear(hoopHex)
	if err != nil {
		return mbrlNormalizedOpts{}, diag.Usagef("-hoop-color: %v", err)
	}

	return mbrlNormalizedOpts{
		style:     style,
		height:    opts.Height,
		radius:    opts.Radius,
		bulge:     bulge,
		hoops:     opts.Hoops,
		segments:  opts.Segments,
		openTop:   opts.OpenTop,
		bodyColor: bodyColor,
		hoopColor: hoopColor,
		seed:      opts.Seed,
	}, nil
}

// BuildMeshBarrel constructs a deterministic procedural barrel/drum/canister scene model.
func BuildMeshBarrel(opts MeshBarrelOptions) (*scenemodel.Built, MeshBarrelReport, error) {
	cfg, err := mbrlNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBarrelReport{}, err
	}

	rng := mbrlNewRNG(cfg.seed)
	var submeshes []*mbrlSubmesh

	switch cfg.style {
	case "wooden":
		submeshes = mbrlBuildWooden(cfg, rng)
	case "oildrum":
		submeshes = mbrlBuildOilDrum(cfg, rng)
	case "explosive":
		submeshes = mbrlBuildExplosive(cfg, rng)
	case "keg":
		submeshes = mbrlBuildKeg(cfg, rng)
	case "scifi":
		submeshes = mbrlBuildSciFi(cfg, rng)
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
		return nil, MeshBarrelReport{}, fmt.Errorf("gen mesh barrel: style %q produced no geometry", cfg.style)
	}

	nodeName := "barrel_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshBarrelReport{}, fmt.Errorf("gen mesh barrel: build scene graph: %w", err)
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

	rep := MeshBarrelReport{
		Style:     cfg.style,
		Height:    cfg.height,
		Radius:    cfg.radius,
		Bulge:     cfg.bulge,
		Hoops:     cfg.hoops,
		Segments:  cfg.segments,
		OpenTop:   cfg.openTop,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: mbrlCleanVec3(bMin),
		BoundsMax: mbrlCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBarrelGLB generates a procedural barrel/drum/canister GLB and writes it atomically to outPath.
func WriteMeshBarrelGLB(outPath string, opts MeshBarrelOptions) (MeshBarrelReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBarrelReport{}, errors.New("gen mesh barrel: output path is required")
	}

	built, rep, err := BuildMeshBarrel(opts)
	if err != nil {
		return MeshBarrelReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBarrelReport{}, fmt.Errorf("gen mesh barrel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBarrelReport{}, fmt.Errorf("gen mesh barrel: mkdir: %w", err)
	}
	if err := mbrlWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBarrelReport{}, fmt.Errorf("gen mesh barrel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style builders ---

func mbrlBuildWooden(cfg mbrlNormalizedOpts, rng *mbrlRNG) []*mbrlSubmesh {
	body := mbrlNewSubmesh(scenemodel.Material{
		Name:      "barrel_wood",
		BaseColor: mbrlVec4Color(cfg.bodyColor),
		Roughness: 0.78,
		Metallic:  0.0,
	})
	hoops := mbrlNewSubmesh(scenemodel.Material{
		Name:      "barrel_iron",
		BaseColor: mbrlVec4Color(cfg.hoopColor),
		Roughness: 0.48,
		Metallic:  0.85,
	})
	accentColor := [3]float64{cfg.bodyColor[0] * 0.72, cfg.bodyColor[1] * 0.72, cfg.bodyColor[2] * 0.72}
	accent := mbrlNewSubmesh(scenemodel.Material{
		Name:      "barrel_bung",
		BaseColor: mbrlVec4Color(accentColor),
		Roughness: 0.72,
		Metallic:  0.0,
	})

	H := cfg.height
	R := cfg.radius
	segs := cfg.segments

	staveOffsets := mbrlMakeStaveOffsets(segs, 0.006*R, rng)
	radiusAt := func(t float64) float64 {
		return R * (1.0 + cfg.bulge*math.Sin(math.Pi*t))
	}

	// Bottom recessed head & chine rim.
	rimThick := math.Min(0.10*R, 0.04)
	recessY := 0.05 * H
	rBot := radiusAt(0)
	rBotInner := math.Max(0.1*R, rBot-rimThick)

	mbrlAddFlatLathe(body, []mbrlProfilePt{
		{r: 0, y: recessY},
		{r: rBotInner, y: recessY},
	}, segs, nil)
	mbrlAddFlatLathe(body, []mbrlProfilePt{
		{r: rBotInner, y: recessY},
		{r: rBotInner, y: 0},
		{r: rBot, y: 0},
	}, segs, nil)

	// Outer curved stave wall.
	const wallSteps = 12
	outerPts := make([]mbrlProfilePt, wallSteps+1)
	for i := 0; i <= wallSteps; i++ {
		t := float64(i) / float64(wallSteps)
		outerPts[i] = mbrlProfilePt{r: radiusAt(t), y: t * H}
	}
	mbrlAddSmoothLathe(body, outerPts, segs, func(ringIdx, segIdx int) float64 {
		if ringIdx == 0 || ringIdx == wallSteps {
			return 0
		}
		return staveOffsets[segIdx%segs]
	})

	// Top rim + closed head or open hollow cavity.
	rTop := radiusAt(1.0)
	rTopInner := math.Max(0.1*R, rTop-rimThick)
	if cfg.openTop {
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: rTop, y: H},
			{r: rTopInner, y: H},
		}, segs, nil)
		// Smooth inner wall down to inner floor.
		innerFloorY := 0.08 * H
		innerPts := make([]mbrlProfilePt, wallSteps+1)
		for i := 0; i <= wallSteps; i++ {
			t := 1.0 - float64(i)/float64(wallSteps)
			y := innerFloorY + t*(H-innerFloorY)
			r := math.Max(0.1*R, radiusAt(y/H)-rimThick)
			innerPts[i] = mbrlProfilePt{r: r, y: y}
		}
		mbrlAddSmoothLathe(body, innerPts, segs, nil)
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: innerPts[len(innerPts)-1].r, y: innerFloorY},
			{r: 0, y: innerFloorY},
		}, segs, nil)
	} else {
		topHeadY := H - recessY
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: rTop, y: H},
			{r: rTopInner, y: H},
			{r: rTopInner, y: topHeadY},
		}, segs, nil)
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: rTopInner, y: topHeadY},
			{r: 0, y: topHeadY},
		}, segs, nil)

		// Top bung plug on recessed head (stays below H).
		bungR := math.Min(0.12*R, 0.04)
		bungH := math.Min(0.6*recessY, 0.025)
		mbrlAddCylinder(accent, [3]float64{0.35 * rTopInner, topHeadY, 0}, [3]float64{0, 1, 0}, bungR, bungH, 10, false, true)
	}

	// Metal hoops with rivets.
	hoopTs := mbrlHoopPositions(cfg.hoops, 0.09, 0.91)
	hoopHalfH := math.Min(0.032*H, 0.035)
	hoopThick := math.Max(0.025*R, 0.008)
	rivetSize := math.Min(hoopHalfH*0.9, hoopThick*1.3)
	for hi, t := range hoopTs {
		y0 := math.Max(0.01*H, t*H-hoopHalfH)
		y1 := math.Min(0.99*H, t*H+hoopHalfH)
		r0 := radiusAt(y0/H) + 0.004*R
		r1 := radiusAt(y1/H) + 0.004*R
		rMid := radiusAt(t) + hoopThick
		mbrlAddFlatLathe(hoops, []mbrlProfilePt{
			{r: r0, y: y0},
			{r: rMid, y: y0 + 0.15*(y1-y0)},
			{r: rMid, y: y1 - 0.15*(y1-y0)},
			{r: r1, y: y1},
		}, segs, nil)

		// Place 4 rivets around each hoop.
		const numRivets = 4
		angleOff := float64(hi%2) * (math.Pi / float64(numRivets))
		for ri := 0; ri < numRivets; ri++ {
			ang := angleOff + float64(ri)*2.0*math.Pi/float64(numRivets)
			rx := (rMid + rivetSize*0.35) * math.Cos(ang)
			rz := (rMid + rivetSize*0.35) * math.Sin(ang)
			mbrlAddBox(hoops, rx, t*H, rz, rivetSize, rivetSize, rivetSize, -ang)
		}
	}

	// Optional side tap spigot when closed.
	if !cfg.openTop {
		tapY := 0.22 * H
		tapBaseR := radiusAt(0.22)
		spoutR := math.Min(0.08*R, 0.024)
		spoutLen := math.Min(0.32*R, 0.10)
		// Mounting collar + horizontal spout along +X.
		mbrlAddCylinder(accent, [3]float64{tapBaseR - 0.01*R, tapY, 0}, [3]float64{1, 0, 0}, spoutR*1.45, 0.04*R, 10, false, true)
		mbrlAddCylinder(accent, [3]float64{tapBaseR, tapY, 0}, [3]float64{1, 0, 0}, spoutR, spoutLen, 10, false, true)
		// Vertical tap valve handle.
		handleX := tapBaseR + spoutLen*0.65
		mbrlAddCylinder(accent, [3]float64{handleX, tapY, 0}, [3]float64{0, 1, 0}, spoutR*0.45, spoutR*2.2, 8, false, true)
		mbrlAddBox(accent, handleX, tapY+spoutR*2.1, 0, spoutR*0.6, spoutR*0.45, spoutR*2.4, 0)
	}

	return []*mbrlSubmesh{body, hoops, accent}
}

func mbrlBuildOilDrum(cfg mbrlNormalizedOpts, rng *mbrlRNG) []*mbrlSubmesh {
	body := mbrlNewSubmesh(scenemodel.Material{
		Name:      "drum_steel",
		BaseColor: mbrlVec4Color(cfg.bodyColor),
		Roughness: 0.42,
		Metallic:  0.65,
	})
	trim := mbrlNewSubmesh(scenemodel.Material{
		Name:      "drum_trim",
		BaseColor: mbrlVec4Color(cfg.hoopColor),
		Roughness: 0.38,
		Metallic:  0.85,
	})

	H := cfg.height
	R := cfg.radius
	segs := cfg.segments

	dentMap := mbrlMakeDentOffsets(segs, 10, 0.007*R, rng)
	radiusAt := func(t float64) float64 {
		return R * (1.0 + cfg.bulge*math.Sin(math.Pi*t))
	}

	chimeH := 0.03 * H
	chimeFlare := 0.035 * R
	rimThick := math.Min(0.08*R, 0.025)
	rBot := radiusAt(0)
	rTop := radiusAt(1)
	rBotInner := math.Max(0.1*R, rBot-rimThick)
	rTopInner := math.Max(0.1*R, rTop-rimThick)

	// Bottom chime rim (trim) and recessed floor (body).
	mbrlAddFlatLathe(trim, []mbrlProfilePt{
		{r: rBotInner, y: chimeH},
		{r: rBotInner, y: 0},
		{r: rBot + chimeFlare, y: 0},
		{r: rBot + chimeFlare, y: chimeH},
		{r: rBot, y: chimeH * 1.25},
	}, segs, nil)
	mbrlAddFlatLathe(body, []mbrlProfilePt{
		{r: 0, y: chimeH},
		{r: rBotInner, y: chimeH},
	}, segs, nil)

	// Main steel wall between bottom and top chimes.
	const wallSteps = 10
	outerPts := make([]mbrlProfilePt, wallSteps+1)
	yStart := chimeH * 1.25
	yEnd := H - chimeH*1.25
	for i := 0; i <= wallSteps; i++ {
		frac := float64(i) / float64(wallSteps)
		y := yStart + frac*(yEnd-yStart)
		outerPts[i] = mbrlProfilePt{r: radiusAt(y / H), y: y}
	}
	mbrlAddSmoothLathe(body, outerPts, segs, func(ringIdx, segIdx int) float64 {
		if ringIdx == 0 || ringIdx == wallSteps {
			return 0
		}
		return dentMap[(ringIdx-1)*segs+(segIdx%segs)]
	})

	// Top chime rim.
	mbrlAddFlatLathe(trim, []mbrlProfilePt{
		{r: rTop, y: yEnd},
		{r: rTop + chimeFlare, y: H - chimeH},
		{r: rTop + chimeFlare, y: H},
		{r: rTopInner, y: H},
	}, segs, nil)

	if cfg.openTop {
		innerFloorY := 0.05 * H
		innerPts := make([]mbrlProfilePt, wallSteps+1)
		for i := 0; i <= wallSteps; i++ {
			t := 1.0 - float64(i)/float64(wallSteps)
			y := innerFloorY + t*(H-innerFloorY)
			r := math.Max(0.1*R, radiusAt(y/H)-rimThick)
			innerPts[i] = mbrlProfilePt{r: r, y: y}
		}
		mbrlAddSmoothLathe(body, innerPts, segs, nil)
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: innerPts[len(innerPts)-1].r, y: innerFloorY},
			{r: 0, y: innerFloorY},
		}, segs, nil)
	} else {
		lidY := H - chimeH
		mbrlAddFlatLathe(trim, []mbrlProfilePt{
			{r: rTopInner, y: H},
			{r: rTopInner, y: lidY},
		}, segs, nil)
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: rTopInner, y: lidY},
			{r: 0, y: lidY},
		}, segs, nil)

		// Dual bung caps on the lid (2-inch primary + 3/4-inch vent, below H).
		capH := math.Min(0.75*chimeH, 0.022)
		bigR := math.Min(0.14*R, 0.042)
		smallR := math.Min(0.08*R, 0.024)
		mbrlAddCylinder(trim, [3]float64{0.48 * rTopInner, lidY, 0.12 * rTopInner}, [3]float64{0, 1, 0}, bigR, capH, 12, false, true)
		mbrlAddCylinder(trim, [3]float64{-0.48 * rTopInner, lidY, -0.12 * rTopInner}, [3]float64{0, 1, 0}, smallR, capH, 10, false, true)
	}

	// Rolling hoops (ribbed steel bands).
	hoopTs := mbrlHoopPositions(cfg.hoops, 0.28, 0.72)
	if cfg.hoops == 2 {
		hoopTs = []float64{0.34, 0.66}
	}
	ribHalfH := math.Min(0.024*H, 0.026)
	ribOut := math.Max(0.048*R, 0.014)
	for _, t := range hoopTs {
		y0 := t*H - ribHalfH
		y1 := t*H + ribHalfH
		rBase := radiusAt(t)
		mbrlAddFlatLathe(trim, []mbrlProfilePt{
			{r: rBase, y: y0},
			{r: rBase + ribOut, y: y0 + 0.3*(y1-y0)},
			{r: rBase + ribOut, y: y1 - 0.3*(y1-y0)},
			{r: rBase, y: y1},
		}, segs, nil)
	}

	return []*mbrlSubmesh{body, trim}
}

func mbrlBuildExplosive(cfg mbrlNormalizedOpts, rng *mbrlRNG) []*mbrlSubmesh {
	body := mbrlNewSubmesh(scenemodel.Material{
		Name:      "explosive_body",
		BaseColor: mbrlVec4Color(cfg.bodyColor),
		Roughness: 0.38,
		Metallic:  0.45,
	})
	rim := mbrlNewSubmesh(scenemodel.Material{
		Name:      "explosive_rim",
		BaseColor: mbrlVec4Color(cfg.hoopColor),
		Roughness: 0.45,
		Metallic:  0.80,
	})
	stripeColor, _ := mbrlParseHexRGBLinear("#E6B81A")
	stripe := mbrlNewSubmesh(scenemodel.Material{
		Name:      "explosive_stripe",
		BaseColor: mbrlVec4Color(stripeColor),
		Roughness: 0.42,
		Metallic:  0.15,
	})

	H := cfg.height
	R := cfg.radius
	segs := cfg.segments

	dentMap := mbrlMakeDentOffsets(segs, 10, 0.005*R, rng)
	radiusAt := func(t float64) float64 {
		return R * (1.0 + cfg.bulge*math.Sin(math.Pi*t))
	}

	flangeH := 0.04 * H
	flangeFlare := 0.055 * R
	rimThick := math.Min(0.09*R, 0.028)
	rBot := radiusAt(0)
	rTop := radiusAt(1)
	rBotInner := math.Max(0.1*R, rBot-rimThick)
	rTopInner := math.Max(0.1*R, rTop-rimThick)

	// Flared bottom rim + floor.
	mbrlAddFlatLathe(rim, []mbrlProfilePt{
		{r: rBotInner, y: flangeH},
		{r: rBotInner, y: 0},
		{r: rBot + flangeFlare, y: 0},
		{r: rBot + flangeFlare, y: flangeH * 0.75},
		{r: rBot, y: flangeH * 1.15},
	}, segs, nil)
	mbrlAddFlatLathe(body, []mbrlProfilePt{
		{r: 0, y: flangeH},
		{r: rBotInner, y: flangeH},
	}, segs, nil)

	// Lower body wall (below warning stripe).
	stripeY0 := 0.42 * H
	stripeY1 := 0.58 * H
	yStart := flangeH * 1.15
	yEnd := H - flangeH*1.15

	const halfSteps = 4
	lowerPts := make([]mbrlProfilePt, halfSteps+1)
	for i := 0; i <= halfSteps; i++ {
		f := float64(i) / float64(halfSteps)
		y := yStart + f*(stripeY0-yStart)
		lowerPts[i] = mbrlProfilePt{r: radiusAt(y / H), y: y}
	}
	mbrlAddSmoothLathe(body, lowerPts, segs, func(ringIdx, segIdx int) float64 {
		if ringIdx == 0 || ringIdx == halfSteps {
			return 0
		}
		return dentMap[ringIdx*segs+(segIdx%segs)]
	})

	// Dedicated warning stripe band submesh (slightly proud to avoid z-fighting).
	stripeOut := 0.006 * R
	rS0 := radiusAt(stripeY0/H) + stripeOut
	rSMid := radiusAt(0.5) + stripeOut
	rS1 := radiusAt(stripeY1/H) + stripeOut
	mbrlAddFlatLathe(stripe, []mbrlProfilePt{
		{r: radiusAt(stripeY0 / H), y: stripeY0},
		{r: rS0, y: stripeY0 + 0.005*H},
		{r: rSMid, y: 0.5 * H},
		{r: rS1, y: stripeY1 - 0.005*H},
		{r: radiusAt(stripeY1 / H), y: stripeY1},
	}, segs, nil)

	// Upper body wall (above warning stripe).
	upperPts := make([]mbrlProfilePt, halfSteps+1)
	for i := 0; i <= halfSteps; i++ {
		f := float64(i) / float64(halfSteps)
		y := stripeY1 + f*(yEnd-stripeY1)
		upperPts[i] = mbrlProfilePt{r: radiusAt(y / H), y: y}
	}
	mbrlAddSmoothLathe(body, upperPts, segs, func(ringIdx, segIdx int) float64 {
		if ringIdx == 0 || ringIdx == halfSteps {
			return 0
		}
		return dentMap[(ringIdx+4)*segs+(segIdx%segs)]
	})

	// Flared top rim.
	mbrlAddFlatLathe(rim, []mbrlProfilePt{
		{r: rTop, y: yEnd},
		{r: rTop + flangeFlare, y: H - flangeH*0.75},
		{r: rTop + flangeFlare, y: H},
		{r: rTopInner, y: H},
	}, segs, nil)

	if cfg.openTop {
		innerFloorY := 0.06 * H
		const inSteps = 8
		innerPts := make([]mbrlProfilePt, inSteps+1)
		for i := 0; i <= inSteps; i++ {
			t := 1.0 - float64(i)/float64(inSteps)
			y := innerFloorY + t*(H-innerFloorY)
			r := math.Max(0.1*R, radiusAt(y/H)-rimThick)
			innerPts[i] = mbrlProfilePt{r: r, y: y}
		}
		mbrlAddSmoothLathe(body, innerPts, segs, nil)
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: innerPts[len(innerPts)-1].r, y: innerFloorY},
			{r: 0, y: innerFloorY},
		}, segs, nil)
	} else {
		lidY := H - flangeH
		mbrlAddFlatLathe(rim, []mbrlProfilePt{
			{r: rTopInner, y: H},
			{r: rTopInner, y: lidY},
		}, segs, nil)
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: rTopInner, y: lidY},
			{r: 0, y: lidY},
		}, segs, nil)

		// Top vent cap and pressure valve assembly (within [lidY, H]).
		ventH := math.Min(0.85*flangeH, 0.032)
		ventR := math.Min(0.18*R, 0.055)
		mbrlAddCylinder(rim, [3]float64{0, lidY, 0}, [3]float64{0, 1, 0}, ventR, ventH*0.65, 12, false, true)
		mbrlAddCylinder(stripe, [3]float64{0, lidY + ventH*0.65, 0}, [3]float64{0, 1, 0}, ventR*0.65, ventH*0.35, 10, false, true)
	}

	// Reinforced steel ribs avoiding the central warning stripe band.
	ribHalfH := math.Min(0.022*H, 0.024)
	ribOut := math.Max(0.045*R, 0.013)
	ribTs := mbrlSplitBandHoopPositions(cfg.hoops, 0.16, 0.36, 0.64, 0.84)
	for _, t := range ribTs {
		y0 := t*H - ribHalfH
		y1 := t*H + ribHalfH
		rBase := radiusAt(t)
		mbrlAddFlatLathe(rim, []mbrlProfilePt{
			{r: rBase, y: y0},
			{r: rBase + ribOut, y: y0 + 0.25*(y1-y0)},
			{r: rBase + ribOut, y: y1 - 0.25*(y1-y0)},
			{r: rBase, y: y1},
		}, segs, nil)
	}

	return []*mbrlSubmesh{body, rim, stripe}
}

func mbrlBuildKeg(cfg mbrlNormalizedOpts, rng *mbrlRNG) []*mbrlSubmesh {
	body := mbrlNewSubmesh(scenemodel.Material{
		Name:      "keg_wood",
		BaseColor: mbrlVec4Color(cfg.bodyColor),
		Roughness: 0.75,
		Metallic:  0.0,
	})
	bands := mbrlNewSubmesh(scenemodel.Material{
		Name:      "keg_iron",
		BaseColor: mbrlVec4Color(cfg.hoopColor),
		Roughness: 0.45,
		Metallic:  0.88,
	})
	tapColor, _ := mbrlParseHexRGBLinear("#B58938")
	tap := mbrlNewSubmesh(scenemodel.Material{
		Name:      "keg_tap",
		BaseColor: mbrlVec4Color(tapColor),
		Roughness: 0.35,
		Metallic:  0.65,
	})

	H := cfg.height
	R := cfg.radius
	segs := cfg.segments

	staveOffsets := mbrlMakeStaveOffsets(segs, 0.007*R, rng)
	// Keg uses a fuller belly curve (sin^0.75) for a stout tavern silhouette.
	radiusAt := func(t float64) float64 {
		s := math.Sin(math.Pi * t)
		if s < 0 {
			s = 0
		}
		return R * (1.0 + cfg.bulge*math.Pow(s, 0.75))
	}

	rimThick := math.Min(0.12*R, 0.045)
	recessY := 0.065 * H
	rBot := radiusAt(0)
	rTop := radiusAt(1)
	rBotInner := math.Max(0.1*R, rBot-rimThick)
	rTopInner := math.Max(0.1*R, rTop-rimThick)

	// Recessed bottom head.
	mbrlAddFlatLathe(body, []mbrlProfilePt{
		{r: 0, y: recessY},
		{r: rBotInner, y: recessY},
	}, segs, nil)
	mbrlAddFlatLathe(body, []mbrlProfilePt{
		{r: rBotInner, y: recessY},
		{r: rBotInner, y: 0},
		{r: rBot, y: 0},
	}, segs, nil)

	// Bulged stave wall.
	const wallSteps = 12
	outerPts := make([]mbrlProfilePt, wallSteps+1)
	for i := 0; i <= wallSteps; i++ {
		t := float64(i) / float64(wallSteps)
		outerPts[i] = mbrlProfilePt{r: radiusAt(t), y: t * H}
	}
	mbrlAddSmoothLathe(body, outerPts, segs, func(ringIdx, segIdx int) float64 {
		if ringIdx == 0 || ringIdx == wallSteps {
			return 0
		}
		return staveOffsets[segIdx%segs]
	})

	// Top head or open cavity.
	if cfg.openTop {
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: rTop, y: H},
			{r: rTopInner, y: H},
		}, segs, nil)
		innerFloorY := 0.09 * H
		innerPts := make([]mbrlProfilePt, wallSteps+1)
		for i := 0; i <= wallSteps; i++ {
			t := 1.0 - float64(i)/float64(wallSteps)
			y := innerFloorY + t*(H-innerFloorY)
			r := math.Max(0.1*R, radiusAt(y/H)-rimThick)
			innerPts[i] = mbrlProfilePt{r: r, y: y}
		}
		mbrlAddSmoothLathe(body, innerPts, segs, nil)
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: innerPts[len(innerPts)-1].r, y: innerFloorY},
			{r: 0, y: innerFloorY},
		}, segs, nil)
	} else {
		topHeadY := H - recessY
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: rTop, y: H},
			{r: rTopInner, y: H},
			{r: rTopInner, y: topHeadY},
		}, segs, nil)
		mbrlAddFlatLathe(body, []mbrlProfilePt{
			{r: rTopInner, y: topHeadY},
			{r: 0, y: topHeadY},
		}, segs, nil)
	}

	// Thick iron bands.
	hoopTs := mbrlHoopPositions(cfg.hoops, 0.11, 0.89)
	bandHalfH := math.Min(0.044*H, 0.045)
	bandThick := math.Max(0.036*R, 0.011)
	for _, t := range hoopTs {
		y0 := math.Max(0.01*H, t*H-bandHalfH)
		y1 := math.Min(0.99*H, t*H+bandHalfH)
		r0 := radiusAt(y0/H) + 0.005*R
		r1 := radiusAt(y1/H) + 0.005*R
		rMid := radiusAt(t) + bandThick
		mbrlAddFlatLathe(bands, []mbrlProfilePt{
			{r: r0, y: y0},
			{r: rMid, y: y0 + 0.12*(y1-y0)},
			{r: rMid, y: y1 - 0.12*(y1-y0)},
			{r: r1, y: y1},
		}, segs, nil)
	}

	// Side wooden/brass tap faucet on the lower front (+X).
	tapY := 0.28 * H
	tapBaseR := radiusAt(0.28)
	spoutR := math.Min(0.10*R, 0.030)
	spoutLen := math.Min(0.42*R, 0.13)
	// Mounting plate collar.
	mbrlAddCylinder(bands, [3]float64{tapBaseR - 0.015*R, tapY, 0}, [3]float64{1, 0, 0}, spoutR*1.6, 0.045*R, 10, false, true)
	// Horizontal tap pipe.
	mbrlAddCylinder(tap, [3]float64{tapBaseR, tapY, 0}, [3]float64{1, 0, 0}, spoutR, spoutLen, 10, false, true)
	// Downward pouring nozzle at the tip.
	tipX := tapBaseR + spoutLen - spoutR*0.6
	nozzleLen := math.Min(spoutR*2.4, tapY-0.02*H)
	if nozzleLen > 0.005 {
		mbrlAddCylinder(tap, [3]float64{tipX, tapY, 0}, [3]float64{0, -1, 0}, spoutR*0.65, nozzleLen, 10, false, true)
	}
	// Top valve stem and crossbar handle.
	stemX := tapBaseR + spoutLen*0.55
	mbrlAddCylinder(tap, [3]float64{stemX, tapY, 0}, [3]float64{0, 1, 0}, spoutR*0.5, spoutR*2.4, 8, false, true)
	mbrlAddBox(tap, stemX, tapY+spoutR*2.35, 0, spoutR*0.65, spoutR*0.5, spoutR*3.0, 0)

	return []*mbrlSubmesh{body, bands, tap}
}

func mbrlBuildSciFi(cfg mbrlNormalizedOpts, rng *mbrlRNG) []*mbrlSubmesh {
	hull := mbrlNewSubmesh(scenemodel.Material{
		Name:      "scifi_hull",
		BaseColor: mbrlVec4Color(cfg.bodyColor),
		Roughness: 0.35,
		Metallic:  0.75,
	})
	armor := mbrlNewSubmesh(scenemodel.Material{
		Name:      "scifi_armor",
		BaseColor: mbrlVec4Color(cfg.hoopColor),
		Roughness: 0.30,
		Metallic:  0.85,
	})
	coreColor, _ := mbrlParseHexRGBLinear("#22D3EE")
	core := mbrlNewSubmesh(scenemodel.Material{
		Name:      "scifi_core",
		BaseColor: mbrlVec4Color(coreColor),
		Roughness: 0.15,
		Metallic:  0.10,
		Emissive:  math3d.Vec3{X: 0.15, Y: 0.85, Z: 1.0},
	})

	H := cfg.height
	R := cfg.radius
	segs := cfg.segments

	radiusAt := func(t float64) float64 {
		return R * (1.0 + cfg.bulge*math.Sin(math.Pi*t))
	}

	chamferH := 0.07 * H
	coreY0 := 0.40 * H
	coreY1 := 0.60 * H
	coreR := radiusAt(0.5) * 0.84
	rBase := radiusAt(0) * 0.88
	rLower := radiusAt(0.1)
	rUpper := radiusAt(0.9)
	rTop := radiusAt(1.0) * 0.88
	rimThick := math.Min(0.11*R, 0.035)

	// Bottom flat docking base & chamfered lower hull.
	mbrlAddFlatLathe(hull, []mbrlProfilePt{
		{r: 0, y: 0},
		{r: rBase, y: 0},
		{r: rLower, y: chamferH},
		{r: radiusAt(coreY0 / H), y: coreY0},
		{r: coreR, y: coreY0 + 0.02*H},
	}, segs, nil)

	// Recessed emissive energy core band.
	mbrlAddFlatLathe(core, []mbrlProfilePt{
		{r: coreR, y: coreY0 + 0.02*H},
		{r: coreR, y: coreY1 - 0.02*H},
	}, segs, nil)

	// Upper chamfered hull.
	mbrlAddFlatLathe(hull, []mbrlProfilePt{
		{r: coreR, y: coreY1 - 0.02*H},
		{r: radiusAt(coreY1 / H), y: coreY1},
		{r: rUpper, y: H - chamferH},
		{r: rTop, y: H},
	}, segs, nil)

	if cfg.openTop {
		rTopInner := math.Max(0.1*R, rTop-rimThick)
		innerFloorY := 0.10 * H
		mbrlAddFlatLathe(hull, []mbrlProfilePt{
			{r: rTop, y: H},
			{r: rTopInner, y: H},
			{r: math.Min(rTopInner, coreR-0.02*R), y: H - chamferH},
			{r: math.Min(rTopInner, coreR-0.02*R), y: innerFloorY},
			{r: 0, y: innerFloorY},
		}, segs, nil)
	} else {
		rCapInner := math.Max(0.1*R, rTop-rimThick)
		capRecessY := H - 0.035*H
		mbrlAddFlatLathe(hull, []mbrlProfilePt{
			{r: rTop, y: H},
			{r: rCapInner, y: H},
			{r: rCapInner, y: capRecessY},
			{r: 0, y: capRecessY},
		}, segs, nil)
		// Central pressure seal core on top cap (stays <= H).
		mbrlAddCylinder(armor, [3]float64{0, capRecessY, 0}, [3]float64{0, 1, 0}, rCapInner*0.35, 0.03*H, 8, false, true)
	}

	// Chamfered armored rings framing the canister above and below the core.
	ringTs := mbrlSplitBandHoopPositions(cfg.hoops, 0.15, 0.35, 0.65, 0.85)
	ringHalfH := math.Min(0.030*H, 0.030)
	ringOut := math.Max(0.065*R, 0.018)
	for _, t := range ringTs {
		y0 := t*H - ringHalfH
		y1 := t*H + ringHalfH
		rB := radiusAt(t)
		mbrlAddFlatLathe(armor, []mbrlProfilePt{
			{r: rB, y: y0},
			{r: rB + ringOut, y: y0 + 0.25*(y1-y0)},
			{r: rB + ringOut, y: y1 - 0.25*(y1-y0)},
			{r: rB, y: y1},
		}, segs, nil)
	}

	// 4 vertical armored stabilizer struts bridging the energy core bay + top/bottom docking clamps.
	clampAngleOffset := rng.Float64() * (math.Pi / 4.0)
	const numClamps = 4
	strutW := math.Max(0.08*R, 0.022)
	strutD := math.Max(0.09*R, 0.025)
	strutH := (coreY1 - coreY0) + 0.08*H
	clampH := 0.065 * H
	clampW := math.Max(0.14*R, 0.038)
	clampD := math.Max(0.12*R, 0.032)

	for i := 0; i < numClamps; i++ {
		ang := clampAngleOffset + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Mid-bay stabilizer strut.
		sr := radiusAt(0.5) + strutD*0.25
		mbrlAddBox(armor, sr*ca, 0.5*H, sr*sa, strutD, strutH, strutW, -ang)

		// Bottom docking clamp (grounded at y = 0).
		br := rLower * 0.96
		mbrlAddBox(armor, br*ca, clampH*0.5, br*sa, clampD, clampH, clampW, -ang)

		// Top docking clamp (flush with y = H).
		tr := rUpper * 0.96
		mbrlAddBox(armor, tr*ca, H-clampH*0.5, tr*sa, clampD, clampH, clampW, -ang)
	}

	return []*mbrlSubmesh{hull, armor, core}
}

// --- Geometry primitives & helpers ---

type mbrlProfilePt struct {
	r float64
	y float64
}

type mbrlSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mbrlNewSubmesh(mat scenemodel.Material) *mbrlSubmesh {
	return &mbrlSubmesh{material: mat}
}

func (s *mbrlSubmesh) AddVertex(pos, norm math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, pos)
	s.normals = append(s.normals, norm)
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mbrlSubmesh) AddTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

// mbrlAddFlatLathe builds a revolved strip with crisp per-segment normals (no smoothing across profile corners).
func mbrlAddFlatLathe(sm *mbrlSubmesh, pts []mbrlProfilePt, segs int, rMod func(ringIdx, segIdx int) float64) {
	if len(pts) < 2 {
		return
	}
	arcLen := make([]float64, len(pts))
	for i := 1; i < len(pts); i++ {
		dr := pts[i].r - pts[i-1].r
		dy := pts[i].y - pts[i-1].y
		arcLen[i] = arcLen[i-1] + math.Hypot(dr, dy)
	}
	totalArc := arcLen[len(pts)-1]
	if totalArc < 1e-9 {
		totalArc = 1
	}

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dr := p1.r - p0.r
		dy := p1.y - p0.y
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-9 {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float32(arcLen[i] / totalArc)
		v1 := float32(arcLen[i+1] / totalArc)

		base := uint32(len(sm.positions))
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)

			r0, r1 := p0.r, p1.r
			if rMod != nil {
				if r0 > 1e-6 {
					r0 += rMod(i, j%segs)
				}
				if r1 > 1e-6 {
					r1 += rMod(i+1, j%segs)
				}
			}

			nx, nny, nz := mbrlNormalize3(nr*ct, ny, nr*st)
			norm := math3d.Vec3{X: float32(nx), Y: float32(nny), Z: float32(nz)}

			sm.AddVertex(
				math3d.Vec3{X: float32(r0 * ct), Y: float32(p0.y), Z: float32(r0 * st)},
				norm,
				math3d.Vec2{X: float32(u), Y: v0},
			)
			sm.AddVertex(
				math3d.Vec3{X: float32(r1 * ct), Y: float32(p1.y), Z: float32(r1 * st)},
				norm,
				math3d.Vec2{X: float32(u), Y: v1},
			)
		}

		for j := 0; j < segs; j++ {
			a0 := base + uint32(j*2)
			a1 := a0 + 1
			b0 := a0 + 2
			b1 := a0 + 3
			if p0.r > 1e-7 {
				sm.AddTri(a0, a1, b0)
			}
			if p1.r > 1e-7 {
				sm.AddTri(b0, a1, b1)
			}
		}
	}
}

// mbrlAddSmoothLathe builds a smoothly shaded revolved surface with averaged profile normals.
func mbrlAddSmoothLathe(sm *mbrlSubmesh, pts []mbrlProfilePt, segs int, rMod func(ringIdx, segIdx int) float64) {
	n := len(pts)
	if n < 2 {
		return
	}
	arcLen := make([]float64, n)
	for i := 1; i < n; i++ {
		arcLen[i] = arcLen[i-1] + math.Hypot(pts[i].r-pts[i-1].r, pts[i].y-pts[i-1].y)
	}
	totalArc := arcLen[n-1]
	if totalArc < 1e-9 {
		totalArc = 1
	}

	// Compute smooth 2D profile normals (nr, ny) at each ring.
	profNR := make([]float64, n)
	profNY := make([]float64, n)
	for i := 0; i < n; i++ {
		var nr, ny float64
		if i > 0 {
			dr := pts[i].r - pts[i-1].r
			dy := pts[i].y - pts[i-1].y
			l := math.Hypot(dr, dy)
			if l > 1e-9 {
				nr += dy / l
				ny += -dr / l
			}
		}
		if i < n-1 {
			dr := pts[i+1].r - pts[i].r
			dy := pts[i+1].y - pts[i].y
			l := math.Hypot(dr, dy)
			if l > 1e-9 {
				nr += dy / l
				ny += -dr / l
			}
		}
		l := math.Hypot(nr, ny)
		if l > 1e-9 {
			profNR[i] = nr / l
			profNY[i] = ny / l
		} else {
			profNR[i] = 1
			profNY[i] = 0
		}
	}

	stride := segs + 1
	base := uint32(len(sm.positions))
	for i := 0; i < n; i++ {
		v := float32(arcLen[i] / totalArc)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			r := pts[i].r
			if rMod != nil && r > 1e-6 {
				r += rMod(i, j%segs)
			}
			nx, ny, nz := mbrlNormalize3(profNR[i]*ct, profNY[i], profNR[i]*st)
			sm.AddVertex(
				math3d.Vec3{X: float32(r * ct), Y: float32(pts[i].y), Z: float32(r * st)},
				math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
				math3d.Vec2{X: float32(u), Y: v},
			)
		}
	}

	for i := 0; i < n-1; i++ {
		row0 := base + uint32(i*stride)
		row1 := base + uint32((i+1)*stride)
		for j := 0; j < segs; j++ {
			v00 := row0 + uint32(j)
			v01 := row0 + uint32(j+1)
			v10 := row1 + uint32(j)
			v11 := row1 + uint32(j+1)
			sm.AddTri(v00, v10, v11)
			sm.AddTri(v00, v11, v01)
		}
	}
}

// mbrlAddCylinder adds a cylinder starting at origin, extending length along axis, with outward unit normals.
func mbrlAddCylinder(sm *mbrlSubmesh, origin, axis [3]float64, radius, length float64, segs int, capStart, capEnd bool) {
	if radius <= 1e-7 || length <= 1e-7 || segs < 3 {
		return
	}
	ax, ay, az := mbrlNormalize3(axis[0], axis[1], axis[2])
	// Build orthonormal basis (u, v, a) with u x v = a.
	var ref [3]float64
	if math.Abs(ay) < 0.9 {
		ref = [3]float64{0, 1, 0}
	} else {
		ref = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mbrlNormalize3(
		ref[1]*az-ref[2]*ay,
		ref[2]*ax-ref[0]*az,
		ref[0]*ay-ref[1]*ax,
	)
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	// Side wall.
	base := uint32(len(sm.positions))
	for j := 0; j <= segs; j++ {
		uCoord := float64(j) / float64(segs)
		theta := uCoord * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		nx := ct*ux + st*vx
		ny := ct*uy + st*vy
		nz := ct*uz + st*vz
		norm := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

		p0 := math3d.Vec3{
			X: float32(origin[0] + radius*nx),
			Y: float32(origin[1] + radius*ny),
			Z: float32(origin[2] + radius*nz),
		}
		p1 := math3d.Vec3{
			X: float32(origin[0] + length*ax + radius*nx),
			Y: float32(origin[1] + length*ay + radius*ny),
			Z: float32(origin[2] + length*az + radius*nz),
		}
		sm.AddVertex(p0, norm, math3d.Vec2{X: float32(uCoord), Y: 0})
		sm.AddVertex(p1, norm, math3d.Vec2{X: float32(uCoord), Y: 1})
	}
	for j := 0; j < segs; j++ {
		v00 := base + uint32(j*2)
		v10 := v00 + 1
		v01 := v00 + 2
		v11 := v00 + 3
		sm.AddTri(v00, v01, v11)
		sm.AddTri(v00, v11, v10)
	}

	if capStart {
		nStart := math3d.Vec3{X: float32(-ax), Y: float32(-ay), Z: float32(-az)}
		cIdx := sm.AddVertex(
			math3d.Vec3{X: float32(origin[0]), Y: float32(origin[1]), Z: float32(origin[2])},
			nStart,
			math3d.Vec2{X: 0.5, Y: 0.5},
		)
		ringBase := uint32(len(sm.positions))
		for j := 0; j <= segs; j++ {
			theta := float64(j) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := ct*ux + st*vx
			ny := ct*uy + st*vy
			nz := ct*uz + st*vz
			sm.AddVertex(
				math3d.Vec3{
					X: float32(origin[0] + radius*nx),
					Y: float32(origin[1] + radius*ny),
					Z: float32(origin[2] + radius*nz),
				},
				nStart,
				math3d.Vec2{X: float32(0.5 + 0.5*ct), Y: float32(0.5 + 0.5*st)},
			)
		}
		for j := 0; j < segs; j++ {
			sm.AddTri(cIdx, ringBase+uint32(j+1), ringBase+uint32(j))
		}
	}

	if capEnd {
		nEnd := math3d.Vec3{X: float32(ax), Y: float32(ay), Z: float32(az)}
		ex := origin[0] + length*ax
		ey := origin[1] + length*ay
		ez := origin[2] + length*az
		cIdx := sm.AddVertex(
			math3d.Vec3{X: float32(ex), Y: float32(ey), Z: float32(ez)},
			nEnd,
			math3d.Vec2{X: 0.5, Y: 0.5},
		)
		ringBase := uint32(len(sm.positions))
		for j := 0; j <= segs; j++ {
			theta := float64(j) / float64(segs) * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx := ct*ux + st*vx
			ny := ct*uy + st*vy
			nz := ct*uz + st*vz
			sm.AddVertex(
				math3d.Vec3{
					X: float32(ex + radius*nx),
					Y: float32(ey + radius*ny),
					Z: float32(ez + radius*nz),
				},
				nEnd,
				math3d.Vec2{X: float32(0.5 + 0.5*ct), Y: float32(0.5 + 0.5*st)},
			)
		}
		for j := 0; j < segs; j++ {
			sm.AddTri(cIdx, ringBase+uint32(j), ringBase+uint32(j+1))
		}
	}
}

// mbrlAddBox adds an axis-aligned box of dimensions (sx, sy, sz) centered at (cx, cy, cz) rotated around Y by yaw.
func mbrlAddBox(sm *mbrlSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cyaw, syaw := math.Cos(yaw), math.Sin(yaw)

	rot := func(x, y, z float64) math3d.Vec3 {
		rx := x*cyaw + z*syaw
		rz := -x*syaw + z*cyaw
		return math3d.Vec3{X: float32(rx), Y: float32(y), Z: float32(rz)}
	}
	xfm := func(x, y, z float64) math3d.Vec3 {
		r := rot(x, y, z)
		return math3d.Vec3{X: r.X + float32(cx), Y: r.Y + float32(cy), Z: r.Z + float32(cz)}
	}

	type faceSpec struct {
		n [3]float64
		v [4][3]float64
	}
	faces := []faceSpec{
		{n: [3]float64{1, 0, 0}, v: [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{n: [3]float64{-1, 0, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, 1, 0}, v: [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{n: [3]float64{0, -1, 0}, v: [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		{n: [3]float64{0, 0, 1}, v: [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: [3]float64{0, 0, -1}, v: [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		norm := rot(f.n[0], f.n[1], f.n[2])
		base := uint32(len(sm.positions))
		for i := 0; i < 4; i++ {
			sm.AddVertex(xfm(f.v[i][0], f.v[i][1], f.v[i][2]), norm, uvs[i])
		}
		sm.AddTri(base, base+1, base+2)
		sm.AddTri(base, base+2, base+3)
	}
}

func mbrlHoopPositions(count int, tMin, tMax float64) []float64 {
	if count <= 0 {
		return nil
	}
	if count == 1 {
		return []float64{(tMin + tMax) * 0.5}
	}
	if count == 4 && tMin <= 0.12 && tMax >= 0.88 {
		return []float64{tMin, tMin + 0.19*(tMax-tMin), tMax - 0.19*(tMax-tMin), tMax}
	}
	out := make([]float64, count)
	for i := 0; i < count; i++ {
		out[i] = tMin + (tMax-tMin)*float64(i)/float64(count-1)
	}
	return out
}

func mbrlSplitBandHoopPositions(count int, lowMin, lowMax, highMin, highMax float64) []float64 {
	if count <= 0 {
		return nil
	}
	lowN := count / 2
	highN := count - lowN
	var out []float64
	if lowN > 0 {
		out = append(out, mbrlHoopPositions(lowN, lowMin, lowMax)...)
	}
	if highN > 0 {
		out = append(out, mbrlHoopPositions(highN, highMin, highMax)...)
	}
	return out
}

func mbrlMakeStaveOffsets(segs int, amp float64, rng *mbrlRNG) []float64 {
	out := make([]float64, segs)
	for i := 0; i < segs; i++ {
		out[i] = (rng.Float64()*2.0 - 1.0) * amp
	}
	return out
}

func mbrlMakeDentOffsets(segs, rings int, amp float64, rng *mbrlRNG) []float64 {
	out := make([]float64, segs*rings)
	for i := range out {
		out[i] = (rng.Float64()*2.0 - 1.0) * amp
	}
	return out
}

// --- PRNG, color, math, and atomic I/O helpers ---

type mbrlRNG struct {
	state uint64
}

func mbrlNewRNG(seed int64) *mbrlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbrlRNG{state: s}
}

func (r *mbrlRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbrlRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mbrlNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mbrlVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mbrlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbrlCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbrlCleanZero(v[0]), mbrlCleanZero(v[1]), mbrlCleanZero(v[2])}
}

func mbrlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbrlParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mbrlSRGBToLinear(float64(r) / 255.0),
		mbrlSRGBToLinear(float64(g) / 255.0),
		mbrlSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbrlSRGBToLinear(c float64) float64 {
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

func mbrlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbarrel-*.tmp")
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
