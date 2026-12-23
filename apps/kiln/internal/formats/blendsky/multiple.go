package blendsky

import (
	"runtime"
	"sync"
)

// Nishita multiple scattering (third_party/sky/source/sky_multiple_scattering.cpp, Fernando García Liñán's spectral sky with four wavelengths and a multiple-scattering fit), with lengths in kilometres.

const (
	msPhaseIsotropic      = inv4PiF
	msRayleighPhaseScale  = (3.0 / 16.0) * invPiF
	msG                   = float32(0.8) // aerosols anisotropy
	msSqrG                = msG * msG
	msEarthRadius         = float32(6371)
	msAtmosphereThickness = float32(100)
	msAtmosphereRadius    = msEarthRadius + msAtmosphereThickness
	msTransmittanceSteps  = 64
	msInScatteringSteps   = 64
	msTransmittanceResX   = 256
	msTransmittanceResY   = 64

	msOzoneMeanDobson          = float32(334.5)
	msAerosolBaseDensity       = float32(1.3681e20)
	msAerosolBackgroundDensity = float32(2e6)
	msAerosolHeightScale       = float32(0.73)
)

var (
	msGroundAlbedo = vec4{0.3, 0.3, 0.3, 0.3}
	// Spectral data sampled at 630, 560, 490 and 430 nm for an urban area.
	msSunSpectralIrradiance          = vec4{1.679, 1.828, 1.986, 1.307}
	msMolecularScatteringCoefficient = vec4{6.605e-3, 1.067e-2, 1.842e-2, 3.156e-2}
	msOzoneAbsorptionCrossSection    = vec4{3.472e-25, 3.914e-25, 1.349e-25, 11.03e-27}
	msAerosolAbsorptionCrossSection  = vec4{2.8722e-24, 4.6168e-24, 7.9706e-24, 1.3578e-23}
	msAerosolScatteringCrossSection  = vec4{1.5908e-22, 1.7711e-22, 2.0942e-22, 2.4033e-22}
	msMultipleScatteringFit          = vec4{0.217, 0.347, 0.594, 1.0}
	msSpectralXYZ                    = [4]vec3{
		{53.386917738564668023, 22.981337506691024754, 0.0},
		{43.904844466369358263, 71.347795700053393866, 0.102506867965741307},
		{1.6137278251608962005, 18.422960591455485011, 31.742921188390805758},
		{20.762668673810577145, 2.3614213523314368527, 110.48009643252140334},
	}
)

// msSunDirection is sky_math.h's sun_direction.
func msSunDirection(cosTheta float32) vec3 {
	return vec3{-sqrtf(1 - cosTheta*cosTheta), 0, cosTheta}
}

// raySphereIntersection is sky_math.h's ray_sphere_intersection.
func raySphereIntersection(pos, dir vec3, radius float32) float32 {
	b := pos.dot(dir)
	c := pos.dot(pos) - float32(radius*radius)
	if c > 0 && b > 0 {
		return -1
	}
	d := float32(b*b) - c
	if d < 0 {
		return -1
	}
	if d >= b*b {
		return -b + sqrtf(d)
	}
	return -b - sqrtf(d)
}

func msMolecularPhase(cosTheta float32) float32 { return msRayleighPhaseScale * (1 + sqr(cosTheta)) }

func msAerosolPhase(cosTheta float32) float32 {
	den := 1 + msSqrG + 2*msG*cosTheta
	return inv4PiF * (1 - msSqrG) / (den * sqrtf(den))
}

func msMolecularScattering(h float32) vec4 {
	return msMolecularScatteringCoefficient.scale(expf(-0.07771971 * powf(h, 1.16364243)))
}

func msMolecularAbsorption(h float32) vec4 {
	logH := logf(max(h, 1e-4))
	density := 3.78547397e20 * expf(-sqr(logH-3.22261)*5.55555555-logH)
	return msOzoneAbsorptionCrossSection.scale(msOzoneMeanDobson).scale(density)
}

func msAerosolDensity(h float32) float32 {
	division := msAerosolBackgroundDensity / msAerosolBaseDensity
	return msAerosolBaseDensity * (expf(-h/msAerosolHeightScale) + division)
}

func msSpectralToXYZ(l vec4) vec3 {
	var xyz vec3
	for i := range 4 {
		xyz = xyz.add(msSpectralXYZ[i].scale(l[i]))
	}
	return xyz
}

// msAtmosphere is the SkyMultipleScattering class: the density scales and the transmittance look-up table.
type msAtmosphere struct {
	air, aerosol, ozone float32
	transmittance       [msTransmittanceResY][msTransmittanceResX]vec4
}

// extinction returns the summed extinction and the two scattering coefficients at altitude h (get_atmosphere_collision_coefficients).
func (a *msAtmosphere) coefficients(h float32) (extinction, aerosolScattering, molecularScattering vec4) {
	localAerosol := msAerosolDensity(h) * a.aerosol
	aerosolAbsorption := msAerosolAbsorptionCrossSection.scale(localAerosol)
	aerosolScattering = msAerosolScatteringCrossSection.scale(localAerosol)
	molecularAbsorption := msMolecularAbsorption(h).scale(a.ozone)
	molecularScattering = msMolecularScattering(h).scale(a.air)
	extinction = aerosolAbsorption.add(aerosolScattering).add(molecularAbsorption).add(molecularScattering)
	return extinction, aerosolScattering, molecularScattering
}

// getTransmittance ray-marches the transmittance from the given normalized altitude towards a sun at the given zenith cosine.
func (a *msAtmosphere) getTransmittance(cosTheta, normalizedAltitude float32) vec4 {
	sunDir := msSunDirection(cosTheta)
	distance := msEarthRadius + normalizedAltitude*(msAtmosphereRadius-msEarthRadius)
	origin := vec3{0, 0, distance}
	td := raySphereIntersection(origin, sunDir, msAtmosphereRadius)
	tStep := td / msTransmittanceSteps
	var result vec4
	for step := range msTransmittanceSteps {
		t := (float32(step) + 0.5) * tStep
		xt := origin.add(sunDir.scale(t))
		h := max(xt.length()-msEarthRadius, 0)
		extinction, _, _ := a.coefficients(h)
		result = result.add(extinction.scale(tStep))
	}
	return result.scale(-1).exp()
}

func (a *msAtmosphere) precomputeLUT() {
	parallelRows(0, msTransmittanceResY, func(y int) {
		for x := range msTransmittanceResX {
			u := float32(x) / float32(msTransmittanceResX-1)
			v := float32(y) / float32(msTransmittanceResY-1)
			a.transmittance[y][x] = a.getTransmittance(u*2-1, v)
		}
	})
}

func (a *msAtmosphere) lookupTransmittance(cosTheta, normalizedAltitude float32) vec4 {
	u := clampf(cosTheta*0.5+0.5, 0, 1)
	v := clampf(normalizedAltitude, 0, 1)
	x := float32(msTransmittanceResX-1) * u
	y := float32(msTransmittanceResY-1) * v
	x1, y1 := int(x), int(y)
	x2 := min(x1+1, msTransmittanceResX-1)
	y2 := min(y1+1, msTransmittanceResY-1)
	fx := x - float32(x1)
	fy := y - float32(y1)
	bottom := a.transmittance[y1][x1].mix(a.transmittance[y1][x2], fx)
	top := a.transmittance[y2][x1].mix(a.transmittance[y2][x2], fx)
	return bottom.mix(top, fy)
}

func (a *msAtmosphere) lookupTransmittanceAtGround(cosTheta float32) vec4 {
	u := clampf(cosTheta*0.5+0.5, 0, 1)
	x := float32(msTransmittanceResX-1) * u
	x1 := int(x)
	x2 := min(x1+1, msTransmittanceResX-1)
	fx := x - float32(x1)
	return a.transmittance[0][x1].mix(a.transmittance[0][x2], fx)
}

func (a *msAtmosphere) lookupTransmittanceToSun(normalizedAltitude float32) vec4 {
	v := clampf(normalizedAltitude, 0, 1)
	y := float32(msTransmittanceResY-1) * v
	const x = msTransmittanceResX - 1
	y1 := int(y)
	y2 := min(y1+1, msTransmittanceResY-1)
	fy := y - float32(y1)
	return a.transmittance[y1][x].mix(a.transmittance[y2][x], fy)
}

func (a *msAtmosphere) lookupMultiscattering(cosTheta, normalizedHeight, d float32) vec4 {
	// Solid angle subtended by the planet from a point at distance d from its centre.
	omega := twoPiF * (1 - safeSqrtf(1-sqr(msEarthRadius/d)))
	toGround := a.lookupTransmittanceAtGround(cosTheta)
	groundToSample := a.lookupTransmittanceToSun(0).div(a.lookupTransmittanceToSun(normalizedHeight))
	// Second-order scattering from the ground.
	lGround := msGroundAlbedo.scale(invPiF).scale(msPhaseIsotropic * omega).mul(toGround).mul(groundToSample).scale(cosTheta)
	// Fit of the multiple scattering from the rest of the atmosphere.
	lMS := msMultipleScatteringFit.scale(0.02).scale(1 / (1 + 5*expf(-17.92*cosTheta)))
	return lMS.add(lGround)
}

func (a *msAtmosphere) getInscattering(sunDir, origin, dir vec3, td float32) vec4 {
	cosTheta := dir.scale(-1).dot(sunDir)
	molecularPhase := msMolecularPhase(cosTheta)
	aerosolPhase := msAerosolPhase(cosTheta)
	dt := td / msInScatteringSteps
	var l vec4
	transmittance := vec4{1, 1, 1, 1}
	for i := range msInScatteringSteps {
		t := (float32(i) + 0.5) * dt
		xt := origin.add(dir.scale(t))
		distance := xt.length()
		zenith := vec3{xt[0] / distance, xt[1] / distance, xt[2] / distance}
		h := max(distance-msEarthRadius, 0)
		normalizedAltitude := h / msAtmosphereThickness
		sampleCosTheta := zenith.dot(sunDir)
		extinction, aerosolScattering, molecularScattering := a.coefficients(h)
		toSun := a.lookupTransmittance(sampleCosTheta, normalizedAltitude)
		ms := a.lookupMultiscattering(sampleCosTheta, normalizedAltitude, distance)
		s := msSunSpectralIrradiance.mul(molecularScattering.mul(toSun.scale(molecularPhase).add(ms)).add(aerosolScattering.mul(toSun.scale(aerosolPhase).add(ms))))
		stepTransmittance := extinction.scale(-dt).exp()
		// Energy-conserving analytical integration ("Physically Based Sky, Atmosphere and Cloud Rendering in Frostbite", Sébastien Hillaire).
		cutExt := extinction.maxf(1e-7)
		sInt := s.sub(s.mul(stepTransmittance)).div(cutExt)
		l = l.add(transmittance.mul(sInt))
		transmittance = transmittance.mul(stepTransmittance)
	}
	return l
}

// multipleScatteringTexture is SKY_multiple_scattering_precompute_texture: XYZ texels over azimuth (columns, mirrored about the sun's meridian) and a squared elevation mapping (rows from the nadir to the zenith).
func multipleScatteringTexture(width, height int, sunElevation, altitude, air, aerosol, ozone float32) []float32 {
	const stride = 3
	a := &msAtmosphere{air: air, aerosol: aerosol, ozone: ozone}
	a.precomputeLUT()

	altitude = clampf(altitude, 1, 99999) / 1000
	halfWidth := width / 2
	sunDir := msSunDirection(cosf(pi2F - sunElevation))
	pixels := make([]float32, width*height*stride)
	parallelRows(0, height, func(y int) {
		row := pixels[y*width*stride:]
		for x := range halfWidth {
			u := (float32(x) + 0.5) / float32(width)
			v := (float32(y) + 0.5) / float32(height)
			azimuth := twoPiF * u
			// The squared elevation dedicates more texels to the horizon.
			l := v*2 - 1
			elev := copysignf(sqr(l), l) * pi2F
			dir := vec3{cosf(elev) * cosf(azimuth), cosf(elev) * sinf(azimuth), sinf(elev)}
			origin := vec3{0, 0, msEarthRadius + altitude}
			atmosDist := raySphereIntersection(origin, dir, msAtmosphereRadius)
			groundDist := raySphereIntersection(origin, dir, msEarthRadius)
			td := atmosDist
			if groundDist >= 0 {
				td = groundDist
			}
			xyz := msSpectralToXYZ(a.getInscattering(sunDir, origin, dir, td))
			copy(row[x*stride:], xyz[:])
			copy(row[(width-x-1)*stride:], xyz[:])
		}
	})
	return pixels
}

// multipleScatteringSun is SKY_multiple_scattering_precompute_sun: the XYZ radiance at the bottom and top of the sun disc.
func multipleScatteringSun(sunElevation, angularDiameter, altitude, air, aerosol, ozone float32) (bottom, top vec3) {
	a := &msAtmosphere{air: air, aerosol: aerosol, ozone: ozone}
	altitude = clampf(altitude, 1, 99999) / 1000
	halfAngular := angularDiameter / 2
	solidAngle := twoPiF * (1 - cosf(halfAngular))
	normalizedAltitude := altitude / msAtmosphereThickness
	sunXYZ := func(elevation float32) vec3 {
		t := a.getTransmittance(cosf(pi2F-elevation), normalizedAltitude)
		return msSpectralToXYZ(msSunSpectralIrradiance.mul(t).divs(solidAngle))
	}
	return sunXYZ(sunElevation - halfAngular), sunXYZ(sunElevation + halfAngular)
}

// earthIntersectionAngle is SKY_earth_intersection_angle: how far below the horizon the Earth's surface is seen from altitude metres up.
func earthIntersectionAngle(altitude float32) float32 {
	return pi2F - asinf(msEarthRadius/(msEarthRadius+altitude/1000))
}

// parallelRows calls f for every row in [begin, end) on all CPUs; each row writes only its own texels, so the result does not depend on scheduling.
func parallelRows(begin, end int, f func(y int)) {
	workers := min(runtime.GOMAXPROCS(0), end-begin)
	var next sync.Mutex
	y := begin
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				next.Lock()
				row := y
				y++
				next.Unlock()
				if row >= end {
					return
				}
				f(row)
			}
		})
	}
	wg.Wait()
}
