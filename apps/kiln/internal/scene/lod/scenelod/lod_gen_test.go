package scenelod

import (
	"slices"
	"testing"
)

func TestLODGenPresetsAndRatios(t *testing.T) {
	cases := []struct {
		preset string
		want   []float64
	}{
		{LODPresetHero, []float64{1.0, 0.5, 0.25, 0.1}},
		{LODPresetProp, []float64{1.0, 0.45, 0.18, 0.08}},
		{LODPresetFoliage, []float64{1.0, 0.5, 0.2}},
		{LODPresetMobile, []float64{1.0, 0.4, 0.15}},
	}
	for _, tc := range cases {
		got, err := LODGenPresetRatios(tc.preset)
		if err != nil {
			t.Fatalf("preset %q error: %v", tc.preset, err)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("preset %q = %v, want %v", tc.preset, got, tc.want)
		}
	}
	if _, err := LODGenPresetRatios("unknown"); err == nil {
		t.Fatal("expected error for unknown preset")
	}
	if _, _, err := ResolveLODGenRatios("", []float64{1.0, 0.5, 0.5}); err == nil {
		t.Fatal("expected error for non-decreasing ratios")
	}
	if _, _, err := ResolveLODGenRatios("", []float64{1.2, 0.5}); err == nil {
		t.Fatal("expected error for ratio > 1")
	}
	if _, _, err := ResolveLODGenRatios("", []float64{0.5, 0}); err == nil {
		t.Fatal("expected error for ratio <= 0")
	}
}
