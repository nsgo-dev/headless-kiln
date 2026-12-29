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
	mvlcDefaultPreset       = "stratovolcano"
	mvlcDefaultBaseRadius   = 20.0
	mvlcDefaultHeight       = 12.0
	mvlcDefaultCraterRadius = 3.6
	mvlcDefaultCraterDepth  = 2.8
	mvlcDefaultLavaFlows    = 4
	mvlcDefaultRings        = 28
	mvlcDefaultSegments     = 48
	mvlcDefaultRoughnessAmp = 0.65
	mvlcDefaultSeed         = int64(1)
	mvlcDefaultRockColor    = "#2b292c"
	mvlcDefaultAshColor     = "#4a4648"
	mvlcDefaultLavaColor    = "#ff4d12"
	mvlcDefaultWaterColor   = "#144a66"

	mvlcMinRings    = 6
	mvlcMaxRings    = 128
	mvlcMinSegments = 12
	mvlcMaxSegments = 128
	mvlcMaxFlows    = 16
)

// MeshVolcanoOptions configures BuildMeshVolcano and WriteMeshVolcanoGLB.
type MeshVolcanoOptions struct {
	Preset       string
	BaseRadius   float64
	Height       float64
	CraterRadius float64
	CraterDepth  float64
	LavaFlows    int
	Rings        int
	Segments     int
	RoughnessAmp float64
	Seed         int64
	RockColor    string
	AshColor     string
	LavaColor    string
	WaterColor   string
}

// DefaultMeshVolcanoOptions returns the default procedural volcano terrain generator options.
func DefaultMeshVolcanoOptions() MeshVolcanoOptions {
	return MeshVolcanoOptions{
		Preset:       mvlcDefaultPreset,
		BaseRadius:   mvlcDefaultBaseRadius,
		Height:       mvlcDefaultHeight,
		CraterRadius: mvlcDefaultCraterRadius,
		CraterDepth:  mvlcDefaultCraterDepth,
		LavaFlows:    mvlcDefaultLavaFlows,
		Rings:        mvlcDefaultRings,
		Segments:     mvlcDefaultSegments,
		RoughnessAmp: mvlcDefaultRoughnessAmp,
		Seed:         mvlcDefaultSeed,
		RockColor:    mvlcDefaultRockColor,
		AshColor:     mvlcDefaultAshColor,
		LavaColor:    mvlcDefaultLavaColor,
		WaterColor:   mvlcDefaultWaterColor,
	}
}

// MeshVolcanoReport summarizes a BuildMeshVolcano or WriteMeshVolcanoGLB run.
type MeshVolcanoReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	BaseRadius   float64    `json:"baseRadius"`
	Height       float64    `json:"height"`
	CraterRadius float64    `json:"craterRadius"`
	CraterDepth  float64    `json:"craterDepth"`
	LavaFlows    int        `json:"lavaFlows"`
	Rings        int        `json:"rings"`
	Segments     int        `json:"segments"`
	RoughnessAmp float64    `json:"roughnessAmp"`
	Seed         int64      `json:"seed"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mvlcNormalizedOpts struct {
	preset       string
	baseRadius   float64
	height       float64
	craterRadius float64
	craterDepth  float64
	lavaFlows    int
	rings        int
	segments     int
	roughnessAmp float64
	seed         int64
	rockColor    [3]float64
	ashColor     [3]float64
	lavaColor    [3]float64
	waterColor   [3]float64
}

func mvlcNormalizeOptions(opts MeshVolcanoOptions) (mvlcNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mvlcDefaultPreset
	}
	switch preset {
	case "stratovolcano", "active", "shield", "island", "obsidian":
	default:
		return mvlcNormalizedOpts{}, fmt.Errorf("gen mesh volcano: unsupported preset %q (want stratovolcano, active, shield, island, or obsidian)", opts.Preset)
	}

	if !mvlcIsFinite(opts.BaseRadius) || opts.BaseRadius <= 0 {
		return mvlcNormalizedOpts{}, fmt.Errorf("gen mesh volcano: base-radius must be finite and > 0, got %v", opts.BaseRadius)
	}
	if !mvlcIsFinite(opts.Height) || opts.Height <= 0 {
		return mvlcNormalizedOpts{}, fmt.Errorf("gen mesh volcano: height must be finite and > 0, got %v", opts.Height)
	}
	if !mvlcIsFinite(opts.CraterRadius) || opts.CraterRadius <= 0 || opts.CraterRadius >= opts.BaseRadius {
		return mvlcNormalizedOpts{}, fmt.Errorf("gen mesh volcano: crater-radius must be finite and in (0, base-radius), got %v (base-radius=%v)", opts.CraterRadius, opts.BaseRadius)
	}
	if !mvlcIsFinite(opts.CraterDepth) || opts.CraterDepth < 0 || opts.CraterDepth >= opts.Height {
		return mvlcNormalizedOpts{}, fmt.Errorf("gen mesh volcano: crater-depth must be finite and in [0, height), got %v (height=%v)", opts.CraterDepth, opts.Height)
	}
	if opts.LavaFlows < 0 || opts.LavaFlows > mvlcMaxFlows {
		return mvlcNormalizedOpts{}, fmt.Errorf("gen mesh volcano: lava-flows must be in [0, %d], got %d", mvlcMaxFlows, opts.LavaFlows)
	}
	if opts.Rings < mvlcMinRings || opts.Rings > mvlcMaxRings {
		return mvlcNormalizedOpts{}, fmt.Errorf("gen mesh volcano: rings must be in [%d, %d], got %d", mvlcMinRings, mvlcMaxRings, opts.Rings)
	}
	if opts.Segments < mvlcMinSegments || opts.Segments > mvlcMaxSegments {
		return mvlcNormalizedOpts{}, fmt.Errorf("gen mesh volcano: segments must be in [%d, %d], got %d", mvlcMinSegments, mvlcMaxSegments, opts.Segments)
	}
	if !mvlcIsFinite(opts.RoughnessAmp) || opts.RoughnessAmp < 0 {
		return mvlcNormalizedOpts{}, fmt.Errorf("gen mesh volcano: roughness-amp must be finite and >= 0, got %v", opts.RoughnessAmp)
	}

	rockColor, err := mvlcParseColorOrDefault(opts.RockColor, mvlcDefaultRockColor)
	if err != nil {
		return mvlcNormalizedOpts{}, diag.Usagef("-rock-color: %v", err)
	}
	ashColor, err := mvlcParseColorOrDefault(opts.AshColor, mvlcDefaultAshColor)
	if err != nil {
		return mvlcNormalizedOpts{}, diag.Usagef("-ash-color: %v", err)
	}
	lavaColor, err := mvlcParseColorOrDefault(opts.LavaColor, mvlcDefaultLavaColor)
	if err != nil {
		return mvlcNormalizedOpts{}, diag.Usagef("-lava-color: %v", err)
	}
	waterColor, err := mvlcParseColorOrDefault(opts.WaterColor, mvlcDefaultWaterColor)
	if err != nil {
		return mvlcNormalizedOpts{}, diag.Usagef("-water-color: %v", err)
	}

	return mvlcNormalizedOpts{
		preset:       preset,
		baseRadius:   opts.BaseRadius,
		height:       opts.Height,
		craterRadius: opts.CraterRadius,
		craterDepth:  opts.CraterDepth,
		lavaFlows:    opts.LavaFlows,
		rings:        opts.Rings,
		segments:     opts.Segments,
		roughnessAmp: opts.RoughnessAmp,
		seed:         opts.Seed,
		rockColor:    rockColor,
		ashColor:     ashColor,
		lavaColor:    lavaColor,
		waterColor:   waterColor,
	}, nil
}

type mvlcSlot int

const (
	mvlcSlotRock mvlcSlot = iota
	mvlcSlotAsh
	mvlcSlotLava
	mvlcSlotWater
	mvlcSlotObsidian
	mvlcSlotCount
)

type mvlcFlowPath struct {
	baseAngle float64
	wiggleAmp float64
	wiggleFrq float64
	phase     float64
	widthRad  float64
	reachFrac float64
}

type mvlcField struct {
	cfg          mvlcNormalizedOpts
	effCraterR   float64
	effCraterD   float64
	lavaPoolY    float64
	flows        []mvlcFlowPath
	breachAngles []float64
	breachWidths []float64
	ridgeCount   float64
	ridgePhase   float64
	noiseOffsetX float64
	noiseOffsetZ float64
}

func mvlcNewField(cfg mvlcNormalizedOpts, rng *mvlcRNG) *mvlcField {
	f := &mvlcField{
		cfg:          cfg,
		effCraterR:   cfg.craterRadius,
		effCraterD:   cfg.craterDepth,
		ridgePhase:   rng.NextFloat64() * math.Pi * 2.0,
		noiseOffsetX: (rng.NextFloat64()*2.0 - 1.0) * 37.0,
		noiseOffsetZ: (rng.NextFloat64()*2.0 - 1.0) * 37.0,
	}

	switch cfg.preset {
	case "stratovolcano":
		f.ridgeCount = 9.0 + float64(rng.nextIntn(5))
	case "active":
		f.ridgeCount = 8.0 + float64(rng.nextIntn(5))
	case "shield":
		// Shield volcano features a broader sunken pit caldera.
		minShieldR := cfg.baseRadius * 0.30
		if f.effCraterR < minShieldR {
			f.effCraterR = math.Min(minShieldR, cfg.baseRadius*0.60)
		}
		f.ridgeCount = 6.0 + float64(rng.nextIntn(4))
	case "island":
		// Oceanic volcanic cone rises from a dark basalt shore apron inside baseRadius.
		f.effCraterR = math.Min(cfg.craterRadius, cfg.baseRadius*0.35)
		f.ridgeCount = 10.0 + float64(rng.nextIntn(5))
	case "obsidian":
		// Sharp faceted obsidian spire ridge with narrow vent.
		f.effCraterR = math.Min(cfg.craterRadius, cfg.baseRadius*0.32)
		f.ridgeCount = 7.0 + float64(rng.nextIntn(4))
	}

	// Compute summit lava pool elevation inside the crater.
	craterFloorY := cfg.height - f.effCraterD
	if craterFloorY < 0.25 {
		craterFloorY = 0.25
	}
	f.lavaPoolY = craterFloorY + math.Max(0.18, f.effCraterD*0.26)
	if f.lavaPoolY > cfg.height-0.15 {
		f.lavaPoolY = math.Max(0.2, cfg.height-0.15)
	}

	// Deterministic lava flow paths and rim breaches.
	flowCount := cfg.lavaFlows
	if flowCount > 0 {
		f.flows = make([]mvlcFlowPath, flowCount)
		baseStep := (math.Pi * 2.0) / float64(flowCount)
		startAngle := rng.NextFloat64() * math.Pi * 2.0
		for i := 0; i < flowCount; i++ {
			ang := startAngle + float64(i)*baseStep + (rng.NextFloat64()-0.5)*baseStep*0.42
			reach := 0.84 + rng.NextFloat64()*0.13
			width := 0.065 + rng.NextFloat64()*0.035
			if cfg.preset == "active" {
				reach = 0.90 + rng.NextFloat64()*0.09
				width = 0.085 + rng.NextFloat64()*0.04
			} else if cfg.preset == "shield" {
				reach = 0.78 + rng.NextFloat64()*0.16
				width = 0.055 + rng.NextFloat64()*0.03
			} else if cfg.preset == "island" {
				reach = 0.72 + rng.NextFloat64()*0.14
				width = 0.06 + rng.NextFloat64()*0.03
			} else if cfg.preset == "obsidian" {
				reach = 0.80 + rng.NextFloat64()*0.15
				width = 0.045 + rng.NextFloat64()*0.025
			}
			f.flows[i] = mvlcFlowPath{
				baseAngle: ang,
				wiggleAmp: 0.12 + rng.NextFloat64()*0.14,
				wiggleFrq: 1.8 + rng.NextFloat64()*1.4,
				phase:     rng.NextFloat64() * math.Pi * 2.0,
				widthRad:  width,
				reachFrac: reach,
			}
		}
	}

	// Crater rim breaches align with the primary flows (or 2 synthetic breaches if flows==0).
	breachCount := 2
	if len(f.flows) > 0 {
		breachCount = len(f.flows)
		if breachCount > 3 {
			breachCount = 3
		}
	}
	f.breachAngles = make([]float64, breachCount)
	f.breachWidths = make([]float64, breachCount)
	for i := 0; i < breachCount; i++ {
		if i < len(f.flows) {
			f.breachAngles[i] = f.flows[i].baseAngle
		} else {
			f.breachAngles[i] = rng.NextFloat64() * math.Pi * 2.0
		}
		f.breachWidths[i] = 0.24 + rng.NextFloat64()*0.18
	}

	return f
}

// flowCenterAngle returns the meandering angular center of flow fp at normalized radial distance u in [0, 1].
func (fp mvlcFlowPath) centerAngle(u float64) float64 {
	return fp.baseAngle + fp.wiggleAmp*math.Sin(u*fp.wiggleFrq*math.Pi*2.0+fp.phase)*mvlcSmoothstep(0.0, 0.35, u)
}

// flowChannelFactor returns [0, 1] strength of radial lava gully carving at (r, theta).
func (f *mvlcField) flowChannelFactor(r, theta float64) float64 {
	if len(f.flows) == 0 || r < f.effCraterR*0.82 {
		return 0.0
	}
	u := (r - f.effCraterR) / math.Max(1e-6, f.cfg.baseRadius-f.effCraterR)
	if u < 0 {
		u = 0
	}
	best := 0.0
	for _, fp := range f.flows {
		if u > fp.reachFrac+0.06 {
			continue
		}
		cAng := fp.centerAngle(u)
		dAng := math.Abs(mvlcWrapAngle(theta - cAng))
		halfW := fp.widthRad * (1.0 - 0.25*u)
		if dAng < halfW*1.8 {
			t := dAng / (halfW * 1.8)
			g := math.Exp(-t * t * 3.5)
			fade := 1.0 - mvlcSmoothstep(fp.reachFrac-0.08, fp.reachFrac+0.04, u)
			val := g * fade
			if val > best {
				best = val
			}
		}
	}
	return best
}

// rimHeightAt returns the jagged, breached crater rim height at angle theta.
func (f *mvlcField) rimHeightAt(theta float64) float64 {
	H := f.cfg.height
	amp := f.cfg.roughnessAmp

	// Jagged rim silhouette.
	cx := math.Cos(theta)*2.2 + f.noiseOffsetX
	cz := math.Sin(theta)*2.2 + f.noiseOffsetZ
	jagged := mvlcFBM2D(cx, cz, 4, f.cfg.seed+11) * 2.0 // [-1, 1] approx

	rimScale := 0.55
	switch f.cfg.preset {
	case "stratovolcano":
		rimScale = 0.72
	case "active":
		rimScale = 0.65
	case "shield":
		rimScale = 0.22
	case "island":
		rimScale = 0.50
	case "obsidian":
		rimScale = 1.05
	}

	h := H + jagged*amp*rimScale

	// Apply rim breach notches.
	breachDepth := math.Min(f.effCraterD*0.55, H*0.18)
	if f.cfg.preset == "shield" {
		breachDepth *= 0.35
	} else if f.cfg.preset == "obsidian" {
		breachDepth *= 0.85
	}
	for i, bAng := range f.breachAngles {
		d := math.Abs(mvlcWrapAngle(theta - bAng))
		w := f.breachWidths[i]
		if d < w {
			t := d / w
			notch := 0.5 * (1.0 + math.Cos(t*math.Pi))
			h -= breachDepth * notch
		}
	}

	minRim := math.Max(0.4, H-f.effCraterD*0.65)
	if h < minRim {
		h = minRim
	}
	return h
}

// evalHeight returns the terrain elevation Y at polar coordinates (r, theta).
func (f *mvlcField) evalHeight(r, theta float64) float64 {
	R := f.cfg.baseRadius
	cr := f.effCraterR
	H := f.cfg.height
	amp := f.cfg.roughnessAmp

	if r >= R {
		return 0.0
	}

	x := r * math.Cos(theta)
	z := r * math.Sin(theta)
	nx := x/math.Max(1.0, R)*3.4 + f.noiseOffsetX
	nz := z/math.Max(1.0, R)*3.4 + f.noiseOffsetZ
	nFine := mvlcFBM2D(nx, nz, 4, f.cfg.seed)
	nRidge := 1.0 - math.Abs(mvlcFBM2D(nx*1.45+7.1, nz*1.45-4.3, 3, f.cfg.seed+31))

	rimH := f.rimHeightAt(theta)

	// Inside the summit crater / caldera.
	if r < cr {
		u := r / cr // 0 at center, 1 at rim
		floorY := math.Max(0.2, H-f.effCraterD)
		var y float64
		switch f.cfg.preset {
		case "shield":
			// Terraced sunken pit caldera with flat lava lake floor and stepped benches.
			if u < 0.58 {
				y = floorY + nFine*amp*0.08
			} else if u < 0.78 {
				step := mvlcSmoothstep(0.58, 0.78, u)
				benchY := floorY + (rimH-floorY)*0.48
				y = floorY + (benchY-floorY)*step + nFine*amp*0.14
			} else {
				step := mvlcSmoothstep(0.78, 1.0, u)
				benchY := floorY + (rimH-floorY)*0.48
				y = benchY + (rimH-benchY)*step + nFine*amp*0.18
			}
		case "obsidian":
			// Steep crystalline funnel vent.
			wall := math.Pow(u, 2.4)
			y = floorY + (rimH-floorY)*wall + (nRidge-0.5)*amp*0.55*u
		default:
			// Bowl-shaped stratovolcano / active / island crater.
			wall := math.Pow(u, 2.1)
			y = floorY + (rimH-floorY)*wall + nFine*amp*0.24*u
		}
		if y < 0.05 {
			y = 0.05
		}
		return y
	}

	// Outer volcanic flank: u in [0, 1] from crater rim to baseRadius.
	u := (r - cr) / math.Max(1e-6, R-cr)
	var baseProfile float64
	switch f.cfg.preset {
	case "stratovolcano":
		// Steep concave-upward stratovolcano cone.
		baseProfile = math.Pow(1.0-u, 1.38)
	case "active":
		// Prominent steep active cone with broad debris apron.
		baseProfile = math.Pow(1.0-u, 1.32)
	case "shield":
		// Broad convex basalt shield dome.
		baseProfile = math.Pow(math.Cos(u*math.Pi*0.5), 0.72)
	case "island":
		// Steep oceanic cone transitioning to a dark basalt shore apron near baseRadius.
		if u < 0.76 {
			t := u / 0.76
			baseProfile = 0.06 + 0.94*math.Pow(1.0-t, 1.55)
		} else {
			t := (u - 0.76) / 0.24
			baseProfile = 0.06 * (1.0 - mvlcSmoothstep(0.0, 1.0, t))
		}
	case "obsidian":
		// Sharp jagged volcanic spire slope with dramatic angular falloff.
		baseProfile = math.Pow(1.0-u, 1.62)
	}

	// Radial ribs and erosion gullies.
	ribWave := math.Sin(theta*f.ridgeCount + f.ridgePhase + nFine*1.35)
	ribMask := math.Sin(u * math.Pi) // peaks at mid-flank, zero at rim and base
	var ribStrength float64
	switch f.cfg.preset {
	case "stratovolcano":
		ribStrength = 0.62
	case "active":
		ribStrength = 0.58
	case "shield":
		ribStrength = 0.20
	case "island":
		ribStrength = 0.54
	case "obsidian":
		ribStrength = 0.95
		ribWave = math.Abs(ribWave)*2.0 - 1.0 // sharper crystalline ridge crests
	}

	// Edge fade ensures exact grounding at Y = 0 on the perimeter ring.
	edgeFade := 1.0 - mvlcSmoothstep(0.86, 1.0, u)
	flankNoise := (nFine*0.55 + (nRidge-0.5)*0.65) * amp * (0.35 + 0.85*ribMask) * edgeFade
	ribOffset := ribWave * amp * ribStrength * ribMask * edgeFade

	// Carve radial lava gullies along flow paths.
	gully := f.flowChannelFactor(r, theta)
	gullyDepth := math.Min(H*0.09, amp*0.75+0.35) * gully * ribMask * edgeFade

	y := rimH*baseProfile + flankNoise + ribOffset - gullyDepth
	if y < 0.0 {
		y = 0.0
	}
	return y
}

// BuildMeshVolcano constructs a deterministic procedural volcano terrain GLB scene model.
func BuildMeshVolcano(opts MeshVolcanoOptions) (*scenemodel.Built, MeshVolcanoReport, error) {
	cfg, err := mvlcNormalizeOptions(opts)
	if err != nil {
		return nil, MeshVolcanoReport{}, err
	}

	rng := mvlcNewRNG(cfg.seed)
	field := mvlcNewField(cfg, rng)

	var slots [mvlcSlotCount]mvlcSubmesh

	// 1. Build main polar volcano heightfield (crater + flanks) split cleanly into rock/ash/lava.
	mvlcBuildTerrainSurface(field, &slots)

	// 2. Build summit magma pool inside the crater.
	mvlcBuildMagmaPool(field, &slots[mvlcSlotLava])

	// 3. Build radial cascading lava streams / glowing lava lake fissures / magma cracks.
	if cfg.lavaFlows > 0 {
		mvlcBuildLavaFlows(field, &slots[mvlcSlotLava])
	}

	// 4. Add preset-specific hero geometry.
	switch cfg.preset {
	case "active":
		mvlcBuildAshVentRing(field, rng, &slots[mvlcSlotAsh])
		mvlcBuildBasaltOutcrops(field, rng, &slots[mvlcSlotRock])
	case "shield":
		mvlcBuildCalderaFissures(field, rng, &slots[mvlcSlotLava])
	case "island":
		mvlcBuildWaterRing(field, &slots[mvlcSlotWater])
	case "obsidian":
		mvlcBuildObsidianColumns(field, rng, &slots[mvlcSlotObsidian])
		mvlcBuildObsidianCracks(field, rng, &slots[mvlcSlotLava])
	}

	// Build materials for each non-empty slot.
	mats := mvlcBuildMaterials(cfg)
	parts := make([]scenemodel.Part, 0, mvlcSlotCount)
	for i := mvlcSlot(0); i < mvlcSlotCount; i++ {
		if len(slots[i].positions) == 0 || len(slots[i].indices) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: slots[i].positions,
				Normals:   slots[i].normals,
				UVs:       slots[i].uvs,
				Indices:   authorwinding.FaceOutward(slots[i].positions, slots[i].normals, slots[i].indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mats[i],
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("volcano")
	if err := root.AddChild(node); err != nil {
		return nil, MeshVolcanoReport{}, fmt.Errorf("gen mesh volcano: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"volcano": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "volcano",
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

	rep := MeshVolcanoReport{
		Preset:       cfg.preset,
		BaseRadius:   cfg.baseRadius,
		Height:       cfg.height,
		CraterRadius: cfg.craterRadius,
		CraterDepth:  cfg.craterDepth,
		LavaFlows:    cfg.lavaFlows,
		Rings:        cfg.rings,
		Segments:     cfg.segments,
		RoughnessAmp: cfg.roughnessAmp,
		Seed:         cfg.seed,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mvlcCleanVec3(bMin),
		BoundsMax:    mvlcCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshVolcanoGLB generates a procedural volcano terrain GLB and writes it atomically to outPath.
func WriteMeshVolcanoGLB(outPath string, opts MeshVolcanoOptions) (MeshVolcanoReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshVolcanoReport{}, errors.New("gen mesh volcano: output path is required")
	}

	built, rep, err := BuildMeshVolcano(opts)
	if err != nil {
		return MeshVolcanoReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshVolcanoReport{}, fmt.Errorf("gen mesh volcano: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshVolcanoReport{}, fmt.Errorf("gen mesh volcano: mkdir: %w", err)
	}
	if err := mvlcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshVolcanoReport{}, fmt.Errorf("gen mesh volcano: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mvlcBuildMaterials(cfg mvlcNormalizedOpts) [mvlcSlotCount]scenemodel.Material {
	rockRough := float32(0.88)
	rockMetal := float32(0.06)
	if cfg.preset == "obsidian" {
		rockRough = 0.24
		rockMetal = 0.14
	} else if cfg.preset == "shield" {
		rockRough = 0.82
		rockMetal = 0.08
	}

	obsCol := [3]float64{
		cfg.rockColor[0] * 0.48,
		cfg.rockColor[1] * 0.52,
		math.Min(1.0, cfg.rockColor[2]*0.78+0.015),
	}

	var mats [mvlcSlotCount]scenemodel.Material
	mats[mvlcSlotRock] = scenemodel.Material{
		Name: "volcano_rock",
		BaseColor: math3d.Vec4{
			X: float32(cfg.rockColor[0]),
			Y: float32(cfg.rockColor[1]),
			Z: float32(cfg.rockColor[2]),
			W: 1.0,
		},
		Roughness: rockRough,
		Metallic:  rockMetal,
	}
	mats[mvlcSlotAsh] = scenemodel.Material{
		Name: "volcano_ash",
		BaseColor: math3d.Vec4{
			X: float32(cfg.ashColor[0]),
			Y: float32(cfg.ashColor[1]),
			Z: float32(cfg.ashColor[2]),
			W: 1.0,
		},
		Roughness: 0.95,
		Metallic:  0.0,
	}
	mats[mvlcSlotLava] = scenemodel.Material{
		Name: "volcano_lava",
		BaseColor: math3d.Vec4{
			X: float32(cfg.lavaColor[0]),
			Y: float32(cfg.lavaColor[1]),
			Z: float32(cfg.lavaColor[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(cfg.lavaColor[0] * 2.2),
			Y: float32(cfg.lavaColor[1] * 2.2),
			Z: float32(cfg.lavaColor[2] * 2.2),
		},
		Roughness: 0.24,
		Metallic:  0.0,
	}
	mats[mvlcSlotWater] = scenemodel.Material{
		Name: "volcano_water",
		BaseColor: math3d.Vec4{
			X: float32(cfg.waterColor[0]),
			Y: float32(cfg.waterColor[1]),
			Z: float32(cfg.waterColor[2]),
			W: 1.0,
		},
		Roughness: 0.10,
		Metallic:  0.05,
	}
	mats[mvlcSlotObsidian] = scenemodel.Material{
		Name: "volcano_obsidian",
		BaseColor: math3d.Vec4{
			X: float32(obsCol[0]),
			Y: float32(obsCol[1]),
			Z: float32(obsCol[2]),
			W: 1.0,
		},
		Roughness: 0.14,
		Metallic:  0.22,
	}
	return mats
}

// mvlcBuildTerrainSurface constructs the polar heightfield from crater center to baseRadius,
// computing smooth outward/upward normals and assigning quads to rock or ash submeshes.
func mvlcBuildTerrainSurface(f *mvlcField, slots *[mvlcSlotCount]mvlcSubmesh) {
	rings := f.cfg.rings
	segs := f.cfg.segments
	R := f.cfg.baseRadius
	cr := f.effCraterR

	// Allocate rings between inner crater and outer flank so the crater rim sits exactly on a ring.
	craterRings := int(math.Round(float64(rings) * 0.28))
	if craterRings < 2 {
		craterRings = 2
	}
	if craterRings > rings-3 {
		craterRings = rings - 3
	}
	flankRings := rings - craterRings

	radii := make([]float64, rings+1)
	for i := 0; i <= craterRings; i++ {
		t := float64(i) / float64(craterRings)
		radii[i] = cr * t
	}
	for i := 1; i <= flankRings; i++ {
		t := float64(i) / float64(flankRings)
		// Slightly denser rings near the crater rim for crisp rim detail.
		radii[craterRings+i] = cr + (R-cr)*math.Pow(t, 1.12)
	}
	radii[rings] = R

	// Sample grid positions.
	cols := segs + 1
	pos := make([]mvlcVec3, (rings+1)*cols)
	uvs := make([][2]float64, (rings+1)*cols)
	for ir := 0; ir <= rings; ir++ {
		r := radii[ir]
		for is := 0; is <= segs; is++ {
			sWrap := is % segs
			theta := float64(sWrap) * (math.Pi * 2.0) / float64(segs)
			x := r * math.Cos(theta)
			z := r * math.Sin(theta)
			y := f.evalHeight(r, theta)
			idx := ir*cols + is
			pos[idx] = mvlcVec3{x, y, z}
			uvs[idx] = [2]float64{x/(R*2.0) + 0.5, z/(R*2.0) + 0.5}
		}
	}

	// Compute smooth outward normals via central differences: dTheta x dRadius = +Y (outward/upward).
	norms := make([]mvlcVec3, (rings+1)*cols)
	for ir := 0; ir <= rings; ir++ {
		irPrev := ir - 1
		if irPrev < 0 {
			irPrev = 0
		}
		irNext := ir + 1
		if irNext > rings {
			irNext = rings
		}
		for is := 0; is <= segs; is++ {
			if ir == 0 {
				norms[ir*cols+is] = mvlcVec3{0, 1, 0}
				continue
			}
			sPrev := (is - 1 + segs) % segs
			sNext := (is + 1) % segs
			pR0 := pos[irPrev*cols+is]
			pR1 := pos[irNext*cols+is]
			pT0 := pos[ir*cols+sPrev]
			pT1 := pos[ir*cols+sNext]
			dr := mvlcSub(pR1, pR0)
			dt := mvlcSub(pT1, pT0)
			n := mvlcCross(dt, dr)
			nx, ny, nz := mvlcNormalize3(n.x, n.y, n.z)
			norms[ir*cols+is] = mvlcVec3{nx, ny, nz}
		}
	}

	// Emit quads into rock or ash submesh based on elevation, slope, and noise.
	for ir := 0; ir < rings; ir++ {
		rMid := 0.5 * (radii[ir] + radii[ir+1])
		for is := 0; is < segs; is++ {
			i00 := ir*cols + is
			i01 := ir*cols + (is + 1)
			i10 := (ir+1)*cols + is
			i11 := (ir+1)*cols + (is + 1)

			p00, p01, p10, p11 := pos[i00], pos[i01], pos[i10], pos[i11]
			n00, n01, n10, n11 := norms[i00], norms[i01], norms[i10], norms[i11]
			u00, u01, u10, u11 := uvs[i00], uvs[i01], uvs[i10], uvs[i11]

			avgY := 0.25 * (p00.y + p01.y + p10.y + p11.y)
			avgNY := 0.25 * (n00.y + n01.y + n10.y + n11.y)
			thetaMid := (float64(is) + 0.5) * (math.Pi * 2.0) / float64(segs)

			slot := mvlcClassifyTerrainSlot(f, rMid, thetaMid, avgY, avgNY)
			sub := &slots[slot]

			if ir == 0 {
				// Center fan triangle: (p00, p11, p10) has (p11-p00)x(p10-p00) = (dr+dt)xdr = dt x dr = +Y.
				v0 := sub.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u00[0], u00[1])
				v1 := sub.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u11[0], u11[1])
				v2 := sub.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u10[0], u10[1])
				sub.AddTri(v0, v1, v2)
				continue
			}

			v00 := sub.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u00[0], u00[1])
			v01 := sub.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u01[0], u01[1])
			v10 := sub.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u10[0], u10[1])
			v11 := sub.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u11[0], u11[1])
			sub.AddTri(v00, v01, v11)
			sub.AddTri(v00, v11, v10)
		}
	}
}

func mvlcClassifyTerrainSlot(f *mvlcField, r, theta, avgY, avgNY float64) mvlcSlot {
	R := f.cfg.baseRadius
	cr := f.effCraterR
	H := f.cfg.height
	uFlank := (r - cr) / math.Max(1e-6, R-cr)
	n := mvlcFBM2D(r*math.Cos(theta)/math.Max(1.0, R)*5.0+f.noiseOffsetX, r*math.Sin(theta)/math.Max(1.0, R)*5.0+f.noiseOffsetZ, 2, f.cfg.seed+73)

	switch f.cfg.preset {
	case "island":
		// Dark basalt shore apron near base, volcanic ash scree on upper/mid flanks.
		if uFlank > 0.72 {
			return mvlcSlotRock
		}
		if r > cr*0.85 && avgY > H*0.32 && avgNY > 0.62+n*0.18 {
			return mvlcSlotAsh
		}
		return mvlcSlotRock
	case "obsidian":
		// Mostly dark volcanic glass rock with ash scree tucked into lower gentler slopes and inner rim.
		if uFlank > 0.45 && avgNY > 0.72+n*0.16 {
			return mvlcSlotAsh
		}
		if r < cr*0.92 && r > cr*0.45 && n > 0.10 {
			return mvlcSlotAsh
		}
		return mvlcSlotRock
	case "shield":
		// Broad basalt shield with volcanic ash deposits along outer caldera rim and gentle terraces.
		if r >= cr*0.78 && r <= cr*1.45 && n > -0.15 {
			return mvlcSlotAsh
		}
		if uFlank > 0.35 && uFlank < 0.75 && avgNY > 0.86+n*0.10 {
			return mvlcSlotAsh
		}
		return mvlcSlotRock
	default:
		// stratovolcano & active: ash/scree on upper cone & gentler aprons, exposed dark basalt on steep ribs & rim.
		if r > cr*0.90 && uFlank < 0.42 && avgNY > 0.56+n*0.18 {
			return mvlcSlotAsh
		}
		if uFlank > 0.62 && avgNY > 0.76+n*0.14 {
			return mvlcSlotAsh
		}
		return mvlcSlotRock
	}
}

// mvlcBuildMagmaPool generates the glowing molten magma pool inside the summit crater.
func mvlcBuildMagmaPool(f *mvlcField, sub *mvlcSubmesh) {
	poolR := f.effCraterR * 0.62
	if f.cfg.preset == "shield" {
		poolR = f.effCraterR * 0.72
	} else if f.cfg.preset == "obsidian" {
		poolR = f.effCraterR * 0.48
	}
	if poolR < 0.15 {
		poolR = 0.15
	}

	poolRings := 5
	segs := f.cfg.segments
	cols := segs + 1
	pos := make([]mvlcVec3, (poolRings+1)*cols)
	uvs := make([][2]float64, (poolRings+1)*cols)

	for ir := 0; ir <= poolRings; ir++ {
		t := float64(ir) / float64(poolRings)
		r := poolR * t
		for is := 0; is <= segs; is++ {
			sWrap := is % segs
			theta := float64(sWrap) * (math.Pi * 2.0) / float64(segs)
			x := r * math.Cos(theta)
			z := r * math.Sin(theta)
			// Subtle convective dome & ripple on the molten magma surface.
			ripple := math.Sin(t*math.Pi*3.0+float64(f.cfg.seed))*0.04 +
				mvlcFBM2D(x*0.9+f.noiseOffsetX, z*0.9+f.noiseOffsetZ, 2, f.cfg.seed+91)*0.08
			y := f.lavaPoolY + ripple*(1.0-t*0.6)
			// Clamp below rim so the pool stays seated cleanly inside the crater.
			if y < 0.12 {
				y = 0.12
			}
			idx := ir*cols + is
			pos[idx] = mvlcVec3{x, y, z}
			uvs[idx] = [2]float64{x/(poolR*2.0) + 0.5, z/(poolR*2.0) + 0.5}
		}
	}

	norms := make([]mvlcVec3, (poolRings+1)*cols)
	for ir := 0; ir <= poolRings; ir++ {
		irPrev := ir - 1
		if irPrev < 0 {
			irPrev = 0
		}
		irNext := ir + 1
		if irNext > poolRings {
			irNext = poolRings
		}
		for is := 0; is <= segs; is++ {
			if ir == 0 {
				norms[ir*cols+is] = mvlcVec3{0, 1, 0}
				continue
			}
			sPrev := (is - 1 + segs) % segs
			sNext := (is + 1) % segs
			dr := mvlcSub(pos[irNext*cols+is], pos[irPrev*cols+is])
			dt := mvlcSub(pos[ir*cols+sNext], pos[ir*cols+sPrev])
			n := mvlcCross(dt, dr)
			nx, ny, nz := mvlcNormalize3(n.x, n.y, n.z)
			norms[ir*cols+is] = mvlcVec3{nx, ny, nz}
		}
	}

	for ir := 0; ir < poolRings; ir++ {
		for is := 0; is < segs; is++ {
			i00 := ir*cols + is
			i01 := ir*cols + (is + 1)
			i10 := (ir+1)*cols + is
			i11 := (ir+1)*cols + (is + 1)
			p00, p01, p10, p11 := pos[i00], pos[i01], pos[i10], pos[i11]
			n00, n01, n10, n11 := norms[i00], norms[i01], norms[i10], norms[i11]
			u00, u01, u10, u11 := uvs[i00], uvs[i01], uvs[i10], uvs[i11]
			if ir == 0 {
				v0 := sub.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u00[0], u00[1])
				v1 := sub.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u11[0], u11[1])
				v2 := sub.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u10[0], u10[1])
				sub.AddTri(v0, v1, v2)
				continue
			}
			v00 := sub.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u00[0], u00[1])
			v01 := sub.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u01[0], u01[1])
			v10 := sub.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u10[0], u10[1])
			v11 := sub.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u11[0], u11[1])
			sub.AddTri(v00, v01, v11)
			sub.AddTri(v00, v11, v10)
		}
	}
}

// mvlcBuildLavaFlows builds contoured emissive lava ribbons cascading down the carved flank gullies.
func mvlcBuildLavaFlows(f *mvlcField, sub *mvlcSubmesh) {
	R := f.cfg.baseRadius
	cr := f.effCraterR
	steps := f.cfg.rings
	if steps < 12 {
		steps = 12
	}

	for _, fp := range f.flows {
		rStart := cr * 0.78
		rEnd := cr + (R-cr)*fp.reachFrac
		if rEnd <= rStart+0.2 {
			continue
		}

		// 3 cross-section vertices per step (left edge, raised glowing crest, right edge).
		ringVerts := make([]uint32, 0, (steps+1)*3)
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			r := rStart + (rEnd-rStart)*t
			uFlank := math.Max(0.0, (r-cr)/math.Max(1e-6, R-cr))
			cAng := fp.centerAngle(uFlank)

			// Taper ribbon width at start and tip.
			taper := math.Sin(math.Min(1.0, t*3.5)*math.Pi*0.5) * (1.0 - mvlcSmoothstep(0.75, 1.0, t))
			if taper < 0.12 {
				taper = 0.12
			}
			halfAng := fp.widthRad * 0.58 * taper
			crestLift := (0.14 + 0.08*taper) * math.Min(1.5, f.cfg.height/10.0+0.35)
			if f.cfg.preset == "active" {
				crestLift *= 1.35
			}
			edgeLift := crestLift * 0.22

			angles := [3]float64{cAng - halfAng, cAng, cAng + halfAng}
			lifts := [3]float64{edgeLift, crestLift, edgeLift}
			uCoords := [3]float64{0.0, 0.5, 1.0}

			var pts [3]mvlcVec3
			for k := 0; k < 3; k++ {
				th := angles[k]
				px := r * math.Cos(th)
				pz := r * math.Sin(th)
				py := f.evalHeight(r, th) + lifts[k]
				pts[k] = mvlcVec3{px, py, pz}
			}

			// Outward normal estimated from terrain tangent along radius and cross-ribbon direction.
			rNext := math.Min(R, r+0.25)
			cNext := fp.centerAngle(math.Max(0.0, (rNext-cr)/math.Max(1e-6, R-cr)))
			pNext := mvlcVec3{
				rNext * math.Cos(cNext),
				f.evalHeight(rNext, cNext) + crestLift,
				rNext * math.Sin(cNext),
			}
			tRad := mvlcSub(pNext, pts[1])
			tCross := mvlcSub(pts[2], pts[0])
			// tCross increases with theta, tRad increases with r => tCross x tRad = +Y outward!
			n := mvlcCross(tCross, tRad)
			nx, ny, nz := mvlcNormalize3(n.x, n.y, n.z)
			if ny < 0.05 {
				nx, ny, nz = mvlcNormalize3(nx, 0.25, nz)
			}

			for k := 0; k < 3; k++ {
				vIdx := sub.AddVertex(pts[k].x, pts[k].y, pts[k].z, nx, ny, nz, uCoords[k], t*4.0)
				ringVerts = append(ringVerts, vIdx)
			}
		}

		for s := 0; s < steps; s++ {
			b0 := s * 3
			b1 := (s + 1) * 3
			// Strip 0..1 and 1..2 with CCW upward winding: (p(s,k), p(s,k+1), p(s+1,k+1)) & (p(s,k), p(s+1,k+1), p(s+1,k)).
			for k := 0; k < 2; k++ {
				v00 := ringVerts[b0+k]
				v01 := ringVerts[b0+k+1]
				v10 := ringVerts[b1+k]
				v11 := ringVerts[b1+k+1]
				sub.AddTri(v00, v01, v11)
				sub.AddTri(v00, v11, v10)
			}
		}
	}
}

// mvlcBuildAshVentRing adds a sculpted billowing volcanic ash plume ring above the active crater vent.
func mvlcBuildAshVentRing(f *mvlcField, rng *mvlcRNG, sub *mvlcSubmesh) {
	puffs := 10
	ringR := f.effCraterR * 0.68
	baseY := f.cfg.height + math.Max(0.45, f.cfg.height*0.07)

	for i := 0; i < puffs; i++ {
		ang := float64(i)*(math.Pi*2.0)/float64(puffs) + (rng.NextFloat64()-0.5)*0.22
		r := ringR * (0.78 + rng.NextFloat64()*0.36)
		cx := r * math.Cos(ang)
		cz := r * math.Sin(ang)
		cy := baseY + (rng.NextFloat64()-0.35)*f.cfg.height*0.08
		radX := f.effCraterR * (0.28 + rng.NextFloat64()*0.16)
		radY := radX * (0.72 + rng.NextFloat64()*0.25)
		radZ := radX * (0.85 + rng.NextFloat64()*0.25)
		mvlcAddPerturbedSphere(sub, cx, cy, cz, radX, radY, radZ, 10, 6, f.cfg.seed+int64(i)*19+500)
	}
}

// mvlcBuildBasaltOutcrops scatters angular craggy basalt rock outcrops along the flanks of active volcanoes.
func mvlcBuildBasaltOutcrops(f *mvlcField, rng *mvlcRNG, sub *mvlcSubmesh) {
	count := 12
	R := f.cfg.baseRadius
	cr := f.effCraterR
	for i := 0; i < count; i++ {
		ang := float64(i)*(math.Pi*2.0)/float64(count) + (rng.NextFloat64()-0.5)*0.35
		u := 0.25 + rng.NextFloat64()*0.58
		r := cr + (R-cr)*u
		x := r * math.Cos(ang)
		z := r * math.Sin(ang)
		y := f.evalHeight(r, ang)
		// Embed base slightly below terrain so outcrop is grounded, never below Y=0.
		rad := R * (0.045 + rng.NextFloat64()*0.04)
		h := rad * (1.1 + rng.NextFloat64()*0.9)
		baseY := math.Max(0.0, y-rad*0.35)
		mvlcAddCraggyPrism(sub, x, baseY, z, rad, rad*0.52, h, 6, ang, f.cfg.seed+int64(i)*37+800)
	}
}

// mvlcBuildCalderaFissures adds glowing branching lava lake fissures across the shield volcano caldera floor.
func mvlcBuildCalderaFissures(f *mvlcField, rng *mvlcRNG, sub *mvlcSubmesh) {
	cracks := 5
	poolR := f.effCraterR * 0.85
	for i := 0; i < cracks; i++ {
		ang := float64(i)*(math.Pi*2.0)/float64(cracks) + rng.NextFloat64()*0.4
		r0 := f.effCraterR * 0.15
		r1 := poolR * (0.85 + rng.NextFloat64()*0.25)
		w := math.Max(0.12, f.effCraterR*0.05)
		mvlcAddGlowingCrackStrip(f, sub, ang, r0, r1, w, 0.14, 10)
	}
}

// mvlcBuildWaterRing adds a flat ocean water ring with subtle concentric wave ripples around the island preset.
func mvlcBuildWaterRing(f *mvlcField, sub *mvlcSubmesh) {
	innerR := f.cfg.baseRadius * 0.72
	outerR := f.cfg.baseRadius * 1.28
	waterY := math.Min(0.28, f.cfg.height*0.025)
	if waterY < 0.08 {
		waterY = 0.08
	}

	wRings := 6
	segs := f.cfg.segments
	cols := segs + 1
	pos := make([]mvlcVec3, (wRings+1)*cols)
	uvs := make([][2]float64, (wRings+1)*cols)

	for ir := 0; ir <= wRings; ir++ {
		t := float64(ir) / float64(wRings)
		r := innerR + (outerR-innerR)*t
		for is := 0; is <= segs; is++ {
			sWrap := is % segs
			theta := float64(sWrap) * (math.Pi * 2.0) / float64(segs)
			x := r * math.Cos(theta)
			z := r * math.Sin(theta)
			wave := math.Sin(t*math.Pi*4.0+theta*3.0) * waterY * 0.18 * math.Sin(t*math.Pi)
			y := waterY + wave
			if ir == wRings {
				y = waterY
			}
			idx := ir*cols + is
			pos[idx] = mvlcVec3{x, y, z}
			uvs[idx] = [2]float64{x/(outerR*2.0) + 0.5, z/(outerR*2.0) + 0.5}
		}
	}

	for ir := 0; ir < wRings; ir++ {
		for is := 0; is < segs; is++ {
			i00 := ir*cols + is
			i01 := ir*cols + (is + 1)
			i10 := (ir+1)*cols + is
			i11 := (ir+1)*cols + (is + 1)
			p00, p01, p10, p11 := pos[i00], pos[i01], pos[i10], pos[i11]
			u00, u01, u10, u11 := uvs[i00], uvs[i01], uvs[i10], uvs[i11]
			v00 := sub.AddVertex(p00.x, p00.y, p00.z, 0, 1, 0, u00[0], u00[1])
			v01 := sub.AddVertex(p01.x, p01.y, p01.z, 0, 1, 0, u01[0], u01[1])
			v10 := sub.AddVertex(p10.x, p10.y, p10.z, 0, 1, 0, u10[0], u10[1])
			v11 := sub.AddVertex(p11.x, p11.y, p11.z, 0, 1, 0, u11[0], u11[1])
			sub.AddTri(v00, v01, v11)
			sub.AddTri(v00, v11, v10)
		}
	}
}

// mvlcBuildObsidianColumns constructs hexagonal crystalline basalt/obsidian spire columns
// around the crater rim and flank ridges for the obsidian preset.
func mvlcBuildObsidianColumns(f *mvlcField, rng *mvlcRNG, sub *mvlcSubmesh) {
	R := f.cfg.baseRadius
	cr := f.effCraterR
	H := f.cfg.height

	// Crown of sharp obsidian spires along the crater rim.
	rimCount := 9
	for i := 0; i < rimCount; i++ {
		ang := float64(i)*(math.Pi*2.0)/float64(rimCount) + (rng.NextFloat64()-0.5)*0.25
		r := cr * (0.95 + rng.NextFloat64()*0.22)
		x := r * math.Cos(ang)
		z := r * math.Sin(ang)
		y := f.evalHeight(r, ang)
		colR := math.Max(0.28, cr*(0.13+rng.NextFloat64()*0.09))
		colH := H * (0.14 + rng.NextFloat64()*0.16)
		baseY := math.Max(0.0, y-colH*0.35)
		mvlcAddHexColumn(sub, x, baseY, z, colR, colR*0.35, colH, ang)
	}

	// Clustered hexagonal basalt columns along mid/lower flanks.
	clusterCount := 7
	for c := 0; c < clusterCount; c++ {
		cAng := float64(c)*(math.Pi*2.0)/float64(clusterCount) + rng.NextFloat64()*0.3
		cR := cr + (R-cr)*(0.32+rng.NextFloat64()*0.44)
		for k := 0; k < 3; k++ {
			offAng := cAng + (float64(k)-1.0)*0.075
			offR := cR + (rng.NextFloat64()-0.5)*R*0.07
			x := offR * math.Cos(offAng)
			z := offR * math.Sin(offAng)
			y := f.evalHeight(offR, offAng)
			colR := math.Max(0.25, R*(0.025+rng.NextFloat64()*0.02))
			colH := H * (0.12 + rng.NextFloat64()*0.18)
			baseY := math.Max(0.0, y-colH*0.30)
			mvlcAddHexColumn(sub, x, baseY, z, colR, colR*0.72, colH, offAng)
		}
	}
}

// mvlcBuildObsidianCracks adds sharp glowing magma cracks radiating through the obsidian flanks.
func mvlcBuildObsidianCracks(f *mvlcField, rng *mvlcRNG, sub *mvlcSubmesh) {
	crackCount := 6
	R := f.cfg.baseRadius
	cr := f.effCraterR
	for i := 0; i < crackCount; i++ {
		ang := float64(i)*(math.Pi*2.0)/float64(crackCount) + rng.NextFloat64()*0.25
		r0 := cr * 0.88
		r1 := cr + (R-cr)*(0.55+rng.NextFloat64()*0.30)
		w := math.Max(0.10, R*0.012)
		mvlcAddGlowingCrackStrip(f, sub, ang, r0, r1, w, 0.10, 14)
	}
}

func mvlcAddGlowingCrackStrip(f *mvlcField, sub *mvlcSubmesh, baseAngle, r0, r1, halfWidth, lift float64, steps int) {
	if steps < 4 || r1 <= r0 {
		return
	}
	verts := make([]uint32, 0, (steps+1)*2)
	for s := 0; s <= steps; s++ {
		t := float64(s) / float64(steps)
		r := r0 + (r1-r0)*t
		// Angular jitter gives a fractured magma crack appearance.
		ang := baseAngle + math.Sin(t*math.Pi*3.0+baseAngle*2.0)*0.05*t
		taper := 1.0 - mvlcSmoothstep(0.7, 1.0, t)
		if taper < 0.15 {
			taper = 0.15
		}
		dAng := (halfWidth * taper) / math.Max(0.25, r)
		aL := ang - dAng
		aR := ang + dAng
		pL := mvlcVec3{r * math.Cos(aL), f.evalHeight(r, aL) + lift, r * math.Sin(aL)}
		pR := mvlcVec3{r * math.Cos(aR), f.evalHeight(r, aR) + lift, r * math.Sin(aR)}
		vL := sub.AddVertex(pL.x, pL.y, pL.z, 0, 1, 0, 0.0, t*3.0)
		vR := sub.AddVertex(pR.x, pR.y, pR.z, 0, 1, 0, 1.0, t*3.0)
		verts = append(verts, vL, vR)
	}
	for s := 0; s < steps; s++ {
		b0 := s * 2
		b1 := (s + 1) * 2
		v00, v01 := verts[b0], verts[b0+1]
		v10, v11 := verts[b1], verts[b1+1]
		sub.AddTri(v00, v01, v11)
		sub.AddTri(v00, v11, v10)
	}
}

// mvlcAddHexColumn adds a 6-sided faceted hexagonal basalt/obsidian column with a closed top cap.
func mvlcAddHexColumn(sub *mvlcSubmesh, cx, baseY, cz, rBot, rTop, height, yaw float64) {
	const sides = 6
	yTop := baseY + height
	for i := 0; i < sides; i++ {
		a0 := yaw + float64(i)*(math.Pi*2.0)/float64(sides)
		a1 := yaw + float64(i+1)*(math.Pi*2.0)/float64(sides)

		b0 := mvlcVec3{cx + rBot*math.Cos(a0), baseY, cz + rBot*math.Sin(a0)}
		b1 := mvlcVec3{cx + rBot*math.Cos(a1), baseY, cz + rBot*math.Sin(a1)}
		t0 := mvlcVec3{cx + rTop*math.Cos(a0), yTop, cz + rTop*math.Sin(a0)}
		t1 := mvlcVec3{cx + rTop*math.Cos(a1), yTop, cz + rTop*math.Sin(a1)}

		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		// As a increases from +X to +Z, +Y x (b1-b0) points outward.
		sub.AddFlatQuad(b0, t0, t1, b1, u0, 0, u0, 1, u1, 1, u1, 0)

		// Top cap triangle: center -> t1 -> t0 has (t1-c)x(t0-c) = -(-Y) = +Y!
		// Wait: at a0=0 (+X), a1=pi/3 (+X,+Z): (t1-c)x(t0-c) = (cos60,0,sin60)x(1,0,0) = (0, +sin60, 0) = +Y!
		cTop := mvlcVec3{cx, yTop + rTop*0.18, cz}
		sub.AddFlatTri(cTop, t1, t0, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
	}
}

// mvlcAddCraggyPrism adds an irregular faceted basalt rock outcrop grounded at baseY.
func mvlcAddCraggyPrism(sub *mvlcSubmesh, cx, baseY, cz, rBot, rTop, height float64, sides int, yaw float64, seed int64) {
	rng := mvlcNewRNG(seed)
	botPts := make([]mvlcVec3, sides)
	topPts := make([]mvlcVec3, sides)
	for i := 0; i < sides; i++ {
		a := yaw + float64(i)*(math.Pi*2.0)/float64(sides)
		rb := rBot * (0.78 + rng.NextFloat64()*0.44)
		rt := rTop * (0.65 + rng.NextFloat64()*0.55)
		hy := height * (0.75 + rng.NextFloat64()*0.42)
		botPts[i] = mvlcVec3{cx + rb*math.Cos(a), baseY, cz + rb*math.Sin(a)}
		topPts[i] = mvlcVec3{cx + rt*math.Cos(a+0.15), baseY + hy, cz + rt*math.Sin(a+0.15)}
	}
	cTop := mvlcVec3{cx, baseY + height*1.12, cz}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		sub.AddFlatQuad(botPts[i], topPts[i], topPts[j], botPts[j], u0, 0, u0, 1, u1, 1, u1, 0)
		sub.AddFlatTri(cTop, topPts[j], topPts[i], 0.5, 0.5, u1, 1, u0, 1)
	}
}

// mvlcAddPerturbedSphere adds a low-poly perturbed UV sphere (used for volcanic ash plume puffs).
func mvlcAddPerturbedSphere(sub *mvlcSubmesh, cx, cy, cz, rx, ry, rz float64, lonSegs, latSegs int, seed int64) {
	cols := lonSegs + 1
	pts := make([]mvlcVec3, (latSegs+1)*cols)
	nrm := make([]mvlcVec3, (latSegs+1)*cols)

	for iy := 0; iy <= latSegs; iy++ {
		v := float64(iy) / float64(latSegs)
		phi := v * math.Pi // 0 at top pole, pi at bottom pole
		sp := math.Sin(phi)
		cp := math.Cos(phi)
		for ix := 0; ix <= lonSegs; ix++ {
			u := float64(ix%lonSegs) / float64(lonSegs)
			th := u * math.Pi * 2.0
			dx := sp * math.Cos(th)
			dy := cp
			dz := sp * math.Sin(th)
			disp := 1.0 + 0.18*mvlcFBM2D(dx*2.4+dy*1.7, dz*2.4-dy*1.3, 2, seed)
			px := cx + dx*rx*disp
			py := cy + dy*ry*disp
			pz := cz + dz*rz*disp
			nx, ny, nz := mvlcNormalize3(dx/math.Max(1e-4, rx), dy/math.Max(1e-4, ry), dz/math.Max(1e-4, rz))
			pts[iy*cols+ix] = mvlcVec3{px, py, pz}
			nrm[iy*cols+ix] = mvlcVec3{nx, ny, nz}
		}
	}

	for iy := 0; iy < latSegs; iy++ {
		v0 := float64(iy) / float64(latSegs)
		v1 := float64(iy+1) / float64(latSegs)
		for ix := 0; ix < lonSegs; ix++ {
			u0 := float64(ix) / float64(lonSegs)
			u1 := float64(ix+1) / float64(lonSegs)
			i00 := iy*cols + ix
			i01 := iy*cols + (ix + 1)
			i10 := (iy+1)*cols + ix
			i11 := (iy+1)*cols + (ix + 1)

			p00, p01, p10, p11 := pts[i00], pts[i01], pts[i10], pts[i11]
			n00, n01, n10, n11 := nrm[i00], nrm[i01], nrm[i10], nrm[i11]

			// At equator (phi=pi/2, th=0): dPhi = (0,-1,0), dTh = (0,0,1).
			// dTh x dPhi = (0,0,1) x (0,-1,0) = (+1,0,0) = outward!
			// So (i00, i01, i11) and (i00, i11, i10) are outward CCW!
			if iy > 0 {
				a := sub.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
				b := sub.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u1, v0)
				c := sub.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
				sub.AddTri(a, b, c)
			}
			if iy < latSegs-1 {
				a := sub.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
				b := sub.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
				c := sub.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u0, v1)
				sub.AddTri(a, b, c)
			}
		}
	}
}

// mvlcSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mvlcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mvlcSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mvlcNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mvlcSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mvlcSubmesh) AddFlatTri(a, b, c mvlcVec3, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mvlcTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

func (m *mvlcSubmesh) AddFlatQuad(a, b, c, d mvlcVec3, au, av, bu, bv, cu, cv, du, dv float64) {
	nx, ny, nz := mvlcTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, cu, cv)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, du, dv)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mvlcVec3 struct {
	x, y, z float64
}

func mvlcSub(a, b mvlcVec3) mvlcVec3 { return mvlcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mvlcCross(a, b mvlcVec3) mvlcVec3 {
	return mvlcVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mvlcNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mvlcTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	e1x, e1y, e1z := bx-ax, by-ay, bz-az
	e2x, e2y, e2z := cx-ax, cy-ay, cz-az
	return mvlcNormalize3(
		e1y*e2z-e1z*e2y,
		e1z*e2x-e1x*e2z,
		e1x*e2y-e1y*e2x,
	)
}

func mvlcSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := (x - edge0) / (edge1 - edge0)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return t * t * (3.0 - 2.0*t)
}

func mvlcWrapAngle(a float64) float64 {
	for a > math.Pi {
		a -= math.Pi * 2.0
	}
	for a < -math.Pi {
		a += math.Pi * 2.0
	}
	return a
}

// Deterministic 2D value noise & fBm.
func mvlcHash2D(ix, iz int64, seed int64) float64 {
	h := uint64(ix)*0x9e3779b97f4a7c15 ^ uint64(iz)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11)/float64(uint64(1)<<53)*2.0 - 1.0
}

func mvlcNoise2D(x, z float64, seed int64) float64 {
	ix := int64(math.Floor(x))
	iz := int64(math.Floor(z))
	fx := x - float64(ix)
	fz := z - float64(iz)
	ux := fx * fx * (3.0 - 2.0*fx)
	uz := fz * fz * (3.0 - 2.0*fz)

	v00 := mvlcHash2D(ix, iz, seed)
	v10 := mvlcHash2D(ix+1, iz, seed)
	v01 := mvlcHash2D(ix, iz+1, seed)
	v11 := mvlcHash2D(ix+1, iz+1, seed)

	x0 := v00 + (v10-v00)*ux
	x1 := v01 + (v11-v01)*ux
	return x0 + (x1-x0)*uz
}

func mvlcFBM2D(x, z float64, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	freq := 1.0
	norm := 0.0
	for i := 0; i < octaves; i++ {
		sum += amp * mvlcNoise2D(x*freq, z*freq, seed+int64(i)*101)
		norm += amp
		amp *= 0.5
		freq *= 2.03
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// Deterministic SplitMix64 PRNG.
type mvlcRNG struct {
	state uint64
}

func mvlcNewRNG(seed int64) *mvlcRNG {
	s := uint64(seed) + 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mvlcRNG{state: s}
}

func (r *mvlcRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mvlcRNG) NextFloat64() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mvlcRNG) nextIntn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextUint64() % uint64(n))
}

func mvlcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mvlcCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mvlcParseColorOrDefault(raw, fallback string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	return mvlcParseHexRGBLinear(s)
}

func mvlcParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{mvlcSRGBToLinear(r), mvlcSRGBToLinear(g), mvlcSRGBToLinear(b)}, nil
}

func mvlcSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mvlcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshvolcano-*.tmp")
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
