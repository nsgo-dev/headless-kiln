package authorcrowd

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
	marcDefaultStyle    = "roman"
	marcDefaultSpan     = 3.0
	marcDefaultHeight   = 4.0
	marcDefaultDepth    = 0.8
	marcDefaultSegments = 12
	marcDefaultSeed     = int64(1)

	marcMinSegments = 4
	marcMaxSegments = 48
)

// MeshArchOptions configures BuildMeshArch and WriteMeshArchGLB.
type MeshArchOptions struct {
	Style     string
	Span      float64
	Height    float64
	Depth     float64
	Segments  int
	Color     string
	TrimColor string
	Seed      int64
}

// DefaultMeshArchOptions returns the default procedural archway generator options.
func DefaultMeshArchOptions() MeshArchOptions {
	return MeshArchOptions{
		Style:    marcDefaultStyle,
		Span:     marcDefaultSpan,
		Height:   marcDefaultHeight,
		Depth:    marcDefaultDepth,
		Segments: marcDefaultSegments,
		Seed:     marcDefaultSeed,
	}
}

// MeshArchReport summarizes a BuildMeshArch or WriteMeshArchGLB run.
type MeshArchReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Span      float64    `json:"span"`
	Height    float64    `json:"height"`
	Depth     float64    `json:"depth"`
	Segments  int        `json:"segments"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type marcNormalizedOpts struct {
	style     string
	span      float64
	height    float64
	depth     float64
	segments  int
	bodyRGB   [3]float64
	trimRGB   [3]float64
	bodyRough float32
	bodyMetal float32
	trimRough float32
	trimMetal float32
	trimGlow  bool
	seed      int64
}

func marcStyleDefaults(style string) (bodyHex, trimHex string, bodyRough, bodyMetal, trimRough, trimMetal float32, trimGlow bool) {
	switch style {
	case "gothic":
		return "#8a8d91", "#595d64", 0.86, 0.0, 0.75, 0.0, false
	case "torii":
		return "#c83223", "#2b2d30", 0.42, 0.05, 0.78, 0.0, false
	case "ruin":
		return "#7e7c72", "#9e998a", 0.92, 0.0, 0.88, 0.0, false
	case "scifi":
		return "#3a414c", "#24e0ff", 0.38, 0.72, 0.20, 0.10, true
	default: // roman
		return "#c7b99e", "#dfd3bc", 0.85, 0.0, 0.78, 0.0, false
	}
}

func marcNormalizeOptions(opts MeshArchOptions) (marcNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = marcDefaultStyle
	}
	switch style {
	case "roman", "gothic", "torii", "ruin", "scifi":
	default:
		return marcNormalizedOpts{}, fmt.Errorf("gen mesh arch: style must be roman, gothic, torii, ruin, or scifi, got %q", opts.Style)
	}

	if !marcIsFinite(opts.Span) || opts.Span <= 0 {
		return marcNormalizedOpts{}, fmt.Errorf("gen mesh arch: span must be finite and > 0, got %v", opts.Span)
	}
	if !marcIsFinite(opts.Height) || opts.Height <= 0 {
		return marcNormalizedOpts{}, fmt.Errorf("gen mesh arch: height must be finite and > 0, got %v", opts.Height)
	}
	if !marcIsFinite(opts.Depth) || opts.Depth <= 0 {
		return marcNormalizedOpts{}, fmt.Errorf("gen mesh arch: depth must be finite and > 0, got %v", opts.Depth)
	}
	if opts.Segments < marcMinSegments || opts.Segments > marcMaxSegments {
		return marcNormalizedOpts{}, fmt.Errorf("gen mesh arch: segments must be in [%d, %d], got %d", marcMinSegments, marcMaxSegments, opts.Segments)
	}

	defBody, defTrim, bodyRough, bodyMetal, trimRough, trimMetal, trimGlow := marcStyleDefaults(style)

	bodyHex := strings.TrimSpace(opts.Color)
	if bodyHex == "" {
		bodyHex = defBody
	}
	bodyRGB, err := marcParseHexRGBLinear(bodyHex)
	if err != nil {
		return marcNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = defTrim
	}
	trimRGB, err := marcParseHexRGBLinear(trimHex)
	if err != nil {
		return marcNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	return marcNormalizedOpts{
		style:     style,
		span:      opts.Span,
		height:    opts.Height,
		depth:     opts.Depth,
		segments:  opts.Segments,
		bodyRGB:   bodyRGB,
		trimRGB:   trimRGB,
		bodyRough: bodyRough,
		bodyMetal: bodyMetal,
		trimRough: trimRough,
		trimMetal: trimMetal,
		trimGlow:  trimGlow,
		seed:      opts.Seed,
	}, nil
}

// BuildMeshArch constructs a deterministic freestanding archway scene model
// grounded at Y = 0 with two submeshes (arch_body and arch_trim).
func BuildMeshArch(opts MeshArchOptions) (*scenemodel.Built, MeshArchReport, error) {
	cfg, err := marcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshArchReport{}, err
	}

	var body, trim marcMeshBuf

	switch cfg.style {
	case "roman":
		marcBuildRoman(cfg, &body, &trim)
	case "gothic":
		marcBuildGothic(cfg, &body, &trim)
	case "torii":
		marcBuildTorii(cfg, &body, &trim)
	case "ruin":
		marcBuildRuin(cfg, &body, &trim)
	case "scifi":
		marcBuildSciFi(cfg, &body, &trim)
	}

	// Ensure exact grounding at Y = 0 in case of floating-point drift.
	minY := math.Inf(1)
	for _, p := range body.positions {
		if float64(p.Y) < minY {
			minY = float64(p.Y)
		}
	}
	for _, p := range trim.positions {
		if float64(p.Y) < minY {
			minY = float64(p.Y)
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 0 {
		shift := float32(-minY)
		for i := range body.positions {
			body.positions[i].Y += shift
			if math.Abs(float64(body.positions[i].Y)) < 1e-6 {
				body.positions[i].Y = 0
			}
		}
		for i := range trim.positions {
			trim.positions[i].Y += shift
			if math.Abs(float64(trim.positions[i].Y)) < 1e-6 {
				trim.positions[i].Y = 0
			}
		}
	}

	bodyMat := scenemodel.Material{
		Name: "arch_body",
		BaseColor: math3d.Vec4{
			X: float32(cfg.bodyRGB[0]),
			Y: float32(cfg.bodyRGB[1]),
			Z: float32(cfg.bodyRGB[2]),
			W: 1.0,
		},
		Roughness: cfg.bodyRough,
		Metallic:  cfg.bodyMetal,
	}
	trimMat := scenemodel.Material{
		Name: "arch_trim",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trimRGB[0]),
			Y: float32(cfg.trimRGB[1]),
			Z: float32(cfg.trimRGB[2]),
			W: 1.0,
		},
		Roughness: cfg.trimRough,
		Metallic:  cfg.trimMetal,
	}
	if cfg.trimGlow {
		trimMat.Emissive = math3d.Vec3{
			X: float32(cfg.trimRGB[0]),
			Y: float32(cfg.trimRGB[1]),
			Z: float32(cfg.trimRGB[2]),
		}
	}

	parts := []scenemodel.Part{
		{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: body.positions,
				Normals:   body.normals,
				UVs:       body.uvs,
				Indices:   body.indices,
			}),
			MeshID:     0,
			MaterialID: 0,
			Material:   bodyMat,
		},
		{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: trim.positions,
				Normals:   trim.normals,
				UVs:       trim.uvs,
				Indices:   trim.indices,
			}),
			MeshID:     1,
			MaterialID: 1,
			Material:   trimMat,
		},
	}

	bMin, bMax, aabb := marcComputeBoundsMulti(body.positions, trim.positions)

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("arch")
	node.SetLocalBounds(aabb)
	if err := root.AddChild(node); err != nil {
		return nil, MeshArchReport{}, fmt.Errorf("gen mesh arch: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"arch": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "arch",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshArchReport{
		Style:     cfg.style,
		Span:      cfg.span,
		Height:    cfg.height,
		Depth:     cfg.depth,
		Segments:  cfg.segments,
		Vertices:  len(body.positions) + len(trim.positions),
		Triangles: (len(body.indices) + len(trim.indices)) / 3,
		Submeshes: len(parts),
		BoundsMin: marcCleanVec3(bMin),
		BoundsMax: marcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshArchGLB generates a freestanding archway mesh and writes it atomically to outPath.
func WriteMeshArchGLB(outPath string, opts MeshArchOptions) (MeshArchReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshArchReport{}, errors.New("gen mesh arch: output path is required")
	}

	built, rep, err := BuildMeshArch(opts)
	if err != nil {
		return MeshArchReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshArchReport{}, fmt.Errorf("gen mesh arch: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshArchReport{}, fmt.Errorf("gen mesh arch: mkdir: %w", err)
	}
	if err := marcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshArchReport{}, fmt.Errorf("gen mesh arch: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style builders ---

func marcBuildRoman(cfg marcNormalizedOpts, body, trim *marcMeshBuf) {
	halfSpan := cfg.span * 0.5
	H := cfg.height
	D := cfg.depth

	pierW := math.Max(cfg.span*0.22, 0.24)
	ringT := pierW * 0.88
	rInX := halfSpan
	rOutX := halfSpan + ringT

	// Compute vertical arch radii so the keystone crown reaches H cleanly.
	keyExtra := ringT * 0.16
	rOutY := rOutX
	rInY := rInX
	springY := H - rOutY - keyExtra
	if springY < H*0.30 {
		springY = H * 0.30
		availY := H - springY - keyExtra
		if availY < 0.15*H {
			availY = 0.15 * H
			keyExtra = H - springY - availY
		}
		scaleY := availY / rOutX
		rOutY = availY
		rInY = rInX * scaleY
	}

	plinthH := springY * 0.16
	impostH := springY * 0.11
	pierH := springY - plinthH - impostH

	// Left and right plinths, piers, and impost capitals.
	for _, sign := range []float64{-1, 1} {
		cx := sign * (halfSpan + pierW*0.5)
		// Stepped plinth base (trim).
		trim.AddBox(cx, 0, 0, pierW*1.26, plinthH*0.62, D*1.24)
		trim.AddBox(cx, plinthH*0.62, 0, pierW*1.12, plinthH*0.38, D*1.12)
		// Pier shaft (body).
		body.AddBox(cx, plinthH, 0, pierW, pierH, D)
		// Impost capital (trim).
		trim.AddBox(cx, springY-impostH, 0, pierW*1.12, impostH*0.42, D*1.12)
		trim.AddBox(cx, springY-impostH*0.58, 0, pierW*1.24, impostH*0.58, D*1.22)
	}

	// Semicircular voussoir ring (body).
	segs := cfg.segments
	zHalf := D * 0.48
	for i := 0; i < segs; i++ {
		t0 := math.Pi * float64(i) / float64(segs)
		t1 := math.Pi * float64(i+1) / float64(segs)

		p0 := [2]float64{rInX * math.Cos(t0), springY + rInY*math.Sin(t0)}
		p1 := [2]float64{rOutX * math.Cos(t0), springY + rOutY*math.Sin(t0)}
		p2 := [2]float64{rOutX * math.Cos(t1), springY + rOutY*math.Sin(t1)}
		p3 := [2]float64{rInX * math.Cos(t1), springY + rInY*math.Sin(t1)}

		body.addExtrudedQuad2D([4][2]float64{p0, p1, p2, p3}, -zHalf, zHalf)
	}

	// Raised trapezoidal keystone at crown (trim).
	keyHalfAng := math.Min(math.Pi/float64(segs)*0.65, 0.22)
	kt0 := math.Pi*0.5 - keyHalfAng
	kt1 := math.Pi*0.5 + keyHalfAng
	kInX := rInX - ringT*0.05
	kInY := rInY - ringT*0.05
	kOutX := rOutX + keyExtra
	kOutY := rOutY + keyExtra
	kp0 := [2]float64{kInX * math.Cos(kt0), springY + kInY*math.Sin(kt0)}
	kp1 := [2]float64{kOutX * math.Cos(kt0), springY + kOutY*math.Sin(kt0)}
	kp2 := [2]float64{kOutX * math.Cos(kt1), springY + kOutY*math.Sin(kt1)}
	kp3 := [2]float64{kInX * math.Cos(kt1), springY + kInY*math.Sin(kt1)}
	trim.addExtrudedQuad2D([4][2]float64{kp0, kp1, kp2, kp3}, -D*0.57, D*0.57)
}

func marcBuildGothic(cfg marcNormalizedOpts, body, trim *marcMeshBuf) {
	halfSpan := cfg.span * 0.5
	H := cfg.height
	D := cfg.depth

	pierW := math.Max(cfg.span*0.20, 0.22)
	ringT := pierW * 0.85
	springY := H * 0.48
	finialH := math.Min(H*0.06, ringT*0.55)
	outerTopY := H - finialH
	innerTopY := outerTopY - ringT*0.95
	if innerTopY <= springY+0.15*H {
		springY = H * 0.34
		innerTopY = outerTopY - ringT*0.75
	}
	innerRise := innerTopY - springY
	outerRise := outerTopY - springY

	// Stepped buttress piers.
	plinthH := springY * 0.16
	buttressH := springY * 0.56
	buttressW := pierW * 0.48
	impostH := springY * 0.09

	for _, sign := range []float64{-1, 1} {
		cx := sign * (halfSpan + pierW*0.5)
		bx := sign * (halfSpan + pierW + buttressW*0.5)
		// Base plinths (trim).
		trim.AddBox(cx, 0, 0, pierW*1.18, plinthH, D*1.18)
		trim.AddBox(bx, 0, 0, buttressW*1.16, plinthH*0.9, D*0.92)
		// Main pier (body).
		body.AddBox(cx, plinthH, 0, pierW, springY-plinthH-impostH, D)
		// Exterior stepped buttress (body) + sloped cap (trim).
		body.AddBox(bx, plinthH*0.9, 0, buttressW, buttressH-plinthH*0.9, D*0.78)
		capPts := [4][2]float64{
			{sign * (halfSpan + pierW), buttressH},
			{sign * (halfSpan + pierW + buttressW*1.08), buttressH},
			{sign * (halfSpan + pierW + buttressW*1.08), buttressH + impostH*0.45},
			{sign * (halfSpan + pierW), buttressH + impostH*1.15},
		}
		trim.addExtrudedQuad2D(capPts, -D*0.43, D*0.43)
		// Impost molding (trim).
		trim.AddBox(cx, springY-impostH, 0, pierW*1.20, impostH, D*1.16)
	}

	// Pointed ogive arch: circular arcs on left and right meeting at a sharp apex.
	halfSegs := cfg.segments / 2
	if halfSegs < 2 {
		halfSegs = 2
	}

	// Compute circular arc center (cx, springY) passing through (R, springY) and (0, springY + rise).
	arcPoint := func(rBase, rise, t float64) (float64, float64) {
		cx := (rBase*rBase - rise*rise) / (2.0 * rBase)
		radius := rBase - cx
		maxAng := math.Atan2(rise, -cx)
		ang := t * maxAng
		x := cx + radius*math.Cos(ang)
		y := springY + radius*math.Sin(ang)
		if x < 0 {
			x = 0
		}
		return x, y
	}

	rIn := halfSpan
	rOut := halfSpan + ringT
	ribT := ringT * 0.24
	rRib := math.Max(rIn-ribT*0.35, rIn*0.85)
	ribRise := innerRise - ribT*0.25

	for _, sign := range []float64{1, -1} {
		for i := 0; i < halfSegs; i++ {
			t0 := float64(i) / float64(halfSegs)
			t1 := float64(i+1) / float64(halfSegs)

			ix0, iy0 := arcPoint(rIn, innerRise, t0)
			ix1, iy1 := arcPoint(rIn, innerRise, t1)
			ox0, oy0 := arcPoint(rOut, outerRise, t0)
			ox1, oy1 := arcPoint(rOut, outerRise, t1)

			// Main pointed stone arch body.
			body.addExtrudedQuad2D([4][2]float64{
				{sign * ix0, iy0},
				{sign * ox0, oy0},
				{sign * ox1, oy1},
				{sign * ix1, iy1},
			}, -D*0.48, D*0.48)

			// Inner Gothic rib molding (trim).
			rx0, ry0 := arcPoint(rRib, ribRise, t0)
			rx1, ry1 := arcPoint(rRib, ribRise, t1)
			trim.addExtrudedQuad2D([4][2]float64{
				{sign * rx0, ry0},
				{sign * ix0, iy0},
				{sign * ix1, iy1},
				{sign * rx1, ry1},
			}, -D*0.54, D*0.54)
		}
	}

	// Pointed apex finial (trim) reaching Y = H.
	trim.AddBox(0, outerTopY-finialH*0.2, 0, ringT*0.42, finialH*1.2, D*0.72)
}

func marcBuildTorii(cfg marcNormalizedOpts, body, trim *marcMeshBuf) {
	halfSpan := cfg.span * 0.5
	H := cfg.height
	D := cfg.depth

	pillarR := math.Min(cfg.span*0.095, D*0.36)
	pillarR = math.Max(pillarR, 0.08)
	radialSegs := cfg.segments
	if radialSegs < 8 {
		radialSegs = 8
	}
	if radialSegs > 24 {
		radialSegs = 24
	}

	pedH := H * 0.14
	cant := cfg.span * 0.035
	pillarTopY := H * 0.85

	// Twin stone pedestals (trim) and inward-canted cylindrical vermilion pillars (body).
	for _, sign := range []float64{-1, 1} {
		botX := sign * (halfSpan + pillarR)
		topX := sign * (halfSpan + pillarR - cant)
		// Dark granite pedestal grounded at Y = 0.
		trim.addCantedCylinder(botX, 0, 0, botX, pedH, 0, pillarR*1.42, pillarR*1.16, radialSegs)
		// Vermilion tapered pillar.
		body.addCantedCylinder(botX, pedH*0.85, 0, topX, pillarTopY, 0, pillarR, pillarR*0.90, radialSegs)
		// Dark neck collar (daiwa) at top of pillar.
		trim.addCantedCylinder(topX, pillarTopY-H*0.03, 0, topX, pillarTopY+H*0.015, 0, pillarR*1.04, pillarR*1.08, radialSegs)
	}

	// Lower tie beam (nuki, body).
	nukiY := H * 0.67
	nukiH := H * 0.065
	nukiW := cfg.span + pillarR*2 + cfg.span*0.36
	body.AddBox(0, nukiY, 0, nukiW, nukiH, pillarR*1.10)

	// Wedge blocks (kusabi, trim) where nuki meets pillars.
	for _, sign := range []float64{-1, 1} {
		t := (nukiY - pedH*0.85) / (pillarTopY - pedH*0.85)
		px := sign * (halfSpan + pillarR - cant*t)
		trim.AddBox(px, nukiY-nukiH*0.18, 0, pillarR*2.45, nukiH*1.36, pillarR*1.35)
	}

	// Central strut / name tablet (gakuzuka, trim) between nuki and shimaki.
	shimakiBaseY := pillarTopY
	strutH := shimakiBaseY - (nukiY + nukiH)
	if strutH > 0.02 {
		trim.AddBox(0, nukiY+nukiH, 0, pillarR*1.45, strutH, pillarR*0.95)
	}

	// Curved upturned top lintels: vermilion shimaki (body) + dark kasagi roof cap (trim).
	lintelHalfW := halfSpan + pillarR + cfg.span*0.30
	shimakiH := H * 0.055
	kasagiH := H * 0.055
	curveRise := H - (shimakiBaseY + shimakiH + kasagiH)
	if curveRise < H*0.02 {
		curveRise = H * 0.02
	}

	segs := cfg.segments
	for i := 0; i < segs; i++ {
		u0 := -1.0 + 2.0*float64(i)/float64(segs)
		u1 := -1.0 + 2.0*float64(i+1)/float64(segs)
		x0 := u0 * lintelHalfW
		x1 := u1 * lintelHalfW
		// Smooth upturned curve at ends.
		c0 := curveRise * math.Pow(math.Abs(u0), 3.0)
		c1 := curveRise * math.Pow(math.Abs(u1), 3.0)

		y0Bot := shimakiBaseY + c0
		y1Bot := shimakiBaseY + c1
		y0Mid := y0Bot + shimakiH
		y1Mid := y1Bot + shimakiH
		y0Top := y0Mid + kasagiH
		y1Top := y1Mid + kasagiH

		// Vermilion shimaki lower beam.
		body.addExtrudedQuad2D([4][2]float64{
			{x0, y0Bot},
			{x1, y1Bot},
			{x1, y1Mid},
			{x0, y0Mid},
		}, -D*0.38, D*0.38)

		// Dark kasagi upturned roof cap (wider in depth).
		trim.addExtrudedQuad2D([4][2]float64{
			{x0, y0Mid},
			{x1, y1Mid},
			{x1, y1Top},
			{x0, y0Top},
		}, -D*0.50, D*0.50)
	}
}

func marcBuildRuin(cfg marcNormalizedOpts, body, trim *marcMeshBuf) {
	rng := marcNewRNG(cfg.seed)

	halfSpan := cfg.span * 0.5
	H := cfg.height
	D := cfg.depth

	pierW := math.Max(cfg.span*0.23, 0.25)
	ringT := pierW * 0.86
	rInX := halfSpan
	rOutX := halfSpan + ringT

	rOutY := rOutX
	rInY := rInX
	springY := H - rOutY
	if springY < H*0.32 {
		springY = H * 0.32
		availY := H - springY
		scaleY := availY / rOutX
		rOutY = availY
		rInY = rInX * scaleY
	}

	plinthH := springY * 0.16
	impostH := springY * 0.10

	// Grounded weathered piers built from stacked stone courses.
	courses := 4
	pierH := springY - plinthH - impostH
	courseH := pierH / float64(courses)

	for _, sign := range []float64{-1, 1} {
		cx := sign * (halfSpan + pierW*0.5)
		// Plinth base (trim), grounded at Y = 0.
		pW := pierW * (1.18 + rng.Float64()*0.10)
		pD := D * (1.14 + rng.Float64()*0.10)
		trim.AddBox(cx, 0, 0, pW, plinthH, pD)

		for c := 0; c < courses; c++ {
			y0 := plinthH + float64(c)*courseH
			jx := (rng.Float64() - 0.5) * pierW * 0.08
			jz := (rng.Float64() - 0.5) * D * 0.08
			w := pierW * (0.92 + rng.Float64()*0.12)
			d := D * (0.92 + rng.Float64()*0.12)
			body.AddBox(cx+jx, y0, jz, w, courseH*0.97, d)
		}

		// Chipped impost block (trim).
		trim.AddBox(cx+(rng.Float64()-0.5)*0.04, springY-impostH, 0, pierW*1.14, impostH*0.95, D*1.12)
	}

	// Deterministic crumbling upper arch ring: carve a contiguous weathered gap
	// near the upper crown while preserving stub segments on each side.
	segs := cfg.segments
	gapCount := segs / 3
	if gapCount < 1 {
		gapCount = 1
	}
	// Choose a gap start in the upper half so both piers carry partial arch stubs.
	minStart := 1
	maxStart := segs - gapCount - 1
	if maxStart < minStart {
		maxStart = minStart
	}
	gapStart := minStart + int(rng.NextUint64()%uint64(maxStart-minStart+1))
	gapEnd := gapStart + gapCount

	for i := 0; i < segs; i++ {
		if i >= gapStart && i < gapEnd {
			continue
		}
		t0 := math.Pi * float64(i) / float64(segs)
		t1 := math.Pi * float64(i+1) / float64(segs)

		// Slight weathering inset and radial erosion.
		erode := 1.0 - rng.Float64()*0.12
		zHalf := D * (0.44 + rng.Float64()*0.06)
		rOutLocalX := rInX + (rOutX-rInX)*erode
		rOutLocalY := rInY + (rOutY-rInY)*erode

		p0 := [2]float64{rInX * math.Cos(t0), springY + rInY*math.Sin(t0)}
		p1 := [2]float64{rOutLocalX * math.Cos(t0), springY + rOutLocalY*math.Sin(t0)}
		p2 := [2]float64{rOutLocalX * math.Cos(t1), springY + rOutLocalY*math.Sin(t1)}
		p3 := [2]float64{rInX * math.Cos(t1), springY + rInY*math.Sin(t1)}

		// Edge blocks adjacent to the collapse get trim material as fractured stone faces.
		if i == gapStart-1 || i == gapEnd {
			trim.addExtrudedQuad2D([4][2]float64{p0, p1, p2, p3}, -zHalf*1.04, zHalf*1.04)
		} else {
			body.addExtrudedQuad2D([4][2]float64{p0, p1, p2, p3}, -zHalf, zHalf)
		}
	}

	// Fallen rubble stones resting flat on Y = 0 beside the piers.
	rubbleCount := 4 + int(rng.NextUint64()%4)
	for r := 0; r < rubbleCount; r++ {
		side := 1.0
		if r%2 == 0 {
			side = -1.0
		}
		rx := side * (halfSpan + pierW*0.3 + rng.Float64()*pierW*1.1)
		rz := (rng.Float64() - 0.5) * D * 1.4
		rw := pierW * (0.28 + rng.Float64()*0.30)
		rh := pierW * (0.18 + rng.Float64()*0.22)
		rd := D * (0.24 + rng.Float64()*0.28)
		if r%3 == 0 {
			trim.AddBox(rx, 0, rz, rw, rh, rd)
		} else {
			body.AddBox(rx, 0, rz, rw, rh, rd)
		}
	}
}

func marcBuildSciFi(cfg marcNormalizedOpts, body, trim *marcMeshBuf) {
	halfSpan := cfg.span * 0.5
	H := cfg.height
	D := cfg.depth

	frameT := math.Max(cfg.span*0.22, 0.26)
	innerTopY := H - frameT
	if innerTopY < H*0.55 {
		frameT = H * 0.24
		innerTopY = H - frameT
	}

	chamfer := math.Min(halfSpan*0.42, (innerTopY)*0.32)
	chamferY := innerTopY - chamfer

	// Build a chamfered octagonal portal profile from right base to left base.
	// Subdivide the two chamfer corners using Segments so -segments controls bevel richness.
	cornerSegs := cfg.segments / 4
	if cornerSegs < 1 {
		cornerSegs = 1
	}

	type station struct {
		inPt  [2]float64
		outPt [2]float64
	}
	stations := make([]station, 0, 4+cornerSegs*2)

	// Right base -> right shoulder.
	stations = append(stations, station{
		inPt:  [2]float64{halfSpan, 0},
		outPt: [2]float64{halfSpan + frameT, 0},
	})
	stations = append(stations, station{
		inPt:  [2]float64{halfSpan, chamferY},
		outPt: [2]float64{halfSpan + frameT, chamferY + frameT*0.28},
	})

	// Right upper chamfer (subdivided into cornerSegs steps).
	for k := 1; k <= cornerSegs; k++ {
		t := float64(k) / float64(cornerSegs)
		inX := halfSpan - chamfer*t
		inY := chamferY + chamfer*t
		outX := (halfSpan + frameT) - (chamfer+frameT*0.28)*t
		outY := (chamferY + frameT*0.28) + (H-(chamferY+frameT*0.28))*t
		stations = append(stations, station{
			inPt:  [2]float64{inX, inY},
			outPt: [2]float64{outX, outY},
		})
	}

	// Left upper chamfer (mirrored).
	for k := cornerSegs; k >= 1; k-- {
		t := float64(k) / float64(cornerSegs)
		inX := -(halfSpan - chamfer*t)
		inY := chamferY + chamfer*t
		outX := -((halfSpan + frameT) - (chamfer+frameT*0.28)*t)
		outY := (chamferY + frameT*0.28) + (H-(chamferY+frameT*0.28))*t
		stations = append(stations, station{
			inPt:  [2]float64{inX, inY},
			outPt: [2]float64{outX, outY},
		})
	}

	// Left shoulder -> left base.
	stations = append(stations, station{
		inPt:  [2]float64{-halfSpan, chamferY},
		outPt: [2]float64{-(halfSpan + frameT), chamferY + frameT*0.28},
	})
	stations = append(stations, station{
		inPt:  [2]float64{-halfSpan, 0},
		outPt: [2]float64{-(halfSpan + frameT), 0},
	})

	// Heavy armored portal frame (body) + glowing inner aperture energy rim (trim).
	glowT := math.Max(frameT*0.14, 0.04)
	for i := 0; i < len(stations)-1; i++ {
		s0 := stations[i]
		s1 := stations[i+1]

		// Compute inward offset for glowing energy rim along the aperture.
		lerpPt := func(a, b [2]float64, frac float64) [2]float64 {
			return [2]float64{a[0] + (b[0]-a[0])*frac, a[1] + (b[1]-a[1])*frac}
		}
		frac := glowT / frameT
		if frac > 0.35 {
			frac = 0.35
		}
		g0 := lerpPt(s0.inPt, s0.outPt, frac)
		g1 := lerpPt(s1.inPt, s1.outPt, frac)
		// The frame begins inside the rim, so the two share no plane along the aperture.
		body.addExtrudedQuad2D([4][2]float64{
			lerpPt(s0.inPt, s0.outPt, frac*0.5),
			s0.outPt,
			s1.outPt,
			lerpPt(s1.inPt, s1.outPt, frac*0.5),
		}, -D*0.5, D*0.5)
		// Slightly proud of front/back faces so the energy rim reads clearly.
		trim.addExtrudedQuad2D([4][2]float64{
			s0.inPt,
			g0,
			g1,
			s1.inPt,
		}, -D*0.53, D*0.53)
	}

	// Armored base anchor pads (body) grounded at Y = 0 + vertical glowing side strips (trim).
	padH := H * 0.12
	for _, sign := range []float64{-1, 1} {
		cx := sign * (halfSpan + frameT*0.58)
		body.AddBox(cx, 0, 0, frameT*1.32, padH, D*1.22)
		// Exterior armored fin.
		finX := sign * (halfSpan + frameT + frameT*0.16)
		body.AddBox(finX, padH, 0, frameT*0.32, chamferY*0.65, D*0.64)
		// Glowing accent bar on exterior fin.
		trim.AddBox(sign*(halfSpan+frameT+frameT*0.33), padH+chamferY*0.12, 0, glowT*0.7, chamferY*0.40, D*0.24)
	}
}

// --- Mesh construction helpers ---

type marcMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *marcMeshBuf) AddQuad(p0, p1, p2, p3 [3]float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx, ny, nz := marcCross(e1, e2)
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l <= 1e-12 {
		return
	}
	nx, ny, nz = nx/l, ny/l, nz/l
	nVec := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}

	base := uint32(len(m.positions))
	pts := [4][3]float64{p0, p1, p2, p3}
	for _, p := range pts {
		u, v := marcWorldUV(p, nx, ny, nz)
		m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		m.normals = append(m.normals, nVec)
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	}
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *marcMeshBuf) AddBox(cx, y0, cz, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	x0, x1 := cx-sx*0.5, cx+sx*0.5
	y1 := y0 + sy
	z0, z1 := cz-sz*0.5, cz+sz*0.5

	// +Z front
	m.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	// -Z back
	m.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0})
	// +X right
	m.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1})
	// -X left
	m.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
	// +Y top
	m.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})
	// -Y bottom
	m.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
}

func (m *marcMeshBuf) addExtrudedQuad2D(pts [4][2]float64, z0, z1 float64) {
	if z1 <= z0+1e-9 {
		return
	}
	// Ensure CCW winding in XY plane so front (+Z), back (-Z), and side normals face outward.
	area2 := 0.0
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		area2 += pts[i][0]*pts[j][1] - pts[j][0]*pts[i][1]
	}
	if math.Abs(area2) <= 1e-12 {
		return
	}
	if area2 < 0 {
		pts[1], pts[3] = pts[3], pts[1]
	}

	// Front (+Z) face.
	m.AddQuad(
		[3]float64{pts[0][0], pts[0][1], z1},
		[3]float64{pts[1][0], pts[1][1], z1},
		[3]float64{pts[2][0], pts[2][1], z1},
		[3]float64{pts[3][0], pts[3][1], z1},
	)
	// Back (-Z) face.
	m.AddQuad(
		[3]float64{pts[3][0], pts[3][1], z0},
		[3]float64{pts[2][0], pts[2][1], z0},
		[3]float64{pts[1][0], pts[1][1], z0},
		[3]float64{pts[0][0], pts[0][1], z0},
	)
	// Side walls.
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		m.AddQuad(
			[3]float64{pts[i][0], pts[i][1], z0},
			[3]float64{pts[j][0], pts[j][1], z0},
			[3]float64{pts[j][0], pts[j][1], z1},
			[3]float64{pts[i][0], pts[i][1], z1},
		)
	}
}

func (m *marcMeshBuf) addCantedCylinder(x0, y0, z0, x1, y1, z1, r0, r1 float64, segs int) {
	if segs < 3 || y1 <= y0+1e-9 {
		return
	}

	botRing := make([][3]float64, segs)
	topRing := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		botRing[i] = [3]float64{x0 + r0*ca, y0, z0 - r0*sa}
		topRing[i] = [3]float64{x1 + r1*ca, y1, z1 - r1*sa}
	}

	// Smooth side surface.
	sideBase := uint32(len(m.positions))
	dy := y1 - y0
	dr := r0 - r1
	for i := 0; i <= segs; i++ {
		idx := i % segs
		ang := 2.0 * math.Pi * float64(idx) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := marcNormalize3(ca*dy, dr, -sa*dy)
		nVec := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		u := float32(float64(i) / float64(segs))

		bp := botRing[idx]
		tp := topRing[idx]
		m.positions = append(m.positions,
			math3d.Vec3{X: float32(bp[0]), Y: float32(bp[1]), Z: float32(bp[2])},
			math3d.Vec3{X: float32(tp[0]), Y: float32(tp[1]), Z: float32(tp[2])},
		)
		m.normals = append(m.normals, nVec, nVec)
		m.uvs = append(m.uvs,
			math3d.Vec2{X: u, Y: float32(y0)},
			math3d.Vec2{X: u, Y: float32(y1)},
		)
	}
	for i := 0; i < segs; i++ {
		b0 := sideBase + uint32(i*2)
		t0 := b0 + 1
		b1 := b0 + 2
		t1 := b0 + 3
		m.indices = append(m.indices, b0, b1, t1, b0, t1, t0)
	}

	// Top cap (+Y).
	topCenterIdx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x1), Y: float32(y1), Z: float32(z1)})
	m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(x1), Y: float32(z1)})
	for i := 0; i < segs; i++ {
		p := topRing[i]
		m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(p[0]), Y: float32(p[2])})
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.indices = append(m.indices, topCenterIdx, topCenterIdx+1+uint32(i), topCenterIdx+1+uint32(next))
	}

	// Bottom cap (-Y).
	botCenterIdx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x0), Y: float32(y0), Z: float32(z0)})
	m.normals = append(m.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(x0), Y: float32(z0)})
	for i := 0; i < segs; i++ {
		p := botRing[i]
		m.positions = append(m.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		m.normals = append(m.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(p[0]), Y: float32(p[2])})
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.indices = append(m.indices, botCenterIdx, botCenterIdx+1+uint32(next), botCenterIdx+1+uint32(i))
	}
}

func marcWorldUV(p [3]float64, nx, ny, nz float64) (float64, float64) {
	ax, ay, az := math.Abs(nx), math.Abs(ny), math.Abs(nz)
	if ay >= ax && ay >= az {
		return p[0], p[2]
	}
	if ax >= az {
		return p[2], p[1]
	}
	return p[0], p[1]
}

// --- Math, RNG, color, bounds, and I/O helpers ---

type marcRNG struct {
	state uint64
}

func marcNewRNG(seed int64) *marcRNG {
	return &marcRNG{state: uint64(seed) ^ 0x6a09e667f3bcc909}
}

func (r *marcRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *marcRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func marcCross(a, b [3]float64) (float64, float64, float64) {
	return a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0]
}

func marcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func marcComputeBoundsMulti(groups ...[]math3d.Vec3) ([3]float64, [3]float64, math3d.AABB) {
	var bMin, bMax [3]float64
	var aabb math3d.AABB
	first := true
	for _, pos := range groups {
		for _, p := range pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if first {
				bMin = [3]float64{x, y, z}
				bMax = bMin
				aabb = math3d.AABB{Min: p, Max: p}
				first = false
				continue
			}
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
			aabb = aabb.ExpandPoint(p)
		}
	}
	return bMin, bMax, aabb
}

func marcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func marcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{marcCleanZero(v[0]), marcCleanZero(v[1]), marcCleanZero(v[2])}
}

func marcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func marcParseHexRGBLinear(raw string) ([3]float64, error) {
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
		marcSRGBToLinear(float64(r) / 255.0),
		marcSRGBToLinear(float64(g) / 255.0),
		marcSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func marcSRGBToLinear(c float64) float64 {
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

func marcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mesharch-*.tmp")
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
