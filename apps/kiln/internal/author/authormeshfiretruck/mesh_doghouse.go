package authormeshfiretruck

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mdghDefaultStyle = "classic"
	mdghDefaultSeed  = int64(1)

	mdghMinDim = 0.30
	mdghMaxDim = 6.00
)

// MeshDoghouseOptions configures BuildMeshDoghouse and WriteMeshDoghouseGLB for
// procedural backyard wooden doghouses, cozy cottage kennels, chicken coops,
// rabbit hutches, and modern pet pavilions.
type MeshDoghouseOptions struct {
	// Style selects the pet-shelter archetype:
	// classic, cottage, coop, hutch, or modern (default "classic").
	Style string
	// Width is the structure width along X in meters (0 uses style default; otherwise [0.3, 6.0]).
	Width float64
	// Depth is the structure depth along Z in meters (0 uses style default; otherwise [0.3, 6.0]).
	Depth float64
	// Height is the overall structure height along Y in meters (0 uses style default; otherwise [0.3, 6.0]).
	Height float64
	// Bowl controls whether a small pet food/water bowl is placed near the front entrance (default true).
	Bowl bool
	// WallColor overrides the main wall base color in #RRGGBB hex (empty uses style default).
	WallColor string
	// RoofColor overrides the roof base color in #RRGGBB hex (empty uses style default).
	RoofColor string
	// TrimColor overrides the trim/post/frame base color in #RRGGBB hex (empty uses style default).
	TrimColor string
	// Seed controls deterministic subtle plank jitter and variation (default 1).
	Seed int64
}

// DefaultMeshDoghouseOptions returns the default options for BuildMeshDoghouse
// and WriteMeshDoghouseGLB.
func DefaultMeshDoghouseOptions() MeshDoghouseOptions {
	return MeshDoghouseOptions{
		Style: mdghDefaultStyle,
		Bowl:  true,
		Seed:  mdghDefaultSeed,
	}
}

// MeshDoghouseStyleDefaults returns the default (width, depth, height) in meters
// for a given doghouse style.
func MeshDoghouseStyleDefaults(style string) (width, depth, height float64) {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "cottage":
		return 1.15, 1.30, 1.25
	case "coop":
		return 1.45, 1.10, 1.65
	case "hutch":
		return 1.50, 0.75, 1.25
	case "modern":
		return 1.20, 1.15, 1.00
	default: // classic
		return 0.95, 1.15, 1.05
	}
}

// MeshDoghouseReport summarizes a BuildMeshDoghouse or WriteMeshDoghouseGLB run.
type MeshDoghouseReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Bowl      bool       `json:"bowl"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdghNormalizedOpts struct {
	style     string
	width     float64
	depth     float64
	height    float64
	bowl      bool
	wallColor [3]float64
	roofColor [3]float64
	trimColor [3]float64
	seed      int64
}

func mdghStyleDefaultColors(style string) (wallHex, roofHex, trimHex string) {
	switch style {
	case "cottage":
		return "#e6dcc8", "#6d3b2c", "#4d3624"
	case "coop":
		return "#a83c32", "#474b4e", "#efeae0"
	case "hutch":
		return "#b88a58", "#4d5947", "#6f4f32"
	case "modern":
		return "#3b4046", "#26292e", "#b87643"
	default: // classic
		return "#c96a42", "#4c3b34", "#f0e8d8"
	}
}

func mdghNormalizeOptions(opts MeshDoghouseOptions) (mdghNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdghDefaultStyle
	}
	switch style {
	case "classic", "cottage", "coop", "hutch", "modern":
	default:
		return mdghNormalizedOpts{}, fmt.Errorf("gen mesh doghouse: style must be classic, cottage, coop, hutch, or modern, got %q", opts.Style)
	}

	defW, defD, defH := MeshDoghouseStyleDefaults(style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}

	if !mdghIsFinite(w) || w < mdghMinDim || w > mdghMaxDim {
		return mdghNormalizedOpts{}, fmt.Errorf("gen mesh doghouse: width must be 0 or in [%v, %v], got %v", mdghMinDim, mdghMaxDim, opts.Width)
	}
	if !mdghIsFinite(d) || d < mdghMinDim || d > mdghMaxDim {
		return mdghNormalizedOpts{}, fmt.Errorf("gen mesh doghouse: depth must be 0 or in [%v, %v], got %v", mdghMinDim, mdghMaxDim, opts.Depth)
	}
	if !mdghIsFinite(h) || h < mdghMinDim || h > mdghMaxDim {
		return mdghNormalizedOpts{}, fmt.Errorf("gen mesh doghouse: height must be 0 or in [%v, %v], got %v", mdghMinDim, mdghMaxDim, opts.Height)
	}

	defWall, defRoof, defTrim := mdghStyleDefaultColors(style)
	wallHex := strings.TrimSpace(opts.WallColor)
	if wallHex == "" {
		wallHex = defWall
	}
	roofHex := strings.TrimSpace(opts.RoofColor)
	if roofHex == "" {
		roofHex = defRoof
	}
	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = defTrim
	}

	wallCol, err := mdghParseHexRGBLinear(wallHex)
	if err != nil {
		return mdghNormalizedOpts{}, fmt.Errorf("gen mesh doghouse: wall-color: %w", err)
	}
	roofCol, err := mdghParseHexRGBLinear(roofHex)
	if err != nil {
		return mdghNormalizedOpts{}, fmt.Errorf("gen mesh doghouse: roof-color: %w", err)
	}
	trimCol, err := mdghParseHexRGBLinear(trimHex)
	if err != nil {
		return mdghNormalizedOpts{}, fmt.Errorf("gen mesh doghouse: trim-color: %w", err)
	}

	return mdghNormalizedOpts{
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		bowl:      opts.Bowl,
		wallColor: wallCol,
		roofColor: roofCol,
		trimColor: trimCol,
		seed:      opts.Seed,
	}, nil
}

// BuildMeshDoghouse procedurally constructs a multi-material backyard pet
// shelter prop as a scenemodel.Built.
func BuildMeshDoghouse(opts MeshDoghouseOptions) (*scenemodel.Built, MeshDoghouseReport, error) {
	cfg, err := mdghNormalizeOptions(opts)
	if err != nil {
		return nil, MeshDoghouseReport{}, err
	}

	rng := mdghNewRNG(cfg.seed)
	b := mdghNewBuilder(cfg)

	switch cfg.style {
	case "classic":
		mdghBuildClassic(b, cfg, rng)
	case "cottage":
		mdghBuildCottage(b, cfg, rng)
	case "coop":
		mdghBuildCoop(b, cfg, rng)
	case "hutch":
		mdghBuildHutch(b, cfg, rng)
	case "modern":
		mdghBuildModern(b, cfg, rng)
	}

	return b.Finalize(cfg)
}

// WriteMeshDoghouseGLB generates a procedural pet shelter prop and writes it
// atomically to outPath.
func WriteMeshDoghouseGLB(outPath string, opts MeshDoghouseOptions) (MeshDoghouseReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshDoghouseReport{}, errors.New("gen mesh doghouse: output path is required")
	}

	built, rep, err := BuildMeshDoghouse(opts)
	if err != nil {
		return MeshDoghouseReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshDoghouseReport{}, fmt.Errorf("gen mesh doghouse: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDoghouseReport{}, fmt.Errorf("gen mesh doghouse: mkdir: %w", err)
	}
	if err := mdghWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDoghouseReport{}, fmt.Errorf("gen mesh doghouse: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mdghMatSlot int

const (
	mdghMatWall mdghMatSlot = iota
	mdghMatRoof
	mdghMatTrim
	mdghMatFloor
	mdghMatBowl
	mdghMatFood
	mdghMatMetal
	mdghMatGlass
	mdghMatCount
)

type mdghBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mdghBuilder struct {
	buckets [mdghMatCount]*mdghBucket
}

func mdghNewBuilder(cfg mdghNormalizedOpts) *mdghBuilder {
	floorCol := [3]float64{
		mdghSRGBToLinear(0.56),
		mdghSRGBToLinear(0.41),
		mdghSRGBToLinear(0.27),
	}
	bowlCol := [3]float64{
		mdghSRGBToLinear(0.76),
		mdghSRGBToLinear(0.22),
		mdghSRGBToLinear(0.18),
	}
	if cfg.style == "modern" {
		bowlCol = [3]float64{
			mdghSRGBToLinear(0.78),
			mdghSRGBToLinear(0.80),
			mdghSRGBToLinear(0.83),
		}
	} else if cfg.style == "coop" || cfg.style == "hutch" {
		bowlCol = [3]float64{
			mdghSRGBToLinear(0.32),
			mdghSRGBToLinear(0.52),
			mdghSRGBToLinear(0.64),
		}
	}
	foodCol := [3]float64{
		mdghSRGBToLinear(0.36),
		mdghSRGBToLinear(0.22),
		mdghSRGBToLinear(0.12),
	}
	metalCol := [3]float64{
		mdghSRGBToLinear(0.26),
		mdghSRGBToLinear(0.28),
		mdghSRGBToLinear(0.31),
	}
	glassCol := [3]float64{
		mdghSRGBToLinear(0.58),
		mdghSRGBToLinear(0.74),
		mdghSRGBToLinear(0.84),
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32) *mdghBucket {
		return &mdghBucket{
			name: name,
			material: scenemodel.Material{
				Name: name,
				BaseColor: math3d.Vec4{
					X: float32(col[0]),
					Y: float32(col[1]),
					Z: float32(col[2]),
					W: 1.0,
				},
				Roughness: rough,
				Metallic:  metal,
			},
		}
	}

	bowlMetal := float32(0.15)
	bowlRough := float32(0.24)
	if cfg.style == "modern" {
		bowlMetal = 0.85
		bowlRough = 0.22
	}

	b := &mdghBuilder{}
	b.buckets[mdghMatWall] = makeBucket("doghouse_wall", cfg.wallColor, 0.78, 0.0)
	b.buckets[mdghMatRoof] = makeBucket("doghouse_roof", cfg.roofColor, 0.82, 0.0)
	b.buckets[mdghMatTrim] = makeBucket("doghouse_trim", cfg.trimColor, 0.70, 0.0)
	b.buckets[mdghMatFloor] = makeBucket("doghouse_floor", floorCol, 0.82, 0.0)
	b.buckets[mdghMatBowl] = makeBucket("doghouse_bowl", bowlCol, bowlRough, bowlMetal)
	b.buckets[mdghMatFood] = makeBucket("doghouse_food", foodCol, 0.88, 0.0)
	b.buckets[mdghMatMetal] = makeBucket("doghouse_metal", metalCol, 0.38, 0.85)
	b.buckets[mdghMatGlass] = makeBucket("doghouse_glass", glassCol, 0.12, 0.08)
	return b
}

func (b *mdghBuilder) Finalize(cfg mdghNormalizedOpts) (*scenemodel.Built, MeshDoghouseReport, error) {
	hasVerts := false
	minY := math.Inf(1)
	for _, bk := range b.buckets {
		for _, p := range bk.positions {
			hasVerts = true
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !hasVerts {
		return nil, MeshDoghouseReport{}, errors.New("gen mesh doghouse: generated empty geometry")
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, bk := range b.buckets {
			for i := range bk.positions {
				bk.positions[i].Y += shift
			}
		}
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	var parts []scenemodel.Part
	var matNames []string

	for _, bk := range b.buckets {
		if len(bk.indices) == 0 {
			continue
		}
		for _, p := range bk.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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
		idx := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   bk.indices,
			},
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(bk.positions)
		totalTris += len(bk.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("doghouse")
	if err := root.AddChild(node); err != nil {
		return nil, MeshDoghouseReport{}, fmt.Errorf("gen mesh doghouse: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"doghouse": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "doghouse",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshDoghouseReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Bowl:      cfg.bowl,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: mdghCleanVec3(bMin),
		BoundsMax: mdghCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Classic (Iconic painted wooden gable-roof backyard doghouse)
// ---------------------------------------------------------------------------

func mdghBuildClassic(b *mdghBuilder, cfg mdghNormalizedOpts, rng *mdghRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	wallT := mdghClamp(w*0.055, 0.035, 0.08)
	skidH := mdghClamp(h*0.055, 0.03, 0.07)
	floorH := mdghClamp(h*0.04, 0.025, 0.055)
	porchD := d * 0.24
	cabinD := d - porchD
	cabinZ0 := -d * 0.5
	cabinZ1 := cabinZ0 + cabinD
	cabinCenterZ := 0.5 * (cabinZ0 + cabinZ1)

	floorTopY := skidH + floorH
	eaveY := h * 0.56
	wallH := eaveY - floorTopY
	if wallH < 0.15 {
		wallH = 0.15
		eaveY = floorTopY + wallH
	}
	peakY := h

	// Grounded floor skids running along Z.
	skidW := mdghClamp(w*0.07, 0.04, 0.09)
	for _, sx := range []float64{-w * 0.42, w * 0.42} {
		mdghAddBox(b.buckets[mdghMatTrim], sx, skidH*0.5, 0, skidW, skidH, d*0.96, 0, 0, 0)
	}

	// Planked interior floor & front porch deck.
	mdghAddPlankDeck(b.buckets[mdghMatFloor], 0, skidH, floorTopY, w, d, 7, rng)

	// Hollow interior walls: back wall, left wall, right wall with horizontal clapboard siding.
	mdghAddClapboardWallZ(b.buckets[mdghMatWall], 0, floorTopY, eaveY, cabinZ0+wallT*0.5, w, wallT, 5, rng)
	mdghAddClapboardWallX(b.buckets[mdghMatWall], -w*0.5+wallT*0.5, floorTopY, eaveY, cabinCenterZ, cabinD, wallT, 5, rng)
	mdghAddClapboardWallX(b.buckets[mdghMatWall], w*0.5-wallT*0.5, floorTopY, eaveY, cabinCenterZ, cabinD, wallT, 5, rng)

	// Front wall with arched doorway cutout at cabinZ1.
	doorW := w * 0.46
	doorH := wallH * 0.86
	mdghAddArchedFrontWall(b.buckets[mdghMatWall], b.buckets[mdghMatTrim],
		0, floorTopY, eaveY, cabinZ1-wallT*0.5, w, wallT, doorW, doorH, 10)

	// Corner vertical trim posts.
	postW := wallT * 1.25
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{cabinZ0 + wallT*0.5, cabinZ1 - wallT*0.5} {
			mdghAddBox(b.buckets[mdghMatTrim], sx*(w*0.5-postW*0.35), floorTopY+wallH*0.5, sz,
				postW, wallH, postW, 0, 0, 0)
		}
	}

	// Front & back gable triangles.
	mdghAddGableTriangleZ(b.buckets[mdghMatWall], cabinZ0+wallT*0.5, eaveY, peakY, w*0.5, wallT)
	mdghAddGableTriangleZ(b.buckets[mdghMatWall], cabinZ1-wallT*0.5, eaveY, peakY, w*0.5, wallT)

	// Overhanging shingled gable roof (covers cabin plus front porch overhang).
	roofZ0 := cabinZ0 - d*0.08
	roofZ1 := d*0.5 + d*0.04
	mdghAddGableRoofAlongZ(b, 0, eaveY, peakY, w*0.5+w*0.14, roofZ0, roofZ1, 5, rng)

	// Decorative wooden bone plaque centered on the front gable above the arch.
	plaqueY := eaveY + (peakY-eaveY)*0.34
	plaqueZ := cabinZ1 + wallT*0.35
	mdghAddBonePlaque(b.buckets[mdghMatTrim], 0, plaqueY, plaqueZ, w*0.26, h*0.07, 0.025)

	// Optional pet food bowl resting on the front porch deck beside the entrance.
	if cfg.bowl {
		bowlR := mdghClamp(w*0.11, 0.075, 0.14)
		bowlH := mdghClamp(bowlR*0.65, 0.045, 0.09)
		bowlX := w*0.5 - bowlR*1.15
		bowlZ := cabinZ1 + porchD*0.52
		mdghAddPetBowl(b, bowlX, floorTopY, bowlZ, bowlR, bowlH)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Cottage (Cozy storybook timber-framed kennel with dormer & window)
// ---------------------------------------------------------------------------

func mdghBuildCottage(b *mdghBuilder, cfg mdghNormalizedOpts, rng *mdghRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	wallT := mdghClamp(w*0.055, 0.04, 0.08)
	baseH := mdghClamp(h*0.08, 0.05, 0.11)
	deckExtend := d * 0.14
	cabinD := d - deckExtend
	cabinZ0 := -d * 0.5
	cabinZ1 := cabinZ0 + cabinD
	cabinCenterZ := 0.5 * (cabinZ0 + cabinZ1)

	floorTopY := baseH
	eaveY := h * 0.54
	wallH := eaveY - floorTopY
	if wallH < 0.18 {
		wallH = 0.18
		eaveY = floorTopY + wallH
	}
	peakY := h

	// Raised plank foundation base with corner footings.
	footH := baseH * 0.55
	footW := mdghClamp(w*0.09, 0.06, 0.12)
	for _, sx := range []float64{-w * 0.44, w * 0.44} {
		for _, sz := range []float64{-d * 0.44, d * 0.44} {
			mdghAddBox(b.buckets[mdghMatTrim], sx, footH*0.5, sz, footW, footH, footW, 0, 0, 0)
		}
	}
	mdghAddPlankDeck(b.buckets[mdghMatFloor], 0, footH, floorTopY, w*1.04, d, 8, rng)

	// Hollow walls (painted plaster/stucco core + half-timber framing).
	mdghAddBox(b.buckets[mdghMatWall], 0, floorTopY+wallH*0.5, cabinZ0+wallT*0.5, w, wallH, wallT, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatWall], -w*0.5+wallT*0.5, floorTopY+wallH*0.5, cabinCenterZ, wallT, wallH, cabinD, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatWall], w*0.5-wallT*0.5, floorTopY+wallH*0.5, cabinCenterZ, wallT, wallH, cabinD, 0, 0, 0)

	// Front wall with arched cottage doorway cutout.
	doorW := w * 0.44
	doorH := wallH * 0.84
	mdghAddArchedFrontWall(b.buckets[mdghMatWall], b.buckets[mdghMatTrim],
		0, floorTopY, eaveY, cabinZ1-wallT*0.5, w, wallT, doorW, doorH, 10)

	// Half-timber framing: corner posts, sill/eave beams, and diagonal braces.
	beamT := mdghClamp(w*0.045, 0.032, 0.065)
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - beamT*0.3)
		for _, pz := range []float64{cabinZ0 + beamT*0.3, cabinZ1 - beamT*0.3} {
			mdghAddBox(b.buckets[mdghMatTrim], px, floorTopY+wallH*0.5, pz, beamT*1.2, wallH, beamT*1.2, 0, 0, 0)
		}
		// Top & bottom side timber rails.
		mdghAddBox(b.buckets[mdghMatTrim], sx*(w*0.5+beamT*0.1), floorTopY+beamT*0.5, cabinCenterZ, beamT*0.6, beamT, cabinD, 0, 0, 0)
		mdghAddBox(b.buckets[mdghMatTrim], sx*(w*0.5+beamT*0.1), eaveY-beamT*0.5, cabinCenterZ, beamT*0.6, beamT, cabinD, 0, 0, 0)

		// Miniature side window frame centered on each side wall.
		winW := cabinD * 0.34
		winH := wallH * 0.44
		winY := floorTopY + wallH*0.54
		mdghAddSideWindowFrame(b, sx*(w*0.5+0.004), winY, cabinCenterZ, winW, winH, beamT*0.55, sx)
	}

	// Back wall diagonal half-timber cross-braces.
	mdghAddStrut(b.buckets[mdghMatTrim],
		[3]float64{-w * 0.46, floorTopY + beamT, cabinZ0 - 0.008},
		[3]float64{0, eaveY - beamT, cabinZ0 - 0.008}, beamT*0.35, 6)
	mdghAddStrut(b.buckets[mdghMatTrim],
		[3]float64{w * 0.46, floorTopY + beamT, cabinZ0 - 0.008},
		[3]float64{0, eaveY - beamT, cabinZ0 - 0.008}, beamT*0.35, 6)

	// Gable triangles with timber collar beam.
	mdghAddGableTriangleZ(b.buckets[mdghMatWall], cabinZ0+wallT*0.5, eaveY, peakY, w*0.5, wallT)
	mdghAddGableTriangleZ(b.buckets[mdghMatWall], cabinZ1-wallT*0.5, eaveY, peakY, w*0.5, wallT)
	mdghAddBox(b.buckets[mdghMatTrim], 0, eaveY+beamT*0.35, cabinZ1+0.006, w*0.98, beamT*0.85, beamT*0.55, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], 0, eaveY+(peakY-eaveY)*0.5, cabinZ1+0.006, beamT*0.75, (peakY-eaveY)*0.95, beamT*0.55, 0, 0, 0)

	// Steep overhanging shingled gable roof.
	roofZ0 := cabinZ0 - d*0.09
	roofZ1 := d*0.5 + d*0.05
	mdghAddGableRoofAlongZ(b, 0, eaveY, peakY, w*0.5+w*0.16, roofZ0, roofZ1, 5, rng)

	// Storybook pitched dormer protruding from the +X roof slope.
	dormerW := cabinD * 0.34
	dormerH := (peakY - eaveY) * 0.48
	dormerY0 := eaveY + (peakY-eaveY)*0.18
	dormerX0 := w * 0.14
	dormerX1 := w*0.5 + w*0.07
	dormerCX := 0.5 * (dormerX0 + dormerX1)
	dormerLen := dormerX1 - dormerX0
	mdghAddBox(b.buckets[mdghMatWall], dormerCX, dormerY0+dormerH*0.42, cabinCenterZ, dormerLen, dormerH*0.84, dormerW, 0, 0, 0)
	// Dormer pitched roofcap.
	dormerSlopeAng := math.Atan2(dormerH*0.55, dormerW*0.62)
	dormerSlopeLen := math.Hypot(dormerH*0.55, dormerW*0.62)
	for _, sz := range []float64{-1, 1} {
		mdghAddBox(b.buckets[mdghMatRoof], dormerCX+0.02, dormerY0+dormerH*0.98, cabinCenterZ+sz*dormerW*0.30,
			dormerLen+0.08, 0.032, dormerSlopeLen, sz*dormerSlopeAng, 0, 0)
	}
	// Tiny dormer window on its +X face.
	mdghAddSideWindowFrame(b, dormerX1+0.004, dormerY0+dormerH*0.44, cabinCenterZ, dormerW*0.52, dormerH*0.48, beamT*0.4, 1)

	// Optional pet bowl resting near the front entrance deck.
	if cfg.bowl {
		bowlR := mdghClamp(w*0.10, 0.075, 0.14)
		bowlH := mdghClamp(bowlR*0.65, 0.045, 0.09)
		bowlX := -w*0.5 + bowlR*1.15
		bowlZ := cabinZ1 + deckExtend*0.55
		mdghAddPetBowl(b, bowlX, floorTopY, bowlZ, bowlR, bowlH)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Coop (Farmyard elevated wooden chicken coop with ramp & nest box)
// ---------------------------------------------------------------------------

func mdghBuildCoop(b *mdghBuilder, cfg mdghNormalizedOpts, rng *mdghRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	nestW := w * 0.24
	bodyW := w - nestW
	bodyCX := -nestW * 0.5
	bodyX0 := bodyCX - bodyW*0.5
	bodyX1 := bodyCX + bodyW*0.5

	legH := h * 0.30
	floorT := mdghClamp(h*0.035, 0.03, 0.06)
	floorTopY := legH + floorT
	eaveY := h * 0.72
	wallH := eaveY - floorTopY
	if wallH < 0.20 {
		wallH = 0.20
		eaveY = floorTopY + wallH
	}
	peakY := h
	wallT := mdghClamp(bodyW*0.045, 0.035, 0.07)

	// 4 sturdy elevated legs grounded at Y = 0 with lower cross-stretchers.
	legW := mdghClamp(bodyW*0.065, 0.05, 0.09)
	for _, lx := range []float64{bodyX0 + legW*0.65, bodyX1 - legW*0.65} {
		for _, lz := range []float64{-d*0.5 + legW*0.65, d*0.5 - legW*0.65} {
			mdghAddBox(b.buckets[mdghMatTrim], lx, (legH+wallH)*0.5, lz, legW, legH+wallH, legW, 0, 0, 0)
		}
	}
	braceY := legH * 0.35
	braceT := legW * 0.55
	mdghAddBox(b.buckets[mdghMatTrim], bodyCX, braceY, -d*0.5+legW*0.65, bodyW-legW, braceT, braceT, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], bodyX0+legW*0.65, braceY, 0, braceT, braceT, d-legW, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], bodyX1-legW*0.65, braceY, 0, braceT, braceT, d-legW, 0, 0, 0)

	// Elevated plank floor.
	mdghAddPlankDeck(b.buckets[mdghMatFloor], bodyCX, legH, floorTopY, bodyW, d, 7, rng)

	// Hollow coop walls (vertical barn-siding look via plank panels).
	mdghAddClapboardWallZ(b.buckets[mdghMatWall], bodyCX, floorTopY, eaveY, -d*0.5+wallT*0.5, bodyW, wallT, 5, rng)
	mdghAddClapboardWallX(b.buckets[mdghMatWall], bodyX0+wallT*0.5, floorTopY, eaveY, 0, d, wallT, 5, rng)
	mdghAddClapboardWallX(b.buckets[mdghMatWall], bodyX1-wallT*0.5, floorTopY, eaveY, 0, d, wallT, 5, rng)

	// Front wall with rectangular chicken entry doorway cutout + trim frame.
	doorW := bodyW * 0.34
	doorH := wallH * 0.62
	mdghAddRectDoorFrontWall(b.buckets[mdghMatWall], b.buckets[mdghMatTrim],
		bodyCX, floorTopY, eaveY, d*0.5-wallT*0.5, bodyW, wallT, doorW, doorH)

	// Gable triangles on ±X (ridge runs along X for classic barn coop silhouette).
	mdghAddGableTriangleX(b.buckets[mdghMatWall], bodyX0+wallT*0.5, eaveY, peakY, d*0.5, wallT)
	mdghAddGableTriangleX(b.buckets[mdghMatWall], bodyX1-wallT*0.5, eaveY, peakY, d*0.5, wallT)

	// Overhanging pitched roof with ridge along X.
	mdghAddGableRoofAlongX(b, bodyCX, eaveY, peakY, bodyW*0.5+bodyW*0.12, d*0.5+d*0.14, 5, rng)

	// Sloped wooden ramp ladder from front doorway down to Y = 0.
	rampW := doorW * 0.92
	rampTopZ := d*0.5 + 0.01
	rampBotZ := d*0.5 + legH*1.35
	rampTopY := floorTopY - 0.01
	rampBotY := 0.015
	rampDZ := rampBotZ - rampTopZ
	rampDY := rampTopY - rampBotY
	rampLen := math.Hypot(rampDZ, rampDY)
	rampAngle := math.Atan2(rampDY, rampDZ)
	rampMidY := 0.5 * (rampTopY + rampBotY)
	rampMidZ := 0.5 * (rampTopZ + rampBotZ)
	mdghAddBox(b.buckets[mdghMatFloor], bodyCX, rampMidY, rampMidZ, rampW, 0.032, rampLen, rampAngle, 0, 0)

	// Horizontal wooden cleats/rungs nailed across the ramp.
	rungs := 6
	for i := 1; i <= rungs; i++ {
		t := float64(i) / float64(rungs+1)
		ry := rampBotY + t*rampDY + 0.018
		rz := rampBotZ - t*rampDZ
		mdghAddBox(b.buckets[mdghMatTrim], bodyCX, ry, rz, rampW*0.92, 0.022, 0.028, rampAngle, 0, 0)
	}

	// Side nesting box protruding on +X with hinged sloped lid and metal hinges.
	nestD := d * 0.72
	nestH := wallH * 0.58
	nestY0 := floorTopY + wallH*0.06
	nestCX := bodyX1 + nestW*0.5
	mdghAddBox(b.buckets[mdghMatWall], nestCX, nestY0+nestH*0.45, 0, nestW, nestH*0.9, nestD, 0, 0, 0)
	// Support brackets under nesting box.
	for _, sz := range []float64{-nestD * 0.36, nestD * 0.36} {
		mdghAddStrut(b.buckets[mdghMatTrim],
			[3]float64{bodyX1, floorTopY - legH*0.25, sz},
			[3]float64{bodyX1 + nestW*0.85, nestY0, sz}, 0.022, 6)
	}
	// Sloped hinged lid on top of nesting box.
	lidSlope := -0.22
	lidW := nestW + 0.08
	mdghAddBox(b.buckets[mdghMatRoof], nestCX+0.02, nestY0+nestH*0.96, 0, lidW, 0.035, nestD+0.06, 0, 0, lidSlope)
	for _, sz := range []float64{-nestD * 0.30, nestD * 0.30} {
		mdghAddBox(b.buckets[mdghMatMetal], bodyX1+0.015, nestY0+nestH*1.02, sz, 0.06, 0.012, 0.028, 0, 0, lidSlope)
	}

	// Optional ground-level feed/water bowl near the foot of the ramp.
	if cfg.bowl {
		bowlR := mdghClamp(bodyW*0.10, 0.08, 0.14)
		bowlH := mdghClamp(bowlR*0.60, 0.045, 0.085)
		bowlX := bodyCX + rampW*0.5 + bowlR*1.35
		bowlZ := d*0.5 + legH*0.65
		mdghAddPetBowl(b, bowlX, 0, bowlZ, bowlR, bowlH)
	}
}

// ---------------------------------------------------------------------------
// Style 4: Hutch (Raised garden rabbit/critter hutch with slatted front bay)
// ---------------------------------------------------------------------------

func mdghBuildHutch(b *mdghBuilder, cfg mdghNormalizedOpts, rng *mdghRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	legH := h * 0.42
	floorT := mdghClamp(h*0.035, 0.028, 0.055)
	floorTopY := legH + floorT
	backTopY := h * 0.90
	frontTopY := h * 0.98
	avgTopY := 0.5 * (backTopY + frontTopY)
	wallH := backTopY - floorTopY
	if wallH < 0.20 {
		wallH = 0.20
		backTopY = floorTopY + wallH
		frontTopY = backTopY + 0.08
		avgTopY = 0.5 * (backTopY + frontTopY)
	}
	wallT := mdghClamp(d*0.055, 0.03, 0.06)

	// 4 corner legs grounded at Y = 0 with lower stretcher rails.
	legW := mdghClamp(d*0.085, 0.045, 0.08)
	for _, lx := range []float64{-w*0.5 + legW*0.6, w*0.5 - legW*0.6} {
		for _, lz := range []float64{-d*0.5 + legW*0.6, d*0.5 - legW*0.6} {
			topY := frontTopY
			if lz < 0 {
				topY = backTopY
			}
			mdghAddBox(b.buckets[mdghMatTrim], lx, topY*0.5, lz, legW, topY, legW, 0, 0, 0)
		}
	}
	railY := legH * 0.28
	railT := legW * 0.52
	mdghAddBox(b.buckets[mdghMatTrim], 0, railY, -d*0.5+legW*0.6, w-legW, railT, railT, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], -w*0.5+legW*0.6, railY, 0, railT, railT, d-legW, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], w*0.5-legW*0.6, railY, 0, railT, railT, d-legW, 0, 0, 0)

	// Elevated plank floor spanning both bays.
	mdghAddPlankDeck(b.buckets[mdghMatFloor], 0, legH, floorTopY, w, d, 6, rng)

	// Solid back wall, left wall, and right wall.
	mdghAddClapboardWallZ(b.buckets[mdghMatWall], 0, floorTopY, backTopY, -d*0.5+wallT*0.5, w, wallT, 4, rng)
	mdghAddClapboardWallX(b.buckets[mdghMatWall], -w*0.5+wallT*0.5, floorTopY, avgTopY, 0, d, wallT, 4, rng)
	mdghAddClapboardWallX(b.buckets[mdghMatWall], w*0.5-wallT*0.5, floorTopY, avgTopY, 0, d, wallT, 4, rng)

	// Interior partition wall dividing left sleeping box (40%) and right slatted run bay (60%).
	divX := -w * 0.10
	// Partition has an inner passage opening at the front half.
	mdghAddBox(b.buckets[mdghMatWall], divX, floorTopY+wallH*0.5, -d*0.24, wallT*0.8, wallH, d*0.46, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatWall], divX, floorTopY+wallH*0.82, d*0.20, wallT*0.8, wallH*0.36, d*0.44, 0, 0, 0)

	// Left front bay: enclosed sleeping box door with trim frame and metal latch.
	sleepW := divX - (-w * 0.5)
	sleepCX := -w*0.5 + sleepW*0.5
	frontZ := d*0.5 - wallT*0.5
	frontH := frontTopY - floorTopY
	mdghAddBox(b.buckets[mdghMatWall], sleepCX, floorTopY+frontH*0.5, frontZ, sleepW-legW*0.5, frontH*0.92, wallT*0.85, 0, 0, 0)
	// Door perimeter trim and latch.
	trimT := legW * 0.48
	mdghAddBox(b.buckets[mdghMatTrim], sleepCX, floorTopY+trimT*0.5, d*0.5+0.004, sleepW, trimT, trimT*0.5, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], sleepCX, frontTopY-trimT*0.5, d*0.5+0.004, sleepW, trimT, trimT*0.5, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], divX, floorTopY+frontH*0.5, d*0.5+0.004, trimT, frontH, trimT*0.7, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatMetal], divX-trimT*0.9, floorTopY+frontH*0.5, d*0.5+0.015, 0.045, 0.018, 0.018, 0, 0, 0)

	// Right front bay: fenced slatted open-air bay so the hollow interior is visible.
	bayX0 := divX + trimT*0.5
	bayX1 := w*0.5 - legW*0.6
	bayW := bayX1 - bayX0
	bayCX := 0.5 * (bayX0 + bayX1)
	// Top and bottom frame rails for the fenced bay.
	mdghAddBox(b.buckets[mdghMatTrim], bayCX, floorTopY+trimT*0.5, d*0.5-trimT*0.3, bayW, trimT, trimT, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], bayCX, frontTopY-trimT*0.5, d*0.5-trimT*0.3, bayW, trimT, trimT, 0, 0, 0)
	// Vertical cage bars & horizontal crossbars in metallic finish.
	numBars := int(math.Max(5, math.Round(bayW/0.075)))
	barR := 0.006
	barY0 := floorTopY + trimT
	barY1 := frontTopY - trimT
	for i := 1; i < numBars; i++ {
		bx := bayX0 + bayW*float64(i)/float64(numBars)
		mdghAddCylinderY(b.buckets[mdghMatMetal], bx, barY0, barY1, d*0.5-trimT*0.3, barR, barR, 6)
	}
	for _, frac := range []float64{0.33, 0.67} {
		by := barY0 + (barY1-barY0)*frac
		mdghAddBox(b.buckets[mdghMatMetal], bayCX, by, d*0.5-trimT*0.3, bayW, barR*1.6, barR*1.6, 0, 0, 0)
	}

	// Hinged sloped shed roof (higher in front, sloping toward back) with shingle courses & metal hinges.
	roofOverX := w + w*0.10
	roofOverD := d + d*0.24
	roofSlope := math.Atan2(frontTopY-backTopY, d)
	roofLenZ := roofOverD / math.Cos(roofSlope)
	roofMidY := 0.5*(frontTopY+backTopY) + 0.028
	mdghAddBox(b.buckets[mdghMatTrim], 0, roofMidY-0.015, 0, roofOverX*0.98, 0.028, roofLenZ*0.98, -roofSlope, 0, 0)
	shingleRows := 4
	rowLen := roofLenZ / float64(shingleRows)
	for i := 0; i < shingleRows; i++ {
		frac := (float64(i) + 0.5) / float64(shingleRows)
		rz := -roofOverD*0.5 + frac*roofOverD
		ry := backTopY + (frontTopY-backTopY)*((rz+d*0.5)/d) + 0.036 + float64(i)*0.003
		mdghAddBox(b.buckets[mdghMatRoof], 0, ry, rz, roofOverX, 0.026, rowLen*1.08, -(roofSlope - 0.02), 0, 0)
	}
	// Two metal strap hinges on the rear roof edge.
	for _, hx := range []float64{-w * 0.30, w * 0.30} {
		mdghAddBox(b.buckets[mdghMatMetal], hx, backTopY+0.015, -d*0.5-0.01, 0.035, 0.055, 0.016, 0, 0, 0)
	}

	// Optional pet bowl resting on the ground under/near the front bay.
	if cfg.bowl {
		bowlR := mdghClamp(d*0.13, 0.075, 0.13)
		bowlH := mdghClamp(bowlR*0.60, 0.045, 0.08)
		mdghAddPetBowl(b, bayCX, 0, d*0.5+bowlR*1.1, bowlR, bowlH)
	}
}

// ---------------------------------------------------------------------------
// Style 5: Modern (Slanted-roof architectural pet pavilion with cedar slats)
// ---------------------------------------------------------------------------

func mdghBuildModern(b *mdghBuilder, cfg mdghNormalizedOpts, rng *mdghRNG) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	plinthH := mdghClamp(h*0.075, 0.045, 0.09)
	deckH := mdghClamp(h*0.035, 0.025, 0.05)
	floorTopY := plinthH + deckH

	deckFrontD := d * 0.22
	cabinD := d - deckFrontD
	cabinZ0 := -d * 0.5
	cabinZ1 := cabinZ0 + cabinD
	cabinCenterZ := 0.5 * (cabinZ0 + cabinZ1)

	backWallTopY := h * 0.78
	frontWallTopY := h * 0.92
	wallT := mdghClamp(w*0.05, 0.04, 0.075)

	// Recessed shadow-gap plinth grounded at Y = 0.
	mdghAddBox(b.buckets[mdghMatRoof], 0, plinthH*0.5, 0, w*0.92, plinthH, d*0.92, 0, 0, 0)

	// Sleek slatted timber deck spanning interior + recessed front patio.
	mdghAddPlankDeck(b.buckets[mdghMatFloor], 0, plinthH, floorTopY, w, d, 9, rng)

	// Hollow architectural walls: back wall, left wall, right wall (sloping top handled cleanly).
	backH := backWallTopY - floorTopY
	frontH := frontWallTopY - floorTopY
	mdghAddBox(b.buckets[mdghMatWall], 0, floorTopY+backH*0.5, cabinZ0+wallT*0.5, w, backH, wallT, 0, 0, 0)
	mdghAddSlopedSideWallX(b.buckets[mdghMatWall], -w*0.5+wallT*0.5, floorTopY, backWallTopY, frontWallTopY, cabinZ0, cabinZ1, wallT)
	mdghAddSlopedSideWallX(b.buckets[mdghMatWall], w*0.5-wallT*0.5, floorTopY, backWallTopY, frontWallTopY, cabinZ0, cabinZ1, wallT)

	// Front wall with off-center rectangular architectural entrance cutout.
	doorW := w * 0.44
	doorH := frontH * 0.80
	doorCX := -w * 0.14
	mdghAddModernFrontWall(b.buckets[mdghMatWall], b.buckets[mdghMatMetal],
		0, floorTopY, frontWallTopY, cabinZ1-wallT*0.5, w, wallT, doorCX, doorW, doorH)

	// Vertical cedar slat accent wall on the right front facade & right side privacy screen.
	slatCount := 9
	slatW := (w * 0.34) / float64(slatCount) * 0.58
	slatD := 0.028
	accentX0 := w*0.5 - w*0.36
	for i := 0; i < slatCount; i++ {
		sx := accentX0 + (float64(i)+0.5)*(w*0.34)/float64(slatCount)
		jitterD := (rng.Float64() - 0.5) * 0.004
		mdghAddBox(b.buckets[mdghMatTrim], sx, floorTopY+frontH*0.5, cabinZ1+slatD*0.5+jitterD,
			slatW, frontH*0.96, slatD, 0, 0, 0)
	}
	// Right-side vertical cedar slat privacy screen extending along the recessed deck.
	deckSlats := 5
	for i := 0; i < deckSlats; i++ {
		sz := cabinZ1 + (float64(i)+0.5)*deckFrontD/float64(deckSlats)
		jitterX := (rng.Float64() - 0.5) * 0.004
		mdghAddBox(b.buckets[mdghMatTrim], w*0.5-slatD*0.5+jitterX, floorTopY+frontH*0.48, sz,
			slatD, frontH*0.96, slatW, 0, 0, 0)
	}

	// Crisp slanted monopitch roof with thick architectural fascia & overhanging front soffit.
	roofSlope := math.Atan2(frontWallTopY-backWallTopY, cabinD)
	roofSpanX := w + w*0.14
	roofZ0 := cabinZ0 - d*0.08
	roofZ1 := d*0.5 + d*0.06
	roofRunZ := roofZ1 - roofZ0
	roofMidZ := 0.5 * (roofZ0 + roofZ1)
	roofLenZ := roofRunZ / math.Cos(roofSlope)
	roofThick := mdghClamp(h*0.07, 0.05, 0.09)
	roofMidY := backWallTopY + (roofMidZ-cabinZ0)*math.Tan(roofSlope) + roofThick*0.52

	// Main roof slab.
	mdghAddBox(b.buckets[mdghMatRoof], 0, roofMidY, roofMidZ, roofSpanX, roofThick, roofLenZ, -roofSlope, 0, 0)
	// Warm cedar soffit underside liner.
	mdghAddBox(b.buckets[mdghMatTrim], 0, roofMidY-roofThick*0.45, roofMidZ, roofSpanX*0.94, roofThick*0.24, roofLenZ*0.96, -roofSlope, 0, 0)
	// Crisp metallic roof drip-edge trim on front fascia.
	frontTipY := backWallTopY + (roofZ1-cabinZ0)*math.Tan(roofSlope) + roofThick*0.52
	mdghAddBox(b.buckets[mdghMatMetal], 0, frontTipY, roofZ1+0.005, roofSpanX+0.01, roofThick*1.02, 0.018, -roofSlope, 0, 0)

	// Optional sleek metallic pet bowl on the recessed deck.
	if cfg.bowl {
		bowlR := mdghClamp(w*0.095, 0.075, 0.13)
		bowlH := mdghClamp(bowlR*0.55, 0.04, 0.075)
		bowlX := w*0.5 - slatD - bowlR*1.35
		bowlZ := cabinZ1 + deckFrontD*0.54
		mdghAddPetBowl(b, bowlX, floorTopY, bowlZ, bowlR, bowlH)
	}
	_ = cabinCenterZ
}

// ---------------------------------------------------------------------------
// Shared architectural sub-assemblies
// ---------------------------------------------------------------------------

func mdghAddPlankDeck(bk *mdghBucket, cx, y0, y1, w, d float64, numPlanks int, rng *mdghRNG) {
	if numPlanks < 2 {
		numPlanks = 2
	}
	h := y1 - y0
	cy := 0.5 * (y0 + y1)
	gap := 0.006
	plankW := (w - gap*float64(numPlanks-1)) / float64(numPlanks)
	for i := 0; i < numPlanks; i++ {
		px := cx - w*0.5 + plankW*0.5 + float64(i)*(plankW+gap)
		dy := (rng.Float64() - 0.5) * 0.0025
		mdghAddBox(bk, px, cy+dy, 0, plankW, h, d, 0, 0, 0)
	}
}

func mdghAddClapboardWallZ(bk *mdghBucket, cx, y0, y1, zCenter, w, thick float64, courses int, rng *mdghRNG) {
	if courses < 2 {
		courses = 2
	}
	courseH := (y1 - y0) / float64(courses)
	for i := 0; i < courses; i++ {
		cy := y0 + (float64(i)+0.5)*courseH
		dz := (rng.Float64() - 0.5) * 0.003
		// Slight stepped overlap for visible plank courses.
		mdghAddBox(bk, cx, cy, zCenter+dz, w, courseH*0.97, thick, 0, 0, 0)
	}
}

func mdghAddClapboardWallX(bk *mdghBucket, xCenter, y0, y1, zCenter, d, thick float64, courses int, rng *mdghRNG) {
	if courses < 2 {
		courses = 2
	}
	courseH := (y1 - y0) / float64(courses)
	for i := 0; i < courses; i++ {
		cy := y0 + (float64(i)+0.5)*courseH
		dx := (rng.Float64() - 0.5) * 0.003
		mdghAddBox(bk, xCenter+dx, cy, zCenter, thick, courseH*0.97, d, 0, 0, 0)
	}
}

// mdghAddArchedFrontWall builds a hollow front wall along Z with a true arched
// doorway cutout and matching perimeter arch trim.
func mdghAddArchedFrontWall(wallBk, trimBk *mdghBucket, cx, y0, y1, zCenter, w, thick, doorW, doorH float64, archSegs int) {
	wallH := y1 - y0
	if doorW > w*0.72 {
		doorW = w * 0.72
	}
	if doorH > wallH*0.92 {
		doorH = wallH * 0.92
	}
	archR := doorW * 0.5
	if archR > doorH*0.48 {
		archR = doorH * 0.48
	}
	springY := y0 + doorH - archR
	sideW := (w - doorW) * 0.5

	// Left and right solid piers from y0 to y1.
	mdghAddBox(wallBk, cx-doorW*0.5-sideW*0.5, 0.5*(y0+y1), zCenter, sideW, wallH, thick, 0, 0, 0)
	mdghAddBox(wallBk, cx+doorW*0.5+sideW*0.5, 0.5*(y0+y1), zCenter, sideW, wallH, thick, 0, 0, 0)

	// Spandrel infill above the semicircle arch from springY to y1.
	zFront := zCenter + thick*0.5
	zBack := zCenter - thick*0.5
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		// Angle 0 is +X side, Pi is -X side.
		x0 := cx + math.Cos(a0)*archR
		ay0 := springY + math.Sin(a0)*archR
		x1 := cx + math.Cos(a1)*archR
		ay1 := springY + math.Sin(a1)*archR

		// Front face quad of spandrel slice.
		mdghAddQuad(wallBk,
			[3]float64{x0, ay0, zFront},
			[3]float64{x1, ay1, zFront},
			[3]float64{x1, y1, zFront},
			[3]float64{x0, y1, zFront},
			[3]float64{0, 0, 1},
			[2]float64{x0, ay0}, [2]float64{x1, ay1}, [2]float64{x1, y1}, [2]float64{x0, y1})

		// Back face quad of spandrel slice.
		mdghAddQuad(wallBk,
			[3]float64{x1, ay1, zBack},
			[3]float64{x0, ay0, zBack},
			[3]float64{x0, y1, zBack},
			[3]float64{x1, y1, zBack},
			[3]float64{0, 0, -1},
			[2]float64{x1, ay1}, [2]float64{x0, ay0}, [2]float64{x0, y1}, [2]float64{x1, y1})

		// Top cap at y1.
		mdghAddQuad(wallBk,
			[3]float64{x0, y1, zFront},
			[3]float64{x1, y1, zFront},
			[3]float64{x1, y1, zBack},
			[3]float64{x0, y1, zBack},
			[3]float64{0, 1, 0},
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})

		// Curved soffit (underside of arch opening facing inward toward doorway center).
		midA := 0.5 * (a0 + a1)
		mdghAddQuad(trimBk,
			[3]float64{x0, ay0, zBack},
			[3]float64{x1, ay1, zBack},
			[3]float64{x1, ay1, zFront},
			[3]float64{x0, ay0, zFront},
			[3]float64{-math.Cos(midA), -math.Sin(midA), 0},
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})

		// Raised decorative arch molding on the front face.
		trimW := mdghClamp(thick*0.75, 0.022, 0.045)
		rOut := archR + trimW
		ox0 := cx + math.Cos(a0)*rOut
		oy0 := springY + math.Sin(a0)*rOut
		ox1 := cx + math.Cos(a1)*rOut
		oy1 := springY + math.Sin(a1)*rOut
		zTrim := zFront + 0.012
		mdghAddQuad(trimBk,
			[3]float64{x0, ay0, zTrim},
			[3]float64{ox0, oy0, zTrim},
			[3]float64{ox1, oy1, zTrim},
			[3]float64{x1, ay1, zTrim},
			[3]float64{0, 0, 1},
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
		mdghAddQuad(trimBk,
			[3]float64{ox0, oy0, zFront},
			[3]float64{ox1, oy1, zFront},
			[3]float64{ox1, oy1, zTrim},
			[3]float64{ox0, oy0, zTrim},
			[3]float64{math.Cos(midA), math.Sin(midA), 0},
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	}

	// Vertical jamb trim strips flanking the doorway up to springY.
	trimW := mdghClamp(thick*0.75, 0.022, 0.045)
	jambH := springY - y0
	if jambH > 0.01 {
		for _, sx := range []float64{-1, 1} {
			mdghAddBox(trimBk, cx+sx*(archR+trimW*0.5), y0+jambH*0.5, zFront+0.006, trimW, jambH, 0.014, 0, 0, 0)
		}
	}
}

// mdghAddRectDoorFrontWall builds a hollow front wall with a centered
// rectangular doorway cutout and perimeter trim casing.
func mdghAddRectDoorFrontWall(wallBk, trimBk *mdghBucket, cx, y0, y1, zCenter, w, thick, doorW, doorH float64) {
	wallH := y1 - y0
	sideW := (w - doorW) * 0.5
	mdghAddBox(wallBk, cx-doorW*0.5-sideW*0.5, 0.5*(y0+y1), zCenter, sideW, wallH, thick, 0, 0, 0)
	mdghAddBox(wallBk, cx+doorW*0.5+sideW*0.5, 0.5*(y0+y1), zCenter, sideW, wallH, thick, 0, 0, 0)

	lintelH := wallH - doorH
	if lintelH > 0.01 {
		mdghAddBox(wallBk, cx, y0+doorH+lintelH*0.5, zCenter, doorW, lintelH, thick, 0, 0, 0)
	}

	// Trim frame around doorway.
	trimW := mdghClamp(thick*0.8, 0.025, 0.048)
	zTrim := zCenter + thick*0.5 + 0.007
	mdghAddBox(trimBk, cx-doorW*0.5-trimW*0.5, y0+doorH*0.5, zTrim, trimW, doorH, 0.016, 0, 0, 0)
	mdghAddBox(trimBk, cx+doorW*0.5+trimW*0.5, y0+doorH*0.5, zTrim, trimW, doorH, 0.016, 0, 0, 0)
	mdghAddBox(trimBk, cx, y0+doorH+trimW*0.5, zTrim, doorW+trimW*2, trimW, 0.016, 0, 0, 0)
}

// mdghAddModernFrontWall builds an architectural front wall with an off-center
// rectangular entrance opening and sleek metallic surround.
func mdghAddModernFrontWall(wallBk, trimBk *mdghBucket, cx, y0, y1, zCenter, w, thick, doorCX, doorW, doorH float64) {
	xMin := cx - w*0.5
	xMax := cx + w*0.5
	dMin := doorCX - doorW*0.5
	dMax := doorCX + doorW*0.5
	wallH := y1 - y0

	if leftW := dMin - xMin; leftW > 0.01 {
		mdghAddBox(wallBk, xMin+leftW*0.5, 0.5*(y0+y1), zCenter, leftW, wallH, thick, 0, 0, 0)
	}
	if rightW := xMax - dMax; rightW > 0.01 {
		mdghAddBox(wallBk, dMax+rightW*0.5, 0.5*(y0+y1), zCenter, rightW, wallH, thick, 0, 0, 0)
	}
	if lintelH := wallH - doorH; lintelH > 0.01 {
		mdghAddBox(wallBk, doorCX, y0+doorH+lintelH*0.5, zCenter, doorW, lintelH, thick, 0, 0, 0)
	}

	// Metallic doorway surround.
	frameT := 0.022
	frameD := thick + 0.016
	mdghAddBox(trimBk, dMin+frameT*0.5, y0+doorH*0.5, zCenter, frameT, doorH, frameD, 0, 0, 0)
	mdghAddBox(trimBk, dMax-frameT*0.5, y0+doorH*0.5, zCenter, frameT, doorH, frameD, 0, 0, 0)
	mdghAddBox(trimBk, doorCX, y0+doorH-frameT*0.5, zCenter, doorW, frameT, frameD, 0, 0, 0)
}

func mdghAddSlopedSideWallX(bk *mdghBucket, xCenter, y0, yBack, yFront, z0, z1, thick float64) {
	xL := xCenter - thick*0.5
	xR := xCenter + thick*0.5
	// +X face
	mdghAddQuad(bk,
		[3]float64{xR, y0, z1}, [3]float64{xR, y0, z0},
		[3]float64{xR, yBack, z0}, [3]float64{xR, yFront, z1},
		[3]float64{1, 0, 0},
		[2]float64{0, 0}, [2]float64{z1 - z0, 0}, [2]float64{z1 - z0, yBack - y0}, [2]float64{0, yFront - y0})
	// -X face
	mdghAddQuad(bk,
		[3]float64{xL, y0, z0}, [3]float64{xL, y0, z1},
		[3]float64{xL, yFront, z1}, [3]float64{xL, yBack, z0},
		[3]float64{-1, 0, 0},
		[2]float64{0, 0}, [2]float64{z1 - z0, 0}, [2]float64{z1 - z0, yFront - y0}, [2]float64{0, yBack - y0})
	// Top sloped cap
	slopeDZ := z1 - z0
	slopeDY := yFront - yBack
	mdghAddQuad(bk,
		[3]float64{xL, yBack, z0}, [3]float64{xL, yFront, z1},
		[3]float64{xR, yFront, z1}, [3]float64{xR, yBack, z0},
		[3]float64{0, slopeDZ, -slopeDY},
		[2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
	// Bottom cap
	mdghAddQuad(bk,
		[3]float64{xL, y0, z0}, [3]float64{xR, y0, z0},
		[3]float64{xR, y0, z1}, [3]float64{xL, y0, z1},
		[3]float64{0, -1, 0},
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	// Front and back end caps
	mdghAddQuad(bk,
		[3]float64{xL, y0, z1}, [3]float64{xR, y0, z1},
		[3]float64{xR, yFront, z1}, [3]float64{xL, yFront, z1},
		[3]float64{0, 0, 1},
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	mdghAddQuad(bk,
		[3]float64{xR, y0, z0}, [3]float64{xL, y0, z0},
		[3]float64{xL, yBack, z0}, [3]float64{xR, yBack, z0},
		[3]float64{0, 0, -1},
		[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
}

func mdghAddGableRoofAlongZ(b *mdghBuilder, cx, eaveY, peakY, halfSpanX, z0, z1 float64, tiers int, rng *mdghRNG) {
	roofD := z1 - z0
	midZ := 0.5 * (z0 + z1)
	rise := peakY - eaveY
	slopeLen := math.Hypot(halfSpanX, rise)
	slopeAngle := math.Atan2(rise, halfSpanX)
	sheathT := 0.032

	for _, sideX := range []float64{-1, 1} {
		// Under-sheathing plank.
		midX := cx + sideX*halfSpanX*0.5
		midY := eaveY + rise*0.5
		mdghAddBox(b.buckets[mdghMatTrim], midX, midY-0.015, midZ, slopeLen, sheathT, roofD*0.98, 0, 0, -sideX*slopeAngle)

		// Layered shingle courses from eave to ridge.
		tierLen := slopeLen / float64(tiers)
		for t := 0; t < tiers; t++ {
			frac := (float64(t) + 0.5) / float64(tiers)
			tx := cx + sideX*halfSpanX*(1.0-frac)
			ty := eaveY + rise*frac + 0.016 + float64(t)*0.003 + (rng.Float64()-0.5)*0.002
			mdghAddBox(b.buckets[mdghMatRoof], tx, ty, midZ, tierLen*1.12, 0.026, roofD, 0, 0, -sideX*(slopeAngle-0.025))
		}
	}

	// Ridge cap beam along Z.
	mdghAddBox(b.buckets[mdghMatTrim], cx, peakY+0.028, midZ, 0.075, 0.065, roofD+0.04, 0, 0, 0)
}

func mdghAddGableRoofAlongX(b *mdghBuilder, cx, eaveY, peakY, halfSpanX, halfSpanZ float64, tiers int, rng *mdghRNG) {
	roofW := halfSpanX * 2
	rise := peakY - eaveY
	slopeLen := math.Hypot(halfSpanZ, rise)
	slopeAngle := math.Atan2(rise, halfSpanZ)
	sheathT := 0.032

	for _, sideZ := range []float64{-1, 1} {
		midZ := sideZ * halfSpanZ * 0.5
		midY := eaveY + rise*0.5
		mdghAddBox(b.buckets[mdghMatTrim], cx, midY-0.015, midZ, roofW*0.98, sheathT, slopeLen, sideZ*slopeAngle, 0, 0)

		tierLen := slopeLen / float64(tiers)
		for t := 0; t < tiers; t++ {
			frac := (float64(t) + 0.5) / float64(tiers)
			tz := sideZ * halfSpanZ * (1.0 - frac)
			ty := eaveY + rise*frac + 0.016 + float64(t)*0.003 + (rng.Float64()-0.5)*0.002
			mdghAddBox(b.buckets[mdghMatRoof], cx, ty, tz, roofW, 0.026, tierLen*1.12, sideZ*(slopeAngle-0.025), 0, 0)
		}
	}

	// Ridge cap beam along X.
	mdghAddBox(b.buckets[mdghMatTrim], cx, peakY+0.028, 0, roofW+0.04, 0.065, 0.075, 0, 0, 0)
}

func mdghAddGableTriangleZ(bk *mdghBucket, zCenter, baseY, peakY, halfW, thick float64) {
	z0 := zCenter - thick*0.5
	z1 := zCenter + thick*0.5
	a0, b0, c0 := [3]float64{-halfW, baseY, z0}, [3]float64{halfW, baseY, z0}, [3]float64{0, peakY, z0}
	a1, b1, c1 := [3]float64{-halfW, baseY, z1}, [3]float64{halfW, baseY, z1}, [3]float64{0, peakY, z1}

	mdghAddTri(bk, a1, b1, c1, [3]float64{0, 0, 1}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	mdghAddTri(bk, b0, a0, c0, [3]float64{0, 0, -1}, [2]float64{1, 0}, [2]float64{0, 0}, [2]float64{0.5, 1})
	mdghAddQuad(bk, a0, b0, b1, a1, [3]float64{0, -1, 0}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	// Left and right sloped edges.
	rise := peakY - baseY
	mdghAddQuad(bk, a1, c1, c0, a0, [3]float64{-rise, halfW, 0}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	mdghAddQuad(bk, b0, c0, c1, b1, [3]float64{rise, halfW, 0}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
}

func mdghAddGableTriangleX(bk *mdghBucket, xCenter, baseY, peakY, halfD, thick float64) {
	x0 := xCenter - thick*0.5
	x1 := xCenter + thick*0.5
	a0, b0, c0 := [3]float64{x0, baseY, -halfD}, [3]float64{x0, baseY, halfD}, [3]float64{x0, peakY, 0}
	a1, b1, c1 := [3]float64{x1, baseY, -halfD}, [3]float64{x1, baseY, halfD}, [3]float64{x1, peakY, 0}

	mdghAddTri(bk, a0, b0, c0, [3]float64{-1, 0, 0}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	mdghAddTri(bk, b1, a1, c1, [3]float64{1, 0, 0}, [2]float64{1, 0}, [2]float64{0, 0}, [2]float64{0.5, 1})
	mdghAddQuad(bk, a0, a1, b1, b0, [3]float64{0, -1, 0}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	rise := peakY - baseY
	mdghAddQuad(bk, a0, c0, c1, a1, [3]float64{0, halfD, -rise}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
	mdghAddQuad(bk, b1, c1, c0, b0, [3]float64{0, halfD, rise}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
}

func mdghAddSideWindowFrame(b *mdghBuilder, xFace, cy, cz, winW, winH, frameT, sideSign float64) {
	outD := 0.022
	cx := xFace + sideSign*outD*0.5
	// Outer perimeter frame.
	mdghAddBox(b.buckets[mdghMatTrim], cx, cy+winH*0.5, cz, outD, frameT, winW+frameT, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], cx+sideSign*0.006, cy-winH*0.5, cz, outD+0.012, frameT*1.1, winW+frameT*1.5, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], cx, cy, cz-winW*0.5, outD, winH, frameT, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], cx, cy, cz+winW*0.5, outD, winH, frameT, 0, 0, 0)
	// Cross mullions.
	mdghAddBox(b.buckets[mdghMatTrim], cx, cy, cz, outD*0.8, frameT*0.55, winW, 0, 0, 0)
	mdghAddBox(b.buckets[mdghMatTrim], cx, cy, cz, outD*0.8, winH, frameT*0.55, 0, 0, 0)
	// Recessed glass pane.
	mdghAddBox(b.buckets[mdghMatGlass], xFace+sideSign*0.004, cy, cz, 0.008, winH-frameT*0.5, winW-frameT*0.5, 0, 0, 0)
}

func mdghAddBonePlaque(bk *mdghBucket, cx, cy, cz, w, h, thick float64) {
	barW := w * 0.68
	barH := h * 0.48
	mdghAddBox(bk, cx, cy, cz, barW, barH, thick, 0, 0, 0)
	lobeR := h * 0.36
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			mdghAddCylinderZ(bk, cx+sx*barW*0.48, cy+sy*barH*0.45, cz-thick*0.5, cz+thick*0.5, lobeR, 10)
		}
	}
}

// mdghAddPetBowl emits a tapered circular pet food/water bowl with a hollow
// rim and a slightly mounded kibble/food fill inside.
func mdghAddPetBowl(b *mdghBuilder, cx, y0, cz, r, h float64) {
	segs := 14
	rBot := r * 1.08
	rTop := r * 0.88
	innerTop := rTop * 0.82
	innerBot := rBot * 0.72
	y1 := y0 + h

	// Outer tapered wall + inner cavity wall + rim lip + bottom base.
	mdghAddAnnularTaper(b.buckets[mdghMatBowl], cx, cz, y0, y1, innerBot, rBot, innerTop, rTop, segs)
	mdghAddDisc(b.buckets[mdghMatBowl], cx, y0, cz, rBot, segs, false)
	mdghAddDisc(b.buckets[mdghMatBowl], cx, y0+h*0.18, cz, innerBot, segs, true)

	// Kibble mound sitting inside the bowl.
	foodY := y0 + h*0.62
	mdghAddDisc(b.buckets[mdghMatFood], cx, foodY, cz, innerTop*0.92, segs, true)
	mdghAddCone(b.buckets[mdghMatFood], cx, foodY, cz, innerTop*0.86, h*0.30, segs)
}

// ---------------------------------------------------------------------------
// Primitive geometry builders (outward unit normals + clean UVs)
// ---------------------------------------------------------------------------

func mdghAddQuad(bk *mdghBucket, p0, p1, p2, p3, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	nx, ny, nz := mdghNormalize3(n[0], n[1], n[2])
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	if cx*nx+cy*ny+cz*nz < 0 {
		p1, p3 = p3, p1
		uv1, uv3 = uv3, uv1
	}

	base := uint32(len(bk.positions))
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	bk.normals = append(bk.normals, nv, nv, nv, nv)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2, base, base+2, base+3)
}

func mdghAddTri(bk *mdghBucket, p0, p1, p2, n [3]float64, uv0, uv1, uv2 [2]float64) {
	nx, ny, nz := mdghNormalize3(n[0], n[1], n[2])
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	if cx*nx+cy*ny+cz*nz < 0 {
		p1, p2 = p2, p1
		uv1, uv2 = uv2, uv1
	}

	base := uint32(len(bk.positions))
	nv := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	bk.positions = append(bk.positions,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	bk.normals = append(bk.normals, nv, nv, nv)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	bk.indices = append(bk.indices, base, base+1, base+2)
}

func mdghAddBox(bk *mdghBucket, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		p := mdghRotateXYZ([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{p[0] + cx, p[1] + cy, p[2] + cz}
	}
	xn := func(nx, ny, nz float64) [3]float64 {
		return mdghRotateXYZ([3]float64{nx, ny, nz}, rx, ry, rz)
	}

	mdghAddQuad(bk, xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), xn(1, 0, 0),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	mdghAddQuad(bk, xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), xn(-1, 0, 0),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	mdghAddQuad(bk, xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), xn(0, 1, 0),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	mdghAddQuad(bk, xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), xn(0, -1, 0),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	mdghAddQuad(bk, xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), xn(0, 0, 1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	mdghAddQuad(bk, xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), xn(0, 0, -1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
}

func mdghAddCylinderY(bk *mdghBucket, cx, y0, y1, cz, r0, r1 float64, segs int) {
	h := y1 - y0
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p00 := [3]float64{cx + c0*r0, y0, cz + s0*r0}
		p01 := [3]float64{cx + c1*r0, y0, cz + s1*r0}
		p10 := [3]float64{cx + c0*r1, y1, cz + s0*r1}
		p11 := [3]float64{cx + c1*r1, y1, cz + s1*r1}

		mdghAddQuad(bk, p00, p01, p11, p10, [3]float64{cm * h, r0 - r1, sm * h},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
	}
}

func mdghAddCylinderZ(bk *mdghBucket, cx, cy, z0, z1, r float64, segs int) {
	c0 := [3]float64{cx, cy, z0}
	c1 := [3]float64{cx, cy, z1}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		cos0, sin0 := math.Cos(a0), math.Sin(a0)
		cos1, sin1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p00 := [3]float64{cx + cos0*r, cy + sin0*r, z0}
		p01 := [3]float64{cx + cos1*r, cy + sin1*r, z0}
		p10 := [3]float64{cx + cos0*r, cy + sin0*r, z1}
		p11 := [3]float64{cx + cos1*r, cy + sin1*r, z1}

		mdghAddQuad(bk, p00, p01, p11, p10, [3]float64{math.Cos(midA), math.Sin(midA), 0},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		mdghAddTri(bk, c0, p01, p00, [3]float64{0, 0, -1}, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		mdghAddTri(bk, c1, p10, p11, [3]float64{0, 0, 1}, [2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

func mdghAddAnnularTaper(bk *mdghBucket, cx, cz, y0, y1, innerR0, outerR0, innerR1, outerR1 float64, segs int) {
	h := y1 - y0
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		o0b := [3]float64{cx + c0*outerR0, y0, cz + s0*outerR0}
		o1b := [3]float64{cx + c1*outerR0, y0, cz + s1*outerR0}
		o0t := [3]float64{cx + c0*outerR1, y1, cz + s0*outerR1}
		o1t := [3]float64{cx + c1*outerR1, y1, cz + s1*outerR1}

		i0b := [3]float64{cx + c0*innerR0, y0, cz + s0*innerR0}
		i1b := [3]float64{cx + c1*innerR0, y0, cz + s1*innerR0}
		i0t := [3]float64{cx + c0*innerR1, y1, cz + s0*innerR1}
		i1t := [3]float64{cx + c1*innerR1, y1, cz + s1*innerR1}

		mdghAddQuad(bk, o0b, o1b, o1t, o0t, [3]float64{cm * h, outerR0 - outerR1, sm * h},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		mdghAddQuad(bk, i1b, i0b, i0t, i1t, [3]float64{-cm * h, innerR1 - innerR0, -sm * h},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		mdghAddQuad(bk, i0t, o0t, o1t, i1t, [3]float64{0, 1, 0},
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
}

func mdghAddDisc(bk *mdghBucket, cx, y, cz, r float64, segs int, up bool) {
	center := [3]float64{cx, y, cz}
	n := [3]float64{0, -1, 0}
	if up {
		n = [3]float64{0, 1, 0}
	}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		p0 := [3]float64{cx + math.Cos(a0)*r, y, cz + math.Sin(a0)*r}
		p1 := [3]float64{cx + math.Cos(a1)*r, y, cz + math.Sin(a1)*r}
		uv0 := [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}
		uv1 := [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}
		mdghAddTri(bk, center, p0, p1, n, [2]float64{0.5, 0.5}, uv0, uv1)
	}
}

func mdghAddCone(bk *mdghBucket, cx, y0, cz, r, h float64, segs int) {
	apex := [3]float64{cx, y0 + h, cz}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		midA := 0.5 * (a0 + a1)
		p0 := [3]float64{cx + math.Cos(a0)*r, y0, cz + math.Sin(a0)*r}
		p1 := [3]float64{cx + math.Cos(a1)*r, y0, cz + math.Sin(a1)*r}
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		mdghAddTri(bk, p0, p1, apex, [3]float64{math.Cos(midA) * h, r, math.Sin(midA) * h},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{0.5 * (u0 + u1), 1})
	}
}

func mdghAddStrut(bk *mdghBucket, p0, p1 [3]float64, r float64, segs int) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	var up [3]float64
	if math.Abs(ay) < 0.9 {
		up = [3]float64{0, 1, 0}
	} else {
		up = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mdghNormalize3(
		up[1]*az-up[2]*ay,
		up[2]*ax-up[0]*az,
		up[0]*ay-up[1]*ax,
	)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		o0 := [3]float64{(c0*ux + s0*vx) * r, (c0*uy + s0*vy) * r, (c0*uz + s0*vz) * r}
		o1 := [3]float64{(c1*ux + s1*vx) * r, (c1*uy + s1*vy) * r, (c1*uz + s1*vz) * r}
		nm := [3]float64{cm*ux + sm*vx, cm*uy + sm*vy, cm*uz + sm*vz}

		q00 := [3]float64{p0[0] + o0[0], p0[1] + o0[1], p0[2] + o0[2]}
		q01 := [3]float64{p0[0] + o1[0], p0[1] + o1[1], p0[2] + o1[2]}
		q10 := [3]float64{p1[0] + o0[0], p1[1] + o0[1], p1[2] + o0[2]}
		q11 := [3]float64{p1[0] + o1[0], p1[1] + o1[1], p1[2] + o1[2]}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		mdghAddQuad(bk, q00, q01, q11, q10, nm,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		mdghAddTri(bk, p0, q01, q00, [3]float64{-ax, -ay, -az}, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		mdghAddTri(bk, p1, q10, q11, [3]float64{ax, ay, az}, [2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

// ---------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mdghRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mdghNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mdghCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mdghCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdghCleanZero(v[0]), mdghCleanZero(v[1]), mdghCleanZero(v[2])}
}

func mdghClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mdghIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

type mdghRNG struct {
	state uint64
}

func mdghNewRNG(seed int64) *mdghRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdghRNG{state: s}
}

func (r *mdghRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdghRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mdghParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mdghSRGBToLinear(float64(r) / 255.0),
		mdghSRGBToLinear(float64(g) / 255.0),
		mdghSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mdghSRGBToLinear(c float64) float64 {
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

func mdghWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshdoghouse-*.tmp")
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
