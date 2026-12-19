package scenecore6

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

func TestGLBAnimationCurveValidation(t *testing.T) {
	glb := scenecore1.PackGLB([]byte(`{"asset":{"version":"2.0"},"nodes":[{}]}`), nil)
	for _, c := range []scenecore2.GLBNodeChannel{
		{Interpolation: "STEP", Times: []float32{0, 0}},
		{Interpolation: "STEP", Times: []float32{0, -1}},
		{Interpolation: "STEP", Times: []float32{}},
		{Interpolation: "CUBICSPLINE", Times: []float32{0, 1}},
		{Interpolation: "BEZIER"},
	} {
		c.Path, c.Values = "translation", make([]float32, 6)
		if _, _, err := AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{Name: "invalid", Times: []float32{0, 1}, Channels: []scenecore2.GLBNodeChannel{c}}}); err == nil {
			t.Errorf("accepted invalid curve %+v", c)
		}
	}
}
