package authorcore

const (
	// MaxLightmapCheckResolution bounds -lightmap-res and the resolution search, since every measurement holds a texel grid of that size.
	MaxLightmapCheckResolution = 4096
	// DefaultLightmapMinGutterPx is the default number of texels no chart samples that must separate any two charts.
	DefaultLightmapMinGutterPx = 2
	// DefaultLightmapMinChartPx is the default smallest chart side, in texels, that still gets a texel of its own.
	DefaultLightmapMinChartPx = 1

	LmqaMinSearchResolution = 8
	LmqaSnapEpsTexels       = 1e-3
)
