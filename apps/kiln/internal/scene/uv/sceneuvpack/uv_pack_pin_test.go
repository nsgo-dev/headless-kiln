package sceneuvpack

import (
	"slices"
	"testing"
)

func TestCarveFreeRects(t *testing.T) {
	free := carveFreeRects([]uvRect{{0, 0, 10, 10}}, uvRect{2, 3, 4, 4})
	want := []uvRect{{0, 0, 2, 10}, {6, 0, 4, 10}, {0, 0, 10, 3}, {0, 7, 10, 3}}
	if !slices.Equal(free, want) {
		t.Errorf("carve = %v, want %v", free, want)
	}
	// A rectangle inside another is dropped, as is the later of two equal ones.
	free = carveFreeRects([]uvRect{{0, 0, 4, 4}, {0, 0, 4, 4}, {1, 1, 2, 2}}, uvRect{20, 20, 1, 1})
	if !slices.Equal(free, []uvRect{{0, 0, 4, 4}}) {
		t.Errorf("prune = %v", free)
	}
}
