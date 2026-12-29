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
	mwrhDefaultPreset    = "logistics"
	mwrhDefaultLength    = 24.0
	mwrhDefaultWidth     = 14.0
	mwrhDefaultHeight    = 7.0
	mwrhDefaultDockBays  = 3
	mwrhDefaultRoofPitch = 22.0
	mwrhDefaultDoorOpen  = 0.0
	mwrhDefaultSegments  = 24
	mwrhDefaultSeed      = int64(1)

	mwrhMinDockBays  = 1
	mwrhMaxDockBays  = 12
	mwrhMinRoofPitch = 5.0
	mwrhMaxRoofPitch = 60.0
	mwrhMinSegments  = 8
	mwrhMaxSegments  = 64
)

// MeshWarehouseOptions configures BuildMeshWarehouse and WriteMeshWarehouseGLB.
type MeshWarehouseOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	DockBays    int
	RoofPitch   float64
	DoorOpen    float64
	Segments    int
	Seed        int64
	WallColor   string
	RoofColor   string
	DoorColor   string
	TrimColor   string
	AccentColor string
}

// DefaultMeshWarehouseOptions returns the default procedural warehouse generator options.
func DefaultMeshWarehouseOptions() MeshWarehouseOptions {
	return MeshWarehouseOptions{
		Preset:    mwrhDefaultPreset,
		Length:    mwrhDefaultLength,
		Width:     mwrhDefaultWidth,
		Height:    mwrhDefaultHeight,
		DockBays:  mwrhDefaultDockBays,
		RoofPitch: mwrhDefaultRoofPitch,
		DoorOpen:  mwrhDefaultDoorOpen,
		Segments:  mwrhDefaultSegments,
		Seed:      mwrhDefaultSeed,
	}
}

// MeshWarehouseReport summarizes a BuildMeshWarehouse or WriteMeshWarehouseGLB run.
type MeshWarehouseReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	DockBays    int        `json:"dockBays"`
	RoofPitch   float64    `json:"roofPitch"`
	DoorOpen    float64    `json:"doorOpen"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	WallColor   string     `json:"wallColor"`
	RoofColor   string     `json:"roofColor"`
	DoorColor   string     `json:"doorColor"`
	TrimColor   string     `json:"trimColor"`
	AccentColor string     `json:"accentColor"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mwrhNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	dockBays    int
	roofPitch   float64
	roofRad     float64
	doorOpen    float64
	segments    int
	seed        int64
	wallHex     string
	roofHex     string
	doorHex     string
	trimHex     string
	accentHex   string
	wallColor   [3]float64
	roofColor   [3]float64
	doorColor   [3]float64
	trimColor   [3]float64
	accentColor [3]float64
}

func mwrhDefaultColorsForPreset(preset string) (wall, roof, door, trim, accent string) {
	switch preset {
	case "brick":
		return "#944332", "#404854", "#3d342c", "#58534d", "#8eb8d6"
	case "quonset":
		return "#9aa4ad", "#7b858e", "#566068", "#6d747a", "#e5a01d"
	case "sawtooth":
		return "#8a8e91", "#4c5660", "#cfd5da", "#3c444d", "#9bc7e0"
	case "scifi":
		return "#596472", "#353e4a", "#262d36", "#83909e", "#28e4ff"
	default: // logistics
		return "#b8bfc6", "#58626c", "#d6dce0", "#6c737a", "#eab308"
	}
}

func mwrhNormalizeOptions(opts MeshWarehouseOptions) (mwrhNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwrhDefaultPreset
	}
	switch preset {
	case "logistics", "brick", "quonset", "sawtooth", "scifi":
	default:
		return mwrhNormalizedOpts{}, fmt.Errorf("gen mesh warehouse: unsupported preset %q (want logistics, brick, quonset, sawtooth, or scifi)", opts.Preset)
	}

	if !mwrhIsFinite(opts.Length) || opts.Length <= 0 {
		return mwrhNormalizedOpts{}, fmt.Errorf("gen mesh warehouse: length must be finite and > 0, got %v", opts.Length)
	}
	if !mwrhIsFinite(opts.Width) || opts.Width <= 0 {
		return mwrhNormalizedOpts{}, fmt.Errorf("gen mesh warehouse: width must be finite and > 0, got %v", opts.Width)
	}
	if !mwrhIsFinite(opts.Height) || opts.Height <= 0 {
		return mwrhNormalizedOpts{}, fmt.Errorf("gen mesh warehouse: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.DockBays < mwrhMinDockBays || opts.DockBays > mwrhMaxDockBays {
		return mwrhNormalizedOpts{}, fmt.Errorf("gen mesh warehouse: dock-bays must be in [%d, %d], got %d", mwrhMinDockBays, mwrhMaxDockBays, opts.DockBays)
	}
	if !mwrhIsFinite(opts.RoofPitch) || opts.RoofPitch < mwrhMinRoofPitch || opts.RoofPitch > mwrhMaxRoofPitch {
		return mwrhNormalizedOpts{}, fmt.Errorf("gen mesh warehouse: roof-pitch must be in [%.0f, %.0f], got %v", mwrhMinRoofPitch, mwrhMaxRoofPitch, opts.RoofPitch)
	}
	if !mwrhIsFinite(opts.DoorOpen) || opts.DoorOpen < 0 || opts.DoorOpen > 1 {
		return mwrhNormalizedOpts{}, fmt.Errorf("gen mesh warehouse: door-open must be in [0, 1], got %v", opts.DoorOpen)
	}
	if opts.Segments < mwrhMinSegments || opts.Segments > mwrhMaxSegments {
		return mwrhNormalizedOpts{}, fmt.Errorf("gen mesh warehouse: segments must be in [%d, %d], got %d", mwrhMinSegments, mwrhMaxSegments, opts.Segments)
	}

	defWall, defRoof, defDoor, defTrim, defAccent := mwrhDefaultColorsForPreset(preset)

	parseOrDefault := func(raw, def, label string) (string, [3]float64, error) {
		hexStr := strings.TrimSpace(raw)
		if hexStr == "" {
			hexStr = def
		}
		rgb, err := mwrhParseHexRGBLinear(hexStr)
		if err != nil {
			return "", [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return strings.ToLower(hexStr), rgb, nil
	}

	wallHex, wallCol, err := parseOrDefault(opts.WallColor, defWall, "wall-color")
	if err != nil {
		return mwrhNormalizedOpts{}, err
	}
	roofHex, roofCol, err := parseOrDefault(opts.RoofColor, defRoof, "roof-color")
	if err != nil {
		return mwrhNormalizedOpts{}, err
	}
	doorHex, doorCol, err := parseOrDefault(opts.DoorColor, defDoor, "door-color")
	if err != nil {
		return mwrhNormalizedOpts{}, err
	}
	trimHex, trimCol, err := parseOrDefault(opts.TrimColor, defTrim, "trim-color")
	if err != nil {
		return mwrhNormalizedOpts{}, err
	}
	accentHex, accentCol, err := parseOrDefault(opts.AccentColor, defAccent, "accent-color")
	if err != nil {
		return mwrhNormalizedOpts{}, err
	}

	return mwrhNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		dockBays:    opts.DockBays,
		roofPitch:   opts.RoofPitch,
		roofRad:     opts.RoofPitch * math.Pi / 180.0,
		doorOpen:    opts.DoorOpen,
		segments:    opts.Segments,
		seed:        opts.Seed,
		wallHex:     wallHex,
		roofHex:     roofHex,
		doorHex:     doorHex,
		trimHex:     trimHex,
		accentHex:   accentHex,
		wallColor:   wallCol,
		roofColor:   roofCol,
		doorColor:   doorCol,
		trimColor:   trimCol,
		accentColor: accentCol,
	}, nil
}

type mwrhMeshes struct {
	walls  *mwrhSubmesh
	roof   *mwrhSubmesh
	doors  *mwrhSubmesh
	trim   *mwrhSubmesh
	accent *mwrhSubmesh
}

// BuildMeshWarehouse constructs a deterministic procedural warehouse building model.
func BuildMeshWarehouse(opts MeshWarehouseOptions) (*scenemodel.Built, MeshWarehouseReport, error) {
	cfg, err := mwrhNormalizeOptions(opts)
	if err != nil {
		return nil, MeshWarehouseReport{}, err
	}

	m := &mwrhMeshes{
		walls:  &mwrhSubmesh{},
		roof:   &mwrhSubmesh{},
		doors:  &mwrhSubmesh{},
		trim:   &mwrhSubmesh{},
		accent: &mwrhSubmesh{},
	}
	rng := mwrhNewRNG(cfg.seed)

	switch cfg.preset {
	case "logistics":
		mwrhBuildLogistics(cfg, rng, m)
	case "brick":
		mwrhBuildBrick(cfg, rng, m)
	case "quonset":
		mwrhBuildQuonset(cfg, rng, m)
	case "sawtooth":
		mwrhBuildSawtooth(cfg, rng, m)
	case "scifi":
		mwrhBuildSciFi(cfg, rng, m)
	}

	wallMat, roofMat, doorMat, trimMat, accentMat := mwrhMaterialsForPreset(cfg)

	specs := []struct {
		sub *mwrhSubmesh
		mat scenemodel.Material
	}{
		{m.walls, wallMat},
		{m.roof, roofMat},
		{m.doors, doorMat},
		{m.trim, trimMat},
		{m.accent, accentMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   sp.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("warehouse")
	if err := root.AddChild(node); err != nil {
		return nil, MeshWarehouseReport{}, fmt.Errorf("gen mesh warehouse: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"warehouse": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "warehouse",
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

	rep := MeshWarehouseReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		DockBays:    cfg.dockBays,
		RoofPitch:   cfg.roofPitch,
		DoorOpen:    cfg.doorOpen,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		WallColor:   cfg.wallHex,
		RoofColor:   cfg.roofHex,
		DoorColor:   cfg.doorHex,
		TrimColor:   cfg.trimHex,
		AccentColor: cfg.accentHex,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mwrhCleanVec3(bMin),
		BoundsMax:   mwrhCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshWarehouseGLB generates a procedural warehouse building and writes it atomically to outPath.
func WriteMeshWarehouseGLB(outPath string, opts MeshWarehouseOptions) (MeshWarehouseReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshWarehouseReport{}, errors.New("gen mesh warehouse: output path is required")
	}

	built, rep, err := BuildMeshWarehouse(opts)
	if err != nil {
		return MeshWarehouseReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshWarehouseReport{}, fmt.Errorf("gen mesh warehouse: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWarehouseReport{}, fmt.Errorf("gen mesh warehouse: mkdir: %w", err)
	}
	if err := mwrhWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWarehouseReport{}, fmt.Errorf("gen mesh warehouse: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwrhMaterialsForPreset(cfg mwrhNormalizedOpts) (wall, roof, door, trim, accent scenemodel.Material) {
	wallRough, wallMetal := float32(0.56), float32(0.38)
	roofRough, roofMetal := float32(0.46), float32(0.58)
	doorRough, doorMetal := float32(0.42), float32(0.52)
	trimRough, trimMetal := float32(0.72), float32(0.24)
	accRough, accMetal := float32(0.28), float32(0.14)
	accEmissive := float32(0.12)

	switch cfg.preset {
	case "brick":
		wallRough, wallMetal = 0.84, 0.04
		roofRough, roofMetal = 0.68, 0.12
		doorRough, doorMetal = 0.66, 0.22
		trimRough, trimMetal = 0.76, 0.16
		accRough, accMetal = 0.14, 0.08
		accEmissive = 0.08
	case "quonset":
		wallRough, wallMetal = 0.36, 0.78
		roofRough, roofMetal = 0.42, 0.72
		doorRough, doorMetal = 0.48, 0.64
		trimRough, trimMetal = 0.78, 0.18
		accRough, accMetal = 0.26, 0.18
		accEmissive = 0.16
	case "sawtooth":
		wallRough, wallMetal = 0.64, 0.26
		roofRough, roofMetal = 0.50, 0.54
		doorRough, doorMetal = 0.44, 0.48
		trimRough, trimMetal = 0.46, 0.68
		accRough, accMetal = 0.12, 0.12
		accEmissive = 0.10
	case "scifi":
		wallRough, wallMetal = 0.38, 0.68
		roofRough, roofMetal = 0.34, 0.76
		doorRough, doorMetal = 0.30, 0.82
		trimRough, trimMetal = 0.42, 0.72
		accRough, accMetal = 0.18, 0.10
		accEmissive = 0.88
	}

	makeMat := func(name string, col [3]float64, rough, metal, emissive float32) scenemodel.Material {
		mat := scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(col[0]),
				Y: float32(col[1]),
				Z: float32(col[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
		if emissive > 0 {
			mat.Emissive = math3d.Vec3{
				X: float32(col[0]) * emissive,
				Y: float32(col[1]) * emissive,
				Z: float32(col[2]) * emissive,
			}
		}
		return mat
	}

	wall = makeMat("warehouse_walls", cfg.wallColor, wallRough, wallMetal, 0)
	roof = makeMat("warehouse_roof", cfg.roofColor, roofRough, roofMetal, 0)
	door = makeMat("warehouse_doors", cfg.doorColor, doorRough, doorMetal, 0)
	trim = makeMat("warehouse_trim", cfg.trimColor, trimRough, trimMetal, 0)
	accent = makeMat("warehouse_accent", cfg.accentColor, accRough, accMetal, accEmissive)
	return wall, roof, door, trim, accent
}

// =============================================================================
// Preset 1: Logistics Distribution Warehouse
// =============================================================================

func mwrhBuildLogistics(cfg mwrhNormalizedOpts, rng *mwrhRNG, m *mwrhMeshes) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	halfL := L * 0.5
	halfW := W * 0.5

	dockH := mwrhClamp(H*0.17, 0.9, 1.35)
	apronDepth := mwrhClamp(W*0.18, 1.8, 3.2)
	parapetH := mwrhClamp(H*0.09, 0.45, 0.95)
	wainscotH := dockH + mwrhClamp((H-dockH)*0.32, 1.2, 2.6)

	// 1. Raised concrete loading dock foundation plinth and front apron deck.
	m.trim.AddBoxMinMax(-halfL-0.25, 0, -halfW-0.25, halfL+0.25, dockH, halfW+apronDepth)
	// Concrete curb edging along front dock edge.
	m.trim.AddBoxMinMax(-halfL-0.30, dockH-0.16, halfW+apronDepth-0.14, halfL+0.30, dockH+0.04, halfW+apronDepth+0.08)

	// 2. Main concrete tilt-up lower wall + corrugated steel upper wall shell.
	m.trim.AddBoxMinMax(-halfL, dockH, -halfW, halfL, wainscotH, halfW)
	m.walls.AddBoxMinMax(-halfL, wainscotH, -halfW, halfL, H, halfW)

	// Corrugated steel vertical ribbing on upper walls (all 4 facades).
	ribCountX := mwrhMaxInt(8, int(L*1.3))
	ribCountZ := mwrhMaxInt(6, int(W*1.3))
	m.walls.addCorrugatedPanelZ(-halfL+0.25, halfL-0.25, wainscotH+0.05, H-0.15, halfW, 0.07, ribCountX, true)
	m.walls.addCorrugatedPanelZ(-halfL+0.25, halfL-0.25, wainscotH+0.05, H-0.15, -halfW, 0.07, ribCountX, false)
	m.walls.addCorrugatedPanelX(-halfW+0.25, halfW-0.25, wainscotH+0.05, H-0.15, halfL, 0.07, ribCountZ, true)
	m.walls.addCorrugatedPanelX(-halfW+0.25, halfW-0.25, wainscotH+0.05, H-0.15, -halfL, 0.07, ribCountZ, false)

	// Exterior structural concrete tilt-up pilasters along front/back/side walls.
	pilasterCount := mwrhMaxInt(3, cfg.dockBays+1)
	for i := 0; i <= pilasterCount; i++ {
		px := -halfL + (L*float64(i))/float64(pilasterCount)
		m.trim.AddBox(px, dockH+(H-dockH)*0.5, -halfW-0.10, 0.34, H-dockH, 0.22)
		if i == 0 || i == pilasterCount {
			m.trim.AddBox(px, dockH+(H-dockH)*0.5, halfW+0.08, 0.36, H-dockH, 0.20)
		}
	}

	// 3. Parapet walls & low-slope roof membrane deck.
	m.roof.AddBoxMinMax(-halfL-0.10, H, -halfW-0.10, halfL+0.10, H+0.18, halfW+0.10)
	pThick := 0.28
	m.walls.AddBoxMinMax(-halfL-0.12, H, halfW-pThick, halfL+0.12, H+parapetH, halfW+0.12)
	m.walls.AddBoxMinMax(-halfL-0.12, H, -halfW-0.12, halfL+0.12, H+parapetH, -halfW+pThick)
	m.walls.AddBoxMinMax(-halfL-0.12, H, -halfW, -halfL+pThick, H+parapetH, halfW)
	m.walls.AddBoxMinMax(halfL-pThick, H, -halfW, halfL+0.12, H+parapetH, halfW)
	// Parapet metal coping cap.
	m.roof.AddBoxMinMax(-halfL-0.16, H+parapetH, halfW-pThick-0.04, halfL+0.16, H+parapetH+0.08, halfW+0.16)
	m.roof.AddBoxMinMax(-halfL-0.16, H+parapetH, -halfW-0.16, halfL+0.16, H+parapetH+0.08, -halfW+pThick+0.04)
	m.roof.AddBoxMinMax(-halfL-0.16, H+parapetH, -halfW-0.12, -halfL+pThick+0.04, H+parapetH+0.08, halfW+0.12)
	m.roof.AddBoxMinMax(halfL-pThick-0.04, H+parapetH, -halfW-0.12, halfL+0.16, H+parapetH+0.08, halfW+0.12)

	// 4. Multiple roll-up loading bay doors, bumpers, safety bollards & status lights.
	usableL := L * 0.84
	bayPitch := usableL / float64(cfg.dockBays)
	doorW := mwrhClamp(bayPitch*0.64, 1.8, 3.6)
	doorH := mwrhClamp((H-dockH)*0.68, 2.4, 4.4)
	bollardSegs := mwrhClampInt(cfg.segments/2, 8, 24)

	for i := 0; i < cfg.dockBays; i++ {
		bx := -usableL*0.5 + bayPitch*(float64(i)+0.5)
		mwrhAddRollUpBay(m, bx, dockH, halfW, doorW, doorH, cfg.doorOpen, true)

		// Rubber dock bumpers at the front apron edge aligned with bay jambs.
		for _, side := range []float64{-1, 1} {
			bumperX := bx + side*(doorW*0.44)
			m.doors.AddBox(bumperX, dockH-0.28, halfW+apronDepth+0.10, 0.24, 0.44, 0.16)
		}

		// Yellow safety bollards flanking each bay on the apron edge.
		bollardH := 0.95
		bollardR := 0.095
		for _, side := range []float64{-1, 1} {
			bolX := bx + side*(doorW*0.5+0.32)
			if math.Abs(bolX) < halfL-0.25 {
				m.accent.AddCylinderY(bolX, dockH, halfW+0.42, bollardR, bollardR*0.95, bollardH, bollardSegs)
				m.trim.AddCylinderY(bolX, dockH, halfW+0.42, bollardR*1.45, bollardR*1.45, 0.06, bollardSegs)
			}
		}

		// Bay status indicator light above lintel.
		m.accent.AddBox(bx, dockH+doorH+0.34, halfW+0.16, 0.48, 0.16, 0.12)
	}

	// 5. Cantilevered dock canopy over the loading bays with diagonal steel struts.
	canopyY := dockH + doorH + 0.62
	if canopyY > H-0.35 {
		canopyY = H - 0.35
	}
	canopyDepth := apronDepth + 0.55
	canopySpan := usableL + 1.4
	if canopySpan > L-0.4 {
		canopySpan = L - 0.4
	}
	// Angled fascia & deck slab.
	m.roof.AddBoxMinMax(-canopySpan*0.5, canopyY, halfW, canopySpan*0.5, canopyY+0.20, halfW+canopyDepth)
	m.trim.AddBoxMinMax(-canopySpan*0.5-0.06, canopyY-0.10, halfW+canopyDepth-0.12, canopySpan*0.5+0.06, canopyY+0.26, halfW+canopyDepth+0.08)

	strutCount := mwrhMaxInt(2, cfg.dockBays+1)
	for i := 0; i < strutCount; i++ {
		sx := -canopySpan*0.46 + (canopySpan*0.92*float64(i))/float64(strutCount-1)
		pWall := [3]float64{sx, math.Min(H-0.2, canopyY+1.15), halfW + 0.04}
		pTip := [3]float64{sx, canopyY + 0.10, halfW + canopyDepth*0.82}
		m.trim.AddStrut(pWall, pTip, 0.06, 0.06)
	}

	// 6. Exterior steel stairs on the +X side ascending to the raised loading dock.
	stairZ := halfW + apronDepth*0.55
	stairW := 1.25
	stairRun := mwrhClamp(dockH*1.55, 1.4, 2.4)
	landingX0 := halfL + 0.25
	landingX1 := landingX0 + 1.25
	m.trim.AddBoxMinMax(landingX0, 0, stairZ-stairW*0.5, landingX1, dockH, stairZ+stairW*0.5)
	steps := mwrhMaxInt(4, int(math.Round(dockH/0.18)))
	stepDx := stairRun / float64(steps)
	stepDy := dockH / float64(steps)
	for s := 0; s < steps; s++ {
		sx0 := landingX1 + float64(s)*stepDx
		sx1 := sx0 + stepDx + 0.03
		sy := dockH - float64(s+1)*stepDy
		if sy < 0.04 {
			sy = 0.04
		}
		m.trim.AddBoxMinMax(sx0, sy, stairZ-stairW*0.5, sx1, sy+0.07, stairZ+stairW*0.5)
	}
	// Inclined stair stringers and safety handrails.
	for _, side := range []float64{-1, 1} {
		rz := stairZ + side*(stairW*0.5-0.04)
		m.trim.AddStrut([3]float64{landingX1, dockH - 0.10, rz}, [3]float64{landingX1 + stairRun, 0.10, rz}, 0.045, 0.08)
		m.trim.AddStrut([3]float64{landingX1, dockH + 0.94, rz}, [3]float64{landingX1 + stairRun, 0.94, rz}, 0.03, 0.03)
		m.trim.AddBox(landingX1, dockH+0.47, rz, 0.06, 0.94, 0.06)
		m.trim.AddBox(landingX1+stairRun, 0.47, rz, 0.06, 0.94, 0.06)
		m.trim.AddBox(landingX0+0.12, dockH+0.47, rz, 0.06, 0.94, 0.06)
		m.trim.AddStrut([3]float64{landingX0 + 0.12, dockH + 0.94, rz}, [3]float64{landingX1, dockH + 0.94, rz}, 0.03, 0.03)
	}

	// 7. Rooftop HVAC units and exhaust ductwork (with deterministic seed jitter).
	hvacCount := mwrhClampInt(int(L/7.5), 2, 5)
	fanSegs := mwrhClampInt(cfg.segments/2, 8, 24)
	roofY := H + 0.18
	for i := 0; i < hvacCount; i++ {
		t := (float64(i) + 0.5) / float64(hvacCount)
		jitterX := rng.RangeFloat(-0.65, 0.65)
		jitterZ := rng.RangeFloat(-W*0.18, W*0.18)
		hx := mwrhClamp(-halfL*0.72+t*L*0.72+jitterX, -halfL+2.2, halfL-2.2)
		hz := mwrhClamp(jitterZ, -halfW+2.2, halfW-2.2)
		hW := rng.RangeFloat(1.9, 2.7)
		hD := rng.RangeFloat(1.5, 2.2)
		hH := rng.RangeFloat(0.95, 1.45)

		m.roof.AddBox(hx, roofY+hH*0.5, hz, hW, hH, hD)
		// Intake louver strips.
		m.trim.AddBox(hx, roofY+hH*0.52, hz+hD*0.5+0.03, hW*0.76, hH*0.48, 0.06)
		// Top fan shroud.
		m.trim.AddCylinderY(hx-hW*0.18, roofY+hH, hz, hD*0.26, hD*0.24, 0.22, fanSegs)
		if hW > 2.2 {
			m.trim.AddCylinderY(hx+hW*0.22, roofY+hH, hz, hD*0.22, hD*0.20, 0.20, fanSegs)
		}
		// Short insulated supply duct elbow into roof.
		m.trim.AddBox(hx+hW*0.5+0.35, roofY+hH*0.32, hz, 0.70, hH*0.42, hD*0.42)
	}
}

// =============================================================================
// Preset 2: Historic Red-Brick Harbor Warehouse
// =============================================================================

func mwrhBuildBrick(cfg mwrhNormalizedOpts, rng *mwrhRNG, m *mwrhMeshes) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	halfL := L * 0.5
	halfW := W * 0.5

	plinthH := mwrhClamp(H*0.10, 0.55, 0.95)
	roofRise := math.Tan(cfg.roofRad) * (halfW + 0.55)
	maxRise := H * 1.15
	if roofRise > maxRise {
		roofRise = maxRise
	}
	eaveOverhang := 0.55
	gableOverhang := 0.45

	// 1. Dressed stone plinth & harbor wharf apron.
	m.trim.AddBoxMinMax(-halfL-0.35, 0, -halfW-0.35, halfL+0.35, plinthH, halfW+1.4)
	// Belt courses at plinth top and eave cornice.
	m.trim.AddBoxMinMax(-halfL-0.16, plinthH-0.10, -halfW-0.16, halfL+0.16, plinthH+0.12, halfW+0.16)
	m.trim.AddBoxMinMax(-halfL-0.18, H-0.22, -halfW-0.18, halfL+0.18, H+0.04, halfW+0.18)

	// 2. Main red-brick rectangular masonry block.
	m.walls.AddBoxMinMax(-halfL, plinthH, -halfW, halfL, H, halfW)

	// Corner brick quoins / pilasters.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.trim.AddBox(sx*(halfL-0.10), plinthH+(H-plinthH)*0.5, sz*(halfW-0.10), 0.48, H-plinthH, 0.48)
		}
	}

	// Main gable ends at -X and +X (ridge runs along X; central front hoist dormer faces +Z).
	gableProf := [][2]float64{
		{H, -halfW},
		{H, halfW},
		{H + roofRise, 0},
	}
	m.walls.AddPrismX(-halfL, -halfL+0.45, gableProf)
	m.walls.AddPrismX(halfL-0.45, halfL, gableProf)

	// Pitched slate roof slopes spanning along X with eave overhang along +/-Z.
	slopeThick := 0.24
	// Front (+Z) slope: from (H, halfW+eaveOverhang) to (H+roofRise, 0)
	mwrhAddRoofSlopeX(m.roof, -halfL-gableOverhang, halfL+gableOverhang, 0, H+roofRise, halfW+eaveOverhang, H-math.Tan(cfg.roofRad)*eaveOverhang, slopeThick)
	// Back (-Z) slope: from (H+roofRise, 0) to (H, -halfW-eaveOverhang)
	mwrhAddRoofSlopeX(m.roof, -halfL-gableOverhang, halfL+gableOverhang, -halfW-eaveOverhang, H-math.Tan(cfg.roofRad)*eaveOverhang, 0, H+roofRise, slopeThick)
	// Slate ridge cap.
	m.trim.AddBox(0, H+roofRise+slopeThick+0.08, 0, L+gableOverhang*2+0.16, 0.22, 0.36)

	// 3. Central front cargo-hoist gable dormer (+Z) with projecting timber hoist beam & pulley.
	dormerW := mwrhClamp(L*0.24, 3.2, 5.6)
	dormerRise := mwrhClamp(roofRise*0.62, 1.4, 3.0)
	dormerZ0 := halfW - 1.2
	dormerZ1 := halfW + 0.14
	dormerProf := [][2]float64{
		{-dormerW * 0.5, H - 0.1},
		{dormerW * 0.5, H - 0.1},
		{0, H + dormerRise},
	}
	m.walls.addPrismZ(dormerZ0, dormerZ1, dormerProf)
	// Dormer pitched roof eaves.
	m.roof.AddStrut([3]float64{-dormerW*0.5 - 0.25, H - 0.15, halfW - 0.4}, [3]float64{0, H + dormerRise + 0.18, halfW - 0.4}, 0.14, 0.95)
	m.roof.AddStrut([3]float64{dormerW*0.5 + 0.25, H - 0.15, halfW - 0.4}, [3]float64{0, H + dormerRise + 0.18, halfW - 0.4}, 0.14, 0.95)

	// Projecting timber cargo hoist beam at the gable peak + iron pulley wheel + rope.
	beamY := H + dormerRise*0.68
	beamLen := 2.35
	m.trim.AddBox(0, beamY, halfW+beamLen*0.42, 0.28, 0.30, beamLen)
	m.trim.AddStrut([3]float64{0, beamY - 0.95, halfW + 0.06}, [3]float64{0, beamY - 0.12, halfW + beamLen*0.62}, 0.10, 0.10)
	pulleySegs := mwrhClampInt(cfg.segments/2, 8, 24)
	pulleyZ := halfW + beamLen*0.78
	m.doors.AddCylinderX(-0.08, beamY-0.32, pulleyZ, 0.26, 0.16, pulleySegs)
	// Hanging hoist cable & iron hook block.
	cableLen := mwrhClamp(H*0.28+rng.RangeFloat(-0.25, 0.35), 1.0, 2.8)
	m.doors.AddCylinderY(0, beamY-0.32-cableLen, pulleyZ, 0.025, 0.025, cableLen, 8)
	m.doors.AddBox(0, beamY-0.32-cableLen-0.14, pulleyZ, 0.18, 0.28, 0.12)

	// Loft loading doors directly under hoist beam.
	loftY := H - mwrhClamp((H-plinthH)*0.34, 1.5, 2.4)
	loftH := mwrhClamp((H-plinthH)*0.28, 1.3, 2.1)
	loftW := mwrhClamp(dormerW*0.42, 1.4, 2.2)
	m.trim.AddBox(0, loftY+loftH*0.5, halfW+0.06, loftW+0.24, loftH+0.24, 0.14)
	m.doors.AddBox(0, loftY+loftH*0.5, halfW+0.10, loftW, loftH, 0.08)

	// 4. Heavy sliding freight doors along ground level (+Z) on overhead iron track rail.
	usableL := L * 0.84
	bayPitch := usableL / float64(cfg.dockBays)
	doorW := mwrhClamp(bayPitch*0.58, 1.8, 3.4)
	doorH := mwrhClamp((H-plinthH)*0.52, 2.2, 3.8)
	trackY := plinthH + doorH + 0.18

	// Continuous iron track beam above freight bays.
	m.trim.AddBox(0, trackY, halfW+0.16, usableL+1.2, 0.14, 0.16)

	for i := 0; i < cfg.dockBays; i++ {
		bx := -usableL*0.5 + bayPitch*(float64(i)+0.5)
		// Stone door surround jambs & lintel.
		m.trim.AddBox(bx-doorW*0.5-0.12, plinthH+doorH*0.5, halfW+0.06, 0.24, doorH, 0.16)
		m.trim.AddBox(bx+doorW*0.5+0.12, plinthH+doorH*0.5, halfW+0.06, 0.24, doorH, 0.16)
		m.trim.AddBox(bx, plinthH+doorH+0.10, halfW+0.08, doorW+0.52, 0.24, 0.20)
		// Recessed dark bay backing.
		m.trim.AddBox(bx, plinthH+doorH*0.5, halfW-0.02, doorW, doorH, 0.08)

		// Heavy sliding double freight door leaves (slide outward horizontally with doorOpen).
		slide := cfg.doorOpen * (doorW * 0.44)
		leafW := doorW * 0.49
		for _, side := range []float64{-1, 1} {
			lx := bx + side*(leafW*0.5+0.01+slide)
			m.doors.AddBox(lx, plinthH+doorH*0.5, halfW+0.14, leafW, doorH-0.04, 0.10)
			// Diagonal iron cross-bracing on leaf.
			m.trim.AddStrut([3]float64{lx - leafW*0.42, plinthH + 0.12, halfW + 0.20}, [3]float64{lx + leafW*0.42, plinthH + doorH - 0.14, halfW + 0.20}, 0.04, 0.03)
			// Overhead iron roller brackets.
			m.trim.AddBox(lx-leafW*0.3, trackY-0.08, halfW+0.18, 0.10, 0.26, 0.08)
			m.trim.AddBox(lx+leafW*0.3, trackY-0.08, halfW+0.18, 0.10, 0.26, 0.08)
		}
	}

	// 5. Tall arched multi-pane windows on upper front wall, back wall, and side walls.
	archSegs := mwrhClampInt(cfg.segments/2, 8, 24)
	winY := plinthH + doorH + 0.58
	winH := mwrhClamp(H-winY-0.55, 1.1, 2.2)
	winW := mwrhClamp(bayPitch*0.36, 0.95, 1.65)
	if winH >= 0.9 {
		winCountFront := mwrhMaxInt(2, cfg.dockBays+1)
		for i := 0; i < winCountFront; i++ {
			wx := -L*0.40 + (L*0.80*float64(i))/float64(winCountFront-1)
			if math.Abs(wx) < loftW*0.75 {
				continue // leave space for central loft loading door
			}
			mwrhAddArchedWindowZ(m, wx, winY, halfW, winW, winH, archSegs, true)
		}
	}

	// Back wall (-Z) arched windows (two stories if height permits).
	backWinCount := mwrhMaxInt(3, int(L/4.2))
	for i := 0; i < backWinCount; i++ {
		wx := -L*0.42 + (L*0.84*float64(i))/float64(backWinCount-1)
		mwrhAddArchedWindowZ(m, wx, plinthH+1.1, -halfW, 1.25, mwrhClamp(H*0.26, 1.3, 2.2), archSegs, false)
		if H >= 5.5 {
			mwrhAddArchedWindowZ(m, wx, H-mwrhClamp(H*0.32, 1.6, 2.5), -halfW, 1.25, mwrhClamp(H*0.24, 1.2, 2.0), archSegs, false)
		}
	}

	// Side walls (+/-X) tall arched windows.
	sideWinCount := mwrhMaxInt(2, int(W/4.0))
	for i := 0; i < sideWinCount; i++ {
		wz := -W*0.34 + (W*0.68*float64(i))/float64(sideWinCount-1)
		mwrhAddArchedWindowX(m, halfL, plinthH+1.25, wz, 1.2, mwrhClamp((H-plinthH)*0.48, 1.4, 2.6), archSegs, true)
		mwrhAddArchedWindowX(m, -halfL, plinthH+1.25, wz, 1.2, mwrhClamp((H-plinthH)*0.48, 1.4, 2.6), archSegs, false)
	}

	// 6. Brick chimney stack & rooftop cupola vent (seed-positioned).
	chimX := mwrhClamp(halfL*0.58+rng.RangeFloat(-1.2, 1.2), -halfL+1.8, halfL-1.8)
	chimZ := -halfW * 0.42
	chimBaseY := H + roofRise*0.45
	chimH := roofRise*0.65 + 1.4
	m.walls.AddBox(chimX, chimBaseY+chimH*0.5, chimZ, 1.15, chimH, 1.15)
	m.trim.AddBox(chimX, chimBaseY+chimH+0.10, chimZ, 1.34, 0.20, 1.34)
}

// =============================================================================
// Preset 3: Quonset Military Supply Depot
// =============================================================================

func mwrhBuildQuonset(cfg mwrhNormalizedOpts, rng *mwrhRNG, m *mwrhMeshes) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	halfL := L * 0.5
	halfW := W * 0.5

	slabH := mwrhClamp(H*0.06, 0.24, 0.45)
	archH := H - slabH
	archSegs := cfg.segments

	// 1. Concrete apron & foundation pad (grounded at Y=0).
	apronExt := mwrhClamp(L*0.10, 1.4, 2.6)
	m.trim.AddBoxMinMax(-halfL-apronExt, 0, -halfW-0.8, halfL+apronExt, slabH, halfW+0.8)

	// 2. Semicircular barrel-vaulted corrugated galvanized steel arch shell spanning along X.
	// Profile in (y, z) plane: semicircular/semi-elliptical arch from z = -halfW to z = +halfW.
	shellThick := mwrhClamp(W*0.022, 0.18, 0.36)
	mwrhAddArchShellX(m.walls, -halfL, halfL, slabH, halfW, archH, shellThick, archSegs)

	// Raised corrugated structural arch ribs along the length.
	ribCount := mwrhMaxInt(8, int(L*1.15))
	ribW := L / float64(ribCount*3)
	if ribW < 0.08 {
		ribW = 0.08
	}
	for i := 0; i <= ribCount; i++ {
		rx := -halfL + (L*float64(i))/float64(ribCount)
		mwrhAddArchShellX(m.roof, rx-ribW*0.5, rx+ribW*0.5, slabH, halfW+0.07, archH+0.07, 0.12, archSegs)
	}

	// 3. Flat corrugated end walls at +X (front) and -X (rear) filling the semicircle.
	endProf := make([][2]float64, 0, archSegs+1)
	for i := 0; i <= archSegs; i++ {
		ang := math.Pi * float64(i) / float64(archSegs)
		z := (halfW - shellThick*0.4) * math.Cos(ang)
		y := slabH + (archH-shellThick*0.4)*math.Sin(ang)
		endProf = append(endProf, [2]float64{y, z})
	}
	m.walls.AddPrismX(halfL-0.36, halfL-0.06, endProf)
	m.walls.AddPrismX(-halfL+0.06, -halfL+0.36, endProf)

	// 4. End blast/hangar doors on +X front wall (and secondary door on -X rear).
	// Support dockBays doors spaced across the flat front end wall (clamped to fit inside arch).
	usableW := W * 0.68
	bayPitch := usableW / float64(cfg.dockBays)
	doorW := mwrhClamp(bayPitch*0.76, 1.4, 4.4)
	// Maximum safe height inside the arch at the outermost door jamb.
	outerZ := usableW * 0.5
	archAtOuter := archH * math.Sqrt(math.Max(0.15, 1.0-(outerZ/halfW)*(outerZ/halfW)))
	doorH := mwrhClamp(archAtOuter*0.86, 2.2, archH*0.72)

	bollardSegs := mwrhClampInt(cfg.segments/2, 8, 24)
	for i := 0; i < cfg.dockBays; i++ {
		bz := -usableW*0.5 + bayPitch*(float64(i)+0.5)
		// Heavy steel blast frame.
		m.trim.AddBox(halfL+0.04, slabH+doorH*0.5, bz-doorW*0.5-0.12, 0.24, doorH, 0.22)
		m.trim.AddBox(halfL+0.04, slabH+doorH*0.5, bz+doorW*0.5+0.12, 0.24, doorH, 0.22)
		m.trim.AddBox(halfL+0.06, slabH+doorH+0.12, bz, 0.28, 0.24, doorW+0.48)
		// Recessed dark doorway backing.
		m.trim.AddBox(halfL-0.06, slabH+doorH*0.5, bz, 0.08, doorH, doorW)

		// Double reinforced blast door leaves sliding horizontally with doorOpen.
		slide := cfg.doorOpen * (doorW * 0.42)
		leafW := doorW * 0.49
		for _, side := range []float64{-1, 1} {
			lz := bz + side*(leafW*0.5+0.01+slide)
			m.doors.AddBox(halfL+0.12, slabH+doorH*0.5, lz, 0.14, doorH-0.04, leafW)
			// X-bracing reinforcement bars.
			m.trim.AddStrut([3]float64{halfL + 0.20, slabH + 0.14, lz - leafW*0.40}, [3]float64{halfL + 0.20, slabH + doorH - 0.14, lz + leafW*0.40}, 0.04, 0.04)
			m.trim.AddStrut([3]float64{halfL + 0.20, slabH + 0.14, lz + leafW*0.40}, [3]float64{halfL + 0.20, slabH + doorH - 0.14, lz - leafW*0.40}, 0.04, 0.04)
		}

		// Bulkhead status lamp above each blast door.
		m.accent.AddBox(halfL+0.16, slabH+doorH+0.34, bz, 0.16, 0.18, 0.42)
	}

	// Front safety bollards guarding the end apron.
	for _, side := range []float64{-1, 1} {
		bolZ := side * (usableW*0.5 + 0.45)
		if math.Abs(bolZ) < halfW-0.3 {
			m.accent.AddCylinderY(halfL+0.85, slabH, bolZ, 0.11, 0.10, 0.95, bollardSegs)
			m.trim.AddCylinderY(halfL+0.85, slabH, bolZ, 0.16, 0.16, 0.06, bollardSegs)
		}
	}

	// Rear double service door on -X end wall.
	rearW := mwrhClamp(W*0.26, 1.8, 3.2)
	rearH := mwrhClamp(archH*0.52, 2.2, 3.4)
	m.trim.AddBox(-halfL-0.04, slabH+rearH*0.5, 0, 0.22, rearH+0.24, rearW+0.32)
	m.doors.AddBox(-halfL-0.10, slabH+rearH*0.5, 0, 0.12, rearH, rearW)

	// 5. Rooftop turbine exhaust vents along the crown ridge (with deterministic seed offset).
	ventCount := mwrhClampInt(int(L/5.5), 2, 6)
	ventSegs := mwrhClampInt(cfg.segments/2, 8, 24)
	crownY := slabH + archH
	for i := 0; i < ventCount; i++ {
		t := (float64(i) + 0.5) / float64(ventCount)
		vx := mwrhClamp(-halfL*0.78+t*L*0.78+rng.RangeFloat(-0.45, 0.45), -halfL+1.6, halfL-1.6)
		// Base collar & exhaust stack.
		m.roof.AddCylinderY(vx, crownY-0.15, 0, 0.34, 0.28, 0.58, ventSegs)
		// Turbine dome cap.
		m.trim.AddCylinderY(vx, crownY+0.42, 0, 0.42, 0.36, 0.30, ventSegs)
		m.roof.AddCylinderY(vx, crownY+0.72, 0, 0.46, 0.14, 0.16, ventSegs)
	}

	// Side intake louver hoods near the lower arch curve.
	louverCount := mwrhMaxInt(2, int(L/7.0))
	for i := 0; i < louverCount; i++ {
		lx := -halfL*0.65 + (L*0.65*float64(i))/float64(mwrhMaxInt(1, louverCount-1))
		for _, side := range []float64{-1, 1} {
			m.trim.AddBox(lx, slabH+archH*0.24, side*(halfW*0.97), 0.90, 0.65, 0.35)
		}
	}
}

// =============================================================================
// Preset 4: Sawtooth-Roof Industrial Factory Depot
// =============================================================================

func mwrhBuildSawtooth(cfg mwrhNormalizedOpts, rng *mwrhRNG, m *mwrhMeshes) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	halfL := L * 0.5
	halfW := W * 0.5

	plinthH := mwrhClamp(H*0.09, 0.45, 0.85)
	lowerWallH := plinthH + (H-plinthH)*0.34

	// 1. Concrete foundation slab & side freight bay loading apron (+Z).
	apronDepth := mwrhClamp(W*0.16, 1.6, 2.8)
	m.trim.AddBoxMinMax(-halfL-0.30, 0, -halfW-0.30, halfL+0.30, plinthH, halfW+apronDepth)

	// 2. Main factory walls (concrete lower band + industrial corrugated cladding above).
	m.trim.AddBoxMinMax(-halfL, plinthH, -halfW, halfL, lowerWallH, halfW)
	m.walls.AddBoxMinMax(-halfL, lowerWallH, -halfW, halfL, H, halfW)

	// Corrugation ribs on upper cladding.
	m.walls.addCorrugatedPanelZ(-halfL+0.2, halfL-0.2, lowerWallH+0.05, H-0.1, halfW, 0.06, mwrhMaxInt(8, int(L*1.2)), true)
	m.walls.addCorrugatedPanelZ(-halfL+0.2, halfL-0.2, lowerWallH+0.05, H-0.1, -halfW, 0.06, mwrhMaxInt(8, int(L*1.2)), false)

	// 3. Exterior structural steel H-columns along front, back, and ends + eave gutter beams.
	sawBays := mwrhClampInt(int(math.Round(L/5.2)), 3, 7)
	bayLen := L / float64(sawBays)
	for i := 0; i <= sawBays; i++ {
		cx := -halfL + float64(i)*bayLen
		for _, sz := range []float64{-1, 1} {
			// Structural steel I-beam flange & web on exterior wall.
			cz := sz * (halfW + 0.14)
			m.trim.AddBox(cx, plinthH+(H-plinthH)*0.5, cz, 0.28, H-plinthH, 0.28)
			m.trim.AddBox(cx, plinthH+0.14, cz, 0.42, 0.28, 0.42) // base plate
		}
	}
	// Continuous steel eave fascia / rain gutters.
	m.trim.AddBox(0, H-0.06, halfW+0.20, L+0.6, 0.26, 0.28)
	m.trim.AddBox(0, H-0.06, -halfW-0.20, L+0.6, 0.26, 0.28)

	// 4. Multi-bay north-light sawtooth skylight roof ridges along X.
	// Each bay has a steep glazed face on the -X side (facing north/light) and a pitched opaque roof slope on the +X side.
	sawRise := mwrhClamp(bayLen*0.72*math.Tan(cfg.roofRad), 1.4, H*0.65)
	glassRun := bayLen * 0.16
	roofThick := 0.20
	for i := 0; i < sawBays; i++ {
		x0 := -halfL + float64(i)*bayLen
		xPeak := x0 + glassRun
		x1 := x0 + bayLen

		// Solid triangular end spandrels at +/-Z closing each sawtooth bay.
		spandrelProf := [][2]float64{
			{x0, H},
			{x1, H},
			{xPeak, H + sawRise},
		}
		m.walls.addPrismZ(-halfW, -halfW+0.30, spandrelProf)
		m.walls.addPrismZ(halfW-0.30, halfW, spandrelProf)

		// Opaque pitched roof slope from (xPeak, H+sawRise) down to (x1, H).
		mwrhAddRoofSlopeZ(m.roof, -halfW-0.25, halfW+0.25, xPeak, H+sawRise, x1, H, roofThick)

		// Steep glazed north-light skylight pane from (x0, H) up to (xPeak, H+sawRise).
		mwrhAddRoofSlopeZ(m.accent, -halfW+0.25, halfW-0.25, x0, H, xPeak, H+sawRise, 0.10)

		// Structural steel mullions dividing the skylight glass across Z.
		mullions := mwrhClampInt(int(W/2.6), 3, 8)
		for k := 0; k <= mullions; k++ {
			mz := -halfW + 0.25 + ((W-0.50)*float64(k))/float64(mullions)
			m.trim.AddStrut([3]float64{x0, H, mz}, [3]float64{xPeak, H + sawRise, mz}, 0.05, 0.07)
		}
		// Ridge flashing cap.
		m.trim.AddBox(xPeak, H+sawRise+roofThick*0.7, 0, 0.28, 0.18, W+0.55)
	}

	// 5. Side freight bay doors (+Z) with steel canopy & safety bollards.
	usableL := L * 0.82
	doorPitch := usableL / float64(cfg.dockBays)
	doorW := mwrhClamp(doorPitch*0.60, 1.8, 3.6)
	doorH := mwrhClamp((H-plinthH)*0.64, 2.4, 4.2)
	bollardSegs := mwrhClampInt(cfg.segments/2, 8, 24)

	for i := 0; i < cfg.dockBays; i++ {
		bx := -usableL*0.5 + doorPitch*(float64(i)+0.5)
		mwrhAddRollUpBay(m, bx, plinthH, halfW, doorW, doorH, cfg.doorOpen, true)
		m.accent.AddBox(bx, plinthH+doorH+0.30, halfW+0.15, 0.44, 0.14, 0.10)

		for _, side := range []float64{-1, 1} {
			bolX := bx + side*(doorW*0.5+0.28)
			if math.Abs(bolX) < halfL-0.3 {
				m.doors.AddCylinderY(bolX, plinthH, halfW+0.48, 0.09, 0.09, 0.90, bollardSegs)
			}
		}
	}

	// Freight bay canopy awning.
	canopyY := math.Min(H-0.35, plinthH+doorH+0.55)
	m.roof.AddBoxMinMax(-usableL*0.5-0.6, canopyY, halfW, usableL*0.5+0.6, canopyY+0.16, halfW+apronDepth*0.92)
	for i := 0; i <= cfg.dockBays; i++ {
		sx := -usableL*0.5 + doorPitch*float64(i)
		m.trim.AddStrut([3]float64{sx, math.Min(H-0.15, canopyY+0.95), halfW + 0.05}, [3]float64{sx, canopyY + 0.08, halfW + apronDepth*0.80}, 0.05, 0.05)
	}

	// 6. Industrial exhaust stacks mounted on the rear wall (-Z) rising above roofline (seed varied).
	stackCount := mwrhClampInt(sawBays/2, 2, 4)
	stackSegs := mwrhClampInt(cfg.segments/2, 8, 24)
	for i := 0; i < stackCount; i++ {
		t := (float64(i) + 0.5) / float64(stackCount)
		sx := mwrhClamp(-halfL*0.70+t*L*0.70+rng.RangeFloat(-0.55, 0.55), -halfL+1.4, halfL-1.4)
		stackH := H + sawRise + rng.RangeFloat(0.9, 1.9)
		m.trim.AddCylinderY(sx, plinthH, -halfW-0.55, 0.30, 0.24, stackH-plinthH, stackSegs)
		m.roof.AddCylinderY(sx, stackH, -halfW-0.55, 0.42, 0.18, 0.24, stackSegs)
		// Horizontal intake duct into building.
		m.trim.AddBox(sx, H*0.62, -halfW-0.28, 0.44, 0.44, 0.56)
	}
}

// =============================================================================
// Preset 5: Sci-Fi Automated Colony Cargo Bay
// =============================================================================

func mwrhBuildSciFi(cfg mwrhNormalizedOpts, rng *mwrhRNG, m *mwrhMeshes) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	halfL := L * 0.5
	halfW := W * 0.5

	deckH := mwrhClamp(H*0.09, 0.40, 0.80)
	apronDepth := mwrhClamp(W*0.24, 2.4, 4.2)
	bevel := mwrhClamp(math.Min(W, H)*0.16, 0.75, 1.8)

	// 1. Armored landing deck & beveled foundation pad (grounded at Y=0).
	m.trim.AddBeveledBox(0, deckH*0.5, apronDepth*0.5, L+1.2, deckH, W+apronDepth+1.2, 0.22)

	// Illuminated deck guide strips leading into bays on front apron.
	usableL := L * 0.80
	bayPitch := usableL / float64(cfg.dockBays)
	for i := 0; i < cfg.dockBays; i++ {
		bx := -usableL*0.5 + bayPitch*(float64(i)+0.5)
		m.accent.AddBox(bx, deckH+0.02, halfW+apronDepth*0.52, 0.18, 0.04, apronDepth*0.72)
	}

	// 2. Beveled armored colony cargo hull (octagonal/chamfered cross-section extruded along X).
	hullProf := [][2]float64{
		{deckH, -halfW},
		{deckH, halfW},
		{H - bevel, halfW},
		{H, halfW - bevel},
		{H, -halfW + bevel},
		{H - bevel, -halfW},
	}
	m.walls.AddPrismX(-halfL, halfL, hullProf)

	// Chamfered corner armored buttress pylons + vertical glowing beacon strips.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (halfL - 0.15)
			pz := sz * (halfW - 0.15)
			m.trim.AddBeveledBox(px, deckH+(H-deckH)*0.48, pz, 0.95, (H-deckH)*0.96, 0.95, 0.16)
			m.accent.AddBox(px+sx*0.48, deckH+(H-deckH)*0.52, pz+sz*0.48, 0.12, (H-deckH)*0.64, 0.12)
		}
	}

	// Armored hull structural ribs wrapping over the beveled roof.
	ribCount := mwrhMaxInt(3, cfg.dockBays+1)
	for i := 0; i <= ribCount; i++ {
		rx := -halfL + (L*float64(i))/float64(ribCount)
		ribProf := [][2]float64{
			{deckH, -halfW - 0.14},
			{deckH, halfW + 0.14},
			{H - bevel + 0.06, halfW + 0.14},
			{H + 0.18, halfW - bevel + 0.06},
			{H + 0.18, -halfW + bevel - 0.06},
			{H - bevel + 0.06, -halfW - 0.14},
		}
		m.roof.AddPrismX(rx-0.18, rx+0.18, ribProf)
	}

	// 3. Segmented armored blast shutters (+Z) with illuminated bay status strips.
	doorW := mwrhClamp(bayPitch*0.64, 1.9, 3.8)
	doorH := mwrhClamp((H-bevel-deckH)*0.84, 2.4, 4.4)
	for i := 0; i < cfg.dockBays; i++ {
		bx := -usableL*0.5 + bayPitch*(float64(i)+0.5)

		// Heavy armored bulkhead surround.
		m.trim.AddBeveledBox(bx-doorW*0.5-0.20, deckH+doorH*0.5, halfW+0.12, 0.40, doorH+0.16, 0.36, 0.06)
		m.trim.AddBeveledBox(bx+doorW*0.5+0.20, deckH+doorH*0.5, halfW+0.12, 0.40, doorH+0.16, 0.36, 0.06)
		m.trim.AddBeveledBox(bx, deckH+doorH+0.22, halfW+0.14, doorW+0.88, 0.42, 0.40, 0.08)

		// Recessed dark cargo bay interior backing.
		m.roof.AddBox(bx, deckH+doorH*0.5, halfW-0.06, doorW, doorH, 0.10)

		// Segmented upper & lower interlocking blast shutters that retract vertically with doorOpen.
		gap := cfg.doorOpen * doorH * 0.84
		remH := doorH - gap
		if remH > 0.12 {
			upperH := remH * 0.62
			lowerH := remH * 0.38
			// Upper segmented shutter plates.
			m.doors.AddBox(bx, deckH+doorH-upperH*0.5, halfW+0.10, doorW-0.06, upperH, 0.16)
			// Lower armored sill shutter.
			m.doors.AddBox(bx, deckH+lowerH*0.5, halfW+0.10, doorW-0.06, lowerH, 0.16)
			// Horizontal armor seam ribs on upper shutter.
			if upperH > 0.6 {
				m.trim.AddBox(bx, deckH+doorH-upperH+0.08, halfW+0.20, doorW-0.14, 0.12, 0.08)
			}
		}

		// Illuminated bay status strip above bulkhead lintel.
		m.accent.AddBox(bx, deckH+doorH+0.48, halfW+0.26, doorW*0.72, 0.14, 0.10)
	}

	// 4. Overhead external gantry rail spanning the front cargo apron with trolley hoist.
	gantryZ := halfW + apronDepth*0.62
	gantryY := H - bevel*0.35
	gantryHalfX := halfL + 0.35
	// End A-frame stanchion towers.
	for _, sx := range []float64{-1, 1} {
		gx := sx * gantryHalfX
		m.trim.AddBox(gx, deckH+(gantryY-deckH)*0.5, gantryZ, 0.44, gantryY-deckH, 0.48)
		m.trim.AddStrut([3]float64{gx, gantryY - 0.15, gantryZ}, [3]float64{gx - sx*0.35, gantryY - 0.15, halfW - 0.1}, 0.14, 0.16)
		m.trim.AddStrut([3]float64{gx, deckH + (gantryY-deckH)*0.55, gantryZ}, [3]float64{gx - sx*0.35, gantryY - 0.25, halfW - 0.1}, 0.08, 0.08)
	}
	// Twin horizontal overhead gantry I-rails.
	m.trim.AddBox(0, gantryY, gantryZ-0.22, gantryHalfX*2+0.6, 0.38, 0.20)
	m.trim.AddBox(0, gantryY, gantryZ+0.22, gantryHalfX*2+0.6, 0.38, 0.20)
	// Automated hoist trolley carriage (positioned deterministically via seed).
	trolleyX := rng.RangeFloat(-halfL*0.48, halfL*0.48)
	m.doors.AddBeveledBox(trolleyX, gantryY-0.18, gantryZ, 1.55, 0.62, 0.96, 0.10)
	m.accent.AddBox(trolleyX, gantryY-0.50, gantryZ, 0.90, 0.08, 0.42)

	// 5. Rooftop cooling pods & comms array (seed-varied).
	podCount := mwrhClampInt(int(L/7.0), 2, 4)
	for i := 0; i < podCount; i++ {
		t := (float64(i) + 0.5) / float64(podCount)
		px := mwrhClamp(-halfL*0.68+t*L*0.68+rng.RangeFloat(-0.5, 0.5), -halfL+2.2, halfL-2.2)
		pz := rng.RangeFloat(-halfW*0.24, halfW*0.24)
		podW := rng.RangeFloat(1.8, 2.6)
		podH := rng.RangeFloat(0.95, 1.45)
		podD := rng.RangeFloat(1.6, 2.2)
		m.roof.AddBeveledBox(px, H+podH*0.5, pz, podW, podH, podD, 0.18)
		// Glowing cooling vent fin strip along each cooling pod.
		m.accent.AddBox(px, H+podH*0.55, pz+podD*0.5+0.02, podW*0.68, podH*0.22, 0.06)
		m.accent.AddBox(px, H+podH*0.55, pz-podD*0.5-0.02, podW*0.68, podH*0.22, 0.06)
	}

	// Rooftop comms mast & radar dish on one end.
	commX := halfL - bevel - 1.4
	commZ := -halfW*0.42 + rng.RangeFloat(-0.4, 0.4)
	commSegs := mwrhClampInt(cfg.segments/2, 8, 24)
	m.roof.AddBeveledBox(commX, H+0.42, commZ, 1.35, 0.84, 1.35, 0.14)
	mastH := rng.RangeFloat(2.4, 3.6)
	m.trim.AddCylinderY(commX, H+0.84, commZ, 0.14, 0.07, mastH, commSegs)
	// Comms dish & beacon tip.
	m.doors.AddCylinderZ(commX, H+0.84+mastH*0.68, commZ+0.12, 0.62, 0.16, commSegs)
	m.accent.AddCylinderY(commX, H+0.84+mastH, commZ, 0.11, 0.08, 0.24, commSegs)
}

// =============================================================================
// Shared Architectural Sub-Assembly Helpers
// =============================================================================

func mwrhAddRollUpBay(m *mwrhMeshes, bx, baseY, wallZ, doorW, doorH, doorOpen float64, facePosZ bool) {
	dir := 1.0
	if !facePosZ {
		dir = -1.0
	}
	// Recessed steel jambs and header lintel.
	m.trim.AddBox(bx-doorW*0.5-0.10, baseY+doorH*0.5, wallZ+dir*0.06, 0.20, doorH, 0.16)
	m.trim.AddBox(bx+doorW*0.5+0.10, baseY+doorH*0.5, wallZ+dir*0.06, 0.20, doorH, 0.16)
	m.trim.AddBox(bx, baseY+doorH+0.10, wallZ+dir*0.08, doorW+0.42, 0.20, 0.20)

	// Dark recessed bay interior backing (visible when doorOpen > 0).
	m.roof.AddBox(bx, baseY+doorH*0.5, wallZ-dir*0.02, doorW, doorH, 0.08)

	// Corrugated roll-up shutter raising upward as doorOpen approaches 1.
	closedH := doorH * (1.0 - doorOpen*0.86)
	if closedH > 0.14 {
		shutterY0 := baseY + doorH - closedH
		m.doors.AddBoxMinMax(bx-doorW*0.5+0.02, shutterY0, wallZ+dir*0.02, bx+doorW*0.5-0.02, baseY+doorH, wallZ+dir*0.10)
		// Horizontal roll-up slat ridges.
		slats := mwrhClampInt(int(closedH/0.36), 2, 12)
		for s := 0; s < slats; s++ {
			sy := shutterY0 + (closedH*(float64(s)+0.5))/float64(slats)
			m.doors.AddBox(bx, sy, wallZ+dir*0.11, doorW-0.08, 0.06, 0.04)
		}
		// Bottom steel seal bar.
		m.trim.AddBox(bx, shutterY0+0.05, wallZ+dir*0.12, doorW-0.04, 0.10, 0.08)
	}
}

func mwrhAddArchedWindowZ(m *mwrhMeshes, wx, baseY, wallZ, winW, winH float64, segs int, facePosZ bool) {
	dir := 1.0
	if !facePosZ {
		dir = -1.0
	}
	r := winW * 0.5
	rectH := winH - r
	if rectH < 0.25 {
		rectH = 0.25
	}
	// Stone window sill.
	m.trim.AddBox(wx, baseY-0.07, wallZ+dir*0.10, winW+0.26, 0.14, 0.22)
	// Glazed rectangular lower pane.
	m.accent.AddBox(wx, baseY+rectH*0.5, wallZ+dir*0.04, winW-0.12, rectH, 0.08)
	// Semicircular arched glass top.
	archY := baseY + rectH
	prof := make([][2]float64, 0, segs+1)
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		prof = append(prof, [2]float64{wx + (r-0.06)*math.Cos(ang), archY + (r-0.06)*math.Sin(ang)})
	}
	if facePosZ {
		m.accent.addPrismZ(wallZ, wallZ+0.08, prof)
	} else {
		m.accent.addPrismZ(wallZ-0.08, wallZ, prof)
	}

	// Mullion bars (vertical center + horizontal transoms) and brick/stone surround jambs.
	m.trim.AddBox(wx, baseY+rectH*0.5, wallZ+dir*0.09, 0.06, rectH, 0.06)
	m.trim.AddBox(wx, baseY+rectH*0.5, wallZ+dir*0.09, winW-0.08, 0.06, 0.06)
	m.trim.AddBox(wx, archY, wallZ+dir*0.09, winW-0.04, 0.07, 0.07)
	m.trim.AddBox(wx-r, baseY+rectH*0.5, wallZ+dir*0.07, 0.12, rectH, 0.12)
	m.trim.AddBox(wx+r, baseY+rectH*0.5, wallZ+dir*0.07, 0.12, rectH, 0.12)
	// Keystone at arch crown.
	m.trim.AddBox(wx, archY+r+0.04, wallZ+dir*0.10, 0.18, 0.22, 0.16)
}

func mwrhAddArchedWindowX(m *mwrhMeshes, wallX, baseY, wz, winW, winH float64, segs int, facePosX bool) {
	dir := 1.0
	if !facePosX {
		dir = -1.0
	}
	r := winW * 0.5
	rectH := winH - r
	if rectH < 0.25 {
		rectH = 0.25
	}
	m.trim.AddBox(wallX+dir*0.10, baseY-0.07, wz, 0.22, 0.14, winW+0.26)
	m.accent.AddBox(wallX+dir*0.04, baseY+rectH*0.5, wz, 0.08, rectH, winW-0.12)
	archY := baseY + rectH
	prof := make([][2]float64, 0, segs+1)
	for i := 0; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs)
		prof = append(prof, [2]float64{archY + (r-0.06)*math.Sin(ang), wz + (r-0.06)*math.Cos(ang)})
	}
	if facePosX {
		m.accent.AddPrismX(wallX, wallX+0.08, prof)
	} else {
		m.accent.AddPrismX(wallX-0.08, wallX, prof)
	}
	m.trim.AddBox(wallX+dir*0.09, baseY+rectH*0.5, wz, 0.06, rectH, 0.06)
	m.trim.AddBox(wallX+dir*0.09, baseY+rectH*0.5, wz, 0.06, 0.06, winW-0.08)
	m.trim.AddBox(wallX+dir*0.09, archY, wz, 0.07, 0.07, winW-0.04)
	m.trim.AddBox(wallX+dir*0.07, baseY+rectH*0.5, wz-r, 0.12, rectH, 0.12)
	m.trim.AddBox(wallX+dir*0.07, baseY+rectH*0.5, wz+r, 0.12, rectH, 0.12)
	m.trim.AddBox(wallX+dir*0.10, archY+r+0.04, wz, 0.16, 0.22, 0.18)
}

func mwrhAddRoofSlopeX(sub *mwrhSubmesh, x0, x1, z0, y0, z1, y1, thick float64) {
	dz := z1 - z0
	dy := y1 - y0
	l := math.Hypot(dz, dy)
	if l < 1e-6 {
		return
	}
	// Upward-pointing perpendicular normal in (y, z) plane.
	ny := math.Abs(dz) / l
	nz := -dy / l
	if dz < 0 {
		nz = dy / l
	}
	// Build 4-vertex quad cross-section extruded along X.
	prof := [][2]float64{
		{y0, z0},
		{y1, z1},
		{y1 + ny*thick, z1 + nz*thick},
		{y0 + ny*thick, z0 + nz*thick},
	}
	sub.AddPrismX(x0, x1, prof)
}

func mwrhAddRoofSlopeZ(sub *mwrhSubmesh, z0, z1, x0, y0, x1, y1, thick float64) {
	dx := x1 - x0
	dy := y1 - y0
	l := math.Hypot(dx, dy)
	if l < 1e-6 {
		return
	}
	ny := math.Abs(dx) / l
	nx := -dy / l
	if dx < 0 {
		nx = dy / l
	}
	prof := [][2]float64{
		{x0, y0},
		{x1, y1},
		{x1 + nx*thick, y1 + ny*thick},
		{x0 + nx*thick, y0 + ny*thick},
	}
	sub.addPrismZ(z0, z1, prof)
}

func mwrhAddArchShellX(sub *mwrhSubmesh, x0, x1, baseY, outerHalfW, outerH, thick float64, segs int) {
	if x1 <= x0 || segs < 4 {
		return
	}
	innerHalfW := math.Max(0.1, outerHalfW-thick)
	innerH := math.Max(0.1, outerH-thick)
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		// Segment quad in (y, z) plane: outer a0 -> outer a1 -> inner a1 -> inner a0.
		prof := [][2]float64{
			{baseY + outerH*math.Sin(a0), outerHalfW * math.Cos(a0)},
			{baseY + outerH*math.Sin(a1), outerHalfW * math.Cos(a1)},
			{baseY + innerH*math.Sin(a1), innerHalfW * math.Cos(a1)},
			{baseY + innerH*math.Sin(a0), innerHalfW * math.Cos(a0)},
		}
		sub.AddPrismX(x0, x1, prof)
	}
}

// =============================================================================
// Geometry Primitives & Submesh Builder
// =============================================================================

type mwrhSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mwrhSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mwrhNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mwrhSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mwrhSubmesh) AddQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mwrhSub3(p1, p0)
	e2 := mwrhSub3(p2, p0)
	n := mwrhCross3(e1, e2)
	nl := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	if nl < 1e-10 {
		return
	}
	nx, ny, nz := n[0]/nl, n[1]/nl, n[2]/nl

	// Local tangent frame for metric planar UVs.
	t := e1
	tl := math.Sqrt(t[0]*t[0] + t[1]*t[1] + t[2]*t[2])
	if tl < 1e-10 {
		t = mwrhSub3(p3, p0)
		tl = math.Sqrt(t[0]*t[0] + t[1]*t[1] + t[2]*t[2])
		if tl < 1e-10 {
			return
		}
	}
	tx, ty, tz := t[0]/tl, t[1]/tl, t[2]/tl
	bx, by, bz := mwrhCross3Raw(nx, ny, nz, tx, ty, tz)

	uvOf := func(p [3]float64) (float64, float64) {
		dx, dy, dz := p[0]-p0[0], p[1]-p0[1], p[2]-p0[2]
		return (dx*tx + dy*ty + dz*tz) * uvScale, (dx*bx + dy*by + dz*bz) * uvScale
	}

	u0, v0 := uvOf(p0)
	u1, v1 := uvOf(p1)
	u2, v2 := uvOf(p2)
	u3, v3 := uvOf(p3)

	i0 := m.AddVertex(p0[0], p0[1], p0[2], nx, ny, nz, u0, v0)
	i1 := m.AddVertex(p1[0], p1[1], p1[2], nx, ny, nz, u1, v1)
	i2 := m.AddVertex(p2[0], p2[1], p2[2], nx, ny, nz, u2, v2)
	i3 := m.AddVertex(p3[0], p3[1], p3[2], nx, ny, nz, u3, v3)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

func (m *mwrhSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	m.AddBoxMinMax(cx-hx, cy-hy, cz-hz, cx+hx, cy+hy, cz+hz)
}

func (m *mwrhSubmesh) AddBoxMinMax(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 <= 1e-6 || y1-y0 <= 1e-6 || z1-z0 <= 1e-6 {
		return
	}
	const uvScale = 0.25
	// +Z
	m.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, uvScale)
	// -Z
	m.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, uvScale)
	// +X
	m.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, uvScale)
	// -X
	m.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, uvScale)
	// +Y
	m.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, uvScale)
	// -Y
	m.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, uvScale)
}

func (m *mwrhSubmesh) AddBeveledBox(cx, cy, cz, sx, sy, sz, bevel float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	maxB := math.Min(sx, math.Min(sy, sz)) * 0.35
	b := mwrhClamp(bevel, 0.0, maxB)
	if b < 1e-4 {
		m.AddBox(cx, cy, cz, sx, sy, sz)
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	// Octagonal cross-section in (x, y) extruded along Z with beveled top/bottom edges.
	prof := [][2]float64{
		{cx - hx + b, cy - hy},
		{cx + hx - b, cy - hy},
		{cx + hx, cy - hy + b},
		{cx + hx, cy + hy - b},
		{cx + hx - b, cy + hy},
		{cx - hx + b, cy + hy},
		{cx - hx, cy + hy - b},
		{cx - hx, cy - hy + b},
	}
	m.addPrismZ(cz-hz, cz+hz, prof)
}

func (m *mwrhSubmesh) addCorrugatedPanelZ(x0, x1, y0, y1, z, depth float64, ribs int, facePosZ bool) {
	if ribs <= 0 || x1 <= x0 || y1 <= y0 {
		return
	}
	span := x1 - x0
	ribW := (span / float64(ribs)) * 0.42
	if ribW < 0.04 {
		ribW = 0.04
	}
	zA, zB := z, z+depth
	if !facePosZ {
		zA, zB = z-depth, z
	}
	for i := 0; i < ribs; i++ {
		cx := x0 + span*(float64(i)+0.5)/float64(ribs)
		m.AddBoxMinMax(cx-ribW*0.5, y0, zA, cx+ribW*0.5, y1, zB)
	}
}

func (m *mwrhSubmesh) addCorrugatedPanelX(z0, z1, y0, y1, x, depth float64, ribs int, facePosX bool) {
	if ribs <= 0 || z1 <= z0 || y1 <= y0 {
		return
	}
	span := z1 - z0
	ribW := (span / float64(ribs)) * 0.42
	if ribW < 0.04 {
		ribW = 0.04
	}
	xA, xB := x, x+depth
	if !facePosX {
		xA, xB = x-depth, x
	}
	for i := 0; i < ribs; i++ {
		cz := z0 + span*(float64(i)+0.5)/float64(ribs)
		m.AddBoxMinMax(xA, y0, cz-ribW*0.5, xB, y1, cz+ribW*0.5)
	}
}

// addPrismX extrudes a convex 2D (y, z) polygon from x0 to x1 with outward normals.
func (m *mwrhSubmesh) AddPrismX(x0, x1 float64, profile [][2]float64) {
	n := len(profile)
	if n < 3 || x1 <= x0 {
		return
	}
	// Ensure consistent orientation in (y, z): signed area > 0 means CCW in (y, z).
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += profile[i][0]*profile[j][1] - profile[j][0]*profile[i][1]
	}
	pts := profile
	if area < 0 {
		pts = make([][2]float64, n)
		for i := 0; i < n; i++ {
			pts[i] = profile[n-1-i]
		}
	}

	const uvScale = 0.25
	// Side quads. For CCW in (y, z), (p0@x0, p1@x0, p1@x1, p0@x1):
	// e1 = (0, dy, dz), e2 = (dx, dy, dz) -> e1 x e2 = (0, +dz*dx, -dy*dx) ... wait:
	// (0, dy, dz) x (dx, 0, 0) = (0, dz*dx, -dy*dx).
	// For a CCW polygon in (y, z), the outward 2D normal is (dz, -dy) -> matches (0, dz, -dy)!
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p00 := [3]float64{x0, pts[i][0], pts[i][1]}
		p10 := [3]float64{x0, pts[j][0], pts[j][1]}
		p11 := [3]float64{x1, pts[j][0], pts[j][1]}
		p01 := [3]float64{x1, pts[i][0], pts[i][1]}
		m.AddQuad(p00, p10, p11, p01, uvScale)
	}

	// End cap at +X (normal +1, 0, 0): (0, dy1, dz1) x (0, dy2, dz2) = (dy1*dz2 - dz1*dy2, 0, 0) > 0 for CCW in (y,z).
	cy, cz := 0.0, 0.0
	for _, p := range pts {
		cy += p[0]
		cz += p[1]
	}
	cy /= float64(n)
	cz /= float64(n)

	cPos := m.AddVertex(x1, cy, cz, 1, 0, 0, cz*uvScale, cy*uvScale)
	ringPos := make([]uint32, n)
	for i, p := range pts {
		ringPos[i] = m.AddVertex(x1, p[0], p[1], 1, 0, 0, p[1]*uvScale, p[0]*uvScale)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.AddTri(cPos, ringPos[i], ringPos[j])
	}

	// End cap at -X (normal -1, 0, 0): reverse winding.
	cNeg := m.AddVertex(x0, cy, cz, -1, 0, 0, cz*uvScale, cy*uvScale)
	ringNeg := make([]uint32, n)
	for i, p := range pts {
		ringNeg[i] = m.AddVertex(x0, p[0], p[1], -1, 0, 0, p[1]*uvScale, p[0]*uvScale)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.AddTri(cNeg, ringNeg[j], ringNeg[i])
	}
}

// addPrismZ extrudes a convex 2D (x, y) polygon from z0 to z1 with outward normals.
func (m *mwrhSubmesh) addPrismZ(z0, z1 float64, profile [][2]float64) {
	n := len(profile)
	if n < 3 || z1 <= z0 {
		return
	}
	area := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area += profile[i][0]*profile[j][1] - profile[j][0]*profile[i][1]
	}
	pts := profile
	if area < 0 {
		pts = make([][2]float64, n)
		for i := 0; i < n; i++ {
			pts[i] = profile[n-1-i]
		}
	}

	const uvScale = 0.25
	// For CCW in (x, y), outward 2D normal is (dy, -dx, 0).
	// Quad (p0@z0, p1@z0, p1@z1, p0@z1): (dx, dy, 0) x (0, 0, dz) = (dy*dz, -dx*dz, 0) -> outward!
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p00 := [3]float64{pts[i][0], pts[i][1], z0}
		p10 := [3]float64{pts[j][0], pts[j][1], z0}
		p11 := [3]float64{pts[j][0], pts[j][1], z1}
		p01 := [3]float64{pts[i][0], pts[i][1], z1}
		m.AddQuad(p00, p10, p11, p01, uvScale)
	}

	cx, cy := 0.0, 0.0
	for _, p := range pts {
		cx += p[0]
		cy += p[1]
	}
	cx /= float64(n)
	cy /= float64(n)

	// +Z cap (normal 0, 0, +1): CCW in (x, y).
	cPos := m.AddVertex(cx, cy, z1, 0, 0, 1, cx*uvScale, cy*uvScale)
	ringPos := make([]uint32, n)
	for i, p := range pts {
		ringPos[i] = m.AddVertex(p[0], p[1], z1, 0, 0, 1, p[0]*uvScale, p[1]*uvScale)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.AddTri(cPos, ringPos[i], ringPos[j])
	}

	// -Z cap (normal 0, 0, -1): CW in (x, y).
	cNeg := m.AddVertex(cx, cy, z0, 0, 0, -1, cx*uvScale, cy*uvScale)
	ringNeg := make([]uint32, n)
	for i, p := range pts {
		ringNeg[i] = m.AddVertex(p[0], p[1], z0, 0, 0, -1, p[0]*uvScale, p[1]*uvScale)
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		m.AddTri(cNeg, ringNeg[j], ringNeg[i])
	}
}

func (m *mwrhSubmesh) AddCylinderY(cx, y0, cz, rBottom, rTop, height float64, segs int) {
	if height <= 1e-6 || (rBottom <= 1e-6 && rTop <= 1e-6) || segs < 3 {
		return
	}
	y1 := y0 + height
	dr := rBottom - rTop
	slopeLen := math.Hypot(height, dr)
	nySlope := dr / slopeLen
	nrSlope := height / slopeLen

	botIdx := make([]uint32, segs+1)
	topIdx := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), -math.Sin(ang)
		nx, ny, nz := ca*nrSlope, nySlope, sa*nrSlope
		botIdx[i] = m.AddVertex(cx+rBottom*ca, y0, cz+rBottom*sa, nx, ny, nz, u, 0)
		topIdx[i] = m.AddVertex(cx+rTop*ca, y1, cz+rTop*sa, nx, ny, nz, u, height*0.5)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(botIdx[i], botIdx[i+1], topIdx[i+1])
		m.AddTri(botIdx[i], topIdx[i+1], topIdx[i])
	}

	if rTop > 1e-6 {
		cTop := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), -math.Sin(ang)
			ring[i] = m.AddVertex(cx+rTop*ca, y1, cz+rTop*sa, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cTop, ring[i], ring[i+1])
		}
	}
	if rBottom > 1e-6 {
		cBot := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), -math.Sin(ang)
			ring[i] = m.AddVertex(cx+rBottom*ca, y0, cz+rBottom*sa, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cBot, ring[i+1], ring[i])
		}
	}
}

func (m *mwrhSubmesh) AddCylinderX(x0, cy, cz, r, length float64, segs int) {
	if length <= 1e-6 || r <= 1e-6 || segs < 3 {
		return
	}
	x1 := x0 + length
	prof := make([][2]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		prof[i] = [2]float64{cy + r*math.Cos(ang), cz + r*math.Sin(ang)}
	}
	m.AddPrismX(x0, x1, prof)
}

func (m *mwrhSubmesh) AddCylinderZ(cx, cy, z0, r, length float64, segs int) {
	if length <= 1e-6 || r <= 1e-6 || segs < 3 {
		return
	}
	z1 := z0 + length
	prof := make([][2]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		prof[i] = [2]float64{cx + r*math.Cos(ang), cy + r*math.Sin(ang)}
	}
	m.addPrismZ(z0, z1, prof)
}

func (m *mwrhSubmesh) AddStrut(p0, p1 [3]float64, halfW, halfH float64) {
	d := mwrhSub3(p1, p0)
	l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if l < 1e-6 {
		return
	}
	ax, ay, az := d[0]/l, d[1]/l, d[2]/l
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mwrhCross3Raw(refX, refY, refZ, ax, ay, az)
	ux, uy, uz = mwrhNormalize3(ux, uy, uz)
	vx, vy, vz := mwrhCross3Raw(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mwrhNormalize3(vx, vy, vz)

	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			base[0] + ux*su*halfW + vx*sv*halfH,
			base[1] + uy*su*halfW + vy*sv*halfH,
			base[2] + uz*su*halfW + vz*sv*halfH,
		}
	}

	a0 := pt(p0, -1, -1)
	a1 := pt(p0, 1, -1)
	a2 := pt(p0, 1, 1)
	a3 := pt(p0, -1, 1)

	b0 := pt(p1, -1, -1)
	b1 := pt(p1, 1, -1)
	b2 := pt(p1, 1, 1)
	b3 := pt(p1, -1, 1)

	const uvScale = 0.5
	m.AddQuad(a0, a1, b1, b0, uvScale)
	m.AddQuad(a1, a2, b2, b1, uvScale)
	m.AddQuad(a2, a3, b3, b2, uvScale)
	m.AddQuad(a3, a0, b0, b3, uvScale)
	m.AddQuad(a3, a2, a1, a0, uvScale)
	m.AddQuad(b0, b1, b2, b3, uvScale)
}

// =============================================================================
// Deterministic PRNG, Math, Color & File Utilities
// =============================================================================

type mwrhRNG struct {
	state uint64
}

func mwrhNewRNG(seed int64) *mwrhRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mwrhRNG{state: s}
}

func (r *mwrhRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mwrhRNG) NextFloat() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mwrhRNG) RangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextFloat()
}

func mwrhIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwrhClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mwrhClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mwrhMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mwrhSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mwrhCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwrhCross3Raw(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mwrhNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mwrhCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mwrhParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	r, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	g, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	b, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		mwrhSRGBToLinear(float64(r) / 255.0),
		mwrhSRGBToLinear(float64(g) / 255.0),
		mwrhSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mwrhSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mwrhWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwarehouse-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
