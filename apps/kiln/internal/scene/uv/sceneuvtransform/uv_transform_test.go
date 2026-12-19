package sceneuvtransform

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
)

func TestUVUDIMNumberingHelpers(t *testing.T) {
	cases := []struct {
		idx, tile, uOff, vOff int
	}{
		{0, 1001, 0, 0},
		{1, 1002, 1, 0},
		{9, 1010, 9, 0},
		{10, 1011, 0, 1},
		{11, 1012, 1, 1},
		{23, 1024, 3, 2},
	}
	for _, tc := range cases {
		if got := UDIMTileForIndex(tc.idx); got != tc.tile {
			t.Errorf("UDIMTileForIndex(%d) = %d, want %d", tc.idx, got, tc.tile)
		}
		u, v, ok := scenecore.UDIMTileOffset(tc.tile)
		if !ok || u != tc.uOff || v != tc.vOff {
			t.Errorf("UDIMTileOffset(%d) = (%d,%d,%v), want (%d,%d,true)", tc.tile, u, v, ok, tc.uOff, tc.vOff)
		}
		gotTile, ok := UDIMTileForUV(float64(tc.uOff)+0.5, float64(tc.vOff)+0.5)
		if !ok || gotTile != tc.tile {
			t.Errorf("UDIMTileForUV(%v,%v) = (%d,%v), want (%d,true)", float64(tc.uOff)+0.5, float64(tc.vOff)+0.5, gotTile, ok, tc.tile)
		}
	}
	if _, ok := UDIMTileForUV(-0.5, 0.5); ok {
		t.Errorf("expected negative U to be rejected by UDIMTileForUV")
	}
	if _, ok := UDIMTileForUV(10.5, 0.5); ok {
		t.Errorf("expected U >= 10 to be rejected by UDIMTileForUV")
	}
}
