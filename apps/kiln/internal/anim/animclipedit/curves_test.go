package animclipedit

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestCubicRotationRetime(t *testing.T) {
	src := gltf.AnimationChannel{Path: gltf.PathRotation, Stride: 4, Interpolation: gltf.InterpolationCubicSpline,
		Times: []float32{0, 1}, Values: []float32{0, 0, 0, 0, 0, 0, 0, 1, 0, 2, 0, 0, 0, -1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0}}
	var dst scenecore2.GLBNodeChannel
	if !copyCubic(&dst, src, 1, 2) || dst.Values[9] != 4 || dst.Values[13] != -2 {
		t.Fatalf("incorrect quaternion derivatives %v", dst.Values)
	}
}
