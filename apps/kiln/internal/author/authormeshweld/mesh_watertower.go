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
	mwtrDefaultPreset   = "rooftop"
	mwtrDefaultLadder   = true
	mwtrDefaultSegments = 24
	mwtrDefaultSeed     = int64(1)

	mwtrMinSegments = 8
	mwtrMaxSegments = 64
	mwtrMinLegs     = 3
	mwtrMaxLegs     = 16
	mwtrMaxBands    = 24
)

// MeshWatertowerPresets returns the supported procedural water tower preset names.
func MeshWatertowerPresets() []string {
	return []string{"rooftop", "municipal", "brick", "railway", "spheroid"}
}

// MeshWatertowerOptions configures BuildMeshWatertower and WriteMeshWatertowerGLB.
type MeshWatertowerOptions struct {
	Preset      string
	TankRadius  float64
	TankHeight  float64
	TowerHeight float64
	Legs        int
	Bands       int
	Ladder      bool
	Segments    int
	Seed        int64
	TankColor   string
	SteelColor  string
	RoofColor   string
	PipeColor   string
	BeaconColor string
}

// DefaultMeshWatertowerOptions returns the default procedural water tower generator options.
func DefaultMeshWatertowerOptions() MeshWatertowerOptions {
	return MeshWatertowerOptions{
		Preset:   mwtrDefaultPreset,
		Ladder:   mwtrDefaultLadder,
		Segments: mwtrDefaultSegments,
		Seed:     mwtrDefaultSeed,
	}
}

// MeshWatertowerReport summarizes a BuildMeshWatertower or WriteMeshWatertowerGLB run.
type MeshWatertowerReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	TankRadius  float64    `json:"tankRadius"`
	TankHeight  float64    `json:"tankHeight"`
	TowerHeight float64    `json:"towerHeight"`
	Legs        int        `json:"legs"`
	Bands       int        `json:"bands"`
	Ladder      bool       `json:"ladder"`
	Segments    int        `json:"segments"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mwtrPresetDefaults struct {
	tankRadius  float64
	tankHeight  float64
	towerHeight float64
	legs        int
	bands       int
	tankColor   string
	steelColor  string
	roofColor   string
	pipeColor   string
	beaconColor string
}

func mwtrDefaultsForPreset(preset string) (mwtrPresetDefaults, bool) {
	switch preset {
	case "rooftop":
		return mwtrPresetDefaults{
			tankRadius:  1.85,
			tankHeight:  3.60,
			towerHeight: 3.20,
			legs:        4,
			bands:       9,
			tankColor:   "#8b6543",
			steelColor:  "#484e54",
			roofColor:   "#3a3d40",
			pipeColor:   "#5a5652",
			beaconColor: "#ff2a1f",
		}, true
	case "municipal":
		return mwtrPresetDefaults{
			tankRadius:  3.40,
			tankHeight:  5.20,
			towerHeight: 12.00,
			legs:        6,
			bands:       4,
			tankColor:   "#b9c6cf",
			steelColor:  "#7c8a94",
			roofColor:   "#98a7b2",
			pipeColor:   "#62707a",
			beaconColor: "#ff2418",
		}, true
	case "brick":
		return mwtrPresetDefaults{
			tankRadius:  2.90,
			tankHeight:  4.20,
			towerHeight: 9.50,
			legs:        8,
			bands:       3,
			tankColor:   "#934736",
			steelColor:  "#7a5343",
			roofColor:   "#4d8c74",
			pipeColor:   "#3a3d42",
			beaconColor: "#ffbe55",
		}, true
	case "railway":
		return mwtrPresetDefaults{
			tankRadius:  2.30,
			tankHeight:  3.80,
			towerHeight: 4.40,
			legs:        4,
			bands:       8,
			tankColor:   "#7a5538",
			steelColor:  "#5c402a",
			roofColor:   "#4c3a2d",
			pipeColor:   "#393c40",
			beaconColor: "#ff9e2c",
		}, true
	case "spheroid":
		return mwtrPresetDefaults{
			tankRadius:  4.60,
			tankHeight:  5.40,
			towerHeight: 14.00,
			legs:        12,
			bands:       2,
			tankColor:   "#e9eef2",
			steelColor:  "#cfd9e2",
			roofColor:   "#1f62a6",
			pipeColor:   "#5b6978",
			beaconColor: "#ff2418",
		}, true
	default:
		return mwtrPresetDefaults{}, false
	}
}

type mwtrNormalizedOpts struct {
	preset      string
	tankRadius  float64
	tankHeight  float64
	towerHeight float64
	legs        int
	bands       int
	ladder      bool
	segments    int
	seed        int64
	tankColor   [3]float64
	steelColor  [3]float64
	roofColor   [3]float64
	pipeColor   [3]float64
	beaconColor [3]float64
}

func mwtrNormalizeOptions(opts MeshWatertowerOptions) (mwtrNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwtrDefaultPreset
	}
	defs, ok := mwtrDefaultsForPreset(preset)
	if !ok {
		return mwtrNormalizedOpts{}, fmt.Errorf("gen mesh watertower: unsupported preset %q (want %s)", opts.Preset, strings.Join(MeshWatertowerPresets(), ", "))
	}

	tankRadius := opts.TankRadius
	if tankRadius == 0 {
		tankRadius = defs.tankRadius
	}
	if !mwtrIsFinite(tankRadius) || tankRadius <= 0 {
		return mwtrNormalizedOpts{}, fmt.Errorf("gen mesh watertower: tank-radius must be finite and > 0, got %v", opts.TankRadius)
	}

	tankHeight := opts.TankHeight
	if tankHeight == 0 {
		tankHeight = defs.tankHeight
	}
	if !mwtrIsFinite(tankHeight) || tankHeight <= 0 {
		return mwtrNormalizedOpts{}, fmt.Errorf("gen mesh watertower: tank-height must be finite and > 0, got %v", opts.TankHeight)
	}

	towerHeight := opts.TowerHeight
	if towerHeight == 0 {
		towerHeight = defs.towerHeight
	}
	if !mwtrIsFinite(towerHeight) || towerHeight <= 0 {
		return mwtrNormalizedOpts{}, fmt.Errorf("gen mesh watertower: tower-height must be finite and > 0, got %v", opts.TowerHeight)
	}

	legs := opts.Legs
	if legs == 0 {
		legs = defs.legs
	}
	if legs < mwtrMinLegs || legs > mwtrMaxLegs {
		return mwtrNormalizedOpts{}, fmt.Errorf("gen mesh watertower: legs must be in [%d, %d], got %d", mwtrMinLegs, mwtrMaxLegs, opts.Legs)
	}

	bands := opts.Bands
	if bands == 0 {
		bands = defs.bands
	}
	if bands < 0 || bands > mwtrMaxBands {
		return mwtrNormalizedOpts{}, fmt.Errorf("gen mesh watertower: bands must be in [0, %d], got %d", mwtrMaxBands, opts.Bands)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mwtrDefaultSegments
	}
	if segments < mwtrMinSegments || segments > mwtrMaxSegments {
		return mwtrNormalizedOpts{}, fmt.Errorf("gen mesh watertower: segments must be in [%d, %d], got %d", mwtrMinSegments, mwtrMaxSegments, opts.Segments)
	}

	parseColor := func(name, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mwtrParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	tankColor, err := parseColor("tank-color", opts.TankColor, defs.tankColor)
	if err != nil {
		return mwtrNormalizedOpts{}, err
	}
	steelColor, err := parseColor("steel-color", opts.SteelColor, defs.steelColor)
	if err != nil {
		return mwtrNormalizedOpts{}, err
	}
	roofColor, err := parseColor("roof-color", opts.RoofColor, defs.roofColor)
	if err != nil {
		return mwtrNormalizedOpts{}, err
	}
	pipeColor, err := parseColor("pipe-color", opts.PipeColor, defs.pipeColor)
	if err != nil {
		return mwtrNormalizedOpts{}, err
	}
	beaconColor, err := parseColor("beacon-color", opts.BeaconColor, defs.beaconColor)
	if err != nil {
		return mwtrNormalizedOpts{}, err
	}

	return mwtrNormalizedOpts{
		preset:      preset,
		tankRadius:  tankRadius,
		tankHeight:  tankHeight,
		towerHeight: towerHeight,
		legs:        legs,
		bands:       bands,
		ladder:      opts.Ladder,
		segments:    segments,
		seed:        opts.Seed,
		tankColor:   tankColor,
		steelColor:  steelColor,
		roofColor:   roofColor,
		pipeColor:   pipeColor,
		beaconColor: beaconColor,
	}, nil
}

type mwtrMeshGroups struct {
	tank   *mwtrSubmesh
	steel  *mwtrSubmesh
	pipe   *mwtrSubmesh
	roof   *mwtrSubmesh
	beacon *mwtrSubmesh
}

// BuildMeshWatertower constructs a deterministic procedural water tower GLB model.
func BuildMeshWatertower(opts MeshWatertowerOptions) (*scenemodel.Built, MeshWatertowerReport, error) {
	cfg, err := mwtrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshWatertowerReport{}, err
	}

	g := &mwtrMeshGroups{
		tank:   &mwtrSubmesh{},
		steel:  &mwtrSubmesh{},
		pipe:   &mwtrSubmesh{},
		roof:   &mwtrSubmesh{},
		beacon: &mwtrSubmesh{},
	}
	rng := mwtrNewRNG(cfg.seed)

	switch cfg.preset {
	case "rooftop":
		mwtrBuildRooftop(cfg, rng, g)
	case "municipal":
		mwtrBuildMunicipal(cfg, rng, g)
	case "brick":
		mwtrBuildBrick(cfg, rng, g)
	case "railway":
		mwtrBuildRailway(cfg, rng, g)
	case "spheroid":
		mwtrBuildSpheroid(cfg, rng, g)
	}

	tankMat, steelMat, pipeMat, roofMat, beaconMat := mwtrBuildMaterials(cfg)

	type partSpec struct {
		mesh *mwtrSubmesh
		mat  scenemodel.Material
	}
	specs := []partSpec{
		{g.tank, tankMat},
		{g.steel, steelMat},
		{g.pipe, pipeMat},
		{g.roof, roofMat},
		{g.beacon, beaconMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sp.mesh.positions, sp.mesh.normals, sp.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("watertower")
	if err := root.AddChild(node); err != nil {
		return nil, MeshWatertowerReport{}, fmt.Errorf("gen mesh watertower: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"watertower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "watertower",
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

	rep := MeshWatertowerReport{
		Preset:      cfg.preset,
		TankRadius:  cfg.tankRadius,
		TankHeight:  cfg.tankHeight,
		TowerHeight: cfg.towerHeight,
		Legs:        cfg.legs,
		Bands:       cfg.bands,
		Ladder:      cfg.ladder,
		Segments:    cfg.segments,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mwtrCleanVec3(bMin),
		BoundsMax:   mwtrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshWatertowerGLB generates a procedural water tower model and writes it atomically to outPath.
func WriteMeshWatertowerGLB(outPath string, opts MeshWatertowerOptions) (MeshWatertowerReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshWatertowerReport{}, errors.New("gen mesh watertower: output path is required")
	}

	built, rep, err := BuildMeshWatertower(opts)
	if err != nil {
		return MeshWatertowerReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshWatertowerReport{}, fmt.Errorf("gen mesh watertower: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWatertowerReport{}, fmt.Errorf("gen mesh watertower: mkdir: %w", err)
	}
	if err := mwtrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWatertowerReport{}, fmt.Errorf("gen mesh watertower: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwtrBuildMaterials(cfg mwtrNormalizedOpts) (tank, steel, pipe, roof, beacon scenemodel.Material) {
	var (
		tankRough, tankMetal   float32 = 0.84, 0.00
		steelRough, steelMetal float32 = 0.54, 0.72
		pipeRough, pipeMetal   float32 = 0.50, 0.72
		roofRough, roofMetal   float32 = 0.76, 0.10
	)

	switch cfg.preset {
	case "rooftop":
		tankRough, tankMetal = 0.84, 0.00
		steelRough, steelMetal = 0.54, 0.74
		pipeRough, pipeMetal = 0.50, 0.68
		roofRough, roofMetal = 0.78, 0.08
	case "municipal":
		tankRough, tankMetal = 0.42, 0.56
		steelRough, steelMetal = 0.48, 0.76
		pipeRough, pipeMetal = 0.48, 0.72
		roofRough, roofMetal = 0.44, 0.60
	case "brick":
		tankRough, tankMetal = 0.86, 0.00
		steelRough, steelMetal = 0.84, 0.00
		pipeRough, pipeMetal = 0.48, 0.78
		roofRough, roofMetal = 0.44, 0.64
	case "railway":
		tankRough, tankMetal = 0.85, 0.00
		steelRough, steelMetal = 0.86, 0.00
		pipeRough, pipeMetal = 0.46, 0.78
		roofRough, roofMetal = 0.84, 0.00
	case "spheroid":
		tankRough, tankMetal = 0.30, 0.35
		steelRough, steelMetal = 0.36, 0.42
		pipeRough, pipeMetal = 0.42, 0.68
		roofRough, roofMetal = 0.32, 0.38
	}

	tank = scenemodel.Material{
		Name:        "watertower_tank",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: float32(cfg.tankColor[0]), Y: float32(cfg.tankColor[1]), Z: float32(cfg.tankColor[2]), W: 1},
		Roughness:   tankRough,
		Metallic:    tankMetal,
	}
	steel = scenemodel.Material{
		Name:      "watertower_structure",
		BaseColor: math3d.Vec4{X: float32(cfg.steelColor[0]), Y: float32(cfg.steelColor[1]), Z: float32(cfg.steelColor[2]), W: 1},
		Roughness: steelRough,
		Metallic:  steelMetal,
	}
	pipe = scenemodel.Material{
		Name:      "watertower_hardware",
		BaseColor: math3d.Vec4{X: float32(cfg.pipeColor[0]), Y: float32(cfg.pipeColor[1]), Z: float32(cfg.pipeColor[2]), W: 1},
		Roughness: pipeRough,
		Metallic:  pipeMetal,
	}
	roof = scenemodel.Material{
		Name:        "watertower_roof",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: float32(cfg.roofColor[0]), Y: float32(cfg.roofColor[1]), Z: float32(cfg.roofColor[2]), W: 1},
		Roughness:   roofRough,
		Metallic:    roofMetal,
	}
	beacon = scenemodel.Material{
		Name:      "watertower_beacon",
		BaseColor: math3d.Vec4{X: float32(cfg.beaconColor[0]), Y: float32(cfg.beaconColor[1]), Z: float32(cfg.beaconColor[2]), W: 1},
		Roughness: 0.16,
		Metallic:  0.05,
		Emissive: math3d.Vec3{
			X: float32(cfg.beaconColor[0] * 2.2),
			Y: float32(cfg.beaconColor[1] * 2.2),
			Z: float32(cfg.beaconColor[2] * 2.2),
		},
	}
	return tank, steel, pipe, roof, beacon
}

// ---------------------------------------------------------------------------
// Preset 1: rooftop — Iconic NYC cedar-stave rooftop water tower
// ---------------------------------------------------------------------------

func mwtrBuildRooftop(cfg mwtrNormalizedOpts, rng *mwtrRNG, g *mwtrMeshGroups) {
	R := cfg.tankRadius
	TH := cfg.tankHeight
	SH := cfg.towerHeight
	segs := cfg.segments
	legs := cfg.legs

	// Subtle deterministic stave & roof pitch variation.
	roofPitch := 0.56 + (rng.Float64()-0.5)*0.06
	staveCount := segs
	if staveCount < 16 {
		staveCount = 16
	}

	// Grounded concrete/steel bearing pads + vertical/slightly splayed I-beam leg frame.
	legTopR := R * 0.86
	legBotR := R * 0.98
	beamW := math.Max(0.14, R*0.095)
	beamD := math.Max(0.16, R*0.115)
	dunnageH := math.Max(0.24, R*0.16)
	tankBaseY := SH + dunnageH

	legTops := make([]mwtrVec3, legs)
	legBots := make([]mwtrVec3, legs)
	for i := 0; i < legs; i++ {
		a := math.Pi/float64(legs) + 2.0*math.Pi*float64(i)/float64(legs)
		ca, sa := math.Cos(a), math.Sin(a)
		// Grounded base plate at Y=0.
		padHalf := beamD * 1.15
		padH := math.Min(0.12, SH*0.06)
		mwtrAddBox(g.steel,
			mwtrVec3{legBotR*ca - padHalf, 0, legBotR*sa - padHalf},
			mwtrVec3{legBotR*ca + padHalf, padH, legBotR*sa + padHalf})

		legBots[i] = mwtrVec3{legBotR * ca, padH * 0.5, legBotR * sa}
		legTops[i] = mwtrVec3{legTopR * ca, SH, legTopR * sa}
		mwtrAddIBeam(g.steel, legBots[i], legTops[i], beamW, beamD)
	}

	// Horizontal ring beams & diagonal cross-bracing between adjacent legs.
	braceR := math.Max(0.03, R*0.022)
	tiers := 1
	if SH >= 4.2 {
		tiers = 2
	}
	for t := 0; t < tiers; t++ {
		f0 := float64(t) / float64(tiers)
		f1 := float64(t+1) / float64(tiers)
		for i := 0; i < legs; i++ {
			j := (i + 1) % legs
			a0 := mwtrLerp(legBots[i], legTops[i], f0)
			a1 := mwtrLerp(legBots[i], legTops[i], f1)
			b0 := mwtrLerp(legBots[j], legTops[j], f0)
			b1 := mwtrLerp(legBots[j], legTops[j], f1)
			// Top horizontal strut of tier.
			mwtrAddBeam(g.steel, a1, b1, beamW*0.75, beamD*0.75)
			// X-bracing diagonals.
			mwtrAddCylinder(g.steel, a0, b1, braceR, braceR, 6, 0, false, true, true)
			mwtrAddCylinder(g.steel, b0, a1, braceR, braceR, 6, 0, false, true, true)
		}
	}

	// Dunnage steel I-beam grillage supporting the wooden tank floor.
	chimeCount := 4
	for i := 0; i < chimeCount; i++ {
		frac := (float64(i)/float64(chimeCount-1) - 0.5) * 1.55
		zPos := frac * R
		halfSpan := math.Sqrt(math.Max(0.04, R*R*1.04-zPos*zPos))
		mwtrAddIBeam(g.steel,
			mwtrVec3{-halfSpan, SH + dunnageH*0.5, zPos},
			mwtrVec3{halfSpan, SH + dunnageH*0.5, zPos},
			beamW*0.85, dunnageH*0.90)
	}
	// Transverse support girders beneath grillage.
	for _, sign := range []float64{-0.55, 0.55} {
		xPos := sign * R
		halfSpan := math.Sqrt(math.Max(0.04, R*R*1.02-xPos*xPos))
		mwtrAddBeam(g.steel,
			mwtrVec3{xPos, SH - beamD*0.25, -halfSpan},
			mwtrVec3{xPos, SH - beamD*0.25, halfSpan},
			beamW*0.8, beamD*0.85)
	}

	// Cedar-stave cylindrical tank with subtle stave fluting and top/bottom chime rims.
	staveAmp := math.Min(0.025, R*0.012)
	tankProfile := []mwtrProfilePt{
		{y: tankBaseY, r: R * 0.99, fluted: true},
		{y: tankBaseY + 0.08*TH, r: R * 1.00, fluted: true},
		{y: tankBaseY + 0.50*TH, r: R * 0.995, fluted: true},
		{y: tankBaseY + 0.92*TH, r: R * 0.985, fluted: true},
		{y: tankBaseY + TH, r: R * 0.980, fluted: true},
	}
	mwtrAddLathe(g.tank, tankProfile, segs, staveCount, staveAmp, true, true)

	// Hydrostatic iron tension hoops (denser near tank bottom).
	hoopR := math.Max(0.018, R*0.012)
	for i := 0; i < cfg.bands; i++ {
		var u float64
		if cfg.bands == 1 {
			u = 0.5
		} else {
			t := float64(i) / float64(cfg.bands-1)
			// Quadratic distribution packs hoops tighter toward bottom.
			u = 0.06 + 0.88*(t*t*0.55+t*0.45)
		}
		y := tankBaseY + u*TH
		rAt := R*(1.00-0.02*u) + staveAmp + hoopR*0.6
		mwtrAddTorus(g.pipe, mwtrVec3{0, y, 0}, mwtrVec3{0, 1, 0}, rAt, hoopR, segs, 6)
		// Turnbuckle tension lug on alternating sides.
		lugAng := float64(i%2)*math.Pi + 0.35
		lx := (rAt + hoopR*1.4) * math.Cos(lugAng)
		lz := (rAt + hoopR*1.4) * math.Sin(lugAng)
		mwtrAddBox(g.pipe,
			mwtrVec3{lx - hoopR*1.5, y - hoopR*1.3, lz - hoopR*1.5},
			mwtrVec3{lx + hoopR*1.5, y + hoopR*1.3, lz + hoopR*1.5})
	}

	// Conical shingled roof with slight eaves overhang and stepped shingle rings.
	roofBaseY := tankBaseY + TH - 0.04
	roofApexY := roofBaseY + R*roofPitch
	eaveR := R * 1.13
	roofProfile := []mwtrProfilePt{
		{y: roofBaseY - 0.06, r: eaveR * 0.97},
		{y: roofBaseY, r: eaveR},
		{y: roofBaseY + 0.25*(roofApexY-roofBaseY), r: eaveR * 0.76},
		{y: roofBaseY + 0.50*(roofApexY-roofBaseY), r: eaveR * 0.52},
		{y: roofBaseY + 0.75*(roofApexY-roofBaseY), r: eaveR * 0.27},
		{y: roofApexY, r: 0.0},
	}
	mwtrAddLathe(g.roof, roofProfile, segs, 0, 0, true, false)

	// Finial spire and rooftop obstruction beacon.
	finialTop := roofApexY + math.Max(0.45, R*0.28)
	mwtrAddCylinder(g.roof, mwtrVec3{0, roofApexY - 0.08, 0}, mwtrVec3{0, finialTop, 0}, R*0.04, R*0.018, 10, 0, false, false, true)
	mwtrAddBeacon(g.pipe, g.beacon, mwtrVec3{0, finialTop, 0}, math.Max(0.09, R*0.055))

	// Central vertical insulated frost-box riser pipe from ground to tank underside.
	riserR := math.Max(0.18, R*0.13)
	mwtrAddCylinder(g.pipe, mwtrVec3{0, 0, 0}, mwtrVec3{0, tankBaseY + 0.05, 0}, riserR, riserR, 12, 0, false, true, false)
	// Flange collars along riser pipe.
	for _, frac := range []float64{0.04, 0.45, 0.85} {
		cy := frac * tankBaseY
		mwtrAddCylinder(g.pipe, mwtrVec3{0, cy, 0}, mwtrVec3{0, cy + 0.08, 0}, riserR*1.22, riserR*1.22, 12, 0, false, true, true)
	}

	// Caged steel access ladder on +X side climbing from ground to roof eave.
	if cfg.ladder {
		mwtrAddLadder(g.pipe, R*1.12, 0, 0.0, roofBaseY+0.15, math.Max(0.38, R*0.22), true, true)
	}
}

// ---------------------------------------------------------------------------
// Preset 2: municipal — Tall American small-town elevated steel tin-man tower
// ---------------------------------------------------------------------------

func mwtrBuildMunicipal(cfg mwtrNormalizedOpts, rng *mwtrRNG, g *mwtrMeshGroups) {
	R := cfg.tankRadius
	TH := cfg.tankHeight
	SH := cfg.towerHeight
	segs := cfg.segments
	legs := cfg.legs

	hemiDepth := R * 0.72
	tankCylBotY := SH + hemiDepth
	tankCylTopY := tankCylBotY + TH
	roofH := R * (0.48 + (rng.Float64()-0.5)*0.05)
	roofApexY := tankCylTopY + roofH

	// Hemispherical bottom + riveted cylindrical steel tank.
	profile := make([]mwtrProfilePt, 0, 16)
	hemiSteps := 7
	for i := 0; i <= hemiSteps; i++ {
		ang := -math.Pi/2.0 + (math.Pi/2.0)*float64(i)/float64(hemiSteps)
		r := R * math.Cos(ang)
		y := tankCylBotY + hemiDepth*math.Sin(ang)
		if i == 0 {
			r = 0
		}
		profile = append(profile, mwtrProfilePt{y: y, r: r})
	}
	profile = append(profile,
		mwtrProfilePt{y: tankCylBotY + TH*0.33, r: R},
		mwtrProfilePt{y: tankCylBotY + TH*0.66, r: R},
		mwtrProfilePt{y: tankCylTopY, r: R},
	)
	mwtrAddLathe(g.tank, profile, segs, 0, 0, false, true)

	// Riveted horizontal tank seam rings.
	seamR := math.Max(0.025, R*0.011)
	for i := 0; i < cfg.bands; i++ {
		u := float64(i+1) / float64(cfg.bands+1)
		y := tankCylBotY + u*TH
		mwtrAddTorus(g.pipe, mwtrVec3{0, y, 0}, mwtrVec3{0, 1, 0}, R+seamR*0.4, seamR, segs, 6)
	}

	// Conical steel roof with slight eaves and central ventilator dome.
	eaveR := R * 1.07
	roofProfile := []mwtrProfilePt{
		{y: tankCylTopY - 0.08, r: eaveR * 0.96},
		{y: tankCylTopY, r: eaveR},
		{y: tankCylTopY + roofH*0.5, r: eaveR * 0.52},
		{y: roofApexY, r: R * 0.08},
		{y: roofApexY + R*0.10, r: R * 0.12},
		{y: roofApexY + R*0.16, r: 0.0},
	}
	mwtrAddLathe(g.roof, roofProfile, segs, 0, 0, true, false)

	// Aviation warning beacon on mast above roof ventilator.
	mastTopY := roofApexY + R*0.16 + math.Max(0.75, R*0.26)
	mwtrAddCylinder(g.pipe, mwtrVec3{0, roofApexY + R*0.12, 0}, mwtrVec3{0, mastTopY, 0}, R*0.025, R*0.020, 8, 0, false, false, true)
	mwtrAddBeacon(g.pipe, g.beacon, mwtrVec3{0, mastTopY, 0}, math.Max(0.14, R*0.055))

	// Catwalk balcony ring with cantilever brackets and safety handrail around tank base.
	catInnerR := R * 0.99
	catOuterR := R * 1.24
	catY := tankCylBotY
	catThick := math.Max(0.09, R*0.03)
	mwtrAddAnnularRing(g.pipe, catY-catThick, catY, catInnerR, catOuterR, segs)

	// Catwalk handrail posts and double rail rings.
	railH := math.Max(1.05, R*0.32)
	railR := math.Max(0.025, R*0.010)
	mwtrAddTorus(g.pipe, mwtrVec3{0, catY + railH, 0}, mwtrVec3{0, 1, 0}, catOuterR-railR, railR, segs, 6)
	mwtrAddTorus(g.pipe, mwtrVec3{0, catY + railH*0.52, 0}, mwtrVec3{0, 1, 0}, catOuterR-railR, railR*0.8, segs, 6)

	postCount := legs * 2
	if postCount < 8 {
		postCount = 8
	}
	for i := 0; i < postCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(postCount)
		ca, sa := math.Cos(a), math.Sin(a)
		px := (catOuterR - railR) * ca
		pz := (catOuterR - railR) * sa
		mwtrAddCylinder(g.pipe, mwtrVec3{px, catY, pz}, mwtrVec3{px, catY + railH, pz}, railR*0.95, railR*0.95, 6, 0, false, false, true)
		// Under-catwalk triangular bracket.
		mwtrAddCylinder(g.steel,
			mwtrVec3{R * 0.94 * ca, catY - R*0.24, R * 0.94 * sa},
			mwtrVec3{(catOuterR - railR) * ca, catY - catThick, (catOuterR - railR) * sa},
			railR*1.4, railR*1.2, 6, 0, false, true, true)
	}

	// Central steel riser column grounded at Y=0.
	riserR := math.Max(0.45, R*0.19)
	mwtrAddCylinder(g.pipe, mwtrVec3{0, 0, 0}, mwtrVec3{0, SH + 0.15, 0}, riserR*1.12, riserR, segs, 0, false, true, false)
	// Base concrete/steel collar for central riser.
	mwtrAddCylinder(g.steel, mwtrVec3{0, 0, 0}, mwtrVec3{0, math.Min(0.65, SH*0.07), 0}, riserR*1.42, riserR*1.32, segs, 0, false, true, true)

	// Splayed angled steel legs with multi-tier horizontal struts and cross-bracing.
	legTopR := R * 1.02
	legBotR := R*1.02 + SH*0.14
	legR := math.Max(0.16, R*0.068)
	pierH := math.Min(0.55, SH*0.06)

	legBots := make([]mwtrVec3, legs)
	legTops := make([]mwtrVec3, legs)
	for i := 0; i < legs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(legs)
		ca, sa := math.Cos(a), math.Sin(a)
		// Concrete/steel pier footing grounded at Y=0.
		mwtrAddCylinder(g.steel,
			mwtrVec3{legBotR * ca, 0, legBotR * sa},
			mwtrVec3{legBotR * ca, pierH, legBotR * sa},
			legR*2.1, legR*1.7, 8, math.Pi/8.0, true, true, true)
		legBots[i] = mwtrVec3{legBotR * ca, pierH * 0.6, legBotR * sa}
		legTops[i] = mwtrVec3{legTopR * ca, tankCylBotY, legTopR * sa}
		mwtrAddCylinder(g.steel, legBots[i], legTops[i], legR, legR*0.92, 10, 0, false, false, true)
	}

	tiers := int(math.Round(SH / 4.0))
	if tiers < 2 {
		tiers = 2
	}
	if tiers > 4 {
		tiers = 4
	}
	strutR := legR * 0.56
	rodR := legR * 0.24
	for t := 0; t < tiers; t++ {
		f0 := float64(t) / float64(tiers)
		f1 := float64(t+1) / float64(tiers)
		for i := 0; i < legs; i++ {
			j := (i + 1) % legs
			a0 := mwtrLerp(legBots[i], legTops[i], f0)
			a1 := mwtrLerp(legBots[i], legTops[i], f1)
			b0 := mwtrLerp(legBots[j], legTops[j], f0)
			b1 := mwtrLerp(legBots[j], legTops[j], f1)
			// Horizontal ring strut.
			mwtrAddCylinder(g.steel, a1, b1, strutR, strutR, 8, 0, false, true, true)
			// X-bracing tension rods.
			mwtrAddCylinder(g.steel, a0, b1, rodR, rodR, 6, 0, false, true, true)
			mwtrAddCylinder(g.steel, b0, a1, rodR, rodR, 6, 0, false, true, true)
		}
	}

	// Sloped access ladder along leg 0 (+X side) up to catwalk + vertical tank ladder to roof.
	if cfg.ladder {
		lStart := mwtrVec3{legBots[0].x + legR*1.4, 0.05, legBots[0].z}
		lEnd := mwtrVec3{catOuterR + 0.08, catY, 0}
		mwtrAddSlopedLadder(g.pipe, lStart, lEnd, math.Max(0.42, R*0.14))
		mwtrAddLadder(g.pipe, catOuterR*0.95, 0, catY, tankCylTopY+0.15, math.Max(0.40, R*0.13), true, false)
	}
}

// ---------------------------------------------------------------------------
// Preset 3: brick — Historic 19th-century European octagonal masonry water tower
// ---------------------------------------------------------------------------

func mwtrBuildBrick(cfg mwtrNormalizedOpts, rng *mwtrRNG, g *mwtrMeshGroups) {
	R := cfg.tankRadius
	TH := cfg.tankHeight
	SH := cfg.towerHeight
	sides := 8
	if cfg.legs >= 6 && cfg.legs <= 12 {
		sides = cfg.legs
	}

	shaftBotR := R * 0.92
	shaftTopR := R * 0.78
	galleryR := R * 1.06
	corbelH := math.Min(1.25, SH*0.16)
	corbelStartY := SH - corbelH
	galleryBotY := SH
	galleryTopY := SH + TH
	roofH := R * (0.95 + (rng.Float64()-0.5)*0.08)
	roofApexY := galleryTopY + roofH

	// Stepped sandstone/brick plinth + tapering octagonal masonry shaft (grounded at Y=0).
	shaftProfile := []mwtrProfilePt{
		{y: 0.0, r: shaftBotR * 1.12},
		{y: math.Min(0.55, SH*0.07), r: shaftBotR * 1.12},
		{y: math.Min(0.75, SH*0.10), r: shaftBotR * 1.04},
		{y: math.Min(1.10, SH*0.14), r: shaftBotR},
		{y: corbelStartY, r: shaftTopR},
		// Corbelled brick transition flaring outward to support the protruding upper tank gallery.
		{y: corbelStartY + corbelH*0.35, r: shaftTopR * 1.08},
		{y: corbelStartY + corbelH*0.72, r: galleryR * 0.96},
		{y: galleryBotY, r: galleryR * 1.02},
	}
	mwtrAddLatheFlat(g.steel, shaftProfile, sides, true, true)

	// Corner masonry buttresses / pilasters & decorative arched corbel brackets around each corner.
	buttressW := math.Max(0.24, R*0.11)
	buttressStartY := math.Min(0.25, SH*0.04)
	for i := 0; i < sides; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(sides)
		ca, sa := math.Cos(a), math.Sin(a)
		// Corner buttress pier seated in the grounded plinth.
		mwtrAddBeam(g.steel,
			mwtrVec3{shaftBotR * 1.02 * ca, buttressStartY, shaftBotR * 1.02 * sa},
			mwtrVec3{shaftTopR * 1.02 * ca, corbelStartY, shaftTopR * 1.02 * sa},
			buttressW, buttressW*1.15)
		// Projecting corbel bracket supporting the overhanging gallery.
		mwtrAddBeam(g.steel,
			mwtrVec3{shaftTopR * 0.96 * ca, corbelStartY, shaftTopR * 0.96 * sa},
			mwtrVec3{galleryR * 1.01 * ca, galleryBotY, galleryR * 1.01 * sa},
			buttressW*0.85, buttressW*1.05)
	}

	// Arched brick corbel blind-arcade ribs between corners under the gallery overhang.
	for i := 0; i < sides; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(sides)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(sides)
		archSteps := 5
		for s := 0; s < archSteps; s++ {
			t0 := float64(s) / float64(archSteps)
			t1 := float64(s+1) / float64(archSteps)
			ang0 := a0 + (a1-a0)*t0
			ang1 := a0 + (a1-a0)*t1
			y0 := corbelStartY + corbelH*(0.35+0.55*math.Sin(math.Pi*t0))
			y1 := corbelStartY + corbelH*(0.35+0.55*math.Sin(math.Pi*t1))
			rArc := galleryR * 0.97
			mwtrAddBeam(g.tank,
				mwtrVec3{rArc * math.Cos(ang0), y0, rArc * math.Sin(ang0)},
				mwtrVec3{rArc * math.Cos(ang1), y1, rArc * math.Sin(ang1)},
				buttressW*0.55, buttressW*0.55)
		}
	}

	// Protruding upper octagonal brick tank gallery with cornice molding.
	galleryProfile := []mwtrProfilePt{
		{y: galleryBotY, r: galleryR},
		{y: galleryBotY + 0.10*TH, r: galleryR * 1.04},
		{y: galleryBotY + 0.14*TH, r: galleryR},
		{y: galleryTopY - 0.12*TH, r: galleryR},
		{y: galleryTopY - 0.06*TH, r: galleryR * 1.06},
		{y: galleryTopY, r: galleryR * 1.08},
	}
	mwtrAddLatheFlat(g.tank, galleryProfile, sides, true, true)

	// Stone stringcourse bands along shaft and gallery.
	for i := 0; i < cfg.bands; i++ {
		u := float64(i+1) / float64(cfg.bands+1)
		y := 1.1 + u*(corbelStartY-1.4)
		rAt := shaftBotR + (shaftTopR-shaftBotR)*(y/corbelStartY)
		mwtrAddLatheFlat(g.tank, []mwtrProfilePt{
			{y: y - 0.08, r: rAt * 1.05},
			{y: y + 0.08, r: rAt * 1.05},
		}, sides, true, true)
	}

	// Narrow vertical recessed/framed slit windows on each gallery face.
	for i := 0; i < sides; i++ {
		a := (float64(i) + 0.5) * 2.0 * math.Pi / float64(sides)
		ca, sa := math.Cos(a), math.Sin(a)
		wR := galleryR * math.Cos(math.Pi/float64(sides)) * 1.01
		wy0 := galleryBotY + TH*0.28
		wy1 := galleryBotY + TH*0.74
		mwtrAddBeam(g.pipe,
			mwtrVec3{wR * ca, wy0, wR * sa},
			mwtrVec3{wR * ca, wy1, wR * sa},
			R*0.12, R*0.07)
	}

	// Wrought-iron gallery walkway railing around the corbel ledge.
	railY := galleryBotY + 0.12*TH
	railH := math.Max(0.95, R*0.30)
	railR := galleryR * 1.07
	mwtrAddTorus(g.pipe, mwtrVec3{0, railY + railH, 0}, mwtrVec3{0, 1, 0}, railR, 0.032, sides, 6)
	for i := 0; i < sides; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(sides)
		ca, sa := math.Cos(a), math.Sin(a)
		mwtrAddCylinder(g.pipe,
			mwtrVec3{railR * ca, railY, railR * sa},
			mwtrVec3{railR * ca, railY + railH, railR * sa},
			0.03, 0.03, 6, 0, false, false, true)
	}

	// Copper-clad octagonal bell/spire roof + crowning lantern cupola.
	eaveR := galleryR * 1.15
	cupolaBotY := galleryTopY + roofH*0.76
	cupolaTopY := roofApexY + R*0.18
	roofProfile := []mwtrProfilePt{
		{y: galleryTopY - 0.06, r: eaveR * 0.96},
		{y: galleryTopY, r: eaveR},
		{y: galleryTopY + roofH*0.28, r: eaveR * 0.68},
		{y: galleryTopY + roofH*0.56, r: eaveR * 0.42},
		{y: cupolaBotY, r: R * 0.28},
	}
	mwtrAddLatheFlat(g.roof, roofProfile, sides, true, true)

	// Emissive cupola lantern core + copper spire cap.
	mwtrAddLatheFlat(g.beacon, []mwtrProfilePt{
		{y: cupolaBotY, r: R * 0.22},
		{y: cupolaBotY + R*0.34, r: R * 0.22},
	}, sides, true, true)
	mwtrAddLatheFlat(g.roof, []mwtrProfilePt{
		{y: cupolaBotY + R*0.32, r: R * 0.30},
		{y: cupolaTopY, r: R * 0.08},
		{y: cupolaTopY + R*0.35, r: 0.0},
	}, sides, true, false)

	// External iron overflow/drain pipe & optional maintenance ladder.
	pipeAng := math.Pi * 0.75
	pr := shaftBotR * 1.04
	mwtrAddCylinder(g.pipe,
		mwtrVec3{pr * math.Cos(pipeAng), 0.15, pr * math.Sin(pipeAng)},
		mwtrVec3{galleryR * 1.02 * math.Cos(pipeAng), galleryBotY + 0.1, galleryR * 1.02 * math.Sin(pipeAng)},
		0.09, 0.09, 8, 0, false, true, true)

	if cfg.ladder {
		mwtrAddLadder(g.pipe, shaftBotR*1.08, 0, 0.0, galleryBotY+0.2, math.Max(0.40, R*0.15), false, true)
	}
}

// ---------------------------------------------------------------------------
// Preset 4: railway — Wild West timber-trestle steam-locomotive water tank
// ---------------------------------------------------------------------------

func mwtrBuildRailway(cfg mwtrNormalizedOpts, rng *mwtrRNG, g *mwtrMeshGroups) {
	R := cfg.tankRadius
	TH := cfg.tankHeight
	SH := cfg.towerHeight
	segs := cfg.segments

	// Heavy timber trestle grid (outer ring of posts + 4 inner core posts) on stone footings.
	postSize := math.Max(0.22, R*0.115)
	footH := math.Min(0.32, SH*0.08)
	deckH := math.Max(0.34, R*0.16)
	tankBaseY := SH + deckH

	// Build outer trestle posts (cfg.legs around perimeter, plus 4 inner load-bearing posts).
	outerR := R * 0.96
	outerBots := make([]mwtrVec3, cfg.legs)
	outerTops := make([]mwtrVec3, cfg.legs)
	for i := 0; i < cfg.legs; i++ {
		a := math.Pi/float64(cfg.legs) + 2.0*math.Pi*float64(i)/float64(cfg.legs)
		ca, sa := math.Cos(a), math.Sin(a)
		// Stone footing pad at Y=0.
		fh := postSize * 0.85
		mwtrAddBox(g.pipe,
			mwtrVec3{outerR*ca - fh, 0, outerR*sa - fh},
			mwtrVec3{outerR*ca + fh, footH, outerR*sa + fh})
		outerBots[i] = mwtrVec3{outerR * ca, footH * 0.6, outerR * sa}
		outerTops[i] = mwtrVec3{outerR * 0.92 * ca, SH, outerR * 0.92 * sa}
		mwtrAddBeam(g.steel, outerBots[i], outerTops[i], postSize, postSize)
	}

	// 4 inner timber posts forming the frost-box core.
	innerOff := R * 0.38
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px, pz := sx*innerOff, sz*innerOff
			mwtrAddBox(g.pipe,
				mwtrVec3{px - postSize*0.7, 0, pz - postSize*0.7},
				mwtrVec3{px + postSize*0.7, footH, pz + postSize*0.7})
			mwtrAddBeam(g.steel,
				mwtrVec3{px, footH * 0.6, pz},
				mwtrVec3{px, SH, pz},
				postSize*0.92, postSize*0.92)
		}
	}

	// Heavy timber X-bracing & horizontal girt beams between outer trestle posts.
	braceW := postSize * 0.48
	for i := 0; i < cfg.legs; i++ {
		j := (i + 1) % cfg.legs
		aMid := mwtrLerp(outerBots[i], outerTops[i], 0.5)
		bMid := mwtrLerp(outerBots[j], outerTops[j], 0.5)
		mwtrAddBeam(g.steel, aMid, bMid, braceW*1.2, braceW*1.2)
		mwtrAddBeam(g.steel, outerTops[i], outerTops[j], postSize*0.9, postSize*0.9)
		mwtrAddBeam(g.steel, outerBots[i], bMid, braceW, braceW)
		mwtrAddBeam(g.steel, outerBots[j], aMid, braceW, braceW)
		mwtrAddBeam(g.steel, aMid, outerTops[j], braceW, braceW)
		mwtrAddBeam(g.steel, bMid, outerTops[i], braceW, braceW)
	}

	// Heavy timber floor joists & plank deck under the barrel.
	joistCount := 5
	for i := 0; i < joistCount; i++ {
		frac := (float64(i)/float64(joistCount-1) - 0.5) * 1.7
		zPos := frac * R
		halfSpan := math.Sqrt(math.Max(0.05, R*R*1.12-zPos*zPos))
		mwtrAddBeam(g.steel,
			mwtrVec3{-halfSpan, SH + deckH*0.5, zPos},
			mwtrVec3{halfSpan, SH + deckH*0.5, zPos},
			postSize*0.85, deckH*0.92)
	}

	// Central square timber frost-box housing the supply pipe.
	frostHalf := math.Max(0.28, R*0.16)
	mwtrAddBox(g.pipe,
		mwtrVec3{-frostHalf, 0, -frostHalf},
		mwtrVec3{frostHalf, tankBaseY, frostHalf})

	// Heavy wooden stave barrel tank (slight taper toward top).
	staveCount := segs
	if staveCount < 16 {
		staveCount = 16
	}
	staveAmp := math.Min(0.03, R*0.013)
	tankProfile := []mwtrProfilePt{
		{y: tankBaseY, r: R * 1.01, fluted: true},
		{y: tankBaseY + 0.15*TH, r: R * 1.00, fluted: true},
		{y: tankBaseY + 0.85*TH, r: R * 0.96, fluted: true},
		{y: tankBaseY + TH, r: R * 0.95, fluted: true},
	}
	mwtrAddLathe(g.tank, tankProfile, segs, staveCount, staveAmp, true, true)

	// Forged iron tension hoops packed tighter at the bottom.
	hoopR := math.Max(0.022, R*0.013)
	for i := 0; i < cfg.bands; i++ {
		var u float64
		if cfg.bands == 1 {
			u = 0.5
		} else {
			t := float64(i) / float64(cfg.bands-1)
			u = 0.05 + 0.89*(t*t*0.60+t*0.40)
		}
		y := tankBaseY + u*TH
		rAt := R*(1.01-0.06*u) + staveAmp + hoopR*0.6
		mwtrAddTorus(g.pipe, mwtrVec3{0, y, 0}, mwtrVec3{0, 1, 0}, rAt, hoopR, segs, 6)
	}

	// Broad conical wood-shingle roof with deep eaves and turned finial.
	roofBaseY := tankBaseY + TH - 0.05
	roofH := R * (0.58 + (rng.Float64()-0.5)*0.05)
	roofApexY := roofBaseY + roofH
	eaveR := R * 1.22
	roofProfile := []mwtrProfilePt{
		{y: roofBaseY - 0.08, r: eaveR * 0.97},
		{y: roofBaseY, r: eaveR},
		{y: roofBaseY + roofH*0.5, r: eaveR * 0.52},
		{y: roofApexY, r: 0.0},
	}
	mwtrAddLathe(g.roof, roofProfile, segs, 0, 0, true, false)
	mwtrAddCylinder(g.roof, mwtrVec3{0, roofApexY - 0.06, 0}, mwtrVec3{0, roofApexY + R*0.26, 0}, R*0.045, R*0.015, 8, 0, false, false, true)

	// Iconic hinged counterweighted iron steam-locomotive fill spout arm on +X side.
	spoutBaseY := tankBaseY + TH*0.22
	spoutLen := R * 1.15
	spoutR := math.Max(0.14, R*0.075)
	spoutPivot := mwtrVec3{R * 0.98, spoutBaseY, 0}
	// Raised ~38 degrees waiting for locomotive tender.
	spoutAngle := 0.65 + (rng.Float64()-0.5)*0.12
	spoutTip := mwtrVec3{
		spoutPivot.x + spoutLen*math.Cos(spoutAngle),
		spoutPivot.y + spoutLen*math.Sin(spoutAngle),
		0,
	}
	// Discharge elbow collar + tapered iron spout chute + hanging nozzle cuff.
	mwtrAddCylinder(g.pipe, mwtrVec3{R * 0.85, spoutBaseY, 0}, spoutPivot, spoutR*1.25, spoutR*1.15, 10, 0, false, false, true)
	mwtrAddCylinder(g.pipe, spoutPivot, spoutTip, spoutR, spoutR*0.72, 10, 0, false, true, true)
	mwtrAddCylinder(g.pipe, spoutTip, mwtrVec3{spoutTip.x + spoutR*0.35, spoutTip.y - spoutR*1.6, 0}, spoutR*0.70, spoutR*0.64, 10, 0, false, true, true)

	// Pulley post, counterweight cables, and cast-iron cylindrical counterweight on tank side.
	pulleyY := tankBaseY + TH*0.92
	pulleyPt := mwtrVec3{R * 1.12, pulleyY, 0}
	mwtrAddBeam(g.pipe, mwtrVec3{R * 0.92, pulleyY, 0}, pulleyPt, 0.08, 0.08)
	// Cable from spout tip to pulley and down to counterweight.
	mwtrAddCylinder(g.pipe, spoutTip, pulleyPt, 0.018, 0.018, 6, 0, false, true, true)
	cwY := tankBaseY + TH*0.42
	cwPt := mwtrVec3{R * 1.12, cwY, 0.28}
	mwtrAddCylinder(g.pipe, pulleyPt, cwPt, 0.018, 0.018, 6, 0, false, true, true)
	mwtrAddCylinder(g.pipe,
		mwtrVec3{cwPt.x, cwPt.y - 0.38, cwPt.z},
		mwtrVec3{cwPt.x, cwPt.y + 0.12, cwPt.z},
		spoutR*0.85, spoutR*0.85, 10, 0, false, true, true)

	// Emissive railway marker lantern mounted on the spout-side timber post.
	lanternPt := mwtrVec3{R * 1.14, SH + deckH*0.5, -R * 0.35}
	mwtrAddBeam(g.pipe, mwtrVec3{R * 0.85, lanternPt.y, lanternPt.z}, lanternPt, 0.06, 0.06)
	mwtrAddBeacon(g.pipe, g.beacon, mwtrVec3{lanternPt.x, lanternPt.y + 0.08, lanternPt.z}, math.Max(0.11, R*0.055))

	// Timber access ladder on -X side.
	if cfg.ladder {
		mwtrAddLadder(g.pipe, -R*1.08, 0, 0.0, roofBaseY+0.1, math.Max(0.42, R*0.18), false, true)
	}
}

// ---------------------------------------------------------------------------
// Preset 5: spheroid — Modern sleek municipal golf-ball/spheroid steel tower
// ---------------------------------------------------------------------------

func mwtrBuildSpheroid(cfg mwtrNormalizedOpts, rng *mwtrRNG, g *mwtrMeshGroups) {
	R := cfg.tankRadius
	TH := cfg.tankHeight
	SH := cfg.towerHeight
	segs := cfg.segments
	flutes := cfg.legs

	// Flared fluted pedestal shaft grounded at Y=0.
	pedBaseR := R * 0.56
	pedNeckR := R * 0.28
	pedTopR := R * 0.42
	fluteAmp := math.Min(0.08, pedNeckR*0.045)

	pedProfile := []mwtrProfilePt{
		{y: 0.0, r: pedBaseR * 1.06},
		{y: math.Min(0.55, SH*0.05), r: pedBaseR * 1.06},
		{y: math.Min(0.80, SH*0.08), r: pedBaseR},
		{y: SH * 0.16, r: pedBaseR * 0.78, fluted: true},
		{y: SH * 0.30, r: pedNeckR * 1.18, fluted: true},
		{y: SH * 0.50, r: pedNeckR, fluted: true},
		{y: SH * 0.74, r: pedNeckR * 1.02, fluted: true},
		{y: SH * 0.88, r: pedTopR * 0.88, fluted: true},
		{y: SH * 1.02, r: pedTopR * 1.12},
	}
	mwtrAddLathe(g.steel, pedProfile, segs, flutes, fluteAmp, true, false)

	// Base maintenance entry door frame on +Z face of pedestal.
	doorH := math.Min(2.2, SH*0.20)
	doorW := math.Min(1.15, pedBaseR*0.46)
	mwtrAddBox(g.pipe,
		mwtrVec3{-doorW * 0.5, 0.0, pedBaseR*0.86 - 0.12},
		mwtrVec3{doorW * 0.5, doorH, pedBaseR*1.04 + 0.08})

	// Spheroid / oblate golf-ball steel water tank.
	tankCenterY := SH + TH*0.50
	halfH := TH * 0.50
	sphereSteps := 18
	tankProfile := make([]mwtrProfilePt, 0, sphereSteps+1)
	for i := 0; i <= sphereSteps; i++ {
		ang := -math.Pi/2.0 + math.Pi*float64(i)/float64(sphereSteps)
		// Slightly fuller equator for classic municipal spheroid silhouette.
		cosA := math.Cos(ang)
		sinA := math.Sin(ang)
		r := R * math.Pow(math.Max(0, cosA), 0.90)
		y := tankCenterY + halfH*sinA
		if i == 0 {
			r = pedTopR * 0.92
		}
		if i == sphereSteps {
			r = 0
		}
		tankProfile = append(tankProfile, mwtrProfilePt{y: y, r: r})
	}
	mwtrAddLathe(g.tank, tankProfile, segs, 0, 0, false, false)

	// Sleek municipal blue equatorial accent band and crown cap (roof material).
	bandHalfH := TH * (0.085 + (rng.Float64()-0.5)*0.015)
	bandProfile := []mwtrProfilePt{
		{y: tankCenterY - bandHalfH, r: R * 1.006},
		{y: tankCenterY, r: R * 1.012},
		{y: tankCenterY + bandHalfH, r: R * 1.006},
	}
	mwtrAddLathe(g.roof, bandProfile, segs, 0, 0, false, false)

	// Additional optional trim rings controlled by cfg.bands.
	for i := 0; i < cfg.bands; i++ {
		sign := 1.0
		if i%2 == 1 {
			sign = -1.0
		}
		frac := 0.28 + 0.12*float64(i/2)
		if frac > 0.72 {
			frac = 0.72
		}
		ang := sign * frac * (math.Pi / 2.0)
		rAt := R*math.Pow(math.Cos(ang), 0.90) + 0.03
		yAt := tankCenterY + halfH*math.Sin(ang)
		mwtrAddTorus(g.pipe, mwtrVec3{0, yAt, 0}, mwtrVec3{0, 1, 0}, rAt, math.Max(0.028, R*0.008), segs, 6)
	}

	// Top roof hatch, ventilator cowl, safety handrail ring, and aviation warning beacon.
	roofTopY := tankCenterY + halfH
	crownR := R * 0.34
	mwtrAddLathe(g.roof, []mwtrProfilePt{
		{y: roofTopY - 0.18, r: crownR * 1.05},
		{y: roofTopY + 0.08, r: crownR},
		{y: roofTopY + 0.38, r: crownR * 0.55},
		{y: roofTopY + 0.52, r: 0.0},
	}, segs, 0, 0, false, false)

	// Roof inspection handrail circle.
	guardR := R * 0.44
	guardY := roofTopY - 0.24
	guardH := math.Max(1.0, R*0.24)
	mwtrAddTorus(g.pipe, mwtrVec3{0, guardY + guardH, 0}, mwtrVec3{0, 1, 0}, guardR, 0.03, segs, 6)
	mwtrAddTorus(g.pipe, mwtrVec3{0, guardY + guardH*0.5, 0}, mwtrVec3{0, 1, 0}, guardR, 0.024, segs, 6)
	for i := 0; i < 8; i++ {
		a := 2.0 * math.Pi * float64(i) / 8.0
		ca, sa := math.Cos(a), math.Sin(a)
		mwtrAddCylinder(g.pipe,
			mwtrVec3{guardR * ca, guardY, guardR * sa},
			mwtrVec3{guardR * ca, guardY + guardH, guardR * sa},
			0.028, 0.028, 6, 0, false, false, true)
	}

	// Aviation warning beacon on top mast.
	mastTopY := roofTopY + 0.52 + math.Max(0.85, R*0.22)
	mwtrAddCylinder(g.pipe, mwtrVec3{0, roofTopY + 0.40, 0}, mwtrVec3{0, mastTopY, 0}, 0.05, 0.035, 8, 0, false, false, true)
	mwtrAddBeacon(g.pipe, g.beacon, mwtrVec3{0, mastTopY, 0}, math.Max(0.16, R*0.048))

	// Optional exterior inspection ladder along pedestal neck.
	if cfg.ladder {
		mwtrAddLadder(g.pipe, pedNeckR*1.12+0.12, 0, SH*0.22, SH*0.92, math.Max(0.38, R*0.10), true, true)
	}
}

// ---------------------------------------------------------------------------
// Geometry primitives (all prefixed with mwtr)
// ---------------------------------------------------------------------------

type mwtrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mwtrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mwtrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mwtrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mwtrVec3 struct {
	x, y, z float64
}

func mwtrAdd(a, b mwtrVec3) mwtrVec3 { return mwtrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mwtrSub(a, b mwtrVec3) mwtrVec3 { return mwtrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mwtrScale(a mwtrVec3, s float64) mwtrVec3 { return mwtrVec3{a.x * s, a.y * s, a.z * s} }

func mwtrLerp(a, b mwtrVec3, t float64) mwtrVec3 {
	return mwtrVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mwtrCross(a, b mwtrVec3) mwtrVec3 {
	return mwtrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mwtrUnit(a mwtrVec3) mwtrVec3 {
	nx, ny, nz := mwtrNormalize3(a.x, a.y, a.z)
	return mwtrVec3{nx, ny, nz}
}

func mwtrOrthoBasis(axis mwtrVec3) (mwtrVec3, mwtrVec3, mwtrVec3) {
	w := mwtrUnit(axis)
	ref := mwtrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mwtrVec3{1, 0, 0}
	}
	u := mwtrUnit(mwtrCross(ref, w))
	v := mwtrUnit(mwtrCross(w, u))
	return u, v, w
}

type mwtrProfilePt struct {
	y      float64
	r      float64
	fluted bool
}

// mwtrAddLathe revolves a vertical profile around the Y axis with outward smooth normals and optional fluting.
func mwtrAddLathe(m *mwtrSubmesh, pts []mwtrProfilePt, segments int, fluteCount int, fluteAmp float64, capBottom, capTop bool) {
	mwtrAddLatheImpl(m, pts, segments, fluteCount, fluteAmp, false, capBottom, capTop)
}

// mwtrAddLatheFlat revolves a vertical profile around the Y axis with crisp flat-shaded polygonal facets.
func mwtrAddLatheFlat(m *mwtrSubmesh, pts []mwtrProfilePt, segments int, capBottom, capTop bool) {
	mwtrAddLatheImpl(m, pts, segments, 0, 0, true, capBottom, capTop)
}

func mwtrAddLatheImpl(m *mwtrSubmesh, pts []mwtrProfilePt, segments int, fluteCount int, fluteAmp float64, flatSides, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}

	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		totalArc += math.Hypot(pts[i].y-pts[i-1].y, pts[i].r-pts[i-1].r)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	evalRadius := func(pt mwtrProfilePt, theta float64) float64 {
		r := pt.r
		if pt.fluted && fluteCount > 0 && fluteAmp != 0 {
			r += fluteAmp * math.Cos(float64(fluteCount)*theta)
		}
		if r < 0 {
			r = 0
		}
		return r
	}

	for i := 0; i < len(pts)-1; i++ {
		p0 := pts[i]
		p1 := pts[i+1]
		dy := p1.y - p0.y
		dr := p1.r - p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < segments; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segments)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			r00 := evalRadius(p0, t0)
			r01 := evalRadius(p0, t1)
			r10 := evalRadius(p1, t0)
			r11 := evalRadius(p1, t1)

			var n0x, n0y, n0z, n1x, n1y, n1z float64
			if flatSides {
				tm := 0.5 * (t0 + t1)
				cm, sm := math.Cos(tm), math.Sin(tm)
				n0x, n0y, n0z = nr*cm, ny, nr*sm
				n1x, n1y, n1z = n0x, n0y, n0z
			} else {
				n0x, n0y, n0z = nr*c0, ny, nr*s0
				n1x, n1y, n1z = nr*c1, ny, nr*s1
				if (p0.fluted || p1.fluted) && fluteCount > 0 && fluteAmp != 0 {
					d0 := -float64(fluteCount) * fluteAmp * math.Sin(float64(fluteCount)*t0)
					d1 := -float64(fluteCount) * fluteAmp * math.Sin(float64(fluteCount)*t1)
					if r00 > 1e-6 {
						tang := d0 / r00
						n0x, n0y, n0z = mwtrNormalize3(nr*c0+tang*s0, ny, nr*s0-tang*c0)
					}
					if r01 > 1e-6 {
						tang := d1 / r01
						n1x, n1y, n1z = mwtrNormalize3(nr*c1+tang*s1, ny, nr*s1-tang*c1)
					}
				}
			}

			va := m.AddVertex(r00*c0, p0.y, r00*s0, n0x, n0y, n0z, u0, vCoords[i])
			vb := m.AddVertex(r01*c1, p0.y, r01*s1, n1x, n1y, n1z, u1, vCoords[i])
			vc := m.AddVertex(r11*c1, p1.y, r11*s1, n1x, n1y, n1z, u1, vCoords[i+1])
			vd := m.AddVertex(r10*c0, p1.y, r10*s0, n0x, n0y, n0z, u0, vCoords[i+1])

			if r00 > 1e-8 || r01 > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if r10 > 1e-8 || r11 > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		center := m.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			r := evalRadius(pts[0], t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(r*c, y0, r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		center := m.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			r := evalRadius(last, t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(r*c, y1, r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mwtrAddAnnularRing creates a horizontal flat ring deck between innerR and outerR from y0 to y1.
func mwtrAddAnnularRing(m *mwtrSubmesh, y0, y1, innerR, outerR float64, segs int) {
	if segs < 3 || outerR <= innerR || y1 <= y0 {
		return
	}
	// Outer wall.
	mwtrAddLathe(m, []mwtrProfilePt{{y: y0, r: outerR}, {y: y1, r: outerR}}, segs, 0, 0, false, false)
	// Top and bottom annular faces.
	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		// Top face (+Y).
		ta := m.AddVertex(innerR*c0, y1, innerR*s0, 0, 1, 0, u0, 0)
		tb := m.AddVertex(outerR*c0, y1, outerR*s0, 0, 1, 0, u0, 1)
		tc := m.AddVertex(outerR*c1, y1, outerR*s1, 0, 1, 0, u1, 1)
		td := m.AddVertex(innerR*c1, y1, innerR*s1, 0, 1, 0, u1, 0)
		m.AddTri(ta, td, tc)
		m.AddTri(ta, tc, tb)

		// Bottom face (-Y).
		ba := m.AddVertex(innerR*c0, y0, innerR*s0, 0, -1, 0, u0, 0)
		bb := m.AddVertex(outerR*c0, y0, outerR*s0, 0, -1, 0, u0, 1)
		bc := m.AddVertex(outerR*c1, y0, outerR*s1, 0, -1, 0, u1, 1)
		bd := m.AddVertex(innerR*c1, y0, innerR*s1, 0, -1, 0, u1, 0)
		m.AddTri(ba, bb, bc)
		m.AddTri(ba, bc, bd)
	}
}

// mwtrAddCylinder adds an oriented cylinder/frustum along p0 -> p1 with outward normals and UVs.
func mwtrAddCylinder(m *mwtrSubmesh, p0, p1 mwtrVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mwtrSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mwtrOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mwtrVec3, rad, angle float64) mwtrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mwtrAdd(base, mwtrAdd(mwtrScale(uAxis, rad*c), mwtrScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mwtrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mwtrAdd(mwtrScale(uAxis, c), mwtrScale(vAxis, s))
		return mwtrUnit(mwtrAdd(mwtrScale(radDir, nr), mwtrScale(wAxis, nw)))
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

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mwtrScale(wAxis, -1)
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

// mwtrAddTorus builds a closed torus ring centered at center with normal along axis.
func mwtrAddTorus(m *mwtrSubmesh, center, axis mwtrVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 4 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mwtrOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mwtrVec3, mwtrVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mwtrAdd(mwtrScale(uAxis, ca), mwtrScale(vAxis, sa))
		n := mwtrUnit(mwtrAdd(mwtrScale(radDir, cb), mwtrScale(wAxis, sb)))
		p := mwtrAdd(center, mwtrAdd(mwtrScale(radDir, majorR+minorR*cb), mwtrScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// mwtrAddBox adds an axis-aligned solid box from bMin to bMax with crisp outward face normals.
func mwtrAddBox(m *mwtrSubmesh, bMin, bMax mwtrVec3) {
	if bMax.x <= bMin.x || bMax.y <= bMin.y || bMax.z <= bMin.z {
		return
	}
	x0, y0, z0 := bMin.x, bMin.y, bMin.z
	x1, y1, z1 := bMax.x, bMax.y, bMax.z

	addFace := func(p0, p1, p2, p3 mwtrVec3, nx, ny, nz float64) {
		a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
		b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, 1, 0)
		c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, 1, 1)
		d := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, 1)
		m.AddTri(a, b, c)
		m.AddTri(a, c, d)
	}

	// +X, -X
	addFace(mwtrVec3{x1, y0, z1}, mwtrVec3{x1, y0, z0}, mwtrVec3{x1, y1, z0}, mwtrVec3{x1, y1, z1}, 1, 0, 0)
	addFace(mwtrVec3{x0, y0, z0}, mwtrVec3{x0, y0, z1}, mwtrVec3{x0, y1, z1}, mwtrVec3{x0, y1, z0}, -1, 0, 0)
	// +Y, -Y
	addFace(mwtrVec3{x0, y1, z1}, mwtrVec3{x1, y1, z1}, mwtrVec3{x1, y1, z0}, mwtrVec3{x0, y1, z0}, 0, 1, 0)
	addFace(mwtrVec3{x0, y0, z0}, mwtrVec3{x1, y0, z0}, mwtrVec3{x1, y0, z1}, mwtrVec3{x0, y0, z1}, 0, -1, 0)
	// +Z, -Z
	addFace(mwtrVec3{x0, y0, z1}, mwtrVec3{x1, y0, z1}, mwtrVec3{x1, y1, z1}, mwtrVec3{x0, y1, z1}, 0, 0, 1)
	addFace(mwtrVec3{x1, y0, z0}, mwtrVec3{x0, y0, z0}, mwtrVec3{x0, y1, z0}, mwtrVec3{x1, y1, z0}, 0, 0, -1)
}

// mwtrAddBeam adds an oriented rectangular structural beam between p0 and p1.
func mwtrAddBeam(m *mwtrSubmesh, p0, p1 mwtrVec3, width, depth float64) {
	axis := mwtrSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || width <= 0 || depth <= 0 {
		return
	}
	u, v, w := mwtrOrthoBasis(axis)
	hw := width * 0.5
	hd := depth * 0.5

	pt := func(base mwtrVec3, su, sv float64) mwtrVec3 {
		return mwtrAdd(base, mwtrAdd(mwtrScale(u, su*hw), mwtrScale(v, sv*hd)))
	}
	addFace := func(a, b, c, d, n mwtrVec3) {
		ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
		id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(ia, ib, ic)
		m.AddTri(ia, ic, id)
	}

	c000 := pt(p0, -1, -1)
	c100 := pt(p0, 1, -1)
	c110 := pt(p0, 1, 1)
	c010 := pt(p0, -1, 1)
	c001 := pt(p1, -1, -1)
	c101 := pt(p1, 1, -1)
	c111 := pt(p1, 1, 1)
	c011 := pt(p1, -1, 1)

	// +u, -u, +v, -v, +w, -w (all CCW outward since u x v = w).
	addFace(c100, c110, c111, c101, u)
	addFace(c010, c000, c001, c011, mwtrScale(u, -1))
	addFace(c110, c010, c011, c111, v)
	addFace(c000, c100, c101, c001, mwtrScale(v, -1))
	addFace(c001, c101, c111, c011, w)
	addFace(c010, c110, c100, c000, mwtrScale(w, -1))
}

// mwtrAddIBeam adds a three-piece steel I-beam (two flanges + central web) from p0 to p1.
func mwtrAddIBeam(m *mwtrSubmesh, p0, p1 mwtrVec3, width, depth float64) {
	axis := mwtrSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || width <= 0 || depth <= 0 {
		return
	}
	_, v, _ := mwtrOrthoBasis(axis)
	flangeThick := depth * 0.22
	webThick := width * 0.28
	offset := (depth - flangeThick) * 0.5

	// Central web.
	mwtrAddBeam(m, p0, p1, webThick, depth-flangeThick*0.8)
	// Two opposing flanges.
	mwtrAddBeam(m, mwtrAdd(p0, mwtrScale(v, offset)), mwtrAdd(p1, mwtrScale(v, offset)), width, flangeThick)
	mwtrAddBeam(m, mwtrAdd(p0, mwtrScale(v, -offset)), mwtrAdd(p1, mwtrScale(v, -offset)), width, flangeThick)
}

// mwtrAddLadder builds a vertical ladder at (x, z) from y0 to y1 with optional OSHA safety cage.
func mwtrAddLadder(m *mwtrSubmesh, x, z, y0, y1, width float64, withCage, withBrackets bool) {
	if y1 <= y0+0.2 || width <= 0 {
		return
	}
	halfW := width * 0.5
	railR := math.Max(0.020, width*0.055)
	rungR := railR * 0.72

	// Twin vertical side rails.
	mwtrAddCylinder(m, mwtrVec3{x, y0, z - halfW}, mwtrVec3{x, y1, z - halfW}, railR, railR, 6, 0, false, true, true)
	mwtrAddCylinder(m, mwtrVec3{x, y0, z + halfW}, mwtrVec3{x, y1, z + halfW}, railR, railR, 6, 0, false, true, true)

	// Rungs spaced ~0.34m apart.
	rungStep := 0.34
	for y := y0 + 0.28; y < y1-0.12; y += rungStep {
		mwtrAddCylinder(m, mwtrVec3{x, y, z - halfW}, mwtrVec3{x, y, z + halfW}, rungR, rungR, 6, 0, false, true, true)
	}

	// Stand-off mounting brackets toward the tower center.
	if withBrackets {
		dirX := -1.0
		if x < 0 {
			dirX = 1.0
		}
		bracketLen := math.Max(0.18, width*0.45)
		for y := y0 + 0.8; y < y1-0.3; y += 1.6 {
			mwtrAddCylinder(m, mwtrVec3{x, y, z - halfW}, mwtrVec3{x + dirX*bracketLen, y, z - halfW}, rungR, rungR, 6, 0, false, true, true)
			mwtrAddCylinder(m, mwtrVec3{x, y, z + halfW}, mwtrVec3{x + dirX*bracketLen, y, z + halfW}, rungR, rungR, 6, 0, false, true, true)
		}
	}

	// Safety cage hoops starting above head height (2.1m above bottom).
	if withCage && y1-y0 > 2.4 {
		dirOut := 1.0
		if x < 0 {
			dirOut = -1.0
		}
		cageR := halfW * 1.45
		cageCenterX := x + dirOut*cageR*0.72
		cageStartY := y0 + 2.1
		hoopR := railR * 0.65
		for y := cageStartY; y <= y1-0.15; y += 1.15 {
			mwtrAddTorus(m, mwtrVec3{cageCenterX, y, z}, mwtrVec3{0, 1, 0}, cageR, hoopR, 12, 5)
		}
		// 3 vertical cage guard bars along the outer arc.
		for _, ang := range []float64{-0.75, 0.0, 0.75} {
			gx := cageCenterX + dirOut*cageR*math.Cos(ang)
			gz := z + cageR*math.Sin(ang)
			mwtrAddCylinder(m, mwtrVec3{gx, cageStartY, gz}, mwtrVec3{gx, y1 - 0.15, gz}, hoopR, hoopR, 5, 0, false, true, true)
		}
	}
}

// mwtrAddSlopedLadder builds an angled steel ladder between p0 and p1 (side rails spaced along Z).
func mwtrAddSlopedLadder(m *mwtrSubmesh, p0, p1 mwtrVec3, width float64) {
	axis := mwtrSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 0.3 || width <= 0 {
		return
	}
	halfW := width * 0.5
	railR := math.Max(0.022, width*0.055)
	rungR := railR * 0.72

	mwtrAddCylinder(m, mwtrVec3{p0.x, p0.y, p0.z - halfW}, mwtrVec3{p1.x, p1.y, p1.z - halfW}, railR, railR, 6, 0, false, true, true)
	mwtrAddCylinder(m, mwtrVec3{p0.x, p0.y, p0.z + halfW}, mwtrVec3{p1.x, p1.y, p1.z + halfW}, railR, railR, 6, 0, false, true, true)

	rungs := int(length / 0.36)
	if rungs < 3 {
		rungs = 3
	}
	for i := 1; i < rungs; i++ {
		t := float64(i) / float64(rungs)
		pt := mwtrLerp(p0, p1, t)
		mwtrAddCylinder(m, mwtrVec3{pt.x, pt.y, pt.z - halfW}, mwtrVec3{pt.x, pt.y, pt.z + halfW}, rungR, rungR, 6, 0, false, true, true)
	}
}

// mwtrAddBeacon builds a metallic beacon socket + emissive warning dome at basePos.
func mwtrAddBeacon(pipe, beacon *mwtrSubmesh, basePos mwtrVec3, radius float64) {
	mwtrAddCylinder(pipe,
		mwtrVec3{basePos.x, basePos.y - radius*0.25, basePos.z},
		mwtrVec3{basePos.x, basePos.y + radius*0.35, basePos.z},
		radius*1.15, radius*1.05, 10, 0, false, true, true)

	// Emissive glass beacon dome.
	domePts := []mwtrProfilePt{
		{y: 0.0, r: radius * 0.88},
		{y: radius * 0.65, r: radius * 0.92},
		{y: radius * 1.15, r: radius * 0.72},
		{y: radius * 1.48, r: radius * 0.36},
		{y: radius * 1.62, r: 0.0},
	}
	// Translate dome profile to basePos.
	yOff := basePos.y + radius*0.32
	for i := range domePts {
		domePts[i].y += yOff
	}
	if basePos.x == 0 && basePos.z == 0 {
		mwtrAddLathe(beacon, domePts, 12, 0, 0, false, false)
	} else {
		// Build shifted beacon dome using oriented frustum stack.
		for i := 0; i < len(domePts)-1; i++ {
			mwtrAddCylinder(beacon,
				mwtrVec3{basePos.x, domePts[i].y, basePos.z},
				mwtrVec3{basePos.x, domePts[i+1].y, basePos.z},
				domePts[i].r, domePts[i+1].r, 10, 0, false, i == 0, false)
		}
	}
}

// ---------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mwtrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mwtrRNG struct {
	state uint64
}

func mwtrNewRNG(seed int64) *mwtrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwtrRNG{state: s}
}

func (r *mwtrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwtrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mwtrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwtrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwtrCleanZero(v[0]), mwtrCleanZero(v[1]), mwtrCleanZero(v[2])}
}

func mwtrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwtrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mwtrSRGBToLinear(float64(r) / 255.0),
		mwtrSRGBToLinear(float64(g) / 255.0),
		mwtrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mwtrSRGBToLinear(c float64) float64 {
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

func mwtrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwatertower-*.tmp")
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
