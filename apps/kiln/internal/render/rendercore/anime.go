package rendercore

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

type AnimeSurface struct {
	Tag, Metallic, Roughness float32 `json:"-" yaml:"-" xml:"-"`
	Emissive                 math3d.Vec3
}
