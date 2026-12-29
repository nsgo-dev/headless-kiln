package scenevfx

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural game weather VFX asset types for BuildWeatherFX.
const (
	WeatherTypeRainSheets    = "rain-sheets"
	WeatherTypeSnowDrift     = "snow-drift"
	WeatherTypeSandstormDust = "sandstorm-dust"
	WeatherTypeFallingLeaves = "falling-leaves"
	WeatherTypeAshEmbers     = "ash-embers"
	WeatherTypeLightningBolt = "lightning-bolt"
	WeatherTypeFogCards      = "fog-cards"
	WeatherTypeGodRays       = "god-rays"
)

// Supported weather FX shader blend modes.
const (
	WeatherBlendAlpha    = "alpha"
	WeatherBlendAdditive = "additive"
)

// Default weather FX generation parameters.
const (
	DefaultWeatherRadius  = 6.0
	DefaultWeatherHeight  = 8.0
	DefaultWeatherDensity = 1.0
	DefaultWeatherSeed    = int64(1)
)

// WeatherFXTypes returns the canonical list of all 8 supported weather VFX types.
func WeatherFXTypes() []string {
	return []string{
		WeatherTypeRainSheets,
		WeatherTypeSnowDrift,
		WeatherTypeSandstormDust,
		WeatherTypeFallingLeaves,
		WeatherTypeAshEmbers,
		WeatherTypeLightningBolt,
		WeatherTypeFogCards,
		WeatherTypeGodRays,
	}
}

// WeatherFXSpec configures procedural generation of a game weather volume or atmospheric VFX asset.
type WeatherFXSpec struct {
	Type        string
	Name        string
	Radius      float64
	Height      float64
	Density     float64
	WindTiltDeg *float64
	Color       string
	Emissive    *float64
	WithTexture bool
	Seed        int64
	// WindColors writes each flake or leaf's drift phase to the blue of COLOR_0, in place of the tint's own, which glTF viewers multiply into the base colour.
	WindColors bool
}

// WeatherFXStats summarizes a generated weather VFX mesh and its shader metadata.
type WeatherFXStats struct {
	Type            string     `json:"type"`
	Name            string     `json:"name"`
	Vertices        int        `json:"vertices"`
	Triangles       int        `json:"triangles"`
	Elements        int        `json:"elements"`
	Branches        int        `json:"branches,omitempty"`
	ScrollUV        [2]float64 `json:"scrollUV"`
	BlendMode       string     `json:"blendMode"`
	Bounds          VFXBounds  `json:"bounds"`
	HasUVs          bool       `json:"hasUVs"`
	HasNormals      bool       `json:"hasNormals"`
	HasTangents     bool       `json:"hasTangents"`
	HasVertexColors bool       `json:"hasVertexColors"`
	HasTexture      bool       `json:"hasTexture"`
	AlphaMin        float64    `json:"alphaMin"`
	AlphaMax        float64    `json:"alphaMax"`
	DoubleSided     bool       `json:"doubleSided"`
	Color           string     `json:"color"`
	Emissive        float64    `json:"emissive"`
	WindTiltDeg     float64    `json:"windTiltDeg"`
	Density         float64    `json:"density"`
	Seed            int64      `json:"seed"`
}

type weatherFXNorm struct {
	weatherType string
	name        string
	radius      float64
	height      float64
	density     float64
	windTiltDeg float64
	colorHex    string
	linRGB      [3]float32
	srgb        [3]float64
	emissive    float64
	withTexture bool
	windColors  bool
	seed        int64
	blendMode   string
	scrollUV    [2]float64
	repeatUV    bool
}

type weatherGeo struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	vcolors   []math3d.Vec4
	indices   []uint32
	elements  int
	branches  int
}

// BuildWeatherFX generates a deterministic, shader-ready procedural game weather volume or
// atmospheric VFX mesh with scrolling UVs, vertex-color masks/phase channels, smooth normals,
// glTF tangents, double-sided alpha-blend material, and optional procedural RGBA alpha textures.
func BuildWeatherFX(spec WeatherFXSpec) (*sceneclothedit1.Scene, WeatherFXStats, error) {
	norm, err := normalizeWeatherFXSpec(spec)
	if err != nil {
		return nil, WeatherFXStats{}, err
	}

	var geo weatherGeo
	switch norm.weatherType {
	case WeatherTypeRainSheets:
		geo = buildWeatherRainSheets(norm)
	case WeatherTypeSnowDrift:
		geo = buildWeatherSnowDrift(norm)
	case WeatherTypeSandstormDust:
		geo = buildWeatherSandstormDust(norm)
	case WeatherTypeFallingLeaves:
		geo = buildWeatherFallingLeaves(norm)
	case WeatherTypeAshEmbers:
		geo = buildWeatherAshEmbers(norm)
	case WeatherTypeLightningBolt:
		geo = buildWeatherLightningBolt(norm)
	case WeatherTypeFogCards:
		geo = buildWeatherFogCards(norm)
	case WeatherTypeGodRays:
		geo = buildWeatherGodRays(norm)
	default:
		return nil, WeatherFXStats{}, fmt.Errorf("scene: unsupported weather type %q", norm.weatherType)
	}

	mesh := render3d.Mesh{
		Positions:    geo.positions,
		Normals:      geo.normals,
		UVs:          geo.uvs,
		LinearColors: geo.vcolors,
		Indices:      geo.indices,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, WeatherFXStats{}, fmt.Errorf("scene: weather tangents: %w", err)
	}

	mat := scenemodel.Material{
		Name:        norm.name + "_mat",
		BaseColor:   math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:   0.92,
		Metallic:    0.0,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}
	if norm.withTexture {
		sampler := sceneprop.DefaultClampSampler()
		if norm.repeatUV {
			sampler = scenelod.DefaultRepeatSampler()
		}
		baseImg, emissiveImg := mediacore.GenerateWeatherTextures(norm.weatherType, norm.srgb, norm.seed, mediacore.WeatherTextureSize)
		mat.BaseColorTexture = &scenemodel.Texture{
			Name:    norm.name + "_albedo.png",
			Image:   baseImg,
			Mipmaps: true,
			Sampler: sampler,
		}
		if norm.emissive > 0 {
			em := float32(norm.emissive)
			mat.Emissive = math3d.Vec3{X: em, Y: em, Z: em}
			mat.EmissiveTexture = &scenemodel.Texture{
				Name:    norm.name + "_emissive.png",
				Image:   emissiveImg,
				Mipmaps: true,
				Sampler: sampler,
			}
		}
	} else if norm.emissive > 0 {
		mat.Emissive = math3d.Vec3{
			X: float32(float64(norm.linRGB[0]) * norm.emissive),
			Y: float32(float64(norm.linRGB[1]) * norm.emissive),
			Z: float32(float64(norm.linRGB[2]) * norm.emissive),
		}
	}

	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(norm.name)
	if err := root.AddChild(meshNode); err != nil {
		return nil, WeatherFXStats{}, err
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     mat,
		VertexColors: geo.vcolors,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{norm.name: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: norm.name,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	bounds := computeVFXBounds(geo.positions)
	alphaMin, alphaMax := computeVFXAlphaRange(geo.vcolors)

	sc := &sceneclothedit1.Scene{
		Path:          norm.name + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: mat.Name},
	}
	stats := WeatherFXStats{
		Type:            norm.weatherType,
		Name:            norm.name,
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Elements:        geo.elements,
		Branches:        geo.branches,
		ScrollUV:        [2]float64{scenescatter.Round6(norm.scrollUV[0]), scenescatter.Round6(norm.scrollUV[1])},
		BlendMode:       norm.blendMode,
		Bounds:          bounds,
		HasUVs:          len(mesh.UVs) == len(mesh.Positions),
		HasNormals:      len(mesh.Normals) == len(mesh.Positions),
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: len(geo.vcolors) == len(mesh.Positions),
		HasTexture:      norm.withTexture,
		AlphaMin:        scenescatter.Round6(alphaMin),
		AlphaMax:        scenescatter.Round6(alphaMax),
		DoubleSided:     mat.DoubleSided,
		Color:           norm.colorHex,
		Emissive:        scenescatter.Round6(norm.emissive),
		WindTiltDeg:     scenescatter.Round6(norm.windTiltDeg),
		Density:         scenescatter.Round6(norm.density),
		Seed:            norm.seed,
	}
	return sc, stats, nil
}

func normalizeWeatherFXSpec(spec WeatherFXSpec) (weatherFXNorm, error) {
	t := strings.ToLower(strings.TrimSpace(spec.Type))
	switch t {
	case WeatherTypeRainSheets, WeatherTypeSnowDrift, WeatherTypeSandstormDust,
		WeatherTypeFallingLeaves, WeatherTypeAshEmbers, WeatherTypeLightningBolt,
		WeatherTypeFogCards, WeatherTypeGodRays:
	case "":
		return weatherFXNorm{}, errors.New("scene: weather type is required (rain-sheets, snow-drift, sandstorm-dust, falling-leaves, ash-embers, lightning-bolt, fog-cards or god-rays)")
	default:
		return weatherFXNorm{}, fmt.Errorf("scene: unsupported weather type %q (want rain-sheets, snow-drift, sandstorm-dust, falling-leaves, ash-embers, lightning-bolt, fog-cards or god-rays)", t)
	}

	if spec.WindColors && t != WeatherTypeSnowDrift && t != WeatherTypeFallingLeaves {
		return weatherFXNorm{}, fmt.Errorf("scene: wind colors are the drift phase of %s and %s, got weather type %q", WeatherTypeSnowDrift, WeatherTypeFallingLeaves, t)
	}

	name := strings.TrimSpace(spec.Name)
	if name == "" {
		name = "weather_" + strings.ReplaceAll(t, "-", "_")
	}

	// Type-specific defaults.
	defRadius := DefaultWeatherRadius
	defHeight := DefaultWeatherHeight
	defTilt := 0.0
	defColor := "#d8ecff"
	defEmissive := 0.0
	blendMode := WeatherBlendAlpha
	repeatUV := false

	switch t {
	case WeatherTypeRainSheets:
		defRadius, defHeight, defTilt = 6.0, 9.0, 12.0
		defColor, defEmissive = "#c8e4ff", 0.35
		blendMode = WeatherBlendAlpha
		repeatUV = true
	case WeatherTypeSnowDrift:
		defRadius, defHeight, defTilt = 6.0, 7.0, 8.0
		defColor, defEmissive = "#f2f8ff", 0.2
		blendMode = WeatherBlendAlpha
	case WeatherTypeSandstormDust:
		defRadius, defHeight, defTilt = 8.0, 3.0, 18.0
		defColor, defEmissive = "#d6a872", 0.0
		blendMode = WeatherBlendAlpha
		repeatUV = true
	case WeatherTypeFallingLeaves:
		defRadius, defHeight, defTilt = 5.5, 6.5, 10.0
		defColor, defEmissive = "#d96b27", 0.0
		blendMode = WeatherBlendAlpha
	case WeatherTypeAshEmbers:
		defRadius, defHeight, defTilt = 4.5, 6.0, 6.0
		defColor, defEmissive = "#ff6a1a", 3.2
		blendMode = WeatherBlendAdditive
	case WeatherTypeLightningBolt:
		defRadius, defHeight, defTilt = 1.8, 12.0, 0.0
		defColor, defEmissive = "#b8e4ff", 4.5
		blendMode = WeatherBlendAdditive
	case WeatherTypeFogCards:
		defRadius, defHeight, defTilt = 8.0, 2.4, 0.0
		defColor, defEmissive = "#dce6f0", 0.0
		blendMode = WeatherBlendAlpha
	case WeatherTypeGodRays:
		defRadius, defHeight, defTilt = 4.5, 9.0, 24.0
		defColor, defEmissive = "#fff2cc", 1.8
		blendMode = WeatherBlendAdditive
	}

	radius := spec.Radius
	if radius == 0 {
		radius = defRadius
	}
	if !isFiniteF64(radius) || radius <= 0 {
		return weatherFXNorm{}, fmt.Errorf("scene: weather radius must be finite and > 0, got %v", radius)
	}

	height := spec.Height
	if height == 0 {
		height = defHeight
	}
	if !isFiniteF64(height) || height <= 0 {
		return weatherFXNorm{}, fmt.Errorf("scene: weather height must be finite and > 0, got %v", height)
	}

	density := spec.Density
	if density == 0 {
		density = DefaultWeatherDensity
	}
	if !isFiniteF64(density) || density <= 0 {
		return weatherFXNorm{}, fmt.Errorf("scene: weather density must be finite and > 0, got %v", density)
	}

	windTilt := defTilt
	if spec.WindTiltDeg != nil {
		windTilt = *spec.WindTiltDeg
	}
	if !isFiniteF64(windTilt) || windTilt < -75 || windTilt > 75 {
		return weatherFXNorm{}, fmt.Errorf("scene: weather wind-tilt must be finite in [-75, 75], got %v", windTilt)
	}

	colorHex := strings.TrimSpace(spec.Color)
	if colorHex == "" {
		colorHex = defColor
	}
	cr, cg, cb, _, _, err := scenelod.ParseHexColorRGBA(colorHex)
	if err != nil {
		return weatherFXNorm{}, diag.Usagef("-color: %v", err)
	}

	emissive := defEmissive
	if spec.Emissive != nil {
		emissive = *spec.Emissive
	}
	if !isFiniteF64(emissive) || emissive < 0 {
		return weatherFXNorm{}, fmt.Errorf("scene: weather emissive must be finite and >= 0, got %v", emissive)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultWeatherSeed
	}

	tiltRad := windTilt * math.Pi / 180.0
	var scrollUV [2]float64
	switch t {
	case WeatherTypeRainSheets:
		scrollUV = [2]float64{math.Sin(tiltRad) * 0.9, -2.8}
	case WeatherTypeSnowDrift:
		scrollUV = [2]float64{0.15 + math.Sin(tiltRad)*0.4, -0.45}
	case WeatherTypeSandstormDust:
		scrollUV = [2]float64{1.4 + math.Abs(math.Sin(tiltRad))*0.8, -0.15}
	case WeatherTypeFallingLeaves:
		scrollUV = [2]float64{0.45 + math.Sin(tiltRad)*0.5, -0.55}
	case WeatherTypeAshEmbers:
		scrollUV = [2]float64{0.2 + math.Sin(tiltRad)*0.45, 0.85}
	case WeatherTypeLightningBolt:
		scrollUV = [2]float64{0.0, -4.0}
	case WeatherTypeFogCards:
		scrollUV = [2]float64{0.18 + math.Sin(tiltRad)*0.15, 0.05}
	case WeatherTypeGodRays:
		scrollUV = [2]float64{0.05 + math.Sin(tiltRad)*0.08, -0.12}
	}

	return weatherFXNorm{
		weatherType: t,
		name:        name,
		radius:      radius,
		height:      height,
		density:     density,
		windTiltDeg: windTilt,
		colorHex:    colorHex,
		linRGB:      [3]float32{srgbUnitToLinear(cr), srgbUnitToLinear(cg), srgbUnitToLinear(cb)},
		srgb:        [3]float64{cr, cg, cb},
		emissive:    emissive,
		withTexture: spec.WithTexture,
		windColors:  spec.WindColors,
		seed:        seed,
		blendMode:   blendMode,
		scrollUV:    scrollUV,
		repeatUV:    repeatUV,
	}, nil
}

func weatherRNGUnit(r *vfxRNG) float64 {
	return 0.5 * (r.nextSigned() + 1.0)
}

// buildWeatherRainSheets generates nested concentric tilted cylindrical/cone rain curtains
// with continuous vertical scrolling UVs and smooth top/bottom vertex alpha fade.
func buildWeatherRainSheets(norm weatherFXNorm) weatherGeo {
	layers := sceneproctex.ClampInt(int(math.Round(3.0*norm.density)), 2, 8)
	const radialSegs = 28
	const heightSegs = 6
	tiltShear := math.Tan(norm.windTiltDeg * math.Pi / 180.0)
	rng := vfxPRNG(norm.seed ^ 0x11a2b3c4)

	var geo weatherGeo
	geo.elements = layers

	for l := 0; l < layers; l++ {
		frac := 0.0
		if layers > 1 {
			frac = float64(l) / float64(layers-1)
		}
		rTop := norm.radius * (0.32 + 0.68*frac)
		rBot := rTop * 1.08 // gentle cone flare so nested shells separate cleanly
		tileU := math.Max(2.0, math.Round(2.0*math.Pi*rTop/math.Max(1.5, norm.height*0.45)))
		tileV := math.Max(1.0, math.Round(norm.height/3.5))
		angleOffset := rng.nextSigned() * math.Pi
		layerAlpha := 0.88 - 0.28*frac

		base := uint32(len(geo.positions))
		stride := radialSegs + 1

		for iy := 0; iy <= heightSegs; iy++ {
			ty := float64(iy) / float64(heightSegs)
			y := ty * norm.height
			r := rBot + (rTop-rBot)*ty
			// Wind tilt shears horizontally along +X relative to mid-height.
			shearX := (y - norm.height*0.5) * tiltShear
			alpha := layerAlpha * smoothEndFade(ty, 0.14)
			vCoord := ty * tileV

			for ix := 0; ix <= radialSegs; ix++ {
				tx := float64(ix) / float64(radialSegs)
				theta := angleOffset + tx*2.0*math.Pi
				cosT, sinT := math.Cos(theta), math.Sin(theta)

				pos := math3d.Vec3{
					X: float32(r*cosT + shearX),
					Y: float32(y),
					Z: float32(r * sinT),
				}
				n := normalizeVec3(math3d.Vec3{X: float32(-cosT), Y: 0, Z: float32(-sinT)})
				uv := math3d.Vec2{X: float32(tx * tileU), Y: float32(vCoord)}
				col := math3d.Vec4{
					X: norm.linRGB[0],
					Y: norm.linRGB[1],
					Z: norm.linRGB[2],
					W: float32(vfxClamp01(alpha)),
				}

				geo.positions = append(geo.positions, pos)
				geo.normals = append(geo.normals, n)
				geo.uvs = append(geo.uvs, uv)
				geo.vcolors = append(geo.vcolors, col)
			}
		}

		for iy := 0; iy < heightSegs; iy++ {
			row0 := base + uint32(iy*stride)
			row1 := base + uint32((iy+1)*stride)
			for ix := 0; ix < radialSegs; ix++ {
				v00 := row0 + uint32(ix)
				v01 := row0 + uint32(ix+1)
				v10 := row1 + uint32(ix)
				v11 := row1 + uint32(ix+1)
				geo.indices = append(geo.indices, v00, v01, v11, v00, v11, v10)
			}
		}
	}
	return geo
}

// buildWeatherSnowDrift generates multi-depth layered drifting snowflake cards, with windColors
// each with its randomized shader phase in COLOR_0.B.
func buildWeatherSnowDrift(norm weatherFXNorm) weatherGeo {
	count := sceneproctex.ClampInt(int(math.Round(120.0*norm.density)), 24, 600)
	tiltRad := norm.windTiltDeg * math.Pi / 180.0
	rng := vfxPRNG(norm.seed ^ 0x22b3c4d5)

	var geo weatherGeo
	geo.elements = count
	const depthLayers = 4

	for i := 0; i < count; i++ {
		layer := i % depthLayers
		layerFrac := float64(layer) / float64(depthLayers-1)
		// Radial shell per depth layer.
		rMin := norm.radius * (0.12 + 0.22*float64(layer))
		rMax := norm.radius * (0.34 + 0.22*float64(layer))
		r := rMin + (rMax-rMin)*math.Sqrt(weatherRNGUnit(rng))
		theta := weatherRNGUnit(rng) * 2.0 * math.Pi
		y := weatherRNGUnit(rng) * norm.height
		shearX := (y - norm.height*0.5) * math.Tan(tiltRad) * 0.45

		cx := r*math.Cos(theta) + shearX
		cz := r * math.Sin(theta)
		center := math3d.Vec3{X: float32(cx), Y: float32(y), Z: float32(cz)}

		// Larger softer bokeh flakes in outer/near layers.
		halfSize := (0.045 + 0.055*weatherRNGUnit(rng)) * (0.85 + 0.3*layerFrac)
		yaw := weatherRNGUnit(rng) * 2.0 * math.Pi
		pitch := rng.nextSigned() * 0.35
		roll := weatherRNGUnit(rng) * 2.0 * math.Pi

		right, up, normal := rotatedBasis3D(yaw, pitch, roll)
		phase := float32(weatherRNGUnit(rng))
		lum := float32(0.82 + 0.18*weatherRNGUnit(rng))
		alpha := float32(vfxClamp01((0.92 - 0.35*layerFrac) * smoothEndFade(y/norm.height, 0.08)))
		col := math3d.Vec4{
			X: norm.linRGB[0] * lum,
			Y: norm.linRGB[1] * lum,
			Z: norm.linRGB[2] * lum,
			W: alpha,
		}
		if norm.windColors {
			// The randomized drift phase, for vertex-shader flutter and sway.
			col.Z = phase
		}
		appendOrientedQuad(&geo, center, right, up, normal, halfSize, halfSize, col)
	}
	return geo
}

// buildWeatherSandstormDust generates sweeping low-altitude layered desert dust veil ribbons
// with smooth edge-fade vertex alpha (COLOR_0.A = 0 along all borders).
func buildWeatherSandstormDust(norm weatherFXNorm) weatherGeo {
	ribbons := sceneproctex.ClampInt(int(math.Round(6.0*norm.density)), 3, 18)
	const segsU = 16
	const segsV = 4
	tiltRad := norm.windTiltDeg * math.Pi / 180.0
	rng := vfxPRNG(norm.seed ^ 0x33c4d5e6)

	var geo weatherGeo
	geo.elements = ribbons

	for i := 0; i < ribbons; i++ {
		frac := 0.0
		if ribbons > 1 {
			frac = float64(i) / float64(ribbons-1)
		}
		zBase := (frac*2.0 - 1.0) * norm.radius * 0.85
		yBase := norm.height * (0.05 + 0.35*weatherRNGUnit(rng))
		ribbonH := norm.height * (0.45 + 0.35*weatherRNGUnit(rng))
		ribbonLen := norm.radius * (1.7 + 0.5*weatherRNGUnit(rng))
		waveAmp := norm.radius * (0.08 + 0.08*weatherRNGUnit(rng))
		wavePhase := weatherRNGUnit(rng) * 2.0 * math.Pi
		yaw := rng.nextSigned() * 0.25
		cosY, sinY := math.Cos(yaw), math.Sin(yaw)
		peakAlpha := 0.65 + 0.18*weatherRNGUnit(rng)

		base := uint32(len(geo.positions))
		stride := segsU + 1

		for iv := 0; iv <= segsV; iv++ {
			v := float64(iv) / float64(segsV)
			y := yBase + v*ribbonH
			fadeV := smoothEndFade(v, 0.28)
			shearX := (y - yBase) * math.Tan(tiltRad) * 0.5

			for iu := 0; iu <= segsU; iu++ {
				u := float64(iu) / float64(segsU)
				lx := (u-0.5)*ribbonLen + shearX
				lz := zBase + math.Sin(u*2.0*math.Pi+wavePhase)*waveAmp
				wx := lx*cosY - lz*sinY
				wz := lx*sinY + lz*cosY

				fadeU := smoothEndFade(u, 0.22)
				alpha := peakAlpha * fadeU * fadeV
				pos := math3d.Vec3{X: float32(wx), Y: float32(y), Z: float32(wz)}
				n := normalizeVec3(math3d.Vec3{X: float32(-sinY), Y: 0.15, Z: float32(cosY)})
				uv := math3d.Vec2{X: float32(u * 2.0), Y: float32(v)}
				col := math3d.Vec4{
					X: norm.linRGB[0],
					Y: norm.linRGB[1],
					Z: norm.linRGB[2],
					W: float32(vfxClamp01(alpha)),
				}

				geo.positions = append(geo.positions, pos)
				geo.normals = append(geo.normals, n)
				geo.uvs = append(geo.uvs, uv)
				geo.vcolors = append(geo.vcolors, col)
			}
		}

		for iv := 0; iv < segsV; iv++ {
			row0 := base + uint32(iv*stride)
			row1 := base + uint32((iv+1)*stride)
			for iu := 0; iu < segsU; iu++ {
				v00 := row0 + uint32(iu)
				v01 := row0 + uint32(iu+1)
				v10 := row1 + uint32(iu)
				v11 := row1 + uint32(iu+1)
				geo.indices = append(geo.indices, v00, v01, v11, v00, v11, v10)
			}
		}
	}
	return geo
}

// buildWeatherFallingLeaves generates scattered fluttering leaf cards distributed through a
// cylindrical volume with per-leaf 3D tumble rotation and, with windColors, randomized phase in COLOR_0.B.
func buildWeatherFallingLeaves(norm weatherFXNorm) weatherGeo {
	count := sceneproctex.ClampInt(int(math.Round(90.0*norm.density)), 16, 480)
	tiltRad := norm.windTiltDeg * math.Pi / 180.0
	rng := vfxPRNG(norm.seed ^ 0x44d5e6f7)

	var geo weatherGeo
	geo.elements = count

	for i := 0; i < count; i++ {
		r := norm.radius * math.Sqrt(weatherRNGUnit(rng))
		theta := weatherRNGUnit(rng) * 2.0 * math.Pi
		y := (0.05 + 0.92*weatherRNGUnit(rng)) * norm.height
		shearX := (y - norm.height*0.5) * math.Tan(tiltRad) * 0.4

		center := math3d.Vec3{
			X: float32(r*math.Cos(theta) + shearX),
			Y: float32(y),
			Z: float32(r * math.Sin(theta)),
		}

		// Per-leaf 3D tumble orientation.
		yaw := weatherRNGUnit(rng) * 2.0 * math.Pi
		pitch := rng.nextSigned() * math.Pi * 0.45
		roll := weatherRNGUnit(rng) * 2.0 * math.Pi
		right, up, normal := rotatedBasis3D(yaw, pitch, roll)

		halfW := 0.06 + 0.05*weatherRNGUnit(rng)
		halfL := halfW * (1.45 + 0.35*weatherRNGUnit(rng))
		camber := halfW * 0.22 // slight 3D fold along midrib

		// Slight autumn hue shift per leaf and, on request, its randomized phase in B.
		warmth := float32(0.78 + 0.22*weatherRNGUnit(rng))
		phase := float32(weatherRNGUnit(rng))
		col := math3d.Vec4{
			X: norm.linRGB[0] * warmth,
			Y: norm.linRGB[1] * (0.7 + 0.3*weatherRNGUnitFloat32(rng)),
			Z: norm.linRGB[2] * warmth,
			W: 1.0,
		}
		if norm.windColors {
			col.Z = phase
		}

		// 6-vertex cambered leaf card (left edge, raised midrib spine, right edge).
		base := uint32(len(geo.positions))
		spineOff := scaleVec3(normal, float32(camber))
		pBL := addVec3(center, addVec3(scaleVec3(right, float32(-halfW)), scaleVec3(up, float32(-halfL))))
		pBM := addVec3(addVec3(center, spineOff), scaleVec3(up, float32(-halfL)))
		pBR := addVec3(center, addVec3(scaleVec3(right, float32(halfW)), scaleVec3(up, float32(-halfL))))
		pTL := addVec3(center, addVec3(scaleVec3(right, float32(-halfW)), scaleVec3(up, float32(halfL))))
		pTM := addVec3(addVec3(center, spineOff), scaleVec3(up, float32(halfL)))
		pTR := addVec3(center, addVec3(scaleVec3(right, float32(halfW)), scaleVec3(up, float32(halfL))))

		pts := [6]math3d.Vec3{pBL, pBM, pBR, pTL, pTM, pTR}
		uvs := [6]math3d.Vec2{
			{X: 0, Y: 0}, {X: 0.5, Y: 0}, {X: 1, Y: 0},
			{X: 0, Y: 1}, {X: 0.5, Y: 1}, {X: 1, Y: 1},
		}
		for k := 0; k < 6; k++ {
			geo.positions = append(geo.positions, pts[k])
			geo.normals = append(geo.normals, normal)
			geo.uvs = append(geo.uvs, uvs[k])
			geo.vcolors = append(geo.vcolors, col)
		}
		geo.indices = append(geo.indices,
			base+0, base+1, base+4, base+0, base+4, base+3,
			base+1, base+2, base+5, base+1, base+5, base+4,
		)
	}
	return geo
}

func weatherRNGUnitFloat32(r *vfxRNG) float32 {
	return float32(weatherRNGUnit(r))
}

// buildWeatherAshEmbers generates rising volcanic/battlefield glowing ember and ash cards
// with bright orange emissive cores.
func buildWeatherAshEmbers(norm weatherFXNorm) weatherGeo {
	count := sceneproctex.ClampInt(int(math.Round(110.0*norm.density)), 20, 500)
	tiltRad := norm.windTiltDeg * math.Pi / 180.0
	rng := vfxPRNG(norm.seed ^ 0x55e6f708)

	var geo weatherGeo
	geo.elements = count

	for i := 0; i < count; i++ {
		r := norm.radius * math.Sqrt(weatherRNGUnit(rng))
		theta := weatherRNGUnit(rng) * 2.0 * math.Pi
		ty := weatherRNGUnit(rng)
		y := ty * norm.height
		// Upward rising drift biased by wind tilt.
		shearX := y * math.Tan(tiltRad) * 0.45

		center := math3d.Vec3{
			X: float32(r*math.Cos(theta) + shearX),
			Y: float32(y),
			Z: float32(r * math.Sin(theta)),
		}

		isEmber := weatherRNGUnit(rng) < 0.65
		yaw := weatherRNGUnit(rng) * 2.0 * math.Pi
		pitch := rng.nextSigned() * 0.35
		roll := tiltRad*0.5 + rng.nextSigned()*0.3
		right, up, normal := rotatedBasis3D(yaw, pitch, roll)

		var halfW, halfH float64
		var col math3d.Vec4
		heightFade := smoothEndFade(ty, 0.1)
		if isEmber {
			halfW = 0.03 + 0.035*weatherRNGUnit(rng)
			halfH = halfW * (1.3 + 0.7*weatherRNGUnit(rng))
			heat := float32(0.75 + 0.25*weatherRNGUnit(rng))
			col = math3d.Vec4{
				X: norm.linRGB[0] * heat,
				Y: norm.linRGB[1] * heat,
				Z: norm.linRGB[2] * heat,
				W: float32(vfxClamp01((0.8 + 0.2*weatherRNGUnit(rng)) * heightFade)),
			}
		} else {
			halfW = 0.045 + 0.055*weatherRNGUnit(rng)
			halfH = halfW * (0.9 + 0.4*weatherRNGUnit(rng))
			ash := float32(0.18 + 0.16*weatherRNGUnit(rng))
			col = math3d.Vec4{
				X: ash,
				Y: ash * 0.9,
				Z: ash * 0.85,
				W: float32(vfxClamp01((0.55 + 0.3*weatherRNGUnit(rng)) * heightFade)),
			}
		}
		appendOrientedQuad(&geo, center, right, up, normal, halfW, halfH, col)
	}
	return geo
}

// buildWeatherLightningBolt generates a recursive midpoint-displaced jagged 3D branching
// lightning bolt mesh with a tapered main trunk, secondary forks, and crossed 3D ribbons.
func buildWeatherLightningBolt(norm weatherFXNorm) weatherGeo {
	rng := vfxPRNG(norm.seed ^ 0x66f70819)
	tiltShear := math.Tan(norm.windTiltDeg * math.Pi / 180.0)

	top := math3d.Vec3{X: 0, Y: float32(norm.height), Z: 0}
	bottom := math3d.Vec3{X: float32(norm.height * tiltShear * 0.5), Y: 0, Z: 0}

	// Recursive midpoint-displaced main trunk (depth 4 -> 16 segments).
	trunkJitter := norm.radius * 0.42
	trunkPts := subdivideLightningPolyline(top, bottom, 4, trunkJitter, rng)

	var geo weatherGeo
	trunkBaseW := math.Max(0.05, norm.radius*0.095)
	appendLightningRibbon(&geo, trunkPts, trunkBaseW, trunkBaseW*0.32, 1.0, 0.85, norm.linRGB)
	geo.elements = 1

	// Secondary forks branching off interior trunk nodes.
	numForks := sceneproctex.ClampInt(int(math.Round(4.0*norm.density)), 2, 12)
	for f := 0; f < numForks; f++ {
		// Distribute fork roots evenly along 18%..78% of the trunk.
		frac := 0.18 + 0.60*(float64(f)+0.5)/float64(numForks)
		rootIdx := sceneproctex.ClampInt(int(math.Round(frac*float64(len(trunkPts)-1))), 1, len(trunkPts)-2)
		rootPt := trunkPts[rootIdx]

		// Branch direction fans outward around the trunk and downward.
		azim := (float64(f)*2.399963229728653 + rng.nextSigned()*0.45) // golden-angle spread
		dropFrac := 0.22 + 0.32*weatherRNGUnit(rng)
		reach := norm.radius * (0.45 + 0.55*weatherRNGUnit(rng))
		endY := math.Max(0.05*norm.height, float64(rootPt.Y)-norm.height*dropFrac)
		endPt := math3d.Vec3{
			X: rootPt.X + float32(math.Cos(azim)*reach),
			Y: float32(endY),
			Z: rootPt.Z + float32(math.Sin(azim)*reach),
		}

		forkPts := subdivideLightningPolyline(rootPt, endPt, 3, reach*0.32, rng)
		forkW := trunkBaseW * (0.55 - 0.15*frac)
		appendLightningRibbon(&geo, forkPts, forkW, forkW*0.14, 0.9, 0.18, norm.linRGB)
		geo.branches++
		geo.elements++

		// Add a tertiary twig off alternate forks for richer silhouette when density >= 0.8.
		if norm.density >= 0.8 && f%2 == 0 && len(forkPts) >= 4 {
			twigRoot := forkPts[len(forkPts)/2]
			twigAzim := azim + (0.6+0.5*weatherRNGUnit(rng))*float64(signFromBit(f))
			twigReach := reach * 0.48
			twigEndY := math.Max(0.02*norm.height, float64(twigRoot.Y)-norm.height*0.14)
			twigEnd := math3d.Vec3{
				X: twigRoot.X + float32(math.Cos(twigAzim)*twigReach),
				Y: float32(twigEndY),
				Z: twigRoot.Z + float32(math.Sin(twigAzim)*twigReach),
			}
			twigPts := subdivideLightningPolyline(twigRoot, twigEnd, 2, twigReach*0.28, rng)
			appendLightningRibbon(&geo, twigPts, forkW*0.45, forkW*0.08, 0.72, 0.1, norm.linRGB)
			geo.branches++
			geo.elements++
		}
	}
	return geo
}

func signFromBit(i int) int {
	if i%2 == 0 {
		return 1
	}
	return -1
}

// subdivideLightningPolyline recursively displaces segment midpoints in 3D perpendicular to
// the segment direction, producing deterministic jagged lightning polylines.
func subdivideLightningPolyline(p0, p1 math3d.Vec3, depth int, jitter float64, rng *vfxRNG) []math3d.Vec3 {
	if depth <= 0 {
		return []math3d.Vec3{p0, p1}
	}
	mid := lerpVec3(p0, p1, 0.5)
	dir := normalizeVec3(subVec3(p1, p0))
	ref := math3d.Vec3{X: 1, Y: 0, Z: 0}
	if math.Abs(float64(dotVec3(dir, ref))) > 0.9 {
		ref = math3d.Vec3{X: 0, Y: 0, Z: 1}
	}
	uAxis := normalizeVec3(crossVec3(dir, ref))
	vAxis := normalizeVec3(crossVec3(dir, uAxis))

	dx := float32(rng.nextSigned() * jitter)
	dz := float32(rng.nextSigned() * jitter)
	mid = addVec3(mid, addVec3(scaleVec3(uAxis, dx), scaleVec3(vAxis, dz)))

	left := subdivideLightningPolyline(p0, mid, depth-1, jitter*0.55, rng)
	right := subdivideLightningPolyline(mid, p1, depth-1, jitter*0.55, rng)
	return append(left[:len(left)-1], right...)
}

// appendLightningRibbon emits two orthogonal crossed ribbon strips along a 3D polyline
// with tapered width and emissive-core vertex colors.
func appendLightningRibbon(geo *weatherGeo, pts []math3d.Vec3, startW, endW, startA, endA float64, linRGB [3]float32) {
	if len(pts) < 2 {
		return
	}
	nPts := len(pts)
	// Build two perpendicular ribbons (plane 0 and plane 1 rotated 90 deg around tangent).
	for plane := 0; plane < 2; plane++ {
		base := uint32(len(geo.positions))
		for i := 0; i < nPts; i++ {
			t := float64(i) / float64(nPts-1)
			var tangent math3d.Vec3
			switch {
			case i == 0:
				tangent = normalizeVec3(subVec3(pts[1], pts[0]))
			case i == nPts-1:
				tangent = normalizeVec3(subVec3(pts[nPts-1], pts[nPts-2]))
			default:
				tangent = normalizeVec3(subVec3(pts[i+1], pts[i-1]))
			}

			ref := math3d.Vec3{X: 0, Y: 0, Z: 1}
			if math.Abs(float64(dotVec3(tangent, ref))) > 0.9 {
				ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
			}
			side0 := normalizeVec3(crossVec3(tangent, ref))
			side1 := normalizeVec3(crossVec3(tangent, side0))
			side := side0
			normal := side1
			if plane == 1 {
				side = side1
				normal = scaleVec3(side0, -1)
			}

			hw := float32(startW + (endW-startW)*t)
			a := float32(vfxClamp01(startA + (endA-startA)*t))
			col := math3d.Vec4{X: linRGB[0], Y: linRGB[1], Z: linRGB[2], W: a}

			pL := addVec3(pts[i], scaleVec3(side, -hw))
			pR := addVec3(pts[i], scaleVec3(side, hw))
			geo.positions = append(geo.positions, pL, pR)
			geo.normals = append(geo.normals, normal, normal)
			geo.uvs = append(geo.uvs,
				math3d.Vec2{X: 0, Y: float32(t)},
				math3d.Vec2{X: 1, Y: float32(t)},
			)
			geo.vcolors = append(geo.vcolors, col, col)
		}
		for i := 0; i < nPts-1; i++ {
			r0 := base + uint32(i*2)
			r1 := base + uint32((i+1)*2)
			geo.indices = append(geo.indices, r0, r0+1, r1+1, r0, r1+1, r1)
		}
	}
}

// buildWeatherFogCards generates stacked soft ground-hugging atmospheric mist/fog billboard
// planes subdivided into grids so vertex alpha COLOR_0.A fades radially to 0 at every card border.
func buildWeatherFogCards(norm weatherFXNorm) weatherGeo {
	layers := sceneproctex.ClampInt(int(math.Round(8.0*norm.density)), 3, 24)
	const grid = 4 // 5x5 vertices per card -> smooth radial edge-fade
	rng := vfxPRNG(norm.seed ^ 0x7708192a)

	var geo weatherGeo
	geo.elements = layers

	for i := 0; i < layers; i++ {
		frac := 0.0
		if layers > 1 {
			frac = float64(i) / float64(layers-1)
		}
		// Ground-hugging elevation from near 0 up to H.
		y := norm.height * (0.06 + 0.88*frac)
		offsetR := norm.radius * 0.35 * math.Sqrt(weatherRNGUnit(rng))
		offsetAng := weatherRNGUnit(rng) * 2.0 * math.Pi
		cx := offsetR * math.Cos(offsetAng)
		cz := offsetR * math.Sin(offsetAng)

		cardRadius := norm.radius * (0.62 + 0.32*weatherRNGUnit(rng))
		yaw := weatherRNGUnit(rng) * 2.0 * math.Pi
		pitch := rng.nextSigned() * 0.14 // gentle ground-hugging tilt
		roll := rng.nextSigned() * 0.14
		// Horizontal card basis (local X, Z lie in XZ plane, normal points +Y).
		right, forward, normal := rotatedHorizontalBasis3D(yaw, pitch, roll)
		peakAlpha := 0.82 - 0.25*frac

		base := uint32(len(geo.positions))
		stride := grid + 1

		for iv := 0; iv <= grid; iv++ {
			v := float64(iv) / float64(grid)
			ny := v*2.0 - 1.0
			for iu := 0; iu <= grid; iu++ {
				u := float64(iu) / float64(grid)
				nx := u*2.0 - 1.0

				// Radial edge-fade: strictly 0 on outer border (max(|nx|,|ny|)==1 or r>=1), peak at center.
				r := math.Hypot(nx, ny)
				radial := 1.0 - vfxSmoothstep(0.18, 1.0, r)
				edgeBox := (1.0 - vfxSmoothstep(0.85, 1.0, math.Abs(nx))) * (1.0 - vfxSmoothstep(0.85, 1.0, math.Abs(ny)))
				alpha := peakAlpha * radial * edgeBox

				pos := math3d.Vec3{X: float32(cx), Y: float32(y), Z: float32(cz)}
				pos = addVec3(pos, scaleVec3(right, float32(nx*cardRadius)))
				pos = addVec3(pos, scaleVec3(forward, float32(ny*cardRadius)))

				geo.positions = append(geo.positions, pos)
				geo.normals = append(geo.normals, normal)
				geo.uvs = append(geo.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
				geo.vcolors = append(geo.vcolors, math3d.Vec4{
					X: norm.linRGB[0],
					Y: norm.linRGB[1],
					Z: norm.linRGB[2],
					W: float32(vfxClamp01(alpha)),
				})
			}
		}

		for iv := 0; iv < grid; iv++ {
			row0 := base + uint32(iv*stride)
			row1 := base + uint32((iv+1)*stride)
			for iu := 0; iu < grid; iu++ {
				v00 := row0 + uint32(iu)
				v01 := row0 + uint32(iu+1)
				v10 := row1 + uint32(iu)
				v11 := row1 + uint32(iu+1)
				geo.indices = append(geo.indices, v00, v01, v11, v00, v11, v10)
			}
		}
	}
	return geo
}

// buildWeatherGodRays generates angled volumetric light-shaft cones and crossed-planes
// fading smoothly in COLOR_0.A from source at top (A = 0.8) down to ground (A = 0.0).
func buildWeatherGodRays(norm weatherFXNorm) weatherGeo {
	shafts := sceneproctex.ClampInt(int(math.Round(5.0*norm.density)), 2, 16)
	const coneSegs = 16
	const heightSegs = 6
	tiltShear := math.Tan(norm.windTiltDeg * math.Pi / 180.0)
	rng := vfxPRNG(norm.seed ^ 0x88192a3b)

	var geo weatherGeo
	geo.elements = shafts

	for s := 0; s < shafts; s++ {
		var ox, oz float64
		if s > 0 {
			r := norm.radius * 0.65 * math.Sqrt(float64(s)/float64(shafts))
			ang := float64(s)*2.399963229728653 + rng.nextSigned()*0.2
			ox = r * math.Cos(ang)
			oz = r * math.Sin(ang)
		}
		topR := norm.radius * (0.12 + 0.08*weatherRNGUnit(rng))
		botR := topR * (2.2 + 0.6*weatherRNGUnit(rng))

		// Outer tapered volumetric cone.
		base := uint32(len(geo.positions))
		stride := coneSegs + 1
		for iy := 0; iy <= heightSegs; iy++ {
			ty := float64(iy) / float64(heightSegs) // 0 at ground, 1 at source top
			y := ty * norm.height
			r := botR + (topR-botR)*ty
			// Shift shaft horizontally along wind-tilt direction as light travels downward.
			shiftX := (norm.height - y) * tiltShear
			// Smooth alpha fade: 0.8 at source (ty=1) -> 0.0 at ground (ty=0).
			alpha := 0.8 * math.Pow(ty, 1.2)

			for ix := 0; ix <= coneSegs; ix++ {
				tx := float64(ix) / float64(coneSegs)
				theta := tx * 2.0 * math.Pi
				cosT, sinT := math.Cos(theta), math.Sin(theta)

				pos := math3d.Vec3{
					X: float32(ox + shiftX + r*cosT),
					Y: float32(y),
					Z: float32(oz + r*sinT),
				}
				n := normalizeVec3(math3d.Vec3{X: float32(cosT), Y: 0.15, Z: float32(sinT)})
				uv := math3d.Vec2{X: float32(tx), Y: float32(1.0 - ty)}
				col := math3d.Vec4{
					X: norm.linRGB[0],
					Y: norm.linRGB[1],
					Z: norm.linRGB[2],
					W: float32(vfxClamp01(alpha)),
				}
				geo.positions = append(geo.positions, pos)
				geo.normals = append(geo.normals, n)
				geo.uvs = append(geo.uvs, uv)
				geo.vcolors = append(geo.vcolors, col)
			}
		}
		for iy := 0; iy < heightSegs; iy++ {
			row0 := base + uint32(iy*stride)
			row1 := base + uint32((iy+1)*stride)
			for ix := 0; ix < coneSegs; ix++ {
				v00 := row0 + uint32(ix)
				v01 := row0 + uint32(ix+1)
				v10 := row1 + uint32(ix)
				v11 := row1 + uint32(ix+1)
				geo.indices = append(geo.indices, v00, v01, v11, v00, v11, v10)
			}
		}

		// Inner crossed planes so shaft remains luminous from steep grazing angles.
		for p := 0; p < 2; p++ {
			ang := float64(p) * math.Pi * 0.5
			cosA, sinA := math.Cos(ang), math.Sin(ang)
			normal := normalizeVec3(math3d.Vec3{X: float32(-sinA), Y: 0, Z: float32(cosA)})
			pBase := uint32(len(geo.positions))
			for iy := 0; iy <= heightSegs; iy++ {
				ty := float64(iy) / float64(heightSegs)
				y := ty * norm.height
				hw := (botR + (topR-botR)*ty) * 0.85
				shiftX := (norm.height - y) * tiltShear
				alpha := 0.8 * math.Pow(ty, 1.2)
				col := math3d.Vec4{
					X: norm.linRGB[0],
					Y: norm.linRGB[1],
					Z: norm.linRGB[2],
					W: float32(vfxClamp01(alpha)),
				}
				pL := math3d.Vec3{X: float32(ox + shiftX - hw*cosA), Y: float32(y), Z: float32(oz - hw*sinA)}
				pR := math3d.Vec3{X: float32(ox + shiftX + hw*cosA), Y: float32(y), Z: float32(oz + hw*sinA)}
				geo.positions = append(geo.positions, pL, pR)
				geo.normals = append(geo.normals, normal, normal)
				geo.uvs = append(geo.uvs,
					math3d.Vec2{X: 0, Y: float32(1.0 - ty)},
					math3d.Vec2{X: 1, Y: float32(1.0 - ty)},
				)
				geo.vcolors = append(geo.vcolors, col, col)
			}
			for iy := 0; iy < heightSegs; iy++ {
				r0 := pBase + uint32(iy*2)
				r1 := pBase + uint32((iy+1)*2)
				geo.indices = append(geo.indices, r0, r0+1, r1+1, r0, r1+1, r1)
			}
		}
	}
	return geo
}

func appendOrientedQuad(geo *weatherGeo, center, right, up, normal math3d.Vec3, halfW, halfH float64, col math3d.Vec4) {
	base := uint32(len(geo.positions))
	rW := scaleVec3(right, float32(halfW))
	uH := scaleVec3(up, float32(halfH))
	p00 := subVec3(subVec3(center, rW), uH)
	p10 := subVec3(addVec3(center, rW), uH)
	p11 := addVec3(addVec3(center, rW), uH)
	p01 := addVec3(subVec3(center, rW), uH)

	geo.positions = append(geo.positions, p00, p10, p11, p01)
	geo.normals = append(geo.normals, normal, normal, normal, normal)
	geo.uvs = append(geo.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	geo.vcolors = append(geo.vcolors, col, col, col, col)
	geo.indices = append(geo.indices, base+0, base+1, base+2, base+0, base+2, base+3)
}

// rotatedBasis3D returns orthonormal (right, up, normal) rotated by yaw (Y), pitch (X), roll (Z).
func rotatedBasis3D(yaw, pitch, roll float64) (right, up, normal math3d.Vec3) {
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cr, sr := math.Cos(roll), math.Sin(roll)

	// R = Ry(yaw) * Rx(pitch) * Rz(roll)
	rx := cy*cr + sy*sp*sr
	ry := cp * sr
	rz := -sy*cr + cy*sp*sr

	ux := -cy*sr + sy*sp*cr
	uy := cp * cr
	uz := sy*sr + cy*sp*cr

	nx := sy * cp
	ny := -sp
	nz := cy * cp

	return normalizeVec3(math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rz)}),
		normalizeVec3(math3d.Vec3{X: float32(ux), Y: float32(uy), Z: float32(uz)}),
		normalizeVec3(math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
}

// rotatedHorizontalBasis3D returns orthonormal (right, forward, normal) for a ground-hugging XZ card.
func rotatedHorizontalBasis3D(yaw, pitch, roll float64) (right, forward, normal math3d.Vec3) {
	r, u, n := rotatedBasis3D(yaw, pitch, roll)
	// Swap so card lies in (right, normal) with up as the card's vertical normal.
	return r, n, u
}
