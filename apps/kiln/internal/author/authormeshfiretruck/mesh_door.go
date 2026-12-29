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
	mdorDefaultStyle         = "panel"
	mdorDefaultWidth         = 1.2
	mdorDefaultHeight        = 2.2
	mdorDefaultDepth         = 0.2
	mdorDefaultOpenAngle     = 0.0
	mdorDefaultColor         = "#7a5236"
	mdorDefaultFrameColor    = "#4a3525"
	mdorDefaultHardwareColor = "#c8a858"

	// The scifi style is a painted bulkhead door with cyan status strips.
	mdorSciFiColor         = "#8d99a6"
	mdorSciFiFrameColor    = "#4b5560"
	mdorSciFiHardwareColor = "#22d3ee"

	mdorMinOpenAngle = -120.0
	mdorMaxOpenAngle = 120.0
)

// MeshDoorOptions configures BuildMeshDoor and WriteMeshDoorGLB.
type MeshDoorOptions struct {
	Style        string
	Width        float64
	Height       float64
	Depth        float64
	OpenAngle    float64
	IncludeFrame bool
	// Color, FrameColor and HardwareColor are #RRGGBB hex; empty uses the style's own color.
	Color         string
	FrameColor    string
	HardwareColor string
}

// DefaultMeshDoorOptions returns the default modular doorway and door generator options.
func DefaultMeshDoorOptions() MeshDoorOptions {
	return MeshDoorOptions{
		Style:        mdorDefaultStyle,
		Width:        mdorDefaultWidth,
		Height:       mdorDefaultHeight,
		Depth:        mdorDefaultDepth,
		OpenAngle:    mdorDefaultOpenAngle,
		IncludeFrame: true,
	}
}

// MeshDoorReport summarizes a BuildMeshDoor or WriteMeshDoorGLB run.
type MeshDoorReport struct {
	Output       string     `json:"output,omitempty"`
	Style        string     `json:"style"`
	Width        float64    `json:"width"`
	Height       float64    `json:"height"`
	Depth        float64    `json:"depth"`
	OpenAngle    float64    `json:"openAngle"`
	IncludeFrame bool       `json:"includeFrame"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mdorNormalizedOpts struct {
	style         string
	width         float64
	height        float64
	depth         float64
	openAngle     float64
	includeFrame  bool
	color         [3]float64
	frameColor    [3]float64
	hardwareColor [3]float64
}

func mdorNormalizeOptions(opts MeshDoorOptions) (mdorNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdorDefaultStyle
	}
	switch style {
	case "panel", "dungeon", "double", "scifi", "gate":
	default:
		return mdorNormalizedOpts{}, fmt.Errorf("gen mesh door: unsupported style %q (want panel, dungeon, double, scifi, or gate)", opts.Style)
	}

	if !mdorIsFinite(opts.Width) || opts.Width <= 0 {
		return mdorNormalizedOpts{}, fmt.Errorf("gen mesh door: width must be finite and > 0, got %v", opts.Width)
	}
	if !mdorIsFinite(opts.Height) || opts.Height <= 0 {
		return mdorNormalizedOpts{}, fmt.Errorf("gen mesh door: height must be finite and > 0, got %v", opts.Height)
	}
	if !mdorIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mdorNormalizedOpts{}, fmt.Errorf("gen mesh door: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mdorIsFinite(opts.OpenAngle) || opts.OpenAngle < mdorMinOpenAngle || opts.OpenAngle > mdorMaxOpenAngle {
		return mdorNormalizedOpts{}, fmt.Errorf("gen mesh door: open-angle must be in [%.0f, %.0f], got %v", mdorMinOpenAngle, mdorMaxOpenAngle, opts.OpenAngle)
	}

	defColor, defFrame, defHardware := mdorDefaultColor, mdorDefaultFrameColor, mdorDefaultHardwareColor
	if style == "scifi" {
		defColor, defFrame, defHardware = mdorSciFiColor, mdorSciFiFrameColor, mdorSciFiHardwareColor
	}
	rawColor := strings.TrimSpace(opts.Color)
	if rawColor == "" {
		rawColor = defColor
	}
	colorLin, err := mdorParseHexRGBLinear(rawColor)
	if err != nil {
		return mdorNormalizedOpts{}, diag.Usagef("-leaf-color: %v", err)
	}

	rawFrame := strings.TrimSpace(opts.FrameColor)
	if rawFrame == "" {
		rawFrame = defFrame
	}
	frameLin, err := mdorParseHexRGBLinear(rawFrame)
	if err != nil {
		return mdorNormalizedOpts{}, diag.Usagef("-frame-color: %v", err)
	}

	rawHardware := strings.TrimSpace(opts.HardwareColor)
	if rawHardware == "" {
		rawHardware = defHardware
	}
	hwLin, err := mdorParseHexRGBLinear(rawHardware)
	if err != nil {
		return mdorNormalizedOpts{}, diag.Usagef("-hardware-color: %v", err)
	}

	return mdorNormalizedOpts{
		style:         style,
		width:         opts.Width,
		height:        opts.Height,
		depth:         opts.Depth,
		openAngle:     opts.OpenAngle,
		includeFrame:  opts.IncludeFrame,
		color:         colorLin,
		frameColor:    frameLin,
		hardwareColor: hwLin,
	}, nil
}

// BuildMeshDoor constructs a deterministic modular game doorway and interactive door scene model.
func BuildMeshDoor(opts MeshDoorOptions) (*scenemodel.Built, MeshDoorReport, error) {
	cfg, err := mdorNormalizeOptions(opts)
	if err != nil {
		return nil, MeshDoorReport{}, err
	}

	var frameMesh, doorMesh, hwMesh mdorMeshBuilder

	switch cfg.style {
	case "panel":
		mdorBuildPanel(cfg, &frameMesh, &doorMesh, &hwMesh)
	case "dungeon":
		mdorBuildDungeon(cfg, &frameMesh, &doorMesh, &hwMesh)
	case "double":
		mdorBuildDouble(cfg, &frameMesh, &doorMesh, &hwMesh)
	case "scifi":
		mdorBuildSciFi(cfg, &frameMesh, &doorMesh, &hwMesh)
	case "gate":
		mdorBuildGate(cfg, &frameMesh, &doorMesh, &hwMesh)
	}

	frameMat, doorMat, hwMat := mdorBuildMaterials(cfg)

	type mdorSubEntry struct {
		mb  *mdorMeshBuilder
		mat scenemodel.Material
	}
	entries := make([]mdorSubEntry, 0, 3)
	if cfg.includeFrame && len(frameMesh.positions) > 0 {
		entries = append(entries, mdorSubEntry{mb: &frameMesh, mat: frameMat})
	}
	if len(doorMesh.positions) > 0 {
		entries = append(entries, mdorSubEntry{mb: &doorMesh, mat: doorMat})
	}
	if len(hwMesh.positions) > 0 {
		entries = append(entries, mdorSubEntry{mb: &hwMesh, mat: hwMat})
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	totalVerts := 0
	totalTris := 0
	hasBounds := false
	var bMin, bMax [3]float64

	for i, e := range entries {
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: e.mb.positions,
			Normals:   e.mb.normals,
			UVs:       e.mb.uvs,
			Indices:   e.mb.indices,
		})
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     uint32(i),
			MaterialID: uint32(i),
			Material:   e.mat,
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(e.mb.indices) / 3
		pMin, pMax := mdorComputeBounds(e.mb.positions)
		if !hasBounds {
			bMin, bMax = pMin, pMax
			hasBounds = true
		} else {
			for axis := 0; axis < 3; axis++ {
				if pMin[axis] < bMin[axis] {
					bMin[axis] = pMin[axis]
				}
				if pMax[axis] > bMax[axis] {
					bMax[axis] = pMax[axis]
				}
			}
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("door")
	if err := root.AddChild(node); err != nil {
		return nil, MeshDoorReport{}, fmt.Errorf("gen mesh door: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"door": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "door",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshDoorReport{
		Style:        cfg.style,
		Width:        cfg.width,
		Height:       cfg.height,
		Depth:        cfg.depth,
		OpenAngle:    cfg.openAngle,
		IncludeFrame: cfg.includeFrame,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mdorCleanVec3(bMin),
		BoundsMax:    mdorCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshDoorGLB generates a modular door mesh and writes it atomically to outPath.
func WriteMeshDoorGLB(outPath string, opts MeshDoorOptions) (MeshDoorReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshDoorReport{}, errors.New("gen mesh door: output path is required")
	}

	built, rep, err := BuildMeshDoor(opts)
	if err != nil {
		return MeshDoorReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshDoorReport{}, fmt.Errorf("gen mesh door: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDoorReport{}, fmt.Errorf("gen mesh door: mkdir: %w", err)
	}
	if err := mdorWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDoorReport{}, fmt.Errorf("gen mesh door: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mdorBuildMaterials(cfg mdorNormalizedOpts) (frameMat, doorMat, hwMat scenemodel.Material) {
	frameMat = scenemodel.Material{
		Name: "frame",
		BaseColor: math3d.Vec4{
			X: float32(cfg.frameColor[0]),
			Y: float32(cfg.frameColor[1]),
			Z: float32(cfg.frameColor[2]),
			W: 1.0,
		},
		Metallic:  0.0,
		Roughness: 0.65,
	}
	doorMat = scenemodel.Material{
		Name: "door",
		BaseColor: math3d.Vec4{
			X: float32(cfg.color[0]),
			Y: float32(cfg.color[1]),
			Z: float32(cfg.color[2]),
			W: 1.0,
		},
		Metallic:  0.0,
		Roughness: 0.55,
	}
	hwMat = scenemodel.Material{
		Name: "hardware",
		BaseColor: math3d.Vec4{
			X: float32(cfg.hardwareColor[0]),
			Y: float32(cfg.hardwareColor[1]),
			Z: float32(cfg.hardwareColor[2]),
			W: 1.0,
		},
		Metallic:  0.90,
		Roughness: 0.25,
	}

	switch cfg.style {
	case "dungeon":
		frameMat.Metallic = 0.15
		frameMat.Roughness = 0.85
		doorMat.Metallic = 0.0
		doorMat.Roughness = 0.78
		hwMat.Metallic = 0.85
		hwMat.Roughness = 0.45
	case "scifi":
		frameMat.Metallic = 0.75
		frameMat.Roughness = 0.35
		doorMat.Metallic = 0.80
		doorMat.Roughness = 0.30
		hwMat.Metallic = 0.25
		hwMat.Roughness = 0.20
		hwMat.Emissive = math3d.Vec3{
			X: float32(cfg.hardwareColor[0] * 1.5),
			Y: float32(cfg.hardwareColor[1] * 1.5),
			Z: float32(cfg.hardwareColor[2] * 1.5),
		}
	case "gate":
		frameMat.Metallic = 0.60
		frameMat.Roughness = 0.55
		doorMat.Metallic = 0.85
		doorMat.Roughness = 0.45
		hwMat.Metallic = 0.85
		hwMat.Roughness = 0.40
	}
	return frameMat, doorMat, hwMat
}

// mdorFrameMetrics computes consistent jamb/header dimensions and clear leaf opening.
func mdorFrameMetrics(cfg mdorNormalizedOpts) (jambW, headerH, leafW, leafH, leafD float64) {
	jambW = math.Min(cfg.width*0.09, cfg.height*0.07)
	headerH = jambW
	if cfg.includeFrame {
		leafW = cfg.width - 2*jambW
		leafH = cfg.height - headerH
	} else {
		leafW = cfg.width
		leafH = cfg.height
	}
	leafD = cfg.depth * 0.34
	return jambW, headerH, leafW, leafH, leafD
}

func mdorAddStandardFrame(frame *mdorMeshBuilder, cfg mdorNormalizedOpts, jambW, headerH float64) {
	hw := cfg.width * 0.5
	hd := cfg.depth * 0.5
	// Left jamb, right jamb, and top header.
	frame.AddBox(-hw, 0, -hd, -hw+jambW, cfg.height, hd)
	frame.AddBox(hw-jambW, 0, -hd, hw, cfg.height, hd)
	frame.AddBox(-hw+jambW, cfg.height-headerH, -hd, hw-jambW, cfg.height, hd)

	// Proud architrave casing trim on both +Z and -Z faces.
	trimT := math.Min(cfg.depth*0.12, jambW*0.35)
	trimW := jambW * 0.72
	for _, sign := range []float64{-1, 1} {
		z0 := sign * hd
		z1 := sign * (hd + trimT)
		if z0 > z1 {
			z0, z1 = z1, z0
		}
		frame.AddBox(-hw, 0, z0, -hw+trimW, cfg.height, z1)
		frame.AddBox(hw-trimW, 0, z0, hw, cfg.height, z1)
		frame.AddBox(-hw+trimW, cfg.height-trimW, z0, hw-trimW, cfg.height, z1)
	}
}

func mdorBuildPanel(cfg mdorNormalizedOpts, frame, door, hw *mdorMeshBuilder) {
	jambW, headerH, leafW, leafH, leafD := mdorFrameMetrics(cfg)
	if cfg.includeFrame {
		mdorAddStandardFrame(frame, cfg, jambW, headerH)
	}

	var leafDoor, leafHW mdorMeshBuilder
	hlw := leafW * 0.5
	hld := leafD * 0.5
	stileW := leafW * 0.14
	mullionW := leafW * 0.10
	botRailH := leafH * 0.12
	midRailH := leafH * 0.08
	topRailH := leafH * 0.10
	midY0 := leafH * 0.42
	midY1 := midY0 + midRailH

	// Recessed core slab behind the 4 panels.
	coreHalfD := hld * 0.52
	leafDoor.AddBox(-hlw, 0, -coreHalfD, hlw, leafH, coreHalfD)

	// Full-thickness outer stiles, center mullion, and rails.
	leafDoor.AddBox(-hlw, 0, -hld, -hlw+stileW, leafH, hld)
	leafDoor.AddBox(hlw-stileW, 0, -hld, hlw, leafH, hld)
	leafDoor.AddBox(-mullionW*0.5, botRailH, -hld, mullionW*0.5, leafH-topRailH, hld)
	leafDoor.AddBox(-hlw+stileW, 0, -hld, hlw-stileW, botRailH, hld)
	leafDoor.AddBox(-hlw+stileW, midY0, -hld, hlw-stileW, midY1, hld)
	leafDoor.AddBox(-hlw+stileW, leafH-topRailH, -hld, hlw-stileW, leafH, hld)

	// Four raised inner bevel panels (2 lower, 2 upper) on front and back.
	panelInsetX := stileW * 0.25
	panelInsetY := midRailH * 0.28
	panelHalfD := hld * 0.78
	colRanges := [2][2]float64{
		{-hlw + stileW + panelInsetX, -mullionW*0.5 - panelInsetX},
		{mullionW*0.5 + panelInsetX, hlw - stileW - panelInsetX},
	}
	rowRanges := [2][2]float64{
		{botRailH + panelInsetY, midY0 - panelInsetY},
		{midY1 + panelInsetY, leafH - topRailH - panelInsetY},
	}
	for _, xr := range colRanges {
		if xr[1] <= xr[0] {
			continue
		}
		for _, yr := range rowRanges {
			if yr[1] <= yr[0] {
				continue
			}
			leafDoor.AddBox(xr[0], yr[0], -panelHalfD, xr[1], yr[1], panelHalfD)
		}
	}

	// Lever handle + escutcheon plate on both +Z and -Z faces.
	handleX := hlw - stileW*0.5
	handleY := leafH * 0.46
	mdorAddLeverHandle(&leafHW, handleX, handleY, hld, stileW, leafD, -1)

	// Three barrel hinges along the left hinge edge.
	mdorAddHinges(&leafHW, -hlw, leafH, hld, leafD)

	angleRad := cfg.openAngle * math.Pi / 180.0
	leafDoor.RotateY(-hlw, 0, angleRad)
	leafHW.RotateY(-hlw, 0, angleRad)
	door.InternalAppendFrom(&leafDoor)
	hw.InternalAppendFrom(&leafHW)
}

func mdorBuildDungeon(cfg mdorNormalizedOpts, frame, door, hw *mdorMeshBuilder) {
	jambW, headerH, leafW, leafH, leafD := mdorFrameMetrics(cfg)
	if cfg.includeFrame {
		hwX := cfg.width * 0.5
		hd := cfg.depth * 0.5
		// Heavy stone/iron jamb piers and lintel.
		frame.AddBox(-hwX, 0, -hd, -hwX+jambW, cfg.height, hd)
		frame.AddBox(hwX-jambW, 0, -hd, hwX, cfg.height, hd)
		frame.AddBox(-hwX+jambW, cfg.height-headerH, -hd, hwX-jambW, cfg.height, hd)
		// Stepped keystone block at top center.
		ksW := math.Min(leafW*0.24, headerH*1.6)
		ksH := headerH * 1.15
		ksD := hd * 1.12
		frame.AddBox(-ksW*0.5, cfg.height-ksH, -ksD, ksW*0.5, cfg.height, ksD)
		// Base plinth blocks on left and right piers.
		plinthH := math.Min(cfg.height*0.10, jambW*1.6)
		plinthD := hd * 1.08
		frame.AddBox(-hwX, 0, -plinthD, -hwX+jambW*1.1, plinthH, plinthD)
		frame.AddBox(hwX-jambW*1.1, 0, -plinthD, hwX, plinthH, plinthD)
	}

	var leafDoor, leafHW mdorMeshBuilder
	hlw := leafW * 0.5
	hld := leafD * 0.58 // heavier oak slab

	// Core backing slab.
	coreD := hld * 0.72
	leafDoor.AddBox(-hlw, 0, -coreD, hlw, leafH, coreD)

	// 5 heavy vertical oak planks with narrow V-seam gaps.
	plankCount := 5
	gap := leafW * 0.008
	plankW := (leafW - float64(plankCount-1)*gap) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		x0 := -hlw + float64(i)*(plankW+gap)
		x1 := x0 + plankW
		leafDoor.AddBox(x0, 0, -hld, x1, leafH, hld)
	}

	// Three horizontal forged-iron strap bands with rivet studs on front and back.
	strapH := leafH * 0.045
	strapT := leafD * 0.16
	strapYs := [3]float64{leafH * 0.16, leafH * 0.50, leafH * 0.84}
	rivetR := strapH * 0.24
	rivetCount := 6
	for _, sy := range strapYs {
		y0 := sy - strapH*0.5
		y1 := sy + strapH*0.5
		for _, sign := range []float64{-1, 1} {
			z0 := sign * hld
			z1 := sign * (hld + strapT)
			if z0 > z1 {
				z0, z1 = z1, z0
			}
			leafHW.AddBox(-hlw, y0, z0, hlw, y1, z1)

			// Rivet studs along the strap.
			rz0 := sign * (hld + strapT)
			rz1 := sign * (hld + strapT + rivetR*0.9)
			if rz0 > rz1 {
				rz0, rz1 = rz1, rz0
			}
			for r := 0; r < rivetCount; r++ {
				t := (float64(r) + 0.5) / float64(rivetCount)
				rx := -hlw + t*leafW
				leafHW.AddCylinderZ(rx, sy, rz0, rz1, rivetR, 6)
			}
		}
	}

	// Heavy iron ring pull + mounting rosette on latch side (front and back).
	ringX := hlw - leafW*0.16
	ringY := leafH * 0.44
	plateR := math.Min(leafW*0.065, leafH*0.035)
	ringMajor := plateR * 1.15
	ringMinor := plateR * 0.24
	for _, sign := range []float64{-1, 1} {
		pz0 := sign * hld
		pz1 := sign * (hld + strapT*1.3)
		if pz0 > pz1 {
			pz0, pz1 = pz1, pz0
		}
		leafHW.AddCylinderZ(ringX, ringY, pz0, pz1, plateR, 8)
		ringZ := sign * (hld + strapT*1.3 + ringMinor*1.2)
		leafHW.AddTorusZ(ringX, ringY-ringMajor*0.55, ringZ, ringMajor, ringMinor, 12, 6)
	}

	// Heavy iron hinges on the left edge.
	mdorAddHinges(&leafHW, -hlw, leafH, hld, leafD*1.2)

	angleRad := cfg.openAngle * math.Pi / 180.0
	leafDoor.RotateY(-hlw, 0, angleRad)
	leafHW.RotateY(-hlw, 0, angleRad)
	door.InternalAppendFrom(&leafDoor)
	hw.InternalAppendFrom(&leafHW)
}

func mdorBuildDouble(cfg mdorNormalizedOpts, frame, door, hw *mdorMeshBuilder) {
	jambW, headerH, leafW, leafH, leafD := mdorFrameMetrics(cfg)
	if cfg.includeFrame {
		mdorAddStandardFrame(frame, cfg, jambW, headerH)
	}

	hlw := leafW * 0.5
	hld := leafD * 0.5
	gap := math.Min(0.008, leafW*0.01)
	singleW := (leafW - gap) * 0.5

	angleRad := cfg.openAngle * math.Pi / 180.0

	// Build left leaf (hinged at -hlw, swings by +angleRad) and right leaf (hinged at +hlw, swings by -angleRad).
	for side := 0; side < 2; side++ {
		var leafDoor, leafHW mdorMeshBuilder
		var x0, x1, hingeX, handleX, leverDir float64
		var rot float64
		stileW := singleW * 0.18
		if side == 0 {
			x0 = -hlw
			x1 = -gap * 0.5
			hingeX = -hlw
			handleX = x1 - stileW*0.55
			leverDir = -1
			rot = angleRad
		} else {
			x0 = gap * 0.5
			x1 = hlw
			hingeX = hlw
			handleX = x0 + stileW*0.55
			leverDir = 1
			rot = -angleRad
		}

		botRailH := leafH * 0.12
		midRailH := leafH * 0.08
		topRailH := leafH * 0.10
		midY0 := leafH * 0.42
		midY1 := midY0 + midRailH

		// Recessed core slab.
		coreHalfD := hld * 0.52
		leafDoor.AddBox(x0, 0, -coreHalfD, x1, leafH, coreHalfD)

		// Stiles and rails.
		leafDoor.AddBox(x0, 0, -hld, x0+stileW, leafH, hld)
		leafDoor.AddBox(x1-stileW, 0, -hld, x1, leafH, hld)
		leafDoor.AddBox(x0+stileW, 0, -hld, x1-stileW, botRailH, hld)
		leafDoor.AddBox(x0+stileW, midY0, -hld, x1-stileW, midY1, hld)
		leafDoor.AddBox(x0+stileW, leafH-topRailH, -hld, x1-stileW, leafH, hld)

		// Two vertical recessed panels per leaf.
		panelInsetX := stileW * 0.25
		panelInsetY := midRailH * 0.28
		panelHalfD := hld * 0.78
		px0 := x0 + stileW + panelInsetX
		px1 := x1 - stileW - panelInsetX
		if px1 > px0 {
			leafDoor.AddBox(px0, botRailH+panelInsetY, -panelHalfD, px1, midY0-panelInsetY, panelHalfD)
			leafDoor.AddBox(px0, midY1+panelInsetY, -panelHalfD, px1, leafH-topRailH-panelInsetY, panelHalfD)
		}

		// Handle near meeting center & hinges on outer edge.
		mdorAddLeverHandle(&leafHW, handleX, leafH*0.46, hld, stileW, leafD, leverDir)
		mdorAddHinges(&leafHW, hingeX, leafH, hld, leafD)

		leafDoor.RotateY(hingeX, 0, rot)
		leafHW.RotateY(hingeX, 0, rot)
		door.InternalAppendFrom(&leafDoor)
		hw.InternalAppendFrom(&leafHW)
	}
}

func mdorBuildSciFi(cfg mdorNormalizedOpts, frame, door, hw *mdorMeshBuilder) {
	jambW, headerH, leafW, leafH, leafD := mdorFrameMetrics(cfg)
	if cfg.includeFrame {
		hwX := cfg.width * 0.5
		hd := cfg.depth * 0.5
		// Armored bulkhead surround: jambs, overhead drive header, and grounded floor track sill.
		frame.AddBox(-hwX, 0, -hd, -hwX+jambW, cfg.height, hd)
		frame.AddBox(hwX-jambW, 0, -hd, hwX, cfg.height, hd)
		frame.AddBox(-hwX+jambW, cfg.height-headerH, -hd, hwX-jambW, cfg.height, hd)
		// Subtle beveled armored collar ribs on front/back of header and jambs.
		ribT := cfg.depth * 0.12
		ribW := jambW * 0.60
		for _, sign := range []float64{-1, 1} {
			z0 := sign * hd
			z1 := sign * (hd + ribT)
			if z0 > z1 {
				z0, z1 = z1, z0
			}
			frame.AddBox(-hwX, 0, z0, -hwX+ribW, cfg.height, z1)
			frame.AddBox(hwX-ribW, 0, z0, hwX, cfg.height, z1)
			frame.AddBox(-hwX+ribW, cfg.height-headerH*0.85, z0, hwX-ribW, cfg.height, z1)
		}
		// Header emissive status bar in hardware submesh.
		barW := leafW * 0.36
		barH := headerH * 0.24
		barY0 := cfg.height - headerH*0.5 - barH*0.5
		barY1 := barY0 + barH
		for _, sign := range []float64{-1, 1} {
			z0 := sign * (hd + ribT)
			z1 := sign * (hd + ribT + cfg.depth*0.04)
			if z0 > z1 {
				z0, z1 = z1, z0
			}
			hw.AddBox(-barW*0.5, barY0, z0, barW*0.5, barY1, z1)
		}
	}

	hlw := leafW * 0.5
	hld := leafD * 0.60
	gap := math.Min(0.008, leafW*0.01)
	singleW := (leafW - gap) * 0.5
	// Sliding offset proportional to |OpenAngle| / 90.
	slideFrac := math.Min(math.Abs(cfg.openAngle)/90.0, 1.0)
	slideDist := singleW * 0.90 * slideFrac

	for side := 0; side < 2; side++ {
		var leafDoor, leafHW mdorMeshBuilder
		var x0, x1, innerX, dir float64
		if side == 0 {
			x0 = -hlw
			x1 = -gap * 0.5
			innerX = x1
			dir = -1
		} else {
			x0 = gap * 0.5
			x1 = hlw
			innerX = x0
			dir = 1
		}

		// Main armored bulkhead slab.
		leafDoor.AddBox(x0, 0, -hld, x1, leafH, hld)

		// Chamfered/stepped armor plates on front and back (upper and lower beveled panels).
		plateInsetX := singleW * 0.14
		plateT := hld * 0.28
		px0 := x0 + plateInsetX
		px1 := x1 - plateInsetX
		if px1 > px0 {
			for _, sign := range []float64{-1, 1} {
				z0 := sign * hld
				z1 := sign * (hld + plateT)
				if z0 > z1 {
					z0, z1 = z1, z0
				}
				leafDoor.AddBox(px0, leafH*0.08, z0, px1, leafH*0.44, z1)
				leafDoor.AddBox(px0, leafH*0.56, z0, px1, leafH*0.92, z1)
			}
		}

		// Center interlocking bulkhead rib.
		ribH := leafH * 0.08
		leafDoor.AddBox(x0, leafH*0.5-ribH*0.5, -hld*1.25, x1, leafH*0.5+ribH*0.5, hld*1.25)

		// Emissive vertical status strip along the center seam on both faces.
		stripW := math.Max(singleW*0.07, 0.018)
		var sx0, sx1 float64
		if side == 0 {
			sx0 = innerX - stripW*1.6
			sx1 = innerX - stripW*0.6
		} else {
			sx0 = innerX + stripW*0.6
			sx1 = innerX + stripW*1.6
		}
		for _, sign := range []float64{-1, 1} {
			z0 := sign * (hld + plateT*0.5)
			z1 := sign * (hld + plateT*1.15)
			if z0 > z1 {
				z0, z1 = z1, z0
			}
			leafHW.AddBox(sx0, leafH*0.14, z0, sx1, leafH*0.86, z1)
		}

		leafDoor.Translate(dir*slideDist, 0, 0)
		leafHW.Translate(dir*slideDist, 0, 0)
		door.InternalAppendFrom(&leafDoor)
		hw.InternalAppendFrom(&leafHW)
	}
}

func mdorBuildGate(cfg mdorNormalizedOpts, frame, door, hw *mdorMeshBuilder) {
	jambW, headerH, leafW, leafH, leafD := mdorFrameMetrics(cfg)
	if cfg.includeFrame {
		hwX := cfg.width * 0.5
		hd := cfg.depth * 0.5
		frame.AddBox(-hwX, 0, -hd, -hwX+jambW, cfg.height, hd)
		frame.AddBox(hwX-jambW, 0, -hd, hwX, cfg.height, hd)
		frame.AddBox(-hwX+jambW, cfg.height-headerH, -hd, hwX-jambW, cfg.height, hd)
	}

	var leafDoor, leafHW mdorMeshBuilder
	hlw := leafW * 0.5
	hld := leafD * 0.42
	stileW := math.Max(leafW*0.075, 0.03)
	railH := math.Max(leafH*0.04, 0.035)

	// Gate perimeter stiles (left & right) and horizontal cross-rails (bottom, lower-mid, upper-mid, top).
	leafDoor.AddBox(-hlw, 0, -hld, -hlw+stileW, leafH, hld)
	leafDoor.AddBox(hlw-stileW, 0, -hld, hlw, leafH, hld)
	railYs := [4]float64{0, leafH * 0.34, leafH * 0.68, leafH - railH}
	for _, ry := range railYs {
		leafDoor.AddBox(-hlw+stileW, ry, -hld*0.85, hlw-stileW, ry+railH, hld*0.85)
	}

	// Evenly spaced vertical iron prison/castle bars.
	innerW := leafW - 2*stileW
	barCount := int(math.Round(innerW / 0.13))
	if barCount < 3 {
		barCount = 3
	}
	if barCount > 15 {
		barCount = 15
	}
	barR := math.Min(hld*0.55, innerW/(float64(barCount)*4.2))
	if barR < 0.006 {
		barR = 0.006
	}
	for i := 0; i < barCount; i++ {
		t := (float64(i) + 1.0) / float64(barCount+1)
		bx := -hlw + stileW + t*innerW
		leafHW.AddCylinderY(bx, railH, leafH-railH, 0, barR, 6)
	}

	// Lockbox plate + pull handle on latch side.
	lockW := stileW * 2.2
	lockH := leafH * 0.10
	lockY0 := leafH*0.46 - lockH*0.5
	lockY1 := lockY0 + lockH
	leafHW.AddBox(hlw-lockW, lockY0, -hld*1.25, hlw, lockY1, hld*1.25)

	// Barrel hinges on left stile.
	mdorAddHinges(&leafHW, -hlw, leafH, hld, leafD)

	angleRad := cfg.openAngle * math.Pi / 180.0
	leafDoor.RotateY(-hlw, 0, angleRad)
	leafHW.RotateY(-hlw, 0, angleRad)
	door.InternalAppendFrom(&leafDoor)
	hw.InternalAppendFrom(&leafHW)
}

func mdorAddLeverHandle(hw *mdorMeshBuilder, cx, cy, halfLeafD, stileW, leafD, dir float64) {
	plateW := math.Max(stileW*0.32, 0.028)
	plateH := plateW * 2.8
	plateT := math.Max(leafD*0.10, 0.006)
	spindleR := plateW * 0.24
	spindleL := math.Max(leafD*0.65, 0.032)
	leverR := plateW * 0.22
	leverL := math.Max(stileW*0.85, 0.09)

	for _, sign := range []float64{-1, 1} {
		// Escutcheon backplate.
		pz0 := sign * halfLeafD
		pz1 := sign * (halfLeafD + plateT)
		if pz0 > pz1 {
			pz0, pz1 = pz1, pz0
		}
		hw.AddBox(cx-plateW*0.5, cy-plateH*0.5, pz0, cx+plateW*0.5, cy+plateH*0.5, pz1)

		// Spindle post.
		sz0 := sign * (halfLeafD + plateT)
		sz1 := sign * (halfLeafD + plateT + spindleL)
		if sz0 > sz1 {
			sz0, sz1 = sz1, sz0
		}
		hw.AddCylinderZ(cx, cy, sz0, sz1, spindleR, 6)

		// Horizontal lever grip pointing inward (dir = -1 or +1).
		leverZ := sign * (halfLeafD + plateT + spindleL)
		lx0 := cx
		lx1 := cx + dir*leverL
		if lx0 > lx1 {
			lx0, lx1 = lx1, lx0
		}
		hw.AddCylinderX(lx0, lx1, cy, leverZ, leverR, 6)
	}
}

func mdorAddHinges(hw *mdorMeshBuilder, hingeX, leafH, halfLeafD, leafD float64) {
	barrelR := math.Max(leafD*0.14, 0.009)
	barrelH := math.Min(leafH*0.055, 0.11)
	ys := [3]float64{leafH * 0.15, leafH * 0.50, leafH * 0.85}
	for _, y := range ys {
		hw.AddCylinderY(hingeX, y-barrelH*0.5, y+barrelH*0.5, halfLeafD+barrelR*0.4, barrelR, 6)
	}
}

// mdorMeshBuilder accumulates triangle mesh geometry with exact outward normals and box UVs.
type mdorMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdorMeshBuilder) InternalAppendFrom(src *mdorMeshBuilder) {
	base := uint32(len(m.positions))
	m.positions = append(m.positions, src.positions...)
	m.normals = append(m.normals, src.normals...)
	m.uvs = append(m.uvs, src.uvs...)
	for _, idx := range src.indices {
		m.indices = append(m.indices, base+idx)
	}
}

func (m *mdorMeshBuilder) Translate(dx, dy, dz float64) {
	fx, fy, fz := float32(dx), float32(dy), float32(dz)
	for i := range m.positions {
		m.positions[i].X += fx
		m.positions[i].Y += fy
		m.positions[i].Z += fz
	}
}

// rotateY rotates positions and normals around the vertical axis (pivotX, *, pivotZ)
// so positive angleRad swings +X toward +Z while preserving right-handed outward normals.
func (m *mdorMeshBuilder) RotateY(pivotX, pivotZ, angleRad float64) {
	if math.Abs(angleRad) < 1e-12 {
		return
	}
	cosA := math.Cos(angleRad)
	sinA := math.Sin(angleRad)
	for i := range m.positions {
		dx := float64(m.positions[i].X) - pivotX
		dz := float64(m.positions[i].Z) - pivotZ
		m.positions[i].X = float32(pivotX + dx*cosA - dz*sinA)
		m.positions[i].Z = float32(pivotZ + dx*sinA + dz*cosA)

		nx := float64(m.normals[i].X)
		nz := float64(m.normals[i].Z)
		rnx := nx*cosA - nz*sinA
		rnz := nx*sinA + nz*cosA
		rnx, rny, rnz := mdorNormalize3(rnx, float64(m.normals[i].Y), rnz)
		m.normals[i] = math3d.Vec3{X: float32(rnx), Y: float32(rny), Z: float32(rnz)}
	}
}

func (m *mdorMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	base := uint32(len(m.positions))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	m.positions = append(m.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	m.normals = append(m.normals, nv, nv, nv, nv)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mdorMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0 || y1 <= y0 || z1 <= z0 {
		return
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	// +Z
	m.AddQuad(
		[3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[3]float64{0, 0, 1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// -Z
	m.AddQuad(
		[3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[3]float64{0, 0, -1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy},
	)
	// +X
	m.AddQuad(
		[3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[3]float64{1, 0, 0},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// -X
	m.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[3]float64{-1, 0, 0},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy},
	)
	// +Y
	m.AddQuad(
		[3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[3]float64{0, 1, 0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
	// -Y
	m.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[3]float64{0, -1, 0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz},
	)
}

func (m *mdorMeshBuilder) AddCylinderY(cx, y0, y1, cz, r float64, sides int) {
	if y1 <= y0 || r <= 0 || sides < 3 {
		return
	}
	h := y1 - y0
	step := (2.0 * math.Pi) / float64(sides)
	for i := 0; i < sides; i++ {
		a0 := float64(i) * step
		a1 := float64(i+1) * step
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		// Outward side quad (CCW from outside).
		p0 := [3]float64{cx + r*c0, y0, cz + r*s0}
		p1 := [3]float64{cx + r*c1, y0, cz + r*s1}
		p2 := [3]float64{cx + r*c1, y1, cz + r*s1}
		p3 := [3]float64{cx + r*c0, y1, cz + r*s0}
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		nx, ny, nz := mdorNormalize3(c0+c1, 0, s0+s1)
		// Note: for XZ circle parameterized by (cos a, sin a), as a increases clockwise in XZ when viewed from +Y,
		// p1-p0 is (-sin, 0, cos), p3-p0 is (0, h, 0); cross((p1-p0), (p3-p0)) = (-h*cos, 0, -h*sin) = inward!
		// So swap p0/p1 order: p1 -> p0 -> p3 -> p2 gives outward normal (+cos, 0, +sin).
		m.AddQuad(p1, p0, p3, p2, [3]float64{nx, ny, nz},
			[2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, h}, [2]float64{u1, h})
	}
	// Top and bottom caps.
	topCenter := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
	m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < sides; i++ {
		a := float64(i) * step
		c, s := math.Cos(a), math.Sin(a)
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx + r*c), Y: float32(y1), Z: float32(cz + r*s)})
		m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
	}
	for i := 0; i < sides; i++ {
		i0 := topCenter + 1 + uint32(i)
		i1 := topCenter + 1 + uint32((i+1)%sides)
		m.indices = append(m.indices, topCenter, i1, i0)
	}

	botCenter := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
	m.normals = append(m.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < sides; i++ {
		a := float64(i) * step
		c, s := math.Cos(a), math.Sin(a)
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx + r*c), Y: float32(y0), Z: float32(cz + r*s)})
		m.normals = append(m.normals, math3d.Vec3{X: 0, Y: -1, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
	}
	for i := 0; i < sides; i++ {
		i0 := botCenter + 1 + uint32(i)
		i1 := botCenter + 1 + uint32((i+1)%sides)
		m.indices = append(m.indices, botCenter, i0, i1)
	}
}

func (m *mdorMeshBuilder) AddCylinderZ(cx, cy, z0, z1, r float64, sides int) {
	if z1 <= z0 || r <= 0 || sides < 3 {
		return
	}
	l := z1 - z0
	step := (2.0 * math.Pi) / float64(sides)
	for i := 0; i < sides; i++ {
		a0 := float64(i) * step
		a1 := float64(i+1) * step
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p0 := [3]float64{cx + r*c0, cy + r*s0, z0}
		p1 := [3]float64{cx + r*c1, cy + r*s1, z0}
		p2 := [3]float64{cx + r*c1, cy + r*s1, z1}
		p3 := [3]float64{cx + r*c0, cy + r*s0, z1}
		nx, ny, nz := mdorNormalize3(c0+c1, s0+s1, 0)
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		m.AddQuad(p0, p1, p2, p3, [3]float64{nx, ny, nz},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
	}
	// +Z cap
	fCenter := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)})
	m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < sides; i++ {
		a := float64(i) * step
		c, s := math.Cos(a), math.Sin(a)
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx + r*c), Y: float32(cy + r*s), Z: float32(z1)})
		m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
	}
	for i := 0; i < sides; i++ {
		i0 := fCenter + 1 + uint32(i)
		i1 := fCenter + 1 + uint32((i+1)%sides)
		m.indices = append(m.indices, fCenter, i0, i1)
	}
	// -Z cap
	bCenter := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)})
	m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 0, Z: -1})
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < sides; i++ {
		a := float64(i) * step
		c, s := math.Cos(a), math.Sin(a)
		m.positions = append(m.positions, math3d.Vec3{X: float32(cx + r*c), Y: float32(cy + r*s), Z: float32(z0)})
		m.normals = append(m.normals, math3d.Vec3{X: 0, Y: 0, Z: -1})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
	}
	for i := 0; i < sides; i++ {
		i0 := bCenter + 1 + uint32(i)
		i1 := bCenter + 1 + uint32((i+1)%sides)
		m.indices = append(m.indices, bCenter, i1, i0)
	}
}

func (m *mdorMeshBuilder) AddCylinderX(x0, x1, cy, cz, r float64, sides int) {
	if x1 <= x0 || r <= 0 || sides < 3 {
		return
	}
	l := x1 - x0
	step := (2.0 * math.Pi) / float64(sides)
	for i := 0; i < sides; i++ {
		a0 := float64(i) * step
		a1 := float64(i+1) * step
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		// YZ circle: (y, z) = (cos a, sin a).
		p0 := [3]float64{x0, cy + r*c0, cz + r*s0}
		p1 := [3]float64{x0, cy + r*c1, cz + r*s1}
		p2 := [3]float64{x1, cy + r*c1, cz + r*s1}
		p3 := [3]float64{x1, cy + r*c0, cz + r*s0}
		nx, ny, nz := mdorNormalize3(0, c0+c1, s0+s1)
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		m.AddQuad(p0, p1, p2, p3, [3]float64{nx, ny, nz},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, l}, [2]float64{u0, l})
	}
	// +X cap
	rCenter := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x1), Y: float32(cy), Z: float32(cz)})
	m.normals = append(m.normals, math3d.Vec3{X: 1, Y: 0, Z: 0})
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < sides; i++ {
		a := float64(i) * step
		c, s := math.Cos(a), math.Sin(a)
		m.positions = append(m.positions, math3d.Vec3{X: float32(x1), Y: float32(cy + r*c), Z: float32(cz + r*s)})
		m.normals = append(m.normals, math3d.Vec3{X: 1, Y: 0, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
	}
	for i := 0; i < sides; i++ {
		i0 := rCenter + 1 + uint32(i)
		i1 := rCenter + 1 + uint32((i+1)%sides)
		m.indices = append(m.indices, rCenter, i0, i1)
	}
	// -X cap
	lCenter := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x0), Y: float32(cy), Z: float32(cz)})
	m.normals = append(m.normals, math3d.Vec3{X: -1, Y: 0, Z: 0})
	m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	for i := 0; i < sides; i++ {
		a := float64(i) * step
		c, s := math.Cos(a), math.Sin(a)
		m.positions = append(m.positions, math3d.Vec3{X: float32(x0), Y: float32(cy + r*c), Z: float32(cz + r*s)})
		m.normals = append(m.normals, math3d.Vec3{X: -1, Y: 0, Z: 0})
		m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
	}
	for i := 0; i < sides; i++ {
		i0 := lCenter + 1 + uint32(i)
		i1 := lCenter + 1 + uint32((i+1)%sides)
		m.indices = append(m.indices, lCenter, i1, i0)
	}
}

// addTorusZ emits a ring lying in the XY plane centered at (cx, cy, cz).
func (m *mdorMeshBuilder) AddTorusZ(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 3 || minorSegs < 3 {
		return
	}
	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			px := cx + r*ct
			py := cy + r*st
			pz := cz + minorR*sp
			nx, ny, nz := mdorNormalize3(cp*ct, cp*st, sp)
			m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i00 := base + uint32(i)*stride + uint32(j)
			i10 := i00 + stride
			i01 := i00 + 1
			i11 := i10 + 1
			m.indices = append(m.indices, i00, i10, i11, i00, i11, i01)
		}
	}
}

func mdorNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mdorComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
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

func mdorCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mdorCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdorCleanZero(v[0]), mdorCleanZero(v[1]), mdorCleanZero(v[2])}
}

func mdorIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdorParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mdorSRGBToLinear(float64(r) / 255.0),
		mdorSRGBToLinear(float64(g) / 255.0),
		mdorSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mdorSRGBToLinear(c float64) float64 {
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

func mdorWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshdoor-*.tmp")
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
