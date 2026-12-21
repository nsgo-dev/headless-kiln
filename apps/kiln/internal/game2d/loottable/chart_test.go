package loottable

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func TestChart(t *testing.T) {
	rep, _ := simulate(t, "dungeon.loottable.yaml", "chest", 20000, 7)
	if len(rep.Rarities) != 4 {
		t.Fatalf("rarities %+v, want common, rare, epic and legendary", rep.Rarities)
	}
	a := Chart(rep, DefaultChart)
	if a.Rect.Dx() != DefaultChart.W || a.Rect.Dy() != DefaultChart.H {
		t.Errorf("chart is %v, want %dx%d", a.Rect, DefaultChart.W, DefaultChart.H)
	}
	if b := Chart(rep, DefaultChart); !bytes.Equal(a.Pix, b.Pix) {
		t.Error("one report draws two different charts")
	}
	small := Chart(rep, ChartOptions{W: 64, H: 36})
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "chest-chart.png"), small, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
