package authormeshbathtub

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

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
	mantStyleYagi      = "yagi"
	mantStyleCell      = "cell"
	mantStyleMilitary  = "military"
	mantStyleBroadcast = "broadcast"
	mantStyleSciFi     = "scifi"

	mantDefaultStyle    = mantStyleYagi
	mantDefaultElements = 6

	mantMinHeight   = 0.8
	mantMaxHeight   = 60.0
	mantMinElements = 3
	mantMaxElements = 12
)

// MeshAntennaOptions configures BuildMeshAntenna and WriteMeshAntennaGLB.
type MeshAntennaOptions struct {
	// Style selects the antenna archetype: yagi, cell, military, broadcast, or scifi (default yagi).
	Style string
	// Height is the overall antenna mast height in meters; <= 0 uses the style default
	// (3.5m for yagi/military, 10.0m for cell/broadcast, 6.0m for scifi).
	Height float64
	// Elements is the number of Yagi cross-rods, cellular sector panels, military counterpoise
	// radials, broadcast dipole bays, or sci-fi emitter rings (3..12, default 6).
	Elements int
	// Lit illuminates the top aviation/signal beacon light with an emissive PBR material (default true).
	Lit bool
	// MastColor overrides the primary mast/truss material sRGB #RRGGBB hex color (empty uses style default).
	MastColor string
	// PanelColor overrides the panel/radome/secondary material sRGB #RRGGBB hex color (empty uses style default).
	PanelColor string
	// GlowColor overrides the beacon/signal light material sRGB #RRGGBB hex color (empty uses style default).
	GlowColor string
}

// DefaultMeshAntennaOptions returns the default procedural antenna generator options.
func DefaultMeshAntennaOptions() MeshAntennaOptions {
	return MeshAntennaOptions{
		Style:    mantDefaultStyle,
		Height:   0,
		Elements: mantDefaultElements,
		Lit:      true,
	}
}

// DefaultMeshAntennaHeight returns the default overall height in meters for a given style.
func DefaultMeshAntennaHeight(style string) float64 {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case mantStyleCell, mantStyleBroadcast:
		return 10.0
	case mantStyleSciFi:
		return 6.0
	default: // yagi, military
		return 3.5
	}
}

// MeshAntennaStyles returns the supported antenna styles in canonical order.
func MeshAntennaStyles() []string {
	return []string{
		mantStyleYagi,
		mantStyleCell,
		mantStyleMilitary,
		mantStyleBroadcast,
		mantStyleSciFi,
	}
}

// MeshAntennaReport summarizes a BuildMeshAntenna or WriteMeshAntennaGLB run.
type MeshAntennaReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Height     float64    `json:"height"`
	Elements   int        `json:"elements"`
	Lit        bool       `json:"lit"`
	MastColor  string     `json:"mastColor"`
	PanelColor string     `json:"panelColor"`
	GlowColor  string     `json:"glowColor"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
	Bytes      int        `json:"bytes,omitempty"`
}

type mantPalette struct {
	mastName       string
	mastHex        string
	mastMetallic   float32
	mastRoughness  float32
	panelName      string
	panelHex       string
	panelMetallic  float32
	panelRoughness float32
	glowName       string
	glowHex        string
	glowMetallic   float32
	glowRoughness  float32
	glowIntensity  float32
}

type mantNormalizedOpts struct {
	style    string
	height   float64
	elements int
	lit      bool
	mastHex  string
	panelHex string
	glowHex  string
	mastLin  math3d.Vec4
	panelLin math3d.Vec4
	glowLin  math3d.Vec4
	palette  mantPalette
}

func mantPaletteForStyle(style string) mantPalette {
	switch style {
	case mantStyleCell:
		return mantPalette{
			mastName: "antenna_cell_mast", mastHex: "#7e8790", mastMetallic: 0.85, mastRoughness: 0.42,
			panelName: "antenna_cell_radome", panelHex: "#e4e8ec", panelMetallic: 0.05, panelRoughness: 0.48,
			glowName: "antenna_cell_beacon", glowHex: "#ff2a20", glowMetallic: 0.10, glowRoughness: 0.18, glowIntensity: 1.5,
		}
	case mantStyleMilitary:
		return mantPalette{
			mastName: "antenna_mil_mast", mastHex: "#4b5542", mastMetallic: 0.45, mastRoughness: 0.62,
			panelName: "antenna_mil_housing", panelHex: "#2b302a", panelMetallic: 0.20, panelRoughness: 0.68,
			glowName: "antenna_mil_beacon", glowHex: "#ff9d1c", glowMetallic: 0.10, glowRoughness: 0.22, glowIntensity: 1.35,
		}
	case mantStyleBroadcast:
		return mantPalette{
			mastName: "antenna_bcast_red", mastHex: "#c82820", mastMetallic: 0.35, mastRoughness: 0.45,
			panelName: "antenna_bcast_white", panelHex: "#eceff2", panelMetallic: 0.30, panelRoughness: 0.45,
			glowName: "antenna_bcast_beacon", glowHex: "#ff2418", glowMetallic: 0.10, glowRoughness: 0.16, glowIntensity: 1.6,
		}
	case mantStyleSciFi:
		return mantPalette{
			mastName: "antenna_scifi_hull", mastHex: "#2e3540", mastMetallic: 0.88, mastRoughness: 0.28,
			panelName: "antenna_scifi_emitter", panelHex: "#b8c4d0", panelMetallic: 0.72, panelRoughness: 0.32,
			glowName: "antenna_scifi_pulse", glowHex: "#20e4ff", glowMetallic: 0.15, glowRoughness: 0.14, glowIntensity: 1.7,
		}
	default: // yagi
		return mantPalette{
			mastName: "antenna_yagi_steel", mastHex: "#8d969f", mastMetallic: 0.88, mastRoughness: 0.36,
			panelName: "antenna_yagi_junction", panelHex: "#2e3338", panelMetallic: 0.15, panelRoughness: 0.65,
			glowName: "antenna_yagi_beacon", glowHex: "#ff3b2f", glowMetallic: 0.10, glowRoughness: 0.22, glowIntensity: 1.4,
		}
	}
}

func mantNormalizeOptions(opts MeshAntennaOptions) (mantNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mantDefaultStyle
	}
	switch style {
	case mantStyleYagi, mantStyleCell, mantStyleMilitary, mantStyleBroadcast, mantStyleSciFi:
	default:
		return mantNormalizedOpts{}, fmt.Errorf("gen mesh antenna: unsupported style %q (want yagi, cell, military, broadcast, or scifi)", opts.Style)
	}

	height := opts.Height
	if height == 0 {
		height = DefaultMeshAntennaHeight(style)
	}
	if !mantIsFinite(height) || height < mantMinHeight || height > mantMaxHeight {
		return mantNormalizedOpts{}, fmt.Errorf("gen mesh antenna: height must be in [%.1f, %.1f], got %v", mantMinHeight, mantMaxHeight, opts.Height)
	}

	elements := opts.Elements
	if elements == 0 {
		elements = mantDefaultElements
	}
	if elements < mantMinElements || elements > mantMaxElements {
		return mantNormalizedOpts{}, fmt.Errorf("gen mesh antenna: elements must be in [%d, %d], got %d", mantMinElements, mantMaxElements, opts.Elements)
	}

	pal := mantPaletteForStyle(style)

	mastHex := strings.TrimSpace(opts.MastColor)
	if mastHex == "" {
		mastHex = pal.mastHex
	}
	mastLin, mastNormHex, err := mantParseHexColor(mastHex)
	if err != nil {
		return mantNormalizedOpts{}, diag.Usagef("-mast-color: %v", err)
	}

	panelHex := strings.TrimSpace(opts.PanelColor)
	if panelHex == "" {
		panelHex = pal.panelHex
	}
	panelLin, panelNormHex, err := mantParseHexColor(panelHex)
	if err != nil {
		return mantNormalizedOpts{}, diag.Usagef("-panel-color: %v", err)
	}

	glowHex := strings.TrimSpace(opts.GlowColor)
	if glowHex == "" {
		glowHex = pal.glowHex
	}
	glowLin, glowNormHex, err := mantParseHexColor(glowHex)
	if err != nil {
		return mantNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	return mantNormalizedOpts{
		style:    style,
		height:   height,
		elements: elements,
		lit:      opts.Lit,
		mastHex:  mastNormHex,
		panelHex: panelNormHex,
		glowHex:  glowNormHex,
		mastLin:  mastLin,
		panelLin: panelLin,
		glowLin:  glowLin,
		palette:  pal,
	}, nil
}

// BuildMeshAntenna constructs a deterministic procedural antenna scene model according to opts.
func BuildMeshAntenna(opts MeshAntennaOptions) (*scenemodel.Built, MeshAntennaReport, error) {
	cfg, err := mantNormalizeOptions(opts)
	if err != nil {
		return nil, MeshAntennaReport{}, err
	}

	mastB := &mantBuilder{}
	panelB := &mantBuilder{}
	glowB := &mantBuilder{}

	switch cfg.style {
	case mantStyleYagi:
		mantBuildYagi(cfg, mastB, panelB, glowB)
	case mantStyleCell:
		mantBuildCell(cfg, mastB, panelB, glowB)
	case mantStyleMilitary:
		mantBuildMilitary(cfg, mastB, panelB, glowB)
	case mantStyleBroadcast:
		mantBuildBroadcast(cfg, mastB, panelB, glowB)
	case mantStyleSciFi:
		mantBuildSciFi(cfg, mastB, panelB, glowB)
	}

	builders := []*mantBuilder{mastB, panelB, glowB}
	bmin, bmax := mantGroundAndFitHeight(builders, cfg.height)

	pal := cfg.palette
	mastMat := scenemodel.Material{
		Name:      pal.mastName,
		BaseColor: cfg.mastLin,
		Metallic:  pal.mastMetallic,
		Roughness: pal.mastRoughness,
	}
	panelMat := scenemodel.Material{
		Name:      pal.panelName,
		BaseColor: cfg.panelLin,
		Metallic:  pal.panelMetallic,
		Roughness: pal.panelRoughness,
	}

	glowBase := cfg.glowLin
	var glowEmissive math3d.Vec3
	if cfg.lit {
		glowEmissive = math3d.Vec3{
			X: cfg.glowLin.X * pal.glowIntensity,
			Y: cfg.glowLin.Y * pal.glowIntensity,
			Z: cfg.glowLin.Z * pal.glowIntensity,
		}
	} else {
		glowBase = math3d.Vec4{
			X: cfg.glowLin.X * 0.45,
			Y: cfg.glowLin.Y * 0.45,
			Z: cfg.glowLin.Z * 0.45,
			W: 1.0,
		}
	}
	glowMat := scenemodel.Material{
		Name:      pal.glowName,
		BaseColor: glowBase,
		Metallic:  pal.glowMetallic,
		Roughness: pal.glowRoughness,
		Emissive:  glowEmissive,
	}

	matDefs := []struct {
		buf *mantBuilder
		mat scenemodel.Material
	}{
		{buf: mastB, mat: mastMat},
		{buf: panelB, mat: panelMat},
		{buf: glowB, mat: glowMat},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	totalVerts := 0
	totalTris := 0

	for _, md := range matDefs {
		if len(md.buf.pos) == 0 {
			continue
		}
		mesh := md.buf.ToMesh()
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material:   md.mat,
		})
		matNames = append(matNames, md.mat.Name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	root := scene3d.NewNode("root")
	nodeName := "antenna_" + cfg.style
	node := scene3d.NewNode(nodeName)
	_ = root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshAntennaReport{
		Style:      cfg.style,
		Height:     cfg.height,
		Elements:   cfg.elements,
		Lit:        cfg.lit,
		MastColor:  cfg.mastHex,
		PanelColor: cfg.panelHex,
		GlowColor:  cfg.glowHex,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		Materials:  matNames,
		BoundsMin:  bmin,
		BoundsMax:  bmax,
	}
	return built, rep, nil
}

// WriteMeshAntennaGLB builds a procedural antenna GLB and writes it to outPath.
func WriteMeshAntennaGLB(outPath string, opts MeshAntennaOptions) (MeshAntennaReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshAntennaReport{}, fmt.Errorf("gen mesh antenna: output path is required")
	}
	built, rep, err := BuildMeshAntenna(opts)
	if err != nil {
		return MeshAntennaReport{}, err
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshAntennaReport{}, fmt.Errorf("gen mesh antenna: export glb: %w", err)
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return MeshAntennaReport{}, fmt.Errorf("gen mesh antenna: create output dir: %w", err)
		}
	}
	if err := os.WriteFile(outPath, glb, 0o644); err != nil {
		return MeshAntennaReport{}, fmt.Errorf("gen mesh antenna: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	rep.Bytes = len(glb)
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Yagi-Uda Rooftop TV Aerial
// ---------------------------------------------------------------------------

func mantBuildYagi(cfg mantNormalizedOpts, mastB, panelB, glowB *mantBuilder) {
	h := cfg.height
	mastR := math.Max(0.022, h*0.009)
	tripodTopY := h * 0.25
	tripodSpread := h * 0.21
	legR := mastR * 0.72

	// Tripod roof mount with 3 splayed legs, bolted roof foot plates, and cross-braces.
	hubPos := mantV3{0, tripodTopY, 0}
	mastB.AddCylinder(mantV3{0, tripodTopY - h*0.025, 0}, mantV3{0, tripodTopY + h*0.025, 0}, mastR*1.8, mastR*1.8, 10, true, true)
	footPts := make([]mantV3, 3)
	midPts := make([]mantV3, 3)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		fx := math.Cos(ang) * tripodSpread
		fz := math.Sin(ang) * tripodSpread
		footPts[i] = mantV3{fx, h * 0.008, fz}
		midPts[i] = mantV3{fx * 0.52, tripodTopY * 0.48, fz * 0.52}

		mastB.AddCylinder(footPts[i], hubPos, legR, legR*0.9, 8, true, true)
		// Roof foot plate grounded at Y = 0.
		plateW := math.Max(0.09, h*0.036)
		plateH := math.Max(0.014, h*0.006)
		mastB.AddBox(fx, plateH*0.5, fz, plateW, plateH, plateW)
		// Rubber weatherpad under foot collar.
		panelB.AddBox(fx, plateH*1.25, fz, plateW*0.55, plateH*0.5, plateW*0.55)
	}
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		mastB.AddCylinder(midPts[i], midPts[j], legR*0.55, legR*0.55, 6, true, true)
	}

	// Main vertical galvanized mast.
	mastBaseY := tripodTopY * 0.55
	mastTopY := h * 0.955
	mastB.AddCylinder(mantV3{0, mastBaseY, 0}, mantV3{0, mastTopY, 0}, mastR, mastR*0.82, 10, true, true)
	// Mast clamp collars.
	mastB.AddCylinder(mantV3{0, h * 0.52, 0}, mantV3{0, h * 0.545, 0}, mastR*1.45, mastR*1.45, 10, true, true)

	// Horizontal Yagi main boom near the top along Z.
	boomY := h * 0.87
	boomLen := math.Min(h*0.62, 2.6)
	if boomLen < h*0.42 {
		boomLen = h * 0.42
	}
	boomZMin := -boomLen * 0.42
	boomZMax := boomLen * 0.58
	boomSq := math.Max(0.024, h*0.009)
	mastB.AddBox(0, boomY, (boomZMin+boomZMax)*0.5, boomSq, boomSq, boomLen)
	// Boom-to-mast U-bolt clamp.
	panelB.AddBox(0, boomY, 0, boomSq*2.1, boomSq*2.4, boomSq*2.6)

	// Graduated Yagi-Uda dipole cross-rods (elements 3..12).
	n := cfg.elements
	rodR := math.Max(0.008, h*0.0032)
	maxSpan := boomLen * 0.78
	minSpan := boomLen * 0.30
	for i := 0; i < n; i++ {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		z := boomZMin + t*(boomZMax-boomZMin)
		span := maxSpan - t*(maxSpan-minSpan)

		// Insulator clamp block on boom.
		panelB.AddBox(0, boomY, z, boomSq*1.5, boomSq*1.55, boomSq*1.35)

		if i == 0 {
			// Rearmost reflector: twin stacked vertical reflector bars for classic TV aerial look.
			offY := boomSq * 2.8
			mastB.AddCylinder(mantV3{-span * 0.5, boomY + offY, z}, mantV3{span * 0.5, boomY + offY, z}, rodR, rodR, 6, true, true)
			mastB.AddCylinder(mantV3{-span * 0.5, boomY - offY, z}, mantV3{span * 0.5, boomY - offY, z}, rodR, rodR, 6, true, true)
			mastB.AddCylinder(mantV3{0, boomY - offY, z}, mantV3{0, boomY + offY, z}, rodR*1.15, rodR*1.15, 6, true, true)
		} else if i == 1 {
			// Folded dipole driven element + weatherproof junction box.
			loopOffZ := boomLen * 0.032
			mastB.AddCylinder(mantV3{-span * 0.48, boomY, z}, mantV3{span * 0.48, boomY, z}, rodR*1.1, rodR*1.1, 6, true, true)
			mastB.AddCylinder(mantV3{-span * 0.48, boomY, z + loopOffZ}, mantV3{span * 0.48, boomY, z + loopOffZ}, rodR*1.1, rodR*1.1, 6, true, true)
			mastB.AddCylinder(mantV3{-span * 0.48, boomY, z}, mantV3{-span * 0.48, boomY, z + loopOffZ}, rodR*1.1, rodR*1.1, 6, true, true)
			mastB.AddCylinder(mantV3{span * 0.48, boomY, z}, mantV3{span * 0.48, boomY, z + loopOffZ}, rodR*1.1, rodR*1.1, 6, true, true)

			// Junction box mounted under the driven dipole.
			jBoxW := math.Max(0.08, h*0.032)
			jBoxH := math.Max(0.065, h*0.026)
			jBoxD := math.Max(0.09, h*0.036)
			panelB.AddBox(0, boomY-boomSq*0.5-jBoxH*0.5, z+loopOffZ*0.5, jBoxW, jBoxH, jBoxD)
			// Coaxial lead-in cable running down the mast.
			panelB.AddCylinder(mantV3{mastR * 1.25, boomY - jBoxH, z * 0.25}, mantV3{mastR * 1.25, tripodTopY, 0}, rodR*0.75, rodR*0.75, 6, true, true)
		} else {
			// Director rod tapering forward.
			mastB.AddCylinder(mantV3{-span * 0.5, boomY, z}, mantV3{span * 0.5, boomY, z}, rodR, rodR, 6, true, true)
		}
	}

	// Lower secondary FM/VHF cross-dipole for richer urban rooftop silhouette.
	subY := h * 0.70
	subSpan := maxSpan * 0.62
	panelB.AddBox(0, subY, 0, boomSq*1.9, boomSq*1.9, boomSq*1.9)
	mastB.AddCylinder(mantV3{-subSpan * 0.5, subY, 0}, mantV3{subSpan * 0.5, subY, 0}, rodR*1.05, rodR*1.05, 6, true, true)

	// Top finial & compact status/obstruction beacon cap.
	beaconR := math.Max(0.028, h*0.011)
	mastB.AddCylinder(mantV3{0, mastTopY, 0}, mantV3{0, h - beaconR*1.6, 0}, mastR*0.65, mastR*0.55, 8, true, true)
	glowB.AddSphere(0, h-beaconR, 0, beaconR, beaconR*1.1, beaconR, 10, 8)
}

// ---------------------------------------------------------------------------
// Style 2: Urban Cellular Monopole Tower
// ---------------------------------------------------------------------------

func mantBuildCell(cfg mantNormalizedOpts, mastB, panelB, glowB *mantBuilder) {
	h := cfg.height
	baseR := h * 0.036
	topR := h * 0.015

	// Octagonal concrete/steel anchor base flange + radial gusset ribs.
	flangeH := h * 0.025
	mastB.AddCylinder(mantV3{0, 0, 0}, mantV3{0, flangeH, 0}, baseR*1.95, baseR*1.85, 8, true, true)
	for i := 0; i < 6; i++ {
		ang := float64(i) * 2.0 * math.Pi / 6.0
		dir := mantV3{math.Cos(ang), 0, math.Sin(ang)}
		right := mantV3{-dir.z, 0, dir.x}
		center := mantV3{dir.x * baseR * 1.32, flangeH + baseR*0.65, dir.z * baseR * 1.32}
		mastB.AddOrientedBox(center, right, mantV3{0, 1, 0}, dir, baseR*0.18, baseR*1.3, baseR*0.95)
	}

	// Tapered steel monopole pole.
	poleTopY := h * 0.945
	mastB.AddCylinder(mantV3{0, flangeH, 0}, mantV3{0, poleTopY, 0}, baseR, topR, 12, true, true)

	// Side coaxial feeder cable bundle + equipment cabinet near base.
	cabW := baseR * 1.4
	cabH := h * 0.075
	panelB.AddBox(baseR*1.35, flangeH+cabH*0.5, 0, cabW, cabH, cabW*0.85)
	panelB.AddCylinder(mantV3{baseR * 1.08, flangeH + cabH, 0}, mantV3{topR * 1.25, h * 0.80, 0}, baseR*0.14, topR*0.24, 6, true, true)

	// Distribute sector panels: up to 6 on primary upper platform; extras on secondary lower tier.
	primaryCount := cfg.elements
	secondaryCount := 0
	if primaryCount > 6 {
		secondaryCount = primaryCount - 6
		primaryCount = 6
	}

	mantAddCellPlatform(mastB, panelB, h, h*0.82, primaryCount, 0)
	if secondaryCount > 0 {
		mantAddCellPlatform(mastB, panelB, h, h*0.67, secondaryCount, math.Pi/float64(primaryCount))
	}

	// Lightning rod & glowing red aviation obstruction beacon at apex.
	beaconBaseY := poleTopY
	mastB.AddCylinder(mantV3{0, beaconBaseY, 0}, mantV3{0, beaconBaseY + h*0.022, 0}, topR*1.3, topR*1.1, 10, true, true)
	beaconR := math.Max(0.06, h*0.016)
	beaconY := h - beaconR*1.05
	mastB.AddCylinder(mantV3{0, beaconBaseY + h*0.022, 0}, mantV3{0, beaconY - beaconR*0.6, 0}, topR*0.55, topR*0.45, 8, true, true)
	glowB.AddSphere(0, beaconY, 0, beaconR, beaconR*1.15, beaconR, 12, 8)
	// Protective ring around beacon.
	mastB.addPrismRing(beaconY-beaconR*0.35, beaconR*1.2, beaconR*1.45, beaconR*0.22, 8)
}

func mantAddCellPlatform(mastB, panelB *mantBuilder, h, y float64, count int, phase float64) {
	platR := h * 0.095
	armR := h * 0.0075
	ringH := h * 0.011

	// Collar + circular mounting platform ring.
	mastB.AddCylinder(mantV3{0, y - ringH*1.4, 0}, mantV3{0, y + ringH*1.4, 0}, h*0.026, h*0.026, 10, true, true)
	mastB.addPrismRing(y, platR-h*0.012, platR, ringH, 12)
	mastB.addPrismRing(y+h*0.052, platR-h*0.007, platR, ringH*0.65, 12)

	// Radial standoff arms.
	armCount := count
	if armCount < 3 {
		armCount = 3
	}
	for i := 0; i < armCount; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(armCount)
		px := math.Cos(ang) * platR
		pz := math.Sin(ang) * platR
		mastB.AddCylinder(mantV3{0, y, 0}, mantV3{px, y, pz}, armR, armR, 6, true, true)
		mastB.AddCylinder(mantV3{px * 0.96, y, pz * 0.96}, mantV3{px * 0.96, y + h*0.052, pz * 0.96}, armR*0.7, armR*0.7, 6, true, true)
	}

	// Sector panel radome antennas mounted radially around the platform.
	panelW := h * 0.032
	panelH := h * 0.135
	panelD := h * 0.016
	tilt := 0.07 // slight mechanical downtilt
	for i := 0; i < count; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(count)
		dir := mantV3{math.Cos(ang), 0, math.Sin(ang)}
		right := mantV3{-dir.z, 0, dir.x}
		// Slightly tilted outward normal & up axis.
		fwd := mantNormalize(mantV3{dir.x * math.Cos(tilt), -math.Sin(tilt), dir.z * math.Cos(tilt)})
		up := mantNormalize(mantCross(right, fwd))

		dist := platR + panelD*1.4
		center := mantV3{dir.x * dist, y + h*0.028, dir.z * dist}
		panelB.AddOrientedBox(center, right, up, fwd, panelW, panelH, panelD)

		// Upper & lower steel mounting brackets.
		for _, dy := range []float64{-panelH * 0.30, panelH * 0.30} {
			p0 := mantV3{dir.x * platR * 0.95, y + h*0.028 + dy, dir.z * platR * 0.95}
			p1 := mantV3{dir.x * (dist - panelD*0.4), y + h*0.028 + dy, dir.z * (dist - panelD*0.4)}
			mastB.AddCylinder(p0, p1, armR*0.65, armR*0.65, 6, true, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Military Telescopic Whip Comms Mast
// ---------------------------------------------------------------------------

func mantBuildMilitary(cfg mantNormalizedOpts, mastB, panelB, glowB *mantBuilder) {
	h := cfg.height
	hubY := h * 0.27
	legSpread := h * 0.25
	legR := math.Max(0.016, h*0.0075)

	// Splayed tactical tripod legs with ground pads + outer guy-wire stakes.
	mastB.AddCylinder(mantV3{0, hubY - h*0.024, 0}, mantV3{0, hubY + h*0.024, 0}, legR*2.4, legR*2.2, 8, true, true)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		fx := math.Cos(ang) * legSpread
		fz := math.Sin(ang) * legSpread
		mastB.AddCylinder(mantV3{fx, h * 0.012, fz}, mantV3{0, hubY, 0}, legR, legR*0.9, 8, true, true)
		// Foot pad grounded at Y = 0.
		padW := math.Max(0.075, h*0.032)
		padH := math.Max(0.018, h*0.008)
		panelB.AddBox(fx, padH*0.5, fz, padW, padH, padW)

		// Tensioned guy-wire strut from mid-mast down to outer ground stake.
		sx := math.Cos(ang+math.Pi/3.0) * legSpread * 1.48
		sz := math.Sin(ang+math.Pi/3.0) * legSpread * 1.48
		mastB.AddCylinder(mantV3{sx, 0, sz}, mantV3{sx, h * 0.045, sz}, legR*0.55, legR*0.35, 6, true, true)
		mastB.AddCylinder(mantV3{sx, h * 0.035, sz}, mantV3{0, h * 0.62, 0}, legR*0.24, legR*0.24, 5, true, true)
	}

	// Telescopic stepped mast sections with cam-lock collars.
	r1 := math.Max(0.026, h*0.011)
	r2 := r1 * 0.78
	r3 := r1 * 0.56
	mastB.AddCylinder(mantV3{0, h * 0.14, 0}, mantV3{0, h * 0.44, 0}, r1, r1, 10, true, true)
	panelB.AddCylinder(mantV3{0, h * 0.425, 0}, mantV3{0, h * 0.455, 0}, r1*1.32, r1*1.32, 10, true, true)
	mastB.AddCylinder(mantV3{0, h * 0.44, 0}, mantV3{0, h * 0.64, 0}, r2, r2, 10, true, true)
	panelB.AddCylinder(mantV3{0, h * 0.625, 0}, mantV3{0, h * 0.655, 0}, r2*1.35, r2*1.35, 10, true, true)
	mastB.AddCylinder(mantV3{0, h * 0.64, 0}, mantV3{0, h * 0.78, 0}, r3, r3*0.85, 8, true, true)

	// Ruggedized tactical comms transceiver box strapped to lower mast.
	boxW := math.Max(0.24, h*0.095)
	boxH := math.Max(0.28, h*0.115)
	boxD := math.Max(0.16, h*0.065)
	boxY := hubY + boxH*0.25
	boxZ := r1 + boxD*0.52
	panelB.AddBox(0, boxY, boxZ, boxW, boxH, boxD)
	// Olive armor frame / protective bumper ribs on transceiver box.
	mastB.AddBox(0, boxY+boxH*0.44, boxZ, boxW*1.08, boxH*0.14, boxD*1.08)
	mastB.AddBox(0, boxY-boxH*0.44, boxZ, boxW*1.08, boxH*0.14, boxD*1.08)
	// Side carry handles.
	mastB.AddBox(boxW*0.54, boxY, boxZ, boxW*0.08, boxH*0.42, boxD*0.32)
	mastB.AddBox(-boxW*0.54, boxY, boxZ, boxW*0.08, boxH*0.42, boxD*0.32)
	// Glowing tactical status indicator LED on transceiver face.
	ledR := math.Max(0.012, h*0.005)
	glowB.AddSphere(boxW*0.28, boxY+boxH*0.22, boxZ+boxD*0.52, ledR, ledR, ledR*0.6, 8, 6)

	// Helical loading coil around the mid-upper mast.
	coilY0 := h * 0.52
	coilH := h * 0.085
	coilTurns := 6
	coilOuter := r2 * 2.15
	coilInner := r2 * 1.15
	for i := 0; i < coilTurns; i++ {
		ty := coilY0 + (float64(i)+0.5)*(coilH/float64(coilTurns))
		panelB.addPrismRing(ty, coilInner, coilOuter, coilH/float64(coilTurns)*0.62, 10)
	}

	// Radial ground-plane counterpoise whip rods (elements 3..12) splayed downward from upper hub.
	radialHubY := h * 0.745
	panelB.AddCylinder(mantV3{0, radialHubY - h*0.016, 0}, mantV3{0, radialHubY + h*0.016, 0}, r3*2.1, r3*1.9, 8, true, true)
	radialLen := h * 0.16
	radialR := math.Max(0.005, h*0.0022)
	downAngle := 36.0 * math.Pi / 180.0
	for i := 0; i < cfg.elements; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(cfg.elements)
		ex := math.Cos(ang) * radialLen * math.Cos(downAngle)
		ey := radialHubY - radialLen*math.Sin(downAngle)
		ez := math.Sin(ang) * radialLen * math.Cos(downAngle)
		mastB.AddCylinder(mantV3{0, radialHubY, 0}, mantV3{ex, ey, ez}, radialR*1.2, radialR*0.65, 6, true, true)
	}

	// Flexible upper whip antenna rod + amber/red tactical marker tip.
	whipR0 := math.Max(0.008, r3*0.58)
	whipR1 := whipR0 * 0.45
	tipR := math.Max(0.022, h*0.009)
	mastB.AddCylinder(mantV3{0, h * 0.78, 0}, mantV3{0, h - tipR*1.5, 0}, whipR0, whipR1, 8, true, true)
	glowB.AddSphere(0, h-tipR, 0, tipR, tipR, tipR, 10, 8)
}

// ---------------------------------------------------------------------------
// Style 4: Tall Red-and-White Striped Open-Truss Broadcast Spire
// ---------------------------------------------------------------------------

func mantBuildBroadcast(cfg mantNormalizedOpts, mastB, panelB, glowB *mantBuilder) {
	h := cfg.height
	trussTopY := h * 0.80
	baseR := h * 0.13
	topR := h * 0.032
	legR := math.Max(0.024, h*0.0075)
	braceR := legR * 0.58

	// 3 foundation piers grounded at Y = 0.
	pierH := h * 0.022
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
		px := math.Cos(ang) * baseR
		pz := math.Sin(ang) * baseR
		panelB.AddCylinder(mantV3{px, 0, pz}, mantV3{px, pierH, pz}, legR*2.8, legR*2.4, 8, true, true)
	}

	// 6 vertical alternating red (mastB) and white (panelB) aviation-striped truss bays.
	bays := 6
	bayH := (trussTopY - pierH) / float64(bays)
	for b := 0; b < bays; b++ {
		y0 := pierH + float64(b)*bayH
		y1 := y0 + bayH
		t0 := float64(b) / float64(bays)
		t1 := float64(b+1) / float64(bays)
		r0 := baseR*(1-t0) + topR*t0
		r1 := baseR*(1-t1) + topR*t1

		buf := mastB // red
		if b%2 == 1 {
			buf = panelB // white
		}

		p0 := make([]mantV3, 3)
		p1 := make([]mantV3, 3)
		for i := 0; i < 3; i++ {
			ang := float64(i)*2.0*math.Pi/3.0 + math.Pi/6.0
			p0[i] = mantV3{math.Cos(ang) * r0, y0, math.Sin(ang) * r0}
			p1[i] = mantV3{math.Cos(ang) * r1, y1, math.Sin(ang) * r1}
			// Corner leg segment.
			buf.AddCylinder(p0[i], p1[i], legR, legR*0.95, 6, true, true)
		}
		for i := 0; i < 3; i++ {
			j := (i + 1) % 3
			// Horizontal top girt.
			buf.AddCylinder(p1[i], p1[j], braceR, braceR, 5, true, true)
			// X-bracing diagonals on each triangular face.
			buf.AddCylinder(p0[i], p1[j], braceR*0.85, braceR*0.85, 5, true, true)
			buf.AddCylinder(p0[j], p1[i], braceR*0.85, braceR*0.85, 5, true, true)
		}
	}

	// Central upper broadcast spine mast rising from 0.62*H to 0.95*H.
	spineR := topR * 0.62
	mastB.AddCylinder(mantV3{0, h * 0.62, 0}, mantV3{0, h * 0.95, 0}, spineR, spineR*0.72, 10, true, true)
	// Crown maintenance collar at trussTopY.
	panelB.addPrismRing(trussTopY, topR*0.65, topR*1.22, h*0.012, 6)

	// Stacked FM/TV dipole bays (elements 3..12) along upper spine.
	dipStartY := h * 0.68
	dipEndY := h * 0.93
	dipSpan := h * 0.068
	dipR := math.Max(0.010, h*0.0032)
	for i := 0; i < cfg.elements; i++ {
		t := 0.5
		if cfg.elements > 1 {
			t = float64(i) / float64(cfg.elements-1)
		}
		y := dipStartY + t*(dipEndY-dipStartY)
		// Alternate dipole orientation by 90 degrees for omnidirectional circular polarization.
		ang := 0.0
		if i%2 == 1 {
			ang = math.Pi * 0.5
		}
		dx := math.Cos(ang)
		dz := math.Sin(ang)
		armDist := dipSpan * (1.0 - t*0.25)
		wingH := h * 0.018

		// Stand-off feed arm + vertical batwing/folded dipole loop.
		for _, sign := range []float64{-1.0, 1.0} {
			pIn := mantV3{0, y, 0}
			pOut := mantV3{dx * sign * armDist, y, dz * sign * armDist}
			panelB.AddCylinder(pIn, pOut, dipR, dipR, 5, true, true)
			panelB.AddCylinder(
				mantV3{pOut.x, y - wingH, pOut.z},
				mantV3{pOut.x, y + wingH, pOut.z},
				dipR*1.1, dipR*1.1, 6, true, true,
			)
		}
	}

	// Top high-intensity red aviation warning beacon.
	beaconR := math.Max(0.065, h*0.017)
	beaconY := h - beaconR*1.1
	mastB.AddCylinder(mantV3{0, h * 0.95, 0}, mantV3{0, beaconY - beaconR*0.5, 0}, spineR*0.95, spineR*0.7, 8, true, true)
	glowB.AddSphere(0, beaconY, 0, beaconR, beaconR*1.2, beaconR, 12, 8)
	// Aviation beacon housing collar.
	panelB.AddCylinder(mantV3{0, beaconY - beaconR*0.75, 0}, mantV3{0, beaconY - beaconR*0.35, 0}, beaconR*1.15, beaconR*1.05, 10, true, true)
}

// ---------------------------------------------------------------------------
// Style 5: Sci-Fi Orbital-Uplink Relay Pylon
// ---------------------------------------------------------------------------

func mantBuildSciFi(cfg mantNormalizedOpts, mastB, panelB, glowB *mantBuilder) {
	h := cfg.height
	baseR := h * 0.145
	spireTopY := h * 0.90

	// Heavy hexagonal armored pedestal base grounded at Y = 0.
	pedH := h * 0.075
	mastB.AddCylinder(mantV3{0, 0, 0}, mantV3{0, pedH, 0}, baseR, baseR*0.86, 6, true, true)
	panelB.AddCylinder(mantV3{0, pedH, 0}, mantV3{0, pedH * 1.35, 0}, baseR*0.80, baseR*0.66, 6, true, true)

	// 3 angular buttress fins rising from the base into the central spire.
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		dir := mantV3{math.Cos(ang), 0, math.Sin(ang)}
		right := mantV3{-dir.z, 0, dir.x}

		// Sloped buttress fin.
		p0 := mantV3{dir.x * baseR * 0.92, pedH * 0.5, dir.z * baseR * 0.92}
		p1 := mantV3{dir.x * baseR * 0.28, h * 0.42, dir.z * baseR * 0.28}
		mastB.AddCylinder(p0, p1, h*0.022, h*0.012, 6, true, true)

		// Vertical sweeping stabilizer blade along the spire.
		bladeCenter := mantV3{dir.x * h * 0.052, h * 0.52, dir.z * h * 0.052}
		mastB.AddOrientedBox(bladeCenter, right, mantV3{0, 1, 0}, dir, h*0.014, h*0.64, h*0.058)
		// Composite armor outer edge trim.
		trimCenter := mantV3{dir.x * h * 0.078, h * 0.54, dir.z * h * 0.078}
		panelB.AddOrientedBox(trimCenter, right, mantV3{0, 1, 0}, dir, h*0.010, h*0.56, h*0.014)

		// Vertical glowing energy channel strip inlaid along the spine.
		stripCenter := mantV3{dir.x * h * 0.036, h * 0.55, dir.z * h * 0.036}
		glowB.AddOrientedBox(stripCenter, right, mantV3{0, 1, 0}, dir, h*0.008, h*0.58, h*0.008)
	}

	// Faceted central hexagonal pylon spine.
	mastB.AddCylinder(mantV3{0, pedH * 1.2, 0}, mantV3{0, spireTopY, 0}, baseR*0.44, baseR*0.18, 6, true, true)

	// Stacked hexagonal emitter rings (elements 3..12) tapering upward.
	ringStartY := h * 0.34
	ringEndY := h * 0.85
	ringH := math.Min(h*0.024, (ringEndY-ringStartY)/float64(cfg.elements)*0.48)
	for i := 0; i < cfg.elements; i++ {
		t := 0.5
		if cfg.elements > 1 {
			t = float64(i) / float64(cfg.elements-1)
		}
		y := ringStartY + t*(ringEndY-ringStartY)
		outerR := h * (0.135 - t*0.058)
		innerR := outerR * 0.78

		// Outer composite armor hex ring.
		panelB.addPrismRing(y, innerR, outerR, ringH, 6)
		// Inner glowing signal conduit ring.
		glowB.addPrismRing(y, innerR*0.88, innerR*1.01, ringH*0.55, 6)

		// 3 radial struts connecting ring to central spine.
		for s := 0; s < 3; s++ {
			ang := float64(s)*2.0*math.Pi/3.0 + math.Pi/3.0
			px := math.Cos(ang) * innerR
			pz := math.Sin(ang) * innerR
			mastB.AddCylinder(mantV3{0, y, 0}, mantV3{px, y, pz}, ringH*0.32, ringH*0.28, 6, true, true)
		}
	}

	// Apex glowing orbital-uplink signal pulse core framed by 3 emitter prongs.
	coreR := math.Max(0.06, h*0.032)
	coreY := h - coreR*1.65
	glowB.AddSphere(0, coreY, 0, coreR, coreR*1.45, coreR, 8, 6)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		pBot := mantV3{math.Cos(ang) * h * 0.042, spireTopY - h*0.02, math.Sin(ang) * h * 0.042}
		pTop := mantV3{math.Cos(ang) * h * 0.028, h, math.Sin(ang) * h * 0.028}
		panelB.AddCylinder(pBot, pTop, h*0.009, h*0.004, 6, true, true)
	}
}

// ---------------------------------------------------------------------------
// Geometry Builder & Math Helpers
// ---------------------------------------------------------------------------

type mantV3 struct {
	x, y, z float64
}

func mantAdd(a, b mantV3) mantV3 { return mantV3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mantSub(a, b mantV3) mantV3 { return mantV3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mantScale(a mantV3, s float64) mantV3 {
	return mantV3{a.x * s, a.y * s, a.z * s}
}

func mantCross(a, b mantV3) mantV3 {
	return mantV3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mantLen(a mantV3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mantNormalize(a mantV3) mantV3 {
	l := mantLen(a)
	if l < 1e-12 {
		return mantV3{0, 1, 0}
	}
	return mantV3{a.x / l, a.y / l, a.z / l}
}

type mantBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mantBuilder) AddVert(p, n mantV3, u, v float64) uint32 {
	nn := mantNormalize(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mantBuilder) AddTri(i0, i1, i2 uint32) {
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mantBuilder) AddQuad(p0, p1, p2, p3, n mantV3, u0, v0, u1, v1 float64) {
	i0 := b.AddVert(p0, n, u0, v0)
	i1 := b.AddVert(p1, n, u1, v0)
	i2 := b.AddVert(p2, n, u1, v1)
	i3 := b.AddVert(p3, n, u0, v1)
	b.AddTri(i0, i1, i2)
	b.AddTri(i0, i2, i3)
}

func (b *mantBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddOrientedBox(mantV3{cx, cy, cz}, mantV3{1, 0, 0}, mantV3{0, 1, 0}, mantV3{0, 0, 1}, sx, sy, sz)
}

func (b *mantBuilder) AddOrientedBox(center, right, up, fwd mantV3, sx, sy, sz float64) {
	r := mantNormalize(right)
	u := mantNormalize(up)
	f := mantNormalize(fwd)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	corner := func(dx, dy, dz float64) mantV3 {
		return mantAdd(center, mantAdd(mantScale(r, dx), mantAdd(mantScale(u, dy), mantScale(f, dz))))
	}

	// +Z (front)
	b.AddQuad(corner(-hx, -hy, hz), corner(hx, -hy, hz), corner(hx, hy, hz), corner(-hx, hy, hz), f, 0, 0, 1, 1)
	// -Z (back)
	b.AddQuad(corner(hx, -hy, -hz), corner(-hx, -hy, -hz), corner(-hx, hy, -hz), corner(hx, hy, -hz), mantScale(f, -1), 0, 0, 1, 1)
	// +X (right)
	b.AddQuad(corner(hx, -hy, hz), corner(hx, -hy, -hz), corner(hx, hy, -hz), corner(hx, hy, hz), r, 0, 0, 1, 1)
	// -X (left)
	b.AddQuad(corner(-hx, -hy, -hz), corner(-hx, -hy, hz), corner(-hx, hy, hz), corner(-hx, hy, -hz), mantScale(r, -1), 0, 0, 1, 1)
	// +Y (top)
	b.AddQuad(corner(-hx, hy, hz), corner(hx, hy, hz), corner(hx, hy, -hz), corner(-hx, hy, -hz), u, 0, 0, 1, 1)
	// -Y (bottom)
	b.AddQuad(corner(-hx, -hy, -hz), corner(hx, -hy, -hz), corner(hx, -hy, hz), corner(-hx, -hy, hz), mantScale(u, -1), 0, 0, 1, 1)
}

func (b *mantBuilder) AddCylinder(p0, p1 mantV3, r0, r1 float64, segs int, capBottom, capTop bool) {
	axis := mantSub(p1, p0)
	length := mantLen(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	up := mantScale(axis, 1.0/length)
	ref := mantV3{1, 0, 0}
	if math.Abs(up.x) > 0.9 {
		ref = mantV3{0, 0, 1}
	}
	t1 := mantNormalize(mantCross(up, ref))
	t2 := mantNormalize(mantCross(up, t1))

	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		radial := mantAdd(mantScale(t1, c), mantScale(t2, s))
		nrm := mantNormalize(mantAdd(radial, mantScale(up, slope)))

		v0 := mantAdd(p0, mantScale(radial, r0))
		v1 := mantAdd(p1, mantScale(radial, r1))
		ring0[i] = b.AddVert(v0, nrm, u, 0)
		ring1[i] = b.AddVert(v1, nrm, u, 1)
	}
	for i := 0; i < segs; i++ {
		b.AddTri(ring0[i], ring0[i+1], ring1[i+1])
		b.AddTri(ring0[i], ring1[i+1], ring1[i])
	}

	if capBottom && r0 > 1e-7 {
		dn := mantScale(up, -1)
		cIdx := b.AddVert(p0, dn, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(ang), math.Sin(ang)
			radial := mantAdd(mantScale(t1, c), mantScale(t2, s))
			capVerts[i] = b.AddVert(mantAdd(p0, mantScale(radial, r0)), dn, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.AddTri(cIdx, capVerts[next], capVerts[i])
		}
	}
	if capTop && r1 > 1e-7 {
		cIdx := b.AddVert(p1, up, 0.5, 0.5)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(ang), math.Sin(ang)
			radial := mantAdd(mantScale(t1, c), mantScale(t2, s))
			capVerts[i] = b.AddVert(mantAdd(p1, mantScale(radial, r1)), up, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			b.AddTri(cIdx, capVerts[i], capVerts[next])
		}
	}
}

func (b *mantBuilder) addPrismRing(cy, rInner, rOuter, height float64, sides int) {
	if sides < 3 || rOuter <= rInner || height <= 0 {
		return
	}
	y0 := cy - height*0.5
	y1 := cy + height*0.5
	for i := 0; i < sides; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(sides)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(sides)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := mantV3{c0 * rOuter, y0, s0 * rOuter}
		o10 := mantV3{c1 * rOuter, y0, s1 * rOuter}
		o11 := mantV3{c1 * rOuter, y1, s1 * rOuter}
		o01 := mantV3{c0 * rOuter, y1, s0 * rOuter}

		i00 := mantV3{c0 * rInner, y0, s0 * rInner}
		i10 := mantV3{c1 * rInner, y0, s1 * rInner}
		i11 := mantV3{c1 * rInner, y1, s1 * rInner}
		i01 := mantV3{c0 * rInner, y1, s0 * rInner}

		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)

		midAng := (a0 + a1) * 0.5
		nOut := mantV3{math.Cos(midAng), 0, math.Sin(midAng)}
		nIn := mantScale(nOut, -1)

		// Outer face (CCW outward)
		b.AddQuad(o10, o00, o01, o11, nOut, u0, 0, u1, 1)
		// Inner face (CCW inward toward center)
		b.AddQuad(i00, i10, i11, i01, nIn, u0, 0, u1, 1)
		// Top face
		b.AddQuad(i01, i11, o11, o01, mantV3{0, 1, 0}, u0, 0, u1, 1)
		// Bottom face
		b.AddQuad(o00, o10, i10, i00, mantV3{0, -1, 0}, u0, 0, u1, 1)
	}
}

func (b *mantBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 || vSegs < 3 {
		return
	}
	grid := make([][]uint32, vSegs+1)
	for iv := 0; iv <= vSegs; iv++ {
		v := float64(iv) / float64(vSegs)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, uSegs+1)
		for iu := 0; iu <= uSegs; iu++ {
			u := float64(iu) / float64(uSegs)
			theta := u * 2.0 * math.Pi
			sinT, cosT := math.Sin(theta), math.Cos(theta)

			nx := sinP * cosT
			ny := cosP
			nz := sinP * sinT
			p := mantV3{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			n := mantNormalize(mantV3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)})
			row[iu] = b.AddVert(p, n, u, v)
		}
		grid[iv] = row
	}
	for iv := 0; iv < vSegs; iv++ {
		for iu := 0; iu < uSegs; iu++ {
			a := grid[iv][iu]
			b0 := grid[iv+1][iu]
			c := grid[iv+1][iu+1]
			d := grid[iv][iu+1]
			if iv != 0 {
				b.AddTri(a, d, b0)
			}
			if iv != vSegs-1 {
				b.AddTri(d, c, b0)
			}
		}
	}
}

func (b *mantBuilder) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.FaceOutward(b.pos, b.nrm, b.idx),
	})
}

func mantGroundAndFitHeight(builders []*mantBuilder, targetHeight float64) ([3]float64, [3]float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range builders {
		for _, p := range b.pos {
			py := float64(p.Y)
			if py < minY {
				minY = py
			}
			if py > maxY {
				maxY = py
			}
		}
	}
	if math.IsInf(minY, 0) || math.IsInf(maxY, 0) {
		return [3]float64{}, [3]float64{}
	}
	spanY := maxY - minY
	scale := 1.0
	if spanY > 1e-6 && targetHeight > 0 {
		scale = targetHeight / spanY
	}

	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, b := range builders {
		for i := range b.pos {
			x := float64(b.pos[i].X) * scale
			y := (float64(b.pos[i].Y) - minY) * scale
			z := float64(b.pos[i].Z) * scale
			if math.Abs(y) < 1e-7 {
				y = 0
			}
			b.pos[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}

			if x < bmin[0] {
				bmin[0] = x
			}
			if y < bmin[1] {
				bmin[1] = y
			}
			if z < bmin[2] {
				bmin[2] = z
			}
			if x > bmax[0] {
				bmax[0] = x
			}
			if y > bmax[1] {
				bmax[1] = y
			}
			if z > bmax[2] {
				bmax[2] = z
			}
		}
	}
	return bmin, bmax
}

func mantIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mantSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mantParseHexColor(raw string) (math3d.Vec4, string, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") {
		return math3d.Vec4{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	hex := s[1:]
	if len(hex) != 6 {
		return math3d.Vec4{}, "", fmt.Errorf("expected 6 hex digits in #RRGGBB, got %q", raw)
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return math3d.Vec4{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return math3d.Vec4{
		X: mantSRGBToLinear(r),
		Y: mantSRGBToLinear(g),
		Z: mantSRGBToLinear(b),
		W: 1.0,
	}, "#" + strings.ToLower(hex), nil
}
