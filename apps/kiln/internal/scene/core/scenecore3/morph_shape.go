package scenecore3

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// AddedShape is a morph target AddMorphShape added: the vertices it moves and the farthest it moves one, in metres at rest.
type AddedShape struct {
	Name     string  `json:"name"`
	Vertices int     `json:"vertices"`
	MaxMove  float64 `json:"maxMove"`
}

type DrawablePart struct {
	D  *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Pi int                  `json:"-" yaml:"-" xml:"-"`
}

// normalToWorld returns the unit world normal of the local normal n under m.
func NormalToWorld(m math3d.Mat4, n math3d.Vec3) (math3d.Vec3, bool) {
	inv, ok := m.Mat3().Inverse()
	if !ok {
		return math3d.Vec3{}, false
	}
	w := inv.Transpose().MulVec3(n)
	if w.Len() == 0 {
		return math3d.Vec3{}, false
	}
	return w.Norm(), true
}
