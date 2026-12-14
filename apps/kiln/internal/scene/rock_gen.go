package scene

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// Supported procedural rock presets for BuildRock.
const (
	RockPresetBoulder  = "boulder"
	RockPresetCliff    = "cliff"
	RockPresetCrystal  = "crystal"
	RockPresetAsteroid = "asteroid"
	RockPresetPebble   = "pebble"
	RockPresetSlab     = "slab"
)

// Rock generator defaults and bounds.
const (
	DefaultRockSeed   = 1
	DefaultRockSubdiv = 3
	MinRockSubdiv     = 2
	MaxRockSubdiv     = 5
	MaxRockFacets     = 64
	MaxRockBatchCount = 256
	rockAOSamples     = 24
)

// RockPresets returns the supported procedural rock preset names in canonical order.
func RockPresets() []string {
	return []string{
		RockPresetBoulder,
		RockPresetCliff,
		RockPresetCrystal,
		RockPresetAsteroid,
		RockPresetPebble,
		RockPresetSlab,
	}
}

// RockSpec configures Blender-style procedural rock generation in BuildRock.
type RockSpec struct {
	Preset       string      `json:"preset,omitempty"`
	Seed         int64       `json:"seed"`
	Subdiv       int         `json:"subdiv,omitempty"`
	Facets       *int        `json:"facets,omitempty"`
	RoughnessGeo *float64    `json:"roughnessGeo,omitempty"`
	Strata       *float64    `json:"strata,omitempty"`
	Scale        *[3]float64 `json:"scale,omitempty"`
	FlatBottom   *bool       `json:"flatBottom,omitempty"`
	MossVColor   *bool       `json:"mossVColor,omitempty"`
	Color        string      `json:"color,omitempty"`
}

// RockStats summarizes a generated procedural rock mesh.
type RockStats struct {
	Preset        string     `json:"preset"`
	Seed          int64      `json:"seed"`
	Subdiv        int        `json:"subdiv"`
	Facets        int        `json:"facets"`
	RoughnessGeo  float64    `json:"roughnessGeo"`
	Strata        float64    `json:"strata"`
	Scale         [3]float64 `json:"scale"`
	FlatBottom    bool       `json:"flatBottom"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	UVCharts      int        `json:"uvCharts"`
	UVCoverage    float64    `json:"uvCoverage"`
	Bounds        Box        `json:"bounds"`
	HasUVs        bool       `json:"hasUVs"`
	HasTangents   bool       `json:"hasTangents"`
	HasMossVColor bool       `json:"hasMossVColor"`
}

type rockPresetConfig struct {
	facets       int
	facetMinDist float64
	facetMaxDist float64
	facetBlend   float64
	roughnessGeo float64
	ridgedMix    float64
	noiseFreq    float64
	strata       float64
	strataFreq   float64
	scale        [3]float64
	flatBottom   bool
	flatCutFrac  float64
	creaseAngle  float64
	baseColor    string
	roughnessMat float32
	metallicMat  float32
}

func rockPresetByName(preset string) (rockPresetConfig, bool) {
	switch preset {
	case RockPresetBoulder:
		return rockPresetConfig{
			facets:       14,
			facetMinDist: 0.72,
			facetMaxDist: 0.94,
			facetBlend:   0.045,
			roughnessGeo: 0.14,
			ridgedMix:    0.45,
			noiseFreq:    2.2,
			strata:       0.08,
			strataFreq:   4.5,
			scale:        [3]float64{1.15, 0.85, 1.0},
			flatBottom:   true,
			flatCutFrac:  0.16,
			creaseAngle:  38,
			baseColor:    "#7d7b76",
			roughnessMat: 0.88,
			metallicMat:  0.0,
		}, true
	case RockPresetCliff:
		return rockPresetConfig{
			facets:       18,
			facetMinDist: 0.68,
			facetMaxDist: 0.92,
			facetBlend:   0.025,
			roughnessGeo: 0.16,
			ridgedMix:    0.65,
			noiseFreq:    2.5,
			strata:       0.65,
			strataFreq:   7.0,
			scale:        [3]float64{1.0, 2.2, 0.85},
			flatBottom:   true,
			flatCutFrac:  0.14,
			creaseAngle:  36,
			baseColor:    "#6e685f",
			roughnessMat: 0.90,
			metallicMat:  0.0,
		}, true
	case RockPresetCrystal:
		return rockPresetConfig{
			facets:       8,
			facetMinDist: 0.74,
			facetMaxDist: 0.92,
			facetBlend:   0.004,
			roughnessGeo: 0.02,
			ridgedMix:    0.25,
			noiseFreq:    3.0,
			strata:       0.0,
			strataFreq:   5.0,
			scale:        [3]float64{0.55, 1.85, 0.55},
			flatBottom:   true,
			flatCutFrac:  0.15,
			creaseAngle:  15,
			baseColor:    "#7e6bc4",
			roughnessMat: 0.18,
			metallicMat:  0.05,
		}, true
	case RockPresetAsteroid:
		return rockPresetConfig{
			facets:       10,
			facetMinDist: 0.76,
			facetMaxDist: 0.98,
			facetBlend:   0.06,
			roughnessGeo: 0.18,
			ridgedMix:    0.55,
			noiseFreq:    2.4,
			strata:       0.0,
			strataFreq:   4.0,
			scale:        [3]float64{1.12, 0.90, 1.0},
			flatBottom:   false,
			flatCutFrac:  0.14,
			creaseAngle:  42,
			baseColor:    "#4a484c",
			roughnessMat: 0.92,
			metallicMat:  0.08,
		}, true
	case RockPresetPebble:
		return rockPresetConfig{
			facets:       6,
			facetMinDist: 0.84,
			facetMaxDist: 0.98,
			facetBlend:   0.14,
			roughnessGeo: 0.05,
			ridgedMix:    0.10,
			noiseFreq:    1.8,
			strata:       0.0,
			strataFreq:   4.0,
			scale:        [3]float64{1.25, 0.48, 0.95},
			flatBottom:   true,
			flatCutFrac:  0.12,
			creaseAngle:  62,
			baseColor:    "#8b8880",
			roughnessMat: 0.55,
			metallicMat:  0.0,
		}, true
	case RockPresetSlab:
		return rockPresetConfig{
			facets:       14,
			facetMinDist: 0.74,
			facetMaxDist: 0.95,
			facetBlend:   0.025,
			roughnessGeo: 0.09,
			ridgedMix:    0.45,
			noiseFreq:    2.6,
			strata:       0.18,
			strataFreq:   6.0,
			scale:        [3]float64{1.60, 0.28, 1.25},
			flatBottom:   true,
			flatCutFrac:  0.10,
			creaseAngle:  34,
			baseColor:    "#847e74",
			roughnessMat: 0.85,
			metallicMat:  0.0,
		}, true
	default:
		return rockPresetConfig{}, false
	}
}

type resolvedRockSpec struct {
	preset       string
	cfg          rockPresetConfig
	seed         int64
	subdiv       int
	facets       int
	roughnessGeo float64
	strata       float64
	scale        [3]float64
	flatBottom   bool
	mossVColor   bool
	color        string
}

func resolveRockSpec(spec RockSpec) (resolvedRockSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Preset))
	if preset == "" {
		preset = RockPresetBoulder
	}
	cfg, ok := rockPresetByName(preset)
	if !ok {
		return resolvedRockSpec{}, fmt.Errorf("unknown rock preset %q (want %s)", spec.Preset, strings.Join(RockPresets(), ", "))
	}

	subdiv := spec.Subdiv
	if subdiv == 0 {
		subdiv = DefaultRockSubdiv
	}
	if subdiv < MinRockSubdiv || subdiv > MaxRockSubdiv {
		return resolvedRockSpec{}, fmt.Errorf("rock subdiv must be between %d and %d, got %d", MinRockSubdiv, MaxRockSubdiv, subdiv)
	}

	facets := cfg.facets
	if spec.Facets != nil {
		facets = *spec.Facets
	}
	if facets < 0 || facets > MaxRockFacets {
		return resolvedRockSpec{}, fmt.Errorf("rock facets must be between 0 and %d, got %d", MaxRockFacets, facets)
	}

	roughnessGeo := cfg.roughnessGeo
	if spec.RoughnessGeo != nil {
		roughnessGeo = *spec.RoughnessGeo
	}
	if math.IsNaN(roughnessGeo) || math.IsInf(roughnessGeo, 0) || roughnessGeo < 0 || roughnessGeo > 1.5 {
		return resolvedRockSpec{}, fmt.Errorf("rock roughness-geo must be between 0 and 1.5, got %v", roughnessGeo)
	}

	strata := cfg.strata
	if spec.Strata != nil {
		strata = *spec.Strata
	}
	if math.IsNaN(strata) || math.IsInf(strata, 0) || strata < 0 || strata > 2.0 {
		return resolvedRockSpec{}, fmt.Errorf("rock strata must be between 0 and 2.0, got %v", strata)
	}

	rng := newRockRNG(spec.Seed)
	scale := cfg.scale
	if spec.Scale != nil {
		scale = *spec.Scale
	} else {
		// Subtle deterministic per-seed proportion variance when scale is not explicitly fixed.
		for a := range 3 {
			scale[a] = round6(scale[a] * rng.rangeFloat(0.90, 1.10))
		}
	}
	for a, s := range scale {
		if math.IsNaN(s) || math.IsInf(s, 0) || s <= 0 {
			return resolvedRockSpec{}, fmt.Errorf("rock scale component %d must be > 0, got %v", a, s)
		}
	}

	flatBottom := cfg.flatBottom
	if spec.FlatBottom != nil {
		flatBottom = *spec.FlatBottom
	}

	mossVColor := true
	if spec.MossVColor != nil {
		mossVColor = *spec.MossVColor
	}

	col := strings.TrimSpace(spec.Color)
	if col == "" {
		col = cfg.baseColor
	}
	if _, err := parseCurveColor(col); err != nil {
		return resolvedRockSpec{}, fmt.Errorf("rock color: %w", err)
	}

	return resolvedRockSpec{
		preset:       preset,
		cfg:          cfg,
		seed:         spec.Seed,
		subdiv:       subdiv,
		facets:       facets,
		roughnessGeo: roughnessGeo,
		strata:       strata,
		scale:        scale,
		flatBottom:   flatBottom,
		mossVColor:   mossVColor,
		color:        col,
	}, nil
}

// rockRNG is a deterministic SplitMix64 PRNG so rock geometry is identical across platforms.
type rockRNG struct {
	state uint64
}

func newRockRNG(seed int64) *rockRNG {
	s := uint64(seed) ^ 0x524f434b5f47454e
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &rockRNG{state: s}
}

func (r *rockRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *rockRNG) float64() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *rockRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

func (r *rockRNG) signed(amp float64) float64 {
	return (r.float64()*2.0 - 1.0) * amp
}

type rockFacetPlane struct {
	normal [3]float64
	dist   float64
}

type rockCrater struct {
	center [3]float64
	radius float64
	depth  float64
}

// BuildRock generates a deterministic Blender-style procedural game rock (boulder, cliff,
// crystal, asteroid, pebble or slab) with Voronoi planar fracture facets, ridged/FBM micro-detail,
// geological strata, optional flat bottom, weighted crease normals, Smart UV0 + tangents, and
// optional moss/AO/height COLOR_0 vertex colors.
func BuildRock(spec RockSpec) (*Scene, RockStats, error) {
	norm, err := resolveRockSpec(spec)
	if err != nil {
		return nil, RockStats{}, err
	}

	rng := newRockRNG(norm.seed ^ 0x1337c0de)
	dirs, indices := buildGeodesicIcosphere(norm.subdiv)
	if len(dirs) == 0 || len(indices) == 0 {
		return nil, RockStats{}, errors.New("scene: rock icosphere produced empty geometry")
	}

	planes := buildRockFacetPlanes(norm, rng)
	craters := buildRockCraters(norm, rng)

	noiseOffset1 := [3]float64{rng.rangeFloat(-50, 50), rng.rangeFloat(-50, 50), rng.rangeFloat(-50, 50)}
	noiseOffset2 := [3]float64{rng.rangeFloat(-50, 50), rng.rangeFloat(-50, 50), rng.rangeFloat(-50, 50)}
	noiseSeed := uint64(norm.seed) ^ 0x6a09e667f3bcc908

	// Slight per-seed geological dip angle for strata layers.
	dipX := rng.signed(0.10)
	dipZ := rng.signed(0.10)
	strataUp := unitVec3([3]float64{dipX, 1.0, dipZ})

	// 1. Deform unit sphere vertices with Voronoi facets, craters, FBM/ridged noise, strata and scale.
	pts := make([][3]float64, len(dirs))
	for i, dir := range dirs {
		r := evalVoronoiRadius(dir, planes, norm.cfg.facetBlend)

		if len(craters) > 0 {
			r += evalAsteroidCraters(dir, craters)
		}

		if norm.roughnessGeo > 0 {
			freq := norm.cfg.noiseFreq
			p1 := [3]float64{
				dir[0]*freq + noiseOffset1[0],
				dir[1]*freq + noiseOffset1[1],
				dir[2]*freq + noiseOffset1[2],
			}
			p2 := [3]float64{
				dir[0]*freq*1.25 + noiseOffset2[0],
				dir[1]*freq*1.25 + noiseOffset2[1],
				dir[2]*freq*1.25 + noiseOffset2[2],
			}
			fbm := rockFBM(p1, 4, noiseSeed)
			ridged := rockRidged(p2, 4, noiseSeed^0xbb67ae8584caa73b)
			disp := (1.0-norm.cfg.ridgedMix)*fbm + norm.cfg.ridgedMix*(ridged*2.0-1.0)
			r += norm.roughnessGeo * disp
		}

		r = max(r, 0.18)
		p := [3]float64{dir[0] * r, dir[1] * r, dir[2] * r}

		if norm.strata > 0 {
			h := dot3(p, strataUp)
			warp := rockFBM([3]float64{
				p[0]*1.8 + noiseOffset1[0],
				p[1]*1.8 + noiseOffset1[1],
				p[2]*1.8 + noiseOffset1[2],
			}, 2, noiseSeed^0x3c6ef372fe94f82b)
			u := (h + 0.12*warp) * norm.cfg.strataFreq
			stepped := math.Floor(u) + rockSmoothStep(0.18, 0.82, u-math.Floor(u))
			ledge := (stepped - u) * norm.strata * 0.22
			// Expand/recess horizontally along XZ to form geological cliff ledges.
			horizLen := math.Hypot(p[0], p[2])
			if horizLen > 1e-6 {
				factor := max(0.35, 1.0+ledge)
				p[0] *= factor
				p[2] *= factor
			}
		}

		// Apply non-uniform proportions.
		p[0] *= norm.scale[0]
		p[1] *= norm.scale[1]
		p[2] *= norm.scale[2]
		pts[i] = p
	}

	// 2. Apply bottom flattening and ground on Y = 0 (or center at origin for floating asteroids).
	applyRockGrounding(pts, norm.flatBottom, norm.cfg.flatCutFrac)

	// 3. Build raw render3d.Mesh and apply crisp weighted/crease normals.
	positions := make([]math3d.Vec3, len(pts))
	for i, p := range pts {
		positions[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	rawMesh := render3d.Mesh{
		Positions: positions,
		Indices:   indices,
	}
	splitMesh, _, _ := edgeSplitMesh(rawMesh, norm.cfg.creaseAngle, vertexExtras{}, nil)
	rockMesh := weightedNormalsMesh(splitMesh, WeightedNormalAreaAngle)

	// 4. Construct built scene with PBR rock material.
	baseRGBA, err := parseCurveColor(norm.color)
	if err != nil {
		return nil, RockStats{}, err
	}
	rockMat := scenemodel.Material{
		BaseColor:   baseRGBA,
		Roughness:   norm.cfg.roughnessMat,
		Metallic:    norm.cfg.metallicMat,
		DoubleSided: false,
	}

	nodeName := "rock_" + norm.preset
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, RockStats{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts: []scenemodel.Part{{
				Mesh:       rockMesh,
				MeshID:     1,
				MaterialID: 1,
				Material:   rockMat,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	// 5. Smart UV unwrap (UV0) + glTF tangents.
	uvRep, err := ProjectBuiltUVs(built, "", UVProjectOptions{
		Mode:       UVProjectSmart,
		AngleLimit: DefaultSmartAngleLimit,
		Pack:       true,
	})
	if err != nil {
		return nil, RockStats{}, fmt.Errorf("scene: rock smart UV: %w", err)
	}

	// 6. Optional game-ready moss/AO/height COLOR_0 baking.
	if norm.mossVColor {
		if _, err := BakeVertexColors(built, VColorOptions{
			Channels: VColorChannels{
				R: VColorSlope,
				G: VColorAO,
				B: VColorHeight,
			},
			Samples: rockAOSamples,
		}); err != nil {
			return nil, RockStats{}, fmt.Errorf("scene: rock vertex colors: %w", err)
		}
		p := &built.Drawables[0].Parts[0]
		p.Mesh.LinearColors = append(p.Mesh.LinearColors[:0], p.VertexColors...)
	}

	part := &built.Drawables[0].Parts[0]
	bounds := computeRockBounds(part.Mesh.Positions)

	sc := &Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: "rock_" + norm.preset},
	}
	stats := RockStats{
		Preset:        norm.preset,
		Seed:          norm.seed,
		Subdiv:        norm.subdiv,
		Facets:        norm.facets,
		RoughnessGeo:  round6(norm.roughnessGeo),
		Strata:        round6(norm.strata),
		Scale:         norm.scale,
		FlatBottom:    norm.flatBottom,
		Vertices:      len(part.Mesh.Positions),
		Triangles:     len(part.Mesh.Indices) / 3,
		UVCharts:      uvRep.Charts,
		UVCoverage:    uvRep.Coverage,
		Bounds:        bounds,
		HasUVs:        len(part.Mesh.UVs) == len(part.Mesh.Positions) && len(part.Mesh.UVs) > 0,
		HasTangents:   len(part.Mesh.Tangents) == len(part.Mesh.Positions) && len(part.Mesh.Tangents) > 0,
		HasMossVColor: norm.mossVColor && len(part.VertexColors) == len(part.Mesh.Positions),
	}
	return sc, stats, nil
}

// buildGeodesicIcosphere constructs a watertight outward-CCW geodesic sphere by subdividing
// a regular icosahedron subdiv times.
func buildGeodesicIcosphere(subdiv int) ([][3]float64, []uint32) {
	phi := (1.0 + math.Sqrt(5.0)) * 0.5
	rawVerts := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	verts := make([][3]float64, len(rawVerts))
	for i, v := range rawVerts {
		verts[i] = unitVec3(v)
	}

	tris := [][3]uint32{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	// Guarantee outward CCW winding on every base face.
	for i, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		n := cross3(sub3(b, a), sub3(c, a))
		centroid := add3(add3(a, b), c)
		if dot3(n, centroid) < 0 {
			tris[i][1], tris[i][2] = tris[i][2], tris[i][1]
		}
	}

	for range subdiv {
		midCache := make(map[[2]uint32]uint32, len(tris)*2)
		midpoint := func(a, b uint32) uint32 {
			key := [2]uint32{min(a, b), max(a, b)}
			if idx, ok := midCache[key]; ok {
				return idx
			}
			m := unitVec3(add3(verts[a], verts[b]))
			idx := uint32(len(verts))
			verts = append(verts, m)
			midCache[key] = idx
			return idx
		}
		next := make([][3]uint32, 0, len(tris)*4)
		for _, t := range tris {
			a, b, c := t[0], t[1], t[2]
			ab := midpoint(a, b)
			bc := midpoint(b, c)
			ca := midpoint(c, a)
			next = append(next,
				[3]uint32{a, ab, ca},
				[3]uint32{b, bc, ab},
				[3]uint32{c, ca, bc},
				[3]uint32{ab, bc, ca},
			)
		}
		tris = next
	}

	indices := make([]uint32, 0, len(tris)*3)
	for _, t := range tris {
		indices = append(indices, t[0], t[1], t[2])
	}
	return verts, indices
}

func buildRockFacetPlanes(norm resolvedRockSpec, rng *rockRNG) []rockFacetPlane {
	var planes []rockFacetPlane

	switch norm.preset {
	case RockPresetCrystal:
		// Six-sided hexagonal prism walls + pointed pyramidal crown planes.
		twist := rng.rangeFloat(0, math.Pi/3.0)
		for k := range 6 {
			az := twist + float64(k)*(math.Pi/3.0) + rng.signed(0.03)
			ca, sa := math.Cos(az), math.Sin(az)
			// Vertical prism wall.
			planes = append(planes, rockFacetPlane{
				normal: unitVec3([3]float64{ca, rng.signed(0.03), sa}),
				dist:   rng.rangeFloat(0.58, 0.66),
			})
			// Angled pyramidal termination face.
			planes = append(planes, rockFacetPlane{
				normal: unitVec3([3]float64{ca * 0.78, 0.62 + rng.signed(0.04), sa * 0.78}),
				dist:   rng.rangeFloat(0.62, 0.70),
			})
		}
	case RockPresetSlab:
		// Strong top and bottom cleavage planes for a flagstone slab.
		planes = append(planes,
			rockFacetPlane{normal: unitVec3([3]float64{rng.signed(0.05), 1, rng.signed(0.05)}), dist: 0.78},
			rockFacetPlane{normal: unitVec3([3]float64{rng.signed(0.05), -1, rng.signed(0.05)}), dist: 0.78},
		)
	case RockPresetCliff:
		// Flat weathered cap + steep vertical fracture walls.
		planes = append(planes, rockFacetPlane{
			normal: unitVec3([3]float64{rng.signed(0.08), 1, rng.signed(0.08)}),
			dist:   0.86,
		})
	}

	// Distributed Voronoi fracture planes via jittered Fibonacci sphere sampling.
	n := norm.facets
	const goldenAngle = 2.39996322972865332
	azOffset := rng.rangeFloat(0, 2*math.Pi)
	for i := range n {
		y := 1.0 - (2.0*(float64(i)+0.5))/float64(max(n, 1))
		rad := math.Sqrt(max(0.0, 1.0-y*y))
		theta := azOffset + float64(i)*goldenAngle
		nx := math.Cos(theta)*rad + rng.signed(0.24)
		ny := y + rng.signed(0.24)
		nz := math.Sin(theta)*rad + rng.signed(0.24)
		if norm.preset == RockPresetCliff {
			// Bias cliff fractures toward steeper vertical rock faces.
			ny *= 0.45
		} else if norm.preset == RockPresetSlab {
			// Bias slab chipping toward perimeter edges.
			ny *= 0.35
		}
		dir := unitVec3([3]float64{nx, ny, nz})
		dist := rng.rangeFloat(norm.cfg.facetMinDist, norm.cfg.facetMaxDist)
		planes = append(planes, rockFacetPlane{normal: dir, dist: dist})
	}
	return planes
}

func evalVoronoiRadius(dir [3]float64, planes []rockFacetPlane, blend float64) float64 {
	r := 1.0
	for _, pl := range planes {
		d := dot3(dir, pl.normal)
		if d <= 0.08 {
			continue
		}
		rPlane := pl.dist / d
		if blend <= 1e-6 {
			r = min(r, rPlane)
		} else {
			r = rockSmoothMin(r, rPlane, blend)
		}
	}
	return r
}

func rockSmoothMin(a, b, k float64) float64 {
	h := max(k-math.Abs(a-b), 0.0) / k
	return min(a, b) - h*h*k*0.25
}

func buildRockCraters(norm resolvedRockSpec, rng *rockRNG) []rockCrater {
	if norm.preset != RockPresetAsteroid {
		return nil
	}
	count := 8 + int(rng.nextUint64()%5)
	craters := make([]rockCrater, 0, count)
	const goldenAngle = 2.39996322972865332
	az0 := rng.rangeFloat(0, 2*math.Pi)
	for i := range count {
		y := 1.0 - (2.0*(float64(i)+0.5))/float64(count)
		rad := math.Sqrt(max(0.0, 1.0-y*y))
		theta := az0 + float64(i)*goldenAngle + rng.signed(0.35)
		center := unitVec3([3]float64{
			math.Cos(theta)*rad + rng.signed(0.18),
			y + rng.signed(0.18),
			math.Sin(theta)*rad + rng.signed(0.18),
		})
		// Power-law-like size distribution: a couple of large primary craters plus smaller pits.
		t := rng.float64()
		radius := 0.16 + 0.34*t*t
		depth := radius * rng.rangeFloat(0.42, 0.62)
		craters = append(craters, rockCrater{
			center: center,
			radius: radius,
			depth:  depth,
		})
	}
	return craters
}

func evalAsteroidCraters(dir [3]float64, craters []rockCrater) float64 {
	delta := 0.0
	for _, c := range craters {
		dx := dir[0] - c.center[0]
		dy := dir[1] - c.center[1]
		dz := dir[2] - c.center[2]
		dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
		u := dist / c.radius
		if u < 1.0 {
			// Smooth concave impact bowl.
			bowl := 1.0 - u*u
			delta -= c.depth * bowl * math.Sqrt(bowl)
		} else if u < 1.38 {
			// Raised ejecta rim decaying smoothly to zero.
			t := (u - 1.0) / 0.38
			rim := math.Sin(math.Pi * (1.0 - t))
			delta += c.depth * 0.22 * rim * rim
		}
	}
	return delta
}

func applyRockGrounding(pts [][3]float64, flatBottom bool, cutFrac float64) {
	if len(pts) == 0 {
		return
	}
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		minX, maxX = min(minX, p[0]), max(maxX, p[0])
		minY, maxY = min(minY, p[1]), max(maxY, p[1])
		minZ, maxZ = min(minZ, p[2]), max(maxZ, p[2])
	}

	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	if flatBottom {
		spanY := max(maxY-minY, 1e-6)
		cutY := minY + clamp01(cutFrac)*spanY
		bevelY := cutY + 0.04*spanY
		for i := range pts {
			y := pts[i][1]
			if y < cutY {
				y = cutY
			} else if y < bevelY {
				t := (y - cutY) / (bevelY - cutY)
				y = cutY + (bevelY-cutY)*t*t
			}
			pts[i][0] -= cx
			pts[i][1] = y - cutY
			pts[i][2] -= cz
		}
		return
	}

	cy := 0.5 * (minY + maxY)
	for i := range pts {
		pts[i][0] -= cx
		pts[i][1] -= cy
		pts[i][2] -= cz
	}
}

func rockSmoothStep(e0, e1, x float64) float64 {
	t := clamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func rockHash3(ix, iy, iz int64, seed uint64) float64 {
	h := uint64(ix)*0x9e3779b97f4a7c15 ^ uint64(iy)*0xbf58476d1ce4e5b9 ^ uint64(iz)*0x94d049bb133111eb ^ seed
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11)*(2.0/(1<<53)) - 1.0
}

func rockValueNoise3D(p [3]float64, seed uint64) float64 {
	fx, fy, fz := math.Floor(p[0]), math.Floor(p[1]), math.Floor(p[2])
	ix, iy, iz := int64(fx), int64(fy), int64(fz)
	tx, ty, tz := p[0]-fx, p[1]-fy, p[2]-fz
	// Quintic fade curve for C2 continuity.
	ux := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	uy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)
	uz := tz * tz * tz * (tz*(tz*6.0-15.0) + 10.0)

	c000 := rockHash3(ix, iy, iz, seed)
	c100 := rockHash3(ix+1, iy, iz, seed)
	c010 := rockHash3(ix, iy+1, iz, seed)
	c110 := rockHash3(ix+1, iy+1, iz, seed)
	c001 := rockHash3(ix, iy, iz+1, seed)
	c101 := rockHash3(ix+1, iy, iz+1, seed)
	c011 := rockHash3(ix, iy+1, iz+1, seed)
	c111 := rockHash3(ix+1, iy+1, iz+1, seed)

	x00 := c000 + (c100-c000)*ux
	x10 := c010 + (c110-c010)*ux
	x01 := c001 + (c101-c001)*ux
	x11 := c011 + (c111-c011)*ux

	y0 := x00 + (x10-x00)*uy
	y1 := x01 + (x11-x01)*uy
	return y0 + (y1-y0)*uz
}

func rockFBM(p [3]float64, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	freq := 1.0
	norm := 0.0
	for o := range octaves {
		sum += amp * rockValueNoise3D([3]float64{p[0] * freq, p[1] * freq, p[2] * freq}, seed+uint64(o)*0x517cc1b727220a95)
		norm += amp
		amp *= 0.5
		freq *= 2.03
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

func rockRidged(p [3]float64, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	freq := 1.0
	norm := 0.0
	for o := range octaves {
		n := rockValueNoise3D([3]float64{p[0] * freq, p[1] * freq, p[2] * freq}, seed+uint64(o)*0x94d049bb133111eb)
		ridge := 1.0 - math.Abs(n)
		sum += amp * ridge * ridge
		norm += amp
		amp *= 0.5
		freq *= 2.07
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

func computeRockBounds(pos []math3d.Vec3) Box {
	if len(pos) == 0 {
		return Box{}
	}
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, p := range pos {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		minX, maxX = min(minX, x), max(maxX, x)
		minY, maxY = min(minY, y), max(maxY, y)
		minZ, maxZ = min(minZ, z), max(maxZ, z)
	}
	return Box{
		Min: Vec{round6(minX), round6(minY), round6(minZ)},
		Max: Vec{round6(maxX), round6(maxY), round6(maxZ)},
	}
}
