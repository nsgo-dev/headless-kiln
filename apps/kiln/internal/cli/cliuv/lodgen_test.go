package cliuv

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// TestLodgenClose warns of a coarser level, or a far card, that switches in within 15% of the level before it, and never of LOD1, which LOD0 always leads.
func TestLodgenClose(t *testing.T) {
	level := func(i int, ratio, size float64) scenelod.LODGenLevelReport {
		return scenelod.LODGenLevelReport{Level: i, Ratio: ratio, ScreenSize: size}
	}
	card := level(3, 0, 0.095)
	card.Billboard = "quad"
	for _, tc := range []struct {
		name   string
		levels []scenelod.LODGenLevelReport
		fixes  []string
	}{
		{"apart", []scenelod.LODGenLevelReport{level(0, 1, 1), level(1, 0.5, 0.95), level(2, 0.2, 0.4), level(3, 0.1, 0.3)}, nil},
		{"close", []scenelod.LODGenLevelReport{level(0, 1, 1), level(1, 0.5, 0.4), level(2, 0.2, 0.1), level(3, 0.1, 0.09)}, []string{"drop LOD2 or LOD3 from -ratios"}},
		{"all close", []scenelod.LODGenLevelReport{level(0, 1, 1), level(1, 0.5, 0.1), level(2, 0.4, 0.1), level(3, 0.3, 0.1)}, []string{"drop LOD1 or LOD2", "drop LOD2 or LOD3"}},
		{"card", []scenelod.LODGenLevelReport{level(0, 1, 1), level(1, 0.5, 0.4), level(2, 0.2, 0.1), card}, []string{"lower -far-screen 0.095"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := lodgenClose("model.glb", tc.levels)
			if len(got) != len(tc.fixes) {
				t.Fatalf("%d warnings, want %d: %+v", len(got), len(tc.fixes), got)
			}
			for i, d := range got {
				if d.Severity != diag.Warning || d.Code != diag.CodeLODLevelsClose || !strings.Contains(d.Fix, tc.fixes[i]) {
					t.Errorf("diagnostic %+v, want a warning whose fix has %q", d, tc.fixes[i])
				}
			}
		})
	}
}
