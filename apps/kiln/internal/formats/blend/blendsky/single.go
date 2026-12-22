package blendsky

import "math"

// Nishita single scattering (third_party/sky/source/sky_single_scattering.cpp), with lengths in metres.

const (
	ssRayleighScale    = float32(8e3)   // Rayleigh scale height (m)
	ssMieScale         = float32(1.2e3) // Mie scale height (m)
	ssMieCoeff         = float32(2e-5)  // Mie scattering coefficient (m^-1)
	ssMieG             = float32(0.76)  // aerosols anisotropy
	ssSqrG             = ssMieG * ssMieG
	ssEarthRadius      = float32(6360e3) // m
	ssAtmosphereRadius = float32(6420e3) // m
	ssSteps            = 32              // segments of the primary ray
	ssNumWavelengths   = 21
	ssStepLambda       = float32(20) // (780 - 380) / (21 - 1) nm, an integer division in Cycles
)

// Sun irradiance on top of the atmosphere (W*m^-2*nm^-1).
var ssIrradiance = [ssNumWavelengths]float32{
	1.45756829855592995315, 1.56596305559738380175, 1.65148449067670455293,
	1.71496242737209314555, 1.75797983805020541226, 1.78256407885924539336,
	1.79095108475838560302, 1.78541550133410664714, 1.76815554864306845317,
	1.74122069647250410362, 1.70647127164943679389, 1.66556087452739887134,
	1.61993437242451854274, 1.57083597368892080581, 1.51932335059305478886,
	1.46628494965214395407, 1.41245852740172450623, 1.35844961970384092709,
	1.30474913844739281998, 1.25174963272610817455, 1.19975998755420620867,
}

// Rayleigh scattering coefficient (m^-1).
var ssRayleighCoeff = [ssNumWavelengths]float32{
	0.00005424820087636473, 0.00004418549866505454, 0.00003635151910165377,
	0.00003017929012024763, 0.00002526320226989157, 0.00002130859310621843,
	0.00001809838025320633, 0.00001547057129129042, 0.00001330284977336850,
	0.00001150184784075764, 0.00000999557429990163, 0.00000872799973630707,
	0.00000765513700977967, 0.00000674217203751443, 0.00000596134125832052,
	0.00000529034598065810, 0.00000471115687557433, 0.00000420910481110487,
	0.00000377218381260133, 0.00000339051255477280, 0.00000305591531679811,
}

// Ozone absorption coefficient (m^-1).
var ssOzoneCoeff = [ssNumWavelengths]float32{
	0.00000000325126849861, 0.00000000585395365047, 0.00000001977191155085,
	0.00000007309568762914, 0.00000020084561514287, 0.00000040383958096161,
	0.00000063551335912363, 0.00000096707041180970, 0.00000154797400424410,
	0.00000209038647223331, 0.00000246128056164565, 0.00000273551299461512,
	0.00000215125863128643, 0.00000159051840791988, 0.00000112356197979857,
	0.00000073527551487574, 0.00000046450130357806, 0.00000033096079921048,
	0.00000022512612292678, 0.00000014879129266490, 0.00000016828623364192,
}

// CIE XYZ colour matching functions.
var ssCMFXYZ = [ssNumWavelengths]vec3{
	{0.00136800000, 0.00003900000, 0.00645000100},
	{0.01431000000, 0.00039600000, 0.06785001000},
	{0.13438000000, 0.00400000000, 0.64560000000},
	{0.34828000000, 0.02300000000, 1.74706000000},
	{0.29080000000, 0.06000000000, 1.66920000000},
	{0.09564000000, 0.13902000000, 0.81295010000},
	{0.00490000000, 0.32300000000, 0.27200000000},
	{0.06327000000, 0.71000000000, 0.07824999000},
	{0.29040000000, 0.95400000000, 0.02030000000},
	{0.59450000000, 0.99500000000, 0.00390000000},
	{0.91630000000, 0.87000000000, 0.00165000100},
	{1.06220000000, 0.63100000000, 0.00080000000},
	{0.85444990000, 0.38100000000, 0.00019000000},
	{0.44790000000, 0.17500000000, 0.00002000000},
	{0.16490000000, 0.06100000000, 0.00000000000},
	{0.04677000000, 0.01700000000, 0.00000000000},
	{0.01135916000, 0.00410200000, 0.00000000000},
	{0.00289932700, 0.00104700000, 0.00000000000},
	{0.00069007860, 0.00024920000, 0.00000000000},
	{0.00016615050, 0.00006000000, 0.00000000000},
	{0.00004150994, 0.00001499000, 0.00000000000},
}

// Gauss-Laguerre quadrature for the optical depth, with the exp(x) factor folded into the weights.
var (
	ssQuadratureNodes   = [8]float32{0.006811185292, 0.03614807107, 0.09004346519, 0.1706680068, 0.2818362161, 0.4303406404, 0.6296271457, 0.9145252695}
	ssQuadratureWeights = [8]float32{0.01750893642, 0.04135477391, 0.06678839063, 0.09507698807, 0.1283416365, 0.1707430204, 0.2327233347, 0.3562490486}
)

// ssGeographicalToDirection is the file's geographical_to_direction (latitude above the XY plane, longitude from +X).
func ssGeographicalToDirection(lat, lon float32) vec3 {
	return vec3{cosf(lat) * cosf(lon), cosf(lat) * sinf(lon), sinf(lat)}
}

func ssSpecToXYZ(spectrum *[ssNumWavelengths]float32) vec3 {
	var xyz vec3
	for i := range ssNumWavelengths {
		xyz[0] += ssCMFXYZ[i][0] * spectrum[i]
		xyz[1] += ssCMFXYZ[i][1] * spectrum[i]
		xyz[2] += ssCMFXYZ[i][2] * spectrum[i]
	}
	return xyz.scale(ssStepLambda)
}

func ssDensityRayleigh(h float32) float32 { return expf(-h / ssRayleighScale) }
func ssDensityMie(h float32) float32      { return expf(-h / ssMieScale) }

// ssDensityOzone is evaluated in double precision, as in Cycles.
func ssDensityOzone(h float32) float32 {
	return float32(math.Max(0, 1-(math.Abs(float64(h)-25000)/15000)))
}

func ssPhaseRayleigh(mu float32) float32 { return (0.1875 * invPiF) * (1 + sqr(mu)) }

func ssPhaseMie(mu float32) float32 {
	return (3 * (1 - ssSqrG) * (1 + sqr(mu))) / (8 * piF * (2 + ssSqrG) * powf(1+ssSqrG-2*ssMieG*mu, 1.5))
}

func ssSurfaceIntersection(pos, dir vec3) bool {
	if dir[2] >= 0 {
		return false
	}
	b := -2 * dir.dot(pos.scale(-1))
	c := pos.lenSq() - sqr(ssEarthRadius)
	return float32(b*b)-4*c >= 0
}

func ssAtmosphereIntersection(pos, dir vec3) vec3 {
	b := -2 * dir.dot(pos.scale(-1))
	c := pos.lenSq() - sqr(ssAtmosphereRadius)
	t := (-b + sqrtf(float32(b*b)-4*c)) / 2
	return vec3{pos[0] + dir[0]*t, pos[1] + dir[1]*t, pos[2] + dir[2]*t}
}

func ssRayOpticalDepth(origin, dir vec3) vec3 {
	end := ssAtmosphereIntersection(origin, dir)
	length := origin.sub(end).length()
	segment := dir.scale(length)
	var depth vec3
	for i := range 8 {
		p := origin.add(segment.scale(ssQuadratureNodes[i]))
		h := p.length() - ssEarthRadius
		density := vec3{ssDensityRayleigh(h), ssDensityMie(h), ssDensityOzone(h)}
		depth = depth.add(density.scale(ssQuadratureWeights[i]))
	}
	return depth.scale(length)
}

func ssSingleScattering(rayDir, sunDir, origin vec3, air, aerosol, ozone float32, spectrum *[ssNumWavelengths]float32) {
	end := ssAtmosphereIntersection(origin, rayDir)
	length := origin.sub(end).length()
	segmentLength := length / ssSteps
	segment := rayDir.scale(segmentLength)
	var depth vec3
	*spectrum = [ssNumWavelengths]float32{}

	mu := rayDir.dot(sunDir)
	phase := vec3{ssPhaseRayleigh(mu), ssPhaseMie(mu), 0}
	densityScale := vec3{air, aerosol, ozone}

	// The density and in-scattering of each segment are evaluated at its middle.
	p := origin.add(segment.scale(0.5))
	for range ssSteps {
		h := p.length() - ssEarthRadius
		density := densityScale.mul(vec3{ssDensityRayleigh(h), ssDensityMie(h), ssDensityOzone(h)})
		depth = depth.add(density.scale(segmentLength))

		if !ssSurfaceIntersection(p, sunDir) {
			lightDepth := densityScale.mul(ssRayOpticalDepth(p, sunDir))
			total := depth.add(lightDepth)
			for wl := range ssNumWavelengths {
				extinction := total.mul(vec3{ssRayleighCoeff[wl], 1.11 * ssMieCoeff, ssOzoneCoeff[wl]})
				attenuation := expf(-extinction.reduceAdd())
				scattering := density.mul(vec3{ssRayleighCoeff[wl], ssMieCoeff, 0})
				spectrum[wl] += attenuation * phase.mul(scattering).reduceAdd() * ssIrradiance[wl] * segmentLength
			}
		}
		p = p.add(segment)
	}
}

// singleScatteringTexture is SKY_single_scattering_precompute_texture: XYZ texels, rows from the nadir (row 0) to the zenith, with more rows towards the horizon.
func singleScatteringTexture(width, height int, sunElevation, altitude, air, aerosol, ozone float32) []float32 {
	const stride = 3
	pixels := make([]float32, width*height*stride)
	altitude = clampf(altitude, 1, 59999)
	halfWidth := width / 2
	halfHeight := height / 2
	camPos := vec3{0, 0, ssEarthRadius + altitude}
	sunDir := ssGeographicalToDirection(sunElevation, 0)
	longitudeStep := twoPiF / float32(width)

	// The upper hemisphere, mirrored about the sun's meridian.
	parallelRows(halfHeight, height, func(y int) {
		latitude := pi2F * sqr(float32(y)/float32(halfHeight)-1)
		row := pixels[y*width*stride:]
		var spectrum [ssNumWavelengths]float32
		for x := range halfWidth {
			longitude := longitudeStep*float32(x) - piF
			dir := ssGeographicalToDirection(latitude, longitude)
			ssSingleScattering(dir, sunDir, camPos, air, aerosol, ozone, &spectrum)
			xyz := ssSpecToXYZ(&spectrum)
			copy(row[x*stride:], xyz[:])
			copy(row[(width-x-1)*stride:], xyz[:])
		}
	})

	// The lower hemisphere fades out the horizon row.
	horizon := pixels[halfHeight*width*stride : (halfHeight+1)*width*stride]
	for y := range halfHeight {
		latitude := pi2F * sqr(float32(y)/float32(halfHeight)-1)
		dir := ssGeographicalToDirection(latitude, 0)
		var fade float32
		if dir[2] < 0.4 {
			fade = 1 - dir[2]*2.5
			fade = sqr(fade) * fade
		}
		row := pixels[y*width*stride:]
		for i := range width * stride {
			row[i] = horizon[i] * fade
		}
	}
	return pixels
}

func ssSunRadiation(camDir vec3, altitude, air, aerosol, solidAngle float32, spectrum *[ssNumWavelengths]float32) {
	camPos := vec3{0, 0, ssEarthRadius + altitude}
	depth := ssRayOpticalDepth(camPos, camDir)
	for i := range ssNumWavelengths {
		transmittance := ssRayleighCoeff[i]*depth[0]*air + 1.11*ssMieCoeff*depth[1]*aerosol
		spectrum[i] = ssIrradiance[i] * expf(-transmittance) / solidAngle
	}
}

// singleScatteringSun is SKY_single_scattering_precompute_sun: the XYZ radiance at the bottom and top of the sun disc, black when the disc is below the horizon.
func singleScatteringSun(sunElevation, angularDiameter, altitude, air, aerosol float32) (bottom, top vec3) {
	altitude = clampf(altitude, 1, 59999)
	halfAngular := angularDiameter / 2
	solidAngle := twoPiF * (1 - cosf(halfAngular))
	elevBottom := max(sunElevation-halfAngular, 0)
	elevTop := max(sunElevation+halfAngular, 0)
	if elevTop > 0 {
		var spectrum [ssNumWavelengths]float32
		ssSunRadiation(ssGeographicalToDirection(elevBottom, 0), altitude, air, aerosol, solidAngle, &spectrum)
		bottom = ssSpecToXYZ(&spectrum)
		ssSunRadiation(ssGeographicalToDirection(elevTop, 0), altitude, air, aerosol, solidAngle, &spectrum)
		top = ssSpecToXYZ(&spectrum)
	}
	return bottom, top
}
