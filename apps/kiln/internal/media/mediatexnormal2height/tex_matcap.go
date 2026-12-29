package mediatexnormal2height

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	// DefaultTexMatcapSize is the default square resolution of a synthesized MatCap texture.
	DefaultTexMatcapSize = 256
	// MinTexMatcapSize is the smallest allowed MatCap resolution.
	MinTexMatcapSize = 32
	// MaxTexMatcapSize is the largest allowed MatCap resolution.
	MaxTexMatcapSize = 2048

	// DefaultTexMatcapPreset is the default MatCap shading preset.
	DefaultTexMatcapPreset = "studio-clay"
	// DefaultTexMatcapKeyAzimuth is the default key light azimuth in degrees.
	DefaultTexMatcapKeyAzimuth = -35.0
	// DefaultTexMatcapKeyElevation is the default key light elevation in degrees.
	DefaultTexMatcapKeyElevation = 45.0

	// MinTexMatcapRoughness is the minimum allowed roughness override.
	MinTexMatcapRoughness = 0.02
	// MaxTexMatcapRoughness is the maximum allowed roughness override.
	MaxTexMatcapRoughness = 1.0
	// MinTexMatcapMetallic is the minimum allowed metallic override.
	MinTexMatcapMetallic = 0.0
	// MaxTexMatcapMetallic is the maximum allowed metallic override.
	MaxTexMatcapMetallic = 1.0
	// MinTexMatcapRimStrength is the minimum allowed Fresnel rim strength override.
	MinTexMatcapRimStrength = 0.0
	// MaxTexMatcapRimStrength is the maximum allowed Fresnel rim strength override.
	MaxTexMatcapRimStrength = 2.0
	// MinTexMatcapToonSteps is the minimum non-zero cel-shading band count.
	MinTexMatcapToonSteps = 2
	// MaxTexMatcapToonSteps is the maximum cel-shading band count.
	MaxTexMatcapToonSteps = 8
)

// TexMatcapOptions configures spherical MatCap texture synthesis.
type TexMatcapOptions struct {
	Size         int
	Preset       string
	BaseColor    string
	RimColor     string
	RimStrength  float64
	Roughness    float64
	Metallic     float64
	KeyAzimuth   float64
	KeyElevation float64
	ToonSteps    int
}

// DefaultTexMatcapOptions returns the default MatCap synthesis options.
func DefaultTexMatcapOptions() TexMatcapOptions {
	return TexMatcapOptions{
		Size:         DefaultTexMatcapSize,
		Preset:       DefaultTexMatcapPreset,
		RimStrength:  -1,
		Roughness:    -1,
		Metallic:     -1,
		KeyAzimuth:   DefaultTexMatcapKeyAzimuth,
		KeyElevation: DefaultTexMatcapKeyElevation,
		ToonSteps:    0,
	}
}

// TexMatcapReport summarizes a synthesized MatCap texture.
type TexMatcapReport struct {
	Output      string  `json:"output,omitempty"`
	Size        int     `json:"size"`
	Preset      string  `json:"preset"`
	Roughness   float64 `json:"roughness"`
	Metallic    float64 `json:"metallic"`
	RimStrength float64 `json:"rimStrength"`
	ToonSteps   int     `json:"toonSteps"`
	MeanLuma    float64 `json:"meanLuma"`
	PeakLuma    float64 `json:"peakLuma"`
}

type tmcpRGB struct {
	r, g, b float64
}

type tmcpVec3 struct {
	x, y, z float64
}

type tmcpPresetSpec struct {
	name        string
	baseHex     string
	rimHex      string
	fillHex     string
	keyHex      string
	ambientHex  string
	roughness   float64
	metallic    float64
	rimStrength float64
	rimPower    float64
	wrapDiffuse float64
	subsurface  float64
	toonSteps   int
	iridescence float64
	envStrength float64
	specBoost   float64
	isNormal    bool
}

var tmcpPresets = []tmcpPresetSpec{
	{
		name:        "studio-clay",
		baseHex:     "#B85D43",
		rimHex:      "#E0D4CA",
		fillHex:     "#708AA8",
		keyHex:      "#FFF2E2",
		ambientHex:  "#2C2320",
		roughness:   0.62,
		metallic:    0.0,
		rimStrength: 0.35,
		rimPower:    3.0,
		wrapDiffuse: 0.18,
		subsurface:  0.08,
		toonSteps:   0,
		envStrength: 0.18,
		specBoost:   0.55,
	},
	{
		name:        "studio-chrome",
		baseHex:     "#DCE2E8",
		rimHex:      "#F0F6FC",
		fillHex:     "#A8C0DC",
		keyHex:      "#FFFFFF",
		ambientHex:  "#262E38",
		roughness:   0.08,
		metallic:    1.0,
		rimStrength: 0.65,
		rimPower:    2.6,
		wrapDiffuse: 0.0,
		subsurface:  0.0,
		toonSteps:   0,
		envStrength: 1.15,
		specBoost:   1.25,
	},
	{
		name:        "studio-gold",
		baseHex:     "#E6B442",
		rimHex:      "#FFE9A3",
		fillHex:     "#A67B38",
		keyHex:      "#FFF6DC",
		ambientHex:  "#33240C",
		roughness:   0.22,
		metallic:    0.95,
		rimStrength: 0.55,
		rimPower:    2.8,
		wrapDiffuse: 0.04,
		subsurface:  0.0,
		toonSteps:   0,
		envStrength: 1.0,
		specBoost:   1.15,
	},
	{
		name:        "toon",
		baseHex:     "#D97A5C",
		rimHex:      "#FFF2D6",
		fillHex:     "#6A7FA8",
		keyHex:      "#FFF8EB",
		ambientHex:  "#33293A",
		roughness:   0.35,
		metallic:    0.0,
		rimStrength: 0.85,
		rimPower:    2.4,
		wrapDiffuse: 0.05,
		subsurface:  0.0,
		toonSteps:   3,
		envStrength: 0.15,
		specBoost:   0.85,
	},
	{
		name:        "studio-jade",
		baseHex:     "#248F64",
		rimHex:      "#8CF5C2",
		fillHex:     "#3F9480",
		keyHex:      "#ECFFF5",
		ambientHex:  "#103024",
		roughness:   0.24,
		metallic:    0.0,
		rimStrength: 0.95,
		rimPower:    2.2,
		wrapDiffuse: 0.55,
		subsurface:  0.42,
		toonSteps:   0,
		envStrength: 0.40,
		specBoost:   1.05,
	},
	{
		name:        "pearl",
		baseHex:     "#E8E2DC",
		rimHex:      "#CBE2FF",
		fillHex:     "#B8C4DE",
		keyHex:      "#FFFDF8",
		ambientHex:  "#3A3640",
		roughness:   0.18,
		metallic:    0.25,
		rimStrength: 0.80,
		rimPower:    2.3,
		wrapDiffuse: 0.22,
		subsurface:  0.12,
		toonSteps:   0,
		iridescence: 0.55,
		envStrength: 0.65,
		specBoost:   1.10,
	},
	{
		name:        "normal",
		baseHex:     "#8080FF",
		rimHex:      "#8080FF",
		fillHex:     "#8080FF",
		keyHex:      "#FFFFFF",
		ambientHex:  "#000000",
		roughness:   0.5,
		metallic:    0.0,
		rimStrength: 0.0,
		rimPower:    2.5,
		toonSteps:   0,
		isNormal:    true,
	},
}

// ListTexMatcapPresets returns all supported MatCap preset names in canonical order.
func ListTexMatcapPresets() []string {
	out := make([]string, len(tmcpPresets))
	for i, p := range tmcpPresets {
		out[i] = p.name
	}
	return out
}

// ParseTexMatcapPreset validates and normalizes a MatCap preset name.
func ParseTexMatcapPreset(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	for _, spec := range tmcpPresets {
		if spec.name == p {
			return spec.name, nil
		}
	}
	return "", fmt.Errorf("unknown gen tex shader matcap finish %q (want %s)", raw, strings.Join(ListTexMatcapPresets(), ", "))
}

func tmcpLookupPreset(name string) (tmcpPresetSpec, error) {
	if strings.TrimSpace(name) == "" {
		name = DefaultTexMatcapPreset
	}
	p := strings.ToLower(strings.TrimSpace(name))
	for _, spec := range tmcpPresets {
		if spec.name == p {
			return spec, nil
		}
	}
	return tmcpPresetSpec{}, fmt.Errorf("unknown gen tex shader matcap finish %q (want %s)", name, strings.Join(ListTexMatcapPresets(), ", "))
}

// TexMatcap synthesizes an opaque square spherical MatCap texture.
func TexMatcap(opts TexMatcapOptions) (*image.NRGBA, TexMatcapReport, error) {
	if opts.Size < MinTexMatcapSize || opts.Size > MaxTexMatcapSize {
		return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: size must be between %d and %d, got %d", MinTexMatcapSize, MaxTexMatcapSize, opts.Size)
	}
	spec, err := tmcpLookupPreset(opts.Preset)
	if err != nil {
		return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: %w", err)
	}
	if math.IsNaN(opts.KeyAzimuth) || math.IsInf(opts.KeyAzimuth, 0) {
		return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: key-azimuth must be finite, got %v", opts.KeyAzimuth)
	}
	if math.IsNaN(opts.KeyElevation) || math.IsInf(opts.KeyElevation, 0) {
		return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: key-elevation must be finite, got %v", opts.KeyElevation)
	}

	roughness := spec.roughness
	if opts.Roughness != -1 {
		if math.IsNaN(opts.Roughness) || math.IsInf(opts.Roughness, 0) || opts.Roughness < MinTexMatcapRoughness || opts.Roughness > MaxTexMatcapRoughness {
			return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: roughness must be -1 or in [%g, %g], got %v", MinTexMatcapRoughness, MaxTexMatcapRoughness, opts.Roughness)
		}
		roughness = opts.Roughness
	}

	metallic := spec.metallic
	if opts.Metallic != -1 {
		if math.IsNaN(opts.Metallic) || math.IsInf(opts.Metallic, 0) || opts.Metallic < MinTexMatcapMetallic || opts.Metallic > MaxTexMatcapMetallic {
			return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: metallic must be -1 or in [%g, %g], got %v", MinTexMatcapMetallic, MaxTexMatcapMetallic, opts.Metallic)
		}
		metallic = opts.Metallic
	}

	rimStrength := spec.rimStrength
	if opts.RimStrength != -1 {
		if math.IsNaN(opts.RimStrength) || math.IsInf(opts.RimStrength, 0) || opts.RimStrength < MinTexMatcapRimStrength || opts.RimStrength > MaxTexMatcapRimStrength {
			return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: rim-strength must be -1 or in [%g, %g], got %v", MinTexMatcapRimStrength, MaxTexMatcapRimStrength, opts.RimStrength)
		}
		rimStrength = opts.RimStrength
	}

	toonSteps := spec.toonSteps
	if opts.ToonSteps != 0 {
		if opts.ToonSteps < MinTexMatcapToonSteps || opts.ToonSteps > MaxTexMatcapToonSteps {
			return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: toon-steps must be 0 or in [%d, %d], got %d", MinTexMatcapToonSteps, MaxTexMatcapToonSteps, opts.ToonSteps)
		}
		toonSteps = opts.ToonSteps
	}

	baseHex := spec.baseHex
	if strings.TrimSpace(opts.BaseColor) != "" {
		baseHex = opts.BaseColor
	}
	baseColor, err := tmcpParseHexLinear(baseHex)
	if err != nil {
		return nil, TexMatcapReport{}, diag.Usagef("-base-color: %v", err)
	}

	rimHex := spec.rimHex
	if strings.TrimSpace(opts.RimColor) != "" {
		rimHex = opts.RimColor
	}
	rimColor, err := tmcpParseHexLinear(rimHex)
	if err != nil {
		return nil, TexMatcapReport{}, diag.Usagef("-rim-color: %v", err)
	}

	fillColor, err := tmcpParseHexLinear(spec.fillHex)
	if err != nil {
		return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: fill color: %w", err)
	}
	keyColor, err := tmcpParseHexLinear(spec.keyHex)
	if err != nil {
		return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: key color: %w", err)
	}
	ambientColor, err := tmcpParseHexLinear(spec.ambientHex)
	if err != nil {
		return nil, TexMatcapReport{}, fmt.Errorf("gen tex shader: ambient color: %w", err)
	}

	keyDir := tmcpDirectionFromAngles(opts.KeyAzimuth, opts.KeyElevation)
	fillDir := tmcpNormalize(tmcpVec3{x: -keyDir.x*0.8 + 0.25, y: -0.25, z: 0.65})
	viewDir := tmcpVec3{x: 0, y: 0, z: 1}
	halfDir := tmcpNormalize(tmcpVec3{x: keyDir.x + viewDir.x, y: keyDir.y + viewDir.y, z: keyDir.z + viewDir.z})

	size := opts.Size
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	invSize := 1.0 / float64(size)

	var sumLuma float64
	var peakLuma float64

	for y := 0; y < size; y++ {
		v := 1.0 - (float64(y)+0.5)*invSize*2.0
		rowOff := y * img.Stride
		for x := 0; x < size; x++ {
			u := (float64(x)+0.5)*invSize*2.0 - 1.0

			// Evaluate view-space sphere normal; clamp radially onto the unit disk rim
			// outside r > 1 so GPU bilinear sampling at grazing angles never bleeds black.
			r2 := u*u + v*v
			var n tmcpVec3
			if r2 <= 1.0 {
				n = tmcpVec3{x: u, y: v, z: math.Sqrt(1.0 - r2)}
			} else {
				invR := 1.0 / math.Sqrt(r2)
				n = tmcpVec3{x: u * invR, y: v * invR, z: 0.0}
			}

			var sr, sg, sb float64
			if spec.isNormal {
				sr = tmcpClamp01(n.x*0.5 + 0.5)
				sg = tmcpClamp01(n.y*0.5 + 0.5)
				sb = tmcpClamp01(n.z*0.5 + 0.5)
			} else {
				lin := tmcpShade(n, viewDir, keyDir, fillDir, halfDir, spec, baseColor, rimColor, fillColor, keyColor, ambientColor, roughness, metallic, rimStrength, toonSteps)
				sr = tmcpLinearToSRGB(tmcpToneMap(lin.r))
				sg = tmcpLinearToSRGB(tmcpToneMap(lin.g))
				sb = tmcpLinearToSRGB(tmcpToneMap(lin.b))
			}

			rb := tmcpFloatToByte(sr)
			gb := tmcpFloatToByte(sg)
			bb := tmcpFloatToByte(sb)

			off := rowOff + x*4
			img.Pix[off+0] = rb
			img.Pix[off+1] = gb
			img.Pix[off+2] = bb
			img.Pix[off+3] = 255

			luma := (0.2126*float64(rb) + 0.7152*float64(gb) + 0.0722*float64(bb)) / 255.0
			sumLuma += luma
			if luma > peakLuma {
				peakLuma = luma
			}
		}
	}

	meanLuma := sumLuma / float64(size*size)
	report := TexMatcapReport{
		Size:        size,
		Preset:      spec.name,
		Roughness:   roughness,
		Metallic:    metallic,
		RimStrength: rimStrength,
		ToonSteps:   toonSteps,
		MeanLuma:    meanLuma,
		PeakLuma:    peakLuma,
	}
	return img, report, nil
}

// TexMatcapFile synthesizes a MatCap texture and writes it as a PNG to outPath.
func TexMatcapFile(outPath string, opts TexMatcapOptions) (TexMatcapReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexMatcapReport{}, fmt.Errorf("gen tex shader: output path is required")
	}
	img, report, err := TexMatcap(opts)
	if err != nil {
		return TexMatcapReport{}, err
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexMatcapReport{}, fmt.Errorf("gen tex shader: create output directory: %w", err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexMatcapReport{}, fmt.Errorf("gen tex shader: %w", err)
	}
	report.Output = outPath
	return report, nil
}

func tmcpShade(
	n, v, keyDir, fillDir, halfDir tmcpVec3,
	spec tmcpPresetSpec,
	baseColor, rimColor, fillColor, keyColor, ambientColor tmcpRGB,
	roughness, metallic, rimStrength float64,
	toonSteps int,
) tmcpRGB {
	ndotv := tmcpClamp01(n.z)
	ndotlRaw := tmcpDot(n, keyDir)
	ndotl := tmcpClamp01(ndotlRaw)
	ndoth := tmcpClamp01(tmcpDot(n, halfDir))

	// Wrap diffuse for soft clay / subsurface jade response.
	wrap := spec.wrapDiffuse
	diffFactor := tmcpClamp01((ndotlRaw + wrap) / (1.0 + wrap))
	if toonSteps >= MinTexMatcapToonSteps {
		diffFactor = tmcpQuantizeToon(diffFactor, toonSteps)
	}

	// Fill light from opposite hemisphere (softened).
	fillNdotL := tmcpClamp01(tmcpDot(n, fillDir)*0.65 + 0.35)
	if toonSteps >= MinTexMatcapToonSteps {
		fillNdotL = 0.25 + 0.35*tmcpQuantizeToon(fillNdotL, toonSteps)
	}

	// Optional pearlescent iridescence shifting hue by view angle (1 - nz).
	albedo := baseColor
	if spec.iridescence > 0 {
		iri := tmcpIridescentShift(1.0 - ndotv)
		albedo = tmcpLerpRGB(albedo, tmcpMulRGB(albedo, iri), spec.iridescence)
	}

	// Diffuse term (attenuated by metallic).
	kD := 1.0 - metallic
	hemi := 0.5 + 0.5*n.y
	ambient := tmcpAddRGB(tmcpScaleRGB(ambientColor, 0.55+0.45*hemi), tmcpScaleRGB(fillColor, 0.14*fillNdotL))
	diffuse := tmcpMulRGB(albedo, tmcpAddRGB(tmcpScaleRGB(keyColor, diffFactor*1.05), tmcpAddRGB(ambient, tmcpScaleRGB(fillColor, 0.28*fillNdotL))))

	// Subsurface scatter glow around terminator for translucent-look presets (e.g. jade).
	if spec.subsurface > 0 {
		scatterBand := math.Exp(-math.Pow((ndotlRaw+0.15)*2.2, 2.0))
		grazingGlow := math.Pow(1.0-ndotv, 1.8)
		sssTint := tmcpLerpRGB(albedo, rimColor, 0.55)
		diffuse = tmcpAddRGB(diffuse, tmcpScaleRGB(sssTint, spec.subsurface*(0.45*scatterBand+0.35*grazingGlow)))
	}
	diffuse = tmcpScaleRGB(diffuse, kD)

	// GGX microfacet specular lobe + Schlick Fresnel.
	alpha := roughness * roughness
	alpha2 := alpha * alpha
	denom := ndoth*ndoth*(alpha2-1.0) + 1.0
	ndf := alpha2 / (math.Pi * denom * denom)

	f0 := tmcpLerpRGB(tmcpRGB{r: 0.04, g: 0.04, b: 0.04}, albedo, metallic)
	fresnelFactor := math.Pow(1.0-ndotv, 5.0)
	fresnel := tmcpAddRGB(f0, tmcpScaleRGB(tmcpSubRGB(tmcpRGB{r: 1, g: 1, b: 1}, f0), fresnelFactor))

	specTerm := ndf * (0.18 + 0.82*ndotl) * spec.specBoost * 0.28
	if toonSteps >= MinTexMatcapToonSteps {
		// Crisp stylized specular highlight for cel shading.
		specMask := tmcpSmoothstep(0.18, 0.24, specTerm)
		specTerm = specMask * 0.65
	}
	specular := tmcpMulRGB(tmcpMulRGB(fresnel, keyColor), tmcpRGB{r: specTerm, g: specTerm, b: specTerm})

	// Studio reflection environment (horizon band + dual softboxes) modulated by roughness & Fresnel.
	refl := tmcpVec3{
		x: 2.0*ndotv*n.x - v.x,
		y: 2.0*ndotv*n.y - v.y,
		z: 2.0*ndotv*n.z - v.z,
	}
	envCol := tmcpStudioEnv(refl, roughness)
	envWeight := spec.envStrength * (1.0 - 0.72*roughness)
	if metallic > 0 {
		// Metals derive most of their brightness from tinted environment reflections.
		envTint := tmcpLerpRGB(fresnel, albedo, 0.35*metallic)
		specular = tmcpAddRGB(specular, tmcpScaleRGB(tmcpMulRGB(envCol, envTint), envWeight*(0.45+0.85*metallic)))
	} else {
		specular = tmcpAddRGB(specular, tmcpScaleRGB(tmcpMulRGB(envCol, fresnel), envWeight))
	}

	// Fresnel rim lighting (keeps silhouette and extended border bright and readable).
	rimBase := math.Pow(1.0-ndotv, spec.rimPower)
	if toonSteps >= MinTexMatcapToonSteps {
		rimBase = tmcpSmoothstep(0.32, 0.42, rimBase)
	}
	// Slight directional modulation so the rim feels anchored in the studio while staying non-zero all around.
	rimDirMod := 0.55 + 0.45*tmcpClamp01(0.4+0.6*n.y+0.25*n.x)
	rimCol := rimColor
	if spec.iridescence > 0 {
		rimCol = tmcpLerpRGB(rimCol, tmcpIridescentShift(1.0-ndotv+0.18), 0.55)
	}
	rim := tmcpScaleRGB(rimCol, rimStrength*rimBase*rimDirMod)

	return tmcpAddRGB(tmcpAddRGB(diffuse, specular), rim)
}

// tmcpStudioEnv evaluates a procedural studio HDRI with a crisp horizon band and dual softboxes.
func tmcpStudioEnv(r tmcpVec3, roughness float64) tmcpRGB {
	y := tmcpClamp(r.y, -1.0, 1.0)
	sharpness := 1.0 / (0.06 + roughness*roughness*2.2)

	// Studio gradient: dark studio floor, crisp horizon band, soft cool-white cyclorama ceiling.
	horizon := math.Exp(-math.Pow(y*3.6, 2.0) * (0.35 + 0.65*tmcpClamp01(1.0-roughness)))
	skyMix := tmcpSmoothstep(-0.08-roughness*0.35, 0.12+roughness*0.35, y)

	floorCol := tmcpRGB{r: 0.10, g: 0.11, b: 0.14}
	skyCol := tmcpRGB{r: 0.58, g: 0.64, b: 0.72}
	horizonCol := tmcpRGB{r: 0.96, g: 0.98, b: 1.02}

	env := tmcpLerpRGB(floorCol, skyCol, skyMix)
	env = tmcpAddRGB(env, tmcpScaleRGB(horizonCol, 0.45*horizon))

	// Primary overhead-left softbox.
	sb1Dir := tmcpNormalize(tmcpVec3{x: -0.52, y: 0.66, z: 0.54})
	sb1Dot := tmcpClamp01(tmcpDot(r, sb1Dir))
	sb1 := math.Pow(sb1Dot, 6.0+sharpness*1.6)
	env = tmcpAddRGB(env, tmcpScaleRGB(tmcpRGB{r: 1.45, g: 1.42, b: 1.36}, sb1))

	// Secondary right-side cool strip softbox.
	sb2Dir := tmcpNormalize(tmcpVec3{x: 0.74, y: 0.28, z: 0.60})
	sb2Dot := tmcpClamp01(tmcpDot(r, sb2Dir))
	sb2 := math.Pow(sb2Dot, 5.0+sharpness*1.2)
	env = tmcpAddRGB(env, tmcpScaleRGB(tmcpRGB{r: 0.85, g: 0.98, b: 1.18}, sb2))

	return env
}

// tmcpIridescentShift returns a smooth spectral thin-film tint from angle parameter t in [0, 1].
func tmcpIridescentShift(t float64) tmcpRGB {
	tau := 2.0 * math.Pi
	phase := t * 0.85
	return tmcpRGB{
		r: 0.72 + 0.28*math.Cos(tau*(phase+0.00)),
		g: 0.72 + 0.28*math.Cos(tau*(phase+0.33)),
		b: 0.72 + 0.28*math.Cos(tau*(phase+0.67)),
	}
}

func tmcpQuantizeToon(v float64, steps int) float64 {
	v = tmcpClamp01(v)
	s := float64(steps)
	idx := math.Floor(v * s)
	if idx >= s {
		idx = s - 1
	}
	return (idx + 0.5) / s
}

func tmcpDirectionFromAngles(azDeg, elDeg float64) tmcpVec3 {
	az := azDeg * math.Pi / 180.0
	el := elDeg * math.Pi / 180.0
	cosEl := math.Cos(el)
	return tmcpNormalize(tmcpVec3{
		x: math.Sin(az) * cosEl,
		y: math.Sin(el),
		z: math.Cos(az) * cosEl,
	})
}

func tmcpParseHexLinear(raw string) (tmcpRGB, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tmcpRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tmcpRGB{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return tmcpRGB{
		r: tmcpSRGBToLinear(r),
		g: tmcpSRGBToLinear(g),
		b: tmcpSRGBToLinear(b),
	}, nil
}

func tmcpToneMap(x float64) float64 {
	if x <= 0 {
		return 0
	}
	// ACES-like filmic shoulder preserving highlight saturation and preventing harsh clipping.
	const a, b, c, d, e = 2.51, 0.03, 2.43, 0.59, 0.14
	return tmcpClamp01((x * (a*x + b)) / (x*(c*x+d) + e))
}

func tmcpSRGBToLinear(c float64) float64 {
	c = tmcpClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tmcpLinearToSRGB(c float64) float64 {
	c = tmcpClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tmcpFloatToByte(v float64) uint8 {
	v = tmcpClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tmcpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tmcpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tmcpSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmcpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmcpDot(a, b tmcpVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func tmcpNormalize(v tmcpVec3) tmcpVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l == 0 {
		return tmcpVec3{x: 0, y: 0, z: 1}
	}
	inv := 1.0 / l
	return tmcpVec3{x: v.x * inv, y: v.y * inv, z: v.z * inv}
}

func tmcpAddRGB(a, b tmcpRGB) tmcpRGB {
	return tmcpRGB{r: a.r + b.r, g: a.g + b.g, b: a.b + b.b}
}

func tmcpSubRGB(a, b tmcpRGB) tmcpRGB {
	return tmcpRGB{r: a.r - b.r, g: a.g - b.g, b: a.b - b.b}
}

func tmcpMulRGB(a, b tmcpRGB) tmcpRGB {
	return tmcpRGB{r: a.r * b.r, g: a.g * b.g, b: a.b * b.b}
}

func tmcpScaleRGB(a tmcpRGB, s float64) tmcpRGB {
	return tmcpRGB{r: a.r * s, g: a.g * s, b: a.b * s}
}

func tmcpLerpRGB(a, b tmcpRGB, t float64) tmcpRGB {
	t = tmcpClamp01(t)
	return tmcpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}
