package rendercore

import (
	_ "image/jpeg"
	_ "image/png"
)

// Lookdev and technical shading modes beyond upstream scenemodel.Shading.
const (
	ShadingUV     = "uv"
	ShadingMatcap = "matcap"
	ShadingAO     = "ao"
)
