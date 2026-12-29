package authormeshsplit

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
	msptDefaultPreset       = "terminal"
	msptDefaultRadius       = 12.0
	msptDefaultPadHeight    = 1.2
	msptDefaultTowerHeight  = 14.0
	msptDefaultBlastShields = true
	msptDefaultBeacons      = true
	msptDefaultSegments     = 24
	msptDefaultSeed         = int64(1)

	msptMinSegments = 8
	msptMaxSegments = 64
)

// MeshSpaceportOptions configures BuildMeshSpaceport and WriteMeshSpaceportGLB.
type MeshSpaceportOptions struct {
	Preset        string
	Radius        float64
	PadHeight     float64
	TowerHeight   float64
	BlastShields  bool
	Beacons       bool
	Segments      int
	Seed          int64
	ConcreteColor string
	HullColor     string
	TrimColor     string
	GlowColor     string
}

// DefaultMeshSpaceportOptions returns the default procedural spaceport landmark generator options.
func DefaultMeshSpaceportOptions() MeshSpaceportOptions {
	return MeshSpaceportOptions{
		Preset:       msptDefaultPreset,
		Radius:       msptDefaultRadius,
		PadHeight:    msptDefaultPadHeight,
		TowerHeight:  msptDefaultTowerHeight,
		BlastShields: msptDefaultBlastShields,
		Beacons:      msptDefaultBeacons,
		Segments:     msptDefaultSegments,
		Seed:         msptDefaultSeed,
	}
}

// MeshSpaceportReport summarizes a BuildMeshSpaceport or WriteMeshSpaceportGLB run.
type MeshSpaceportReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Radius       float64    `json:"radius"`
	PadHeight    float64    `json:"padHeight"`
	TowerHeight  float64    `json:"towerHeight"`
	BlastShields bool       `json:"blastShields"`
	Beacons      bool       `json:"beacons"`
	Segments     int        `json:"segments"`
	Seed         int64      `json:"seed"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	Materials    int        `json:"materials"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type msptPalette struct {
	concreteHex   string
	hullHex       string
	trimHex       string
	glowHex       string
	glassHex      string
	concreteRough float32
	concreteMetal float32
	hullRough     float32
	hullMetal     float32
	trimRough     float32
	trimMetal     float32
	glassRough    float32
	glassMetal    float32
	emissiveScale float32
}

func msptPresetPalette(preset string) msptPalette {
	switch preset {
	case "frontier":
		return msptPalette{
			concreteHex:   "#b8936a",
			hullHex:       "#caa982",
			trimHex:       "#4c3f34",
			glowHex:       "#ffaa3b",
			glassHex:      "#354852",
			concreteRough: 0.88,
			concreteMetal: 0.04,
			hullRough:     0.78,
			hullMetal:     0.10,
			trimRough:     0.58,
			trimMetal:     0.64,
			glassRough:    0.22,
			glassMetal:    0.32,
			emissiveScale: 1.7,
		}
	case "military":
		return msptPalette{
			concreteHex:   "#5b6059",
			hullHex:       "#4a5347",
			trimHex:       "#25292e",
			glowHex:       "#ff4e2a",
			glassHex:      "#1e333a",
			concreteRough: 0.84,
			concreteMetal: 0.12,
			hullRough:     0.52,
			hullMetal:     0.42,
			trimRough:     0.42,
			trimMetal:     0.78,
			glassRough:    0.16,
			glassMetal:    0.42,
			emissiveScale: 1.8,
		}
	case "orbital":
		return msptPalette{
			concreteHex:   "#6b7482",
			hullHex:       "#d4dce6",
			trimHex:       "#222936",
			glowHex:       "#38e8ff",
			glassHex:      "#1b3e5e",
			concreteRough: 0.42,
			concreteMetal: 0.65,
			hullRough:     0.34,
			hullMetal:     0.56,
			trimRough:     0.38,
			trimMetal:     0.82,
			glassRough:    0.12,
			glassMetal:    0.58,
			emissiveScale: 2.0,
		}
	case "lunar":
		return msptPalette{
			concreteHex:   "#878a90",
			hullHex:       "#dde2e8",
			trimHex:       "#3b414a",
			glowHex:       "#ffb72b",
			glassHex:      "#263c50",
			concreteRough: 0.90,
			concreteMetal: 0.06,
			hullRough:     0.40,
			hullMetal:     0.44,
			trimRough:     0.46,
			trimMetal:     0.74,
			glassRough:    0.15,
			glassMetal:    0.44,
			emissiveScale: 1.8,
		}
	default: // terminal
		return msptPalette{
			concreteHex:   "#6d747e",
			hullHex:       "#e3e9f2",
			trimHex:       "#2c3440",
			glowHex:       "#22d8ff",
			glassHex:      "#234964",
			concreteRough: 0.78,
			concreteMetal: 0.16,
			hullRough:     0.32,
			hullMetal:     0.48,
			trimRough:     0.40,
			trimMetal:     0.80,
			glassRough:    0.12,
			glassMetal:    0.48,
			emissiveScale: 1.9,
		}
	}
}

type msptNormalizedOpts struct {
	preset        string
	radius        float64
	padHeight     float64
	towerHeight   float64
	blastShields  bool
	beacons       bool
	segments      int
	seed          int64
	concreteColor [3]float64
	hullColor     [3]float64
	trimColor     [3]float64
	glowColor     [3]float64
	glassColor    [3]float64
	palette       msptPalette
}

func msptNormalizeOptions(opts MeshSpaceportOptions) (msptNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msptDefaultPreset
	}
	switch preset {
	case "terminal", "frontier", "military", "orbital", "lunar":
	default:
		return msptNormalizedOpts{}, fmt.Errorf("gen mesh spaceport: unsupported preset %q (want terminal, frontier, military, orbital, or lunar)", opts.Preset)
	}

	if !msptIsFinite(opts.Radius) || opts.Radius <= 0 {
		return msptNormalizedOpts{}, fmt.Errorf("gen mesh spaceport: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !msptIsFinite(opts.PadHeight) || opts.PadHeight <= 0 {
		return msptNormalizedOpts{}, fmt.Errorf("gen mesh spaceport: pad-height must be finite and > 0, got %v", opts.PadHeight)
	}
	if !msptIsFinite(opts.TowerHeight) || opts.TowerHeight <= 0 {
		return msptNormalizedOpts{}, fmt.Errorf("gen mesh spaceport: tower-height must be finite and > 0, got %v", opts.TowerHeight)
	}
	if opts.Segments < msptMinSegments || opts.Segments > msptMaxSegments {
		return msptNormalizedOpts{}, fmt.Errorf("gen mesh spaceport: segments must be in [%d, %d], got %d", msptMinSegments, msptMaxSegments, opts.Segments)
	}

	pal := msptPresetPalette(preset)

	rawConcrete := strings.TrimSpace(opts.ConcreteColor)
	if rawConcrete == "" {
		rawConcrete = pal.concreteHex
	}
	concreteColor, err := msptParseHexRGBLinear(rawConcrete)
	if err != nil {
		return msptNormalizedOpts{}, diag.Usagef("-concrete-color: %v", err)
	}

	rawHull := strings.TrimSpace(opts.HullColor)
	if rawHull == "" {
		rawHull = pal.hullHex
	}
	hullColor, err := msptParseHexRGBLinear(rawHull)
	if err != nil {
		return msptNormalizedOpts{}, diag.Usagef("-hull-color: %v", err)
	}

	rawTrim := strings.TrimSpace(opts.TrimColor)
	if rawTrim == "" {
		rawTrim = pal.trimHex
	}
	trimColor, err := msptParseHexRGBLinear(rawTrim)
	if err != nil {
		return msptNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	rawGlow := strings.TrimSpace(opts.GlowColor)
	if rawGlow == "" {
		rawGlow = pal.glowHex
	}
	glowColor, err := msptParseHexRGBLinear(rawGlow)
	if err != nil {
		return msptNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	glassColor, err := msptParseHexRGBLinear(pal.glassHex)
	if err != nil {
		return msptNormalizedOpts{}, fmt.Errorf("gen mesh spaceport: glass-color: %w", err)
	}

	return msptNormalizedOpts{
		preset:        preset,
		radius:        opts.Radius,
		padHeight:     opts.PadHeight,
		towerHeight:   opts.TowerHeight,
		blastShields:  opts.BlastShields,
		beacons:       opts.Beacons,
		segments:      opts.Segments,
		seed:          opts.Seed,
		concreteColor: concreteColor,
		hullColor:     hullColor,
		trimColor:     trimColor,
		glowColor:     glowColor,
		glassColor:    glassColor,
		palette:       pal,
	}, nil
}

type msptBuckets struct {
	concrete *msptSubmesh
	hull     *msptSubmesh
	trim     *msptSubmesh
	glass    *msptSubmesh
	glow     *msptSubmesh
}

func msptNewBuckets() *msptBuckets {
	return &msptBuckets{
		concrete: &msptSubmesh{},
		hull:     &msptSubmesh{},
		trim:     &msptSubmesh{},
		glass:    &msptSubmesh{},
		glow:     &msptSubmesh{},
	}
}

// BuildMeshSpaceport constructs a deterministic procedural sci-fi spaceport landmark model.
func BuildMeshSpaceport(opts MeshSpaceportOptions) (*scenemodel.Built, MeshSpaceportReport, error) {
	cfg, err := msptNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSpaceportReport{}, err
	}

	b := msptNewBuckets()
	rng := msptNewRNG(cfg.seed)

	switch cfg.preset {
	case "terminal":
		msptBuildTerminal(cfg, rng, b)
	case "frontier":
		msptBuildFrontier(cfg, rng, b)
	case "military":
		msptBuildMilitary(cfg, rng, b)
	case "orbital":
		msptBuildOrbital(cfg, rng, b)
	case "lunar":
		msptBuildLunar(cfg, rng, b)
	}

	msptGroundBuckets(b)

	pal := cfg.palette
	specs := []struct {
		mesh *msptSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: b.concrete,
			mat: scenemodel.Material{
				Name: "spaceport_concrete",
				BaseColor: math3d.Vec4{
					X: float32(cfg.concreteColor[0]),
					Y: float32(cfg.concreteColor[1]),
					Z: float32(cfg.concreteColor[2]),
					W: 1.0,
				},
				Roughness: pal.concreteRough,
				Metallic:  pal.concreteMetal,
			},
		},
		{
			mesh: b.hull,
			mat: scenemodel.Material{
				Name: "spaceport_hull",
				BaseColor: math3d.Vec4{
					X: float32(cfg.hullColor[0]),
					Y: float32(cfg.hullColor[1]),
					Z: float32(cfg.hullColor[2]),
					W: 1.0,
				},
				Roughness: pal.hullRough,
				Metallic:  pal.hullMetal,
			},
		},
		{
			mesh: b.trim,
			mat: scenemodel.Material{
				Name:        "spaceport_trim",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			mesh: b.glass,
			mat: scenemodel.Material{
				Name: "spaceport_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 1.0,
				},
				Roughness: pal.glassRough,
				Metallic:  pal.glassMetal,
			},
		},
		{
			mesh: b.glow,
			mat: scenemodel.Material{
				Name: "spaceport_glow",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glowColor[0]),
					Y: float32(cfg.glowColor[1]),
					Z: float32(cfg.glowColor[2]),
					W: 1.0,
				},
				Roughness: 0.18,
				Metallic:  0.10,
				Emissive: math3d.Vec3{
					X: float32(cfg.glowColor[0]) * pal.emissiveScale,
					Y: float32(cfg.glowColor[1]) * pal.emissiveScale,
					Z: float32(cfg.glowColor[2]) * pal.emissiveScale,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("spaceport")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSpaceportReport{}, fmt.Errorf("gen mesh spaceport: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"spaceport": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "spaceport",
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

	rep := MeshSpaceportReport{
		Preset:       cfg.preset,
		Radius:       cfg.radius,
		PadHeight:    cfg.padHeight,
		TowerHeight:  cfg.towerHeight,
		BlastShields: cfg.blastShields,
		Beacons:      cfg.beacons,
		Segments:     cfg.segments,
		Seed:         cfg.seed,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		Materials:    len(parts),
		BoundsMin:    msptCleanVec3(bMin),
		BoundsMax:    msptCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSpaceportGLB generates a procedural spaceport landmark and writes it atomically to outPath.
func WriteMeshSpaceportGLB(outPath string, opts MeshSpaceportOptions) (MeshSpaceportReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSpaceportReport{}, errors.New("gen mesh spaceport: output path is required")
	}

	built, rep, err := BuildMeshSpaceport(opts)
	if err != nil {
		return MeshSpaceportReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSpaceportReport{}, fmt.Errorf("gen mesh spaceport: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSpaceportReport{}, fmt.Errorf("gen mesh spaceport: mkdir: %w", err)
	}
	if err := msptWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSpaceportReport{}, fmt.Errorf("gen mesh spaceport: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Preset builders
// -----------------------------------------------------------------------------

// msptBuildTerminal builds a curved white-and-titanium sci-fi starport concourse terminal,
// cantilevered ATC control spire, wide octagonal landing pad with illuminated approach chevrons,
// blast deflectors, and boarding gantry bridge.
func msptBuildTerminal(cfg msptNormalizedOpts, rng *msptRNG, b *msptBuckets) {
	r := cfg.radius
	ph := cfg.padHeight
	th := cfg.towerHeight
	segs := cfg.segments

	// 1. Wide octagonal landing pad with beveled skirt and recessed touchdown circle.
	msptAddCylinder(b.concrete, 0, 0, 0, r*1.08, r*1.02, ph*0.65, 8, true, true)
	msptAddCylinder(b.concrete, 0, ph*0.65, 0, r*1.02, r*0.98, ph*0.35, 8, false, true)
	msptAddHollowCylinder(b.trim, 0, ph, 0, r*0.86, r*0.97, ph*0.14, 8)
	// Central touchdown target plate & cross markings.
	msptAddCylinder(b.hull, 0, ph, 0, r*0.44, r*0.43, ph*0.04, segs, false, true)
	msptAddHollowCylinder(b.trim, 0, ph+ph*0.03, 0, r*0.34, r*0.41, ph*0.03, segs)
	msptAddBox(b.trim, 0, ph+ph*0.045, 0, r*0.32, ph*0.03, r*0.06)
	msptAddBox(b.trim, 0, ph+ph*0.045, 0, r*0.06, ph*0.03, r*0.32)

	// 4 perimeter access ramps at cardinal/diagonal aprons.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		dist := r * 1.06
		cx := math.Cos(ang) * dist
		cz := math.Sin(ang) * dist
		msptAddOrientedBox(b.concrete, cx, ph*0.35, cz, r*0.26, ph*0.55, r*0.24, -ang, 0.24)
	}

	// 2. Curved white-and-titanium concourse terminal wrapping the -Z side of the pad.
	arcStart := -math.Pi * 0.82
	arcEnd := -math.Pi * 0.18
	arcSegs := msptMaxInt(8, segs/2)
	concH := math.Max(ph*3.4, th*0.36)
	rIn := r * 1.12
	rOut := r * 1.54
	msptAddArcBlock(b.concrete, 0, 0, 0, rIn*0.98, rOut*1.02, ph, arcStart, arcEnd, arcSegs)
	msptAddArcBlock(b.hull, 0, ph, 0, rIn, rOut, concH*0.26, arcStart, arcEnd, arcSegs)
	// Panoramic concourse glazing band facing the landing pad.
	msptAddArcBlock(b.glass, 0, ph+concH*0.26, 0, rIn+0.12, rOut-0.12, concH*0.46, arcStart+0.03, arcEnd-0.03, arcSegs)
	// Upper cantilevered titanium roof fascia.
	msptAddArcBlock(b.hull, 0, ph+concH*0.72, 0, rIn-r*0.10, rOut+r*0.08, concH*0.28, arcStart-0.04, arcEnd+0.04, arcSegs)
	msptAddArcBlock(b.trim, 0, ph+concH, 0, rIn-r*0.04, rOut+r*0.02, concH*0.08, arcStart-0.02, arcEnd+0.02, arcSegs)

	// External vertical titanium structural ribs along the concourse curve.
	ribCount := 7
	for i := 0; i < ribCount; i++ {
		t := float64(i) / float64(ribCount-1)
		ang := arcStart + t*(arcEnd-arcStart)
		rx := math.Cos(ang) * (rIn - r*0.03)
		rz := math.Sin(ang) * (rIn - r*0.03)
		msptAddOrientedBox(b.trim, rx, ph+concH*0.5, rz, r*0.05, concH*1.04, r*0.07, -ang, 0)
	}

	// 3. Cantilevered ATC control spire on the +X / -Z flank.
	tx := r * 1.18
	tz := -r * 0.88
	shaftH := math.Max(th*0.72, ph+concH+2.0)
	towerBaseR := math.Max(r*0.16, 1.3)
	msptAddCylinder(b.concrete, tx, 0, tz, towerBaseR*1.25, towerBaseR*1.1, ph*1.4, 8, true, true)
	msptAddCylinder(b.hull, tx, ph*1.4, tz, towerBaseR*0.92, towerBaseR*0.68, shaftH-ph*1.4, 8, false, true)
	// Vertical dark structural spine ribs on spire.
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		sx := tx + math.Cos(a)*towerBaseR*0.80
		sz := tz + math.Sin(a)*towerBaseR*0.80
		msptAddBox(b.trim, sx, ph*1.4+(shaftH-ph*1.4)*0.5, sz, towerBaseR*0.18, shaftH-ph*1.4, towerBaseR*0.18)
	}
	// Cantilevered observation pod leaning toward the pad.
	podY := shaftH
	podH := math.Max(th*0.20, 2.2)
	podX := tx - towerBaseR*0.35
	podZ := tz + towerBaseR*0.28
	msptAddCylinder(b.hull, podX, podY-podH*0.25, podZ, towerBaseR*0.75, towerBaseR*1.55, podH*0.35, segs, true, true)
	msptAddCylinder(b.glass, podX, podY+podH*0.10, podZ, towerBaseR*1.48, towerBaseR*1.65, podH*0.55, segs, false, true)
	msptAddCylinder(b.hull, podX, podY+podH*0.65, podZ, towerBaseR*1.72, towerBaseR*1.25, podH*0.30, segs, true, true)
	msptAddCylinder(b.trim, podX, podY+podH*0.95, podZ, towerBaseR*0.95, towerBaseR*0.45, podH*0.18, segs, false, true)

	// Communications mast & seed-varied radar fin atop ATC spire.
	mastTop := math.Max(th, podY+podH*1.15+1.0)
	mastBase := podY + podH*1.10
	msptAddCylinder(b.trim, podX, mastBase, podZ, towerBaseR*0.12, towerBaseR*0.04, mastTop-mastBase, 8, false, true)
	radarYaw := rng.Float64() * math.Pi * 2.0
	msptAddOrientedBox(b.hull, podX, mastBase+(mastTop-mastBase)*0.45, podZ, towerBaseR*1.1, towerBaseR*0.16, towerBaseR*0.10, radarYaw, 0)
	if cfg.beacons {
		msptAddCylinder(b.glow, podX, mastTop, podZ, towerBaseR*0.14, towerBaseR*0.14, towerBaseR*0.22, 8, true, true)
	}

	// 4. Boarding gantry bridge extending from concourse to the pad edge.
	gantryY := ph + concH*0.46
	gantryLen := r * 0.46
	gantryZ := -r*0.92 - gantryLen*0.35
	msptAddBox(b.hull, -r*0.26, gantryY, gantryZ, r*0.18, r*0.16, gantryLen)
	msptAddBox(b.glass, -r*0.26, gantryY+r*0.01, gantryZ, r*0.19, r*0.07, gantryLen*0.86)
	msptAddBox(b.trim, -r*0.26, gantryY-r*0.09, gantryZ, r*0.20, r*0.04, gantryLen*1.02)
	// Support stanchions under gantry.
	msptAddBox(b.trim, -r*0.26, gantryY*0.5, -r*0.88, r*0.10, gantryY, r*0.10)
	msptAddBox(b.trim, -r*0.26, gantryY*0.5, -r*1.12, r*0.10, gantryY, r*0.10)

	// 5. Blast deflectors around the pad perimeter.
	if cfg.blastShields {
		shieldAngles := []float64{math.Pi * 0.16, math.Pi * 0.84, math.Pi * 0.50}
		for _, a := range shieldAngles {
			sx := math.Cos(a) * (r * 0.94)
			sz := math.Sin(a) * (r * 0.94)
			msptAddOrientedBox(b.trim, sx, ph+r*0.11, sz, r*0.06, r*0.22, r*0.36, -a, -0.42)
			// Twin hydraulic rear struts.
			bx := math.Cos(a) * (r * 1.03)
			bz := math.Sin(a) * (r * 1.03)
			txS := math.Cos(a) * (r * 0.96)
			tzS := math.Sin(a) * (r * 0.96)
			perpX := -math.Sin(a) * (r * 0.11)
			perpZ := math.Cos(a) * (r * 0.11)
			msptAddStrut(b.trim, bx+perpX, ph, bz+perpZ, txS+perpX, ph+r*0.17, tzS+perpZ, r*0.022, 6)
			msptAddStrut(b.trim, bx-perpX, ph, bz-perpZ, txS-perpX, ph+r*0.17, tzS-perpZ, r*0.022, 6)
		}
	}

	// 6. Seed-varied ground service crates on the side apron.
	for i := 0; i < 3; i++ {
		ang := math.Pi*1.12 + rng.Float64()*0.32
		dist := r * (0.98 + rng.Float64()*0.18)
		cx := math.Cos(ang) * dist
		cz := math.Sin(ang) * dist
		w := r * (0.06 + rng.Float64()*0.04)
		h := r * (0.05 + rng.Float64()*0.04)
		msptAddOrientedBox(b.hull, cx, ph+h*0.5, cz, w, h, w*1.3, rng.Float64()*math.Pi, 0)
	}

	// 7. Illuminated approach chevrons and perimeter beacons.
	if cfg.beacons {
		for i := 0; i < 3; i++ {
			zPos := r*0.48 + float64(i)*(r*0.16)
			armLen := r * 0.16
			armW := r * 0.032
			msptAddOrientedBox(b.glow, -armLen*0.38, ph+0.04, zPos, armLen, 0.06, armW, 0.55, 0)
			msptAddOrientedBox(b.glow, armLen*0.38, ph+0.04, zPos, armLen, 0.06, armW, -0.55, 0)
		}
		for i := 0; i < 8; i++ {
			a := float64(i) * (2.0 * math.Pi / 8.0)
			lx := math.Cos(a) * (r * 0.91)
			lz := math.Sin(a) * (r * 0.91)
			msptAddCylinder(b.trim, lx, ph, lz, r*0.028, r*0.022, r*0.07, 6, false, true)
			msptAddCylinder(b.glow, lx, ph+r*0.07, lz, r*0.025, r*0.025, r*0.045, 6, true, true)
		}
		// Concourse roofline emissive accent strip.
		msptAddArcBlock(b.glow, 0, ph+concH*0.74, 0, rIn-r*0.105, rIn-r*0.085, concH*0.04, arcStart-0.02, arcEnd+0.02, arcSegs)
	}
}

// msptBuildFrontier builds a sunken circular desert-adobe/concrete docking bay pit with sloped
// blast walls, service crates, fuel hose tower, and perimeter floodlights.
func msptBuildFrontier(cfg msptNormalizedOpts, rng *msptRNG, b *msptBuckets) {
	r := cfg.radius
	ph := cfg.padHeight
	th := cfg.towerHeight
	segs := cfg.segments

	// 1. Circular docking bay floor & recessed oil/exhaust grate.
	msptAddCylinder(b.concrete, 0, 0, 0, r*1.28, r*1.22, ph, segs, true, true)
	msptAddCylinder(b.trim, 0, ph, 0, r*0.36, r*0.34, ph*0.05, segs, false, true)
	msptAddHollowCylinder(b.hull, 0, ph+ph*0.02, 0, r*0.58, r*0.64, ph*0.04, segs)

	// 2. Sunken circular pit blast walls (leaving an entrance gap at +Z).
	wallH := math.Max(ph*2.8, th*0.32)
	gapHalf := 0.24
	wallStart := math.Pi*0.5 + gapHalf
	wallEnd := math.Pi*2.5 - gapHalf
	msptAddArcBlock(b.concrete, 0, ph, 0, r*0.92, r*1.22, wallH, wallStart, wallEnd, segs)
	// Upper adobe coping parapet.
	msptAddArcBlock(b.hull, 0, ph+wallH, 0, r*0.90, r*1.26, wallH*0.18, wallStart, wallEnd, segs)
	// Entrance gate pylons flanking +Z opening.
	for _, sign := range []float64{-1, 1} {
		a := math.Pi*0.5 + sign*gapHalf
		px := math.Cos(a) * (r * 1.08)
		pz := math.Sin(a) * (r * 1.08)
		msptAddOrientedBox(b.hull, px, ph+wallH*0.62, pz, r*0.22, wallH*1.24, r*0.24, -a, 0)
	}

	// 3. Sloped inner blast shields / buttress baffles.
	if cfg.blastShields {
		baffleCount := 10
		for i := 0; i < baffleCount; i++ {
			t := (float64(i) + 0.5) / float64(baffleCount)
			a := wallStart + t*(wallEnd-wallStart)
			bx := math.Cos(a) * (r * 0.88)
			bz := math.Sin(a) * (r * 0.88)
			msptAddOrientedBox(b.trim, bx, ph+wallH*0.42, bz, r*0.07, wallH*0.86, r*0.20, -a, 0.34)
		}
	}

	// 4. Fuel hose tower + storage silo + control alcove on the -X / -Z rim.
	tx := -r * 1.06
	tz := -r * 0.68
	siloR := math.Max(r*0.18, 1.4)
	siloH := math.Max(th*0.78, wallH+2.5)
	msptAddCylinder(b.hull, tx, ph, tz, siloR*1.08, siloR*0.94, siloH, segs, true, true)
	msptAddDome(b.hull, tx, ph+siloH, tz, siloR*0.94, siloR*0.55, siloR*0.94, segs, 6)
	// Reinforcing steel bands around fuel silo.
	for i := 1; i <= 3; i++ {
		bandY := ph + siloH*float64(i)*0.24
		msptAddHollowCylinder(b.trim, tx, bandY, tz, siloR*0.96, siloR*1.06, siloH*0.04, segs)
	}
	// Cantilevered fuel boom arm + hanging hose toward the bay floor.
	boomY := ph + siloH*0.72
	boomTipX := tx + r*0.42
	boomTipZ := tz + r*0.28
	msptAddStrut(b.trim, tx, boomY, tz, boomTipX, boomY+siloR*0.35, boomTipZ, siloR*0.11, 8)
	msptAddStrut(b.trim, tx, boomY-siloR*0.6, tz, boomTipX*0.7+tx*0.3, boomY+siloR*0.18, boomTipZ*0.7+tz*0.3, siloR*0.07, 6)
	msptAddStrut(b.trim, boomTipX, boomY+siloR*0.35, boomTipZ, boomTipX+0.15, ph+wallH*0.25, boomTipZ+0.12, siloR*0.055, 6)

	// Inset control booth on the opposite rim with dusty glazed window.
	cbX := r * 1.04
	cbZ := -r * 0.56
	cbH := wallH * 0.65
	msptAddOrientedBox(b.hull, cbX, ph+wallH+cbH*0.5, cbZ, r*0.28, cbH, r*0.42, 0.48, 0)
	msptAddOrientedBox(b.glass, cbX-r*0.08, ph+wallH+cbH*0.55, cbZ+r*0.04, r*0.18, cbH*0.42, r*0.30, 0.48, 0)

	// 5. Seed-varied service crates and fuel drums inside the pit perimeter.
	crateCount := 7
	for i := 0; i < crateCount; i++ {
		a := wallStart + 0.15 + rng.Float64()*(wallEnd-wallStart-0.30)
		dist := r * (0.64 + rng.Float64()*0.18)
		cx := math.Cos(a) * dist
		cz := math.Sin(a) * dist
		if i%3 == 0 {
			// Cylindrical fuel drum.
			dr := r * (0.04 + rng.Float64()*0.02)
			dh := dr * 2.4
			msptAddCylinder(b.trim, cx, ph, cz, dr, dr, dh, 10, true, true)
		} else {
			cw := r * (0.07 + rng.Float64()*0.05)
			ch := r * (0.06 + rng.Float64()*0.05)
			cd := cw * (0.9 + rng.Float64()*0.7)
			msptAddOrientedBox(b.hull, cx, ph+ch*0.5, cz, cw, ch, cd, rng.Float64()*math.Pi, 0)
		}
	}

	// 6. Perimeter floodlights perched on the blast wall rim.
	if cfg.beacons {
		poleCount := 6
		for i := 0; i < poleCount; i++ {
			t := (float64(i) + 0.5) / float64(poleCount)
			a := wallStart + t*(wallEnd-wallStart)
			px := math.Cos(a) * (r * 1.06)
			pz := math.Sin(a) * (r * 1.06)
			poleH := math.Max(th*0.26, 2.6)
			msptAddCylinder(b.trim, px, ph+wallH, pz, r*0.022, r*0.016, poleH, 6, false, true)
			pitch := 0.35 + rng.Float64()*0.25
			hx := px - math.Cos(a)*r*0.06
			hz := pz - math.Sin(a)*r*0.06
			msptAddOrientedBox(b.trim, hx, ph+wallH+poleH, hz, r*0.09, r*0.05, r*0.14, -a, pitch)
			msptAddOrientedBox(b.glow, hx-math.Cos(a)*r*0.03, ph+wallH+poleH-r*0.02, hz-math.Sin(a)*r*0.03, r*0.04, r*0.04, r*0.12, -a, pitch)
		}
	}
}

// msptBuildMilitary builds an armored planetary defense launch complex with angled concrete
// blast trenches, mobile umbilical gantry tower, radar dish, and perimeter defensive pylons.
func msptBuildMilitary(cfg msptNormalizedOpts, rng *msptRNG, b *msptBuckets) {
	r := cfg.radius
	ph := cfg.padHeight
	th := cfg.towerHeight
	segs := cfg.segments

	// 1. Armored hexagonal concrete launch pad with twin recessed flame trenches.
	msptAddCylinder(b.concrete, 0, 0, 0, r*1.12, r*1.04, ph*0.6, 6, true, true)
	// Left & right raised launch deck shoulders flanking the central blast trench.
	msptAddBox(b.concrete, -r*0.52, ph*0.8, 0, r*0.66, ph*0.45, r*1.45)
	msptAddBox(b.concrete, r*0.52, ph*0.8, 0, r*0.66, ph*0.45, r*1.45)
	// Angled flame deflector wedge inside central trench.
	msptAddOrientedBox(b.trim, 0, ph*0.55, -r*0.28, r*0.36, ph*0.35, r*0.56, 0, 0.42)
	msptAddOrientedBox(b.trim, 0, ph*0.55, r*0.28, r*0.36, ph*0.35, r*0.56, 0, -0.42)
	// Heavy deck launch ring bridging the trench.
	msptAddHollowCylinder(b.hull, 0, ph, 0, r*0.36, r*0.54, ph*0.18, segs)

	// 2. Angled perimeter blast shields / armored baffles.
	if cfg.blastShields {
		for _, sign := range []float64{-1, 1} {
			msptAddOrientedBox(b.hull, sign*r*0.92, ph+r*0.14, 0, r*0.10, r*0.28, r*1.15, 0, sign*0.28)
			msptAddOrientedBox(b.trim, sign*r*0.98, ph+r*0.09, -r*0.36, r*0.12, r*0.18, r*0.10, 0, 0)
			msptAddOrientedBox(b.trim, sign*r*0.98, ph+r*0.09, r*0.36, r*0.12, r*0.18, r*0.10, 0, 0)
		}
	}

	// 3. Mobile umbilical gantry truss tower on rail bogies (-X side).
	gx := -r * 0.72
	gz := -r * 0.10
	gw := math.Max(r*0.24, 2.0)
	gd := math.Max(r*0.24, 2.0)
	// Rail tracks and bogie carriage.
	msptAddBox(b.trim, gx-gw*0.38, ph+0.08, 0, 0.22, 0.16, r*1.4)
	msptAddBox(b.trim, gx+gw*0.38, ph+0.08, 0, 0.22, 0.16, r*1.4)
	msptAddBox(b.hull, gx, ph+0.42, gz, gw*1.18, 0.65, gd*1.28)
	// Steel lattice truss tower.
	trussH := math.Max(th-ph-0.8, 4.0)
	msptAddTrussTower(b.trim, gx, ph+0.74, gz, gw, gd, trussH, 5)
	// Top command/umbilical crane headhouse with armored slit window.
	headY := ph + 0.74 + trussH
	msptAddBox(b.hull, gx, headY+gw*0.28, gz, gw*1.12, gw*0.56, gd*1.12)
	msptAddBox(b.glass, gx+gw*0.54, headY+gw*0.30, gz, gw*0.08, gw*0.18, gd*0.72)

	// 3 horizontal swing-arm umbilical bridges reaching toward pad center.
	for i := 0; i < 3; i++ {
		ay := ph + 0.74 + trussH*(0.32+float64(i)*0.24)
		armLen := r * 0.52
		swing := (rng.Float64() - 0.5) * 0.18
		msptAddOrientedBox(b.trim, gx+armLen*0.52, ay, gz, armLen, gw*0.14, gw*0.18, swing, 0)
	}

	// 4. Armored radar pedestal and parabolic dish on the +X / -Z corner.
	rx := r * 0.86
	rz := -r * 0.78
	pedH := math.Max(ph*2.4, th*0.24)
	msptAddCylinder(b.concrete, rx, 0, rz, r*0.22, r*0.17, pedH, 8, true, true)
	msptAddCylinder(b.hull, rx, pedH, rz, r*0.13, r*0.11, pedH*0.35, 8, false, true)
	dishYaw := rng.Float64() * math.Pi * 2.0
	dishY := pedH*1.35 + r*0.14
	msptAddOrientedBox(b.hull, rx, dishY, rz, r*0.06, r*0.28, r*0.32, dishYaw, -0.35)
	msptAddStrut(b.trim, rx, dishY, rz, rx+math.Cos(dishYaw)*r*0.20, dishY+r*0.10, rz+math.Sin(dishYaw)*r*0.20, r*0.02, 6)

	// 5. Perimeter defensive pylons at 4 corners.
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := math.Cos(a) * (r * 1.06)
		pz := math.Sin(a) * (r * 1.06)
		pylonH := math.Max(ph*2.2, th*0.20)
		msptAddCylinder(b.hull, px, 0, pz, r*0.11, r*0.06, pylonH, 6, true, true)
		msptAddOrientedBox(b.trim, px, pylonH*0.85, pz, r*0.16, r*0.08, r*0.09, -a, 0)
		if cfg.beacons {
			msptAddCylinder(b.glow, px, pylonH, pz, r*0.045, r*0.045, r*0.08, 6, true, true)
		}
	}

	// 6. Tactical launch beacons along the flame trench rim.
	if cfg.beacons {
		for _, sign := range []float64{-1, 1} {
			for i := -2; i <= 2; i++ {
				lz := float64(i) * (r * 0.24)
				msptAddBox(b.glow, sign*r*0.22, ph+0.08, lz, r*0.04, 0.08, r*0.10)
			}
		}
		// Gantry top warning strobe.
		msptAddCylinder(b.glow, gx, headY+gw*0.56, gz, gw*0.10, gw*0.10, gw*0.16, 8, true, true)
	}
}

// msptBuildOrbital builds a zero-G space-station docking cradle with glowing circular guide rings,
// structural truss booms, airlock tunnel, and solar/radiator fins.
func msptBuildOrbital(cfg msptNormalizedOpts, rng *msptRNG, b *msptBuckets) {
	r := cfg.radius
	ph := cfg.padHeight
	th := cfg.towerHeight
	segs := cfg.segments

	centerY := math.Max(r*0.56, th*0.46)
	ringR := r * 0.52

	// 1. Central pressurized airlock tunnel & docking collar (aligned along Z).
	airlockR := math.Max(r*0.16, ph*1.1)
	airlockLen := r * 1.35
	msptAddOrientedBox(b.hull, 0, centerY, -r*0.35, airlockR*1.6, airlockR*1.6, airlockLen*0.48, 0, 0)
	// Cylindrical docking collar facing +Z.
	msptAddAxisCylinderZ(b.hull, 0, centerY, -r*0.05, airlockR*0.92, airlockR*0.84, r*0.52, segs)
	msptAddAxisCylinderZ(b.trim, 0, centerY, r*0.42, airlockR*1.04, airlockR*1.04, r*0.10, segs)
	// Glazed observation cupola on top of airlock hub.
	msptAddDome(b.glass, 0, centerY+airlockR*0.80, -r*0.35, airlockR*0.58, airlockR*0.42, airlockR*0.58, segs, 6)
	msptAddHollowCylinder(b.trim, 0, centerY+airlockR*0.76, -r*0.35, airlockR*0.54, airlockR*0.64, airlockR*0.12, segs)

	// 2. Structural cradle truss booms extending forward (+Z) around the docking bay.
	yawOffset := (rng.Float64() - 0.5) * 0.25
	for i := 0; i < 4; i++ {
		a := float64(i)*math.Pi*0.5 + math.Pi*0.25 + yawOffset
		bx := math.Cos(a) * ringR
		by := centerY + math.Sin(a)*ringR
		// Longitudinal truss boom along Z.
		msptAddStrut(b.trim, bx, by, -r*0.72, bx, by, r*0.92, r*0.042, 8)
		msptAddStrut(b.concrete, bx*1.08, by+(by-centerY)*0.08, -r*0.65, bx*1.08, by+(by-centerY)*0.08, r*0.82, r*0.028, 6)
		// Radial support struts back to central airlock.
		msptAddStrut(b.trim, 0, centerY, -r*0.45, bx, by, -r*0.45, r*0.036, 6)
		msptAddStrut(b.trim, 0, centerY, -r*0.15, bx, by, r*0.12, r*0.030, 6)
		// Docking clamp jaws near forward tip.
		msptAddOrientedBox(b.hull, bx*0.88, centerY+(by-centerY)*0.88, r*0.68, r*0.10, r*0.10, r*0.22, 0, 0)
	}

	// 3. Structural outer docking cradle rings (vertical in XY plane).
	msptAddRingXY(b.concrete, 0, centerY, -r*0.52, ringR*1.04, r*0.055, segs, 8)
	msptAddRingXY(b.trim, 0, centerY, r*0.18, ringR*1.02, r*0.048, segs, 8)
	msptAddRingXY(b.concrete, 0, centerY, r*0.86, ringR*1.00, r*0.050, segs, 8)

	// 4. Solar / thermal radiator fins on port and starboard booms.
	finTilt := 0.20 + rng.Float64()*0.30
	for _, sign := range []float64{-1, 1} {
		// Boom arm extending outward in X.
		msptAddStrut(b.trim, sign*airlockR*0.8, centerY, -r*0.35, sign*r*1.28, centerY, -r*0.35, r*0.038, 8)
		for j := 0; j < 2; j++ {
			fx := sign * r * (0.76 + float64(j)*0.34)
			msptAddOrientedBox(b.trim, fx, centerY, -r*0.35, r*0.28, r*0.025, r*0.62, 0, finTilt)
			msptAddOrientedBox(b.glass, fx, centerY+r*0.014, -r*0.35, r*0.25, r*0.014, r*0.58, 0, finTilt)
		}
	}

	// 5. Whipple micrometeoroid bumper shields on cradle flanks.
	if cfg.blastShields {
		for i := 0; i < 4; i++ {
			a := float64(i)*math.Pi*0.5 + yawOffset
			sx := math.Cos(a) * (ringR * 1.14)
			sy := centerY + math.Sin(a)*(ringR*1.14)
			msptAddOrientedBox(b.hull, sx, sy, r*0.18, r*0.05, r*0.26, r*0.64, 0, a)
		}
	}

	// 6. Glowing circular holographic guide rings & tip beacons.
	if cfg.beacons {
		msptAddRingXY(b.glow, 0, centerY, r*0.48, ringR*0.78, r*0.022, segs, 8)
		msptAddRingXY(b.glow, 0, centerY, r*0.86, ringR*0.90, r*0.026, segs, 8)
		msptAddRingXY(b.glow, 0, centerY, r*1.18, ringR*0.64, r*0.018, segs, 8)
		for i := 0; i < 4; i++ {
			a := float64(i)*math.Pi*0.5 + math.Pi*0.25 + yawOffset
			bx := math.Cos(a) * ringR
			by := centerY + math.Sin(a)*ringR
			msptAddBox(b.glow, bx, by, r*0.95, r*0.06, r*0.06, r*0.08)
		}
	}
}

// msptBuildLunar builds a modular off-world cargo landing pad with regolith blast berms,
// pressurized dome hub, crane arm, and amber beacon stanchions.
func msptBuildLunar(cfg msptNormalizedOpts, rng *msptRNG, b *msptBuckets) {
	r := cfg.radius
	ph := cfg.padHeight
	th := cfg.towerHeight
	segs := cfg.segments

	// 1. Modular hexagonal/octagonal sintered-regolith landing pad.
	msptAddCylinder(b.concrete, 0, 0, 0, r*1.10, r*1.00, ph, 8, true, true)
	msptAddHollowCylinder(b.trim, 0, ph, 0, r*0.52, r*0.62, ph*0.06, 8)
	// Recessed steel tie-down cross grid.
	msptAddBox(b.trim, 0, ph+ph*0.03, 0, r*0.76, ph*0.05, r*0.06)
	msptAddBox(b.trim, 0, ph+ph*0.03, 0, r*0.06, ph*0.05, r*0.76)

	// 2. Segmented regolith blast berms around the outer perimeter.
	if cfg.blastShields {
		bermH := math.Max(ph*1.8, r*0.16)
		bermArcs := [][2]float64{
			{0.18, 1.32},
			{1.82, 2.96},
			{-2.96, -1.82},
		}
		for _, span := range bermArcs {
			msptAddArcBlock(b.concrete, 0, 0, 0, r*1.16, r*1.38, bermH, span[0], span[1], msptMaxInt(6, segs/4))
			msptAddArcBlock(b.trim, 0, bermH, 0, r*1.18, r*1.30, bermH*0.14, span[0]+0.04, span[1]-0.04, msptMaxInt(6, segs/4))
		}
	}

	// 3. Pressurized habitat dome hub on the -Z / +X side + airlock tunnel.
	dx := r * 0.42
	dz := -r * 1.28
	domeR := math.Max(r*0.38, 2.8)
	domeBaseH := ph * 1.2
	msptAddCylinder(b.concrete, dx, 0, dz, domeR*1.12, domeR*1.04, domeBaseH, segs, true, true)
	msptAddDome(b.hull, dx, domeBaseH, dz, domeR, domeR*0.78, domeR, segs, 8)
	// Exterior geodesic structural ribs over the dome.
	for i := 0; i < 4; i++ {
		a := float64(i) * (math.Pi / 4.0)
		rx := math.Cos(a) * domeR * 0.72
		rz := math.Sin(a) * domeR * 0.72
		msptAddStrut(b.trim, dx-rx, domeBaseH+domeR*0.48, dz-rz, dx+rx, domeBaseH+domeR*0.48, dz+rz, domeR*0.03, 6)
	}
	// Glazed cupola viewport on dome top & front.
	msptAddDome(b.glass, dx, domeBaseH+domeR*0.68, dz, domeR*0.32, domeR*0.18, domeR*0.32, segs, 4)
	msptAddOrientedBox(b.glass, dx-domeR*0.26, domeBaseH+domeR*0.32, dz+domeR*0.82, domeR*0.42, domeR*0.22, domeR*0.16, 0.25, 0)

	// Pressurized accordion airlock tunnel connecting dome to pad.
	msptAddStrut(b.hull, dx*0.72, domeBaseH+domeR*0.16, dz+domeR*0.72, r*0.22, ph+domeR*0.14, -r*0.86, domeR*0.22, 10)
	// Comms tower rising behind the dome up to towerHeight.
	commsX := dx + domeR*0.75
	commsZ := dz - domeR*0.55
	commsH := math.Max(th, domeBaseH+domeR+2.0)
	msptAddTrussTower(b.trim, commsX, 0, commsZ, r*0.14, r*0.14, commsH*0.86, 4)
	dishYaw := rng.Float64() * math.Pi * 2.0
	msptAddOrientedBox(b.hull, commsX, commsH*0.88, commsZ, r*0.05, r*0.20, r*0.24, dishYaw, -0.30)
	msptAddCylinder(b.trim, commsX, commsH*0.86, commsZ, r*0.025, r*0.012, commsH*0.14, 6, false, true)

	// 4. Articulated cargo crane arm on turntable pedestal (-X side of pad).
	cx := -r * 0.96
	cz := -r * 0.22
	craneYaw := -0.45 + rng.Float64()*0.90
	pedH := math.Max(ph*2.2, th*0.24)
	msptAddCylinder(b.concrete, cx, 0, cz, r*0.16, r*0.13, pedH, 8, true, true)
	msptAddCylinder(b.trim, cx, pedH, cz, r*0.12, r*0.12, r*0.08, 10, true, true)
	boomTopX := cx + math.Cos(craneYaw)*r*0.58
	boomTopZ := cz + math.Sin(craneYaw)*r*0.58
	boomTopY := pedH + math.Max(th*0.36, r*0.42)
	msptAddStrut(b.trim, cx, pedH+r*0.06, cz, boomTopX, boomTopY, boomTopZ, r*0.045, 8)
	// Counterweight tail.
	tailX := cx - math.Cos(craneYaw)*r*0.22
	tailZ := cz - math.Sin(craneYaw)*r*0.22
	msptAddOrientedBox(b.hull, tailX, pedH+r*0.14, tailZ, r*0.16, r*0.14, r*0.18, -craneYaw, 0)
	// Hoist cable & cargo grapple hook.
	msptAddStrut(b.trim, boomTopX, boomTopY, boomTopZ, boomTopX, ph+r*0.22, boomTopZ, r*0.014, 6)
	msptAddBox(b.hull, boomTopX, ph+r*0.18, boomTopZ, r*0.14, r*0.09, r*0.14)

	// Seed-varied pressurized cargo containers on apron.
	for i := 0; i < 3; i++ {
		ang := -math.Pi*0.75 + rng.Float64()*0.38
		dist := r * (0.76 + rng.Float64()*0.18)
		kx := math.Cos(ang) * dist
		kz := math.Sin(ang) * dist
		msptAddOrientedBox(b.hull, kx, ph+r*0.055, kz, r*0.14, r*0.11, r*0.09, rng.Float64()*math.Pi, 0)
	}

	// 5. Amber beacon stanchions around pad perimeter.
	if cfg.beacons {
		stanchionCount := 8
		for i := 0; i < stanchionCount; i++ {
			a := float64(i) * (2.0 * math.Pi / float64(stanchionCount))
			sx := math.Cos(a) * (r * 0.92)
			sz := math.Sin(a) * (r * 0.92)
			sh := math.Max(r*0.14, 1.4)
			msptAddCylinder(b.trim, sx, ph, sz, r*0.025, r*0.018, sh, 6, false, true)
			msptAddCylinder(b.glow, sx, ph+sh, sz, r*0.036, r*0.036, r*0.06, 8, true, true)
		}
		// Comms mast top beacon.
		msptAddCylinder(b.glow, commsX, commsH, commsZ, r*0.03, r*0.03, r*0.06, 8, true, true)
	}
}

// -----------------------------------------------------------------------------
// Geometry & mesh helpers
// -----------------------------------------------------------------------------

type msptSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msptSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msptNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msptSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msptSubmesh) AddFlatQuad(p0, p1, p2, p3 [3]float64, uScale, vScale float64) {
	nx, ny, nz := msptTriNormal(p0[0], p0[1], p0[2], p1[0], p1[1], p1[2], p2[0], p2[1], p2[2])
	i0 := m.AddVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.AddVertex(p1[0], p1[1], p1[2], nx, ny, nz, uScale, 0)
	i2 := m.AddVertex(p2[0], p2[1], p2[2], nx, ny, nz, uScale, vScale)
	i3 := m.AddVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vScale)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

func msptGroundBuckets(b *msptBuckets) {
	minY := math.Inf(1)
	all := []*msptSubmesh{b.concrete, b.hull, b.trim, b.glass, b.glow}
	for _, sm := range all {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-6 {
		return
	}
	shift := float32(-minY)
	for _, sm := range all {
		for i := range sm.positions {
			sm.positions[i].Y += shift
		}
	}
}

// msptAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func msptAddBox(m *msptSubmesh, cx, cy, cz, sx, sy, sz float64) {
	msptAddOrientedBox(m, cx, cy, cz, sx, sy, sz, 0, 0)
}

// msptAddOrientedBox adds a box centered at (cx, cy, cz) rotated by pitch around X then yaw around Y.
func msptAddOrientedBox(m *msptSubmesh, cx, cy, cz, sx, sy, sz, yaw, pitch float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cyw, syw := math.Cos(yaw), math.Sin(yaw)

	xform := func(lx, ly, lz float64) [3]float64 {
		// Pitch around X.
		y1 := ly*cp - lz*sp
		z1 := ly*sp + lz*cp
		// Yaw around Y.
		x2 := lx*cyw + z1*syw
		z2 := -lx*syw + z1*cyw
		return [3]float64{cx + x2, cy + y1, cz + z2}
	}

	c000 := xform(-hx, -hy, -hz)
	c100 := xform(hx, -hy, -hz)
	c110 := xform(hx, hy, -hz)
	c010 := xform(-hx, hy, -hz)
	c001 := xform(-hx, -hy, hz)
	c101 := xform(hx, -hy, hz)
	c111 := xform(hx, hy, hz)
	c011 := xform(-hx, hy, hz)

	// Outward CCW faces.
	m.AddFlatQuad(c001, c101, c111, c011, sx, sy) // +Z
	m.AddFlatQuad(c100, c000, c010, c110, sx, sy) // -Z
	m.AddFlatQuad(c101, c100, c110, c111, sz, sy) // +X
	m.AddFlatQuad(c000, c001, c011, c010, sz, sy) // -X
	m.AddFlatQuad(c011, c111, c110, c010, sx, sz) // +Y
	m.AddFlatQuad(c000, c100, c101, c001, sx, sz) // -Y
}

// msptAddCylinder adds a vertical tapered cylinder from y0 to y0+h.
func msptAddCylinder(m *msptSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if segs < 3 || h <= 0 {
		return
	}
	y1 := y0 + h
	dr := rBot - rTop
	slopeLen := math.Hypot(h, dr)
	nySlope := dr / slopeLen
	nrSlope := h / slopeLen

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2.0 * math.Pi
		a1 := t1 * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		i0 := m.AddVertex(cx+c0*rBot, y0, cz+s0*rBot, c0*nrSlope, nySlope, s0*nrSlope, t0, 0)
		i1 := m.AddVertex(cx+c1*rBot, y0, cz+s1*rBot, c1*nrSlope, nySlope, s1*nrSlope, t1, 0)
		i2 := m.AddVertex(cx+c1*rTop, y1, cz+s1*rTop, c1*nrSlope, nySlope, s1*nrSlope, t1, 1)
		i3 := m.AddVertex(cx+c0*rTop, y1, cz+s0*rTop, c0*nrSlope, nySlope, s0*nrSlope, t0, 1)
		// Outward winding for (cos a, sin a) in XZ: (i0, i3, i2), (i0, i2, i1).
		m.AddTri(i0, i3, i2)
		m.AddTri(i0, i2, i1)
	}

	if capTop && rTop > 1e-6 {
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.AddVertex(cx+c*rTop, y1, cz+s*rTop, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ring[i+1], ring[i])
		}
	}
	if capBot && rBot > 1e-6 {
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := float64(i) / float64(segs) * 2.0 * math.Pi
			c, s := math.Cos(a), math.Sin(a)
			ring[i] = m.AddVertex(cx+c*rBot, y0, cz+s*rBot, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*s)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(center, ring[i], ring[i+1])
		}
	}
}

// msptAddAxisCylinderZ adds a cylinder aligned along the +Z axis from z0 to z0+length.
func msptAddAxisCylinderZ(m *msptSubmesh, cx, cy, z0, r0, r1, length float64, segs int) {
	if segs < 3 || length <= 0 {
		return
	}
	z1 := z0 + length
	dr := r0 - r1
	sl := math.Hypot(length, dr)
	nzSlope := dr / sl
	nrSlope := length / sl
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2.0 * math.Pi
		a1 := t1 * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		i0 := m.AddVertex(cx+c0*r0, cy+s0*r0, z0, c0*nrSlope, s0*nrSlope, nzSlope, t0, 0)
		i1 := m.AddVertex(cx+c1*r0, cy+s1*r0, z0, c1*nrSlope, s1*nrSlope, nzSlope, t1, 0)
		i2 := m.AddVertex(cx+c1*r1, cy+s1*r1, z1, c1*nrSlope, s1*nrSlope, nzSlope, t1, 1)
		i3 := m.AddVertex(cx+c0*r1, cy+s0*r1, z1, c0*nrSlope, s0*nrSlope, nzSlope, t0, 1)
		m.AddTri(i0, i1, i2)
		m.AddTri(i0, i2, i3)
	}
	// End caps.
	cStart := m.AddVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
	cEnd := m.AddVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2.0 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
		v0 := m.AddVertex(cx+math.Cos(a0)*r0, cy+math.Sin(a0)*r0, z0, 0, 0, -1, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		v1 := m.AddVertex(cx+math.Cos(a1)*r0, cy+math.Sin(a1)*r0, z0, 0, 0, -1, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.AddTri(cStart, v1, v0)
		w0 := m.AddVertex(cx+math.Cos(a0)*r1, cy+math.Sin(a0)*r1, z1, 0, 0, 1, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		w1 := m.AddVertex(cx+math.Cos(a1)*r1, cy+math.Sin(a1)*r1, z1, 0, 0, 1, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.AddTri(cEnd, w0, w1)
	}
}

// msptAddHollowCylinder adds a closed annular ring wall from rIn to rOut between y0 and y0+h.
func msptAddHollowCylinder(m *msptSubmesh, cx, y0, cz, rIn, rOut, h float64, segs int) {
	if segs < 3 || h <= 0 || rOut <= rIn {
		return
	}
	y1 := y0 + h
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2.0 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := [3]float64{cx + c0*rOut, y0, cz + s0*rOut}
		o10 := [3]float64{cx + c1*rOut, y0, cz + s1*rOut}
		o11 := [3]float64{cx + c1*rOut, y1, cz + s1*rOut}
		o01 := [3]float64{cx + c0*rOut, y1, cz + s0*rOut}

		i00 := [3]float64{cx + c0*rIn, y0, cz + s0*rIn}
		i10 := [3]float64{cx + c1*rIn, y0, cz + s1*rIn}
		i11 := [3]float64{cx + c1*rIn, y1, cz + s1*rIn}
		i01 := [3]float64{cx + c0*rIn, y1, cz + s0*rIn}

		// Outer face.
		m.AddFlatQuad(o00, o01, o11, o10, 1, h)
		// Inner face.
		m.AddFlatQuad(i10, i11, i01, i00, 1, h)
		// Top ring face.
		m.AddFlatQuad(i01, i11, o11, o01, rOut-rIn, 1)
		// Bottom ring face.
		m.AddFlatQuad(o00, i00, i10, o10, 1, rOut-rIn)
	}
}

// msptAddArcBlock adds a curved solid wall/building segment spanning [startAngle, endAngle].
func msptAddArcBlock(m *msptSubmesh, cx, y0, cz, rIn, rOut, h, startAngle, endAngle float64, segs int) {
	if segs < 2 || h <= 0 || rOut <= rIn || endAngle <= startAngle {
		return
	}
	y1 := y0 + h
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := startAngle + t0*(endAngle-startAngle)
		a1 := startAngle + t1*(endAngle-startAngle)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := [3]float64{cx + c0*rOut, y0, cz + s0*rOut}
		o10 := [3]float64{cx + c1*rOut, y0, cz + s1*rOut}
		o11 := [3]float64{cx + c1*rOut, y1, cz + s1*rOut}
		o01 := [3]float64{cx + c0*rOut, y1, cz + s0*rOut}

		i00 := [3]float64{cx + c0*rIn, y0, cz + s0*rIn}
		i10 := [3]float64{cx + c1*rIn, y0, cz + s1*rIn}
		i11 := [3]float64{cx + c1*rIn, y1, cz + s1*rIn}
		i01 := [3]float64{cx + c0*rIn, y1, cz + s0*rIn}

		m.AddFlatQuad(o00, o01, o11, o10, 1, h)
		m.AddFlatQuad(i10, i11, i01, i00, 1, h)
		m.AddFlatQuad(i01, o01, o11, i11, 1, rOut-rIn)
		m.AddFlatQuad(o00, i00, i10, o10, 1, rOut-rIn)

		if i == 0 {
			m.AddFlatQuad(i00, i01, o01, o00, rOut-rIn, h)
		}
		if i == segs-1 {
			m.AddFlatQuad(o10, o11, i11, i10, rOut-rIn, h)
		}
	}
}

// msptAddDome adds a hemisphere dome centered at (cx, y0, cz) with radii (rx, ry, rz).
func msptAddDome(m *msptSubmesh, cx, y0, cz, rx, ry, rz float64, segs, rings int) {
	if segs < 4 || rings < 2 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := float64(r) / float64(rings) * (math.Pi * 0.5)
		phi1 := float64(r+1) / float64(rings) * (math.Pi * 0.5)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for i := 0; i < segs; i++ {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			a0 := t0 * 2.0 * math.Pi
			a1 := t1 * 2.0 * math.Pi
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			v0 := m.AddVertex(cx+c0*cp0*rx, y0+sp0*ry, cz+s0*cp0*rz, c0*cp0/rx, sp0/ry, s0*cp0/rz, t0, float64(r)/float64(rings))
			v1 := m.AddVertex(cx+c1*cp0*rx, y0+sp0*ry, cz+s1*cp0*rz, c1*cp0/rx, sp0/ry, s1*cp0/rz, t1, float64(r)/float64(rings))
			v2 := m.AddVertex(cx+c1*cp1*rx, y0+sp1*ry, cz+s1*cp1*rz, c1*cp1/rx, sp1/ry, s1*cp1/rz, t1, float64(r+1)/float64(rings))
			v3 := m.AddVertex(cx+c0*cp1*rx, y0+sp1*ry, cz+s0*cp1*rz, c0*cp1/rx, sp1/ry, s0*cp1/rz, t0, float64(r+1)/float64(rings))
			m.AddTri(v0, v3, v2)
			if r < rings-1 {
				m.AddTri(v0, v2, v1)
			}
		}
	}
}

// msptAddRingXY adds a torus ring lying in the XY plane centered at (cx, cy, cz).
func msptAddRingXY(m *msptSubmesh, cx, cy, cz, majorR, tubeR float64, segs, tubeSegs int) {
	if segs < 6 || tubeSegs < 4 {
		return
	}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a0 := u0 * 2.0 * math.Pi
		a1 := u1 * 2.0 * math.Pi
		ca0, sa0 := math.Cos(a0), math.Sin(a0)
		ca1, sa1 := math.Cos(a1), math.Sin(a1)

		for j := 0; j < tubeSegs; j++ {
			v0f := float64(j) / float64(tubeSegs)
			v1f := float64(j+1) / float64(tubeSegs)
			b0 := v0f * 2.0 * math.Pi
			b1 := v1f * 2.0 * math.Pi
			cb0, sb0 := math.Cos(b0), math.Sin(b0)
			cb1, sb1 := math.Cos(b1), math.Sin(b1)

			pt := func(ca, sa, cb, sb float64) (float64, float64, float64, float64, float64, float64) {
				rad := majorR + cb*tubeR
				px := cx + ca*rad
				py := cy + sa*rad
				pz := cz + sb*tubeR
				return px, py, pz, ca * cb, sa * cb, sb
			}

			px0, py0, pz0, nx0, ny0, nz0 := pt(ca0, sa0, cb0, sb0)
			px1, py1, pz1, nx1, ny1, nz1 := pt(ca1, sa1, cb0, sb0)
			px2, py2, pz2, nx2, ny2, nz2 := pt(ca1, sa1, cb1, sb1)
			px3, py3, pz3, nx3, ny3, nz3 := pt(ca0, sa0, cb1, sb1)

			i0 := m.AddVertex(px0, py0, pz0, nx0, ny0, nz0, u0, v0f)
			i1 := m.AddVertex(px1, py1, pz1, nx1, ny1, nz1, u1, v0f)
			i2 := m.AddVertex(px2, py2, pz2, nx2, ny2, nz2, u1, v1f)
			i3 := m.AddVertex(px3, py3, pz3, nx3, ny3, nz3, u0, v1f)
			m.AddTri(i0, i1, i2)
			m.AddTri(i0, i2, i3)
		}
	}
}

// msptAddStrut adds a closed cylindrical strut connecting 3D points A and B.
func msptAddStrut(m *msptSubmesh, ax, ay, az, bx, by, bz, radius float64, segs int) {
	dx, dy, dz := bx-ax, by-ay, bz-az
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius <= 0 || segs < 3 {
		return
	}
	ux, uy, uz := dx/length, dy/length, dz/length
	// Build orthonormal basis (rx, ry, rz) and (fx, fy, fz) perpendicular to u.
	upX, upY, upZ := 0.0, 1.0, 0.0
	if math.Abs(uy) > 0.92 {
		upX, upY, upZ = 1.0, 0.0, 0.0
	}
	rx, ry, rz := msptCross3(upX, upY, upZ, ux, uy, uz)
	rx, ry, rz = msptNormalize3(rx, ry, rz)
	fx, fy, fz := msptCross3(ux, uy, uz, rx, ry, rz)

	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := t0 * 2.0 * math.Pi
		a1 := t1 * 2.0 * math.Pi
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0x, n0y, n0z := rx*c0+fx*s0, ry*c0+fy*s0, rz*c0+fz*s0
		n1x, n1y, n1z := rx*c1+fx*s1, ry*c1+fy*s1, rz*c1+fz*s1

		i0 := m.AddVertex(ax+n0x*radius, ay+n0y*radius, az+n0z*radius, n0x, n0y, n0z, t0, 0)
		i1 := m.AddVertex(ax+n1x*radius, ay+n1y*radius, az+n1z*radius, n1x, n1y, n1z, t1, 0)
		i2 := m.AddVertex(bx+n1x*radius, by+n1y*radius, bz+n1z*radius, n1x, n1y, n1z, t1, 1)
		i3 := m.AddVertex(bx+n0x*radius, by+n0y*radius, bz+n0z*radius, n0x, n0y, n0z, t0, 1)
		m.AddTri(i0, i1, i2)
		m.AddTri(i0, i2, i3)
	}
}

// msptAddTrussTower adds a 4-column steel lattice truss tower with horizontal frames and X-bracing.
func msptAddTrussTower(m *msptSubmesh, cx, y0, cz, w, d, h float64, levels int) {
	if levels < 1 || h <= 0 {
		return
	}
	hw, hd := w*0.5, d*0.5
	colR := math.Min(w, d) * 0.065
	braceR := colR * 0.55

	corners := [4][2]float64{
		{cx - hw, cz - hd},
		{cx + hw, cz - hd},
		{cx + hw, cz + hd},
		{cx - hw, cz + hd},
	}
	for _, c := range corners {
		msptAddStrut(m, c[0], y0, c[1], c[0], y0+h, c[1], colR, 6)
	}
	step := h / float64(levels)
	for lv := 0; lv < levels; lv++ {
		ya := y0 + float64(lv)*step
		yb := ya + step
		for side := 0; side < 4; side++ {
			cA := corners[side]
			cB := corners[(side+1)%4]
			msptAddStrut(m, cA[0], yb, cA[1], cB[0], yb, cB[1], braceR, 5)
			msptAddStrut(m, cA[0], ya, cA[1], cB[0], yb, cB[1], braceR*0.85, 5)
			msptAddStrut(m, cB[0], ya, cB[1], cA[0], yb, cA[1], braceR*0.85, 5)
		}
	}
}

// -----------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// -----------------------------------------------------------------------------

func msptMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func msptCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func msptTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	nx, ny, nz := msptCross3(bx-ax, by-ay, bz-az, cx-ax, cy-ay, cz-az)
	return msptNormalize3(nx, ny, nz)
}

func msptNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type msptRNG struct {
	state uint64
}

func msptNewRNG(seed int64) *msptRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &msptRNG{state: s}
}

func (r *msptRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msptRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func msptCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func msptCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{msptCleanZero(v[0]), msptCleanZero(v[1]), msptCleanZero(v[2])}
}

func msptIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msptParseHexRGBLinear(raw string) ([3]float64, error) {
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
		msptSRGBToLinear(float64(r) / 255.0),
		msptSRGBToLinear(float64(g) / 255.0),
		msptSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func msptSRGBToLinear(c float64) float64 {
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

func msptWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshspaceport-*.tmp")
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
