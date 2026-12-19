package scenefbx

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// RasterUVTriangle calls fn for every texel of an iw x ih image covered by the UV triangle uv, with the texel's barycentric weights; see rasterUVTriangle.
func RasterUVTriangle(uv [3]math3d.Vec2, iw, ih int, fn func(tx, ty int, bary [3]float32)) {
	InternalRasterUVTriangle(uv, iw, ih, fn)
}
