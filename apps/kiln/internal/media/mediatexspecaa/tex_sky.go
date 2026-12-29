package mediatexspecaa

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TexSkyPreset names a built-in equirectangular skybox dome preset.
type TexSkyPreset string

const (
	TexSkyDay      TexSkyPreset = "day"
	TexSkySunset   TexSkyPreset = "sunset"
	TexSkyNight    TexSkyPreset = "night"
	TexSkyAurora   TexSkyPreset = "aurora"
	TexSkyOvercast TexSkyPreset = "overcast"
	TexSkyAlien    TexSkyPreset = "alien"
)

const (
	DefaultTexSkyPreset     = TexSkyDay
	DefaultTexSkyWidth      = 1024
	DefaultTexSkyHeight     = 512
	MinTexSkyDim            = 16
	MaxTexSkyDim            = 8192
	MinTexSkySunElevation   = -90.0
	MaxTexSkySunElevation   = 90.0
	DefaultTexSkySunAzimuth = 0.0 // the middle column of the image
	DefaultTexSkyClouds     = 0.35
	MinTexSkyClouds         = 0.0
	MaxTexSkyClouds         = 1.0
	DefaultTexSkyStars      = -1.0
	MinTexSkyStars          = 0.0
	MaxTexSkyStars          = 1.0
	DefaultTexSkyTurbidity  = 2.5
	MinTexSkyTurbidity      = 1.0
	MaxTexSkyTurbidity      = 10.0
	DefaultTexSkySeed       = int64(1)
)

const (
	tskyTwoPi  = 2.0 * math.Pi
	tskyDegRad = math.Pi / 180.0
)

// ListTexSkyPresets returns all supported texsky preset names in canonical order.
func ListTexSkyPresets() []string {
	return []string{
		string(TexSkyDay),
		string(TexSkySunset),
		string(TexSkyNight),
		string(TexSkyAurora),
		string(TexSkyOvercast),
		string(TexSkyAlien),
	}
}

// ParseTexSkyPreset validates and normalizes a texsky preset name.
func ParseTexSkyPreset(raw string) (TexSkyPreset, error) {
	p := TexSkyPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexSkyDay, TexSkySunset, TexSkyNight, TexSkyAurora, TexSkyOvercast, TexSkyAlien:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex sky preset %q (want %s)", raw, strings.Join(ListTexSkyPresets(), ", "))
	}
}

// TexSkyOptions configures GenerateTexSky and NewTexSky.
// Zero-value fields use preset defaults; set the corresponding *Set booleans to
// explicitly pass 0 for SunElevation, Clouds, or Stars.
type TexSkyOptions struct {
	Width           int
	Height          int
	Preset          TexSkyPreset
	SunElevation    float64
	SunElevationSet bool
	SunAzimuth      float64 // degrees; 0=+X, 90=+Z, as kiln sky's
	Clouds          float64
	CloudsSet       bool
	Stars           float64
	StarsSet        bool
	Turbidity       float64
	GroundColor     string
	Seed            int64
}

// DefaultTexSkyOptions returns TexSkyOptions populated with defaults.
func DefaultTexSkyOptions() TexSkyOptions {
	return TexSkyOptions{
		Width:      DefaultTexSkyWidth,
		Height:     DefaultTexSkyHeight,
		Preset:     DefaultTexSkyPreset,
		SunAzimuth: DefaultTexSkySunAzimuth,
		Clouds:     DefaultTexSkyClouds,
		Stars:      DefaultTexSkyStars,
		Turbidity:  DefaultTexSkyTurbidity,
		Seed:       DefaultTexSkySeed,
	}
}

// TexSkyReport summarizes a generated 360-degree equirectangular skybox dome texture.
type TexSkyReport struct {
	Width              int     `json:"width"`
	Height             int     `json:"height"`
	Preset             string  `json:"preset"`
	SunElevation       float64 `json:"sunElevation"`
	SunAzimuth         float64 `json:"sunAzimuth"`
	Clouds             float64 `json:"clouds"`
	MeanZenithLuma     float64 `json:"meanZenithLuma"`
	MeanHorizonLuma    float64 `json:"meanHorizonLuma"`
	HorizontalSeamDiff float64 `json:"horizontalSeamDiff"`
}

type tskyVec3 struct {
	x, y, z float64
}

type tskyPresetSpec struct {
	sunElevation float64
	clouds       float64
	stars        float64
	zenithRGB    [3]float64
	horizonRGB   [3]float64
	sunRGB       [3]float64
	cloudLitRGB  [3]float64
	cloudShdRGB  [3]float64
	groundRGB    [3]float64
	exposure     float64
	sunIntensity float64
}

type tskyParams struct {
	width        int
	height       int
	preset       TexSkyPreset
	spec         tskyPresetSpec
	sunElevation float64
	sunAzimuth   float64
	sunDir       tskyVec3
	sunDir2      tskyVec3 // Secondary companion sun for alien preset.
	clouds       float64
	stars        float64
	turbidity    float64
	groundRGB    [3]float64
	seed         int64
	galRight     tskyVec3
	galUp        tskyVec3
	galFwd       tskyVec3
	ringNormal   tskyVec3
}

// GenerateTexSky synthesizes a 360-degree horizontally seamless equirectangular
// skybox dome texture with Rayleigh/Mie atmospheric scattering, sun disc and corona,
// 3D spherical procedural clouds, starfield and Milky Way band, and aurora curtains.
func GenerateTexSky(opts TexSkyOptions) (*image.NRGBA, TexSkyReport, error) {
	sky, err := NewTexSky(opts)
	if err != nil {
		return nil, TexSkyReport{}, err
	}
	img, report := sky.Equirect()
	return img, report, nil
}

// TexSky is a sky whose options are checked and whose style defaults are filled in.
type TexSky struct{ p tskyParams }

// NewTexSky resolves opts.
func NewTexSky(opts TexSkyOptions) (*TexSky, error) {
	p, err := tskyResolve(opts)
	if err != nil {
		return nil, err
	}
	return &TexSky{p}, nil
}

// SunElevation returns the sun's elevation in degrees.
func (s *TexSky) SunElevation() float64 { return s.p.sunElevation }

// Clouds returns the cloud cover in [0, 1].
func (s *TexSky) Clouds() float64 { return s.p.clouds }

// Stars returns the starfield density in [0, 1].
func (s *TexSky) Stars() float64 { return s.p.stars }

// SunDirection returns the unit world direction towards the sun, with +Y up.
func (s *TexSky) SunDirection() [3]float64 {
	d := s.p.sunDir
	return [3]float64{-d.z, d.y, -d.x}
}

// Color returns the display colour of the sky in the unit world direction (dx, dy, dz).
func (s *TexSky) Color(dx, dy, dz float64) color.NRGBA {
	// The world's +X and +Z are the panorama frame's -Z and -X.
	rgb := tskyEvalPixel(tskyVec3{-dz, dy, -dx}, s.p)
	return color.NRGBA{R: tskyQuantizeU8(rgb[0]), G: tskyQuantizeU8(rgb[1]), B: tskyQuantizeU8(rgb[2]), A: 255}
}

// Equirect renders the sky as an equirectangular image of the options' size.
func (s *TexSky) Equirect() (*image.NRGBA, TexSkyReport) {
	p := s.p
	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		theta := math.Pi * (0.5 - v)
		cosT := math.Cos(theta)
		sinT := math.Sin(theta)
		rowOff := y * img.Stride

		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			phi := tskyTwoPi * u
			dir := tskyVec3{
				x: cosT * math.Sin(phi),
				y: sinT,
				z: cosT * math.Cos(phi),
			}

			rgb := tskyEvalPixel(dir, p)
			r8 := tskyQuantizeU8(rgb[0])
			g8 := tskyQuantizeU8(rgb[1])
			b8 := tskyQuantizeU8(rgb[2])

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255
		}
	}

	report := MeasureSky(img)
	report.Preset = string(p.preset)
	report.SunElevation = tskyRound6(p.sunElevation)
	report.SunAzimuth = tskyRound6(p.sunAzimuth)
	report.Clouds = tskyRound6(p.clouds)
	return img, report
}

// MeasureSky returns the size of an equirectangular sky image, its mean luma near the zenith and the horizon and how well its left and right edges meet.
func MeasureSky(img *image.NRGBA) TexSkyReport {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	zenithEnd := max(1, height/5)
	horizonStart := int(math.Floor(0.40 * float64(height)))
	horizonEnd := min(max(horizonStart+1, int(math.Ceil(0.60*float64(height)))), height)
	mean := func(y0, y1 int) float64 {
		sum := 0.0
		for y := y0; y < y1; y++ {
			for o := y * img.Stride; o < y*img.Stride+4*width; o += 4 {
				sum += (0.2126*float64(img.Pix[o]) + 0.7152*float64(img.Pix[o+1]) + 0.0722*float64(img.Pix[o+2])) / 255.0
			}
		}
		return sum / float64(max(1, (y1-y0)*width))
	}
	return TexSkyReport{
		Width:              width,
		Height:             height,
		MeanZenithLuma:     tskyRound6(mean(0, zenithEnd)),
		MeanHorizonLuma:    tskyRound6(mean(horizonStart, horizonEnd)),
		HorizontalSeamDiff: tskyRound6(tskyHorizontalSeamMAE(img)),
	}
}

func tskyPresetConfig(preset TexSkyPreset) tskyPresetSpec {
	switch preset {
	case TexSkySunset:
		return tskyPresetSpec{
			sunElevation: 6.0,
			clouds:       0.40,
			stars:        0.06,
			zenithRGB:    [3]float64{0.06, 0.11, 0.30},
			horizonRGB:   [3]float64{1.15, 0.44, 0.22},
			sunRGB:       [3]float64{1.80, 0.72, 0.28},
			cloudLitRGB:  [3]float64{1.25, 0.56, 0.30},
			cloudShdRGB:  [3]float64{0.18, 0.12, 0.24},
			groundRGB:    [3]float64{0.12, 0.08, 0.08},
			exposure:     1.05,
			sunIntensity: 1.25,
		}
	case TexSkyNight:
		return tskyPresetSpec{
			sunElevation: -15.0,
			clouds:       0.20,
			stars:        0.70,
			zenithRGB:    [3]float64{0.008, 0.014, 0.042},
			horizonRGB:   [3]float64{0.032, 0.056, 0.115},
			sunRGB:       [3]float64{0.55, 0.68, 0.95},
			cloudLitRGB:  [3]float64{0.08, 0.11, 0.18},
			cloudShdRGB:  [3]float64{0.012, 0.018, 0.034},
			groundRGB:    [3]float64{0.012, 0.018, 0.028},
			exposure:     1.15,
			sunIntensity: 0.35,
		}
	case TexSkyAurora:
		return tskyPresetSpec{
			sunElevation: -18.0,
			clouds:       0.15,
			stars:        0.70,
			zenithRGB:    [3]float64{0.007, 0.016, 0.038},
			horizonRGB:   [3]float64{0.025, 0.068, 0.095},
			sunRGB:       [3]float64{0.45, 0.70, 0.95},
			cloudLitRGB:  [3]float64{0.06, 0.14, 0.14},
			cloudShdRGB:  [3]float64{0.010, 0.018, 0.030},
			groundRGB:    [3]float64{0.016, 0.032, 0.038},
			exposure:     1.18,
			sunIntensity: 0.25,
		}
	case TexSkyOvercast:
		return tskyPresetSpec{
			sunElevation: 35.0,
			clouds:       0.85,
			stars:        0.0,
			zenithRGB:    [3]float64{0.20, 0.25, 0.32},
			horizonRGB:   [3]float64{0.42, 0.47, 0.53},
			sunRGB:       [3]float64{0.78, 0.80, 0.82},
			cloudLitRGB:  [3]float64{0.56, 0.60, 0.65},
			cloudShdRGB:  [3]float64{0.20, 0.24, 0.30},
			groundRGB:    [3]float64{0.11, 0.13, 0.14},
			exposure:     1.0,
			sunIntensity: 0.28,
		}
	case TexSkyAlien:
		return tskyPresetSpec{
			sunElevation: 22.0,
			clouds:       0.32,
			stars:        0.70,
			zenithRGB:    [3]float64{0.055, 0.024, 0.135},
			horizonRGB:   [3]float64{0.09, 0.48, 0.52},
			sunRGB:       [3]float64{1.65, 0.92, 0.38},
			cloudLitRGB:  [3]float64{0.42, 0.78, 0.80},
			cloudShdRGB:  [3]float64{0.12, 0.06, 0.22},
			groundRGB:    [3]float64{0.05, 0.11, 0.13},
			exposure:     1.1,
			sunIntensity: 1.05,
		}
	default: // TexSkyDay
		return tskyPresetSpec{
			sunElevation: 42.0,
			clouds:       0.35,
			stars:        0.0,
			zenithRGB:    [3]float64{0.08, 0.29, 0.78},
			horizonRGB:   [3]float64{0.62, 0.80, 0.98},
			sunRGB:       [3]float64{1.85, 1.62, 1.28},
			cloudLitRGB:  [3]float64{1.15, 1.14, 1.10},
			cloudShdRGB:  [3]float64{0.42, 0.52, 0.68},
			groundRGB:    [3]float64{0.18, 0.17, 0.15},
			exposure:     1.05,
			sunIntensity: 1.20,
		}
	}
}

func tskyResolve(opts TexSkyOptions) (tskyParams, error) {
	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexSkyPreset
	}
	preset, err := ParseTexSkyPreset(string(preset))
	if err != nil {
		return tskyParams{}, fmt.Errorf("media: %w", err)
	}
	spec := tskyPresetConfig(preset)

	w := opts.Width
	if w == 0 {
		w = DefaultTexSkyWidth
	}
	if w < MinTexSkyDim || w > MaxTexSkyDim {
		return tskyParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSkyDim, MaxTexSkyDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexSkyHeight
	}
	if h < MinTexSkyDim || h > MaxTexSkyDim {
		return tskyParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSkyDim, MaxTexSkyDim, h)
	}

	sunEl := opts.SunElevation
	if !opts.SunElevationSet && sunEl == 0 {
		sunEl = spec.sunElevation
	}
	if math.IsNaN(sunEl) || math.IsInf(sunEl, 0) || sunEl < MinTexSkySunElevation || sunEl > MaxTexSkySunElevation {
		return tskyParams{}, fmt.Errorf("media: sun elevation must be between %g and %g, got %v", MinTexSkySunElevation, MaxTexSkySunElevation, sunEl)
	}

	sunAz := opts.SunAzimuth
	if math.IsNaN(sunAz) || math.IsInf(sunAz, 0) {
		return tskyParams{}, fmt.Errorf("media: sun azimuth must be finite, got %v", sunAz)
	}

	clouds := opts.Clouds
	if !opts.CloudsSet && clouds == 0 {
		clouds = spec.clouds
	}
	if math.IsNaN(clouds) || math.IsInf(clouds, 0) || clouds < MinTexSkyClouds || clouds > MaxTexSkyClouds {
		return tskyParams{}, fmt.Errorf("media: clouds must be between %g and %g, got %v", MinTexSkyClouds, MaxTexSkyClouds, clouds)
	}

	stars := opts.Stars
	if math.IsNaN(stars) || math.IsInf(stars, 0) {
		return tskyParams{}, fmt.Errorf("media: stars must be between %g and %g (or -1 for preset default), got %v", MinTexSkyStars, MaxTexSkyStars, stars)
	}
	if stars == DefaultTexSkyStars || (!opts.StarsSet && stars == 0) {
		stars = spec.stars
	} else if stars < MinTexSkyStars || stars > MaxTexSkyStars {
		return tskyParams{}, fmt.Errorf("media: stars must be between %g and %g (or -1 for preset default), got %v", MinTexSkyStars, MaxTexSkyStars, stars)
	}

	turbidity := opts.Turbidity
	if turbidity == 0 {
		turbidity = DefaultTexSkyTurbidity
	}
	if math.IsNaN(turbidity) || math.IsInf(turbidity, 0) || turbidity < MinTexSkyTurbidity || turbidity > MaxTexSkyTurbidity {
		return tskyParams{}, fmt.Errorf("media: turbidity must be between %g and %g, got %v", MinTexSkyTurbidity, MaxTexSkyTurbidity, turbidity)
	}

	groundRGB := spec.groundRGB
	if gs := strings.TrimSpace(opts.GroundColor); gs != "" {
		parsed, err := tskyParseHexRGB(gs)
		if err != nil {
			return tskyParams{}, diag.Usagef("-ground: %v", err)
		}
		// Convert sRGB hex override to linear space for physically consistent blending.
		groundRGB = [3]float64{
			math.Pow(parsed[0], 2.2),
			math.Pow(parsed[1], 2.2),
			math.Pow(parsed[2], 2.2),
		}
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexSkySeed
	}

	// The panorama's own frame, which its clouds and stars hang in, has heading 0 at the image's left edge, half a turn from the world's +X in the middle column.
	heading := math.Mod(sunAz+180.0, 360.0)
	sunDir := tskyDirFromAngles(sunEl, heading)
	sunDir2 := tskyDirFromAngles(math.Max(-10, sunEl-8.0), math.Mod(heading+28.0, 360.0))

	// Construct a deterministic tilted galactic basis for the Milky Way band.
	galTilt := 0.58 + 0.18*(tskyHash1F(seed+17)-0.5)
	galRot := tskyTwoPi * tskyHash1F(seed+31)
	galUp := tskyNormalize(tskyVec3{
		x: math.Sin(galTilt) * math.Cos(galRot),
		y: math.Cos(galTilt),
		z: math.Sin(galTilt) * math.Sin(galRot),
	})
	ref := tskyVec3{x: 0, y: 1, z: 0}
	if math.Abs(tskyDot(galUp, ref)) > 0.95 {
		ref = tskyVec3{x: 1, y: 0, z: 0}
	}
	galRight := tskyNormalize(tskyCross(ref, galUp))
	galFwd := tskyCross(galUp, galRight)

	// Tilted planetary ring normal for the alien preset.
	ringNormal := tskyNormalize(tskyVec3{x: 0.34, y: 0.82, z: -0.46})

	return tskyParams{
		width:        w,
		height:       h,
		preset:       preset,
		spec:         spec,
		sunElevation: sunEl,
		sunAzimuth:   sunAz,
		sunDir:       sunDir,
		sunDir2:      sunDir2,
		clouds:       clouds,
		stars:        stars,
		turbidity:    turbidity,
		groundRGB:    groundRGB,
		seed:         seed,
		galRight:     galRight,
		galUp:        galUp,
		galFwd:       galFwd,
		ringNormal:   ringNormal,
	}, nil
}

func tskyDirFromAngles(elevDeg, azimDeg float64) tskyVec3 {
	el := elevDeg * tskyDegRad
	az := azimDeg * tskyDegRad
	cosEl := math.Cos(el)
	return tskyVec3{
		x: cosEl * math.Sin(az),
		y: math.Sin(el),
		z: cosEl * math.Cos(az),
	}
}

// tskyEvalPixel evaluates the complete skybox dome radiance at unit direction dir
// and returns tone-mapped sRGB in [0, 1].
func tskyEvalPixel(dir tskyVec3, p tskyParams) [3]float64 {
	var col [3]float64
	if dir.y >= 0 {
		col = tskyEvalAtmosphere(dir, p)
		if p.stars > 0 {
			starCol := tskyEvalStarsAndMilkyWay(dir, p)
			col = tskyAddRGB(col, starCol)
		}
		if p.preset == TexSkyAlien {
			ringCol := tskyEvalPlanetaryRing(dir, p)
			col = tskyAddRGB(col, ringCol)
		}
		if p.preset == TexSkyAurora {
			auroraCol := tskyEvalAurora(dir, p)
			col = tskyAddRGB(col, auroraCol)
		}
		if p.clouds > 0 {
			col = tskyApplyClouds(dir, col, p)
		}
		// Add crisp sun disc and corona on top of clear sky (attenuated by thick overcast).
		col = tskyAddRGB(col, tskyEvalSunDisc(dir, p))
	} else {
		col = tskyEvalGround(dir, p)
	}

	// Apply exposure, ACES-inspired filmic tone mapping, and sRGB gamma.
	return tskyToneMapSRGB(col, p.spec.exposure)
}

// tskyEvalAtmosphere computes physical Nishita/Preetham-inspired Rayleigh and Mie scattering.
func tskyEvalAtmosphere(dir tskyVec3, p tskyParams) [3]float64 {
	sinEl := tskyClamp01(dir.y)
	cosGamma := tskyDot(dir, p.sunDir)

	// Normalized turbidity factor in [0, 1].
	turbT := tskyClamp01((p.turbidity - 1.0) / 9.0)

	// Horizon-to-zenith Rayleigh gradient shaped by optical air mass.
	// Higher turbidity pushes atmospheric haze higher up the dome.
	airExp := tskyLerp(0.48, 0.28, turbT)
	zenithFactor := math.Pow(sinEl, airExp)
	baseSky := tskyLerpRGB(p.spec.horizonRGB, p.spec.zenithRGB, zenithFactor)

	// Physical Rayleigh optical scattering contribution controlled by sun elevation.
	sunVis := tskySmoothstep(-12.0, 18.0, p.sunElevation)
	twilight := tskySmoothstep(-18.0, 2.0, p.sunElevation) * (1.0 - tskySmoothstep(8.0, 28.0, p.sunElevation))

	// Rayleigh phase function: 3/4 * (1 + cos^2(gamma)).
	rayleighPhase := 0.75 * (1.0 + cosGamma*cosGamma)
	airMass := 1.0 / (sinEl + 0.06)
	horizonScatter := tskyClamp01(1.0 - math.Exp(-0.14*airMass*(1.0+0.65*turbT)))

	// Rayleigh spectral tint (blue-dominant at high sun, warm coral/amber at low sun).
	dayTint := [3]float64{0.26, 0.52, 1.0}
	lowTint := [3]float64{1.15, 0.42, 0.16}
	lowWeight := 1.0 - tskySmoothstep(4.0, 32.0, p.sunElevation)
	scatterTint := tskyLerpRGB(dayTint, lowTint, lowWeight)

	// Modulate base atmosphere with Rayleigh phase and turbidity haze.
	rayleighScale := 0.14 * (0.45 + 0.55*sunVis)
	if p.preset == TexSkyNight || p.preset == TexSkyAurora {
		rayleighScale *= 0.25
	}
	col := [3]float64{
		baseSky[0] + scatterTint[0]*rayleighPhase*horizonScatter*rayleighScale,
		baseSky[1] + scatterTint[1]*rayleighPhase*horizonScatter*rayleighScale,
		baseSky[2] + scatterTint[2]*rayleighPhase*horizonScatter*rayleighScale,
	}

	// Twilight/sunset horizon band concentrated toward the sun azimuth.
	if twilight > 0.001 && p.preset != TexSkyOvercast {
		sunAzGlow := math.Pow(tskyClamp01(0.5*(cosGamma+1.0)), 3.0)
		horizBand := math.Exp(-sinEl * 6.5)
		twilightRGB := [3]float64{1.25, 0.36, 0.20}
		if p.preset == TexSkyAlien {
			twilightRGB = [3]float64{0.75, 0.28, 0.95}
		}
		w := twilight * horizBand * (0.35 + 0.65*sunAzGlow) * 0.55
		col = tskyAddRGB(col, tskyScaleRGB(twilightRGB, w))
	}

	// Henyey-Greenstein Mie forward-scattering aureole around the sun.
	if sunVis > 0.001 {
		g := tskyLerp(0.76, 0.62, turbT)
		g2 := g * g
		denom := math.Max(1e-4, 1.0+g2-2.0*g*cosGamma)
		miePhase := (1.0 - g2) / (4.0 * math.Pi * denom * math.Sqrt(denom))
		mieGain := (0.04 + 0.14*turbT) * sunVis * p.spec.sunIntensity
		if p.preset == TexSkyOvercast {
			mieGain *= 0.35
		}
		mieContrib := math.Min(miePhase*mieGain, 1.2)
		col = tskyAddRGB(col, tskyScaleRGB(p.spec.sunRGB, mieContrib))
	}

	// Turbidity horizon mist veil (warm/neutral haze near equator).
	if turbT > 0.01 {
		hazeMask := math.Exp(-sinEl*tskyLerp(9.0, 4.0, turbT)) * turbT * 0.42
		hazeRGB := tskyLerpRGB(p.spec.horizonRGB, [3]float64{0.85, 0.82, 0.78}, 0.35)
		if p.preset == TexSkyNight || p.preset == TexSkyAurora {
			hazeMask *= 0.25
		}
		col = tskyLerpRGB(col, hazeRGB, tskyClamp01(hazeMask))
	}

	return col
}

// tskyEvalSunDisc renders the physical solar disc and inner corona (plus twin sun for alien).
func tskyEvalSunDisc(dir tskyVec3, p tskyParams) [3]float64 {
	if p.preset == TexSkyOvercast {
		// Thick overcast diffuses the sun into a broad soft bright patch.
		cosG := tskyDot(dir, p.sunDir)
		sunVis := tskySmoothstep(-4.0, 12.0, p.sunElevation)
		glow := math.Pow(tskyClamp01(cosG), 18.0) * 0.22 * sunVis
		return tskyScaleRGB(p.spec.sunRGB, glow)
	}

	// Fade sun cleanly as it dips below the horizon.
	sunVis := tskySmoothstep(-2.5, 2.0, p.sunElevation)
	var out [3]float64

	if sunVis > 0.001 {
		cosG := tskyDot(dir, p.sunDir)
		ang := math.Acos(tskyClamp(cosG, -1.0, 1.0))

		// Crisp solar disc (~1.1 deg apparent radius for visually clear skybox sun) + soft corona.
		discRadius := 0.019
		disc := 1.0 - tskySmoothstep(discRadius*0.72, discRadius*1.25, ang)
		corona := math.Exp(-ang*14.0)*0.45 + math.Exp(-ang*4.5)*0.12

		// Horizon atmospheric extinction softens the disc slightly right at the horizon.
		horizFade := tskySmoothstep(0.0, 0.05, dir.y)
		strength := sunVis * horizFade * p.spec.sunIntensity
		out = tskyScaleRGB(p.spec.sunRGB, (disc*2.8+corona)*strength)
	}

	// Alien preset features a secondary cool cyan-magenta companion sun.
	if p.preset == TexSkyAlien {
		sun2Vis := tskySmoothstep(-2.5, 2.0, p.sunElevation-8.0)
		if sun2Vis > 0.001 {
			cosG2 := tskyDot(dir, p.sunDir2)
			ang2 := math.Acos(tskyClamp(cosG2, -1.0, 1.0))
			disc2 := 1.0 - tskySmoothstep(0.010, 0.016, ang2)
			corona2 := math.Exp(-ang2*18.0)*0.40 + math.Exp(-ang2*6.0)*0.10
			horizFade := tskySmoothstep(0.0, 0.04, dir.y)
			col2 := [3]float64{0.42, 0.95, 1.65}
			out = tskyAddRGB(out, tskyScaleRGB(col2, (disc2*2.2+corona2)*sun2Vis*horizFade))
		}
	}

	return out
}

// tskyEvalStarsAndMilkyWay evaluates a 3D spherical starfield and galactic band
// with zero polar distortion and 100% seamless 360-degree wrap.
func tskyEvalStarsAndMilkyWay(dir tskyVec3, p tskyParams) [3]float64 {
	// Stars dim near the horizon due to atmospheric extinction.
	elevVis := tskySmoothstep(0.02, 0.22, dir.y) * p.stars
	if elevVis <= 0.001 {
		return [3]float64{}
	}

	var out [3]float64

	// Subtle glowing diagonal Milky Way galactic band (prominent in night/aurora/alien).
	galLat := tskyDot(dir, p.galUp)
	band := math.Exp(-(galLat * galLat) / 0.032)
	if band > 0.01 {
		uG := tskyDot(dir, p.galRight)
		vG := tskyDot(dir, p.galFwd)
		cloud := tskyFBM3D(uG*3.2+dir.x*1.5, galLat*4.5, vG*3.2+dir.z*1.5, 4, p.seed+701)
		dustLane := tskyFBM3D(uG*7.0, galLat*9.0, vG*7.0, 3, p.seed+809)
		core := math.Exp(-(galLat * galLat) / 0.005)
		dustCut := 1.0 - 0.65*core*tskySmoothstep(0.38, 0.72, dustLane)
		mw := band * tskySmoothstep(0.28, 0.78, cloud) * dustCut * 0.22 * elevVis
		mwTint := [3]float64{0.62, 0.72, 1.0}
		if p.preset == TexSkyAlien {
			mwTint = [3]float64{0.82, 0.45, 1.0}
		}
		out = tskyAddRGB(out, tskyScaleRGB(mwTint, mw))
	}

	// Two-layer 3D voxel-hashed starfield: bright primary stars + dense faint stars.
	s1 := tskyStarLayer3D(dir, 46.0, 0.065*p.stars, 0.17, 1.35, p.seed+1009)
	s2 := tskyStarLayer3D(dir, 92.0, 0.095*p.stars, 0.14, 0.58, p.seed+2027)

	out = tskyAddRGB(out, tskyScaleRGB(s1, elevVis))
	out = tskyAddRGB(out, tskyScaleRGB(s2, elevVis))
	return out
}

// tskyStarLayer3D evaluates a 3D cubic-cell point starfield on the unit sphere.
func tskyStarLayer3D(dir tskyVec3, scale, density, radius, gain float64, seed int64) [3]float64 {
	px := dir.x * scale
	py := dir.y * scale
	pz := dir.z * scale
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	iz := int(math.Floor(pz))

	bestGlow := 0.0
	var bestTint [3]float64

	for dz := -1; dz <= 1; dz++ {
		cz := iz + dz
		for dy := -1; dy <= 1; dy++ {
			cy := iy + dy
			for dx := -1; dx <= 1; dx++ {
				cx := ix + dx
				if tskyHash3F(cx, cy, cz, seed+11) > density {
					continue
				}
				ox := float64(cx) + 0.15 + 0.70*tskyHash3F(cx, cy, cz, seed+29)
				oy := float64(cy) + 0.15 + 0.70*tskyHash3F(cx, cy, cz, seed+53)
				oz := float64(cz) + 0.15 + 0.70*tskyHash3F(cx, cy, cz, seed+89)

				rx := ox - px
				ry := oy - py
				rz := oz - pz
				d2 := rx*rx + ry*ry + rz*rz
				r := radius * (0.65 + 0.55*tskyHash3F(cx, cy, cz, seed+127))
				if d2 >= r*r*6.25 {
					continue
				}
				mag := 0.40 + 0.60*tskyHash3F(cx, cy, cz, seed+173)
				glow := mag * math.Exp(-d2/(r*r))
				if glow > bestGlow {
					bestGlow = glow
					temp := tskyHash3F(cx, cy, cz, seed+223)
					// Cool blue-white to warm amber-white stellar color temperature.
					bestTint = tskyLerpRGB([3]float64{0.72, 0.85, 1.0}, [3]float64{1.0, 0.88, 0.70}, temp)
				}
			}
		}
	}
	return tskyScaleRGB(bestTint, bestGlow*gain)
}

// tskyEvalAurora synthesizes shimmering undulating emerald-cyan-violet aurora borealis curtains
// evaluated strictly in 3D spherical direction space.
func tskyEvalAurora(dir tskyVec3, p tskyParams) [3]float64 {
	// Aurora curtains occupy the upper mid-latitude band and fade smoothly at horizon and zenith.
	bandMask := tskySmoothstep(0.06, 0.24, dir.y) * (1.0 - tskySmoothstep(0.72, 0.96, dir.y))
	if bandMask <= 0.001 {
		return [3]float64{}
	}

	// Project onto an elevated curved dome shell so curtains stretch naturally across the sky.
	invH := 1.0 / (dir.y + 0.34)
	sx := dir.x * invH
	sz := dir.z * invH

	// Domain-warp the curtain coordinates in 3D for flowing serpentine ribbons.
	w1 := tskyFBM3D(sx*0.65, dir.y*0.8, sz*0.65, 3, p.seed+3011) - 0.5
	w2 := tskyFBM3D(sx*0.65+4.3, dir.y*0.8, sz*0.65+2.7, 3, p.seed+3119) - 0.5

	// Primary and secondary undulating curtain sheets.
	ribbon1 := math.Sin(sx*1.45+sz*0.85+w1*4.8) * 0.5
	curtain1 := math.Exp(-math.Abs(ribbon1) * 7.5)

	ribbon2 := math.Sin(-sx*0.95+sz*1.65+w2*5.2+1.2) * 0.5
	curtain2 := math.Exp(-math.Abs(ribbon2)*8.5) * 0.72

	// Vertical shimmering ray striations along the curtain using high-frequency 3D noise
	// stretched along the altitude axis (dir.y).
	rays := tskyFBM3D((sx+w1*0.6)*4.2, dir.y*0.9, (sz+w2*0.6)*4.2, 3, p.seed+3221)
	rayMod := 0.35 + 0.95*tskySmoothstep(0.28, 0.78, rays)

	intensity := (curtain1 + curtain2) * rayMod * bandMask

	// Altitude-dependent emission spectrum: bright emerald green at lower curtain edge,
	// cyan-teal in mid-altitude, violet-magenta at upper tips.
	altT := tskyClamp01((dir.y - 0.14) / 0.52)
	green := [3]float64{0.10, 1.35, 0.52}
	cyan := [3]float64{0.12, 0.95, 1.05}
	violet := [3]float64{0.68, 0.22, 1.15}

	var auroraRGB [3]float64
	if altT < 0.45 {
		auroraRGB = tskyLerpRGB(green, cyan, altT/0.45)
	} else {
		auroraRGB = tskyLerpRGB(cyan, violet, (altT-0.45)/0.55)
	}

	return tskyScaleRGB(auroraRGB, intensity*0.85)
}

// tskyEvalPlanetaryRing synthesizes a glowing tilted planetary ring arc across the alien sky dome.
func tskyEvalPlanetaryRing(dir tskyVec3, p tskyParams) [3]float64 {
	horizVis := tskySmoothstep(0.02, 0.16, dir.y)
	if horizVis <= 0.001 {
		return [3]float64{}
	}
	// Distance from the tilted ring great-circle plane.
	planeDist := math.Abs(tskyDot(dir, p.ringNormal))
	if planeDist > 0.14 {
		return [3]float64{}
	}

	// Concentric ring bands with Cassini-like gap.
	ringMask := math.Exp(-math.Pow((planeDist-0.045)/0.028, 2.0))
	gap := 1.0 - 0.78*math.Exp(-math.Pow((planeDist-0.052)/0.006, 2.0))
	fineBands := 0.65 + 0.35*math.Sin(planeDist*260.0)

	// Planetary shadow falls on one side of the ring arc.
	shadow := tskySmoothstep(-0.35, 0.25, tskyDot(dir, p.sunDir))
	ringStrength := ringMask * gap * fineBands * (0.22 + 0.78*shadow) * horizVis * 0.52

	ringTint := tskyLerpRGB([3]float64{0.45, 0.82, 0.95}, [3]float64{0.92, 0.68, 0.52}, tskyClamp01(planeDist/0.10))
	return tskyScaleRGB(ringTint, ringStrength)
}

// tskyApplyClouds blends 3D spherical high-altitude procedural clouds over the upper hemisphere
// with zero polar pinching and 100% seamless 360-degree wrap.
func tskyApplyClouds(dir tskyVec3, skyRGB [3]float64, p tskyParams) [3]float64 {
	// Fade clouds softly right at the horizon to blend cleanly into atmospheric haze.
	horizFade := tskySmoothstep(0.015, 0.18, dir.y)
	if horizFade <= 0.001 {
		return skyRGB
	}

	// Dome projection onto curved upper sky shell so clouds foreshorten realistically toward horizon
	// while remaining purely a function of 3D unit vector dir (zero pole pinching, zero seam).
	shell := 1.0 / (dir.y + 0.28)
	cx := dir.x * shell * 1.15
	cy := dir.y * 1.15
	cz := dir.z * shell * 1.15

	// Light 3D domain warp for organic wind-sculpted puffs.
	wx := (tskyFBM3D(cx*0.7+1.7, cy*0.7, cz*0.7+3.1, 2, p.seed+4001) - 0.5) * 0.65
	wz := (tskyFBM3D(cx*0.7+5.3, cy*0.7, cz*0.7+7.9, 2, p.seed+4099) - 0.5) * 0.65

	base := tskyFBM3D(cx+wx, cy, cz+wz, 4, p.seed+4211)
	detail := tskyFBM3D((cx+wx)*2.3+11.1, cy*2.3, (cz+wz)*2.3+6.7, 3, p.seed+4327)
	raw := tskyClamp01(0.68*base + 0.32*detail)

	// Map clouds fraction [0..1] to density threshold.
	coverage := p.clouds
	if p.preset == TexSkyOvercast {
		coverage = tskyClamp01(0.25 + 0.75*coverage)
	}
	threshold := 1.0 - coverage*0.78
	softness := 0.24
	if p.preset == TexSkyOvercast {
		softness = 0.34
	}
	density := tskySmoothstep(threshold-softness, threshold+softness, raw) * horizFade
	if density <= 0.001 {
		return skyRGB
	}

	// Directional lighting along sun vector for lit cloud rims and shadowed undersides.
	sunStep := 0.16
	rawSun := tskyFBM3D(cx+wx+p.sunDir.x*sunStep, cy+p.sunDir.y*sunStep, cz+wz+p.sunDir.z*sunStep, 3, p.seed+4211)
	sunDensity := tskySmoothstep(threshold-softness, threshold+softness, rawSun)

	cosGamma := tskyDot(dir, p.sunDir)
	silverLining := math.Pow(tskyClamp01(cosGamma), 6.0) * (1.0 - 0.6*density) * 0.65
	if p.preset == TexSkyNight || p.preset == TexSkyAurora || p.preset == TexSkyOvercast {
		silverLining *= 0.20
	}

	lit := tskyClamp01(0.48 + (density-sunDensity)*1.9 + (raw-0.5)*0.45 + silverLining*0.5)
	cloudCol := tskyLerpRGB(p.spec.cloudShdRGB, p.spec.cloudLitRGB, lit)
	if silverLining > 0.01 {
		cloudCol = tskyAddRGB(cloudCol, tskyScaleRGB(p.spec.sunRGB, silverLining*0.45))
	}

	// Aerial perspective blends distant low-angle clouds toward horizon color.
	aerial := 1.0 - tskySmoothstep(0.02, 0.30, dir.y)
	cloudCol = tskyLerpRGB(cloudCol, p.spec.horizonRGB, aerial*0.55)

	opacity := density * 0.92
	if p.preset == TexSkyOvercast {
		opacity = tskyClamp01(density * 0.98)
	}
	return tskyLerpRGB(skyRGB, cloudCol, opacity)
}

// tskyEvalGround synthesizes the lower hemisphere (dir.y < 0) with smooth horizon fog
// transitioning into a subtly shaded ground bounce hemisphere.
func tskyEvalGround(dir tskyVec3, p tskyParams) [3]float64 {
	depth := tskyClamp01(-dir.y)
	// Match the exact horizon radiance at dir.y == 0 for a seamless equator transition.
	horizDir := tskyNormalize(tskyVec3{x: dir.x, y: 0.0, z: dir.z})
	horizCol := tskyEvalAtmosphere(horizDir, p)

	// Subtle directional bounce on the ground hemisphere + gentle darkening toward nadir.
	sunBounce := 0.85 + 0.25*tskyClamp01(tskyDot(horizDir, p.sunDir))
	nadirShade := 1.0 - 0.35*math.Pow(depth, 0.75)
	groundCol := tskyScaleRGB(p.groundRGB, sunBounce*nadirShade)

	fogT := tskySmoothstep(0.0, 0.22, depth)
	return tskyLerpRGB(horizCol, groundCol, fogT)
}

// tskyToneMapSRGB applies exposure, ACES-inspired filmic curve, and sRGB transfer.
func tskyToneMapSRGB(lin [3]float64, exposure float64) [3]float64 {
	var out [3]float64
	for i := range 3 {
		x := math.Max(0.0, lin[i]*exposure)
		// Narkowicz ACES filmic approximation.
		mapped := (x * (2.51*x + 0.03)) / (x*(2.43*x+0.59) + 0.14)
		mapped = tskyClamp01(mapped)
		// Standard sRGB gamma encoding.
		if mapped <= 0.0031308 {
			out[i] = 12.92 * mapped
		} else {
			out[i] = 1.055*math.Pow(mapped, 1.0/2.4) - 0.055
		}
	}
	return out
}

// tskyFBM3D evaluates multi-octave 3D smooth value noise in [0, 1].
func tskyFBM3D(x, y, z float64, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	freq := 1.0
	for i := range octaves {
		sum += tskyValueNoise3D(x*freq, y*freq, z*freq, seed+int64(i)*104729) * amp
		ampSum += amp
		amp *= 0.5
		freq *= 2.02
	}
	if ampSum == 0 {
		return 0.5
	}
	return tskyClamp01(sum / ampSum)
}

// tskyValueNoise3D evaluates smooth trilinearly interpolated 3D value noise in [0, 1].
func tskyValueNoise3D(x, y, z float64, seed int64) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	z0 := int(math.Floor(z))
	tx := tskyFade(x - float64(x0))
	ty := tskyFade(y - float64(y0))
	tz := tskyFade(z - float64(z0))

	x1 := x0 + 1
	y1 := y0 + 1
	z1 := z0 + 1

	c000 := tskyHash3F(x0, y0, z0, seed)
	c100 := tskyHash3F(x1, y0, z0, seed)
	c010 := tskyHash3F(x0, y1, z0, seed)
	c110 := tskyHash3F(x1, y1, z0, seed)
	c001 := tskyHash3F(x0, y0, z1, seed)
	c101 := tskyHash3F(x1, y0, z1, seed)
	c011 := tskyHash3F(x0, y1, z1, seed)
	c111 := tskyHash3F(x1, y1, z1, seed)

	nx00 := tskyLerp(c000, c100, tx)
	nx10 := tskyLerp(c010, c110, tx)
	nx01 := tskyLerp(c001, c101, tx)
	nx11 := tskyLerp(c011, c111, tx)

	nxy0 := tskyLerp(nx00, nx10, ty)
	nxy1 := tskyLerp(nx01, nx11, ty)

	return tskyLerp(nxy0, nxy1, tz)
}

// tskyHorizontalSeamMAE measures normalized RGB mean absolute error between x=0 and x=W-1.
func tskyHorizontalSeamMAE(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 1 {
		return 0
	}
	sum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		sum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		sum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		sum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	return sum / (3.0 * 255.0 * float64(h))
}

func tskyParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tskyHash1F(seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tskyHash3F(x, y, z int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^
		uint64(seed)*0x9e3779b97f4a7c15 ^
		uint64(int64(x))*0xbf58476d1ce4e5b9 ^
		uint64(int64(y))*0x94d049bb133111eb ^
		uint64(int64(z))*0xd6e8feb86659fd93
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tskyDot(a, b tskyVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func tskyCross(a, b tskyVec3) tskyVec3 {
	return tskyVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func tskyNormalize(v tskyVec3) tskyVec3 {
	n := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if n == 0 {
		return tskyVec3{y: 1}
	}
	inv := 1.0 / n
	return tskyVec3{x: v.x * inv, y: v.y * inv, z: v.z * inv}
}

func tskyFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tskySmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tskyClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tskyClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tskyClamp01(v float64) float64 {
	return tskyClamp(v, 0.0, 1.0)
}

func tskyLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tskyLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tskyAddRGB(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func tskyScaleRGB(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func tskyQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tskyClamp01(v) * 255.0))
}

func tskyRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
