// Package blendsky evaluates Blender's Sky Texture shader node as Cycles renders it: the Preetham and Hosek/Wilkie analytic skies and the Nishita single- and multiple-scattering skies with their precomputed look-up table and sun disc.
//
// It is a Go port of Cycles' kernel/svm/sky.h, the SkyTextureNode of scene/shader_nodes.cpp and third_party/sky (see LICENSE). Colours are scene-linear Rec.709, the scene linear space of Blender's default colour management, and directions are in Blender's world space with Z up.
package blendsky

// Cycles' NodeSkyType values, which equal Blender's sky_model storage values.
const (
	Preetham           = 0
	HosekWilkie        = 1
	SingleScattering   = 2
	MultipleScattering = 3
)

// Params are the Sky Texture node's settings as Blender stores them: angles in radians and the altitude in metres.
type Params struct {
	Type int
	// SunDirection is used by Preetham and HosekWilkie; New normalizes it as Cycles' Blender sync does.
	SunDirection [3]float32
	// Turbidity and GroundAlbedo are used by Preetham (turbidity only) and HosekWilkie.
	Turbidity, GroundAlbedo float32
	// The remaining fields are used by SingleScattering and MultipleScattering; New applies the node's simplify_settings to SunElevation and SunRotation.
	SunDisc                                            bool
	SunSize, SunIntensity, SunElevation, SunRotation   float32
	Altitude, AirDensity, AerosolDensity, OzoneDensity float32
}

// Sky is a Sky Texture node prepared for evaluation. It is safe for concurrent use.
type Sky struct {
	typ int

	// Preetham and Hosek/Wilkie data (SVMNodeTexSkyPreethamData).
	theta, phi                      float32
	radianceX, radianceY, radianceZ float32
	configX, configY, configZ       [9]float32

	// Nishita data (SVMNodeTexSkyNishitaData) and the look-up table of XYZ radiance.
	pixelBottom, pixelTop     vec3
	sunElevation, sunRotation float32
	angularDiameter           float32
	sunIntensity              float32
	earthIntersectionAngle    float32
	lut                       []float32 // lutWidth*lutHeight XYZ texels, row 0 looking straight down
}

// The size of the Nishita look-up table (scene/image_sky.cpp).
const (
	lutWidth  = 512
	lutHeight = 256
)

// xyzToRGB is the XYZ to scene linear matrix Cycles derives from Blender's default OpenColorIO configuration (ColorSpaceManager::get_xyz_to_scene_linear_rgb): the inverse of the scene_linear (Linear Rec.709) to aces_interchange (ACES2065-1) processor times the inverse of Cycles' ACES AP0 to D65 XYZ matrix. It differs from Cycles' built-in fallback Rec.709 matrix in the fourth digit.
var xyzToRGB = [3]vec3{
	{3.2409701347351074, -1.5373845100402832, -0.4986114203929901},
	{-0.9692435264587402, 1.875967025756836, 0.04155468940734863},
	{0.055629879236221313, -0.20397649705410004, 1.0569710731506348},
}

// xyzToRGBClamped is kernel/util/colorspace.h's xyz_to_rgb_clamped.
func xyzToRGBClamped(xyz vec3) [3]float32 {
	var rgb [3]float32
	for i, row := range xyzToRGB {
		rgb[i] = max(row.dot(xyz), 0)
	}
	return rgb
}

// New precomputes the sky for p, as SkyTextureNode::simplify_settings and compile do. A Nishita sky computes its 512x256 look-up table here, which takes a fraction of a second.
func New(p Params) *Sky {
	s := &Sky{typ: p.Type}
	switch p.Type {
	case Preetham:
		s.precomputePreetham(normalize(p.SunDirection), p.Turbidity)
	case HosekWilkie:
		s.precomputeHosek(normalize(p.SunDirection), p.Turbidity, p.GroundAlbedo)
	default:
		// Like Cycles, any other type is a Nishita sky, with multiple scattering only for MultipleScattering.
		elevation, rotation := simplifySun(p.SunElevation, p.SunRotation)
		s.precomputeNishita(s.typ == MultipleScattering, p.SunDisc, max(p.SunSize, 0.0005), p.SunIntensity, elevation, rotation, p.Altitude, p.AirDensity, p.AerosolDensity, p.OzoneDensity)
	}
	return s
}

// normalize divides by the length as Cycles' normalize does; a zero vector yields NaNs there and here.
func normalize(d [3]float32) vec3 {
	l := vec3(d).length()
	return vec3{d[0] / l, d[1] / l, d[2] / l}
}

// simplifySun is SkyTextureNode::simplify_settings: it wraps the elevation into [-pi/2, pi/2], turning the sun around when it passes the zenith or nadir, and maps the rotation to 2*pi minus its value wrapped into [0, 2*pi).
func simplifySun(elevation, rotation float32) (float32, float32) {
	e := fmodf(elevation, twoPiF)
	if fabsf(e) >= piF {
		e -= copysignf(2, e) * piF
	}
	r := rotation
	if e >= pi2F || e <= -pi2F {
		e = copysignf(piF, e) - e
		r += piF
	}
	r = fmodf(r, twoPiF)
	if r < 0 {
		r += twoPiF
	}
	r = twoPiF - r
	return e, r
}

// skySphericalCoordinates is shader_nodes.cpp's sky_spherical_coordinates: the angle from +Z and the azimuth from +Y towards +X.
func skySphericalCoordinates(d vec3) (float32, float32) {
	return acosf(d[2]), atan2f(d[0], d[1])
}

// Eval returns the node's Color output in scene-linear Rec.709 for the direction dir (Blender world space, Z up) as svm_node_tex_sky computes it for a camera ray. Like Cycles it does not normalize dir; the world's Generated coordinate it gets by default is the unit ray direction.
func (s *Sky) Eval(dir [3]float32) [3]float32 {
	d := vec3(dir)
	switch s.typ {
	case Preetham:
		return s.radiancePreetham(d)
	case HosekWilkie:
		return s.radianceHosek(d)
	default:
		return s.radianceNishita(d)
	}
}

/* Preetham: "A Practical Analytic Model for Daylight", A. J. Preetham, Peter Shirley, Brian Smits. */

func perezPrecompute(lam *[9]float32, theta, gamma float32) float32 {
	return (1 + lam[0]*expf(lam[1]/cosf(theta))) * (1 + lam[2]*expf(lam[3]*gamma) + lam[4]*cosf(gamma)*cosf(gamma))
}

func (s *Sky) precomputePreetham(dir vec3, turbidity float32) {
	theta, phi := skySphericalCoordinates(dir)
	s.theta, s.phi = theta, phi

	theta2 := theta * theta
	theta3 := theta2 * theta
	T := turbidity
	T2 := T * T

	chi := (4.0/9.0 - T/120) * (piF - 2*theta)
	s.radianceX = (4.0453*T-4.9710)*tanf(chi) - 0.2155*T + 2.4192
	s.radianceX *= 0.06

	s.radianceY = (0.00166*theta3-0.00375*theta2+0.00209*theta)*T2 + (-0.02903*theta3+0.06377*theta2-0.03202*theta+0.00394)*T + (0.11693*theta3 - 0.21196*theta2 + 0.06052*theta + 0.25886)
	s.radianceZ = (0.00275*theta3-0.00610*theta2+0.00317*theta)*T2 + (-0.04214*theta3+0.08970*theta2-0.04153*theta+0.00516)*T + (0.15346*theta3 - 0.26756*theta2 + 0.06670*theta + 0.26688)

	s.configX = [9]float32{0.1787*T - 1.4630, -0.3554*T + 0.4275, -0.0227*T + 5.3251, 0.1206*T - 2.5771, -0.0670*T + 0.3703}
	s.configY = [9]float32{-0.0193*T - 0.2592, -0.0665*T + 0.0008, -0.0004*T + 0.2125, -0.0641*T - 0.8989, -0.0033*T + 0.0452}
	s.configZ = [9]float32{-0.0167*T - 0.2608, -0.0950*T + 0.0092, -0.0079*T + 0.2102, -0.0441*T - 1.6537, -0.0109*T + 0.0529}

	s.radianceX /= perezPrecompute(&s.configX, 0, theta)
	s.radianceY /= perezPrecompute(&s.configY, 0, theta)
	s.radianceZ /= perezPrecompute(&s.configZ, 0, theta)
}

func skyAngleBetween(thetav, phiv, theta, phi float32) float32 {
	cospsi := sinf(thetav)*sinf(theta)*cosf(phi-phiv) + cosf(thetav)*cosf(theta)
	return safeAcosf(cospsi)
}

func perez(lam *[9]float32, theta, gamma float32) float32 {
	ctheta := cosf(theta)
	cgamma := cosf(gamma)
	return (1 + lam[0]*expf(lam[1]/ctheta)) * (1 + lam[2]*expf(lam[3]*gamma) + lam[4]*cgamma*cgamma)
}

// xyYToXYZ is util/color.h's xyY_to_xyz.
func xyYToXYZ(x, y, Y float32) vec3 {
	var X, Z float32
	if y != 0 {
		X = (x / y) * Y
	}
	if y != 0 && Y != 0 {
		Z = (1 - x - y) / y * Y
	}
	return vec3{X, Y, Z}
}

// skyAngles converts dir to the zenith angle clamped to just above the horizon and the angle to the sun, as the Preetham and Hosek kernels do.
func (s *Sky) skyAngles(dir vec3) (theta, gamma float32) {
	theta, sphPhi := directionToSpherical(dir)
	phi := -sphPhi + pi2F
	gamma = skyAngleBetween(theta, phi, s.theta, s.phi)
	theta = min(theta, pi2F-0.001)
	return theta, gamma
}

func (s *Sky) radiancePreetham(dir vec3) [3]float32 {
	theta, gamma := s.skyAngles(dir)
	x := s.radianceY * perez(&s.configY, theta, gamma)
	y := s.radianceZ * perez(&s.configZ, theta, gamma)
	Y := s.radianceX * perez(&s.configX, theta, gamma)
	return xyzToRGBClamped(xyYToXYZ(x, y, Y))
}

/* Hosek / Wilkie: "An Analytic Model for Full Spectral Sky-Dome Radiance", Lukas Hosek, Alexander Wilkie. */

func (s *Sky) precomputeHosek(dir vec3, turbidity, groundAlbedo float32) {
	theta, phi := skySphericalCoordinates(dir)
	// Cycles clamps to [0, 10]; below 1 its data look-up would read before the tables, and Blender's turbidity property has a minimum of 1.
	turbidity = clampf(turbidity, 1, 10)
	theta = clampf(theta, 0, pi2F)
	s.theta, s.phi = theta, phi
	solarElevation := pi2F - theta

	configs, radiances := hosekXYZState(float64(turbidity), float64(groundAlbedo), float64(solarElevation))
	for i := range 9 {
		s.configX[i] = float32(configs[0][i])
		s.configY[i] = float32(configs[1][i])
		s.configZ[i] = float32(configs[2][i])
	}
	s.radianceX = float32(radiances[0])
	s.radianceY = float32(radiances[1])
	s.radianceZ = float32(radiances[2])
}

func hosekRadianceInternal(c *[9]float32, theta, gamma float32) float32 {
	ctheta := cosf(theta)
	cgamma := cosf(gamma)
	expM := expf(c[4] * gamma)
	rayM := cgamma * cgamma
	mieM := (1 + rayM) / powf(1+c[8]*c[8]-2*c[8]*cgamma, 1.5)
	zenith := sqrtf(ctheta)
	return (1 + c[0]*expf(c[1]/(ctheta+0.01))) * (c[2] + c[3]*expM + c[5]*rayM + c[6]*mieM + c[7]*zenith)
}

func (s *Sky) radianceHosek(dir vec3) [3]float32 {
	theta, gamma := s.skyAngles(dir)
	x := hosekRadianceInternal(&s.configX, theta, gamma) * s.radianceX
	y := hosekRadianceInternal(&s.configY, theta, gamma) * s.radianceY
	z := hosekRadianceInternal(&s.configZ, theta, gamma) * s.radianceZ
	rgb := xyzToRGBClamped(vec3{x, y, z})
	k := twoPiF / 683
	return [3]float32{rgb[0] * k, rgb[1] * k, rgb[2] * k}
}

/* Nishita improved sky model. */

func (s *Sky) precomputeNishita(multiple, sunDisc bool, sunSize, sunIntensity, sunElevation, sunRotation, altitude, air, aerosol, ozone float32) {
	if multiple {
		s.pixelBottom, s.pixelTop = multipleScatteringSun(sunElevation, sunSize, altitude, air, aerosol, ozone)
		s.lut = multipleScatteringTexture(lutWidth, lutHeight, sunElevation, altitude, air, aerosol, ozone)
	} else {
		s.pixelBottom, s.pixelTop = singleScatteringSun(sunElevation, sunSize, altitude, air, aerosol)
		s.lut = singleScatteringTexture(lutWidth, lutHeight, sunElevation, altitude, air, aerosol, ozone)
	}
	// conform_pixels zeroes texels that are not finite.
	for i := 0; i < len(s.lut); i += 3 {
		if !finite(s.lut[i]) || !finite(s.lut[i+1]) || !finite(s.lut[i+2]) {
			s.lut[i], s.lut[i+1], s.lut[i+2] = 0, 0, 0
		}
	}
	s.sunElevation = sunElevation
	s.sunRotation = sunRotation
	s.angularDiameter = -1
	if sunDisc {
		s.angularDiameter = sunSize
	}
	s.sunIntensity = sunIntensity
	s.earthIntersectionAngle = -earthIntersectionAngle(altitude)
}

func finite(f float32) bool { return f-f == 0 }

func (s *Sky) radianceNishita(dir vec3) [3]float32 {
	var xyz vec3
	dirTheta, dirPhi := directionToSpherical(dir)
	sunDir := sphericalToDirection(s.sunElevation-pi2F, s.sunRotation-pi2F)
	sunDirAngle := preciseAngle(dir, sunDir)
	halfAngular := s.angularDiameter * 0.5
	dirElevation := pi2F - dirTheta

	// Inside the sun disc, render the sun.
	if s.angularDiameter >= 0 && sunDirAngle < halfAngular && dirElevation > s.earthIntersectionAngle {
		y := ((dirElevation - s.sunElevation) / s.angularDiameter) + 0.5
		// Limb darkening, coefficient 0.6.
		limb := 1 - 0.6*(1-sqrtf(1-sqr(sunDirAngle/halfAngular)))
		xyz = s.pixelBottom.mix(s.pixelTop, y).scale(s.sunIntensity).scale(limb)
	}

	// Sky: undo the look-up table's non-linear elevation mapping.
	x := fractf((-dirPhi - pi2F + s.sunRotation) * inv2PiF)
	y := copysignf(sqrtf(fabsf(dirElevation)*twoOvPi), dirElevation)*0.5 + 0.5
	xyz = xyz.add(s.lookup(x, y))
	return xyzToRGBClamped(xyz)
}

func fractf(x float32) float32 { return x - floorf(x) }

// frac is kernel/device/cpu/image.h's frac.
func frac(x float32) (float32, int) {
	i := int(int32(x))
	if x < 0 {
		i--
	}
	return x - float32(i), i
}

// lookup samples the look-up table at (u, v) with Cycles' linear interpolation and extend wrapping (ImageInterpolator::interp_linear).
func (s *Sky) lookup(u, v float32) vec3 {
	tx, ix := frac(u*lutWidth - 0.5)
	ty, iy := frac(v*lutHeight - 0.5)
	nix := min(max(ix+1, 0), lutWidth-1)
	ix = min(max(ix, 0), lutWidth-1)
	niy := min(max(iy+1, 0), lutHeight-1)
	iy = min(max(iy, 0), lutHeight-1)
	read := func(x, y int) vec3 {
		o := (y*lutWidth + x) * 3
		return vec3{s.lut[o], s.lut[o+1], s.lut[o+2]}
	}
	a := read(ix, iy).scale((1 - ty) * (1 - tx))
	b := read(nix, iy).scale((1 - ty) * tx)
	c := read(ix, niy).scale(ty * (1 - tx))
	d := read(nix, niy).scale(ty * tx)
	return a.add(b).add(c).add(d)
}
