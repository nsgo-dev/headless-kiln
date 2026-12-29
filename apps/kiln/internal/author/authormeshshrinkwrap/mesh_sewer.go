package authormeshshrinkwrap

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
	mswrDefaultPreset       = "victorian"
	mswrDefaultLength       = 8.0
	mswrDefaultWidth        = 4.8
	mswrDefaultHeight       = 3.8
	mswrDefaultChannelWidth = 1.8
	mswrDefaultWaterLevel   = 0.55
	mswrDefaultGrates       = true
	mswrDefaultLamps        = true
	mswrDefaultSegments     = 20
	mswrDefaultSeed         = int64(1)

	mswrMinSegments = 8
	mswrMaxSegments = 64
	mswrEmissiveMul = 2.4
)

// MeshSewerOptions configures BuildMeshSewer and WriteMeshSewerGLB.
type MeshSewerOptions struct {
	Preset       string
	Length       float64
	Width        float64
	Height       float64
	ChannelWidth float64
	WaterLevel   float64
	Grates       bool
	Lamps        bool
	Segments     int
	Seed         int64
	WallColor    string
	WalkwayColor string
	WaterColor   string
	MetalColor   string
	LightColor   string
}

// DefaultMeshSewerOptions returns the default procedural modular sewer generator options.
func DefaultMeshSewerOptions() MeshSewerOptions {
	return MeshSewerOptions{
		Preset:       mswrDefaultPreset,
		Length:       mswrDefaultLength,
		Width:        mswrDefaultWidth,
		Height:       mswrDefaultHeight,
		ChannelWidth: mswrDefaultChannelWidth,
		WaterLevel:   mswrDefaultWaterLevel,
		Grates:       mswrDefaultGrates,
		Lamps:        mswrDefaultLamps,
		Segments:     mswrDefaultSegments,
		Seed:         mswrDefaultSeed,
	}
}

// MeshSewerReport summarizes a BuildMeshSewer or WriteMeshSewerGLB run.
type MeshSewerReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Length       float64    `json:"length"`
	Width        float64    `json:"width"`
	Height       float64    `json:"height"`
	ChannelWidth float64    `json:"channelWidth"`
	WaterLevel   float64    `json:"waterLevel"`
	Grates       bool       `json:"grates"`
	Lamps        bool       `json:"lamps"`
	Segments     int        `json:"segments"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mswrPalette struct {
	wall    string
	walkway string
	water   string
	metal   string
	light   string
}

func mswrPresetPalette(preset string) mswrPalette {
	switch preset {
	case "culvert":
		return mswrPalette{
			wall:    "#7d807e",
			walkway: "#6b6e6d",
			water:   "#2e4a3d",
			metal:   "#565a5e",
			light:   "#d8e8ff",
		}
	case "junction":
		return mswrPalette{
			wall:    "#705242",
			walkway: "#686b6e",
			water:   "#284435",
			metal:   "#52423a",
			light:   "#ffc472",
		}
	case "industrial":
		return mswrPalette{
			wall:    "#707478",
			walkway: "#585c60",
			water:   "#2e4c30",
			metal:   "#6e4430",
			light:   "#c8f0ff",
		}
	case "catacomb":
		return mswrPalette{
			wall:    "#5c6154",
			walkway: "#53574c",
			water:   "#233b2e",
			metal:   "#463830",
			light:   "#ff8c32",
		}
	default: // victorian
		return mswrPalette{
			wall:    "#7c4636",
			walkway: "#6a6d6e",
			water:   "#2b4534",
			metal:   "#5a4235",
			light:   "#ffbe68",
		}
	}
}

type mswrNormalizedOpts struct {
	preset       string
	length       float64
	width        float64
	height       float64
	channelWidth float64
	waterLevel   float64
	grates       bool
	lamps        bool
	segments     int
	seed         int64
	wallColor    [3]float64
	walkwayColor [3]float64
	waterColor   [3]float64
	metalColor   [3]float64
	lightColor   [3]float64
}

func mswrNormalizeOptions(opts MeshSewerOptions) (mswrNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mswrDefaultPreset
	}
	switch preset {
	case "victorian", "culvert", "junction", "industrial", "catacomb":
	default:
		return mswrNormalizedOpts{}, fmt.Errorf("gen mesh sewer: unsupported preset %q (want victorian, culvert, junction, industrial, or catacomb)", opts.Preset)
	}

	if !mswrIsFinite(opts.Length) || opts.Length < 1.5 {
		return mswrNormalizedOpts{}, fmt.Errorf("gen mesh sewer: length must be finite and >= 1.5, got %v", opts.Length)
	}
	if !mswrIsFinite(opts.Width) || opts.Width < 1.8 {
		return mswrNormalizedOpts{}, fmt.Errorf("gen mesh sewer: width must be finite and >= 1.8, got %v", opts.Width)
	}
	if !mswrIsFinite(opts.Height) || opts.Height < 1.8 {
		return mswrNormalizedOpts{}, fmt.Errorf("gen mesh sewer: height must be finite and >= 1.8, got %v", opts.Height)
	}
	if !mswrIsFinite(opts.ChannelWidth) || opts.ChannelWidth < 0 || opts.ChannelWidth >= opts.Width*0.85 {
		return mswrNormalizedOpts{}, fmt.Errorf("gen mesh sewer: channel-width must be finite, >= 0, and < 0.85*width (%.2f), got %v", opts.Width*0.85, opts.ChannelWidth)
	}
	if !mswrIsFinite(opts.WaterLevel) || opts.WaterLevel < 0 || opts.WaterLevel > 1 {
		return mswrNormalizedOpts{}, fmt.Errorf("gen mesh sewer: water-level must be finite and in [0, 1], got %v", opts.WaterLevel)
	}
	if opts.Segments < mswrMinSegments || opts.Segments > mswrMaxSegments {
		return mswrNormalizedOpts{}, fmt.Errorf("gen mesh sewer: segments must be in [%d, %d], got %d", mswrMinSegments, mswrMaxSegments, opts.Segments)
	}

	pal := mswrPresetPalette(preset)

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mswrParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	wallCol, err := parseOrDefault(opts.WallColor, pal.wall, "wall-color")
	if err != nil {
		return mswrNormalizedOpts{}, err
	}
	walkCol, err := parseOrDefault(opts.WalkwayColor, pal.walkway, "walkway-color")
	if err != nil {
		return mswrNormalizedOpts{}, err
	}
	waterCol, err := parseOrDefault(opts.WaterColor, pal.water, "water-color")
	if err != nil {
		return mswrNormalizedOpts{}, err
	}
	metalCol, err := parseOrDefault(opts.MetalColor, pal.metal, "metal-color")
	if err != nil {
		return mswrNormalizedOpts{}, err
	}
	lightCol, err := parseOrDefault(opts.LightColor, pal.light, "light-color")
	if err != nil {
		return mswrNormalizedOpts{}, err
	}

	return mswrNormalizedOpts{
		preset:       preset,
		length:       opts.Length,
		width:        opts.Width,
		height:       opts.Height,
		channelWidth: opts.ChannelWidth,
		waterLevel:   opts.WaterLevel,
		grates:       opts.Grates,
		lamps:        opts.Lamps,
		segments:     opts.Segments,
		seed:         opts.Seed,
		wallColor:    wallCol,
		walkwayColor: walkCol,
		waterColor:   waterCol,
		metalColor:   metalCol,
		lightColor:   lightCol,
	}, nil
}

type mswrMeshSet struct {
	wall    *mswrSubmesh
	walkway *mswrSubmesh
	water   *mswrSubmesh
	metal   *mswrSubmesh
	light   *mswrSubmesh
}

// BuildMeshSewer constructs a deterministic procedural modular sewer tunnel or chamber model.
func BuildMeshSewer(opts MeshSewerOptions) (*scenemodel.Built, MeshSewerReport, error) {
	cfg, err := mswrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSewerReport{}, err
	}

	ms := &mswrMeshSet{
		wall:    &mswrSubmesh{},
		walkway: &mswrSubmesh{},
		water:   &mswrSubmesh{},
		metal:   &mswrSubmesh{},
		light:   &mswrSubmesh{},
	}
	rng := mswrNewRNG(cfg.seed)

	switch cfg.preset {
	case "victorian":
		mswrBuildVictorian(cfg, rng, ms)
	case "culvert":
		mswrBuildCulvert(cfg, rng, ms)
	case "junction":
		mswrBuildJunction(cfg, rng, ms)
	case "industrial":
		mswrBuildIndustrial(cfg, rng, ms)
	case "catacomb":
		mswrBuildCatacomb(cfg, rng, ms)
	}

	wallRough := float32(0.86)
	walkRough := float32(0.64)
	walkMetal := float32(0.04)
	metalRough := float32(0.52)
	metalMetallic := float32(0.82)
	switch cfg.preset {
	case "culvert":
		wallRough = 0.84
		walkRough = 0.72
	case "industrial":
		wallRough = 0.80
		walkRough = 0.42
		walkMetal = 0.58
		metalRough = 0.48
		metalMetallic = 0.84
	case "catacomb":
		wallRough = 0.90
		walkRough = 0.74
		metalRough = 0.58
		metalMetallic = 0.76
	}

	type mswrPartDef struct {
		sub *mswrSubmesh
		mat scenemodel.Material
	}
	defs := []mswrPartDef{
		{
			sub: ms.wall,
			mat: scenemodel.Material{
				Name: "sewer_wall",
				BaseColor: math3d.Vec4{
					X: float32(cfg.wallColor[0]),
					Y: float32(cfg.wallColor[1]),
					Z: float32(cfg.wallColor[2]),
					W: 1.0,
				},
				Roughness: wallRough,
				Metallic:  0.0,
			},
		},
		{
			sub: ms.walkway,
			mat: scenemodel.Material{
				Name: "sewer_walkway",
				BaseColor: math3d.Vec4{
					X: float32(cfg.walkwayColor[0]),
					Y: float32(cfg.walkwayColor[1]),
					Z: float32(cfg.walkwayColor[2]),
					W: 1.0,
				},
				Roughness: walkRough,
				Metallic:  walkMetal,
			},
		},
		{
			sub: ms.water,
			mat: scenemodel.Material{
				Name: "sewer_water",
				BaseColor: math3d.Vec4{
					X: float32(cfg.waterColor[0]),
					Y: float32(cfg.waterColor[1]),
					Z: float32(cfg.waterColor[2]),
					W: 1.0,
				},
				Roughness: 0.08,
				Metallic:  0.05,
			},
		},
		{
			sub: ms.metal,
			mat: scenemodel.Material{
				Name: "sewer_metal",
				BaseColor: math3d.Vec4{
					X: float32(cfg.metalColor[0]),
					Y: float32(cfg.metalColor[1]),
					Z: float32(cfg.metalColor[2]),
					W: 1.0,
				},
				Roughness: metalRough,
				Metallic:  metalMetallic,
			},
		},
		{
			sub: ms.light,
			mat: scenemodel.Material{
				Name: "sewer_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Roughness: 0.16,
				Metallic:  0.0,
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0] * mswrEmissiveMul),
					Y: float32(cfg.lightColor[1] * mswrEmissiveMul),
					Z: float32(cfg.lightColor[2] * mswrEmissiveMul),
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   d.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
	}

	root := scene3d.NewNode("main")
	nodeName := "sewer_" + cfg.preset
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshSewerReport{}, fmt.Errorf("gen mesh sewer: build scene graph: %w", err)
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

	rep := MeshSewerReport{
		Preset:       cfg.preset,
		Length:       cfg.length,
		Width:        cfg.width,
		Height:       cfg.height,
		ChannelWidth: cfg.channelWidth,
		WaterLevel:   cfg.waterLevel,
		Grates:       cfg.grates,
		Lamps:        cfg.lamps,
		Segments:     cfg.segments,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mswrCleanVec3(bMin),
		BoundsMax:    mswrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSewerGLB generates a procedural modular sewer GLB and writes it atomically to outPath.
func WriteMeshSewerGLB(outPath string, opts MeshSewerOptions) (MeshSewerReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSewerReport{}, errors.New("gen mesh sewer: output path is required")
	}

	built, rep, err := BuildMeshSewer(opts)
	if err != nil {
		return MeshSewerReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSewerReport{}, fmt.Errorf("gen mesh sewer: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSewerReport{}, fmt.Errorf("gen mesh sewer: mkdir: %w", err)
	}
	if err := mswrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSewerReport{}, fmt.Errorf("gen mesh sewer: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset 1: Victorian Brick-Vaulted Sewer Corridor
// -----------------------------------------------------------------------------

func mswrBuildVictorian(cfg mswrNormalizedOpts, rng *mswrRNG, ms *mswrMeshSet) {
	halfL := cfg.length * 0.5
	halfW := cfg.width * 0.5
	wallThick := 0.34
	floorThick := 0.16
	chanDepth := math.Min(0.62, cfg.height*0.18)
	walkY := floorThick + chanDepth
	halfCW := cfg.channelWidth * 0.5
	springY := math.Max(walkY+0.6, cfg.height-halfW*0.72)
	archH := cfg.height - springY
	if archH < 0.45 {
		archH = 0.45
		springY = cfg.height - archH
	}

	// Base floor slab under the central channel (grounded at Y = 0).
	ms.wall.AddBox(0, floorThick*0.5, 0, cfg.width+wallThick*2, floorThick, cfg.length)

	// Recessed central channel walls + raised stone side walkways.
	sideW := halfW - halfCW
	if sideW > 0.05 {
		for _, sign := range []float64{-1, 1} {
			// Masonry substructure under walkway.
			subCX := sign * (halfCW + sideW*0.5)
			ms.wall.AddBox(subCX, floorThick+chanDepth*0.5-0.04, 0, sideW, chanDepth-0.08, cfg.length)
			// Stone walkway deck slab.
			ms.walkway.AddBox(subCX, walkY-0.04, 0, sideW+0.04, 0.08, cfg.length)
			// Raised coping curb along channel edge.
			curbCX := sign * (halfCW + 0.07)
			ms.walkway.AddBox(curbCX, walkY+0.025, 0, 0.14, 0.05, cfg.length)
		}
	}

	// Lower vertical brick walls from walkway up to arch spring line (both sides).
	lowerWallH := springY - walkY
	if lowerWallH > 0.01 {
		for _, sign := range []float64{-1, 1} {
			ms.wall.AddBox(sign*(halfW+wallThick*0.5), walkY+lowerWallH*0.5, 0, wallThick, lowerWallH, cfg.length)
		}
	}

	// Barrel-vault brick ceiling (solid inner + outer arch shell with end caps).
	mswrAddArchShell(ms.wall, halfW, wallThick, springY, archH, -halfL, halfL, cfg.segments, 0, rng)

	// Transverse brick arch ribs and side pilasters spaced along Z.
	ribSpacing := 2.6
	ribCount := int(math.Max(2, math.Round(cfg.length/ribSpacing)+1))
	ribW := 0.22
	ribDepth := 0.14
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		zPos := -halfL + ribW*0.5 + t*(cfg.length-ribW)
		jitter := (rng.Float64() - 0.5) * 0.015
		// Side pilasters.
		for _, sign := range []float64{-1, 1} {
			ms.wall.AddBox(sign*(halfW-ribDepth*0.5), walkY+lowerWallH*0.5, zPos, ribDepth+jitter, lowerWallH, ribW)
		}
		// Vault arch rib.
		mswrAddArchRib(ms.wall, halfW-ribDepth, ribDepth, springY, archH-ribDepth*0.65, zPos-ribW*0.5, zPos+ribW*0.5, cfg.segments)
	}

	// Central murky effluent water surface.
	if cfg.waterLevel > 0 && cfg.channelWidth > 0.05 {
		waterY := floorThick + chanDepth*cfg.waterLevel
		mswrAddWaterStrip(ms.water, -halfCW+0.02, halfCW-0.02, -halfL, halfL, waterY, 6, math.Max(8, math.Round(cfg.length*2)), rng)
	}

	// Iron wall ladder on the left (-X) side wall.
	ladderZ := -halfL*0.25 + (rng.Float64()-0.5)*0.25
	mswrAddWallLadder(ms.metal, -halfW+0.08, walkY, math.Min(springY+0.35, cfg.height-0.4), ladderZ, 1.0, 0.44)

	// Barred side outflow grate on right (+X) wall + walkway drain grates.
	if cfg.grates {
		grateZ := halfL*0.2 + (rng.Float64()-0.5)*0.2
		grateW := math.Min(1.2, cfg.length*0.28)
		grateH := math.Min(1.3, lowerWallH*0.85)
		mswrAddSideGrate(ms.metal, ms.wall, halfW-0.02, walkY, grateZ, grateW, grateH, -1.0)

		// Small floor drain grates inset on each walkway.
		if sideW > 0.5 {
			for _, sign := range []float64{-1, 1} {
				gx := sign * (halfCW + sideW*0.5)
				mswrAddFloorGrate(ms.metal, gx, walkY+0.005, 0, math.Min(0.42, sideW*0.5), 0.56)
			}
		}
	}

	// Hanging Victorian cage lamps along the vault centerline.
	if cfg.lamps {
		lampCount := int(math.Max(1, math.Round(cfg.length/3.6)))
		for i := 0; i < lampCount; i++ {
			t := (float64(i) + 0.5) / float64(lampCount)
			zPos := -halfL + t*cfg.length
			sway := (rng.Float64() - 0.5) * 0.04
			mswrAddHangingCageLamp(ms.metal, ms.light, sway, cfg.height-0.04, zPos, 0.42)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Circular Corrugated / Concrete Storm-Drain Culvert
// -----------------------------------------------------------------------------

func mswrBuildCulvert(cfg mswrNormalizedOpts, rng *mswrRNG, ms *mswrMeshSet) {
	halfL := cfg.length * 0.5
	rx := cfg.width * 0.5
	ry := cfg.height * 0.5
	wallThick := 0.28
	collarExtra := 0.07
	bedH := wallThick + collarExtra
	centerY := bedH + ry

	// Concrete cradle bedding slab grounded at Y = 0.
	ms.wall.AddBox(0, bedH*0.5, 0, cfg.width*0.72, bedH, cfg.length)
	// Side cradle haunches supporting the lower pipe curve.
	for _, sign := range []float64{-1, 1} {
		ms.wall.AddBox(sign*(rx*0.62), bedH+ry*0.18, 0, rx*0.42, ry*0.36, cfg.length)
	}

	// Circular corrugated concrete pipe shell (inner + outer surface with end rings).
	zSteps := int(math.Max(12, math.Round(cfg.length*3)))
	mswrAddCorrugatedPipe(ms.wall, rx, ry, wallThick, centerY, -halfL, halfL, cfg.segments, zSteps, 0.025)

	// Raised expansion joint collar rings spaced along Z.
	ringCount := int(math.Max(2, math.Round(cfg.length/2.5)+1))
	for i := 0; i < ringCount; i++ {
		t := float64(i) / float64(ringCount-1)
		zPos := -halfL + 0.12 + t*(cfg.length-0.24)
		mswrAddPipeCollar(ms.wall, rx-0.03, ry-0.03, rx+wallThick+collarExtra, ry+wallThick+collarExtra, centerY, zPos-0.11, zPos+0.11, cfg.segments)
	}

	// Flat concrete walkway ledge along the left (-X) lower curve.
	ledgeY := bedH + ry*0.42
	// Inner circle X at ledgeY:
	dyL := (ledgeY - centerY) / ry
	xAtLedge := rx * math.Sqrt(math.Max(0.05, 1-dyL*dyL))
	ledgeW := math.Min(xAtLedge*0.72, math.Max(0.75, (cfg.width-cfg.channelWidth)*0.5))
	if ledgeW > 0.2 {
		ledgeLeft := -xAtLedge
		ledgeRight := ledgeLeft + ledgeW
		ledgeCX := (ledgeLeft + ledgeRight) * 0.5
		ledgeThick := 0.14
		ms.walkway.AddBox(ledgeCX, ledgeY-ledgeThick*0.5, 0, ledgeW, ledgeThick, cfg.length)
		// Support apron below ledge down to pipe curve.
		ms.wall.AddBox(ledgeRight-0.06, (bedH+ledgeY)*0.5, 0, 0.12, ledgeY-bedH, cfg.length)
		// Safety curb.
		ms.walkway.AddBox(ledgeRight-0.05, ledgeY+0.03, 0, 0.10, 0.06, cfg.length)
		// Tubular safety handrail along the walkway.
		mswrAddRailingRun(ms.metal, ledgeRight-0.08, ledgeY+0.06, -halfL+0.15, ledgeRight-0.08, ledgeY+0.06, halfL-0.15, 0.92, int(math.Max(2, math.Round(cfg.length/2.0))))
	}

	// Shallow water stream in the lower invert of the culvert.
	if cfg.waterLevel > 0 {
		maxWaterH := (ledgeY - 0.06) - bedH
		if maxWaterH < 0.15 {
			maxWaterH = 0.15
		}
		waterY := bedH + 0.06 + maxWaterH*cfg.waterLevel
		dyW := (waterY - centerY) / ry
		halfWaterW := rx * math.Sqrt(math.Max(0.04, 1-dyW*dyW))
		xMin := -halfWaterW + 0.04
		if ledgeW > 0.2 {
			xMin = math.Max(xMin, -xAtLedge+ledgeW+0.02)
		}
		xMax := halfWaterW - 0.04
		if xMax > xMin+0.1 {
			mswrAddWaterStrip(ms.water, xMin, xMax, -halfL, halfL, waterY, 6, math.Max(8, math.Round(cfg.length*2)), rng)
		}
	}

	// Storm trash-rack barred grate near one end of the culvert.
	if cfg.grates {
		grateZ := halfL - 0.35
		barSpacing := 0.22
		for x := -rx + 0.25; x <= rx-0.25; x += barSpacing {
			nx := x / rx
			if nx*nx >= 0.94 {
				continue
			}
			halfSpanY := ry * math.Sqrt(1-nx*nx)
			yBot := math.Max(bedH+0.04, centerY-halfSpanY+0.03)
			yTop := centerY + halfSpanY - 0.03
			// Leave walkway passable if ledge exists.
			if ledgeW > 0.2 && x < -xAtLedge+ledgeW-0.05 {
				yTop = math.Min(yTop, ledgeY+0.02)
				if yTop <= yBot+0.08 {
					continue
				}
			}
			ms.metal.AddCylinder(
				[3]float64{x, yBot, grateZ},
				[3]float64{x, yTop, grateZ},
				0.022, 0.022, 8, true, true,
			)
		}
		// Horizontal tie bars across the storm grate.
		for _, frac := range []float64{-0.35, 0.0, 0.35} {
			yBar := centerY + frac*ry
			dy := (yBar - centerY) / ry
			xSpan := rx*math.Sqrt(math.Max(0.05, 1-dy*dy)) - 0.04
			xStart := -xSpan
			if ledgeW > 0.2 && yBar > ledgeY {
				xStart = math.Max(xStart, -xAtLedge+ledgeW)
			}
			if xSpan > xStart+0.2 {
				ms.metal.AddCylinder(
					[3]float64{xStart, yBar, grateZ},
					[3]float64{xSpan, yBar, grateZ},
					0.028, 0.028, 8, true, true,
				)
			}
		}
	}

	// Upper-shoulder bulkhead cage lights along the pipe wall.
	if cfg.lamps {
		lampCount := int(math.Max(2, math.Round(cfg.length/3.2)))
		angle := math.Pi * 0.26
		lx := math.Cos(angle) * (rx - 0.08)
		ly := centerY + math.Sin(angle)*(ry-0.08)
		for i := 0; i < lampCount; i++ {
			t := (float64(i) + 0.5) / float64(lampCount)
			zPos := -halfL + t*cfg.length
			mswrAddBulkheadLight(ms.metal, ms.light, lx, ly, zPos, -1.0)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Vaulted Domed 4-Way Sewer Intersection Chamber
// -----------------------------------------------------------------------------

func mswrBuildJunction(cfg mswrNormalizedOpts, rng *mswrRNG, ms *mswrMeshSet) {
	// Use symmetric footprint based on max(width, length) for balanced 4-way intersection,
	// while respecting requested X (width) and Z (length) extents.
	halfW := cfg.width * 0.5
	halfL := cfg.length * 0.5
	wallThick := 0.36
	floorThick := 0.16
	chanDepth := math.Min(0.64, cfg.height*0.18)
	walkY := floorThick + chanDepth
	halfCW := math.Min(cfg.channelWidth*0.5, math.Min(halfW, halfL)*0.55)
	springY := math.Max(walkY+0.8, cfg.height*0.58)
	domeH := cfg.height - springY

	// Base floor slab grounded at Y = 0.
	ms.wall.AddBox(0, floorThick*0.5, 0, cfg.width+wallThick*2, floorThick, cfg.length+wallThick*2)

	// Four corner masonry piers & raised stone corner landings.
	cornerW := halfW - halfCW
	cornerL := halfL - halfCW
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (halfCW + cornerW*0.5)
			cz := sz * (halfCW + cornerL*0.5)
			// Substructure below corner landing.
			ms.wall.AddBox(cx, floorThick+chanDepth*0.5-0.04, cz, cornerW, chanDepth-0.08, cornerL)
			// Stone corner landing slab.
			ms.walkway.AddBox(cx, walkY-0.04, cz, cornerW+0.04, 0.08, cornerL+0.04)
			// Corner wall pier rising to dome spring line.
			pierW := math.Min(cornerW*0.48, 0.85)
			pierL := math.Min(cornerL*0.48, 0.85)
			px := sx * (halfW + wallThick*0.5 - pierW*0.35)
			pz := sz * (halfL + wallThick*0.5 - pierL*0.35)
			ms.wall.AddBox(px, walkY+(springY-walkY)*0.5, pz, pierW+wallThick, springY-walkY, pierL+wallThick)

			// Outer corner wall flanks framing the 4 portals.
			ms.wall.AddBox(sx*(halfW+wallThick*0.5), walkY+(springY-walkY)*0.5, cz, wallThick, springY-walkY, cornerL)
			ms.wall.AddBox(cx, walkY+(springY-walkY)*0.5, sz*(halfL+wallThick*0.5), cornerW, springY-walkY, wallThick)
		}
	}

	// Vaulted dome ceiling with central overhead manhole opening.
	manholeR := math.Min(0.58, math.Min(halfW, halfL)*0.22)
	mswrAddChamberDome(ms.wall, halfW, halfL, wallThick, springY, domeH, manholeR, cfg.segments)

	// Overhead vertical manhole shaft rising from the dome crown.
	shaftH := 0.85
	shaftBaseY := cfg.height - 0.12
	mswrAddHollowCylinder(ms.wall, 0, shaftBaseY, 0, manholeR, manholeR+0.20, shaftH, cfg.segments)
	// Iron manhole rim collar at top of shaft.
	ms.metal.AddTorus([3]float64{0, shaftBaseY + shaftH, 0}, [3]float64{0, 1, 0}, manholeR+0.06, 0.055, cfg.segments, 8)
	// Interior manhole ladder rungs.
	for ry := shaftBaseY + 0.15; ry < shaftBaseY+shaftH-0.08; ry += 0.28 {
		ms.metal.AddCylinder(
			[3]float64{-0.18, ry, manholeR - 0.04},
			[3]float64{0.18, ry, manholeR - 0.04},
			0.018, 0.018, 6, true, true,
		)
	}

	// Central grated walkway bridge spanning across the converging X/Z channels.
	bridgeW := math.Min(1.25, cfg.channelWidth*0.72)
	bridgeY := walkY + 0.04
	// Bridge side stringer beams spanning Z across the X channel.
	for _, sx := range []float64{-1, 1} {
		ms.metal.AddBox(sx*(bridgeW*0.5), bridgeY-0.03, 0, 0.08, 0.10, halfCW*2+0.35)
		ms.metal.AddBox(0, bridgeY-0.03, sx*(bridgeW*0.5), halfCW*2+0.35, 0.10, 0.08)
	}
	// Central bridge deck platform.
	ms.walkway.AddBox(0, bridgeY, 0, bridgeW, 0.05, bridgeW)
	// Walkway bridge arms connecting central platform to the 4 corner landings.
	ms.walkway.AddBox(0, bridgeY, 0, bridgeW, 0.04, halfCW*2+0.2)
	ms.walkway.AddBox(0, bridgeY, 0, halfCW*2+0.2, 0.04, bridgeW)

	// Iron railings guarding the corner landings along the water channels.
	railH := 0.94
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			// Rail along Z channel edge of each corner landing.
			xEdge := sx * (halfCW + 0.08)
			zStart := sz * (halfCW + 0.10)
			zEnd := sz * (halfL - 0.15)
			if math.Abs(zEnd-zStart) > 0.3 {
				mswrAddRailingRun(ms.metal, xEdge, walkY, zStart, xEdge, walkY, zEnd, railH, 2)
			}
			// Rail along X channel edge of each corner landing.
			zEdge := sz * (halfCW + 0.08)
			xStart := sx * (halfCW + 0.10)
			xEnd := sx * (halfW - 0.15)
			if math.Abs(xEnd-xStart) > 0.3 {
				mswrAddRailingRun(ms.metal, xStart, walkY, zEdge, xEnd, walkY, zEdge, railH, 2)
			}
		}
	}

	// Converging murky water channels (+ cross).
	if cfg.waterLevel > 0 && cfg.channelWidth > 0.05 {
		waterY := floorThick + chanDepth*cfg.waterLevel
		// Main Z channel.
		mswrAddWaterStrip(ms.water, -halfCW+0.02, halfCW-0.02, -halfL, halfL, waterY, 5, 10, rng)
		// Cross X channel arms (left and right of Z channel to avoid z-fighting overlap).
		mswrAddWaterStrip(ms.water, -halfW, -halfCW+0.02, -halfCW+0.02, halfCW-0.02, waterY, 5, 5, rng)
		mswrAddWaterStrip(ms.water, halfCW-0.02, halfW, -halfCW+0.02, halfCW-0.02, waterY, 5, 5, rng)
	}

	// Grates: central bridge grating overlay + barred grates on East/West portals.
	if cfg.grates {
		mswrAddFloorGrate(ms.metal, 0, bridgeY+0.028, 0, bridgeW*0.86, bridgeW*0.86)
		for _, sx := range []float64{-1, 1} {
			portalH := math.Min(1.6, springY-walkY)
			mswrAddSideGrate(ms.metal, ms.wall, sx*(halfW-0.02), floorThick+0.08, 0, halfCW*1.85, portalH, -sx)
		}
	}

	// Corner wall-bracket cage lamps illuminating the chamber.
	if cfg.lamps {
		lampY := math.Min(springY-0.15, walkY+2.0)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				lx := sx * (halfW - 0.28)
				lz := sz * (halfL - 0.28)
				mswrAddHangingCageLamp(ms.metal, ms.light, lx, springY+0.1, lz, math.Max(0.25, springY+0.1-lampY))
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Rusted Industrial Pipe-Gallery Sewer
// -----------------------------------------------------------------------------

func mswrBuildIndustrial(cfg mswrNormalizedOpts, rng *mswrRNG, ms *mswrMeshSet) {
	halfL := cfg.length * 0.5
	halfW := cfg.width * 0.5
	wallThick := 0.30
	floorThick := 0.16
	trenchDepth := math.Min(0.55, cfg.height*0.16)
	floorY := floorThick + trenchDepth
	halfCW := cfg.channelWidth * 0.5
	chamfer := math.Min(0.68, math.Min(cfg.width, cfg.height)*0.18)

	// Base floor slab grounded at Y = 0.
	ms.wall.AddBox(0, floorThick*0.5, 0, cfg.width+wallThick*2, floorThick, cfg.length)

	// Concrete side benches flanking the central effluent trench.
	sideW := halfW - halfCW
	if sideW > 0.05 {
		for _, sign := range []float64{-1, 1} {
			ms.wall.AddBox(sign*(halfCW+sideW*0.5), floorThick+trenchDepth*0.5, 0, sideW, trenchDepth, cfg.length)
		}
	}

	// Chamfered concrete utility tunnel shell (inner + outer walls, haunches, ceiling).
	mswrAddChamferedTunnel(ms.wall, halfW, wallThick, floorY, cfg.height, chamfer, -halfL, halfL)

	// Concrete structural portal frames along Z.
	frameCount := int(math.Max(2, math.Round(cfg.length/2.8)+1))
	for i := 0; i < frameCount; i++ {
		t := float64(i) / float64(frameCount-1)
		zPos := -halfL + 0.14 + t*(cfg.length-0.28)
		for _, sign := range []float64{-1, 1} {
			ms.wall.AddBox(sign*(halfW-0.09), floorY+(cfg.height-chamfer-floorY)*0.5, zPos, 0.18, cfg.height-chamfer-floorY, 0.24)
		}
		ms.wall.AddBox(0, cfg.height-0.09, zPos, cfg.width-chamfer*2+0.12, 0.18, 0.24)
	}

	// Grated metal catwalk elevated along the left (-X) side with handrails and wall brackets.
	catwalkW := math.Max(0.82, math.Min(1.25, sideW+0.15))
	catwalkY := floorY + 0.28
	catwalkCX := -halfW + catwalkW*0.5 + 0.04
	ms.walkway.AddBox(catwalkCX, catwalkY-0.03, 0, catwalkW, 0.06, cfg.length)
	// Side steel channel stringers.
	ms.metal.AddBox(-halfW+0.07, catwalkY-0.04, 0, 0.06, 0.10, cfg.length)
	ms.metal.AddBox(catwalkCX+catwalkW*0.5, catwalkY-0.04, 0, 0.06, 0.10, cfg.length)
	// Angled wall support brackets under catwalk.
	bracketCount := int(math.Max(3, math.Round(cfg.length/2.0)+1))
	for i := 0; i < bracketCount; i++ {
		t := float64(i) / float64(bracketCount-1)
		zPos := -halfL + 0.3 + t*(cfg.length-0.6)
		ms.metal.AddCylinder(
			[3]float64{-halfW + 0.05, floorY + 0.04, zPos},
			[3]float64{catwalkCX + catwalkW*0.45, catwalkY - 0.05, zPos},
			0.032, 0.032, 6, true, true,
		)
	}
	// Catwalk safety handrail.
	mswrAddRailingRun(ms.metal, catwalkCX+catwalkW*0.46, catwalkY, -halfL+0.15, catwalkCX+catwalkW*0.46, catwalkY, halfL-0.15, 0.98, int(math.Max(2, math.Round(cfg.length/2.0))))

	// Rusted flanged overhead & wall-mounted steam/sewer pipes.
	pipeSegs := int(math.Max(8, math.Min(16, float64(cfg.segments)*0.6)))
	pipeSpecs := []struct {
		x, y, r float64
		valve   bool
	}{
		// Right wall large trunk pipe + medium steam pipe.
		{halfW - 0.28, floorY + 1.05, 0.22, true},
		{halfW - 0.22, floorY + 1.62, 0.13, true},
		{halfW - 0.20, floorY + 2.02, 0.09, false},
		// Overhead ceiling pipes.
		{-halfW * 0.28, cfg.height - 0.30, 0.15, false},
		{halfW * 0.26, cfg.height - 0.28, 0.17, false},
	}
	for pi, ps := range pipeSpecs {
		if ps.y+ps.r >= cfg.height-0.08 {
			continue
		}
		ms.metal.AddCylinder(
			[3]float64{ps.x, ps.y, -halfL},
			[3]float64{ps.x, ps.y, halfL},
			ps.r, ps.r, pipeSegs, true, true,
		)
		// Bolted flange rings & brackets along pipe length.
		flangeCount := int(math.Max(2, math.Round(cfg.length/2.4)))
		for fi := 0; fi < flangeCount; fi++ {
			t := (float64(fi) + 0.5) / float64(flangeCount)
			zPos := -halfL + t*cfg.length
			ms.metal.AddCylinder(
				[3]float64{ps.x, ps.y, zPos - 0.05},
				[3]float64{ps.x, ps.y, zPos + 0.05},
				ps.r*1.28, ps.r*1.28, pipeSegs, true, true,
			)
			// Hanger bracket to nearest wall or ceiling.
			if ps.x > halfW*0.5 {
				ms.metal.AddBox((ps.x+halfW)*0.5, ps.y, zPos, halfW-ps.x, 0.06, 0.08)
			} else {
				ms.metal.AddBox(ps.x, (ps.y+cfg.height)*0.5, zPos, 0.06, cfg.height-ps.y, 0.08)
			}
		}
		// Spoked hand valve wheel on wall pipes.
		if ps.valve {
			vz := (float64(pi)*1.4 - 0.7) + (rng.Float64()-0.5)*0.4
			if vz < -halfL+0.8 {
				vz = -halfL + 0.8
			}
			if vz > halfL-0.8 {
				vz = halfL - 0.8
			}
			mswrAddValveWheel(ms.metal, ps.x-ps.r-0.14, ps.y, vz, [3]float64{-1, 0, 0}, ps.r*0.95+0.06)
		}
	}

	// Murky/toxic effluent water in central trench.
	if cfg.waterLevel > 0 && cfg.channelWidth > 0.05 {
		waterY := floorThick + trenchDepth*cfg.waterLevel
		mswrAddWaterStrip(ms.water, -halfCW+0.02, halfCW-0.02, -halfL, halfL, waterY, 6, math.Max(8, math.Round(cfg.length*2)), rng)
	}

	// Trench crossing grates and catwalk grating ribs.
	if cfg.grates {
		mswrAddFloorGrate(ms.metal, 0, floorY+0.01, -halfL*0.35, cfg.channelWidth+0.12, 0.72)
		mswrAddFloorGrate(ms.metal, 0, floorY+0.01, halfL*0.35, cfg.channelWidth+0.12, 0.72)
		// Transverse grate bars on catwalk.
		for z := -halfL + 0.2; z <= halfL-0.2; z += 0.32 {
			ms.metal.AddBox(catwalkCX, catwalkY+0.006, z, catwalkW-0.08, 0.015, 0.025)
		}
	}

	// Fluorescent cage lights along ceiling centerline.
	if cfg.lamps {
		lampCount := int(math.Max(2, math.Round(cfg.length/3.2)))
		for i := 0; i < lampCount; i++ {
			t := (float64(i) + 0.5) / float64(lampCount)
			zPos := -halfL + t*cfg.length
			mswrAddFluorescentCage(ms.metal, ms.light, 0, cfg.height-0.12, zPos, 1.15)
		}
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Ancient Mossy Stone Dungeon Catacomb Sewer
// -----------------------------------------------------------------------------

func mswrBuildCatacomb(cfg mswrNormalizedOpts, rng *mswrRNG, ms *mswrMeshSet) {
	halfL := cfg.length * 0.5
	halfW := cfg.width * 0.5
	wallThick := 0.40
	floorThick := 0.18
	canalDepth := math.Min(0.68, cfg.height*0.19)
	quayY := floorThick + canalDepth
	halfCW := cfg.channelWidth * 0.5
	springY := math.Max(quayY+0.55, cfg.height*0.48)
	archH := cfg.height - springY

	// Base stone foundation slab grounded at Y = 0.
	ms.wall.AddBox(0, floorThick*0.5, 0, cfg.width+wallThick*2, floorThick, cfg.length)

	// Stepped stone canal quays / walkways.
	sideW := halfW - halfCW
	if sideW > 0.05 {
		for _, sign := range []float64{-1, 1} {
			cx := sign * (halfCW + sideW*0.5)
			ms.wall.AddBox(cx, floorThick+canalDepth*0.5-0.05, 0, sideW, canalDepth-0.10, cfg.length)
			// Uneven flagstone walkway blocks along Z.
			blockCount := int(math.Max(4, math.Round(cfg.length/1.1)))
			blockL := cfg.length / float64(blockCount)
			for bi := 0; bi < blockCount; bi++ {
				bz := -halfL + (float64(bi)+0.5)*blockL
				dy := (rng.Float64() - 0.5) * 0.018
				ms.walkway.AddBox(cx, quayY-0.05+dy, bz, sideW+0.03, 0.10, blockL-0.02)
			}
		}
	}

	// Lower dungeon stone walls up to arch spring line.
	lowerH := springY - quayY
	if lowerH > 0.01 {
		for _, sign := range []float64{-1, 1} {
			ms.wall.AddBox(sign*(halfW+wallThick*0.5), quayY+lowerH*0.5, 0, wallThick, lowerH, cfg.length)
		}
	}

	// Pointed Gothic stone arch vault shell (inner + outer).
	mswrAddPointedArchShell(ms.wall, halfW, wallThick, springY, archH, -halfL, halfL, cfg.segments, rng)

	// Heavy projecting pointed stone ribs & buttress piers.
	ribCount := int(math.Max(2, math.Round(cfg.length/2.4)+1))
	ribW := 0.28
	ribDepth := 0.18
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		zPos := -halfL + ribW*0.5 + t*(cfg.length-ribW)
		for _, sign := range []float64{-1, 1} {
			ms.wall.AddBox(sign*(halfW-ribDepth*0.5), quayY+lowerH*0.5, zPos, ribDepth, lowerH, ribW)
		}
		mswrAddPointedArchRib(ms.wall, halfW-ribDepth, ribDepth, springY, archH-ribDepth*0.7, zPos-ribW*0.5, zPos+ribW*0.5, cfg.segments)
	}

	// Murky canal water.
	if cfg.waterLevel > 0 && cfg.channelWidth > 0.05 {
		waterY := floorThick + canalDepth*cfg.waterLevel
		mswrAddWaterStrip(ms.water, -halfCW+0.02, halfCW-0.02, -halfL, halfL, waterY, 6, math.Max(8, math.Round(cfg.length*2)), rng)
	}

	// Heavy iron portcullis grate spanning the canal + partial arch near one end.
	if cfg.grates {
		portZ := halfL - 0.45
		mswrAddPortcullis(ms.metal, halfW-0.12, quayY+0.12, springY+archH*0.55, portZ, halfCW)
		// Iron floor drain grate on right walkway.
		if sideW > 0.5 {
			mswrAddFloorGrate(ms.metal, halfCW+sideW*0.5, quayY+0.008, -halfL*0.2, math.Min(0.45, sideW*0.5), 0.55)
		}
	}

	// Wall-mounted iron sconce torches with glowing flames.
	if cfg.lamps {
		torchCount := int(math.Max(2, math.Round(cfg.length/3.4)))
		torchY := math.Min(springY-0.05, quayY+1.55)
		for i := 0; i < torchCount; i++ {
			t := (float64(i) + 0.5) / float64(torchCount)
			zPos := -halfL + t*cfg.length
			for _, sign := range []float64{-1, 1} {
				mswrAddWallTorch(ms.metal, ms.light, sign*(halfW-0.02), torchY, zPos, -sign, rng)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Architectural & Prop Geometry Builders
// -----------------------------------------------------------------------------

func mswrAddArchShell(m *mswrSubmesh, halfW, thick, springY, archH, z0, z1 float64, segs int, _ float64, rng *mswrRNG) {
	if segs < 8 {
		segs = 8
	}
	// Inner arch points (angle 0 at +X, pi at -X).
	inner := make([][2]float64, segs+1)
	outer := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		a := math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(a), math.Sin(a)
		jit := (rng.Float64() - 0.5) * 0.006
		inner[i] = [2]float64{ca * (halfW + jit), springY + sa*(archH+jit)}
		outer[i] = [2]float64{ca * (halfW + thick), springY + sa*(archH+thick)}
	}

	// Extrude inner vault (inward-facing normals) and outer shell (outward-facing normals).
	mswrExtrudeStrip(m, inner, z0, z1, true)
	mswrExtrudeStrip(m, outer, z0, z1, false)

	// End caps at z0 and z1 connecting inner and outer arch rings.
	for i := 0; i < segs; i++ {
		i0, i1 := inner[i], inner[i+1]
		o0, o1 := outer[i], outer[i+1]
		// z0 cap (-Z normal).
		m.AddQuad(
			[3]float64{o0[0], o0[1], z0},
			[3]float64{i0[0], i0[1], z0},
			[3]float64{i1[0], i1[1], z0},
			[3]float64{o1[0], o1[1], z0},
			0, 0, 1, 1,
		)
		// z1 cap (+Z normal).
		m.AddQuad(
			[3]float64{o0[0], o0[1], z1},
			[3]float64{o1[0], o1[1], z1},
			[3]float64{i1[0], i1[1], z1},
			[3]float64{i0[0], i0[1], z1},
			0, 0, 1, 1,
		)
	}
}

func mswrAddArchRib(m *mswrSubmesh, innerR, ribThick, springY, archH, z0, z1 float64, segs int) {
	inner := make([][2]float64, segs+1)
	outer := make([][2]float64, segs+1)
	for i := 0; i <= segs; i++ {
		a := math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(a), math.Sin(a)
		inner[i] = [2]float64{ca * innerR, springY + sa*archH}
		outer[i] = [2]float64{ca * (innerR + ribThick), springY + sa*(archH+ribThick)}
	}
	mswrExtrudeStrip(m, inner, z0, z1, true)
	for i := 0; i < segs; i++ {
		i0, i1 := inner[i], inner[i+1]
		o0, o1 := outer[i], outer[i+1]
		m.AddQuad(
			[3]float64{o0[0], o0[1], z0},
			[3]float64{i0[0], i0[1], z0},
			[3]float64{i1[0], i1[1], z0},
			[3]float64{o1[0], o1[1], z0},
			0, 0, 1, 1,
		)
		m.AddQuad(
			[3]float64{o0[0], o0[1], z1},
			[3]float64{o1[0], o1[1], z1},
			[3]float64{i1[0], i1[1], z1},
			[3]float64{i0[0], i0[1], z1},
			0, 0, 1, 1,
		)
	}
}

func mswrPointedArchProfile(halfW, springY, archH float64, segs int, rng *mswrRNG) [][2]float64 {
	halfSegs := segs / 2
	if halfSegs < 4 {
		halfSegs = 4
	}
	pts := make([][2]float64, 0, halfSegs*2+1)
	// Right half: from (+halfW, springY) up to (0, springY + archH) with pointed gothic curve.
	for i := 0; i <= halfSegs; i++ {
		t := float64(i) / float64(halfSegs)
		angle := t * (math.Pi * 0.5)
		x := halfW * math.Pow(math.Cos(angle), 0.82)
		y := springY + archH*math.Pow(math.Sin(angle), 0.88)
		if rng != nil && i > 0 && i < halfSegs {
			x += (rng.Float64() - 0.5) * 0.014
			y += (rng.Float64() - 0.5) * 0.014
		}
		pts = append(pts, [2]float64{x, y})
	}
	// Left half: mirror from apex down to (-halfW, springY).
	for i := 1; i <= halfSegs; i++ {
		t := float64(i) / float64(halfSegs)
		angle := (1 - t) * (math.Pi * 0.5)
		x := -halfW * math.Pow(math.Cos(angle), 0.82)
		y := springY + archH*math.Pow(math.Sin(angle), 0.88)
		if rng != nil && i < halfSegs {
			x += (rng.Float64() - 0.5) * 0.014
			y += (rng.Float64() - 0.5) * 0.014
		}
		pts = append(pts, [2]float64{x, y})
	}
	return pts
}

func mswrAddPointedArchShell(m *mswrSubmesh, halfW, thick, springY, archH, z0, z1 float64, segs int, rng *mswrRNG) {
	inner := mswrPointedArchProfile(halfW, springY, archH, segs, rng)
	outer := mswrPointedArchProfile(halfW+thick, springY, archH+thick, segs, nil)
	mswrExtrudeStrip(m, inner, z0, z1, true)
	mswrExtrudeStrip(m, outer, z0, z1, false)
	for i := 0; i < len(inner)-1; i++ {
		i0, i1 := inner[i], inner[i+1]
		o0, o1 := outer[i], outer[i+1]
		m.AddQuad(
			[3]float64{o0[0], o0[1], z0},
			[3]float64{i0[0], i0[1], z0},
			[3]float64{i1[0], i1[1], z0},
			[3]float64{o1[0], o1[1], z0},
			0, 0, 1, 1,
		)
		m.AddQuad(
			[3]float64{o0[0], o0[1], z1},
			[3]float64{o1[0], o1[1], z1},
			[3]float64{i1[0], i1[1], z1},
			[3]float64{i0[0], i0[1], z1},
			0, 0, 1, 1,
		)
	}
}

func mswrAddPointedArchRib(m *mswrSubmesh, innerW, ribThick, springY, archH, z0, z1 float64, segs int) {
	inner := mswrPointedArchProfile(innerW, springY, archH, segs, nil)
	outer := mswrPointedArchProfile(innerW+ribThick, springY, archH+ribThick, segs, nil)
	mswrExtrudeStrip(m, inner, z0, z1, true)
	for i := 0; i < len(inner)-1; i++ {
		i0, i1 := inner[i], inner[i+1]
		o0, o1 := outer[i], outer[i+1]
		m.AddQuad(
			[3]float64{o0[0], o0[1], z0},
			[3]float64{i0[0], i0[1], z0},
			[3]float64{i1[0], i1[1], z0},
			[3]float64{o1[0], o1[1], z0},
			0, 0, 1, 1,
		)
		m.AddQuad(
			[3]float64{o0[0], o0[1], z1},
			[3]float64{o1[0], o1[1], z1},
			[3]float64{i1[0], i1[1], z1},
			[3]float64{i0[0], i0[1], z1},
			0, 0, 1, 1,
		)
	}
}

func mswrAddChamferedTunnel(m *mswrSubmesh, halfW, thick, floorY, height, chamfer, z0, z1 float64) {
	inner := [][2]float64{
		{halfW, floorY},
		{halfW, height - chamfer},
		{halfW - chamfer, height},
		{-(halfW - chamfer), height},
		{-halfW, height - chamfer},
		{-halfW, floorY},
	}
	outer := [][2]float64{
		{halfW + thick, floorY},
		{halfW + thick, height - chamfer + thick*0.4},
		{halfW - chamfer + thick*0.4, height + thick},
		{-(halfW - chamfer + thick*0.4), height + thick},
		{-(halfW + thick), height - chamfer + thick*0.4},
		{-(halfW + thick), floorY},
	}
	mswrExtrudeStrip(m, inner, z0, z1, true)
	mswrExtrudeStrip(m, outer, z0, z1, false)
	for i := 0; i < len(inner)-1; i++ {
		i0, i1 := inner[i], inner[i+1]
		o0, o1 := outer[i], outer[i+1]
		m.AddQuad(
			[3]float64{o0[0], o0[1], z0},
			[3]float64{i0[0], i0[1], z0},
			[3]float64{i1[0], i1[1], z0},
			[3]float64{o1[0], o1[1], z0},
			0, 0, 1, 1,
		)
		m.AddQuad(
			[3]float64{o0[0], o0[1], z1},
			[3]float64{o1[0], o1[1], z1},
			[3]float64{i1[0], i1[1], z1},
			[3]float64{i0[0], i0[1], z1},
			0, 0, 1, 1,
		)
	}
}

func mswrAddCorrugatedPipe(m *mswrSubmesh, rx, ry, thick, centerY, z0, z1 float64, segs, zSteps int, amp float64) {
	dz := (z1 - z0) / float64(zSteps)
	for iz := 0; iz < zSteps; iz++ {
		za := z0 + float64(iz)*dz
		zb := za + dz
		wa := amp * math.Sin(float64(iz)*math.Pi)
		wb := amp * math.Sin(float64(iz+1)*math.Pi)
		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			// Inner pipe surface (normals point inward toward pipe centerline).
			p00 := [3]float64{c0 * (rx + wa), centerY + s0*(ry+wa), za}
			p10 := [3]float64{c1 * (rx + wa), centerY + s1*(ry+wa), za}
			p11 := [3]float64{c1 * (rx + wb), centerY + s1*(ry+wb), zb}
			p01 := [3]float64{c0 * (rx + wb), centerY + s0*(ry+wb), zb}
			u0 := float64(i) / float64(segs) * 4.0
			u1 := float64(i+1) / float64(segs) * 4.0
			m.AddQuad(p00, p01, p11, p10, u0, za, u1, zb)

			// Outer pipe shell (normals point outward).
			q00 := [3]float64{c0 * (rx + thick + wa*0.5), centerY + s0*(ry+thick+wa*0.5), za}
			q10 := [3]float64{c1 * (rx + thick + wa*0.5), centerY + s1*(ry+thick+wa*0.5), za}
			q11 := [3]float64{c1 * (rx + thick + wb*0.5), centerY + s1*(ry+thick+wb*0.5), zb}
			q01 := [3]float64{c0 * (rx + thick + wb*0.5), centerY + s0*(ry+thick+wb*0.5), zb}
			m.AddQuad(q00, q10, q11, q01, u0, za, u1, zb)
		}
	}

	// End rings at z0 and z1.
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0 := [2]float64{c0 * rx, centerY + s0*ry}
		in1 := [2]float64{c1 * rx, centerY + s1*ry}
		out0 := [2]float64{c0 * (rx + thick), centerY + s0*(ry+thick)}
		out1 := [2]float64{c1 * (rx + thick), centerY + s1*(ry+thick)}

		// z0 cap (-Z).
		m.AddQuad(
			[3]float64{out0[0], out0[1], z0},
			[3]float64{in0[0], in0[1], z0},
			[3]float64{in1[0], in1[1], z0},
			[3]float64{out1[0], out1[1], z0},
			0, 0, 1, 1,
		)
		// z1 cap (+Z).
		m.AddQuad(
			[3]float64{out0[0], out0[1], z1},
			[3]float64{out1[0], out1[1], z1},
			[3]float64{in1[0], in1[1], z1},
			[3]float64{in0[0], in0[1], z1},
			0, 0, 1, 1,
		)
	}
}

func mswrAddPipeCollar(m *mswrSubmesh, irx, iry, orx, ory, centerY, z0, z1 float64, segs int) {
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0 := [2]float64{c0 * irx, centerY + s0*iry}
		in1 := [2]float64{c1 * irx, centerY + s1*iry}
		out0 := [2]float64{c0 * orx, centerY + s0*ory}
		out1 := [2]float64{c1 * orx, centerY + s1*ory}

		// Inner face.
		m.AddQuad(
			[3]float64{in0[0], in0[1], z0},
			[3]float64{in0[0], in0[1], z1},
			[3]float64{in1[0], in1[1], z1},
			[3]float64{in1[0], in1[1], z0},
			0, 0, 1, 1,
		)
		// Outer face.
		m.AddQuad(
			[3]float64{out0[0], out0[1], z0},
			[3]float64{out1[0], out1[1], z0},
			[3]float64{out1[0], out1[1], z1},
			[3]float64{out0[0], out0[1], z1},
			0, 0, 1, 1,
		)
		// Front & back rings.
		m.AddQuad(
			[3]float64{out0[0], out0[1], z0},
			[3]float64{in0[0], in0[1], z0},
			[3]float64{in1[0], in1[1], z0},
			[3]float64{out1[0], out1[1], z0},
			0, 0, 1, 1,
		)
		m.AddQuad(
			[3]float64{out0[0], out0[1], z1},
			[3]float64{out1[0], out1[1], z1},
			[3]float64{in1[0], in1[1], z1},
			[3]float64{in0[0], in0[1], z1},
			0, 0, 1, 1,
		)
	}
}

func mswrAddChamberDome(m *mswrSubmesh, halfW, halfL, thick, springY, domeH, manholeR float64, segs int) {
	rings := int(math.Max(4, float64(segs)/3))
	for r := 0; r < rings; r++ {
		t0 := float64(r) / float64(rings)
		t1 := float64(r+1) / float64(rings)
		// Smooth dome profile from perimeter (t=0) to manhole collar (t=1).
		y0 := springY + domeH*math.Sin(t0*math.Pi*0.5)
		y1 := springY + domeH*math.Sin(t1*math.Pi*0.5)
		rx0 := halfW*(1-t0) + manholeR*t0
		rz0 := halfL*(1-t0) + manholeR*t0
		rx1 := halfW*(1-t1) + manholeR*t1
		rz1 := halfL*(1-t1) + manholeR*t1

		for i := 0; i < segs; i++ {
			a0 := 2 * math.Pi * float64(i) / float64(segs)
			a1 := 2 * math.Pi * float64(i+1) / float64(segs)
			// Blend from rounded square at base (t=0) to circle at manhole (t=1).
			p00 := mswrSquirclePt(a0, rx0, rz0, 1-t0)
			p10 := mswrSquirclePt(a1, rx0, rz0, 1-t0)
			p11 := mswrSquirclePt(a1, rx1, rz1, 1-t1)
			p01 := mswrSquirclePt(a0, rx1, rz1, 1-t1)

			// Inner dome surface (pointing downward/inward).
			m.AddQuad(
				[3]float64{p10[0], y0, p10[1]},
				[3]float64{p00[0], y0, p00[1]},
				[3]float64{p01[0], y1, p01[1]},
				[3]float64{p11[0], y1, p11[1]},
				float64(i+1)/float64(segs)*4, t0*2, float64(i)/float64(segs)*4, t1*2,
			)
			// Outer dome shell (pointing upward/outward).
			q00 := mswrSquirclePt(a0, rx0+thick, rz0+thick, 1-t0)
			q10 := mswrSquirclePt(a1, rx0+thick, rz0+thick, 1-t0)
			q11 := mswrSquirclePt(a1, rx1+thick, rz1+thick, 1-t1)
			q01 := mswrSquirclePt(a0, rx1+thick, rz1+thick, 1-t1)
			m.AddQuad(
				[3]float64{q00[0], y0 + thick*0.7, q00[1]},
				[3]float64{q01[0], y1 + thick*0.7, q01[1]},
				[3]float64{q11[0], y1 + thick*0.7, q11[1]},
				[3]float64{q10[0], y0 + thick*0.7, q10[1]},
				float64(i)/float64(segs)*4, t0*2, float64(i+1)/float64(segs)*4, t1*2,
			)
		}
	}
}

func mswrSquirclePt(angle, rx, rz, squareness float64) [2]float64 {
	c, s := math.Cos(angle), math.Sin(angle)
	// Map circle to square then blend by squareness.
	maxCS := math.Max(math.Abs(c), math.Abs(s))
	if maxCS < 1e-6 {
		maxCS = 1
	}
	sx := c / maxCS
	sz := s / maxCS
	x := rx * (c*(1-squareness) + sx*squareness)
	z := rz * (s*(1-squareness) + sz*squareness)
	return [2]float64{x, z}
}

func mswrAddHollowCylinder(m *mswrSubmesh, cx, y0, cz, rIn, rOut, h float64, segs int) {
	y1 := y0 + h
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Outer wall.
		m.AddQuad(
			[3]float64{cx + c0*rOut, y0, cz + s0*rOut},
			[3]float64{cx + c0*rOut, y1, cz + s0*rOut},
			[3]float64{cx + c1*rOut, y1, cz + s1*rOut},
			[3]float64{cx + c1*rOut, y0, cz + s1*rOut},
			0, 0, 1, 1,
		)
		// Inner wall.
		m.AddQuad(
			[3]float64{cx + c0*rIn, y0, cz + s0*rIn},
			[3]float64{cx + c1*rIn, y0, cz + s1*rIn},
			[3]float64{cx + c1*rIn, y1, cz + s1*rIn},
			[3]float64{cx + c0*rIn, y1, cz + s0*rIn},
			0, 0, 1, 1,
		)
		// Top rim.
		m.AddQuad(
			[3]float64{cx + c0*rIn, y1, cz + s0*rIn},
			[3]float64{cx + c1*rIn, y1, cz + s1*rIn},
			[3]float64{cx + c1*rOut, y1, cz + s1*rOut},
			[3]float64{cx + c0*rOut, y1, cz + s0*rOut},
			0, 0, 1, 1,
		)
	}
}

func mswrExtrudeStrip(m *mswrSubmesh, profile [][2]float64, z0, z1 float64, inward bool) {
	uAcc := 0.0
	for i := 0; i < len(profile)-1; i++ {
		p0, p1 := profile[i], profile[i+1]
		segLen := math.Hypot(p1[0]-p0[0], p1[1]-p0[1])
		uNext := uAcc + segLen
		a := [3]float64{p0[0], p0[1], z0}
		b := [3]float64{p1[0], p1[1], z0}
		c := [3]float64{p1[0], p1[1], z1}
		d := [3]float64{p0[0], p0[1], z1}
		if inward {
			m.AddQuad(a, d, c, b, uAcc, z0, uNext, z1)
		} else {
			m.AddQuad(a, b, c, d, uAcc, z0, uNext, z1)
		}
		uAcc = uNext
	}
}

func mswrAddWaterStrip(m *mswrSubmesh, xMin, xMax, zMin, zMax, yBase float64, nx, nz float64, rng *mswrRNG) {
	ixN := int(math.Max(2, nx))
	izN := int(math.Max(2, nz))
	dx := (xMax - xMin) / float64(ixN)
	dz := (zMax - zMin) / float64(izN)
	phase := rng.Float64() * math.Pi * 2

	grid := make([][3]float64, (ixN+1)*(izN+1))
	for iz := 0; iz <= izN; iz++ {
		z := zMin + float64(iz)*dz
		for ix := 0; ix <= ixN; ix++ {
			x := xMin + float64(ix)*dx
			ripple := 0.012*math.Sin(z*2.6+phase)*math.Cos(x*3.1+phase*0.5) +
				0.006*math.Sin(z*5.4-x*2.2+phase)
			grid[iz*(ixN+1)+ix] = [3]float64{x, yBase + ripple, z}
		}
	}

	for iz := 0; iz < izN; iz++ {
		for ix := 0; ix < ixN; ix++ {
			p00 := grid[iz*(ixN+1)+ix]
			p10 := grid[iz*(ixN+1)+ix+1]
			p11 := grid[(iz+1)*(ixN+1)+ix+1]
			p01 := grid[(iz+1)*(ixN+1)+ix]
			// Upward-facing (+Y) quad: (p00, p01, p11, p10) -> (0,0,+dz) x (+dx,0,0) = (0,+Y,0).
			m.AddQuad(p00, p01, p11, p10, p00[0], p00[2], p11[0], p11[2])
		}
	}
}

func mswrAddWallLadder(m *mswrSubmesh, xWall, yBot, yTop, zCenter, dirX, ladderW float64) {
	halfLW := ladderW * 0.5
	xRail := xWall + dirX*0.10
	// Two vertical rails.
	for _, sz := range []float64{-1, 1} {
		m.AddCylinder(
			[3]float64{xRail, yBot, zCenter + sz*halfLW},
			[3]float64{xRail, yTop, zCenter + sz*halfLW},
			0.022, 0.022, 8, true, true,
		)
		// Standoff brackets into wall.
		for _, frac := range []float64{0.18, 0.55, 0.88} {
			by := yBot + (yTop-yBot)*frac
			m.AddCylinder(
				[3]float64{xWall - dirX*0.04, by, zCenter + sz*halfLW},
				[3]float64{xRail, by, zCenter + sz*halfLW},
				0.018, 0.018, 6, true, true,
			)
		}
	}
	// Horizontal rungs.
	for ry := yBot + 0.28; ry <= yTop-0.16; ry += 0.30 {
		m.AddCylinder(
			[3]float64{xRail, ry, zCenter - halfLW},
			[3]float64{xRail, ry, zCenter + halfLW},
			0.016, 0.016, 8, true, true,
		)
	}
}

func mswrAddSideGrate(metal, wall *mswrSubmesh, xWall, yBot, zCenter, width, height, dirX float64) {
	halfW := width * 0.5
	frameT := 0.07
	// Masonry frame surround.
	wall.AddBox(xWall+dirX*0.04, yBot+height+frameT*0.5, zCenter, 0.14, frameT*1.4, width+frameT*3)
	// Iron outer rectangular frame.
	metal.AddBox(xWall+dirX*0.03, yBot+frameT*0.5, zCenter, 0.06, frameT, width)
	metal.AddBox(xWall+dirX*0.03, yBot+height-frameT*0.5, zCenter, 0.06, frameT, width)
	metal.AddBox(xWall+dirX*0.03, yBot+height*0.5, zCenter-halfW+frameT*0.5, 0.06, height, frameT)
	metal.AddBox(xWall+dirX*0.03, yBot+height*0.5, zCenter+halfW-frameT*0.5, 0.06, height, frameT)

	// Vertical iron bars.
	bars := int(math.Max(4, math.Round(width/0.16)))
	for i := 1; i < bars; i++ {
		bz := zCenter - halfW + float64(i)*width/float64(bars)
		metal.AddCylinder(
			[3]float64{xWall + dirX*0.03, yBot + frameT, bz},
			[3]float64{xWall + dirX*0.03, yBot + height - frameT, bz},
			0.016, 0.016, 6, true, true,
		)
	}
	// Horizontal crossbar.
	metal.AddCylinder(
		[3]float64{xWall + dirX*0.03, yBot + height*0.5, zCenter - halfW + frameT},
		[3]float64{xWall + dirX*0.03, yBot + height*0.5, zCenter + halfW - frameT},
		0.018, 0.018, 6, true, true,
	)
}

func mswrAddFloorGrate(m *mswrSubmesh, cx, y, cz, sx, sz float64) {
	frameT := 0.035
	barH := 0.024
	m.AddBox(cx, y, cz-sz*0.5+frameT*0.5, sx, barH, frameT)
	m.AddBox(cx, y, cz+sz*0.5-frameT*0.5, sx, barH, frameT)
	m.AddBox(cx-sx*0.5+frameT*0.5, y, cz, frameT, barH, sz)
	m.AddBox(cx+sx*0.5-frameT*0.5, y, cz, frameT, barH, sz)

	bars := int(math.Max(3, math.Round(sz/0.09)))
	for i := 1; i < bars; i++ {
		bz := cz - sz*0.5 + float64(i)*sz/float64(bars)
		m.AddBox(cx, y, bz, sx-frameT*2, barH*0.8, 0.018)
	}
}

func mswrAddPortcullis(m *mswrSubmesh, halfSpanX, yBot, yTop, zPos, halfCW float64) {
	// Heavy top header beam.
	m.AddBox(0, yTop, zPos, halfSpanX*2, 0.10, 0.10)
	// Horizontal crossbars.
	for _, frac := range []float64{0.25, 0.60} {
		by := yBot + (yTop-yBot)*frac
		m.AddBox(0, by, zPos, halfSpanX*2, 0.055, 0.065)
	}
	// Vertical iron spikes spanning the canal and side bays.
	bars := int(math.Max(7, math.Round((halfSpanX*2)/0.26)))
	for i := 0; i <= bars; i++ {
		x := -halfSpanX + float64(i)*(halfSpanX*2)/float64(bars)
		// Lower tip dips deeper over the central canal.
		tipY := yBot
		if math.Abs(x) < halfCW-0.06 {
			tipY = yBot - 0.16
		}
		m.AddCylinder(
			[3]float64{x, tipY + 0.10, zPos},
			[3]float64{x, yTop, zPos},
			0.024, 0.024, 8, true, true,
		)
		// Pointed spike tip at bottom.
		m.AddCylinder(
			[3]float64{x, tipY, zPos},
			[3]float64{x, tipY + 0.10, zPos},
			0.002, 0.024, 6, false, true,
		)
	}
}

func mswrAddRailingRun(m *mswrSubmesh, x0, y0, z0, x1, y1, z1, railH float64, posts int) {
	if posts < 2 {
		posts = 2
	}
	for i := 0; i < posts; i++ {
		t := float64(i) / float64(posts-1)
		px := x0 + (x1-x0)*t
		py := y0 + (y1-y0)*t
		pz := z0 + (z1-z0)*t
		m.AddCylinder(
			[3]float64{px, py, pz},
			[3]float64{px, py + railH, pz},
			0.022, 0.022, 8, true, true,
		)
	}
	// Top rail and mid rail.
	for _, frac := range []float64{0.52, 1.0} {
		m.AddCylinder(
			[3]float64{x0, y0 + railH*frac, z0},
			[3]float64{x1, y1 + railH*frac, z1},
			0.020, 0.020, 8, true, true,
		)
	}
}

func mswrAddHangingCageLamp(metal, light *mswrSubmesh, x, ceilingY, z, chainLen float64) {
	// Ceiling mount plate.
	metal.AddCylinder(
		[3]float64{x, ceilingY - 0.04, z},
		[3]float64{x, ceilingY + 0.02, z},
		0.09, 0.09, 10, true, true,
	)
	// Suspension rod/chain.
	hoodY := ceilingY - chainLen
	metal.AddCylinder(
		[3]float64{x, hoodY + 0.04, z},
		[3]float64{x, ceilingY - 0.04, z},
		0.015, 0.015, 6, true, true,
	)
	// Conical metal shade hood.
	metal.AddCylinder(
		[3]float64{x, hoodY - 0.02, z},
		[3]float64{x, hoodY + 0.06, z},
		0.18, 0.06, 12, true, true,
	)
	// Emissive glass bulb core.
	bulbBot := hoodY - 0.24
	light.AddCylinder(
		[3]float64{x, bulbBot, z},
		[3]float64{x, hoodY - 0.02, z},
		0.065, 0.085, 10, true, true,
	)
	// Protective wire cage ribs and bottom ring.
	cageR := 0.11
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		rx, rz := math.Cos(a)*cageR, math.Sin(a)*cageR
		metal.AddCylinder(
			[3]float64{x + rx, bulbBot - 0.02, z + rz},
			[3]float64{x + rx, hoodY - 0.02, z + rz},
			0.009, 0.009, 6, true, true,
		)
	}
	metal.AddTorus([3]float64{x, bulbBot - 0.02, z}, [3]float64{0, 1, 0}, cageR, 0.010, 12, 6)
}

func mswrAddBulkheadLight(metal, light *mswrSubmesh, x, y, z, dirX float64) {
	metal.AddBox(x, y, z, 0.08, 0.16, 0.28)
	light.AddBox(x+dirX*0.05, y, z, 0.05, 0.11, 0.22)
	// Guard bars.
	for _, dz := range []float64{-0.07, 0.0, 0.07} {
		metal.AddBox(x+dirX*0.08, y, z+dz, 0.015, 0.14, 0.015)
	}
}

func mswrAddFluorescentCage(metal, light *mswrSubmesh, x, y, z, length float64) {
	// Mounting housing.
	metal.AddBox(x, y+0.04, z, 0.18, 0.06, length+0.08)
	// End caps.
	metal.AddBox(x, y-0.02, z-length*0.5-0.02, 0.16, 0.10, 0.04)
	metal.AddBox(x, y-0.02, z+length*0.5+0.02, 0.16, 0.10, 0.04)
	// Glowing fluorescent tube.
	light.AddCylinder(
		[3]float64{x, y - 0.02, z - length*0.5},
		[3]float64{x, y - 0.02, z + length*0.5},
		0.028, 0.028, 8, true, true,
	)
	// Protective wire cage bars.
	for _, sx := range []float64{-0.07, 0.0, 0.07} {
		metal.AddCylinder(
			[3]float64{x + sx, y - 0.07, z - length*0.5},
			[3]float64{x + sx, y - 0.07, z + length*0.5},
			0.008, 0.008, 6, true, true,
		)
	}
}

func mswrAddValveWheel(m *mswrSubmesh, cx, cy, cz float64, axis [3]float64, radius float64) {
	// Stem into pipe.
	m.AddCylinder(
		[3]float64{cx - axis[0]*0.16, cy - axis[1]*0.16, cz - axis[2]*0.16},
		[3]float64{cx, cy, cz},
		0.024, 0.024, 8, true, true,
	)
	// Wheel rim torus.
	m.AddTorus([3]float64{cx, cy, cz}, axis, radius, 0.022, 16, 8)
	// Four spokes.
	u, v := mswrOrthoBasis(axis)
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi * 0.5
		dx := (u[0]*math.Cos(a) + v[0]*math.Sin(a)) * radius
		dy := (u[1]*math.Cos(a) + v[1]*math.Sin(a)) * radius
		dz := (u[2]*math.Cos(a) + v[2]*math.Sin(a)) * radius
		m.AddCylinder(
			[3]float64{cx, cy, cz},
			[3]float64{cx + dx, cy + dy, cz + dz},
			0.014, 0.014, 6, true, true,
		)
	}
}

func mswrAddWallTorch(metal, light *mswrSubmesh, xWall, y, z, dirX float64, rng *mswrRNG) {
	// Iron wall backplate.
	metal.AddBox(xWall+dirX*0.02, y, z, 0.04, 0.28, 0.11)
	// Angled torch shaft.
	xTip := xWall + dirX*0.24
	yTip := y + 0.22
	metal.AddCylinder(
		[3]float64{xWall + dirX*0.04, y - 0.06, z},
		[3]float64{xTip, yTip, z},
		0.020, 0.028, 8, true, true,
	)
	// Iron brazier cup.
	metal.AddCylinder(
		[3]float64{xTip, yTip - 0.02, z},
		[3]float64{xTip, yTip + 0.09, z},
		0.036, 0.068, 8, true, true,
	)
	// Sculpted emissive flame cone.
	flameH := 0.22 + (rng.Float64()-0.5)*0.04
	light.AddCylinder(
		[3]float64{xTip, yTip + 0.07, z},
		[3]float64{xTip, yTip + 0.07 + flameH, z},
		0.052, 0.004, 8, true, false,
	)
}

// -----------------------------------------------------------------------------
// Low-Level Indexed Mesh Primitives
// -----------------------------------------------------------------------------

type mswrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mswrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mswrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mswrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// addQuad emits two CCW triangles (p0,p1,p2) and (p0,p2,p3) with geometric normal (p1-p0)x(p2-p0).
func (m *mswrSubmesh) AddQuad(p0, p1, p2, p3 [3]float64, u0, v0, u1, v1 float64) {
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	nx, ny, nz := mswrCross3(e1[0], e1[1], e1[2], e2[0], e2[1], e2[2])
	nx, ny, nz = mswrNormalize3(nx, ny, nz)

	i0 := m.AddVertex(p0[0], p0[1], p0[2], nx, ny, nz, u0, v0)
	i1 := m.AddVertex(p1[0], p1[1], p1[2], nx, ny, nz, u1, v0)
	i2 := m.AddVertex(p2[0], p2[1], p2[2], nx, ny, nz, u1, v1)
	i3 := m.AddVertex(p3[0], p3[1], p3[2], nx, ny, nz, u0, v1)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

func (m *mswrSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z face
	m.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, 0, 0, sx, sy)
	// -Z face
	m.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, 0, 0, sx, sy)
	// +X face
	m.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, 0, 0, sz, sy)
	// -X face
	m.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, 0, 0, sz, sy)
	// +Y face
	m.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, 0, 0, sx, sz)
	// -Y face
	m.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, 0, 0, sx, sz)
}

func (m *mswrSubmesh) AddCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, capStart, capEnd bool) {
	if segs < 5 {
		segs = 5
	}
	ax := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	length := math.Sqrt(ax[0]*ax[0] + ax[1]*ax[1] + ax[2]*ax[2])
	if length < 1e-6 {
		return
	}
	dir := [3]float64{ax[0] / length, ax[1] / length, ax[2] / length}
	u, v := mswrOrthoBasis(dir)

	ring0 := make([][3]float64, segs+1)
	ring1 := make([][3]float64, segs+1)
	norms := make([][3]float64, segs+1)
	for i := 0; i <= segs; i++ {
		a := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(a), math.Sin(a)
		rx := u[0]*ca + v[0]*sa
		ry := u[1]*ca + v[1]*sa
		rz := u[2]*ca + v[2]*sa
		ring0[i] = [3]float64{p0[0] + rx*r0, p0[1] + ry*r0, p0[2] + rz*r0}
		ring1[i] = [3]float64{p1[0] + rx*r1, p1[1] + ry*r1, p1[2] + rz*r1}
		nx, ny, nz := mswrNormalize3(rx, ry, rz)
		norms[i] = [3]float64{nx, ny, nz}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i00 := m.AddVertex(ring0[i][0], ring0[i][1], ring0[i][2], norms[i][0], norms[i][1], norms[i][2], u0, 0)
		i10 := m.AddVertex(ring0[i+1][0], ring0[i+1][1], ring0[i+1][2], norms[i+1][0], norms[i+1][1], norms[i+1][2], u1, 0)
		i11 := m.AddVertex(ring1[i+1][0], ring1[i+1][1], ring1[i+1][2], norms[i+1][0], norms[i+1][1], norms[i+1][2], u1, length)
		i01 := m.AddVertex(ring1[i][0], ring1[i][1], ring1[i][2], norms[i][0], norms[i][1], norms[i][2], u0, length)
		// With u x v = dir, going i -> i+1 is CCW around +dir, so (i00, i10, i11) faces outward.
		m.AddTri(i00, i10, i11)
		m.AddTri(i00, i11, i01)
	}

	if capStart && r0 > 1e-5 {
		cIdx := m.AddVertex(p0[0], p0[1], p0[2], -dir[0], -dir[1], -dir[2], 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a := m.AddVertex(ring0[i][0], ring0[i][1], ring0[i][2], -dir[0], -dir[1], -dir[2], 0, 0)
			b := m.AddVertex(ring0[i+1][0], ring0[i+1][1], ring0[i+1][2], -dir[0], -dir[1], -dir[2], 1, 0)
			m.AddTri(cIdx, b, a)
		}
	}
	if capEnd && r1 > 1e-5 {
		cIdx := m.AddVertex(p1[0], p1[1], p1[2], dir[0], dir[1], dir[2], 0.5, 0.5)
		for i := 0; i < segs; i++ {
			a := m.AddVertex(ring1[i][0], ring1[i][1], ring1[i][2], dir[0], dir[1], dir[2], 0, 0)
			b := m.AddVertex(ring1[i+1][0], ring1[i+1][1], ring1[i+1][2], dir[0], dir[1], dir[2], 1, 0)
			m.AddTri(cIdx, a, b)
		}
	}
}

func (m *mswrSubmesh) AddTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	nx, ny, nz := mswrNormalize3(axis[0], axis[1], axis[2])
	dir := [3]float64{nx, ny, nz}
	u, v := mswrOrthoBasis(dir)

	base := uint32(len(m.positions))
	for i := 0; i <= majorSegs; i++ {
		theta := 2 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := [3]float64{u[0]*ct + v[0]*st, u[1]*ct + v[1]*st, u[2]*ct + v[2]*st}
		for j := 0; j <= minorSegs; j++ {
			phi := 2 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			onx := rad[0]*cp + dir[0]*sp
			ony := rad[1]*cp + dir[1]*sp
			onz := rad[2]*cp + dir[2]*sp
			px := center[0] + rad[0]*majorR + onx*minorR
			py := center[1] + rad[1]*majorR + ony*minorR
			pz := center[2] + rad[2]*majorR + onz*minorR
			m.AddVertex(px, py, pz, onx, ony, onz, float64(i)/float64(majorSegs), float64(j)/float64(minorSegs))
		}
	}

	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := base + uint32(i+1)*stride + uint32(j)
			c := base + uint32(i+1)*stride + uint32(j+1)
			d := base + uint32(i)*stride + uint32(j+1)
			m.AddTri(a, b, c)
			m.AddTri(a, c, d)
		}
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, Color & Atomic File Utilities
// -----------------------------------------------------------------------------

func mswrOrthoBasis(n [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.9 {
		up = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mswrCross3(up[0], up[1], up[2], n[0], n[1], n[2])
	ux, uy, uz = mswrNormalize3(ux, uy, uz)
	vx, vy, vz := mswrCross3(n[0], n[1], n[2], ux, uy, uz)
	vx, vy, vz = mswrNormalize3(vx, vy, vz)
	return [3]float64{ux, uy, uz}, [3]float64{vx, vy, vz}
}

func mswrCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mswrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mswrRNG struct {
	state uint64
}

func mswrNewRNG(seed int64) *mswrRNG {
	s := uint64(seed) ^ 0x517cc1b727220a95
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mswrRNG{state: s}
}

func (r *mswrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mswrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mswrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mswrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mswrCleanZero(v[0]), mswrCleanZero(v[1]), mswrCleanZero(v[2])}
}

func mswrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mswrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mswrSRGBToLinear(float64(r) / 255.0),
		mswrSRGBToLinear(float64(g) / 255.0),
		mswrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mswrSRGBToLinear(c float64) float64 {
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

func mswrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsewer-*.tmp")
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
