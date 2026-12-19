package scenecore5

import (
	"testing"
)

// TestIsValidBakeSize checks that baked maps take every power-of-two side kiln texture takes, 4096 included.
func TestIsValidBakeSize(t *testing.T) {
	for n, want := range map[int]bool{32: false, 64: true, 2048: true, 4096: true, 8192: false, 1000: false} {
		if got := IsValidBakeSize(n); got != want {
			t.Errorf("IsValidBakeSize(%d) = %v, want %v", n, got, want)
		}
	}
}
