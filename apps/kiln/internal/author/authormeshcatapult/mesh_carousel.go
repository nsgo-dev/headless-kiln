package authormeshcatapult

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
	CarouselPresetVictorian  = "victorian"
	CarouselPresetVenetian   = "venetian"
	CarouselPresetHaunted    = "haunted"
	CarouselPresetPlayground = "playground"
	CarouselPresetSteampunk  = "steampunk"

	mcrsCarDefaultPreset    = CarouselPresetVictorian
	mcrsCarDefaultRadius    = 4.2
	mcrsCarDefaultHeight    = 5.4
	mcrsCarDefaultMounts    = 8
	mcrsCarDefaultRings     = 2
	mcrsCarDefaultRoofPitch = 0.42
	mcrsCarDefaultSpinAngle = 0.0
	mcrsCarDefaultSegments  = 24
	mcrsCarDefaultSeed      = int64(1)

	mcrsCarMinRadius    = 0.8
	mcrsCarMaxRadius    = 30.0
	mcrsCarMinHeight    = 0.5
	mcrsCarMaxHeight    = 40.0
	mcrsCarMinMounts    = 2
	mcrsCarMaxMounts    = 32
	mcrsCarMinRings     = 1
	mcrsCarMaxRings     = 3
	mcrsCarMinRoofPitch = 0.05
	mcrsCarMaxRoofPitch = 1.5
	mcrsCarMinSegments  = 12
	mcrsCarMaxSegments  = 64
)

// MeshCarouselOptions configures BuildMeshCarousel and WriteMeshCarouselGLB.
type MeshCarouselOptions struct {
	Preset    string
	Radius    float64
	Height    float64
	Mounts    int
	Rings     int
	RoofPitch float64
	SpinAngle float64
	Segments  int
	Seed      int64
	CanopyA   string
	CanopyB   string
	Gold      string
	Wood      string
	Light     string
}

// CarouselPresetNames returns the canonical names of all supported carousel presets.
func CarouselPresetNames() []string {
	return []string{
		CarouselPresetVictorian,
		CarouselPresetVenetian,
		CarouselPresetHaunted,
		CarouselPresetPlayground,
		CarouselPresetSteampunk,
	}
}

// DefaultMeshCarouselOptions returns the default Victorian gilded carousel options.
func DefaultMeshCarouselOptions() MeshCarouselOptions {
	return DefaultMeshCarouselOptionsForPreset(mcrsCarDefaultPreset)
}

// DefaultMeshCarouselOptionsForPreset returns tuned default dimensions and colors for a preset.
func DefaultMeshCarouselOptionsForPreset(preset string) MeshCarouselOptions {
	p := strings.ToLower(strings.TrimSpace(preset))
	if p == "" {
		p = mcrsCarDefaultPreset
	}
	opts := MeshCarouselOptions{
		Preset:    p,
		Radius:    mcrsCarDefaultRadius,
		Height:    mcrsCarDefaultHeight,
		Mounts:    mcrsCarDefaultMounts,
		Rings:     mcrsCarDefaultRings,
		RoofPitch: mcrsCarDefaultRoofPitch,
		SpinAngle: mcrsCarDefaultSpinAngle,
		Segments:  mcrsCarDefaultSegments,
		Seed:      mcrsCarDefaultSeed,
		CanopyA:   "#b8262a",
		CanopyB:   "#f2e6cf",
		Gold:      "#d8aa3c",
		Wood:      "#7a4a2a",
		Light:     "#ffdfa0",
	}
	switch p {
	case CarouselPresetVenetian:
		opts.Radius = 5.2
		opts.Height = 8.0
		opts.Mounts = 10
		opts.Rings = 2
		opts.RoofPitch = 0.45
		opts.CanopyA = "#1c4b7a"
		opts.CanopyB = "#f5ecd8"
		opts.Gold = "#e0b646"
		opts.Wood = "#8b5632"
		opts.Light = "#ffe8b2"
	case CarouselPresetHaunted:
		opts.Radius = 4.0
		opts.Height = 5.0
		opts.Mounts = 8
		opts.Rings = 2
		opts.RoofPitch = 0.40
		opts.CanopyA = "#3b2236"
		opts.CanopyB = "#6e6a5c"
		opts.Gold = "#6d5e3e"
		opts.Wood = "#3b3028"
		opts.Light = "#78e08f"
	case CarouselPresetPlayground:
		opts.Radius = 1.6
		opts.Height = 1.1
		opts.Mounts = 4
		opts.Rings = 1
		opts.RoofPitch = 0.20
		opts.CanopyA = "#d93b30"
		opts.CanopyB = "#2d7dd2"
		opts.Gold = "#b8c2cc"
		opts.Wood = "#e6b83a"
		opts.Light = "#fff3c4"
	case CarouselPresetSteampunk:
		opts.Radius = 4.6
		opts.Height = 6.2
		opts.Mounts = 8
		opts.Rings = 2
		opts.RoofPitch = 0.36
		opts.CanopyA = "#6e3422"
		opts.CanopyB = "#c88a4a"
		opts.Gold = "#d49b38"
		opts.Wood = "#4f311d"
		opts.Light = "#ff9d3a"
	}
	return opts
}

// MeshCarouselReport summarizes a BuildMeshCarousel or WriteMeshCarouselGLB run.
type MeshCarouselReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Radius    float64    `json:"radius"`
	Height    float64    `json:"height"`
	Mounts    int        `json:"mounts"`
	Rings     int        `json:"rings"`
	RoofPitch float64    `json:"roofPitch"`
	SpinAngle float64    `json:"spinAngle"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcrsCarNormalizedOpts struct {
	preset    string
	radius    float64
	height    float64
	mounts    int
	rings     int
	roofPitch float64
	spinRad   float64
	spinAngle float64
	segments  int
	seed      int64
	canopyA   [3]float64
	canopyB   [3]float64
	gold      [3]float64
	wood      [3]float64
	light     [3]float64
}

func mcrsCarNormalizeOptions(opts MeshCarouselOptions) (mcrsCarNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcrsCarDefaultPreset
	}
	switch preset {
	case CarouselPresetVictorian, CarouselPresetVenetian, CarouselPresetHaunted, CarouselPresetPlayground, CarouselPresetSteampunk:
	default:
		return mcrsCarNormalizedOpts{}, fmt.Errorf("gen mesh carousel: unsupported preset %q (want victorian, venetian, haunted, playground, or steampunk)", opts.Preset)
	}

	if !mcrsCarIsFinite(opts.Radius) || opts.Radius < mcrsCarMinRadius || opts.Radius > mcrsCarMaxRadius {
		return mcrsCarNormalizedOpts{}, fmt.Errorf("gen mesh carousel: radius must be in [%.1f, %.1f], got %v", mcrsCarMinRadius, mcrsCarMaxRadius, opts.Radius)
	}
	if !mcrsCarIsFinite(opts.Height) || opts.Height < mcrsCarMinHeight || opts.Height > mcrsCarMaxHeight {
		return mcrsCarNormalizedOpts{}, fmt.Errorf("gen mesh carousel: height must be in [%.1f, %.1f], got %v", mcrsCarMinHeight, mcrsCarMaxHeight, opts.Height)
	}
	if opts.Mounts < mcrsCarMinMounts || opts.Mounts > mcrsCarMaxMounts {
		return mcrsCarNormalizedOpts{}, fmt.Errorf("gen mesh carousel: mounts must be in [%d, %d], got %d", mcrsCarMinMounts, mcrsCarMaxMounts, opts.Mounts)
	}
	if opts.Rings < mcrsCarMinRings || opts.Rings > mcrsCarMaxRings {
		return mcrsCarNormalizedOpts{}, fmt.Errorf("gen mesh carousel: rings must be in [%d, %d], got %d", mcrsCarMinRings, mcrsCarMaxRings, opts.Rings)
	}
	if !mcrsCarIsFinite(opts.RoofPitch) || opts.RoofPitch < mcrsCarMinRoofPitch || opts.RoofPitch > mcrsCarMaxRoofPitch {
		return mcrsCarNormalizedOpts{}, fmt.Errorf("gen mesh carousel: roof-pitch must be in [%.2f, %.2f], got %v", mcrsCarMinRoofPitch, mcrsCarMaxRoofPitch, opts.RoofPitch)
	}
	if !mcrsCarIsFinite(opts.SpinAngle) {
		return mcrsCarNormalizedOpts{}, fmt.Errorf("gen mesh carousel: spin-angle must be finite, got %v", opts.SpinAngle)
	}
	if opts.Segments < mcrsCarMinSegments || opts.Segments > mcrsCarMaxSegments {
		return mcrsCarNormalizedOpts{}, fmt.Errorf("gen mesh carousel: segments must be in [%d, %d], got %d", mcrsCarMinSegments, mcrsCarMaxSegments, opts.Segments)
	}

	def := DefaultMeshCarouselOptionsForPreset(preset)
	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mcrsCarParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	canopyA, err := parseColor(opts.CanopyA, def.CanopyA, "canopy-a")
	if err != nil {
		return mcrsCarNormalizedOpts{}, err
	}
	canopyB, err := parseColor(opts.CanopyB, def.CanopyB, "canopy-b")
	if err != nil {
		return mcrsCarNormalizedOpts{}, err
	}
	gold, err := parseColor(opts.Gold, def.Gold, "gold")
	if err != nil {
		return mcrsCarNormalizedOpts{}, err
	}
	wood, err := parseColor(opts.Wood, def.Wood, "wood")
	if err != nil {
		return mcrsCarNormalizedOpts{}, err
	}
	light, err := parseColor(opts.Light, def.Light, "light")
	if err != nil {
		return mcrsCarNormalizedOpts{}, err
	}

	return mcrsCarNormalizedOpts{
		preset:    preset,
		radius:    opts.Radius,
		height:    opts.Height,
		mounts:    opts.Mounts,
		rings:     opts.Rings,
		roofPitch: opts.RoofPitch,
		spinAngle: opts.SpinAngle,
		spinRad:   opts.SpinAngle * math.Pi / 180.0,
		segments:  opts.Segments,
		seed:      opts.Seed,
		canopyA:   canopyA,
		canopyB:   canopyB,
		gold:      gold,
		wood:      wood,
		light:     light,
	}, nil
}

type mcrsCarBuffers struct {
	wood    mcrsCarSubmesh
	canopyA mcrsCarSubmesh
	canopyB mcrsCarSubmesh
	gold    mcrsCarSubmesh
	light   mcrsCarSubmesh
}

// BuildMeshCarousel constructs a deterministic procedural carousel landmark model.
func BuildMeshCarousel(opts MeshCarouselOptions) (*scenemodel.Built, MeshCarouselReport, error) {
	cfg, err := mcrsCarNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCarouselReport{}, err
	}

	bufs := &mcrsCarBuffers{}
	rng := mcrsCarNewRNG(cfg.seed)

	switch cfg.preset {
	case CarouselPresetVictorian:
		mcrsCarBuildVictorian(cfg, rng, bufs)
	case CarouselPresetVenetian:
		mcrsCarBuildVenetian(cfg, rng, bufs)
	case CarouselPresetHaunted:
		mcrsCarBuildHaunted(cfg, rng, bufs)
	case CarouselPresetPlayground:
		mcrsCarBuildPlayground(cfg, rng, bufs)
	case CarouselPresetSteampunk:
		mcrsCarBuildSteampunk(cfg, rng, bufs)
	}

	woodRough, woodMetal := float32(0.46), float32(0.05)
	canopyRough, canopyMetal := float32(0.62), float32(0.04)
	goldRough, goldMetal := float32(0.24), float32(0.88)
	emissiveGain := float32(2.6)

	switch cfg.preset {
	case CarouselPresetVenetian:
		woodRough = 0.38
		goldRough = 0.20
		goldMetal = 0.92
		emissiveGain = 2.8
	case CarouselPresetHaunted:
		woodRough = 0.78
		canopyRough = 0.85
		goldRough = 0.56
		goldMetal = 0.68
		emissiveGain = 2.2
	case CarouselPresetPlayground:
		woodRough = 0.42
		canopyRough = 0.36
		goldRough = 0.30
		goldMetal = 0.84
		emissiveGain = 1.4
	case CarouselPresetSteampunk:
		woodRough = 0.48
		canopyRough = 0.40
		canopyMetal = 0.55
		goldRough = 0.26
		goldMetal = 0.90
		emissiveGain = 3.0
	}

	type mcrsCarSlot struct {
		name      string
		buf       *mcrsCarSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	lightEmissive := math3d.Vec3{
		X: float32(cfg.light[0]) * emissiveGain,
		Y: float32(cfg.light[1]) * emissiveGain,
		Z: float32(cfg.light[2]) * emissiveGain,
	}

	slots := []mcrsCarSlot{
		{name: "carousel_wood", buf: &bufs.wood, color: cfg.wood, roughness: woodRough, metallic: woodMetal},
		{name: "carousel_canopy_a", buf: &bufs.canopyA, color: cfg.canopyA, roughness: canopyRough, metallic: canopyMetal},
		{name: "carousel_canopy_b", buf: &bufs.canopyB, color: cfg.canopyB, roughness: canopyRough, metallic: canopyMetal},
		{name: "carousel_gold", buf: &bufs.gold, color: cfg.gold, roughness: goldRough, metallic: goldMetal},
		{name: "carousel_light", buf: &bufs.light, color: cfg.light, roughness: 0.18, metallic: 0.0, emissive: lightEmissive},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, sl := range slots {
		if len(sl.buf.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name:        sl.name,
			DoubleSided: sl.name == "carousel_canopy_a" || sl.name == "carousel_canopy_b", // seen from both sides
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: 1.0,
			},
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.buf.positions,
				Normals:   sl.buf.normals,
				UVs:       sl.buf.uvs,
				Indices:   authorwinding.FaceOutward(sl.buf.positions, sl.buf.normals, sl.buf.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("carousel")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCarouselReport{}, fmt.Errorf("gen mesh carousel: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"carousel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "carousel",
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

	rep := MeshCarouselReport{
		Preset:    cfg.preset,
		Radius:    cfg.radius,
		Height:    cfg.height,
		Mounts:    cfg.mounts,
		Rings:     cfg.rings,
		RoofPitch: cfg.roofPitch,
		SpinAngle: cfg.spinAngle,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mcrsCarCleanVec3(bMin),
		BoundsMax: mcrsCarCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCarouselGLB generates a procedural carousel landmark and writes it atomically to outPath.
func WriteMeshCarouselGLB(outPath string, opts MeshCarouselOptions) (MeshCarouselReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCarouselReport{}, errors.New("gen mesh carousel: output path is required")
	}

	built, rep, err := BuildMeshCarousel(opts)
	if err != nil {
		return MeshCarouselReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCarouselReport{}, fmt.Errorf("gen mesh carousel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCarouselReport{}, fmt.Errorf("gen mesh carousel: mkdir: %w", err)
	}
	if err := mcrsCarWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCarouselReport{}, fmt.Errorf("gen mesh carousel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

// mcrsCarBuildVictorian builds a classic gilded Victorian merry-go-round carousel with stepped
// circular wooden turntable, ornate central mirror-drum column, alternating striped scalloped
// canopy roof with brass finial, glowing marquee bulbs, and prancing wooden horses on brass poles.
func mcrsCarBuildVictorian(cfg mcrsCarNormalizedOpts, rng *mcrsCarRNG, b *mcrsCarBuffers) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments

	deckH := mcrsCarClamp(0.085*H, 0.16, 0.55)
	finialH := mcrsCarClamp(0.11*H, 0.18, 0.85)
	canopyRise := mcrsCarClamp(R*cfg.roofPitch, 0.18*H, 0.42*H)
	valanceH := mcrsCarClamp(0.095*H, 0.14, 0.65)
	crownY := H - finialH
	eavesY := crownY - canopyRise
	if eavesY < deckH+0.42*H {
		eavesY = deckH + 0.42*H
		canopyRise = crownY - eavesY
	}
	ceilingY := eavesY - valanceH*0.25

	// 1. Stepped circular wooden turntable platform with gilded brass trim rings.
	mcrsCarAddSteppedPlatform(b, R, deckH, segs, cfg.spinRad)

	// 2. Ornate central mirror-drum column with gilded pilasters and warm column lamps.
	coreR := R * 0.25
	mcrsCarAddCentralDrum(b, coreR, deckH, ceilingY+valanceH*0.35, segs, cfg.spinRad, 8, false, rng)

	// 3. Conical alternating striped scalloped canopy roof, marquee valance, glowing bulbs, and finial.
	canopyR := R * 1.07
	mcrsCarAddStripedCanopy(b, canopyR, coreR*0.55, eavesY, crownY, valanceH, segs, cfg.spinRad, false, rng)
	mcrsCarAddFinial(b, crownY, H, coreR*0.28, segs)

	// 4. Concentric rings of brass poles and prancing wooden carousel horses.
	mcrsCarAddHorseRings(b, cfg, rng, coreR*1.28, R*0.87, deckH, ceilingY, false)
}

// mcrsCarBuildVenetian builds a grand two-story double-decker Venetian carousel with curved
// interior staircase, upper balcony rail, domed Baroque cornice, and two tiers of mounts.
func mcrsCarBuildVenetian(cfg mcrsCarNormalizedOpts, rng *mcrsCarRNG, b *mcrsCarBuffers) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments

	deck1H := mcrsCarClamp(0.065*H, 0.18, 0.55)
	finialH := mcrsCarClamp(0.09*H, 0.22, 0.85)
	crownY := H - finialH
	domeRise := mcrsCarClamp(R*cfg.roofPitch*0.92, 0.14*H, 0.30*H)
	upperEavesY := crownY - domeRise
	valanceH := mcrsCarClamp(0.065*H, 0.14, 0.52)

	// Split lower and upper stories cleanly.
	storySpan := upperEavesY - deck1H
	deck2Y := deck1H + storySpan*0.50
	deck2Thick := mcrsCarClamp(0.032*H, 0.10, 0.28)
	deck2Top := deck2Y + deck2Thick

	// 1. Lower stepped platform.
	mcrsCarAddSteppedPlatform(b, R, deck1H, segs, cfg.spinRad)

	// 2. Central double-height gilded Baroque drum column.
	coreR := R * 0.24
	mcrsCarAddCentralDrum(b, coreR, deck1H, upperEavesY, segs, cfg.spinRad, 10, true, rng)

	// 3. Structural perimeter columns supporting upper balcony.
	outerColCount := 8
	if cfg.mounts > outerColCount {
		outerColCount = cfg.mounts
		if outerColCount > 12 {
			outerColCount = 12
		}
	}
	for i := 0; i < outerColCount; i++ {
		ang := cfg.spinRad + 2.0*math.Pi*float64(i)/float64(outerColCount)
		cx := R * 0.93 * math.Cos(ang)
		cz := R * 0.93 * math.Sin(ang)
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{cx, deck1H, cz},
			mcrsCarVec3{cx, deck2Y, cz},
			R*0.022, R*0.019, 10, ang, false, true, true)
		// Column capital and base collar.
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{cx, deck1H, cz},
			mcrsCarVec3{cx, deck1H + 0.08, cz},
			R*0.036, R*0.028, 10, ang, false, true, true)
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{cx, deck2Y - 0.08, cz},
			mcrsCarVec3{cx, deck2Y, cz},
			R*0.028, R*0.038, 10, ang, false, true, true)
	}

	// 4. Upper balcony floor deck (annular ring from coreR to upperR) + Baroque fascia + railing.
	upperR := R * 0.96
	mcrsCarAddAnnularDeck(&b.wood, coreR*0.95, upperR, deck2Y, deck2Top, segs)
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, deck2Y + deck2Thick*0.5, 0}, mcrsCarVec3{0, 1, 0}, upperR, deck2Thick*0.55, segs, 8)

	// Lower tier marquee bulbs along upper balcony fascia.
	bulbCount := segs
	if bulbCount < 16 {
		bulbCount = 16
	}
	bulbR := mcrsCarClamp(R*0.014, 0.025, 0.075)
	for i := 0; i < bulbCount; i++ {
		ang := cfg.spinRad + 2.0*math.Pi*float64(i)/float64(bulbCount)
		bx := (upperR + bulbR*0.9) * math.Cos(ang)
		bz := (upperR + bulbR*0.9) * math.Sin(ang)
		mcrsCarAddSphere(&b.light, mcrsCarVec3{bx, deck2Y + deck2Thick*0.5, bz}, bulbR, 8, 5)
	}

	// Upper balcony balustrade rail.
	railH := mcrsCarClamp(storySpan*0.18, 0.35, 1.05)
	railR := upperR * 0.96
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, deck2Top + railH, 0}, mcrsCarVec3{0, 1, 0}, railR, R*0.013, segs, 8)
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, deck2Top + railH*0.18, 0}, mcrsCarVec3{0, 1, 0}, railR, R*0.010, segs, 6)
	balusters := segs * 2
	if balusters > 64 {
		balusters = 64
	}
	for i := 0; i < balusters; i++ {
		ang := cfg.spinRad + 2.0*math.Pi*float64(i)/float64(balusters)
		bx := railR * math.Cos(ang)
		bz := railR * math.Sin(ang)
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{bx, deck2Top, bz},
			mcrsCarVec3{bx, deck2Top + railH, bz},
			R*0.008, R*0.007, 6, ang, false, false, false)
	}

	// 5. Curved interior staircase wrapping around the central drum from deck1H to deck2Top.
	mcrsCarAddCurvedStaircase(b, coreR*1.04, coreR*1.48, deck1H, deck2Top, cfg.spinRad+0.35, math.Pi*0.72, 14)

	// 6. Domed Baroque cornice roof + alternating striped canopy + finial.
	mcrsCarAddBaroqueDome(b, upperR*1.06, coreR*0.52, upperEavesY, crownY, valanceH, segs, cfg.spinRad)
	mcrsCarAddFinial(b, crownY, H, coreR*0.30, segs)

	// 7. Horses on both lower deck and upper balcony.
	mcrsCarAddHorseRings(b, cfg, rng, coreR*1.58, R*0.84, deck1H, deck2Y, false)
	upperCfg := cfg
	upperCfg.rings = 1
	upperCfg.mounts = cfg.mounts
	if upperCfg.mounts > 10 {
		upperCfg.mounts = 10
	}
	upperCfg.spinRad = cfg.spinRad + math.Pi/float64(upperCfg.mounts)
	mcrsCarAddHorseRings(b, upperCfg, rng, coreR*1.45, upperR*0.80, deck2Top, upperEavesY-valanceH*0.2, false)
}

// mcrsCarBuildHaunted builds a weathered tilted dark-carnival carousel with chipped faded canopy,
// bent poles, missing horses, and flickering eerie hanging lantern lights.
func mcrsCarBuildHaunted(cfg mcrsCarNormalizedOpts, rng *mcrsCarRNG, b *mcrsCarBuffers) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments

	deckH := mcrsCarClamp(0.08*H, 0.16, 0.50)
	finialH := mcrsCarClamp(0.11*H, 0.18, 0.80)
	canopyRise := mcrsCarClamp(R*cfg.roofPitch, 0.16*H, 0.40*H)
	valanceH := mcrsCarClamp(0.095*H, 0.14, 0.60)
	crownY := H - finialH
	eavesY := crownY - canopyRise
	if eavesY < deckH+0.40*H {
		eavesY = deckH + 0.40*H
	}
	ceilingY := eavesY - valanceH*0.20

	// 1. Weathered circular deck with slightly uneven trim.
	mcrsCarAddSteppedPlatform(b, R, deckH, segs, cfg.spinRad)

	// 2. Central column with cracked trim and crooked lanterns.
	coreR := R * 0.24
	mcrsCarAddCentralDrum(b, coreR, deckH, ceilingY+valanceH*0.25, segs, cfg.spinRad, 6, false, rng)

	// 3. Chipped, weathered canopy (some alternating sectors missing or sagging deterministically).
	canopyR := R * 1.06
	mcrsCarAddStripedCanopy(b, canopyR, coreR*0.52, eavesY, crownY, valanceH, segs, cfg.spinRad, true, rng)

	// Tilted iron finial spire reaching Y = H.
	tiltX := (rng.Float64() - 0.5) * 0.18 * coreR
	tiltZ := (rng.Float64() - 0.5) * 0.18 * coreR
	mcrsCarAddCylinderOriented(&b.gold,
		mcrsCarVec3{0, crownY, 0},
		mcrsCarVec3{tiltX, H, tiltZ},
		coreR*0.18, coreR*0.03, 8, 0, false, true, true)
	mcrsCarAddSphere(&b.gold, mcrsCarVec3{tiltX * 0.55, crownY + (H-crownY)*0.55, tiltZ * 0.55}, coreR*0.18, 8, 6)

	// 4. Bent poles with some missing horses.
	mcrsCarAddHorseRings(b, cfg, rng, coreR*1.28, R*0.86, deckH, ceilingY, true)

	// 5. Eerie flickering hanging lantern cages around the eaves.
	lanternCount := 6
	if cfg.mounts > lanternCount {
		lanternCount = cfg.mounts
		if lanternCount > 12 {
			lanternCount = 12
		}
	}
	for i := 0; i < lanternCount; i++ {
		if rng.Float64() < 0.22 {
			continue // missing/broken lantern
		}
		ang := cfg.spinRad + 2.0*math.Pi*float64(i)/float64(lanternCount)
		lx := (canopyR * 0.96) * math.Cos(ang)
		lz := (canopyR * 0.96) * math.Sin(ang)
		drop := valanceH * (0.55 + rng.Float64()*0.45)
		topPt := mcrsCarVec3{lx, eavesY - valanceH*0.15, lz}
		botPt := mcrsCarVec3{lx + (rng.Float64()-0.5)*0.08, eavesY - valanceH*0.15 - drop, lz + (rng.Float64()-0.5)*0.08}
		mcrsCarAddCylinderOriented(&b.gold, topPt, botPt, R*0.005, R*0.005, 6, 0, false, false, false)
		// Lantern cage cap + glowing orb.
		lanR := mcrsCarClamp(R*0.032, 0.05, 0.14)
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{botPt.x, botPt.y + lanR*0.9, botPt.z},
			mcrsCarVec3{botPt.x, botPt.y + lanR*1.3, botPt.z},
			lanR*1.15, lanR*0.35, 6, ang, true, true, true)
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{botPt.x, botPt.y - lanR*1.1, botPt.z},
			mcrsCarVec3{botPt.x, botPt.y - lanR*0.85, botPt.z},
			lanR*0.85, lanR*1.05, 6, ang, true, true, true)
		mcrsCarAddSphere(&b.light, botPt, lanR*0.72, 8, 6)
	}
}

// mcrsCarBuildPlayground builds a compact park steel-pipe spinning roundabout with curved safety
// handrails, alternating painted deck wedges, and central push-wheel column.
func mcrsCarBuildPlayground(cfg mcrsCarNormalizedOpts, rng *mcrsCarRNG, b *mcrsCarBuffers) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments

	pivotH := mcrsCarClamp(0.09*H, 0.05, 0.18)
	deckThick := mcrsCarClamp(0.08*H, 0.04, 0.14)
	deckTop := pivotH + deckThick
	railTop := H * 0.92
	if railTop < deckTop+0.25*H {
		railTop = deckTop + 0.25*H
	}
	pipeR := mcrsCarClamp(R*0.024, 0.018, 0.055)

	// 1. Grounded steel pivot base (Y = 0).
	mcrsCarAddCylinderOriented(&b.gold,
		mcrsCarVec3{0, 0, 0},
		mcrsCarVec3{0, pivotH, 0},
		R*0.24, R*0.18, segs, 0, false, true, true)

	// 2. Painted circular spinning deck + steel rim bumper.
	mcrsCarAddCylinderOriented(&b.wood,
		mcrsCarVec3{0, pivotH, 0},
		mcrsCarVec3{0, deckTop, 0},
		R, R, segs, cfg.spinRad, false, true, true)
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, pivotH + deckThick*0.5, 0}, mcrsCarVec3{0, 1, 0}, R, deckThick*0.48, segs, 8)

	// Alternating painted wedge grip plates on top of the deck (canopyA and canopyB).
	wedges := cfg.mounts * 2
	if wedges < 6 {
		wedges = 6
	}
	if wedges%2 != 0 {
		wedges++
	}
	wedgeY0 := deckTop
	wedgeY1 := deckTop + deckThick*0.18
	for i := 0; i < wedges; i++ {
		a0 := cfg.spinRad + 2.0*math.Pi*float64(i)/float64(wedges)
		a1 := cfg.spinRad + 2.0*math.Pi*float64(i+1)/float64(wedges)
		target := &b.canopyA
		if i%2 == 1 {
			target = &b.canopyB
		}
		mcrsCarAddDeckSector(target, R*0.22, R*0.92, wedgeY0, wedgeY1, a0+0.03, a1-0.03)
	}

	// 3. Central steel push-wheel column reaching exact Y = H.
	hubTop := H - pipeR*1.2
	mcrsCarAddCylinderOriented(&b.gold,
		mcrsCarVec3{0, deckTop, 0},
		mcrsCarVec3{0, hubTop, 0},
		R*0.055, R*0.045, 12, 0, false, true, true)
	// Central push wheel ring & spokes.
	wheelR := R * 0.30
	wheelY := deckTop + (hubTop-deckTop)*0.78
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, wheelY, 0}, mcrsCarVec3{0, 1, 0}, wheelR, pipeR*0.85, segs, 8)
	for s := 0; s < 4; s++ {
		ang := cfg.spinRad + float64(s)*math.Pi*0.5
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{0, wheelY, 0},
			mcrsCarVec3{wheelR * math.Cos(ang), wheelY, wheelR * math.Sin(ang)},
			pipeR*0.65, pipeR*0.65, 8, 0, false, false, false)
	}
	// Reflective safety cap at exact Y = H.
	mcrsCarAddSphere(&b.light, mcrsCarVec3{0, H - pipeR*1.1, 0}, pipeR*1.1, 10, 6)

	// 4. Curved steel-pipe safety handrails (U-bays around the deck perimeter).
	bays := cfg.mounts
	if bays > 8 {
		bays = 8
	}
	baySpan := (2.0 * math.Pi / float64(bays)) * 0.56
	railR := R * 0.90
	innerR := R * 0.44
	for i := 0; i < bays; i++ {
		centerAng := cfg.spinRad + 2.0*math.Pi*float64(i)/float64(bays) + (rng.Float64()-0.5)*0.02
		a0 := centerAng - baySpan*0.5
		a1 := centerAng + baySpan*0.5

		// Two outer vertical posts + curved top rail arc.
		for _, a := range []float64{a0, a1} {
			px := railR * math.Cos(a)
			pz := railR * math.Sin(a)
			mcrsCarAddCylinderOriented(&b.gold,
				mcrsCarVec3{px, deckTop, pz},
				mcrsCarVec3{px, railTop, pz},
				pipeR, pipeR, 8, a, false, true, true)
			mcrsCarAddSphere(&b.light, mcrsCarVec3{px, railTop, pz}, pipeR*1.15, 8, 5)
		}
		// Curved perimeter rail segments.
		arcSteps := 6
		for k := 0; k < arcSteps; k++ {
			t0 := a0 + (a1-a0)*float64(k)/float64(arcSteps)
			t1 := a0 + (a1-a0)*float64(k+1)/float64(arcSteps)
			mcrsCarAddCylinderOriented(&b.gold,
				mcrsCarVec3{railR * math.Cos(t0), railTop, railR * math.Sin(t0)},
				mcrsCarVec3{railR * math.Cos(t1), railTop, railR * math.Sin(t1)},
				pipeR, pipeR, 8, 0, false, true, true)
			// Mid-height safety bar.
			midY := deckTop + (railTop-deckTop)*0.52
			mcrsCarAddCylinderOriented(&b.gold,
				mcrsCarVec3{railR * math.Cos(t0), midY, railR * math.Sin(t0)},
				mcrsCarVec3{railR * math.Cos(t1), midY, railR * math.Sin(t1)},
				pipeR*0.78, pipeR*0.78, 8, 0, false, true, true)
		}
		// Radial divider bar sloping down to inner deck.
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{railR * math.Cos(centerAng), railTop, railR * math.Sin(centerAng)},
			mcrsCarVec3{innerR * math.Cos(centerAng), deckTop + (railTop-deckTop)*0.45, innerR * math.Sin(centerAng)},
			pipeR*0.85, pipeR*0.85, 8, 0, false, true, true)
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{innerR * math.Cos(centerAng), deckTop, innerR * math.Sin(centerAng)},
			mcrsCarVec3{innerR * math.Cos(centerAng), deckTop + (railTop-deckTop)*0.45, innerR * math.Sin(centerAng)},
			pipeR*0.85, pipeR*0.85, 8, 0, false, true, true)
	}
}

// mcrsCarBuildSteampunk builds an ornate copper-and-brass clockwork carousel with exposed top
// gear-crown, airship-style gondolas, riveted deck, and glowing amber filament lamps.
func mcrsCarBuildSteampunk(cfg mcrsCarNormalizedOpts, rng *mcrsCarRNG, b *mcrsCarBuffers) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments

	deckH := mcrsCarClamp(0.08*H, 0.18, 0.55)
	crownGearH := mcrsCarClamp(0.14*H, 0.25, 1.0)
	canopyRise := mcrsCarClamp(R*cfg.roofPitch, 0.16*H, 0.36*H)
	valanceH := mcrsCarClamp(0.085*H, 0.14, 0.58)
	crownY := H - crownGearH
	eavesY := crownY - canopyRise
	if eavesY < deckH+0.42*H {
		eavesY = deckH + 0.42*H
	}
	ceilingY := eavesY - valanceH*0.20

	// 1. Stepped riveted turntable deck.
	mcrsCarAddSteppedPlatform(b, R, deckH, segs, cfg.spinRad)

	// 2. Central brass boiler & clockwork column with horizontal driving gears.
	coreR := R * 0.26
	mcrsCarAddCentralDrum(b, coreR, deckH, ceilingY+valanceH*0.30, segs, cfg.spinRad, 8, true, rng)
	mcrsCarAddGear(&b.gold, mcrsCarVec3{0, deckH + (ceilingY-deckH)*0.22, 0}, mcrsCarVec3{0, 1, 0}, coreR*1.28, coreR*0.25, 16)
	mcrsCarAddGear(&b.gold, mcrsCarVec3{0, deckH + (ceilingY-deckH)*0.78, 0}, mcrsCarVec3{0, 1, 0}, coreR*1.18, coreR*0.22, 14)

	// 3. Copper-and-burgundy ribbed canopy with brass ribs and marquee filament lamps.
	canopyR := R * 1.08
	mcrsCarAddStripedCanopy(b, canopyR, coreR*0.58, eavesY, crownY, valanceH, segs, cfg.spinRad, false, rng)

	// 4. Exposed clockwork top gear-crown reaching exact Y = H.
	mcrsCarAddGear(&b.gold, mcrsCarVec3{0, crownY + crownGearH*0.20, 0}, mcrsCarVec3{0, 1, 0}, coreR*1.10, crownGearH*0.18, 16)
	mcrsCarAddGear(&b.gold, mcrsCarVec3{0, crownY + crownGearH*0.48, 0}, mcrsCarVec3{0, 1, 0}, coreR*0.72, crownGearH*0.16, 12)
	// Four vertical interlocking bevel gears around the crown.
	for i := 0; i < 4; i++ {
		ang := cfg.spinRad + float64(i)*math.Pi*0.5
		gx := coreR * 0.85 * math.Cos(ang)
		gz := coreR * 0.85 * math.Sin(ang)
		mcrsCarAddGear(&b.gold, mcrsCarVec3{gx, crownY + crownGearH*0.35, gz}, mcrsCarVec3{math.Cos(ang), 0, math.Sin(ang)}, coreR*0.34, coreR*0.12, 10)
	}
	// Central brass lightning-rod spire + amber beacon at exact Y = H.
	mcrsCarAddCylinderOriented(&b.gold,
		mcrsCarVec3{0, crownY, 0},
		mcrsCarVec3{0, H - coreR*0.16, 0},
		coreR*0.14, coreR*0.04, 10, 0, false, true, true)
	mcrsCarAddSphere(&b.light, mcrsCarVec3{0, H - coreR*0.14, 0}, coreR*0.14, 10, 6)

	// 5. Airship-style gondolas suspended on brass struts in concentric rings.
	ringCount := cfg.rings
	minR := coreR * 1.38
	maxR := R * 0.84
	for ring := 0; ring < ringCount; ring++ {
		t := 0.5
		if ringCount > 1 {
			t = float64(ring) / float64(ringCount-1)
		}
		rr := minR + (maxR-minR)*t
		count := cfg.mounts
		if ringCount > 1 && ring == 0 && count > 4 {
			count = (count*2 + 2) / 3
		}
		ringPhase := cfg.spinRad + float64(ring)*math.Pi/float64(count)
		gScale := mcrsCarClamp(R*0.15, 0.25, 0.95)
		for i := 0; i < count; i++ {
			ang := ringPhase + 2.0*math.Pi*float64(i)/float64(count)
			bob := 0.5 + 0.5*math.Sin(2.0*ang+float64(ring)*1.1+rng.Float64()*0.25)
			gY := deckH + (ceilingY-deckH)*(0.26+0.20*bob)
			mcrsCarAddAirshipGondola(b, rr, gY, ceilingY, ang, gScale)
		}
	}
}

// ---------------------------------------------------------------------------
// Architectural & Sculpted Component Builders
// ---------------------------------------------------------------------------

func mcrsCarAddSteppedPlatform(b *mcrsCarBuffers, R, deckH float64, segs int, spinRad float64) {
	step1H := deckH * 0.48
	step2H := deckH
	profile := []mcrsCarProfilePt{
		{y: 0.0, r: R * 1.06},
		{y: step1H, r: R * 1.06},
		{y: step1H, r: R * 1.00},
		{y: step2H, r: R * 1.00},
	}
	mcrsCarAddLathe(&b.wood, profile, segs, true, true)
	// Brass nosing rings around both steps.
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, step1H, 0}, mcrsCarVec3{0, 1, 0}, R*1.055, deckH*0.075, segs, 6)
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, step2H, 0}, mcrsCarVec3{0, 1, 0}, R*0.995, deckH*0.085, segs, 6)

	// Decorative radial brass floor trim strips on turntable deck.
	strips := 8
	for i := 0; i < strips; i++ {
		ang := spinRad + 2.0*math.Pi*float64(i)/float64(strips)
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{R * 0.25 * math.Cos(ang), step2H + 0.005, R * 0.25 * math.Sin(ang)},
			mcrsCarVec3{R * 0.98 * math.Cos(ang), step2H + 0.005, R * 0.98 * math.Sin(ang)},
			deckH*0.04, deckH*0.04, 6, 0, false, false, false)
	}
}

func mcrsCarAddCentralDrum(b *mcrsCarBuffers, coreR, y0, y1 float64, segs int, spinRad float64, pilasters int, ornate bool, rng *mcrsCarRNG) {
	span := y1 - y0
	if span <= 0.05 {
		return
	}
	// Main wooden mirror-drum core.
	profile := []mcrsCarProfilePt{
		{y: y0, r: coreR * 1.18},
		{y: y0 + span*0.08, r: coreR * 1.15},
		{y: y0 + span*0.12, r: coreR * 1.00},
		{y: y0 + span*0.86, r: coreR * 0.98},
		{y: y0 + span*0.92, r: coreR * 1.14},
		{y: y1, r: coreR * 1.22},
	}
	mcrsCarAddLathe(&b.wood, profile, segs, false, true)

	// Gilded base, waist, and capital moldings.
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, y0 + span*0.11, 0}, mcrsCarVec3{0, 1, 0}, coreR*1.06, coreR*0.075, segs, 6)
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, y0 + span*0.50, 0}, mcrsCarVec3{0, 1, 0}, coreR*1.01, coreR*0.055, segs, 6)
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, y0 + span*0.89, 0}, mcrsCarVec3{0, 1, 0}, coreR*1.08, coreR*0.08, segs, 6)

	// Vertical gilded pilasters and recessed mirror panels / warm sconce lamps.
	if pilasters < 4 {
		pilasters = 4
	}
	lampR := mcrsCarClamp(coreR*0.065, 0.03, 0.09)
	for i := 0; i < pilasters; i++ {
		ang := spinRad + 2.0*math.Pi*float64(i)/float64(pilasters)
		px := coreR * 1.01 * math.Cos(ang)
		pz := coreR * 1.01 * math.Sin(ang)
		mcrsCarAddCylinderOriented(&b.gold,
			mcrsCarVec3{px, y0 + span*0.10, pz},
			mcrsCarVec3{px, y0 + span*0.90, pz},
			coreR*0.055, coreR*0.05, 8, ang, false, true, true)

		// Warm glowing sconce bulb between pilasters.
		midAng := ang + math.Pi/float64(pilasters)
		lx := (coreR*1.02 + lampR) * math.Cos(midAng)
		lz := (coreR*1.02 + lampR) * math.Sin(midAng)
		ly := y0 + span*(0.64+(rng.Float64()-0.5)*0.02)
		mcrsCarAddSphere(&b.light, mcrsCarVec3{lx, ly, lz}, lampR, 8, 5)
		if ornate {
			mcrsCarAddSphere(&b.light, mcrsCarVec3{lx, y0 + span*0.30, lz}, lampR*0.85, 8, 5)
		}
	}
}

func mcrsCarAddStripedCanopy(b *mcrsCarBuffers, outerR, crownR, eavesY, crownY, valanceH float64, segs int, spinRad float64, haunted bool, rng *mcrsCarRNG) {
	stripes := segs
	if stripes < 12 {
		stripes = 12
	}
	if stripes%2 != 0 {
		stripes++
	}
	rings := 5
	for i := 0; i < stripes; i++ {
		// Haunted preset deterministically drops a few chipped canopy wedges.
		if haunted && rng.Float64() < 0.16 {
			continue
		}
		a0 := spinRad + 2.0*math.Pi*float64(i)/float64(stripes)
		a1 := spinRad + 2.0*math.Pi*float64(i+1)/float64(stripes)
		target := &b.canopyA
		if i%2 == 1 {
			target = &b.canopyB
		}

		// Gently concave conical canopy slope from eaves to crown + underside ceiling.
		droop := 0.0
		if haunted {
			droop = (rng.Float64() - 0.5) * valanceH * 0.35
		}
		for rIdx := 0; rIdx < rings; rIdx++ {
			t0 := float64(rIdx) / float64(rings)
			t1 := float64(rIdx+1) / float64(rings)
			rad0 := outerR + (crownR-outerR)*t0
			rad1 := outerR + (crownR-outerR)*t1
			// Concave tent sag curve.
			sag0 := -0.08 * (crownY - eavesY) * math.Sin(math.Pi*t0)
			sag1 := -0.08 * (crownY - eavesY) * math.Sin(math.Pi*t1)
			y0 := eavesY + (crownY-eavesY)*t0 + sag0 + droop*(1.0-t0)
			y1 := eavesY + (crownY-eavesY)*t1 + sag1 + droop*(1.0-t1)
			mcrsCarAddConicalPatch(target, rad0, y0, rad1, y1, a0, a1, true)
			// Underside ceiling surface.
			mcrsCarAddConicalPatch(target, rad0, y0-0.03, rad1, y1-0.03, a0, a1, false)
		}

		// Scalloped hanging valance skirt below eaves.
		vTop := eavesY + droop
		vBot := eavesY - valanceH + droop
		if haunted && rng.Float64() < 0.30 {
			vBot += valanceH * 0.45 // torn valance tab
		}
		mcrsCarAddScallopTab(target, outerR*0.995, vTop, vBot, a0, a1)
	}

	// Gilded marquee cornice rings (upper & lower bands around valance).
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, eavesY, 0}, mcrsCarVec3{0, 1, 0}, outerR*1.005, valanceH*0.12, segs, 6)
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, eavesY - valanceH*0.58, 0}, mcrsCarVec3{0, 1, 0}, outerR*0.995, valanceH*0.09, segs, 6)
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, crownY, 0}, mcrsCarVec3{0, 1, 0}, crownR*1.04, valanceH*0.14, segs, 6)

	// Perimeter marquee glowing rim bulbs.
	bulbCount := stripes
	bulbR := mcrsCarClamp(outerR*0.015, 0.025, 0.08)
	for i := 0; i < bulbCount; i++ {
		if haunted && rng.Float64() < 0.55 {
			continue // burned out bulbs on haunted carousel
		}
		ang := spinRad + 2.0*math.Pi*(float64(i)+0.5)/float64(bulbCount)
		bx := (outerR*1.015 + bulbR*0.6) * math.Cos(ang)
		bz := (outerR*1.015 + bulbR*0.6) * math.Sin(ang)
		mcrsCarAddSphere(&b.light, mcrsCarVec3{bx, eavesY - valanceH*0.28, bz}, bulbR, 8, 5)
	}
}

func mcrsCarAddBaroqueDome(b *mcrsCarBuffers, outerR, crownR, eavesY, crownY, valanceH float64, segs int, spinRad float64) {
	stripes := segs
	if stripes < 16 {
		stripes = 16
	}
	if stripes%2 != 0 {
		stripes++
	}
	rings := 6
	for i := 0; i < stripes; i++ {
		a0 := spinRad + 2.0*math.Pi*float64(i)/float64(stripes)
		a1 := spinRad + 2.0*math.Pi*float64(i+1)/float64(stripes)
		target := &b.canopyA
		if i%2 == 1 {
			target = &b.canopyB
		}
		for rIdx := 0; rIdx < rings; rIdx++ {
			t0 := float64(rIdx) / float64(rings)
			t1 := float64(rIdx+1) / float64(rings)
			// Baroque ogee-domed profile.
			r0 := crownR + (outerR-crownR)*math.Cos(t0*math.Pi*0.5)
			r1 := crownR + (outerR-crownR)*math.Cos(t1*math.Pi*0.5)
			y0 := eavesY + (crownY-eavesY)*math.Sin(t0*math.Pi*0.5)
			y1 := eavesY + (crownY-eavesY)*math.Sin(t1*math.Pi*0.5)
			mcrsCarAddConicalPatch(target, r0, y0, r1, y1, a0, a1, true)
			mcrsCarAddConicalPatch(target, r0, y0-0.03, r1, y1-0.03, a0, a1, false)
		}
		mcrsCarAddScallopTab(target, outerR*0.995, eavesY, eavesY-valanceH, a0, a1)
	}
	// Rich Baroque gold cornice moldings & ribs.
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, eavesY, 0}, mcrsCarVec3{0, 1, 0}, outerR*1.01, valanceH*0.18, segs, 8)
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, eavesY - valanceH*0.60, 0}, mcrsCarVec3{0, 1, 0}, outerR*0.995, valanceH*0.12, segs, 6)
	mcrsCarAddTorusOriented(&b.gold, mcrsCarVec3{0, crownY, 0}, mcrsCarVec3{0, 1, 0}, crownR*1.06, valanceH*0.16, segs, 6)

	bulbR := mcrsCarClamp(outerR*0.015, 0.025, 0.08)
	for i := 0; i < stripes; i++ {
		ang := spinRad + 2.0*math.Pi*(float64(i)+0.5)/float64(stripes)
		bx := (outerR*1.02 + bulbR*0.5) * math.Cos(ang)
		bz := (outerR*1.02 + bulbR*0.5) * math.Sin(ang)
		mcrsCarAddSphere(&b.light, mcrsCarVec3{bx, eavesY - valanceH*0.30, bz}, bulbR, 8, 5)
	}
}

func mcrsCarAddFinial(b *mcrsCarBuffers, baseY, topY, baseR float64, segs int) {
	span := topY - baseY
	if span <= 0.02 {
		return
	}
	fSegs := segs
	if fSegs > 20 {
		fSegs = 20
	}
	profile := []mcrsCarProfilePt{
		{y: baseY, r: baseR * 1.15},
		{y: baseY + span*0.14, r: baseR * 0.72},
		{y: baseY + span*0.26, r: baseR * 0.36},
		{y: baseY + span*0.42, r: baseR * 0.78},
		{y: baseY + span*0.56, r: baseR * 0.28},
		{y: baseY + span*0.78, r: baseR * 0.14},
		{y: topY, r: baseR * 0.02},
	}
	mcrsCarAddLathe(&b.gold, profile, fSegs, false, true)
}

func mcrsCarAddAnnularDeck(m *mcrsCarSubmesh, rIn, rOut, y0, y1 float64, segs int) {
	if rOut <= rIn || y1 <= y0 {
		return
	}
	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Top ring face (+Y).
		p00 := mcrsCarVec3{rIn * c0, y1, rIn * s0}
		p10 := mcrsCarVec3{rOut * c0, y1, rOut * s0}
		p11 := mcrsCarVec3{rOut * c1, y1, rOut * s1}
		p01 := mcrsCarVec3{rIn * c1, y1, rIn * s1}
		mcrsCarAddQuadN(m, p00, p01, p11, p10, mcrsCarVec3{0, 1, 0}, u0, 0, u1, 1)

		// Bottom ring face (-Y).
		b00 := mcrsCarVec3{rIn * c0, y0, rIn * s0}
		b10 := mcrsCarVec3{rOut * c0, y0, rOut * s0}
		b11 := mcrsCarVec3{rOut * c1, y0, rOut * s1}
		b01 := mcrsCarVec3{rIn * c1, y0, rIn * s1}
		mcrsCarAddQuadN(m, b00, b10, b11, b01, mcrsCarVec3{0, -1, 0}, u0, 0, u1, 1)

		// Outer rim.
		n0 := mcrsCarVec3{c0, 0, s0}
		n1 := mcrsCarVec3{c1, 0, s1}
		va := m.AddVertex(b10.x, b10.y, b10.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b11.x, b11.y, b11.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(p11.x, p11.y, p11.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(p10.x, p10.y, p10.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddTri(va, vd, vc)
		m.AddTri(va, vc, vb)
	}
}

func mcrsCarAddCurvedStaircase(b *mcrsCarBuffers, rIn, rOut, y0, y1, startAng, sweepAng float64, steps int) {
	if steps < 4 || y1 <= y0 || rOut <= rIn {
		return
	}
	stepH := (y1 - y0) / float64(steps)
	midR := 0.5 * (rIn + rOut)
	treadW := rOut - rIn
	railH := mcrsCarClamp((y1-y0)*0.30, 0.35, 0.95)
	var prevRail mcrsCarVec3
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps)
		ang := startAng + sweepAng*t
		ty := y0 + stepH*float64(i+1)
		cx := midR * math.Cos(ang)
		cz := midR * math.Sin(ang)
		radDir := mcrsCarVec3{math.Cos(ang), 0, math.Sin(ang)}
		tanDir := mcrsCarVec3{-math.Sin(ang), 0, math.Cos(ang)}
		treadD := midR * (sweepAng / float64(steps)) * 1.15
		mcrsCarAddBoxBasis(&b.wood, mcrsCarVec3{cx, ty - stepH*0.35, cz}, radDir, mcrsCarVec3{0, 1, 0}, tanDir, treadW, stepH*0.7, treadD)

		// Outer brass balustrade post & curved handrail.
		px := (rOut - 0.03) * math.Cos(ang)
		pz := (rOut - 0.03) * math.Sin(ang)
		topPt := mcrsCarVec3{px, ty + railH, pz}
		mcrsCarAddCylinderOriented(&b.gold, mcrsCarVec3{px, ty, pz}, topPt, 0.018, 0.016, 6, ang, false, false, true)
		if i > 0 {
			mcrsCarAddCylinderOriented(&b.gold, prevRail, topPt, 0.024, 0.024, 6, 0, false, true, true)
		}
		prevRail = topPt
	}
}

func mcrsCarAddHorseRings(b *mcrsCarBuffers, cfg mcrsCarNormalizedOpts, rng *mcrsCarRNG, minR, maxR, deckY, ceilY float64, haunted bool) {
	if ceilY <= deckY+0.2 || maxR <= minR {
		return
	}
	ringCount := cfg.rings
	span := ceilY - deckY
	poleR := mcrsCarClamp(cfg.radius*0.0085, 0.014, 0.045)
	horseScale := mcrsCarClamp(math.Min(cfg.radius*0.145, span*0.34), 0.20, 0.95)

	for ring := 0; ring < ringCount; ring++ {
		t := 0.5
		if ringCount > 1 {
			t = float64(ring) / float64(ringCount-1)
		}
		rr := minR + (maxR-minR)*t
		count := cfg.mounts
		if ringCount > 1 && ring == 0 && count > 4 {
			count = (count*2 + 2) / 3
		}
		phase := cfg.spinRad + float64(ring)*math.Pi/float64(count)
		for i := 0; i < count; i++ {
			ang := phase + 2.0*math.Pi*float64(i)/float64(count)
			px := rr * math.Cos(ang)
			pz := rr * math.Sin(ang)

			// Haunted poles bend slightly and occasionally miss their horse.
			bendX, bendZ := 0.0, 0.0
			if haunted {
				bendX = (rng.Float64() - 0.5) * 0.14 * cfg.radius * 0.25
				bendZ = (rng.Float64() - 0.5) * 0.14 * cfg.radius * 0.25
			}
			pBot := mcrsCarVec3{px, deckY, pz}
			pTop := mcrsCarVec3{px + bendX, ceilY, pz + bendZ}
			mcrsCarAddCylinderOriented(&b.gold, pBot, pTop, poleR, poleR, 8, ang, false, false, false)

			if haunted && rng.Float64() < 0.28 {
				continue // missing horse on haunted pole
			}

			// Alternating prancing height along the ring.
			wave := 0.5 + 0.5*math.Sin(float64(i)*math.Pi+float64(ring)*1.3+cfg.spinRad*2.0)
			if count%2 == 1 {
				wave = 0.5 + 0.5*math.Sin(2.0*ang+float64(ring)*1.1)
			}
			frac := 0.34 + 0.18*wave
			center := mcrsCarAdd(pBot, mcrsCarScale(mcrsCarSub(pTop, pBot), frac))

			// Tangent forward direction (counter-clockwise carousel travel).
			fwd := mcrsCarVec3{-math.Sin(ang), 0, math.Cos(ang)}
			right := mcrsCarVec3{math.Cos(ang), 0, math.Sin(ang)}
			up := mcrsCarVec3{0, 1, 0}
			mcrsCarAddStylizedHorse(b, center, fwd, right, up, horseScale, i%2 == 0)
		}
	}
}

// mcrsCarAddStylizedHorse sculpts a stylized prancing wooden carousel horse facing fwd.
func mcrsCarAddStylizedHorse(b *mcrsCarBuffers, center, fwd, right, up mcrsCarVec3, scale float64, altCoat bool) {
	pt := func(fx, uy, rz float64) mcrsCarVec3 {
		return mcrsCarAdd(center, mcrsCarAdd(
			mcrsCarScale(fwd, fx*scale),
			mcrsCarAdd(mcrsCarScale(up, uy*scale), mcrsCarScale(right, rz*scale)),
		))
	}

	coat := &b.wood
	saddle := &b.canopyA
	mane := &b.canopyB
	if altCoat {
		coat = &b.canopyB
		saddle = &b.canopyA
		mane = &b.wood
	}

	// Torso barrel (slightly pitched up for prancing pose).
	mcrsCarAddCylinderOriented(coat, pt(-0.52, -0.04, 0), pt(0.48, 0.08, 0), 0.22*scale, 0.24*scale, 10, 0, false, true, true)
	mcrsCarAddSphere(coat, pt(-0.50, -0.03, 0), 0.22*scale, 8, 6)
	mcrsCarAddSphere(coat, pt(0.46, 0.08, 0), 0.24*scale, 8, 6)

	// Saddle blanket + gilded trim.
	mcrsCarAddCylinderOriented(saddle, pt(-0.18, 0.02, 0), pt(0.20, 0.06, 0), 0.255*scale, 0.255*scale, 10, 0, false, true, true)
	mcrsCarAddBoxBasis(&b.gold, pt(0.01, 0.24, 0), fwd, up, right, 0.28*scale, 0.08*scale, 0.30*scale)

	// Arched neck, sculpted head, muzzle, ears, and flowing crest mane.
	mcrsCarAddCylinderOriented(coat, pt(0.36, 0.14, 0), pt(0.62, 0.62, 0), 0.18*scale, 0.12*scale, 8, 0, false, true, true)
	mcrsCarAddCylinderOriented(coat, pt(0.56, 0.62, 0), pt(0.92, 0.44, 0), 0.13*scale, 0.08*scale, 8, 0, false, true, true)
	// Ears.
	mcrsCarAddCylinderOriented(coat, pt(0.58, 0.68, 0.07), pt(0.62, 0.82, 0.09), 0.035*scale, 0.01*scale, 6, 0, false, false, true)
	mcrsCarAddCylinderOriented(coat, pt(0.58, 0.68, -0.07), pt(0.62, 0.82, -0.09), 0.035*scale, 0.01*scale, 6, 0, false, false, true)
	// Flowing mane ridge.
	mcrsCarAddCylinderOriented(mane, pt(0.28, 0.26, 0), pt(0.52, 0.68, 0), 0.08*scale, 0.05*scale, 6, 0, false, true, true)

	// Flowing arched tail.
	mcrsCarAddCylinderOriented(mane, pt(-0.62, 0.04, 0), pt(-0.92, -0.18, 0), 0.08*scale, 0.05*scale, 6, 0, false, true, true)
	mcrsCarAddCylinderOriented(mane, pt(-0.90, -0.16, 0), pt(-1.02, -0.44, 0), 0.055*scale, 0.025*scale, 6, 0, false, true, true)

	// Four prancing legs with gilded hooves.
	for _, side := range []float64{-0.13, 0.13} {
		// Raised front leg (upper + bent forearm + hoof).
		lift := 0.05
		if side < 0 {
			lift = 0.14
		}
		knee := pt(0.62, -0.18+lift, side)
		hoof := pt(0.54, -0.46+lift, side)
		mcrsCarAddCylinderOriented(coat, pt(0.38, -0.02, side), knee, 0.075*scale, 0.055*scale, 6, 0, false, true, true)
		mcrsCarAddCylinderOriented(coat, knee, hoof, 0.052*scale, 0.042*scale, 6, 0, false, true, true)
		mcrsCarAddCylinderOriented(&b.gold, hoof, pt(0.56, -0.52+lift, side), 0.048*scale, 0.052*scale, 6, 0, false, true, true)

		// Extended hind leg.
		hock := pt(-0.64, -0.26, side)
		hindHoof := pt(-0.82, -0.54, side)
		mcrsCarAddCylinderOriented(coat, pt(-0.46, -0.08, side), hock, 0.085*scale, 0.055*scale, 6, 0, false, true, true)
		mcrsCarAddCylinderOriented(coat, hock, hindHoof, 0.052*scale, 0.042*scale, 6, 0, false, true, true)
		mcrsCarAddCylinderOriented(&b.gold, hindHoof, pt(-0.85, -0.60, side), 0.048*scale, 0.052*scale, 6, 0, false, true, true)
	}
}

// mcrsCarAddAirshipGondola builds a steampunk airship-style gondola suspended from the canopy.
func mcrsCarAddAirshipGondola(b *mcrsCarBuffers, rr, gY, ceilY, ang, scale float64) {
	cx := rr * math.Cos(ang)
	cz := rr * math.Sin(ang)
	center := mcrsCarVec3{cx, gY, cz}
	fwd := mcrsCarVec3{-math.Sin(ang), 0, math.Cos(ang)}
	right := mcrsCarVec3{math.Cos(ang), 0, math.Sin(ang)}
	up := mcrsCarVec3{0, 1, 0}

	pt := func(fx, uy, rz float64) mcrsCarVec3 {
		return mcrsCarAdd(center, mcrsCarAdd(
			mcrsCarScale(fwd, fx*scale),
			mcrsCarAdd(mcrsCarScale(up, uy*scale), mcrsCarScale(right, rz*scale)),
		))
	}

	// Twin vertical brass suspension struts up to the clockwork ceiling.
	for _, fx := range []float64{-0.42, 0.42} {
		p0 := pt(fx, 0.12, 0)
		p1 := mcrsCarVec3{p0.x, ceilY, p0.z}
		mcrsCarAddCylinderOriented(&b.gold, p0, p1, 0.032*scale, 0.032*scale, 8, ang, false, true, false)
	}

	// Boat-shaped wooden gondola hull with copper nose & tail cones.
	mcrsCarAddBoxBasis(&b.wood, pt(0, -0.06, 0), fwd, up, right, 1.15*scale, 0.34*scale, 0.56*scale)
	mcrsCarAddCylinderOriented(&b.canopyB, pt(0.55, -0.05, 0), pt(0.96, 0.02, 0), 0.26*scale, 0.04*scale, 8, 0, false, true, true)
	mcrsCarAddCylinderOriented(&b.canopyB, pt(-0.55, -0.05, 0), pt(-0.92, 0.04, 0), 0.25*scale, 0.05*scale, 8, 0, false, true, true)

	// Brass gunwale trim rails & miniature overhead dirigible gasbag accent.
	mcrsCarAddBoxBasis(&b.gold, pt(0, 0.14, 0.28), fwd, up, right, 1.18*scale, 0.06*scale, 0.05*scale)
	mcrsCarAddBoxBasis(&b.gold, pt(0, 0.14, -0.28), fwd, up, right, 1.18*scale, 0.06*scale, 0.05*scale)
	mcrsCarAddCylinderOriented(&b.canopyA, pt(-0.52, 0.62, 0), pt(0.52, 0.62, 0), 0.18*scale, 0.18*scale, 10, 0, false, true, true)
	mcrsCarAddSphere(&b.canopyA, pt(0.52, 0.62, 0), 0.18*scale, 8, 6)
	mcrsCarAddSphere(&b.canopyA, pt(-0.52, 0.62, 0), 0.18*scale, 8, 6)

	// Rear brass propeller.
	hub := pt(-0.95, 0.04, 0)
	mcrsCarAddBoxBasis(&b.gold, hub, fwd, up, right, 0.04*scale, 0.38*scale, 0.08*scale)
	mcrsCarAddBoxBasis(&b.gold, hub, fwd, up, right, 0.04*scale, 0.08*scale, 0.38*scale)

	// Glowing amber bow filament lamp.
	mcrsCarAddSphere(&b.light, pt(0.98, 0.04, 0), 0.09*scale, 8, 5)
}

// mcrsCarAddGear builds a toothed clockwork gear wheel centered at center with normal along axis.
func mcrsCarAddGear(m *mcrsCarSubmesh, center, axis mcrsCarVec3, radius, thickness float64, teeth int) {
	if teeth < 6 || radius <= 0 || thickness <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mcrsCarOrthoBasis(axis)
	half := thickness * 0.5
	p0 := mcrsCarSub(center, mcrsCarScale(wAxis, half))
	p1 := mcrsCarAdd(center, mcrsCarScale(wAxis, half))

	// Hub + outer rim torus + spokes.
	mcrsCarAddCylinderOriented(m, p0, p1, radius*0.26, radius*0.26, 12, 0, false, true, true)
	mcrsCarAddTorusOriented(m, center, wAxis, radius*0.82, thickness*0.52, teeth*2, 6)
	spokes := 6
	for s := 0; s < spokes; s++ {
		ang := 2.0 * math.Pi * float64(s) / float64(spokes)
		dir := mcrsCarAdd(mcrsCarScale(uAxis, math.Cos(ang)), mcrsCarScale(vAxis, math.Sin(ang)))
		mcrsCarAddCylinderOriented(m, center, mcrsCarAdd(center, mcrsCarScale(dir, radius*0.82)), thickness*0.28, thickness*0.28, 6, 0, false, false, false)
	}
	// Radial gear teeth around outer perimeter.
	toothW := 2.0 * math.Pi * radius / float64(teeth) * 0.45
	toothH := radius * 0.18
	for i := 0; i < teeth; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(teeth)
		radDir := mcrsCarAdd(mcrsCarScale(uAxis, math.Cos(ang)), mcrsCarScale(vAxis, math.Sin(ang)))
		tanDir := mcrsCarAdd(mcrsCarScale(uAxis, -math.Sin(ang)), mcrsCarScale(vAxis, math.Cos(ang)))
		tCenter := mcrsCarAdd(center, mcrsCarScale(radDir, radius*0.92+toothH*0.4))
		mcrsCarAddBoxBasis(m, tCenter, radDir, wAxis, tanDir, toothH, thickness*0.85, toothW)
	}
}

// ---------------------------------------------------------------------------
// Low-Level Geometry Primitives
// ---------------------------------------------------------------------------

type mcrsCarSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrsCarSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrsCarNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrsCarSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mcrsCarVec3 struct {
	x, y, z float64
}

func mcrsCarAdd(a, b mcrsCarVec3) mcrsCarVec3 { return mcrsCarVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcrsCarSub(a, b mcrsCarVec3) mcrsCarVec3 { return mcrsCarVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcrsCarScale(a mcrsCarVec3, s float64) mcrsCarVec3 {
	return mcrsCarVec3{a.x * s, a.y * s, a.z * s}
}

func mcrsCarCross(a, b mcrsCarVec3) mcrsCarVec3 {
	return mcrsCarVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcrsCarDot(a, b mcrsCarVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func mcrsCarUnit(a mcrsCarVec3) mcrsCarVec3 {
	nx, ny, nz := mcrsCarNormalize3(a.x, a.y, a.z)
	return mcrsCarVec3{nx, ny, nz}
}

func mcrsCarOrthoBasis(axis mcrsCarVec3) (mcrsCarVec3, mcrsCarVec3, mcrsCarVec3) {
	w := mcrsCarUnit(axis)
	ref := mcrsCarVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcrsCarVec3{1, 0, 0}
	}
	u := mcrsCarUnit(mcrsCarCross(ref, w))
	v := mcrsCarUnit(mcrsCarCross(w, u))
	return u, v, w
}

// mcrsCarAddQuadN adds a CCW quad (p0, p1, p2, p3) oriented to match normal n.
func mcrsCarAddQuadN(m *mcrsCarSubmesh, p0, p1, p2, p3, n mcrsCarVec3, u0, v0, u1, v1 float64) {
	gn := mcrsCarCross(mcrsCarSub(p1, p0), mcrsCarSub(p2, p0))
	if mcrsCarDot(gn, n) < 0 {
		p1, p3 = p3, p1
	}
	ia := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func mcrsCarAddConicalPatch(m *mcrsCarSubmesh, r0, y0, r1, y1, a0, a1 float64, outward bool) {
	c0, s0 := math.Cos(a0), math.Sin(a0)
	c1, s1 := math.Cos(a1), math.Sin(a1)
	p00 := mcrsCarVec3{r0 * c0, y0, r0 * s0}
	p01 := mcrsCarVec3{r0 * c1, y0, r0 * s1}
	p11 := mcrsCarVec3{r1 * c1, y1, r1 * s1}
	p10 := mcrsCarVec3{r1 * c0, y1, r1 * s0}

	dy := y1 - y0
	dr := r1 - r0
	lm := math.Hypot(dy, dr)
	if lm < 1e-9 {
		return
	}
	nr := dy / lm
	ny := -dr / lm
	if !outward {
		nr = -nr
		ny = -ny
	}
	n0 := mcrsCarUnit(mcrsCarVec3{nr * c0, ny, nr * s0})
	n1 := mcrsCarUnit(mcrsCarVec3{nr * c1, ny, nr * s1})

	va := m.AddVertex(p00.x, p00.y, p00.z, n0.x, n0.y, n0.z, 0, 0)
	vb := m.AddVertex(p01.x, p01.y, p01.z, n1.x, n1.y, n1.z, 1, 0)
	vc := m.AddVertex(p11.x, p11.y, p11.z, n1.x, n1.y, n1.z, 1, 1)
	vd := m.AddVertex(p10.x, p10.y, p10.z, n0.x, n0.y, n0.z, 0, 1)

	if outward {
		m.AddTri(va, vd, vc)
		m.AddTri(va, vc, vb)
	} else {
		m.AddTri(va, vc, vd)
		m.AddTri(va, vb, vc)
	}
}

func mcrsCarAddScallopTab(m *mcrsCarSubmesh, r, yTop, yBot, a0, a1 float64) {
	am := 0.5 * (a0 + a1)
	yMid := yBot + (yTop-yBot)*0.28
	c0, s0 := math.Cos(a0), math.Sin(a0)
	cm, sm := math.Cos(am), math.Sin(am)
	c1, s1 := math.Cos(a1), math.Sin(a1)

	p0 := mcrsCarVec3{r * c0, yTop, r * s0}
	p1 := mcrsCarVec3{r * c1, yTop, r * s1}
	p2 := mcrsCarVec3{r * c1, yMid, r * s1}
	p3 := mcrsCarVec3{r * cm, yBot, r * sm}
	p4 := mcrsCarVec3{r * c0, yMid, r * s0}

	// Outward face.
	nOut := mcrsCarVec3{cm, 0, sm}
	ia := m.AddVertex(p0.x, p0.y, p0.z, c0, 0, s0, 0, 1)
	ib := m.AddVertex(p1.x, p1.y, p1.z, c1, 0, s1, 1, 1)
	ic := m.AddVertex(p2.x, p2.y, p2.z, c1, 0, s1, 1, 0.28)
	id := m.AddVertex(p3.x, p3.y, p3.z, nOut.x, 0, nOut.z, 0.5, 0)
	ie := m.AddVertex(p4.x, p4.y, p4.z, c0, 0, s0, 0, 0.28)
	m.AddTri(ia, ic, ie)
	m.AddTri(ia, ib, ic)
	m.AddTri(ie, ic, id)

	// Inward face.
	ja := m.AddVertex(p0.x, p0.y, p0.z, -c0, 0, -s0, 0, 1)
	jb := m.AddVertex(p1.x, p1.y, p1.z, -c1, 0, -s1, 1, 1)
	jc := m.AddVertex(p2.x, p2.y, p2.z, -c1, 0, -s1, 1, 0.28)
	jd := m.AddVertex(p3.x, p3.y, p3.z, -nOut.x, 0, -nOut.z, 0.5, 0)
	je := m.AddVertex(p4.x, p4.y, p4.z, -c0, 0, -s0, 0, 0.28)
	m.AddTri(ja, je, jc)
	m.AddTri(ja, jc, jb)
	m.AddTri(je, jd, jc)
}

func mcrsCarAddDeckSector(m *mcrsCarSubmesh, rIn, rOut, y0, y1, a0, a1 float64) {
	if a1 <= a0 || rOut <= rIn {
		return
	}
	c0, s0 := math.Cos(a0), math.Sin(a0)
	c1, s1 := math.Cos(a1), math.Sin(a1)
	p00 := mcrsCarVec3{rIn * c0, y1, rIn * s0}
	p10 := mcrsCarVec3{rOut * c0, y1, rOut * s0}
	p11 := mcrsCarVec3{rOut * c1, y1, rOut * s1}
	p01 := mcrsCarVec3{rIn * c1, y1, rIn * s1}
	mcrsCarAddQuadN(m, p00, p01, p11, p10, mcrsCarVec3{0, 1, 0}, 0, 0, 1, 1)

	b10 := mcrsCarVec3{rOut * c0, y0, rOut * s0}
	b11 := mcrsCarVec3{rOut * c1, y0, rOut * s1}
	nOut := mcrsCarUnit(mcrsCarVec3{c0 + c1, 0, s0 + s1})
	mcrsCarAddQuadN(m, b10, p10, p11, b11, nOut, 0, 0, 1, 1)
}

func mcrsCarAddBoxBasis(m *mcrsCarSubmesh, center, xAxis, yAxis, zAxis mcrsCarVec3, sx, sy, sz float64) {
	ux := mcrsCarUnit(xAxis)
	uy := mcrsCarUnit(yAxis)
	uz := mcrsCarUnit(zAxis)
	// Ensure right-handed frame.
	if mcrsCarDot(mcrsCarCross(ux, uy), uz) < 0 {
		uz = mcrsCarScale(uz, -1)
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	corner := func(dx, dy, dz float64) mcrsCarVec3 {
		return mcrsCarAdd(center, mcrsCarAdd(
			mcrsCarScale(ux, dx*hx),
			mcrsCarAdd(mcrsCarScale(uy, dy*hy), mcrsCarScale(uz, dz*hz)),
		))
	}

	c000 := corner(-1, -1, -1)
	c100 := corner(1, -1, -1)
	c110 := corner(1, 1, -1)
	c010 := corner(-1, 1, -1)
	c001 := corner(-1, -1, 1)
	c101 := corner(1, -1, 1)
	c111 := corner(1, 1, 1)
	c011 := corner(-1, 1, 1)

	mcrsCarAddQuadN(m, c100, c110, c111, c101, ux, 0, 0, 1, 1)
	mcrsCarAddQuadN(m, c001, c011, c010, c000, mcrsCarScale(ux, -1), 0, 0, 1, 1)
	mcrsCarAddQuadN(m, c010, c011, c111, c110, uy, 0, 0, 1, 1)
	mcrsCarAddQuadN(m, c000, c100, c101, c001, mcrsCarScale(uy, -1), 0, 0, 1, 1)
	mcrsCarAddQuadN(m, c001, c101, c111, c011, uz, 0, 0, 1, 1)
	mcrsCarAddQuadN(m, c100, c000, c010, c110, mcrsCarScale(uz, -1), 0, 0, 1, 1)
}

type mcrsCarProfilePt struct {
	y float64
	r float64
}

func mcrsCarAddLathe(m *mcrsCarSubmesh, pts []mcrsCarProfilePt, segments int, capBottom, capTop bool) {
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

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dy := p1.y - p0.y
		dr := p1.r - p0.r
		lm := math.Hypot(dy, dr)
		if lm < 1e-9 {
			continue
		}
		nr := dy / lm
		ny := -dr / lm

		for s := 0; s < segments; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segments)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			va := m.AddVertex(p0.r*c0, p0.y, p0.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i])
			vb := m.AddVertex(p0.r*c1, p0.y, p0.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i])
			vc := m.AddVertex(p1.r*c1, p1.y, p1.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i+1])
			vd := m.AddVertex(p1.r*c0, p1.y, p1.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i+1])

			if p0.r > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if p1.r > 1e-8 {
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
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(pts[0].r*c, y0, pts[0].r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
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
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(last.r*c, y1, last.r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

func mcrsCarAddCylinderOriented(m *mcrsCarSubmesh, p0, p1 mcrsCarVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mcrsCarSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mcrsCarOrthoBasis(axis)

	dr := r1 - r0
	lm := math.Hypot(length, dr)
	nr := length / lm
	nw := -dr / lm

	ringPt := func(base mcrsCarVec3, rad, angle float64) mcrsCarVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcrsCarAdd(base, mcrsCarAdd(mcrsCarScale(uAxis, rad*c), mcrsCarScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcrsCarVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcrsCarAdd(mcrsCarScale(uAxis, c), mcrsCarScale(vAxis, s))
		return mcrsCarUnit(mcrsCarAdd(mcrsCarScale(radDir, nr), mcrsCarScale(wAxis, nw)))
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
		nStart := mcrsCarScale(wAxis, -1)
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

func mcrsCarAddTorusOriented(m *mcrsCarSubmesh, center, axis mcrsCarVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mcrsCarOrthoBasis(axis)
	ringPtNorm := func(a, b float64) (mcrsCarVec3, mcrsCarVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mcrsCarAdd(mcrsCarScale(uAxis, ca), mcrsCarScale(vAxis, sa))
		n := mcrsCarUnit(mcrsCarAdd(mcrsCarScale(radDir, cb), mcrsCarScale(wAxis, sb)))
		p := mcrsCarAdd(center, mcrsCarAdd(mcrsCarScale(radDir, majorR+minorR*cb), mcrsCarScale(wAxis, minorR*sb)))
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

func mcrsCarAddSphere(m *mcrsCarSubmesh, center mcrsCarVec3, radius float64, slices, stacks int) {
	if radius <= 0 || slices < 4 || stacks < 3 {
		return
	}
	for i := 0; i < stacks; i++ {
		phi0 := math.Pi * float64(i) / float64(stacks)
		phi1 := math.Pi * float64(i+1) / float64(stacks)
		v0 := float64(i) / float64(stacks)
		v1 := float64(i+1) / float64(stacks)

		y0, r0 := math.Cos(phi0), math.Sin(phi0)
		y1, r1 := math.Cos(phi1), math.Sin(phi1)

		for j := 0; j < slices; j++ {
			th0 := 2.0 * math.Pi * float64(j) / float64(slices)
			th1 := 2.0 * math.Pi * float64(j+1) / float64(slices)
			u0 := float64(j) / float64(slices)
			u1 := float64(j+1) / float64(slices)

			c0, s0 := math.Cos(th0), math.Sin(th0)
			c1, s1 := math.Cos(th1), math.Sin(th1)

			n00 := mcrsCarVec3{r0 * c0, y0, r0 * s0}
			n01 := mcrsCarVec3{r0 * c1, y0, r0 * s1}
			n11 := mcrsCarVec3{r1 * c1, y1, r1 * s1}
			n10 := mcrsCarVec3{r1 * c0, y1, r1 * s0}

			p00 := mcrsCarAdd(center, mcrsCarScale(n00, radius))
			p01 := mcrsCarAdd(center, mcrsCarScale(n01, radius))
			p11 := mcrsCarAdd(center, mcrsCarScale(n11, radius))
			p10 := mcrsCarAdd(center, mcrsCarScale(n10, radius))

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u0, v1)

			if i > 0 {
				m.AddTri(va, vb, vc)
			}
			if i < stacks-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Math, Color, RNG, and Atomic IO Utilities
// ---------------------------------------------------------------------------

func mcrsCarNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcrsCarClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mcrsCarRNG struct {
	state uint64
}

func mcrsCarNewRNG(seed int64) *mcrsCarRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrsCarRNG{state: s}
}

func (r *mcrsCarRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrsCarRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcrsCarCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcrsCarCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcrsCarCleanZero(v[0]), mcrsCarCleanZero(v[1]), mcrsCarCleanZero(v[2])}
}

func mcrsCarIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrsCarParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcrsCarSRGBToLinear(float64(r) / 255.0),
		mcrsCarSRGBToLinear(float64(g) / 255.0),
		mcrsCarSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcrsCarSRGBToLinear(c float64) float64 {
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

func mcrsCarWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcarousel-*.tmp")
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
