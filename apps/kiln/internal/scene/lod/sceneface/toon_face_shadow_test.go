package sceneface

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestTemplateHeadShapeIsRoundAboutTheSkull(t *testing.T) {
	// A head 0.16 wide and 0.2 deep about (0.01, 1.5, -0.02), with a crown above the top and a neck below the chin that stay out of the measure.
	var skin [][3]float64
	for k := range 36 {
		a := 2 * math.Pi * float64(k) / 36
		for _, y := range []float64{1.42, 1.5, 1.58} {
			skin = append(skin, [3]float64{0.01 + 0.08*math.Sin(a), y, -0.02 + 0.1*math.Cos(a)})
		}
	}
	skin = append(skin, [3]float64{0.3, 1.7, 0}, [3]float64{-0.3, 1.3, 0})
	h, ok := templateHeadShape(skin, 1.4, 1.6, math3d.Vec3{Z: 1})
	if !ok {
		t.Fatal("no head")
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }
	if !near(h.Center.X, 0.01) || !near(h.Center.Y, 1.5) || !near(h.Center.Z, -0.02) || !near(h.Radii.X, 0.08) || !near(h.Radii.Z, 0.08) || !near(h.Radii.Y, 0.1) || h.Facing != (math3d.Vec3{Z: 1}) {
		t.Errorf("head %+v", h)
	}
	if _, ok := templateHeadShape(skin, 1.8, 1.9, math3d.Vec3{Z: 1}); ok {
		t.Error("measured a head with no skin between the chin and the top")
	}
}
