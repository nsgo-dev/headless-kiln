package animslice

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestCropCurveCubicMorph cuts a cubic morph curve across an interior key: the keys the cut adds keep the curve's value and slope, so it samples as the source did, and a rotation curve cannot be cut so.
func TestCropCurveCubicMorph(t *testing.T) {
	src := gltf.AnimationChannel{Path: gltf.PathWeights, Stride: 2, Interpolation: gltf.InterpolationCubicSpline,
		Times:  []float32{0, .5, 1.5},
		Values: []float32{0, 0, 0, 1, 1, -2, .25, 1, .6, .25, -1, .5, 0, -1, 0, .5, 0, 0},
	}
	orig := slices.Clone(src.Values)
	cut := src
	var ok bool
	if cut.Times, cut.Values, ok = CropCurve(src, .25, 1.25); !ok {
		t.Fatal("cannot cut the morph curve")
	}
	if !slices.Equal(cut.Times, []float32{.25, .5, 1.25}) || !slices.Equal(src.Values, orig) {
		t.Fatalf("keys %v or source changed", cut.Times)
	}
	for i := range 65 {
		at := .25 + float32(i)/64
		got, want := cut.Sample(at).Weights, src.Sample(at).Weights
		for j := range want {
			if math.Abs(float64(got[j]-want[j])) > 1e-5 {
				t.Fatalf("morph at %g got %v want %v", at, got, want)
			}
		}
	}

	rot := gltf.AnimationChannel{Path: gltf.PathRotation, Stride: 4, Interpolation: gltf.InterpolationCubicSpline,
		Times: []float32{0, 1}, Values: []float32{0, 0, 0, 0, 0, 0, 0, 1, 0, 2, 0, 0, 0, -1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0}}
	if _, _, ok := CropCurve(rot, 0, 1); !ok {
		t.Error("a rotation curve kept whole needs no cut")
	}
	if _, _, ok := CropCurve(rot, .25, 1); ok {
		t.Error("a cut through a normalized quaternion curve needs sampled poses")
	}
}
