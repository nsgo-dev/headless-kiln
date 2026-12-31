package scenevfx

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported game tree species presets for BuildTree.
const (
	TreePresetOak   = "oak"
	TreePresetPine  = "pine"
	TreePresetBirch = "birch"
	TreePresetDead  = "dead"
	TreePresetBush  = "bush"
)

// Tree generator limits and defaults.
const (
	DefaultTreeSeed      = 42
	MinTreeLevels        = 1
	MaxTreeLevels        = 4
	maxTreeBranchesTotal = 4000
	barkRoughness        = 0.85
	foliageRoughness     = 0.65
)

// TreeSpec configures procedural game tree generation inspired by Blender's Sapling Tree Gen.
type TreeSpec struct {
	Preset      string   `json:"preset,omitempty"`
	Seed        int64    `json:"seed"`
	Height      float64  `json:"height,omitempty"`
	TrunkRadius float64  `json:"trunkRadius,omitempty"`
	Levels      int      `json:"levels,omitempty"`
	Branches    int      `json:"branches,omitempty"`
	Gnarl       *float64 `json:"gnarl,omitempty"`
	LeafDensity *float64 `json:"leafDensity,omitempty"`
	LeafSize    float64  `json:"leafSize,omitempty"`
	BarkColor   string   `json:"barkColor,omitempty"`
	LeafColor   string   `json:"leafColor,omitempty"`
	// WindColors writes the wind-sway weights to COLOR_0, which glTF viewers multiply into the base colour.
	WindColors bool `json:"windColors,omitempty"`
	// Textured makes the tree for the images of timber.DressTree: more leaf cards that grow out of their branch, twig end first, and bark UVs that repeat every 0.45 m.
	Textured bool `json:"textured,omitempty"`
}

// TreeStats summarizes the generated procedural tree mesh.
type TreeStats struct {
	Preset        string         `json:"preset"`
	Seed          int64          `json:"seed"`
	Levels        int            `json:"levels"`
	Branches      int            `json:"branches"`
	LeafCards     int            `json:"leafCards"`
	BarkVertices  int            `json:"barkVertices"`
	BarkTriangles int            `json:"barkTriangles"`
	LeafVertices  int            `json:"leafVertices"`
	LeafTriangles int            `json:"leafTriangles"`
	Bounds        scenecore4.Box `json:"bounds"`
	HasTangents   bool           `json:"hasTangents"`
	HasWindColors bool           `json:"hasWindColors"`
}

type treePresetConfig struct {
	height          float64
	trunkRadius     float64
	levels          int
	branches        int
	gnarl           float64
	leafDensity     float64
	leafSize        float64
	barkColor       string
	leafColor       string
	baseStems       int
	branchStartFrac float64
	downAngleDeg    [5]float64
	lengthRatio     [5]float64
	curveUp         [5]float64
	flare           float64
	trunkTipRatio   float64
	whorled         bool
	whorlSize       int
	leafShape       string // "broad", "needle", "birch", "bush"
}

func presetConfig(preset string) (treePresetConfig, bool) {
	switch preset {
	case TreePresetOak:
		return treePresetConfig{
			height:          7.0,
			trunkRadius:     0.32,
			levels:          3,
			branches:        7,
			gnarl:           0.32,
			leafDensity:     1.0,
			leafSize:        0.58,
			barkColor:       "#5c4330",
			leafColor:       "#3f6e2d",
			baseStems:       1,
			branchStartFrac: 0.34,
			downAngleDeg:    [5]float64{0, 48, 44, 38, 34},
			lengthRatio:     [5]float64{1.0, 0.48, 0.56, 0.54, 0.50},
			curveUp:         [5]float64{0.02, 0.10, 0.12, 0.14, 0.10},
			flare:           1.45,
			trunkTipRatio:   0.14,
			leafShape:       "broad",
		}, true
	case TreePresetPine:
		return treePresetConfig{
			height:          9.0,
			trunkRadius:     0.24,
			levels:          2,
			branches:        18,
			gnarl:           0.10,
			leafDensity:     1.2,
			leafSize:        0.44,
			barkColor:       "#4e3829",
			leafColor:       "#274b2a",
			baseStems:       1,
			branchStartFrac: 0.22,
			downAngleDeg:    [5]float64{0, 96, 52, 42, 36},
			lengthRatio:     [5]float64{1.0, 0.36, 0.44, 0.45, 0.42},
			curveUp:         [5]float64{0.0, -0.14, -0.06, 0.04, 0.04},
			flare:           1.25,
			trunkTipRatio:   0.05,
			whorled:         true,
			whorlSize:       4,
			leafShape:       "needle",
		}, true
	case TreePresetBirch:
		return treePresetConfig{
			height:          7.5,
			trunkRadius:     0.15,
			levels:          3,
			branches:        9,
			gnarl:           0.18,
			leafDensity:     0.9,
			leafSize:        0.38,
			barkColor:       "#ddd9d0",
			leafColor:       "#629438",
			baseStems:       1,
			branchStartFrac: 0.30,
			downAngleDeg:    [5]float64{0, 34, 32, 30, 28},
			lengthRatio:     [5]float64{1.0, 0.36, 0.52, 0.50, 0.46},
			curveUp:         [5]float64{0.03, 0.14, 0.08, -0.04, -0.05},
			flare:           1.15,
			trunkTipRatio:   0.09,
			leafShape:       "birch",
		}, true
	case TreePresetDead:
		return treePresetConfig{
			height:          6.0,
			trunkRadius:     0.28,
			levels:          3,
			branches:        6,
			gnarl:           0.48,
			leafDensity:     0.0,
			leafSize:        0.40,
			barkColor:       "#696159",
			leafColor:       "#5a5248",
			baseStems:       1,
			branchStartFrac: 0.28,
			downAngleDeg:    [5]float64{0, 52, 48, 44, 40},
			lengthRatio:     [5]float64{1.0, 0.46, 0.54, 0.52, 0.48},
			curveUp:         [5]float64{0.02, 0.06, 0.08, 0.06, 0.05},
			flare:           1.40,
			trunkTipRatio:   0.11,
			leafShape:       "broad",
		}, true
	case TreePresetBush:
		return treePresetConfig{
			height:          1.8,
			trunkRadius:     0.06,
			levels:          2,
			branches:        6,
			gnarl:           0.26,
			leafDensity:     1.5,
			leafSize:        0.34,
			barkColor:       "#4f3d2d",
			leafColor:       "#3a732b",
			baseStems:       4,
			branchStartFrac: 0.12,
			downAngleDeg:    [5]float64{26, 44, 38, 34, 30},
			lengthRatio:     [5]float64{1.0, 0.55, 0.55, 0.50, 0.45},
			curveUp:         [5]float64{0.12, 0.14, 0.12, 0.10, 0.08},
			flare:           1.10,
			trunkTipRatio:   0.18,
			leafShape:       "bush",
		}, true
	default:
		return treePresetConfig{}, false
	}
}

type resolvedTreeSpec struct {
	preset      string
	seed        int64
	height      float64
	trunkRadius float64
	levels      int
	branches    int
	gnarl       float64
	leafDensity float64
	leafSize    float64
	barkColor   string
	leafColor   string
	textured    bool
	cfg         treePresetConfig
}

func resolveTreeSpec(spec TreeSpec) (resolvedTreeSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Preset))
	if preset == "" {
		preset = TreePresetOak
	}
	cfg, ok := presetConfig(preset)
	if !ok {
		return resolvedTreeSpec{}, fmt.Errorf("scene: unsupported tree preset %q (want oak, pine, birch, dead or bush)", spec.Preset)
	}

	out := resolvedTreeSpec{
		preset:      preset,
		seed:        spec.Seed,
		height:      cfg.height,
		trunkRadius: cfg.trunkRadius,
		levels:      cfg.levels,
		branches:    cfg.branches,
		gnarl:       cfg.gnarl,
		leafDensity: cfg.leafDensity,
		leafSize:    cfg.leafSize,
		barkColor:   cfg.barkColor,
		leafColor:   cfg.leafColor,
		textured:    spec.Textured,
		cfg:         cfg,
	}

	if spec.Textured {
		// Twigs with holes need more boughs for a full crown than solid cards do.
		switch preset {
		case TreePresetPine:
			out.branches, out.cfg.whorlSize = 35, 5
		case TreePresetOak:
			out.branches = 10
		}
	}

	if spec.Height != 0 {
		if math.IsNaN(spec.Height) || math.IsInf(spec.Height, 0) || spec.Height <= 0 {
			return out, fmt.Errorf("scene: tree height must be positive, got %v", spec.Height)
		}
		out.height = spec.Height
		if spec.TrunkRadius == 0 {
			out.trunkRadius = cfg.trunkRadius * (spec.Height / cfg.height)
		}
		if spec.LeafSize == 0 {
			scale := math.Pow(spec.Height/cfg.height, 0.65)
			out.leafSize = cfg.leafSize * max(0.35, min(2.5, scale))
		}
	}
	if spec.TrunkRadius != 0 {
		if math.IsNaN(spec.TrunkRadius) || math.IsInf(spec.TrunkRadius, 0) || spec.TrunkRadius <= 0 {
			return out, fmt.Errorf("scene: tree trunk-radius must be positive, got %v", spec.TrunkRadius)
		}
		out.trunkRadius = spec.TrunkRadius
	}
	if spec.Levels != 0 {
		if spec.Levels < MinTreeLevels || spec.Levels > MaxTreeLevels {
			return out, fmt.Errorf("scene: tree levels must be between %d and %d, got %d", MinTreeLevels, MaxTreeLevels, spec.Levels)
		}
		out.levels = spec.Levels
	}
	if spec.Branches != 0 {
		if spec.Branches < 1 || spec.Branches > 64 {
			return out, fmt.Errorf("scene: tree branches must be between 1 and 64, got %d", spec.Branches)
		}
		out.branches = spec.Branches
	}
	if spec.Gnarl != nil {
		if math.IsNaN(*spec.Gnarl) || math.IsInf(*spec.Gnarl, 0) || *spec.Gnarl < 0 {
			return out, fmt.Errorf("scene: tree gnarl must be finite and >= 0, got %v", *spec.Gnarl)
		}
		out.gnarl = *spec.Gnarl
	}
	if spec.LeafDensity != nil {
		if math.IsNaN(*spec.LeafDensity) || math.IsInf(*spec.LeafDensity, 0) || *spec.LeafDensity < 0 {
			return out, fmt.Errorf("scene: tree leaf-density must be finite and >= 0, got %v", *spec.LeafDensity)
		}
		out.leafDensity = *spec.LeafDensity
	}
	if spec.LeafSize != 0 {
		if math.IsNaN(spec.LeafSize) || math.IsInf(spec.LeafSize, 0) || spec.LeafSize <= 0 {
			return out, fmt.Errorf("scene: tree leaf-size must be positive, got %v", spec.LeafSize)
		}
		out.leafSize = spec.LeafSize
	}
	if strings.TrimSpace(spec.BarkColor) != "" {
		out.barkColor = strings.TrimSpace(spec.BarkColor)
	}
	if strings.TrimSpace(spec.LeafColor) != "" {
		out.leafColor = strings.TrimSpace(spec.LeafColor)
	}

	if _, err := scenescatter.ParseCurveColor(out.barkColor); err != nil {
		return out, diag.Usagef("-bark-color: %v", err)
	}
	if _, err := scenescatter.ParseCurveColor(out.leafColor); err != nil {
		return out, diag.Usagef("-leaf-color: %v", err)
	}
	return out, nil
}

// treeRNG is a deterministic SplitMix64 generator so tree output is identical across platforms and Go versions.
type TreeRNG struct {
	state uint64
}

func NewTreeRNG(seed int64) *TreeRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &TreeRNG{state: s}
}

func (r *TreeRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *TreeRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *TreeRNG) RangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func (r *TreeRNG) Signed(amp float64) float64 {
	return (r.Float64()*2.0 - 1.0) * amp
}

type treeBranch struct {
	level         int
	points        [][3]float64
	radii         []float64
	arcLens       []float64
	distFromTrunk []float64
	radialSegs    int
}

type leafClusterSpec struct {
	pos           [3]float64
	dir           [3]float64
	size          float64
	distFromTrunk float64
	phase         float64
}

// BuildTree generates a deterministic procedural game tree with a tapered tubular bark mesh,
// crossed double-sided foliage leaf-card clusters with outward spherical canopy normals,
// and, with spec.WindColors, wind-sway vertex colors (COLOR_0: R=height sway, G=branch bend, B=flutter phase, A=1).
func BuildTree(spec TreeSpec) (*sceneclothedit1.Scene, TreeStats, error) {
	norm, err := resolveTreeSpec(spec)
	if err != nil {
		return nil, TreeStats{}, err
	}

	rng := NewTreeRNG(norm.seed)
	var branches []treeBranch

	// 1. Grow trunk(s) and recursive child branches.
	baseStems := norm.cfg.baseStems
	for s := range baseStems {
		origin := [3]float64{0, 0, 0}
		dir := [3]float64{0, 1, 0}
		stemLen := norm.height
		if baseStems > 1 {
			az := (2.0*math.Pi*float64(s))/float64(baseStems) + rng.Signed(0.28)
			tilt := (norm.cfg.downAngleDeg[0] + rng.Signed(8.0)) * math.Pi / 180.0
			origin = [3]float64{
				math.Cos(az) * norm.trunkRadius * 0.9,
				0,
				math.Sin(az) * norm.trunkRadius * 0.9,
			}
			dir = scenescatter.CVecNormalize([3]float64{
				math.Sin(tilt) * math.Cos(az),
				math.Cos(tilt),
				math.Sin(tilt) * math.Sin(az),
			})
			stemLen = norm.height * rng.RangeFloat(0.80, 1.05)
		} else {
			lean := norm.gnarl * 0.10
			dir = scenescatter.CVecNormalize([3]float64{rng.Signed(lean), 1.0, rng.Signed(lean)})
		}
		growBranch(&branches, norm, rng, 0, origin, dir, stemLen, norm.trunkRadius, 0.0)
	}

	if len(branches) == 0 {
		return nil, TreeStats{}, errors.New("scene: tree generator produced no branches")
	}

	// 2. Collect foliage cluster anchors on terminal (and upper sub-terminal) branches.
	var clusters []leafClusterSpec
	if norm.leafDensity > 0 && norm.leafSize > 0 {
		clusters = collectLeafClusters(branches, norm, rng)
	}

	// 3. Build bark geometry (tracking height and trunk-distance per vertex for wind weights).
	barkPos, barkNrm, barkUV, barkIdx, barkDist := buildBarkGeometry(branches, norm.textured)

	// 4. Build foliage leaf-card geometry with outward spherical canopy normals.
	leafPos, leafNrm, leafUV, leafIdx, leafDist, leafPhase, leafCards := buildFoliageGeometry(clusters, norm, rng)

	// 5. Compute global bounds and, on request, wind-sway vertex colors (COLOR_0) across all vertices.
	bounds := computeTreeBounds(barkPos, leafPos)
	var barkColors, leafColors []math3d.Vec4
	if spec.WindColors {
		barkColors, leafColors = treeWindColors(bounds, barkPos, leafPos, barkDist, leafDist, leafPhase)
	} else if norm.textured {
		leafColors = crownShade(leafPos, leafPhase)
	}

	// 6. Assemble bark and foliage meshes with glTF tangents and dual materials.
	barkMesh := sceneuvupright.Mesh(render3d.Mesh{
		Positions:    barkPos,
		Normals:      barkNrm,
		UVs:          barkUV,
		Indices:      barkIdx,
		LinearColors: barkColors,
	})
	if err := sceneuvpack.RegeneratePartTangents(&barkMesh); err != nil {
		return nil, TreeStats{}, fmt.Errorf("scene: tree bark tangents: %w", err)
	}

	barkRGBA, err := scenescatter.ParseCurveColor(norm.barkColor)
	if err != nil {
		return nil, TreeStats{}, err
	}
	barkMat := scenemodel.Material{
		BaseColor:   barkRGBA,
		Roughness:   barkRoughness,
		Metallic:    0,
		DoubleSided: false,
	}

	parts := []scenemodel.Part{{
		Mesh:         barkMesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     barkMat,
		VertexColors: barkMesh.LinearColors,
	}}
	matNames := map[uint32]string{1: "bark"}
	hasTangents := len(barkMesh.Tangents) == len(barkMesh.Positions)

	var leafMesh render3d.Mesh
	if len(leafPos) > 0 {
		leafMesh = render3d.Mesh{
			Positions:    leafPos,
			Normals:      leafNrm,
			UVs:          leafUV,
			Indices:      leafIdx,
			LinearColors: leafColors,
		}
		if err := sceneuvpack.RegeneratePartTangents(&leafMesh); err != nil {
			return nil, TreeStats{}, fmt.Errorf("scene: tree foliage tangents: %w", err)
		}
		leafRGBA, err := scenescatter.ParseCurveColor(norm.leafColor)
		if err != nil {
			return nil, TreeStats{}, err
		}
		leafMat := scenemodel.Material{
			BaseColor:   leafRGBA,
			Roughness:   foliageRoughness,
			Metallic:    0,
			DoubleSided: true,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:         leafMesh,
			MeshID:       2,
			MaterialID:   2,
			Material:     leafMat,
			VertexColors: leafColors,
		})
		matNames[2] = "foliage"
		hasTangents = hasTangents && len(leafMesh.Tangents) == len(leafMesh.Positions)
	}

	nodeName := "tree_" + norm.preset
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, TreeStats{}, err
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
	stats := TreeStats{
		Preset:        norm.preset,
		Seed:          norm.seed,
		Levels:        norm.levels,
		Branches:      len(branches),
		LeafCards:     leafCards,
		BarkVertices:  len(barkMesh.Positions),
		BarkTriangles: len(barkMesh.Indices) / 3,
		LeafVertices:  len(leafMesh.Positions),
		LeafTriangles: len(leafMesh.Indices) / 3,
		Bounds:        bounds,
		HasTangents:   hasTangents,
		HasWindColors: len(barkColors) > 0,
	}
	return sc, stats, nil
}

// crownShade darkens the leaves inside and at the bottom of the crown, which the outer ones keep the light from, and gives each cluster, told apart by its phase, a green of its own.
func crownShade(leafPos []math3d.Vec3, phase []float64) []math3d.Vec4 {
	if len(leafPos) == 0 {
		return nil
	}
	lo, hi := leafPos[0], leafPos[0]
	for _, p := range leafPos {
		lo = math3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
		hi = math3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
	}
	// How far out a leaf is shows among those at its own height, for a crown may be a cone.
	const rows = 12
	row := func(p math3d.Vec3) int {
		return min(rows-1, int(rows*(p.Y-lo.Y)/max(hi.Y-lo.Y, 1e-6)))
	}
	out := func(p math3d.Vec3) float64 {
		return math.Hypot(float64(p.X-(lo.X+hi.X)/2), float64(p.Z-(lo.Z+hi.Z)/2))
	}
	var widest [rows]float64
	for _, p := range leafPos {
		widest[row(p)] = max(widest[row(p)], out(p))
	}
	colors := make([]math3d.Vec4, len(leafPos))
	for i, p := range leafPos {
		up := float64((p.Y - lo.Y) / max(hi.Y-lo.Y, 1e-6))
		rim := max(out(p)/max(widest[row(p)], 1e-6), 3*up-2)
		_, own := math.Modf(phase[i] * 7.31)
		_, warm := math.Modf(phase[i] * 3.17)
		v := (0.25 + 0.75*scenecore1.Clamp01(1.25*rim*rim)*(0.65+0.35*up)) * (0.68 + 0.32*own)
		colors[i] = math3d.Vec4{X: float32(v * (0.82 + 0.18*warm)), Y: float32(v), Z: float32(v * (1 - 0.25*warm)), W: 1}
	}
	return colors
}

// treeWindColors returns COLOR_0 wind-sway weights for the bark and leaf vertices: R the height, G the distance from the trunk and B the leaf cluster's flutter phase.
func treeWindColors(bounds scenecore4.Box, barkPos, leafPos []math3d.Vec3, barkDist, leafDist, leafPhase []float64) (barkColors, leafColors []math3d.Vec4) {
	minY := bounds.Min[1]
	heightSpan := max(bounds.Max[1]-minY, 1e-6)

	var maxDist float64
	for _, d := range barkDist {
		if d > maxDist {
			maxDist = d
		}
	}
	for _, d := range leafDist {
		if d > maxDist {
			maxDist = d
		}
	}
	distScale := 1.0
	if maxDist > 1e-6 {
		distScale = 1.0 / maxDist
	}

	barkColors = make([]math3d.Vec4, len(barkPos))
	for i, p := range barkPos {
		r := scenecore1.Clamp01((float64(p.Y) - minY) / heightSpan)
		g := scenecore1.Clamp01(barkDist[i] * distScale)
		barkColors[i] = math3d.Vec4{X: float32(r), Y: float32(g), Z: 0, W: 1}
	}

	if len(leafPos) > 0 {
		leafColors = make([]math3d.Vec4, len(leafPos))
		for i, p := range leafPos {
			r := scenecore1.Clamp01((float64(p.Y) - minY) / heightSpan)
			g := scenecore1.Clamp01(leafDist[i] * distScale)
			b := scenecore1.Clamp01(leafPhase[i])
			leafColors[i] = math3d.Vec4{X: float32(r), Y: float32(g), Z: float32(b), W: 1}
		}
	}
	return barkColors, leafColors
}

func growBranch(
	branches *[]treeBranch,
	norm resolvedTreeSpec,
	rng *TreeRNG,
	level int,
	origin [3]float64,
	initDir [3]float64,
	length float64,
	baseRadius float64,
	parentDist float64,
) {
	if len(*branches) >= maxTreeBranchesTotal || length <= 1e-4 || baseRadius <= 1e-4 {
		return
	}

	segs := branchSpineSegments(level)
	radialSegs := branchRadialSegments(level)
	segLen := length / float64(segs)

	pts := make([][3]float64, segs+1)
	radii := make([]float64, segs+1)
	arcLens := make([]float64, segs+1)
	dists := make([]float64, segs+1)

	curPos := origin
	curDir := scenescatter.CVecNormalize(initDir)
	pts[0] = curPos
	radii[0] = baseRadius * trunkFlareAt(level, 0, norm.cfg.flare)
	arcLens[0] = 0
	dists[0] = parentDist

	gnarlAmp := norm.gnarl * (0.28 + 0.14*float64(level))
	if level == 0 && norm.preset == TreePresetPine {
		gnarlAmp *= 0.25 // Keep pine spire straight.
	}
	tropism := norm.cfg.curveUp[min(level, 4)]

	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)

		// Organic gnarl perturbation plus species vertical tropism.
		curDir = scenescatter.CVecNormalize([3]float64{
			curDir[0] + rng.Signed(gnarlAmp),
			curDir[1] + tropism/float64(segs) + rng.Signed(gnarlAmp*0.55),
			curDir[2] + rng.Signed(gnarlAmp),
		})
		// Prevent trunk from growing downward.
		if level == 0 && curDir[1] < 0.35 {
			curDir = scenescatter.CVecNormalize([3]float64{curDir[0], 0.55, curDir[2]})
		}

		nextPos := [3]float64{
			curPos[0] + curDir[0]*segLen,
			curPos[1] + curDir[1]*segLen,
			curPos[2] + curDir[2]*segLen,
		}
		if nextPos[1] < 0.02 && i > 0 {
			nextPos[1] = 0.02
		}

		step := scenecore1.CVecDist(curPos, nextPos)
		pts[i] = nextPos
		arcLens[i] = arcLens[i-1] + step

		if level == 0 {
			taper := 1.0 - (1.0-norm.cfg.trunkTipRatio)*math.Pow(t, 0.85)
			radii[i] = max(baseRadius*taper*trunkFlareAt(level, t, norm.cfg.flare), 0.004)
			if norm.cfg.baseStems > 1 {
				dists[i] = arcLens[i] * 0.45
			} else {
				dists[i] = 0
			}
		} else {
			taper := 1.0 - 0.82*t
			radii[i] = max(baseRadius*taper, 0.003)
			dists[i] = parentDist + arcLens[i]
		}
		curPos = nextPos
	}

	br := treeBranch{
		level:         level,
		points:        pts,
		radii:         radii,
		arcLens:       arcLens,
		distFromTrunk: dists,
		radialSegs:    radialSegs,
	}
	*branches = append(*branches, br)

	if level >= norm.levels {
		return
	}

	childLevel := level + 1
	childCount := childBranchCount(norm, level)
	if childCount <= 0 {
		return
	}

	tStart := 0.22
	if level == 0 {
		tStart = norm.cfg.branchStartFrac
	}
	tEnd := 0.96

	// Pine level-0 uses whorled tiers of conifer branches around the vertical spire.
	if level == 0 && norm.cfg.whorled {
		whorlSize := max(norm.cfg.whorlSize, 3)
		numWhorls := max(1, (childCount+whorlSize-1)/whorlSize)
		emitted := 0
		for w := 0; w < numWhorls && emitted < childCount; w++ {
			frac := 0.5
			if numWhorls > 1 {
				frac = float64(w) / float64(numWhorls-1)
			}
			tAttach := tStart + frac*(tEnd-tStart)
			baseAz := rng.RangeFloat(0, 2*math.Pi) + float64(w%2)*(math.Pi/float64(whorlSize))
			inThisWhorl := min(whorlSize, childCount-emitted)
			for k := 0; k < inThisWhorl; k++ {
				az := baseAz + (2.0*math.Pi*float64(k))/float64(inThisWhorl) + rng.Signed(0.20)
				spawnChildBranch(branches, norm, rng, br, childLevel, tAttach, az)
				emitted++
			}
		}
		return
	}

	// Golden-angle phyllotaxis distributes branches cleanly in 360 degrees.
	const goldenAngle = 2.39996322972865332
	az0 := rng.RangeFloat(0, 2*math.Pi)
	for c := 0; c < childCount; c++ {
		frac := 0.5
		if childCount > 1 {
			frac = float64(c) / float64(childCount-1)
		}
		tAttach := scenecore1.Clamp01(tStart + frac*(tEnd-tStart) + rng.Signed(0.03))
		az := az0 + float64(c)*goldenAngle + rng.Signed(0.35)
		spawnChildBranch(branches, norm, rng, br, childLevel, tAttach, az)
	}
}

func spawnChildBranch(
	branches *[]treeBranch,
	norm resolvedTreeSpec,
	rng *TreeRNG,
	parent treeBranch,
	childLevel int,
	tAttach float64,
	azimuth float64,
) {
	pos, tangent, parentRad, parentDist := sampleBranchAt(parent, tAttach)
	parentLen := parent.arcLens[len(parent.arcLens)-1]

	// Compute branch length using species crown envelope.
	env := crownEnvelope(norm.preset, parent.level, tAttach)
	childLen := parentLen * norm.cfg.lengthRatio[min(childLevel, 4)] * env * rng.RangeFloat(0.84, 1.16)
	childRad := min(parentRad*0.68, parentRad*(0.45+0.25*(1.0-tAttach)))
	childRad = max(childRad, 0.004)

	// Build orthonormal frame around parent tangent and tilt outward by downAngle.
	ref := [3]float64{1, 0, 0}
	if math.Abs(scenescatter.CVecDot(tangent, ref)) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	uAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(tangent, ref))
	vAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(tangent, uAxis))

	radial := [3]float64{
		math.Cos(azimuth)*uAxis[0] + math.Sin(azimuth)*vAxis[0],
		math.Cos(azimuth)*uAxis[1] + math.Sin(azimuth)*vAxis[1],
		math.Cos(azimuth)*uAxis[2] + math.Sin(azimuth)*vAxis[2],
	}

	downDeg := norm.cfg.downAngleDeg[min(childLevel, 4)] + rng.Signed(9.0)
	if norm.preset == TreePresetPine && parent.level == 0 {
		// Upper pine whorls angle slightly more upward than lower drooping whorls.
		downDeg = downDeg - 26.0*tAttach
	}
	downRad := downDeg * math.Pi / 180.0
	childDir := scenescatter.CVecNormalize([3]float64{
		tangent[0]*math.Cos(downRad) + radial[0]*math.Sin(downRad),
		tangent[1]*math.Cos(downRad) + radial[1]*math.Sin(downRad),
		tangent[2]*math.Cos(downRad) + radial[2]*math.Sin(downRad),
	})

	growBranch(branches, norm, rng, childLevel, pos, childDir, childLen, childRad, parentDist)
}

func crownEnvelope(preset string, parentLevel int, t float64) float64 {
	if parentLevel > 0 {
		return 0.45 + 0.55*(1.0-0.45*t)
	}
	switch preset {
	case TreePresetPine:
		// Conical silhouette: widest at lower whorls, tapering toward the spire.
		return max(0.18, 1.10-0.88*t)
	case TreePresetBirch:
		// Slender teardrop / ovoid crown.
		return 0.45 + 0.55*math.Sin(math.Pi*scenecore1.Clamp01(t))
	case TreePresetOak:
		// Broad rounded canopy.
		return 0.55 + 0.55*math.Sin(math.Pi*scenecore1.Clamp01((t-0.15)/0.90))
	case TreePresetBush:
		// Low wide dome.
		return 0.72 + 0.35*math.Sin(math.Pi*scenecore1.Clamp01(t))
	default:
		// Deadwood: irregular spreading limbs.
		return 0.55 + 0.45*(1.0-0.55*t)
	}
}

func childBranchCount(norm resolvedTreeSpec, parentLevel int) int {
	base := float64(norm.branches)
	switch parentLevel {
	case 0:
		if norm.cfg.baseStems > 1 {
			return max(2, int(math.Round(base*0.65)))
		}
		return norm.branches
	case 1:
		if norm.preset == TreePresetPine {
			return max(2, int(math.Round(base*0.24)))
		}
		return max(2, int(math.Round(base*0.55)))
	case 2:
		return max(2, int(math.Round(base*0.35)))
	default:
		return max(1, int(math.Round(base*0.22)))
	}
}

func branchSpineSegments(level int) int {
	switch level {
	case 0:
		return 10
	case 1:
		return 7
	case 2:
		return 5
	default:
		return 4
	}
}

func branchRadialSegments(level int) int {
	switch level {
	case 0:
		return 10
	case 1:
		return 7
	case 2:
		return 5
	default:
		return 4
	}
}

func trunkFlareAt(level int, t, flare float64) float64 {
	if level != 0 || t >= 0.18 || flare <= 1.0 {
		return 1.0
	}
	u := 1.0 - t/0.18
	return 1.0 + (flare-1.0)*u*u
}

func sampleBranchAt(br treeBranch, t float64) (pos, tangent [3]float64, radius, dist float64) {
	t = scenecore1.Clamp01(t)
	n := len(br.points)
	if n == 1 {
		return br.points[0], [3]float64{0, 1, 0}, br.radii[0], br.distFromTrunk[0]
	}
	f := t * float64(n-1)
	i0 := int(math.Floor(f))
	if i0 >= n-1 {
		i0 = n - 2
	}
	i1 := i0 + 1
	u := f - float64(i0)

	pos = scenecore1.CVecLerp(br.points[i0], br.points[i1], u)
	tangent = scenescatter.CVecNormalize(scenescatter.SVecSub(br.points[i1], br.points[i0]))
	radius = br.radii[i0] + (br.radii[i1]-br.radii[i0])*u
	dist = br.distFromTrunk[i0] + (br.distFromTrunk[i1]-br.distFromTrunk[i0])*u
	return pos, tangent, radius, dist
}

func collectLeafClusters(branches []treeBranch, norm resolvedTreeSpec, rng *TreeRNG) []leafClusterSpec {
	var clusters []leafClusterSpec
	for _, br := range branches {
		// Place foliage primarily on terminal branches, plus upper sub-terminal twigs.
		isTerminal := br.level == norm.levels
		isSubTerminal := norm.levels >= 2 && br.level == norm.levels-1
		if !isTerminal && !isSubTerminal {
			continue
		}

		var count int
		var tStart float64
		density := norm.leafDensity
		if norm.textured {
			// A card with holes hides less than a full one. The many boughs of a conifer make up for it.
			density *= 3.2
			if norm.preset == TreePresetPine {
				density *= 0.5
			}
		}
		if isTerminal {
			baseCount := 3.0
			if norm.preset == TreePresetPine || norm.preset == TreePresetBush {
				baseCount = 4.0
			}
			count = max(1, int(math.Round(baseCount*density)))
			tStart = 0.35
			if norm.preset == TreePresetPine || norm.preset == TreePresetBush {
				tStart = 0.15
			}
			if norm.textured {
				tStart = 0.1
			}
		} else {
			count = int(math.Round(1.2 * density))
			tStart = 0.65
			if norm.textured {
				tStart = 0.3
			}
		}
		if count <= 0 {
			continue
		}

		for i := range count {
			frac := 1.0
			if count > 1 {
				frac = float64(i) / float64(count-1)
			}
			t := tStart + frac*(1.0-tStart)
			pos, dir, _, dist := sampleBranchAt(br, t)
			jitter := norm.leafSize * 0.18
			pos[0] += rng.Signed(jitter)
			pos[1] += rng.Signed(jitter * 0.6)
			pos[2] += rng.Signed(jitter)

			size := norm.leafSize * rng.RangeFloat(0.82, 1.20)
			if norm.textured {
				size *= 1.2
				if norm.preset == TreePresetPine {
					// The crown of a conifer runs out into a point.
					size *= 1.35 - 0.95*scenecore1.Clamp01(pos[1]/norm.height)
				}
			}
			clusters = append(clusters, leafClusterSpec{
				pos:           pos,
				dir:           dir,
				size:          size,
				distFromTrunk: dist,
				phase:         rng.Float64(),
			})
		}
	}

	// Ensure pine spire tip also has a needle tuft.
	if norm.preset == TreePresetPine && len(branches) > 0 {
		trunk := branches[0]
		topIdx := len(trunk.points) - 1
		clusters = append(clusters, leafClusterSpec{
			pos:           trunk.points[topIdx],
			dir:           [3]float64{0, 1, 0},
			size:          norm.leafSize * 0.9,
			distFromTrunk: trunk.distFromTrunk[topIdx],
			phase:         rng.Float64(),
		})
	}
	return clusters
}

func buildBarkGeometry(branches []treeBranch, textured bool) (
	positions []math3d.Vec3,
	normals []math3d.Vec3,
	uvs []math3d.Vec2,
	indices []uint32,
	dists []float64,
) {
	for _, br := range branches {
		nPts := len(br.points)
		if nPts < 2 {
			continue
		}
		totalLen := br.arcLens[nPts-1]
		if totalLen <= 1e-7 {
			continue
		}

		samples := make([]scenescatter.InternalCurveSample, nPts)
		for i := range nPts {
			samples[i] = scenescatter.InternalCurveSample{
				Pos:    br.points[i],
				Radius: br.radii[i],
				ArcLen: br.arcLens[i],
			}
		}
		frames := scenescatter.ComputeBishopFrames(samples, false, 0, totalLen)

		rSegs := br.radialSegs
		ringCols := rSegs + 1
		baseVert := uint32(len(positions))

		// Continuous arc-length V coordinate scaled proportionally to base circumference for square bark tiling.
		circumference := max(2.0*math.Pi*br.radii[0], 0.18)
		vScale, repeats := 1.0/circumference, 1.0
		if textured {
			repeats = max(1, math.Round(circumference/0.45))
			vScale *= repeats
		}

		for i := range nPts {
			fr := frames[i]
			r := br.radii[i]
			vCoord := float32(br.arcLens[i] * vScale)
			dTrunk := br.distFromTrunk[i]

			for j := 0; j <= rSegs; j++ {
				theta := 2.0 * math.Pi * float64(j) / float64(rSegs)
				c, s := math.Cos(theta), math.Sin(theta)

				nx := fr.Right[0]*c + fr.Up[0]*s
				ny := fr.Right[1]*c + fr.Up[1]*s
				nz := fr.Right[2]*c + fr.Up[2]*s
				n3 := scenescatter.CVecNormalize([3]float64{nx, ny, nz})

				px := br.points[i][0] + n3[0]*r
				py := br.points[i][1] + n3[1]*r
				pz := br.points[i][2] + n3[2]*r

				positions = append(positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
				normals = append(normals, math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])})
				uvs = append(uvs, math3d.Vec2{X: float32(float64(j) / float64(rSegs) * repeats), Y: vCoord})
				dists = append(dists, dTrunk)
			}
		}

		// Stitch quads between consecutive rings (CCW outward winding).
		for i := 0; i < nPts-1; i++ {
			row0 := baseVert + uint32(i*ringCols)
			row1 := baseVert + uint32((i+1)*ringCols)
			for j := 0; j < rSegs; j++ {
				v00 := row0 + uint32(j)
				v01 := row0 + uint32(j+1)
				v10 := row1 + uint32(j)
				v11 := row1 + uint32(j+1)
				indices = append(indices, v00, v01, v11, v00, v11, v10)
			}
		}

		// Cap branch tip so tubes have no open ends.
		last := nPts - 1
		addBranchCap(&positions, &normals, &uvs, &indices, &dists,
			br.points[last], frames[last], br.radii[last], rSegs, br.distFromTrunk[last], false)
		// Cap trunk base at ground level.
		if br.level == 0 {
			addBranchCap(&positions, &normals, &uvs, &indices, &dists,
				br.points[0], frames[0], br.radii[0], rSegs, br.distFromTrunk[0], true)
		}
	}
	return positions, normals, uvs, indices, dists
}

func addBranchCap(
	positions, normals *[]math3d.Vec3,
	uvs *[]math3d.Vec2,
	indices *[]uint32,
	dists *[]float64,
	center [3]float64,
	fr scenescatter.CurveFrame,
	radius float64,
	rSegs int,
	dist float64,
	isStart bool,
) {
	if radius <= 1e-6 || rSegs < 3 {
		return
	}
	capN := fr.Tangent
	if isStart {
		capN = [3]float64{-capN[0], -capN[1], -capN[2]}
	}
	n32 := math3d.Vec3{X: float32(capN[0]), Y: float32(capN[1]), Z: float32(capN[2])}

	centerIdx := uint32(len(*positions))
	*positions = append(*positions, math3d.Vec3{X: float32(center[0]), Y: float32(center[1]), Z: float32(center[2])})
	*normals = append(*normals, n32)
	*uvs = append(*uvs, math3d.Vec2{X: 0.5, Y: 0.5})
	*dists = append(*dists, dist)

	rimStart := uint32(len(*positions))
	for j := range rSegs {
		theta := 2.0 * math.Pi * float64(j) / float64(rSegs)
		c, s := math.Cos(theta), math.Sin(theta)
		px := center[0] + (fr.Right[0]*c+fr.Up[0]*s)*radius
		py := center[1] + (fr.Right[1]*c+fr.Up[1]*s)*radius
		pz := center[2] + (fr.Right[2]*c+fr.Up[2]*s)*radius
		*positions = append(*positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
		*normals = append(*normals, n32)
		*uvs = append(*uvs, math3d.Vec2{X: float32(0.5 + 0.5*c), Y: float32(0.5 + 0.5*s)})
		*dists = append(*dists, dist)
	}
	n := uint32(rSegs)
	for j := range n {
		jNext := (j + 1) % n
		if isStart {
			*indices = append(*indices, centerIdx, rimStart+jNext, rimStart+j)
		} else {
			*indices = append(*indices, centerIdx, rimStart+j, rimStart+jNext)
		}
	}
}

func buildFoliageGeometry(
	clusters []leafClusterSpec,
	norm resolvedTreeSpec,
	rng *TreeRNG,
) (
	positions []math3d.Vec3,
	normals []math3d.Vec3,
	uvs []math3d.Vec2,
	indices []uint32,
	dists []float64,
	phases []float64,
	leafCards int,
) {
	if len(clusters) == 0 {
		return nil, nil, nil, nil, nil, nil, 0
	}

	// Each cluster emits a crossed pair of angled double-sided diamond/quad leaf cards (2 cards = 4 tris).
	const cardsPerCluster = 2
	estVerts := len(clusters) * cardsPerCluster * 4
	estIdx := len(clusters) * cardsPerCluster * 6

	positions = make([]math3d.Vec3, 0, estVerts)
	uvs = make([]math3d.Vec2, 0, estVerts)
	indices = make([]uint32, 0, estIdx)
	dists = make([]float64, 0, estVerts)
	phases = make([]float64, 0, estVerts)

	aspectW := 0.85
	aspectL := 1.0
	if norm.cfg.leafShape == "needle" {
		aspectW = 0.55
		aspectL = 1.25
	} else if norm.cfg.leafShape == "birch" {
		aspectW = 0.72
		aspectL = 1.05
	}
	if norm.textured {
		aspectW, aspectL = 1, 1
	}

	for _, cl := range clusters {
		// Orthonormal basis aligned with cluster branch direction.
		fwd := scenescatter.CVecNormalize(cl.dir)
		ref := [3]float64{0, 1, 0}
		if math.Abs(scenescatter.CVecDot(fwd, ref)) > 0.92 {
			ref = [3]float64{1, 0, 0}
		}
		right := scenescatter.CVecNormalize(scenescatter.SVecCross(ref, fwd))
		up := scenescatter.CVecNormalize(scenescatter.SVecCross(fwd, right))

		baseRoll := rng.RangeFloat(0, math.Pi)
		hw := 0.5 * cl.size * aspectW
		hl := 0.5 * cl.size * aspectL

		for c := range cardsPerCluster {
			// Crossed cards rotated ~75-90 deg around fwd with slight pitch variation.
			roll := baseRoll + float64(c)*(math.Pi*0.46) + rng.Signed(0.18)
			if norm.textured && norm.cfg.leafShape == "needle" {
				// The twigs of a conifer spread flat to both sides of their branch.
				roll = rng.Signed(0.45)
			}
			cr, sr := math.Cos(roll), math.Sin(roll)
			cardSide := [3]float64{
				cr*right[0] + sr*up[0],
				cr*right[1] + sr*up[1],
				cr*right[2] + sr*up[2],
			}
			cardNormal := [3]float64{
				-sr*right[0] + cr*up[0],
				-sr*right[1] + cr*up[1],
				-sr*right[2] + cr*up[2],
			}
			tilt := rng.Signed(0.28)
			ct, st := math.Cos(tilt), math.Sin(tilt)
			cardFwd := scenescatter.CVecNormalize([3]float64{
				ct*fwd[0] + st*cardNormal[0],
				ct*fwd[1] + st*cardNormal[1],
				ct*fwd[2] + st*cardNormal[2],
			})
			pos := cl.pos
			if norm.textured {
				// The twig leaves its branch to one side, towards the light, and its base sits on the branch.
				lean := rng.RangeFloat(0.35, 1.05)
				if norm.cfg.leafShape == "needle" {
					lean *= 0.7
				}
				if c%2 == 1 {
					lean = -lean
				}
				for k := range 3 {
					cardFwd[k] = fwd[k] + lean*cardSide[k]
				}
				cardFwd[1] += 0.25
				cardFwd = scenescatter.CVecNormalize(cardFwd)
				cardSide = scenescatter.CVecNormalize(scenescatter.SVecCross(cardNormal, cardFwd))
				for k := range 3 {
					pos[k] += cardFwd[k] * hl * 0.96
				}
			}

			// 4 corners of the quad card with [0,1]^2 UV0, the base of the leaf at the bottom of an image.
			p0 := [3]float64{
				pos[0] - cardSide[0]*hw - cardFwd[0]*hl,
				pos[1] - cardSide[1]*hw - cardFwd[1]*hl,
				pos[2] - cardSide[2]*hw - cardFwd[2]*hl,
			}
			p1 := [3]float64{
				pos[0] + cardSide[0]*hw - cardFwd[0]*hl,
				pos[1] + cardSide[1]*hw - cardFwd[1]*hl,
				pos[2] + cardSide[2]*hw - cardFwd[2]*hl,
			}
			p2 := [3]float64{
				pos[0] + cardSide[0]*hw + cardFwd[0]*hl,
				pos[1] + cardSide[1]*hw + cardFwd[1]*hl,
				pos[2] + cardSide[2]*hw + cardFwd[2]*hl,
			}
			p3 := [3]float64{
				pos[0] - cardSide[0]*hw + cardFwd[0]*hl,
				pos[1] - cardSide[1]*hw + cardFwd[1]*hl,
				pos[2] - cardSide[2]*hw + cardFwd[2]*hl,
			}

			base := uint32(len(positions))
			positions = append(positions,
				math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
				math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
				math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
				math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
			)
			uvs = append(uvs,
				math3d.Vec2{X: 0, Y: 1},
				math3d.Vec2{X: 1, Y: 1},
				math3d.Vec2{X: 1, Y: 0},
				math3d.Vec2{X: 0, Y: 0},
			)
			indices = append(indices, base, base+1, base+2, base, base+2, base+3)
			if norm.textured {
				// A back of its own, for a renderer turns the normals round on the back of a double-sided card, which would light every other card from the wrong side.
				indices = append(indices, base, base+2, base+1, base, base+3, base+2)
			}

			// Leaf tip gets slightly more secondary bend than leaf base.
			dBase := cl.distFromTrunk
			dTip := cl.distFromTrunk + cl.size*0.5
			dists = append(dists, dBase, dBase, dTip, dTip)
			phases = append(phases, cl.phase, cl.phase, cl.phase, cl.phase)
			leafCards++
		}
	}

	// Outward spherical canopy normals (matching Blender's Data Transfer foliage normal workflow).
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	for _, p := range positions {
		minX, maxX = min(minX, float64(p.X)), max(maxX, float64(p.X))
		minY, maxY = min(minY, float64(p.Y)), max(maxY, float64(p.Y))
		minZ, maxZ = min(minZ, float64(p.Z)), max(maxZ, float64(p.Z))
	}
	canopyCenter := [3]float64{
		0.5 * (minX + maxX),
		minY + 0.42*(maxY-minY),
		0.5 * (minZ + maxZ),
	}

	normals = make([]math3d.Vec3, len(positions))
	for i, p := range positions {
		d := [3]float64{
			float64(p.X) - canopyCenter[0],
			float64(p.Y) - canopyCenter[1],
			float64(p.Z) - canopyCenter[2],
		}
		n := scenescatter.CVecNormalize(d)
		normals[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}

	return positions, normals, uvs, indices, dists, phases, leafCards
}

func computeTreeBounds(barkPos, leafPos []math3d.Vec3) scenecore4.Box {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	add := func(pts []math3d.Vec3) {
		for _, p := range pts {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
			minZ, maxZ = min(minZ, z), max(maxZ, z)
		}
	}
	add(barkPos)
	add(leafPos)
	if math.IsInf(minX, 1) {
		return scenecore4.Box{}
	}
	return scenecore4.Box{
		Min: scenecore2.Vec{scenescatter.Round6(minX), scenescatter.Round6(minY), scenescatter.Round6(minZ)},
		Max: scenecore2.Vec{scenescatter.Round6(maxX), scenescatter.Round6(maxY), scenescatter.Round6(maxZ)},
	}
}
