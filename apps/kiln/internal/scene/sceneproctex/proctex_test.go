package sceneproctex

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

func TestBlendNormalsRNM(t *testing.T) {
	flat := [3]float64{0, 0, 1}
	tilted := scenesculpt.Unit3([3]float64{0.35, -0.25, 0.90})
	detail := scenesculpt.Unit3([3]float64{-0.2, 0.3, 0.93})

	// Identity with flat base.
	got := BlendNormalsRNM(flat, detail)
	for i := 0; i < 3; i++ {
		if math.Abs(got[i]-detail[i]) > 1e-6 {
			t.Fatalf("RNM(flat, detail) = %v, want %v", got, detail)
		}
	}

	// Identity with flat detail.
	got = BlendNormalsRNM(tilted, flat)
	for i := 0; i < 3; i++ {
		if math.Abs(got[i]-tilted[i]) > 1e-6 {
			t.Fatalf("RNM(tilted, flat) = %v, want %v", got, tilted)
		}
	}

	// Non-trivial combination stays unit length and preserves +Z orientation.
	comb := BlendNormalsRNM(tilted, detail)
	mag := math.Sqrt(comb[0]*comb[0] + comb[1]*comb[1] + comb[2]*comb[2])
	if math.Abs(mag-1.0) > 1e-6 {
		t.Fatalf("RNM output not unit length: %v (mag=%f)", comb, mag)
	}
	if comb[2] <= 0.5 {
		t.Fatalf("RNM output Z unexpectedly low: %v", comb)
	}
}
