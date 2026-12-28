package sceneperf

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural sky cloud types for BuildCloud.
const (
	CloudTypeCumulus      = "cumulus"
	CloudTypeCirrus       = "cirrus"
	CloudTypeStormAnvil   = "storm-anvil"
	CloudTypeStylizedPuff = "stylized-puff"
	CloudTypeFloatingRing = "floating-ring"
	CloudTypeCloudBank    = "cloud-bank"
)

// Supported cloud lighting / color mood themes for BuildCloud.
const (
	CloudMoodDay    = "day"
	CloudMoodSunset = "sunset"
	CloudMoodStorm  = "storm"
	CloudMoodAlien  = "alien"
)

// Cloud generator defaults and validation bounds.
const (
	DefaultCloudSeed        = int64(1)
	DefaultCloudDetail      = 2
	MinCloudDetail          = 1
	MaxCloudDetail          = 4
	DefaultCloudNormalBlend = 0.75
	MinCloudPuffCount       = 1
	MaxCloudPuffCount       = 96

	cloudRoughnessMat     = 0.94
	cloudCirrusRoughness  = 0.90
	cloudGlowRoughnessMat = 0.25
)

// CloudTypes returns all 6 supported procedural sky cloud types in canonical order.
func CloudTypes() []string {
	return []string{
		CloudTypeCumulus,
		CloudTypeCirrus,
		CloudTypeStormAnvil,
		CloudTypeStylizedPuff,
		CloudTypeFloatingRing,
		CloudTypeCloudBank,
	}
}

// CloudMoods returns all 4 supported cloud color/lighting moods in canonical order.
func CloudMoods() []string {
	return []string{
		CloudMoodDay,
		CloudMoodSunset,
		CloudMoodStorm,
		CloudMoodAlien,
	}
}

// CloudSpec configures procedural stylized & volumetric game sky cloud generation in BuildCloud.
type CloudSpec struct {
	Type        string   `json:"type,omitempty"`
	Mood        string   `json:"mood,omitempty"`
	Width       float64  `json:"width,omitempty"`
	Height      float64  `json:"height,omitempty"`
	PuffCount   int      `json:"puffCount,omitempty"`
	Detail      int      `json:"detail,omitempty"`
	NormalBlend *float64 `json:"normalBlend,omitempty"`
	StormGlow   bool     `json:"stormGlow,omitempty"`
	Seed        int64    `json:"seed"`
}

// CloudStats summarizes a generated procedural sky cloud mesh and its shading metadata.
type CloudStats struct {
	Type            string         `json:"type"`
	Mood            string         `json:"mood"`
	Seed            int64          `json:"seed"`
	Width           float64        `json:"width"`
	Height          float64        `json:"height"`
	PuffCount       int            `json:"puffCount"`
	Detail          int            `json:"detail"`
	NormalBlend     float64        `json:"normalBlend"`
	StormGlow       bool           `json:"stormGlow"`
	FlatBottom      bool           `json:"flatBottom"`
	TopColor        string         `json:"topColor"`
	BottomColor     string         `json:"bottomColor"`
	Materials       []string       `json:"materials"`
	Vertices        int            `json:"vertices"`
	Triangles       int            `json:"triangles"`
	Bounds          scenecore4.Box `json:"bounds"`
	HasUVs          bool           `json:"hasUVs"`
	HasNormals      bool           `json:"hasNormals"`
	HasTangents     bool           `json:"hasTangents"`
	HasVertexColors bool           `json:"hasVertexColors"`         // true when an alpha-blended part (cirrus ribbons, storm glow) keeps white COLOR_0 carrying the edge fade in alpha
	MaskAttribute   string         `json:"maskAttribute,omitempty"` // custom vertex attribute holding the cloud mask (R sun-lit height, G thickness, B phase, A edge fade), kept out of COLOR_0
}

// CloudMaskAttribute is the custom vertex attribute (glTF `_CLOUD_MASK`, four floats) on every part kiln gen mesh cloud builds, holding the mask a game's cloud shader reads: R the sun-lit height from 0 at the underside to 1 at the top, G the core-to-rim thickness, B the per-lobe phase and A the soft edge fade.
const CloudMaskAttribute = "_CLOUD_MASK"

type cloudTypeDefaults struct {
	width      float64
	height     float64
	puffCount  int
	flatBottom bool
}

func cloudDefaultsForType(kind string) (cloudTypeDefaults, bool) {
	switch kind {
	case CloudTypeCumulus:
		return cloudTypeDefaults{width: 8.0, height: 4.2, puffCount: 14, flatBottom: true}, true
	case CloudTypeCirrus:
		return cloudTypeDefaults{width: 14.0, height: 1.6, puffCount: 7, flatBottom: false}, true
	case CloudTypeStormAnvil:
		return cloudTypeDefaults{width: 12.0, height: 11.0, puffCount: 24, flatBottom: true}, true
	case CloudTypeStylizedPuff:
		return cloudTypeDefaults{width: 7.0, height: 4.5, puffCount: 9, flatBottom: true}, true
	case CloudTypeFloatingRing:
		return cloudTypeDefaults{width: 18.0, height: 3.2, puffCount: 18, flatBottom: true}, true
	case CloudTypeCloudBank:
		return cloudTypeDefaults{width: 24.0, height: 4.5, puffCount: 28, flatBottom: true}, true
	default:
		return cloudTypeDefaults{}, false
	}
}

type cloudMoodPalette struct {
	baseColor   string
	topColor    string
	bottomColor string
	emissive    [3]float32
	glowColor   string
	glowEmiss   [3]float32
}

func cloudPaletteForMood(mood string) (cloudMoodPalette, bool) {
	switch mood {
	case CloudMoodDay:
		return cloudMoodPalette{
			baseColor:   "#f5f7fb",
			topColor:    "#fffaf2",
			bottomColor: "#8ea0b8",
			emissive:    [3]float32{0.03, 0.035, 0.045},
			glowColor:   "#a8d4ff",
			glowEmiss:   [3]float32{1.1, 1.45, 2.2},
		}, true
	case CloudMoodSunset:
		return cloudMoodPalette{
			baseColor:   "#ffb88c",
			topColor:    "#ffd199",
			bottomColor: "#5e4578",
			emissive:    [3]float32{0.08, 0.04, 0.03},
			glowColor:   "#ff9f6e",
			glowEmiss:   [3]float32{2.1, 1.05, 0.75},
		}, true
	case CloudMoodStorm:
		return cloudMoodPalette{
			baseColor:   "#768091",
			topColor:    "#b6bec9",
			bottomColor: "#2d3440",
			emissive:    [3]float32{0.01, 0.012, 0.018},
			glowColor:   "#9bc4ff",
			glowEmiss:   [3]float32{1.2, 1.55, 2.6},
		}, true
	case CloudMoodAlien:
		return cloudMoodPalette{
			baseColor:   "#7ce6da",
			topColor:    "#8cf5e6",
			bottomColor: "#b8459e",
			emissive:    [3]float32{0.16, 0.30, 0.34},
			glowColor:   "#f06bff",
			glowEmiss:   [3]float32{2.2, 0.65, 2.4},
		}, true
	default:
		return cloudMoodPalette{}, false
	}
}

type resolvedCloudSpec struct {
	kind        string
	mood        string
	seed        int64
	width       float64
	height      float64
	puffCount   int
	detail      int
	normalBlend float64
	stormGlow   bool
	flatBottom  bool
	palette     cloudMoodPalette
}

func resolveCloudSpec(spec CloudSpec) (resolvedCloudSpec, error) {
	kind := strings.ToLower(strings.TrimSpace(spec.Type))
	if kind == "" {
		kind = CloudTypeCumulus
	}
	defs, ok := cloudDefaultsForType(kind)
	if !ok {
		return resolvedCloudSpec{}, fmt.Errorf(
			"scene: unsupported cloud type %q (want cumulus, cirrus, storm-anvil, stylized-puff, floating-ring or cloud-bank)",
			spec.Type,
		)
	}

	mood := strings.ToLower(strings.TrimSpace(spec.Mood))
	if mood == "" {
		if kind == CloudTypeStormAnvil {
			mood = CloudMoodStorm
		} else {
			mood = CloudMoodDay
		}
	}
	palette, ok := cloudPaletteForMood(mood)
	if !ok {
		return resolvedCloudSpec{}, fmt.Errorf(
			"scene: unsupported cloud mood %q (want day, sunset, storm or alien)",
			spec.Mood,
		)
	}

	width := defs.width
	if spec.Width != 0 {
		if math.IsNaN(spec.Width) || math.IsInf(spec.Width, 0) || spec.Width <= 0 {
			return resolvedCloudSpec{}, fmt.Errorf("scene: cloud width must be positive, got %v", spec.Width)
		}
		width = spec.Width
	}

	height := defs.height
	if spec.Height != 0 {
		if math.IsNaN(spec.Height) || math.IsInf(spec.Height, 0) || spec.Height <= 0 {
			return resolvedCloudSpec{}, fmt.Errorf("scene: cloud height must be positive, got %v", spec.Height)
		}
		height = spec.Height
	}

	puffCount := defs.puffCount
	if spec.PuffCount != 0 {
		if spec.PuffCount < MinCloudPuffCount || spec.PuffCount > MaxCloudPuffCount {
			return resolvedCloudSpec{}, fmt.Errorf(
				"scene: cloud puff-count must be between %d and %d, got %d",
				MinCloudPuffCount, MaxCloudPuffCount, spec.PuffCount,
			)
		}
		puffCount = spec.PuffCount
	}

	detail := DefaultCloudDetail
	if spec.Detail != 0 {
		if spec.Detail < MinCloudDetail || spec.Detail > MaxCloudDetail {
			return resolvedCloudSpec{}, fmt.Errorf(
				"scene: cloud detail must be between %d and %d, got %d",
				MinCloudDetail, MaxCloudDetail, spec.Detail,
			)
		}
		detail = spec.Detail
	}

	normalBlend := DefaultCloudNormalBlend
	if spec.NormalBlend != nil {
		nb := *spec.NormalBlend
		if math.IsNaN(nb) || math.IsInf(nb, 0) || nb < 0 || nb > 1 {
			return resolvedCloudSpec{}, fmt.Errorf("scene: cloud normal-blend must be in [0, 1], got %v", nb)
		}
		normalBlend = nb
	}

	return resolvedCloudSpec{
		kind:        kind,
		mood:        mood,
		seed:        spec.Seed,
		width:       width,
		height:      height,
		puffCount:   puffCount,
		detail:      detail,
		normalBlend: normalBlend,
		stormGlow:   spec.StormGlow,
		flatBottom:  defs.flatBottom,
		palette:     palette,
	}, nil
}

// cloudRNG is a deterministic SplitMix64 PRNG so cloud meshes are bit-exact across platforms.
type cloudRNG struct {
	state uint64
}

func newCloudRNG(seed int64) *cloudRNG {
	s := uint64(seed) ^ 0x434c4f55445f4745
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &cloudRNG{state: s}
}

func (r *cloudRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *cloudRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *cloudRNG) RangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func (r *cloudRNG) Signed(amp float64) float64 {
	return (r.Float64()*2.0 - 1.0) * amp
}

// cloudCluster records a contiguous vertex range belonging to one cloud cluster
// so spherical normal blending and core-to-rim thickness can be evaluated per cluster.
type cloudCluster struct {
	startVert int
	endVert   int
	centroid  [3]float64
	radii     [3]float64
}

// cloudMeshBuilder accumulates cloud geometry with positions, normals, UVs, and the cloud mask channels that cloudPart moves into CloudMaskAttribute:
//   - R (X): vertical sun-lit height gradient [0 dark underside -> 1 bright sun-kissed top]
//   - G (Y): core-to-rim thickness [0 thin rim -> 1 dense core] for subsurface/silver-lining shaders
//   - B (Z): per-lobe phase offset [0..1]
//   - A (W): soft edge fade [0..1]
type cloudMeshBuilder struct {
	positions [][3]float64
	normals   [][3]float64
	uvs       [][2]float64
	colors    [][4]float64
	indices   []uint32
	clusters  []cloudCluster
}

type cloudPuffParams struct {
	center     [3]float64
	radii      [3]float64
	noiseAmp   float64
	noiseFreq  float64
	flatBase   bool
	flatBaseY  float64
	flatTop    bool
	flatTopY   float64
	crispBase  bool
	phase      float64
	edgeFadeLo float64
}

// addCloudPuff appends one displaced icosphere lobe with optional flat condensation base
// and optional flat anvil top, smooth area-weighted geometric normals, and spherical UVs.
func (b *cloudMeshBuilder) addCloudPuff(
	unitDirs [][3]float64,
	unitIndices []uint32,
	p cloudPuffParams,
	noiseSeed uint64,
	noiseOffset [3]float64,
) {
	baseVert := uint32(len(b.positions))
	nVerts := len(unitDirs)
	pts := make([][3]float64, nVerts)
	uvs := make([][2]float64, nVerts)
	edgeFades := make([]float64, nVerts)

	shoulder := math.Max(p.radii[1]*0.22, 0.08)
	if p.crispBase {
		shoulder = math.Max(p.radii[1]*0.10, 0.04)
	}

	for i, dir := range unitDirs {
		disp := 1.0
		if p.noiseAmp > 0 {
			sample := [3]float64{
				dir[0]*p.noiseFreq + noiseOffset[0],
				dir[1]*p.noiseFreq + noiseOffset[1],
				dir[2]*p.noiseFreq + noiseOffset[2],
			}
			// rockFBM returns values roughly in [-1, 1].
			n := RockFBM(sample, 3, noiseSeed)
			disp = math.Max(0.45, 1.0+n*p.noiseAmp)
		}

		x := p.center[0] + dir[0]*p.radii[0]*disp
		y := p.center[1] + dir[1]*p.radii[1]*disp
		z := p.center[2] + dir[2]*p.radii[2]*disp

		if p.flatBase {
			if y <= p.flatBaseY {
				y = p.flatBaseY
			} else if y < p.flatBaseY+shoulder {
				// Smooth shoulder roll into the flat condensation base.
				t := (y - p.flatBaseY) / shoulder
				s := t * t * (3.0 - 2.0*t)
				y = p.flatBaseY + (y-p.flatBaseY)*s
			}
		}
		if p.flatTop {
			topShoulder := math.Max(p.radii[1]*0.25, 0.12)
			if y >= p.flatTopY {
				y = p.flatTopY
			} else if y > p.flatTopY-topShoulder {
				t := (p.flatTopY - y) / topShoulder
				s := t * t * (3.0 - 2.0*t)
				y = p.flatTopY - (p.flatTopY-y)*s
			}
		}

		pts[i] = [3]float64{x, y, z}

		u := 0.5 + math.Atan2(dir[2], dir[0])/(2.0*math.Pi)
		v := 0.5 + math.Asin(math.Max(-1.0, math.Min(1.0, dir[1])))/math.Pi
		uvs[i] = [2]float64{scenecore1.Clamp01(u), scenecore1.Clamp01(v)}

		// Gentle edge fade softening near the lower skirt/outermost rim of each lobe.
		rimBias := scenecore1.Clamp01(0.5 + 0.5*dir[1])
		edgeFades[i] = p.edgeFadeLo + (1.0-p.edgeFadeLo)*rimBias
	}

	// Area-weighted smooth geometric normals from deformed triangles.
	norms := make([][3]float64, nVerts)
	for t := 0; t+2 < len(unitIndices); t += 3 {
		i0, i1, i2 := unitIndices[t], unitIndices[t+1], unitIndices[t+2]
		e1 := scenecore3.Sub3(pts[i1], pts[i0])
		e2 := scenecore3.Sub3(pts[i2], pts[i0])
		fn := scenecore3.Cross3(e1, e2)
		norms[i0] = scenecore1.Add3(norms[i0], fn)
		norms[i1] = scenecore1.Add3(norms[i1], fn)
		norms[i2] = scenecore1.Add3(norms[i2], fn)
	}

	for i := range nVerts {
		n := scenecore2.UnitVec3(norms[i])
		if scenecore3.Dot3(n, n) < 1e-6 {
			n = scenecore2.UnitVec3(unitDirs[i])
		}
		b.positions = append(b.positions, pts[i])
		b.normals = append(b.normals, n)
		b.uvs = append(b.uvs, uvs[i])
		// R and G are computed after cluster assembly; store phase in B and initial edge fade in A.
		b.colors = append(b.colors, [4]float64{0.5, 0.5, scenecore1.Clamp01(p.phase), scenecore1.Clamp01(edgeFades[i])})
	}
	for _, idx := range unitIndices {
		b.indices = append(b.indices, baseVert+idx)
	}
}

// BuildCloud generates a deterministic procedural stylized or volumetric game sky cloud mesh (cumulus, cirrus, storm-anvil, stylized-puff, floating-ring or cloud-bank) with soft spherical canopy normals, sun-lit height/thickness/phase/fade mask channels in CloudMaskAttribute rather than COLOR_0, UVs, tangents, and mood-themed PBR materials.
func BuildCloud(spec CloudSpec) (*sceneclothedit1.Scene, CloudStats, error) {
	norm, err := resolveCloudSpec(spec)
	if err != nil {
		return nil, CloudStats{}, err
	}

	rng := newCloudRNG(norm.seed)
	var cloudB cloudMeshBuilder
	var glowB cloudMeshBuilder

	switch norm.kind {
	case CloudTypeCumulus:
		buildCumulusCloud(&cloudB, norm, rng)
	case CloudTypeCirrus:
		buildCirrusCloud(&cloudB, norm, rng)
	case CloudTypeStormAnvil:
		buildStormAnvilCloud(&cloudB, &glowB, norm, rng)
	case CloudTypeStylizedPuff:
		buildStylizedPuffCloud(&cloudB, norm, rng)
	case CloudTypeFloatingRing:
		buildFloatingRingCloud(&cloudB, norm, rng)
	case CloudTypeCloudBank:
		buildCloudBank(&cloudB, norm, rng)
	default:
		return nil, CloudStats{}, fmt.Errorf("scene: unsupported cloud type %q", norm.kind)
	}

	if len(cloudB.positions) == 0 || len(cloudB.indices) == 0 {
		return nil, CloudStats{}, errors.New("scene: cloud generator produced empty geometry")
	}

	// If -storm-glow was requested on a non-anvil cloud, still generate an internal lightning core
	// nestled inside the lower cloud center so the flag always has a clear effect.
	if norm.stormGlow && len(glowB.positions) == 0 {
		buildInternalStormGlow(&glowB, norm.width*0.45, norm.height*0.55, [3]float64{0, norm.height * 0.35, 0}, rng)
	}

	// Align pivot so XZ is centered at 0 and Min.Y = 0 (clean bottom-center anchor).
	bounds := alignCloudPivot(&cloudB, &glowB)

	// Blend geometric normals toward outward spherical canopy normals per cluster.
	applyCloudSphericalNormals(&cloudB, norm.normalBlend, norm.kind == CloudTypeCirrus)

	// Bake the cloud mask: R = vertical height gradient, G = core-to-rim thickness,
	// B = per-lobe phase (preserved), A = soft edge fade (preserved/refined).
	bakeCloudVertexColors(&cloudB, bounds, norm.kind == CloudTypeCirrus)

	// Build PBR materials & scene parts.
	var parts []scenemodel.Part
	matNames := map[uint32]string{}
	var matList []string
	nextID := uint32(1)
	totalVerts := 0
	totalTris := 0
	hasTangents := true

	cloudRGBA, err := scenescatter.ParseCurveColor(norm.palette.baseColor)
	if err != nil {
		return nil, CloudStats{}, err
	}
	cloudMesh := cloudB.toRenderMesh()
	if err := sceneuvpack.RegeneratePartTangents(&cloudMesh); err != nil {
		return nil, CloudStats{}, fmt.Errorf("scene: cloud tangents: %w", err)
	}

	alphaMode := render3d.AlphaOpaque
	doubleSided := false
	roughness := float32(cloudRoughnessMat)
	if norm.kind == CloudTypeCirrus {
		alphaMode = render3d.AlphaBlend
		doubleSided = true
		roughness = cloudCirrusRoughness
	}

	cloudMat := scenemodel.Material{
		Name:      "cloud_" + norm.mood,
		BaseColor: cloudRGBA,
		Roughness: roughness,
		Metallic:  0.0,
		Emissive: math3d.Vec3{
			X: norm.palette.emissive[0],
			Y: norm.palette.emissive[1],
			Z: norm.palette.emissive[2],
		},
		AlphaMode:   alphaMode,
		DoubleSided: doubleSided,
	}
	parts = append(parts, cloudPart(cloudMesh, nextID, cloudMat))
	matNames[nextID] = cloudMat.Name
	matList = append(matList, cloudMat.Name)
	nextID++
	totalVerts += len(cloudMesh.Positions)
	totalTris += len(cloudMesh.Indices) / 3
	hasTangents = hasTangents && len(cloudMesh.Tangents) == len(cloudMesh.Positions)

	if norm.stormGlow && len(glowB.positions) > 0 {
		glowRGBA, err := scenescatter.ParseCurveColor(norm.palette.glowColor)
		if err != nil {
			return nil, CloudStats{}, err
		}
		glowMesh := glowB.toRenderMesh()
		if err := sceneuvpack.RegeneratePartTangents(&glowMesh); err != nil {
			return nil, CloudStats{}, fmt.Errorf("scene: storm glow tangents: %w", err)
		}
		glowMat := scenemodel.Material{
			Name:      "storm_glow",
			BaseColor: glowRGBA,
			Roughness: cloudGlowRoughnessMat,
			Metallic:  0.0,
			Emissive: math3d.Vec3{
				X: norm.palette.glowEmiss[0],
				Y: norm.palette.glowEmiss[1],
				Z: norm.palette.glowEmiss[2],
			},
			AlphaMode:   render3d.AlphaBlend,
			DoubleSided: true,
		}
		parts = append(parts, cloudPart(glowMesh, nextID, glowMat))
		matNames[nextID] = glowMat.Name
		matList = append(matList, glowMat.Name)
		nextID++
		totalVerts += len(glowMesh.Positions)
		totalTris += len(glowMesh.Indices) / 3
		hasTangents = hasTangents && len(glowMesh.Tangents) == len(glowMesh.Positions)
	}

	nodeName := "cloud_" + strings.ReplaceAll(norm.kind, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, CloudStats{}, err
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
	stats := CloudStats{
		Type:            norm.kind,
		Mood:            norm.mood,
		Seed:            norm.seed,
		Width:           scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Height:          scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
		PuffCount:       norm.puffCount,
		Detail:          norm.detail,
		NormalBlend:     norm.normalBlend,
		StormGlow:       norm.stormGlow,
		FlatBottom:      norm.flatBottom,
		TopColor:        norm.palette.topColor,
		BottomColor:     norm.palette.bottomColor,
		Materials:       matList,
		Vertices:        totalVerts,
		Triangles:       totalTris,
		Bounds:          bounds,
		HasUVs:          true,
		HasNormals:      true,
		HasTangents:     hasTangents,
		HasVertexColors: slices.ContainsFunc(parts, func(p scenemodel.Part) bool { return len(p.VertexColors) > 0 }),
		MaskAttribute:   CloudMaskAttribute,
	}
	return sc, stats, nil
}

// cloudPart builds the part for mesh, whose linear colours hold the cloud mask, moving the mask into CloudMaskAttribute: glTF multiplies COLOR_0 into the base colour, so the mask would tint the cloud. An alpha-blended part keeps COLOR_0 as white with the mask's edge fade in alpha, so its edges stay soft in any viewer.
func cloudPart(mesh render3d.Mesh, id uint32, mat scenemodel.Material) scenemodel.Part {
	var fade []math3d.Vec4
	if mat.AlphaMode == render3d.AlphaBlend {
		fade = make([]math3d.Vec4, len(mesh.LinearColors))
		for i, c := range mesh.LinearColors {
			fade[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: c.W}
		}
	}
	m := scenescatter.MaskMesh(mesh, CloudMaskAttribute)
	if fade != nil {
		m.LinearColors = fade
	}
	return scenemodel.Part{Mesh: m, MeshID: id, MaterialID: id, Material: mat, VertexColors: fade}
}

func (b *cloudMeshBuilder) toRenderMesh() render3d.Mesh {
	n := len(b.positions)
	pos := make([]math3d.Vec3, n)
	nrm := make([]math3d.Vec3, n)
	uv := make([]math3d.Vec2, n)
	col := make([]math3d.Vec4, n)
	for i := range n {
		pos[i] = math3d.Vec3{X: float32(b.positions[i][0]), Y: float32(b.positions[i][1]), Z: float32(b.positions[i][2])}
		nrm[i] = math3d.Vec3{X: float32(b.normals[i][0]), Y: float32(b.normals[i][1]), Z: float32(b.normals[i][2])}
		uv[i] = math3d.Vec2{X: float32(b.uvs[i][0]), Y: float32(b.uvs[i][1])}
		col[i] = math3d.Vec4{X: float32(b.colors[i][0]), Y: float32(b.colors[i][1]), Z: float32(b.colors[i][2]), W: float32(b.colors[i][3])}
	}
	idx := make([]uint32, len(b.indices))
	copy(idx, b.indices)
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions:    pos,
		Normals:      nrm,
		UVs:          uv,
		LinearColors: col,
		Indices:      idx,
	})
}

// -----------------------------------------------------------------------------
// Cloud Type Builders
// -----------------------------------------------------------------------------

// buildCumulusCluster appends one flat-bottomed billowing cumulus cluster into b.
func buildCumulusCluster(
	b *cloudMeshBuilder,
	unitDirs [][3]float64,
	unitIndices []uint32,
	origin [3]float64,
	width, height, depth float64,
	puffCount int,
	noiseAmp float64,
	crispBase bool,
	rng *cloudRNG,
) {
	startVert := len(b.positions)
	baseY := origin[1]
	rxHalf := width * 0.5
	rzHalf := depth * 0.5

	// Distribute puffs across a broad flat-bottomed base tier (~60%) and a billowing upper crown (~40%).
	baseCount := max(1, (puffCount*60+50)/100)
	crownCount := puffCount - baseCount

	for i := range puffCount {
		var cx, cy, cz, rx, ry, rz float64
		if i == 0 {
			// Central hero core lobe anchoring the cloud volume.
			cx = origin[0] + rng.Signed(rxHalf*0.08)
			cz = origin[2] + rng.Signed(rzHalf*0.08)
			rx = width * rng.RangeFloat(0.24, 0.30)
			ry = height * rng.RangeFloat(0.46, 0.56)
			rz = depth * rng.RangeFloat(0.32, 0.40)
			cy = baseY + ry*0.62
		} else if i < baseCount {
			// Perimeter/base skirt lobes forming the flat condensation floor.
			frac := float64(i-1) / float64(max(baseCount-1, 1))
			ang := frac*2.0*math.Pi + rng.Signed(0.35)
			dist := rng.RangeFloat(0.42, 0.78)
			cx = origin[0] + math.Cos(ang)*rxHalf*dist
			cz = origin[2] + math.Sin(ang)*rzHalf*dist
			// Taper radius near outer ends for natural cumulus silhouette.
			endTaper := 1.0 - 0.35*math.Abs(math.Cos(ang))*dist
			rx = width * rng.RangeFloat(0.16, 0.24) * endTaper
			ry = height * rng.RangeFloat(0.24, 0.38) * endTaper
			rz = depth * rng.RangeFloat(0.22, 0.32) * endTaper
			cy = baseY + ry*rng.RangeFloat(0.36, 0.55)
		} else {
			// Upper billowing turret lobes clustered toward the center-top.
			ci := i - baseCount
			frac := float64(ci) / float64(max(crownCount, 1))
			ang := frac*2.0*math.Pi + rng.Signed(0.55)
			dist := rng.RangeFloat(0.06, 0.44)
			cx = origin[0] + math.Cos(ang)*rxHalf*dist
			cz = origin[2] + math.Sin(ang)*rzHalf*dist
			rx = width * rng.RangeFloat(0.15, 0.24)
			ry = height * rng.RangeFloat(0.30, 0.44)
			rz = depth * rng.RangeFloat(0.20, 0.32)
			// Place top lobe high enough to reach full target height.
			if ci == 0 {
				cy = baseY + height - ry*0.92
			} else {
				cy = baseY + height*rng.RangeFloat(0.42, 0.68)
			}
		}

		noiseSeed := rng.NextUint64()
		noiseOff := [3]float64{rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20)}
		b.addCloudPuff(unitDirs, unitIndices, cloudPuffParams{
			center:     [3]float64{cx, cy, cz},
			radii:      [3]float64{rx, ry, rz},
			noiseAmp:   noiseAmp,
			noiseFreq:  2.1,
			flatBase:   true,
			flatBaseY:  baseY,
			crispBase:  crispBase,
			phase:      rng.Float64(),
			edgeFadeLo: 0.72,
		}, noiseSeed, noiseOff)
	}

	b.clusters = append(b.clusters, cloudCluster{
		startVert: startVert,
		endVert:   len(b.positions),
		centroid:  [3]float64{origin[0], baseY + height*0.36, origin[2]},
		radii:     [3]float64{rxHalf, height * 0.55, rzHalf},
	})
}

func buildCumulusCloud(b *cloudMeshBuilder, norm resolvedCloudSpec, rng *cloudRNG) {
	unitDirs, unitIndices := BuildGeodesicIcosphere(norm.detail)
	depth := norm.width * 0.62
	buildCumulusCluster(b, unitDirs, unitIndices, [3]float64{0, 0, 0}, norm.width, norm.height, depth, norm.puffCount, 0.16, false, rng)
}

// buildStylizedPuffCloud builds a Ghibli / Zelda Wind Waker-style sculptural cloud:
// clean plump billowing spheres with minimal surface noise and a crisp flat underside.
func buildStylizedPuffCloud(b *cloudMeshBuilder, norm resolvedCloudSpec, rng *cloudRNG) {
	unitDirs, unitIndices := BuildGeodesicIcosphere(norm.detail)
	startVert := len(b.positions)
	depth := norm.width * 0.56
	rxHalf := norm.width * 0.5
	rzHalf := depth * 0.5

	// Asymmetric painterly silhouette: large hero crown lobe, medium shoulders, crisp flat base.
	for i := range norm.puffCount {
		var cx, cy, cz, rx, ry, rz float64
		switch {
		case i == 0:
			// Main sculptural dome slightly off-center for Ghibli charm.
			cx = rng.Signed(rxHalf * 0.10)
			cz = rng.Signed(rzHalf * 0.08)
			rx = norm.width * 0.28
			ry = norm.height * 0.54
			rz = depth * 0.36
			cy = norm.height - ry*0.95
		case i == 1:
			// Secondary plump shoulder lobe on the opposite side.
			cx = -rxHalf * rng.RangeFloat(0.32, 0.44)
			cz = rng.Signed(rzHalf * 0.14)
			rx = norm.width * 0.24
			ry = norm.height * 0.42
			rz = depth * 0.32
			cy = ry * 0.72
		case i == 2:
			// Right shoulder lobe.
			cx = rxHalf * rng.RangeFloat(0.34, 0.46)
			cz = rng.Signed(rzHalf * 0.14)
			rx = norm.width * 0.22
			ry = norm.height * 0.38
			rz = depth * 0.30
			cy = ry * 0.68
		default:
			// Surrounding clean base/accent puffs.
			frac := float64(i-3) / float64(max(norm.puffCount-3, 1))
			ang := frac*2.0*math.Pi + rng.Signed(0.28)
			dist := rng.RangeFloat(0.48, 0.76)
			cx = math.Cos(ang) * rxHalf * dist
			cz = math.Sin(ang) * rzHalf * dist
			rx = norm.width * rng.RangeFloat(0.14, 0.21)
			ry = norm.height * rng.RangeFloat(0.24, 0.36)
			rz = depth * rng.RangeFloat(0.20, 0.28)
			cy = ry * rng.RangeFloat(0.40, 0.62)
		}

		noiseSeed := rng.NextUint64()
		noiseOff := [3]float64{rng.RangeFloat(-10, 10), rng.RangeFloat(-10, 10), rng.RangeFloat(-10, 10)}
		b.addCloudPuff(unitDirs, unitIndices, cloudPuffParams{
			center:     [3]float64{cx, cy, cz},
			radii:      [3]float64{rx, ry, rz},
			noiseAmp:   0.045, // Very clean sculptural surface
			noiseFreq:  1.6,
			flatBase:   true,
			flatBaseY:  0,
			crispBase:  true,
			phase:      rng.Float64(),
			edgeFadeLo: 0.85,
		}, noiseSeed, noiseOff)
	}

	b.clusters = append(b.clusters, cloudCluster{
		startVert: startVert,
		endVert:   len(b.positions),
		centroid:  [3]float64{0, norm.height * 0.34, 0},
		radii:     [3]float64{rxHalf, norm.height * 0.55, rzHalf},
	})
}

// buildCirrusCloud builds high-altitude wispy stretched feathered cloud ribbons with a soft tapered edge fade (mask A = 0 at ribbon ends and lateral edges), which cloudPart also keeps as the COLOR_0 alpha.
func buildCirrusCloud(b *cloudMeshBuilder, norm resolvedCloudSpec, rng *cloudRNG) {
	startVert := len(b.positions)
	segsU := 10 + norm.detail*6 // lengthwise resolution
	segsV := 4 + norm.detail*2  // cross-ribbon resolution for smooth lateral alpha falloff
	depth := norm.width * 0.45

	for r := range norm.puffCount {
		phase := rng.Float64()
		// Stagger ribbons in Z and Y with wind-swept curves along X.
		zOff := (float64(r)/float64(max(norm.puffCount-1, 1)) - 0.5) * depth
		if norm.puffCount == 1 {
			zOff = 0
		}
		zOff += rng.Signed(depth * 0.12)
		yOff := norm.height * rng.RangeFloat(0.15, 0.85)
		ribLen := norm.width * rng.RangeFloat(0.68, 1.0)
		ribHalfW := norm.width * rng.RangeFloat(0.035, 0.085)
		xShift := rng.Signed(norm.width * 0.14)
		curveAmpZ := depth * rng.RangeFloat(0.08, 0.22) * (1.0 - 2.0*float64(r%2))
		archAmpY := norm.height * rng.RangeFloat(0.12, 0.30)
		curlFreq := rng.RangeFloat(1.0, 1.8)
		tilt := rng.Signed(0.28) // gentle roll around X axis

		baseIdx := uint32(len(b.positions))
		cols := segsV + 1

		for iu := 0; iu <= segsU; iu++ {
			u := float64(iu) / float64(segsU)
			// Taper width to crisp wisps at both ends using sin(pi*u)^0.75.
			endEnv := math.Pow(math.Sin(math.Pi*u), 0.75)
			x := xShift + (u-0.5)*ribLen
			centerZ := zOff + math.Sin(u*math.Pi*curlFreq+phase*6.28)*curveAmpZ
			centerY := yOff + math.Sin(u*math.Pi)*archAmpY + math.Sin(u*math.Pi*2.0+phase*3.14)*archAmpY*0.18

			// Tangent along ribbon for normal calculation.
			halfW := ribHalfW * (0.15 + 0.85*endEnv)
			// Soft feathered longitudinal alpha falloff at tips.
			endAlpha := math.Pow(math.Sin(math.Pi*u), 0.65)

			for iv := 0; iv <= segsV; iv++ {
				v := float64(iv) / float64(segsV)
				lat := (v - 0.5) * 2.0 // [-1, 1]
				// Feathered lateral alpha falloff: 1 at spine, 0 at edges.
				latAlpha := math.Max(0.0, 1.0-lat*lat)
				alpha := scenecore1.Clamp01(endAlpha * latAlpha)

				// Slight cross-sectional dome so the ribbon catches light softly from above and below.
				domeY := math.Cos(lat*math.Pi*0.5) * norm.height * 0.09 * endEnv
				localY := domeY + lat*halfW*math.Sin(tilt)
				localZ := lat * halfW * math.Cos(tilt)

				px := x
				py := centerY + localY
				pz := centerZ + localZ

				// Upward-biased feathered normal tilted outward toward ribbon edges.
				n := scenecore2.UnitVec3([3]float64{0, 0.85, lat * 0.52})

				b.positions = append(b.positions, [3]float64{px, py, pz})
				b.normals = append(b.normals, n)
				b.uvs = append(b.uvs, [2]float64{u, v})
				// Store spine thickness in G (latAlpha*endEnv), phase in B, feathered alpha in A.
				b.colors = append(b.colors, [4]float64{0.5, scenecore1.Clamp01(latAlpha * endEnv), phase, alpha})
			}
		}

		for iu := 0; iu < segsU; iu++ {
			for iv := 0; iv < segsV; iv++ {
				a := baseIdx + uint32(iu*cols+iv)
				b0 := baseIdx + uint32((iu+1)*cols+iv)
				c := baseIdx + uint32((iu+1)*cols+iv+1)
				d := baseIdx + uint32(iu*cols+iv+1)
				b.indices = append(b.indices, a, b0, c, a, c, d)
			}
		}
	}

	b.clusters = append(b.clusters, cloudCluster{
		startVert: startVert,
		endVert:   len(b.positions),
		centroid:  [3]float64{0, norm.height * 0.35, 0},
		radii:     [3]float64{norm.width * 0.5, norm.height * 0.5, depth * 0.5},
	})
}

// buildStormAnvilCloud builds a towering cumulonimbus thunderhead with a heavy flat base,
// convective column, wide flat-topped spreading anvil canopy, and optional internal lightning glow.
func buildStormAnvilCloud(b *cloudMeshBuilder, glowB *cloudMeshBuilder, norm resolvedCloudSpec, rng *cloudRNG) {
	unitDirs, unitIndices := BuildGeodesicIcosphere(norm.detail)
	startVert := len(b.positions)

	baseWidth := norm.width * 0.68
	baseDepth := norm.width * 0.54
	anvilWidth := norm.width
	anvilDepth := norm.width * 0.72
	topY := norm.height

	// Partition puffs across 3 vertical zones:
	// ~35% heavy dark base, ~30% rising convective tower, ~35% spreading flat anvil cap.
	nBase := max(1, (norm.puffCount*35+50)/100)
	nTower := max(1, (norm.puffCount*30+50)/100)
	nAnvil := norm.puffCount - nBase - nTower
	if nAnvil < 1 && norm.puffCount >= 3 {
		nAnvil = 1
		if nBase > 1 {
			nBase--
		} else {
			nTower--
		}
	}

	// 1. Heavy flat-bottomed dark storm base (y = 0..0.28H).
	for i := range nBase {
		ang := float64(i)/float64(max(nBase, 1))*2.0*math.Pi + rng.Signed(0.35)
		dist := rng.RangeFloat(0.20, 0.75)
		if i == 0 {
			dist = 0.0
		}
		cx := math.Cos(ang) * baseWidth * 0.5 * dist
		cz := math.Sin(ang) * baseDepth * 0.5 * dist
		rx := baseWidth * rng.RangeFloat(0.24, 0.34)
		ry := norm.height * rng.RangeFloat(0.14, 0.22)
		rz := baseDepth * rng.RangeFloat(0.26, 0.36)
		cy := ry * rng.RangeFloat(0.42, 0.65)

		b.addCloudPuff(unitDirs, unitIndices, cloudPuffParams{
			center:     [3]float64{cx, cy, cz},
			radii:      [3]float64{rx, ry, rz},
			noiseAmp:   0.20,
			noiseFreq:  2.3,
			flatBase:   true,
			flatBaseY:  0,
			phase:      rng.Float64(),
			edgeFadeLo: 0.78,
		}, rng.NextUint64(), [3]float64{rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20)})
	}

	// 2. Towering convective updraft column (y = 0.24H..0.72H).
	for i := range nTower {
		t := float64(i) / float64(max(nTower-1, 1))
		ang := float64(i)*2.39996 + rng.Signed(0.3)
		colRadius := baseWidth * 0.24 * (1.0 - 0.25*t)
		cx := math.Cos(ang)*colRadius + t*norm.width*0.06 // slight downwind shear
		cz := math.Sin(ang) * colRadius * 0.85
		cy := norm.height * (0.26 + t*0.44)
		rx := baseWidth * rng.RangeFloat(0.22, 0.30)
		ry := norm.height * rng.RangeFloat(0.15, 0.22)
		rz := baseDepth * rng.RangeFloat(0.24, 0.32)

		b.addCloudPuff(unitDirs, unitIndices, cloudPuffParams{
			center:     [3]float64{cx, cy, cz},
			radii:      [3]float64{rx, ry, rz},
			noiseAmp:   0.22,
			noiseFreq:  2.5,
			flatBase:   true,
			flatBaseY:  0,
			phase:      rng.Float64(),
			edgeFadeLo: 0.75,
		}, rng.NextUint64(), [3]float64{rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20)})
	}

	// 3. Spreading flat-topped stratosphere anvil canopy (y = 0.68H..1.0H),
	// biased downwind (+X) for authentic cumulonimbus incus silhouette.
	for i := range nAnvil {
		ang := float64(i)/float64(max(nAnvil, 1))*2.0*math.Pi + rng.Signed(0.28)
		dist := rng.RangeFloat(0.25, 0.76)
		if i == 0 {
			dist = 0.08
		}
		cx := math.Cos(ang)*anvilWidth*0.5*dist + norm.width*0.10
		cz := math.Sin(ang) * anvilDepth * 0.5 * dist
		rx := anvilWidth * rng.RangeFloat(0.20, 0.32)
		ry := norm.height * rng.RangeFloat(0.14, 0.20)
		rz := anvilDepth * rng.RangeFloat(0.22, 0.32)
		cy := topY - ry*rng.RangeFloat(0.55, 0.95)

		b.addCloudPuff(unitDirs, unitIndices, cloudPuffParams{
			center:     [3]float64{cx, cy, cz},
			radii:      [3]float64{rx, ry, rz},
			noiseAmp:   0.18,
			noiseFreq:  2.2,
			flatBase:   false,
			flatTop:    true,
			flatTopY:   topY,
			phase:      rng.Float64(),
			edgeFadeLo: 0.68,
		}, rng.NextUint64(), [3]float64{rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20)})
	}

	b.clusters = append(b.clusters, cloudCluster{
		startVert: startVert,
		endVert:   len(b.positions),
		centroid:  [3]float64{norm.width * 0.05, norm.height * 0.45, 0},
		radii:     [3]float64{anvilWidth * 0.5, norm.height * 0.55, anvilDepth * 0.5},
	})

	if norm.stormGlow {
		buildInternalStormGlow(glowB, baseWidth*0.55, norm.height*0.48, [3]float64{0, norm.height * 0.28, 0}, rng)
	}
}

// buildInternalStormGlow builds branching emissive lightning veins/filaments inside a storm cloud belly.
func buildInternalStormGlow(b *cloudMeshBuilder, spanX, spanY float64, center [3]float64, rng *cloudRNG) {
	boltCount := 4
	for k := range boltCount {
		ang := float64(k)/float64(boltCount)*2.0*math.Pi + rng.Signed(0.35)
		dirX := math.Cos(ang)
		dirZ := math.Sin(ang)
		segs := 6
		pts := make([][3]float64, segs+1)
		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			r := t * spanX * 0.55
			jitterX := rng.Signed(spanX * 0.08)
			jitterY := rng.Signed(spanY * 0.14)
			jitterZ := rng.Signed(spanX * 0.08)
			pts[s] = [3]float64{
				center[0] + dirX*r + jitterX,
				center[1] + (0.5-t)*spanY*0.45 + jitterY,
				center[2] + dirZ*r + jitterZ,
			}
		}
		width := math.Max(spanX*0.032, 0.08)
		phase := rng.Float64()
		addGlowRibbon(b, pts, width, phase)
	}
}

func addGlowRibbon(b *cloudMeshBuilder, pts [][3]float64, halfWidth, phase float64) {
	if len(pts) < 2 {
		return
	}
	// Emit two crossed ribbons per lightning vein so it reads brightly from all angles.
	for _, perpBase := range [][3]float64{{0, 1, 0}, {0, 0, 1}} {
		baseIdx := uint32(len(b.positions))
		for i, p := range pts {
			t := float64(i) / float64(len(pts)-1)
			var tangent [3]float64
			if i == 0 {
				tangent = scenecore3.Sub3(pts[1], pts[0])
			} else if i == len(pts)-1 {
				tangent = scenecore3.Sub3(pts[i], pts[i-1])
			} else {
				tangent = scenecore3.Sub3(pts[i+1], pts[i-1])
			}
			tangent = scenecore2.UnitVec3(tangent)
			side := scenecore2.UnitVec3(scenecore3.Cross3(tangent, perpBase))
			if scenecore3.Dot3(side, side) < 1e-6 {
				side = [3]float64{1, 0, 0}
			}
			nrm := scenecore2.UnitVec3(scenecore3.Cross3(side, tangent))
			if scenecore3.Dot3(nrm, nrm) < 1e-6 {
				nrm = [3]float64{0, 1, 0}
			}
			taper := math.Sin(math.Pi*t)*0.7 + 0.3
			w := halfWidth * taper
			pL := scenecore3.Sub3(p, scenesculpt.Scale3(side, w))
			pR := scenecore1.Add3(p, scenesculpt.Scale3(side, w))
			b.positions = append(b.positions, pL, pR)
			b.normals = append(b.normals, nrm, nrm)
			b.uvs = append(b.uvs, [2]float64{0, t}, [2]float64{1, t})
			alpha := scenecore1.Clamp01(math.Sin(math.Pi*t)*0.85 + 0.15)
			b.colors = append(b.colors,
				[4]float64{1.0, 1.0, phase, alpha},
				[4]float64{1.0, 1.0, phase, alpha},
			)
		}
		for i := 0; i < len(pts)-1; i++ {
			a := baseIdx + uint32(i*2)
			b0 := a + 1
			c := a + 2
			d := a + 3
			b.indices = append(b.indices, a, b0, d, a, d, c)
		}
	}
}

// buildFloatingRingCloud builds a circular halo/ring of drifting clouds around an open center
// (for mountain peaks, floating islands, or boss skyboxes).
func buildFloatingRingCloud(b *cloudMeshBuilder, norm resolvedCloudSpec, rng *cloudRNG) {
	unitDirs, unitIndices := BuildGeodesicIcosphere(norm.detail)

	// Group puffs into 6..9 distinct cloud clumps distributed around the ring.
	clusterCount := max(3, min(8, (norm.puffCount+1)/2))
	if norm.puffCount < 3 {
		clusterCount = norm.puffCount
	}
	ringRadius := norm.width * 0.40
	puffsAssigned := 0

	for c := range clusterCount {
		remainingClusters := clusterCount - c
		remainingPuffs := norm.puffCount - puffsAssigned
		nPuffs := max(1, (remainingPuffs+remainingClusters-1)/remainingClusters)
		puffsAssigned += nPuffs

		baseAng := float64(c)/float64(clusterCount)*2.0*math.Pi + rng.Signed(0.18)
		rJitter := ringRadius * rng.RangeFloat(0.90, 1.10)
		cx := math.Cos(baseAng) * rJitter
		cz := math.Sin(baseAng) * rJitter
		cy := norm.height * rng.RangeFloat(0.0, 0.24)

		clumpSpan := (2.0 * math.Pi * ringRadius / float64(clusterCount)) * rng.RangeFloat(0.68, 0.92)
		clumpDepth := norm.width * rng.RangeFloat(0.14, 0.20)
		clumpH := norm.height * rng.RangeFloat(0.65, 1.0)

		// Tangential and radial axes along the ring so each clump stretches around the halo.
		tangX, tangZ := -math.Sin(baseAng), math.Cos(baseAng)
		radX, radZ := math.Cos(baseAng), math.Sin(baseAng)

		startVert := len(b.positions)
		for p := range nPuffs {
			var along, across, py, rx, ry, rz float64
			if nPuffs == 1 {
				along = 0
				across = 0
				rx = clumpSpan * 0.42
				ry = clumpH * 0.48
				rz = clumpDepth * 0.45
				py = cy + ry*0.60
			} else {
				frac := float64(p)/float64(nPuffs-1) - 0.5
				along = frac*clumpSpan*0.72 + rng.Signed(clumpSpan*0.08)
				across = rng.Signed(clumpDepth * 0.24)
				endScale := 1.0 - 0.35*math.Abs(frac*2.0)
				rx = clumpSpan * rng.RangeFloat(0.24, 0.36) * endScale
				ry = clumpH * rng.RangeFloat(0.32, 0.50) * endScale
				rz = clumpDepth * rng.RangeFloat(0.32, 0.48) * endScale
				py = cy + ry*rng.RangeFloat(0.45, 0.78)
			}
			px := cx + tangX*along + radX*across
			pz := cz + tangZ*along + radZ*across
			// Orient puff slightly wider along tangent by averaging horizontal radii cleanly.
			hRad := (rx + rz) * 0.5

			b.addCloudPuff(unitDirs, unitIndices, cloudPuffParams{
				center:     [3]float64{px, py, pz},
				radii:      [3]float64{hRad, ry, hRad},
				noiseAmp:   0.15,
				noiseFreq:  2.0,
				flatBase:   true,
				flatBaseY:  cy,
				phase:      rng.Float64(),
				edgeFadeLo: 0.72,
			}, rng.NextUint64(), [3]float64{rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20)})
		}

		b.clusters = append(b.clusters, cloudCluster{
			startVert: startVert,
			endVert:   len(b.positions),
			centroid:  [3]float64{cx, cy + clumpH*0.36, cz},
			radii:     [3]float64{clumpSpan * 0.5, clumpH * 0.5, clumpSpan * 0.5},
		})
	}
}

// buildCloudBank builds a wide multi-cloud horizon layer of staggered cumulus clusters.
func buildCloudBank(b *cloudMeshBuilder, norm resolvedCloudSpec, rng *cloudRNG) {
	unitDirs, unitIndices := BuildGeodesicIcosphere(norm.detail)

	clusterCount := 4
	if norm.puffCount < 4 {
		clusterCount = norm.puffCount
	} else if norm.puffCount >= 24 {
		clusterCount = 5
	}

	bankDepth := norm.width * 0.42
	puffsAssigned := 0

	for c := range clusterCount {
		remainingClusters := clusterCount - c
		remainingPuffs := norm.puffCount - puffsAssigned
		nPuffs := max(1, (remainingPuffs+remainingClusters-1)/remainingClusters)
		puffsAssigned += nPuffs

		frac := 0.0
		if clusterCount > 1 {
			frac = float64(c)/float64(clusterCount-1) - 0.5
		}
		cx := frac*norm.width*0.76 + rng.Signed(norm.width*0.04)
		// Stagger clusters front-to-back along Z for panoramic depth.
		staggerSign := 1.0
		if c%2 == 1 {
			staggerSign = -1.0
		}
		cz := staggerSign*bankDepth*rng.RangeFloat(0.14, 0.30) + rng.Signed(bankDepth*0.06)
		// Central clusters stand taller than outer horizon flanks.
		centerWeight := 1.0 - 0.35*math.Abs(frac*2.0)
		cw := (norm.width / float64(clusterCount)) * rng.RangeFloat(1.15, 1.45)
		ch := norm.height * centerWeight * rng.RangeFloat(0.75, 1.0)
		cd := bankDepth * rng.RangeFloat(0.45, 0.65)
		baseY := rng.RangeFloat(0.0, norm.height*0.08)

		buildCumulusCluster(b, unitDirs, unitIndices, [3]float64{cx, baseY, cz}, cw, ch, cd, nPuffs, 0.17, false, rng)
	}
}

// -----------------------------------------------------------------------------
// Pivot Alignment, Soft Spherical Normals & Cloud Mask Baking
// -----------------------------------------------------------------------------

// alignCloudPivot centers XZ around 0 and shifts Y so the minimum Y rests at 0.
func alignCloudPivot(cloudB, glowB *cloudMeshBuilder) scenecore4.Box {
	minV := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxV := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	accum := func(b *cloudMeshBuilder) {
		for _, p := range b.positions {
			for a := range 3 {
				if p[a] < minV[a] {
					minV[a] = p[a]
				}
				if p[a] > maxV[a] {
					maxV[a] = p[a]
				}
			}
		}
	}
	accum(cloudB)
	accum(glowB)

	shift := [3]float64{
		-(minV[0] + maxV[0]) * 0.5,
		-minV[1],
		-(minV[2] + maxV[2]) * 0.5,
	}

	applyShift := func(b *cloudMeshBuilder) {
		for i := range b.positions {
			b.positions[i][0] += shift[0]
			b.positions[i][1] += shift[1]
			b.positions[i][2] += shift[2]
		}
		for i := range b.clusters {
			b.clusters[i].centroid[0] += shift[0]
			b.clusters[i].centroid[1] += shift[1]
			b.clusters[i].centroid[2] += shift[2]
		}
	}
	applyShift(cloudB)
	applyShift(glowB)

	return scenecore4.Box{
		Min: [3]float64{scenescatter.Round6(minV[0] + shift[0]), scenescatter.Round6(minV[1] + shift[1]), scenescatter.Round6(minV[2] + shift[2])},
		Max: [3]float64{scenescatter.Round6(maxV[0] + shift[0]), scenescatter.Round6(maxV[1] + shift[1]), scenescatter.Round6(maxV[2] + shift[2])},
	}
}

// applyCloudSphericalNormals blends each vertex's geometric normal toward the outward radial
// direction from its cluster centroid so overlapping puffs shade as one soft continuous volume.
func applyCloudSphericalNormals(b *cloudMeshBuilder, blend float64, isCirrus bool) {
	if blend <= 0 || len(b.positions) == 0 {
		return
	}
	for _, cl := range b.clusters {
		for i := cl.startVert; i < cl.endVert && i < len(b.positions); i++ {
			var radN [3]float64
			if isCirrus {
				// For flat high-altitude ribbons, blend toward soft upward-domed sky canopy normal.
				rel := scenecore3.Sub3(b.positions[i], cl.centroid)
				radN = scenecore2.UnitVec3([3]float64{
					rel[0] / math.Max(cl.radii[0], 1e-4) * 0.25,
					1.0,
					rel[2] / math.Max(cl.radii[2], 1e-4) * 0.25,
				})
			} else {
				// Scale by inverse ellipsoid radii so elongated clouds still produce smooth outward normals.
				rel := scenecore3.Sub3(b.positions[i], cl.centroid)
				radN = scenecore2.UnitVec3([3]float64{
					rel[0] / math.Max(cl.radii[0], 1e-4),
					rel[1] / math.Max(cl.radii[1], 1e-4),
					rel[2] / math.Max(cl.radii[2], 1e-4),
				})
			}
			if scenecore3.Dot3(radN, radN) < 1e-6 {
				radN = [3]float64{0, 1, 0}
			}
			gn := b.normals[i]
			blended := [3]float64{
				gn[0]*(1.0-blend) + radN[0]*blend,
				gn[1]*(1.0-blend) + radN[1]*blend,
				gn[2]*(1.0-blend) + radN[2]*blend,
			}
			n := scenecore2.UnitVec3(blended)
			if scenecore3.Dot3(n, n) < 1e-6 {
				n = radN
			}
			b.normals[i] = n
		}
	}
}

// bakeCloudVertexColors writes the cloud mask into the builder's colours:
//   - R: vertical sun-lit height gradient (0 at dark underside -> 1 at sun-kissed top)
//   - G: core-to-rim thickness (1 at dense core -> 0 at thin rim/edges)
//   - B: per-lobe phase offset (preserved)
//   - A: soft edge fade (preserved)
func bakeCloudVertexColors(b *cloudMeshBuilder, bounds scenecore4.Box, isCirrus bool) {
	spanY := math.Max(bounds.Max[1]-bounds.Min[1], 1e-6)

	for _, cl := range b.clusters {
		rx := math.Max(cl.radii[0], 1e-4)
		ry := math.Max(cl.radii[1], 1e-4)
		rz := math.Max(cl.radii[2], 1e-4)
		for i := cl.startVert; i < cl.endVert && i < len(b.positions); i++ {
			p := b.positions[i]
			hNorm := scenecore1.Clamp01((p[1] - bounds.Min[1]) / spanY)
			// Slight curve keeps underside shadowed while illuminating upper billows cleanly.
			heightGrad := math.Pow(hNorm, 0.88)

			if isCirrus {
				// Cirrus preserves spine-to-edge thickness in G and feathered alpha in A.
				b.colors[i][0] = scenecore1.Clamp01(heightGrad)
				continue
			}

			// Core-to-rim thickness from normalized ellipsoidal distance to cluster centroid.
			dx := (p[0] - cl.centroid[0]) / rx
			dy := (p[1] - cl.centroid[1]) / ry
			dz := (p[2] - cl.centroid[2]) / rz
			dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
			thickness := scenecore1.Clamp01(1.0 - dist*0.72)

			b.colors[i][0] = scenecore1.Clamp01(heightGrad)
			b.colors[i][1] = thickness
		}
	}
}
