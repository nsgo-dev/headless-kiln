package authormeshweld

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
	mvntDefaultStyle     = "duct"
	mvntDefaultFanAngle  = 0.0
	mvntDefaultGrille    = true
	mvntDefaultBodyColor = "#9aa4ad"
	mvntDefaultTrimColor = "#383e45"
)

// MeshVentOptions configures BuildMeshVent and WriteMeshVentGLB.
type MeshVentOptions struct {
	Style     string
	Width     float64
	Height    float64
	Length    float64
	FanAngle  float64
	Grille    bool
	BodyColor string
	TrimColor string
}

// DefaultMeshVentOptions returns the default procedural HVAC vent generator options.
func DefaultMeshVentOptions() MeshVentOptions {
	return MeshVentOptions{
		Style:     mvntDefaultStyle,
		Width:     0,
		Height:    0,
		Length:    0,
		FanAngle:  mvntDefaultFanAngle,
		Grille:    mvntDefaultGrille,
		BodyColor: mvntDefaultBodyColor,
		TrimColor: mvntDefaultTrimColor,
	}
}

// MeshVentReport summarizes a BuildMeshVent or WriteMeshVentGLB run.
type MeshVentReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Length    float64    `json:"length"`
	FanAngle  float64    `json:"fanAngle"`
	Grille    bool       `json:"grille"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mvntNormalizedOpts struct {
	style     string
	width     float64
	height    float64
	length    float64
	fanAngle  float64
	grille    bool
	bodyColor [3]float64
	trimColor [3]float64
}

func mvntStyleDefaultDims(style string) (width, height, length float64) {
	switch style {
	case "duct":
		return 1.0, 0.9, 2.0
	case "rooftop":
		return 2.0, 1.3, 1.6
	case "acunit":
		return 0.9, 0.65, 0.36
	case "louver":
		return 0.8, 0.6, 0.12
	case "turbine":
		return 1.8, 1.8, 0.8
	default:
		return 1.0, 0.9, 2.0
	}
}

func mvntNormalizeOptions(opts MeshVentOptions) (mvntNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mvntDefaultStyle
	}
	switch style {
	case "duct", "rooftop", "acunit", "louver", "turbine":
	default:
		return mvntNormalizedOpts{}, fmt.Errorf("gen mesh vent: unsupported style %q (want duct, rooftop, acunit, louver, or turbine)", opts.Style)
	}

	defW, defH, defL := mvntStyleDefaultDims(style)

	if !mvntIsFinite(opts.Width) || opts.Width < 0 {
		return mvntNormalizedOpts{}, fmt.Errorf("gen mesh vent: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mvntIsFinite(opts.Height) || opts.Height < 0 {
		return mvntNormalizedOpts{}, fmt.Errorf("gen mesh vent: height must be finite and >= 0, got %v", opts.Height)
	}
	if !mvntIsFinite(opts.Length) || opts.Length < 0 {
		return mvntNormalizedOpts{}, fmt.Errorf("gen mesh vent: length must be finite and >= 0, got %v", opts.Length)
	}
	if !mvntIsFinite(opts.FanAngle) {
		return mvntNormalizedOpts{}, fmt.Errorf("gen mesh vent: fan-angle must be finite, got %v", opts.FanAngle)
	}

	width := opts.Width
	if width == 0 {
		width = defW
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}
	length := opts.Length
	if length == 0 {
		length = defL
	}

	bodyHex := strings.TrimSpace(opts.BodyColor)
	if bodyHex == "" {
		bodyHex = mvntDefaultBodyColor
	}
	bodyColor, err := mvntParseHexRGBLinear(bodyHex)
	if err != nil {
		return mvntNormalizedOpts{}, diag.Usagef("-body-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = mvntDefaultTrimColor
	}
	trimColor, err := mvntParseHexRGBLinear(trimHex)
	if err != nil {
		return mvntNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	return mvntNormalizedOpts{
		style:     style,
		width:     width,
		height:    height,
		length:    length,
		fanAngle:  opts.FanAngle,
		grille:    opts.Grille,
		bodyColor: bodyColor,
		trimColor: trimColor,
	}, nil
}

// BuildMeshVent constructs a deterministic procedural HVAC vent/fan scene model according to opts.
func BuildMeshVent(opts MeshVentOptions) (*scenemodel.Built, MeshVentReport, error) {
	cfg, err := mvntNormalizeOptions(opts)
	if err != nil {
		return nil, MeshVentReport{}, err
	}

	bodyBuf := &mvntMeshBuf{}
	trimBuf := &mvntMeshBuf{}
	hwBuf := &mvntMeshBuf{}

	switch cfg.style {
	case "duct":
		mvntBuildDuct(cfg, bodyBuf, trimBuf, hwBuf)
	case "rooftop":
		mvntBuildRooftop(cfg, bodyBuf, trimBuf, hwBuf)
	case "acunit":
		mvntBuildACUnit(cfg, bodyBuf, trimBuf, hwBuf)
	case "louver":
		mvntBuildLouver(cfg, bodyBuf, trimBuf, hwBuf)
	case "turbine":
		mvntBuildTurbine(cfg, bodyBuf, trimBuf, hwBuf)
	}

	mvntGroundBuffers(bodyBuf, trimBuf, hwBuf)

	bodyMat, trimMat, hwMat := mvntBuildMaterials(cfg)

	var parts []scenemodel.Part
	appendPart := func(buf *mvntMeshBuf, mat scenemodel.Material) {
		if len(buf.positions) == 0 || len(buf.indices) == 0 {
			return
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: buf.positions,
				Normals:   buf.normals,
				UVs:       buf.uvs,
				Indices:   buf.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	appendPart(bodyBuf, bodyMat)
	appendPart(trimBuf, trimMat)
	appendPart(hwBuf, hwMat)

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		pMin, pMax := mvntComputeBounds(p.Mesh.Positions)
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
	node := scene3d.NewNode("vent")
	if err := root.AddChild(node); err != nil {
		return nil, MeshVentReport{}, fmt.Errorf("gen mesh vent: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"vent": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "vent",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshVentReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Height:    cfg.height,
		Length:    cfg.length,
		FanAngle:  cfg.fanAngle,
		Grille:    cfg.grille,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mvntCleanVec3(bMin),
		BoundsMax: mvntCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshVentGLB generates a procedural HVAC vent/fan mesh and writes it atomically to outPath.
func WriteMeshVentGLB(outPath string, opts MeshVentOptions) (MeshVentReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshVentReport{}, errors.New("gen mesh vent: output path is required")
	}

	built, rep, err := BuildMeshVent(opts)
	if err != nil {
		return MeshVentReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshVentReport{}, fmt.Errorf("gen mesh vent: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshVentReport{}, fmt.Errorf("gen mesh vent: mkdir: %w", err)
	}
	if err := mvntWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshVentReport{}, fmt.Errorf("gen mesh vent: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mvntBuildMaterials(cfg mvntNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	bodyMetallic := float32(0.80)
	bodyRoughness := float32(0.36)
	trimMetallic := float32(0.72)
	trimRoughness := float32(0.42)

	switch cfg.style {
	case "acunit":
		bodyMetallic = 0.35
		bodyRoughness = 0.44
	case "rooftop":
		bodyMetallic = 0.65
		bodyRoughness = 0.40
	case "turbine":
		bodyMetallic = 0.85
		bodyRoughness = 0.32
	}

	bodyMat := scenemodel.Material{
		Name: "body",
		BaseColor: math3d.Vec4{
			X: float32(cfg.bodyColor[0]),
			Y: float32(cfg.bodyColor[1]),
			Z: float32(cfg.bodyColor[2]),
			W: 1.0,
		},
		Roughness: bodyRoughness,
		Metallic:  bodyMetallic,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	trimMat := scenemodel.Material{
		Name: "trim",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trimColor[0]),
			Y: float32(cfg.trimColor[1]),
			Z: float32(cfg.trimColor[2]),
			W: 1.0,
		},
		Roughness: trimRoughness,
		Metallic:  trimMetallic,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	hwMat := scenemodel.Material{
		Name: "hardware",
		BaseColor: math3d.Vec4{
			X: 0.62,
			Y: 0.65,
			Z: 0.68,
			W: 1.0,
		},
		Roughness: 0.25,
		Metallic:  0.92,
		IOR:       1.5,
		AlphaMode: render3d.AlphaOpaque,
	}

	return bodyMat, trimMat, hwMat
}

// mvntBuildDuct builds a hollow rectangular crawl-through galvanized-steel HVAC duct segment
// with bolted flange joints, X-creased sheet-metal stiffening ribs, and an optional front grille.
func mvntBuildDuct(cfg mvntNormalizedOpts, body, trim, hw *mvntMeshBuf) {
	w, h, l := cfg.width, cfg.height, cfg.length
	minWH := math.Min(w, h)
	wallT := mvntClamp(minWH*0.038, 0.014, 0.045)
	flangeOut := mvntClamp(minWH*0.055, 0.025, 0.065)
	flangeThick := mvntClamp(l*0.022, 0.018, 0.045)

	// Hollow rectangular shell lifted by flangeOut so the bottom flange rests at Y = 0.
	baseY := flangeOut
	innerH := math.Max(h-2*wallT, minWH*0.5)
	innerW := math.Max(w-2*wallT, minWH*0.5)

	// Bottom and top sheet-metal walls.
	body.AddBox(0, baseY+wallT*0.5, 0, w, wallT, l)
	body.AddBox(0, baseY+h-wallT*0.5, 0, w, wallT, l)
	// Left and right sheet-metal walls.
	body.AddBox(-w*0.5+wallT*0.5, baseY+h*0.5, 0, wallT, innerH, l)
	body.AddBox(w*0.5-wallT*0.5, baseY+h*0.5, 0, wallT, innerH, l)

	// Flange Z positions: front, back, and mid-span seam for longer ducts.
	flangeZs := []float64{-l*0.5 + flangeThick*0.5, l*0.5 - flangeThick*0.5}
	if l >= 1.35 {
		flangeZs = append(flangeZs, 0)
	}

	boltR := mvntClamp(flangeOut*0.22, 0.006, 0.016)
	boltH := mvntClamp(flangeThick*0.6, 0.008, 0.02)

	for _, fz := range flangeZs {
		// 4 perimeter flange strips protruding outward around the hollow opening.
		outerW := w + 2*flangeOut
		// Bottom & top flange strips.
		body.AddBox(0, baseY-flangeOut*0.5, fz, outerW, flangeOut, flangeThick)
		body.AddBox(0, baseY+h+flangeOut*0.5, fz, outerW, flangeOut, flangeThick)
		// Left & right flange strips.
		body.AddBox(-w*0.5-flangeOut*0.5, baseY+h*0.5, fz, flangeOut, h, flangeThick)
		body.AddBox(w*0.5+flangeOut*0.5, baseY+h*0.5, fz, flangeOut, h, flangeThick)

		// Hex bolts along top, bottom, left, and right flange faces.
		boltDir := [3]float64{0, 0, 1}
		boltZ := fz + flangeThick*0.5
		if fz < 0 {
			boltDir = [3]float64{0, 0, -1}
			boltZ = fz - flangeThick*0.5
		}
		nHoriz := mvntClampInt(int(math.Round(w/0.28))+1, 3, 7)
		for i := 0; i < nHoriz; i++ {
			t := float64(i) / float64(nHoriz-1)
			bx := -w*0.5 - flangeOut*0.5 + t*(w+flangeOut)
			hw.addHexBolt([3]float64{bx, baseY - flangeOut*0.5, boltZ}, boltDir, boltR, boltH)
			hw.addHexBolt([3]float64{bx, baseY + h + flangeOut*0.5, boltZ}, boltDir, boltR, boltH)
		}
		nVert := mvntClampInt(int(math.Round(h/0.28))+1, 3, 7)
		for i := 1; i < nVert-1; i++ {
			t := float64(i) / float64(nVert-1)
			by := baseY + t*h
			hw.addHexBolt([3]float64{-w*0.5 - flangeOut*0.5, by, boltZ}, boltDir, boltR, boltH)
			hw.addHexBolt([3]float64{w*0.5 + flangeOut*0.5, by, boltZ}, boltDir, boltR, boltH)
		}
	}

	// X-creased sheet-metal stiffening ribs on exterior side and top bays.
	var bays [][2]float64
	if l >= 1.35 {
		bays = [][2]float64{
			{-l*0.5 + flangeThick, -flangeThick * 0.5},
			{flangeThick * 0.5, l*0.5 - flangeThick},
		}
	} else {
		bays = [][2]float64{{-l*0.5 + flangeThick, l*0.5 - flangeThick}}
	}

	ribDepth := mvntClamp(wallT*0.42, 0.006, 0.016)
	ribWidth := mvntClamp(minWH*0.032, 0.012, 0.032)
	for _, bay := range bays {
		z0, z1 := bay[0], bay[1]
		bayL := z1 - z0
		if bayL <= ribWidth*2 {
			continue
		}
		cz := 0.5 * (z0 + z1)
		// Left & right panel X-creases.
		sideSpanY := h * 0.84
		sideSpanZ := bayL * 0.88
		sideDiag := math.Hypot(sideSpanY, sideSpanZ)
		for _, sign := range []float64{-1, 1} {
			ux := [3]float64{sign, 0, 0}
			for _, slope := range []float64{-1, 1} {
				dir := mvntNormalize([3]float64{0, slope * sideSpanY, sideSpanZ})
				perp := mvntCross(ux, dir)
				center := [3]float64{sign * (w*0.5 + ribDepth*0.4), baseY + h*0.5, cz}
				body.AddOrientedBox(center, ux, perp, dir, ribDepth, ribWidth, sideDiag)
			}
		}
		// Top panel X-creases.
		topSpanX := w * 0.84
		topSpanZ := bayL * 0.88
		topDiag := math.Hypot(topSpanX, topSpanZ)
		uy := [3]float64{0, 1, 0}
		for _, slope := range []float64{-1, 1} {
			dir := mvntNormalize([3]float64{slope * topSpanX, 0, topSpanZ})
			perp := mvntCross(uy, dir)
			center := [3]float64{0, baseY + h + ribDepth*0.4, cz}
			body.AddOrientedBox(center, perp, uy, dir, ribWidth, ribDepth, topDiag)
		}
	}

	// Optional hinged/removable front vent grille at +Z end.
	if cfg.grille {
		gFrame := mvntClamp(minWH*0.045, 0.018, 0.042)
		gDepth := mvntClamp(flangeThick*0.85, 0.016, 0.036)
		gz := l*0.5 + gDepth*0.5

		// Grille perimeter frame.
		trim.AddBox(0, baseY+gFrame*0.5, gz, w, gFrame, gDepth)
		trim.AddBox(0, baseY+h-gFrame*0.5, gz, w, gFrame, gDepth)
		trim.AddBox(-w*0.5+gFrame*0.5, baseY+h*0.5, gz, gFrame, h-2*gFrame, gDepth)
		trim.AddBox(w*0.5-gFrame*0.5, baseY+h*0.5, gz, gFrame, h-2*gFrame, gDepth)

		// Center vertical mullion bar.
		mullionW := gFrame * 0.55
		trim.AddBox(0, baseY+h*0.5, gz-gDepth*0.15, mullionW, h-2*gFrame, gDepth*0.55)

		// Angled horizontal vent slats.
		openW := math.Max(innerW-gFrame, w*0.5)
		openH := math.Max(h-2*gFrame, h*0.5)
		nSlats := mvntClampInt(int(math.Round(openH/0.065)), 4, 16)
		slatT := mvntClamp(openH/float64(nSlats)*0.22, 0.005, 0.014)
		slatDepth := gDepth * 0.95
		pitch := 32.0 * math.Pi / 180.0
		right := [3]float64{1, 0, 0}
		up := [3]float64{0, math.Cos(pitch), math.Sin(pitch)}
		fwd := [3]float64{0, -math.Sin(pitch), math.Cos(pitch)}
		for i := 0; i < nSlats; i++ {
			t := (float64(i) + 0.5) / float64(nSlats)
			sy := baseY + gFrame + t*openH
			trim.AddOrientedBox([3]float64{0, sy, gz}, right, up, fwd, openW, slatT, slatDepth)
		}

		// Left-side hinge barrels & right-side latch fasteners.
		hingeR := mvntClamp(gFrame*0.35, 0.008, 0.018)
		hingeL := mvntClamp(h*0.09, 0.035, 0.09)
		for _, frac := range []float64{0.22, 0.78} {
			hy := baseY + frac*h
			hw.AddCylinder([3]float64{-w*0.5 - hingeR*0.6, hy, gz}, [3]float64{0, 1, 0}, hingeR, hingeL, 10, true, true)
			hw.AddBox(w*0.5-gFrame*0.5, hy, gz+gDepth*0.55, gFrame*0.7, gFrame*0.45, gDepth*0.35)
		}
	}
}

// mvntBuildRooftop builds a commercial rooftop HVAC air-handler unit with base skids,
// slatted intake louvers, top circular fan shroud housing, and spinning exhaust fan.
func mvntBuildRooftop(cfg mvntNormalizedOpts, body, trim, hw *mvntMeshBuf) {
	w, h, l := cfg.width, cfg.height, cfg.length
	skidH := mvntClamp(h*0.07, 0.05, 0.12)
	shroudH := mvntClamp(h*0.20, 0.14, 0.34)
	cabH := math.Max(h-skidH-shroudH, h*0.55)
	cabY := skidH + cabH*0.5

	// Two steel rooftop mounting skid rails at Y = 0.
	skidW := mvntClamp(w*0.07, 0.07, 0.16)
	trim.AddBox(-w*0.38, skidH*0.5, 0, skidW, skidH, l*1.02)
	trim.AddBox(w*0.38, skidH*0.5, 0, skidW, skidH, l*1.02)

	// Main sheet-metal air-handler cabinet.
	body.AddBox(0, cabY, 0, w, cabH, l)

	// Top drip-edge overhang cap and corner vertical trim angles.
	capH := mvntClamp(cabH*0.055, 0.03, 0.07)
	body.AddBox(0, skidH+cabH+capH*0.5, 0, w*1.03, capH, l*1.03)
	cornerW := mvntClamp(math.Min(w, l)*0.045, 0.03, 0.07)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			trim.AddBox(sx*(w*0.5-cornerW*0.35), cabY, sz*(l*0.5-cornerW*0.35), cornerW, cabH, cornerW)
		}
	}

	// Front and rear slatted intake louver banks.
	bankW := w * 0.44
	bankH := cabH * 0.62
	bankDepth := mvntClamp(l*0.04, 0.025, 0.06)
	bankFrame := mvntClamp(math.Min(bankW, bankH)*0.06, 0.02, 0.045)
	for _, sz := range []float64{-1, 1} {
		bx := -w * 0.18
		bz := sz * (l*0.5 + bankDepth*0.35)
		// Frame around intake bank.
		trim.AddBox(bx, cabY-bankH*0.5+bankFrame*0.5, bz, bankW, bankFrame, bankDepth)
		trim.AddBox(bx, cabY+bankH*0.5-bankFrame*0.5, bz, bankW, bankFrame, bankDepth)
		trim.AddBox(bx-bankW*0.5+bankFrame*0.5, cabY, bz, bankFrame, bankH-2*bankFrame, bankDepth)
		trim.AddBox(bx+bankW*0.5-bankFrame*0.5, cabY, bz, bankFrame, bankH-2*bankFrame, bankDepth)
		// Slats.
		nSlats := mvntClampInt(int(math.Round(bankH/0.065)), 4, 12)
		slatT := mvntClamp(bankH/float64(nSlats)*0.24, 0.006, 0.015)
		pitch := 30.0 * math.Pi / 180.0 * sz
		right := [3]float64{1, 0, 0}
		up := [3]float64{0, math.Cos(pitch), math.Sin(pitch)}
		fwd := [3]float64{0, -math.Sin(pitch), math.Cos(pitch)}
		for i := 0; i < nSlats; i++ {
			t := (float64(i) + 0.5) / float64(nSlats)
			sy := cabY - bankH*0.5 + bankFrame + t*(bankH-2*bankFrame)
			trim.AddOrientedBox([3]float64{bx, sy, bz}, right, up, fwd, bankW-2*bankFrame, slatT, bankDepth*0.9)
		}
	}

	// Front-right service access panel door + latches.
	doorW := w * 0.28
	doorH := cabH * 0.72
	doorX := w * 0.27
	doorZ := l*0.5 + 0.012
	body.AddBox(doorX, cabY, doorZ, doorW, doorH, 0.024)
	// Handle & latches on access panel.
	hw.AddBox(doorX-doorW*0.38, cabY, doorZ+0.02, 0.022, doorH*0.18, 0.025)
	for _, dy := range []float64{-0.32, 0.32} {
		hw.addHexBolt([3]float64{doorX + doorW*0.42, cabY + dy*doorH, doorZ + 0.012}, [3]float64{0, 0, 1}, 0.012, 0.015)
	}

	// Top circular exhaust fan shroud housing + spinning multi-blade fan.
	shroudBaseY := skidH + cabH + capH
	shroudOuterR := math.Min(w, l) * 0.36
	shroudWall := mvntClamp(shroudOuterR*0.09, 0.025, 0.06)
	shroudInnerR := shroudOuterR - shroudWall
	shroudCenter := [3]float64{0, shroudBaseY + shroudH*0.5, 0}
	yAxis := [3]float64{0, 1, 0}

	body.AddTube(shroudCenter, yAxis, shroudInnerR, shroudOuterR, shroudH, 28)
	// Base mounting flange ring and top guard lip.
	flangeR := shroudOuterR + shroudWall*0.9
	body.AddTube([3]float64{0, shroudBaseY + shroudWall*0.35, 0}, yAxis, shroudInnerR, flangeR, shroudWall*0.7, 28)
	trim.AddTube([3]float64{0, shroudBaseY + shroudH + 0.012, 0}, yAxis, shroudInnerR*0.96, shroudOuterR*1.01, 0.024, 28)

	// Bolts around shroud base flange.
	boltR := mvntClamp(shroudWall*0.24, 0.008, 0.016)
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2 * math.Pi / 12
		br := shroudOuterR + shroudWall*0.45
		hw.addHexBolt([3]float64{br * math.Cos(ang), shroudBaseY + shroudWall*0.7, br * math.Sin(ang)}, yAxis, boltR, boltR*1.4)
	}

	// Protective top cross-struts over the fan shroud.
	strutY := shroudBaseY + shroudH + 0.012
	trim.AddBox(0, strutY, 0, shroudOuterR*1.96, 0.018, 0.024)
	trim.AddBox(0, strutY, 0, 0.024, 0.018, shroudOuterR*1.96)
	trim.AddTube([3]float64{0, strutY, 0}, yAxis, shroudInnerR*0.52, shroudInnerR*0.56, 0.016, 24)

	// Spinning multi-blade exhaust fan inside the top shroud.
	fanY := shroudBaseY + shroudH*0.48
	mvntAddFanImpeller(trim, hw, [3]float64{0, fanY, 0}, yAxis, shroudInnerR*0.22, shroudInnerR*0.94, 6, 26.0, cfg.fanAngle)
}

// mvntBuildACUnit builds an urban outdoor split AC condenser box with front circular fan guard grille,
// spinning impeller, side radiator cooling fins, service valve cover, and mounting brackets.
func mvntBuildACUnit(cfg mvntNormalizedOpts, body, trim, hw *mvntMeshBuf) {
	w, h, l := cfg.width, cfg.height, cfg.length
	footH := mvntClamp(h*0.075, 0.03, 0.07)
	cabH := math.Max(h-footH, h*0.8)
	cabY := footH + cabH*0.5

	// L-shaped steel mounting feet at Y = 0.
	footW := mvntClamp(w*0.08, 0.045, 0.09)
	footL := l * 1.18
	for _, sx := range []float64{-1, 1} {
		fx := sx * w * 0.34
		trim.AddBox(fx, footH*0.32, 0, footW, footH*0.64, footL)
		trim.AddBox(fx, footH*0.75, 0, footW*0.8, footH*0.5, l*0.86)
		// Anchor bolts on front and rear foot tabs.
		for _, sz := range []float64{-1, 1} {
			hw.addHexBolt([3]float64{fx, footH * 0.64, sz * footL * 0.43}, [3]float64{0, 1, 0}, 0.009, 0.012)
		}
	}

	// Main painted-steel condenser box + top rain lid.
	body.AddBox(0, cabY, 0, w, cabH, l)
	lidH := mvntClamp(cabH*0.05, 0.018, 0.04)
	body.AddBox(0, footH+cabH+lidH*0.5, 0, w*1.02, lidH, l*1.03)

	// Left-side radiator cooling fin array.
	finAreaH := cabH * 0.78
	finAreaL := l * 0.72
	nFins := mvntClampInt(int(math.Round(finAreaH/0.024)), 10, 26)
	finT := mvntClamp(finAreaH/float64(nFins)*0.32, 0.003, 0.008)
	finOut := mvntClamp(w*0.018, 0.008, 0.02)
	for i := 0; i < nFins; i++ {
		t := (float64(i) + 0.5) / float64(nFins)
		fy := cabY - finAreaH*0.5 + t*finAreaH
		trim.AddBox(-w*0.5-finOut*0.35, fy, 0, finOut, finT, finAreaL)
	}

	// Right-side electrical valve cover + refrigerant pipe stubs.
	valveW := mvntClamp(w*0.06, 0.03, 0.07)
	valveH := cabH * 0.36
	valveL := l * 0.38
	body.AddBox(w*0.5+valveW*0.4, footH+valveH*0.6, -l*0.12, valveW, valveH, valveL)
	hw.AddCylinder([3]float64{w*0.5 + valveW*0.8, footH + valveH*0.42, -l * 0.18}, [3]float64{1, 0, 0}, 0.012, 0.045, 10, true, true)
	hw.AddCylinder([3]float64{w*0.5 + valveW*0.8, footH + valveH*0.62, -l * 0.08}, [3]float64{1, 0, 0}, 0.009, 0.045, 10, true, true)

	// Front circular fan housing (shifted slightly left like real split AC units).
	fanR := math.Min(w*0.31, cabH*0.40)
	fanCX := -w * 0.12
	fanCY := cabY
	frontZ := l * 0.5
	zAxis := [3]float64{0, 0, 1}

	// Recessed circular shroud bezel on front face.
	bezelDepth := mvntClamp(l*0.08, 0.018, 0.045)
	trim.AddTube([3]float64{fanCX, fanCY, frontZ + bezelDepth*0.45}, zAxis, fanR*0.92, fanR*1.04, bezelDepth, 28)

	// Spinning condenser fan blades behind the front guard grille.
	mvntAddFanImpeller(trim, hw, [3]float64{fanCX, fanCY, frontZ + bezelDepth*0.35}, zAxis, fanR*0.20, fanR*0.88, 5, 28.0, cfg.fanAngle)

	// Concentric circular fan guard grille rings & radial cross-wires in front of blades.
	grilleZ := frontZ + bezelDepth + 0.008
	wireT := mvntClamp(fanR*0.025, 0.004, 0.01)
	for _, frac := range []float64{0.30, 0.55, 0.78, 0.96} {
		r := fanR * frac
		trim.AddTube([3]float64{fanCX, fanCY, grilleZ}, zAxis, math.Max(r-wireT, 0.002), r, wireT*1.4, 24)
	}
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 4
		dir := [3]float64{math.Cos(ang), math.Sin(ang), 0}
		perp := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
		trim.AddOrientedBox([3]float64{fanCX, fanCY, grilleZ + wireT*0.5}, dir, perp, zAxis, fanR*1.94, wireT, wireT)
	}

	// Right-side front branding badge & corner cabinet screws.
	trim.AddBox(w*0.31, cabY+cabH*0.26, frontZ+0.006, w*0.18, cabH*0.06, 0.012)
	for _, sx := range []float64{-0.44, 0.44} {
		for _, sy := range []float64{-0.42, 0.42} {
			hw.addHexBolt([3]float64{sx * w, cabY + sy*cabH, frontZ}, zAxis, 0.007, 0.008)
		}
	}
}

// mvntBuildLouver builds an architectural wall-mounted rectangular louvered ventilation grille
// with recessed angled horizontal slats, rear duct collar, and perimeter bolt frame.
func mvntBuildLouver(cfg mvntNormalizedOpts, body, trim, hw *mvntMeshBuf) {
	w, h, l := cfg.width, cfg.height, cfg.length
	minWH := math.Min(w, h)
	frameW := mvntClamp(minWH*0.085, 0.028, 0.075)
	flangeDepth := mvntClamp(l*0.28, 0.016, 0.04)
	collarDepth := math.Max(l-flangeDepth, flangeDepth)

	// Front perimeter mounting flange frame (grounded at Y = 0).
	fz := l*0.5 - flangeDepth*0.5
	body.AddBox(0, frameW*0.5, fz, w, frameW, flangeDepth)
	body.AddBox(0, h-frameW*0.5, fz, w, frameW, flangeDepth)
	body.AddBox(-w*0.5+frameW*0.5, h*0.5, fz, frameW, h-2*frameW, flangeDepth)
	body.AddBox(w*0.5-frameW*0.5, h*0.5, fz, frameW, h-2*frameW, flangeDepth)

	// Rear recessed duct collar sleeve behind the flange.
	collarW := math.Max(w-frameW*1.2, w*0.65)
	collarH := math.Max(h-frameW*1.2, h*0.65)
	collarT := mvntClamp(frameW*0.32, 0.008, 0.024)
	cz := -l*0.5 + collarDepth*0.5
	collarBaseY := (h - collarH) * 0.5
	body.AddBox(0, collarBaseY+collarT*0.5, cz, collarW, collarT, collarDepth)
	body.AddBox(0, collarBaseY+collarH-collarT*0.5, cz, collarW, collarT, collarDepth)
	body.AddBox(-collarW*0.5+collarT*0.5, h*0.5, cz, collarT, collarH-2*collarT, collarDepth)
	body.AddBox(collarW*0.5-collarT*0.5, h*0.5, cz, collarT, collarH-2*collarT, collarDepth)

	// Recessed angled horizontal louver slats.
	openW := math.Max(w-2*frameW, w*0.5)
	openH := math.Max(h-2*frameW, h*0.5)
	nSlats := mvntClampInt(int(math.Round(openH/0.055)), 4, 18)
	slatT := mvntClamp(openH/float64(nSlats)*0.22, 0.004, 0.014)
	slatDepth := math.Min(l*0.72, (openH/float64(nSlats))*1.35)
	pitch := 36.0 * math.Pi / 180.0
	right := [3]float64{1, 0, 0}
	up := [3]float64{0, math.Cos(pitch), math.Sin(pitch)}
	fwd := [3]float64{0, -math.Sin(pitch), math.Cos(pitch)}
	slatZ := fz - flangeDepth*0.25
	for i := 0; i < nSlats; i++ {
		t := (float64(i) + 0.5) / float64(nSlats)
		sy := frameW + t*openH
		trim.AddOrientedBox([3]float64{0, sy, slatZ}, right, up, fwd, openW, slatT, slatDepth)
	}

	// Vertical center stiffener bar behind slats.
	trim.AddBox(0, h*0.5, slatZ-slatDepth*0.35, mvntClamp(frameW*0.35, 0.01, 0.025), openH, collarT)

	// Perimeter hex bolts around the front flange.
	zAxis := [3]float64{0, 0, 1}
	boltZ := l * 0.5
	boltR := mvntClamp(frameW*0.18, 0.005, 0.014)
	boltH := mvntClamp(flangeDepth*0.35, 0.005, 0.014)
	nHoriz := mvntClampInt(int(math.Round(w/0.26))+1, 3, 7)
	for i := 0; i < nHoriz; i++ {
		t := float64(i) / float64(nHoriz-1)
		bx := -w*0.5 + frameW*0.5 + t*(w-frameW)
		hw.addHexBolt([3]float64{bx, frameW * 0.5, boltZ}, zAxis, boltR, boltH)
		hw.addHexBolt([3]float64{bx, h - frameW*0.5, boltZ}, zAxis, boltR, boltH)
	}
	nVert := mvntClampInt(int(math.Round(h/0.26))+1, 3, 7)
	for i := 1; i < nVert-1; i++ {
		t := float64(i) / float64(nVert-1)
		by := frameW*0.5 + t*(h-frameW)
		hw.addHexBolt([3]float64{-w*0.5 + frameW*0.5, by, boltZ}, zAxis, boltR, boltH)
		hw.addHexBolt([3]float64{w*0.5 - frameW*0.5, by, boltZ}, zAxis, boltR, boltH)
	}
}

// mvntBuildTurbine builds a large industrial/sci-fi circular tunnel exhaust fan housing
// with heavy flanged drum casing, radial safety struts, and multi-blade angled turbine impeller.
func mvntBuildTurbine(cfg mvntNormalizedOpts, body, trim, hw *mvntMeshBuf) {
	diam := math.Min(cfg.width, cfg.height)
	l := cfg.length
	flangeR := diam * 0.5
	flangeOut := mvntClamp(diam*0.065, 0.04, 0.14)
	drumOuterR := math.Max(flangeR-flangeOut, diam*0.38)
	drumWall := mvntClamp(diam*0.038, 0.025, 0.085)
	drumInnerR := math.Max(drumOuterR-drumWall, diam*0.30)
	flangeThick := mvntClamp(l*0.09, 0.03, 0.09)

	// Center drum vertically so bottom flange clears the floor on heavy cradle feet.
	footH := mvntClamp(diam*0.045, 0.035, 0.10)
	cy := flangeR + footH*0.5
	zAxis := [3]float64{0, 0, 1}

	// Main heavy circular drum casing.
	body.AddTube([3]float64{0, cy, 0}, zAxis, drumInnerR, drumOuterR, l, 36)

	// Heavy bolted front and rear mounting flange rings.
	boltR := mvntClamp(flangeOut*0.18, 0.01, 0.024)
	boltH := mvntClamp(flangeThick*0.42, 0.012, 0.03)
	nBolts := 16
	for _, sz := range []float64{-1, 1} {
		fz := sz * (l*0.5 - flangeThick*0.5)
		body.AddTube([3]float64{0, cy, fz}, zAxis, drumOuterR*0.99, flangeR, flangeThick, 36)

		boltDir := [3]float64{0, 0, sz}
		boltZ := sz * (l * 0.5)
		boltRingR := 0.5 * (drumOuterR + flangeR)
		for i := 0; i < nBolts; i++ {
			ang := float64(i) * 2 * math.Pi / float64(nBolts)
			hw.addHexBolt([3]float64{boltRingR * math.Cos(ang), cy + boltRingR*math.Sin(ang), boltZ}, boltDir, boltR, boltH)
		}
	}

	// Industrial base saddle/cradle feet grounded at Y = 0.
	footW := diam * 0.72
	footPadH := footH
	trim.AddBox(0, footPadH*0.5, 0, footW, footPadH, l*0.86)
	// Two upright gusset struts connecting floor pad to the circular drum.
	for _, sx := range []float64{-1, 1} {
		gx := sx * drumOuterR * 0.54
		gussetH := cy - math.Sqrt(math.Max(drumOuterR*drumOuterR-gx*gx, 0.01)) - footPadH + drumWall*0.4
		if gussetH > 0.01 {
			trim.AddBox(gx, footPadH+gussetH*0.5, 0, drumWall*1.3, gussetH, l*0.72)
		}
		// Floor anchor bolts.
		for _, sz := range []float64{-0.32, 0.32} {
			hw.addHexBolt([3]float64{sx * footW * 0.42, footPadH, sz * l}, [3]float64{0, 1, 0}, boltR, boltH)
		}
	}

	// Central armored motor nacelle + radial safety struts (front & rear).
	hubR := drumInnerR * 0.24
	strutThick := mvntClamp(diam*0.024, 0.018, 0.05)
	strutDepth := mvntClamp(l*0.06, 0.025, 0.06)
	for _, sz := range []float64{-1, 1} {
		strutZ := sz * l * 0.34
		for i := 0; i < 6; i++ {
			ang := float64(i) * math.Pi / 3
			dir := [3]float64{math.Cos(ang), math.Sin(ang), 0}
			perp := [3]float64{-math.Sin(ang), math.Cos(ang), 0}
			span := drumInnerR - hubR*0.7
			midR := hubR*0.7 + span*0.5
			center := [3]float64{midR * dir[0], cy + midR*dir[1], strutZ}
			trim.AddOrientedBox(center, dir, perp, zAxis, span, strutThick, strutDepth)
		}
		// Concentric safety guard ring at front & rear.
		trim.AddTube([3]float64{0, cy, strutZ}, zAxis, drumInnerR*0.60, drumInnerR*0.63, strutDepth*0.85, 32)
	}

	// Armored motor housing cylinder behind the impeller.
	trim.AddCylinder([3]float64{0, cy, -l * 0.06}, zAxis, hubR*0.92, l*0.58, 20, true, true)

	// Multi-blade angled turbine impeller rotating around +Z by cfg.fanAngle.
	mvntAddFanImpeller(trim, hw, [3]float64{0, cy, l * 0.04}, zAxis, hubR, drumInnerR*0.95, 8, 32.0, cfg.fanAngle)
}

// mvntAddFanImpeller adds a spinning multi-blade fan hub, nose cap, fasteners, and angled blades
// rotating around axis by angleDeg degrees.
func mvntAddFanImpeller(trim, hw *mvntMeshBuf, center, axis [3]float64, hubR, bladeR float64, bladeCount int, pitchDeg, angleDeg float64) {
	ax := mvntNormalize(axis)
	ref := [3]float64{1, 0, 0}
	if math.Abs(mvntDot(ax, ref)) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	u0 := mvntNormalize(mvntCross(ax, ref))
	v0 := mvntCross(ax, u0)

	hubLen := mvntClamp(bladeR*0.24, 0.035, 0.18)
	trim.AddCylinder(center, ax, hubR, hubLen, 18, true, true)
	// Center nose cap bolt.
	nosePos := mvntAdd(center, mvntScale(ax, hubLen*0.5))
	hw.addHexBolt(nosePos, ax, mvntClamp(hubR*0.28, 0.008, 0.04), mvntClamp(hubLen*0.25, 0.008, 0.035))

	bladeSpan := math.Max(bladeR-hubR*0.75, bladeR*0.4)
	bladeChord := mvntClamp(2*math.Pi*bladeR*0.52/float64(bladeCount)*0.62, bladeR*0.14, bladeR*0.42)
	bladeThick := mvntClamp(bladeR*0.026, 0.005, 0.025)

	baseRad := angleDeg * math.Pi / 180.0
	pitchRad := pitchDeg * math.Pi / 180.0
	cosP := math.Cos(pitchRad)
	sinP := math.Sin(pitchRad)

	for i := 0; i < bladeCount; i++ {
		ang := baseRad + float64(i)*2*math.Pi/float64(bladeCount)
		cosA := math.Cos(ang)
		sinA := math.Sin(ang)

		radial := mvntAdd(mvntScale(u0, cosA), mvntScale(v0, sinA))
		tangent := mvntAdd(mvntScale(u0, -sinA), mvntScale(v0, cosA))

		// Pitch the blade chord around the radial axis.
		chordDir := mvntAdd(mvntScale(tangent, cosP), mvntScale(ax, sinP))
		thickDir := mvntAdd(mvntScale(tangent, -sinP), mvntScale(ax, cosP))

		midR := hubR*0.75 + bladeSpan*0.5
		bCenter := mvntAdd(center, mvntScale(radial, midR))
		trim.AddOrientedBox(bCenter, radial, chordDir, thickDir, bladeSpan, bladeChord, bladeThick)
	}
}

// mvntMeshBuf accumulates indexed triangle geometry with outward unit normals and clean UVs.
type mvntMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mvntMeshBuf) AddVertex(p, n [3]float64, uv [2]float64) uint32 {
	idx := uint32(len(b.positions))
	nn := mvntNormalize(n)
	b.positions = append(b.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.normals = append(b.normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (b *mvntMeshBuf) AddQuad(p0, p1, p2, p3, n [3]float64, uvScaleU, uvScaleV float64) {
	if uvScaleU <= 0 {
		uvScaleU = 1
	}
	if uvScaleV <= 0 {
		uvScaleV = 1
	}
	i0 := b.AddVertex(p0, n, [2]float64{0, 0})
	i1 := b.AddVertex(p1, n, [2]float64{uvScaleU, 0})
	i2 := b.AddVertex(p2, n, [2]float64{uvScaleU, uvScaleV})
	i3 := b.AddVertex(p3, n, [2]float64{0, uvScaleV})
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mvntMeshBuf) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddOrientedBox(
		[3]float64{cx, cy, cz},
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx, sy, sz,
	)
}

func (b *mvntMeshBuf) AddOrientedBox(center, right, up, fwd [3]float64, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	rx := mvntNormalize(right)
	ry := mvntNormalize(up)
	rz := mvntNormalize(fwd)
	// Ensure right-handed orthonormal basis so all 6 faces have outward CCW winding.
	if mvntDot(mvntCross(rx, ry), rz) < 0 {
		rz = mvntScale(rz, -1)
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(ax, ay, az float64) [3]float64 {
		return [3]float64{
			center[0] + rx[0]*ax + ry[0]*ay + rz[0]*az,
			center[1] + rx[1]*ax + ry[1]*ay + rz[1]*az,
			center[2] + rx[2]*ax + ry[2]*ay + rz[2]*az,
		}
	}

	// +Z face
	b.AddQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), rz, sx, sy)
	// -Z face
	b.AddQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), mvntScale(rz, -1), sx, sy)
	// +X face
	b.AddQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), rx, sz, sy)
	// -X face
	b.AddQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), mvntScale(rx, -1), sz, sy)
	// +Y face
	b.AddQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), ry, sx, sz)
	// -Y face
	b.AddQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), mvntScale(ry, -1), sx, sz)
}

func (b *mvntMeshBuf) AddCylinder(center, axis [3]float64, radius, length float64, segs int, capBottom, capTop bool) {
	if radius <= 0 || length <= 0 || segs < 3 {
		return
	}
	ax := mvntNormalize(axis)
	ref := [3]float64{1, 0, 0}
	if math.Abs(mvntDot(ax, ref)) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	u := mvntNormalize(mvntCross(ax, ref))
	v := mvntCross(ax, u)

	halfL := length * 0.5
	botCenter := mvntAdd(center, mvntScale(ax, -halfL))
	topCenter := mvntAdd(center, mvntScale(ax, halfL))

	ringPt := func(c [3]float64, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mvntAdd(mvntScale(u, ca), mvntScale(v, sa))
		p := mvntAdd(c, mvntScale(n, radius))
		return p, n
	}

	// Side wall.
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		p00, n0 := ringPt(botCenter, a0)
		p10, n1 := ringPt(botCenter, a1)
		p11, _ := ringPt(topCenter, a1)
		p01, _ := ringPt(topCenter, a0)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i0 := b.AddVertex(p00, n0, [2]float64{u0, 0})
		i1 := b.AddVertex(p10, n1, [2]float64{u1, 0})
		i2 := b.AddVertex(p11, n1, [2]float64{u1, 1})
		i3 := b.AddVertex(p01, n0, [2]float64{u0, 1})
		b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
	}

	// Top cap (+axis).
	if capTop {
		cIdx := b.AddVertex(topCenter, ax, [2]float64{0.5, 0.5})
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2 * math.Pi / float64(segs)
			p0, _ := ringPt(topCenter, a0)
			p1, _ := ringPt(topCenter, a1)
			i0 := b.AddVertex(p0, ax, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
			i1 := b.AddVertex(p1, ax, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
			b.indices = append(b.indices, cIdx, i0, i1)
		}
	}

	// Bottom cap (-axis).
	if capBottom {
		negAx := mvntScale(ax, -1)
		cIdx := b.AddVertex(botCenter, negAx, [2]float64{0.5, 0.5})
		for i := 0; i < segs; i++ {
			a0 := float64(i) * 2 * math.Pi / float64(segs)
			a1 := float64(i+1) * 2 * math.Pi / float64(segs)
			p0, _ := ringPt(botCenter, a0)
			p1, _ := ringPt(botCenter, a1)
			i0 := b.AddVertex(p0, negAx, [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
			i1 := b.AddVertex(p1, negAx, [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
			b.indices = append(b.indices, cIdx, i1, i0)
		}
	}
}

func (b *mvntMeshBuf) AddTube(center, axis [3]float64, rInner, rOuter, length float64, segs int) {
	if rOuter <= rInner || rInner <= 0 || length <= 0 || segs < 3 {
		return
	}
	ax := mvntNormalize(axis)
	ref := [3]float64{1, 0, 0}
	if math.Abs(mvntDot(ax, ref)) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	u := mvntNormalize(mvntCross(ax, ref))
	v := mvntCross(ax, u)

	halfL := length * 0.5
	botCenter := mvntAdd(center, mvntScale(ax, -halfL))
	topCenter := mvntAdd(center, mvntScale(ax, halfL))
	negAx := mvntScale(ax, -1)

	ringPt := func(c [3]float64, r, ang float64) ([3]float64, [3]float64) {
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mvntAdd(mvntScale(u, ca), mvntScale(v, sa))
		return mvntAdd(c, mvntScale(n, r)), n
	}

	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		ob0, n0 := ringPt(botCenter, rOuter, a0)
		ob1, n1 := ringPt(botCenter, rOuter, a1)
		ot0, _ := ringPt(topCenter, rOuter, a0)
		ot1, _ := ringPt(topCenter, rOuter, a1)

		ib0, _ := ringPt(botCenter, rInner, a0)
		ib1, _ := ringPt(botCenter, rInner, a1)
		it0, _ := ringPt(topCenter, rInner, a0)
		it1, _ := ringPt(topCenter, rInner, a1)

		// Outer wall (+radial).
		i0 := b.AddVertex(ob0, n0, [2]float64{u0, 0})
		i1 := b.AddVertex(ob1, n1, [2]float64{u1, 0})
		i2 := b.AddVertex(ot1, n1, [2]float64{u1, 1})
		i3 := b.AddVertex(ot0, n0, [2]float64{u0, 1})
		b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)

		// Inner wall (-radial, reversed winding).
		in0 := mvntScale(n0, -1)
		in1 := mvntScale(n1, -1)
		j0 := b.AddVertex(ib1, in1, [2]float64{u1, 0})
		j1 := b.AddVertex(ib0, in0, [2]float64{u0, 0})
		j2 := b.AddVertex(it0, in0, [2]float64{u0, 1})
		j3 := b.AddVertex(it1, in1, [2]float64{u1, 1})
		b.indices = append(b.indices, j0, j1, j2, j0, j2, j3)

		// Top annular cap (+axis).
		k0 := b.AddVertex(it0, ax, [2]float64{u0, 0})
		k1 := b.AddVertex(ot0, ax, [2]float64{u0, 1})
		k2 := b.AddVertex(ot1, ax, [2]float64{u1, 1})
		k3 := b.AddVertex(it1, ax, [2]float64{u1, 0})
		b.indices = append(b.indices, k0, k1, k2, k0, k2, k3)

		// Bottom annular cap (-axis).
		m0 := b.AddVertex(ob0, negAx, [2]float64{u0, 1})
		m1 := b.AddVertex(ib0, negAx, [2]float64{u0, 0})
		m2 := b.AddVertex(ib1, negAx, [2]float64{u1, 0})
		m3 := b.AddVertex(ob1, negAx, [2]float64{u1, 1})
		b.indices = append(b.indices, m0, m1, m2, m0, m2, m3)
	}
}

func (b *mvntMeshBuf) addHexBolt(basePos, normal [3]float64, radius, height float64) {
	ax := mvntNormalize(normal)
	center := mvntAdd(basePos, mvntScale(ax, height*0.5))
	b.AddCylinder(center, ax, radius, height, 6, true, true)
}

func mvntGroundBuffers(bufs ...*mvntMeshBuf) {
	minY := math.Inf(1)
	for _, buf := range bufs {
		for _, p := range buf.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || minY == 0 {
		return
	}
	dy := float32(-minY)
	for _, buf := range bufs {
		for i := range buf.positions {
			buf.positions[i].Y += dy
		}
	}
}

func mvntAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mvntScale(v [3]float64, s float64) [3]float64 {
	return [3]float64{v[0] * s, v[1] * s, v[2] * s}
}

func mvntDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mvntCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mvntNormalize(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mvntClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mvntClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mvntComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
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

func mvntCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-6 {
		return 0
	}
	return v
}

func mvntCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mvntCleanZero(v[0]), mvntCleanZero(v[1]), mvntCleanZero(v[2])}
}

func mvntIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mvntParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mvntSRGBToLinear(float64(r) / 255.0),
		mvntSRGBToLinear(float64(g) / 255.0),
		mvntSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mvntSRGBToLinear(c float64) float64 {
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

func mvntWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshvent-*.tmp")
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
