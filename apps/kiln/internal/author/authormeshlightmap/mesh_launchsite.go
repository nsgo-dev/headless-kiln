package authormeshlightmap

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
	mlchDefaultPreset        = "orbital"
	mlchDefaultPadRadius     = 18.0
	mlchDefaultTowerHeight   = 32.0
	mlchDefaultSwingArms     = 4
	mlchDefaultMasts         = 4
	mlchDefaultDoorOpen      = 0.45
	mlchDefaultSegments      = 20
	mlchDefaultSeed          = int64(1)
	mlchDefaultConcreteColor = "#8a8d91"
	mlchDefaultSteelColor    = "#b83a2b"
	mlchDefaultTankColor     = "#e6e9ec"
	mlchDefaultWarningColor  = "#e8a820"
	mlchDefaultGlowColor     = "#38d8ff"

	mlchMinSegments  = 8
	mlchMaxSegments  = 64
	mlchMinSwingArms = 0
	mlchMaxSwingArms = 12
	mlchMinMasts     = 0
	mlchMaxMasts     = 12
)

// MeshLaunchsiteOptions configures BuildMeshLaunchsite and WriteMeshLaunchsiteGLB.
type MeshLaunchsiteOptions struct {
	Preset        string
	PadRadius     float64
	TowerHeight   float64
	SwingArms     int
	Masts         int
	DoorOpen      float64
	Segments      int
	Seed          int64
	ConcreteColor string
	SteelColor    string
	TankColor     string
	WarningColor  string
	GlowColor     string
}

// DefaultMeshLaunchsiteOptions returns the default procedural rocket launchsite generator options.
func DefaultMeshLaunchsiteOptions() MeshLaunchsiteOptions {
	return MeshLaunchsiteOptions{
		Preset:        mlchDefaultPreset,
		PadRadius:     mlchDefaultPadRadius,
		TowerHeight:   mlchDefaultTowerHeight,
		SwingArms:     mlchDefaultSwingArms,
		Masts:         mlchDefaultMasts,
		DoorOpen:      mlchDefaultDoorOpen,
		Segments:      mlchDefaultSegments,
		Seed:          mlchDefaultSeed,
		ConcreteColor: mlchDefaultConcreteColor,
		SteelColor:    mlchDefaultSteelColor,
		TankColor:     mlchDefaultTankColor,
		WarningColor:  mlchDefaultWarningColor,
		GlowColor:     mlchDefaultGlowColor,
	}
}

// MeshLaunchsiteReport summarizes a BuildMeshLaunchsite or WriteMeshLaunchsiteGLB run.
type MeshLaunchsiteReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	PadRadius   float64    `json:"padRadius"`
	TowerHeight float64    `json:"towerHeight"`
	SwingArms   int        `json:"swingArms"`
	Masts       int        `json:"masts"`
	DoorOpen    float64    `json:"doorOpen"`
	Segments    int        `json:"segments"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mlchNormalizedOpts struct {
	preset        string
	padRadius     float64
	towerHeight   float64
	swingArms     int
	masts         int
	doorOpen      float64
	segments      int
	seed          int64
	concreteColor [3]float64
	steelColor    [3]float64
	tankColor     [3]float64
	warningColor  [3]float64
	glowColor     [3]float64
}

func mlchNormalizeOptions(opts MeshLaunchsiteOptions) (mlchNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mlchDefaultPreset
	}
	switch preset {
	case "orbital", "silo", "seaplatform", "massdriver", "retro":
	default:
		return mlchNormalizedOpts{}, fmt.Errorf("gen mesh launchsite: unsupported preset %q (want orbital, silo, seaplatform, massdriver, or retro)", opts.Preset)
	}

	if !mlchIsFinite(opts.PadRadius) || opts.PadRadius <= 0 {
		return mlchNormalizedOpts{}, fmt.Errorf("gen mesh launchsite: pad-radius must be finite and > 0, got %v", opts.PadRadius)
	}
	if !mlchIsFinite(opts.TowerHeight) || opts.TowerHeight <= 0 {
		return mlchNormalizedOpts{}, fmt.Errorf("gen mesh launchsite: tower-height must be finite and > 0, got %v", opts.TowerHeight)
	}
	if opts.SwingArms < mlchMinSwingArms || opts.SwingArms > mlchMaxSwingArms {
		return mlchNormalizedOpts{}, fmt.Errorf("gen mesh launchsite: swing-arms must be in [%d, %d], got %d", mlchMinSwingArms, mlchMaxSwingArms, opts.SwingArms)
	}
	if opts.Masts < mlchMinMasts || opts.Masts > mlchMaxMasts {
		return mlchNormalizedOpts{}, fmt.Errorf("gen mesh launchsite: masts must be in [%d, %d], got %d", mlchMinMasts, mlchMaxMasts, opts.Masts)
	}
	if !mlchIsFinite(opts.DoorOpen) || opts.DoorOpen < 0 || opts.DoorOpen > 1 {
		return mlchNormalizedOpts{}, fmt.Errorf("gen mesh launchsite: door-open must be in [0, 1], got %v", opts.DoorOpen)
	}
	if opts.Segments < mlchMinSegments || opts.Segments > mlchMaxSegments {
		return mlchNormalizedOpts{}, fmt.Errorf("gen mesh launchsite: segments must be in [%d, %d], got %d", mlchMinSegments, mlchMaxSegments, opts.Segments)
	}

	parseColor := func(raw, def, name string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mlchParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	concreteColor, err := parseColor(opts.ConcreteColor, mlchDefaultConcreteColor, "concrete-color")
	if err != nil {
		return mlchNormalizedOpts{}, err
	}
	steelColor, err := parseColor(opts.SteelColor, mlchDefaultSteelColor, "steel-color")
	if err != nil {
		return mlchNormalizedOpts{}, err
	}
	tankColor, err := parseColor(opts.TankColor, mlchDefaultTankColor, "tank-color")
	if err != nil {
		return mlchNormalizedOpts{}, err
	}
	warningColor, err := parseColor(opts.WarningColor, mlchDefaultWarningColor, "warning-color")
	if err != nil {
		return mlchNormalizedOpts{}, err
	}
	glowColor, err := parseColor(opts.GlowColor, mlchDefaultGlowColor, "glow-color")
	if err != nil {
		return mlchNormalizedOpts{}, err
	}

	return mlchNormalizedOpts{
		preset:        preset,
		padRadius:     opts.PadRadius,
		towerHeight:   opts.TowerHeight,
		swingArms:     opts.SwingArms,
		masts:         opts.Masts,
		doorOpen:      opts.DoorOpen,
		segments:      opts.Segments,
		seed:          opts.Seed,
		concreteColor: concreteColor,
		steelColor:    steelColor,
		tankColor:     tankColor,
		warningColor:  warningColor,
		glowColor:     glowColor,
	}, nil
}

type mlchBuckets struct {
	concrete *mlchSubmesh
	steel    *mlchSubmesh
	tank     *mlchSubmesh
	warning  *mlchSubmesh
	glow     *mlchSubmesh
}

// BuildMeshLaunchsite constructs a deterministic procedural rocket launchsite megastructure model.
func BuildMeshLaunchsite(opts MeshLaunchsiteOptions) (*scenemodel.Built, MeshLaunchsiteReport, error) {
	cfg, err := mlchNormalizeOptions(opts)
	if err != nil {
		return nil, MeshLaunchsiteReport{}, err
	}

	b := &mlchBuckets{
		concrete: &mlchSubmesh{},
		steel:    &mlchSubmesh{},
		tank:     &mlchSubmesh{},
		warning:  &mlchSubmesh{},
		glow:     &mlchSubmesh{},
	}
	rng := mlchNewRNG(cfg.seed)

	switch cfg.preset {
	case "orbital":
		mlchBuildOrbital(cfg, rng, b)
	case "silo":
		mlchBuildSilo(cfg, rng, b)
	case "seaplatform":
		mlchBuildSeaPlatform(cfg, rng, b)
	case "massdriver":
		mlchBuildMassDriver(cfg, rng, b)
	case "retro":
		mlchBuildRetro(cfg, rng, b)
	}

	emissiveScale := float32(1.8)
	if cfg.preset == "massdriver" {
		emissiveScale = 2.4
	}

	mats := []struct {
		mesh *mlchSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: b.concrete,
			mat: scenemodel.Material{
				Name: "launchsite_concrete",
				BaseColor: math3d.Vec4{
					X: float32(cfg.concreteColor[0]),
					Y: float32(cfg.concreteColor[1]),
					Z: float32(cfg.concreteColor[2]),
					W: 1.0,
				},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			mesh: b.steel,
			mat: scenemodel.Material{
				Name:        "launchsite_steel",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.steelColor[0]),
					Y: float32(cfg.steelColor[1]),
					Z: float32(cfg.steelColor[2]),
					W: 1.0,
				},
				Roughness: 0.42,
				Metallic:  0.72,
			},
		},
		{
			mesh: b.tank,
			mat: scenemodel.Material{
				Name: "launchsite_tank",
				BaseColor: math3d.Vec4{
					X: float32(cfg.tankColor[0]),
					Y: float32(cfg.tankColor[1]),
					Z: float32(cfg.tankColor[2]),
					W: 1.0,
				},
				Roughness: 0.30,
				Metallic:  0.18,
			},
		},
		{
			mesh: b.warning,
			mat: scenemodel.Material{
				Name: "launchsite_warning",
				BaseColor: math3d.Vec4{
					X: float32(cfg.warningColor[0]),
					Y: float32(cfg.warningColor[1]),
					Z: float32(cfg.warningColor[2]),
					W: 1.0,
				},
				Roughness: 0.46,
				Metallic:  0.24,
			},
		},
		{
			mesh: b.glow,
			mat: scenemodel.Material{
				Name: "launchsite_glow",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glowColor[0]),
					Y: float32(cfg.glowColor[1]),
					Z: float32(cfg.glowColor[2]),
					W: 1.0,
				},
				Roughness: 0.20,
				Metallic:  0.10,
				Emissive: math3d.Vec3{
					X: float32(cfg.glowColor[0]) * emissiveScale,
					Y: float32(cfg.glowColor[1]) * emissiveScale,
					Z: float32(cfg.glowColor[2]) * emissiveScale,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(mats))
	for _, entry := range mats {
		if len(entry.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: entry.mesh.positions,
				Normals:   entry.mesh.normals,
				UVs:       entry.mesh.uvs,
				Indices:   authorwinding.FaceOutward(entry.mesh.positions, entry.mesh.normals, entry.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   entry.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("launchsite")
	if err := root.AddChild(node); err != nil {
		return nil, MeshLaunchsiteReport{}, fmt.Errorf("gen mesh launchsite: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"launchsite": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "launchsite",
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

	rep := MeshLaunchsiteReport{
		Preset:      cfg.preset,
		PadRadius:   cfg.padRadius,
		TowerHeight: cfg.towerHeight,
		SwingArms:   cfg.swingArms,
		Masts:       cfg.masts,
		DoorOpen:    cfg.doorOpen,
		Segments:    cfg.segments,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mlchCleanVec3(bMin),
		BoundsMax:   mlchCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshLaunchsiteGLB generates a procedural launchsite megastructure and writes it atomically to outPath.
func WriteMeshLaunchsiteGLB(outPath string, opts MeshLaunchsiteOptions) (MeshLaunchsiteReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshLaunchsiteReport{}, errors.New("gen mesh launchsite: output path is required")
	}

	built, rep, err := BuildMeshLaunchsite(opts)
	if err != nil {
		return MeshLaunchsiteReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshLaunchsiteReport{}, fmt.Errorf("gen mesh launchsite: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshLaunchsiteReport{}, fmt.Errorf("gen mesh launchsite: mkdir: %w", err)
	}
	if err := mlchWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshLaunchsiteReport{}, fmt.Errorf("gen mesh launchsite: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset 1: orbital (NASA-style heavy rocket launchpad)
// ---------------------------------------------------------------------------

func mlchBuildOrbital(cfg mlchNormalizedOpts, rng *mlchRNG, b *mlchBuckets) {
	r := cfg.padRadius
	th := cfg.towerHeight
	seg := cfg.segments

	// Base concrete apron slab grounded at Y=0.
	apronH := math.Max(0.45, r*0.035)
	mlchAddBox(b.concrete, 0, apronH*0.5, 0, r*2.0, apronH, r*2.0)

	// Elevated reinforced-concrete launch table with central flame trench along Z.
	tableW := r * 0.92
	tableL := r * 1.05
	tableH := math.Max(2.4, math.Min(r*0.26, th*0.18))
	trenchW := tableW * 0.36
	pierW := (tableW - trenchW) * 0.5
	pierOffsetX := (trenchW + pierW) * 0.5

	// Left and right concrete launch table piers flanking the flame trench.
	mlchAddBox(b.concrete, -pierOffsetX, apronH+tableH*0.5, 0, pierW, tableH, tableL)
	mlchAddBox(b.concrete, pierOffsetX, apronH+tableH*0.5, 0, pierW, tableH, tableL)

	// Top launch table deck slab spanning the piers with a central exhaust aperture.
	deckThick := math.Max(0.55, tableH*0.20)
	deckY := apronH + tableH
	apertureL := trenchW * 1.15
	endCapL := (tableL - apertureL) * 0.5
	if endCapL > 0.2 {
		mlchAddBox(b.concrete, 0, deckY-deckThick*0.5, -(apertureL+endCapL)*0.5, trenchW, deckThick, endCapL)
		mlchAddBox(b.concrete, 0, deckY-deckThick*0.5, (apertureL+endCapL)*0.5, trenchW, deckThick, endCapL)
	}

	// Twin angled flame-trench exhaust deflector wedges sloping outward along +Z and -Z.
	wedgeH := tableH * 0.62
	wedgeL := tableL * 0.42
	for _, dir := range []float64{-1, 1} {
		// Angled concrete blast wedge inside trench.
		c := mlchVec3{0, apronH + wedgeH*0.42, dir * wedgeL * 0.45}
		slopeDir := mlchUnit(mlchVec3{0, -wedgeH, dir * wedgeL})
		u := mlchVec3{1, 0, 0}
		n := mlchUnit(mlchCross(slopeDir, u))
		if n.y < 0 {
			n = mlchScale(n, -1)
		}
		mlchAddOrientedBox(b.concrete, c, u, n, slopeDir, trenchW*0.48, deckThick*0.45, math.Hypot(wedgeH, wedgeL)*0.5)

		// Exhaust tunnel retaining walls extending beyond the launch table.
		tunnelExt := r * 0.34
		wallZ := dir * (tableL*0.5 + tunnelExt*0.5)
		wallH := tableH * 0.55
		mlchAddBox(b.concrete, -trenchW*0.5-pierW*0.22, apronH+wallH*0.5, wallZ, pierW*0.44, wallH, tunnelExt)
		mlchAddBox(b.concrete, trenchW*0.5+pierW*0.22, apronH+wallH*0.5, wallZ, pierW*0.44, wallH, tunnelExt)

		// Warning safety curbs along flame trench exits.
		mlchAddBox(b.warning, -trenchW*0.5-pierW*0.22, apronH+wallH+0.12, wallZ, pierW*0.48, 0.24, tunnelExt)
		mlchAddBox(b.warning, trenchW*0.5+pierW*0.22, apronH+wallH+0.12, wallZ, pierW*0.48, 0.24, tunnelExt)
	}

	// Steel hold-down ring & 4 rocket support clamps around the exhaust aperture.
	ringR := trenchW * 0.48
	mlchAddHollowRing(b.steel, deckY, ringR*0.78, ringR, deckThick*0.65, seg)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cx := math.Cos(ang) * ringR * 0.92
		cz := math.Sin(ang) * ringR * 0.92
		mlchAddBox(b.warning, cx, deckY+deckThick*0.75, cz, ringR*0.22, deckThick*0.95, ringR*0.22)
	}

	// Tall lattice steel umbilical service tower on -X side of the launch table.
	towerW := math.Max(2.2, r*0.22)
	towerX := -(tableW*0.5 + towerW*0.48)
	towerZ := 0.0
	towerTop := math.Max(deckY+4.0, th)
	bays := mlchClampInt(int(math.Round((towerTop-apronH)/(towerW*1.15))), 4, 16)
	legR := math.Max(0.14, towerW*0.045)

	// Concrete tower pedestal.
	mlchAddBox(b.concrete, towerX, apronH+tableH*0.5, towerZ, towerW*1.15, tableH, towerW*1.15)
	// Steel lattice frame.
	mlchAddLatticeTower(b.steel, towerX, towerZ, deckY, towerTop, towerW, towerW*0.92, bays, legR)
	// Central elevator core inside tower.
	mlchAddBox(b.steel, towerX-towerW*0.18, (deckY+towerTop)*0.5, towerZ, towerW*0.32, towerTop-deckY, towerW*0.36)
	// Intermediate service decks.
	for i := 1; i <= bays; i += 2 {
		fy := deckY + (towerTop-deckY)*float64(i)/float64(bays)
		mlchAddBox(b.steel, towerX, fy, towerZ, towerW*1.04, 0.22, towerW*1.04)
	}
	// Top hammerhead crane jib & lightning rod.
	jibLen := towerW * 1.45
	mlchAddBox(b.steel, towerX+jibLen*0.25, towerTop+0.45, towerZ, jibLen, 0.65, towerW*0.36)
	mlchAddCylinder(b.steel, mlchVec3{towerX, towerTop + 0.7, towerZ}, mlchVec3{towerX, towerTop + towerW*0.85, towerZ}, legR*0.7, legR*0.2, 8, false, true)
	mlchAddSphere(b.glow, towerX, towerTop+towerW*0.88, towerZ, legR*1.6, legR*1.6, legR*1.6, 10, 8)

	// Umbilical swing arms + top crew access walkway.
	armLen := math.Abs(towerX) - ringR*0.65
	if armLen < 1.5 {
		armLen = 1.5
	}
	swingAngle := cfg.doorOpen * (math.Pi * 0.42)
	for i := 0; i < cfg.swingArms; i++ {
		frac := 0.26 + 0.66*float64(i+1)/float64(cfg.swingArms+1)
		ay := deckY + (towerTop-deckY)*frac
		pivot := mlchVec3{towerX + towerW*0.48, ay, towerZ + towerW*0.32}
		// Slight deterministic per-arm stagger with seed.
		ang := swingAngle + rng.Range(-0.04, 0.04)
		dir := mlchVec3{math.Cos(ang), 0, -math.Sin(ang)}
		side := mlchVec3{math.Sin(ang), 0, math.Cos(ang)}
		up := mlchVec3{0, 1, 0}

		isCrewArm := i == cfg.swingArms-1
		armW := towerW * 0.16
		armH := towerW * 0.18
		if isCrewArm {
			// Enclosed white crew access walkway with white-room tip.
			armW = towerW * 0.28
			armH = towerW * 0.34
			center := mlchAdd(pivot, mlchScale(dir, armLen*0.5))
			mlchAddOrientedBox(b.tank, center, dir, up, side, armLen*0.5, armH*0.5, armW*0.5)
			tip := mlchAdd(pivot, mlchScale(dir, armLen))
			mlchAddOrientedBox(b.tank, tip, dir, up, side, armW*0.65, armH*0.62, armW*0.65)
			// Glowing walkway window strip.
			mlchAddOrientedBox(b.glow, mlchAdd(center, mlchScale(side, armW*0.51)), dir, up, side, armLen*0.36, armH*0.16, 0.06)
		} else {
			center := mlchAdd(pivot, mlchScale(dir, armLen*0.5))
			mlchAddOrientedBox(b.steel, center, dir, up, side, armLen*0.5, armH*0.45, armW*0.45)
			// Umbilical coupling clamp in warning color.
			tip := mlchAdd(pivot, mlchScale(dir, armLen))
			mlchAddOrientedBox(b.warning, tip, dir, up, side, armW*0.45, armH*0.55, armW*0.55)
		}
	}

	// Spherical LOX & LH2 cryogenic fuel tanks on +X side.
	tankR := math.Max(1.6, r*0.16)
	tankX := r * 0.72
	tankZOffsets := []float64{-r * 0.32, r * 0.32}
	for idx, tz := range tankZOffsets {
		jitter := rng.Range(-r*0.025, r*0.025)
		cx := tankX + jitter
		cy := apronH + tankR*1.38
		mlchAddSphere(b.tank, cx, cy, tz, tankR, tankR, tankR, seg, mlchMaxInt(8, seg/2))
		// Equatorial steel ring band.
		mlchAddHollowRing(b.steel, cy-tankR*0.08, tankR*0.98, tankR*1.04, tankR*0.16, seg)
		// 4 steel support legs grounded onto concrete footing pad.
		mlchAddCylinder(b.concrete, mlchVec3{cx, apronH, tz}, mlchVec3{cx, apronH + 0.35, tz}, tankR*1.08, tankR*1.02, seg, false, true)
		for l := 0; l < 4; l++ {
			la := float64(l)*math.Pi*0.5 + math.Pi*0.25
			lx := cx + math.Cos(la)*tankR*0.78
			lz := tz + math.Sin(la)*tankR*0.78
			mlchAddCylinder(b.steel, mlchVec3{lx, apronH + 0.32, lz}, mlchVec3{lx, cy, lz}, tankR*0.08, tankR*0.07, 8, false, true)
		}
		// Cryo transfer pipe running to the launch table.
		pipeY := apronH + 0.85 + float64(idx)*0.32
		mlchAddCylinder(b.tank, mlchVec3{cx - tankR*0.7, pipeY, tz}, mlchVec3{tableW * 0.48, pipeY, tz * 0.45}, tankR*0.09, tankR*0.09, 8, true, true)
	}

	// Water-deluge tower on -X/+Z quadrant.
	delugeX := -r * 0.66
	delugeZ := r * 0.62
	delugeH := math.Max(deckY*1.85, towerTop*0.42)
	delugeR := math.Max(1.3, r*0.11)
	mlchAddCylinder(b.tank, mlchVec3{delugeX, delugeH - delugeR*1.4, delugeZ}, mlchVec3{delugeX, delugeH, delugeZ}, delugeR, delugeR, seg, true, true)
	mlchAddHemisphere(b.tank, delugeX, delugeH, delugeZ, delugeR, seg, mlchMaxInt(6, seg/3), false)
	// Standpipe + 4 braced steel legs.
	mlchAddCylinder(b.steel, mlchVec3{delugeX, apronH, delugeZ}, mlchVec3{delugeX, delugeH - delugeR*1.4, delugeZ}, delugeR*0.24, delugeR*0.24, 10, false, false)
	for l := 0; l < 4; l++ {
		la := float64(l)*math.Pi*0.5 + math.Pi*0.25
		bot := mlchVec3{delugeX + math.Cos(la)*delugeR*1.15, apronH, delugeZ + math.Sin(la)*delugeR*1.15}
		top := mlchVec3{delugeX + math.Cos(la)*delugeR*0.78, delugeH - delugeR*1.3, delugeZ + math.Sin(la)*delugeR*0.78}
		mlchAddBeam(b.steel, bot, top, delugeR*0.14, delugeR*0.14)
	}

	// Perimeter lightning-protection masts.
	mlchAddPerimeterMasts(cfg, rng, b, apronH, r*0.86, towerTop*1.08)
}

// ---------------------------------------------------------------------------
// Preset 2: silo (Subterranean concrete ICBM missile silo hatch)
// ---------------------------------------------------------------------------

func mlchBuildSilo(cfg mlchNormalizedOpts, rng *mlchRNG, b *mlchBuckets) {
	r := cfg.padRadius
	seg := cfg.segments
	collarH := math.Max(2.2, math.Min(r*0.22, cfg.towerHeight*0.18))
	shaftR := r * 0.34
	collarOuterR := r * 0.68

	// Grounded concrete perimeter apron slab at Y=0.
	apronH := math.Max(0.35, r*0.025)
	mlchAddPrism(b.concrete, 0, 0, 0, apronH, r*1.02, r*0.98, mlchMaxInt(8, seg), 0)

	// Sloped octagonal blast mound / collar rising from apronH to collarH.
	mlchAddHollowRing(b.concrete, apronH, shaftR, collarOuterR, collarH-apronH, mlchMaxInt(8, seg))
	// Sloped outer concrete glacis skirt around the collar.
	glacisSeg := mlchMaxInt(8, seg)
	for i := 0; i < glacisSeg; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(glacisSeg)
		a1 := 2 * math.Pi * float64(i+1) / float64(glacisSeg)
		am := 0.5 * (a0 + a1)
		chord := 2 * collarOuterR * math.Sin(math.Pi/float64(glacisSeg))
		slopeRun := r*0.88 - collarOuterR
		if slopeRun < 0.5 {
			slopeRun = 0.5
		}
		slopeH := collarH - apronH
		rad := mlchVec3{math.Cos(am), 0, math.Sin(am)}
		tan := mlchVec3{-math.Sin(am), 0, math.Cos(am)}
		dir := mlchUnit(mlchVec3{rad.x * slopeRun, -slopeH, rad.z * slopeRun})
		n := mlchUnit(mlchCross(tan, dir))
		if n.y < 0 {
			n = mlchScale(n, -1)
		}
		midR := collarOuterR + slopeRun*0.48
		center := mlchVec3{math.Cos(am) * midR, apronH + slopeH*0.46, math.Sin(am) * midR}
		mlchAddOrientedBox(b.concrete, center, tan, n, dir, chord*0.55, 0.25, math.Hypot(slopeRun, slopeH)*0.52)
	}

	// Recessed cylindrical launch shaft lining, exhaust floor grating, and internal guide rails.
	mlchAddCylinder(b.steel, mlchVec3{0, apronH * 0.5, 0}, mlchVec3{0, apronH + 0.15, 0}, shaftR*0.99, shaftR*0.99, seg, false, true)
	mlchAddHollowRing(b.steel, apronH+0.15, shaftR*0.92, shaftR*0.99, collarH-apronH-0.2, seg)
	// Internal warning rim at shaft mouth.
	mlchAddHollowRing(b.warning, collarH-0.08, shaftR*0.96, shaftR*1.12, 0.22, seg)
	// Vertical steel missile guide rails inside the shaft.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		gx := math.Cos(ang) * shaftR * 0.88
		gz := math.Sin(ang) * shaftR * 0.88
		mlchAddBox(b.steel, gx, apronH+(collarH-apronH)*0.5, gz, shaftR*0.10, collarH-apronH-0.25, shaftR*0.10)
	}

	// Twin steel rails along +X for the sliding armored blast door.
	railY := collarH + 0.12
	railLen := shaftR*2.4 + r*0.58
	railZ := shaftR * 1.16
	mlchAddBox(b.steel, r*0.26, railY, -railZ, railLen, 0.26, 0.34)
	mlchAddBox(b.steel, r*0.26, railY, railZ, railLen, 0.26, 0.34)

	// Heavy sliding armored blast door, slid open along +X by cfg.doorOpen.
	doorW := shaftR * 2.32
	doorL := shaftR * 2.48
	doorH := math.Max(0.75, collarH*0.28)
	doorShift := cfg.doorOpen * (shaftR * 2.15)
	doorY := railY + 0.13 + doorH*0.5
	mlchAddBox(b.steel, doorShift, doorY, 0, doorW, doorH, doorL)
	// Structural armor ribs on top of blast door.
	ribCount := mlchMaxInt(3, cfg.swingArms)
	for i := 0; i < ribCount; i++ {
		t := float64(i)/float64(mlchMaxInt(1, ribCount-1)) - 0.5
		rz := t * doorL * 0.76
		mlchAddBox(b.steel, doorShift, doorY+doorH*0.5+0.12, rz, doorW*0.92, 0.24, doorL*0.07)
	}
	// Hazard warning stripes along blast door leading & trailing edges.
	mlchAddBox(b.warning, doorShift-doorW*0.47, doorY+doorH*0.25, 0, doorW*0.08, doorH*0.58, doorL*0.98)
	mlchAddBox(b.warning, doorShift+doorW*0.47, doorY+doorH*0.25, 0, doorW*0.08, doorH*0.58, doorL*0.98)

	// Perimeter warning bollards & chainlink fence posts around blast collar.
	bollardCount := mlchClampInt(12+cfg.swingArms*2, 12, 32)
	bollardR := r * 0.90
	bollardH := math.Max(1.05, r*0.07)
	for i := 0; i < bollardCount; i++ {
		ang := 2 * math.Pi * float64(i) / float64(bollardCount)
		bx := math.Cos(ang) * bollardR
		bz := math.Sin(ang) * bollardR
		mlchAddCylinder(b.warning, mlchVec3{bx, apronH, bz}, mlchVec3{bx, apronH + bollardH, bz}, 0.13, 0.11, 8, false, true)
		// Top steel rail linking adjacent posts (leaving an access gap at +Z).
		if i != bollardCount/4 {
			angNext := 2 * math.Pi * float64((i+1)%bollardCount) / float64(bollardCount)
			nx := math.Cos(angNext) * bollardR
			nz := math.Sin(angNext) * bollardR
			mlchAddBeam(b.steel, mlchVec3{bx, apronH + bollardH*0.82, bz}, mlchVec3{nx, apronH + bollardH*0.82, nz}, 0.08, 0.08)
		}
	}

	// Communications dome & hardened equipment bunker on -X/-Z quadrant.
	commsAngle := math.Pi*1.18 + rng.Range(-0.18, 0.18)
	commsDist := r * 0.76
	cx := math.Cos(commsAngle) * commsDist
	cz := math.Sin(commsAngle) * commsDist
	bunkerW := math.Max(2.6, r*0.22)
	bunkerH := math.Max(1.6, collarH*0.75)
	mlchAddBox(b.concrete, cx, apronH+bunkerH*0.5, cz, bunkerW, bunkerH, bunkerW)
	domeR := bunkerW * 0.42
	mlchAddHemisphere(b.tank, cx, apronH+bunkerH, cz, domeR, seg, mlchMaxInt(6, seg/3), true)
	// Comms status beacon & vent stack.
	mlchAddCylinder(b.steel, mlchVec3{cx + bunkerW*0.34, apronH + bunkerH, cz}, mlchVec3{cx + bunkerW*0.34, apronH + bunkerH + domeR*1.3, cz}, 0.12, 0.08, 8, false, true)
	mlchAddSphere(b.glow, cx+bunkerW*0.34, apronH+bunkerH+domeR*1.38, cz, 0.22, 0.22, 0.22, 10, 8)
	// Glowing silo status indicators flanking the shaft mouth.
	for _, s := range []float64{-1, 1} {
		mlchAddBox(b.glow, -shaftR*1.15, collarH+0.18, s*shaftR*0.65, 0.35, 0.28, 0.55)
	}

	// Perimeter security floodlight masts.
	mastH := math.Max(collarH+3.5, cfg.towerHeight*0.32)
	mlchAddPerimeterMasts(cfg, rng, b, apronH, r*0.88, mastH)
}

// ---------------------------------------------------------------------------
// Preset 3: seaplatform (Floating offshore ocean rocket launch rig)
// ---------------------------------------------------------------------------

func mlchBuildSeaPlatform(cfg mlchNormalizedOpts, rng *mlchRNG, b *mlchBuckets) {
	r := cfg.padRadius
	th := cfg.towerHeight
	seg := cfg.segments

	// Twin semi-submersible pontoons grounded at Y=0.
	pontoonL := r * 2.05
	pontoonW := r * 0.30
	pontoonH := math.Max(1.8, r*0.14)
	pontoonX := r * 0.62
	for _, sx := range []float64{-1, 1} {
		px := sx * pontoonX
		mlchAddBox(b.steel, px, pontoonH*0.5, 0, pontoonW, pontoonH, pontoonL*0.82)
		// Tapered bow and stern cones.
		coneR := math.Min(pontoonW, pontoonH) * 0.48
		for _, sz := range []float64{-1, 1} {
			z0 := sz * pontoonL * 0.41
			z1 := sz * pontoonL * 0.52
			mlchAddCylinder(b.steel, mlchVec3{px, pontoonH * 0.5, z0}, mlchVec3{px, pontoonH * 0.5, z1}, coneR, coneR*0.25, 8, true, true)
		}
		// Waterline warning stripe along pontoon outer flanks.
		mlchAddBox(b.warning, px+sx*pontoonW*0.51, pontoonH*0.72, 0, 0.12, pontoonH*0.20, pontoonL*0.78)
	}

	// Cross-bracing tubular struts connecting the twin pontoons.
	deckY := math.Max(pontoonH+3.6, math.Min(r*0.46, th*0.28))
	colZ := []float64{-pontoonL * 0.32, 0, pontoonL * 0.32}
	for _, z := range colZ {
		mlchAddCylinder(b.steel, mlchVec3{-pontoonX, pontoonH * 0.6, z}, mlchVec3{pontoonX, pontoonH * 0.6, z}, pontoonH*0.22, pontoonH*0.22, 10, false, false)
	}

	// 6 vertical support columns rising from pontoons to the main launch deck.
	colR := pontoonW * 0.36
	for _, sx := range []float64{-1, 1} {
		px := sx * pontoonX
		for _, z := range colZ {
			mlchAddCylinder(b.concrete, mlchVec3{px, pontoonH * 0.85, z}, mlchVec3{px, deckY, z}, colR*1.08, colR*0.96, seg, false, true)
			// Diagonal steel K-braces.
			mlchAddBeam(b.steel, mlchVec3{px, pontoonH * 1.1, z}, mlchVec3{0, deckY - 0.4, z}, colR*0.26, colR*0.26)
		}
	}

	// Main offshore steel launch deck with central flame aperture.
	deckW := r * 1.72
	deckL := r * 1.84
	deckH := math.Max(0.95, r*0.065)
	holeR := r * 0.24

	// Deck built as 4 framing slabs around the central exhaust aperture.
	sideW := (deckW - holeR*2) * 0.5
	mlchAddBox(b.steel, -(holeR + sideW*0.5), deckY+deckH*0.5, 0, sideW, deckH, deckL)
	mlchAddBox(b.steel, holeR+sideW*0.5, deckY+deckH*0.5, 0, sideW, deckH, deckL)
	endL := (deckL - holeR*2) * 0.5
	mlchAddBox(b.steel, 0, deckY+deckH*0.5, -(holeR + endL*0.5), holeR*2, deckH, endL)
	mlchAddBox(b.steel, 0, deckY+deckH*0.5, holeR+endL*0.5, holeR*2, deckH, endL)

	// Reinforced concrete blast deck inlay around the launch pad center.
	padTop := deckY + deckH
	mlchAddHollowRing(b.concrete, padTop, holeR*0.95, holeR*1.85, 0.35, seg)
	mlchAddHollowRing(b.warning, padTop+0.35, holeR*1.75, holeR*1.92, 0.14, seg)

	// Angled steel flame chute hanging below the central aperture.
	chuteH := (deckY - pontoonH) * 0.72
	mlchAddCylinder(b.steel, mlchVec3{0, deckY, 0}, mlchVec3{0, deckY - chuteH*0.65, 0}, holeR*1.05, holeR*0.88, seg, false, false)
	// Angled deflector scoop at bottom of flame chute.
	scoopCenter := mlchVec3{0, deckY - chuteH*0.75, holeR * 0.35}
	scoopDir := mlchUnit(mlchVec3{0, -0.55, 1.0})
	scoopSide := mlchVec3{1, 0, 0}
	scoopNorm := mlchUnit(mlchCross(scoopDir, scoopSide))
	mlchAddOrientedBox(b.steel, scoopCenter, scoopSide, scoopNorm, scoopDir, holeR*0.95, 0.24, holeR*1.45)

	// Erector / umbilical crane arm pivoted by cfg.doorOpen (0 = vertical, 1 = lowered 65 deg).
	craneBase := mlchVec3{-holeR * 1.85, padTop, 0}
	tilt := cfg.doorOpen * (math.Pi * 0.36)
	boomLen := math.Max(deckY*1.4, th-padTop)
	boomDir := mlchUnit(mlchVec3{-math.Sin(tilt), math.Cos(tilt), 0})
	boomSide := mlchVec3{0, 0, 1}
	boomNorm := mlchUnit(mlchCross(boomSide, boomDir))
	boomW := math.Max(1.2, r*0.10)
	boomEnd := mlchAdd(craneBase, mlchScale(boomDir, boomLen))
	// Twin crane rails + cross-ribs.
	for _, sz := range []float64{-1, 1} {
		off := mlchScale(boomSide, sz*boomW*0.5)
		mlchAddBeam(b.steel, mlchAdd(craneBase, off), mlchAdd(boomEnd, off), boomW*0.18, boomW*0.18)
	}
	ribCount := mlchMaxInt(3, cfg.swingArms+2)
	for i := 1; i <= ribCount; i++ {
		t := float64(i) / float64(ribCount)
		p := mlchAdd(craneBase, mlchScale(boomDir, boomLen*t))
		mlchAddOrientedBox(b.steel, p, boomDir, boomNorm, boomSide, boomW*0.14, boomW*0.16, boomW*0.58)
		if i < ribCount {
			pNext := mlchAdd(craneBase, mlchScale(boomDir, boomLen*float64(i+1)/float64(ribCount)))
			mlchAddBeam(b.steel, mlchAdd(p, mlchScale(boomSide, -boomW*0.5)), mlchAdd(pNext, mlchScale(boomSide, boomW*0.5)), boomW*0.10, boomW*0.10)
		}
	}
	// Strongback clamp cradle at top of crane arm.
	mlchAddOrientedBox(b.warning, mlchAdd(boomEnd, mlchScale(boomNorm, boomW*0.35)), boomDir, boomNorm, boomSide, boomW*0.35, boomW*0.35, boomW*0.82)

	// Deck-mounted white cryo propellant tanks & control house on +X edge.
	tankLen := deckL * 0.36
	tankR := math.Max(0.95, r*0.075)
	tankX := deckW*0.36 + rng.Range(-0.25, 0.25)
	for _, sz := range []float64{-1, 1} {
		tz := sz * deckL * 0.24
		mlchAddCylinder(b.tank, mlchVec3{tankX, padTop + tankR*1.15, tz - tankLen*0.5}, mlchVec3{tankX, padTop + tankR*1.15, tz + tankLen*0.5}, tankR, tankR, seg, true, true)
		mlchAddSphere(b.tank, tankX, padTop+tankR*1.15, tz-tankLen*0.5, tankR, tankR, tankR*0.6, seg, mlchMaxInt(6, seg/3))
		mlchAddSphere(b.tank, tankX, padTop+tankR*1.15, tz+tankLen*0.5, tankR, tankR, tankR*0.6, seg, mlchMaxInt(6, seg/3))
		mlchAddBox(b.steel, tankX, padTop+tankR*0.55, tz-tankLen*0.3, tankR*1.4, tankR*1.1, 0.35)
		mlchAddBox(b.steel, tankX, padTop+tankR*0.55, tz+tankLen*0.3, tankR*1.4, tankR*1.1, 0.35)
	}

	// Compact deck control bridge with glowing viewport strip.
	ctrlW := deckW * 0.22
	ctrlH := math.Max(2.2, r*0.14)
	ctrlZ := -deckL * 0.36
	mlchAddBox(b.steel, -deckW*0.32, padTop+ctrlH*0.5, ctrlZ, ctrlW, ctrlH, ctrlW*0.75)
	mlchAddBox(b.glow, -deckW*0.32, padTop+ctrlH*0.68, ctrlZ+ctrlW*0.38, ctrlW*0.76, ctrlH*0.22, 0.10)

	// Deck perimeter safety handrails.
	railH := 1.1
	mlchAddBox(b.warning, 0, padTop+railH, -deckL*0.49, deckW*0.98, 0.14, 0.14)
	mlchAddBox(b.warning, 0, padTop+railH, deckL*0.49, deckW*0.98, 0.14, 0.14)
	mlchAddBox(b.warning, -deckW*0.49, padTop+railH, 0, 0.14, 0.14, deckL*0.98)
	mlchAddBox(b.warning, deckW*0.49, padTop+railH, 0, 0.14, 0.14, deckL*0.98)

	// Corner floodlight masts on the deck.
	mastTop := math.Max(padTop+6.0, padTop+(th-padTop)*0.55)
	mlchAddPerimeterMasts(cfg, rng, b, padTop, math.Min(deckW, deckL)*0.45, mastTop)
}

// ---------------------------------------------------------------------------
// Preset 4: massdriver (Inclined sci-fi electromagnetic railgun launch ramp)
// ---------------------------------------------------------------------------

func mlchBuildMassDriver(cfg mlchNormalizedOpts, rng *mlchRNG, b *mlchBuckets) {
	r := cfg.padRadius
	th := cfg.towerHeight
	seg := cfg.segments

	// Inclined railgun ramp running along Z from -rampL/2 (low breech) to +rampL/2 (high muzzle).
	rampL := r * 2.4
	yStart := math.Max(1.6, th*0.08)
	yEnd := math.Max(yStart+4.0, th)
	pStart := mlchVec3{0, yStart, -rampL * 0.5}
	pEnd := mlchVec3{0, yEnd, rampL * 0.5}
	trackVec := mlchSub(pEnd, pStart)
	trackLen := mlchLen(trackVec)
	trackDir := mlchUnit(trackVec)
	trackSide := mlchVec3{1, 0, 0}
	trackUp := mlchUnit(mlchCross(trackSide, trackDir))
	if trackUp.y < 0 {
		trackUp = mlchScale(trackUp, -1)
	}
	trackW := math.Max(2.8, r*0.24)

	// Grounded concrete breech foundation & loading apron at -Z.
	apronH := math.Max(0.45, r*0.03)
	mlchAddBox(b.concrete, 0, apronH*0.5, -rampL*0.44, trackW*2.8, apronH, r*0.72)

	// Central steel guideway spine and twin electromagnetic rails.
	midTrack := mlchAdd(pStart, mlchScale(trackDir, trackLen*0.5))
	mlchAddOrientedBox(b.steel, mlchSub(midTrack, mlchScale(trackUp, 0.55)), trackSide, trackUp, trackDir, trackW*0.48, 0.42, trackLen*0.5)
	for _, sx := range []float64{-1, 1} {
		railC := mlchAdd(midTrack, mlchScale(trackSide, sx*trackW*0.42))
		mlchAddOrientedBox(b.steel, railC, trackSide, trackUp, trackDir, trackW*0.12, 0.36, trackLen*0.5)
		// Continuous glowing plasma busbar strip along inner rail face.
		glowC := mlchAdd(midTrack, mlchScale(trackSide, sx*trackW*0.30))
		mlchAddOrientedBox(b.glow, glowC, trackSide, trackUp, trackDir, 0.08, 0.14, trackLen*0.49)
	}

	// Concrete A-frame support pylons spaced along the inclined track.
	pylonCount := mlchClampInt(int(math.Round(rampL/7.5))+1, 4, 10)
	for i := 0; i < pylonCount; i++ {
		t := float64(i) / float64(pylonCount-1)
		pt := mlchAdd(pStart, mlchScale(trackDir, trackLen*t))
		h := pt.y - 0.65
		if h < 0.8 {
			h = 0.8
		}
		spread := trackW*0.65 + h*0.22
		legThick := math.Max(0.55, trackW*0.18)
		// Concrete ground footing pads at Y=0.
		for _, sx := range []float64{-1, 1} {
			foot := mlchVec3{sx * spread, 0, pt.z}
			top := mlchVec3{sx * trackW * 0.42, pt.y - 0.55, pt.z}
			mlchAddBox(b.concrete, foot.x, 0.35, foot.z, legThick*2.1, 0.70, legThick*2.4)
			mlchAddBeam(b.concrete, mlchVec3{foot.x, 0.5, foot.z}, top, legThick, legThick*1.15)
		}
		// Horizontal concrete A-frame crossbeam(s).
		mlchAddBox(b.concrete, 0, pt.y-0.75, pt.z, trackW*1.15, legThick*0.95, legThick*1.15)
		if h > 5.0 {
			midH := h * 0.48
			midSpan := (trackW*0.42 + spread) * 0.96
			mlchAddBox(b.concrete, 0, midH, pt.z, midSpan, legThick*0.75, legThick*0.85)
		}
		// Warning stripe on pylon cap.
		mlchAddBox(b.warning, 0, pt.y-0.30, pt.z, trackW*1.18, 0.18, legThick*1.20)
	}

	// Glowing cyan electromagnetic accelerator coils spaced along the ramp.
	coilCount := cfg.swingArms
	if coilCount < 3 {
		coilCount = 3
	}
	coilR := trackW * 0.68
	for i := 0; i < coilCount; i++ {
		t := 0.10 + 0.82*float64(i)/float64(mlchMaxInt(1, coilCount-1))
		c := mlchAdd(pStart, mlchScale(trackDir, trackLen*t))
		c = mlchAdd(c, mlchScale(trackUp, coilR*0.32))
		// Segmented hexagonal/octagonal coil arch housing + glowing inner ring.
		ringSegs := mlchClampInt(seg/2, 8, 16)
		for s := 0; s < ringSegs; s++ {
			a0 := 2 * math.Pi * float64(s) / float64(ringSegs)
			a1 := 2 * math.Pi * float64(s+1) / float64(ringSegs)
			am := 0.5 * (a0 + a1)
			radDir := mlchAdd(mlchScale(trackSide, math.Cos(am)), mlchScale(trackUp, math.Sin(am)))
			tanDir := mlchAdd(mlchScale(trackSide, -math.Sin(am)), mlchScale(trackUp, math.Cos(am)))
			segLen := 2 * coilR * math.Sin(math.Pi/float64(ringSegs))
			// Outer steel coil casing.
			outerPos := mlchAdd(c, mlchScale(radDir, coilR))
			mlchAddOrientedBox(b.steel, outerPos, tanDir, radDir, trackDir, segLen*0.54, 0.24, 0.52)
			// Inner glowing cyan accelerator coil core.
			innerPos := mlchAdd(c, mlchScale(radDir, coilR*0.84))
			mlchAddOrientedBox(b.glow, innerPos, tanDir, radDir, trackDir, segLen*0.48, 0.14, 0.36)
		}
	}

	// Launch sled / electromagnetic carriage positioned along track by cfg.doorOpen.
	sledT := 0.06 + cfg.doorOpen*0.55
	sledPos := mlchAdd(pStart, mlchScale(trackDir, trackLen*sledT))
	sledPos = mlchAdd(sledPos, mlchScale(trackUp, 0.32))
	mlchAddOrientedBox(b.warning, sledPos, trackSide, trackUp, trackDir, trackW*0.36, 0.28, trackW*0.85)
	mlchAddOrientedBox(b.tank, mlchAdd(sledPos, mlchScale(trackUp, 0.34)), trackSide, trackUp, trackDir, trackW*0.26, 0.24, trackW*0.62)

	// Cryogenic superconducting cooling tanks flanking the breech.
	tankR := math.Max(1.2, r*0.10)
	for _, sx := range []float64{-1, 1} {
		tx := sx * (trackW*1.15 + tankR + rng.Range(-0.2, 0.2))
		tz := -rampL * 0.42
		mlchAddCylinder(b.tank, mlchVec3{tx, apronH + tankR*0.5, tz}, mlchVec3{tx, apronH + tankR*3.2, tz}, tankR, tankR, seg, true, true)
		mlchAddHemisphere(b.tank, tx, apronH+tankR*3.2, tz, tankR, seg, mlchMaxInt(6, seg/3), false)
		mlchAddBox(b.steel, tx, apronH+tankR*0.25, tz, tankR*2.1, tankR*0.5, tankR*2.1)
	}

	// Perimeter warning/sensor masts flanking the breech apron.
	mastH := math.Max(yStart+5.5, th*0.45)
	mlchAddPerimeterMasts(cfg, rng, b, apronH, trackW*1.65, mastH)
}

// ---------------------------------------------------------------------------
// Preset 5: retro (1950s atomic-age circular moon-rocket pad)
// ---------------------------------------------------------------------------

func mlchBuildRetro(cfg mlchNormalizedOpts, rng *mlchRNG, b *mlchBuckets) {
	r := cfg.padRadius
	th := cfg.towerHeight
	seg := cfg.segments

	// Classic stepped circular concrete launch apron grounded at Y=0.
	step1H := math.Max(0.45, r*0.032)
	step2H := math.Max(0.75, r*0.055)
	mlchAddCylinder(b.concrete, mlchVec3{0, 0, 0}, mlchVec3{0, step1H, 0}, r, r*0.97, seg, true, true)
	mlchAddCylinder(b.concrete, mlchVec3{0, step1H, 0}, mlchVec3{0, step1H + step2H, 0}, r*0.62, r*0.58, seg, false, true)
	padY := step1H + step2H

	// Central circular exhaust ring & conical blast diffuser.
	pitR := r * 0.24
	mlchAddHollowRing(b.steel, padY, pitR*0.86, pitR, 0.42, seg)
	mlchAddCylinder(b.steel, mlchVec3{0, padY, 0}, mlchVec3{0, padY + pitR*0.48, 0}, pitR*0.55, pitR*0.08, seg, false, true)
	mlchAddHollowRing(b.warning, padY+0.02, r*0.56, r*0.60, 0.12, seg)

	// Three radial blast-deflector fins spaced 120 degrees apart.
	finBaseAngle := rng.Range(0, math.Pi*2.0/3.0)
	finLen := r * 0.56
	finH := math.Max(1.8, r*0.14)
	for i := 0; i < 3; i++ {
		ang := finBaseAngle + float64(i)*2.0*math.Pi/3.0
		rad := mlchVec3{math.Cos(ang), 0, math.Sin(ang)}
		tan := mlchVec3{-math.Sin(ang), 0, math.Cos(ang)}
		up := mlchVec3{0, 1, 0}
		// Swept trapezoidal concrete fin body.
		c := mlchAdd(mlchVec3{0, padY + finH*0.38, 0}, mlchScale(rad, pitR*0.85+finLen*0.45))
		slopeDir := mlchUnit(mlchVec3{rad.x * finLen, -finH * 0.55, rad.z * finLen})
		finNorm := mlchUnit(mlchCross(tan, slopeDir))
		if finNorm.y < 0 {
			finNorm = mlchScale(finNorm, -1)
		}
		mlchAddOrientedBox(b.concrete, c, tan, finNorm, slopeDir, r*0.032, finH*0.36, finLen*0.52)
		// Retro steel fin crest + warning tip.
		crest := mlchAdd(c, mlchScale(up, finH*0.38))
		mlchAddOrientedBox(b.steel, crest, tan, finNorm, slopeDir, r*0.022, finH*0.10, finLen*0.48)
		tip := mlchAdd(mlchVec3{0, padY + finH*0.22, 0}, mlchScale(rad, pitR*0.85+finLen*0.92))
		mlchAddOrientedBox(b.warning, tip, tan, up, rad, r*0.038, finH*0.24, r*0.06)
	}

	// Curved atomic-age gantry crane sweeping up and over the pad from -X.
	gantryH := math.Max(padY+8.0, th)
	gantryBaseX := -r * 0.68
	curveSteps := 10
	prev := mlchVec3{gantryBaseX, step1H, 0}
	gantryW := math.Max(1.6, r*0.12)
	mlchAddBox(b.concrete, gantryBaseX, step1H+1.2, 0, gantryW*1.6, 2.4, gantryW*1.6)

	var archPts []mlchVec3
	archPts = append(archPts, prev)
	for i := 1; i <= curveSteps; i++ {
		t := float64(i) / float64(curveSteps)
		// Smooth parabolic retro sweep inward toward the rocket nose at top.
		x := gantryBaseX * math.Pow(1.0-t*0.72, 1.35)
		y := step1H + (gantryH-step1H)*math.Sin(t*math.Pi*0.5)
		cur := mlchVec3{x, y, 0}
		archPts = append(archPts, cur)
		// Twin curved steel spine chords + cross-bracing.
		for _, sz := range []float64{-1, 1} {
			off := mlchVec3{0, 0, sz * gantryW * 0.48}
			mlchAddBeam(b.steel, mlchAdd(prev, off), mlchAdd(cur, off), gantryW*0.16, gantryW*0.16)
		}
		mlchAddBeam(b.steel, mlchAdd(prev, mlchVec3{0, 0, -gantryW * 0.48}), mlchAdd(cur, mlchVec3{0, 0, gantryW * 0.48}), gantryW*0.10, gantryW*0.10)
		mlchAddBeam(b.steel, mlchAdd(cur, mlchVec3{0, 0, -gantryW * 0.48}), mlchAdd(cur, mlchVec3{0, 0, gantryW * 0.48}), gantryW*0.12, gantryW*0.12)
		prev = cur
	}
	// Rounded retro winch pod & beacon at gantry apex.
	apex := archPts[len(archPts)-1]
	mlchAddSphere(b.tank, apex.x, apex.y, apex.z, gantryW*0.65, gantryW*0.48, gantryW*0.65, seg, mlchMaxInt(6, seg/3))
	mlchAddSphere(b.glow, apex.x, apex.y+gantryW*0.56, apex.z, gantryW*0.20, gantryW*0.20, gantryW*0.20, 10, 8)

	// Retractable retro service platforms along the curved gantry.
	retract := 1.0 - cfg.doorOpen*0.65
	for i := 0; i < cfg.swingArms; i++ {
		idx := mlchClampInt(2+(i*(curveSteps-3))/mlchMaxInt(1, cfg.swingArms), 1, len(archPts)-2)
		p := archPts[idx]
		reach := math.Max(1.2, math.Abs(p.x)*0.72*retract)
		mlchAddBox(b.steel, p.x+reach*0.5, p.y, 0, reach, 0.28, gantryW*0.95)
		mlchAddBox(b.warning, p.x+reach, p.y+0.22, 0, 0.22, 0.42, gantryW*0.98)
	}

	// 1950s atomic-age concrete control blockhouse on +X side.
	bhX := r * 0.72
	bhZ := r * 0.24
	bhW := math.Max(3.4, r*0.24)
	bhH := math.Max(2.2, r*0.14)
	mlchAddBox(b.concrete, bhX, step1H+bhH*0.5, bhZ, bhW, bhH, bhW*1.35)
	// Sloped overhanging concrete roof cap.
	mlchAddBox(b.concrete, bhX-bhW*0.08, step1H+bhH+0.22, bhZ, bhW*1.16, 0.44, bhW*1.45)
	// Glowing observation slit window facing the launch pad.
	mlchAddBox(b.glow, bhX-bhW*0.51, step1H+bhH*0.65, bhZ, 0.12, bhH*0.22, bhW*0.95)
	// Rooftop white telemetry dome.
	mlchAddHemisphere(b.tank, bhX, step1H+bhH+0.44, bhZ, bhW*0.32, seg, mlchMaxInt(6, seg/3), true)

	// Vintage white bullet-shaped fuel storage tank on tripod legs.
	ftX := r * 0.56
	ftZ := -r * 0.56
	ftR := math.Max(1.1, r*0.085)
	ftH := ftR * 2.8
	mlchAddCylinder(b.tank, mlchVec3{ftX, step1H + ftR*0.9, ftZ}, mlchVec3{ftX, step1H + ftR*0.9 + ftH, ftZ}, ftR, ftR, seg, true, true)
	mlchAddHemisphere(b.tank, ftX, step1H+ftR*0.9+ftH, ftZ, ftR, seg, mlchMaxInt(6, seg/3), false)
	for l := 0; l < 3; l++ {
		la := float64(l) * 2.0 * math.Pi / 3.0
		mlchAddBeam(b.steel, mlchVec3{ftX + math.Cos(la)*ftR*1.2, step1H, ftZ + math.Sin(la)*ftR*1.2}, mlchVec3{ftX + math.Cos(la)*ftR*0.75, step1H + ftR*1.1, ftZ + math.Sin(la)*ftR*0.75}, ftR*0.16, ftR*0.16)
	}

	// Perimeter retro floodlight masts.
	mlchAddPerimeterMasts(cfg, rng, b, step1H, r*0.86, math.Max(padY+6.0, gantryH*0.48))
}

// mlchAddPerimeterMasts places cfg.masts lightning/floodlight masts around a radius.
func mlchAddPerimeterMasts(cfg mlchNormalizedOpts, rng *mlchRNG, b *mlchBuckets, baseY, radius, topY float64) {
	if cfg.masts <= 0 {
		return
	}
	mastH := topY - baseY
	if mastH < 2.0 {
		mastH = 2.0
	}
	baseR := math.Max(0.18, mastH*0.014)
	topR := math.Max(0.07, baseR*0.38)
	phase := math.Pi*0.25 + rng.Range(-0.08, 0.08)

	for i := 0; i < cfg.masts; i++ {
		ang := phase + 2.0*math.Pi*float64(i)/float64(cfg.masts)
		mx := math.Cos(ang) * radius
		mz := math.Sin(ang) * radius

		// Concrete footing block.
		mlchAddBox(b.concrete, mx, baseY+0.35, mz, baseR*4.2, 0.70, baseR*4.2)
		// Tapered steel mast shaft.
		mlchAddCylinder(b.steel, mlchVec3{mx, baseY + 0.65, mz}, mlchVec3{mx, baseY + mastH, mz}, baseR, topR, 8, false, true)
		// Aviation warning band near 70% height.
		mlchAddCylinder(b.warning, mlchVec3{mx, baseY + mastH*0.66, mz}, mlchVec3{mx, baseY + mastH*0.74, mz}, baseR*0.72, baseR*0.66, 8, false, false)

		// Floodlight cross-arm & glowing lamp bank facing inward toward pad center.
		inward := mlchUnit(mlchVec3{-mx, 0, -mz})
		side := mlchVec3{-inward.z, 0, inward.x}
		up := mlchVec3{0, 1, 0}
		lampY := baseY + mastH*0.86
		armPos := mlchAdd(mlchVec3{mx, lampY, mz}, mlchScale(inward, baseR*1.4))
		mlchAddOrientedBox(b.steel, armPos, side, up, inward, baseR*3.2, baseR*0.65, baseR*0.75)
		mlchAddOrientedBox(b.glow, mlchAdd(armPos, mlchScale(inward, baseR*0.80)), side, up, inward, baseR*2.8, baseR*0.52, baseR*0.22)

		// Top aviation beacon sphere.
		mlchAddSphere(b.glow, mx, baseY+mastH+topR*1.8, mz, topR*2.2, topR*2.2, topR*2.2, 8, 6)
	}
}

// ---------------------------------------------------------------------------
// Low-level geometry primitives (all outward normals, clean UVs, indexed)
// ---------------------------------------------------------------------------

type mlchSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mlchSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mlchNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mlchSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mlchSubmesh) AddFlatQuad(a, b, c, d mlchVec3, uScale, vScale float64) {
	nx, ny, nz := mlchTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, uScale, 0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, uScale, vScale)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, vScale)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mlchVec3 struct {
	x, y, z float64
}

func mlchAdd(a, b mlchVec3) mlchVec3 { return mlchVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mlchSub(a, b mlchVec3) mlchVec3 { return mlchVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mlchScale(a mlchVec3, s float64) mlchVec3 { return mlchVec3{a.x * s, a.y * s, a.z * s} }

func mlchLen(a mlchVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mlchCross(a, b mlchVec3) mlchVec3 {
	return mlchVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mlchUnit(a mlchVec3) mlchVec3 {
	nx, ny, nz := mlchNormalize3(a.x, a.y, a.z)
	return mlchVec3{nx, ny, nz}
}

func mlchOrthoBasis(axis mlchVec3) (mlchVec3, mlchVec3, mlchVec3) {
	w := mlchUnit(axis)
	ref := mlchVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mlchVec3{1, 0, 0}
	}
	u := mlchUnit(mlchCross(ref, w))
	v := mlchUnit(mlchCross(w, u))
	return u, v, w
}

func mlchAddBox(m *mlchSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mlchAddOrientedBox(m, mlchVec3{cx, cy, cz}, mlchVec3{1, 0, 0}, mlchVec3{0, 1, 0}, mlchVec3{0, 0, 1}, sx*0.5, sy*0.5, sz*0.5)
}

func mlchAddOrientedBox(m *mlchSubmesh, center, ax, ay, az mlchVec3, hx, hy, hz float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	ux := mlchUnit(ax)
	uy := mlchUnit(ay)
	uz := mlchUnit(az)
	// Ensure right-handed basis so face winding produces outward normals.
	if ux.x*(uy.y*uz.z-uy.z*uz.y)+ux.y*(uy.z*uz.x-uy.x*uz.z)+ux.z*(uy.x*uz.y-uy.y*uz.x) < 0 {
		uz = mlchScale(uz, -1)
	}

	dx := mlchScale(ux, hx)
	dy := mlchScale(uy, hy)
	dz := mlchScale(uz, hz)

	pt := func(sx, sy, sz float64) mlchVec3 {
		return mlchAdd(center, mlchAdd(mlchScale(dx, sx), mlchAdd(mlchScale(dy, sy), mlchScale(dz, sz))))
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	wx, wy, wz := hx*2, hy*2, hz*2
	// +Z, -Z, +X, -X, +Y, -Y faces (CCW outward).
	m.AddFlatQuad(p001, p101, p111, p011, wx, wy)
	m.AddFlatQuad(p100, p000, p010, p110, wx, wy)
	m.AddFlatQuad(p101, p100, p110, p111, wz, wy)
	m.AddFlatQuad(p000, p001, p011, p010, wz, wy)
	m.AddFlatQuad(p011, p111, p110, p010, wx, wz)
	m.AddFlatQuad(p000, p100, p101, p001, wx, wz)
}

func mlchAddBeam(m *mlchSubmesh, a, b mlchVec3, width, thickness float64) {
	delta := mlchSub(b, a)
	length := mlchLen(delta)
	if length <= 1e-5 {
		return
	}
	u, v, w := mlchOrthoBasis(delta)
	mid := mlchAdd(a, mlchScale(delta, 0.5))
	mlchAddOrientedBox(m, mid, u, v, w, width*0.5, thickness*0.5, length*0.5)
}

func mlchAddCylinder(m *mlchSubmesh, a, b mlchVec3, r0, r1 float64, segments int, capA, capB bool) {
	delta := mlchSub(b, a)
	length := mlchLen(delta)
	if length <= 1e-6 || segments < 3 {
		return
	}
	u, v, w := mlchOrthoBasis(delta)
	dr := r0 - r1
	slopeLen := math.Hypot(length, dr)
	nr := length / slopeLen
	nw := dr / slopeLen

	baseIdx := uint32(len(m.positions))
	for i := 0; i <= segments; i++ {
		uCoord := float64(i) / float64(segments)
		ang := 2.0 * math.Pi * uCoord
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mlchAdd(mlchScale(u, ca), mlchScale(v, sa))
		norm := mlchAdd(mlchScale(rad, nr), mlchScale(w, nw))

		p0 := mlchAdd(a, mlchScale(rad, r0))
		p1 := mlchAdd(b, mlchScale(rad, r1))
		m.AddVertex(p0.x, p0.y, p0.z, norm.x, norm.y, norm.z, uCoord, 0)
		m.AddVertex(p1.x, p1.y, p1.z, norm.x, norm.y, norm.z, uCoord, length)
	}
	for i := 0; i < segments; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.AddTri(i0, i2, i3)
		m.AddTri(i0, i3, i1)
	}

	if capA && r0 > 1e-6 {
		nwA := mlchScale(w, -1)
		cIdx := m.AddVertex(a.x, a.y, a.z, nwA.x, nwA.y, nwA.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segments; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segments)
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mlchAdd(a, mlchAdd(mlchScale(u, ca*r0), mlchScale(v, sa*r0)))
			m.AddVertex(p.x, p.y, p.z, nwA.x, nwA.y, nwA.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segments; i++ {
			next := (i + 1) % segments
			m.AddTri(cIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
	if capB && r1 > 1e-6 {
		cIdx := m.AddVertex(b.x, b.y, b.z, w.x, w.y, w.z, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for i := 0; i < segments; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segments)
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := mlchAdd(b, mlchAdd(mlchScale(u, ca*r1), mlchScale(v, sa*r1)))
			m.AddVertex(p.x, p.y, p.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segments; i++ {
			next := (i + 1) % segments
			m.AddTri(cIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func mlchAddPrism(m *mlchSubmesh, cx, cz, y0, y1, rBottom, rTop float64, sides int, yaw float64) {
	if sides < 3 || y1 <= y0 {
		return
	}
	for i := 0; i < sides; i++ {
		a0 := yaw + 2.0*math.Pi*float64(i)/float64(sides)
		a1 := yaw + 2.0*math.Pi*float64(i+1)/float64(sides)
		p00 := mlchVec3{cx + math.Cos(a0)*rBottom, y0, cz + math.Sin(a0)*rBottom}
		p10 := mlchVec3{cx + math.Cos(a1)*rBottom, y0, cz + math.Sin(a1)*rBottom}
		p11 := mlchVec3{cx + math.Cos(a1)*rTop, y1, cz + math.Sin(a1)*rTop}
		p01 := mlchVec3{cx + math.Cos(a0)*rTop, y1, cz + math.Sin(a0)*rTop}
		m.AddFlatQuad(p00, p01, p11, p10, 1.0, y1-y0)
	}
	// Top and bottom caps.
	cTop := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	topStart := uint32(len(m.positions))
	for i := 0; i < sides; i++ {
		a := yaw + 2.0*math.Pi*float64(i)/float64(sides)
		m.AddVertex(cx+math.Cos(a)*rTop, y1, cz+math.Sin(a)*rTop, 0, 1, 0, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		m.AddTri(cTop, topStart+uint32(next), topStart+uint32(i))
	}

	cBot := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	botStart := uint32(len(m.positions))
	for i := 0; i < sides; i++ {
		a := yaw + 2.0*math.Pi*float64(i)/float64(sides)
		m.AddVertex(cx+math.Cos(a)*rBottom, y0, cz+math.Sin(a)*rBottom, 0, -1, 0, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		m.AddTri(cBot, botStart+uint32(i), botStart+uint32(next))
	}
}

func mlchAddHollowRing(m *mlchSubmesh, y0, rInner, rOuter, height float64, segments int) {
	if segments < 3 || height <= 1e-6 || rOuter <= rInner+1e-6 {
		return
	}
	y1 := y0 + height

	// Outer wall (outward normals).
	outerBase := uint32(len(m.positions))
	for i := 0; i <= segments; i++ {
		u := float64(i) / float64(segments)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.AddVertex(ca*rOuter, y0, sa*rOuter, ca, 0, sa, u, 0)
		m.AddVertex(ca*rOuter, y1, sa*rOuter, ca, 0, sa, u, height)
	}
	for i := 0; i < segments; i++ {
		i0 := outerBase + uint32(i*2)
		m.AddTri(i0, i0+1, i0+3)
		m.AddTri(i0, i0+3, i0+2)
	}

	// Inner wall (inward normals).
	innerBase := uint32(len(m.positions))
	for i := 0; i <= segments; i++ {
		u := float64(i) / float64(segments)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.AddVertex(ca*rInner, y0, sa*rInner, -ca, 0, -sa, u, 0)
		m.AddVertex(ca*rInner, y1, sa*rInner, -ca, 0, -sa, u, height)
	}
	for i := 0; i < segments; i++ {
		i0 := innerBase + uint32(i*2)
		m.AddTri(i0, i0+2, i0+3)
		m.AddTri(i0, i0+3, i0+1)
	}

	// Top annulus (+Y normal) and bottom annulus (-Y normal).
	topBase := uint32(len(m.positions))
	for i := 0; i <= segments; i++ {
		u := float64(i) / float64(segments)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.AddVertex(ca*rInner, y1, sa*rInner, 0, 1, 0, u, 0)
		m.AddVertex(ca*rOuter, y1, sa*rOuter, 0, 1, 0, u, 1)
	}
	for i := 0; i < segments; i++ {
		i0 := topBase + uint32(i*2)
		m.AddTri(i0, i0+2, i0+3)
		m.AddTri(i0, i0+3, i0+1)
	}

	botBase := uint32(len(m.positions))
	for i := 0; i <= segments; i++ {
		u := float64(i) / float64(segments)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		m.AddVertex(ca*rInner, y0, sa*rInner, 0, -1, 0, u, 0)
		m.AddVertex(ca*rOuter, y0, sa*rOuter, 0, -1, 0, u, 1)
	}
	for i := 0; i < segments; i++ {
		i0 := botBase + uint32(i*2)
		m.AddTri(i0, i0+1, i0+3)
		m.AddTri(i0, i0+3, i0+2)
	}
}

func mlchAddSphere(m *mlchSubmesh, cx, cy, cz, rx, ry, rz float64, segU, segV int) {
	if segU < 6 {
		segU = 6
	}
	if segV < 4 {
		segV = 4
	}
	baseIdx := uint32(len(m.positions))
	stride := segU + 1
	for iv := 0; iv <= segV; iv++ {
		vFrac := float64(iv) / float64(segV)
		phi := math.Pi * vFrac
		sp, cp := math.Sin(phi), math.Cos(phi)
		for iu := 0; iu <= segU; iu++ {
			uFrac := float64(iu) / float64(segU)
			theta := 2.0 * math.Pi * uFrac
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px := cx + rx*nx
			py := cy + ry*ny
			pz := cz + rz*nz
			m.AddVertex(px, py, pz, nx/rx, ny/ry, nz/rz, uFrac, vFrac)
		}
	}
	for iv := 0; iv < segV; iv++ {
		for iu := 0; iu < segU; iu++ {
			i0 := baseIdx + uint32(iv*stride+iu)
			i1 := i0 + 1
			i2 := i0 + uint32(stride)
			i3 := i2 + 1
			if iv > 0 {
				m.AddTri(i0, i1, i2)
			}
			if iv < segV-1 {
				m.AddTri(i1, i3, i2)
			}
		}
	}
}

func mlchAddHemisphere(m *mlchSubmesh, cx, cy, cz, r float64, segU, segV int, capBottom bool) {
	if segU < 6 {
		segU = 6
	}
	if segV < 3 {
		segV = 3
	}
	baseIdx := uint32(len(m.positions))
	stride := segU + 1
	for iv := 0; iv <= segV; iv++ {
		vFrac := float64(iv) / float64(segV)
		phi := (math.Pi * 0.5) * vFrac
		sp, cp := math.Sin(phi), math.Cos(phi)
		for iu := 0; iu <= segU; iu++ {
			uFrac := float64(iu) / float64(segU)
			theta := 2.0 * math.Pi * uFrac
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			m.AddVertex(cx+r*nx, cy+r*ny, cz+r*nz, nx, ny, nz, uFrac, vFrac)
		}
	}
	for iv := 0; iv < segV; iv++ {
		for iu := 0; iu < segU; iu++ {
			i0 := baseIdx + uint32(iv*stride+iu)
			i1 := i0 + 1
			i2 := i0 + uint32(stride)
			i3 := i2 + 1
			if iv > 0 {
				m.AddTri(i0, i1, i2)
			}
			m.AddTri(i1, i3, i2)
		}
	}
	if capBottom {
		cIdx := m.AddVertex(cx, cy, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(m.positions))
		for iu := 0; iu < segU; iu++ {
			theta := 2.0 * math.Pi * float64(iu) / float64(segU)
			m.AddVertex(cx+r*math.Cos(theta), cy, cz+r*math.Sin(theta), 0, -1, 0, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
		}
		for iu := 0; iu < segU; iu++ {
			next := (iu + 1) % segU
			m.AddTri(cIdx, ringStart+uint32(iu), ringStart+uint32(next))
		}
	}
}

func mlchAddLatticeTower(m *mlchSubmesh, cx, cz, y0, y1, wBottom, wTop float64, bays int, legRadius float64) {
	if bays < 1 || y1 <= y0 {
		return
	}
	corner := func(t float64, idx int) mlchVec3 {
		w := (wBottom + (wTop-wBottom)*t) * 0.5
		sx := 1.0
		sz := 1.0
		switch idx {
		case 0:
			sx, sz = -1, -1
		case 1:
			sx, sz = 1, -1
		case 2:
			sx, sz = 1, 1
		case 3:
			sx, sz = -1, 1
		}
		return mlchVec3{cx + sx*w, y0 + (y1-y0)*t, cz + sz*w}
	}

	legW := legRadius * 2.0
	braceW := legRadius * 1.15

	// 4 continuous main corner legs.
	for c := 0; c < 4; c++ {
		mlchAddBeam(m, corner(0, c), corner(1, c), legW, legW)
	}

	// Horizontal girts & diagonal X-bracing per bay on all 4 faces.
	for b := 0; b < bays; b++ {
		t0 := float64(b) / float64(bays)
		t1 := float64(b+1) / float64(bays)
		for f := 0; f < 4; f++ {
			fn := (f + 1) % 4
			p00 := corner(t0, f)
			p10 := corner(t0, fn)
			p01 := corner(t1, f)
			p11 := corner(t1, fn)
			mlchAddBeam(m, p01, p11, braceW, braceW)
			mlchAddBeam(m, p00, p11, braceW*0.85, braceW*0.85)
			mlchAddBeam(m, p10, p01, braceW*0.85, braceW*0.85)
		}
	}
}

// ---------------------------------------------------------------------------
// Math, color, RNG, and atomic I/O helpers
// ---------------------------------------------------------------------------

type mlchRNG struct {
	state uint64
}

func mlchNewRNG(seed int64) *mlchRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mlchRNG{state: s}
}

func (r *mlchRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mlchRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *mlchRNG) Range(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func mlchIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mlchClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mlchMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mlchNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 || !mlchIsFinite(l) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mlchTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	return mlchNormalize3(nx, ny, nz)
}

func mlchCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mlchParseHexRGBLinear(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("want #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := mlchSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mlchSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mlchSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func mlchSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mlchWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshlaunchsite-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
