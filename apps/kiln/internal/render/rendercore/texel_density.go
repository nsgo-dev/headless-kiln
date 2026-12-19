package rendercore

// Debug shading modes for texel density and GPU overdraw inspection.
const (
	// ShadingTexelDensity renders a per-triangle texel-density heatmap (px/m relative to target).
	ShadingTexelDensity = "texel-density"
	// ShadingOverdraw renders a depth-less triangle overdraw heatmap (triangles covering each pixel).
	ShadingOverdraw = "overdraw"

	// DefaultTargetTexelDensity is the default target texel density in pixels per metre.
	DefaultTargetTexelDensity float32 = 512
	// DefaultTexelDensityTexSize is the default fallback texture size in pixels when a material has no basecolor texture.
	DefaultTexelDensityTexSize = 1024
)
