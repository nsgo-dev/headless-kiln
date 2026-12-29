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
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported game groundcover and foliage clump presets for BuildGrass.
const (
	GrassPresetTuft   = "tuft"
	GrassPresetWheat  = "wheat"
	GrassPresetFern   = "fern"
	GrassPresetFlower = "flower"
	GrassPresetMoss   = "moss"
)

// Grass generator limits and defaults.
const (
	DefaultGrassSeed  = 1
	MinGrassBlades    = 3
	MaxGrassBlades    = 256
	grassFoliageRough = 0.64
	grassFlowerRough  = 0.52
	GoldenAngleRad    = 2.39996322972865332
)

// GrassKitPresets returns the 5 groundcover presets exported by -style kit in stable order.
func GrassKitPresets() []string {
	return []string{
		GrassPresetTuft,
		GrassPresetWheat,
		GrassPresetFern,
		GrassPresetFlower,
		GrassPresetMoss,
	}
}

// GrassSpec configures procedural game groundcover clump generation.
type GrassSpec struct {
	Preset      string   `json:"preset,omitempty"`
	Seed        int64    `json:"seed"`
	Blades      int      `json:"blades,omitempty"`
	Height      float64  `json:"height,omitempty"`
	Width       float64  `json:"width,omitempty"`
	Radius      float64  `json:"radius,omitempty"`
	Droop       *float64 `json:"droop,omitempty"`
	Color       string   `json:"color,omitempty"`
	FlowerColor string   `json:"flowerColor,omitempty"`
	// WindColors writes the wind-bend weights to COLOR_0, which glTF viewers multiply into the base colour.
	WindColors bool `json:"windColors,omitempty"`
}

// GrassStats summarizes the generated procedural groundcover clump mesh.
type GrassStats struct {
	Preset        string         `json:"preset"`
	Seed          int64          `json:"seed"`
	Blades        int            `json:"blades"`
	Flowers       int            `json:"flowers,omitempty"`
	Vertices      int            `json:"vertices"`
	Triangles     int            `json:"triangles"`
	Materials     []string       `json:"materials"`
	Bounds        scenecore4.Box `json:"bounds"`
	HasTangents   bool           `json:"hasTangents"`
	HasWindColors bool           `json:"hasWindColors"`
}

type grassPresetConfig struct {
	blades      int
	height      float64
	width       float64
	radius      float64
	droop       float64
	color       string
	flowerColor string
}

func grassPresetDefaults(preset string) (grassPresetConfig, bool) {
	switch preset {
	case GrassPresetTuft:
		return grassPresetConfig{
			blades: 18,
			height: 0.45,
			width:  0.044,
			radius: 0.25,
			droop:  0.38,
			color:  "#4c7f2e",
		}, true
	case GrassPresetWheat:
		return grassPresetConfig{
			blades: 16,
			height: 0.95,
			width:  0.022,
			radius: 0.22,
			droop:  0.65,
			color:  "#c8a441",
		}, true
	case GrassPresetFern:
		return grassPresetConfig{
			blades: 10,
			height: 0.55,
			width:  0.18,
			radius: 0.12,
			droop:  0.60,
			color:  "#366b2a",
		}, true
	case GrassPresetFlower:
		return grassPresetConfig{
			blades:      18,
			height:      0.52,
			width:       0.042,
			radius:      0.26,
			droop:       0.35,
			color:       "#477a2e",
			flowerColor: "#e8b828",
		}, true
	case GrassPresetMoss:
		return grassPresetConfig{
			blades: 24,
			height: 0.14,
			width:  0.095,
			radius: 0.28,
			droop:  0.45,
			color:  "#3f6d29",
		}, true
	default:
		return grassPresetConfig{}, false
	}
}

type resolvedGrassSpec struct {
	preset      string
	seed        int64
	blades      int
	height      float64
	width       float64
	radius      float64
	droop       float64
	color       string
	flowerColor string
}

func resolveGrassSpec(spec GrassSpec) (resolvedGrassSpec, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Preset))
	if preset == "" {
		preset = GrassPresetTuft
	}
	cfg, ok := grassPresetDefaults(preset)
	if !ok {
		return resolvedGrassSpec{}, fmt.Errorf("scene: unsupported grass preset %q (want tuft, wheat, fern, flower or moss)", spec.Preset)
	}

	out := resolvedGrassSpec{
		preset:      preset,
		seed:        spec.Seed,
		blades:      cfg.blades,
		height:      cfg.height,
		width:       cfg.width,
		radius:      cfg.radius,
		droop:       cfg.droop,
		color:       cfg.color,
		flowerColor: cfg.flowerColor,
	}

	if spec.Blades != 0 {
		if spec.Blades < MinGrassBlades || spec.Blades > MaxGrassBlades {
			return out, fmt.Errorf("scene: grass blades must be between %d and %d, got %d", MinGrassBlades, MaxGrassBlades, spec.Blades)
		}
		out.blades = spec.Blades
	}
	if spec.Height != 0 {
		if math.IsNaN(spec.Height) || math.IsInf(spec.Height, 0) || spec.Height <= 0 {
			return out, fmt.Errorf("scene: grass height must be positive, got %v", spec.Height)
		}
		out.height = spec.Height
		if spec.Width == 0 {
			out.width = cfg.width * (spec.Height / cfg.height)
		}
	}
	if spec.Width != 0 {
		if math.IsNaN(spec.Width) || math.IsInf(spec.Width, 0) || spec.Width <= 0 {
			return out, fmt.Errorf("scene: grass width must be positive, got %v", spec.Width)
		}
		out.width = spec.Width
	}
	if spec.Radius != 0 {
		if math.IsNaN(spec.Radius) || math.IsInf(spec.Radius, 0) || spec.Radius <= 0 {
			return out, fmt.Errorf("scene: grass radius must be positive, got %v", spec.Radius)
		}
		out.radius = spec.Radius
	}
	if spec.Droop != nil {
		if math.IsNaN(*spec.Droop) || math.IsInf(*spec.Droop, 0) || *spec.Droop < 0 {
			return out, fmt.Errorf("scene: grass droop must be finite and >= 0, got %v", *spec.Droop)
		}
		out.droop = *spec.Droop
	}
	if strings.TrimSpace(spec.Color) != "" {
		out.color = strings.TrimSpace(spec.Color)
	}
	if strings.TrimSpace(spec.FlowerColor) != "" {
		out.flowerColor = strings.TrimSpace(spec.FlowerColor)
	}

	if _, err := scenescatter.ParseCurveColor(out.color); err != nil {
		return out, diag.Usagef("-color: %v", err)
	}
	if out.flowerColor != "" {
		if _, err := scenescatter.ParseCurveColor(out.flowerColor); err != nil {
			return out, diag.Usagef("-flower-color: %v", err)
		}
	}
	return out, nil
}

type grassMeshBuilder struct {
	positions []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
	colors    []math3d.Vec4
}

func (b *grassMeshBuilder) AddVertex(pos [3]float64, uv [2]float64, bend, phase, ao float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{
		X: float32(pos[0]),
		Y: float32(pos[1]),
		Z: float32(pos[2]),
	})
	b.uvs = append(b.uvs, math3d.Vec2{
		X: float32(scenecore1.Clamp01(uv[0])),
		Y: float32(1 - scenecore1.Clamp01(uv[1])), // builders run V from a leaf's base to its tip, and an image has its base at the bottom, V = 1
	})
	b.colors = append(b.colors, math3d.Vec4{
		X: float32(scenecore1.Clamp01(bend)),
		Y: float32(scenecore1.Clamp01(phase)),
		Z: float32(scenecore1.Clamp01(ao)),
		W: 1.0,
	})
	return idx
}

func (b *grassMeshBuilder) AddTri(i0, i1, i2 uint32) {
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *grassMeshBuilder) AddQuad(i0, i1, i2, i3 uint32) {
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

// BuildGrass generates a deterministic procedural game groundcover clump with
// bottom-center pivot at (0,0,0), double-sided PBR material(s), [0,1]^2 UV0,
// blended upward/spherical canopy normals, glTF tangents, and, with spec.WindColors, wind-bend vertex colors
// (COLOR_0: R=root-to-tip bend weight, G=per-blade random phase, B=root AO, A=1).
func BuildGrass(spec GrassSpec) (*sceneclothedit1.Scene, GrassStats, error) {
	norm, err := resolveGrassSpec(spec)
	if err != nil {
		return nil, GrassStats{}, err
	}

	rng := NewTreeRNG(norm.seed)
	var foliage grassMeshBuilder
	var flowers grassMeshBuilder
	flowerCount := 0

	switch norm.preset {
	case GrassPresetTuft:
		buildGrassTuft(&foliage, norm, rng)
	case GrassPresetWheat:
		buildGrassWheat(&foliage, norm, rng)
	case GrassPresetFern:
		buildGrassFern(&foliage, norm, rng)
	case GrassPresetFlower:
		flowerCount = buildGrassFlower(&foliage, &flowers, norm, rng)
	case GrassPresetMoss:
		buildGrassMoss(&foliage, norm, rng)
	}

	if len(foliage.positions) == 0 {
		return nil, GrassStats{}, errors.New("scene: grass generator produced no geometry")
	}

	if !spec.WindColors {
		foliage.colors, flowers.colors = nil, nil
	}

	// Recenter XZ and ground minY at 0 so the clump is bottom-center pivoted at (0,0,0).
	bounds := recenterGrassPivot(&foliage, &flowers)

	// Compute blended upward/spherical canopy normals for soft terrain lighting integration.
	domeBlend := norm.preset == GrassPresetMoss
	foliageNormals := computeGrassCanopyNormals(foliage.positions, bounds, domeBlend)
	var flowerNormals []math3d.Vec3
	if len(flowers.positions) > 0 {
		flowerNormals = computeGrassCanopyNormals(flowers.positions, bounds, false)
	}

	foliageMesh := render3d.Mesh{
		Positions:    foliage.positions,
		Normals:      foliageNormals,
		UVs:          foliage.uvs,
		Indices:      foliage.indices,
		LinearColors: foliage.colors,
	}
	if err := sceneuvpack.RegeneratePartTangents(&foliageMesh); err != nil {
		return nil, GrassStats{}, fmt.Errorf("scene: grass foliage tangents: %w", err)
	}

	foliageRGBA, err := scenescatter.ParseCurveColor(norm.color)
	if err != nil {
		return nil, GrassStats{}, err
	}
	foliageMat := scenemodel.Material{
		BaseColor:   foliageRGBA,
		Roughness:   grassFoliageRough,
		Metallic:    0,
		DoubleSided: true,
	}

	parts := []scenemodel.Part{{
		Mesh:         foliageMesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     foliageMat,
		VertexColors: foliage.colors,
	}}
	matNames := map[uint32]string{1: "foliage"}
	matList := []string{"foliage"}
	hasTangents := len(foliageMesh.Tangents) == len(foliageMesh.Positions)
	totalVerts := len(foliageMesh.Positions)
	totalTris := len(foliageMesh.Indices) / 3

	if len(flowers.positions) > 0 {
		flowerMesh := render3d.Mesh{
			Positions:    flowers.positions,
			Normals:      flowerNormals,
			UVs:          flowers.uvs,
			Indices:      flowers.indices,
			LinearColors: flowers.colors,
		}
		if err := sceneuvpack.RegeneratePartTangents(&flowerMesh); err != nil {
			return nil, GrassStats{}, fmt.Errorf("scene: grass flower tangents: %w", err)
		}
		flowerRGBA, err := scenescatter.ParseCurveColor(norm.flowerColor)
		if err != nil {
			return nil, GrassStats{}, err
		}
		flowerMat := scenemodel.Material{
			BaseColor:   flowerRGBA,
			Roughness:   grassFlowerRough,
			Metallic:    0,
			DoubleSided: true,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:         flowerMesh,
			MeshID:       2,
			MaterialID:   2,
			Material:     flowerMat,
			VertexColors: flowers.colors,
		})
		matNames[2] = "flower"
		matList = append(matList, "flower")
		hasTangents = hasTangents && len(flowerMesh.Tangents) == len(flowerMesh.Positions)
		totalVerts += len(flowerMesh.Positions)
		totalTris += len(flowerMesh.Indices) / 3
	}

	nodeName := "grass_" + norm.preset
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, GrassStats{}, err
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
	stats := GrassStats{
		Preset:        norm.preset,
		Seed:          norm.seed,
		Blades:        norm.blades,
		Flowers:       flowerCount,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Materials:     matList,
		Bounds:        bounds,
		HasTangents:   hasTangents,
		HasWindColors: len(foliage.colors) > 0,
	}
	return sc, stats, nil
}

// buildGrassTuft creates a radial cluster of curved, tapered 4-segment grass blades.
func buildGrassTuft(b *grassMeshBuilder, norm resolvedGrassSpec, rng *TreeRNG) {
	az0 := rng.RangeFloat(0, 2*math.Pi)
	for i := range norm.blades {
		frac := (float64(i) + 0.5) / float64(norm.blades)
		radialNorm := math.Sqrt(frac)
		az := az0 + float64(i)*GoldenAngleRad + rng.Signed(0.22)
		dist := norm.radius * radialNorm * rng.RangeFloat(0.75, 1.05)

		root := [3]float64{math.Cos(az) * dist, 0, math.Sin(az) * dist}
		outDir := [3]float64{math.Cos(az), 0, math.Sin(az)}

		// Inner blades stand taller and straighter; outer blades arch outward.
		hScale := rng.RangeFloat(0.76, 1.15) * (1.05 - 0.22*radialNorm)
		bladeH := norm.height * hScale
		bladeW := norm.width * rng.RangeFloat(0.82, 1.18)
		lean := (0.14+0.42*radialNorm)*(0.4+0.6*norm.droop) + rng.Signed(0.06)
		arch := norm.droop * (0.55 + 0.65*radialNorm) * rng.RangeFloat(0.80, 1.22)
		twist := rng.Signed(0.35)
		phase := rng.Float64()
		baseAO := 0.20 + 0.15*radialNorm

		emitTaperedBlade(b, root, outDir, bladeH, bladeW, lean, arch, twist, 4, phase, baseAO)
	}
}

// buildGrassWheat creates tall slender golden stalks with heavy drooping grain heads.
func buildGrassWheat(b *grassMeshBuilder, norm resolvedGrassSpec, rng *TreeRNG) {
	az0 := rng.RangeFloat(0, 2*math.Pi)
	for i := range norm.blades {
		frac := (float64(i) + 0.5) / float64(norm.blades)
		radialNorm := math.Sqrt(frac)
		az := az0 + float64(i)*GoldenAngleRad + rng.Signed(0.20)
		dist := norm.radius * radialNorm * rng.RangeFloat(0.70, 1.05)

		root := [3]float64{math.Cos(az) * dist, 0, math.Sin(az) * dist}
		outDir := [3]float64{math.Cos(az), 0, math.Sin(az)}

		stalkH := norm.height * rng.RangeFloat(0.84, 1.12)
		stalkW := norm.width * rng.RangeFloat(0.85, 1.15)
		lean := (0.08+0.22*radialNorm)*(0.3+0.7*norm.droop) + rng.Signed(0.04)
		arch := norm.droop * rng.RangeFloat(0.82, 1.18)
		phase := rng.Float64()
		baseAO := 0.22 + 0.14*radialNorm

		// Slender 4-segment curved stalk ending near 78% height where the grain ear begins.
		tipPos, tipDir, midPos := emitWheatStalk(b, root, outDir, stalkH*0.78, stalkW, lean, arch, phase, baseAO)

		// Heavy nodding grain head (crossed 2-plane tapered ear) continuing from stalk tip.
		earLen := stalkH * rng.RangeFloat(0.24, 0.30)
		earW := stalkW * rng.RangeFloat(2.4, 3.1)
		droopDir := scenescatter.CVecNormalize([3]float64{
			tipDir[0] + outDir[0]*norm.droop*0.65,
			tipDir[1] - norm.droop*0.55,
			tipDir[2] + outDir[2]*norm.droop*0.65,
		})
		emitWheatEar(b, tipPos, droopDir, earLen, earW, phase, baseAO)

		// Small slender side leaf sprouting from lower-mid stalk.
		leafAz := az + rng.Signed(1.2)
		leafOut := [3]float64{math.Cos(leafAz), 0, math.Sin(leafAz)}
		emitTaperedBlade(b, midPos, leafOut, stalkH*0.32, stalkW*1.15, 0.35, norm.droop*0.7, rng.Signed(0.2), 3, phase, baseAO+0.12)
	}
}

// buildGrassFern creates a radial rosette of arching segmented fronds with side pinnae.
func buildGrassFern(b *grassMeshBuilder, norm resolvedGrassSpec, rng *TreeRNG) {
	az0 := rng.RangeFloat(0, 2*math.Pi)
	for i := range norm.blades {
		// Split fronds into an inner upright ring (~35%) and an outer arching ring (~65%).
		isInner := i < max(1, norm.blades/3)
		az := az0 + float64(i)*GoldenAngleRad + rng.Signed(0.18)
		rFrac := 0.35
		if !isInner {
			rFrac = 0.85
		}
		dist := norm.radius * rFrac * rng.RangeFloat(0.75, 1.10)
		root := [3]float64{math.Cos(az) * dist, 0, math.Sin(az) * dist}
		outDir := [3]float64{math.Cos(az), 0, math.Sin(az)}
		sideDir := [3]float64{-outDir[2], 0, outDir[0]}

		frondLen := norm.height * rng.RangeFloat(0.88, 1.12)
		if isInner {
			frondLen *= 0.72
		}
		frondSpan := norm.width * rng.RangeFloat(0.85, 1.15)
		phase := rng.Float64()
		baseAO := 0.18
		if !isInner {
			baseAO = 0.28
		}

		const segs = 5
		spine := make([][3]float64, segs+1)
		tangents := make([][3]float64, segs+1)
		rachisW := frondSpan * 0.08

		// Arching frond centerline: rises steeply near crown, then sweeps outward and nods at tip.
		reach := frondLen * (0.68 + 0.32*norm.droop)
		if isInner {
			reach *= 0.65
		}
		peakH := frondLen * (0.85 - 0.20*norm.droop)
		if isInner {
			peakH = frondLen * 0.92
		}

		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			horiz := reach * math.Pow(t, 1.15)
			// Parabolic arch peaking around t=0.68 and dipping slightly at the frond tip.
			vert := peakH * (1.55*t - 0.62*t*t*(0.5+0.8*norm.droop))
			if vert < 0.01 && s > 0 {
				vert = 0.01
			}
			spine[s] = [3]float64{
				root[0] + outDir[0]*horiz,
				root[1] + vert,
				root[2] + outDir[2]*horiz,
			}
		}
		for s := 0; s <= segs; s++ {
			i0, i1 := max(0, s-1), min(segs, s+1)
			tangents[s] = scenescatter.CVecNormalize(scenescatter.SVecSub(spine[i1], spine[i0]))
		}

		// Emit central tapered rachis ribbon.
		var prevL, prevR uint32
		for s := 0; s < segs; s++ {
			t := float64(s) / float64(segs)
			hw := 0.5 * rachisW * (1.0 - 0.75*t)
			bend := math.Pow(t, 1.4)
			ao := baseAO + (1.0-baseAO)*math.Pow(t, 0.7)
			pL := [3]float64{spine[s][0] - sideDir[0]*hw, spine[s][1], spine[s][2] - sideDir[2]*hw}
			pR := [3]float64{spine[s][0] + sideDir[0]*hw, spine[s][1], spine[s][2] + sideDir[2]*hw}
			vL := b.AddVertex(pL, [2]float64{0.42, t}, bend, phase, ao)
			vR := b.AddVertex(pR, [2]float64{0.58, t}, bend, phase, ao)
			if s > 0 {
				b.AddQuad(prevL, prevR, vR, vL)
			}
			prevL, prevR = vL, vR
		}
		tipIdx := b.AddVertex(spine[segs], [2]float64{0.5, 1.0}, 1.0, phase, 1.0)
		b.AddTri(prevL, prevR, tipIdx)

		// Emit paired left & right side pinnae along segments 1..segs-1.
		const pinnaePairs = 5
		for p := range pinnaePairs {
			u := 0.16 + 0.74*(float64(p)/float64(pinnaePairs-1))
			pos, tang := samplePolyline(spine, tangents, u)
			// Lanceolate frond envelope: widest around u=0.38, tapering smoothly to tip.
			env := math.Sin(math.Pi * math.Pow(u, 0.75))
			pinnaLen := 0.5 * frondSpan * max(0.28, env)
			pinnaW := frondLen * 0.085 * max(0.45, env)
			bend := math.Pow(u, 1.35)
			ao := baseAO + (1.0-baseAO)*math.Pow(u, 0.7)

			for _, sign := range []float64{-1.0, 1.0} {
				// Angle pinna outward, slightly forward along rachis, and cupped slightly upward.
				pDir := scenescatter.CVecNormalize([3]float64{
					sideDir[0]*sign*0.86 + tang[0]*0.38,
					tang[1]*0.38 + 0.18,
					sideDir[2]*sign*0.86 + tang[2]*0.38,
				})
				pSide := scenescatter.CVecNormalize(scenescatter.SVecCross(pDir, [3]float64{0, 1, 0}))
				if scenescatter.CVecDot(pSide, pSide) < 0.1 {
					pSide = tang
				}
				emitPinnaLeaf(b, pos, pDir, pSide, pinnaLen, pinnaW, bend, phase, ao)
			}
		}
	}
}

// buildGrassFlower creates a grass tuft with 3-5 taller stems topped by multi-petal blossom heads.
func buildGrassFlower(foliage, flowers *grassMeshBuilder, norm resolvedGrassSpec, rng *TreeRNG) int {
	// 1. Base grass tuft (~76% height so wildflower heads rise cleanly above foliage).
	tuftSpec := norm
	tuftSpec.height = norm.height * 0.76
	buildGrassTuft(foliage, tuftSpec, rng)

	// 2. 3-5 taller flower stems with bright multi-petal blossom heads.
	stemCount := 4
	if norm.blades <= 10 {
		stemCount = 3
	} else if norm.blades >= 24 {
		stemCount = 5
	}

	az0 := rng.RangeFloat(0, 2*math.Pi)
	for i := range stemCount {
		az := az0 + (2.0*math.Pi*float64(i))/float64(stemCount) + rng.Signed(0.28)
		dist := norm.radius * rng.RangeFloat(0.20, 0.62)
		root := [3]float64{math.Cos(az) * dist, 0, math.Sin(az) * dist}
		outDir := [3]float64{math.Cos(az), 0, math.Sin(az)}

		stemH := norm.height * rng.RangeFloat(0.90, 1.08)
		stemW := max(norm.width*0.42, 0.012)
		lean := 0.12 + 0.18*norm.droop + rng.Signed(0.05)
		arch := norm.droop * 0.55 * rng.RangeFloat(0.80, 1.20)
		phase := rng.Float64()
		baseAO := 0.25

		tipPos, tipDir, _ := emitWheatStalk(foliage, root, outDir, stemH, stemW, lean, arch, phase, baseAO)

		// Blossom head oriented roughly upward, tilted slightly with the stem tip.
		blossomUp := scenescatter.CVecNormalize([3]float64{
			tipDir[0]*0.45 + outDir[0]*0.15,
			max(0.75, tipDir[1]),
			tipDir[2]*0.45 + outDir[2]*0.15,
		})
		petalCount := 5 + (i % 2)
		petalLen := max(norm.height*0.11, norm.width*1.35) * rng.RangeFloat(0.88, 1.12)
		petalW := petalLen * 0.58
		emitBlossomHead(flowers, tipPos, blossomUp, petalCount, petalLen, petalW, phase, rng)
	}
	return stemCount
}

// buildGrassMoss creates a low domed ground-hugging cluster of broad overlapping moss/clover leaves.
func buildGrassMoss(b *grassMeshBuilder, norm resolvedGrassSpec, rng *TreeRNG) {
	az0 := rng.RangeFloat(0, 2*math.Pi)
	for i := range norm.blades {
		frac := (float64(i) + 0.5) / float64(norm.blades)
		radialNorm := math.Sqrt(frac)
		az := az0 + float64(i)*GoldenAngleRad + rng.Signed(0.25)
		dist := norm.radius * radialNorm * rng.RangeFloat(0.68, 1.02)

		// Domed pillow elevation: center leaves sit slightly higher, perimeter leaves hug y=0.
		domeY := norm.height * 0.38 * (1.0 - radialNorm*radialNorm)
		root := [3]float64{math.Cos(az) * dist, domeY, math.Sin(az) * dist}
		outDir := [3]float64{math.Cos(az), 0, math.Sin(az)}
		sideDir := [3]float64{-outDir[2], 0, outDir[0]}

		leafLen := norm.width * rng.RangeFloat(0.88, 1.24)
		leafW := norm.width * rng.RangeFloat(0.76, 1.08)
		leafH := norm.height * (0.62 - 0.30*radialNorm) * rng.RangeFloat(0.82, 1.18)
		phase := rng.Float64()
		baseAO := 0.24 + 0.20*radialNorm

		// 3-segment broad arched clover/moss leaf card.
		const segs = 3
		widthProfile := [segs + 1]float64{0.26, 0.95, 1.0, 0.42}
		var prevL, prevR uint32
		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			reach := leafLen * t
			// Gentle dome arch that curves back down toward the ground at the leaf tip.
			archY := leafH * math.Sin(math.Pi*t*0.85) * (1.0 - 0.30*norm.droop*t)
			y := max(0.0, root[1]+archY)
			cx := root[0] + outDir[0]*reach
			cz := root[2] + outDir[2]*reach
			hw := 0.5 * leafW * widthProfile[s]
			// Subtle cross-camber (center slightly higher than edges) via edge drop.
			edgeDrop := hw * 0.14
			ey := max(0.0, y-edgeDrop)

			bend := 0.25 * math.Pow(t, 1.3) * (0.4 + 0.6*(1.0-radialNorm))
			ao := baseAO + (1.0-baseAO)*math.Pow(t, 0.65)
			vL := b.AddVertex([3]float64{cx - sideDir[0]*hw, ey, cz - sideDir[2]*hw}, [2]float64{0.0, t}, bend, phase, ao)
			vR := b.AddVertex([3]float64{cx + sideDir[0]*hw, ey, cz + sideDir[2]*hw}, [2]float64{1.0, t}, bend, phase, ao)
			if s > 0 {
				b.AddQuad(prevL, prevR, vR, vL)
			}
			prevL, prevR = vL, vR
		}
	}
}

// emitTaperedBlade emits a curved, tapered multi-segment grass blade ribbon converging to a single tip vertex.
func emitTaperedBlade(
	b *grassMeshBuilder,
	root, outDir [3]float64,
	height, baseWidth, lean, arch, twist float64,
	segs int,
	phase, baseAO float64,
) {
	side0 := [3]float64{-outDir[2], 0, outDir[0]}
	var prevL, prevR uint32

	for s := 0; s < segs; s++ {
		t := float64(s) / float64(segs)
		horiz := height * (lean*t + arch*0.55*t*t)
		vert := height * (t - arch*0.24*t*t*t)
		if vert < 0 {
			vert = 0
		}
		cx := root[0] + outDir[0]*horiz
		cy := root[1] + vert
		cz := root[2] + outDir[2]*horiz

		// Smooth taper from baseWidth to narrow upper blade.
		taper := 1.0 - 0.85*math.Pow(t, 1.35)
		hw := 0.5 * baseWidth * taper

		// Axial twist rotates the blade cross-section around its growth axis.
		ang := twist * t
		ca, sa := math.Cos(ang), math.Sin(ang)
		sx := side0[0]*ca + outDir[0]*sa
		sz := side0[2]*ca + outDir[2]*sa

		bend := math.Pow(t, 1.5)
		ao := baseAO + (1.0-baseAO)*math.Pow(t, 0.75)

		vL := b.AddVertex([3]float64{cx - sx*hw, cy, cz - sz*hw}, [2]float64{0.0, t}, bend, phase, ao)
		vR := b.AddVertex([3]float64{cx + sx*hw, cy, cz + sz*hw}, [2]float64{1.0, t}, bend, phase, ao)
		if s > 0 {
			b.AddQuad(prevL, prevR, vR, vL)
		}
		prevL, prevR = vL, vR
	}

	// Converge top segment to a single sharp tip vertex.
	tipHoriz := height * (lean + arch*0.55)
	tipVert := max(0.0, height*(1.0-arch*0.24))
	tipPos := [3]float64{
		root[0] + outDir[0]*tipHoriz,
		root[1] + tipVert,
		root[2] + outDir[2]*tipHoriz,
	}
	tipIdx := b.AddVertex(tipPos, [2]float64{0.5, 1.0}, 1.0, phase, 1.0)
	b.AddTri(prevL, prevR, tipIdx)
}

// emitWheatStalk emits a slender 4-segment arching stalk and returns its tip position, tip tangent, and midpoint.
func emitWheatStalk(
	b *grassMeshBuilder,
	root, outDir [3]float64,
	height, baseWidth, lean, arch, phase, baseAO float64,
) (tipPos, tipDir, midPos [3]float64) {
	const segs = 4
	side := [3]float64{-outDir[2], 0, outDir[0]}
	var prevL, prevR uint32
	var pts [segs + 1][3]float64

	for s := 0; s <= segs; s++ {
		t := float64(s) / float64(segs)
		horiz := height * (lean*t + arch*0.48*t*t)
		vert := max(0.0, height*(t-arch*0.18*t*t*t))
		pts[s] = [3]float64{
			root[0] + outDir[0]*horiz,
			root[1] + vert,
			root[2] + outDir[2]*horiz,
		}
		hw := 0.5 * baseWidth * (1.0 - 0.55*t)
		bend := 0.85 * math.Pow(t, 1.5)
		ao := baseAO + (1.0-baseAO)*math.Pow(t, 0.7)
		vL := b.AddVertex([3]float64{pts[s][0] - side[0]*hw, pts[s][1], pts[s][2] - side[2]*hw}, [2]float64{0.0, t}, bend, phase, ao)
		vR := b.AddVertex([3]float64{pts[s][0] + side[0]*hw, pts[s][1], pts[s][2] + side[2]*hw}, [2]float64{1.0, t}, bend, phase, ao)
		if s > 0 {
			b.AddQuad(prevL, prevR, vR, vL)
		}
		prevL, prevR = vL, vR
	}

	tipPos = pts[segs]
	tipDir = scenescatter.CVecNormalize(scenescatter.SVecSub(pts[segs], pts[segs-1]))
	midPos = pts[1]
	return tipPos, tipDir, midPos
}

// emitWheatEar emits a crossed 2-plane drooping grain head at the tip of a wheat stalk.
func emitWheatEar(b *grassMeshBuilder, basePos, dir [3]float64, length, width, phase, baseAO float64) {
	fwd := scenescatter.CVecNormalize(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(fwd, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(ref, fwd))
	vAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(fwd, uAxis))

	// Two crossed planes at 90 degrees give fullness from every camera angle.
	axes := [2][3]float64{uAxis, vAxis}
	const segs = 3
	widthProf := [segs + 1]float64{0.35, 1.0, 0.85, 0.15}

	for _, side := range axes {
		var prevL, prevR uint32
		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			// Extra downward sag along the heavy grain ear.
			sag := -0.22 * length * t * t
			cx := basePos[0] + fwd[0]*length*t
			cy := max(0.01, basePos[1]+fwd[1]*length*t+sag)
			cz := basePos[2] + fwd[2]*length*t
			hw := 0.5 * width * widthProf[s]

			bend := 0.85 + 0.15*t
			ao := max(baseAO, 0.82+0.18*t)
			vL := b.AddVertex([3]float64{cx - side[0]*hw, cy - side[1]*hw, cz - side[2]*hw}, [2]float64{0.0, t}, bend, phase, ao)
			vR := b.AddVertex([3]float64{cx + side[0]*hw, cy + side[1]*hw, cz + side[2]*hw}, [2]float64{1.0, t}, bend, phase, ao)
			if s > 0 {
				b.AddQuad(prevL, prevR, vR, vL)
			}
			prevL, prevR = vL, vR
		}
	}
}

// emitPinnaLeaf emits a tapered 2-segment side leaflet on a fern frond.
func emitPinnaLeaf(
	b *grassMeshBuilder,
	basePos, dir, side [3]float64,
	length, width, baseBend, phase, ao float64,
) {
	hwBase := 0.32 * width
	hwMid := 0.50 * width

	mid := [3]float64{
		basePos[0] + dir[0]*length*0.52,
		max(0.01, basePos[1]+dir[1]*length*0.52),
		basePos[2] + dir[2]*length*0.52,
	}
	tip := [3]float64{
		basePos[0] + dir[0]*length,
		max(0.01, basePos[1]+dir[1]*length-0.08*length),
		basePos[2] + dir[2]*length,
	}

	bL := b.AddVertex([3]float64{basePos[0] - side[0]*hwBase, basePos[1] - side[1]*hwBase, basePos[2] - side[2]*hwBase}, [2]float64{0.0, 0.0}, baseBend, phase, ao)
	bR := b.AddVertex([3]float64{basePos[0] + side[0]*hwBase, basePos[1] + side[1]*hwBase, basePos[2] + side[2]*hwBase}, [2]float64{1.0, 0.0}, baseBend, phase, ao)
	mL := b.AddVertex([3]float64{mid[0] - side[0]*hwMid, mid[1] - side[1]*hwMid, mid[2] - side[2]*hwMid}, [2]float64{0.0, 0.55}, min(1.0, baseBend+0.06), phase, min(1.0, ao+0.05))
	mR := b.AddVertex([3]float64{mid[0] + side[0]*hwMid, mid[1] + side[1]*hwMid, mid[2] + side[2]*hwMid}, [2]float64{1.0, 0.55}, min(1.0, baseBend+0.06), phase, min(1.0, ao+0.05))
	tV := b.AddVertex(tip, [2]float64{0.5, 1.0}, min(1.0, baseBend+0.12), phase, min(1.0, ao+0.10))

	b.AddQuad(bL, bR, mR, mL)
	b.AddTri(mL, mR, tV)
}

// emitBlossomHead emits a multi-petal cupped wildflower blossom centered at stemTip.
func emitBlossomHead(
	b *grassMeshBuilder,
	center, up [3]float64,
	petalCount int,
	petalLen, petalW, phase float64,
	rng *TreeRNG,
) {
	upN := scenescatter.CVecNormalize(up)
	ref := [3]float64{1, 0, 0}
	if math.Abs(scenescatter.CVecDot(upN, ref)) > 0.9 {
		ref = [3]float64{0, 0, 1}
	}
	uAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(upN, ref))
	vAxis := scenescatter.CVecNormalize(scenescatter.SVecCross(upN, uAxis))

	az0 := rng.RangeFloat(0, 2*math.Pi)
	for p := range petalCount {
		az := az0 + (2.0*math.Pi*float64(p))/float64(petalCount) + rng.Signed(0.08)
		ca, sa := math.Cos(az), math.Sin(az)
		rad := [3]float64{
			uAxis[0]*ca + vAxis[0]*sa,
			uAxis[1]*ca + vAxis[1]*sa,
			uAxis[2]*ca + vAxis[2]*sa,
		}
		tang := [3]float64{
			-uAxis[0]*sa + vAxis[0]*ca,
			-uAxis[1]*sa + vAxis[1]*ca,
			-uAxis[2]*sa + vAxis[2]*ca,
		}

		// Gently cupped petal: rises slightly from center, widens at mid, rounds to tip.
		p0 := center
		mid := [3]float64{
			center[0] + rad[0]*petalLen*0.58 + upN[0]*petalLen*0.24,
			center[1] + rad[1]*petalLen*0.58 + upN[1]*petalLen*0.24,
			center[2] + rad[2]*petalLen*0.58 + upN[2]*petalLen*0.24,
		}
		tip := [3]float64{
			center[0] + rad[0]*petalLen + upN[0]*petalLen*0.32,
			center[1] + rad[1]*petalLen + upN[1]*petalLen*0.32,
			center[2] + rad[2]*petalLen + upN[2]*petalLen*0.32,
		}
		hw := 0.5 * petalW
		mL := [3]float64{mid[0] - tang[0]*hw, mid[1] - tang[1]*hw, mid[2] - tang[2]*hw}
		mR := [3]float64{mid[0] + tang[0]*hw, mid[1] + tang[1]*hw, mid[2] + tang[2]*hw}

		vBase := b.AddVertex(p0, [2]float64{0.5, 0.0}, 0.92, phase, 0.92)
		vL := b.AddVertex(mL, [2]float64{0.0, 0.55}, 0.96, phase, 0.97)
		vR := b.AddVertex(mR, [2]float64{1.0, 0.55}, 0.96, phase, 0.97)
		vTip := b.AddVertex(tip, [2]float64{0.5, 1.0}, 1.0, phase, 1.0)
		b.AddTri(vBase, vR, vL)
		b.AddTri(vL, vR, vTip)
	}
}

func samplePolyline(pts, tangs [][3]float64, t float64) (pos, tang [3]float64) {
	t = scenecore1.Clamp01(t)
	n := len(pts)
	if n == 1 {
		return pts[0], tangs[0]
	}
	f := t * float64(n-1)
	i0 := int(math.Floor(f))
	if i0 >= n-1 {
		i0 = n - 2
	}
	i1 := i0 + 1
	u := f - float64(i0)
	pos = scenecore1.CVecLerp(pts[i0], pts[i1], u)
	tang = scenescatter.CVecNormalize(scenecore1.CVecLerp(tangs[i0], tangs[i1], u))
	return pos, tang
}

// recenterGrassPivot shifts all vertices so the clump's bounding box is bottom-center pivoted at (0,0,0).
func recenterGrassPivot(builders ...*grassMeshBuilder) scenecore4.Box {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, b := range builders {
		for _, p := range b.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
			minZ, maxZ = min(minZ, z), max(maxZ, z)
		}
	}
	if math.IsInf(minX, 1) {
		return scenecore4.Box{}
	}
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)
	shiftY := minY

	for _, b := range builders {
		for i := range b.positions {
			b.positions[i].X -= float32(cx)
			b.positions[i].Y -= float32(shiftY)
			b.positions[i].Z -= float32(cz)
		}
	}
	return scenecore4.Box{
		Min: scenecore2.Vec{scenescatter.Round6(minX - cx), 0, scenescatter.Round6(minZ - cz)},
		Max: scenecore2.Vec{scenescatter.Round6(maxX - cx), scenescatter.Round6(maxY - shiftY), scenescatter.Round6(maxZ - cz)},
	}
}

// computeGrassCanopyNormals computes blended upward + outward spherical canopy normals
// so groundcover blends seamlessly with terrain normals at the base while retaining soft 3D volume.
func computeGrassCanopyNormals(positions []math3d.Vec3, bounds scenecore4.Box, domeBlend bool) []math3d.Vec3 {
	maxY := max(bounds.Max[1]-bounds.Min[1], 1e-6)
	canopyCenterY := 0.15 * maxY
	if domeBlend {
		canopyCenterY = -0.05 * maxY
	}

	normals := make([]math3d.Vec3, len(positions))
	for i, p := range positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		h := scenecore1.Clamp01(y / maxY)

		dx, dy, dz := x, y-canopyCenterY, z
		// Keep spherical component pointing at least gently upward so groundcover never shades dark underneath.
		if dy < 0.05*maxY {
			dy = 0.05 * maxY
		}
		sph := scenescatter.CVecNormalize([3]float64{dx, dy, dz})

		// Strongly upward near roots (y=0) to match flat terrain, transitioning to soft spherical canopy above.
		w := 0.12 + 0.42*h
		if domeBlend {
			w = 0.22 + 0.46*h
		}
		nx := w * sph[0]
		ny := (1.0 - w) + w*sph[1]
		nz := w * sph[2]
		n := scenescatter.CVecNormalize([3]float64{nx, ny, nz})
		normals[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
	return normals
}
