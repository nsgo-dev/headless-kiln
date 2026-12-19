package scenelod

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestTrimProjectUV spans each face's height over the band once and repeats the strip along its length at the strip's aspect.
func TestTrimProjectUV(t *testing.T) {
	// A 3 m x 0.25 m face in the XY plane.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 3, Y: 0, Z: 0}, {X: 3, Y: 0.25, Z: 0}, {X: 0, Y: 0.25, Z: 0}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	res := TrimProjectUV(m, math3d.Mat4Identity(), TrimBand{V0: 0.5, V1: 0.75, Aspect: 4})
	minU, maxU, minV, maxV := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, uv := range res.UV2 {
		minU, maxU = min(minU, float64(uv.X)), max(maxU, float64(uv.X))
		minV, maxV = min(minV, float64(uv.Y)), max(maxV, float64(uv.Y))
	}
	// The strip is 4 times as wide as tall, so a 0.25 m tall face shows it once per metre.
	if math.Abs(maxU-minU-3) > 1e-5 || math.Abs(minV-0.5) > 1e-6 || math.Abs(maxV-0.75) > 1e-6 {
		t.Errorf("UVs span u %v..%v, v %v..%v; want 3 repeats over v 0.5..0.75", minU, maxU, minV, maxV)
	}
}
