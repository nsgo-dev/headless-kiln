package authorsolidify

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
	mwelDefaultStyle      = "village"
	mwelDefaultRadius     = 0.75
	mwelDefaultWallHeight = 0.85
	mwelDefaultSegments   = 16
	mwelDefaultSeed       = int64(1)

	mwelMinRadius     = 0.25
	mwelMaxRadius     = 5.0
	mwelMinWallHeight = 0.25
	mwelMaxWallHeight = 4.0
	mwelMinSegments   = 6
	mwelMaxSegments   = 64
)

// MeshWellOptions configures BuildMeshWell and WriteMeshWellGLB for procedural
// RPG wishing wells, carved stone cisterns, oriental basins, desert wells, and
// ruined wellheads.
type MeshWellOptions struct {
	// Style selects the architectural archetype:
	// village, stone, oriental, desert, or ruined (default "village").
	Style string
	// Radius is the outer wellhead radius in meters (default 0.75, range [0.25, 5.0]).
	Radius float64
	// WallHeight is the wellhead stone wall height in meters (default 0.85, range [0.25, 4.0]).
	WallHeight float64
	// Roof controls overhead roof/canopy generation. When nil, defaults to true
	// for village and oriental styles and false for stone, desert, and ruined.
	Roof *bool
	// Bucket controls crank/pulley, rope, and suspended bucket/jar generation (default true).
	Bucket bool
	// Segments is the radial tessellation count for circular wellheads (default 16, range [6, 64]).
	Segments int
	// StoneColor overrides the masonry base color in #RRGGBB hex (empty uses style default).
	StoneColor string
	// WoodColor overrides the timber base color in #RRGGBB hex (empty uses style default).
	WoodColor string
	// RoofColor overrides the roof/shingle base color in #RRGGBB hex (empty uses style default).
	RoofColor string
	// Seed controls deterministic organic stone jitter and ruin breakage (default 1).
	Seed int64
}

// DefaultMeshWellOptions returns the default options for BuildMeshWell and WriteMeshWellGLB.
func DefaultMeshWellOptions() MeshWellOptions {
	return MeshWellOptions{
		Style:      mwelDefaultStyle,
		Radius:     mwelDefaultRadius,
		WallHeight: mwelDefaultWallHeight,
		Roof:       nil,
		Bucket:     true,
		Segments:   mwelDefaultSegments,
		Seed:       mwelDefaultSeed,
	}
}

// MeshWellStyleDefaultRoof reports whether a given well style enables a roof by default.
func MeshWellStyleDefaultRoof(style string) bool {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "village", "oriental":
		return true
	default:
		return false
	}
}

// MeshWellReport summarizes a BuildMeshWell or WriteMeshWellGLB run.
type MeshWellReport struct {
	Output     string     `json:"output,omitempty"`
	Style      string     `json:"style"`
	Radius     float64    `json:"radius"`
	WallHeight float64    `json:"wallHeight"`
	Roof       bool       `json:"roof"`
	Bucket     bool       `json:"bucket"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Materials  []string   `json:"materials"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mwelNormalizedOpts struct {
	style      string
	radius     float64
	wallHeight float64
	roof       bool
	bucket     bool
	segments   int
	stoneColor [3]float64
	woodColor  [3]float64
	roofColor  [3]float64
	seed       int64
}

func mwelStyleDefaultColors(style string) (stoneHex, woodHex, roofHex string) {
	switch style {
	case "stone":
		return "#9a9890", "#5e442c", "#6e6d68"
	case "oriental":
		return "#7c7d78", "#6b2b22", "#35454e"
	case "desert":
		return "#c8a87a", "#8c6844", "#b59a6a"
	case "ruined":
		return "#6e6c65", "#4f3d2e", "#4a3a2d"
	default: // village
		return "#8a867e", "#6e4b2e", "#5a3d2b"
	}
}

func mwelNormalizeOptions(opts MeshWellOptions) (mwelNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mwelDefaultStyle
	}
	switch style {
	case "village", "stone", "oriental", "desert", "ruined":
	default:
		return mwelNormalizedOpts{}, fmt.Errorf("gen mesh well: style must be village, stone, oriental, desert, or ruined, got %q", opts.Style)
	}

	if !mwelIsFinite(opts.Radius) || opts.Radius < mwelMinRadius || opts.Radius > mwelMaxRadius {
		return mwelNormalizedOpts{}, fmt.Errorf("gen mesh well: radius must be finite and in [%v, %v], got %v", mwelMinRadius, mwelMaxRadius, opts.Radius)
	}
	if !mwelIsFinite(opts.WallHeight) || opts.WallHeight < mwelMinWallHeight || opts.WallHeight > mwelMaxWallHeight {
		return mwelNormalizedOpts{}, fmt.Errorf("gen mesh well: wall-height must be finite and in [%v, %v], got %v", mwelMinWallHeight, mwelMaxWallHeight, opts.WallHeight)
	}
	if opts.Segments < mwelMinSegments || opts.Segments > mwelMaxSegments {
		return mwelNormalizedOpts{}, fmt.Errorf("gen mesh well: segments must be in [%d, %d], got %d", mwelMinSegments, mwelMaxSegments, opts.Segments)
	}

	roof := MeshWellStyleDefaultRoof(style)
	if opts.Roof != nil {
		roof = *opts.Roof
	}

	defStone, defWood, defRoof := mwelStyleDefaultColors(style)
	stoneHex := strings.TrimSpace(opts.StoneColor)
	if stoneHex == "" {
		stoneHex = defStone
	}
	woodHex := strings.TrimSpace(opts.WoodColor)
	if woodHex == "" {
		woodHex = defWood
	}
	roofHex := strings.TrimSpace(opts.RoofColor)
	if roofHex == "" {
		roofHex = defRoof
	}

	stoneCol, err := mwelParseHexRGBLinear(stoneHex)
	if err != nil {
		return mwelNormalizedOpts{}, diag.Usagef("-stone-color: %v", err)
	}
	woodCol, err := mwelParseHexRGBLinear(woodHex)
	if err != nil {
		return mwelNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}
	roofCol, err := mwelParseHexRGBLinear(roofHex)
	if err != nil {
		return mwelNormalizedOpts{}, diag.Usagef("-roof-color: %v", err)
	}

	return mwelNormalizedOpts{
		style:      style,
		radius:     opts.Radius,
		wallHeight: opts.WallHeight,
		roof:       roof,
		bucket:     opts.Bucket,
		segments:   opts.Segments,
		stoneColor: stoneCol,
		woodColor:  woodCol,
		roofColor:  roofCol,
		seed:       opts.Seed,
	}, nil
}

// BuildMeshWell procedurally constructs a multi-material well prop as a scenemodel.Built.
func BuildMeshWell(opts MeshWellOptions) (*scenemodel.Built, MeshWellReport, error) {
	cfg, err := mwelNormalizeOptions(opts)
	if err != nil {
		return nil, MeshWellReport{}, err
	}

	rng := mwelNewRNG(cfg.seed)
	b := mwelNewBuilder(cfg)

	switch cfg.style {
	case "village":
		mwelBuildVillage(b, cfg, rng)
	case "stone":
		mwelBuildStone(b, cfg, rng)
	case "oriental":
		mwelBuildOriental(b, cfg, rng)
	case "desert":
		mwelBuildDesert(b, cfg, rng)
	case "ruined":
		mwelBuildRuined(b, cfg, rng)
	}

	return b.Finalize(cfg)
}

// WriteMeshWellGLB generates a procedural well prop and writes it atomically to outPath.
func WriteMeshWellGLB(outPath string, opts MeshWellOptions) (MeshWellReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshWellReport{}, errors.New("gen mesh well: output path is required")
	}

	built, rep, err := BuildMeshWell(opts)
	if err != nil {
		return MeshWellReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshWellReport{}, fmt.Errorf("gen mesh well: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWellReport{}, fmt.Errorf("gen mesh well: mkdir: %w", err)
	}
	if err := mwelWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWellReport{}, fmt.Errorf("gen mesh well: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Material slots & geometry accumulator
// ---------------------------------------------------------------------------

type mwelMatSlot int

const (
	mwelMatStone mwelMatSlot = iota
	mwelMatWood
	mwelMatRoof
	mwelMatWater
	mwelMatMetal
	mwelMatRope
	mwelMatClay
	mwelMatCount
)

type mwelBucket struct {
	name      string
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mwelBuilder struct {
	buckets [mwelMatCount]*mwelBucket
}

func mwelNewBuilder(cfg mwelNormalizedOpts) *mwelBuilder {
	waterCol := [3]float64{
		mwelSRGBToLinear(0.08),
		mwelSRGBToLinear(0.22),
		mwelSRGBToLinear(0.28),
	}
	if cfg.style == "ruined" {
		waterCol = [3]float64{
			mwelSRGBToLinear(0.05),
			mwelSRGBToLinear(0.11),
			mwelSRGBToLinear(0.13),
		}
	}
	metalCol := [3]float64{
		mwelSRGBToLinear(0.19),
		mwelSRGBToLinear(0.20),
		mwelSRGBToLinear(0.22),
	}
	ropeCol := [3]float64{
		mwelSRGBToLinear(0.66),
		mwelSRGBToLinear(0.56),
		mwelSRGBToLinear(0.40),
	}
	clayCol := [3]float64{
		mwelSRGBToLinear(0.72),
		mwelSRGBToLinear(0.36),
		mwelSRGBToLinear(0.23),
	}

	makeBucket := func(name string, col [3]float64, rough, metal float32) *mwelBucket {
		return &mwelBucket{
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

	b := &mwelBuilder{}
	b.buckets[mwelMatStone] = makeBucket("well_stone", cfg.stoneColor, 0.88, 0.0)
	b.buckets[mwelMatWood] = makeBucket("well_wood", cfg.woodColor, 0.78, 0.0)
	b.buckets[mwelMatRoof] = makeBucket("well_roof", cfg.roofColor, 0.82, 0.0)
	b.buckets[mwelMatWater] = makeBucket("well_water", waterCol, 0.12, 0.05)
	b.buckets[mwelMatMetal] = makeBucket("well_metal", metalCol, 0.45, 0.82)
	b.buckets[mwelMatRope] = makeBucket("well_rope", ropeCol, 0.92, 0.0)
	b.buckets[mwelMatClay] = makeBucket("well_clay", clayCol, 0.76, 0.0)
	return b
}

func (b *mwelBuilder) Finalize(cfg mwelNormalizedOpts) (*scenemodel.Built, MeshWellReport, error) {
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
		return nil, MeshWellReport{}, errors.New("gen mesh well: generated empty geometry")
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, bk := range b.buckets {
			for i := range bk.positions {
				bk.positions[i].Y += shift
			}
		}
	}

	// Compute final bounds and assemble scenemodel parts in deterministic slot order.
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
	node := scene3d.NewNode("well")
	if err := root.AddChild(node); err != nil {
		return nil, MeshWellReport{}, fmt.Errorf("gen mesh well: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"well": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "well",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshWellReport{
		Style:      cfg.style,
		Radius:     cfg.radius,
		WallHeight: cfg.wallHeight,
		Roof:       cfg.roof,
		Bucket:     cfg.bucket,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Materials:  matNames,
		BoundsMin:  mwelCleanVec3(bMin),
		BoundsMax:  mwelCleanVec3(bMax),
	}
	return built, rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Village (Medieval wishing well)
// ---------------------------------------------------------------------------

func mwelBuildVillage(b *mwelBuilder, cfg mwelNormalizedOpts, rng *mwelRNG) {
	r := cfg.radius
	wh := cfg.wallHeight
	innerR := r * 0.68
	segs := cfg.segments

	// Stepped circular stone plinth grounded at Y = 0.
	plinthH := math.Min(0.10, wh*0.14)
	mwelAddAnnularRing(b.buckets[mwelMatStone], 0, plinthH, innerR*0.92, r*1.08, segs, 0)

	// Staggered stone masonry courses from plinthH to wh - copingH.
	copingH := math.Min(0.11, wh*0.14)
	wallSpan := math.Max(0.10, wh-plinthH-copingH)
	courses := int(math.Round(wallSpan / 0.16))
	if courses < 2 {
		courses = 2
	}
	courseH := wallSpan / float64(courses)
	blocksPerCourse := segs
	if blocksPerCourse < 8 {
		blocksPerCourse = 8
	}

	for c := 0; c < courses; c++ {
		y0 := plinthH + float64(c)*courseH
		y1 := y0 + courseH*0.95
		phase := 0.0
		if c%2 == 1 {
			phase = math.Pi / float64(blocksPerCourse)
		}
		for i := 0; i < blocksPerCourse; i++ {
			a0 := phase + 2*math.Pi*float64(i)/float64(blocksPerCourse)
			a1 := phase + 2*math.Pi*float64(i+1)/float64(blocksPerCourse)
			gap := (a1 - a0) * 0.04
			jitterR := (rng.Float64() - 0.5) * 0.03 * r
			jitterY := (rng.Float64() - 0.5) * 0.008 * courseH
			mwelAddWedgeBlock(
				b.buckets[mwelMatStone],
				a0+gap, a1-gap,
				y0+jitterY, y1+jitterY,
				innerR, r+jitterR,
			)
		}
	}

	// Overhanging coping stones at the top of the wellhead.
	copingBlocks := blocksPerCourse
	for i := 0; i < copingBlocks; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(copingBlocks)
		a1 := 2 * math.Pi * float64(i+1) / float64(copingBlocks)
		gap := (a1 - a0) * 0.03
		jitterR := (rng.Float64() - 0.5) * 0.015 * r
		mwelAddWedgeBlock(
			b.buckets[mwelMatStone],
			a0+gap, a1-gap,
			wh-copingH, wh,
			innerR*0.95, r*1.06+jitterR,
		)
	}

	// Dark inner shaft backing + recessed water disc.
	waterY := wh * 0.35
	mwelAddDisc(b.buckets[mwelMatWater], waterY, innerR*0.99, segs, true)

	// Two timber side posts at ±X rising from the wellhead wall.
	postW := math.Max(0.08, r*0.14)
	postH := math.Max(1.15, r*1.65)
	postX := r * 0.88
	eaveY := wh + postH

	for _, side := range []float64{-1, 1} {
		// Vertical timber post anchored into the masonry wall.
		mwelAddBox(b.buckets[mwelMatWood], side*postX, wh*0.5+postH*0.5, 0, postW, wh*0.5+postH, postW, 0, 0, 0)
		// Decorative timber base collar sitting on coping rim.
		mwelAddBox(b.buckets[mwelMatWood], side*postX, wh+0.04, 0, postW*1.3, 0.08, postW*1.3, 0, 0, 0)
		// Diagonal knee brace near the top of the post.
		braceLen := postW * 3.2
		mwelAddBox(b.buckets[mwelMatWood], side*(postX-braceLen*0.32), eaveY-braceLen*0.35, 0, braceLen, postW*0.55, postW*0.65, 0, 0, -side*math.Pi*0.25)
	}

	// Horizontal top tie beam connecting the two posts.
	tieSpan := postX*2 + postW*1.6
	mwelAddBox(b.buckets[mwelMatWood], 0, eaveY-postW*0.35, 0, tieSpan, postW*0.85, postW*0.95, 0, 0, 0)

	// Winch roller, crank handle, hanging rope, and wooden bucket.
	if cfg.bucket {
		winchY := wh + postH*0.38
		mwelAddWinchAndBucket(b, postX, winchY, wh, waterY, r, postW)
	}

	// Pitched shingled gable roof.
	if cfg.roof {
		mwelAddGableRoof(b, postX, eaveY, r, postW)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Stone (Carved ashlar cistern with wrought-iron pulley arch)
// ---------------------------------------------------------------------------

func mwelBuildStone(b *mwelBuilder, cfg mwelNormalizedOpts, rng *mwelRNG) {
	r := cfg.radius
	wh := cfg.wallHeight
	innerR := r * 0.70
	segs := cfg.segments

	// Two-tier stepped circular plinth grounded at Y = 0.
	step1H := math.Min(0.09, wh*0.12)
	step2H := math.Min(0.08, wh*0.10)
	mwelAddAnnularRing(b.buckets[mwelMatStone], 0, step1H, innerR*0.90, r*1.18, segs, 0)
	mwelAddAnnularRing(b.buckets[mwelMatStone], step1H, step1H+step2H, innerR*0.92, r*1.09, segs, 0)

	// Carved ashlar cylindrical drum wall with subtle band reliefs.
	copingH := math.Min(0.13, wh*0.16)
	drumY0 := step1H + step2H
	drumY1 := math.Max(drumY0+0.10, wh-copingH)
	mwelAddAnnularRing(b.buckets[mwelMatStone], drumY0, drumY1, innerR, r, segs, 0)

	// Carved mid-height molding ring.
	midY := 0.5 * (drumY0 + drumY1)
	mwelAddAnnularRing(b.buckets[mwelMatStone], midY-0.025, midY+0.025, r*0.98, r*1.03, segs, 0)

	// Beveled overhanging coping rim (lower bevel + flat top cap).
	bevelH := copingH * 0.45
	mwelAddBeveledAnnularRing(b.buckets[mwelMatStone], drumY1, drumY1+bevelH, innerR, r, innerR*0.96, r*1.11, segs)
	mwelAddAnnularRing(b.buckets[mwelMatStone], drumY1+bevelH, wh, innerR*0.96, r*1.11, segs, 0)

	// Recessed water disc.
	waterY := wh * 0.36
	mwelAddDisc(b.buckets[mwelMatWater], waterY, innerR*0.99, segs, true)

	// Wrought-iron pulley arch spanning over the wellhead.
	archSpanR := r * 0.96
	archBarT := math.Max(0.035, r*0.05)
	archBaseY := wh
	archH := math.Max(0.95, r*1.35)

	// Side wrought-iron mounting brackets bolted to the coping rim.
	for _, side := range []float64{-1, 1} {
		mwelAddBox(b.buckets[mwelMatMetal], side*archSpanR, archBaseY+0.02, 0, archBarT*2.2, 0.04, archBarT*2.2, 0, 0, 0)
		// Short vertical stem before arch curves.
		stemH := archH * 0.32
		mwelAddBox(b.buckets[mwelMatMetal], side*archSpanR, archBaseY+stemH*0.5, 0, archBarT, stemH, archBarT, 0, 0, 0)
	}

	// Curved semicircular iron arch segments.
	archSegments := 12
	archSpringY := archBaseY + archH*0.32
	archCrownR := archSpanR
	archApexY := archSpringY + archCrownR*0.85
	for i := 0; i < archSegments; i++ {
		t0 := math.Pi * float64(i) / float64(archSegments)
		t1 := math.Pi * float64(i+1) / float64(archSegments)
		x0, y0 := -archCrownR*math.Cos(t0), archSpringY+archCrownR*0.85*math.Sin(t0)
		x1, y1 := -archCrownR*math.Cos(t1), archSpringY+archCrownR*0.85*math.Sin(t1)
		mwelAddStrut(b.buckets[mwelMatMetal], [3]float64{x0, y0, 0}, [3]float64{x1, y1, 0}, archBarT*0.58, 8)
	}
	// Decorative iron finial spike at apex.
	mwelAddCone(b.buckets[mwelMatMetal], 0, archApexY+archBarT*0.4, 0, archBarT*1.1, archBarT*3.2, 8)

	// Suspended pulley wheel, rope, and iron-banded bucket.
	if cfg.bucket {
		pulleyY := archApexY - archBarT*2.4
		// Pulley hanger bracket.
		mwelAddBox(b.buckets[mwelMatMetal], 0, archApexY-archBarT*1.2, 0, archBarT*0.8, archBarT*2.4, archBarT*1.4, 0, 0, 0)
		// Pulley wheel (cylinder along Z axis).
		pulleyR := math.Max(0.07, r*0.11)
		mwelAddCylinderAxisZ(b.buckets[mwelMatMetal], 0, pulleyY, 0, pulleyR, archBarT*1.1, 12)
		// Hanging rope and bucket.
		bucketTopY := wh + (pulleyY-wh)*0.22
		if bucketTopY < waterY+0.28 {
			bucketTopY = waterY + 0.28
		}
		ropeR := math.Max(0.012, r*0.018)
		mwelAddCylinderY(b.buckets[mwelMatRope], 0, bucketTopY, pulleyY, 0, ropeR, ropeR, 8)
		mwelAddWoodenBucket(b, 0, bucketTopY, r*0.24, r*0.18, r*0.32)
	}

	// Optional canopy roof when explicitly requested via -roof=true.
	if cfg.roof {
		postX := r * 0.94
		eaveY := archApexY + 0.12
		postW := math.Max(0.08, r*0.13)
		for _, side := range []float64{-1, 1} {
			mwelAddBox(b.buckets[mwelMatStone], side*postX, wh+(eaveY-wh)*0.5, 0, postW, eaveY-wh, postW, 0, 0, 0)
		}
		mwelAddGableRoof(b, postX, eaveY, r, postW)
	}
	_ = rng
}

// ---------------------------------------------------------------------------
// Style 3: Oriental (Octagonal stone basin + curved pagoda-eave timber canopy)
// ---------------------------------------------------------------------------

func mwelBuildOriental(b *mwelBuilder, cfg mwelNormalizedOpts, rng *mwelRNG) {
	r := cfg.radius
	wh := cfg.wallHeight
	innerR := r * 0.68
	sides := 8 // Classic octagonal stone basin

	// Stepped octagonal base plinth grounded at Y = 0.
	plinthH := math.Min(0.11, wh*0.15)
	mwelAddAnnularRing(b.buckets[mwelMatStone], 0, plinthH, innerR*0.92, r*1.14, sides, math.Pi/8)

	// Octagonal stone basin wall.
	rimH := math.Min(0.10, wh*0.13)
	mwelAddAnnularRing(b.buckets[mwelMatStone], plinthH, wh-rimH, innerR, r, sides, math.Pi/8)

	// Overhanging beveled octagonal stone rim.
	mwelAddAnnularRing(b.buckets[mwelMatStone], wh-rimH, wh, innerR*0.95, r*1.08, sides, math.Pi/8)

	// Corner stone pilasters on the 4 diagonal corners.
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		px := math.Cos(ang) * r * 0.98
		pz := math.Sin(ang) * r * 0.98
		mwelAddBox(b.buckets[mwelMatStone], px, wh*0.5, pz, r*0.13, wh, r*0.13, 0, -ang, 0)
	}

	// Recessed water disc.
	waterY := wh * 0.38
	mwelAddDisc(b.buckets[mwelMatWater], waterY, innerR*0.98, sides, true)

	// 4 corner timber columns rising from the basin corners.
	postR := math.Max(0.045, r*0.068)
	postH := math.Max(1.25, r*1.75)
	colOffset := r * 0.72
	eaveY := wh + postH

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * colOffset
			cz := sz * colOffset
			// Stone column plinth block.
			mwelAddBox(b.buckets[mwelMatStone], cx, wh+0.04, cz, postR*2.8, 0.08, postR*2.8, 0, 0, 0)
			// Cylindrical lacquered timber column.
			mwelAddCylinderY(b.buckets[mwelMatWood], cx, wh+0.08, eaveY, cz, postR, postR*0.92, 10)
			// Stepped dougong-style corner bracket tiers under the eaves.
			mwelAddBox(b.buckets[mwelMatWood], cx, eaveY-0.08, cz, postR*3.4, 0.06, postR*3.4, 0, 0, 0)
			mwelAddBox(b.buckets[mwelMatWood], cx, eaveY-0.02, cz, postR*4.4, 0.06, postR*4.4, 0, 0, 0)
		}
	}

	// Perimeter timber tie beams at eave level.
	beamW := postR * 1.6
	beamSpan := colOffset*2 + postR*2.8
	mwelAddBox(b.buckets[mwelMatWood], 0, eaveY-0.14, colOffset, beamSpan, beamW, beamW, 0, 0, 0)
	mwelAddBox(b.buckets[mwelMatWood], 0, eaveY-0.14, -colOffset, beamSpan, beamW, beamW, 0, 0, 0)
	mwelAddBox(b.buckets[mwelMatWood], colOffset, eaveY-0.14, 0, beamW, beamW, beamSpan, 0, 0, 0)
	mwelAddBox(b.buckets[mwelMatWood], -colOffset, eaveY-0.14, 0, beamW, beamW, beamSpan, 0, 0, 0)

	// Central crossbeam for pulley and bucket.
	if cfg.bucket {
		beamY := eaveY - 0.18
		mwelAddBox(b.buckets[mwelMatWood], 0, beamY, 0, colOffset*2, beamW*0.9, beamW*0.9, 0, 0, 0)
		pulleyR := math.Max(0.065, r*0.10)
		pulleyY := beamY - pulleyR - beamW*0.4
		mwelAddBox(b.buckets[mwelMatMetal], 0, beamY-beamW*0.5, 0, beamW*0.5, pulleyR*1.4, beamW*0.9, 0, 0, 0)
		mwelAddCylinderAxisZ(b.buckets[mwelMatWood], 0, pulleyY, 0, pulleyR, beamW*0.7, 12)

		bucketTopY := wh + (pulleyY-wh)*0.18
		if bucketTopY < waterY+0.25 {
			bucketTopY = waterY + 0.25
		}
		ropeR := math.Max(0.012, r*0.018)
		mwelAddCylinderY(b.buckets[mwelMatRope], 0, bucketTopY, pulleyY, 0, ropeR, ropeR, 8)
		mwelAddWoodenBucket(b, 0, bucketTopY, r*0.23, r*0.18, r*0.30)
	}

	// Curved pagoda-eave timber canopy roof.
	if cfg.roof {
		mwelAddPagodaRoof(b, colOffset, eaveY, r)
	}
	_ = rng
}

// ---------------------------------------------------------------------------
// Style 4: Desert (Plastered mudbrick circular well + A-frame pulley + clay jar)
// ---------------------------------------------------------------------------

func mwelBuildDesert(b *mwelBuilder, cfg mwelNormalizedOpts, rng *mwelRNG) {
	r := cfg.radius
	wh := cfg.wallHeight * 0.85 // Desert wells sit slightly lower and broader
	if wh < 0.25 {
		wh = 0.25
	}
	innerR := r * 0.65
	segs := cfg.segments

	// Softly tapered plastered mudbrick base skirt grounded at Y = 0.
	skirtH := wh * 0.28
	mwelAddBeveledAnnularRing(b.buckets[mwelMatStone], 0, skirtH, innerR*0.95, r*1.16, innerR, r*1.04, segs)

	// Main plastered sandstone/mudbrick circular wall with subtle organic jitter.
	lipH := math.Min(0.11, wh*0.18)
	bodyY1 := math.Max(skirtH+0.08, wh-lipH)
	mwelAddJitteredAnnularRing(b.buckets[mwelMatStone], skirtH, bodyY1, innerR, r*1.02, segs, 0.025*r, rng)

	// Thick rounded mudbrick coping lip.
	mwelAddBeveledAnnularRing(b.buckets[mwelMatStone], bodyY1, bodyY1+lipH*0.55, innerR, r*1.02, innerR*0.96, r*1.07, segs)
	mwelAddBeveledAnnularRing(b.buckets[mwelMatStone], bodyY1+lipH*0.55, wh, innerR*0.96, r*1.07, innerR*1.02, r*1.00, segs)

	// Recessed dark water surface.
	waterY := wh * 0.30
	mwelAddDisc(b.buckets[mwelMatWater], waterY, innerR*0.99, segs, true)

	// Wooden A-frame pulley structure on ±X sides.
	frameX := r * 1.12
	frameSpreadZ := r * 0.62
	apexY := wh + math.Max(1.10, r*1.45)
	poleR := math.Max(0.036, r*0.055)

	for _, side := range []float64{-1, 1} {
		ax := side * frameX
		// Two leaning A-frame poles meeting at apex (ax, apexY, 0).
		mwelAddStrut(b.buckets[mwelMatWood], [3]float64{ax, 0, -frameSpreadZ}, [3]float64{ax * 0.92, apexY, 0}, poleR, 8)
		mwelAddStrut(b.buckets[mwelMatWood], [3]float64{ax, 0, frameSpreadZ}, [3]float64{ax * 0.92, apexY, 0}, poleR, 8)
		// Horizontal mid crossbar on each A-frame leg pair.
		midY := wh * 0.95
		frac := midY / apexY
		zHalf := frameSpreadZ * (1.0 - frac) * 1.05
		mwelAddStrut(b.buckets[mwelMatWood], [3]float64{ax * (1 - 0.08*frac), midY, -zHalf}, [3]float64{ax * (1 - 0.08*frac), midY, zHalf}, poleR*0.72, 8)
	}

	// Horizontal top pulley beam spanning between the A-frame apexes.
	beamHalfX := frameX * 1.08
	mwelAddStrut(b.buckets[mwelMatWood], [3]float64{-beamHalfX, apexY - poleR*0.8, 0}, [3]float64{beamHalfX, apexY - poleR*0.8, 0}, poleR*1.05, 10)

	// Pulley wheel, hanging rope, and terracotta clay water jar.
	if cfg.bucket {
		beamY := apexY - poleR*0.8
		pulleyR := math.Max(0.065, r*0.10)
		pulleyY := beamY - pulleyR - poleR*0.6
		mwelAddBox(b.buckets[mwelMatWood], 0, beamY-poleR*0.9, 0, poleR*1.1, pulleyR*1.4, poleR*1.6, 0, 0, 0)
		mwelAddCylinderAxisZ(b.buckets[mwelMatWood], 0, pulleyY, 0, pulleyR, poleR*1.0, 12)

		jarTopY := wh + (pulleyY-wh)*0.20
		if jarTopY < waterY+0.30 {
			jarTopY = waterY + 0.30
		}
		ropeR := math.Max(0.012, r*0.018)
		mwelAddCylinderY(b.buckets[mwelMatRope], 0, jarTopY, pulleyY, 0, ropeR, ropeR, 8)
		mwelAddClayJar(b, 0, jarTopY, r*0.21, r*0.36)
	}

	// Optional desert sun-shade reed pergola roof when -roof=true.
	if cfg.roof {
		pergolaY := apexY + poleR*0.9
		spanX := frameX * 2.35
		spanZ := r * 2.1
		// Cross rafters and woven reed mat panel.
		slatCount := 7
		for i := 0; i < slatCount; i++ {
			t := float64(i)/float64(slatCount-1) - 0.5
			mwelAddBox(b.buckets[mwelMatWood], t*spanX*0.88, pergolaY, 0, poleR*0.9, poleR*0.9, spanZ, 0, 0, 0)
		}
		mwelAddBox(b.buckets[mwelMatRoof], 0, pergolaY+poleR*0.75, 0, spanX, 0.045, spanZ*0.96, 0, 0, 0)
	}
}

// ---------------------------------------------------------------------------
// Style 5: Ruined (Broken stone wellhead, missing stones, snapped timber)
// ---------------------------------------------------------------------------

func mwelBuildRuined(b *mwelBuilder, cfg mwelNormalizedOpts, rng *mwelRNG) {
	r := cfg.radius
	wh := cfg.wallHeight
	innerR := r * 0.68
	segs := cfg.segments

	// Cracked/weathered base plinth grounded at Y = 0.
	plinthH := math.Min(0.09, wh*0.13)
	mwelAddJitteredAnnularRing(b.buckets[mwelMatStone], 0, plinthH, innerR*0.92, r*1.09, segs, 0.03*r, rng)

	// Staggered masonry courses with deterministic missing blocks on upper courses.
	wallSpan := math.Max(0.14, wh-plinthH)
	courses := int(math.Round(wallSpan / 0.16))
	if courses < 3 {
		courses = 3
	}
	courseH := wallSpan / float64(courses)
	blocksPerCourse := segs
	if blocksPerCourse < 8 {
		blocksPerCourse = 8
	}

	// Pick a primary breach azimuth deterministically from seed.
	breachAngle := rng.Float64() * 2 * math.Pi

	for c := 0; c < courses; c++ {
		y0 := plinthH + float64(c)*courseH
		y1 := y0 + courseH*0.94
		phase := 0.0
		if c%2 == 1 {
			phase = math.Pi / float64(blocksPerCourse)
		}
		for i := 0; i < blocksPerCourse; i++ {
			a0 := phase + 2*math.Pi*float64(i)/float64(blocksPerCourse)
			a1 := phase + 2*math.Pi*float64(i+1)/float64(blocksPerCourse)
			midA := 0.5 * (a0 + a1)
			angDist := math.Abs(math.Atan2(math.Sin(midA-breachAngle), math.Cos(midA-breachAngle)))

			// Top course misses ~40% of stones; second-from-top misses stones near breach.
			if c == courses-1 && (angDist < 1.15 || rng.Float64() < 0.25) {
				continue
			}
			if c == courses-2 && angDist < 0.62 {
				continue
			}

			gap := (a1 - a0) * 0.05
			jitterR := (rng.Float64() - 0.5) * 0.055 * r
			jitterY := (rng.Float64() - 0.5) * 0.015 * courseH
			mwelAddWedgeBlock(
				b.buckets[mwelMatStone],
				a0+gap, a1-gap,
				y0+jitterY, y1+jitterY,
				innerR, r+jitterR,
			)
		}
	}

	// Fallen rubble stone blocks resting on Y = 0 around the breached side.
	rubbleCount := 5 + int(rng.Float64()*4)
	for i := 0; i < rubbleCount; i++ {
		ang := breachAngle + (rng.Float64()-0.5)*1.9
		dist := r*1.16 + rng.Float64()*r*0.42
		bw := r * (0.18 + rng.Float64()*0.14)
		bh := courseH * (0.65 + rng.Float64()*0.45)
		bd := r * (0.14 + rng.Float64()*0.12)
		yaw := rng.Float64() * 2 * math.Pi
		mwelAddBox(b.buckets[mwelMatStone], math.Cos(ang)*dist, bh*0.5, math.Sin(ang)*dist, bw, bh, bd, 0, yaw, 0)
	}

	// Deep dark recessed water plane inside the shaft.
	waterY := wh * 0.24
	mwelAddDisc(b.buckets[mwelMatWater], waterY, innerR*0.99, segs, true)

	// Snapped and tilted timber posts on ±X.
	postW := math.Max(0.08, r*0.14)
	postX := r * 0.88
	// Left post: snapped off low with splintered angled top.
	leftH := math.Max(0.42, r*0.65)
	mwelAddBox(b.buckets[mwelMatWood], -postX, wh*0.5+leftH*0.5, 0, postW, wh*0.5+leftH, postW, 0.04, 0.06, 0.08)
	// Right post: taller but leaning inward/outward with age.
	rightH := math.Max(1.05, r*1.45)
	mwelAddBox(b.buckets[mwelMatWood], postX, wh*0.5+rightH*0.5, 0, postW, wh*0.5+rightH, postW, -0.05, -0.04, -0.14)

	// Optional crooked broken winch beam + dangling rope + tilted bucket.
	if cfg.bucket {
		// Crooked timber stub jutting from the taller right post.
		beamY := wh + rightH*0.46
		mwelAddStrut(
			b.buckets[mwelMatWood],
			[3]float64{postX * 0.92, beamY, 0},
			[3]float64{-postX * 0.18, beamY - 0.16, 0.04},
			postW*0.42, 8,
		)
		ropeTopY := beamY - 0.10
		bucketTopY := waterY + 0.26
		if bucketTopY > ropeTopY-0.12 {
			bucketTopY = ropeTopY - 0.12
		}
		ropeR := math.Max(0.012, r*0.018)
		mwelAddCylinderY(b.buckets[mwelMatRope], 0.12*r, bucketTopY, ropeTopY, 0.02, ropeR, ropeR, 8)
		mwelAddWoodenBucket(b, 0.12*r, bucketTopY, r*0.22, r*0.17, r*0.28)
	}

	// Optional partially collapsed roof remnant if -roof=true.
	if cfg.roof {
		remY := wh + rightH*0.92
		mwelAddBox(b.buckets[mwelMatRoof], postX*0.35, remY, 0, r*1.25, 0.06, r*1.45, 0.18, 0.08, -0.32)
	}
}

// ---------------------------------------------------------------------------
// Shared architectural sub-assemblies (winch, bucket, clay jar, roofs)
// ---------------------------------------------------------------------------

func mwelAddWinchAndBucket(b *mwelBuilder, postX, winchY, wh, waterY, r, postW float64) {
	rollerR := math.Max(0.055, r*0.085)
	rollerLen := postX*2 - postW*0.6

	// Horizontal wooden roller cylinder spanning along X.
	mwelAddCylinderAxisX(b.buckets[mwelMatWood], 0, winchY, 0, rollerR, rollerLen, 12)

	// Iron axle rod extending past the +X post for the crank handle.
	axleR := rollerR * 0.28
	axleExt := postW*1.6 + 0.14
	mwelAddCylinderAxisX(b.buckets[mwelMatMetal], axleExt*0.25, winchY, 0, axleR, postX*2+axleExt, 8)

	// Crank arm + grip handle on the +X side.
	crankX := postX + postW*0.8 + 0.08
	crankArmLen := math.Max(0.18, r*0.28)
	mwelAddBox(b.buckets[mwelMatMetal], crankX, winchY-crankArmLen*0.5, 0, axleR*1.6, crankArmLen, axleR*1.6, 0, 0, 0)
	mwelAddCylinderAxisX(b.buckets[mwelMatWood], crankX+0.09, winchY-crankArmLen+axleR, 0, axleR*1.5, 0.16, 8)

	// Coiled rope wraps around center of roller.
	coilR := rollerR * 1.18
	mwelAddCylinderAxisX(b.buckets[mwelMatRope], 0, winchY, 0, coilR, rollerLen*0.28, 12)

	// Hanging rope down into well shaft.
	bucketTopY := wh + (winchY-wh)*0.15
	if bucketTopY < waterY+0.30 {
		bucketTopY = waterY + 0.30
	}
	ropeR := math.Max(0.012, r*0.018)
	mwelAddCylinderY(b.buckets[mwelMatRope], 0, bucketTopY, winchY, 0, ropeR, ropeR, 8)

	// Suspended wooden stave bucket with iron bands and bail handle.
	mwelAddWoodenBucket(b, 0, bucketTopY, r*0.24, r*0.18, r*0.32)
}

func mwelAddWoodenBucket(b *mwelBuilder, cx, topY, topR, botR, h float64) {
	if h < 0.14 {
		h = 0.14
	}
	botY := topY - h
	segs := 12
	wallT := math.Max(0.015, topR*0.10)

	// Outer tapered wooden wall + inner wall + bottom disc.
	mwelAddBeveledAnnularRing(b.buckets[mwelMatWood], botY, topY, botR-wallT, botR, topR-wallT, topR, segs)
	mwelAddDisc(b.buckets[mwelMatWood], botY+wallT*0.6, botR-wallT*0.5, segs, true)
	mwelAddDisc(b.buckets[mwelMatWood], botY, botR, segs, false)

	// Two iron hoop bands around the bucket exterior.
	for _, frac := range []float64{0.25, 0.78} {
		by := botY + h*frac
		br := botR + (topR-botR)*frac
		mwelAddAnnularRing(b.buckets[mwelMatMetal], by-0.012, by+0.012, br*0.98, br+0.008, segs, 0)
	}

	// Iron bail handle arching above the bucket rim to meet the rope.
	bailR := topR * 0.96
	bailSegs := 8
	for i := 0; i < bailSegs; i++ {
		t0 := math.Pi * float64(i) / float64(bailSegs)
		t1 := math.Pi * float64(i+1) / float64(bailSegs)
		p0 := [3]float64{cx - bailR*math.Cos(t0), topY + bailR*0.65*math.Sin(t0), 0}
		p1 := [3]float64{cx - bailR*math.Cos(t1), topY + bailR*0.65*math.Sin(t1), 0}
		mwelAddStrut(b.buckets[mwelMatMetal], p0, p1, 0.009, 6)
	}
}

func mwelAddClayJar(b *mwelBuilder, cx, topY, bellyR, h float64) {
	if h < 0.18 {
		h = 0.18
	}
	botY := topY - h
	segs := 12
	// Profile rings (height fraction -> radius fraction) for an amphora/clay water jar.
	profile := [][2]float64{
		{0.00, 0.42},
		{0.18, 0.78},
		{0.48, 1.00},
		{0.76, 0.62},
		{0.90, 0.50},
		{1.00, 0.62},
	}
	for i := 0; i < len(profile)-1; i++ {
		y0 := botY + profile[i][0]*h
		y1 := botY + profile[i+1][0]*h
		r0 := bellyR * profile[i][1]
		r1 := bellyR * profile[i+1][1]
		mwelAddCylinderY(b.buckets[mwelMatClay], cx, y0, y1, 0, r0, r1, segs)
	}
	mwelAddDisc(b.buckets[mwelMatClay], botY, bellyR*profile[0][1], segs, false)
	mwelAddDisc(b.buckets[mwelMatClay], topY, bellyR*profile[len(profile)-1][1], segs, true)

	// Rope sling knotted around jar neck.
	neckY := botY + h*0.86
	mwelAddAnnularRing(b.buckets[mwelMatRope], neckY-0.015, neckY+0.015, bellyR*0.48, bellyR*0.58, segs, 0)
}

func mwelAddGableRoof(b *mwelBuilder, postX, eaveY, r, postW float64) {
	roofSpanX := postX*2 + r*0.72
	halfDepthZ := r * 1.18
	roofPeakH := math.Max(0.55, r*0.78)
	slopeLen := math.Sqrt(halfDepthZ*halfDepthZ + roofPeakH*roofPeakH)
	slopeAngle := math.Atan2(roofPeakH, halfDepthZ)
	thick := 0.055

	// Two pitched roof planes with overlapping shingle tiers.
	shingleTiers := 4
	for _, sideZ := range []float64{-1, 1} {
		// Under-sheathing board.
		midZ := sideZ * halfDepthZ * 0.5
		midY := eaveY + roofPeakH*0.5
		mwelAddBox(b.buckets[mwelMatWood], 0, midY-0.02, midZ, roofSpanX*0.97, thick*0.7, slopeLen, sideZ*slopeAngle, 0, 0)

		// Layered shingle courses from eave to ridge.
		tierLen := slopeLen / float64(shingleTiers)
		for t := 0; t < shingleTiers; t++ {
			frac := (float64(t) + 0.5) / float64(shingleTiers)
			tz := sideZ * halfDepthZ * (1.0 - frac)
			ty := eaveY + roofPeakH*frac + 0.025 + float64(t)*0.004
			mwelAddBox(b.buckets[mwelMatRoof], 0, ty, tz, roofSpanX, thick*0.65, tierLen*1.12, sideZ*(slopeAngle-0.03), 0, 0)
		}
	}

	// Ridge cap beam along X at the roof peak.
	mwelAddBox(b.buckets[mwelMatWood], 0, eaveY+roofPeakH+0.04, 0, roofSpanX+0.06, 0.09, 0.11, 0, 0, 0)

	// Triangular gable end infill panels at ±postX.
	for _, sideX := range []float64{-1, 1} {
		gx := sideX * postX
		mwelAddTriPrismX(b.buckets[mwelMatWood], gx-postW*0.35, gx+postW*0.35, eaveY, eaveY+roofPeakH, halfDepthZ*0.92)
	}
}

func mwelAddPagodaRoof(b *mwelBuilder, colOffset, eaveY, r float64) {
	// 4-sided curved pagoda roof built as 3 stacked flared pyramid tiers.
	tiers := []struct {
		y0, y1 float64
		w0, w1 float64
	}{
		{eaveY - 0.02, eaveY + r*0.24, colOffset*2 + r*1.15, colOffset*2 + r*0.48},
		{eaveY + r*0.22, eaveY + r*0.56, colOffset*2 + r*0.52, colOffset*2 - r*0.18},
		{eaveY + r*0.54, eaveY + r*0.86, colOffset*2 - r*0.14, r * 0.24},
	}
	for _, tr := range tiers {
		r0 := tr.w0 * 0.5 * math.Sqrt2
		r1 := tr.w1 * 0.5 * math.Sqrt2
		mwelAddCylinderY(b.buckets[mwelMatRoof], 0, tr.y0, tr.y1, 0, r0, r1, 4)
		mwelAddDisc(b.buckets[mwelMatWood], tr.y0, r0*0.96, 4, false)
	}
	// Upturned corner eave tips along the 4 diagonal axes.
	tipY := eaveY + 0.06
	tipDist := (colOffset*2 + r*1.15) * 0.5
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		tx := math.Cos(ang) * tipDist * 1.32
		tz := math.Sin(ang) * tipDist * 1.32
		mwelAddBox(b.buckets[mwelMatRoof], tx, tipY, tz, r*0.28, 0.055, r*0.14, 0, -ang, 0.28)
	}
	// Top roof cap & ornamental finial.
	apexY := eaveY + r*0.86
	mwelAddDisc(b.buckets[mwelMatRoof], apexY, r*0.24*0.5*math.Sqrt2, 4, true)
	mwelAddCone(b.buckets[mwelMatMetal], 0, apexY, 0, r*0.10, r*0.28, 8)
}

// ---------------------------------------------------------------------------
// Primitive geometry builders (outward unit normals + clean UVs)
// ---------------------------------------------------------------------------

func mwelAddQuad(bk *mwelBucket, p0, p1, p2, p3, n [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	nx, ny, nz := mwelNormalize3(n[0], n[1], n[2])
	// Verify CCW winding agrees with outward normal n; swap p1/p3 if inverted.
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

func mwelAddTri(bk *mwelBucket, p0, p1, p2, n [3]float64, uv0, uv1, uv2 [2]float64) {
	nx, ny, nz := mwelNormalize3(n[0], n[1], n[2])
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

// mwelAddBox emits an oriented box centered at (cx, cy, cz) with dimensions (sx, sy, sz)
// and Euler rotations rx, ry, rz (applied X -> Y -> Z).
func mwelAddBox(bk *mwelBucket, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	xf := func(lx, ly, lz float64) [3]float64 {
		p := mwelRotateXYZ([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{p[0] + cx, p[1] + cy, p[2] + cz}
	}
	xn := func(nx, ny, nz float64) [3]float64 {
		return mwelRotateXYZ([3]float64{nx, ny, nz}, rx, ry, rz)
	}

	// +X, -X, +Y, -Y, +Z, -Z faces.
	mwelAddQuad(bk, xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), xn(1, 0, 0),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	mwelAddQuad(bk, xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), xn(-1, 0, 0),
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy})
	mwelAddQuad(bk, xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), xn(0, 1, 0),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	mwelAddQuad(bk, xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), xn(0, -1, 0),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	mwelAddQuad(bk, xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), xn(0, 0, 1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
	mwelAddQuad(bk, xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), xn(0, 0, -1),
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy})
}

// mwelAddWedgeBlock emits an arc-segment stone block spanning angles [a0, a1], height [y0, y1],
// and radii [innerR, outerR].
func mwelAddWedgeBlock(bk *mwelBucket, a0, a1, y0, y1, innerR, outerR float64) {
	c0, s0 := math.Cos(a0), math.Sin(a0)
	c1, s1 := math.Cos(a1), math.Sin(a1)
	midA := 0.5 * (a0 + a1)
	cm, sm := math.Cos(midA), math.Sin(midA)

	i0b := [3]float64{c0 * innerR, y0, s0 * innerR}
	i1b := [3]float64{c1 * innerR, y0, s1 * innerR}
	i0t := [3]float64{c0 * innerR, y1, s0 * innerR}
	i1t := [3]float64{c1 * innerR, y1, s1 * innerR}

	o0b := [3]float64{c0 * outerR, y0, s0 * outerR}
	o1b := [3]float64{c1 * outerR, y0, s1 * outerR}
	o0t := [3]float64{c0 * outerR, y1, s0 * outerR}
	o1t := [3]float64{c1 * outerR, y1, s1 * outerR}

	arcW := (a1 - a0) * outerR
	h := y1 - y0
	thick := outerR - innerR

	// Outer face.
	mwelAddQuad(bk, o0b, o1b, o1t, o0t, [3]float64{cm, 0, sm},
		[2]float64{0, 0}, [2]float64{arcW, 0}, [2]float64{arcW, h}, [2]float64{0, h})
	// Inner face.
	mwelAddQuad(bk, i1b, i0b, i0t, i1t, [3]float64{-cm, 0, -sm},
		[2]float64{0, 0}, [2]float64{arcW, 0}, [2]float64{arcW, h}, [2]float64{0, h})
	// Top face.
	mwelAddQuad(bk, i0t, o0t, o1t, i1t, [3]float64{0, 1, 0},
		[2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, arcW}, [2]float64{0, arcW})
	// Bottom face.
	mwelAddQuad(bk, o0b, i0b, i1b, o1b, [3]float64{0, -1, 0},
		[2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, arcW}, [2]float64{0, arcW})
	// Side caps at a0 and a1.
	mwelAddQuad(bk, i0b, o0b, o0t, i0t, [3]float64{s0, 0, -c0},
		[2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, h}, [2]float64{0, h})
	mwelAddQuad(bk, o1b, i1b, i1t, o1t, [3]float64{-s1, 0, c1},
		[2]float64{0, 0}, [2]float64{thick, 0}, [2]float64{thick, h}, [2]float64{0, h})
}

func mwelAddAnnularRing(bk *mwelBucket, y0, y1, innerR, outerR float64, segs int, phase float64) {
	mwelAddBeveledAnnularRingPhase(bk, y0, y1, innerR, outerR, innerR, outerR, segs, phase)
}

func mwelAddBeveledAnnularRing(bk *mwelBucket, y0, y1, innerR0, outerR0, innerR1, outerR1 float64, segs int) {
	mwelAddBeveledAnnularRingPhase(bk, y0, y1, innerR0, outerR0, innerR1, outerR1, segs, 0)
}

func mwelAddBeveledAnnularRingPhase(bk *mwelBucket, y0, y1, innerR0, outerR0, innerR1, outerR1 float64, segs int, phase float64) {
	h := y1 - y0
	for i := 0; i < segs; i++ {
		a0 := phase + 2*math.Pi*float64(i)/float64(segs)
		a1 := phase + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		o0b := [3]float64{c0 * outerR0, y0, s0 * outerR0}
		o1b := [3]float64{c1 * outerR0, y0, s1 * outerR0}
		o0t := [3]float64{c0 * outerR1, y1, s0 * outerR1}
		o1t := [3]float64{c1 * outerR1, y1, s1 * outerR1}

		i0b := [3]float64{c0 * innerR0, y0, s0 * innerR0}
		i1b := [3]float64{c1 * innerR0, y0, s1 * innerR0}
		i0t := [3]float64{c0 * innerR1, y1, s0 * innerR1}
		i1t := [3]float64{c1 * innerR1, y1, s1 * innerR1}

		// Outward sloped normal for outer wall.
		drOut := outerR0 - outerR1
		mwelAddQuad(bk, o0b, o1b, o1t, o0t, [3]float64{cm * h, drOut, sm * h},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		// Inward sloped normal for inner wall.
		drIn := innerR1 - innerR0
		mwelAddQuad(bk, i1b, i0b, i0t, i1t, [3]float64{-cm * h, drIn, -sm * h},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		// Top ring cap.
		mwelAddQuad(bk, i0t, o0t, o1t, i1t, [3]float64{0, 1, 0},
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		// Bottom ring cap.
		mwelAddQuad(bk, o0b, i0b, i1b, o1b, [3]float64{0, -1, 0},
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
}

func mwelAddJitteredAnnularRing(bk *mwelBucket, y0, y1, innerR, outerR float64, segs int, jitter float64, rng *mwelRNG) {
	outerBot := make([]float64, segs)
	outerTop := make([]float64, segs)
	for i := 0; i < segs; i++ {
		outerBot[i] = outerR + (rng.Float64()-0.5)*2*jitter
		outerTop[i] = outerR + (rng.Float64()-0.5)*2*jitter
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		o0b := [3]float64{c0 * outerBot[i], y0, s0 * outerBot[i]}
		o1b := [3]float64{c1 * outerBot[j], y0, s1 * outerBot[j]}
		o0t := [3]float64{c0 * outerTop[i], y1, s0 * outerTop[i]}
		o1t := [3]float64{c1 * outerTop[j], y1, s1 * outerTop[j]}

		i0b := [3]float64{c0 * innerR, y0, s0 * innerR}
		i1b := [3]float64{c1 * innerR, y0, s1 * innerR}
		i0t := [3]float64{c0 * innerR, y1, s0 * innerR}
		i1t := [3]float64{c1 * innerR, y1, s1 * innerR}

		mwelAddQuad(bk, o0b, o1b, o1t, o0t, [3]float64{cm, 0, sm},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		mwelAddQuad(bk, i1b, i0b, i0t, i1t, [3]float64{-cm, 0, -sm},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		mwelAddQuad(bk, i0t, o0t, o1t, i1t, [3]float64{0, 1, 0},
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
		mwelAddQuad(bk, o0b, i0b, i1b, o1b, [3]float64{0, -1, 0},
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
}

func mwelAddDisc(bk *mwelBucket, y, r float64, segs int, faceUp bool) {
	ny := 1.0
	if !faceUp {
		ny = -1.0
	}
	center := [3]float64{0, y, 0}
	phase := 0.0
	if segs == 4 {
		phase = math.Pi * 0.25
	} else if segs == 8 {
		phase = math.Pi / 8
	}
	for i := 0; i < segs; i++ {
		a0 := phase + 2*math.Pi*float64(i)/float64(segs)
		a1 := phase + 2*math.Pi*float64(i+1)/float64(segs)
		p0 := [3]float64{math.Cos(a0) * r, y, math.Sin(a0) * r}
		p1 := [3]float64{math.Cos(a1) * r, y, math.Sin(a1) * r}
		uv0 := [2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)}
		uv1 := [2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)}
		mwelAddTri(bk, center, p0, p1, [3]float64{0, ny, 0}, [2]float64{0.5, 0.5}, uv0, uv1)
	}
}

func mwelAddCylinderY(bk *mwelBucket, cx, y0, y1, cz, r0, r1 float64, segs int) {
	phase := 0.0
	if segs == 4 {
		phase = math.Pi * 0.25
	}
	h := y1 - y0
	dr := r0 - r1
	for i := 0; i < segs; i++ {
		a0 := phase + 2*math.Pi*float64(i)/float64(segs)
		a1 := phase + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		cm, sm := math.Cos(midA), math.Sin(midA)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p0b := [3]float64{cx + c0*r0, y0, cz + s0*r0}
		p1b := [3]float64{cx + c1*r0, y0, cz + s1*r0}
		p0t := [3]float64{cx + c0*r1, y1, cz + s0*r1}
		p1t := [3]float64{cx + c1*r1, y1, cz + s1*r1}

		mwelAddQuad(bk, p0b, p1b, p1t, p0t, [3]float64{cm * h, dr, sm * h},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
	}
}

func mwelAddCylinderAxisX(bk *mwelBucket, cx, cy, cz, r, length float64, segs int) {
	x0, x1 := cx-length*0.5, cx+length*0.5
	c0 := [3]float64{x0, cy, cz}
	c1 := [3]float64{x1, cy, cz}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		cos0, sin0 := math.Cos(a0), math.Sin(a0)
		cos1, sin1 := math.Cos(a1), math.Sin(a1)
		midA := 0.5 * (a0 + a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		p00 := [3]float64{x0, cy + cos0*r, cz + sin0*r}
		p01 := [3]float64{x0, cy + cos1*r, cz + sin1*r}
		p10 := [3]float64{x1, cy + cos0*r, cz + sin0*r}
		p11 := [3]float64{x1, cy + cos1*r, cz + sin1*r}

		mwelAddQuad(bk, p00, p10, p11, p01, [3]float64{0, math.Cos(midA), math.Sin(midA)},
			[2]float64{0, u0}, [2]float64{1, u0}, [2]float64{1, u1}, [2]float64{0, u1})
		mwelAddTri(bk, c0, p01, p00, [3]float64{-1, 0, 0}, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		mwelAddTri(bk, c1, p10, p11, [3]float64{1, 0, 0}, [2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

func mwelAddCylinderAxisZ(bk *mwelBucket, cx, cy, cz, r, length float64, segs int) {
	z0, z1 := cz-length*0.5, cz+length*0.5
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

		mwelAddQuad(bk, p00, p01, p11, p10, [3]float64{math.Cos(midA), math.Sin(midA), 0},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		mwelAddTri(bk, c0, p01, p00, [3]float64{0, 0, -1}, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		mwelAddTri(bk, c1, p10, p11, [3]float64{0, 0, 1}, [2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

func mwelAddCone(bk *mwelBucket, cx, y0, cz, r, h float64, segs int) {
	apex := [3]float64{cx, y0 + h, cz}
	baseC := [3]float64{cx, y0, cz}
	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		midA := 0.5 * (a0 + a1)
		p0 := [3]float64{cx + math.Cos(a0)*r, y0, cz + math.Sin(a0)*r}
		p1 := [3]float64{cx + math.Cos(a1)*r, y0, cz + math.Sin(a1)*r}
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		mwelAddTri(bk, p0, p1, apex, [3]float64{math.Cos(midA) * h, r, math.Sin(midA) * h},
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{0.5 * (u0 + u1), 1})
		mwelAddTri(bk, baseC, p1, p0, [3]float64{0, -1, 0},
			[2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
	}
}

// mwelAddStrut emits a capped cylinder connecting p0 to p1 with radius r.
func mwelAddStrut(bk *mwelBucket, p0, p1 [3]float64, r float64, segs int) {
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length <= 1e-8 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Build orthonormal frame (u, v) perpendicular to axis a.
	var up [3]float64
	if math.Abs(ay) < 0.9 {
		up = [3]float64{0, 1, 0}
	} else {
		up = [3]float64{1, 0, 0}
	}
	ux, uy, uz := mwelNormalize3(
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
		mwelAddQuad(bk, q00, q01, q11, q10, nm,
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length}, [2]float64{u0, length})
		mwelAddTri(bk, p0, q01, q00, [3]float64{-ax, -ay, -az},
			[2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		mwelAddTri(bk, p1, q10, q11, [3]float64{ax, ay, az},
			[2]float64{0.5, 0.5}, [2]float64{u0, 0}, [2]float64{u1, 0})
	}
}

func mwelAddTriPrismX(bk *mwelBucket, x0, x1, baseY, peakY, halfZ float64) {
	a0 := [3]float64{x0, baseY, -halfZ}
	b0 := [3]float64{x0, baseY, halfZ}
	c0 := [3]float64{x0, peakY, 0}

	a1 := [3]float64{x1, baseY, -halfZ}
	b1 := [3]float64{x1, baseY, halfZ}
	c1 := [3]float64{x1, peakY, 0}

	mwelAddTri(bk, a0, b0, c0, [3]float64{-1, 0, 0}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 1})
	mwelAddTri(bk, a1, c1, b1, [3]float64{1, 0, 0}, [2]float64{0, 0}, [2]float64{0.5, 1}, [2]float64{1, 0})
	mwelAddQuad(bk, a0, a1, b1, b0, [3]float64{0, -1, 0}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1})
}

// ---------------------------------------------------------------------------
// Math, RNG, color, and atomic file helpers
// ---------------------------------------------------------------------------

func mwelRotateXYZ(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func mwelNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mwelCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwelCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwelCleanZero(v[0]), mwelCleanZero(v[1]), mwelCleanZero(v[2])}
}

func mwelIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

type mwelRNG struct {
	state uint64
}

func mwelNewRNG(seed int64) *mwelRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwelRNG{state: s}
}

func (r *mwelRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwelRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mwelParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mwelSRGBToLinear(float64(r) / 255.0),
		mwelSRGBToLinear(float64(g) / 255.0),
		mwelSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mwelSRGBToLinear(c float64) float64 {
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

func mwelWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwell-*.tmp")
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
