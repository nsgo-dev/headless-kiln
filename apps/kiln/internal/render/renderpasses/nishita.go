package renderpasses

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Nishita physical sky preset names.
const (
	NishitaPresetNoon       = "noon"
	NishitaPresetGoldenHour = "golden-hour"
	NishitaPresetSunset     = "sunset"
	NishitaPresetOvercast   = "overcast"
	NishitaPresetTwilight   = "twilight"
)

// NishitaPresets lists all supported Nishita physical sky presets.
var NishitaPresets = []string{
	NishitaPresetNoon,
	NishitaPresetGoldenHour,
	NishitaPresetSunset,
	NishitaPresetOvercast,
	NishitaPresetTwilight,
}

// Physical atmosphere constants (SI metres, Rec.709 linear RGB wavelengths).
const (
	nishitaEarthRadius    = 6360e3
	nishitaAtmoHeight     = 60e3
	nishitaTopRadius      = nishitaEarthRadius + nishitaAtmoHeight
	nishitaRayleighScaleH = 8000.0
	nishitaMieScaleH      = 1200.0
	nishitaOzoneCenterH   = 25000.0
	nishitaOzoneHalfW     = 15000.0
	nishitaMieG           = 0.76
	nishitaViewSteps      = 8
	nishitaLUTSteps       = 12
	nishitaLUTH           = 32
	nishitaLUTMu          = 128
	nishitaLUTMuMin       = -0.25
	nishitaLUTMuMax       = 1.0
)

var (
	// Sea-level scattering and absorption coefficients (m^-1) in linear Rec.709 RGB.
	nishitaBetaRayleigh = [3]float64{5.802e-6, 13.558e-6, 33.100e-6}
	nishitaBetaMieScat  = [3]float64{3.996e-6, 3.996e-6, 3.996e-6}
	nishitaBetaMieExt   = [3]float64{4.440e-6, 4.440e-6, 4.440e-6}
	nishitaBetaOzone    = [3]float64{0.650e-6, 1.881e-6, 0.085e-6}
	// Extra-atmospheric solar irradiance calibrated for linear HDR / ACES at 0 EV.
	nishitaSolarIrradiance = [3]float64{36.0, 35.0, 33.5}
)

// NishitaOptions configures the Cycles-style Nishita physical atmosphere sky generator.
type NishitaOptions struct {
	// SunElevationDeg is the sun elevation angle above the horizon in degrees (-5..90).
	SunElevationDeg float64
	// SunAzimuthDeg is the sun horizontal azimuth angle in degrees (0..360; 0=+X, 90=+Z).
	SunAzimuthDeg float64
	// SunDisc renders the visible solar disc with limb darkening in the skybox.
	SunDisc bool
	// SunSizeDeg is the angular diameter of the solar disc in degrees (default 0.545).
	SunSizeDeg float64
	// SunIntensity scales the solar disc and direct sun contribution (default 1.0).
	SunIntensity float64
	// AirDensity scales Rayleigh air molecule scattering (0..10, default 1.0).
	AirDensity float64
	// DustDensity scales Mie aerosol/dust scattering and extinction (0..10, default 1.0).
	DustDensity float64
	// OzoneDensity scales stratospheric ozone absorption (0..10, default 1.0).
	OzoneDensity float64
	// AltitudeM is the observer elevation above sea level in metres (0..60000, default 0).
	AltitudeM float64
	// GroundAlbedo is the diffuse linear RGB reflectance of the below-horizon ground hemisphere.
	GroundAlbedo [3]float64
}

// DefaultNishitaOptions returns the default clear-day Nishita physical sky parameters.
func DefaultNishitaOptions() NishitaOptions {
	return NishitaOptions{
		SunElevationDeg: 25,
		SunAzimuthDeg:   135,
		SunDisc:         true,
		SunSizeDeg:      0.545,
		SunIntensity:    1.0,
		AirDensity:      1.0,
		DustDensity:     1.0,
		OzoneDensity:    1.0,
		AltitudeM:       0,
		GroundAlbedo:    [3]float64{0.18, 0.16, 0.14},
	}
}

// ParseNishitaPreset normalizes and validates a Nishita sky preset name.
func ParseNishitaPreset(s string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range NishitaPresets {
		if p == valid {
			return p, nil
		}
	}
	return "", fmt.Errorf("sky preset %q must be noon, golden-hour, sunset, overcast or twilight", s)
}

// NishitaPresetOptions returns calibrated NishitaOptions for a named sky preset.
func NishitaPresetOptions(preset string) (NishitaOptions, error) {
	p, err := ParseNishitaPreset(preset)
	if err != nil {
		return NishitaOptions{}, err
	}
	o := DefaultNishitaOptions()
	switch p {
	case NishitaPresetNoon:
		o.SunElevationDeg = 70
		o.AirDensity = 1.0
		o.DustDensity = 0.8
		o.OzoneDensity = 1.0
	case NishitaPresetGoldenHour:
		o.SunElevationDeg = 6
		o.AirDensity = 1.0
		o.DustDensity = 1.8
		o.OzoneDensity = 1.2
	case NishitaPresetSunset:
		o.SunElevationDeg = 1.5
		o.AirDensity = 1.2
		o.DustDensity = 2.5
		o.OzoneDensity = 1.6
		o.SunIntensity = 0.9
	case NishitaPresetOvercast:
		o.SunElevationDeg = 35
		o.SunDisc = false
		o.SunIntensity = 0.35
		o.AirDensity = 1.2
		o.DustDensity = 6.0
		o.OzoneDensity = 0.8
	case NishitaPresetTwilight:
		o.SunElevationDeg = -2
		o.SunDisc = false
		o.SunIntensity = 0
		o.AirDensity = 1.1
		o.DustDensity = 1.4
		o.OzoneDensity = 2.2
	}
	return o, nil
}

// Validate checks that every NishitaOptions field is finite and within physical bounds.
func (o NishitaOptions) Validate() error {
	if !isFinite(o.SunElevationDeg) || o.SunElevationDeg < -5 || o.SunElevationDeg > 90 {
		return fmt.Errorf("sun elevation must be between -5 and 90 degrees, got %v", o.SunElevationDeg)
	}
	if !isFinite(o.SunAzimuthDeg) || o.SunAzimuthDeg < 0 || o.SunAzimuthDeg > 360 {
		return fmt.Errorf("sun azimuth must be between 0 and 360 degrees, got %v", o.SunAzimuthDeg)
	}
	if !isFinite(o.SunSizeDeg) || o.SunSizeDeg < 0 || o.SunSizeDeg > 30 {
		return fmt.Errorf("sun size must be between 0 and 30 degrees, got %v", o.SunSizeDeg)
	}
	if o.SunDisc && o.SunSizeDeg <= 0 {
		return fmt.Errorf("sun size must be positive when sun disc is enabled, got %v", o.SunSizeDeg)
	}
	if !isFinite(o.SunIntensity) || o.SunIntensity < 0 {
		return fmt.Errorf("sun intensity must be finite and non-negative, got %v", o.SunIntensity)
	}
	if !isFinite(o.AirDensity) || o.AirDensity < 0 || o.AirDensity > 10 {
		return fmt.Errorf("air density must be between 0 and 10, got %v", o.AirDensity)
	}
	if !isFinite(o.DustDensity) || o.DustDensity < 0 || o.DustDensity > 10 {
		return fmt.Errorf("dust density must be between 0 and 10, got %v", o.DustDensity)
	}
	if !isFinite(o.OzoneDensity) || o.OzoneDensity < 0 || o.OzoneDensity > 10 {
		return fmt.Errorf("ozone density must be between 0 and 10, got %v", o.OzoneDensity)
	}
	if !isFinite(o.AltitudeM) || o.AltitudeM < 0 || o.AltitudeM > nishitaAtmoHeight {
		return fmt.Errorf("altitude must be between 0 and 60000 metres, got %v", o.AltitudeM)
	}
	for i, c := range o.GroundAlbedo {
		if !isFinite(c) || c < 0 || c > 1 {
			return fmt.Errorf("ground albedo channel %d must be in [0, 1], got %v", i, c)
		}
	}
	return nil
}

// NishitaResult holds the generated linear HDR equirectangular skybox and matching outdoor sun light metadata.
type NishitaResult struct {
	Image            *LinearImage
	SunDirection     [3]float32 // unit vector pointing toward the sun in world space
	LightDirection   [3]float32 // unit vector pointing from the sun (-SunDirection) for directional lights
	SunColor         [3]float32 // normalized linear RGB color of the direct sun after atmospheric transmittance
	SunIntensity     float32    // recommended directional light intensity for outdoor scenes
	ZenithLuminance  float32    // linear luminance at zenith (+Y)
	HorizonLuminance float32    // average linear luminance along the horizon
	ZenithColor      [3]float32 // linear RGB radiance at zenith
	HorizonColor     [3]float32 // average linear RGB radiance along the horizon
}

type nishitaODEntry struct {
	r, m, o float64
}

var (
	nishitaLUTOnce sync.Once
	nishitaLUT     [nishitaLUTH * nishitaLUTMu]nishitaODEntry
)

func initNishitaLUT() {
	nishitaLUTOnce.Do(func() {
		for ih := range nishitaLUTH {
			uh := float64(ih) / float64(nishitaLUTH-1)
			h := uh * uh * (nishitaAtmoHeight - 1.0)
			r0 := nishitaEarthRadius + h
			for imu := range nishitaLUTMu {
				umu := float64(imu) / float64(nishitaLUTMu-1)
				mu := nishitaLUTMuMin + umu*(nishitaLUTMuMax-nishitaLUTMuMin)
				nishitaLUT[ih*nishitaLUTMu+imu] = integrateOpticalDepth(r0, mu)
			}
		}
	})
}

func integrateOpticalDepth(r0, mu float64) nishitaODEntry {
	tMax := raySphereTopDist(r0, mu, nishitaTopRadius)
	if tMax <= 0 {
		return nishitaODEntry{}
	}
	ds := tMax / float64(nishitaLUTSteps)
	var sumR, sumM, sumO float64
	for i := range nishitaLUTSteps {
		t := (float64(i) + 0.5) * ds
		r := math.Sqrt(max(0, r0*r0+2*r0*t*mu+t*t))
		h := max(0, r-nishitaEarthRadius)
		sumR += math.Exp(-h / nishitaRayleighScaleH)
		sumM += math.Exp(-h / nishitaMieScaleH)
		oz := 1.0 - math.Abs(h-nishitaOzoneCenterH)/nishitaOzoneHalfW
		if oz > 0 {
			sumO += oz
		}
	}
	return nishitaODEntry{r: sumR * ds, m: sumM * ds, o: sumO * ds}
}

func sampleNishitaOD(h, mu float64) nishitaODEntry {
	if h < 0 {
		h = 0
	}
	if h > nishitaAtmoHeight-1 {
		h = nishitaAtmoHeight - 1
	}
	uh := math.Sqrt(h / (nishitaAtmoHeight - 1))
	fh := uh * float64(nishitaLUTH-1)
	ih0 := int(fh)
	if ih0 >= nishitaLUTH-1 {
		ih0 = nishitaLUTH - 2
	}
	th := fh - float64(ih0)

	umu := (mu - nishitaLUTMuMin) / (nishitaLUTMuMax - nishitaLUTMuMin)
	if umu < 0 {
		umu = 0
	} else if umu > 1 {
		umu = 1
	}
	fmu := umu * float64(nishitaLUTMu-1)
	imu0 := int(fmu)
	if imu0 >= nishitaLUTMu-1 {
		imu0 = nishitaLUTMu - 2
	}
	tmu := fmu - float64(imu0)

	a := nishitaLUT[ih0*nishitaLUTMu+imu0]
	b := nishitaLUT[ih0*nishitaLUTMu+imu0+1]
	c := nishitaLUT[(ih0+1)*nishitaLUTMu+imu0]
	d := nishitaLUT[(ih0+1)*nishitaLUTMu+imu0+1]

	w00 := (1 - th) * (1 - tmu)
	w01 := (1 - th) * tmu
	w10 := th * (1 - tmu)
	w11 := th * tmu
	return nishitaODEntry{
		r: a.r*w00 + b.r*w01 + c.r*w10 + d.r*w11,
		m: a.m*w00 + b.m*w01 + c.m*w10 + d.m*w11,
		o: a.o*w00 + b.o*w01 + c.o*w10 + d.o*w11,
	}
}

func raySphereTopDist(r0, mu, radius float64) float64 {
	disc := r0*r0*(mu*mu-1.0) + radius*radius
	if disc <= 0 {
		return 0
	}
	d := -r0*mu + math.Sqrt(disc)
	if d < 0 {
		return 0
	}
	return d
}

// GenerateNishitaSky evaluates the Cycles-style Nishita physical atmosphere model into a deterministic W x H linear HDR equirectangular LinearImage.
// The equirectangular mapping matches NSGo Game's render3d.CubemapFromHDREquirectangular:
// u = 0.5 + atan2(z, x)/(2*pi) (+X at u=0.5, +Z at u=0.75) and v = acos(y)/pi (+Y zenith at top row).
func GenerateNishitaSky(opts NishitaOptions, width, height int) (*NishitaResult, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("render: sky dimensions must be positive")
	}
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}
	initNishitaLUT()

	elRad := opts.SunElevationDeg * math.Pi / 180.0
	azRad := opts.SunAzimuthDeg * math.Pi / 180.0
	cosEl := math.Cos(elRad)
	sinEl := math.Sin(elRad)
	sunDir := [3]float64{
		cosEl * math.Cos(azRad),
		sinEl,
		cosEl * math.Sin(azRad),
	}

	betaR := [3]float64{
		nishitaBetaRayleigh[0] * opts.AirDensity,
		nishitaBetaRayleigh[1] * opts.AirDensity,
		nishitaBetaRayleigh[2] * opts.AirDensity,
	}
	betaMS := [3]float64{
		nishitaBetaMieScat[0] * opts.DustDensity,
		nishitaBetaMieScat[1] * opts.DustDensity,
		nishitaBetaMieScat[2] * opts.DustDensity,
	}
	betaME := [3]float64{
		nishitaBetaMieExt[0] * opts.DustDensity,
		nishitaBetaMieExt[1] * opts.DustDensity,
		nishitaBetaMieExt[2] * opts.DustDensity,
	}
	betaO := [3]float64{
		nishitaBetaOzone[0] * opts.OzoneDensity,
		nishitaBetaOzone[1] * opts.OzoneDensity,
		nishitaBetaOzone[2] * opts.OzoneDensity,
	}

	alt := min(opts.AltitudeM, nishitaAtmoHeight-10.0)
	r0 := nishitaEarthRadius + alt
	horizonCos := -math.Sqrt(max(0, 1.0-(nishitaEarthRadius/r0)*(nishitaEarthRadius/r0)))

	// Direct sun transmittance at observer position.
	sunVisObs := smoothstep(horizonCos-0.015, horizonCos+0.015, sinEl)
	odSunObs := sampleNishitaOD(alt, max(sinEl, nishitaLUTMuMin))
	var sunTrans [3]float64
	for c := range 3 {
		tau := betaR[c]*odSunObs.r + betaME[c]*odSunObs.m + betaO[c]*odSunObs.o
		sunTrans[c] = math.Exp(-tau) * sunVisObs
	}

	// Approximate isotropic multi-scattering sky energy (increases smoothly with dust/air optical depth).
	sunElevFactor := smoothstep(-0.08, 0.25, sinEl)
	odZenith := sampleNishitaOD(alt, 1.0)
	var msIrradiance [3]float64
	for c := range 3 {
		tauSunRef := betaR[c]*odSunObs.r + betaME[c]*odSunObs.m + betaO[c]*odSunObs.o
		// Smoothly soften multi-scattering attenuation at low sun so twilight and overcast stay luminous.
		att := math.Exp(-0.45 * tauSunRef)
		scatterStrength := 0.14 + 0.04*min(opts.DustDensity, 6.0)
		msIrradiance[c] = nishitaSolarIrradiance[c] * att * sunElevFactor * scatterStrength / (4.0 * math.Pi)
	}
	_ = odZenith

	// Precompute azimuth sin/cos per column.
	cosPhi := make([]float64, width)
	sinPhi := make([]float64, width)
	for x := range width {
		u := (float64(x) + 0.5) / float64(width)
		phi := (u - 0.5) * 2.0 * math.Pi
		cosPhi[x] = math.Cos(phi)
		sinPhi[x] = math.Sin(phi)
	}

	// Sun disc angular parameters.
	sunAlpha := 0.5 * opts.SunSizeDeg * math.Pi / 180.0
	pixelDTheta := math.Pi / float64(height)
	discEdge := max(sunAlpha*0.18, 0.5*pixelDTheta)
	// Gain scales solar disc radiance to realistic HDR values so specular reflections and IBL capture the sun.
	discGain := 18.0
	if sunAlpha > 0 && pixelDTheta > sunAlpha*2 {
		ratio := sunAlpha / (0.5 * pixelDTheta)
		discGain *= max(0.5, ratio)
	}

	// Precompute zenith radiance and sky hemisphere irradiance for ground bounce.
	zenithRGB := evalNishitaSkyRay(
		r0, 1.0, sinEl,
		sunDir, betaR, betaMS, betaME, betaO, msIrradiance,
	)
	var groundRGB [3]float64
	directGroundFac := max(0, sinEl)
	for c := range 3 {
		directIrr := nishitaSolarIrradiance[c] * sunTrans[c] * directGroundFac * opts.SunIntensity * 0.12
		skyIrr := (zenithRGB[c]*0.65 + msIrradiance[c]*2.0) * math.Pi
		groundRGB[c] = (directIrr + skyIrr) * opts.GroundAlbedo[c] / math.Pi
	}

	img := NewLinearImage(width, height)

	type viewStep struct {
		t        float64
		r        float64
		h        float64
		horizCos float64
		rhoR     float64
		rhoM     float64
		tView    [3]float64
		ds       float64
	}
	var steps [nishitaViewSteps]viewStep

	horizonRow := height / 2
	var horizonSum [3]float64

	for y := range height {
		v := (float64(y) + 0.5) / float64(height)
		theta := v * math.Pi
		dy := math.Cos(theta)
		sinTheta := math.Sin(theta)

		belowHorizon := dy < horizonCos
		if !belowHorizon {
			// Hoist all view-ray geometry and optical depth along this elevation row.
			tMax := raySphereTopDist(r0, dy, nishitaTopRadius)
			ds := tMax / float64(nishitaViewSteps)
			var accR, accM, accO float64
			for i := range nishitaViewSteps {
				t := (float64(i) + 0.5) * ds
				r := math.Sqrt(max(0, r0*r0+2*r0*t*dy+t*t))
				h := max(0, r-nishitaEarthRadius)
				rhoR := math.Exp(-h / nishitaRayleighScaleH)
				rhoM := math.Exp(-h / nishitaMieScaleH)
				rhoO := max(0, 1.0-math.Abs(h-nishitaOzoneCenterH)/nishitaOzoneHalfW)

				accR += rhoR * 0.5 * ds
				accM += rhoM * 0.5 * ds
				accO += rhoO * 0.5 * ds
				var tv [3]float64
				for c := range 3 {
					tau := betaR[c]*accR + betaME[c]*accM + betaO[c]*accO
					tv[c] = math.Exp(-tau)
				}
				accR += rhoR * 0.5 * ds
				accM += rhoM * 0.5 * ds
				accO += rhoO * 0.5 * ds

				steps[i] = viewStep{
					t:        t,
					r:        r,
					h:        h,
					horizCos: -math.Sqrt(max(0, 1.0-(nishitaEarthRadius/r)*(nishitaEarthRadius/r))),
					rhoR:     rhoR,
					rhoM:     rhoM,
					tView:    tv,
					ds:       ds,
				}
			}
		}

		// For below-horizon rows, precompute the horizon band reference steps at dy = horizonCos + 0.002
		// so the ground smoothly blends with horizon aerial perspective.
		var groundBlend float64
		if belowHorizon {
			groundBlend = smoothstep(0.0, 0.14, horizonCos-dy)
			// Fill horizon reference steps for aerial perspective near the horizon line.
			hDy := horizonCos + 0.002
			tMax := raySphereTopDist(r0, hDy, nishitaTopRadius)
			ds := tMax / float64(nishitaViewSteps)
			var accR, accM, accO float64
			for i := range nishitaViewSteps {
				t := (float64(i) + 0.5) * ds
				r := math.Sqrt(max(0, r0*r0+2*r0*t*hDy+t*t))
				h := max(0, r-nishitaEarthRadius)
				rhoR := math.Exp(-h / nishitaRayleighScaleH)
				rhoM := math.Exp(-h / nishitaMieScaleH)
				rhoO := max(0, 1.0-math.Abs(h-nishitaOzoneCenterH)/nishitaOzoneHalfW)

				accR += rhoR * 0.5 * ds
				accM += rhoM * 0.5 * ds
				accO += rhoO * 0.5 * ds
				var tv [3]float64
				for c := range 3 {
					tau := betaR[c]*accR + betaME[c]*accM + betaO[c]*accO
					tv[c] = math.Exp(-tau)
				}
				accR += rhoR * 0.5 * ds
				accM += rhoM * 0.5 * ds
				accO += rhoO * 0.5 * ds

				steps[i] = viewStep{
					t:        t,
					r:        r,
					h:        h,
					horizCos: -math.Sqrt(max(0, 1.0-(nishitaEarthRadius/r)*(nishitaEarthRadius/r))),
					rhoR:     rhoR,
					rhoM:     rhoM,
					tView:    tv,
					ds:       ds,
				}
			}
		}

		rowOff := y * width * 4
		for x := range width {
			dx := sinTheta * cosPhi[x]
			dz := sinTheta * sinPhi[x]
			mu := dx*sunDir[0] + dy*sunDir[1] + dz*sunDir[2]

			var rgb [3]float64
			if !belowHorizon || groundBlend < 0.999 {
				phaseR := rayleighPhase(mu)
				phaseM := miePhase(mu, nishitaMieG)
				for i := range nishitaViewSteps {
					st := &steps[i]
					muSun := (r0*sunDir[1] + st.t*mu) / st.r
					sunVis := smoothstep(st.horizCos-0.015, st.horizCos+0.015, muSun)
					var tSun [3]float64
					if sunVis > 0 {
						od := sampleNishitaOD(st.h, muSun)
						for c := range 3 {
							tau := betaR[c]*od.r + betaME[c]*od.m + betaO[c]*od.o
							tSun[c] = math.Exp(-tau) * sunVis
						}
					}
					for c := range 3 {
						scatSingle := nishitaSolarIrradiance[c] * tSun[c] * (betaR[c]*st.rhoR*phaseR + betaMS[c]*st.rhoM*phaseM)
						scatMulti := msIrradiance[c] * (betaR[c]*st.rhoR + betaMS[c]*st.rhoM)
						rgb[c] += (scatSingle + scatMulti) * st.tView[c] * st.ds
					}
				}
			}

			if belowHorizon {
				// Blend horizon aerial perspective smoothly into ground hemisphere bounce.
				for c := range 3 {
					rgb[c] = rgb[c]*(1.0-groundBlend) + groundRGB[c]*groundBlend
				}
			} else if opts.SunDisc && opts.SunIntensity > 0 && sunVisObs > 0 {
				angle := math.Acos(clampF64(mu, -1, 1))
				if angle < sunAlpha+discEdge {
					m := smoothstep(sunAlpha+discEdge, max(0, sunAlpha-discEdge), angle)
					uLimb := min(1.0, angle/max(sunAlpha, 1e-6))
					limb := 1.0 - 0.6*(1.0-math.Sqrt(max(0, 1.0-uLimb*uLimb)))
					scale := opts.SunIntensity * discGain * limb * m
					for c := range 3 {
						rgb[c] += nishitaSolarIrradiance[c] * sunTrans[c] * scale
					}
				}
			}

			off := rowOff + x*4
			r32 := float32(max(0, rgb[0]))
			g32 := float32(max(0, rgb[1]))
			b32 := float32(max(0, rgb[2]))
			img.Pix[off+0] = r32
			img.Pix[off+1] = g32
			img.Pix[off+2] = b32
			img.Pix[off+3] = 1.0

			if y == horizonRow {
				horizonSum[0] += float64(r32)
				horizonSum[1] += float64(g32)
				horizonSum[2] += float64(b32)
			}
		}
	}

	// Compute normalized linear sun color and recommended outdoor directional light intensity.
	var rawSun [3]float64
	maxSunC := 0.0
	for c := range 3 {
		rawSun[c] = nishitaSolarIrradiance[c] * sunTrans[c]
		if rawSun[c] > maxSunC {
			maxSunC = rawSun[c]
		}
	}
	sunColor := [3]float32{1, 1, 1}
	var sunIntensity float32
	if maxSunC > 1e-6 && opts.SunIntensity > 0 && sinEl > 0 {
		sunColor = [3]float32{
			float32(rawSun[0] / maxSunC),
			float32(rawSun[1] / maxSunC),
			float32(rawSun[2] / maxSunC),
		}
		// Scale directional light intensity naturally from ~0 at horizon to ~3.5 at high noon.
		sunLum := (0.2126*rawSun[0] + 0.7152*rawSun[1] + 0.0722*rawSun[2]) / 35.0
		// Suppress direct sun light when heavily overcast (high dust density or sun disc off).
		overcastAtten := math.Exp(-0.22 * max(0, opts.DustDensity-1.0))
		if !opts.SunDisc {
			overcastAtten *= 0.25
		}
		sunIntensity = float32(3.6 * sunLum * opts.SunIntensity * overcastAtten)
	}

	invW := 1.0 / float64(width)
	horizonRGB := [3]float32{
		float32(horizonSum[0] * invW),
		float32(horizonSum[1] * invW),
		float32(horizonSum[2] * invW),
	}
	zenithF32 := [3]float32{float32(zenithRGB[0]), float32(zenithRGB[1]), float32(zenithRGB[2])}

	return &NishitaResult{
		Image:            img,
		SunDirection:     [3]float32{float32(sunDir[0]), float32(sunDir[1]), float32(sunDir[2])},
		LightDirection:   [3]float32{float32(-sunDir[0]), float32(-sunDir[1]), float32(-sunDir[2])},
		SunColor:         sunColor,
		SunIntensity:     sunIntensity,
		ZenithLuminance:  linearLuma32(zenithF32),
		HorizonLuminance: linearLuma32(horizonRGB),
		ZenithColor:      zenithF32,
		HorizonColor:     horizonRGB,
	}, nil
}

// evalNishitaSkyRay evaluates single + multi-scattering radiance for a single upward sky ray.
func evalNishitaSkyRay(
	r0, dy, mu float64,
	sunDir, betaR, betaMS, betaME, betaO, msIrradiance [3]float64,
) [3]float64 {
	tMax := raySphereTopDist(r0, dy, nishitaTopRadius)
	ds := tMax / float64(nishitaViewSteps)
	phaseR := rayleighPhase(mu)
	phaseM := miePhase(mu, nishitaMieG)
	var accR, accM, accO float64
	var rgb [3]float64
	for i := range nishitaViewSteps {
		t := (float64(i) + 0.5) * ds
		r := math.Sqrt(max(0, r0*r0+2*r0*t*dy+t*t))
		h := max(0, r-nishitaEarthRadius)
		rhoR := math.Exp(-h / nishitaRayleighScaleH)
		rhoM := math.Exp(-h / nishitaMieScaleH)
		rhoO := max(0, 1.0-math.Abs(h-nishitaOzoneCenterH)/nishitaOzoneHalfW)

		accR += rhoR * 0.5 * ds
		accM += rhoM * 0.5 * ds
		accO += rhoO * 0.5 * ds
		var tView [3]float64
		for c := range 3 {
			tau := betaR[c]*accR + betaME[c]*accM + betaO[c]*accO
			tView[c] = math.Exp(-tau)
		}
		accR += rhoR * 0.5 * ds
		accM += rhoM * 0.5 * ds
		accO += rhoO * 0.5 * ds

		horizCos := -math.Sqrt(max(0, 1.0-(nishitaEarthRadius/r)*(nishitaEarthRadius/r)))
		muSun := (r0*sunDir[1] + t*mu) / r
		sunVis := smoothstep(horizCos-0.015, horizCos+0.015, muSun)
		var tSun [3]float64
		if sunVis > 0 {
			od := sampleNishitaOD(h, muSun)
			for c := range 3 {
				tau := betaR[c]*od.r + betaME[c]*od.m + betaO[c]*od.o
				tSun[c] = math.Exp(-tau) * sunVis
			}
		}
		for c := range 3 {
			scatSingle := nishitaSolarIrradiance[c] * tSun[c] * (betaR[c]*rhoR*phaseR + betaMS[c]*rhoM*phaseM)
			scatMulti := msIrradiance[c] * (betaR[c]*rhoR + betaMS[c]*rhoM)
			rgb[c] += (scatSingle + scatMulti) * tView[c] * ds
		}
	}
	return rgb
}

func rayleighPhase(mu float64) float64 {
	return (3.0 / (16.0 * math.Pi)) * (1.0 + mu*mu)
}

func miePhase(mu, g float64) float64 {
	g2 := g * g
	denom := math.Pow(max(1e-6, 1.0+g2-2.0*g*mu), 1.5)
	return (3.0 / (8.0 * math.Pi)) * ((1.0 - g2) * (1.0 + mu*mu)) / ((2.0 + g2) * denom)
}

func smoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := clampF64((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func linearLuma32(rgb [3]float32) float32 {
	return 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
}

// ToneMapLinearToRGBA tone-maps a linear HDR LinearImage into an 8-bit sRGB *image.RGBA using render3d.ApplyToneMap.
func ToneMapLinearToRGBA(lin *LinearImage, exposureEV float64, tonemap string) (*image.RGBA, error) {
	if lin == nil || lin.Width <= 0 || lin.Height <= 0 || len(lin.Pix) != lin.Width*lin.Height*4 {
		return nil, errors.New("render: invalid LinearImage for tone mapping")
	}
	tm := render3d.DefaultToneMapOptions()
	tm.Exposure = render3d.ExposureFromEV(float32(exposureEV))
	if strings.TrimSpace(tonemap) != "" {
		op, fc, err := rendercore.ParseToneMap(tonemap)
		if err != nil {
			return nil, err
		}
		if fc {
			return FalseColorImage(lin, tm.Exposure), nil
		}
		tm.Operator = op
	}
	tm = tm.Normalized()

	out := image.NewRGBA(image.Rect(0, 0, lin.Width, lin.Height))
	for y := range lin.Height {
		for x := range lin.Width {
			off := (y*lin.Width + x) * 4
			mapped := render3d.ApplyToneMap(math3d.Vec3{
				X: lin.Pix[off+0],
				Y: lin.Pix[off+1],
				Z: lin.Pix[off+2],
			}, tm)
			out.SetRGBA(x, y, color.RGBA{
				R: uint8(math.Round(float64(rendercore.Clamp01f32(mapped.X)) * 255.0)),
				G: uint8(math.Round(float64(rendercore.Clamp01f32(mapped.Y)) * 255.0)),
				B: uint8(math.Round(float64(rendercore.Clamp01f32(mapped.Z)) * 255.0)),
				A: 255,
			})
		}
	}
	return out, nil
}
