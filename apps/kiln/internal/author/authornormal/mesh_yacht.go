package authornormal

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
	mychDefaultPreset   = "superyacht"
	mychDefaultSegments = 24
	mychDefaultSeed     = int64(1)

	mychMinSegments = 8
	mychMaxSegments = 64
	mychMinDecks    = 1
	mychMaxDecks    = 5
)

// MeshYachtOptions configures BuildMeshYacht and WriteMeshYachtGLB.
type MeshYachtOptions struct {
	Preset      string
	Length      float64
	Beam        float64
	Height      float64
	Decks       int
	MastHeight  float64
	Sails       *bool
	Segments    int
	Seed        int64
	HullColor   string
	DeckColor   string
	GlassColor  string
	TrimColor   string
	AccentColor string
}

// DefaultMeshYachtOptions returns the default procedural luxury yacht generator options.
func DefaultMeshYachtOptions() MeshYachtOptions {
	return MeshYachtOptions{
		Preset:   mychDefaultPreset,
		Segments: mychDefaultSegments,
		Seed:     mychDefaultSeed,
	}
}

// MeshYachtReport summarizes a BuildMeshYacht or WriteMeshYachtGLB run.
type MeshYachtReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Length     float64    `json:"length"`
	Beam       float64    `json:"beam"`
	Height     float64    `json:"height"`
	Decks      int        `json:"decks"`
	MastHeight float64    `json:"mastHeight"`
	Sails      bool       `json:"sails"`
	Segments   int        `json:"segments"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mychPresetDefaults struct {
	length      float64
	beam        float64
	height      float64
	decks       int
	mastHeight  float64
	sails       bool
	hullColor   string
	deckColor   string
	glassColor  string
	trimColor   string
	accentColor string
	sailColor   string
}

var mychPresetTable = map[string]mychPresetDefaults{
	"superyacht": {
		length:      48.0,
		beam:        9.2,
		height:      11.5,
		decks:       3,
		mastHeight:  6.5,
		sails:       false,
		hullColor:   "#f4f6f8",
		deckColor:   "#b8844e",
		glassColor:  "#0d1826",
		trimColor:   "#d8dfe6",
		accentColor: "#38c8e8",
		sailColor:   "#f0ece4",
	},
	"sport": {
		length:      18.0,
		beam:        4.8,
		height:      4.2,
		decks:       1,
		mastHeight:  2.6,
		sails:       false,
		hullColor:   "#eef2f6",
		deckColor:   "#b57f48",
		glassColor:  "#0c1622",
		trimColor:   "#cfd6de",
		accentColor: "#ffbe5c",
		sailColor:   "#ece7dc",
	},
	"sailing": {
		length:      16.0,
		beam:        4.4,
		height:      3.0,
		decks:       1,
		mastHeight:  19.0,
		sails:       true,
		hullColor:   "#1d3557",
		deckColor:   "#c69760",
		glassColor:  "#101d2c",
		trimColor:   "#d4dbe2",
		accentColor: "#e63946",
		sailColor:   "#f6f3eb",
	},
	"runabout": {
		length:      9.0,
		beam:        2.5,
		height:      1.65,
		decks:       1,
		mastHeight:  0.0,
		sails:       false,
		hullColor:   "#6e2c14",
		deckColor:   "#8c3b1c",
		glassColor:  "#182b3a",
		trimColor:   "#e2e7ec",
		accentColor: "#f2c97d",
		sailColor:   "#f2e6cf",
	},
	"catamaran": {
		length:      20.0,
		beam:        9.6,
		height:      5.4,
		decks:       2,
		mastHeight:  16.0,
		sails:       true,
		hullColor:   "#f2f5f8",
		deckColor:   "#bd8a52",
		glassColor:  "#0f1d2b",
		trimColor:   "#d2dae2",
		accentColor: "#40c4e0",
		sailColor:   "#f4f1e8",
	},
}

type mychNormalizedOpts struct {
	preset      string
	length      float64
	beam        float64
	height      float64
	decks       int
	mastHeight  float64
	sails       bool
	segments    int
	seed        int64
	hullColor   [3]float64
	deckColor   [3]float64
	glassColor  [3]float64
	trimColor   [3]float64
	accentColor [3]float64
	sailColor   [3]float64
}

func mychNormalizeOptions(opts MeshYachtOptions) (mychNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mychDefaultPreset
	}
	def, ok := mychPresetTable[preset]
	if !ok {
		return mychNormalizedOpts{}, fmt.Errorf("gen mesh yacht: unsupported preset %q (want superyacht, sport, sailing, runabout, or catamaran)", opts.Preset)
	}

	length := opts.Length
	if length == 0 {
		length = def.length
	}
	if !mychIsFinite(length) || length <= 0 {
		return mychNormalizedOpts{}, fmt.Errorf("gen mesh yacht: length must be finite and > 0, got %v", opts.Length)
	}

	beam := opts.Beam
	if beam == 0 {
		beam = def.beam * (length / def.length)
	}
	if !mychIsFinite(beam) || beam <= 0 {
		return mychNormalizedOpts{}, fmt.Errorf("gen mesh yacht: beam must be finite and > 0, got %v", opts.Beam)
	}

	height := opts.Height
	if height == 0 {
		height = def.height * (length / def.length)
	}
	if !mychIsFinite(height) || height <= 0 {
		return mychNormalizedOpts{}, fmt.Errorf("gen mesh yacht: height must be finite and > 0, got %v", opts.Height)
	}

	decks := opts.Decks
	if decks == 0 {
		decks = def.decks
	}
	if decks < mychMinDecks || decks > mychMaxDecks {
		return mychNormalizedOpts{}, fmt.Errorf("gen mesh yacht: decks must be in [%d, %d], got %d", mychMinDecks, mychMaxDecks, decks)
	}

	mastHeight := opts.MastHeight
	if mastHeight == 0 {
		mastHeight = def.mastHeight * (length / def.length)
	}
	if !mychIsFinite(mastHeight) || mastHeight < 0 {
		return mychNormalizedOpts{}, fmt.Errorf("gen mesh yacht: mast-height must be finite and >= 0, got %v", opts.MastHeight)
	}

	sails := def.sails
	if opts.Sails != nil {
		sails = *opts.Sails
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mychDefaultSegments
	}
	if segments < mychMinSegments || segments > mychMaxSegments {
		return mychNormalizedOpts{}, fmt.Errorf("gen mesh yacht: segments must be in [%d, %d], got %d", mychMinSegments, mychMaxSegments, segments)
	}

	hullHex := strings.TrimSpace(opts.HullColor)
	if hullHex == "" {
		hullHex = def.hullColor
	}
	hullColor, err := mychParseHexRGBLinear(hullHex)
	if err != nil {
		return mychNormalizedOpts{}, diag.Usagef("-hull-color: %v", err)
	}

	deckHex := strings.TrimSpace(opts.DeckColor)
	if deckHex == "" {
		deckHex = def.deckColor
	}
	deckColor, err := mychParseHexRGBLinear(deckHex)
	if err != nil {
		return mychNormalizedOpts{}, diag.Usagef("-deck-color: %v", err)
	}

	glassHex := strings.TrimSpace(opts.GlassColor)
	if glassHex == "" {
		glassHex = def.glassColor
	}
	glassColor, err := mychParseHexRGBLinear(glassHex)
	if err != nil {
		return mychNormalizedOpts{}, diag.Usagef("-glass-color: %v", err)
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = def.trimColor
	}
	trimColor, err := mychParseHexRGBLinear(trimHex)
	if err != nil {
		return mychNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	accentHex := strings.TrimSpace(opts.AccentColor)
	if accentHex == "" {
		accentHex = def.accentColor
	}
	accentColor, err := mychParseHexRGBLinear(accentHex)
	if err != nil {
		return mychNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	sailColor, err := mychParseHexRGBLinear(def.sailColor)
	if err != nil {
		return mychNormalizedOpts{}, fmt.Errorf("gen mesh yacht: sail-color: %w", err)
	}

	return mychNormalizedOpts{
		preset:      preset,
		length:      length,
		beam:        beam,
		height:      height,
		decks:       decks,
		mastHeight:  mastHeight,
		sails:       sails,
		segments:    segments,
		seed:        opts.Seed,
		hullColor:   hullColor,
		deckColor:   deckColor,
		glassColor:  glassColor,
		trimColor:   trimColor,
		accentColor: accentColor,
		sailColor:   sailColor,
	}, nil
}

type mychRig struct {
	hull   *mychSubmesh
	deck   *mychSubmesh
	glass  *mychSubmesh
	trim   *mychSubmesh
	accent *mychSubmesh
	sail   *mychSubmesh
}

// BuildMeshYacht constructs a deterministic procedural luxury watercraft model.
func BuildMeshYacht(opts MeshYachtOptions) (*scenemodel.Built, MeshYachtReport, error) {
	cfg, err := mychNormalizeOptions(opts)
	if err != nil {
		return nil, MeshYachtReport{}, err
	}

	rig := &mychRig{
		hull:   &mychSubmesh{},
		deck:   &mychSubmesh{},
		glass:  &mychSubmesh{},
		trim:   &mychSubmesh{},
		accent: &mychSubmesh{},
		sail:   &mychSubmesh{},
	}
	rng := mychNewRNG(cfg.seed)

	switch cfg.preset {
	case "superyacht":
		mychBuildSuperyacht(cfg, rng, rig)
	case "sport":
		mychBuildSport(cfg, rng, rig)
	case "sailing":
		mychBuildSailing(cfg, rng, rig)
	case "runabout":
		mychBuildRunabout(cfg, rng, rig)
	case "catamaran":
		mychBuildCatamaran(cfg, rng, rig)
	}

	// Ground the yacht so its lowest point sits at Y = 0.
	allMeshes := []*mychSubmesh{rig.hull, rig.deck, rig.glass, rig.trim, rig.accent, rig.sail}
	minY := math.Inf(1)
	for _, m := range allMeshes {
		for _, v := range m.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, m := range allMeshes {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	hullRough := float32(0.16)
	hullMetal := float32(0.06)
	deckRough := float32(0.62)
	deckMetal := float32(0.02)
	if cfg.preset == "runabout" {
		// Glossy varnished mahogany hull and inlaid deck.
		hullRough = 0.14
		hullMetal = 0.04
		deckRough = 0.22
		deckMetal = 0.04
	}

	emissiveScale := float32(1.45)
	if cfg.preset == "sailing" || cfg.preset == "runabout" {
		emissiveScale = 0.85
	}

	type mychMatSlot struct {
		mesh *mychSubmesh
		mat  scenemodel.Material
	}
	slots := []mychMatSlot{
		{
			mesh: rig.hull,
			mat: scenemodel.Material{
				Name:      "yacht_hull",
				BaseColor: math3d.Vec4{X: float32(cfg.hullColor[0]), Y: float32(cfg.hullColor[1]), Z: float32(cfg.hullColor[2]), W: 1.0},
				Roughness: hullRough,
				Metallic:  hullMetal,
			},
		},
		{
			mesh: rig.deck,
			mat: scenemodel.Material{
				Name:      "yacht_deck",
				BaseColor: math3d.Vec4{X: float32(cfg.deckColor[0]), Y: float32(cfg.deckColor[1]), Z: float32(cfg.deckColor[2]), W: 1.0},
				Roughness: deckRough,
				Metallic:  deckMetal,
			},
		},
		{
			mesh: rig.glass,
			mat: scenemodel.Material{
				Name:      "yacht_glass",
				BaseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 1.0},
				Roughness: 0.06,
				Metallic:  0.18,
			},
		},
		{
			mesh: rig.trim,
			mat: scenemodel.Material{
				Name:        "yacht_trim",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.trimColor[0]), Y: float32(cfg.trimColor[1]), Z: float32(cfg.trimColor[2]), W: 1.0},
				Roughness:   0.16,
				Metallic:    0.92,
			},
		},
		{
			mesh: rig.accent,
			mat: scenemodel.Material{
				Name:        "yacht_accent",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.accentColor[0]), Y: float32(cfg.accentColor[1]), Z: float32(cfg.accentColor[2]), W: 1.0},
				Roughness:   0.18,
				Metallic:    0.12,
				Emissive: math3d.Vec3{
					X: float32(cfg.accentColor[0]) * emissiveScale,
					Y: float32(cfg.accentColor[1]) * emissiveScale,
					Z: float32(cfg.accentColor[2]) * emissiveScale,
				},
			},
		},
		{
			mesh: rig.sail,
			mat: scenemodel.Material{
				Name:        "yacht_sail",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.sailColor[0]), Y: float32(cfg.sailColor[1]), Z: float32(cfg.sailColor[2]), W: 1.0},
				Roughness:   0.72,
				Metallic:    0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, s := range slots {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.WithArea(s.mesh.positions, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("yacht")
	if err := root.AddChild(node); err != nil {
		return nil, MeshYachtReport{}, fmt.Errorf("gen mesh yacht: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"yacht": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "yacht",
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

	rep := MeshYachtReport{
		Preset:     cfg.preset,
		Length:     cfg.length,
		Beam:       cfg.beam,
		Height:     cfg.height,
		Decks:      cfg.decks,
		MastHeight: cfg.mastHeight,
		Sails:      cfg.sails,
		Segments:   cfg.segments,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mychCleanVec3(bMin),
		BoundsMax:  mychCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshYachtGLB generates a procedural luxury yacht model and writes it atomically to outPath.
func WriteMeshYachtGLB(outPath string, opts MeshYachtOptions) (MeshYachtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshYachtReport{}, errors.New("gen mesh yacht: output path is required")
	}

	built, rep, err := BuildMeshYacht(opts)
	if err != nil {
		return MeshYachtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshYachtReport{}, fmt.Errorf("gen mesh yacht: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshYachtReport{}, fmt.Errorf("gen mesh yacht: mkdir: %w", err)
	}
	if err := mychWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshYachtReport{}, fmt.Errorf("gen mesh yacht: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

// mychBuildSuperyacht builds a multi-deck luxury superyacht with flared bow,
// stepped streamlined decks, wraparound black-glass windows, teak aft swim deck
// with jacuzzi pool, bow helipad, radar dome arch mast, chrome railings, and warm deck lighting.
func mychBuildSuperyacht(cfg mychNormalizedOpts, rng *mychRNG, rig *mychRig) {
	L := cfg.length
	B := cfg.beam
	H := cfg.height
	hullH := H * 0.36
	segs := cfg.segments

	// Sculpted flared-bow ocean superyacht hull.
	stations := mychMakeHullStations(L, B, hullH, segs, mychHullProfile{
		bowRake:       0.12,
		sternBeamFrac: 0.78,
		bowFlare:      1.18,
		sheerBowRise:  0.22,
		sheerAftDrop:  -0.06,
		keelDrop:      0.16,
		deadrise:      0.28,
		tumblehome:    0.0,
	})
	mychLoftHull(rig.hull, rig.deck, stations, 0.0)

	// Dark waterline boot-stripe and chrome rub-rail along both hull flanks.
	mychAddWaterlineStripe(rig.trim, stations, 0.24, 0.34, 0.025, 0.0)
	mychAddWaterlineStripe(rig.trim, stations, 0.92, 0.98, 0.03, 0.0)

	// Underwater hull accent light strip near the stern waterline.
	mychAddWaterlineStripe(rig.accent, stations[:len(stations)/2+1], 0.10, 0.16, 0.02, 0.0)

	// Teak-planked aft swim deck extension + twin stern stairways.
	swimLen := L * 0.085
	swimW := B * 0.72
	swimY := hullH * 0.34
	swimZ := -L*0.5 - swimLen*0.35
	rig.hull.AddBox(0, swimY-hullH*0.10, swimZ, swimW, hullH*0.20, swimLen)
	rig.deck.AddBox(0, swimY+0.04, swimZ, swimW*0.95, 0.08, swimLen*0.92)
	// Twin curved-look stepped stern stairs leading from swim deck to main deck.
	steps := 4
	for _, side := range []float64{-1, 1} {
		sx := side * swimW * 0.36
		for s := 0; s < steps; s++ {
			t := float64(s) / float64(steps)
			sy := swimY + 0.08 + t*(hullH*0.60)
			sz := -L*0.5 + t*(L*0.05)
			rig.deck.AddBox(sx, sy, sz, swimW*0.18, 0.14, L*0.022)
		}
	}

	// Aft jacuzzi pool recessed on the aft main deck.
	poolZ := -L * 0.36
	poolW := B * 0.34
	poolL := L * 0.085
	poolY := hullH * 0.96
	rig.hull.AddBox(0, poolY+0.16, poolZ, poolW+0.55, 0.38, poolL+0.55)
	rig.trim.AddBox(0, poolY+0.36, poolZ, poolW+0.42, 0.05, poolL+0.42)
	rig.accent.AddBox(0, poolY+0.31, poolZ, poolW, 0.08, poolL)

	// Bow helipad circle on the foredeck.
	heliZ := L * 0.28
	heliR := math.Min(B*0.30, L*0.072)
	heliY := mychStationDeckY(stations, heliZ) + 0.08
	rig.deck.AddCylinder([3]float64{0, heliY, heliZ}, [3]float64{0, heliY + 0.12, heliZ}, heliR, heliR*0.98, segs, true, true)
	rig.trim.AddTorus([3]float64{0, heliY + 0.13, heliZ}, [3]float64{0, 1, 0}, heliR*0.90, heliR*0.035, segs, 8)
	rig.accent.AddTorus([3]float64{0, heliY + 0.135, heliZ}, [3]float64{0, 1, 0}, heliR*0.80, heliR*0.028, segs, 8)
	// Helipad "H" marking in emissive accent.
	hBar := heliR * 0.48
	hThick := heliR * 0.09
	rig.accent.AddBox(-hBar*0.45, heliY+0.135, heliZ, hThick, 0.025, hBar)
	rig.accent.AddBox(hBar*0.45, heliY+0.135, heliZ, hThick, 0.025, hBar)
	rig.accent.AddBox(0, heliY+0.135, heliZ, hBar*0.90, 0.025, hThick)

	// Stepped streamlined superstructure decks with wraparound black glass and overhang accent lights.
	superBaseY := hullH * 0.96
	superTotalH := H - hullH
	if superTotalH < H*0.40 {
		superTotalH = H * 0.40
	}
	deckH := superTotalH / float64(cfg.decks)
	topDeckY := superBaseY
	topDeckZ := -L * 0.05
	topDeckLen := L * 0.30
	topDeckW := B * 0.56

	for d := 0; d < cfg.decks; d++ {
		frac := float64(d) / math.Max(1, float64(cfg.decks))
		y0 := superBaseY + float64(d)*deckH
		dLen := L * (0.56 - frac*0.24)
		dW := B * (0.82 - frac*0.18)
		dCenterZ := -L*0.05 + frac*L*0.02

		// Streamlined cabin block with raked forward brow.
		mychAddStreamlinedCabin(rig.hull, rig.glass, rig.deck, rig.accent, dCenterZ, y0, dW, deckH, dLen, segs)

		// Aft open teak lounge balcony on each deck.
		aftDeckZ := dCenterZ - dLen*0.5 - dLen*0.08
		rig.deck.AddBox(0, y0+0.06, aftDeckZ, dW*0.92, 0.10, dLen*0.16)
		// Sun-pad loungers on aft balcony.
		for _, side := range []float64{-1, 1} {
			rig.sail.AddBox(side*dW*0.26, y0+0.24, aftDeckZ, dW*0.24, 0.24, dLen*0.11)
		}

		// Chrome aft balcony railings.
		railY := y0 + 0.12
		railH := math.Min(1.05, deckH*0.42)
		balcPts := [][3]float64{
			{-dW * 0.45, railY, dCenterZ - dLen*0.46},
			{-dW * 0.45, railY, aftDeckZ - dLen*0.075},
			{dW * 0.45, railY, aftDeckZ - dLen*0.075},
			{dW * 0.45, railY, dCenterZ - dLen*0.46},
		}
		mychAddRailing(rig.trim, balcPts, railH, 0.035, 0.028)

		topDeckY = y0 + deckH
		topDeckZ = dCenterZ
		topDeckLen = dLen
		topDeckW = dW
	}

	// Chrome bow railings tracing the foredeck sheer line.
	bowRailPts := mychBuildBowRailPath(stations, 0.35, 0.96, 12)
	mychAddRailing(rig.trim, bowRailPts, math.Min(1.05, hullH*0.30), 0.038, 0.03)

	// Radar dome arch mast on top deck.
	if cfg.mastHeight > 0.05 {
		mychBuildRadarMast(rig, topDeckZ+topDeckLen*0.04, topDeckY, topDeckW*0.62, cfg.mastHeight, segs, rng)
	}

	// Optional sails if explicitly requested on superyacht.
	if cfg.sails && cfg.mastHeight > 1.0 {
		mastZ := topDeckZ + topDeckLen*0.04
		mychAddSloopSails(rig.sail, rig.trim, mastZ, topDeckY, cfg.mastHeight, L*0.22, L*0.16, B*0.12, segs)
	}
}

// mychBuildSport builds an aerodynamic fast express motor yacht with raked radar arch,
// sun-pad foredeck, and tinted cockpit windscreen.
func mychBuildSport(cfg mychNormalizedOpts, rng *mychRNG, rig *mychRig) {
	L := cfg.length
	B := cfg.beam
	H := cfg.height
	hullH := H * 0.48
	segs := cfg.segments

	stations := mychMakeHullStations(L, B, hullH, segs, mychHullProfile{
		bowRake:       0.16,
		sternBeamFrac: 0.84,
		bowFlare:      1.12,
		sheerBowRise:  0.16,
		sheerAftDrop:  -0.12,
		keelDrop:      0.14,
		deadrise:      0.34,
		tumblehome:    0.02,
	})
	mychLoftHull(rig.hull, rig.deck, stations, 0.0)

	// Sport hull stripe and side hull portlight windows.
	mychAddWaterlineStripe(rig.trim, stations, 0.20, 0.28, 0.02, 0.0)
	mychAddWaterlineStripe(rig.glass, stations[len(stations)/4:len(stations)*3/4], 0.56, 0.72, 0.025, 0.0)

	// Integrated teak aft swim platform.
	swimLen := L * 0.10
	swimY := hullH * 0.30
	rig.hull.AddBox(0, swimY-hullH*0.08, -L*0.5-swimLen*0.32, B*0.80, hullH*0.18, swimLen)
	rig.deck.AddBox(0, swimY+0.04, -L*0.5-swimLen*0.32, B*0.76, 0.06, swimLen*0.92)
	// Underwater stern accent glow.
	rig.accent.AddBox(0, swimY-hullH*0.14, -L*0.5-swimLen*0.80, B*0.60, 0.06, 0.06)

	// Raised aerodynamic foredeck with sun-pad cushions.
	foreY := mychStationDeckY(stations, L*0.20)
	rig.hull.AddBox(0, foreY+hullH*0.08, L*0.18, B*0.66, hullH*0.18, L*0.28)
	rig.deck.AddBox(0, foreY+hullH*0.18, L*0.18, B*0.60, 0.05, L*0.25)
	// Twin sun-pad cushions on foredeck.
	for _, side := range []float64{-1, 1} {
		rig.sail.AddBox(side*B*0.15, foreY+hullH*0.24, L*0.17, B*0.24, 0.14, L*0.19)
	}

	// Swept-back tinted cockpit windscreen & low-profile express cabin.
	cabY := hullH * 0.92
	cabH := H * 0.36
	cabW := B * 0.76
	cabZ := -L * 0.02
	cabLen := L * 0.34
	// Sleek hardtop / windshield side pillars + wraparound tinted windscreen.
	wsAngle := 0.68 // raked backward
	wsUp := [3]float64{0, math.Cos(wsAngle), -math.Sin(wsAngle)}
	wsFwd := [3]float64{0, math.Sin(wsAngle), math.Cos(wsAngle)}
	wsCenter := [3]float64{0, cabY + cabH*0.48, cabZ + cabLen*0.34}
	rig.glass.AddOrientedBox(wsCenter, [3]float64{1, 0, 0}, wsUp, wsFwd, cabW*0.88, cabH*0.92, 0.07)
	// Chrome windscreen top and base frame.
	rig.trim.AddOrientedBox([3]float64{0, cabY + cabH*0.88, cabZ + cabLen*0.14}, [3]float64{1, 0, 0}, wsUp, wsFwd, cabW*0.90, 0.07, 0.09)
	// Side tinted cockpit wings.
	for _, side := range []float64{-1, 1} {
		rig.glass.AddBox(side*cabW*0.44, cabY+cabH*0.34, cabZ-cabLen*0.02, 0.07, cabH*0.64, cabLen*0.56)
		rig.trim.AddBox(side*cabW*0.44, cabY+cabH*0.67, cabZ-cabLen*0.02, 0.09, 0.06, cabLen*0.58)
	}

	// Open cockpit helm, seats, U-shaped aft lounge, and warm accent lighting.
	cockpitY := hullH * 0.88
	rig.hull.AddBox(B*0.18, cockpitY+0.42, cabZ+cabLen*0.14, B*0.26, 0.65, L*0.06)
	rig.trim.AddTorus([3]float64{B * 0.18, cockpitY + 0.74, cabZ + cabLen*0.09}, [3]float64{0, 0.3, -0.95}, B*0.065, 0.02, 16, 8)
	// Helm seats & aft lounge.
	rig.sail.AddBox(B*0.18, cockpitY+0.42, cabZ-L*0.01, B*0.18, 0.50, L*0.05)
	rig.sail.AddBox(-B*0.18, cockpitY+0.42, cabZ-L*0.01, B*0.18, 0.50, L*0.05)
	rig.sail.AddBox(0, cockpitY+0.34, -L*0.30, B*0.64, 0.34, L*0.09)
	rig.sail.AddBox(0, cockpitY+0.58, -L*0.34, B*0.64, 0.36, L*0.03)
	// Warm cockpit deck accent strips.
	for _, side := range []float64{-1, 1} {
		rig.accent.AddBox(side*cabW*0.41, cockpitY+0.12, -L*0.18, 0.04, 0.04, L*0.30)
	}

	// Swept-back raked radar arch spanning the cockpit.
	archH := cfg.mastHeight
	if archH <= 0.1 {
		archH = H * 0.55
	}
	archBaseZ := -L * 0.16
	archTopZ := archBaseZ - L*0.09
	archTopY := cabY + archH
	for _, side := range []float64{-1, 1} {
		p0 := [3]float64{side * cabW * 0.46, cabY + 0.05, archBaseZ}
		p1 := [3]float64{side * cabW * 0.36, archTopY, archTopZ}
		rig.hull.AddCylinder(p0, p1, B*0.055, B*0.042, 10, true, true)
	}
	// Arch top wing & radar dome.
	rig.hull.AddBox(0, archTopY, archTopZ, cabW*0.78, B*0.055, L*0.065)
	rig.hull.AddSphere(0, archTopY+B*0.065, archTopZ, B*0.085, B*0.048, B*0.085, segs/2)
	rig.trim.AddCylinder([3]float64{0, archTopY + B*0.09, archTopZ}, [3]float64{0, archTopY + B*0.24, archTopZ}, 0.025, 0.015, 8, true, true)
	rig.accent.AddSphere(0, archTopY+B*0.25, archTopZ, 0.04, 0.04, 0.04, 8)

	// Chrome bow pulpit railings.
	bowRailPts := mychBuildBowRailPath(stations, 0.48, 0.96, 10)
	mychAddRailing(rig.trim, bowRailPts, math.Min(0.75, hullH*0.36), 0.026, 0.022)

	// Optional extra deck for multi-deck sport flybridge if decks > 1.
	for d := 1; d < cfg.decks; d++ {
		flyY := archTopY + float64(d-1)*H*0.28
		rig.deck.AddBox(0, flyY+0.04, archTopZ-L*0.04, cabW*0.66, 0.08, L*0.18)
		rig.sail.AddBox(0, flyY+0.24, archTopZ-L*0.06, cabW*0.50, 0.24, L*0.10)
	}

	_ = rng
}

// mychBuildSailing builds a modern racing sloop yacht with deep fin keel,
// tall aluminum mast, boom, billowing mainsail & jib sails, and cockpit helm wheel.
func mychBuildSailing(cfg mychNormalizedOpts, rng *mychRNG, rig *mychRig) {
	L := cfg.length
	B := cfg.beam
	H := cfg.height
	hullH := H * 0.72
	segs := cfg.segments

	stations := mychMakeHullStations(L, B, hullH, segs, mychHullProfile{
		bowRake:       0.06,
		sternBeamFrac: 0.72,
		bowFlare:      1.04,
		sheerBowRise:  0.14,
		sheerAftDrop:  0.02,
		keelDrop:      0.24,
		deadrise:      0.42,
		tumblehome:    0.0,
	})
	mychLoftHull(rig.hull, rig.deck, stations, 0.0)

	// Racing waterline cove stripe.
	mychAddWaterlineStripe(rig.accent, stations, 0.28, 0.35, 0.02, 0.0)
	mychAddWaterlineStripe(rig.trim, stations, 0.88, 0.94, 0.02, 0.0)

	// Deep hydrodynamic fin keel + weighted torpedo bulb.
	keelDepth := L * 0.16
	keelChord := L * 0.14
	keelZ := L * 0.02
	keelTopY := hullH * 0.04
	keelBotY := keelTopY - keelDepth
	// Tapered fin keel foil.
	rig.hull.AddOrientedBox([3]float64{0, (keelTopY + keelBotY) * 0.5, keelZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, B*0.06, keelDepth, keelChord)
	// Weighted torpedo ballast bulb at keel bottom.
	bulbLen := keelChord * 1.45
	bulbR := B * 0.09
	rig.trim.AddCylinder([3]float64{0, keelBotY, keelZ - bulbLen*0.45}, [3]float64{0, keelBotY, keelZ + bulbLen*0.45}, bulbR*0.6, bulbR, 12, true, true)
	rig.trim.AddSphere(0, keelBotY, keelZ+bulbLen*0.45, bulbR, bulbR, bulbR*1.6, 10)

	// Spade rudder near stern.
	rudderDepth := keelDepth * 0.62
	rig.hull.AddBox(0, keelTopY-rudderDepth*0.5+hullH*0.10, -L*0.40, B*0.035, rudderDepth, L*0.055)

	// Low-profile aerodynamic coachroof with dark cabin windows.
	deckY := hullH * 0.98
	coachLen := L * 0.36
	coachW := B * 0.56
	coachH := H * 0.26
	coachZ := L * 0.02
	mychAddStreamlinedCabin(rig.hull, rig.glass, rig.deck, rig.accent, coachZ, deckY, coachW, coachH, coachLen, segs)

	// Aft cockpit benches & stainless helm wheel.
	cockpitZ := -L * 0.30
	for _, side := range []float64{-1, 1} {
		rig.deck.AddBox(side*B*0.26, deckY+0.14, cockpitZ, B*0.16, 0.22, L*0.22)
	}
	// Helm pedestal + spoked stainless steering wheel.
	helmZ := -L * 0.34
	helmY := deckY + 0.08
	rig.trim.AddCylinder([3]float64{0, helmY, helmZ}, [3]float64{0, helmY + 0.82, helmZ}, 0.08, 0.06, 10, true, true)
	wheelCenter := [3]float64{0, helmY + 0.80, helmZ - 0.14}
	wheelR := math.Min(B*0.14, 0.58)
	rig.trim.AddTorus(wheelCenter, [3]float64{0, 0, 1}, wheelR, 0.022, 20, 8)
	for sp := 0; sp < 6; sp++ {
		ang := float64(sp) * math.Pi / 3.0
		p1 := [3]float64{wheelCenter[0] + math.Cos(ang)*wheelR, wheelCenter[1] + math.Sin(ang)*wheelR, wheelCenter[2]}
		rig.trim.AddCylinder(wheelCenter, p1, 0.014, 0.012, 6, false, false)
	}

	// Perimeter stainless lifelines / railings.
	railPts := mychBuildBowRailPath(stations, 0.12, 0.96, 12)
	mychAddRailing(rig.trim, railPts, math.Min(0.68, hullH*0.36), 0.018, 0.016)

	// Tall tapered aluminum mast, boom, spreaders, stays, and billowing sails.
	mastBaseY := deckY + coachH*0.85
	mastZ := L * 0.06
	mastH := cfg.mastHeight
	if mastH > 0.2 {
		mastR := math.Max(0.06, L*0.0085)
		rig.trim.AddCylinder([3]float64{0, mastBaseY, mastZ}, [3]float64{0, mastBaseY + mastH, mastZ}, mastR, mastR*0.55, 12, true, true)
		// Masthead nav light.
		rig.accent.AddSphere(0, mastBaseY+mastH+0.08, mastZ, 0.05, 0.05, 0.05, 8)

		// Twin spreader pairs.
		for _, sf := range []float64{0.42, 0.72} {
			sy := mastBaseY + mastH*sf
			sw := B * (0.36 - sf*0.12)
			rig.trim.AddCylinder([3]float64{-sw, sy, mastZ}, [3]float64{sw, sy, mastZ}, 0.025, 0.025, 8, true, true)
		}

		// Standing rigging: forestay, backstay, and port/starboard shrouds.
		mastTop := [3]float64{0, mastBaseY + mastH*0.97, mastZ}
		bowTip := [3]float64{0, mychStationDeckY(stations, L*0.47) + 0.05, L * 0.47}
		sternTip := [3]float64{0, mychStationDeckY(stations, -L*0.47) + 0.05, -L * 0.47}
		rig.trim.AddCylinder(bowTip, mastTop, 0.014, 0.014, 6, false, false)
		rig.trim.AddCylinder(sternTip, mastTop, 0.014, 0.014, 6, false, false)
		for _, side := range []float64{-1, 1} {
			chainplate := [3]float64{side * B * 0.44, deckY + 0.04, mastZ - L*0.02}
			rig.trim.AddCylinder(chainplate, mastTop, 0.014, 0.014, 6, false, false)
		}

		// Horizontal boom.
		boomY := mastBaseY + mastH*0.08
		boomLen := L * 0.36
		rig.trim.AddCylinder([3]float64{0, boomY, mastZ}, [3]float64{0, boomY, mastZ - boomLen}, mastR*0.75, mastR*0.62, 10, true, true)

		if cfg.sails {
			// Slight deterministic wind camber angle variation from seed.
			windDir := 1.0
			if rng.NextFloat() < 0.5 {
				windDir = -1.0
			}
			belly := B * 0.22 * windDir
			mychAddSloopSails(rig.sail, rig.trim, mastZ, mastBaseY, mastH, boomLen, L*0.47-mastZ, belly, segs)
		}
	}
}

// mychBuildRunabout builds a classic 1960s glossy varnished mahogany-and-chrome
// luxury wooden Riva-style speedboat with cream leather seats and curved chrome windshield.
func mychBuildRunabout(cfg mychNormalizedOpts, rng *mychRNG, rig *mychRig) {
	L := cfg.length
	B := cfg.beam
	H := cfg.height
	hullH := H * 0.68
	segs := cfg.segments

	stations := mychMakeHullStations(L, B, hullH, segs, mychHullProfile{
		bowRake:       0.14,
		sternBeamFrac: 0.66,
		bowFlare:      1.08,
		sheerBowRise:  0.15,
		sheerAftDrop:  -0.16,
		keelDrop:      0.10,
		deadrise:      0.26,
		tumblehome:    0.08, // signature classic Riva tumblehome stern
	})
	mychLoftHull(rig.hull, rig.deck, stations, 0.0)

	// Crisp chrome waterline boot-stripe and gunwale rub-rail.
	mychAddWaterlineStripe(rig.trim, stations, 0.18, 0.24, 0.015, 0.0)
	mychAddWaterlineStripe(rig.trim, stations, 0.94, 1.00, 0.022, 0.0)

	// Gleaming chrome bow cutwater stemplate & bow pennant mast.
	bowY := mychStationDeckY(stations, L*0.48)
	rig.trim.AddCylinder([3]float64{0, hullH * 0.18, L * 0.44}, [3]float64{0, bowY + 0.05, L * 0.50}, 0.032, 0.022, 8, true, true)
	rig.trim.AddCylinder([3]float64{0, bowY + 0.02, L * 0.46}, [3]float64{0, bowY + 0.34, L * 0.48}, 0.014, 0.010, 6, true, true)
	rig.accent.AddSphere(0, bowY+0.36, L*0.48, 0.026, 0.026, 0.026, 8)

	// Chrome foredeck centerline trim strip & twin cleats / air vents.
	foreMidY := mychStationDeckY(stations, L*0.26)
	rig.trim.AddBox(0, foreMidY+0.03, L*0.26, 0.045, 0.025, L*0.34)
	for _, side := range []float64{-1, 1} {
		rig.trim.AddBox(side*B*0.28, foreMidY+0.04, L*0.32, 0.05, 0.035, 0.18)
		// Rear engine hatch chrome air intake vents.
		aftDeckY := mychStationDeckY(stations, -L*0.30)
		rig.trim.AddBox(side*B*0.22, aftDeckY+0.035, -L*0.28, B*0.14, 0.04, L*0.14)
	}

	// Recessed cockpit well with cream leather bench seats.
	deckY := hullH * 0.92
	cockpitZ := -L * 0.04
	cockpitW := B * 0.68
	// Dashboard & chrome steering wheel.
	rig.hull.AddBox(0, deckY+0.06, cockpitZ+L*0.14, cockpitW, 0.32, L*0.05)
	rig.accent.AddBox(-B*0.16, deckY+0.12, cockpitZ+L*0.11, B*0.18, 0.10, 0.03) // warm backlit classic gauges
	wheelCenter := [3]float64{-B * 0.16, deckY + 0.14, cockpitZ + L*0.09}
	rig.trim.AddTorus(wheelCenter, [3]float64{0, 0.35, -0.93}, B*0.08, 0.018, 16, 8)
	// Front & rear cream leather bench seats (`sail` material is warm cream leather for runabout).
	for _, seatZ := range []float64{cockpitZ + L*0.01, cockpitZ - L*0.13} {
		rig.sail.AddBox(0, deckY-0.06, seatZ, cockpitW*0.92, 0.24, L*0.075)
		rig.sail.AddBox(0, deckY+0.14, seatZ-L*0.038, cockpitW*0.92, 0.32, L*0.028)
		rig.trim.AddBox(0, deckY+0.31, seatZ-L*0.038, cockpitW*0.94, 0.03, L*0.032)
	}
	// Aft mahogany sun-pad cushion.
	aftPadY := mychStationDeckY(stations, -L*0.30)
	rig.sail.AddBox(0, aftPadY+0.08, -L*0.32, B*0.56, 0.12, L*0.16)

	// Curved wraparound tinted windshield with gleaming chrome frame.
	wsSegs := 10
	wsBaseY := deckY + 0.16
	wsH := H * 0.26
	wsZ := cockpitZ + L*0.16
	wsHalfW := cockpitW * 0.50
	for i := 0; i < wsSegs; i++ {
		t0 := -1.0 + 2.0*float64(i)/float64(wsSegs)
		t1 := -1.0 + 2.0*float64(i+1)/float64(wsSegs)
		x0, x1 := t0*wsHalfW, t1*wsHalfW
		z0 := wsZ + (1.0-t0*t0)*L*0.055
		z1 := wsZ + (1.0-t1*t1)*L*0.055
		rake := L * 0.045
		p0 := [3]float64{x0, wsBaseY, z0}
		p1 := [3]float64{x1, wsBaseY, z1}
		p2 := [3]float64{x1, wsBaseY + wsH, z1 - rake}
		p3 := [3]float64{x0, wsBaseY + wsH, z0 - rake}
		// Double-sided glass panel.
		rig.glass.AddFlatQuad(p0, p1, p2, p3, 1.0)
		rig.glass.AddFlatQuad(p1, p0, p3, p2, 1.0)
		// Top & bottom chrome frame tubes.
		rig.trim.AddCylinder(p0, p1, 0.018, 0.018, 6, true, true)
		rig.trim.AddCylinder(p3, p2, 0.020, 0.020, 6, true, true)
	}
	// Chrome windshield side stanchions and center strut.
	for _, xPos := range []float64{-wsHalfW, 0, wsHalfW} {
		t := xPos / wsHalfW
		zb := wsZ + (1.0-t*t)*L*0.055
		rig.trim.AddCylinder([3]float64{xPos, wsBaseY, zb}, [3]float64{xPos, wsBaseY + wsH, zb - L*0.045}, 0.018, 0.018, 6, true, true)
	}

	// Twin stern chrome exhaust pipes.
	for _, side := range []float64{-1, 1} {
		rig.trim.AddCylinder([3]float64{side * B * 0.16, hullH * 0.28, -L * 0.46}, [3]float64{side * B * 0.16, hullH * 0.28, -L * 0.51}, 0.045, 0.045, 8, true, true)
	}

	_ = rng
}

// mychBuildCatamaran builds a wide twin-hull luxury catamaran with bridging saloon deck,
// flybridge lounge, bow trampoline net, and optional mast + sails.
func mychBuildCatamaran(cfg mychNormalizedOpts, rng *mychRNG, rig *mychRig) {
	L := cfg.length
	B := cfg.beam
	H := cfg.height
	hullH := H * 0.40
	segs := cfg.segments

	singleBeam := B * 0.24
	hullOffsetX := B*0.5 - singleBeam*0.5

	// Twin wave-piercing hulls (port and starboard).
	stations := mychMakeHullStations(L, singleBeam, hullH, segs, mychHullProfile{
		bowRake:       0.04,
		sternBeamFrac: 0.80,
		bowFlare:      1.02,
		sheerBowRise:  0.10,
		sheerAftDrop:  -0.05,
		keelDrop:      0.16,
		deadrise:      0.40,
		tumblehome:    0.0,
	})
	for _, side := range []float64{-1, 1} {
		ox := side * hullOffsetX
		mychLoftHull(rig.hull, rig.deck, stations, ox)
		mychAddWaterlineStripe(rig.trim, stations, 0.22, 0.30, 0.02, ox)
		mychAddWaterlineStripe(rig.accent, stations[:len(stations)/3+1], 0.08, 0.14, 0.018, ox)
		// Stern swim steps on each hull.
		rig.deck.AddBox(ox, hullH*0.34, -L*0.5-L*0.03, singleBeam*0.76, 0.08, L*0.07)
	}

	// Elevated bridging deck spanning between the twin hulls.
	bridgeY := hullH * 0.92
	bridgeLen := L * 0.62
	bridgeZ := -L * 0.08
	bridgeW := B * 0.88
	rig.hull.AddBox(0, bridgeY-0.14, bridgeZ, bridgeW, 0.36, bridgeLen)
	rig.deck.AddBox(0, bridgeY+0.06, bridgeZ, bridgeW*0.96, 0.08, bridgeLen*0.96)

	// Bow crossbeam & trampoline net between the forward bows.
	trampZ0 := bridgeZ + bridgeLen*0.5
	trampZ1 := L * 0.40
	trampW := hullOffsetX*2.0 - singleBeam*0.72
	trampY := bridgeY + 0.02
	// Forward aluminum crossbeam + martingale bowsprit.
	rig.trim.AddCylinder([3]float64{-hullOffsetX, trampY, trampZ1}, [3]float64{hullOffsetX, trampY, trampZ1}, 0.09, 0.09, 10, true, true)
	rig.trim.AddCylinder([3]float64{0, trampY, trampZ0}, [3]float64{0, trampY + 0.05, L * 0.48}, 0.07, 0.05, 8, true, true)
	// Woven trampoline mesh strips.
	netBars := 7
	for i := 0; i < netBars; i++ {
		t := float64(i+1) / float64(netBars+1)
		z := trampZ0 + t*(trampZ1-trampZ0)
		rig.sail.AddBox(0, trampY, z, trampW, 0.025, (trampZ1-trampZ0)*0.05)
		x := -trampW*0.5 + t*trampW
		rig.sail.AddBox(x, trampY, (trampZ0+trampZ1)*0.5, trampW*0.035, 0.025, trampZ1-trampZ0)
	}

	// Panoramic saloon deckhouse on the bridging deck.
	saloonH := (H - hullH) / math.Max(1.0, float64(cfg.decks)*0.75)
	if saloonH < H*0.30 {
		saloonH = H * 0.30
	}
	saloonLen := bridgeLen * 0.64
	saloonW := bridgeW * 0.78
	saloonZ := bridgeZ + bridgeLen*0.06
	mychAddStreamlinedCabin(rig.hull, rig.glass, rig.deck, rig.accent, saloonZ, bridgeY+0.10, saloonW, saloonH, saloonLen, segs)

	// Aft cockpit dining lounge on the bridging deck.
	aftZ := bridgeZ - bridgeLen*0.38
	rig.sail.AddBox(0, bridgeY+0.26, aftZ, saloonW*0.62, 0.26, bridgeLen*0.14)
	rig.deck.AddBox(0, bridgeY+0.44, aftZ+bridgeLen*0.10, saloonW*0.36, 0.06, bridgeLen*0.09)

	// Flybridge lounge when decks >= 2.
	topY := bridgeY + 0.10 + saloonH
	for d := 1; d < cfg.decks; d++ {
		fy := topY + float64(d-1)*saloonH*0.65
		fw := saloonW * (0.82 - float64(d-1)*0.12)
		fl := saloonLen * (0.72 - float64(d-1)*0.12)
		rig.deck.AddBox(0, fy+0.05, saloonZ-saloonLen*0.06, fw, 0.08, fl)
		rig.sail.AddBox(0, fy+0.24, saloonZ-saloonLen*0.12, fw*0.68, 0.24, fl*0.42)
		// Flybridge safety railings.
		fPts := [][3]float64{
			{-fw * 0.48, fy + 0.08, saloonZ + fl*0.38},
			{-fw * 0.48, fy + 0.08, saloonZ - fl*0.50},
			{fw * 0.48, fy + 0.08, saloonZ - fl*0.50},
			{fw * 0.48, fy + 0.08, saloonZ + fl*0.38},
		}
		mychAddRailing(rig.trim, fPts, 0.72, 0.024, 0.020)
		topY = fy + 0.10
	}

	// Stainless bow railings along both hulls.
	for _, side := range []float64{-1, 1} {
		ox := side * hullOffsetX
		pts := [][3]float64{
			{ox + side*singleBeam*0.42, bridgeY + 0.08, bridgeZ + bridgeLen*0.42},
			{ox + side*singleBeam*0.24, mychStationDeckY(stations, L*0.46) + 0.04, L * 0.46},
			{ox - side*singleBeam*0.24, mychStationDeckY(stations, L*0.46) + 0.04, L * 0.46},
		}
		mychAddRailing(rig.trim, pts, 0.65, 0.022, 0.018)
	}

	// Tall mast & billowing sails (or radar arch if power catamaran).
	mastZ := saloonZ + saloonLen*0.32
	if cfg.mastHeight > 0.2 {
		if cfg.sails {
			mastR := math.Max(0.07, L*0.008)
			rig.trim.AddCylinder([3]float64{0, topY, mastZ}, [3]float64{0, topY + cfg.mastHeight, mastZ}, mastR, mastR*0.55, 12, true, true)
			rig.accent.AddSphere(0, topY+cfg.mastHeight+0.08, mastZ, 0.05, 0.05, 0.05, 8)
			// Standing stays to bows and hulls.
			mastTop := [3]float64{0, topY + cfg.mastHeight*0.97, mastZ}
			rig.trim.AddCylinder([3]float64{0, trampY + 0.05, L * 0.47}, mastTop, 0.016, 0.016, 6, false, false)
			for _, side := range []float64{-1, 1} {
				rig.trim.AddCylinder([3]float64{side * hullOffsetX, bridgeY + 0.08, mastZ - L*0.08}, mastTop, 0.016, 0.016, 6, false, false)
			}
			boomY := topY + cfg.mastHeight*0.07
			boomLen := L * 0.36
			rig.trim.AddCylinder([3]float64{0, boomY, mastZ}, [3]float64{0, boomY, mastZ - boomLen}, mastR*0.75, mastR*0.60, 10, true, true)
			windDir := 1.0
			if rng.NextFloat() < 0.5 {
				windDir = -1.0
			}
			mychAddSloopSails(rig.sail, rig.trim, mastZ, topY, cfg.mastHeight, boomLen, L*0.47-mastZ, B*0.14*windDir, segs)
		} else {
			mychBuildRadarMast(rig, saloonZ, topY, saloonW*0.55, math.Min(cfg.mastHeight, H*0.65), segs, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Shared Naval Architecture Helpers
// ---------------------------------------------------------------------------

type mychHullProfile struct {
	bowRake       float64
	sternBeamFrac float64
	bowFlare      float64
	sheerBowRise  float64
	sheerAftDrop  float64
	keelDrop      float64
	deadrise      float64
	tumblehome    float64
}

type mychHullStation struct {
	z        float64
	halfBeam float64
	keelY    float64
	chineY   float64
	chineW   float64
	deckY    float64
	flareW   float64
}

func mychMakeHullStations(length, beam, hullH float64, segs int, p mychHullProfile) []mychHullStation {
	n := segs
	if n < 12 {
		n = 12
	}
	stations := make([]mychHullStation, n+1)
	halfB := beam * 0.5

	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n) // 0 = stern (-L/2), 1 = bow (+L/2)
		z := -length*0.5 + t*length

		// Smooth naval beam envelope: widest around t=0.45, tapering cleanly to a sharp bow at t=1.
		var wFrac float64
		if t < 0.45 {
			u := t / 0.45
			wFrac = p.sternBeamFrac + (1.0-p.sternBeamFrac)*math.Sin(u*math.Pi*0.5)
		} else {
			u := (t - 0.45) / 0.55
			wFrac = math.Pow(math.Max(0, 1.0-math.Pow(u, 1.75)), 0.72)
		}
		if i == n {
			wFrac = 0.008 // crisp stem edge
		}

		// Sheer line rises toward the bow and sweeps gently aft.
		sheer := 1.0 + p.sheerAftDrop*(1.0-t)*(1.0-t) + p.sheerBowRise*t*t*t
		deckY := hullH * sheer

		// Keel rises slightly at stern and sweeps upward at bow forefoot.
		keelRise := 0.0
		if t > 0.78 {
			u := (t - 0.78) / 0.22
			keelRise = hullH * 0.58 * u * u
		} else if t < 0.15 {
			u := (0.15 - t) / 0.15
			keelRise = hullH * 0.12 * u * u
		}
		keelY := -hullH*p.keelDrop + keelRise

		chineY := keelY + (deckY-keelY)*(p.deadrise+0.12*t)
		flareFactor := 1.0 + (p.bowFlare-1.0)*t*t - p.tumblehome*(1.0-t)*(1.0-t)
		if flareFactor < 0.85 {
			flareFactor = 0.85
		}
		chineW := halfB * wFrac * 0.86
		flareW := halfB * wFrac * flareFactor

		stations[i] = mychHullStation{
			z:        z,
			halfBeam: halfB * wFrac,
			keelY:    keelY,
			chineY:   chineY,
			chineW:   chineW,
			deckY:    deckY,
			flareW:   flareW,
		}
	}
	return stations
}

func mychStationDeckY(stations []mychHullStation, z float64) float64 {
	if len(stations) == 0 {
		return 0
	}
	if z <= stations[0].z {
		return stations[0].deckY
	}
	if z >= stations[len(stations)-1].z {
		return stations[len(stations)-1].deckY
	}
	for i := 0; i < len(stations)-1; i++ {
		if z >= stations[i].z && z <= stations[i+1].z {
			t := (z - stations[i].z) / math.Max(1e-9, stations[i+1].z-stations[i].z)
			return stations[i].deckY*(1-t) + stations[i+1].deckY*t
		}
	}
	return stations[len(stations)-1].deckY
}

// mychStationProfilePoints returns 7 cross-section points from port gunwale -> keel -> starboard gunwale.
func mychStationProfilePoints(s mychHullStation, offsetX float64) [7][3]float64 {
	midY := (s.chineY + s.deckY) * 0.5
	midW := (s.chineW + s.flareW) * 0.52
	return [7][3]float64{
		{offsetX - s.flareW, s.deckY, s.z},
		{offsetX - midW, midY, s.z},
		{offsetX - s.chineW, s.chineY, s.z},
		{offsetX, s.keelY, s.z},
		{offsetX + s.chineW, s.chineY, s.z},
		{offsetX + midW, midY, s.z},
		{offsetX + s.flareW, s.deckY, s.z},
	}
}

// mychLoftHull generates a water-tight sculpted hull surface, transom cap, bow cap, and teak deck cap.
func mychLoftHull(hull, deck *mychSubmesh, stations []mychHullStation, offsetX float64) {
	n := len(stations)
	if n < 2 {
		return
	}

	// Loft outer hull skin with outward normals.
	for i := 0; i < n-1; i++ {
		pA := mychStationProfilePoints(stations[i], offsetX)
		pB := mychStationProfilePoints(stations[i+1], offsetX)
		for j := 0; j < 6; j++ {
			// Winding chosen so cross product points outward from hull interior.
			hull.AddFlatQuad(pA[j], pA[j+1], pB[j+1], pB[j], 0.25)
		}
		// Top deck planking spanning between port and starboard gunwales.
		deck.AddFlatQuad(pA[0], pB[0], pB[6], pA[6], 0.35)
	}

	// Close transom stern cap (at stations[0], outward normal = -Z).
	s0 := mychStationProfilePoints(stations[0], offsetX)
	centerStern := [3]float64{offsetX, (stations[0].deckY + stations[0].keelY) * 0.5, stations[0].z}
	for j := 0; j < 6; j++ {
		hull.AddFlatTri(centerStern, s0[j+1], s0[j], 0.25)
	}
	hull.AddFlatTri(centerStern, s0[0], s0[6], 0.25)

	// Close bow stem cap (at stations[n-1], outward normal = +Z).
	sn := mychStationProfilePoints(stations[n-1], offsetX)
	centerBow := [3]float64{offsetX, (stations[n-1].deckY + stations[n-1].keelY) * 0.5, stations[n-1].z}
	for j := 0; j < 6; j++ {
		hull.AddFlatTri(centerBow, sn[j], sn[j+1], 0.25)
	}
	hull.AddFlatTri(centerBow, sn[6], sn[0], 0.25)
}

// mychAddWaterlineStripe adds a raised trim or accent band along both flanks of the hull.
func mychAddWaterlineStripe(dst *mychSubmesh, stations []mychHullStation, yFrac0, yFrac1, offset, offsetX float64) {
	if len(stations) < 2 {
		return
	}
	sample := func(s mychHullStation, yf, side float64) [3]float64 {
		y := s.keelY + (s.deckY-s.keelY)*yf
		w := s.chineW + (s.flareW-s.chineW)*math.Max(0, (yf-0.35)/0.65)
		if yf < 0.35 {
			w = s.chineW * (yf / 0.35)
		}
		return [3]float64{offsetX + side*(w+offset), y, s.z}
	}
	for i := 0; i < len(stations)-1; i++ {
		// Starboard (+X)
		a0 := sample(stations[i], yFrac0, 1)
		a1 := sample(stations[i], yFrac1, 1)
		b0 := sample(stations[i+1], yFrac0, 1)
		b1 := sample(stations[i+1], yFrac1, 1)
		dst.AddFlatQuad(a0, a1, b1, b0, 0.5)
		// Port (-X)
		pa0 := sample(stations[i], yFrac0, -1)
		pa1 := sample(stations[i], yFrac1, -1)
		pb0 := sample(stations[i+1], yFrac0, -1)
		pb1 := sample(stations[i+1], yFrac1, -1)
		dst.AddFlatQuad(pa1, pa0, pb0, pb1, 0.5)
	}
}

// mychAddStreamlinedCabin adds a yacht superstructure deck with swept forward brow,
// wraparound dark glass windows, roof overhang, and warm under-overhang accent strips.
func mychAddStreamlinedCabin(hull, glass, deck, accent *mychSubmesh, centerZ, baseY, width, height, length float64, segs int) {
	_ = segs
	halfW := width * 0.5
	halfL := length * 0.5
	rake := length * 0.12

	// Lower hull-colored coaming base.
	baseH := height * 0.24
	hull.AddBox(0, baseY+baseH*0.5, centerZ, width, baseH, length)

	// Wraparound dark glass cabin band (slightly inset so roof overhangs cleanly).
	glassH := height * 0.52
	glassY := baseY + baseH + glassH*0.5
	glassW := width * 0.94
	glassL := length * 0.92
	glass.AddBox(0, glassY, centerZ-rake*0.25, glassW, glassH, glassL)

	// Raked forward glass windshield face.
	fwdBaseZ := centerZ + halfL - rake*0.2
	fwdTopZ := fwdBaseZ - rake
	p0 := [3]float64{-glassW * 0.46, baseY + baseH, fwdBaseZ}
	p1 := [3]float64{glassW * 0.46, baseY + baseH, fwdBaseZ}
	p2 := [3]float64{glassW * 0.42, baseY + baseH + glassH, fwdTopZ}
	p3 := [3]float64{-glassW * 0.42, baseY + baseH + glassH, fwdTopZ}
	glass.AddFlatQuad(p0, p1, p2, p3, 0.5)

	// White roof cap / visor overhanging the glass band.
	roofH := height * 0.24
	roofY := baseY + baseH + glassH + roofH*0.5
	roofLen := length * 1.04
	roofW := width * 1.02
	hull.AddBox(0, roofY, centerZ-rake*0.30, roofW, roofH, roofLen)
	deck.AddBox(0, baseY+height+0.02, centerZ-rake*0.30, roofW*0.92, 0.04, roofLen*0.92)

	// Warm under-overhang deck accent light strips along port and starboard eaves.
	for _, side := range []float64{-1, 1} {
		accent.AddBox(side*halfW*0.98, baseY+baseH+glassH-0.02, centerZ-rake*0.30, 0.05, 0.04, length*0.86)
	}
}

// mychBuildRadarMast adds a swept-back superyacht radar arch mast with satcom domes and nav light.
func mychBuildRadarMast(rig *mychRig, centerZ, baseY, width, mastH float64, segs int, rng *mychRNG) {
	_ = rng
	wingY := baseY + mastH*0.46
	topY := baseY + mastH
	archRake := mastH * 0.22

	// Swept-back central mast fin + side arch struts.
	for _, side := range []float64{-1, 1} {
		p0 := [3]float64{side * width * 0.44, baseY, centerZ + archRake*0.3}
		p1 := [3]float64{side * width * 0.28, wingY, centerZ - archRake*0.4}
		rig.hull.AddCylinder(p0, p1, width*0.05, width*0.038, 10, true, true)
	}
	// Transverse radar wing.
	rig.hull.AddBox(0, wingY, centerZ-archRake*0.4, width*0.96, mastH*0.07, mastH*0.18)

	// Twin satcom radar domes on wing.
	domeR := math.Min(width*0.15, mastH*0.14)
	for _, side := range []float64{-1, 1} {
		rig.hull.AddSphere(side*width*0.30, wingY+domeR*0.85, centerZ-archRake*0.4, domeR, domeR*0.92, domeR, segs/2)
	}

	// Upper mast spire, spinning radar scanner bar, and masthead accent beacon.
	rig.trim.AddCylinder([3]float64{0, wingY, centerZ - archRake*0.4}, [3]float64{0, topY, centerZ - archRake*0.85}, width*0.032, width*0.016, 10, true, true)
	rig.trim.AddBox(0, wingY+mastH*0.30, centerZ-archRake*0.65, width*0.46, mastH*0.035, mastH*0.04)
	rig.accent.AddSphere(0, topY+0.06, centerZ-archRake*0.85, 0.08, 0.08, 0.08, 8)
}

// mychAddSloopSails generates billowing curved mainsail and jib sails with smooth wind camber.
func mychAddSloopSails(sail, trim *mychSubmesh, mastZ, mastBaseY, mastH, boomLen, foreDist, belly float64, segs int) {
	_ = trim
	su := segs / 2
	if su < 6 {
		su = 6
	}
	sv := segs / 2
	if sv < 6 {
		sv = 6
	}

	// Mainsail: tack at boom gooseneck, clew at boom end, head near masthead.
	mainTack := [3]float64{0, mastBaseY + mastH*0.09, mastZ - 0.08}
	mainClew := [3]float64{0, mastBaseY + mastH*0.09, mastZ - boomLen*0.96}
	mainHead := [3]float64{0, mastBaseY + mastH*0.94, mastZ - 0.08}
	mychAddBillowingTriSail(sail, mainTack, mainClew, mainHead, belly, su, sv)

	// Headsail / jib: tack at bow forestay, clew swept aft past mast, head near masthead.
	jibTack := [3]float64{0, mastBaseY + mastH*0.04, mastZ + foreDist*0.96}
	jibClew := [3]float64{belly * 0.45, mastBaseY + mastH*0.14, mastZ - boomLen*0.18}
	jibHead := [3]float64{0, mastBaseY + mastH*0.93, mastZ + 0.08}
	mychAddBillowingTriSail(sail, jibTack, jibClew, jibHead, belly*0.82, su, sv)
}

// mychAddBillowingTriSail creates a double-sided curved triangular sail mesh with realistic wind belly.
func mychAddBillowingTriSail(dst *mychSubmesh, tack, clew, head [3]float64, belly float64, su, sv int) {
	// Parameterize triangle: u in [0,1] from luff (tack->head) toward clew, v in [0,1] from foot to head.
	eval := func(u, v float64) [3]float64 {
		// Map (u, v) onto triangle with degenerate apex at v=1.
		w := (1.0 - v) * u
		luff := [3]float64{
			tack[0]*(1-v) + head[0]*v,
			tack[1]*(1-v) + head[1]*v,
			tack[2]*(1-v) + head[2]*v,
		}
		px := luff[0]*(1-w) + clew[0]*w
		py := luff[1]*(1-w) + clew[1]*w
		pz := luff[2]*(1-w) + clew[2]*w
		camber := math.Sin(u*math.Pi) * math.Sin(v*math.Pi) * (1.0 - 0.25*v) * belly
		px += camber
		return [3]float64{px, py, pz}
	}

	for j := 0; j < sv; j++ {
		v0 := float64(j) / float64(sv)
		v1 := float64(j+1) / float64(sv)
		for i := 0; i < su; i++ {
			u0 := float64(i) / float64(su)
			u1 := float64(i+1) / float64(su)
			p00 := eval(u0, v0)
			p10 := eval(u1, v0)
			p11 := eval(u1, v1)
			p01 := eval(u0, v1)
			if j == sv-1 {
				// Top row converges at head.
				dst.AddFlatTri(p00, p10, p01, 0.5)
				dst.AddFlatTri(p10, p00, p01, 0.5)
			} else {
				dst.AddFlatQuad(p00, p10, p11, p01, 0.5)
				dst.AddFlatQuad(p10, p00, p01, p11, 0.5)
			}
		}
	}
}

// mychBuildBowRailPath builds a continuous U-shaped path tracing the port -> bow -> starboard gunwale.
func mychBuildBowRailPath(stations []mychHullStation, startFrac, endFrac float64, samples int) [][3]float64 {
	if len(stations) < 2 || samples < 2 {
		return nil
	}
	n := len(stations) - 1
	i0 := int(math.Round(startFrac * float64(n)))
	i1 := int(math.Round(endFrac * float64(n)))
	if i0 < 0 {
		i0 = 0
	}
	if i1 > n {
		i1 = n
	}
	if i1 <= i0 {
		return nil
	}

	pts := make([][3]float64, 0, samples*2+1)
	// Port side forward toward bow.
	for k := 0; k <= samples; k++ {
		idx := i0 + (i1-i0)*k/samples
		s := stations[idx]
		pts = append(pts, [3]float64{-s.flareW * 0.94, s.deckY + 0.03, s.z})
	}
	// Starboard side aft from bow.
	for k := samples - 1; k >= 0; k-- {
		idx := i0 + (i1-i0)*k/samples
		s := stations[idx]
		pts = append(pts, [3]float64{s.flareW * 0.94, s.deckY + 0.03, s.z})
	}
	return pts
}

// mychAddRailing places vertical chrome stanchions plus top and mid handrails along pts.
func mychAddRailing(dst *mychSubmesh, pts [][3]float64, height, railR, postR float64) {
	if len(pts) < 2 {
		return
	}
	for i, p := range pts {
		top := [3]float64{p[0], p[1] + height, p[2]}
		dst.AddCylinder(p, top, postR, postR, 6, true, true)
		if i+1 < len(pts) {
			next := pts[i+1]
			topNext := [3]float64{next[0], next[1] + height, next[2]}
			mid := [3]float64{p[0], p[1] + height*0.52, p[2]}
			midNext := [3]float64{next[0], next[1] + height*0.52, next[2]}
			dst.AddCylinder(top, topNext, railR, railR, 6, true, true)
			dst.AddCylinder(mid, midNext, railR*0.72, railR*0.72, 6, true, true)
		}
	}
}

// ---------------------------------------------------------------------------
// Low-Level Geometry Primitives
// ---------------------------------------------------------------------------

type mychSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mychSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mychNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mychSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mychSubmesh) AddFlatTri(p0, p1, p2 [3]float64, uvScale float64) {
	e1 := mychSub3(p1, p0)
	e2 := mychSub3(p2, p0)
	n := mychCross3(e1, e2)
	if mychLen3(n) < 1e-10 {
		return
	}
	nx, ny, nz := mychNormalize3(n[0], n[1], n[2])
	i0 := m.AddVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.AddVertex(p1[0], p1[1], p1[2], nx, ny, nz, mychLen3(e1)*uvScale, 0)
	i2 := m.AddVertex(p2[0], p2[1], p2[2], nx, ny, nz, mychLen3(e2)*uvScale*0.5, mychLen3(e2)*uvScale)
	m.AddTri(i0, i1, i2)
}

func (m *mychSubmesh) AddFlatQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	e1 := mychSub3(p1, p0)
	e2 := mychSub3(p3, p0)
	n := mychCross3(e1, e2)
	if mychLen3(n) < 1e-10 {
		e2 = mychSub3(p2, p0)
		n = mychCross3(e1, e2)
		if mychLen3(n) < 1e-10 {
			return
		}
	}
	nx, ny, nz := mychNormalize3(n[0], n[1], n[2])
	uLen := mychLen3(e1) * uvScale
	vLen := mychLen3(mychSub3(p3, p0)) * uvScale
	i0 := m.AddVertex(p0[0], p0[1], p0[2], nx, ny, nz, 0, 0)
	i1 := m.AddVertex(p1[0], p1[1], p1[2], nx, ny, nz, uLen, 0)
	i2 := m.AddVertex(p2[0], p2[1], p2[2], nx, ny, nz, uLen, vLen)
	i3 := m.AddVertex(p3[0], p3[1], p3[2], nx, ny, nz, 0, vLen)
	m.AddTri(i0, i1, i2)
	m.AddTri(i0, i2, i3)
}

func (m *mychSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	m.AddOrientedBox([3]float64{cx, cy, cz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, sx, sy, sz)
}

func (m *mychSubmesh) AddOrientedBox(center, right, up, fwd [3]float64, sx, sy, sz float64) {
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	rx, ry, rz := mychNormalize3(right[0], right[1], right[2])
	ux, uy, uz := mychNormalize3(up[0], up[1], up[2])
	fx, fy, fz := mychNormalize3(fwd[0], fwd[1], fwd[2])
	r := [3]float64{rx * sx * 0.5, ry * sx * 0.5, rz * sx * 0.5}
	u := [3]float64{ux * sy * 0.5, uy * sy * 0.5, uz * sy * 0.5}
	f := [3]float64{fx * sz * 0.5, fy * sz * 0.5, fz * sz * 0.5}

	pt := func(sr, su, sf float64) [3]float64 {
		return [3]float64{
			center[0] + sr*r[0] + su*u[0] + sf*f[0],
			center[1] + sr*r[1] + su*u[1] + sf*f[1],
			center[2] + sr*r[2] + su*u[2] + sf*f[2],
		}
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	// +Z front
	m.AddFlatQuad(p001, p101, p111, p011, 0.5)
	// -Z back
	m.AddFlatQuad(p100, p000, p010, p110, 0.5)
	// +X right
	m.AddFlatQuad(p101, p100, p110, p111, 0.5)
	// -X left
	m.AddFlatQuad(p000, p001, p011, p010, 0.5)
	// +Y top
	m.AddFlatQuad(p011, p111, p110, p010, 0.5)
	// -Y bottom
	m.AddFlatQuad(p000, p100, p101, p001, 0.5)
}

func (m *mychSubmesh) AddCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mychSub3(p1, p0)
	length := mychLen3(axis)
	if length < 1e-9 || segs < 3 {
		return
	}
	ax, ay, az := axis[0]/length, axis[1]/length, axis[2]/length
	u, v := mychBasisFromAxis([3]float64{ax, ay, az})

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := u[0]*ca + v[0]*sa
		ny := u[1]*ca + v[1]*sa
		nz := u[2]*ca + v[2]*sa
		tu := float64(i) / float64(segs)
		ring0[i] = m.AddVertex(p0[0]+nx*r0, p0[1]+ny*r0, p0[2]+nz*r0, nx, ny, nz, tu, 0)
		ring1[i] = m.AddVertex(p1[0]+nx*r1, p1[1]+ny*r1, p1[2]+nz*r1, nx, ny, nz, tu, length)
	}
	for i := 0; i < segs; i++ {
		m.AddTri(ring0[i], ring0[i+1], ring1[i+1])
		m.AddTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-9 {
		cIdx := m.AddVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			dx := (u[0]*ca + v[0]*sa) * r0
			dy := (u[1]*ca + v[1]*sa) * r0
			dz := (u[2]*ca + v[2]*sa) * r0
			capRing[i] = m.AddVertex(p0[0]+dx, p0[1]+dy, p0[2]+dz, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		cIdx := m.AddVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			dx := (u[0]*ca + v[0]*sa) * r1
			dy := (u[1]*ca + v[1]*sa) * r1
			dz := (u[2]*ca + v[2]*sa) * r1
			capRing[i] = m.AddVertex(p1[0]+dx, p1[1]+dy, p1[2]+dz, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.AddTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func (m *mychSubmesh) AddTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax, ay, az := mychNormalize3(axis[0], axis[1], axis[2])
	u, v := mychBasisFromAxis([3]float64{ax, ay, az})

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := [3]float64{u[0]*ct + v[0]*st, u[1]*ct + v[1]*st, u[2]*ct + v[2]*st}
		ringC := [3]float64{center[0] + rad[0]*majorR, center[1] + rad[1]*majorR, center[2] + rad[2]*majorR}
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			phi := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := rad[0]*cp + ax*sp
			ny := rad[1]*cp + ay*sp
			nz := rad[2]*cp + az*sp
			grid[i][j] = m.AddVertex(
				ringC[0]+nx*minorR,
				ringC[1]+ny*minorR,
				ringC[2]+nz*minorR,
				nx, ny, nz,
				float64(i)/float64(majorSegs),
				float64(j)/float64(minorSegs),
			)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.AddTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			m.AddTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (m *mychSubmesh) AddSphere(cx, cy, cz, rx, ry, rz float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	rings := segs / 2
	if rings < 4 {
		rings = 4
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[r] = make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			grid[r][s] = m.AddVertex(cx+nx*rx, cy+ny*ry, cz+nz*rz, nx/math.Max(rx, 1e-6), ny/math.Max(ry, 1e-6), nz/math.Max(rz, 1e-6), u, v)
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			m.AddTri(grid[r][s], grid[r+1][s+1], grid[r+1][s])
			m.AddTri(grid[r][s], grid[r][s+1], grid[r+1][s+1])
		}
	}
}

// ---------------------------------------------------------------------------
// Math, Color, RNG, and Atomic IO Utilities
// ---------------------------------------------------------------------------

func mychBasisFromAxis(a [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(a[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mychCross3(ref, a)
	ux, uy, uz := mychNormalize3(u[0], u[1], u[2])
	u = [3]float64{ux, uy, uz}
	v := mychCross3(a, u)
	vx, vy, vz := mychNormalize3(v[0], v[1], v[2])
	return u, [3]float64{vx, vy, vz}
}

func mychSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mychCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mychLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mychNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mychIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mychCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mychParseHexRGBLinear(s string) ([3]float64, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := mychSRGBToLinear(float64((v>>16)&0xff) / 255.0)
	g := mychSRGBToLinear(float64((v>>8)&0xff) / 255.0)
	b := mychSRGBToLinear(float64(v&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func mychSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

type mychRNG struct {
	state uint64
}

func mychNewRNG(seed int64) *mychRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mychRNG{state: s}
}

func (r *mychRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mychRNG) NextFloat() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func mychWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshyacht-*.tmp")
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
