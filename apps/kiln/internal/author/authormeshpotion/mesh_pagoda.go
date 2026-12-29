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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mpgdDefaultStyle  = "japanese"
	mpgdDefaultWidth  = 6.0
	mpgdDefaultHeight = 16.0

	mpgdStoneDefaultWidth  = 1.6
	mpgdStoneDefaultHeight = 3.6

	mpgdMinTiers  = 2
	mpgdMaxTiers  = 7
	mpgdMinWidth  = 0.5
	mpgdMaxWidth  = 40.0
	mpgdMinHeight = 1.0
	mpgdMaxHeight = 80.0
)

// MeshPagodaOptions configures BuildMeshPagoda and WriteMeshPagodaGLB for
// procedural East-Asian multi-tier pagodas, Chinese octagonal towers, feudal
// castle keeps, carved stone stupas, and shrine bell pavilions.
type MeshPagodaOptions struct {
	// Style selects the architectural archetype:
	// japanese, chinese, castle, stone, or belltower (default "japanese").
	Style string
	// Tiers is the number of stacked roof tiers (range [2, 7]; 0 uses style
	// default: 5 for japanese/chinese, 3 for castle/stone, 2 for belltower).
	Tiers int
	// Width is the base footprint width in meters (range [0.5, 40.0]; 0 uses
	// style default: 6.0, or 1.6 for stone).
	Width float64
	// Height is the total height including spire finial in meters (range [1.0, 80.0];
	// 0 uses style default: 16.0, or 3.6 for stone).
	Height float64
	// Lit illuminates warm glowing shoji paper window panels on each tier (default true).
	Lit bool
	// WallColor overrides the chamber/plaster/stone wall base color in #RRGGBB hex.
	WallColor string
	// RoofColor overrides the glazed roof tile base color in #RRGGBB hex.
	RoofColor string
	// TrimColor overrides the pillar, bracket, railing, and ridge trim color in #RRGGBB hex.
	TrimColor string
}

// DefaultMeshPagodaOptions returns the default options for BuildMeshPagoda and WriteMeshPagodaGLB.
func DefaultMeshPagodaOptions() MeshPagodaOptions {
	return MeshPagodaOptions{
		Style: mpgdDefaultStyle,
		Lit:   true,
	}
}

// MeshPagodaStyleDefaultTiers returns the default tier count for a given pagoda style.
func MeshPagodaStyleDefaultTiers(style string) int {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "castle", "stone":
		return 3
	case "belltower":
		return 2
	default: // japanese, chinese
		return 5
	}
}

// MeshPagodaStyleDefaultDimensions returns the default (width, height) in meters for a given style.
func MeshPagodaStyleDefaultDimensions(style string) (width, height float64) {
	if strings.ToLower(strings.TrimSpace(style)) == "stone" {
		return mpgdStoneDefaultWidth, mpgdStoneDefaultHeight
	}
	return mpgdDefaultWidth, mpgdDefaultHeight
}

// MeshPagodaReport summarizes a BuildMeshPagoda or WriteMeshPagodaGLB run.
type MeshPagodaReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Tiers     int        `json:"tiers"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Lit       bool       `json:"lit"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mpgdNormalizedOpts struct {
	style     string
	tiers     int
	width     float64
	height    float64
	lit       bool
	wallColor [3]float64
	roofColor [3]float64
	trimColor [3]float64
}

func mpgdStyleDefaultColors(style string) (wallHex, roofHex, trimHex string) {
	switch style {
	case "chinese":
		return "#d9c8b4", "#234d42", "#a8201a"
	case "castle":
		return "#f0ece4", "#252b33", "#332924"
	case "stone":
		return "#9a9890", "#7d7b74", "#88867e"
	case "belltower":
		return "#6e4b30", "#2a3038", "#a62c20"
	default: // japanese
		return "#e8e0d0", "#2c333b", "#b8291e"
	}
}

func mpgdNormalizeOptions(opts MeshPagodaOptions) (mpgdNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mpgdDefaultStyle
	}
	switch style {
	case "japanese", "chinese", "castle", "stone", "belltower":
	default:
		return mpgdNormalizedOpts{}, fmt.Errorf("gen mesh pagoda: style must be japanese, chinese, castle, stone, or belltower, got %q", opts.Style)
	}

	tiers := opts.Tiers
	if tiers == 0 {
		tiers = MeshPagodaStyleDefaultTiers(style)
	}
	if tiers < mpgdMinTiers || tiers > mpgdMaxTiers {
		return mpgdNormalizedOpts{}, fmt.Errorf("gen mesh pagoda: tiers must be in [%d, %d], got %d", mpgdMinTiers, mpgdMaxTiers, tiers)
	}

	defW, defH := MeshPagodaStyleDefaultDimensions(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	if !mpgdIsFinite(width) || width < mpgdMinWidth || width > mpgdMaxWidth {
		return mpgdNormalizedOpts{}, fmt.Errorf("gen mesh pagoda: width must be finite and in [%v, %v], got %v", mpgdMinWidth, mpgdMaxWidth, width)
	}

	height := opts.Height
	if height == 0 {
		height = defH
	}
	if !mpgdIsFinite(height) || height < mpgdMinHeight || height > mpgdMaxHeight {
		return mpgdNormalizedOpts{}, fmt.Errorf("gen mesh pagoda: height must be finite and in [%v, %v], got %v", mpgdMinHeight, mpgdMaxHeight, height)
	}

	defWall, defRoof, defTrim := mpgdStyleDefaultColors(style)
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

	wallCol, err := mpgdParseHexRGBLinear(wallHex)
	if err != nil {
		return mpgdNormalizedOpts{}, diag.Usagef("-wall-color: %v", err)
	}
	roofCol, err := mpgdParseHexRGBLinear(roofHex)
	if err != nil {
		return mpgdNormalizedOpts{}, diag.Usagef("-roof-color: %v", err)
	}
	trimCol, err := mpgdParseHexRGBLinear(trimHex)
	if err != nil {
		return mpgdNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	return mpgdNormalizedOpts{
		style:     style,
		tiers:     tiers,
		width:     width,
		height:    height,
		lit:       opts.Lit,
		wallColor: wallCol,
		roofColor: roofCol,
		trimColor: trimCol,
	}, nil
}

// BuildMeshPagoda procedurally constructs a multi-material East-Asian pagoda or
// landmark tower as a scenemodel.Built.
func BuildMeshPagoda(opts MeshPagodaOptions) (*scenemodel.Built, MeshPagodaReport, error) {
	cfg, err := mpgdNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPagodaReport{}, err
	}

	b := mpgdNewBuilder(cfg)
	switch cfg.style {
	case "japanese":
		mpgdBuildJapanese(b, cfg)
	case "chinese":
		mpgdBuildChinese(b, cfg)
	case "castle":
		mpgdBuildCastle(b, cfg)
	case "stone":
		mpgdBuildStone(b, cfg)
	case "belltower":
		mpgdBuildBelltower(b, cfg)
	}

	return b.Finalize(cfg)
}

// WriteMeshPagodaGLB generates a procedural pagoda GLB and writes it atomically to outPath.
func WriteMeshPagodaGLB(outPath string, opts MeshPagodaOptions) (MeshPagodaReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPagodaReport{}, errors.New("gen mesh pagoda: output path is required")
	}

	built, rep, err := BuildMeshPagoda(opts)
	if err != nil {
		return MeshPagodaReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPagodaReport{}, fmt.Errorf("gen mesh pagoda: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPagodaReport{}, fmt.Errorf("gen mesh pagoda: mkdir: %w", err)
	}
	if err := mpgdWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPagodaReport{}, fmt.Errorf("gen mesh pagoda: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mpgdMatSlot int

const (
	mpgdMatStone mpgdMatSlot = iota
	mpgdMatWall
	mpgdMatRoof
	mpgdMatTrim
	mpgdMatBronze
	mpgdMatShoji
	mpgdMatDark
	mpgdMatCount
)

type mpgdBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mpgdBuilder struct {
	buckets [mpgdMatCount]*mpgdBucket
}

func mpgdNewBuilder(cfg mpgdNormalizedOpts) *mpgdBuilder {
	stoneCol := [3]float64{
		mpgdSRGBToLinear(0.52),
		mpgdSRGBToLinear(0.51),
		mpgdSRGBToLinear(0.48),
	}
	if cfg.style == "castle" {
		stoneCol = [3]float64{
			mpgdSRGBToLinear(0.46),
			mpgdSRGBToLinear(0.45),
			mpgdSRGBToLinear(0.43),
		}
	} else if cfg.style == "stone" {
		stoneCol = cfg.wallColor
	}

	bronzeCol := [3]float64{
		mpgdSRGBToLinear(0.42),
		mpgdSRGBToLinear(0.34),
		mpgdSRGBToLinear(0.20),
	}
	bronzeRough := float32(0.34)
	if cfg.style == "castle" {
		// Gilded gold shachihoko finials.
		bronzeCol = [3]float64{
			mpgdSRGBToLinear(0.88),
			mpgdSRGBToLinear(0.70),
			mpgdSRGBToLinear(0.22),
		}
		bronzeRough = 0.24
	} else if cfg.style == "belltower" {
		// Patinated dark temple bronze bell.
		bronzeCol = [3]float64{
			mpgdSRGBToLinear(0.24),
			mpgdSRGBToLinear(0.28),
			mpgdSRGBToLinear(0.23),
		}
		bronzeRough = 0.38
	}

	roofRough := float32(0.42)
	roofMetal := float32(0.08)
	if cfg.style == "stone" {
		roofRough = 0.86
		roofMetal = 0.0
	}

	shojiCol := [3]float64{
		mpgdSRGBToLinear(0.86),
		mpgdSRGBToLinear(0.82),
		mpgdSRGBToLinear(0.72),
	}
	shojiEmissive := math3d.Vec3{}
	shojiRough := float32(0.82)
	if cfg.lit {
		shojiCol = [3]float64{
			mpgdSRGBToLinear(0.98),
			mpgdSRGBToLinear(0.86),
			mpgdSRGBToLinear(0.58),
		}
		shojiEmissive = math3d.Vec3{X: 1.35, Y: 0.90, Z: 0.40}
		shojiRough = 0.65
	}

	darkCol := [3]float64{
		mpgdSRGBToLinear(0.11),
		mpgdSRGBToLinear(0.09),
		mpgdSRGBToLinear(0.08),
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32, emissive math3d.Vec3) *mpgdBucket {
		return &mpgdBucket{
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
				Emissive:  emissive,
			},
		}
	}

	b := &mpgdBuilder{}
	b.buckets[mpgdMatStone] = makeBucket("pagoda_stone", stoneCol, 0.88, 0.0, math3d.Vec3{})
	b.buckets[mpgdMatWall] = makeBucket("pagoda_wall", cfg.wallColor, 0.80, 0.0, math3d.Vec3{})
	b.buckets[mpgdMatRoof] = makeBucket("pagoda_roof", cfg.roofColor, roofRough, roofMetal, math3d.Vec3{})
	b.buckets[mpgdMatTrim] = makeBucket("pagoda_trim", cfg.trimColor, 0.55, 0.04, math3d.Vec3{})
	b.buckets[mpgdMatBronze] = makeBucket("pagoda_bronze", bronzeCol, bronzeRough, 0.86, math3d.Vec3{})
	b.buckets[mpgdMatShoji] = makeBucket("pagoda_shoji", shojiCol, shojiRough, 0.0, shojiEmissive)
	b.buckets[mpgdMatDark] = makeBucket("pagoda_dark", darkCol, 0.88, 0.0, math3d.Vec3{})
	return b
}

func (b *mpgdBuilder) Finalize(cfg mpgdNormalizedOpts) (*scenemodel.Built, MeshPagodaReport, error) {
	// Ground all geometry so the minimum Y across all buckets is exactly 0.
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
		return nil, MeshPagodaReport{}, errors.New("gen mesh pagoda: generated empty geometry")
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
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.positions,
				Normals:   bk.normals,
				UVs:       bk.uvs,
				Indices:   bk.indices,
			}),
			MeshID:     idx,
			MaterialID: idx,
			Material:   bk.material,
		})
		matNames = append(matNames, bk.name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(bk.indices) / 3
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pagoda")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPagodaReport{}, fmt.Errorf("gen mesh pagoda: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pagoda": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pagoda",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshPagodaReport{
		Style:     cfg.style,
		Tiers:     cfg.tiers,
		Width:     cfg.width,
		Height:    cfg.height,
		Lit:       cfg.lit,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: mpgdCleanVec3(bMin),
		BoundsMax: mpgdCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Japanese Gojunoto (Square Multi-Tier Wooden Temple Pagoda)
// ---------------------------------------------------------------------------

func mpgdBuildJapanese(b *mpgdBuilder, cfg mpgdNormalizedOpts) {
	w := cfg.width
	h := cfg.height
	tiers := cfg.tiers

	// Vertical budget: stone plinth (10%), stacked tiers (68%), bronze sorin spire (22%).
	plinthH := h * 0.10
	spireH := h * 0.22
	stackH := h - plinthH - spireH

	// 2-stepped stone foundation plinth (kidan) with front entrance stairs.
	b.AddFrustumBox(mpgdMatStone, 0, 0, 0, w, w, w*0.95, w*0.95, plinthH*0.58)
	b.AddBox(mpgdMatStone, 0, plinthH*0.58, 0, w*0.88, plinthH*0.42, w*0.88)
	// Front stone staircase (+Z side).
	mpgdAddStairs(b, mpgdMatStone, 0, 0, w*0.47, w*0.28, plinthH, w*0.18, 4)

	// Distribute stackH across tiers with gentle upward tapering.
	tierWeights := make([]float64, tiers)
	weightSum := 0.0
	for i := 0; i < tiers; i++ {
		wt := 1.0 - 0.08*float64(i)/float64(mpgdMaxInt(tiers-1, 1))
		tierWeights[i] = wt
		weightSum += wt
	}

	yCur := plinthH
	baseCoreW := w * 0.64
	topCoreW := baseCoreW

	for i := 0; i < tiers; i++ {
		tFrac := float64(i) / float64(mpgdMaxInt(tiers-1, 1))
		tH := stackH * (tierWeights[i] / weightSum)
		coreW := baseCoreW * (1.0 - 0.34*tFrac)
		topCoreW = coreW
		wallH := tH * 0.62
		roofH := tH * 0.50 // overlaps upper part of wall slightly for deep eave shadow

		// Timber deck / floor band beneath tier.
		deckW := coreW * 1.18
		deckH := tH * 0.07
		b.AddBox(mpgdMatTrim, 0, yCur, 0, deckW, deckH, deckW)

		// Plaster chamber core.
		wallY := yCur + deckH
		b.AddBox(mpgdMatWall, 0, wallY, 0, coreW, wallH, coreW)

		// Perimeter balcony railing on each tier.
		railH := wallH * 0.34
		mpgdAddSquareRailing(b, mpgdMatTrim, 0, wallY, 0, deckW*0.49, railH)

		// Crimson structural corner and intermediate pillars on all 4 sides.
		pillarR := coreW * 0.045
		halfC := coreW * 0.50
		pillarOffsets := []float64{-halfC, -halfC * 0.34, halfC * 0.34, halfC}
		for _, ox := range pillarOffsets {
			b.addPolygonPrism(mpgdMatTrim, ox, wallY, halfC, pillarR, pillarR, wallH, 8, 0, true)
			b.addPolygonPrism(mpgdMatTrim, ox, wallY, -halfC, pillarR, pillarR, wallH, 8, 0, true)
		}
		for _, oz := range []float64{-halfC * 0.34, halfC * 0.34} {
			b.addPolygonPrism(mpgdMatTrim, halfC, wallY, oz, pillarR, pillarR, wallH, 8, 0, true)
			b.addPolygonPrism(mpgdMatTrim, -halfC, wallY, oz, pillarR, pillarR, wallH, 8, 0, true)
		}

		// Under-eave bracket cornice (tokyō / dougong stepped beam ring).
		corniceY := wallY + wallH - tH*0.10
		b.AddBox(mpgdMatTrim, 0, corniceY, 0, coreW*1.08, tH*0.06, coreW*1.08)
		b.AddBox(mpgdMatTrim, 0, corniceY+tH*0.06, 0, coreW*1.16, tH*0.05, coreW*1.16)

		// Shoji window panels on all 4 faces (ground tier front has a dark temple doorway).
		winW := coreW * 0.36
		winH := wallH * 0.56
		winY := wallY + wallH*0.22
		for face := 0; face < 4; face++ {
			angle := math.Pi*0.5 + float64(face)*math.Pi*0.5
			if i == 0 && face == 0 {
				// Front recessed temple doorway (+Z).
				mpgdAddDoorway(b, mpgdMatDark, mpgdMatTrim, 0, wallY, halfC, coreW*0.30, wallH*0.76, coreW*0.04, 0)
			} else {
				mpgdAddShojiPanel(b, mpgdMatShoji, mpgdMatTrim, halfC, winY, winW, winH, coreW*0.03, angle)
			}
		}

		// Wide upturned flared curved tiled roof (4-sided).
		roofY := wallY + wallH - tH*0.12
		innerR := coreW * 0.50 * math.Sqrt2
		outerHalf := coreW * 0.92
		outerR := outerHalf * math.Sqrt2
		flareUp := roofH * 0.34
		if i == tiers-1 {
			// Top roof converges to a smaller apex cap for the bronze spire.
			innerR = coreW * 0.16 * math.Sqrt2
		}
		mpgdAddCurvedPagodaRoof(b, mpgdMatRoof, mpgdMatTrim, mpgdMatDark, 0, roofY, 0, innerR, outerR, roofH, flareUp, 4, math.Pi/4)

		yCur += tH
	}

	// Crown top roof with bronze ringed spire finial (sorin) reaching exact cfg.height.
	spireBaseY := yCur - (stackH/float64(tiers))*0.06
	actualSpireH := h - spireBaseY
	if actualSpireH < spireH*0.6 {
		actualSpireH = spireH * 0.6
	}
	mpgdAddSorinSpire(b, mpgdMatBronze, 0, spireBaseY, 0, actualSpireH, topCoreW*0.18)
}

// ---------------------------------------------------------------------------
// Style 2: Chinese Octagonal Buddhist / Wuxia Tower Pagoda
// ---------------------------------------------------------------------------

func mpgdBuildChinese(b *mpgdBuilder, cfg mpgdNormalizedOpts) {
	w := cfg.width
	h := cfg.height
	tiers := cfg.tiers
	const sides = 8
	const angleOff = math.Pi / 8.0

	plinthH := h * 0.09
	finialH := h * 0.15
	stackH := h - plinthH - finialH

	baseR := w * 0.50

	// 2-tier octagonal stone terrace base + front stone steps.
	b.addPolygonPrism(mpgdMatStone, 0, 0, 0, baseR, baseR*0.96, plinthH*0.55, sides, angleOff, true)
	b.addPolygonPrism(mpgdMatStone, 0, plinthH*0.55, 0, baseR*0.90, baseR*0.88, plinthH*0.45, sides, angleOff, true)
	mpgdAddStairs(b, mpgdMatStone, 0, 0, baseR*0.88, w*0.24, plinthH, w*0.16, 4)

	yCur := plinthH
	startCoreR := baseR * 0.72
	lastCoreR := startCoreR

	for i := 0; i < tiers; i++ {
		tFrac := float64(i) / float64(mpgdMaxInt(tiers-1, 1))
		tH := stackH / float64(tiers)
		coreR := startCoreR * (1.0 - 0.36*tFrac)
		lastCoreR = coreR
		wallH := tH * 0.64
		roofH := tH * 0.48

		// Octagonal balcony floor ring.
		balcR := coreR * 1.14
		deckH := tH * 0.06
		b.addPolygonPrism(mpgdMatTrim, 0, yCur, 0, balcR, balcR, deckH, sides, angleOff, true)

		// Octagonal chamber wall.
		wallY := yCur + deckH
		b.addPolygonPrism(mpgdMatWall, 0, wallY, 0, coreR, coreR*0.98, wallH, sides, angleOff, true)

		// 8 crimson corner columns around the octagon.
		colR := coreR * 0.06
		for s := 0; s < sides; s++ {
			a := angleOff + float64(s)*2*math.Pi/float64(sides)
			cx := coreR * math.Cos(a)
			cz := coreR * math.Sin(a)
			b.addPolygonPrism(mpgdMatTrim, cx, wallY, cz, colR, colR, wallH, 8, 0, true)
		}

		// Bracket cornice band.
		b.addPolygonPrism(mpgdMatTrim, 0, wallY+wallH-tH*0.09, 0, coreR*1.04, coreR*1.12, tH*0.09, sides, angleOff, true)

		// Face distance (apothem) for windows and arched doorway.
		apothem := coreR * math.Cos(math.Pi/float64(sides))
		faceW := 2.0 * coreR * math.Sin(math.Pi/float64(sides))

		for s := 0; s < sides; s++ {
			// Face normal angle points perpendicular to edge s.
			faceAngle := angleOff + (float64(s)+0.5)*2*math.Pi/float64(sides)
			// Find the face closest to +Z (sin(faceAngle) ≈ 1) for the ground arched doorway.
			if i == 0 && math.Sin(faceAngle) > 0.92 {
				mpgdAddArchedDoorway(b, mpgdMatDark, mpgdMatTrim, apothem, wallY, faceW*0.58, wallH*0.78, coreR*0.05, faceAngle)
			} else if s%2 == 0 || i == 0 {
				mpgdAddShojiPanel(b, mpgdMatShoji, mpgdMatTrim, apothem, wallY+wallH*0.24, faceW*0.46, wallH*0.50, coreR*0.03, faceAngle)
			}
		}

		// Octagonal upturned curved glazed-tile roof.
		roofY := wallY + wallH - tH*0.10
		innerR := coreR * 0.96
		outerR := coreR * 1.48
		flareUp := roofH * 0.42
		if i == tiers-1 {
			innerR = coreR * 0.22
		}
		mpgdAddCurvedPagodaRoof(b, mpgdMatRoof, mpgdMatTrim, mpgdMatDark, 0, roofY, 0, innerR, outerR, roofH, flareUp, sides, angleOff)

		// Tiny hanging bronze wind-bells beneath the 8 upturned eave corners.
		bellR := coreR * 0.032
		bellH := tH * 0.08
		for s := 0; s < sides; s++ {
			a := angleOff + float64(s)*2*math.Pi/float64(sides)
			bx := outerR * 1.04 * math.Cos(a)
			bz := outerR * 1.04 * math.Sin(a)
			by := roofY + flareUp*0.85 - bellH
			b.addPolygonPrism(mpgdMatBronze, bx, by, bz, bellR*1.2, bellR*0.5, bellH, 6, 0, true)
		}

		yCur += tH
	}

	// Octagonal capstone & bronze lotus finial reaching exact cfg.height.
	finialBaseY := yCur - (stackH/float64(tiers))*0.06
	actualFinialH := h - finialBaseY
	if actualFinialH < finialH*0.6 {
		actualFinialH = finialH * 0.6
	}
	mpgdAddLotusFinial(b, mpgdMatBronze, 0, finialBaseY, 0, actualFinialH, lastCoreR*0.26)
}

// ---------------------------------------------------------------------------
// Style 3: Castle Keep (Feudal Japanese Tenshu on Battered Ishigaki Base)
// ---------------------------------------------------------------------------

func mpgdBuildCastle(b *mpgdBuilder, cfg mpgdNormalizedOpts) {
	w := cfg.width
	h := cfg.height
	tiers := cfg.tiers

	// Massive battered sloping stone fortress base (ishigaki): 28% of total height.
	baseH := h * 0.28
	finialH := h * 0.08
	stackH := h - baseH - finialH

	// Slightly rectangular keep footprint (wider in X than Z for classic tenshu silhouette).
	baseWX := w
	baseWZ := w * 0.86
	topBaseWX := w * 0.78
	topBaseWZ := w * 0.66

	// Curved/battered 2-stage stone fortress base (ishigaki).
	midWX := baseWX*0.44 + topBaseWX*0.56
	midWZ := baseWZ*0.44 + topBaseWZ*0.56
	b.AddFrustumBox(mpgdMatStone, 0, 0, 0, baseWX, baseWZ, midWX, midWZ, baseH*0.52)
	b.AddFrustumBox(mpgdMatStone, 0, baseH*0.52, 0, midWX, midWZ, topBaseWX, topBaseWZ, baseH*0.48)

	// Stone parapet coping along top of ishigaki.
	b.AddBox(mpgdMatStone, 0, baseH, 0, topBaseWX*1.03, baseH*0.04, topBaseWZ*1.03)
	// Entrance stone steps on +Z face.
	mpgdAddStairs(b, mpgdMatStone, 0, 0, baseWZ*0.48, w*0.26, baseH*0.52, w*0.18, 5)

	yCur := baseH + baseH*0.04
	lastWX := topBaseWX * 0.90
	lastWZ := topBaseWZ * 0.90

	for i := 0; i < tiers; i++ {
		tFrac := float64(i) / float64(mpgdMaxInt(tiers-1, 1))
		tH := stackH / float64(tiers)
		wx := topBaseWX * 0.92 * (1.0 - 0.38*tFrac)
		wz := topBaseWZ * 0.92 * (1.0 - 0.38*tFrac)
		lastWX, lastWZ = wx, wz

		wallH := tH * 0.64
		roofH := tH * 0.48

		// Crisp white shikkui plaster castle story.
		b.AddBox(mpgdMatWall, 0, yCur, 0, wx, wallH, wz)

		// Dark charred timber horizontal sill & lintel bands.
		bandH := wallH * 0.08
		b.AddBox(mpgdMatTrim, 0, yCur, 0, wx*1.02, bandH, wz*1.02)
		b.AddBox(mpgdMatTrim, 0, yCur+wallH-bandH, 0, wx*1.03, bandH, wz*1.03)

		// Castle barred shoji windows along X and Z faces.
		winH := wallH * 0.38
		winY := yCur + wallH*0.34
		winW := wx * 0.18
		for _, sx := range []float64{-wx * 0.24, 0, wx * 0.24} {
			mpgdAddBoxWindow(b, mpgdMatShoji, mpgdMatTrim, sx, winY, wz*0.50, winW, winH, wx*0.025, true)
			mpgdAddBoxWindow(b, mpgdMatShoji, mpgdMatTrim, sx, winY, -wz*0.50, winW, winH, wx*0.025, true)
		}
		for _, sz := range []float64{-wz * 0.22, wz * 0.22} {
			mpgdAddBoxWindow(b, mpgdMatShoji, mpgdMatTrim, wx*0.50, winY, sz, wz*0.20, winH, wx*0.025, false)
			mpgdAddBoxWindow(b, mpgdMatShoji, mpgdMatTrim, -wx*0.50, winY, sz, wz*0.20, winH, wx*0.025, false)
		}

		// Dark tiled hip-and-gable roof.
		roofY := yCur + wallH - tH*0.10
		eaveWX := wx * 1.44
		eaveWZ := wz * 1.48
		if i == tiers-1 {
			// Top tenshu hip-and-gable (irimoya) roof with ridge beam and golden shachihoko finials.
			mpgdAddCastleTopRoof(b, mpgdMatRoof, mpgdMatTrim, mpgdMatWall, mpgdMatDark, 0, roofY, 0, wx, wz, eaveWX, eaveWZ, roofH)
		} else {
			// Skirt eave roof around the story with decorative triangular chidori-hafu gable dormers.
			mpgdAddRectCurvedRoof(b, mpgdMatRoof, mpgdMatTrim, mpgdMatDark, 0, roofY, 0, wx*0.92, wz*0.92, eaveWX, eaveWZ, roofH, roofH*0.24)
			// Front and back triangular gable dormers (chidori-hafu).
			mpgdAddGableDormer(b, mpgdMatRoof, mpgdMatWall, mpgdMatTrim, 0, roofY+roofH*0.18, eaveWZ*0.36, wx*0.34, roofH*0.72, wz*0.26, 1)
			mpgdAddGableDormer(b, mpgdMatRoof, mpgdMatWall, mpgdMatTrim, 0, roofY+roofH*0.18, -eaveWZ*0.36, wx*0.34, roofH*0.72, wz*0.26, -1)
		}

		yCur += tH
	}

	// Twin golden shachihoko finials on the top ridge beam reaching cfg.height.
	ridgeY := yCur + (stackH/float64(tiers))*0.05
	ridgeLen := lastWX * 0.72
	shachiH := h - ridgeY
	if shachiH < finialH*0.6 {
		shachiH = finialH * 0.6
	}
	shachiW := lastWZ * 0.14
	for _, sign := range []float64{-1, 1} {
		sx := sign * ridgeLen * 0.44
		// Curved golden dolphin/carp-tail silhouette built from stacked tapered segments.
		b.AddFrustumBox(mpgdMatBronze, sx, ridgeY, 0, shachiW, shachiW*0.8, shachiW*0.72, shachiW*0.65, shachiH*0.55)
		b.AddFrustumBox(mpgdMatBronze, sx+sign*shachiW*0.18, ridgeY+shachiH*0.55, 0, shachiW*0.68, shachiW*0.58, shachiW*0.30, shachiW*0.28, shachiH*0.45)
	}
}

// ---------------------------------------------------------------------------
// Style 4: Stone Stupa Pagoda (Carved Granite Garden/Shrine Tahoto)
// ---------------------------------------------------------------------------

func mpgdBuildStone(b *mpgdBuilder, cfg mpgdNormalizedOpts) {
	w := cfg.width
	h := cfg.height
	tiers := cfg.tiers

	// Stepped granite pedestal (22%), carved stone tiers (60%), lotus finial (18%).
	baseH := h * 0.22
	finialH := h * 0.18
	stackH := h - baseH - finialH

	// 2-step carved granite pedestal + central engraved shaft.
	b.AddBox(mpgdMatStone, 0, 0, 0, w, baseH*0.38, w)
	b.AddFrustumBox(mpgdMatStone, 0, baseH*0.38, 0, w*0.82, w*0.82, w*0.66, w*0.66, baseH*0.34)
	b.AddBox(mpgdMatTrim, 0, baseH*0.72, 0, w*0.62, baseH*0.28, w*0.62)

	yCur := baseH
	baseCoreW := w * 0.50
	lastCoreW := baseCoreW

	for i := 0; i < tiers; i++ {
		tFrac := float64(i) / float64(mpgdMaxInt(tiers-1, 1))
		tH := stackH / float64(tiers)
		coreW := baseCoreW * (1.0 - 0.32*tFrac)
		lastCoreW = coreW

		bodyH := tH * 0.56
		capH := tH * 0.44

		// Carved square granite tier shaft.
		b.AddBox(mpgdMatWall, 0, yCur, 0, coreW, bodyH, coreW)

		// Recessed stone lantern / niche panels on all 4 faces.
		nicheMat := mpgdMatDark
		if cfg.lit {
			nicheMat = mpgdMatShoji
		}
		for face := 0; face < 4; face++ {
			angle := float64(face) * math.Pi * 0.5
			mpgdAddShojiPanel(b, nicheMat, mpgdMatTrim, coreW*0.50, yCur+bodyH*0.22, coreW*0.42, bodyH*0.56, coreW*0.04, angle)
		}

		// Thick carved stone overhanging eave slab (kasa) with gentle upturned corners.
		capY := yCur + bodyH - tH*0.04
		innerR := coreW * 0.48 * math.Sqrt2
		outerR := coreW * 0.88 * math.Sqrt2
		if i == tiers-1 {
			innerR = coreW * 0.24 * math.Sqrt2
		}
		mpgdAddCurvedPagodaRoof(b, mpgdMatRoof, mpgdMatTrim, mpgdMatStone, 0, capY, 0, innerR, outerR, capH, capH*0.22, 4, math.Pi/4)

		yCur += tH
	}

	// Carved granite lotus bud finial (hoju) reaching cfg.height.
	finialBaseY := yCur - (stackH/float64(tiers))*0.04
	actualFinialH := h - finialBaseY
	if actualFinialH < finialH*0.6 {
		actualFinialH = finialH * 0.6
	}
	mpgdAddLotusFinial(b, mpgdMatTrim, 0, finialBaseY, 0, actualFinialH, lastCoreW*0.30)
}

// ---------------------------------------------------------------------------
// Style 5: Belltower (Elevated Open-Sided Shrine Bell Pavilion / Shoro)
// ---------------------------------------------------------------------------

func mpgdBuildBelltower(b *mpgdBuilder, cfg mpgdNormalizedOpts) {
	w := cfg.width
	h := cfg.height
	tiers := cfg.tiers

	// Battered stone fortress platform (26%), open timber bell story (36%), heavy curved roof(s) (38%).
	baseH := h * 0.26
	openH := h * 0.36
	roofTotalH := h - baseH - openH

	// Elevated battered stone platform (ishigaki) + stone steps.
	topBaseW := w * 0.84
	b.AddFrustumBox(mpgdMatStone, 0, 0, 0, w, w, topBaseW, topBaseW, baseH)
	mpgdAddStairs(b, mpgdMatStone, 0, 0, w*0.48, w*0.30, baseH, w*0.20, 5)

	// Timber floor deck & vermilion perimeter railing around the open bell pavilion.
	deckY := baseH
	deckH := openH * 0.08
	deckW := topBaseW * 0.96
	b.AddBox(mpgdMatWall, 0, deckY, 0, deckW, deckH, deckW)
	mpgdAddSquareRailing(b, mpgdMatTrim, 0, deckY+deckH, 0, deckW*0.47, openH*0.22)

	// 4 heavy corner timber pillars (open-sided so the suspended bell is visible from all angles).
	pillarY := deckY + deckH
	pillarH := openH - deckH
	pillarR := w * 0.055
	pOff := deckW * 0.36
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.addPolygonPrism(mpgdMatWall, sx*pOff, pillarY, sz*pOff, pillarR*1.08, pillarR*0.92, pillarH, 10, 0, true)
			// Stone pillar base plinths (soseki).
			b.addPolygonPrism(mpgdMatStone, sx*pOff, pillarY, sz*pOff, pillarR*1.45, pillarR*1.25, pillarH*0.08, 8, math.Pi/8, true)
		}
	}

	// Horizontal tie beams (nuki) and upper bracket frame supporting the bell beam.
	beamH := pillarH * 0.09
	beamT := pillarR * 1.4
	upperBeamY := pillarY + pillarH - beamH*1.4
	// X-axis beams (front & back).
	b.AddBox(mpgdMatTrim, 0, upperBeamY, pOff, pOff*2+beamT, beamH, beamT)
	b.AddBox(mpgdMatTrim, 0, upperBeamY, -pOff, pOff*2+beamT, beamH, beamT)
	// Z-axis beams (left & right).
	b.AddBox(mpgdMatTrim, pOff, upperBeamY, 0, beamT, beamH, pOff*2+beamT)
	b.AddBox(mpgdMatTrim, -pOff, upperBeamY, 0, beamT, beamH, pOff*2+beamT)
	// Central crossbeam for suspending the temple bell.
	b.AddBox(mpgdMatWall, 0, upperBeamY+beamH*0.2, 0, pOff*2, beamH*1.2, beamT*1.1)

	// Suspended central bronze temple bell (bonsho) + wooden striker log (shumoku).
	bellR := w * 0.16
	bellH := pillarH * 0.56
	mpgdAddTempleBell(b, mpgdMatBronze, mpgdMatWall, 0, upperBeamY+beamH*0.2, 0, bellR, bellH)

	// Warm hanging shrine lantern boxes beneath the 4 corners when lit (or unlit paper lanterns).
	lantW := w * 0.08
	lantH := pillarH * 0.18
	lantY := upperBeamY - lantH - beamH*0.3
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx, lz := sx*(pOff+pillarR*1.6), sz*(pOff+pillarR*1.6)
			b.AddBox(mpgdMatShoji, lx, lantY, lz, lantW, lantH, lantW)
			b.AddBox(mpgdMatTrim, lx, lantY+lantH, lz, lantW*1.2, lantH*0.18, lantW*1.2)
			b.AddBox(mpgdMatTrim, lx, lantY-lantH*0.15, lz, lantW*1.15, lantH*0.15, lantW*1.15)
		}
	}

	// Heavy curved tiled roof(s) (defaults to 2 tiers: main sweeping lower eave + upper gabled crown).
	roofBaseY := pillarY + pillarH - beamH*0.5
	actualRoofH := h - roofBaseY
	if actualRoofH < roofTotalH*0.8 {
		actualRoofH = roofTotalH * 0.8
	}

	if tiers <= 2 {
		// Lower sweeping curved eave skirt.
		lowerH := actualRoofH * 0.42
		outerR := deckW * 0.78 * math.Sqrt2
		midR := deckW * 0.44 * math.Sqrt2
		mpgdAddCurvedPagodaRoof(b, mpgdMatRoof, mpgdMatTrim, mpgdMatDark, 0, roofBaseY, 0, midR, outerR, lowerH, lowerH*0.36, 4, math.Pi/4)

		// Upper clerestory timber band + heavy upper curved roof with ridge finial.
		clerY := roofBaseY + lowerH*0.85
		clerH := actualRoofH * 0.16
		clerW := deckW * 0.56
		b.AddBox(mpgdMatTrim, 0, clerY, 0, clerW, clerH, clerW)
		topRoofY := clerY + clerH*0.75
		topRoofH := h - topRoofY - actualRoofH*0.08
		mpgdAddCurvedPagodaRoof(b, mpgdMatRoof, mpgdMatTrim, mpgdMatDark, 0, topRoofY, 0, clerW*0.10*math.Sqrt2, clerW*0.92*math.Sqrt2, topRoofH, topRoofH*0.34, 4, math.Pi/4)

		// Bronze roof crest finial reaching exact cfg.height.
		finY := topRoofY + topRoofH
		mpgdAddLotusFinial(b, mpgdMatBronze, 0, finY, 0, h-finY, clerW*0.14)
	} else {
		// Multi-tier stacked belltower roof for -tiers 3..7.
		finialH := actualRoofH * 0.18
		tierRoofStack := actualRoofH - finialH
		yR := roofBaseY
		for i := 0; i < tiers; i++ {
			tFrac := float64(i) / float64(tiers-1)
			tH := tierRoofStack / float64(tiers)
			cw := deckW * 0.66 * (1.0 - 0.45*tFrac)
			if i > 0 {
				b.AddBox(mpgdMatWall, 0, yR, 0, cw, tH*0.48, cw)
			}
			inR := cw * 0.48 * math.Sqrt2
			outR := cw * 0.94 * math.Sqrt2
			if i == tiers-1 {
				inR = cw * 0.12 * math.Sqrt2
			}
			mpgdAddCurvedPagodaRoof(b, mpgdMatRoof, mpgdMatTrim, mpgdMatDark, 0, yR+tH*0.32, 0, inR, outR, tH*0.72, tH*0.26, 4, math.Pi/4)
			yR += tH
		}
		mpgdAddLotusFinial(b, mpgdMatBronze, 0, yR, 0, h-yR, deckW*0.12)
	}
}

// ---------------------------------------------------------------------------
// Architectural Sub-Assemblies
// ---------------------------------------------------------------------------

// mpgdAddCurvedPagodaRoof generates a concave catenary curved tiled roof with
// upturned corner eaves (sori), outer fascia trim, dark underside soffit, and
// raised corner ridge ribs. Works for both square (sides=4) and octagonal (sides=8).
func mpgdAddCurvedPagodaRoof(b *mpgdBuilder, matRoof, matTrim, matUnder mpgdMatSlot, cx, yBase, cz, innerR, outerR, roofH, flareUp float64, sides int, angleOffset float64) {
	const radialSteps = 6
	const edgeSteps = 4
	fasciaH := math.Max(roofH*0.08, 0.04)

	// Helper to evaluate a point on the curved roof surface.
	// cornerIdx is 0..sides-1, uEdge is 0..1 along the face from cornerIdx to cornerIdx+1,
	// tRad is 0 (inner top) to 1 (outer eave).
	evalPt := func(cornerIdx int, uEdge, tRad float64) math3d.Vec3 {
		a0 := angleOffset + float64(cornerIdx)*2*math.Pi/float64(sides)
		a1 := angleOffset + float64((cornerIdx+1)%sides)*2*math.Pi/float64(sides)

		// Interpolate linearly between the two polygon corners at radius r(tRad).
		rBase := innerR + (outerR-innerR)*tRad

		// Corner proximity factor: 1 at corners (u=0 or u=1), 0 at mid-edge (u=0.5).
		distFromMid := math.Abs(uEdge-0.5) * 2.0
		cornerWeight := distFromMid * distFromMid

		// Outward corner flare + upward corner sweep (sori).
		rFlare := rBase * (1.0 + 0.08*cornerWeight*tRad*tRad)
		x0, z0 := rFlare*math.Cos(a0), rFlare*math.Sin(a0)
		x1, z1 := rFlare*math.Cos(a1), rFlare*math.Sin(a1)
		px := cx + x0 + (x1-x0)*uEdge
		pz := cz + z0 + (z1-z0)*uEdge

		// Concave catenary roof slope + corner upturn near outer eave.
		ySlope := yBase + roofH*math.Pow(1.0-tRad, 1.80)
		yUpturn := flareUp * cornerWeight * math.Pow(tRad, 2.2)
		py := ySlope + yUpturn
		return math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
	}

	for s := 0; s < sides; s++ {
		for e := 0; e < edgeSteps; e++ {
			u0 := float64(e) / float64(edgeSteps)
			u1 := float64(e+1) / float64(edgeSteps)
			for r := 0; r < radialSteps; r++ {
				t0 := float64(r) / float64(radialSteps)
				t1 := float64(r+1) / float64(radialSteps)

				p00 := evalPt(s, u0, t0)
				p10 := evalPt(s, u1, t0)
				p11 := evalPt(s, u1, t1)
				p01 := evalPt(s, u0, t1)

				// Top tiled surface (outward + upward normal).
				b.AddQuad(matRoof, p00, p10, p11, p01, u0*2, t0*2, u1*2, t1*2)

				// Underside soffit offset downward by fasciaH.
				d := math3d.Vec3{Y: float32(-fasciaH)}
				b.AddQuad(matUnder, p01.Add(d), p11.Add(d), p10.Add(d), p00.Add(d), u0*2, t1*2, u1*2, t0*2)
			}

			// Outer eave fascia rim connecting top eave edge to underside eave edge.
			top0 := evalPt(s, u0, 1.0)
			top1 := evalPt(s, u1, 1.0)
			bot0 := math3d.Vec3{X: top0.X, Y: top0.Y - float32(fasciaH), Z: top0.Z}
			bot1 := math3d.Vec3{X: top1.X, Y: top1.Y - float32(fasciaH), Z: top1.Z}
			// Outward normal on outer rim: (bot1 - bot0) x (top1 - bot0) points outward?
			// Let's verify: bot0->bot1 is increasing angle (-sin, 0, cos), bot0->top0 is +Y (0, 1, 0).
			// (-sin,0,cos) x (0,1,0) = (-cos, 0, -sin) INWARD. So use (bot1, bot0, top0, top1) for OUTWARD!
			b.AddQuad(matTrim, bot1, bot0, top0, top1, u0, 0, u1, 1)
		}

		// Raised hip/corner ridge rib along corner s from inner apex to upturned corner tip.
		ribW := math.Max((outerR-innerR)*0.035, 0.03)
		ribH := ribW * 1.15
		a := angleOffset + float64(s)*2*math.Pi/float64(sides)
		tx, tz := -math.Sin(a)*ribW*0.5, math.Cos(a)*ribW*0.5
		for r := 0; r < radialSteps; r++ {
			t0 := float64(r) / float64(radialSteps)
			t1 := float64(r+1) / float64(radialSteps)
			c0 := evalPt(s, 0.0, t0)
			c1 := evalPt(s, 0.0, t1)

			l0 := math3d.Vec3{X: c0.X - float32(tx), Y: c0.Y, Z: c0.Z - float32(tz)}
			r0 := math3d.Vec3{X: c0.X + float32(tx), Y: c0.Y, Z: c0.Z + float32(tz)}
			l1 := math3d.Vec3{X: c1.X - float32(tx), Y: c1.Y, Z: c1.Z - float32(tz)}
			r1 := math3d.Vec3{X: c1.X + float32(tx), Y: c1.Y, Z: c1.Z + float32(tz)}
			up := math3d.Vec3{Y: float32(ribH)}

			b.AddQuad(matTrim, l0.Add(up), r0.Add(up), r1.Add(up), l1.Add(up), 0, t0, 1, t1)
			b.AddQuad(matTrim, l1, l0, l0.Add(up), l1.Add(up), 0, t0, 1, t1)
			b.AddQuad(matTrim, r0, r1, r1.Add(up), r0.Add(up), 0, t0, 1, t1)
		}
	}

	// Cap the inner roof top hole so there is never an open seam.
	if innerR > 1e-4 {
		b.addPolygonCap(matRoof, cx, yBase+roofH, cz, innerR, sides, angleOffset, true)
	}
}

// mpgdAddRectCurvedRoof builds a rectangular skirt roof with upturned eaves for castle keeps.
func mpgdAddRectCurvedRoof(b *mpgdBuilder, matRoof, matTrim, matUnder mpgdMatSlot, cx, yBase, cz, inWX, inWZ, outWX, outWZ, roofH, flareUp float64) {
	const radialSteps = 5
	const edgeSteps = 4
	fasciaH := math.Max(roofH*0.09, 0.04)

	// 4 corners in CCW order when viewed from +Y?
	// In XZ (+X right, +Z toward viewer), angles 45, 135, 225, 315 deg are:
	// (+x,+z), (-x,+z), (-x,-z), (+x,-z).
	cornerSigns := [4][2]float64{{1, 1}, {-1, 1}, {-1, -1}, {1, -1}}

	evalPt := func(side int, uEdge, tRad float64) math3d.Vec3 {
		s0 := cornerSigns[side]
		s1 := cornerSigns[(side+1)%4]
		hx := 0.5 * (inWX + (outWX-inWX)*tRad)
		hz := 0.5 * (inWZ + (outWZ-inWZ)*tRad)

		distMid := math.Abs(uEdge-0.5) * 2.0
		cw := distMid * distMid
		flare := 1.0 + 0.06*cw*tRad*tRad

		x0, z0 := s0[0]*hx*flare, s0[1]*hz*flare
		x1, z1 := s1[0]*hx*flare, s1[1]*hz*flare
		px := cx + x0 + (x1-x0)*uEdge
		pz := cz + z0 + (z1-z0)*uEdge
		py := yBase + roofH*math.Pow(1.0-tRad, 1.75) + flareUp*cw*math.Pow(tRad, 2.2)
		return math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}
	}

	for s := 0; s < 4; s++ {
		for e := 0; e < edgeSteps; e++ {
			u0 := float64(e) / float64(edgeSteps)
			u1 := float64(e+1) / float64(edgeSteps)
			for r := 0; r < radialSteps; r++ {
				t0 := float64(r) / float64(radialSteps)
				t1 := float64(r+1) / float64(radialSteps)
				p00 := evalPt(s, u0, t0)
				p10 := evalPt(s, u1, t0)
				p11 := evalPt(s, u1, t1)
				p01 := evalPt(s, u0, t1)
				b.AddQuad(matRoof, p00, p10, p11, p01, u0*2, t0*2, u1*2, t1*2)
				d := math3d.Vec3{Y: float32(-fasciaH)}
				b.AddQuad(matUnder, p01.Add(d), p11.Add(d), p10.Add(d), p00.Add(d), u0*2, t1*2, u1*2, t0*2)
			}
			top0 := evalPt(s, u0, 1.0)
			top1 := evalPt(s, u1, 1.0)
			bot0 := math3d.Vec3{X: top0.X, Y: top0.Y - float32(fasciaH), Z: top0.Z}
			bot1 := math3d.Vec3{X: top1.X, Y: top1.Y - float32(fasciaH), Z: top1.Z}
			b.AddQuad(matTrim, bot1, bot0, top0, top1, u0, 0, u1, 1)
		}
	}
}

// mpgdAddCastleTopRoof constructs a Japanese irimoya (hip-and-gable) top roof with
// white plaster gable triangles and a prominent central ridge beam.
func mpgdAddCastleTopRoof(b *mpgdBuilder, matRoof, matTrim, matWall, matUnder mpgdMatSlot, cx, yBase, cz, coreWX, coreWZ, eaveWX, eaveWZ, roofH float64) {
	// Lower hipped skirt (45% of roofH).
	skirtH := roofH * 0.45
	midWX := coreWX * 0.88
	midWZ := coreWZ * 0.72
	mpgdAddRectCurvedRoof(b, matRoof, matTrim, matUnder, cx, yBase, cz, midWX, midWZ, eaveWX, eaveWZ, skirtH, skirtH*0.28)

	// Upper gabled roof (55% of roofH) running along the X axis.
	gY := yBase + skirtH
	gH := roofH - skirtH
	ridgeHalfX := midWX * 0.48
	eaveHalfZ := midWZ * 0.62

	// Front (+Z) and back (-Z) pitched roof slopes.
	fl0 := math3d.Vec3{X: float32(cx - ridgeHalfX), Y: float32(gY), Z: float32(cz + eaveHalfZ)}
	fr0 := math3d.Vec3{X: float32(cx + ridgeHalfX), Y: float32(gY), Z: float32(cz + eaveHalfZ)}
	rl := math3d.Vec3{X: float32(cx - ridgeHalfX), Y: float32(gY + gH), Z: float32(cz)}
	rr := math3d.Vec3{X: float32(cx + ridgeHalfX), Y: float32(gY + gH), Z: float32(cz)}
	bl0 := math3d.Vec3{X: float32(cx - ridgeHalfX), Y: float32(gY), Z: float32(cz - eaveHalfZ)}
	br0 := math3d.Vec3{X: float32(cx + ridgeHalfX), Y: float32(gY), Z: float32(cz - eaveHalfZ)}

	b.AddQuad(matRoof, fl0, fr0, rr, rl, 0, 0, 2, 1)
	b.AddQuad(matRoof, br0, bl0, rl, rr, 0, 0, 2, 1)

	// White plaster gable end triangles on +X and -X.
	b.AddTri(matWall, fr0, br0, rr, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	b.AddTri(matWall, bl0, fl0, rl, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})

	// Prominent ridge beam (mune) along top crest.
	b.AddBox(matTrim, cx, gY+gH-roofH*0.04, cz, ridgeHalfX*2.12, roofH*0.14, midWZ*0.12)
}

// mpgdAddGableDormer adds a decorative triangular chidori-hafu gable dormer projecting in Z.
func mpgdAddGableDormer(b *mpgdBuilder, matRoof, matWall, matTrim mpgdMatSlot, cx, y0, cz, width, height, depth, zSign float64) {
	hw := width * 0.5
	zFront := cz + zSign*depth*0.5
	zBack := cz - zSign*depth*0.5

	pL := math3d.Vec3{X: float32(cx - hw), Y: float32(y0), Z: float32(zFront)}
	pR := math3d.Vec3{X: float32(cx + hw), Y: float32(y0), Z: float32(zFront)}
	pT := math3d.Vec3{X: float32(cx), Y: float32(y0 + height), Z: float32(zFront)}
	bL := math3d.Vec3{X: float32(cx - hw), Y: float32(y0), Z: float32(zBack)}
	bR := math3d.Vec3{X: float32(cx + hw), Y: float32(y0), Z: float32(zBack)}
	bT := math3d.Vec3{X: float32(cx), Y: float32(y0 + height), Z: float32(zBack)}

	if zSign > 0 {
		b.AddTri(matWall, pL, pR, pT, math3d.Vec2{}, math3d.Vec2{X: 1}, math3d.Vec2{X: 0.5, Y: 1})
		b.AddQuad(matRoof, bL, pL, pT, bT, 0, 0, 1, 1)
		b.AddQuad(matRoof, pR, bR, bT, pT, 0, 0, 1, 1)
	} else {
		b.AddTri(matWall, pR, pL, pT, math3d.Vec2{}, math3d.Vec2{X: 1}, math3d.Vec2{X: 0.5, Y: 1})
		b.AddQuad(matRoof, pL, bL, bT, pT, 0, 0, 1, 1)
		b.AddQuad(matRoof, bR, pR, pT, bT, 0, 0, 1, 1)
	}
	// Small ridge cap.
	b.AddBox(matTrim, cx, y0+height-height*0.06, cz, width*0.14, height*0.12, depth*1.08)
}

// mpgdAddSquareRailing builds a perimeter timber railing with corner/mid posts and top rail.
func mpgdAddSquareRailing(b *mpgdBuilder, mat mpgdMatSlot, cx, y0, cz, halfSpan, railH float64) {
	postW := math.Max(halfSpan*0.045, 0.03)
	railT := postW * 1.15
	// Top and mid rails on all 4 sides.
	for _, yRel := range []float64{railH * 0.92, railH * 0.50} {
		b.AddBox(mat, cx, y0+yRel, cz+halfSpan, halfSpan*2+railT, railT, railT)
		b.AddBox(mat, cx, y0+yRel, cz-halfSpan, halfSpan*2+railT, railT, railT)
		b.AddBox(mat, cx+halfSpan, y0+yRel, cz, railT, railT, halfSpan*2+railT)
		b.AddBox(mat, cx-halfSpan, y0+yRel, cz, railT, railT, halfSpan*2+railT)
	}
	// Corner and midpoint posts.
	for _, ox := range []float64{-halfSpan, 0, halfSpan} {
		b.AddBox(mat, cx+ox, y0, cz+halfSpan, postW, railH*1.08, postW)
		b.AddBox(mat, cx+ox, y0, cz-halfSpan, postW, railH*1.08, postW)
	}
	b.AddBox(mat, cx+halfSpan, y0, cz, postW, railH*1.08, postW)
	b.AddBox(mat, cx-halfSpan, y0, cz, postW, railH*1.08, postW)
}

// mpgdAddSorinSpire builds a traditional Japanese bronze ringed spire finial (sorin).
func mpgdAddSorinSpire(b *mpgdBuilder, mat mpgdMatSlot, cx, yBase, cz, spireH, baseR float64) {
	// Dew basin (roban) + inverted bowl (fukubachi).
	robanH := spireH * 0.08
	b.AddBox(mat, cx, yBase, cz, baseR*2.0, robanH, baseR*2.0)
	bowlH := spireH * 0.07
	b.addPolygonPrism(mat, cx, yBase+robanH, cz, baseR*0.95, baseR*0.55, bowlH, 12, 0, true)

	// Central bronze mast rising to the tip.
	mastR := baseR * 0.16
	b.addPolygonPrism(mat, cx, yBase+robanH+bowlH, cz, mastR, mastR*0.65, spireH-robanH-bowlH-spireH*0.08, 10, 0, true)

	// 9 sacred bronze rings (kurin) stacked along the middle 55% of the spire.
	ringsStart := yBase + spireH*0.20
	ringsSpan := spireH * 0.54
	ringH := ringsSpan / 18.0
	for r := 0; r < 9; r++ {
		frac := float64(r) / 8.0
		ry := ringsStart + frac*ringsSpan
		rad := baseR * (0.58 - 0.18*frac)
		b.addPolygonPrism(mat, cx, ry, cz, rad, rad*0.92, ringH, 12, 0, true)
	}

	// Flame/water ornament (suien) cross-fins near upper section.
	suienY := yBase + spireH*0.78
	suienH := spireH * 0.12
	b.AddBox(mat, cx, suienY, cz, baseR*1.05, suienH, mastR*0.6)
	b.AddBox(mat, cx, suienY, cz, mastR*0.6, suienH, baseR*1.05)

	// Sacred jewel finial (hoju) at exact apex yBase + spireH.
	hojuY := yBase + spireH*0.90
	hojuH := spireH * 0.10
	b.addPolygonPrism(mat, cx, hojuY, cz, baseR*0.30, baseR*0.01, hojuH, 10, 0, true)
}

// mpgdAddLotusFinial builds a carved lotus pedestal and tapered jewel bud finial.
func mpgdAddLotusFinial(b *mpgdBuilder, mat mpgdMatSlot, cx, yBase, cz, finialH, baseR float64) {
	b.addPolygonPrism(mat, cx, yBase, cz, baseR, baseR*0.72, finialH*0.22, 10, 0, true)
	b.addPolygonPrism(mat, cx, yBase+finialH*0.22, cz, baseR*0.55, baseR*0.78, finialH*0.24, 10, 0, true)
	b.addPolygonPrism(mat, cx, yBase+finialH*0.46, cz, baseR*0.78, baseR*0.42, finialH*0.24, 10, 0, true)
	b.addPolygonPrism(mat, cx, yBase+finialH*0.70, cz, baseR*0.42, baseR*0.01, finialH*0.30, 10, 0, true)
}

// mpgdAddTempleBell builds a suspended bronze temple bell (bonsho) and horizontal striker beam.
func mpgdAddTempleBell(b *mpgdBuilder, matBronze, matWood mpgdMatSlot, cx, yHang, cz, bellR, bellH float64) {
	// Suspension loop (ryuzu) attached to overhead beam.
	loopH := bellH * 0.14
	b.AddBox(matBronze, cx, yHang-loopH, cz, bellR*0.36, loopH, bellR*0.20)

	// Bell crown, waist, and flared sound bow (4 stacked frustums).
	yTop := yHang - loopH
	yBot := yTop - bellH*0.86
	bodyH := yTop - yBot
	b.addPolygonPrism(matBronze, cx, yBot+bodyH*0.78, cz, bellR*0.78, bellR*0.46, bodyH*0.22, 16, 0, true)
	b.addPolygonPrism(matBronze, cx, yBot+bodyH*0.26, cz, bellR*0.88, bellR*0.78, bodyH*0.52, 16, 0, true)
	b.addPolygonPrism(matBronze, cx, yBot+bodyH*0.08, cz, bellR*1.02, bellR*0.88, bodyH*0.18, 16, 0, true)
	b.addPolygonPrism(matBronze, cx, yBot, cz, bellR*1.06, bellR*1.02, bodyH*0.08, 16, 0, true)

	// Decorative raised horizontal bands on the bell body.
	b.addPolygonPrism(matBronze, cx, yBot+bodyH*0.50, cz, bellR*0.87, bellR*0.87, bodyH*0.05, 16, 0, true)

	// Horizontal wooden striker log (shumoku) suspended slightly off-center along +Z.
	logR := bellR * 0.14
	logLen := bellR * 2.4
	logY := yBot + bodyH*0.22
	logZ := cz + bellR*1.55
	b.AddBox(matWood, cx, logY-logR, logZ, logR*2, logR*2, logLen)
	// Two thin suspension cords from overhead beam to striker log.
	cordW := math.Max(logR*0.25, 0.02)
	b.AddBox(matWood, cx, logY+logR, logZ-logLen*0.30, cordW, yHang-logY-logR, cordW)
	b.AddBox(matWood, cx, logY+logR, logZ+logLen*0.30, cordW, yHang-logY-logR, cordW)
}

// mpgdAddShojiPanel places a framed shoji window panel at radius dist along facingAngle
// (angle 0 = +Z, pi/2 = +X, etc. — Wait: using cos/sin where angle=0 is +X, let's be explicit!).
// Here faceAngle uses standard polar angle: normal = (cos(faceAngle), 0, sin(faceAngle)),
// except for square helpers where face 0 = +Z (angle = pi/2).
func mpgdAddShojiPanel(b *mpgdBuilder, matShoji, matTrim mpgdMatSlot, dist, y0, panelW, panelH, depth, faceAngle float64) {
	// Convert face index angle (0 -> +Z) if called with 0, pi/2, pi, 3pi/2:
	// Note: cos(0)=1, sin(0)=0 is +X, and cos(pi/2)=0, sin(pi/2)=1 is +Z.
	// To keep callers consistent, faceAngle is the polar angle of the outward face normal:
	// nx = cos(faceAngle), nz = sin(faceAngle).
	nx, nz := math.Cos(faceAngle), math.Sin(faceAngle)
	// Tangent along the face to the right when facing the panel from outside:
	// right = up x normal = (0,1,0) x (nx,0,nz) = (nz, 0, -nx).
	rx, rz := nz, -nx

	hw := panelW * 0.5
	frameT := math.Max(panelW*0.08, 0.025)

	addOrientedBox := func(mat mpgdMatSlot, rOff, yStart, dOff, wSpan, hSpan, dThick float64) {
		// 6-face oriented box centered at (rOff, yStart+hSpan/2, dist+dOff).
		c0x := nx*(dist+dOff) + rx*rOff
		c0z := nz*(dist+dOff) + rz*rOff
		hr := wSpan * 0.5
		hd := dThick * 0.5
		y1 := yStart + hSpan

		pt := func(sr, sy, sd float64) math3d.Vec3 {
			return math3d.Vec3{
				X: float32(c0x + rx*sr + nx*sd),
				Y: float32(sy),
				Z: float32(c0z + rz*sr + nz*sd),
			}
		}
		// Front (+normal)
		b.AddQuad(mat, pt(-hr, yStart, hd), pt(hr, yStart, hd), pt(hr, y1, hd), pt(-hr, y1, hd), 0, 0, 1, 1)
		// Back (-normal)
		b.AddQuad(mat, pt(hr, yStart, -hd), pt(-hr, yStart, -hd), pt(-hr, y1, -hd), pt(hr, y1, -hd), 0, 0, 1, 1)
		// Right (+rx)
		b.AddQuad(mat, pt(hr, yStart, hd), pt(hr, yStart, -hd), pt(hr, y1, -hd), pt(hr, y1, hd), 0, 0, 1, 1)
		// Left (-rx)
		b.AddQuad(mat, pt(-hr, yStart, -hd), pt(-hr, yStart, hd), pt(-hr, y1, hd), pt(-hr, y1, -hd), 0, 0, 1, 1)
		// Top (+Y)
		b.AddQuad(mat, pt(-hr, y1, hd), pt(hr, y1, hd), pt(hr, y1, -hd), pt(-hr, y1, -hd), 0, 0, 1, 1)
		// Bottom (-Y)
		b.AddQuad(mat, pt(-hr, yStart, -hd), pt(hr, yStart, -hd), pt(hr, yStart, hd), pt(-hr, yStart, hd), 0, 0, 1, 1)
	}

	// Glowing/unlit shoji paper pane.
	addOrientedBox(matShoji, 0, y0+frameT*0.5, depth*0.45, panelW-frameT, panelH-frameT, depth*0.6)
	// Outer lattice frame (top, bottom, left, right) + center vertical & horizontal mullions.
	addOrientedBox(matTrim, 0, y0, depth*0.65, panelW, frameT, depth)
	addOrientedBox(matTrim, 0, y0+panelH-frameT, depth*0.65, panelW, frameT, depth)
	addOrientedBox(matTrim, -hw+frameT*0.5, y0, depth*0.65, frameT, panelH, depth)
	addOrientedBox(matTrim, hw-frameT*0.5, y0, depth*0.65, frameT, panelH, depth)
	addOrientedBox(matTrim, 0, y0, depth*0.65, frameT*0.65, panelH, depth*0.9)
	addOrientedBox(matTrim, 0, y0+panelH*0.5-frameT*0.3, depth*0.65, panelW, frameT*0.65, depth*0.9)
}

// mpgdAddDoorway adds a framed rectangular temple doorway on the +Z face.
func mpgdAddDoorway(b *mpgdBuilder, matDark, matTrim mpgdMatSlot, cx, y0, zFace, doorW, doorH, depth, _ float64) {
	frameT := math.Max(doorW*0.10, 0.04)
	b.AddBox(matDark, cx, y0, zFace+depth*0.35, doorW-frameT, doorH-frameT*0.5, depth*0.7)
	b.AddBox(matTrim, cx-doorW*0.5, y0, zFace+depth*0.5, frameT, doorH, depth)
	b.AddBox(matTrim, cx+doorW*0.5, y0, zFace+depth*0.5, frameT, doorH, depth)
	b.AddBox(matTrim, cx, y0+doorH-frameT, zFace+depth*0.5, doorW+frameT*2, frameT*1.3, depth*1.2)
}

// mpgdAddArchedDoorway adds an arched entrance on an octagonal face at polar angle faceAngle.
func mpgdAddArchedDoorway(b *mpgdBuilder, matDark, matTrim mpgdMatSlot, dist, y0, doorW, doorH, depth, faceAngle float64) {
	nx, nz := math.Cos(faceAngle), math.Sin(faceAngle)
	rx, rz := nz, -nx
	frameT := math.Max(doorW*0.10, 0.04)
	rectH := doorH * 0.68
	archR := doorW * 0.50

	pt := func(rOff, yVal, dOff float64) math3d.Vec3 {
		return math3d.Vec3{
			X: float32(nx*(dist+dOff) + rx*rOff),
			Y: float32(yVal),
			Z: float32(nz*(dist+dOff) + rz*rOff),
		}
	}

	// Dark rectangular lower opening.
	hw := archR - frameT*0.4
	b.AddQuad(matDark, pt(-hw, y0, depth*0.5), pt(hw, y0, depth*0.5), pt(hw, y0+rectH, depth*0.5), pt(-hw, y0+rectH, depth*0.5), 0, 0, 1, 1)

	// Semicircular arch fan + surround arch rim.
	const archSegs = 8
	centerY := y0 + rectH
	center := pt(0, centerY, depth*0.5)
	for i := 0; i < archSegs; i++ {
		a0 := float64(i) * math.Pi / float64(archSegs)
		a1 := float64(i+1) * math.Pi / float64(archSegs)
		// Arch goes from +hw (angle 0) over top (pi/2) to -hw (pi).
		p0 := pt(hw*math.Cos(a0), centerY+hw*math.Sin(a0), depth*0.5)
		p1 := pt(hw*math.Cos(a1), centerY+hw*math.Sin(a1), depth*0.5)
		b.AddTri(matDark, center, p0, p1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})

		// Outer crimson arch trim ring.
		o0 := pt((hw+frameT)*math.Cos(a0), centerY+(hw+frameT)*math.Sin(a0), depth*0.75)
		o1 := pt((hw+frameT)*math.Cos(a1), centerY+(hw+frameT)*math.Sin(a1), depth*0.75)
		i0 := pt(hw*math.Cos(a0), centerY+hw*math.Sin(a0), depth*0.75)
		i1 := pt(hw*math.Cos(a1), centerY+hw*math.Sin(a1), depth*0.75)
		b.AddQuad(matTrim, i0, o0, o1, i1, 0, 0, 1, 1)
	}

	// Left and right jamb pillars.
	for _, s := range []float64{-1, 1} {
		rIn := s * hw
		rOut := s * (hw + frameT)
		if s > 0 {
			b.AddQuad(matTrim, pt(rIn, y0, depth*0.75), pt(rOut, y0, depth*0.75), pt(rOut, centerY, depth*0.75), pt(rIn, centerY, depth*0.75), 0, 0, 1, 1)
		} else {
			b.AddQuad(matTrim, pt(rOut, y0, depth*0.75), pt(rIn, y0, depth*0.75), pt(rIn, centerY, depth*0.75), pt(rOut, centerY, depth*0.75), 0, 0, 1, 1)
		}
	}
}

// mpgdAddBoxWindow places an axis-aligned framed castle window on a ±Z or ±X wall.
func mpgdAddBoxWindow(b *mpgdBuilder, matShoji, matTrim mpgdMatSlot, cx, y0, cz, winW, winH, depth float64, onZFace bool) {
	frameT := math.Max(winW*0.10, 0.03)
	if onZFace {
		b.AddBox(matShoji, cx, y0, cz, winW-frameT, winH-frameT, depth*2)
		b.AddBox(matTrim, cx, y0, cz, winW, frameT, depth*2.5)
		b.AddBox(matTrim, cx, y0+winH-frameT, cz, winW, frameT, depth*2.5)
		b.AddBox(matTrim, cx-winW*0.5, y0, cz, frameT, winH, depth*2.5)
		b.AddBox(matTrim, cx+winW*0.5, y0, cz, frameT, winH, depth*2.5)
	} else {
		b.AddBox(matShoji, cx, y0, cz, depth*2, winH-frameT, winW-frameT)
		b.AddBox(matTrim, cx, y0, cz, depth*2.5, frameT, winW)
		b.AddBox(matTrim, cx, y0+winH-frameT, cz, depth*2.5, frameT, winW)
		b.AddBox(matTrim, cx, y0, cz-winW*0.5, depth*2.5, winH, frameT)
		b.AddBox(matTrim, cx, y0, cz+winW*0.5, depth*2.5, winH, frameT)
	}
}

// mpgdAddStairs builds stepped stone entrance stairs projecting in +Z.
func mpgdAddStairs(b *mpgdBuilder, mat mpgdMatSlot, cx, y0, zStart, width, totalH, totalDepth float64, steps int) {
	if steps < 1 {
		steps = 1
	}
	stepH := totalH / float64(steps)
	stepD := totalDepth / float64(steps)
	for i := 0; i < steps; i++ {
		hCur := totalH - float64(i)*stepH
		zCenter := zStart + float64(i)*stepD + stepD*0.5
		b.AddBox(mat, cx, y0, zCenter, width, hCur, stepD)
	}
}

// ---------------------------------------------------------------------------
// Low-Level Geometry Primitives (Outward Unit Normals & Clean UVs)
// ---------------------------------------------------------------------------

func (b *mpgdBuilder) AddTri(mat mpgdMatSlot, p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := p1.Sub(p0)
	e2 := p2.Sub(p0)
	n := e1.Cross(e2)
	length := n.Len()
	if length < 1e-9 {
		return
	}
	inv := float32(1.0) / length
	n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}

	bk := b.buckets[mat]
	base := uint32(len(bk.positions))
	bk.positions = append(bk.positions, p0, p1, p2)
	bk.normals = append(bk.normals, n, n, n)
	bk.uvs = append(bk.uvs, uv0, uv1, uv2)
	bk.indices = append(bk.indices, base, base+1, base+2)
}

func (b *mpgdBuilder) AddQuad(mat mpgdMatSlot, p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float64) {
	e1 := p1.Sub(p0)
	e2 := p2.Sub(p0)
	n := e1.Cross(e2)
	length := n.Len()
	if length < 1e-9 {
		e2 = p3.Sub(p0)
		n = e1.Cross(e2)
		length = n.Len()
		if length < 1e-9 {
			return
		}
	}
	inv := float32(1.0) / length
	n = math3d.Vec3{X: n.X * inv, Y: n.Y * inv, Z: n.Z * inv}

	bk := b.buckets[mat]
	base := uint32(len(bk.positions))
	bk.positions = append(bk.positions, p0, p1, p2, p3)
	bk.normals = append(bk.normals, n, n, n, n)
	bk.uvs = append(bk.uvs,
		math3d.Vec2{X: float32(u0), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v0)},
		math3d.Vec2{X: float32(u1), Y: float32(v1)},
		math3d.Vec2{X: float32(u0), Y: float32(v1)},
	)
	bk.indices = append(bk.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *mpgdBuilder) AddBox(mat mpgdMatSlot, cx, y0, cz, wx, h, wz float64) {
	b.AddFrustumBox(mat, cx, y0, cz, wx, wz, wx, wz, h)
}

func (b *mpgdBuilder) AddFrustumBox(mat mpgdMatSlot, cx, y0, cz, wx0, wz0, wx1, wz1, h float64) {
	if h <= 1e-9 {
		return
	}
	x0a, x0b := float32(cx-wx0*0.5), float32(cx+wx0*0.5)
	z0a, z0b := float32(cz-wz0*0.5), float32(cz+wz0*0.5)
	x1a, x1b := float32(cx-wx1*0.5), float32(cx+wx1*0.5)
	z1a, z1b := float32(cz-wz1*0.5), float32(cz+wz1*0.5)
	yb, yt := float32(y0), float32(y0+h)

	b00 := math3d.Vec3{X: x0a, Y: yb, Z: z0b}
	b10 := math3d.Vec3{X: x0b, Y: yb, Z: z0b}
	b11 := math3d.Vec3{X: x0b, Y: yb, Z: z0a}
	b01 := math3d.Vec3{X: x0a, Y: yb, Z: z0a}

	t00 := math3d.Vec3{X: x1a, Y: yt, Z: z1b}
	t10 := math3d.Vec3{X: x1b, Y: yt, Z: z1b}
	t11 := math3d.Vec3{X: x1b, Y: yt, Z: z1a}
	t01 := math3d.Vec3{X: x1a, Y: yt, Z: z1a}

	// +Z front
	b.AddQuad(mat, b00, b10, t10, t00, 0, 0, wx0, h)
	// -Z back
	b.AddQuad(mat, b11, b01, t01, t11, 0, 0, wx0, h)
	// +X right
	b.AddQuad(mat, b10, b11, t11, t10, 0, 0, wz0, h)
	// -X left
	b.AddQuad(mat, b01, b00, t00, t01, 0, 0, wz0, h)
	// +Y top
	b.AddQuad(mat, t00, t10, t11, t01, 0, 0, wx1, wz1)
	// -Y bottom
	b.AddQuad(mat, b01, b11, b10, b00, 0, 0, wx0, wz0)
}

func (b *mpgdBuilder) addPolygonPrism(mat mpgdMatSlot, cx, y0, cz, r0, r1, h float64, sides int, angleOffset float64, caps bool) {
	if h <= 1e-9 || sides < 3 {
		return
	}
	yb, yt := float32(y0), float32(y0+h)
	for s := 0; s < sides; s++ {
		a0 := angleOffset + float64(s)*2*math.Pi/float64(sides)
		a1 := angleOffset + float64((s+1)%sides)*2*math.Pi/float64(sides)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		bot0 := math3d.Vec3{X: float32(cx + r0*c0), Y: yb, Z: float32(cz + r0*s0)}
		bot1 := math3d.Vec3{X: float32(cx + r0*c1), Y: yb, Z: float32(cz + r0*s1)}
		top0 := math3d.Vec3{X: float32(cx + r1*c0), Y: yt, Z: float32(cz + r1*s0)}
		top1 := math3d.Vec3{X: float32(cx + r1*c1), Y: yt, Z: float32(cz + r1*s1)}

		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)
		// Outward normal: (bot0 - bot1) x (top0 - bot1) points in (+cos, 0, +sin).
		b.AddQuad(mat, bot1, bot0, top0, top1, u0, 0, u1, h)
	}
	if caps {
		if r1 > 1e-6 {
			b.addPolygonCap(mat, cx, y0+h, cz, r1, sides, angleOffset, true)
		}
		if r0 > 1e-6 {
			b.addPolygonCap(mat, cx, y0, cz, r0, sides, angleOffset, false)
		}
	}
}

func (b *mpgdBuilder) addPolygonCap(mat mpgdMatSlot, cx, y, cz, r float64, sides int, angleOffset float64, up bool) {
	center := math3d.Vec3{X: float32(cx), Y: float32(y), Z: float32(cz)}
	cUV := math3d.Vec2{X: 0.5, Y: 0.5}
	for s := 0; s < sides; s++ {
		a0 := angleOffset + float64(s)*2*math.Pi/float64(sides)
		a1 := angleOffset + float64((s+1)%sides)*2*math.Pi/float64(sides)
		p0 := math3d.Vec3{X: float32(cx + r*math.Cos(a0)), Y: float32(y), Z: float32(cz + r*math.Sin(a0))}
		p1 := math3d.Vec3{X: float32(cx + r*math.Cos(a1)), Y: float32(y), Z: float32(cz + r*math.Sin(a1))}
		uv0 := math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a0)), Y: float32(0.5 + 0.5*math.Sin(a0))}
		uv1 := math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(a1)), Y: float32(0.5 + 0.5*math.Sin(a1))}
		if up {
			b.AddTri(mat, center, p1, p0, cUV, uv1, uv0)
		} else {
			b.AddTri(mat, center, p0, p1, cUV, uv0, uv1)
		}
	}
}

// ---------------------------------------------------------------------------
// Utility Helpers
// ---------------------------------------------------------------------------

func mpgdMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mpgdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpgdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
		v[i] = math.Round(v[i]*1e5) / 1e5
	}
	return v
}

func mpgdSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mpgdParseHexRGBLinear(hexStr string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", hexStr)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", hexStr, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	bl := float64(v&0xff) / 255.0
	return [3]float64{
		mpgdSRGBToLinear(r),
		mpgdSRGBToLinear(g),
		mpgdSRGBToLinear(bl),
	}, nil
}

func mpgdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpagoda-*.tmp")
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
