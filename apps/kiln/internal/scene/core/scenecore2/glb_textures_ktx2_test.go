package scenecore2

import (
	"testing"
)

func TestMultipleOf4(t *testing.T) {
	for _, c := range [][3]int{{30, 0, 32}, {18, 0, 20}, {17, 0, 16}, {1, 0, 4}, {64, 0, 64}, {18, 18, 16}, {16, 16, 16}} {
		if got := MultipleOf4(c[0], c[1]); got != c[2] {
			t.Errorf("multipleOf4(%d, %d) = %d, want %d", c[0], c[1], got, c[2])
		}
	}
}
