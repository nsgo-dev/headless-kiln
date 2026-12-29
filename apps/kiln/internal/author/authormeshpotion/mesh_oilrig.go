package authormeshpotion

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	moilDefaultPreset   = "offshore"
	moilDefaultSegments = 12
	moilDefaultFlare    = true
	moilDefaultHelipad  = true
	moilDefaultSeed     = int64(1)

	moilMinSegments = 6
	moilMaxSegments = 32
	moilMinLegs     = 3
	moilMaxLegs     = 8

	moilFlameEmissiveScale = float32(3.2)
)

// MeshOilrigOptions configures BuildMeshOilrig and WriteMeshOilrigGLB.
type MeshOilrigOptions struct {
	Preset        string
	Length        float64
	Width         float64
	DeckHeight    float64
	DerrickHeight float64
	Legs          int
	Flare         bool
	Helipad       bool
	Segments      int
	Seed          int64
	SteelColor    string
	HullColor     string
	DeckColor     string
	WarningColor  string
	FlameColor    string
}

// DefaultMeshOilrigOptions returns default options for the procedural oil rig generator.
// Zero values for dimensions, legs, and colors resolve to each preset's natural defaults.
func DefaultMeshOilrigOptions() MeshOilrigOptions {
	return MeshOilrigOptions{
		Preset:   moilDefaultPreset,
		Flare:    moilDefaultFlare,
		Helipad:  moilDefaultHelipad,
		Segments: moilDefaultSegments,
		Seed:     moilDefaultSeed,
	}
}

// MeshOilrigPresets returns the supported oil rig preset names in canonical order.
func MeshOilrigPresets() []string {
	return []string{"offshore", "pumpjack", "semisub", "jackup", "fortress"}
}

// MeshOilrigReport summarizes a BuildMeshOilrig or WriteMeshOilrigGLB run.
type MeshOilrigReport struct {
	Output        string     `json:"output,omitempty"`
	Preset        string     `json:"preset"`
	Length        float64    `json:"length"`
	Width         float64    `json:"width"`
	DeckHeight    float64    `json:"deckHeight"`
	DerrickHeight float64    `json:"derrickHeight"`
	Legs          int        `json:"legs"`
	Flare         bool       `json:"flare"`
	Helipad       bool       `json:"helipad"`
	Segments      int        `json:"segments"`
	Seed          int64      `json:"seed"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	Submeshes     int        `json:"submeshes"`
	HasEmissive   bool       `json:"hasEmissive"`
	Bytes         int        `json:"bytes,omitempty"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

type moilPresetDefaults struct {
	length        float64
	width         float64
	deckHeight    float64
	derrickHeight float64
	legs          int
	steelColor    string
	hullColor     string
	deckColor     string
	warningColor  string
	flameColor    string
}

func moilDefaultsForPreset(preset string) moilPresetDefaults {
	switch preset {
	case "pumpjack":
		return moilPresetDefaults{
			length:        9.0,
			width:         3.6,
			deckHeight:    1.2,
			derrickHeight: 5.0,
			legs:          4,
			steelColor:    "#3e464e",
			hullColor:     "#2f5a46",
			deckColor:     "#8a877e",
			warningColor:  "#dfa418",
			flameColor:    "#ff6a18",
		}
	case "semisub":
		return moilPresetDefaults{
			length:        36.0,
			width:         30.0,
			deckHeight:    17.0,
			derrickHeight: 24.0,
			legs:          4,
			steelColor:    "#525e68",
			hullColor:     "#c43c24",
			deckColor:     "#636b73",
			warningColor:  "#edb91c",
			flameColor:    "#ff6a18",
		}
	case "jackup":
		return moilPresetDefaults{
			length:        32.0,
			width:         28.0,
			deckHeight:    15.0,
			derrickHeight: 22.0,
			legs:          3,
			steelColor:    "#5e6972",
			hullColor:     "#274c6b",
			deckColor:     "#727980",
			warningColor:  "#e8ae18",
			flameColor:    "#ff6a18",
		}
	case "fortress":
		return moilPresetDefaults{
			length:        34.0,
			width:         26.0,
			deckHeight:    15.0,
			derrickHeight: 20.0,
			legs:          4,
			steelColor:    "#5a3d2e",
			hullColor:     "#6e4b38",
			deckColor:     "#4c4844",
			warningColor:  "#b87e24",
			flameColor:    "#ff5e12",
		}
	default: // offshore
		return moilPresetDefaults{
			length:        34.0,
			width:         26.0,
			deckHeight:    16.0,
			derrickHeight: 24.0,
			legs:          4,
			steelColor:    "#58636d",
			hullColor:     "#b83228",
			deckColor:     "#6b7278",
			warningColor:  "#e8b21a",
			flameColor:    "#ff6a18",
		}
	}
}

type moilConfig struct {
	preset        string
	length        float64
	width         float64
	deckHeight    float64
	derrickHeight float64
	legs          int
	flare         bool
	helipad       bool
	segments      int
	seed          int64
	steelColor    [3]float64
	hullColor     [3]float64
	deckColor     [3]float64
	warningColor  [3]float64
	flameColor    [3]float64
}

func moilNormalizeOptions(opts MeshOilrigOptions) (moilConfig, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = moilDefaultPreset
	}
	switch preset {
	case "offshore", "pumpjack", "semisub", "jackup", "fortress":
	default:
		return moilConfig{}, fmt.Errorf("gen mesh oilrig: unsupported preset %q (want offshore, pumpjack, semisub, jackup, or fortress)", opts.Preset)
	}

	def := moilDefaultsForPreset(preset)

	length := opts.Length
	if !moilIsFinite(length) || length < 0 {
		return moilConfig{}, fmt.Errorf("gen mesh oilrig: length must be finite and >= 0, got %v", opts.Length)
	}
	if length == 0 {
		length = def.length
	}

	width := opts.Width
	if !moilIsFinite(width) || width < 0 {
		return moilConfig{}, fmt.Errorf("gen mesh oilrig: width must be finite and >= 0, got %v", opts.Width)
	}
	if width == 0 {
		width = def.width
	}

	deckHeight := opts.DeckHeight
	if !moilIsFinite(deckHeight) || deckHeight < 0 {
		return moilConfig{}, fmt.Errorf("gen mesh oilrig: deck-height must be finite and >= 0, got %v", opts.DeckHeight)
	}
	if deckHeight == 0 {
		deckHeight = def.deckHeight
	}

	derrickHeight := opts.DerrickHeight
	if !moilIsFinite(derrickHeight) || derrickHeight < 0 {
		return moilConfig{}, fmt.Errorf("gen mesh oilrig: derrick-height must be finite and >= 0, got %v", opts.DerrickHeight)
	}
	if derrickHeight == 0 {
		derrickHeight = def.derrickHeight
	}

	legs := opts.Legs
	if legs == 0 {
		legs = def.legs
	}
	if legs < moilMinLegs || legs > moilMaxLegs {
		return moilConfig{}, fmt.Errorf("gen mesh oilrig: legs must be 0 or in [%d, %d], got %d", moilMinLegs, moilMaxLegs, opts.Legs)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = moilDefaultSegments
	}
	if segments < moilMinSegments || segments > moilMaxSegments {
		return moilConfig{}, fmt.Errorf("gen mesh oilrig: segments must be in [%d, %d], got %d", moilMinSegments, moilMaxSegments, opts.Segments)
	}

	parseOrDefault := func(name, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := moilParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	steelCol, err := parseOrDefault("steel-color", opts.SteelColor, def.steelColor)
	if err != nil {
		return moilConfig{}, err
	}
	hullCol, err := parseOrDefault("hull-color", opts.HullColor, def.hullColor)
	if err != nil {
		return moilConfig{}, err
	}
	deckCol, err := parseOrDefault("deck-color", opts.DeckColor, def.deckColor)
	if err != nil {
		return moilConfig{}, err
	}
	warnCol, err := parseOrDefault("warning-color", opts.WarningColor, def.warningColor)
	if err != nil {
		return moilConfig{}, err
	}
	flameCol, err := parseOrDefault("flame-color", opts.FlameColor, def.flameColor)
	if err != nil {
		return moilConfig{}, err
	}

	return moilConfig{
		preset:        preset,
		length:        length,
		width:         width,
		deckHeight:    deckHeight,
		derrickHeight: derrickHeight,
		legs:          legs,
		flare:         opts.Flare,
		helipad:       opts.Helipad,
		segments:      segments,
		seed:          opts.Seed,
		steelColor:    steelCol,
		hullColor:     hullCol,
		deckColor:     deckCol,
		warningColor:  warnCol,
		flameColor:    flameCol,
	}, nil
}

type moilMats struct {
	steel   *moilSubmesh
	hull    *moilSubmesh
	deck    *moilSubmesh
	warning *moilSubmesh
	flame   *moilSubmesh
}

// BuildMeshOilrig constructs a deterministic procedural oil rig megastructure or pumpjack model.
func BuildMeshOilrig(opts MeshOilrigOptions) (*scenemodel.Built, MeshOilrigReport, error) {
	cfg, err := moilNormalizeOptions(opts)
	if err != nil {
		return nil, MeshOilrigReport{}, err
	}

	mats := &moilMats{
		steel:   &moilSubmesh{},
		hull:    &moilSubmesh{},
		deck:    &moilSubmesh{},
		warning: &moilSubmesh{},
		flame:   &moilSubmesh{},
	}
	rng := moilNewRNG(cfg.seed)

	switch cfg.preset {
	case "offshore":
		moilBuildOffshore(cfg, rng, mats)
	case "pumpjack":
		moilBuildPumpjack(cfg, rng, mats)
	case "semisub":
		moilBuildSemisub(cfg, rng, mats)
	case "jackup":
		moilBuildJackup(cfg, rng, mats)
	case "fortress":
		moilBuildFortress(cfg, rng, mats)
	}

	// Ground geometry at Y = 0 if tiny numerical drift occurred.
	minY := math.Inf(1)
	allSubs := []*moilSubmesh{mats.steel, mats.hull, mats.deck, mats.warning, mats.flame}
	for _, sm := range allSubs {
		for _, p := range sm.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		shift := float32(-minY)
		for _, sm := range allSubs {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	steelRough, steelMetal := float32(0.44), float32(0.78)
	hullRough, hullMetal := float32(0.52), float32(0.36)
	deckRough, deckMetal := float32(0.84), float32(0.10)
	warnRough, warnMetal := float32(0.42), float32(0.24)
	if cfg.preset == "fortress" {
		steelRough, steelMetal = 0.78, 0.52
		hullRough, hullMetal = 0.74, 0.48
		deckRough, deckMetal = 0.88, 0.18
		warnRough, warnMetal = 0.68, 0.22
	}

	type moilSlot struct {
		name      string
		sub       *moilSubmesh
		color     [3]float64
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []moilSlot{
		{
			name:      "oilrig_steel",
			sub:       mats.steel,
			color:     cfg.steelColor,
			roughness: steelRough,
			metallic:  steelMetal,
		},
		{
			name:      "oilrig_hull",
			sub:       mats.hull,
			color:     cfg.hullColor,
			roughness: hullRough,
			metallic:  hullMetal,
		},
		{
			name:      "oilrig_deck",
			sub:       mats.deck,
			color:     cfg.deckColor,
			roughness: deckRough,
			metallic:  deckMetal,
		},
		{
			name:      "oilrig_warning",
			sub:       mats.warning,
			color:     cfg.warningColor,
			roughness: warnRough,
			metallic:  warnMetal,
		},
		{
			name:      "oilrig_flame",
			sub:       mats.flame,
			color:     cfg.flameColor,
			roughness: 0.20,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: float32(cfg.flameColor[0]) * moilFlameEmissiveScale,
				Y: float32(cfg.flameColor[1]) * moilFlameEmissiveScale,
				Z: float32(cfg.flameColor[2]) * moilFlameEmissiveScale,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name: sl.name,
				BaseColor: math3d.Vec4{
					X: float32(sl.color[0]),
					Y: float32(sl.color[1]),
					Z: float32(sl.color[2]),
					W: 1.0,
				},
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("oilrig")
	if err := root.AddChild(node); err != nil {
		return nil, MeshOilrigReport{}, fmt.Errorf("gen mesh oilrig: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"oilrig": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "oilrig",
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

	rep := MeshOilrigReport{
		Preset:        cfg.preset,
		Length:        cfg.length,
		Width:         cfg.width,
		DeckHeight:    cfg.deckHeight,
		DerrickHeight: cfg.derrickHeight,
		Legs:          cfg.legs,
		Flare:         cfg.flare,
		Helipad:       cfg.helipad,
		Segments:      cfg.segments,
		Seed:          cfg.seed,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Submeshes:     len(parts),
		HasEmissive:   hasEmissive,
		BoundsMin:     moilCleanVec3(bMin),
		BoundsMax:     moilCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshOilrigGLB generates a procedural oil rig model and writes it atomically to outPath.
func WriteMeshOilrigGLB(outPath string, opts MeshOilrigOptions) (MeshOilrigReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshOilrigReport{}, errors.New("gen mesh oilrig: output path is required")
	}

	built, rep, err := BuildMeshOilrig(opts)
	if err != nil {
		return MeshOilrigReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshOilrigReport{}, fmt.Errorf("gen mesh oilrig: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshOilrigReport{}, fmt.Errorf("gen mesh oilrig: mkdir: %w", err)
	}
	if err := moilWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshOilrigReport{}, fmt.Errorf("gen mesh oilrig: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// --- Preset builders ---

// moilBuildOffshore builds a multi-level offshore ocean oil platform on cross-braced steel jacket legs,
// with tapered lattice drilling derrick, living quarters, storage silos, deck cranes, octagonal helipad,
// and angled flare boom with glowing orange gas flame.
func moilBuildOffshore(cfg moilConfig, rng *moilRNG, mats *moilMats) {
	L, W := cfg.length, cfg.width
	deckY := cfg.deckHeight
	derrickH := cfg.derrickHeight
	segs := cfg.segments

	// 1. Cross-braced steel jacket substructure grounded at Y = 0.
	legR := math.Max(0.45, math.Min(L, W)*0.036)
	braceR := legR * 0.42
	topAnchors, botAnchors := moilJacketAnchors(L*0.40, W*0.38, deckY, cfg.legs, 1.16)

	for i := 0; i < cfg.legs; i++ {
		// Mudmat footpad grounded at Y = 0.
		moilAddPrismY(mats.steel, botAnchors[i].x, 0, legR*0.65, botAnchors[i].z, legR*2.1, legR*1.8, 8, math.Pi/8, true, true)
		// Main battered tubular leg.
		moilAddCylinder(mats.steel, botAnchors[i], topAnchors[i], legR*1.08, legR, segs, 0, false, true, true)
		// Splash-zone yellow collar band near waterline.
		splash0 := moilLerp(botAnchors[i], topAnchors[i], 0.34)
		splash1 := moilLerp(botAnchors[i], topAnchors[i], 0.46)
		moilAddCylinder(mats.warning, splash0, splash1, legR*1.12, legR*1.10, segs, 0, false, true, true)
	}

	// Horizontal framing tiers & X-bracing between adjacent legs.
	tiers := 3
	if deckY < 10 {
		tiers = 2
	}
	for t := 0; t < tiers; t++ {
		f0 := float64(t)/float64(tiers)*0.82 + 0.08
		f1 := float64(t+1)/float64(tiers)*0.82 + 0.08
		for i := 0; i < cfg.legs; i++ {
			j := (i + 1) % cfg.legs
			a0 := moilLerp(botAnchors[i], topAnchors[i], f0)
			b0 := moilLerp(botAnchors[j], topAnchors[j], f0)
			a1 := moilLerp(botAnchors[i], topAnchors[i], f1)
			b1 := moilLerp(botAnchors[j], topAnchors[j], f1)
			moilAddCylinder(mats.steel, a0, b0, braceR, braceR, 8, 0, false, true, true)
			if t == tiers-1 {
				moilAddCylinder(mats.steel, a1, b1, braceR, braceR, 8, 0, false, true, true)
			}
			// X-bracing diagonals.
			moilAddCylinder(mats.steel, a0, b1, braceR*0.82, braceR*0.82, 8, 0, false, true, true)
			moilAddCylinder(mats.steel, b0, a1, braceR*0.82, braceR*0.82, 8, 0, false, true, true)
		}
	}

	// Central well-conductor riser bundle from seabed to deck.
	riserX := L * 0.08
	riserR := math.Max(0.20, legR*0.30)
	for rx := -1; rx <= 1; rx++ {
		for rz := -1; rz <= 1; rz++ {
			if (rx+rz)%2 != 0 {
				continue
			}
			px := riserX + float64(rx)*riserR*2.8
			pz := float64(rz) * riserR * 2.8
			moilAddCylinder(mats.steel, moilVec3{px, 0, pz}, moilVec3{px, deckY - 1.2, pz}, riserR, riserR, 8, 0, false, true, true)
		}
	}

	// 2. Multi-level decks: cellar deck + main production deck.
	cellarY := deckY - math.Min(3.0, deckY*0.20)
	cellarThick := 0.55
	moilAddBox(mats.steel, 0, cellarY-cellarThick*0.5, 0, L*0.88, cellarThick, W*0.84)
	moilAddBox(mats.deck, 0, cellarY+0.08, 0, L*0.86, 0.16, W*0.82)

	// Inter-deck steel columns.
	for _, sx := range []float64{-0.40, 0, 0.40} {
		for _, sz := range []float64{-0.38, 0.38} {
			moilAddBox(mats.steel, sx*L, 0.5*(cellarY+deckY), sz*W, 0.45, deckY-cellarY, 0.45)
		}
	}

	// Main deck box girder skirt + anti-slip concrete/grating deck.
	deckThick := 0.90
	moilAddBox(mats.hull, 0, deckY-deckThick*0.5, 0, L, deckThick, W)
	moilAddBox(mats.deck, 0, deckY+0.12, 0, L*0.97, 0.24, W*0.96)
	topY := deckY + 0.24

	// Safety-yellow perimeter railings around main deck.
	moilAddDeckRailings(mats.warning, 0, topY, 0, L*0.96, W*0.95, 1.15)

	// 3. Drill floor substructure + tall tapered lattice steel drilling derrick tower.
	derrickX := L * 0.08
	derrickZ := 0.0
	subH := math.Max(1.6, derrickH*0.10)
	baseHalf := math.Min(L, W) * 0.14
	moilAddBox(mats.steel, derrickX, topY+subH*0.5, derrickZ, baseHalf*2.5, subH, baseHalf*2.5)
	moilAddBox(mats.deck, derrickX, topY+subH+0.10, derrickZ, baseHalf*2.4, 0.20, baseHalf*2.4)
	moilAddDerrickTower(mats, derrickX, topY+subH+0.20, derrickZ, baseHalf, baseHalf*0.36, derrickH-subH, segs)

	// 4. Living-quarters accommodation block on -X side.
	qL := L * 0.27
	qW := W * 0.58
	qH := math.Max(4.2, derrickH*0.30)
	qX := -L*0.5 + qL*0.5 + L*0.04
	qZ := -W * 0.10
	moilAddLivingQuarters(mats, qX, topY, qZ, qL, qH, qW, rng)

	// 5. Storage silos & process vessels on +X side.
	siloR := math.Max(0.9, W*0.075)
	siloH := math.Max(3.6, derrickH*0.24)
	for i := 0; i < 3; i++ {
		sz := -W*0.26 + float64(i)*siloR*2.45
		sx := L * 0.34
		moilAddCylinder(mats.hull, moilVec3{sx, topY, sz}, moilVec3{sx, topY + siloH, sz}, siloR, siloR, segs, 0, false, true, true)
		moilAddCylinder(mats.steel, moilVec3{sx, topY + siloH, sz}, moilVec3{sx, topY + siloH + siloR*0.45, sz}, siloR*1.02, siloR*0.18, segs, 0, false, true, true)
	}
	// Overhead manifold pipe connecting silos to drill floor.
	moilAddCylinder(mats.steel, moilVec3{L * 0.34, topY + siloH*0.65, -W * 0.26}, moilVec3{L * 0.34, topY + siloH*0.65, W * 0.24}, 0.22, 0.22, 8, 0, false, true, true)
	moilAddCylinder(mats.steel, moilVec3{L * 0.34, topY + siloH*0.65, 0}, moilVec3{derrickX + baseHalf, topY + siloH*0.65, 0}, 0.22, 0.22, 8, 0, false, true, true)

	// 6. Twin pedestal deck cranes with seed-varied yaw & boom elevation.
	craneBoom := math.Max(7.0, L*0.36)
	yaw1 := 0.45 + (rng.Float64()-0.5)*0.55
	elev1 := 0.58 + rng.Float64()*0.20
	moilAddCrane(mats.steel, mats.warning, L*0.42, topY, W*0.38, yaw1, craneBoom, elev1, segs)

	yaw2 := math.Pi + 0.60 + (rng.Float64()-0.5)*0.55
	elev2 := 0.52 + rng.Float64()*0.20
	moilAddCrane(mats.steel, mats.warning, -L*0.14, topY, -W*0.40, yaw2, craneBoom*0.85, elev2, segs)

	// 7. Cantilevered octagonal helipad with yellow H marking.
	if cfg.helipad {
		heliR := math.Max(3.6, math.Min(L, W)*0.23)
		hx := -L*0.5 - heliR*0.32
		hz := W*0.36 + heliR*0.18
		hy := topY + qH + 0.55
		moilAddHelipad(mats, hx, hy, hz, heliR, moilVec3{qX, topY + qH*0.65, qZ + qW*0.35}, segs)
	}

	// 8. Angled lattice flare boom with glowing orange gas flame.
	if cfg.flare {
		boomLen := math.Max(10.0, L*0.48)
		base := moilVec3{L * 0.46, topY + 0.4, -W * 0.42}
		dir := moilUnit(moilVec3{0.82, 0.52, -0.45})
		moilAddFlareBoom(mats, base, dir, boomLen, segs, rng)
	}
}

// moilBuildPumpjack builds a classic onshore nodding-donkey reciprocating oil well pumpjack
// with concrete pad, A-frame Samson post, walking beam, curved horsehead, counterweight crank,
// wellhead Christmas tree, and crude-oil storage tank.
func moilBuildPumpjack(cfg moilConfig, rng *moilRNG, mats *moilMats) {
	L, W := cfg.length, cfg.width
	padH := math.Max(0.25, cfg.deckHeight*0.30)
	samsonH := math.Max(2.4, cfg.derrickHeight*0.72)
	segs := cfg.segments

	// 1. Concrete foundation pad grounded at Y = 0.
	moilAddBox(mats.deck, 0, padH*0.5, 0, L, padH, W)

	// 2. Heavy steel H-beam base skid along X.
	skidH := 0.24
	skidY := padH + skidH*0.5
	skidLen := L * 0.68
	skidX := -L * 0.08
	railSpread := W * 0.26
	for _, sz := range []float64{-railSpread, railSpread} {
		moilAddBox(mats.steel, skidX, skidY, sz, skidLen, skidH, 0.22)
	}
	for _, fx := range []float64{-0.45, -0.15, 0.15, 0.45} {
		moilAddBox(mats.steel, skidX+fx*skidLen, skidY, 0, 0.20, skidH*0.88, railSpread*2.1)
	}
	skidTop := padH + skidH

	// 3. A-frame Samson post rising to saddle bearing.
	pivotX := skidX + skidLen*0.10
	pivotY := skidTop + samsonH
	legSpreadX := skidLen * 0.22
	legSpreadZ := railSpread * 0.96
	legR := math.Max(0.08, samsonH*0.032)

	// 4 battered Samson post legs meeting at saddle bearing block.
	saddleA := moilVec3{pivotX, pivotY, -0.26}
	saddleB := moilVec3{pivotX, pivotY, 0.26}
	moilAddBoxOriented(mats.steel, moilVec3{pivotX - legSpreadX, skidTop, -legSpreadZ}, saddleA, legR*2.0, legR*2.0)
	moilAddBoxOriented(mats.steel, moilVec3{pivotX + legSpreadX, skidTop, -legSpreadZ}, saddleA, legR*2.0, legR*2.0)
	moilAddBoxOriented(mats.steel, moilVec3{pivotX - legSpreadX, skidTop, legSpreadZ}, saddleB, legR*2.0, legR*2.0)
	moilAddBoxOriented(mats.steel, moilVec3{pivotX + legSpreadX, skidTop, legSpreadZ}, saddleB, legR*2.0, legR*2.0)
	// Cross-braces on Samson post.
	for _, f := range []float64{0.35, 0.68} {
		y := skidTop + samsonH*f
		sx := legSpreadX * (1.0 - f)
		sz := legSpreadZ*(1.0-f) + 0.26*f
		moilAddBoxOriented(mats.steel, moilVec3{pivotX - sx, y, -sz}, moilVec3{pivotX + sx, y, -sz}, legR*1.4, legR*1.4)
		moilAddBoxOriented(mats.steel, moilVec3{pivotX - sx, y, sz}, moilVec3{pivotX + sx, y, sz}, legR*1.4, legR*1.4)
		moilAddBoxOriented(mats.steel, moilVec3{pivotX - sx, y, -sz}, moilVec3{pivotX - sx, y, sz}, legR*1.3, legR*1.3)
		moilAddBoxOriented(mats.steel, moilVec3{pivotX + sx, y, -sz}, moilVec3{pivotX + sx, y, sz}, legR*1.3, legR*1.3)
	}
	// Saddle bearing housing & pivot pin.
	moilAddBox(mats.hull, pivotX, pivotY, 0, 0.56, 0.36, 0.72)
	moilAddCylinder(mats.warning, moilVec3{pivotX, pivotY, -0.44}, moilVec3{pivotX, pivotY, 0.44}, 0.11, 0.11, segs, 0, false, true, true)

	// 4. Walking beam (nodding tilt determined by seed).
	tilt := (rng.Float64() - 0.5) * 0.34 // +/- ~10 deg reciprocating pose
	frontLen := skidLen * 0.44
	rearLen := skidLen * 0.40
	beamDir := moilVec3{math.Cos(tilt), math.Sin(tilt), 0}
	beamUp := moilVec3{-math.Sin(tilt), math.Cos(tilt), 0}
	pivotPt := moilVec3{pivotX, pivotY + 0.24, 0}
	frontTip := moilAdd(pivotPt, moilScale(beamDir, frontLen))
	rearTip := moilAdd(pivotPt, moilScale(beamDir, -rearLen))

	beamH := math.Max(0.28, samsonH*0.10)
	beamW := math.Max(0.20, beamH*0.65)
	moilAddBoxOriented(mats.steel, rearTip, frontTip, beamW, beamH)
	// Safety-yellow top & bottom flange stripes on walking beam.
	moilAddBoxOriented(mats.warning,
		moilAdd(rearTip, moilScale(beamUp, beamH*0.48)),
		moilAdd(frontTip, moilScale(beamUp, beamH*0.48)),
		beamW*1.18, beamH*0.16)

	// 5. Curved horsehead at front (+X) end of walking beam.
	headR := frontLen * 0.52
	headSegs := 8
	headCenter := moilAdd(frontTip, moilScale(beamDir, -headR*0.22))
	arcPts := make([]moilVec3, headSegs+1)
	for i := 0; i <= headSegs; i++ {
		ang := tilt - 0.85 + 1.55*float64(i)/float64(headSegs)
		arcPts[i] = moilVec3{
			x: headCenter.x + headR*math.Cos(ang),
			y: headCenter.y + headR*math.Sin(ang),
			z: 0,
		}
	}
	for i := 0; i < headSegs; i++ {
		// Curved yellow front face plate of horsehead.
		moilAddBoxOriented(mats.warning, arcPts[i], arcPts[i+1], beamW*1.55, 0.14)
		// Structural ribs back to beam front tip.
		if i%2 == 0 || i == headSegs-1 {
			moilAddBoxOriented(mats.steel, frontTip, arcPts[i], beamW*0.85, 0.10)
		}
	}
	moilAddBoxOriented(mats.steel, frontTip, arcPts[headSegs], beamW*0.85, 0.10)

	// 6. Bridle cables, polished rod, and wellhead Christmas tree at +X end.
	wellX := headCenter.x + headR*0.92
	bridleTop := arcPts[headSegs-1]
	carrierY := skidTop + samsonH*0.32
	for _, bz := range []float64{-0.10, 0.10} {
		moilAddCylinder(mats.steel,
			moilVec3{bridleTop.x, bridleTop.y, bz},
			moilVec3{wellX, carrierY, bz},
			0.022, 0.022, 6, 0, false, true, true)
	}
	// Carrier bar & polished rod going down into wellhead.
	moilAddBox(mats.warning, wellX, carrierY, 0, 0.18, 0.14, 0.34)
	moilAddCylinder(mats.steel, moilVec3{wellX, padH, 0}, moilVec3{wellX, carrierY, 0}, 0.045, 0.045, segs, 0, false, true, true)
	// Wellhead casing, stuffing box, and side valve handwheel.
	moilAddCylinder(mats.hull, moilVec3{wellX, padH, 0}, moilVec3{wellX, padH + 0.85, 0}, 0.16, 0.13, segs, 0, false, true, true)
	moilAddCylinder(mats.warning, moilVec3{wellX, padH + 0.55, 0}, moilVec3{wellX, padH + 0.55, 0.42}, 0.05, 0.05, 8, 0, false, true, true)
	moilAddCylinder(mats.warning, moilVec3{wellX, padH + 0.55, 0.38}, moilVec3{wellX, padH + 0.55, 0.46}, 0.18, 0.18, segs, 0, false, true, true)

	// 7. Gearbox, electric motor, twin counterweight cranks, and Pitman arms at rear (-X).
	gearX := rearTip.x
	gearY := skidTop + samsonH*0.34
	moilAddBox(mats.hull, gearX, skidTop+samsonH*0.18, 0, 0.95, samsonH*0.36, 0.92)
	// Electric drive motor & belt guard behind gearbox.
	motorX := gearX - 0.95
	moilAddCylinder(mats.hull, moilVec3{motorX, skidTop + 0.36, -0.32}, moilVec3{motorX, skidTop + 0.36, 0.32}, 0.30, 0.30, segs, 0, false, true, true)
	moilAddBox(mats.warning, 0.5*(motorX+gearX), skidTop+0.44, 0.42, 1.10, 0.42, 0.14)

	// Twin rotating crank arms + heavy counterweight slabs.
	crankAngle := -tilt*2.2 + 0.55
	crankLen := samsonH * 0.34
	crankDir := moilVec3{math.Cos(crankAngle), math.Sin(crankAngle), 0}
	for _, signZ := range []float64{-1.0, 1.0} {
		cz := signZ * 0.62
		hub := moilVec3{gearX, gearY, cz}
		wrist := moilAdd(hub, moilScale(crankDir, crankLen*0.72))
		cwEnd := moilAdd(hub, moilScale(crankDir, crankLen))
		moilAddCylinder(mats.steel, moilVec3{gearX, gearY, signZ * 0.42}, hub, 0.12, 0.12, segs, 0, false, true, true)
		moilAddBoxOriented(mats.steel, hub, cwEnd, 0.18, 0.32)
		// Heavy yellow-trimmed counterweight slab at crank tip.
		moilAddBoxOriented(mats.warning,
			moilAdd(hub, moilScale(crankDir, crankLen*0.62)),
			moilAdd(hub, moilScale(crankDir, crankLen*1.12)),
			0.24, 0.62)
		// Pitman arm from crank wrist pin up to rear equalizer bar.
		eqPt := moilVec3{rearTip.x, rearTip.y - 0.14, cz}
		moilAddBoxOriented(mats.steel, wrist, eqPt, 0.11, 0.11)
	}
	// Equalizer crossbar at rear of walking beam.
	moilAddBox(mats.steel, rearTip.x, rearTip.y-0.14, 0, 0.22, 0.22, 1.38)

	// 8. Adjacent vertical crude-oil storage tank + flowline at +X edge of pad.
	tankR := math.Min(W*0.36, L*0.13)
	tankH := math.Max(2.2, samsonH*0.86)
	tankX := L*0.5 - tankR - 0.25
	tankZ := -W*0.5 + tankR + 0.25
	moilAddCylinder(mats.hull, moilVec3{tankX, padH, tankZ}, moilVec3{tankX, padH + tankH, tankZ}, tankR, tankR, segs, 0, false, true, true)
	moilAddCylinder(mats.steel, moilVec3{tankX, padH + tankH, tankZ}, moilVec3{tankX, padH + tankH + tankR*0.26, tankZ}, tankR*1.03, tankR*0.15, segs, 0, false, true, true)
	// Flowline pipe from wellhead to storage tank.
	moilAddCylinder(mats.steel, moilVec3{wellX, padH + 0.35, 0}, moilVec3{tankX, padH + 0.35, tankZ}, 0.065, 0.065, 8, 0, false, true, true)

	// 9. Optional vent flare stack + warning beacon.
	if cfg.flare {
		ventX := tankX - tankR*0.55
		ventZ := tankZ - tankR*0.55
		ventTop := padH + tankH + 1.35
		moilAddCylinder(mats.steel, moilVec3{ventX, padH, ventZ}, moilVec3{ventX, ventTop, ventZ}, 0.06, 0.05, 8, 0, false, true, true)
		moilAddFlamePlume(mats.flame, moilVec3{ventX, ventTop, ventZ}, moilVec3{0, 1, 0}, 0.72, segs, rng)
	}
	// Safety warning beacon on top of Samson post saddle.
	moilAddSphere(mats.flame, pivotX, pivotY+0.55, 0, 0.11, 0.13, 0.11, 8, 6)
}

// moilBuildSemisub builds a deepwater twin-pontoon semi-submersible oil rig
// with 4 (or Legs) thick stability columns, central derrick, twin cranes, helipad, and flare boom.
func moilBuildSemisub(cfg moilConfig, rng *moilRNG, mats *moilMats) {
	L, W := cfg.length, cfg.width
	deckY := cfg.deckHeight
	derrickH := cfg.derrickHeight
	segs := cfg.segments

	// 1. Twin submerged ballast pontoons grounded at Y = 0.
	pontH := math.Max(2.2, deckY*0.17)
	pontW := math.Max(2.6, W*0.19)
	pontL := L * 1.06
	pontZ := W * 0.36

	for _, signZ := range []float64{-1.0, 1.0} {
		pz := signZ * pontZ
		// Main rectangular pontoon body.
		moilAddBox(mats.hull, 0, pontH*0.5, pz, pontL*0.86, pontH, pontW)
		// Rounded bow and stern noses.
		for _, signX := range []float64{-1.0, 1.0} {
			nx := signX * pontL * 0.43
			moilAddCylinder(mats.hull,
				moilVec3{nx, 0, pz}, moilVec3{nx, pontH, pz},
				pontW*0.5, pontW*0.5, segs, 0, false, true, true)
		}
	}
	// Submerged horizontal cross-braces linking the twin pontoons.
	braceR := math.Max(0.42, pontH*0.22)
	for _, fx := range []float64{-0.30, 0.0, 0.30} {
		moilAddCylinder(mats.steel,
			moilVec3{fx * L, pontH * 0.55, -pontZ},
			moilVec3{fx * L, pontH * 0.55, pontZ},
			braceR, braceR, 10, 0, false, true, true)
	}

	// 2. Thick cylindrical stability columns (distributed evenly along both pontoons).
	colR := math.Max(1.3, pontW*0.44)
	perSide := cfg.legs / 2
	if perSide < 2 {
		perSide = 2
	}
	extraCol := cfg.legs%2 == 1
	var colTops []moilVec3
	for _, signZ := range []float64{-1.0, 1.0} {
		pz := signZ * pontZ
		for i := 0; i < perSide; i++ {
			fx := -0.34
			if perSide > 1 {
				fx = -0.34 + 0.68*float64(i)/float64(perSide-1)
			}
			cx := fx * L
			moilAddCylinder(mats.hull, moilVec3{cx, pontH * 0.85, pz}, moilVec3{cx, deckY - 1.2, pz}, colR, colR*0.96, segs, 0, false, true, true)
			// Yellow draft-mark band near mid-column.
			moilAddCylinder(mats.warning, moilVec3{cx, deckY * 0.45, pz}, moilVec3{cx, deckY * 0.53, pz}, colR*1.03, colR*1.03, segs, 0, false, true, true)
			// Steel capital collar under box deck.
			moilAddCylinder(mats.steel, moilVec3{cx, deckY - 1.6, pz}, moilVec3{cx, deckY - 0.5, pz}, colR*1.08, colR*1.12, segs, 0, false, true, true)
			colTops = append(colTops, moilVec3{cx, deckY - 1.4, pz})
		}
	}
	if extraCol {
		// Central stability caisson if odd leg count requested.
		moilAddCylinder(mats.hull, moilVec3{0, pontH * 0.5, 0}, moilVec3{0, deckY - 1.2, 0}, colR*0.82, colR*0.82, segs, 0, false, true, true)
	}
	// Diagonal K-braces from pontoon midpoints up to deck underside.
	for _, pt := range colTops {
		moilAddCylinder(mats.steel, moilVec3{pt.x, pontH * 0.85, pt.z}, moilVec3{pt.x * 0.35, deckY - 1.4, pt.z * 0.35}, braceR*0.85, braceR*0.85, 8, 0, false, true, true)
	}

	// 3. Heavy box-girder main deck with moonpool collar.
	boxH := math.Max(1.6, deckY*0.12)
	moilAddBox(mats.hull, 0, deckY-boxH*0.5, 0, L*0.92, boxH, W*0.90)
	moilAddBox(mats.deck, 0, deckY+0.12, 0, L*0.89, 0.24, W*0.87)
	topY := deckY + 0.24
	moilAddDeckRailings(mats.warning, 0, topY, 0, L*0.88, W*0.86, 1.15)

	// 4. Central drilling derrick over moonpool.
	subH := math.Max(1.8, derrickH*0.11)
	baseHalf := math.Min(L, W) * 0.13
	moilAddBox(mats.steel, 0, topY+subH*0.5, 0, baseHalf*2.5, subH, baseHalf*2.5)
	moilAddDerrickTower(mats, 0, topY+subH, 0, baseHalf, baseHalf*0.35, derrickH-subH, segs)

	// 5. Accommodation block & pipe racks.
	qL := L * 0.22
	qW := W * 0.52
	qH := math.Max(4.0, derrickH*0.26)
	qX := -L * 0.31
	moilAddLivingQuarters(mats, qX, topY, 0, qL, qH, qW, rng)

	// Stacked drill pipe rack on +X deck.
	for i := 0; i < 4; i++ {
		pz := -W*0.16 + float64(i)*0.75
		moilAddCylinder(mats.steel, moilVec3{L * 0.18, topY + 0.35, pz}, moilVec3{L * 0.38, topY + 0.35, pz}, 0.24, 0.24, 8, 0, false, true, true)
	}

	// 6. Twin pedestal cranes on port and starboard deck edges.
	craneBoom := math.Max(8.0, L*0.35)
	moilAddCrane(mats.steel, mats.warning, L*0.26, topY, W*0.36, 0.55+(rng.Float64()-0.5)*0.5, craneBoom, 0.62, segs)
	moilAddCrane(mats.steel, mats.warning, L*0.26, topY, -W*0.36, -0.55+(rng.Float64()-0.5)*0.5, craneBoom, 0.56, segs)

	// 7. Cantilevered octagonal helipad.
	if cfg.helipad {
		heliR := math.Max(3.8, math.Min(L, W)*0.22)
		moilAddHelipad(mats, -L*0.50-heliR*0.25, topY+qH+0.45, W*0.24, heliR, moilVec3{qX, topY + qH*0.65, W * 0.18}, segs)
	}

	// 8. Angled flare boom.
	if cfg.flare {
		boomLen := math.Max(10.0, L*0.44)
		moilAddFlareBoom(mats, moilVec3{L * 0.42, topY + 0.4, -W * 0.38}, moilUnit(moilVec3{0.80, 0.50, -0.45}), boomLen, segs, rng)
	}
}

// moilBuildJackup builds a triangular-hull coastal jack-up drilling rig with 3 (or Legs)
// soaring open-truss legs protruding high above the deck, spudcans at Y = 0, jackhouses,
// cantilevered stern derrick, crane, helipad, and flare boom.
func moilBuildJackup(cfg moilConfig, rng *moilRNG, mats *moilMats) {
	L, W := cfg.length, cfg.width
	deckY := cfg.deckHeight
	derrickH := cfg.derrickHeight
	segs := cfg.segments

	// 1. Triangular buoyant barge hull elevated at deckY.
	hullR := math.Max(L, W) * 0.52
	hullH := math.Max(2.2, deckY*0.16)
	moilAddPrismY(mats.hull, 0, deckY-hullH, deckY, 0, hullR, hullR, 3, 0, true, true)
	moilAddPrismY(mats.deck, 0, deckY, deckY+0.24, 0, hullR*0.96, hullR*0.96, 3, 0, false, true)
	topY := deckY + 0.24

	// Perimeter safety railings along the 3 hull edges.
	triVerts := make([]moilVec3, 4)
	for i := 0; i < 3; i++ {
		a := 2.0 * math.Pi * float64(i) / 3.0
		triVerts[i] = moilVec3{hullR * 0.93 * math.Cos(a), topY, hullR * 0.93 * math.Sin(a)}
	}
	triVerts[3] = triVerts[0]
	moilAddRailing(mats.warning, triVerts, 1.15, 0.08, 0.06)

	// 2. Soaring open-truss jacking legs protruding far above the deck.
	legTotalH := topY + derrickH*0.95
	legTriR := math.Max(1.1, hullR*0.095)
	chordR := math.Max(0.18, legTriR*0.16)
	braceR := chordR * 0.58
	levels := 10
	if legTotalH < 24 {
		levels = 7
	}

	for i := 0; i < cfg.legs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(cfg.legs)
		lx := hullR * 0.78 * math.Cos(ang)
		lz := hullR * 0.78 * math.Sin(ang)

		// Conical spudcan footing grounded at Y = 0.
		moilAddPrismY(mats.steel, lx, 0, 1.4, lz, legTriR*1.65, legTriR*1.15, 6, ang, true, true)

		// 3-chord open triangular truss leg from Y = 1.2 up to legTotalH.
		baseC := make([]moilVec3, 3)
		topC := make([]moilVec3, 3)
		for k := 0; k < 3; k++ {
			ca := ang + 2.0*math.Pi*float64(k)/3.0
			baseC[k] = moilVec3{lx + legTriR*math.Cos(ca), 1.2, lz + legTriR*math.Sin(ca)}
			topC[k] = moilVec3{lx + legTriR*math.Cos(ca), legTotalH, lz + legTriR*math.Sin(ca)}
		}
		moilAddTrussTower(mats.steel, baseC, topC, levels, chordR, braceR, 8)

		// Heavy safety-yellow jackhouse gearbox surrounding the leg at deck level.
		moilAddPrismY(mats.warning, lx, topY, topY+2.4, lz, legTriR*1.45, legTriR*1.38, 6, ang, true, true)
		// Aviation warning beacon at the very tip of each soaring leg.
		moilAddSphere(mats.flame, lx, legTotalH+0.35, lz, 0.28, 0.34, 0.28, 8, 6)
	}

	// 3. Cantilevered stern drilling package (-X side) + lattice derrick.
	cantX := -hullR * 0.58
	cantW := hullR * 0.34
	moilAddBox(mats.steel, cantX, topY+0.65, 0, hullR*0.42, 1.3, cantW)
	moilAddBox(mats.deck, cantX, topY+1.38, 0, hullR*0.40, 0.18, cantW*0.94)
	derrickBaseHalf := math.Max(1.6, hullR*0.14)
	moilAddDerrickTower(mats, cantX-hullR*0.06, topY+1.47, 0, derrickBaseHalf, derrickBaseHalf*0.36, derrickH*0.88, segs)

	// 4. Bow accommodation block (+X side).
	qL := hullR * 0.34
	qW := hullR * 0.40
	qH := math.Max(3.8, derrickH*0.24)
	qX := hullR * 0.26
	moilAddLivingQuarters(mats, qX, topY, 0, qL, qH, qW, rng)

	// 5. Deck crane.
	moilAddCrane(mats.steel, mats.warning, 0, topY, hullR*0.36, 1.1+(rng.Float64()-0.5)*0.5, hullR*0.60, 0.60, segs)

	// 6. Bow cantilevered octagonal helipad.
	if cfg.helipad {
		heliR := math.Max(3.6, hullR*0.25)
		moilAddHelipad(mats, hullR*0.64+heliR*0.20, topY+qH+0.40, 0, heliR, moilVec3{qX + qL*0.4, topY + qH*0.6, 0}, segs)
	}

	// 7. Stern flare boom.
	if cfg.flare {
		moilAddFlareBoom(mats, moilVec3{-hullR * 0.44, topY + 0.5, -hullR * 0.44}, moilUnit(moilVec3{-0.75, 0.55, -0.50}), hullR*0.62, segs, rng)
	}
}

// moilBuildFortress builds a weathered rusted post-apocalyptic ocean fortress rig
// with cross-braced rusted jacket legs, patched scrap armor plates, corner watchtowers,
// emissive floodlights, central armored citadel/derrick, and blazing flare stack.
func moilBuildFortress(cfg moilConfig, rng *moilRNG, mats *moilMats) {
	L, W := cfg.length, cfg.width
	deckY := cfg.deckHeight
	derrickH := cfg.derrickHeight
	segs := cfg.segments

	// 1. Heavy rusted jacket legs + cross-bracing grounded at Y = 0.
	legR := math.Max(0.50, math.Min(L, W)*0.042)
	braceR := legR * 0.45
	topAnchors, botAnchors := moilJacketAnchors(L*0.41, W*0.39, deckY, cfg.legs, 1.20)
	for i := 0; i < cfg.legs; i++ {
		moilAddPrismY(mats.steel, botAnchors[i].x, 0, legR*0.8, botAnchors[i].z, legR*2.2, legR*1.9, 6, 0, true, true)
		moilAddCylinder(mats.steel, botAnchors[i], topAnchors[i], legR*1.12, legR, segs, 0, false, true, true)
		// Welded scrap collar plates partway up each leg.
		mid := moilLerp(botAnchors[i], topAnchors[i], 0.55)
		moilAddPrismY(mats.hull, mid.x, mid.y-1.0, mid.y+1.0, mid.z, legR*1.38, legR*1.32, 6, rng.Float64()*math.Pi, true, true)
	}
	for t := 0; t < 2; t++ {
		f0 := 0.14 + float64(t)*0.38
		f1 := f0 + 0.36
		for i := 0; i < cfg.legs; i++ {
			j := (i + 1) % cfg.legs
			a0 := moilLerp(botAnchors[i], topAnchors[i], f0)
			b0 := moilLerp(botAnchors[j], topAnchors[j], f0)
			a1 := moilLerp(botAnchors[i], topAnchors[i], f1)
			b1 := moilLerp(botAnchors[j], topAnchors[j], f1)
			moilAddCylinder(mats.steel, a0, b0, braceR, braceR, 8, 0, false, true, true)
			moilAddCylinder(mats.steel, a0, b1, braceR*0.85, braceR*0.85, 8, 0, false, true, true)
			moilAddCylinder(mats.steel, b0, a1, braceR*0.85, braceR*0.85, 8, 0, false, true, true)
		}
	}

	// 2. Main armored deck + jagged patched scrap armor parapet walls.
	deckThick := 1.15
	moilAddBox(mats.steel, 0, deckY-deckThick*0.5, 0, L, deckThick, W)
	moilAddBox(mats.deck, 0, deckY+0.12, 0, L*0.96, 0.24, W*0.95)
	topY := deckY + 0.24

	// Patched scrap armor plates around all 4 edges with seed-varied heights and slight cant.
	plateCountX := 7
	plateW := L / float64(plateCountX)
	for _, signZ := range []float64{-1.0, 1.0} {
		pz := signZ * (W * 0.49)
		for i := 0; i < plateCountX; i++ {
			px := -L*0.5 + (float64(i)+0.5)*plateW
			ph := 1.6 + rng.Float64()*1.3
			tilt := (rng.Float64() - 0.5) * 0.22
			sub := mats.hull
			if (i+int(signZ+2))%3 == 0 {
				sub = mats.steel
			}
			p0 := moilVec3{px, topY, pz}
			p1 := moilVec3{px, topY + ph, pz + signZ*tilt}
			moilAddBoxOriented(sub, p0, p1, plateW*0.92, 0.22)
		}
	}
	plateCountZ := 5
	plateL := W / float64(plateCountZ)
	for _, signX := range []float64{-1.0, 1.0} {
		px := signX * (L * 0.49)
		for i := 0; i < plateCountZ; i++ {
			pz := -W*0.5 + (float64(i)+0.5)*plateL
			ph := 1.6 + rng.Float64()*1.3
			tilt := (rng.Float64() - 0.5) * 0.22
			sub := mats.hull
			if i%2 == 0 {
				sub = mats.steel
			}
			p0 := moilVec3{px, topY, pz}
			p1 := moilVec3{px + signX*tilt, topY + ph, pz}
			moilAddBoxOriented(sub, p0, p1, 0.22, plateL*0.92)
		}
	}

	// 3. Corner elevated watchtowers with floodlights.
	wtH := math.Max(5.5, derrickH*0.34)
	for _, cx := range []float64{-L * 0.40, L * 0.40} {
		for _, cz := range []float64{-W * 0.38, W * 0.38} {
			half := 1.15
			baseC := []moilVec3{
				{cx - half, topY, cz - half},
				{cx + half, topY, cz - half},
				{cx + half, topY, cz + half},
				{cx - half, topY, cz + half},
			}
			topC := []moilVec3{
				{cx - half*0.82, topY + wtH, cz - half*0.82},
				{cx + half*0.82, topY + wtH, cz - half*0.82},
				{cx + half*0.82, topY + wtH, cz + half*0.82},
				{cx - half*0.82, topY + wtH, cz + half*0.82},
			}
			moilAddTrussTower(mats.steel, baseC, topC, 3, 0.14, 0.08, 6)
			// Armored crow's-nest booth + sloped roof.
			boothY := topY + wtH
			moilAddBox(mats.deck, cx, boothY+0.12, cz, half*2.4, 0.24, half*2.4)
			moilAddBox(mats.hull, cx, boothY+0.95, cz, half*2.3, 1.4, half*2.3)
			moilAddBox(mats.steel, cx, boothY+2.35, cz, half*2.6, 0.22, half*2.6)
			// Corner posts between armored parapet and roof.
			for _, ox := range []float64{-half * 1.05, half * 1.05} {
				for _, oz := range []float64{-half * 1.05, half * 1.05} {
					moilAddBox(mats.steel, cx+ox, boothY+1.90, cz+oz, 0.16, 0.85, 0.16)
				}
			}
			// Outward-facing floodlight housing + bright emissive lens.
			outDir := moilUnit(moilVec3{cx, -0.25, cz})
			lampPos := moilVec3{cx + outDir.x*half*1.35, boothY + 2.10, cz + outDir.z*half*1.35}
			moilAddBox(mats.warning, lampPos.x, lampPos.y, lampPos.z, 0.55, 0.42, 0.55)
			moilAddSphere(mats.flame, lampPos.x+outDir.x*0.26, lampPos.y, lampPos.z+outDir.z*0.26, 0.24, 0.20, 0.24, 8, 6)
		}
	}

	// 4. Central fortified command citadel + salvaged armored derrick tower.
	citL := L * 0.34
	citW := W * 0.36
	citH := math.Max(4.5, derrickH*0.28)
	moilAddBox(mats.hull, 0, topY+citH*0.5, 0, citL, citH, citW)
	// Patched armor ribs across citadel facade.
	for i := -2; i <= 2; i++ {
		moilAddBox(mats.steel, float64(i)*citL*0.20, topY+citH*0.5, citW*0.51, 0.45, citH*0.92, 0.22)
		moilAddBox(mats.steel, float64(i)*citL*0.20, topY+citH*0.5, -citW*0.51, 0.45, citH*0.92, 0.22)
	}
	// Salvaged derrick rising from citadel roof.
	dBase := math.Min(citL, citW) * 0.32
	moilAddDerrickTower(mats, 0, topY+citH, 0, dBase, dBase*0.38, derrickH-citH, segs)

	// Salvaged crane arm on +X deck.
	moilAddCrane(mats.steel, mats.warning, L*0.24, topY, W*0.18, 0.35+(rng.Float64()-0.5)*0.6, L*0.34, 0.48, segs)

	// 5. Battered octagonal landing pad when Helipad is enabled.
	if cfg.helipad {
		heliR := math.Max(3.4, math.Min(L, W)*0.21)
		moilAddHelipad(mats, -L*0.5-heliR*0.28, topY+2.4, 0, heliR, moilVec3{-L * 0.35, topY + 0.5, 0}, segs)
	}

	// 6. Blazing industrial wasteland flare stack.
	if cfg.flare {
		moilAddFlareBoom(mats, moilVec3{L * 0.42, topY + 0.8, -W * 0.36}, moilUnit(moilVec3{0.55, 0.78, -0.30}), math.Max(10.0, derrickH*0.62), segs, rng)
	}
}

// --- Shared architectural sub-assemblies ---

func moilJacketAnchors(rx, rz, deckY float64, legs int, batter float64) ([]moilVec3, []moilVec3) {
	top := make([]moilVec3, legs)
	bot := make([]moilVec3, legs)
	if legs == 4 {
		signs := [][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
		for i, s := range signs {
			top[i] = moilVec3{s[0] * rx, deckY - 0.5, s[1] * rz}
			bot[i] = moilVec3{s[0] * rx * batter, 0, s[1] * rz * batter}
		}
		return top, bot
	}
	for i := 0; i < legs; i++ {
		a := math.Pi/4.0 + 2.0*math.Pi*float64(i)/float64(legs)
		ca, sa := math.Cos(a), math.Sin(a)
		top[i] = moilVec3{rx * ca, deckY - 0.5, rz * sa}
		bot[i] = moilVec3{rx * batter * ca, 0, rz * batter * sa}
	}
	return top, bot
}

func moilAddDerrickTower(mats *moilMats, cx, baseY, cz, baseHalf, topHalf, height float64, segs int) {
	if height <= 0.5 {
		return
	}
	baseC := []moilVec3{
		{cx - baseHalf, baseY, cz - baseHalf},
		{cx + baseHalf, baseY, cz - baseHalf},
		{cx + baseHalf, baseY, cz + baseHalf},
		{cx - baseHalf, baseY, cz + baseHalf},
	}
	topC := []moilVec3{
		{cx - topHalf, baseY + height, cz - topHalf},
		{cx + topHalf, baseY + height, cz - topHalf},
		{cx + topHalf, baseY + height, cz + topHalf},
		{cx - topHalf, baseY + height, cz + topHalf},
	}

	levels := int(math.Max(4, math.Min(10, math.Round(height/3.0))))
	chordR := math.Max(0.14, baseHalf*0.075)
	braceR := chordR * 0.56
	moilAddTrussTower(mats.steel, baseC, topC, levels, chordR, braceR, 6)

	// Central vertical kelly / drill pipe string inside derrick.
	moilAddCylinder(mats.steel, moilVec3{cx, baseY, cz}, moilVec3{cx, baseY + height*0.92, cz}, chordR*0.65, chordR*0.65, 8, 0, false, true, true)

	// Monkey-board working platform ~55% up the derrick.
	mbF := 0.55
	mbY := baseY + height*mbF
	mbHalf := baseHalf*(1.0-mbF) + topHalf*mbF
	moilAddBox(mats.deck, cx, mbY, cz+mbHalf*0.55, mbHalf*2.2, 0.22, mbHalf*1.4)
	moilAddDeckRailings(mats.warning, cx, mbY+0.11, cz+mbHalf*0.55, mbHalf*2.15, mbHalf*1.35, 0.95)

	// Crown block & sheave house at the top of the derrick.
	crownY := baseY + height
	moilAddBox(mats.warning, cx, crownY+0.45, cz, topHalf*2.5, 0.90, topHalf*2.5)
	moilAddBox(mats.steel, cx, crownY+1.25, cz, topHalf*1.7, 0.85, topHalf*1.7)
	// Aviation warning beacon mast + glowing orange/red beacon.
	mastTop := crownY + 2.65
	moilAddCylinder(mats.steel, moilVec3{cx, crownY + 1.65, cz}, moilVec3{cx, mastTop, cz}, 0.08, 0.06, 6, 0, false, true, true)
	moilAddSphere(mats.flame, cx, mastTop+0.25, cz, 0.30, 0.34, 0.30, segs, 6)
}

func moilAddLivingQuarters(mats *moilMats, cx, baseY, cz, sx, sy, sz float64, rng *moilRNG) {
	// Main accommodation box.
	moilAddBox(mats.hull, cx, baseY+sy*0.5, cz, sx, sy, sz)
	// Roof slab + parapet.
	moilAddBox(mats.deck, cx, baseY+sy+0.12, cz, sx*0.98, 0.24, sz*0.98)
	moilAddDeckRailings(mats.warning, cx, baseY+sy+0.24, cz, sx*0.94, sz*0.94, 0.95)

	// Horizontal steel floor bands / window mullions along the +X and -X facades.
	floors := int(math.Max(2, math.Min(4, math.Round(sy/2.4))))
	for f := 0; f < floors; f++ {
		fy := baseY + (float64(f)+0.55)*sy/float64(floors)
		moilAddBox(mats.steel, cx+sx*0.505, fy, cz, 0.14, sy/(float64(floors)*3.6), sz*0.84)
		moilAddBox(mats.steel, cx-sx*0.505, fy, cz, 0.14, sy/(float64(floors)*3.6), sz*0.84)
		// Subtle illuminated bridge/control windows on the top floor.
		if f == floors-1 {
			moilAddBox(mats.flame, cx+sx*0.512, fy, cz, 0.08, sy/(float64(floors)*5.0), sz*0.52)
		}
	}

	// Roof HVAC box + communications radar mast.
	hvacOff := (rng.Float64() - 0.5) * sz * 0.22
	moilAddBox(mats.steel, cx-sx*0.18, baseY+sy+0.75, cz+hvacOff, sx*0.32, 1.0, sz*0.26)
	mastX := cx + sx*0.24
	mastZ := cz - sz*0.22
	mastH := math.Max(3.2, sy*0.65)
	moilAddCylinder(mats.steel, moilVec3{mastX, baseY + sy + 0.24, mastZ}, moilVec3{mastX, baseY + sy + mastH, mastZ}, 0.14, 0.07, 8, 0, false, true, true)
	moilAddBox(mats.warning, mastX, baseY+sy+mastH*0.72, mastZ, 1.4, 0.18, 0.22)
	moilAddSphere(mats.flame, mastX, baseY+sy+mastH+0.18, mastZ, 0.22, 0.26, 0.22, 8, 6)
}

func moilAddHelipad(mats *moilMats, cx, y, cz, radius float64, supportBase moilVec3, segs int) {
	// Cantilevered steel support struts connecting helipad underside back to rig structure.
	for _, ang := range []float64{0, math.Pi * 0.5, math.Pi, math.Pi * 1.5} {
		pt := moilVec3{cx + radius*0.62*math.Cos(ang), y - 0.35, cz + radius*0.62*math.Sin(ang)}
		moilAddCylinder(mats.steel, supportBase, pt, 0.24, 0.20, 8, 0, false, true, true)
	}

	// Octagonal steel underframe + anti-slip helipad deck surface.
	moilAddPrismY(mats.steel, cx, y-0.42, y, cz, radius*1.04, radius*1.04, 8, math.Pi/8.0, true, true)
	moilAddPrismY(mats.deck, cx, y, y+0.16, cz, radius, radius, 8, math.Pi/8.0, false, true)
	topY := y + 0.16

	// Safety-yellow perimeter circle/octagon markings & crisp central "H" marking.
	ringPts := make([]moilVec3, 9)
	for i := 0; i <= 8; i++ {
		a := math.Pi/8.0 + 2.0*math.Pi*float64(i)/8.0
		ringPts[i] = moilVec3{cx + radius*0.84*math.Cos(a), topY + 0.03, cz + radius*0.84*math.Sin(a)}
	}
	for i := 0; i < 8; i++ {
		moilAddBoxOriented(mats.warning, ringPts[i], ringPts[i+1], 0.24, 0.05)
	}
	// Raised "H" marking centered on helipad.
	hHalf := radius * 0.38
	hSpan := radius * 0.26
	hBarW := math.Max(0.28, radius*0.10)
	moilAddBox(mats.warning, cx-hSpan, topY+0.04, cz, hBarW, 0.06, hHalf*2.0)
	moilAddBox(mats.warning, cx+hSpan, topY+0.04, cz, hBarW, 0.06, hHalf*2.0)
	moilAddBox(mats.warning, cx, topY+0.04, cz, hSpan*2.0, 0.06, hBarW)

	// Angled safety perimeter frame + emissive landing beacons at octagon corners.
	for i := 0; i < 8; i++ {
		a0 := math.Pi/8.0 + 2.0*math.Pi*float64(i)/8.0
		a1 := math.Pi/8.0 + 2.0*math.Pi*float64(i+1)/8.0
		p0 := moilVec3{cx + radius*1.08*math.Cos(a0), topY + 0.35, cz + radius*1.08*math.Sin(a0)}
		p1 := moilVec3{cx + radius*1.08*math.Cos(a1), topY + 0.35, cz + radius*1.08*math.Sin(a1)}
		moilAddCylinder(mats.warning, p0, p1, 0.055, 0.055, 6, 0, false, true, true)
		if i%2 == 0 {
			moilAddSphere(mats.flame, cx+radius*0.95*math.Cos(a0), topY+0.18, cz+radius*0.95*math.Sin(a0), 0.14, 0.16, 0.14, segs, 5)
		}
	}
}

func moilAddCrane(steel, warning *moilSubmesh, bx, by, bz, yaw, boomLen, boomElev float64, segs int) {
	pedH := 2.6
	pedR := 0.72
	// Cylindrical steel pedestal.
	moilAddCylinder(steel, moilVec3{bx, by, bz}, moilVec3{bx, by + pedH, bz}, pedR*1.12, pedR, segs, 0, false, true, true)

	// Rotating safety-yellow crane cab housing.
	dir := moilVec3{math.Cos(yaw), 0, math.Sin(yaw)}
	cabCenter := moilVec3{bx, by + pedH + 1.05, bz}
	cabBack := moilAdd(cabCenter, moilScale(dir, -1.65))
	cabFront := moilAdd(cabCenter, moilScale(dir, 1.35))
	moilAddBoxOriented(warning, cabBack, cabFront, 1.85, 1.85)

	// A-frame gantry above cab.
	gantryTop := moilAdd(cabCenter, moilVec3{-dir.x * 0.7, 2.75, -dir.z * 0.7})
	moilAddBoxOriented(steel, cabBack, gantryTop, 0.22, 0.22)
	moilAddBoxOriented(steel, cabFront, gantryTop, 0.22, 0.22)

	// Angled lattice/box crane boom.
	boomDir := moilUnit(moilVec3{math.Cos(yaw) * math.Cos(boomElev), math.Sin(boomElev), math.Sin(yaw) * math.Cos(boomElev)})
	boomBase := moilAdd(cabFront, moilVec3{0, -0.25, 0})
	boomTip := moilAdd(boomBase, moilScale(boomDir, boomLen))
	moilAddBoxOriented(warning, boomBase, boomTip, 0.65, 0.65)
	// Tension guy cable from gantry top to boom tip.
	moilAddCylinder(steel, gantryTop, boomTip, 0.055, 0.055, 6, 0, false, true, true)
	// Hoist cable & weighted hook block dangling from boom tip.
	hookY := math.Max(by+1.2, boomTip.y-boomLen*0.36)
	moilAddCylinder(steel, boomTip, moilVec3{boomTip.x, hookY, boomTip.z}, 0.045, 0.045, 6, 0, false, true, true)
	moilAddBox(warning, boomTip.x, hookY-0.35, boomTip.z, 0.46, 0.62, 0.46)
}

func moilAddFlareBoom(mats *moilMats, base, dir moilVec3, length float64, segs int, rng *moilRNG) {
	u, v, w := moilOrthoBasis(dir)
	tip := moilAdd(base, moilScale(w, length))

	// Triangular cantilevered steel truss boom.
	rBase := 1.05
	rTip := 0.34
	baseC := make([]moilVec3, 3)
	tipC := make([]moilVec3, 3)
	for i := 0; i < 3; i++ {
		a := 2.0 * math.Pi * float64(i) / 3.0
		off := moilAdd(moilScale(u, math.Cos(a)), moilScale(v, math.Sin(a)))
		baseC[i] = moilAdd(base, moilScale(off, rBase))
		tipC[i] = moilAdd(tip, moilScale(off, rTip))
	}
	moilAddTrussTower(mats.steel, baseC, tipC, 6, 0.13, 0.075, 6)

	// Gas feed pipe running along boom center to vertical flare tip.
	moilAddCylinder(mats.steel, base, tip, 0.22, 0.18, 8, 0, false, true, true)
	nozzleTop := moilVec3{tip.x, tip.y + 1.85, tip.z}
	moilAddCylinder(mats.steel, tip, nozzleTop, 0.24, 0.20, segs, 0, false, true, true)

	// Sculpted multi-lobed emissive orange gas flame plume.
	flameLen := math.Max(2.8, length*0.24)
	windDir := moilUnit(moilVec3{dir.x*0.35 + (rng.Float64()-0.5)*0.15, 1.0, dir.z*0.35 + (rng.Float64()-0.5)*0.15})
	moilAddFlamePlume(mats.flame, nozzleTop, windDir, flameLen, segs, rng)
}

func moilAddFlamePlume(m *moilSubmesh, origin, dir moilVec3, length float64, segs int, rng *moilRNG) {
	d := moilUnit(dir)
	u, v, _ := moilOrthoBasis(d)
	// Core teardrop flame lobes rising and tapering with slight organic wind jitter.
	lobes := 4
	for i := 0; i < lobes; i++ {
		f := float64(i) / float64(lobes)
		center := moilAdd(origin, moilScale(d, length*(0.22+f*0.62)))
		jitterU := (rng.Float64() - 0.5) * length * 0.08 * f
		jitterV := (rng.Float64() - 0.5) * length * 0.08 * f
		center = moilAdd(center, moilAdd(moilScale(u, jitterU), moilScale(v, jitterV)))
		rx := length * (0.28 - f*0.16)
		ry := length * (0.36 - f*0.14)
		moilAddSphere(m, center.x, center.y, center.z, rx, ry, rx, segs, 6)
	}
}

func moilAddTrussTower(m *moilSubmesh, baseCorners, topCorners []moilVec3, levels int, chordR, braceR float64, sides int) {
	n := len(baseCorners)
	if n < 3 || len(topCorners) != n || levels < 1 {
		return
	}
	// Main corner chords.
	for i := 0; i < n; i++ {
		moilAddCylinder(m, baseCorners[i], topCorners[i], chordR, chordR*0.90, sides, 0, false, true, true)
	}
	// Horizontal girts + diagonal X-bracing per bay.
	for lv := 0; lv < levels; lv++ {
		f0 := float64(lv) / float64(levels)
		f1 := float64(lv+1) / float64(levels)
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			a0 := moilLerp(baseCorners[i], topCorners[i], f0)
			b0 := moilLerp(baseCorners[j], topCorners[j], f0)
			a1 := moilLerp(baseCorners[i], topCorners[i], f1)
			b1 := moilLerp(baseCorners[j], topCorners[j], f1)
			if lv > 0 {
				moilAddCylinder(m, a0, b0, braceR, braceR, 6, 0, false, true, true)
			}
			if lv == levels-1 {
				moilAddCylinder(m, a1, b1, braceR, braceR, 6, 0, false, true, true)
			}
			moilAddCylinder(m, a0, b1, braceR*0.82, braceR*0.82, 6, 0, false, true, true)
			moilAddCylinder(m, b0, a1, braceR*0.82, braceR*0.82, 6, 0, false, true, true)
		}
	}
}

func moilAddDeckRailings(m *moilSubmesh, cx, y, cz, sx, sz, height float64) {
	hx, hz := sx*0.5, sz*0.5
	pts := []moilVec3{
		{cx - hx, y, cz - hz},
		{cx + hx, y, cz - hz},
		{cx + hx, y, cz + hz},
		{cx - hx, y, cz + hz},
		{cx - hx, y, cz - hz},
	}
	moilAddRailing(m, pts, height, 0.075, 0.055)
}

func moilAddRailing(m *moilSubmesh, pts []moilVec3, height, postR, railR float64) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		a, b := pts[i], pts[i+1]
		segLen := moilDist(a, b)
		if segLen < 1e-4 {
			continue
		}
		// Top and mid horizontal rails.
		moilAddCylinder(m, moilVec3{a.x, a.y + height, a.z}, moilVec3{b.x, b.y + height, b.z}, railR, railR, 6, 0, false, true, true)
		moilAddCylinder(m, moilVec3{a.x, a.y + height*0.52, a.z}, moilVec3{b.x, b.y + height*0.52, b.z}, railR*0.85, railR*0.85, 6, 0, false, true, true)
		// Vertical posts spaced ~3.5m apart.
		posts := int(math.Max(2, math.Round(segLen/3.5)))
		for p := 0; p < posts; p++ {
			t := float64(p) / float64(posts)
			pos := moilLerp(a, b, t)
			moilAddCylinder(m, pos, moilVec3{pos.x, pos.y + height, pos.z}, postR, postR, 6, 0, false, true, true)
		}
	}
}

// --- Low-level geometry primitives ---

type moilSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *moilSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = moilNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *moilSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *moilSubmesh) AddQuad(a, b, c, d, n moilVec3, u0, v0, u1, v1 float64) {
	// Ensure CCW winding matches outward normal n.
	ab := moilSub(b, a)
	ac := moilSub(c, a)
	if moilDot(moilCross(ab, ac), n) < 0 {
		b, d = d, b
	}
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type moilVec3 struct {
	x, y, z float64
}

func moilAdd(a, b moilVec3) moilVec3 { return moilVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func moilSub(a, b moilVec3) moilVec3 { return moilVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func moilScale(a moilVec3, s float64) moilVec3 { return moilVec3{a.x * s, a.y * s, a.z * s} }

func moilDot(a, b moilVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func moilLerp(a, b moilVec3, t float64) moilVec3 {
	return moilVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func moilDist(a, b moilVec3) float64 {
	d := moilSub(b, a)
	return math.Sqrt(d.x*d.x + d.y*d.y + d.z*d.z)
}

func moilCross(a, b moilVec3) moilVec3 {
	return moilVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func moilUnit(a moilVec3) moilVec3 {
	nx, ny, nz := moilNormalize3(a.x, a.y, a.z)
	return moilVec3{nx, ny, nz}
}

func moilOrthoBasis(axis moilVec3) (moilVec3, moilVec3, moilVec3) {
	w := moilUnit(axis)
	ref := moilVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = moilVec3{1, 0, 0}
	}
	u := moilUnit(moilCross(ref, w))
	v := moilUnit(moilCross(w, u))
	return u, v, w
}

func moilAddBox(m *moilSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X
	m.AddQuad(moilVec3{x1, y0, z1}, moilVec3{x1, y0, z0}, moilVec3{x1, y1, z0}, moilVec3{x1, y1, z1}, moilVec3{1, 0, 0}, 0, 0, 1, 1)
	// -X
	m.AddQuad(moilVec3{x0, y0, z0}, moilVec3{x0, y0, z1}, moilVec3{x0, y1, z1}, moilVec3{x0, y1, z0}, moilVec3{-1, 0, 0}, 0, 0, 1, 1)
	// +Y
	m.AddQuad(moilVec3{x0, y1, z1}, moilVec3{x1, y1, z1}, moilVec3{x1, y1, z0}, moilVec3{x0, y1, z0}, moilVec3{0, 1, 0}, 0, 0, 1, 1)
	// -Y
	m.AddQuad(moilVec3{x0, y0, z0}, moilVec3{x1, y0, z0}, moilVec3{x1, y0, z1}, moilVec3{x0, y0, z1}, moilVec3{0, -1, 0}, 0, 0, 1, 1)
	// +Z
	m.AddQuad(moilVec3{x0, y0, z1}, moilVec3{x1, y0, z1}, moilVec3{x1, y1, z1}, moilVec3{x0, y1, z1}, moilVec3{0, 0, 1}, 0, 0, 1, 1)
	// -Z
	m.AddQuad(moilVec3{x1, y0, z0}, moilVec3{x0, y0, z0}, moilVec3{x0, y1, z0}, moilVec3{x1, y1, z0}, moilVec3{0, 0, -1}, 0, 0, 1, 1)
}

func moilAddBoxOriented(m *moilSubmesh, p0, p1 moilVec3, width, height float64) {
	axis := moilSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || width <= 1e-8 || height <= 1e-8 {
		return
	}
	u, v, w := moilOrthoBasis(axis)
	hu := moilScale(u, width*0.5)
	hv := moilScale(v, height*0.5)

	c000 := moilSub(moilSub(p0, hu), hv)
	c100 := moilSub(moilAdd(p0, hu), hv)
	c110 := moilAdd(moilAdd(p0, hu), hv)
	c010 := moilAdd(moilSub(p0, hu), hv)

	c001 := moilSub(moilSub(p1, hu), hv)
	c101 := moilSub(moilAdd(p1, hu), hv)
	c111 := moilAdd(moilAdd(p1, hu), hv)
	c011 := moilAdd(moilSub(p1, hu), hv)

	m.AddQuad(c000, c100, c110, c010, moilScale(w, -1), 0, 0, 1, 1)
	m.AddQuad(c001, c101, c111, c011, w, 0, 0, 1, 1)
	m.AddQuad(c100, c101, c111, c110, u, 0, 0, 1, 1)
	m.AddQuad(c001, c000, c010, c011, moilScale(u, -1), 0, 0, 1, 1)
	m.AddQuad(c010, c110, c111, c011, v, 0, 0, 1, 1)
	m.AddQuad(c001, c101, c100, c000, moilScale(v, -1), 0, 0, 1, 1)
}

func moilAddCylinder(m *moilSubmesh, p0, p1 moilVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := moilSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := moilOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base moilVec3, rad, angle float64) moilVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return moilAdd(base, moilAdd(moilScale(uAxis, rad*c), moilScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) moilVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := moilAdd(moilScale(uAxis, c), moilScale(vAxis, s))
		return moilUnit(moilAdd(moilScale(radDir, nr), moilScale(wAxis, nw)))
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
		nStart := moilScale(wAxis, -1)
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

func moilAddPrismY(m *moilSubmesh, cx, y0, y1, cz, r0, r1 float64, sides int, rotOffset float64, capBottom, capTop bool) {
	moilAddCylinder(m, moilVec3{cx, y0, cz}, moilVec3{cx, y1, cz}, r0, r1, sides, rotOffset, true, capBottom, capTop)
}

func moilAddSphere(m *moilSubmesh, cx, cy, cz, rx, ry, rz float64, uSegs, vSegs int) {
	if uSegs < 4 {
		uSegs = 4
	}
	if vSegs < 3 {
		vSegs = 3
	}
	for j := 0; j < vSegs; j++ {
		phi0 := math.Pi * float64(j) / float64(vSegs)
		phi1 := math.Pi * float64(j+1) / float64(vSegs)
		v0 := float64(j) / float64(vSegs)
		v1 := float64(j+1) / float64(vSegs)

		sp0, cp0 := math.Sin(phi0), math.Cos(phi0)
		sp1, cp1 := math.Sin(phi1), math.Cos(phi1)

		for i := 0; i < uSegs; i++ {
			th0 := 2.0 * math.Pi * float64(i) / float64(uSegs)
			th1 := 2.0 * math.Pi * float64(i+1) / float64(uSegs)
			u0 := float64(i) / float64(uSegs)
			u1 := float64(i+1) / float64(uSegs)

			ct0, st0 := math.Cos(th0), math.Sin(th0)
			ct1, st1 := math.Cos(th1), math.Sin(th1)

			ptNorm := func(sp, cp, ct, st float64) (moilVec3, moilVec3) {
				p := moilVec3{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
				n := moilUnit(moilVec3{sp * ct / math.Max(rx, 1e-6), cp / math.Max(ry, 1e-6), sp * st / math.Max(rz, 1e-6)})
				return p, n
			}

			p00, n00 := ptNorm(sp0, cp0, ct0, st0)
			p10, n10 := ptNorm(sp0, cp0, ct1, st1)
			p11, n11 := ptNorm(sp1, cp1, ct1, st1)
			p01, n01 := ptNorm(sp1, cp1, ct0, st0)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			if j > 0 {
				m.AddTri(va, vb, vc)
			}
			if j < vSegs-1 {
				m.AddTri(va, vc, vd)
			}
		}
	}
}

// --- Utilities ---

func moilNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type moilRNG struct {
	state uint64
}

func moilNewRNG(seed int64) *moilRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &moilRNG{state: s}
}

func (r *moilRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *moilRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func moilCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func moilCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{moilCleanZero(v[0]), moilCleanZero(v[1]), moilCleanZero(v[2])}
}

func moilIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func moilParseHexRGBLinear(raw string) ([3]float64, error) {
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
		moilSRGBToLinear(float64(r) / 255.0),
		moilSRGBToLinear(float64(g) / 255.0),
		moilSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func moilSRGBToLinear(c float64) float64 {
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

func moilWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshoilrig-*.tmp")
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
