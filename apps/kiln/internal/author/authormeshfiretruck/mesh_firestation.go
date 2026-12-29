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
	mfstDefaultPreset   = "brick"
	mfstDefaultDoorOpen = 0.25
	mfstDefaultSegments = 16
	mfstDefaultSeed     = int64(1)

	mfstMinBays     = 1
	mfstMaxBays     = 6
	mfstMinSegments = 6
	mfstMaxSegments = 48
)

// MeshFirestationOptions configures BuildMeshFirestation and WriteMeshFirestationGLB.
type MeshFirestationOptions struct {
	Preset      string
	Width       float64
	Depth       float64
	Height      float64
	Bays        int
	TowerHeight float64
	DoorOpen    float64
	Segments    int
	Seed        int64
	WallColor   string
	DoorColor   string
	TrimColor   string
	RoofColor   string
	LightColor  string
}

// MeshFirestationPresetDefaults returns the default dimensions, bay count, and tower height for a preset.
func MeshFirestationPresetDefaults(preset string) (width, depth, height float64, bays int, towerHeight float64) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "modern":
		return 18.0, 13.5, 7.6, 3, 13.5
	case "rural":
		return 10.0, 11.0, 5.8, 1, 9.2
	case "airport":
		return 20.0, 14.0, 7.4, 3, 12.8
	case "victorian":
		return 13.0, 12.5, 9.0, 2, 14.0
	default: // brick
		return 14.0, 12.0, 8.2, 2, 14.5
	}
}

func mfstPresetDefaultColors(preset string) (wall, door, trim, roof, light string) {
	switch preset {
	case "modern":
		return "#c4c7cc", "#d4221a", "#3d434c", "#4a5058", "#ff3b1f"
	case "rural":
		return "#d6cfc2", "#b8251e", "#4d382c", "#5e666e", "#ff9d1a"
	case "airport":
		return "#e0b820", "#d62418", "#2e343c", "#525962", "#ffaa00"
	case "victorian":
		return "#8c3528", "#a8201a", "#b86b4b", "#3b3538", "#ffaa33"
	default: // brick
		return "#9b3a2e", "#c8231c", "#c8bfb0", "#3e4248", "#ff2a1a"
	}
}

// DefaultMeshFirestationOptions returns the default urban red-brick firehouse generator options.
func DefaultMeshFirestationOptions() MeshFirestationOptions {
	w, d, h, bays, th := MeshFirestationPresetDefaults(mfstDefaultPreset)
	return MeshFirestationOptions{
		Preset:      mfstDefaultPreset,
		Width:       w,
		Depth:       d,
		Height:      h,
		Bays:        bays,
		TowerHeight: th,
		DoorOpen:    mfstDefaultDoorOpen,
		Segments:    mfstDefaultSegments,
		Seed:        mfstDefaultSeed,
	}
}

// MeshFirestationReport summarizes a BuildMeshFirestation or WriteMeshFirestationGLB run.
type MeshFirestationReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Bays        int        `json:"bays"`
	TowerHeight float64    `json:"towerHeight"`
	DoorOpen    float64    `json:"doorOpen"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mfstNormalizedOpts struct {
	preset      string
	width       float64
	depth       float64
	height      float64
	bays        int
	towerHeight float64
	doorOpen    float64
	segments    int
	seed        int64
	wallColor   [3]float64
	doorColor   [3]float64
	trimColor   [3]float64
	roofColor   [3]float64
	lightColor  [3]float64
}

func mfstNormalizeOptions(opts MeshFirestationOptions) (mfstNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mfstDefaultPreset
	}
	switch preset {
	case "brick", "modern", "rural", "airport", "victorian":
	default:
		return mfstNormalizedOpts{}, fmt.Errorf("gen mesh firestation: unsupported preset %q (want brick, modern, rural, airport, or victorian)", opts.Preset)
	}

	defW, defD, defH, defBays, defTH := MeshFirestationPresetDefaults(preset)

	width := opts.Width
	if width == 0 {
		width = defW
	}
	if !mfstIsFinite(width) || width <= 0 {
		return mfstNormalizedOpts{}, fmt.Errorf("gen mesh firestation: width must be finite and > 0, got %v", opts.Width)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	if !mfstIsFinite(depth) || depth <= 0 {
		return mfstNormalizedOpts{}, fmt.Errorf("gen mesh firestation: depth must be finite and > 0, got %v", opts.Depth)
	}

	height := opts.Height
	if height == 0 {
		height = defH
	}
	if !mfstIsFinite(height) || height <= 0 {
		return mfstNormalizedOpts{}, fmt.Errorf("gen mesh firestation: height must be finite and > 0, got %v", opts.Height)
	}

	bays := opts.Bays
	if bays == 0 {
		bays = defBays
	}
	if bays < mfstMinBays || bays > mfstMaxBays {
		return mfstNormalizedOpts{}, fmt.Errorf("gen mesh firestation: bays must be in [%d, %d], got %d", mfstMinBays, mfstMaxBays, opts.Bays)
	}

	towerHeight := opts.TowerHeight
	if towerHeight == 0 {
		towerHeight = defTH
	}
	if !mfstIsFinite(towerHeight) || towerHeight < 0 {
		return mfstNormalizedOpts{}, fmt.Errorf("gen mesh firestation: tower-height must be finite and >= 0, got %v", opts.TowerHeight)
	}

	if !mfstIsFinite(opts.DoorOpen) || opts.DoorOpen < 0 || opts.DoorOpen > 1 {
		return mfstNormalizedOpts{}, fmt.Errorf("gen mesh firestation: door-open must be finite and in [0, 1], got %v", opts.DoorOpen)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mfstDefaultSegments
	}
	if segments < mfstMinSegments || segments > mfstMaxSegments {
		return mfstNormalizedOpts{}, fmt.Errorf("gen mesh firestation: segments must be in [%d, %d], got %d", mfstMinSegments, mfstMaxSegments, opts.Segments)
	}

	defWall, defDoor, defTrim, defRoof, defLight := mfstPresetDefaultColors(preset)

	parseColor := func(label, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mfstParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	wallColor, err := parseColor("wall-color", opts.WallColor, defWall)
	if err != nil {
		return mfstNormalizedOpts{}, err
	}
	doorColor, err := parseColor("door-color", opts.DoorColor, defDoor)
	if err != nil {
		return mfstNormalizedOpts{}, err
	}
	trimColor, err := parseColor("trim-color", opts.TrimColor, defTrim)
	if err != nil {
		return mfstNormalizedOpts{}, err
	}
	roofColor, err := parseColor("roof-color", opts.RoofColor, defRoof)
	if err != nil {
		return mfstNormalizedOpts{}, err
	}
	lightColor, err := parseColor("light-color", opts.LightColor, defLight)
	if err != nil {
		return mfstNormalizedOpts{}, err
	}

	return mfstNormalizedOpts{
		preset:      preset,
		width:       width,
		depth:       depth,
		height:      height,
		bays:        bays,
		towerHeight: towerHeight,
		doorOpen:    opts.DoorOpen,
		segments:    segments,
		seed:        opts.Seed,
		wallColor:   wallColor,
		doorColor:   doorColor,
		trimColor:   trimColor,
		roofColor:   roofColor,
		lightColor:  lightColor,
	}, nil
}

type mfstSceneMeshes struct {
	wall     *mfstSubmesh
	door     *mfstSubmesh
	trim     *mfstSubmesh
	roof     *mfstSubmesh
	glass    *mfstSubmesh
	light    *mfstSubmesh
	interior *mfstSubmesh
}

// BuildMeshFirestation constructs a deterministic procedural fire station building model.
func BuildMeshFirestation(opts MeshFirestationOptions) (*scenemodel.Built, MeshFirestationReport, error) {
	cfg, err := mfstNormalizeOptions(opts)
	if err != nil {
		return nil, MeshFirestationReport{}, err
	}

	ms := &mfstSceneMeshes{
		wall:     &mfstSubmesh{},
		door:     &mfstSubmesh{},
		trim:     &mfstSubmesh{},
		roof:     &mfstSubmesh{},
		glass:    &mfstSubmesh{},
		light:    &mfstSubmesh{},
		interior: &mfstSubmesh{},
	}
	rng := mfstNewRNG(cfg.seed)

	switch cfg.preset {
	case "brick":
		mfstBuildBrick(cfg, rng, ms)
	case "modern":
		mfstBuildModern(cfg, rng, ms)
	case "rural":
		mfstBuildRural(cfg, rng, ms)
	case "airport":
		mfstBuildAirport(cfg, rng, ms)
	case "victorian":
		mfstBuildVictorian(cfg, rng, ms)
	}

	// Material properties tuned per architectural preset.
	wallRough, wallMetal := float32(0.84), float32(0.02)
	doorRough, doorMetal := float32(0.36), float32(0.24)
	trimRough, trimMetal := float32(0.62), float32(0.18)
	roofRough, roofMetal := float32(0.76), float32(0.12)
	switch cfg.preset {
	case "modern":
		wallRough, wallMetal = 0.74, 0.06
		doorRough, doorMetal = 0.30, 0.38
		trimRough, trimMetal = 0.36, 0.72
		roofRough, roofMetal = 0.78, 0.14
	case "rural":
		wallRough, wallMetal = 0.80, 0.02
		doorRough, doorMetal = 0.48, 0.08
		trimRough, trimMetal = 0.68, 0.12
		roofRough, roofMetal = 0.44, 0.62
	case "airport":
		wallRough, wallMetal = 0.46, 0.22
		doorRough, doorMetal = 0.32, 0.36
		trimRough, trimMetal = 0.38, 0.68
		roofRough, roofMetal = 0.50, 0.52
	case "victorian":
		wallRough, wallMetal = 0.86, 0.02
		doorRough, doorMetal = 0.42, 0.12
		trimRough, trimMetal = 0.74, 0.05
		roofRough, roofMetal = 0.72, 0.10
	}

	type matEntry struct {
		sub *mfstSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{
			sub: ms.wall,
			mat: scenemodel.Material{
				Name: "firestation_wall",
				BaseColor: math3d.Vec4{
					X: float32(cfg.wallColor[0]),
					Y: float32(cfg.wallColor[1]),
					Z: float32(cfg.wallColor[2]),
					W: 1.0,
				},
				Roughness: wallRough,
				Metallic:  wallMetal,
			},
		},
		{
			sub: ms.door,
			mat: scenemodel.Material{
				Name: "firestation_door",
				BaseColor: math3d.Vec4{
					X: float32(cfg.doorColor[0]),
					Y: float32(cfg.doorColor[1]),
					Z: float32(cfg.doorColor[2]),
					W: 1.0,
				},
				Roughness: doorRough,
				Metallic:  doorMetal,
			},
		},
		{
			sub: ms.trim,
			mat: scenemodel.Material{
				Name: "firestation_trim",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Roughness: trimRough,
				Metallic:  trimMetal,
			},
		},
		{
			sub: ms.roof,
			mat: scenemodel.Material{
				Name: "firestation_roof",
				BaseColor: math3d.Vec4{
					X: float32(cfg.roofColor[0]),
					Y: float32(cfg.roofColor[1]),
					Z: float32(cfg.roofColor[2]),
					W: 1.0,
				},
				Roughness: roofRough,
				Metallic:  roofMetal,
			},
		},
		{
			sub: ms.glass,
			mat: scenemodel.Material{
				Name:      "firestation_glass",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.16, Z: 0.24, W: 1.0},
				Roughness: 0.10,
				Metallic:  0.18,
			},
		},
		{
			sub: ms.light,
			mat: scenemodel.Material{
				Name: "firestation_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Roughness: 0.20,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * 2.6,
					Y: float32(cfg.lightColor[1]) * 2.6,
					Z: float32(cfg.lightColor[2]) * 2.6,
				},
			},
		},
		{
			sub: ms.interior,
			mat: scenemodel.Material{
				Name:      "firestation_interior",
				BaseColor: math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.04,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("firestation")
	if err := root.AddChild(node); err != nil {
		return nil, MeshFirestationReport{}, fmt.Errorf("gen mesh firestation: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"firestation": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "firestation",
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

	rep := MeshFirestationReport{
		Preset:      cfg.preset,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Bays:        cfg.bays,
		TowerHeight: cfg.towerHeight,
		DoorOpen:    cfg.doorOpen,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mfstCleanVec3(bMin),
		BoundsMax:   mfstCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshFirestationGLB generates a procedural fire station building and writes it atomically to outPath.
func WriteMeshFirestationGLB(outPath string, opts MeshFirestationOptions) (MeshFirestationReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshFirestationReport{}, errors.New("gen mesh firestation: output path is required")
	}

	built, rep, err := BuildMeshFirestation(opts)
	if err != nil {
		return MeshFirestationReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFirestationReport{}, fmt.Errorf("gen mesh firestation: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFirestationReport{}, fmt.Errorf("gen mesh firestation: mkdir: %w", err)
	}
	if err := mfstWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFirestationReport{}, fmt.Errorf("gen mesh firestation: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Preset Builders
// ============================================================================

// mfstBayLayout computes X intervals [x0, x1] for apparatus bays along a front span.
type mfstBaySlot struct {
	x0, x1 float64
	cx     float64
	w      float64
}

func mfstComputeBaySlots(spanX0, spanX1 float64, bays int, marginRatio, pierRatio float64) []mfstBaySlot {
	totalW := spanX1 - spanX0
	margin := totalW * marginRatio
	usable := totalW - 2*margin
	if usable < 1.0 {
		usable = totalW * 0.8
		margin = totalW * 0.1
	}
	pierW := usable * pierRatio / float64(bays+1)
	if bays == 1 {
		pierW = 0
	}
	bayW := (usable - pierW*float64(bays-1)) / float64(bays)
	slots := make([]mfstBaySlot, bays)
	x := spanX0 + margin
	for i := 0; i < bays; i++ {
		slots[i] = mfstBaySlot{
			x0: x,
			x1: x + bayW,
			cx: x + 0.5*bayW,
			w:  bayW,
		}
		x += bayW + pierW
	}
	return slots
}

// mfstBuildBayShell constructs the main building volume with genuine recessed apparatus bay openings,
// interior dark concrete cavities, and glowing interior bay ceiling strips.
func mfstBuildBayShell(ms *mfstSceneMeshes, x0, x1, baseY, topY, zBack, zFront, bayH, bayDepth float64, slots []mfstBaySlot) {
	w := x1 - x0
	d := zFront - zBack
	wallT := math.Max(0.32, math.Min(0.55, w*0.035))
	if bayDepth > d-wallT*2 {
		bayDepth = d - wallT*2
	}
	if bayDepth < 1.2 {
		bayDepth = 1.2
	}
	zCavityBack := zFront - bayDepth
	bayTopY := baseY + bayH
	if bayTopY > topY-0.4 {
		bayTopY = topY - 0.4
	}

	// Solid rear mass behind the apparatus bay cavity.
	mfstAddBox(ms.wall, x0, baseY, zBack, x1, topY, zCavityBack)

	// Left and right side walls along the apparatus bay depth.
	mfstAddBox(ms.wall, x0, baseY, zCavityBack, x0+wallT, topY, zFront)
	mfstAddBox(ms.wall, x1-wallT, baseY, zCavityBack, x1, topY, zFront)

	// Upper facade mass above the apparatus bay portals.
	mfstAddBox(ms.wall, x0+wallT, bayTopY, zCavityBack, x1-wallT, topY, zFront)

	// Front piers around and between bay openings.
	pierDepth := math.Max(0.45, wallT*1.15)
	zPierBack := zFront - pierDepth
	curX := x0 + wallT
	for _, s := range slots {
		if s.x0 > curX+0.02 {
			mfstAddBox(ms.wall, curX, baseY, zPierBack, s.x0, bayTopY, zFront)
		}
		curX = s.x1
	}
	if curX < x1-wallT-0.02 {
		mfstAddBox(ms.wall, curX, baseY, zPierBack, x1-wallT, bayTopY, zFront)
	}

	// Interior recessed apparatus bay lining (floor, rear wall, ceiling, and illuminated strip fixtures).
	mfstAddBox(ms.interior, x0+wallT, baseY, zCavityBack, x1-wallT, baseY+0.06, zFront-0.02)
	mfstAddBox(ms.interior, x0+wallT, baseY+0.06, zCavityBack, x1-wallT, bayTopY, zCavityBack+0.08)
	mfstAddBox(ms.interior, x0+wallT, bayTopY-0.08, zCavityBack, x1-wallT, bayTopY, zFront-0.05)

	// Emissive interior bay ceiling light strips visible when doors are open.
	for _, s := range slots {
		stripW := s.w * 0.42
		mfstAddBox(ms.light,
			s.cx-stripW*0.5, bayTopY-0.14, zCavityBack+bayDepth*0.24,
			s.cx+stripW*0.5, bayTopY-0.08, zCavityBack+bayDepth*0.72)
	}
}

// mfstBuildOverheadDoor adds a sectional overhead roll-up door with glazed pane row.
// doorOpen in [0,1] raises the door vertically into the bay header.
func mfstBuildOverheadDoor(ms *mfstSceneMeshes, x0, x1, baseY, bayH, zDoor, doorOpen float64, glassRows int) {
	w := x1 - x0
	visH := bayH * (1.0 - 0.84*doorOpen)
	if visH < 0.25 {
		return
	}
	yBottom := baseY + bayH - visH
	doorT := 0.11

	// Door frame jambs & lintel track.
	frameW := math.Min(0.14, w*0.045)
	mfstAddBox(ms.trim, x0, baseY, zDoor-0.08, x0+frameW, baseY+bayH, zDoor+0.08)
	mfstAddBox(ms.trim, x1-frameW, baseY, zDoor-0.08, x1, baseY+bayH, zDoor+0.08)
	mfstAddBox(ms.trim, x0, baseY+bayH-frameW, zDoor-0.08, x1, baseY+bayH, zDoor+0.08)

	// Sectional panels.
	inX0 := x0 + frameW
	inX1 := x1 - frameW
	inW := inX1 - inX0
	if inW < 0.2 {
		return
	}

	sections := 5
	secH := bayH / float64(sections)
	for i := 0; i < sections; i++ {
		sy0 := yBottom + float64(i)*secH
		sy1 := sy0 + secH - 0.03
		if sy0 >= baseY+bayH-frameW {
			break
		}
		if sy1 > baseY+bayH-frameW {
			sy1 = baseY + bayH - frameW
		}
		if sy1-sy0 < 0.08 {
			continue
		}

		isGlassRow := i >= sections-glassRows-1 && i < sections-1
		if isGlassRow {
			// Perimeter rail + glazed panes.
			mfstAddBox(ms.door, inX0, sy0, zDoor-doorT*0.5, inX1, sy0+0.07, zDoor+doorT*0.5)
			mfstAddBox(ms.door, inX0, sy1-0.07, zDoor-doorT*0.5, inX1, sy1, zDoor+doorT*0.5)
			panes := 4
			paneW := inW / float64(panes)
			for p := 0; p < panes; p++ {
				px0 := inX0 + float64(p)*paneW
				px1 := px0 + paneW
				mfstAddBox(ms.door, px0, sy0, zDoor-doorT*0.5, px0+0.06, sy1, zDoor+doorT*0.5)
				if p == panes-1 {
					mfstAddBox(ms.door, px1-0.06, sy0, zDoor-doorT*0.5, px1, sy1, zDoor+doorT*0.5)
				}
				mfstAddBox(ms.glass, px0+0.06, sy0+0.07, zDoor-0.025, px1-0.06, sy1-0.07, zDoor+0.025)
			}
		} else {
			mfstAddBox(ms.door, inX0, sy0, zDoor-doorT*0.5, inX1, sy1, zDoor+doorT*0.5)
			// Horizontal seam trim.
			mfstAddBox(ms.trim, inX0, sy1, zDoor-doorT*0.35, inX1, sy1+0.03, zDoor+doorT*0.45)
		}
	}
}

// mfstBuildCarriageDoors adds twin outward-swinging hinged red firehouse carriage doors with upper glazing.
func mfstBuildCarriageDoors(ms *mfstSceneMeshes, x0, x1, baseY, bayH, zDoor, doorOpen float64) {
	w := x1 - x0
	frameW := math.Min(0.14, w*0.045)
	mfstAddBox(ms.trim, x0, baseY, zDoor-0.08, x0+frameW, baseY+bayH, zDoor+0.08)
	mfstAddBox(ms.trim, x1-frameW, baseY, zDoor-0.08, x1, baseY+bayH, zDoor+0.08)

	leafW := (w - 2*frameW) * 0.5
	leafH := bayH - 0.06
	leafT := 0.11
	swingAngle := doorOpen * (math.Pi * 0.44) // Up to ~80 degrees outward.

	// Left leaf hinged at (x0+frameW, zDoor), swinging outward (+Z) to the left (-X).
	for side := 0; side < 2; side++ {
		var hingeX, dirX, yaw float64
		if side == 0 {
			hingeX = x0 + frameW
			dirX = 1.0
			yaw = -swingAngle
		} else {
			hingeX = x1 - frameW
			dirX = -1.0
			yaw = swingAngle
		}
		cosY, sinY := math.Cos(yaw), math.Sin(yaw)
		// Local offset from hinge along door width is u in [0, leafW].
		placeLocalBox := func(sub *mfstSubmesh, u0, u1, ly0, ly1, lz0, lz1 float64) {
			um := 0.5 * (u0 + u1) * dirX
			zm := 0.5 * (lz0 + lz1)
			cx := hingeX + um*cosY - zm*sinY
			cz := zDoor + um*sinY + zm*cosY
			cy := baseY + 0.5*(ly0+ly1)
			mfstAddRotatedBox(sub, cx, cy, cz, math.Abs(u1-u0), ly1-ly0, lz1-lz0, -yaw)
		}

		// Lower solid red door panel + upper framed glass window.
		splitY := leafH * 0.58
		placeLocalBox(ms.door, 0.01, leafW-0.01, 0.02, splitY, -leafT*0.5, leafT*0.5)
		// Decorative recessed molding border on lower panel.
		placeLocalBox(ms.trim, leafW*0.14, leafW*0.86, 0.18, splitY-0.16, leafT*0.35, leafT*0.62)
		// Upper window rails & stiles.
		placeLocalBox(ms.door, 0.01, leafW-0.01, splitY, splitY+0.12, -leafT*0.5, leafT*0.5)
		placeLocalBox(ms.door, 0.01, leafW-0.01, leafH-0.12, leafH, -leafT*0.5, leafT*0.5)
		placeLocalBox(ms.door, 0.01, 0.13, splitY, leafH, -leafT*0.5, leafT*0.5)
		placeLocalBox(ms.door, leafW-0.13, leafW-0.01, splitY, leafH, -leafT*0.5, leafT*0.5)
		// Glazed upper window pane.
		placeLocalBox(ms.glass, 0.13, leafW-0.13, splitY+0.12, leafH-0.12, -0.025, 0.025)
		// Vertical mullion bar.
		placeLocalBox(ms.door, leafW*0.47, leafW*0.53, splitY+0.12, leafH-0.12, -0.04, 0.04)
	}
}

// mfstAddWindowFront adds a recessed framed window on a +Z or -Z facade.
func mfstAddWindowZ(ms *mfstSceneMeshes, cx, y0, y1, zSurface, w, signZ float64, arched bool, segs int) {
	halfW := w * 0.5
	outZ := zSurface + signZ*0.07
	inZ := zSurface - signZ*0.04
	zMin, zMax := math.Min(inZ, outZ), math.Max(inZ, outZ)

	// Sill & frame.
	mfstAddBox(ms.trim, cx-halfW-0.10, y0-0.10, zMin, cx+halfW+0.10, y0+0.04, zMax+signZ*0.04)
	mfstAddBox(ms.trim, cx-halfW-0.06, y0, zMin, cx-halfW+0.06, y1, zMax)
	mfstAddBox(ms.trim, cx+halfW-0.06, y0, zMin, cx+halfW+0.06, y1, zMax)
	if !arched {
		mfstAddBox(ms.trim, cx-halfW-0.10, y1-0.04, zMin, cx+halfW+0.10, y1+0.12, zMax+signZ*0.03)
	} else {
		archSegs := segs / 2
		if archSegs < 6 {
			archSegs = 6
		}
		mfstAddArchRing(ms.trim, cx, y1-halfW*0.35, zMin, zMax+signZ*0.03, halfW-0.04, halfW+0.12, archSegs)
	}
	// Glass pane + cross mullions.
	gZ0 := zSurface + signZ*0.01
	gZ1 := zSurface + signZ*0.04
	mfstAddBox(ms.glass, cx-halfW+0.05, y0+0.04, math.Min(gZ0, gZ1), cx+halfW-0.05, y1-0.04, math.Max(gZ0, gZ1))
	midY := 0.5 * (y0 + y1)
	mfstAddBox(ms.trim, cx-halfW+0.05, midY-0.03, zMin, cx+halfW-0.05, midY+0.03, zMax)
	mfstAddBox(ms.trim, cx-0.03, y0+0.04, zMin, cx+0.03, y1-0.04, zMax)
}

// mfstAddWindowX adds a framed window on a +X or -X side wall.
func mfstAddWindowX(ms *mfstSceneMeshes, xSurface, y0, y1, cz, w, signX float64) {
	halfW := w * 0.5
	outX := xSurface + signX*0.07
	inX := xSurface - signX*0.04
	xMin, xMax := math.Min(inX, outX), math.Max(inX, outX)

	mfstAddBox(ms.trim, xMin, y0-0.09, cz-halfW-0.08, xMax, y0+0.04, cz+halfW+0.08)
	mfstAddBox(ms.trim, xMin, y1-0.04, cz-halfW-0.08, xMax, y1+0.10, cz+halfW+0.08)
	mfstAddBox(ms.trim, xMin, y0, cz-halfW-0.05, xMax, y1, cz-halfW+0.05)
	mfstAddBox(ms.trim, xMin, y0, cz+halfW-0.05, xMax, y1, cz+halfW+0.05)

	gX0 := xSurface + signX*0.01
	gX1 := xSurface + signX*0.04
	mfstAddBox(ms.glass, math.Min(gX0, gX1), y0+0.04, cz-halfW+0.05, math.Max(gX0, gX1), y1-0.04, cz+halfW-0.05)
	midY := 0.5 * (y0 + y1)
	mfstAddBox(ms.trim, xMin, midY-0.03, cz-halfW+0.05, xMax, midY+0.03, cz+halfW-0.05)
}

// mfstAddQuoins adds alternating limestone corner quoins along a vertical corner edge.
func mfstAddQuoins(m *mfstSubmesh, cornerX, cornerZ, y0, y1, signX, signZ float64, rng *mfstRNG) {
	courseH := 0.42
	n := int((y1 - y0) / courseH)
	for i := 0; i < n; i++ {
		cy0 := y0 + float64(i)*courseH + 0.02
		cy1 := cy0 + courseH - 0.05
		if cy1 > y1 {
			cy1 = y1
		}
		longLen := 0.54 + (rng.Float64()-0.5)*0.03
		shortLen := 0.30
		var lx, lz float64
		if i%2 == 0 {
			lx, lz = longLen, shortLen
		} else {
			lx, lz = shortLen, longLen
		}
		xA := cornerX + signX*0.05
		xB := cornerX - signX*lx
		zA := cornerZ + signZ*0.05
		zB := cornerZ - signZ*lz
		mfstAddBox(m, math.Min(xA, xB), cy0, math.Min(zA, zB), math.Max(xA, xB), cy1, math.Max(zA, zB))
	}
}

// mfstAddSidewalkHydrant adds a classic red cast-iron sidewalk fire hydrant with metallic caps.
func mfstAddSidewalkHydrant(ms *mfstSceneMeshes, x, baseY, z, scale float64, segs int, rng *mfstRNG) {
	s := segs
	if s > 16 {
		s = 16
	}
	if s < 8 {
		s = 8
	}
	h := 0.92 * scale
	rBase := 0.21 * scale
	rBarrel := 0.14 * scale
	// Base flange, barrel, bonnet flange, dome.
	mfstAddCylinder(ms.door, mfstVec3{x, baseY, z}, mfstVec3{x, baseY + 0.12*h, z}, rBase, rBase*0.95, s, 0, true, true)
	mfstAddCylinder(ms.door, mfstVec3{x, baseY + 0.10*h, z}, mfstVec3{x, baseY + 0.72*h, z}, rBarrel, rBarrel*0.96, s, 0, false, true)
	mfstAddCylinder(ms.door, mfstVec3{x, baseY + 0.70*h, z}, mfstVec3{x, baseY + 0.78*h, z}, rBarrel*1.28, rBarrel*1.28, s, 0, true, true)
	mfstAddCylinder(ms.door, mfstVec3{x, baseY + 0.78*h, z}, mfstVec3{x, baseY + 0.92*h, z}, rBarrel*1.05, rBarrel*0.35, s, 0, false, true)
	// Metallic top operating nut.
	rot := rng.Float64() * math.Pi * 0.4
	mfstAddCylinder(ms.trim, mfstVec3{x, baseY + 0.91*h, z}, mfstVec3{x, baseY + h, z}, rBarrel*0.34, rBarrel*0.30, 5, rot, false, true)
	// Side nozzles + front pumper nozzle.
	mfstAddCylinder(ms.trim, mfstVec3{x - rBarrel*0.7, baseY + 0.54*h, z}, mfstVec3{x - rBarrel*1.65, baseY + 0.54*h, z}, rBarrel*0.42, rBarrel*0.40, 8, rot, false, true)
	mfstAddCylinder(ms.trim, mfstVec3{x + rBarrel*0.7, baseY + 0.54*h, z}, mfstVec3{x + rBarrel*1.65, baseY + 0.54*h, z}, rBarrel*0.42, rBarrel*0.40, 8, rot, false, true)
	mfstAddCylinder(ms.trim, mfstVec3{x, baseY + 0.46*h, z + rBarrel*0.7}, mfstVec3{x, baseY + 0.46*h, z + rBarrel*1.75}, rBarrel*0.54, rBarrel*0.50, 8, rot, false, true)
}

// ----------------------------------------------------------------------------
// Preset 1: brick — Classic 2-story red-brick urban firehouse
// ----------------------------------------------------------------------------
func mfstBuildBrick(cfg mfstNormalizedOpts, rng *mfstRNG, ms *mfstSceneMeshes) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	apronH := 0.14
	apronFront := D*0.5 + 2.2

	// Grounded sidewalk & apparatus apron slab (Y = 0..apronH).
	mfstAddBox(ms.roof, -W*0.5-1.1, 0, -D*0.5-0.4, W*0.5+1.1, apronH, apronFront)

	// Main 2-story brick shell with recessed apparatus bays.
	bayH := math.Min(H*0.46, 3.85)
	slots := mfstComputeBaySlots(-W*0.5, W*0.5, cfg.bays, 0.08, 0.14)
	mfstBuildBayShell(ms, -W*0.5, W*0.5, apronH, H, -D*0.5, D*0.5, bayH, math.Min(D*0.45, 4.8), slots)

	// Limestone base water-table plinth & mid-story belt course.
	mfstAddBox(ms.trim, -W*0.5-0.08, apronH, -D*0.5-0.08, W*0.5+0.08, apronH+0.42, D*0.5+0.08)
	midY := apronH + bayH + 0.55
	if midY < H-1.4 {
		mfstAddBox(ms.trim, -W*0.5-0.09, midY, -D*0.5-0.09, W*0.5+0.09, midY+0.24, D*0.5+0.09)
	}

	// Alternating corner stone quoins on all 4 vertical corners.
	mfstAddQuoins(ms.trim, -W*0.5, D*0.5, apronH+0.42, H-0.45, -1, 1, rng)
	mfstAddQuoins(ms.trim, W*0.5, D*0.5, apronH+0.42, H-0.45, 1, 1, rng)
	mfstAddQuoins(ms.trim, -W*0.5, -D*0.5, apronH+0.42, H-0.45, -1, -1, rng)
	mfstAddQuoins(ms.trim, W*0.5, -D*0.5, apronH+0.42, H-0.45, 1, -1, rng)

	// Arched stone portals, red apparatus carriage doors, and flanking glowing red bay warning lights.
	archSegs := cfg.segments
	for _, s := range slots {
		mfstBuildCarriageDoors(ms, s.x0, s.x1, apronH, bayH-0.18, D*0.5-0.14, cfg.doorOpen)
		// Semicircular stone archivolt + keystone over each bay.
		archR := s.w * 0.5
		mfstAddArchRing(ms.trim, s.cx, apronH+bayH-0.28, D*0.5-0.05, D*0.5+0.14, archR-0.08, archR+0.22, archSegs)
		mfstAddBox(ms.trim, s.cx-0.18, apronH+bayH-0.28+archR-0.10, D*0.5-0.04, s.cx+0.18, apronH+bayH-0.28+archR+0.30, D*0.5+0.20)

		// Glowing red bay warning beacons mounted on left & right of each portal.
		for _, sx := range []float64{s.x0 - 0.22, s.x1 + 0.22} {
			if sx > -W*0.5+0.18 && sx < W*0.5-0.18 {
				mfstAddBox(ms.trim, sx-0.08, apronH+bayH-0.65, D*0.5, sx+0.08, apronH+bayH-0.45, D*0.5+0.14)
				mfstAddSphere(ms.light, sx, apronH+bayH-0.55, D*0.5+0.20, 0.11, cfg.segments/2+4)
			}
		}
	}

	// Second-story arched windows on front facade.
	winY0 := midY + 0.55
	winY1 := H - 1.05
	if winY1 > winY0+0.6 {
		winCount := cfg.bays + 2
		if winCount < 3 {
			winCount = 3
		}
		if winCount > 6 {
			winCount = 6
		}
		step := (W - 2.0) / float64(winCount)
		for i := 0; i < winCount; i++ {
			wx := -W*0.5 + 1.0 + (float64(i)+0.5)*step
			mfstAddWindowZ(ms, wx, winY0, winY1, D*0.5, math.Min(1.25, step*0.52), 1, true, cfg.segments)
		}
		// Side wall windows.
		sideWins := 3
		zStep := (D - 2.4) / float64(sideWins)
		for i := 0; i < sideWins; i++ {
			wz := -D*0.5 + 1.2 + (float64(i)+0.5)*zStep
			mfstAddWindowX(ms, -W*0.5, winY0, winY1, wz, 1.15, -1)
			mfstAddWindowX(ms, W*0.5, winY0, winY1, wz, 1.15, 1)
		}
	}

	// Corbelled stone cornice, brick parapet, and flat recessed slate roof.
	mfstAddBox(ms.trim, -W*0.5-0.26, H-0.42, -D*0.5-0.26, W*0.5+0.26, H-0.06, D*0.5+0.26)
	// Dentil corbels along front cornice.
	corbelN := int(W / 0.72)
	for i := 0; i < corbelN; i++ {
		cx := -W*0.5 + (float64(i)+0.5)*(W/float64(corbelN))
		mfstAddBox(ms.trim, cx-0.09, H-0.64, D*0.5, cx+0.09, H-0.42, D*0.5+0.20)
	}
	// Brick parapet wall + central raised pediment plaque.
	parapetH := 0.72
	mfstAddBox(ms.wall, -W*0.5, H-0.06, D*0.5-0.36, W*0.5, H+parapetH, D*0.5)
	mfstAddBox(ms.wall, -W*0.5, H-0.06, -D*0.5, W*0.5, H+parapetH*0.7, -D*0.5+0.36)
	mfstAddBox(ms.wall, -W*0.5, H-0.06, -D*0.5, -W*0.5+0.36, H+parapetH*0.7, D*0.5)
	mfstAddBox(ms.wall, W*0.5-0.36, H-0.06, -D*0.5, W*0.5, H+parapetH*0.7, D*0.5)
	mfstAddBox(ms.roof, -W*0.5+0.32, H-0.12, -D*0.5+0.32, W*0.5-0.32, H+0.05, D*0.5-0.32)
	// Front central pediment crest with red plaque.
	mfstAddBox(ms.wall, -W*0.22, H+parapetH, D*0.5-0.36, W*0.22, H+parapetH+0.78, D*0.5)
	mfstAddBox(ms.trim, -W*0.24, H+parapetH+0.74, D*0.5-0.40, W*0.24, H+parapetH+0.92, D*0.5+0.08)
	mfstAddBox(ms.door, -W*0.16, H+parapetH+0.16, D*0.5, W*0.16, H+parapetH+0.62, D*0.5+0.09)

	// Tall rear square hose-drying bell tower.
	towerTop := math.Max(cfg.towerHeight, H+2.2)
	tw := math.Min(3.4, W*0.28)
	tx0 := -W*0.5 + 0.45
	tx1 := tx0 + tw
	tz0 := -D*0.5 + 0.35
	tz1 := tz0 + tw
	tCapBase := towerTop - 1.65
	if tCapBase < H+1.0 {
		tCapBase = H + 1.0
	}
	// Tower brick shaft & corner quoins.
	mfstAddBox(ms.wall, tx0, H-0.1, tz0, tx1, tCapBase, tz1)
	mfstAddQuoins(ms.trim, tx0, tz1, H, tCapBase-0.4, -1, 1, rng)
	mfstAddQuoins(ms.trim, tx1, tz1, H, tCapBase-0.4, 1, 1, rng)
	mfstAddQuoins(ms.trim, tx0, tz0, H, tCapBase-0.4, -1, -1, rng)
	mfstAddQuoins(ms.trim, tx1, tz0, H, tCapBase-0.4, 1, -1, rng)

	// Hose-drying louver slots on tower faces.
	tcx := 0.5 * (tx0 + tx1)
	tcz := 0.5 * (tz0 + tz1)
	louverY0 := H + 0.9
	louverY1 := tCapBase - 1.15
	if louverY1 > louverY0+0.6 {
		mfstAddBox(ms.interior, tcx-0.42, louverY0, tz1-0.02, tcx+0.42, louverY1, tz1+0.05)
		mfstAddBox(ms.interior, tcx-0.42, louverY0, tz0-0.05, tcx+0.42, louverY1, tz0+0.02)
		mfstAddBox(ms.interior, tx0-0.05, louverY0, tcz-0.42, tx0+0.02, louverY1, tcz+0.42)
		mfstAddBox(ms.interior, tx1-0.02, louverY0, tcz-0.42, tx1+0.05, louverY1, tcz+0.42)
		// Horizontal louver slats.
		slats := int((louverY1 - louverY0) / 0.28)
		for i := 0; i < slats; i++ {
			sy := louverY0 + 0.14 + float64(i)*0.28
			mfstAddBox(ms.trim, tcx-0.44, sy-0.03, tz1, tcx+0.44, sy+0.03, tz1+0.08)
			mfstAddBox(ms.trim, tx0-0.08, sy-0.03, tcz-0.44, tx0, sy+0.03, tcz+0.44)
		}
	}

	// Belfry cornice, open bell silhouette, and pyramidal slate roof reaching towerTop.
	mfstAddBox(ms.trim, tx0-0.22, tCapBase-0.22, tz0-0.22, tx1+0.22, tCapBase+0.06, tz1+0.22)
	mfstAddCylinder(ms.trim, mfstVec3{tcx, tCapBase - 0.85, tcz}, mfstVec3{tcx, tCapBase - 0.30, tcz}, 0.38, 0.18, cfg.segments/2+4, 0, true, true)
	mfstAddPyramid(ms.roof, tcx, tCapBase+0.04, tcz, tw*0.5+0.24, tw*0.5+0.24, towerTop)

	// Rooftop siren / radio antenna mast on the opposite roof corner.
	mastX := W*0.5 - 1.35
	mastZ := -D*0.5 + 1.45
	mastH := math.Min(towerTop-0.4, H+3.6)
	mastRot := rng.Float64() * math.Pi
	mfstAddCylinder(ms.trim, mfstVec3{mastX, H, mastZ}, mfstVec3{mastX, mastH, mastZ}, 0.10, 0.045, 8, mastRot, true, true)
	// Cross-arms & rooftop warning beacon.
	mfstAddRotatedBox(ms.trim, mastX, mastH-0.55, mastZ, 1.35, 0.06, 0.06, mastRot)
	mfstAddRotatedBox(ms.trim, mastX, mastH-0.95, mastZ, 0.06, 0.06, 1.05, mastRot)
	mfstAddSphere(ms.light, mastX, mastH+0.10, mastZ, 0.13, cfg.segments/2+4)

	// Sidewalk fire hydrant on front-right sidewalk apron.
	mfstAddSidewalkHydrant(ms, W*0.5+0.55, apronH, D*0.5+1.35, 1.0, cfg.segments, rng)
}

// ----------------------------------------------------------------------------
// Preset 2: modern — Sleek concrete-and-steel municipal fire station
// ----------------------------------------------------------------------------
func mfstBuildModern(cfg mfstNormalizedOpts, rng *mfstRNG, ms *mfstSceneMeshes) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	apronH := 0.12
	apronFront := D*0.5 + 2.8

	// Expansive concrete apron.
	mfstAddBox(ms.roof, -W*0.5-1.2, 0, -D*0.5-0.6, W*0.5+1.2, apronH, apronFront)

	// Main architectural concrete apparatus hall.
	bayH := math.Min(H*0.58, 4.35)
	slots := mfstComputeBaySlots(-W*0.5, W*0.5, cfg.bays, 0.06, 0.10)
	mfstBuildBayShell(ms, -W*0.5, W*0.5, apronH, H, -D*0.5, D*0.5, bayH, math.Min(D*0.48, 5.4), slots)

	// Glazed overhead roll-up bay doors + safety bollards + LED dispatch light bars.
	for i, s := range slots {
		mfstBuildOverheadDoor(ms, s.x0, s.x1, apronH, bayH, D*0.5-0.12, cfg.doorOpen, 2)
		// Sleek LED dispatch bar above each bay.
		mfstAddBox(ms.trim, s.cx-0.65, apronH+bayH+0.18, D*0.5, s.cx+0.65, apronH+bayH+0.36, D*0.5+0.12)
		mfstAddBox(ms.light, s.cx-0.58, apronH+bayH+0.21, D*0.5+0.11, s.cx+0.58, apronH+bayH+0.33, D*0.5+0.16)

		// Steel safety bollards flanking bay entrances.
		bZ := D*0.5 + 0.55
		mfstAddCylinder(ms.door, mfstVec3{s.x0 - 0.18, apronH, bZ}, mfstVec3{s.x0 - 0.18, apronH + 0.92, bZ}, 0.09, 0.09, 10, 0, true, true)
		if i == len(slots)-1 {
			mfstAddCylinder(ms.door, mfstVec3{s.x1 + 0.18, apronH, bZ}, mfstVec3{s.x1 + 0.18, apronH + 0.92, bZ}, 0.09, 0.09, 10, 0, true, true)
		}
	}

	// Cantilevered steel-and-red-fascia canopy projecting over the apparatus bays.
	canopyY0 := apronH + bayH + 0.42
	canopyY1 := canopyY0 + 0.44
	canopyZ := D*0.5 + 2.15
	mfstAddBox(ms.trim, -W*0.5-0.25, canopyY0, D*0.5, W*0.5+0.25, canopyY1-0.14, canopyZ)
	mfstAddBox(ms.door, -W*0.5-0.28, canopyY1-0.16, D*0.5, W*0.5+0.28, canopyY1+0.04, canopyZ+0.06)
	// Angled steel tension rods supporting the cantilevered canopy.
	rodCount := cfg.bays + 1
	for i := 0; i < rodCount; i++ {
		rx := -W*0.44 + float64(i)*(W*0.88/float64(rodCount-1))
		if rodCount == 1 {
			rx = 0
		}
		mfstAddCylinder(ms.trim, mfstVec3{rx, H - 0.55, D * 0.5}, mfstVec3{rx, canopyY1, canopyZ - 0.25}, 0.045, 0.045, 8, 0, true, true)
	}

	// Upper ribbon curtain-wall glazing across front & sides.
	ribY0 := canopyY1 + 0.35
	ribY1 := H - 0.72
	if ribY1 > ribY0+0.45 {
		mfstAddBox(ms.glass, -W*0.45, ribY0, D*0.5-0.02, W*0.45, ribY1, D*0.5+0.05)
		mullions := cfg.bays*2 + 3
		for i := 0; i <= mullions; i++ {
			mx := -W*0.45 + float64(i)*(W*0.90/float64(mullions))
			mfstAddBox(ms.trim, mx-0.04, ribY0-0.04, D*0.5-0.02, mx+0.04, ribY1+0.04, D*0.5+0.10)
		}
		mfstAddBox(ms.trim, -W*0.46, ribY0-0.06, D*0.5-0.02, W*0.46, ribY0+0.04, D*0.5+0.12)
		mfstAddBox(ms.trim, -W*0.46, ribY1-0.04, D*0.5-0.02, W*0.46, ribY1+0.06, D*0.5+0.12)

		// Side curtain walls.
		mfstAddBox(ms.glass, -W*0.5-0.05, ribY0, -D*0.35, -W*0.5+0.02, ribY1, D*0.35)
		mfstAddBox(ms.glass, W*0.5-0.02, ribY0, -D*0.35, W*0.5+0.05, ribY1, D*0.35)
	}

	// Bold red accent fascia band wrapping the roofline + vertical architectural red fin.
	mfstAddBox(ms.door, -W*0.5-0.16, H-0.55, -D*0.5-0.16, W*0.5+0.16, H+0.18, D*0.5+0.16)
	mfstAddBox(ms.roof, -W*0.5+0.12, H+0.02, -D*0.5+0.12, W*0.5-0.12, H+0.20, D*0.5-0.12)
	// Vertical red architectural accent fin on the right corner.
	finX := W*0.5 + 0.04
	mfstAddBox(ms.door, finX, apronH, D*0.5-0.65, finX+0.34, H+0.55, D*0.5+0.45)

	// Concrete-and-steel drill/training tower at the rear-right.
	towerTop := math.Max(cfg.towerHeight, H+2.0)
	tw := math.Min(3.8, W*0.24)
	tx1 := W*0.5 - 0.45
	tx0 := tx1 - tw
	tz0 := -D*0.5 + 0.35
	tz1 := tz0 + tw
	mfstAddBox(ms.wall, tx0, H-0.1, tz0, tx1, towerTop-0.35, tz1)
	mfstAddBox(ms.door, tx0-0.10, towerTop-0.42, tz0-0.10, tx1+0.10, towerTop, tz1+0.10)
	mfstAddBox(ms.roof, tx0+0.15, towerTop-0.10, tz0+0.15, tx1-0.15, towerTop+0.02, tz1-0.15)

	// Exterior steel training balconies and practice windows on the tower front face.
	tcx := 0.5 * (tx0 + tx1)
	levels := int((towerTop - H) / 2.6)
	if levels < 1 {
		levels = 1
	}
	for lv := 0; lv < levels; lv++ {
		ly := H + 0.45 + float64(lv)*2.5
		if ly+1.6 > towerTop-0.5 {
			break
		}
		// Steel landing deck + safety railing.
		mfstAddBox(ms.trim, tx0-0.15, ly, tz1, tx1+0.15, ly+0.14, tz1+0.95)
		mfstAddBox(ms.trim, tx0-0.15, ly+0.92, tz1+0.87, tx1+0.15, ly+0.98, tz1+0.95)
		mfstAddBox(ms.trim, tx0-0.15, ly+0.14, tz1+0.87, tx0-0.07, ly+0.98, tz1+0.95)
		mfstAddBox(ms.trim, tx1+0.07, ly+0.14, tz1+0.87, tx1+0.15, ly+0.98, tz1+0.95)
		// Tower practice window.
		mfstAddWindowZ(ms, tcx, ly+0.25, ly+1.55, tz1, tw*0.44, 1, false, cfg.segments)
	}

	// Rooftop HVAC unit + warning beacon on tower.
	hvacX := -W*0.24 + (rng.Float64()-0.5)*0.4
	mfstAddBox(ms.trim, hvacX-1.1, H+0.18, -D*0.22, hvacX+1.1, H+0.95, D*0.12)
	mfstAddSphere(ms.light, tcx, towerTop+0.14, 0.5*(tz0+tz1), 0.14, cfg.segments/2+4)
}

// ----------------------------------------------------------------------------
// Preset 3: rural — Compact painted clapboard & corrugated-roof volunteer fire barn
// ----------------------------------------------------------------------------
func mfstBuildRural(cfg mfstNormalizedOpts, rng *mfstRNG, ms *mfstSceneMeshes) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	apronH := 0.10
	eaveY := H * 0.66
	if eaveY < 3.4 {
		eaveY = 3.4
	}
	if eaveY > H-0.8 {
		eaveY = H - 0.8
	}

	// Concrete gravel-edge pad & timber foundation sill.
	mfstAddBox(ms.roof, -W*0.5-0.8, 0, -D*0.5-0.4, W*0.5+0.8, apronH, D*0.5+2.0)
	mfstAddBox(ms.trim, -W*0.5-0.05, apronH, -D*0.5-0.05, W*0.5+0.05, apronH+0.24, D*0.5+0.05)

	// Main barn shell with wide apparatus bay(s).
	bayH := math.Min(eaveY-apronH-0.45, 3.6)
	slots := mfstComputeBaySlots(-W*0.5, W*0.5, cfg.bays, 0.12, 0.10)
	mfstBuildBayShell(ms, -W*0.5, W*0.5, apronH, eaveY, -D*0.5, D*0.5, bayH, math.Min(D*0.52, 5.2), slots)

	// Triangular gable end walls (front +Z and rear -Z) from eaveY up to H.
	mfstAddGableWallZ(ms.wall, -W*0.5, W*0.5, eaveY, H, D*0.5-0.32, D*0.5)
	mfstAddGableWallZ(ms.wall, -W*0.5, W*0.5, eaveY, H, -D*0.5, -D*0.5+0.32)

	// Horizontal clapboard siding relief strips along side walls.
	courseStep := 0.34
	for y := apronH + 0.32; y < eaveY-0.12; y += courseStep {
		mfstAddBox(ms.wall, -W*0.5-0.04, y, -D*0.5, -W*0.5+0.02, y+0.09, D*0.5)
		mfstAddBox(ms.wall, W*0.5-0.02, y, -D*0.5, W*0.5+0.04, y+0.09, D*0.5)
	}
	// Vertical timber corner trim boards.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * W * 0.5
			cz := sz * D * 0.5
			mfstAddBox(ms.trim, cx-0.12, apronH, cz-0.12, cx+0.12, eaveY, cz+0.12)
		}
	}

	// Apparatus bay overhead barn doors with red cross-braced wood panels + upper glass panes.
	for _, s := range slots {
		mfstBuildOverheadDoor(ms, s.x0, s.x1, apronH, bayH, D*0.5-0.10, cfg.doorOpen, 1)
		// Gooseneck / barn warning light above each bay.
		mfstAddBox(ms.trim, s.cx-0.10, apronH+bayH+0.18, D*0.5, s.cx+0.10, apronH+bayH+0.32, D*0.5+0.26)
		mfstAddSphere(ms.light, s.cx, apronH+bayH+0.16, D*0.5+0.24, 0.13, cfg.segments/2+4)
	}

	// Decorative gable sign board ("VOLUNTEER FIRE") in red.
	signY0 := eaveY + (H-eaveY)*0.18
	signY1 := signY0 + math.Min(0.68, (H-eaveY)*0.34)
	mfstAddBox(ms.door, -W*0.26, signY0, D*0.5, W*0.26, signY1, D*0.5+0.09)
	mfstAddBox(ms.trim, -W*0.28, signY0-0.05, D*0.5, W*0.28, signY0, D*0.5+0.11)
	mfstAddBox(ms.trim, -W*0.28, signY1, D*0.5, W*0.28, signY1+0.05, D*0.5+0.11)

	// Side barn windows + side personnel door.
	sideWinY0 := apronH + 1.25
	sideWinY1 := math.Min(eaveY-0.55, sideWinY0+1.35)
	if sideWinY1 > sideWinY0+0.4 {
		for _, wz := range []float64{-D * 0.25, D * 0.22} {
			mfstAddWindowX(ms, -W*0.5, sideWinY0, sideWinY1, wz, 1.15, -1)
			mfstAddWindowX(ms, W*0.5, sideWinY0, sideWinY1, wz, 1.15, 1)
		}
	}
	// Side personnel door on -X wall.
	mfstAddBox(ms.door, -W*0.5-0.06, apronH, -D*0.04, -W*0.5+0.04, apronH+2.15, D*0.04+0.92)
	mfstAddBox(ms.trim, -W*0.5-0.09, apronH, -D*0.04-0.08, -W*0.5+0.02, apronH+2.22, -D*0.04)
	mfstAddBox(ms.trim, -W*0.5-0.09, apronH, D*0.04+0.92, -W*0.5+0.02, apronH+2.22, D*0.04+1.00)

	// Pitched corrugated-metal gable roof with overhanging eaves & ridge ribs.
	overX, overZ := 0.55, 0.50
	mfstAddGableRoof(ms.roof, -W*0.5, W*0.5, eaveY, H, -D*0.5, D*0.5, overX, overZ, 0.16)
	// Corrugated metal standing-seam ribs running down both slopes.
	ribCount := int(D / 0.72)
	if ribCount < 6 {
		ribCount = 6
	}
	slopeLen := math.Hypot(W*0.5+overX, H-eaveY)
	slopeAngle := math.Atan2(H-eaveY, W*0.5+overX)
	for i := 0; i <= ribCount; i++ {
		rz := -D*0.5 - overZ + 0.15 + float64(i)*((D+2*overZ-0.30)/float64(ribCount))
		// Left and right slope ribs as thin oriented cylinders.
		mfstAddCylinder(ms.trim,
			mfstVec3{-W*0.5 - overX, eaveY + 0.16, rz},
			mfstVec3{0, H + 0.16, rz},
			0.032, 0.032, 4, 0, true, true)
		mfstAddCylinder(ms.trim,
			mfstVec3{W*0.5 + overX, eaveY + 0.16, rz},
			mfstVec3{0, H + 0.16, rz},
			0.032, 0.032, 4, 0, true, true)
		_ = slopeLen
		_ = slopeAngle
	}
	// Ridge cap beam.
	mfstAddBox(ms.trim, -0.14, H+0.10, -D*0.5-overZ, 0.14, H+0.24, D*0.5+overZ)

	// Tall volunteer fire siren pole beside the front-right corner reaching towerHeight.
	poleTop := math.Max(cfg.towerHeight, H+1.5)
	poleX := W*0.5 + 0.52
	poleZ := D*0.5 - 0.55
	mfstAddCylinder(ms.trim, mfstVec3{poleX, apronH, poleZ}, mfstVec3{poleX, poleTop - 0.18, poleZ}, 0.16, 0.09, cfg.segments/2+4, 0, true, true)
	// Wall brace collars anchoring siren pole to barn corner.
	mfstAddBox(ms.trim, W*0.5-0.05, eaveY-0.35, poleZ-0.08, poleX, eaveY-0.22, poleZ+0.08)
	// Dual air-raid / volunteer siren horn housing at pole top.
	sirenRot := rng.Float64() * math.Pi * 0.5
	mfstAddCylinder(ms.door, mfstVec3{poleX, poleTop - 0.72, poleZ}, mfstVec3{poleX, poleTop - 0.34, poleZ}, 0.34, 0.34, cfg.segments/2+4, sirenRot, true, true)
	// Twin flared siren cones.
	dx, dz := math.Cos(sirenRot), math.Sin(sirenRot)
	mfstAddCylinder(ms.trim, mfstVec3{poleX, poleTop - 0.52, poleZ}, mfstVec3{poleX + dx*0.62, poleTop - 0.52, poleZ + dz*0.62}, 0.12, 0.24, 10, 0, true, true)
	mfstAddCylinder(ms.trim, mfstVec3{poleX, poleTop - 0.52, poleZ}, mfstVec3{poleX - dx*0.62, poleTop - 0.52, poleZ - dz*0.62}, 0.12, 0.24, 10, 0, true, true)
	// Top amber/red warning strobe.
	mfstAddSphere(ms.light, poleX, poleTop-0.14, poleZ, 0.15, cfg.segments/2+4)
}

// ----------------------------------------------------------------------------
// Preset 4: airport — Angled high-visibility yellow-and-red ARFF crash-rescue station
// ----------------------------------------------------------------------------
func mfstBuildAirport(cfg mfstNormalizedOpts, rng *mfstRNG, ms *mfstSceneMeshes) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	apronH := 0.12
	apronFront := D*0.5 + 3.4

	// Wide tarmac/concrete ARFF apron.
	mfstAddBox(ms.roof, -W*0.5-1.6, 0, -D*0.5-0.8, W*0.5+1.6, apronH, apronFront)

	// Main yellow high-visibility crash-rescue bay hall.
	frontH := H
	backH := math.Max(H*0.80, 4.6)
	bayH := math.Min(backH*0.74, 4.75)
	slots := mfstComputeBaySlots(-W*0.5, W*0.5, cfg.bays, 0.05, 0.09)
	mfstBuildBayShell(ms, -W*0.5, W*0.5, apronH, backH, -D*0.5, D*0.5, bayH, math.Min(D*0.52, 6.0), slots)

	// Upper angled front fascia wall rising from backH to frontH (aerodynamic ARFF wedge profile).
	mfstAddBox(ms.wall, -W*0.5, backH, D*0.5-0.55, W*0.5, frontH-0.35, D*0.5)
	// Mono-pitch sloped metal roof deck descending from frontH (+Z) to backH (-Z).
	mfstAddMonoPitchRoof(ms.roof, -W*0.5-0.45, W*0.5+0.45, frontH-0.20, backH, -D*0.5-0.35, D*0.5+1.35, 0.24)

	// High-visibility safety red accent stripe bands along front and side facades.
	stripeY0 := apronH + bayH + 0.12
	stripeY1 := stripeY0 + 0.42
	mfstAddBox(ms.door, -W*0.5-0.08, stripeY0, D*0.5-0.02, W*0.5+0.08, stripeY1, D*0.5+0.10)
	mfstAddBox(ms.door, -W*0.5-0.10, stripeY0, -D*0.5-0.08, -W*0.5+0.02, stripeY1, D*0.5+0.08)
	mfstAddBox(ms.door, W*0.5-0.02, stripeY0, -D*0.5-0.08, W*0.5+0.10, stripeY1, D*0.5+0.08)
	// Red roof-edge trim along cantilevered front lip.
	mfstAddBox(ms.door, -W*0.5-0.48, frontH-0.24, D*0.5+1.22, W*0.5+0.48, frontH+0.08, D*0.5+1.42)

	// Rapid-response wide glazed roll-up bay doors, heavy bollards, and amber/red dispatch lights.
	for i, s := range slots {
		mfstBuildOverheadDoor(ms, s.x0, s.x1, apronH, bayH, D*0.5-0.12, cfg.doorOpen, 2)
		// High-intensity ARFF dispatch strobe light housing above each bay.
		mfstAddBox(ms.trim, s.cx-0.75, stripeY1+0.06, D*0.5, s.cx+0.75, stripeY1+0.30, D*0.5+0.16)
		mfstAddBox(ms.light, s.cx-0.66, stripeY1+0.10, D*0.5+0.15, s.cx+0.66, stripeY1+0.26, D*0.5+0.22)

		// Heavy twin bollards protecting bay piers.
		bZ := D*0.5 + 0.72
		mfstAddCylinder(ms.door, mfstVec3{s.x0 - 0.22, apronH, bZ}, mfstVec3{s.x0 - 0.22, apronH + 1.05, bZ}, 0.11, 0.11, 10, 0, true, true)
		if i == len(slots)-1 {
			mfstAddCylinder(ms.door, mfstVec3{s.x1 + 0.22, apronH, bZ}, mfstVec3{s.x1 + 0.22, apronH + 1.05, bZ}, 0.11, 0.11, 10, 0, true, true)
		}
	}

	// Elevated fast-response angled glass ARFF watch booth / control cab on front-left roof.
	watchTop := math.Max(cfg.towerHeight, frontH+2.6)
	cabW := math.Min(5.2, W*0.32)
	cabD := math.Min(4.4, D*0.36)
	cabCX := -W*0.5 + cabW*0.5 + 0.65
	cabCZ := D*0.5 - cabD*0.5 - 0.55
	pedTop := frontH + (watchTop-frontH)*0.34
	cabRoofY := watchTop - 0.95
	if cabRoofY < pedTop+1.5 {
		cabRoofY = pedTop + 1.5
	}

	// Pedestal shaft supporting the watch booth.
	mfstAddBox(ms.wall, cabCX-cabW*0.38, backH-0.2, cabCZ-cabD*0.38, cabCX+cabW*0.38, pedTop, cabCZ+cabD*0.38)
	// Red accent collar below observation deck.
	mfstAddBox(ms.door, cabCX-cabW*0.48, pedTop-0.26, cabCZ-cabD*0.48, cabCX+cabW*0.48, pedTop+0.08, cabCZ+cabD*0.48)

	// Angled panoramic glass watch cab (360-degree runway visibility, slightly canted/chamfered).
	cabYaw := (rng.Float64() - 0.5) * 0.06
	mfstAddRotatedBox(ms.glass, cabCX, 0.5*(pedTop+cabRoofY), cabCZ, cabW*0.92, cabRoofY-pedTop, cabD*0.92, cabYaw)
	// Structural dark steel corner mullions & horizontal window frame bands.
	for _, sx := range []float64{-0.46, 0.46} {
		for _, sz := range []float64{-0.46, 0.46} {
			mx := cabCX + sx*cabW*math.Cos(cabYaw) - sz*cabD*math.Sin(cabYaw)
			mz := cabCZ + sx*cabW*math.Sin(cabYaw) + sz*cabD*math.Cos(cabYaw)
			mfstAddRotatedBox(ms.trim, mx, 0.5*(pedTop+cabRoofY), mz, 0.18, cabRoofY-pedTop+0.06, 0.18, cabYaw)
		}
	}
	// Overhanging watch booth roof visor.
	mfstAddRotatedBox(ms.trim, cabCX, cabRoofY+0.14, cabCZ, cabW*1.12, 0.28, cabD*1.12, cabYaw)
	mfstAddRotatedBox(ms.door, cabCX, cabRoofY+0.28, cabCZ, cabW*1.04, 0.12, cabD*1.04, cabYaw)

	// Radar dome / antenna array + aviation obstacle strobe reaching watchTop.
	mfstAddCylinder(ms.trim, mfstVec3{cabCX, cabRoofY + 0.34, cabCZ}, mfstVec3{cabCX, watchTop - 0.18, cabCZ}, 0.08, 0.05, 8, 0, true, true)
	mfstAddRotatedBox(ms.trim, cabCX, watchTop-0.38, cabCZ, 1.55, 0.16, 0.22, cabYaw+0.4)
	mfstAddSphere(ms.light, cabCX, watchTop-0.12, cabCZ, 0.14, cfg.segments/2+4)
	// Secondary corner aviation strobes on cab roof.
	mfstAddSphere(ms.light, cabCX-cabW*0.48, cabRoofY+0.42, cabCZ+cabD*0.48, 0.10, cfg.segments/2+4)
	mfstAddSphere(ms.light, cabCX+cabW*0.48, cabRoofY+0.42, cabCZ+cabD*0.48, 0.10, cfg.segments/2+4)
}

// ----------------------------------------------------------------------------
// Preset 5: victorian — Ornate 1890s Romanesque brick firehouse with cupola belfry
// ----------------------------------------------------------------------------
func mfstBuildVictorian(cfg mfstNormalizedOpts, rng *mfstRNG, ms *mfstSceneMeshes) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	apronH := 0.16
	eaveY := H * 0.80
	if eaveY < 5.6 {
		eaveY = 5.6
	}
	if eaveY > H-0.9 {
		eaveY = H - 0.9
	}

	// Dressed stone plinth & sidewalk apron.
	mfstAddBox(ms.roof, -W*0.5-1.0, 0, -D*0.5-0.4, W*0.5+1.0, apronH, D*0.5+2.0)
	mfstAddBox(ms.trim, -W*0.5-0.12, apronH, -D*0.5-0.12, W*0.5+0.12, apronH+0.55, D*0.5+0.12)

	// Main Romanesque brick building shell.
	bayH := math.Min(eaveY*0.50, 3.85)
	slots := mfstComputeBaySlots(-W*0.5, W*0.5, cfg.bays, 0.09, 0.14)
	mfstBuildBayShell(ms, -W*0.5, W*0.5, apronH, eaveY, -D*0.5, D*0.5, bayH, math.Min(D*0.44, 4.6), slots)

	// Layered terracotta stringcourses & Romanesque pilasters.
	beltY := apronH + bayH + 0.52
	mfstAddBox(ms.trim, -W*0.5-0.14, beltY, -D*0.5-0.14, W*0.5+0.14, beltY+0.28, D*0.5+0.14)
	mfstAddBox(ms.trim, -W*0.5-0.10, beltY+0.34, -D*0.5-0.10, W*0.5+0.10, beltY+0.44, D*0.5+0.10)

	// Brick/terracotta corner pilasters.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (W*0.5 - 0.18)
			pz := sz * (D*0.5 - 0.18)
			mfstAddBox(ms.trim, px-0.28, apronH+0.55, pz-0.28, px+0.28, eaveY-0.35, pz+0.28)
		}
	}

	// Ornate arched carriage-house bay portals with double-ring terracotta archivolts & gas globe lamps.
	for _, s := range slots {
		mfstBuildCarriageDoors(ms, s.x0, s.x1, apronH, bayH-0.22, D*0.5-0.14, cfg.doorOpen)
		archR := s.w * 0.5
		// Double layered Romanesque terracotta archivolt.
		mfstAddArchRing(ms.trim, s.cx, apronH+bayH-0.30, D*0.5-0.04, D*0.5+0.12, archR-0.06, archR+0.16, cfg.segments)
		mfstAddArchRing(ms.trim, s.cx, apronH+bayH-0.30, D*0.5+0.02, D*0.5+0.20, archR+0.14, archR+0.30, cfg.segments)
		// Carved-style keystone.
		mfstAddBox(ms.trim, s.cx-0.18, apronH+bayH-0.30+archR-0.08, D*0.5, s.cx+0.18, apronH+bayH-0.30+archR+0.38, D*0.5+0.24)

		// Vintage bracketed warm gas-lamp globes flanking each arch.
		for _, lx := range []float64{s.x0 - 0.24, s.x1 + 0.24} {
			if lx > -W*0.5+0.25 && lx < W*0.5-0.25 {
				mfstAddBox(ms.trim, lx-0.05, apronH+bayH-0.78, D*0.5, lx+0.05, apronH+bayH-0.66, D*0.5+0.26)
				mfstAddSphere(ms.light, lx, apronH+bayH-0.54, D*0.5+0.24, 0.14, cfg.segments/2+4)
			}
		}
	}

	// Arched second-story Romanesque windows on front and sides.
	winY0 := beltY + 0.68
	winY1 := eaveY - 0.85
	if winY1 > winY0+0.65 {
		winCount := cfg.bays + 2
		if winCount < 3 {
			winCount = 3
		}
		if winCount > 5 {
			winCount = 5
		}
		step := (W - 2.2) / float64(winCount)
		for i := 0; i < winCount; i++ {
			wx := -W*0.5 + 1.1 + (float64(i)+0.5)*step
			mfstAddWindowZ(ms, wx, winY0, winY1, D*0.5, math.Min(1.22, step*0.52), 1, true, cfg.segments)
		}
		for i := 0; i < 3; i++ {
			wz := -D*0.32 + float64(i)*(D*0.32)
			mfstAddWindowX(ms, -W*0.5, winY0, winY1, wz, 1.10, -1)
			mfstAddWindowX(ms, W*0.5, winY0, winY1, wz, 1.10, 1)
		}
	}

	// Decorative terracotta bracketed cornice & stepped front Romanesque gable pediment.
	mfstAddBox(ms.trim, -W*0.5-0.32, eaveY-0.42, -D*0.5-0.32, W*0.5+0.32, eaveY+0.08, D*0.5+0.32)
	bracketN := int(W / 0.62)
	for i := 0; i < bracketN; i++ {
		bx := -W*0.5 + (float64(i)+0.5)*(W/float64(bracketN))
		jitter := (rng.Float64() - 0.5) * 0.015
		mfstAddBox(ms.trim, bx-0.08, eaveY-0.74+jitter, D*0.5, bx+0.08, eaveY-0.42, D*0.5+0.26)
	}

	// Hipped/mansard slate roof rising from eaveY to H.
	mfstAddMansardRoof(ms.roof, -W*0.5, W*0.5, eaveY+0.06, H, -D*0.5, D*0.5, 0.24, 1.35)

	// Stepped front terracotta-capped gable pediment.
	pedW := W * 0.42
	mfstAddBox(ms.wall, -pedW*0.5, eaveY, D*0.5-0.36, pedW*0.5, eaveY+1.05, D*0.5)
	mfstAddBox(ms.wall, -pedW*0.32, eaveY+1.05, D*0.5-0.36, pedW*0.32, eaveY+1.75, D*0.5)
	mfstAddBox(ms.trim, -pedW*0.54, eaveY+1.00, D*0.5-0.40, pedW*0.54, eaveY+1.16, D*0.5+0.10)
	mfstAddBox(ms.trim, -pedW*0.36, eaveY+1.70, D*0.5-0.40, pedW*0.36, eaveY+1.88, D*0.5+0.10)
	// Decorative rosette medallion in pediment.
	mfstAddCylinder(ms.trim, mfstVec3{0, eaveY + 1.05, D*0.5 - 0.02}, mfstVec3{0, eaveY + 1.05, D*0.5 + 0.12}, 0.42, 0.36, cfg.segments, 0, false, true)

	// Ornate octagonal cupola belfry centered near the front ridge rising to towerHeight.
	cupTop := math.Max(cfg.towerHeight, H+2.6)
	cupZ := D * 0.12
	cupBaseY := H - 0.15
	cupR := math.Min(1.65, W*0.14)
	drumTop := cupBaseY + (cupTop-cupBaseY)*0.24
	belfryTop := cupBaseY + (cupTop-cupBaseY)*0.60
	roofPeak := cupTop - 0.55

	// Octagonal brick & terracotta cupola drum base.
	mfstAddCylinder(ms.wall, mfstVec3{0, cupBaseY, cupZ}, mfstVec3{0, drumTop, cupZ}, cupR, cupR, 8, math.Pi/8.0, true, true)
	mfstAddCylinder(ms.trim, mfstVec3{0, drumTop - 0.16, cupZ}, mfstVec3{0, drumTop + 0.10, cupZ}, cupR*1.12, cupR*1.12, 8, math.Pi/8.0, true, true)

	// Open belfry colonnettes around the octagonal perimeter + hanging bronze bell + warm belfry glow.
	for i := 0; i < 8; i++ {
		ang := math.Pi/8.0 + float64(i)*math.Pi/4.0
		cx := math.Cos(ang) * cupR * 0.84
		cz := cupZ + math.Sin(ang)*cupR*0.84
		mfstAddCylinder(ms.trim, mfstVec3{cx, drumTop + 0.08, cz}, mfstVec3{cx, belfryTop, cz}, 0.11, 0.10, 8, 0, true, true)
	}
	// Hanging bell inside belfry.
	mfstAddCylinder(ms.trim, mfstVec3{0, drumTop + 0.48, cupZ}, mfstVec3{0, belfryTop - 0.32, cupZ}, 0.44, 0.20, cfg.segments/2+4, 0, true, true)
	mfstAddSphere(ms.light, 0, drumTop+0.28, cupZ, 0.16, cfg.segments/2+4)

	// Belfry cornice, octagonal spire roof, and finial reaching cupTop.
	mfstAddCylinder(ms.trim, mfstVec3{0, belfryTop - 0.10, cupZ}, mfstVec3{0, belfryTop + 0.14, cupZ}, cupR*1.16, cupR*1.16, 8, math.Pi/8.0, true, true)
	mfstAddCylinder(ms.roof, mfstVec3{0, belfryTop + 0.12, cupZ}, mfstVec3{0, roofPeak, cupZ}, cupR*1.12, 0.06, 8, math.Pi/8.0, true, true)
	mfstAddCylinder(ms.trim, mfstVec3{0, roofPeak - 0.05, cupZ}, mfstVec3{0, cupTop, cupZ}, 0.05, 0.015, 8, 0, true, true)
	mfstAddSphere(ms.trim, 0, roofPeak+0.12, cupZ, 0.13, cfg.segments/2+4)
}

// ============================================================================
// Geometry Primitives & Submesh Helpers
// ============================================================================

type mfstSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mfstSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mfstNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfstSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mfstSubmesh) AddFlatQuad(a, b, c, d mfstVec3, ua, va, ub, vb, uc, vc, ud, vd float64) {
	nx, ny, nz := mfstTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, ua, va)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, ub, vb)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, uc, vc)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, ud, vd)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *mfstSubmesh) AddFlatTri(a, b, c mfstVec3, ua, va, ub, vb, uc, vc float64) {
	nx, ny, nz := mfstTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, ua, va)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, ub, vb)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, uc, vc)
	m.AddTri(ia, ib, ic)
}

type mfstVec3 struct {
	x, y, z float64
}

func mfstAdd(a, b mfstVec3) mfstVec3 { return mfstVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mfstSub(a, b mfstVec3) mfstVec3 { return mfstVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mfstScale(a mfstVec3, s float64) mfstVec3 { return mfstVec3{a.x * s, a.y * s, a.z * s} }

func mfstCross(a, b mfstVec3) mfstVec3 {
	return mfstVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mfstUnit(a mfstVec3) mfstVec3 {
	nx, ny, nz := mfstNormalize3(a.x, a.y, a.z)
	return mfstVec3{nx, ny, nz}
}

func mfstOrthoBasis(axis mfstVec3) (mfstVec3, mfstVec3, mfstVec3) {
	w := mfstUnit(axis)
	ref := mfstVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mfstVec3{1, 0, 0}
	}
	u := mfstUnit(mfstCross(ref, w))
	v := mfstUnit(mfstCross(w, u))
	return u, v, w
}

// mfstAddBox appends an axis-aligned box with outward normals and world-scaled UVs.
func mfstAddBox(m *mfstSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	p000 := mfstVec3{x0, y0, z0}
	p100 := mfstVec3{x1, y0, z0}
	p110 := mfstVec3{x1, y1, z0}
	p010 := mfstVec3{x0, y1, z0}
	p001 := mfstVec3{x0, y0, z1}
	p101 := mfstVec3{x1, y0, z1}
	p111 := mfstVec3{x1, y1, z1}
	p011 := mfstVec3{x0, y1, z1}

	// +Z front
	m.AddFlatQuad(p001, p101, p111, p011, 0, 0, dx, 0, dx, dy, 0, dy)
	// -Z back
	m.AddFlatQuad(p100, p000, p010, p110, 0, 0, dx, 0, dx, dy, 0, dy)
	// +X right
	m.AddFlatQuad(p101, p100, p110, p111, 0, 0, dz, 0, dz, dy, 0, dy)
	// -X left
	m.AddFlatQuad(p000, p001, p011, p010, 0, 0, dz, 0, dz, dy, 0, dy)
	// +Y top
	m.AddFlatQuad(p011, p111, p110, p010, 0, 0, dx, 0, dx, dz, 0, dz)
	// -Y bottom
	m.AddFlatQuad(p000, p100, p101, p001, 0, 0, dx, 0, dx, dz, 0, dz)
}

// mfstAddRotatedBox appends a box centered at (cx,cy,cz) with extents (sx,sy,sz) rotated around Y by yawRad.
func mfstAddRotatedBox(m *mfstSubmesh, cx, cy, cz, sx, sy, sz, yawRad float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	xform := func(lx, ly, lz float64) mfstVec3 {
		return mfstVec3{
			x: cx + lx*c + lz*s,
			y: cy + ly,
			z: cz - lx*s + lz*c,
		}
	}
	p000 := xform(-hx, -hy, -hz)
	p100 := xform(hx, -hy, -hz)
	p110 := xform(hx, hy, -hz)
	p010 := xform(-hx, hy, -hz)
	p001 := xform(-hx, -hy, hz)
	p101 := xform(hx, -hy, hz)
	p111 := xform(hx, hy, hz)
	p011 := xform(-hx, hy, hz)

	m.AddFlatQuad(p001, p101, p111, p011, 0, 0, sx, 0, sx, sy, 0, sy)
	m.AddFlatQuad(p100, p000, p010, p110, 0, 0, sx, 0, sx, sy, 0, sy)
	m.AddFlatQuad(p101, p100, p110, p111, 0, 0, sz, 0, sz, sy, 0, sy)
	m.AddFlatQuad(p000, p001, p011, p010, 0, 0, sz, 0, sz, sy, 0, sy)
	m.AddFlatQuad(p011, p111, p110, p010, 0, 0, sx, 0, sx, sz, 0, sz)
	m.AddFlatQuad(p000, p100, p101, p001, 0, 0, sx, 0, sx, sz, 0, sz)
}

// mfstAddGableWallZ adds a solid triangular gable wall prism spanning [x0,x1], [yBase,yPeak], [z0,z1].
func mfstAddGableWallZ(m *mfstSubmesh, x0, x1, yBase, yPeak, z0, z1 float64) {
	if x1 <= x0 || yPeak <= yBase || z1 <= z0 {
		return
	}
	xm := 0.5 * (x0 + x1)
	w := x1 - x0
	h := yPeak - yBase
	dz := z1 - z0

	fl := mfstVec3{x0, yBase, z1}
	fr := mfstVec3{x1, yBase, z1}
	ft := mfstVec3{xm, yPeak, z1}
	bl := mfstVec3{x0, yBase, z0}
	br := mfstVec3{x1, yBase, z0}
	bt := mfstVec3{xm, yPeak, z0}

	// Front +Z triangle
	m.AddFlatTri(fl, fr, ft, 0, 0, w, 0, w*0.5, h)
	// Back -Z triangle
	m.AddFlatTri(br, bl, bt, 0, 0, w, 0, w*0.5, h)
	// Left slope
	m.AddFlatQuad(bl, fl, ft, bt, 0, 0, dz, 0, dz, h, 0, h)
	// Right slope
	m.AddFlatQuad(fr, br, bt, ft, 0, 0, dz, 0, dz, h, 0, h)
	// Bottom
	m.AddFlatQuad(bl, br, fr, fl, 0, 0, w, 0, w, dz, 0, dz)
}

// mfstAddGableRoof adds a pitched gable roof with overhanging eaves and slab thickness.
func mfstAddGableRoof(m *mfstSubmesh, x0, x1, yEave, yPeak, z0, z1, overX, overZ, thick float64) {
	xm := 0.5 * (x0 + x1)
	lx := x0 - overX
	rx := x1 + overX
	bz := z0 - overZ
	fz := z1 + overZ
	halfW := 0.5 * (x1 - x0)
	eaveDrop := 0.0
	if halfW > 1e-6 {
		eaveDrop = overX * (yPeak - yEave) / halfW
	}
	ye := yEave - eaveDrop
	sLen := math.Hypot(xm-lx, yPeak-ye)
	rLen := fz - bz

	// Left roof slab (top & bottom).
	fl0 := mfstVec3{lx, ye, fz}
	bl0 := mfstVec3{lx, ye, bz}
	ft0 := mfstVec3{xm, yPeak, fz}
	bt0 := mfstVec3{xm, yPeak, bz}
	fl1 := mfstVec3{lx, ye + thick, fz}
	bl1 := mfstVec3{lx, ye + thick, bz}
	ft1 := mfstVec3{xm, yPeak + thick, fz}
	bt1 := mfstVec3{xm, yPeak + thick, bz}

	m.AddFlatQuad(bl1, fl1, ft1, bt1, 0, 0, rLen, 0, rLen, sLen, 0, sLen)
	m.AddFlatQuad(fl0, bl0, bt0, ft0, 0, 0, rLen, 0, rLen, sLen, 0, sLen)
	m.AddFlatQuad(fl0, ft0, ft1, fl1, 0, 0, sLen, 0, sLen, thick, 0, thick)
	m.AddFlatQuad(bt0, bl0, bl1, bt1, 0, 0, sLen, 0, sLen, thick, 0, thick)
	m.AddFlatQuad(bl0, fl0, fl1, bl1, 0, 0, rLen, 0, rLen, thick, 0, thick)

	// Right roof slab (top & bottom).
	fr0 := mfstVec3{rx, ye, fz}
	br0 := mfstVec3{rx, ye, bz}
	fr1 := mfstVec3{rx, ye + thick, fz}
	br1 := mfstVec3{rx, ye + thick, bz}

	m.AddFlatQuad(fr1, br1, bt1, ft1, 0, 0, rLen, 0, rLen, sLen, 0, sLen)
	m.AddFlatQuad(br0, fr0, ft0, bt0, 0, 0, rLen, 0, rLen, sLen, 0, sLen)
	m.AddFlatQuad(ft0, fr0, fr1, ft1, 0, 0, sLen, 0, sLen, thick, 0, thick)
	m.AddFlatQuad(br0, bt0, bt1, br1, 0, 0, sLen, 0, sLen, thick, 0, thick)
	m.AddFlatQuad(fr0, br0, br1, fr1, 0, 0, rLen, 0, rLen, thick, 0, thick)
}

// mfstAddMonoPitchRoof adds a sloped mono-pitch roof slab descending from yFront at z1 to yBack at z0.
func mfstAddMonoPitchRoof(m *mfstSubmesh, x0, x1, yFront, yBack, z0, z1, thick float64) {
	w := x1 - x0
	sLen := math.Hypot(z1-z0, yFront-yBack)

	b00 := mfstVec3{x0, yBack, z0}
	b10 := mfstVec3{x1, yBack, z0}
	b11 := mfstVec3{x1, yFront, z1}
	b01 := mfstVec3{x0, yFront, z1}

	t00 := mfstVec3{x0, yBack + thick, z0}
	t10 := mfstVec3{x1, yBack + thick, z0}
	t11 := mfstVec3{x1, yFront + thick, z1}
	t01 := mfstVec3{x0, yFront + thick, z1}

	m.AddFlatQuad(t01, t11, t10, t00, 0, 0, w, 0, w, sLen, 0, sLen)
	m.AddFlatQuad(b00, b10, b11, b01, 0, 0, w, 0, w, sLen, 0, sLen)
	m.AddFlatQuad(b01, b11, t11, t01, 0, 0, w, 0, w, thick, 0, thick)
	m.AddFlatQuad(b10, b00, t00, t10, 0, 0, w, 0, w, thick, 0, thick)
	m.AddFlatQuad(b11, b10, t10, t11, 0, 0, sLen, 0, sLen, thick, 0, thick)
	m.AddFlatQuad(b00, b01, t01, t00, 0, 0, sLen, 0, sLen, thick, 0, thick)
}

// mfstAddMansardRoof adds a truncated pyramidal hip/mansard roof from y0 to y1.
func mfstAddMansardRoof(m *mfstSubmesh, x0, x1, y0, y1, z0, z1, overhang, inset float64) {
	bx0, bx1 := x0-overhang, x1+overhang
	bz0, bz1 := z0-overhang, z1+overhang
	tx0, tx1 := x0+inset, x1-inset
	tz0, tz1 := z0+inset, z1-inset
	if tx1 <= tx0+0.4 {
		xm := 0.5 * (x0 + x1)
		tx0, tx1 = xm-0.2, xm+0.2
	}
	if tz1 <= tz0+0.4 {
		zm := 0.5 * (z0 + z1)
		tz0, tz1 = zm-0.2, zm+0.2
	}
	p00 := mfstVec3{bx0, y0, bz0}
	p10 := mfstVec3{bx1, y0, bz0}
	p11 := mfstVec3{bx1, y0, bz1}
	p01 := mfstVec3{bx0, y0, bz1}
	q00 := mfstVec3{tx0, y1, tz0}
	q10 := mfstVec3{tx1, y1, tz0}
	q11 := mfstVec3{tx1, y1, tz1}
	q01 := mfstVec3{tx0, y1, tz1}

	h := y1 - y0
	m.AddFlatQuad(p01, p11, q11, q01, 0, 0, bx1-bx0, 0, tx1-tx0, h, 0, h)
	m.AddFlatQuad(p10, p00, q00, q10, 0, 0, bx1-bx0, 0, tx1-tx0, h, 0, h)
	m.AddFlatQuad(p11, p10, q10, q11, 0, 0, bz1-bz0, 0, tz1-tz0, h, 0, h)
	m.AddFlatQuad(p00, p01, q01, q00, 0, 0, bz1-bz0, 0, tz1-tz0, h, 0, h)
	m.AddFlatQuad(q01, q11, q10, q00, 0, 0, tx1-tx0, 0, tx1-tx0, tz1-tz0, 0, tz1-tz0)
	m.AddFlatQuad(p00, p10, p11, p01, 0, 0, bx1-bx0, 0, bx1-bx0, bz1-bz0, 0, bz1-bz0)
}

// mfstAddPyramid adds a 4-sided pyramidal roof cap grounded at y0 peaking at yPeak.
func mfstAddPyramid(m *mfstSubmesh, cx, y0, cz, halfW, halfD, yPeak float64) {
	if halfW <= 0 || halfD <= 0 || yPeak <= y0 {
		return
	}
	p00 := mfstVec3{cx - halfW, y0, cz - halfD}
	p10 := mfstVec3{cx + halfW, y0, cz - halfD}
	p11 := mfstVec3{cx + halfW, y0, cz + halfD}
	p01 := mfstVec3{cx - halfW, y0, cz + halfD}
	apex := mfstVec3{cx, yPeak, cz}
	h := yPeak - y0

	m.AddFlatTri(p01, p11, apex, 0, 0, 2*halfW, 0, halfW, h)
	m.AddFlatTri(p11, p10, apex, 0, 0, 2*halfD, 0, halfD, h)
	m.AddFlatTri(p10, p00, apex, 0, 0, 2*halfW, 0, halfW, h)
	m.AddFlatTri(p00, p01, apex, 0, 0, 2*halfD, 0, halfD, h)
	m.AddFlatQuad(p00, p10, p11, p01, 0, 0, 2*halfW, 0, 2*halfW, 2*halfD, 0, 2*halfD)
}

// mfstAddArchRing builds a semicircular stone/terracotta archivolt ring in the XY plane extruded along Z.
func mfstAddArchRing(m *mfstSubmesh, cx, cy, z0, z1, innerR, outerR float64, segs int) {
	if segs < 4 || outerR <= innerR || z1 <= z0 {
		return
	}
	dz := z1 - z0
	for i := 0; i < segs; i++ {
		t0 := math.Pi * float64(i) / float64(segs)
		t1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		in0F := mfstVec3{cx + innerR*c0, cy + innerR*s0, z1}
		in1F := mfstVec3{cx + innerR*c1, cy + innerR*s1, z1}
		out0F := mfstVec3{cx + outerR*c0, cy + outerR*s0, z1}
		out1F := mfstVec3{cx + outerR*c1, cy + outerR*s1, z1}

		in0B := mfstVec3{cx + innerR*c0, cy + innerR*s0, z0}
		in1B := mfstVec3{cx + innerR*c1, cy + innerR*s1, z0}
		out0B := mfstVec3{cx + outerR*c0, cy + outerR*s0, z0}
		out1B := mfstVec3{cx + outerR*c1, cy + outerR*s1, z0}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		// Front face (+Z)
		m.AddFlatQuad(in0F, out0F, out1F, in1F, u0, 0, u0, 1, u1, 1, u1, 0)
		// Back face (-Z)
		m.AddFlatQuad(out0B, in0B, in1B, out1B, u0, 1, u0, 0, u1, 0, u1, 1)
		// Outer rim
		m.AddFlatQuad(out0B, out1B, out1F, out0F, u0, 0, u1, 0, u1, dz, u0, dz)
		// Inner soffit
		m.AddFlatQuad(in1B, in0B, in0F, in1F, u1, 0, u0, 0, u0, dz, u1, dz)
	}
}

// mfstAddCylinder builds an oriented frustum/cylinder from p0 to p1 with outward normals and UVs.
func mfstAddCylinder(m *mfstSubmesh, p0, p1 mfstVec3, r0, r1 float64, sides int, rotOffset float64, capStart, capEnd bool) {
	axis := mfstSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mfstOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mfstVec3, rad, ang float64) mfstVec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		return mfstAdd(base, mfstAdd(mfstScale(uAxis, rad*c), mfstScale(vAxis, rad*s)))
	}
	ringNorm := func(ang float64) mfstVec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		radDir := mfstAdd(mfstScale(uAxis, c), mfstScale(vAxis, s))
		return mfstUnit(mfstAdd(mfstScale(radDir, nr), mfstScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)
		n0 := ringNorm(t0)
		n1 := ringNorm(t1)

		va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	if capStart && r0 > 1e-6 {
		nStart := mfstScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mfstAddSphere appends a UV sphere centered at (cx,cy,cz) with outward unit normals.
func mfstAddSphere(m *mfstSubmesh, cx, cy, cz, r float64, segs int) {
	if r <= 0 || segs < 6 {
		return
	}
	rings := segs / 2
	if rings < 4 {
		rings = 4
	}
	for i := 0; i < rings; i++ {
		phi0 := math.Pi * float64(i) / float64(rings)
		phi1 := math.Pi * float64(i+1) / float64(rings)
		v0 := float64(i) / float64(rings)
		v1 := float64(i+1) / float64(rings)
		sp0, cp0 := math.Sin(phi0), math.Cos(phi0)
		sp1, cp1 := math.Sin(phi1), math.Cos(phi1)

		for j := 0; j < segs; j++ {
			th0 := 2.0 * math.Pi * float64(j) / float64(segs)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(segs)
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			n00 := mfstVec3{sp0 * ct0, cp0, sp0 * st0}
			n10 := mfstVec3{sp0 * ct1, cp0, sp0 * st1}
			n11 := mfstVec3{sp1 * ct1, cp1, sp1 * st1}
			n01 := mfstVec3{sp1 * ct0, cp1, sp1 * st0}

			va := m.AddVertex(cx+r*n00.x, cy+r*n00.y, cz+r*n00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(cx+r*n10.x, cy+r*n10.y, cz+r*n10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(cx+r*n11.x, cy+r*n11.y, cz+r*n11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(cx+r*n01.x, cy+r*n01.y, cz+r*n01.z, n01.x, n01.y, n01.z, u0, v1)

			if i > 0 {
				m.AddTri(va, vb, vc)
			}
			if i < rings-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// ============================================================================
// Math, Color, PRNG, and Atomic I/O Utilities
// ============================================================================

type mfstRNG struct {
	state uint64
}

func mfstNewRNG(seed int64) *mfstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfstRNG{state: s}
}

func (r *mfstRNG) NextUint64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mfstRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func mfstIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfstNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mfstTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mfstNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mfstCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mfstSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mfstParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "#") {
		s = s[1:]
	}
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	return [3]float64{
		mfstSRGBToLinear(float64(r) / 255.0),
		mfstSRGBToLinear(float64(g) / 255.0),
		mfstSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mfstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mfst-*.tmp")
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
