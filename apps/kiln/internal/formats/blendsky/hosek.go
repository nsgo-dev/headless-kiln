package blendsky

import "math"

// The Hosek/Wilkie XYZ sky model state (third_party/sky/source/sky_hosek.cpp, version 1.4a), which Cycles evaluates in double precision before handing it to the kernel as floats.

var (
	hosekDatasetsXYZ    = [3][]float64{datasetXYZ1[:], datasetXYZ2[:], datasetXYZ3[:]}
	hosekDatasetsXYZRad = [3][]float64{datasetXYZRad1[:], datasetXYZRad2[:], datasetXYZRad3[:]}
)

// hosekBlend is the quintic Bezier blend over the six elevation control points at stride apart that both cook functions apply.
func hosekBlend(m []float64, i, stride int, e float64) float64 {
	return math.Pow(1-e, 5)*m[i] +
		5*math.Pow(1-e, 4)*e*m[i+stride] +
		10*math.Pow(1-e, 3)*math.Pow(e, 2)*m[i+2*stride] +
		10*math.Pow(1-e, 2)*math.Pow(e, 3)*m[i+3*stride] +
		5*(1-e)*math.Pow(e, 4)*m[i+4*stride] +
		math.Pow(e, 5)*m[i+5*stride]
}

// hosekCookConfiguration is ArHosekSkyModel_CookConfiguration.
func hosekCookConfiguration(dataset []float64, turbidity, albedo, solarElevation float64) [9]float64 {
	var config [9]float64
	intTurbidity := int(turbidity)
	turbidityRem := turbidity - float64(intTurbidity)
	e := math.Pow(solarElevation/(math.Pi/2), 1.0/3.0)

	add := func(offset int, weight float64) {
		m := dataset[offset:]
		for i := range 9 {
			config[i] += weight * hosekBlend(m, i, 9, e)
		}
	}
	add(9*6*(intTurbidity-1), (1-albedo)*(1-turbidityRem))
	add(9*6*10+9*6*(intTurbidity-1), albedo*(1-turbidityRem))
	if intTurbidity == 10 {
		return config
	}
	add(9*6*intTurbidity, (1-albedo)*turbidityRem)
	add(9*6*10+9*6*intTurbidity, albedo*turbidityRem)
	return config
}

// hosekCookRadianceConfiguration is ArHosekSkyModel_CookRadianceConfiguration.
func hosekCookRadianceConfiguration(dataset []float64, turbidity, albedo, solarElevation float64) float64 {
	intTurbidity := int(turbidity)
	turbidityRem := turbidity - float64(intTurbidity)
	e := math.Pow(solarElevation/(math.Pi/2), 1.0/3.0)

	res := (1 - albedo) * (1 - turbidityRem) * hosekBlend(dataset[6*(intTurbidity-1):], 0, 1, e)
	res += albedo * (1 - turbidityRem) * hosekBlend(dataset[6*10+6*(intTurbidity-1):], 0, 1, e)
	if intTurbidity == 10 {
		return res
	}
	res += (1 - albedo) * turbidityRem * hosekBlend(dataset[6*intTurbidity:], 0, 1, e)
	res += albedo * turbidityRem * hosekBlend(dataset[6*10+6*intTurbidity:], 0, 1, e)
	return res
}

// hosekXYZState is SKY_arhosek_xyz_skymodelstate_alloc_init, returning the configurations and radiances of the X, Y and Z channels.
func hosekXYZState(turbidity, albedo, elevation float64) (configs [3][9]float64, radiances [3]float64) {
	for ch := range 3 {
		configs[ch] = hosekCookConfiguration(hosekDatasetsXYZ[ch], turbidity, albedo, elevation)
		radiances[ch] = hosekCookRadianceConfiguration(hosekDatasetsXYZRad[ch], turbidity, albedo, elevation)
	}
	return configs, radiances
}
