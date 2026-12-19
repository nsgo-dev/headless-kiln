package sceneplanetgen

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// DefaultRules are a planet's biome layers for a sea level of seaH (a fraction of the maximum elevation, 0 without an ocean): seabed under the sea, a beach above it, grass at mid latitudes, desert near the equator, rock on steep slopes, snow on high ground and ice at the poles. Altitude is the fraction of the maximum elevation above the radius, as on the planet's own scale, and latitude runs from 0 at the equator to 1 at the poles.
func DefaultRules(seaH float64) []mediasprite.SplatLayerRule {
	land := math.Min(seaH+0.03, 0.7)
	lat := func(above bool, t float64) []mediasprite.SplatMapCondition {
		return []mediasprite.SplatMapCondition{{Map: mediasprite.SplatMapLatitude, Above: above, Threshold: t}}
	}
	return []mediasprite.SplatLayerRule{
		{Name: "seabed", MinAltitude: 0, MaxAltitude: seaH, MinSlope: 0, MaxSlope: 1, Weight: 1, Falloff: 0.01},
		{Name: "sand", MinAltitude: seaH, MaxAltitude: math.Min(seaH+0.04, 1), MinSlope: 0, MaxSlope: 0.5, Weight: 1.1, Falloff: 0.015},
		{Name: "grass", MinAltitude: land, MaxAltitude: 0.75, MinSlope: 0, MaxSlope: 0.4, ConcavityBias: 0.1, Weight: 1, Falloff: 0.04, Conditions: lat(true, 0.28)},
		{Name: "desert", MinAltitude: land, MaxAltitude: 0.8, MinSlope: 0, MaxSlope: 0.4, Weight: 1.2, Falloff: 0.04, Conditions: lat(false, 0.3)},
		{Name: "rock", MinAltitude: math.Min(seaH+0.02, 1), MaxAltitude: 1, MinSlope: 0.25, MaxSlope: 1, ConcavityBias: -0.3, Weight: 1.4, Falloff: 0.06},
		{Name: "snow", MinAltitude: 0.78, MaxAltitude: 1, MinSlope: 0, MaxSlope: 0.6, Weight: 1.3, Falloff: 0.05},
		{Name: "ice", MinAltitude: seaH, MaxAltitude: 1, MinSlope: 0, MaxSlope: 0.8, Weight: 2, Falloff: 0.04, Conditions: lat(true, 0.82)},
	}
}

// layerColors are the linear preview albedos of the default layers in order; a layer past them, or any layer of custom rules at its index, takes the colour at its index.
var layerColors = [mediasprite.MaxSplatLayers][3]float64{
	{0.040, 0.075, 0.100},
	{0.600, 0.520, 0.330},
	{0.090, 0.220, 0.045},
	{0.520, 0.340, 0.150},
	{0.180, 0.160, 0.140},
	{0.860, 0.880, 0.920},
	{0.680, 0.800, 0.920},
	{0.300, 0.300, 0.100},
}

// oceanColor is the ocean shell's linear albedo.
var oceanColor = [3]float64{0.012, 0.045, 0.110}

// biomeWeights scores every rule at s and normalizes the scores to sum to 1, putting all the weight on the first layer where no rule matches, as kiln splat does.
func biomeWeights(rules []mediasprite.SplatLayerRule, s surfaceSample) []float64 {
	w := make([]float64, len(rules))
	sum := 0.0
	vals := make([]float64, 0, 2)
	for i, r := range rules {
		vals = vals[:0]
		for range r.Conditions {
			vals = append(vals, s.latitude)
		}
		w[i] = r.Score(s.h01, s.slope, s.concavity, vals)
		sum += w[i]
	}
	if sum <= 1e-12 {
		clear(w)
		w[0] = 1
		return w
	}
	for i := range w {
		w[i] /= sum
	}
	return w
}

// previewColor blends the layers' preview albedos by w.
func previewColor(w []float64) [3]float64 {
	var c [3]float64
	for i, v := range w {
		for k := range 3 {
			c[k] += v * layerColors[i][k]
		}
	}
	return c
}
