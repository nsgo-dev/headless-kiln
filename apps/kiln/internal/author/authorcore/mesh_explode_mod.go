package authorcore

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type MexpModPrimRef struct {
	Part     *scenemodel.Part `json:"-" yaml:"-" xml:"-"`
	HasWM    bool             `json:"-" yaml:"-" xml:"-"`
	Wm       math3d.Mat4      `json:"-" yaml:"-" xml:"-"`
	InvWM    math3d.Mat4
	HasInvWM bool
	DetNeg   bool         `json:"-" yaml:"-" xml:"-"`
	WorldPos [][3]float64 `json:"-" yaml:"-" xml:"-"`
	Tris     [][3]uint32
}

func MexpModIsFinite(v [3]float64) bool {
	return !math.IsNaN(v[0]) && !math.IsInf(v[0], 0) &&
		!math.IsNaN(v[1]) && !math.IsInf(v[1], 0) &&
		!math.IsNaN(v[2]) && !math.IsInf(v[2], 0)
}
