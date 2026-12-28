package scenespline

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural bush, vine, fern and cactus species types for BuildBush.
const (
	BushTypeShrub        = "shrub"
	BushTypeBerryBush    = "berry-bush"
	BushTypeFernCluster  = "fern-cluster"
	BushTypeIvyWall      = "ivy-wall"
	BushTypeHangingVine  = "hanging-vine"
	BushTypeDesertCactus = "desert-cactus"
)

// Supported seasonal foliage palettes for BuildBush.
const (
	BushSeasonSpring = "spring"
	BushSeasonSummer = "summer"
	BushSeasonAutumn = "autumn"
	BushSeasonWinter = "winter"
)

// Bush generator limits and defaults.
const (
	DefaultBushSeed    = 42
	DefaultBushDensity = 1.0
	MinBushDensity     = 0.1
	MaxBushDensity     = 4.0

	bushStemRoughness    = 0.86
	bushFoliageRoughness = 0.62
	bushBerryRoughness   = 0.28
	bushCactusRoughness  = 0.68
	bushSpineRoughness   = 0.78
)

// BushTypes returns all supported bush/vine/cactus types in stable order.
func BushTypes() []string {
	return []string{
		BushTypeShrub,
		BushTypeBerryBush,
		BushTypeFernCluster,
		BushTypeIvyWall,
		BushTypeHangingVine,
		BushTypeDesertCactus,
	}
}

// BushSeasons returns all supported seasonal palettes in stable order.
func BushSeasons() []string {
	return []string{
		BushSeasonSpring,
		BushSeasonSummer,
		BushSeasonAutumn,
		BushSeasonWinter,
	}
}

// BushSpec configures procedural game shrub, berry bush, fern cluster, climbing ivy,
// hanging vine, or desert cactus generation.
type BushSpec struct {
	Type    string  `json:"type,omitempty"`
	Width   float64 `json:"width,omitempty"`
	Height  float64 `json:"height,omitempty"`
	Density float64 `json:"density,omitempty"`
	Season  string  `json:"season,omitempty"`
	Seed    int64   `json:"seed"`
	// WindColors writes the wind and core-occlusion weights to COLOR_0, which glTF viewers multiply into the base colour.
	WindColors bool `json:"windColors,omitempty"`
}

// BushStats summarizes the generated procedural bush/vine/cactus mesh.
type BushStats struct {
	Type          string         `json:"type"`
	Season        string         `json:"season"`
	Seed          int64          `json:"seed"`
	Width         float64        `json:"width"`
	Height        float64        `json:"height"`
	Density       float64        `json:"density"`
	Stems         int            `json:"stems,omitempty"`
	LeafCards     int            `json:"leafCards,omitempty"`
	Berries       int            `json:"berries,omitempty"`
	Vertices      int            `json:"vertices"`
	Triangles     int            `json:"triangles"`
	Materials     []string       `json:"materials"`
	Bounds        scenecore4.Box `json:"bounds"`
	HasTangents   bool           `json:"hasTangents"`
	HasWindColors bool           `json:"hasWindColors"`
}

type bushDefaults struct {
	width  float64
	height float64
}

func bushTypeDefaults(kind string) (bushDefaults, bool) {
	switch kind {
	case BushTypeShrub:
		return bushDefaults{width: 1.4, height: 1.1}, true
	case BushTypeBerryBush:
		return bushDefaults{width: 1.5, height: 1.2}, true
	case BushTypeFernCluster:
		return bushDefaults{width: 1.2, height: 0.75}, true
	case BushTypeIvyWall:
		return bushDefaults{width: 2.0, height: 2.2}, true
	case BushTypeHangingVine:
		return bushDefaults{width: 1.4, height: 2.4}, true
	case BushTypeDesertCactus:
		return bushDefaults{width: 1.2, height: 2.2}, true
	default:
		return bushDefaults{}, false
	}
}

type bushPalette struct {
	stem    string
	foliage string
	berry   string
	cactus  string
	spine   string
}

func bushSeasonPalette(season string, seed int64) (bushPalette, bool) {
	switch season {
	case BushSeasonSpring:
		return bushPalette{
			stem:    "#5c4431",
			foliage: "#5da336",
			berry:   "#d92b3f", // bright red
			cactus:  "#568740",
			spine:   "#e5dab8",
		}, true
	case BushSeasonSummer:
		// Deterministically vary summer berries among vibrant red, blueberry, and amber by seed.
		berries := [3]string{"#cf2332", "#3554b8", "#e08b1f"}
		idx := int(uint64(seed) % 3)
		return bushPalette{
			stem:    "#523c2a",
			foliage: "#386e2a",
			berry:   berries[idx],
			cactus:  "#45753d",
			spine:   "#ddd0a8",
		}, true
	case BushSeasonAutumn:
		return bushPalette{
			stem:    "#4d3828",
			foliage: "#c46d22",
			berry:   "#df841c", // warm amber
			cactus:  "#6c783b",
			spine:   "#d6c396",
		}, true
	case BushSeasonWinter:
		return bushPalette{
			stem:    "#574b44",
			foliage: "#6d877a",
			berry:   "#3c56b0", // cool blueberry
			cactus:  "#4b6d68",
			spine:   "#e0dcd0",
		}, true
	default:
		return bushPalette{}, false
	}
}

type resolvedBushSpec struct {
	kind    string
	season  string
	seed    int64
	width   float64
	height  float64
	density float64
	palette bushPalette
}

func resolveBushSpec(spec BushSpec) (resolvedBushSpec, error) {
	kind := strings.ToLower(strings.TrimSpace(spec.Type))
	if kind == "" {
		kind = BushTypeShrub
	}
	defs, ok := bushTypeDefaults(kind)
	if !ok {
		return resolvedBushSpec{}, fmt.Errorf(
			"scene: unsupported bush type %q (want shrub, berry-bush, fern-cluster, ivy-wall, hanging-vine or desert-cactus)",
			spec.Type,
		)
	}

	season := strings.ToLower(strings.TrimSpace(spec.Season))
	if season == "" {
		season = BushSeasonSummer
	}
	palette, ok := bushSeasonPalette(season, spec.Seed)
	if !ok {
		return resolvedBushSpec{}, fmt.Errorf(
			"scene: unsupported bush season %q (want spring, summer, autumn or winter)",
			spec.Season,
		)
	}

	out := resolvedBushSpec{
		kind:    kind,
		season:  season,
		seed:    spec.Seed,
		width:   defs.width,
		height:  defs.height,
		density: DefaultBushDensity,
		palette: palette,
	}

	if spec.Width != 0 {
		if math.IsNaN(spec.Width) || math.IsInf(spec.Width, 0) || spec.Width <= 0 {
			return out, fmt.Errorf("scene: bush width must be positive, got %v", spec.Width)
		}
		out.width = spec.Width
	}
	if spec.Height != 0 {
		if math.IsNaN(spec.Height) || math.IsInf(spec.Height, 0) || spec.Height <= 0 {
			return out, fmt.Errorf("scene: bush height must be positive, got %v", spec.Height)
		}
		out.height = spec.Height
	}
	if spec.Density != 0 {
		if math.IsNaN(spec.Density) || math.IsInf(spec.Density, 0) || spec.Density < MinBushDensity || spec.Density > MaxBushDensity {
			return out, fmt.Errorf("scene: bush density must be between %.1f and %.1f, got %v", MinBushDensity, MaxBushDensity, spec.Density)
		}
		out.density = spec.Density
	}
	return out, nil
}

// bushMeshBuilder accumulates vertices with positions, normals, UVs, and COLOR_0 wind/AO weights.
// COLOR_0 packing:
//   - R (X): sway weight from pinned anchor [0..1]
//   - G (Y): radial / leaf-tip flutter weight [0..1]
//   - B (Z): per-cluster random phase [0..1]
//   - A (W): ambient occlusion (darkened inside core, bright on outer canopy) [0..1]
type bushMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	colors    []math3d.Vec4
}

func (b *bushMeshBuilder) AddVertex(pos, nrm [3]float64, uv [2]float64, sway, flutter, phase, ao float64) uint32 {
	idx := uint32(len(b.positions))
	n := scenescatter.CVecNormalize(nrm)
	if scenescatter.CVecDot(n, n) < 1e-6 {
		n = [3]float64{0, 1, 0}
	}
	b.positions = append(b.positions, math3d.Vec3{
		X: float32(pos[0]),
		Y: float32(pos[1]),
		Z: float32(pos[2]),
	})
	b.normals = append(b.normals, math3d.Vec3{
		X: float32(n[0]),
		Y: float32(n[1]),
		Z: float32(n[2]),
	})
	b.uvs = append(b.uvs, math3d.Vec2{
		X: float32(scenecore1.Clamp01(uv[0])),
		Y: float32(1 - scenecore1.Clamp01(uv[1])), // builders run V from a leaf's base to its tip, and an image has its base at the bottom, V = 1
	})
	b.colors = append(b.colors, math3d.Vec4{
		X: float32(scenecore1.Clamp01(sway)),
		Y: float32(scenecore1.Clamp01(flutter)),
		Z: float32(scenecore1.Clamp01(phase)),
		W: float32(scenecore1.Clamp01(ao)),
	})
	return idx
}

func (b *bushMeshBuilder) AddTri(i0, i1, i2 uint32) {
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *bushMeshBuilder) AddQuad(i0, i1, i2, i3 uint32) {
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

// BuildBush generates a deterministic procedural game shrub, berry bush, fern cluster,
// climbing ivy wall, ceiling-anchored hanging vine, or fluted desert cactus.
//
// All meshes carry [0,1]^2 UV0, glTF tangents, outward blended canopy normals, distinct
// stem/foliage/berry (or cactus/spine) PBR materials, and, with spec.WindColors, COLOR_0 wind + core-AO weights:
//   - R: sway weight from pinned anchor (0 at root/wall/ceiling, 1 at free tips)
//   - G: radial / tip flutter weight
//   - B: per-cluster phase [0..1]
//   - A: ambient occlusion darkening inside the core [0..1]
func BuildBush(spec BushSpec) (*sceneclothedit1.Scene, BushStats, error) {
	norm, err := resolveBushSpec(spec)
	if err != nil {
		return nil, BushStats{}, err
	}

	rng := scenevfx.NewTreeRNG(norm.seed)
	var stemB, foliageB, accentB bushMeshBuilder
	var stemsCount, leafCardsCount, berriesCount int

	switch norm.kind {
	case BushTypeShrub:
		stemsCount, leafCardsCount = buildShrubMesh(&stemB, &foliageB, norm, rng, false, nil)
	case BushTypeBerryBush:
		stemsCount, leafCardsCount = buildShrubMesh(&stemB, &foliageB, norm, rng, true, &accentB)
		berriesCount = countBerryClusters(&accentB)
	case BushTypeFernCluster:
		stemsCount, leafCardsCount = buildFernClusterMesh(&stemB, &foliageB, norm, rng)
	case BushTypeIvyWall:
		stemsCount, leafCardsCount = buildIvyWallMesh(&stemB, &foliageB, norm, rng)
	case BushTypeHangingVine:
		stemsCount, leafCardsCount = buildHangingVineMesh(&stemB, &foliageB, norm, rng)
	case BushTypeDesertCactus:
		stemsCount, leafCardsCount = buildDesertCactusMesh(&stemB, &accentB, norm, rng)
	}

	if len(stemB.positions) == 0 && len(foliageB.positions) == 0 && len(accentB.positions) == 0 {
		return nil, BushStats{}, errors.New("scene: bush generator produced no geometry")
	}

	if !spec.WindColors {
		stemB.colors, foliageB.colors, accentB.colors = nil, nil, nil
	}

	// Align pivot according to species anchor convention.
	var bounds scenecore4.Box
	switch norm.kind {
	case BushTypeIvyWall:
		// Origin at bottom wall-plane z=0 (minY=0, minZ=0, centered X).
		bounds = alignBushWallPivot(&stemB, &foliageB, &accentB)
	case BushTypeHangingVine:
		// Ceiling-anchored top pivot at y=0 (maxY=0, all y<=0, centered XZ).
		bounds = alignBushTopPivot(&stemB, &foliageB, &accentB)
	default:
		// Grounded bottom-center pivot at (0,0,0) (minY=0, centered XZ).
		bounds = alignBushBottomPivot(&stemB, &foliageB, &accentB)
	}

	// Apply outward blended canopy normals for soft stylized/realistic lighting.
	switch norm.kind {
	case BushTypeShrub, BushTypeBerryBush:
		applyBushSphericalNormals(&foliageB, bounds, 0.36, 0.24)
	case BushTypeFernCluster:
		applyBushUpwardCanopyNormals(&foliageB, bounds)
	case BushTypeIvyWall:
		applyBushWallCanopyNormals(&foliageB, bounds)
	case BushTypeHangingVine:
		applyBushHangingCanopyNormals(&foliageB, bounds)
	}

	// Build PBR materials & parts.
	var parts []scenemodel.Part
	matNames := map[uint32]string{}
	var matList []string
	nextID := uint32(1)
	hasTangents := true
	totalVerts := 0
	totalTris := 0

	addPart := func(name string, b *bushMeshBuilder, hexColor string, roughness float32, doubleSided bool) error {
		if len(b.positions) == 0 {
			return nil
		}
		mesh := render3d.Mesh{
			Positions:    b.positions,
			Normals:      b.normals,
			UVs:          b.uvs,
			Indices:      b.indices,
			LinearColors: b.colors,
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return fmt.Errorf("scene: bush %s tangents: %w", name, err)
		}
		rgba, err := scenescatter.ParseCurveColor(hexColor)
		if err != nil {
			return err
		}
		mat := scenemodel.Material{
			BaseColor:   rgba,
			Roughness:   roughness,
			Metallic:    0,
			DoubleSided: doubleSided,
		}
		id := nextID
		nextID++
		parts = append(parts, scenemodel.Part{
			Mesh:         mesh,
			MeshID:       id,
			MaterialID:   id,
			Material:     mat,
			VertexColors: b.colors,
		})
		matNames[id] = name
		matList = append(matList, name)
		hasTangents = hasTangents && len(mesh.Tangents) == len(mesh.Positions)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		return nil
	}

	if norm.kind == BushTypeDesertCactus {
		if err := addPart("cactus", &stemB, norm.palette.cactus, bushCactusRoughness, false); err != nil {
			return nil, BushStats{}, err
		}
		if err := addPart("spine", &accentB, norm.palette.spine, bushSpineRoughness, true); err != nil {
			return nil, BushStats{}, err
		}
	} else {
		if err := addPart("stem", &stemB, norm.palette.stem, bushStemRoughness, false); err != nil {
			return nil, BushStats{}, err
		}
		if err := addPart("foliage", &foliageB, norm.palette.foliage, bushFoliageRoughness, true); err != nil {
			return nil, BushStats{}, err
		}
		if norm.kind == BushTypeBerryBush {
			if err := addPart("berry", &accentB, norm.palette.berry, bushBerryRoughness, false); err != nil {
				return nil, BushStats{}, err
			}
		}
	}

	nodeName := "bush_" + strings.ReplaceAll(norm.kind, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, BushStats{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := BushStats{
		Type:          norm.kind,
		Season:        norm.season,
		Seed:          norm.seed,
		Width:         scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Height:        scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
		Density:       norm.density,
		Stems:         stemsCount,
		LeafCards:     leafCardsCount,
		Berries:       berriesCount,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Materials:     matList,
		Bounds:        bounds,
		HasTangents:   hasTangents,
		HasWindColors: spec.WindColors,
	}
	return sc, stats, nil
}

// -----------------------------------------------------------------------------
// 1 & 2. Shrub and Berry-Bush
// -----------------------------------------------------------------------------

func buildShrubMesh(
	stemB, foliageB *bushMeshBuilder,
	norm resolvedBushSpec,
	rng *scenevfx.TreeRNG,
	withBerries bool,
	berryB *bushMeshBuilder,
) (stems, leafCards int) {
	halfW := 0.5 * norm.width
	h := norm.height

	// Woody multi-stem base radiating outward from near (0,0,0).
	baseStems := max(4, min(14, int(math.Round(6.0*norm.density))))
	if withBerries {
		baseStems = max(5, min(16, int(math.Round(7.0*norm.density))))
	}
	az0 := rng.RangeFloat(0, 2*math.Pi)
	baseRad := max(0.014, min(0.045, 0.026*math.Min(norm.width, h)))

	type anchor struct {
		pos   [3]float64
		dir   [3]float64
		phase float64
	}
	var anchors []anchor

	for s := range baseStems {
		az := az0 + float64(s)*scenevfx.GoldenAngleRad + rng.Signed(0.24)
		rootR := halfW * rng.RangeFloat(0.04, 0.16)
		origin := [3]float64{math.Cos(az) * rootR, 0, math.Sin(az) * rootR}

		tilt := rng.RangeFloat(0.32, 0.78)
		dir := scenescatter.CVecNormalize([3]float64{
			math.Sin(tilt) * math.Cos(az),
			math.Cos(tilt),
			math.Sin(tilt) * math.Sin(az),
		})
		stemLen := h * rng.RangeFloat(0.62, 0.92)
		phase := rng.Float64()

		pts, radii := growOrganicStem(origin, dir, stemLen, baseRad*rng.RangeFloat(0.85, 1.15), 5, 0.22, 0.18, rng)
		emitTaperedTube(stemB, pts, radii, 6, phase, func(p [3]float64, t float64) (float64, float64, float64) {
			sway := scenecore1.Clamp01(p[1] / max(h, 1e-4))
			flutter := 0.18 * t
			ao := bushCoreAO(p, halfW, h) * 0.85
			return sway, flutter, ao
		})
		stems++

		// Collect leaf cluster anchors along upper stem + spawn 2-3 secondary twigs.
		anchors = append(anchors, anchor{pos: pts[len(pts)-1], dir: scenescatter.CVecNormalize(scenescatter.SVecSub(pts[len(pts)-1], pts[len(pts)-2])), phase: phase})
		twigCount := 2 + int(math.Round(norm.density))
		twigCount = max(2, min(5, twigCount))
		for tw := range twigCount {
			tAttach := 0.35 + 0.55*(float64(tw)/float64(max(1, twigCount-1)))
			pAttach, tDir := sampleBushPolyline(pts, tAttach)
			twAz := az + rng.Signed(1.4)
			twDir := scenescatter.CVecNormalize([3]float64{
				tDir[0]*0.55 + math.Cos(twAz)*0.65,
				max(0.20, tDir[1]*0.55+rng.RangeFloat(0.10, 0.45)),
				tDir[2]*0.55 + math.Sin(twAz)*0.65,
			})
			twLen := stemLen * rng.RangeFloat(0.35, 0.58)
			twPts, twRadii := growOrganicStem(pAttach, twDir, twLen, baseRad*0.48, 3, 0.18, 0.12, rng)
			emitTaperedTube(stemB, twPts, twRadii, 5, phase, func(p [3]float64, t float64) (float64, float64, float64) {
				sway := scenecore1.Clamp01(p[1] / max(h, 1e-4))
				flutter := 0.15 + 0.25*t
				ao := bushCoreAO(p, halfW, h) * 0.90
				return sway, flutter, ao
			})
			stems++
			anchors = append(anchors, anchor{
				pos:   twPts[len(twPts)-1],
				dir:   scenescatter.CVecNormalize(scenescatter.SVecSub(twPts[len(twPts)-1], twPts[len(twPts)-2])),
				phase: rng.Float64(),
			})
		}
	}

	// Add dome-shell foliage clusters so the shrub forms a cohesive, rounded silhouette.
	extraClusters := max(10, int(math.Round(18.0*norm.density)))
	if withBerries {
		extraClusters = max(14, int(math.Round(24.0*norm.density)))
	}
	for i := range extraClusters {
		frac := (float64(i) + 0.5) / float64(extraClusters)
		// Golden-spiral dome sampling from lower skirt (y~0.18h) to crown top (y~0.95h).
		yFrac := 0.18 + 0.78*frac
		shellR := math.Sin(math.Pi * scenecore1.Clamp01((yFrac-0.05)/0.98))
		radialScale := rng.RangeFloat(0.45, 0.96) * max(0.25, shellR)
		az := az0 + float64(i)*scenevfx.GoldenAngleRad + rng.Signed(0.25)
		pos := [3]float64{
			math.Cos(az) * halfW * radialScale,
			yFrac * h,
			math.Sin(az) * halfW * radialScale,
		}
		dir := scenescatter.CVecNormalize([3]float64{pos[0], pos[1] - 0.25*h, pos[2]})
		anchors = append(anchors, anchor{pos: pos, dir: dir, phase: rng.Float64()})
	}

	// Emit overlapping rounded leaf cards at every foliage anchor.
	cardBaseSize := max(0.14, min(0.42, 0.24*math.Sqrt(norm.width*h)))
	for _, a := range anchors {
		cardsPerCluster := 3
		if withBerries {
			cardsPerCluster = 4
		}
		for c := range cardsPerCluster {
			jitter := cardBaseSize * 0.28
			cPos := [3]float64{
				a.pos[0] + rng.Signed(jitter),
				max(0.06*h, a.pos[1]+rng.Signed(jitter*0.65)),
				a.pos[2] + rng.Signed(jitter),
			}
			cDir := scenescatter.CVecNormalize([3]float64{
				a.dir[0] + rng.Signed(0.65),
				a.dir[1] + rng.RangeFloat(-0.20, 0.45),
				a.dir[2] + rng.Signed(0.65),
			})
			cardLen := cardBaseSize * rng.RangeFloat(0.80, 1.25)
			cardW := cardLen * rng.RangeFloat(0.74, 0.96)
			roll := float64(c)*(math.Pi/float64(cardsPerCluster)) + rng.Signed(0.45)

			sway := scenecore1.Clamp01(cPos[1] / max(h, 1e-4))
			ao := bushCoreAO(cPos, halfW, h)
			emitRoundedLeafCard(foliageB, cPos, cDir, roll, cardLen, cardW, sway, a.phase, ao)
			leafCards++
		}
	}

	// Berry clusters dotted over the outer canopy for berry-bush.
	if withBerries && berryB != nil {
		berryClusters := max(8, min(48, int(math.Round(16.0*norm.density))))
		berryRad := max(0.018, min(0.042, 0.024*math.Sqrt(norm.width*h)))
		for i := range berryClusters {
			frac := (float64(i) + 0.5) / float64(berryClusters)
			yFrac := 0.28 + 0.64*frac
			shellR := math.Sin(math.Pi * scenecore1.Clamp01((yFrac-0.08)/0.95))
			az := az0 + float64(i)*scenevfx.GoldenAngleRad*1.37 + rng.Signed(0.30)
			dist := halfW * max(0.35, shellR) * rng.RangeFloat(0.78, 1.02)
			clusterCenter := [3]float64{
				math.Cos(az) * dist,
				yFrac * h,
				math.Sin(az) * dist,
			}
			phase := rng.Float64()
			sway := scenecore1.Clamp01(clusterCenter[1] / max(h, 1e-4))
			ao := scenecore1.Clamp01(bushCoreAO(clusterCenter, halfW, h) + 0.12)

			// 3-4 clustered berries per node.
			berriesInCluster := 3 + (i % 2)
			for k := range berriesInCluster {
				offAz := float64(k)*(2*math.Pi/float64(berriesInCluster)) + rng.Signed(0.35)
				offR := berryRad * rng.RangeFloat(0.85, 1.35)
				bPos := [3]float64{
					clusterCenter[0] + math.Cos(offAz)*offR,
					max(0.08*h, clusterCenter[1]+rng.Signed(berryRad*0.9)),
					clusterCenter[2] + math.Sin(offAz)*offR,
				}
				emitBerrySphere(berryB, bPos, berryRad*rng.RangeFloat(0.84, 1.15), sway, 0.55, phase, ao)
			}
		}
	}

	return stems, leafCards
}

// bushCoreAO returns an ambient occlusion factor in [0.22, 1.0], darkened inside the
// shrub core and brightening smoothly toward the outer canopy shell.
func bushCoreAO(pos [3]float64, halfW, h float64) float64 {
	rx := max(halfW, 1e-4)
	ry := max(0.55*h, 1e-4)
	cy := 0.42 * h
	nx := pos[0] / rx
	ny := (pos[1] - cy) / ry
	nz := pos[2] / rx
	d := math.Sqrt(nx*nx + ny*ny + nz*nz)
	// Inner core (d ~ 0) -> ~0.24; outer shell (d >= 1.0) -> 1.0.
	return scenecore1.Clamp01(0.24 + 0.76*math.Pow(scenecore1.Clamp01(d), 0.85))
}

// -----------------------------------------------------------------------------
// 3. Fern-Cluster
// -----------------------------------------------------------------------------

func buildFernClusterMesh(stemB, foliageB *bushMeshBuilder, norm resolvedBushSpec, rng *scenevfx.TreeRNG) (stems, leafCards int) {
	frondCount := max(6, min(32, int(math.Round(12.0*norm.density))))
	halfW := 0.5 * norm.width
	h := norm.height
	az0 := rng.RangeFloat(0, 2*math.Pi)

	for i := range frondCount {
		isInner := i < max(2, frondCount/3)
		az := az0 + float64(i)*scenevfx.GoldenAngleRad + rng.Signed(0.18)
		crownR := halfW * 0.14
		if !isInner {
			crownR = halfW * 0.24
		}
		root := [3]float64{math.Cos(az) * crownR, 0, math.Sin(az) * crownR}
		outDir := [3]float64{math.Cos(az), 0, math.Sin(az)}
		sideDir := [3]float64{-outDir[2], 0, outDir[0]}
		phase := rng.Float64()

		reach := halfW * rng.RangeFloat(0.78, 1.06)
		peakH := h * rng.RangeFloat(0.84, 1.08)
		if isInner {
			reach *= 0.62
			peakH *= 0.96
		}
		frondSpan := max(0.14, 0.36*reach)

		const segs = 6
		spine := make([][3]float64, segs+1)
		radii := make([]float64, segs+1)
		baseStemR := max(0.005, 0.012*math.Min(norm.width, h))
		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			horiz := reach * math.Pow(t, 1.12)
			// Graceful parabolic arch rising from crown and nodding softly near the tip.
			vert := peakH * (1.55*t - 0.68*t*t)
			if s > 0 && vert < 0.02*h {
				vert = 0.02 * h
			}
			spine[s] = [3]float64{
				root[0] + outDir[0]*horiz,
				vert,
				root[2] + outDir[2]*horiz,
			}
			radii[s] = max(0.002, baseStemR*(1.0-0.78*t))
		}

		// Central arched rachis stem.
		emitTaperedTube(stemB, spine, radii, 4, phase, func(_ [3]float64, t float64) (float64, float64, float64) {
			sway := math.Pow(t, 1.35)
			flutter := 0.20 * t
			ao := 0.22 + 0.78*math.Pow(t, 0.75)
			return sway, flutter, ao
		})
		stems++

		// Paired pinnate tapered leaflets along the rachis.
		pinnaePairs := max(5, min(10, int(math.Round(7.0*math.Sqrt(norm.density)))))
		for p := range pinnaePairs {
			u := 0.14 + 0.78*(float64(p)/float64(max(1, pinnaePairs-1)))
			pos, tang := sampleBushPolyline(spine, u)
			env := math.Sin(math.Pi * math.Pow(u, 0.72))
			pinnaLen := 0.5 * frondSpan * max(0.28, env)
			pinnaW := (reach / float64(pinnaePairs)) * 0.62 * max(0.45, env)
			sway := math.Pow(u, 1.35)
			ao := 0.24 + 0.76*math.Pow(u, 0.7)

			for _, sign := range []float64{-1.0, 1.0} {
				pDir := scenescatter.CVecNormalize([3]float64{
					sideDir[0]*sign*0.86 + tang[0]*0.38,
					tang[1]*0.38 + 0.16,
					sideDir[2]*sign*0.86 + tang[2]*0.38,
				})
				pSide := scenescatter.CVecNormalize(scenescatter.SVecCross(pDir, [3]float64{0, 1, 0}))
				if scenescatter.CVecDot(pSide, pSide) < 0.1 {
					pSide = tang
				}
				emitFernLeaflet(foliageB, pos, pDir, pSide, pinnaLen, pinnaW, sway, phase, ao)
				leafCards++
			}
		}

		// Terminal tip leaflet.
		tipPos, tipTang := sampleBushPolyline(spine, 0.96)
		emitFernLeaflet(foliageB, tipPos, tipTang, sideDir, frondSpan*0.18, frondSpan*0.09, 0.96, phase, 0.98)
		leafCards++
	}
	return stems, leafCards
}

// -----------------------------------------------------------------------------
// 4. Ivy-Wall (flat-backed climbing ivy at z=0, bottom origin y=0)
// -----------------------------------------------------------------------------

func buildIvyWallMesh(stemB, foliageB *bushMeshBuilder, norm resolvedBushSpec, rng *scenevfx.TreeRNG) (stems, leafCards int) {
	w := norm.width
	h := norm.height
	halfW := 0.5 * w

	mainVines := max(3, min(14, int(math.Round(5.0*norm.density))))
	vineRad := max(0.008, min(0.024, 0.011*math.Min(w, h)))
	leafBaseSize := max(0.10, min(0.26, 0.14*math.Sqrt(w*h)/1.8))

	for v := range mainVines {
		frac := 0.5
		if mainVines > 1 {
			frac = float64(v) / float64(mainVines-1)
		}
		startX := (-0.78+1.56*frac)*halfW + rng.Signed(halfW*0.10)
		phase := rng.Float64()
		segs := 8
		pts := make([][3]float64, segs+1)
		radii := make([]float64, segs+1)
		curX := startX
		vineH := h * rng.RangeFloat(0.76, 1.02)
		freq := rng.RangeFloat(1.4, 2.8)
		wavePhase := rng.RangeFloat(0, 2*math.Pi)

		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			// Keep vines hugging the wall plane z >= vineRad so the mesh back sits cleanly at z=0.
			x := curX + math.Sin(t*freq*math.Pi+wavePhase)*w*0.08
			x = max(-halfW, min(halfW, x))
			y := t * vineH
			z := vineRad + 0.022*math.Sin(t*math.Pi)*rng.RangeFloat(0.6, 1.2)
			pts[s] = [3]float64{x, y, z}
			radii[s] = max(0.003, vineRad*(1.0-0.68*t))
		}

		emitTaperedTube(stemB, pts, radii, 5, phase, func(p [3]float64, t float64) (float64, float64, float64) {
			// Pinned to wall: very low sway along stem, darkened AO near wall plane.
			sway := 0.12 * t
			flutter := 0.05 * t
			ao := 0.28 + 0.25*t
			return sway, flutter, ao
		})
		stems++

		// Emit heart-shaped ivy leaf cards along the main vine.
		leavesOnMain := max(6, int(math.Round(10.0*norm.density)))
		for l := range leavesOnMain {
			u := 0.06 + 0.90*(float64(l)/float64(max(1, leavesOnMain-1)))
			pos, tang := sampleBushPolyline(pts, u)
			sideSign := 1.0
			if l%2 == 1 {
				sideSign = -1.0
			}
			// Angle leaf slightly off the wall (+Z) and left/right along the vine.
			leafDir := scenescatter.CVecNormalize([3]float64{
				sideSign*rng.RangeFloat(0.45, 0.90) + tang[0]*0.30,
				tang[1]*0.35 + rng.RangeFloat(-0.25, 0.35),
				rng.RangeFloat(0.28, 0.62),
			})
			leafPos := [3]float64{
				pos[0] + sideSign*leafBaseSize*0.18,
				max(0.03*h, pos[1]),
				pos[2] + 0.012 + rng.RangeFloat(0.0, 0.035),
			}
			size := leafBaseSize * rng.RangeFloat(0.78, 1.24)
			sway := 0.15 + 0.55*u
			ao := scenecore1.Clamp01(0.42 + 0.55*scenecore1.Clamp01(leafPos[2]/0.12))
			emitHeartLeafCard(foliageB, leafPos, leafDir, size, sway, phase, ao)
			leafCards++
		}

		// Spawn 2 lateral runner sub-vines spreading horizontally across the wall.
		for b := range 2 {
			uAttach := 0.28 + 0.38*float64(b) + rng.Signed(0.06)
			p0, _ := sampleBushPolyline(pts, uAttach)
			dirSign := 1.0
			if (v+b)%2 == 1 {
				dirSign = -1.0
			}
			subSegs := 4
			subPts := make([][3]float64, subSegs+1)
			subRadii := make([]float64, subSegs+1)
			runW := w * rng.RangeFloat(0.16, 0.30) * dirSign
			runH := h * rng.RangeFloat(0.10, 0.26)
			subPhase := rng.Float64()
			for s := 0; s <= subSegs; s++ {
				t := float64(s) / float64(subSegs)
				sx := max(-halfW, min(halfW, p0[0]+runW*t))
				sy := min(h, p0[1]+runH*math.Pow(t, 0.85)+math.Sin(t*math.Pi)*0.05*h)
				sz := vineRad*0.8 + 0.018*t
				subPts[s] = [3]float64{sx, sy, sz}
				subRadii[s] = max(0.0025, vineRad*0.60*(1.0-0.65*t))
			}
			emitTaperedTube(stemB, subPts, subRadii, 4, subPhase, func(_ [3]float64, t float64) (float64, float64, float64) {
				return 0.14 * t, 0.08 * t, 0.32 + 0.25*t
			})
			stems++

			subLeaves := max(3, int(math.Round(4.0*norm.density)))
			for l := range subLeaves {
				u := 0.20 + 0.78*(float64(l)/float64(max(1, subLeaves-1)))
				pos, tang := sampleBushPolyline(subPts, u)
				sideSign := 1.0
				if l%2 == 1 {
					sideSign = -1.0
				}
				leafDir := scenescatter.CVecNormalize([3]float64{
					tang[0]*0.45 + rng.Signed(0.45),
					sideSign*0.55 + tang[1]*0.30,
					rng.RangeFloat(0.32, 0.68),
				})
				leafPos := [3]float64{pos[0], max(0.03*h, pos[1]), pos[2] + 0.015 + rng.RangeFloat(0.0, 0.03)}
				size := leafBaseSize * rng.RangeFloat(0.68, 1.08)
				sway := 0.20 + 0.55*u
				ao := scenecore1.Clamp01(0.45 + 0.52*scenecore1.Clamp01(leafPos[2]/0.12))
				emitHeartLeafCard(foliageB, leafPos, leafDir, size, sway, subPhase, ao)
				leafCards++
			}
		}
	}

	return stems, leafCards
}

// -----------------------------------------------------------------------------
// 5. Hanging-Vine (ceiling-anchored y=0 top pivot, all vertices y <= 0)
// -----------------------------------------------------------------------------

func buildHangingVineMesh(stemB, foliageB *bushMeshBuilder, norm resolvedBushSpec, rng *scenevfx.TreeRNG) (stems, leafCards int) {
	halfW := 0.5 * norm.width
	dropH := norm.height

	tendrilCount := max(5, min(28, int(math.Round(9.0*norm.density))))
	stemRad := max(0.006, min(0.018, 0.008*math.Min(norm.width, dropH)))
	leafSize := max(0.09, min(0.24, 0.13*math.Sqrt(norm.width*dropH)/1.7))
	az0 := rng.RangeFloat(0, 2*math.Pi)

	for i := range tendrilCount {
		frac := (float64(i) + 0.5) / float64(tendrilCount)
		radialNorm := math.Sqrt(frac)
		az := az0 + float64(i)*scenevfx.GoldenAngleRad + rng.Signed(0.25)
		dist := halfW * radialNorm * rng.RangeFloat(0.70, 1.0)
		// Slightly flattened curtain footprint so hanging vines work along cave ledges or overhangs.
		anchorX := math.Cos(az) * dist
		anchorZ := math.Sin(az) * dist * 0.55
		phase := rng.Float64()

		// Center tendrils drape longer than outer edge tendrils.
		lenScale := (1.0 - 0.34*radialNorm) * rng.RangeFloat(0.74, 1.06)
		lenDrop := min(dropH, max(0.35*dropH, dropH*lenScale))
		segs := 8
		pts := make([][3]float64, segs+1)
		radii := make([]float64, segs+1)
		swayAmp := min(0.14, 0.08*norm.width) * rng.RangeFloat(0.6, 1.3)
		freq := rng.RangeFloat(1.2, 2.4)
		wPhase := rng.RangeFloat(0, 2*math.Pi)

		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			// Top anchor pinned at y=0, draping downward into y <= 0.
			y := -lenDrop * t
			wx := math.Sin(t*freq*math.Pi+wPhase) * swayAmp * t
			wz := math.Cos(t*freq*math.Pi+wPhase*0.7) * swayAmp * 0.65 * t
			pts[s] = [3]float64{anchorX + wx, y, anchorZ + wz}
			radii[s] = max(0.0022, stemRad*(1.0-0.72*t))
		}

		emitTaperedTube(stemB, pts, radii, 4, phase, func(p [3]float64, t float64) (float64, float64, float64) {
			// Sway = 0 at ceiling anchor (y=0), increasing smoothly downward to 1 at tip.
			sway := scenecore1.Clamp01((-p[1]) / max(dropH, 1e-4))
			flutter := 0.35 * t
			// Ceiling overhang AO: darker near y=0 and inner core, brighter on lower/outer hang.
			ao := scenecore1.Clamp01(0.26 + 0.52*t + 0.22*radialNorm)
			return sway, flutter, ao
		})
		stems++

		// Alternating leaf cards spiraling gently down the cascading tendril.
		leafCount := max(5, int(math.Round(10.0*(lenDrop/dropH)*norm.density)))
		for l := range leafCount {
			u := 0.08 + 0.88*(float64(l)/float64(max(1, leafCount-1)))
			pos, _ := sampleBushPolyline(pts, u)
			leafAz := az + float64(l)*math.Pi*0.82 + rng.Signed(0.25)
			outX, outZ := math.Cos(leafAz), math.Sin(leafAz)
			// Leaves point outward and droop gently downward; never protrude above y=0.
			leafDir := scenescatter.CVecNormalize([3]float64{outX * 0.82, -0.58 + rng.Signed(0.14), outZ * 0.82})
			size := leafSize * (1.0 - 0.30*u) * rng.RangeFloat(0.82, 1.18)
			sway := scenecore1.Clamp01((-pos[1]) / max(dropH, 1e-4))
			ao := scenecore1.Clamp01(0.30 + 0.50*u + 0.20*radialNorm)
			emitRoundedLeafCard(foliageB, pos, leafDir, rng.Signed(0.45), size, size*0.72, sway, phase, ao)
			leafCards++
		}
	}

	return stems, leafCards
}

// -----------------------------------------------------------------------------
// 6. Desert-Cactus (fluted saguaro column + branching arms + spine tufts)
// -----------------------------------------------------------------------------

func buildDesertCactusMesh(cactusB, spineB *bushMeshBuilder, norm resolvedBushSpec, rng *scenevfx.TreeRNG) (stems, spineTufts int) {
	h := norm.height
	halfW := 0.5 * norm.width
	trunkR := max(0.10, min(0.26, 0.16*math.Min(norm.width, h)))
	const ribs = 10
	const ribDepth = 0.15

	// Main vertical fluted saguaro column.
	colSegs := 14
	colPts := make([][3]float64, colSegs+1)
	colRadii := make([]float64, colSegs+1)
	leanX := rng.Signed(0.03 * norm.width)
	leanZ := rng.Signed(0.03 * norm.width)
	for s := 0; s <= colSegs; s++ {
		t := float64(s) / float64(colSegs)
		colPts[s] = [3]float64{leanX * t, t * h, leanZ * t}
		// Subtle botanical bulge in mid-column, rounding cleanly into top dome.
		profile := 0.86 + 0.18*math.Sin(math.Pi*scenecore1.Clamp01(t*0.88))
		if t > 0.90 {
			u := (t - 0.90) / 0.10
			profile *= math.Sqrt(max(0.04, 1.0-u*u))
		}
		colRadii[s] = trunkR * profile
	}
	mainPhase := rng.Float64()
	spineTufts += emitFlutedCactusLimb(cactusB, spineB, colPts, colRadii, ribs, ribDepth, h, mainPhase, norm.density, rng)
	stems++

	// Branching saguaro arms curving outward then vertically upward.
	armCount := max(2, min(6, int(math.Round(3.0*norm.density))))
	az0 := rng.RangeFloat(0, 2*math.Pi)
	for a := range armCount {
		az := az0 + (2.0*math.Pi*float64(a))/float64(armCount) + rng.Signed(0.32)
		attachT := 0.30 + 0.28*(float64(a)/float64(max(1, armCount-1))) + rng.Signed(0.04)
		attachT = max(0.26, min(0.62, attachT))
		attachPos, _ := sampleBushPolyline(colPts, attachT)

		outDir := [3]float64{math.Cos(az), 0, math.Sin(az)}
		armReach := max(trunkR*1.6, halfW*rng.RangeFloat(0.62, 0.94))
		armRise := h * rng.RangeFloat(0.30, 0.48)
		armRad := trunkR * rng.RangeFloat(0.66, 0.78)
		armPhase := rng.Float64()

		const armSegs = 10
		armPts := make([][3]float64, armSegs+1)
		armRadii := make([]float64, armSegs+1)
		for s := 0; s <= armSegs; s++ {
			t := float64(s) / float64(armSegs)
			// Elbow curve: moves smoothly outward during t in [0, 0.45], then straight up.
			var horiz, vert float64
			if t < 0.45 {
				u := t / 0.45
				horiz = armReach * math.Sin(0.5*math.Pi*u)
				vert = armRise * 0.22 * (1.0 - math.Cos(0.5*math.Pi*u))
			} else {
				u := (t - 0.45) / 0.55
				horiz = armReach
				vert = armRise * (0.22 + 0.78*u)
			}
			armPts[s] = [3]float64{
				attachPos[0] + outDir[0]*(trunkR*0.55+horiz),
				min(h*0.98, attachPos[1]+vert),
				attachPos[2] + outDir[2]*(trunkR*0.55+horiz),
			}
			prof := 0.78 + 0.24*math.Sin(math.Pi*scenecore1.Clamp01(t*0.85))
			if t > 0.88 {
				u := (t - 0.88) / 0.12
				prof *= math.Sqrt(max(0.04, 1.0-u*u))
			}
			armRadii[s] = armRad * prof
		}
		spineTufts += emitFlutedCactusLimb(cactusB, spineB, armPts, armRadii, 8, ribDepth, h, armPhase, norm.density, rng)
		stems++
	}

	return stems, spineTufts
}

// emitFlutedCactusLimb emits a ribbed fluted tube with domed tip, baked rib-groove AO,
// and crossed spine tufts along the rib crests.
func emitFlutedCactusLimb(
	cactusB, spineB *bushMeshBuilder,
	pts [][3]float64,
	radii []float64,
	ribs int,
	ribDepth float64,
	totalH, phase, density float64,
	rng *scenevfx.TreeRNG,
) int {
	radialSegs := ribs * 2 // Alternating crest and valley vertices per rib.
	nRings := len(pts)
	if nRings < 2 {
		return 0
	}

	// Parallel-transport frame along the limb centerline.
	t0 := scenescatter.CVecNormalize(scenescatter.SVecSub(pts[1], pts[0]))
	ref := [3]float64{1, 0, 0}
	if math.Abs(scenescatter.CVecDot(t0, ref)) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	uAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(t0, ref))
	vAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(t0, uAxis))

	ringStarts := make([]uint32, nRings)
	tufts := 0
	spineStep := max(1, int(math.Round(2.0/max(0.5, density))))

	for r := range nRings {
		var tang [3]float64
		if r == 0 {
			tang = scenescatter.CVecNormalize(scenescatter.SVecSub(pts[1], pts[0]))
		} else if r == nRings-1 {
			tang = scenescatter.CVecNormalize(scenescatter.SVecSub(pts[r], pts[r-1]))
		} else {
			tang = scenescatter.CVecNormalize(scenescatter.SVecSub(pts[r+1], pts[r-1]))
		}
		// Re-orthogonalize frame.
		uAxis = scenescatter.CVecNormalize(scenescatter.SVecSub(uAxis, [3]float64{tang[0] * scenescatter.CVecDot(uAxis, tang), tang[1] * scenescatter.CVecDot(uAxis, tang), tang[2] * scenescatter.CVecDot(uAxis, tang)}))
		if scenescatter.CVecDot(uAxis, uAxis) < 1e-6 {
			ref := [3]float64{1, 0, 0}
			if math.Abs(scenescatter.CVecDot(tang, ref)) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			uAxis = scenescatter.CVecNormalize(scenescatter.SVecCross(tang, ref))
		}
		vAxis = scenescatter.CVecNormalize(scenescatter.SVecCross(tang, uAxis))

		vCoord := float64(r) / float64(nRings-1)
		ringStarts[r] = uint32(len(cactusB.positions))

		for j := 0; j <= radialSegs; j++ {
			uCoord := float64(j) / float64(radialSegs)
			theta := 2.0 * math.Pi * uCoord
			flute := math.Cos(float64(ribs) * theta) // +1 at rib crest, -1 at valley
			rad := radii[r] * (1.0 + ribDepth*flute)

			ca, sa := math.Cos(theta), math.Sin(theta)
			radialDir := [3]float64{
				uAxis[0]*ca + vAxis[0]*sa,
				uAxis[1]*ca + vAxis[1]*sa,
				uAxis[2]*ca + vAxis[2]*sa,
			}
			pos := [3]float64{
				pts[r][0] + radialDir[0]*rad,
				pts[r][1] + radialDir[1]*rad,
				pts[r][2] + radialDir[2]*rad,
			}
			// Blend radial normal upward near dome cap.
			nrm := radialDir
			if r == nRings-1 {
				nrm = scenescatter.CVecNormalize([3]float64{radialDir[0]*0.4 + tang[0]*0.8, radialDir[1]*0.4 + tang[1]*0.8, radialDir[2]*0.4 + tang[2]*0.8})
			}

			sway := scenecore1.Clamp01(pos[1] / max(totalH, 1e-4))
			flutter := 0.08 * sway
			// Bake fluted rib-groove AO: valleys ~0.35, crests ~0.95.
			ao := scenecore1.Clamp01(0.65 + 0.30*flute - 0.18*(1.0-vCoord))
			cactusB.AddVertex(pos, nrm, [2]float64{uCoord, vCoord}, sway, flutter, phase, ao)

			// Emit spine tufts on rib crests (even j < radialSegs) along mid/upper rings.
			if spineB != nil && j < radialSegs && j%2 == 0 && r >= 2 && r <= nRings-2 && r%spineStep == 0 {
				spineLen := max(0.025, radii[r]*0.32) * rng.RangeFloat(0.85, 1.15)
				emitSpineTuft(spineB, pos, radialDir, tang, spineLen, sway, phase, min(1.0, ao+0.05))
				tufts++
			}
		}
	}

	stride := uint32(radialSegs + 1)
	for r := 0; r < nRings-1; r++ {
		a0 := ringStarts[r]
		b0 := ringStarts[r+1]
		for j := uint32(0); j < uint32(radialSegs); j++ {
			cactusB.AddQuad(a0+j, a0+j+1, b0+j+1, b0+j)
		}
	}

	// Cap the top dome cleanly.
	topPos := pts[nRings-1]
	topTang := scenescatter.CVecNormalize(scenescatter.SVecSub(pts[nRings-1], pts[nRings-2]))
	capPos := [3]float64{
		topPos[0] + topTang[0]*radii[nRings-1]*0.5,
		topPos[1] + topTang[1]*radii[nRings-1]*0.5,
		topPos[2] + topTang[2]*radii[nRings-1]*0.5,
	}
	capIdx := cactusB.AddVertex(capPos, topTang, [2]float64{0.5, 1.0}, scenecore1.Clamp01(capPos[1]/max(totalH, 1e-4)), 0.08, phase, 0.98)
	lastRing := ringStarts[nRings-1]
	for j := uint32(0); j < uint32(radialSegs); j++ {
		cactusB.AddTri(lastRing+j, lastRing+j+1, capIdx)
	}
	_ = stride
	return tufts
}

func emitSpineTuft(b *bushMeshBuilder, basePos, outDir, tang [3]float64, length, sway, phase, ao float64) {
	side := scenescatter.CVecNormalize(scenescatter.SVecCross(outDir, tang))
	if scenescatter.CVecDot(side, side) < 1e-6 {
		side = [3]float64{1, 0, 0}
	}
	hw := length * 0.12
	// Three tiny radiating needle triangles forming a star-like areole spine tuft.
	dirs := [3][3]float64{
		scenescatter.CVecNormalize([3]float64{outDir[0] + tang[0]*0.35, outDir[1] + tang[1]*0.35, outDir[2] + tang[2]*0.35}),
		scenescatter.CVecNormalize([3]float64{outDir[0] - tang[0]*0.25 + side[0]*0.35, outDir[1] - tang[1]*0.25 + side[1]*0.35, outDir[2] - tang[2]*0.25 + side[2]*0.35}),
		scenescatter.CVecNormalize([3]float64{outDir[0] - tang[0]*0.25 - side[0]*0.35, outDir[1] - tang[1]*0.25 - side[1]*0.35, outDir[2] - tang[2]*0.25 - side[2]*0.35}),
	}
	for _, d := range dirs {
		perp := scenescatter.CVecNormalize(scenescatter.SVecCross(d, tang))
		if scenescatter.CVecDot(perp, perp) < 1e-6 {
			perp = side
		}
		pL := [3]float64{basePos[0] - perp[0]*hw, basePos[1] - perp[1]*hw, basePos[2] - perp[2]*hw}
		pR := [3]float64{basePos[0] + perp[0]*hw, basePos[1] + perp[1]*hw, basePos[2] + perp[2]*hw}
		tip := [3]float64{basePos[0] + d[0]*length, basePos[1] + d[1]*length, basePos[2] + d[2]*length}
		vL := b.AddVertex(pL, outDir, [2]float64{0.0, 0.0}, sway, 0.35, phase, ao)
		vR := b.AddVertex(pR, outDir, [2]float64{1.0, 0.0}, sway, 0.35, phase, ao)
		vT := b.AddVertex(tip, outDir, [2]float64{0.5, 1.0}, sway, 0.85, phase, 1.0)
		b.AddTri(vL, vR, vT)
	}
}

// -----------------------------------------------------------------------------
// Shared Geometry Primitives
// -----------------------------------------------------------------------------

func growOrganicStem(
	origin, initDir [3]float64,
	length, baseRadius float64,
	segs int,
	gnarl, curveUp float64,
	rng *scenevfx.TreeRNG,
) ([][3]float64, []float64) {
	pts := make([][3]float64, segs+1)
	radii := make([]float64, segs+1)
	curPos := origin
	curDir := scenescatter.CVecNormalize(initDir)
	segLen := length / float64(segs)

	pts[0] = curPos
	radii[0] = baseRadius
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		curDir = scenescatter.CVecNormalize([3]float64{
			curDir[0] + rng.Signed(gnarl),
			curDir[1] + curveUp/float64(segs) + rng.Signed(gnarl*0.5),
			curDir[2] + rng.Signed(gnarl),
		})
		next := [3]float64{
			curPos[0] + curDir[0]*segLen,
			max(0.01, curPos[1]+curDir[1]*segLen),
			curPos[2] + curDir[2]*segLen,
		}
		pts[i] = next
		radii[i] = max(0.0025, baseRadius*(1.0-0.78*t))
		curPos = next
	}
	return pts, radii
}

func emitTaperedTube(
	b *bushMeshBuilder,
	pts [][3]float64,
	radii []float64,
	radialSegs int,
	phase float64,
	weightsFn func(pos [3]float64, t float64) (sway, flutter, ao float64),
) {
	n := len(pts)
	if n < 2 {
		return
	}
	t0 := scenescatter.CVecNormalize(scenescatter.SVecSub(pts[1], pts[0]))
	ref := [3]float64{1, 0, 0}
	if math.Abs(scenescatter.CVecDot(t0, ref)) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	uAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(t0, ref))
	vAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(t0, uAxis))

	ringStarts := make([]uint32, n)
	for i := range n {
		var tang [3]float64
		if i == 0 {
			tang = scenescatter.CVecNormalize(scenescatter.SVecSub(pts[1], pts[0]))
		} else if i == n-1 {
			tang = scenescatter.CVecNormalize(scenescatter.SVecSub(pts[i], pts[i-1]))
		} else {
			tang = scenescatter.CVecNormalize(scenescatter.SVecSub(pts[i+1], pts[i-1]))
		}
		dot := scenescatter.CVecDot(uAxis, tang)
		uAxis = scenescatter.CVecNormalize([3]float64{uAxis[0] - tang[0]*dot, uAxis[1] - tang[1]*dot, uAxis[2] - tang[2]*dot})
		if scenescatter.CVecDot(uAxis, uAxis) < 1e-6 {
			r := [3]float64{1, 0, 0}
			if math.Abs(scenescatter.CVecDot(tang, r)) > 0.9 {
				r = [3]float64{0, 0, 1}
			}
			uAxis = scenescatter.CVecNormalize(scenescatter.SVecCross(tang, r))
		}
		vAxis = scenescatter.CVecNormalize(scenescatter.SVecCross(tang, uAxis))

		t := float64(i) / float64(n-1)
		ringStarts[i] = uint32(len(b.positions))
		for j := 0; j <= radialSegs; j++ {
			u := float64(j) / float64(radialSegs)
			theta := 2.0 * math.Pi * u
			ca, sa := math.Cos(theta), math.Sin(theta)
			nrm := [3]float64{
				uAxis[0]*ca + vAxis[0]*sa,
				uAxis[1]*ca + vAxis[1]*sa,
				uAxis[2]*ca + vAxis[2]*sa,
			}
			pos := [3]float64{
				pts[i][0] + nrm[0]*radii[i],
				pts[i][1] + nrm[1]*radii[i],
				pts[i][2] + nrm[2]*radii[i],
			}
			sway, flutter, ao := weightsFn(pos, t)
			b.AddVertex(pos, nrm, [2]float64{u, t}, sway, flutter, phase, ao)
		}
	}

	for i := 0; i < n-1; i++ {
		a0 := ringStarts[i]
		b0 := ringStarts[i+1]
		for j := uint32(0); j < uint32(radialSegs); j++ {
			b.AddQuad(a0+j, a0+j+1, b0+j+1, b0+j)
		}
	}
}

// emitRoundedLeafCard emits a gently cupped 6-vertex ovate leaf card with clean [0,1]^2 UVs
// and higher flutter weight at the outer edges and tip.
func emitRoundedLeafCard(
	b *bushMeshBuilder,
	basePos, dir [3]float64,
	roll, length, width, sway, phase, ao float64,
) {
	fwd := scenescatter.CVecNormalize(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(fwd, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	side0 := scenescatter.CVecNormalize(scenescatter.SVecCross(fwd, ref))
	up0 := scenescatter.CVecNormalize(scenescatter.SVecCross(side0, fwd))

	cr, sr := math.Cos(roll), math.Sin(roll)
	side := [3]float64{
		side0[0]*cr + up0[0]*sr,
		side0[1]*cr + up0[1]*sr,
		side0[2]*cr + up0[2]*sr,
	}
	up := [3]float64{
		-side0[0]*sr + up0[0]*cr,
		-side0[1]*sr + up0[1]*cr,
		-side0[2]*sr + up0[2]*cr,
	}

	// 6-vertex rounded ovate silhouette: base, lower-mid L/R, upper-mid L/R, tip.
	hw1 := 0.44 * width
	hw2 := 0.48 * width
	cup := 0.08 * width

	pBase := basePos
	pM1L := [3]float64{
		basePos[0] + fwd[0]*length*0.32 - side[0]*hw1 + up[0]*cup,
		basePos[1] + fwd[1]*length*0.32 - side[1]*hw1 + up[1]*cup,
		basePos[2] + fwd[2]*length*0.32 - side[2]*hw1 + up[2]*cup,
	}
	pM1R := [3]float64{
		basePos[0] + fwd[0]*length*0.32 + side[0]*hw1 + up[0]*cup,
		basePos[1] + fwd[1]*length*0.32 + side[1]*hw1 + up[1]*cup,
		basePos[2] + fwd[2]*length*0.32 + side[2]*hw1 + up[2]*cup,
	}
	pM2L := [3]float64{
		basePos[0] + fwd[0]*length*0.70 - side[0]*hw2 + up[0]*cup*0.7,
		basePos[1] + fwd[1]*length*0.70 - side[1]*hw2 + up[1]*cup*0.7,
		basePos[2] + fwd[2]*length*0.70 - side[2]*hw2 + up[2]*cup*0.7,
	}
	pM2R := [3]float64{
		basePos[0] + fwd[0]*length*0.70 + side[0]*hw2 + up[0]*cup*0.7,
		basePos[1] + fwd[1]*length*0.70 + side[1]*hw2 + up[1]*cup*0.7,
		basePos[2] + fwd[2]*length*0.70 + side[2]*hw2 + up[2]*cup*0.7,
	}
	pTip := [3]float64{
		basePos[0] + fwd[0]*length - up[0]*cup*0.5,
		basePos[1] + fwd[1]*length - up[1]*cup*0.5,
		basePos[2] + fwd[2]*length - up[2]*cup*0.5,
	}

	v0 := b.AddVertex(pBase, up, [2]float64{0.5, 0.0}, sway, 0.25, phase, ao)
	v1 := b.AddVertex(pM1L, up, [2]float64{0.05, 0.34}, sway, 0.62, phase, min(1.0, ao+0.05))
	v2 := b.AddVertex(pM1R, up, [2]float64{0.95, 0.34}, sway, 0.62, phase, min(1.0, ao+0.05))
	v3 := b.AddVertex(pM2L, up, [2]float64{0.0, 0.72}, sway, 0.85, phase, min(1.0, ao+0.08))
	v4 := b.AddVertex(pM2R, up, [2]float64{1.0, 0.72}, sway, 0.85, phase, min(1.0, ao+0.08))
	v5 := b.AddVertex(pTip, up, [2]float64{0.5, 1.0}, sway, 1.0, phase, min(1.0, ao+0.12))

	b.AddTri(v0, v2, v1)
	b.AddQuad(v1, v2, v4, v3)
	b.AddTri(v3, v4, v5)
}

// emitHeartLeafCard emits a 6-vertex heart-shaped ivy leaf card whose basal lobes sit
// slightly behind the stem attachment and whose pointed tip extends forward.
func emitHeartLeafCard(
	b *bushMeshBuilder,
	attachPos, dir [3]float64,
	size, sway, phase, ao float64,
) {
	fwd := scenescatter.CVecNormalize(dir)
	wallN := [3]float64{0, 0, 1}
	side := scenescatter.CVecNormalize(scenescatter.SVecCross(wallN, fwd))
	if scenescatter.CVecDot(side, side) < 1e-4 {
		side = [3]float64{1, 0, 0}
	}
	up := scenescatter.CVecNormalize(scenescatter.SVecCross(fwd, side))
	if up[2] < 0 {
		up = [3]float64{-up[0], -up[1], -up[2]}
		side = [3]float64{-side[0], -side[1], -side[2]}
	}

	hw := 0.50 * size
	// Heart silhouette: stem notch, two rounded basal lobes, two mid shoulders, pointed apex.
	pNotch := attachPos
	pLobeL := [3]float64{
		attachPos[0] - fwd[0]*size*0.14 - side[0]*hw*0.72 + up[0]*size*0.03,
		attachPos[1] - fwd[1]*size*0.14 - side[1]*hw*0.72 + up[1]*size*0.03,
		max(0.005, attachPos[2]-fwd[2]*size*0.14-side[2]*hw*0.72+up[2]*size*0.03),
	}
	pLobeR := [3]float64{
		attachPos[0] - fwd[0]*size*0.14 + side[0]*hw*0.72 + up[0]*size*0.03,
		attachPos[1] - fwd[1]*size*0.14 + side[1]*hw*0.72 + up[1]*size*0.03,
		max(0.005, attachPos[2]-fwd[2]*size*0.14+side[2]*hw*0.72+up[2]*size*0.03),
	}
	pMidL := [3]float64{
		attachPos[0] + fwd[0]*size*0.42 - side[0]*hw + up[0]*size*0.05,
		attachPos[1] + fwd[1]*size*0.42 - side[1]*hw + up[1]*size*0.05,
		max(0.005, attachPos[2]+fwd[2]*size*0.42-side[2]*hw+up[2]*size*0.05),
	}
	pMidR := [3]float64{
		attachPos[0] + fwd[0]*size*0.42 + side[0]*hw + up[0]*size*0.05,
		attachPos[1] + fwd[1]*size*0.42 + side[1]*hw + up[1]*size*0.05,
		max(0.005, attachPos[2]+fwd[2]*size*0.42+side[2]*hw+up[2]*size*0.05),
	}
	pTip := [3]float64{
		attachPos[0] + fwd[0]*size*0.95 + up[0]*size*0.02,
		attachPos[1] + fwd[1]*size*0.95 + up[1]*size*0.02,
		max(0.005, attachPos[2]+fwd[2]*size*0.95+up[2]*size*0.02),
	}

	vNotch := b.AddVertex(pNotch, up, [2]float64{0.5, 0.14}, sway, 0.25, phase, ao)
	vLL := b.AddVertex(pLobeL, up, [2]float64{0.14, 0.0}, sway, 0.55, phase, ao)
	vLR := b.AddVertex(pLobeR, up, [2]float64{0.86, 0.0}, sway, 0.55, phase, ao)
	vML := b.AddVertex(pMidL, up, [2]float64{0.0, 0.48}, sway, 0.78, phase, min(1.0, ao+0.06))
	vMR := b.AddVertex(pMidR, up, [2]float64{1.0, 0.48}, sway, 0.78, phase, min(1.0, ao+0.06))
	vTip := b.AddVertex(pTip, up, [2]float64{0.5, 1.0}, sway, 1.0, phase, min(1.0, ao+0.12))

	b.AddTri(vNotch, vML, vLL)
	b.AddTri(vNotch, vLR, vMR)
	b.AddTri(vNotch, vMR, vML)
	b.AddTri(vML, vMR, vTip)
}

func emitFernLeaflet(
	b *bushMeshBuilder,
	basePos, dir, side [3]float64,
	length, width, sway, phase, ao float64,
) {
	hwBase := 0.30 * width
	hwMid := 0.50 * width
	mid := [3]float64{
		basePos[0] + dir[0]*length*0.50,
		max(0.01, basePos[1]+dir[1]*length*0.50),
		basePos[2] + dir[2]*length*0.50,
	}
	tip := [3]float64{
		basePos[0] + dir[0]*length,
		max(0.01, basePos[1]+dir[1]*length-0.06*length),
		basePos[2] + dir[2]*length,
	}
	up := [3]float64{0, 1, 0}
	vBL := b.AddVertex([3]float64{basePos[0] - side[0]*hwBase, basePos[1] - side[1]*hwBase, basePos[2] - side[2]*hwBase}, up, [2]float64{0.0, 0.0}, sway, 0.28, phase, ao)
	vBR := b.AddVertex([3]float64{basePos[0] + side[0]*hwBase, basePos[1] + side[1]*hwBase, basePos[2] + side[2]*hwBase}, up, [2]float64{1.0, 0.0}, sway, 0.28, phase, ao)
	vML := b.AddVertex([3]float64{mid[0] - side[0]*hwMid, mid[1] - side[1]*hwMid, mid[2] - side[2]*hwMid}, up, [2]float64{0.0, 0.55}, min(1.0, sway+0.05), 0.68, phase, min(1.0, ao+0.06))
	vMR := b.AddVertex([3]float64{mid[0] + side[0]*hwMid, mid[1] + side[1]*hwMid, mid[2] + side[2]*hwMid}, up, [2]float64{1.0, 0.55}, min(1.0, sway+0.05), 0.68, phase, min(1.0, ao+0.06))
	vTip := b.AddVertex(tip, up, [2]float64{0.5, 1.0}, min(1.0, sway+0.10), 1.0, phase, min(1.0, ao+0.12))

	b.AddQuad(vBL, vBR, vMR, vML)
	b.AddTri(vML, vMR, vTip)
}

// emitBerrySphere emits a compact low-poly UV sphere (6x3) for one berry.
func emitBerrySphere(b *bushMeshBuilder, center [3]float64, radius, sway, flutter, phase, ao float64) {
	const lonSegs = 6
	const latSegs = 3
	base := uint32(len(b.positions))
	for lat := 0; lat <= latSegs; lat++ {
		v := float64(lat) / float64(latSegs)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for lon := 0; lon <= lonSegs; lon++ {
			u := float64(lon) / float64(lonSegs)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			pos := [3]float64{
				center[0] + nx*radius,
				center[1] + ny*radius,
				center[2] + nz*radius,
			}
			b.AddVertex(pos, [3]float64{nx, ny, nz}, [2]float64{u, v}, sway, flutter, phase, ao)
		}
	}
	stride := uint32(lonSegs + 1)
	for lat := uint32(0); lat < latSegs; lat++ {
		for lon := uint32(0); lon < lonSegs; lon++ {
			i0 := base + lat*stride + lon
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			if lat > 0 {
				b.AddTri(i0, i1, i2)
			}
			if lat < latSegs-1 {
				b.AddTri(i1, i3, i2)
			}
		}
	}
}

func countBerryClusters(berryB *bushMeshBuilder) int {
	const vertsPerBerry = 7 * 4 // (lonSegs+1)*(latSegs+1)
	return len(berryB.positions) / vertsPerBerry
}

func sampleBushPolyline(pts [][3]float64, t float64) (pos, tang [3]float64) {
	t = scenecore1.Clamp01(t)
	n := len(pts)
	if n == 1 {
		return pts[0], [3]float64{0, 1, 0}
	}
	f := t * float64(n-1)
	i0 := int(math.Floor(f))
	if i0 >= n-1 {
		i0 = n - 2
	}
	i1 := i0 + 1
	u := f - float64(i0)
	pos = scenecore1.CVecLerp(pts[i0], pts[i1], u)
	tang = scenescatter.CVecNormalize(scenescatter.SVecSub(pts[i1], pts[i0]))
	return pos, tang
}

// -----------------------------------------------------------------------------
// Pivot Alignment & Canopy Normal Blending
// -----------------------------------------------------------------------------

func bushBounds(builders ...*bushMeshBuilder) (minX, minY, minZ, maxX, maxY, maxZ float64, ok bool) {
	minX, minY, minZ = math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ = math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, b := range builders {
		for _, p := range b.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
			minZ, maxZ = min(minZ, z), max(maxZ, z)
			ok = true
		}
	}
	return minX, minY, minZ, maxX, maxY, maxZ, ok
}

func shiftBushBuilders(dx, dy, dz float64, builders ...*bushMeshBuilder) {
	for _, b := range builders {
		for i := range b.positions {
			b.positions[i].X -= float32(dx)
			b.positions[i].Y -= float32(dy)
			b.positions[i].Z -= float32(dz)
		}
	}
}

// alignBushBottomPivot places the mesh with minY=0 and centered XZ at (0,0,0).
func alignBushBottomPivot(builders ...*bushMeshBuilder) scenecore4.Box {
	minX, minY, minZ, maxX, maxY, maxZ, ok := bushBounds(builders...)
	if !ok {
		return scenecore4.Box{}
	}
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	shiftBushBuilders(cx, minY, cz, builders...)
	return scenecore4.Box{
		Min: scenecore2.Vec{scenescatter.Round6(minX - cx), 0, scenescatter.Round6(minZ - cz)},
		Max: scenecore2.Vec{scenescatter.Round6(maxX - cx), scenescatter.Round6(maxY - minY), scenescatter.Round6(maxZ - cz)},
	}
}

// alignBushWallPivot places ivy-wall with minY=0, minZ=0 (flat back at z=0), and centered X.
func alignBushWallPivot(builders ...*bushMeshBuilder) scenecore4.Box {
	minX, minY, minZ, maxX, maxY, maxZ, ok := bushBounds(builders...)
	if !ok {
		return scenecore4.Box{}
	}
	cx := 0.5 * (minX + maxX)
	shiftBushBuilders(cx, minY, minZ, builders...)
	return scenecore4.Box{
		Min: scenecore2.Vec{scenescatter.Round6(minX - cx), 0, 0},
		Max: scenecore2.Vec{scenescatter.Round6(maxX - cx), scenescatter.Round6(maxY - minY), scenescatter.Round6(maxZ - minZ)},
	}
}

// alignBushTopPivot places hanging-vine with maxY=0 (ceiling anchor at y=0, all y<=0) and centered XZ.
func alignBushTopPivot(builders ...*bushMeshBuilder) scenecore4.Box {
	minX, minY, minZ, maxX, maxY, maxZ, ok := bushBounds(builders...)
	if !ok {
		return scenecore4.Box{}
	}
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	shiftBushBuilders(cx, maxY, cz, builders...)
	return scenecore4.Box{
		Min: scenecore2.Vec{scenescatter.Round6(minX - cx), scenescatter.Round6(minY - maxY), scenescatter.Round6(minZ - cz)},
		Max: scenecore2.Vec{scenescatter.Round6(maxX - cx), 0, scenescatter.Round6(maxZ - cz)},
	}
}

// applyBushSphericalNormals transfers outward spherical canopy normals (softly blended upward)
// onto foliage leaf cards so shrubs shade as cohesive volumetric canopies.
func applyBushSphericalNormals(b *bushMeshBuilder, bounds scenecore4.Box, centerYFrac, upBias float64) {
	cx := 0.5 * (bounds.Min[0] + bounds.Max[0])
	cy := bounds.Min[1] + centerYFrac*(bounds.Max[1]-bounds.Min[1])
	cz := 0.5 * (bounds.Min[2] + bounds.Max[2])
	for i, p := range b.positions {
		d := [3]float64{float64(p.X) - cx, float64(p.Y) - cy, float64(p.Z) - cz}
		n := scenescatter.CVecNormalize(d)
		n = scenescatter.CVecNormalize([3]float64{n[0], n[1] + upBias, n[2]})
		b.normals[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

// applyBushUpwardCanopyNormals blends upward terrain normals with soft outward spherical normals.
func applyBushUpwardCanopyNormals(b *bushMeshBuilder, bounds scenecore4.Box) {
	maxY := max(bounds.Max[1]-bounds.Min[1], 1e-6)
	cy := 0.15 * maxY
	for i, p := range b.positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		h := scenecore1.Clamp01(y / maxY)
		dy := max(0.08*maxY, y-cy)
		sph := scenescatter.CVecNormalize([3]float64{x, dy, z})
		w := 0.16 + 0.44*h
		n := scenescatter.CVecNormalize([3]float64{w * sph[0], (1.0 - w) + w*sph[1], w * sph[2]})
		b.normals[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

// applyBushWallCanopyNormals blends wall-facing (+Z) normals with soft outward curvature.
func applyBushWallCanopyNormals(b *bushMeshBuilder, bounds scenecore4.Box) {
	cx := 0.5 * (bounds.Min[0] + bounds.Max[0])
	cy := 0.5 * (bounds.Min[1] + bounds.Max[1])
	halfW := max(0.5*(bounds.Max[0]-bounds.Min[0]), 1e-4)
	halfH := max(0.5*(bounds.Max[1]-bounds.Min[1]), 1e-4)
	for i, p := range b.positions {
		nx := 0.28 * ((float64(p.X) - cx) / halfW)
		ny := 0.18*((float64(p.Y)-cy)/halfH) + 0.12
		nz := 0.88
		n := scenescatter.CVecNormalize([3]float64{nx, ny, nz})
		b.normals[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}

// applyBushHangingCanopyNormals computes outward cylindrical/canopy normals for hanging vines.
func applyBushHangingCanopyNormals(b *bushMeshBuilder, bounds scenecore4.Box) {
	cx := 0.5 * (bounds.Min[0] + bounds.Max[0])
	cz := 0.5 * (bounds.Min[2] + bounds.Max[2])
	for i, p := range b.positions {
		dx := float64(p.X) - cx
		dz := float64(p.Z) - cz
		horizLen := math.Hypot(dx, dz)
		var n [3]float64
		if horizLen < 1e-4 {
			n = [3]float64{0, 0.25, 0.96}
		} else {
			n = scenescatter.CVecNormalize([3]float64{dx / horizLen, 0.18, dz / horizLen})
		}
		b.normals[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
}
